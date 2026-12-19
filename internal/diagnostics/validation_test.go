package diagnostics

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

func validationRoot(id string) domain.DiagnosticRootCause {
	return domain.DiagnosticRootCause{ID: id, Title: "CPU pressure", Confidence: 0.7, Impact: []domain.DiagnosticImpact{{EntityID: "node:data-a", EntityType: "node", EntityName: "data-a"}}}
}
func validationRun(at time.Time, roots ...domain.DiagnosticRootCause) domain.DiagnosticRun {
	raw, _ := json.Marshal(map[string]any{"root_causes": roots, "evidence_graph": domain.DiagnosticEvidenceGraph{DataQuality: []domain.DiagnosticDataQuality{{Source: "performance_samples", Status: EvidenceObserved}, {Source: "_nodes/stats", Status: EvidenceObserved}}}})
	return domain.DiagnosticRun{GeneratedAt: at, Report: raw}
}
func sampleAt(at time.Time, cpu, heap float64) domain.PerformanceSample {
	return domain.PerformanceSample{NodeID: "n1", NodeName: "data-a", ObservedAt: at, CPUPercent: cpu, HeapUsedPercent: heap, ThreadPoolQueue: map[string]int64{"write": 10}}
}

func TestValidateRootCausesTracksPersistenceAndMetricChanges(t *testing.T) {
	start := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	root := validationRoot("root-a")
	report := domain.DiagnosticReport{GeneratedAt: start.Add(2 * time.Minute), RootCauses: []domain.DiagnosticRootCause{root}, EvidenceGraph: domain.DiagnosticEvidenceGraph{DataQuality: []domain.DiagnosticDataQuality{{Source: "metrics", Status: EvidenceObserved}}}}
	history := []domain.DiagnosticRun{validationRun(start, root)}
	samples := []domain.PerformanceSample{}
	for i := 0; i < 3; i++ {
		samples = append(samples, sampleAt(start.Add(time.Duration(i-3)*time.Minute), 90, 88))
	}
	for i := 0; i < 3; i++ {
		samples = append(samples, sampleAt(start.Add(time.Duration(i)*time.Minute), 50, 60))
	}
	ValidateRootCauses(&report, history, samples, nil)
	if len(report.RootCauseValidations) != 1 {
		t.Fatalf("unexpected validation rows: %+v", report.RootCauseValidations)
	}
	v := report.RootCauseValidations[0]
	if v.Status != "persistent" || v.ObservationCount != 2 || v.HistoricalSupport != 1 || v.HistoricalConfidence != root.Confidence {
		t.Fatalf("unexpected persistence assessment: %+v", v)
	}
	if len(v.MetricChanges) != 5 || v.MetricChanges[0].Status != "improved" {
		t.Fatalf("expected before/after metric comparison: %+v", v.MetricChanges)
	}
}

func TestValidateRootCausesTracksResolutionAndRecurrence(t *testing.T) {
	start := time.Date(2026, 12, 11, 11, 0, 0, 0, time.UTC)
	root := validationRoot("root-a")
	resolved := domain.DiagnosticReport{GeneratedAt: start.Add(2 * time.Minute), RootCauses: []domain.DiagnosticRootCause{}, EvidenceGraph: domain.DiagnosticEvidenceGraph{DataQuality: []domain.DiagnosticDataQuality{{Source: "health", Status: EvidenceObserved}}}}
	ValidateRootCauses(&resolved, []domain.DiagnosticRun{validationRun(start, root)}, nil, nil)
	if len(resolved.RootCauseValidations) != 1 || resolved.RootCauseValidations[0].Status != "resolved" {
		t.Fatalf("expected resolved state: %+v", resolved.RootCauseValidations)
	}

	recurrent := domain.DiagnosticReport{GeneratedAt: start.Add(3 * time.Minute), RootCauses: []domain.DiagnosticRootCause{root}}
	history := []domain.DiagnosticRun{validationRun(start, root), validationRun(start.Add(time.Minute)), validationRun(start.Add(2 * time.Minute))}
	ValidateRootCauses(&recurrent, history, nil, nil)
	if len(recurrent.RootCauseValidations) != 1 || recurrent.RootCauseValidations[0].Status != "recurring" {
		t.Fatalf("expected recurring state: %+v", recurrent.RootCauseValidations)
	}
}

func TestInterventionComparisonRequiresSamplesAndNeverClaimsCausality(t *testing.T) {
	start := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	eventAt := start.Add(10 * time.Minute)
	root := validationRoot("root-a")
	report := domain.DiagnosticReport{GeneratedAt: start.Add(20 * time.Minute), RootCauses: []domain.DiagnosticRootCause{root}}
	samples := []domain.PerformanceSample{}
	for i := 0; i < 7; i++ {
		samples = append(samples, sampleAt(eventAt.Add(-70*time.Second+time.Duration(i)*10*time.Second), 90, 90))
		samples = append(samples, sampleAt(eventAt.Add(time.Duration(i)*10*time.Second), 50, 60))
	}
	event := domain.DiagnosticIntervention{ID: 7, RootCauseID: "root-a", Title: "Reduce query concurrency", OccurredAt: eventAt, Action: "Reduced search concurrency"}
	ValidateRootCauses(&report, []domain.DiagnosticRun{validationRun(start, root)}, samples, []domain.DiagnosticIntervention{event})
	v := report.RootCauseValidations[0]
	if len(v.Interventions) != 1 || v.Interventions[0].Assessment != "improvement_observed" {
		t.Fatalf("expected intervention-associated improvement: %+v", v.Interventions)
	}
	if v.CausalAssessment != "intervention_associated_change" {
		t.Fatalf("unexpected assessment: %s", v.CausalAssessment)
	}
	if len(v.Limitations) == 0 {
		t.Fatal("causal limitations must be explicit")
	}

	insufficient := AnalyzeIntervention(event, []string{"node:data-a"}, samples[:2])
	if insufficient.Assessment != "insufficient_samples" {
		t.Fatalf("insufficient samples must not be interpreted: %+v", insufficient)
	}
}

func TestInterruptedTimeSeriesRejectsSparseOrGappedSamples(t *testing.T) {
	at := time.Date(2026, 12, 11, 22, 0, 0, 0, time.UTC)
	event := domain.DiagnosticIntervention{OccurredAt: at}
	samples := []domain.PerformanceSample{}
	for i := 0; i < 3; i++ {
		samples = append(samples, sampleAt(at.Add(time.Duration(i-3)*time.Minute), 90, 90))
		samples = append(samples, sampleAt(at.Add(time.Duration(i)*time.Minute), 50, 50))
	}
	result := AnalyzeIntervention(event, []string{"node:data-a"}, samples)
	if result.Assessment != "insufficient_samples" {
		t.Fatalf("sparse observations must not qualify as an ITS window: %+v", result)
	}
}

func TestHistoricalConfidenceDecreasesWithIncompleteRunHistory(t *testing.T) {
	start := time.Date(2026, 12, 11, 13, 0, 0, 0, time.UTC)
	root := validationRoot("root-a")
	full := validationRun(start, root)
	partialRaw, _ := json.Marshal(map[string]any{"root_causes": []domain.DiagnosticRootCause{root}, "evidence_graph": domain.DiagnosticEvidenceGraph{DataQuality: []domain.DiagnosticDataQuality{{Source: "indices", Status: EvidenceFailed}}}})
	partial := domain.DiagnosticRun{GeneratedAt: start.Add(time.Minute), Report: partialRaw}
	report := domain.DiagnosticReport{GeneratedAt: start.Add(2 * time.Minute), RootCauses: []domain.DiagnosticRootCause{root}}
	ValidateRootCauses(&report, []domain.DiagnosticRun{full, partial}, nil, nil)
	if report.RootCauseValidations[0].ObservationCoverage >= 1 {
		t.Fatalf("incomplete historical data should lower coverage: %+v", report.RootCauseValidations[0])
	}
}

func TestContinuousMetricWindowsCanEstablishPersistence(t *testing.T) {
	start := time.Date(2026, 12, 11, 14, 0, 0, 0, time.UTC)
	root := validationRoot("root-cause:node:jvm-heap-pressure")
	report := domain.DiagnosticReport{GeneratedAt: start.Add(3 * time.Minute), RootCauses: []domain.DiagnosticRootCause{root}}
	samples := []domain.PerformanceSample{}
	for i := 0; i < 7; i++ {
		samples = append(samples, sampleAt(start.Add(time.Duration(i)*10*time.Second), 91, 90))
	}
	ValidateRootCauses(&report, nil, samples, nil)
	validation := report.RootCauseValidations[0]
	if validation.Status != "persistent" || !validation.MetricPersistent || validation.MetricObservationCount != 7 || validation.MetricWindowEnd.Sub(validation.MetricWindowStart) < time.Minute {
		t.Fatalf("continuous high heap samples should establish sustained pressure: %+v", validation)
	}
}

func TestMissingTelemetryDoesNotMarkCandidateResolved(t *testing.T) {
	start := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	root := validationRoot("root-a")
	report := domain.DiagnosticReport{GeneratedAt: start.Add(time.Minute), RootCauses: []domain.DiagnosticRootCause{}, EvidenceGraph: domain.DiagnosticEvidenceGraph{DataQuality: []domain.DiagnosticDataQuality{{Source: "_nodes/stats", Status: EvidenceFailed}}}}
	ValidateRootCauses(&report, []domain.DiagnosticRun{validationRun(start, root)}, nil, nil)
	if report.RootCauseValidations[0].Status != "unverified" {
		t.Fatalf("failed telemetry cannot prove resolution: %+v", report.RootCauseValidations[0])
	}
}

func TestMetricPersistenceRejectsLargeSamplingGaps(t *testing.T) {
	start := time.Date(2026, 12, 11, 16, 0, 0, 0, time.UTC)
	root := validationRoot("root-cause:node:jvm-heap-pressure")
	samples := []domain.PerformanceSample{sampleAt(start, 90, 90), sampleAt(start.Add(time.Minute), 90, 90), sampleAt(start.Add(2*time.Minute), 90, 90)}
	count, _, _, persistent := metricPersistence(root, samples)
	if count != 3 || persistent {
		t.Fatalf("widely spaced samples must not be considered a continuous pressure window: count=%d persistent=%v", count, persistent)
	}
}

func TestSparseDiagnosticRunsAreRepeatedNotPersistent(t *testing.T) {
	start := time.Date(2026, 12, 11, 17, 0, 0, 0, time.UTC)
	root := validationRoot("root-a")
	report := domain.DiagnosticReport{GeneratedAt: start.Add(time.Hour), RootCauses: []domain.DiagnosticRootCause{root}}
	ValidateRootCauses(&report, []domain.DiagnosticRun{validationRun(start, root)}, nil, nil)
	if report.RootCauseValidations[0].Status != "repeated" || report.RootCauseValidations[0].ActiveDurationSeconds != 0 {
		t.Fatalf("large gaps must not be counted as continuous persistence: %+v", report.RootCauseValidations[0])
	}
}

func TestMetricComparisonCalculatesGCAndRejectionRates(t *testing.T) {
	start := time.Date(2026, 12, 11, 18, 0, 0, 0, time.UTC)
	before := []domain.PerformanceSample{
		{NodeID: "n1", ObservedAt: start, CPUPercent: 50, GCTimeMillis: map[string]int64{"young": 100}, ThreadPoolRejected: map[string]int64{"write": 100}},
		{NodeID: "n1", ObservedAt: start.Add(time.Minute), CPUPercent: 50, GCTimeMillis: map[string]int64{"young": 160}, ThreadPoolRejected: map[string]int64{"write": 160}},
	}
	after := []domain.PerformanceSample{
		{NodeID: "n1", ObservedAt: start.Add(2 * time.Minute), CPUPercent: 50, GCTimeMillis: map[string]int64{"young": 200}, ThreadPoolRejected: map[string]int64{"write": 200}},
		{NodeID: "n1", ObservedAt: start.Add(3 * time.Minute), CPUPercent: 50, GCTimeMillis: map[string]int64{"young": 220}, ThreadPoolRejected: map[string]int64{"write": 220}},
	}
	changes := summarizeMetricChanges(before, after)
	values := map[string]domain.DiagnosticMetricChange{}
	for _, change := range changes {
		values[change.Metric] = change
	}
	if values["gc_time_ms_per_minute"].Before != 60 || values["gc_time_ms_per_minute"].After != 20 || values["rejections_per_second"].Before != 1 || values["rejections_per_second"].After != 1.0/3.0 {
		t.Fatalf("unexpected counter rate comparison: %+v", values)
	}
}

func TestHistoricalConfidenceIsAdjustedByDataCoverage(t *testing.T) {
	start := time.Date(2026, 12, 11, 19, 0, 0, 0, time.UTC)
	root := validationRoot("root-a")
	complete := validationRun(start, root)
	incompleteRaw, _ := json.Marshal(map[string]any{"root_causes": []domain.DiagnosticRootCause{root}, "evidence_graph": domain.DiagnosticEvidenceGraph{DataQuality: []domain.DiagnosticDataQuality{{Source: "health", Status: EvidenceFailed}}}})
	incomplete := domain.DiagnosticRun{GeneratedAt: start.Add(time.Minute), Report: incompleteRaw}
	base := domain.DiagnosticReport{GeneratedAt: start.Add(2 * time.Minute), RootCauses: []domain.DiagnosticRootCause{root}, EvidenceGraph: domain.DiagnosticEvidenceGraph{DataQuality: []domain.DiagnosticDataQuality{{Source: "health", Status: EvidenceObserved}}}}
	degraded := base
	ValidateRootCauses(&base, []domain.DiagnosticRun{complete}, nil, nil)
	ValidateRootCauses(&degraded, []domain.DiagnosticRun{complete, incomplete}, nil, nil)
	if degraded.RootCauseValidations[0].HistoricalConfidence >= base.RootCauseValidations[0].HistoricalConfidence {
		t.Fatalf("incomplete history should reduce calibrated confidence: full=%+v degraded=%+v", base.RootCauseValidations[0], degraded.RootCauseValidations[0])
	}
}

func TestControlledInterruptedTimeSeriesUsesDifferenceInDifferences(t *testing.T) {
	at := time.Date(2026, 12, 11, 20, 0, 0, 0, time.UTC)
	event := domain.DiagnosticIntervention{ID: 9, RootCauseID: "root-a", Title: "Reduce load", Action: "Reduced search concurrency", OccurredAt: at, ControlNodeIDs: []string{"control-b"}, Confounders: map[string]string{"deployment": "none", "traffic": "stable"}}
	samples := []domain.PerformanceSample{}
	for i := 0; i < 7; i++ {
		beforeAt := at.Add(-70*time.Second + time.Duration(i)*10*time.Second)
		afterAt := at.Add(time.Duration(i) * 10 * time.Second)
		samples = append(samples, sampleAt(beforeAt, 85, 80))
		samples = append(samples, domain.PerformanceSample{NodeID: "n2", NodeName: "control-b", ObservedAt: beforeAt, CPUPercent: 60, HeapUsedPercent: 65})
		samples = append(samples, sampleAt(afterAt, 50, 55))
		samples = append(samples, domain.PerformanceSample{NodeID: "n2", NodeName: "control-b", ObservedAt: afterAt, CPUPercent: 60, HeapUsedPercent: 65})
	}
	result := AnalyzeIntervention(event, []string{"node:data-a"}, samples)
	if result.Assessment != "controlled_improvement_observed" || result.ControlBeforeSamples != 7 || result.ControlAfterSamples != 7 {
		t.Fatalf("expected controlled improvement, got %+v", result)
	}
	if len(result.ITS) != 3 || result.ITS[0].DifferenceInDifferences >= 0 || result.ITS[0].Status != "controlled_improvement_observed" {
		t.Fatalf("expected negative controlled CPU difference-in-differences: %+v", result.ITS)
	}
	if result.Confounders["traffic"] != "stable" {
		t.Fatalf("confounders must remain auditable: %+v", result.Confounders)
	}
	root := validationRoot("root-a")
	report := domain.DiagnosticReport{GeneratedAt: at.Add(10 * time.Minute), RootCauses: []domain.DiagnosticRootCause{root}}
	ValidateRootCauses(&report, []domain.DiagnosticRun{validationRun(at.Add(-time.Minute), root)}, samples, []domain.DiagnosticIntervention{event})
	if report.RootCauseValidations[0].CausalAssessment != "controlled_intervention_associated_change" {
		t.Fatalf("controlled support must be surfaced distinctly from unadjusted change: %+v", report.RootCauseValidations[0])
	}
}

func TestInterruptedTimeSeriesCapturesTrendChangeWithoutControl(t *testing.T) {
	at := time.Date(2026, 12, 11, 21, 0, 0, 0, time.UTC)
	before := []domain.PerformanceSample{}
	after := []domain.PerformanceSample{}
	for i := 0; i < 7; i++ {
		before = append(before, sampleAt(at.Add(-70*time.Second+time.Duration(i)*10*time.Second), 50+float64(i)*2, 60))
		after = append(after, sampleAt(at.Add(time.Duration(i)*10*time.Second), 70-float64(i)*2, 60))
	}
	analysis := analyzeSegmentedMetric("cpu_percent", before, after)
	if analysis.PreSamples != 7 || analysis.PostSamples != 7 || analysis.PreSlopePerMinute <= 0 || analysis.PostSlopePerMinute >= 0 {
		t.Fatalf("expected ITS to detect trend reversal: %+v", analysis)
	}
}
