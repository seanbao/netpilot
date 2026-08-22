package controlv1

import (
	"context"
	"fmt"
	"testing"
	"time"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

func TestExecutorTargetFactsDriveIssuedTargetPlanAndPreserveCaptureIdentity(t *testing.T) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	// Keep synthetic capture times behind the independently owned journal clock.
	base = base.Add(-time.Second)
	now := base
	executor.Now = func() time.Time { return now }
	provenance := runtimeEvidenceProvenanceForTest(t, service, profileID, contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR)
	network := &contractv1.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: 7, Revision: 3,
		Transport: contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI, Ipv4Available: true, DnsEpoch: 3, RouteEpoch: 3}
	build := func() *contractv1.BuildRoutePlanSnapshotResponse {
		t.Helper()
		config, err := service.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
		if err != nil {
			t.Fatal(err)
		}
		version, err := stateVersionMessage(config.StateVersion)
		if err != nil {
			t.Fatal(err)
		}
		response := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(now, "target-build", &contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: &contractv1.BuildRoutePlanSnapshotRequest{
				Context:        &contractv1.RuntimePathPlanningContext{ProfileId: profileID, ExpectedStateVersion: version, NetworkContext: network},
				ArtifactSha256: "sha256:" + provenance.TunnelArtifact.ConfigSha256,
			}},
		}))
		if response.GetError() != nil {
			t.Fatalf("build: %v", response.GetError())
		}
		return response.GetExecute().GetBuildRoutePlanSnapshot()
	}
	built := build()
	plan, err := routing.ParseCanonicalRoutePlanSnapshot(built.GetCanonicalSnapshotJson())
	if err != nil || plan.LearningScope == nil {
		t.Fatalf("target scope missing: %v", err)
	}
	pathName := func(path routing.BoundPathRef) string {
		if path.Type == routing.PathTypeDirect {
			return "DIRECT"
		}
		return path.Name
	}
	start := base.Add(time.Millisecond).UnixNano()
	event := &contractv1.RuntimeTargetEvent{SchemaVersion: 1, AttemptId: "native-target:1", Stage: "settled",
		OwnerEpoch: fmt.Sprintf("%s:%d", provenance.Producer.OpaqueId, provenance.Producer.Generation),
		Host:       "TARGET.EXAMPLE.", HostSource: "explicit", HostConfidence: "observed", DestinationPort: 443, Transport: "tcp", InboundType: "TUN",
		ResolutionKind: "profile_fallback", ResolutionMode: "rule", RuleFingerprint: plan.DefaultEntry.Constraint.MatchedRuleFingerprint,
		OriginalAdapter: pathName(plan.DefaultEntry.Constraint.OriginalPath), PlanIdentity: plan.DefaultEntry.PlanIdentitySHA256,
		PlanGeneration: plan.Generation, TargetScopeIdentity: plan.LearningScope.IdentitySHA256, TargetScopeEpoch: plan.LearningScope.Epoch,
		CandidateAdapter: pathName(plan.DefaultEntry.Plan.Primary), ActualAdapter: pathName(plan.DefaultEntry.Plan.Primary),
		StartedUnixNs: start, EndedUnixNs: start + 5_000_000, ObservedUnixNs: start + 6_000_000, ElapsedNs: 5_000_000,
		DialOutcome: "returned_connection", Disposition: "winner"}
	foreign := proto.Clone(event).(*contractv1.RuntimeTargetEvent)
	foreign.AttemptId, foreign.OwnerEpoch = "native-target:2", "rm1:dddddddddddddddddddddddddddddddd:1"
	intermediate := proto.Clone(event).(*contractv1.RuntimeTargetEvent)
	intermediate.AttemptId, intermediate.Stage, intermediate.DialOutcome = "native-target:3", "started", "pending"
	intermediate.EndedUnixNs, intermediate.ElapsedNs, intermediate.Disposition = 0, 0, ""
	intermediate.ObservedUnixNs = intermediate.StartedUnixNs
	now = base.Add(20 * time.Millisecond)
	request := &contractv1.ReportRuntimeTargetEvidenceRequest{ProfileId: profileID, EvidenceBatchId: "target-batch:1", Provenance: provenance,
		NetworkContext: network, Events: []*contractv1.RuntimeTargetEvent{event, foreign, intermediate}}
	envelope := coreReadEnvelopeForTest(now, "target-report", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReportRuntimeTargetEvidence{ReportRuntimeTargetEvidence: request}})
	firstEnvelope := executeEnvelopeForTest(t, executor, envelope)
	if firstEnvelope.GetError() != nil {
		t.Fatalf("report: %v", firstEnvelope.GetError())
	}
	first := firstEnvelope.GetExecute().GetReportRuntimeTargetEvidence()
	if first.GetAcceptedCount() != 1 || first.GetRejectedCount() != 1 || first.GetIgnoredCount() != 1 || first.GetDuplicateCount() != 0 || len(first.GetReceipts()) != 3 {
		t.Fatalf("counts: %v", first)
	}
	accepted := first.Receipts[0]
	if accepted.GetProducerTargetEpoch() != 0 || accepted.GetAcceptedTargetEpoch() == 0 || accepted.GetTarget().GetValue() != "target.example" ||
		first.Receipts[1].GetReasonCode() != "source_owner_mismatch" || !proto.Equal(first.GetProvenance(), provenance) {
		t.Fatalf("capture/admission identity: %v", first)
	}
	if first.GetConfigurationRevision() != built.GetConfigurationRevision() || first.GetSourceStateVersion().GetGeneration() <= built.GetSourceStateVersion().GetGeneration() {
		t.Fatal("learning did not retain business revision and expose real new state")
	}
	replayed := executeEnvelopeForTest(t, executor, envelope).GetExecute().GetReportRuntimeTargetEvidence()
	if replayed.GetAcceptedCount() != 0 || replayed.GetDuplicateCount() != 1 || replayed.GetRejectedCount() != 1 || replayed.GetIgnoredCount() != 1 ||
		!proto.Equal(replayed.GetSourceStateVersion(), first.GetSourceStateVersion()) {
		t.Fatalf("replay: %v", replayed)
	}
	next, err := routing.ParseCanonicalRoutePlanSnapshot(build().GetCanonicalSnapshotJson())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range next.Entries {
		if entry.Target != nil && entry.Target.Identity.Value == "target.example" {
			found = true
			if entry.Target.Epoch != accepted.AcceptedTargetEpoch {
				t.Fatal("execution plan uses another target admission")
			}
		}
	}
	if !found {
		t.Fatal("reported fact never entered an actual target plan")
	}
	verifyTargetReadAndClearBinaryForTest(t, executor, now, profileID, network, event)
	request.Events = []*contractv1.RuntimeTargetEvent{proto.Clone(event).(*contractv1.RuntimeTargetEvent)}
	request.Events[0].DestinationPort = 65536
	failure := executeEnvelopeForTest(t, executor, envelope).GetError()
	if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("port truncation admitted: %v", failure)
	}
	if mapped := modelRuntimeTargetEvent(event); mapped.StartedUnixNS != start || mapped.ObservedUnixNS != event.ObservedUnixNs || mapped.TargetEpoch != 0 || mapped.OwnerEpoch != event.OwnerEpoch {
		t.Fatal("transport altered producer facts")
	}
}
