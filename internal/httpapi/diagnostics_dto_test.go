package httpapi

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDiagnosticScheduleRequestAssignsClusterFromRoute(t *testing.T) {
	var input diagnosticScheduleRequest
	if err := json.Unmarshal([]byte(`{"cluster_id":999,"enabled":true,"interval_seconds":300,"updated_at":"2020-01-01T00:00:00Z"}`), &input); err != nil {
		t.Fatal(err)
	}
	got := input.domain(7)
	if got.ClusterID != 7 || !got.Enabled || got.IntervalSeconds != 300 || !got.UpdatedAt.IsZero() {
		t.Fatalf("unexpected schedule domain model: %+v", got)
	}
}

func TestDiagnosticReviewAndInterventionRequestsDoNotAcceptPersistenceIdentity(t *testing.T) {
	var review diagnosticRootCauseReviewRequest
	if err := json.Unmarshal([]byte(`{"id":99,"cluster_id":88,"root_cause_id":"heap-pressure","kind":"jvm","outcome":"confirmed","predicted_confidence":0.8,"notes":"verified","reviewed_at":"2026-12-20T12:00:00Z"}`), &review); err != nil {
		t.Fatal(err)
	}
	reviewModel := review.domain()
	if reviewModel.ID != 0 || reviewModel.ClusterID != 0 || reviewModel.RootCauseID != "heap-pressure" || reviewModel.Outcome != "confirmed" {
		t.Fatalf("unexpected review domain model: %+v", reviewModel)
	}

	var intervention diagnosticInterventionRequest
	if err := json.Unmarshal([]byte(`{"id":99,"cluster_id":88,"root_cause_id":"heap-pressure","title":"Reduce search concurrency","action":"changed setting","occurred_at":"2026-12-20T12:00:00Z","control_node_ids":["node-b"],"confounders":{"deploy":"none"}}`), &intervention); err != nil {
		t.Fatal(err)
	}
	interventionModel := intervention.domain()
	if interventionModel.ID != 0 || interventionModel.ClusterID != 0 || interventionModel.RootCauseID != "heap-pressure" || len(interventionModel.ControlNodeIDs) != 1 {
		t.Fatalf("unexpected intervention domain model: %+v", interventionModel)
	}
	if !interventionModel.OccurredAt.Equal(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected intervention timestamp: %s", interventionModel.OccurredAt)
	}
}

func TestDiagnosticRuleConfigRequestMapsSettings(t *testing.T) {
	var input diagnosticRuleConfigRequest
	if err := json.Unmarshal([]byte(`{"cluster_id":99,"rules":{"JVM_HEAP_HIGH":{"enabled":true,"thresholds":{"warning":75,"critical":90}}}}`), &input); err != nil {
		t.Fatal(err)
	}
	got := input.domain()
	setting, ok := got.Rules["JVM_HEAP_HIGH"]
	if got.ClusterID != 0 || !ok || !setting.Enabled || setting.Thresholds["critical"] != 90 {
		t.Fatalf("unexpected rule config domain model: %+v", got)
	}
}
