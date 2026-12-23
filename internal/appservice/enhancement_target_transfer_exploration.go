package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// At most one three-connection round per remaining candidate, <=7 rounds/21
// ordinary business connections. Each new candidate has a bounded trial
// inside the fixed original exploration deadline.
// The native owner must independently confirm the previous allowance has no
// remaining credits or active sockets before trying a different candidate.
func (p *runtimeEnhancementTargetLearner) advanceScopedTransferExploration(e runtimeEnhancementTargetLearningEntry, lease *RuntimeEnhancementExecutionLease, now, dnsUntil int64) runtimeEnhancementTargetLearningEntry {
	contradicted := scopedCandidateContradicted(e.transfer)
	if e.transfer == nil || e.transfer.ExplorationSchemaVersion != 1 && e.transfer.ExplorationSchemaVersion != 2 ||
		len(e.paths) < 3 || !scopedTransferTrialUnstopped(e.transfer) && !contradicted ||
		!scopedComparisonWriteCurrent(e) || !scopedTransferNativeChainCustodyCurrent(e) || !lease.Current() {
		return e
	}
	item := e.transfer.Decision
	comparison := scopedTransferRoundComparison(e.transfer, item, now)
	if item.Trial == nil || item.Baseline == nil || len(e.transfer.CompletedRounds) >= len(e.paths)-2 {
		return e
	}
	expired := now >= item.Trial.ValidUntilUnixMS
	if expired && (e.transfer.ExplorationSchemaVersion != 2 || now >= e.transfer.ExplorationUntilUnixMS) ||
		!expired && comparison == nil && !contradicted || !p.scopedExplorationBudgetDrained(e, now, comparison != nil, contradicted) {
		return e
	}
	ranker, err := p.candidateRanker(e.candidates, false)
	if err != nil {
		return e
	}
	projected := runtimeEnhancementTargetRankHealth(routing.PathHealthSnapshot{ContextID: p.network.OpaqueID}, e.snapshot, item.Binding.TargetIdentity, now)
	var health []routing.ScopedNativeRankHealth
	for _, row := range projected.Paths {
		for i, path := range e.paths {
			if row.Path == path {
				row.Path = routing.BoundPathRef{}
				health = append(health, routing.ScopedNativeRankHealth{Identity: e.candidates[i].Identity, Health: row})
				break
			}
		}
	}
	match, err := routing.RoutePlanTargetMatchKey(item.Binding.TargetIdentity)
	if err != nil {
		return e
	}
	input := routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS, Network: p.network, MatchKey: match,
		Health: health, HealthObservedAtUnixMS: e.snapshot.ObservedAtUnixMS, HealthValidUntilUnixMS: projected.ValidUntilUnixMS, TransferComparison: comparison}
	incomplete := comparison == nil
	if incomplete {
		// An unfinished challenger earns no preference. Keep the last measured incumbent
		// and let ordinary availability rules decide whether another trial is allowed.
		input.TransferCollectionPreference = &routing.TransferCollectionPreference{MatchKey: match, Baseline: *item.Baseline, ValidUntilUnixMS: item.ValidUntilUnixMS}
	}
	ranked, err := ranker.Rank(input)
	if err != nil || ranked.Plan.Primary != *item.Baseline && (incomplete || ranked.Plan.Primary != item.Trial.Candidate) {
		return e // Never displace a third path's stronger availability evidence.
	}
	baseline, marker := ranked.Plan.Primary, item.BaselineTrialIdentitySHA256
	if baseline == item.Trial.Candidate {
		marker = item.Trial.IdentitySHA256
	}
	var samples []runtimeTransferSample
	for _, sample := range item.Samples {
		if sample.Path == baseline && sample.TrialIdentitySHA256 == marker {
			samples = append(samples, sample)
		}
	}
	if len(samples) != defaultTransferSamplesPerPath {
		return e
	}
	next := e
	next.transfer = cloneScopedTransferState(e.transfer)
	next.transfer.CompletedRounds = append(next.transfer.CompletedRounds, runtimeScopedTransferCompletedRound{Decision: item, OpaqueIdentitySHA256: e.transfer.OpaqueIdentitySHA256, ExpiredIncomplete: incomplete && !contradicted})
	next.transfer.Decision = runtimeTransferDecision{Binding: item.Binding, CreatedUnixMS: item.CreatedUnixMS, ValidUntilUnixMS: item.ValidUntilUnixMS,
		RelearnAfterUnixMS: item.RelearnAfterUnixMS, Baseline: &baseline, BaselineTrialIdentitySHA256: marker, Samples: samples}
	next.transfer.OpaqueIdentitySHA256 = ""
	next = p.allocateScopedTransferTrial(next, lease, now, dnsUntil)
	if next.transfer.Decision.Trial == nil || next.trial == e.trial {
		return e
	}
	return next
}

func (p *runtimeEnhancementTargetLearner) scopedExplorationBudgetDrained(e runtimeEnhancementTargetLearningEntry, now int64, compared, contradicted bool) bool {
	store := p.collection.private.store
	if !store.mu.TryLock() {
		return false
	}
	defer store.mu.Unlock()
	stored := runtimeEnhancementTargetCacheStoredEntry{Key: p.transferKeyForEntry(e), Candidates: e.candidates, Snapshot: e.snapshot, Transfer: e.transfer}
	current := readScopedTransferCurrentLocked(context.Background(), store, stored, now)
	if current == nil || current.SourceCurrent == nil || !*current.SourceCurrent || current.PermissionCurrent == nil || !*current.PermissionCurrent {
		return false
	}
	if contradicted {
		return current.contradictedInactiveTrial != "" && current.contradictedInactiveTrial == e.transfer.OpaqueIdentitySHA256
	}
	if now >= e.transfer.Decision.Trial.ValidUntilUnixMS {
		return e.transfer.OpaqueIdentitySHA256 != "" && current.expiredInactiveTrial == e.transfer.OpaqueIdentitySHA256 && (!compared || current.expiredTrialUsed == defaultTransferSamplesPerPath)
	}
	if current.Trial == nil {
		return false
	}
	budget := current.Trial
	return budget.IdentitySHA256 == e.transfer.OpaqueIdentitySHA256 && budget.UsedConnections != nil && *budget.UsedConnections == defaultTransferSamplesPerPath &&
		budget.ActiveConnections != nil && *budget.ActiveConnections == 0 && budget.RemainingConnections != nil && *budget.RemainingConnections == 0 &&
		budget.Retired != nil && !*budget.Retired
}

// A contradictory challenger can only be discarded. A changed or withdrawn
// baseline, authority, path, write fence or reviewed cohort cannot be reused.
func scopedCandidateContradicted(v *runtimeScopedTransferState) bool {
	if v == nil || v.ExplorationSchemaVersion != 2 || v.IdentityChangedBy != nil || len(v.ChainRetirements) != 0 || v.DialStoppedAtUnixMS != 0 {
		return false
	}
	d := &v.Decision
	if d.Trial == nil || d.Baseline == nil || d.CohortInvalidatedBy == nil || d.TrialStoppedBy != nil || d.PathInvalidatedBy != nil || d.RetiredAtUnixMS != 0 || d.ReviewInvalidatedBy != nil || d.ReviewContinuation != nil {
		return false
	}
	// Ingestion and durable-state validation already authenticated this exact stream.
	s := d.CohortInvalidatedBy.Evidence.Sample
	return s.Path == d.Trial.Candidate && s.TrialIdentitySHA256 == d.Trial.IdentitySHA256
}

func scopedTransferCandidateAlreadyTried(v *runtimeScopedTransferState, path routing.BoundPathRef) bool {
	first := &v.Decision
	if len(v.CompletedRounds) > 0 {
		first = &v.CompletedRounds[0].Decision
	}
	// Older stored rounds may have collected on the configured original.
	// Honor their sealed baseline, without treating an untested original as tried.
	initial := scopedInitialBaseline(first)
	if first.Baseline != nil {
		initial = *first.Baseline
	}
	return path == initial || slices.ContainsFunc(v.CompletedRounds, func(round runtimeScopedTransferCompletedRound) bool {
		return round.Decision.Trial != nil && round.Decision.Trial.Candidate == path
	})
}

func scopedTransferSelectedComparison(v *runtimeScopedTransferState, now int64, capture ...*runtimeTransferComparedSamples) (runtimeTransferDecision, *routing.TargetTransferComparison) {
	if v == nil {
		return runtimeTransferDecision{}, nil
	}
	if comparison := scopedTransferRoundComparison(v, v.Decision, now, capture...); comparison != nil {
		return v.Decision, comparison
	}
	if !scopedTransferTrialUnstopped(v) || len(v.CompletedRounds) == 0 {
		return v.Decision, nil
	}
	for i := len(v.CompletedRounds) - 1; i >= 0; i-- {
		round := v.CompletedRounds[i]
		if !round.ExpiredIncomplete && round.Decision.CohortInvalidatedBy == nil {
			return round.Decision, scopedTransferRoundComparison(v, round.Decision, now, capture...)
		}
	}
	return v.Decision, nil
}

// Only genuine completed rounds from this same in-memory scoped decision can
// contribute a third path's ceiling. Incomplete trials and later rate reviews
// supply no such evidence. Both sides keep their original validity boundaries.
func scopedTransferRoundComparison(v *runtimeScopedTransferState, item runtimeTransferDecision, now int64, capture ...*runtimeTransferComparedSamples) *routing.TargetTransferComparison {
	var pair runtimeTransferComparedSamples
	c := runtimeTransferDecisionComparison(item, now, &pair)
	if c == nil {
		return nil
	}
	if len(capture) > 0 {
		*capture[0] = pair
	}
	if !scopedTransferTrialUnstopped(v) || v.ExplorationSchemaVersion != 2 || now >= v.ExplorationUntilUnixMS || item.RetiredAtUnixMS != 0 {
		return c
	}
	// Derive these only from the original, authenticated multi-route TCP
	// samples. Neither a restored prior nor a later review supplies medians.
	if !pair.concurrent && item.Binding.TargetIdentity.Protocol == routing.TargetTCP && len(pair.baseline) == 3 && len(pair.candidate) == 3 {
		c.BaselineMedianBPS = transferMedianRate(pair.baseline)
		c.CandidateMedianBPS = transferMedianRate(pair.candidate)
		c.TypicalRatesUntilUnixMS = min(c.ValidUntilUnixMS, v.ExplorationUntilUnixMS, c.ObservedAtUnixMS+defaultTransferTrialTTLMS)
	}
	n := 0
	// An incumbent can appear as the winner of an early round and the
	// loser of a later one. Deduplicate newest first so the comparison that
	// actually installed today's incumbent retains its own pair evidence.
	for _, archived := range slices.Backward(v.CompletedRounds) {
		if archived.ExpiredIncomplete || archived.Decision.CohortInvalidatedBy != nil || archived.Decision.Trial == nil || archived.Decision.Trial.IdentitySHA256 == item.Trial.IdentitySHA256 {
			continue
		}
		var previous runtimeTransferComparedSamples
		old := runtimeTransferDecisionComparison(archived.Decision, now, &previous)
		if old == nil {
			continue
		}
		for _, samples := range [][]runtimeTransferSample{previous.baseline, previous.candidate} {
			sample := samples[0]
			if sample.Path == c.Baseline || sample.Path == c.Candidate || n >= len(c.ArchivedBounds) || slices.ContainsFunc(c.ArchivedBounds[:n], func(b routing.TransferArchivedBound) bool { return b.Path == sample.Path }) {
				continue
			}
			relation := runtimeTransferDestinationRelation(sample, pair.baseline[0])
			if other := runtimeTransferDestinationRelation(sample, pair.candidate[0]); relation == routing.TransferSameRequestedDestination || other == routing.TransferOriginUnobserved {
				relation = other
			}
			upper := old.BaselineUpperBPS
			if sample.Path == old.Candidate {
				upper = old.CandidateUpperBPS
			}
			c.ArchivedBounds[n] = routing.TransferArchivedBound{Path: sample.Path, UpperBPS: upper, ValidUntilUnixMS: min(old.ValidUntilUnixMS, c.ValidUntilUnixMS, v.ExplorationUntilUnixMS), RequestedDestinationRelation: relation}
			// Carry the original one-minute decision only for this exact
			// incumbent. Never substitute a median for a third route's ceiling.
			if !previous.concurrent && sample.Path == old.Baseline && old.Candidate == c.Baseline &&
				item.BaselineTrialIdentitySHA256 == archived.Decision.Trial.IdentitySHA256 &&
				c.BaselineMedianBPS != 0 && len(previous.baseline) == 3 && reflect.DeepEqual(previous.candidate, pair.baseline) {
				bound := &c.ArchivedBounds[n]
				bound.PriorBaselineMedianBPS = transferMedianRate(previous.baseline)
				bound.PriorPairUntilUnixMS = min(bound.ValidUntilUnixMS, old.ObservedAtUnixMS+defaultTransferTrialTTLMS)
				bound.PriorPairRelation = old.RequestedDestinationRelation
			}
			n++
		}
	}
	return c
}

func transferMedianRate(samples []runtimeTransferSample) uint64 {
	rates := [3]uint64{transferSampleRate(samples[0]), transferSampleRate(samples[1]), transferSampleRate(samples[2])}
	slices.Sort(rates[:])
	return rates[1]
}

// Restore validates inert history only. No ledger, marker or old round can
// construct an authenticated process trial, actor, source or native budget.
func validateScopedTransferExploration(entry runtimeEnhancementTargetCacheStoredEntry) error {
	v := entry.Transfer
	if v.ExplorationSchemaVersion > 2 || len(v.CompletedRounds) > 0 && (len(v.CompletedRounds) > len(entry.Candidates)-2 || v.ExplorationSchemaVersion == 0) {
		return ErrRuntimeEnhancementTargetLearning
	}
	if v.ExplorationSchemaVersion == 2 {
		if v.ExplorationUntilUnixMS <= v.Decision.CreatedUnixMS || v.ExplorationUntilUnixMS > v.Decision.ValidUntilUnixMS ||
			v.Decision.Trial != nil && v.Decision.Trial.ValidUntilUnixMS > v.ExplorationUntilUnixMS {
			return ErrRuntimeEnhancementTargetLearning
		}
	} else if v.ExplorationUntilUnixMS != 0 {
		return ErrRuntimeEnhancementTargetLearning
	}
	if len(v.CompletedRounds) == 0 {
		if v.Decision.BaselineTrialIdentitySHA256 != "" {
			return ErrRuntimeEnhancementTargetLearning
		}
		return nil
	}
	first := v.CompletedRounds[0].Decision
	if first.Trial == nil || first.Baseline == nil || (*first.Baseline != first.Binding.OriginalPath && *first.Baseline != scopedInitialBaseline(&first)) || first.BaselineTrialIdentitySHA256 != "" {
		return ErrRuntimeEnhancementTargetLearning
	}
	seen := map[routing.BoundPathRef]bool{*first.Baseline: true}
	var previous *runtimeTransferDecision
	for index := 0; index <= len(v.CompletedRounds); index++ {
		decision, opaque := v.Decision, v.OpaqueIdentitySHA256
		if index < len(v.CompletedRounds) {
			decision, opaque = v.CompletedRounds[index].Decision, v.CompletedRounds[index].OpaqueIdentitySHA256
		}
		if decision.Trial == nil || decision.Baseline == nil || !reflect.DeepEqual(decision.Binding, first.Binding) ||
			decision.CreatedUnixMS != first.CreatedUnixMS || decision.ValidUntilUnixMS != first.ValidUntilUnixMS || decision.RelearnAfterUnixMS != first.RelearnAfterUnixMS ||
			v.ExplorationSchemaVersion == 1 && decision.Trial.ValidUntilUnixMS != first.Trial.ValidUntilUnixMS ||
			v.ExplorationSchemaVersion == 2 && decision.Trial.ValidUntilUnixMS > v.ExplorationUntilUnixMS || seen[decision.Trial.Candidate] {
			return ErrRuntimeEnhancementTargetLearning
		}
		seen[decision.Trial.Candidate] = true
		bound, _ := json.Marshal(entry.Key)
		digest := sha256.Sum256(append([]byte(decision.Trial.IdentitySHA256), bound...))
		if opaque != "sha256:"+hex.EncodeToString(digest[:]) {
			return ErrRuntimeEnhancementTargetLearning
		}
		value := &runtimeTargetLearningState{Snapshot: &entry.Snapshot, ObservedBindings: []routing.RouteObservedBinding{decision.Binding}, TransferDecisions: []runtimeTransferDecision{decision}}
		if err := validateRuntimeTransferDecisions(value); err != nil {
			return err
		}
		if index < len(v.CompletedRounds) {
			following := v.Decision.Trial
			if index+1 < len(v.CompletedRounds) {
				following = v.CompletedRounds[index+1].Decision.Trial
			}
			if following == nil || len(decision.Samples) == 0 || slices.ContainsFunc(decision.Samples, func(sample runtimeTransferSample) bool {
				return sample.ObservedUnixNS/1_000_000 > following.IssuedAtUnixMS
			}) {
				return ErrRuntimeEnhancementTargetLearning
			}
			contradicted := decision.CohortInvalidatedBy != nil
			if contradicted && (!scopedCandidateContradicted(&runtimeScopedTransferState{ExplorationSchemaVersion: v.ExplorationSchemaVersion, Decision: decision}) || decision.CohortInvalidatedBy.InvalidatedAtUnixMS > following.IssuedAtUnixMS) {
				return ErrRuntimeEnhancementTargetLearning
			}
			incomplete := !contradicted && runtimeTransferOriginalComparison(decision, following.IssuedAtUnixMS) == nil
			if incomplete != v.CompletedRounds[index].ExpiredIncomplete || incomplete && v.ExplorationSchemaVersion != 2 {
				return ErrRuntimeEnhancementTargetLearning
			}
		}
		if previous != nil {
			incomplete := v.CompletedRounds[index-1].ExpiredIncomplete
			issuedAfterExpiry := decision.Trial.IssuedAtUnixMS >= previous.Trial.ValidUntilUnixMS
			if decision.Trial.IssuedAtUnixMS < previous.Trial.IssuedAtUnixMS || v.ExplorationSchemaVersion == 1 && issuedAfterExpiry ||
				incomplete && (!issuedAfterExpiry || *decision.Baseline != *previous.Baseline) || previous.CohortInvalidatedBy != nil && *decision.Baseline != *previous.Baseline ||
				*decision.Baseline != *previous.Baseline && *decision.Baseline != previous.Trial.Candidate {
				return ErrRuntimeEnhancementTargetLearning
			}
			marker := previous.BaselineTrialIdentitySHA256
			if *decision.Baseline == previous.Trial.Candidate {
				marker = previous.Trial.IdentitySHA256
			}
			if decision.BaselineTrialIdentitySHA256 != marker {
				return ErrRuntimeEnhancementTargetLearning
			}
			var baseline, original []runtimeTransferSample
			for _, sample := range decision.Samples {
				if sample.Path == *decision.Baseline && sample.TrialIdentitySHA256 == marker {
					baseline = append(baseline, sample)
				}
			}
			for _, sample := range previous.Samples {
				if sample.Path == *decision.Baseline && sample.TrialIdentitySHA256 == marker {
					original = append(original, sample)
				}
			}
			if len(baseline) != 3 || !reflect.DeepEqual(baseline, original) {
				return ErrRuntimeEnhancementTargetLearning
			}
		}
		copy := decision
		previous = &copy
	}
	return nil
}
