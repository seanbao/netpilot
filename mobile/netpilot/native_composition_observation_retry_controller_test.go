//go:build netpilot_native_composition

package netpilot

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// These are independent actual parser/public-consent/socket fixtures. Only the
// existing tagged host TUN/platform lifecycle is simulated, not the owner,
// Current, Core/native holder, observation, terminal receipt or durable ACK.
// The existing worker lock prevents another consumer from taking this fixture's
// real hint; it neither creates one nor changes the original retry deadline.

func observationRetryWaitOriginalDeadline(t *testing.T, deadline time.Time) {
	t.Helper()
	if deadline.IsZero() || time.Until(deadline) > 500*time.Millisecond {
		t.Fatal("maintenance retry lost its original 500ms ceiling")
	}
	if wait := time.Until(deadline); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-t.Context().Done():
			t.Fatal("waiting for original maintenance deadline cancelled")
		}
	}
	if time.Now().Before(deadline) {
		t.Fatal("original maintenance retry deadline has not elapsed")
	}
}

// Called only after releasing any original body and actual lifecycle Stop.
// Original terminal timestamps, not a new timeout or ACK, bound cleanup.
func observationRetryPruneOriginalTerminals(t *testing.T, deadlines []int64, drainCount func() int) {
	t.Helper()
	var latest int64
	for _, deadline := range deadlines {
		latest = max(latest, deadline)
	}
	if latest > 0 {
		if wait := time.Until(time.UnixMilli(latest)); wait > 0 {
			timer := time.NewTimer(wait)
			defer timer.Stop()
			select {
			case <-timer.C:
			case <-t.Context().Done():
				t.Error("original terminal cleanup cancelled")
			}
		}
	}
	if count := drainCount(); count != 0 {
		t.Error("production expiry pruning retained owned terminal rows", count)
	}
}

func observationRetryFinishHeld(t *testing.T, f *retirementControllerFixture, held <-chan retirementControllerExchange, finished *bool) {
	t.Helper()
	select {
	case <-held:
		*finished = true
		t.Fatal("maintenance expired by terminating the original held body")
	default:
	}
	f.held.Store(false)
	select {
	case f.gate <- struct{}{}:
	case <-time.After(time.Second):
		t.Fatal("original controlled origin no longer awaiting body release")
	}
	var result retirementControllerExchange
	select {
	case result = <-held:
		*finished = true // Cleanup must not consume an already inspected body twice.
	case <-time.After(time.Second):
		t.Fatal("original body did not complete after owned release")
	}
	if result.err != nil || result.metadata == nil || result.metadata.RouteScopedExecution == nil || !reflect.DeepEqual(result.body, f.body) {
		t.Fatal("original allocated body was truncated/replayed", result.err)
	}
}

func observationRetryActualOrdinaryMatch(t *testing.T, f *retirementControllerFixture, held <-chan retirementControllerExchange, finished *bool) {
	t.Helper()
	selector, ok := tunnel.Proxies()["Review"].Adapter().(interface{ Set(string) error })
	if !ok {
		t.Fatal("actual manual selector facet unavailable")
	}
	if err := selector.Set("alternate"); err != nil {
		t.Fatal("actual original selection change", err)
	}
	// Set advances the real structural publication. Ordinary matching needs
	// a current binding catalog before it can publish an observed settlement.
	// This is one actual parser-object capture, not Core consent, installation,
	// renewal of an old holder/permit or a second ordinary business request.
	capture, err := native.BeginRouteAuthorityCatalogReadJSON()
	if err != nil {
		t.Fatal("one actual current-structure metadata capture failed", err)
	}
	t.Logf("actual current structural metadata capture: extra_metadata_captures=1 capture_sha256=%x; old grant/holder/deadlines not renewed, extra_ordinary_requests=1", sha256.Sum256([]byte(capture)))
	// The old handler has already entered its own gate. Only subsequent
	// requests stop entering that gate; this does not release the old body.
	f.held.Store(false)
	body, metadata, err := f.exchange(t)
	t.Logf("one extra actual ordinary request result: metadata_known=%v scoped=%v full_body_match=%v body_sha256=%x error=%v original_count=%d chosen_count=%d origin_count=%d",
		metadata != nil, metadata != nil && metadata.RouteScopedExecution != nil, reflect.DeepEqual(body, f.body), sha256.Sum256(body), err,
		f.original.Load(), f.chosen.Load(), f.origin.Load())
	if err != nil || metadata == nil || metadata.RouteScopedExecution != nil || !reflect.DeepEqual(body, f.body) {
		t.Fatal("new genuine ordinary original match did not complete independently", err)
	}
	select {
	case <-held:
		*finished = true
		t.Fatal("ordinary source maintenance terminated or released the original held body")
	default:
	}
	t.Logf("one extra actual ordinary request after real selector change: scoped=false full_body_sha256=%x; original allocated body remains held", sha256.Sum256(body))
}

// A renewal is dispatched after the worker releases its main mutex. Fence both
// companion lanes before creating this case's native owner or publishing its
// holder. An old callback which enters later must fail its original custody
// check; no current-holder callback can have been dispatched under this lock.
func observationRetryPeerLaneBarrier(temporary, persistent *sync.Mutex) {
	temporary.Lock()
	persistent.Lock()
	persistent.Unlock()
	temporary.Unlock()
}

func observationRetryEnterFixture(t *testing.T) {
	t.Helper()
	productionScopedEnhancements.mu.Lock()
	// Registered before the fixture, so every actual Stop/queue prune/native
	// restore/Service cleanup finishes before the process worker is released.
	t.Cleanup(productionScopedEnhancements.mu.Unlock)
	observationRetryPeerLaneBarrier(&productionTemporaryTargets.mu, &productionPersistentRepairs.mu)
}

func observationRetryTemporaryFixture(t *testing.T, nonce uint64, controllers ...*temporaryTargetScopedController) (*retirementControllerFixture, *temporaryTargetScopedController) {
	t.Helper()
	c := &productionTemporaryTargets
	if len(controllers) > 1 || len(controllers) == 1 && controllers[0] == nil {
		t.Fatal("one actual temporary controller is required")
	}
	if len(controllers) == 1 {
		c = controllers[0]
	}
	f := newRetirementControllerFixture(t, false, nonce)
	read, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile, Target: &f.target})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: f.context, ExpectedSlotRevision: read.SlotRevision, DurationSeconds: 300, SelectedCandidateReference: f.selected}, newNativeTemporaryTargetReader().(appservice.RuntimeTemporaryTargetScopedPrepareReader))
	if err != nil {
		t.Fatal("actual temporary permission review", err)
	}
	payload, _ := json.Marshal(map[string]any{"expected_slot_revision": preview.SlotRevision, "preview_id": preview.PreviewID, "preview_sha256": preview.PreviewSHA256, "profile_id": f.profile})
	_ = compositionMutation(t, f.service, appservice.CoreMutationApplyRuntimeTemporaryTargetRoute, payload, nonce+1)
	if err := c.refresh(t.Context(), f.service, f.profile); err != nil {
		t.Fatal("actual temporary holder publication", err)
	}
	return f, c
}

func TestNativeCompositionTemporaryObservationRetryExpiresWithoutReplayingClosedCore(t *testing.T) {
	observationRetryEnterFixture(t)
	f, c := observationRetryTemporaryFixture(t, 957001)
	var held <-chan retirementControllerExchange
	bodyFinished := false
	defer func() {
		f.releaseAndJoinHeld(t)
		rows := native.DrainRuntimeTemporaryTargetScopedUses(128)
		deadlines := make([]int64, 0, len(rows))
		for _, row := range rows {
			deadlines = append(deadlines, row.Facts().SettledAtUnixMS+500)
		}
		native.StopTun()
		observationRetryPruneOriginalTerminals(t, deadlines, func() int { return len(native.DrainRuntimeTemporaryTargetScopedUses(128)) })
		if !native.TemporaryTargetScopedExecutionRegistryEmpty() {
			t.Error("actual Stop retained temporary holder")
		}
		c.mu.Lock()
		if c.service == f.service {
			c.owned, c.service, c.profile = nil, nil, ""
		}
		c.mu.Unlock()
	}()
	if err := c.flushOwned(t.Context()); err != nil {
		t.Fatal("settle original pre-case maintenance", err)
	}
	before := native.RuntimeTemporaryTargetObservationSequence()
	var owned *native.TemporaryTargetScopedExecutionCollection
	original, chosen, origin := f.original.Load(), f.chosen.Load(), f.origin.Load()
	func() {
		// The main worker mutex does not cover its earlier lease-renewal
		// reads. Keep those reads out of the one actual scoped admission.
		c.mu.Lock()
		defer c.mu.Unlock()
		owned = c.owned
		if owned == nil || !owned.Installed() || c.service != f.service || c.profile != f.profile {
			t.Fatal("case lacks genuine original acknowledged holder")
		}
		held = f.hold(t)
	}()
	afterHeld := native.RuntimeTemporaryTargetObservationSequence()
	observationRetryActualOrdinaryMatch(t, f, held, &bodyFinished)
	sequence := native.RuntimeTemporaryTargetObservationSequence()
	pending := native.RuntimeTemporaryTargetObservationPending()
	usesCount := len(native.DrainRuntimeTemporaryTargetScopedUses(128))
	t.Logf("temporary original maintenance precondition: before=%d after_held=%d sequence=%d pending=%v actual_uses_count=%d original_count=%d chosen_count=%d origin_count=%d extra_ordinary_requests=1",
		before, afterHeld, sequence, pending, usesCount, f.original.Load(), f.chosen.Load(), f.origin.Load())
	if sequence <= before || sequence <= afterHeld || !pending || usesCount != 0 {
		t.Fatal("actual ordinary original settlement did not produce maintenance-only hint")
	}
	if f.original.Load() != original || f.chosen.Load() != chosen+2 || f.origin.Load() != origin+2 {
		t.Fatal("new fixture must contain one held body and exactly one independent ordinary request")
	}
	if err := f.service.Close(); err != nil {
		t.Fatal(err)
	}
	// Closed lifecycle is unavailable temporary cohort authority. The exact
	// Source sentinel is valid here; the fixture also changed native source,
	// so this assertion does not identify a unique internal rejection site.
	if err := c.flushOwned(t.Context()); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Fatal("closed-Core temporary cohort admission must be rejected without ACKing a terminal", err)
	}
	deadline := c.observationRetryUntil
	if c.observationSequence != sequence || c.owned != owned || c.service != f.service || c.profile != f.profile || !native.RuntimeTemporaryTargetObservationPending() || len(native.DrainRuntimeTemporaryTargetScopedUses(128)) != 0 {
		t.Fatal("failed maintenance lost hint/holder or synthesized a terminal")
	}
	observationRetryWaitOriginalDeadline(t, deadline)
	if err := c.flushOwned(t.Context()); err != nil {
		t.Fatal("expired hint retried closed Core rather than acknowledging maintenance", err)
	}
	if c.observationSequence != sequence || c.observationRetryUntil != deadline || c.owned != owned || c.service != f.service || c.profile != f.profile || native.RuntimeTemporaryTargetObservationSequence() != sequence || native.RuntimeTemporaryTargetObservationPending() || len(native.DrainRuntimeTemporaryTargetScopedUses(128)) != 0 {
		t.Fatal("hint expiry renewed budget, replaced holder or ACKed a nonexistent terminal")
	}
	observationRetryFinishHeld(t, f, held, &bodyFinished)
	rows := native.DrainRuntimeTemporaryTargetScopedUses(128)
	if len(rows) != 1 || rows[0].Execution() == nil || rows[0].Execution().Current() || !native.RuntimeTemporaryTargetScopedUsesPending(rows) {
		t.Fatal("closed Core revived allocation or maintenance ACK consumed original terminal")
	}
	facts := rows[0].Facts()
	if facts.DialOutcome != "returned_connection" || facts.UploadBytes == 0 || facts.DownloadBytes < uint64(len(f.body)) || f.original.Load() != original || f.chosen.Load() != chosen+2 || f.origin.Load() != origin+2 {
		t.Fatal("original held body was replayed/truncated or mislabeled")
	}
	t.Logf("actual temporary match -> closed Core refresh failure -> original 500ms hint ACK only; held body complete once SHA256=%x; no terminal ACK, no Android proof", sha256.Sum256(f.body))
}

// The peer is already dispatched and owns its lane until explicitly released.
// The original production one-shot admission must fail after its unchanged
// 50ms cooperation window. The test-only barrier waits before the case starts.
func TestObservationRetryPrecaseBarrierWaitsDispatchedPeerBeyondAdmissionWindow(t *testing.T) {
	c := &temporaryTargetScopedController{}
	var persistent sync.Mutex
	entered, release, peerDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	releasePeer := func() { once.Do(func() { close(release) }) }
	t.Cleanup(releasePeer)
	go func() {
		c.mu.Lock()
		close(entered)
		<-release
		c.mu.Unlock()
		close(peerDone)
	}()
	<-entered
	started := time.Now()
	if err := c.flushOwned(t.Context()); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Fatal("original one-shot setup did not reject the held peer lane", err)
	}
	if time.Since(started) < 50*time.Millisecond {
		t.Fatal("control did not hold the peer beyond the original admission window")
	}
	persistent.Lock()
	barrierStarted, barrierDone := make(chan struct{}), make(chan struct{})
	go func() {
		close(barrierStarted)
		observationRetryPeerLaneBarrier(&c.mu, &persistent)
		close(barrierDone)
	}()
	<-barrierStarted
	select {
	case <-barrierDone:
		persistent.Unlock()
		t.Fatal("barrier skipped a dispatched peer")
	default:
	}
	releasePeer()
	<-peerDone
	select {
	case <-barrierDone:
		persistent.Unlock()
		t.Fatal("barrier skipped the persistent lane")
	default:
	}
	persistent.Unlock()
	select {
	case <-barrierDone:
	case <-time.After(time.Second):
		t.Fatal("pre-case barrier did not return after both peers released")
	}
	// Exercise the same admission guard without draining or acknowledging any
	// process-global native observation in this mutex-only control.
	if err := lockScopedLeaseRenewal(t.Context(), &c.mu); err != nil {
		t.Fatal("released pre-case barrier retained the lane", err)
	}
	c.mu.Unlock()
	t.Log("controlled dispatched peer exceeded50ms; original one-shot rejected, pre-case barrier joined both lanes; no production budget changed")
}

// A barrier alone cannot join a dispatched callback which has not entered its
// lane. Publishing a genuine successor under the earlier main lock makes that
// old callback fail its captured custody check, even when Core is now closed.
// This control uses a separate controller with the real Core/native methods;
// the global worker cannot contend for its passive ticket-capture mutex. The
// original two production-controller scenarios retain their global instances.
func TestObservationRetryPrecaseLatePeerKeepsOriginalCustodyGuard(t *testing.T) {
	observationRetryEnterFixture(t)
	f, c := observationRetryTemporaryFixture(t, 959001, &temporaryTargetScopedController{})
	defer func() {
		f.releaseAndJoinHeld(t)
		native.StopTun()
		c.mu.Lock()
		if c.service == f.service {
			c.owned, c.service, c.profile = nil, nil, ""
		}
		c.mu.Unlock()
	}()
	if err := c.flushOwned(t.Context()); err != nil {
		t.Fatal("settle actual control fixture maintenance", err)
	}
	work := c.leaseRenewal()
	if work == nil {
		t.Fatal("actual installed collection has no original renewal ticket")
	}
	old := c.owned
	originalDeadline := work.deadline
	if work.key != old || originalDeadline <= time.Now().UnixMilli() || originalDeadline != old.RenewalScheduleDeadlineUnixMS() {
		t.Fatal("captured ticket lost the exact actual holder or original deadline")
	}
	dispatched, enterLane, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	var once sync.Once
	releasePeer := func() { once.Do(func() { close(enterLane) }) }
	joined := false
	t.Cleanup(func() {
		releasePeer()
		if !joined {
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Error("late owned peer did not join during cleanup")
			}
		}
	})
	go func() {
		close(dispatched)
		<-enterLane
		done <- work.refresh(t.Context())
	}()
	<-dispatched
	observationRetryPeerLaneBarrier(&c.mu, &productionPersistentRepairs.mu)
	// This is the actual production refresh/install, not assignment of a fake
	// key or clearing controller state to manufacture isolation.
	c.mu.Lock()
	err := c.refreshLocked(t.Context(), f.service, f.profile)
	next := c.owned
	c.mu.Unlock()
	if err != nil || next == nil || next == old || !next.Installed() {
		t.Fatal("actual successor publication did not replace original custody", err)
	}
	original, chosen, origin := f.original.Load(), f.chosen.Load(), f.origin.Load()
	if err := f.service.Close(); err != nil {
		t.Fatal(err)
	}
	releasePeer()
	select {
	case err := <-done:
		joined = true
		if err != nil {
			t.Fatal("late old ticket entered closed Core/native preparation", err)
		}
	case <-time.After(time.Second):
		t.Fatal("late old ticket did not return through original custody guard")
	}
	if work.key != old || work.deadline != originalDeadline || c.owned != next || c.service != f.service || c.profile != f.profile || f.original.Load() != original || f.chosen.Load() != chosen || f.origin.Load() != origin {
		t.Fatal("late peer changed successor custody or sent another business request")
	}
	t.Log("independent real controller old ticket dispatched before lane entry; actual successor install under main lock; closed-Core old ticket returned with original key/deadline and without replacing custody or business replay; not global-worker scheduling proof")
}

func observationRetryPersistentFixture(t *testing.T, readers ...appservice.RuntimeCatalogReader) *retirementControllerFixture {
	t.Helper()
	f := newRetirementControllerFixture(t, true, 958001, readers...)
	statusJSON, err := native.DNSCaptureStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	var status map[string]any
	if err := json.Unmarshal([]byte(statusJSON), &status); err != nil {
		t.Fatal(err)
	}
	verificationID := "verify:observation-retry-persistent"
	ticket := map[string]any{"verification_id": verificationID, "source": status["source"], "route_snapshot_sha256": "", "route_snapshot_generation": 0}
	ticketJSON, _ := json.Marshal(ticket)
	temporary, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile, Target: &f.target})
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: f.context, ExpectedSlotRevision: temporary.SlotRevision, DurationSeconds: 300, SelectedCandidateReference: f.selected}, newNativeTemporaryTargetReader().(appservice.RuntimeTemporaryTargetScopedPrepareReader))
	if err != nil {
		t.Fatal(err)
	}
	beginJSON, _ := json.Marshal(map[string]any{"ticket": ticket, "profile_id": f.profile, "target": f.target, "candidate_tags": []string{}, "timeout_ms": 3000,
		"deadline_unix_ms": time.Now().Add(3 * time.Second).UnixMilli(), "scoped_capture_reference": prepared.Scoped.Source.CaptureReference,
		"scoped_selected_candidate_reference": f.selected, "http_contract": map[string]any{"path": "/", "status_code": 200, "body_limit": 1024, "body_sha256": fmt.Sprintf("%x", sha256.Sum256(f.body))}})
	if _, err := native.BeginTargetVerificationJSON(string(beginJSON)); err != nil {
		t.Fatal("independent actual TLS/full-body comparison", err)
	}
	completed := false
	until := time.Now().Add(4 * time.Second)
	for time.Now().Before(until) {
		raw, err := native.TargetVerificationStatusJSON(string(ticketJSON))
		if err != nil {
			t.Fatal(err)
		}
		var result map[string]any
		if err := json.Unmarshal([]byte(raw), &result); err != nil {
			t.Fatal(err)
		}
		if result["disposition"] == "completed" {
			completed = true
			break
		}
		if result["disposition"] != "running" {
			t.Fatal("actual manual verification failed", result["disposition"])
		}
		time.Sleep(time.Millisecond)
	}
	if !completed {
		t.Fatal("actual manual ledger did not complete within original budget")
	}
	read, err := f.service.ReadRuntimePersistentRepairs(t.Context(), f.profile)
	if err != nil {
		t.Fatal(err)
	}
	yes, no := true, false
	preview, err := f.service.PreviewRuntimePersistentRepair(t.Context(), appservice.RuntimePersistentRepairPreviewRequest{Context: f.context, ExpectedCollectionRevision: read.CollectionRevision, ComparisonReference: verificationID, SelectedCandidateReference: f.selected, PersistentPermissions: &appservice.RuntimePersistentRepairScopedPermissionIntent{WithinOriginalGroup: &yes, AllowSelectedOtherRoot: &no, DirectToProxy: &no, ProxyToDirect: &no}}, newNativeTemporaryTargetReader())
	if err != nil {
		t.Fatal("actual persistent review", err)
	}
	payload, _ := json.Marshal(map[string]any{"acknowledge_expanded_scope": false, "acknowledge_persistent": true, "acknowledge_priority": false, "expected_collection_revision": preview.CollectionRevision, "preview_id": preview.PreviewID, "preview_sha256": preview.PreviewSHA256, "profile_id": f.profile})
	_ = compositionMutation(t, f.service, appservice.CoreMutationApplyRuntimePersistentRepair, payload, 958002)
	return f
}

func TestNativeCompositionPersistentObservationRetryExpiresWithoutReplayingClosedCore(t *testing.T) {
	observationRetryEnterFixture(t)
	f := observationRetryPersistentFixture(t)
	c := &productionPersistentRepairs
	if err := c.refresh(t.Context(), f.service, f.profile); err != nil {
		t.Fatal("actual persistent holder publication", err)
	}
	var held <-chan retirementControllerExchange
	bodyFinished := false
	defer func() {
		f.releaseAndJoinHeld(t)
		rows := native.DrainRuntimePersistentRepairScopedUses(128)
		deadlines := make([]int64, 0, len(rows))
		for _, row := range rows {
			deadlines = append(deadlines, row.Facts().EndedAtUnixMS+500)
		}
		native.StopTun()
		observationRetryPruneOriginalTerminals(t, deadlines, func() int { return len(native.DrainRuntimePersistentRepairScopedUses(128)) })
		if !native.PersistentRepairScopedExecutionRegistryEmpty() {
			t.Error("actual Stop retained persistent holder")
		}
		c.mu.Lock()
		if c.service == f.service {
			c.owned, c.service, c.profile = nil, nil, ""
		}
		c.mu.Unlock()
	}()
	if err := c.flushOwned(t.Context()); err != nil {
		t.Fatal("settle original pre-case maintenance", err)
	}
	before := native.RuntimePersistentRepairScopedObservationSequence()
	var owned *native.PersistentRepairScopedExecutionCollection
	original, chosen, origin := f.original.Load(), f.chosen.Load(), f.origin.Load()
	func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		owned = c.owned
		if owned == nil || !owned.Installed() || c.service != f.service || c.profile != f.profile {
			t.Fatal("case lacks genuine original acknowledged holder")
		}
		held = f.hold(t)
	}()
	afterHeld := native.RuntimePersistentRepairScopedObservationSequence()
	observationRetryActualOrdinaryMatch(t, f, held, &bodyFinished)
	sequence := native.RuntimePersistentRepairScopedObservationSequence()
	pending := native.RuntimePersistentRepairScopedObservationPending()
	usesCount := len(native.DrainRuntimePersistentRepairScopedUses(128))
	t.Logf("persistent original maintenance precondition: before=%d after_held=%d sequence=%d pending=%v actual_uses_count=%d original_count=%d chosen_count=%d origin_count=%d extra_ordinary_requests=1",
		before, afterHeld, sequence, pending, usesCount, f.original.Load(), f.chosen.Load(), f.origin.Load())
	if sequence <= before || sequence <= afterHeld || !pending || usesCount != 0 {
		t.Fatal("relevant actual ordinary original settlement did not produce maintenance-only hint")
	}
	if f.original.Load() != original || f.chosen.Load() != chosen+2 || f.origin.Load() != origin+2 {
		t.Fatal("new fixture must contain one held body and exactly one independent ordinary request")
	}
	if err := f.service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := c.flushOwned(t.Context()); !errors.Is(err, appservice.ErrServiceClosed) {
		t.Fatal("closed Core must reject refresh, not report a terminal", err)
	}
	deadline := c.observationRetryUntil
	if c.observationSequence != sequence || c.owned != owned || c.service != f.service || c.profile != f.profile || !native.RuntimePersistentRepairScopedObservationPending() || len(native.DrainRuntimePersistentRepairScopedUses(128)) != 0 {
		t.Fatal("failed maintenance lost hint/holder or synthesized a terminal")
	}
	observationRetryWaitOriginalDeadline(t, deadline)
	if err := c.flushOwned(t.Context()); err != nil {
		t.Fatal("expired hint retried closed Core rather than acknowledging maintenance", err)
	}
	if c.observationSequence != sequence || c.observationRetryUntil != deadline || c.owned != owned || c.service != f.service || c.profile != f.profile || native.RuntimePersistentRepairScopedObservationSequence() != sequence || native.RuntimePersistentRepairScopedObservationPending() || len(native.DrainRuntimePersistentRepairScopedUses(128)) != 0 {
		t.Fatal("hint expiry renewed budget, replaced holder or ACKed a nonexistent terminal")
	}
	observationRetryFinishHeld(t, f, held, &bodyFinished)
	rows := native.DrainRuntimePersistentRepairScopedUses(128)
	if len(rows) != 1 || rows[0].Execution() == nil || rows[0].Execution().Current() || !native.RuntimePersistentRepairScopedUsesPending(rows) {
		t.Fatal("closed Core revived allocation or maintenance ACK consumed original terminal")
	}
	facts := rows[0].Facts()
	if facts.Outcome != "stream_complete" || facts.UploadBytes == 0 || facts.DownloadBytes < uint64(len(f.body)) || f.original.Load() != original || f.chosen.Load() != chosen+2 || f.origin.Load() != origin+2 {
		t.Fatal("original held body was replayed/truncated or mislabeled")
	}
	t.Logf("actual persistent match -> closed Core refresh failure -> original 500ms hint ACK only; verified held body complete once SHA256=%x; no terminal ACK, no Android proof", sha256.Sum256(f.body))
}
