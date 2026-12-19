package engine

import "testing"

func TestIdentifyDistributions(t *testing.T) {
	tests := []struct {
		name string
		info map[string]any
		want Distribution
	}{
		{"elasticsearch explicit", map[string]any{"version": map[string]any{"number": "8.15.0", "distribution": "elasticsearch"}}, Elasticsearch},
		{"elasticsearch legacy", map[string]any{"version": map[string]any{"number": "7.17.0"}}, Elasticsearch},
		{"elasticsearch oss", map[string]any{"version": map[string]any{"number": "7.10.2", "build_flavor": "oss"}}, Elasticsearch},
		{"opensearch tagline", map[string]any{"version": map[string]any{"number": "2.17.0"}, "tagline": "The OpenSearch Project"}, OpenSearch},
		{"opensearch distribution", map[string]any{"version": map[string]any{"number": "3.0.0", "distribution": "opensearch"}}, OpenSearch},
		{"easysearch distribution", map[string]any{"version": map[string]any{"number": "1.0.0", "distribution": "easysearch"}}, Easysearch},
		{"easysearch build flavor", map[string]any{"version": map[string]any{"number": "1.0.0", "build_flavor": "Easysearch"}}, Easysearch},
		{"unknown", map[string]any{}, Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Identify(tt.info); got.Distribution != tt.want {
				t.Fatalf("Identify() distribution = %q, want %q", got.Distribution, tt.want)
			}
		})
	}
}

func TestResolveAllowsExplicitOverrideForCompatibilityMode(t *testing.T) {
	// Easysearch can answer with Elasticsearch-compatible metadata when its
	// compatibility mode is enabled, so automatic detection is intentionally
	// insufficient in that case.
	info := map[string]any{"version": map[string]any{"number": "7.10.2", "build_flavor": "default"}, "tagline": "You Know, for Search"}
	got, err := Resolve(info, "easysearch")
	if err != nil {
		t.Fatal(err)
	}
	if got.Distribution != Easysearch || got.ProductName != "Easysearch" || got.Version != "7.10.2" {
		t.Fatalf("unexpected explicit override: %+v", got)
	}
	if _, err := Resolve(info, "unknown-product"); err == nil {
		t.Fatal("expected unsupported engine override to be rejected")
	}
}

func TestIdentifyPreservesElasticsearchOSSDisplayName(t *testing.T) {
	got := Identify(map[string]any{"version": map[string]any{"number": "7.10.2", "build_flavor": "oss"}})
	if got.ProductName != "Elasticsearch OSS" {
		t.Fatalf("OSS display name changed: %+v", got)
	}
}
