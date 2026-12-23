package appservice

import (
	"encoding/json"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/routing"
)

// These helpers copy only the reviewed inert stored-cache graph. They do not
// copy a learner/view, native witness, trial/flow capability or Store. Tests pin
// the complete reachable field graph and compare every field with the former
// JSON round trip, including its omission and string-normalization behavior.
func cloneScopedCacheState(v *runtimeEnhancementTargetCacheState) *runtimeEnhancementTargetCacheState {
	if v == nil {
		return nil
	}
	return &runtimeEnhancementTargetCacheState{
		SchemaVersion: v.SchemaVersion, ObservedAtUnixMS: v.ObservedAtUnixMS, DiscardThroughUnixMS: v.DiscardThroughUnixMS,
		Entries:  scopedCacheSlice(v.Entries, false, cloneScopedCacheEntry),
		Barriers: scopedCacheSlice(v.Barriers, false, cloneScopedCacheBarrier),
		Saved: scopedCachePointer(v.Saved, func(x runtimeEnhancementTargetCacheSaved) runtimeEnhancementTargetCacheSaved {
			x.Entries = scopedCacheSlice(x.Entries, false, cloneScopedCacheEntry)
			return scopedCacheJSONLeaf(x, x.ID, x.ProfileID)
		}),
	}
}

func cloneScopedCacheBarrier(x runtimeEnhancementTargetClearBarrier) runtimeEnhancementTargetClearBarrier {
	x.Target = cloneScopedCacheTarget(x.Target)
	return scopedCacheJSONLeaf(x, x.ProfileID)
}

func cloneScopedCacheEntry(x runtimeEnhancementTargetCacheStoredEntry) runtimeEnhancementTargetCacheStoredEntry {
	return runtimeEnhancementTargetCacheStoredEntry{
		ShortBudget: scopedCachePointer(x.ShortBudget, func(b runtimeShortExplorationBudget) runtimeShortExplorationBudget {
			b.Reserved = scopedCacheSlice(b.Reserved, false, func(v uint16) uint16 { return v })
			return b
		}),
		PassiveQualification: scopedCachePointer(x.PassiveQualification, func(q runtimeScopedPassiveQualification) runtimeScopedPassiveQualification {
			q.EventSHA256 = scopedCacheSlice(q.EventSHA256, false, cloneScopedCacheText)
			return scopedCacheJSONLeaf(q, q.BindingSHA256)
		}),
		Key: cloneScopedCacheKey(x.Key),
		Candidates: scopedCacheSlice(x.Candidates, false, func(c routing.ScopedNativeRankCandidate) routing.ScopedNativeRankCandidate {
			return scopedCacheJSONLeaf(c, c.Identity, c.Direction, c.SemanticSHA256)
		}),
		Snapshot: cloneScopedCacheEvidence(x.Snapshot), LastUsedUnixMS: x.LastUsedUnixMS,
		UDPTransfer: cloneUDPTransferLedger(x.UDPTransfer), Transfer: scopedCachePointer(x.Transfer, cloneScopedCacheTransfer),
		Adoptions: scopedCacheSlice(x.Adoptions, true, func(a RuntimeEnhancementTargetTransferAdoption) RuntimeEnhancementTargetTransferAdoption {
			a.AdapterChain = scopedCacheSlice(a.AdapterChain, false, cloneScopedCacheText)
			a.Selection = scopedCacheJSONLeaf(a.Selection, a.Selection.RankBasis, a.Selection.ActualAttemptLane, a.Selection.SelectedCandidateIdentity, a.Selection.ComparisonIdentitySHA256, a.Selection.TrialIdentitySHA256)
			return scopedCacheJSONLeaf(a, a.AttemptID, a.Stage, a.CandidateIdentity)
		}),
		DatagramAttempts: scopedCacheSlice(x.DatagramAttempts, true, func(a RuntimeEnhancementDatagramAttempt) RuntimeEnhancementDatagramAttempt {
			a.AdapterChain = scopedCacheSlice(a.AdapterChain, false, cloneScopedCacheText)
			return scopedCacheJSONLeaf(a, a.AttemptID, a.CandidateIdentity, a.PeerIP, a.Stage, a.QUICInitialState)
		}), DatagramAttemptsTruncated: x.DatagramAttemptsTruncated,
	}
}

func cloneScopedCacheKey(x runtimeEnhancementLearningKey) runtimeEnhancementLearningKey {
	x.Scope.Publication = scopedCacheJSONLeaf(x.Scope.Publication, x.Scope.Publication.OwnerEpoch, x.Scope.Publication.ArtifactSHA256, x.Scope.Publication.RuleRevision, x.Scope.Publication.ProxyRevision)
	n := x.Scope.Network
	x.Scope.Network = scopedCacheJSONLeaf(n, n.StableUnderlaySHA256, n.OpaqueID, n.PolicySHA256, n.ProfileContentSHA256, string(n.Transport))
	s := x.Scope
	x.Scope = scopedCacheJSONLeaf(s, s.ProfileID, s.ContentSHA256, s.ConfigurationRevision, s.Lineage, s.RecordID, s.RecordSHA256, s.ScopeSHA256, s.CatalogIdentitySHA256)
	x.Target = cloneScopedCacheTarget(x.Target)
	return scopedCacheJSONLeaf(x, x.AutomaticGroupSHA256, x.RuleProviderSemanticSHA256, x.DNSContextID, x.RuleSpace, x.RuleFingerprint, x.OriginalAdapter)
}

func cloneScopedCacheTarget(x routing.TargetIdentity) routing.TargetIdentity {
	return scopedCacheJSONLeaf(x, string(x.Kind), x.Value, string(x.Protocol), string(x.Family))
}
func cloneScopedCachePath(x routing.BoundPathRef) routing.BoundPathRef {
	return scopedCacheJSONLeaf(x, x.Name, x.ProfileContentSHA256, x.ProfileID, string(x.Type))
}
func cloneScopedCacheEvidenceScope(x routing.TargetEvidenceScope) routing.TargetEvidenceScope {
	x.Profile = scopedCacheJSONLeaf(x.Profile, x.Profile.ID, x.Profile.ContentSHA256)
	return scopedCacheJSONLeaf(x, x.ConfigurationRevision, x.PolicySHA256, x.PathGraphSHA256, x.NetworkContextID, x.DNSContextID)
}
func cloneScopedCacheEvidenceKey(x routing.TargetEvidenceKey) routing.TargetEvidenceKey {
	x.Target, x.Path = cloneScopedCacheTarget(x.Target), cloneScopedCachePath(x.Path)
	return scopedCacheJSONLeaf(x, string(x.Level), x.VerificationID)
}
func cloneScopedCacheObservation(x routing.TargetObservation) routing.TargetObservation {
	x.Key = cloneScopedCacheEvidenceKey(x.Key)
	x.Target.Identity = cloneScopedCacheTarget(x.Target.Identity)
	x.Target = scopedCacheJSONLeaf(x.Target, string(x.Target.Source), string(x.Target.Confidence))
	x.Scope = cloneScopedCacheEvidenceScope(x.Scope)
	x.CoreAdmission = scopedCacheJSONLeaf(x.CoreAdmission, x.CoreAdmission.SourcePlanIdentitySHA256)
	return scopedCacheJSONLeaf(x, x.PlanIdentitySHA256, x.RequestID, x.AttemptID, x.ArtifactSHA256, string(x.Source), string(x.Outcome), x.FailureCode)
}
func cloneScopedCacheEvidence(x routing.TargetEvidenceSnapshot) routing.TargetEvidenceSnapshot {
	x.Scope = cloneScopedCacheEvidenceScope(x.Scope)
	x.Paths = scopedCacheSlice(x.Paths, false, cloneScopedCachePath)
	x.Leases = scopedCacheSlice(x.Leases, false, func(l routing.TargetEvidenceLease) routing.TargetEvidenceLease {
		l.Target = cloneScopedCacheTarget(l.Target)
		return l
	})
	x.Records = scopedCacheSlice(x.Records, false, func(r routing.TargetEvidenceRecord) routing.TargetEvidenceRecord {
		r.Key = cloneScopedCacheEvidenceKey(r.Key)
		r.Events = scopedCacheSlice(r.Events, false, cloneScopedCacheObservation)
		r.Summary = scopedCacheJSONLeaf(r.Summary, string(r.Summary.State))
		return r
	})
	return x
}

func cloneScopedCacheTransfer(x runtimeScopedTransferState) runtimeScopedTransferState {
	x.CompletedRounds = scopedCacheSlice(x.CompletedRounds, true, func(r runtimeScopedTransferCompletedRound) runtimeScopedTransferCompletedRound {
		r.Decision = cloneScopedCacheDecision(r.Decision)
		return scopedCacheJSONLeaf(r, r.OpaqueIdentitySHA256)
	})
	x.Decision = cloneScopedCacheDecision(x.Decision)
	x.ChainRetirements = scopedCacheSlice(x.ChainRetirements, true, func(r runtimeScopedTransferChainRetirement) runtimeScopedTransferChainRetirement {
		r.OriginalChain = scopedCacheSlice(r.OriginalChain, false, cloneScopedCacheText)
		r.ObservedChain = scopedCacheSlice(r.ObservedChain, false, cloneScopedCacheText)
		cloneGeneration := func(g RuntimeEnhancementNativeChainGeneration) RuntimeEnhancementNativeChainGeneration {
			return scopedCacheJSONLeaf(g, g.ObjectIdentity, g.ChildIdentity)
		}
		r.OriginalGenerations = scopedCacheSlice(r.OriginalGenerations, false, cloneGeneration)
		r.ObservedGenerations = scopedCacheSlice(r.ObservedGenerations, false, cloneGeneration)
		return scopedCacheJSONLeaf(r, r.CandidateIdentity, r.AttemptID, r.Kind, r.ComparisonIdentitySHA256)
	})
	x.IdentityChangedBy = scopedCachePointer(x.IdentityChangedBy, cloneScopedCacheReviewSample)
	return scopedCacheJSONLeaf(x, x.OpaqueIdentitySHA256, x.DialStopAttemptID, x.DialStopKind)
}
func cloneScopedCacheSample(x runtimeTransferSample) runtimeTransferSample {
	x.Path = cloneScopedCachePath(x.Path)
	x.AdapterChain = scopedCacheSlice(x.AdapterChain, false, cloneScopedCacheText)
	return scopedCacheJSONLeaf(x, x.StreamSHA256, x.RequestedAddress, x.TrialIdentitySHA256)
}
func cloneScopedCacheReviewSample(x runtimeTransferReviewSample) runtimeTransferReviewSample {
	x.Sample = cloneScopedCacheSample(x.Sample)
	return x
}
func cloneScopedCacheReview(x runtimeTransferReview) runtimeTransferReview {
	x.Path = cloneScopedCachePath(x.Path)
	x.Samples = scopedCacheSlice(x.Samples, true, cloneScopedCacheReviewSample)
	return scopedCacheJSONLeaf(x, x.LastStreamSHA256)
}
func cloneScopedCacheBinding(x routing.RouteObservedBinding) routing.RouteObservedBinding {
	x.RuleIndex = scopedCachePointer(x.RuleIndex, func(v uint32) uint32 { return v })
	x.OriginalPath, x.TargetIdentity = cloneScopedCachePath(x.OriginalPath), cloneScopedCacheTarget(x.TargetIdentity)
	return scopedCacheJSONLeaf(x, x.CatalogIdentitySHA256, x.RuleSpace, x.RuleFingerprint, x.ScopeIdentitySHA256)
}
func cloneScopedCacheDecision(x runtimeTransferDecision) runtimeTransferDecision {
	x.PathInvalidatedBy = scopedCachePointer(x.PathInvalidatedBy, func(r routing.RouteTransferPathRetirement) routing.RouteTransferPathRetirement {
		r.Path = cloneScopedCachePath(r.Path)
		r.ObservedChain = scopedCacheSlice(r.ObservedChain, false, cloneScopedCacheText)
		r.Guard.Paths = scopedCacheSlice(r.Guard.Paths, false, func(p routing.RouteTransferPathChain) routing.RouteTransferPathChain {
			p.Path = cloneScopedCachePath(p.Path)
			p.AdapterChain = scopedCacheSlice(p.AdapterChain, false, cloneScopedCacheText)
			return p
		})
		r.Guard = scopedCacheJSONLeaf(r.Guard, r.Guard.IdentitySHA256, r.Guard.CohortIdentitySHA256, r.Guard.BindingIdentitySHA256)
		return scopedCacheJSONLeaf(r, r.Kind)
	})
	x.Binding = cloneScopedCacheBinding(x.Binding)
	x.Samples = scopedCacheSlice(x.Samples, false, cloneScopedCacheSample)
	x.Baseline = scopedCachePointer(x.Baseline, cloneScopedCachePath)
	x.Trial = scopedCachePointer(x.Trial, func(t routing.RouteTransferTrial) routing.RouteTransferTrial {
		t.Candidate = cloneScopedCachePath(t.Candidate)
		return scopedCacheJSONLeaf(t, t.IdentitySHA256, t.BindingIdentitySHA256)
	})
	x.TrialStoppedBy = scopedCachePointer(x.TrialStoppedBy, func(s runtimeTransferTrialStop) runtimeTransferTrialStop {
		return scopedCacheJSONLeaf(s, s.StreamSHA256)
	})
	x.CohortInvalidatedBy = scopedCachePointer(x.CohortInvalidatedBy, func(c runtimeTransferCohortInvalidation) runtimeTransferCohortInvalidation {
		c.Evidence = cloneScopedCacheReviewSample(c.Evidence)
		return c
	})
	x.Reviews = scopedCacheSlice(x.Reviews, true, cloneScopedCacheReview)
	x.ReviewInvalidatedBy = scopedCachePointer(x.ReviewInvalidatedBy, cloneScopedCacheReviewSample)
	x.ReviewContinuation = scopedCachePointer(x.ReviewContinuation, func(c runtimeTransferReviewContinuation) runtimeTransferReviewContinuation {
		c.Latest = scopedCacheSlice(c.Latest, false, func(g runtimeTransferReviewCohort) runtimeTransferReviewCohort {
			g.Path = cloneScopedCachePath(g.Path)
			g.Samples = scopedCacheSlice(g.Samples, false, cloneScopedCacheReviewSample)
			return scopedCacheJSONLeaf(g, g.Source)
		})
		c.Pending = scopedCacheSlice(c.Pending, true, cloneScopedCacheReview)
		c.LastWithdrawal = scopedCachePointer(c.LastWithdrawal, func(w runtimeTransferReviewWithdrawal) runtimeTransferReviewWithdrawal {
			return scopedCacheJSONLeaf(w, w.ComparisonIdentitySHA256, w.Reason)
		})
		return scopedCacheJSONLeaf(c, c.CurrentComparisonIdentitySHA256, c.StoppedReason)
	})
	return scopedCacheJSONLeaf(x, x.BaselineTrialIdentitySHA256)
}

// Non-omitted slices retain nil versus allocated-empty exactly as JSON does.
// Only a field actually tagged omitempty collapses allocated-empty to nil.
func scopedCacheSlice[T any](v []T, omitted bool, clone func(T) T) []T {
	if v == nil || omitted && len(v) == 0 {
		return nil
	}
	out := make([]T, len(v))
	for i := range v {
		out[i] = clone(v[i])
	}
	return out
}
func scopedCachePointer[T any](v *T, clone func(T) T) *T {
	if v == nil {
		return nil
	}
	out := clone(*v)
	return &out
}
func cloneScopedCacheText(v string) string { return scopedCacheJSONLeaf(v, v) }

// encoding/json replaces EACH invalid UTF-8 byte while decoding its own JSON.
// Keep that exact rare normalization through the original implementation; do
// not use ToValidUTF8, which merges adjacent invalid-byte runs. The normal path
// performs no serialization. Reviewed reachable types have no custom JSON
// methods, floats, interfaces or ignored/unexported runtime authority fields.
func scopedCacheJSONLeaf[T any](v T, text ...string) T {
	for _, s := range text {
		if !utf8.ValidString(s) {
			b, err := json.Marshal(v)
			if err != nil {
				panic(err)
			}
			var out T
			if json.Unmarshal(b, &out) != nil {
				panic("scoped cache clone")
			}
			return out
		}
	}
	return v
}
