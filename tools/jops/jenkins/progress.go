package jenkins

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type Stage struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	ID       string `json:"id,omitempty"`
	Duration int64  `json:"durationMillis,omitempty"`
}

type Progress struct {
	StageEvidence *Evidence `json:"stageEvidence,omitempty"`
	Source        string    `json:"source"`
	Stages        []Stage   `json:"stages,omitempty"`
	Nodes         []string  `json:"nodes,omitempty"`
	Revisions     []string  `json:"revisions,omitempty"`
	Truncated     bool      `json:"truncated,omitempty"`
	CheckoutCount int       `json:"checkoutCount,omitempty"`
	Observed      []string  `json:"observed,omitempty"`
}

type Tracker struct {
	gap      *Evidence
	offset   int64
	fallback bool
	last     map[string]string
}

var hashPattern = regexp.MustCompile(`(?i)^[0-9a-f]{40}([0-9a-f]{24})?$`)

func addRevision(list []string, s string) []string {
	s = strings.ToLower(s)
	if hashPattern.MatchString(s) && !slices.Contains(list, s) {
		return append(list, s)
	}
	return list
}

var annotation = regexp.MustCompile(`\x1b\[8mha:[^\r\n]*?\x1b\[0m`)
var nodeLine = regexp.MustCompile(`^Running on (.{1,120}?) in .+`)
var revisionLine = regexp.MustCompile(`^Checking out Revision ([0-9A-Fa-f]{40,64})\b`)

func parseConsole(chunk *LogChunk) Progress {
	p := Progress{Source: "console", Truncated: chunk.Truncated}
	// Jenkins console notes can surround the Pipeline prefix and node names.
	for _, line := range strings.Split(chunk.Text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.Contains(line, "\x1b") {
			line = annotation.ReplaceAllString(line, "")
		}
		if strings.HasPrefix(line, "[Pipeline] { (") && strings.HasSuffix(line, ")") {
			name := strings.TrimSuffix(strings.TrimPrefix(line, "[Pipeline] { ("), ")")
			if name == "" || strings.HasPrefix(name, "Branch: ") {
				continue
			}
			if len(p.Stages) >= 256 || len(name) > 200 {
				p.Truncated = true
				continue
			}
			// Console markers only prove entry, never completion.
			p.Stages = append(p.Stages, Stage{Name: name, Status: "observed"})
		} else if m := nodeLine.FindStringSubmatch(line); m != nil && !slices.Contains(p.Nodes, m[1]) {
			if len(p.Nodes) < 64 {
				p.Nodes = append(p.Nodes, m[1])
			} else {
				p.Truncated = true
			}
		} else if m := revisionLine.FindStringSubmatch(line); m != nil {
			p.CheckoutCount++
			if len(p.Revisions) < 64 {
				p.Revisions = addRevision(p.Revisions, m[1])
			} else {
				p.Truncated = true
			}
		}
	}
	return p
}

// Poll emits only stage changes. A missing Pipeline REST plugin selects
// incremental console markers. Explicitly mark gaps when switching to the tail.
func (t *Tracker) Poll(ctx context.Context, c *Client, job string, build *Build) (progress Progress) {
	n := build.Number
	defer func() { progress.StageEvidence = t.gap }()
	path, e := JobPath(job)
	unknown := Progress{Source: "unavailable"}
	if e != nil || n < 1 {
		return unknown
	}
	if build.nonPipeline() && !t.fallback {
		gap := notPipeline()
		t.gap = &gap
		t.fallback = true
	}
	if !t.fallback {
		var data struct{ Stages []Stage }
		res, e := c.GetJSONContext(ctx, fmt.Sprintf("%s%d/wfapi/describe", path, n), &data)
		if e == nil && validStages(data.Stages) && len(data.Stages) > 0 {
			t.gap = nil
			if t.last == nil {
				t.last = map[string]string{}
			}
			p := Progress{Source: "wfapi"}
			for i, s := range data.Stages {
				k := s.ID
				if k == "" {
					k = fmt.Sprint(i)
				}
				if s.Name == "" || s.Status == "" || len(s.Name) > 200 || i >= 256 {
					p.Truncated = true
					continue
				}
				if t.last[k] != s.Status {
					t.last[k] = s.Status
					p.Stages = append(p.Stages, s)
				}
			}
			return p
		}
		if e == nil {
			gap := Evidence{Status: "unknown", Reason: "unexpected Pipeline stage data"}
			if validStages(data.Stages) {
				gap = Evidence{Status: "available", Finding: "noStages"}
			}
			t.gap = &gap
		} else {
			gap := missingEvidence(res, e)
			if gap.Status == "unavailable" || gap.Status == "inaccessible" {
				t.fallback = true
				sources := map[string]Evidence{"stages": gap}
				c.explainGaps(ctx, sources)
				gap = sources["stages"]
			}
			t.gap = &gap
		}
		if t.last != nil {
			return unknown
		}
	}
	ch, e := c.Log(ctx, job, n, t.offset, DefaultMaxBytes)
	if e != nil {
		return unknown
	}
	if ch.Truncated {
		// Skip a known gap once, explicitly marked. The raw log command retains
		// its strict cursor contract for callers that need the complete stream.
		t.offset = ch.ServerEnd
		ch, e = c.Tail(ctx, job, n, DefaultMaxBytes/2)
		if e != nil {
			return Progress{Source: "unavailable", Truncated: true}
		}
		if !ch.Truncated {
			t.offset = ch.Next
		}
		ch.Truncated = true
	} else {
		t.offset = ch.Next
	}
	return parseConsole(ch)
}

func (c *Client) Report(ctx context.Context, job string, n int, full bool) (map[string]any, *Build, error) {
	b, e := c.InspectBuild(ctx, job, n)
	if e != nil {
		return nil, nil, e
	}
	n = b.Number
	p := new(Tracker).Poll(ctx, c, job, b)
	path, _ := JobPath(job)
	var info struct {
		Actions []struct{ LastBuiltRevision struct{ SHA1 string } }
	}
	var revisions []string
	if _, e = c.GetJSONContext(ctx, fmt.Sprintf("%s%d/api/json?tree=actions[lastBuiltRevision[SHA1]]", path, n), &info); e == nil {
		for _, a := range info.Actions {
			revisions = addRevision(revisions, a.LastBuiltRevision.SHA1)
		}
	}
	if b.BuiltOn != "" && !slices.Contains(p.Nodes, b.BuiltOn) {
		p.Nodes = append(p.Nodes, b.BuiltOn)
	}
	unknown := []string{}
	if len(revisions) == 0 {
		unknown = append(unknown, "scmRevision")
	}
	if len(p.Nodes) == 0 {
		unknown = append(unknown, "nodes")
	}
	if len(p.Stages) == 0 || p.Source != "wfapi" {
		unknown = append(unknown, "stageResults")
	}
	if p.Truncated {
		unknown = append(unknown, "completeProgress")
	}
	if !full && p.Source == "console" {
		for _, s := range p.Stages {
			p.Observed = append(p.Observed, s.Name)
		}
		p.Stages = nil
	}
	warnings := []string{}
	if len(revisions) > 0 {
		for _, r := range p.Revisions {
			if !slices.Contains(revisions, r) {
				warnings = append(warnings, "additionalCheckoutRevision")
				break
			}
		}
	}
	report := map[string]any{"warnings": warnings, "schemaVersion": "v1", "kind": "jenkins.run.report", "job": job, "summary": b.Summary(), "queueId": b.QueueID, "durationMillis": b.Duration, "scmRevisions": revisions, "progress": p, "unverified": unknown}
	if full {
		report["build"] = b
	}
	return report, b, nil
}
