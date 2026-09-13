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
// ordinary business connections and one shared original exploration deadline.
// The native owner must independently prove the previous allowance exhausted
// and no active trial socket before another capability can be durably issued.
func (p *runtimeEnhancementTargetLearner) advanceScopedTransferExploration(e runtimeEnhancementTargetLearningEntry, lease *RuntimeEnhancementExecutionLease, now int64) runtimeEnhancementTargetLearningEntry {
	if e.transfer == nil || e.transfer.ExplorationSchemaVersion != 1 || len(e.paths) < 3 || !scopedTransferTrialUnstopped(e.transfer) ||
		!scopedComparisonWriteCurrent(e) || !scopedTransferNativeChainCustodyCurrent(e) || !lease.Current() {
		return e
	}
	item := e.transfer.Decision
	comparison := runtimeTransferDecisionComparison(item, now)
	if comparison == nil || item.Trial == nil || item.Baseline == nil || len(e.transfer.CompletedRounds) >= len(e.paths)-2 || now >= item.Trial.ValidUntilUnixMS ||
		!p.scopedExplorationBudgetDrained(e, now) {
		return e
	}
	ranker, err := routing.PrepareScopedNativeRank(p.profile, p.generation, p.collection.Planning().Behavior, e.candidates)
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
	ranked, err := ranker.Rank(routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS, Network: p.network, MatchKey: match,
		Health: health, HealthObservedAtUnixMS: e.snapshot.ObservedAtUnixMS, HealthValidUntilUnixMS: projected.ValidUntilUnixMS, TransferComparison: comparison})
	if err != nil || ranked.Plan.Primary != *item.Baseline && ranked.Plan.Primary != item.Trial.Candidate {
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
	next.transfer.CompletedRounds = append(next.transfer.CompletedRounds, runtimeScopedTransferCompletedRound{Decision: item, OpaqueIdentitySHA256: e.transfer.OpaqueIdentitySHA256})
	next.transfer.Decision = runtimeTransferDecision{Binding: item.Binding, CreatedUnixMS: item.CreatedUnixMS, ValidUntilUnixMS: item.ValidUntilUnixMS,
		RelearnAfterUnixMS: item.RelearnAfterUnixMS, Baseline: &baseline, BaselineTrialIdentitySHA256: marker, Samples: samples}
	next.transfer.OpaqueIdentitySHA256 = ""
	next = p.issueScopedTransferTrial(next, lease, now)
	if next.transfer.Decision.Trial == nil || next.trial == e.trial {
		return e
	}
	return next
}

func (p *runtimeEnhancementTargetLearner) scopedExplorationBudgetDrained(e runtimeEnhancementTargetLearningEntry, now int64) bool {
	store := p.collection.private.store
	if !store.mu.TryLock() {
		return false
	}
	defer store.mu.Unlock()
	stored := runtimeEnhancementTargetCacheStoredEntry{Key: p.transferKeyForEntry(e), Candidates: e.candidates, Snapshot: e.snapshot, Transfer: e.transfer}
	current := readScopedTransferCurrentLocked(context.Background(), store, stored, now)
	if current == nil || current.SourceCurrent == nil || !*current.SourceCurrent || current.PermissionCurrent == nil || !*current.PermissionCurrent || current.Trial == nil {
		return false
	}
	budget := current.Trial
	return budget.IdentitySHA256 == e.transfer.OpaqueIdentitySHA256 && budget.UsedConnections != nil && *budget.UsedConnections == defaultTransferSamplesPerPath &&
		budget.ActiveConnections != nil && *budget.ActiveConnections == 0 && budget.RemainingConnections != nil && *budget.RemainingConnections == 0 &&
		budget.Retired != nil && !*budget.Retired
}

func scopedTransferCandidateAlreadyTried(v *runtimeScopedTransferState, path routing.BoundPathRef) bool {
	return path == v.Decision.Binding.OriginalPath || slices.ContainsFunc(v.CompletedRounds, func(round runtimeScopedTransferCompletedRound) bool {
		return round.Decision.Trial != nil && round.Decision.Trial.Candidate == path
	})
}

func scopedTransferSelectedComparison(v *runtimeScopedTransferState, now int64, capture ...*runtimeTransferComparedSamples) (runtimeTransferDecision, *routing.TargetTransferComparison) {
	if v == nil {
		return runtimeTransferDecision{}, nil
	}
	if comparison := runtimeTransferDecisionComparison(v.Decision, now, capture...); comparison != nil {
		return v.Decision, comparison
	}
	if !scopedTransferTrialUnstopped(v) || len(v.CompletedRounds) == 0 {
		return v.Decision, nil
	}
	round := v.CompletedRounds[len(v.CompletedRounds)-1]
	return round.Decision, runtimeTransferDecisionComparison(round.Decision, now, capture...)
}

// Restore validates inert history only. No ledger, marker or old round can
// construct an authenticated process trial, actor, source or native budget.
func validateScopedTransferExploration(entry runtimeEnhancementTargetCacheStoredEntry) error {
	v := entry.Transfer
	if v.ExplorationSchemaVersion > 1 || len(v.CompletedRounds) > 0 && len(v.CompletedRounds) > len(entry.Candidates)-2 ||
		len(v.CompletedRounds) > 0 && v.ExplorationSchemaVersion != 1 {
		return ErrRuntimeEnhancementTargetLearning
	}
	if len(v.CompletedRounds) == 0 {
		if v.Decision.BaselineTrialIdentitySHA256 != "" {
			return ErrRuntimeEnhancementTargetLearning
		}
		return nil
	}
	first := v.CompletedRounds[0].Decision
	if first.Trial == nil || first.Baseline == nil || *first.Baseline != first.Binding.OriginalPath || first.BaselineTrialIdentitySHA256 != "" {
		return ErrRuntimeEnhancementTargetLearning
	}
	seen := map[routing.BoundPathRef]bool{first.Binding.OriginalPath: true}
	var previous *runtimeTransferDecision
	for index := 0; index <= len(v.CompletedRounds); index++ {
		decision, opaque := v.Decision, v.OpaqueIdentitySHA256
		if index < len(v.CompletedRounds) {
			decision, opaque = v.CompletedRounds[index].Decision, v.CompletedRounds[index].OpaqueIdentitySHA256
		}
		if decision.Trial == nil || decision.Baseline == nil || !reflect.DeepEqual(decision.Binding, first.Binding) ||
			decision.CreatedUnixMS != first.CreatedUnixMS || decision.ValidUntilUnixMS != first.ValidUntilUnixMS || decision.RelearnAfterUnixMS != first.RelearnAfterUnixMS ||
			decision.Trial.ValidUntilUnixMS != first.Trial.ValidUntilUnixMS || seen[decision.Trial.Candidate] {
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
		if index < len(v.CompletedRounds) && (runtimeTransferOriginalComparison(decision, decision.Trial.IssuedAtUnixMS+1) == nil &&
			runtimeTransferOriginalComparison(decision, decision.Samples[len(decision.Samples)-1].ObservedUnixNS/1_000_000) == nil) {
			return ErrRuntimeEnhancementTargetLearning
		}
		if previous != nil {
			if decision.Trial.IssuedAtUnixMS < previous.Trial.IssuedAtUnixMS || *decision.Baseline != *previous.Baseline && *decision.Baseline != previous.Trial.Candidate {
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
