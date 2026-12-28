package jenkins

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
)

func SHA(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }

// XMLFields preserves element order and all attributes, including unknown
// plugin fields. Whitespace-only indentation is ignored, script text is not.
func XMLFields(data []byte) (map[string]string, error) {
	// XStream emits XML 1.1 declarations; Go encoding/xml only accepts 1.0.
	// Parse the shared character subset without changing the stored bytes/SHA.
	// XML 1.1-only control-character references remain a reported parse error.
	if bytes.HasPrefix(data, []byte("<?xml ")) {
		if end := bytes.Index(data, []byte("?>")); end >= 0 {
			decl := string(data[:end+2])
			decl = strings.Replace(decl, "version='1.1'", "version='1.0'", 1)
			decl = strings.Replace(decl, `version="1.1"`, `version="1.0"`, 1)
			data = append([]byte(decl), data[end+2:]...)
		}
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	fields := map[string]string{}
	type frame struct {
		path   string
		counts map[string]int
		text   strings.Builder
	}
	stack := []*frame{{counts: map[string]int{}}}
	roots := 0
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("invalid configuration XML")
		}
		switch t := token.(type) {
		case xml.Directive:
			return nil, errors.New("XML directives and DTDs are not supported")
		case xml.StartElement:
			if t.Name.Space != "" {
				return nil, errors.New("XML namespaces are not supported")
			}
			if len(stack) == 1 {
				roots++
			}
			parent := stack[len(stack)-1]
			parent.counts[t.Name.Local]++
			path := fmt.Sprintf("%s/%s[%d]", parent.path, t.Name.Local, parent.counts[t.Name.Local])
			fields[path] = ""
			for _, a := range t.Attr {
				fields[path+"/@"+a.Name.Local] = a.Value
			}
			stack = append(stack, &frame{path: path, counts: map[string]int{}})
		case xml.CharData:
			if len(stack) == 1 && strings.TrimSpace(string(t)) != "" {
				return nil, errors.New("text outside XML root")
			}
			stack[len(stack)-1].text.Write(t)
		case xml.EndElement:
			f := stack[len(stack)-1]
			s := f.text.String()
			if strings.TrimSpace(s) != "" {
				fields[f.path] = s
			}
			stack = stack[:len(stack)-1]
		}
	}
	if roots != 1 || len(stack) != 1 {
		return nil, errors.New("configuration XML must have exactly one root")
	}
	return fields, nil
}

type Change struct {
	Path      string `json:"path"`
	Operation string `json:"operation"`
	BeforeSHA string `json:"beforeSha,omitempty"`
	AfterSHA  string `json:"afterSha,omitempty"`
}
type Plan struct {
	Plugins       []PluginStatus `json:"plugins,omitempty"`
	SchemaVersion string         `json:"schemaVersion"`
	Kind          string         `json:"kind"`
	Controller    string         `json:"controller"`
	Job           string         `json:"job"`
	Mode          string         `json:"mode"`
	ExpectedSHA   string         `json:"expectedSha"`
	DesiredSHA    string         `json:"desiredSha"`
	DesiredFile   string         `json:"desiredFile"`
	Changes       []Change       `json:"changes"`
	ID            string         `json:"id"`
}

func planID(p Plan) string { p.ID = ""; data, _ := json.Marshal(p); return SHA(data) }

func Diff(before, after map[string]string) []Change {
	changes := []Change{}
	keys := map[string]bool{}
	for k := range before {
		keys[k] = true
	}
	for k := range after {
		keys[k] = true
	}
	for k := range keys {
		b, bok := before[k]
		a, aok := after[k]
		if bok == aok && a == b {
			continue
		}
		c := Change{Path: k, Operation: "replace"}
		if !bok {
			c.Operation = "add"
		}
		if !aok {
			c.Operation = "remove"
		}
		if bok {
			c.BeforeSHA = SHA([]byte(b))
		}
		if aok {
			c.AfterSHA = SHA([]byte(a))
		}
		changes = append(changes, c)
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	return changes
}

func (c *Client) Config(ctx context.Context, job string) ([]byte, error) {
	path, err := JobPath(job)
	if err != nil {
		return nil, err
	}
	r, err := c.Do(Request{Context: ctx, Endpoint: path + "config.xml"})
	if err != nil {
		return nil, err
	}
	if r.StatusCode != 200 {
		return nil, NewHTTPError(r)
	}
	if _, err := XMLFields(r.Body); err != nil {
		return nil, err
	}
	return r.Body, nil
}

func pipelinePlugins(fields map[string]string) []string {
	if _, ok := fields["/flow-definition[1]"]; !ok {
		return nil
	}
	ids := []string{"workflow-job"}
	const def = "/flow-definition[1]/definition[1]"
	switch fields[def+"/@class"] {
	case "org.jenkinsci.plugins.workflow.cps.CpsFlowDefinition", "org.jenkinsci.plugins.workflow.cps.CpsScmFlowDefinition":
		ids = append(ids, "workflow-cps")
	}
	if fields[def+"/scm[1]/@class"] == "hudson.plugins.git.GitSCM" {
		ids = append(ids, "git", "git-client")
	}
	return ids
}

func (c *Client) PlanConfig(ctx context.Context, job, file string, create bool) (*Plan, error) {
	if _, err := JobPath(job); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(file)
	if err != nil {
		return nil, err
	}
	desired, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	wanted, err := XMLFields(desired)
	if err != nil {
		return nil, err
	}
	current, err := c.Config(ctx, job)
	mode := "update"
	if create {
		mode = "create"
		var httpErr *HTTPError
		if err == nil {
			return nil, errors.New("job already exists; use an update plan")
		}
		if !errors.As(err, &httpErr) || httpErr.StatusCode != 404 {
			return nil, err
		}
		// 404 can also hide permissions. Check the parent is visible; server
		// createItem still must enforce create permission and existing names.
		path, _ := JobPath(job)
		parent := path[:strings.LastIndex(strings.TrimSuffix(path, "/"), "job/")]
		var data any
		if _, err := c.GetJSONContext(ctx, parent+"api/json?tree=fullName", &data); err != nil {
			return nil, err
		}
		current = nil
	} else if err != nil {
		return nil, err
	}
	before := map[string]string{}
	if len(current) > 0 {
		before, err = XMLFields(current)
		if err != nil {
			return nil, err
		}
	}
	expected := SHA(current)
	if create {
		expected = "absent"
	}
	p := &Plan{SchemaVersion: "v1", Kind: "jenkins.config.plan", Controller: c.BaseURL(), Job: job, Mode: mode, ExpectedSHA: expected, DesiredSHA: SHA(desired), DesiredFile: abs, Changes: Diff(before, wanted)}
	p.Plugins = c.PluginStates(ctx, pipelinePlugins(wanted)...)
	p.ID = planID(*p)
	return p, nil
}

type Receipt struct {
	SchemaVersion string   `json:"schemaVersion"`
	Kind          string   `json:"kind"`
	PlanID        string   `json:"planId"`
	Status        string   `json:"status"`
	ActualSHA     string   `json:"actualSha,omitempty"`
	Snapshot      string   `json:"snapshot,omitempty"`
	Differences   []Change `json:"differences,omitempty"`
}

func (c *Client) ApplyConfig(ctx context.Context, p Plan, snapshotFile string) (*Receipt, error) {
	if p.SchemaVersion != "v1" || p.Kind != "jenkins.config.plan" || p.ID != planID(p) || p.Controller != c.BaseURL() || (p.Mode != "create" && p.Mode != "update") {
		return nil, errors.New("invalid plan or controller mismatch")
	}
	desired, err := os.ReadFile(p.DesiredFile)
	if err != nil {
		return nil, err
	}
	if SHA(desired) != p.DesiredSHA {
		return nil, errors.New("desired file changed since plan; regenerate plan")
	}
	wanted, err := XMLFields(desired)
	if err != nil {
		return nil, err
	}
	for _, plugin := range c.PluginStates(ctx, pipelinePlugins(wanted)...) {
		switch plugin.State {
		case "absent", "disabled", "inactive":
			return nil, fmt.Errorf("refusing to apply: %s is %s; resolve dependencies and regenerate plan", plugin.ID, plugin.State)
		}
	}
	current, err := c.Config(ctx, p.Job)
	if p.Mode == "update" {
		if err != nil {
			return nil, err
		}
		if SHA(current) != p.ExpectedSHA {
			return nil, errors.New("configuration drift detected; regenerate plan")
		}
	} else {
		var httpErr *HTTPError
		if err == nil {
			return nil, errors.New("job now exists; refusing to overwrite")
		}
		if !errors.As(err, &httpErr) || httpErr.StatusCode != 404 {
			return nil, err
		}
	}
	path, _ := JobPath(p.Job)
	r := &Receipt{SchemaVersion: "v1", Kind: "jenkins.config.receipt", PlanID: p.ID, Status: "not-applied"}
	if p.Mode == "update" {
		before, _ := XMLFields(current)
		if reflect.DeepEqual(before, wanted) {
			r.Status = "unchanged"
			r.ActualSHA = SHA(current)
			return r, nil
		}
		if snapshotFile == "" {
			return nil, errors.New("update requires a protected --snapshot file for recovery")
		}
		if err := WriteNew(snapshotFile, current); err != nil {
			return nil, err
		}
		r.Snapshot = snapshotFile
	}
	endpoint := path + "config.xml"
	if p.Mode == "create" {
		parts := strings.Split(p.Job, "/")
		parent := ""
		if len(parts) > 1 {
			parent, _ = JobPath(strings.Join(parts[:len(parts)-1], "/"))
		}
		endpoint = parent + "createItem?name=" + url.QueryEscape(parts[len(parts)-1])
	}
	res, err := c.Do(Request{Context: ctx, Method: http.MethodPost, Endpoint: endpoint, Header: http.Header{"Content-Type": {"application/xml"}}, Body: desired})
	r.Status = "outcome-unknown"
	if err != nil {
		return r, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return r, NewHTTPError(res)
	}
	actual, err := c.Config(ctx, p.Job)
	if err != nil {
		return r, err
	}
	r.ActualSHA = SHA(actual)
	observed, _ := XMLFields(actual)
	r.Differences = Diff(wanted, observed)
	// Jenkins may materialize defaults and plugin version attributes. Do not
	// declare success just because POST returned 200 or silently ignore diffs.
	if len(r.Differences) > 0 {
		r.Status = "verification-required"
		return r, errors.New("Jenkins normalized or changed configuration; inspect differences before accepting; snapshot retained")
	}
	r.Status = "verified"
	return r, nil
}

// WriteNew never overwrites user data. On Windows, the parent directory ACL
// must also be private; POSIX permission bits alone do not guarantee that.
func WriteNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	syncErr := f.Sync()
	closeErr := f.Close()
	return errors.Join(writeErr, syncErr, closeErr)
}
