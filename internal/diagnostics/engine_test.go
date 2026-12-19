package diagnostics

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

func TestEngineCorrelatesSignalsAndBuildsSummary(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	s := Snapshot{
		ClusterID: 7, CapturedAt: now, OverviewObservedAt: now.Add(-time.Second), IndicesObservedAt: now.Add(-2 * time.Second), ExplorerObservedAt: now.Add(-3 * time.Second),
		Overview: ClusterMetrics{Status: "red", UnassignedShards: 2, HeapPercent: 85, ThreadPoolRejected: 9, ThreadPoolQueue: 4},
		Indices:  []IndexMetrics{{Name: "events", Status: "open", Primaries: 2, Replicas: 0, Docs: 800000, DeletedDocs: 300000, PrimaryStoreBytes: 120 << 30}},
		Explorer: ExplorerMetrics{Nodes: []NodeMetrics{{Name: "data-a", HeapPercent: 94}}, Shards: []ShardMetrics{{State: "UNASSIGNED", Primary: "p", UnassignedReason: "NODE_LEFT"}}},
	}
	report := Default().Evaluate(s)
	if report.ClusterID != 7 || report.GeneratedAt.IsZero() || report.GeneratedAt.Before(now) {
		t.Fatalf("unexpected report metadata: %+v", report)
	}
	if report.Summary.Critical != 3 || report.Summary.Warning < 1 || report.Summary.Info < 1 {
		t.Fatalf("unexpected severity summary: %+v", report.Summary)
	}
	codes := map[string]domain.DiagnosticFinding{}
	for _, f := range report.Findings {
		codes[f.Code] = f
	}
	for _, code := range []string{"CLUSTER_HEALTH_RED", "SHARDS_UNASSIGNED", "JVM_HEAP_PRESSURE", "THREAD_POOL_REJECTIONS", "INDEX_WITHOUT_REPLICAS", "INDEX_DELETED_DOCS_HIGH", "INDEX_PRIMARY_SHARD_LARGE"} {
		if _, ok := codes[code]; !ok {
			t.Errorf("missing diagnostic %s", code)
		}
	}
	if got := codes["THREAD_POOL_REJECTIONS"].Evidence[0].Values["rejected_total"]; got != int64(9) {
		t.Fatalf("thread pool evidence lost: %#v", got)
	}
	if !codes["CLUSTER_HEALTH_RED"].Evidence[0].ObservedAt.Equal(now.Add(-time.Second)) {
		t.Fatal("source observation timestamp was not preserved")
	}
}

func TestEngineDoesNotFlagMissingOptionalTelemetry(t *testing.T) {
	report := Default().Evaluate(Snapshot{ClusterID: 1, CapturedAt: time.Now(), Overview: ClusterMetrics{Status: "green"}})
	if len(report.Findings) != 0 {
		t.Fatalf("missing optional telemetry should not create findings: %+v", report.Findings)
	}
}

func TestNodeShardSkewRequiresEnoughEvidence(t *testing.T) {
	rule := NodeShardSkewRule{MinimumShards: 10, SkewRatio: .5}
	if got := rule.Evaluate(Snapshot{Explorer: ExplorerMetrics{Shards: []ShardMetrics{{Node: "a", State: "STARTED"}}}}); len(got) != 0 {
		t.Fatalf("unexpected finding with one node: %+v", got)
	}
}

func TestInspectionHistoryIsAttachedAsHistoricalEvidence(t *testing.T) {
	created := time.Date(2026, 12, 10, 23, 0, 0, 0, time.UTC)
	report := Default().Evaluate(Snapshot{CapturedAt: created.Add(time.Hour), InspectionHistory: []domain.Inspection{{ID: 42, Status: "completed", FindingCount: 1, CreatedAt: created, Findings: []byte(`[{"code":"CLUSTER_RED","severity":"critical"}]`)}}})
	var contextFinding *domain.DiagnosticFinding
	for i := range report.Findings {
		if report.Findings[i].Code == "INSPECTION_HISTORY_CONTEXT" {
			contextFinding = &report.Findings[i]
			break
		}
	}
	if contextFinding == nil {
		t.Fatal("expected historical inspection context")
	}
	if contextFinding.Evidence[0].Values["inspection_id"] != int64(42) {
		t.Fatalf("missing inspection reference: %+v", contextFinding.Evidence)
	}
	codes, ok := contextFinding.Evidence[0].Values["finding_codes"].([]string)
	if !ok || len(codes) != 1 || codes[0] != "CLUSTER_RED" {
		t.Fatalf("unexpected historical codes: %#v", contextFinding.Evidence[0].Values["finding_codes"])
	}
}

func TestFindingIDsAreUniquePerIndex(t *testing.T) {
	got := (IndexReplicaRule{}).Evaluate(Snapshot{Indices: []IndexMetrics{{Name: "a", Status: "open", Primaries: 1}, {Name: "b", Status: "open", Primaries: 2}}})
	if len(got) != 2 || got[0].ID == got[1].ID {
		t.Fatalf("finding IDs must identify individual resources: %+v", got)
	}
}

func TestReportPreservesCollectionIssues(t *testing.T) {
	observed := time.Date(2026, 12, 11, 1, 0, 0, 0, time.UTC)
	report := Default().Evaluate(Snapshot{ClusterID: 3, CollectionIssues: []domain.DiagnosticCollectionIssue{{Source: "_cat/indices", Message: "forbidden", ObservedAt: observed}}})
	if len(report.CollectionIssues) != 1 || report.CollectionIssues[0].Source != "_cat/indices" || !report.CollectionIssues[0].ObservedAt.Equal(observed) {
		t.Fatalf("collection issue was not preserved: %+v", report.CollectionIssues)
	}
}

func TestUnassignedShardFindingIncludesAllocationDeciderEvidence(t *testing.T) {
	snapshot := Snapshot{
		ClusterID:  9,
		CapturedAt: time.Now().UTC(),
		Overview:   ClusterMetrics{Status: "red", UnassignedShards: 1},
		Explorer: ExplorerMetrics{Shards: []ShardMetrics{{
			Index: "logs", Shard: "2", State: "UNASSIGNED", Primary: "p", UnassignedReason: "NODE_LEFT",
			AllocationExplain: map[string]any{
				"index": "logs", "shard": float64(2), "primary": true, "can_allocate": "no",
				"node_allocation_decisions": []any{map[string]any{"node_name": "data-1", "deciders": []any{map[string]any{"decider": "disk_threshold", "decision": "NO"}}}},
			},
		}}},
	}
	var got *domain.DiagnosticFinding
	for _, item := range Default().Evaluate(snapshot).Findings {
		if item.Code == "SHARDS_UNASSIGNED" {
			got = &item
			break
		}
	}
	if got == nil {
		t.Fatal("expected unassigned shard finding")
	}
	if !strings.Contains(got.RootCause, "disk_threshold") {
		t.Fatalf("blocking decider missing from root cause: %s", got.RootCause)
	}
	if !strings.Contains(got.Recommendation, "decider") {
		t.Fatalf("actionable recommendation missing: %s", got.Recommendation)
	}
	found := false
	for _, item := range got.Evidence {
		if item.Source == "_cluster/allocation/explain" {
			found = true
		}
	}
	if !found {
		t.Fatalf("allocation explain evidence missing: %+v", got.Evidence)
	}
}

func TestConfiguredEngineDisablesRulesAndOverridesThresholds(t *testing.T) {
	snapshot := Snapshot{ClusterID: 1, CapturedAt: time.Now().UTC(), Overview: ClusterMetrics{Status: "green", HeapPercent: 85}}
	defaultReport := Default().Evaluate(snapshot)
	found := false
	for _, item := range defaultReport.Findings {
		if item.Code == "JVM_HEAP_PRESSURE" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected default JVM warning at 85 percent")
	}
	config := domain.DiagnosticRuleConfig{Rules: map[string]domain.DiagnosticRuleSetting{"JVM_HEAP_PRESSURE": {Enabled: true, Thresholds: map[string]float64{"warning_percent": 90, "critical_percent": 95}}}}
	configured := Default().WithConfig(config).Evaluate(snapshot)
	for _, item := range configured.Findings {
		if item.Code == "JVM_HEAP_PRESSURE" {
			t.Fatalf("threshold override was ignored: %+v", item)
		}
	}
	config.Rules["JVM_HEAP_PRESSURE"] = domain.DiagnosticRuleSetting{Enabled: false}
	disabled := Default().WithConfig(config).Evaluate(snapshot)
	for _, item := range disabled.Findings {
		if item.Code == "JVM_HEAP_PRESSURE" {
			t.Fatalf("disabled rule emitted a finding: %+v", item)
		}
	}
}

func TestRuleCatalogIsStableAndDefensive(t *testing.T) {
	catalog := RuleCatalog()
	if len(catalog) < 15 {
		t.Fatalf("expected complete rule catalog, got %d rules", len(catalog))
	}
	seen := make(map[string]bool, len(catalog))
	for _, rule := range catalog {
		if rule.Code == "" || rule.Title == "" || seen[rule.Code] {
			t.Fatalf("invalid or duplicate rule definition: %+v", rule)
		}
		seen[rule.Code] = true
	}
	catalog[0].Title = "mutated"
	if RuleCatalog()[0].Title == "mutated" {
		t.Fatal("catalog exposed mutable package state")
	}
}

func TestValidateRuleConfigRejectsUnknownAndUnsafeThresholds(t *testing.T) {
	cases := []struct {
		name  string
		rules map[string]domain.DiagnosticRuleSetting
	}{
		{name: "unknown rule", rules: map[string]domain.DiagnosticRuleSetting{"CUSTOM_RULE": {Enabled: true}}},
		{name: "unknown threshold", rules: map[string]domain.DiagnosticRuleSetting{"JVM_HEAP_PRESSURE": {Enabled: true, Thresholds: map[string]float64{"heap_percent": 80}}}},
		{name: "out of range", rules: map[string]domain.DiagnosticRuleSetting{"JVM_HEAP_PRESSURE": {Enabled: true, Thresholds: map[string]float64{"warning_percent": 120}}}},
		{name: "inverted thresholds", rules: map[string]domain.DiagnosticRuleSetting{"JVM_HEAP_PRESSURE": {Enabled: true, Thresholds: map[string]float64{"warning_percent": 95, "critical_percent": 90}}}},
		{name: "invalid ratio", rules: map[string]domain.DiagnosticRuleSetting{"INDEX_DELETED_DOCS_HIGH": {Enabled: true, Thresholds: map[string]float64{"ratio": 1.1}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateRuleConfig(domain.DiagnosticRuleConfig{Rules: tc.rules}); err == nil {
				t.Fatal("expected invalid rule config to be rejected")
			}
		})
	}
	if err := ValidateRuleConfig(domain.DiagnosticRuleConfig{Rules: map[string]domain.DiagnosticRuleSetting{
		"JVM_HEAP_PRESSURE":       {Enabled: true, Thresholds: map[string]float64{"warning_percent": 75, "critical_percent": 92}},
		"INDEX_DELETED_DOCS_HIGH": {Enabled: true, Thresholds: map[string]float64{"minimum_deleted_docs": 50000, "ratio": 0.15}},
	}}); err != nil {
		t.Fatalf("valid rule config rejected: %v", err)
	}
}

func TestRuleConfigurationIsOwnedAndAppliedByRule(t *testing.T) {
	snapshot := Snapshot{
		ClusterID: 1, CapturedAt: time.Now().UTC(),
		Overview: ClusterMetrics{Status: "green", HeapPercent: 85},
		Indices:  []IndexMetrics{{Name: "busy", Status: "open", Primaries: 1, Docs: 1_000_000, DeletedDocs: 150_000, PrimaryStoreBytes: 10 << 30}},
	}
	config := domain.DiagnosticRuleConfig{Rules: map[string]domain.DiagnosticRuleSetting{
		"JVM_HEAP_PRESSURE":         {Enabled: true, Thresholds: map[string]float64{"warning_percent": 90, "critical_percent": 95}},
		"INDEX_DELETED_DOCS_HIGH":   {Enabled: true, Thresholds: map[string]float64{"minimum_deleted_docs": 200_000, "ratio": .2}},
		"INDEX_PRIMARY_SHARD_LARGE": {Enabled: false},
	}}
	engine := Default().WithConfig(config)
	// Mutating the caller's maps after WithConfig must not race with or alter evaluation.
	config.Rules["JVM_HEAP_PRESSURE"] = domain.DiagnosticRuleSetting{Enabled: false}
	config.Rules["INDEX_DELETED_DOCS_HIGH"].Thresholds["minimum_deleted_docs"] = 1

	report := engine.Evaluate(snapshot)
	for _, item := range report.Findings {
		switch item.Code {
		case "JVM_HEAP_PRESSURE", "INDEX_DELETED_DOCS_HIGH", "INDEX_PRIMARY_SHARD_LARGE":
			t.Errorf("caller mutation or rule-owned threshold application leaked into findings: %+v", item)
		}
	}
	// Disabling the large-shard finding must not disable the separate small-shard rule.
	small := Snapshot{CapturedAt: time.Now().UTC(), Indices: []IndexMetrics{{Name: "many-small", Status: "open", Primaries: 4, Docs: 1_000_000, PrimaryStoreBytes: 2 << 30}}}
	for _, item := range engine.Evaluate(small).Findings {
		if item.Code == "INDEX_PRIMARY_SHARD_SMALL" {
			return
		}
	}
	t.Fatal("disabling large-shard rule unexpectedly disabled small-shard findings")
}

func TestConfigurableRulesAreIsolatedAcrossConcurrentEvaluations(t *testing.T) {
	engine := Default().WithConfig(domain.DiagnosticRuleConfig{Rules: map[string]domain.DiagnosticRuleSetting{
		"JVM_HEAP_PRESSURE": {Enabled: true, Thresholds: map[string]float64{"warning_percent": 90, "critical_percent": 95}},
	}})
	snapshot := Snapshot{CapturedAt: time.Now().UTC(), Overview: ClusterMetrics{Status: "green", HeapPercent: 85}}
	for i := 0; i < 16; i++ {
		t.Run(fmt.Sprintf("worker-%d", i), func(t *testing.T) {
			t.Parallel()
			for n := 0; n < 50; n++ {
				for _, item := range engine.Evaluate(snapshot).Findings {
					if item.Code == "JVM_HEAP_PRESSURE" {
						t.Fatal("shared rule configuration was mutated across evaluations")
					}
				}
			}
		})
	}
}

func TestEachConfigurableRuleOwnsItsThresholdSemantics(t *testing.T) {
	snapshot := Snapshot{
		CapturedAt: time.Now().UTC(),
		Overview:   ClusterMetrics{Status: "green", HeapPercent: 85},
		Indices: []IndexMetrics{{
			Name: "events", Status: "open", Primaries: 1, Docs: 1_000_000,
			DeletedDocs: 150_000, PrimaryStoreBytes: 10 << 30,
		}},
	}
	config := domain.DiagnosticRuleConfig{Rules: map[string]domain.DiagnosticRuleSetting{
		"JVM_HEAP_PRESSURE":         {Enabled: true, Thresholds: map[string]float64{"warning_percent": 80, "critical_percent": 95}},
		"INDEX_DELETED_DOCS_HIGH":   {Enabled: true, Thresholds: map[string]float64{"minimum_deleted_docs": 100_000, "ratio": .1}},
		"INDEX_PRIMARY_SHARD_LARGE": {Enabled: true, Thresholds: map[string]float64{"warning_bytes": 5 << 30}},
	}}
	got := make(map[string]bool)
	for _, item := range Default().WithConfig(config).Evaluate(snapshot).Findings {
		got[item.Code] = true
	}
	for _, code := range []string{"JVM_HEAP_PRESSURE", "INDEX_DELETED_DOCS_HIGH", "INDEX_PRIMARY_SHARD_LARGE"} {
		if !got[code] {
			t.Errorf("rule-owned threshold configuration did not activate %s", code)
		}
	}
}

func TestDefaultConfigurableRulesMatchCatalogDefinitions(t *testing.T) {
	catalog := make(map[string]RuleDefinition, len(RuleCatalog()))
	for _, definition := range RuleCatalog() {
		catalog[definition.Code] = definition
	}
	for _, rule := range Default().rules {
		configurable, ok := rule.(ConfigurableRule)
		if !ok {
			continue
		}
		definition, exists := catalog[configurable.ConfigCode()]
		if !exists {
			t.Errorf("configurable rule %T references missing catalog entry %q", rule, configurable.ConfigCode())
			continue
		}
		if len(definition.Thresholds) == 0 {
			t.Errorf("configurable rule %q has no catalog thresholds", configurable.ConfigCode())
		}
	}
}

func TestEvidenceGraphBuildsClusterIndexShardNodeRelationships(t *testing.T) {
	now := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	graph := BuildEvidenceGraph(Snapshot{
		ClusterID: 12, CapturedAt: now, OverviewObservedAt: now,
		IndicesObservedAt: now, ExplorerObservedAt: now,
		Indices: []IndexMetrics{{Name: "orders", Status: "open", Primaries: 1}},
		Explorer: ExplorerMetrics{
			Nodes:  []NodeMetrics{{Name: "data-a", HeapPercent: 86}},
			Shards: []ShardMetrics{{Index: "orders", Shard: "0", Primary: "p", State: "STARTED", Node: "data-a"}},
		},
	}, DefaultCorrelationOptions())
	entities := map[string]domain.DiagnosticEntity{}
	for _, entity := range graph.Entities {
		entities[entity.ID] = entity
	}
	for _, id := range []string{"cluster:12", "index:orders", "node:data-a", "shard:orders:0:p"} {
		if _, ok := entities[id]; !ok {
			t.Errorf("missing graph entity %q", id)
		}
	}
	edges := map[string]bool{}
	for _, edge := range graph.Edges {
		edges[edge.From+"->"+edge.To+":"+edge.Type] = true
	}
	for _, edge := range []string{"cluster:12->index:orders:contains", "cluster:12->node:data-a:contains", "index:orders->shard:orders:0:p:has_shard", "shard:orders:0:p->node:data-a:allocated_to"} {
		if !edges[edge] {
			t.Errorf("missing graph relationship %q", edge)
		}
	}
}

func TestEvidenceCorrelationRequiresSameNodeAndFreshTemporalOverlap(t *testing.T) {
	now := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	snapshot := Snapshot{
		ClusterID: 2, CapturedAt: now, ExplorerObservedAt: now.Add(-30 * time.Second),
		Explorer: ExplorerMetrics{Nodes: []NodeMetrics{{Name: "data-a", HeapPercent: 88}, {Name: "data-b", HeapPercent: 95}}},
		Performance: []PerformanceMetrics{
			{NodeID: "a", NodeName: "data-a", ObservedAt: now.Add(-20 * time.Second), CPUPercent: 91, HeapPercent: 88},
			{NodeID: "b", NodeName: "data-b", ObservedAt: now.Add(-10 * time.Minute), CPUPercent: 95, HeapPercent: 95},
		},
	}
	graph := BuildEvidenceGraph(snapshot, DefaultCorrelationOptions())
	if len(graph.Correlations) != 1 {
		t.Fatalf("expected only one fresh same-node correlation, got %+v", graph.Correlations)
	}
	correlation := graph.Correlations[0]
	if correlation.Kind != "coincident_node_pressure" || correlation.Causal || correlation.Strength != EvidenceTemporal || len(correlation.EvidenceIDs) != 2 || correlation.EntityIDs[0] != "node:data-a" {
		t.Fatalf("unexpected correlation semantics: %+v", correlation)
	}
}

func TestFailedAndMissingCollectionEvidenceCannotSupportCorrelation(t *testing.T) {
	now := time.Now().UTC()
	graph := BuildEvidenceGraph(Snapshot{
		ClusterID: 3, CapturedAt: now,
		Explorer:   ExplorerMetrics{Nodes: []NodeMetrics{{Name: "data-a", HeapPercent: 90}}},
		Collection: []CollectionState{{Source: "performance_samples", Status: EvidenceFailed, Message: "storage unavailable", ObservedAt: now}},
	}, DefaultCorrelationOptions())
	if len(graph.Correlations) != 0 {
		t.Fatalf("collection failure must not produce correlations: %+v", graph.Correlations)
	}
	foundFailure := false
	for _, quality := range graph.DataQuality {
		if quality.Source == "performance_samples" && quality.Status == EvidenceFailed {
			foundFailure = true
		}
	}
	if !foundFailure {
		t.Fatalf("failed collection state missing from graph: %+v", graph.DataQuality)
	}
	for _, item := range graph.Evidence {
		if item.Source == "performance_samples" && item.Status != EvidenceFailed {
			t.Fatalf("failure evidence incorrectly marked usable: %+v", item)
		}
	}
}

func TestEvidenceFreshnessIsExplicitAndStaleEvidenceIsNotCorrelated(t *testing.T) {
	now := time.Now().UTC()
	graph := BuildEvidenceGraph(Snapshot{
		ClusterID: 4, CapturedAt: now, ExplorerObservedAt: now.Add(-time.Hour),
		Explorer:    ExplorerMetrics{Nodes: []NodeMetrics{{Name: "data-a", HeapPercent: 90}}},
		Performance: []PerformanceMetrics{{NodeName: "data-a", ObservedAt: now.Add(-time.Hour), CPUPercent: 95, HeapPercent: 90}},
	}, DefaultCorrelationOptions())
	if len(graph.Correlations) != 0 {
		t.Fatalf("stale evidence must not correlate: %+v", graph.Correlations)
	}
	for _, item := range graph.Evidence {
		if item.Source == "_nodes/stats" && (item.Freshness != EvidenceStale || item.Status != EvidenceStale) {
			t.Fatalf("expected stale node evidence, got %+v", item)
		}
	}
}

func TestNodeCPUAndShardConcentrationProduceIndirectNonCausalCorrelation(t *testing.T) {
	now := time.Now().UTC()
	shards := make([]ShardMetrics, 0, 22)
	for i := 0; i < 20; i++ {
		shards = append(shards, ShardMetrics{Index: "orders", Shard: fmt.Sprint(i), Primary: "p", State: "STARTED", Node: "data-a"})
	}
	for i := 0; i < 2; i++ {
		shards = append(shards, ShardMetrics{Index: "orders", Shard: fmt.Sprintf("replica-%d", i), Primary: "r", State: "STARTED", Node: "data-b"})
	}
	graph := BuildEvidenceGraph(Snapshot{
		ClusterID: 8, CapturedAt: now, ExplorerObservedAt: now.Add(-20 * time.Second),
		Explorer:    ExplorerMetrics{Nodes: []NodeMetrics{{Name: "data-a", HeapPercent: 60}, {Name: "data-b", HeapPercent: 50}}, Shards: shards},
		Performance: []PerformanceMetrics{{NodeName: "data-a", ObservedAt: now.Add(-10 * time.Second), CPUPercent: 88}},
	}, DefaultCorrelationOptions())
	for _, item := range graph.Correlations {
		if item.Kind == "node_pressure_with_shard_concentration" {
			if item.Causal || item.Strength != EvidenceIndirect || len(item.EvidenceIDs) != 2 {
				t.Fatalf("unexpected structural correlation: %+v", item)
			}
			return
		}
	}
	t.Fatalf("expected CPU and shard concentration correlation, got %+v", graph.Correlations)
}

func TestLinkFindingsToEvidenceUsesEntityAndSourceReferences(t *testing.T) {
	now := time.Now().UTC()
	report := domain.DiagnosticReport{
		Findings: []domain.DiagnosticFinding{{Code: "NODE_CPU", Evidence: []domain.DiagnosticEvidence{{Source: "performance_samples", ObservedAt: now, Values: map[string]any{"node_name": "data-a"}}}}},
		EvidenceGraph: domain.DiagnosticEvidenceGraph{Evidence: []domain.DiagnosticEvidence{
			{ID: "evidence:matched", Source: "performance_samples", EntityID: "node:data-a", ObservedAt: now},
			{ID: "evidence:other-node", Source: "performance_samples", EntityID: "node:data-b", ObservedAt: now},
			{ID: "evidence:other-source", Source: "_nodes/stats", EntityID: "node:data-a", ObservedAt: now},
		}},
	}
	LinkFindingsToEvidence(&report)
	refs := report.Findings[0].EvidenceRefs
	if len(refs) != 1 || refs[0] != "evidence:matched" {
		t.Fatalf("finding linked unrelated evidence: %+v", refs)
	}
}

func TestEvidenceGraphIncludesHistoricalInspectionAsContext(t *testing.T) {
	created := time.Date(2026, 12, 10, 23, 0, 0, 0, time.UTC)
	graph := BuildEvidenceGraph(Snapshot{ClusterID: 5, CapturedAt: created.Add(time.Hour), InspectionHistory: []domain.Inspection{{ID: 19, Status: "completed", FindingCount: 3, CreatedAt: created}}}, DefaultCorrelationOptions())
	found := false
	for _, item := range graph.Evidence {
		if item.Source == "inspection_history" && item.EntityID == "inspection:19" && item.Values["finding_count"] == 3 {
			found = true
		}
	}
	if !found {
		t.Fatalf("historical inspection context missing from evidence graph: %+v", graph)
	}
}

func TestEvidenceGraphIdentifiersAndOrderingAreDeterministic(t *testing.T) {
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	snapshot := Snapshot{ClusterID: 10, CapturedAt: now, ExplorerObservedAt: now,
		Explorer: ExplorerMetrics{Nodes: []NodeMetrics{{Name: "data-b", HeapPercent: 85}, {Name: "data-a", HeapPercent: 90}}, Shards: []ShardMetrics{
			{Index: "orders", Shard: "0", Primary: "p", State: "STARTED", Node: "data-b"},
			{Index: "orders", Shard: "1", Primary: "p", State: "STARTED", Node: "data-a"},
		}},
		Performance: []PerformanceMetrics{{NodeName: "data-a", ObservedAt: now, CPUPercent: 90}},
	}
	first := BuildEvidenceGraph(snapshot, DefaultCorrelationOptions())
	second := BuildEvidenceGraph(snapshot, DefaultCorrelationOptions())
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("evidence graph changed between identical evaluations: first=%+v second=%+v", first, second)
	}
}

func TestDiagnosticMessagesExposeStableCodesAndParameters(t *testing.T) {
	report := Default().Evaluate(Snapshot{ClusterID: 7, CapturedAt: time.Now(), Overview: ClusterMetrics{Status: "red", UnassignedShards: 3}, Explorer: ExplorerMetrics{Nodes: []NodeMetrics{{Name: "data-a", HeapPercent: 95}}}})
	findings := map[string]domain.DiagnosticFinding{}
	for _, item := range report.Findings {
		findings[item.Code] = item
	}
	for _, item := range report.Findings {
		if err := ValidateMessageParams(item.MessageCode, item.MessageParams); err != nil {
			t.Errorf("finding %s violates manifest params: %v (%#v)", item.Code, err, item.MessageParams)
		}
	}
	for _, code := range []string{"CLUSTER_HEALTH_RED", "SHARDS_UNASSIGNED", "JVM_HEAP_PRESSURE"} {
		item, ok := findings[code]
		if !ok {
			t.Fatalf("missing %s", code)
		}
		if item.MessageCode != code {
			t.Errorf("%s message code = %q", code, item.MessageCode)
		}
		if item.MessageParams == nil {
			t.Errorf("%s has no structured message params", code)
		}
		if err := ValidateMessageParams(code, item.MessageParams); err != nil {
			t.Errorf("%s params violate manifest: %v (%#v)", code, err, item.MessageParams)
		}
	}
	if got := findings["SHARDS_UNASSIGNED"].MessageParams["count"]; got != 3 {
		t.Errorf("unassigned count param = %#v", got)
	}
	if got := findings["JVM_HEAP_PRESSURE"].MessageParams["node"]; got != "data-a" {
		t.Errorf("heap node param = %#v", got)
	}
}

func TestRootCauseAndRecommendationExposeStableMessageCodes(t *testing.T) {
	report := Default().Evaluate(Snapshot{ClusterID: 31, CapturedAt: time.Now(), Overview: ClusterMetrics{Status: "red", UnassignedShards: 1}, Explorer: ExplorerMetrics{Shards: []ShardMetrics{{Index: "orders", Shard: "0", State: "UNASSIGNED", Primary: "p", AllocationExplain: map[string]any{"index": "orders", "can_allocate": "no", "node_allocation_decisions": []any{map[string]any{"deciders": []any{map[string]any{"decider": "disk_threshold", "decision": "NO"}}}}}}}}})
	if len(report.RootCauses) == 0 || report.RootCauses[0].MessageCode != "ROOT_CAUSE_ALLOCATION_DISK_WATERMARK" {
		t.Fatalf("root cause message code missing: %+v", report.RootCauses)
	}
	if len(report.Recommendations) == 0 || report.Recommendations[0].MessageCode != "RECOMMENDATION_INFERRED" {
		t.Fatalf("recommendation message code missing: %+v", report.Recommendations)
	}
	if got := report.RootCauses[0].MessageParams["deciders"]; got != "disk_threshold" {
		t.Fatalf("allocation decider parameter missing: %#v", got)
	}
	firstCode := rootCauseMessageCode("index:no-replicas:orders")
	secondCode := rootCauseMessageCode("index:no-replicas:payments")
	if firstCode != secondCode || firstCode != "ROOT_CAUSE_INDEX_NO_REPLICAS" {
		t.Fatalf("entity-specific values leaked into localization code: %q %q", firstCode, secondCode)
	}
}

func TestRootCauseAnalysisUsesAllocationEvidenceAndExpandsImpact(t *testing.T) {
	now := time.Date(2026, 12, 11, 2, 0, 0, 0, time.UTC)
	report := Default().Evaluate(Snapshot{ClusterID: 31, CapturedAt: now,
		Overview: ClusterMetrics{Status: "red", UnassignedShards: 1},
		Explorer: ExplorerMetrics{Shards: []ShardMetrics{{Index: "orders", Shard: "0", State: "UNASSIGNED", Primary: "p", AllocationExplain: map[string]any{
			"index": "orders", "shard": float64(0), "primary": true, "can_allocate": "no",
			"node_allocation_decisions": []any{map[string]any{"node_name": "data-a", "deciders": []any{map[string]any{"decider": "disk_threshold", "decision": "NO"}}}},
		}}}},
	})
	var allocation *domain.DiagnosticRootCause
	for i := range report.RootCauses {
		if report.RootCauses[i].Kind == "inferred" {
			allocation = &report.RootCauses[i]
			break
		}
	}
	if allocation == nil || !allocation.Causal || !strings.Contains(allocation.Title, "Disk watermark") {
		t.Fatalf("explicit allocation blocker was not classified: %+v", report.RootCauses)
	}
	if len(allocation.FindingIDs) < 2 {
		t.Fatalf("cluster health and unassigned shard findings should share the evidenced incident: %+v", allocation.FindingIDs)
	}
	if len(allocation.SupportingEvidenceIDs) == 0 || len(allocation.Impact) == 0 {
		t.Fatalf("missing evidence or impact scope: %+v", allocation)
	}
	foundIndex, foundShard := false, false
	for _, impact := range allocation.Impact {
		foundIndex = foundIndex || impact.EntityType == "index"
		foundShard = foundShard || impact.EntityType == "shard"
	}
	if !foundIndex || !foundShard {
		t.Fatalf("expected index and shard impact, got %+v", allocation.Impact)
	}
	if len(report.Recommendations) == 0 || report.Recommendations[0].Verification == "" || report.Recommendations[0].Risk == "" {
		t.Fatalf("recommendation must include risk and verification: %+v", report.Recommendations)
	}
}

func TestRootCauseDoesNotInventAllocationCauseWithoutExplain(t *testing.T) {
	report := Default().Evaluate(Snapshot{ClusterID: 4, CapturedAt: time.Now(), Overview: ClusterMetrics{Status: "red", UnassignedShards: 1}, Explorer: ExplorerMetrics{Shards: []ShardMetrics{{Index: "logs", Shard: "1", State: "UNASSIGNED", Primary: "p", UnassignedReason: "NODE_LEFT"}}}})
	for _, rc := range report.RootCauses {
		if rc.Kind == "inferred" {
			t.Fatalf("invented a cause without blocking explain evidence: %+v", rc)
		}
	}
}

func TestTemporalCorrelationLinksFindingWithoutClaimingCausality(t *testing.T) {
	now := time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC)
	report := Default().Evaluate(Snapshot{ClusterID: 5, CapturedAt: now, ExplorerObservedAt: now, OverviewObservedAt: now,
		Explorer:    ExplorerMetrics{Nodes: []NodeMetrics{{Name: "data-a", HeapPercent: 88}}},
		Performance: []PerformanceMetrics{{NodeName: "data-a", ObservedAt: now, CPUPercent: 91, HeapPercent: 88}},
	})
	found := false
	for _, rc := range report.RootCauses {
		if rc.RelationshipType == "temporal_correlation" {
			found = true
			if rc.Causal || len(rc.FindingIDs) == 0 || len(rc.CorrelationIDs) != 1 {
				t.Fatalf("temporal correlation must link findings but remain non-causal: %+v", rc)
			}
		}
	}
	if !found {
		t.Fatalf("expected temporal root-cause candidate: %+v", report.RootCauses)
	}
	// The JVM finding is intentionally represented by both its direct condition
	// candidate and the separate temporal-correlation candidate.
	count := 0
	for _, rc := range report.RootCauses {
		for _, id := range rc.FindingIDs {
			if strings.HasPrefix(id, "JVM_HEAP_PRESSURE") {
				count++
			}
		}
	}
	if count < 2 {
		t.Fatalf("one finding should be linkable to multiple candidates, got %d", count)
	}
}

func TestMissingCollectionDataReducesRootCauseConfidence(t *testing.T) {
	now := time.Now().UTC()
	base := Default().Evaluate(Snapshot{ClusterID: 6, CapturedAt: now, ExplorerObservedAt: now, Explorer: ExplorerMetrics{Nodes: []NodeMetrics{{Name: "data-a", HeapPercent: 95}}}})
	degraded := Default().Evaluate(Snapshot{ClusterID: 6, CapturedAt: now, ExplorerObservedAt: now, Explorer: ExplorerMetrics{Nodes: []NodeMetrics{{Name: "data-a", HeapPercent: 95}}}, Collection: []CollectionState{{Source: "_cat/shards", Status: EvidenceFailed, Message: "permission denied"}, {Source: "_cat/indices", Status: EvidenceMissing}}})
	confidence := func(report domain.DiagnosticReport) float64 {
		for _, rc := range report.RootCauses {
			if rc.ID == "root-cause:node:jvm-heap-pressure" {
				return rc.Confidence
			}
		}
		return 0
	}
	if confidence(degraded) >= confidence(base) {
		t.Fatalf("missing/failed collection must lower confidence: base=%f degraded=%f", confidence(base), confidence(degraded))
	}
}

func TestRootCauseAnalysisIsDeterministic(t *testing.T) {
	now := time.Now().UTC()
	report := Default().Evaluate(Snapshot{ClusterID: 8, CapturedAt: now, Overview: ClusterMetrics{Status: "red", UnassignedShards: 1}, Explorer: ExplorerMetrics{Shards: []ShardMetrics{{Index: "logs", Shard: "0", State: "UNASSIGNED", Primary: "p", AllocationExplain: map[string]any{"index": "logs", "node_allocation_decisions": []any{map[string]any{"deciders": []any{map[string]any{"decider": "disk_threshold", "decision": "NO"}}}}}}}}})
	first, err := json.Marshal(struct {
		Root            []domain.DiagnosticRootCause
		Recommendations []domain.DiagnosticRecommendation
	}{report.RootCauses, report.Recommendations})
	if err != nil {
		t.Fatal(err)
	}
	report.RootCauses, report.Recommendations = nil, nil
	AnalyzeRootCauses(&report)
	second, err := json.Marshal(struct {
		Root            []domain.DiagnosticRootCause
		Recommendations []domain.DiagnosticRecommendation
	}{report.RootCauses, report.Recommendations})
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("root-cause output is not deterministic\nfirst=%s\nsecond=%s", first, second)
	}
}

func TestOneFindingCanHaveMultipleEvidenceBackedRootCauses(t *testing.T) {
	report := Default().Evaluate(Snapshot{ClusterID: 10, CapturedAt: time.Now(), Overview: ClusterMetrics{Status: "red", UnassignedShards: 1}, Explorer: ExplorerMetrics{Shards: []ShardMetrics{{Index: "events", Shard: "0", State: "UNASSIGNED", Primary: "p", AllocationExplain: map[string]any{"index": "events", "node_allocation_decisions": []any{map[string]any{"deciders": []any{map[string]any{"decider": "disk_threshold", "decision": "NO"}, map[string]any{"decider": "filter", "decision": "NO"}}}}}}}}})
	kinds := map[string]bool{}
	sharedFinding := false
	for _, rc := range report.RootCauses {
		if rc.Kind != "inferred" {
			continue
		}
		kinds[rc.ID] = true
		for _, id := range rc.FindingIDs {
			if strings.HasPrefix(id, "SHARDS_UNASSIGNED") {
				sharedFinding = true
			}
		}
	}
	if len(kinds) != 2 || !sharedFinding {
		t.Fatalf("expected multiple independently classified causes linked to the same finding: %+v", report.RootCauses)
	}
}

func TestDiagnosticRuleManifestDefinesVersionedTypedMessageParams(t *testing.T) {
	catalog := RuleCatalog()
	for _, rule := range catalog {
		if rule.SchemaVersion != 1 {
			t.Fatalf("rule %s schema_version = %d", rule.Code, rule.SchemaVersion)
		}
		params := make(map[string]any, len(rule.Params))
		for _, param := range rule.Params {
			switch param.Type {
			case "string":
				params[param.Name] = "node-a"
			case "integer":
				params[param.Name] = int64(3)
			case "number":
				params[param.Name] = float64(3.5)
			case "boolean":
				params[param.Name] = true
			default:
				t.Fatalf("unsupported type %q", param.Type)
			}
		}
		if err := ValidateMessageParams(rule.Code, params); err != nil {
			t.Errorf("valid params for %s: %v", rule.Code, err)
		}
		for _, param := range rule.Params {
			if param.Required {
				missing := make(map[string]any, len(params))
				for k, v := range params {
					missing[k] = v
				}
				delete(missing, param.Name)
				if err := ValidateMessageParams(rule.Code, missing); err == nil {
					t.Errorf("missing required %s for %s was accepted", param.Name, rule.Code)
				}
				break
			}
		}
	}
	if err := ValidateMessageParams("SHARDS_UNASSIGNED", map[string]any{"count": "three", "primaries": int64(1), "replicas": int64(2)}); err == nil {
		t.Fatal("wrong parameter type was accepted")
	}
}
