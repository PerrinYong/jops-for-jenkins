package jenkins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// A lookup is evidence from the visible window, never a lock or permission to trigger.
type RunLookup struct {
	SchemaVersion   string      `json:"schemaVersion"`
	Kind            string      `json:"kind"`
	Job             string      `json:"job"`
	Buildable       *bool       `json:"buildable"`
	InQueue         *bool       `json:"inQueue"`
	QueueID         int64       `json:"queueId,omitempty"`
	ParameterNames  []string    `json:"parameterNames"`
	Scanned         int         `json:"scanned"`
	Limit           int         `json:"limit"`
	Unverified      int         `json:"unverified,omitempty"`
	Running         []int       `json:"running"`
	Latest          *RunSummary `json:"latest"`
	PreviousSuccess *RunSummary `json:"previousSuccess,omitempty"`
}

type RunSummary struct {
	Revisions     []string `json:"revisions,omitempty"`
	Number        int      `json:"number"`
	URL           string   `json:"url"`
	Building      bool     `json:"building"`
	Result        *string  `json:"result"`
	Timestamp     int64    `json:"timestamp"`
	ArtifactURLs  []string `json:"artifactUrls,omitempty"`
	MoreArtifacts bool     `json:"moreArtifacts,omitempty"`
}

// Keep untrusted action data separate from the returned structs. No parameter
// values, including those unrelated to the query, are returned or logged.
type historyRun struct {
	Build
	Actions []struct {
		LastBuiltRevision struct{ SHA1 string }
		Parameters        []struct {
			Name  string
			Value json.RawMessage
		}
	}
}

func (r historyRun) matches(filters url.Values) (match, unknown bool) {
	if len(filters) == 0 {
		return true, false
	}
	seen := make(map[string]bool, len(filters))
	for _, a := range r.Actions {
		for _, p := range a.Parameters {
			want, selected := filters[p.Name]
			if !selected {
				continue
			}
			if seen[p.Name] {
				unknown = true
			}
			seen[p.Name] = true
			var value string
			switch {
			case len(p.Value) == 0, string(p.Value) == "null", p.Value[0] == '[', p.Value[0] == '{':
				unknown = true
				continue
			case p.Value[0] == '"':
				if json.Unmarshal(p.Value, &value) != nil {
					unknown = true
					continue
				}
			default:
				value = string(p.Value)
			}
			if value != want[0] {
				return false, false
			}
		}
	}
	unknown = unknown || len(seen) != len(filters)
	return !unknown, unknown
}

func (c *Client) FindRuns(ctx context.Context, job string, filters url.Values, limit int) (*RunLookup, error) {
	return c.findRuns(ctx, job, filters, limit, false)
}

func (c *Client) findRuns(ctx context.Context, job string, filters url.Values, limit int, includeSCM bool) (*RunLookup, error) {
	path, err := JobPath(job)
	if err != nil {
		return nil, err
	}
	if limit < 1 || limit > 100 {
		return nil, errors.New("history limit must be 1..100")
	}
	for name, v := range filters {
		if name == "" || len(v) != 1 {
			return nil, errors.New("each filter needs one unique parameter name")
		}
	}
	fields := "number,building,result,timestamp,artifacts[relativePath]{0,6}"
	if len(filters) > 0 {
		fields += ",actions[lastBuiltRevision[SHA1],parameters[name,value]]"
	} else if includeSCM {
		fields += ",actions[lastBuiltRevision[SHA1]]"
	}
	tree := fmt.Sprintf("buildable,inQueue,queueItem[id],property[parameterDefinitions[name]],builds[%s]{0,%d}", fields, limit)
	var jobData struct {
		Buildable, InQueue *bool
		QueueItem          struct{ ID int64 }
		Property           []struct{ ParameterDefinitions []struct{ Name string } }
		Builds             []historyRun
	}
	res, err := c.GetJSONContext(ctx, path+"api/json?tree="+url.QueryEscape(tree), &jobData)
	if err != nil {
		return nil, err
	}
	if res.Truncated || jobData.Builds == nil || len(jobData.Builds) > limit {
		return nil, errors.New("incomplete or unexpected Jenkins history response")
	}
	summary := &RunLookup{SchemaVersion: "v1", Kind: "jenkins.run.lookup", Job: job,
		Buildable: jobData.Buildable, InQueue: jobData.InQueue, QueueID: jobData.QueueItem.ID,
		Scanned: len(jobData.Builds), Limit: limit, Running: []int{}}
	for _, prop := range jobData.Property {
		if prop.ParameterDefinitions != nil && summary.ParameterNames == nil {
			summary.ParameterNames = []string{}
		}
		for _, p := range prop.ParameterDefinitions {
			summary.ParameterNames = append(summary.ParameterNames, p.Name)
		}
	}
	var success *RunSummary
	for _, r := range jobData.Builds {
		if r.Number < 1 {
			return nil, errors.New("invalid Jenkins build number in history")
		}
		if r.Building {
			summary.Running = append(summary.Running, r.Number)
		}
		ok, unknown := r.matches(filters)
		if unknown {
			summary.Unverified++
		}
		if !ok {
			continue
		}
		r.addLinks(c, path)
		s := r.Summary()
		for _, a := range r.Actions {
			s.Revisions = addRevision(s.Revisions, a.LastBuiltRevision.SHA1)
		}
		if summary.Latest == nil || s.Number > summary.Latest.Number {
			summary.Latest = s
		}
		if !s.Building && s.Result != nil && *s.Result == "SUCCESS" && (success == nil || s.Number > success.Number) {
			success = s
		}
	}
	if success != summary.Latest {
		summary.PreviousSuccess = success
	}
	return summary, nil
}

// Summary limits inline links. Build retains the full archive listing.
func (b *Build) Summary() *RunSummary {
	s := &RunSummary{Number: b.Number, URL: b.URL, Timestamp: b.Timestamp, Result: b.Result, Building: b.Building}
	for _, a := range b.Artifacts {
		if len(s.ArtifactURLs) == 5 || a.URL == "" {
			s.MoreArtifacts = true
			continue
		}
		s.ArtifactURLs = append(s.ArtifactURLs, a.URL)
	}
	return s
}

// Derive links from the configured context, never a server-supplied host.
func (b *Build) addLinks(c *Client, path string) {
	base := fmt.Sprintf("%s%d/", path, b.Number)
	b.URL = c.BaseURL() + base
	for i, a := range b.Artifacts {
		b.Artifacts[i].URL = ""
		parts := strings.Split(a.RelativePath, "/")
		for j, p := range parts {
			parts[j] = url.PathEscape(p)
		}
		rel := strings.Join(parts, "/")
		if rel == "" || strings.HasPrefix(rel, "/") {
			continue
		}
		if u, err := c.resolve(base + "artifact/" + rel); err == nil {
			b.Artifacts[i].URL = u.String()
		}
	}
}
