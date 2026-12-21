package sqlite

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/aisearchkit/inspector/internal/domain"
	"os"
	"time"

	"github.com/aisearchkit/inspector/internal/repository"
	"path/filepath"
	"testing"
)

func TestClusterAndInspectionPersistence(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := s.SaveCluster(Cluster{Name: "local", Endpoint: "http://127.0.0.1:9200", AuthType: "none"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetCluster(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "local" || got.Engine != "" {
		t.Fatalf("unexpected cluster: %+v", got)
	}
	raw := json.RawMessage(`[{"code":"OK"}]`)
	i, err := s.SaveInspection(Inspection{ClusterID: c.ID, Status: "completed", FindingCount: 1, Findings: raw})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListInspections(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != i.ID || rows[0].FindingCount != 1 {
		t.Fatalf("unexpected inspection history: %+v", rows)
	}
	if err = s.DeleteCluster(c.ID); err != nil {
		t.Fatal(err)
	}
}

func TestClusterEnginePersists(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "engine.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	created, err := store.SaveCluster(Cluster{Name: "easy", Endpoint: "http://127.0.0.1:9200", Distribution: "Easysearch", Engine: "easysearch"})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := store.GetCluster(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Engine != "easysearch" || loaded.Distribution != "Easysearch" {
		t.Fatalf("engine metadata did not round-trip: %+v", loaded)
	}
}

func TestOpenMigratesLegacyClusterTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE clusters (id INTEGER PRIMARY KEY AUTOINCREMENT,name TEXT NOT NULL,endpoint TEXT NOT NULL,auth_type TEXT NOT NULL DEFAULT 'none',username TEXT NOT NULL DEFAULT '',password TEXT NOT NULL DEFAULT '',api_key TEXT NOT NULL DEFAULT '',insecure_skip_verify INTEGER NOT NULL DEFAULT 0,version TEXT NOT NULL DEFAULT '',distribution TEXT NOT NULL DEFAULT '',created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP); INSERT INTO clusters(name,endpoint,distribution) VALUES('legacy','http://127.0.0.1:9200','OpenSearch')`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	loaded, err := store.GetCluster(1)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Engine != "opensearch" {
		t.Fatalf("legacy engine was not inferred: %+v", loaded)
	}
}

func TestGetClusterReturnsRepositoryNotFound(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.GetCluster(999); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("want repository.ErrNotFound, got %v", err)
	}
}

func TestDiagnosticRunAndRuleConfigPersistence(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "diagnostics.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cluster, err := s.SaveCluster(Cluster{Name: "diagnostics", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	raw := json.RawMessage(`{"cluster_id":1,"findings":[],"summary":{"critical":1,"warning":2,"info":3}}`)
	run, err := s.SaveDiagnosticRun(domain.DiagnosticRun{ClusterID: cluster.ID, GeneratedAt: time.Now().UTC(), FindingCount: 6, Summary: domain.DiagnosticSummary{Critical: 1, Warning: 2, Info: 3}, Report: raw})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListDiagnosticRuns(cluster.ID, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != run.ID || rows[0].Summary.Warning != 2 {
		t.Fatalf("unexpected runs: %+v", rows)
	}
	loaded, err := s.GetDiagnosticRun(cluster.ID, run.ID)
	if err != nil || string(loaded.Report) != string(raw) {
		t.Fatalf("run lookup: %+v, %v", loaded, err)
	}
	config := domain.DiagnosticRuleConfig{ClusterID: cluster.ID, Rules: map[string]domain.DiagnosticRuleSetting{"JVM_HEAP_PRESSURE": {Enabled: false, Thresholds: map[string]float64{"warning_percent": 75, "critical_percent": 88}}}}
	if _, err = s.SaveDiagnosticRuleConfig(config); err != nil {
		t.Fatal(err)
	}
	saved, err := s.GetDiagnosticRuleConfig(cluster.ID)
	if err != nil {
		t.Fatal(err)
	}
	setting := saved.Rules["JVM_HEAP_PRESSURE"]
	if setting.Enabled || setting.Thresholds["critical_percent"] != 88 {
		t.Fatalf("unexpected rule config: %+v", saved)
	}
}

func TestPerformanceSamplesAreNotCreatedInSQLite(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var count int
	if err = store.DB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='performance_samples'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("performance_samples table must not be created in a fresh SQLite database")
	}
}

func TestDiagnosticInterventionPersistence(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "interventions.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cluster, err := store.SaveCluster(Cluster{Name: "intervention-test", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	event := domain.DiagnosticIntervention{ClusterID: cluster.ID, RootCauseID: "root:cpu", OccurredAt: time.Now().UTC(), Title: "Reduce query concurrency", Action: "Reduced client concurrency", Notes: "Operator confirmed", ControlNodeIDs: []string{"node-b", "node-c"}, Confounders: map[string]string{"traffic": "stable", "deployment": "none"}}
	saved, err := store.SaveDiagnosticIntervention(event)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := store.ListDiagnosticInterventions(cluster.ID, "root:cpu")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != saved.ID || rows[0].Action != event.Action {
		t.Fatalf("unexpected interventions: %+v", rows)
	}
	all, err := store.ListDiagnosticInterventions(cluster.ID, "")
	if err != nil || len(all) != 1 {
		t.Fatalf("unfiltered interventions: %+v %v", all, err)
	}
}

func TestDiagnosticRootCauseReviewPersistence(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "reviews.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cluster, err := store.SaveCluster(Cluster{Name: "review", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	review := domain.DiagnosticRootCauseReview{ClusterID: cluster.ID, RootCauseID: "root:cpu", Kind: "node_cpu_pressure", Outcome: "confirmed", PredictedConfidence: 0.82, Notes: "Repeated controlled observation", ReviewedAt: time.Now().UTC()}
	saved, err := store.SaveDiagnosticRootCauseReview(review)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := store.ListDiagnosticRootCauseReviews(cluster.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != saved.ID || rows[0].PredictedConfidence != 0.82 || rows[0].Outcome != "confirmed" {
		t.Fatalf("unexpected root-cause reviews: %+v", rows)
	}
}

func TestDiagnosticInterventionSchemaMigratesExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE diagnostic_interventions (id INTEGER PRIMARY KEY AUTOINCREMENT,cluster_id INTEGER NOT NULL,root_cause_id TEXT NOT NULL,occurred_at DATETIME NOT NULL,title TEXT NOT NULL,action TEXT NOT NULL,notes TEXT NOT NULL DEFAULT '',created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cluster, err := store.SaveCluster(Cluster{Name: "legacy", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	event, err := store.SaveDiagnosticIntervention(domain.DiagnosticIntervention{ClusterID: cluster.ID, RootCauseID: "root:cpu", OccurredAt: time.Now().UTC(), Title: "Tune", Action: "Adjusted concurrency", ControlNodeIDs: []string{"control-1"}, Confounders: map[string]string{"traffic": "stable"}})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := store.ListDiagnosticInterventions(cluster.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != event.ID || len(rows[0].ControlNodeIDs) != 1 || rows[0].Confounders["traffic"] != "stable" {
		t.Fatalf("legacy schema migration did not persist new fields: %+v", rows)
	}
}

func TestUpgradeFromV100PreservesOperationalDataAndRestrictsDatabaseMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
CREATE TABLE clusters (id INTEGER PRIMARY KEY AUTOINCREMENT,name TEXT NOT NULL,endpoint TEXT NOT NULL,auth_type TEXT NOT NULL DEFAULT 'none',username TEXT NOT NULL DEFAULT '',password TEXT NOT NULL DEFAULT '',api_key TEXT NOT NULL DEFAULT '',insecure_skip_verify INTEGER NOT NULL DEFAULT 0,version TEXT NOT NULL DEFAULT '',distribution TEXT NOT NULL DEFAULT '',created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE inspections (id INTEGER PRIMARY KEY AUTOINCREMENT,cluster_id INTEGER NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,status TEXT NOT NULL,finding_count INTEGER NOT NULL DEFAULT 0,findings TEXT NOT NULL DEFAULT '[]',created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE diagnostic_runs (id INTEGER PRIMARY KEY AUTOINCREMENT,cluster_id INTEGER NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,generated_at DATETIME NOT NULL,finding_count INTEGER NOT NULL,critical_count INTEGER NOT NULL,warning_count INTEGER NOT NULL,info_count INTEGER NOT NULL,report TEXT NOT NULL);
CREATE TABLE diagnostic_interventions (id INTEGER PRIMARY KEY AUTOINCREMENT,cluster_id INTEGER NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,root_cause_id TEXT NOT NULL,occurred_at DATETIME NOT NULL,title TEXT NOT NULL,action TEXT NOT NULL,notes TEXT NOT NULL DEFAULT '',control_node_ids TEXT NOT NULL DEFAULT '[]',confounders TEXT NOT NULL DEFAULT '{}',created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE operation_audit (id INTEGER PRIMARY KEY AUTOINCREMENT,cluster_id INTEGER NOT NULL REFERENCES clusters(id) ON DELETE CASCADE,method TEXT NOT NULL,path TEXT NOT NULL,body TEXT NOT NULL DEFAULT '',status_code INTEGER NOT NULL DEFAULT 0,duration_ms INTEGER NOT NULL DEFAULT 0,outcome TEXT NOT NULL,error TEXT NOT NULL DEFAULT '',confirmed INTEGER NOT NULL DEFAULT 0,created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
INSERT INTO clusters(id,name,endpoint,auth_type,username,password,api_key,distribution) VALUES(7,'production','https://search.example:9200','basic','operator','preserve-me','', 'OpenSearch');
INSERT INTO inspections(id,cluster_id,status,finding_count,findings) VALUES(11,7,'completed',1,'[{"code":"KEEP"}]');
INSERT INTO diagnostic_runs(id,cluster_id,generated_at,finding_count,critical_count,warning_count,info_count,report) VALUES(12,7,'2026-01-01T00:00:00Z',1,0,1,0,'{"findings":[{"code":"KEEP"}]}');
INSERT INTO diagnostic_interventions(id,cluster_id,root_cause_id,occurred_at,title,action,notes,control_node_ids,confounders) VALUES(13,7,'root:cpu','2026-01-01T00:00:00Z','Tune','Adjusted','retain','["node-a"]','{"traffic":"stable"}');
INSERT INTO operation_audit(id,cluster_id,method,path,body,status_code,duration_ms,outcome,error,confirmed) VALUES(14,7,'POST','/_cluster/reroute','{}',200,3,'success','',1);`)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cluster, err := store.GetCluster(7)
	if err != nil {
		t.Fatal(err)
	}
	if cluster.Engine != "opensearch" || cluster.Password != "preserve-me" || cluster.Username != "operator" {
		t.Fatalf("cluster data lost during upgrade: %+v", cluster)
	}
	for _, item := range []struct {
		table string
		id    int
	}{{"inspections", 11}, {"diagnostic_runs", 12}, {"diagnostic_interventions", 13}, {"operation_audit", 14}} {
		var count int
		if err := store.DB.QueryRow("SELECT COUNT(*) FROM "+item.table+" WHERE id=?", item.id).Scan(&count); err != nil || count != 1 {
			t.Fatalf("%s record %d not preserved: count=%d err=%v", item.table, item.id, count, err)
		}
	}
	auditRows, err := store.ListOperationAudit(7)
	if err != nil {
		t.Fatal(err)
	}
	if len(auditRows) != 1 || auditRows[0].ID != 14 || auditRows[0].ResponseBody != "" {
		t.Fatalf("legacy audit record did not survive response-body migration: %+v", auditRows)
	}
	if _, err := store.SaveOperationAudit(OperationAudit{ClusterID: 7, Method: "POST", Path: "/_cluster/reroute", Body: "{}", ResponseBody: `{"acknowledged":true}`, Outcome: "success", Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	auditRows, err = store.ListOperationAudit(7)
	if err != nil {
		t.Fatal(err)
	}
	if len(auditRows) != 2 || auditRows[0].ResponseBody != `{"acknowledged":true}` {
		t.Fatalf("audit response body was not persisted: %+v", auditRows)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("database mode = %o, want 600", got)
	}
}

func TestDiagnosticAlertLifecycleDedupResolveAndReopen(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "alerts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cluster, err := s.SaveCluster(Cluster{Name: "alerts", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	finding := domain.DiagnosticFinding{ID: "heap:node-a", Code: "JVM_HEAP_PRESSURE", Severity: domain.DiagnosticWarning, Title: "Heap pressure", Summary: "Heap is high"}
	at := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	events, err := s.ReconcileDiagnosticAlerts(cluster.ID, []domain.DiagnosticFinding{finding}, at, 2, "complete")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("pending alert emitted event: %+v", events)
	}
	alerts, err := s.ListDiagnosticAlerts(cluster.ID, "pending", 10)
	if err != nil || len(alerts) != 1 || alerts[0].PendingCount != 1 {
		t.Fatalf("pending state: %+v err=%v", alerts, err)
	}
	events, err = s.ReconcileDiagnosticAlerts(cluster.ID, []domain.DiagnosticFinding{finding}, at.Add(time.Minute), 2, "complete")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Transition != "firing" {
		t.Fatalf("expected firing event: %+v", events)
	}
	events, err = s.ReconcileDiagnosticAlerts(cluster.ID, []domain.DiagnosticFinding{finding}, at.Add(2*time.Minute), 2, "complete")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("duplicate firing event: %+v", events)
	}
	events, err = s.ReconcileDiagnosticAlerts(cluster.ID, nil, at.Add(3*time.Minute), 2, "partial")
	if err != nil || len(events) != 0 {
		t.Fatalf("incomplete diagnostic must not resolve alert: events=%+v err=%v", events, err)
	}
	stillFiring, err := s.ListDiagnosticAlerts(cluster.ID, "firing", 10)
	if err != nil || len(stillFiring) != 1 {
		t.Fatalf("incomplete evidence resolved alert: %+v err=%v", stillFiring, err)
	}
	events, err = s.ReconcileDiagnosticAlerts(cluster.ID, nil, at.Add(4*time.Minute), 2, "complete")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Transition != "resolved" {
		t.Fatalf("expected recovery event: %+v", events)
	}
	events, err = s.ReconcileDiagnosticAlerts(cluster.ID, []domain.DiagnosticFinding{finding}, at.Add(4*time.Minute), 2, "complete")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("reopened alert fired too early: %+v", events)
	}
	events, err = s.ReconcileDiagnosticAlerts(cluster.ID, []domain.DiagnosticFinding{finding}, at.Add(5*time.Minute), 2, "complete")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Transition != "firing" {
		t.Fatalf("reopened alert did not fire: %+v", events)
	}
	history, err := s.ListDiagnosticAlertEvents(cluster.ID, 20)
	if err != nil || len(history) != 3 {
		t.Fatalf("event history: %d err=%v", len(history), err)
	}
	if err = s.DeleteCluster(cluster.ID); err != nil {
		t.Fatal(err)
	}
	alerts, err = s.ListDiagnosticAlerts(cluster.ID, "", 10)
	if err != nil || len(alerts) != 0 {
		t.Fatalf("alerts not cascade-deleted: %+v err=%v", alerts, err)
	}
	history, err = s.ListDiagnosticAlertEvents(cluster.ID, 10)
	if err != nil || len(history) != 0 {
		t.Fatalf("events not cascade-deleted: %+v err=%v", history, err)
	}
}

func TestAlertTransitionsCreateDurableNotificationOutbox(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "notification-outbox.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cluster, err := s.SaveCluster(Cluster{Name: "outbox", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	finding := domain.DiagnosticFinding{ID: "node-1", Code: "NODE_HEAP_HIGH", Severity: domain.DiagnosticWarning, Title: "Heap high", Summary: "Heap usage is high", Recommendation: "Verify heap pressure and GC behavior", Evidence: []domain.DiagnosticEvidence{{EntityID: "node:node-1"}}}
	at := time.Now().UTC()
	if _, err = s.ReconcileDiagnosticAlerts(cluster.ID, []domain.DiagnosticFinding{finding}, at, 1, "complete"); err != nil {
		t.Fatal(err)
	}
	rows, err := s.ListNotificationDeliveries(cluster.ID, 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("outbox rows=%+v err=%v", rows, err)
	}
	if rows[0].Status != "queued" || rows[0].Transition != "firing" || rows[0].Attempts != 0 || rows[0].Severity != domain.DiagnosticWarning || rows[0].EntityID != "node:node-1" || rows[0].Recommendation == "" || rows[0].DataQualityStatus != "complete" || rows[0].WindowStart.IsZero() || rows[0].WindowEnd.IsZero() {
		t.Fatalf("unexpected queued delivery payload: %+v", rows[0])
	}
	rows[0].Status = "sent"
	rows[0].Attempts = 1
	if err = s.UpdateNotificationDelivery(rows[0]); err != nil {
		t.Fatal(err)
	}
	due, err := s.ListDueNotificationDeliveries(time.Now().Add(time.Minute), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 0 {
		t.Fatalf("sent delivery returned as due: %+v", due)
	}
}

func TestDiagnosticScheduleDefaultsDisabledAndValidatesInterval(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "schedule.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := s.SaveCluster(Cluster{Name: "schedule", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := s.GetDiagnosticScheduleConfig(c.ID)
	if err != nil || cfg.Enabled || cfg.IntervalSeconds != 300 {
		t.Fatalf("default schedule: %+v err=%v", cfg, err)
	}
	if _, err = s.SaveDiagnosticScheduleConfig(domain.DiagnosticScheduleConfig{ClusterID: c.ID, Enabled: true, IntervalSeconds: 30}); err == nil {
		t.Fatal("too-short diagnostic interval accepted")
	}
	cfg, err = s.SaveDiagnosticScheduleConfig(domain.DiagnosticScheduleConfig{ClusterID: c.ID, Enabled: true, IntervalSeconds: 900})
	if err != nil || !cfg.Enabled || cfg.IntervalSeconds != 900 {
		t.Fatalf("save schedule: %+v err=%v", cfg, err)
	}
	if err = s.DeleteCluster(c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetDiagnosticScheduleConfig(c.ID); err != nil {
		t.Fatalf("deleted cluster schedule should fall back to disabled default: %v", err)
	}
}

func TestPartialEvidenceDoesNotAdvancePendingAlert(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "partial-alert.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cluster, err := s.SaveCluster(Cluster{Name: "partial", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	finding := domain.DiagnosticFinding{ID: "heap-node", Code: "HEAP_PRESSURE", Severity: domain.DiagnosticWarning, Title: "Heap pressure", Summary: "Heap high"}
	at := time.Now().UTC()
	for i := 0; i < 2; i++ {
		if _, err = s.ReconcileDiagnosticAlerts(cluster.ID, []domain.DiagnosticFinding{finding}, at.Add(time.Duration(i)*time.Minute), 2, "partial"); err != nil {
			t.Fatal(err)
		}
	}
	alerts, err := s.ListDiagnosticAlerts(cluster.ID, "pending", 10)
	if err != nil || len(alerts) != 1 || alerts[0].PendingCount != 0 || alerts[0].DataQualityStatus != "partial" {
		t.Fatalf("partial evidence advanced alert: %+v err=%v", alerts, err)
	}
	if _, err = s.ReconcileDiagnosticAlerts(cluster.ID, []domain.DiagnosticFinding{finding}, at.Add(2*time.Minute), 2, "complete"); err != nil {
		t.Fatal(err)
	}
	alerts, err = s.ListDiagnosticAlerts(cluster.ID, "pending", 10)
	if err != nil || len(alerts) != 1 || alerts[0].PendingCount != 1 {
		t.Fatalf("first complete observation not counted: %+v err=%v", alerts, err)
	}
	events, err := s.ReconcileDiagnosticAlerts(cluster.ID, []domain.DiagnosticFinding{finding}, at.Add(3*time.Minute), 2, "complete")
	if err != nil || len(events) != 1 || events[0].Transition != "firing" {
		t.Fatalf("second complete observation did not fire: %+v err=%v", events, err)
	}
}
