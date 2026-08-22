package appservice

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const runtimeTargetArtifact = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

func runtimeTargetTestService(t *testing.T, store *stateStore) (*Service, RuntimeTargetPlanRequest) {
	t.Helper()
	if store == nil {
		store = newMemoryStore()
	}
	svc := newServiceWithStore(store)
	t.Cleanup(func() { _ = svc.Close() })
	profile := saveTunnelArtifactProfile(t, svc, readTunnelArtifactFixture(t))
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{Enabled: true,
		CandidatePaths: []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}, Strategy: "balanced"})
	return svc, RuntimeTargetPlanRequest{ProfileID: profile.ID, ArtifactSHA256: runtimeTargetArtifact, NowUnixMS: 1_000_000,
		NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 3, Revision: 2, Transport: "wifi", IPv4Available: true, IPv6Available: true, DNSEpoch: 1, RouteEpoch: 1}}
}

func runtimeTargetTestBuild(t *testing.T, svc *Service, req RuntimeTargetPlanRequest) RuntimeRoutePlanSnapshotResult {
	t.Helper()
	result, err := svc.BuildTargetAwareRuntimeRoutePlanSnapshot(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func runtimeTargetTestEvent(plan RuntimeRoutePlanSnapshotResult, host, path, attempt, outcome string, start int64) RuntimeTargetEvent {
	entry := plan.Snapshot.DefaultEntry
	for _, candidate := range plan.Snapshot.Entries {
		if candidate.Target != nil && candidate.Target.Identity.Value == host {
			entry = candidate
			break
		}
	}
	event := RuntimeTargetEvent{OwnerEpoch: "owner:1", SchemaVersion: 1, AttemptID: attempt, Stage: "settled", Host: host, HostSource: "explicit", HostConfidence: "observed",
		DestinationPort: 443, Transport: "tcp", InboundType: "TUN", ResolutionKind: "profile_fallback", ResolutionMode: "rule",
		RuleFingerprint: entry.Constraint.MatchedRuleFingerprint, OriginalAdapter: runtimeTargetPathName(entry.Constraint.OriginalPath),
		PlanIdentity: entry.PlanIdentitySHA256, PlanGeneration: plan.Snapshot.Generation,
		TargetScopeIdentity: plan.Snapshot.LearningScope.IdentitySHA256, TargetScopeEpoch: plan.Snapshot.LearningScope.Epoch,
		CandidateAdapter: path, ActualAdapter: path, StartedUnixNS: start * 1_000_000, EndedUnixNS: (start + 5) * 1_000_000,
		ObservedUnixNS: (start + 6) * 1_000_000, ElapsedNS: 5_000_000, DialOutcome: outcome, Disposition: "winner"}
	if outcome == "failed" {
		event.Disposition, event.FailureKind = "failed", "connection_refused"
		event.ActualAdapter = ""
	}
	if entry.Target != nil {
		event.TargetEpoch = entry.Target.Epoch
	}
	return event
}

func runtimeTargetTestReport(t *testing.T, svc *Service, req RuntimeTargetPlanRequest, now int64, events ...RuntimeTargetEvent) RuntimeTargetReportResult {
	t.Helper()
	result, err := svc.ReportRuntimeTargetEvidence(context.Background(), RuntimeTargetReportRequest{ExpectedOwnerEpoch: "owner:1", ProfileID: req.ProfileID,
		NetworkContext: req.NetworkContext, ArtifactSHA256: req.ArtifactSHA256, NowUnixMS: now, Events: events})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestRuntimeTargetPlanIssuanceIsIdempotentAndReportsUseExactFrozenVersion(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	req.ExpectedStateVersion = config.StateVersion
	first := runtimeTargetTestBuild(t, svc, req)
	if first.SourceStateVersion.Generation != config.StateVersion.Generation+1 || first.Snapshot.Generation != first.SourceStateVersion.Generation {
		t.Fatal("scope initialization did not expose its real committed generation")
	}
	current := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	if current.ConfigurationRevision != config.ConfigurationRevision {
		t.Fatal("scope issuance changed configuration revision")
	}
	if _, err := svc.BuildTargetAwareRuntimeRoutePlanSnapshot(context.Background(), req); err == nil {
		t.Fatal("stale lock-in state version accepted")
	}
	req.ExpectedStateVersion = first.SourceStateVersion
	req.NowUnixMS += 100
	second := runtimeTargetTestBuild(t, svc, req)
	if second.SourceStateVersion != first.SourceStateVersion || !bytes.Equal(first.CanonicalPayload, second.CanonicalPayload) {
		t.Fatal("read-only issuance renewed or rewrote plan")
	}
	first.Snapshot.LearningScope.Scope.Profile.ID = "mutated-by-caller"
	if again := runtimeTargetTestBuild(t, svc, req); !bytes.Equal(again.CanonicalPayload, second.CanonicalPayload) {
		t.Fatal("caller mutated issued capability")
	}
}

func TestRuntimeTargetColdAdmissionDrivesTargetSpecificRankWithoutGlobalHealthMutation(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	plan := runtimeTargetTestBuild(t, svc, req)
	before := cloneStateFile(svc.stateStore().state)
	events := []RuntimeTargetEvent{
		runtimeTargetTestEvent(plan, "a.example", "DIRECT", "a:1", "failed", 1_000_010),
		runtimeTargetTestEvent(plan, "a.example", "DIRECT", "a:2", "failed", 1_000_020),
		runtimeTargetTestEvent(plan, "a.example", "AUTO", "a:3", "returned_connection", 1_000_030),
		runtimeTargetTestEvent(plan, "b.example", "DIRECT", "b:1", "returned_connection", 1_000_040),
	}
	result := runtimeTargetTestReport(t, svc, req, 1_000_050, events...)
	if result.AcceptedCount != 4 || result.RejectedCount != 0 {
		t.Fatalf("receipts = %#v", result)
	}
	if result.ConfigurationRevision != plan.Snapshot.LearningScope.Scope.ConfigurationRevision {
		t.Fatal("learning changed configuration revision")
	}
	after := svc.stateStore().state
	if !reflect.DeepEqual(before.MetricSamples, after.MetricSamples) || !reflect.DeepEqual(before.DecisionCache, after.DecisionCache) {
		t.Fatal("target facts leaked into legacy global evidence")
	}
	for _, record := range after.RuntimeTargetLearning.Snapshot.Records {
		for _, event := range record.Events {
			if event.TargetEpoch != 0 || event.CoreAdmission.TargetEpoch == 0 || event.Key.Level != routing.TargetEvidenceDial {
				t.Fatal("raw producer epoch or protocol layer was fabricated")
			}
		}
	}
	req.NowUnixMS = 1_000_060
	learned := runtimeTargetTestBuild(t, svc, req)
	found := map[string]routing.RoutePlanSnapshotEntry{}
	for _, entry := range learned.Snapshot.Entries {
		if entry.Target != nil {
			found[entry.Target.Identity.Value] = entry
		}
	}
	if found["a.example"].Plan.Primary.Name != "AUTO" || found["b.example"].Plan.Primary.Type != routing.PathTypeDirect {
		t.Fatalf("target routing did not differ: %#v", found)
	}
	if found["a.example"].Plan.ValidUntilUnixMS > 1_030_026 {
		t.Fatal("plan outlived target cooldown transition")
	}
	if _, err := routing.ParseCanonicalRoutePlanSnapshot(learned.CanonicalPayload); err != nil {
		t.Fatal(err)
	}
	duplicate := runtimeTargetTestReport(t, svc, req, 1_000_070, events...)
	if duplicate.DuplicateCount != 4 || duplicate.SourceStateVersion != result.SourceStateVersion {
		t.Fatalf("retry mutated learning: %#v", duplicate)
	}
}

func TestRuntimeTargetClearARejectsOldColdAndWarmReceiptsButPreservesBInFlight(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	cold := runtimeTargetTestBuild(t, svc, req)
	seedA := runtimeTargetTestEvent(cold, "a.example", "DIRECT", "a:seed", "returned_connection", 1_000_010)
	seedB := runtimeTargetTestEvent(cold, "b.example", "DIRECT", "b:seed", "returned_connection", 1_000_020)
	if result := runtimeTargetTestReport(t, svc, req, 1_000_030, seedA, seedB); result.AcceptedCount != 2 {
		t.Fatalf("seed: %#v", result)
	}
	req.NowUnixMS = 1_000_040
	warm := runtimeTargetTestBuild(t, svc, req)
	inflightA := runtimeTargetTestEvent(warm, "a.example", "DIRECT", "a:inflight", "returned_connection", 1_000_050)
	inflightB := runtimeTargetTestEvent(warm, "b.example", "DIRECT", "b:inflight", "returned_connection", 1_000_050)
	target, err := runtimeTargetDescriptor(inflightA)
	if err != nil {
		t.Fatal(err)
	}
	cleared, err := svc.ClearRuntimeTargetEvidence(context.Background(), RuntimeTargetClearRequest{ProfileID: req.ProfileID, NetworkContext: req.NetworkContext,
		ExpectedConfigurationRevision: warm.Snapshot.LearningScope.Scope.ConfigurationRevision, ExpectedScopeEpoch: warm.Snapshot.LearningScope.Epoch,
		ExpectedTargetEpoch: inflightA.TargetEpoch, Target: target.Identity, NowUnixMS: 1_000_060})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.ScopeEpoch != cold.Snapshot.LearningScope.Epoch {
		t.Fatal("clear A reset global scope")
	}
	lateColdA := runtimeTargetTestEvent(cold, "a.example", "DIRECT", "a:late-cold", "returned_connection", 1_000_065)
	got := runtimeTargetTestReport(t, svc, req, 1_000_080, inflightA, inflightB, lateColdA)
	if got.AcceptedCount != 1 || got.RejectedCount != 2 || got.Receipts[1].AcceptedTargetEpoch != inflightB.TargetEpoch {
		t.Fatalf("clear isolation = %#v", got)
	}
}

func TestRuntimeTargetRejectsUntrustedAndNonTargetFailureFacts(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	plan := runtimeTargetTestBuild(t, svc, req)
	for index, mutate := range []func(*RuntimeTargetEvent){
		func(e *RuntimeTargetEvent) { e.PlanIdentity = runtimeTargetArtifact },
		func(e *RuntimeTargetEvent) { e.RuleFingerprint = runtimeTargetArtifact },
		func(e *RuntimeTargetEvent) { e.CandidateAdapter = "unissued" },
		func(e *RuntimeTargetEvent) { e.HostSource = "" },
		func(e *RuntimeTargetEvent) { e.ResolutionMode = "global" },
		func(e *RuntimeTargetEvent) { e.TargetEpoch = 999 },
		func(e *RuntimeTargetEvent) { e.Transport = "udp" },
	} {
		event := runtimeTargetTestEvent(plan, "bad.example", "DIRECT", fmt.Sprintf("bad:%d", index), "returned_connection", 1_000_010)
		mutate(&event)
		got := runtimeTargetTestReport(t, svc, req, 1_000_100, event)
		if got.RejectedCount != 1 {
			t.Fatalf("untrusted %d accepted: %#v", index, got)
		}
	}
	dns := runtimeTargetTestEvent(plan, "a.example", "DIRECT", "dns:1", "failed", 1_000_110)
	dns.FailureKind = "dns_failure"
	cancelled := runtimeTargetTestEvent(plan, "a.example", "DIRECT", "cancel:1", "returned_connection", 1_000_120)
	cancelled.Disposition, cancelled.CancellationReason, cancelled.ConnectionCloseRequested = "late_connection_closed", "hedge_loser", true
	report := runtimeTargetTestReport(t, svc, req, 1_000_140, dns, cancelled)
	if report.AcceptedCount != 2 {
		t.Fatalf("unknown/cancel facts = %#v", report)
	}
	snapshot := svc.stateStore().state.RuntimeTargetLearning.Snapshot
	for _, record := range snapshot.Records {
		if record.Summary.FailureCount != 0 || record.Summary.SuccessCount != 0 || record.Summary.UnknownCount != 1 || record.Summary.CancelledCount != 1 {
			t.Fatalf("false evidence = %#v", record)
		}
	}
}

func TestRuntimeTargetScopeInvalidatesAcrossDisableRestoreAndNetworkChange(t *testing.T) {
	svc, req := runtimeTargetTestService(t, nil)
	first := runtimeTargetTestBuild(t, svc, req)
	old := runtimeTargetTestEvent(first, "a.example", "DIRECT", "old:1", "returned_connection", 1_000_010)
	original := runtimeConfigForMutationTest(t, svc, req.ProfileID).RuntimePolicy
	off := original
	off.Enabled = false
	upsertRuntimePolicyForTest(t, svc, req.ProfileID, off)
	if svc.stateStore().state.RuntimeTargetLearning.Snapshot != nil {
		t.Fatal("disable retained active learning")
	}
	upsertRuntimePolicyForTest(t, svc, req.ProfileID, original)
	req.NowUnixMS = 1_000_020
	restored := runtimeTargetTestBuild(t, svc, req)
	if restored.Snapshot.LearningScope.Epoch <= first.Snapshot.LearningScope.Epoch {
		t.Fatal("restore reused old scope epoch")
	}
	if got := runtimeTargetTestReport(t, svc, req, 1_000_030, old); got.RejectedCount != 1 {
		t.Fatalf("old receipt revived: %#v", got)
	}
	network := *req.NetworkContext
	network.Revision++
	network.DNSEpoch++
	req.NetworkContext = &network
	if _, err := svc.ReadRuntimeTargetEvidence(context.Background(), RuntimeTargetReadRequest{ProfileID: req.ProfileID, NetworkContext: req.NetworkContext, NowUnixMS: 1_000_040}); err == nil {
		t.Fatal("new network read old scope")
	}
	req.NowUnixMS = 1_000_050
	changed := runtimeTargetTestBuild(t, svc, req)
	if changed.Snapshot.LearningScope.Epoch <= restored.Snapshot.LearningScope.Epoch || changed.Snapshot.NetworkContextID == restored.Snapshot.NetworkContextID {
		t.Fatal("network scope failed to advance")
	}
}
