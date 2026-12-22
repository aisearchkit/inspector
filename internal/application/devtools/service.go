package devtools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/aisearchkit/inspector/internal/datagrid"
	"github.com/aisearchkit/inspector/internal/domain"
	platformengine "github.com/aisearchkit/inspector/internal/platform/engine"
	"github.com/aisearchkit/inspector/internal/repository"
)

var ErrOperationBlocked = errors.New("operation blocked: enable operation mode and confirm this request")
var ErrInvalidDevToolsRequest = errors.New("invalid DevTools request")
var ErrClusterNotFound = errors.New("cluster not found")

type Service struct {
	clusters repository.ClusterRepository
	records  repository.DevToolsRepository
	mu       sync.Mutex
	modes    map[int64]time.Time
}
type DevToolsRequest struct {
	Method    string
	Path      string
	Body      string
	Confirmed bool
}
type DevToolsResult struct {
	Status     int   `json:"status"`
	DurationMS int64 `json:"duration_ms"`
	Body       any   `json:"body"`
}
type OperationMode struct {
	Enabled   bool      `json:"enabled"`
	ExpiresAt time.Time `json:"expires_at"`
}

func New(c repository.ClusterRepository, r repository.DevToolsRepository) *Service {
	return &Service{clusters: c, records: r, modes: map[int64]time.Time{}}
}
func (s *Service) Mode(id int64) OperationMode {
	s.mu.Lock()
	defer s.mu.Unlock()
	until, ok := s.modes[id]
	if ok && time.Now().After(until) {
		delete(s.modes, id)
		ok = false
	}
	return OperationMode{Enabled: ok, ExpiresAt: until}
}
func (s *Service) EnableMode(id int64, confirmed bool) (OperationMode, error) {
	if !confirmed {
		return OperationMode{}, errors.New("explicit confirmation is required to enable operation mode")
	}
	until := time.Now().Add(15 * time.Minute)
	s.mu.Lock()
	s.modes[id] = until
	s.mu.Unlock()
	return OperationMode{Enabled: true, ExpiresAt: until}, nil
}
func (s *Service) DisableMode(id int64) { s.mu.Lock(); delete(s.modes, id); s.mu.Unlock() }
func (s *Service) HistoryPage(id int64, q datagrid.Query) (datagrid.Page[domain.DevtoolsEntry], error) {
	return s.records.ListDevtoolsHistoryPage(id, q)
}
func (s *Service) AuditPage(id int64, q datagrid.Query) (datagrid.Page[domain.OperationAudit], error) {
	return s.records.ListOperationAuditPage(id, q)
}
func (s *Service) History(id int64) ([]domain.DevtoolsEntry, error) {
	return s.records.ListDevtoolsHistory(id)
}
func (s *Service) Audit(id int64) ([]domain.OperationAudit, error) {
	return s.records.ListOperationAudit(id)
}
func (s *Service) Execute(ctx context.Context, id int64, in DevToolsRequest) (DevToolsResult, error) {
	in.Method = strings.ToUpper(strings.TrimSpace(in.Method))
	in.Path = strings.TrimSpace(in.Path)
	if err := validatePath(in.Path); err != nil {
		return DevToolsResult{}, err
	}
	mutation := IsDevToolsMutation(in.Method, in.Path)
	if !mutation {
		if err := ValidateReadOnlyDevToolsRequest(in); err != nil {
			return DevToolsResult{}, err
		}
	} else {
		mode := s.Mode(id)
		if !mode.Enabled || !in.Confirmed {
			_, _ = s.records.SaveOperationAudit(domain.OperationAudit{ClusterID: id, Method: in.Method, Path: in.Path, Body: in.Body, Outcome: "blocked", Error: "operation mode disabled or per-request confirmation missing", Confirmed: in.Confirmed})
			return DevToolsResult{}, ErrOperationBlocked
		}
	}
	c, err := s.clusters.GetCluster(id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return DevToolsResult{}, fmt.Errorf("%w: %v", ErrClusterNotFound, err)
		}
		return DevToolsResult{}, err
	}
	client, err := platformengine.NewEngineAdapter(c)
	if err != nil {
		return DevToolsResult{}, err
	}
	if err := platformengine.RequireCapability(client.Capabilities(), "devtools"); err != nil {
		return DevToolsResult{}, err
	}
	status, body, duration, execErr := client.Execute(ctx, in.Method, in.Path, in.Body)
	entry := domain.DevtoolsEntry{ClusterID: id, Method: in.Method, Path: in.Path, Body: in.Body, StatusCode: status, DurationMS: duration.Milliseconds()}
	if _, e := s.records.SaveDevtoolsEntry(entry); e != nil {
		log.Printf("save devtools history: %v", e)
	}
	if mutation {
		outcome := "success"
		errText := ""
		if execErr != nil {
			outcome = "failed"
			errText = execErr.Error()
		} else if status < 200 || status >= 300 {
			outcome = "http_error"
		}
		if _, auditErr := s.records.SaveOperationAudit(domain.OperationAudit{ClusterID: id, Method: in.Method, Path: in.Path, Body: in.Body, StatusCode: status, DurationMS: duration.Milliseconds(), ResponseBody: string(body), Outcome: outcome, Error: errText, Confirmed: true}); auditErr != nil {
			log.Printf("save operation audit: %v", auditErr)
		}
	}
	if execErr != nil {
		return DevToolsResult{}, execErr
	}
	return DevToolsResult{Status: status, DurationMS: duration.Milliseconds(), Body: body}, nil
}
func validatePath(path string) error {
	u, err := url.ParseRequestURI(path)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || u.Fragment != "" || strings.Contains(u.Path, "..") || strings.Contains(u.Path, "\\") {
		return fmt.Errorf("%w: enter a valid cluster-relative API path", ErrInvalidDevToolsRequest)
	}
	return nil
}
func isReadOnlyPost(path string) bool {
	p := strings.ToLower(path)
	for _, suffix := range []string{"/_search", "/_count", "/_msearch", "/_field_caps", "/_validate/query", "/_analyze", "/_terms_enum", "/_rank_eval", "/_search_shards", "/_cluster/allocation/explain"} {
		if strings.HasSuffix(p, suffix) {
			return true
		}
	}
	return false
}

func IsDevToolsMutation(method, path string) bool {
	method = strings.ToUpper(strings.TrimSpace(method))
	return method != "GET" && !(method == "POST" && isReadOnlyPost(path))
}
func ValidateDevToolsPath(path string) error { return validatePath(path) }
func ValidateReadOnlyDevToolsRequest(in DevToolsRequest) error {
	if IsDevToolsMutation(in.Method, in.Path) {
		return fmt.Errorf("%w: request is not in the read-only API allowlist; enable operation mode to execute changes", ErrInvalidDevToolsRequest)
	}
	if in.Body != "" {
		var value any
		if err := json.Unmarshal([]byte(in.Body), &value); err != nil {
			return fmt.Errorf("%w: request body must be valid JSON: %v", ErrInvalidDevToolsRequest, err)
		}
	}
	return nil
}
