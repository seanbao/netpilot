package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
)

// Genuine public consent, cold learning and returned Native socket. The TEST
// schedules an original whole-dial return before taking an actual Mobile lock;
// no positive Current, actor, source or learned health is fabricated. This
// intentional negative does not identify the natural 42817 or phone6081 cause.
func TestScopedActualLearnedReturnedConnectionPreRelayContentionClosesWithoutBusiness(t *testing.T) {
	for _, lockName := range []string{"operations", "state_write"} {
		t.Run(lockName, func(t *testing.T) {
			drainScopedTCPQueueForTest()
			f, socks, planning := scopedSocketFixture(t)
			_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 61202)
			core := scopedCollectionCore(t, f, planning)
			learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
			if err != nil || learner == nil {
				t.Fatal("genuine Core learner unavailable", err)
			}
			native, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
			if err != nil {
				t.Fatal("genuine Native collection unavailable", err)
			}
			if err := InstallScopedEnhancementExecutionCollection(context.Background(), native, nil); err != nil {
				t.Fatal("genuine Native installation failed", err)
			}
			set := installedScopedEnhancements.Load()
			if set == nil || len(set.sessions) != 1 {
				t.Fatal("one genuinely installed scoped session required")
			}
			session := set.sessions[0]
			source := ruleauthority.Read()
			body, metadata, err := scopedTCPExchange(t, "scope.example")
			if err != nil || metadata.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
				t.Fatal("genuine cold fallback body missing", err, len(body), socks.tcpConnects.Load(), socks.httpRequests.Load())
			}
			cold := DrainScopedEnhancementTCPOutcomes(64)
			terminalCount := 0
			coldAttempts := map[string]bool{}
			for _, witness := range cold {
				facts := witness.Facts()
				coldAttempts[facts.AttemptID] = true
				if facts.Kind == "transport_closed" {
					terminalCount++
				}
			}
			if len(cold) != 3 || terminalCount != 1 {
				t.Fatal("actual refused/returned/closed cold receipts required", len(cold), terminalCount)
			}
			if result, err := learner.Ingest(context.Background(), cold); err != nil || result.Accepted != 3 || result.Ignored != 0 {
				t.Fatal("genuine cold evidence failed to establish warm learning", result, err)
			}

			var lock, unlock func()
			if lockName == "operations" {
				lock, unlock = operations.Lock, operations.Unlock
			} else {
				lock, unlock = state.mu.Lock, state.mu.Unlock
			}
			type diagnostic struct {
				EventKind, OutcomeStage, ErrorCode, RankBasis, Reason, PlanStage, ApplyStage string
				GuardStage, GuardPermitStage                                                 string
				ReturnedConnection, GuardCurrentKnown, GuardCurrent                          bool
				SelectorScoped, MetadataScoped, OriginalRetained                             bool
				ConnectionClosedKnown, ConnectionClosed                                      bool
				AttemptCount                                                                 uint32
			}
			reached := make(chan diagnostic, 1)
			proceed := make(chan struct{})
			finished := make(chan struct{})
			trace := make(chan diagnostic, 128)
			var gateUsed atomic.Bool
			var proceedOnce sync.Once
			releaseProceed := func() { proceedOnce.Do(func() { close(proceed) }) }
			held := false // Only the test thread owns or releases the real lock.
			releaseLock := func() {
				if held {
					unlock()
					held = false
				}
			}
			restore := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
				safe := diagnostic{EventKind: row.EventKind, OutcomeStage: row.OutcomeStage, ErrorCode: row.ErrorCode,
					RankBasis: row.RankBasis, Reason: row.Reason, PlanStage: row.PlanStage, ApplyStage: row.ApplyStage,
					GuardStage: row.GuardStage, GuardPermitStage: row.GuardPermitStage,
					ReturnedConnection: row.ReturnedConnection, GuardCurrentKnown: row.GuardCurrentKnown, GuardCurrent: row.GuardCurrent,
					SelectorScoped: row.SelectorScoped, MetadataScoped: row.MetadataScoped, OriginalRetained: row.OriginalRetained,
					ConnectionClosedKnown: row.ConnectionClosedKnown, ConnectionClosed: row.ConnectionClosed, AttemptCount: row.AttemptCount}
				select {
				case trace <- safe:
				default:
				}
				if row.EventKind == "scoped_whole_dial_return" && row.OutcomeStage == "whole_returned_connection" && row.ReturnedConnection && row.ErrorCode == "" && gateUsed.CompareAndSwap(false, true) {
					// TEST-only scheduling after the original successful whole dial.
					// The callback takes no product lock and asks no source question.
					select {
					case reached <- safe:
						<-proceed
					default:
					}
				}
			})
			var restoreOnce sync.Once
			restoreObserver := func() { restoreOnce.Do(restore) }
			t.Cleanup(restoreObserver)
			workerStarted := false
			defer func() {
				releaseProceed()
				releaseLock()
				restoreObserver()
				if workerStarted {
					// Failure paths release both barriers before fixture cleanup.
					// Retain the existing exchange helper's bounded settle budget.
					select {
					case <-finished:
					case <-time.After(5 * time.Second):
						t.Error("released original ingress did not settle before cleanup")
					}
				}
			}()
			var warmBody []byte
			var warmErr error
			var warmScoped bool
			workerStarted = true
			go func() {
				value, m, exchangeErr := scopedApplyBoundaryExchange()
				warmBody, warmErr, warmScoped = value, exchangeErr, m.RouteScopedExecution != nil
				close(finished)
			}()
			var whole diagnostic
			select {
			case whole = <-reached:
			case <-time.After(2 * time.Second):
				releaseProceed()
				t.Fatal("actual learned whole dial never returned its real connection")
			}
			lock()
			held = true
			releaseProceed()
			select {
			case <-finished:
			case <-time.After(5 * time.Second):
				releaseLock()
				t.Fatal("original ingress failed to close while real pre-relay lock was held")
			}
			// The helper has observed actual ingress.done. Product locks are
			// released before assertions, source reads or a new occurrence.
			releaseLock()
			restoreObserver()
			if warmErr == nil || len(warmBody) != 0 || !warmScoped || socks.tcpConnects.Load() != 2 || socks.httpRequests.Load() != 1 || session.retired.Load() {
				t.Fatal("real returned-socket contention was not business-free and nonretiring", warmErr, len(warmBody), warmScoped, socks.tcpConnects.Load(), socks.httpRequests.Load(), session.retired.Load())
			}
			if warmErr.Error() == "actual native baseline ingress did not settle" {
				t.Fatal("watchdog return is not proof actual ingress closed while lock was held")
			}
			var selected, attempt, preRelay diagnostic
			closed := false
			for i := 0; i < cap(trace) && len(trace) != 0; i++ {
				row := <-trace
				switch row.EventKind {
				case "selection_return":
					selected = row
				case "scoped_attempt_return":
					attempt = row
				case "scoped_pre_relay_guard_return":
					preRelay = row
				case "scoped_observation_return":
					closed = closed || row.ConnectionClosedKnown && row.ConnectionClosed
				}
			}
			if selected.Reason != "scoped_single_primary_selected" || selected.PlanStage != "scoped_learning_read_accepted" || selected.ApplyStage != "scoped_apply_applied" || !selected.SelectorScoped || !selected.MetadataScoped || selected.OriginalRetained || selected.RankBasis == "original_rule_preferred" ||
				attempt.OutcomeStage != "actor_returned_connection" || !attempt.ReturnedConnection || !attempt.GuardCurrentKnown || !attempt.GuardCurrent || attempt.ErrorCode != "" ||
				whole.OutcomeStage != "whole_returned_connection" || !whole.ReturnedConnection || whole.AttemptCount != 1 || whole.ErrorCode != "" || !closed {
				t.Fatal("contention was not after actual learned selection and original successful actor/whole checks", selected, attempt, whole, closed)
			}
			// This diagnostic copies the same original guard return. The real
			// held lock supplies an independent negative oracle, not authority.
			wantPermitStage := "scoped_current_operations_busy"
			if lockName == "state_write" {
				wantPermitStage = "scoped_current_state_busy"
			}
			if preRelay.OutcomeStage != "pre_relay_before_handshake" || !preRelay.GuardCurrentKnown || preRelay.GuardCurrent ||
				preRelay.ErrorCode != "scoped_execution_revoked" || preRelay.GuardStage != "execution_permit_initial" || preRelay.GuardPermitStage != wantPermitStage {
				t.Fatal("original guard diagnostic did not identify the actual scheduled negative without rechecking", preRelay, wantPermitStage)
			}
			warmTerminal := 0
			for _, witness := range DrainScopedEnhancementTCPOutcomes(64) {
				facts := witness.Facts()
				if facts.Kind != "transport_closed" {
					continue
				}
				warmTerminal++
				if facts.AttemptID == "" || coldAttempts[facts.AttemptID] || facts.Flow == nil || facts.UploadBytes != 0 || facts.DownloadBytes != 0 || facts.Selection == nil || facts.Selection.RankBasis == "original_rule_preferred" {
					t.Fatal("actual original warm terminal did not prove zero business bytes")
				}
			}
			if warmTerminal != 1 {
				t.Fatal("one actual zero-byte warm terminal required, not inferred from HTTP count", warmTerminal)
			}
			// A different occurrence after the transient lock is released is not
			// replay of the closed request or renewal of any execution authority.
			body, metadata, err = scopedTCPExchange(t, "scope.example")
			if err != nil || metadata.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 3 || socks.httpRequests.Load() != 2 || session.retired.Load() {
				t.Fatal("independent new original occurrence did not complete after contention", err, len(body), socks.tcpConnects.Load(), socks.httpRequests.Load(), session.retired.Load())
			}
			if ruleauthority.Read() != source || f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" {
				t.Fatal("test scheduling altered original source/manual selections")
			}
		})
	}
}

// The existing real fixture's trusted port takes an actual source lock only
// after the original socket is returned. It never manufactures Current=true.
func TestScopedActualPreRelaySourceWaitPreservesOriginalSocketAndFences(t *testing.T) {
	for _, mode := range []string{"released_operations", "released_state", "released_observer_off", "deadline", "revoked", "source_changed", "cancelled",
		"paused", "paused_revoked", "paused_source_changed", "paused_cancelled", "paused_deadline"} {
		t.Run(mode, func(t *testing.T) {
			drainScopedTCPQueueForTest()
			f, socks, planning := scopedSocketFixture(t)
			lock, unlock := operations.Lock, operations.Unlock
			if mode == "released_state" || mode == "revoked" {
				lock, unlock = state.mu.Lock, state.mu.Unlock
			}
			// A scheduler stall holds no source lock. The same socket may proceed
			// only when all original checks still pass on resumption.
			paused := strings.HasPrefix(mode, "paused")
			resume := make(chan struct{})
			entered := make(chan context.Context, 1)
			var armed atomic.Bool
			var ordinary atomic.Bool
			var ordinaryChecks atomic.Int32
			var releaseOnce sync.Once
			var held atomic.Bool
			releaseLock := func() {
				if held.Load() {
					releaseOnce.Do(func() {
						if paused {
							close(resume)
						} else {
							unlock()
						}
					})
				}
			}
			defer releaseLock()
			reader := runtimecatalog.NewReader(runtimecatalog.NativePort{
				NewEnhancementReviewPort: nativeEnhancementReviewPortForTest,
				Owner:                    RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON,
				Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON,
				ExecutionSourceValidate: func(ctx context.Context, ref appservice.RuntimeEnhancementExecutionSourceReference) error {
					if armed.CompareAndSwap(true, false) {
						if !paused {
							lock()
						}
						held.Store(true)
						entered <- ctx
						if paused {
							select {
							case <-resume:
								if appservice.RuntimeEnhancementExecutionSourceMayWait(ctx) {
									t.Error("resumption replenished the source wait")
								}
							case <-ctx.Done():
								return ctx.Err()
							}
						}
					}
					err := ValidateRuntimeEnhancementExecutionSource(ctx, ref)
					if ordinary.Load() {
						ordinaryChecks.Add(1)
						if appservice.RuntimeEnhancementExecutionSourceMayWait(ctx) || ctx.Err() != nil || !errors.Is(err, context.DeadlineExceeded) {
							t.Error("ordinary Core Current waited on its synthetic deadline or changed busy semantics", err)
						}
					}
					return err
				},
				ObservationSourceValidate: ValidateRuntimeEnhancementObservationSource,
				TransferCurrentRead:       ReadRuntimeEnhancementTargetTransferCurrent,
				TargetCaptureRead:         ReadRuntimeEnhancementTargetCapture, TargetCaptureValidate: ValidateRuntimeEnhancementTargetCapture,
				TargetChoicesRead: ReadRuntimeEnhancementTargetChoices, InspectionBegin: BeginRouteNativeInspectionReadJSON,
				InspectionPage: ReadRouteNativeInspectionPageJSON, InspectionValidate: ValidateRouteNativeInspectionReadJSON,
			})
			config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
			admission, err := f.service.AdmitRuntimeRouteCatalog(context.Background(), appservice.RuntimeCatalogAdmissionRequest{
				ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
				ExpectedOwnerEpoch: f.catalog.Catalog.Source.OwnerEpoch, ExpectedArtifactSHA256: f.catalog.Catalog.Source.ArtifactSHA256,
				NowUnixMS: time.Now().UnixMilli(),
			}, reader)
			if err != nil {
				t.Fatal(err)
			}
			f.catalog = admission
			_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 61501)
			core := scopedCollectionCore(t, f, planning)
			learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
			if err != nil {
				t.Fatal(err)
			}
			native, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
			if err != nil {
				t.Fatal(err)
			}
			if err := InstallScopedEnhancementExecutionCollection(context.Background(), native, nil); err != nil {
				t.Fatal(err)
			}
			operations.Lock()
			ordinary.Store(true)
			ordinaryStarted := time.Now()
			plainCollection, plainLease := core.Current(), core.Leases()[0].Current()
			ordinaryElapsed := time.Since(ordinaryStarted)
			ordinary.Store(false)
			operations.Unlock()
			if plainCollection || plainLease || ordinaryChecks.Load() != 2 || !core.Current() || !core.Leases()[0].Current() {
				t.Fatal("ordinary Core Current changed fast busy/nonretiring semantics", plainCollection, plainLease, ordinaryChecks.Load())
			}
			t.Logf("ordinary Core collection+lease sourcebusy rejected without waiting: %s", ordinaryElapsed)
			body, metadata, err := scopedTCPExchange(t, "scope.example")
			if err != nil || metadata.RouteScopedExecution == nil || sha256.Sum256(body) != sha256.Sum256(socks.body) {
				t.Fatal("genuine cold body", err)
			}
			cold := DrainScopedEnhancementTCPOutcomes(64)
			if len(cold) != 3 || socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
				t.Fatal("original cold sockets/outcomes", len(cold))
			}
			if got, err := learner.Ingest(context.Background(), cold); err != nil || got.Accepted != 3 || got.Ignored != 0 {
				t.Fatal("genuine learning", got, err)
			}
			var whole atomic.Bool
			var restore func()
			restore = tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
				if row.EventKind == "scoped_whole_dial_return" && row.ReturnedConnection && whole.CompareAndSwap(false, true) {
					armed.Store(true)
					if mode == "released_observer_off" {
						restore()
					}
				}
			})
			defer restore()
			caller, cancel := context.WithCancel(context.Background())
			if mode == "paused_deadline" {
				timeout, stop := context.WithTimeout(caller, 700*time.Millisecond)
				defer stop()
				caller = timeout
			}
			defer cancel()
			finished := make(chan struct{})
			var warmBody []byte
			var warmErr error
			var warmScoped bool
			defer func() {
				cancel()
				releaseLock()
				restore()
				select {
				case <-finished:
				case <-time.After(5 * time.Second):
					t.Error("released original source-wait ingress did not settle before fixture cleanup")
				}
				releaseLock()
			}()
			go func() {
				defer close(finished)
				value, m, err := scopedTCPExchangeDestinationContext(t, caller, "scope.example", 80, netip.MustParseAddr("198.51.100.10"))
				warmBody, warmErr, warmScoped = value, err, m.RouteScopedExecution != nil
			}()
			var original context.Context
			select {
			case original = <-entered:
			case <-time.After(2 * time.Second):
				t.Fatal("actual returned socket never entered original source validator")
			}
			if _, bounded := original.Deadline(); !bounded || original.Err() != nil {
				t.Fatal("source validator lost original bounded context")
			}
			if mode != "deadline" && mode != "paused_deadline" {
				if paused {
					time.Sleep(85 * time.Millisecond)
				} else {
					time.Sleep(2 * time.Millisecond)
				}
				select {
				case <-finished:
					t.Fatal("busy source accepted/rejected before original lock release")
				default:
				}
				switch mode {
				case "revoked", "paused_revoked":
					b := core.Leases()[0].Binding()
					payload, _ := json.Marshal(map[string]any{"profile_id": b.ProfileID, "record_id": b.RecordID, "expected_record_revision": b.RecordRevision, "expected_record_sha256": b.RecordSHA256, "expected_collection_revision": b.CollectionRevision, "expected_slot_revision": b.SlotRevision})
					got, err := f.service.ExecuteCoreMutation(context.Background(), enhancementGrantNativeMutation(t, appservice.CoreMutationRevokeEnhancementGrant, payload, 61502))
					if err != nil || got == nil || got.State != appservice.MutationStateCommitted {
						t.Fatal("actual public revoke while source wait", err)
					}
				case "source_changed", "paused_source_changed":
					f.inner.ForceSet("DIRECT")
				case "cancelled", "paused_cancelled":
					cancel()
				}
				if mode != "cancelled" && mode != "paused_cancelled" {
					releaseLock()
				}
			}
			select {
			case <-finished:
			case <-time.After(5 * time.Second):
				releaseLock()
				t.Fatal("original source wait did not settle inside original budget")
			}
			if mode == "paused_deadline" && !errors.Is(caller.Err(), context.DeadlineExceeded) {
				t.Error("independent timer ended a still-valid transport")
			}
			releaseLock()
			restore()
			positive := mode == "paused" || mode == "released_operations" || mode == "released_state" || mode == "released_observer_off"
			if !warmScoped || socks.tcpConnects.Load() != 2 {
				t.Fatal("original returned socket was repeated/replaced", warmScoped, socks.tcpConnects.Load())
			}
			rows := DrainScopedEnhancementTCPOutcomes(64)
			terminal := 0
			for _, w := range rows {
				if w.Facts().Kind == "transport_closed" {
					terminal++
					if !positive && (w.Facts().UploadBytes != 0 || w.Facts().DownloadBytes != 0) {
						t.Fatal("withdrawn/cancelled/busy source sent business bytes")
					}
				}
			}
			if positive {
				if warmErr != nil || sha256.Sum256(warmBody) != sha256.Sum256(socks.body) || socks.httpRequests.Load() != 2 || terminal != 1 || len(rows) != 2 {
					t.Fatal("same original socket did not recover with real body/terminal", warmErr, len(warmBody), len(rows), terminal)
				}
				if got, err := learner.Ingest(context.Background(), rows); err != nil || got.Accepted != 2 || got.Ignored != 0 {
					t.Fatal("recovered original terminal not learned", got, err)
				}
			} else if warmErr == nil || len(warmBody) != 0 || socks.httpRequests.Load() != 1 {
				t.Fatal("expired/revoked/changed/cancelled source relayed business", warmErr, socks.httpRequests.Load())
			}
		})
	}
}
