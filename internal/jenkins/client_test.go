package jenkins

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientUsesBasePathAndPreemptiveAuthentication(t *testing.T) {
	t.Parallel()
	expectedAuthorization := "Basic " + base64.StdEncoding.EncodeToString([]byte("agent:token"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jenkins/api/json" {
			t.Fatalf("path = %q, want /jenkins/api/json", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != expectedAuthorization {
			t.Fatalf("Authorization = %q, want preemptive Basic auth", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	client, err := New(Options{BaseURL: server.URL + "/jenkins", Username: "agent", Token: "token"})
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]bool
	if _, err := client.GetJSON("/api/json", &result); err != nil {
		t.Fatal(err)
	}
	if !result["ok"] {
		t.Fatal("expected decoded response")
	}
}

func TestClientRetriesMutatingRequestWithCrumbAndCookie(t *testing.T) {
	t.Parallel()
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/crumbIssuer/api/json":
			http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: "session", Path: "/"})
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"crumbRequestField":"Jenkins-Crumb","crumb":"crumb-value"}`))
		case "/job/example/build":
			requests++
			cookie, _ := r.Cookie("JSESSIONID")
			if r.Header.Get("Jenkins-Crumb") != "crumb-value" || cookie == nil || cookie.Value != "session" {
				http.Error(w, "No valid crumb was included in the request", http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusCreated)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := New(Options{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(Request{Method: http.MethodPost, Endpoint: "/job/example/build"})
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusCreated)
	}
	if requests != 2 {
		t.Fatalf("build requests = %d, want 2", requests)
	}
}

func TestClientRejectsEndpointEscape(t *testing.T) {
	t.Parallel()
	client, err := New(Options{BaseURL: "https://jenkins.example/jenkins/"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Do(Request{Endpoint: "../api/json"}); err == nil {
		t.Fatal("expected endpoint escape to fail")
	}
}
