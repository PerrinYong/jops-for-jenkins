//go:build e2e

package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PerrinYong/jops-for-jenkins/tools/jops/cli"
	"github.com/PerrinYong/jops-for-jenkins/tools/jops/jenkins"
)

func TestRealJenkinsWorkflow(t *testing.T) {
	address := os.Getenv("JOPS_E2E_URL")
	if address == "" {
		t.Skip("run tests/e2e/test-real-jenkins.ps1 or provide an isolated loopback fixture")
	}
	u, err := url.Parse(address)
	if err != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("e2e requires an isolated loopback controller")
	}
	options := jenkins.Options{BaseURL: address, Timeout: 10 * time.Second}
	if path := os.Getenv("JOPS_E2E_TOKEN_FILE"); path != "" {
		token, err := os.ReadFile(path)
		if err != nil {
			t.Fatal("cannot read synthetic fixture token")
		}
		options.Username = "jops-test"
		options.Secret = string(token)
	}
	c, err := jenkins.New(options)
	if err != nil {
		t.Fatal(err)
	}
	var marker struct {
		Name string `json:"name"`
	}
	if _, err := c.GetJSON("job/jops-isolated-fixture/api/json?tree=name", &marker); err != nil || marker.Name != "jops-isolated-fixture" {
		t.Fatal("refusing to mutate controller without fixture marker")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var evidence *os.File
	if path := os.Getenv("JOPS_E2E_RECORDS"); path != "" {
		evidence, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer evidence.Close()
	}
	record := func(v any) {
		if evidence != nil {
			if err := json.NewEncoder(evidence).Encode(v); err != nil {
				t.Fatal(err)
			}
		}
	}
	name := fmt.Sprintf("jops-acceptance-%d", time.Now().UnixNano())
	dir := t.TempDir()
	desired := filepath.Join(dir, "desired.xml")
	xml := `<project><actions/><description>before</description><keepDependencies>false</keepDependencies><properties><hudson.model.ParametersDefinitionProperty><parameterDefinitions><hudson.model.StringParameterDefinition><name>CHANNEL</name><defaultValue>default</defaultValue></hudson.model.StringParameterDefinition></parameterDefinitions></hudson.model.ParametersDefinitionProperty></properties><scm class="hudson.scm.NullSCM"/><canRoam>true</canRoam><disabled>false</disabled><blockBuildWhenDownstreamBuilding>false</blockBuildWhenDownstreamBuilding><blockBuildWhenUpstreamBuilding>false</blockBuildWhenUpstreamBuilding><triggers/><concurrentBuild>false</concurrentBuild><builders><hudson.tasks.BatchFile><command>@echo off&#10;echo receipt&gt;receipt.txt&#10;echo ACCEPTANCE_SENTINEL&#10;exit /b 0</command></hudson.tasks.BatchFile></builders><publishers><hudson.tasks.ArtifactArchiver><artifacts>receipt.txt</artifacts></hudson.tasks.ArtifactArchiver></publishers><buildWrappers/></project>`
	if os.Getenv("JOPS_E2E_REQUIRE_PLUGINS") == "true" {
		xml = strings.Replace(xml, "<canRoam>true</canRoam>", "<assignedNode>jops-worker</assignedNode><canRoam>false</canRoam>", 1)
	}
	if err := os.WriteFile(desired, []byte(xml), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := c.PlanConfig(ctx, name, desired, true)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := c.ApplyConfig(ctx, *p, "")
	if err != nil && (receipt == nil || receipt.Status != "verification-required") {
		t.Fatal(err)
	}
	t.Logf("create receipt: %s; normalization differences: %d", receipt.Status, len(receipt.Differences))
	record(p)
	record(receipt)
	current, err := c.Config(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(current), "<description>before</description>", "<description>after</description>", 1)
	if updated == string(current) {
		t.Fatal("description missing")
	}
	if err := os.WriteFile(desired, []byte(updated), 0600); err != nil {
		t.Fatal(err)
	}
	p, err = c.PlanConfig(ctx, name, desired, false)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(dir, "before.xml")
	receipt, err = c.ApplyConfig(ctx, *p, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "verified" {
		t.Fatalf("update status %s", receipt.Status)
	}
	record(p)
	record(receipt)
	if _, err = c.ApplyConfig(ctx, *p, filepath.Join(dir, "never.xml")); err == nil {
		t.Fatal("stale plan was accepted")
	}
	// Recovery uses exactly the same plan/apply verification, never a blind
	// overwrite or automatic rollback after an uncertain network response.
	recovery, err := c.PlanConfig(ctx, name, snapshot, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.ApplyConfig(ctx, *recovery, filepath.Join(dir, "after.xml")); err != nil {
		t.Fatal(err)
	}
	// Test the agent-facing CLI with a synthetic API token. Only this loopback
	// fixture is allowed to create jobs or submit builds.
	checkCLI := func(args ...string) map[string]any {
		t.Helper()
		var out, diag bytes.Buffer
		options := []string{"--url", address, "--no-proxy"}
		if secretFile := os.Getenv("JOPS_E2E_TOKEN_FILE"); secretFile != "" {
			options = append(options, "--user", "jops-test", "--token-file", secretFile)
		}
		cmd := append(append(append([]string{}, args[:2]...), options...), args[2:]...)
		if code := cli.Run(cmd, nil, &out, &diag, "test"); code != 0 {
			t.Fatalf("%s: %s", args[1], diag.String())
		}
		var data map[string]any
		if err := json.Unmarshal(out.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		record(data)
		return data
	}
	checkCLI("connection", "test")
	checkCLI("auth", "check", name)
	checkCLI("node", "inspect", "--all")
	checkCLI("node", "doctor", "--all")
	checkCLI("job", "inspect", name)
	matches := checkCLI("job", "search", "--depth", "1", name)["matches"].([]any)
	if len(matches) != 1 || matches[0].(map[string]any)["job"] != name {
		t.Fatal("search did not recover the exact fixture name")
	}
	if checkCLI("run", "params", name)["source"] != "config" {
		t.Fatal("configured inputs missing")
	}
	pre := checkCLI("run", "preflight", "--param", "CHANNEL=candidate", name)
	if pre["config"] == nil || pre["parameterMismatches"] != nil {
		t.Fatal("preflight config missing or incorrect")
	}
	ticket, err := c.Trigger(ctx, name, url.Values{"CHANNEL": {"candidate"}})
	if err != nil {
		t.Fatal(err)
	}
	record(ticket)
	build, err := c.Watch(ctx, ticket, 100*time.Millisecond, func(event any) error { record(event); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if build.Result == nil || *build.Result != "SUCCESS" {
		t.Fatalf("unexpected result: %+v", build)
	}
	num := fmt.Sprint(build.Number)
	destination := filepath.Join(dir, "receipt")
	report := checkCLI("run", "report", "--match", "*.txt", "--dir", destination, name, num)
	if report["summary"].(map[string]any)["result"] != "SUCCESS" {
		t.Fatal("missing summary")
	}
	original, err := os.ReadFile(filepath.Join(destination, "receipt.txt"))
	if err != nil || strings.TrimSpace(string(original)) != "receipt" {
		t.Fatal("artifact readback failed")
	}
	checkCLI("artifact", "fetch", "--match", "*.txt", "--dir", filepath.Join(dir, "verified"), "--expected-sha", jenkins.SHA(original), name, num)
	bundle, err := c.Diagnose(ctx, name, build.Number, 4096)
	if err != nil {
		t.Fatal(err)
	}
	log, ok := bundle.Sources["log"].Data.(*jenkins.LogChunk)
	if !ok || !strings.Contains(log.Text, "ACCEPTANCE_SENTINEL") {
		t.Fatal("diagnostic log missing command output")
	}
	if bundle.Sources["tests"].Status != "unavailable" || bundle.Sources["stages"].Finding != "notApplicable" {
		t.Fatal("Freestyle must not suggest Pipeline REST installation")
	}
	record(bundle)
	if os.Getenv("JOPS_E2E_REQUIRE_PLUGINS") != "true" && options.Username != "" {
		if dep := bundle.Sources["tests"].Plugin; dep == nil || dep.State != "absent" {
			t.Fatalf("missing JUnit evidence: %+v", dep)
		}
		var out, diag bytes.Buffer
		args := []string{"jcasc", "schema", "--url", address, "--no-proxy", "--user", options.Username, "--token-file", os.Getenv("JOPS_E2E_TOKEN_FILE")}
		var gap struct{ Source jenkins.Evidence }
		if code := cli.Run(args, nil, &out, &diag, "e2e"); code != 1 || json.Unmarshal(out.Bytes(), &gap) != nil || gap.Source.Plugin == nil || gap.Source.Plugin.State != "absent" {
			t.Fatalf("expected missing JCasC: %s %s", &out, &diag)
		}
		record(json.RawMessage(out.Bytes()))
	}
	record(log)
	// Exercise the failure result on the actual Jenkins executor.
	current, err = c.Config(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	failure := strings.Replace(string(current), "exit /b 0", "exit /b 7", 1)
	if err := os.WriteFile(desired, []byte(failure), 0600); err != nil {
		t.Fatal(err)
	}
	p, err = c.PlanConfig(ctx, name, desired, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.ApplyConfig(ctx, *p, filepath.Join(dir, "pre-failure.xml")); err != nil {
		t.Fatal(err)
	}
	// Exercise exactly one failed build via the same entry point used by agents.
	journal := filepath.Join(dir, "events.jsonl")
	args := []string{"run", "trigger", "--url", address, "--no-proxy", "--apply", "--follow",
		"--progress", "stages", "--interval", "150ms", "--wait", "60s", "--out", filepath.Join(dir, "ticket.json"),
		"--checkpoint", journal, "--param", "CHANNEL=candidate"}
	for _, key := range []string{"JENKINS_USER", "JENKINS_AUTH_SECRET", "JENKINS_TOKEN", "JENKINS_CA_FILE"} {
		t.Setenv(key, "")
	}
	if secretFile := os.Getenv("JOPS_E2E_TOKEN_FILE"); secretFile != "" {
		args = append(args, "--user", options.Username, "--token-file", secretFile)
	}
	var events, diagnostic bytes.Buffer
	if code := cli.Run(append(args, name), nil, &events, &diagnostic, "test"); code != 3 {
		t.Fatalf("expected failed build exit 3, got %d: %s", code, diagnostic.String())
	}
	full, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("same run: journal %d events / %d bytes; stdout %d events / %d bytes",
		bytes.Count(full, []byte("\n")), len(full), bytes.Count(events.Bytes(), []byte("\n")), events.Len())
	if bytes.Count(events.Bytes(), []byte("\n")) > 5 {
		t.Fatal("repeated states in compact watch")
	}
	scanner := bufio.NewScanner(&events)
	var failed int
	for scanner.Scan() {
		var event struct {
			State   string
			Summary *jenkins.RunSummary
		}
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			t.Fatal(err)
		}
		record(json.RawMessage(scanner.Bytes()))
		if event.State == "completed" && event.Summary != nil && event.Summary.Result != nil && *event.Summary.Result == "FAILURE" {
			failed = event.Summary.Number
		}
	}
	if scanner.Err() != nil || failed <= build.Number {
		t.Fatal("missing failed build identity")
	}
	sources := checkCLI("run", "diagnose", name, fmt.Sprint(failed))["sources"].(map[string]any)
	if sources["failedSteps"] != nil || sources["stages"].(map[string]any)["status"] != "unavailable" ||
		sources["log"].(map[string]any)["status"] != "available" {
		t.Fatal("expected console fallback on failed freestyle build")
	}
	if checkCLI("run", "report", name)["summary"].(map[string]any)["number"] != float64(failed) {
		t.Fatal("lastBuild report drifted")
	}
	checkCLI("run", "params", "--source", "history", name)
	page := checkCLI("run", "find", "--limit", "1", "--result", "SUCCESS", name)
	cursor, ok := page["nextCursor"].(string)
	if !ok || page["latest"] != nil {
		t.Fatal("expected a continuation past the failed build")
	}
	older := checkCLI("run", "find", "--limit", "1", "--result", "SUCCESS", "--cursor", cursor, name)
	if older["latest"].(map[string]any)["number"] != float64(build.Number) {
		t.Fatal("prior success missing from page two")
	}
	lookup, err := c.FindRuns(ctx, name, url.Values{"CHANNEL": {"candidate"}}, 10)
	if err != nil {
		t.Fatal(err)
	}
	record(lookup)
	if lookup.Latest == nil || lookup.Latest.Number != failed || lookup.PreviousSuccess == nil || lookup.PreviousSuccess.Number != build.Number || len(lookup.PreviousSuccess.ArtifactURLs) != 1 || len(lookup.ParameterNames) != 1 || lookup.ParameterNames[0] != "CHANNEL" {
		t.Fatalf("unexpected history: %+v", lookup)
	}
	rel, err := c.RelativeLocation(lookup.PreviousSuccess.ArtifactURLs[0])
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Do(jenkins.Request{Context: ctx, Method: "GET", Endpoint: rel})
	if err != nil || res.StatusCode != 200 || strings.TrimSpace(string(res.Body)) != "receipt" {
		t.Fatal("archived receipt unavailable")
	}
	t.Log("verified: parameter filtering, distinct failed/successful runs and artifact readback")
	t.Log("verified: create, normalization reporting, update, stale plan rejection, recovery, queue/build mapping, SUCCESS/FAILURE, bounded evidence and absent plugins")
}
