//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PerrinYong/jops-for-jenkins/tools/jops/cli"
	"github.com/PerrinYong/jops-for-jenkins/tools/jops/jenkins"
)

func TestRealPipelineAndJCasC(t *testing.T) {
	if os.Getenv("JOPS_E2E_URL") == "" {
		t.Skip("no fixture")
	}
	u, err := url.Parse(os.Getenv("JOPS_E2E_URL"))
	if err != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("e2e requires an isolated loopback controller")
	}
	token, err := os.ReadFile(os.Getenv("JOPS_E2E_TOKEN_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := jenkins.New(jenkins.Options{BaseURL: os.Getenv("JOPS_E2E_URL"), Username: "jops-test", Secret: string(token), Timeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	var marker struct {
		Name string `json:"name"`
	}
	if _, err := c.GetJSON("job/jops-isolated-fixture/api/json?tree=name", &marker); err != nil || marker.Name != "jops-isolated-fixture" {
		t.Fatal("refusing to mutate controller without fixture marker")
	}
	var plugins struct {
		Plugins []struct {
			ShortName string `json:"shortName"`
			Version   string `json:"version"`
			Active    bool   `json:"active"`
		} `json:"plugins"`
	}
	if _, err := c.GetJSON("pluginManager/api/json?tree=plugins[shortName,version,active]", &plugins); err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, p := range plugins.Plugins {
		if p.Active {
			found[p.ShortName] = p.Version
		}
	}
	if found["configuration-as-code"] == "" || found["workflow-cps"] == "" || found["git"] == "" {
		if os.Getenv("JOPS_E2E_REQUIRE_PLUGINS") == "true" {
			t.Fatal("required fixture plugins are not active")
		}
		t.Skip("run with -WithPlugins for Pipeline/JCasC acceptance")
	}
	t.Logf("plugin versions: %v", found)
	lockedData, err := os.ReadFile("plugins.lock.json")
	if err != nil {
		t.Fatal(err)
	}
	var locked struct {
		Plugins []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(lockedData, &locked); err != nil {
		t.Fatal(err)
	}
	home := os.Getenv("JENKINS_HOME")
	_, catalogErr := os.Stat(filepath.Join(home, "updates", "fixture.json"))
	exerciseInstall := os.Getenv("JOPS_E2E_INSTALL_PLUGIN") == "true"
	if exerciseInstall && (home == "" || catalogErr != nil) {
		t.Fatal("missing local fixture update site")
	}
	var restVersion string
	for _, plugin := range locked.Plugins {
		if exerciseInstall && plugin.Name == "pipeline-rest-api" {
			restVersion = plugin.Version
			if found[plugin.Name] != "" {
				t.Fatal("expected Pipeline without Pipeline REST API")
			}
			continue
		}
		if found[plugin.Name] != plugin.Version {
			t.Fatalf("fixture plugin inactive or wrong version: %s", plugin.Name)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	var records *os.File
	if path := os.Getenv("JOPS_E2E_RECORDS"); path != "" {
		records, err = os.OpenFile(path+".maintenance.jsonl", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer records.Close()
	}
	record := func(value any) error {
		if records == nil {
			return nil
		}
		return json.NewEncoder(records).Encode(value)
	}
	if exerciseInstall {
		t.Setenv("JOPS_CONFIG_DIR", home)
		testPluginInstall(t, ctx, c, restVersion, record)
	}
	// Exercise the public CLI, not just the transport library, on real APIs.
	for _, command := range [][]string{{"discover"}, {"node", "inspect", "jops-worker"}, {"plugin", "inventory"}, {"jcasc", "schema"}} {
		prefix := 2
		if command[0] == "discover" {
			prefix = 1
		}
		args := append(append([]string{}, command[:prefix]...), "--url", c.BaseURL(), "--user", "jops-test", "--auth-secret-file", os.Getenv("JOPS_E2E_TOKEN_FILE"))
		args = append(args, command[prefix:]...)
		var out, stderr bytes.Buffer
		if code := cli.Run(args, nil, &out, &stderr, "e2e"); code != 0 {
			t.Fatalf("%s exited %d: %s", command[0], code, &stderr)
		}
		var value any
		if err := json.Unmarshal(out.Bytes(), &value); err != nil {
			t.Fatal(err)
		}
		// JCasC schema is the plugin's own schema, not a JOps envelope.
		if command[0] != "jcasc" {
			if err := record(value); err != nil {
				t.Fatal(err)
			}
		}
	}
	var schema any
	if _, err := c.GetJSON("configuration-as-code/schema", &schema); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		body   string
		status int
	}{{"jenkins:\n  systemMessage: check-must-not-apply\n", 200}, {"jenkins:\n  notARealJenkinsSetting: true\n", 400}} {
		r, err := c.Do(jenkins.Request{Context: ctx, Method: "POST", Endpoint: "configuration-as-code/check", Header: http.Header{"Content-Type": {"application/yaml"}}, Body: []byte(test.body)})
		if err != nil || r.StatusCode != test.status {
			t.Fatalf("JCasC check failed or returned unexpected status: %v", err)
		}
		var diagnostics []any
		if err := json.Unmarshal(r.Body, &diagnostics); err != nil {
			t.Fatal("JCasC check did not return diagnostic JSON")
		}
		yamlPath := filepath.Join(t.TempDir(), "check.yaml")
		if err := os.WriteFile(yamlPath, []byte(test.body), 0600); err != nil {
			t.Fatal(err)
		}
		var out, stderr bytes.Buffer
		code := cli.Run([]string{"jcasc", "check", "--url", c.BaseURL(), "--user", "jops-test", "--auth-secret-file", os.Getenv("JOPS_E2E_TOKEN_FILE"), "--file", yamlPath}, nil, &out, &stderr, "e2e")
		if (test.status == 200 && code != 0) || (test.status == 400 && code != 1) {
			t.Fatalf("unexpected JCasC CLI exit %d", code)
		}
		var value any
		if err := json.Unmarshal(out.Bytes(), &value); err != nil {
			t.Fatal(err)
		}
		if err := record(value); err != nil {
			t.Fatal(err)
		}
	}
	// Export stays in test memory; never log controller config/secret references.
	exported, err := c.Do(jenkins.Request{Context: ctx, Method: "POST", Endpoint: "configuration-as-code/export"})
	if err != nil || exported.StatusCode != 200 {
		t.Fatal("cannot verify JCasC check side effects")
	}
	if strings.Contains(string(exported.Body), "check-must-not-apply") {
		t.Fatal("validation unexpectedly applied YAML")
	}
	scmName := fmt.Sprintf("scm-pipeline-acceptance-%d", time.Now().UnixNano())
	scmFile := filepath.Join(t.TempDir(), "scm-pipeline.xml")
	var scmOut, scmErr bytes.Buffer
	if code := cli.Run([]string{
		"job", "render-scm",
		"--scm-url", "https://example.invalid/jops/repository.git",
		"--branch", "*/main",
		"--script-path", "ci/Jenkinsfile",
		"--recursive-submodules",
		"--parent-credentials",
		"--out", scmFile,
	}, nil, &scmOut, &scmErr, "e2e"); code != 0 {
		t.Fatalf("render-scm exited %d: %s", code, &scmErr)
	}
	var scmRender any
	if err := json.Unmarshal(scmOut.Bytes(), &scmRender); err != nil {
		t.Fatal(err)
	}
	if err := record(scmRender); err != nil {
		t.Fatal(err)
	}
	scmPlan, err := c.PlanConfig(ctx, scmName, scmFile, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(scmPlan.Plugins) != 4 {
		t.Fatal("missing SCM dependency checks")
	}
	for _, p := range scmPlan.Plugins {
		if p.State != "active" {
			t.Fatalf("unexpected SCM dependency %+v", p)
		}
	}
	if err := record(scmPlan); err != nil {
		t.Fatal(err)
	}
	scmReceipt, err := c.ApplyConfig(ctx, *scmPlan, "")
	if err != nil && (scmReceipt == nil || scmReceipt.Status != "verification-required") {
		t.Fatal(err)
	}
	scmLive, err := c.Config(ctx, scmName)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(scmLive), "CpsScmFlowDefinition") || !strings.Contains(string(scmLive), "recursiveSubmodules") {
		t.Fatal("real Jenkins did not preserve the rendered SCM Pipeline contract")
	}
	name := fmt.Sprintf("pipeline-acceptance-%d", time.Now().UnixNano())
	file := filepath.Join(t.TempDir(), "pipeline.xml")
	script, err := os.ReadFile("../../examples/maintenance.Jenkinsfile")
	if err != nil {
		t.Fatal(err)
	}
	configuration, err := jenkins.RenderPipeline(script)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, configuration, 0600); err != nil {
		t.Fatal(err)
	}
	p, err := c.PlanConfig(ctx, name, file, true)
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.ApplyConfig(ctx, *p, "")
	if err != nil && (r == nil || r.Status != "verification-required") {
		t.Fatal(err)
	}
	ticket, err := c.Trigger(ctx, name, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.Watch(ctx, ticket, 200*time.Millisecond, record)
	if err != nil {
		t.Fatal(err)
	}
	if b.Result == nil || *b.Result != "SUCCESS" {
		t.Fatal("real Pipeline did not succeed")
	}
	report, _, err := c.Report(ctx, name, b.Number, true)
	if err != nil {
		t.Fatal(err)
	}
	progress := report["progress"].(jenkins.Progress)
	if progress.Source != "wfapi" || len(progress.Stages) == 0 {
		t.Fatal("missing real Pipeline stage statuses")
	}
	if err := record(report); err != nil {
		t.Fatal(err)
	}
	lookup, err := c.FindRuns(ctx, name, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if lookup.Latest == nil || lookup.Latest.Number != b.Number || lookup.PreviousSuccess != nil || len(lookup.Latest.ArtifactURLs) == 0 {
		t.Fatalf("unexpected Pipeline history: %+v", lookup)
	}
	if err := record(lookup); err != nil {
		t.Fatal(err)
	}
	bundle, err := c.Diagnose(ctx, name, b.Number, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Sources["stages"].Status != "available" || bundle.Sources["stages"].Finding != "noFailedStages" {
		t.Fatalf("Pipeline REST unavailable: %+v", bundle.Sources["stages"])
	}
	log, ok := bundle.Sources["log"].Data.(*jenkins.LogChunk)
	if !ok || !strings.Contains(log.Text, "MAINTENANCE_CHECK_PASSED") {
		t.Fatal("Pipeline evidence missing")
	}
	if err := record(bundle); err != nil {
		t.Fatal(err)
	}
	// Configure a controlled failure, inspect evidence, then repair the source
	// and execute again. This is on-demand maintenance, not ongoing monitoring.
	for _, fail := range []bool{true, false} {
		live, err := c.Config(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		from, to, want := "def failCheck = false", "def failCheck = true", "FAILURE"
		if !fail {
			from, to, want = to, from, "SUCCESS"
		}
		changed := strings.Replace(string(live), from, to, 1)
		if changed == string(live) {
			t.Fatal("Pipeline source change was not applied")
		}
		desired := filepath.Join(t.TempDir(), "desired.xml")
		if err := os.WriteFile(desired, []byte(changed), 0600); err != nil {
			t.Fatal(err)
		}
		plan, err := c.PlanConfig(ctx, name, desired, false)
		if err != nil {
			t.Fatal(err)
		}
		receipt, err := c.ApplyConfig(ctx, *plan, filepath.Join(t.TempDir(), "before.xml"))
		if err != nil || receipt.Status != "verified" {
			t.Fatalf("Pipeline update failed: %v", err)
		}
		ticket, err := c.Trigger(ctx, name, nil)
		if err != nil {
			t.Fatal(err)
		}
		build, err := c.Watch(ctx, ticket, 200*time.Millisecond, record)
		if err != nil {
			t.Fatalf("watch after maintenance: %v", err)
		}
		if build.Result == nil {
			t.Fatalf("build #%d ended without a result", build.Number)
		}
		if *build.Result != want {
			t.Fatalf("build #%d after maintenance: want %s, got %s (building=%t duration=%dms)", build.Number, want, *build.Result, build.Building, build.Duration)
		}
		evidence, err := c.Diagnose(ctx, name, build.Number, 4096)
		if err != nil {
			t.Fatal(err)
		}
		if evidence.Sources["tests"].Status != "available" || len(build.Artifacts) == 0 {
			t.Fatal("JUnit or artifact evidence missing")
		}
		if err := record(evidence); err != nil {
			t.Fatal(err)
		}
	}
	// Exercise the orchestration asset with three calls to our safe smoke Job.
	// Logical Windows/macOS branches use the same Windows fixture here: this
	// verifies orchestration/executor behavior, NOT actual macOS compatibility.
	orchestration, err := os.ReadFile("../../examples/orchestrate.Jenkinsfile")
	if err != nil {
		t.Fatal(err)
	}
	orchestration = []byte(strings.NewReplacer("team/check-windows", name, "team/check-macos", name, "team/package", name).Replace(string(orchestration)))
	orchestrated := runFixturePipeline(t, ctx, c, name+"-orchestrate", orchestration, record)
	if orchestrated.Result == nil || *orchestrated.Result != "SUCCESS" {
		t.Fatal("downstream orchestration did not succeed")
	}
	// Make the sibling write after the bat failure, independent of worker speed.
	parallel := name + "-parallel"
	failed := runFixturePipeline(t, ctx, c, parallel, []byte(`node('jops-worker') {
  stage('Build') {
    def finished = false
    timeout(time: 1, unit: 'MINUTES') {
      parallel compiler: {
        try { bat '@echo MISSING_HEADER_123 & exit /b 7' }
        finally { finished = true }
      }, sibling: {
        while (!finished) { sleep 1 }
        echo 'SIBLING_NOISE ' * 800
      }
    }
  }
}`), record)
	if failed.Result == nil || *failed.Result != "FAILURE" {
		t.Fatal("expected a failed parallel build")
	}
	var out, stderr bytes.Buffer
	args := []string{"run", "diagnose", "--url", c.BaseURL(), "--no-proxy", "--user", "jops-test",
		"--token-file", os.Getenv("JOPS_E2E_TOKEN_FILE"), "--max-bytes", "8192", parallel, fmt.Sprint(failed.Number)}
	if code := cli.Run(args, nil, &out, &stderr, "e2e"); code != 0 {
		t.Fatalf("diagnose exited %d: %s", code, &stderr)
	}
	var result struct {
		Sources struct {
			FailedSteps struct{ Data []jenkins.FailedStep }
			Log         struct{ Data jenkins.LogChunk }
		}
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	tail := result.Sources.Log.Data.Text
	if !strings.Contains(tail, "SIBLING_NOISE") || strings.Contains(tail, "MISSING_HEADER_123") {
		t.Fatal("fixture did not bury the error in sibling output")
	}
	steps := result.Sources.FailedSteps.Data
	if len(steps) != 1 || steps[0].Stage != "Build" || steps[0].Branch != "compiler" ||
		steps[0].Step != "Windows Batch Script" || steps[0].Log.Status != "available" ||
		strings.TrimSpace(fmt.Sprint(steps[0].Log.Data)) != "MISSING_HEADER_123" {
		t.Fatalf("expected isolated compiler output, got %+v", steps)
	}
	if err := record(json.RawMessage(out.Bytes())); err != nil {
		t.Fatal(err)
	}
	t.Log("verified failed parallel branch and isolated step log outside the console tail")
	t.Log("verified JCasC startup/node/global+node env, real worker execution, Pipeline create/update/failure-analysis/repair, downstream orchestration on one executor, JUnit/artifacts/stages and JCasC check/no-apply")
}

func runFixturePipeline(t *testing.T, ctx context.Context, c *jenkins.Client, name string, script []byte, record func(any) error) *jenkins.Build {
	t.Helper()
	xml, err := jenkins.RenderPipeline(script)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "pipeline.xml")
	if err := os.WriteFile(file, xml, 0600); err != nil {
		t.Fatal(err)
	}
	plan, err := c.PlanConfig(ctx, name, file, true)
	if err != nil {
		t.Fatal(err)
	}
	created, err := c.ApplyConfig(ctx, *plan, "")
	if err != nil && (created == nil || created.Status != "verification-required") {
		t.Fatal(err)
	}
	ticket, err := c.Trigger(ctx, name, nil)
	if err != nil {
		t.Fatal(err)
	}
	build, err := c.Watch(ctx, ticket, 200*time.Millisecond, record)
	if err != nil {
		t.Fatal(err)
	}
	return build
}

func testPluginInstall(t *testing.T, ctx context.Context, c *jenkins.Client, restVersion string, record func(any) error) {
	const job = "fixture-missing-rest"
	b := runFixturePipeline(t, ctx, c, job, []byte(`stage('Build') { error 'isolated-marker' }`), record)
	if b.Result == nil || *b.Result != "FAILURE" {
		t.Fatal("expected failed Pipeline")
	}
	run := func(group, cmd string, extra ...string) []byte {
		args := []string{group, cmd, "--url", c.BaseURL(), "--no-proxy", "--user", "jops-test", "--token-file", os.Getenv("JOPS_E2E_TOKEN_FILE")}
		var out, diag bytes.Buffer
		if code := cli.Run(append(args, extra...), nil, &out, &diag, "e2e"); code != 0 {
			t.Fatalf("%s failed: %s %s", cmd, &diag, &out)
		}
		if err := record(json.RawMessage(out.Bytes())); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	diagnose := func() jenkins.Bundle {
		var data jenkins.Bundle
		if err := json.Unmarshal(run("run", "diagnose", job, fmt.Sprint(b.Number)), &data); err != nil {
			t.Fatal(err)
		}
		if data.Number != b.Number || data.Sources["log"].Status != "available" {
			t.Fatal("missing fallback")
		}
		return data
	}
	before := diagnose()
	var report struct{ Progress jenkins.Progress }
	if err := json.Unmarshal(run("run", "report", job, fmt.Sprint(b.Number)), &report); err != nil || report.Progress.Source != "console" || report.Progress.StageEvidence == nil || report.Progress.StageEvidence.Plugin == nil || report.Progress.StageEvidence.Plugin.State != "absent" {
		t.Fatalf("missing report fallback: %+v", report)
	}
	stage := before.Sources["stages"]
	if stage.Plugin == nil || stage.Status != "unavailable" || stage.Fallback != "sources.log" || stage.Plugin.State != "absent" || before.Sources["failedSteps"].Status != "" {
		t.Fatalf("before install: %+v", stage)
	}
	for _, tc := range []struct {
		status string
		args   []string
	}{
		{"planned", []string{"pipeline-rest-api"}},
		{"verified", []string{"--apply", "pipeline-rest-api"}},
		{"unchanged", []string{"--apply", "pipeline-rest-api"}},
	} {
		var receipt jenkins.InstallReceipt
		if err := json.Unmarshal(run("plugin", "install", tc.args...), &receipt); err != nil || receipt.Status != tc.status || tc.status != "planned" && receipt.Plugin.Version != restVersion {
			t.Fatalf("install receipt: %+v", receipt)
		}
	}
	after := diagnose()
	if after.Sources["stages"].Finding != "failedStages" || after.Sources["failedSteps"].Status != "available" {
		t.Fatalf("after install: %+v", after.Sources["stages"])
	}
	t.Log("verified missing Pipeline REST API, bounded fallback, preview, dynamic installation and readback on the same failed run")
}
