package mihomo

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

func drainScopedTCPQueueForTest() {
	for len(DrainScopedEnhancementTCPOutcomes(MaxScopedEnhancementTCPOutcomeDrain)) != 0 {
	}
	// UDP now shares this exact queue budget and wake slot. Retire every old
	// test lane's retained row before a new real TCP capacity fixture starts.
	for len(DrainScopedEnhancementUDPOutcomes(MaxScopedEnhancementTCPOutcomeDrain)) != 0 {
	}
	for {
		select {
		case <-ScopedEnhancementTCPOutcomeWake():
		default:
			return
		}
	}
}

// The origin, native SOCKS handshake, original refused socket, real compiled
// rule and normally-confirmed Core lease all execute; no test HealthReader,
// manual path event, preseeded evidence or manufactured outcome is supplied.
func TestScopedEnhancementRealTCPOutcomesColdFallbackThenHotReuse(t *testing.T) {
	for _, rule := range []bool{false, true} {
		t.Run(map[bool]string{false: "group", true: "rule"}[rule], func(t *testing.T) {
			drainScopedTCPQueueForTest()
			f, socks, planning := scopedSocketFixture(t)
			_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, rule, true), 46701)
			core := scopedCollectionCore(t, f, planning)
			learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
			if err != nil || learner == nil {
				t.Fatal(err)
			}
			native, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
			if err != nil {
				t.Fatal(err)
			}
			if err := InstallScopedEnhancementExecutionCollection(context.Background(), native, nil); err != nil {
				t.Fatal(err)
			}
			source := ruleauthority.Read()
			body, _, err := scopedTCPExchange(t, "scope.example")
			if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 1 {
				t.Fatal("real cold original-refused -> authorized alternate complete body", err)
			}
			select {
			case <-ScopedEnhancementTCPOutcomeWake():
			default:
				t.Fatal("actual native queue emitted no wake")
			}
			witnesses := DrainScopedEnhancementTCPOutcomes(64)
			if len(witnesses) != 3 {
				t.Fatalf("cold actual outcome count %d, want refused/adapter-return/bytes-close", len(witnesses))
			}
			var refused, returned, transferred appservice.RuntimeEnhancementTargetOutcome
			for _, w := range witnesses {
				if !w.Current() || w.Lease() == nil {
					t.Fatal("real native witness not current")
				}
				if _, err := json.Marshal(w); err == nil {
					t.Fatal("native witness exported custody as JSON")
				}
				f := w.Facts()
				if f.Query.Target.Identity.Value != "scope.example" || f.Query.Target.Identity.Port != 80 || f.Query.Target.Identity.Protocol != "tcp" || f.Query.DNSContextID == "" || f.AttemptID == "" {
					t.Fatal("actual target/source/attempt custody missing", f)
				}
				switch f.Kind {
				case "adapter_error":
					refused = f
				case "adapter_return":
					returned = f
				case "transport_closed":
					transferred = f
				}
			}
			if refused.ErrorKind != "connection_refused" || refused.CandidateIdentity == returned.CandidateIdentity || returned.CandidateIdentity != transferred.CandidateIdentity ||
				returned.AttemptID != transferred.AttemptID || refused.AttemptID == returned.AttemptID || transferred.UploadBytes == 0 || transferred.DownloadBytes < uint64(len(socks.body)) {
				t.Fatal("actual stages/branches/bytes were conflated", refused, returned, transferred)
			}
			if refused.Selection == nil || returned.Selection == nil || transferred.Selection == nil ||
				refused.Selection.RankBasis != "original_rule_preferred" || refused.Selection.ActualAttemptLane != "rank_selected" ||
				returned.Selection.RankBasis != refused.Selection.RankBasis || returned.Selection.SelectedCandidateIdentity != refused.CandidateIdentity ||
				returned.Selection.ActualAttemptLane != "ordered_prebusiness_fallback" || transferred.Selection.ActualAttemptLane != returned.Selection.ActualAttemptLane ||
				len(returned.AdapterChain) == 0 || returned.Selection.ComparisonIdentitySHA256 != "" || returned.Selection.TrialIdentitySHA256 != "" {
				t.Fatal("Rank intent, actual fallback and leaf-return facts were conflated", refused.Selection, returned.Selection, transferred.Selection, returned.AdapterChain)
			}
			result, err := learner.Ingest(context.Background(), witnesses)
			if err != nil || result.Accepted != 3 || result.Ignored != 0 {
				t.Fatal("real current native evidence not admitted", err, result)
			}
			health, ok := learner.Read(witnesses[0].Lease(), refused.Query, time.Now().UnixMilli())
			byCandidate := make(map[string]routing.PathHealth)
			for _, row := range health.Health {
				byCandidate[row.Identity] = row.Health
			}
			failed, winner := byCandidate[refused.CandidateIdentity], byCandidate[transferred.CandidateIdentity]
			if !ok || len(health.Health) != 2 || failed.State != routing.PathHealthDegraded || failed.ConsecutiveFailures != 1 ||
				failed.CircuitOpenUntilUnixMS != 0 || winner.State != routing.PathHealthHealthy || winner.EvidenceCount != 1 {
				t.Fatal("expected one refusal and one bidirectional success on their respective candidates", health)
			}
			body, _, err = scopedTCPExchange(t, "scope.example")
			if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 2 {
				t.Fatal("hot real complete body", err)
			}
			hot := DrainScopedEnhancementTCPOutcomes(64)
			if len(hot) != 2 {
				t.Fatalf("hot actual attempt count: %+v", len(hot))
			}
			for _, w := range hot {
				if f := w.Facts(); f.Kind == "adapter_error" || f.CandidateIdentity == refused.CandidateIdentity {
					t.Fatal("hot target repeated known original failure", f)
				}
			}
			// Unrelated actual target has no target evidence, so its original is
			// still attempted. The controlled proxy rejects this second target;
			// those facts must not replace scope.example's successful memory.
			if body, _, err := scopedTCPExchange(t, "other.example"); err == nil || len(body) != 0 {
				t.Fatal("uncontrolled target unexpectedly completed")
			}
			other := DrainScopedEnhancementTCPOutcomes(64)
			foundOriginal := false
			for _, w := range other {
				if f := w.Facts(); f.Query.Target.Identity.Value == "other.example" && f.CandidateIdentity == refused.CandidateIdentity {
					foundOriginal = true
				}
			}
			if !foundOriginal {
				t.Fatal("unrelated target borrowed hot original-failure filter")
			}
			if f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" || ruleauthority.Read() != source {
				t.Fatal("learning mutated native manual selection/source")
			}
		})
	}
}

func TestRetiredOpenFlowCannotStarveFirstReplyDrain(t *testing.T) {
	drainScopedTCPQueueForTest()
	// Two stale, still-open slots with a one-row drain used to re-arm
	// each other forever. Neither may be released as though Close ran.
	stale := &ScopedEnhancementExecution{owner: &routeAuthorityOwner{}}
	var held []*scopedEnhancementEstablishedFlow
	for range 2 {
		slot := reserveScopedTCPFlow(stale, &tunnel.RouteScopedTCPFlow{})
		if slot == nil {
			t.Fatal("reservation")
		}
		r := &scopedEnhancementEstablishedFlow{flow: &appservice.RuntimeEnhancementTargetFlow{}, native: slot.native, session: stale, slot: slot.slot}
		r.firstReply.Store(&tunnel.RouteScopedTCPOutcome{})
		if !scopedTCPTerminalSlots[r.slot].CompareAndSwap(slot, r) {
			t.Fatal("slot replaced")
		}
		defer releaseScopedTCPTerminalSlot(r)
		held = append(held, r)
	}
	select {
	case <-ScopedEnhancementTCPOutcomeWake():
	default:
	}
	if got := DrainScopedEnhancementTCPOutcomes(1); len(got) != 0 {
		t.Fatal("retired owner minted an observation")
	}
	for _, r := range held {
		if r.firstReply.Load() != nil || scopedTCPTerminalSlots[r.slot].Load() != r {
			t.Fatal("old reply retained or active slot released")
		}
	}
	select {
	case <-ScopedEnhancementTCPOutcomeWake():
		t.Fatal("retired flow requested a second drain")
	default:
	}
}

func TestScopedEnhancementTCPOutcomeLiteralsAndDrainsDoNotAttest(t *testing.T) {
	var healthLiteral ScopedEnhancementLearnerHealthHandle
	if health, ok := healthLiteral.ReadScopedEnhancementHealth(nil, tunnel.RouteResolution{}, nil, "", time.Now().UnixMilli()); ok || len(health.Health) != 0 || ScopedEnhancementLearnerHealth(nil) != nil {
		t.Fatal("literal mobile-bindable handle supplied trusted target health")
	}
	if _, err := json.Marshal(&healthLiteral); err == nil || json.Unmarshal([]byte(`{}`), &healthLiteral) == nil {
		t.Fatal("JSON reconstructed private Core learner")
	}
	var literal ScopedEnhancementTCPOutcome
	if literal.Current() || literal.Lease() != nil || json.Unmarshal([]byte(`{}`), &literal) == nil {
		t.Fatal("literal witness minted actual custody")
	}
	if DrainScopedEnhancementTCPOutcomes(0) != nil || DrainScopedEnhancementTCPOutcomes(-1) != nil {
		t.Fatal("invalid drain limit consumed telemetry")
	}
}

func TestScopedEnhancementNativeTerminalACKReclaimsEachActualSessionSlot(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 48901)
	_, learner := scopedMigrationRefresh(t, f, planning, nil)
	session := installedScopedEnhancements.Load().sessions[0]
	// A positive receipt is still required for every actual admitted flow. The
	// real shared25ms may decline a new occurrence before it allocates a slot;
	// that is a distinct, explicitly witnessed negative, not a leaked slot.
	type originalValidation struct {
		ctx                 context.Context
		deadlineBeforeApply atomic.Bool
	}
	type originalReturn struct {
		selection           tunnel.RouteSelectionDiagnosticResult
		deadlineUnixNS      int64
		deadlineKnown       bool
		deadlineExceeded    bool
		deadlineBeforeApply bool
	}
	admitted, unadmitted := 0, 0
	for request := 0; request < MaxScopedEnhancementTCPOutcomeQueue+1; request++ {
		var slotsBefore [MaxScopedEnhancementTCPOutcomeQueue]*scopedEnhancementEstablishedFlow
		for i := range slotsBefore {
			slotsBefore[i] = scopedTCPTerminalSlots[i].Load()
		}
		flowsBefore := len(sessionFlowsForTest(session))
		if flowsBefore != 0 {
			t.Fatal("previous actual request retained a session flow", request, flowsBefore)
		}
		tcpBefore, httpBefore := socks.tcpConnects.Load(), socks.httpRequests.Load()
		// Fresh storage and one registration per exchange cannot reuse an old
		// last callback. The original helper waits for this ingress to finish.
		var validation atomic.Pointer[originalValidation]
		var actualSelection atomic.Pointer[originalReturn]
		var selectorCalls, selectionReturns atomic.Uint32
		// Retain the original dial and guard outcomes for a failed exchange.
		// No second call to Current, retry or request is made for diagnostics.
		type dialStage struct{ event, stage, code, adapter, guard, permit string }
		trace := make(chan dialStage, 24)
		started := time.Now().UnixNano()
		body, metadata, err := func() ([]byte, *C.Metadata, error) {
			restore := tunnel.SetRouteSelectionDiagnosticObserver(func(value tunnel.RouteSelectionDiagnosticResult) {
				if value.EventKind != "selection_return" {
					select {
					case trace <- dialStage{value.EventKind, value.OutcomeStage, value.ErrorCode, value.AdapterErrorCode, value.GuardStage, value.GuardPermitStage}:
					default:
					}
					return
				}
				observed := &originalReturn{selection: value}
				if original := validation.Load(); original != nil && original.ctx != nil {
					deadline, known := original.ctx.Deadline()
					observed.deadlineKnown, observed.deadlineUnixNS = known, deadline.UnixNano()
					// Passive read of the original context at the original return,
					// before its caller's deferred cancel. No new budget/check.
					observed.deadlineExceeded = original.ctx.Err() == context.DeadlineExceeded
					observed.deadlineBeforeApply = original.deadlineBeforeApply.Load()
				}
				selectionReturns.Add(1)
				actualSelection.CompareAndSwap(nil, observed)
			})
			defer restore()
			tunnel.SetRouteResolutionSelector(func(r tunnel.RouteResolution) tunnel.RouteResolutionSelection {
				selectorCalls.Add(1)
				original := &originalValidation{ctx: r.ScopedValidationContext()}
				validation.Store(original)
				selected := selectInstalledRoutePlan(r) // Exactly the original call, once.
				if original.ctx != nil {
					original.deadlineBeforeApply.Store(original.ctx.Err() == context.DeadlineExceeded)
				}
				return selected
			})
			defer tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
			return scopedTCPExchange(t, "scope.example")
		}()
		finished := time.Now().UnixNano()
		actual := actualSelection.Load()
		if metadata == nil || actual == nil || selectorCalls.Load() != 1 || selectionReturns.Load() != 1 ||
			actual.selection.StartedUnixNS < started || actual.selection.FinishedUnixNS > finished ||
			actual.selection.FinishedUnixNS < actual.selection.StartedUnixNS || actual.selection.SourcePort != metadata.SrcPort ||
			actual.selection.DestinationPort != metadata.DstPort || actual.selection.Network != metadata.NetWork.String() ||
			actual.selection.Source != session.facts.Source {
			t.Fatal("selection receipt is not the same original exchange", request, selectorCalls.Load(), selectionReturns.Load(), actual)
		}
		if metadata.RouteScopedExecution == nil {
			// Native's bare context decline is intentionally mapped to the
			// closed diagnostic 'unspecified'. That word alone is not evidence:
			// require the exact original context to have already expired before
			// Native apply began. A later timeout cannot explain an earlier
			// execution/ticket/source failure; all such failures remain failures.
			budgetStage := actual.selection.ApplyStage == "unspecified" && actual.deadlineBeforeApply
			flowsAfter := len(sessionFlowsForTest(session))
			var slotsAfter [MaxScopedEnhancementTCPOutcomeQueue]*scopedEnhancementEstablishedFlow
			for i := range slotsAfter {
				slotsAfter[i] = scopedTCPTerminalSlots[i].Load()
			}
			if !budgetStage || !actual.deadlineKnown || !actual.deadlineExceeded ||
				actual.selection.FinishedUnixNS < actual.deadlineUnixNS ||
				actual.selection.Reason != "scoped_selection_declined" || actual.selection.PlanReason != "confirmed_scoped_native_rank" ||
				!actual.selection.SelectorScoped || actual.selection.MetadataScoped || !actual.selection.OriginalRetained ||
				session.retired.Load() || !ruleauthority.IsCurrent(session.facts.Source) ||
				flowsAfter != flowsBefore || slotsAfter != slotsBefore || err == nil || len(body) != 0 ||
				socks.tcpConnects.Load() != tcpBefore || socks.httpRequests.Load() != httpBefore {
				t.Logf("original slot-source diagnostic: request=%d now=%d created=%d deadline=%d binding_until=%d native_capture_until=%d retired=%t", request, time.Now().UnixMilli(), session.created.UnixMilli(), session.deadline.UnixMilli(), session.binding.ValidUntilUnixMS, session.native.header.ValidUntilUnixMS, session.retired.Load())
				t.Fatalf("unadmitted exchange lacks an exact no-allocation budget negative: request=%d receipt=%+v original_deadline_known=%t original_deadline_exceeded=%t already_expired_before_apply=%t err=%v", request, actual.selection, actual.deadlineKnown, actual.deadlineExceeded, actual.deadlineBeforeApply, err)
			}
			unadmitted++
			t.Logf("original occurrence expired before Native apply; no slot/socket/body: request=%d apply_stage=%s elapsed=%s", request, actual.selection.ApplyStage, time.Duration(actual.selection.FinishedUnixNS-actual.selection.StartedUnixNS))
			continue // No replay, new request, renewed context, or extra chance.
		}
		if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || !actual.selection.MetadataScoped ||
			actual.selection.OriginalRetained || actual.selection.Reason != "scoped_single_primary_selected" || actual.selection.ApplyStage != "scoped_apply_applied" {
			t.Log("original exchange", request, "elapsed", time.Duration(finished-started), "body", len(body), "connects", socks.tcpConnects.Load()-tcpBefore, "requests", socks.httpRequests.Load()-httpBefore)
			for n := len(trace); n > 0; n-- {
				t.Logf("dial: %+v", <-trace)
			}
			t.Fatal("actual admitted sequential completebody", request, err, actual.selection)
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		var terminal *ScopedEnhancementTCPOutcome
		for _, row := range rows {
			if row.Facts().Kind == "transport_closed" {
				terminal, _ = row.(*ScopedEnhancementTCPOutcome)
			}
		}
		if terminal == nil || terminal.native == nil || terminal.native.EstablishedFlow() == nil || terminal.facts.Flow == nil || terminal.facts.Flow.TerminalSettled() {
			t.Fatal("native real terminal custody absent or prematurely acknowledged", request)
		}
		retained, found := sessionFlowsForTest(session)[terminal.native.EstablishedFlow()]
		if !found || retained.slot < 0 || retained.slot >= len(scopedTCPTerminalSlots) || retained.native != terminal.native.EstablishedFlow() || retained.flow != terminal.facts.Flow {
			t.Fatal("real terminal did not own its exact allocated global slot", request)
		}
		originalSlot := scopedTCPTerminalSlots[retained.slot].Load()
		if originalSlot == nil || originalSlot.native != retained.native || originalSlot.flow != retained.flow || originalSlot.session != session {
			t.Fatal("global slot did not retain this exact native/Core flow", request)
		}
		deferred, settled, recovered := observedRoutes.terminalDeferred.Load(), observedRoutes.terminalSettled.Load(), observedRoutes.terminalRecovered.Load()
		terminal.ObserveTerminalDeferral()
		terminal.ObserveTerminalDeferral()
		terminal.AcknowledgeSettledTargetOutcome()
		if observedRoutes.terminalDeferred.Load() != deferred+1 || observedRoutes.terminalSettled.Load() != settled || observedRoutes.terminalRecovered.Load() != recovered {
			t.Fatal("contention must count each exact carrier once, before ACK")
		}
		before := len(sessionFlowsForTest(session))
		if before != 1 || scopedTCPTerminalSlots[retained.slot].Load() != originalSlot {
			t.Fatal("pre-persistence native cleanup treated Current=false asACK", request, before)
		}
		if result, err := learner.Ingest(context.Background(), rows); err != nil || result.Accepted != len(rows) {
			t.Fatal("real terminal persistence", request, result, err)
		}
		if !terminal.facts.Flow.TerminalSettled() {
			t.Fatal("successful durable terminal lacked exactsettledACK", request)
		}
		terminal.AcknowledgeSettledTargetOutcome()
		terminal.AcknowledgeSettledTargetOutcome()
		terminal.ObserveTerminalDeferral()
		if observedRoutes.terminalDeferred.Load() != deferred+1 || observedRoutes.terminalSettled.Load() != settled+1 || observedRoutes.terminalRecovered.Load() != recovered+1 {
			t.Fatal("retried terminal settlement should count only once")
		}
		after := len(sessionFlowsForTest(session))
		if after != 0 || scopedTCPTerminalSlots[retained.slot].Load() != nil {
			t.Fatal("settled native original slot leaked beyond original256 capacity", request, after)
		}
		if result, err := learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{terminal}); err != nil || result.Accepted != 0 {
			t.Fatal("closed actual terminal replayed custody", result, err)
		}
		admitted++
	}
	if admitted == 0 || admitted+unadmitted != MaxScopedEnhancementTCPOutcomeQueue+1 ||
		socks.tcpConnects.Load() != int64(admitted) || socks.httpRequests.Load() != int64(admitted) {
		t.Fatal("terminal cleanup lacked actual coverage or allocated/replayed extra business", admitted, unadmitted, socks.tcpConnects.Load(), socks.httpRequests.Load())
	}
	t.Logf("original257 each-once occurrences: admitted=%d explicit-budget-unadmitted=%d", admitted, unadmitted)
}

func TestScopedEnhancementActualTerminalSurvivesProducerAndSourceFenceContention(t *testing.T) {
	for _, boundary := range []string{"queue", "flow", "source", "source-lost"} {
		t.Run(boundary, func(t *testing.T) {
			drainScopedTCPQueueForTest()
			started, resume := make(chan struct{}, 1), make(chan struct{})
			socks := newScopedSOCKSFixtureWithBodyGate(t, 0, started, resume)
			f := newEnhancementGrantNativeFixtureWithYAML(t, scopedSOCKSYAML(t, socks))
			planning := scopedEnhancementDNSPlanning(t, f)
			scopedMigrationIngress(t)
			_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 49001)
			_, learner := scopedMigrationRefresh(t, f, planning, nil)
			var releaseSlots func()
			initialReadReturned := make(chan struct{})
			droppedBefore := scopedTCPOutcomeQueue.dropped.Load()
			logOriginalRows := func(label string, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) {
				kinds := make([]string, 0, len(rows))
				for _, row := range rows {
					kinds = append(kinds, row.Facts().Kind)
				}
				droppedAfter := scopedTCPOutcomeQueue.dropped.Load()
				t.Logf("%s actual rows=%v dropped_before=%d dropped_after=%d dropped_delta=%d", label, kinds, droppedBefore, droppedAfter, droppedAfter-droppedBefore)
			}
			type completion struct {
				body []byte
				err  error
			}
			done := make(chan completion, 1)
			go func() {
				body, err := scopedTCPExchangeWithInitialRead(t, initialReadReturned)
				done <- completion{body, err}
			}()
			select {
			case <-started:
			case <-time.After(time.Second):
				close(resume)
				<-done
				logOriginalRows("first-body failure after original request closure", DrainScopedEnhancementTCPOutcomes(64))
				t.Fatal("actual first body absent")
			}
			// Origin Flush precedes the native first-I/O observers. A response
			// received by this original client proves its native Read returned,
			// including the once-only control publication, before our first drain.
			select {
			case <-initialReadReturned:
			case <-time.After(time.Second):
				close(resume)
				<-done
				logOriginalRows("initial-read failure after original request closure", DrainScopedEnhancementTCPOutcomes(64))
				t.Fatal("actual initial response Read did not return within original budget")
			}
			prior := DrainScopedEnhancementTCPOutcomes(64)
			logOriginalRows("initial control facts after original response Read", prior)
			kinds := make(map[string]int)
			validTarget := true
			for _, row := range prior {
				facts := row.Facts()
				kinds[facts.Kind]++
				validTarget = validTarget && facts.Query.Target.Identity.Value == "scope.example" && facts.Query.Target.Identity.Port == 80 &&
					facts.Query.Target.Identity.Protocol == "tcp" && facts.Query.RuleFingerprint == f.catalog.Catalog.Rules[2].RuleFingerprint && facts.Query.OriginalAdapter == "Review"
			}
			if len(prior) != 2 || kinds["adapter_error"] != 1 || kinds["adapter_return"] != 1 || !validTarget {
				close(resume)
				<-done
				t.Fatal("actual initial facts absent or changed", kinds, validTarget)
			}
			scopedTransferIngestLiveOriginalRows(t, learner, prior)
			switch boundary {
			case "queue":
				scopedTCPOutcomeQueue.mu.Lock()
			case "flow":
				releaseSlots = fillTerminalSlotsForTest()
			case "source":
				operations.Lock()
			case "source-lost":
				tunnel.UpdateProxies(tunnel.Proxies(), nil)
			}
			close(resume)
			result := <-done
			switch boundary {
			case "queue":
				scopedTCPOutcomeQueue.mu.Unlock()
			case "flow":
				releaseSlots()
			}
			if result.err != nil || sha256.Sum256(result.body) != sha256.Sum256(socks.body) {
				if boundary == "source" {
					operations.Unlock()
				}
				t.Fatal("observation contention truncated real body", result.err)
			}
			rows := DrainScopedEnhancementTCPOutcomes(64)
			if len(rows) != 1 || rows[0].Facts().Kind != "transport_closed" {
				if boundary == "source" {
					operations.Unlock()
				}
				t.Fatal("real terminal lost during producer contention", len(rows))
			}
			terminal := rows[0].(*ScopedEnhancementTCPOutcome)
			if terminal.native.EstablishedFlow().ClosedAtUnixMS() == 0 || terminal.native.EstablishedFlow().TerminalOutcome() != terminal.native || terminal.native.ClaimTerminalObservation() {
				if boundary == "source" {
					operations.Unlock()
				}
				t.Fatal("terminal private single-slot/replay custody incorrect")
			}
			if boundary == "source" || boundary == "source-lost" {
				admitted, err := learner.Ingest(context.Background(), rows)
				if admitted.Accepted != 0 || terminal.facts.Flow.TerminalSettled() {
					if boundary == "source" {
						operations.Unlock()
					}
					t.Fatal("source unavailable became positive/ACK", admitted, err)
				}
				if boundary == "source-lost" {
					return
				}
				operations.Unlock()
			}
			scopedTransferIngestLiveOriginalRows(t, learner, rows)
			terminal.AcknowledgeSettledTargetOutcome()
			if !terminal.facts.Flow.TerminalSettled() || len(DrainScopedEnhancementTCPOutcomes(64)) != 0 {
				t.Fatal("exact raw terminal did not settle once after contention")
			}
			if socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
				t.Fatal("terminal retry replayed business")
			}
		})
	}
}

// Dedicated to the original terminal-contention occurrence. The pipe, metadata,
// request and deadlines match scopedTCPExchange; only the real response Read
// notification is added. It neither inspects nor retries a native observation.
func scopedTCPExchangeWithInitialRead(t *testing.T, initialReadReturned chan<- struct{}) ([]byte, error) {
	t.Helper()
	client, ingress := net.Pipe()
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: "scope.example", DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 80,
		SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32101}
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
	_ = client.SetDeadline(time.Now().Add(3 * time.Second))
	_, writeErr := fmt.Fprintf(client, "GET /fixture HTTP/1.1\r\nHost: scope.example\r\nConnection: close\r\n\r\n")
	r, err := http.ReadResponse(bufio.NewReader(client), nil)
	var body []byte
	if err == nil {
		close(initialReadReturned)
		body, err = io.ReadAll(io.LimitReader(r.Body, 200000))
		_ = r.Body.Close()
		if r.StatusCode != 200 {
			err = fmt.Errorf("status %d", r.StatusCode)
		}
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		return body, fmt.Errorf("actual TCP ingress did not settle")
	}
	if err == nil {
		err = writeErr
	}
	return body, err
}

func TestScopedEnhancementActualTerminalHasReservedCustodyWhenRealEventQueueFull(t *testing.T) {
	drainScopedTCPQueueForTest()
	// The matched UDP drain leaves setup failures from a preceding fixture
	// in this shared budget. A retired owner can retain them for 500 ms.
	// Let the ordinary consumer expire them before opening any TCP sockets.
	deadline := time.Now().Add(time.Second)
	for {
		DrainScopedEnhancementUDPObservations(MaxScopedEnhancementTCPOutcomeDrain)
		scopedTCPOutcomeQueue.mu.Lock()
		udp := len(scopedTCPOutcomeQueue.udpRows) + len(scopedTCPOutcomeQueue.udpPending)
		scopedTCPOutcomeQueue.mu.Unlock()
		if udp == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("prior UDP fixture still occupies %d shared queue slots", udp)
		}
		time.Sleep(10 * time.Millisecond)
	}
	f, socks, planning := scopedSocketFixture(t)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 49002)
	core := scopedCollectionCore(t, f, planning)
	old, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), old, nil); err != nil {
		t.Fatal(err)
	}
	// Fill the ordinary queue with real socket receipts, not literal witnesses.
	for i := 0; i < 86; i++ {
		body, _, err := scopedTCPExchange(t, "scope.example")
		if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) {
			t.Fatal("real capacity setup", i, err)
		}
	}
	scopedTCPOutcomeQueue.mu.Lock()
	ordinary, total := len(scopedTCPOutcomeQueue.rows), scopedEnhancementOutcomeQueueLengthLocked()
	scopedTCPOutcomeQueue.mu.Unlock()
	if ordinary != MaxScopedEnhancementTCPOutcomeQueue || total != MaxScopedEnhancementTCPOutcomeQueue {
		t.Fatalf("actual ordinary queue not saturated: tcp=%d total=%d", ordinary, total)
	}
	_, learner := scopedMigrationRefresh(t, f, planning, old)
	body, _, err := scopedTCPExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) {
		t.Fatal("saturated queue changed full body", err)
	}
	var terminal appservice.RuntimeEnhancementTargetOutcomeWitness
	first := DrainScopedEnhancementTCPOutcomes(64)
	for _, row := range first {
		if row.Facts().Flow != nil && row.Facts().Kind == "transport_closed" {
			terminal = row
		}
	}
	if terminal == nil || len(first) != 64 {
		t.Fatal("real terminal starved behind saturated ordinary queue", len(first))
	}
	// A slow ordinary consumer cannot starve this receipt: it has already been
	// handed off in the first bounded batch, and its original deadline is fixed.
	scopedTransferIngestLiveOriginalRows(t, learner, []appservice.RuntimeEnhancementTargetOutcomeWitness{terminal})
	for lenRows := 0; lenRows <= MaxScopedEnhancementTCPOutcomeQueue; {
		rows := DrainScopedEnhancementTCPOutcomes(64)
		if len(rows) == 0 {
			break
		}
		lenRows += len(rows)
		for _, row := range rows {
			if row.Facts().Flow != nil && row.Facts().Kind == "transport_closed" {
				if terminal != nil {
					t.Fatal("terminal emitted twice")
				}
				terminal = row
			}
		}
	}
	if !terminal.Facts().Flow.TerminalSettled() || socks.tcpConnects.Load() != 87 || socks.httpRequests.Load() != 87 {
		t.Fatal("reserved terminal did not settle or capacity setup replayed business")
	}
}

func TestScopedEnhancementActualTerminalLateDequeueCannotRenewOriginalCloseBudget(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 49003)
	_, learner := scopedMigrationRefresh(t, f, planning, nil)
	body, _, err := scopedTCPExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) {
		t.Fatal("real original body", err)
	}
	session := installedScopedEnhancements.Load().sessions[0]
	var original *tunnel.RouteScopedTCPFlow
	for native := range sessionFlowsForTest(session) {
		original = native
	}
	if original == nil || original.ClosedAtUnixMS() <= 0 {
		t.Fatal("real closed flow not retained")
	}
	until := original.ClosedAtUnixMS() + ScopedEnhancementClosedTerminalRetention.Milliseconds()
	// Test-only delayed consumption reaches the original fence; no production
	// timer, new Close, new sample, or synthetic authority is created.
	if wait := time.Until(time.UnixMilli(until - 20)); wait > 0 {
		time.Sleep(wait)
	}
	operations.Lock()
	rows := DrainScopedEnhancementTCPOutcomes(64)
	var terminal *ScopedEnhancementTCPOutcome
	for _, row := range rows {
		if row.Facts().Kind == "transport_closed" {
			terminal = row.(*ScopedEnhancementTCPOutcome)
		}
	}
	if terminal == nil {
		operations.Unlock()
		t.Fatal("terminal missing before original deadline")
	}
	if got := terminal.TerminalObservationRetryUntilUnixMS(); got != until {
		operations.Unlock()
		t.Fatal("dequeue changed original Close deadline", got, until)
	}
	if terminal.RetireFinishedTerminal() {
		operations.Unlock()
		t.Fatal("live receipt retired before the original Close deadline")
	}
	result, _ := learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{terminal})
	if result.Accepted != 0 || terminal.facts.Flow.TerminalSettled() {
		operations.Unlock()
		t.Fatal("busy source admitted terminal")
	}
	if wait := time.Until(time.UnixMilli(until + 2)); wait > 0 {
		time.Sleep(wait)
	}
	operations.Unlock()
	if terminal.TerminalObservationPending() || terminal.Current() {
		t.Fatal("late retry rebased original deadline")
	}
	result, _ = learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{terminal})
	if result.Accepted != 0 || terminal.facts.Flow.TerminalSettled() || original.ClosedAtUnixMS()+ScopedEnhancementClosedTerminalRetention.Milliseconds() != until {
		t.Fatal("after-fence original receipt gained ACK or renewed Close", result)
	}
	terminal.AcknowledgeSettledTargetOutcome()
	// No further socket or queue scan is required to release a claimed
	// Close. Repeated consumer cleanup cannot charge a second expiry.
	expired := observedRoutes.terminalExpired.Load()
	if !terminal.RetireFinishedTerminal() || !terminal.RetireFinishedTerminal() ||
		scopedTCPTerminalSlots[terminal.retained.slot].Load() != nil || observedRoutes.terminalExpired.Load() != expired+1 {
		t.Fatal("idle Close did not retire exactly once")
	}
	if socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 || len(DrainScopedEnhancementTCPOutcomes(64)) != 0 {
		t.Fatal("deadline expiry replayed business or old receipt")
	}
}

func TestScopedEnhancementEstablishedTCPBodySurvivesSameSourceCollectionReplacement(t *testing.T) {
	drainScopedTCPQueueForTest()
	started, resume := make(chan struct{}, 1), make(chan struct{})
	socks := newScopedSOCKSFixtureWithBodyGate(t, 0, started, resume)
	f := newEnhancementGrantNativeFixtureWithYAML(t, scopedSOCKSYAML(t, socks))
	planning := scopedEnhancementDNSPlanning(t, f)
	oldStatus := tunnel.Status()
	tunnel.OnInnerLoading()
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	t.Cleanup(func() {
		tunnel.ClearRouteResolutionSelector()
		if oldStatus == tunnel.Running {
			tunnel.OnRunning()
		} else if oldStatus == tunnel.Inner {
			tunnel.OnInnerLoading()
		} else {
			tunnel.OnSuspend()
		}
	})
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 46702)
	core := scopedCollectionCore(t, f, planning)
	learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
	if err != nil {
		t.Fatal(err)
	}
	old, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
	if err != nil {
		t.Fatal(err)
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), old, nil); err != nil {
		t.Fatal(err)
	}
	type result struct {
		body []byte
		err  error
	}
	complete := make(chan result, 1)
	initialReadReturned := make(chan struct{})
	droppedBefore := scopedTCPOutcomeQueue.dropped.Load()
	go func() {
		body, err := scopedTCPExchangeWithInitialRead(t, initialReadReturned)
		complete <- result{body, err}
	}()
	deadline := time.After(time.Second)
	select {
	case <-started:
	case <-deadline:
		close(resume)
		<-complete
		t.Fatal("actual stream did not deliver first body segment")
	}
	// Flush only proves the origin sent bytes. Draining here can take the
	// queue lock before the non-blocking first-I/O publisher. The client's
	// initial Read crosses that publisher's sync.Once while the body is gated.
	select {
	case <-initialReadReturned:
	case <-deadline:
		close(resume)
		<-complete
		t.Fatal("actual stream did not reach the client within the initial read budget")
	}
	prior := DrainScopedEnhancementTCPOutcomes(64)
	if len(prior) != 2 || prior[0].Facts().Kind != "adapter_error" || prior[1].Facts().Kind != "adapter_return" {
		close(resume)
		<-complete
		t.Fatalf("started live stream did not preserve actual dial stages: count=%d dropped=%d", len(prior), scopedTCPOutcomeQueue.dropped.Load()-droppedBefore)
	}
	if old.PendingTCPHandoffs() != nil {
		close(resume)
		t.Fatal("an established stream blocked routine renewal")
	}
	nextCore := scopedCollectionCore(t, f, planning)
	nextLearner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), nextCore)
	if err != nil {
		close(resume)
		t.Fatal(err)
	}
	next, err := PrepareScopedEnhancementExecutionCollection(context.Background(), nextCore, ScopedEnhancementLearnerHealth(nextLearner))
	if err != nil {
		close(resume)
		t.Fatal(err)
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), next, old); err != nil {
		close(resume)
		t.Fatal(err)
	}
	if old.Current() || !next.Current() {
		close(resume)
		t.Fatal("same-source maintenance failed to retire exact old cohort")
	}
	for _, witness := range prior {
		if witness.Current() {
			close(resume)
			t.Fatal("retired native cohort kept old actual witness current")
		}
	}
	close(resume)
	select {
	case r := <-complete:
		if r.err != nil || sha256.Sum256(r.body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 1 {
			t.Fatal("routine cohort replacement truncated/replayed established body", r.err)
		}
	case <-time.After(time.Second):
		t.Fatal("established stream did not finish after maintenance")
	}
	after := DrainScopedEnhancementTCPOutcomes(64)
	if len(after) != 1 || after[0].Facts().Flow == nil || !after[0].Current() || after[0].Lease() != prior[1].Lease() {
		t.Fatal("same-source maintenance lost immutable established-flow observation custody", len(after))
	}
	if admitted, err := nextLearner.Ingest(context.Background(), after); err != nil || admitted.Accepted != 1 || admitted.Ignored != 0 {
		t.Fatal("same-source replacement failed to ingest the original flow, without renewing its dial", err, admitted)
	}
	if admitted, err := nextLearner.Ingest(context.Background(), prior); err != nil || admitted.Accepted != 0 || admitted.Ignored != len(prior) {
		t.Fatal("stale real dial receipt revived new cohort", err, admitted)
	}
}

func newScopedBlackhole(t *testing.T) (net.Listener, chan struct{}, chan struct{}) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	accepted, closed := make(chan struct{}, 1), make(chan struct{}, 1)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		accepted <- struct{}{}
		_, _ = io.Copy(io.Discard, conn) // reads SOCKS greeting, intentionally never replies
		closed <- struct{}{}
	}()
	return listener, accepted, closed
}

func TestScopedEnhancementTCPInternalBlackholeBudgetFallsBackBeforeBusiness(t *testing.T) {
	drainScopedTCPQueueForTest()
	socks := newScopedSOCKSFixture(t)
	blackhole, accepted, closed := newScopedBlackhole(t)
	_, port, _ := net.SplitHostPort(blackhole.Addr().String())
	yaml := scopedSOCKSYAML(t, socks)
	lines := strings.Split(yaml, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "  - {name: local-proxy,") {
			lines[i] = fmt.Sprintf("  - {name: local-proxy, type: socks5, server: 127.0.0.1, port: %s, udp: true}", port)
		}
	}
	f := newEnhancementGrantNativeFixtureWithYAML(t, strings.Join(lines, "\n"))
	planning := scopedEnhancementDNSPlanning(t, f)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 46703)
	scopedMigrationIngress(t)
	collection, learner := scopedMigrationRefresh(t, f, planning, nil)
	pending := make(chan (<-chan struct{}), 1)
	go func() {
		select {
		case <-accepted:
			pending <- collection.PendingTCPHandoffs()
		case <-t.Context().Done():
		}
	}()
	started := time.Now()
	body, _, err := scopedTCPExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 1 || time.Since(started) < tunnel.RouteScopedTCPAttemptBudget || time.Since(started) > tunnel.RouteScopedTCPOverallBudget {
		t.Fatal("internal original blackhole did not yield to one authorized pre-business alternate", err, time.Since(started))
	}
	select {
	case idle := <-pending:
		select {
		case <-idle:
		default:
			t.Fatal("missing handoff signal or leaked dial after serial fallback")
		}
	default:
		t.Fatal("blackhole did not receive the scoped attempt")
	}
	if collection.PendingTCPHandoffs() != nil {
		t.Fatal("serial fallback retained an in-flight handoff")
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("blackholed attempt socket leaked")
	}
	events := DrainScopedEnhancementTCPOutcomes(64)
	if len(events) != 3 {
		t.Fatal("actual blackhole/return/close facts missing", len(events))
	}
	failed, winner := events[0].Facts(), events[2].Facts()
	if failed.Kind != "adapter_error" || failed.ErrorKind != "dial_timeout" || failed.CandidateIdentity != failed.Query.OriginalCandidateIdentity ||
		failed.UploadBytes != 0 || failed.DownloadBytes != 0 || winner.Kind != "transport_closed" || winner.CandidateIdentity == failed.CandidateIdentity {
		t.Fatal("expected the original pre-business timeout followed by the alternate's completed flow", failed, winner)
	}
	// Withhold the successful flow so only the original timeout can affect the next selection.
	if result, err := learner.Ingest(t.Context(), events[:1]); err != nil || result.Accepted != 1 {
		t.Fatal("original timeout was not accepted", result, err)
	}
	health, ok := learner.Read(events[0].Lease(), failed.Query, time.Now().UnixMilli())
	if !ok || len(health.Health) != 1 || health.Health[0].Identity != failed.CandidateIdentity ||
		health.Health[0].Health.State != routing.PathHealthDegraded || health.Health[0].Health.ConsecutiveFailures != 1 || health.Health[0].Health.CircuitOpenUntilUnixMS != 0 {
		t.Fatal("single timeout did not demote the original candidate", health)
	}
	hot, _ := scopedMigrationBody(t, socks, "scope.example", 80, 2)
	if hot[0].Facts().CandidateIdentity != winner.CandidateIdentity || hot[0].Facts().Kind != "adapter_return" ||
		socks.tcpConnects.Load() != 2 || socks.httpRequests.Load() != 2 {
		t.Fatal("next independent request did not go straight to the alternate")
	}
}

func TestScopedEnhancementTCPOutcomeQueueRealCustodyIsBoundedAndNonblocking(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 46704)
	if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err != nil {
		t.Fatal(err)
	}
	before := scopedTCPOutcomeQueue.dropped.Load()
	// A busy control drain must not block native callback, outbound I/O or
	// complete content. The only lost item is bounded optional telemetry.
	scopedTCPOutcomeQueue.mu.Lock()
	body, _, err := scopedTCPExchange(t, "scope.example")
	scopedTCPOutcomeQueue.mu.Unlock()
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || scopedTCPOutcomeQueue.dropped.Load() != before+3 {
		t.Fatal("queue contention blocked business or generated replacement facts", err)
	}
	if rows := DrainScopedEnhancementTCPOutcomes(64); len(rows) != 0 {
		t.Fatal("busy queue secretly enqueued receipts", len(rows))
	}
	// Every receipt below comes from another actual current socket. No literal
	// event or serialized observation is used to fill the capacity fixture.
	for i := 0; i < 86; i++ {
		body, _, err := scopedTCPExchange(t, "scope.example")
		if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) {
			t.Fatal("bounded queue changed live body", i, err)
		}
	}
	if scopedTCPOutcomeQueue.dropped.Load() != before+5 {
		t.Fatal("full real queue did not drop exactly2 above256", scopedTCPOutcomeQueue.dropped.Load()-before)
	}
	total := 0
	for batch := 0; batch < 4; batch++ {
		rows := DrainScopedEnhancementTCPOutcomes(100000)
		if len(rows) != MaxScopedEnhancementTCPOutcomeDrain {
			t.Fatal("drain exceeded/underfilled fixed64 bound", len(rows))
		}
		total += len(rows)
		for _, w := range rows {
			if !w.Current() {
				t.Fatal("real retained queued actor not current")
			}
		}
		if batch == 0 {
			original := rows[0].Facts()
			changed := rows[0].Facts()
			changed.Query.Candidates[0].Identity = "caller-edited-global-name"
			if rows[0].Facts().Query.Candidates[0].Identity != original.Query.Candidates[0].Identity {
				t.Fatal("caller facts mutation edited private candidate custody")
			}
			o := rows[0].(*ScopedEnhancementTCPOutcome)
			o.session.ObserveRouteScopedTCPOutcome(o.native)
		}
	}
	if total != MaxScopedEnhancementTCPOutcomeQueue || len(DrainScopedEnhancementTCPOutcomes(64)) != 0 || socks.tcpConnects.Load() != 87 {
		t.Fatal("claim replay or capacity drift", total, socks.tcpConnects.Load())
	}
}

func TestScopedEnhancementTCPFallbackRequiresExplicitWithinGroupPermission(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	deny, allow := false, true
	// A record denying every operation is correctly unreviewable. Use a real
	// confirmed independent direction permission, with within-group denied,
	// to prove that one permission cannot silently supply the other.
	review, err := f.service.PreviewEnhancementGroupGrant(context.Background(), appservice.EnhancementGroupGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, GroupName: "Review", Permissions: appservice.EnhancementGrantPermissionIntent{
			WithinOriginalGroup: &deny, OtherGroupNames: []string{}, DirectToProxy: &allow, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}})
	if err != nil {
		t.Fatal(err)
	}
	lease := scopedEnhancementIssue(t, f, review, 46705)
	if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err != nil {
		t.Fatal(err)
	}
	body, _, err := scopedTCPExchange(t, "scope.example")
	if err == nil || len(body) != 0 || socks.tcpConnects.Load() != 0 {
		t.Fatal("denied within-group change allocated healthy alternate", err)
	}
	witnesses := DrainScopedEnhancementTCPOutcomes(64)
	if len(witnesses) != 1 {
		t.Fatal("denied fallback altered actual original attempt count", len(witnesses))
	}
	facts := witnesses[0].Facts()
	if facts.Kind != "adapter_error" || facts.ErrorKind != "connection_refused" || len(facts.Query.Candidates) != 1 || facts.Query.Candidates[0].Identity != facts.CandidateIdentity || facts.Query.Candidates[0].Direction != "proxy" {
		t.Fatal("denied grant candidate projection expanded across group/direction", facts)
	}
	if f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
		t.Fatal("denied fallback changed nested/manual choice")
	}
}

func sessionFlowsForTest(s *ScopedEnhancementExecution) map[*tunnel.RouteScopedTCPFlow]*scopedEnhancementEstablishedFlow {
	flows := make(map[*tunnel.RouteScopedTCPFlow]*scopedEnhancementEstablishedFlow)
	for i := range scopedTCPTerminalSlots {
		r := scopedTCPTerminalSlots[i].Load()
		if r != nil && r.session == s && r.flow != nil {
			flows[r.native] = r
		}
	}
	return flows
}

// Exercise the actual reservation policy, including reclaimable settled
// slots. No placeholder can enter the drain or acknowledge a real flow.
func fillTerminalSlotsForTest() func() {
	var held []*scopedEnhancementEstablishedFlow
	for len(held) < len(scopedTCPTerminalSlots) {
		slot := reserveScopedTCPFlow(nil, nil)
		if slot == nil {
			break
		}
		held = append(held, slot)
	}
	return func() {
		for _, r := range held {
			releaseScopedTCPTerminalSlot(r)
		}
	}
}

// Close records are retained in a fixed array. Refilling the first
// available slot must not put a new socket ahead of a waiting Close.
func TestScopedTCPDrainServesWaitingCloseBeforeRefilledSlot(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 48909)
	_, learner := scopedMigrationRefresh(t, f, planning, nil)
	session := installedScopedEnhancements.Load().sessions[0]
	exchange := func() {
		t.Helper()
		body, _, err := scopedTCPExchange(t, "scope.example")
		if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) {
			t.Fatal("real socket did not deliver the expected body", err)
		}
	}
	drain := func() *tunnel.RouteScopedTCPFlow {
		t.Helper()
		batch := DrainScopedEnhancementTCPOutcomes(1)
		if len(batch) != 1 {
			t.Fatalf("missing terminal, got %d", len(batch))
		}
		o, ok := batch[0].(*ScopedEnhancementTCPOutcome)
		if !ok || o.facts.Kind != "transport_closed" || o.retained == nil || o.retained.session != session {
			t.Fatal("did not receive this session's original Close")
		}
		if _, err := learner.Ingest(context.Background(), batch); err != nil || !o.facts.Flow.TerminalSettled() {
			t.Fatal("terminal did not commit", err)
		}
		o.AcknowledgeSettledTargetOutcome()
		return o.native.EstablishedFlow()
	}
	exchange()
	exchange()
	original := sessionFlowsForTest(session)
	if len(original) != 2 {
		t.Fatal("need two retained closes", len(original))
	}
	delete(original, drain())
	exchange()
	if original[drain()] == nil {
		t.Fatal("a refilled slot displaced an older pending Close")
	}
	drain()
	if len(sessionFlowsForTest(session)) != 0 {
		t.Fatal("terminal slot leaked")
	}
}
