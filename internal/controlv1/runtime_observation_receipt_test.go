package controlv1

import (
	"context"
	"fmt"
	"testing"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestExecutorObservationReceiptProjectionExplicitOptInAndLegacyDefault(t *testing.T) {
	for _, mode := range []string{"absent", "false", "true"} {
		t.Run(mode, func(t *testing.T) {
			service, profileID, base, executor := runtimeHostExecutorForTest(t)
			request := &contractv1.ReportRuntimeObservationsRequest{
				ProfileId: profileID, EvidenceBatchId: "receipt-wire-batch",
				Provenance:       runtimeEvidenceProvenanceForTest(t, service, profileID, contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR),
				Observations:     []*contractv1.RuntimeObservation{{Id: "receipt-wire-flow", ProfileId: profileID, State: "active", Host: "receipt.example"}},
				ObservationLimit: 1, MetricSampleLimit: 1,
			}
			if mode != "absent" {
				request.ReceiptOnly = proto.Bool(mode == "true")
			}
			envelope := coreReadEnvelopeForTest(base, "receipt-wire", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReportRuntimeObservations{ReportRuntimeObservations: request}})
			for attempt := 0; attempt < 2; attempt++ {
				response := executeEnvelopeForTest(t, executor, envelope)
				if response.GetError() != nil {
					t.Fatal(response.GetError())
				}
				result := response.GetExecute().GetReportRuntimeObservations()
				if result == nil || result.GetEvidenceBatchId() != request.GetEvidenceBatchId() || !proto.Equal(result.GetProvenance(), request.GetProvenance()) || result.GetAcceptedCount() != uint32(1-attempt) || result.GetDuplicateCount() != uint32(attempt) || result.GetIgnoredCount() != 0 {
					t.Fatalf("wire report semantics changed: %#v", result)
				}
				config, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
				if err != nil {
					t.Fatal(err)
				}
				version, err := stateVersionMessage(config.StateVersion)
				if err != nil {
					t.Fatal(err)
				}
				if mode == "true" {
					if result.GetRuntimeConfig() != nil || result.GetReceipt() == nil || result.GetReceipt().GetProfileId() != profileID || !proto.Equal(result.GetReceipt().GetCommittedStateVersion(), version) {
						t.Fatalf("not an exclusive exact receipt: %#v", result)
					}
				} else if result.GetReceipt() != nil || result.GetRuntimeConfig() == nil || len(result.GetRuntimeConfig().GetAvailablePaths()) == 0 || !proto.Equal(result.GetRuntimeConfig().GetStateVersion(), version) {
					t.Fatalf("legacy projection changed: %#v", result)
				}
			}
		})
	}
}

func TestExecutorObservationReceiptRejectsInvalidAuthorityAndCancelledContext(t *testing.T) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	request := &contractv1.ReportRuntimeObservationsRequest{
		ProfileId: profileID, EvidenceBatchId: "receipt-wire-invalid", ReceiptOnly: proto.Bool(true),
		Provenance:   runtimeEvidenceProvenanceForTest(t, service, profileID, contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR),
		Observations: []*contractv1.RuntimeObservation{{Id: "receipt-wire-invalid-flow", ProfileId: profileID, State: "active", Host: "receipt.example"}},
	}
	for index, mutate := range []func(*contractv1.ReportRuntimeObservationsRequest){
		func(r *contractv1.ReportRuntimeObservationsRequest) { r.Provenance = nil },
		func(r *contractv1.ReportRuntimeObservationsRequest) { r.Provenance.ProfileId = "different-profile" },
		func(r *contractv1.ReportRuntimeObservationsRequest) {
			r.Provenance.Producer.Kind = contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE
		},
	} {
		bad := proto.Clone(request).(*contractv1.ReportRuntimeObservationsRequest)
		mutate(bad)
		envelope := coreReadEnvelopeForTest(base, fmt.Sprintf("receipt-bad-%d", index), &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReportRuntimeObservations{ReportRuntimeObservations: bad}})
		response := executeEnvelopeForTest(t, executor, envelope)
		if response.GetError() == nil || response.GetExecute().GetReportRuntimeObservations() != nil {
			t.Fatalf("bad authority got acknowledgement: %#v", response)
		}
	}
	envelope := coreReadEnvelopeForTest(base, "receipt-cancelled", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReportRuntimeObservations{ReportRuntimeObservations: request}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	response := &contractv1.ResponseEnvelope{}
	if err := proto.Unmarshal(executor.Execute(ctx, marshalEnvelopeForTest(t, envelope)), response); err != nil {
		t.Fatal(err)
	}
	if response.GetError() == nil || response.GetExecute().GetReportRuntimeObservations() != nil {
		t.Fatalf("cancelled request got acknowledgement: %#v", response)
	}
}
