//go:build netpilot_native_composition

package netpilot

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// Same production ports as newNativeRuntimeCatalogReader. Only the count of
// actual native InspectionBegin calls is observed; no response is fabricated.
func renewalCompositionReader(begins *atomic.Int32, afterBegin ...func()) appservice.RuntimeCatalogReader {
	return runtimecatalog.NewReader(runtimecatalog.NativePort{
		NewEnhancementReviewPort: func() runtimecatalog.EnhancementReviewNativePort {
			return runtimecatalog.EnhancementReviewNativePort(native.NewEnhancementReviewNativePort())
		},
		Owner: native.RouteAuthorityOwnerJSON, ExecutionSourceValidate: native.ValidateRuntimeEnhancementExecutionSource,
		RetainedExecutionSourceValidate: native.ValidateInstalledScopedExecutionSource,
		ObservationSourceValidate:       native.ValidateRuntimeEnhancementObservationSource, TransferPathRetirements: native.ReadRuntimeTransferPathRetirementsJSON,
		TargetCaptureRead: native.ReadRuntimeEnhancementTargetCapture, TargetCaptureValidate: native.ValidateRuntimeEnhancementTargetCapture,
		TargetChoicesRead: native.ReadRuntimeEnhancementTargetChoices, TransferCurrentRead: native.ReadRuntimeEnhancementTargetTransferCurrent,
		PersistentRepairBinding: native.ReadRuntimePersistentRepairBinding, PersistentRepairInspection: native.ReadRuntimePersistentRepairInspectionJSON,
		InspectionBegin: func(id string) (string, error) {
			begins.Add(1)
			raw, err := native.BeginRouteNativeInspectionReadJSON(id)
			if err == nil && len(afterBegin) != 0 {
				afterBegin[0]()
			}
			return raw, err
		},
		InspectionPage: native.ReadRouteNativeInspectionPageJSON, InspectionValidate: native.ValidateRouteNativeInspectionReadJSON,
		Begin: native.BeginRouteAuthorityCatalogReadJSON, Page: native.ReadRouteAuthorityCatalogPageJSON, Validate: native.ValidateRouteAuthorityCatalogReadJSON,
	})
}

func TestNativeCompositionNormalF1IdleRenewalKeepsRealWholeBodyBeyondOriginalLease(t *testing.T) {
	ports := productionScopedEnhancements.ports
	ports.wake, ports.renewals = nil, nil
	normal := &scopedEnhancementController{ports: ports}
	f := newCompositionChainFixtureWithController(t, normal)
	before := normal.owned
	oldUntil := before.RenewalDeadlineUnixMS()
	if oldUntil <= 0 || normal.renewalRequest == nil {
		t.Fatal("real installed F1 cohort has no original renewal input")
	}
	if wait := time.Until(time.UnixMilli(oldUntil).Add(-scopedLeaseRenewalLead)); wait > 0 {
		time.Sleep(wait)
	}
	work := normal.leaseRenewal()
	if work == nil || work.key != before || work.lane != 2 {
		t.Fatal("ordinary idle collection did not supply its exact live ticket")
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := work.refresh(cancelled); err == nil || normal.owned != before {
		t.Fatal("cancelled callback replaced an installed collection", err)
	}
	// A caller cannot transfer an old ticket to another Core Service instance.
	foreign := appservice.New()
	normal.service = foreign
	err := work.refresh(t.Context())
	normal.service = f.service
	_ = foreign.Close()
	if err == nil || normal.owned != before || f.slow.Load() != 0 || f.fast.Load() != 0 {
		t.Fatal("foreign Service used an old renewal ticket or sent business", err)
	}
	// Exercise the actual callback under a transient controller collision.
	normal.mu.Lock()
	go func() { time.Sleep(5 * time.Millisecond); normal.mu.Unlock() }()
	if err := work.refresh(t.Context()); err != nil {
		t.Fatal("briefly busy actual normal callback did not complete its one wait", err)
	}
	if normal.owned == before || normal.owned.RenewalDeadlineUnixMS() <= oldUntil || f.slow.Load() != 0 || f.fast.Load() != 0 {
		t.Fatal("actual idle callback did not issue a new cohort without business")
	}
	if wait := time.Until(time.UnixMilli(oldUntil).Add(20 * time.Millisecond)); wait > 0 {
		time.Sleep(wait)
	}
	if !normal.owned.Current() || !normal.ownedCore.Current() {
		t.Fatal("normal F1 cohort expired at the old lease boundary")
	}
	f.download(t) // genuine TLS+complete body, solely ordinary F1 authority
	t.Log("actual normal F1 metadata-only idle callback followed by a new complete TLS/HTTP body beyond the original 30s lease; no re-Admit or business during renewal; host fixture only")
}

func TestNativeCompositionScopedRenewalCallbackRefreshesOnceKeepsBothHoldersAndSavedRecords(t *testing.T) {
	// Serialize the actual shared outcome consumer; local controllers use the
	// same production ports without starting a second process-lifetime worker.
	productionScopedEnhancements.mu.Lock()
	if productionScopedEnhancements.owned != nil || productionScopedEnhancements.service != nil {
		productionScopedEnhancements.mu.Unlock()
		t.Fatal("renewal fixture cannot borrow an occupied publisher")
	}
	t.Cleanup(productionScopedEnhancements.mu.Unlock)
	var begins atomic.Int32
	f := newRetirementControllerFixture(t, true, 956001, renewalCompositionReader(&begins))
	temporary, persistent := &temporaryTargetScopedController{}, &persistentTargetScopedController{}
	t.Cleanup(func() {
		native.StopTun()
		if !native.TemporaryTargetScopedExecutionRegistryEmpty() || !native.PersistentRepairScopedExecutionRegistryEmpty() {
			t.Error("owned renewal fixture left an installed collection after Stop")
		}
	})
	statusRaw, err := native.DNSCaptureStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	var status map[string]any
	if json.Unmarshal([]byte(statusRaw), &status) != nil {
		t.Fatal("actual native source missing")
	}
	verificationID := "verify:production-collection-renewal"
	ticket := map[string]any{"verification_id": verificationID, "source": status["source"], "route_snapshot_sha256": "", "route_snapshot_generation": 0}
	ticketRaw, _ := json.Marshal(ticket)
	read, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile, Target: &f.target})
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: f.context,
		ExpectedSlotRevision: read.SlotRevision, DurationSeconds: 300, SelectedCandidateReference: f.selected},
		newNativeTemporaryTargetReader().(appservice.RuntimeTemporaryTargetScopedPrepareReader))
	if err != nil {
		t.Fatal(err)
	}
	beginRaw, _ := json.Marshal(map[string]any{"ticket": ticket, "profile_id": f.profile, "target": f.target, "candidate_tags": []string{}, "timeout_ms": 3000,
		"deadline_unix_ms": time.Now().Add(3 * time.Second).UnixMilli(), "scoped_capture_reference": prepared.Scoped.Source.CaptureReference,
		"scoped_selected_candidate_reference": f.selected, "http_contract": map[string]any{"path": "/", "status_code": 200, "body_limit": 1024, "body_sha256": fmt.Sprintf("%x", sha256.Sum256(f.body))}})
	if _, err := native.BeginTargetVerificationJSON(string(beginRaw)); err != nil {
		t.Fatal(err)
	}
	complete := false
	until := time.Now().Add(4 * time.Second)
	for time.Now().Before(until) {
		raw, err := native.TargetVerificationStatusJSON(string(ticketRaw))
		if err != nil {
			t.Fatal(err)
		}
		var value map[string]any
		if json.Unmarshal([]byte(raw), &value) != nil {
			t.Fatal("actual receipt missing")
		}
		if value["disposition"] == "completed" {
			complete = true
			break
		}
		if value["disposition"] != "running" {
			t.Fatal("original comparison failed", value["disposition"])
		}
		time.Sleep(time.Millisecond)
	}
	if !complete {
		t.Fatal("original comparison did not settle")
	}
	preview, err := f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: f.context,
		ExpectedSlotRevision: read.SlotRevision, DurationSeconds: 300, ComparisonReference: verificationID, SelectedCandidateReference: f.selected},
		newNativeTemporaryTargetReader().(appservice.RuntimeTemporaryTargetScopedPrepareReader))
	if err != nil {
		t.Fatal("actual independent temporary preview", err)
	}
	payload, _ := json.Marshal(map[string]any{"expected_slot_revision": preview.SlotRevision, "preview_id": preview.PreviewID,
		"preview_sha256": preview.PreviewSHA256, "profile_id": f.profile})
	compositionMutation(t, f.service, appservice.CoreMutationApplyRuntimeTemporaryTargetRoute, payload, 956002)
	if err := temporary.refresh(t.Context(), f.service, f.profile); err != nil {
		t.Fatal("temporary installation", err)
	}
	persistentRead, err := f.service.ReadRuntimePersistentRepairs(t.Context(), f.profile)
	if err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	persistentPreview, err := f.service.PreviewRuntimePersistentRepair(t.Context(), appservice.RuntimePersistentRepairPreviewRequest{Context: f.context,
		ExpectedCollectionRevision: persistentRead.CollectionRevision, ComparisonReference: verificationID, SelectedCandidateReference: f.selected,
		PersistentPermissions: &appservice.RuntimePersistentRepairScopedPermissionIntent{WithinOriginalGroup: &yes, AllowSelectedOtherRoot: &no, DirectToProxy: &no, ProxyToDirect: &no}}, newNativeTemporaryTargetReader())
	if err != nil {
		t.Fatal("actual independent persistent preview", err)
	}
	payload, _ = json.Marshal(map[string]any{"acknowledge_expanded_scope": false, "acknowledge_persistent": true, "acknowledge_priority": false,
		"expected_collection_revision": persistentPreview.CollectionRevision, "preview_id": persistentPreview.PreviewID,
		"preview_sha256": persistentPreview.PreviewSHA256, "profile_id": f.profile})
	compositionMutation(t, f.service, appservice.CoreMutationApplyRuntimePersistentRepair, payload, 956003)
	if err := persistent.refresh(t.Context(), f.service, f.profile); err != nil {
		t.Fatal("persistent installation", err)
	}
	ports := productionScopedEnhancements.ports
	ports.wake, ports.renewals = nil, nil
	normal := &scopedEnhancementController{ports: ports}
	config, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	// Same scalar network the real host TUN fixture independently installed;
	// Native joins it with actual DNS/owner at preparation and each renewal.
	network := &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, DNSEpoch: 2, RouteEpoch: 1}
	plans, err := f.service.BuildRuntimeCatalogRoutePlans(t.Context(), appservice.RuntimeCatalogPlanRequest{ProfileID: f.profile,
		ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, NetworkContext: network, NowUnixMS: time.Now().UnixMilli()})
	if err != nil {
		t.Fatal("actual initial ordinary OP133 plans", err)
	}
	canonical, err := routing.CanonicalRoutePlanSnapshotBytes(plans.BaselineSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	request := appservice.RuntimeEnhancementExecutionCollectionRequest{ProfileID: f.profile, ExpectedStateVersion: plans.SourceStateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: plans.CatalogIdentitySHA256, NetworkContext: network}
	result := appservice.RuntimeRoutePlanSnapshotResult{CanonicalPayload: canonical, ProfileID: plans.ProfileID, SourceStateVersion: plans.SourceStateVersion, Snapshot: plans.BaselineSnapshot}
	if err := normal.refresh(t.Context(), f.service, request, result); err != nil {
		t.Fatal("actual normal installation", err)
	}
	network.DNSEpoch++ // The original caller's detached DTO is never retained.
	beforeTemporary, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	beforePersistent, err := f.service.ReadRuntimePersistentRepairs(t.Context(), f.profile)
	if err != nil {
		t.Fatal(err)
	}
	oldTemporary, oldPersistent, oldNormal := temporary.owned, persistent.owned, normal.owned
	oldUntil := oldTemporary.RenewalDeadlineUnixMS()
	if oldUntil <= 0 || oldPersistent.RenewalDeadlineUnixMS() <= 0 || oldNormal.RenewalDeadlineUnixMS() <= 0 {
		t.Fatal("actual coexisting owned collections were not current")
	}
	// Wait against the original wall deadline; no clock or permission TTL is changed.
	if wait := time.Until(time.UnixMilli(oldUntil).Add(-scopedLeaseRenewalLead)); wait > 0 {
		time.Sleep(wait)
	}
	work := temporary.leaseRenewal()
	if work == nil || work.key != oldTemporary {
		t.Fatal("original temporary collection lost its renewal custody")
	}
	count, original, chosen, origin := begins.Load(), f.original.Load(), f.chosen.Load(), f.origin.Load()
	if err := work.refresh(t.Context()); err != nil {
		t.Fatal("actual temporary renewal callback", err)
	}
	if begins.Load() != count+1 || temporary.owned == oldTemporary || temporary.owned.RenewalDeadlineUnixMS() <= oldUntil || oldPersistent.RenewalDeadlineUnixMS() <= 0 {
		t.Fatal("renewal did not perform one fresh inspection while retaining the other old holder", begins.Load(), count)
	}
	ref, err := oldPersistent.ReadContextForRenewal(t.Context())
	if err != nil || ref.RefreshRequired {
		t.Fatal("second cohort did not reuse the already refreshed reader", err)
	}
	other := persistent.leaseRenewal()
	if other == nil {
		t.Fatal("persistent cohort lost its exact original renewal key")
	}
	if err := other.refresh(t.Context()); err != nil {
		t.Fatal("actual persistent renewal callback", err)
	}
	ordinary := normal.leaseRenewal()
	if ordinary == nil || ordinary.lane != 2 || ordinary.key != oldNormal {
		t.Fatal("normal F1 cohort lost its exact original renewal key")
	}
	if err := ordinary.refresh(t.Context()); err != nil {
		t.Fatal("actual normal F1 retained OP133 renewal callback", err)
	}
	if begins.Load() != count+1 || temporary.owned.RenewalDeadlineUnixMS() <= oldUntil || persistent.owned.RenewalDeadlineUnixMS() <= oldUntil ||
		normal.owned == oldNormal || normal.owned.RenewalDeadlineUnixMS() <= oldUntil ||
		f.original.Load() != original || f.chosen.Load() != chosen || f.origin.Load() != origin {
		t.Fatal("cohort renewal recaptured per record or issued a probe/business request", begins.Load(), count)
	}
	afterTemporary, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	afterPersistent, err := f.service.ReadRuntimePersistentRepairs(t.Context(), f.profile)
	if err != nil {
		t.Fatal(err)
	}
	if afterTemporary.Epoch != beforeTemporary.Epoch || !reflect.DeepEqual(afterTemporary.Records, beforeTemporary.Records) ||
		afterPersistent.Epoch != beforePersistent.Epoch || !reflect.DeepEqual(afterPersistent.Records, beforePersistent.Records) {
		t.Fatal("lease maintenance changed saved records, epochs, original evidence or directive expiry")
	}
	if wait := time.Until(time.UnixMilli(oldUntil).Add(20 * time.Millisecond)); wait > 0 {
		time.Sleep(wait)
	}
	if body, metadata, err := f.exchange(t); err != nil || metadata.RouteScopedExecution == nil || !reflect.DeepEqual(body, f.body) {
		t.Fatal("future complete body did not use the saved route beyond the old short lease", err)
	}
	if err := temporary.flush(t.Context(), f.service); err != nil {
		t.Fatal("original scoped transport use did not settle", err)
	}
	// A real owner Stop invalidates the latest callback too. An already queued
	// maintenance ticket may neither refresh metadata nor publish another cohort.
	stopped := normal.leaseRenewal()
	if stopped == nil {
		t.Fatal("current normal renewal missing before Stop negative control")
	}
	native.StopTun()
	if normal.leaseRenewal() != nil || stopped.refresh(t.Context()) == nil || begins.Load() != count+1 || !native.ScopedEnhancementExecutionRegistryEmpty() {
		t.Fatal("Stop allowed stale renewal to refresh or reinstall normal F1")
	}
	t.Log("actual Core/refresher/native callbacks: one inspection shared by normal+temporary+persistent cohorts, immutable saved records, no I/O during renewal, full future body beyond original lease, Stop rejects stale callback; host TUN fixture, not Android")
}

// Android clears the native actor on network loss. Its catalog may
// survive long enough to validate a new snapshot, but not the first dial.
// Keep the real clock and all authority checks throughout this transition.
func TestNativeCompositionReentryReplacesShortCaptureBeforeFirstDial(t *testing.T) {
	checkShortAdmission(t, true)
}

// Model a missed scheduled renewal without changing the network, expiring
// consent, or retrying the timer. An independent host build must replace an
// owner which is still installed but cannot cover a new socket's deadline.
func TestNativeCompositionRefreshAfterMissedRenewal(t *testing.T) {
	checkShortAdmission(t, false)
}

func checkShortAdmission(t *testing.T, reentry bool) {
	t.Helper()
	ports := productionScopedEnhancements.ports
	ports.wake, ports.renewals = nil, nil
	c := &scopedEnhancementController{ports: ports}
	var calls atomic.Int32
	f := newCompositionChainFixtureWithController(t, c, renewalCompositionReader(&calls))
	before := c.ownedCore.Binding()
	deadline := time.UnixMilli(before.ValidUntilUnixMS)
	owner := c.owned
	initial := calls.Load()
	previousCounts := map[string]int64{}
	appservice.AppendLearningCounts(previousCounts)
	if reentry {
		native.ClearRoutePlanSnapshot()
		if owner.Installed() {
			t.Fatal("network change failed to retire previous holder")
		}
	} else {
		config, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
		if err != nil {
			t.Fatal(err)
		}
		fresh := f.buildSnapshot(t, "same-network-still-usable", config.StateVersion)
		if fresh.GetExecute().GetBuildRoutePlanSnapshot() == nil || fresh.GetError() != nil ||
			!owner.Installed() || c.owned != owner || calls.Load() != initial {
			t.Fatal("fresh holder was inspected again or replaced", fresh.GetError(), calls.Load()-initial)
		}
	}
	if d := time.Until(deadline.Add(-3800 * time.Millisecond)); d > 0 {
		time.Sleep(d)
	}
	if reentry {
		advanceCompositionNetwork(t, f)
	} else if !owner.Installed() || !owner.Current() {
		t.Fatal("test did not retain a live short holder")
	}
	config, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	grants, err := f.service.ReadEnhancementGrants(t.Context(), f.profile)
	if err != nil || len(grants.Slots) == 0 {
		t.Fatal("missing original authorization", err)
	}
	old := time.Until(deadline)
	if old <= 0 || old >= native.ScopedSetupWindow {
		t.Fatal("did not reach the intended old deadline", old)
	}
	reply := f.buildSnapshot(t, "network-reacquire-snapshot", config.StateVersion)
	if reply.GetExecute().GetBuildRoutePlanSnapshot() == nil || reply.GetError() != nil {
		t.Fatal(reply.GetError())
	}
	if c.owned == nil || c.owned == owner || !c.owned.Installed() {
		t.Fatal("missing successor with a full setup window")
	}
	b := c.ownedCore.Binding()
	t.Log("prior left", old, "now left", time.Until(time.UnixMilli(b.ValidUntilUnixMS)), "capture replaced", b.CaptureID != before.CaptureID, "new reads", calls.Load()-initial)
	snapshot := reply.GetExecute().GetBuildRoutePlanSnapshot()
	if _, err := native.InstallRoutePlanSnapshotForOwnerJSON(string(snapshot.GetCanonicalSnapshotJson()), f.owner); err != nil {
		t.Fatal(err)
	}
	body, m, err := f.exchange(t)
	if err != nil || m == nil || m.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(f.body) {
		t.Fatal("first visit outside requested routing scope")
	}
	if time.Until(time.UnixMilli(b.ValidUntilUnixMS)) <= native.ScopedSetupWindow || b.CaptureID == before.CaptureID || b.CatalogCaptureID != before.CatalogCaptureID ||
		b.Publication != before.Publication || b.CollectionRevision != before.CollectionRevision ||
		b.ValidUntilUnixMS <= before.ValidUntilUnixMS || owner.Installed() {
		t.Fatal("bad credential handoff")
	}
	after, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	// A newly observed network can advance the evidence generation.
	if !after.StateVersion.Covers(config.StateVersion) || after.StateVersion != b.SourceStateVersion ||
		after.ConfigurationRevision != config.ConfigurationRevision ||
		!reflect.DeepEqual(after.Profile, config.Profile) ||
		!reflect.DeepEqual(after.SelectorOverrides, config.SelectorOverrides) ||
		!reflect.DeepEqual(after.RuntimePolicy, config.RuntimePolicy) ||
		!reflect.DeepEqual(after.RoutingPolicy, config.RoutingPolicy) ||
		!reflect.DeepEqual(after.RuleOverlays, config.RuleOverlays) {
		t.Fatal("user inputs changed")
	}
	saved, err := f.service.ReadEnhancementGrants(t.Context(), f.profile)
	if err != nil || saved.SourceStateVersion != after.StateVersion {
		t.Fatal("missing committed grants", err)
	}
	grants.SourceStateVersion = after.StateVersion
	if !reflect.DeepEqual(saved, grants) {
		t.Fatal("changed grant or slot")
	}
	currentCounts := map[string]int64{}
	appservice.AppendLearningCounts(currentCounts)
	if currentCounts["scopedAdmissionRefreshed"] != previousCounts["scopedAdmissionRefreshed"]+1 {
		t.Fatal("missing early recapture count")
	}
	if calls.Load()-initial != 1 || f.applicationRequests.Load() != 1 {
		t.Fatal("expected exactly one recapture and one user request", calls.Load()-initial, f.applicationRequests.Load())
	}
}

func advanceCompositionNetwork(t *testing.T, f *compositionChainFixture) {
	t.Helper()
	f.network.AndroidNetworkGeneration++
	f.network.Revision++
	f.network.DNSEpoch++
	f.network.RouteEpoch++
	if err := native.ClearDNSCaptureContext(f.owner); err != nil {
		t.Fatal(err)
	}
	raw, err := native.DNSCaptureStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Runtime string `json:"runtime_token"`
		DNS     string `json:"system_dns_publication_token"`
	}
	if err = json.Unmarshal([]byte(raw), &state); err != nil {
		t.Fatal(err)
	}
	source := resolver.DNSObservationSource{OwnerEpoch: f.owner, ArtifactSHA256: f.artifact,
		AndroidNetworkGeneration: f.network.AndroidNetworkGeneration, NetworkGeneration: f.network.Revision, DNSEpoch: f.network.DNSEpoch,
		NetworkContextID: fmt.Sprintf("dns-network-v1:%d:%d", f.network.AndroidNetworkGeneration, f.network.Revision)}
	source.DNSContextID = fmt.Sprintf("%s:dns:%d", source.NetworkContextID, f.network.DNSEpoch)
	encoded, err := json.Marshal(map[string]any{"expected_system_dns_publication_token": state.DNS, "expected_runtime_token": state.Runtime, "source": source})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = native.InstallDNSCaptureContextJSON(string(encoded)); err != nil {
		t.Fatal(err)
	}
}
