// Package inspection evaluates cluster snapshots using independently testable rules.
package inspection

import (
	"fmt"

	platformengine "github.com/aisearchkit/inspector/internal/platform/engine"
)

type Finding struct {
	MessageCode    string         `json:"message_code,omitempty"`
	MessageParams  map[string]any `json:"message_params,omitempty"`
	Severity       string         `json:"severity"`
	Code           string         `json:"code"`
	Title          string         `json:"title"`
	Detail         string         `json:"detail"`
	Recommendation string         `json:"recommendation"`
	Evidence       any            `json:"evidence,omitempty"`
}
type Snapshot struct {
	Overview platformengine.Overview
	Indices  []platformengine.Index
}
type Rule interface{ Evaluate(Snapshot) []Finding }
type Engine struct{ rules []Rule }

func New(rules ...Rule) *Engine { return &Engine{rules: append([]Rule(nil), rules...)} }
func Default() *Engine {
	return New(ClusterHealthRule{}, JVMHeapRule{Warning: 80, Critical: 90}, UnassignedShardsRule{}, ShardCountRule{Warning: 1000}, ZeroReplicaRule{}, ShardSizeRule{WarningBytes: 50 << 30, SmallBytes: 1 << 30}, DeletedDocumentsRule{Minimum: 100000, Ratio: 0.20})
}
func (e *Engine) Run(s Snapshot) []Finding {
	out := []Finding{}
	for _, r := range e.rules {
		out = append(out, r.Evaluate(s)...)
	}
	for i := range out {
		out[i].MessageCode = out[i].Code
		if out[i].MessageParams == nil {
			out[i].MessageParams = inspectionMessageParams(out[i].Evidence)
		}
	}
	for i := range out {
		out[i].MessageCode = out[i].Code
		if out[i].MessageParams == nil {
			out[i].MessageParams = map[string]any{}
		}
	}
	return out
}

func inspectionMessageParams(evidence any) map[string]any {
	params := map[string]any{}
	switch value := evidence.(type) {
	case map[string]any:
		for key, item := range value {
			params[key] = item
		}
	case string:
		params["status"] = value
	case int:
		params["value"] = value
	case int64:
		params["value"] = value
	case float64:
		params["value"] = value
	}
	return params
}

type ClusterHealthRule struct{}

func (ClusterHealthRule) Evaluate(s Snapshot) []Finding {
	status := s.Overview.Status
	switch status {
	case "red":
		return []Finding{{Severity: "critical", Code: "CLUSTER_RED", Title: "Cluster health is red", Detail: "At least one primary shard is unavailable or the cluster reports red health.", Recommendation: "Inspect unassigned primary shards with _cluster/allocation/explain. Restore data availability before attempting replica or allocation tuning.", Evidence: status}}
	case "yellow":
		return []Finding{{Severity: "warning", Code: "CLUSTER_YELLOW", Title: "Cluster health is yellow", Detail: "All primary shards may be available, but one or more replica shards are not allocated.", Recommendation: "Inspect unassigned replicas, node capacity, allocation filters and disk watermarks. Confirm redundancy is restored.", Evidence: status}}
	default:
		return nil
	}
}

type ZeroReplicaRule struct{}

func (ZeroReplicaRule) Evaluate(s Snapshot) []Finding {
	out := []Finding{}
	for _, index := range s.Indices {
		if index.Status != "open" || index.Primaries <= 0 || index.Replicas != 0 {
			continue
		}
		out = append(out, Finding{Severity: "warning", Code: "INDEX_NO_REPLICAS", Title: "Open index has no replica copies", Detail: fmt.Sprintf("Index %s has %d primary shards and zero replicas; a node failure can make its data unavailable.", index.Name, index.Primaries), Recommendation: "Confirm this is intentional (for example, a single-node development cluster). Otherwise configure replicas appropriate to the number of eligible data nodes and verify allocation.", Evidence: map[string]any{"index": index.Name, "primaries": index.Primaries}})
	}
	return out
}

type ShardSizeRule struct{ WarningBytes, SmallBytes int64 }

func (r ShardSizeRule) Evaluate(s Snapshot) []Finding {
	out := []Finding{}
	for _, index := range s.Indices {
		if index.Primaries <= 0 || index.PrimaryStoreBytes <= 0 {
			continue
		}
		average := index.PrimaryStoreBytes / int64(index.Primaries)
		if r.WarningBytes > 0 && average >= r.WarningBytes {
			out = append(out, Finding{Severity: "warning", Code: "SHARD_SIZE_LARGE", Title: "Primary shards are oversized", Detail: fmt.Sprintf("Index %s averages %.1f GiB per primary shard.", index.Name, float64(average)/(1<<30)), Recommendation: "Review rollover policy and target shard size for future indices. Avoid splitting active indices without a migration plan; account for merge, recovery and disk I/O costs.", Evidence: map[string]any{"index": index.Name, "average_primary_shard_bytes": average}})
		} else if r.SmallBytes > 0 && average < r.SmallBytes && index.Docs >= 1000000 {
			out = append(out, Finding{Severity: "info", Code: "SHARD_SIZE_SMALL", Title: "Many small primary shards", Detail: fmt.Sprintf("Index %s has %d documents but averages only %.1f MiB per primary shard.", index.Name, index.Docs, float64(average)/(1<<20)), Recommendation: "Review whether the index has more primary shards than its data volume requires. Consider fewer shards on the next rollover or a planned reindex; do not change shard count in place.", Evidence: map[string]any{"index": index.Name, "average_primary_shard_bytes": average}})
		}
	}
	return out
}

type JVMHeapRule struct{ Warning, Critical float64 }

func (r JVMHeapRule) Evaluate(s Snapshot) []Finding {
	v := s.Overview.HeapPercent
	if v < r.Warning {
		return nil
	}
	severity := "warning"
	if v >= r.Critical {
		severity = "critical"
	}
	return []Finding{{Severity: severity, Code: "JVM_HEAP_HIGH", Title: "JVM heap usage is high", Detail: fmt.Sprintf("Average JVM heap usage across nodes is %.1f%%.", v), Recommendation: "Identify nodes with sustained heap pressure, inspect GC and hot threads, then correlate with shard count, fielddata, request cache and large aggregations.", Evidence: v}}
}

type UnassignedShardsRule struct{}

func (UnassignedShardsRule) Evaluate(s Snapshot) []Finding {
	v := s.Overview.UnassignedShards
	if v <= 0 {
		return nil
	}
	return []Finding{{Severity: "critical", Code: "SHARDS_UNASSIGNED", Title: "Unassigned shards detected", Detail: fmt.Sprintf("The cluster has %d unassigned shards.", v), Recommendation: "Inspect _cluster/allocation/explain and resolve disk watermarks, allocation filters, or node capacity before changing allocation settings.", Evidence: v}}
}

type ShardCountRule struct{ Warning int }

func (r ShardCountRule) Evaluate(s Snapshot) []Finding {
	v := s.Overview.Shards
	if v <= r.Warning {
		return nil
	}
	return []Finding{{Severity: "warning", Code: "SHARD_COUNT_HIGH", Title: "High cluster shard count", Detail: fmt.Sprintf("The cluster reports %d shards.", v), Recommendation: "Review shard sizing and per-node shard density. Consolidate small indices where appropriate; do not force-merge active write indices.", Evidence: v}}
}

type DeletedDocumentsRule struct {
	Minimum int64
	Ratio   float64
}

func (r DeletedDocumentsRule) Evaluate(s Snapshot) []Finding {
	out := []Finding{}
	for _, i := range s.Indices {
		total := i.Docs + i.DeletedDocs
		if i.DeletedDocs < r.Minimum || total <= 0 {
			continue
		}
		ratio := float64(i.DeletedDocs) / float64(total)
		if ratio < r.Ratio {
			continue
		}
		out = append(out, Finding{Severity: "warning", Code: "INDEX_DELETED_DOCS", Title: "High deleted-document ratio", Detail: fmt.Sprintf("Index %s has %d deleted documents (%.1f%% of live + deleted docs).", i.Name, i.DeletedDocs, 100*ratio), Recommendation: "Check segment and merge statistics. For read-only indices, evaluate a controlled force-merge after checking disk headroom and I/O impact.", Evidence: map[string]any{"index": i.Name, "deleted_docs": i.DeletedDocs, "ratio": ratio}})
	}
	return out
}
