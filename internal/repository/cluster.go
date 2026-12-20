package repository

import "github.com/aisearchkit/inspector/internal/domain"

type ClusterRepository interface {
	ListClusters() ([]domain.Cluster, error)
	GetCluster(int64) (domain.Cluster, error)
	SaveCluster(domain.Cluster) (domain.Cluster, error)
	DeleteCluster(int64) error
}
