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
)

func TestNamedController(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("JOPS_CONFIG_DIR", dir)
	t.Setenv("JOPS_PROFILE", "")
	t.Setenv("JENKINS_TOKEN", "wrong-env")
	t.Setenv("JENKINS_AUTH_SECRET", "other-env")
	t.Setenv("JENKINS_URL", "https://other.invalid")
	token := filepath.Join(dir, "token")
	if err := os.WriteFile(token, []byte("fixture-only\n"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, _ := r.BasicAuth()
		if r.Method != "GET" || u != "tester" || p != "fixture-only" {
			t.Error("incorrect identity or method")
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"authenticated":true,"name":"tester","numExecutors":0,"fullName":"job"}`)
	}))
	defer srv.Close()
	run := func(code int, args ...string) string {
		t.Helper()
		var out, err bytes.Buffer
		got := Run(args, nil, &out, &err, "test")
		if got != code || strings.Contains(out.String()+err.String(), "fixture-only") || code == 0 && !json.Valid(out.Bytes()) {
			t.Fatalf("unexpected output %v, code %d, %s %s", args, got, out.String(), err.String())
		}
		return out.String()
	}
	run(0, "profile", "list")
	add := func(code int, name, url, file string) {
		run(code, "profile", "add", "--url", url, "--user", "tester", "--token-file", file, "--no-proxy", name)
	}
	add(2, "../bad", srv.URL, token)
	add(2, "bad", "https://user:secret@example.invalid", token)
	add(2, "bad", srv.URL, "relative")
	add(0, "first", srv.URL, token)
	add(2, "first", "http://127.0.0.1:1", token)
	add(0, "second", srv.URL, token+".absent")
	if result := run(0, "profile", "list"); !strings.Contains(result, "second") || strings.Contains(result, dir) {
		t.Fatal(result)
	}
	data, err := os.ReadFile(filepath.Join(dir, "profiles", "first.json"))
	if err != nil || bytes.Contains(data, []byte("fixture-only")) {
		t.Fatal("profile persistence")
	}
	t.Setenv("JOPS_PROFILE", "second")
	run(2, "doctor")
	run(0, "doctor", "--offline", "--expect-version", "test")
	run(2, "doctor", "--expect-version", "old")
	run(0, "connection", "inspect")
	run(0, "doctor", "--profile", "first", "job")
	run(1, "doctor", "--profile", "first", "wrong")
	run(0, "auth", "check", "--profile", "first")
	run(0, "api", "--profile", "first", "api/json")
	for _, override := range []string{"--url=" + srv.URL, "--user=other", "--token-file=other", "--auth-secret-file=other", "--ca-file=x", "--no-proxy=false"} {
		run(2, "auth", "check", "--profile", "first", override)
	}
	run(2, "connection", "inspect", "--url", srv.URL)
	run(2, "auth", "check", "--profile=")
}
