package jenkins

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Only use IDs under the pinned build, never follow controller-supplied URLs.
var flowID = regexp.MustCompile(`^[0-9]{1,20}$`)

type flowNode struct {
	Stage
	ParentNodes []string
}

type FailedStep struct {
	StageID string   `json:"stageId"`
	Stage   string   `json:"stage"`
	Branch  string   `json:"branch,omitempty"`
	StepID  string   `json:"stepId"`
	Step    string   `json:"step"`
	Log     Evidence `json:"log"`
}

// Bound fan-out even on a large matrix. A FAILED step is evidence, not a
// root-cause verdict. In particular, never promote an aborted sibling.
func (c *Client) failedSteps(ctx context.Context, base string, raw []byte, budget int64) (Evidence, int64) {
	var run struct{ Stages []Stage }
	if json.Unmarshal(raw, &run) != nil {
		return Evidence{Status: "unknown", Reason: "unexpected Pipeline stage data"}, 0
	}
	// Optional detail requests must leave time to read the console.
	timeout := c.http.Timeout
	if deadline, ok := ctx.Deadline(); ok {
		timeout = min(timeout, time.Until(deadline)/2)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	const limit = 4
	base += "execution/node/"
	var steps []FailedStep
	var gap Evidence
	seen := make(map[string]bool)
	inspected := 0
	for _, stage := range run.Stages {
		if stage.Status != "FAILED" {
			continue
		}
		if inspected >= limit || len(steps) >= limit {
			gap = Evidence{Status: "truncated", Reason: "failed stage or step limit reached"}
			break
		}
		if !flowID.MatchString(stage.ID) {
			gap = Evidence{Status: "unknown", Reason: "invalid stage ID"}
			continue
		}
		inspected++
		var detail struct {
			ID             string
			StageFlowNodes []flowNode
		}
		res, err := c.GetJSONContext(ctx, base+stage.ID+"/wfapi/describe", &detail)
		if err != nil {
			gap = missingEvidence(res, err)
			continue
		}
		if detail.ID != stage.ID {
			gap = Evidence{Status: "unknown", Reason: "stage ID mismatch"}
			continue
		}
		nodes := make(map[string]flowNode)
		for _, node := range detail.StageFlowNodes {
			nodes[node.ID] = node
		}
		found := false
		for _, node := range detail.StageFlowNodes {
			if node.Status != "FAILED" || !flowID.MatchString(node.ID) || node.ID == stage.ID {
				continue
			}
			found = true
			if seen[node.ID] {
				continue
			}
			if len(steps) >= limit {
				gap = Evidence{Status: "truncated", Reason: "failed step limit reached"}
				break
			}
			seen[node.ID] = true
			steps = append(steps, FailedStep{
				StageID: stage.ID, Stage: c.Redact(stage.Name),
				StepID: node.ID, Step: c.Redact(node.Name),
				Branch: c.branchName(ctx, base, stage.ID, node, nodes),
			})
		}
		if !found {
			gap = Evidence{Status: "unavailable", Reason: "no failed step exposed by stage"}
		}
	}
	if len(steps) == 0 {
		return gap, 0
	}
	result := Evidence{Status: "available", Data: steps}
	if gap.Status != "" {
		result.Status, result.Reason = "truncated", gap.Reason
	}
	var used int64
	for i := range steps {
		share := (budget - used) / int64(len(steps)-i)
		log, size := c.stepLog(ctx, base, steps[i].StepID, share)
		steps[i].Log = log
		used += size
	}
	return result, used
}

// wfapi can omit the branch block from stageFlowNodes. Inspect at most
// one missing parent, and stop at joins or stage boundaries.
func (c *Client) branchName(ctx context.Context, base, stageID string, node flowNode, nodes map[string]flowNode) string {
	for depth := 0; depth <= len(nodes) && len(node.ParentNodes) == 1; depth++ {
		id := node.ParentNodes[0]
		if id == stageID || !flowID.MatchString(id) {
			break
		}
		parent, ok := nodes[id]
		if !ok {
			if _, err := c.GetJSONContext(ctx, base+id+"/wfapi/describe", &parent); err != nil || parent.ID != id {
				break
			}
		}
		if name, branch := strings.CutPrefix(parent.Name, "Branch: "); branch {
			return c.Redact(name)
		}
		if !ok {
			break
		}
		node = parent
	}
	return ""
}

func (c *Client) stepLog(ctx context.Context, base, id string, budget int64) (Evidence, int64) {
	if budget == 0 {
		return Evidence{Status: "truncated", Reason: "log budget exhausted"}, 0
	}
	var log struct {
		NodeID, Text string
		HasMore      bool
	}
	res, err := c.GetJSONContext(ctx, base+id+"/wfapi/log", &log)
	if err != nil {
		return missingEvidence(res, err), 0
	}
	if log.NodeID != id {
		return Evidence{Status: "unknown", Reason: "step log ID mismatch"}, 0
	}
	if log.Text == "" {
		return Evidence{Status: "unavailable", Reason: "no step output"}, 0
	}
	// Redact before slicing so an excerpt cannot expose a partial credential.
	text := c.Redact(log.Text)
	status := "available"
	if log.HasMore || int64(len(text)) > budget {
		status = "truncated"
	}
	if int64(len(text)) > budget {
		text = text[int64(len(text))-budget:]
		for len(text) > 0 && !utf8.RuneStart(text[0]) {
			text = text[1:]
		}
	}
	return Evidence{Status: status, Data: text}, int64(len(text))
}
