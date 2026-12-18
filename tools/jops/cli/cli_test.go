package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelpRoutesToImplementedCommandGroups(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	code := Run([]string{"help"}, strings.NewReader(""), &stdout, &stderr, "test")
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	for _, command := range []string{"discover", "connection inspect", "api", "run find", "run trigger", "--follow", "job search", "run params", "run watch", "run inspect|diagnose", "run log", "job render|render-scm|plan|apply|inspect|export|verify", "node list|inspect", "queue list", "plugin inventory", "jcasc schema|check"} {
		if !strings.Contains(stdout.String(), command) {
			t.Fatalf("help omitted %q", command)
		}
	}
}

func TestDiscoverReturnsStableEnvelope(t *testing.T) {
	t.Setenv("JENKINS_USER", "")
	t.Setenv("JENKINS_AUTH_SECRET", "")
	t.Setenv("JENKINS_TOKEN", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Jenkins", "2.568.3")
		switch r.URL.Path {
		case "/api/json":
			_, _ = w.Write([]byte(`{"nodeName":"built-in","mode":"NORMAL","numExecutors":0,"quietingDown":false,"useCrumbs":true}`))
		case "/whoAmI/api/json":
			_, _ = w.Write([]byte(`{"name":"anonymous","authenticated":false,"anonymous":true}`))
		case "/crumbIssuer/api/json":
			_, _ = w.Write([]byte(`{"crumbRequestField":"Jenkins-Crumb","crumb":"redacted"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"discover", "--url", server.URL}, strings.NewReader(""), &stdout, &stderr, "test")
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	var result discoveryResult
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Version != "2.568.3" || !result.Features.RemoteAPI || result.Features.CrumbIssuer != "available" {
		t.Fatalf("unexpected discovery: %+v", result)
	}
	if strings.Contains(stdout.String(), "redacted") {
		t.Fatal("discovery must not expose crumb values")
	}
}

func TestDiscoverMissingInventoryIsUnknown(t *testing.T) {
	t.Setenv("JENKINS_USER", "")
	t.Setenv("JENKINS_AUTH_SECRET", "")
	t.Setenv("JENKINS_TOKEN", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/crumbIssuer/api/json" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	var stdout, stderr bytes.Buffer
	code := Run([]string{"discover", "--url", server.URL}, strings.NewReader(""), &stdout, &stderr, "test")
	var result discoveryResult
	if code != 0 || json.Unmarshal(stdout.Bytes(), &result) != nil {
		t.Fatalf("discovery failed: %d %s", code, &stderr)
	}
	if result.Plugins.Status != "unknown" || result.Features.Pipeline != "unknown" {
		t.Fatal("missing inventory must not imply absent plugins")
	}
}

func TestAPIRejectsAuthorizationHeader(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	code := Run(
		[]string{"api", "--url", "https://jenkins.example", "--header", "Authorization: secret", "/api/json"},
		strings.NewReader(""), &stdout, &stderr, "test",
	)
	if code != 2 || !strings.Contains(stderr.String(), "cannot be passed") {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
}

func TestDiscoverRejectsCredentialsThatResolveToAnonymous(t *testing.T) {
	t.Setenv("JENKINS_URL", "")
	t.Setenv("JENKINS_USER", "")
	t.Setenv("JENKINS_AUTH_SECRET", "invalid")
	t.Setenv("JENKINS_TOKEN", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/json":
			_, _ = w.Write([]byte(`{}`))
		case "/whoAmI/api/json":
			_, _ = w.Write([]byte(`{"name":"anonymous","authenticated":false,"anonymous":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run(
		[]string{"discover", "--url", server.URL, "--user", "agent"},
		strings.NewReader(""), &stdout, &stderr, "test",
	)
	if code != 1 || !strings.Contains(stderr.String(), "not accepted") {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
}

func TestEnvironmentCredentialBinding(t *testing.T) {
	t.Setenv("JOPS_PROFILE", "")
	t.Setenv("JENKINS_TOKEN", "fixture-only")
	t.Setenv("JENKINS_AUTH_SECRET", "")
	t.Setenv("JENKINS_URL", "https://jenkins.invalid/")
	t.Setenv("JENKINS_USER", "tester")
	t.Setenv("JENKINS_CA_FILE", "configured.pem")
	for _, override := range []string{"--url=https://other.invalid/", "--user=other", "--ca-file="} {
		var out, diag bytes.Buffer
		code := Run([]string{"doctor", override}, nil, &out, &diag, "test")
		if code != 2 || out.Len() != 0 || !strings.Contains(diag.String(), "cannot override") || strings.Contains(diag.String(), "fixture-only") {
			t.Errorf("unexpected override behavior for %s", override)
		}
	}
}

func TestNewClientRejectsConflictingAuthenticationEnvironment(t *testing.T) {
	t.Setenv("JENKINS_AUTH_SECRET", "compat")
	t.Setenv("JENKINS_TOKEN", "preferred")
	_, err := newClient(&connectionFlags{url: "https://jenkins.example", username: "agent"})
	if err == nil || !strings.Contains(err.Error(), "different values") {
		t.Fatalf("expected conflicting environment error, got %v", err)
	}
}

func TestNewClientRejectsTwoAuthenticationSecretFiles(t *testing.T) {
	t.Setenv("JENKINS_AUTH_SECRET", "")
	t.Setenv("JENKINS_TOKEN", "")
	_, err := newClient(&connectionFlags{
		url:            "https://jenkins.example",
		username:       "agent",
		authSecretFile: "compat.txt",
		tokenFile:      "api-token.txt",
	})
	if err == nil || !strings.Contains(err.Error(), "use only one") {
		t.Fatalf("expected duplicate file error, got %v", err)
	}
}

func TestConnectionInspectNoProxy(t *testing.T) {
	t.Setenv("JENKINS_URL", "")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"connection", "inspect", "--url", "http://10.20.30.40:8080", "--no-proxy"}, strings.NewReader(""), &stdout, &stderr, "test")
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	var result struct {
		Kind      string `json:"kind"`
		Mode      string `json:"mode"`
		PrivateIP bool   `json:"privateIp"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Kind != "jenkins.connection.route" || result.Mode != "direct" || !result.PrivateIP {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestRenderSCMCLIWritesNewConfig(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "config.xml")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"job", "render-scm",
		"--scm-url", "ssh://git@example.test/team/repo.git",
		"--credentials-id", "team-git-ssh",
		"--branch", "*/release",
		"--recursive-submodules",
		"--out", output,
	}, strings.NewReader(""), &stdout, &stderr, "test")
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "CpsScmFlowDefinition") || !strings.Contains(string(data), "recursiveSubmodules") {
		t.Fatal("SCM Pipeline XML is incomplete")
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"job", "render-scm", "--scm-url", "ssh://git@example.test/repo.git", "--out", output}, strings.NewReader(""), &stdout, &stderr, "test"); code == 0 {
		t.Fatal("render-scm overwrote an existing config")
	}
}
