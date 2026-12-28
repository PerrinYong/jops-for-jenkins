package jenkins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// JobPath accepts Jenkins full names. A branch literally named feature/x must
// be supplied as the Jenkins item name feature%2Fx, then escaped again for HTTP.
func JobPath(name string) (string, error) {
	parts := strings.Split(name, "/")
	for i, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\\\r\n\x00") {
			return "", errors.New("invalid Jenkins full job name")
		}
		parts[i] = "job/" + url.PathEscape(part)
	}
	return strings.Join(parts, "/") + "/", nil
}

type Build struct {
	Class     string     `json:"_class,omitempty"`
	URL       string     `json:"url,omitempty"`
	Number    int        `json:"number"`
	QueueID   int64      `json:"queueId"`
	Building  bool       `json:"building"`
	Result    *string    `json:"result"`
	Timestamp int64      `json:"timestamp"`
	Duration  int64      `json:"duration"`
	BuiltOn   string     `json:"builtOn"`
	Artifacts []Artifact `json:"artifacts"`
}
type Artifact struct {
	URL          string `json:"url,omitempty"`
	FileName     string `json:"fileName"`
	RelativePath string `json:"relativePath"`
}
type QueueItem struct {
	ID         int64  `json:"id"`
	Cancelled  bool   `json:"cancelled"`
	Why        string `json:"why"`
	Executable *struct {
		Number int `json:"number"`
	} `json:"executable"`
}
type Ticket struct {
	SchemaVersion string `json:"schemaVersion"`
	Kind          string `json:"kind"`
	Controller    string `json:"controller"`
	Job           string `json:"job"`
	QueueID       int64  `json:"queueId"`
	Build         int    `json:"build"`
}

func (c *Client) Trigger(ctx context.Context, job string, params url.Values) (*Ticket, error) {
	path, err := JobPath(job)
	if err != nil {
		return nil, err
	}
	endpoint := path + "build"
	if len(params) > 0 {
		endpoint = path + "buildWithParameters"
	}
	res, err := c.Do(Request{Context: ctx, Method: http.MethodPost, Endpoint: endpoint, Header: http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, Body: []byte(params.Encode())})
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusCreated {
		return nil, NewHTTPError(res)
	}
	location, err := c.RelativeLocation(res.Header.Get("Location"))
	if err != nil {
		return nil, errors.New("build accepted but queue Location is invalid; do not trigger again")
	}
	parts := strings.Split(strings.Trim(location, "/"), "/")
	if len(parts) != 3 || parts[0] != "queue" || parts[1] != "item" {
		return nil, errors.New("build accepted but queue Location is missing; inspect queue before retrying")
	}
	id, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || id < 1 {
		return nil, errors.New("build accepted but queue ID is invalid")
	}
	return &Ticket{SchemaVersion: "v1", Kind: "jenkins.run", Controller: c.BaseURL(), Job: job, QueueID: id}, nil
}

func (c *Client) Build(ctx context.Context, job string, number int) (*Build, error) {
	if number < 1 {
		return nil, errors.New("build number must be positive")
	}
	return c.InspectBuild(ctx, job, number)
}

// InspectBuild resolves lastBuild only when number is zero. Callers must pin
// later reads to the returned number. Ticket tracking always uses Build.
func (c *Client) InspectBuild(ctx context.Context, job string, number int) (*Build, error) {
	selector := strconv.Itoa(number)
	if number == 0 {
		selector = "lastBuild"
	}
	path, err := JobPath(job)
	if err != nil {
		return nil, err
	}
	var build Build
	_, err = c.GetJSONContext(ctx, fmt.Sprintf("%s%s/api/json?tree=number,queueId,building,result,timestamp,duration,builtOn,artifacts[fileName,relativePath]", path, selector), &build)
	if err != nil {
		return nil, err
	}
	if build.Number < 1 || (number != 0 && build.Number != number) {
		return nil, errors.New("Jenkins build response does not match requested number")
	}
	build.addLinks(c, path)
	return &build, nil
}

// Watch mutates only the local ticket. No timeout or HTTP error cancels the
// server-side build. Persist events to resume by queueId/build without retrigger.
func (c *Client) Watch(ctx context.Context, ticket *Ticket, interval time.Duration, emit func(any) error) (result *Build, watchErr error) {
	if ticket == nil || emit == nil || ticket.Controller != c.BaseURL() || ticket.SchemaVersion != "v1" || ticket.Kind != "jenkins.run" || ticket.Build < 0 || ticket.QueueID < 0 || (ticket.Build == 0 && ticket.QueueID == 0) || interval <= 0 {
		return nil, errors.New("invalid run ticket, controller mismatch or poll interval")
	}
	path, err := JobPath(ticket.Job)
	if err != nil {
		return nil, err
	}
	emitFailed := false
	emitEvent := func(state string, build *Build, why string) error {
		// Snapshot identity now: callbacks may retain events after Watch returns.
		event := map[string]any{"schemaVersion": "v1", "kind": "jenkins.run.event", "state": state, "ticket": *ticket}
		if build != nil {
			event["build"] = build
		}
		if why != "" {
			event["why"] = c.Redact(why)
		}
		err := emit(event)
		emitFailed = err != nil
		return err
	}
	// Save even a user-supplied job/build before the first network request.
	if err := emitEvent("watching", nil, ""); err != nil {
		return nil, err
	}
	terminalState := "interrupted"
	confirmUnstable := false
	defer func() {
		if watchErr != nil && !emitFailed {
			if eventErr := emitEvent(terminalState, nil, watchErr.Error()); eventErr != nil {
				watchErr = errors.Join(watchErr, eventErr)
			}
		}
	}()
	for {
		if ticket.Build == 0 {
			var q QueueItem
			res, err := c.GetJSONContext(ctx, fmt.Sprintf("queue/item/%d/api/json", ticket.QueueID), &q)
			if err != nil {
				if res == nil || res.StatusCode != 404 {
					return nil, err
				}
				// Queue items expire. Search bounded history by queueId, never guess
				// lastBuild: another user may have triggered a concurrent run.
				var history struct {
					Builds []Build `json:"builds"`
				}
				_, err = c.GetJSONContext(ctx, path+"api/json?tree=builds[number,queueId]{0,100}", &history)
				if err != nil {
					return nil, err
				}
				for _, b := range history.Builds {
					if b.QueueID == ticket.QueueID {
						ticket.Build = b.Number
						break
					}
				}
				if ticket.Build == 0 {
					return nil, errors.New("queue item missing and no matching queueId in last 100 builds; outcome unknown, do not retrigger")
				}
			} else {
				if q.ID != ticket.QueueID {
					return nil, errors.New("Jenkins queue response does not match ticket")
				}
				if q.Cancelled {
					terminalState = "cancelled"
					return nil, errors.New("queued build was cancelled")
				}
				if q.Executable != nil {
					if q.Executable.Number < 1 {
						return nil, errors.New("queue executable has no valid build number")
					}
					ticket.Build = q.Executable.Number
				}
				if err := emitEvent("queue", nil, q.Why); err != nil {
					return nil, err
				}
			}
			// Expired queue recovery must persist its mapping BEFORE requesting
			// the build, which may fail during a restart or permission change.
			if ticket.Build > 0 {
				if err := emitEvent("resolved", nil, ""); err != nil {
					return nil, err
				}
			}
		}
		if ticket.Build > 0 {
			b, err := c.Build(ctx, ticket.Job, ticket.Build)
			if err != nil {
				return nil, err
			}
			if ticket.QueueID > 0 && b.QueueID != ticket.QueueID {
				return nil, errors.New("build queueId does not match ticket")
			}
			state := "running"
			if !b.Building && b.Result != nil {
				// JUnit can set UNSTABLE before WorkflowRun finishes publishing
				// the final result and duration. Re-read this build once. A real
				// zero-duration UNSTABLE must still terminate.
				if !confirmUnstable && *b.Result == "UNSTABLE" && b.Duration == 0 {
					confirmUnstable = true
					if err := Pause(ctx, 250*time.Millisecond); err != nil {
						return nil, err
					}
					continue
				}
				state = "completed"
			} else {
				confirmUnstable = false
			}
			if err := emitEvent(state, b, ""); err != nil {
				return nil, err
			}
			if state == "completed" {
				return b, nil
			}
		}
		if err := Pause(ctx, interval); err != nil {
			return nil, err
		}
	}
}

type LogChunk struct {
	SchemaVersion string `json:"schemaVersion"`
	Kind          string `json:"kind"`
	Start         int64  `json:"start"`
	Next          int64  `json:"next"`
	ServerEnd     int64  `json:"serverEnd"`
	More          bool   `json:"more"`
	Truncated     bool   `json:"truncated"`
	Text          string `json:"text"`
}

func (c *Client) Log(ctx context.Context, job string, number int, start, limit int64) (*LogChunk, error) {
	path, err := JobPath(job)
	if err != nil {
		return nil, err
	}
	if number < 1 || start < 0 || limit < 1 || limit > DefaultMaxBytes {
		return nil, errors.New("invalid build, offset or log byte budget")
	}
	res, err := c.Do(Request{Context: ctx, Endpoint: fmt.Sprintf("%s%d/logText/progressiveText?start=%d", path, number, start), MaxBytes: limit, AllowTruncated: true})
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		return nil, NewHTTPError(res)
	}
	next, err := strconv.ParseInt(res.Header.Get("X-Text-Size"), 10, 64)
	if err != nil || next < start {
		return nil, errors.New("invalid Jenkins progressive log cursor")
	}
	// X-Text-Size represents server byte offsets, not rendered/decoded text.
	// When truncated, retaining start prevents silently skipping unseen bytes.
	serverEnd := next
	if res.Truncated {
		next = start
	}
	return &LogChunk{"v1", "jenkins.log", start, next, serverEnd, res.Header.Get("X-More-Data") == "true", res.Truncated, c.Redact(string(res.Body))}, nil
}

// Tail probes X-Text-Size with one byte of response, then asks Jenkins for
// the suffix. Both network reads and returned text are bounded, even for GB logs.
func (c *Client) Tail(ctx context.Context, job string, number int, budget int64) (*LogChunk, error) {
	probe, err := c.Log(ctx, job, number, 0, 1)
	if err != nil {
		return nil, err
	}
	start := probe.ServerEnd - budget
	if start < 0 {
		start = 0
	}
	return c.Log(ctx, job, number, start, budget)
}

type Evidence struct {
	Plugin     *PluginStatus `json:"plugin,omitempty"`
	Finding    string        `json:"finding,omitempty"`
	Fallback   string        `json:"fallback,omitempty"`
	Status     string        `json:"status"`
	HTTPStatus int           `json:"httpStatus,omitempty"`
	Data       any           `json:"data,omitempty"`
	Reason     string        `json:"reason,omitempty"`
}
type Bundle struct {
	SchemaVersion string              `json:"schemaVersion"`
	Kind          string              `json:"kind"`
	Controller    string              `json:"controller"`
	Job           string              `json:"job"`
	Number        int                 `json:"number"`
	CollectedAt   string              `json:"collectedAt"`
	Build         *Build              `json:"build"`
	Sources       map[string]Evidence `json:"sources"`
}

func (c *Client) Diagnose(ctx context.Context, job string, number int, budget int64) (*Bundle, error) {
	b, err := c.InspectBuild(ctx, job, number)
	if err != nil {
		return nil, err
	}
	path, _ := JobPath(job)
	number = b.Number
	base := fmt.Sprintf("%s%d/", path, number)
	bundle := &Bundle{"v1", "jenkins.evidence", c.BaseURL(), job, number, time.Now().UTC().Format(time.RFC3339), b, map[string]Evidence{}}
	// Explicit field selection excludes build parameter values, changeset text,
	// full node environment and arbitrary plugin actions.
	read := func(name, endpoint string) []byte {
		var data any
		res, err := c.GetJSONContext(ctx, base+endpoint, &data)
		if err != nil {
			bundle.Sources[name] = missingEvidence(res, err)
			return nil
		}
		bundle.Sources[name] = Evidence{Status: "available", Data: data}
		return res.Body
	}
	var run struct{ Stages []Stage }
	if b.nonPipeline() {
		bundle.Sources["stages"] = notPipeline()
	} else if raw := read("stages", "wfapi/describe"); raw != nil {
		e := bundle.Sources["stages"]
		if json.Unmarshal(raw, &run) != nil || !validStages(run.Stages) {
			e = Evidence{Status: "unknown", Reason: "unexpected Pipeline stage data"}
		} else {
			e.Plugin = &PluginStatus{ID: "pipeline-rest-api", State: "active"}
			e.Finding = "noFailedStages"
			if len(run.Stages) == 0 {
				e.Finding = "noStages"
			}
			for _, stage := range run.Stages {
				if stage.Status == "FAILED" {
					e.Finding = "failedStages"
					break
				}
			}
		}
		bundle.Sources["stages"] = e
	}
	read("tests", "testReport/api/json?tree=failCount,skipCount,passCount,suites[cases[className,name,status,errorDetails]]")
	// Reserve at least half the log budget for the original console fallback.
	if bundle.Sources["stages"].Finding == "failedStages" && budget == 1 {
		bundle.Sources["failedSteps"] = Evidence{Status: "unavailable", Reason: "log budget too small for step logs"}
	}
	if bundle.Sources["stages"].Finding == "failedStages" && budget > 1 && budget <= DefaultMaxBytes {
		steps, used := c.failedSteps(ctx, base, run.Stages, budget/2)
		if steps.Status != "" {
			bundle.Sources["failedSteps"] = steps
			budget -= used
		}
	}
	log, err := c.Tail(ctx, job, number, budget)
	if err != nil {
		bundle.Sources["log"] = Evidence{Status: "unknown", Reason: err.Error()}
	} else {
		status := "available"
		if log.Truncated {
			status = "truncated"
		}
		bundle.Sources["log"] = Evidence{Status: status, Data: log}
	}
	c.explainGaps(ctx, bundle.Sources)
	for _, k := range []string{"stages", "tests", "failedSteps"} {
		if e, ok := bundle.Sources[k]; ok && e.Status != "available" {
			e.Fallback = "sources.log"
			bundle.Sources[k] = e
		}
	}
	return bundle, nil
}

func (b *Build) nonPipeline() bool {
	switch b.Class {
	case "hudson.model.FreeStyleBuild", "hudson.matrix.MatrixBuild", "hudson.matrix.MatrixRun", "hudson.maven.MavenModuleSetBuild", "hudson.maven.MavenBuild":
		return true
	}
	return false
}

func notPipeline() Evidence {
	return Evidence{Status: "unavailable", Finding: "notApplicable", Reason: "not a Pipeline build", Plugin: &PluginStatus{ID: "pipeline-rest-api", State: "notApplicable"}}
}

func validStages(stages []Stage) bool {
	if stages == nil {
		return false
	}
	for _, s := range stages {
		if s.Status == "" {
			return false
		}
	}
	return true
}

func missingEvidence(res *Response, err error) Evidence {
	item := Evidence{Status: "unknown", Reason: err.Error()}
	if res != nil {
		item.HTTPStatus = res.StatusCode
		switch res.StatusCode {
		case 401, 403:
			item.Status = "inaccessible"
		case 404:
			item.Status = "unavailable"
		}
	}
	return item
}
