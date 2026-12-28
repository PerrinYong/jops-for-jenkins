package jenkins

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestDiagnoseParallelSteps(t *testing.T) {
	const base = "/ci/job/team/job/p/17/"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("unexpected write")
		}
		switch r.URL.Path {
		case "/ci/job/team/job/p/lastBuild/api/json":
			fmt.Fprint(w, `{"number":17,"result":"FAILURE"}`)
		case base + "testReport/api/json":
			fmt.Fprint(w, `{"failCount":1}`)
		case base + "wfapi/describe":
			fmt.Fprint(w, `{"stages":[{"id":"1","name":"Build","status":"FAILED"},{"id":"2","status":"ABORTED"}]}`)
		case base + "execution/node/1/wfapi/describe":
			fmt.Fprint(w, `{"id":"1","stageFlowNodes":[
				{"id":"7","name":"bat","parentNodes":["5"],"status":"FAILED","parameterDescription":"private","_links":{"log":{"href":"https://example.invalid/somewhere"}}},
				{"id":"5","name":"echo","parentNodes":["3"],"status":"SUCCESS"},
				{"id":"6","name":"Branch: test"},
				{"id":"8","name":"sh","parentNodes":["6"],"status":"FAILED"},
				{"id":"9","status":"ABORTED"},{"id":"7","status":"FAILED"}]}`)
		case base + "execution/node/3/wfapi/describe":
			fmt.Fprint(w, `{"id":"3","name":"Branch: compiler"}`)
		case base + "execution/node/7/wfapi/log":
			fmt.Fprint(w, `{"nodeId":"7","text":"token=example-value MISSING_HEADER"}`)
		case base + "execution/node/8/wfapi/log":
			fmt.Fprint(w, `{"nodeId":"8","text":"assertion failed","hasMore":true}`)
		case base + "logText/progressiveText":
			w.Header().Set("X-Text-Size", "2048")
			fmt.Fprint(w, strings.Repeat("s", 2048))
		default:
			t.Error("unexpected request", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	c, _ := New(Options{BaseURL: s.URL + "/ci"})
	b, err := c.Diagnose(context.Background(), "team/p", 0, 256)
	if err != nil {
		t.Fatal(err)
	}
	steps := b.Sources["failedSteps"].Data.([]FailedStep)
	if b.Number != 17 || len(steps) != 2 || steps[0].Branch != "compiler" || steps[0].StepID != "7" ||
		steps[1].Branch != "test" || steps[1].Log.Status != "truncated" || b.Sources["tests"].Status != "available" {
		t.Fatalf("unexpected evidence: %+v", b.Sources)
	}
	first := steps[0].Log.Data.(string)
	tail := b.Sources["log"].Data.(*LogChunk)
	if strings.Contains(first, "example-value") || !strings.Contains(first, "MISSING_HEADER") ||
		len(first)+len(steps[1].Log.Data.(string))+len(tail.Text) != 256 {
		t.Fatalf("unexpected step log or budget: %+v", steps)
	}
}

func TestFailedStepFallback(t *testing.T) {
	for _, tc := range []struct{ name, stage, detail, log, status, logStatus string }{
		{"unsafe stage", "../8", "", "", "unknown", ""},
		{"forbidden", "1", "", "", "inaccessible", ""},
		{"slow stage", "1", "slow", "", "unknown", ""},
		{"mismatched stage", "1", `{"id":"2"}`, "", "unknown", ""},
		{"unsafe step", "1", `{"id":"1","stageFlowNodes":[{"id":"../2","status":"FAILED"}]}`, "", "unavailable", ""},
		{"no failed node", "1", `{"id":"1","stageFlowNodes":[{"id":"2","status":"ABORTED"}]}`, "", "unavailable", ""},
		{"log denied", "1", "valid", "", "available", "inaccessible"},
		{"wrong log", "1", "valid", `{"nodeId":"3","text":"other"}`, "available", "unknown"},
		{"missing log", "1", "valid", `{"nodeId":"2"}`, "available", "unavailable"},
		{"invalid JSON", "1", "valid", "<html>", "available", "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/job/p/1/api/json":
					fmt.Fprint(w, `{"number":1,"result":"FAILURE"}`)
				case "/pluginManager/api/json":
					fmt.Fprint(w, `{"plugins":[]}`)
				case "/job/p/1/testReport/api/json":
					http.NotFound(w, r)
				case "/job/p/1/wfapi/describe":
					fmt.Fprintf(w, `{"stages":[{"id":%q,"status":"FAILED"}]}`, tc.stage)
				case "/job/p/1/execution/node/1/wfapi/describe":
					switch tc.detail {
					case "":
						w.WriteHeader(403)
					case "slow":
						select {
						case <-r.Context().Done():
						case <-time.After(2 * time.Second):
							t.Error("stage request did not time out")
						}
					case "valid":
						fmt.Fprint(w, `{"id":"1","stageFlowNodes":[{"id":"2","status":"FAILED","parentNodes":["4","5"]}]}`)
					default:
						fmt.Fprint(w, tc.detail)
					}
				case "/job/p/1/execution/node/2/wfapi/log":
					if tc.log == "" {
						w.WriteHeader(403)
					} else {
						fmt.Fprint(w, tc.log)
					}
				case "/job/p/1/logText/progressiveText":
					w.Header().Set("X-Text-Size", "8")
					fmt.Fprint(w, "fallback")
				default:
					t.Error("unexpected request", r.URL.Path)
				}
			}))
			defer s.Close()
			c, _ := New(Options{BaseURL: s.URL})
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			b, err := c.Diagnose(ctx, "p", 1, 8)
			if err != nil {
				t.Fatal(err)
			}
			result := b.Sources["failedSteps"]
			if result.Status != tc.status || b.Sources["log"].Data.(*LogChunk).Text != "fallback" {
				t.Fatal(b.Sources)
			}
			if tc.logStatus != "" {
				step := result.Data.([]FailedStep)[0]
				if step.Branch != "" || step.Log.Status != tc.logStatus || step.Log.Data != nil {
					t.Fatal(step)
				}
			}
		})
	}
}

func TestFailedStepLimits(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/execution/node/1/wfapi/describe" {
			fmt.Fprint(w, `{"id":"1","stageFlowNodes":[{"id":"2","status":"FAILED"},{"id":"3","status":"FAILED"},{"id":"4","status":"FAILED"},{"id":"5","status":"FAILED"},{"id":"6","status":"FAILED"}]}`)
			return
		}
		id := strings.Split(r.URL.Path, "/")[3]
		if id < "2" || id > "5" {
			t.Error("unbounded lookup")
		}
		fmt.Fprintf(w, `{"nodeId":%q,"text":"earlier 中文!"}`, id)
	}))
	defer s.Close()
	c, _ := New(Options{BaseURL: s.URL})
	result, used := c.failedSteps(context.Background(), "", []Stage{{ID: "1", Status: "FAILED"}}, 20)
	steps := result.Data.([]FailedStep)
	if len(steps) != 4 || result.Status != "truncated" || used > 20 {
		t.Fatal(result, used)
	}
	for _, step := range steps {
		text := step.Log.Data.(string)
		if !utf8.ValidString(text) || !strings.HasSuffix(text, "文!") || step.Log.Status != "truncated" {
			t.Fatal(step)
		}
	}
}
