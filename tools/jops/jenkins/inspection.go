package jenkins

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Read only known fields. Unknown plugins, inline scripts, credentials, hooks
// and remote URLs with embedded credentials must never be dumped to stdout.
type Parameter struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Default *string  `json:"default,omitempty"`
	Choices []string `json:"choices,omitempty"`
}
type JobConfig struct {
	SchemaVersion string      `json:"schemaVersion"`
	Kind          string      `json:"kind"`
	Job           string      `json:"job"`
	SHA           string      `json:"sha256"`
	FieldCount    int         `json:"fieldCount"`
	Definition    string      `json:"definition,omitempty"`
	SCM           string      `json:"scm,omitempty"`
	ScriptPath    string      `json:"scriptPath,omitempty"`
	Repositories  []string    `json:"repositories,omitempty"`
	Branches      []string    `json:"branches,omitempty"`
	Concurrent    *bool       `json:"concurrent"`
	Keep          string      `json:"numToKeep,omitempty"`
	AssignedNode  string      `json:"assignedNode,omitempty"`
	Parameters    []Parameter `json:"parameters"`
}

var privateName = regexp.MustCompile(`(?i)password|passphrase|passwd|credential|secret|key|token|auth|cookie|signature|private`)
var paramKey = regexp.MustCompile(`/parameterDefinitions\[\d+\]/([^/]+)ParameterDefinition\[\d+\]/name\[1\]$`)

func safeRepo(raw string) string {
	if strings.ContainsAny(raw, "?#\r\n") {
		return ""
	}
	if strings.HasPrefix(raw, "git@") {
		raw = strings.TrimPrefix(raw, "git@")
		if !strings.Contains(raw, "@") {
			return raw
		}
		return ""
	}
	u, e := url.Parse(raw)
	if e != nil || u.Host == "" || !slices.Contains([]string{"http", "https", "ssh", "git"}, u.Scheme) {
		return ""
	}
	u.User = nil
	return u.String()
}

func (c *Client) InspectJob(ctx context.Context, job string, show []string) (*JobConfig, error) {
	raw, e := c.Config(ctx, job)
	if e != nil {
		return nil, e
	}
	fields, e := XMLFields(raw)
	if e != nil {
		return nil, e
	}
	j := &JobConfig{SchemaVersion: "v1", Kind: "jenkins.config.inspection", Job: job, SHA: SHA(raw), FieldCount: len(fields), Parameters: []Parameter{}}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := fields[k]
		switch {
		case strings.HasSuffix(k, "/definition[1]/@class"):
			j.Definition = v
		case strings.HasSuffix(k, "/scm[1]/@class"):
			j.SCM = v
		case strings.HasSuffix(k, "/definition[1]/scriptPath[1]"):
			j.ScriptPath = v
		case strings.HasSuffix(k, "/url[1]") && strings.Contains(k, "/userRemoteConfigs[1]/"):
			if r := safeRepo(v); r != "" {
				j.Repositories = append(j.Repositories, r)
			}
		case strings.Contains(k, "/branches[1]/hudson.plugins.git.BranchSpec[") && strings.HasSuffix(k, "/name[1]"):
			j.Branches = append(j.Branches, v)
		case strings.HasSuffix(k, "/concurrentBuild[1]") || strings.HasSuffix(k, ".DisableConcurrentBuildsJobProperty[1]"):
			b := v == "true"
			j.Concurrent = &b
		case strings.HasSuffix(k, "/numToKeep[1]"):
			j.Keep = v
		case strings.HasSuffix(k, "/assignedNode[1]"):
			j.AssignedNode = v
		case paramKey.MatchString(k):
			typ := paramKey.FindStringSubmatch(k)[1]
			typ = typ[strings.LastIndex(typ, ".")+1:]
			p := Parameter{Name: v, Type: typ}
			base := strings.TrimSuffix(k, "/name[1]")
			if !privateName.MatchString(v) {
				switch typ {
				case "Boolean", "String":
					if typ == "Boolean" || slices.Contains(show, v) {
						val, ok := fields[base+"/defaultValue[1]"]
						if ok {
							p.Default = &val
						}
					}
				case "Choice":
					for i := 1; i <= len(fields); i++ {
						opt, ok := fields[fmt.Sprintf("%s/choices[1]/string[%d]", base, i)]
						if !ok {
							opt, ok = fields[fmt.Sprintf("%s/choices[1]/a[1]/string[%d]", base, i)]
						}
						if !ok {
							break
						}
						p.Choices = append(p.Choices, opt)
					}
					if len(p.Choices) > 0 {
						p.Default = &p.Choices[0]
					}
				}
			}
			j.Parameters = append(j.Parameters, p)
		}
	}
	return j, nil
}

func loadXML(p string) (map[string]string, string, error) {
	data, e := os.ReadFile(p)
	if e != nil {
		return nil, "", e
	}
	f, e := XMLFields(data)
	return f, SHA(data), e
}

// ReviewFile returns only fixed categories and explicit boolean settings.
// Unknown plugin semantics and omitted fields must not look like safe defaults.
func ReviewFile(p string) (map[string]any, error) {
	fields, digest, err := loadXML(p)
	if err != nil {
		return nil, err
	}
	const root = "/flow-definition[1]"
	if _, ok := fields[root]; !ok {
		return nil, errors.New("expected a Pipeline flow-definition")
	}
	for _, repeated := range []string{"/definition[2]", "/disabled[2]", "/definition[1]/sandbox[2]", "/definition[1]/lightweight[2]"} {
		if _, ok := fields[root+repeated]; ok {
			return nil, errors.New("ambiguous Pipeline configuration: repeated setting")
		}
	}
	result := map[string]any{"schemaVersion": "v1", "kind": "jenkins.pipeline.review", "sha256": digest, "definition": "unknown"}
	boolean := func(name, path string) {
		if value := strings.TrimSpace(fields[root+path]); value == "true" || value == "false" {
			result[name] = value == "true"
		}
	}
	boolean("disabled", "/disabled[1]")
	switch fields[root+"/definition[1]/@class"] {
	case "org.jenkinsci.plugins.workflow.cps.CpsFlowDefinition":
		result["definition"] = "inline"
		boolean("sandbox", "/definition[1]/sandbox[1]")
	case "org.jenkinsci.plugins.workflow.cps.CpsScmFlowDefinition":
		result["definition"] = "scm"
		boolean("lightweight", "/definition[1]/lightweight[1]")
	}
	return result, nil
}

func FileDiff(a, b string) (map[string]any, error) {
	x, first, e := loadXML(a)
	if e != nil {
		return nil, e
	}
	y, second, e := loadXML(b)
	if e != nil {
		return nil, e
	}
	return map[string]any{"schemaVersion": "v1", "kind": "jenkins.config.diff", "beforeSha": first, "afterSha": second, "changes": Diff(x, y)}, nil
}

type NodeInfo struct {
	Name      string `json:"displayName"`
	Offline   *bool  `json:"offline"`
	Temporary bool   `json:"temporarilyOffline"`
	Count     int    `json:"numExecutors"`
	Labels    []struct {
		Name string `json:"name"`
	} `json:"assignedLabels"`
	Executors []struct {
		Idle *bool `json:"idle"`
	} `json:"executors"`
}

type NodeSummary struct {
	Name      string   `json:"name"`
	Labels    []string `json:"labels,omitempty"`
	State     string   `json:"state"`
	Executors int      `json:"executors"`
	Idle      int      `json:"idle"`
}

func (c *Client) Nodes(ctx context.Context, selectors []string) ([]NodeSummary, []string, error) {
	var data struct{ Computer []NodeInfo }
	_, e := c.GetJSONContext(ctx, "computer/api/json?tree=computer[displayName,offline,temporarilyOffline,numExecutors,assignedLabels[name],executors[idle]]", &data)
	if e != nil {
		return nil, nil, e
	}
	if data.Computer == nil {
		return nil, nil, errors.New("node inventory unavailable")
	}
	nodes := []NodeSummary{}
	found := map[string]bool{}
	for _, n := range data.Computer {
		s := NodeSummary{Name: n.Name, State: "unknown", Executors: n.Count}
		for _, label := range n.Labels {
			s.Labels = append(s.Labels, label.Name)
		}
		include := len(selectors) == 0
		for _, sel := range selectors {
			if n.Name == sel || slices.Contains(s.Labels, sel) {
				include = true
				found[sel] = true
			}
		}
		if !include {
			continue
		}
		known := n.Offline != nil && len(n.Executors) == n.Count
		for _, ex := range n.Executors {
			if ex.Idle == nil {
				known = false
			} else if *ex.Idle {
				s.Idle++
			}
		}
		switch {
		case n.Temporary:
			s.State = "temporarily-offline"
		case n.Offline != nil && *n.Offline:
			s.State = "offline"
		case !known:
			s.Idle = -1
		case n.Count == 0:
			s.State = "no-executors"
		case s.Idle == 0:
			s.State = "busy"
		default:
			s.State = "idle"
		}
		nodes = append(nodes, s)
	}
	missing := []string{}
	for _, sel := range selectors {
		if !found[sel] {
			missing = append(missing, sel)
		}
	}
	return nodes, missing, nil
}

func (c *Client) AuthCheck(ctx context.Context, job string, connection bool) (map[string]any, error) {
	v := map[string]any{"schemaVersion": "v1", "kind": "jenkins.auth.check", "authenticated": false, "tls": c.baseURL.Scheme == "https", "writeAccess": "unknown"}
	var who struct {
		Authenticated bool
		Anonymous     bool
		Name          string
	}
	_, err := c.GetJSONContext(ctx, "whoAmI/api/json?tree=authenticated,anonymous,name", &who)
	if connection {
		v["kind"] = "jenkins.connection.test"
		var meta struct{ NumExecutors *int }
		r, e := c.GetJSONContext(ctx, "api/json?tree=numExecutors", &meta)
		v["apiReadable"] = e == nil && meta.NumExecutors != nil
		if r != nil {
			v["version"] = r.Header.Get("X-Jenkins")
		}
		if e != nil {
			err = errors.Join(err, e)
		} else if meta.NumExecutors == nil {
			err = errors.Join(err, errors.New("controller API not verified"))
		}
	}
	who.Authenticated = who.Authenticated && !who.Anonymous && who.Name != ""
	v["authenticated"] = who.Authenticated
	if who.Authenticated {
		v["identity"] = who.Name
	}
	if err != nil {
		return v, err
	}
	if !who.Authenticated {
		return v, errors.New("Jenkins did not confirm an authenticated identity")
	}
	if c.username != "" && !strings.EqualFold(who.Name, c.username) {
		return v, errors.New("authenticated identity differs from requested username")
	}
	if job != "" {
		path, e := JobPath(job)
		if e != nil {
			return v, e
		}
		var info struct{ FullName string }
		_, e = c.GetJSONContext(ctx, path+"api/json?tree=fullName", &info)
		v["job"] = job
		v["jobReadable"] = e == nil && info.FullName == job
		if e != nil {
			return v, e
		}
		if info.FullName != job {
			return v, errors.New("job identity mismatch")
		}
		_, e = c.Config(ctx, job)
		v["configReadable"] = e == nil
	}
	return v, nil
}

func (c *Client) Preflight(ctx context.Context, job string, filters url.Values, limit int, selectors, show []string) (map[string]any, error) {
	lookup, e := c.findRuns(ctx, job, filters, HistoryPage{Limit: limit}, true)
	if e != nil {
		return nil, e
	}
	unknown := []string{"buildPermission"}
	if lookup.Latest == nil || len(lookup.Latest.Revisions) == 0 {
		unknown = append(unknown, "latestMatchingRevision")
	}
	for name := range filters {
		show = append(show, name)
	}
	result := map[string]any{"schemaVersion": "v1", "kind": "jenkins.run.preflight", "lookup": lookup}
	config, e := c.InspectJob(ctx, job, show)
	if e != nil {
		unknown = append(unknown, "jobConfig")
	} else {
		result["config"] = config
		var mismatches []string
		for name, values := range filters {
			found := false
			for _, p := range config.Parameters {
				if p.Name != name {
					continue
				}
				found = true
				scalar := p.Type == "Choice" || p.Type == "Boolean" || p.Type == "String"
				badChoice := len(p.Choices) > 0 && !slices.Contains(p.Choices, values[0])
				badBoolean := p.Type == "Boolean" && values[0] != "true" && values[0] != "false"
				if (scalar && len(values) > 1) || badChoice || badBoolean {
					mismatches = append(mismatches, name)
				}
			}
			if !found {
				mismatches = append(mismatches, name)
			}
		}
		if len(mismatches) > 0 {
			sort.Strings(mismatches)
			result["parameterMismatches"] = mismatches
		}
		if len(selectors) == 0 && config.AssignedNode != "" {
			selectors = []string{config.AssignedNode}
		}
	}
	if len(selectors) == 0 {
		unknown = append(unknown, "requiredNodes")
	} else {
		nodes, missing, err := c.Nodes(ctx, selectors)
		if err != nil {
			unknown = append(unknown, "nodes")
		} else {
			result["nodes"] = nodes
			result["missingNodes"] = missing
		}
	}
	if lookup.InQueue == nil || lookup.Buildable == nil {
		unknown = append(unknown, "jobStatus")
	}
	result["unverified"] = unknown
	return result, nil
}

// Doctor never executes code on the node or enumerates its environment.
func (c *Client) DiagnoseNodes(ctx context.Context, selectors []string) (map[string]any, error) {
	nodes, missing, e := c.Nodes(ctx, selectors)
	if e != nil {
		return nil, e
	}
	issues := []string{}
	for _, n := range nodes {
		if n.State != "idle" {
			issues = append(issues, n.Name+": "+n.State)
		}
	}
	for _, s := range missing {
		issues = append(issues, s+": missing or not visible")
	}
	return map[string]any{"schemaVersion": "v1", "kind": "jenkins.node.doctor", "nodes": nodes, "missingNodes": missing, "findings": issues, "unverified": []string{"agentToolchain", "workspacePermissions"}}, nil
}
