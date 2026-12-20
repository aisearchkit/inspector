package repository

import "github.com/aisearchkit/inspector/internal/domain"

type InspectionRepository interface {
	SaveInspection(domain.Inspection) (domain.Inspection, error)
	ListInspections(int64) ([]domain.Inspection, error)
}
