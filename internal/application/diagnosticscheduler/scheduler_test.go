package diagnosticscheduler

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
	"github.com/aisearchkit/inspector/internal/repository"
)

type clusterSource struct {
	mu   sync.Mutex
	rows []domain.Cluster
}

func (r *clusterSource) ListClusters() ([]domain.Cluster, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]domain.Cluster(nil), r.rows...), nil
}
func (*clusterSource) GetCluster(int64) (domain.Cluster, error) {
	return domain.Cluster{}, repository.ErrNotFound
}
func (*clusterSource) SaveCluster(c domain.Cluster) (domain.Cluster, error) { return c, nil }
func (*clusterSource) DeleteCluster(int64) error                            { return nil }

type blockingRunner struct {
	calls   atomic.Int32
	active  atomic.Int32
	max     atomic.Int32
	started chan struct{}
}

func (r *blockingRunner) RunDiagnostics(ctx context.Context, _ int64) (domain.DiagnosticReport, error) {
	n := r.active.Add(1)
	for {
		old := r.max.Load()
		if n <= old || r.max.CompareAndSwap(old, n) {
			break
		}
	}
	r.calls.Add(1)
	select {
	case r.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	r.active.Add(-1)
	return domain.DiagnosticReport{}, ctx.Err()
}
func TestSchedulerBoundsConcurrencyAndCancelsOnShutdown(t *testing.T) {
	clusters := &clusterSource{rows: []domain.Cluster{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}}}
	runner := &blockingRunner{started: make(chan struct{}, 8)}
	cfg := Config{Interval: time.Millisecond, Timeout: time.Second, MaxConcurrent: 1, Jitter: time.Millisecond, MaxBackoff: time.Second, PendingObservations: 2, TickInterval: time.Millisecond}
	scheduler := New(clusters, nil, runner, cfg)
	ctx, cancel := context.WithCancel(context.Background())
	scheduler.Start(ctx)
	select {
	case <-runner.started:
	case <-time.After(time.Second):
		t.Fatal("scheduler did not start a diagnostic")
	}
	time.Sleep(30 * time.Millisecond)
	if got := runner.max.Load(); got > 1 {
		t.Fatalf("concurrency exceeded limit: %d", got)
	}
	cancel()
	done := make(chan struct{})
	go func() { scheduler.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("scheduler did not wait for canceled tasks")
	}
	if got := runner.active.Load(); got != 0 {
		t.Fatalf("%d diagnostic tasks still active", got)
	}
}
func TestSchedulerCancelsRemovedCluster(t *testing.T) {
	clusters := &clusterSource{rows: []domain.Cluster{{ID: 9}}}
	runner := &blockingRunner{started: make(chan struct{}, 1)}
	scheduler := New(clusters, nil, runner, Config{Interval: time.Millisecond, Timeout: time.Second, MaxConcurrent: 1, Jitter: time.Millisecond, TickInterval: time.Millisecond})
	scheduler.mu.Lock()
	scheduler.runs[9] = &clusterRun{next: time.Now().Add(-time.Second), interval: scheduler.config.Interval}
	scheduler.mu.Unlock()
	scheduler.reconcile(context.Background())
	select {
	case <-runner.started:
	case <-time.After(time.Second):
		t.Fatal("run did not start")
	}
	clusters.mu.Lock()
	clusters.rows = nil
	clusters.mu.Unlock()
	scheduler.reconcile(context.Background())
	done := make(chan struct{})
	go func() { scheduler.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("removed cluster task was not canceled")
	}
	if runner.active.Load() != 0 {
		t.Fatal("removed cluster task remains active")
	}
}

type scheduleSource struct {
	mu   sync.Mutex
	rows map[int64]domain.DiagnosticScheduleConfig
}

func (r *scheduleSource) GetDiagnosticScheduleConfig(id int64) (domain.DiagnosticScheduleConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if v, ok := r.rows[id]; ok {
		return v, nil
	}
	return domain.DiagnosticScheduleConfig{ClusterID: id, Enabled: false, IntervalSeconds: 300}, nil
}
func (r *scheduleSource) SaveDiagnosticScheduleConfig(v domain.DiagnosticScheduleConfig) (domain.DiagnosticScheduleConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rows[v.ClusterID] = v
	return v, nil
}
func (r *scheduleSource) ListDiagnosticScheduleConfigs() ([]domain.DiagnosticScheduleConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]domain.DiagnosticScheduleConfig, 0, len(r.rows))
	for _, v := range r.rows {
		out = append(out, v)
	}
	return out, nil
}

func TestSchedulerRequiresPerClusterOptIn(t *testing.T) {
	clusters := &clusterSource{rows: []domain.Cluster{{ID: 21}}}
	schedules := &scheduleSource{rows: map[int64]domain.DiagnosticScheduleConfig{}}
	runner := &blockingRunner{started: make(chan struct{}, 1)}
	scheduler := NewWithSchedules(clusters, nil, runner, Config{Interval: time.Minute, Timeout: time.Second, MaxConcurrent: 1, Jitter: time.Millisecond, TickInterval: time.Millisecond}, schedules)
	scheduler.reconcile(context.Background())
	if len(scheduler.runs) != 0 {
		t.Fatal("new cluster should not be scheduled without opt-in")
	}
	schedules.SaveDiagnosticScheduleConfig(domain.DiagnosticScheduleConfig{ClusterID: 21, Enabled: true, IntervalSeconds: 60})
	scheduler.reconcile(context.Background())
	scheduler.mu.Lock()
	scheduler.runs[21].next = time.Now().Add(-time.Second)
	scheduler.mu.Unlock()
	scheduler.reconcile(context.Background())
	select {
	case <-runner.started:
	case <-time.After(time.Second):
		t.Fatal("enabled cluster did not start diagnostics")
	}
	scheduler.CancelCluster(21)
	done := make(chan struct{})
	go func() { scheduler.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("opt-in diagnostic task did not cancel")
	}
}

func TestStoppingScheduleDoesNotPermanentlyRemoveCluster(t *testing.T) {
	clusters := &clusterSource{rows: []domain.Cluster{{ID: 31}}}
	schedules := &scheduleSource{rows: map[int64]domain.DiagnosticScheduleConfig{31: {ClusterID: 31, Enabled: true, IntervalSeconds: 60}}}
	runner := &blockingRunner{started: make(chan struct{}, 2)}
	scheduler := NewWithSchedules(clusters, nil, runner, Config{Interval: time.Minute, Timeout: time.Second, MaxConcurrent: 1, Jitter: time.Millisecond, TickInterval: time.Millisecond}, schedules)
	scheduler.reconcile(context.Background())
	scheduler.mu.Lock()
	scheduler.runs[31].next = time.Now().Add(-time.Second)
	scheduler.mu.Unlock()
	scheduler.reconcile(context.Background())
	select {
	case <-runner.started:
	case <-time.After(time.Second):
		t.Fatal("first scheduled run did not start")
	}
	schedules.SaveDiagnosticScheduleConfig(domain.DiagnosticScheduleConfig{ClusterID: 31, Enabled: false, IntervalSeconds: 60})
	scheduler.StopCluster(31)
	scheduler.Wait()
	if scheduler.removedClusters[31] {
		t.Fatal("stopping a schedule must not tombstone the cluster")
	}
	scheduler.reconcile(context.Background())
	if scheduler.runs[31] != nil {
		t.Fatal("disabled schedule unexpectedly recreated a run")
	}
	schedules.SaveDiagnosticScheduleConfig(domain.DiagnosticScheduleConfig{ClusterID: 31, Enabled: true, IntervalSeconds: 60})
	scheduler.reconcile(context.Background())
	scheduler.mu.Lock()
	scheduler.runs[31].next = time.Now().Add(-time.Second)
	scheduler.mu.Unlock()
	scheduler.reconcile(context.Background())
	select {
	case <-runner.started:
	case <-time.After(time.Second):
		t.Fatal("re-enabled schedule did not start")
	}
	scheduler.CancelCluster(31)
	scheduler.Wait()
}

func TestJitterCannotExceedQuarterOfShortInterval(t *testing.T) {
	scheduler := New(&clusterSource{}, nil, &blockingRunner{started: make(chan struct{}, 1)}, Config{Interval: time.Minute, Jitter: 10 * time.Minute, MaxConcurrent: 1})
	for i := 0; i < 100; i++ {
		value := scheduler.jitter(time.Minute)
		if value < -15*time.Second || value > 15*time.Second {
			t.Fatalf("jitter %s exceeds 25%% interval cap", value)
		}
	}
}

func TestDiagnosticDataQualityIgnoresOptionalAllocationExplainOnly(t *testing.T) {
	report := domain.DiagnosticReport{CollectionIssues: []domain.DiagnosticCollectionIssue{{Source: "_cluster/allocation/explain shard-a"}}, EvidenceGraph: domain.DiagnosticEvidenceGraph{DataQuality: []domain.DiagnosticDataQuality{{Source: "_cluster/health", Status: "observed"}}}}
	if got := diagnosticDataQuality(report); got != "complete" {
		t.Fatalf("optional allocation explain failure should not block unrelated alert transitions: %s", got)
	}
	report.CollectionIssues = append(report.CollectionIssues, domain.DiagnosticCollectionIssue{Source: "_cat/indices"})
	if got := diagnosticDataQuality(report); got != "partial" {
		t.Fatalf("index collection failure must block recovery: %s", got)
	}
	report.CollectionIssues = nil
	report.EvidenceGraph.DataQuality = append(report.EvidenceGraph.DataQuality, domain.DiagnosticDataQuality{Source: "performance_samples", Status: "missing"})
	if got := diagnosticDataQuality(report); got != "partial" {
		t.Fatalf("missing performance samples must block recovery: %s", got)
	}
}
