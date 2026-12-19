package cluster

import (
	"testing"

	"github.com/aisearchkit/inspector/internal/domain"
	"github.com/aisearchkit/inspector/internal/repository"
)

type noClusters struct{}

func (noClusters) ListClusters() ([]domain.Cluster, error) { return nil, nil }
func (noClusters) GetCluster(int64) (domain.Cluster, error) {
	return domain.Cluster{}, repository.ErrNotFound
}
func (noClusters) SaveCluster(c domain.Cluster) (domain.Cluster, error) { return c, nil }
func (noClusters) DeleteCluster(int64) error                            { return nil }

func TestCreateValidatesNameBeforeNetwork(t *testing.T) {
	_, err := New(noClusters{}).Create(domain.Cluster{Endpoint: "http://127.0.0.1:9200"})
	if err == nil || err.Error() != "name is required" {
		t.Fatalf("expected name validation error, got %v", err)
	}
}
