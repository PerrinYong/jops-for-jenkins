package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/PerrinYong/jops-for-jenkins/tools/jops/jenkins"
)

func TestPluginEvidence(t *testing.T) {
	const active = `{"plugins":[{"shortName":"pipeline-rest-api","enabled":true,"active":true},{"shortName":"junit","enabled":true,"active":true}]}`
	for _, tc := range []struct {
		name, inventory, stages string
		status, inventoryCode   int
		state, finding, source  string
	}{
		{"missing", `{"plugins":[]}`, "", 404, 200, "absent", "", "unavailable"},
		{"disabled", `{"plugins":[{"shortName":"pipeline-rest-api","enabled":false,"active":false}]}`, "", 404, 200, "disabled", "", "unavailable"},
		{"pending", `{"plugins":[{"shortName":"pipeline-rest-api","enabled":true,"active":false}]}`, "", 404, 200, "inactive", "", "unavailable"},
		{"endpointMissing", active, "", 404, 200, "active", "", "unavailable"},
		{"forbidden", "", "", 403, 0, "unknown", "", "inaccessible"},
		{"inventoryDenied", "", "", 404, 403, "inaccessible", "", "unavailable"},
		{"inventoryMissing", "{}", "", 404, 200, "unknown", "", "unavailable"},
		{"badEntry", `{"plugins":[{}]}`, "", 404, 200, "unknown", "", "unavailable"},
		{"invalidStages", active, "{}", 200, 200, "active", "", "unknown"},
		{"noStages", "", `{"stages":[]}`, 200, 0, "active", "noStages", "available"},
		{"noFailure", "", `{"stages":[{"name":"Test","status":"SUCCESS"}]}`, 200, 0, "active", "noFailedStages", "available"},
		{"freestyle", "", "", 0, 0, "notApplicable", "notApplicable", "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var count atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" {
					t.Error("unexpected write")
				}
				switch r.URL.Path {
				case "/ci/job/p/7/api/json":
					if tc.status == 0 {
						fmt.Fprint(w, `{"number":7,"_class":"hudson.model.FreeStyleBuild"}`)
					} else {
						fmt.Fprint(w, `{"number":7,"_class":"org.jenkinsci.plugins.workflow.job.WorkflowRun"}`)
					}
				case "/ci/job/p/7/wfapi/describe":
					if tc.status == 0 {
						t.Error("unexpected Pipeline request")
						return
					}
					w.WriteHeader(tc.status)
					fmt.Fprint(w, tc.stages)
				case "/ci/job/p/7/testReport/api/json":
					if tc.inventoryCode != 0 {
						w.WriteHeader(404)
					} else {
						fmt.Fprint(w, `{"failCount":0}`)
					}
				case "/ci/job/p/7/logText/progressiveText":
					w.Header().Set("X-Text-Size", "4")
					fmt.Fprint(w, "tail")
				case "/ci/pluginManager/api/json":
					if tc.inventoryCode == 0 || count.Add(1) > 1 || strings.Contains(r.URL.RawQuery, "dependencies") {
						t.Error("unexpected inventory")
						return
					}
					w.WriteHeader(tc.inventoryCode)
					fmt.Fprint(w, tc.inventory)
				default:
					t.Error(r.URL.Path)
				}
			}))
			defer srv.Close()
			code, out := readCLI(t, srv, "run", "diagnose", "p", "7")
			var b jenkins.Bundle
			if code != 0 || json.Unmarshal([]byte(out), &b) != nil {
				t.Fatal(out)
			}
			stage := b.Sources["stages"]
			if stage.Status != tc.source || stage.Plugin == nil || stage.Plugin.State != tc.state || stage.Finding != tc.finding || b.Sources["failedSteps"].Status != "" || b.Sources["log"].Status != "available" {
				t.Fatal(out)
			}
			if tc.inventoryCode != 0 && b.Sources["tests"].Plugin.ID != "junit" {
				t.Fatal(out)
			}
			if tc.name == "endpointMissing" && !strings.Contains(b.Sources["tests"].Plugin.Next, "published") {
				t.Fatal(out)
			}
		})
	}
}

func TestPluginInstallGuardsAndJCasC(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ci/pluginManager/api/json":
			calls.Add(1)
			if r.Method != "GET" {
				t.Error("unexpected write")
			}
			fmt.Fprint(w, `{"plugins":[{"shortName":"git","enabled":false,"active":false},{"shortName":"junit","enabled":true,"active":true}]}`)
		case "/ci/configuration-as-code/schema", "/ci/configuration-as-code/check":
			w.WriteHeader(404)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer srv.Close()
	for _, id := range []string{"=", "-restart", "https://example.invalid/x", "pipeline-rest-api:1", "other"} {
		if code, _ := readCLI(t, srv, "plugin", "install", "--apply", "--", id); code == 0 || calls.Load() != 0 {
			t.Fatal(id)
		}
	}
	t.Setenv("JOPS_CONFIG_DIR", t.TempDir())
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"plugin", "install", "pipeline-rest-api"}, 0, `"status":"planned"`},
		{[]string{"plugin", "install", "--apply", "git"}, 1, `"state":"disabled"`},
		{[]string{"plugin", "install", "--apply", "junit"}, 0, `"status":"unchanged"`},
		{[]string{"plugin", "install", "--apply", "pipeline-rest-api"}, 1, `"status":"blocked"`},
		{[]string{"jcasc", "schema"}, 1, `"state":"absent"`},
		{[]string{"jcasc", "check", "--file", "../../../examples/controller-node.yaml"}, 1, `"state":"absent"`},
	} {
		code, out := readCLI(t, srv, tc.args...)
		if code != tc.code || !strings.Contains(out, tc.want) {
			t.Fatalf("%s: %s", tc.args, out)
		}
	}
}

func TestUnverifiedPluginNeverInstalls(t *testing.T) {
	for _, tc := range []struct {
		code        int
		body, state string
	}{
		{403, "", "inaccessible"},
		{200, `{"plugins":[{"shortName":"junit","enabled":true,"active":false}]}`, "inactive"},
		{200, `{"plugins":[{"shortName":"junit","enabled":true}]}`, "unknown"},
		{200, `{"plugins":[{"shortName":"git"},{"shortName":"git"}]}`, "unknown"},
	} {
		t.Run(tc.state, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/pluginManager/api/json" {
					t.Error("unexpected request", r.URL.Path)
				}
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			}))
			defer s.Close()
			c, err := jenkins.New(jenkins.Options{BaseURL: s.URL, NoProxy: true})
			if err != nil {
				t.Fatal(err)
			}
			r, err := c.InstallPlugin(t.Context(), "junit", true, func() (jenkins.NodeTools, error) {
				t.Fatal("must not load privileged tools")
				return jenkins.NodeTools{}, nil
			})
			if err == nil || r.Status != "blocked" || r.Plugin.State != tc.state {
				t.Fatal(r, err)
			}
		})
	}
}

func TestMissingSCMPluginBlocksWrite(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("unexpected write")
		}
		switch r.URL.Path {
		case "/ci/job/p/config.xml":
			w.WriteHeader(404)
		case "/ci/api/json":
			fmt.Fprint(w, "{}")
		case "/ci/pluginManager/api/json":
			fmt.Fprint(w, `{"plugins":[]}`)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer s.Close()
	file := filepath.Join(t.TempDir(), "pipeline.xml")
	data, err := jenkins.RenderSCMPipeline(jenkins.SCMPipelineOptions{RepositoryURL: "https://example.invalid/a.git", Branch: "*/main", ScriptPath: "Jenkinsfile"})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	c, _ := jenkins.New(jenkins.Options{BaseURL: s.URL + "/ci/", NoProxy: true})
	p, err := c.PlanConfig(t.Context(), "p", file, true)
	if err != nil || len(p.Plugins) != 4 || p.Plugins[2].ID != "git" {
		t.Fatal(p, err)
	}
	if _, err = c.ApplyConfig(t.Context(), *p, ""); err == nil || !strings.Contains(err.Error(), "absent") {
		t.Fatal(err)
	}
}
