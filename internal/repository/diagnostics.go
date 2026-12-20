package repository

import (
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

type DiagnosticsRepository interface {
	SaveDiagnosticRun(domain.DiagnosticRun) (domain.DiagnosticRun, error)
	ListDiagnosticRuns(int64, int) ([]domain.DiagnosticRun, error)
	DeleteDiagnosticRuns(int64) error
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

type DiagnosticAlertRepository interface {
	ReconcileDiagnosticAlerts(clusterID int64, findings []domain.DiagnosticFinding, at time.Time, pendingObservations int, dataQualityStatus string) ([]domain.DiagnosticAlertEvent, error)
	ListDiagnosticAlerts(clusterID int64, state string, limit int) ([]domain.DiagnosticAlert, error)
	ListDiagnosticAlertEvents(clusterID int64, limit int) ([]domain.DiagnosticAlertEvent, error)
}
