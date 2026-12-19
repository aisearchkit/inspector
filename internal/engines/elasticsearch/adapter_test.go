package elasticsearch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/aisearchkit/inspector/internal/domain"
	"github.com/aisearchkit/inspector/internal/platform/engine"
)

func TestRootIdentityFixture(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("testdata", "root.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal(fixture, &want); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/meta" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()
	adapter, err := New(domain.Cluster{Endpoint: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	adapter.Endpoints.Root = "/meta" // prove the product-owned route profile controls endpoint selection
	got, err := adapter.Test(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got["engine"] != "elasticsearch" || got["version"] != want["version"].(map[string]any)["number"] {
		t.Fatalf("unexpected identity: %#v", got)
	}
}

func TestRegistrySelectsProductAdapter(t *testing.T) {
	adapter, err := engine.NewEngineAdapter(domain.Cluster{Endpoint: "http://127.0.0.1:9200", Engine: "elasticsearch"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := adapter.(*Adapter); !ok {
		t.Fatalf("registry returned %T, want *Adapter", adapter)
	}
}

func TestCapabilitiesAreExplicit(t *testing.T) {
	adapter, err := New(domain.Cluster{Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	if adapter.Endpoints != endpointProfile() {
		t.Fatalf("adapter endpoint profile does not match product profile")
	}
	caps := adapter.Capabilities()
	if !caps.ClusterHealth || !caps.IndexInventory || !caps.ShardInventory {
		t.Fatalf("missing baseline capability: %+v", caps)
	}
}
