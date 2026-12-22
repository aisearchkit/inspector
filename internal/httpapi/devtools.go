package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/aisearchkit/inspector/internal/application/devtools"
	"github.com/aisearchkit/inspector/internal/datagrid"
	"github.com/aisearchkit/inspector/internal/domain"
)

// devToolsApplication is the use-case port consumed by the HTTP adapter.
// Keeping the interface here allows the transport layer to be tested without
// constructing the concrete application service or its infrastructure.
type devToolsApplication interface {
	Mode(int64) devtools.OperationMode
	EnableMode(int64, bool) (devtools.OperationMode, error)
	DisableMode(int64)
	History(int64) ([]domain.DevtoolsEntry, error)
	Audit(int64) ([]domain.OperationAudit, error)
	HistoryPage(int64, datagrid.Query) (datagrid.Page[domain.DevtoolsEntry], error)
	AuditPage(int64, datagrid.Query) (datagrid.Page[domain.OperationAudit], error)
	Execute(context.Context, int64, devtools.DevToolsRequest) (devtools.DevToolsResult, error)
}

type devtoolsRequest struct {
	Method    string `json:"method"`
	Path      string `json:"path"`
	Body      string `json:"body"`
	Confirmed bool   `json:"confirmed"`
}

func (s *Server) devtools(w http.ResponseWriter, r *http.Request, clusterID int64, tail []string) {
	if len(tail) == 1 && tail[0] == "mode" {
		switch r.Method {
		case http.MethodGet:
			write(w, 200, s.DevTools.Mode(clusterID))
		case http.MethodDelete:
			s.DevTools.DisableMode(clusterID)
			write(w, 200, map[string]bool{"enabled": false})
		case http.MethodPost:
			var in struct {
				Confirm bool `json:"confirm"`
			}
			if err := decode(r, &in); err != nil {
				fail(w, 400, err)
				return
			}
			mode, err := s.DevTools.EnableMode(clusterID, in.Confirm)
			if err != nil {
				fail(w, 400, err)
				return
			}
			write(w, 200, mode)
		default:
			method(w)
		}
		return
	}
	if len(tail) == 1 && tail[0] == "audit" {
		if r.Method != http.MethodGet {
			method(w)
			return
		}
		query, err := datagrid.Parse(r.URL.Query())
		if err != nil {
			fail(w, 400, err)
			return
		}
		rows, err := s.DevTools.AuditPage(clusterID, query)
		if err != nil {
			fail(w, 500, err)
			return
		}
		write(w, 200, rows)
		return
	}
	if len(tail) == 1 && tail[0] == "history" {
		if r.Method != http.MethodGet {
			method(w)
			return
		}
		query, err := datagrid.Parse(r.URL.Query())
		if err != nil {
			fail(w, 400, err)
			return
		}
		rows, err := s.DevTools.HistoryPage(clusterID, query)
		if err != nil {
			fail(w, 500, err)
			return
		}
		write(w, 200, rows)
		return
	}
	if len(tail) != 0 {
		fail(w, 404, errors.New("not found"))
		return
	}
	if r.Method != http.MethodPost {
		method(w)
		return
	}
	var in devtoolsRequest
	if err := decode(r, &in); err != nil {
		fail(w, 400, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := s.DevTools.Execute(ctx, clusterID, devtools.DevToolsRequest{Method: in.Method, Path: in.Path, Body: in.Body, Confirmed: in.Confirmed})
	if err != nil {
		status := 502
		if errors.Is(err, devtools.ErrOperationBlocked) {
			status = 403
		}
		if errors.Is(err, devtools.ErrInvalidDevToolsRequest) {
			status = 400
		}
		if errors.Is(err, devtools.ErrClusterNotFound) {
			status = 404
		}
		fail(w, status, err)
		return
	}
	write(w, 200, result)
}
