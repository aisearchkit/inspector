package repository

import (
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

// PerformanceRepository is a time-series port; its implementation is not a
// relational persistence adapter and must not be backed by the metadata DB.
type PerformanceRepository interface {
	SavePerformanceSamples([]domain.PerformanceSample) error
	ListPerformanceSamples(clusterID int64, since time.Time) ([]domain.PerformanceSample, error)
}
