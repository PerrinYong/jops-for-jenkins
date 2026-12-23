package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/PerrinYong/jops-for-jenkins/tools/jops/jenkins"
)

func invokeLocal(t *testing.T, code int, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	if got := Run(args, nil, &out, &stderr, "test"); got != code {
		t.Fatalf("%v: exit=%d want %d; %s", args, got, code, stderr.String())
	}
	if code != 0 && out.Len() != 0 {
		t.Fatal("unexpected success receipt")
	}
	return out.String()
}

func TestDiscoverCommandsFromHelpAlone(t *testing.T) {
	for _, key := range []string{"JOPS_PROFILE", "JENKINS_URL", "JENKINS_USER", "JENKINS_CA_FILE", "JENKINS_TOKEN"} {
		t.Setenv(key, "not-for-help")
	}
	root := invokeLocal(t, 0, "--help")
	for _, line := range strings.Split(root, "\n") {
		if !strings.HasPrefix(line, "  jops ") {
			continue
		}
		words := strings.Fields(line)[1:]
		group := words[0]
		index := invokeLocal(t, 0, "help", group)
		if index != invokeLocal(t, 0, group, "--help") || strings.Contains(index, "not-for-help") {
			t.Fatalf("bad help for %s", group)
		}
		if len(words) < 2 || words[1][0] < 'a' || words[1][0] > 'z' {
			continue
		}
		for _, op := range strings.Split(words[1], "|") {
			detail := invokeLocal(t, 0, "help", group, op)
			if detail != invokeLocal(t, 0, group, op, "--help") || !strings.Contains(detail, "jops "+group+" "+op) || strings.Contains(detail, "not-for-help") {
				t.Fatalf("bad help for %s %s", group, op)
			}
		}
	}
	node := invokeLocal(t, 0, "node", "-h")
	if strings.Contains(node, "jops job") || !strings.Contains(node, "node create") {
		t.Fatal("node group not focused")
	}
	for _, line := range strings.Split(invokeLocal(t, 0, "help", "node", "create"), "\n") {
		if cmd, ok := strings.CutPrefix(line, "Preview: jops "); ok {
			got := invokeLocal(t, 0, strings.Fields(cmd)...)
			if !strings.Contains(got, "planned") {
				t.Fatal("example did not preview")
			}
			return
		}
	}
	t.Fatal("missing preview example")
}

func TestNodeConfigBoundaries(t *testing.T) {
	t.Setenv("JOPS_PROFILE", "missing")
	t.Setenv("JOPS_CONFIG_DIR", t.TempDir())
	draft := filepath.Join(t.TempDir(), "draft.xml")
	invokeLocal(t, 0, "node", "render", "--out", draft, "--remote-fs", "/srv/ci/a", "worker")
	a := invokeLocal(t, 0, "node", "create", "--file", draft, "worker")
	if a != invokeLocal(t, 0, "node", "create", "--remote-fs", "/srv/ci/a", "worker") || strings.Contains(a, "/srv/ci") {
		t.Fatal("inconsistent preview")
	}
	invokeLocal(t, 2, "node", "create", "--file", draft, "other")
	invokeLocal(t, 2, "node", "create", "--file", draft, "--remote-fs", "/srv/ci/a", "worker")
	invokeLocal(t, 2, "node", "create", "worker")
	invokeLocal(t, 2, "node", "create", "--file", draft, "--", "worker", "--apply")
	invokeLocal(t, 2, "node", "create", "--file", draft, "--apply=false", "worker", "--apply")
	invokeLocal(t, 2, "node", "verify", "--file", "", "worker")
	invokeLocal(t, 2, "node", "export", "--out", draft, "worker")
	invokeLocal(t, 2, "node", "verify", "--apply", "worker")
	invokeLocal(t, 2, "official", "create-node", "--remote-fs", "/srv/ci/a", "worker")
	invokeLocal(t, 2, "official", "groovy")
	invokeLocal(t, 2, "help", "node", "delete")
	invokeLocal(t, 2, "node", "create", "--file", draft, "worker", "--apply")
}

func TestNodeToolsDiscoverFromProfileWithoutReadingToken(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("JOPS_CONFIG_DIR", dir)
	t.Setenv("JAVA_HOME", dir)
	t.Setenv("JOPS_PROFILE", "")
	java := filepath.Join(dir, "bin", "java")
	if runtime.GOOS == "windows" {
		java += ".exe"
	}
	if err := os.Mkdir(filepath.Dir(java), 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{java, filepath.Join(dir, "jenkins-cli.jar")} {
		if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	invokeLocal(t, 0, "profile", "add", "--url", "https://example.org/ci", "--user", "test", "--token-file", filepath.Join(dir, "absent"), "ci")
	hash := jenkins.SHA([]byte("fixture"))
	invokeLocal(t, 0, "node", "tools", "--profile", "ci", "--out", filepath.Join(dir, "jenkins-cli-tools.json"), "--java-sha256", hash, "--jar-sha256", hash)
	invokeLocal(t, 0, "node", "tools", "--profile", "ci")
}

func TestNodeToolsRequireBothPins(t *testing.T) {
	t.Setenv("JOPS_PROFILE", "")
	t.Setenv("JENKINS_URL", "")
	dir := t.TempDir()
	t.Setenv("JOPS_CONFIG_DIR", dir)
	path := filepath.Join(dir, "tool")
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, "jenkins-cli-tools.json")
	hash := jenkins.SHA([]byte("fixture"))
	args := []string{"node", "tools", "--url", "https://example.org/", "--java", path, "--jar", path, "--out", manifest, "--java-sha256", hash}
	invokeLocal(t, 1, args...)
	args = append(args, "--jar-sha256", hash)
	var result map[string]string
	if json.Unmarshal([]byte(invokeLocal(t, 0, args...)), &result) != nil || result["status"] != "prepared" {
		t.Fatal("missing tool receipt")
	}
	invokeLocal(t, 1, args...)
	invokeLocal(t, 0, "node", "tools")
	invokeLocal(t, 1, "node", "tools", "--url", "https://other.example.org/")
	t.Setenv("JOPS_DPAPI_NODE_TOOLS", "{}")
	if tools, err := loadNodeTools(false); err != nil || tools.Java != path {
		t.Fatal("profile trust overridden")
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if tools, err := loadNodeTools(false); err != nil || tools.Check("") == nil {
		t.Fatal("changed tool accepted")
	}
}
