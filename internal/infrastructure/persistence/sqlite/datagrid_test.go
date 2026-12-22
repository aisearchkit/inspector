package sqlite

import (
	"encoding/json"
	"fmt"
	"path/filepath"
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
