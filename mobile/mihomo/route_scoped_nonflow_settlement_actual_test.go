package mihomo

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// An independent reader on the actual database. Join only the live index,
// never the previous generation or a row left in the table for undo.
type committedScopedRow struct {
	Key       json.RawMessage
	Snapshot  routing.TargetEvidenceSnapshot
	Adoptions []appservice.RuntimeEnhancementTargetTransferAdoption
}

func committedScopedTarget(t *testing.T, db *sql.DB) committedScopedRow {
	t.Helper()
	var digest string
	var payload []byte
	err := db.QueryRow(`SELECT e.digest,e.payload FROM core_business_state b
 JOIN core_target_evidence e ON e.digest=json_extract(CAST(b.payload AS TEXT),'$.runtime_target_evidence_index.active[0]')
 WHERE b.singleton=1 AND json_array_length(CAST(b.payload AS TEXT),'$.runtime_target_evidence_index.active')=1`).Scan(&digest, &payload)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(payload)) != digest {
		t.Fatal("expected exactly one valid current evidence row", err)
	}
	var entry committedScopedRow
	if err := json.Unmarshal(payload, &entry); err != nil {
		t.Fatal(err)
	}
	return entry
}

// The negative first check is the actual Mobile operations-lock boundary,
// not a fabricated positive Current. All facts/lease and every later check
// delegate to the genuine Native socket witness. No business request is replayed.
type scopedNonFlowContendedReceipt struct {
	original         appservice.RuntimeEnhancementTargetOutcomeWitness
	checked          atomic.Bool
	settled          atomic.Bool
	postPersist      func() bool
	postPersistDelay time.Duration
	delayed          atomic.Bool
}

func (w *scopedNonFlowContendedReceipt) Current() bool {
	if w.postPersist != nil {
		if w.postPersist() {
			w.checked.Store(true)
			if w.postPersistDelay > 0 {
				if w.delayed.CompareAndSwap(false, true) {
					time.Sleep(w.postPersistDelay)
				}
				return w.original.Current() // Never manufacture a positive native fence.
			}
			operations.Lock()
			defer operations.Unlock()
			return w.original.Current()
		}
		return w.original.Current()
	}
	if w.checked.CompareAndSwap(false, true) {
		operations.Lock()
		defer operations.Unlock()
		return w.original.Current()
	}
	return w.original.Current()
}

type scopedSettlementCase uint8

const (
	scopedPriorHealth scopedSettlementCase = iota
	scopedFirstTerminal
	scopedSlowHandoff
	scopedPriorFailure
	scopedReclaimAfterACK
	scopedFirstIngestDiagnostic
	scopedCommitAfterExpiry
)

func TestScopedActualPostPersistNonFlowWithdrawalKeepsPriorSameKeyHealth(t *testing.T) {
	testScopedActualPostPersistWithdrawal(t, scopedPriorHealth)
}

func TestScopedActualFirstTerminalPostPersistWithdrawalRetriesOriginalWithinDeadline(t *testing.T) {
	testScopedActualPostPersistWithdrawal(t, scopedFirstTerminal)
}

func TestScopedActualFirstTerminalSlowPostPersistHandoffKeepsOriginalClosedCustody(t *testing.T) {
	// Test-controlled post-persist handoff delay, not a storage/phone benchmark.
	testScopedActualPostPersistWithdrawal(t, scopedSlowHandoff)
}

func TestScopedActualCommittedFailureThenFirstTerminalWithdrawalProducesHealthEmpty(t *testing.T) {
	testScopedActualPostPersistWithdrawal(t, scopedPriorFailure)
}

func TestScopedActualPublishedACKDiagnosticSurvivesResourceMapReclamation(t *testing.T) {
	testScopedActualPostPersistWithdrawal(t, scopedReclaimAfterACK)
}

func TestScopedActualFirstIngestReturnDiagnosticCopiesUnsettledOriginalReceipt(t *testing.T) {
	testScopedActualPostPersistWithdrawal(t, scopedFirstIngestDiagnostic)
}

func TestScopedActualCommitPastCloseDeadlineCannotPublishACK(t *testing.T) {
	testScopedActualPostPersistWithdrawal(t, scopedCommitAfterExpiry)
}

// The successful retry has to fit inside the real, non-renewable Close
// budget. Use a private tmpfs directory where available so unrelated disk
// flushes don't turn the post-commit withdrawal into an expiry. Both SQLite
// connections still use the same file, journal and production sync policy.
func scopedSettlementDir(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "linux" {
		if dir, err := os.MkdirTemp("/dev/shm", "netpilot-settlement-*"); err == nil {
			t.Cleanup(func() {
				if err := os.RemoveAll(dir); err != nil {
					t.Error(err)
				}
			})
			return dir
		}
	}
	return t.TempDir()
}

func testScopedActualPostPersistWithdrawal(t *testing.T, scenario scopedSettlementCase) {
	drainScopedTCPQueueForTest()
	dir := scopedSettlementDir(t)
	service, err := appservice.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	socks := newScopedSOCKSFixture(t)
	f := newEnhancementGrantNativeFixtureWithYAMLStrategyOwnerAndService(t, scopedSOCKSYAML(t, socks), "RUNTIME_STRATEGY_LATENCY_FIRST", model.TunnelArtifactOwnerRuleResolutionUnavailable, service)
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
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 61202)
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
	// The configured SOCKS listener is deliberately closed. Only a real
	// scoped decision can reach the live alternative. Preserve evidence if
	// admission expires before this settlement test ever has an ACK to test.
	applied, planned, late, declined := tunnel.ScopedDecisionCounts()
	body, meta, err := scopedTCPExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
		a, p, l, d := tunnel.ScopedDecisionCounts()
		t.Fatalf("cold transfer: err=%v scoped=%t candidates=%d applied=%d planExpired=%d applyExpired=%d declined=%d connects=%d requests=%d",
			err, meta.RouteScopedExecution != nil, meta.RouteCandidateCount, a-applied, p-planned, l-late, d-declined, socks.tcpConnects.Load(), socks.httpRequests.Load())
	}
	var original appservice.RuntimeEnhancementTargetOutcomeWitness
	var accepted []appservice.RuntimeEnhancementTargetOutcomeWitness
	for _, row := range DrainScopedEnhancementTCPOutcomes(64) {
		if row.Facts().Kind == "adapter_error" {
			if original != nil {
				t.Fatal("ambiguous original failure")
			}
			original = row
		} else {
			accepted = append(accepted, row)
		}
	}
	if original == nil || len(accepted) != 2 || !original.Current() || original.Facts().Flow != nil {
		t.Fatal("genuine held non-flow B missing")
	}
	facts := original.Facts()
	binding := original.Lease().Binding()
	if scenario != scopedPriorHealth {
		testScopedActualFirstTerminalRetry(t, learner, accepted, original, dir, socks, scenario)
		return
	}
	if result, err := learner.Ingest(context.Background(), accepted); err != nil || result.Accepted != 2 {
		t.Fatal("actual A return/terminal ingest", result, err)
	}
	prior, usable := learner.Read(original.Lease(), facts.Query, time.Now().UnixMilli())
	if !usable {
		t.Fatal("actual A did not establish available prior health")
	}
	db, err := sql.Open("sqlite3", "file:"+filepath.Join(dir, "netpilot-runtime-history.sqlite3")+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	readRaw := func() (json.RawMessage, int, int) {
		entry := committedScopedTarget(t, db)
		events, adoptions := 0, 0
		for _, record := range entry.Snapshot.Records {
			for _, event := range record.Events {
				if event.AttemptID == facts.AttemptID && event.RequestID == facts.AttemptID && event.FailureCode == "dial_refused" && facts.ErrorKind == "connection_refused" && event.StartedAtUnixMS == facts.StartedAtUnixMS && event.ObservedAtUnixMS == facts.ObservedAtUnixMS {
					events++
				}
			}
		}
		for _, row := range entry.Adoptions {
			if row.AttemptID == facts.AttemptID && row.CandidateIdentity == facts.CandidateIdentity && row.Stage == "adapter_error" && row.ObservedAtUnixMS == facts.ObservedAtUnixMS {
				adoptions++
			}
		}
		return entry.Key, events, adoptions
	}
	priorKey, events, adoptions := readRaw()
	if events != 0 || adoptions != 0 {
		t.Fatal("held B already entered A persistence")
	}
	witness := &scopedNonFlowContendedReceipt{original: original}
	witness.postPersist = func() bool {
		key, events, adoptions := readRaw()
		if !reflect.DeepEqual(key, priorKey) {
			t.Fatal("raw B changed exact source/target key")
		}
		return events == 1 && adoptions == 1
	}
	result, err := learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{witness})
	_, events, adoptions = readRaw()
	pending, pendingKnown := original.(interface{ TargetObservationPending() bool })
	if err != appservice.ErrRuntimeEnhancementTargetLearning || result.Accepted != 0 || !witness.checked.Load() || witness.settled.Load() || events != 1 || adoptions != 1 || !pendingKnown || !pending.TargetObservationPending() {
		t.Fatal("actual post-persist B did not remain raw/unACKed", result, err, events, adoptions)
	}
	if !original.Current() || !original.Lease().Current() || !learner.Current() || !reflect.DeepEqual(binding, original.Lease().Binding()) || !reflect.DeepEqual(facts, original.Facts()) {
		t.Fatal("transient original Native negative changed source or receipt")
	}
	current, usable := learner.Read(original.Lease(), facts.Query, time.Now().UnixMilli())
	if !usable || !reflect.DeepEqual(prior, current) {
		t.Fatal("late non-flow B erased or promoted prior same-key health", current)
	}
	body, metadata, err := scopedTCPExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 2 || socks.httpRequests.Load() != 2 || metadata.RouteScopedExecution == nil {
		t.Fatal("distinct full new request lost accepted A", err)
	}
	newRows := DrainScopedEnhancementTCPOutcomes(64)
	for _, row := range newRows {
		if row.Facts().Kind == "adapter_error" || row.Facts().AttemptID == facts.AttemptID {
			t.Fatal("new request repeated held original failed attempt")
		}
	}
	var terminal appservice.RuntimeEnhancementTargetOutcomeWitness
	var beforeTerminal []appservice.RuntimeEnhancementTargetOutcomeWitness
	for _, row := range newRows {
		if row.Facts().Kind == "transport_closed" {
			if terminal != nil {
				t.Fatal("ambiguous new FLOW terminal")
			}
			terminal = row
		} else {
			beforeTerminal = append(beforeTerminal, row)
		}
	}
	if terminal == nil || terminal.Facts().Flow == nil || len(terminal.Facts().Windows) != 1 || !terminal.Facts().Windows[0].Terminal || !terminal.Current() {
		t.Fatal("actual distinct completed FLOW missing")
	}
	if result, err := learner.Ingest(context.Background(), beforeTerminal); err != nil || result.Accepted != len(beforeTerminal) {
		t.Fatal("actual distinct FLOW preterminal settlement", result, err)
	}
	terminalFacts, terminalBinding := terminal.Facts(), terminal.Lease().Binding()
	terminalRaw := func() bool {
		entry := committedScopedTarget(t, db)
		if !reflect.DeepEqual(entry.Key, priorKey) {
			t.Fatal("FLOW changed exact source/target key")
		}
		events, adoptions := 0, 0
		for _, record := range entry.Snapshot.Records {
			for _, event := range record.Events {
				if event.RequestID == terminalFacts.AttemptID && event.AttemptID == fmt.Sprintf("%s:%d", terminalFacts.AttemptID, terminalFacts.Windows[0].Sequence) && event.ObservedAtUnixMS == terminalFacts.ObservedAtUnixMS {
					events++
				}
			}
		}
		for _, row := range entry.Adoptions {
			if row.AttemptID == terminalFacts.AttemptID && row.CandidateIdentity == terminalFacts.CandidateIdentity && row.Stage == "transport_closed" && row.ObservedAtUnixMS == terminalFacts.ObservedAtUnixMS {
				adoptions++
			}
		}
		return events == 1 && adoptions == 1
	}
	if terminalRaw() {
		t.Fatal("unsubmitted FLOW terminal already durable")
	}
	if !terminal.Current() {
		t.Fatal("original FLOW retention expired before injected final fence")
	}
	flowWitness := &scopedNonFlowContendedReceipt{original: terminal, postPersist: terminalRaw}
	result, err = learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{flowWitness})
	if err != appservice.ErrRuntimeEnhancementTargetLearning || result.Accepted != 0 || !flowWitness.checked.Load() || flowWitness.settled.Load() || !terminalRaw() || terminalFacts.Flow.TerminalSettled() {
		t.Fatal("actual durable FLOW negative became ACK", result, err)
	}
	if !terminal.Current() || !terminal.Lease().Current() || !learner.Current() || !reflect.DeepEqual(terminalBinding, terminal.Lease().Binding()) || !reflect.DeepEqual(terminalFacts, terminal.Facts()) {
		t.Fatal("FLOW withdrawal changed source or receipt")
	}
	current, usable = learner.Read(original.Lease(), facts.Query, time.Now().UnixMilli())
	if !usable || !reflect.DeepEqual(prior, current) {
		t.Fatal("later FLOW erased or promoted completed A", current)
	}
	// Core cursor is private: this proves no terminal ACK, not a direct cursor read.
	// No retry/retention renewal is needed; the next request is distinct business.
	body, metadata, err = scopedTCPExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 3 || socks.httpRequests.Load() != 3 || metadata.RouteScopedExecution == nil {
		t.Fatal("new full request lost sealed A after FLOW withdrawal", err)
	}
	for _, row := range DrainScopedEnhancementTCPOutcomes(64) {
		if row.Facts().Kind == "adapter_error" || row.Facts().AttemptID == terminalFacts.AttemptID {
			t.Fatal("new request replayed old failed candidate/FLOW")
		}
	}
	t.Log(fmt.Sprintf("real cold body -> held original failure -> durable same-key B Native negative -> prior A health -> distinct complete new body; host sockets only"))
}

// This is the first completed flow: no earlier completed health seal exists.
// The retry is the same genuine opaque terminal within its unchanged deadline,
// not another business request, fabricated positive Current or renewed receipt.
func testScopedActualFirstTerminalRetry(t *testing.T, learner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness, original appservice.RuntimeEnhancementTargetOutcomeWitness, dir string, socks *scopedSOCKSFixture, scenario scopedSettlementCase) {
	committedFailure := scenario == scopedPriorFailure
	ingestDiagnostic := scenario == scopedFirstIngestDiagnostic
	slowHandoff := scenario == scopedSlowHandoff
	var terminal appservice.RuntimeEnhancementTargetOutcomeWitness
	var opened []appservice.RuntimeEnhancementTargetOutcomeWitness
	for _, row := range rows {
		if row.Facts().Kind == "transport_closed" {
			terminal = row
		} else {
			opened = append(opened, row)
		}
	}
	if terminal == nil || terminal.Facts().Flow == nil || len(terminal.Facts().Windows) != 1 || !terminal.Current() {
		t.Fatal("actual first terminal missing")
	}
	var prior appservice.RuntimeEnhancementTargetHealth
	if committedFailure {
		if result, err := learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{original}); err != nil || result.Accepted != 1 {
			t.Fatal("original NODE failure before first terminal", result, err)
		}
		failed := original.Facts()
		var usable bool
		prior, usable = learner.Read(original.Lease(), failed.Query, time.Now().UnixMilli())
		if !usable || len(prior.Health) != 1 || prior.Health[0].Identity != failed.CandidateIdentity ||
			failed.CandidateIdentity == terminal.Facts().CandidateIdentity {
			t.Fatal("expected health only for the candidate with the committed failure", prior)
		}
		row := prior.Health[0].Health
		if row.State != routing.PathHealthDegraded || row.ConsecutiveFailures != 1 || row.CircuitOpenUntilUnixMS != 0 ||
			row.EvidenceCount != 0 || row.LastObservedUnixMS != failed.ObservedAtUnixMS {
			t.Fatal("single committed failure did not demote its candidate", row)
		}
	}
	if result, err := learner.Ingest(context.Background(), opened); err != nil || result.Accepted != len(opened) {
		t.Fatal("first original return", result, err)
	}
	facts, binding := terminal.Facts(), terminal.Lease().Binding()
	var settledDiagnostics atomic.Int32
	var invalidSettledDiagnostic atomic.Bool
	ingestReturns := make(chan tunnel.RouteSelectionDiagnosticResult, 2)
	restoreSettlement := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
		if row.OutcomeStage == "mobile_terminal_ingest_first_return" {
			select {
			case ingestReturns <- row:
			default:
			}
		}
		if row.OutcomeStage == "mobile_terminal_settled" {
			if !row.StageAcceptedKnown || !row.StageAccepted || !row.ConnectionClosedKnown || !row.ConnectionClosed {
				invalidSettledDiagnostic.Store(true)
			}
			settledDiagnostics.Add(1)
		}
	})
	defer restoreSettlement()
	ack := terminal.(interface{ AcknowledgeSettledTargetOutcome() })
	ack.AcknowledgeSettledTargetOutcome()
	if settledDiagnostics.Load() != 0 {
		t.Fatal("uncommitted terminal emitted settled diagnostic")
	}
	deadline := terminal.(interface{ TerminalObservationRetryUntilUnixMS() int64 }).TerminalObservationRetryUntilUnixMS()
	db, err := sql.Open("sqlite3", "file:"+filepath.Join(dir, "netpilot-runtime-history.sqlite3")+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	durable := func() bool {
		entry := committedScopedTarget(t, db)
		events, adoptions := 0, 0
		for _, record := range entry.Snapshot.Records {
			for _, event := range record.Events {
				if event.RequestID == facts.AttemptID && event.AttemptID == fmt.Sprintf("%s:%d", facts.AttemptID, facts.Windows[0].Sequence) && event.ObservedAtUnixMS == facts.ObservedAtUnixMS {
					events++
				}
			}
		}
		for _, row := range entry.Adoptions {
			if row.AttemptID == facts.AttemptID && row.CandidateIdentity == facts.CandidateIdentity && row.Stage == "transport_closed" && row.ObservedAtUnixMS == facts.ObservedAtUnixMS {
				adoptions++
			}
		}
		return events == 1 && adoptions == 1
	}
	if durable() || !terminal.Current() {
		t.Fatal("first terminal pre-write identity/deadline")
	}
	if scenario == scopedCommitAfterExpiry {
		testScopedLateTerminalCommit(t, learner, terminal.(*ScopedEnhancementTCPOutcome), db, deadline, durable)
		if !durable() || settledDiagnostics.Load() != 0 || socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
			t.Fatal("late commit lost its raw evidence, published an ACK or replayed business")
		}
		return
	}
	witness := &scopedNonFlowContendedReceipt{original: terminal, postPersist: durable}
	if slowHandoff {
		witness.postPersistDelay = 550 * time.Millisecond
	}
	startedUnixNS := time.Now().UnixNano()
	result, err := learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{witness})
	finishedUnixNS := time.Now().UnixNano()
	if slowHandoff {
		if err != nil || result.Accepted != 1 || !witness.delayed.Load() || !durable() || !facts.Flow.TerminalSettled() {
			t.Fatal("actual slow first terminal lost original closed custody after successful persistence", result, err)
		}
		if terminal.(interface{ TerminalObservationRetryUntilUnixMS() int64 }).TerminalObservationRetryUntilUnixMS() != deadline ||
			!reflect.DeepEqual(binding, terminal.Lease().Binding()) || !reflect.DeepEqual(facts, terminal.Facts()) {
			t.Fatal("slow handoff rebased original deadline/source/facts")
		}
		ack.AcknowledgeSettledTargetOutcome()
		if _, usable := learner.Read(terminal.Lease(), facts.Query, time.Now().UnixMilli()); !usable {
			t.Fatal("durable original terminal did not publish passive health")
		}
		if result, err := learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{original}); err != nil || result.Accepted != 1 {
			t.Fatal("original failure settlement", result, err)
		}
		body, _, err := scopedTCPExchange(t, "scope.example")
		if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 2 || socks.httpRequests.Load() != 2 {
			t.Fatal("distinct warm full body after slow original ACK", err)
		}
		for _, row := range DrainScopedEnhancementTCPOutcomes(64) {
			if row.Facts().Kind == "adapter_error" || row.Facts().AttemptID == facts.AttemptID {
				t.Fatal("new warm request replayed old failure/terminal")
			}
		}
		return
	}
	stored, checked := durable(), witness.checked.Load()
	acknowledged, current := facts.Flow.TerminalSettled(), terminal.Current()
	if err != appservice.ErrRuntimeEnhancementTargetLearning || result.Accepted != 0 || !checked || !stored || acknowledged || !current {
		t.Fatalf("first terminal final-fence: accepted=%d checked=%t stored=%t settled=%t current=%t remaining_ms=%d/%d err=%v",
			result.Accepted, checked, stored, acknowledged, current, deadline-startedUnixNS/1e6, deadline-finishedUnixNS/1e6, err)
	}
	if ingestDiagnostic {
		observed, ok := terminal.(interface {
			TargetIngestDiagnosticEnabled() bool
			ObserveTargetIngestFirstReturn(int64, int64, error)
		})
		if !ok || !observed.TargetIngestDiagnosticEnabled() {
			t.Fatal("original ingest return diagnostic missing")
		}
		observed.ObserveTargetIngestFirstReturn(startedUnixNS, finishedUnixNS, err)
		select {
		case row := <-ingestReturns:
			if row.StartedUnixNS != startedUnixNS || row.FinishedUnixNS != finishedUnixNS || row.ErrorCode != "core_learning_unavailable" ||
				!row.StageAcceptedKnown || row.StageAccepted || !row.TerminalPendingKnown || !row.TerminalPending ||
				!row.ConnectionClosedKnown || !row.ConnectionClosed || row.CandidateSHA256 == "" || row.RuleFingerprint == "" {
				t.Fatal("first return did not copy original failure/clock/unsettled scalar", row)
			}
		default:
			t.Fatal("original ingest return event absent")
		}
	}
	// The first flow contributes no health until its terminal is acknowledged.
	// A refusal committed before that flow retains its exact demotion and expiry.
	if got, usable := learner.Read(terminal.Lease(), facts.Query, time.Now().UnixMilli()); usable != committedFailure || !reflect.DeepEqual(got, prior) {
		t.Fatal("unacknowledged terminal changed previously committed health", got, prior)
	}
	var heldProbe []appservice.RuntimeEnhancementTargetOutcomeWitness
	if committedFailure {
		selection := make(chan tunnel.RouteSelectionDiagnosticResult, 1)
		restore := tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
			if row.EventKind == "selection_return" {
				select {
				case selection <- row:
				default:
				}
			}
		})
		defer restore() // Also release the test observer if the exchange calls t.Fatal.
		heldProbe, _ = scopedMigrationBody(t, socks, "scope.example", 80, 2)
		restore()
		if !terminal.Current() {
			t.Fatal("original terminal expired before retry")
		}
		select {
		case row := <-selection:
			if row.PlanStage != "scoped_learning_read_accepted" || row.RankBasis != string(routing.RoutePlanReasonOnlyEligible) {
				t.Fatal("next selection did not use the committed demotion", row)
			}
		default:
			t.Fatal("actual original selection diagnostic missing")
		}
		for _, receipt := range heldProbe {
			probe := receipt.Facts()
			if probe.CandidateIdentity != facts.CandidateIdentity || probe.AttemptID == facts.AttemptID || probe.Kind == "adapter_error" {
				t.Fatal("new request did not go straight to the alternate", probe.Kind, probe.CandidateIdentity, probe.AttemptID)
			}
		}
		// Do not ingest the distinct probe before the same original terminal retry:
		// its success must not supply the health that this assertion is testing.
	}
	result, err = learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{terminal})
	if err != nil || result.Accepted != 1 || !facts.Flow.TerminalSettled() || !durable() || terminal.Current() {
		t.Fatal("same original terminal failed durable retry", result, err)
	}
	if ingestDiagnostic {
		terminal.(interface{ ObserveTargetIngestFirstReturn(int64, int64, error) }).ObserveTargetIngestFirstReturn(startedUnixNS, time.Now().UnixNano(), nil)
		select {
		case <-ingestReturns:
			t.Fatal("first return repeated after original retry")
		default:
		}
	}
	if got := terminal.(interface{ TerminalObservationRetryUntilUnixMS() int64 }).TerminalObservationRetryUntilUnixMS(); got != deadline || !reflect.DeepEqual(binding, terminal.Lease().Binding()) || !reflect.DeepEqual(facts, terminal.Facts()) {
		t.Fatal("same-carrier retry renewed source/deadline/facts")
	}
	settled, usable := learner.Read(terminal.Lease(), facts.Query, time.Now().UnixMilli())
	if !usable || !slices.ContainsFunc(settled.Health, func(row routing.ScopedNativeRankHealth) bool {
		return row.Identity == facts.CandidateIdentity && row.Health.State == routing.PathHealthHealthy &&
			row.Health.EvidenceCount == 1 && row.Health.LastObservedUnixMS == facts.ObservedAtUnixMS
	}) {
		t.Fatal("original terminal ACK did not publish its candidate's bidirectional success", settled)
	}
	if scenario == scopedReclaimAfterACK {
		// Reclaim exactly this slot between Core settlement and the two
		// delivery attempts below. An absent slot would make this a no-op.
		actual := terminal.(*ScopedEnhancementTCPOutcome)
		retained := scopedTCPFlowFor(actual.session, actual.native.EstablishedFlow())
		if retained == nil || retained != actual.retained {
			t.Fatal("missing original terminal slot before reclamation")
		}
		releaseScopedTCPTerminalSlot(retained)
		if scopedTCPFlowFor(actual.session, actual.native.EstablishedFlow()) != nil {
			t.Fatal("original slot still registered before the ACK diagnostic")
		}
	}
	ack.AcknowledgeSettledTargetOutcome()
	ack.AcknowledgeSettledTargetOutcome()
	if settledDiagnostics.Load() != 1 || invalidSettledDiagnostic.Load() {
		t.Fatal("actual published Core ACK missing or duplicated diagnostic", settledDiagnostics.Load())
	}
	if !committedFailure {
		if result, err := learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{original}); err != nil || result.Accepted != 1 {
			t.Fatal("original exact NODE failure settlement", result, err)
		}
	}
	if len(heldProbe) != 0 {
		if result, err := learner.Ingest(context.Background(), heldProbe); err != nil || result.Accepted != len(heldProbe) {
			t.Fatal("distinct held probe settlement after original ACK", result, err)
		}
	}
	body, _, err := scopedTCPExchange(t, "scope.example")
	wantBodies := int64(2)
	if committedFailure {
		wantBodies++
	}
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != wantBodies || socks.httpRequests.Load() != wantBodies {
		t.Fatal("next distinct full body", err)
	}
	for _, row := range DrainScopedEnhancementTCPOutcomes(64) {
		if row.Facts().Kind == "adapter_error" || row.Facts().AttemptID == facts.AttemptID {
			t.Fatal("new business repeated old failed candidate or terminal")
		}
	}
}

// Pin a real read transaction until the original socket's Close budget has
// elapsed. In rollback-journal mode this holds up COMMIT, not the receipt
// before Ingest. The independent reader must see the write afterwards.
func testScopedLateTerminalCommit(t *testing.T, learner *appservice.RuntimeEnhancementTargetLearner, terminal *ScopedEnhancementTCPOutcome, db *sql.DB, deadline int64, durable func() bool) {
	t.Helper()
	reader, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Rollback()
	var present int
	if err := reader.QueryRow("SELECT singleton FROM core_business_state WHERE singleton = 1").Scan(&present); err != nil || present != 1 {
		t.Fatal("could not establish competing SQLite reader", err)
	}
	if !terminal.Current() {
		t.Fatal("terminal expired before the competing reader was ready")
	}
	released := make(chan error, 1)
	time.AfterFunc(time.Until(time.UnixMilli(deadline+2)), func() { released <- reader.Rollback() })
	rows := []appservice.RuntimeEnhancementTargetOutcomeWitness{terminal}
	result, err := learner.Ingest(context.Background(), rows)
	returned := time.Now().UnixMilli()
	if releaseErr := <-released; releaseErr != nil {
		t.Fatal(releaseErr)
	}
	if returned < deadline || err != appservice.ErrRuntimeEnhancementTargetLearning || result.Accepted != 0 {
		t.Fatalf("commit across Close deadline: remaining_ms=%d accepted=%d err=%v", deadline-returned, result.Accepted, err)
	}
	if !durable() {
		t.Fatal("late commit was not visible to the independent reader before retry")
	}
	facts := terminal.Facts()
	if terminal.Current() || terminal.TerminalObservationPending() || facts.Flow.TerminalSettled() {
		t.Fatal("expired terminal became live or settled")
	}
	if _, usable := learner.Read(terminal.Lease(), facts.Query, returned); usable {
		t.Fatal("expired terminal published health")
	}
	result, _ = learner.Ingest(context.Background(), rows)
	if result.Accepted != 0 || facts.Flow.TerminalSettled() || terminal.TerminalObservationRetryUntilUnixMS() != deadline {
		t.Fatal("retry renewed or acknowledged the expired receipt")
	}
	terminal.AcknowledgeSettledTargetOutcome()
	if !terminal.RetireFinishedTerminal() || scopedTCPFlowFor(terminal.session, terminal.native.EstablishedFlow()) != nil {
		t.Fatal("expired receipt was not retired")
	}
}

func (w *scopedNonFlowContendedReceipt) Lease() *appservice.RuntimeEnhancementExecutionLease {
	return w.original.Lease()
}
func (w *scopedNonFlowContendedReceipt) Facts() appservice.RuntimeEnhancementTargetOutcome {
	return w.original.Facts()
}
func (w *scopedNonFlowContendedReceipt) AcknowledgeCommittedTargetObservation() {
	w.settled.Store(true)
	if ack, ok := w.original.(interface{ AcknowledgeCommittedTargetObservation() }); ok {
		ack.AcknowledgeCommittedTargetObservation()
	}
}

func TestScopedActualNonFlowContentionDoesNotACKIgnoredOriginalFailure(t *testing.T) {
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, true, true), 61201)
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
	body, _, err := scopedTCPExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 1 {
		t.Fatal("genuine one-request cold fallback body", err)
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	if len(rows) != 3 {
		t.Fatal("original real refused/returned/closed facts missing", len(rows))
	}
	var receipt *scopedNonFlowContendedReceipt
	for i, w := range rows {
		if w.Facts().Kind == "adapter_error" {
			if !w.Current() || w.Facts().ErrorKind != "connection_refused" || w.Facts().Flow != nil {
				t.Fatal("original actual error witness not independently current")
			}
			receipt = &scopedNonFlowContendedReceipt{original: w}
			rows[i] = receipt
		}
	}
	if receipt == nil {
		t.Fatal("genuine original failed attempt absent")
	}
	facts := receipt.Facts()
	first, err := learner.Ingest(context.Background(), rows)
	if err != nil || first.Accepted != 2 || first.Ignored != 1 || receipt.settled.Load() {
		t.Fatal("actual transient negative check became ACK or blocked other facts", first, err)
	}
	pending, hasPending := receipt.original.(interface{ TargetObservationPending() bool })
	if !hasPending || !pending.TargetObservationPending() {
		t.Fatal("genuine ordinary failed-attempt carrier lost its pending settlement")
	}
	if !receipt.original.Current() {
		t.Fatal("original source did not remain current after the negative boundary")
	}
	second, err := learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{receipt})
	if err != nil || second.Accepted != 1 || second.Ignored != 0 || !receipt.settled.Load() || pending.TargetObservationPending() {
		t.Fatal("same still-current original error lacked durable per-row ACK", second, err)
	}
	if facts.ObservedAtUnixMS != receipt.Facts().ObservedAtUnixMS || facts.StartedAtUnixMS != receipt.Facts().StartedAtUnixMS ||
		facts.AttemptID != receipt.Facts().AttemptID || socks.tcpConnects.Load() != 1 || socks.httpRequests.Load() != 1 {
		t.Fatal("settlement replayed business, changed source receipt or renewed times")
	}
	page, err := f.service.ListRuntimeEnhancementTargetCachePage(context.Background(), appservice.RuntimeEnhancementTargetCachePageRequest{
		First: &appservice.RuntimeEnhancementTargetCachePageFirst{ProfileID: f.profile.ID, PageSize: 4},
	}, time.Now())
	if err != nil || len(page.Read.Entries) != 1 {
		t.Fatal("committed actual target evidence missing", err)
	}
	failures, completions := 0, 0
	for _, adoption := range page.Read.Entries[0].Transfer.Adoptions {
		if adoption.Stage == "adapter_error" && adoption.AttemptID == facts.AttemptID {
			failures++
		}
		if adoption.Stage == "transport_closed" {
			completions++
		}
	}
	if failures != 1 || completions != 1 {
		t.Fatal("actual failure and fallback completion did not both survive", failures, completions)
	}
}
