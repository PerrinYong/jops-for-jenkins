//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PerrinYong/jenkins-harness/tools/jops/jenkins"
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
		options.Username = "harness-test"
		options.Secret = string(token)
	}
	c, err := jenkins.New(options)
	if err != nil {
		t.Fatal(err)
	}
	var marker struct {
		Name string `json:"name"`
	}
	if _, err := c.GetJSON("job/harness-isolated-fixture/api/json?tree=name", &marker); err != nil || marker.Name != "harness-isolated-fixture" {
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
	name := fmt.Sprintf("harness-acceptance-%d", time.Now().UnixNano())
	dir := t.TempDir()
	desired := filepath.Join(dir, "desired.xml")
	xml := `<project><actions/><description>before</description><keepDependencies>false</keepDependencies><properties/><scm class="hudson.scm.NullSCM"/><canRoam>true</canRoam><disabled>false</disabled><blockBuildWhenDownstreamBuilding>false</blockBuildWhenDownstreamBuilding><blockBuildWhenUpstreamBuilding>false</blockBuildWhenUpstreamBuilding><triggers/><concurrentBuild>false</concurrentBuild><builders><hudson.tasks.BatchFile><command>@echo off&#10;echo ACCEPTANCE_SENTINEL&#10;exit /b 0</command></hudson.tasks.BatchFile></builders><publishers/><buildWrappers/></project>`
	if os.Getenv("JOPS_E2E_REQUIRE_PLUGINS") == "true" {
		xml = strings.Replace(xml, "<canRoam>true</canRoam>", "<assignedNode>harness-worker</assignedNode><canRoam>false</canRoam>", 1)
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
	ticket, err := c.Trigger(ctx, name, nil)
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
	bundle, err := c.Diagnose(ctx, name, build.Number, 4096)
	if err != nil {
		t.Fatal(err)
	}
	log, ok := bundle.Sources["log"].Data.(*jenkins.LogChunk)
	if !ok || !strings.Contains(log.Text, "ACCEPTANCE_SENTINEL") {
		t.Fatal("diagnostic log missing command output")
	}
	if bundle.Sources["tests"].Status != "unavailable" || bundle.Sources["stages"].Status != "unavailable" {
		t.Fatal("missing plugins must be explicit")
	}
	record(bundle)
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
	ticket, err = c.Trigger(ctx, name, nil)
	if err != nil {
		t.Fatal(err)
	}
	build, err = c.Watch(ctx, ticket, 100*time.Millisecond, func(any) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if build.Result == nil || *build.Result != "FAILURE" {
		t.Fatalf("expected real build failure: %+v", build)
	}
	t.Log("verified: create, normalization reporting, update, stale plan rejection, recovery, queue/build mapping, SUCCESS/FAILURE, bounded evidence and absent plugins")
}
