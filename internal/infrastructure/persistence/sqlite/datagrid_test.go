package sqlite

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/datagrid"
	"github.com/aisearchkit/inspector/internal/domain"
)

func TestSQLiteHistoryPagesFilterBeforeLimitAndKeepStableOrder(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "pages.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cluster, err := store.SaveCluster(domain.Cluster{Name: "paging", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 37; i++ {
		method := "GET"
		path := fmt.Sprintf("/logs/%02d/_search", i)
		if i%3 == 0 {
			method = "POST"
		}
		if _, err = store.SaveDevtoolsEntry(domain.DevtoolsEntry{ClusterID: cluster.ID, Method: method, Path: path, StatusCode: 200, DurationMS: int64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := store.ListDevtoolsHistoryPage(cluster.ID, datagrid.Query{Page: 2, PageSize: 5, Sort: "created_at", Order: "desc"})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 37 || len(page.Items) != 5 || page.Items[0].ID <= page.Items[1].ID {
		t.Fatalf("unexpected stable page: %+v", page)
	}
	filtered, err := store.ListDevtoolsHistoryPage(cluster.ID, datagrid.Query{Page: 1, PageSize: 4, Search: "POST", Filters: []datagrid.Filter{{Field: "method", Operator: "eq", Value: "POST"}}})
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Total != 13 || len(filtered.Items) != 4 {
		t.Fatalf("filter must affect COUNT and page before LIMIT: total=%d rows=%d", filtered.Total, len(filtered.Items))
	}
	if _, err = store.ListDevtoolsHistoryPage(cluster.ID, datagrid.Query{Page: 1, PageSize: 10, Sort: "not_a_column"}); err == nil {
		t.Fatal("unsupported sort field should be rejected")
	}
}

func TestSQLiteAuditAndInspectionPagesReturnFilteredTotals(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "audit-pages.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cluster, err := store.SaveCluster(domain.Cluster{Name: "paging", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 23; i++ {
		outcome := "success"
		if i%2 == 0 {
			outcome = "blocked"
		}
		if _, err = store.SaveOperationAudit(domain.OperationAudit{ClusterID: cluster.ID, Method: "PUT", Path: "/logs/_settings", Outcome: outcome, Confirmed: true}); err != nil {
			t.Fatal(err)
		}
		if _, err = store.SaveInspection(domain.Inspection{ClusterID: cluster.ID, Status: "completed", FindingCount: i, Findings: json.RawMessage(`[]`)}); err != nil {
			t.Fatal(err)
		}
	}
	audit, err := store.ListOperationAuditPage(cluster.ID, datagrid.Query{Page: 1, PageSize: 3, Filters: []datagrid.Filter{{Field: "outcome", Operator: "eq", Value: "blocked"}}})
	if err != nil {
		t.Fatal(err)
	}
	if audit.Total != 12 || len(audit.Items) != 3 {
		t.Fatalf("unexpected audit page: total=%d rows=%d", audit.Total, len(audit.Items))
	}
	inspections, err := store.ListInspectionsPage(cluster.ID, datagrid.Query{Page: 2, PageSize: 7, Sort: "finding_count", Order: "desc"})
	if err != nil {
		t.Fatal(err)
	}
	if inspections.Total != 23 || len(inspections.Items) != 7 || inspections.Items[0].FindingCount <= inspections.Items[1].FindingCount {
		t.Fatalf("unexpected inspection page: %+v", inspections)
	}
}

func TestSQLitePageSnapshotExcludesConcurrentInsertsAcrossPages(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "snapshot-pages.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cluster, err := store.SaveCluster(domain.Cluster{Name: "snapshot", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		if _, err = store.SaveDevtoolsEntry(domain.DevtoolsEntry{ClusterID: cluster.ID, Method: "GET", Path: fmt.Sprintf("/old/%02d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	first, err := store.ListDevtoolsHistoryPage(cluster.ID, datagrid.Query{Page: 1, PageSize: 5})
	if err != nil {
		t.Fatal(err)
	}
	if first.Total != 12 || first.Snapshot == 0 {
		t.Fatalf("missing initial snapshot: %+v", first)
	}
	for i := 0; i < 5; i++ {
		if _, err = store.SaveDevtoolsEntry(domain.DevtoolsEntry{ClusterID: cluster.ID, Method: "GET", Path: fmt.Sprintf("/new/%02d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	second, err := store.ListDevtoolsHistoryPage(cluster.ID, datagrid.Query{Page: 2, PageSize: 5, SnapshotID: first.Snapshot})
	if err != nil {
		t.Fatal(err)
	}
	if second.Total != 12 || second.Snapshot != first.Snapshot || len(second.Items) != 5 {
		t.Fatalf("snapshot page shifted after concurrent inserts: %+v", second)
	}
	for _, item := range second.Items {
		if strings.HasPrefix(item.Path, "/new/") {
			t.Fatalf("new row leaked into snapshot page: %+v", item)
		}
	}
}

func TestDiagnosticSQLitePagesFilterSortAndSnapshot(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "diagnostic-pages.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cluster, err := store.SaveCluster(domain.Cluster{Name: "diagnostic-pages", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 31; i++ {
		at := time.Date(2026, 12, 22, 0, 0, i, 0, time.UTC)
		if _, err = store.SaveDiagnosticRun(domain.DiagnosticRun{ClusterID: cluster.ID, GeneratedAt: at, FindingCount: i, Summary: domain.DiagnosticSummary{Warning: i % 2}, Report: json.RawMessage(`{"summary":"diagnostic run"}`)}); err != nil {
			t.Fatal(err)
		}
		if _, err = store.SaveDiagnosticIntervention(domain.DiagnosticIntervention{ClusterID: cluster.ID, RootCauseID: fmt.Sprintf("root-%02d", i%3), OccurredAt: at, Title: fmt.Sprintf("intervention %02d", i), Action: "observe"}); err != nil {
			t.Fatal(err)
		}
		state := "firing"
		if i%2 == 0 {
			state = "resolved"
		}
		if _, err = store.DB.Exec(`INSERT INTO diagnostic_alerts(cluster_id,dedupe_key,rule_code,entity_id,severity,title,summary,recommendation,data_quality_status,state,pending_count,first_seen_at,last_seen_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, cluster.ID, fmt.Sprintf("key-%02d", i), "RULE", fmt.Sprintf("node-%02d", i), "warning", fmt.Sprintf("alert %02d", i), "summary", "verify", "complete", state, i, at, at, at); err != nil {
			t.Fatal(err)
		}
		var alertID int64
		if err = store.DB.QueryRow(`SELECT id FROM diagnostic_alerts WHERE cluster_id=? AND dedupe_key=?`, cluster.ID, fmt.Sprintf("key-%02d", i)).Scan(&alertID); err != nil {
			t.Fatal(err)
		}
		if _, err = store.DB.Exec(`INSERT INTO diagnostic_alert_events(alert_id,cluster_id,dedupe_key,transition,occurred_at,summary,severity,title,entity_id,recommendation,data_quality_status) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, alertID, cluster.ID, fmt.Sprintf("key-%02d", i), "firing", at, "summary", "warning", "event", fmt.Sprintf("node-%02d", i), "verify", "complete"); err != nil {
			t.Fatal(err)
		}
		if _, err = store.DB.Exec(`INSERT INTO notification_deliveries(event_id,cluster_id,dedupe_key,transition,summary,severity,title,entity_id,recommendation,data_quality_status,status,attempts,next_attempt_at,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, alertID, cluster.ID, fmt.Sprintf("key-%02d", i), "firing", "summary", "warning", "delivery", fmt.Sprintf("node-%02d", i), "verify", "complete", "sent", i, at, at, at); err != nil {
			t.Fatal(err)
		}
	}
	q := datagrid.Query{Page: 2, PageSize: 5, Sort: "finding_count", Order: "desc"}
	runs, err := store.ListDiagnosticRunsPage(cluster.ID, q)
	if err != nil {
		t.Fatal(err)
	}
	if runs.Total != 31 || len(runs.Items) != 5 || runs.Items[0].FindingCount <= runs.Items[1].FindingCount {
		t.Fatalf("unexpected runs page: %+v", runs)
	}
	filtered, err := store.ListDiagnosticAlertsPage(cluster.ID, datagrid.Query{Page: 1, PageSize: 4, Filters: []datagrid.Filter{{Field: "state", Operator: "eq", Value: "firing"}}})
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Total != 15 || len(filtered.Items) != 4 {
		t.Fatalf("alert filter count/page mismatch: total=%d items=%d", filtered.Total, len(filtered.Items))
	}
	interventions, err := store.ListDiagnosticInterventionsPage(cluster.ID, datagrid.Query{Page: 1, PageSize: 3, Filters: []datagrid.Filter{{Field: "root_cause_id", Operator: "eq", Value: "root-01"}}})
	if err != nil {
		t.Fatal(err)
	}
	if interventions.Total != 10 || len(interventions.Items) != 3 {
		t.Fatalf("intervention filter mismatch: total=%d items=%d", interventions.Total, len(interventions.Items))
	}
	events, err := store.ListDiagnosticAlertEventsPage(cluster.ID, datagrid.Query{Page: 1, PageSize: 7, Sort: "occurred_at", Order: "desc"})
	if err != nil {
		t.Fatal(err)
	}
	if events.Total != 31 || len(events.Items) != 7 || events.Snapshot == 0 {
		t.Fatalf("event page mismatch: %+v", events)
	}
	if _, err = store.DB.Exec(`INSERT INTO diagnostic_alert_events(alert_id,cluster_id,dedupe_key,transition,occurred_at,summary,severity,title,entity_id,recommendation,data_quality_status) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, 1, cluster.ID, "new", "resolved", time.Now().UTC(), "new", "warning", "new", "new", "verify", "complete"); err != nil {
		t.Fatal(err)
	}
	next, err := store.ListDiagnosticAlertEventsPage(cluster.ID, datagrid.Query{Page: 2, PageSize: 7, SnapshotID: events.Snapshot})
	if err != nil {
		t.Fatal(err)
	}
	if next.Total != 31 || next.Snapshot != events.Snapshot {
		t.Fatalf("event snapshot shifted: %+v", next)
	}
	deliveries, err := store.ListNotificationDeliveriesPage(cluster.ID, datagrid.Query{Page: 1, PageSize: 6, Filters: []datagrid.Filter{{Field: "status", Operator: "eq", Value: "sent"}}})
	if err != nil {
		t.Fatal(err)
	}
	if deliveries.Total != 31 || len(deliveries.Items) != 6 {
		t.Fatalf("delivery page mismatch: total=%d items=%d", deliveries.Total, len(deliveries.Items))
	}
	if _, err = store.ListDiagnosticAlertsPage(cluster.ID, datagrid.Query{Page: 1, PageSize: 10, Sort: "cluster_id;DROP TABLE clusters"}); err == nil {
		t.Fatal("untrusted sort identifier must be rejected")
	}
}

// TestDiagnosticHistoryScaleBenchmark is an opt-in reproducible 10k/100k-row
// SQLite benchmark. It measures filtered page queries after bulk fixture load.
// Run with INSPECTOR_RUN_DIAGNOSTICS_BENCHMARK=1 go test ./internal/infrastructure/persistence/sqlite -run '^TestDiagnosticHistoryScaleBenchmark$' -count=1 -v.
func TestDiagnosticHistoryScaleBenchmark(t *testing.T) {
	if os.Getenv("INSPECTOR_RUN_DIAGNOSTICS_BENCHMARK") != "1" {
		t.Skip("set INSPECTOR_RUN_DIAGNOSTICS_BENCHMARK=1 to run the 10k/100k benchmark")
	}
	for _, count := range []int{10_000, 100_000} {
		t.Run(fmt.Sprintf("rows-%d", count), func(t *testing.T) { runDiagnosticHistoryScaleBenchmark(t, count) })
	}
}

func runDiagnosticHistoryScaleBenchmark(t *testing.T, count int) {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "diagnostics.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cluster, err := store.SaveCluster(domain.Cluster{Name: "synthetic-diagnostics", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	cpuStart := diagnosticProcessCPUTime()
	started := time.Now()
	tx, err := store.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := tx.Prepare(`INSERT INTO diagnostic_runs(cluster_id,generated_at,finding_count,critical_count,warning_count,info_count,report) VALUES(?,?,?,?,?,?,?)`)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < count; i++ {
		at := base.Add(time.Duration(i) * time.Second)
		if _, err = stmt.Exec(cluster.ID, at, i%17, i%3, i%7, i%11, `{"summary":"synthetic diagnostic run"}`); err != nil {
			t.Fatalf("insert fixture %d: %v", i, err)
		}
	}
	if err = stmt.Close(); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	fixtureDuration := time.Since(started)
	query := func(page int, filters []datagrid.Filter) time.Duration {
		q := datagrid.Query{Page: page, PageSize: 50, Sort: "generated_at", Order: "desc", Filters: filters}
		begin := time.Now()
		result, e := store.ListDiagnosticRunsPage(cluster.ID, q)
		elapsed := time.Since(begin)
		if e != nil {
			t.Fatalf("query page %d: %v", page, e)
		}
		expectedTotal := count
		if len(filters) > 0 {
			expectedTotal = (count + 9) / 17
		}
		if len(result.Items) != 50 || result.Total != expectedTotal {
			t.Fatalf("unexpected page: rows=%d total=%d expected=%d", len(result.Items), result.Total, expectedTotal)
		}
		return elapsed
	}
	// Warm up SQLite's statement/page cache, then measure a stable first page,
	// deep page and selective filter. Percentiles use nearest-rank semantics.
	_ = query(1, nil)
	measure := func(page int, filters []datagrid.Filter) []time.Duration {
		values := make([]time.Duration, 30)
		for i := range values {
			values[i] = query(page, filters)
		}
		sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
		return values
	}
	first := measure(1, nil)
	deep := measure(maxInt((count/50)/2, 1), nil)
	filtered := measure(1, []datagrid.Filter{{Field: "finding_count", Operator: "eq", Value: "7"}})
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	cpu := diagnosticProcessCPUTime() - cpuStart
	t.Logf("DIAGNOSTICS synthetic_rows=%d fixture_load=%s", count, fixtureDuration)
	t.Logf("first_page p50=%s p95=%s; deep_page p50=%s p95=%s; filtered_page p50=%s p95=%s", first[14], first[28], deep[14], deep[28], filtered[14], filtered[28])
	t.Logf("process_cpu=%s heap_alloc_delta_bytes=%d heap_sys_bytes=%d rss_bytes=%d", cpu, int64(after.HeapAlloc)-int64(before.HeapAlloc), after.HeapSys, diagnosticRSSBytes())
}
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func diagnosticProcessCPUTime() time.Duration {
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
	var user, system uint64
	if _, err = fmt.Sscan(fields[11], &user); err != nil {
		return 0
	}
	if _, err = fmt.Sscan(fields[12], &system); err != nil {
		return 0
	}
	return time.Duration(user+system) * 10 * time.Millisecond
}
func diagnosticRSSBytes() uint64 {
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

func TestDiagnosticRootCauseReviewPagesFilterAndIsolateClusters(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "root-cause-reviews.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cluster, err := store.SaveCluster(domain.Cluster{Name: "review-cluster", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 23; i++ {
		outcome := "confirmed"
		if i%2 == 0 {
			outcome = "inconclusive"
		}
		_, err = store.SaveDiagnosticRootCauseReview(domain.DiagnosticRootCauseReview{ClusterID: cluster.ID, RootCauseID: fmt.Sprintf("root-%02d", i), Kind: "jvm", Outcome: outcome, PredictedConfidence: 0.8, Notes: fmt.Sprintf("review note %02d", i), ReviewedAt: time.Date(2026, 12, 22, 0, 0, i, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
	}
	page, err := store.ListDiagnosticRootCauseReviewsPage(cluster.ID, datagrid.Query{Page: 2, PageSize: 5, Sort: "reviewed_at", Order: "desc"})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 23 || len(page.Items) != 5 || page.Snapshot == 0 {
		t.Fatalf("unexpected review page: %+v", page)
	}
	filtered, err := store.ListDiagnosticRootCauseReviewsPage(cluster.ID, datagrid.Query{Page: 1, PageSize: 10, Filters: []datagrid.Filter{{Field: "outcome", Operator: "eq", Value: "confirmed"}}})
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Total != 11 || len(filtered.Items) != 10 {
		t.Fatalf("review filter count mismatch: total=%d rows=%d", filtered.Total, len(filtered.Items))
	}
	other, err := store.SaveCluster(domain.Cluster{Name: "other-review-cluster", Endpoint: "http://127.0.0.1:9201"})
	if err != nil {
		t.Fatal(err)
	}
	isolated, err := store.ListDiagnosticRootCauseReviewsPage(other.ID, datagrid.Query{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if isolated.Total != 0 || len(isolated.Items) != 0 {
		t.Fatalf("root-cause reviews leaked across clusters: %+v", isolated)
	}
}
