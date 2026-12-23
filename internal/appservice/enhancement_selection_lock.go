package appservice

import (
	"sync"
	"sync/atomic"
	"time"
)

// A reservation is one address in a fixed, bounded array. A new connection
// never waits for another target's ranking or publication. Exact pointer CAS
// rejects copies, double consumption and a stale release after slot reuse.
type runtimeScopedSelectionStore struct {
	pacer              trialPacer
	plainDials         plainDialBudget
	networkPredictions [2]atomic.Int64
	namePredictions    [64]atomic.Int64
	comparisons        [256]atomic.Int64
	openings           [maxRuntimeEnhancementTargetPairs]atomic.Pointer[tcpOpeningBatch]
	next               atomic.Uint32
	tickets            [maxRuntimeEnhancementTargetPairs]atomic.Pointer[RuntimeEnhancementTargetSelectionTicket]
	clock              atomic.Int64
	epoch              atomic.Uint64
	reclaimAt          atomic.Int64

	// Prior reads are independent of ticket admission. Only the last step
	// of an authenticated adoption serializes capacity and replacement.
	mu         sync.Mutex
	priors     sync.Map // runtimeEnhancementLearningKey -> *runtimeScopedSelectionPrior
	priorCount int
	nextExpiry int64
}

func (s *runtimeScopedSelectionStore) prior(k runtimeEnhancementLearningKey) *runtimeScopedSelectionPrior {
	v, _ := s.priors.Load(k)
	prior, _ := v.(*runtimeScopedSelectionPrior)
	return prior
}

// Sample after the floor, so a reader delayed by another CPU can never
// mistake a concurrent publication for a wall-clock rollback.
func (s *runtimeScopedSelectionStore) sample(clock func() time.Time) (int64, bool) {
	floor := s.clock.Load()
	now := clock().UnixMilli()
	if now < floor {
		s.epoch.Add(1)
		for i := range s.tickets {
			if t := s.tickets[i].Swap(nil); t != nil {
				t.private.retired.Store(true)
			}
		}
		s.priors.Range(func(_, v any) bool { v.(*runtimeScopedSelectionPrior).retired.Store(true); return true })
		return now, false
	}
	for floor < now && !s.clock.CompareAndSwap(floor, now) {
		floor = s.clock.Load()
	}
	return now, true
}

// One reader reclaims abandoned receipts when the earliest ticket expires.
// Expiration is checked independently on every real use. Reclamation only
// bounds retention of the native graph under light traffic.
func (s *runtimeScopedSelectionStore) trackTicket(until int64) {
	for first := s.reclaimAt.Load(); first == 0 || until < first; first = s.reclaimAt.Load() {
		if s.reclaimAt.CompareAndSwap(first, until) {
			return
		}
	}
}
func (s *runtimeScopedSelectionStore) reclaim(now int64) {
	due := s.reclaimAt.Load()
	if due == 0 || now < due || !s.reclaimAt.CompareAndSwap(due, 0) {
		return
	}
	for i := range s.tickets {
		slot := &s.tickets[i]
		t := slot.Load()
		if t == nil || t.private.preparing.Load() {
			continue
		}
		if !t.private.vacant(now) {
			s.trackTicket(t.private.until)
		} else if slot.CompareAndSwap(t, nil) {
			t.private.retired.Store(true)
		}
	}
}

func (t *runtimeScopedSelectionTicket) registryCurrent() bool {
	return t.store == nil || t.epoch == t.store.epoch.Load()
}

// While the owner is ranking, only its immutable lease ceiling and atomic
// lifecycle bits may be read. The final deadline can only be tighter.
func (t *runtimeScopedSelectionTicket) vacant(now int64) bool {
	if t.consumed.Load() || t.retired.Load() {
		return true
	}
	if t.preparing.Load() {
		return now >= t.lease.private.binding.ValidUntilUnixMS
	}
	return now >= t.until
}

func (s *runtimeScopedSelectionStore) reserve(t *RuntimeEnhancementTargetSelectionTicket, now int64) bool {
	start := int(s.next.Add(1) % uint32(len(s.tickets)))
	// Prefer free or expired slots. Only on saturation may a new dial
	// displace an already committed stream's optional observation. The
	// same CAS still arbitrates with a racing adoption or owner cleanup.
	for pass := 0; pass < 2; pass++ {
		for n := range s.tickets {
			index := (start + n) % len(s.tickets)
			slot := &s.tickets[index]
			old := slot.Load()
			if old != nil && !old.private.vacant(now) && (pass == 0 || !old.private.observationOnly.Load()) {
				continue
			}
			t.private.slot = index
			if slot.CompareAndSwap(old, t) {
				if old != nil {
					if old.private.observationOnly.Load() {
						old.private.consumed.Store(true)
					} else {
						old.private.retired.Store(true)
					}
				}
				return true
			}
		}
	}
	return false
}

func (s *runtimeScopedSelectionStore) release(t *RuntimeEnhancementTargetSelectionTicket) bool {
	return s.tickets[t.private.slot].CompareAndSwap(t, nil)
}

// SelectionPending is the additional allocation gate. Current also
// authenticates receipts for already-established sockets, so it cannot
// by itself authorize another dial. A copy never owns a registry slot.
func (t *RuntimeEnhancementTargetSelectionTicket) SelectionPending() bool {
	if t == nil || t.private == nil || t.private.store == nil {
		return false
	}
	p := t.private
	return !p.preparing.Load() && !p.observationOnly.Load() && !p.retired.Load() &&
		p.store.tickets[p.slot].Load() == t
}

// CompleteSelection gives back the slot without retiring observation
// custody. Like a successful adoption, it spends the allocation once.
// It publishes no prior and leaves every source/expiry check intact.
func (t *RuntimeEnhancementTargetSelectionTicket) CompleteSelection() {
	if t == nil || t.private == nil || t.private.store == nil || t.private.preparing.Load() {
		return
	}
	p := t.private
	if !p.consumed.Load() && p.store.release(t) {
		p.consumed.Store(true)
	}
}

// RetainForObservationOnly marks the sole remaining use of a delivered
// TCP decision. This never extends its validity. A late observer can still
// adopt it if no new dial has needed its slot.
func (t *RuntimeEnhancementTargetSelectionTicket) RetainForObservationOnly() {
	if t.SelectionPending() {
		t.private.observationOnly.Store(true)
	}
}

// DiscardPendingSelection ends the native owner's last opportunity to
// adopt this decision. It cannot mint history, expire an adopted prior or
// affect a newer reservation. Only the exact, still unconsumed ticket can
// win the same slot CAS used by AdoptSelection. No lock, I/O or callbacks.
func (t *RuntimeEnhancementTargetSelectionTicket) DiscardPendingSelection() {
	t.discardSelection(false)
}

// DiscardUnstartedSelection is only for a failed handoff before any
// adapter was invoked. A failed dial, an unanswered Initial or uncertain
// delivery still consumes the visit. This never issues another attempt.
func (t *RuntimeEnhancementTargetSelectionTicket) DiscardUnstartedSelection() {
	t.discardSelection(true)
}

func (t *RuntimeEnhancementTargetSelectionTicket) discardSelection(unstarted bool) {
	if t == nil || t.private == nil || t.private.store == nil || t.private.preparing.Load() {
		return
	}
	p := t.private
	if !p.consumed.Load() && p.store.release(t) {
		p.retired.Store(true)
		if unstarted {
			p.releaseUnstartedQUIC()
		}
	}
}

// The caller holds mu. Clear only expired or retired priors, never a live
// competing adoption. Reusing a winner cannot extend its deadline.
func (s *runtimeScopedSelectionStore) prunePriors(now int64) {
	if s.priorCount == 0 || now < s.nextExpiry && s.priorCount < maxRuntimeEnhancementTargetPairs {
		return
	}
	s.nextExpiry = 0
	s.priors.Range(func(key, value any) bool {
		p := value.(*runtimeScopedSelectionPrior)
		if p.retired.Load() || now >= p.until {
			p.retired.Store(true)
			s.priors.Delete(key)
			s.priorCount--
		} else {
			s.trackExpiry(p.until)
		}
		return true
	})
}

func (s *runtimeScopedSelectionStore) trackExpiry(until int64) {
	if s.nextExpiry == 0 || until < s.nextExpiry {
		s.nextExpiry = until
	}
}
