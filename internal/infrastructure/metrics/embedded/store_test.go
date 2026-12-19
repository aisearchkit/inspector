package embedded

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

func performanceSample(clusterID int64, nodeID string, at time.Time) domain.PerformanceSample {
	return domain.PerformanceSample{
		ClusterID: clusterID, NodeID: nodeID, NodeName: "data-" + nodeID,
		ObservedAt: at.UTC(), CPUPercent: 73, HeapUsedPercent: 68,
		HeapUsedBytes: 680, HeapMaxBytes: 1000,
		GCCount: map[string]int64{"young": 12}, GCTimeMillis: map[string]int64{"young": 345},
		SearchQueryTotal: map[string]int64{"all": 100}, SearchQueryTimeMillis: map[string]int64{"all": 250}, IndexingTotal: map[string]int64{"all": 50}, IndexingTimeMillis: map[string]int64{"all": 125},
		ThreadPoolQueue: map[string]int64{"write": 3}, ThreadPoolActive: map[string]int64{"write": 2},
		ThreadPoolRejected: map[string]int64{"write": 9},
		FSReadOperations:   10, FSReadBytes: 2048, FSWriteOperations: 4, FSWriteBytes: 1024, FSAvailableBytes: 5000,
		FSIOAvailable: true, FSAvailable: true,
	}
}

// TestStoreProcessRestartHelper is invoked in a separate test process by
// TestStoreRecoversDataAcrossProcessRestart. This verifies recovery after the
// original process has exited, not merely after closing and reopening a Store.
func TestStoreProcessRestartHelper(t *testing.T) {
	mode := os.Getenv("INSPECT_STORAGE_HELPER_MODE")
	if mode == "" {
		return
	}
	path := os.Getenv("INSPECT_STORAGE_HELPER_PATH")
	observedMillis, err := strconv.ParseInt(os.Getenv("INSPECT_STORAGE_HELPER_TIME"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	observed := time.UnixMilli(observedMillis).UTC()
	store, err := Open(path, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	switch mode {
	case "write":
		if err = store.SavePerformanceSamples([]domain.PerformanceSample{performanceSample(71, "restart-node", observed)}); err != nil {
			t.Fatal(err)
		}
	case "read":
		rows, readErr := store.ListPerformanceSamples(71, observed.Add(-time.Minute))
		if readErr != nil {
			t.Fatal(readErr)
		}
		if len(rows) != 1 || rows[0].NodeID != "restart-node" || rows[0].CPUPercent != 73 {
			t.Fatalf("data wasn't recovered by a fresh process: %+v", rows)
		}
	default:
		t.Fatalf("unknown helper mode %q", mode)
	}
}

func TestStoreRecoversDataAcrossProcessRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics")
	observed := time.Now().UTC().Truncate(time.Millisecond).Add(-10 * time.Second)
	for _, mode := range []string{"write", "read"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestStoreProcessRestartHelper$")
		cmd.Env = append(os.Environ(),
			"INSPECT_STORAGE_HELPER_MODE="+mode,
			"INSPECT_STORAGE_HELPER_PATH="+path,
			"INSPECT_STORAGE_HELPER_TIME="+strconv.FormatInt(observed.UnixMilli(), 10),
		)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("storage helper process (%s) failed: %v\n%s", mode, err, output)
		}
	}
}

func TestStoreHotBufferAndPersistentRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics")
	observed := time.Now().UTC().Truncate(time.Millisecond).Add(-10 * time.Second)
	store, err := Open(path, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.SavePerformanceSamples([]domain.PerformanceSample{performanceSample(7, "node-1", observed)}); err != nil {
		t.Fatal(err)
	}
	// The hot cache makes the newest sample immediately visible, before the
	// embedded TSDB's asynchronous flush makes it searchable.
	hot, err := store.ListPerformanceSamples(7, observed.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(hot) != 1 || hot[0].CPUPercent != 73 {
		t.Fatalf("unexpected hot-cache result: %+v", hot)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}

	// A new Store has an empty in-memory tier and must recover the same sample
	// from VictoriaMetrics on disk.
	reopened, err := Open(path, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	rows, err := reopened.ListPerformanceSamples(7, observed.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected one persisted sample after restart, got %d: %+v", len(rows), rows)
	}
	got := rows[0]
	if got.NodeID != "node-1" || got.NodeName != "data-node-1" || got.CPUPercent != 73 || got.HeapUsedBytes != 680 || got.GCCount["young"] != 12 || got.GCTimeMillis["young"] != 345 || got.SearchQueryTotal["all"] != 100 || got.SearchQueryTimeMillis["all"] != 250 || got.IndexingTotal["all"] != 50 || got.IndexingTimeMillis["all"] != 125 || got.ThreadPoolRejected["write"] != 9 || got.FSReadBytes != 2048 || got.FSAvailableBytes != 5000 {
		t.Fatalf("embedded TSDB round trip mismatch: %+v", got)
	}
}

func TestStoreSeparatesClustersAndMergesHotSamples(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "metrics"), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	observed := time.Now().UTC().Truncate(time.Millisecond)
	if err = store.SavePerformanceSamples([]domain.PerformanceSample{
		performanceSample(1, "node-a", observed),
		performanceSample(2, "node-b", observed),
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := store.ListPerformanceSamples(1, observed.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ClusterID != 1 || rows[0].NodeID != "node-a" {
		t.Fatalf("cluster filter leaked another cluster: %+v", rows)
	}
}

func TestStoreRejectsSamplesOutsideRetention(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "metrics"), 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	old := time.Now().UTC().Add(-10 * time.Minute)
	if err = store.SavePerformanceSamples([]domain.PerformanceSample{performanceSample(9, "old-node", old)}); err == nil {
		t.Fatal("expected TSDB to reject a sample older than its configured retention")
	}
	rows, err := store.ListPerformanceSamples(9, old.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("expired sample leaked into query: %+v", rows)
	}
}

func TestStoreRejectsConcurrentOpenOfSameRoot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics")
	first, err := Open(path, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if second, openErr := Open(path, time.Hour); openErr == nil {
		_ = second.Close()
		_ = first.Close()
		t.Fatal("expected a second store to be rejected while the root is locked")
	} else if !strings.Contains(openErr.Error(), "already in use") {
		_ = first.Close()
		t.Fatalf("unexpected second-open error: %v", openErr)
	}
	if err = first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(path, time.Hour)
	if err != nil {
		t.Fatalf("store root wasn't unlocked after close: %v", err)
	}
	if err = second.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestStoreCloseIsIdempotent(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "metrics"), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	if err = store.Close(); err != nil {
		t.Fatalf("second close should be harmless: %v", err)
	}
	if err = store.SavePerformanceSamples([]domain.PerformanceSample{performanceSample(1, "node", time.Now())}); err == nil {
		t.Fatal("expected write to closed store to fail")
	}
}

func TestStoreUsesHotTierForCoveredShortWindow(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "metrics"), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	start := time.Now().UTC().Add(-5 * time.Minute).Truncate(time.Second)
	samples := make([]domain.PerformanceSample, 0, 31)
	for i := 0; i <= 30; i++ {
		samples = append(samples, performanceSample(12, "hot-node", start.Add(time.Duration(i)*10*time.Second)))
	}
	if err = store.SavePerformanceSamples(samples); err != nil {
		t.Fatal(err)
	}
	// A four-minute query is fully covered by memory, so the storage query
	// boundary falls before the requested range and no bucket is opened.
	now := time.Now()
	if !store.hotWindowCovers(12, now.Add(-5*time.Minute), now) {
		t.Fatal("expected five-minute hot window to be complete")
	}
	rows, queryErr := store.ListPerformanceSamples(12, now.Add(-4*time.Minute))
	if queryErr != nil {
		t.Fatal(queryErr)
	}
	if len(rows) == 0 || rows[len(rows)-1].NodeID != "hot-node" {
		t.Fatalf("short-window query did not use the hot tier: %+v", rows)
	}
}

func TestStoreBackgroundFlushMakesHistoricalDataQueryable(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "metrics"), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now().UTC().Truncate(time.Second)
	samples := []domain.PerformanceSample{performanceSample(11, "flush-node", now.Add(-10*time.Minute))}
	for i := 0; i <= 30; i++ {
		samples = append(samples, performanceSample(11, "flush-node", now.Add(-5*time.Minute+time.Duration(i)*10*time.Second)))
	}
	if err = store.SavePerformanceSamples(samples); err != nil {
		t.Fatal(err)
	}
	// VictoriaMetrics' normal background flush interval is five seconds. Do
	// not call DebugFlush: production must use the supported background path.
	time.Sleep(7 * time.Second)
	rows, err := store.ListPerformanceSamples(11, now.Add(-30*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) < 30 {
		t.Fatalf("background-flushed history is incomplete: got %d samples", len(rows))
	}
	foundOlder := false
	for _, row := range rows {
		if row.ObservedAt.Before(now.Add(-9 * time.Minute)) {
			foundOlder = true
		}
	}
	if !foundOlder {
		t.Fatalf("long-window query did not read older samples from the TSDB: %+v", rows)
	}
}

func TestStoreClampsRetentionToSupportedRange(t *testing.T) {
	short, err := Open(filepath.Join(t.TempDir(), "short"), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if got := short.PerformanceRetention(); got != 5*time.Minute {
		t.Fatalf("minimum retention=%s, want 5m", got)
	}
	if err = short.Close(); err != nil {
		t.Fatal(err)
	}
	long, err := Open(filepath.Join(t.TempDir(), "long"), 8*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer long.Close()
	if got := long.PerformanceRetention(); got != 6*time.Hour {
		t.Fatalf("maximum retention=%s, want 6h", got)
	}
}

func TestStoreRetentionDeletesExpiredBuckets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics")
	now := time.Now().UTC().Truncate(time.Second)
	store, err := Open(path, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	old := performanceSample(15, "retention-node", now.Add(-42*time.Minute))
	old.CPUPercent = 12
	if err = store.SavePerformanceSamples([]domain.PerformanceSample{old}); err != nil {
		t.Fatal(err)
	}
	oldBucketPath := store.bucketPath(bucketID(old.ObservedAt))
	if _, err = os.Stat(oldBucketPath); err != nil {
		t.Fatalf("old bucket wasn't created: %v", err)
	}
	current := performanceSample(15, "retention-node", now)
	current.CPUPercent = 73
	if err = store.SavePerformanceSamples([]domain.PerformanceSample{current}); err != nil {
		t.Fatal(err)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = Open(path, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err = os.Stat(oldBucketPath); !os.IsNotExist(err) {
		t.Fatalf("expired thirty-minute bucket wasn't physically removed: stat err=%v", err)
	}
	rows, err := store.ListPerformanceSamples(15, now.Add(-20*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].CPUPercent != 73 {
		t.Fatalf("expired bucket data leaked into query: %+v", rows)
	}
}

func TestStoreRejectsSamplesWithoutSupportedMetrics(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "metrics"), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	sample := domain.PerformanceSample{ClusterID: 21, NodeID: "empty-node", NodeName: "empty-node", ObservedAt: time.Now().UTC(), CPUPercent: -1, HeapUsedPercent: -1, HeapUsedBytes: -1, HeapMaxBytes: -1, FSReadOperations: -1, FSReadBytes: -1, FSWriteOperations: -1, FSWriteBytes: -1, FSAvailableBytes: -1}
	if err = store.SavePerformanceSamples([]domain.PerformanceSample{sample}); err == nil {
		t.Fatal("expected unsupported empty sample to be rejected")
	}
	rows, err := store.ListPerformanceSamples(21, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("empty sample was retained: %+v", rows)
	}
}

func TestSixHourRetentionReadsSamplesAcrossHistoricalBuckets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics-six-hours")
	now := time.Now().UTC().Truncate(time.Second)
	store, err := Open(path, 6*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	old := performanceSample(21, "six-hour-node", now.Add(-5*time.Hour))
	old.CPUPercent = 31
	current := performanceSample(21, "six-hour-node", now)
	current.CPUPercent = 72
	if err := store.SavePerformanceSamples([]domain.PerformanceSample{old, current}); err != nil {
		t.Fatal(err)
	}
	rows, err := store.ListPerformanceSamples(21, now.Add(-6*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("six-hour query returned %d samples, want 2: %+v", len(rows), rows)
	}
	foundOld, foundCurrent := false, false
	for _, row := range rows {
		foundOld = foundOld || row.CPUPercent == 31
		foundCurrent = foundCurrent || row.CPUPercent == 72
	}
	if !foundOld || !foundCurrent {
		t.Fatalf("six-hour query lost bucket samples: %+v", rows)
	}
}

func TestStoreHotTierDoesNotRetainHistoricalBackfill(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "metrics"), 6*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now().UTC().Truncate(time.Second)
	old := performanceSample(31, "backfill-node", now.Add(-time.Hour))
	recent := performanceSample(31, "backfill-node", now.Add(-time.Minute))
	if err = store.SavePerformanceSamples([]domain.PerformanceSample{old, recent}); err != nil {
		t.Fatal(err)
	}
	if len(store.hot) != 1 {
		t.Fatalf("hot tier retained %d samples after historical backfill; want only the recent sample", len(store.hot))
	}
	if store.hot[0].ObservedAt != recent.ObservedAt {
		t.Fatalf("hot tier retained wrong sample: got %s want %s", store.hot[0].ObservedAt, recent.ObservedAt)
	}
}

func TestStoreReadsLegacyFiveMinuteBucketsAfterLayoutUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics")
	observed := time.Now().UTC().Truncate(time.Second).Add(-10 * time.Minute)
	sample := performanceSample(41, "legacy-node", observed)
	legacyPath := filepath.Join(path, "bucket-"+strconv.FormatInt(legacyBucketID(observed), 10))
	legacy, err := openVMStorage(legacyPath, 6*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err = writeRows(legacy, sampleRows([]domain.PerformanceSample{sample})); err != nil {
		t.Fatal(err)
	}
	if err = closeVMStorage(legacy); err != nil {
		t.Fatal(err)
	}

	store, err := Open(path, 6*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	rows, err := store.ListPerformanceSamples(41, observed.Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].NodeID != "legacy-node" || rows[0].CPUPercent != sample.CPUPercent {
		t.Fatalf("legacy five-minute data wasn't visible after upgrade: %+v", rows)
	}
}

func TestStorePrunesExpiredLegacyFiveMinuteBuckets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics")
	old := time.Now().UTC().Add(-time.Hour)
	legacyPath := filepath.Join(path, "bucket-"+strconv.FormatInt(legacyBucketID(old), 10))
	legacy, err := openVMStorage(legacyPath, 6*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err = closeVMStorage(legacy); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err = os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("expired legacy bucket wasn't removed: stat err=%v", err)
	}
}
