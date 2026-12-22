package compat

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/aisearchkit/inspector/internal/domain"
)

func TestOverviewAndNodes(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"cluster_name": "test", "version": map[string]any{"number": "8.15.0"}, "tagline": "You Know, for Search"})
	})
	mux.HandleFunc("/_cluster/health", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "yellow", "number_of_nodes": 2, "number_of_data_nodes": 2, "active_shards": 12, "relocating_shards": 1, "initializing_shards": 0, "unassigned_shards": 2})
	})
	mux.HandleFunc("/_cluster/stats", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"indices": map[string]any{"count": 3, "docs": map[string]any{"count": 1000}, "store": map[string]any{"size_in_bytes": 4096}}})
	})
	nodeStats := map[string]any{"nodes": map[string]any{"n1": map[string]any{"name": "node-1", "roles": []any{"data_hot", "master"}, "jvm": map[string]any{"uptime_in_millis": 86400000, "mem": map[string]any{"heap_used_percent": 85}}, "os": map[string]any{"cpu": map[string]any{"percent": 23}}, "fs": map[string]any{"total": map[string]any{"total_in_bytes": 1000, "available_in_bytes": 250}}, "thread_pool": map[string]any{"write": map[string]any{"queue": 2, "active": 1, "rejected": 3}}}, "n2": map[string]any{"name": "node-2", "roles": []any{"data_content"}, "jvm": map[string]any{"uptime_in_millis": 3600000, "mem": map[string]any{"heap_used_percent": 65}}, "os": map[string]any{"cpu": map[string]any{"percent": 10}}, "fs": map[string]any{"total": map[string]any{"total_in_bytes": 2000, "available_in_bytes": 1000}}, "thread_pool": map[string]any{"write": map[string]any{"queue": 1, "active": 2, "rejected": 4}}}}}
	mux.HandleFunc("/_nodes/stats/jvm,fs,process,thread_pool", func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(nodeStats) })
	mux.HandleFunc("/_nodes/stats/jvm,os,fs,thread_pool", func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(nodeStats) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, err := New(domain.Cluster{Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	o, err := c.Overview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if o.Name != "test" || o.Nodes != 2 || o.Indices != 3 || o.Docs != 1000 || o.Shards != 15 {
		t.Fatalf("unexpected overview: %+v", o)
	}
	if o.HeapPercent != 75 || o.DiskPercent != 62.5 {
		t.Fatalf("unexpected resource averages: heap=%v disk=%v", o.HeapPercent, o.DiskPercent)
	}
	if o.ThreadPoolQueue != 3 || o.ThreadPoolActive != 3 || o.ThreadPoolRejected != 7 {
		t.Fatalf("unexpected thread pool totals: %+v", o)
	}
	nodes, err := c.Nodes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 {
		t.Fatalf("want 2 nodes, got %d", len(nodes))
	}
	for _, n := range nodes {
		if n.DiskPercent == 0 {
			t.Fatalf("disk metric missing for node %+v", n)
		}
		wantUptime := int64(86400000)
		if n.Name == "node-2" {
			wantUptime = 3600000
		}
		if n.UptimeMillis != wantUptime {
			t.Fatalf("uptime metric missing for node %s: got %d want %d", n.Name, n.UptimeMillis, wantUptime)
		}
	}
}

func TestNewRejectsInvalidEndpoint(t *testing.T) {
	for _, endpoint := range []string{"", "localhost:9200", "ftp://localhost"} {
		if _, err := New(domain.Cluster{Endpoint: endpoint}); err == nil {
			t.Errorf("expected error for %q", endpoint)
		}
	}
}

func TestIndicesSummarySkipsMappingsRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/*/_mapping" {
			t.Fatal("summary inventory must not request mappings")
		}
		if r.URL.Path != "/_cat/indices" {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"index": "logs", "health": "green", "status": "open", "pri": "2", "rep": "1", "docs.count": "10", "docs.deleted": "1", "store.size": "1024", "pri.store.size": "512"}})
	}))
	defer srv.Close()
	c, err := New(domain.Cluster{Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := c.IndicesSummary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Name != "logs" || rows[0].FieldCount != 0 || rows[0].StoreBytes != 1024 {
		t.Fatalf("unexpected summary rows: %+v", rows)
	}
}

func TestIndicesPreservesQueryParameters(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/*/_mapping" {
			_ = json.NewEncoder(w).Encode(map[string]any{"logs": map[string]any{"mappings": map[string]any{"properties": map[string]any{"message": map[string]any{"type": "text"}}}}})
			return
		}
		if r.URL.Path != "/_cat/indices" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if r.URL.Query().Get("format") != "json" || r.URL.Query().Get("bytes") != "b" {
			t.Errorf("query parameters missing: %s", r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"index": "logs", "health": "green", "status": "open", "pri": "3", "rep": "1", "docs.count": "120", "docs.deleted": "5", "store.size": "4096", "pri.store.size": "2048"}})
	}))
	defer srv.Close()
	c, err := New(domain.Cluster{Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := c.Indices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Name != "logs" || rows[0].Primaries != 3 || rows[0].Docs != 120 || rows[0].StoreBytes != 4096 || rows[0].PrimaryStoreBytes != 2048 || rows[0].FieldCount != 1 {
		t.Fatalf("unexpected index rows: %+v", rows)
	}
}

func TestIndexDetailBuildsNestedFieldTreeAndCountsRuntimeFields(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/logs/_mapping", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"logs": map[string]any{"mappings": map[string]any{"properties": map[string]any{
			"@timestamp": map[string]any{"type": "date"},
			"user":       map[string]any{"properties": map[string]any{"name": map[string]any{"type": "text", "fields": map[string]any{"keyword": map[string]any{"type": "keyword"}}}, "age": map[string]any{"type": "integer"}}},
		}, "runtime": map[string]any{"computed": map[string]any{"type": "keyword"}}}}})
	})
	mux.HandleFunc("/logs/_settings", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"logs": map[string]any{"settings": map[string]any{"index.number_of_shards": "3"}}})
	})
	mux.HandleFunc("/logs/_alias", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"logs": map[string]any{"aliases": map[string]any{"logs-read": map[string]any{}}}})
	})
	mux.HandleFunc("/logs/_stats/docs,store,indexing,search,segments,refresh,merge,fielddata,query_cache,request_cache", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"indices": map[string]any{"logs": map[string]any{"primaries": map[string]any{"docs": map[string]any{"count": 10}}}}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, err := New(domain.Cluster{Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := c.IndexDetail(context.Background(), "logs")
	if err != nil {
		t.Fatal(err)
	}
	if detail.FieldCount != 6 {
		t.Fatalf("want 6 fields including object, multi-field and runtime field, got %d: %+v", detail.FieldCount, detail)
	}
	if detail.FieldTypes["date"] != 1 || detail.FieldTypes["object"] != 1 || detail.FieldTypes["text"] != 1 || detail.FieldTypes["integer"] != 1 || detail.FieldTypes["keyword"] != 2 {
		t.Fatalf("unexpected field type counts: %+v", detail.FieldTypes)
	}
	if len(detail.Fields) != 3 || detail.Fields[1].Path != "user" || len(detail.Fields[1].Children) != 2 {
		t.Fatalf("unexpected nested field tree: %+v", detail.Fields)
	}
	if _, ok := detail.Aliases["logs-read"]; !ok {
		t.Fatalf("alias missing: %+v", detail.Aliases)
	}
}

func TestIndexDetailRejectsPathInjection(t *testing.T) {
	c, _ := New(domain.Cluster{Endpoint: "http://127.0.0.1:9200"})
	for _, name := range []string{"", "../_all", "logs/other", "logs?pretty", "logs#x"} {
		if _, err := c.IndexDetail(context.Background(), name); err == nil {
			t.Errorf("expected invalid index name %q", name)
		}
	}
}

func TestMappingDefinitionSupportsTypedAndTypelessMappings(t *testing.T) {
	typed := map[string]any{"mappings": map[string]any{"_doc": map[string]any{"properties": map[string]any{"name": map[string]any{"type": "keyword"}}}}}
	typeless := map[string]any{"mappings": map[string]any{"properties": map[string]any{"name": map[string]any{"type": "keyword"}}}}
	for label, raw := range map[string]map[string]any{"typed": typed, "typeless": typeless} {
		definition := mappingDefinition(raw)
		if definition == nil {
			t.Fatalf("%s mapping was not detected", label)
		}
		props, ok := definition["properties"].(map[string]any)
		if !ok || len(props) != 1 {
			t.Fatalf("%s properties missing: %+v", label, definition)
		}
	}
}

func TestExplorerCollectsShardPlacementAndOptionalData(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/_nodes/stats/jvm,os,fs,thread_pool", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"nodes": map[string]any{"n1": map[string]any{"name": "data-1", "roles": []any{"data_hot"}, "jvm": map[string]any{"mem": map[string]any{"heap_used_percent": 70}}, "os": map[string]any{"cpu": map[string]any{"percent": 20}}, "fs": map[string]any{"total": map[string]any{"total_in_bytes": 1000, "available_in_bytes": 400}}}}})
	})
	mux.HandleFunc("/_cat/shards", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("format") != "json" {
			t.Errorf("expected JSON CAT response")
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"index": "logs", "shard": "0", "prirep": "p", "state": "UNASSIGNED", "docs": "0", "store": "0", "ip": "", "node": "", "unassigned.reason": "NODE_LEFT"}})
	})
	mux.HandleFunc("/_cat/recovery", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"index": "logs", "shard": "0", "stage": "index", "type": "peer", "source_node": "data-1", "target_node": "data-2", "files_percent": "50.0%", "bytes_percent": "25.0%", "translog_percent": "0.0%"}})
	})
	mux.HandleFunc("/_cluster/settings", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"persistent": map[string]any{"cluster.routing.allocation.enable": "all"}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, err := New(domain.Cluster{Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Explorer(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Nodes) != 1 || got.Nodes[0].Name != "data-1" {
		t.Fatalf("unexpected nodes: %+v", got.Nodes)
	}
	if len(got.Shards) != 1 || got.Shards[0].UnassignedReason != "NODE_LEFT" || got.Shards[0].Primary != "p" {
		t.Fatalf("unexpected shards: %+v", got.Shards)
	}
	if len(got.Recoveries) != 1 || got.Recoveries[0].BytesPercent != "25.0%" {
		t.Fatalf("unexpected recoveries: %+v", got.Recoveries)
	}
	if got.ClusterSettings["persistent"] == nil {
		t.Fatalf("cluster settings missing: %+v", got.ClusterSettings)
	}
}

func TestExplorerToleratesOptionalEndpointFailures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/_nodes/stats/jvm,os,fs,thread_pool":
			_ = json.NewEncoder(w).Encode(map[string]any{"nodes": map[string]any{}})
		case "/_cat/shards":
			_ = json.NewEncoder(w).Encode([]map[string]any{})
		default:
			http.Error(w, "unsupported", http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c, err := New(domain.Cluster{Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Explorer(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Recoveries == nil || got.ClusterSettings == nil {
		t.Fatalf("optional results should be initialized: %+v", got)
	}
}

func TestAllocationExplainPostsShardIdentityAndDecodesDeciders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_cluster/allocation/explain" {
			t.Fatalf("unexpected allocation explain request: %s %s", r.Method, r.URL.Path)
		}
		var request map[string]any
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if request["index"] != "logs-2026.12" || request["shard"] != float64(3) || request["primary"] != true {
			t.Fatalf("unexpected request body: %#v", request)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"index": "logs-2026.12", "shard": 3, "primary": true, "current_state": "unassigned",
			"can_allocate": "no", "allocate_explanation": "cannot allocate because allocation is not permitted",
			"unassigned_info":           map[string]any{"reason": "NODE_LEFT"},
			"node_allocation_decisions": []any{map[string]any{"node_name": "data-1", "node_decision": "no", "deciders": []any{map[string]any{"decider": "disk_threshold", "decision": "NO", "explanation": "disk usage exceeds flood-stage watermark"}}}},
		})
	}))
	defer srv.Close()
	client, err := New(domain.Cluster{Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	got, err := client.AllocationExplain(context.Background(), "logs-2026.12", 3, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.CanAllocate != "no" || got.CurrentState != "unassigned" || len(got.NodeDecisions) != 1 {
		t.Fatalf("unexpected allocation explanation: %+v", got)
	}
}

func TestTestIdentifiesSupportedSearchDistributions(t *testing.T) {
	for _, tt := range []struct {
		name       string
		version    map[string]any
		tagline    string
		wantEngine string
		wantName   string
	}{
		{"elasticsearch", map[string]any{"number": "8.15.0", "distribution": "elasticsearch"}, "You Know, for Search", "elasticsearch", "Elasticsearch"},
		{"opensearch", map[string]any{"number": "2.17.0", "distribution": "opensearch"}, "The OpenSearch Project", "opensearch", "OpenSearch"},
		{"easysearch", map[string]any{"number": "1.0.0", "distribution": "easysearch"}, "You Know, for Search", "easysearch", "Easysearch"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{"cluster_name": "test", "version": tt.version, "tagline": tt.tagline})
			}))
			defer srv.Close()
			client, err := New(domain.Cluster{Endpoint: srv.URL})
			if err != nil {
				t.Fatal(err)
			}
			meta, err := client.Test(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if meta["engine"] != tt.wantEngine || meta["distribution"] != tt.wantName {
				t.Fatalf("unexpected product metadata: %#v", meta)
			}
		})
	}
}

func TestTestHonorsExplicitEasysearchCompatibilityOverride(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"cluster_name": "easy", "version": map[string]any{"number": "7.10.2", "build_flavor": "default"}, "tagline": "You Know, for Search"})
	}))
	defer srv.Close()
	client, err := New(domain.Cluster{Endpoint: srv.URL, Engine: "easysearch"})
	if err != nil {
		t.Fatal(err)
	}
	meta, err := client.Test(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if meta["engine"] != "easysearch" || meta["distribution"] != "Easysearch" {
		t.Fatalf("explicit engine override was not respected: %#v", meta)
	}
}

func TestAtoiRejectsValuesOutsideNativeIntRange(t *testing.T) {
	if got := atoi("9223372036854775808"); got != 0 {
		t.Fatalf("overflowing int string must be rejected, got %d", got)
	}
	if got := atoi("-9223372036854775809"); got != 0 {
		t.Fatalf("underflowing int string must be rejected, got %d", got)
	}
	if got := atoi("3"); got != 3 {
		t.Fatalf("valid int string: got %d", got)
	}
	if got := atoi(float64(math.Inf(1))); got != 0 {
		t.Fatalf("infinite number must be rejected, got %d", got)
	}
	if strconv.IntSize == 64 {
		if got := atoi(math.Ldexp(1, 63)); got != 0 {
			t.Fatalf("float above MaxInt64 must be rejected, got %d", got)
		}
	} else if got := atoi(math.Ldexp(1, 31)); got != 0 {
		t.Fatalf("float above MaxInt32 must be rejected, got %d", got)
	}
}
