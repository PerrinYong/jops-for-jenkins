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
	"testing"

	"github.com/PerrinYong/jops-for-jenkins/tools/jops/jenkins"
)

func TestAPIWriteRequiresAcknowledgementAndMasksHeaders(t *testing.T) {
	t.Setenv("JENKINS_USER", "")
	t.Setenv("JENKINS_AUTH_SECRET", "")
	t.Setenv("JENKINS_TOKEN", "")
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Set-Cookie", "test-cookie-value")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"password":"dummy-private-value","name":"ok"}`)
	}))
	defer s.Close()
	var out, errOut bytes.Buffer
	code := Run([]string{"api", "--url", s.URL, "--method", "POST", "job/x/build"}, nil, &out, &errOut, "test")
	if code != 2 || calls != 0 {
		t.Fatal("unconfirmed write reached server")
	}
	out.Reset()
	errOut.Reset()
	code = Run([]string{"api", "--url", s.URL, "--show-headers", "api/json"}, nil, &out, &errOut, "test")
	if code != 0 || strings.Contains(out.String(), "test-cookie-value") || strings.Contains(out.String(), "dummy-private-value") {
		t.Fatalf("sensitive output: %s %s", out.String(), errOut.String())
	}
}

func TestTriggerDoesNotSendWhenTicketCannotBeSaved(t *testing.T) {
	t.Setenv("JENKINS_USER", "")
	t.Setenv("JENKINS_AUTH_SECRET", "")
	t.Setenv("JENKINS_TOKEN", "")
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }))
	defer s.Close()
	file := filepath.Join(t.TempDir(), "ticket.json")
	os.WriteFile(file, []byte("existing"), 0600)
	var out, errOut bytes.Buffer
	code := Run([]string{"run", "trigger", "--url", s.URL, "--apply", "--out", file, "x"}, nil, &out, &errOut, "test")
	if code == 0 || calls != 0 {
		t.Fatal("trigger sent before reserving durable ticket")
	}
	content, _ := os.ReadFile(file)
	if string(content) != "existing" {
		t.Fatal("existing ticket overwritten")
	}
}

func TestCheckpointToleratesTornFinalLine(t *testing.T) {
	file := filepath.Join(t.TempDir(), "events.jsonl")
	ticket := jenkins.Ticket{SchemaVersion: "v1", Kind: "jenkins.run", Controller: "https://example.test/", Job: "team/x", QueueID: 7, Build: 9}
	data, _ := json.Marshal(map[string]any{"ticket": ticket})
	os.WriteFile(file, append(data, []byte("\n{broken")...), 0600)
	loaded, err := loadCheckpoint(file)
	if err != nil || loaded != ticket {
		t.Fatalf("lost durable checkpoint %+v %v", loaded, err)
	}
}

func TestJSONRedactionPreservesJSONWhenLogContainsQuotedSecrets(t *testing.T) {
	var out bytes.Buffer
	sample := fmt.Sprintf("%s=%q then continuing", "pass"+"word", "dummy-fixture-value")
	if err := writeJSON(&out, nil, map[string]string{"text": sample}); err != nil {
		t.Fatal(err)
	}
	var value map[string]string
	if err := json.Unmarshal(out.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(value["text"], "dummy-fixture-value") {
		t.Fatal("secret-shaped log value not masked")
	}
}

func TestWatchFailedBuildExitCodeAndJournal(t *testing.T) {
	t.Setenv("JENKINS_USER", "")
	t.Setenv("JENKINS_AUTH_SECRET", "")
	t.Setenv("JENKINS_TOKEN", "")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"number":2,"queueId":9,"result":"FAILURE","building":false}`)
	}))
	defer s.Close()
	checkpoint := filepath.Join(t.TempDir(), "events.jsonl")
	var out, errOut bytes.Buffer
	code := Run([]string{"run", "watch", "--url", s.URL, "--checkpoint", checkpoint, "x", "2"}, nil, &out, &errOut, "test")
	if code != 3 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	ticket, err := loadCheckpoint(checkpoint)
	if err != nil || ticket.Build != 2 {
		t.Fatalf("checkpoint %+v %v", ticket, err)
	}
}

func TestRenderIsOfflineExclusiveAndDoesNotEchoSource(t *testing.T) {
	t.Setenv("JENKINS_URL", "")
	dir := t.TempDir()
	source, target := filepath.Join(dir, "Jenkinsfile"), filepath.Join(dir, "job.xml")
	if err := os.WriteFile(source, []byte("node { echo 'not-for-stdout' }"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	args := []string{"job", "render", "--file", source, "--out", target}
	if code := Run(args, nil, &out, &stderr, "test"); code != 0 {
		t.Fatalf("render failed: %s", &stderr)
	}
	if strings.Contains(out.String(), "not-for-stdout") || !strings.Contains(out.String(), "jenkins.pipeline.render") {
		t.Fatal("invalid render output")
	}
	before, _ := os.ReadFile(target)
	if code := Run(args, nil, &out, &stderr, "test"); code == 0 {
		t.Fatal("overwrote existing XML")
	}
	after, _ := os.ReadFile(target)
	if !bytes.Equal(before, after) {
		t.Fatal("render changed existing file")
	}
}

func TestStructuredOutputPreservesInt64Identity(t *testing.T) {
	var out bytes.Buffer
	if err := writeJSON(&out, nil, map[string]int64{"queueId": 9007199254740993}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "9007199254740993") {
		t.Fatal("queue identity lost precision")
	}
}

func TestInterruptedRecoveryCheckpointKeepsResolvedBuild(t *testing.T) {
	t.Setenv("JENKINS_USER", "")
	t.Setenv("JENKINS_AUTH_SECRET", "")
	t.Setenv("JENKINS_TOKEN", "")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/queue/item/7/api/json" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/job/x/api/json" {
			fmt.Fprint(w, `{"builds":[{"number":9,"queueId":7}]}`)
			return
		}
		http.Error(w, "no access", 403)
	}))
	defer s.Close()
	dir := t.TempDir()
	ticket := jenkins.Ticket{SchemaVersion: "v1", Kind: "jenkins.run", Controller: s.URL + "/", Job: "x", QueueID: 7}
	data, _ := json.Marshal(ticket)
	input, checkpoint := filepath.Join(dir, "ticket.json"), filepath.Join(dir, "events.jsonl")
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	code := Run([]string{"run", "watch", "--url", s.URL, "--file", input, "--checkpoint", checkpoint}, nil, &out, &stderr, "test")
	if code != 1 {
		t.Fatalf("expected error, got %d", code)
	}
	loaded, err := loadCheckpoint(checkpoint)
	if err != nil || loaded.Build != 9 {
		t.Fatalf("lost resolved build: %+v %v", loaded, err)
	}
	if !strings.Contains(out.String(), `"state":"interrupted"`) {
		t.Fatal("no machine-readable interruption")
	}
}
