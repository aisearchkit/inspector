package performance

import (
	"math"
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
	_ "github.com/aisearchkit/inspector/internal/engines/compat"
	_ "github.com/aisearchkit/inspector/internal/engines/easysearch"
	_ "github.com/aisearchkit/inspector/internal/engines/elasticsearch"
	_ "github.com/aisearchkit/inspector/internal/engines/opensearch"
)

type sampleRepo struct{ rows []domain.PerformanceSample }

func (r *sampleRepo) SavePerformanceSamples(v []domain.PerformanceSample) error {
	r.rows = append(r.rows, v...)
	return nil
}
func (r *sampleRepo) ListPerformanceSamples(_ int64, since time.Time) ([]domain.PerformanceSample, error) {
	out := []domain.PerformanceSample{}
	for _, v := range r.rows {
		if !v.ObservedAt.Before(since) {
			out = append(out, v)
		}
	}
	return out, nil
}

type clusterRepo struct{}

func (clusterRepo) ListClusters() ([]domain.Cluster, error)            { return nil, nil }
func (clusterRepo) GetCluster(int64) (domain.Cluster, error)           { return domain.Cluster{}, nil }
func (clusterRepo) SaveCluster(domain.Cluster) (domain.Cluster, error) { return domain.Cluster{}, nil }
func (clusterRepo) DeleteCluster(int64) error                          { return nil }

func TestRejectedRateUsesCounterDeltaAndElapsedTime(t *testing.T) {
	now := time.Now().UTC()
	repo := &sampleRepo{rows: []domain.PerformanceSample{
		{ClusterID: 1, NodeID: "node-a", NodeName: "data-1", ObservedAt: now.Add(-20 * time.Second), ThreadPoolRejected: map[string]int64{"write": 100, "search": 20}},
		{ClusterID: 1, NodeID: "node-a", NodeName: "data-1", ObservedAt: now, ThreadPoolRejected: map[string]int64{"write": 140, "search": 30}},
	}}
	result, err := New(clusterRepo{}, repo).Query(1, "5m")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Trends) != 1 {
		t.Fatalf("got %d node trends", len(result.Trends))
	}
	trend := result.Trends[0]
	if trend.RejectedDelta != 50 {
		t.Fatalf("rejected delta=%d, want 50", trend.RejectedDelta)
	}
	if trend.RejectedPerSecond < 2.49 || trend.RejectedPerSecond > 2.51 {
		t.Fatalf("rate=%f, want 2.5/s", trend.RejectedPerSecond)
	}
}

func TestRejectedCounterResetSuppressesRate(t *testing.T) {
	now := time.Now().UTC()
	repo := &sampleRepo{rows: []domain.PerformanceSample{
		{ClusterID: 1, NodeID: "node-a", ObservedAt: now.Add(-30 * time.Second), ThreadPoolRejected: map[string]int64{"write": 500}},
		{ClusterID: 1, NodeID: "node-a", ObservedAt: now, ThreadPoolRejected: map[string]int64{"write": 3}},
	}}
	result, err := New(clusterRepo{}, repo).Query(1, "5m")
	if err != nil {
		t.Fatal(err)
	}
	trend := result.Trends[0]
	if !trend.CounterReset {
		t.Fatal("expected counter reset")
	}
	if trend.RejectedPerSecond != 0 || trend.RejectedDelta != 0 {
		t.Fatalf("reset generated false rate: %+v", trend)
	}
}

func TestMissingPoolCounterIsNotTreatedAsZero(t *testing.T) {
	previous := map[string]int64{"write": 10, "search": 5}
	current := map[string]int64{"write": 15}
	delta, reset := delta(previous, current)
	if !reset || delta != 5 {
		t.Fatalf("delta=%d reset=%v", delta, reset)
	}
}

func TestSupportedRanges(t *testing.T) {
	for _, name := range []string{"5m", "15m", "30m", "60m", "2h", "6h"} {
		if _, err := rangeDuration(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := rangeDuration("30d"); err == nil {
		t.Fatal("unsupported range accepted")
	}
}

func TestDownsamplePreservesRangeEndpoints(t *testing.T) {
	rows := make([]domain.PerformanceSample, 1000)
	for i := range rows {
		rows[i].CPUPercent = float64(i)
	}
	got := downsample(rows, 100)
	if len(got) != 100 {
		t.Fatalf("got %d samples", len(got))
	}
	if got[0].CPUPercent != 0 || got[len(got)-1].CPUPercent != 999 {
		t.Fatalf("range endpoints lost: %v %v", got[0], got[len(got)-1])
	}
}

func TestRejectedCounterResetInsideWindowSuppressesRate(t *testing.T) {
	now := time.Now().UTC()
	repo := &sampleRepo{rows: []domain.PerformanceSample{
		{ClusterID: 1, NodeID: "node-a", ObservedAt: now.Add(-30 * time.Second), ThreadPoolRejected: map[string]int64{"write": 100}},
		{ClusterID: 1, NodeID: "node-a", ObservedAt: now.Add(-15 * time.Second), ThreadPoolRejected: map[string]int64{"write": 2}},
		{ClusterID: 1, NodeID: "node-a", ObservedAt: now, ThreadPoolRejected: map[string]int64{"write": 50}},
	}}
	result, err := New(clusterRepo{}, repo).Query(1, "5m")
	if err != nil {
		t.Fatal(err)
	}
	trend := result.Trends[0]
	if !trend.CounterReset || trend.RejectedDelta != 0 || trend.RejectedPerSecond != 0 {
		t.Fatalf("intermediate counter reset produced a false rate: %+v", trend)
	}
}

func TestMissingFilesystemCountersDoNotCreateArtificialDeltas(t *testing.T) {
	now := time.Now().UTC()
	repo := &sampleRepo{rows: []domain.PerformanceSample{
		{ClusterID: 1, NodeID: "node-a", ObservedAt: now.Add(-20 * time.Second), FSReadBytes: -1, FSWriteBytes: -1},
		{ClusterID: 1, NodeID: "node-a", ObservedAt: now.Add(-10 * time.Second), FSReadBytes: 100, FSWriteBytes: 50},
		{ClusterID: 1, NodeID: "node-a", ObservedAt: now, FSReadBytes: 130, FSWriteBytes: 70},
	}}
	result, err := New(clusterRepo{}, repo).Query(1, "5m")
	if err != nil {
		t.Fatal(err)
	}
	trend := result.Trends[0]
	if trend.FSReadBytesDelta != 30 || trend.FSWriteBytesDelta != 20 {
		t.Fatalf("missing filesystem counters produced false deltas: %+v", trend)
	}
}

func TestQueryReportsMissingTelemetryAsUnavailable(t *testing.T) {
	now := time.Now().UTC()
	repo := &sampleRepo{rows: []domain.PerformanceSample{{
		ClusterID: 1, NodeID: "node-a", NodeName: "data-1", ObservedAt: now,
		CPUPercent: -1, HeapUsedPercent: -1, HeapUsedBytes: -1, HeapMaxBytes: -1,
		FSReadOperations: -1, FSReadBytes: -1, FSWriteOperations: -1, FSWriteBytes: -1, FSAvailableBytes: -1,
	}}}
	result, err := New(clusterRepo{}, repo).Query(1, "5m")
	if err != nil {
		t.Fatal(err)
	}
	trend := result.Trends[0]
	if trend.GCAvailable || trend.ThreadPoolAvailable || trend.FSIOAvailable || trend.Samples[0].CPUPercent != -1 || trend.Samples[0].HeapUsedPercent != -1 {
		t.Fatalf("missing telemetry was reported as available: %+v", trend)
	}
}

func TestMissingThreadPoolCountersAreGapsNotCounterResets(t *testing.T) {
	now := time.Now().UTC()
	repo := &sampleRepo{rows: []domain.PerformanceSample{
		{ClusterID: 1, NodeID: "node-a", ObservedAt: now.Add(-20 * time.Second), ThreadPoolRejected: map[string]int64{"write": 100, "search": 40}},
		{ClusterID: 1, NodeID: "node-a", ObservedAt: now.Add(-10 * time.Second), ThreadPoolRejected: map[string]int64{"write": 110}},
		{ClusterID: 1, NodeID: "node-a", ObservedAt: now, ThreadPoolRejected: map[string]int64{"write": 120}},
	}}
	result, err := New(clusterRepo{}, repo).Query(1, "5m")
	if err != nil {
		t.Fatal(err)
	}
	trend := result.Trends[0]
	if trend.CounterReset || trend.RejectedDelta != 20 {
		t.Fatalf("missing pool telemetry was misclassified as a reset: %+v", trend)
	}
}

func TestQueryDerivesSearchAndIndexingAverageLatencyFromCounterDeltas(t *testing.T) {
	now := time.Now().UTC()
	repo := &sampleRepo{rows: []domain.PerformanceSample{
		{ClusterID: 1, NodeID: "n1", NodeName: "data-1", ObservedAt: now.Add(-20 * time.Second), SearchQueryTotal: map[string]int64{"all": 100}, SearchQueryTimeMillis: map[string]int64{"all": 500}, IndexingTotal: map[string]int64{"all": 50}, IndexingTimeMillis: map[string]int64{"all": 250}},
		{ClusterID: 1, NodeID: "n1", NodeName: "data-1", ObservedAt: now, SearchQueryTotal: map[string]int64{"all": 200}, SearchQueryTimeMillis: map[string]int64{"all": 900}, IndexingTotal: map[string]int64{"all": 150}, IndexingTimeMillis: map[string]int64{"all": 650}},
	}}
	result, err := New(clusterRepo{}, repo).Query(1, "5m")
	if err != nil {
		t.Fatal(err)
	}
	trend := result.Trends[0]
	if trend.SearchQueryCountDelta != 100 || trend.SearchAvgLatencyMillis != 4 || trend.IndexingCountDelta != 100 || trend.IndexingAvgLatencyMillis != 4 {
		t.Fatalf("unexpected derived operation latency: %+v", trend)
	}
}

func TestPerformanceFindingsExposeStableMessageCodesAndParameters(t *testing.T) {
	now := time.Now().UTC()
	repo := &sampleRepo{rows: []domain.PerformanceSample{
		{ClusterID: 1, NodeID: "node-a", NodeName: "data-a", ObservedAt: now.Add(-20 * time.Second), CPUPercent: 40},
		{ClusterID: 1, NodeID: "node-a", NodeName: "data-a", ObservedAt: now, CPUPercent: 96},
	}}
	result, err := New(clusterRepo{}, repo).Query(1, "5m")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Findings) == 0 {
		t.Fatal("expected CPU performance finding")
	}
	finding := result.Findings[0]
	if finding.MessageCode != finding.Code {
		t.Fatalf("message code %q does not match stable rule code %q", finding.MessageCode, finding.Code)
	}
	if finding.MessageParams["node"] != "data-a" || finding.MessageParams["cpu_percent"] != float64(96) {
		t.Fatalf("missing structured parameters: %+v", finding.MessageParams)
	}
}

func TestPerformanceTrendComparesNodeGaugesAndRanksThreadPoolHotspots(t *testing.T) {
	now := time.Now().UTC()
	repo := &sampleRepo{rows: []domain.PerformanceSample{
		{ClusterID: 1, NodeID: "node-a", NodeName: "data-1", ObservedAt: now.Add(-20 * time.Second), CPUPercent: 30, HeapUsedPercent: 50, ThreadPoolQueue: map[string]int64{"search": 2, "write": 5}, ThreadPoolActive: map[string]int64{"search": 2, "write": 1}, ThreadPoolRejected: map[string]int64{"search": 10, "write": 2}},
		{ClusterID: 1, NodeID: "node-a", NodeName: "data-1", ObservedAt: now.Add(-10 * time.Second), CPUPercent: 45, HeapUsedPercent: 55, ThreadPoolQueue: map[string]int64{"search": 8, "write": 10}, ThreadPoolActive: map[string]int64{"search": 4, "write": 2}, ThreadPoolRejected: map[string]int64{"search": 15, "write": 3}},
		{ClusterID: 1, NodeID: "node-a", NodeName: "data-1", ObservedAt: now, CPUPercent: 70, HeapUsedPercent: 65, ThreadPoolQueue: map[string]int64{"search": 60, "write": 12}, ThreadPoolActive: map[string]int64{"search": 8, "write": 3}, ThreadPoolRejected: map[string]int64{"search": 40, "write": 4}},
	}}
	result, err := New(clusterRepo{}, repo).Query(1, "5m")
	if err != nil {
		t.Fatal(err)
	}
	trend := result.Trends[0]
	if !trend.CPUAvailable || !trend.HeapAvailable || trend.CPUAveragePercent != (30+45+70)/3.0 || trend.CPUPeakPercent != 70 || trend.CPUChangePP != 40 {
		t.Fatalf("unexpected CPU trend summary: %+v", trend)
	}
	if trend.HeapAveragePercent != (50+55+65)/3.0 || trend.HeapPeakPercent != 65 || trend.HeapChangePP != 15 {
		t.Fatalf("unexpected heap trend summary: %+v", trend)
	}
	if trend.ObservedSamples != 3 || trend.ExpectedSamples != 31 || math.Abs(trend.SampleCoveragePercent-(3.0/31.0*100)) > 0.001 || trend.GapCount != 0 {
		t.Fatalf("unexpected sample coverage: %+v", trend)
	}
	if len(trend.ThreadPools) != 2 || trend.ThreadPools[0].Name != "search" || trend.ThreadPools[0].Queue != 60 || trend.ThreadPools[0].RejectedDelta != 30 {
		t.Fatalf("thread-pool hotspots were not ranked: %+v", trend.ThreadPools)
	}
	found := false
	for _, finding := range result.Findings {
		if finding.Code == "PERFORMANCE_THREAD_POOL_HOTSPOT" && finding.MessageParams["pool"] == "search" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected search-pool hotspot finding: %+v", result.Findings)
	}
}

func TestThreadPoolCounterResetIsIsolatedToItsPool(t *testing.T) {
	now := time.Now().UTC()
	samples := []domain.PerformanceSample{
		{ObservedAt: now.Add(-10 * time.Second), ThreadPoolRejected: map[string]int64{"search": 100, "write": 10}},
		{ObservedAt: now, ThreadPoolRejected: map[string]int64{"search": 2, "write": 15}},
	}
	pools := buildThreadPoolTrends(samples)
	if len(pools) != 2 {
		t.Fatalf("got %d pools", len(pools))
	}
	byName := map[string]domain.PerformanceThreadPoolTrend{}
	for _, pool := range pools {
		byName[pool.Name] = pool
	}
	if !byName["search"].CounterReset || byName["search"].RejectedPerSecond != 0 {
		t.Fatalf("search reset not isolated: %+v", byName["search"])
	}
	if byName["write"].CounterReset || !byName["write"].RejectedAvailable || byName["write"].RejectedDelta != 5 || byName["write"].RejectedPerSecond <= 0 {
		t.Fatalf("write counter lost due to unrelated reset: %+v", byName["write"])
	}
}

func TestPerformanceCoverageReportsGapsWithoutInventingSamples(t *testing.T) {
	now := time.Now().UTC()
	repo := &sampleRepo{rows: []domain.PerformanceSample{
		{ClusterID: 1, NodeID: "node-a", NodeName: "data-1", ObservedAt: now.Add(-40 * time.Second), CPUPercent: 20},
		{ClusterID: 1, NodeID: "node-a", NodeName: "data-1", ObservedAt: now.Add(-10 * time.Second), CPUPercent: 30},
	}}
	result, err := New(clusterRepo{}, repo).Query(1, "5m")
	if err != nil {
		t.Fatal(err)
	}
	trend := result.Trends[0]
	if trend.ObservedSamples != 2 || trend.ExpectedSamples != 31 || math.Abs(trend.SampleCoveragePercent-(2.0/31.0*100)) > 0.001 || trend.GapCount != 1 {
		t.Fatalf("unexpected sparse coverage: %+v", trend)
	}
}

func TestThreadPoolMissingLatestGaugeIsUnavailableNotZero(t *testing.T) {
	now := time.Now().UTC()
	pools := buildThreadPoolTrends([]domain.PerformanceSample{
		{ObservedAt: now.Add(-10 * time.Second), ThreadPoolQueue: map[string]int64{"search": 8}, ThreadPoolActive: map[string]int64{"search": 4}, ThreadPoolRejected: map[string]int64{"search": 10}},
		{ObservedAt: now, ThreadPoolQueue: map[string]int64{}, ThreadPoolActive: map[string]int64{}, ThreadPoolRejected: map[string]int64{}},
	})
	if len(pools) != 1 {
		t.Fatalf("got %d pools", len(pools))
	}
	if pools[0].QueueAvailable || pools[0].ActiveAvailable || pools[0].RejectedAvailable {
		t.Fatalf("missing latest pool telemetry was presented as zero: %+v", pools[0])
	}
}
