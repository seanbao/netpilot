package mihomo

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
)

// Actual parser/artifact/native captures and the existing public Confirm mint
// the original grant. Only the retained TUN lifecycle uses the existing fixture.
// This proves neither a business socket nor Android network recovery.
func TestScopedEnhancementActualCatalogReadSlotReplacementPreservesConfirmedScope(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 611101)
	oldCore := scopedCollectionCore(t, f, planning)
	if len(oldCore.Leases()) != 1 {
		t.Fatal("original public-confirmed scope was not independently issued")
	}
	oldLease := oldCore.Leases()[0]
	oldBinding, oldLeaseBinding := oldCore.Binding(), oldLease.Binding()
	old := scopedCollectionPrepare(t, oldCore)
	if err := InstallScopedEnhancementExecutionCollection(t.Context(), old, nil); err != nil {
		t.Fatal("original actual native scope installation", err)
	}
	desired, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil || len(desired.Slots) != 1 || desired.Slots[0].Record == nil ||
		desired.Slots[0].State != model.EnhancementGrantActive || desired.Slots[0].Record.ID != oldLeaseBinding.RecordID ||
		desired.Slots[0].Record.Origin != "explicit_review_confirm" {
		t.Fatal("public confirmation provenance is unavailable", err)
	}
	readA := old.private.set.sessions[0].native.catalog
	ownerA, err := RouteAuthorityOwnerJSON()
	if err != nil || readA == nil || readA.header.CaptureID != oldBinding.CatalogCaptureID {
		t.Fatal("original issued scope lacks its actual catalog read", err)
	}
	publication := ruleauthority.Read()
	rawB, err := BeginRouteAuthorityCatalogReadJSON()
	if err != nil {
		t.Fatal("second actual native catalog read", err)
	}
	var readB routeAuthorityReadHeader
	if err := json.Unmarshal([]byte(rawB), &readB); err != nil {
		t.Fatal(err)
	}
	ownerB, err := RouteAuthorityOwnerJSON()
	if err != nil || ownerB != ownerA || readB.CaptureID == readA.header.CaptureID ||
		readB.Source != readA.header.Source || readB.LoadedArtifactSHA256 != readA.header.LoadedArtifactSHA256 ||
		readB.NativeRuntimeToken != readA.header.NativeRuntimeToken || !ruleauthority.Current(publication) {
		t.Fatal("read-slot replacement changed actual parent publication/runtime", err)
	}
	if _, err := ValidateRouteAuthorityCatalogReadJSON(readA.header.CaptureID); err == nil ||
		oldCore.Current() || oldLease.Current() || old.Current() {
		t.Fatal("replaced original read acquired execution authority")
	}
	// Exercise the accepted reader retained by the original Service, not a mock
	// Validate port. Its refusal must not consume the separate confirmed anchor.
	readErr := catalogReadSlotRejectOriginalReference(t, f)
	t.Logf("actual read-slot refusal capture_a=%s capture_b=%s native_epoch=%d classified_source_change=%t error=%v", readA.header.CaptureID, readB.CaptureID, readB.Source.NativeEpoch, errors.Is(readErr, appservice.ErrRuntimeCatalogSource), readErr)
	afterRefusal, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil || !reflect.DeepEqual(desired, afterRefusal) {
		t.Fatal("read-slot refusal rewrote original explicit desired intent", err)
	}
	t.Logf("original explicit intent retained record=%s state=%s permissions_unchanged=true", oldLeaseBinding.RecordID, afterRefusal.Slots[0].State)
	sourceA := f.catalog.Catalog.Source
	nextEnhancementNativeIssuanceMillisecond(t, oldBinding.IssuedAtUnixMS)
	scopedMigrationReadmit(t, &f) // Fresh actual capture C; no Preview or Confirm.
	if f.catalog.Catalog.Source != sourceA || f.catalog.Catalog.IdentitySHA256 != oldBinding.CatalogIdentitySHA256 {
		t.Fatal("fresh read silently changed the original confirmed parent")
	}
	freshCore, err := f.service.PrepareRuntimeEnhancementExecutionCollection(t.Context(), catalogReadSlotCollectionRequest(t, f, planning))
	if err != nil || freshCore == nil || len(freshCore.Leases()) != 1 || !freshCore.Current() {
		count := 0
		if freshCore != nil {
			count = len(freshCore.Leases())
		}
		t.Fatalf("same-publication read-slot replacement consumed the original confirmed scope: scopes=%d old_read_error=%v fresh_error=%v", count, readErr, err)
	}
	freshBinding, freshLeaseBinding := freshCore.Binding(), freshCore.Leases()[0].Binding()
	if freshBinding.CatalogCaptureID == oldBinding.CatalogCaptureID || freshBinding.CaptureID == oldBinding.CaptureID ||
		freshBinding.Publication != oldBinding.Publication || freshBinding.CollectionRevision != oldBinding.CollectionRevision {
		t.Fatal("fresh control issuance reused old capture or changed original permission source")
	}
	// Compare detached metadata only. No edited value is submitted as authority.
	comparable := freshLeaseBinding
	comparable.CatalogCaptureID, comparable.CaptureID = oldLeaseBinding.CatalogCaptureID, oldLeaseBinding.CaptureID
	comparable.IssuedAtUnixMS, comparable.ValidUntilUnixMS = oldLeaseBinding.IssuedAtUnixMS, oldLeaseBinding.ValidUntilUnixMS
	if !reflect.DeepEqual(comparable, oldLeaseBinding) || !reflect.DeepEqual(oldCore.Binding(), oldBinding) ||
		!reflect.DeepEqual(oldLease.Binding(), oldLeaseBinding) {
		t.Fatal("read recovery changed scope, explicit permissions, roots or original deadlines")
	}
	fresh := scopedCollectionPrepare(t, freshCore)
	if err := InstallScopedEnhancementExecutionCollection(t.Context(), fresh, old); err != nil ||
		!fresh.Current() || !fresh.Installed() || fresh.Len() != 1 || oldCore.Current() || oldLease.Current() || old.Current() {
		t.Fatal("fresh original scope failed exact native replacement or revived old custody", err)
	}
	after, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil || !reflect.DeepEqual(desired, after) || !ruleauthority.Current(publication) {
		t.Fatal("read recovery changed public consent, revision or native publication", err)
	}
	t.Logf("actual same-publication scope reissued original_record=%s old_capture=%s fresh_capture=%s scopes=1 new_confirm=false original_deadline=%d", oldLeaseBinding.RecordID, oldBinding.CatalogCaptureID, freshBinding.CatalogCaptureID, oldLeaseBinding.ValidUntilUnixMS)
}

func TestScopedEnhancementActualCatalogParentChangesDoNotBecomeReadSlotRecovery(t *testing.T) {
	for _, change := range []string{"rules-aba", "proxies-aba", "owner-aba", "artifact", "runtime"} {
		t.Run(change, func(t *testing.T) {
			f := newEnhancementGrantNativeFixture(t)
			planning := scopedEnhancementDNSPlanning(t, f)
			_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 611102)
			oldCore := scopedCollectionCore(t, f, planning)
			if len(oldCore.Leases()) != 1 {
				t.Fatal("original public-confirmed scope absent")
			}
			oldLease, sourceA := oldCore.Leases()[0], f.catalog.Catalog.Source
			desired, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
			if err != nil {
				t.Fatal(err)
			}
			var restore func()
			switch change {
			case "rules-aba":
				original, providers := tunnel.Rules(), tunnel.RuleProviders()
				tunnel.UpdateRules([]C.Rule{RC.NewMatch("DIRECT")}, nil, providers)
				restore = func() { tunnel.UpdateRules(original, nil, providers) }
			case "proxies-aba":
				original, providers := tunnel.Proxies(), tunnel.Providers()
				tunnel.UpdateProxies(map[string]C.Proxy{"DIRECT": original["DIRECT"]}, nil)
				restore = func() { tunnel.UpdateProxies(original, providers) }
			case "owner-aba":
				if _, err := BindRouteAuthorityOwnerJSON("rm1:"+strings.Repeat("f", 32)+":2", sourceA.ArtifactSHA256); err != nil {
					t.Fatal("actual replacement owner", err)
				}
				restore = func() {
					if _, err := BindRouteAuthorityOwnerJSON(sourceA.OwnerEpoch, sourceA.ArtifactSHA256); err != nil {
						t.Fatal("actual owner ABA return", err)
					}
				}
			case "artifact":
				operations.Lock()
				noteDNSLoadedArtifact("different actual loaded-artifact fixture bytes")
				operations.Unlock()
			case "runtime":
				StopTun() // Actual Native lifecycle withdraws the retained fixture TUN and runtime token.
			}
			readErr := catalogReadSlotRejectOriginalReference(t, f)
			if !errors.Is(readErr, appservice.ErrRuntimeCatalogSource) || oldCore.Current() || oldLease.Current() {
				t.Fatal("actual parent change became an unavailable read or retained old execution", change, readErr)
			}
			if restore != nil {
				restore()
				scopedMigrationReadmit(t, &f)
				if change != "owner-aba" && f.catalog.Catalog.Source.NativeEpoch <= sourceA.NativeEpoch {
					t.Fatal("actual structural ABA did not advance native epoch", change)
				}
				core, err := f.service.PrepareRuntimeEnhancementExecutionCollection(t.Context(), catalogReadSlotCollectionRequest(t, f, planning))
				if err == nil && core != nil && len(core.Leases()) != 0 {
					t.Fatal("fresh read revived consumed original parent authority after ABA", change)
				}
			}
			after, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
			if err != nil || !reflect.DeepEqual(desired, after) || oldCore.Current() || oldLease.Current() {
				t.Fatal("parent retirement rewrote desired intent or revived original custody", change, err)
			}
			t.Logf("actual parent change=%s rejected original scope without new Confirm: %v", change, readErr)
		})
	}
}

// Actual publication invalidation/clear/replace, not a fake network reducer.
// Only the system-resolver setter is controlled; native source and Core grant
// admission remain real. This is not Android or business-socket acceptance.
func TestScopedEnhancementActualDNSPublicationReturnPreservesConfirmedScope(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 611201)
	oldCore := scopedCollectionCore(t, f, planning)
	if len(oldCore.Leases()) != 1 {
		t.Fatal("original public scope absent")
	}
	old := scopedCollectionPrepare(t, oldCore)
	if err := InstallScopedEnhancementExecutionCollection(t.Context(), old, nil); err != nil {
		t.Fatal(err)
	}
	desired, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	ownerA, err := RouteAuthorityOwnerJSON()
	if err != nil {
		t.Fatal(err)
	}
	oldDNS, oldPublication := dnsCapture, dnsSystemDNSPublicationToken
	oldInstalled := installedScopedEnhancements.Load()
	originalSetter := applySystemDNSUpdate
	applySystemDNSUpdate = func([]string) error { return nil }
	t.Cleanup(func() { applySystemDNSUpdate = originalSetter })
	// RuntimeConnectionMonitor also clears this exact DNS owner on every
	// physical-context change, before publication replacement. It is not Stop.
	if err := ClearDNSCaptureContext(f.catalog.Catalog.Source.OwnerEpoch); err != nil {
		t.Fatal(err)
	}
	if err := InvalidateDNSCaptureForPublication(oldPublication); err != nil {
		t.Fatal(err)
	}
	if !oldDNS.revoked.Load() || dnsCapture != nil || old.Current() {
		t.Fatal("actual publication loss retained old DNS/native execution")
	}
	applySystemDNSUpdate = func([]string) error { return errors.New("controlled DNS publication failure") }
	if _, err := UpdateSystemDNSForObservation("192.0.2.54"); err == nil ||
		dnsSystemDNSPublicationToken != "" || dnsCapture != nil ||
		installedScopedEnhancements.Load() != oldInstalled || old.Current() {
		t.Fatal("failed DNS publication revived installed old execution or returned usable publication", err)
	}
	if err := InstallScopedEnhancementExecutionCollection(t.Context(), old, old); err == nil {
		t.Fatal("failed DNS publication permitted old-context reinstall")
	}
	applySystemDNSUpdate = func([]string) error { return nil }
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	_, _, readErr := f.service.ReadRuntimeCatalogSnapshotReference(t.Context(), appservice.RuntimeCatalogAdmissionRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedArtifactSHA256: f.catalog.Catalog.Source.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()})
	if err := UpdateSystemDNS(""); err != nil {
		t.Fatal(err)
	}
	publication, err := UpdateSystemDNSForObservation("192.0.2.53")
	if err != nil || publication == "" || publication == oldPublication {
		t.Fatal("fresh actual publication", err)
	}
	ownerB, err := BindRouteAuthorityOwnerJSON(f.catalog.Catalog.Source.OwnerEpoch, f.catalog.Catalog.Source.ArtifactSHA256)
	if err != nil {
		t.Fatal(err)
	}
	source := oldDNS.source
	source.NetworkGeneration++
	source.DNSEpoch++
	source.NetworkContextID = "dns-network-v1:7:4"
	source.DNSContextID = "dns-network-v1:7:4:dns:3"
	source.CaptureID = ""
	encoded, err := json.Marshal(dnsCaptureInstall{ExpectedRuntimeToken: dnsRuntimeToken,
		ExpectedSystemDNSPublicationToken: publication, Source: source})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallDNSCaptureContextJSON(string(encoded)); err != nil {
		t.Fatal(err)
	}
	planning.Network.Generation++
	planning.Network.DNSEpoch++
	planning.Network.RouteEpoch++
	planning.Network.OpaqueID = source.NetworkContextID
	nextEnhancementNativeIssuanceMillisecond(t, oldCore.Binding().IssuedAtUnixMS)
	scopedMigrationReadmit(t, &f) // No new Preview or Confirm.
	freshCore, err := f.service.PrepareRuntimeEnhancementExecutionCollection(t.Context(), catalogReadSlotCollectionRequest(t, f, planning))
	count := 0
	if freshCore != nil {
		count = len(freshCore.Leases())
	}
	if err != nil || count != 1 || readErr != nil || ownerA != ownerB {
		t.Fatalf("DNS-only publication change consumed runtime consent: scopes=%d old_read=%v owner_changed=%t fresh_error=%v", count, readErr, ownerA != ownerB, err)
	}
	fresh := scopedCollectionPrepare(t, freshCore)
	// The real successful DNS publication already cleared the installed set.
	// Its exact replacement CAS must use nil, not the retired prior collection.
	if installedScopedEnhancements.Load() != nil {
		t.Fatal("actual DNS publication retained an installed old collection")
	}
	if err := InstallScopedEnhancementExecutionCollection(t.Context(), fresh, nil); err != nil || !fresh.Current() || old.Current() || !oldDNS.revoked.Load() {
		t.Fatal("new network issuance revived old execution or did not install", err)
	}
	after, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil || !reflect.DeepEqual(desired, after) {
		t.Fatal("publication change rewrote explicit consent", err)
	}
}

func catalogReadSlotRejectOriginalReference(t *testing.T, f enhancementGrantNativeFixture) error {
	t.Helper()
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	_, retained, err := f.service.ReadRuntimeCatalogSnapshotReference(context.Background(), appservice.RuntimeCatalogAdmissionRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedArtifactSHA256: f.catalog.Catalog.Source.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()})
	if err == nil || retained != nil {
		t.Fatal("old catalog read did not fail closed", err)
	}
	return err
}

func catalogReadSlotCollectionRequest(t *testing.T, f enhancementGrantNativeFixture, planning ScopedEnhancementPlanningContext) appservice.RuntimeEnhancementExecutionCollectionRequest {
	t.Helper()
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	n := planning.Network
	return appservice.RuntimeEnhancementExecutionCollectionRequest{ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256,
		NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: n.AndroidNetworkGeneration, Revision: n.Generation,
			Transport: string(n.Transport), Metered: n.Metered, IPv4Available: n.IPv4Available, IPv6Available: n.IPv6Available, DNSEpoch: n.DNSEpoch, RouteEpoch: n.RouteEpoch}}
}
