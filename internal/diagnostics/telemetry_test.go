package diagnostics

import (
	"strings"
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

func TestCorrelateTelemetryDetectsGCServiceTimeAndHeapPressure(t *testing.T) {
	start := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	mk := func(id string, at time.Time, gc, oldGC, searchN, searchMS, indexingN, indexingMS int64, heap float64, used int64) domain.DiagnosticEvidence {
		return domain.DiagnosticEvidence{ID: id, Source: "performance_samples", EntityID: "node:data-a", Status: EvidenceObserved, Freshness: "fresh", ObservedAt: at, Values: map[string]any{
			"gc_time_millis": map[string]int64{"young": gc, "old": oldGC}, "gc_count": map[string]int64{"young": gc / 100, "old": oldGC / 100},
			"search_query_total": map[string]int64{"all": searchN}, "search_query_time_millis": map[string]int64{"all": searchMS},
			"indexing_total": map[string]int64{"all": indexingN}, "indexing_time_millis": map[string]int64{"all": indexingMS},
			"heap_percent": heap, "heap_used_bytes": used, "heap_max_bytes": 1000,
		}}
	}
	graph := domain.DiagnosticEvidenceGraph{Evidence: []domain.DiagnosticEvidence{
		mk("a", start, 100, 0, 100, 1000, 100, 1000, 60, 600),
		mk("b", start.Add(time.Minute), 10000, 1000, 110, 1100, 110, 1100, 82, 820),
		mk("c", start.Add(2*time.Minute), 17000, 2000, 120, 3100, 120, 3100, 90, 900),
	}}
	got := correlateTelemetry(graph, 2*time.Minute)
	kinds := map[string]int{}
	for _, item := range got {
		kinds[item.Kind]++
	}
	if kinds["gc_with_request_service_time_degradation"] == 0 {
		t.Fatalf("missing GC/service-time correlation: %#v", got)
	}
	if kinds["allocation_pressure_with_heap_growth"] == 0 {
		t.Fatalf("missing heap-growth/GC correlation: %#v", got)
	}
	if kinds["heap_occupancy_trending_up"] == 0 {
		t.Fatalf("missing heap trend: %#v", got)
	}
	if kinds["heap_occupancy_forecast_high"] == 0 {
		t.Fatalf("missing heap occupancy projection: %#v", got)
	}
	if kinds["old_gc_pressure_at_high_heap"] == 0 {
		t.Fatalf("missing old-generation GC pressure: %#v", got)
	}
	for _, item := range got {
		if item.Causal {
			t.Fatalf("temporal correlation must not claim causality: %#v", item)
		}
	}
}

func TestCorrelateTelemetryRejectsCounterResetAndFindsIndexHotspot(t *testing.T) {
	at := time.Now().UTC()
	graph := domain.DiagnosticEvidenceGraph{Evidence: []domain.DiagnosticEvidence{
		{ID: "p1", Source: "performance_samples", EntityID: "node:n1", Status: EvidenceObserved, Freshness: "fresh", ObservedAt: at, Values: map[string]any{"gc_time_millis": map[string]int64{"old": 500}, "gc_count": map[string]int64{"old": 5}, "search_query_total": map[string]int64{"all": 10}, "search_query_time_millis": map[string]int64{"all": 100}, "indexing_total": map[string]int64{"all": 10}, "indexing_time_millis": map[string]int64{"all": 100}, "heap_percent": 80.0, "heap_used_bytes": 800, "heap_max_bytes": 1000, "cpu_percent": 90.0, "thread_pool_queue": 150}},
		{ID: "p2", Source: "performance_samples", EntityID: "node:n1", Status: EvidenceObserved, Freshness: "fresh", ObservedAt: at.Add(time.Minute), Values: map[string]any{"gc_time_millis": map[string]int64{"old": 10}, "gc_count": map[string]int64{"old": 1}, "search_query_total": map[string]int64{"all": 1}, "search_query_time_millis": map[string]int64{"all": 1}, "indexing_total": map[string]int64{"all": 1}, "indexing_time_millis": map[string]int64{"all": 1}, "heap_percent": 81.0, "heap_used_bytes": 810, "heap_max_bytes": 1000, "cpu_percent": 90.0, "thread_pool_queue": 150}},
		{ID: "placement", Source: "_cat/shards/index_node_summary", EntityID: "index:logs", Status: EvidenceObserved, Freshness: "fresh", ObservedAt: at, Values: map[string]any{"index": "logs", "node": "n1", "assigned_shards": 12}},
	}}
	got := correlateTelemetry(graph, 2*time.Minute)
	for _, item := range got {
		if strings.HasPrefix(item.Kind, "gc_with_") {
			t.Fatalf("counter reset should suppress interval correlation: %#v", item)
		}
	}
	found := false
	for _, item := range got {
		if item.Kind == "index_shard_concentration_with_node_pressure" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected index/node hotspot candidate, got %#v", got)
	}
}
