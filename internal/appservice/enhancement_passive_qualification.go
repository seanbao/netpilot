package appservice

import (
	"encoding/json"
	"slices"
	"sort"

	"github.com/seanbao/netpilot/internal/routing"
)

// A versioned historical qualification of exact passive facts validated before
// its commit. It carries no native delivery acknowledgment, live source,
// receipt, comparison, transfer or trial capability. A later lost ACK fence does
// not erase that history; reuse requires fresh revalidated consent and trusted
// stable scope/branch semantics in resumedPassiveHealth.
type runtimeScopedPassiveQualification struct {
	Version           uint32   `json:"version"`
	ObservedAtUnixMS  int64    `json:"observed_at_unix_ms"`
	QualifiedAtUnixMS int64    `json:"qualified_at_unix_ms"`
	EventSHA256       []string `json:"event_sha256"`
	BindingSHA256     string   `json:"binding_sha256"`
}

// The reducer already bounds the complete snapshot. Do not impose a smaller
// certificate-only budget that could reject an otherwise legal observation.
const maxScopedPassiveQualifiedEvents = routing.MaxTargetEvidenceEntries * routing.MaxTargetEvidencePerEntry

func passiveObservationSHA256(event routing.TargetObservation) string {
	raw, _ := json.Marshal(event)
	return "sha256:" + sha256Hex(raw)
}
func passiveQualificationBinding(key runtimeEnhancementLearningKey, candidates []routing.ScopedNativeRankCandidate, snapshot routing.TargetEvidenceSnapshot, q runtimeScopedPassiveQualification) string {
	q.BindingSHA256 = ""
	// Bind the exact original reducer policy and stable scope/path metadata.
	// Later raw observations and diagnostic/read times cannot renew this proof.
	raw, _ := json.Marshal(struct {
		Domain        string
		Key           runtimeEnhancementLearningKey
		Candidates    []routing.ScopedNativeRankCandidate
		SchemaVersion uint32
		Scope         routing.TargetEvidenceScope
		ScopeEpoch    uint64
		Limits        routing.TargetEvidenceLimits
		Paths         []routing.BoundPathRef
		Proof         runtimeScopedPassiveQualification
	}{"netpilot-qualified-passive-facts-v1", key, candidates, snapshot.SchemaVersion, snapshot.Scope, snapshot.ScopeEpoch, snapshot.Limits, snapshot.Paths, q})
	return "sha256:" + sha256Hex(raw)
}
func validPassiveQualification(key runtimeEnhancementLearningKey, candidates []routing.ScopedNativeRankCandidate, snapshot routing.TargetEvidenceSnapshot, q *runtimeScopedPassiveQualification) bool {
	if q == nil || q.Version != 1 || q.ObservedAtUnixMS <= 0 || q.QualifiedAtUnixMS < q.ObservedAtUnixMS || len(q.EventSHA256) == 0 || len(q.EventSHA256) > maxScopedPassiveQualifiedEvents ||
		!validConfigurationRevision(key.Scope.Network.StableUnderlaySHA256) || key.RuleProviderSemanticSHA256 != "" && !validConfigurationRevision(key.RuleProviderSemanticSHA256) || q.BindingSHA256 != passiveQualificationBinding(key, candidates, snapshot, *q) {
		return false
	}
	for _, candidate := range candidates {
		if !validConfigurationRevision(candidate.SemanticSHA256) {
			return false
		}
	}
	for i, digest := range q.EventSHA256 {
		if !validConfigurationRevision(digest) || i > 0 && q.EventSHA256[i-1] >= digest {
			return false
		}
	}
	return true
}

// Query metadata is not a provider attestation. Join it to the exact current
// trusted captured rule, including provider presence when its digest is unknown.
func (p *runtimeEnhancementTargetLearner) passiveRuleContextKnown(key runtimeEnhancementLearningKey) bool {
	rows := p.collection.private.catalog.NativeRules
	if uint64(key.BindingOrdinal) >= uint64(len(rows)) {
		return false
	}
	row := rows[key.BindingOrdinal]
	if !row.RuleDescriptorKnown || row.BindingOrdinal != key.BindingOrdinal || row.RuleSpace != key.RuleSpace || row.RuleFingerprint != key.RuleFingerprint || row.OriginalAdapter != key.OriginalAdapter {
		return false
	}
	provider := false
	for _, dep := range row.Dependencies {
		if dep.Kind == routing.RouteDependencyRuleProvider {
			provider = true
			if !dep.Available {
				return false
			}
		}
	}
	return row.RuleProviderSemanticSHA256 == key.RuleProviderSemanticSHA256 && (!provider && key.RuleProviderSemanticSHA256 == "" || provider && validConfigurationRevision(key.RuleProviderSemanticSHA256))
}

func collectPassiveQualificationEvents(events map[runtimeEnhancementLearningKey]map[routing.TargetObservation]bool, key runtimeEnhancementLearningKey, snapshot routing.TargetEvidenceSnapshot, attempt string) {
	if events[key] == nil {
		events[key] = make(map[routing.TargetObservation]bool)
	}
	for _, record := range snapshot.Records {
		for _, event := range record.Events {
			if event.Source == routing.TargetEvidencePassive && (event.RequestID == attempt || event.RequestID == attempt+":target_tcp_connected") {
				events[key][event] = true
			}
		}
	}
}

func collectPassiveQualificationEvent(events map[runtimeEnhancementLearningKey]map[routing.TargetObservation]bool, key runtimeEnhancementLearningKey, snapshot routing.TargetEvidenceSnapshot, original routing.TargetObservation) {
	for _, record := range snapshot.Records {
		for _, retained := range record.Events {
			admission := retained.CoreAdmission
			plain := retained
			plain.CoreAdmission = routing.TargetColdAdmission{}
			if plain == original && admission.TargetEpoch == record.TargetEpoch && admission.TargetEpoch != 0 &&
				admission.SourcePlanIdentitySHA256 == original.PlanIdentitySHA256 && admission.SourcePlanGeneration == original.PlanGeneration {
				if events[key] == nil {
					events[key] = make(map[routing.TargetObservation]bool)
				}
				events[key][retained] = true
			}
		}
	}
}

// Linearization: the first raw transaction AND all original final witness/
// source checks succeeded. This second bounded Store transaction certifies only
// those exact facts. It never certifies the whole entry or renews event times.
// Failure leaves the first raw write diagnostic, with no published new proof/ACK.
func (p *runtimeEnhancementTargetLearner) persistPassiveQualifications(writer *learningWriter, next *runtimeEnhancementTargetLearningView,
	events map[runtimeEnhancementLearningKey]map[routing.TargetObservation]bool, sources map[runtimeEnhancementLearningKey]RuntimeEnhancementTargetQuery, qualifiedAt int64) (persisted bool, err error) {
	changed := false
	previous := make(map[runtimeEnhancementLearningKey]*runtimeScopedPassiveQualification)
	defer func() {
		if err != nil {
			for key, old := range previous {
				entry := next.entries[key]
				entry.passiveQualification = old
				next.entries[key] = entry
			}
		}
	}()
	for key, eligible := range events {
		entry, exists := next.entries[key]
		if !exists || !p.passiveRuleContextKnown(key) || !validConfigurationRevision(key.Scope.Network.StableUnderlaySHA256) {
			continue
		}
		known := true
		for _, candidate := range entry.candidates {
			known = known && validConfigurationRevision(candidate.SemanticSHA256)
		}
		if !known {
			continue
		}
		old := entry.passiveQualification
		allowed := make(map[string]bool)
		observed := int64(0)
		if validPassiveQualification(key, entry.candidates, entry.snapshot, old) {
			for _, digest := range old.EventSHA256 {
				allowed[digest] = true
			}
		}
		hashes := []string{}
		for _, record := range entry.snapshot.Records {
			for _, event := range record.Events {
				digest := passiveObservationSHA256(event)
				if event.Source == routing.TargetEvidencePassive && (allowed[digest] || eligible[event]) {
					hashes = append(hashes, digest)
					if event.ObservedAtUnixMS > observed {
						observed = event.ObservedAtUnixMS
					}
				}
			}
		}
		if len(hashes) == 0 {
			continue
		}
		sort.Strings(hashes)
		hashes = slices.Compact(hashes)
		proof := &runtimeScopedPassiveQualification{Version: 1, ObservedAtUnixMS: observed, QualifiedAtUnixMS: qualifiedAt, EventSHA256: hashes}
		proof.BindingSHA256 = passiveQualificationBinding(key, entry.candidates, entry.snapshot, *proof)
		if !validPassiveQualification(key, entry.candidates, entry.snapshot, proof) {
			return false, ErrRuntimeEnhancementTargetLearning
		}
		previous[key] = old
		entry.passiveQualification = proof
		entry.confirmSiblingOpening(eligible, qualifiedAt)
		next.entries[key] = entry
		if query, ok := sources[key]; ok {
			if row, ok := p.confirmInteraction(writer.ctx, key, query, entry, eligible, qualifiedAt, next); ok {
				writer.interactions = append(writer.interactions, interactionWrite{row: row, key: key})
			}
		}
		changed = true
	}
	if !changed {
		return false, nil
	}
	defer func() { writer.interactions = nil }()
	if err := writer.persist(p.collection.private.store, p.cache, next); err != nil {
		return false, err
	}
	return true, nil
}

func qualifiedPassiveSnapshot(key runtimeEnhancementLearningKey, entry runtimeEnhancementTargetLearningEntry) (routing.TargetEvidenceSnapshot, bool) {
	if !validPassiveQualification(key, entry.candidates, entry.snapshot, entry.passiveQualification) {
		return routing.TargetEvidenceSnapshot{}, false
	}
	allowed := make(map[string]bool)
	for _, digest := range entry.passiveQualification.EventSHA256 {
		allowed[digest] = true
	}
	snapshot := entry.snapshot
	snapshot.Records = nil
	for _, record := range entry.snapshot.Records {
		events := []routing.TargetObservation{}
		for _, event := range record.Events {
			if event.Source == routing.TargetEvidencePassive && allowed[passiveObservationSHA256(event)] {
				events = append(events, event)
			}
		}
		if len(events) > 0 {
			record.Events = events
			snapshot.Records = append(snapshot.Records, record)
		}
	}
	return snapshot, len(snapshot.Records) > 0
}
