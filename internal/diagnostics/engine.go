// Package diagnostics correlates independent cluster observations into actionable findings.
package diagnostics

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

type Snapshot struct {
	ClusterID          int64
	CapturedAt         time.Time
	Overview           ClusterMetrics
	OverviewObservedAt time.Time
	Indices            []IndexMetrics
	IndicesObservedAt  time.Time
	Explorer           ExplorerMetrics
	ExplorerObservedAt time.Time
	InspectionHistory  []domain.Inspection
	CollectionIssues   []domain.DiagnosticCollectionIssue
	Collection         []CollectionState
	Performance        []PerformanceMetrics
}

// These input models are deliberately independent of the Elasticsearch transport DTOs.
// Adapters map their collected telemetry into this stable rule-engine contract.
type ClusterMetrics struct {
	Status             string
	UnassignedShards   int
	HeapPercent        float64
	ThreadPoolQueue    int64
	ThreadPoolActive   int64
	ThreadPoolRejected int64
}
type IndexMetrics struct {
	Name, Status                         string
	Primaries, Replicas                  int
	Docs, DeletedDocs, PrimaryStoreBytes int64
}
type NodeMetrics struct {
	Name                                                  string
	HeapPercent                                           float64
	ThreadPoolQueue, ThreadPoolActive, ThreadPoolRejected int64
}
type ShardMetrics struct {
	Index, Shard, State, Primary, Node, UnassignedReason string
	AllocationExplain                                    map[string]any
}
type ExplorerMetrics struct {
	Nodes  []NodeMetrics
	Shards []ShardMetrics
}

type Rule interface {
	Evaluate(Snapshot) []domain.DiagnosticFinding
}

// ConfigurableRule opts a rule into the shared configuration pipeline. The
// engine knows only this contract; threshold semantics remain with the rule.
type ConfigurableRule interface {
	Rule
	ConfigCode() string
	WithConfig(domain.DiagnosticRuleSetting) (Rule, error)
}

type Engine struct {
	rules  []Rule
	config domain.DiagnosticRuleConfig
}

func New(rules ...Rule) *Engine { return &Engine{rules: append([]Rule(nil), rules...)} }
func (e *Engine) WithConfig(config domain.DiagnosticRuleConfig) *Engine {
	clone := &Engine{rules: append([]Rule(nil), e.rules...), config: cloneRuleConfig(config)}
	return clone
}

func cloneRuleConfig(config domain.DiagnosticRuleConfig) domain.DiagnosticRuleConfig {
	clone := domain.DiagnosticRuleConfig{ClusterID: config.ClusterID, UpdatedAt: config.UpdatedAt, Rules: make(map[string]domain.DiagnosticRuleSetting, len(config.Rules))}
	for code, setting := range config.Rules {
		thresholds := make(map[string]float64, len(setting.Thresholds))
		for key, value := range setting.Thresholds {
			thresholds[key] = value
		}
		setting.Thresholds = thresholds
		clone.Rules[code] = setting
	}
	return clone
}

func Default() *Engine {
	return New(
		ClusterHealthRule{}, UnassignedShardRule{}, JVMPressureRule{Warning: 80, Critical: 90},
		ThreadPoolRejectionRule{}, NodeShardSkewRule{MinimumShards: 20, SkewRatio: 0.5},
		IndexReplicaRule{}, InspectionHistoryRule{}, DeletedDocumentsRule{Minimum: 100000, Ratio: 0.2},
		ShardSizeRule{WarningBytes: 50 << 30, SmallBytes: 1 << 30},
	)
}

func (e *Engine) Evaluate(s Snapshot) domain.DiagnosticReport {
	if s.CapturedAt.IsZero() {
		s.CapturedAt = time.Now().UTC()
	}
	findings := make([]domain.DiagnosticFinding, 0)
	for _, rule := range e.rules {
		configured := rule
		if configurable, ok := rule.(ConfigurableRule); ok {
			if setting, exists := e.config.Rules[configurable.ConfigCode()]; exists {
				if setting.Enabled {
					var err error
					configured, err = configurable.WithConfig(setting)
					if err != nil {
						// Invalid settings are rejected at the application boundary. Keep
						// evaluation safe if a caller constructs an Engine directly.
						continue
					}
				}
			}
		}
		items := configured.Evaluate(s)
		for _, item := range items {
			if setting, ok := e.config.Rules[item.Code]; ok && !setting.Enabled {
				continue
			}
			findings = append(findings, item)
		}
	}
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Severity != findings[j].Severity {
			return severityRank(findings[i].Severity) < severityRank(findings[j].Severity)
		}
		if findings[i].Category != findings[j].Category {
			return findings[i].Category < findings[j].Category
		}
		return findings[i].Code < findings[j].Code
	})
	report := domain.DiagnosticReport{ClusterID: s.ClusterID, GeneratedAt: time.Now().UTC(), Findings: findings, CollectionIssues: append([]domain.DiagnosticCollectionIssue(nil), s.CollectionIssues...), EvidenceGraph: BuildEvidenceGraph(s, DefaultCorrelationOptions())}
	LinkFindingsToEvidence(&report)
	AnalyzeRootCauses(&report)
	for _, f := range findings {
		switch f.Severity {
		case domain.DiagnosticCritical:
			report.Summary.Critical++
		case domain.DiagnosticWarning:
			report.Summary.Warning++
		case domain.DiagnosticInfo:
			report.Summary.Info++
		}
	}
	return report
}

func severityRank(s domain.DiagnosticSeverity) int {
	switch s {
	case domain.DiagnosticCritical:
		return 0
	case domain.DiagnosticWarning:
		return 1
	default:
		return 2
	}
}

func finding(code, category string, severity domain.DiagnosticSeverity, title, summary, cause, recommendation, confidence string, evidence ...domain.DiagnosticEvidence) domain.DiagnosticFinding {
	id := code
	for _, item := range evidence {
		for _, key := range []string{"index", "node"} {
			if value, ok := item.Values[key].(string); ok && value != "" {
				id += ":" + value
				break
			}
		}
		if id != code {
			break
		}
	}
	params := map[string]any{}
	for _, item := range evidence {
		for key, value := range item.Values {
			if _, exists := params[key]; !exists {
				params[key] = value
			}
		}
		if value, ok := item.Values["unassigned_shards"]; ok {
			params["count"] = value
		}
		if value, ok := item.Values["unassigned_primaries"]; ok {
			params["primaries"] = value
		}
		if value, ok := item.Values["unassigned_replicas"]; ok {
			params["replicas"] = value
		}
		if value, ok := item.Values["max_heap_percent"]; ok {
			params["heap_percent"] = value
		}
		if value, ok := item.Values["max_node"]; ok {
			params["node"] = value
		}
		if value, ok := item.Values["deleted_docs"]; ok {
			params["deleted_docs"] = value
		}
		if value, ok := item.Values["ratio"].(float64); ok {
			params["ratio_percent"] = math.Round(value*1000) / 10
		}

	}
	params = declaredMessageParams(code, params)
	return domain.DiagnosticFinding{ID: id, Code: code, MessageCode: code, MessageParams: params, Category: category, Severity: severity, Title: title, Summary: summary, RootCause: cause, Recommendation: recommendation, Confidence: confidence, Evidence: evidence}
}

func evidence(source string, observedAt time.Time, values map[string]any) domain.DiagnosticEvidence {
	return domain.DiagnosticEvidence{Source: source, ObservedAt: observedAt, Values: values}
}

func observedAt(value, fallback time.Time) time.Time {
	if !value.IsZero() {
		return value
	}
	return fallback
}

type ClusterHealthRule struct{}

func (ClusterHealthRule) Evaluate(s Snapshot) []domain.DiagnosticFinding {
	status := strings.ToLower(s.Overview.Status)
	var severity domain.DiagnosticSeverity
	switch status {
	case "red":
		severity = domain.DiagnosticCritical
	case "yellow":
		severity = domain.DiagnosticWarning
	default:
		return nil
	}
	return []domain.DiagnosticFinding{finding("CLUSTER_HEALTH_"+strings.ToUpper(status), "availability", severity, "Cluster health is "+status,
		"The cluster health API reports "+status+" status.", "One or more primary or replica shards are not allocated.",
		"Inspect unassigned shard decisions and allocation constraints; restore primary availability before tuning replicas.", "high",
		evidence("_cluster/health", observedAt(s.OverviewObservedAt, s.CapturedAt), map[string]any{"status": status, "unassigned_shards": s.Overview.UnassignedShards}))}
}

type UnassignedShardRule struct{}

func (UnassignedShardRule) Evaluate(s Snapshot) []domain.DiagnosticFinding {
	if s.Overview.UnassignedShards <= 0 {
		return nil
	}
	primaries, replicas := 0, 0
	reasons, deciders := map[string]int{}, map[string]int{}
	explainEvidence := make([]domain.DiagnosticEvidence, 0)
	for _, shard := range s.Explorer.Shards {
		if !strings.EqualFold(shard.State, "UNASSIGNED") {
			continue
		}
		if strings.EqualFold(shard.Primary, "p") {
			primaries++
		} else {
			replicas++
		}
		if shard.UnassignedReason != "" {
			reasons[shard.UnassignedReason]++
		}
		if shard.AllocationExplain == nil {
			continue
		}
		if nodes, ok := shard.AllocationExplain["node_allocation_decisions"].([]any); ok {
			for _, item := range nodes {
				node, ok := item.(map[string]any)
				if !ok {
					continue
				}
				decisions, ok := node["deciders"].([]any)
				if !ok {
					continue
				}
				for _, item := range decisions {
					d, ok := item.(map[string]any)
					if !ok {
						continue
					}
					name, _ := d["decider"].(string)
					decision, _ := d["decision"].(string)
					if name != "" && decision == "NO" {
						deciders[name]++
					}
				}
			}
		}
		explainEvidence = append(explainEvidence, evidence("_cluster/allocation/explain", s.ExplorerObservedAt, shard.AllocationExplain))
	}
	severity := domain.DiagnosticWarning
	if primaries > 0 || strings.EqualFold(s.Overview.Status, "red") {
		severity = domain.DiagnosticCritical
	}
	cause := "Allocation may be blocked by node loss, disk watermarks, allocation filters, awareness constraints or insufficient capacity."
	recommendation := "Review the allocation explain evidence for representative shards, then address the blocking decider rather than changing allocation settings blindly."
	if len(deciders) > 0 {
		cause = fmt.Sprintf("Allocation Explain identified blocking decisions: %v.", deciders)
		recommendation = "Resolve the blocking allocation decider(s) shown in the evidence. Re-run Diagnostics to verify that the shard becomes assignable."
	} else {
		for _, shard := range s.Explorer.Shards {
			if shard.AllocationExplain != nil && strings.EqualFold(shard.State, "UNASSIGNED") && strings.EqualFold(fmt.Sprint(shard.AllocationExplain["can_allocate"]), "no") {
				cause = "Allocation Explain confirms that the shard cannot currently be allocated, but no node-level blocking decider was returned. Review unassigned_info and the full node decisions in the evidence."
				break
			}
		}
	}
	evidenceItems := []domain.DiagnosticEvidence{
		evidence("_cluster/health", observedAt(s.OverviewObservedAt, s.CapturedAt), map[string]any{"unassigned_shards": s.Overview.UnassignedShards}),
		evidence("_cat/shards", observedAt(s.ExplorerObservedAt, s.CapturedAt), map[string]any{"unassigned_primaries": primaries, "unassigned_replicas": replicas, "reasons": reasons, "blocking_deciders": deciders}),
	}
	evidenceItems = append(evidenceItems, explainEvidence...)
	return []domain.DiagnosticFinding{finding("SHARDS_UNASSIGNED", "availability", severity, "Unassigned shards detected", fmt.Sprintf("%d shards are unassigned (%d primary, %d replica) based on the available shard listing.", s.Overview.UnassignedShards, primaries, replicas), cause, recommendation, "high", evidenceItems...)}
}

type JVMPressureRule struct{ Warning, Critical float64 }

func (JVMPressureRule) ConfigCode() string { return "JVM_HEAP_PRESSURE" }
func (r JVMPressureRule) WithConfig(setting domain.DiagnosticRuleSetting) (Rule, error) {
	if value, ok := setting.Thresholds["warning_percent"]; ok {
		r.Warning = value
	}
	if value, ok := setting.Thresholds["critical_percent"]; ok {
		r.Critical = value
	}
	return r, nil
}

func (r JVMPressureRule) Evaluate(s Snapshot) []domain.DiagnosticFinding {
	if r.Warning <= 0 {
		r.Warning = 80
	}
	if r.Critical <= r.Warning {
		r.Critical = 90
	}
	maxHeap, node := 0.0, ""
	for _, n := range s.Explorer.Nodes {
		if n.HeapPercent > maxHeap {
			maxHeap, node = n.HeapPercent, n.Name
		}
	}
	if maxHeap == 0 {
		maxHeap = s.Overview.HeapPercent
	}
	if maxHeap < r.Warning {
		return nil
	}
	severity := domain.DiagnosticWarning
	if maxHeap >= r.Critical {
		severity = domain.DiagnosticCritical
	}
	return []domain.DiagnosticFinding{finding("JVM_HEAP_PRESSURE", "jvm", severity, "JVM heap pressure is high",
		fmt.Sprintf("Highest observed node heap usage is %.1f%% (node %s).", maxHeap, node),
		"Sustained heap pressure can increase GC pauses and reduce request throughput; a cluster average can hide a single overloaded node.",
		"Compare per-node old-generation and GC trends, hot threads, shard placement, fielddata and large aggregations before changing heap size.", "high",
		evidence("_nodes/stats/jvm", observedAt(s.ExplorerObservedAt, s.CapturedAt), map[string]any{"node": node, "max_heap_percent": maxHeap}),
		evidence("_cluster/stats", observedAt(s.OverviewObservedAt, s.CapturedAt), map[string]any{"average_heap_percent": s.Overview.HeapPercent}))}
}

type ThreadPoolRejectionRule struct{}

func (ThreadPoolRejectionRule) Evaluate(s Snapshot) []domain.DiagnosticFinding {
	if s.Overview.ThreadPoolRejected <= 0 {
		return nil
	}
	nodes := make([]map[string]any, 0, len(s.Explorer.Nodes))
	for _, n := range s.Explorer.Nodes {
		if n.ThreadPoolRejected > 0 || n.ThreadPoolQueue > 0 {
			nodes = append(nodes, map[string]any{"node": n.Name, "queue": n.ThreadPoolQueue, "active": n.ThreadPoolActive, "rejected_total": n.ThreadPoolRejected})
		}
	}
	return []domain.DiagnosticFinding{finding("THREAD_POOL_REJECTIONS", "performance", domain.DiagnosticWarning, "Thread-pool rejections have occurred",
		fmt.Sprintf("The collected node statistics contain %d cumulative thread-pool rejections.", s.Overview.ThreadPoolRejected),
		"A thread pool has rejected work after reaching its capacity; this counter is cumulative and does not by itself prove current saturation.",
		"Compare this counter with a later sample to establish the rejection rate, then inspect per-node pool queue, active workers, CPU and request workload.", "medium",
		evidence("_nodes/stats/thread_pool", observedAt(s.ExplorerObservedAt, s.CapturedAt), map[string]any{"queue": s.Overview.ThreadPoolQueue, "active": s.Overview.ThreadPoolActive, "rejected_total": s.Overview.ThreadPoolRejected, "nodes": nodes}))}
}

type NodeShardSkewRule struct {
	MinimumShards int
	SkewRatio     float64
}

func (r NodeShardSkewRule) Evaluate(s Snapshot) []domain.DiagnosticFinding {
	if r.MinimumShards <= 0 {
		r.MinimumShards = 20
	}
	if r.SkewRatio <= 0 {
		r.SkewRatio = 0.5
	}
	counts := map[string]int{}
	for _, sh := range s.Explorer.Shards {
		if sh.Node != "" && !strings.EqualFold(sh.State, "UNASSIGNED") {
			counts[sh.Node]++
		}
	}
	if len(counts) < 2 {
		return nil
	}
	min, max, minNode, maxNode, total := int(^uint(0)>>1), 0, "", "", 0
	for node, count := range counts {
		total += count
		if count < min {
			min, minNode = count, node
		}
		if count > max {
			max, maxNode = count, node
		}
	}
	average := float64(total) / float64(len(counts))
	if max < r.MinimumShards || float64(max)-average < average*r.SkewRatio {
		return nil
	}
	return []domain.DiagnosticFinding{finding("SHARD_PLACEMENT_SKEW", "shards", domain.DiagnosticWarning, "Shard placement is uneven across nodes",
		fmt.Sprintf("Node %s has %d assigned shards versus %d on node %s (average %.1f).", maxNode, max, min, minNode, average),
		"Uneven shard placement can concentrate query, indexing, heap and disk pressure on a subset of data nodes.",
		"Check node roles, allocation awareness, disk capacity and shard sizes. Prefer a planned rebalancing approach over forced relocation during peak traffic.", "medium",
		evidence("_cat/shards", observedAt(s.ExplorerObservedAt, s.CapturedAt), map[string]any{"shards_by_node": counts, "max_node": maxNode, "max_shards": max, "min_node": minNode, "min_shards": min, "average": average}))}
}

type InspectionHistoryRule struct{}

func (InspectionHistoryRule) Evaluate(s Snapshot) []domain.DiagnosticFinding {
	if len(s.InspectionHistory) == 0 {
		return nil
	}
	latest := s.InspectionHistory[0]
	codes := make([]string, 0)
	var previous []struct {
		Code     string `json:"code"`
		Severity string `json:"severity"`
	}
	if err := json.Unmarshal(latest.Findings, &previous); err == nil {
		for _, item := range previous {
			if item.Code != "" {
				codes = append(codes, item.Code)
			}
		}
	}
	return []domain.DiagnosticFinding{finding("INSPECTION_HISTORY_CONTEXT", "history", domain.DiagnosticInfo, "Previous inspection evidence is available",
		fmt.Sprintf("The latest saved inspection (#%d) contains %d findings; this historical context is attached to the current diagnostic report.", latest.ID, latest.FindingCount),
		"Saved inspection results provide a prior observation, not proof that the same condition is still present.",
		"Compare the historical finding codes with current live evidence and prioritize issues that remain reproducible.", "medium",
		evidence("inspection_history", latest.CreatedAt, map[string]any{"inspection_id": latest.ID, "status": latest.Status, "finding_count": latest.FindingCount, "finding_codes": codes}))}
}

type IndexReplicaRule struct{}

func (IndexReplicaRule) Evaluate(s Snapshot) []domain.DiagnosticFinding {
	out := []domain.DiagnosticFinding{}
	for _, idx := range s.Indices {
		if idx.Status == "open" && idx.Primaries > 0 && idx.Replicas == 0 {
			out = append(out, finding("INDEX_WITHOUT_REPLICAS", "index", domain.DiagnosticWarning, "Open index has no replica copies", fmt.Sprintf("Index %s has %d primary shards and zero replicas.", idx.Name, idx.Primaries), "A node failure can make primary data unavailable until recovery from another source.", "Confirm single-node or rebuildable-index intent; otherwise configure replicas consistent with eligible data-node capacity.", "high", evidence("_cat/indices", observedAt(s.IndicesObservedAt, s.CapturedAt), map[string]any{"index": idx.Name, "primaries": idx.Primaries, "replicas": idx.Replicas})))
		}
	}
	return out
}

type DeletedDocumentsRule struct {
	Minimum int64
	Ratio   float64
}

func (DeletedDocumentsRule) ConfigCode() string { return "INDEX_DELETED_DOCS_HIGH" }
func (r DeletedDocumentsRule) WithConfig(setting domain.DiagnosticRuleSetting) (Rule, error) {
	if value, ok := setting.Thresholds["minimum_deleted_docs"]; ok {
		r.Minimum = int64(value)
	}
	if value, ok := setting.Thresholds["ratio"]; ok {
		r.Ratio = value
	}
	return r, nil
}

func (r DeletedDocumentsRule) Evaluate(s Snapshot) []domain.DiagnosticFinding {
	if r.Minimum <= 0 {
		r.Minimum = 100000
	}
	if r.Ratio <= 0 {
		r.Ratio = 0.2
	}
	out := []domain.DiagnosticFinding{}
	for _, idx := range s.Indices {
		total := idx.Docs + idx.DeletedDocs
		if idx.DeletedDocs < r.Minimum || total <= 0 {
			continue
		}
		ratio := float64(idx.DeletedDocs) / float64(total)
		if ratio < r.Ratio {
			continue
		}
		out = append(out, finding("INDEX_DELETED_DOCS_HIGH", "index", domain.DiagnosticInfo, "Index has a high deleted-document ratio", fmt.Sprintf("Index %s has %d deleted documents (%.1f%% of live and deleted documents).", idx.Name, idx.DeletedDocs, ratio*100), "Deleted documents remain in segments until merges reclaim their space.", "Review segment and merge activity; only consider force-merge for read-only indices after validating disk headroom and I/O impact.", "high", evidence("_cat/indices", observedAt(s.IndicesObservedAt, s.CapturedAt), map[string]any{"index": idx.Name, "docs": idx.Docs, "deleted_docs": idx.DeletedDocs, "ratio": ratio})))
	}
	return out
}

type ShardSizeRule struct{ WarningBytes, SmallBytes int64 }

func (ShardSizeRule) ConfigCode() string { return "INDEX_PRIMARY_SHARD_LARGE" }
func (r ShardSizeRule) WithConfig(setting domain.DiagnosticRuleSetting) (Rule, error) {
	if value, ok := setting.Thresholds["warning_bytes"]; ok {
		r.WarningBytes = int64(value)
	}
	return r, nil
}

func (r ShardSizeRule) Evaluate(s Snapshot) []domain.DiagnosticFinding {
	out := []domain.DiagnosticFinding{}
	for _, idx := range s.Indices {
		if idx.Primaries <= 0 || idx.PrimaryStoreBytes <= 0 {
			continue
		}
		avg := idx.PrimaryStoreBytes / int64(idx.Primaries)
		code, severity, title := "", domain.DiagnosticInfo, ""
		if r.WarningBytes > 0 && avg >= r.WarningBytes {
			code, severity, title = "INDEX_PRIMARY_SHARD_LARGE", domain.DiagnosticWarning, "Primary shard size is large"
		} else if r.SmallBytes > 0 && avg < r.SmallBytes && idx.Docs >= 1000000 {
			code, title = "INDEX_PRIMARY_SHARD_SMALL", "Many documents are spread across small primary shards"
		} else {
			continue
		}
		out = append(out, finding(code, "index", severity, title, fmt.Sprintf("Index %s averages %.1f GiB per primary shard.", idx.Name, float64(avg)/(1<<30)), "Shard size affects recovery cost, segment overhead and query fan-out.", "Review rollover and target shard sizing for future indices; changing primary shard count requires a planned reindex or rollover strategy.", "medium", evidence("_cat/indices", observedAt(s.IndicesObservedAt, s.CapturedAt), map[string]any{"index": idx.Name, "average_primary_shard_bytes": avg, "primary_shards": idx.Primaries})))
	}
	return out
}
