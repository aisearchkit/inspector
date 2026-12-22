package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/aisearchkit/inspector/internal/application/devtools"
	"github.com/aisearchkit/inspector/internal/infrastructure/persistence/sqlite"
)

func TestValidateDevtoolsRequestPolicy(t *testing.T) {
	cases := []struct {
		name string
		in   devtoolsRequest
		ok   bool
	}{
		{"health GET", devtoolsRequest{Method: "GET", Path: "/_cluster/health"}, true},
		{"allocation explain GET", devtoolsRequest{Method: "GET", Path: "/_cluster/allocation/explain"}, true},
		{"search POST", devtoolsRequest{Method: "POST", Path: "/logs-*/_search", Body: `{"query":{"match_all":{}}}`}, true},
		{"count POST", devtoolsRequest{Method: "POST", Path: "/logs/_count", Body: `{}`}, true},
		{"delete index", devtoolsRequest{Method: "DELETE", Path: "/logs"}, false},
		{"delete by query", devtoolsRequest{Method: "POST", Path: "/logs/_delete_by_query", Body: `{}`}, false},
		{"bulk", devtoolsRequest{Method: "POST", Path: "/_bulk", Body: `{}`}, false},
		{"cluster settings mutation", devtoolsRequest{Method: "PUT", Path: "/_cluster/settings"}, false},
		{"absolute URL", devtoolsRequest{Method: "GET", Path: "http://evil.example/"}, false},
		{"invalid JSON", devtoolsRequest{Method: "POST", Path: "/logs/_search", Body: `{broken`}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := devtools.ValidateDevToolsPath(tc.in.Path)
			if err == nil && !devtools.IsDevToolsMutation(tc.in.Method, tc.in.Path) {
				err = devtools.ValidateReadOnlyDevToolsRequest(devtools.DevToolsRequest{Method: tc.in.Method, Path: tc.in.Path, Body: tc.in.Body})
			}
			if err == nil && devtools.IsDevToolsMutation(tc.in.Method, tc.in.Path) {
				err = errors.New("operation mode required")
			}
			if (err == nil) != tc.ok {
				t.Fatalf("valid=%v err=%v", tc.ok, err)
			}
		})
	}
}
func TestDevtoolsExecutesAndPersistsHistory(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/logs/_search" {
			t.Errorf("unexpected upstream request: %s %s", r.Method, r.URL)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hits":{"total":{"value":0}}}`))
	}))
	defer upstream.Close()
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "devtools.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c, err := st.SaveCluster(sqlite.Cluster{Name: "test", Endpoint: upstream.URL, AuthType: "none"})
	if err != nil {
		t.Fatal(err)
	}
	srv := New(st, st, st)
	payload, _ := json.Marshal(devtoolsRequest{Method: "POST", Path: "/logs/_search", Body: `{"query":{"match_all":{}}}`})
	req := httptest.NewRequest("POST", "/api/clusters/"+itoa(c.ID)+"/devtools", strings.NewReader(string(payload)))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	history, err := st.ListDevtoolsHistory(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].Path != "/logs/_search" || history[0].StatusCode != 200 {
		t.Fatalf("unexpected history: %+v", history)
	}
}
func itoa(v int64) string { return strconv.FormatInt(v, 10) }

func TestMutatingDevtoolsRequiresModeAndPerRequestConfirmation(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PUT" || r.URL.Path != "/logs/_settings" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"acknowledged":true}`))
	}))
	defer upstream.Close()
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "audit.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c, err := st.SaveCluster(sqlite.Cluster{Name: "test", Endpoint: upstream.URL, AuthType: "none"})
	if err != nil {
		t.Fatal(err)
	}
	srv := New(st, st, st)
	base := "/api/clusters/" + itoa(c.ID) + "/devtools"
	call := func(path string, body string) int {
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec.Code
	}
	payloadBytes, _ := json.Marshal(devtoolsRequest{Method: "PUT", Path: "/logs/_settings", Body: `{"index":{"number_of_replicas":0}}`, Confirmed: true})
	payload := string(payloadBytes)
	if got := call(base, payload); got != 403 {
		t.Fatalf("without operation mode got HTTP %d", got)
	}
	if got := call(base+"/mode", `{"confirm":true}`); got != 200 {
		t.Fatalf("enable mode got HTTP %d", got)
	}
	if got := call(base, strings.Replace(payload, `"confirmed":true`, `"confirmed":false`, 1)); got != 403 {
		t.Fatalf("without per-request confirmation got HTTP %d", got)
	}
	if got := call(base, payload); got != 200 {
		t.Fatalf("confirmed mutation got HTTP %d", got)
	}
	rows, err := st.ListOperationAudit(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("want three audit records, got %+v", rows)
	}
	if rows[0].Outcome != "success" || !rows[0].Confirmed || rows[1].Outcome != "blocked" || rows[2].Outcome != "blocked" {
		t.Fatalf("unexpected audit trail: %+v", rows)
	}
}

func TestDevtoolsHistoryEndpointReturnsDatabasePage(t *testing.T) {
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "devtools-page.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c, err := st.SaveCluster(sqlite.Cluster{Name: "test", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 7; i++ {
		if _, err = st.SaveDevtoolsEntry(sqlite.DevtoolsEntry{ClusterID: c.ID, Method: "GET", Path: "/page/" + strconv.Itoa(i), DurationMS: int64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	srv := New(st, st, st)
	req := httptest.NewRequest(http.MethodGet, "/api/clusters/"+itoa(c.ID)+"/devtools/history?page=2&page_size=2&sort=duration_ms&order=desc", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var page struct {
		Items    []sqlite.DevtoolsEntry `json:"items"`
		Total    int                    `json:"total"`
		Page     int                    `json:"page"`
		PageSize int                    `json:"page_size"`
	}
	if err = json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 7 || page.Page != 2 || page.PageSize != 2 || len(page.Items) != 2 || page.Items[0].DurationMS != 4 {
		t.Fatalf("unexpected server page: %+v", page)
	}
}
