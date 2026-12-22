// Package inspection implements inspection history and diagnostic analysis use cases.
package inspection

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	performanceapp "github.com/aisearchkit/inspector/internal/application/performance"
	"github.com/aisearchkit/inspector/internal/datagrid"
	"github.com/aisearchkit/inspector/internal/diagnostics"
	"github.com/aisearchkit/inspector/internal/domain"
	legacyinspection "github.com/aisearchkit/inspector/internal/inspection"
	platformengine "github.com/aisearchkit/inspector/internal/platform/engine"
	"github.com/aisearchkit/inspector/internal/repository"
)

type Service struct {
	clusters           repository.ClusterRepository
	records            repository.InspectionRepository
	engine             *diagnostics.Engine
	diagnosticRecords  repository.DiagnosticsRepository
	performanceRecords repository.PerformanceRepository
}

func New(clusters repository.ClusterRepository, records repository.InspectionRepository, diagnosticRecords repository.DiagnosticsRepository, performanceRecords ...repository.PerformanceRepository) *Service {
	service := &Service{clusters: clusters, records: records, engine: diagnostics.Default(), diagnosticRecords: diagnosticRecords}
	if len(performanceRecords) > 0 {
		service.performanceRecords = performanceRecords[0]
	}
	return service
}
func (s *Service) List(id int64) ([]domain.Inspection, error) { return s.records.ListInspections(id) }
func (s *Service) ListPage(id int64, q datagrid.Query) (datagrid.Page[domain.Inspection], error) {
	return s.records.ListInspectionsPage(id, q)
}
func (s *Service) client(id int64) (platformengine.EngineAdapter, error) {
	c, err := s.clusters.GetCluster(id)
	if err != nil {
		return nil, err
	}
	return platformengine.NewEngineAdapter(c)
}
func (s *Service) Run(ctx context.Context, id int64) (map[string]any, error) {
	startedAt := time.Now().UTC()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cl, err := s.client(id)
	if err != nil {
		return nil, err
	}
	if err := platformengine.RequireCapability(cl.Capabilities(), "cluster_health"); err != nil {
		return nil, err
	}
	o, err := cl.Overview(ctx)
	if err != nil {
		return nil, err
	}
	if err := platformengine.RequireCapability(cl.Capabilities(), "index_inventory"); err != nil {
		return nil, err
	}
	var indices []platformengine.Index
	if summary, ok := cl.(interface {
		IndicesSummary(context.Context) ([]platformengine.Index, error)
	}); ok {
		indices, err = summary.IndicesSummary(ctx)
	} else {
		indices, err = cl.Indices(ctx)
	}
	if err != nil {
		return nil, err
	}
	findings := legacyinspection.Default().Run(legacyinspection.Snapshot{Overview: o, Indices: indices})
	checks := buildBaselineChecks(o, indices, findings)
	finishedAt := time.Now().UTC()
	result := map[string]any{
		"findings":     findings,
		"checks":       checks,
		"started_at":   startedAt,
		"finished_at":  finishedAt,
		"duration_ms":  finishedAt.Sub(startedAt).Milliseconds(),
		"data_sources": []string{"/", "/_cluster/health", "/_cluster/stats", "/_nodes/stats/jvm,fs,process,thread_pool", "/_cat/indices"},
	}
	raw, _ := json.Marshal(result)
	saved, err := s.records.SaveInspection(domain.Inspection{ClusterID: id, Status: "completed", FindingCount: len(findings), Findings: raw})
	if err != nil {
		return nil, err
	}
	result["id"] = saved.ID
	result["status"] = "completed"
	result["finding_count"] = len(findings)
	return result, nil
}

type baselineCheck struct {
	Code        string `json:"code"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	Description string `json:"description"`
	Checked     int    `json:"checked"`
	Findings    int    `json:"findings"`
	Source      string `json:"source"`
}

func buildBaselineChecks(o platformengine.Overview, indices []platformengine.Index, findings []legacyinspection.Finding) []baselineCheck {
	type definition struct {
		code, title, description, source string
		checked                          int
	}
	defs := []definition{
		{"CLUSTER_HEALTH", "集群健康状态", "检查集群是否处于 green 状态。", "_cluster/health", 1},
		{"JVM_HEAP", "JVM 堆内存压力", "检查集群节点 JVM 堆使用率是否达到告警阈值（80% / 90%）。", "/_nodes/stats/jvm,fs,process,thread_pool", o.Nodes},
		{"UNASSIGNED_SHARDS", "未分配分片", "检查集群是否存在未分配分片。", "_cluster/health", 1},
		{"SHARD_COUNT", "集群分片数量", "检查集群分片总数是否超过 1,000。", "_cluster/health", 1},
		{"ZERO_REPLICAS", "索引副本安全", "检查开放索引是否配置至少一个副本。", "_cat/indices", len(indices)},
		{"SHARD_SIZE", "主分片大小", "检查索引平均主分片大小是否过大或过小。", "_cat/indices", len(indices)},
		{"DELETED_DOCS", "已删除文档比例", "检查索引已删除文档数量及占比。", "_cat/indices", len(indices)},
	}
	checks := make([]baselineCheck, 0, len(defs))
	for _, d := range defs {
		status := "passed"
		count := 0
		for _, f := range findings {
			match := false
			switch d.code {
			case "CLUSTER_HEALTH":
				match = f.Code == "CLUSTER_RED" || f.Code == "CLUSTER_YELLOW"
			case "JVM_HEAP":
				match = f.Code == "JVM_HEAP_HIGH"
			case "UNASSIGNED_SHARDS":
				match = f.Code == "SHARDS_UNASSIGNED"
			case "SHARD_COUNT":
				match = f.Code == "SHARD_COUNT_HIGH"
			case "ZERO_REPLICAS":
				match = f.Code == "INDEX_NO_REPLICAS"
			case "SHARD_SIZE":
				match = f.Code == "SHARD_SIZE_LARGE" || f.Code == "SHARD_SIZE_SMALL"
			case "DELETED_DOCS":
				match = f.Code == "INDEX_DELETED_DOCS"
			}
			if match {
				count++
				switch f.Severity {
				case "critical":
					status = "critical"
				case "warning":
					if status != "critical" {
						status = "warning"
					}
				case "info":
					if status == "passed" {
						status = "info"
					}
				}
			}
		}
		if d.code == "CLUSTER_HEALTH" && o.Status == "" || d.code == "JVM_HEAP" && o.HeapPercent <= 0 {
			status = "skipped"
		}
		if d.source == "_cat/indices" && len(indices) == 0 {
			status = "skipped"
		}
		checks = append(checks, baselineCheck{Code: d.code, Title: d.title, Status: status, Description: d.description, Checked: d.checked, Findings: count, Source: d.source})
	}
	return checks
}

func (s *Service) RunDiagnostics(ctx context.Context, id int64) (domain.DiagnosticReport, error) {
	if s.diagnosticRecords == nil {
		return domain.DiagnosticReport{}, fmt.Errorf("diagnostic history persistence is unavailable")
	}
	cl, err := s.client(id)
	if err != nil {
		return domain.DiagnosticReport{}, err
	}
	captured := time.Now().UTC()
	if err := platformengine.RequireCapability(cl.Capabilities(), "cluster_health"); err != nil {
		return domain.DiagnosticReport{}, err
	}
	o, err := cl.Overview(ctx)
	if err != nil {
		return domain.DiagnosticReport{}, err
	}
	overviewAt := time.Now().UTC()
	var indices []platformengine.Index
	var indicesErr error
	if capabilityErr := platformengine.RequireCapability(cl.Capabilities(), "index_inventory"); capabilityErr != nil {
		indicesErr = capabilityErr
	} else {
		indices, indicesErr = cl.Indices(ctx)
	}
	indicesAt := time.Now().UTC()
	var explorer platformengine.Explorer
	var explorerErr error
	if capabilityErr := platformengine.RequireCapability(cl.Capabilities(), "shard_inventory"); capabilityErr != nil {
		explorerErr = capabilityErr
	} else {
		explorer, explorerErr = cl.Explorer(ctx)
	}
	explorerAt := time.Now().UTC()
	collectionIssues := make([]domain.DiagnosticCollectionIssue, 0, 4)
	if indicesErr != nil {
		collectionIssues = append(collectionIssues, domain.DiagnosticCollectionIssue{Source: "_cat/indices", Message: indicesErr.Error(), ObservedAt: indicesAt})
	}
	if explorerErr != nil {
		collectionIssues = append(collectionIssues, domain.DiagnosticCollectionIssue{Source: "cluster explorer", Message: explorerErr.Error(), ObservedAt: explorerAt})
	}
	history, historyErr := s.records.ListInspections(id)
	if historyErr != nil {
		return domain.DiagnosticReport{}, historyErr
	}
	diagnosticIndices := make([]diagnostics.IndexMetrics, 0, len(indices))
	for _, idx := range indices {
		diagnosticIndices = append(diagnosticIndices, diagnostics.IndexMetrics{Name: idx.Name, Status: idx.Status, Primaries: idx.Primaries, Replicas: idx.Replicas, Docs: idx.Docs, DeletedDocs: idx.DeletedDocs, PrimaryStoreBytes: idx.PrimaryStoreBytes})
	}
	diagnosticExplorer := diagnostics.ExplorerMetrics{Nodes: make([]diagnostics.NodeMetrics, 0, len(explorer.Nodes)), Shards: make([]diagnostics.ShardMetrics, 0, len(explorer.Shards))}
	for _, node := range explorer.Nodes {
		diagnosticExplorer.Nodes = append(diagnosticExplorer.Nodes, diagnostics.NodeMetrics{Name: node.Name, HeapPercent: node.HeapPercent, ThreadPoolQueue: node.ThreadPoolQueue, ThreadPoolActive: node.ThreadPoolActive, ThreadPoolRejected: node.ThreadPoolRejected})
	}
	for _, shard := range explorer.Shards {
		diagnosticExplorer.Shards = append(diagnosticExplorer.Shards, diagnostics.ShardMetrics{Index: shard.Index, Shard: shard.Shard, State: shard.State, Primary: shard.Primary, Node: shard.Node, UnassignedReason: shard.UnassignedReason})
	}
	// Explain a bounded sample in parallel: allocation explain is a per-shard
	// request, so avoid serial latency and unbounded fan-out on large clusters.
	type explainResult struct {
		index int
		data  map[string]any
		err   error
		shard platformengine.Shard
	}
	results := make(chan explainResult, 20)
	semaphore := make(chan struct{}, 4)
	var explainWG sync.WaitGroup
	explainCount := 0
	if capabilityErr := platformengine.RequireCapability(cl.Capabilities(), "allocation_explain"); capabilityErr != nil {
		collectionIssues = append(collectionIssues, domain.DiagnosticCollectionIssue{Source: "_cluster/allocation/explain", Message: capabilityErr.Error(), ObservedAt: time.Now().UTC()})
	} else {
		for i, shard := range explorer.Shards {
			if !strings.EqualFold(shard.State, "UNASSIGNED") || explainCount >= 20 {
				continue
			}
			explainCount++
			explainWG.Add(1)
			go func(index int, item platformengine.Shard) {
				defer explainWG.Done()
				select {
				case semaphore <- struct{}{}:
				case <-ctx.Done():
					results <- explainResult{index: index, err: ctx.Err(), shard: item}
					return
				}
				defer func() { <-semaphore }()
				number := 0
				_, _ = fmt.Sscanf(item.Shard, "%d", &number)
				explain, explainErr := cl.AllocationExplain(ctx, item.Index, number, strings.EqualFold(item.Primary, "p"))
				if explainErr != nil {
					results <- explainResult{index: index, err: explainErr, shard: item}
					return
				}
				raw, _ := json.Marshal(explain)
				var values map[string]any
				_ = json.Unmarshal(raw, &values)
				results <- explainResult{index: index, data: values, shard: item}
			}(i, shard)
		}
	}
	explainWG.Wait()
	close(results)
	for result := range results {
		if result.err != nil {
			collectionIssues = append(collectionIssues, domain.DiagnosticCollectionIssue{Source: "_cluster/allocation/explain " + result.shard.Index + "/" + result.shard.Shard, Message: result.err.Error(), ObservedAt: time.Now().UTC()})
			continue
		}
		diagnosticExplorer.Shards[result.index].AllocationExplain = result.data
	}
	config := domain.DiagnosticRuleConfig{ClusterID: id, Rules: map[string]domain.DiagnosticRuleSetting{}}
	if s.diagnosticRecords != nil {
		stored, configErr := s.diagnosticRecords.GetDiagnosticRuleConfig(id)
		if configErr != nil {
			return domain.DiagnosticReport{}, configErr
		}
		config = stored
	}
	diagnosticOverview := diagnostics.ClusterMetrics{Status: o.Status, UnassignedShards: o.UnassignedShards, HeapPercent: o.HeapPercent, ThreadPoolQueue: o.ThreadPoolQueue, ThreadPoolActive: o.ThreadPoolActive, ThreadPoolRejected: o.ThreadPoolRejected}
	diagnosticSnapshot := diagnostics.Snapshot{ClusterID: id, CapturedAt: captured, Overview: diagnosticOverview, OverviewObservedAt: overviewAt, Indices: diagnosticIndices, IndicesObservedAt: indicesAt, Explorer: diagnosticExplorer, ExplorerObservedAt: explorerAt, InspectionHistory: history, CollectionIssues: collectionIssues}
	diagnosticSnapshot.Collection = append(diagnosticSnapshot.Collection, diagnostics.CollectionState{Source: "_cluster/health", Status: diagnostics.EvidenceObserved, ObservedAt: overviewAt})
	if indicesErr != nil {
		diagnosticSnapshot.Collection = append(diagnosticSnapshot.Collection, diagnostics.CollectionState{Source: "_cat/indices", Status: diagnostics.EvidenceFailed, Message: indicesErr.Error(), ObservedAt: indicesAt})
	} else {
		diagnosticSnapshot.Collection = append(diagnosticSnapshot.Collection, diagnostics.CollectionState{Source: "_cat/indices", Status: diagnostics.EvidenceObserved, ObservedAt: indicesAt})
	}
	if explorerErr != nil {
		diagnosticSnapshot.Collection = append(diagnosticSnapshot.Collection, diagnostics.CollectionState{Source: "cluster explorer", Status: diagnostics.EvidenceFailed, Message: explorerErr.Error(), ObservedAt: explorerAt})
	} else {
		diagnosticSnapshot.Collection = append(diagnosticSnapshot.Collection, diagnostics.CollectionState{Source: "cluster explorer", Status: diagnostics.EvidenceObserved, ObservedAt: explorerAt})
	}
	report := s.engine.WithConfig(config).Evaluate(diagnosticSnapshot)
	// Correlate recent persisted performance telemetry into the same diagnostic
	// report. No samples means no performance claim; current cumulative counters
	// are never misrepresented as rates.
	if s.performanceRecords != nil {
		performanceReport, performanceErr := performanceapp.New(s.clusters, s.performanceRecords).Query(id, "5m")
		if performanceErr != nil {
			report.CollectionIssues = append(report.CollectionIssues, domain.DiagnosticCollectionIssue{Source: "performance history", Message: performanceErr.Error(), ObservedAt: time.Now().UTC()})
			diagnosticSnapshot.Collection = append(diagnosticSnapshot.Collection, diagnostics.CollectionState{Source: "performance_samples", Status: diagnostics.EvidenceFailed, Message: performanceErr.Error(), ObservedAt: time.Now().UTC()})
		} else {
			if len(performanceReport.Trends) == 0 {
				diagnosticSnapshot.Collection = append(diagnosticSnapshot.Collection, diagnostics.CollectionState{Source: "performance_samples", Status: diagnostics.EvidenceMissing, Message: "no performance samples in the selected time window", ObservedAt: performanceReport.GeneratedAt})
			} else {
				diagnosticSnapshot.Collection = append(diagnosticSnapshot.Collection, diagnostics.CollectionState{Source: "performance_samples", Status: diagnostics.EvidenceObserved, ObservedAt: performanceReport.GeneratedAt})
			}
			for _, trend := range performanceReport.Trends {
				for _, sample := range trend.Samples {
					diagnosticSnapshot.Performance = append(diagnosticSnapshot.Performance, diagnostics.PerformanceMetrics{NodeID: sample.NodeID, NodeName: sample.NodeName, ObservedAt: sample.ObservedAt, CPUPercent: sample.CPUPercent, HeapPercent: sample.HeapUsedPercent, HeapUsedBytes: sample.HeapUsedBytes, HeapMaxBytes: sample.HeapMaxBytes, GCCount: sample.GCCount, GCTimeMillis: sample.GCTimeMillis, SearchQueryTotal: sample.SearchQueryTotal, SearchQueryTimeMillis: sample.SearchQueryTimeMillis, IndexingTotal: sample.IndexingTotal, IndexingTimeMillis: sample.IndexingTimeMillis, Queue: sumMetricMap(sample.ThreadPoolQueue)})
				}
			}
			for _, item := range performanceReport.Findings {
				if setting, ok := config.Rules[item.Code]; ok && !setting.Enabled {
					continue
				}
				report.Findings = append(report.Findings, domain.DiagnosticFinding{ID: item.Code + ":" + item.NodeID, Code: item.Code, Category: "performance", Severity: item.Severity, Title: item.Code, Summary: item.Summary, RootCause: "Recent node-level time-series telemetry indicates elevated resource pressure.", Recommendation: item.Recommendation, Confidence: "medium", Evidence: []domain.DiagnosticEvidence{{Source: "performance_samples", ObservedAt: item.ObservedAt, Values: map[string]any{"node_id": item.NodeID, "node_name": item.NodeName, "summary": item.Summary}}}})
			}
			report.Summary = domain.DiagnosticSummary{}
			for _, item := range report.Findings {
				switch item.Severity {
				case domain.DiagnosticCritical:
					report.Summary.Critical++
				case domain.DiagnosticWarning:
					report.Summary.Warning++
				case domain.DiagnosticInfo:
					report.Summary.Info++
				}
			}
		}
	} else {
		diagnosticSnapshot.Collection = append(diagnosticSnapshot.Collection, diagnostics.CollectionState{Source: "performance_samples", Status: diagnostics.EvidenceMissing, Message: "performance sample storage is not configured", ObservedAt: time.Now().UTC()})
	}
	report.EvidenceGraph = diagnostics.BuildEvidenceGraph(diagnosticSnapshot, diagnostics.DefaultCorrelationOptions())
	diagnostics.LinkFindingsToEvidence(&report)
	diagnostics.AnalyzeRootCauses(&report)

	var previousRuns []domain.DiagnosticRun
	var interventions []domain.DiagnosticIntervention
	var historicalSamples []domain.PerformanceSample
	if s.diagnosticRecords != nil {
		var historyErr error
		previousRuns, historyErr = s.diagnosticRecords.ListDiagnosticRuns(id, 50)
		if historyErr != nil {
			report.CollectionIssues = append(report.CollectionIssues, domain.DiagnosticCollectionIssue{Source: "diagnostic history", Message: historyErr.Error(), ObservedAt: time.Now().UTC()})
		}
		var interventionErr error
		interventions, interventionErr = s.diagnosticRecords.ListDiagnosticInterventions(id, "")
		if interventionErr != nil {
			report.CollectionIssues = append(report.CollectionIssues, domain.DiagnosticCollectionIssue{Source: "diagnostic interventions", Message: interventionErr.Error(), ObservedAt: time.Now().UTC()})
		}
	}
	if s.performanceRecords != nil {
		var sampleErr error
		historicalSamples, sampleErr = s.performanceRecords.ListPerformanceSamples(id, time.Now().UTC().Add(-time.Hour))
		if sampleErr != nil {
			report.CollectionIssues = append(report.CollectionIssues, domain.DiagnosticCollectionIssue{Source: "performance validation samples", Message: sampleErr.Error(), ObservedAt: time.Now().UTC()})
		}
	}
	diagnostics.ValidateRootCauses(&report, previousRuns, historicalSamples, interventions)

	if s.diagnosticRecords != nil {
		raw, marshalErr := json.Marshal(report)
		if marshalErr != nil {
			return domain.DiagnosticReport{}, marshalErr
		}
		_, saveErr := s.diagnosticRecords.SaveDiagnosticRun(domain.DiagnosticRun{ClusterID: id, GeneratedAt: report.GeneratedAt, FindingCount: len(report.Findings), Summary: report.Summary, Report: raw})
		if saveErr != nil {
			return domain.DiagnosticReport{}, saveErr
		}
	}
	return report, nil
}

func (s *Service) DiagnosticHistory(id int64, limit int) ([]domain.DiagnosticRun, error) {
	if s.diagnosticRecords == nil {
		return nil, fmt.Errorf("diagnostic history persistence is unavailable")
	}
	return s.diagnosticRecords.ListDiagnosticRuns(id, limit)
}
func (s *Service) ClearDiagnosticHistory(id int64) error {
	if s.diagnosticRecords == nil {
		return fmt.Errorf("diagnostic history persistence is unavailable")
	}
	return s.diagnosticRecords.DeleteDiagnosticRuns(id)
}

func (s *Service) DiagnosticRun(id, runID int64) (domain.DiagnosticRun, error) {
	if s.diagnosticRecords == nil {
		return domain.DiagnosticRun{}, fmt.Errorf("diagnostic history persistence is unavailable")
	}
	return s.diagnosticRecords.GetDiagnosticRun(id, runID)
}

func (s *Service) DiagnosticInterventions(id int64, rootCauseID string) ([]domain.DiagnosticIntervention, error) {
	if s.diagnosticRecords == nil {
		return nil, fmt.Errorf("diagnostic intervention persistence is unavailable")
	}
	return s.diagnosticRecords.ListDiagnosticInterventions(id, rootCauseID)
}

func (s *Service) RecordDiagnosticIntervention(id int64, event domain.DiagnosticIntervention) (domain.DiagnosticIntervention, error) {
	if s.diagnosticRecords == nil {
		return event, fmt.Errorf("diagnostic intervention persistence is unavailable")
	}
	event.RootCauseID = strings.TrimSpace(event.RootCauseID)
	event.Title = strings.TrimSpace(event.Title)
	event.Action = strings.TrimSpace(event.Action)
	event.Notes = strings.TrimSpace(event.Notes)
	if len(event.ControlNodeIDs) > 100 || len(event.Confounders) > 32 {
		return event, fmt.Errorf("control_node_ids or confounders exceed the allowed count")
	}
	controls := map[string]bool{}
	cleanControls := make([]string, 0, len(event.ControlNodeIDs))
	for _, nodeID := range event.ControlNodeIDs {
		nodeID = strings.TrimSpace(nodeID)
		if nodeID == "" || len(nodeID) > 256 {
			return event, fmt.Errorf("control node IDs must be non-empty and at most 256 bytes")
		}
		if controls[nodeID] {
			continue
		}
		controls[nodeID] = true
		cleanControls = append(cleanControls, nodeID)
	}
	event.ControlNodeIDs = cleanControls
	cleanConfounders := make(map[string]string, len(event.Confounders))
	for key, value := range event.Confounders {
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if key == "" || len(key) > 128 || len(value) > 512 {
			return event, fmt.Errorf("confounder keys must be <=128 bytes and values <=512 bytes")
		}
		cleanConfounders[key] = value
	}
	event.Confounders = cleanConfounders
	if event.RootCauseID == "" || event.Title == "" || event.Action == "" || event.OccurredAt.IsZero() {
		return event, fmt.Errorf("root_cause_id, title, action and occurred_at are required")
	}
	if len(event.Title) > 256 || len(event.Action) > 4096 || len(event.Notes) > 4096 {
		return event, fmt.Errorf("intervention title, action or notes exceed the allowed length")
	}
	if event.OccurredAt.After(time.Now().UTC().Add(time.Minute)) {
		return event, fmt.Errorf("intervention occurred_at cannot be in the future")
	}
	runs, err := s.diagnosticRecords.ListDiagnosticRuns(id, 50)
	if err != nil {
		return event, err
	}
	known := false
	for _, run := range runs {
		var report domain.DiagnosticReport
		if json.Unmarshal(run.Report, &report) == nil {
			for _, root := range report.RootCauses {
				if root.ID == event.RootCauseID {
					known = true
					break
				}
			}
		}
		if known {
			break
		}
	}
	if !known {
		return event, fmt.Errorf("root cause %q was not found in recent diagnostic history", event.RootCauseID)
	}
	for _, run := range runs {
		var report domain.DiagnosticReport
		if json.Unmarshal(run.Report, &report) != nil {
			continue
		}
		for _, root := range report.RootCauses {
			if root.ID != event.RootCauseID {
				continue
			}
			for _, impact := range root.Impact {
				if impact.EntityType != "node" {
					continue
				}
				if controls[impact.EntityID] || controls[impact.EntityName] || controls[strings.TrimPrefix(impact.EntityID, "node:")] {
					return event, fmt.Errorf("control nodes must not overlap the affected node scope")
				}
			}
		}
	}
	event.ClusterID = id
	return s.diagnosticRecords.SaveDiagnosticIntervention(event)
}
func (s *Service) DiagnosticRootCauseReviews(id int64) ([]domain.DiagnosticRootCauseReview, error) {
	if s.diagnosticRecords == nil {
		return nil, fmt.Errorf("diagnostic root-cause review persistence is unavailable")
	}
	return s.diagnosticRecords.ListDiagnosticRootCauseReviews(id)
}

func (s *Service) RecordDiagnosticRootCauseReview(id int64, review domain.DiagnosticRootCauseReview) (domain.DiagnosticRootCauseReview, error) {
	if s.diagnosticRecords == nil {
		return review, fmt.Errorf("diagnostic root-cause review persistence is unavailable")
	}
	review.RootCauseID, review.Outcome, review.Notes = strings.TrimSpace(review.RootCauseID), strings.TrimSpace(review.Outcome), strings.TrimSpace(review.Notes)
	if review.RootCauseID == "" || (review.Outcome != "confirmed" && review.Outcome != "rejected" && review.Outcome != "inconclusive") {
		return review, fmt.Errorf("root_cause_id and outcome confirmed, rejected or inconclusive are required")
	}
	if len(review.Notes) > 4096 {
		return review, fmt.Errorf("review notes exceed 4096 bytes")
	}
	runs, err := s.diagnosticRecords.ListDiagnosticRuns(id, 50)
	if err != nil {
		return review, err
	}
	var matched *domain.DiagnosticRootCause
	for _, run := range runs {
		var report domain.DiagnosticReport
		if json.Unmarshal(run.Report, &report) != nil {
			continue
		}
		for i := range report.RootCauses {
			if report.RootCauses[i].ID == review.RootCauseID {
				copyRoot := report.RootCauses[i]
				matched = &copyRoot
				break
			}
		}
		if matched != nil {
			break
		}
	}
	if matched == nil {
		return review, fmt.Errorf("root cause %q was not found in recent diagnostic history", review.RootCauseID)
	}
	review.ClusterID, review.Kind, review.PredictedConfidence = id, matched.Kind, matched.Confidence
	review.ReviewedAt = time.Now().UTC()
	return s.diagnosticRecords.SaveDiagnosticRootCauseReview(review)
}

func (s *Service) DiagnosticKnowledgeBase(id int64) ([]domain.DiagnosticKnowledgeEntry, error) {
	reviews, err := s.DiagnosticRootCauseReviews(id)
	if err != nil {
		return nil, err
	}
	type accumulator struct {
		count, confirmed, rejected int
		confidence, brier          float64
		bins                       [5]struct {
			count, confirmed  int
			confidence, brier float64
		}
	}
	byKind := map[string]*accumulator{}
	seenReview := map[string]bool{}
	for _, review := range reviews {
		// Review history is append-only, but only the latest adjudication for a
		// cluster/root-cause pair is one calibration observation.
		reviewKey := fmt.Sprintf("%d:%s", review.ClusterID, review.RootCauseID)
		if seenReview[reviewKey] {
			continue
		}
		seenReview[reviewKey] = true
		entry := byKind[review.Kind]
		if entry == nil {
			entry = &accumulator{}
			byKind[review.Kind] = entry
		}
		entry.count++
		if review.Outcome == "inconclusive" {
			continue
		}
		entry.confidence += review.PredictedConfidence
		outcome := 0.0
		if review.Outcome == "confirmed" {
			outcome = 1
			entry.confirmed++
		} else {
			entry.rejected++
		}
		delta := review.PredictedConfidence - outcome
		entry.brier += delta * delta
		binIndex := int(review.PredictedConfidence * 5)
		if binIndex > 4 {
			binIndex = 4
		}
		bin := &entry.bins[binIndex]
		bin.count++
		bin.confidence += review.PredictedConfidence
		bin.brier += delta * delta
		if outcome == 1 {
			bin.confirmed++
		}
	}
	kinds := make([]string, 0, len(byKind))
	for kind := range byKind {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	out := make([]domain.DiagnosticKnowledgeEntry, 0, len(kinds))
	for _, kind := range kinds {
		entry := byKind[kind]
		labeled := entry.confirmed + entry.rejected
		row := domain.DiagnosticKnowledgeEntry{Kind: kind, ReviewCount: entry.count, ConfirmedCount: entry.confirmed, RejectedCount: entry.rejected, CalibrationStatus: "insufficient_sample", CalibrationBins: []domain.DiagnosticCalibrationBin{}}
		if labeled > 0 {
			row.MeanPredictedConfidence = entry.confidence / float64(labeled)
			row.ObservedConfirmationRate = float64(entry.confirmed) / float64(labeled)
			row.BrierScore = entry.brier / float64(labeled)
		}
		if labeled >= 10 {
			row.CalibrationStatus = "measurable"
		}
		for i, bin := range entry.bins {
			if bin.count == 0 {
				continue
			}
			row.CalibrationBins = append(row.CalibrationBins, domain.DiagnosticCalibrationBin{Range: fmt.Sprintf("%d-%d%%", i*20, (i+1)*20), Count: bin.count, MeanPredictedConfidence: bin.confidence / float64(bin.count), ObservedConfirmationRate: float64(bin.confirmed) / float64(bin.count), BrierScore: bin.brier / float64(bin.count)})
		}
		out = append(out, row)
	}
	return out, nil
}

func (s *Service) DiagnosticRuleCatalog() []diagnostics.RuleDefinition {
	return diagnostics.RuleCatalog()
}

func (s *Service) DiagnosticRules(id int64) (domain.DiagnosticRuleConfig, error) {
	if s.diagnosticRecords == nil {
		return domain.DiagnosticRuleConfig{}, fmt.Errorf("diagnostic rule persistence is unavailable")
	}
	return s.diagnosticRecords.GetDiagnosticRuleConfig(id)
}
func (s *Service) SaveDiagnosticRules(id int64, config domain.DiagnosticRuleConfig) (domain.DiagnosticRuleConfig, error) {
	if s.diagnosticRecords == nil {
		return domain.DiagnosticRuleConfig{}, fmt.Errorf("diagnostic rule persistence is unavailable")
	}
	if err := diagnostics.ValidateRuleConfig(config); err != nil {
		return domain.DiagnosticRuleConfig{}, err
	}
	config.ClusterID = id
	return s.diagnosticRecords.SaveDiagnosticRuleConfig(config)
}

func sumMetricMap(values map[string]int64) int64 {
	var total int64
	for _, value := range values {
		total += value
	}
	return total
}
