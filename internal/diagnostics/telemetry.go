package diagnostics

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

// correlateTelemetry derives conservative node-level relationships from adjacent
// persisted samples. Counter resets, gaps and incomplete counters are excluded.
func correlateTelemetry(graph domain.DiagnosticEvidenceGraph, window time.Duration) []domain.DiagnosticCorrelation {
	byNode := map[string][]domain.DiagnosticEvidence{}
	for _, e := range graph.Evidence {
		if e.Source == "performance_samples" && e.Status == EvidenceObserved && e.Freshness == "fresh" && strings.HasPrefix(e.EntityID, "node:") {
			byNode[e.EntityID] = append(byNode[e.EntityID], e)
		}
	}
	out := []domain.DiagnosticCorrelation{}
	for node, rows := range byNode {
		sort.Slice(rows, func(i, j int) bool { return rows[i].ObservedAt.Before(rows[j].ObservedAt) })
		for i := 2; i < len(rows); i++ {
			baseline, prev, cur := rows[i-2], rows[i-1], rows[i]
			seconds := cur.ObservedAt.Sub(prev.ObservedAt).Seconds()
			if seconds <= 0 || seconds > window.Seconds()*2 {
				continue
			}
			gcMS, gcOK := counterDelta(prev.Values["gc_time_millis"], cur.Values["gc_time_millis"])
			gcCount, countOK := counterDelta(prev.Values["gc_count"], cur.Values["gc_count"])
			searchN, searchNOK := counterDelta(prev.Values["search_query_total"], cur.Values["search_query_total"])
			searchMS, searchMSOK := counterDelta(prev.Values["search_query_time_millis"], cur.Values["search_query_time_millis"])
			indexN, indexNOK := counterDelta(prev.Values["indexing_total"], cur.Values["indexing_total"])
			indexMS, indexMSOK := counterDelta(prev.Values["indexing_time_millis"], cur.Values["indexing_time_millis"])
			if gcOK && gcMS >= int64(seconds*100) { // at least 10% of the interval spent in GC
				for _, op := range []struct {
					name  string
					n, ms int64
					ok    bool
				}{{"search", searchN, searchMS, searchNOK && searchMSOK}, {"indexing", indexN, indexMS, indexNOK && indexMSOK}} {
					if !op.ok || op.n <= 0 {
						continue
					}
					avg := float64(op.ms) / float64(op.n)
					baseN, baseNOK := counterDelta(baseline.Values[map[string]string{"search": "search_query_total", "indexing": "indexing_total"}[op.name]], prev.Values[map[string]string{"search": "search_query_total", "indexing": "indexing_total"}[op.name]])
					baseMS, baseMSOK := counterDelta(baseline.Values[map[string]string{"search": "search_query_time_millis", "indexing": "indexing_time_millis"}[op.name]], prev.Values[map[string]string{"search": "search_query_time_millis", "indexing": "indexing_time_millis"}[op.name]])
					if !baseNOK || !baseMSOK || baseN <= 0 {
						continue
					}
					baselineAvg := float64(baseMS) / float64(baseN)
					if avg < 100 || avg-baselineAvg < 50 || avg < baselineAvg*1.5 {
						continue
					}
					out = append(out, domain.DiagnosticCorrelation{ID: fmt.Sprintf("gc-workload:%s:%s:%s", strings.TrimPrefix(node, "node:"), op.name, cur.ID), Kind: "gc_with_request_service_time_degradation", EntityIDs: []string{node}, EvidenceIDs: []string{baseline.ID, prev.ID, cur.ID}, WindowStart: prev.ObservedAt, WindowEnd: cur.ObservedAt, Strength: EvidenceTemporal, Causal: false, Explanation: fmt.Sprintf("GC consumed %.1f%% of this %.0fs sample interval while node-level %s average service time rose from %.1fms to %.1fms (at least 50ms and 50%%). This is interval-level co-occurrence, not client request latency or proof of causation.", float64(gcMS)/seconds/10, seconds, op.name, baselineAvg, avg)})
				}
			}
			if oldCount, oldOK := oldCollectorDelta(prev.Values["gc_count"], cur.Values["gc_count"]); oldOK && oldCount > 0 {
				before, bok := number(prev.Values["heap_used_bytes"])
				after, aok := number(cur.Values["heap_used_bytes"])
				maxHeap, mok := number(cur.Values["heap_max_bytes"])
				if bok && aok && mok && maxHeap > 0 && float64(after)/float64(maxHeap) >= .75 {
					out = append(out, domain.DiagnosticCorrelation{ID: "old-gc-pressure:" + strings.TrimPrefix(node, "node:") + ":" + cur.ID, Kind: "old_gc_pressure_at_high_heap", EntityIDs: []string{node}, EvidenceIDs: []string{prev.ID, cur.ID}, WindowStart: prev.ObservedAt, WindowEnd: cur.ObservedAt, Strength: EvidenceTemporal, Causal: false, Explanation: fmt.Sprintf("Old-generation collector activity increased by %d while heap occupancy was %.1f%% (sampled heap change %.1fMiB). Collector names are matched conservatively; this is pressure evidence, not proof of a leak.", oldCount, float64(after)/float64(maxHeap)*100, float64(after-before)/1048576)})
				}
			}
			if gcOK && countOK && gcCount > 0 {
				before, bok := number(prev.Values["heap_used_bytes"])
				after, aok := number(cur.Values["heap_used_bytes"])
				maxHeap, mok := number(cur.Values["heap_max_bytes"])
				if bok && aok && mok && maxHeap > 0 && after > before && float64(after)/float64(maxHeap) >= .75 {
					out = append(out, domain.DiagnosticCorrelation{ID: "allocation-pressure:" + strings.TrimPrefix(node, "node:") + ":" + cur.ID, Kind: "allocation_pressure_with_heap_growth", EntityIDs: []string{node}, EvidenceIDs: []string{prev.ID, cur.ID}, WindowStart: prev.ObservedAt, WindowEnd: cur.ObservedAt, Strength: EvidenceTemporal, Causal: false, Explanation: fmt.Sprintf("Heap grew by %.1fMiB across an interval with %d additional GC collections and %.1fs cumulative GC time; occupancy is %.1f%%. This is net heap growth, not a direct allocation-rate measurement.", float64(after-before)/1048576, gcCount, float64(gcMS)/1000, float64(after)/float64(maxHeap)*100)})
				}
			}
		}
		// Compare sampled heap occupancy across the selected history. This is a
		// sampled trend; it is not an after-GC low-water mark without GC logs.
		if len(rows) >= 3 {
			first, last := rows[0], rows[len(rows)-1]
			firstHeap, fok := number(first.Values["heap_percent"])
			lastHeap, lok := number(last.Values["heap_percent"])
			spanMinutes := last.ObservedAt.Sub(first.ObservedAt).Minutes()
			if fok && lok && spanMinutes >= 1 && lastHeap-firstHeap >= 15 {
				slope := (lastHeap - firstHeap) / spanMinutes
				out = append(out, domain.DiagnosticCorrelation{ID: "heap-occupancy-rise:" + strings.TrimPrefix(node, "node:"), Kind: "heap_occupancy_trending_up", EntityIDs: []string{node}, EvidenceIDs: []string{first.ID, last.ID}, WindowStart: first.ObservedAt, WindowEnd: last.ObservedAt, Strength: EvidenceTemporal, Causal: false, Explanation: fmt.Sprintf("Sampled heap occupancy rose from %.1f%% to %.1f%% across %d observations (%.2f percentage points/min). GC logs or post-collection samples are required to establish a rising post-GC floor.", firstHeap, lastHeap, len(rows), slope)})
				projected := lastHeap + slope*30
				if projected >= 90 {
					out = append(out, domain.DiagnosticCorrelation{ID: "heap-occupancy-forecast:" + strings.TrimPrefix(node, "node:"), Kind: "heap_occupancy_forecast_high", EntityIDs: []string{node}, EvidenceIDs: []string{first.ID, last.ID}, WindowStart: first.ObservedAt, WindowEnd: last.ObservedAt, Strength: EvidenceTemporal, Causal: false, Explanation: fmt.Sprintf("A simple linear extrapolation of the observed %.2f percentage-points/min trend projects %.1f%% heap occupancy in 30 minutes. This is a short-window heuristic, not a probabilistic forecast; workload and GC behavior can change the trajectory.", slope, projected)})
				}
			}
		}
	}
	// Index-to-node placement is joined with node pressure, but storage size is
	// index-wide and is never attributed to an individual node.
	for _, placement := range graph.Evidence {
		if placement.Source != "_cat/shards/index_node_summary" || placement.Status != EvidenceObserved || placement.Freshness != "fresh" {
			continue
		}
		nodeName, _ := placement.Values["node"].(string)
		indexName, _ := placement.Values["index"].(string)
		count, _ := number(placement.Values["assigned_shards"])
		nodeID := "node:" + nodeName
		for _, perf := range graph.Evidence {
			if perf.Source != "performance_samples" || perf.EntityID != nodeID || perf.Status != EvidenceObserved || perf.Freshness != "fresh" {
				continue
			}
			cpu, _ := number(perf.Values["cpu_percent"])
			queue, _ := number(perf.Values["thread_pool_queue"])
			if cpu < 75 && queue < 100 {
				continue
			}
			delta := perf.ObservedAt.Sub(placement.ObservedAt)
			if delta < 0 {
				delta = -delta
			}
			if delta > window {
				continue
			}
			storeBytes := float64(0)
			for _, idx := range graph.Evidence {
				if idx.Source == "_cat/indices" && idx.EntityID == "index:"+indexName {
					storeBytes, _ = number(idx.Values["primary_store_bytes"])
					break
				}
			}
			storeText := "primary store size unavailable"
			if storeBytes > 0 {
				storeText = fmt.Sprintf("primary store %.1fGiB", storeBytes/1073741824)
			}
			out = append(out, domain.DiagnosticCorrelation{ID: fmt.Sprintf("hot-index-node:%s:%s:%s", indexName, nodeName, perf.ID), Kind: "index_shard_concentration_with_node_pressure", EntityIDs: []string{"index:" + indexName, nodeID}, EvidenceIDs: []string{placement.ID, perf.ID}, WindowStart: placement.ObservedAt, WindowEnd: perf.ObservedAt, Strength: EvidenceIndirect, Causal: false, Explanation: fmt.Sprintf("Index %s (%s) has %.0f assigned shards on node %s, where CPU is %.1f%% and thread-pool queue is %.0f. Index-wide storage is not apportioned to this node. This identifies a hotspot candidate, not proof that this index caused node pressure.", indexName, storeText, count, nodeName, cpu, queue)})
		}
	}
	return out
}

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}
func counterDelta(a, b any) (int64, bool) {
	old, ok1 := a.(map[string]int64)
	cur, ok2 := b.(map[string]int64)
	if !ok1 || !ok2 || len(old) == 0 || len(cur) == 0 {
		return 0, false
	}
	var total int64
	common := 0
	for k, v := range old {
		n, ok := cur[k]
		if !ok {
			continue
		}
		common++
		if n < v {
			return 0, false
		}
		total += n - v
	}
	return total, common > 0
}

// oldCollectorDelta recognizes common Elasticsearch/OpenSearch collector labels
// without assuming one JVM or collector implementation across versions.
func oldCollectorDelta(a, b any) (int64, bool) {
	old, ok1 := a.(map[string]int64)
	cur, ok2 := b.(map[string]int64)
	if !ok1 || !ok2 {
		return 0, false
	}
	var total int64
	matched := false
	for name, previous := range old {
		lower := strings.ToLower(name)
		if !strings.Contains(lower, "old") && !strings.Contains(lower, "tenured") && !strings.Contains(lower, "cms") && !strings.Contains(lower, "mark-sweep") {
			continue
		}
		current, ok := cur[name]
		if !ok {
			continue
		}
		matched = true
		if current < previous {
			return 0, false
		}
		total += current - previous
	}
	return total, matched
}
