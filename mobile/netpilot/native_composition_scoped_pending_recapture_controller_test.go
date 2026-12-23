//go:build netpilot_native_composition

package netpilot

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// The gate never returns a synthetic positive Current. It pauses one genuine
// Ingest witness callback and delegates the exact old pre-Clear carrier.
// Entry alone is not cache-writer proof: the first real ingest result below
// must independently establish cache contention without consuming its context.
type compositionClearCacheWriterGate struct {
	appservice.RuntimeEnhancementTargetOutcomeWitness
	entered, release chan struct{}
	once             sync.Once
}

func (w *compositionClearCacheWriterGate) Current() bool {
	w.once.Do(func() { close(w.entered); <-w.release })
	return w.RuntimeEnhancementTargetOutcomeWitness.Current()
}

// SQLite is injected before any profile, grant or Native holder is issued.
func compositionClearSQLiteFixture(t *testing.T) (*compositionChainFixture, string) {
	t.Helper()
	dir := t.TempDir()
	svc, err := appservice.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return newCompositionChainFixtureWithService(t, compositionScopedFailureController(), svc), dir
}

func TestNativeCompositionSQLiteClearUndoClearOriginalCarrierRetriesAfterRealCacheBusy(t *testing.T) {
	f, dir := compositionClearSQLiteFixture(t)
	c := f.controller
	original := c.ports
	learner := c.learner
	grants, err := f.service.ReadEnhancementGrants(t.Context(), f.profile)
	if err != nil {
		t.Fatal(err)
	}
	read := func() appservice.RuntimeEnhancementTargetCacheReadResult {
		r, e := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile, Target: &f.target, NowUnixMS: time.Now().UnixMilli()})
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	request := func() ([]appservice.RuntimeEnhancementTargetOutcomeWitness, appservice.RuntimeEnhancementTargetOutcomeWitness) {
		body, m, e := f.exchange(t)
		if e != nil || sha256.Sum256(body) != sha256.Sum256(f.body) || m.RouteScopedExecution == nil {
			t.Fatal("real complete scoped TLS body", e)
		}
		rows := original.drain(64)
		var terminal appservice.RuntimeEnhancementTargetOutcomeWitness
		for _, w := range rows {
			if w.Facts().Kind == "transport_closed" {
				if terminal != nil {
					t.Fatal("duplicate original terminal")
				}
				terminal = w
			}
		}
		if terminal == nil || terminal.Facts().Flow == nil || terminal.Facts().Flow.TerminalSettled() {
			t.Fatal("unACKed actual native carrier missing")
		}
		return rows, terminal
	}
	baseline, first := request()
	if err := original.ingest(t.Context(), learner, baseline); err != nil || !first.Facts().Flow.TerminalSettled() {
		t.Fatal("original SQLite baseline ACK", err)
	}
	before := read()
	if len(before.Entries) != 1 || before.Entries[0].Transfer == nil {
		t.Fatal("real initial cached A missing")
	}
	// Keep this genuine pre-Clear flow open while SQLite commits Clear/Undo.
	// Those transactions must not consume a terminal carrier's immutable Close
	// retention before the negative can distinguish Clear from ordinary expiry.
	f.holdBody.Store(true)
	held := make(chan retirementControllerExchange, 1)
	go func() {
		body, metadata, err := f.exchange(t)
		held <- retirementControllerExchange{body: body, metadata: metadata, err: err}
	}()
	select {
	case <-f.heldStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("genuine pre-Clear flow did not reach its held response")
	}
	var oldRows []appservice.RuntimeEnhancementTargetOutcomeWitness
	var preClear appservice.RuntimeEnhancementTargetOutcomeWitness
	for until := time.Now().Add(time.Second); preClear == nil && time.Now().Before(until); {
		rows := original.drain(64)
		oldRows = append(oldRows, rows...)
		for _, row := range rows {
			if row.Facts().Flow != nil && row.Current() {
				preClear = row
				break
			}
		}
		if preClear == nil {
			time.Sleep(time.Millisecond)
		}
	}
	if preClear == nil || preClear.Facts().Flow.TerminalSettled() {
		t.Fatal("pre-Clear actual original flow was not current")
	}
	clearAt := time.Now().UnixMilli()
	cleared, err := f.service.ClearRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile, Target: &f.target, NowUnixMS: clearAt})
	if err != nil || cleared.AffectedTargets != 1 || cleared.SnapshotID == "" || len(read().Entries) != 0 {
		t.Fatal("first actual Clear", err, cleared)
	}
	undo, err := f.service.RestoreRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile, SnapshotID: cleared.SnapshotID, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || undo.AffectedTargets != 1 {
		t.Fatal("actual Undo", err)
	}
	if restored := read(); len(restored.Entries) != 1 || restored.Entries[0].Transfer == nil || !reflect.DeepEqual(restored.Entries[0].Evidence.Records, before.Entries[0].Evidence.Records) || !reflect.DeepEqual(restored.Entries[0].Transfer.Adoptions, before.Entries[0].Transfer.Adoptions) {
		t.Fatal("Undo rewrote original facts/expiry/adoptions")
	}
	secondClear := time.Now().UnixMilli()
	if _, err := f.service.ClearRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile, Target: &f.target, NowUnixMS: secondClear}); err != nil || len(read().Entries) != 0 {
		t.Fatal("second actual Clear", err)
	}
	select {
	case result := <-held:
		t.Fatal("Clear/Undo closed or prematurely completed the original flow", result.err)
	default:
	}
	f.heldReleaseOnce.Do(func() { close(f.heldRelease) })
	select {
	case result := <-held:
		if result.err != nil || sha256.Sum256(result.body) != sha256.Sum256(f.body) || result.metadata.RouteScopedExecution == nil {
			t.Fatal("pre-Clear original complete scoped TLS body", result.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("pre-Clear original flow did not finish after its owned release")
	}
	oldRows = append(oldRows, original.drain(64)...)
	var old appservice.RuntimeEnhancementTargetOutcomeWitness
	for _, row := range oldRows {
		if row.Facts().Kind == "transport_closed" {
			if old != nil {
				t.Fatal("duplicate pre-Clear original terminal")
			}
			old = row
		}
	}
	if old == nil || old.Facts().Flow != preClear.Facts().Flow || old.Lease() != preClear.Lease() || !old.(interface{ TerminalObservationPending() bool }).TerminalObservationPending() {
		t.Fatal("pre-Clear original flow lost its exact native terminal custody")
	}
	oldFacts := old.Facts()
	oldUntil := old.(interface{ TerminalObservationRetryUntilUnixMS() int64 }).TerminalObservationRetryUntilUnixMS()
	if oldFacts.StartedAtUnixMS > clearAt || oldFacts.ObservedAtUnixMS < secondClear {
		t.Fatal("original flow did not cross both immutable Clear barriers")
	}
	if time.Now().UnixMilli() >= oldUntil {
		t.Fatal("old carrier expired before Clear-barrier negative")
	}
	rejected, err := learner.Ingest(t.Context(), oldRows)
	if err != nil || rejected.Accepted != 0 || oldFacts.Flow.TerminalSettled() || len(read().Entries) != 0 {
		t.Fatal("Clear/Undo revived pre-Clear facts or forged ACK", rejected, err)
	}
	// A successful processing pass cannot acknowledge the pre-clear
	// terminal or block the next target retrying a permanent rejection.
	if oldFacts.Flow.TerminalRejection() != appservice.RuntimeTerminalCleared {
		t.Fatal("missing clear fence")
	}
	c.pending, c.pendingLearner, c.pendingUntil = []appservice.RuntimeEnhancementTargetOutcomeWitness{old}, learner, time.Now().Add(scopedEnhancementPendingRetryBudget)
	c.pendingBatch++
	if err := c.flushOutcomesLocked(t.Context(), f.service); err != nil || len(c.pending) != 0 || oldFacts.Flow.TerminalSettled() || len(read().Entries) != 0 {
		t.Fatal("cleared terminal retried or acknowledged", err)
	}
	for time.Now().UnixMilli() <= secondClear {
		time.Sleep(time.Millisecond)
	}
	rows, terminal := request()
	facts, binding := terminal.Facts(), terminal.Lease().Binding()
	until := terminal.(interface{ TerminalObservationRetryUntilUnixMS() int64 }).TerminalObservationRetryUntilUnixMS()
	if facts.StartedAtUnixMS <= secondClear || facts.UploadBytes == 0 || facts.DownloadBytes < uint64(len(f.body)) || until <= time.Now().UnixMilli() || until > facts.ObservedAtUnixMS+native.ScopedEnhancementClosedTerminalRetention.Milliseconds() {
		t.Fatal("new A was not after the immutable Clear barrier")
	}
	// A rejected old carrier holds the real cache writer while remaining inert.
	// No SQL busy_timeout or cancelled context is mislabeled as a lock failure.
	gate := &compositionClearCacheWriterGate{RuntimeEnhancementTargetOutcomeWitness: old, entered: make(chan struct{}), release: make(chan struct{})}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(gate.release) }) }
	defer release()
	holderDone := make(chan error, 1)
	go func() {
		r, e := learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{gate})
		if e == nil && (r.Accepted != 0 || r.Ignored != 1) {
			e = fmt.Errorf("old holder changed facts: %+v", r)
		}
		holderDone <- e
	}()
	var holderJoinOnce sync.Once
	var holderErr error
	joinHolder := func() {
		holderJoinOnce.Do(func() {
			release()
			select {
			case holderErr = <-holderDone:
			case <-time.After(time.Second):
				holderErr = errors.New("original cache writer did not join after its gate was released")
			}
		})
	}
	defer func() {
		joinHolder()
		if holderErr != nil {
			t.Error(holderErr)
		}
	}()
	select {
	case <-gate.entered:
	case <-time.After(time.Second):
		t.Fatal("real cache writer did not reach its witness gate")
	}
	c.pending, c.pendingLearner, c.pendingUntil = rows, learner, time.Now().Add(500*time.Millisecond)
	c.pendingBatch++
	var ingests atomic.Int32
	acked := make(chan struct{})
	var ackOnce sync.Once
	var firstErr, firstContextErr error
	var firstRemaining time.Duration
	var firstReturnAt, retryAt time.Time
	var retireRows atomic.Int32
	var retireNS atomic.Int64
	var diagnostic struct {
		workerStart, firstEntry, firstReturn, secondEntry, secondReturn, ackObserved atomic.Int64
		firstRemainingNS                                                             atomic.Int64
		firstError, firstContextError, secondError, secondContextError, returned     atomic.Int32
	}
	errorKind := func(err error) int32 {
		switch {
		case err == nil:
			return 1
		case errors.Is(err, context.DeadlineExceeded):
			return 2
		case errors.Is(err, context.Canceled):
			return 3
		default:
			return 4
		}
	}
	c.ports.ingest = func(ctx context.Context, l *appservice.RuntimeEnhancementTargetLearner, ws []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		n := ingests.Add(1)
		if l != learner {
			t.Error("original learner changed")
		}
		found := false
		for _, w := range ws {
			found = found || w == terminal
		}
		if !found {
			t.Error("original carrier replaced")
		}
		if n == 1 {
			diagnostic.firstEntry.Store(time.Now().UnixMilli())
			if deadline, ok := ctx.Deadline(); ok {
				firstRemaining = time.Until(deadline)
				diagnostic.firstRemainingNS.Store(int64(firstRemaining))
			}
		} else if n == 2 {
			retryAt = time.Now()
			diagnostic.secondEntry.Store(retryAt.UnixMilli())
		}
		e := original.ingest(ctx, l, ws)
		if n == 1 {
			firstReturnAt = time.Now()
			firstErr = e
			firstContextErr = ctx.Err()
			diagnostic.firstError.Store(errorKind(e))
			diagnostic.firstContextError.Store(errorKind(firstContextErr))
			diagnostic.firstReturn.Store(firstReturnAt.UnixMilli())
			release()
		} else if n == 2 {
			diagnostic.secondError.Store(errorKind(e))
			diagnostic.secondContextError.Store(errorKind(ctx.Err()))
			diagnostic.secondReturn.Store(time.Now().UnixMilli())
		}
		diagnostic.returned.Add(1)
		if facts.Flow.TerminalSettled() {
			ackOnce.Do(func() {
				diagnostic.ackObserved.Store(time.Now().UnixMilli())
				close(acked)
			})
		}
		return e
	}
	if original.retireChains != nil {
		c.ports.retireChains = func(ctx context.Context, l *appservice.RuntimeEnhancementTargetLearner, ws []appservice.RuntimeEnhancementTargetChainRetirementWitness) (appservice.RuntimeEnhancementTargetChainRetirementResult, error) {
			at := time.Now()
			retireRows.Add(int32(len(ws)))
			r, e := original.retireChains(ctx, l, ws)
			retireNS.Add(time.Since(at).Nanoseconds())
			return r, e
		}
	}
	// Discover this same actual local cohort through its existing production
	// method. It is not a fabricated deadline and cannot issue any permission.
	c.ports.renewals = func() []scopedLeaseRenewal {
		if r := c.leaseRenewal(); r != nil {
			return []scopedLeaseRenewal{*r}
		}
		return nil
	}
	wake, done := make(chan struct{}, 1), make(chan struct{})
	go func() {
		defer close(done)
		diagnostic.workerStart.Store(time.Now().UnixMilli())
		c.runWorker(wake)
	}()
	var workerStopOnce sync.Once
	stopWorker := func() { workerStopOnce.Do(func() { close(wake); <-done }) }
	defer func() { release(); stopWorker(); c.ports = original }()
	wake <- struct{}{}
	deadline := time.NewTimer(time.Until(time.UnixMilli(until)))
	defer deadline.Stop()
	select {
	case <-acked:
	case <-deadline.C:
		t.Fatalf("same new-A carrier did not ACK within original Close+2s; ingests=%d returned=%d actual_retirement_rows=%d retirement_duration=%s original_until=%d now=%d worker_start=%d first_entry=%d first_return=%d first_error=%d first_context_error=%d first_remaining_ns=%d second_entry=%d second_return=%d second_error=%d second_context_error=%d ack_observed=%d terminal_settled=%t (error kinds:0=not-returned,1=nil,2=deadline,3=cancelled,4=other)",
			ingests.Load(), diagnostic.returned.Load(), retireRows.Load(), time.Duration(retireNS.Load()), until, time.Now().UnixMilli(),
			diagnostic.workerStart.Load(), diagnostic.firstEntry.Load(), diagnostic.firstReturn.Load(), diagnostic.firstError.Load(), diagnostic.firstContextError.Load(), diagnostic.firstRemainingNS.Load(),
			diagnostic.secondEntry.Load(), diagnostic.secondReturn.Load(), diagnostic.secondError.Load(), diagnostic.secondContextError.Load(), diagnostic.ackObserved.Load(), facts.Flow.TerminalSettled())
	}
	stopWorker()
	c.ports = original
	if !errors.Is(firstErr, context.DeadlineExceeded) || firstContextErr != nil || firstRemaining < time.Second || ingests.Load() < 2 || retryAt.Sub(firstReturnAt) < 50*time.Millisecond {
		t.Fatal("first actual cache busy or original50ms retry not proved", firstErr, firstContextErr, firstRemaining, ingests.Load(), retryAt.Sub(firstReturnAt))
	}
	joinHolder()
	if holderErr != nil {
		t.Fatal("old rejected writer holder", holderErr)
	}
	if !reflect.DeepEqual(facts, terminal.Facts()) || !reflect.DeepEqual(binding, terminal.Lease().Binding()) || terminal.(interface{ TerminalObservationRetryUntilUnixMS() int64 }).TerminalObservationRetryUntilUnixMS() != until || !facts.Flow.TerminalSettled() || oldFacts.Flow.TerminalSettled() || time.Now().UnixMilli() >= until || f.slow.Load()+f.fast.Load() != 3 {
		t.Fatal("retry changed authority/facts/deadlines or replayed business")
	}
	current := read()
	if len(current.Entries) != 1 || current.Entries[0].Transfer == nil {
		t.Fatal("new A durable entry missing")
	}
	closed := 0
	for _, a := range current.Entries[0].Transfer.Adoptions {
		if a.AttemptID == facts.AttemptID && a.Stage == "transport_closed" && a.ObservedAtUnixMS == facts.ObservedAtUnixMS {
			closed++
		}
	}
	if closed != 1 {
		t.Fatal("new A exact terminal adoption missing", closed)
	}
	db, err := sql.Open("sqlite3", "file:"+filepath.Join(dir, "netpilot-runtime-history.sqlite3")+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var payload []byte
	if err = db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var durable struct {
		Index struct {
			Active []string `json:"active"`
		} `json:"runtime_target_evidence_index"`
		Cache struct {
			Barriers []struct {
				ProfileID       string
				Target          routing.TargetIdentity
				ClearedAtUnixMS int64
			}
		} `json:"runtime_scoped_target_cache"`
	}
	if err = json.Unmarshal(payload, &durable); err != nil {
		t.Fatal(err)
	}
	durableClosed, barriers := 0, 0
	for _, digest := range durable.Index.Active {
		var raw []byte
		if err := db.QueryRow("SELECT payload FROM core_target_evidence WHERE digest=?", digest).Scan(&raw); err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != digest {
			t.Fatal("invalid current evidence row", err)
		}
		var e struct {
			Adoptions []appservice.RuntimeEnhancementTargetTransferAdoption
		}
		if err := json.Unmarshal(raw, &e); err != nil {
			t.Fatal(err)
		}
		for _, a := range e.Adoptions {
			if a.AttemptID == facts.AttemptID && a.Stage == "transport_closed" && a.ObservedAtUnixMS == facts.ObservedAtUnixMS {
				durableClosed++
			}
		}
	}
	for _, b := range durable.Cache.Barriers {
		if b.ProfileID == f.profile && b.Target == f.target && b.ClearedAtUnixMS == secondClear {
			barriers++
		}
	}
	if durableClosed != 1 || barriers != 1 {
		t.Fatal("actual SQLite did not retain exact new adoption and immutable Clear barrier", durableClosed, barriers)
	}
	after, err := f.service.ReadEnhancementGrants(t.Context(), f.profile)
	if err != nil || grants.SourceStateVersion.Lineage != after.SourceStateVersion.Lineage ||
		after.SourceStateVersion.Generation < grants.SourceStateVersion.Generation || grants.ProfileID != after.ProfileID ||
		grants.ConfigurationRevision != after.ConfigurationRevision || grants.CollectionRevision != after.CollectionRevision ||
		!reflect.DeepEqual(grants.Slots, after.Slots) || !reflect.DeepEqual(grants.SlotRevisions, after.SlotRevisions) {
		t.Fatal("test changed original authorization", err)
	}
	native.StopTun()
	if c.owned.Current() || terminal.Lease().Current() || old.Current() {
		t.Fatal("Stop retained old authority")
	}
	t.Logf("real SQLite Clear/Undo/Clear; old unACKed carrier rejected; same newA first real cache TryLock=%v ctx.Err=%v remaining=%s then original retry_after_return=%s ACK withinClose=%dms; retire_rows=%d retire_duration=%s; business=3, no replay, no new grant; proxy-backed loopback host only, not c8/Android/DIRECT proof", firstErr, firstContextErr, firstRemaining, retryAt.Sub(firstReturnAt), time.Now().UnixMilli()-(until-2000), retireRows.Load(), time.Duration(retireNS.Load()))
}

func TestNativeCompositionScopedUnsettledMainDoesNotSuppressCompanionTerminal(t *testing.T) {
	c := &productionScopedEnhancements
	c.mu.Lock()
	var mainReleaseOnce sync.Once
	releaseMain := func() { mainReleaseOnce.Do(c.mu.Unlock) }
	defer releaseMain()
	if len(c.pending) != 0 || c.pendingBatch == ^uint64(0) {
		t.Fatal("companion fixture cannot replace another Main pending batch")
	}
	oldLearner, oldService := c.learner, c.service
	oldPending, oldPendingLearner, oldPendingUntil := c.pending, c.pendingLearner, c.pendingUntil
	oldIngest, oldLearnerCurrent := c.ports.ingest, c.ports.learnerCurrent
	// Main admission remains closed before refresh starts the one real worker.
	// Its renewal ports and clocks remain the production implementation.
	f := newRetirementControllerFixture(t, false, 963001)
	companion := &productionTemporaryTargets
	read, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile, Target: &f.target})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: f.context, ExpectedSlotRevision: read.SlotRevision, DurationSeconds: 300, SelectedCandidateReference: f.selected}, newNativeTemporaryTargetReader().(appservice.RuntimeTemporaryTargetScopedPrepareReader))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"expected_slot_revision": preview.SlotRevision, "preview_id": preview.PreviewID, "preview_sha256": preview.PreviewSHA256, "profile_id": f.profile})
	_ = compositionMutation(t, f.service, appservice.CoreMutationApplyRuntimeTemporaryTargetRoute, payload, 963002)
	if err := companion.refresh(t.Context(), f.service, f.profile); err != nil {
		t.Fatal(err)
	}
	ownerJSON, err := native.RouteAuthorityOwnerJSON()
	var owner struct {
		OwnerEpoch     string `json:"owner_epoch"`
		ArtifactSHA256 string `json:"artifact_sha256"`
	}
	if err != nil || json.Unmarshal([]byte(ownerJSON), &owner) != nil || owner.OwnerEpoch != f.owner || owner.ArtifactSHA256 != f.artifact {
		t.Fatal("companion fixture no longer owns the single actual Native scene", err)
	}
	defer func() {
		rows := native.DrainRuntimeTemporaryTargetScopedUses(128)
		var deadlines []int64
		for _, row := range rows {
			deadlines = append(deadlines, row.Facts().SettledAtUnixMS+500)
		}
		native.StopTun()
		observationRetryPruneOriginalTerminals(t, deadlines, func() int { return len(native.DrainRuntimeTemporaryTargetScopedUses(128)) })
		companion.mu.Lock()
		if companion.service == f.service {
			companion.owned, companion.service, companion.profile = nil, nil, ""
		}
		companion.mu.Unlock()
	}()
	productionPersistentRepairs.mu.Lock() // The first peer stays busy through the actual ACK.
	var persistentReleaseOnce sync.Once
	releasePersistent := func() { persistentReleaseOnce.Do(productionPersistentRepairs.mu.Unlock) }
	defer releasePersistent()
	// This controller mutex is separate from native admission and TCP relay.
	// Hold it only until the one real EOF carrier has been captured below.
	companion.mu.Lock()
	var companionReleaseOnce sync.Once
	releaseCompanion := func() { companionReleaseOnce.Do(companion.mu.Unlock) }
	defer releaseCompanion()
	body, metadata, err := f.exchange(t)
	if err != nil || !reflect.DeepEqual(body, f.body) || metadata.RouteScopedExecution == nil {
		t.Fatal("real companion complete body", err)
	}
	rows := native.DrainRuntimeTemporaryTargetScopedUses(128)
	if len(rows) != 1 || !native.RuntimeTemporaryTargetScopedUsesPending(rows) {
		t.Fatal("original unACKed companion terminal missing", len(rows))
	}
	original := rows[0].Facts()
	record := rows[0].Execution().Record()
	if record == nil || record.ProfileID != f.profile || record.Source.Grant.Publication.OwnerEpoch != owner.OwnerEpoch || record.Source.Grant.Publication.ArtifactSHA256 != owner.ArtifactSHA256 {
		t.Fatal("actual companion terminal belongs to another profile/owner/artifact")
	}
	until := original.SettledAtUnixMS + 500
	// Only Main's scheduling obstacle is authorityless. The sole real worker
	// must retain it and durably report/ACK the companion's original native row.
	learner := &appservice.RuntimeEnhancementTargetLearner{}
	w := &scopedControllerTerminalOutcome{until: time.Now().Add(2 * time.Second).UnixMilli(), flow: &appservice.RuntimeEnhancementTargetFlow{}}
	pendingUntil := time.Now().Add(500 * time.Millisecond)
	c.learner, c.service = learner, f.service
	c.pending, c.pendingLearner, c.pendingUntil = []appservice.RuntimeEnhancementTargetOutcomeWitness{w}, learner, pendingUntil
	c.pendingBatch++
	batch := c.pendingBatch
	var attempts, unexpected atomic.Int32
	c.ports.learnerCurrent = func(actual *appservice.RuntimeEnhancementTargetLearner) bool {
		return actual == learner
	}
	c.ports.ingest = func(_ context.Context, actual *appservice.RuntimeEnhancementTargetLearner, outcomes []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		if actual != learner || len(outcomes) != 1 || outcomes[0] != w {
			unexpected.Add(1)
			return native.ErrScopedEnhancementUnavailable
		}
		attempts.Add(1)
		return nil // No ACK: the same original fake Main carrier stays pending.
	}
	defer func() {
		releaseCompanion()
		releaseMain()
		c.mu.Lock()
		defer c.mu.Unlock()
		c.ports.ingest, c.ports.learnerCurrent = oldIngest, oldLearnerCurrent
		if c.learner != learner || c.service != f.service || c.pendingBatch != batch ||
			len(c.pending) > 1 || len(c.pending) == 1 && (c.pending[0] != w || c.pendingLearner != learner) ||
			len(c.pending) == 0 && c.pendingLearner != nil {
			t.Error("companion fixture lost its exact Main batch; foreign custody was not overwritten")
			return
		}
		c.learner, c.service = oldLearner, oldService
		c.pending, c.pendingLearner, c.pendingUntil = oldPending, oldPendingLearner, oldPendingUntil
		// Keep the increment: an old deferred worker ticket cannot regain this identity.
	}()
	releaseCompanion()
	releaseMain()

	// Observe only. The production worker owns every flush and its unchanged
	// wake/50ms retry; the test never starts a second consumer or reports a row.
	deadline := time.NewTimer(time.Until(time.UnixMilli(until)))
	defer deadline.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	var ackedAt int64
	for ackedAt == 0 {
		pending := native.RuntimeTemporaryTargetScopedUsesPending(rows)
		observedAt := time.Now().UnixMilli()
		if observedAt >= until {
			t.Fatalf("original companion terminal was not ACKed before its unchanged EOF+500ms deadline; pending=%v worker_attempts=%d EOF_age_ms=%d", pending, attempts.Load(), observedAt-original.SettledAtUnixMS)
		}
		if !pending {
			ackedAt = observedAt // Before expiry, false requires this native row's exact positive ACK.
			break
		}
		select {
		case <-t.Context().Done():
			t.Fatal(t.Context().Err())
		case <-deadline.C:
			t.Fatal("sole production worker missed the original companion ACK deadline", attempts.Load())
		case <-tick.C:
		}
	}
	c.mu.Lock()
	mainPending := c.learner == learner && c.service == f.service && c.pendingLearner == learner &&
		len(c.pending) == 1 && c.pending[0] == w && w.TerminalObservationPending() &&
		c.pendingUntil == pendingUntil && c.pendingBatch == batch
	c.mu.Unlock()
	if !mainPending || attempts.Load() == 0 || unexpected.Load() != 0 {
		t.Fatal("sole worker did not retain and attempt the exact unACKed Main batch", mainPending, attempts.Load(), unexpected.Load())
	}
	after, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile, Target: &f.target})
	if err != nil || len(after.Records) != 1 || !reflect.DeepEqual(after.Records[0].Scoped, record) ||
		len(after.Records[0].ScopedRecentUses) != 1 || !reflect.DeepEqual(after.Records[0].ScopedRecentUses[0], original) {
		t.Fatal("native ACK lacks the exact durable original Core recent-use fact", err)
	}
	if !reflect.DeepEqual(original, rows[0].Facts()) || ackedAt >= until ||
		f.original.Load() != 1 || f.chosen.Load() != 1 || f.origin.Load() != 2 {
		t.Fatal("companion ACK changed original facts/deadline or replayed business", ackedAt-original.SettledAtUnixMS, f.original.Load(), f.chosen.Load(), f.origin.Load())
	}
	t.Logf("sole production worker durably ACKed the same original companion terminal at EOF+%dms after %d Main attempts; Main remains unACKed, first peer busy, original 500ms deadline and 1/1/2 business counts unchanged", ackedAt-original.SettledAtUnixMS, attempts.Load())
}

// The only business request is completed before either maintenance obstacle is
// introduced. Both cases retain the actual Native Close carrier, old learner,
// original bytes/windows and its original two-second deadline. A callback order
// alone cannot pass: the original production consumer must durably ACK that
// exact Core flow while the maintenance obstacle still exists.
func TestNativeCompositionScopedOriginalTerminalACKSurvivesMaintenanceHeadOfLine(t *testing.T) {
	for _, obstacle := range []string{"due_renewal", "other_lane_busy"} {
		t.Run(obstacle, func(t *testing.T) {
			c := compositionScopedFailureController()
			f := newCompositionChainFixtureWithController(t, c)
			body, metadata, err := f.exchange(t)
			if err != nil || sha256.Sum256(body) != sha256.Sum256(f.body) || metadata.RouteScopedExecution == nil || f.slow.Load() != 1 || f.fast.Load() != 0 {
				t.Fatal("one original complete TLS body", err)
			}
			original := c.ports
			parent, cancel := context.WithCancel(t.Context())
			c.ports.drain = func(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
				rows := original.drain(limit)
				cancel() // First genuine dequeue, before the real cancelled Ingest.
				return rows
			}
			if err := c.flush(parent, f.service); err == nil || len(c.pending) == 0 {
				t.Fatal("original cancellation did not retain the raw batch", err)
			}
			c.ports = original
			defer func() { c.ports = original }()
			learner, batchUntil := c.pendingLearner, c.pendingUntil
			var terminal appservice.RuntimeEnhancementTargetOutcomeWitness
			for _, row := range c.pending {
				if row.Facts().Kind == "transport_closed" {
					if terminal != nil {
						t.Fatal("multiple terminal carriers for one request")
					}
					terminal = row
				}
			}
			if terminal == nil || terminal.Facts().Flow == nil || terminal.Facts().Flow.TerminalSettled() {
				t.Fatal("original opaque terminal custody missing")
			}
			facts, binding := terminal.Facts(), terminal.Lease().Binding()
			until := terminal.(interface{ TerminalObservationRetryUntilUnixMS() int64 }).TerminalObservationRetryUntilUnixMS()
			if until <= time.Now().UnixMilli() || until > facts.ObservedAtUnixMS+native.ScopedEnhancementClosedTerminalRetention.Milliseconds() {
				t.Fatal("original Close deadline was lost or extended")
			}
			clock := &renewalTestClock{now: time.Now(), changed: make(chan struct{}, 32)}
			start := clock.Now()
			c.ports.now, c.ports.newTimer = clock.Now, clock.NewTimer
			var ingests, renewals atomic.Int32
			acked, maintenanceDone := make(chan struct{}), make(chan struct{})
			var ackOnce, maintenanceOnce sync.Once
			c.ports.ingest = func(ctx context.Context, owner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
				if owner != learner {
					t.Error("pending learner changed")
				}
				found := false
				for _, row := range rows {
					found = found || row == terminal
				}
				if !found {
					t.Error("original terminal carrier replaced")
				}
				if ingests.Add(1) == 1 {
					cancelled, stop := context.WithCancel(ctx)
					stop()
					return original.ingest(cancelled, owner, rows)
				}
				err := original.ingest(ctx, owner, rows)
				if facts.Flow.TerminalSettled() {
					ackOnce.Do(func() { close(acked) })
				}
				return err
			}
			if obstacle == "due_renewal" {
				key := new(int)
				c.ports.renewals = func() []scopedLeaseRenewal {
					return []scopedLeaseRenewal{{lane: 2, key: key, deadline: start.Add(scopedLeaseRenewalLead + 25*time.Millisecond).UnixMilli(), refresh: func(ctx context.Context) error {
						renewals.Add(1)
						// A real synchronous maintenance call is allowed its existing
						// budget. It cannot consume the old stream's finite ACK window.
						if !facts.Flow.TerminalSettled() {
							timer := time.NewTimer(time.Until(time.UnixMilli(until + 2)))
							select {
							case <-timer.C:
							case <-ctx.Done():
							}
							timer.Stop()
						}
						maintenanceOnce.Do(func() { close(maintenanceDone) })
						return nil
					}}}
				}
			} else {
				c.ports.renewals = nil
				productionPersistentRepairs.mu.Lock()
				defer productionPersistentRepairs.mu.Unlock()
			}
			wake, workerDone := make(chan struct{}, 1), make(chan struct{})
			go func() { defer close(workerDone); c.runWorker(wake) }()
			defer func() { close(wake); <-workerDone }()
			wake <- struct{}{}
			deadline := time.NewTimer(time.Until(time.UnixMilli(until + 5)))
			defer deadline.Stop()
			if obstacle == "due_renewal" {
				awaitRenewalTest(t, clock, func() bool { return clock.activeAt(start.Add(50 * time.Millisecond)) })
				clock.advance(25 * time.Millisecond) // Renewal due, original retry not yet due.
			}
			// Advance only elapsed scheduling time while the genuine consumer
			// runs. Fast-forwarding 50ms per 1ms of real persistence could expire
			// the unrelated maintenance ticket inside a still-valid ACK window.
			tick := time.NewTicker(10 * time.Millisecond)
			defer tick.Stop()
			advanced := time.Now()
			for !facts.Flow.TerminalSettled() {
				select {
				case <-acked:
				case <-deadline.C:
					t.Fatalf("original terminal lost durable ACK behind %s; ingests=%d original_deadline=%d now=%d", obstacle, ingests.Load(), until, time.Now().UnixMilli())
				case <-tick.C:
					now := time.Now()
					clock.advance(now.Sub(advanced))
					advanced = now
				}
			}
			if !reflect.DeepEqual(facts, terminal.Facts()) || !reflect.DeepEqual(terminal.Lease().Binding(), binding) ||
				terminal.(interface{ TerminalObservationRetryUntilUnixMS() int64 }).TerminalObservationRetryUntilUnixMS() != until ||
				time.Now().UnixMilli() >= until || f.slow.Load() != 1 || f.fast.Load() != 0 {
				t.Fatal("ACK changed raw facts, original source/deadline or replayed traffic")
			}
			c.mu.Lock()
			if !c.pendingUntil.IsZero() && c.pendingUntil != batchUntil {
				t.Error("pending batch deadline renewed")
			}
			c.mu.Unlock()
			if obstacle == "due_renewal" {
				// Maintenance must still run after finite original receipt priority.
				clock.advance(50 * time.Millisecond)
				select {
				case <-maintenanceDone:
				case <-time.After(time.Second):
					t.Fatal("successful ACK starved the due maintenance")
				}
				if renewals.Load() != 1 {
					t.Fatal("due maintenance repeated or disappeared", renewals.Load())
				}
			}
		})
	}
}

// No pre-flush: this replacement must retain the real controller's pending
// original flow, not settle it before the publication boundary is exercised.
func compositionScopedPendingRefreshInputs(t *testing.T, f *compositionChainFixture) (appservice.RuntimeEnhancementExecutionCollectionRequest, appservice.RuntimeRoutePlanSnapshotResult) {
	t.Helper()
	config, err := f.service.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := f.service.AdmitRuntimeRouteCatalog(t.Context(), appservice.RuntimeCatalogAdmissionRequest{ProfileID: f.profile,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: f.owner, ExpectedArtifactSHA256: f.artifact, NowUnixMS: time.Now().UnixMilli()}, newNativeRuntimeCatalogReader())
	if err != nil {
		t.Fatal("actual same-Service catalog recapture", err)
	}
	plans, err := f.service.BuildRuntimeCatalogRoutePlans(t.Context(), appservice.RuntimeCatalogPlanRequest{ProfileID: f.profile,
		ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256,
		NetworkContext: f.network, NowUnixMS: time.Now().UnixMilli()})
	if err != nil {
		t.Fatal("actual same-Service original route plans", err)
	}
	canonical, err := routing.CanonicalRoutePlanSnapshotBytes(plans.BaselineSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = native.InstallRoutePlanSnapshotForOwnerJSON(string(canonical), f.owner); err != nil {
		t.Fatal("actual same-owner canonical catalog installation", err)
	}
	return appservice.RuntimeEnhancementExecutionCollectionRequest{ProfileID: f.profile, ExpectedStateVersion: plans.SourceStateVersion,
			ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: catalog.Catalog.IdentitySHA256, NetworkContext: f.network},
		appservice.RuntimeRoutePlanSnapshotResult{CanonicalPayload: canonical, ProfileID: f.profile,
			SourceStateVersion: plans.SourceStateVersion, Snapshot: plans.BaselineSnapshot}
}

func TestNativeCompositionScopedPendingOriginalTerminalSurvivesSameServiceCaptureReplacement(t *testing.T) {
	c := compositionScopedFailureController()
	f := newCompositionChainFixtureWithController(t, c)
	if c.owned == nil || !c.owned.Installed() || !c.owned.Current() || c.learner == nil || c.service != f.service {
		t.Fatal("actual reviewed original publisher missing")
	}
	oldOwned, oldLearner := c.owned, c.learner
	body, metadata, err := f.exchange(t) // The sole business request in this case.
	if err != nil || sha256.Sum256(body) != sha256.Sum256(f.body) || metadata.RouteScopedExecution == nil || f.slow.Load() != 1 || f.fast.Load() != 0 {
		t.Fatal("one genuine complete original TLS body", err, len(body), f.slow.Load(), f.fast.Load())
	}

	var drained []appservice.RuntimeEnhancementTargetOutcomeWitness
	var ingestErr error
	drains, ingests := 0, 0
	original := c.ports
	parent, cancel := context.WithCancel(t.Context())
	defer cancel()
	c.ports.drain = func(limit int) []appservice.RuntimeEnhancementTargetOutcomeWitness {
		drains++
		drained = original.drain(limit)
		cancel() // Actual cancellation only after the original native drain.
		return drained
	}
	c.ports.ingest = func(ctx context.Context, learner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		ingests++
		ingestErr = original.ingest(ctx, learner, rows)
		return ingestErr
	}
	defer func() { c.ports = original }()
	err = c.flush(parent, f.service)
	c.ports = original
	if drains != 1 || ingests != 1 || len(drained) == 0 || ingestErr == nil || err != ingestErr || parent.Err() == nil ||
		len(c.pending) == 0 || c.pendingLearner != oldLearner || c.pendingUntil.IsZero() {
		t.Fatal("real cancellation did not retain its original unACKed batch", err, ingestErr, drains, ingests, len(c.pending))
	}
	pending := append([]appservice.RuntimeEnhancementTargetOutcomeWitness(nil), c.pending...)
	pendingUntil := c.pendingUntil
	var terminal appservice.RuntimeEnhancementTargetOutcomeWitness
	var terminalFacts appservice.RuntimeEnhancementTargetOutcome
	for _, row := range pending {
		facts := row.Facts()
		if facts.Kind == "transport_closed" && facts.Flow != nil {
			if terminal != nil {
				t.Fatal("single original request produced duplicate closed carriers")
			}
			terminal, terminalFacts = row, facts
		}
	}
	if terminal == nil || terminal.Lease() == nil || terminalFacts.Flow.TerminalSettled() || terminalFacts.DownloadBytes < uint64(len(f.body)) ||
		terminalFacts.UploadBytes == 0 || len(terminalFacts.Windows) == 0 || !terminalFacts.Windows[len(terminalFacts.Windows)-1].Terminal {
		t.Fatal("original native Close/bytes/windows custody missing")
	}
	deadline, ok := terminal.(interface{ TerminalObservationRetryUntilUnixMS() int64 })
	if !ok {
		t.Fatal("original terminal lacks native finite retry metadata")
	}
	terminalUntil := deadline.TerminalObservationRetryUntilUnixMS()
	if remaining := terminalUntil - time.Now().UnixMilli(); remaining <= 0 || remaining > native.ScopedEnhancementClosedTerminalRetention.Milliseconds() {
		t.Fatal("original terminal already expired or extended before recapture", remaining)
	}

	request, result := compositionScopedPendingRefreshInputs(t, f)
	if err = c.refresh(t.Context(), f.service, request, result); err != nil {
		t.Fatal("normal same-Service Core/native replacement", err)
	}
	if c.owned == oldOwned || c.learner == oldLearner || c.learner == nil || !c.owned.Installed() || oldOwned.Installed() ||
		c.service != f.service || c.pendingLearner != oldLearner || c.pendingUntil != pendingUntil || len(c.pending) == 0 ||
		terminalFacts.Flow.TerminalSettled() || !reflect.DeepEqual(terminal.Facts(), terminalFacts) ||
		deadline.TerminalObservationRetryUntilUnixMS() != terminalUntil {
		t.Fatal("replacement rebound, ACKed or renewed original pending custody")
	}
	for _, kept := range c.pending {
		found := false
		for _, old := range pending {
			found = found || kept == old
		}
		if !found {
			t.Fatal("replacement minted a pending carrier")
		}
	}
	terminalKept := false
	for _, kept := range c.pending {
		terminalKept = terminalKept || kept == terminal
	}
	if !terminalKept || oldOwned.Current() || terminal.Lease().Current() {
		t.Fatal("old terminal was lost or old allocation revived")
	}
	if time.Now().UnixMilli() >= terminalUntil || !time.Now().Before(pendingUntil) {
		t.Fatal("original pending budget expired during recapture; no expiry-as-PASS fallback")
	}

	settleCalls := 0
	oldLearnerOnly := true
	c.ports.ingest = func(ctx context.Context, learner *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		settleCalls++
		oldLearnerOnly = oldLearnerOnly && learner == oldLearner
		return original.ingest(ctx, learner, rows)
	}
	err = c.flush(t.Context(), f.service)
	c.ports = original
	if err != nil || settleCalls != 1 || !oldLearnerOnly || len(c.pending) != 0 || c.pendingLearner != nil || !c.pendingUntil.IsZero() ||
		!terminalFacts.Flow.TerminalSettled() || !reflect.DeepEqual(terminal.Facts(), terminalFacts) ||
		deadline.TerminalObservationRetryUntilUnixMS() != terminalUntil || oldOwned.Current() || terminal.Lease().Current() ||
		f.slow.Load() != 1 || f.fast.Load() != 0 || sha256.Sum256(body) != sha256.Sum256(f.body) {
		t.Fatal("original learner did not durably settle original terminal without replay/renewal", err, settleCalls, len(c.pending))
	}
	t.Logf("one genuine full TLS body -> original cancelled Ingest -> same-Service real recapture keeps raw terminal/old learner/original Close deadline -> original durable ACK; no replay, old allocation inert; retained_rows=%d host composition only", len(pending))
}
