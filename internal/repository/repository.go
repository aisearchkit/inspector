// Package repository defines persistence ports consumed by application services.
package repository

import "errors"

var ErrNotFound = errors.New("repository: record not found")

// Repository is the aggregate persistence contract retained for adapters and
// integration tests. Application services depend on the narrower interfaces.
type Repository interface {
	ClusterRepository
	InspectionRepository
	DiagnosticsRepository
	DevToolsRepository
}
