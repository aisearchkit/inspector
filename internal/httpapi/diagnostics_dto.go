package httpapi

import (
	"time"

	"github.com/aisearchkit/inspector/internal/domain"
)

// Diagnostic request DTOs keep client-controlled fields separate from persisted
// domain records. Cluster and record identifiers are always assigned server-side.
type diagnosticScheduleRequest struct {
	Enabled         bool `json:"enabled"`
	IntervalSeconds int  `json:"interval_seconds"`
}

func (r diagnosticScheduleRequest) domain(clusterID int64) domain.DiagnosticScheduleConfig {
	return domain.DiagnosticScheduleConfig{ClusterID: clusterID, Enabled: r.Enabled, IntervalSeconds: r.IntervalSeconds}
}

type diagnosticRootCauseReviewRequest struct {
	RootCauseID         string    `json:"root_cause_id"`
	Kind                string    `json:"kind"`
	Outcome             string    `json:"outcome"`
	PredictedConfidence float64   `json:"predicted_confidence"`
	Notes               string    `json:"notes"`
	ReviewedAt          time.Time `json:"reviewed_at"`
}

func (r diagnosticRootCauseReviewRequest) domain() domain.DiagnosticRootCauseReview {
	return domain.DiagnosticRootCauseReview{
		RootCauseID: r.RootCauseID, Kind: r.Kind, Outcome: r.Outcome,
		PredictedConfidence: r.PredictedConfidence, Notes: r.Notes, ReviewedAt: r.ReviewedAt,
	}
}

type diagnosticInterventionRequest struct {
	RootCauseID    string            `json:"root_cause_id"`
	OccurredAt     time.Time         `json:"occurred_at"`
	Title          string            `json:"title"`
	Action         string            `json:"action"`
	Notes          string            `json:"notes"`
	ControlNodeIDs []string          `json:"control_node_ids"`
	Confounders    map[string]string `json:"confounders"`
}

func (r diagnosticInterventionRequest) domain() domain.DiagnosticIntervention {
	return domain.DiagnosticIntervention{
		RootCauseID: r.RootCauseID, OccurredAt: r.OccurredAt, Title: r.Title,
		Action: r.Action, Notes: r.Notes, ControlNodeIDs: r.ControlNodeIDs, Confounders: r.Confounders,
	}
}

type diagnosticRuleSettingRequest struct {
	Enabled    bool               `json:"enabled"`
	Thresholds map[string]float64 `json:"thresholds"`
}

type diagnosticRuleConfigRequest struct {
	Rules map[string]diagnosticRuleSettingRequest `json:"rules"`
}

func (r diagnosticRuleConfigRequest) domain() domain.DiagnosticRuleConfig {
	config := domain.DiagnosticRuleConfig{Rules: make(map[string]domain.DiagnosticRuleSetting, len(r.Rules))}
	for code, setting := range r.Rules {
		config.Rules[code] = domain.DiagnosticRuleSetting{Enabled: setting.Enabled, Thresholds: setting.Thresholds}
	}
	return config
}
