// Package repository defines persistence ports consumed by application services.
package repository

import (
	"errors"
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

var ErrNotFound = errors.New("repository: record not found")

type ClusterRepository interface {
	ListClusters() ([]domain.Cluster, error)
	GetCluster(int64) (domain.Cluster, error)
	SaveCluster(domain.Cluster) (domain.Cluster, error)
	DeleteCluster(int64) error
}
type InspectionRepository interface {
	SaveInspection(domain.Inspection) (domain.Inspection, error)
	ListInspections(int64) ([]domain.Inspection, error)
}
type DiagnosticsRepository interface {
	SaveDiagnosticRun(domain.DiagnosticRun) (domain.DiagnosticRun, error)
	ListDiagnosticRuns(int64, int) ([]domain.DiagnosticRun, error)
	GetDiagnosticRun(int64, int64) (domain.DiagnosticRun, error)
	GetDiagnosticRuleConfig(int64) (domain.DiagnosticRuleConfig, error)
	SaveDiagnosticRuleConfig(domain.DiagnosticRuleConfig) (domain.DiagnosticRuleConfig, error)
	SaveDiagnosticIntervention(domain.DiagnosticIntervention) (domain.DiagnosticIntervention, error)
	ListDiagnosticInterventions(clusterID int64, rootCauseID string) ([]domain.DiagnosticIntervention, error)
	SaveDiagnosticRootCauseReview(domain.DiagnosticRootCauseReview) (domain.DiagnosticRootCauseReview, error)
	ListDiagnosticRootCauseReviews(clusterID int64) ([]domain.DiagnosticRootCauseReview, error)
}
type DiagnosticScheduleRepository interface {
	GetDiagnosticScheduleConfig(int64) (domain.DiagnosticScheduleConfig, error)
	ListDiagnosticScheduleConfigs() ([]domain.DiagnosticScheduleConfig, error)
	SaveDiagnosticScheduleConfig(domain.DiagnosticScheduleConfig) (domain.DiagnosticScheduleConfig, error)
}

type NotificationRepository interface {
	ListDueNotificationDeliveries(time.Time, int) ([]domain.NotificationDelivery, error)
	UpdateNotificationDelivery(domain.NotificationDelivery) error
	ListNotificationDeliveries(int64, int) ([]domain.NotificationDelivery, error)
}

type DiagnosticAlertRepository interface {
	ReconcileDiagnosticAlerts(clusterID int64, findings []domain.DiagnosticFinding, at time.Time, pendingObservations int, dataQualityStatus string) ([]domain.DiagnosticAlertEvent, error)
	ListDiagnosticAlerts(clusterID int64, state string, limit int) ([]domain.DiagnosticAlert, error)
	ListDiagnosticAlertEvents(clusterID int64, limit int) ([]domain.DiagnosticAlertEvent, error)
}

type DevToolsRepository interface {
	SaveDevtoolsEntry(domain.DevtoolsEntry) (domain.DevtoolsEntry, error)
	ListDevtoolsHistory(int64) ([]domain.DevtoolsEntry, error)
	SaveOperationAudit(domain.OperationAudit) (domain.OperationAudit, error)
	ListOperationAudit(int64) ([]domain.OperationAudit, error)
}

// PerformanceRepository is a time-series port; its implementation is not a
// relational persistence adapter and must not be backed by the metadata DB.
type PerformanceRepository interface {
	SavePerformanceSamples([]domain.PerformanceSample) error
	ListPerformanceSamples(clusterID int64, since time.Time) ([]domain.PerformanceSample, error)
}
type Repository interface {
	ClusterRepository
	InspectionRepository
	DiagnosticsRepository
	DevToolsRepository
}
