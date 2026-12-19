package diagnostics

import (
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

const validationWindow = 5 * time.Minute
const minimumValidationSamples = 3

// ValidateRootCauses enriches current candidates with repeated-run history,
// retained metric windows and explicitly recorded operator interventions.
// It never upgrades an observational association to proven causality.
func ValidateRootCauses(report *domain.DiagnosticReport, history []domain.DiagnosticRun, samples []domain.PerformanceSample, interventions []domain.DiagnosticIntervention) {
	if report == nil {
		return
	}
	runs := append([]domain.DiagnosticRun(nil), history...)
	runs = append(runs, domain.DiagnosticRun{GeneratedAt: report.GeneratedAt, Report: mustMarshal(report)})
	sort.Slice(runs, func(i, j int) bool {
		if runs[i].GeneratedAt.Equal(runs[j].GeneratedAt) {
			return runs[i].ID < runs[j].ID
		}
		return runs[i].GeneratedAt.Before(runs[j].GeneratedAt)
	})
	present := map[string]domain.DiagnosticRootCause{}
	for _, root := range report.RootCauses {
		present[root.ID] = root
	}
	allIDs := map[string]bool{}
	for _, run := range runs {
		for _, root := range decodeRootCauses(run.Report) {
			allIDs[root.ID] = true
		}
	}
	for id := range present {
		allIDs[id] = true
	}
	ids := make([]string, 0, len(allIDs))
	for id := range allIDs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	report.RootCauseValidations = make([]domain.DiagnosticRootCauseValidation, 0, len(ids))
	for _, id := range ids {
		validation := domain.DiagnosticRootCauseValidation{RootCauseID: id, Status: "candidate", MetricChanges: []domain.DiagnosticMetricChange{}, Interventions: []domain.DiagnosticInterventionResult{}, Limitations: []string{}}
		var timestamps []time.Time
		var lastRoot *domain.DiagnosticRootCause
		absentBetween := false
		seenOnce := false
		previousPresent := time.Time{}
		for _, run := range runs {
			found := false
			for _, root := range decodeRootCauses(run.Report) {
				if root.ID == id {
					found = true
					copyRoot := root
					lastRoot = &copyRoot
					break
				}
			}
			if found {
				timestamps = append(timestamps, run.GeneratedAt)
				if seenOnce && absentBetween {
					validation.Status = "recurring"
				}
				if seenOnce && !absentBetween {
					gap := run.GeneratedAt.Sub(previousPresent)
					if gap <= 10*time.Minute {
						validation.ActiveDurationSeconds += math.Max(0, gap.Seconds())
					} else if validation.Status != "recurring" {
						validation.Status = "repeated"
					}
				}
				seenOnce = true
				absentBetween = false
				previousPresent = run.GeneratedAt
			} else if seenOnce {
				absentBetween = true
			}
		}
		if len(timestamps) > 0 {
			validation.FirstSeenAt = timestamps[0]
			validation.LastSeenAt = timestamps[len(timestamps)-1]
			validation.DurationSeconds = math.Max(0, timestamps[len(timestamps)-1].Sub(timestamps[0]).Seconds())
			validation.ObservationCount = len(timestamps)
		}
		validation.HistoricalSupport = float64(len(timestamps)) / float64(max(1, len(runs)))
		validation.ObservationCoverage = historyCoverage(runs)
		if validation.Status != "recurring" && len(timestamps) >= 2 && validation.ActiveDurationSeconds >= 60 {
			validation.Status = "persistent"
		} else if validation.Status != "recurring" && len(timestamps) >= 2 && validation.DurationSeconds >= 60 {
			validation.Status = "repeated"
		}
		if lastRoot != nil {
			validation.HistoricalConfidence = lastRoot.Confidence * (0.7 + 0.3*validation.HistoricalSupport) * (0.5 + 0.5*validation.ObservationCoverage)
			if validation.HistoricalConfidence > 0.95 {
				validation.HistoricalConfidence = 0.95
			}
		}
		metricRoot, active := present[id]
		if !active && lastRoot != nil {
			metricRoot = *lastRoot
		}
		if lastRoot != nil {
			count, first, last, persistent := metricPersistence(metricRoot, samples)
			validation.MetricObservationCount, validation.MetricWindowStart, validation.MetricWindowEnd, validation.MetricPersistent = count, first, last, persistent
			if persistent {
				metricDuration := last.Sub(first).Seconds()
				if metricDuration > validation.DurationSeconds {
					validation.DurationSeconds = metricDuration
				}
				if metricDuration > validation.ActiveDurationSeconds {
					validation.ActiveDurationSeconds = metricDuration
				}
				if validation.Status != "recurring" {
					validation.Status = "persistent"
				}
			}
		}
		if !active && len(timestamps) > 0 && validation.Status != "persistent" {
			if currentEvidenceComplete(report, metricRoot) {
				validation.Status = "resolved"
			} else {
				validation.Status = "unverified"
				validation.Limitations = append(validation.Limitations, "The candidate is absent from the latest report, but failed or missing telemetry prevents confirming resolution.")
			}
		}
		if len(timestamps) > 0 && validation.Status != "resolved" {
			validation.MetricChanges = metricChangesAround(timestamps[0], rootNodeIDs(lastRoot), samples)
			if len(validation.MetricChanges) == 0 {
				validation.Limitations = append(validation.Limitations, "No retained node-level samples cover the five-minute pre/post candidate window.")
			}
		}
		for _, intervention := range interventions {
			if intervention.RootCauseID != id {
				continue
			}
			validation.Interventions = append(validation.Interventions, compareIntervention(intervention, rootNodeIDs(lastRoot), samples))
		}
		if len(validation.Interventions) == 0 {
			validation.CausalAssessment = "not_tested"
		} else {
			observationalChange, controlledChange, conflicting := false, false, false
			for _, result := range validation.Interventions {
				switch result.Assessment {
				case "improvement_observed", "worsening_observed", "its_change_observed":
					observationalChange = true
				case "controlled_improvement_observed", "controlled_worsening_observed":
					controlledChange = true
				}
				if result.Assessment == "improvement_observed" || result.Assessment == "controlled_improvement_observed" {
					for _, other := range validation.Interventions {
						if other.Assessment == "worsening_observed" || other.Assessment == "controlled_worsening_observed" {
							conflicting = true
							break
						}
					}
				}
			}
			switch {
			case conflicting:
				validation.CausalAssessment = "conflicting_intervention_results"
			case controlledChange:
				validation.CausalAssessment = "controlled_intervention_associated_change"
			case observationalChange:
				validation.CausalAssessment = "intervention_associated_change"
			default:
				validation.CausalAssessment = "inconclusive"
			}
			validation.Limitations = append(validation.Limitations, "Interrupted time-series and difference-in-differences estimates remain observational; non-random control selection, parallel-trend violations and unmeasured workload changes can still bias the result. They are not proof of causality.")
		}
		if validation.ObservationCount < 2 {
			validation.Limitations = append(validation.Limitations, "Only one diagnostic observation is available; persistence and recurrence cannot yet be established.")
		}
		if validation.ObservationCoverage < 0.8 {
			validation.Limitations = append(validation.Limitations, "Historical diagnostic data quality is incomplete; confidence calibration is conservative.")
		}
		report.RootCauseValidations = append(report.RootCauseValidations, validation)
	}
}

func mustMarshal(report *domain.DiagnosticReport) json.RawMessage {
	raw, _ := json.Marshal(struct {
		RootCauses    []domain.DiagnosticRootCause   `json:"root_causes"`
		EvidenceGraph domain.DiagnosticEvidenceGraph `json:"evidence_graph"`
	}{report.RootCauses, report.EvidenceGraph})
	return raw
}
func decodeRootCauses(raw json.RawMessage) []domain.DiagnosticRootCause {
	var value struct {
		RootCauses []domain.DiagnosticRootCause `json:"root_causes"`
	}
	_ = json.Unmarshal(raw, &value)
	return value.RootCauses
}
func historyCoverage(runs []domain.DiagnosticRun) float64 {
	var total, observed int
	for _, run := range runs {
		var value struct {
			EvidenceGraph domain.DiagnosticEvidenceGraph `json:"evidence_graph"`
		}
		if json.Unmarshal(run.Report, &value) != nil {
			continue
		}
		for _, quality := range value.EvidenceGraph.DataQuality {
			total++
			if quality.Status == EvidenceObserved {
				observed++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(observed) / float64(total)
}

func rootNodeIDs(root *domain.DiagnosticRootCause) []string {
	if root == nil {
		return nil
	}
	out := []string{}
	for _, impact := range root.Impact {
		if impact.EntityType == "node" {
			out = append(out, impact.EntityID)
		}
	}
	sort.Strings(out)
	return out
}
func matchesNode(nodes map[string]bool, sample domain.PerformanceSample) bool {
	return nodes["node:"+sample.NodeName] || nodes["node:"+sample.NodeID] || nodes["node-id:"+sample.NodeID]
}

func metricPersistence(root domain.DiagnosticRootCause, samples []domain.PerformanceSample) (int, time.Time, time.Time, bool) {
	nodes := map[string]bool{}
	for _, id := range rootNodeIDs(&root) {
		nodes[id] = true
	}
	if len(nodes) == 0 {
		return 0, time.Time{}, time.Time{}, false
	}
	qualifying := []time.Time{}
	for _, sample := range samples {
		if !matchesNode(nodes, sample) {
			continue
		}
		high := false
		switch {
		case strings.Contains(root.ID, "jvm-heap-pressure"):
			high = sample.HeapUsedPercent >= 80
		case strings.Contains(root.ID, "coincident-node-pressure"):
			high = sample.CPUPercent >= 75 && sample.HeapUsedPercent >= 80
		case strings.Contains(root.ID, "shard-concentration"), strings.Contains(root.ID, "cpu-pressure"):
			high = sample.CPUPercent >= 75
		default:
			continue
		}
		if high {
			qualifying = append(qualifying, sample.ObservedAt)
		}
	}
	sort.Slice(qualifying, func(i, j int) bool { return qualifying[i].Before(qualifying[j]) })
	if len(qualifying) == 0 {
		return 0, time.Time{}, time.Time{}, false
	}
	bestStart, bestEnd := qualifying[0], qualifying[0]
	segmentStart, segmentEnd := qualifying[0], qualifying[0]
	segmentCount, bestCount := 1, 1
	for _, at := range qualifying[1:] {
		if at.Sub(segmentEnd) <= 30*time.Second {
			segmentEnd = at
			segmentCount++
		} else {
			if segmentEnd.Sub(segmentStart) > bestEnd.Sub(bestStart) {
				bestStart, bestEnd, bestCount = segmentStart, segmentEnd, segmentCount
			}
			segmentStart, segmentEnd, segmentCount = at, at, 1
		}
	}
	if segmentEnd.Sub(segmentStart) > bestEnd.Sub(bestStart) {
		bestStart, bestEnd, bestCount = segmentStart, segmentEnd, segmentCount
	}
	return len(qualifying), bestStart, bestEnd, bestCount >= 3 && bestEnd.Sub(bestStart) >= time.Minute
}

func currentEvidenceComplete(report *domain.DiagnosticReport, root domain.DiagnosticRootCause) bool {
	if report == nil || len(report.EvidenceGraph.DataQuality) == 0 {
		return false
	}
	relevant := func(source string) bool {
		switch {
		case strings.Contains(root.ID, "allocation:") || strings.Contains(root.ID, "unassigned-shards"):
			return source == "_cluster/health" || source == "cluster explorer" || strings.HasPrefix(source, "_cluster/allocation/explain")
		case strings.Contains(root.ID, "jvm-heap-pressure") || strings.Contains(root.ID, "coincident-node-pressure") || strings.Contains(root.ID, "shard-concentration"):
			return source == "cluster explorer" || source == "performance_samples"
		case strings.Contains(root.ID, "no-replicas"):
			return source == "_cat/indices"
		default:
			return true
		}
	}
	checked := 0
	for _, item := range report.EvidenceGraph.DataQuality {
		if !relevant(item.Source) {
			continue
		}
		checked++
		if item.Status == EvidenceMissing || item.Status == EvidenceFailed || item.Status == EvidenceStale {
			return false
		}
	}
	if checked == 0 {
		return false
	}
	for _, issue := range report.CollectionIssues {
		if strings.Contains(root.ID, "allocation:") && strings.HasPrefix(issue.Source, "_cluster/allocation/explain") {
			return false
		}
		if (strings.Contains(root.ID, "jvm-heap-pressure") || strings.Contains(root.ID, "coincident-node-pressure") || strings.Contains(root.ID, "shard-concentration")) && (issue.Source == "performance validation samples" || issue.Source == "performance history" || issue.Source == "cluster explorer") {
			return false
		}
	}
	return true
}

func metricChangesAround(at time.Time, nodeIDs []string, samples []domain.PerformanceSample) []domain.DiagnosticMetricChange {
	if len(nodeIDs) == 0 {
		return nil
	}
	nodes := map[string]bool{}
	for _, id := range nodeIDs {
		nodes[id] = true
	}
	before, after := []domain.PerformanceSample{}, []domain.PerformanceSample{}
	for _, sample := range samples {
		if !matchesNode(nodes, sample) {
			continue
		}
		if !sample.ObservedAt.Before(at.Add(-validationWindow)) && sample.ObservedAt.Before(at) {
			before = append(before, sample)
		}
		if !sample.ObservedAt.Before(at) && sample.ObservedAt.Before(at.Add(validationWindow)) {
			after = append(after, sample)
		}
	}
	return summarizeMetricChanges(before, after)
}
func compareIntervention(event domain.DiagnosticIntervention, nodeIDs []string, samples []domain.PerformanceSample) domain.DiagnosticInterventionResult {
	return AnalyzeIntervention(event, nodeIDs, samples)
}

func average(samples []domain.PerformanceSample, value func(domain.PerformanceSample) float64) float64 {
	if len(samples) == 0 {
		return 0
	}
	var total float64
	for _, sample := range samples {
		total += value(sample)
	}
	return total / float64(len(samples))
}
func counterRate(samples []domain.PerformanceSample, value func(domain.PerformanceSample) map[string]int64) float64 {
	byNode := map[string][]domain.PerformanceSample{}
	for _, sample := range samples {
		byNode[sample.NodeID+"|"+sample.NodeName] = append(byNode[sample.NodeID+"|"+sample.NodeName], sample)
	}
	var totalDelta, totalSeconds float64
	for _, rows := range byNode {
		sort.Slice(rows, func(i, j int) bool { return rows[i].ObservedAt.Before(rows[j].ObservedAt) })
		for i := 1; i < len(rows); i++ {
			seconds := rows[i].ObservedAt.Sub(rows[i-1].ObservedAt).Seconds()
			if seconds <= 0 {
				continue
			}
			old, current := value(rows[i-1]), value(rows[i])
			for key, previous := range old {
				if next, ok := current[key]; ok && next >= previous {
					totalDelta += float64(next - previous)
				}
			}
			totalSeconds += seconds
		}
	}
	if totalSeconds == 0 {
		return 0
	}
	return totalDelta / totalSeconds
}

func summarizeMetricChanges(before, after []domain.PerformanceSample) []domain.DiagnosticMetricChange {
	if len(before) == 0 || len(after) == 0 {
		return []domain.DiagnosticMetricChange{}
	}
	metrics := []struct {
		name  string
		value func([]domain.PerformanceSample) float64
	}{
		{"cpu_percent", func(rows []domain.PerformanceSample) float64 {
			return average(rows, func(s domain.PerformanceSample) float64 { return s.CPUPercent })
		}},
		{"heap_used_percent", func(rows []domain.PerformanceSample) float64 {
			return average(rows, func(s domain.PerformanceSample) float64 { return s.HeapUsedPercent })
		}},
		{"thread_pool_queue", func(rows []domain.PerformanceSample) float64 {
			return average(rows, func(s domain.PerformanceSample) float64 {
				var n int64
				for _, v := range s.ThreadPoolQueue {
					n += v
				}
				return float64(n)
			})
		}},
		{"gc_time_ms_per_minute", func(rows []domain.PerformanceSample) float64 {
			return counterRate(rows, func(s domain.PerformanceSample) map[string]int64 { return s.GCTimeMillis }) * 60
		}},
		{"rejections_per_second", func(rows []domain.PerformanceSample) float64 {
			return counterRate(rows, func(s domain.PerformanceSample) map[string]int64 { return s.ThreadPoolRejected })
		}},
	}
	out := make([]domain.DiagnosticMetricChange, 0, len(metrics))
	for _, metric := range metrics {
		old, new := metric.value(before), metric.value(after)
		change := domain.DiagnosticMetricChange{Metric: metric.name, Before: old, After: new, Delta: new - old, SamplesBefore: len(before), SamplesAfter: len(after), Status: "unchanged"}
		if old != 0 {
			change.DeltaPercent = (new - old) / old * 100
		} else if new > 0 {
			change.DeltaPercent = 100
		}
		if change.DeltaPercent <= -10 {
			change.Status = "improved"
		} else if change.DeltaPercent >= 10 {
			change.Status = "worsened"
		}
		out = append(out, change)
	}
	return out
}
