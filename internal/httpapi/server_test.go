package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
	"github.com/aisearchkit/inspector/internal/infrastructure/metrics/embedded"
	"github.com/aisearchkit/inspector/internal/infrastructure/persistence/sqlite"
	platformhttp "github.com/aisearchkit/inspector/internal/platform/httpclient"
)

func TestHealthAndClusterList(t *testing.T) {
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := New(st, st, st)
	for _, path := range []string{"/api/health", "/api/clusters"} {
		r := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s: status %d body %s", path, w.Code, w.Body.String())
		}
	}
}

func TestCreateClusterRejectsInvalidEndpointAsBadRequest(t *testing.T) {
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "cluster-invalid-endpoint.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	payload := `{"name":"invalid","endpoint":"not-a-url","engine":"auto"}`
	req := httptest.NewRequest(http.MethodPost, "/api/clusters", strings.NewReader(payload))
	res := httptest.NewRecorder()
	New(st, st, st).Handler().ServeHTTP(res, req)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid endpoint, got %d: %s", res.Code, res.Body.String())
	}
}

func TestCreateClusterDecodesAndUsesBasicAuthWithoutLeakingCredentials(t *testing.T) {
	const username, password = "operator", "test-password-123"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, gotPassword, ok := r.BasicAuth()
		if !ok || gotUser != username || gotPassword != password {
			t.Errorf("Basic Auth not forwarded correctly: authenticated=%v username=%q", ok, gotUser)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"cluster_name":"secured","version":{"number":"8.15.0"}}`))
	}))
	defer upstream.Close()
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "cluster-basic-auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	payload := fmt.Sprintf(`{"name":"secured","endpoint":%q,"engine":"auto","auth_type":"basic","username":%q,"password":%q}`, upstream.URL, username, password)
	req := httptest.NewRequest(http.MethodPost, "/api/clusters", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	New(st, st, st).Handler().ServeHTTP(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", res.Code, res.Body.String())
	}
	if strings.Contains(res.Body.String(), username) || strings.Contains(res.Body.String(), password) {
		t.Fatalf("credentials leaked: %s", res.Body.String())
	}
	clusters, err := st.ListClusters()
	if err != nil {
		t.Fatal(err)
	}
	if len(clusters) != 1 || clusters[0].Username != username || clusters[0].Password != password {
		t.Fatalf("credentials were not persisted: %+v", clusters)
	}
}

func TestTestClusterDecodesAPIKeyWithoutLeakingIt(t *testing.T) {
	const apiKey = "test-api-key-value"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "ApiKey "+apiKey {
			t.Errorf("unexpected API key header: %q", got)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"cluster_name":"secured","version":{"number":"8.15.0"}}`))
	}))
	defer upstream.Close()
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "cluster-api-key.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	payload := fmt.Sprintf(`{"name":"secured","endpoint":%q,"engine":"auto","auth_type":"api_key","api_key":%q}`, upstream.URL, apiKey)
	req := httptest.NewRequest(http.MethodPost, "/api/clusters/test", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	New(st, st, st).Handler().ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", res.Code, res.Body.String())
	}
	if strings.Contains(res.Body.String(), apiKey) {
		t.Fatalf("API key leaked: %s", res.Body.String())
	}
}

func TestCreateClusterReturnsBadGatewayForUpstreamFailure(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream request failed", http.StatusBadGateway)
	}))
	defer upstream.Close()
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "cluster-upstream-error.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	payload := fmt.Sprintf(`{"name":"broken","endpoint":%q,"engine":"auto"}`, upstream.URL)
	req := httptest.NewRequest(http.MethodPost, "/api/clusters", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	New(st, st, st).Handler().ServeHTTP(res, req)
	if res.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 for upstream failure, got %d: %s", res.Code, res.Body.String())
	}
	if !strings.Contains(res.Body.String(), "cluster returned 502") {
		t.Fatalf("expected upstream detail in response: %s", res.Body.String())
	}
	clusters, err := st.ListClusters()
	if err != nil {
		t.Fatal(err)
	}
	if len(clusters) != 0 {
		t.Fatalf("failed connection must not be persisted: %+v", clusters)
	}
}

func TestDiagnosticsRoute(t *testing.T) {
	upstreamMux := http.NewServeMux()
	upstreamMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"cluster_name":"test","version":{"number":"8.15.0"}}`))
	})
	upstreamMux.HandleFunc("/_cluster/health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"green","number_of_nodes":1,"number_of_data_nodes":1,"active_shards":1,"unassigned_shards":0}`))
	})
	upstreamMux.HandleFunc("/_cluster/stats", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"indices":{"count":0,"docs":{"count":0},"store":{"size_in_bytes":0}}}`))
	})
	nodeStats := `{"nodes":{"node-1":{"name":"node-1","roles":["data"],"jvm":{"mem":{"heap_used_percent":30}},"os":{"cpu":{"percent":5}},"fs":{"total":{"total_in_bytes":1000,"available_in_bytes":800}},"thread_pool":{"write":{"queue":0,"active":1,"rejected":0}}}}}`
	upstreamMux.HandleFunc("/_nodes/stats/jvm,fs,process,thread_pool", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(nodeStats)) })
	upstreamMux.HandleFunc("/_nodes/stats/jvm,os,fs,thread_pool", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(nodeStats)) })
	upstreamMux.HandleFunc("/_cat/indices", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	upstreamMux.HandleFunc("/*/_mapping", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) })
	upstreamMux.HandleFunc("/_cat/shards", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	upstreamMux.HandleFunc("/_cat/recovery", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	upstreamMux.HandleFunc("/_cluster/settings", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) })
	upstream := httptest.NewServer(upstreamMux)
	defer upstream.Close()

	st, err := sqlite.Open(filepath.Join(t.TempDir(), "diagnostics-route.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cluster, err := st.SaveCluster(domain.Cluster{Name: "test", Endpoint: upstream.URL})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest("GET", fmt.Sprintf("/api/clusters/%d/diagnostics", cluster.ID), nil)
	res := httptest.NewRecorder()
	New(st, st, st).Handler().ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("diagnostics route returned %d: %s", res.Code, res.Body.String())
	}
	if !strings.Contains(res.Body.String(), `"cluster_id"`) || !strings.Contains(res.Body.String(), `"findings"`) {
		t.Fatalf("unexpected diagnostics response: %s", res.Body.String())
	}
}

func TestDiagnosticsHistoryAndRuleConfigRoutes(t *testing.T) {
	upstreamMux := http.NewServeMux()
	upstreamMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"cluster_name":"test","version":{"number":"8.15.0"}}`))
	})
	upstreamMux.HandleFunc("/_cluster/health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"green","number_of_nodes":1,"number_of_data_nodes":1,"active_shards":1,"unassigned_shards":0}`))
	})
	upstreamMux.HandleFunc("/_cluster/stats", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"indices":{"count":0,"docs":{"count":0},"store":{"size_in_bytes":0}}}`))
	})
	nodeStats := `{"nodes":{"node-1":{"name":"node-1","roles":["data"],"jvm":{"mem":{"heap_used_percent":30}},"os":{"cpu":{"percent":5}},"fs":{"total":{"total_in_bytes":1000,"available_in_bytes":800}},"thread_pool":{"write":{"queue":0,"active":1,"rejected":0}}}}}`
	upstreamMux.HandleFunc("/_nodes/stats/jvm,fs,process,thread_pool", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(nodeStats)) })
	upstreamMux.HandleFunc("/_nodes/stats/jvm,os,fs,thread_pool", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(nodeStats)) })
	upstreamMux.HandleFunc("/_cat/indices", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	upstreamMux.HandleFunc("/*/_mapping", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) })
	upstreamMux.HandleFunc("/_cat/shards", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	upstreamMux.HandleFunc("/_cat/recovery", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	upstreamMux.HandleFunc("/_cluster/settings", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) })
	upstream := httptest.NewServer(upstreamMux)
	defer upstream.Close()
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "diagnostics-history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cluster, err := st.SaveCluster(domain.Cluster{Name: "test", Endpoint: upstream.URL})
	if err != nil {
		t.Fatal(err)
	}
	srv := New(st, st, st)
	request := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, fmt.Sprintf("/api/clusters/%d%s", cluster.ID, path), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		srv.Handler().ServeHTTP(res, req)
		return res
	}
	if res := request(http.MethodGet, "/diagnostics", ""); res.Code != 200 {
		t.Fatalf("run diagnostics: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodGet, "/diagnostics/history", ""); res.Code != 200 || !strings.Contains(res.Body.String(), `"finding_count"`) {
		t.Fatalf("history: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodGet, "/diagnostics/history?page=1&page_size=10&sort=generated_at&order=desc", ""); res.Code != 200 || !strings.Contains(res.Body.String(), `"items"`) || !strings.Contains(res.Body.String(), `"snapshot"`) {
		t.Fatalf("paged diagnostic history: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodGet, "/diagnostics/history?page=1&page_size=10&sort=not_allowed", ""); res.Code != http.StatusBadRequest {
		t.Fatalf("unsafe diagnostic sort accepted: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodGet, "/diagnostics/history/1", ""); res.Code != 200 || !strings.Contains(res.Body.String(), `"report"`) {
		t.Fatalf("history detail: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodGet, "/diagnostics/rules/catalog", ""); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"warning_percent"`) || !strings.Contains(res.Body.String(), `"INDEX_DELETED_DOCS_HIGH"`) || !strings.Contains(res.Body.String(), `"schema_version":1`) {
		t.Fatalf("rule catalog: %d %s", res.Code, res.Body.String())
	}
	payload := `{"rules":{"JVM_HEAP_PRESSURE":{"enabled":false,"thresholds":{"warning_percent":75,"critical_percent":88}}}}`
	if res := request(http.MethodPut, "/diagnostics/rules", payload); res.Code != 200 {
		t.Fatalf("save rules: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodGet, "/diagnostics/rules", ""); res.Code != 200 || !strings.Contains(res.Body.String(), `"critical_percent":88`) {
		t.Fatalf("get rules: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodPut, "/diagnostics/rules", `{"rules":{"JVM_HEAP_PRESSURE":{"enabled":true,"thresholds":{"warning_percent":95}}}}`); res.Code != http.StatusBadRequest {
		t.Fatalf("invalid JVM threshold should be rejected, got %d: %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodPut, "/diagnostics/rules", `{"rules":{"JVM_HEAP_PRESSURE":{"enabled":true,"thresholds":{"unknown_threshold":75}}}}`); res.Code != http.StatusBadRequest {
		t.Fatalf("unknown threshold should be rejected, got %d: %s", res.Code, res.Body.String())
	}
	roots := make([]domain.DiagnosticRootCause, 0, 10)
	for i := 0; i < 10; i++ {
		rootID := "root-cause:node:jvm-heap-pressure"
		if i > 0 {
			rootID = fmt.Sprintf("root-cause:node:jvm-heap-pressure:%d", i)
		}
		roots = append(roots, domain.DiagnosticRootCause{ID: rootID, Kind: "observed_condition", Title: "JVM heap pressure", Confidence: 0.8})
	}
	rootRaw, _ := json.Marshal(domain.DiagnosticReport{ClusterID: cluster.ID, GeneratedAt: time.Now().UTC(), RootCauses: roots})
	if _, err := st.SaveDiagnosticRun(domain.DiagnosticRun{ClusterID: cluster.ID, GeneratedAt: time.Now().UTC(), Report: rootRaw}); err != nil {
		t.Fatal(err)
	}
	occurred := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339Nano)
	interventionPayload := fmt.Sprintf(`{"root_cause_id":"root-cause:node:jvm-heap-pressure","occurred_at":%q,"title":"Reduce query concurrency","action":"Reduced client concurrency"}`, occurred)
	if res := request(http.MethodPost, "/diagnostics/interventions", interventionPayload); res.Code != http.StatusCreated {
		t.Fatalf("record intervention: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodGet, "/diagnostics/interventions?root_cause_id=root-cause%3Anode%3Ajvm-heap-pressure", ""); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "Reduce query concurrency") {
		t.Fatalf("list interventions: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodPost, "/diagnostics/root-causes/reviews", `{"root_cause_id":"root-cause:node:jvm-heap-pressure","outcome":"confirmed","notes":"Validated with a controlled change"}`); res.Code != http.StatusCreated || !strings.Contains(res.Body.String(), `"predicted_confidence":0.8`) {
		t.Fatalf("record root cause review: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodGet, "/diagnostics/root-causes/reviews", ""); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "Validated with a controlled change") {
		t.Fatalf("list root cause reviews: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodGet, "/diagnostics/root-causes/reviews?page=1&page_size=10&sort=reviewed_at&order=desc", ""); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"items"`) || !strings.Contains(res.Body.String(), `"snapshot"`) {
		t.Fatalf("paged root cause reviews: %d %s", res.Code, res.Body.String())
	}
	for i := 1; i < 10; i++ {
		rootID := fmt.Sprintf("root-cause:node:jvm-heap-pressure:%d", i)
		payload := fmt.Sprintf(`{"root_cause_id":%q,"outcome":"confirmed"}`, rootID)
		if res := request(http.MethodPost, "/diagnostics/root-causes/reviews", payload); res.Code != http.StatusCreated {
			t.Fatalf("append review %d: %d %s", i, res.Code, res.Body.String())
		}
	}
	if res := request(http.MethodGet, "/diagnostics/knowledge-base", ""); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "observed_condition") {
		t.Fatalf("root cause knowledge base: %d %s", res.Code, res.Body.String())
	}
	globalReq := httptest.NewRequest(http.MethodGet, "/api/diagnostics/knowledge-base", nil)
	globalRes := httptest.NewRecorder()
	srv.Handler().ServeHTTP(globalRes, globalReq)
	if globalRes.Code != http.StatusOK || !strings.Contains(globalRes.Body.String(), `"calibration_status":"measurable"`) {
		t.Fatalf("global root cause knowledge base: %d %s", globalRes.Code, globalRes.Body.String())
	}
	if res := request(http.MethodDelete, "/diagnostics/history", ""); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"cleared":true`) {
		t.Fatalf("clear diagnostic history: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodGet, "/diagnostics/history", ""); res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != "[]" {
		t.Fatalf("diagnostic history should be empty after clear: %d %s", res.Code, res.Body.String())
	}
}

func TestPerformanceCollectionAPIAndDiagnosticsCorrelation(t *testing.T) {
	upstreamMux := http.NewServeMux()
	upstreamMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"cluster_name":"perf","version":{"number":"8.15.0"}}`))
	})
	upstreamMux.HandleFunc("/_nodes/stats/jvm,fs,process,thread_pool", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"nodes":{"n1":{"name":"hot-node","jvm":{"mem":{"heap_used_percent":95}},"fs":{"total":{"total_in_bytes":2000,"available_in_bytes":1000}},"thread_pool":{"write":{"queue":120,"active":8,"rejected":500}}}}}`))
	})
	upstreamMux.HandleFunc("/_nodes/stats/os,jvm,thread_pool,fs,indices", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"nodes":{"n1":{"name":"hot-node","roles":["data"],"os":{"cpu":{"percent":96}},"jvm":{"mem":{"heap_used_percent":95,"heap_used_in_bytes":950,"heap_max_in_bytes":1000},"gc":{"collectors":{"young":{"collection_count":30,"collection_time_in_millis":50000}}}},"thread_pool":{"write":{"queue":120,"active":8,"rejected":500}},"fs":{"total":{"available_in_bytes":1000},"io_stats":{"total":{"read_operations":10,"read_kilobytes":20,"write_operations":5,"write_kilobytes":8}}}}}}`))
	})
	upstreamMux.HandleFunc("/_nodes/stats/jvm,os,fs,thread_pool", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"nodes":{"n1":{"name":"hot-node","roles":["data"],"jvm":{"mem":{"heap_used_percent":95}},"os":{"cpu":{"percent":96}},"fs":{"total":{"total_in_bytes":2000,"available_in_bytes":1000}},"thread_pool":{"write":{"queue":120,"active":8,"rejected":500}}}}}`))
	})
	upstreamMux.HandleFunc("/_cluster/health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"green","number_of_nodes":1,"number_of_data_nodes":1,"active_shards":1,"unassigned_shards":0}`))
	})
	upstreamMux.HandleFunc("/_cluster/stats", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"indices":{"count":0,"docs":{"count":0},"store":{"size_in_bytes":0}}}`))
	})
	upstreamMux.HandleFunc("/_cat/indices", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	upstreamMux.HandleFunc("/*/_mapping", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) })
	upstreamMux.HandleFunc("/_cat/shards", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	upstreamMux.HandleFunc("/_cat/recovery", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	upstreamMux.HandleFunc("/_cluster/settings", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) })
	upstream := httptest.NewServer(upstreamMux)
	defer upstream.Close()
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "performance-api.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cluster, err := st.SaveCluster(domain.Cluster{Name: "perf", Endpoint: upstream.URL})
	if err != nil {
		t.Fatal(err)
	}
	metricsStore, err := embedded.Open(filepath.Join(t.TempDir(), "metrics"), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer metricsStore.Close()
	srv := New(st, st, st, metricsStore)
	request := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, fmt.Sprintf("/api/clusters/%d%s", cluster.ID, path), nil)
		res := httptest.NewRecorder()
		srv.Handler().ServeHTTP(res, req)
		return res
	}
	if res := request(http.MethodPost, "/performance/collect"); res.Code != http.StatusOK {
		t.Fatalf("collect: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodGet, "/performance?range=60m"); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "hot-node") || !strings.Contains(res.Body.String(), "PERFORMANCE_NODE_CPU_HIGH") || !strings.Contains(res.Body.String(), `"retention_minutes":60`) || !strings.Contains(res.Body.String(), `"hot_window_minutes":5`) {
		t.Fatalf("performance query: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodGet, "/diagnostics"); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "PERFORMANCE_NODE_CPU_HIGH") {
		t.Fatalf("diagnostics performance correlation: %d %s", res.Code, res.Body.String())
	}
}

func TestGlobalSettingsProxyPersistenceAndValidation(t *testing.T) {
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "settings.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := New(st, st, st)
	get := httptest.NewRecorder()
	srv.Handler().ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/api/settings", nil))
	if get.Code != http.StatusOK || !strings.Contains(get.Body.String(), `"proxy_configured":false`) {
		t.Fatalf("unexpected initial settings: %d %s", get.Code, get.Body.String())
	}
	put := httptest.NewRecorder()
	srv.Handler().ServeHTTP(put, httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(`{"proxy_url":"http://alice:secret@127.0.0.1:7890"}`)))
	if put.Code != http.StatusOK {
		t.Fatalf("save proxy: %d %s", put.Code, put.Body.String())
	}
	readBack := httptest.NewRecorder()
	srv.Handler().ServeHTTP(readBack, httptest.NewRequest(http.MethodGet, "/api/settings", nil))
	if strings.Contains(readBack.Body.String(), "secret") || strings.Contains(readBack.Body.String(), "alice") || !strings.Contains(readBack.Body.String(), `"proxy_display_url":"http://127.0.0.1:7890"`) {
		t.Fatalf("proxy credentials leaked through settings API: %s", readBack.Body.String())
	}
	saved, err := st.GetAppSetting("proxy_url")
	if err != nil || saved != "http://alice:secret@127.0.0.1:7890" {
		t.Fatalf("proxy not persisted: %q %v", saved, err)
	}
	invalid := httptest.NewRecorder()
	srv.Handler().ServeHTTP(invalid, httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(`{"proxy_url":"file:///tmp/proxy"}`)))
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid proxy accepted: %d %s", invalid.Code, invalid.Body.String())
	}
	if err := platformhttp.SetGlobalProxy(""); err != nil {
		t.Fatal(err)
	}
}

func TestExplorerSummaryAndServerPaginatedShardRoutes(t *testing.T) {
	var shardRequests int
	upstreamMux := http.NewServeMux()
	upstreamMux.HandleFunc("/_nodes/stats/jvm,os,fs,thread_pool", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"nodes":{}}`))
	})
	upstreamMux.HandleFunc("/_cat/shards", func(w http.ResponseWriter, _ *http.Request) {
		shardRequests++
		_, _ = w.Write([]byte(`[
			{"index":"logs-a","shard":"0","prirep":"p","state":"STARTED","docs":"100","store":"1000","node":"node-a"},
			{"index":"logs-a","shard":"1","prirep":"r","state":"STARTED","docs":"300","store":"3000","node":"node-b"},
			{"index":"logs-b","shard":"0","prirep":"p","state":"UNASSIGNED","docs":"0","store":"0","node":""}
		]`))
	})
	upstreamMux.HandleFunc("/_cat/recovery", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[]`)) })
	upstreamMux.HandleFunc("/_cluster/settings", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) })
	upstream := httptest.NewServer(upstreamMux)
	defer upstream.Close()

	st, err := sqlite.Open(filepath.Join(t.TempDir(), "explorer-pages.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cluster, err := st.SaveCluster(domain.Cluster{Name: "explorer-test", Endpoint: upstream.URL})
	if err != nil {
		t.Fatal(err)
	}
	srv := New(st, st, st)
	request := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/clusters/%d%s", cluster.ID, path), nil)
		res := httptest.NewRecorder()
		srv.Handler().ServeHTTP(res, req)
		return res
	}

	summary := request("/explorer/summary")
	if summary.Code != http.StatusOK || !strings.Contains(summary.Body.String(), `"shard_count":3`) || !strings.Contains(summary.Body.String(), `"unassigned_shards":1`) {
		t.Fatalf("explorer summary: %d %s", summary.Code, summary.Body.String())
	}
	for _, path := range []string{
		"/explorer/shards?filter.unknown.eq=x",
		"/explorer/shards?filter.index.gte=logs",
		"/explorer/shards?filter.docs.contains=1",
		"/explorer/shards?filter.docs.gt=not-a-number",
		"/explorer/shards?filter.state.exec=STARTED",
		"/explorer/shards?filter.index.in=v0,v1,v2,v3,v4,v5,v6,v7,v8,v9,v10,v11,v12,v13,v14,v15,v16,v17,v18,v19,v20",
	} {
		before := shardRequests
		res := request(path)
		if res.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d: %s", path, res.Code, res.Body.String())
		}
		if shardRequests != before {
			t.Errorf("invalid filter reached upstream: %s", path)
		}
	}
	if malformed := request("/explorer/shards?filter.index.eq.too=many"); malformed.Code != http.StatusBadRequest {
		t.Errorf("malformed expression expected 400, got %d: %s", malformed.Code, malformed.Body.String())
	}
	first := request("/explorer/shards?page=1&page_size=1&state=STARTED&q=logs&sort=docs&order=desc")
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), `"total":2`) || !strings.Contains(first.Body.String(), `"docs":"300"`) {
		t.Fatalf("first shard page: %d %s", first.Code, first.Body.String())
	}
	second := request("/explorer/shards?page=2&page_size=1&state=STARTED&q=logs&sort=docs&order=desc")
	if second.Code != http.StatusOK || !strings.Contains(second.Body.String(), `"docs":"100"`) {
		t.Fatalf("second shard page: %d %s", second.Code, second.Body.String())
	}
	if shardRequests != 1 {
		t.Fatalf("page requests should reuse one cached cluster snapshot; got %d shard collection requests", shardRequests)
	}
	refreshed := request("/explorer/summary?refresh=true")
	if refreshed.Code != http.StatusOK || shardRequests != 2 {
		t.Fatalf("explicit refresh should collect a new snapshot: status=%d shard requests=%d body=%s", refreshed.Code, shardRequests, refreshed.Body.String())
	}
}

func TestWebhookSettingsAndTestNotificationRoutes(t *testing.T) {
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "webhook-api.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := New(st, st, st)
	request := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		srv.Handler().ServeHTTP(res, req)
		return res
	}
	if res := request(http.MethodGet, "/api/notifications/webhook", ""); res.Code != 200 || !strings.Contains(res.Body.String(), `"configured":false`) {
		t.Fatalf("get webhook settings: %d %s", res.Code, res.Body.String())
	}
	t.Setenv("INSPECTOR_WEBHOOK_ENCRYPTION_KEY", "test-only-key")
	if res := request(http.MethodPut, "/api/notifications/webhook", `{"url":"https://127.0.0.1/hook"}`); res.Code != 400 {
		t.Fatalf("private webhook URL accepted: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodPut, "/api/notifications/webhook", `{"url":""}`); res.Code != 200 || !strings.Contains(res.Body.String(), `"configured":false`) {
		t.Fatalf("clear webhook: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodPost, "/api/notifications/webhook/test", ""); res.Code != http.StatusBadGateway || !strings.Contains(res.Body.String(), "webhook is not configured") {
		t.Fatalf("test webhook route: %d %s", res.Code, res.Body.String())
	}
}

func TestAlertAndNotificationHistoryRoutes(t *testing.T) {
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "alert-api.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cluster, err := st.SaveCluster(domain.Cluster{Name: "alert-api", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	finding := domain.DiagnosticFinding{ID: "node-a", Code: "NODE_HEAP_HIGH", Severity: domain.DiagnosticWarning, Title: "Heap high", Summary: "Heap usage high"}
	if _, err = st.ReconcileDiagnosticAlerts(cluster.ID, []domain.DiagnosticFinding{finding}, time.Now().UTC(), 1, "complete"); err != nil {
		t.Fatal(err)
	}
	srv := New(st, st, st)
	invalid := httptest.NewRecorder()
	invalidReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/clusters/%d/alerts?state=unknown", cluster.ID), nil)
	srv.Handler().ServeHTTP(invalid, invalidReq)
	if invalid.Code != 400 {
		t.Fatalf("invalid alert state filter accepted: %d %s", invalid.Code, invalid.Body.String())
	}
	for _, path := range []string{fmt.Sprintf("/api/clusters/%d/alerts", cluster.ID), fmt.Sprintf("/api/clusters/%d/alerts/events", cluster.ID), fmt.Sprintf("/api/clusters/%d/alerts/notifications", cluster.ID)} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		res := httptest.NewRecorder()
		srv.Handler().ServeHTTP(res, req)
		if res.Code != 200 {
			t.Fatalf("%s: %d %s", path, res.Code, res.Body.String())
		}
	}
	for _, path := range []string{fmt.Sprintf("/api/clusters/%d/alerts?page=1&page_size=10", cluster.ID), fmt.Sprintf("/api/clusters/%d/alerts/events?page=1&page_size=10", cluster.ID), fmt.Sprintf("/api/clusters/%d/alerts/notifications?page=1&page_size=10", cluster.ID)} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		res := httptest.NewRecorder()
		srv.Handler().ServeHTTP(res, req)
		if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"items"`) || !strings.Contains(res.Body.String(), `"total"`) {
			t.Fatalf("paged %s: %d %s", path, res.Code, res.Body.String())
		}
	}
}

func TestDiagnosticScheduleAPIIsOptInAndValidated(t *testing.T) {
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "schedule-api.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cluster, err := st.SaveCluster(domain.Cluster{Name: "schedule", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	srv := New(st, st, st)
	request := func(method, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, fmt.Sprintf("/api/clusters/%d/diagnostics/schedule", cluster.ID), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		srv.Handler().ServeHTTP(res, req)
		return res
	}
	if res := request(http.MethodGet, ""); res.Code != 200 || !strings.Contains(res.Body.String(), `"enabled":false`) {
		t.Fatalf("default schedule: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodPut, `{"enabled":true,"interval_seconds":30}`); res.Code != 400 {
		t.Fatalf("invalid schedule interval accepted: %d %s", res.Code, res.Body.String())
	}
	if res := request(http.MethodPut, `{"enabled":true,"interval_seconds":900}`); res.Code != 200 || !strings.Contains(res.Body.String(), `"enabled":true`) {
		t.Fatalf("enable schedule: %d %s", res.Code, res.Body.String())
	}
}

func TestRuntimeProfileEndpointDefaultsEnabledAndCanBeDisabled(t *testing.T) {
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "runtime-profile.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := New(st, st, st)
	request := httptest.NewRequest(http.MethodGet, "/api/runtime/profile", nil)
	response := httptest.NewRecorder()
	srv.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
	}
	var enabled struct {
		Enabled  bool           `json:"enabled"`
		Snapshot map[string]any `json:"snapshot"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &enabled); err != nil {
		t.Fatal(err)
	}
	if !enabled.Enabled || enabled.Snapshot["goroutines"] == nil || enabled.Snapshot["heap_alloc_bytes"] == nil {
		t.Fatalf("incomplete runtime profile response: %+v", enabled)
	}
	srv.ProfileEnabled = false
	response = httptest.NewRecorder()
	srv.Handler().ServeHTTP(response, request)
	var disabled struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &disabled); err != nil {
		t.Fatal(err)
	}
	if disabled.Enabled {
		t.Fatal("expected runtime profile disabled response")
	}
}

func TestNewWithDependenciesWiresFeaturePortsExplicitly(t *testing.T) {
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "explicit-dependencies.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	api := NewWithDependencies(Dependencies{
		Clusters: st, Inspections: st, Diagnostics: st,
		DiagnosticAlerts: st, DiagnosticSchedules: st,
		Notifications: st, Settings: st, DevTools: st,
	})
	if api.Clusters == nil || api.Inspections == nil || api.DevTools == nil {
		t.Fatal("required application services were not initialized")
	}
	if api.AlertRecords == nil || api.ScheduleRecords == nil || api.Diagnostics == nil || api.Notifications == nil || api.Settings == nil {
		t.Fatal("explicit optional feature ports were not wired")
	}
}

func TestInspectionHistoryEndpointReturnsDatabasePage(t *testing.T) {
	st, err := sqlite.Open(filepath.Join(t.TempDir(), "inspection-page.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cluster, err := st.SaveCluster(domain.Cluster{Name: "test", Endpoint: "http://127.0.0.1:9200"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 9; i++ {
		if _, err = st.SaveInspection(domain.Inspection{ClusterID: cluster.ID, Status: "completed", FindingCount: i, Findings: json.RawMessage(`[]`)}); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/clusters/%d/inspections?page=2&page_size=3&sort=finding_count&order=desc", cluster.ID), nil)
	rec := httptest.NewRecorder()
	New(st, st, st).Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var page struct {
		Items    []domain.Inspection `json:"items"`
		Total    int                 `json:"total"`
		Page     int                 `json:"page"`
		PageSize int                 `json:"page_size"`
	}
	if err = json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 9 || page.Page != 2 || page.PageSize != 3 || len(page.Items) != 3 || page.Items[0].FindingCount != 5 {
		t.Fatalf("unexpected inspection page: %+v", page)
	}
}
