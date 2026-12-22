package compat

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
	platformengine "github.com/aisearchkit/inspector/internal/platform/engine"
	platformhttp "github.com/aisearchkit/inspector/internal/platform/httpclient"
)

type Overview = platformengine.Overview
type Index = platformengine.Index
type FieldNode = platformengine.FieldNode
type IndexDetail = platformengine.IndexDetail
type Shard = platformengine.Shard
type Recovery = platformengine.Recovery
type AllocationExplain = platformengine.AllocationExplain
type Explorer = platformengine.Explorer
type Node = platformengine.Node

type Endpoints struct {
	Root                 string
	ClusterHealth        string
	ClusterStats         string
	OverviewNodeStats    string
	CatIndices           string
	AllMappings          string
	IndexMappingSuffix   string
	IndexSettingsSuffix  string
	IndexAliasesSuffix   string
	IndexStatsSuffix     string
	CatShards            string
	CatRecovery          string
	ClusterSettings      string
	NodeStats            string
	PerformanceNodeStats string
	AllocationExplain    string
}

func DefaultEndpoints() Endpoints {
	return Endpoints{
		Root: "/", ClusterHealth: "/_cluster/health", ClusterStats: "/_cluster/stats",
		OverviewNodeStats: "/_nodes/stats/jvm,fs,process,thread_pool",
		CatIndices:        "/_cat/indices?format=json&bytes=b&expand_wildcards=all", AllMappings: "/*/_mapping",
		IndexMappingSuffix: "/_mapping", IndexSettingsSuffix: "/_settings?flat_settings=true&include_defaults=false",
		IndexAliasesSuffix: "/_alias", IndexStatsSuffix: "/_stats/docs,store,indexing,search,segments,refresh,merge,fielddata,query_cache,request_cache",
		CatShards:       "/_cat/shards?format=json&bytes=b&h=index,shard,prirep,state,docs,store,ip,node,unassigned.reason",
		CatRecovery:     "/_cat/recovery?format=json&active_only=true&h=index,shard,stage,type,source_node,target_node,files_percent,bytes_percent,translog_percent",
		ClusterSettings: "/_cluster/settings?include_defaults=true&flat_settings=true",
		NodeStats:       "/_nodes/stats/jvm,os,fs,thread_pool", PerformanceNodeStats: "/_nodes/stats/os,jvm,thread_pool,fs,indices",
		AllocationExplain: "/_cluster/allocation/explain",
	}
}

type Client struct {
	Endpoints Endpoints
	Base      *url.URL
	HTTP      *http.Client
	Requester *platformhttp.Requester
	Cluster   domain.Cluster
}

func New(c domain.Cluster) (*Client, error) { return NewWithEndpoints(c, DefaultEndpoints()) }

// NewWithEndpoints lets a product adapter own its API route profile while sharing
// authentication, HTTP execution, limits and normalized DTO conversion.
func NewWithEndpoints(c domain.Cluster, endpoints Endpoints) (*Client, error) {
	u, e := url.Parse(strings.TrimRight(c.Endpoint, "/"))
	if e != nil || u.Scheme == "" || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("endpoint must be an http or https URL")
	}
	httpClient := platformhttp.New(c.InsecureSkipVerify, 15*time.Second)
	requester, err := platformhttp.NewRequester(c.Endpoint, httpClient, platformhttp.Auth{Type: c.AuthType, Username: c.Username, Password: c.Password, APIKey: c.APIKey})
	if err != nil {
		return nil, err
	}
	return &Client{Base: u, HTTP: httpClient, Requester: requester, Cluster: c, Endpoints: endpoints}, nil
}
func (c *Client) request(ctx context.Context, path string, out any) error {
	response, err := c.Requester.Do(ctx, http.MethodGet, path, nil, 16<<20)
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("cluster returned %s: %s", response.Status, strings.TrimSpace(string(response.Body)))
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(response.Body, out); err != nil {
		return fmt.Errorf("invalid cluster response: %w", err)
	}
	return nil
}

// AllocationExplain asks the cluster allocation deciders why a shard cannot be assigned.
// The endpoint is read-only and uses the same credentials and response limits as telemetry requests.
func (c *Client) AllocationExplain(ctx context.Context, index string, shard int, primary bool) (AllocationExplain, error) {
	payload, err := json.Marshal(map[string]any{"index": index, "shard": shard, "primary": primary})
	if err != nil {
		return AllocationExplain{}, err
	}
	response, err := c.Requester.Do(ctx, http.MethodPost, c.Endpoints.AllocationExplain, payload, 2<<20)
	if err != nil {
		return AllocationExplain{}, fmt.Errorf("allocation explain request failed: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return AllocationExplain{}, fmt.Errorf("allocation explain returned %s: %s", response.Status, strings.TrimSpace(string(response.Body)))
	}
	var result AllocationExplain
	if err := json.Unmarshal(response.Body, &result); err != nil {
		return AllocationExplain{}, fmt.Errorf("invalid allocation explain response: %w", err)
	}
	return result, nil
}

// Execute runs a guided DevTools request against this cluster. The caller is
// responsible for applying the read-only endpoint policy before calling it.
func (c *Client) Execute(ctx context.Context, method, path, body string) (int, string, time.Duration, error) {
	var payload []byte
	if body != "" {
		payload = []byte(body)
	}
	response, err := c.Requester.Do(ctx, method, path, payload, 5<<20)
	return response.StatusCode, string(response.Body), response.Elapsed, err
}

func (c *Client) Test(ctx context.Context) (map[string]any, error) {
	var root map[string]any
	if e := c.request(ctx, c.Endpoints.Root, &root); e != nil {
		return nil, e
	}
	descriptor, err := platformengine.Resolve(root, c.Cluster.Engine)
	if err != nil {
		return nil, err
	}
	v := descriptor.Version
	dist := descriptor.ProductName
	name, _ := root["cluster_name"].(string)
	return map[string]any{"version": v, "distribution": dist, "engine": string(descriptor.Distribution), "cluster_name": name, "status": "connected"}, nil
}
func (c *Client) Overview(ctx context.Context) (Overview, error) {
	var h map[string]any
	if e := c.request(ctx, c.Endpoints.ClusterHealth, &h); e != nil {
		return Overview{}, e
	}
	var stats map[string]any
	if e := c.request(ctx, c.Endpoints.ClusterStats, &stats); e != nil {
		return Overview{}, e
	}
	var nodes map[string]any
	if e := c.request(ctx, c.Endpoints.OverviewNodeStats, &nodes); e != nil {
		return Overview{}, e
	}
	var root map[string]any
	if e := c.request(ctx, c.Endpoints.Root, &root); e != nil {
		return Overview{}, e
	}
	o := Overview{Name: str(root, "cluster_name"), Status: str(h, "status"), Nodes: num(h, "number_of_nodes"), DataNodes: num(h, "number_of_data_nodes"), Shards: num(h, "active_shards") + num(h, "relocating_shards") + num(h, "initializing_shards") + num(h, "unassigned_shards"), ActiveShards: num(h, "active_shards"), RelocatingShards: num(h, "relocating_shards"), InitializingShards: num(h, "initializing_shards"), UnassignedShards: num(h, "unassigned_shards")}
	descriptor, err := platformengine.Resolve(root, c.Cluster.Engine)
	if err != nil {
		return Overview{}, err
	}
	o.Version = descriptor.Version
	o.Distribution = descriptor.ProductName
	o.Engine = string(descriptor.Distribution)
	indices, _ := stats["indices"].(map[string]any)
	o.Indices = num(indices, "count")
	docs, _ := indices["docs"].(map[string]any)
	o.Docs = int64(numf(docs, "count"))
	storeStats, _ := indices["store"].(map[string]any)
	o.StoreBytes = int64(numf(storeStats, "size_in_bytes"))
	heap, fs := 0.0, 0.0
	nodesMap, _ := nodes["nodes"].(map[string]any)
	for _, v := range nodesMap {
		n, _ := v.(map[string]any)
		j, _ := n["jvm"].(map[string]any)
		mem, _ := j["mem"].(map[string]any)
		heap += numf(mem, "heap_used_percent")
		f, _ := n["fs"].(map[string]any)
		totalStats, _ := f["total"].(map[string]any)
		total := numf(totalStats, "total_in_bytes")
		free := numf(totalStats, "available_in_bytes")
		if total > 0 {
			fs += (total - free) / total * 100
		}
		threadPool, _ := n["thread_pool"].(map[string]any)
		for _, poolValue := range threadPool {
			pool, _ := poolValue.(map[string]any)
			o.ThreadPoolQueue += int64(numf(pool, "queue"))
			o.ThreadPoolActive += int64(numf(pool, "active"))
			o.ThreadPoolRejected += int64(numf(pool, "rejected"))
		}
	}
	if len(nodesMap) > 0 {
		o.HeapPercent = heap / float64(len(nodesMap))
		o.DiskPercent = fs / float64(len(nodesMap))
	}
	return o, nil
}

// IndicesSummary returns the lightweight CAT inventory used by baseline inspection.
// It intentionally skips the cluster-wide mappings request, which can be very large
// and is only needed by the interactive explorer/index detail workflows.
func (c *Client) IndicesSummary(ctx context.Context) ([]Index, error) {
	var rows []map[string]any
	if err := c.request(ctx, c.Endpoints.CatIndices, &rows); err != nil {
		return nil, err
	}
	out := make([]Index, 0, len(rows))
	for _, row := range rows {
		out = append(out, Index{Name: str(row, "index"), Health: str(row, "health"), Status: str(row, "status"), Primaries: atoi(row["pri"]), Replicas: atoi(row["rep"]), Docs: atoi64(row["docs.count"]), DeletedDocs: atoi64(row["docs.deleted"]), StoreBytes: atoi64(row["store.size"]), PrimaryStoreBytes: atoi64(row["pri.store.size"])})
	}
	return out, nil
}

func (c *Client) Indices(ctx context.Context) ([]Index, error) {
	var rows []map[string]any
	if e := c.request(ctx, c.Endpoints.CatIndices, &rows); e != nil {
		return nil, e
	}
	out := make([]Index, 0, len(rows))
	for _, r := range rows {
		out = append(out, Index{Name: str(r, "index"), Health: str(r, "health"), Status: str(r, "status"), Primaries: atoi(r["pri"]), Replicas: atoi(r["rep"]), Docs: atoi64(r["docs.count"]), DeletedDocs: atoi64(r["docs.deleted"]), StoreBytes: atoi64(r["store.size"]), PrimaryStoreBytes: atoi64(r["pri.store.size"])})
	}
	// Fetch mappings once for all indices rather than issuing one request per row.
	// Mapping payloads can be large on real clusters, so preserve the CAT result
	// when this optional enrichment is unavailable or exceeds the response limit.
	var mappings map[string]any
	if c.request(ctx, c.Endpoints.AllMappings, &mappings) == nil {
		for i := range out {
			if raw, ok := mappings[out[i].Name].(map[string]any); ok {
				definition := mappingDefinition(raw)
				if definition != nil {
					if props, ok := definition["properties"].(map[string]any); ok {
						count := 0
						buildFieldTree(props, "", map[string]int{}, &count)
						out[i].FieldCount = count
					}
					if runtime, ok := definition["runtime"].(map[string]any); ok {
						out[i].FieldCount += len(runtime)
					}
				}
			}
		}
	}
	return out, nil
}
func (c *Client) IndexDetail(ctx context.Context, name string) (IndexDetail, error) {
	if strings.TrimSpace(name) == "" || strings.ContainsAny(name, "/\\?#") {
		return IndexDetail{}, fmt.Errorf("invalid index name")
	}
	escaped := url.PathEscape(name)
	var mappingRoot map[string]any
	if err := c.request(ctx, "/"+escaped+c.Endpoints.IndexMappingSuffix, &mappingRoot); err != nil {
		return IndexDetail{}, err
	}
	var settingsRoot map[string]any
	if err := c.request(ctx, "/"+escaped+c.Endpoints.IndexSettingsSuffix, &settingsRoot); err != nil {
		return IndexDetail{}, err
	}
	var aliasesRoot map[string]any
	if err := c.request(ctx, "/"+escaped+c.Endpoints.IndexAliasesSuffix, &aliasesRoot); err != nil {
		aliasesRoot = map[string]any{}
	}
	var statsRoot map[string]any
	if err := c.request(ctx, "/"+escaped+c.Endpoints.IndexStatsSuffix, &statsRoot); err != nil {
		statsRoot = map[string]any{}
	}
	detail := IndexDetail{Name: name, FieldTypes: map[string]int{}, Fields: []FieldNode{}, Mapping: map[string]any{}, Settings: map[string]any{}, Aliases: map[string]any{}, Stats: map[string]any{}}
	if raw, ok := mappingRoot[name].(map[string]any); ok {
		detail.Mapping = raw
		mappings := mappingDefinition(raw)
		if mappings != nil {
			if props, ok := mappings["properties"].(map[string]any); ok {
				detail.Fields = buildFieldTree(props, "", detail.FieldTypes, &detail.FieldCount)
			}
			if runtime, ok := mappings["runtime"].(map[string]any); ok {
				for name, value := range runtime {
					v, _ := value.(map[string]any)
					typ := str(v, "type")
					if typ == "" {
						typ = "runtime"
					}
					detail.FieldTypes[typ]++
					detail.FieldCount++
					detail.Fields = append(detail.Fields, FieldNode{Name: name, Path: name, Type: typ})
				}
			}
		}
	}
	if raw, ok := settingsRoot[name].(map[string]any); ok {
		detail.Settings = raw
	}
	if raw, ok := aliasesRoot[name].(map[string]any); ok {
		detail.Aliases, _ = raw["aliases"].(map[string]any)
	}
	if raw, ok := statsRoot["indices"].(map[string]any); ok {
		if idx, ok := raw[name].(map[string]any); ok {
			detail.Stats = idx
		}
	}
	return detail, nil
}

func mappingDefinition(raw map[string]any) map[string]any {
	mappings, _ := raw["mappings"].(map[string]any)
	if mappings == nil {
		mappings = raw
	}
	if _, ok := mappings["properties"]; ok {
		return mappings
	}
	for _, value := range mappings {
		candidate, ok := value.(map[string]any)
		if !ok {
			continue
		}
		if _, exists := candidate["properties"]; exists {
			return candidate
		}
	}
	return nil
}

func buildFieldTree(properties map[string]any, prefix string, types map[string]int, total *int) []FieldNode {
	keys := make([]string, 0, len(properties))
	for key := range properties {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]FieldNode, 0, len(keys))
	for _, name := range keys {
		raw, _ := properties[name].(map[string]any)
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		typ := str(raw, "type")
		if typ == "" {
			if _, ok := raw["properties"]; ok {
				typ = "object"
			} else if _, ok := raw["fields"]; ok {
				typ = "multi_field"
			} else {
				typ = "object"
			}
		}
		node := FieldNode{Name: name, Path: path, Type: typ}
		types[typ]++
		*total++
		if child, ok := raw["properties"].(map[string]any); ok {
			node.Children = append(node.Children, buildFieldTree(child, path, types, total)...)
		}
		if child, ok := raw["fields"].(map[string]any); ok {
			node.Children = append(node.Children, buildFieldTree(child, path, types, total)...)
		}
		out = append(out, node)
	}
	return out
}

// Explorer collects the cluster topology and shard placement in a small number
// of requests. Optional recovery/settings endpoints degrade independently.
func (c *Client) Explorer(ctx context.Context) (Explorer, error) {
	result := Explorer{Nodes: []Node{}, Shards: []Shard{}, Recoveries: []Recovery{}, ClusterSettings: map[string]any{}}
	nodes, err := c.Nodes(ctx)
	if err != nil {
		return result, err
	}
	result.Nodes = nodes
	var shards []map[string]any
	if err := c.request(ctx, c.Endpoints.CatShards, &shards); err != nil {
		return result, err
	}
	for _, row := range shards {
		result.Shards = append(result.Shards, Shard{Index: str(row, "index"), Shard: str(row, "shard"), Primary: str(row, "prirep"), State: str(row, "state"), Docs: str(row, "docs"), Store: str(row, "store"), IP: str(row, "ip"), Node: str(row, "node"), UnassignedReason: str(row, "unassigned.reason")})
	}
	var recoveries []map[string]any
	if err := c.request(ctx, c.Endpoints.CatRecovery, &recoveries); err == nil {
		for _, row := range recoveries {
			result.Recoveries = append(result.Recoveries, Recovery{Index: str(row, "index"), Shard: str(row, "shard"), Stage: str(row, "stage"), Type: str(row, "type"), SourceNode: str(row, "source_node"), TargetNode: str(row, "target_node"), FilesPercent: str(row, "files_percent"), BytesPercent: str(row, "bytes_percent"), TranslogPercent: str(row, "translog_percent")})
		}
	}
	var settings map[string]any
	if err := c.request(ctx, c.Endpoints.ClusterSettings, &settings); err == nil {
		result.ClusterSettings = settings
	}
	return result, nil
}

func (c *Client) Nodes(ctx context.Context) ([]Node, error) {
	var raw map[string]any
	if e := c.request(ctx, c.Endpoints.NodeStats, &raw); e != nil {
		return nil, e
	}
	nodes, _ := raw["nodes"].(map[string]any)
	out := []Node{}
	for id, v := range nodes {
		n, _ := v.(map[string]any)
		j, _ := n["jvm"].(map[string]any)
		mem, _ := j["mem"].(map[string]any)
		osStats, _ := n["os"].(map[string]any)
		cpu, _ := osStats["cpu"].(map[string]any)
		f, _ := n["fs"].(map[string]any)
		fsTotal, _ := f["total"].(map[string]any)
		total := numf(fsTotal, "total_in_bytes")
		free := numf(fsTotal, "available_in_bytes")
		disk := 0.0
		if total > 0 {
			disk = (total - free) / total * 100
		}
		threadPool, _ := n["thread_pool"].(map[string]any)
		var queue, active, rejected int64
		for _, poolValue := range threadPool {
			pool, _ := poolValue.(map[string]any)
			queue += int64(numf(pool, "queue"))
			active += int64(numf(pool, "active"))
			rejected += int64(numf(pool, "rejected"))
		}
		roles := []string{}
		if rr, ok := n["roles"].([]any); ok {
			for _, x := range rr {
				roles = append(roles, fmt.Sprint(x))
			}
		}
		out = append(out, Node{ID: id, Name: str(n, "name"), Roles: roles, HeapPercent: numf(mem, "heap_used_percent"), CPUPercent: numf(cpu, "percent"), DiskPercent: disk, ThreadPoolQueue: queue, ThreadPoolActive: active, ThreadPoolRejected: rejected, UptimeMillis: int64(numf(j, "uptime_in_millis"))})
	}
	return out, nil
}
func str(m map[string]any, k string) string { v, _ := m[k].(string); return v }
func num(m map[string]any, k string) int    { return int(numf(m, k)) }
func numf(m map[string]any, k string) float64 {
	if m == nil {
		return 0
	}
	switch v := m[k].(type) {
	case float64:
		return v
	case json.Number:
		f, _ := v.Float64()
		return f
	}
	return 0
}
func atoi(v any) int {
	switch x := v.(type) {
	case string:
		n, err := strconv.ParseInt(strings.ReplaceAll(x, ",", ""), 10, strconv.IntSize)
		if err != nil {
			return 0
		}
		return int(n)
	case float64:
		maxInt := int64(^uint(0) >> 1)
		maxFloat := float64(maxInt)
		minFloat := float64(-maxInt - 1)
		if math.IsNaN(x) || math.IsInf(x, 0) || x < minFloat || (strconv.IntSize == 64 && x >= maxFloat) || (strconv.IntSize == 32 && x > maxFloat) {
			return 0
		}
		return int(x)
	default:
		return 0
	}
}
func atoi64(v any) int64 {
	switch x := v.(type) {
	case string:
		n, _ := strconv.ParseInt(strings.ReplaceAll(x, ",", ""), 10, 64)
		return n
	case float64:
		return int64(x)
	}
	return 0
}

// PerformanceSamples collects raw node counters from _nodes/stats. Counter
// identities are preserved; rates are intentionally computed from persisted
// adjacent samples in the application layer, never from a single response.
func (c *Client) PerformanceSamples(ctx context.Context, clusterID int64, observedAt time.Time) ([]domain.PerformanceSample, error) {
	var raw map[string]any
	if err := c.request(ctx, c.Endpoints.PerformanceNodeStats, &raw); err != nil {
		return nil, err
	}
	nodes, _ := raw["nodes"].(map[string]any)
	out := make([]domain.PerformanceSample, 0, len(nodes))
	for id, value := range nodes {
		node, _ := value.(map[string]any)
		osStats, _ := node["os"].(map[string]any)
		cpu, _ := osStats["cpu"].(map[string]any)
		jvm, _ := node["jvm"].(map[string]any)
		mem, _ := jvm["mem"].(map[string]any)
		gc, _ := jvm["gc"].(map[string]any)
		collectors, _ := gc["collectors"].(map[string]any)
		gcCount, gcTime := map[string]int64{}, map[string]int64{}
		searchTotal, searchTime, indexingTotal, indexingTime := map[string]int64{}, map[string]int64{}, map[string]int64{}, map[string]int64{}
		indices, _ := node["indices"].(map[string]any)
		search, _ := indices["search"].(map[string]any)
		indexing, _ := indices["indexing"].(map[string]any)
		for name, source := range map[string]map[string]any{"all": search} {
			if v, ok := source["query_total"]; ok && v != nil {
				searchTotal[name] = int64(numf(source, "query_total"))
			}
			if v, ok := source["query_time_in_millis"]; ok && v != nil {
				searchTime[name] = int64(numf(source, "query_time_in_millis"))
			}
		}
		for name, source := range map[string]map[string]any{"all": indexing} {
			if v, ok := source["index_total"]; ok && v != nil {
				indexingTotal[name] = int64(numf(source, "index_total"))
			}
			if v, ok := source["index_time_in_millis"]; ok && v != nil {
				indexingTime[name] = int64(numf(source, "index_time_in_millis"))
			}
		}
		for name, item := range collectors {
			stats, _ := item.(map[string]any)
			if value, ok := stats["collection_count"]; ok && value != nil {
				if count := int64(numf(stats, "collection_count")); count >= 0 {
					gcCount[name] = count
				}
			}
			if value, ok := stats["collection_time_in_millis"]; ok && value != nil {
				if elapsed := int64(numf(stats, "collection_time_in_millis")); elapsed >= 0 {
					gcTime[name] = elapsed
				}
			}
		}
		pools, _ := node["thread_pool"].(map[string]any)
		queue, active, rejected := map[string]int64{}, map[string]int64{}, map[string]int64{}
		for name, item := range pools {
			stats, _ := item.(map[string]any)
			if value, ok := stats["queue"]; ok && value != nil {
				if count := int64(numf(stats, "queue")); count >= 0 {
					queue[name] = count
				}
			}
			if value, ok := stats["active"]; ok && value != nil {
				if count := int64(numf(stats, "active")); count >= 0 {
					active[name] = count
				}
			}
			if value, ok := stats["rejected"]; ok && value != nil {
				if count := int64(numf(stats, "rejected")); count >= 0 {
					rejected[name] = count
				}
			}
		}
		fs, _ := node["fs"].(map[string]any)
		total, _ := fs["total"].(map[string]any)
		ioStats, _ := fs["io_stats"].(map[string]any)
		ioTotal, _ := ioStats["total"].(map[string]any)
		cpuPercent := -1.0
		if value, ok := cpu["percent"]; ok && value != nil {
			if percent := numf(cpu, "percent"); percent >= 0 {
				cpuPercent = percent
			}
		}
		heapPercent := -1.0
		if value, ok := mem["heap_used_percent"]; ok && value != nil {
			if percent := numf(mem, "heap_used_percent"); percent >= 0 {
				heapPercent = percent
			}
		}
		heapUsedBytes, heapMaxBytes := int64(-1), int64(-1)
		if value, ok := mem["heap_used_in_bytes"]; ok && value != nil {
			if bytes := int64(numf(mem, "heap_used_in_bytes")); bytes >= 0 {
				heapUsedBytes = bytes
			}
		}
		if value, ok := mem["heap_max_in_bytes"]; ok && value != nil {
			if bytes := int64(numf(mem, "heap_max_in_bytes")); bytes >= 0 {
				heapMaxBytes = bytes
			}
		}
		fsReadOps, fsWriteOps := int64(-1), int64(-1)
		fsReadBytes, fsWriteBytes, fsAvailableBytes := int64(-1), int64(-1), int64(-1)
		if value, ok := ioTotal["read_operations"]; ok && value != nil {
			if count := int64(numf(ioTotal, "read_operations")); count >= 0 {
				fsReadOps = count
			}
		}
		if value, ok := ioTotal["write_operations"]; ok && value != nil {
			if count := int64(numf(ioTotal, "write_operations")); count >= 0 {
				fsWriteOps = count
			}
		}
		if value, ok := ioTotal["read_kilobytes"]; ok && value != nil {
			if bytes := int64(numf(ioTotal, "read_kilobytes")); bytes >= 0 {
				fsReadBytes = bytes * 1024
			}
		}
		if value, ok := ioTotal["write_kilobytes"]; ok && value != nil {
			if bytes := int64(numf(ioTotal, "write_kilobytes")); bytes >= 0 {
				fsWriteBytes = bytes * 1024
			}
		}
		if value, ok := total["available_in_bytes"]; ok && value != nil {
			if bytes := int64(numf(total, "available_in_bytes")); bytes >= 0 {
				fsAvailableBytes = bytes
			}
		}
		fsAvailable := fsAvailableBytes >= 0
		fsIOAvailable := fsReadOps >= 0 || fsWriteOps >= 0 || fsReadBytes >= 0 || fsWriteBytes >= 0
		out = append(out, domain.PerformanceSample{
			ClusterID: clusterID, NodeID: id, NodeName: str(node, "name"), ObservedAt: observedAt,
			CPUPercent: cpuPercent, HeapUsedPercent: heapPercent, HeapUsedBytes: heapUsedBytes, HeapMaxBytes: heapMaxBytes,
			GCCount: gcCount, GCTimeMillis: gcTime, SearchQueryTotal: searchTotal, SearchQueryTimeMillis: searchTime, IndexingTotal: indexingTotal, IndexingTimeMillis: indexingTime,
			ThreadPoolQueue: queue, ThreadPoolActive: active, ThreadPoolRejected: rejected,
			FSReadOperations: fsReadOps, FSReadBytes: fsReadBytes, FSWriteOperations: fsWriteOps, FSWriteBytes: fsWriteBytes,
			FSAvailableBytes: fsAvailableBytes, FSIOAvailable: fsIOAvailable, FSAvailable: fsAvailable,
		})
	}
	return out, nil
}

func (c *Client) Capabilities() platformengine.Capabilities {
	return platformengine.Capabilities{
		ClusterHealth: true, NodeMetrics: true, IndexInventory: true,
		IndexDetails: true, ShardInventory: true, AllocationExplain: true,
		RecoveryInventory: true, ClusterSettings: true, PerformanceSamples: true, DevTools: true,
	}
}

func init() {
	if err := platformengine.Register(platformengine.Unknown, func(c domain.Cluster) (platformengine.EngineAdapter, error) { return New(c) }); err != nil {
		panic(err)
	}
}

var _ platformengine.EngineAdapter = (*Client)(nil)
