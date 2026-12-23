package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/netip"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestScopedRenewalHandoffsBelongToOneInstallation(t *testing.T) {
	a := &ScopedEnhancementExecutionCollection{private: &scopedEnhancementExecutionCollection{}}
	b := &ScopedEnhancementExecutionCollection{private: &scopedEnhancementExecutionCollection{}}
	first := &ScopedEnhancementExecution{installation: a.private}
	second := &ScopedEnhancementExecution{installation: a.private}
	if a.PendingTCPHandoffs() != nil || new(ScopedEnhancementExecution).BeginRouteScopedTCPHandoff() != nil {
		t.Fatal("unexpected setup without any active collection attempts")
	}
	finishFirst := first.BeginRouteScopedTCPHandoff()
	wait := a.PendingTCPHandoffs()
	finishSecond := second.BeginRouteScopedTCPHandoff()
	if wait == nil || wait != a.PendingTCPHandoffs() || b.PendingTCPHandoffs() != nil {
		t.Fatal("handoff signals escaped the original installation")
	}
	finishFirst()
	select {
	case <-wait:
		t.Fatal("second connection was still being established")
	default:
	}
	finishSecond()
	select {
	case <-wait:
	default:
		t.Fatal("last handoff did not wake the worker")
	}
	finishNext := first.BeginRouteScopedTCPHandoff()
	if next := a.PendingTCPHandoffs(); next == nil || next == wait {
		t.Fatal("next batch inherited a previous wakeup")
	}
	finishNext()
	if a.PendingTCPHandoffs() != nil {
		t.Fatal("empty batch retained a waiter")
	}
}

func TestScopedRenewalWakesOnlyTheOriginalCohort(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		before := observedRoutes.renewalNotified.Load()
		c := &ScopedEnhancementExecutionCollection{private: &scopedEnhancementExecutionCollection{}}
		finish := c.PauseTCPSelectionsForRenewal()
		active := c.private.renewing.Load()
		if active == nil {
			t.Fatal("missing renewal notification")
		}
		ctx, cancel := context.WithTimeout(context.Background(), tunnel.MaxRouteScopedValidationDuration)
		defer cancel()
		const readers = 32
		done := make(chan struct{}, readers)
		for range readers {
			go func() {
				active.wait(ctx)
				done <- struct{}{}
			}()
		}
		synctest.Wait()
		time.Sleep(3 * time.Millisecond)
		if len(done) != 0 {
			t.Fatal("waiters left before the publication")
		}
		finish()
		synctest.Wait()
		if len(done) != readers || c.private.renewing.Load() != nil || observedRoutes.renewalNotified.Load()-before != readers {
			t.Fatal("publication did not release all readers")
		}
		next := c.PauseTCPSelectionsForRenewal()
		defer next()
		current := c.private.renewing.Load()
		finish()
		if current == nil || current == active || c.private.renewing.Load() != current {
			t.Fatal("an old completion released the next cohort")
		}
		select {
		case <-current.done:
			t.Fatal("the new cohort reused a notification")
		default:
		}
	})
}

func TestScopedRenewalWaitPreservesTheOriginalDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		timedOut := observedRoutes.renewalTimeout.Load()
		canceled := observedRoutes.renewalCanceled.Load()
		gate := &scopedTCPRenewal{done: make(chan struct{})}
		start := time.Now()
		gate.wait(context.Background())
		if !time.Now().Equal(start) {
			t.Fatal("an unbounded call waited for maintenance")
		}
		for _, remaining := range []time.Duration{200, 25, 5, 0} {
			window := remaining * time.Millisecond
			ctx, cancel := context.WithTimeout(context.Background(), window)
			start = time.Now()
			gate.wait(ctx)
			cancel()
			if elapsed := time.Since(start); elapsed != min(window, tunnel.MaxRouteScopedValidationDuration)/5 {
				t.Fatalf("remaining %s, waited %s", window, elapsed)
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), tunnel.MaxRouteScopedValidationDuration)
		defer cancel()
		start = time.Now()
		time.AfterFunc(time.Millisecond, cancel)
		gate.wait(ctx)
		if time.Since(start) != time.Millisecond || ctx.Err() != context.Canceled {
			t.Fatal("pending renewal ignored cancellation")
		}
		if observedRoutes.renewalTimeout.Load()-timedOut != 3 || observedRoutes.renewalCanceled.Load()-canceled != 1 {
			t.Fatal("wait outcomes counted outside the matching deadline")
		}
	})
}

func TestScopedRenewalOnlyPausesNewTCPSelectionOnOutgoingHolder(t *testing.T) {
	c := &ScopedEnhancementExecutionCollection{private: &scopedEnhancementExecutionCollection{}}
	selected := &ScopedEnhancementExecution{installation: c.private}
	other := &ScopedEnhancementExecution{installation: &scopedEnhancementExecutionCollection{}}
	paused := func(s *ScopedEnhancementExecution, network string) bool {
		return s.SelectContext(t.Context(), tunnel.RouteResolution{Network: network}).DiagnosticReason == "scoped_renewal_in_progress"
	}
	end := selected.BeginRouteScopedTCPHandoff()
	idle := c.PendingTCPHandoffs()
	resume := c.PauseTCPSelectionsForRenewal()
	if !paused(selected, "tcp") || paused(selected, "udp") || paused(other, "tcp") {
		t.Fatal("maintenance crossed the outgoing TCP admission boundary")
	}
	select {
	case <-idle:
		t.Fatal("maintenance retired an existing setup")
	default:
	}
	end()
	resume()
	if paused(selected, "tcp") {
		t.Fatal("a failed refresh would leave the prior holder paused")
	}
}

func scopedRenewalSource(s *routeNativeInspectionSession) appservice.RuntimeEnhancementExecutionSourceReference {
	h := s.header
	return appservice.RuntimeEnhancementExecutionSourceReference{CatalogCaptureID: h.CatalogCaptureID, CaptureID: h.CaptureID,
		IssuedAtUnixMS: h.IssuedAtUnixMS, ValidUntilUnixMS: h.ValidUntilUnixMS,
		Publication: appservice.RuntimeCatalogPublication{OwnerEpoch: h.OwnerEpoch, ArtifactSHA256: h.LoadedArtifactSHA256,
			NativeEpoch: h.Source.NativeEpoch, RuleRevision: h.Source.RuleRevision, ProxyRevision: h.Source.ProxyRevision}}
}

func TestScopedRenewalWholeTemporaryCohortSharesOneFreshCaptureAndRejectsOldPublicReads(t *testing.T) {
	socks := newScopedSOCKSFixture(t)
	f, first, grant := temporaryScopedRealFixture(t, socks)
	socks.mu.Lock()
	socks.allowedTCP["second-scope.example:80"] = true
	socks.mu.Unlock()
	if _, _, err := scopedTCPExchangeDestination(t, "second-scope.example", 80, netip.MustParseAddr("8.8.8.8")); err != nil {
		t.Fatal(err)
	}
	second := temporaryScopedObservedForHost(t, f, "second-scope.example")
	temporaryScopedRealApply(t, f, first, grant, 49881)
	temporaryScopedRealApply(t, f, second, grant, 49882)
	holder, saved := temporaryScopedRealCollection(t, f, nil)
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), holder, nil); err != nil {
		t.Fatal(err)
	}
	old := holder.private.native
	before := scopedRenewalSource(old)
	request, err := holder.ReadContextForRenewal(t.Context())
	if err != nil || request.CatalogCaptureID != old.header.CatalogCaptureID {
		t.Fatal("owned whole-cohort metadata authority", err, request)
	}
	// Explicit Core Refresher updates its accepted reader cache and calls the
	// existing native Begin exactly once, without Admitting another catalog.
	// These unverified legacy records keep their earlier original observation
	// deadlines; this multi-record control proves cohort identity, not renewal
	// of those independent deadlines.
	time.Sleep(2 * time.Millisecond)
	if err := f.service.RefreshRuntimeScopedExecutionMetadata(t.Context(), f.profile.ID, request.CatalogCaptureID, request.Publication); err != nil {
		t.Fatal("real cached-reader explicit renewal", err)
	}
	current := currentRouteNativeInspection
	if current == old || current.header.ValidUntilUnixMS <= old.header.ValidUntilUnixMS || old.header.ValidUntilUnixMS != before.ValidUntilUnixMS {
		t.Fatal("new inspection failed to advance while old deadline changed")
	}
	if _, err := ValidateRouteNativeInspectionReadJSON(before.CaptureID, before.CatalogCaptureID); err == nil {
		t.Fatal("old public capture/read token was revived by installed custody")
	}
	if err := ValidateRuntimeEnhancementExecutionSource(t.Context(), before); err != nil || holder.RenewalDeadlineUnixMS() <= 0 {
		t.Fatal("still-installed exact private old source lost its original remaining time", err)
	}
	forged := before
	forged.ValidUntilUnixMS++
	if err := ValidateInstalledScopedExecutionSource(t.Context(), forged); err == nil {
		t.Fatal("installed-source facet accepted a caller-extended header")
	}
	next, after := temporaryScopedRealCollection(t, f, nil)
	if len(next.private.leases) != 2 || !reflect.DeepEqual(saved.Records, after.Records) {
		t.Fatal("metadata rebind changed records or lost a cohort member")
	}
	for _, lease := range next.private.leases {
		if lease.Grant().Binding().CaptureID != current.header.CaptureID {
			t.Fatal("per-record refresh split one cohort into incompatible sources")
		}
	}
	if currentRouteNativeInspection != current {
		t.Fatal("a second per-record inspection replaced the common fresh source")
	}
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), next, holder); err != nil {
		t.Fatal(err)
	}
	if err := ValidateRuntimeEnhancementExecutionSource(t.Context(), before); err == nil {
		t.Fatal("retired private holder revived an arbitrary old source")
	}
	deadline, capture := next.RenewalDeadlineUnixMS(), currentRouteNativeInspection
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := f.service.RefreshRuntimeScopedExecutionMetadata(ctx, f.profile.ID, request.CatalogCaptureID, request.Publication); err == nil ||
		currentRouteNativeInspection != capture || next.RenewalDeadlineUnixMS() != deadline {
		t.Fatal("failed refresh extended or replaced the original source")
	}
	clearInstalledTemporaryTargetScopedHolder()
	if next.RenewalDeadlineUnixMS() != 0 || next.RenewalScheduleDeadlineUnixMS() != 0 {
		t.Fatal("Stop/clear retained a renewal ticket")
	}
	if _, err := next.ReadContextForRenewal(t.Context()); err == nil {
		t.Fatal("cleared old holder could prepare another renewal")
	}
	if err := ValidateInstalledScopedExecutionSource(t.Context(), scopedRenewalSource(current)); err == nil {
		t.Fatal("installed-only source facet borrowed a global public current token after clear")
	}
}

func TestScopedRenewalTemporaryAndPersistentKeepIndependentOwnedSessions(t *testing.T) {
	f, persistentPreview := persistentScopedActualFixture(t)
	persistentRead := persistentScopedActualApply(t, f, persistentPreview, 91921)
	persistent := persistentScopedActualInstall(t, f, persistentRead, nil)
	config := enhancementGrantNativeConfig(t, f.f.service, f.f.profile.ID)
	read, err := f.f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.f.profile.ID, Target: &f.r.Target})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := f.f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRoutePreviewRequest{
		Context:              appservice.RuntimeTemporaryTargetRouteContextRequest{ProfileID: f.f.profile.ID, ExpectedConfigurationRevision: config.ConfigurationRevision},
		ExpectedSlotRevision: read.SlotRevision, ComparisonReference: f.r.Ticket.VerificationID, SelectedCandidateReference: f.r.ScopedSelectedCandidateReference, DurationSeconds: 300}, nativeScopedComparisonPort{})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]string{"expected_slot_revision": preview.SlotRevision, "preview_id": preview.PreviewID,
		"preview_sha256": preview.PreviewSHA256, "profile_id": f.f.profile.ID})
	if _, err := f.f.service.ExecuteCoreMutation(t.Context(), enhancementGrantNativeMutation(t, appservice.CoreMutationApplyRuntimeTemporaryTargetRoute, payload, 91922)); err != nil {
		t.Fatal(err)
	}
	temporary, saved := temporaryScopedRealCollection(t, f.f, nil)
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), temporary, nil); err != nil {
		t.Fatal(err)
	}
	// The ordinary learning/automatic-routing holder shares the actual original
	// source with both repairs. A repair-only refresh must not retire it early.
	core := scopedCollectionCore(t, f.f, ScopedEnhancementPlanningContext{Network: routing.NetworkContext{
		AndroidNetworkGeneration: 7, Generation: 3, DNSEpoch: 2, RouteEpoch: 1,
		IPv4Available: true, Transport: routing.NetworkTransportWiFi}})
	normal := scopedCollectionPrepare(t, core)
	if err := InstallScopedEnhancementExecutionCollection(t.Context(), normal, nil); err != nil {
		t.Fatal(err)
	}
	normalDeadline := normal.ValidUntilUnixMS()
	uninstalled := scopedCollectionPrepare(t, core)
	if normal.RenewalDeadlineUnixMS() != normalDeadline || uninstalled.RenewalDeadlineUnixMS() != 0 || uninstalled.RenewalScheduleDeadlineUnixMS() != 0 {
		t.Fatal("ordinary renewal deadline did not require exact installed custody")
	}
	assertScopedRenewalScheduleDoesNotEnterSourceValidation(t, normal, temporary, persistent)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := normal.ReadContextForRenewal(cancelled); err == nil || normal.ValidUntilUnixMS() != normalDeadline {
		t.Fatal("cancelled ordinary maintenance produced authority or extended its source")
	}
	oldPersistentDeadline := persistent.RenewalDeadlineUnixMS()
	oldSource := scopedRenewalSource(persistent.private.native)
	meta, err := temporary.ReadContextForRenewal(t.Context())
	if err != nil || !meta.RefreshRequired {
		t.Fatal(err, meta)
	}
	time.Sleep(2 * time.Millisecond)
	if err := f.f.service.RefreshRuntimeScopedExecutionMetadata(t.Context(), f.f.profile.ID, meta.CatalogCaptureID, meta.Publication); err != nil {
		t.Fatal(err)
	}
	shared := currentRouteNativeInspection
	if !normal.Current() || normal.ValidUntilUnixMS() != normalDeadline || uninstalled.Current() ||
		ValidateInstalledScopedExecutionSource(t.Context(), oldSource) != nil {
		t.Fatal("metadata refresh retired/renewed installed ordinary F1 custody or preserved an uninstalled actor")
	}
	nextTemporary, currentRecords := temporaryScopedRealCollection(t, f.f, nil)
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), nextTemporary, temporary); err != nil {
		t.Fatal(err)
	}
	if persistent.RenewalDeadlineUnixMS() != oldPersistentDeadline || !persistent.Installed() ||
		ValidateRuntimeEnhancementExecutionSource(t.Context(), oldSource) != nil || !reflect.DeepEqual(saved.Records, currentRecords.Records) {
		t.Fatal("temporary metadata renewal killed/renewed independent persistent custody")
	}
	other, err := persistent.ReadContextForRenewal(t.Context())
	if err != nil || other.RefreshRequired {
		t.Fatal("second cohort failed to reuse already fresh common inspection", err, other)
	}
	persistentRead, err = f.f.service.ReadRuntimePersistentRepairs(t.Context(), f.f.profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	nextPersistent := persistentScopedActualInstall(t, f, persistentRead, persistent)
	if currentRouteNativeInspection != shared || nextPersistent.private.native != shared || nextTemporary.private.native != shared ||
		nextPersistent.RenewalDeadlineUnixMS() <= oldPersistentDeadline || nextTemporary.RenewalDeadlineUnixMS() <= 0 {
		t.Fatal("cohort renewal duplicated capture or killed the first refreshed cohort")
	}
	if _, err := ValidateRouteNativeInspectionReadJSON(oldSource.CaptureID, oldSource.CatalogCaptureID); err == nil ||
		ValidateInstalledScopedExecutionSource(t.Context(), oldSource) != nil || !normal.Current() || normal.ValidUntilUnixMS() != normalDeadline {
		t.Fatal("old public context revived or still-installed ordinary F1 custody was lost")
	}
	ordinary, err := normal.ReadContextForRenewal(t.Context())
	if err != nil || ordinary.RefreshRequired {
		t.Fatal("ordinary third cohort did not reuse the already fresh actual inspection", err, ordinary)
	}
	nextNormal := scopedCollectionPrepare(t, scopedCollectionCore(t, f.f, ScopedEnhancementPlanningContext{Network: core.Planning().Network}))
	if err := InstallScopedEnhancementExecutionCollection(t.Context(), nextNormal, normal); err != nil ||
		currentRouteNativeInspection != shared || nextNormal.RenewalDeadlineUnixMS() <= normalDeadline ||
		normal.RenewalDeadlineUnixMS() != 0 || ValidateInstalledScopedExecutionSource(t.Context(), oldSource) == nil {
		t.Fatal("whole ordinary third cohort did not renew through genuine Core/Native authority", err)
	}
	if body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8")); err != nil || m.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 {
		t.Fatal("renewed temporary route lost actual body", err)
	}
	r := currentRecords.Records[0]
	revoke, _ := json.Marshal(map[string]any{"profile_id": f.f.profile.ID, "record_id": r.Scoped.RecordID, "expected_record_revision": r.Revision,
		"expected_record_sha256": r.Scoped.IdentitySHA256, "expected_slot_revision": currentRecords.RecordSlotRevisions[r.Scoped.RecordID]})
	if _, err := f.f.service.ExecuteCoreMutation(t.Context(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeRuntimeTemporaryTargetRoute, revoke, 91923)); err != nil {
		t.Fatal(err)
	}
	empty, _ := temporaryScopedRealCollection(t, f.f, nil)
	if err := InstallTemporaryTargetScopedExecutionCollection(t.Context(), empty, nextTemporary); err != nil {
		t.Fatal(err)
	}
	if body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8")); err != nil || m.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 || f.good.Load() != 3 {
		t.Fatal("independent renewed persistent route lost actual body after temporary revoke", err)
	}
	clearInstalledPersistentTargetScopedHolder()
	if nextPersistent.RenewalDeadlineUnixMS() != 0 || nextPersistent.RenewalScheduleDeadlineUnixMS() != 0 {
		t.Fatal("Stop/clear kept independent persistent renewal authority")
	}
	f.f.inner.ForceSet("DIRECT")
	f.f.inner.ForceSet("local-proxy")
	if nextNormal.Current() || ValidateInstalledScopedExecutionSource(t.Context(), scopedRenewalSource(shared)) == nil {
		t.Fatal("ordinary F1 retained custody revived after real native selection ABA")
	}
	if nextNormal.RenewalScheduleDeadlineUnixMS() <= 0 {
		t.Fatal("passive original timer metadata was confused with source authority")
	}
	if _, err := nextNormal.ReadContextForRenewal(t.Context()); err == nil {
		t.Fatal("passive timer metadata revived a source changed by native selection ABA")
	}
	clearInstalledScopedEnhancements()
	if nextNormal.Installed() || nextNormal.RenewalDeadlineUnixMS() != 0 || nextNormal.RenewalScheduleDeadlineUnixMS() != 0 || ValidateInstalledScopedExecutionSource(t.Context(), oldSource) == nil {
		t.Fatal("Stop/clear retained ordinary F1 old-source authority")
	}
	if _, err := nextNormal.ReadContextForRenewal(t.Context()); err == nil {
		t.Fatal("cleared ordinary cohort produced renewal authority")
	}
}

func assertScopedRenewalScheduleDoesNotEnterSourceValidation(t *testing.T, normal *ScopedEnhancementExecutionCollection, temporary *TemporaryTargetScopedExecutionCollection, persistent *PersistentRepairScopedExecutionCollection) {
	t.Helper()
	rows := []struct {
		name     string
		deadline int64
		schedule func() int64
		current  func() int64
		read     func(context.Context) (ScopedExecutionRenewalReference, error)
	}{
		{"ordinary", normal.RenewalDeadlineUnixMS(), normal.RenewalScheduleDeadlineUnixMS, normal.RenewalDeadlineUnixMS, normal.ReadContextForRenewal},
		{"temporary", temporary.RenewalDeadlineUnixMS(), temporary.RenewalScheduleDeadlineUnixMS, temporary.RenewalDeadlineUnixMS, temporary.ReadContextForRenewal},
		{"persistent", persistent.RenewalDeadlineUnixMS(), persistent.RenewalScheduleDeadlineUnixMS, persistent.RenewalDeadlineUnixMS, persistent.ReadContextForRenewal},
	}
	for _, row := range rows {
		if row.deadline <= time.Now().UnixMilli() {
			t.Fatal(row.name, "actual current installed deadline required")
		}
	}
	// Hold the actual native source gate, not a fabricated positive witness.
	// The old Current-based metadata path fails closed here. Timer reads must
	// still return only their original immutable deadline without entering it.
	func() {
		operations.Lock()
		defer operations.Unlock()
		capture := currentRouteNativeInspection
		for _, row := range rows {
			if got := row.schedule(); got != row.deadline {
				t.Error(row.name, "timer metadata entered source validation", got, row.deadline)
			}
			if row.current() != 0 {
				t.Fatal(row.name, "contended source became executable from timer metadata")
			}
			if _, err := row.read(t.Context()); err == nil {
				t.Fatal(row.name, "timer metadata bypassed the real renewal source gate")
			}
		}
		if currentRouteNativeInspection != capture {
			t.Fatal("timer reads replaced the native capture")
		}
	}()
	for _, row := range rows {
		if row.current() != row.deadline || row.schedule() != row.deadline {
			t.Fatal(row.name, "timer reads extended or retired the original cohort")
		}
	}
}

func TestScopedVerifiedDestinationUsesActualCurrentProvenance(t *testing.T) {
	now := time.Now().UnixMilli()
	for _, test := range []struct {
		name, source, confidence, original string
		until                              int64
		fake, want                         bool
	}{
		{"current_dns", "dns", "corroborated", "8.8.8.8", now + 1000, false, true},
		{"expired_dns", "dns", "corroborated", "8.8.8.8", now, false, false},
		{"DNS_without_lease", "dns", "corroborated", "8.8.8.8", 0, false, false},
		{"current_leased_hosts", "hosts", "corroborated", "8.8.8.8", now + 1000, false, true},
		{"expired_hosts", "hosts", "corroborated", "8.8.8.8", now, false, false},
		{"current_static_hosts", "hosts", "current_mapping", "8.8.8.8", 0, false, true},
		{"explicit_no_resolver_lease", "explicit", "observed", "", 0, false, true},
		{"sniffed_no_resolver_lease", "sniffed", "observed", "", 0, false, true},
		{"unverified_mapping", "hosts", "unverified", "8.8.8.8", 0, false, false},
		{"different_original_ip", "hosts", "current_mapping", "1.1.1.1", 0, false, false},
		{"fake_ip", "fake_ip", "current_mapping", "8.8.8.8", 0, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := tunnel.RouteResolution{Host: "example.com", DestinationIP: "8.8.8.8", OriginalDestinationIP: test.original, DestinationPort: 443,
				Network: "tcp", HostSource: test.source, HostConfidence: test.confidence, DNSValidUntilUnixMS: test.until, DestinationIsFakeIP: test.fake}
			target, err := routeResolutionTarget(r, now)
			got := err == nil && scopedNativeDestinationCurrent(target, r, now)
			if got != test.want {
				t.Fatal("current actual first-match provenance classification", got, test.want, err, target)
			}
		})
	}
}
