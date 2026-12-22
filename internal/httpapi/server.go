package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	clusterapp "github.com/aisearchkit/inspector/internal/application/cluster"
	devtoolsapp "github.com/aisearchkit/inspector/internal/application/devtools"
	diagnosticscheduler "github.com/aisearchkit/inspector/internal/application/diagnosticscheduler"
	inspectionapp "github.com/aisearchkit/inspector/internal/application/inspection"
	notifications "github.com/aisearchkit/inspector/internal/application/notifications"
	performanceapp "github.com/aisearchkit/inspector/internal/application/performance"
	"github.com/aisearchkit/inspector/internal/application/runtimeprofile"
	platformhttp "github.com/aisearchkit/inspector/internal/platform/httpclient"
	"github.com/aisearchkit/inspector/internal/repository"
	"strings"

	"github.com/aisearchkit/inspector/internal/datagrid"
	"github.com/aisearchkit/inspector/internal/domain"
	_ "github.com/aisearchkit/inspector/internal/engines/compat"
	_ "github.com/aisearchkit/inspector/internal/engines/easysearch"
	_ "github.com/aisearchkit/inspector/internal/engines/elasticsearch"
	_ "github.com/aisearchkit/inspector/internal/engines/opensearch"
)

var Version = "dev"

// clusterRequest is the write-only API contract. Credentials are accepted on
// create/test requests but remain excluded from domain.Cluster JSON responses.
type clusterRequest struct {
	Name               string `json:"name"`
	Endpoint           string `json:"endpoint"`
	Engine             string `json:"engine"`
	AuthType           string `json:"auth_type"`
	Username           string `json:"username"`
	Password           string `json:"password"`
	APIKey             string `json:"api_key"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
}

func (r clusterRequest) cluster() domain.Cluster {
	return domain.Cluster{Name: r.Name, Endpoint: r.Endpoint, Engine: r.Engine, AuthType: r.AuthType, Username: r.Username, Password: r.Password, APIKey: r.APIKey, InsecureSkipVerify: r.InsecureSkipVerify}
}

type Server struct {
	DevTools        devToolsApplication
	Clusters        *clusterapp.Service
	Inspections     *inspectionapp.Service
	Performance     *performanceapp.Service
	Diagnostics     *diagnosticscheduler.Scheduler
	AlertRecords    repository.DiagnosticAlertRepository
	DiagnosticPages repository.DiagnosticPageRepository
	ScheduleRecords repository.DiagnosticScheduleRepository
	Notifications   *notifications.Service
	Mux             *http.ServeMux
	ProfileEnabled  bool
	Settings        repository.ApplicationSettingsRepository
}

// Dependencies is the explicit application composition contract for the HTTP adapter.
// Required and optional persistence ports are supplied independently so that enabling
// one feature never depends on a concrete store satisfying an unrelated interface.
type Dependencies struct {
	Clusters            repository.ClusterRepository
	Inspections         repository.InspectionRepository
	Diagnostics         repository.DiagnosticsRepository
	DiagnosticAlerts    repository.DiagnosticAlertRepository
	DiagnosticPages     repository.DiagnosticPageRepository
	DiagnosticSchedules repository.DiagnosticScheduleRepository
	Notifications       repository.NotificationRepository
	Settings            repository.ApplicationSettingsRepository
	DevTools            repository.DevToolsRepository
	Performance         repository.PerformanceRepository
}

func NewWithDependencies(deps Dependencies) *Server {
	var performanceService *performanceapp.Service
	if deps.Performance != nil {
		performanceService = performanceapp.New(deps.Clusters, deps.Performance)
	}
	v := &Server{
		ProfileEnabled:  true,
		Settings:        deps.Settings,
		Clusters:        clusterapp.New(deps.Clusters),
		Performance:     performanceService,
		AlertRecords:    deps.DiagnosticAlerts,
		DiagnosticPages: deps.DiagnosticPages,
		ScheduleRecords: deps.DiagnosticSchedules,
		Inspections:     inspectionapp.New(deps.Clusters, deps.Inspections, deps.Diagnostics, deps.Performance),
		DevTools:        devtoolsapp.New(deps.Clusters, deps.DevTools),
		Mux:             http.NewServeMux(),
	}
	if deps.DiagnosticAlerts != nil && deps.DiagnosticSchedules != nil {
		v.Diagnostics = diagnosticscheduler.NewWithSchedules(deps.Clusters, deps.DiagnosticAlerts, v.Inspections, diagnosticscheduler.DefaultConfig(), deps.DiagnosticSchedules)
		v.Clusters.SetDeleteHook(v.Diagnostics.CancelCluster)
	}
	if deps.Notifications != nil && deps.Settings != nil {
		v.Notifications = notifications.New(deps.Settings, deps.Notifications)
	}
	v.routes()
	return v
}

// New is retained as a compact convenience constructor for tests and embedders
// that use a single store implementing the optional repository ports.
func New(clusters repository.ClusterRepository, inspections repository.InspectionRepository, devtools repository.DevToolsRepository, performanceStores ...repository.PerformanceRepository) *Server {
	var diagnostics repository.DiagnosticsRepository
	var alerts repository.DiagnosticAlertRepository
	var schedules repository.DiagnosticScheduleRepository
	var notificationRecords repository.NotificationRepository
	var settings repository.ApplicationSettingsRepository
	if value, ok := inspections.(repository.DiagnosticsRepository); ok {
		diagnostics = value
	}
	if value, ok := inspections.(repository.DiagnosticAlertRepository); ok {
		alerts = value
	}
	var diagnosticPages repository.DiagnosticPageRepository
	if value, ok := inspections.(repository.DiagnosticPageRepository); ok {
		diagnosticPages = value
	}
	if value, ok := inspections.(repository.DiagnosticScheduleRepository); ok {
		schedules = value
	}
	if value, ok := inspections.(repository.NotificationRepository); ok {
		notificationRecords = value
	}
	if value, ok := clusters.(repository.ApplicationSettingsRepository); ok {
		settings = value
	}
	var performance repository.PerformanceRepository
	if len(performanceStores) > 0 {
		performance = performanceStores[0]
	}
	return NewWithDependencies(Dependencies{
		Clusters: clusters, Inspections: inspections, Diagnostics: diagnostics,
		DiagnosticAlerts: alerts, DiagnosticPages: diagnosticPages, DiagnosticSchedules: schedules,
		Notifications: notificationRecords, Settings: settings,
		DevTools: devtools, Performance: performance,
	})
}

func (s *Server) Handler() http.Handler { return securityHeaders(s.Mux) }
func (s *Server) Wait() {
	if s.Diagnostics != nil {
		s.Diagnostics.Wait()
	}
	if s.Notifications != nil {
		s.Notifications.Wait()
	}
}
func (s *Server) Start(ctx context.Context) {
	if s.Performance != nil {
		s.Performance.Start(ctx)
	}
	if s.Diagnostics != nil {
		s.Diagnostics.Start(ctx)
	}
	if s.Notifications != nil {
		s.Notifications.Start(ctx)
	}
}
func (s *Server) routes() {
	s.Mux.HandleFunc("/api/runtime/profile", s.runtimeProfile)
	s.Mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		write(w, 200, map[string]any{"status": "ok", "version": Version})
	})
	s.Mux.HandleFunc("/api/settings", s.settings)
	s.Mux.HandleFunc("/api/notifications/webhook", s.webhookSettings)
	s.Mux.HandleFunc("/api/notifications/webhook/test", s.webhookSettings)
	s.Mux.HandleFunc("/api/clusters", s.clusters)
	s.Mux.HandleFunc("/api/clusters/test", s.testCluster)
	s.Mux.HandleFunc("/api/clusters/", s.clusterRoutes)
	s.Mux.HandleFunc("/api/diagnostics/knowledge-base", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			method(w)
			return
		}
		rows, err := s.Inspections.DiagnosticKnowledgeBase(0)
		if err != nil {
			fail(w, 500, err)
			return
		}
		write(w, http.StatusOK, rows)
	})
}
func (s *Server) runtimeProfile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		method(w)
		return
	}
	if !s.ProfileEnabled {
		write(w, http.StatusOK, map[string]any{"enabled": false})
		return
	}
	write(w, http.StatusOK, map[string]any{"enabled": true, "snapshot": runtimeprofile.Read()})
}

func (s *Server) clusters(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rows, e := s.Clusters.List()
		if e != nil {
			fail(w, 500, e)
			return
		}
		for i := range rows {
			rows[i].Username = ""
			rows[i].Password = ""
			rows[i].APIKey = ""
		}
		write(w, 200, rows)
	case http.MethodPost:
		var input clusterRequest
		if e := decode(r, &input); e != nil {
			fail(w, 400, e)
			return
		}
		saved, e := s.Clusters.Create(input.cluster())
		if e != nil {
			var connectionErr *clusterapp.ConnectionError
			var validationErr *clusterapp.ValidationError
			switch {
			case errors.As(e, &connectionErr):
				fail(w, http.StatusBadGateway, e)
			case errors.As(e, &validationErr):
				fail(w, http.StatusBadRequest, e)
			default:
				fail(w, http.StatusInternalServerError, e)
			}
			return
		}
		saved.Username = ""
		saved.Password = ""
		saved.APIKey = ""
		write(w, 201, saved)
	default:
		method(w)
	}
}
func (s *Server) testCluster(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		method(w)
		return
	}
	var input clusterRequest
	if e := decode(r, &input); e != nil {
		fail(w, 400, e)
		return
	}
	meta, e := s.Clusters.Test(input.cluster())
	if e != nil {
		var validationErr *clusterapp.ValidationError
		if errors.As(e, &validationErr) {
			fail(w, http.StatusBadRequest, e)
		} else {
			fail(w, http.StatusBadGateway, e)
		}
		return
	}
	write(w, 200, meta)
}
func (s *Server) clusterRoutes(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/clusters/"), "/"), "/")
	if len(parts) == 0 {
		return
	}
	id, e := strconv.ParseInt(parts[0], 10, 64)
	if e != nil || id <= 0 {
		fail(w, 400, errors.New("invalid cluster id"))
		return
	}
	if len(parts) == 1 && r.Method == http.MethodDelete {
		if e = s.Clusters.Delete(id); e != nil {
			fail(w, 500, e)
			return
		}
		write(w, 200, map[string]bool{"deleted": true})
		return
	}
	if len(parts) >= 2 && parts[1] == "devtools" {
		if _, lookupErr := s.Clusters.Get(id); lookupErr != nil {
			fail(w, 404, errors.New("cluster not found"))
			return
		}
		s.devtools(w, r, id, parts[2:])
		return
	}
	_, e = s.Clusters.Get(id)
	if e != nil {
		fail(w, 404, errors.New("cluster not found"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	parsePage := func() (datagrid.Query, bool) {
		q, err := datagrid.Parse(r.URL.Query())
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return datagrid.Query{}, false
		}
		return q, true
	}
	failPage := func(err error) {
		status := http.StatusInternalServerError
		if strings.Contains(err.Error(), "unsupported") || strings.Contains(err.Error(), "invalid") {
			status = http.StatusBadRequest
		}
		fail(w, status, err)
	}
	if len(parts) < 2 {
		fail(w, 404, errors.New("not found"))
		return
	}
	if len(parts) != 2 && parts[1] != "diagnostics" && parts[1] != "alerts" && parts[1] != "performance" && !(parts[1] == "explorer" && len(parts) == 3) {
		fail(w, 404, errors.New("not found"))
		return
	}
	switch parts[1] {
	case "overview":
		if r.Method != http.MethodGet {
			method(w)
			return
		}
		v, e := s.Clusters.Overview(ctx, id)
		if e != nil {
			fail(w, 502, e)
			return
		}
		write(w, 200, v)
	case "indices":
		if r.Method != http.MethodGet {
			method(w)
			return
		}
		v, e := s.Clusters.Indices(ctx, id)
		if e != nil {
			fail(w, 502, e)
			return
		}
		write(w, 200, v)
	case "index-detail":
		if r.Method != http.MethodGet {
			method(w)
			return
		}
		name := r.URL.Query().Get("name")
		v, e := s.Clusters.IndexDetail(ctx, id, name)
		if e != nil {
			fail(w, 502, e)
			return
		}
		write(w, 200, v)
	case "explorer":
		if r.Method != http.MethodGet {
			method(w)
			return
		}
		if len(parts) == 3 {
			switch parts[2] {
			case "summary":
				refresh := strings.EqualFold(r.URL.Query().Get("refresh"), "true")
				v, err := s.Clusters.ExplorerSummary(ctx, id, refresh)
				if err != nil {
					fail(w, 502, err)
					return
				}
				write(w, 200, v)
			case "shards":
				query, queryErr := datagrid.Parse(r.URL.Query())
				if queryErr != nil {
					fail(w, 400, queryErr)
					return
				}
				if err := clusterapp.ValidateExplorerShardSort(query.Sort); err != nil {
					fail(w, 400, err)
					return
				}
				filters := make([]clusterapp.ExplorerShardFilter, 0, len(query.Filters))
				for _, filter := range query.Filters {
					filters = append(filters, clusterapp.ExplorerShardFilter{Field: filter.Field, Operator: filter.Operator, Value: filter.Value})
				}
				if err := clusterapp.ValidateExplorerShardFilters(filters); err != nil {
					fail(w, 400, err)
					return
				}
				v, err := s.Clusters.ExplorerShards(ctx, id, clusterapp.ExplorerShardQuery{Filters: filters, Page: query.Page, PageSize: query.PageSize, State: r.URL.Query().Get("state"), Query: query.Search, Sort: query.Sort, Order: query.Order})
				if err != nil {
					fail(w, 502, err)
					return
				}
				write(w, 200, v)
			default:
				fail(w, 404, errors.New("not found"))
			}
			return
		}
		v, e := s.Clusters.Explorer(ctx, id)
		if e != nil {
			fail(w, 502, e)
			return
		}
		write(w, 200, v)
	case "nodes":
		if r.Method != http.MethodGet {
			method(w)
			return
		}
		v, e := s.Clusters.Nodes(ctx, id)
		if e != nil {
			fail(w, 502, e)
			return
		}
		write(w, 200, v)
	case "performance":
		if s.Performance == nil {
			fail(w, 503, errors.New("performance storage is unavailable"))
			return
		}
		if len(parts) == 2 && r.Method == http.MethodGet {
			period := r.URL.Query().Get("range")
			if period == "" {
				period = "60m"
			}
			result, err := s.Performance.Query(id, period)
			if err != nil {
				fail(w, 400, err)
				return
			}
			write(w, 200, result)
			return
		}
		if len(parts) == 3 && parts[2] == "collect" && r.Method == http.MethodPost {
			if err := s.Performance.CollectNow(ctx, id); err != nil {
				fail(w, 502, err)
				return
			}
			result, err := s.Performance.Query(id, "60m")
			if err != nil {
				fail(w, 500, err)
				return
			}
			write(w, 200, result)
			return
		}
		method(w)
	case "alerts":
		if s.AlertRecords == nil {
			fail(w, http.StatusServiceUnavailable, errors.New("alert persistence unavailable"))
			return
		}
		if len(parts) == 3 && parts[2] == "notifications" {
			if r.Method != http.MethodGet {
				method(w)
				return
			}
			if s.Notifications == nil {
				fail(w, http.StatusServiceUnavailable, errors.New("notification service unavailable"))
				return
			}
			if s.DiagnosticPages != nil && (r.URL.Query().Has("page") || r.URL.Query().Has("page_size") || r.URL.Query().Has("sort") || r.URL.Query().Has("q")) {
				q, ok := parsePage()
				if !ok {
					return
				}
				page, err := s.DiagnosticPages.ListNotificationDeliveriesPage(id, q)
				if err != nil {
					failPage(err)
					return
				}
				write(w, http.StatusOK, page)
				return
			}
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			rows, err := s.Notifications.History(id, limit)
			if err != nil {
				failPage(err)
				return
			}
			write(w, http.StatusOK, rows)
			return
		}
		if len(parts) == 3 && parts[2] == "events" {
			if r.Method != http.MethodGet {
				method(w)
				return
			}
			if s.DiagnosticPages != nil && (r.URL.Query().Has("page") || r.URL.Query().Has("page_size") || r.URL.Query().Has("sort") || r.URL.Query().Has("q")) {
				q, ok := parsePage()
				if !ok {
					return
				}
				page, err := s.DiagnosticPages.ListDiagnosticAlertEventsPage(id, q)
				if err != nil {
					failPage(err)
					return
				}
				write(w, http.StatusOK, page)
				return
			}
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			rows, err := s.AlertRecords.ListDiagnosticAlertEvents(id, limit)
			if err != nil {
				failPage(err)
				return
			}
			write(w, http.StatusOK, rows)
			return
		}
		if len(parts) != 2 || r.Method != http.MethodGet {
			method(w)
			return
		}
		state := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("state")))
		if state != "" && state != "pending" && state != "firing" && state != "resolved" {
			fail(w, 400, errors.New("invalid alert state filter"))
			return
		}
		if s.DiagnosticPages != nil && (r.URL.Query().Has("page") || r.URL.Query().Has("page_size") || r.URL.Query().Has("sort") || r.URL.Query().Has("q")) {
			q, ok := parsePage()
			if !ok {
				return
			}
			if state != "" {
				q.Filters = append(q.Filters, datagrid.Filter{Field: "state", Operator: "eq", Value: state})
			}
			page, err := s.DiagnosticPages.ListDiagnosticAlertsPage(id, q)
			if err != nil {
				failPage(err)
				return
			}
			write(w, http.StatusOK, page)
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		rows, err := s.AlertRecords.ListDiagnosticAlerts(id, state, limit)
		if err != nil {
			failPage(err)
			return
		}
		write(w, http.StatusOK, rows)
	case "diagnostics":
		if len(parts) == 3 && parts[2] == "schedule" {
			if s.ScheduleRecords == nil {
				fail(w, http.StatusServiceUnavailable, errors.New("diagnostic schedule persistence unavailable"))
				return
			}
			switch r.Method {
			case http.MethodGet:
				config, err := s.ScheduleRecords.GetDiagnosticScheduleConfig(id)
				if err != nil {
					failPage(err)
					return
				}
				write(w, 200, config)
			case http.MethodPut:
				var input diagnosticScheduleRequest
				if err := decode(r, &input); err != nil {
					fail(w, 400, err)
					return
				}
				config := input.domain(id)
				saved, err := s.ScheduleRecords.SaveDiagnosticScheduleConfig(config)
				if err != nil {
					fail(w, 400, err)
					return
				}
				write(w, 200, saved)
				if !saved.Enabled && s.Diagnostics != nil {
					s.Diagnostics.StopCluster(id)
				}
			default:
				method(w)
			}
			return
		}
		if len(parts) == 3 && parts[2] == "knowledge-base" {
			if r.Method != http.MethodGet {
				method(w)
				return
			}
			rows, err := s.Inspections.DiagnosticKnowledgeBase(id)
			if err != nil {
				failPage(err)
				return
			}
			write(w, http.StatusOK, rows)
			return
		}
		if len(parts) == 4 && parts[2] == "root-causes" && parts[3] == "reviews" {
			switch r.Method {
			case http.MethodGet:
				if s.DiagnosticPages != nil && (r.URL.Query().Has("page") || r.URL.Query().Has("page_size") || r.URL.Query().Has("sort") || r.URL.Query().Has("q")) {
					q, ok := parsePage()
					if !ok {
						return
					}
					page, err := s.DiagnosticPages.ListDiagnosticRootCauseReviewsPage(id, q)
					if err != nil {
						failPage(err)
						return
					}
					write(w, http.StatusOK, page)
					return
				}
				rows, err := s.Inspections.DiagnosticRootCauseReviews(id)
				if err != nil {
					failPage(err)
					return
				}
				write(w, http.StatusOK, rows)
			case http.MethodPost:
				var input diagnosticRootCauseReviewRequest
				if err := decode(r, &input); err != nil {
					fail(w, 400, err)
					return
				}
				saved, err := s.Inspections.RecordDiagnosticRootCauseReview(id, input.domain())
				if err != nil {
					fail(w, 400, err)
					return
				}
				write(w, http.StatusCreated, saved)
			default:
				method(w)
			}
			return
		}
		if len(parts) == 3 && parts[2] == "interventions" {
			switch r.Method {
			case http.MethodGet:
				if s.DiagnosticPages != nil && (r.URL.Query().Has("page") || r.URL.Query().Has("page_size") || r.URL.Query().Has("sort") || r.URL.Query().Has("q")) {
					q, ok := parsePage()
					if !ok {
						return
					}
					if root := strings.TrimSpace(r.URL.Query().Get("root_cause_id")); root != "" {
						q.Filters = append(q.Filters, datagrid.Filter{Field: "root_cause_id", Operator: "eq", Value: root})
					}
					page, err := s.DiagnosticPages.ListDiagnosticInterventionsPage(id, q)
					if err != nil {
						failPage(err)
						return
					}
					write(w, 200, page)
					return
				}
				rows, err := s.Inspections.DiagnosticInterventions(id, r.URL.Query().Get("root_cause_id"))
				if err != nil {
					failPage(err)
					return
				}
				write(w, 200, rows)
				return
			case http.MethodPost:
				var input diagnosticInterventionRequest
				if err := decode(r, &input); err != nil {
					fail(w, 400, err)
					return
				}
				saved, err := s.Inspections.RecordDiagnosticIntervention(id, input.domain())
				if err != nil {
					fail(w, 400, err)
					return
				}
				write(w, http.StatusCreated, saved)
				return
			default:
				method(w)
				return
			}
		}
		if len(parts) == 4 && parts[2] == "rules" && parts[3] == "catalog" {
			if r.Method != http.MethodGet {
				method(w)
				return
			}
			write(w, http.StatusOK, s.Inspections.DiagnosticRuleCatalog())
			return
		}
		if len(parts) == 3 && parts[2] == "history" {
			switch r.Method {
			case http.MethodGet:
				if s.DiagnosticPages != nil && (r.URL.Query().Has("page") || r.URL.Query().Has("page_size") || r.URL.Query().Has("sort") || r.URL.Query().Has("q")) {
					q, ok := parsePage()
					if !ok {
						return
					}
					page, err := s.DiagnosticPages.ListDiagnosticRunsPage(id, q)
					if err != nil {
						failPage(err)
						return
					}
					write(w, 200, page)
					return
				}
				limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
				rows, err := s.Inspections.DiagnosticHistory(id, limit)
				if err != nil {
					failPage(err)
					return
				}
				write(w, 200, rows)
			case http.MethodDelete:
				if err := s.Inspections.ClearDiagnosticHistory(id); err != nil {
					failPage(err)
					return
				}
				write(w, http.StatusOK, map[string]bool{"cleared": true})
			default:
				method(w)
			}
			return
		}
		if len(parts) == 4 && parts[2] == "history" {
			if r.Method != http.MethodGet {
				method(w)
				return
			}
			runID, err := strconv.ParseInt(parts[3], 10, 64)
			if err != nil || runID <= 0 {
				fail(w, 400, errors.New("invalid diagnostic run id"))
				return
			}
			run, err := s.Inspections.DiagnosticRun(id, runID)
			if err != nil {
				fail(w, 404, err)
				return
			}
			write(w, 200, run)
			return
		}
		if len(parts) == 3 && parts[2] == "rules" {
			if r.Method == http.MethodGet {
				config, err := s.Inspections.DiagnosticRules(id)
				if err != nil {
					failPage(err)
					return
				}
				write(w, 200, config)
				return
			}
			if r.Method == http.MethodPut {
				var input diagnosticRuleConfigRequest
				if err := decode(r, &input); err != nil {
					fail(w, 400, err)
					return
				}
				saved, err := s.Inspections.SaveDiagnosticRules(id, input.domain())
				if err != nil {
					fail(w, 400, err)
					return
				}
				write(w, 200, saved)
				return
			}
			method(w)
			return
		}
		if len(parts) != 2 || r.Method != http.MethodGet {
			method(w)
			return
		}
		report, e := s.Inspections.RunDiagnostics(ctx, id)
		if e != nil {
			fail(w, 502, e)
			return
		}
		write(w, 200, report)
	case "inspections":
		if r.Method == http.MethodGet {
			query, parseErr := datagrid.Parse(r.URL.Query())
			if parseErr != nil {
				fail(w, 400, parseErr)
				return
			}
			v, e := s.Inspections.ListPage(id, query)
			if e != nil {
				fail(w, 500, e)
				return
			}
			write(w, 200, v)
			return
		}
		if r.Method != http.MethodPost {
			method(w)
			return
		}
		result, e := s.Inspections.Run(ctx, id)
		if e != nil {
			fail(w, 502, e)
			return
		}
		write(w, 200, result)
	default:
		fail(w, 404, errors.New("not found"))
	}
}

func (s *Server) webhookSettings(w http.ResponseWriter, r *http.Request) {
	if s.Notifications == nil {
		fail(w, http.StatusServiceUnavailable, errors.New("notification service unavailable"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		configured, err := s.Notifications.Configured()
		if err != nil {
			fail(w, 500, err)
			return
		}
		write(w, http.StatusOK, map[string]bool{"configured": configured})
	case http.MethodPut:
		var input struct {
			URL string `json:"url"`
		}
		if err := decode(r, &input); err != nil {
			fail(w, 400, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		if err := s.Notifications.Configure(ctx, input.URL); err != nil {
			fail(w, 400, err)
			return
		}
		configured, _ := s.Notifications.Configured()
		write(w, http.StatusOK, map[string]bool{"configured": configured})
	case http.MethodPost:
		if r.URL.Path != "/api/notifications/webhook/test" {
			method(w)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		if err := s.Notifications.Test(ctx); err != nil {
			fail(w, http.StatusBadGateway, err)
			return
		}
		write(w, http.StatusOK, map[string]bool{"sent": true})
	default:
		method(w)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

func safeProxyDisplayURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "Configured proxy"
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	if s.Settings == nil {
		fail(w, http.StatusServiceUnavailable, errors.New("settings storage unavailable"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		proxyURL, err := s.Settings.GetAppSetting("proxy_url")
		if err != nil {
			fail(w, 500, err)
			return
		}
		// Return only the endpoint identity; userinfo, query and fragment may contain secrets.
		write(w, 200, map[string]any{"proxy_configured": proxyURL != "", "proxy_display_url": safeProxyDisplayURL(proxyURL)})
	case http.MethodPut:
		var input struct {
			ProxyURL string `json:"proxy_url"`
		}
		if err := decode(r, &input); err != nil {
			fail(w, 400, err)
			return
		}
		if err := platformhttp.SetGlobalProxy(input.ProxyURL); err != nil {
			fail(w, 400, err)
			return
		}
		if err := s.Settings.SaveAppSetting("proxy_url", input.ProxyURL); err != nil {
			fail(w, 500, err)
			return
		}
		write(w, 200, map[string]any{"proxy_configured": input.ProxyURL != "", "proxy_display_url": safeProxyDisplayURL(input.ProxyURL)})
	default:
		method(w)
	}
}
