package repository

import (
	"github.com/aisearchkit/inspector/internal/datagrid"
	"github.com/aisearchkit/inspector/internal/domain"
)

// DiagnosticPageRepository exposes bounded, server-side diagnostic history queries.
type DiagnosticPageRepository interface {
	ListDiagnosticRunsPage(int64, datagrid.Query) (datagrid.Page[domain.DiagnosticRun], error)
	ListDiagnosticInterventionsPage(int64, datagrid.Query) (datagrid.Page[domain.DiagnosticIntervention], error)
	ListDiagnosticAlertsPage(int64, datagrid.Query) (datagrid.Page[domain.DiagnosticAlert], error)
	ListDiagnosticAlertEventsPage(int64, datagrid.Query) (datagrid.Page[domain.DiagnosticAlertEvent], error)
	ListNotificationDeliveriesPage(int64, datagrid.Query) (datagrid.Page[domain.NotificationDelivery], error)
	ListDiagnosticRootCauseReviewsPage(int64, datagrid.Query) (datagrid.Page[domain.DiagnosticRootCauseReview], error)
}
