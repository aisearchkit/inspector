package httpclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequesterCentralizesAuthPathAndBoundedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "operator" || pass != "secret" {
			t.Errorf("basic auth missing or incorrect")
		}
		if r.URL.Path != "/prefix/_cluster/health" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"status":"green"}`))
	}))
	defer server.Close()
	requester, err := NewRequester(server.URL+"/prefix", server.Client(), Auth{Type: "basic", Username: "operator", Password: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	response, err := requester.Do(context.Background(), http.MethodGet, "/_cluster/health", nil, 128)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(string(response.Body), "green") {
		t.Fatalf("unexpected response: %+v", response)
	}
}

func TestRequesterRejectsUnsafePathsAndOversizedResponses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("123456")) }))
	defer server.Close()
	requester, err := NewRequester(server.URL, server.Client(), Auth{})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"https://elsewhere.invalid/", "//elsewhere.invalid/", "relative"} {
		if _, err := requester.Do(context.Background(), http.MethodGet, path, nil, 10); err == nil {
			t.Errorf("unsafe path %q accepted", path)
		}
	}
	if _, err := requester.Do(context.Background(), http.MethodGet, "/", nil, 5); err == nil || !strings.Contains(err.Error(), "exceeded") {
		t.Fatalf("expected response limit error, got %v", err)
	}
}

func TestRequesterReturnsHTTPErrorStatusForAdapterNormalization(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "forbidden", http.StatusForbidden) }))
	defer server.Close()
	requester, err := NewRequester(server.URL, server.Client(), Auth{})
	if err != nil {
		t.Fatal(err)
	}
	response, err := requester.Do(context.Background(), http.MethodGet, "/", nil, 128)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusForbidden || !strings.Contains(string(response.Body), "forbidden") {
		t.Fatalf("unexpected response: %+v", response)
	}
}
