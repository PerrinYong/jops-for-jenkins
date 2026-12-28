package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/PerrinYong/jops-for-jenkins/tools/jops/jenkins"
)

func TestScopedFlagsRejectBeforeRequest(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected request") }))
	defer s.Close()
	out := filepath.Join(t.TempDir(), "ticket")
	for _, cmd := range [][]string{
		{"run", "find", "--apply", "app"},
		{"run", "find", "--cursor", "", "app"},
		{"artifact", "fetch", "--expected-sha", "", "--match", "*", "app", "1"},
		{"run", "find", "--snapshot", "file", "app"},
		{"run", "trigger", "--apply", "--out", out, "--expected-sha", "abc", "app"},
		{"run", "trigger", "--apply", "--out", out, "--interval", "1ms", "app"},
		{"run", "trigger", "--apply", "--out", out, "--param", "A=x", "--param", "A=y", "app"},
		{"run", "preflight", "--param", "A=x", "--param-list", `A=["x"]`, "app"},
		{"run", "find", "--param-list", `A=[null]`, "app"},
		{"run", "params", "--source", "config", "--limit", "3", "app"},
		{"run", "watch", "--out", out, "app", "2"},
		{"run", "report", "--expected-sha", "abc", "app"},
		{"run", "inspect", "app", "0"},
		{"job", "apply", "--apply", "--create", "--file", "plan"},
		{"job", "search", "--apply", "demo"},
	} {
		if code, _ := readCLI(t, s, cmd...); code != 2 {
			t.Errorf("%v exit %d", cmd, code)
		}
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("reserved output for invalid invocation")
	}
	var help bytes.Buffer
	if Run([]string{"run", "trigger", "--help"}, nil, &help, &help, "test") != 0 || strings.Contains(help.String(), "expected-sha") || !strings.Contains(help.String(), "param-list") {
		t.Fatal("incorrect trigger help")
	}
}

func TestSearchFolderScopeAndBudget(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || !strings.Contains(r.URL.Query().Get("tree"), "{0,501}") {
			t.Error("unbounded search")
		}
		switch r.URL.Path {
		case "/ci/job/mobile/api/json":
			fmt.Fprint(w, `{"jobs":[{"name":"sub team","jobs":[{}]},{"name":"restricted","jobs":[{}]}]}`)
		case "/ci/job/mobile/job/sub team/api/json":
			fmt.Fprint(w, `{"jobs":[{"name":"Android","_class":"Pipeline","buildable":false,"url":"https://hidden-marker/"}]}`)
		case "/ci/job/mobile/job/restricted/api/json":
			w.WriteHeader(403)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer s.Close()
	code, out := readCLI(t, s, "job", "search", "--folder", "mobile", "android")
	var data jenkins.SearchResult
	if code != 0 || json.Unmarshal([]byte(out), &data) != nil || len(data.Matches) != 1 || data.Matches[0].Job != "mobile/sub team/Android" || data.Skipped != 1 || !data.Truncated || data.Folders != 3 {
		t.Fatal(out)
	}
	code, out = readCLI(t, s, "job", "search", "--folder", "mobile", "--depth", "1", "--limit", "1")
	if code != 0 || !strings.Contains(out, `"folders":1`) || !strings.Contains(out, `"truncated":true`) {
		t.Fatal(out)
	}
}

func TestRunHistoryAnchorAndFilters(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tree := r.URL.Query().Get("tree")
		if strings.Contains(tree, "parameters[") {
			t.Error("unexpected parameter values")
		}
		switch calls.Add(1) {
		case 1:
			fmt.Fprint(w, `{"builds":[{"number":102,"result":"FAILURE","timestamp":2000},{"number":101,"result":"SUCCESS","timestamp":999}]}`)
		case 2:
			if !strings.Contains(tree, "allBuilds[") || !strings.HasSuffix(tree, "{1,4}") {
				t.Error(tree)
			}
			fmt.Fprint(w, `{"allBuilds":[{"number":101},{"number":100,"result":"SUCCESS","timestamp":1000}]}`)
		case 3:
			fmt.Fprint(w, `{"allBuilds":[{"number":102}]}`)
		default:
			t.Error("unexpected request")
		}
	}))
	defer s.Close()
	args := []string{"find", "--result", "SUCCESS", "--since", "1970-01-01T00:00:01Z", "--limit", "2"}
	code, out, _ := localRun(t, s.URL, append(args, "app")...)
	var page jenkins.RunLookup
	if code != 0 || json.Unmarshal([]byte(out), &page) != nil || page.Latest != nil || page.NextCursor == "" {
		t.Fatal(out)
	}
	args = append(args, "--cursor", page.NextCursor)
	code, out, _ = localRun(t, s.URL, append(args, "app")...)
	if code != 0 || !strings.Contains(out, `"number":100`) || strings.Contains(out, "nextCursor") {
		t.Fatal(out)
	}
	if code, _, diag := localRun(t, s.URL, append(args, "app")...); code == 0 || !strings.Contains(diag, "history changed") {
		t.Fatal(diag)
	}
	for _, bad := range [][]string{append(args, "other"), {"find", "--since", "-1d", "app"}, {"find", "--result", "INVALID", "app"}} {
		if code, _, _ := localRun(t, s.URL, bad...); code == 0 {
			t.Fatal(bad)
		}
	}
}

func TestParameterSourcesAndListEncoding(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ci/job/app/config.xml":
			w.WriteHeader(403)
		case "/ci/job/defined/config.xml":
			fmt.Fprint(w, `<project><parameterDefinitions><hudson.model.StringParameterDefinition><name>X</name><defaultValue>hidden-marker</defaultValue></hudson.model.StringParameterDefinition></parameterDefinitions></project>`)
		case "/ci/job/app/api/json":
			tree := r.URL.Query().Get("tree")
			if strings.Contains(tree, "parameters[name,value]") {
				fmt.Fprint(w, `{"builds":[{"number":2,"actions":[{"parameters":[{"name":"P","value":"a,b"}]}]},{"number":1,"actions":[{"parameters":[{"name":"P","value":["a","b"]}]}]}]}`)
			} else {
				if !strings.Contains(tree, "parameters[name]") {
					t.Error(tree)
				}
				fmt.Fprint(w, `{"builds":[{"actions":[{"parameters":[{"name":"P","value":"hidden-marker"},{"name":"P"}]}]}]}`)
			}
		case "/ci/job/app/buildWithParameters":
			if r.Method != "POST" || r.ParseForm() != nil || !slices.Equal(r.PostForm["P"], []string{"a", "b"}) || r.PostForm.Get("X") != "a,b" {
				t.Error("wrong form")
			}
			w.Header().Set("Location", "/ci/queue/item/17/")
			w.WriteHeader(201)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer s.Close()
	code, out := readCLI(t, s, "run", "params", "app")
	if code != 0 || !strings.Contains(out, `"source":"history"`) || !strings.Contains(out, `"runs":1`) || !strings.Contains(out, `"configUnavailable":true`) {
		t.Fatal(out)
	}
	code, out = readCLI(t, s, "run", "params", "defined")
	if code != 0 || !strings.Contains(out, `"source":"config"`) || !strings.Contains(out, `"type":"String"`) {
		t.Fatal(out)
	}
	code, out = readCLI(t, s, "run", "find", "--param-list", `P=["a","b"]`, "app")
	if code != 0 || !strings.Contains(out, `"unverified":1`) || !strings.Contains(out, `"number":1`) {
		t.Fatal(out)
	}
	file := filepath.Join(t.TempDir(), "ticket")
	code, _, diag := localRun(t, s.URL, "trigger", "--apply", "--out", file, "--param", "X=a,b", "--param-list", `P=["a","b"]`, "app")
	if code != 0 {
		t.Fatal(diag)
	}
}

func TestLatestPinsDiagnosis(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ci/job/app/lastBuild/api/json" {
			fmt.Fprint(w, `{"number":17}`)
			return
		}
		if r.URL.Path != "/ci/pluginManager/api/json" && !strings.HasPrefix(r.URL.Path, "/ci/job/app/17/") {
			t.Error("unbound evidence", r.URL.Path)
		}
		w.WriteHeader(404)
	}))
	defer s.Close()
	for _, op := range []string{"inspect", "diagnose", "report"} {
		code, out, diag := localRun(t, s.URL, op, "app")
		if code != 0 || !strings.Contains(out, `"number":17`) {
			t.Fatal(op, out, diag)
		}
	}
}

func TestFindBeyondHundredBuilds(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tree := r.URL.Query().Get("tree")
		switch {
		case strings.Contains(tree, "builds[") && strings.HasSuffix(tree, "{0,100}"):
			rows := make([]jenkins.Build, 100)
			for i := range rows {
				rows[i].Number = 101 - i
			}
			json.NewEncoder(w).Encode(map[string]any{"builds": rows})
		case strings.Contains(tree, "allBuilds[") && strings.HasSuffix(tree, "{99,200}"):
			fmt.Fprint(w, `{"allBuilds":[{"number":2},{"number":1,"result":"SUCCESS"}]}`)
		default:
			t.Error(tree)
		}
	}))
	defer s.Close()
	args := []string{"find", "--limit", "100", "--result", "SUCCESS"}
	code, out, diag := localRun(t, s.URL, append(args, "app")...)
	var first, second jenkins.RunLookup
	if code != 0 || json.Unmarshal([]byte(out), &first) != nil || first.Latest != nil || first.NextCursor == "" {
		t.Fatal(out, diag)
	}
	code, out, diag = localRun(t, s.URL, append(args, "--cursor", first.NextCursor, "app")...)
	if code != 0 || json.Unmarshal([]byte(out), &second) != nil || second.NextCursor != "" || second.Scanned != 1 || second.Latest == nil || second.Latest.Number != 1 {
		t.Fatal(out, diag)
	}
}
