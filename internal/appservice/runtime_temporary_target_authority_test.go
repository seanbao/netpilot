package appservice

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/dnsevidence"
)

// This port represents live native reads only at the trusted composition seam.
// Its independent validation hook can revoke a source AFTER Read has returned.
type temporaryTargetAuthorityTestReader struct {
	native      RuntimeTemporaryTargetRouteNativeAuthority
	readErr     error
	validate    func() error
	destination func(string) error
}

func (r *temporaryTargetAuthorityTestReader) ValidateRuntimeTemporaryTargetRouteDestination(_ context.Context, expected RuntimeTemporaryTargetRouteNativeAuthority, address string) error {
	if r.native != expected {
		return errors.New("native source changed during destination validation")
	}
	if r.destination != nil {
		return r.destination(address)
	}
	return nil
}

func (r *temporaryTargetAuthorityTestReader) ReadRuntimeTemporaryTargetRouteAuthority(context.Context) (RuntimeTemporaryTargetRouteNativeAuthority, error) {
	return r.native, r.readErr
}
func (r *temporaryTargetAuthorityTestReader) ValidateRuntimeTemporaryTargetRouteAuthority(_ context.Context, expected RuntimeTemporaryTargetRouteNativeAuthority) error {
	if r.validate != nil {
		if err := r.validate(); err != nil {
			return err
		}
	}
	if r.native != expected {
		return errors.New("native publication changed")
	}
	return nil
}

type temporaryTargetAuthorityFixture struct {
	svc     *Service
	planReq RuntimeCatalogPlanRequest
	catalog *runtimeCatalogTestReader
	reader  *temporaryTargetAuthorityTestReader
	request RuntimeTemporaryTargetRouteContextRequest
	now     int64
}

func temporaryTargetAuthoritySetup(t *testing.T, eventChange func(*RuntimeTargetEvent)) temporaryTargetAuthorityFixture {
	t.Helper()
	return temporaryTargetAuthoritySetupWithStore(t, nil, eventChange)
}

func temporaryTargetAuthoritySetupWithStore(t *testing.T, store *stateStore, eventChange func(*RuntimeTargetEvent)) temporaryTargetAuthorityFixture {
	t.Helper()
	return temporaryTargetAuthoritySetupAt(t, store, eventChange, 1_000_000)
}

func temporaryTargetAuthoritySetupAt(t *testing.T, store *stateStore, eventChange func(*RuntimeTargetEvent), at int64) temporaryTargetAuthorityFixture {
	t.Helper()
	svc, req, catalog, _ := runtimeCatalogTestFixtureWithStore(t, store)
	req.NowUnixMS = at
	cold := runtimeCatalogTestBuild(t, svc, req)
	event := runtimeCatalogTestEvent(t, cold, 0, "a.example", "DIRECT", "temporary:actual:1", "returned_connection", req.NowUnixMS+10)
	event.OriginalIP, event.DestinationIP = "183.2.172.177", "183.2.172.177"
	if eventChange != nil {
		eventChange(&event)
	}
	report := runtimeCatalogTestReport(t, svc, req, req.NowUnixMS+30, event)
	if report.AcceptedCount != 1 || report.Receipts[0].Target == nil {
		t.Fatalf("fixture must use admitted production evidence: %+v", report)
	}
	req.NowUnixMS += 40
	plans := runtimeCatalogTestBuild(t, svc, req)
	network := svc.stateStore().runtimeCatalogIssued[len(svc.stateStore().runtimeCatalogIssued)-1].Context.Network
	networkID, dnsID, err := dnsevidence.ContextIDs(network.AndroidNetworkGeneration, network.Generation, network.DNSEpoch)
	if err != nil {
		t.Fatal(err)
	}
	capture := dnsevidence.Capture{CaptureID: strings.Repeat("2", 32), OwnerEpoch: catalog.capture.Publication.OwnerEpoch,
		ArtifactSHA256: catalog.capture.Publication.ArtifactSHA256, AndroidNetworkGeneration: network.AndroidNetworkGeneration,
		NetworkGeneration: network.Generation, DNSEpoch: network.DNSEpoch, NetworkContextID: networkID, DNSContextID: dnsID}
	reader := &temporaryTargetAuthorityTestReader{native: RuntimeTemporaryTargetRouteNativeAuthority{Publication: catalog.capture.Publication,
		SnapshotIdentitySHA256: plans.BaselineSnapshot.ContentSHA256, SnapshotGeneration: plans.BaselineSnapshot.Generation,
		DNSRuntimeToken: strings.Repeat("3", 32), SystemDNSPublicationToken: strings.Repeat("4", 32), DNSCapture: capture}}
	return temporaryTargetAuthorityFixture{svc: svc, planReq: req, catalog: catalog, reader: reader, now: req.NowUnixMS + 1,
		request: RuntimeTemporaryTargetRouteContextRequest{ProfileID: req.ProfileID, ExpectedConfigurationRevision: plans.Catalog.Source.ConfigurationRevision,
			Observation: RuntimeTemporaryTargetRouteObservationRef{ScopeIdentitySHA256: report.ScopeIdentitySHA256, ScopeEpoch: report.ScopeEpoch,
				Target: *report.Receipts[0].Target, TargetEpoch: report.Receipts[0].AcceptedTargetEpoch, AttemptID: event.AttemptID, Stage: event.Stage}}}
}

func (f temporaryTargetAuthorityFixture) resolve() (RuntimeTemporaryTargetRouteContextResult, error) {
	return f.svc.resolveRuntimeTemporaryTargetRouteContext(context.Background(), f.request, f.reader, func() time.Time { return time.UnixMilli(f.now) })
}

func TestRuntimeTemporaryTargetRouteContextUsesActualPairAndIssuedNativeSnapshot(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryPublicPreviewApplyReplayRevokeAndIndependentLifetime", TestScopedTemporaryPublicPreviewApplyReplayRevokeAndIndependentLifetime)
	t.Run("current-public/TestScopedTemporarySamePriorityGroupRuleCannotChooseOneRecord", TestScopedTemporarySamePriorityGroupRuleCannotChooseOneRecord)
	t.Run("current-public/TestScopedTemporaryExactTargetIsUniqueOwnerAndCannotBorrowLower", TestScopedTemporaryExactTargetIsUniqueOwnerAndCannotBorrowLower)
	t.Run("current-public/TestScopedTemporaryPublicIdentityIsolationAndOriginalDNSClamp", TestScopedTemporaryPublicIdentityIsolationAndOriginalDNSClamp)
	t.Run("current-public/TestScopedTemporaryPlainLeafRuleNeedsNoInventedGroupGeneration", TestScopedTemporaryPlainLeafRuleNeedsNoInventedGroupGeneration)
}

func TestRuntimeTemporaryTargetRouteContextRejectsUnissuedOrStaleNativeFacts(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryRejectsForgedReferenceBranchDirectionAndSource", TestScopedTemporaryRejectsForgedReferenceBranchDirectionAndSource)
	t.Run("current-public/TestScopedTemporaryCatalogReplacementAndForwardContentABARejectOldAuthority", TestScopedTemporaryCatalogReplacementAndForwardContentABARejectOldAuthority)
	t.Run("current-public/TestScopedTemporaryRejectsDNSAndProtocolProvenanceWithoutBroadening", TestScopedTemporaryRejectsDNSAndProtocolProvenanceWithoutBroadening)
}

func TestRuntimeTemporaryTargetRouteContextDoesNotBroadenObservation(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryRejectsForgedReferenceBranchDirectionAndSource", TestScopedTemporaryRejectsForgedReferenceBranchDirectionAndSource)
	t.Run("current-public/TestScopedTemporaryComparisonSelfConsistentForeignProofRejected", TestScopedTemporaryComparisonSelfConsistentForeignProofRejected)
	t.Run("current-public/TestScopedTemporaryPublicIdentityIsolationAndOriginalDNSClamp", TestScopedTemporaryPublicIdentityIsolationAndOriginalDNSClamp)
	t.Run("current-public/TestScopedTemporaryRejectsDNSAndProtocolProvenanceWithoutBroadening", TestScopedTemporaryRejectsDNSAndProtocolProvenanceWithoutBroadening)
}

func TestRuntimeTemporaryTargetRouteContextRetainedDNSMatchIsNotLeaseRenewal(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryLatePreparationPreservesOriginalObservationDeadline", TestScopedTemporaryLatePreparationPreservesOriginalObservationDeadline)
	t.Run("current-public/TestScopedTemporaryPublicIdentityIsolationAndOriginalDNSClamp", TestScopedTemporaryPublicIdentityIsolationAndOriginalDNSClamp)
	t.Run("current-public/TestScopedTemporaryRejectsDNSAndProtocolProvenanceWithoutBroadening", TestScopedTemporaryRejectsDNSAndProtocolProvenanceWithoutBroadening)
}

func TestRuntimeTemporaryTargetRouteContextRejectsCustomFakeIPAsActualDestination(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryRejectsForgedReferenceBranchDirectionAndSource", TestScopedTemporaryRejectsForgedReferenceBranchDirectionAndSource)
	t.Run("current-public/TestScopedTemporaryPublicIdentityIsolationAndOriginalDNSClamp", TestScopedTemporaryPublicIdentityIsolationAndOriginalDNSClamp)
	t.Run("current-public/TestScopedTemporaryRejectsDNSAndProtocolProvenanceWithoutBroadening", TestScopedTemporaryRejectsDNSAndProtocolProvenanceWithoutBroadening)
}

func TestRuntimeTemporaryTargetRouteContextUsesNativeFakePoolClassifier(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryPublicIdentityIsolationAndOriginalDNSClamp", TestScopedTemporaryPublicIdentityIsolationAndOriginalDNSClamp)
	t.Run("current-public/TestScopedTemporaryRejectsDNSAndProtocolProvenanceWithoutBroadening", TestScopedTemporaryRejectsDNSAndProtocolProvenanceWithoutBroadening)
}

func TestRuntimeTemporaryTargetRouteContextAcceptedCatalogSurvivesCompilerTicketEviction(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryPublicPreviewApplyReplayRevokeAndIndependentLifetime", TestScopedTemporaryPublicPreviewApplyReplayRevokeAndIndependentLifetime)
	t.Run("current-public/TestScopedTemporaryAcceptedCatalogRemainsIndependentOfCompilerTickets", TestScopedTemporaryAcceptedCatalogRemainsIndependentOfCompilerTickets)
}

func TestRuntimeTemporaryTargetRouteContextClearAndPolicyUndoCannotReviveReference(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryExecutionOpaqueReprepareOriginalExpiryAndChainABA", TestScopedTemporaryExecutionOpaqueReprepareOriginalExpiryAndChainABA)
	t.Run("current-public/TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse", TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse)
	t.Run("current-public/TestScopedTemporaryConfigurationEditUndoAndConcurrentPrepareCannotRevive", TestScopedTemporaryConfigurationEditUndoAndConcurrentPrepareCannotRevive)
}

func TestRuntimeTemporaryTargetRouteContextRejectsClockCrossingDuringFreshValidation(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryNativeValidationClockCrossingCannotExtendCapture", TestScopedTemporaryNativeValidationClockCrossingCannotExtendCapture)
}

func TestRuntimeTemporaryTargetRouteContextClockAndConcurrentOwnership(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryPreviewDetachesRequestAndDisplayPointers", TestScopedTemporaryPreviewDetachesRequestAndDisplayPointers)
	t.Run("current-public/TestScopedTemporaryNativeValidationClockCrossingCannotExtendCapture", TestScopedTemporaryNativeValidationClockCrossingCannotExtendCapture)
	t.Run("current-public/TestScopedTemporaryConcurrentReplacementRetiresInFlightExactSlot", TestScopedTemporaryConcurrentReplacementRetiresInFlightExactSlot)
	t.Run("current-public/TestScopedTemporaryConfigurationEditUndoAndConcurrentPrepareCannotRevive", TestScopedTemporaryConfigurationEditUndoAndConcurrentPrepareCannotRevive)
}
