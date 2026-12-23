package jenkins

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInboundDraftRejectsModifiedXML(t *testing.T) {
	original, err := RenderInboundNode("worker", "/srv/café & ci")
	if err != nil {
		t.Fatal(err)
	}
	windows := bytes.ReplaceAll(original, []byte("\n"), []byte("\r\n"))
	draft, err := InboundDraft("worker", "", windows)
	if err != nil || !bytes.Equal(original, draft) {
		t.Fatal("CRLF import failed")
	}
	for _, input := range []string{
		strings.Replace(string(original), "EXCLUSIVE", "NORMAL", 1),
		strings.Replace(string(original), ">1<", ">9<", 1),
		strings.Replace(string(original), "JNLPLauncher", "CommandLauncher", 1),
		strings.Replace(string(original), "<nodeProperties/>", "<nodeProperties><unknown/></nodeProperties>", 1),
		"<!DOCTYPE slave>" + string(original), string(original) + string(original),
	} {
		if _, err := InboundDraft("worker", "", []byte(input)); err == nil {
			t.Fatal("modified XML accepted")
		}
	}
}

func TestNodeToolsControllerAndFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fake-tool")
	if err := os.WriteFile(path, []byte("tool"), 0600); err != nil {
		t.Fatal(err)
	}
	hash := SHA([]byte("tool"))
	pins := NodeTools{JenkinsURL: "https://example.org/ci/", Java: path, Jar: path, JavaSHA256: hash, JarSHA256: hash, Transport: "webSocket"}
	if err := pins.Check(pins.JenkinsURL); err != nil {
		t.Fatal(err)
	}
	if pins.Check("https://example.org/other/") == nil {
		t.Fatal("mismatched target accepted")
	}
	for _, mutate := range []func(*NodeTools){
		func(p *NodeTools) { p.JenkinsURL = "http://example.org/" },
		func(p *NodeTools) { p.JenkinsURL = "https://user@example.org/" },
		func(p *NodeTools) { p.Java = "java" },
		func(p *NodeTools) { p.Jar = "jenkins-cli.jar" },
		func(p *NodeTools) { p.JavaSHA256 = strings.Repeat("f", 64) },
		func(p *NodeTools) { p.JarSHA256 = "" },
		func(p *NodeTools) { p.Transport = "http -noCertificateCheck" },
	} {
		p := pins
		mutate(&p)
		if p.Check("") == nil {
			t.Fatal("untrusted tool configuration accepted")
		}
	}
}
