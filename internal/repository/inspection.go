package repository

import (
	"github.com/aisearchkit/inspector/internal/datagrid"
	"github.com/aisearchkit/inspector/internal/domain"
)

type InspectionRepository interface {
	SaveInspection(domain.Inspection) (domain.Inspection, error)
	ListInspections(int64) ([]domain.Inspection, error)
	ListInspectionsPage(int64, datagrid.Query) (datagrid.Page[domain.Inspection], error)
}
