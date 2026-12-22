package embedded

import (
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

func TestBuildPerformanceRollupsPreservesCoverageGapsAndCounterResets(t *testing.T) {
	start := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	rows := []domain.PerformanceSample{
		{ClusterID: 7, NodeID: "node-a", NodeName: "data-a", ObservedAt: start, CPUPercent: 10, HeapUsedPercent: 40, HeapUsedBytes: 400, HeapMaxBytes: 1000, GCCount: map[string]int64{"young": 100}, ThreadPoolRejected: map[string]int64{"write": 100}, FSIOAvailable: true, FSReadBytes: 1000},
		{ClusterID: 7, NodeID: "node-a", NodeName: "data-a", ObservedAt: start.Add(10 * time.Second), CPUPercent: 20, HeapUsedPercent: 50, HeapUsedBytes: 500, HeapMaxBytes: 1000, GCCount: map[string]int64{"young": 110}, ThreadPoolRejected: map[string]int64{"write": 110}, FSIOAvailable: true, FSReadBytes: 1100},
		// Missing one expected sample is a coverage gap, not a counter reset.
		{ClusterID: 7, NodeID: "node-a", NodeName: "data-a", ObservedAt: start.Add(30 * time.Second), CPUPercent: 30, HeapUsedPercent: 60, HeapUsedBytes: 600, HeapMaxBytes: 1000, GCCount: map[string]int64{"young": 5}, ThreadPoolRejected: map[string]int64{"write": 5}, FSIOAvailable: true, FSReadBytes: 50},
		{ClusterID: 7, NodeID: "node-a", NodeName: "data-a", ObservedAt: start.Add(40 * time.Second), CPUPercent: 40, HeapUsedPercent: 70, HeapUsedBytes: 700, HeapMaxBytes: 1000, GCCount: map[string]int64{"young": 15}, ThreadPoolRejected: map[string]int64{"write": 15}, FSIOAvailable: true, FSReadBytes: 150},
	}
	rollups, err := BuildPerformanceRollups(rows, time.Minute, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(rollups) != 1 {
		t.Fatalf("got %d rollups", len(rollups))
	}
	got := rollups[0]
	if got.ResolutionLabel != "1m" || got.ExpectedSamples != 6 || got.ObservedSamples != 4 || got.MissingSamples != 2 || got.GapCount != 1 || got.Complete || got.CoveragePercent < 66.6 || got.CoveragePercent > 66.7 {
		t.Fatalf("incorrect coverage semantics: %+v", got)
	}
	if got.CPUPercent.Count != 4 || got.CPUPercent.Min != 10 || got.CPUPercent.Max != 40 || got.CPUPercent.Avg != 25 {
		t.Fatalf("incorrect CPU aggregate: %+v", got.CPUPercent)
	}
	gc := got.Counters["gc_count.young"]
	if !gc.Available || gc.First != 100 || gc.Last != 15 || gc.ResetCount != 1 || gc.Delta != 20 || gc.ObservedPair != 3 {
		t.Fatalf("counter reset/delta semantics incorrect: %+v", gc)
	}
	fs := got.Counters["fs_read_bytes"]
	if fs.ResetCount != 1 || fs.Delta != 200 {
		t.Fatalf("scalar counter reset semantics incorrect: %+v", fs)
	}
}

func TestBuildPerformanceRollupsAreReplayDeterministicAndUseFiveMinuteTier(t *testing.T) {
	start := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	rows := make([]domain.PerformanceSample, 30)
	for i := range rows {
		rows[i] = domain.PerformanceSample{ClusterID: 8, NodeID: "node-b", NodeName: "data-b", ObservedAt: start.Add(time.Duration(i) * 10 * time.Second), CPUPercent: float64(i), HeapUsedPercent: -1, HeapUsedBytes: -1, HeapMaxBytes: -1}
	}
	first, err := BuildPerformanceRollups(rows, 5*time.Minute, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	replay, err := BuildPerformanceRollups(rows, 5*time.Minute, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || len(replay) != 1 || first[0].ResolutionLabel != "5m" || !first[0].Complete || first[0].CoveragePercent != 100 || first[0].CPUPercent.Avg != replay[0].CPUPercent.Avg || first[0].CPUPercent.Min != 0 || first[0].CPUPercent.Max != 29 {
		t.Fatalf("five-minute rollup/replay mismatch: first=%+v replay=%+v", first, replay)
	}
	if _, err = BuildPerformanceRollups(rows, 15*time.Minute, 10*time.Second); err == nil {
		t.Fatal("unsupported rollup tier accepted")
	}
}

func TestBuildPerformanceRollupsTreatMissingCountersAsGaps(t *testing.T) {
	start := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	rows := []domain.PerformanceSample{
		{ClusterID: 9, NodeID: "node-c", ObservedAt: start, CPUPercent: 1, GCCount: map[string]int64{"young": 10}},
		{ClusterID: 9, NodeID: "node-c", ObservedAt: start.Add(10 * time.Second), CPUPercent: 2, GCCount: map[string]int64{}},
		{ClusterID: 9, NodeID: "node-c", ObservedAt: start.Add(20 * time.Second), CPUPercent: 3, GCCount: map[string]int64{"young": 30}},
	}
	got, err := BuildPerformanceRollups(rows, time.Minute, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	counter := got[0].Counters["gc_count.young"]
	if counter.ResetCount != 0 || counter.ObservedPair != 0 || counter.Delta != 0 || counter.First != 10 || counter.Last != 30 {
		t.Fatalf("missing counter observation was treated as a reset or bridged delta: %+v", counter)
	}
}
