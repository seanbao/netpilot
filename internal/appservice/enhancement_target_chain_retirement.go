package appservice

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/seanbao/netpilot/internal/routing"
)

// These identities describe a retained native selection edge, not display
// names or catalog-local ordinals. The trusted implementation retains the
// actual group/child objects and the monotonically changing native generation.
type RuntimeEnhancementNativeChainGeneration struct {
	ObjectIdentity, ChildIdentity string
	Generation                    uint64
}

type RuntimeEnhancementTargetNativeChainMetadata struct {
	AdapterChain []string
	Generations  []RuntimeEnhancementNativeChainGeneration
}

// Only the trusted composition wraps a private native chain. NativeCurrent is
// a bounded, pure check of its original objects, full selection generations,
// owner, publication, network and DNS custody. Metadata is descriptive only.
// A change followed by an ABA return must not make this handle current again.
type RuntimeEnhancementTargetNativeChainCustody interface {
	NativeCurrent() bool
	Metadata() RuntimeEnhancementTargetNativeChainMetadata
}

type runtimeScopedNativeChainCapture struct {
	custody  RuntimeEnhancementTargetNativeChainCustody
	metadata RuntimeEnhancementTargetNativeChainMetadata
}

type runtimeScopedTransferChainFence struct{ retired atomic.Uint32 }

// A guard can only narrow already authenticated evidence. It cannot authorize
// an allocation, reconstruct a trial, or register/renew a native budget.
type RuntimeEnhancementTransferChainGuard struct {
	private *runtimeScopedTransferChainGuard
}
type runtimeScopedTransferChainGuard struct {
	cache                             *runtimeEnhancementTargetLearningStore
	key                               runtimeEnhancementLearningKey
	lease                             *RuntimeEnhancementExecutionLease
	fence                             *runtimeScopedTransferChainFence
	createdAt, validUntil             int64
	comparisonIdentity, trialIdentity string
	captures                          map[string]runtimeScopedNativeChainCapture
}

type RuntimeEnhancementTransferChainGuardPath struct {
	CandidateIdentity string
	NativeChain       RuntimeEnhancementTargetNativeChainMetadata
}
type RuntimeEnhancementTransferChainGuardMetadata struct {
	ProfileID, RecordID                           string
	Target                                        routing.TargetIdentity
	Source                                        RuntimeEnhancementTargetCacheSource
	CreatedAtUnixMS, ValidUntilUnixMS             int64
	ComparisonIdentitySHA256, TrialIdentitySHA256 string
	Paths                                         []RuntimeEnhancementTransferChainGuardPath
}

// ValidUntilUnixMS lets a same-source publication discard expired guards
// without cloning and sorting every retained chain under a lock. A deadline
// alone cannot validate a branch or grant permission.
func (g *RuntimeEnhancementTransferChainGuard) ValidUntilUnixMS() int64 {
	if g == nil || g.private == nil {
		return 0
	}
	return g.private.validUntil
}

func (RuntimeEnhancementTransferChainGuard) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementTargetLearning
}
func (*RuntimeEnhancementTransferChainGuard) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementTargetLearning
}
func (g *RuntimeEnhancementTransferChainGuard) Metadata() RuntimeEnhancementTransferChainGuardMetadata {
	if g == nil || g.private == nil {
		return RuntimeEnhancementTransferChainGuardMetadata{}
	}
	p := g.private
	v := RuntimeEnhancementTransferChainGuardMetadata{ProfileID: p.key.Scope.ProfileID, RecordID: p.key.Scope.RecordID, Target: p.key.Target,
		Source: scopedTransferReadSource(p.key), CreatedAtUnixMS: p.createdAt, ValidUntilUnixMS: p.validUntil,
		ComparisonIdentitySHA256: p.comparisonIdentity, TrialIdentitySHA256: p.trialIdentity}
	for candidate, capture := range p.captures {
		v.Paths = append(v.Paths, RuntimeEnhancementTransferChainGuardPath{CandidateIdentity: candidate, NativeChain: cloneScopedNativeChainMetadata(capture.metadata)})
	}
	slices.SortFunc(v.Paths, func(a, b RuntimeEnhancementTransferChainGuardPath) int {
		return strings.Compare(a.CandidateIdentity, b.CandidateIdentity)
	})
	return v
}

// NativeChain returns only the original retained provenance handle, never an
// execution adapter. The trusted Native owner already constructed this object.
func (g *RuntimeEnhancementTransferChainGuard) NativeChain(candidate string) RuntimeEnhancementTargetNativeChainCustody {
	if g == nil || g.private == nil {
		return nil
	}
	return g.private.captures[candidate].custody
}

type RuntimeEnhancementTargetChainRetirement struct {
	Guard                              *RuntimeEnhancementTransferChainGuard
	CandidateIdentity, AttemptID, Kind string
	ObservedChain                      []string
	ObservedGenerations                []RuntimeEnhancementNativeChainGeneration
	ObservedAtUnixMS                   int64
}

// Current authenticates the actual sealed generation transition using the
// original native source custody, not the now-invalid preallocation chain.
// It must not call Core, refresh a source, probe, dial or mutate a native clock.
type RuntimeEnhancementTargetChainRetirementWitness interface {
	Current() bool
	Lease() *RuntimeEnhancementExecutionLease
	OriginalChainCustody() RuntimeEnhancementTargetNativeChainCustody
	Facts() RuntimeEnhancementTargetChainRetirement
}
type RuntimeEnhancementTargetChainRetirementResult struct {
	Accepted, Ignored int
	Settled           []bool
}

// Only inert descriptive history is stored. Neither a guard nor a native
// custody pointer is serialized. Every deadline belongs to the original cohort.
type runtimeScopedTransferChainRetirement struct {
	CandidateIdentity, AttemptID, Kind, ComparisonIdentitySHA256 string
	OriginalChain, ObservedChain                                 []string
	OriginalGenerations, ObservedGenerations                     []RuntimeEnhancementNativeChainGeneration
	ObservedAtUnixMS                                             int64
}

func cloneScopedNativeChainMetadata(m RuntimeEnhancementTargetNativeChainMetadata) RuntimeEnhancementTargetNativeChainMetadata {
	m.AdapterChain, m.Generations = slices.Clone(m.AdapterChain), slices.Clone(m.Generations)
	return m
}
func scopedNativeChainMetadataValid(m RuntimeEnhancementTargetNativeChainMetadata) bool {
	if len(m.AdapterChain) == 0 || len(m.AdapterChain) > 8 || len(m.Generations) > 8 ||
		len(m.Generations) < len(m.AdapterChain)-1 {
		return false
	}
	for _, name := range m.AdapterChain {
		if !runtimeCatalogBoundedText(name, 256) || strings.Contains(name, "://") {
			return false
		}
	}
	seen := map[string]bool{}
	for _, generation := range m.Generations {
		if !runtimeCatalogBoundedText(generation.ObjectIdentity, 256) || !runtimeCatalogBoundedText(generation.ChildIdentity, 256) ||
			strings.Contains(generation.ObjectIdentity, "://") || strings.Contains(generation.ChildIdentity, "://") || generation.Generation == 0 || seen[generation.ObjectIdentity] {
			return false
		}
		seen[generation.ObjectIdentity] = true
	}
	return true
}
func scopedNativeGenerationsAdvance(original, observed []RuntimeEnhancementNativeChainGeneration) bool {
	advanced := false
	for _, old := range original {
		for _, current := range observed {
			if old.ObjectIdentity != current.ObjectIdentity {
				continue
			}
			if current.Generation < old.Generation || current.Generation == old.Generation && current.ChildIdentity != old.ChildIdentity {
				return false
			}
			advanced = advanced || current.Generation > old.Generation
		}
	}
	return advanced
}
func scopedNativeChainCapture(c RuntimeEnhancementTargetNativeChainCustody) (capture runtimeScopedNativeChainCapture, ok bool) {
	return scopedNativeChainCaptureWithContext(context.Background(), c)
}

// Only an explicitly bounded preallocation caller may use the native-only
// context facet. Ordinary reads and established observation remain one-shot.
func scopedNativeCurrentWithContext(ctx context.Context, c interface{ NativeCurrent() bool }) bool {
	return scopedNativeCurrentWithContextObservation(ctx, c, nil)
}

func scopedNativeCurrentWithContextObservation(ctx context.Context, c interface{ NativeCurrent() bool }, observation *runtimeTicketContextObservation) bool {
	if ctx == nil || observedRuntimeTicketContextErr(ctx, observation) != nil {
		return false
	}
	if _, bounded := ctx.Deadline(); bounded {
		if contextual, ok := c.(interface {
			NativeCurrentWithContextFor(context.Context, interface{ NativeCurrent() bool }) bool
		}); ok {
			return contextual.NativeCurrentWithContextFor(ctx, c) && observedRuntimeTicketContextErr(ctx, observation) == nil
		}
	}
	return c.NativeCurrent()
}

func scopedNativeChainCaptureWithContext(ctx context.Context, c RuntimeEnhancementTargetNativeChainCustody) (capture runtimeScopedNativeChainCapture, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	if c == nil || reflect.ValueOf(c).Kind() != reflect.Pointer || reflect.ValueOf(c).IsNil() || !scopedNativeCurrentWithContext(ctx, c) {
		return capture, false
	}
	m := cloneScopedNativeChainMetadata(c.Metadata())
	return runtimeScopedNativeChainCapture{custody: c, metadata: m}, scopedNativeChainMetadataValid(m) && scopedNativeCurrentWithContext(ctx, c)
}
func scopedNativeChainCaptureCurrent(c runtimeScopedNativeChainCapture) (ok bool) {
	return scopedNativeChainCaptureCurrentWithContext(context.Background(), c)
}
func scopedNativeChainCaptureCurrentWithContext(ctx context.Context, c runtimeScopedNativeChainCapture) (ok bool) {
	return scopedNativeChainCaptureCurrentWithContextObservation(ctx, c, nil)
}

func scopedNativeChainCaptureCurrentWithContextObservation(ctx context.Context, c runtimeScopedNativeChainCapture, observation *runtimeTicketContextObservation) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return c.custody != nil && scopedNativeCurrentWithContextObservation(ctx, c.custody, observation) && sameScopedSelectionChainMetadata(c.metadata, c.custody.Metadata())
}
func sameScopedNativeChainCustody(a, b RuntimeEnhancementTargetNativeChainCustody) bool {
	if a == nil || b == nil || reflect.TypeOf(a) != reflect.TypeOf(b) {
		return false
	}
	v := reflect.ValueOf(a)
	return v.Kind() == reflect.Pointer && !v.IsNil() && v.Pointer() == reflect.ValueOf(b).Pointer()
}
func sameScopedNativeChainCustodyOrNil(a, b RuntimeEnhancementTargetNativeChainCustody) bool {
	return a == nil && b == nil || sameScopedNativeChainCustody(a, b)
}
func scopedChainRetirementWitnessCurrent(w RuntimeEnhancementTargetChainRetirementWitness) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return w != nil && w.Current()
}
func scopedChainRetirementWitnessFacts(w RuntimeEnhancementTargetChainRetirementWitness) (facts RuntimeEnhancementTargetChainRetirement, lease *RuntimeEnhancementExecutionLease, original RuntimeEnhancementTargetNativeChainCustody, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	if w == nil {
		return
	}
	facts, lease, original = w.Facts(), w.Lease(), w.OriginalChainCustody()
	if len(facts.ObservedChain) > 8 || len(facts.ObservedGenerations) > 8 {
		return
	}
	facts.ObservedChain, facts.ObservedGenerations = slices.Clone(facts.ObservedChain), slices.Clone(facts.ObservedGenerations)
	ok = true
	return
}

type runtimeScopedChainRetirementAccepted struct {
	facts    RuntimeEnhancementTargetChainRetirement
	lease    *RuntimeEnhancementExecutionLease
	original RuntimeEnhancementTargetNativeChainCustody
}

func scopedChainRetirementAcceptedCurrent(w RuntimeEnhancementTargetChainRetirementWitness, row runtimeScopedChainRetirementAccepted) bool {
	if !scopedChainRetirementWitnessCurrent(w) {
		return false
	}
	facts, lease, original, ok := scopedChainRetirementWitnessFacts(w)
	return ok && lease != nil && lease == row.lease && sameScopedNativeChainCustody(original, row.original) &&
		facts.Guard == row.facts.Guard && facts.CandidateIdentity == row.facts.CandidateIdentity && facts.AttemptID == row.facts.AttemptID &&
		facts.Kind == row.facts.Kind && facts.ObservedAtUnixMS == row.facts.ObservedAtUnixMS && slices.Equal(facts.ObservedChain, row.facts.ObservedChain) &&
		slices.Equal(facts.ObservedGenerations, row.facts.ObservedGenerations) && lease.ObservationCurrent()
}

func scopedTransferChainWithdrawn(e runtimeEnhancementTargetLearningEntry) bool {
	return e.chainFence != nil && e.chainFence.retired.Load() != 0 || e.transfer != nil && len(e.transfer.ChainRetirements) != 0
}
func scopedTransferNativeChainCustodyCurrent(e runtimeEnhancementTargetLearningEntry) bool {
	return scopedTransferNativeChainCustodyCurrentWithContext(context.Background(), e)
}
func scopedTransferNativeChainCustodyCurrentWithContext(ctx context.Context, e runtimeEnhancementTargetLearningEntry) bool {
	for _, capture := range e.chainCaptures {
		if !scopedNativeChainCaptureCurrentWithContext(ctx, capture) {
			return false
		}
	}
	return true
}
func scopedTransferCandidateChainWithdrawn(e runtimeEnhancementTargetLearningEntry, candidate string) bool {
	for i, c := range e.candidates {
		if c.Identity == candidate && e.chainFence != nil && e.chainFence.retired.Load()&(1<<uint(i)) != 0 {
			return true
		}
	}
	return e.transfer != nil && slices.ContainsFunc(e.transfer.ChainRetirements, func(r runtimeScopedTransferChainRetirement) bool { return r.CandidateIdentity == candidate })
}

// A fresh ordinary stream can independently observe a changed generation.
// Keep that real withdrawal even if display names returned to the same leaf.
// This only retires the original cohort; it never rebuilds credit from samples.
func retainScopedNativeChainCapture(e runtimeEnhancementTargetLearningEntry, facts RuntimeEnhancementTargetOutcome, capture runtimeScopedNativeChainCapture) runtimeEnhancementTargetLearningEntry {
	if original, exists := e.chainCaptures[facts.CandidateIdentity]; exists && !reflect.DeepEqual(original.metadata, capture.metadata) {
		retirement := scopedChainRetirementFromFacts(RuntimeEnhancementTargetChainRetirement{CandidateIdentity: facts.CandidateIdentity,
			AttemptID: facts.AttemptID, Kind: "dial_traversal", ObservedChain: capture.metadata.AdapterChain, ObservedGenerations: capture.metadata.Generations,
			ObservedAtUnixMS: facts.ObservedAtUnixMS}, original, "")
		if scopedChainRetirementValid(retirement, e) && !slices.ContainsFunc(e.transfer.ChainRetirements, func(r runtimeScopedTransferChainRetirement) bool {
			return r.CandidateIdentity == facts.CandidateIdentity
		}) {
			e.transfer.ChainRetirements = append(e.transfer.ChainRetirements, retirement)
			for index, candidate := range e.candidates {
				if candidate.Identity == facts.CandidateIdentity {
					e.chainFence.retired.Or(1 << uint(index))
				}
			}
		}
		return e
	}
	next := make(map[string]runtimeScopedNativeChainCapture, len(e.chainCaptures)+1)
	for candidate, original := range e.chainCaptures {
		next[candidate] = original
	}
	next[facts.CandidateIdentity] = capture
	e.chainCaptures = next
	return e
}

func (p *runtimeEnhancementTargetLearner) scopedTransferChainGuard(key runtimeEnhancementLearningKey, lease *RuntimeEnhancementExecutionLease, e runtimeEnhancementTargetLearningEntry, comparison string) *RuntimeEnhancementTransferChainGuard {
	if e.transfer == nil || !e.transferAuthenticated || e.chainFence == nil || scopedTransferChainWithdrawn(e) {
		return nil
	}
	captures := map[string]runtimeScopedNativeChainCapture{}
	for candidate, capture := range e.chainCaptures {
		if scopedNativeChainCaptureCurrent(capture) {
			captures[candidate] = capture
		}
	}
	if len(captures) == 0 {
		return nil
	}
	return &RuntimeEnhancementTransferChainGuard{private: &runtimeScopedTransferChainGuard{cache: p.cache, key: key, lease: lease, fence: e.chainFence,
		createdAt: e.transfer.Decision.CreatedUnixMS, validUntil: e.transfer.Decision.ValidUntilUnixMS,
		comparisonIdentity: comparison, trialIdentity: e.transfer.OpaqueIdentitySHA256, captures: captures}}
}

func scopedChainRetirementFromFacts(f RuntimeEnhancementTargetChainRetirement, original runtimeScopedNativeChainCapture, comparison string) runtimeScopedTransferChainRetirement {
	return runtimeScopedTransferChainRetirement{CandidateIdentity: f.CandidateIdentity, AttemptID: f.AttemptID, Kind: f.Kind, ComparisonIdentitySHA256: comparison,
		OriginalChain: slices.Clone(original.metadata.AdapterChain), ObservedChain: slices.Clone(f.ObservedChain), OriginalGenerations: slices.Clone(original.metadata.Generations),
		ObservedGenerations: slices.Clone(f.ObservedGenerations), ObservedAtUnixMS: f.ObservedAtUnixMS}
}

func scopedChainRetirementValid(r runtimeScopedTransferChainRetirement, e runtimeEnhancementTargetLearningEntry) bool {
	if e.transfer == nil || r.ObservedAtUnixMS < e.transfer.Decision.CreatedUnixMS || r.ObservedAtUnixMS >= e.transfer.Decision.ValidUntilUnixMS ||
		!runtimeCatalogBoundedText(r.CandidateIdentity, 256) || !runtimeCatalogBoundedText(r.AttemptID, 256) || r.Kind != "unwrap" && r.Kind != "dial_traversal" ||
		r.ComparisonIdentitySHA256 != "" && !validConfigurationRevision(r.ComparisonIdentitySHA256) ||
		!scopedNativeChainMetadataValid(RuntimeEnhancementTargetNativeChainMetadata{r.OriginalChain, r.OriginalGenerations}) ||
		!scopedNativeChainMetadataValid(RuntimeEnhancementTargetNativeChainMetadata{r.ObservedChain, r.ObservedGenerations}) ||
		!scopedNativeGenerationsAdvance(r.OriginalGenerations, r.ObservedGenerations) {
		return false
	}
	for i, candidate := range e.candidates {
		if candidate.Identity == r.CandidateIdentity {
			return slices.ContainsFunc(e.transfer.Decision.Samples, func(s runtimeTransferSample) bool {
				return s.Path == e.paths[i] && slices.Equal(s.AdapterChain, r.OriginalChain)
			})
		}
	}
	return false
}

// RetireTransferChains settles only authentic restrictions on the exact
// original target/cohort. It never publishes a route or grants new credit.
// Settled is per original row; Accepted or Current=false is not a durable ACK.
func (l *RuntimeEnhancementTargetLearner) RetireTransferChains(ctx context.Context, witnesses []RuntimeEnhancementTargetChainRetirementWitness) (RuntimeEnhancementTargetChainRetirementResult, error) {
	result := RuntimeEnhancementTargetChainRetirementResult{}
	if ctx == nil || ctx.Err() != nil || l == nil || l.private == nil || len(witnesses) > 64 {
		return result, ErrRuntimeEnhancementTargetLearning
	}
	result.Settled = make([]bool, len(witnesses))
	p := l.private
	if !p.cache.mu.TryLock() {
		return result, scopedWriterContention(ctx)
	}
	defer p.cache.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, runtimeEnhancementCollectionBudget)
	defer cancel()
	now := p.clock().UnixMilli()
	previous := p.cache.view.Load()
	if previous == nil || now < previous.observedAt {
		return result, ErrRuntimeEnhancementTargetLearning
	}
	next := previous.successor(previous.observedAt)
	accepted := map[int]runtimeScopedChainRetirementAccepted{}
	changed := false
	for i, witness := range witnesses {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if !scopedChainRetirementWitnessCurrent(witness) {
			result.Ignored++
			continue
		}
		facts, lease, originalCustody, readable := scopedChainRetirementWitnessFacts(witness)
		if !readable || facts.Guard == nil || facts.Guard.private == nil || lease == nil || facts.Guard.private.lease != lease || !lease.ObservationCurrent() {
			result.Ignored++
			continue
		}
		guard := facts.Guard.private
		entry, exists := next.entries[guard.key]
		original, captured := guard.captures[facts.CandidateIdentity]
		if !exists || !captured || guard.cache != p.cache || entry.transfer == nil ||
			guard.createdAt != entry.transfer.Decision.CreatedUnixMS || guard.validUntil != entry.transfer.Decision.ValidUntilUnixMS ||
			guard.trialIdentity != entry.transfer.OpaqueIdentitySHA256 || facts.ObservedAtUnixMS > now || now >= guard.validUntil ||
			!sameScopedNativeChainCustody(original.custody, originalCustody) {
			result.Ignored++
			continue
		}
		retirement := scopedChainRetirementFromFacts(facts, original, guard.comparisonIdentity)
		if !scopedChainRetirementValid(retirement, entry) || !scopedChainRetirementWitnessCurrent(witness) {
			result.Ignored++
			continue
		}
		found := false
		for _, old := range entry.transfer.ChainRetirements {
			if old.CandidateIdentity == retirement.CandidateIdentity {
				found = true
				if !reflect.DeepEqual(old, retirement) {
					captured = false
				}
			}
		}
		if !captured {
			result.Ignored++
			continue
		}
		if guard.fence != entry.chainFence {
			// A real installed-but-uncertain commit drops all private view
			// custody. After actual durability repair, the original sealed
			// row may acknowledge ONLY its exact already durable withdrawal.
			// This does not install the guard, restore any authentication bit,
			// reconstruct a trial or permit a fresh retirement from raw JSON.
			if !found || entry.chainFence != nil || entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || len(entry.chainCaptures) != 0 {
				result.Ignored++
				continue
			}
		}
		// Restrict the existing shared RAM handles before the durable write.
		// Rollback never undoes this fail-safe or restores original trial credit.
		for index, candidate := range entry.candidates {
			if candidate.Identity == facts.CandidateIdentity {
				guard.fence.retired.Or(1 << uint(index))
			}
		}
		if entry.trial != nil {
			entry.trial.private.suspended.Store(true)
		}
		if !found {
			entry.transfer = cloneScopedTransferState(entry.transfer)
			entry.transfer.ChainRetirements = append(entry.transfer.ChainRetirements, retirement)
			entry.openingRevision = nil
			next.entries[guard.key] = entry
			changed = true
		}
		accepted[i] = runtimeScopedChainRetirementAccepted{facts: facts, lease: lease, original: originalCustody}
		result.Accepted++
	}
	if len(accepted) == 0 {
		return result, nil
	}
	for i, row := range accepted {
		if ctx.Err() != nil || !scopedChainRetirementAcceptedCurrent(witnesses[i], row) {
			return RuntimeEnhancementTargetChainRetirementResult{Settled: result.Settled}, ErrRuntimeEnhancementTargetLearning
		}
	}
	if changed {
		next.observedAt = now
		if err := persistRuntimeEnhancementTargetLearningView(ctx, p.collection.private.store, p.cache, next); err != nil {
			return RuntimeEnhancementTargetChainRetirementResult{Settled: result.Settled}, err
		}
	}
	// The raw withdrawal is durable even if the final native check loses its
	// source. Its exact RAM restriction remains; unrelated targets are intact.
	p.cache.view.Store(next)
	for i, row := range accepted {
		if ctx.Err() == nil && scopedChainRetirementAcceptedCurrent(witnesses[i], row) {
			result.Settled[i] = true
		}
	}
	return result, nil
}
