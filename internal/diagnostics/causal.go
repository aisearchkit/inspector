package diagnostics

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

// AnalyzeIntervention performs a segmented time-series analysis around an
// operator-recorded intervention. When control nodes are supplied, it also
// estimates a difference-in-differences contrast. This remains observational:
// node selection and unmeasured confounding prevent a causal-proof claim.
func AnalyzeIntervention(event domain.DiagnosticIntervention, treatedNodeIDs []string, samples []domain.PerformanceSample) domain.DiagnosticInterventionResult {
	result := domain.DiagnosticInterventionResult{
		InterventionID: event.ID, Title: event.Title, Action: event.Action,
		OccurredAt: event.OccurredAt, MetricChanges: []domain.DiagnosticMetricChange{},
		ITS: []domain.DiagnosticITSMetric{}, Confounders: event.Confounders,
		Assessment: "insufficient_samples",
	}
	treated := nodeSet(treatedNodeIDs)
	controls := nodeSet(event.ControlNodeIDs)
	preTreated, postTreated := splitSamples(samples, treated, event.OccurredAt)
	result.BeforeSamples, result.AfterSamples = len(preTreated), len(postTreated)
	result.MetricChanges = summarizeMetricChanges(preTreated, postTreated)
	if !validInterventionWindow(preTreated) || !validInterventionWindow(postTreated) {
		return result
	}
	preControl, postControl := []domain.PerformanceSample{}, []domain.PerformanceSample{}
	controlCoverageValid := true
	if len(controls) > 0 {
		preControl, postControl = splitSamples(samples, controls, event.OccurredAt)
		result.ControlBeforeSamples, result.ControlAfterSamples = len(preControl), len(postControl)
		controlCoverageValid = validInterventionWindow(preControl) && validInterventionWindow(postControl)
	}
	for _, metric := range []string{"cpu_percent", "heap_used_percent", "thread_pool_queue"} {
		analysis := analyzeSegmentedMetric(metric, preTreated, postTreated)
		if len(controls) > 0 {
			if !controlCoverageValid {
				analysis.Status = "control_insufficient_samples"
			} else {
				control := analyzeSegmentedMetric(metric, preControl, postControl)
				analysis.ControlLevelChange = control.LevelChange
				analysis.DifferenceInDifferences = analysis.LevelChange - control.LevelChange
				analysis.ControlPreSamples, analysis.ControlPostSamples = control.PreSamples, control.PostSamples
				analysis.Status = "controlled_no_clear_change"
				if analysis.DifferenceInDifferences <= -math.Max(1, math.Abs(analysis.LevelChange)*0.1) {
					analysis.Status = "controlled_improvement_observed"
				} else if analysis.DifferenceInDifferences >= math.Max(1, math.Abs(analysis.LevelChange)*0.1) {
					analysis.Status = "controlled_worsening_observed"
				}
			}
		}
		result.ITS = append(result.ITS, analysis)
	}
	if len(controls) > 0 {
		if !controlCoverageValid {
			result.Assessment = "control_insufficient_samples"
		} else {
			improved, worsened := false, false
			for _, item := range result.ITS {
				improved = improved || item.Status == "controlled_improvement_observed"
				worsened = worsened || item.Status == "controlled_worsening_observed"
			}
			switch {
			case improved && !worsened:
				result.Assessment = "controlled_improvement_observed"
			case worsened && !improved:
				result.Assessment = "controlled_worsening_observed"
			default:
				result.Assessment = "controlled_no_clear_change"
			}
		}
	} else {
		improved, worsened, trendChanged := false, false, false
		for _, change := range result.MetricChanges {
			if change.Metric == "cpu_percent" || change.Metric == "heap_used_percent" || change.Metric == "thread_pool_queue" {
				improved = improved || change.Status == "improved"
				worsened = worsened || change.Status == "worsened"
			}
		}
		for _, item := range result.ITS {
			trendChanged = trendChanged || item.Status == "level_or_trend_change_observed"
		}
		switch {
		case improved && !worsened:
			result.Assessment = "improvement_observed"
		case worsened && !improved:
			result.Assessment = "worsening_observed"
		case trendChanged:
			result.Assessment = "its_change_observed"
		default:
			result.Assessment = "no_clear_change"
		}
	}
	return result
}

func nodeSet(ids []string) map[string]bool {
	set := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		set[id] = true
		set["node:"+id] = true
		set["node-id:"+id] = true
	}
	return set
}

func sampleBelongsTo(nodes map[string]bool, sample domain.PerformanceSample) bool {
	if len(nodes) == 0 {
		return false
	}
	return nodes["node:"+sample.NodeName] || nodes["node:"+sample.NodeID] || nodes["node-id:"+sample.NodeID] || nodes[sample.NodeName] || nodes[sample.NodeID]
}

func validInterventionWindow(samples []domain.PerformanceSample) bool {
	if len(samples) < minimumValidationSamples {
		return false
	}
	if samples[len(samples)-1].ObservedAt.Sub(samples[0].ObservedAt) < time.Minute {
		return false
	}
	for i := 1; i < len(samples); i++ {
		gap := samples[i].ObservedAt.Sub(samples[i-1].ObservedAt)
		if gap <= 0 || gap > 30*time.Second {
			return false
		}
	}
	return true
}

func splitSamples(samples []domain.PerformanceSample, nodes map[string]bool, at time.Time) ([]domain.PerformanceSample, []domain.PerformanceSample) {
	before, after := []domain.PerformanceSample{}, []domain.PerformanceSample{}
	for _, sample := range samples {
		if !sampleBelongsTo(nodes, sample) {
			continue
		}
		if !sample.ObservedAt.Before(at.Add(-validationWindow)) && sample.ObservedAt.Before(at) {
			before = append(before, sample)
		} else if !sample.ObservedAt.Before(at) && sample.ObservedAt.Before(at.Add(validationWindow)) {
			after = append(after, sample)
		}
	}
	sort.Slice(before, func(i, j int) bool { return before[i].ObservedAt.Before(before[j].ObservedAt) })
	sort.Slice(after, func(i, j int) bool { return after[i].ObservedAt.Before(after[j].ObservedAt) })
	return before, after
}

func metricValue(metric string, sample domain.PerformanceSample) float64 {
	switch metric {
	case "cpu_percent":
		return sample.CPUPercent
	case "heap_used_percent":
		return sample.HeapUsedPercent
	case "thread_pool_queue":
		var total int64
		for _, value := range sample.ThreadPoolQueue {
			total += value
		}
		return float64(total)
	default:
		return 0
	}
}

type point struct{ x, y float64 }

func analyzeSegmentedMetric(metric string, before, after []domain.PerformanceSample) domain.DiagnosticITSMetric {
	result := domain.DiagnosticITSMetric{Metric: metric, PreSamples: len(before), PostSamples: len(after), Status: "insufficient_samples"}
	if len(before) < minimumValidationSamples || len(after) < minimumValidationSamples {
		return result
	}
	origin := before[0].ObservedAt
	pre := make([]point, 0, len(before))
	post := make([]point, 0, len(after))
	for _, sample := range before {
		pre = append(pre, point{x: sample.ObservedAt.Sub(origin).Minutes(), y: metricValue(metric, sample)})
	}
	for _, sample := range after {
		post = append(post, point{x: sample.ObservedAt.Sub(origin).Minutes(), y: metricValue(metric, sample)})
	}
	preSlope, preIntercept := linearFit(pre)
	postSlope, postIntercept := linearFit(post)
	boundary := after[0].ObservedAt.Sub(origin).Minutes()
	result.PreSlopePerMinute = preSlope
	result.PostSlopePerMinute = postSlope
	result.LevelChange = postIntercept + postSlope*boundary - (preIntercept + preSlope*boundary)
	result.Status = "no_clear_change"
	if math.Abs(result.LevelChange) >= 1 || math.Abs(postSlope-preSlope) >= 0.5 {
		result.Status = "level_or_trend_change_observed"
	}
	return result
}

func linearFit(points []point) (slope, intercept float64) {
	if len(points) == 0 {
		return 0, 0
	}
	var sx, sy, sxx, sxy float64
	for _, p := range points {
		sx += p.x
		sy += p.y
		sxx += p.x * p.x
		sxy += p.x * p.y
	}
	n := float64(len(points))
	denominator := n*sxx - sx*sx
	if math.Abs(denominator) < 1e-12 {
		return 0, sy / n
	}
	slope = (n*sxy - sx*sy) / denominator
	intercept = (sy - slope*sx) / n
	return slope, intercept
}
