package embedded

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

// GaugeRollup preserves distribution bounds as well as the mean. Count is the
// number of real observations; missing values are never synthesized.
type GaugeRollup struct {
	Count int     `json:"count"`
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
	Avg   float64 `json:"avg"`
}

// CounterRollup records only deltas between adjacent observations where both
// values exist. A decrease is a reset; missing telemetry is a gap, not a reset.
type CounterRollup struct {
	Available    bool  `json:"available"`
	First        int64 `json:"first"`
	Last         int64 `json:"last"`
	Delta        int64 `json:"delta"`
	ResetCount   int   `json:"reset_count"`
	ObservedPair int   `json:"observed_pairs"`
}

type PerformanceRollup struct {
	ClusterID        int64                    `json:"cluster_id"`
	NodeID           string                   `json:"node_id"`
	NodeName         string                   `json:"node_name"`
	Resolution       time.Duration            `json:"-"`
	ResolutionLabel  string                   `json:"resolution"`
	WindowStart      time.Time                `json:"window_start"`
	WindowEnd        time.Time                `json:"window_end"`
	ExpectedSamples  int                      `json:"expected_samples"`
	ObservedSamples  int                      `json:"observed_samples"`
	MissingSamples   int                      `json:"missing_samples"`
	GapCount         int                      `json:"gap_count"`
	CoveragePercent  float64                  `json:"coverage_percent"`
	Complete         bool                     `json:"complete"`
	CPUPercent       GaugeRollup              `json:"cpu_percent"`
	HeapPercent      GaugeRollup              `json:"heap_percent"`
	HeapUsedBytes    GaugeRollup              `json:"heap_used_bytes"`
	HeapMaxBytes     GaugeRollup              `json:"heap_max_bytes"`
	ThreadPoolQueue  map[string]GaugeRollup   `json:"thread_pool_queue,omitempty"`
	ThreadPoolActive map[string]GaugeRollup   `json:"thread_pool_active,omitempty"`
	Counters         map[string]CounterRollup `json:"counters,omitempty"`
	FSAvailableBytes GaugeRollup              `json:"fs_available_bytes"`
}

type rollupNodeWindow struct {
	clusterID int64
	nodeID    string
	start     int64
}

// BuildPerformanceRollups deterministically aggregates raw samples into the
// only supported long-range tiers: one-minute buckets (24h tier) and
// five-minute buckets (7d tier). Callers may safely replay the same raw window
// after restart: bucket boundaries and aggregate results are stable.
func BuildPerformanceRollups(samples []domain.PerformanceSample, resolution, sampleInterval time.Duration) ([]PerformanceRollup, error) {
	if resolution != time.Minute && resolution != 5*time.Minute {
		return nil, fmt.Errorf("unsupported performance rollup resolution %s", resolution)
	}
	if sampleInterval <= 0 || resolution%sampleInterval != 0 {
		return nil, fmt.Errorf("sample interval %s must divide rollup resolution %s", sampleInterval, resolution)
	}
	groups := make(map[rollupNodeWindow][]domain.PerformanceSample)
	for _, sample := range samples {
		if sample.ClusterID <= 0 || sample.NodeID == "" || sample.ObservedAt.IsZero() || !sampleHasMetrics(sample) {
			continue
		}
		start := sample.ObservedAt.UTC().Truncate(resolution).Unix()
		key := rollupNodeWindow{clusterID: sample.ClusterID, nodeID: sample.NodeID, start: start}
		groups[key] = append(groups[key], sample)
	}
	keys := make([]rollupNodeWindow, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].clusterID != keys[j].clusterID {
			return keys[i].clusterID < keys[j].clusterID
		}
		if keys[i].nodeID != keys[j].nodeID {
			return keys[i].nodeID < keys[j].nodeID
		}
		return keys[i].start < keys[j].start
	})
	out := make([]PerformanceRollup, 0, len(keys))
	for _, key := range keys {
		items := groups[key]
		sort.Slice(items, func(i, j int) bool { return items[i].ObservedAt.Before(items[j].ObservedAt) })
		start := time.Unix(key.start, 0).UTC()
		label := "1m"
		if resolution == 5*time.Minute {
			label = "5m"
		}
		rollup := PerformanceRollup{ClusterID: key.clusterID, NodeID: key.nodeID, NodeName: items[len(items)-1].NodeName, Resolution: resolution, ResolutionLabel: label, WindowStart: start, WindowEnd: start.Add(resolution), ExpectedSamples: int(resolution / sampleInterval), ObservedSamples: len(items), ThreadPoolQueue: map[string]GaugeRollup{}, ThreadPoolActive: map[string]GaugeRollup{}, Counters: map[string]CounterRollup{}}
		rollup.MissingSamples = rollup.ExpectedSamples - rollup.ObservedSamples
		if rollup.MissingSamples < 0 {
			rollup.MissingSamples = 0
		}
		rollup.CoveragePercent = math.Min(100, float64(rollup.ObservedSamples)/float64(rollup.ExpectedSamples)*100)
		rollup.Complete = rollup.MissingSamples == 0
		for i := 1; i < len(items); i++ {
			if items[i].ObservedAt.Sub(items[i-1].ObservedAt) > sampleInterval+sampleInterval/2 {
				rollup.GapCount++
			}
		}
		rollup.CPUPercent = aggregateGauge(items, func(s domain.PerformanceSample) float64 { return s.CPUPercent })
		rollup.HeapPercent = aggregateGauge(items, func(s domain.PerformanceSample) float64 { return s.HeapUsedPercent })
		rollup.HeapUsedBytes = aggregateGauge(items, func(s domain.PerformanceSample) float64 { return float64(s.HeapUsedBytes) })
		rollup.HeapMaxBytes = aggregateGauge(items, func(s domain.PerformanceSample) float64 { return float64(s.HeapMaxBytes) })
		rollup.FSAvailableBytes = aggregateGauge(items, func(s domain.PerformanceSample) float64 {
			if !s.FSAvailable {
				return -1
			}
			return float64(s.FSAvailableBytes)
		})
		rollup.ThreadPoolQueue = aggregateMapGauge(items, func(s domain.PerformanceSample) map[string]int64 { return s.ThreadPoolQueue })
		rollup.ThreadPoolActive = aggregateMapGauge(items, func(s domain.PerformanceSample) map[string]int64 { return s.ThreadPoolActive })
		addCounterRollups(rollup.Counters, "gc_count", items, func(s domain.PerformanceSample) map[string]int64 { return s.GCCount })
		addCounterRollups(rollup.Counters, "gc_time_millis", items, func(s domain.PerformanceSample) map[string]int64 { return s.GCTimeMillis })
		addCounterRollups(rollup.Counters, "search_query_total", items, func(s domain.PerformanceSample) map[string]int64 { return s.SearchQueryTotal })
		addCounterRollups(rollup.Counters, "search_query_time_millis", items, func(s domain.PerformanceSample) map[string]int64 { return s.SearchQueryTimeMillis })
		addCounterRollups(rollup.Counters, "indexing_total", items, func(s domain.PerformanceSample) map[string]int64 { return s.IndexingTotal })
		addCounterRollups(rollup.Counters, "indexing_time_millis", items, func(s domain.PerformanceSample) map[string]int64 { return s.IndexingTimeMillis })
		addCounterRollups(rollup.Counters, "thread_pool_rejected", items, func(s domain.PerformanceSample) map[string]int64 { return s.ThreadPoolRejected })
		addScalarCounter(rollup.Counters, "fs_read_operations", items, func(s domain.PerformanceSample) int64 { return s.FSReadOperations }, func(s domain.PerformanceSample) bool { return s.FSIOAvailable })
		addScalarCounter(rollup.Counters, "fs_read_bytes", items, func(s domain.PerformanceSample) int64 { return s.FSReadBytes }, func(s domain.PerformanceSample) bool { return s.FSIOAvailable })
		addScalarCounter(rollup.Counters, "fs_write_operations", items, func(s domain.PerformanceSample) int64 { return s.FSWriteOperations }, func(s domain.PerformanceSample) bool { return s.FSIOAvailable })
		addScalarCounter(rollup.Counters, "fs_write_bytes", items, func(s domain.PerformanceSample) int64 { return s.FSWriteBytes }, func(s domain.PerformanceSample) bool { return s.FSIOAvailable })
		out = append(out, rollup)
	}
	return out, nil
}

func aggregateGauge(samples []domain.PerformanceSample, value func(domain.PerformanceSample) float64) GaugeRollup {
	values := make([]float64, 0, len(samples))
	for _, sample := range samples {
		values = append(values, value(sample))
	}
	return aggregateFloatValues(values)
}

func aggregateFloatValues(values []float64) GaugeRollup {
	var out GaugeRollup
	sum := 0.0
	for _, v := range values {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		if out.Count == 0 || v < out.Min {
			out.Min = v
		}
		if out.Count == 0 || v > out.Max {
			out.Max = v
		}
		out.Count++
		sum += v
	}
	if out.Count > 0 {
		out.Avg = sum / float64(out.Count)
	}
	return out
}

func aggregateMapGauge(samples []domain.PerformanceSample, value func(domain.PerformanceSample) map[string]int64) map[string]GaugeRollup {
	values := map[string][]float64{}
	for _, sample := range samples {
		for key, v := range value(sample) {
			if v >= 0 {
				values[key] = append(values[key], float64(v))
			}
		}
	}
	out := map[string]GaugeRollup{}
	for key, items := range values {
		out[key] = aggregateFloatValues(items)
	}
	return out
}
func addCounterRollups(out map[string]CounterRollup, prefix string, samples []domain.PerformanceSample, value func(domain.PerformanceSample) map[string]int64) {
	keys := map[string]struct{}{}
	for _, sample := range samples {
		for key := range value(sample) {
			keys[key] = struct{}{}
		}
	}
	for key := range keys {
		item := CounterRollup{}
		for i, sample := range samples {
			current, ok := value(sample)[key]
			if !ok || current < 0 {
				continue
			}
			if !item.Available {
				item.Available = true
				item.First = current
			}
			item.Last = current
			if i == 0 {
				continue
			}
			previous, previousOK := value(samples[i-1])[key]
			if !previousOK || previous < 0 {
				continue
			}
			item.ObservedPair++
			if current < previous {
				item.ResetCount++
			} else {
				item.Delta += current - previous
			}
		}
		if item.Available {
			out[prefix+"."+key] = item
		}
	}
}
func addScalarCounter(out map[string]CounterRollup, key string, samples []domain.PerformanceSample, value func(domain.PerformanceSample) int64, available func(domain.PerformanceSample) bool) {
	item := CounterRollup{}
	for i, sample := range samples {
		current := value(sample)
		if !available(sample) || current < 0 {
			continue
		}
		if !item.Available {
			item.Available = true
			item.First = current
		}
		item.Last = current
		if i == 0 {
			continue
		}
		previousSample := samples[i-1]
		previous := value(previousSample)
		if !available(previousSample) || previous < 0 {
			continue
		}
		item.ObservedPair++
		if current < previous {
			item.ResetCount++
		} else {
			item.Delta += current - previous
		}
	}
	if item.Available {
		out[key] = item
	}
}
