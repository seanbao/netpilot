package appservice

import (
	"slices"

	"github.com/seanbao/netpilot/internal/routing"
)

// Revalidated consent can use original passive health in a new runtime. This
// is a read-only rank projection, NOT authentication of the loaded entry or a
// replacement source/receipt. Raw key, observations, expiry and transfer state
// remain untouched. Old rows without trusted stable branch semantics stay cold.
func (p *runtimeEnhancementTargetLearner) resumedPassiveHealth(lease *RuntimeEnhancementExecutionLease, key runtimeEnhancementLearningKey,
	q RuntimeEnhancementTargetQuery, view *runtimeEnhancementTargetLearningView, now, through int64) (RuntimeEnhancementTargetHealth, bool) {
	if lease == nil || lease.private == nil || !lease.private.anchor.ResumedConsent || len(view.entries) > maxRuntimeEnhancementTargetPairs {
		return RuntimeEnhancementTargetHealth{}, false
	}
	if !validConfigurationRevision(key.Scope.Network.StableUnderlaySHA256) {
		return RuntimeEnhancementTargetHealth{}, false // Process-local counters are not network continuity.
	}
	if !p.passiveRuleContextKnown(key) {
		return RuntimeEnhancementTargetHealth{}, false
	}
	current := map[string]routing.ScopedNativeRankCandidate{}
	for _, candidate := range q.Candidates {
		if !validConfigurationRevision(candidate.SemanticSHA256) {
			return RuntimeEnhancementTargetHealth{}, false
		}
		if _, duplicate := current[candidate.SemanticSHA256]; duplicate {
			return RuntimeEnhancementTargetHealth{}, false
		}
		current[candidate.SemanticSHA256] = candidate
	}
	var result RuntimeEnhancementTargetHealth
	matched := false
	for previous, entry := range view.entries {
		if (!entry.nativeAuthenticated && entry.nativeAuthenticationOrigin != nativeAuthenticationRawLoad) ||
			previous.RuleProviderSemanticSHA256 != key.RuleProviderSemanticSHA256 ||
			previous.CandidateWindow != key.CandidateWindow ||
			previous.AutomaticGroupSHA256 != key.AutomaticGroupSHA256 ||
			previous.RuleSpace != key.RuleSpace || previous.RuleFingerprint != key.RuleFingerprint ||
			previous.OriginalAdapter != key.OriginalAdapter || previous.BindingOrdinal != key.BindingOrdinal || previous.Target != key.Target {
			continue
		}
		// Only the process-bound catalog/publication may differ. In particular
		// no network/DNS/profile, semantic consent or collection/slot ABA is joined.
		a, b := previous.Scope, key.Scope
		if !validConfigurationRevision(a.Network.StableUnderlaySHA256) || a.Network.StableUnderlaySHA256 != b.Network.StableUnderlaySHA256 {
			continue
		}
		// A fresh trusted same-boot OS-network/link/DNS proof revalidates the
		// context. Only its process-local callback/capture counters may rotate;
		// original facts/keys/epochs are never rewritten by this comparison.
		a.Network.AndroidNetworkGeneration, a.Network.Generation = b.Network.AndroidNetworkGeneration, b.Network.Generation
		a.Network.DNSEpoch, a.Network.RouteEpoch, a.Network.OpaqueID = b.Network.DNSEpoch, b.Network.RouteEpoch, b.Network.OpaqueID
		a.CatalogIdentitySHA256, a.Publication = b.CatalogIdentitySHA256, b.Publication
		if a != b || len(entry.candidates) != len(current) || len(entry.paths) != len(entry.candidates) {
			continue
		}
		mapping := map[routing.BoundPathRef]string{}
		var previousOriginal string
		seen := map[string]bool{}
		valid := true
		for i, candidate := range entry.candidates {
			actual, exists := current[candidate.SemanticSHA256]
			if !exists || seen[candidate.SemanticSHA256] || !validConfigurationRevision(candidate.SemanticSHA256) || actual.Direction != candidate.Direction {
				valid = false
				break
			}
			seen[candidate.SemanticSHA256] = true
			mapping[entry.paths[i]] = actual.Identity
			if actual.Identity == q.OriginalCandidateIdentity {
				previousOriginal = candidate.Identity
			}
		}
		if !valid {
			continue
		}
		// The durable certificate selects exact passive events. Unqualified
		// diagnostics in this same raw entry never enter the detached reducer.
		qualified, known := qualifiedPassiveSnapshot(previous, entry)
		if !known {
			continue
		}
		evidence, err := routing.ProjectTargetEvidence(qualified, now, through)
		if err != nil {
			continue
		}
		projected := entry.passiveRankHealth(routing.PathHealthSnapshot{ContextID: p.network.OpaqueID}, evidence, key.Target, previousOriginal, now)
		observed := int64(0)
		for _, record := range evidence.Records {
			for _, event := range record.Events {
				observed = max(observed, event.ObservedAtUnixMS)
			}
		}
		cutoff := isolateSetupCooldown(&projected, evidence, key.Target, now, through)
		value := RuntimeEnhancementTargetHealth{recheckAt: cutoff, ObservedAtUnixMS: observed, ValidUntilUnixMS: projected.ValidUntilUnixMS}
		for _, row := range projected.Paths {
			identity, exists := mapping[row.Path]
			if !exists {
				valid = false
				break
			}
			row.Path = routing.BoundPathRef{}
			row.ContextID = p.network.OpaqueID // Detached health projected into the freshly revalidated context.
			value.Health = append(value.Health, routing.ScopedNativeRankHealth{Identity: identity, Health: row})
		}
		if !valid || len(value.Health) == 0 || value.ValidUntilUnixMS <= now {
			continue
		}
		if q.Target.DNSValidUntilUnixMS != 0 && q.Target.DNSValidUntilUnixMS < value.ValidUntilUnixMS {
			value.ValidUntilUnixMS = q.Target.DNSValidUntilUnixMS
		}
		if matched && value.ObservedAtUnixMS == result.ObservedAtUnixMS &&
			(value.recheckAt != result.recheckAt || value.ValidUntilUnixMS != result.ValidUntilUnixMS || !slices.Equal(value.Health, result.Health)) {
			return RuntimeEnhancementTargetHealth{}, false // Conflicting original observations at the same time.
		}
		// Each cohort retains its original facts. Prefer the latest usable
		// original observation, never lastUsed/read/source-refresh timestamps.
		if !matched || value.ObservedAtUnixMS > result.ObservedAtUnixMS {
			matched, result = true, value
		}
	}
	return result, matched
}
