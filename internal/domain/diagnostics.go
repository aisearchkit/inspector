package domain

import (
	"encoding/json"
	"time"
)

type DiagnosticSeverity string

const (
	DiagnosticCritical DiagnosticSeverity = "critical"
	DiagnosticWarning  DiagnosticSeverity = "warning"
	DiagnosticInfo     DiagnosticSeverity = "info"
)

type DiagnosticEvidence struct {
	ID         string         `json:"id,omitempty"`
	Source     string         `json:"source"`
	EntityID   string         `json:"entity_id,omitempty"`
	ObservedAt time.Time      `json:"observed_at"`
	Status     string         `json:"status,omitempty"`
	Strength   string         `json:"strength,omitempty"`
	Freshness  string         `json:"freshness,omitempty"`
	Values     map[string]any `json:"values"`
}

type DiagnosticEntity struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	ParentID string `json:"parent_id,omitempty"`
}

type DiagnosticEntityEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

type DiagnosticCorrelation struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	EntityIDs   []string  `json:"entity_ids"`
	EvidenceIDs []string  `json:"evidence_ids"`
	WindowStart time.Time `json:"window_start,omitempty"`
	WindowEnd   time.Time `json:"window_end,omitempty"`
	Strength    string    `json:"strength"`
	Causal      bool      `json:"causal"`
	Explanation string    `json:"explanation"`
}

type DiagnosticDataQuality struct {
	Source  string    `json:"source"`
	Status  string    `json:"status"`
	Message string    `json:"message,omitempty"`
	At      time.Time `json:"at,omitempty"`
}

type DiagnosticEvidenceGraph struct {
	Entities     []DiagnosticEntity      `json:"entities"`
	Edges        []DiagnosticEntityEdge  `json:"edges"`
	Evidence     []DiagnosticEvidence    `json:"evidence"`
	Correlations []DiagnosticCorrelation `json:"correlations"`
	DataQuality  []DiagnosticDataQuality `json:"data_quality"`
}

type DiagnosticFinding struct {
	MessageCode    string               `json:"message_code,omitempty"`
	MessageParams  map[string]any       `json:"message_params,omitempty"`
	ID             string               `json:"id"`
	Code           string               `json:"code"`
	Category       string               `json:"category"`
	Severity       DiagnosticSeverity   `json:"severity"`
	Title          string               `json:"title"`
	Summary        string               `json:"summary"`
	RootCause      string               `json:"root_cause"`
	Recommendation string               `json:"recommendation"`
	Confidence     string               `json:"confidence"`
	Evidence       []DiagnosticEvidence `json:"evidence"`
	EvidenceRefs   []string             `json:"evidence_refs,omitempty"`
}

type DiagnosticCollectionIssue struct {
	Source     string    `json:"source"`
	Message    string    `json:"message"`
	ObservedAt time.Time `json:"observed_at"`
}

type DiagnosticRootCause struct {
	MessageCode              string                      `json:"message_code,omitempty"`
	MessageParams            map[string]any              `json:"message_params,omitempty"`
	ID                       string                      `json:"id"`
	Kind                     string                      `json:"kind"`
	Title                    string                      `json:"title"`
	Description              string                      `json:"description"`
	Causal                   bool                        `json:"causal"`
	RelationshipType         string                      `json:"relationship_type"`
	Confidence               float64                     `json:"confidence"`
	ConfidenceLabel          string                      `json:"confidence_label"`
	ConfidenceFactors        DiagnosticConfidenceFactors `json:"confidence_factors"`
	FindingIDs               []string                    `json:"finding_ids"`
	CorrelationIDs           []string                    `json:"correlation_ids"`
	SupportingEvidenceIDs    []string                    `json:"supporting_evidence_ids"`
	ContradictingEvidenceIDs []string                    `json:"contradicting_evidence_ids"`
	Impact                   []DiagnosticImpact          `json:"impact"`
}

type DiagnosticConfidenceFactors struct {
	DirectEvidence        int     `json:"direct_evidence"`
	IndirectEvidence      int     `json:"indirect_evidence"`
	TemporalEvidence      int     `json:"temporal_evidence"`
	DataQualityCoverage   float64 `json:"data_quality_coverage"`
	ContradictingEvidence int     `json:"contradicting_evidence"`
	MissingSources        int     `json:"missing_sources"`
	FailedSources         int     `json:"failed_sources"`
	StaleEvidence         int     `json:"stale_evidence"`
}

type DiagnosticImpact struct {
	EntityID   string `json:"entity_id"`
	EntityType string `json:"entity_type"`
	EntityName string `json:"entity_name"`
	Relation   string `json:"relation"`
}

type DiagnosticRecommendation struct {
	MessageCode   string         `json:"message_code,omitempty"`
	MessageParams map[string]any `json:"message_params,omitempty"`
	ID            string         `json:"id"`
	RootCauseIDs  []string       `json:"root_cause_ids"`
	FindingIDs    []string       `json:"finding_ids"`
	Title         string         `json:"title"`
	Action        string         `json:"action"`
	Risk          string         `json:"risk"`
	Verification  string         `json:"verification"`
}

type DiagnosticReport struct {
	ClusterID            int64                           `json:"cluster_id"`
	GeneratedAt          time.Time                       `json:"generated_at"`
	Findings             []DiagnosticFinding             `json:"findings"`
	CollectionIssues     []DiagnosticCollectionIssue     `json:"collection_issues,omitempty"`
	EvidenceGraph        DiagnosticEvidenceGraph         `json:"evidence_graph"`
	RootCauses           []DiagnosticRootCause           `json:"root_causes"`
	Recommendations      []DiagnosticRecommendation      `json:"recommendations"`
	RootCauseValidations []DiagnosticRootCauseValidation `json:"root_cause_validations"`
	Summary              DiagnosticSummary               `json:"summary"`
}

type DiagnosticRootCauseValidation struct {
	RootCauseID            string                         `json:"root_cause_id"`
	Status                 string                         `json:"status"`
	FirstSeenAt            time.Time                      `json:"first_seen_at,omitempty"`
	LastSeenAt             time.Time                      `json:"last_seen_at,omitempty"`
	DurationSeconds        float64                        `json:"duration_seconds"`
	ActiveDurationSeconds  float64                        `json:"active_duration_seconds"`
	MetricObservationCount int                            `json:"metric_observation_count"`
	MetricWindowStart      time.Time                      `json:"metric_window_start,omitempty"`
	MetricWindowEnd        time.Time                      `json:"metric_window_end,omitempty"`
	MetricPersistent       bool                           `json:"metric_persistent"`
	ObservationCount       int                            `json:"observation_count"`
	ObservationCoverage    float64                        `json:"observation_coverage"`
	HistoricalSupport      float64                        `json:"historical_support"`
	HistoricalConfidence   float64                        `json:"historical_confidence"`
	MetricChanges          []DiagnosticMetricChange       `json:"metric_changes"`
	Interventions          []DiagnosticInterventionResult `json:"interventions"`
	CausalAssessment       string                         `json:"causal_assessment"`
	Limitations            []string                       `json:"limitations"`
}

type DiagnosticMetricChange struct {
	Metric        string  `json:"metric"`
	Before        float64 `json:"before"`
	After         float64 `json:"after"`
	Delta         float64 `json:"delta"`
	DeltaPercent  float64 `json:"delta_percent"`
	SamplesBefore int     `json:"samples_before"`
	SamplesAfter  int     `json:"samples_after"`
	Status        string  `json:"status"`
}

type DiagnosticIntervention struct {
	ID             int64             `json:"id"`
	ClusterID      int64             `json:"cluster_id"`
	RootCauseID    string            `json:"root_cause_id"`
	OccurredAt     time.Time         `json:"occurred_at"`
	Title          string            `json:"title"`
	Action         string            `json:"action"`
	Notes          string            `json:"notes,omitempty"`
	ControlNodeIDs []string          `json:"control_node_ids,omitempty"`
	Confounders    map[string]string `json:"confounders,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
}

type DiagnosticInterventionResult struct {
	InterventionID       int64                    `json:"intervention_id"`
	Title                string                   `json:"title"`
	Action               string                   `json:"action"`
	OccurredAt           time.Time                `json:"occurred_at"`
	BeforeSamples        int                      `json:"before_samples"`
	AfterSamples         int                      `json:"after_samples"`
	ControlBeforeSamples int                      `json:"control_before_samples"`
	ControlAfterSamples  int                      `json:"control_after_samples"`
	MetricChanges        []DiagnosticMetricChange `json:"metric_changes"`
	ITS                  []DiagnosticITSMetric    `json:"its"`
	Confounders          map[string]string        `json:"confounders,omitempty"`
	Assessment           string                   `json:"assessment"`
}

type DiagnosticITSMetric struct {
	Metric                  string  `json:"metric"`
	PreSlopePerMinute       float64 `json:"pre_slope_per_minute"`
	PostSlopePerMinute      float64 `json:"post_slope_per_minute"`
	LevelChange             float64 `json:"level_change"`
	ControlLevelChange      float64 `json:"control_level_change,omitempty"`
	DifferenceInDifferences float64 `json:"difference_in_differences,omitempty"`
	PreSamples              int     `json:"pre_samples"`
	PostSamples             int     `json:"post_samples"`
	ControlPreSamples       int     `json:"control_pre_samples"`
	ControlPostSamples      int     `json:"control_post_samples"`
	Status                  string  `json:"status"`
}

type DiagnosticRootCauseReview struct {
	ID                  int64     `json:"id"`
	ClusterID           int64     `json:"cluster_id"`
	RootCauseID         string    `json:"root_cause_id"`
	Kind                string    `json:"kind"`
	Outcome             string    `json:"outcome"`
	PredictedConfidence float64   `json:"predicted_confidence"`
	Notes               string    `json:"notes,omitempty"`
	ReviewedAt          time.Time `json:"reviewed_at"`
	CreatedAt           time.Time `json:"created_at"`
}

type DiagnosticKnowledgeEntry struct {
	Kind                     string                     `json:"kind"`
	ReviewCount              int                        `json:"review_count"`
	ConfirmedCount           int                        `json:"confirmed_count"`
	RejectedCount            int                        `json:"rejected_count"`
	MeanPredictedConfidence  float64                    `json:"mean_predicted_confidence"`
	ObservedConfirmationRate float64                    `json:"observed_confirmation_rate"`
	BrierScore               float64                    `json:"brier_score"`
	CalibrationStatus        string                     `json:"calibration_status"`
	CalibrationBins          []DiagnosticCalibrationBin `json:"calibration_bins"`
}

type DiagnosticCalibrationBin struct {
	Range                    string  `json:"range"`
	Count                    int     `json:"count"`
	MeanPredictedConfidence  float64 `json:"mean_predicted_confidence"`
	ObservedConfirmationRate float64 `json:"observed_confirmation_rate"`
	BrierScore               float64 `json:"brier_score"`
}

type DiagnosticSummary struct {
	Critical int `json:"critical"`
	Warning  int `json:"warning"`
	Info     int `json:"info"`
}

// DiagnosticRuleConfig is persisted per cluster. Threshold keys are rule-specific.
type DiagnosticRuleConfig struct {
	ClusterID int64                            `json:"cluster_id"`
	Rules     map[string]DiagnosticRuleSetting `json:"rules"`
	UpdatedAt time.Time                        `json:"updated_at"`
}
type DiagnosticRuleSetting struct {
	Enabled    bool               `json:"enabled"`
	Thresholds map[string]float64 `json:"thresholds,omitempty"`
}
type DiagnosticRun struct {
	ID           int64             `json:"id"`
	ClusterID    int64             `json:"cluster_id"`
	GeneratedAt  time.Time         `json:"generated_at"`
	FindingCount int               `json:"finding_count"`
	Summary      DiagnosticSummary `json:"summary"`
	Report       json.RawMessage   `json:"report"`
}

// DiagnosticAlert is the durable lifecycle record for one rule/entity pair.
type DiagnosticAlert struct {
	ID                int64              `json:"id"`
	ClusterID         int64              `json:"cluster_id"`
	DedupeKey         string             `json:"dedupe_key"`
	RuleCode          string             `json:"rule_code"`
	EntityID          string             `json:"entity_id,omitempty"`
	Severity          DiagnosticSeverity `json:"severity"`
	Title             string             `json:"title"`
	Summary           string             `json:"summary"`
	Recommendation    string             `json:"recommendation,omitempty"`
	DataQualityStatus string             `json:"data_quality_status"`
	State             string             `json:"state"`
	PendingCount      int                `json:"pending_count"`
	FirstSeenAt       time.Time          `json:"first_seen_at"`
	LastSeenAt        time.Time          `json:"last_seen_at"`
	FiredAt           *time.Time         `json:"fired_at,omitempty"`
	ResolvedAt        *time.Time         `json:"resolved_at,omitempty"`
	UpdatedAt         time.Time          `json:"updated_at"`
}

type DiagnosticAlertEvent struct {
	ID                int64              `json:"id"`
	AlertID           int64              `json:"alert_id"`
	ClusterID         int64              `json:"cluster_id"`
	DedupeKey         string             `json:"dedupe_key"`
	Transition        string             `json:"transition"`
	OccurredAt        time.Time          `json:"occurred_at"`
	Summary           string             `json:"summary"`
	Severity          DiagnosticSeverity `json:"severity"`
	Title             string             `json:"title"`
	EntityID          string             `json:"entity_id,omitempty"`
	Recommendation    string             `json:"recommendation,omitempty"`
	DataQualityStatus string             `json:"data_quality_status"`
	WindowStart       time.Time          `json:"window_start"`
	WindowEnd         time.Time          `json:"window_end"`
}

type NotificationDelivery struct {
	ID                int64              `json:"id"`
	EventID           int64              `json:"event_id"`
	ClusterID         int64              `json:"cluster_id"`
	DedupeKey         string             `json:"dedupe_key"`
	Transition        string             `json:"transition"`
	Summary           string             `json:"summary"`
	Severity          DiagnosticSeverity `json:"severity"`
	Title             string             `json:"title"`
	EntityID          string             `json:"entity_id,omitempty"`
	Recommendation    string             `json:"recommendation,omitempty"`
	DataQualityStatus string             `json:"data_quality_status"`
	WindowStart       time.Time          `json:"window_start"`
	WindowEnd         time.Time          `json:"window_end"`
	Status            string             `json:"status"`
	Attempts          int                `json:"attempts"`
	NextAttemptAt     time.Time          `json:"next_attempt_at"`
	LastError         string             `json:"last_error,omitempty"`
	CreatedAt         time.Time          `json:"created_at"`
	UpdatedAt         time.Time          `json:"updated_at"`
}

type DiagnosticScheduleConfig struct {
	ClusterID       int64     `json:"cluster_id"`
	Enabled         bool      `json:"enabled"`
	IntervalSeconds int       `json:"interval_seconds"`
	UpdatedAt       time.Time `json:"updated_at,omitempty"`
}
