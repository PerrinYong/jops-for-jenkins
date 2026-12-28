package jenkins

import (
	"context"
	"errors"
	"time"
)

type Plugin struct {
	ShortName string `json:"shortName"`
	Version   string `json:"version"`
	Active    *bool  `json:"active"`
	Enabled   *bool  `json:"enabled"`
}

type PluginInventory struct {
	Plugins []Plugin `json:"plugins"`
}

type PluginStatus struct {
	ID      string `json:"id"`
	State   string `json:"state"`
	Version string `json:"version,omitempty"`
	Next    string `json:"next,omitempty"`
}

// A 404 from a build endpoint is not an inventory. Keep missing fields
// distinct from explicit false, and never infer absence from a partial list.
func (c *Client) Plugins(ctx context.Context) (PluginInventory, Evidence) {
	var list PluginInventory
	res, err := c.GetJSONContext(ctx, "pluginManager/api/json?tree=plugins[shortName,version,active,enabled]", &list)
	if err == nil && (res.StatusCode != 200 || res.Truncated || list.Plugins == nil) {
		err = errors.New("incomplete plugin inventory response")
	}
	seen := make(map[string]bool)
	for _, p := range list.Plugins {
		if p.ShortName == "" || seen[p.ShortName] {
			err = errors.New("invalid plugin inventory")
			break
		}
		seen[p.ShortName] = true
	}
	if err != nil {
		e := missingEvidence(res, err)
		if e.Status != "inaccessible" {
			e.Status = "unknown"
		}
		return PluginInventory{}, e
	}
	return list, Evidence{Status: "available", Data: list}
}

func (list PluginInventory) Status(id string, access string) PluginStatus {
	s := PluginStatus{ID: id, State: "unknown", Next: "ask an administrator to verify plugin inventory"}
	if access == "inaccessible" {
		s.State = access
	}
	if access != "available" || list.Plugins == nil {
		return s
	}
	for _, p := range list.Plugins {
		if p.ShortName != id {
			continue
		}
		s.Version = p.Version
		switch {
		case p.Enabled != nil && !*p.Enabled:
			s.State, s.Next = "disabled", "review enablement and pending restart with administrator"
		case p.Active != nil && !*p.Active:
			s.State, s.Next = "inactive", "check dependencies, load errors and pending restart"
		case p.Active != nil && p.Enabled != nil:
			s.State, s.Next = "active", ""
		}
		return s
	}
	s.State, s.Next = "absent", "preview with jops plugin install "+id+" or ask the controller administrator"
	return s
}

// One compact, time-bounded inventory read for all gaps in this operation.
func (c *Client) PluginStates(ctx context.Context, ids ...string) []PluginStatus {
	if len(ids) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	list, access := c.Plugins(ctx)
	var states []PluginStatus
	for _, id := range ids {
		states = append(states, list.Status(id, access.Status))
	}
	return states
}

func (c *Client) explainGaps(ctx context.Context, sources map[string]Evidence) {
	var ids, keys []string
	for key, id := range map[string]string{"stages": "pipeline-rest-api", "tests": "junit", "jcasc": "configuration-as-code"} {
		e, ok := sources[key]
		if !ok || e.Plugin != nil || e.Status == "available" {
			continue
		}
		if e.Status == "inaccessible" {
			e.Plugin = &PluginStatus{ID: id, State: "unknown", Next: "check endpoint access before considering installation"}
			sources[key] = e
			continue
		}
		ids = append(ids, id)
		keys = append(keys, key)
	}
	for i, state := range c.PluginStates(ctx, ids...) {
		key := keys[i]
		e := sources[key]
		if state.State == "active" {
			state.Next = "check endpoint routing, compatibility and access"
			if key == "tests" && e.HTTPStatus == 404 {
				state.Next = "check whether this build published JUnit results"
			}
		}
		e.Plugin = &state
		sources[key] = e
	}
}

func (c *Client) JCasCFailure(ctx context.Context, res *Response, err error) map[string]any {
	sources := map[string]Evidence{"jcasc": missingEvidence(res, err)}
	c.explainGaps(ctx, sources)
	return map[string]any{"schemaVersion": "v1", "kind": "jenkins.jcasc.unavailable", "source": sources["jcasc"]}
}

// Only dependency IDs used by JOps. Never accept CLI flags, URLs, files,
// versions, stdin, restart or arbitrary Update Center entries.
func supportedPlugin(id string) bool {
	switch id {
	case "pipeline-rest-api", "junit", "configuration-as-code", "workflow-job", "workflow-cps", "git", "git-client":
		return true
	}
	return false
}

type InstallReceipt struct {
	SchemaVersion string       `json:"schemaVersion"`
	Kind          string       `json:"kind"`
	Controller    string       `json:"controller"`
	Plugin        PluginStatus `json:"plugin"`
	Status        string       `json:"status"`
	Next          string       `json:"next"`
}

func (c *Client) InstallPlugin(ctx context.Context, id string, apply bool, load func() (NodeTools, error)) (*InstallReceipt, error) {
	if !supportedPlugin(id) {
		return nil, errors.New("expected a supported Jenkins plugin ID; see jops help plugin install")
	}
	r := &InstallReceipt{SchemaVersion: "v1", Kind: "jenkins.plugin.install", Controller: c.BaseURL(), Plugin: c.PluginStates(ctx, id)[0], Status: "blocked"}
	switch r.Plugin.State {
	case "active":
		r.Status, r.Next = "unchanged", "repeat the original read on the same target"
		return r, nil
	case "absent":
		r.Plugin.Next = ""
		r.Status, r.Next = "planned", "confirm controller, plugin and Update Center dependency changes before --apply. No restart"
		if !apply {
			return r, nil
		}
	default:
		r.Next = r.Plugin.Next
		return r, errors.New("installation requires confirmed absence; check plugin state with administrator")
	}
	r.Status, r.Next = "blocked", "ask an administrator to check CLI trust, access and deployment policy"
	tools, err := load()
	if err != nil {
		return r, err
	}
	if err = tools.Check(c.BaseURL()); err != nil {
		return r, err
	}
	if !c.HasCredentials() {
		return r, errors.New("official CLI requires an authenticated connection")
	}
	_, err = c.officialCommand(ctx, tools, "install-plugin", id, nil)
	r.Plugin = c.PluginStates(ctx, id)[0]
	r.Status, r.Next = "verification-required", "check plugin manager, dependencies and pending restart with administrator. Do not retry automatically"
	r.Plugin.Next = ""
	if err != nil {
		return r, err
	}
	if r.Plugin.State != "active" {
		return r, errors.New("plugin activation not confirmed")
	}
	r.Status, r.Next = "verified", "repeat the original read on the same target"
	return r, nil
}
