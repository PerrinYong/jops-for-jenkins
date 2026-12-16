package jenkins

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientBoundaryAndNoAmbiguousWriteReplay(t *testing.T) {
	for _, endpoint := range []string{"//outside/api/json", "///evil.test/", "../api/json", "%2e%2e/api/json", "%252e%252e/api/json", "job/%2e%2e/foo", "https://other/api/json", "/\\other", "%2fapi/json", "%252fapi/json"} {
		c, _ := New(Options{BaseURL: "https://example.test/jenkins/"})
		if _, err := c.Do(Request{Endpoint: endpoint}); err == nil {
			t.Errorf("accepted %q", endpoint)
		}
	}
	if _, err := New(Options{BaseURL: "https://user:secret@example.test"}); err == nil {
		t.Fatal("accepted URL credentials")
	}
	for _, status := range []int{403, 500, 503} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			calls := 0
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; http.Error(w, "permission denied", status) }))
			defer s.Close()
			c, _ := New(Options{BaseURL: s.URL, Retries: 2})
			res, err := c.Do(Request{Method: "POST", Endpoint: "job/x/build"})
			if err != nil || res.StatusCode != status || calls != 1 {
				t.Fatalf("ambiguous write replayed: %d %v", calls, err)
			}
		})
	}
}

func TestClientNeverFollowsRedirectOrLeaksErrorBody(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Location", "http://foreign.test/?token=hidden")
		w.WriteHeader(302)
		fmt.Fprint(w, "secret server body")
	}))
	defer s.Close()
	c, _ := New(Options{BaseURL: s.URL, HTTPClient: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return nil }}})
	res, err := c.Do(Request{Endpoint: "api/json"})
	if err != nil || calls != 1 {
		t.Fatal("redirect followed")
	}
	msg := NewHTTPError(res).Error()
	if strings.Contains(msg, "hidden") || strings.Contains(msg, "secret server body") {
		t.Fatal("error leaks untrusted body")
	}
}

func TestQueueExpiryRecoversByQueueIDNotLatestBuild(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/queue/item/19/api/json":
			http.NotFound(w, r)
		case "/job/team/job/app/api/json":
			fmt.Fprint(w, `{"builds":[{"number":8,"queueId":20},{"number":7,"queueId":19}]}`)
		case "/job/team/job/app/7/api/json":
			fmt.Fprint(w, `{"number":7,"queueId":19,"building":false,"result":"FAILURE"}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	c, _ := New(Options{BaseURL: s.URL})
	ticket := &Ticket{"v1", "jenkins.run", c.BaseURL(), "team/app", 19, 0}
	b, err := c.Watch(context.Background(), ticket, time.Millisecond, func(any) error { return nil })
	if err != nil || b.Number != 7 || *b.Result != "FAILURE" {
		t.Fatalf("wrong recovery: %+v %v", b, err)
	}
}

func TestWatchConfirmsUnstableDuringFinalization(t *testing.T) {
	for _, tc := range []struct {
		result          string
		duration, reads int
	}{{"FAILURE", 0, 2}, {"UNSTABLE", 0, 2}, {"UNSTABLE", 450, 1}} {
		t.Run(fmt.Sprintf("%s-%d", tc.result, tc.duration), func(t *testing.T) {
			var reads atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/job/p/2/api/json" {
					t.Error("expected a read of the same build")
				}
				result := "UNSTABLE"
				if reads.Add(1) > 1 {
					result = tc.result
				}
				fmt.Fprintf(w, `{"number":2,"queueId":12,"building":false,"duration":%d,"result":%q}`, tc.duration, result)
			}))
			defer s.Close()
			c, _ := New(Options{BaseURL: s.URL})
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			completed := 0
			b, err := c.Watch(ctx, &Ticket{"v1", "jenkins.run", c.BaseURL(), "p", 12, 2}, time.Millisecond, func(v any) error {
				if v.(map[string]any)["state"] == "completed" {
					completed++
				}
				return nil
			})
			if err != nil || b == nil || b.Result == nil || *b.Result != tc.result || int(reads.Load()) != tc.reads || completed != 1 {
				t.Fatalf("unexpected build result, reads=%d completed=%d err=%v", reads.Load(), completed, err)
			}
		})
	}
}

func TestWatchTimeoutDoesNotCancelOrTrigger(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("watch mutated Jenkins")
		}
		fmt.Fprint(w, `{"id":1,"why":"no executor"}`)
	}))
	defer s.Close()
	c, _ := New(Options{BaseURL: s.URL})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := c.Watch(ctx, &Ticket{"v1", "jenkins.run", c.BaseURL(), "x", 1, 0}, time.Second, func(any) error { return nil })
	if err != context.DeadlineExceeded {
		t.Fatalf("expected deadline, got %v", err)
	}
}

func TestTailFindsFailureAtEndOfHugeLog(t *testing.T) {
	const size = int64(395 * 1024 * 1024)
	starts := []int64{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, _ := strconv.ParseInt(r.URL.Query().Get("start"), 10, 64)
		starts = append(starts, start)
		w.Header().Set("X-Text-Size", strconv.FormatInt(size, 10))
		if start == 0 {
			fmt.Fprint(w, strings.Repeat("x", 10000))
			return
		}
		fmt.Fprint(w, "ERROR: final compiler failure\nFinished: FAILURE\n")
	}))
	defer s.Close()
	c, _ := New(Options{BaseURL: s.URL})
	log, err := c.Tail(context.Background(), "x", 1, 4096)
	if err != nil {
		t.Fatal(err)
	}
	if len(starts) != 2 || starts[1] != size-4096 || !strings.Contains(log.Text, "final compiler failure") || len(log.Text) > 4096 {
		t.Fatalf("tail skipped final failure: %+v %v", log, starts)
	}
}

func TestTruncatedLogDoesNotSkipUnreadBytes(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Text-Size", "1000")
		fmt.Fprint(w, strings.Repeat("x", 100))
	}))
	defer s.Close()
	c, _ := New(Options{BaseURL: s.URL})
	log, err := c.Log(context.Background(), "x", 1, 4, 8)
	if err != nil {
		t.Fatal(err)
	}
	if !log.Truncated || log.Next != 4 || log.ServerEnd != 1000 || len(log.Text) != 8 {
		t.Fatalf("bad cursor %+v", log)
	}
}

func TestConfigDriftSnapshotAndVerification(t *testing.T) {
	current := []byte(`<project><description>old</description><unknown plugin="custom@1"><value>retain</value></unknown></project>`)
	writes := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			writes++
			current = []byte(`<project><description>server changed it</description></project>`)
		}
		w.Write(current)
	}))
	defer s.Close()
	c, _ := New(Options{BaseURL: s.URL})
	dir := t.TempDir()
	file := filepath.Join(dir, "desired.xml")
	os.WriteFile(file, []byte(`<project><description>new</description><unknown plugin="custom@1"><value>retain</value></unknown></project>`), 0600)
	p, err := c.PlanConfig(context.Background(), "x", file, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Changes) != 1 {
		t.Fatalf("unexpected diff %+v", p.Changes)
	}
	current = append(current, ' ')
	if _, err := c.ApplyConfig(context.Background(), *p, filepath.Join(dir, "no.xml")); err == nil || writes != 0 {
		t.Fatal("drift did not prevent write")
	}
	p, err = c.PlanConfig(context.Background(), "x", file, false)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := filepath.Join(dir, "snapshot.xml")
	r, err := c.ApplyConfig(context.Background(), *p, snapshot)
	if err == nil || r.Status != "verification-required" || writes != 1 {
		t.Fatalf("false verification: %+v %v", r, err)
	}
	data, _ := os.ReadFile(snapshot)
	if !strings.Contains(string(data), "retain") {
		t.Fatal("snapshot lost unknown plugin data")
	}
}

func TestXMLRejectsMultipleRootsAndDTD(t *testing.T) {
	if _, err := XMLFields([]byte(`<?xml version='1.1' encoding='UTF-8'?><project/>`)); err != nil {
		t.Fatal(err)
	}
	for _, xml := range []string{`<a/><b/>`, `<!DOCTYPE a SYSTEM "file:///x"><a/>`, `<a>`} {
		if _, err := XMLFields([]byte(xml)); err == nil {
			t.Errorf("accepted %s", xml)
		}
	}
}
