package appservice

import (
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestRuntimeCatalogProxyConnectRejectionLearnsOnlyTargetPathDialFailure(t *testing.T) {
	// Same strong target-local positive, now public scoped consent and opaque
	// returned-flow custody. Trusted Core test-port classification is not proof
	// of real Native HTTPConnectError authenticity; that has its own socket gate.
	scopedConnectOriginalPositive(t)
}

func TestRuntimeCatalogProxyConnectAmbiguousOrCancelledFactsDoNotLearnFailure(t *testing.T) {
	svc, req, _, _ := runtimeCatalogTestFixture(t)
	initial := runtimeCatalogTestBuild(t, svc, req)
	tests := []struct {
		name   string
		mutate func(*RuntimeTargetEvent)
		want   routing.TargetEvidenceOutcome
	}{
		{"auth_407_unknown", func(e *RuntimeTargetEvent) { e.FailureKind = "other" }, routing.TargetEvidenceUnknown},
		{"method_405_unknown", func(e *RuntimeTargetEvent) { e.FailureKind = "other" }, routing.TargetEvidenceUnknown},
		{"ordinary_http_text", func(e *RuntimeTargetEvent) { e.FailureKind = "503 Service Unavailable" }, routing.TargetEvidenceUnknown},
		{"context_deadline", func(e *RuntimeTargetEvent) { e.ContextState = "deadline" }, routing.TargetEvidenceUnknown},
		{"dial_deadline", func(e *RuntimeTargetEvent) { e.DialOutcome = "deadline" }, routing.TargetEvidenceUnknown},
		{"close_requested", func(e *RuntimeTargetEvent) { e.ConnectionCloseRequested = true }, routing.TargetEvidenceUnknown},
		{"hedge_loser", func(e *RuntimeTargetEvent) { e.CancellationReason = "hedge_loser" }, routing.TargetEvidenceCancelled},
		{"caller_cancelled", func(e *RuntimeTargetEvent) { e.ContextState = "cancelled" }, routing.TargetEvidenceCancelled},
		{"loser_closed", func(e *RuntimeTargetEvent) { e.Disposition = "late_connection_closed" }, routing.TargetEvidenceCancelled},
	}
	want := make(map[string]routing.TargetEvidenceOutcome, len(tests))
	events := make([]RuntimeTargetEvent, 0, len(tests))
	for index, tc := range tests {
		event := runtimeCatalogTestEvent(t, initial, 0, "a.example", "AUTO", tc.name, "failed", 1_000_010+int64(index)*10)
		event.FailureKind = "proxy_connect_rejected"
		tc.mutate(&event)
		events = append(events, event)
		want[event.AttemptID] = tc.want
	}
	result := runtimeCatalogTestReport(t, svc, req, 1_000_200, events...)
	if result.AcceptedCount != uint32(len(tests)) || result.RejectedCount != 0 {
		t.Fatalf("ambiguous raw facts should remain visible: %+v", result)
	}
	records := svc.stateStore().state.RuntimeTargetLearning.Snapshot.Records
	if len(records) != 1 || len(records[0].Events) != len(tests) {
		t.Fatalf("raw facts lost or duplicated: %+v", records)
	}
	for _, observation := range records[0].Events {
		if observation.Outcome != want[observation.AttemptID] || observation.FailureCode != "" || observation.ConfidenceBPS != 0 {
			t.Fatalf("ambiguous/cancelled CONNECT learned target unavailability: %+v", observation)
		}
	}
	if summary := records[0].Summary; summary.FailureCount != 0 || summary.SuccessCount != 0 || summary.UnknownCount != 6 || summary.CancelledCount != 3 || summary.State != routing.TargetEvidenceUnconfirmed {
		t.Fatalf("ambiguous facts changed availability: %+v", summary)
	}
}
