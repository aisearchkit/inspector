package httpclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestSharedProxyRoutesOutboundRequests(t *testing.T) {
	var requests atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Scheme != "http" || r.URL.Host != "cluster.invalid" {
			t.Errorf("proxy received unexpected target %s", r.URL)
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer proxy.Close()
	defer SetGlobalProxy("")
	if err := SetGlobalProxy(proxy.URL); err != nil {
		t.Fatal(err)
	}
	client := New(false, time.Second)
	defer client.CloseIdleConnections()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://cluster.invalid/", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if requests.Load() != 1 {
		t.Fatalf("proxy requests = %d, want 1", requests.Load())
	}
}

func TestSetGlobalProxyRejectsUnsupportedSchemes(t *testing.T) {
	for _, value := range []string{"ftp://proxy.example:21", "not a URL"} {
		if err := SetGlobalProxy(value); err == nil {
			t.Errorf("expected invalid proxy error for %q", value)
		}
	}
	if err := SetGlobalProxy(""); err != nil {
		t.Fatal(err)
	}
}
