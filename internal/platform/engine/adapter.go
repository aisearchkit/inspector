package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

// Capabilities describes supported operations, not inferred product branding.
// EngineAdapters must only advertise features they can execute for the connected cluster.
type Capabilities struct {
	ClusterHealth      bool `json:"cluster_health"`
	NodeMetrics        bool `json:"node_metrics"`
	IndexInventory     bool `json:"index_inventory"`
	IndexDetails       bool `json:"index_details"`
	ShardInventory     bool `json:"shard_inventory"`
	AllocationExplain  bool `json:"allocation_explain"`
	RecoveryInventory  bool `json:"recovery_inventory"`
	ClusterSettings    bool `json:"cluster_settings"`
	PerformanceSamples bool `json:"performance_samples"`
	DevTools           bool `json:"devtools"`
}

// EngineAdapter is the application-facing contract implemented by each search engine.
// Return types are normalized platform models; vendor-specific wire DTOs stay in adapters.
type EngineAdapter interface {
	Test(context.Context) (map[string]any, error)
	Capabilities() Capabilities
	Overview(context.Context) (Overview, error)
	Indices(context.Context) ([]Index, error)
	IndexDetail(context.Context, string) (IndexDetail, error)
	Explorer(context.Context) (Explorer, error)
	Nodes(context.Context) ([]Node, error)
	AllocationExplain(context.Context, string, int, bool) (AllocationExplain, error)
	PerformanceSamples(context.Context, int64, time.Time) ([]domain.PerformanceSample, error)
	Execute(context.Context, string, string, string) (int, string, time.Duration, error)
}

type Factory func(domain.Cluster) (EngineAdapter, error)

type Registry struct {
	mu        sync.RWMutex
	factories map[Distribution]Factory
}

func NewRegistry() *Registry { return &Registry{factories: make(map[Distribution]Factory)} }

func (r *Registry) Register(distribution Distribution, factory Factory) error {
	if distribution == "" || factory == nil {
		return fmt.Errorf("a supported distribution and adapter factory are required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.factories[distribution]; exists {
		return fmt.Errorf("adapter for %s is already registered", distribution)
	}
	r.factories[distribution] = factory
	return nil
}

func (r *Registry) New(cluster domain.Cluster) (EngineAdapter, error) {
	distribution := Distribution(cluster.Engine)
	if distribution == "" || distribution == "auto" {
		distribution = Identify(map[string]any{"version": map[string]any{"distribution": cluster.Distribution}}).Distribution
	}
	r.mu.RLock()
	factory := r.factories[distribution]
	if factory == nil && distribution == Unknown {
		factory = r.factories[Unknown]
	}
	r.mu.RUnlock()
	if factory == nil {
		return nil, fmt.Errorf("no adapter registered for search engine %q", distribution)
	}
	adapter, err := factory(cluster)
	if err != nil {
		return nil, err
	}
	if adapter == nil {
		return nil, fmt.Errorf("adapter factory for %s returned nil", distribution)
	}
	return adapter, nil
}

var DefaultRegistry = NewRegistry()

func Register(distribution Distribution, factory Factory) error {
	return DefaultRegistry.Register(distribution, factory)
}

func NewEngineAdapter(cluster domain.Cluster) (EngineAdapter, error) {
	return DefaultRegistry.New(cluster)
}

var ErrUnsupportedCapability = errors.New("search engine capability is unsupported")

// RequireCapability gives use cases a consistent, typed failure when an
// adapter does not implement an operation for the connected distribution.
func RequireCapability(caps Capabilities, name string) error {
	supported := false
	switch name {
	case "cluster_health":
		supported = caps.ClusterHealth
	case "node_metrics":
		supported = caps.NodeMetrics
	case "index_inventory":
		supported = caps.IndexInventory
	case "index_details":
		supported = caps.IndexDetails
	case "shard_inventory":
		supported = caps.ShardInventory
	case "allocation_explain":
		supported = caps.AllocationExplain
	case "recovery_inventory":
		supported = caps.RecoveryInventory
	case "cluster_settings":
		supported = caps.ClusterSettings
	case "performance_samples":
		supported = caps.PerformanceSamples
	case "devtools":
		supported = caps.DevTools
	default:
		return fmt.Errorf("unknown search engine capability %q", name)
	}
	if !supported {
		return fmt.Errorf("%w: %s", ErrUnsupportedCapability, name)
	}
	return nil
}
