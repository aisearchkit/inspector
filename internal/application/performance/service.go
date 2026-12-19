// Package performance collects, persists and analyzes node performance samples.
package performance

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
	platformengine "github.com/aisearchkit/inspector/internal/platform/engine"
	"github.com/aisearchkit/inspector/internal/repository"
)

type Service struct {
	clusters repository.ClusterRepository
	samples  repository.PerformanceRepository
	interval time.Duration
}

func New(clusters repository.ClusterRepository, samples repository.PerformanceRepository) *Service {
	return &Service{clusters: clusters, samples: samples, interval: 10 * time.Second}
}
func (s *Service) CollectCluster(ctx context.Context, cluster domain.Cluster) error {
	if s.samples == nil {
		return fmt.Errorf("performance sample storage is unavailable")
	}
	client, err := platformengine.NewEngineAdapter(cluster)
	if err != nil {
		return err
	}
	if err := platformengine.RequireCapability(client.Capabilities(), "performance_samples"); err != nil {
		return err
	}
	observed := time.Now().UTC()
	values, err := client.PerformanceSamples(ctx, cluster.ID, observed)
	if err != nil {
		return err
	}
	return s.samples.SavePerformanceSamples(values)
}
func (s *Service) CollectNow(ctx context.Context, clusterID int64) error {
	cluster, err := s.clusters.GetCluster(clusterID)
	if err != nil {
		return err
	}
	return s.CollectCluster(ctx, cluster)
}
func (s *Service) CollectAll(ctx context.Context) {
	clusters, err := s.clusters.ListClusters()
	if err != nil {
		return
	}
	for _, cluster := range clusters {
		if ctx.Err() != nil {
			return
		}
		collectCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		_ = s.CollectCluster(collectCtx, cluster)
		cancel()
	}
}
func (s *Service) Start(ctx context.Context) {
	if s.samples == nil {
		return
	}
	go func() {
		s.CollectAll(ctx)
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.CollectAll(ctx)
			}
		}
	}()
}
func rangeDuration(value string) (time.Duration, error) {
	switch value {
	case "5m":
		return 5 * time.Minute, nil
	case "15m":
		return 15 * time.Minute, nil
	case "30m":
		return 30 * time.Minute, nil
	case "60m":
		return time.Hour, nil
	case "2h":
		return 2 * time.Hour, nil
	case "6h":
		return 6 * time.Hour, nil
	default:
		return 0, fmt.Errorf("unsupported performance range %q", value)
	}
}
func sum(values map[string]int64) int64 {
	var n int64
	for _, v := range values {
		if v >= 0 {
			n += v
		}
	}
	return n
}
func delta(previous, current map[string]int64) (int64, bool) {
	var result int64
	reset := false
	for key, old := range previous {
		value, ok := current[key]
		if !ok {
			reset = true
			continue
		}
		if value < old {
			reset = true
			continue
		}
		result += value - old
	}
	return result, reset
}

func downsample(samples []domain.PerformanceSample, limit int) []domain.PerformanceSample {
	if len(samples) <= limit || limit < 2 {
		return samples
	}
	out := make([]domain.PerformanceSample, 0, limit)
	for i := 0; i < limit; i++ {
		index := i * (len(samples) - 1) / (limit - 1)
		out = append(out, samples[index])
	}
	return out
}

func scalarDelta(previous, current int64) (int64, bool) {
	if previous < 0 || current < 0 || current < previous {
		return 0, true
	}
	return current - previous, false
}

func counterDeltaAcross(samples []domain.PerformanceSample, value func(domain.PerformanceSample) map[string]int64) (int64, bool) {
	var total int64
	reset := false
	for i := 1; i < len(samples); i++ {
		previous, current := value(samples[i-1]), value(samples[i])
		// Compare only counters present in both observations. Missing telemetry
		// is a gap, not evidence of a process restart or a counter reset.
		commonPrevious, commonCurrent := make(map[string]int64), make(map[string]int64)
		for key, old := range previous {
			if next, ok := current[key]; ok {
				commonPrevious[key] = old
				commonCurrent[key] = next
			}
		}
		if len(commonPrevious) == 0 {
			continue
		}
		deltaValue, didReset := delta(commonPrevious, commonCurrent)
		if didReset {
			reset = true
			continue
		}
		total += deltaValue
	}
	return total, reset
}

func scalarDeltaAcross(samples []domain.PerformanceSample, value func(domain.PerformanceSample) int64) int64 {
	var total int64
	for i := 1; i < len(samples); i++ {
		deltaValue, reset := scalarDelta(value(samples[i-1]), value(samples[i]))
		if !reset {
			total += deltaValue
		}
	}
	return total
}

func buildThreadPoolTrends(samples []domain.PerformanceSample) []domain.PerformanceThreadPoolTrend {
	if len(samples) == 0 {
		return []domain.PerformanceThreadPoolTrend{}
	}
	pools := make(map[string]struct{})
	for _, sample := range samples {
		for name := range sample.ThreadPoolQueue {
			pools[name] = struct{}{}
		}
		for name := range sample.ThreadPoolActive {
			pools[name] = struct{}{}
		}
		for name := range sample.ThreadPoolRejected {
			pools[name] = struct{}{}
		}
	}
	out := make([]domain.PerformanceThreadPoolTrend, 0, len(pools))
	elapsed := samples[len(samples)-1].ObservedAt.Sub(samples[0].ObservedAt).Seconds()
	for name := range pools {
		item := domain.PerformanceThreadPoolTrend{Name: name}
		var queueTotal float64
		var queueCount int
		for _, sample := range samples {
			if queue, ok := sample.ThreadPoolQueue[name]; ok && queue >= 0 {
				queueTotal += float64(queue)
				queueCount++
				if queue > item.PeakQueue {
					item.PeakQueue = queue
				}
			}
		}
		if queueCount > 0 {
			item.AverageQueue = queueTotal / float64(queueCount)
		}
		last := samples[len(samples)-1]
		item.Queue, item.QueueAvailable = last.ThreadPoolQueue[name]
		item.Active, item.ActiveAvailable = last.ThreadPoolActive[name]
		for i := 1; i < len(samples); i++ {
			before, beforeOK := samples[i-1].ThreadPoolRejected[name]
			after, afterOK := samples[i].ThreadPoolRejected[name]
			if !beforeOK || !afterOK {
				continue
			}
			item.RejectedAvailable = true
			change, reset := scalarDelta(before, after)
			if reset {
				item.CounterReset = true
				continue
			}
			item.RejectedDelta += change
		}
		if item.RejectedAvailable && !item.CounterReset && elapsed > 0 {
			item.RejectedPerSecond = float64(item.RejectedDelta) / elapsed
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RejectedPerSecond != out[j].RejectedPerSecond {
			return out[i].RejectedPerSecond > out[j].RejectedPerSecond
		}
		if out[i].Queue != out[j].Queue {
			return out[i].Queue > out[j].Queue
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func summarizeGauge(samples []domain.PerformanceSample, value func(domain.PerformanceSample) float64) (average, peak, change float64, available bool) {
	var total float64
	count := 0
	first, last := 0.0, 0.0
	for _, sample := range samples {
		v := value(sample)
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			continue
		}
		if !available {
			first = v
			peak = v
		}
		last = v
		if v > peak {
			peak = v
		}
		total += v
		count++
		available = true
	}
	if count == 0 {
		return 0, 0, 0, false
	}
	return total / float64(count), peak, last - first, true
}

func (s *Service) Query(clusterID int64, rangeName string) (domain.PerformanceResponse, error) {
	if s.samples == nil {
		return domain.PerformanceResponse{}, fmt.Errorf("performance sample storage is unavailable")
	}
	duration, err := rangeDuration(rangeName)
	if err != nil {
		return domain.PerformanceResponse{}, err
	}
	now := time.Now().UTC()
	rows, err := s.samples.ListPerformanceSamples(clusterID, now.Add(-duration))
	if err != nil {
		return domain.PerformanceResponse{}, err
	}
	byNode := map[string][]domain.PerformanceSample{}
	for _, row := range rows {
		byNode[row.NodeID] = append(byNode[row.NodeID], row)
	}
	retention := time.Hour
	if provider, ok := s.samples.(interface{ PerformanceRetention() time.Duration }); ok {
		retention = provider.PerformanceRetention()
	}
	response := domain.PerformanceResponse{ClusterID: clusterID, Range: rangeName, RetentionMinute: int(retention.Minutes()), HotWindowMinute: 5, GeneratedAt: now, Trends: []domain.PerformanceNodeTrend{}, Findings: []domain.PerformanceFinding{}}
	for nodeID, items := range byNode {
		if len(items) == 0 {
			continue
		}
		sort.Slice(items, func(i, j int) bool { return items[i].ObservedAt.Before(items[j].ObservedAt) })
		trend := domain.PerformanceNodeTrend{NodeID: nodeID, NodeName: items[len(items)-1].NodeName, Samples: items}
		trend.ObservedSamples = len(items)
		trend.ExpectedSamples = int(duration/s.interval) + 1
		if len(items) > 1 {
			for i := 1; i < len(items); i++ {
				if items[i].ObservedAt.Sub(items[i-1].ObservedAt) > 15*time.Second {
					trend.GapCount++
				}
			}
		}
		if trend.ExpectedSamples > 0 {
			trend.SampleCoveragePercent = math.Min(100, float64(trend.ObservedSamples)/float64(trend.ExpectedSamples)*100)
		}
		trend.CPUAveragePercent, trend.CPUPeakPercent, trend.CPUChangePP, trend.CPUAvailable = summarizeGauge(items, func(sample domain.PerformanceSample) float64 { return sample.CPUPercent })
		trend.HeapAveragePercent, trend.HeapPeakPercent, trend.HeapChangePP, trend.HeapAvailable = summarizeGauge(items, func(sample domain.PerformanceSample) float64 { return sample.HeapUsedPercent })
		trend.ThreadPools = buildThreadPoolTrends(items)
		for _, sample := range items {
			trend.GCAvailable = trend.GCAvailable || len(sample.GCCount) > 0 || len(sample.GCTimeMillis) > 0
			trend.ThreadPoolAvailable = trend.ThreadPoolAvailable || len(sample.ThreadPoolQueue) > 0 || len(sample.ThreadPoolActive) > 0 || len(sample.ThreadPoolRejected) > 0
			trend.FSIOAvailable = trend.FSIOAvailable || sample.FSIOAvailable
		}
		if len(items) > 1 {
			first, last := items[0], items[len(items)-1]
			seconds := last.ObservedAt.Sub(first.ObservedAt).Seconds()
			rejected, reset := counterDeltaAcross(items, func(sample domain.PerformanceSample) map[string]int64 { return sample.ThreadPoolRejected })
			trend.CounterReset = reset
			if !reset {
				trend.RejectedDelta = rejected
				if seconds > 0 {
					trend.RejectedPerSecond = float64(rejected) / seconds
				}
			}
			trend.GCCountDelta, _ = counterDeltaAcross(items, func(sample domain.PerformanceSample) map[string]int64 { return sample.GCCount })
			trend.GCTimeDeltaMillis, _ = counterDeltaAcross(items, func(sample domain.PerformanceSample) map[string]int64 { return sample.GCTimeMillis })
			trend.SearchQueryCountDelta, _ = counterDeltaAcross(items, func(sample domain.PerformanceSample) map[string]int64 { return sample.SearchQueryTotal })
			trend.SearchQueryTimeDeltaMillis, _ = counterDeltaAcross(items, func(sample domain.PerformanceSample) map[string]int64 { return sample.SearchQueryTimeMillis })
			if trend.SearchQueryCountDelta > 0 {
				trend.SearchAvgLatencyMillis = float64(trend.SearchQueryTimeDeltaMillis) / float64(trend.SearchQueryCountDelta)
			}
			trend.IndexingCountDelta, _ = counterDeltaAcross(items, func(sample domain.PerformanceSample) map[string]int64 { return sample.IndexingTotal })
			trend.IndexingTimeDeltaMillis, _ = counterDeltaAcross(items, func(sample domain.PerformanceSample) map[string]int64 { return sample.IndexingTimeMillis })
			if trend.IndexingCountDelta > 0 {
				trend.IndexingAvgLatencyMillis = float64(trend.IndexingTimeDeltaMillis) / float64(trend.IndexingCountDelta)
			}
			trend.FSReadBytesDelta = scalarDeltaAcross(items, func(sample domain.PerformanceSample) int64 { return sample.FSReadBytes })
			trend.FSWriteBytesDelta = scalarDeltaAcross(items, func(sample domain.PerformanceSample) int64 { return sample.FSWriteBytes })
			trend.FSReadOperationsDelta = scalarDeltaAcross(items, func(sample domain.PerformanceSample) int64 { return sample.FSReadOperations })
			trend.FSWriteOperationsDelta = scalarDeltaAcross(items, func(sample domain.PerformanceSample) int64 { return sample.FSWriteOperations })
		}
		latest := items[len(items)-1]
		if latest.CPUPercent >= 90 {
			response.Findings = append(response.Findings, domain.PerformanceFinding{Code: "PERFORMANCE_NODE_CPU_HIGH", MessageCode: "PERFORMANCE_NODE_CPU_HIGH", MessageParams: map[string]any{"node": latest.NodeName, "cpu_percent": math.Round(latest.CPUPercent)}, Severity: domain.DiagnosticCritical, NodeID: nodeID, NodeName: latest.NodeName, Summary: fmt.Sprintf("Node CPU is %.0f%%", latest.CPUPercent), Recommendation: "Inspect hot threads, expensive searches and indexing load on this node.", ObservedAt: latest.ObservedAt})
		} else if latest.CPUPercent >= 75 {
			response.Findings = append(response.Findings, domain.PerformanceFinding{Code: "PERFORMANCE_NODE_CPU_ELEVATED", MessageCode: "PERFORMANCE_NODE_CPU_ELEVATED", MessageParams: map[string]any{"node": latest.NodeName, "cpu_percent": math.Round(latest.CPUPercent)}, Severity: domain.DiagnosticWarning, NodeID: nodeID, NodeName: latest.NodeName, Summary: fmt.Sprintf("Node CPU is %.0f%%", latest.CPUPercent), Recommendation: "Review workload distribution and hot threads.", ObservedAt: latest.ObservedAt})
		}
		if latest.HeapUsedPercent >= 90 {
			response.Findings = append(response.Findings, domain.PerformanceFinding{Code: "PERFORMANCE_JVM_HEAP_HIGH", MessageCode: "PERFORMANCE_JVM_HEAP_HIGH", MessageParams: map[string]any{"node": latest.NodeName, "heap_percent": math.Round(latest.HeapUsedPercent)}, Severity: domain.DiagnosticCritical, NodeID: nodeID, NodeName: latest.NodeName, Summary: fmt.Sprintf("JVM heap is %.0f%%", latest.HeapUsedPercent), Recommendation: "Inspect allocation pressure, fielddata/request caches and GC logs.", ObservedAt: latest.ObservedAt})
		}
		for _, pool := range trend.ThreadPools {
			// These are investigation thresholds, not product-specific hard limits.
			// Expose the measured pool and evidence so operators can validate context.
			if (pool.QueueAvailable && pool.Queue >= 50) || (pool.RejectedAvailable && !pool.CounterReset && pool.RejectedPerSecond >= 0.5) {
				var queueValue any = "unavailable"
				queueSummary := "queue unavailable"
				if pool.QueueAvailable {
					queueValue = pool.Queue
					queueSummary = fmt.Sprintf("queue %d", pool.Queue)
				}
				rejectedRate := math.Round(pool.RejectedPerSecond*100) / 100
				response.Findings = append(response.Findings, domain.PerformanceFinding{Code: "PERFORMANCE_THREAD_POOL_HOTSPOT", MessageCode: "PERFORMANCE_THREAD_POOL_HOTSPOT", MessageParams: map[string]any{"node": latest.NodeName, "pool": pool.Name, "queue": queueValue, "rejected_per_second": rejectedRate}, Severity: domain.DiagnosticWarning, NodeID: nodeID, NodeName: latest.NodeName, Summary: fmt.Sprintf("Thread pool %s has %s and %.2f rejections/s", pool.Name, queueSummary, pool.RejectedPerSecond), Recommendation: "Inspect workload targeting this pool, worker saturation and rejection trends before changing thread-pool settings.", ObservedAt: latest.ObservedAt})
			}
		}
		if sum(latest.ThreadPoolQueue) >= 100 || trend.RejectedPerSecond >= 1 {
			response.Findings = append(response.Findings, domain.PerformanceFinding{Code: "PERFORMANCE_THREAD_POOL_CONGESTION", MessageCode: "PERFORMANCE_THREAD_POOL_CONGESTION", MessageParams: map[string]any{"node": latest.NodeName, "queue": sum(latest.ThreadPoolQueue), "rejected_per_second": trend.RejectedPerSecond}, Severity: domain.DiagnosticWarning, NodeID: nodeID, NodeName: latest.NodeName, Summary: fmt.Sprintf("Thread-pool queue is %d; rejection rate %.2f/s", sum(latest.ThreadPoolQueue), trend.RejectedPerSecond), Recommendation: "Identify saturated pools and rebalance query/indexing concurrency.", ObservedAt: latest.ObservedAt})
		}
		if trend.GCTimeDeltaMillis > 30000 {
			response.Findings = append(response.Findings, domain.PerformanceFinding{Code: "PERFORMANCE_GC_PRESSURE", MessageCode: "PERFORMANCE_GC_PRESSURE", MessageParams: map[string]any{"node": latest.NodeName, "gc_seconds": float64(trend.GCTimeDeltaMillis) / 1000}, Severity: domain.DiagnosticWarning, NodeID: nodeID, NodeName: latest.NodeName, Summary: fmt.Sprintf("GC consumed %.1fs in the selected window", float64(trend.GCTimeDeltaMillis)/1000), Recommendation: "Inspect allocation rate and heap occupancy; correlate with GC logs.", ObservedAt: latest.ObservedAt})
		}
		if math.IsNaN(trend.RejectedPerSecond) || math.IsInf(trend.RejectedPerSecond, 0) {
			trend.RejectedPerSecond = 0
		}
		trend.Samples = downsample(trend.Samples, 240)
		response.Trends = append(response.Trends, trend)
	}
	sort.Slice(response.Trends, func(i, j int) bool {
		if response.Trends[i].CPUPeakPercent != response.Trends[j].CPUPeakPercent {
			return response.Trends[i].CPUPeakPercent > response.Trends[j].CPUPeakPercent
		}
		if response.Trends[i].RejectedPerSecond != response.Trends[j].RejectedPerSecond {
			return response.Trends[i].RejectedPerSecond > response.Trends[j].RejectedPerSecond
		}
		return response.Trends[i].NodeName < response.Trends[j].NodeName
	})
	return response, nil
}
