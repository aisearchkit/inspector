package repository

import (
	"github.com/aisearchkit/inspector/internal/datagrid"
	"github.com/aisearchkit/inspector/internal/domain"
)

type DevToolsRepository interface {
	SaveDevtoolsEntry(domain.DevtoolsEntry) (domain.DevtoolsEntry, error)
	ListDevtoolsHistory(int64) ([]domain.DevtoolsEntry, error)
	ListDevtoolsHistoryPage(int64, datagrid.Query) (datagrid.Page[domain.DevtoolsEntry], error)
	SaveOperationAudit(domain.OperationAudit) (domain.OperationAudit, error)
	ListOperationAudit(int64) ([]domain.OperationAudit, error)
	ListOperationAuditPage(int64, datagrid.Query) (datagrid.Page[domain.OperationAudit], error)
}
