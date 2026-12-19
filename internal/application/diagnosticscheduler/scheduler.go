// Package diagnosticscheduler runs periodic diagnostics independently from
// performance sampling, with bounded concurrency and per-cluster backoff.
package diagnosticscheduler

import (
	"context"
	"log"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
	"github.com/aisearchkit/inspector/internal/repository"
)

type Runner interface {
	RunDiagnostics(context.Context, int64) (domain.DiagnosticReport, error)
}
type Config struct {
	Interval            time.Duration
	Timeout             time.Duration
	MaxConcurrent       int
	Jitter              time.Duration
	MaxBackoff          time.Duration
	PendingObservations int
	TickInterval        time.Duration
}

func DefaultConfig() Config {
	cfg := Config{Interval: 5 * time.Minute, Timeout: 90 * time.Second, MaxConcurrent: 2, Jitter: 30 * time.Second, MaxBackoff: 30 * time.Minute, PendingObservations: 2, TickInterval: 5 * time.Second}
	if value, ok := os.LookupEnv("INSPECTOR_DIAGNOSTIC_TIMEOUT"); ok {
		if d, e := time.ParseDuration(value); e == nil && d >= 5*time.Second && d <= 5*time.Minute {
			cfg.Timeout = d
		}
	}
	if value, ok := os.LookupEnv("INSPECTOR_DIAGNOSTIC_JITTER"); ok {
		if d, e := time.ParseDuration(value); e == nil && d >= 0 && d <= 10*time.Minute {
			cfg.Jitter = d
		}
	}
	if value, ok := os.LookupEnv("INSPECTOR_DIAGNOSTIC_MAX_BACKOFF"); ok {
		if d, e := time.ParseDuration(value); e == nil && d >= cfg.Interval && d <= 24*time.Hour {
			cfg.MaxBackoff = d
		}
	}
	if value, ok := os.LookupEnv("INSPECTOR_DIAGNOSTIC_MAX_CONCURRENT"); ok {
		if n, e := strconv.Atoi(value); e == nil && n >= 1 && n <= 8 {
			cfg.MaxConcurrent = n
		}
	}
	if value, ok := os.LookupEnv("INSPECTOR_DIAGNOSTIC_PENDING_OBSERVATIONS"); ok {
		if n, e := strconv.Atoi(value); e == nil && n >= 1 && n <= 5 {
			cfg.PendingObservations = n
		}
	}
	return cfg
}

type clusterRun struct {
	cancel   context.CancelFunc
	done     chan struct{}
	next     time.Time
	failures int
	removed  bool
	interval time.Duration
}
type Scheduler struct {
	clusters        repository.ClusterRepository
	alerts          repository.DiagnosticAlertRepository
	schedules       repository.DiagnosticScheduleRepository
	runner          Runner
	config          Config
	mu              sync.Mutex
	rngMu           sync.Mutex
	wg              sync.WaitGroup
	runs            map[int64]*clusterRun
	sem             chan struct{}
	rand            *rand.Rand
	removedClusters map[int64]bool
}

func New(clusters repository.ClusterRepository, alerts repository.DiagnosticAlertRepository, runner Runner, config Config) *Scheduler {
	return NewWithSchedules(clusters, alerts, runner, config, nil)
}
func NewWithSchedules(clusters repository.ClusterRepository, alerts repository.DiagnosticAlertRepository, runner Runner, config Config, schedules repository.DiagnosticScheduleRepository) *Scheduler {
	d := DefaultConfig()
	if config.Interval > 0 {
		d.Interval = config.Interval
	}
	if config.Timeout > 0 {
		d.Timeout = config.Timeout
	}
	if config.MaxConcurrent > 0 {
		d.MaxConcurrent = config.MaxConcurrent
	}
	if config.Jitter > 0 {
		d.Jitter = config.Jitter
	}
	if config.MaxBackoff > 0 {
		d.MaxBackoff = config.MaxBackoff
	}
	if config.PendingObservations > 0 {
		d.PendingObservations = config.PendingObservations
	}
	if config.TickInterval > 0 {
		d.TickInterval = config.TickInterval
	}
	return &Scheduler{clusters: clusters, alerts: alerts, schedules: schedules, runner: runner, config: d, runs: make(map[int64]*clusterRun), sem: make(chan struct{}, d.MaxConcurrent), rand: rand.New(rand.NewSource(time.Now().UnixNano())), removedClusters: make(map[int64]bool)}
}
func (s *Scheduler) Start(ctx context.Context) {
	s.wg.Add(1)
	go func() { defer s.wg.Done(); s.loop(ctx) }()
}
func (s *Scheduler) Wait() { s.wg.Wait() }
func (s *Scheduler) StopCluster(id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if run := s.runs[id]; run != nil {
		run.removed = true
		if run.cancel != nil {
			run.cancel()
		} else {
			delete(s.runs, id)
		}
	}
}
func (s *Scheduler) CancelCluster(id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removedClusters[id] = true
	if run := s.runs[id]; run != nil {
		run.removed = true
		if run.cancel != nil {
			run.cancel()
		} else {
			delete(s.runs, id)
		}
	}
}
func (s *Scheduler) loop(ctx context.Context) {
	ticker := time.NewTicker(s.config.TickInterval)
	defer ticker.Stop()
	s.reconcile(ctx)
	for {
		select {
		case <-ctx.Done():
			s.cancelAll()
			return
		case <-ticker.C:
			s.reconcile(ctx)
		}
	}
}
func (s *Scheduler) reconcile(ctx context.Context) {
	clusters, err := s.clusters.ListClusters()
	if err != nil {
		log.Printf("diagnostic scheduler: list clusters: %v", err)
		return
	}
	type scheduledCluster struct {
		cluster  domain.Cluster
		enabled  bool
		interval time.Duration
	}
	scheduleByCluster := make(map[int64]domain.DiagnosticScheduleConfig)
	if s.schedules != nil {
		configs, configErr := s.schedules.ListDiagnosticScheduleConfigs()
		if configErr != nil {
			log.Printf("diagnostic scheduler: list schedules: %v", configErr)
			return
		}
		for _, config := range configs {
			scheduleByCluster[config.ClusterID] = config
		}
	}
	scheduled := make([]scheduledCluster, 0, len(clusters))
	present := make(map[int64]bool, len(clusters))
	for _, cluster := range clusters {
		present[cluster.ID] = true
		item := scheduledCluster{cluster: cluster, enabled: s.schedules == nil, interval: s.config.Interval}
		if config, ok := scheduleByCluster[cluster.ID]; ok {
			item.enabled = config.Enabled
			if config.IntervalSeconds >= 60 && config.IntervalSeconds <= 86400 {
				item.interval = time.Duration(config.IntervalSeconds) * time.Second
			}
		}
		scheduled = append(scheduled, item)
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range s.removedClusters {
		if !present[id] {
			delete(s.removedClusters, id)
		}
	}
	for id, run := range s.runs {
		if !present[id] {
			if run.cancel != nil {
				run.cancel()
			}
			if run.done == nil {
				delete(s.runs, id)
			}
		}
	}
	for _, item := range scheduled {
		cluster := item.cluster
		if s.removedClusters[cluster.ID] {
			continue
		}
		if !item.enabled {
			if existing := s.runs[cluster.ID]; existing != nil {
				existing.removed = true
				if existing.cancel != nil {
					existing.cancel()
				} else {
					delete(s.runs, cluster.ID)
				}
			}
			continue
		}
		interval := item.interval
		run := s.runs[cluster.ID]
		if run == nil {
			s.runs[cluster.ID] = &clusterRun{next: now.Add(interval + s.jitter(interval)), interval: interval}
			continue
		}
		if run.interval != interval {
			run.interval = interval
			run.next = now.Add(interval + s.jitter(interval))
		}
		if run.cancel != nil || now.Before(run.next) {
			continue
		}
		select {
		case s.sem <- struct{}{}:
		default:
			continue
		}
		runCtx, cancel := context.WithTimeout(ctx, s.config.Timeout)
		run.cancel = cancel
		run.done = make(chan struct{})
		s.wg.Add(1)
		go func(id int64, current *clusterRun, taskCtx context.Context) {
			defer s.wg.Done()
			s.execute(taskCtx, id, current)
		}(cluster.ID, run, runCtx)
	}
}

func (s *Scheduler) execute(ctx context.Context, clusterID int64, run *clusterRun) {
	failed := false
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		run.cancel()
		run.cancel = nil
		close(run.done)
		run.done = nil
		if run.removed {
			delete(s.runs, clusterID)
			return
		}
		if failed {
			run.failures++
		} else {
			run.failures = 0
		}
		delay := run.interval
		if delay <= 0 {
			delay = s.config.Interval
		}
		maxBackoff := s.config.MaxBackoff
		if maxBackoff < delay {
			maxBackoff = delay
		}
		if run.failures > 0 {
			for i := 1; i < run.failures && delay < maxBackoff; i++ {
				delay *= 2
			}
			if delay > maxBackoff {
				delay = maxBackoff
			}
		}
		run.next = time.Now().Add(delay + s.jitter(delay))
	}()
	defer func() { <-s.sem }()
	report, err := s.runner.RunDiagnostics(ctx, clusterID)
	if err != nil {
		if ctx.Err() != context.Canceled {
			failed = true
			log.Printf("diagnostic scheduler: cluster %d: %v", clusterID, err)
		}
		return
	}
	if s.alerts != nil {
		qualityStatus := diagnosticDataQuality(report)
		if _, err = s.alerts.ReconcileDiagnosticAlerts(clusterID, report.Findings, report.GeneratedAt, s.config.PendingObservations, qualityStatus); err != nil {
			failed = true
			log.Printf("diagnostic scheduler: reconcile alerts for cluster %d: %v", clusterID, err)
		}
	}
}
func diagnosticDataQuality(report domain.DiagnosticReport) string {
	optionalAllocationExplain := func(source string) bool {
		return source == "_cluster/allocation/explain" || strings.HasPrefix(source, "_cluster/allocation/explain ")
	}
	for _, issue := range report.CollectionIssues {
		if !optionalAllocationExplain(issue.Source) {
			return "partial"
		}
	}
	for _, quality := range report.EvidenceGraph.DataQuality {
		if quality.Status != "observed" && !optionalAllocationExplain(quality.Source) {
			return "partial"
		}
	}
	return "complete"
}

func (s *Scheduler) jitter(base time.Duration) time.Duration {
	maxJitter := s.config.Jitter
	if base > 0 && maxJitter > base/4 {
		maxJitter = base / 4
	}
	if maxJitter <= 0 {
		return 0
	}
	s.rngMu.Lock()
	defer s.rngMu.Unlock()
	return time.Duration(s.rand.Int63n(int64(maxJitter)*2+1)) - maxJitter
}
func (s *Scheduler) cancelAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, run := range s.runs {
		if run.cancel != nil {
			run.cancel()
		}
	}
}
