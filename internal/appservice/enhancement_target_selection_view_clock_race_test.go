package appservice

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// This is a Core source-mechanism test using the existing public-confirmed
// lease and trusted Native-port custody fixture. It proves neither a real
// socket occurrence nor the cause of physical-device run 610800081400a080.
// Ingest samples its clock, builds an immutable view with that observedAt,
// and publishes it later (enhancement_target_learning.go). A forward publish
// can therefore fall between Current's earlier clock sample and view load.
func TestScopedSelectionForwardViewPublicationDoesNotRetireCurrentTicket(t *testing.T) {
	for _, publishAt := range []int{1, 2} {
		t.Run(fmt.Sprintf("clock-%d", publishAt), func(t *testing.T) {
			testScopedSelectionForwardViewPublication(t, publishAt)
		})
	}
}

func TestScopedSelectionForwardViewPublicationKeepsOriginalPrior(t *testing.T) {
	f := newSelectionFixture(t)
	t.Cleanup(func() { _ = f.svc.Close() })
	f.sample(t, 0, "forward-prior-original", "transport_closed", 30)
	f.sample(t, 1, "forward-prior-alternate", "transport_closed", 40)
	ranked, ticket := f.prepare(t)
	f.adopt(t, ranked, ticket, 1)
	p := ticket.private
	prior := p.store.priors[p.key]
	issued, until := prior.issued, prior.until
	now := f.clock.Load()
	previous := f.learner.private.cache.view.Load()
	next := *previous
	next.entries = maps.Clone(previous.entries)
	next.barriers = slices.Clone(previous.barriers)
	next.observedAt = f.clock.Add(1)
	f.learner.private.cache.view.Store(&next)
	current := selectionPriorCurrent(prior, f.learner.private, f.lease, p.key, f.query.Candidates, p.captures, now)
	if !current || prior.retired.Load() || prior.issued != issued || prior.until != until || p.store.priors[p.key] != prior {
		t.Fatal("forward view publication retired or renewed the original actual prior", current, prior.retired.Load())
	}
}

func TestScopedSelectionForwardViewPublicationAllowsOriginalActualAdoption(t *testing.T) {
	f := newSelectionFixture(t)
	t.Cleanup(func() { _ = f.svc.Close() })
	f.sample(t, 0, "forward-adopt-original", "transport_closed", 30)
	f.sample(t, 1, "forward-adopt-alternate", "transport_closed", 40)
	ranked, ticket := f.prepare(t)
	w := selectionAdoptionForViewClockTest(t, f, ranked, ticket)
	flow := w.flow
	now := f.clock.Load()
	originalClock := f.learner.private.clock
	calls := 0
	f.learner.private.clock = func() time.Time {
		calls++
		if calls == 1 {
			previous := f.learner.private.cache.view.Load()
			next := *previous
			next.entries = maps.Clone(previous.entries)
			next.barriers = slices.Clone(previous.barriers)
			next.observedAt = f.clock.Add(1)
			f.learner.private.cache.view.Store(&next)
			return time.UnixMilli(now)
		}
		return originalClock()
	}
	defer func() { f.learner.private.clock = originalClock }()
	issued, until := ticket.private.issued, ticket.private.until
	ok, err := f.learner.AdoptSelection(t.Context(), w)
	prior := ticket.private.store.priors[ticket.private.key]
	if !ok || err != nil || calls < 2 || prior == nil || prior.ticket != ticket.private || prior.flow != flow ||
		prior.issued != issued || prior.until != until || prior.plan.ReasonCode != ranked.Plan.ReasonCode {
		t.Fatal("forward publication rejected the original actual adoption or renewed its window", ok, err, calls)
	}
}

func selectionAdoptionForViewClockTest(t *testing.T, f selectionFixture, ranked routing.ScopedNativeRankResult, ticket *RuntimeEnhancementTargetSelectionTicket) *selectionTestAdoption {
	t.Helper()
	id := ranked.OrderedCandidateIdentities[0]
	chain := f.chains[id]
	now := f.clock.Add(1)
	native := &scopedTransferTestAdmission{lease: f.lease, live: true, facts: RuntimeEnhancementTargetOutcome{
		Query: f.query, CandidateIdentity: id, AttemptID: "forward-view-actual-adoption", Kind: "transport_opened",
		StartedAtUnixMS: now, ObservedAtUnixMS: now, StartedUnixNS: now * 1000000, ObservedUnixNS: now * 1000000,
		AdapterChain: slices.Clone(chain.metadata.AdapterChain), RequestedAddress: "203.0.113.20", NativeChain: chain,
		Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: string(ranked.Plan.ReasonCode), ActualAttemptLane: "rank_selected", SelectedCandidateIdentity: id}}}
	flow, err := f.learner.AdmitEstablishedFlow(native)
	if err != nil || flow == nil {
		t.Fatal("genuine original established-flow admission failed", err)
	}
	w := &selectionTestAdoption{ticket: ticket, flow: flow}
	w.current.Store(true)
	return w
}

func TestScopedSelectionPriorFreshClockAndInCheckWithdrawalCannotRenew(t *testing.T) {
	for _, reason := range []string{"clock-rollback", "original-expiry", "target-cleared", "discard-through"} {
		t.Run(reason, func(t *testing.T) {
			f := newSelectionFixture(t)
			t.Cleanup(func() { _ = f.svc.Close() })
			f.sample(t, 0, "prior-fence-original", "transport_closed", 30)
			f.sample(t, 1, "prior-fence-alternate", "transport_closed", 40)
			ranked, ticket := f.prepare(t)
			f.adopt(t, ranked, ticket, 1)
			p := ticket.private
			prior := p.store.priors[p.key]
			issued, until := prior.issued, prior.until
			callerNow := f.clock.Add(5)
			originalClock := f.learner.private.clock
			calls := 0
			f.learner.private.clock = func() time.Time {
				calls++
				if calls == 1 {
					switch reason {
					case "clock-rollback":
						f.clock.Store(callerNow - 1) // Still >= issued: catches the new caller-time guard.
					case "original-expiry":
						f.clock.Store(until)
					default:
						withdrawSelectionViewForClockTest(t, f, p, reason)
					}
				}
				return originalClock()
			}
			defer func() { f.learner.private.clock = originalClock }()
			if selectionPriorCurrent(prior, f.learner.private, f.lease, p.key, f.query.Candidates, p.captures, callerNow) ||
				prior.issued != issued || prior.until != until || calls != 1 {
				t.Fatal("withdrawn prior acquired a new validity window", reason, calls)
			}
		})
	}
}

func TestScopedSelectionAdoptionFinalClockWithdrawalLeavesNoPrior(t *testing.T) {
	for _, reason := range []string{"clock-rollback", "original-expiry", "target-cleared", "discard-through"} {
		t.Run(reason, func(t *testing.T) {
			f := newSelectionFixture(t)
			t.Cleanup(func() { _ = f.svc.Close() })
			f.sample(t, 0, "final-adopt-original", "transport_closed", 30)
			f.sample(t, 1, "final-adopt-alternate", "transport_closed", 40)
			ranked, ticket := f.prepare(t)
			w := selectionAdoptionForViewClockTest(t, f, ranked, ticket)
			p := ticket.private
			issued, until, originalNow := p.issued, p.until, f.clock.Load()
			originalClock := f.learner.private.clock
			withdrawn := false
			f.learner.private.clock = func() time.Time {
				if p.consumed.Load() && !withdrawn {
					withdrawn = true
					switch reason {
					case "clock-rollback":
						f.clock.Store(originalNow - 1)
					case "original-expiry":
						f.clock.Store(until)
					default:
						withdrawSelectionViewForClockTest(t, f, p, reason)
					}
				}
				return originalClock()
			}
			defer func() { f.learner.private.clock = originalClock }()
			ok, err := f.learner.AdoptSelection(t.Context(), w)
			if ok || err == nil || !withdrawn || len(p.store.priors) != 0 || p.issued != issued || p.until != until {
				t.Fatal("failed final adoption left an actual prior or renewed the ticket", ok, err, withdrawn)
			}
		})
	}
}

func withdrawSelectionViewForClockTest(t *testing.T, f selectionFixture, p *runtimeScopedSelectionTicket, reason string) {
	t.Helper()
	if reason == "discard-through" {
		next := *f.learner.private.cache.view.Load()
		next.discardThrough = p.issued
		f.learner.private.cache.view.Store(&next)
		return
	}
	target := f.query.Target.Identity
	cleared, err := f.svc.ClearRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{
		ProfileID: p.key.Scope.ProfileID, Target: &target, NowUnixMS: f.clock.Add(1)})
	if err != nil || cleared.AffectedTargets != 1 {
		t.Fatal("normal scoped clear failed", cleared, err)
	}
}

func testScopedSelectionForwardViewPublication(t *testing.T, publishAt int) {
	f := newSelectionFixture(t)
	t.Cleanup(func() { _ = f.svc.Close() })
	ctx := t.Context()
	f.sample(t, 0, "selection-forward-view-original", "transport_closed", 5)
	_, ticket, err := f.learner.PrepareSelection(ctx, f.admission)
	if err != nil || ticket == nil || ticket.private == nil {
		t.Fatal("original public-confirmed selection preparation failed", err)
	}
	p := ticket.private
	issued, until, binding := p.issued, p.until, f.lease.Binding()
	previous := f.learner.private.cache.view.Load()
	if previous == nil || !previous.entries[p.key].nativeAuthenticated ||
		len(p.captures) != len(f.query.Candidates) || p.health.TransferComparison != nil ||
		p.health.TransferTrialPreference != nil || p.health.TransferCollectionPreference != nil || p.health.Trial != nil {
		t.Fatal("fixture must retain actual admitted passive evidence and original native captures")
	}
	t0 := f.clock.Load()
	if t0 < issued || t0+1 >= until || previous.observedAt > t0 || previous.discardThrough >= issued ||
		runtimeEnhancementTargetCleared(previous, p.key, issued) || p.retired.Load() || p.consumed.Load() {
		t.Fatal("fixture lacks an uncleared original validity window")
	}
	assertOtherGuards := func() {
		t.Helper()
		if ctx.Err() != nil || !f.learner.Current() || !f.lease.Current() ||
			!selectionAdmissionCurrent(p.admission) || !selectionAdmissionMatches(p.admission.Facts(), p.facts) ||
			!reflect.DeepEqual(binding, f.lease.Binding()) {
			t.Fatal("forward view publication changed another original authority guard")
		}
		for _, capture := range p.captures {
			if !scopedNativeChainCaptureCurrent(capture) {
				t.Fatal("forward view publication withdrew original native custody")
			}
		}
	}
	assertOtherGuards()
	beforeState := cloneStateFile(f.svc.stateStore().state)
	originalClock := f.learner.private.clock
	clockCalls := 0
	var published *runtimeEnhancementTargetLearningView
	f.learner.private.clock = func() time.Time {
		clockCalls++
		if clockCalls == publishAt {
			// Controlled concurrent-equivalent interleaving: sample t0, then
			// publish a later immutable view before returning that sample.
			// No sleep, source change, clear, new receipt or deadline renewal.
			f.clock.Store(t0 + 1)
			next := *previous
			next.entries = maps.Clone(previous.entries)
			next.barriers = slices.Clone(previous.barriers)
			next.observedAt = t0 + 1
			published = &next
			f.learner.private.cache.view.Store(published)
			return time.UnixMilli(t0)
		}
		return originalClock()
	}
	defer func() { f.learner.private.clock = originalClock }()
	current := ticket.Current() // Exactly one tested Current call; never retry it.
	f.learner.private.clock = originalClock
	assertOtherGuards()
	if published == nil || f.learner.private.cache.view.Load() != published || published.observedAt != t0+1 ||
		!reflect.DeepEqual(previous.entries, published.entries) || !reflect.DeepEqual(previous.barriers, published.barriers) ||
		previous.discardThrough != published.discardThrough || !reflect.DeepEqual(beforeState, f.svc.stateStore().state) ||
		p.issued != issued || p.until != until || p.consumed.Load() || len(p.store.priors) != 0 || clockCalls < 1 || clockCalls > 2 {
		t.Fatal("controlled forward publication changed evidence, authority, deadlines or operation count")
	}
	if !current || p.retired.Load() {
		t.Fatalf("forward view publication rejected a valid original ticket: current=%v retired=%v sample=%d view=%d issued=%d until=%d",
			current, p.retired.Load(), t0, published.observedAt, issued, until)
	}
}

func TestScopedSelectionViewClockRaceRejectsInCheckWithdrawal(t *testing.T) {
	for _, at := range []int{1, 2} {
		for _, reason := range []string{"clock-rollback", "original-expiry", "target-cleared", "discard-through"} {
			t.Run(fmt.Sprintf("clock-%d/%s", at, reason), func(t *testing.T) {
				f := newSelectionFixture(t)
				t.Cleanup(func() { _ = f.svc.Close() })
				f.sample(t, 0, "selection-in-check-original", "transport_closed", 5)
				_, ticket, err := f.learner.PrepareSelection(t.Context(), f.admission)
				if err != nil || ticket == nil {
					t.Fatal("original public-confirmed preparation failed", err)
				}
				p := ticket.private
				issued, until := p.issued, p.until
				originalClock := f.learner.private.clock
				calls := 0
				f.learner.private.clock = func() time.Time {
					calls++
					if calls == at {
						switch reason {
						case "clock-rollback":
							f.clock.Store(issued - 1)
						case "original-expiry":
							f.clock.Store(until)
						case "discard-through":
							next := *f.learner.private.cache.view.Load()
							next.discardThrough = issued
							f.learner.private.cache.view.Store(&next)
						case "target-cleared":
							// Exercise the production scoped clear, not a fabricated
							// barrier. Keep this hook out of any nested clock read.
							f.learner.private.clock = originalClock
							target := f.query.Target.Identity
							cleared, err := f.svc.ClearRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{
								ProfileID: p.key.Scope.ProfileID, Target: &target, NowUnixMS: f.clock.Add(1)})
							if err != nil || cleared.AffectedTargets != 1 {
								t.Fatal("normal scoped clear failed", cleared, err)
							}
						}
					}
					return originalClock()
				}
				defer func() { f.learner.private.clock = originalClock }()
				current := ticket.Current()
				if current || p.issued != issued || p.until != until || p.consumed.Load() || len(p.store.priors) != 0 || calls > 2 {
					t.Fatal("in-check withdrawal created authority or renewed original window", current, calls)
				}
			})
		}
	}
}

func TestScopedSelectionViewClockRaceKeepsOriginalNegativeFences(t *testing.T) {
	for _, reason := range []string{"clock-rollback", "target-cleared", "discard-through", "source-withdrawn", "capture-withdrawn", "original-expiry"} {
		t.Run(reason, func(t *testing.T) {
			f := newSelectionFixture(t)
			t.Cleanup(func() { _ = f.svc.Close() })
			ctx := t.Context()
			f.sample(t, 0, "selection-view-fence-original", "transport_closed", 5)
			_, ticket, err := f.learner.PrepareSelection(ctx, f.admission)
			if err != nil || ticket == nil || ticket.private == nil {
				t.Fatal("original public-confirmed selection preparation failed", err)
			}
			p := ticket.private
			issued, until := p.issued, p.until
			if ctx.Err() != nil || !f.lease.Current() || p.retired.Load() || p.consumed.Load() {
				t.Fatal("negative control did not begin with valid original authority")
			}
			switch reason {
			case "clock-rollback":
				f.clock.Store(issued - 1)
			case "target-cleared":
				target := f.query.Target.Identity
				cleared, err := f.svc.ClearRuntimeEnhancementTargetCache(ctx, RuntimeEnhancementTargetCacheRequest{
					ProfileID: p.key.Scope.ProfileID, Target: &target, NowUnixMS: f.clock.Add(1)})
				if err != nil || cleared.AffectedTargets != 1 {
					t.Fatal("normal scoped clear did not install the original-target fence", cleared, err)
				}
				if !runtimeEnhancementTargetCleared(f.learner.private.cache.view.Load(), p.key, issued) {
					t.Fatal("original ticket start escaped the scoped clear barrier")
				}
			case "discard-through":
				previous := f.learner.private.cache.view.Load()
				next := *previous
				next.entries = maps.Clone(previous.entries)
				next.barriers = slices.Clone(previous.barriers)
				next.discardThrough = issued
				f.learner.private.cache.view.Store(&next)
			case "source-withdrawn":
				f.reader.graph.Publication.NativeEpoch++
			case "capture-withdrawn":
				f.chains[f.query.Candidates[0].Identity].current.Store(false)
			case "original-expiry":
				f.clock.Store(until)
			}
			current := ticket.Current() // One check of the original opaque ticket.
			if current || ctx.Err() != nil || p.issued != issued || p.until != until || p.consumed.Load() || len(p.store.priors) != 0 {
				t.Fatal("withdrawn original fence gained authority or a new window", reason, current)
			}
		})
	}
}
