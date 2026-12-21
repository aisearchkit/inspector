// Package cluster implements cluster management and cluster data use cases.
package cluster

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
	platformengine "github.com/aisearchkit/inspector/internal/platform/engine"
	"github.com/aisearchkit/inspector/internal/repository"
)

// ConnectionError marks failures while contacting or decoding a remote search cluster.
// HTTP handlers can distinguish upstream failures from local persistence errors.
type ConnectionError struct{ Err error }

func (e *ConnectionError) Error() string { return e.Err.Error() }
func (e *ConnectionError) Unwrap() error { return e.Err }

type ValidationError struct{ Err error }

func (e *ValidationError) Error() string { return e.Err.Error() }
func (e *ValidationError) Unwrap() error { return e.Err }

type explorerCacheEntry struct {
	value     platformengine.Explorer
	expiresAt time.Time
}

type Service struct {
	clusters      repository.ClusterRepository
	explorerMu    sync.Mutex
	explorerCache map[int64]explorerCacheEntry
	explorerLocks map[int64]*sync.Mutex
	onDelete      func(int64)
}

const explorerSnapshotTTL = 15 * time.Second

func New(clusters repository.ClusterRepository) *Service {
	return &Service{clusters: clusters, explorerCache: make(map[int64]explorerCacheEntry), explorerLocks: make(map[int64]*sync.Mutex)}
}
func (s *Service) SetDeleteHook(hook func(int64))       { s.onDelete = hook }
func (s *Service) List() ([]domain.Cluster, error)      { return s.clusters.ListClusters() }
func (s *Service) Get(id int64) (domain.Cluster, error) { return s.clusters.GetCluster(id) }
func (s *Service) Delete(id int64) error {
	if err := s.clusters.DeleteCluster(id); err != nil {
		return err
	}
	if s.onDelete != nil {
		s.onDelete(id)
	}
	s.explorerMu.Lock()
	delete(s.explorerCache, id)
	s.explorerMu.Unlock()
	return nil
}
func (s *Service) Test(c domain.Cluster) (map[string]any, error) {
	cl, err := platformengine.NewEngineAdapter(c)
	if err != nil {
		return nil, &ValidationError{Err: err}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	meta, err := cl.Test(ctx)
	if err != nil {
		return nil, &ConnectionError{Err: err}
	}
	return meta, nil
}
func (s *Service) Create(c domain.Cluster) (domain.Cluster, error) {
	if strings.TrimSpace(c.Name) == "" {
		return c, &ValidationError{Err: errors.New("name is required")}
	}
	if _, err := platformengine.NewEngineAdapter(c); err != nil {
		return c, &ValidationError{Err: err}
	}
	meta, err := s.Test(c)
	if err != nil {
		return c, err
	}
	c.Version, _ = meta["version"].(string)
	c.Distribution, _ = meta["distribution"].(string)
	c.Engine, _ = meta["engine"].(string)
	return s.clusters.SaveCluster(c)
}
func (s *Service) Client(id int64) (platformengine.EngineAdapter, error) {
	c, err := s.clusters.GetCluster(id)
	if err != nil {
		return nil, err
	}
	return platformengine.NewEngineAdapter(c)
}
func (s *Service) Overview(ctx context.Context, id int64) (platformengine.Overview, error) {
	cl, err := s.Client(id)
	if err != nil {
		return platformengine.Overview{}, err
	}
	if err := platformengine.RequireCapability(cl.Capabilities(), "cluster_health"); err != nil {
		return platformengine.Overview{}, err
	}
	return cl.Overview(ctx)
}
func (s *Service) Indices(ctx context.Context, id int64) ([]platformengine.Index, error) {
	cl, err := s.Client(id)
	if err != nil {
		return nil, err
	}
	if err := platformengine.RequireCapability(cl.Capabilities(), "index_inventory"); err != nil {
		return nil, err
	}
	return cl.Indices(ctx)
}
func (s *Service) IndexDetail(ctx context.Context, id int64, name string) (platformengine.IndexDetail, error) {
	cl, err := s.Client(id)
	if err != nil {
		return platformengine.IndexDetail{}, err
	}
	if err := platformengine.RequireCapability(cl.Capabilities(), "index_details"); err != nil {
		return platformengine.IndexDetail{}, err
	}
	return cl.IndexDetail(ctx, name)
}

type NodeShardCount struct {
	Node  string `json:"node"`
	Count int    `json:"count"`
}

type ExplorerSummary struct {
	Nodes              []platformengine.Node     `json:"nodes"`
	Recoveries         []platformengine.Recovery `json:"recoveries"`
	ClusterSettings    map[string]any            `json:"cluster_settings"`
	ShardCount         int                       `json:"shard_count"`
	UnassignedShards   int                       `json:"unassigned_shards"`
	RelocatingShards   int                       `json:"relocating_shards"`
	InitializingShards int                       `json:"initializing_shards"`
	ShardDistribution  []NodeShardCount          `json:"shard_distribution"`
}

type ExplorerShardFilter struct {
	Field    string
	Operator string
	Value    string
}

type ExplorerShardQuery struct {
	Filters  []ExplorerShardFilter
	Page     int
	PageSize int
	State    string
	Query    string
	Sort     string
	Order    string
}

type ExplorerShardPage struct {
	Items    []platformengine.Shard `json:"items"`
	Total    int                    `json:"total"`
	Page     int                    `json:"page"`
	PageSize int                    `json:"page_size"`
}

func (s *Service) explorerSnapshot(ctx context.Context, id int64, refresh bool) (platformengine.Explorer, error) {
	now := time.Now()
	s.explorerMu.Lock()
	if !refresh {
		if entry, ok := s.explorerCache[id]; ok && now.Before(entry.expiresAt) {
			s.explorerMu.Unlock()
			return entry.value, nil
		}
	}
	lock := s.explorerLocks[id]
	if lock == nil {
		lock = &sync.Mutex{}
		s.explorerLocks[id] = lock
	}
	s.explorerMu.Unlock()

	lock.Lock()
	defer lock.Unlock()
	if !refresh {
		s.explorerMu.Lock()
		entry, ok := s.explorerCache[id]
		s.explorerMu.Unlock()
		if ok && time.Now().Before(entry.expiresAt) {
			return entry.value, nil
		}
	}
	client, err := s.Client(id)
	if err != nil {
		return platformengine.Explorer{}, err
	}
	if err := platformengine.RequireCapability(client.Capabilities(), "shard_inventory"); err != nil {
		return platformengine.Explorer{}, err
	}
	value, err := client.Explorer(ctx)
	if err != nil {
		return platformengine.Explorer{}, err
	}
	s.explorerMu.Lock()
	s.explorerCache[id] = explorerCacheEntry{value: value, expiresAt: time.Now().Add(explorerSnapshotTTL)}
	s.explorerMu.Unlock()
	return value, nil
}

func (s *Service) Explorer(ctx context.Context, id int64) (platformengine.Explorer, error) {
	return s.explorerSnapshot(ctx, id, false)
}

func (s *Service) ExplorerSummary(ctx context.Context, id int64, refresh bool) (ExplorerSummary, error) {
	snapshot, err := s.explorerSnapshot(ctx, id, refresh)
	if err != nil {
		return ExplorerSummary{}, err
	}
	distribution := make(map[string]int)
	var unassigned, relocating, initializing int
	for _, shard := range snapshot.Shards {
		switch strings.ToUpper(shard.State) {
		case "UNASSIGNED":
			unassigned++
		case "RELOCATING":
			relocating++
		case "INITIALIZING":
			initializing++
		}
		if shard.Node != "" {
			distribution[shard.Node]++
		}
	}
	counts := make([]NodeShardCount, 0, len(distribution))
	for node, count := range distribution {
		counts = append(counts, NodeShardCount{Node: node, Count: count})
	}
	sort.Slice(counts, func(i, j int) bool {
		if counts[i].Count == counts[j].Count {
			return counts[i].Node < counts[j].Node
		}
		return counts[i].Count > counts[j].Count
	})
	return ExplorerSummary{Nodes: snapshot.Nodes, Recoveries: snapshot.Recoveries, ClusterSettings: snapshot.ClusterSettings, ShardCount: len(snapshot.Shards), UnassignedShards: unassigned, RelocatingShards: relocating, InitializingShards: initializing, ShardDistribution: counts}, nil
}

func (s *Service) ExplorerShards(ctx context.Context, id int64, query ExplorerShardQuery) (ExplorerShardPage, error) {
	snapshot, err := s.explorerSnapshot(ctx, id, false)
	if err != nil {
		return ExplorerShardPage{}, err
	}
	return paginateExplorerShards(snapshot.Shards, query), nil
}

var explorerShardSortableFields = map[string]struct{}{
	"index": {}, "shard": {}, "primary": {}, "state": {}, "node": {}, "ip": {}, "docs": {}, "store": {}, "unassigned_reason": {},
}

func normalizeExplorerShardSort(value string) string {
	sortKey := strings.ToLower(strings.TrimSpace(value))
	if _, ok := explorerShardSortableFields[sortKey]; !ok {
		return "index"
	}
	return sortKey
}

func ValidateExplorerShardSort(value string) error {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	if _, ok := explorerShardSortableFields[strings.ToLower(strings.TrimSpace(value))]; !ok {
		return fmt.Errorf("unsupported shard sort field %q", value)
	}
	return nil
}

var explorerShardFilterFields = map[string]bool{"index": true, "shard": true, "primary": true, "state": true, "docs": true, "store": true, "ip": true, "node": true, "unassigned_reason": true}
var explorerShardFilterOperators = map[string]bool{"eq": true, "neq": true, "contains": true, "gt": true, "gte": true, "lt": true, "lte": true, "in": true}

func ValidateExplorerShardFilters(filters []ExplorerShardFilter) error {
	for _, filter := range filters {
		if !explorerShardFilterFields[filter.Field] {
			return fmt.Errorf("unsupported shard filter field %q", filter.Field)
		}
		if !explorerShardFilterOperators[filter.Operator] {
			return fmt.Errorf("unsupported shard filter operator %q", filter.Operator)
		}
		if filter.Operator == "contains" && filter.Field != "index" && filter.Field != "node" && filter.Field != "ip" && filter.Field != "state" && filter.Field != "unassigned_reason" {
			return fmt.Errorf("contains is not supported for %q", filter.Field)
		}
		if (filter.Operator == "gt" || filter.Operator == "gte" || filter.Operator == "lt" || filter.Operator == "lte") && filter.Field != "docs" && filter.Field != "store" && filter.Field != "shard" {
			return fmt.Errorf("numeric comparison is not supported for %q", filter.Field)
		}
		if filter.Operator == "gt" || filter.Operator == "gte" || filter.Operator == "lt" || filter.Operator == "lte" {
			if _, err := strconv.ParseFloat(strings.TrimSpace(filter.Value), 64); err != nil {
				return fmt.Errorf("filter %q requires a numeric value", filter.Field)
			}
		}
		if filter.Operator == "in" && len(strings.Split(filter.Value, ",")) > 20 {
			return fmt.Errorf("too many values for in filter")
		}
	}
	return nil
}

func shardFilterValue(shard platformengine.Shard, field string) string {
	switch field {
	case "shard":
		return shard.Shard
	case "primary":
		return shard.Primary
	case "state":
		return shard.State
	case "docs":
		return shard.Docs
	case "store":
		return shard.Store
	case "ip":
		return shard.IP
	case "node":
		return shard.Node
	case "unassigned_reason":
		return shard.UnassignedReason
	default:
		return shard.Index
	}
}
func matchesExplorerShardFilter(shard platformengine.Shard, filter ExplorerShardFilter) bool {
	actual := shardFilterValue(shard, filter.Field)
	expected := filter.Value
	switch filter.Operator {
	case "eq":
		return strings.EqualFold(actual, expected)
	case "neq":
		return !strings.EqualFold(actual, expected)
	case "contains":
		return strings.Contains(strings.ToLower(actual), strings.ToLower(expected))
	case "in":
		for _, item := range strings.Split(expected, ",") {
			if strings.EqualFold(actual, strings.TrimSpace(item)) {
				return true
			}
		}
		return false
	case "gt", "gte", "lt", "lte":
		a, errA := strconv.ParseFloat(strings.TrimSpace(actual), 64)
		b, errB := strconv.ParseFloat(strings.TrimSpace(expected), 64)
		if errA != nil || errB != nil {
			return false
		}
		switch filter.Operator {
		case "gt":
			return a > b
		case "gte":
			return a >= b
		case "lt":
			return a < b
		default:
			return a <= b
		}
	}
	return false
}

func paginateExplorerShards(shards []platformengine.Shard, query ExplorerShardQuery) ExplorerShardPage {
	page := query.Page
	if page < 1 {
		page = 1
	}
	pageSize := query.PageSize
	if pageSize < 1 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}
	state := strings.ToUpper(strings.TrimSpace(query.State))
	needle := strings.ToLower(strings.TrimSpace(query.Query))
	filtered := make([]platformengine.Shard, 0, len(shards))
	for _, shard := range shards {
		if state != "" && state != "ALL" && strings.ToUpper(shard.State) != state {
			continue
		}
		matched := true
		for _, filter := range query.Filters {
			if !matchesExplorerShardFilter(shard, filter) {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		if needle != "" {
			text := strings.ToLower(strings.Join([]string{shard.Index, shard.Node, shard.State, shard.UnassignedReason, shard.IP, shard.Primary}, " "))
			if !strings.Contains(text, needle) {
				continue
			}
		}
		filtered = append(filtered, shard)
	}
	sortKey := normalizeExplorerShardSort(query.Sort)
	descending := strings.EqualFold(query.Order, "desc")
	value := func(shard platformengine.Shard) string {
		switch sortKey {
		case "shard":
			return shard.Shard
		case "primary":
			return shard.Primary
		case "state":
			return shard.State
		case "node":
			return shard.Node
		case "ip":
			return shard.IP
		case "docs":
			return shard.Docs
		case "store":
			return shard.Store
		case "unassigned_reason":
			return shard.UnassignedReason
		default:
			return shard.Index
		}
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		a, b := value(filtered[i]), value(filtered[j])
		comparison := 0
		if sortKey == "docs" || sortKey == "store" || sortKey == "shard" {
			av, aerr := strconv.ParseFloat(strings.TrimSpace(a), 64)
			bv, berr := strconv.ParseFloat(strings.TrimSpace(b), 64)
			if aerr == nil && berr == nil {
				if av < bv {
					comparison = -1
				} else if av > bv {
					comparison = 1
				}
			}
		}
		if comparison == 0 {
			comparison = strings.Compare(strings.ToLower(a), strings.ToLower(b))
		}
		if comparison == 0 {
			// Deterministic tie-breakers prevent records with equal primary sort values
			// from jumping between pages when the source iteration order changes.
			left, right := filtered[i], filtered[j]
			comparison = strings.Compare(strings.ToLower(left.Index), strings.ToLower(right.Index))
			if comparison == 0 {
				ls, _ := strconv.Atoi(left.Shard)
				rs, _ := strconv.Atoi(right.Shard)
				if ls < rs {
					comparison = -1
				} else if ls > rs {
					comparison = 1
				}
			}
			if comparison == 0 {
				comparison = strings.Compare(left.Primary, right.Primary)
			}
			if comparison == 0 {
				comparison = strings.Compare(strings.ToLower(left.Node), strings.ToLower(right.Node))
			}
			if comparison == 0 {
				comparison = strings.Compare(strings.ToLower(left.State), strings.ToLower(right.State))
			}
		}
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
	total := len(filtered)
	start := total
	if page-1 <= total/pageSize {
		start = (page - 1) * pageSize
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	items := append([]platformengine.Shard(nil), filtered[start:end]...)
	return ExplorerShardPage{Items: items, Total: total, Page: page, PageSize: pageSize}
}
func (s *Service) Nodes(ctx context.Context, id int64) ([]platformengine.Node, error) {
	cl, err := s.Client(id)
	if err != nil {
		return nil, err
	}
	if err := platformengine.RequireCapability(cl.Capabilities(), "node_metrics"); err != nil {
		return nil, err
	}
	return cl.Nodes(ctx)
}
