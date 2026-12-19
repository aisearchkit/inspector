package embedded

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

// TestSixHourScaleBenchmark is an opt-in, reproducible storage benchmark. It
// uses synthetic node telemetry and never contacts an Elasticsearch cluster.
// Run with INSPECTOR_RUN_STORAGE_BENCHMARK=1 go test ./internal/infrastructure/metrics/embedded -run '^TestSixHourScaleBenchmark$' -count=1 -v.
func TestSixHourScaleBenchmark(t *testing.T) {
	if os.Getenv("INSPECTOR_RUN_STORAGE_BENCHMARK") != "1" {
		t.Skip("set INSPECTOR_RUN_STORAGE_BENCHMARK=1 to run the six-hour scale benchmark")
	}
	for _, nodes := range []int{1, 10, 50} {
		t.Run(fmt.Sprintf("nodes-%d", nodes), func(t *testing.T) {
			runSixHourScaleBenchmark(t, nodes)
		})
	}
}

func runSixHourScaleBenchmark(t *testing.T, nodes int) {
	t.Helper()
	const sampleInterval = 10 * time.Second
	const sampleCount = int((6*time.Hour - 5*time.Minute) / sampleInterval)
	const clusterID = 914
	path := filepath.Join(t.TempDir(), "metrics")
	anchor := time.Now().UTC().Truncate(time.Second)
	start := anchor.Add(-6*time.Hour + 5*time.Minute)
	cpuStart := readProcessCPUTime()
	samples := make([]domain.PerformanceSample, 0, nodes*sampleCount)
	for node := 0; node < nodes; node++ {
		for index := 0; index < sampleCount; index++ {
			at := start.Add(time.Duration(index) * sampleInterval)
			sample := performanceSample(clusterID, fmt.Sprintf("synthetic-node-%03d", node), at)
			sample.NodeName = fmt.Sprintf("synthetic-data-%03d", node)
			sample.CPUPercent = float64((node*7 + index/60) % 100)
			sample.HeapUsedPercent = float64(45 + (node+index/90)%45)
			sample.HeapUsedBytes = int64(4_000_000_000 + node*1_000_000 + index*10_000)
			sample.HeapMaxBytes = 8_000_000_000
			sample.GCCount["young"] = int64(index*2 + node)
			sample.GCCount["old"] = int64(index/30 + node)
			sample.GCTimeMillis["young"] = int64(index*5 + node)
			sample.GCTimeMillis["old"] = int64(index/10 + node)
			sample.SearchQueryTotal["all"] = int64(index*12 + node)
			sample.SearchQueryTimeMillis["all"] = int64(index*31 + node)
			sample.IndexingTotal["all"] = int64(index*5 + node)
			sample.IndexingTimeMillis["all"] = int64(index*18 + node)
			sample.ThreadPoolQueue["search"] = int64((index + node) % 17)
			sample.ThreadPoolActive["search"] = int64((index + node) % 8)
			sample.ThreadPoolRejected["search"] = int64(index/120 + node)
			sample.ThreadPoolQueue["write"] = int64((index + node*3) % 11)
			sample.ThreadPoolActive["write"] = int64((index + node) % 6)
			sample.ThreadPoolRejected["write"] = int64(index/180 + node)
			samples = append(samples, sample)
		}
	}

	store, err := Open(path, 6*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	writeStart := time.Now()
	if err = store.SavePerformanceSamples(samples); err != nil {
		t.Fatalf("write synthetic six-hour history: %v", err)
	}
	writeDuration := time.Since(writeStart)
	if err = store.Close(); err != nil {
		t.Fatalf("close after initial write: %v", err)
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	bucketCount := 0
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "bucket-") {
			bucketCount++
		}
	}
	bucketOpenStart := time.Now()
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "bucket-") {
			continue
		}
		opened, openErr := openVMStorage(filepath.Join(path, entry.Name()), 6*time.Hour)
		if openErr != nil {
			t.Fatalf("reopen bucket %q: %v", entry.Name(), openErr)
		}
		if closeErr := closeVMStorage(opened); closeErr != nil {
			t.Fatalf("close bucket %q: %v", entry.Name(), closeErr)
		}
	}
	bucketOpenDuration := time.Since(bucketOpenStart)

	// Reopening a new Store deliberately discards the hot tier, measuring the
	// persisted six-hour path rather than a memory-cache hit.
	reopened, err := Open(path, 6*time.Hour)
	if err != nil {
		t.Fatalf("reopen storage after restart: %v", err)
	}
	query := func(window time.Duration) (time.Duration, int) {
		started := time.Now()
		rows, queryErr := reopened.ListPerformanceSamples(clusterID, anchor.Add(-window))
		elapsed := time.Since(started)
		if queryErr != nil {
			t.Fatalf("query %s: %v", window, queryErr)
		}
		return elapsed, len(rows)
	}
	// One warm-up is excluded; five measured runs provide a useful local p50/p95.
	_, warmCount := query(6 * time.Hour)
	if warmCount < nodes*sampleCount-2*nodes {
		t.Fatalf("restart recovery returned too few samples: got %d, want about %d", warmCount, nodes*sampleCount)
	}
	queryDurations := make([]time.Duration, 0, 5)
	var recoveredCount int
	for i := 0; i < 5; i++ {
		elapsed, count := query(6 * time.Hour)
		queryDurations = append(queryDurations, elapsed)
		recoveredCount = count
	}
	oneHourDuration, oneHourCount := query(time.Hour)
	if oneHourCount < nodes*360-2*nodes {
		t.Fatalf("one-hour query returned too few samples: got %d, want about %d", oneHourCount, nodes*360)
	}
	if err = reopened.Close(); err != nil {
		t.Fatalf("close reopened store: %v", err)
	}

	sort.Slice(queryDurations, func(i, j int) bool { return queryDurations[i] < queryDurations[j] })
	var diskBytes int64
	if err = filepath.Walk(path, func(_ string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !info.IsDir() {
			diskBytes += info.Size()
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	rss := readRSSBytes()
	cpuElapsed := readProcessCPUTime() - cpuStart
	t.Logf("SYNTHETIC benchmark nodes=%d interval=%s samples=%d metrics_per_sample=23 buckets=%d", nodes, sampleInterval, len(samples), bucketCount)
	t.Logf("write=%s bucket_reopen_all=%s bucket_reopen_avg=%s process_cpu=%s", writeDuration, bucketOpenDuration, bucketOpenDuration/time.Duration(maxInt(bucketCount, 1)), cpuElapsed)
	t.Logf("restart_recovered=%d six_hour_query_p50=%s p95=%s one_hour_query=%s one_hour_samples=%d", recoveredCount, queryDurations[2], queryDurations[4], oneHourDuration, oneHourCount)
	t.Logf("disk_bytes=%d heap_alloc_bytes=%d heap_sys_bytes=%d rss_bytes=%d num_gc=%d", diskBytes, mem.HeapAlloc, mem.HeapSys, rss, mem.NumGC)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func readRSSBytes() uint64 {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			var value uint64
			if _, err = fmt.Sscanf(strings.TrimPrefix(line, "VmRSS:"), "%d", &value); err == nil {
				return value * 1024
			}
		}
	}
	return 0
}

// readProcessCPUTime reads Linux process user+system CPU time. It returns zero
// on non-Linux hosts so the benchmark remains buildable on every release OS.
func readProcessCPUTime() time.Duration {
	data, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return 0
	}
	end := strings.LastIndex(string(data), ")")
	if end < 0 {
		return 0
	}
	fields := strings.Fields(string(data)[end+1:])
	if len(fields) <= 12 {
		return 0
	}
	var userTicks, systemTicks uint64
	if _, err = fmt.Sscan(fields[11], &userTicks); err != nil {
		return 0
	}
	if _, err = fmt.Sscan(fields[12], &systemTicks); err != nil {
		return 0
	}
	return time.Duration(userTicks+systemTicks) * 10 * time.Millisecond
}
