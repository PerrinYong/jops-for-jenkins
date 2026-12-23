package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNodeRenderOffline(t *testing.T) {
	t.Setenv("JOPS_PROFILE", "missing")
	t.Setenv("JENKINS_URL", "not a connection")
	for _, root := range []string{"/srv/ci/worker & build", `D:\CI Work\节点`} {
		out := filepath.Join(t.TempDir(), "node.xml")
		cmd := []string{"node", "render", "--remote-fs", root, "--out", out, "worker-1"}
		var stdout, stderr bytes.Buffer
		if code := Run(cmd, nil, &stdout, &stderr, "test"); code != 0 {
			t.Fatal(code, stderr.String())
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		var node struct {
			Name      string `xml:"name"`
			Label     string `xml:"label"`
			Root      string `xml:"remoteFS"`
			Mode      string `xml:"mode"`
			Executors int    `xml:"numExecutors"`
			WebSocket bool   `xml:"launcher>webSocket"`
		}
		if err = xml.Unmarshal(data, &node); err != nil || node.Name != "worker-1" || node.Label != node.Name ||
			node.Root != root || node.Mode != "EXCLUSIVE" || node.Executors != 1 || !node.WebSocket {
			t.Fatal("invalid inbound XML", err)
		}
		var result map[string]string
		if json.Unmarshal(stdout.Bytes(), &result) != nil || result["kind"] != "jenkins.node.render" ||
			result["sha256"] != fmt.Sprintf("%x", sha256.Sum256(data)) || strings.Contains(stdout.String(), root) {
			t.Fatal("unexpected receipt")
		}
		cmd[3] = "/srv/changed"
		if code := Run(cmd, nil, &stdout, &stderr, "test"); code != 1 {
			t.Fatal("existing output accepted")
		}
		if after, err := os.ReadFile(out); err != nil || !bytes.Equal(after, data) {
			t.Fatal("existing output changed")
		}
	}
}

func TestNodeRenderRejectsUnsafeInputs(t *testing.T) {
	for _, pair := range [][2]string{
		{"built-in", "/srv/ci"}, {"master", "/srv/ci"}, {"worker || linux", "/srv/ci"}, {"<node>", "/srv/ci"},
		{"ok", "/"}, {"ok", "../tmp"}, {"ok", "/srv/../etc"}, {"ok", "//server/share"}, {"ok", `C:\`},
		{"ok", `C:\build\..\etc`}, {"ok", "/ci/\nworker"}, {"ok", "/ci/$VAR"}, {"ok", "/ci/\x00"},
	} {
		out := filepath.Join(t.TempDir(), "never.xml")
		var stdout, stderr bytes.Buffer
		args := []string{"node", "render", "--remote-fs", pair[1], "--out", out, pair[0]}
		if code := Run(args, nil, &stdout, &stderr, "test"); code != 2 || stdout.Len() != 0 {
			t.Fatalf("accepted invalid name or root: %q", pair)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatal("wrote invalid node")
		}
	}
}
