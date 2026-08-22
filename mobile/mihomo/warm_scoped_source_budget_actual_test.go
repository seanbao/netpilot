package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/netip"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Genuine healthy-original B: cold learning must be from actual native sockets.
// Only test scheduling holds a real product lock; no Current=true or witness is made.
func TestWarmScopedActualSourceReadWithinOriginalBudget(t *testing.T) {
	for _, boundary := range []string{"initial", "apply"} {
		for _, lockName := range []string{"operations", "state"} {
			for _, hold := range []time.Duration{2 * time.Millisecond, 30 * time.Millisecond, tunnel.MaxRouteScopedValidationDuration + 15*time.Millisecond} {
				name := boundary + "/" + lockName + "/" + hold.String()
				t.Run(name, func(t *testing.T) { warmScopedActualSourceBudgetCase(t, boundary, lockName, hold, "") })
			}
		}
	}
	t.Run("combined/2ms+2ms", func(t *testing.T) {
		warmScopedActualSourceBudgetCase(t, "combined", "operations", 2*time.Millisecond, "")
	})
	t.Run("combined/deadline-5ms+20ms", func(t *testing.T) {
		warmScopedActualSourceBudgetCase(t, "combined", "operations", 20*time.Millisecond, "")
	})
	for _, withdrawn := range []string{"source", "permission", "cancelled_selector_context", "caller_cancel_after_selector"} {
		t.Run(withdrawn, func(t *testing.T) { warmScopedActualSourceBudgetCase(t, "initial", "operations", 0, withdrawn) })
	}
}

func TestScopedActualSelectionContextWaitRecoversBeforeTicketWithoutReplay(t *testing.T) {
	for _, lock := range []string{"operations", "state"} {
		t.Run(lock+"/released", func(t *testing.T) {
			warmScopedActualSourceBudgetCase(t, "qualified", lock, 2*time.Millisecond, "")
		})
	}
	t.Run("persistent_busy", func(t *testing.T) {
		warmScopedActualSourceBudgetCase(t, "qualified", "operations", tunnel.MaxRouteScopedValidationDuration+15*time.Millisecond, "")
	})
}

func warmScopedActualSourceBudgetCase(t *testing.T, boundary, lockName string, hold time.Duration, withdrawn string) {
	t.Helper()
	drainScopedTCPQueueForTest()
	socks := newScopedSOCKSFixture(t)
	f := newEnhancementGrantNativeFixtureWithYAML(t, scopedSOCKSYAML(t, socks), map[string]string{"Review": "healthy-alt"})
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 61401)
	core := scopedCollectionCore(t, f, planning)
	learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
	if err != nil || learner == nil {
		t.Fatal("real learner", err)
	}
	native, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
	if err != nil {
		t.Fatal("real native", err)
	}
	if err = InstallScopedEnhancementExecutionCollection(context.Background(), native, nil); err != nil {
		t.Fatal(err)
	}
	session := installedScopedEnhancements.Load().sessions[0]
	source := ruleauthority.Read()
	binding := core.Leases()[0].Binding()
	// Immutable identities retained before the same original warm request.
	installed := installedScopedEnhancements.Load()
	originalLeases := core.Leases()
	originalCoreBinding := core.Binding()
	originalNativeDeadline := native.ValidUntilUnixMS()
	originalSessionCreated, originalSessionDeadline := session.created, session.deadline
	body, m, err := scopedTCPExchange(t, "scope.example")
	if err != nil || m.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.httpRequests.Load() != 1 {
		t.Fatal("genuine cold B", err, len(body))
	}
	cold := DrainScopedEnhancementTCPOutcomes(64)
	if len(cold) != 2 {
		t.Fatal("healthy B cold must have exact return+terminal", len(cold))
	}
	attempts := map[string]bool{}
	for _, w := range cold {
		attempts[w.Facts().AttemptID] = true
	}
	if result, err := learner.Ingest(context.Background(), cold); err != nil || result.Accepted != 2 || result.Ignored != 0 {
		t.Fatal("genuine cold learning", result, err)
	}
	if !learner.Current() || !session.Current() {
		t.Fatal("genuine current source before scheduled boundary")
	}
	if withdrawn == "permission" {
		b := binding
		payload, _ := json.Marshal(map[string]any{"profile_id": b.ProfileID, "record_id": b.RecordID, "expected_record_revision": b.RecordRevision, "expected_record_sha256": b.RecordSHA256, "expected_collection_revision": b.CollectionRevision, "expected_slot_revision": b.SlotRevision})
		out, err := f.service.ExecuteCoreMutation(context.Background(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeEnhancementGrant, payload, 61402))
		if err != nil || out == nil || out.State != appservice.MutationStateCommitted {
			t.Fatal("actual public revoke", err)
		}
	}
	if withdrawn == "source" {
		f.outer.ForceSet("Inner")
	}
	var lock, unlock func()
	if lockName == "operations" {
		lock, unlock = operations.Lock, operations.Unlock
	} else {
		lock, unlock = state.mu.Lock, state.mu.Unlock
	}
	// Diagnostic overlay only: retain the original lock, hold, release and
	// admission assertions. Monotonic samples distinguish scheduler delay from
	// time spent after a real release; no sample grants source authority.
	type sourceLockTiming struct {
		waitStarted, acquired, releaseCalled, released, deadline time.Time
		deadlineKnown                                            bool
	}
	var original warmBudgetOriginalOccurrence
	var releases []<-chan sourceLockTiming
	holdSource := func() {
		released := make(chan sourceLockTiming, 1)
		releases = append(releases, released)
		var once sync.Once
		waitStarted := time.Now()
		lock()
		acquired := time.Now()
		deadline, known := original.deadline, original.deadlineKnown
		time.AfterFunc(hold, func() {
			once.Do(func() {
				releaseCalled := time.Now()
				unlock()
				released <- sourceLockTiming{waitStarted, acquired, releaseCalled, time.Now(), deadline, known}
				close(released)
			})
		})
	}
	caller, cancelCaller := context.WithCancel(context.Background())
	defer cancelCaller()
	gateUsed := false
	trace := make(chan tunnel.RouteSelectionDiagnosticResult, 32)
	qualifiedHeld := false
	restore := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
		if boundary == "qualified" && row.EventKind == "scoped_select_return" && row.OutcomeStage == "select_qualified" && !qualifiedHeld {
			qualifiedHeld = true
			holdSource() // Actual source lock after a genuine branch qualification.
		}
		if row.EventKind == "selection_return" {
			select {
			case trace <- row:
			default:
			}
		}
	})
	defer restore()
	tunnel.SetRouteResolutionSelector(func(r tunnel.RouteResolution) tunnel.RouteResolutionSelection {
		if gateUsed {
			t.Error("same business occurrence rematched")
			return tunnel.RouteResolutionSelection{}
		}
		gateUsed = true
		// Retain the actual in-process deadline before selection/apply. Do not
		// inspect the cancelled validation child after the original return.
		original.deadline, original.deadlineKnown = r.ScopedValidationContext().Deadline()
		original.source, original.ruleFingerprint, original.ruleIndex = r.AuthoritySource, r.RuleFingerprint, r.RuleIndex
		original.network, original.destinationPort = r.Network, r.DestinationPort
		if boundary == "qualified" {
			return selectInstalledRoutePlan(r)
		}
		if withdrawn == "cancelled_selector_context" {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return session.SelectContext(ctx, r)
		}
		if withdrawn == "caller_cancel_after_selector" {
			selected := selectInstalledRoutePlan(r)
			if selected.ScopedExecution == nil {
				t.Error("genuine qualified selection missing before caller cancellation")
			}
			cancelCaller() // The real caller parent, after selector and before Native apply.
			return selected
		}
		if boundary == "combined" {
			if hold == 20*time.Millisecond {
				// Include genuine rank work in the original occurrence, then spend
				// its remaining time. Apply must not receive another50ms after selection.
				deadline, known := r.ScopedValidationContext().Deadline()
				if !known {
					t.Error("Native original validation deadline missing")
				}
				selected := selectInstalledRoutePlan(r)
				if selected.ScopedExecution == nil {
					t.Error("combined negative did not obtain genuine qualified selection")
				}
				boundaryAt := deadline.Add(-5 * time.Millisecond)
				if remaining := time.Until(boundaryAt); remaining > 0 {
					time.Sleep(remaining)
				}
				t.Logf("combined initial phase reached original deadline-5ms; selected=%t", selected.ScopedExecution != nil)
				holdSource() // Real apply source lock requests20ms with only original5ms left.
				return selected
			}
			holdSource()
			selected := selectInstalledRoutePlan(r)
			holdSource()
			return selected
		}
		var selected tunnel.RouteResolutionSelection
		if boundary == "apply" {
			selected = selectInstalledRoutePlan(r)
			if selected.ScopedExecution == nil {
				t.Error("real warm selection absent before apply gate", selected.DiagnosticReason, selected.DiagnosticStage)
			}
		}
		if hold > 0 {
			holdSource()
		}
		if boundary == "initial" {
			selected = selectInstalledRoutePlan(r)
		}
		return selected
	})
	defer tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	body, m, err = scopedTCPExchangeDestinationContext(t, caller, "scope.example", 80, netip.MustParseAddr("198.51.100.10"))
	for index, released := range releases {
		select {
		case timing := <-released:
			t.Logf("actual_original_lock_timing index=%d boundary=%s lock=%s requested_hold=%s acquisition_wait=%s actual_held=%s timer_release_lateness=%s unlock_duration=%s original_deadline_known=%t remaining_at_actual_release=%s", index, boundary, lockName, hold, timing.acquired.Sub(timing.waitStarted), timing.released.Sub(timing.acquired), timing.releaseCalled.Sub(timing.acquired.Add(hold)), timing.released.Sub(timing.releaseCalled), timing.deadlineKnown, timing.deadline.Sub(timing.released))
		case <-time.After(time.Second):
			t.Fatal("scheduled original lock did not release")
		}
	}
	if boundary == "qualified" && !qualifiedHeld {
		t.Fatal("original qualified branch never reached the scheduled source lock")
	}
	var diagnostic tunnel.RouteSelectionDiagnosticResult
	select {
	case diagnostic = <-trace:
	default:
		t.Fatal("existing original selector diagnostic missing")
	}
	select {
	case duplicate := <-trace:
		t.Fatal("original warm occurrence produced more than one selection return", duplicate)
	default:
	}
	original.sourcePort = m.SrcPort
	rows := DrainScopedEnhancementTCPOutcomes(64)
	wantScoped := withdrawn == "" && hold < tunnel.MaxRouteScopedValidationDuration &&
		!(boundary == "combined" && hold == 20*time.Millisecond)
	controlElapsed := time.Duration(diagnostic.FinishedUnixNS - diagnostic.StartedUnixNS)
	t.Logf("original controlElapsed=%s boundary=%s lock=%s hold=%s withdrawn=%s sourceReason=%s applyStage=%s scoped=%t bodyErr=%v HTTPRequests=%d outcomes=%d admissionElapsed=%s originalDeadlineRemaining=%s applyGuardKnown=%t applyGuardStage=%s applyGuardPermitStage=%s applyGuardLeaseStage=%s applyGuardTicketStage=%s ticketContextError=%s ticketDeadlineKnown=%t ticketDeadlineUnixNS=%d ticketObservedUnixNS=%d collectionContextPoint=%s collectionContextError=%s collectionDeadlineKnown=%t collectionDeadlineUnixNS=%d collectionObservedUnixNS=%d nativeRefusalPoint=%s nativeContextError=%s nativeDeadlineKnown=%t nativeDeadlineUnixNS=%d nativeObservedUnixNS=%d", controlElapsed, boundary, lockName, hold, withdrawn, diagnostic.PlanStage, diagnostic.ApplyStage, m.RouteScopedExecution != nil, err, socks.httpRequests.Load(), len(rows), time.Duration(diagnostic.AdmissionElapsedNS), time.Duration(diagnostic.ValidationRemainingNS), diagnostic.ApplyGuardKnown, diagnostic.ApplyGuardStage, diagnostic.ApplyGuardPermitStage, diagnostic.ApplyGuardLeaseStage, diagnostic.ApplyGuardTicketStage, diagnostic.ApplyTicketContextError, diagnostic.ApplyTicketDeadlineKnown, diagnostic.ApplyTicketDeadlineUnixNS, diagnostic.ApplyTicketObservedUnixNS, diagnostic.ApplyCollectionContextPoint, diagnostic.ApplyCollectionContextError, diagnostic.ApplyCollectionDeadlineKnown, diagnostic.ApplyCollectionDeadlineUnixNS, diagnostic.ApplyCollectionObservedUnixNS, diagnostic.ApplyNativeRefusalPoint, diagnostic.ApplyNativeContextError, diagnostic.ApplyNativeDeadlineKnown, diagnostic.ApplyNativeDeadlineUnixNS, diagnostic.ApplyNativeObservedUnixNS)
	// Only the four long-contention race cells may classify a refused apply.
	// Unknown rejection still enters the full original positive assertions.
	originalRaceBudgetExpired := wantScoped && confirmedOriginalNativeBudgetExpiry(warmBudgetRaceBuild, boundary, lockName, hold, withdrawn, original, diagnostic)
	if wantScoped && !originalRaceBudgetExpired {
		// Return diagnostics run after apply and may be scheduled later. The
		// synchronous admission must still be strictly inside the SAME original
		// deadline, with monotonic elapsed/remaining values and no tolerance.
		if !diagnostic.AdmissionTimingKnown || !diagnostic.AdmissionWithinDeadline ||
			diagnostic.AdmissionElapsedNS <= 0 || time.Duration(diagnostic.AdmissionElapsedNS) >= tunnel.MaxRouteScopedValidationDuration ||
			diagnostic.ValidationRemainingNS <= 0 || diagnostic.AdmissionUnixNS >= diagnostic.ValidationDeadlineUnixNS {
			t.Fatal("positive admission exceeded original shared budget", diagnostic)
		}
		if err != nil || m.RouteScopedExecution == nil || diagnostic.ApplyStage != "scoped_apply_applied" || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.httpRequests.Load() != 2 || socks.tcpConnects.Load() != 2 {
			t.Fatal("transient real source contention lost current warm execution within original budget")
		}
		terminal := 0
		for _, w := range rows {
			facts := w.Facts()
			if facts.Kind == "adapter_error" || attempts[facts.AttemptID] {
				t.Fatal("replayed old attempt or original failure", facts.Kind, facts.AttemptID)
			}
			if facts.Kind == "transport_closed" {
				terminal++
				if facts.Selection == nil || facts.Selection.ActualAttemptLane != "rank_selected" || facts.DownloadBytes < uint64(len(body)) {
					t.Fatal("actual learned terminal incomplete")
				}
			}
		}
		if len(rows) != 2 || terminal != 1 {
			t.Fatal("warm must own exact return and one new original terminal", len(rows), terminal)
		}
		if result, err := learner.Ingest(context.Background(), rows); err != nil || result.Accepted != 2 || result.Ignored != 0 {
			t.Fatal("real new terminal not durably learned", result, err)
		}
	} else if originalRaceBudgetExpired {
		if err != nil || m.RouteScopedExecution != nil || diagnostic.MetadataScoped || !diagnostic.OriginalRetained ||
			diagnostic.AdmissionTimingKnown || diagnostic.AdmissionWithinDeadline || diagnostic.AdmissionUnixNS != 0 ||
			diagnostic.ValidationDeadlineUnixNS != 0 || diagnostic.AdmissionElapsedNS != 0 || diagnostic.ValidationRemainingNS != 0 ||
			len(rows) != 0 || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.httpRequests.Load() != 2 || socks.tcpConnects.Load() != 2 {
			t.Fatal("confirmed original Native expiry harmed or repeated the ordinary original request", err, len(rows), socks.httpRequests.Load(), socks.tcpConnects.Load())
		}
		// A detached Binding is not authority. After the scheduled locks release,
		// check the same original cohort, lease, Native installation and session.
		// These are preservation checks only: no new business request, selector,
		// install, ticket, permission, source fixture, or deadline renewal occurs.
		leasesAfter := core.Leases()
		if len(originalLeases) != 1 || len(leasesAfter) != 1 || leasesAfter[0] != originalLeases[0] ||
			session.lease != originalLeases[0] || session.collection != core || installed != installedScopedEnhancements.Load() ||
			native.private == nil || native.private.core != core || native.private.set != installed || session.installation != native.private ||
			native.private.retired.Load() || native.private.expired.Load() || session.retired.Load() ||
			native.ValidUntilUnixMS() != originalNativeDeadline || session.created != originalSessionCreated || session.deadline != originalSessionDeadline ||
			!reflect.DeepEqual(core.Binding(), originalCoreBinding) || !reflect.DeepEqual(leasesAfter[0].Binding(), binding) ||
			!reflect.DeepEqual(session.binding, binding) || ruleauthority.Read() != source ||
			f.outer.Now() != "healthy-alt" || f.inner.Now() != "local-proxy" ||
			!core.Current() || !originalLeases[0].Current() || !native.Installed() || !native.Current() || !session.Current() || !learner.Current() {
			t.Fatal("original Native expiry retired, replaced or renewed original cohort/lease/source/manual state")
		}
		if socks.httpRequests.Load() != 2 || socks.tcpConnects.Load() != 2 || len(DrainScopedEnhancementTCPOutcomes(64)) != 0 {
			t.Fatal("original preservation checks allocated business or fabricated scoped outcomes")
		}
		t.Logf("race_original_native_budget_expired boundary=%s lock=%s hold=%s nativePoint=%s ticketPoint=%s collectionPoint=%s; original body complete HTTP=2 TCP=2 scoped=0; original cohort/lease/Native/source/manual state recovered without replay or renewal", boundary, lockName, hold, diagnostic.ApplyNativeRefusalPoint, diagnostic.ApplyGuardTicketStage, diagnostic.ApplyCollectionContextPoint)
	} else {
		if m.RouteScopedExecution != nil || len(rows) != 0 || diagnostic.AdmissionTimingKnown {
			t.Fatal("exhausted/cancelled/withdrawn source entered scoped or fabricated outcome", len(rows))
		}
		// Source mutation may deliberately choose refused Inner; other negatives keep
		// healthy original B and must send that ordinary request exactly once.
		if withdrawn == "caller_cancel_after_selector" && (err == nil || socks.httpRequests.Load() != 1 || socks.tcpConnects.Load() != 1) {
			t.Fatal("cancelled real caller allocated or relayed", err, socks.httpRequests.Load(), socks.tcpConnects.Load())
		}
		if withdrawn != "source" && withdrawn != "caller_cancel_after_selector" && (err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.httpRequests.Load() != 2) {
			t.Fatal("ordinary healthy B was harmed or repeated", err, socks.httpRequests.Load())
		}
	}
	if withdrawn == "" && (ruleauthority.Read() != source || session.retired.Load() || !reflect.DeepEqual(core.Leases()[0].Binding(), binding) || f.outer.Now() != "healthy-alt" || f.inner.Now() != "local-proxy") {
		t.Fatal("transient condition changed source/manual choice/lease or renewed budget")
	}
}

// Cancelling the synchronous validation child after apply must not cancel a
// real established transport or its original flow/terminal custody.
func TestScopedValidationBudgetDoesNotBoundTransport(t *testing.T) {
	drainScopedTCPQueueForTest()
	started, resume := make(chan struct{}, 1), make(chan struct{})
	var release sync.Once
	releaseBody := func() { release.Do(func() { close(resume) }) }
	defer releaseBody()
	socks := newScopedSOCKSFixtureWithBodyGate(t, 0, started, resume)
	f := newEnhancementGrantNativeFixtureWithYAML(t, scopedSOCKSYAML(t, socks), map[string]string{"Review": "healthy-alt"})
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 61411)
	core := scopedCollectionCore(t, f, planning)
	learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
	if err != nil {
		t.Fatal(err)
	}
	native, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
	if err != nil {
		t.Fatal(err)
	}
	if err = InstallScopedEnhancementExecutionCollection(context.Background(), native, nil); err != nil {
		t.Fatal(err)
	}
	captured := make(chan context.Context, 1)
	tunnel.SetRouteResolutionSelector(func(r tunnel.RouteResolution) tunnel.RouteResolutionSelection {
		captured <- r.ScopedValidationContext()
		return selectInstalledRoutePlan(r)
	})
	defer tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	type result struct {
		body   []byte
		scoped bool
		err    error
	}
	done := make(chan result, 1)
	began := time.Now()
	go func() {
		body, m, err := scopedTCPExchange(t, "scope.example")
		done <- result{body, m.RouteScopedExecution != nil, err}
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("actual original HTTP never reached body gate")
	}
	validation := <-captured
	if validation == nil || validation.Err() == nil {
		t.Fatal("Native caller did not close only its validation child after apply")
	}
	bodyHeldAt := time.Now()
	time.Sleep(tunnel.MaxRouteScopedValidationDuration + 20*time.Millisecond)
	releaseBody()
	var actual result
	select {
	case actual = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("body beyond validation budget did not finish")
	}
	if actual.err != nil || !actual.scoped || sha256.Sum256(actual.body) != sha256.Sum256(socks.body) || socks.httpRequests.Load() != 1 || socks.tcpConnects.Load() != 1 || time.Since(bodyHeldAt) <= tunnel.MaxRouteScopedValidationDuration {
		t.Fatal("validation leaked into transport lifetime", actual.err, actual.scoped, len(actual.body))
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	terminal := 0
	for _, w := range rows {
		if w.Facts().Kind == "transport_closed" {
			terminal++
			if w.Facts().DownloadBytes < uint64(len(actual.body)) {
				t.Fatal("original terminal body bytes missing")
			}
		}
	}
	if len(rows) != 2 || terminal != 1 {
		t.Fatal("original flow custody cancelled with validation", len(rows), terminal)
	}
	if admitted, err := learner.Ingest(context.Background(), rows); err != nil || admitted.Accepted != 2 || admitted.Ignored != 0 {
		t.Fatal("original long body terminal not learned", admitted, err)
	}
	t.Logf("actual HTTP body beyond shared%v completed once; validation=%v bodyHeld=%s transport=%s terminal=%d", tunnel.MaxRouteScopedValidationDuration, validation.Err(), time.Since(bodyHeldAt), time.Since(began), terminal)
}
