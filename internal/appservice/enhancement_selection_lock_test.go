package appservice

import (
	"context"
	"sync"
	"testing"
	"time"
)

func (s *runtimeScopedSelectionStore) ticketCount() int {
	n := 0
	for i := range s.tickets {
		if s.tickets[i].Load() != nil {
			n++
		}
	}
	return n
}

func TestScopedSelectionNoDependencyOnPriorWriter(t *testing.T) {
	f := newSelectionFixture(t)
	store := f.learner.private.selectionStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	_, ticket := f.prepare(t)
	if !ticket.Current() || store.ticketCount() != 1 {
		t.Fatal("unrelated prior writer blocked selection")
	}
}

func TestScopedSelectionSlotReuseAndSingleConsumer(t *testing.T) {
	f := newSelectionFixture(t)
	_, ticket := f.prepare(t)
	store := ticket.private.store
	copied := *ticket
	if store.release(&copied) {
		t.Fatal("detached handle released the original")
	}
	var wg sync.WaitGroup
	wins := make(chan bool, 24)
	for range cap(wins) {
		wg.Go(func() { wins <- store.release(ticket) })
	}
	wg.Wait()
	close(wins)
	winners := 0
	for ok := range wins {
		if ok {
			winners++
		}
	}
	if winners != 1 || store.ticketCount() != 0 {
		t.Fatal("expected exactly one consumer", winners)
	}
	store.next.Store(uint32(ticket.private.slot) - 1)
	_, next := f.prepare(t)
	if next.private.slot != ticket.private.slot || store.release(ticket) || !next.Current() || !store.release(next) {
		t.Fatal("stale pointer interfered with reused slot")
	}
}

func TestScopedSelectionReservedAdmissionRechecksOriginalFacts(t *testing.T) {
	for _, tc := range []string{"withdrawn", "expired", "cancelled", "unchanged"} {
		t.Run(tc, func(t *testing.T) {
			f := newSelectionFixture(t)
			store := f.learner.private.selectionStore()
			admission := &selectionPrepareDiagnosticAdmission{base: f.admission}
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			admission.onCurrent = func(n int64) {
				if n != 2 {
					return
				}
				switch tc {
				case "withdrawn":
					f.admission.current.Store(false)
				case "expired":
					f.clock.Store(f.lease.Binding().ValidUntilUnixMS)
				case "cancelled":
					cancel()
				}
			}
			_, ticket, _, err := f.learner.PrepareSelectionWithReason(ctx, admission)
			if tc == "unchanged" {
				if err != nil || ticket == nil || !ticket.Current() || ticket.private.preparing.Load() || store.ticketCount() != 1 {
					t.Fatal("valid ticket not published", err)
				}
			} else if err == nil || ticket != nil || store.ticketCount() != 0 {
				t.Fatal("withdrawn, expired or cancelled ticket published", tc)
			}
		})
	}
}

// A slow adapter callback for one target must not hold the registry while
// another target looks up a prior or publishes its own ticket.
func TestScopedSelectionAdoptionChecksOutsideRegistry(t *testing.T) {
	f := newSelectionFixture(t)
	t.Cleanup(func() { _ = f.svc.Close() })
	ranked, ticket := f.prepare(t)
	w := selectionAdoptionForViewClockTest(t, f, ranked, ticket)
	p := ticket.private
	checked := false
	w.onCurrent = func() {
		if !p.store.mu.TryLock() {
			t.Fatal("callback ran inside selection registry")
		}
		defer p.store.mu.Unlock()
		if p.consumed.Load() {
			checked = true
			if p.store.prior(p.key) != nil {
				t.Fatal("prior visible before final validation")
			}
		}
	}
	if ok, err := f.learner.AdoptSelection(t.Context(), w); !ok || err != nil || !checked {
		t.Fatal(ok, err, checked)
	}
}

func TestScopedSelectionEarlierAdoptionCannotOverwriteConcurrentWinner(t *testing.T) {
	f := newSelectionFixture(t)
	t.Cleanup(func() { _ = f.svc.Close() })
	ranked, ticket := f.prepare(t)
	w := selectionAdoptionForViewClockTest(t, f, ranked, ticket)
	p := ticket.private
	var winner *runtimeScopedSelectionPrior
	w.onCurrent = func() {
		if p.consumed.Load() && winner == nil {
			w.onCurrent = nil
			newer, nt := f.prepare(t)
			f.adopt(t, newer, nt, 1)
			winner = p.store.prior(p.key)
		}
	}
	ok, err := f.learner.AdoptSelection(t.Context(), w)
	if ok || err == nil || winner == nil || winner.retired.Load() || p.store.prior(p.key) != winner {
		t.Fatal("raced adoption replaced or retired winner", ok, err)
	}
}

func TestScopedSelectionDiscardIsExactAndCannotUndoAdoption(t *testing.T) {
	f := newSelectionFixture(t)
	_, abandoned := f.prepare(t)
	store := f.learner.private.selectionStore()
	copied := *abandoned
	copied.DiscardPendingSelection()
	if !abandoned.Current() || store.ticketCount() != 1 {
		t.Fatal("a copied ticket discarded its owner")
	}
	abandoned.DiscardPendingSelection()
	if abandoned.Current() || store.ticketCount() != 0 || store.priorCount != 0 {
		t.Fatal("abandonment must release only the pending reservation")
	}
	store.next.Store(uint32(abandoned.private.slot) - 1)
	result, live := f.prepare(t)
	abandoned.DiscardPendingSelection()
	if live.private.slot != abandoned.private.slot || !live.Current() || store.ticketCount() != 1 {
		t.Fatal("late cleanup interfered with a new reservation")
	}
	f.adopt(t, result, live, 0)
	prior := store.prior(live.private.key)
	live.DiscardPendingSelection()
	if prior == nil || prior.retired.Load() || store.prior(live.private.key) != prior || live.private.retired.Load() || store.ticketCount() != 0 {
		t.Fatal("cleanup of a consumed decision retired a real adoption")
	}
}

func TestScopedSelectionDiscardAndConsumeAreExclusive(t *testing.T) {
	f := newSelectionFixture(t)
	store := f.learner.private.selectionStore()
	for range 64 {
		_, ticket := f.prepare(t)
		done := make(chan bool, 1)
		go func() { done <- store.release(ticket) }()
		ticket.DiscardPendingSelection()
		released := <-done
		if released == ticket.private.retired.Load() || store.ticketCount() != 0 {
			t.Fatal("reservation ownership was not transferred exactly once")
		}
	}
}

func TestScopedSelectionDeliveryYieldsOnlyUnderPressure(t *testing.T) {
	f := newSelectionFixture(t)
	defer f.svc.Close()
	_, done := f.prepare(t)
	store := done.private.store
	now := f.clock.Load()
	hold := func() *RuntimeEnhancementTargetSelectionTicket {
		x := &RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{until: now + 1000, store: store}}
		if !store.reserve(x, now) {
			return nil
		}
		return x
	}
	copied := *done
	copied.RetainForObservationOnly()
	for i := 1; i < len(store.tickets); i++ {
		if hold() == nil {
			t.Fatal("unexpected full selection registry")
		}
	}
	if hold() != nil || !done.Current() {
		t.Fatal("an uncommitted selection or a copied handle was displaced")
	}
	done.RetainForObservationOnly()
	if done.SelectionPending() {
		t.Fatal("a delivered socket was still available to dial")
	}
	store.tickets[(done.private.slot+1)%len(store.tickets)].Load().DiscardPendingSelection()
	store.next.Store(uint32(done.private.slot) - 1)
	if x := hold(); x == nil || !done.Current() || x.private.slot == done.private.slot {
		t.Fatal("a free slot must be used before a deferred adoption")
	}
	replacement := hold()
	if replacement == nil || replacement.private.slot != done.private.slot || !done.Current() || !done.private.consumed.Load() || store.ticketCount() != len(store.tickets) {
		t.Fatal("an established connection blocked a new selection")
	}
	done.DiscardPendingSelection()
	done.RetainForObservationOnly()
	if hold() != nil || store.tickets[replacement.private.slot].Load() != replacement || store.priorCount != 0 {
		t.Fatal("stale observer displaced a new reservation or fabricated history")
	}
}

func TestScopedSelectionLateObservationMayStillAdopt(t *testing.T) {
	f := newSelectionFixture(t)
	defer f.svc.Close()
	ranked, ticket := f.prepare(t)
	ticket.RetainForObservationOnly()
	f.adopt(t, ranked, ticket, 0)
	p := ticket.private
	if p.store.ticketCount() != 0 || p.store.prior(p.key) == nil || p.retired.Load() {
		t.Fatal("admitted late flow lost its adoption without capacity pressure")
	}
}

func TestScopedSelectionCompletionKeepsEvidenceButSpendsAllocation(t *testing.T) {
	f := newSelectionFixture(t)
	defer f.svc.Close()
	ranked, ticket := f.prepare(t)
	p := ticket.private
	duplicate := *ticket
	duplicate.CompleteSelection()
	if !ticket.SelectionPending() || duplicate.SelectionPending() || !ticket.Current() {
		t.Fatal("copied ticket could own or consume the original")
	}
	w := selectionAdoptionForViewClockTest(t, f, ranked, ticket)
	ticket.CompleteSelection()
	ticket.DiscardPendingSelection()
	if ticket.SelectionPending() || !ticket.Current() || !p.consumed.Load() || p.store.ticketCount() != 0 || p.store.priorCount != 0 {
		t.Fatal("completion must spend the slot and retain only the original evidence")
	}
	if ok, err := f.learner.AdoptSelection(t.Context(), w); ok || err == nil || p.store.prior(p.key) != nil {
		t.Fatal("completed selection was re-adopted")
	}
	p.store.next.Store(uint32(p.slot) - 1)
	_, next := f.prepare(t)
	ticket.CompleteSelection()
	if next.private.slot != p.slot || !next.SelectionPending() || !ticket.Current() {
		t.Fatal("a valid previous observation interfered with the next dial")
	}
	f.clock.Store(p.until)
	if ticket.Current() {
		t.Fatal("completion renewed the original deadline")
	}
}

func TestQUICOnlyUnstartedTicketReturnsComparison(t *testing.T) {
	f := newSelectionFixture(t)
	store := f.learner.private.selectionStore()
	turn := new(quicComparisonTurn)
	reserve := func() *RuntimeEnhancementTargetSelectionTicket {
		ticket := &RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{until: 1001, store: store, quicTurn: turn}}
		if !store.reserve(ticket, 1) || !turn.claimedAt.CompareAndSwap(0, 1) {
			t.Fatal("turn not available for a new connection")
		}
		return ticket
	}
	first := reserve()
	copyTicket := *first
	copyTicket.DiscardUnstartedSelection()
	if !turn.claimed() || !first.SelectionPending() {
		t.Fatal("a copy gave back an active trial")
	}
	first.DiscardUnstartedSelection()
	if turn.claimed() || !first.private.retired.Load() {
		t.Fatal("a pre-dial drop stranded the turn")
	}
	store.next.Store(uint32(first.private.slot) - 1)
	second := reserve()
	first.DiscardUnstartedSelection()
	if !turn.claimed() || !second.SelectionPending() {
		t.Fatal("late cleanup returned a new trial")
	}
	second.CompleteSelection()
	second.DiscardUnstartedSelection()
	if !turn.claimed() || !second.private.consumed.Load() {
		t.Fatal("a connected UDP socket refunded an issued trial")
	}
	turn = new(quicComparisonTurn)
	attempted := reserve()
	attempted.DiscardPendingSelection()
	attempted.DiscardUnstartedSelection()
	if !turn.claimed() || !attempted.private.retired.Load() || store.ticketCount() != 0 {
		t.Fatal("failed or uncertain delivery must consume the visit")
	}
}

func TestQUICConcurrentCompletionAndPreDialRejectionHaveOneOwner(t *testing.T) {
	store := new(runtimeScopedSelectionStore)
	for range 128 {
		turn := new(quicComparisonTurn)
		turn.claimedAt.Store(1)
		ticket := &RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{until: 1001, store: store, quicTurn: turn}}
		if !store.reserve(ticket, 1) {
			t.Fatal("reservation denied")
		}
		done := make(chan struct{})
		go func() { ticket.CompleteSelection(); close(done) }()
		ticket.DiscardUnstartedSelection()
		<-done
		if turn.claimed() != ticket.private.consumed.Load() || ticket.private.retired.Load() == ticket.private.consumed.Load() || ticket.SelectionPending() {
			t.Fatal("comparison outlived the sole owner or was offered twice")
		}
	}
}
