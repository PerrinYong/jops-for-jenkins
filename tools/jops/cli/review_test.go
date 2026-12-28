package cli

import (
	"bytes"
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

func readCLI(t *testing.T, s *httptest.Server, args ...string) (int, string) {
	t.Helper()
	for _, k := range []string{"JENKINS_USER", "JENKINS_TOKEN", "JENKINS_AUTH_SECRET", "JENKINS_CA_FILE"} {
		t.Setenv(k, "")
	}
	var out, diag bytes.Buffer
	a := append([]string{args[0], args[1], "--url", s.URL + "/ci/", "--no-proxy"}, args[2:]...)
	code := Run(a, nil, &out, &diag, "test")
	if code == 0 && diag.Len() != 0 {
		t.Fatalf("unexpected diagnostic: %s", diag.String())
	}
	if strings.Contains(out.String()+diag.String(), "hidden-marker") {
		t.Fatal("secret disclosed")
	}
	return code, out.String()
}

func TestPreflightAndNodeChecks(t *testing.T) {
	const sha = "abcdef0123456789abcdef0123456789abcdef01"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("unexpected write")
		}
		switch r.URL.Path {
		case "/ci/job/p/api/json":
			fmt.Fprintf(w, `{"fullName":"p","inQueue":false,"buildable":true,"builds":[{"number":187,"result":"SUCCESS","actions":[{"lastBuiltRevision":{"SHA1":%q},"parameters":[{"name":"MODE","value":"BUILD"}]}]}]}`, sha)
		case "/ci/job/p/config.xml":
			fmt.Fprint(w, `<?xml version="1.1"?><flow-definition><definition class="scm"><scm class="git"><userRemoteConfigs><remote><url>https://user:hidden-marker@host/repo.git</url></remote></userRemoteConfigs><branches><hudson.plugins.git.BranchSpec><name>*/${branch}</name></hudson.plugins.git.BranchSpec></branches></scm><scriptPath>Jenkinsfile</scriptPath></definition><properties><a.DisableConcurrentBuildsJobProperty/><a><parameterDefinitions>
<hudson.model.ChoiceParameterDefinition><name>MODE</name><choices><string>BUILD</string><string>RELEASE</string></choices></hudson.model.ChoiceParameterDefinition>
<hudson.model.ChoiceParameterDefinition><name>OLD</name><choices><a><string>first</string></a></choices></hudson.model.ChoiceParameterDefinition>
<hudson.model.StringParameterDefinition><name>JENKINS_TOKEN</name><defaultValue>hidden-marker</defaultValue></hudson.model.StringParameterDefinition>
<hudson.model.StringParameterDefinition><name>PRIVATE</name><defaultValue>hidden-marker</defaultValue></hudson.model.StringParameterDefinition>
</parameterDefinitions></a></properties></flow-definition>`)
		case "/ci/computer/api/json":
			fmt.Fprint(w, `{"computer":[{"displayName":"worker","numExecutors":1,"offline":false,"assignedLabels":[{"name":"mac"}],"executors":[{"idle":true}]},{"displayName":"other","offline":true}]}`)
		case "/ci/whoAmI/api/json":
			fmt.Fprint(w, `{"authenticated":true,"name":"test"}`)
		case "/ci/api/json":
			fmt.Fprint(w, `{"numExecutors":0}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	defer s.Close()
	code, out := readCLI(t, s, "run", "preflight", "--show-default", "JENKINS_TOKEN", "--param", "MODE=BUILD", "--node", "mac", "p")
	if code != 0 || strings.Contains(out, "other") {
		t.Fatal(out)
	}
	for _, want := range []string{"Jenkinsfile", sha, "https://host/repo.git", `"state":"idle"`, `"default":"BUILD"`, `"default":"first"`, `"concurrent":false`} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s: %s", want, out)
		}
	}
	for _, args := range [][]string{{"auth", "check", "p"}, {"connection", "test"}, {"node", "inspect", "--all"}, {"node", "doctor", "--all"}, {"job", "inspect", "p"}} {
		code, out = readCLI(t, s, args...)
		if code != 0 || !json.Valid([]byte(out)) {
			t.Fatal(args, code, out)
		}
	}
	code, out = readCLI(t, s, "node", "doctor", "absent")
	if code != 0 || !strings.Contains(out, "missing or not visible") {
		t.Fatal(out)
	}
	code, out = readCLI(t, s, "run", "preflight", "--param", "MODE=BAD", "p")
	if code != 0 || !strings.Contains(out, "parameterMismatches") || !strings.Contains(out, "requiredNodes") {
		t.Fatal(out)
	}
}

func TestOfflinePipelineReview(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipeline.xml")
	for _, test := range []struct{ xml, definition string }{
		{`<flow-definition><definition class="org.jenkinsci.plugins.workflow.cps.CpsFlowDefinition"><sandbox>false</sandbox><script>hidden-marker</script></definition></flow-definition>`, "inline"},
		{`<flow-definition><definition class="unknown.hidden-marker"/></flow-definition>`, "unknown"},
		{`<project/>`, ""},
		{`<flow-definition><definition><sandbox>true</sandbox><sandbox>false</sandbox></definition></flow-definition>`, ""},
		{`<flow-definition><definition/><definition/></flow-definition>`, ""},
		{`<!DOCTYPE config><flow-definition/>`, ""},
	} {
		if err := os.WriteFile(path, []byte(test.xml), 0600); err != nil {
			t.Fatal(err)
		}
		var out, diag bytes.Buffer
		args := []string{"job", "review", path}
		code := Run(args, nil, &out, &diag, "test")
		if strings.Contains(out.String()+diag.String(), "hidden-marker") {
			t.Fatal("raw XML leaked")
		}
		if test.definition == "" {
			if code != 1 || out.Len() != 0 {
				t.Fatal("invalid XML accepted")
			}
			continue
		}
		var data map[string]any
		if code != 0 || json.Unmarshal(out.Bytes(), &data) != nil || data["definition"] != test.definition ||
			data["sha256"] != jenkins.SHA([]byte(test.xml)) || data["disabled"] != nil ||
			(test.definition == "inline" && data["sandbox"] != false) || (test.definition == "unknown" && data["sandbox"] != nil) {
			t.Fatal("incorrect local review")
		}
	}
}

func TestStageFallbackAndVerifiedArtifact(t *testing.T) {
	const sha = "abcdef0123456789abcdef0123456789abcdef01"
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ci/job/p/187/api/json":
			fmt.Fprintf(w, `{"number":187,"queueId":2795,"result":"SUCCESS","actions":[{"lastBuiltRevision":{"SHA1":%q}}],"artifacts":[{"relativePath":"dist/a (1).json","url":"https://outside.invalid/"}]}`, sha)
		case "/ci/job/p/187/logText/progressiveText":
			w.Header().Set("X-Text-Size", "1000")
			fmt.Fprintf(w, "Running on worker in folder\nChecking out Revision %s (branch)\n\x1b[8mha:note\x1b[0m[Pipeline] { (Assemble)\r\nhidden-marker\n", sha)
		case "/ci/pluginManager/api/json":
			fmt.Fprint(w, `{"plugins":[]}`)
		case "/ci/job/p/187/wfapi/describe":
			http.NotFound(w, r)
		case "/ci/job/p/187/artifact/dist/a (1).json":
			calls.Add(1)
			fmt.Fprint(w, "payload")
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer s.Close()
	dir := filepath.Join(t.TempDir(), "verified")
	args := []string{"run", "report", "--match", "*.json", "--dir", dir, "--expected-sha", jenkins.SHA([]byte("payload")), "p", "187"}
	code, out := readCLI(t, s, args...)
	if code != 0 || calls.Load() != 1 || strings.Contains(out, "outside.invalid") {
		t.Fatal(out)
	}
	for _, want := range []string{"stageResults", "Assemble", "worker", sha, "checkoutCount", "2795", "\"size\":7"} {
		if !strings.Contains(out, want) {
			t.Fatal(out)
		}
	}
	if code, _ = readCLI(t, s, args...); code == 0 || calls.Load() != 1 {
		t.Fatal("overwrote artifact")
	}
	for _, tc := range []struct{ option, value string }{{"--max-bytes", "3"}, {"--expected-sha", strings.Repeat("0", 64)}} {
		target := filepath.Join(t.TempDir(), "failed")
		code, _ = readCLI(t, s, "artifact", "fetch", "--match", "*.json", "--dir", target, tc.option, tc.value, "p", "187")
		if code == 0 {
			t.Fatal(tc)
		}
		if _, err := os.Stat(filepath.Join(target, "a (1).json")); !os.IsNotExist(err) {
			t.Fatal("invalid artifact left behind")
		}
	}
}

func TestOfflineConfigDiff(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "before")
	b := filepath.Join(dir, "after")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("<p><x>hidden-marker"+p+"</x></p>"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if Run([]string{"job", "diff", a, b}, nil, &out, &out, "test") != 0 || !strings.Contains(out.String(), "replace") || strings.Contains(out.String(), "hidden-marker") {
		t.Fatal("unexpected diff")
	}
}

func TestProgressTransitions(t *testing.T) {
	var polls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ci/job/p/187/api/json":
			if polls.Add(1) == 4 {
				fmt.Fprint(w, `{"number":187,"result":"SUCCESS"}`)
			} else {
				fmt.Fprint(w, `{"number":187,"building":true}`)
			}
		case "/ci/job/p/187/wfapi/describe":
			status := "IN_PROGRESS"
			if polls.Load() >= 3 {
				status = "SUCCESS"
			}
			fmt.Fprintf(w, `{"stages":[{"id":"1","name":"Compile","status":%q,"durationMillis":%d}]}`, status, polls.Load())
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer s.Close()
	code, out := readCLI(t, s, "run", "watch", "--progress", "stages", "--interval", "1ms", "--wait", "3s", "p", "187")
	if code != 0 || strings.Count(out, `"name":"Compile"`) != 2 || strings.Count(out, `"status":"IN_PROGRESS"`) != 1 || strings.Count(out, `"status":"SUCCESS"`) != 1 || !strings.Contains(out, `"state":"completed"`) {
		t.Fatalf("stage transitions: %d %s", code, out)
	}
}

func TestRejectedIdentity(t *testing.T) {
	t.Setenv("JENKINS_URL", "")
	t.Setenv("JENKINS_USER", "")
	for _, who := range []string{`{"authenticated":true,"anonymous":true,"name":"anonymous"}`, `{"authenticated":true,"name":"wrong"}`} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.URL.Path != "/whoAmI/api/json" {
				t.Error("unexpected request")
			}
			fmt.Fprint(w, who)
		}))
		t.Setenv("JENKINS_TOKEN", "hidden-marker")
		t.Setenv("JENKINS_AUTH_SECRET", "")
		t.Setenv("JENKINS_CA_FILE", "")
		var out bytes.Buffer
		code := Run([]string{"auth", "check", "--url", s.URL, "--no-proxy", "--user", "test"}, nil, &out, &out, "test")
		s.Close()
		if code != 1 || strings.Contains(out.String(), "hidden-marker") {
			t.Fatal("unexpected authentication result")
		}
	}
}

func TestArtifactPartialTransfer(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ci/job/p/187/api/json":
			fmt.Fprint(w, `{"number":187,"artifacts":[{"relativePath":"dist/a.json"},{"relativePath":"dist/b.json"}]}`)
		case "/ci/job/p/187/artifact/dist/a.json":
			fmt.Fprint(w, "{}")
		case "/ci/job/p/187/artifact/dist/b.json":
			w.Header().Set("Content-Length", "35")
			fmt.Fprint(w, "{")
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer s.Close()
	dir := filepath.Join(t.TempDir(), "new")
	code, out := readCLI(t, s, "artifact", "fetch", "--match", "*.json", "--dir", dir, "p", "187")
	if code != 1 || !strings.Contains(out, `"partial":true`) || !strings.Contains(out, "a.json") || strings.Contains(out, "b.json") {
		t.Fatal(code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "b.json")); !os.IsNotExist(err) {
		t.Error("incomplete file retained")
	}
}
