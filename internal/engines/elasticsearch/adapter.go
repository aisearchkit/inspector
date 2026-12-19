// Package elasticsearch implements the Elasticsearch adapter over the shared platform transport.
// Product-specific endpoint and response policies belong here as compatibility evidence is added.
package elasticsearch

import (
	"github.com/aisearchkit/inspector/internal/domain"
	"github.com/aisearchkit/inspector/internal/engines/compat"
	"github.com/aisearchkit/inspector/internal/platform/engine"
)

type Adapter struct{ *compat.Client }

// endpointProfile is owned by this product adapter. It intentionally starts
// from the common REST baseline; product-specific deviations must be backed
// by versioned fixtures or live contract evidence before changing these paths.
func endpointProfile() compat.Endpoints {
	paths := compat.DefaultEndpoints()
	return paths
}

func New(cluster domain.Cluster) (*Adapter, error) {
	cluster.Engine = string(engine.Elasticsearch)
	client, err := compat.NewWithEndpoints(cluster, endpointProfile())
	if err != nil {
		return nil, err
	}
	return &Adapter{Client: client}, nil
}

// Capabilities reports operations implemented by this adapter's current REST
// contract. It is implementation metadata, not a release or live-cluster certification.
func (a *Adapter) Capabilities() engine.Capabilities {
	return engine.Capabilities{
		ClusterHealth:      true,
		NodeMetrics:        true,
		IndexInventory:     true,
		IndexDetails:       true,
		ShardInventory:     true,
		AllocationExplain:  true,
		RecoveryInventory:  true,
		ClusterSettings:    true,
		PerformanceSamples: true,
		DevTools:           true,
	}
}

func init() {
	if err := engine.Register(engine.Elasticsearch, func(cluster domain.Cluster) (engine.EngineAdapter, error) { return New(cluster) }); err != nil {
		panic(err)
	}
}

var _ engine.EngineAdapter = (*Adapter)(nil)
