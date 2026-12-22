package sqlite

import (
	"database/sql"
	"encoding/json"

	"github.com/aisearchkit/inspector/internal/datagrid"
	"github.com/aisearchkit/inspector/internal/domain"
	"github.com/aisearchkit/inspector/internal/repository"
)

func pageBase(s *Store, table string, clusterID int64, q datagrid.Query, sortable, filterable map[string]string, searchable []string) (int, int64, string, string, []any, *sql.Tx, error) {
	snapshot, err := s.capturePageSnapshot(table, clusterID, q.SnapshotID)
	if err != nil {
		return 0, 0, "", "", nil, nil, err
	}
	q.SnapshotID = snapshot
	where, order, args, err := buildPageQuery(clusterID, q, sortable, searchable, filterable)
	if err != nil {
		return 0, 0, "", "", nil, nil, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, 0, "", "", nil, nil, err
	}
	var total int
	if err = tx.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE "+where, args...).Scan(&total); err != nil {
		tx.Rollback()
		return 0, 0, "", "", nil, nil, err
	}
	return total, snapshot, where, order, args, tx, nil
}
func pageArgs(args []any, q datagrid.Query) []any {
	return append(append([]any{}, args...), q.PageSize, q.Offset())
}
func pageError[T any](err error) (datagrid.Page[T], error) { return datagrid.Page[T]{}, err }

func (s *Store) ListDiagnosticRunsPage(clusterID int64, q datagrid.Query) (datagrid.Page[domain.DiagnosticRun], error) {
	total, snapshot, where, order, args, tx, err := pageBase(s, "diagnostic_runs", clusterID, q, map[string]string{"id": "id", "created_at": "generated_at", "generated_at": "generated_at", "finding_count": "finding_count", "critical": "critical_count", "warning": "warning_count", "info": "info_count"}, map[string]string{"finding_count": "finding_count"}, []string{"report"})
	if err != nil {
		return pageError[domain.DiagnosticRun](err)
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT id,cluster_id,generated_at,finding_count,critical_count,warning_count,info_count,report FROM diagnostic_runs WHERE "+where+order, pageArgs(args, q)...)
	if err != nil {
		return pageError[domain.DiagnosticRun](err)
	}
	defer rows.Close()
	out := []domain.DiagnosticRun{}
	for rows.Next() {
		var v domain.DiagnosticRun
		var raw string
		if err = rows.Scan(&v.ID, &v.ClusterID, &v.GeneratedAt, &v.FindingCount, &v.Summary.Critical, &v.Summary.Warning, &v.Summary.Info, &raw); err != nil {
			return pageError[domain.DiagnosticRun](err)
		}
		v.Report = json.RawMessage(raw)
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		return pageError[domain.DiagnosticRun](err)
	}
	if err = tx.Commit(); err != nil {
		return pageError[domain.DiagnosticRun](err)
	}
	return datagrid.Page[domain.DiagnosticRun]{Items: out, Total: total, Page: q.Page, PageSize: q.PageSize, Snapshot: snapshot}, nil
}
func (s *Store) ListDiagnosticInterventionsPage(clusterID int64, q datagrid.Query) (datagrid.Page[domain.DiagnosticIntervention], error) {
	total, snapshot, where, order, args, tx, err := pageBase(s, "diagnostic_interventions", clusterID, q, map[string]string{"id": "id", "root_cause_id": "root_cause_id", "created_at": "occurred_at", "occurred_at": "occurred_at", "title": "title", "action": "action", "notes": "notes"}, map[string]string{"root_cause_id": "root_cause_id", "title": "title", "action": "action", "notes": "notes"}, []string{"root_cause_id", "title", "action", "notes"})
	if err != nil {
		return pageError[domain.DiagnosticIntervention](err)
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT id,cluster_id,root_cause_id,occurred_at,title,action,notes,control_node_ids,confounders,created_at FROM diagnostic_interventions WHERE "+where+order, pageArgs(args, q)...)
	if err != nil {
		return pageError[domain.DiagnosticIntervention](err)
	}
	defer rows.Close()
	out := []domain.DiagnosticIntervention{}
	for rows.Next() {
		var v domain.DiagnosticIntervention
		var ids, conf string
		if err = rows.Scan(&v.ID, &v.ClusterID, &v.RootCauseID, &v.OccurredAt, &v.Title, &v.Action, &v.Notes, &ids, &conf, &v.CreatedAt); err != nil {
			return pageError[domain.DiagnosticIntervention](err)
		}
		_ = json.Unmarshal([]byte(ids), &v.ControlNodeIDs)
		_ = json.Unmarshal([]byte(conf), &v.Confounders)
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		return pageError[domain.DiagnosticIntervention](err)
	}
	if err = tx.Commit(); err != nil {
		return pageError[domain.DiagnosticIntervention](err)
	}
	return datagrid.Page[domain.DiagnosticIntervention]{Items: out, Total: total, Page: q.Page, PageSize: q.PageSize, Snapshot: snapshot}, nil
}
func (s *Store) ListDiagnosticAlertsPage(clusterID int64, q datagrid.Query) (datagrid.Page[domain.DiagnosticAlert], error) {
	total, snapshot, where, order, args, tx, err := pageBase(s, "diagnostic_alerts", clusterID, q, map[string]string{"id": "id", "created_at": "updated_at", "updated_at": "updated_at", "first_seen_at": "first_seen_at", "last_seen_at": "last_seen_at", "severity": "severity", "state": "state", "rule_code": "rule_code", "entity_id": "entity_id", "title": "title"}, map[string]string{"state": "state", "severity": "severity", "rule_code": "rule_code", "entity_id": "entity_id", "title": "title"}, []string{"dedupe_key", "rule_code", "entity_id", "title", "summary"})
	if err != nil {
		return pageError[domain.DiagnosticAlert](err)
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT id,cluster_id,dedupe_key,rule_code,entity_id,severity,title,summary,recommendation,data_quality_status,state,pending_count,first_seen_at,last_seen_at,fired_at,resolved_at,updated_at FROM diagnostic_alerts WHERE "+where+order, pageArgs(args, q)...)
	if err != nil {
		return pageError[domain.DiagnosticAlert](err)
	}
	defer rows.Close()
	out := []domain.DiagnosticAlert{}
	for rows.Next() {
		var v domain.DiagnosticAlert
		if err = rows.Scan(&v.ID, &v.ClusterID, &v.DedupeKey, &v.RuleCode, &v.EntityID, &v.Severity, &v.Title, &v.Summary, &v.Recommendation, &v.DataQualityStatus, &v.State, &v.PendingCount, &v.FirstSeenAt, &v.LastSeenAt, &v.FiredAt, &v.ResolvedAt, &v.UpdatedAt); err != nil {
			return pageError[domain.DiagnosticAlert](err)
		}
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		return pageError[domain.DiagnosticAlert](err)
	}
	if err = tx.Commit(); err != nil {
		return pageError[domain.DiagnosticAlert](err)
	}
	return datagrid.Page[domain.DiagnosticAlert]{Items: out, Total: total, Page: q.Page, PageSize: q.PageSize, Snapshot: snapshot}, nil
}
func (s *Store) ListDiagnosticAlertEventsPage(clusterID int64, q datagrid.Query) (datagrid.Page[domain.DiagnosticAlertEvent], error) {
	total, snapshot, where, order, args, tx, err := pageBase(s, "diagnostic_alert_events", clusterID, q, map[string]string{"id": "id", "created_at": "occurred_at", "occurred_at": "occurred_at", "transition": "transition", "severity": "severity", "dedupe_key": "dedupe_key", "data_quality_status": "data_quality_status", "title": "title"}, map[string]string{"transition": "transition", "severity": "severity", "dedupe_key": "dedupe_key", "data_quality_status": "data_quality_status", "title": "title"}, []string{"dedupe_key", "transition", "summary", "title", "entity_id"})
	if err != nil {
		return pageError[domain.DiagnosticAlertEvent](err)
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT id,alert_id,cluster_id,dedupe_key,transition,occurred_at,summary,severity,title,entity_id,recommendation,data_quality_status,window_start,window_end FROM diagnostic_alert_events WHERE "+where+order, pageArgs(args, q)...)
	if err != nil {
		return pageError[domain.DiagnosticAlertEvent](err)
	}
	defer rows.Close()
	out := []domain.DiagnosticAlertEvent{}
	for rows.Next() {
		var v domain.DiagnosticAlertEvent
		var start, end sql.NullTime
		if err = rows.Scan(&v.ID, &v.AlertID, &v.ClusterID, &v.DedupeKey, &v.Transition, &v.OccurredAt, &v.Summary, &v.Severity, &v.Title, &v.EntityID, &v.Recommendation, &v.DataQualityStatus, &start, &end); err != nil {
			return pageError[domain.DiagnosticAlertEvent](err)
		}
		v.WindowStart = v.OccurredAt
		v.WindowEnd = v.OccurredAt
		if start.Valid {
			v.WindowStart = start.Time
		}
		if end.Valid {
			v.WindowEnd = end.Time
		}
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		return pageError[domain.DiagnosticAlertEvent](err)
	}
	if err = tx.Commit(); err != nil {
		return pageError[domain.DiagnosticAlertEvent](err)
	}
	return datagrid.Page[domain.DiagnosticAlertEvent]{Items: out, Total: total, Page: q.Page, PageSize: q.PageSize, Snapshot: snapshot}, nil
}
func (s *Store) ListNotificationDeliveriesPage(clusterID int64, q datagrid.Query) (datagrid.Page[domain.NotificationDelivery], error) {
	total, snapshot, where, order, args, tx, err := pageBase(s, "notification_deliveries", clusterID, q, map[string]string{"id": "id", "created_at": "created_at", "updated_at": "updated_at", "status": "status", "severity": "severity", "transition": "transition", "attempts": "attempts", "last_error": "last_error", "title": "title"}, map[string]string{"status": "status", "severity": "severity", "transition": "transition", "last_error": "last_error", "title": "title"}, []string{"dedupe_key", "title", "summary", "entity_id", "status"})
	if err != nil {
		return pageError[domain.NotificationDelivery](err)
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT id,event_id,cluster_id,dedupe_key,transition,summary,severity,title,entity_id,recommendation,data_quality_status,window_start,window_end,status,attempts,next_attempt_at,last_error,created_at,updated_at FROM notification_deliveries WHERE "+where+order, pageArgs(args, q)...)
	if err != nil {
		return pageError[domain.NotificationDelivery](err)
	}
	defer rows.Close()
	out := []domain.NotificationDelivery{}
	for rows.Next() {
		var v domain.NotificationDelivery
		var start, end sql.NullTime
		if err = rows.Scan(&v.ID, &v.EventID, &v.ClusterID, &v.DedupeKey, &v.Transition, &v.Summary, &v.Severity, &v.Title, &v.EntityID, &v.Recommendation, &v.DataQualityStatus, &start, &end, &v.Status, &v.Attempts, &v.NextAttemptAt, &v.LastError, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return pageError[domain.NotificationDelivery](err)
		}
		v.WindowStart = v.CreatedAt
		v.WindowEnd = v.CreatedAt
		if start.Valid {
			v.WindowStart = start.Time
		}
		if end.Valid {
			v.WindowEnd = end.Time
		}
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		return pageError[domain.NotificationDelivery](err)
	}
	if err = tx.Commit(); err != nil {
		return pageError[domain.NotificationDelivery](err)
	}
	return datagrid.Page[domain.NotificationDelivery]{Items: out, Total: total, Page: q.Page, PageSize: q.PageSize, Snapshot: snapshot}, nil
}

var _ repository.DiagnosticPageRepository = (*Store)(nil)

func (s *Store) ListDiagnosticRootCauseReviewsPage(clusterID int64, q datagrid.Query) (datagrid.Page[domain.DiagnosticRootCauseReview], error) {
	total, snapshot, where, order, args, tx, err := pageBase(s, "diagnostic_root_cause_reviews", clusterID, q, map[string]string{"id": "id", "reviewed_at": "reviewed_at", "created_at": "created_at", "kind": "kind", "outcome": "outcome", "predicted_confidence": "predicted_confidence", "root_cause_id": "root_cause_id", "notes": "notes"}, map[string]string{"kind": "kind", "outcome": "outcome", "root_cause_id": "root_cause_id", "notes": "notes"}, []string{"root_cause_id", "kind", "outcome", "notes"})
	if err != nil {
		return pageError[domain.DiagnosticRootCauseReview](err)
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT id,cluster_id,root_cause_id,kind,outcome,predicted_confidence,notes,reviewed_at,created_at FROM diagnostic_root_cause_reviews WHERE "+where+order, pageArgs(args, q)...)
	if err != nil {
		return pageError[domain.DiagnosticRootCauseReview](err)
	}
	defer rows.Close()
	out := []domain.DiagnosticRootCauseReview{}
	for rows.Next() {
		var v domain.DiagnosticRootCauseReview
		if err = rows.Scan(&v.ID, &v.ClusterID, &v.RootCauseID, &v.Kind, &v.Outcome, &v.PredictedConfidence, &v.Notes, &v.ReviewedAt, &v.CreatedAt); err != nil {
			return pageError[domain.DiagnosticRootCauseReview](err)
		}
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		return pageError[domain.DiagnosticRootCauseReview](err)
	}
	if err = tx.Commit(); err != nil {
		return pageError[domain.DiagnosticRootCauseReview](err)
	}
	return datagrid.Page[domain.DiagnosticRootCauseReview]{Items: out, Total: total, Page: q.Page, PageSize: q.PageSize, Snapshot: snapshot}, nil
}
