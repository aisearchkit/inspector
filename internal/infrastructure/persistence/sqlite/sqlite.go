package sqlite

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
	"github.com/aisearchkit/inspector/internal/repository"
	_ "modernc.org/sqlite"
)

type Store struct{ DB *sql.DB }
type Cluster = domain.Cluster
type DevtoolsEntry = domain.DevtoolsEntry
type OperationAudit = domain.OperationAudit
type Inspection = domain.Inspection

func Open(path string) (*Store, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	schema := `CREATE TABLE IF NOT EXISTS app_settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS clusters (id INTEGER PRIMARY KEY AUTOINCREMENT,name TEXT NOT NULL,endpoint TEXT NOT NULL,auth_type TEXT NOT NULL DEFAULT 'none',username TEXT NOT NULL DEFAULT '',password TEXT NOT NULL DEFAULT '',api_key TEXT NOT NULL DEFAULT '',insecure_skip_verify INTEGER NOT NULL DEFAULT 0,version TEXT NOT NULL DEFAULT '',distribution TEXT NOT NULL DEFAULT '',engine TEXT NOT NULL DEFAULT '',created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
 CREATE TABLE IF NOT EXISTS inspections (id INTEGER PRIMARY KEY AUTOINCREMENT,cluster_id INTEGER NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,status TEXT NOT NULL,finding_count INTEGER NOT NULL DEFAULT 0,findings TEXT NOT NULL DEFAULT '[]',created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
 CREATE INDEX IF NOT EXISTS idx_inspections_cluster_created ON inspections(cluster_id,created_at DESC);
 CREATE INDEX IF NOT EXISTS idx_inspections_cluster_created_id ON inspections(cluster_id,created_at DESC,id DESC);
 CREATE TABLE IF NOT EXISTS diagnostic_runs (id INTEGER PRIMARY KEY AUTOINCREMENT,cluster_id INTEGER NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,generated_at DATETIME NOT NULL,finding_count INTEGER NOT NULL,critical_count INTEGER NOT NULL,warning_count INTEGER NOT NULL,info_count INTEGER NOT NULL,report TEXT NOT NULL);
 CREATE INDEX IF NOT EXISTS idx_diagnostic_runs_cluster_generated ON diagnostic_runs(cluster_id,generated_at DESC,id DESC);
 CREATE TABLE IF NOT EXISTS diagnostic_rule_configs (cluster_id INTEGER PRIMARY KEY REFERENCES clusters(id) ON DELETE CASCADE,rules TEXT NOT NULL,updated_at DATETIME NOT NULL);
 CREATE TABLE IF NOT EXISTS diagnostic_interventions (id INTEGER PRIMARY KEY AUTOINCREMENT,cluster_id INTEGER NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,root_cause_id TEXT NOT NULL,occurred_at DATETIME NOT NULL,title TEXT NOT NULL,action TEXT NOT NULL,notes TEXT NOT NULL DEFAULT '',control_node_ids TEXT NOT NULL DEFAULT '[]',confounders TEXT NOT NULL DEFAULT '{}',created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
 CREATE INDEX IF NOT EXISTS idx_diagnostic_interventions_cluster_occurred ON diagnostic_interventions(cluster_id,occurred_at DESC,id DESC);
 CREATE INDEX IF NOT EXISTS idx_diagnostic_interventions_cluster_root_occurred ON diagnostic_interventions(cluster_id,root_cause_id,occurred_at DESC,id DESC);
 CREATE TABLE IF NOT EXISTS diagnostic_schedule_configs (cluster_id INTEGER PRIMARY KEY REFERENCES clusters(id) ON DELETE CASCADE,enabled INTEGER NOT NULL DEFAULT 0,interval_seconds INTEGER NOT NULL DEFAULT 300,updated_at DATETIME NOT NULL);
 CREATE TABLE IF NOT EXISTS diagnostic_alerts (id INTEGER PRIMARY KEY AUTOINCREMENT,cluster_id INTEGER NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,dedupe_key TEXT NOT NULL,rule_code TEXT NOT NULL,entity_id TEXT NOT NULL DEFAULT '',severity TEXT NOT NULL,title TEXT NOT NULL,summary TEXT NOT NULL,recommendation TEXT NOT NULL DEFAULT '',data_quality_status TEXT NOT NULL DEFAULT 'complete',state TEXT NOT NULL,pending_count INTEGER NOT NULL DEFAULT 0,first_seen_at DATETIME NOT NULL,last_seen_at DATETIME NOT NULL,fired_at DATETIME,resolved_at DATETIME,updated_at DATETIME NOT NULL,UNIQUE(cluster_id,dedupe_key));
 CREATE INDEX IF NOT EXISTS idx_diagnostic_alerts_cluster_state_updated ON diagnostic_alerts(cluster_id,state,updated_at DESC);
 CREATE INDEX IF NOT EXISTS idx_diagnostic_alerts_cluster_updated_id ON diagnostic_alerts(cluster_id,updated_at DESC,id DESC);
 CREATE TABLE IF NOT EXISTS diagnostic_alert_events (id INTEGER PRIMARY KEY AUTOINCREMENT,alert_id INTEGER NOT NULL REFERENCES diagnostic_alerts(id) ON DELETE CASCADE,cluster_id INTEGER NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,dedupe_key TEXT NOT NULL,transition TEXT NOT NULL,occurred_at DATETIME NOT NULL,summary TEXT NOT NULL,severity TEXT NOT NULL DEFAULT 'info',title TEXT NOT NULL DEFAULT '',entity_id TEXT NOT NULL DEFAULT '',recommendation TEXT NOT NULL DEFAULT '',data_quality_status TEXT NOT NULL DEFAULT 'complete',window_start DATETIME,window_end DATETIME);
 CREATE INDEX IF NOT EXISTS idx_diagnostic_alert_events_cluster_occurred ON diagnostic_alert_events(cluster_id,occurred_at DESC);
 CREATE INDEX IF NOT EXISTS idx_diagnostic_alert_events_cluster_occurred_id ON diagnostic_alert_events(cluster_id,occurred_at DESC,id DESC);
 CREATE TABLE IF NOT EXISTS notification_deliveries (id INTEGER PRIMARY KEY AUTOINCREMENT,event_id INTEGER NOT NULL,cluster_id INTEGER NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,dedupe_key TEXT NOT NULL,transition TEXT NOT NULL,summary TEXT NOT NULL,severity TEXT NOT NULL DEFAULT 'info',title TEXT NOT NULL DEFAULT '',entity_id TEXT NOT NULL DEFAULT '',recommendation TEXT NOT NULL DEFAULT '',data_quality_status TEXT NOT NULL DEFAULT 'complete',window_start DATETIME,window_end DATETIME,status TEXT NOT NULL DEFAULT 'queued',attempts INTEGER NOT NULL DEFAULT 0,next_attempt_at DATETIME NOT NULL,last_error TEXT NOT NULL DEFAULT '',created_at DATETIME NOT NULL,updated_at DATETIME NOT NULL);
 CREATE INDEX IF NOT EXISTS idx_notification_deliveries_due ON notification_deliveries(status,next_attempt_at,id);
 CREATE INDEX IF NOT EXISTS idx_notification_deliveries_cluster_created ON notification_deliveries(cluster_id,created_at DESC);
 CREATE INDEX IF NOT EXISTS idx_notification_deliveries_cluster_created_id ON notification_deliveries(cluster_id,created_at DESC,id DESC);
 CREATE TABLE IF NOT EXISTS diagnostic_root_cause_reviews (id INTEGER PRIMARY KEY AUTOINCREMENT,cluster_id INTEGER NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,root_cause_id TEXT NOT NULL,kind TEXT NOT NULL,outcome TEXT NOT NULL,predicted_confidence REAL NOT NULL,notes TEXT NOT NULL DEFAULT '',reviewed_at DATETIME NOT NULL,created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
 CREATE INDEX IF NOT EXISTS idx_diagnostic_root_cause_reviews_cluster_created ON diagnostic_root_cause_reviews(cluster_id,created_at DESC,id DESC);
 CREATE INDEX IF NOT EXISTS idx_diagnostic_root_cause_reviews_cluster_reviewed ON diagnostic_root_cause_reviews(cluster_id,reviewed_at DESC,id DESC);
 CREATE TABLE IF NOT EXISTS devtools_history (id INTEGER PRIMARY KEY AUTOINCREMENT,cluster_id INTEGER NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,method TEXT NOT NULL,path TEXT NOT NULL,body TEXT NOT NULL DEFAULT '',status_code INTEGER NOT NULL DEFAULT 0,duration_ms INTEGER NOT NULL DEFAULT 0,created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
 CREATE INDEX IF NOT EXISTS idx_devtools_cluster_created ON devtools_history(cluster_id,created_at DESC);
 CREATE INDEX IF NOT EXISTS idx_devtools_cluster_created_id ON devtools_history(cluster_id,created_at DESC,id DESC);
 CREATE TABLE IF NOT EXISTS operation_audit (id INTEGER PRIMARY KEY AUTOINCREMENT,cluster_id INTEGER NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,method TEXT NOT NULL,path TEXT NOT NULL,body TEXT NOT NULL DEFAULT '',status_code INTEGER NOT NULL DEFAULT 0,duration_ms INTEGER NOT NULL DEFAULT 0,outcome TEXT NOT NULL,error TEXT NOT NULL DEFAULT '',confirmed INTEGER NOT NULL DEFAULT 0,created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
 CREATE INDEX IF NOT EXISTS idx_operation_audit_cluster_created ON operation_audit(cluster_id,created_at DESC);
 CREATE INDEX IF NOT EXISTS idx_operation_audit_cluster_created_id ON operation_audit(cluster_id,created_at DESC,id DESC);`
	if _, err = db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	// Idempotent schema upgrades preserve existing cluster and diagnostic data.
	for _, migration := range []struct{ table, name, statement string }{
		{"clusters", "engine", `ALTER TABLE clusters ADD COLUMN engine TEXT NOT NULL DEFAULT ''`},
		{"operation_audit", "response_body", `ALTER TABLE operation_audit ADD COLUMN response_body TEXT NOT NULL DEFAULT ''`},
		{"diagnostic_interventions", "control_node_ids", `ALTER TABLE diagnostic_interventions ADD COLUMN control_node_ids TEXT NOT NULL DEFAULT '[]'`},
		{"diagnostic_interventions", "confounders", `ALTER TABLE diagnostic_interventions ADD COLUMN confounders TEXT NOT NULL DEFAULT '{}'`},
		{"diagnostic_alerts", "recommendation", `ALTER TABLE diagnostic_alerts ADD COLUMN recommendation TEXT NOT NULL DEFAULT ''`},
		{"diagnostic_alerts", "data_quality_status", `ALTER TABLE diagnostic_alerts ADD COLUMN data_quality_status TEXT NOT NULL DEFAULT 'complete'`},
		{"diagnostic_alert_events", "severity", `ALTER TABLE diagnostic_alert_events ADD COLUMN severity TEXT NOT NULL DEFAULT 'info'`},
		{"diagnostic_alert_events", "title", `ALTER TABLE diagnostic_alert_events ADD COLUMN title TEXT NOT NULL DEFAULT ''`},
		{"diagnostic_alert_events", "entity_id", `ALTER TABLE diagnostic_alert_events ADD COLUMN entity_id TEXT NOT NULL DEFAULT ''`},
		{"diagnostic_alert_events", "recommendation", `ALTER TABLE diagnostic_alert_events ADD COLUMN recommendation TEXT NOT NULL DEFAULT ''`},
		{"diagnostic_alert_events", "data_quality_status", `ALTER TABLE diagnostic_alert_events ADD COLUMN data_quality_status TEXT NOT NULL DEFAULT 'complete'`},
		{"diagnostic_alert_events", "window_start", `ALTER TABLE diagnostic_alert_events ADD COLUMN window_start DATETIME`},
		{"diagnostic_alert_events", "window_end", `ALTER TABLE diagnostic_alert_events ADD COLUMN window_end DATETIME`},
		{"notification_deliveries", "severity", `ALTER TABLE notification_deliveries ADD COLUMN severity TEXT NOT NULL DEFAULT 'info'`},
		{"notification_deliveries", "title", `ALTER TABLE notification_deliveries ADD COLUMN title TEXT NOT NULL DEFAULT ''`},
		{"notification_deliveries", "entity_id", `ALTER TABLE notification_deliveries ADD COLUMN entity_id TEXT NOT NULL DEFAULT ''`},
		{"notification_deliveries", "recommendation", `ALTER TABLE notification_deliveries ADD COLUMN recommendation TEXT NOT NULL DEFAULT ''`},
		{"notification_deliveries", "data_quality_status", `ALTER TABLE notification_deliveries ADD COLUMN data_quality_status TEXT NOT NULL DEFAULT 'complete'`},
		{"notification_deliveries", "window_start", `ALTER TABLE notification_deliveries ADD COLUMN window_start DATETIME`},
		{"notification_deliveries", "window_end", `ALTER TABLE notification_deliveries ADD COLUMN window_end DATETIME`},
	} {
		rows, queryErr := db.Query(`PRAGMA table_info(` + migration.table + `)`)
		if queryErr != nil {
			db.Close()
			return nil, queryErr
		}
		found := false
		for rows.Next() {
			var cid, notnull, pk int
			var name, typ string
			var dflt sql.NullString
			if scanErr := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); scanErr != nil {
				rows.Close()
				db.Close()
				return nil, scanErr
			}
			if name == migration.name {
				found = true
			}
		}
		rowsErr := rows.Err()
		rows.Close()
		if rowsErr != nil {
			db.Close()
			return nil, rowsErr
		}
		if !found {
			if _, err = db.Exec(migration.statement); err != nil {
				db.Close()
				return nil, err
			}
		}
	}
	if path != ":memory:" {
		if err := os.Chmod(path, 0600); err != nil {
			db.Close()
			return nil, err
		}
	}
	return &Store{DB: db}, nil
}
func (s *Store) Close() error { return s.DB.Close() }
func (s *Store) ListClusters() ([]Cluster, error) {
	rows, e := s.DB.Query(`SELECT id,name,endpoint,auth_type,username,password,api_key,insecure_skip_verify,version,distribution,engine,created_at FROM clusters ORDER BY id`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Cluster{}
	for rows.Next() {
		var c Cluster
		var skip int
		if e = rows.Scan(&c.ID, &c.Name, &c.Endpoint, &c.AuthType, &c.Username, &c.Password, &c.APIKey, &skip, &c.Version, &c.Distribution, &c.Engine, &c.CreatedAt); e != nil {
			return nil, e
		}
		c.InsecureSkipVerify = skip != 0
		c.Engine = normalizedEngine(c.Engine, c.Distribution)
		out = append(out, c)
	}
	return out, rows.Err()
}
func (s *Store) GetCluster(id int64) (Cluster, error) {
	var c Cluster
	var skip int
	e := s.DB.QueryRow(`SELECT id,name,endpoint,auth_type,username,password,api_key,insecure_skip_verify,version,distribution,engine,created_at FROM clusters WHERE id=?`, id).Scan(&c.ID, &c.Name, &c.Endpoint, &c.AuthType, &c.Username, &c.Password, &c.APIKey, &skip, &c.Version, &c.Distribution, &c.Engine, &c.CreatedAt)
	if errors.Is(e, sql.ErrNoRows) {
		return c, repository.ErrNotFound
	}
	c.InsecureSkipVerify = skip != 0
	c.Engine = normalizedEngine(c.Engine, c.Distribution)
	return c, e
}

func normalizedEngine(engine, distribution string) string {
	if engine != "" {
		return engine
	}
	switch strings.ToLower(distribution) {
	case "elasticsearch", "elasticsearch oss":
		return "elasticsearch"
	case "opensearch":
		return "opensearch"
	case "easysearch":
		return "easysearch"
	default:
		return ""
	}
}

func (s *Store) SaveCluster(c Cluster) (Cluster, error) {
	if c.AuthType == "" {
		c.AuthType = "none"
	}
	res, e := s.DB.Exec(`INSERT INTO clusters(name,endpoint,auth_type,username,password,api_key,insecure_skip_verify,version,distribution,engine) VALUES(?,?,?,?,?,?,?,?,?,?)`, c.Name, c.Endpoint, c.AuthType, c.Username, c.Password, c.APIKey, boolInt(c.InsecureSkipVerify), c.Version, c.Distribution, c.Engine)
	if e != nil {
		return c, e
	}
	c.ID, _ = res.LastInsertId()
	c.CreatedAt = time.Now().UTC()
	return c, nil
}
func (s *Store) DeleteCluster(id int64) error {
	_, e := s.DB.Exec(`DELETE FROM clusters WHERE id=?`, id)
	return e
}
func (s *Store) SaveInspection(i Inspection) (Inspection, error) {
	res, e := s.DB.Exec(`INSERT INTO inspections(cluster_id,status,finding_count,findings) VALUES(?,?,?,?)`, i.ClusterID, i.Status, i.FindingCount, string(i.Findings))
	if e != nil {
		return i, e
	}
	i.ID, _ = res.LastInsertId()
	return i, nil
}
func (s *Store) ListInspections(id int64) ([]Inspection, error) {
	rows, e := s.DB.Query(`SELECT id,cluster_id,status,finding_count,findings,created_at FROM inspections WHERE cluster_id=? ORDER BY created_at DESC LIMIT 100`, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Inspection{}
	for rows.Next() {
		var i Inspection
		var raw string
		if e = rows.Scan(&i.ID, &i.ClusterID, &i.Status, &i.FindingCount, &raw, &i.CreatedAt); e != nil {
			return nil, e
		}
		i.Findings = json.RawMessage(raw)
		out = append(out, i)
	}
	return out, rows.Err()
}
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
func (s *Store) String() string { return fmt.Sprintf("sqlite(%p)", s.DB) }

func (s *Store) SaveDevtoolsEntry(e DevtoolsEntry) (DevtoolsEntry, error) {
	res, err := s.DB.Exec(`INSERT INTO devtools_history(cluster_id,method,path,body,status_code,duration_ms) VALUES(?,?,?,?,?,?)`, e.ClusterID, e.Method, e.Path, e.Body, e.StatusCode, e.DurationMS)
	if err != nil {
		return e, err
	}
	e.ID, _ = res.LastInsertId()
	e.CreatedAt = time.Now().UTC()
	return e, nil
}
func (s *Store) ListDevtoolsHistory(clusterID int64) ([]DevtoolsEntry, error) {
	rows, err := s.DB.Query(`SELECT id,cluster_id,method,path,body,status_code,duration_ms,created_at FROM devtools_history WHERE cluster_id=? ORDER BY created_at DESC,id DESC LIMIT 100`, clusterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DevtoolsEntry{}
	for rows.Next() {
		var e DevtoolsEntry
		if err = rows.Scan(&e.ID, &e.ClusterID, &e.Method, &e.Path, &e.Body, &e.StatusCode, &e.DurationMS, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) SaveOperationAudit(e OperationAudit) (OperationAudit, error) {
	res, err := s.DB.Exec(`INSERT INTO operation_audit(cluster_id,method,path,body,response_body,status_code,duration_ms,outcome,error,confirmed) VALUES(?,?,?,?,?,?,?,?,?,?)`, e.ClusterID, e.Method, e.Path, e.Body, e.ResponseBody, e.StatusCode, e.DurationMS, e.Outcome, e.Error, e.Confirmed)
	if err != nil {
		return e, err
	}
	e.ID, _ = res.LastInsertId()
	e.CreatedAt = time.Now().UTC()
	return e, nil
}
func (s *Store) ListOperationAudit(clusterID int64) ([]OperationAudit, error) {
	rows, err := s.DB.Query(`SELECT id,cluster_id,method,path,body,response_body,status_code,duration_ms,outcome,error,confirmed,created_at FROM operation_audit WHERE cluster_id=? ORDER BY created_at DESC,id DESC LIMIT 200`, clusterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OperationAudit{}
	for rows.Next() {
		var e OperationAudit
		var confirmed int
		if err = rows.Scan(&e.ID, &e.ClusterID, &e.Method, &e.Path, &e.Body, &e.ResponseBody, &e.StatusCode, &e.DurationMS, &e.Outcome, &e.Error, &confirmed, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Confirmed = confirmed != 0
		out = append(out, e)
	}
	return out, rows.Err()
}

var _ repository.Repository = (*Store)(nil)

func (s *Store) SaveDiagnosticRun(run domain.DiagnosticRun) (domain.DiagnosticRun, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return run, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO diagnostic_runs(cluster_id,generated_at,finding_count,critical_count,warning_count,info_count,report) VALUES(?,?,?,?,?,?,?)`, run.ClusterID, run.GeneratedAt, run.FindingCount, run.Summary.Critical, run.Summary.Warning, run.Summary.Info, string(run.Report))
	if err != nil {
		return run, err
	}
	run.ID, err = res.LastInsertId()
	if err != nil {
		return run, err
	}
	// Keep a bounded per-cluster history so repeated scheduled/manual runs cannot
	// grow the local database without limit.
	if _, err = tx.Exec(`DELETE FROM diagnostic_runs WHERE cluster_id=? AND id NOT IN (SELECT id FROM diagnostic_runs WHERE cluster_id=? ORDER BY generated_at DESC,id DESC LIMIT 500)`, run.ClusterID, run.ClusterID); err != nil {
		return run, err
	}
	if err = tx.Commit(); err != nil {
		return run, err
	}
	return run, nil
}

func (s *Store) ListDiagnosticRuns(clusterID int64, limit int) ([]domain.DiagnosticRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.DB.Query(`SELECT id,cluster_id,generated_at,finding_count,critical_count,warning_count,info_count,report FROM diagnostic_runs WHERE cluster_id=? ORDER BY generated_at DESC,id DESC LIMIT ?`, clusterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.DiagnosticRun, 0)
	for rows.Next() {
		var v domain.DiagnosticRun
		var raw string
		if err = rows.Scan(&v.ID, &v.ClusterID, &v.GeneratedAt, &v.FindingCount, &v.Summary.Critical, &v.Summary.Warning, &v.Summary.Info, &raw); err != nil {
			return nil, err
		}
		v.Report = json.RawMessage(raw)
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) DeleteDiagnosticRuns(clusterID int64) error {
	_, err := s.DB.Exec(`DELETE FROM diagnostic_runs WHERE cluster_id=?`, clusterID)
	return err
}

func (s *Store) GetDiagnosticRun(clusterID, runID int64) (domain.DiagnosticRun, error) {
	var v domain.DiagnosticRun
	var raw string
	err := s.DB.QueryRow(`SELECT id,cluster_id,generated_at,finding_count,critical_count,warning_count,info_count,report FROM diagnostic_runs WHERE cluster_id=? AND id=?`, clusterID, runID).Scan(&v.ID, &v.ClusterID, &v.GeneratedAt, &v.FindingCount, &v.Summary.Critical, &v.Summary.Warning, &v.Summary.Info, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return v, repository.ErrNotFound
	}
	if err != nil {
		return v, err
	}
	v.Report = json.RawMessage(raw)
	return v, nil
}
func (s *Store) GetDiagnosticRuleConfig(clusterID int64) (domain.DiagnosticRuleConfig, error) {
	var v domain.DiagnosticRuleConfig
	var raw string
	err := s.DB.QueryRow(`SELECT rules,updated_at FROM diagnostic_rule_configs WHERE cluster_id=?`, clusterID).Scan(&raw, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DiagnosticRuleConfig{ClusterID: clusterID, Rules: map[string]domain.DiagnosticRuleSetting{}}, nil
	}
	if err != nil {
		return v, err
	}
	v.ClusterID = clusterID
	if err = json.Unmarshal([]byte(raw), &v.Rules); err != nil {
		return v, err
	}
	return v, nil
}
func (s *Store) SaveDiagnosticRuleConfig(v domain.DiagnosticRuleConfig) (domain.DiagnosticRuleConfig, error) {
	if v.Rules == nil {
		v.Rules = map[string]domain.DiagnosticRuleSetting{}
	}
	v.UpdatedAt = time.Now().UTC()
	raw, err := json.Marshal(v.Rules)
	if err != nil {
		return v, err
	}
	_, err = s.DB.Exec(`INSERT INTO diagnostic_rule_configs(cluster_id,rules,updated_at) VALUES(?,?,?) ON CONFLICT(cluster_id) DO UPDATE SET rules=excluded.rules,updated_at=excluded.updated_at`, v.ClusterID, string(raw), v.UpdatedAt)
	return v, err
}

var _ repository.DiagnosticsRepository = (*Store)(nil)

func (s *Store) SaveDiagnosticIntervention(v domain.DiagnosticIntervention) (domain.DiagnosticIntervention, error) {
	v.RootCauseID, v.Title, v.Action, v.Notes = strings.TrimSpace(v.RootCauseID), strings.TrimSpace(v.Title), strings.TrimSpace(v.Action), strings.TrimSpace(v.Notes)
	if v.OccurredAt.IsZero() {
		return v, fmt.Errorf("intervention occurred_at is required")
	}
	if v.RootCauseID == "" || v.Title == "" || v.Action == "" {
		return v, fmt.Errorf("root_cause_id, title and action are required")
	}
	if len(v.Title) > 256 || len(v.Action) > 4096 || len(v.Notes) > 4096 {
		return v, fmt.Errorf("intervention title, action or notes exceed the allowed length")
	}
	controlIDs, err := json.Marshal(v.ControlNodeIDs)
	if err != nil {
		return v, err
	}
	confounders, err := json.Marshal(v.Confounders)
	if err != nil {
		return v, err
	}
	res, err := s.DB.Exec(`INSERT INTO diagnostic_interventions(cluster_id,root_cause_id,occurred_at,title,action,notes,control_node_ids,confounders) VALUES(?,?,?,?,?,?,?,?)`, v.ClusterID, v.RootCauseID, v.OccurredAt.UTC(), v.Title, v.Action, v.Notes, string(controlIDs), string(confounders))
	if err != nil {
		return v, err
	}
	v.ID, err = res.LastInsertId()
	if err != nil {
		return v, err
	}
	v.CreatedAt = time.Now().UTC()
	return v, nil
}

func (s *Store) ListDiagnosticInterventions(clusterID int64, rootCauseID string) ([]domain.DiagnosticIntervention, error) {
	query := `SELECT id,cluster_id,root_cause_id,occurred_at,title,action,notes,control_node_ids,confounders,created_at FROM diagnostic_interventions WHERE cluster_id=?`
	args := []any{clusterID}
	if rootCauseID != "" {
		query += ` AND root_cause_id=?`
		args = append(args, rootCauseID)
	}
	query += ` ORDER BY occurred_at DESC,id DESC LIMIT 200`
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.DiagnosticIntervention, 0)
	for rows.Next() {
		var v domain.DiagnosticIntervention
		var controlIDs, confounders string
		if err = rows.Scan(&v.ID, &v.ClusterID, &v.RootCauseID, &v.OccurredAt, &v.Title, &v.Action, &v.Notes, &controlIDs, &confounders, &v.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(controlIDs), &v.ControlNodeIDs)
		_ = json.Unmarshal([]byte(confounders), &v.Confounders)
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) SaveDiagnosticRootCauseReview(v domain.DiagnosticRootCauseReview) (domain.DiagnosticRootCauseReview, error) {
	v.RootCauseID, v.Kind, v.Outcome, v.Notes = strings.TrimSpace(v.RootCauseID), strings.TrimSpace(v.Kind), strings.TrimSpace(v.Outcome), strings.TrimSpace(v.Notes)
	if v.ClusterID <= 0 || v.RootCauseID == "" || v.Kind == "" || (v.Outcome != "confirmed" && v.Outcome != "rejected" && v.Outcome != "inconclusive") {
		return v, fmt.Errorf("cluster, root cause, kind and a valid review outcome are required")
	}
	if v.PredictedConfidence < 0 || v.PredictedConfidence > 1 || len(v.Notes) > 4096 || v.ReviewedAt.IsZero() {
		return v, fmt.Errorf("invalid predicted confidence, notes or reviewed_at")
	}
	res, err := s.DB.Exec(`INSERT INTO diagnostic_root_cause_reviews(cluster_id,root_cause_id,kind,outcome,predicted_confidence,notes,reviewed_at) VALUES(?,?,?,?,?,?,?)`, v.ClusterID, v.RootCauseID, v.Kind, v.Outcome, v.PredictedConfidence, v.Notes, v.ReviewedAt.UTC())
	if err != nil {
		return v, err
	}
	v.ID, err = res.LastInsertId()
	if err != nil {
		return v, err
	}
	v.CreatedAt = time.Now().UTC()
	return v, nil
}

func (s *Store) ListDiagnosticRootCauseReviews(clusterID int64) ([]domain.DiagnosticRootCauseReview, error) {
	query := `SELECT id,cluster_id,root_cause_id,kind,outcome,predicted_confidence,notes,reviewed_at,created_at FROM diagnostic_root_cause_reviews`
	args := []any{}
	if clusterID > 0 {
		query += ` WHERE cluster_id=?`
		args = append(args, clusterID)
	}
	query += ` ORDER BY reviewed_at DESC,id DESC LIMIT 5000`
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.DiagnosticRootCauseReview, 0)
	for rows.Next() {
		var v domain.DiagnosticRootCauseReview
		if err := rows.Scan(&v.ID, &v.ClusterID, &v.RootCauseID, &v.Kind, &v.Outcome, &v.PredictedConfidence, &v.Notes, &v.ReviewedAt, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetAppSetting returns a persisted application-wide setting.
func (s *Store) GetAppSetting(key string) (string, error) {
	var value string
	err := s.DB.QueryRow(`SELECT value FROM app_settings WHERE key=?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

// SaveAppSetting atomically upserts a persisted application-wide setting.
func (s *Store) SaveAppSetting(key, value string) error {
	_, err := s.DB.Exec(`INSERT INTO app_settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

func (s *Store) ReconcileDiagnosticAlerts(clusterID int64, findings []domain.DiagnosticFinding, at time.Time, pendingObservations int, dataQualityStatus string) ([]domain.DiagnosticAlertEvent, error) {
	if pendingObservations < 1 {
		pendingObservations = 2
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	active := make(map[string]domain.DiagnosticFinding, len(findings))
	for _, f := range findings {
		entity := ""
		if len(f.Evidence) > 0 {
			entity = f.Evidence[0].EntityID
		}
		if entity == "" {
			entity = f.ID
		}
		key := f.Code + ":" + entity
		if f.Code == "" {
			continue
		}
		active[key] = f
	}
	rows, err := tx.Query(`SELECT id,dedupe_key,rule_code,entity_id,severity,title,summary,recommendation,data_quality_status,state,pending_count,first_seen_at,last_seen_at,fired_at,resolved_at,updated_at FROM diagnostic_alerts WHERE cluster_id=?`, clusterID)
	if err != nil {
		return nil, err
	}
	existing := map[string]domain.DiagnosticAlert{}
	for rows.Next() {
		var a domain.DiagnosticAlert
		if err := rows.Scan(&a.ID, &a.DedupeKey, &a.RuleCode, &a.EntityID, &a.Severity, &a.Title, &a.Summary, &a.Recommendation, &a.DataQualityStatus, &a.State, &a.PendingCount, &a.FirstSeenAt, &a.LastSeenAt, &a.FiredAt, &a.ResolvedAt, &a.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		existing[a.DedupeKey] = a
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	events := make([]domain.DiagnosticAlertEvent, 0)
	addEvent := func(a domain.DiagnosticAlert, transition, summary string) error {
		res, e := tx.Exec(`INSERT INTO diagnostic_alert_events(alert_id,cluster_id,dedupe_key,transition,occurred_at,summary,severity,title,entity_id,recommendation,data_quality_status,window_start,window_end) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, a.ID, clusterID, a.DedupeKey, transition, at.UTC(), summary, a.Severity, a.Title, a.EntityID, a.Recommendation, a.DataQualityStatus, a.FirstSeenAt, a.LastSeenAt)
		if e != nil {
			return e
		}
		id, e := res.LastInsertId()
		if e == nil {
			events = append(events, domain.DiagnosticAlertEvent{ID: id, AlertID: a.ID, ClusterID: clusterID, DedupeKey: a.DedupeKey, Transition: transition, OccurredAt: at.UTC(), Summary: summary, Severity: a.Severity, Title: a.Title, EntityID: a.EntityID, Recommendation: a.Recommendation, DataQualityStatus: a.DataQualityStatus, WindowStart: a.FirstSeenAt, WindowEnd: a.LastSeenAt})
			_, e = tx.Exec(`INSERT INTO notification_deliveries(event_id,cluster_id,dedupe_key,transition,summary,severity,title,entity_id,recommendation,data_quality_status,window_start,window_end,status,attempts,next_attempt_at,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,'queued',0,?,?,?)`, id, clusterID, a.DedupeKey, transition, summary, a.Severity, a.Title, a.EntityID, a.Recommendation, a.DataQualityStatus, a.FirstSeenAt, a.LastSeenAt, at.UTC(), at.UTC(), at.UTC())
		}
		return e
	}
	for key, f := range active {
		a, ok := existing[key]
		entity := ""
		if len(f.Evidence) > 0 {
			entity = f.Evidence[0].EntityID
		}
		if entity == "" {
			entity = f.ID
		}
		if !ok {
			a = domain.DiagnosticAlert{ClusterID: clusterID, DedupeKey: key, RuleCode: f.Code, EntityID: entity, Severity: f.Severity, Title: f.Title, Summary: f.Summary, Recommendation: f.Recommendation, DataQualityStatus: dataQualityStatus, State: "pending", PendingCount: 0, FirstSeenAt: at.UTC(), LastSeenAt: at.UTC(), UpdatedAt: at.UTC()}
			if dataQualityStatus == "complete" {
				a.PendingCount = 1
			}
			res, e := tx.Exec(`INSERT INTO diagnostic_alerts(cluster_id,dedupe_key,rule_code,entity_id,severity,title,summary,recommendation,data_quality_status,state,pending_count,first_seen_at,last_seen_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, a.ClusterID, a.DedupeKey, a.RuleCode, a.EntityID, a.Severity, a.Title, a.Summary, a.Recommendation, a.DataQualityStatus, a.State, a.PendingCount, a.FirstSeenAt, a.LastSeenAt, a.UpdatedAt)
			if e != nil {
				return nil, e
			}
			a.ID, e = res.LastInsertId()
			if e != nil {
				return nil, e
			}
			if pendingObservations == 1 && dataQualityStatus == "complete" {
				a.State = "firing"
				fired := at.UTC()
				a.FiredAt = &fired
				if _, e = tx.Exec(`UPDATE diagnostic_alerts SET state='firing',fired_at=? WHERE id=?`, fired, a.ID); e != nil {
					return nil, e
				}
				if e = addEvent(a, "firing", a.Summary); e != nil {
					return nil, e
				}
			}
			continue
		}
		reopened := a.State == "resolved"
		if reopened {
			a.State = "pending"
			a.PendingCount = 0
			if dataQualityStatus == "complete" {
				a.PendingCount = 1
			}
			a.FirstSeenAt = at.UTC()
			a.FiredAt = nil
			a.ResolvedAt = nil
		}
		a.Severity = f.Severity
		a.Title = f.Title
		a.Summary = f.Summary
		a.Recommendation = f.Recommendation
		a.DataQualityStatus = dataQualityStatus
		a.LastSeenAt = at.UTC()
		a.UpdatedAt = at.UTC()
		if a.State == "pending" && dataQualityStatus == "complete" {
			if !reopened {
				a.PendingCount++
			}
			if a.PendingCount >= pendingObservations {
				a.State = "firing"
				fired := at.UTC()
				a.FiredAt = &fired
				if e := addEvent(a, "firing", a.Summary); e != nil {
					return nil, e
				}
			}
		}
		if _, err = tx.Exec(`UPDATE diagnostic_alerts SET severity=?,title=?,summary=?,recommendation=?,data_quality_status=?,state=?,pending_count=?,last_seen_at=?,fired_at=?,updated_at=? WHERE id=?`, a.Severity, a.Title, a.Summary, a.Recommendation, a.DataQualityStatus, a.State, a.PendingCount, a.LastSeenAt, a.FiredAt, a.UpdatedAt, a.ID); err != nil {
			return nil, err
		}
	}
	for key, a := range existing {
		_, stillActive := active[key]
		if stillActive || (a.State != "pending" && a.State != "firing") {
			continue
		}
		if dataQualityStatus != "complete" {
			if _, err = tx.Exec(`UPDATE diagnostic_alerts SET data_quality_status='partial',updated_at=? WHERE id=?`, at.UTC(), a.ID); err != nil {
				return nil, err
			}
			continue
		}
		previousState := a.State
		a.DataQualityStatus = dataQualityStatus
		a.State = "resolved"
		resolved := at.UTC()
		a.ResolvedAt = &resolved
		a.UpdatedAt = resolved
		if _, err = tx.Exec(`UPDATE diagnostic_alerts SET state='resolved',resolved_at=?,data_quality_status=?,updated_at=? WHERE id=?`, resolved, a.DataQualityStatus, resolved, a.ID); err != nil {
			return nil, err
		}
		if previousState != "pending" {
			if err = addEvent(a, "resolved", "Condition no longer present in the latest successful diagnostic evaluation."); err != nil {
				return nil, err
			}
		}
	}
	if _, err = tx.Exec(`DELETE FROM diagnostic_alert_events WHERE cluster_id=? AND id NOT IN (SELECT id FROM diagnostic_alert_events WHERE cluster_id=? ORDER BY occurred_at DESC,id DESC LIMIT 2000)`, clusterID, clusterID); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(`DELETE FROM notification_deliveries WHERE cluster_id=? AND id NOT IN (SELECT id FROM notification_deliveries WHERE cluster_id=? ORDER BY created_at DESC,id DESC LIMIT 2000)`, clusterID, clusterID); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(`DELETE FROM diagnostic_alerts WHERE cluster_id=? AND state='resolved' AND id NOT IN (SELECT id FROM diagnostic_alerts WHERE cluster_id=? AND state='resolved' ORDER BY updated_at DESC,id DESC LIMIT 5000)`, clusterID, clusterID); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return events, nil
}

func (s *Store) ListDiagnosticAlerts(clusterID int64, state string, limit int) ([]domain.DiagnosticAlert, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	query := `SELECT id,cluster_id,dedupe_key,rule_code,entity_id,severity,title,summary,recommendation,data_quality_status,state,pending_count,first_seen_at,last_seen_at,fired_at,resolved_at,updated_at FROM diagnostic_alerts WHERE cluster_id=?`
	args := []any{clusterID}
	if state != "" {
		query += ` AND state=?`
		args = append(args, state)
	}
	query += ` ORDER BY updated_at DESC,id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.DiagnosticAlert, 0)
	for rows.Next() {
		var a domain.DiagnosticAlert
		if err = rows.Scan(&a.ID, &a.ClusterID, &a.DedupeKey, &a.RuleCode, &a.EntityID, &a.Severity, &a.Title, &a.Summary, &a.Recommendation, &a.DataQualityStatus, &a.State, &a.PendingCount, &a.FirstSeenAt, &a.LastSeenAt, &a.FiredAt, &a.ResolvedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
func (s *Store) ListDiagnosticAlertEvents(clusterID int64, limit int) ([]domain.DiagnosticAlertEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.DB.Query(`SELECT id,alert_id,cluster_id,dedupe_key,transition,occurred_at,summary,severity,title,entity_id,recommendation,data_quality_status,window_start,window_end FROM diagnostic_alert_events WHERE cluster_id=? ORDER BY occurred_at DESC,id DESC LIMIT ?`, clusterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.DiagnosticAlertEvent, 0)
	for rows.Next() {
		var e domain.DiagnosticAlertEvent
		var windowStart, windowEnd sql.NullTime
		if err = rows.Scan(&e.ID, &e.AlertID, &e.ClusterID, &e.DedupeKey, &e.Transition, &e.OccurredAt, &e.Summary, &e.Severity, &e.Title, &e.EntityID, &e.Recommendation, &e.DataQualityStatus, &windowStart, &windowEnd); err != nil {
			return nil, err
		}
		e.WindowStart = e.OccurredAt
		e.WindowEnd = e.OccurredAt
		if windowStart.Valid {
			e.WindowStart = windowStart.Time
		}
		if windowEnd.Valid {
			e.WindowEnd = windowEnd.Time
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

var _ repository.DiagnosticAlertRepository = (*Store)(nil)

func (s *Store) ListDueNotificationDeliveries(now time.Time, limit int) ([]domain.NotificationDelivery, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.DB.Query(`SELECT id,event_id,cluster_id,dedupe_key,transition,summary,severity,title,entity_id,recommendation,data_quality_status,window_start,window_end,status,attempts,next_attempt_at,last_error,created_at,updated_at FROM notification_deliveries WHERE status IN ('queued','retry','sending') AND next_attempt_at<=? ORDER BY next_attempt_at,id LIMIT ?`, now.UTC(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.NotificationDelivery, 0)
	for rows.Next() {
		var v domain.NotificationDelivery
		var windowStart, windowEnd sql.NullTime
		if err = rows.Scan(&v.ID, &v.EventID, &v.ClusterID, &v.DedupeKey, &v.Transition, &v.Summary, &v.Severity, &v.Title, &v.EntityID, &v.Recommendation, &v.DataQualityStatus, &windowStart, &windowEnd, &v.Status, &v.Attempts, &v.NextAttemptAt, &v.LastError, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return nil, err
		}
		v.WindowStart = v.CreatedAt
		v.WindowEnd = v.CreatedAt
		if windowStart.Valid {
			v.WindowStart = windowStart.Time
		}
		if windowEnd.Valid {
			v.WindowEnd = windowEnd.Time
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) UpdateNotificationDelivery(v domain.NotificationDelivery) error {
	_, err := s.DB.Exec(`UPDATE notification_deliveries SET status=?,attempts=?,next_attempt_at=?,last_error=?,updated_at=? WHERE id=?`, v.Status, v.Attempts, v.NextAttemptAt, v.LastError, time.Now().UTC(), v.ID)
	return err
}
func (s *Store) ListNotificationDeliveries(clusterID int64, limit int) ([]domain.NotificationDelivery, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.DB.Query(`SELECT id,event_id,cluster_id,dedupe_key,transition,summary,severity,title,entity_id,recommendation,data_quality_status,window_start,window_end,status,attempts,next_attempt_at,last_error,created_at,updated_at FROM notification_deliveries WHERE cluster_id=? ORDER BY created_at DESC,id DESC LIMIT ?`, clusterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.NotificationDelivery, 0)
	for rows.Next() {
		var v domain.NotificationDelivery
		var windowStart, windowEnd sql.NullTime
		if err = rows.Scan(&v.ID, &v.EventID, &v.ClusterID, &v.DedupeKey, &v.Transition, &v.Summary, &v.Severity, &v.Title, &v.EntityID, &v.Recommendation, &v.DataQualityStatus, &windowStart, &windowEnd, &v.Status, &v.Attempts, &v.NextAttemptAt, &v.LastError, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return nil, err
		}
		v.WindowStart = v.CreatedAt
		v.WindowEnd = v.CreatedAt
		if windowStart.Valid {
			v.WindowStart = windowStart.Time
		}
		if windowEnd.Valid {
			v.WindowEnd = windowEnd.Time
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

var _ repository.NotificationRepository = (*Store)(nil)

func (s *Store) GetDiagnosticScheduleConfig(clusterID int64) (domain.DiagnosticScheduleConfig, error) {
	var v domain.DiagnosticScheduleConfig
	var enabled int
	err := s.DB.QueryRow(`SELECT enabled,interval_seconds,updated_at FROM diagnostic_schedule_configs WHERE cluster_id=?`, clusterID).Scan(&enabled, &v.IntervalSeconds, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DiagnosticScheduleConfig{ClusterID: clusterID, Enabled: false, IntervalSeconds: 300}, nil
	}
	if err != nil {
		return v, err
	}
	v.ClusterID = clusterID
	v.Enabled = enabled != 0
	return v, nil
}
func (s *Store) SaveDiagnosticScheduleConfig(v domain.DiagnosticScheduleConfig) (domain.DiagnosticScheduleConfig, error) {
	if v.ClusterID <= 0 {
		return v, fmt.Errorf("cluster_id is required")
	}
	if v.IntervalSeconds < 60 || v.IntervalSeconds > 86400 {
		return v, fmt.Errorf("diagnostic interval must be between 60 and 86400 seconds")
	}
	v.UpdatedAt = time.Now().UTC()
	enabled := 0
	if v.Enabled {
		enabled = 1
	}
	_, err := s.DB.Exec(`INSERT INTO diagnostic_schedule_configs(cluster_id,enabled,interval_seconds,updated_at) VALUES(?,?,?,?) ON CONFLICT(cluster_id) DO UPDATE SET enabled=excluded.enabled,interval_seconds=excluded.interval_seconds,updated_at=excluded.updated_at`, v.ClusterID, enabled, v.IntervalSeconds, v.UpdatedAt)
	return v, err
}

var _ repository.DiagnosticScheduleRepository = (*Store)(nil)

func (s *Store) ListDiagnosticScheduleConfigs() ([]domain.DiagnosticScheduleConfig, error) {
	rows, err := s.DB.Query(`SELECT cluster_id,enabled,interval_seconds,updated_at FROM diagnostic_schedule_configs ORDER BY cluster_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.DiagnosticScheduleConfig, 0)
	for rows.Next() {
		var v domain.DiagnosticScheduleConfig
		var enabled int
		if err = rows.Scan(&v.ClusterID, &enabled, &v.IntervalSeconds, &v.UpdatedAt); err != nil {
			return nil, err
		}
		v.Enabled = enabled != 0
		out = append(out, v)
	}
	return out, rows.Err()
}
