package sqlite

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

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
