package diagnostics

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

const (
	EvidenceObserved = "observed"
	EvidenceMissing  = "missing"
	EvidenceFailed   = "failed"
	EvidenceStale    = "stale"

	EvidenceDirect   = "direct"
	EvidenceIndirect = "indirect"
	EvidenceTemporal = "temporal"
)

// PerformanceMetrics is an adapter-neutral point-in-time node observation.
type PerformanceMetrics struct {
	NodeID, NodeName                        string
	ObservedAt                              time.Time
	CPUPercent, HeapPercent                 float64
	HeapUsedBytes, HeapMaxBytes             int64
	GCCount, GCTimeMillis                   map[string]int64
	SearchQueryTotal, SearchQueryTimeMillis map[string]int64
	IndexingTotal, IndexingTimeMillis       map[string]int64
	Queue                                   int64
	RejectedPerSec                          float64
	GCTimeDeltaMS                           int64
}

type CollectionState struct {
	Source, Status, Message string
	ObservedAt              time.Time
}

type CorrelationOptions struct {
	TemporalWindow time.Duration
	MaxAge         time.Duration
}

func DefaultCorrelationOptions() CorrelationOptions {
	return CorrelationOptions{TemporalWindow: 2 * time.Minute, MaxAge: 5 * time.Minute}
}

// BuildEvidenceGraph creates a resource graph and evidence ledger. Correlations
// describe co-observation and structural relationships, never assert causality.
func BuildEvidenceGraph(s Snapshot, options CorrelationOptions) domain.DiagnosticEvidenceGraph {
	if options.TemporalWindow <= 0 {
		options.TemporalWindow = 2 * time.Minute
	}
	if options.MaxAge <= 0 {
		options.MaxAge = 5 * time.Minute
	}
	now := s.CapturedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	graph := domain.DiagnosticEvidenceGraph{
		Entities: []domain.DiagnosticEntity{}, Edges: []domain.DiagnosticEntityEdge{},
		Evidence: []domain.DiagnosticEvidence{}, Correlations: []domain.DiagnosticCorrelation{},
		DataQuality: []domain.DiagnosticDataQuality{},
	}
	clusterID := fmt.Sprintf("cluster:%d", s.ClusterID)
	graph.Entities = append(graph.Entities, domain.DiagnosticEntity{ID: clusterID, Type: "cluster", Name: fmt.Sprintf("cluster-%d", s.ClusterID)})
	entitySet, edgeSet := map[string]bool{clusterID: true}, map[string]bool{}
	addEntity := func(entity domain.DiagnosticEntity) {
		if entity.ID == "" || entitySet[entity.ID] {
			return
		}
		entitySet[entity.ID] = true
		graph.Entities = append(graph.Entities, entity)
	}
	addEdge := func(from, to, kind string) {
		key := from + "|" + to + "|" + kind
		if from == "" || to == "" || edgeSet[key] {
			return
		}
		edgeSet[key] = true
		graph.Edges = append(graph.Edges, domain.DiagnosticEntityEdge{From: from, To: to, Type: kind})
	}
	addEvidence := func(item domain.DiagnosticEvidence) {
		item.ID = fmt.Sprintf("evidence:%s:%d", item.Source, len(graph.Evidence)+1)
		if item.Status == "" {
			item.Status = EvidenceObserved
		}
		if item.Strength == "" {
			item.Strength = EvidenceDirect
		}
		if item.ObservedAt.IsZero() {
			item.Freshness = EvidenceMissing
			if item.Status == EvidenceObserved {
				item.Status = EvidenceMissing
			}
		} else if now.Sub(item.ObservedAt) > options.MaxAge || item.ObservedAt.After(now.Add(time.Minute)) {
			item.Freshness = EvidenceStale
		} else {
			item.Freshness = "fresh"
		}
		if item.Freshness == EvidenceStale && item.Status == EvidenceObserved {
			item.Status = EvidenceStale
		}
		graph.Evidence = append(graph.Evidence, item)
	}
	addEvidence(domain.DiagnosticEvidence{Source: "_cluster/health", EntityID: clusterID, ObservedAt: observedAt(s.OverviewObservedAt, s.CapturedAt), Values: map[string]any{"status": s.Overview.Status, "unassigned_shards": s.Overview.UnassignedShards, "heap_percent": s.Overview.HeapPercent}})
	addEvidence(domain.DiagnosticEvidence{Source: "_cluster/stats", EntityID: clusterID, ObservedAt: observedAt(s.OverviewObservedAt, s.CapturedAt), Values: map[string]any{"heap_percent": s.Overview.HeapPercent, "thread_pool_queue": s.Overview.ThreadPoolQueue, "thread_pool_active": s.Overview.ThreadPoolActive, "thread_pool_rejected": s.Overview.ThreadPoolRejected}})
	for _, idx := range s.Indices {
		id := "index:" + idx.Name
		addEntity(domain.DiagnosticEntity{ID: id, Type: "index", Name: idx.Name, ParentID: clusterID})
		addEdge(clusterID, id, "contains")
		addEvidence(domain.DiagnosticEvidence{Source: "_cat/indices", EntityID: id, ObservedAt: observedAt(s.IndicesObservedAt, s.CapturedAt), Values: map[string]any{"status": idx.Status, "primaries": idx.Primaries, "replicas": idx.Replicas, "docs": idx.Docs, "deleted_docs": idx.DeletedDocs, "primary_store_bytes": idx.PrimaryStoreBytes}})
	}
	for _, node := range s.Explorer.Nodes {
		id := nodeEntityID(node.Name)
		addEntity(domain.DiagnosticEntity{ID: id, Type: "node", Name: node.Name, ParentID: clusterID})
		addEdge(clusterID, id, "contains")
		addEvidence(domain.DiagnosticEvidence{Source: "_nodes/stats", EntityID: id, ObservedAt: observedAt(s.ExplorerObservedAt, s.CapturedAt), Values: map[string]any{"heap_percent": node.HeapPercent, "thread_pool_queue": node.ThreadPoolQueue, "thread_pool_active": node.ThreadPoolActive, "thread_pool_rejected": node.ThreadPoolRejected}})
	}
	for _, shard := range s.Explorer.Shards {
		indexID := "index:" + shard.Index
		addEntity(domain.DiagnosticEntity{ID: indexID, Type: "index", Name: shard.Index, ParentID: clusterID})
		addEdge(clusterID, indexID, "contains")
		shardID := fmt.Sprintf("shard:%s:%s:%s", shard.Index, shard.Shard, strings.ToLower(shard.Primary))
		addEntity(domain.DiagnosticEntity{ID: shardID, Type: "shard", Name: shard.Index + "[" + shard.Shard + "]", ParentID: indexID})
		addEdge(indexID, shardID, "has_shard")
		if shard.Node != "" && !strings.EqualFold(shard.State, "UNASSIGNED") {
			nodeID := nodeEntityID(shard.Node)
			addEntity(domain.DiagnosticEntity{ID: nodeID, Type: "node", Name: shard.Node, ParentID: clusterID})
			addEdge(clusterID, nodeID, "contains")
			addEdge(shardID, nodeID, "allocated_to")
		}
		addEvidence(domain.DiagnosticEvidence{Source: "_cat/shards", EntityID: shardID, ObservedAt: observedAt(s.ExplorerObservedAt, s.CapturedAt), Values: map[string]any{"index": shard.Index, "shard": shard.Shard, "primary": shard.Primary, "state": shard.State, "node": shard.Node, "unassigned_reason": shard.UnassignedReason}})
		if shard.AllocationExplain != nil {
			addEvidence(domain.DiagnosticEvidence{Source: "_cluster/allocation/explain", EntityID: shardID, ObservedAt: observedAt(s.ExplorerObservedAt, s.CapturedAt), Values: shard.AllocationExplain})
		}
	}
	indexNodeShards := make(map[string]int)
	for _, shard := range s.Explorer.Shards {
		if shard.Node != "" && !strings.EqualFold(shard.State, "UNASSIGNED") {
			indexNodeShards[shard.Index+"\x00"+shard.Node]++
		}
	}
	placementKeys := make([]string, 0, len(indexNodeShards))
	for key := range indexNodeShards {
		placementKeys = append(placementKeys, key)
	}
	sort.Strings(placementKeys)
	for _, key := range placementKeys {
		parts := strings.SplitN(key, "\x00", 2)
		if len(parts) != 2 {
			continue
		}
		addEvidence(domain.DiagnosticEvidence{Source: "_cat/shards/index_node_summary", EntityID: "index:" + parts[0], ObservedAt: observedAt(s.ExplorerObservedAt, s.CapturedAt), Strength: EvidenceIndirect, Values: map[string]any{"index": parts[0], "node": parts[1], "assigned_shards": indexNodeShards[key]}})
	}
	shardCounts := make(map[string]int)
	for _, shard := range s.Explorer.Shards {
		if shard.Node != "" && !strings.EqualFold(shard.State, "UNASSIGNED") {
			shardCounts[shard.Node]++
		}
	}
	nodeNames := make([]string, 0, len(shardCounts))
	for nodeName := range shardCounts {
		nodeNames = append(nodeNames, nodeName)
	}
	sort.Strings(nodeNames)
	for _, nodeName := range nodeNames {
		addEvidence(domain.DiagnosticEvidence{Source: "_cat/shards/placement_summary", EntityID: nodeEntityID(nodeName), ObservedAt: observedAt(s.ExplorerObservedAt, s.CapturedAt), Strength: EvidenceIndirect, Values: map[string]any{"node": nodeName, "assigned_shards": shardCounts[nodeName]}})
	}
	for _, inspection := range s.InspectionHistory {
		id := fmt.Sprintf("inspection:%d", inspection.ID)
		addEntity(domain.DiagnosticEntity{ID: id, Type: "inspection", Name: fmt.Sprintf("inspection-%d", inspection.ID), ParentID: clusterID})
		addEdge(clusterID, id, "has_inspection")
		addEvidence(domain.DiagnosticEvidence{Source: "inspection_history", EntityID: id, ObservedAt: inspection.CreatedAt, Values: map[string]any{"inspection_id": inspection.ID, "status": inspection.Status, "finding_count": inspection.FindingCount}})
	}
	for _, point := range s.Performance {
		id := nodeEntityID(point.NodeName)
		if point.NodeName == "" && point.NodeID != "" {
			id = "node-id:" + point.NodeID
		}
		addEntity(domain.DiagnosticEntity{ID: id, Type: "node", Name: point.NodeName, ParentID: clusterID})
		addEdge(clusterID, id, "contains")
		addEvidence(domain.DiagnosticEvidence{Source: "performance_samples", EntityID: id, ObservedAt: point.ObservedAt, Values: map[string]any{"node_id": point.NodeID, "cpu_percent": point.CPUPercent, "heap_percent": point.HeapPercent, "heap_used_bytes": point.HeapUsedBytes, "heap_max_bytes": point.HeapMaxBytes, "thread_pool_queue": point.Queue, "rejected_per_second": point.RejectedPerSec, "gc_time_delta_ms": point.GCTimeDeltaMS, "gc_count": point.GCCount, "gc_time_millis": point.GCTimeMillis, "search_query_total": point.SearchQueryTotal, "search_query_time_millis": point.SearchQueryTimeMillis, "indexing_total": point.IndexingTotal, "indexing_time_millis": point.IndexingTimeMillis}})
	}
	for _, state := range s.Collection {
		status := state.Status
		if status == "" {
			status = EvidenceMissing
		}
		graph.DataQuality = append(graph.DataQuality, domain.DiagnosticDataQuality{Source: state.Source, Status: status, Message: state.Message, At: state.ObservedAt})
		if status == EvidenceFailed || status == EvidenceMissing {
			addEvidence(domain.DiagnosticEvidence{Source: state.Source, EntityID: clusterID, ObservedAt: state.ObservedAt, Status: status, Strength: EvidenceDirect, Values: map[string]any{"message": state.Message}})
		}
	}
	qualitySet := make(map[string]bool, len(graph.DataQuality))
	for _, item := range graph.DataQuality {
		qualitySet[item.Source+"|"+item.Status+"|"+item.Message] = true
	}
	for _, issue := range s.CollectionIssues {
		key := issue.Source + "|" + EvidenceFailed + "|" + issue.Message
		if !qualitySet[key] {
			graph.DataQuality = append(graph.DataQuality, domain.DiagnosticDataQuality{Source: issue.Source, Status: EvidenceFailed, Message: issue.Message, At: issue.ObservedAt})
			qualitySet[key] = true
		}
		alreadyRepresented := false
		for _, item := range graph.Evidence {
			message, _ := item.Values["message"].(string)
			if item.Source == issue.Source && item.Status == EvidenceFailed && message == issue.Message {
				alreadyRepresented = true
				break
			}
		}
		if !alreadyRepresented {
			addEvidence(domain.DiagnosticEvidence{Source: issue.Source, EntityID: clusterID, ObservedAt: issue.ObservedAt, Status: EvidenceFailed, Values: map[string]any{"message": issue.Message}})
		}
	}
	graph.Correlations = correlateEvidence(graph, options.TemporalWindow)
	graph.Correlations = append(graph.Correlations, correlateTelemetry(graph, options.TemporalWindow)...)
	sort.Slice(graph.Correlations, func(i, j int) bool { return graph.Correlations[i].ID < graph.Correlations[j].ID })
	sort.Slice(graph.Entities, func(i, j int) bool { return graph.Entities[i].ID < graph.Entities[j].ID })
	sort.Slice(graph.Edges, func(i, j int) bool {
		if graph.Edges[i].From != graph.Edges[j].From {
			return graph.Edges[i].From < graph.Edges[j].From
		}
		if graph.Edges[i].To != graph.Edges[j].To {
			return graph.Edges[i].To < graph.Edges[j].To
		}
		return graph.Edges[i].Type < graph.Edges[j].Type
	})
	return graph
}

func nodeEntityID(name string) string { return "node:" + name }

func correlateEvidence(graph domain.DiagnosticEvidenceGraph, window time.Duration) []domain.DiagnosticCorrelation {
	byNode := map[string][]domain.DiagnosticEvidence{}
	for _, item := range graph.Evidence {
		if item.EntityID != "" && strings.HasPrefix(item.EntityID, "node:") && item.Status == EvidenceObserved && item.Freshness == "fresh" {
			byNode[item.EntityID] = append(byNode[item.EntityID], item)
		}
	}
	shardSummaries := make(map[string]domain.DiagnosticEvidence)
	totalShards := 0
	for node, items := range byNode {
		for _, item := range items {
			if item.Source == "_cat/shards/placement_summary" {
				shardSummaries[node] = item
				if count, ok := item.Values["assigned_shards"].(int); ok {
					totalShards += count
				}
				break
			}
		}
	}
	averageShards := 0.0
	if len(shardSummaries) > 0 {
		averageShards = float64(totalShards) / float64(len(shardSummaries))
	}
	out := make([]domain.DiagnosticCorrelation, 0)
	for node, items := range byNode {
		cpuBySource := map[string][]domain.DiagnosticEvidence{}
		heapBySource := map[string][]domain.DiagnosticEvidence{}
		var shardSummary *domain.DiagnosticEvidence
		for i := range items {
			item := items[i]
			if value, ok := item.Values["cpu_percent"].(float64); ok && value >= 75 {
				cpuBySource[item.Source] = append(cpuBySource[item.Source], item)
			}
			if value, ok := item.Values["heap_percent"].(float64); ok && value >= 80 {
				heapBySource[item.Source] = append(heapBySource[item.Source], item)
			}
			if item.Source == "_cat/shards/placement_summary" {
				shardSummary = &items[i]
			}
		}
		var bestCPU, bestHeap *domain.DiagnosticEvidence
		bestDelta := time.Duration(1<<63 - 1)
		for cpuSource, cpuItems := range cpuBySource {
			sort.Slice(cpuItems, func(i, j int) bool { return cpuItems[i].ObservedAt.Before(cpuItems[j].ObservedAt) })
			for heapSource, heapItems := range heapBySource {
				if cpuSource == heapSource {
					continue
				}
				sort.Slice(heapItems, func(i, j int) bool { return heapItems[i].ObservedAt.Before(heapItems[j].ObservedAt) })
				for _, cpu := range cpuItems {
					index := sort.Search(len(heapItems), func(i int) bool { return !heapItems[i].ObservedAt.Before(cpu.ObservedAt) })
					for _, candidate := range []int{index - 1, index} {
						if candidate < 0 || candidate >= len(heapItems) {
							continue
						}
						heap := heapItems[candidate]
						delta := cpu.ObservedAt.Sub(heap.ObservedAt)
						if delta < 0 {
							delta = -delta
						}
						if delta > window {
							continue
						}
						tieBreak := bestCPU != nil && delta == bestDelta && cpu.ObservedAt.Equal(bestCPU.ObservedAt) && cpu.ID+heap.ID < bestCPU.ID+bestHeap.ID
						if bestCPU == nil || delta < bestDelta || (delta == bestDelta && cpu.ObservedAt.After(bestCPU.ObservedAt)) || tieBreak {
							bestCPU, bestHeap, bestDelta = &cpu, &heap, delta
						}
					}
				}
			}
		}
		if bestCPU != nil {
			start, end := bestCPU.ObservedAt, bestHeap.ObservedAt
			if start.After(end) {
				start, end = end, start
			}
			out = append(out, domain.DiagnosticCorrelation{ID: "coincident-node-pressure:" + node + ":" + bestCPU.ID + ":" + bestHeap.ID, Kind: "coincident_node_pressure", EntityIDs: []string{node}, EvidenceIDs: []string{bestCPU.ID, bestHeap.ID}, WindowStart: start, WindowEnd: end, Strength: EvidenceTemporal, Causal: false, Explanation: "CPU and JVM heap pressure were observed on the same node within the correlation window; this is temporal co-occurrence, not proof that either signal caused the other."})
		}
		if shardSummary == nil {
			continue
		}
		countValue, _ := shardSummary.Values["assigned_shards"].(int)
		if countValue < 20 || len(shardSummaries) < 2 || averageShards <= 0 || float64(countValue)-averageShards < averageShards*0.5 {
			continue
		}
		var cpuEvidence *domain.DiagnosticEvidence
		for _, evidence := range items {
			if cpu, ok := evidence.Values["cpu_percent"].(float64); ok && cpu >= 75 {
				if cpuEvidence == nil || evidence.ObservedAt.After(cpuEvidence.ObservedAt) {
					item := evidence
					cpuEvidence = &item
				}
			}
		}
		if cpuEvidence == nil {
			continue
		}
		delta := cpuEvidence.ObservedAt.Sub(shardSummary.ObservedAt)
		if delta < 0 {
			delta = -delta
		}
		if delta > window {
			continue
		}
		windowStart, windowEnd := shardSummary.ObservedAt, cpuEvidence.ObservedAt
		if windowStart.After(windowEnd) {
			windowStart, windowEnd = windowEnd, windowStart
		}
		out = append(out, domain.DiagnosticCorrelation{ID: "node-pressure-shard-concentration:" + node, Kind: "node_pressure_with_shard_concentration", EntityIDs: []string{node}, EvidenceIDs: []string{cpuEvidence.ID, shardSummary.ID}, WindowStart: windowStart, WindowEnd: windowEnd, Strength: EvidenceIndirect, Causal: false, Explanation: fmt.Sprintf("The node has %d assigned shards versus a %.1f average while elevated CPU was observed within the correlation window. This structural and temporal association does not establish that shard count caused CPU pressure.", countValue, averageShards)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// LinkFindingsToEvidence attaches graph evidence references without rewriting
// the rule's original evidence or inferring a relationship from severity.
func LinkFindingsToEvidence(report *domain.DiagnosticReport) {
	if report == nil {
		return
	}
	for i := range report.Findings {
		finding := &report.Findings[i]
		refs := make(map[string]bool)
		for _, original := range finding.Evidence {
			entityID := ""
			if name, ok := original.Values["index"].(string); ok && name != "" {
				entityID = "index:" + name
			}
			if name, ok := original.Values["node"].(string); ok && name != "" {
				entityID = nodeEntityID(name)
			}
			if name, ok := original.Values["node_name"].(string); ok && name != "" {
				entityID = nodeEntityID(name)
			}
			if original.Source == "_cluster/allocation/explain" || original.Source == "_cat/shards" {
				index, _ := original.Values["index"].(string)
				shard := fmt.Sprint(original.Values["shard"])
				primary := strings.ToLower(fmt.Sprint(original.Values["primary"]))
				if value, ok := original.Values["primary"].(bool); ok {
					if value {
						primary = "p"
					} else {
						primary = "r"
					}
				}
				if primary == "true" {
					primary = "p"
				}
				if primary == "false" || primary == "" {
					primary = "r"
				}
				if index != "" && shard != "" {
					entityID = fmt.Sprintf("shard:%s:%s:%s", index, shard, primary)
				}
			}
			for _, candidate := range report.EvidenceGraph.Evidence {
				sourceMatches := candidate.Source == original.Source || (strings.HasPrefix(original.Source, "_nodes/stats/") && candidate.Source == "_nodes/stats")
				if !sourceMatches {
					continue
				}
				if entityID != "" && candidate.EntityID != entityID {
					continue
				}
				if !original.ObservedAt.IsZero() && !candidate.ObservedAt.Equal(original.ObservedAt) {
					continue
				}
				refs[candidate.ID] = true
			}
		}
		finding.EvidenceRefs = finding.EvidenceRefs[:0]
		for id := range refs {
			finding.EvidenceRefs = append(finding.EvidenceRefs, id)
		}
		sort.Strings(finding.EvidenceRefs)
	}
}
