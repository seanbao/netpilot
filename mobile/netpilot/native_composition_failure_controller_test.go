//go:build netpilot_native_composition

package netpilot

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

type actualOnceCaptureFact struct {
	enteredUnixNS, returnedUnixNS, issuedUnixMS, validUntilUnixMS int64
	err                                                           error
}

// Embed the original production reader facets. Only the actual once-returned
// capture and surrounding wall-clock reads are copied; no Current/lock/retry/delay.
type actualOnceCaptureReader struct {
	appservice.RuntimeCatalogReader
	appservice.RuntimeEnhancementCaptureReader
	appservice.RuntimeEnhancementExecutionSourceValidator
	facts []actualOnceCaptureFact
}

func (r *actualOnceCaptureReader) ReadRuntimeEnhancementCapture(ctx context.Context, id string, publication appservice.RuntimeCatalogPublication) (appservice.RuntimeEnhancementCapture, error) {
	entered := time.Now().UnixNano()
	capture, err := r.RuntimeEnhancementCaptureReader.ReadRuntimeEnhancementCapture(ctx, id, publication)
	r.facts = append(r.facts, actualOnceCaptureFact{entered, time.Now().UnixNano(), capture.IssuedAtUnixMS, capture.ValidUntilUnixMS, err})
	return capture, err
}

// Actual parser/native owner/catalog/opaque empty state collections. The tag
// supplies only the owned host TUN/platform lifecycle; it is not Android proof.
// No Current, executor, native owner, DTO permission or returned collection is mocked.
func TestNativeCompositionControllersActualEmptySourceProfileMismatchAndStop(t *testing.T) {
	service := appservice.New()
	t.Cleanup(func() { _ = service.Close() })
	yaml := "mode: rule\nrules:\n  - MATCH,REJECT\n"
	profile, err := service.SaveProfile(t.Context(), model.ImportProfileRequest{SourceName: "actual-empty-controller.yaml", Content: yaml})
	if err != nil {
		t.Fatal(err)
	}
	config, err := service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	artifact, err := service.PrepareTunnelArtifact(t.Context(), model.PrepareTunnelArtifactRequest{ProfileID: profile.ID,
		MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo, SmartRouting: &yes,
		HostExecutionCapability: &model.TunnelArtifactHostExecutionCapability{CapabilityID: "netpilot.android.mihomo", Revision: 1,
			Platform: model.HostPlatformAndroid, IngressMode: model.TunnelArtifactIngressModeTun,
			Tun: &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000,
				DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack, DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &yes,
				StrictRoute: &yes, Stack: "system"}, RouteAutoDetectInterface: &yes,
			RuleSetPolicy: model.TunnelArtifactRuleSetPolicyEngineManagedRemote, OwnerRuleResolution: model.TunnelArtifactOwnerRuleResolutionUnavailable}})
	if err != nil {
		t.Fatal(err)
	}
	cleanup, err := native.BeginNativeCompositionLab(artifact.ConfigYAML, "rm1:"+strings.Repeat("a", 32)+":1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	originalReader := newNativeRuntimeCatalogReader()
	captureReader, ok := originalReader.(appservice.RuntimeEnhancementCaptureReader)
	if !ok {
		t.Fatal("actual production reader lacks capture facet")
	}
	validator, ok := originalReader.(appservice.RuntimeEnhancementExecutionSourceValidator)
	if !ok {
		t.Fatal("actual production reader lacks source validator facet")
	}
	reader := &actualOnceCaptureReader{RuntimeCatalogReader: originalReader, RuntimeEnhancementCaptureReader: captureReader,
		RuntimeEnhancementExecutionSourceValidator: validator}
	config, err = service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: profile.ID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: "rm1:" + strings.Repeat("a", 32) + ":1", ExpectedArtifactSHA256: "sha256:" + artifact.ConfigHash,
		NowUnixMS: time.Now().UnixMilli()}, reader)
	if err != nil {
		t.Fatal("actual cold catalog admission without enhancement capture", err)
	}
	if len(reader.facts) != 0 {
		t.Fatal("catalog admission unexpectedly warmed enhancement capture")
	}
	temporary := &temporaryTargetScopedController{}
	persistent := &persistentTargetScopedController{}
	refreshEntered := time.Now().UnixNano()
	refreshErr := temporary.refresh(t.Context(), service, profile.ID)
	t.Logf("actual cold refresh once facts: outer_entered_ns=%d outer_returned_ns=%d capture_calls=%d original_err=%v", refreshEntered, time.Now().UnixNano(), len(reader.facts), refreshErr)
	for i, fact := range reader.facts {
		t.Logf("actual once capture %d: read_entered_ns=%d read_returned_ns=%d actual_issued_ms=%d actual_valid_until_ms=%d delegate_err=%v issued_after_read_entry=%v", i,
			fact.enteredUnixNS, fact.returnedUnixNS, fact.issuedUnixMS, fact.validUntilUnixMS, fact.err, fact.issuedUnixMS > fact.enteredUnixNS/1_000_000)
	}
	if refreshErr != nil {
		t.Fatal("actual empty temporary collection/source publication", refreshErr)
	}
	if err := persistent.refresh(t.Context(), service, profile.ID); err != nil {
		t.Fatal("actual empty persistent collection/source publication", err)
	}
	temporaryWitness, err := native.ReadRuntimeTemporaryTargetScopedExecution(t.Context(), profile.ID)
	if err != nil || temporaryWitness == nil || len(temporaryWitness.Installed()) != 0 {
		t.Fatal("actual installed empty temporary witness must contain zero executable leases", err)
	}
	persistentWitness, err := native.ReadRuntimePersistentRepairScopedExecution(t.Context(), profile.ID)
	if err != nil || persistentWitness == nil || len(persistentWitness.Installed()) != 0 {
		t.Fatal("actual installed empty persistent witness must contain zero executable leases", err)
	}
	if temporary.owned == nil || persistent.owned == nil || !temporary.owned.Installed() || !persistent.owned.Installed() ||
		temporary.service != service || persistent.service != service || temporary.profile != profile.ID || persistent.profile != profile.ID {
		t.Fatal("actual empty publication lost its own token or fabricated an actor")
	}
	oldTemporary, oldPersistent := temporary.owned, persistent.owned
	other := appservice.New()
	t.Cleanup(func() { _ = other.Close() })
	otherProfile, err := other.SaveProfile(t.Context(), model.ImportProfileRequest{SourceName: "actual-foreign-controller.yaml", Content: "mode: rule\nrules:\n  - MATCH,DIRECT\n"})
	if err != nil {
		t.Fatal(err)
	}
	// Native contains the first actual artifact. A different real Core/Profile
	// cannot borrow that owner/catalog simply because its request is well formed.
	if err := temporary.refresh(t.Context(), other, otherProfile.ID); err == nil {
		t.Fatal("foreign actual Profile borrowed temporary native publication")
	}
	if err := persistent.refresh(t.Context(), other, otherProfile.ID); err == nil {
		t.Fatal("foreign actual Profile borrowed persistent native publication")
	}
	if temporary.owned != oldTemporary || persistent.owned != oldPersistent || temporary.service != service || persistent.service != service ||
		temporary.profile != profile.ID || persistent.profile != profile.ID {
		t.Fatal("failed real catalog admission discarded the previous exact ownership")
	}
	if err := temporary.flush(t.Context(), other); err != nil || temporary.owned != oldTemporary {
		t.Fatal("foreign Core flush drained/discarded local owner", err)
	}
	// Empty native queues still pass through real flush implementations, without
	// a synthetic row/flow/ACK. Acknowledging empty is not business evidence.
	if err := temporary.flush(t.Context(), service); err != nil {
		t.Fatal("actual empty temporary use queue", err)
	}
	if err := persistent.flushOwned(t.Context()); err != nil {
		t.Fatal("actual empty persistent use queue", err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if temporary.refresh(cancelled, service, profile.ID) == nil || persistent.refresh(cancelled, service, profile.ID) == nil {
		t.Fatal("cancelled actual controller admitted a collection")
	}
	if temporary.owned != oldTemporary || persistent.owned != oldPersistent {
		t.Fatal("cancelled publication changed acknowledged ownership")
	}
	native.StopTun() // Actual exported lifecycle retires this test-owned native source.
	if temporary.refresh(t.Context(), service, profile.ID) == nil || persistent.refresh(t.Context(), service, profile.ID) == nil {
		t.Fatal("stopped actual native source admitted a fresh collection")
	}
	if temporary.owned != oldTemporary || persistent.owned != oldPersistent || temporary.service != service || persistent.service != service ||
		!native.TemporaryTargetScopedExecutionRegistryEmpty() || !native.PersistentRepairScopedExecutionRegistryEmpty() {
		t.Fatal("stopped-source failure forgot ownership or revived native actors")
	}
}
