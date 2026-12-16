package jenkins

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestRenderPipelinePreservesSourceAndSandbox(t *testing.T) {
	script := []byte("node('windows') { echo '中文 & <build>'; if (2 > 1) { echo \"ok\" } }\r\n")
	data, err := RenderPipeline(script)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Definition struct {
			Script  string `xml:"script"`
			Sandbox bool   `xml:"sandbox"`
		} `xml:"definition"`
	}
	if err := xml.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if config.Definition.Script != string(script) || !config.Definition.Sandbox {
		t.Fatal("source changed or sandbox disabled")
	}
	for _, invalid := range [][]byte{nil, []byte(" \n"), {0xff}, []byte("echo '\x00'")} {
		if _, err := RenderPipeline(invalid); err == nil {
			t.Fatal("accepted invalid source")
		}
	}
}

func TestRenderSCMPipelineIncludesReviewedGitContract(t *testing.T) {
	data, err := RenderSCMPipeline(SCMPipelineOptions{
		RepositoryURL:       "ssh://git@example.test/team/repo.git",
		CredentialsID:       "team-git-ssh",
		Branch:              "*/release",
		ScriptPath:          "ci/Jenkinsfile",
		RecursiveSubmodules: true,
		ParentCredentials:   true,
		CheckoutTimeout:     45,
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, expected := range []string{
		"CpsScmFlowDefinition",
		"hudson.plugins.git.GitSCM",
		"ssh://git@example.test/team/repo.git",
		"<credentialsId>team-git-ssh</credentialsId>",
		"<name>*/release</name>",
		"<scriptPath>ci/Jenkinsfile</scriptPath>",
		"<recursiveSubmodules>true</recursiveSubmodules>",
		"<parentCredentials>true</parentCredentials>",
		"<timeout>45</timeout>",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("rendered XML missing %q", expected)
		}
	}
	if _, err := XMLFields(data); err != nil {
		t.Fatal(err)
	}
}

func TestRenderSCMPipelineRejectsCredentialsAndPathEscape(t *testing.T) {
	for _, options := range []SCMPipelineOptions{
		{RepositoryURL: "https://user:password@example.test/repo.git"},
		{RepositoryURL: "https://token@example.test/repo.git"},
		{RepositoryURL: "https://example.test/repo.git?token=secret"},
		{RepositoryURL: "https://example.test/repo.git", ScriptPath: "../Jenkinsfile"},
		{RepositoryURL: "https://example.test/repo.git", ScriptPath: ".."},
		{RepositoryURL: "https://example.test/repo.git", ScriptPath: "C:/Jenkinsfile"},
		{RepositoryURL: "git@example.test:repo.git?query"},
		{RepositoryURL: "git@example.test:repo.git#fragment"},
		{RepositoryURL: "https://example.test/repo.git", ScriptPath: `ci\Jenkinsfile`},
		{RepositoryURL: "https://example.test/repo.git", CheckoutTimeout: 241},
	} {
		if _, err := RenderSCMPipeline(options); err == nil {
			t.Fatalf("accepted invalid options: %+v", options)
		}
	}
}
