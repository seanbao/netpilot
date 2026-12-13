package appservice

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Preserve the TARGET capture facet while adding the independent Native
// budget read port. Neither the read nor its counters create a trial actor.
type currentScenarioFairReader struct {
	*scopedTransferCurrentTestReader
	RuntimeEnhancementTargetCaptureReader
}

// Transfer-lane adoption belongs to the authenticated data ledger, NOT the
// ordinary sticky-prior store. Production AdoptSelection correctly rejects
// comparison/trial lanes; this fixture must never loosen that guard.
func currentScenarioFairAdopt(t *testing.T, f *currentManualFixture, rank routing.ScopedNativeRankResult, ticket *RuntimeEnhancementTargetSelectionTicket) {
	t.Helper()
	if ticket == nil || !ticket.Current() || len(rank.OrderedCandidateIdentities) == 0 {
		t.Fatal("current actual comparison selection ticket unavailable")
	}
	health := ticket.Health()
	if health.TransferComparison == nil || !validConfigurationRevision(health.ComparisonIdentitySHA256) ||
		health.TransferComparison.ValidUntilUnixMS <= f.clock.Load() {
		t.Fatal("transfer lane lacks original current comparison", health)
	}
	candidate := rank.OrderedCandidateIdentities[0]
	chain := f.chains[candidate]
	if chain == nil || !chain.NativeCurrent() {
		t.Fatal("actual selected actor/chain unavailable", candidate)
	}
	priorCount := len(f.learner.private.selectionStore().priors)
	now := f.clock.Add(1)
	id := fmt.Sprintf("scenario-fair-transfer-adopt:%d", now)
	native := &scopedTransferTestAdmission{lease: f.lease, live: true, facts: RuntimeEnhancementTargetOutcome{
		Query: f.query, CandidateIdentity: candidate, AttemptID: id, Kind: "transport_opened", StartedAtUnixMS: now, ObservedAtUnixMS: now,
		StartedUnixNS: now * 1_000_000, ObservedUnixNS: now * 1_000_000, AdapterChain: chain.Metadata().AdapterChain,
		RequestedAddress: "203.0.113.20", NativeChain: chain,
		Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: string(rank.Plan.ReasonCode), ActualAttemptLane: "rank_selected",
			SelectedCandidateIdentity: candidate, ComparisonIdentitySHA256: health.ComparisonIdentitySHA256}}}
	flow, err := f.learner.AdmitEstablishedFlow(native)
	if err != nil || flow == nil || !flow.Current() || !ticket.Current() {
		t.Fatal("actual comparison lane opaque flow admission", err)
	}
	// One tiny real opaque progress window records actual two-way bytes, never
	// enough to qualify a new transfer sample or claim TCP/TLS/HTTP success.
	scopedTransferWindow(t, f.learner, flow, f.clock, 1, 25*time.Millisecond, 25)
	read, err := f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{
		ProfileID: f.profile, Target: &f.query.Target.Identity, NowUnixMS: f.clock.Load()})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range read.Entries {
		if entry.RecordID != f.lease.Binding().RecordID || entry.Transfer == nil {
			continue
		}
		for _, adoption := range entry.Transfer.Adoptions {
			found = found || adoption.AttemptID == id && adoption.Stage == "transport_progress" && adoption.CandidateIdentity == candidate &&
				adoption.Selection.ActualAttemptLane == "rank_selected" && adoption.Selection.RankBasis == string(rank.Plan.ReasonCode) &&
				adoption.Selection.SelectedCandidateIdentity == candidate && adoption.Selection.ComparisonIdentitySHA256 == health.ComparisonIdentitySHA256 &&
				adoption.UploadBytes > 0 && adoption.DownloadBytes > 0
		}
	}
	if !found || priorCount != len(f.learner.private.selectionStore().priors) {
		t.Fatal("actual transfer adoption missing or ordinary sticky prior was created")
	}
}

type currentScenarioFairBudget struct {
	trial                   *RuntimeEnhancementTransferTrial
	used, active, remaining uint32
	retired                 bool
}

// This is a trusted-port Core/SQLite fixture, NOT real Native socket/quota
// evidence. Original JSON metrics remain stored data; their exact rates are
// separately carried by genuine opaque Core established-flow windows below.
func currentScenarioFairRounds(t *testing.T, f *currentManualFixture, samples []model.MetricSample) {
	t.Helper()
	old := f.lease.Binding()
	store := f.svc.stateStore()
	targetReader, ok := store.runtimeCatalogAccepted.Reader.(RuntimeEnhancementTargetCaptureReader)
	if !ok {
		t.Fatal("original TARGET source reader unavailable")
	}
	budgets := map[string]*currentScenarioFairBudget{}
	current := &scopedTransferCurrentTestReader{enhancementExecutionTestReader: f.reader, clock: f.clock.Load}
	reader := &currentScenarioFairReader{scopedTransferCurrentTestReader: current, RuntimeEnhancementTargetCaptureReader: targetReader}
	current.read = func(_ context.Context, request RuntimeEnhancementTargetTransferCurrentRequest) (RuntimeEnhancementTargetTransferCurrentObservation, error) {
		if request.ProfileID != old.ProfileID || request.RecordID != old.RecordID || request.RecordSHA256 != old.RecordSHA256 ||
			request.ScopeSHA256 != old.ScopeSHA256 || request.CatalogIdentitySHA256 != old.CatalogIdentitySHA256 ||
			request.Publication != old.Publication || request.Target != f.query.Target.Identity || request.RuleSpace != f.query.RuleSpace ||
			request.RuleFingerprint != f.query.RuleFingerprint || request.BindingOrdinal != f.query.BindingOrdinal ||
			request.DNSContextID != f.query.DNSContextID || request.NetworkContextID != f.learner.private.network.OpaqueID {
			t.Fatal("budget read escaped original confirmed source/target", request)
		}
		yes := true
		result := RuntimeEnhancementTargetTransferCurrentObservation{SourceCurrent: &yes, ObservedAtUnixMS: f.clock.Load()}
		budget := budgets[request.TrialIdentitySHA256]
		if budget == nil {
			return result, nil // Unknown is not exhausted zero and cannot advance.
		}
		if request.Trial != budget.trial || request.TrialIdentitySHA256 != budget.trial.Metadata().IdentitySHA256 {
			t.Fatal("budget did not join the actual original Core-issued pointer", request)
		}
		result.Trial = &RuntimeEnhancementTrialBudgetObservation{IdentitySHA256: request.TrialIdentitySHA256, ObservedAtUnixMS: f.clock.Load(),
			UsedConnections: &budget.used, ActiveConnections: &budget.active, RemainingConnections: &budget.remaining, Retired: &budget.retired}
		return result, nil
	}
	config := runtimeConfigForMutationTest(t, f.svc, f.profile)
	if _, err := f.svc.AdmitRuntimeRouteCatalog(t.Context(), RuntimeCatalogAdmissionRequest{ProfileID: f.profile,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: old.Publication.OwnerEpoch, ExpectedArtifactSHA256: old.Publication.ArtifactSHA256, NowUnixMS: f.clock.Load()}, reader); err != nil {
		t.Fatal("public richer source admission before scoped transfer data", err)
	}
	collection := enhancementCollectionPrepare(t, f.svc, f.profile, func() time.Time { return time.UnixMilli(f.clock.Load()) })
	learner, err := f.svc.PrepareRuntimeEnhancementTargetLearning(t.Context(), collection)
	if err != nil || len(collection.Leases()) != 1 {
		t.Fatal("ordinary opaque source re-acquisition", err)
	}
	lease := collection.Leases()[0]
	if binding := lease.Binding(); binding.RecordID != old.RecordID || binding.RecordSHA256 != old.RecordSHA256 ||
		binding.ScopeSHA256 != old.ScopeSHA256 || binding.ValidUntilUnixMS != old.ValidUntilUnixMS {
		t.Fatal("fixture changed consent/scope or extended original source deadline", binding)
	}
	f.lease, f.learner, f.admission.lease = lease, learner, lease
	rates := map[string]int64{}
	for _, sample := range samples {
		if !sample.Success || sample.ThroughputBPS <= 0 {
			t.Fatal("bandwidth fixture requires exact successful JSON transport rates", sample)
		}
		found := false
		for i, path := range f.paths {
			if path == sample.Path {
				rates[f.query.Candidates[i].Identity], found = sample.ThroughputBPS, true
			}
		}
		if !found {
			t.Fatal("JSON rate outside actually reviewed candidate roles", sample.Path)
		}
	}
	baseline := f.query.OriginalCandidateIdentity
	scopedChainThreeForTest(t, learner, lease, f.query, f.clock, "scenario-fair-original-", baseline, nil, f.chains[baseline], 64<<10)
	entry := func() runtimeEnhancementTargetLearningEntry {
		key, valid := learner.private.key(lease, f.query, f.clock.Load())
		if !valid {
			t.Fatal("original source expired; fixture must not extend it")
		}
		return learner.private.cache.view.Load().entries[key]
	}
	tried := map[string]bool{}
	explorationUntil := entry().transfer.ExplorationUntilUnixMS
	var completed []runtimeScopedTransferCompletedRound
	for round := 0; round < len(rates); round++ {
		health, valid := learner.Read(lease, f.query, f.clock.Load())
		if !valid || health.Trial == nil || !health.Trial.Current() {
			t.Fatal("actual Core did not issue the next finite ordinary-business trial", round, health)
		}
		trial := health.Trial
		metadata := trial.Metadata()
		candidate := metadata.CandidateIdentity // Never select by expected winner.
		rate, found := rates[candidate]
		if !found || tried[candidate] || metadata.MaxNewConnections != 3 || metadata.MaxConcurrentConnections != 1 || metadata.DialTimeoutMS != 1000 {
			t.Fatal("Core round escaped original rates/candidates or changed finite quota", metadata)
		}
		tried[candidate] = true
		if metadata.ValidUntilUnixMS != min(metadata.IssuedAtUnixMS+defaultTransferTrialTTLMS, explorationUntil) || round > 0 && !reflect.DeepEqual(completed, entry().transfer.CompletedRounds) {
			t.Fatal("next round changed its allowance or rewrote the original six samples")
		}
		budget := &currentScenarioFairBudget{trial: trial, remaining: 3}
		budgets[metadata.IdentitySHA256] = budget
		var last *RuntimeEnhancementTargetFlow
		for flowIndex := 0; flowIndex < 3; flowIndex++ {
			budget.used, budget.active, budget.remaining = uint32(flowIndex+1), 1, uint32(2-flowIndex)
			last = scopedChainOpenedForTest(t, learner, lease, f.query, f.clock, fmt.Sprintf("scenario-fair-round-%d-%d", round, flowIndex),
				candidate, trial, f.chains[candidate])
			for sequence := int64(1); sequence <= 3; sequence++ {
				// Exact 12M/52M JSON bytes each measured second, not wanted's
				// fabricated score/RTT and not a Cartesian named-path actor.
				scopedTransferWindow(t, learner, last, f.clock, sequence, time.Second, rate)
			}
			if flowIndex != 2 {
				budget.active = 0
			}
		}
		before := cloneScopedTransferState(entry().transfer)
		if len(before.Decision.Samples) != 6 {
			t.Fatal("ordinary 3+3 qualified cohort missing", before)
		}
		budget.active = 0
		if round+1 < len(rates) {
			version := store.versionLocked()
			learner.Read(lease, f.query, f.clock.Load())
			if store.versionLocked() != version || !reflect.DeepEqual(before, entry().transfer) {
				t.Fatal("read progressed or renewed a spent round")
			}
			// Only a new ACCEPTED original actual progress frame advances after
			// the independent Native port reports exact3/0/0 and retired=false.
			scopedTransferWindow(t, learner, last, f.clock, 4, time.Second, rate)
			next := entry()
			if next.trial == trial || trial.Current() || trial.Metadata() != metadata || len(next.transfer.CompletedRounds) != round+1 ||
				!reflect.DeepEqual(next.transfer.CompletedRounds[round].Decision, before.Decision) {
				t.Fatal("spent original trial was refilled or immutable first cohort lost", next.transfer)
			}
			completed = cloneScopedTransferState(next.transfer).CompletedRounds
		}
	}
	health, valid := learner.Read(lease, f.query, f.clock.Load())
	if !valid || health.TransferComparison == nil || health.Trial != nil || len(tried) != len(rates) ||
		!reflect.DeepEqual(completed, entry().transfer.CompletedRounds) || f.clock.Load() >= old.ValidUntilUnixMS {
		t.Fatal("completed exact fair candidates lost comparison or borrowed source lifetime", health)
	}
}
