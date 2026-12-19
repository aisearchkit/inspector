package engine

import (
	"errors"
	"testing"

	"github.com/aisearchkit/inspector/internal/domain"
)

func TestRegistryRejectsDuplicateAndUnknownEngineAdapters(t *testing.T) {
	registry := NewRegistry()
	factory := func(domain.Cluster) (EngineAdapter, error) { return nil, nil }
	if err := registry.Register(OpenSearch, factory); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(OpenSearch, factory); err == nil {
		t.Fatal("duplicate registration should fail")
	}
	if _, err := registry.New(domain.Cluster{Engine: "opensearch"}); err == nil {
		t.Fatal("nil adapter result should not be accepted")
	}
	if _, err := registry.New(domain.Cluster{Engine: "unsupported"}); err == nil {
		t.Fatal("unsupported engine should fail")
	}
}

func TestRequireCapabilityReturnsTypedUnsupportedError(t *testing.T) {
	if err := RequireCapability(Capabilities{}, "allocation_explain"); err == nil {
		t.Fatal("expected unsupported capability error")
	} else if err != nil && !errors.Is(err, ErrUnsupportedCapability) {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := RequireCapability(Capabilities{DevTools: true}, "devtools"); err != nil {
		t.Fatalf("supported capability rejected: %v", err)
	}
}
