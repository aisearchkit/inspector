package diagnostics

import (
	"fmt"
	"sort"
	"strings"

	"github.com/aisearchkit/inspector/internal/domain"
)

type rootCauseSpec struct {
	key, kind, title, description, relationship string
	causal                                      bool
}

// AnalyzeRootCauses derives explainable candidates from findings and evidence.
// Correlation is retained as correlation; this analyzer never upgrades temporal
// co-occurrence or structural association into a causal claim.
func AnalyzeRootCauses(report *domain.DiagnosticReport) {
	if report == nil {
		return
	}
	report.RootCauses = nil
	report.Recommendations = nil
	groups := map[string]*domain.DiagnosticRootCause{}
	specs := map[string]rootCauseSpec{}
	add := func(spec rootCauseSpec, findingID, correlationID string, entityIDs []string, evidenceIDs []string) {
		rc := groups[spec.key]
		if rc == nil {
			rc = &domain.DiagnosticRootCause{MessageCode: rootCauseMessageCode(spec.key), MessageParams: rootCauseMessageParams(spec.key, report), ID: "root-cause:" + spec.key, Kind: spec.kind, Title: spec.title, Description: spec.description, Causal: spec.causal, RelationshipType: spec.relationship,
				FindingIDs: []string{}, CorrelationIDs: []string{}, SupportingEvidenceIDs: []string{}, ContradictingEvidenceIDs: []string{}, Impact: []domain.DiagnosticImpact{}}
			groups[spec.key], specs[spec.key] = rc, spec
		}
		if findingID != "" {
			rc.FindingIDs = appendUnique(rc.FindingIDs, findingID)
		}
		if correlationID != "" {
			rc.CorrelationIDs = appendUnique(rc.CorrelationIDs, correlationID)
		}
		for _, id := range evidenceIDs {
			rc.SupportingEvidenceIDs = appendUnique(rc.SupportingEvidenceIDs, id)
		}
		for _, id := range entityIDs {
			addImpact(report, rc, id)
		}
	}

	for _, f := range report.Findings {
		var spec rootCauseSpec
		switch f.Code {
		case "SHARDS_UNASSIGNED":
			deciders := allocationDeciders(f.Evidence)
			if len(deciders) > 0 {
				byKind := map[string][]string{}
				for _, decider := range deciders {
					kind, _ := classifyAllocation([]string{decider})
					byKind[kind] = append(byKind[kind], decider)
				}
				kinds := make([]string, 0, len(byKind))
				for kind := range byKind {
					kinds = append(kinds, kind)
				}
				sort.Strings(kinds)
				evidenceIDs := append([]string(nil), f.EvidenceRefs...)
				entities := findingEntityIDs(f)
				for _, kind := range kinds {
					deciderNames := byKind[kind]
					_, title := classifyAllocation(deciderNames)
					candidate := rootCauseSpec{key: "allocation:" + kind, kind: "inferred", title: title, description: "Allocation Explain returned explicit blocking deciders: " + strings.Join(deciderNames, ", ") + ". This is a candidate explanation for the unassigned shards, scoped to the collected explain responses.", relationship: "direct_evidence", causal: true}
					add(candidate, f.ID, "", entities, evidenceIDs)
				}
				continue
			}
			spec = rootCauseSpec{key: "symptom:unassigned-shards", kind: "observed_condition", title: "Unassigned shards are present", description: "Unassigned shards are directly observed, but the available evidence does not identify a specific blocking cause.", relationship: "observed_condition", causal: false}
		case "JVM_HEAP_PRESSURE":
			spec = rootCauseSpec{key: "node:jvm-heap-pressure", kind: "observed_condition", title: "JVM heap pressure", description: "High JVM heap utilization is directly reported. This identifies a pressure condition, not its upstream workload or allocation cause.", relationship: "observed_condition"}
		case "THREAD_POOL_REJECTIONS":
			spec = rootCauseSpec{key: "cluster:thread-pool-rejections", kind: "observed_condition", title: "Thread-pool rejections", description: "Cumulative thread-pool rejections are directly reported; the counter alone does not establish current saturation or its upstream cause.", relationship: "observed_condition"}
		case "INDEX_WITHOUT_REPLICAS":
			idx := evidenceString(f.Evidence, "index")
			spec = rootCauseSpec{key: "index:no-replicas:" + idx, kind: "configuration_risk", title: "Index has no replica copies", description: "The index configuration reports zero replicas. This is a directly observed resilience risk, not proof of an active outage.", relationship: "direct_configuration"}
		case "SHARD_PLACEMENT_SKEW":
			node := evidenceString(f.Evidence, "max_node")
			spec = rootCauseSpec{key: "node:shard-placement-skew:" + node, kind: "observed_condition", title: "Shard placement is concentrated", description: "Shard placement evidence shows a node above the observed cluster average. This does not prove that skew caused a performance symptom.", relationship: "direct_observation"}
		default:
			continue
		}
		evidenceIDs := append([]string(nil), f.EvidenceRefs...)
		entities := findingEntityIDs(f)
		add(spec, f.ID, "", entities, evidenceIDs)
	}
	for _, c := range report.EvidenceGraph.Correlations {
		var spec rootCauseSpec
		switch c.Kind {
		case "coincident_node_pressure":
			spec = rootCauseSpec{key: "correlation:coincident-node-pressure:" + strings.Join(c.EntityIDs, ","), kind: "correlated_condition", title: "Concurrent CPU and JVM heap pressure", description: "CPU and heap pressure were observed on the same node within the configured time window. Temporal co-occurrence does not establish direction or causality.", relationship: "temporal_correlation", causal: false}
		case "node_pressure_with_shard_concentration":
			spec = rootCauseSpec{key: "correlation:shard-concentration:" + strings.Join(c.EntityIDs, ","), kind: "correlated_condition", title: "CPU pressure coincides with shard concentration", description: "Elevated CPU and above-average shard placement were observed on the same node. This association does not prove shard count caused CPU pressure.", relationship: "indirect_correlation", causal: false}
		case "gc_with_request_service_time_degradation":
			spec = rootCauseSpec{key: "correlation:gc-service-time:" + strings.Join(c.EntityIDs, ","), kind: "correlated_condition", title: "GC pressure coincides with elevated operation service time", description: "Node-level GC time and Search or Indexing average service time worsened in the same sampling interval. This is temporal evidence, not client latency or proof of causality.", relationship: "temporal_correlation", causal: false}
		case "old_gc_pressure_at_high_heap":
			spec = rootCauseSpec{key: "correlation:old-gc-heap:" + strings.Join(c.EntityIDs, ","), kind: "correlated_condition", title: "Old-generation GC activity under high heap occupancy", description: "A recognized old-generation collector counter increased while sampled heap occupancy remained high. Collector naming varies by JVM; this does not prove a memory leak.", relationship: "temporal_correlation", causal: false}
		case "allocation_pressure_with_heap_growth":
			spec = rootCauseSpec{key: "correlation:allocation-heap:" + strings.Join(c.EntityIDs, ","), kind: "correlated_condition", title: "Heap growth coincides with GC activity", description: "Heap occupancy increased across an interval containing GC activity. Net heap growth is not a direct allocation-rate measurement.", relationship: "temporal_correlation", causal: false}
		case "heap_occupancy_forecast_high":
			spec = rootCauseSpec{key: "trend:heap-occupancy-forecast:" + strings.Join(c.EntityIDs, ","), kind: "observed_condition", title: "Heap occupancy may reach a critical level", description: "A short-window linear extrapolation crosses the configured high-occupancy level. This is a heuristic projection, not a probabilistic forecast.", relationship: "trend_projection", causal: false}
		case "heap_occupancy_trending_up":
			spec = rootCauseSpec{key: "trend:heap-occupancy:" + strings.Join(c.EntityIDs, ","), kind: "observed_condition", title: "Heap occupancy is trending upward", description: "Sampled heap occupancy rose across the observation window. A post-GC floor trend requires synchronized GC events or post-collection measurements.", relationship: "temporal_trend", causal: false}
		case "index_shard_concentration_with_node_pressure":
			index := "unknown"
			if len(c.EntityIDs) > 0 {
				index = strings.TrimPrefix(c.EntityIDs[0], "index:")
			}
			spec = rootCauseSpec{key: "correlation:index-hotspot:" + index + ":" + strings.Join(c.EntityIDs, ","), kind: "correlated_condition", title: "Index shard placement overlaps a pressured node", description: "An index has multiple shards on a node with elevated CPU or queue pressure. This nominates a hotspot for investigation; it does not attribute all node load to that index.", relationship: "indirect_correlation", causal: false}
		default:
			continue
		}
		linkedFindings := findingsForCorrelation(report.Findings, c)
		for _, findingID := range linkedFindings {
			add(spec, findingID, c.ID, c.EntityIDs, c.EvidenceIDs)
		}
		if len(linkedFindings) == 0 {
			add(spec, "", c.ID, c.EntityIDs, c.EvidenceIDs)
		}
	}
	// A red cluster and an explicitly evidenced allocation blocker are one incident.
	for _, rc := range groups {
		if rc.Kind == "inferred" && strings.HasPrefix(rc.ID, "root-cause:allocation:") {
			for _, f := range report.Findings {
				if f.Code == "CLUSTER_HEALTH_RED" {
					rc.FindingIDs = appendUnique(rc.FindingIDs, f.ID)
				}
			}
		}
	}
	for _, rc := range groups {
		findContradictingEvidence(report, rc)
	}

	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		rc := groups[key]
		sort.Strings(rc.FindingIDs)
		sort.Strings(rc.CorrelationIDs)
		sort.Strings(rc.SupportingEvidenceIDs)
		sort.Slice(rc.Impact, func(i, j int) bool { return rc.Impact[i].EntityID < rc.Impact[j].EntityID })
		calculateConfidence(report, rc)
		spec := specs[key]
		recommendation := recommendationFor(*rc, spec)
		if recommendation.ID != "" {
			report.Recommendations = append(report.Recommendations, recommendation)
		}
		report.RootCauses = append(report.RootCauses, *rc)
	}
	sort.Slice(report.Recommendations, func(i, j int) bool { return report.Recommendations[i].ID < report.Recommendations[j].ID })
}

func appendUnique(items []string, value string) []string {
	for _, item := range items {
		if item == value {
			return items
		}
	}
	return append(items, value)
}
func evidenceString(items []domain.DiagnosticEvidence, key string) string {
	for _, e := range items {
		if v, ok := e.Values[key].(string); ok && v != "" {
			return v
		}
	}
	return "cluster"
}
func findingEntityIDs(f domain.DiagnosticFinding) []string {
	out := []string{}
	for _, e := range f.Evidence {
		if v, ok := e.Values["index"].(string); ok && v != "" {
			out = appendUnique(out, "index:"+v)
		}
		if v, ok := e.Values["node"].(string); ok && v != "" {
			out = appendUnique(out, nodeEntityID(v))
		}
		if v, ok := e.Values["node_name"].(string); ok && v != "" {
			out = appendUnique(out, nodeEntityID(v))
		}
		if v, ok := e.Values["max_node"].(string); ok && v != "" {
			out = appendUnique(out, nodeEntityID(v))
		}
	}
	return out
}
func allocationDeciders(items []domain.DiagnosticEvidence) []string {
	set := map[string]bool{}
	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			for k, x := range v {
				if strings.EqualFold(k, "decider") {
					if name, ok := x.(string); ok && name != "" { // Only count a decider when its sibling decision is NO.
						if strings.EqualFold(fmt.Sprint(v["decision"]), "NO") {
							set[name] = true
						}
					}
				}
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	for _, e := range items {
		if e.Source == "_cluster/allocation/explain" {
			walk(e.Values)
		}
	}
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
func classifyAllocation(deciders []string) (string, string) {
	joined := strings.ToLower(strings.Join(deciders, " "))
	switch {
	case strings.Contains(joined, "disk_threshold"):
		return "disk_watermark", "Disk watermark blocks shard allocation"
	case strings.Contains(joined, "filter") || strings.Contains(joined, "awareness"):
		return "allocation_constraints", "Allocation filters or awareness constraints block shard allocation"
	case strings.Contains(joined, "enable"):
		return "allocation_disabled", "Shard allocation is disabled by cluster settings"
	case strings.Contains(joined, "same_shard") || strings.Contains(joined, "shards_limit"):
		return "shard_limit", "Shard placement limits block allocation"
	default:
		return "allocation_decider", "Allocation Explain reports blocking allocation deciders"
	}
}
func addImpact(report *domain.DiagnosticReport, rc *domain.DiagnosticRootCause, start string) {
	entities := map[string]domain.DiagnosticEntity{}
	for _, e := range report.EvidenceGraph.Entities {
		entities[e.ID] = e
	}
	adj := map[string][]string{}
	startType := ""
	if entity, ok := entities[start]; ok {
		startType = entity.Type
	}
	for _, edge := range report.EvidenceGraph.Edges {
		if startType == "node" || startType == "shard" {
			adj[edge.To] = append(adj[edge.To], edge.From)
		}
		if startType != "node" {
			adj[edge.From] = append(adj[edge.From], edge.To)
		}
	}
	seen := map[string]bool{start: true}
	queue := []string{start}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		e, ok := entities[id]
		if ok {
			relation := "direct"
			if id != start {
				relation = "downstream"
			}
			rc.Impact = appendImpact(rc.Impact, domain.DiagnosticImpact{EntityID: id, EntityType: e.Type, EntityName: e.Name, Relation: relation})
		}
		for _, next := range adj[id] {
			if !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
}
func findingsForCorrelation(findings []domain.DiagnosticFinding, c domain.DiagnosticCorrelation) []string {
	entities := map[string]bool{}
	for _, id := range c.EntityIDs {
		entities[id] = true
	}
	evidence := map[string]bool{}
	for _, id := range c.EvidenceIDs {
		evidence[id] = true
	}
	out := []string{}
	for _, f := range findings {
		matched := false
		for _, id := range f.EvidenceRefs {
			if evidence[id] {
				matched = true
				break
			}
		}
		if !matched {
			for _, id := range findingEntityIDs(f) {
				if entities[id] {
					matched = true
					break
				}
			}
		}
		if matched {
			out = append(out, f.ID)
		}
	}
	sort.Strings(out)
	return out
}

func findContradictingEvidence(report *domain.DiagnosticReport, rc *domain.DiagnosticRootCause) {
	supported := map[string]bool{}
	for _, id := range rc.SupportingEvidenceIDs {
		supported[id] = true
	}
	entities := map[string]bool{}
	for _, impact := range rc.Impact {
		entities[impact.EntityID] = true
	}
	for _, e := range report.EvidenceGraph.Evidence {
		if supported[e.ID] || !entities[e.EntityID] || e.Status != EvidenceObserved || e.Freshness != "fresh" {
			continue
		}
		contradicts := false
		if rc.ID == "root-cause:node:jvm-heap-pressure" {
			if value, ok := e.Values["heap_percent"].(float64); ok && value < 80 {
				contradicts = true
			}
		}
		if strings.Contains(rc.ID, "no-replicas") {
			if value, ok := e.Values["replicas"].(int); ok && value > 0 {
				contradicts = true
			}
		}
		if contradicts {
			rc.ContradictingEvidenceIDs = appendUnique(rc.ContradictingEvidenceIDs, e.ID)
		}
	}
	sort.Strings(rc.ContradictingEvidenceIDs)
}

func appendImpact(items []domain.DiagnosticImpact, item domain.DiagnosticImpact) []domain.DiagnosticImpact {
	for _, e := range items {
		if e.EntityID == item.EntityID {
			return items
		}
	}
	return append(items, item)
}
func calculateConfidence(report *domain.DiagnosticReport, rc *domain.DiagnosticRootCause) {
	ids := map[string]bool{}
	for _, id := range rc.SupportingEvidenceIDs {
		ids[id] = true
	}
	f := domain.DiagnosticConfidenceFactors{}
	for _, e := range report.EvidenceGraph.Evidence {
		if !ids[e.ID] {
			continue
		}
		switch e.Strength {
		case EvidenceDirect:
			f.DirectEvidence++
		case EvidenceIndirect:
			f.IndirectEvidence++
		case EvidenceTemporal:
			f.TemporalEvidence++
		}
	}
	for _, q := range report.EvidenceGraph.DataQuality {
		switch q.Status {
		case EvidenceMissing:
			f.MissingSources++
		case EvidenceFailed:
			f.FailedSources++
		}
	}
	impactEntities := map[string]bool{}
	for _, impact := range rc.Impact {
		impactEntities[impact.EntityID] = true
	}
	for _, e := range report.EvidenceGraph.Evidence {
		if impactEntities[e.EntityID] && (e.Freshness == EvidenceStale || e.Status == EvidenceStale) {
			f.StaleEvidence++
		}
	}
	for _, correlationID := range rc.CorrelationIDs {
		for _, correlation := range report.EvidenceGraph.Correlations {
			if correlation.ID != correlationID {
				continue
			}
			switch correlation.Strength {
			case EvidenceTemporal:
				f.TemporalEvidence++
			case EvidenceIndirect:
				f.IndirectEvidence++
			}
		}
	}
	available := len(report.EvidenceGraph.DataQuality)
	if available == 0 {
		f.DataQualityCoverage = 1
	} else {
		f.DataQualityCoverage = float64(available-f.MissingSources-f.FailedSources) / float64(available)
		if f.DataQualityCoverage < 0 {
			f.DataQualityCoverage = 0
		}
	}
	f.ContradictingEvidence = len(rc.ContradictingEvidenceIDs)
	// Confidence is an evidence-quality score, not a probability of causation.
	score := 0.25 + float64(f.DirectEvidence)*0.16 + float64(f.IndirectEvidence)*0.08 + float64(f.TemporalEvidence)*0.05
	if f.DirectEvidence+f.IndirectEvidence+f.TemporalEvidence == 0 {
		score = 0.1
	}
	score *= 0.5 + 0.5*f.DataQualityCoverage
	score -= float64(f.MissingSources+f.FailedSources)*0.04 + float64(f.StaleEvidence)*0.05 + float64(f.ContradictingEvidence)*0.08
	if score < 0.05 {
		score = 0.05
	}
	if score > 0.95 {
		score = 0.95
	}
	rc.Confidence = score
	rc.ConfidenceFactors = f
	switch {
	case score >= 0.75:
		rc.ConfidenceLabel = "high"
	case score >= 0.45:
		rc.ConfidenceLabel = "medium"
	default:
		rc.ConfidenceLabel = "low"
	}
}
func recommendationFor(rc domain.DiagnosticRootCause, spec rootCauseSpec) domain.DiagnosticRecommendation {
	r := domain.DiagnosticRecommendation{MessageCode: "RECOMMENDATION_" + strings.ToUpper(rc.Kind), MessageParams: map[string]any{"root_cause_code": rc.MessageCode}, ID: "recommendation:" + strings.TrimPrefix(rc.ID, "root-cause:"), RootCauseIDs: []string{rc.ID}, FindingIDs: append([]string(nil), rc.FindingIDs...)}
	switch rc.Kind {
	case "inferred":
		r.Title = "Resolve the evidenced allocation blocker"
		r.Action = "Inspect the named allocation decider and remediate the underlying disk, filter, awareness, allocation setting, or shard-limit condition. Do not change cluster-wide allocation settings without confirming the intended policy."
		r.Risk = "Cluster-wide allocation changes or forced shard movement can increase disk and network I/O and reduce availability."
		r.Verification = "Re-run allocation explain for affected shards and confirm the decision changes to yes/throttled as appropriate, then verify shard state and cluster health."
	case "observed_condition":
		r.Title = "Validate the observed pressure or placement condition"
		r.Action = "Collect repeated per-node telemetry and compare workload, GC, shard size, disk, and node-role distribution before changing capacity or placement."
		r.Risk = "Premature rebalancing or heap changes can increase recovery cost, GC pressure, and workload disruption."
		r.Verification = "Take follow-up samples and confirm pressure/imbalance trends improve without increasing rejections or unassigned shards."
	case "configuration_risk":
		r.Title = "Review index replica policy"
		r.Action = "Confirm whether zero replicas is intentional; if not, plan replica configuration against eligible data-node capacity."
		r.Risk = "Adding replicas consumes disk, network and recovery bandwidth; insufficient eligible nodes can leave replicas unassigned."
		r.Verification = "Verify replica count, shard allocation and cluster health after the change."
	case "correlated_condition":
		r.Title = "Validate the correlated signals"
		r.Action = "Collect synchronized repeated CPU, heap, GC, workload and shard-placement samples; treat the relationship as a hypothesis until controlled evidence supports causality."
		r.Risk = "Acting on correlation alone may trigger unnecessary shard movement or capacity changes."
		r.Verification = "Confirm the signals persist across multiple windows and test whether changes in the suspected factor precede corresponding metric changes."
	default:
		return domain.DiagnosticRecommendation{}
	}
	_ = spec
	return r
}

// rootCauseMessageCode maps internal evidence-group identities to stable API message codes.
// Dynamic index/node identifiers are deliberately excluded from the localization key.
func rootCauseMessageCode(key string) string {
	switch {
	case strings.HasPrefix(key, "allocation:"):
		return "ROOT_CAUSE_ALLOCATION_" + strings.ToUpper(strings.TrimPrefix(key, "allocation:"))
	case key == "symptom:unassigned-shards":
		return "ROOT_CAUSE_UNASSIGNED_SHARDS"
	case strings.HasPrefix(key, "node:jvm-heap-pressure"):
		return "ROOT_CAUSE_JVM_HEAP_PRESSURE"
	case strings.HasPrefix(key, "cluster:thread-pool-rejections"):
		return "ROOT_CAUSE_THREAD_POOL_REJECTIONS"
	case strings.HasPrefix(key, "index:no-replicas:"):
		return "ROOT_CAUSE_INDEX_NO_REPLICAS"
	case strings.HasPrefix(key, "node:shard-placement-skew:"):
		return "ROOT_CAUSE_SHARD_PLACEMENT_SKEW"
	case strings.HasPrefix(key, "correlation:coincident-node-pressure:"):
		return "ROOT_CAUSE_CONCURRENT_NODE_PRESSURE"
	case strings.HasPrefix(key, "correlation:shard-concentration:"):
		return "ROOT_CAUSE_SHARD_CONCENTRATION_CPU"
	case strings.HasPrefix(key, "correlation:gc-service-time:"):
		return "ROOT_CAUSE_GC_SERVICE_TIME"
	case strings.HasPrefix(key, "correlation:old-gc-heap:"):
		return "ROOT_CAUSE_OLD_GC_HIGH_HEAP"
	case strings.HasPrefix(key, "correlation:allocation-heap:"):
		return "ROOT_CAUSE_HEAP_GROWTH_GC"
	case strings.HasPrefix(key, "trend:heap-occupancy-forecast:"):
		return "ROOT_CAUSE_HEAP_FORECAST"
	case strings.HasPrefix(key, "trend:heap-occupancy:"):
		return "ROOT_CAUSE_HEAP_TREND"
	case strings.HasPrefix(key, "correlation:index-hotspot:"):
		return "ROOT_CAUSE_INDEX_NODE_HOTSPOT"
	default:
		return "ROOT_CAUSE_UNKNOWN"
	}
}

func rootCauseMessageParams(key string, report *domain.DiagnosticReport) map[string]any {
	params := map[string]any{}
	if strings.HasPrefix(key, "index:no-replicas:") {
		params["index"] = strings.TrimPrefix(key, "index:no-replicas:")
	}
	if strings.HasPrefix(key, "node:shard-placement-skew:") {
		params["node"] = strings.TrimPrefix(key, "node:shard-placement-skew:")
	}
	if strings.HasPrefix(key, "correlation:index-hotspot:") {
		parts := strings.SplitN(strings.TrimPrefix(key, "correlation:index-hotspot:"), ":", 2)
		if len(parts) > 0 {
			params["index"] = parts[0]
		}
	}
	if strings.HasPrefix(key, "allocation:") {
		kind := strings.TrimPrefix(key, "allocation:")
		var deciders []string
		for _, finding := range report.Findings {
			if finding.Code != "SHARDS_UNASSIGNED" {
				continue
			}
			for _, item := range finding.Evidence {
				if values, ok := item.Values["blocking_deciders"].(map[string]int); ok {
					for name := range values {
						deciders = append(deciders, name)
					}
				}
			}
		}
		sort.Strings(deciders)
		params["allocation_kind"] = kind
		if len(deciders) > 0 {
			params["deciders"] = strings.Join(deciders, ", ")
		}
	}
	return params
}
