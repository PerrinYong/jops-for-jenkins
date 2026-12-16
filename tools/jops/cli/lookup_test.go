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

func localRun(t *testing.T, server string, args ...string) (int, string, string) {
	t.Helper()
	for _, key := range []string{"JENKINS_USER", "JENKINS_AUTH_SECRET", "JENKINS_TOKEN"} {
		t.Setenv(key, "")
	}
	var out, diag bytes.Buffer
	cmd := append([]string{"run", args[0], "--url", server + "/ci/", "--no-proxy"}, args[1:]...)
	code := Run(cmd, nil, &out, &diag, "test")
	return code, out.String(), diag.String()
}

func TestFindRunsCompactAndPrivate(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.URL.Path != "/ci/job/team/job/app/api/json" || !strings.Contains(r.URL.Query().Get("tree"), "{0,4}") || strings.Contains(r.RequestURI, "release") {
			t.Error("unexpected history request")
		}
		fmt.Fprint(w, `{"buildable":true,"inQueue":true,"queueItem":{"id":10},"property":[{"parameterDefinitions":[{"name":"BRANCH"}]}],"builds":[
          {"number":7,"building":true,"actions":[{"parameters":[{"name":"BRANCH","value":"other"}]}]},
          {"number":4,"result":"SUCCESS","actions":[{"parameters":[{"name":"BRANCH","value":"release"},{"name":"SHIP","value":true},{"name":"OTHER","value":"private-marker"}]}],"artifacts":[{"relativePath":"../unsafe"},{"relativePath":"sdk/包 #1.zip","url":"https://untrusted.invalid/"}]},
          {"number":6,"result":"FAILURE","actions":[{"parameters":[{"name":"SHIP","value":true},{"name":"BRANCH","value":"release"}]}]},
          {"number":5,"result":"SUCCESS","actions":[]}]}`)
	}))
	defer s.Close()
	code, out, diag := localRun(t, s.URL, "find", "--limit", "4", "--param", "BRANCH=release", "--param", "SHIP=true", "team/app")
	var v jenkins.RunLookup
	if code != 0 || json.Unmarshal([]byte(out), &v) != nil || calls.Load() != 1 || v.Latest == nil || v.Latest.Number != 6 || v.PreviousSuccess == nil || v.PreviousSuccess.Number != 4 || v.QueueID != 10 || len(v.Running) != 1 || v.Running[0] != 7 || v.Unverified != 1 {
		t.Fatalf("bad lookup %s %s", out, diag)
	}
	for _, bad := range []string{"private-marker", "release", "unsafe", "untrusted.invalid", "actions"} {
		if strings.Contains(out+diag, bad) {
			t.Fatal("unrequested evidence disclosed")
		}
	}
	if urls := v.PreviousSuccess.ArtifactURLs; len(urls) != 1 || urls[0] != s.URL+"/ci/job/team/job/app/4/artifact/sdk/%E5%8C%85%20%231.zip" {
		t.Fatal(urls)
	}
	for _, args := range [][]string{{"find", "--limit", "101", "app"}, {"find", "--param", "x=a", "--param", "x=b", "app"}} {
		if code, _, _ := localRun(t, s.URL, args...); code == 0 || calls.Load() != 1 {
			t.Fatal("invalid filter sent")
		}
	}
}

func TestFindNoAssumedSuccess(t *testing.T) {
	for _, body := range []string{`{}`, `{"builds":[]}`, `{"builds":[{"number":1,"result":"SUCCESS","artifacts":[{"relativePath":"1"},{"relativePath":"2"},{"relativePath":"3"},{"relativePath":"4"},{"relativePath":"5"},{"relativePath":"6"}]}]}`} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.Contains(r.URL.Query().Get("tree"), "actions") {
				t.Error("unfiltered query requested parameter values")
			}
			fmt.Fprint(w, body)
		}))
		code, out, _ := localRun(t, s.URL, "find", "app")
		s.Close()
		if body == "{}" {
			if code == 0 {
				t.Fatal("accepted missing history")
			}
			continue
		}
		var v jenkins.RunLookup
		if code != 0 || json.Unmarshal([]byte(out), &v) != nil || v.PreviousSuccess != nil || v.InQueue != nil {
			t.Fatal(out)
		}
		if v.Scanned == 0 && v.Latest != nil || v.Scanned == 1 && (v.Latest == nil || len(v.Latest.ArtifactURLs) != 5 || !v.Latest.MoreArtifacts) {
			t.Fatal(out)
		}
	}
}

func TestFollowReservesPersistsAndResumes(t *testing.T) {
	var posts, polls, queued atomic.Int32
	dir := t.TempDir()
	file, checkpoint := filepath.Join(dir, "ticket"), filepath.Join(dir, "journal")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ci/job/app/buildWithParameters":
			if r.Method != "POST" || r.FormValue("BRANCH") != "main" {
				t.Error("wrong trigger")
			}
			posts.Add(1)
			w.Header().Set("Location", "/ci/queue/item/12/")
			w.WriteHeader(201)
		case "/ci/queue/item/12/api/json":
			var ticket jenkins.Ticket
			if readJSONFile(file, &ticket) != nil || ticket.QueueID != 12 {
				t.Error("polled before ticket persisted")
			}
			if i := queued.Add(1); i <= 3 {
				fmt.Fprintf(w, `{"id":12,"why":"Expires in %d sec"}`, 4-i)
				return
			}
			fmt.Fprint(w, `{"id":12,"executable":{"number":31}}`)
		case "/ci/job/app/31/api/json":
			if polls.Add(1) < 4 {
				fmt.Fprint(w, `{"number":31,"queueId":12,"building":true}`)
				return
			}
			fmt.Fprint(w, `{"number":31,"queueId":12,"result":"FAILURE","artifacts":[{"relativePath":"manifest.json"}]}`)
		default:
			t.Error("unexpected endpoint")
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	args := []string{"trigger", "--apply", "--follow", "--checkpoint", checkpoint, "--interval", "1ms", "--out", file, "--param", "BRANCH=main", "app"}
	code, out, diag := localRun(t, s.URL, args...)
	if code != 3 || posts.Load() != 1 || strings.Count(out, `"state":"running"`) != 1 || !strings.Contains(out, s.URL+"/ci/job/app/31/artifact/manifest.json") {
		t.Fatalf("follow %d %s %s", code, out, diag)
	}
	if strings.Count(out, `"state":"queue"`) != 1 || !strings.Contains(out, "Expires in 3 sec") || !strings.Contains(out, `"state":"resolved"`) {
		t.Fatal(out)
	}
	log, err := os.ReadFile(checkpoint)
	if err != nil || bytes.Count(log, []byte("Expires in")) != 3 || bytes.Count(log, []byte(`"state":"running"`)) != 3 {
		t.Fatal("lost journal events")
	}
	code, _, _ = localRun(t, s.URL, "watch", "--resume", checkpoint, "--changes-only")
	if code != 3 || posts.Load() != 1 {
		t.Fatal("resume retriggered")
	}
	args[8] = filepath.Join(dir, "new-ticket")
	if code, _, _ := localRun(t, s.URL, args...); code == 0 || posts.Load() != 1 {
		t.Fatal("existing journal did not block trigger")
	}
}
