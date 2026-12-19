package inspection

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
	_ "github.com/aisearchkit/inspector/internal/engines/compat"
	_ "github.com/aisearchkit/inspector/internal/engines/easysearch"
	_ "github.com/aisearchkit/inspector/internal/engines/elasticsearch"
	_ "github.com/aisearchkit/inspector/internal/engines/opensearch"
	"github.com/aisearchkit/inspector/internal/infrastructure/persistence/sqlite"
)

type diagnosticPerformanceRepo struct{ rows []domain.PerformanceSample }

func (r *diagnosticPerformanceRepo) SavePerformanceSamples(rows []domain.PerformanceSample) error {
	r.rows = append(r.rows, rows...)
	return nil
}
func (r *diagnosticPerformanceRepo) ListPerformanceSamples(clusterID int64, since time.Time) ([]domain.PerformanceSample, error) {
	out := make([]domain.PerformanceSample, 0)
	for _, row := range r.rows {
		if row.ClusterID == clusterID && !row.ObservedAt.Before(since) {
			out = append(out, row)
		}
	}
	return out, nil
}

func TestRunDiagnosticsCombinesLiveSignalsAndInspectionHistory(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"cluster_name": "test", "version": map[string]any{"number": "8.15.0"}})
	})
	mux.HandleFunc("/_cluster/health", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "red", "number_of_nodes": 1, "number_of_data_nodes": 1, "active_shards": 2, "unassigned_shards": 1})
	})
	mux.HandleFunc("/_cluster/stats", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"indices": map[string]any{"count": 1, "docs": map[string]any{"count": 10}, "store": map[string]any{"size_in_bytes": 1024}}})
	})
	nodeStats := map[string]any{"nodes": map[string]any{"node-1": map[string]any{"name": "node-1", "roles": []string{"data"}, "jvm": map[string]any{"mem": map[string]any{"heap_used_percent": 95}}, "os": map[string]any{"cpu": map[string]any{"percent": 50}}, "fs": map[string]any{"total": map[string]any{"total_in_bytes": 1000, "available_in_bytes": 100}}, "thread_pool": map[string]any{"write": map[string]any{"queue": 3, "active": 2, "rejected": 8}}}}}
	mux.HandleFunc("/_nodes/stats/jvm,fs,process,thread_pool", func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(nodeStats) })
	mux.HandleFunc("/_nodes/stats/jvm,os,fs,thread_pool", func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(nodeStats) })
	mux.HandleFunc("/_cat/indices", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "indices privilege missing", http.StatusForbidden)
	})
	mux.HandleFunc("/*/_mapping", func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(map[string]any{}) })
	mux.HandleFunc("/_cat/shards", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"index": "events", "shard": "0", "prirep": "p", "state": "UNASSIGNED", "unassigned.reason": "NODE_LEFT"}})
	})
	mux.HandleFunc("/_cluster/allocation/explain", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("allocation explain must use POST, got %s", r.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"index": "events", "shard": 0, "primary": true, "current_state": "unassigned", "can_allocate": "no", "node_allocation_decisions": []any{map[string]any{"node_name": "node-1", "deciders": []any{map[string]any{"decider": "disk_threshold", "decision": "NO", "explanation": "disk usage exceeds watermark"}}}}})
	})
	mux.HandleFunc("/_cat/recovery", func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode([]map[string]any{}) })
	mux.HandleFunc("/_cluster/settings", func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(map[string]any{}) })
	upstream := httptest.NewServer(mux)
	defer upstream.Close()

	store, err := sqlite.Open(filepath.Join(t.TempDir(), "diagnostics.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	c, err := store.SaveCluster(domain.Cluster{Name: "test", Endpoint: upstream.URL, AuthType: "none"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.SaveInspection(domain.Inspection{ClusterID: c.ID, Status: "completed", FindingCount: 1, Findings: json.RawMessage(`[{"code":"CLUSTER_RED","severity":"critical"}]`)})
	if err != nil {
		t.Fatal(err)
	}

	performanceSamples := &diagnosticPerformanceRepo{rows: []domain.PerformanceSample{{ClusterID: c.ID, NodeID: "node-1", NodeName: "node-1", ObservedAt: time.Now().UTC(), CPUPercent: 92, HeapUsedPercent: 94}}}
	report, err := New(store, store, store, performanceSamples).RunDiagnostics(context.Background(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if report.ClusterID != c.ID || report.Summary.Critical < 2 || report.Summary.Warning < 1 {
		t.Fatalf("unexpected diagnostic report: %+v", report)
	}
	if len(report.CollectionIssues) != 1 || report.CollectionIssues[0].Source != "_cat/indices" {
		t.Fatalf("expected partial collection warning without failing diagnostics: %+v", report.CollectionIssues)
	}
	if len(report.EvidenceGraph.Entities) == 0 || len(report.EvidenceGraph.Edges) == 0 || len(report.EvidenceGraph.Evidence) == 0 {
		t.Fatalf("diagnostic evidence graph was not built: %+v", report.EvidenceGraph)
	}
	coincidentPressure := false
	for _, item := range report.EvidenceGraph.Correlations {
		if item.Kind == "coincident_node_pressure" && !item.Causal {
			coincidentPressure = true
		}
	}
	if !coincidentPressure {
		t.Fatalf("cross-module CPU/heap correlation missing: %+v", report.EvidenceGraph.Correlations)
	}
	rootCauseCorrelation := false
	for _, candidate := range report.RootCauses {
		if candidate.RelationshipType == "temporal_correlation" {
			rootCauseCorrelation = true
			if candidate.Causal || len(candidate.FindingIDs) == 0 || candidate.ConfidenceFactors.TemporalEvidence == 0 {
				t.Fatalf("temporal root-cause candidate must link findings and retain non-causal temporal confidence factors: %+v", candidate)
			}
		}
	}
	if !rootCauseCorrelation || len(report.Recommendations) == 0 {
		t.Fatalf("application service did not rebuild root-cause analysis after performance enrichment: root_causes=%+v recommendations=%+v", report.RootCauses, report.Recommendations)
	}
	if len(report.RootCauseValidations) == 0 {
		t.Fatal("root cause validation history was not attached to the diagnostic report")
	}
	qualityFailed := false
	for _, item := range report.EvidenceGraph.DataQuality {
		if item.Source == "_cat/indices" && item.Status == "failed" {
			qualityFailed = true
		}
	}
	if !qualityFailed {
		t.Fatalf("failed index collection was not represented in graph quality: %+v", report.EvidenceGraph.DataQuality)
	}
	performanceObserved := false
	for _, item := range report.EvidenceGraph.DataQuality {
		if item.Source == "performance_samples" && item.Status == "observed" {
			performanceObserved = true
		}
	}
	if !performanceObserved {
		t.Fatalf("performance sample availability was not represented: %+v", report.EvidenceGraph.DataQuality)
	}
	codes := map[string]bool{}
	for _, f := range report.Findings {
		codes[f.Code] = true
	}
	for _, code := range []string{"CLUSTER_HEALTH_RED", "SHARDS_UNASSIGNED", "JVM_HEAP_PRESSURE", "THREAD_POOL_REJECTIONS", "INSPECTION_HISTORY_CONTEXT"} {
		if !codes[code] {
			t.Errorf("missing diagnostic %s", code)
		}
	}
	for _, finding := range report.Findings {
		if finding.Code == "SHARDS_UNASSIGNED" {
			if !strings.Contains(finding.RootCause, "disk_threshold") {
				t.Fatalf("allocation decider was not correlated: %s", finding.RootCause)
			}
			for _, item := range finding.Evidence {
				if item.Source == "_cluster/allocation/explain" {
					if len(finding.EvidenceRefs) == 0 {
						t.Fatal("finding evidence was not linked to graph evidence")
					}
					foundAllocationExplain := false
					for _, ref := range finding.EvidenceRefs {
						found := false
						for _, graphEvidence := range report.EvidenceGraph.Evidence {
							if graphEvidence.ID == ref {
								found = true
								foundAllocationExplain = foundAllocationExplain || graphEvidence.Source == "_cluster/allocation/explain"
							}
						}
						if !found {
							t.Fatalf("finding references unknown graph evidence %q", ref)
						}
					}
					if !foundAllocationExplain {
						t.Fatal("allocation explain graph evidence was not linked")
					}
					return
				}
			}
			t.Fatal("allocation explain evidence missing from finding")
		}
	}
	t.Fatal("unassigned shard finding missing")
}

func TestKnowledgeBaseCalibrationUsesOnlyExplicitLabeledReviews(t *testing.T) {
	store, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cluster, err := store.SaveCluster(domain.Cluster{Name: "calibration", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		outcome := "confirmed"
		if i == 10 {
			outcome = "rejected"
		}
		if i == 11 {
			outcome = "inconclusive"
		}
		_, err := store.SaveDiagnosticRootCauseReview(domain.DiagnosticRootCauseReview{ClusterID: cluster.ID, RootCauseID: fmt.Sprintf("root:heap:%d", i), Kind: "observed_condition", Outcome: outcome, PredictedConfidence: 0.8, ReviewedAt: time.Now().UTC()})
		if err != nil {
			t.Fatal(err)
		}
	}
	service := New(store, store, store)
	entries, err := service.DiagnosticKnowledgeBase(cluster.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected one knowledge entry: %+v", entries)
	}
	entry := entries[0]
	if entry.ReviewCount != 12 || entry.ConfirmedCount != 10 || entry.RejectedCount != 1 || entry.CalibrationStatus != "measurable" {
		t.Fatalf("unexpected calibration counts: %+v", entry)
	}
	if entry.ObservedConfirmationRate != 10.0/11.0 || len(entry.CalibrationBins) != 1 || entry.CalibrationBins[0].Count != 11 {
		t.Fatalf("inconclusive labels must not enter calibration bins: %+v", entry)
	}
	_, err = store.SaveDiagnosticRootCauseReview(domain.DiagnosticRootCauseReview{ClusterID: cluster.ID, RootCauseID: "root:heap:0", Kind: "observed_condition", Outcome: "rejected", PredictedConfidence: 0.8, ReviewedAt: time.Now().UTC().Add(time.Second)})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := service.DiagnosticKnowledgeBase(cluster.ID)
	if err != nil || len(updated) != 1 || updated[0].ReviewCount != 12 || updated[0].ConfirmedCount != 9 || updated[0].RejectedCount != 2 {
		t.Fatalf("a re-review must replace the prior calibration label, not inflate sample size: %+v, %v", updated, err)
	}
	otherCluster, err := store.SaveCluster(domain.Cluster{Name: "other", Endpoint: "http://127.0.0.1:9201"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.SaveDiagnosticRootCauseReview(domain.DiagnosticRootCauseReview{ClusterID: otherCluster.ID, RootCauseID: "root:other", Kind: "observed_condition", Outcome: "confirmed", PredictedConfidence: 0.6, ReviewedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	global, err := service.DiagnosticKnowledgeBase(0)
	if err != nil || len(global) != 1 || global[0].ReviewCount != 13 || global[0].ConfirmedCount != 10 {
		t.Fatalf("knowledge base should aggregate reviews across clusters: %+v, %v", global, err)
	}
}

func TestInterventionRejectsControlNodesInsideAffectedScope(t *testing.T) {
	store, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cluster, err := store.SaveCluster(domain.Cluster{Name: "controls", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	root := domain.DiagnosticRootCause{ID: "root:cpu", Kind: "observed_condition", Confidence: 0.8, Impact: []domain.DiagnosticImpact{{EntityID: "node:n1", EntityType: "node", EntityName: "data-a"}}}
	raw, _ := json.Marshal(domain.DiagnosticReport{RootCauses: []domain.DiagnosticRootCause{root}})
	if _, err = store.SaveDiagnosticRun(domain.DiagnosticRun{ClusterID: cluster.ID, GeneratedAt: time.Now().UTC(), Report: raw}); err != nil {
		t.Fatal(err)
	}
	service := New(store, store, store)
	_, err = service.RecordDiagnosticIntervention(cluster.ID, domain.DiagnosticIntervention{RootCauseID: root.ID, Title: "Tune", Action: "Change", OccurredAt: time.Now().UTC(), ControlNodeIDs: []string{"data-a"}})
	if err == nil || !strings.Contains(err.Error(), "must not overlap") {
		t.Fatalf("affected node must not be accepted as control: %v", err)
	}
}
