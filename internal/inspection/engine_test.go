package inspection

import (
	platformengine "github.com/aisearchkit/inspector/internal/platform/engine"
	"testing"
)

func TestDefaultEngineFindsIndependentIssues(t *testing.T) {
	got := Default().Run(Snapshot{Overview: platformengine.Overview{Status: "yellow", HeapPercent: 85, UnassignedShards: 2, Shards: 1200}, Indices: []platformengine.Index{{Name: "logs", Status: "open", Primaries: 3, Replicas: 0, Docs: 800000, DeletedDocs: 300000}}})
	if len(got) != 6 {
		t.Fatalf("want 6 findings, got %d: %+v", len(got), got)
	}
	codes := map[string]bool{}
	for _, f := range got {
		codes[f.Code] = true
		if f.MessageCode != f.Code {
			t.Errorf("finding %s has unstable message code %q", f.Code, f.MessageCode)
		}
		if f.MessageParams == nil {
			t.Errorf("finding %s has no message params", f.Code)
		}
	}
	for _, code := range []string{"JVM_HEAP_HIGH", "SHARDS_UNASSIGNED", "SHARD_COUNT_HIGH", "INDEX_DELETED_DOCS", "CLUSTER_YELLOW", "INDEX_NO_REPLICAS"} {
		if !codes[code] {
			t.Errorf("missing finding %s", code)
		}
	}
}
func TestDefaultEngineReportsHealthyBaseline(t *testing.T) {
	got := Default().Run(Snapshot{})
	if len(got) != 0 {
		t.Fatalf("healthy baseline must not create a synthetic finding: %+v", got)
	}
}

func TestShardSizeRuleUsesPrimaryStoreBytesPerPrimary(t *testing.T) {
	got := (ShardSizeRule{WarningBytes: 50 << 30, SmallBytes: 1 << 30}).Evaluate(Snapshot{Indices: []platformengine.Index{
		{Name: "large", Primaries: 2, PrimaryStoreBytes: 120 << 30},
		{Name: "small-many-docs", Primaries: 4, PrimaryStoreBytes: 2 << 20, Docs: 2000000},
		{Name: "small-few-docs", Primaries: 4, PrimaryStoreBytes: 2 << 20, Docs: 100},
	}})
	if len(got) != 2 {
		t.Fatalf("want large and small shard findings, got %+v", got)
	}
	if got[0].Code != "SHARD_SIZE_LARGE" || got[1].Code != "SHARD_SIZE_SMALL" {
		t.Fatalf("unexpected findings: %+v", got)
	}
}

func TestClusterHealthRuleIgnoresGreenAndUnknown(t *testing.T) {
	for _, status := range []string{"green", "", "unknown"} {
		if got := (ClusterHealthRule{}).Evaluate(Snapshot{Overview: platformengine.Overview{Status: status}}); len(got) != 0 {
			t.Errorf("status %q: unexpected findings %+v", status, got)
		}
	}
}
