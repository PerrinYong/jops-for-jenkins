package jenkins

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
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

	client, err := New(Options{BaseURL: server.URL + "/jenkins", Username: "agent", Secret: "token"})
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

func TestClientAcceptsLegacyTokenAndRejectsAmbiguousSecrets(t *testing.T) {
	dummyPreferred := "dummy-preferred"
	dummyLegacy := "dummy-legacy"
	if _, err := New(Options{BaseURL: "https://jenkins.example", Username: "agent", Token: dummyLegacy}); err != nil {
		t.Fatalf("legacy Token should remain compatible: %v", err)
	}
	if _, err := New(Options{BaseURL: "https://jenkins.example", Username: "agent", Secret: dummyPreferred, Token: dummyLegacy}); err == nil {
		t.Fatal("different Secret and legacy Token must be rejected")
	}
}

func TestClientRetriesMutatingRequestWithCrumbAndCookie(t *testing.T) {
	t.Parallel()
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/crumbIssuer/api/json":
			http.SetCookie(w, &http.Cookie{
				Name: "JSESSIONID", Value: "session", Path: "/",
				Secure: true, HttpOnly: true,
			})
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

	client, err := New(Options{BaseURL: server.URL, HTTPClient: server.Client()})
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

func TestNoProxyUsesDirectTransport(t *testing.T) {
	c, err := New(Options{BaseURL: "http://10.20.30.40:8080", NoProxy: true})
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := c.http.Transport.(*http.Transport)
	if !ok || transport.Proxy != nil {
		t.Fatal("NoProxy must install a transport with proxy resolution disabled")
	}
}

func TestInspectConnectionRouteNoProxyIsOfflineAndRedacted(t *testing.T) {
	result, err := InspectConnectionRoute("http://10.20.30.40:8080/jenkins/", true)
	if err != nil {
		t.Fatal(err)
	}
	if result.Mode != "direct" || !result.PrivateIP || result.Proxy != "" || result.Warning != "" {
		t.Fatalf("unexpected route inspection: %+v", result)
	}
	if _, err := InspectConnectionRoute("http://jenkins.example.test/?token=secret", true); err == nil {
		t.Fatal("route inspection accepted a URL query")
	}
}

func TestInspectConnectionRouteWarnsAndRedactsProxyCredentials(t *testing.T) {
	result, err := inspectConnectionRoute("http://10.20.30.40:8080/jenkins/", false, func(*http.Request) (*url.URL, error) {
		return url.Parse("http://proxy-user:proxy-secret@proxy.example.test:3128")
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Mode != "proxy" || result.Proxy != "http://proxy.example.test:3128" || result.Warning == "" {
		t.Fatalf("unexpected proxy route: %+v", result)
	}
}
