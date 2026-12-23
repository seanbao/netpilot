package mihomo

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

type scopedEnhancementNativeChainCustody struct {
	session *ScopedEnhancementExecution
	native  *tunnel.RouteScopedNativeChainCustody
}

func (*scopedEnhancementNativeChainCustody) MarshalJSON() ([]byte, error) {
	return nil, ErrScopedEnhancementUnavailable
}

func (c *scopedEnhancementNativeChainCustody) NativeCurrent() bool {
	return c != nil && c.session != nil && c.native != nil && c.session.observationNativeCurrent() && c.native.NativeCurrent()
}

func (c *scopedEnhancementNativeChainCustody) NativeCurrentWithContextFor(ctx context.Context, original interface{ NativeCurrent() bool }) bool {
	if ctx == nil || ctx.Err() != nil {
		return false
	}
	if original != c {
		return original.NativeCurrent()
	}
	return c != nil && c.session != nil && c.native != nil && c.session.observationNativeCurrentWithContext(ctx) && c.native.NativeCurrentContext(ctx)
}

func (c *scopedEnhancementNativeChainCustody) Metadata() appservice.RuntimeEnhancementTargetNativeChainMetadata {
	if c == nil || c.native == nil {
		return appservice.RuntimeEnhancementTargetNativeChainMetadata{}
	}
	f := c.native.Metadata()
	m := appservice.RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: f.AdapterChain}
	for _, g := range f.Generations {
		m.Generations = append(m.Generations, appservice.RuntimeEnhancementNativeChainGeneration{ObjectIdentity: g.ObjectIdentity, ChildIdentity: g.ChildIdentity, Generation: g.Generation})
	}
	return m
}

// This page-only fence can deny an already observed sample, never establish
// lifecycle, permission or execution authority. The enclosing original source
// read still checks operations/state before publishing a current observation.
type scopedNativeChainPageFence struct {
	custody  *scopedEnhancementNativeChainCustody
	owner    *routeAuthorityOwner
	dns      *dnsCaptureState
	source   ruleauthority.Source
	metadata appservice.RuntimeEnhancementTargetNativeChainMetadata
}

func (*scopedNativeChainPageFence) MarshalJSON() ([]byte, error) {
	return nil, ErrScopedEnhancementUnavailable
}
func (*scopedNativeChainPageFence) UnmarshalJSON([]byte) error {
	return ErrScopedEnhancementUnavailable
}

func (f *scopedNativeChainPageFence) PageCurrent() bool {
	return f.pageCurrent(nil)
}

func (f *scopedNativeChainPageFence) pageCurrent(ctx context.Context) (current bool) {
	defer func() {
		if recover() != nil {
			current = false
		}
	}()
	if f == nil || f.custody == nil || f.owner == nil || f.dns == nil ||
		f.custody.session == nil || f.custody.native == nil || f.custody.session.owner != f.owner ||
		f.custody.session.dns != f.dns || f.custody.session.facts.Source != f.source ||
		currentRouteAuthorityOwner.Load() != f.owner || f.dns.revoked.Load() || !ruleauthority.IsCurrent(f.source) {
		return false
	}
	// NativeCurrent here is the existing native-only non-refreshing try-read,
	// not Mobile custody.NativeCurrent or a Core lease/source validator.
	if ctx == nil {
		current = f.custody.native.NativeCurrent()
	} else {
		current = f.custody.native.NativeCurrentContext(ctx)
	}
	return current && reflect.DeepEqual(f.custody.Metadata(), f.metadata) &&
		currentRouteAuthorityOwner.Load() == f.owner && !f.dns.revoked.Load() && ruleauthority.IsCurrent(f.source)
}

func cloneScopedPageChainMetadata(m appservice.RuntimeEnhancementTargetNativeChainMetadata) appservice.RuntimeEnhancementTargetNativeChainMetadata {
	m.AdapterChain = slices.Clone(m.AdapterChain)
	m.Generations = slices.Clone(m.Generations)
	return m
}

// The exact opaque handle may belong to an earlier same-source metadata
// capture. Pointer equality to the newly installed session would incorrectly
// discard its original sidecar. Owner/DNS/source/scope must still join exactly.
func scopedPageSampleChain(ctx context.Context, session *ScopedEnhancementExecution, req appservice.RuntimeEnhancementTargetTransferCurrentRequest,
	sample appservice.RuntimeEnhancementTargetChainPageRequest) (observed appservice.RuntimeEnhancementTargetChainPageObservation) {
	defer func() {
		if recover() != nil {
			observed.Current, observed.Fence = nil, nil
		}
	}()
	if len(sample.Metadata.AdapterChain) == 0 || len(sample.Metadata.AdapterChain) > 8 || len(sample.Metadata.Generations) > 8 {
		return observed
	}
	observed.Custody, observed.Metadata = sample.Custody, cloneScopedPageChainMetadata(sample.Metadata)
	custody, ok := sample.Custody.(*scopedEnhancementNativeChainCustody)
	if !ok || custody == nil || custody.native == nil || custody.session == nil || session == nil || session.owner == nil || session.dns == nil ||
		custody.session.owner != session.owner || custody.session.dns != session.dns || custody.session.facts.Source != session.facts.Source ||
		!scopedTransferCurrentSessionMatches(custody.session, req) || ctx == nil || ctx.Err() != nil ||
		!reflect.DeepEqual(custody.Metadata(), sample.Metadata) {
		return observed
	}
	fence := &scopedNativeChainPageFence{custody: custody, owner: session.owner, dns: session.dns,
		source: session.facts.Source, metadata: cloneScopedPageChainMetadata(sample.Metadata)}
	if !fence.pageCurrent(ctx) || ctx.Err() != nil {
		return observed // Busy, unsupported or changed remains unknown, not false.
	}
	current := true
	observed.Current, observed.Fence = &current, fence
	return observed
}

type scopedEnhancementChainRetirement struct {
	session            *ScopedEnhancementExecution
	lease              *appservice.RuntimeEnhancementExecutionLease
	original, observed *scopedEnhancementNativeChainCustody
	facts              appservice.RuntimeEnhancementTargetChainRetirement
	settled            atomic.Bool
}

type scopedEnhancementRetainedChainGuard struct {
	guard *appservice.RuntimeEnhancementTransferChainGuard
	lease *appservice.RuntimeEnhancementExecutionLease
}

var scopedChainRetirementSequence atomic.Uint64

func (*scopedEnhancementChainRetirement) MarshalJSON() ([]byte, error) {
	return nil, ErrScopedEnhancementUnavailable
}
func (w *scopedEnhancementChainRetirement) Current() bool {
	return w != nil && w.session != nil && w.original != nil && w.observed != nil && w.original.session != nil &&
		w.observed.session == w.session && w.original.session.owner == w.session.owner && w.original.session.dns == w.session.dns &&
		w.original.session.facts.Source == w.session.facts.Source && w.original.session.observationNativeCurrent() &&
		w.session.observationNativeCurrent() && w.observed.native.TransitionFrom(w.original.native)
}
func (w *scopedEnhancementChainRetirement) Lease() *appservice.RuntimeEnhancementExecutionLease {
	return w.lease
}
func (w *scopedEnhancementChainRetirement) OriginalChainCustody() appservice.RuntimeEnhancementTargetNativeChainCustody {
	return w.original
}
func (w *scopedEnhancementChainRetirement) Facts() appservice.RuntimeEnhancementTargetChainRetirement {
	f := w.facts
	f.ObservedChain = append([]string(nil), f.ObservedChain...)
	f.ObservedGenerations = append([]appservice.RuntimeEnhancementNativeChainGeneration(nil), f.ObservedGenerations...)
	return f
}

func (s *ScopedEnhancementExecution) retainScopedChainGuard(r tunnel.RouteResolution, guard *appservice.RuntimeEnhancementTransferChainGuard, now int64) {
	target, err := routeResolutionTarget(r, now)
	if err != nil || guard == nil || !s.chainMu.TryLock() {
		return
	}
	defer s.chainMu.Unlock()
	if s.chainGuards == nil {
		s.chainGuards = make(map[routing.TargetIdentity]scopedEnhancementRetainedChainGuard)
	}
	if len(s.chainGuards) < MaxScopedEnhancementTCPOutcomeQueue || s.chainGuards[target.Identity].guard != nil {
		s.chainGuards[target.Identity] = scopedEnhancementRetainedChainGuard{guard, s.lease}
	}
}

// A metadata recapture with the same real source keeps original chain guards
// and their original lease. It cannot renew comparison/trial issuance or revive
// retired credit. Other records, owners and network/DNS sources never join.
func inheritScopedChainGuards(next, previous *ScopedEnhancementExecution) bool {
	if next == nil || previous == nil || next.facts.RecordID != previous.facts.RecordID || next.facts.RecordSHA256 != previous.facts.RecordSHA256 ||
		next.facts.ScopeSHA256 != previous.facts.ScopeSHA256 || next.facts.Source != previous.facts.Source || next.owner != previous.owner || next.dns != previous.dns {
		return true
	}
	if !previous.chainMu.TryRLock() {
		return false
	}
	defer previous.chainMu.RUnlock()
	now := time.Now().UnixMilli()
	for target, retained := range previous.chainGuards {
		if retained.guard.ValidUntilUnixMS() > now {
			if next.chainGuards == nil {
				next.chainGuards = make(map[routing.TargetIdentity]scopedEnhancementRetainedChainGuard, len(previous.chainGuards))
			}
			next.chainGuards[target] = retained
		}
	}
	return true
}

func (s *ScopedEnhancementExecution) observeScopedChainTransitions(r tunnel.RouteResolution, selections []*tunnel.RouteScopedSelection, now int64) bool {
	target, err := routeResolutionTarget(r, now)
	if err != nil || !s.chainMu.TryRLock() {
		return false
	}
	retained := s.chainGuards[target.Identity]
	guard := retained.guard
	s.chainMu.RUnlock()
	if guard == nil {
		return true
	}
	for _, selection := range selections {
		observed, admitted := selection.ObservationCustody().(*scopedEnhancementNativeChainCustody)
		if !admitted {
			continue
		}
		candidate := selection.CandidateIdentity()
		original, _ := guard.NativeChain(candidate).(*scopedEnhancementNativeChainCustody)
		m := observed.Metadata()
		// A new immediate member has another candidate UUID. Only an actual
		// generation advance on the same retained group can retire the old one.
		if original == nil && selection.AutomaticGroupVersion() != "" && len(m.Generations) > 0 {
			for _, path := range guard.Metadata().Paths {
				g := path.NativeChain.Generations
				if len(g) != 0 && g[0].ObjectIdentity == m.Generations[0].ObjectIdentity && g[0].Generation < m.Generations[0].Generation {
					candidate = path.CandidateIdentity
					original, _ = guard.NativeChain(candidate).(*scopedEnhancementNativeChainCustody)
					break
				}
			}
		}
		if original == nil || !observed.native.TransitionFrom(original.native) {
			continue
		}

		w := &scopedEnhancementChainRetirement{session: s, lease: retained.lease, original: original, observed: observed,
			facts: appservice.RuntimeEnhancementTargetChainRetirement{Guard: guard, CandidateIdentity: candidate,
				AttemptID: fmt.Sprintf("native-scoped-chain-v1:%d", scopedChainRetirementSequence.Add(1)), Kind: "unwrap",
				ObservedChain: m.AdapterChain, ObservedGenerations: m.Generations, ObservedAtUnixMS: now}}
		if !w.Current() || !scopedTCPOutcomeQueue.mu.TryLock() {
			return false
		}
		if scopedEnhancementOutcomeQueueLengthLocked() >= MaxScopedEnhancementTCPOutcomeQueue {
			scopedTCPOutcomeQueue.mu.Unlock()
			return false
		}
		duplicate := false
		for _, old := range scopedTCPOutcomeQueue.retirements {
			duplicate = duplicate || old.facts.Guard == guard && old.facts.CandidateIdentity == w.facts.CandidateIdentity
		}
		if !duplicate {
			scopedTCPOutcomeQueue.retirements = append(scopedTCPOutcomeQueue.retirements, w)
		}
		scopedTCPOutcomeQueue.mu.Unlock()
		select {
		case scopedTCPOutcomeQueue.wake <- struct{}{}:
		default:
		}
	}
	return true
}

// The same native queue owns retirement rows until their exact durable Core
// acknowledgement. Draining never reissues observations or extends deadlines.
func DrainScopedEnhancementChainRetirements(limit int) []appservice.RuntimeEnhancementTargetChainRetirementWitness {
	if limit <= 0 || !scopedTCPOutcomeQueue.mu.TryLock() {
		return nil
	}
	defer scopedTCPOutcomeQueue.mu.Unlock()
	// An owner incarnation cannot survive Stop or replacement. Unlike a
	// transient Current decline, this atomic identity loss is permanent and
	// does not acknowledge an uncommitted row or extend its original budget.
	owner := currentRouteAuthorityOwner.Load()
	rows := scopedTCPOutcomeQueue.retirements[:0]
	result := make([]appservice.RuntimeEnhancementTargetChainRetirementWitness, 0, min(limit, 64))
	for _, w := range scopedTCPOutcomeQueue.retirements {
		if owner == nil || w.session.owner != owner || w.settled.Load() || w.facts.Guard.Metadata().ValidUntilUnixMS <= time.Now().UnixMilli() || !ruleauthority.IsCurrent(w.session.facts.Source) {
			continue
		}
		rows = append(rows, w)
		if len(result) < min(limit, 64) {
			result = append(result, w)
		}
	}
	for i := len(rows); i < len(scopedTCPOutcomeQueue.retirements); i++ {
		scopedTCPOutcomeQueue.retirements[i] = nil
	}
	scopedTCPOutcomeQueue.retirements = rows
	return result
}

func AcknowledgeScopedEnhancementChainRetirements(rows []appservice.RuntimeEnhancementTargetChainRetirementWitness, result appservice.RuntimeEnhancementTargetChainRetirementResult) {
	for i, row := range rows {
		if w, ok := row.(*scopedEnhancementChainRetirement); ok && i < len(result.Settled) && result.Settled[i] {
			w.settled.Store(true)
		}
	}
}
