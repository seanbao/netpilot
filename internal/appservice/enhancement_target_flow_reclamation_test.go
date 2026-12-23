package appservice

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// These are genuine Core public-Confirm/opaque-flow constructor controls over
// trusted native ports. Native socket and Android results are separate gates.
func scopedTerminalFacts(flow *RuntimeEnhancementTargetFlow, elapsed time.Duration) RuntimeEnhancementTargetOutcome {
	facts := cloneScopedTransferFacts(flow.private.facts)
	start := facts.StartedUnixNS
	facts.Flow, facts.Kind = flow, "transport_closed"
	facts.ObservedUnixNS = start + int64(elapsed)
	facts.ObservedAtUnixMS = facts.ObservedUnixNS / 1_000_000
	facts.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, StartedUnixNS: start, ObservedUnixNS: facts.ObservedUnixNS,
		ElapsedNS: int64(elapsed), UploadEndBytes: 7, DownloadEndBytes: 11, Terminal: true}}
	return facts
}

// Trusted native ports plus real SQLite, not a claim about the phone's missing
// final-fence event. The original trial pointer/account is never replaced.
func TestScopedTransferTrialComparisonTemporaryFinalFenceKeepsOriginalOpaqueTrial(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, _, oldLease, query, base, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	reader := &scopedTransferCurrentTestReader{enhancementExecutionTestReader: base, clock: clock.Load}
	config := runtimeConfigForMutationTest(t, svc, oldLease.Binding().ProfileID)
	pub := base.runtimeCatalogTestReader.capture.Publication
	if _, err := svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: pub.OwnerEpoch, ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: clock.Load()}, reader); err != nil {
		t.Fatal(err)
	}
	collection := enhancementCollectionPrepare(t, svc, config.ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
	learner, err := svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), collection)
	if err != nil {
		t.Fatal(err)
	}
	lease := collection.Leases()[0]
	complete := func(id, candidate string, trial *RuntimeEnhancementTransferTrial) {
		flow := scopedTransferOpened(t, learner, lease, query, clock, id, candidate, trial)
		for seq := int64(1); seq <= 2; seq++ {
			scopedTransferWindow(t, learner, flow, clock, seq, time.Second, 64<<10)
		}
		terminal := scopedTransferNextFacts(flow, clock, 3, time.Second, 64<<10)
		terminal.Kind, terminal.Windows[0].Terminal = "transport_closed", true
		result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{
			&enhancementLearningTestWitness{lease: lease, current: true, facts: terminal},
		})
		if err != nil || result.Accepted != 1 || !flow.TerminalSettled() {
			t.Fatal("original qualified terminal did not seal", id, result, err)
		}
	}
	for i := 0; i < 3; i++ {
		complete(fmt.Sprintf("trial-checkpoint-baseline-%d", i), query.Candidates[0].Identity, nil)
	}
	health, ok := learner.Read(lease, query, clock.Load())
	originalTrial := health.Trial
	if !ok || originalTrial == nil {
		t.Fatal("three genuinely sealed baseline resources did not issue the original trial")
	}
	originalMetadata := originalTrial.Metadata()
	used, active, retired := uint32(0), uint32(0), false
	reader.read = func(_ context.Context, request RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
		yes := true
		observed := RuntimeEnhancementTargetTransferCurrentObservation{SourceCurrent: &yes, ObservedAtUnixMS: clock.Load()}
		if request.Trial != nil {
			if request.Trial != originalTrial || request.Trial.Metadata() != originalMetadata {
				t.Fatal("currentness read substituted the original opaque trial")
			}
			remaining := originalMetadata.MaxNewConnections - used
			observed.Trial = &RuntimeEnhancementTrialBudgetObservation{IdentitySHA256: originalMetadata.IdentitySHA256,
				ObservedAtUnixMS: clock.Load(), UsedConnections: &used, ActiveConnections: &active, RemainingConnections: &remaining, Retired: &retired}
		}
		return observed, nil
	}
	for i := 0; i < 2; i++ {
		used++ // Trusted account observation only; this fixture never allocates native credit.
		complete(fmt.Sprintf("trial-checkpoint-candidate-%d", i), query.Candidates[1].Identity, originalTrial)
	}
	before := scopedTransferReadForTest(t, svc, lease, clock.Load()).Transfer
	if before == nil || before.Current == nil || before.Current.ReceiptCustodyCurrent == nil || !*before.Current.ReceiptCustodyCurrent ||
		before.Current.Trial == nil || before.Current.Trial.UsedConnections == nil || *before.Current.Trial.UsedConnections != 2 ||
		before.Current.Trial.RemainingConnections == nil || *before.Current.Trial.RemainingConnections != 1 {
		t.Fatal("two sealed trial resources lost their positive control", before)
	}
	used++
	flow := scopedTransferOpened(t, learner, lease, query, clock, "trial-checkpoint-candidate-2", query.Candidates[1].Identity, originalTrial)
	for seq := int64(1); seq <= 2; seq++ {
		scopedTransferWindow(t, learner, flow, clock, seq, time.Second, 64<<10)
	}
	facts := scopedTransferNextFacts(flow, clock, 3, time.Second, 64<<10)
	facts.Kind, facts.Windows[0].Terminal = "transport_closed", true
	originalFacts, originalStream := cloneScopedTransferFacts(facts), cloneScopedTransferStream(&flow.private.stream)
	originalDeadline, key := flow.private.positiveUntil, flow.private.key
	witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	raw := func() *runtimeScopedTransferState {
		for _, stored := range store.state.RuntimeScopedTargetCache.Entries {
			if stored.Key == key {
				return stored.Transfer
			}
		}
		return nil
	}
	postPersistObserved := false
	witness.onCurrent = func() {
		if state := raw(); state != nil && runtimeTransferDecisionComparison(state.Decision, clock.Load()) != nil {
			postPersistObserved, witness.current = true, false
		}
	}
	first, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	if !postPersistObserved || err != ErrRuntimeEnhancementTargetLearning || first.Accepted != 0 || flow.TerminalSettled() ||
		!reflect.DeepEqual(originalStream, &flow.private.stream) || originalTrial.private.suspended.Load() {
		t.Fatal("temporary post-SQLite comparison fence minted ACK or irreversible trial retirement", first, err, postPersistObserved)
	}
	failedEntry := learner.private.cache.view.Load().entries[key]
	failedRead, failedReadOK := learner.Read(lease, query, clock.Load())
	if !failedReadOK || failedEntry.transfer == nil || len(failedEntry.transfer.Decision.Samples) != 5 ||
		!failedEntry.transferAuthenticated || failedEntry.trial != originalTrial || failedRead.TransferComparison != nil ||
		runtimeTransferDecisionComparison(failedEntry.transfer.Decision, clock.Load()) != nil ||
		runtimeTransferDecisionComparison(raw().Decision, clock.Load()) == nil ||
		originalTrial.Metadata() != originalMetadata || used != 3 || active != 0 || flow.private.positiveUntil != originalDeadline {
		t.Fatal("failed third terminal authenticated raw comparison, lost original five sealed resources or changed trial/account/deadline")
	}
	rawBeforeRetry := cloneScopedTransferState(raw())
	witness.onCurrent, witness.current = nil, true
	now := clock.Add(10)
	if now >= facts.ObservedAtUnixMS+500 || now >= originalDeadline || now >= originalMetadata.ValidUntilUnixMS || !flow.Current() ||
		!lease.Current() || !learner.Current() || !reflect.DeepEqual(originalFacts, witness.Facts()) {
		t.Fatal("same original third carrier lost source, facts or original retry deadline")
	}
	second, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	if err != nil || second.Accepted != 1 || !flow.TerminalSettled() || !reflect.DeepEqual(rawBeforeRetry, raw()) || used != 3 || active != 0 ||
		originalTrial.Metadata() != originalMetadata || flow.private.positiveUntil != originalDeadline {
		t.Fatal("same third carrier changed raw comparison, credit, metadata or deadline", second, err)
	}
	entry := learner.private.cache.view.Load().entries[key]
	after := scopedTransferReadForTest(t, svc, lease, clock.Load()).Transfer
	publicCurrent := after != nil && after.Current != nil
	source := publicCurrent && after.Current.SourceCurrent != nil && *after.Current.SourceCurrent
	permission := publicCurrent && after.Current.PermissionCurrent != nil && *after.Current.PermissionCurrent
	custody := publicCurrent && after.Current.ReceiptCustodyCurrent != nil && *after.Current.ReceiptCustodyCurrent
	budget := publicCurrent && after.Current.Trial != nil
	completeBudget := budget && after.Current.Trial.UsedConnections != nil && *after.Current.Trial.UsedConnections == 3 &&
		after.Current.Trial.ActiveConnections != nil && *after.Current.Trial.ActiveConnections == 0 &&
		after.Current.Trial.RemainingConnections != nil && *after.Current.Trial.RemainingConnections == 0
	comparison := after != nil && after.State == "comparison_ready" && after.ComparisonIdentitySHA256 != ""
	if !source || !permission || !custody || !completeBudget || !comparison || !entry.transferAuthenticated || entry.trial != originalTrial ||
		originalTrial.private.suspended.Load() || originalTrial.Metadata() != originalMetadata {
		t.Fatalf("same-carrier trial/comparison recovery lost original private custody: source=%t permission=%t receipt_custody=%t budget_present=%t budget_3_0_0=%t comparison_ready=%t transfer_auth=%t original_trial_pointer=%t suspended=%t observed_used=%d active=%d now=%d original_trial_until=%d original_flow_until=%d",
			source, permission, custody, budget, completeBudget, comparison, entry.transferAuthenticated, entry.trial == originalTrial,
			originalTrial.private.suspended.Load(), used, active, clock.Load(), originalMetadata.ValidUntilUnixMS, originalDeadline)
	}
	checkpoint := entry.completedPassive.checkpoint
	if checkpoint == nil || checkpoint.trial != originalTrial || len(checkpoint.transfer.Decision.Samples) != 6 {
		t.Fatal("comparison checkpoint did not seal exactly the original six terminal resources")
	}
	// Raw history may only veto the already sealed process-local capability.
	for _, name := range []string{"suspended", "comparison_epoch", "chain_retired", "baseline_evicted", "raw_trial_changed", "cohort_expired", "raw_reload"} {
		t.Run(name, func(t *testing.T) {
			retained, sealed := entry, *checkpoint
			retained.transfer = cloneScopedTransferState(entry.transfer)
			now := clock.Load()
			switch name {
			case "suspended":
				p := originalTrial.private
				trial := &RuntimeEnhancementTransferTrial{private: &runtimeScopedTransferTrial{cache: p.cache, key: p.key, lease: p.lease, metadata: p.metadata}}
				trial.private.suspended.Store(true)
				retained.trial, sealed.trial = trial, trial
			case "comparison_epoch":
				fence := &runtimeScopedComparisonWriteFence{}
				retained.comparisonFence, sealed.comparisonFence = fence, fence
				fence.withdraw()
			case "chain_retired":
				fence := &runtimeScopedTransferChainFence{}
				retained.chainFence, sealed.chainFence = fence, fence
				fence.retired.Store(1)
			case "baseline_evicted":
				retained.transfer.Decision.Samples = retained.transfer.Decision.Samples[1:]
			case "raw_trial_changed":
				retained.transfer.Decision.Trial.IdentitySHA256 = "changed_raw_trial"
			case "cohort_expired":
				now = retained.transfer.Decision.ValidUntilUnixMS
			case "raw_reload":
				view := newRuntimeEnhancementTargetLearningStore(runtimeEnhancementTargetCacheStateFromView(learner.private.cache.view.Load())).view.Load()
				retained = view.entries[key]
			}
			if recovered := intersectCompletedTransferCheckpoint(&sealed, retained, now); recovered != nil {
				t.Fatal("raw/fenced/expired state revived original checkpoint", name)
			}
		})
	}
	// Completed comparison has the original longer cohort deadline; preserving
	// its sealed facts neither changes the trial deadline nor reopens allocation.
	late := originalMetadata.ValidUntilUnixMS
	if late >= entry.transfer.Decision.ValidUntilUnixMS {
		t.Fatal("fixture lacks separate original trial/cohort deadlines")
	}
	if recovered := intersectCompletedTransferCheckpoint(checkpoint, entry, late); recovered == nil || recovered.trial != originalTrial ||
		runtimeTransferDecisionComparison(recovered.transfer.Decision, late) == nil || recovered.trial.Metadata() != originalMetadata {
		t.Fatal("original trial expiry discarded sealed comparison or changed its capability")
	}

}

// A genuine SQLite/opaque-flow regression over trusted native ports. It does
// not claim that the Android origin-limited failure used this particular path.
func TestScopedTransferQualifiedBaselineTemporaryFinalFenceSameCarrierContinuesLearning(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	if _, ok := store.runtimeHistory.(*sqliteRuntimeHistoryStore); !ok {
		t.Fatal("qualified retry regression requires the original real SQLite backend")
	}
	baseline := query.Candidates[0].Identity
	flowA := scopedTransferOpened(t, learner, lease, query, clock, "qualified-completed-A", baseline, nil)
	for seq := int64(1); seq <= 3; seq++ {
		scopedTransferWindow(t, learner, flowA, clock, seq, time.Second, 64<<10)
	}
	terminalA := scopedTransferNextFacts(flowA, clock, 4, time.Millisecond, 1)
	terminalA.Kind, terminalA.Windows[0].Terminal = "transport_closed", true
	if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{
		&enhancementLearningTestWitness{lease: lease, current: true, facts: terminalA},
	}); err != nil || result.Accepted != 1 || !flowA.TerminalSettled() {
		t.Fatal("qualified A did not acquire its original durable terminal seal", result, err)
	}
	key := flowA.private.key
	entry := func() runtimeEnhancementTargetLearningEntry {
		value, found := learner.private.cache.view.Load().entries[key]
		if !found || value.transfer == nil {
			t.Fatal("qualified same-target transfer entry is absent")
		}
		return value
	}
	count := func(value runtimeEnhancementTargetLearningEntry) int {
		return runtimeTransferBaselineSampleCount(value.transfer.Decision, value.transfer.Decision.Binding.OriginalPath, clock.Load())
	}
	completedA := entry()
	if count(completedA) != 1 || !completedA.nativeAuthenticated || !completedA.transferAuthenticated || completedA.trial != nil || completedA.completedPassive == nil {
		t.Fatalf("completed A control: samples=%d native_auth=%t transfer_auth=%t trial=%t sealed=%t",
			count(completedA), completedA.nativeAuthenticated, completedA.transferAuthenticated, completedA.trial != nil, completedA.completedPassive != nil)
	}
	flowB := scopedTransferOpened(t, learner, lease, query, clock, "qualified-retry-B", baseline, nil)
	for seq := int64(1); seq <= 2; seq++ {
		scopedTransferWindow(t, learner, flowB, clock, seq, time.Second, 64<<10)
	}
	facts := scopedTransferNextFacts(flowB, clock, 3, time.Second, 64<<10)
	facts.Kind, facts.Windows[0].Terminal = "transport_closed", true
	originalFacts := cloneScopedTransferFacts(facts)
	originalStream := cloneScopedTransferStream(&flowB.private.stream)
	originalDeadline := flowB.private.positiveUntil
	originalBinding := lease.Binding()
	witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	retained := func() (rawSamples, exactEvents int, samples []runtimeTransferSample) {
		for _, stored := range store.state.RuntimeScopedTargetCache.Entries {
			if stored.Key != key {
				continue
			}
			if stored.Transfer != nil {
				rawSamples = runtimeTransferBaselineSampleCount(stored.Transfer.Decision, stored.Transfer.Decision.Binding.OriginalPath, clock.Load())
				samples = append(samples, stored.Transfer.Decision.Samples...)
			}
			for _, record := range stored.Snapshot.Records {
				for _, event := range record.Events {
					if event.RequestID == facts.AttemptID && event.AttemptID == facts.AttemptID+":3" {
						exactEvents++
					}
				}
			}
		}
		return
	}
	postPersistObserved := false
	witness.onCurrent = func() {
		// Both the newly qualified sample and exact B:3 event first appear
		// after the original successful SQLite write, never by call counting.
		if samples, events, _ := retained(); samples == 2 && events == 1 {
			postPersistObserved = true
			witness.current = false
		}
	}
	first, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	failed := entry()
	rawFailed, eventsFailed, samplesFailed := retained()
	if !postPersistObserved || err != ErrRuntimeEnhancementTargetLearning || first.Accepted != 0 || rawFailed != 2 || eventsFailed != 1 ||
		flowB.TerminalSettled() || !flowB.Current() || !reflect.DeepEqual(originalStream, &flowB.private.stream) ||
		failed.trial != nil || failed.transferAuthenticated && count(failed) > 1 {
		t.Fatalf("failed B final fence: observed_after_SQLite=%t err=%v accepted=%d raw_samples=%d exact_events=%d live_samples=%d transfer_auth=%t trial=%t settled=%t original_cursor=%t",
			postPersistObserved, err, first.Accepted, rawFailed, eventsFailed, count(failed), failed.transferAuthenticated, failed.trial != nil,
			flowB.TerminalSettled(), reflect.DeepEqual(originalStream, &flowB.private.stream))
	}
	witness.onCurrent, witness.current = nil, true
	now := clock.Add(10)
	if now >= facts.ObservedAtUnixMS+500 || now >= originalDeadline || now >= lease.Binding().ValidUntilUnixMS ||
		!lease.Current() || !learner.Current() || !flowB.Current() || !reflect.DeepEqual(originalFacts, witness.Facts()) {
		t.Fatalf("exact B retry lost original source/deadline: now=%d terminal=%d flow_until=%d lease_until=%d lease_current=%t learner_current=%t flow_current=%t facts_same=%t",
			now, facts.ObservedAtUnixMS, originalDeadline, lease.Binding().ValidUntilUnixMS, lease.Current(), learner.Current(), flowB.Current(),
			reflect.DeepEqual(originalFacts, witness.Facts()))
	}
	second, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	retried := entry()
	rawRetried, eventsRetried, samplesRetried := retained()
	_, qualifiedB := qualifyRuntimeTransferSample(&flowB.private.stream)
	tombstoneKey := runtimeScopedFlowReplayKey{Key: key, AttemptID: facts.AttemptID}
	tombstone := learner.private.cache.flowTombstones[tombstoneKey]
	if err != nil || second.Accepted != 1 || !flowB.TerminalSettled() || !qualifiedB || rawRetried != 2 || eventsRetried != 1 ||
		!reflect.DeepEqual(samplesFailed, samplesRetried) || !reflect.DeepEqual(originalFacts, witness.Facts()) ||
		tombstone.ValidUntilUnixMS != originalDeadline || !reflect.DeepEqual(originalBinding, lease.Binding()) {
		t.Fatalf("exact B settlement changed raw credit/custody/deadline: err=%v accepted=%d settled=%t qualified=%t raw_before=%d raw_after=%d events=%d samples_same=%t original_deadline=%d tombstone_deadline=%d",
			err, second.Accepted, flowB.TerminalSettled(), qualifiedB, rawFailed, rawRetried, eventsRetried,
			reflect.DeepEqual(samplesFailed, samplesRetried), originalDeadline, tombstone.ValidUntilUnixMS)
	}
	beforeReplay := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	if replay, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness}); err != nil || replay.Accepted != 0 || replay.Ignored != 1 ||
		!reflect.DeepEqual(beforeReplay, store.state.RuntimeScopedTargetCache) || learner.private.cache.flowTombstones[tombstoneKey] != tombstone {
		t.Fatal("settled B replay duplicated raw facts, credit or original deadline", replay, err)
	}
	flowC := scopedTransferOpened(t, learner, lease, query, clock, "qualified-following-C", baseline, nil)
	for seq := int64(1); seq <= 3; seq++ {
		scopedTransferWindow(t, learner, flowC, clock, seq, time.Second, 64<<10)
	}
	final := entry()
	_, qualifiedC := qualifyRuntimeTransferSample(&flowC.private.stream)
	if count(retried) != 2 || !retried.transferAuthenticated || count(final) != 3 || !final.transferAuthenticated || final.trial == nil ||
		!qualifiedC || clock.Load() >= originalDeadline || clock.Load() >= originalBinding.ValidUntilUnixMS || !lease.Current() || !learner.Current() {
		t.Fatalf("qualified baseline learning did not recover after exact same-carrier retry: failed_live_samples=%d failed_transfer_auth=%t retry_live_samples=%d retry_transfer_auth=%t retry_raw_samples=%d retry_qualified=%t following_live_samples=%d following_transfer_auth=%t following_trial=%t following_qualified=%t lease_current=%t learner_current=%t now=%d original_flow_until=%d original_lease_until=%d",
			count(failed), failed.transferAuthenticated, count(retried), retried.transferAuthenticated, rawRetried, qualifiedB,
			count(final), final.transferAuthenticated, final.trial != nil, qualifiedC, lease.Current(), learner.Current(), clock.Load(), originalDeadline, originalBinding.ValidUntilUnixMS)
	}
}

func TestScopedTransferQualifiedCompletedCheckpointExcludesConcurrentQualifiedRunningSample(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	a := scopedTransferOpened(t, learner, lease, query, clock, "qualified-sealed-A", query.Candidates[0].Identity, nil)
	for seq := int64(1); seq <= 3; seq++ {
		scopedTransferWindow(t, learner, a, clock, seq, time.Second, 64<<10)
	}
	c := scopedTransferOpened(t, learner, lease, query, clock, "qualified-running-C", query.Candidates[0].Identity, nil)
	for seq := int64(1); seq <= 3; seq++ {
		scopedTransferWindow(t, learner, c, clock, seq, time.Second, 64<<10)
	}
	// A ends after all three C windows. C is already a qualified sample,
	// but its still-running custody must not be sealed by A's terminal.
	terminal := scopedTransferNextFacts(a, clock, 4, 4*time.Second, 1024)
	terminal.Kind, terminal.Windows[0].Terminal = "transport_closed", true
	if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{
		&enhancementLearningTestWitness{lease: lease, current: true, facts: terminal},
	}); err != nil || result.Accepted != 1 || !a.TerminalSettled() || !c.Current() {
		t.Fatal("qualified A did not finish beside qualified running C", result, err)
	}
	key := a.private.key
	prior := learner.private.cache.view.Load().entries[key]
	if prior.transfer == nil || len(prior.transfer.Decision.Samples) != 2 || prior.completedPassive == nil ||
		prior.completedPassive.checkpoint == nil || len(prior.completedPassive.checkpoint.transfer.Decision.Samples) != 1 {
		t.Fatal("terminal checkpoint included another qualified running flow")
	}
	facts := scopedTransferNextFacts(c, clock, 4, time.Second, 1024)
	before := cloneScopedTransferStream(&c.private.stream)
	witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	postPersist := false
	witness.onCurrent = func() {
		for _, entry := range store.state.RuntimeScopedTargetCache.Entries {
			if entry.Key != key {
				continue
			}
			for _, record := range entry.Snapshot.Records {
				for _, event := range record.Events {
					if event.AttemptID == "qualified-running-C:4" && event.ObservedAtUnixMS == facts.ObservedAtUnixMS {
						postPersist, witness.current = true, false
					}
				}
			}
		}
	}
	result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	after := learner.private.cache.view.Load().entries[key]
	want := transferStreamSHA256(a.private.stream.Admission.Key)
	if !postPersist || err != ErrRuntimeEnhancementTargetLearning || result.Accepted != 0 ||
		!reflect.DeepEqual(before, &c.private.stream) || c.TerminalSettled() || !lease.Current() || !learner.Current() ||
		!after.transferAuthenticated || after.transfer == nil || len(after.transfer.Decision.Samples) != 1 ||
		after.transfer.Decision.Samples[0].StreamSHA256 != want || after.trial != nil ||
		after.transfer.Decision.ValidUntilUnixMS != prior.transfer.Decision.ValidUntilUnixMS {
		t.Fatal("failed running C revived raw credit, lost sealed A or changed allowance/expiry", result, err)
	}
}

// The live third baseline may have issued a trial before its socket closes.
// Another terminal cannot seal that still-running flow or its trial dependency.
func TestScopedTransferCheckpointRequiresSealedTrialBaselineDependencies(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	open := func(id string) *RuntimeEnhancementTargetFlow {
		flow := scopedTransferOpened(t, learner, lease, query, clock, id, query.Candidates[0].Identity, nil)
		for seq := int64(1); seq <= 3; seq++ {
			scopedTransferWindow(t, learner, flow, clock, seq, time.Second, 64<<10)
		}
		return flow
	}
	close := func(flow *RuntimeEnhancementTargetFlow, elapsed time.Duration) {
		facts := scopedTransferNextFacts(flow, clock, 4, elapsed, 1024)
		facts.Kind, facts.Windows[0].Terminal = "transport_closed", true
		scopedTransferSettleOriginalTerminalForTest(t, learner, flow, &enhancementLearningTestWitness{lease: lease, current: true, facts: facts})
	}
	a := open("checkpoint-dependency-A")
	close(a, time.Millisecond)
	b := open("checkpoint-dependency-B")
	c := open("checkpoint-dependency-C")
	close(b, 4*time.Second)
	entry := learner.private.cache.view.Load().entries[a.private.key]
	if entry.trial == nil || entry.completedPassive == nil || entry.completedPassive.checkpoint == nil {
		t.Fatal("fixture failed to issue live trial beside running third baseline")
	}
	originalTrial := entry.trial
	checkpoint := entry.completedPassive.checkpoint
	if checkpoint.trial != nil || checkpoint.transfer.Decision.Trial != nil || checkpoint.transfer.OpaqueIdentitySHA256 != "" ||
		len(checkpoint.transfer.Decision.Samples) != 2 || checkpoint.pending == nil || checkpoint.pending.trial != originalTrial || !checkpoint.trialIssued || !c.Current() {
		t.Fatal("another terminal sealed running third baseline or its trial")
	}
	facts := scopedTransferNextFacts(c, clock, 4, time.Second, 1024)
	facts.Kind, facts.Windows[0].Terminal = "transport_closed", true
	originalMetadata, originalDeadline := originalTrial.Metadata(), c.private.positiveUntil
	witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	postPersist := false
	witness.onCurrent = func() {
		for _, raw := range store.state.RuntimeScopedTargetCache.Entries {
			if raw.Key != a.private.key {
				continue
			}
			for _, record := range raw.Snapshot.Records {
				for _, event := range record.Events {
					if event.AttemptID == facts.AttemptID+":4" && event.ObservedAtUnixMS == facts.ObservedAtUnixMS {
						postPersist, witness.current = true, false
					}
				}
			}
		}
	}
	first, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	failed := learner.private.cache.view.Load().entries[a.private.key]
	if !postPersist || err != ErrRuntimeEnhancementTargetLearning || first.Accepted != 0 || c.TerminalSettled() ||
		!failed.transferAuthenticated || len(failed.transfer.Decision.Samples) != 2 || failed.trial != nil || failed.transfer.Decision.Trial != nil ||
		failed.completedPassive.checkpoint.pending == nil || failed.completedPassive.checkpoint.pending.trial != originalTrial ||
		originalTrial.Metadata() != originalMetadata || originalTrial.private.suspended.Load() {
		t.Fatal("failed original C terminal lost sealed A/B or published/reissued pending trial", first, err)
	}
	// Even a qualified different carrier cannot substitute for original C.
	pendingSample := failed.completedPassive.checkpoint.pending.transfer.Decision.Samples[2]
	pendingSample.StreamSHA256 = "different-carrier"
	terminalStream := cloneScopedTransferStream(&c.private.stream)
	terminalStream.Progress.Terminal = true
	if substituted, ok := resumeCompletedPendingTrial(failed, c.private, terminalStream, pendingSample, clock.Load()); ok || substituted.trial != nil {
		t.Fatal("different resource substituted for original pending trial dependency")
	}
	for _, invalid := range []string{"expired", "suspended"} {
		t.Run("pending_"+invalid, func(t *testing.T) {
			old := failed.completedPassive.checkpoint
			checkpoint, pending := *old, *old.pending
			checkpoint.pending = &pending
			now := clock.Load()
			if invalid == "expired" {
				now = originalMetadata.ValidUntilUnixMS
			} else {
				p := pending.trial.private
				pending.trial = &RuntimeEnhancementTransferTrial{private: &runtimeScopedTransferTrial{cache: p.cache, key: p.key, lease: p.lease, metadata: p.metadata}}
				pending.trial.private.suspended.Store(true)
			}
			vetoed := intersectCompletedTransferCheckpoint(&checkpoint, failed, now)
			if vetoed == nil || vetoed.pending != nil || !vetoed.trialIssued || len(vetoed.transfer.Decision.Samples) != 2 {
				t.Fatal("invalid pending capability survived or discarded sealed baseline", invalid)
			}
			blocked, passive := failed, *failed.completedPassive
			passive.checkpoint = vetoed
			blocked.completedPassive = &passive
			if retried := learner.private.issueScopedTransferTrial(blocked, lease, now, 0); retried.trial != nil || retried.transfer.Decision.Trial != nil {
				t.Fatal("invalid/spent original pending trial was reissued", invalid)
			}
		})
	}
	witness.onCurrent, witness.current = nil, true
	clock.Add(10)
	if second, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness}); err != nil || second.Accepted != 1 || !c.TerminalSettled() ||
		originalTrial.Metadata() != originalMetadata || c.private.positiveUntil != originalDeadline {
		t.Fatal("same original C terminal did not recover within original custody/deadline", second, err)
	}
	entry = learner.private.cache.view.Load().entries[a.private.key]
	checkpoint = entry.completedPassive.checkpoint
	if checkpoint == nil || checkpoint.trial != originalTrial || len(checkpoint.transfer.Decision.Samples) != 3 ||
		intersectCompletedTransferCheckpoint(checkpoint, entry, clock.Load()) == nil {
		t.Fatal("exact third terminal failed to seal original trial dependencies")
	}
}

// First qualification at the terminal creates only a RAM-staged capability
// before its final fence. Retry must publish that same pointer, never reissue.
func TestScopedTransferTerminalFirstTrialPendingKeepsOriginalCapability(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	var third *RuntimeEnhancementTargetFlow
	var terminal RuntimeEnhancementTargetOutcome
	for i := 0; i < 3; i++ {
		flow := scopedTransferOpened(t, learner, lease, query, clock, fmt.Sprintf("terminal-first-%d", i), query.Candidates[0].Identity, nil)
		for seq := int64(1); seq <= 2; seq++ {
			scopedTransferWindow(t, learner, flow, clock, seq, time.Second, 64<<10)
		}
		facts := scopedTransferNextFacts(flow, clock, 3, time.Second, 64<<10)
		facts.Kind, facts.Windows[0].Terminal = "transport_closed", true
		if i == 2 {
			third, terminal = flow, facts
			break
		}
		if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}); err != nil || result.Accepted != 1 {
			t.Fatal("original A/B did not seal", result, err)
		}
	}
	key := third.private.key
	if prior := learner.private.cache.view.Load().entries[key]; prior.trial != nil || len(prior.completedPassive.checkpoint.transfer.Decision.Samples) != 2 {
		t.Fatal("trial existed before C terminal")
	}
	witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: terminal}
	postPersist := false
	witness.onCurrent = func() {
		for _, raw := range store.state.RuntimeScopedTargetCache.Entries {
			if raw.Key == key && raw.Transfer != nil && raw.Transfer.Decision.Trial != nil {
				postPersist, witness.current = true, false
			}
		}
	}
	first, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	failed := learner.private.cache.view.Load().entries[key]
	if !postPersist || err != ErrRuntimeEnhancementTargetLearning || first.Accepted != 0 || third.TerminalSettled() || failed.trial != nil ||
		!failed.transferAuthenticated || len(failed.transfer.Decision.Samples) != 2 || failed.completedPassive.checkpoint.pending == nil {
		t.Fatal("failed staged first trial lost A/B or published capability", first, err)
	}
	original := failed.completedPassive.checkpoint.pending.trial
	metadata, deadline := original.Metadata(), third.private.positiveUntil
	witness.onCurrent, witness.current = nil, true
	clock.Add(10)
	if second, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness}); err != nil || second.Accepted != 1 || !third.TerminalSettled() {
		t.Fatal("same C terminal did not settle original pending capability", second, err)
	}
	after := learner.private.cache.view.Load().entries[key]
	if after.trial != original || after.trial.Metadata() != metadata || third.private.positiveUntil != deadline || !after.transferAuthenticated || len(after.transfer.Decision.Samples) != 3 {
		t.Fatal("first terminal retry reissued original capability or changed sample/deadline")
	}
}

func TestScopedTransferDurableTerminalReclaimsMoreThanLiveCapWithoutWaitingForTTL(t *testing.T) {
	_, learner, lease, query, _, clock := enhancementLearningFixture(t)
	cache := learner.private.cache
	live := scopedTransferOpened(t, learner, lease, query, clock, "old-live-through-floor", query.Candidates[0].Identity, nil)
	var first *RuntimeEnhancementTargetFlow
	for i := 0; i < maxRuntimeTargetTransferStreams+17; i++ {
		flow := scopedTransferOpened(t, learner, lease, query, clock, fmt.Sprintf("real-terminal-%04d", i), query.Candidates[0].Identity, nil)
		if first == nil {
			first = flow
		}
		facts := scopedTerminalFacts(flow, time.Millisecond)
		clock.Store(facts.ObservedAtUnixMS)
		witness := &enhancementLearningTestWitness{lease: lease, facts: facts, current: true}
		result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
		if err != nil || result.Accepted != 1 || !flow.TerminalSettled() || flow.Current() || len(cache.flows) != 1 || !live.Current() || live.TerminalSettled() ||
			len(cache.flowTombstones) > maxRuntimeTargetTransferStreams {
			t.Fatalf("terminal %d did not durably release exact opaque slot: %+v %v flows=%d tombstones=%d", i, result, err, len(cache.flows), len(cache.flowTombstones))
		}
		before := runtimeEnhancementTargetCacheStateFromView(cache.view.Load())
		if repeat, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness}); err != nil || repeat.Accepted != 0 || repeat.Ignored != 1 ||
			!reflect.DeepEqual(before, runtimeEnhancementTargetCacheStateFromView(cache.view.Load())) {
			t.Fatal("terminal replay changed raw evidence or recovered custody", repeat, err)
		}
		if _, err := learner.AdmitEstablishedFlow(flow.private.native); err == nil {
			t.Fatal("released flow's original admission minted a second handle")
		}
	}
	if clock.Load() >= lease.Binding().ValidUntilUnixMS || cache.flowAdmissionFloor < first.private.facts.StartedUnixNS ||
		len(cache.flowTombstones) == 0 || len(cache.view.Load().entries) != 1 {
		t.Fatal("test used natural expiry or lost bounded raw target history")
	}
	if _, err := learner.AdmitEstablishedFlow(first.private.native); err == nil {
		t.Fatal("bounded tombstone eviction revived an old native admission")
	}
	// The anti-replay floor only prevents new admission of old facts. A real
	// older live stream keeps its original custody and pending window cursor.
	elapsed := time.Duration(clock.Load()-live.private.facts.ObservedAtUnixMS+1) * time.Millisecond
	scopedTransferWindow(t, learner, live, clock, 1, elapsed, 1)
	if !live.Current() || len(cache.flows) != 1 || live.private.facts.StartedUnixNS > cache.flowAdmissionFloor {
		t.Fatal("bounded replay floor retired an already admitted old live stream")
	}
}

func TestScopedTransferDurableTerminalTombstoneKeepsOriginalDeadlineAndLiveHandle(t *testing.T) {
	_, learner, lease, query, _, clock := enhancementLearningFixture(t)
	live := scopedTransferOpened(t, learner, lease, query, clock, "still-live", query.Candidates[0].Identity, nil)
	closed := scopedTransferOpened(t, learner, lease, query, clock, "terminal-original-deadline", query.Candidates[0].Identity, nil)
	deadline := closed.private.positiveUntil
	facts := scopedTerminalFacts(closed, time.Millisecond)
	clock.Store(facts.ObservedAtUnixMS)
	if result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}); err != nil || result.Accepted != 1 {
		t.Fatal(result, err)
	}
	key := runtimeScopedFlowReplayKey{Key: closed.private.key, AttemptID: closed.private.facts.AttemptID}
	tombstone := learner.private.cache.flowTombstones[key]
	if tombstone.ValidUntilUnixMS != deadline || tombstone.StartedUnixNS != closed.private.facts.StartedUnixNS || !live.Current() ||
		len(learner.private.cache.flows) != 1 {
		t.Fatal("terminal release renewed a deadline or retired another live flow", tombstone)
	}
	scopedTransferWindow(t, learner, live, clock, 1, 30*time.Millisecond, 1)
	if !live.Current() || learner.private.cache.flowTombstones[key] != tombstone {
		t.Fatal("unrelated progress changed replay deadline or live custody")
	}
}

func TestScopedTransferTerminalFailedSQLiteCommitPreservesSameFactsForRetry(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	flow := scopedTransferOpened(t, learner, lease, query, clock, "terminal-write-retry", query.Candidates[0].Identity, nil)
	facts := scopedTerminalFacts(flow, time.Millisecond)
	clock.Store(facts.ObservedAtUnixMS)
	witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	before, progress := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache), flow.private.stream.Progress
	db := store.runtimeHistory.(*sqliteRuntimeHistoryStore).db
	if _, err := db.Exec("CREATE TRIGGER fail_scoped_terminal BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'terminal write failed'); END"); err != nil {
		t.Fatal(err)
	}
	result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	if err == nil || result.Accepted != 0 || flow.TerminalSettled() || !flow.Current() || len(learner.private.cache.flows) != 1 ||
		len(learner.private.cache.flowTombstones) != 0 || flow.private.stream.Progress != progress || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) {
		t.Fatal("failed terminal commit lost original pending facts or falsely freed custody", result, err)
	}
	if _, err := db.Exec("DROP TRIGGER fail_scoped_terminal"); err != nil {
		t.Fatal(err)
	}
	result, err = learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	if err != nil || result.Accepted != 1 || !flow.TerminalSettled() || len(learner.private.cache.flows) != 0 || len(learner.private.cache.flowTombstones) != 1 {
		t.Fatal("same original native terminal facts could not commit then release", result, err)
	}
}

// Core trusted-port/real SQLite regression, not actual Native Close+500ms or
// phone-cause proof. The original opaque flow/carrier is never replaced.
func TestScopedTransferTerminalPostPersistTemporaryFenceRetriesSameCarrier(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	if _, ok := store.runtimeHistory.(*sqliteRuntimeHistoryStore); !ok {
		t.Fatal("regression must use the existing real SQLite backend")
	}
	flow := scopedTransferOpened(t, learner, lease, query, clock, "terminal-postpersist-temporary", query.Candidates[0].Identity, nil)
	facts := scopedTerminalFacts(flow, time.Millisecond)
	clock.Store(facts.ObservedAtUnixMS)
	originalFacts := cloneScopedTransferFacts(facts)
	originalStream := cloneScopedTransferStream(&flow.private.stream)
	originalDeadline := max(flow.private.positiveUntil, scopedFlowTrialDeadline(flow))
	originalTrial := flow.private.trial
	key := flow.private.key
	tombstoneKey := runtimeScopedFlowReplayKey{Key: key, AttemptID: flow.private.facts.AttemptID}
	witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	retained := func() (events, adoptions int) {
		if store.state.RuntimeScopedTargetCache == nil {
			return
		}
		for _, entry := range store.state.RuntimeScopedTargetCache.Entries {
			if entry.Key != key {
				continue
			}
			for _, record := range entry.Snapshot.Records {
				for _, event := range record.Events {
					if event.RequestID == facts.AttemptID && event.AttemptID == facts.AttemptID+":1" {
						events++
					}
				}
			}
			for _, adoption := range entry.Adoptions {
				if adoption.AttemptID == facts.AttemptID && adoption.Stage == "transport_closed" {
					adoptions++
				}
			}
		}
		return
	}
	postPersistObserved := false
	witness.onCurrent = func() {
		// This unique terminal event can be observed by original Current
		// only after the original successful SQLite persistence returns.
		// The existing Core flow fixture has no selection facts; it correctly
		// cannot create an adoption. Do not fabricate those facts for this test.
		if events, adoptions := retained(); events == 1 && adoptions == 0 {
			postPersistObserved = true
			witness.current = false
		}
	}
	first, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	entry, found := learner.private.cache.view.Load().entries[key]
	events, adoptions := retained()
	if !postPersistObserved || err != ErrRuntimeEnhancementTargetLearning || first.Accepted != 0 || events != 1 || adoptions != 0 ||
		!found || entry.nativeAuthenticated || store.durabilityUncertain || flow.TerminalSettled() || !flow.Current() ||
		!reflect.DeepEqual(originalStream, &flow.private.stream) || len(learner.private.cache.flows) != 1 || len(learner.private.cache.flowTombstones) != 0 {
		t.Fatal("post-persist unknown lost exact pending terminal or minted authority/ACK", first, err, events, adoptions)
	}
	rawBeforeRetry := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	witness.onCurrent, witness.current = nil, true
	now := clock.Add(10)
	if now >= facts.ObservedAtUnixMS+500 || now >= originalDeadline || now >= lease.Binding().ValidUntilUnixMS || !flow.Current() || !reflect.DeepEqual(originalFacts, witness.Facts()) {
		t.Fatal("same-carrier retry is outside original Core/source/deadline or changed facts")
	}
	second, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	entry, found = learner.private.cache.view.Load().entries[key]
	events, adoptions = retained()
	tombstone, hasTombstone := learner.private.cache.flowTombstones[tombstoneKey]
	if err != nil || second.Accepted != 1 || events != 1 || adoptions != 0 || !found || !entry.nativeAuthenticated || !flow.TerminalSettled() ||
		!flow.private.stream.Progress.Terminal || len(learner.private.cache.flows) != 0 || !hasTombstone ||
		tombstone.ValidUntilUnixMS != originalDeadline || tombstone.StartedUnixNS != flow.private.facts.StartedUnixNS || flow.private.trial != originalTrial ||
		!reflect.DeepEqual(originalFacts, witness.Facts()) {
		t.Fatal("same original terminal did not reauthenticate/settle exactly once", second, err, events, adoptions)
	}
	reloaded, err := store.coreState.Load()
	if err != nil || len(reloaded.state.RuntimeScopedTargetCache.Entries) != len(rawBeforeRetry.Entries) {
		t.Fatal("durable terminal projection changed", err)
	}
	for i, before := range rawBeforeRetry.Entries {
		if before.Key != key {
			continue
		}
		if !reflect.DeepEqual(before.Snapshot.Records, entry.recordedEvidence().Records) ||
			!reflect.DeepEqual(before.Snapshot.Records, reloaded.state.RuntimeScopedTargetCache.Entries[i].Snapshot.Records) ||
			!reflect.DeepEqual(before.Adoptions, entry.adoptions) ||
			!reflect.DeepEqual(before.Transfer, entry.transfer) {
			t.Fatal("retry changed exact raw samples/windows/adoption/expiry or refilled trial state")
		}
	}
	live := 0
	for _, row := range entry.snapshot.Records {
		for _, event := range row.Events {
			if event.RequestID != facts.AttemptID || event.AttemptID != facts.AttemptID+":1" {
				t.Fatal("retry promoted an unwitnessed event")
			}
			live++
		}
	}
	if live != 1 {
		t.Fatal("retry did not authenticate the one exact terminal", live)
	}
	settledStream := cloneScopedTransferStream(&flow.private.stream)
	if repeat, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness}); err != nil || repeat.Accepted != 0 || repeat.Ignored != 1 ||
		!reflect.DeepEqual(settledStream, &flow.private.stream) || learner.private.cache.flowTombstones[tombstoneKey] != tombstone {
		t.Fatal("settled terminal replay advanced cursor or renewed tombstone", repeat, err)
	}
	t.Log("Core trusted-port same terminal: successful SQLite raw write -> temporary final fence false -> exact same carrier retry within unchanged clocks/deadlines -> authenticated durable ACK; not Native/phone proof")
}

func TestScopedTransferTerminalFinalSourceLossCannotReleaseOrReviveOldCustody(t *testing.T) {
	_, learner, lease, query, reader, clock := enhancementLearningFixture(t)
	flow := scopedTransferOpened(t, learner, lease, query, clock, "terminal-final-source", query.Candidates[0].Identity, nil)
	facts := scopedTerminalFacts(flow, time.Millisecond)
	clock.Store(facts.ObservedAtUnixMS)
	witness := &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}
	calls := 0
	witness.onCurrent = func() {
		calls++
		if calls == 4 {
			witness.current = false
		}
	}
	result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	if err == nil || result.Accepted != 0 || flow.TerminalSettled() || len(learner.private.cache.flows) != 1 || len(learner.private.cache.flowTombstones) != 0 || flow.private.stream.Progress.Terminal {
		t.Fatal("lost final native fence freed an unacknowledged terminal flow", result, err, calls)
	}
	reader.sourceErr = ErrRuntimeCatalogSource
	if flow.Current() {
		t.Fatal("changed actual source retained flow observation custody")
	}
	reader.sourceErr, witness.current, witness.onCurrent = nil, true, nil
	if flow.Current() || flow.TerminalSettled() {
		t.Fatal("native source A-B-A restored already retired observation authority")
	}
	if retry, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness}); err == nil && retry.Accepted != 0 {
		t.Fatal("source ABA accepted old pending terminal facts", retry)
	}
}

func TestScopedTransferTerminalSettledIsOnlyDurableAckNotCurrentOrSerializedAuthority(t *testing.T) {
	var absent *RuntimeEnhancementTargetFlow
	if absent.TerminalSettled() || (&RuntimeEnhancementTargetFlow{}).TerminalSettled() {
		t.Fatal("nil or fabricated flow claimed an acknowledgment")
	}
	for _, reason := range []string{"nonterminal_progress", "source_loss", "expiry", "clear", "cancelled_terminal", "durable_terminal"} {
		t.Run(reason, func(t *testing.T) {
			svc, learner, lease, query, reader, clock := enhancementLearningFixture(t)
			flow := scopedTransferOpened(t, learner, lease, query, clock, "ack-getter-"+reason, query.Candidates[0].Identity, nil)
			if flow.TerminalSettled() {
				t.Fatal("native admission alone claimed terminal acknowledgment")
			}
			switch reason {
			case "nonterminal_progress":
				scopedTransferWindow(t, learner, flow, clock, 1, time.Millisecond, 1)
			case "source_loss":
				reader.sourceErr = ErrRuntimeCatalogSource
				if flow.Current() {
					t.Fatal("source loss remained current")
				}
			case "expiry":
				clock.Store(flow.private.positiveUntil)
				if flow.Current() {
					t.Fatal("expiry remained current")
				}
			case "clear":
				if _, err := svc.ClearRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{
					ProfileID: lease.Binding().ProfileID, Target: &query.Target.Identity, NowUnixMS: clock.Add(1)}); err != nil {
					t.Fatal(err)
				}
				if flow.Current() {
					t.Fatal("cleared target observation remained current")
				}
			case "cancelled_terminal", "durable_terminal":
				facts := scopedTerminalFacts(flow, time.Millisecond)
				clock.Store(facts.ObservedAtUnixMS)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if reason == "cancelled_terminal" {
					cancel()
				}
				result, err := learner.Ingest(ctx, []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: facts}})
				if reason == "durable_terminal" && (err != nil || result.Accepted != 1) {
					t.Fatal(result, err)
				}
				if reason == "cancelled_terminal" && (err == nil || result.Accepted != 0) {
					t.Fatal("cancelled fact was acknowledged", result, err)
				}
			}
			before, view, calls := svc.stateStore().versionLocked(), learner.private.cache.view.Load(), reader.sourceCalls.Load()
			metadata, nativeClock := lease.Binding(), clock.Load()
			for i := 0; i < 10; i++ {
				if flow.TerminalSettled() != (reason == "durable_terminal") {
					t.Fatal("current/failed/expired/raw fact conflated with successful durable ACK", reason)
				}
			}
			if before != svc.stateStore().versionLocked() || view != learner.private.cache.view.Load() || reader.sourceCalls.Load() != calls ||
				!reflect.DeepEqual(metadata, lease.Binding()) || clock.Load() != nativeClock {
				t.Fatal("pure acknowledgment getter performed source checks, writes or deadline changes")
			}
			if _, err := json.Marshal(flow); err == nil {
				t.Fatal("acknowledged flow became JSON authority")
			}
			var forged RuntimeEnhancementTargetFlow
			if err := json.Unmarshal([]byte(`{"terminal_settled":true}`), &forged); err == nil || forged.TerminalSettled() || forged.Current() {
				t.Fatal("serialized acknowledgment flag minted opaque flow authority")
			}
		})
	}
}
