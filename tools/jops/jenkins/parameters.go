package jenkins

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
)

type ParameterHint struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
	Runs int    `json:"runs,omitempty"`
}
type ParameterReport struct {
	Kind              string          `json:"kind"`
	SchemaVersion     string          `json:"schemaVersion"`
	Job               string          `json:"job"`
	Source            string          `json:"source"`
	Parameters        []ParameterHint `json:"parameters"`
	Scanned           int             `json:"scanned,omitempty"`
	ConfigUnavailable bool            `json:"configUnavailable,omitempty"`
}

// Historical usage is only a hint. Never request historical values to infer names.
func (c *Client) Parameters(ctx context.Context, job, source string, limit int) (*ParameterReport, error) {
	if limit < 1 || limit > 100 || (source != "config" && source != "auto" && source != "history") {
		return nil, errors.New("expected --source auto, config or history and --limit 1..100")
	}
	path, err := JobPath(job)
	if err != nil {
		return nil, err
	}
	report := &ParameterReport{Kind: "jenkins.run.parameters", SchemaVersion: "v1", Job: job, Source: "config", Parameters: []ParameterHint{}}
	if source != "history" {
		cfg, err := c.InspectJob(ctx, job, nil)
		if err != nil {
			var status *HTTPError
			if source == "config" || !errors.As(err, &status) || (status.StatusCode != 403 && status.StatusCode != 404) {
				return nil, err
			}
			report.ConfigUnavailable = true
		} else if len(cfg.Parameters) > 0 || source == "config" {
			for _, p := range cfg.Parameters {
				report.Parameters = append(report.Parameters, ParameterHint{Name: p.Name, Type: p.Type})
			}
			return report, nil
		}
	}
	report.Source = "history"
	var data struct{ Builds []historyRun }
	tree := fmt.Sprintf("builds[actions[parameters[name]]]{0,%d}", limit)
	if _, err = c.GetJSONContext(ctx, path+"api/json?tree="+url.QueryEscape(tree), &data); err != nil {
		return nil, err
	}
	if data.Builds == nil || len(data.Builds) > limit {
		return nil, errors.New("incomplete or unexpected parameter history")
	}
	report.Scanned = len(data.Builds)
	counts := map[string]int{}
	for _, run := range data.Builds {
		seen := map[string]bool{}
		for _, a := range run.Actions {
			for _, p := range a.Parameters {
				if p.Name != "" && !seen[p.Name] {
					counts[p.Name]++
					seen[p.Name] = true
				}
			}
		}
	}
	for name, n := range counts {
		report.Parameters = append(report.Parameters, ParameterHint{Name: name, Runs: n})
	}
	sort.Slice(report.Parameters, func(i, j int) bool { return report.Parameters[i].Name < report.Parameters[j].Name })
	return report, nil
}
