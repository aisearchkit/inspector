package sqlite

import (
	"fmt"
	"strings"

	"github.com/aisearchkit/inspector/internal/datagrid"
)

// capturePageSnapshot returns a high-water mark so later page requests exclude rows
// inserted after page one. Table names are internal constants at every call site.
func (s *Store) capturePageSnapshot(table string, clusterID, requested int64) (int64, error) {
	var maximum int64
	if err := s.DB.QueryRow("SELECT COALESCE(MAX(id),0) FROM "+table+" WHERE cluster_id=?", clusterID).Scan(&maximum); err != nil {
		return 0, err
	}
	if requested <= 0 || requested > maximum {
		return maximum, nil
	}
	return requested, nil
}

// buildPageQuery builds SQL exclusively from repository-owned identifier allowlists;
// all user values remain bound parameters. Filtering/search/count happen before paging.
func buildPageQuery(clusterID int64, q datagrid.Query, sortable map[string]string, searchable []string, filterable map[string]string) (string, string, []any, error) {
	where := []string{"cluster_id = ?"}
	args := []any{clusterID}
	where = append(where, "id <= ?")
	args = append(args, q.SnapshotID)
	if q.Search != "" && len(searchable) > 0 {
		parts := make([]string, 0, len(searchable))
		for _, field := range searchable {
			parts = append(parts, "LOWER("+field+") LIKE ?")
			args = append(args, "%"+strings.ToLower(q.Search)+"%")
		}
		where = append(where, "("+strings.Join(parts, " OR ")+")")
	}
	for _, f := range q.Filters {
		field, ok := filterable[f.Field]
		if !ok {
			return "", "", nil, fmt.Errorf("unsupported filter field: %s", f.Field)
		}
		op := map[string]string{"eq": "=", "neq": "<>", "gt": ">", "gte": ">=", "lt": "<", "lte": "<="}[f.Operator]
		if f.Operator == "contains" {
			where = append(where, "LOWER("+field+") LIKE ?")
			args = append(args, "%"+strings.ToLower(f.Value)+"%")
			continue
		}
		if f.Operator == "in" {
			values := strings.Split(f.Value, ",")
			marks := make([]string, 0, len(values))
			for _, v := range values {
				marks = append(marks, "?")
				args = append(args, strings.TrimSpace(v))
			}
			if len(marks) == 0 {
				continue
			}
			where = append(where, field+" IN ("+strings.Join(marks, ",")+")")
			continue
		}
		if op == "" {
			return "", "", nil, fmt.Errorf("unsupported filter operator: %s", f.Operator)
		}
		where = append(where, field+" "+op+" ?")
		value := f.Value
		if f.Field == "confirmed" {
			if strings.EqualFold(value, "true") {
				value = "1"
			} else if strings.EqualFold(value, "false") {
				value = "0"
			}
		}
		args = append(args, value)
	}
	sort := sortable[q.Sort]
	if q.Sort != "" && sort == "" {
		return "", "", nil, fmt.Errorf("unsupported sort field: %s", q.Sort)
	}
	if sort == "" {
		sort = sortable["created_at"]
	}
	order := "ASC"
	if q.Sort == "" || q.Order == "desc" {
		order = "DESC"
	}
	// id is a stable tie-breaker, including when timestamps have identical precision.
	return strings.Join(where, " AND "), " ORDER BY " + sort + " " + order + ", id DESC LIMIT ? OFFSET ?", args, nil
}

func (s *Store) ListDevtoolsHistoryPage(clusterID int64, q datagrid.Query) (datagrid.Page[DevtoolsEntry], error) {
	sortable := map[string]string{"created_at": "created_at", "method": "method", "path": "path", "status_code": "status_code", "duration_ms": "duration_ms"}
	filterable := map[string]string{"method": "method", "path": "path", "status_code": "status_code"}
	snapshot, err := s.capturePageSnapshot("devtools_history", clusterID, q.SnapshotID)
	if err != nil {
		return datagrid.Page[DevtoolsEntry]{}, err
	}
	q.SnapshotID = snapshot
	where, order, args, err := buildPageQuery(clusterID, q, sortable, []string{"method", "path"}, filterable)
	if err != nil {
		return datagrid.Page[DevtoolsEntry]{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return datagrid.Page[DevtoolsEntry]{}, err
	}
	defer tx.Rollback()
	var total int
	if err = tx.QueryRow("SELECT COUNT(*) FROM devtools_history WHERE "+where, args...).Scan(&total); err != nil {
		return datagrid.Page[DevtoolsEntry]{}, err
	}
	pageArgs := append(append([]any{}, args...), q.PageSize, q.Offset())
	rows, err := tx.Query("SELECT id,cluster_id,method,path,body,status_code,duration_ms,created_at FROM devtools_history WHERE "+where+order, pageArgs...)
	if err != nil {
		return datagrid.Page[DevtoolsEntry]{}, err
	}
	defer rows.Close()
	out := []DevtoolsEntry{}
	for rows.Next() {
		var e DevtoolsEntry
		if err = rows.Scan(&e.ID, &e.ClusterID, &e.Method, &e.Path, &e.Body, &e.StatusCode, &e.DurationMS, &e.CreatedAt); err != nil {
			return datagrid.Page[DevtoolsEntry]{}, err
		}
		out = append(out, e)
	}
	if err = rows.Err(); err != nil {
		return datagrid.Page[DevtoolsEntry]{}, err
	}
	if err = tx.Commit(); err != nil {
		return datagrid.Page[DevtoolsEntry]{}, err
	}
	return datagrid.Page[DevtoolsEntry]{Items: out, Total: total, Page: q.Page, PageSize: q.PageSize, Snapshot: q.SnapshotID}, nil
}

func (s *Store) ListOperationAuditPage(clusterID int64, q datagrid.Query) (datagrid.Page[OperationAudit], error) {
	sortable := map[string]string{"created_at": "created_at", "method": "method", "path": "path", "status_code": "status_code", "duration_ms": "duration_ms", "outcome": "outcome"}
	filterable := map[string]string{"method": "method", "path": "path", "status_code": "status_code", "outcome": "outcome", "confirmed": "confirmed"}
	snapshot, err := s.capturePageSnapshot("operation_audit", clusterID, q.SnapshotID)
	if err != nil {
		return datagrid.Page[OperationAudit]{}, err
	}
	q.SnapshotID = snapshot
	where, order, args, err := buildPageQuery(clusterID, q, sortable, []string{"method", "path", "outcome"}, filterable)
	if err != nil {
		return datagrid.Page[OperationAudit]{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return datagrid.Page[OperationAudit]{}, err
	}
	defer tx.Rollback()
	var total int
	if err = tx.QueryRow("SELECT COUNT(*) FROM operation_audit WHERE "+where, args...).Scan(&total); err != nil {
		return datagrid.Page[OperationAudit]{}, err
	}
	pageArgs := append(append([]any{}, args...), q.PageSize, q.Offset())
	rows, err := tx.Query("SELECT id,cluster_id,method,path,body,response_body,status_code,duration_ms,outcome,error,confirmed,created_at FROM operation_audit WHERE "+where+order, pageArgs...)
	if err != nil {
		return datagrid.Page[OperationAudit]{}, err
	}
	defer rows.Close()
	out := []OperationAudit{}
	for rows.Next() {
		var e OperationAudit
		var confirmed int
		if err = rows.Scan(&e.ID, &e.ClusterID, &e.Method, &e.Path, &e.Body, &e.ResponseBody, &e.StatusCode, &e.DurationMS, &e.Outcome, &e.Error, &confirmed, &e.CreatedAt); err != nil {
			return datagrid.Page[OperationAudit]{}, err
		}
		e.Confirmed = confirmed != 0
		out = append(out, e)
	}
	if err = rows.Err(); err != nil {
		return datagrid.Page[OperationAudit]{}, err
	}
	if err = tx.Commit(); err != nil {
		return datagrid.Page[OperationAudit]{}, err
	}
	return datagrid.Page[OperationAudit]{Items: out, Total: total, Page: q.Page, PageSize: q.PageSize, Snapshot: q.SnapshotID}, nil
}

func (s *Store) ListInspectionsPage(clusterID int64, q datagrid.Query) (datagrid.Page[Inspection], error) {
	sortable := map[string]string{"created_at": "created_at", "status": "status", "finding_count": "finding_count"}
	filterable := map[string]string{"status": "status", "finding_count": "finding_count", "created_at": "created_at"}
	snapshot, err := s.capturePageSnapshot("inspections", clusterID, q.SnapshotID)
	if err != nil {
		return datagrid.Page[Inspection]{}, err
	}
	q.SnapshotID = snapshot
	where, order, args, err := buildPageQuery(clusterID, q, sortable, []string{"status", "created_at", "finding_count"}, filterable)
	if err != nil {
		return datagrid.Page[Inspection]{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return datagrid.Page[Inspection]{}, err
	}
	defer tx.Rollback()
	var total int
	if err = tx.QueryRow("SELECT COUNT(*) FROM inspections WHERE "+where, args...).Scan(&total); err != nil {
		return datagrid.Page[Inspection]{}, err
	}
	pageArgs := append(append([]any{}, args...), q.PageSize, q.Offset())
	rows, err := tx.Query("SELECT id,cluster_id,status,finding_count,findings,created_at FROM inspections WHERE "+where+order, pageArgs...)
	if err != nil {
		return datagrid.Page[Inspection]{}, err
	}
	defer rows.Close()
	out := []Inspection{}
	for rows.Next() {
		var i Inspection
		var raw string
		if err = rows.Scan(&i.ID, &i.ClusterID, &i.Status, &i.FindingCount, &raw, &i.CreatedAt); err != nil {
			return datagrid.Page[Inspection]{}, err
		}
		i.Findings = []byte(raw)
		out = append(out, i)
	}
	if err = rows.Err(); err != nil {
		return datagrid.Page[Inspection]{}, err
	}
	if err = tx.Commit(); err != nil {
		return datagrid.Page[Inspection]{}, err
	}
	return datagrid.Page[Inspection]{Items: out, Total: total, Page: q.Page, PageSize: q.PageSize, Snapshot: q.SnapshotID}, nil
}
