package repository

import "github.com/aisearchkit/inspector/internal/domain"

type DevToolsRepository interface {
	SaveDevtoolsEntry(domain.DevtoolsEntry) (domain.DevtoolsEntry, error)
	ListDevtoolsHistory(int64) ([]domain.DevtoolsEntry, error)
	SaveOperationAudit(domain.OperationAudit) (domain.OperationAudit, error)
	ListOperationAudit(int64) ([]domain.OperationAudit, error)
}
