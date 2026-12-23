package appservice

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// This frozen pre-diagnostic implementation is an independent return/call
// oracle. It uses the existing public-confirmed fixture and original private
// custody; it creates no substitute permission from a label or DTO.
func selectionPrepareDiagnosticOriginal(l *RuntimeEnhancementTargetLearner, ctx context.Context, w RuntimeEnhancementTargetSelectionAdmissionWitness) (routing.ScopedNativeRankResult, *RuntimeEnhancementTargetSelectionTicket, error) {
	if ctx == nil || ctx.Err() != nil || !l.Current() || !selectionAdmissionCurrent(w) {
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	p, lease, facts := l.private, w.Lease(), cloneSelectionAdmission(w.Facts())
	now := p.clock().UnixMilli()
	key, valid := p.key(lease, facts.Query, now)
	if !valid || !lease.Current() || len(facts.CandidateChains) != len(facts.Query.Candidates) || facts.Query.OriginalCandidateIdentity == "" {
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	captures := make(map[string]runtimeScopedNativeChainCapture, len(facts.CandidateChains))
	for _, candidate := range facts.CandidateChains {
		capture, ok := scopedNativeChainCapture(candidate.NativeChain)
		found := false
		for _, row := range facts.Query.Candidates {
			found = found || row.Identity == candidate.CandidateIdentity
		}
		if !ok || !found || captures[candidate.CandidateIdentity].custody != nil {
			return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
		}
		captures[candidate.CandidateIdentity] = capture
	}
	ranker, err := routing.PrepareScopedNativeRank(p.profile, p.generation, p.collection.private.planning.Behavior, facts.Query.Candidates)
	if err != nil {
		return routing.ScopedNativeRankResult{}, nil, err
	}
	match, err := routing.RoutePlanTargetMatchKey(facts.Query.Target.Identity)
	if err != nil {
		return routing.ScopedNativeRankResult{}, nil, err
	}
	healthReadStage := ""
	health, hot := l.readWithReason(lease, facts.Query, now, &healthReadStage)
	issued := now
	if hot {
		now = max(now, health.ObservedAtUnixMS)
	}
	var comparisonFence *runtimeScopedComparisonWriteFence
	var comparisonEpoch uint64
	if health.TransferComparison != nil {
		view := p.cache.view.Load()
		if view == nil {
			return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
		}
		entry := view.entries[key]
		if entry.transfer == nil || entry.comparisonFence == nil || !scopedComparisonWriteCurrent(entry) {
			return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
		}
		_, comparison := scopedTransferSelectedComparison(entry.transfer, now)
		if !reflect.DeepEqual(comparison, health.TransferComparison) {
			return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
		}
		comparisonFence, comparisonEpoch = entry.comparisonFence, entry.comparisonEpoch
	}
	input := routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: lease.private.binding.ValidUntilUnixMS, Network: p.network, MatchKey: match}
	if facts.Query.Target.DNSValidUntilUnixMS != 0 {
		input.ValidUntilUnixMS = min(input.ValidUntilUnixMS, facts.Query.Target.DNSValidUntilUnixMS)
	}
	if hot && (len(health.Health) > 0 || health.TransferComparison != nil || health.TransferTrialPreference != nil || health.TransferCollectionPreference != nil) {
		input.Health, input.HealthObservedAtUnixMS, input.HealthValidUntilUnixMS = health.Health, health.ObservedAtUnixMS, health.ValidUntilUnixMS
		input.TransferComparison, input.TransferTrialPreference, input.TransferCollectionPreference = health.TransferComparison, health.TransferTrialPreference, health.TransferCollectionPreference
	} else {
		input.ColdOriginalIdentity = facts.Query.OriginalCandidateIdentity
	}
	store := p.selectionStore()
	if !store.mu.TryLock() {
		return routing.ScopedNativeRankResult{}, nil, context.DeadlineExceeded
	}
	if !store.pruneReference(p.clock().UnixMilli()) || store.ticketCount() >= maxRuntimeEnhancementTargetPairs {
		store.mu.Unlock()
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	prior := store.prior(key)
	store.mu.Unlock()
	if prior != nil && input.ColdOriginalIdentity == "" && input.TransferComparison == nil && input.TransferTrialPreference == nil && input.TransferCollectionPreference == nil &&
		selectionPriorCurrent(prior, p, lease, key, facts.Query.Candidates, captures, now) {
		plan := cloneSelectionPlan(prior.plan)
		input.PreviousRoutePlan = &plan
	}
	ranked, err := ranker.Rank(input)
	if err != nil || ctx.Err() != nil || !selectionAdmissionCurrent(w) || !lease.Current() {
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	until := min(ranked.Plan.ValidUntilUnixMS, input.ValidUntilUnixMS)
	if hot && health.ValidUntilUnixMS > 0 {
		until = min(until, health.ValidUntilUnixMS)
	}
	if until <= now {
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	ranked.Plan.ValidUntilUnixMS = until
	ticket := &RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{learner: p, store: store, admission: w, lease: lease, key: key,
		facts: facts, captures: captures, ranked: routing.ScopedNativeRankResult{Plan: cloneSelectionPlan(ranked.Plan), OrderedCandidateIdentities: slices.Clone(ranked.OrderedCandidateIdentities)},
		health: cloneSelectionHealth(health), healthReadStage: healthReadStage, issued: issued, until: until, comparisonFence: comparisonFence, comparisonEpoch: comparisonEpoch}}
	if !ticket.Current() || !store.mu.TryLock() {
		return routing.ScopedNativeRankResult{}, nil, context.DeadlineExceeded
	}
	defer store.mu.Unlock()
	if !store.pruneReference(p.clock().UnixMilli()) || store.ticketCount() >= maxRuntimeEnhancementTargetPairs {
		return routing.ScopedNativeRankResult{}, nil, ErrRuntimeEnhancementTargetLearning
	}
	if !store.reserve(ticket, now) {
		panic("oracle capacity changed")
	}
	return ranked, ticket, nil
}

type selectionPrepareDiagnosticAdmission struct {
	base                        *selectionTestAdmission
	currentCalls, leases, facts atomic.Int64
	onCurrent                   func(int64)
	onFacts                     func(int64)
}

func (w *selectionPrepareDiagnosticAdmission) NativeCurrent() bool {
	n := w.currentCalls.Add(1)
	if w.onCurrent != nil {
		w.onCurrent(n)
	}
	return w.base.NativeCurrent()
}
func (w *selectionPrepareDiagnosticAdmission) Lease() *RuntimeEnhancementExecutionLease {
	w.leases.Add(1)
	return w.base.Lease()
}
func (w *selectionPrepareDiagnosticAdmission) Facts() RuntimeEnhancementTargetSelectionAdmissionFacts {
	n := w.facts.Add(1)
	if w.onFacts != nil {
		w.onFacts(n)
	}
	return w.base.Facts()
}

type selectionPrepareDiagnosticChain struct {
	base          *scopedChainTestCustody
	currentCalls  atomic.Int64
	metadataCalls atomic.Int64
}

func (c *selectionPrepareDiagnosticChain) NativeCurrent() bool {
	c.currentCalls.Add(1)
	return c.base.NativeCurrent()
}
func (c *selectionPrepareDiagnosticChain) Metadata() RuntimeEnhancementTargetNativeChainMetadata {
	c.metadataCalls.Add(1)
	return c.base.Metadata()
}

type selectionPrepareDiagnosticContext struct {
	context.Context
	calls atomic.Int64
	onErr func(int64) error
}

func (c *selectionPrepareDiagnosticContext) Err() error {
	n := c.calls.Add(1)
	if c.onErr != nil {
		return c.onErr(n)
	}
	return c.Context.Err()
}

func TestScopedSelectionPrepareDiagnosticOriginalParityAndSingleCalls(t *testing.T) {
	for _, scenario := range []string{"cold-exact-target", "hot", "context-done", "admission-withdrawn", "key-invalid", "lease-source-unavailable",
		"chain-count", "original-missing", "chain-withdrawn", "chain-missing", "chain-duplicate", "rank-prepare", "store-busy", "store-prune", "store-capacity",
		"rank", "post-rank-context", "post-rank-admission", "post-rank-lease", "ticket-current", "publish-store-busy", "publish-store-prune", "publish-store-capacity"} {
		t.Run(scenario, func(t *testing.T) {
			f := newSelectionFixture(t)
			if scenario == "hot" {
				f.sample(t, 0, "diagnostic-a", "transport_closed", 40)
				f.sample(t, 1, "diagnostic-b", "transport_closed", 42)
			}
			// Each run starts at the same original selection store/clock. The
			// public-confirmed authority and original strong refs are shared,
			// while all diagnostic counters and reasons are caller-local.
			originalFacts := cloneSelectionAdmission(f.admission.facts)
			originalClock := f.learner.private.clock
			originalTime := f.clock.Load()
			originalNetwork := f.learner.private.network
			originalEpoch := f.reader.graph.Publication.NativeEpoch
			originalSourceErr := f.reader.sourceErr
			originalRaw := cloneStateFile(f.svc.stateStore().state)
			version := f.svc.stateStore().versionLocked()
			type result struct {
				ranked routing.ScopedNativeRankResult
				ticket *RuntimeEnhancementTargetSelectionTicket
				err    error
				reason string
				calls  []int64
			}
			run := func(diagnostic bool) result {
				f.clock.Store(originalTime)
				f.reader.graph.Publication.NativeEpoch = originalEpoch
				f.reader.sourceErr = originalSourceErr
				f.admission.current.Store(true)
				f.admission.facts = cloneSelectionAdmission(originalFacts)
				f.learner.private.network = originalNetwork
				store := &runtimeScopedSelectionStore{}
				f.learner.private.cache.selection.Store(store)
				w := &selectionPrepareDiagnosticAdmission{base: f.admission}
				chains := make([]*selectionPrepareDiagnosticChain, len(originalFacts.CandidateChains))
				for i, candidate := range originalFacts.CandidateChains {
					chain := &selectionPrepareDiagnosticChain{base: f.chains[candidate.CandidateIdentity]}
					chain.base.current.Store(true)
					chains[i] = chain
					f.admission.facts.CandidateChains[i].NativeChain = chain
				}
				ctx := &selectionPrepareDiagnosticContext{Context: context.Background()}
				clockCalls := int64(0)
				f.learner.private.clock = func() time.Time {
					clockCalls++
					if scenario == "publish-store-prune" && clockCalls == 5 {
						store.clock.Store(originalTime + 1)
					}
					return originalClock()
				}
				defer func() { f.learner.private.clock = originalClock }()
				switch scenario {
				case "context-done":
					ctx.onErr = func(int64) error { return context.Canceled }
				case "admission-withdrawn":
					f.admission.current.Store(false)
				case "key-invalid":
					f.admission.facts.Query.Target.Identity.Port = 0
				case "lease-source-unavailable":
					w.onFacts = func(int64) { f.reader.sourceErr = context.DeadlineExceeded }
				case "chain-count":
					f.admission.facts.CandidateChains = nil
				case "original-missing":
					f.admission.facts.Query.OriginalCandidateIdentity = ""
				case "chain-withdrawn":
					chains[0].base.current.Store(false)
				case "chain-missing":
					f.admission.facts.CandidateChains[0].CandidateIdentity = "not-an-admitted-actor"
				case "chain-duplicate":
					f.admission.facts.CandidateChains[1] = f.admission.facts.CandidateChains[0]
				case "rank-prepare":
					f.admission.facts.Query.Candidates[0].Direction = "invalid"
				case "store-busy":
					store.mu.Lock()
					defer store.mu.Unlock()
				case "store-prune":
					store.clock.Store(originalTime + 1)
				case "store-capacity":
					selectionPrepareDiagnosticFillTickets(store, originalTime)
				case "rank":
					f.admission.facts.Query.OriginalCandidateIdentity = "not-an-admitted-actor"
				case "post-rank-context":
					ctx.onErr = func(n int64) error {
						if n == 2 {
							return context.Canceled
						}
						return nil
					}
				case "post-rank-admission":
					w.onCurrent = func(n int64) {
						if n == 2 {
							f.admission.current.Store(false)
						}
					}
				case "post-rank-lease":
					w.onCurrent = func(n int64) {
						if n == 2 {
							f.reader.sourceErr = context.DeadlineExceeded
						}
					}
				case "ticket-current":
					w.onCurrent = func(n int64) {
						if n == 3 {
							f.admission.current.Store(false)
						}
					}
				case "publish-store-busy":
					locked := false
					w.onCurrent = func(n int64) {
						if n == 3 {
							store.mu.Lock()
							locked = true
						}
					}
					defer func() {
						if locked {
							store.mu.Unlock()
						}
					}()
				case "publish-store-capacity":
					w.onCurrent = func(n int64) {
						if n == 3 {
							selectionPrepareDiagnosticFillTickets(store, originalTime)
						}
					}
				}
				sourceCalls := f.reader.sourceCalls.Load()
				out := result{}
				if diagnostic {
					out.ranked, out.ticket, out.reason, out.err = f.learner.PrepareSelectionWithReason(ctx, w)
				} else {
					out.ranked, out.ticket, out.err = selectionPrepareDiagnosticOriginal(f.learner, ctx, w)
				}
				out.calls = []int64{ctx.calls.Load(), w.currentCalls.Load(), w.leases.Load(), w.facts.Load(), clockCalls, f.reader.sourceCalls.Load() - sourceCalls}
				for _, chain := range chains {
					out.calls = append(out.calls, chain.currentCalls.Load(), chain.metadataCalls.Load())
				}
				return out
			}
			want, got := run(false), run(true)
			// The old two-visit registry could lose its slot to another
			// operation after ranking. The original reservation now wins,
			// without skipping any source or callback checks.
			if scenario == "store-busy" || scenario == "publish-store-busy" || scenario == "publish-store-capacity" {
				if want.ticket != nil || want.err == nil || got.err != nil || got.reason != "accepted" ||
					got.ticket == nil || got.ticket.private.preparing.Load() || !got.ticket.Current() ||
					got.ticket.private.key.Target != originalFacts.Query.Target.Identity ||
					got.ticket.private.store.ticketCount() > maxRuntimeEnhancementTargetPairs ||
					scenario != "store-busy" && (got.calls[1] != want.calls[1] || got.calls[2] != want.calls[2] || got.calls[3] != want.calls[3] || got.calls[5] != want.calls[5]) {
					t.Fatal("reservation lost its slot or skipped original source checks", got.reason, got.err, got.calls, want.calls)
				}
				return
			}
			if !reflect.DeepEqual(got.ranked, want.ranked) || (got.ticket == nil) != (want.ticket == nil) || !errors.Is(got.err, want.err) || !slices.Equal(got.calls, want.calls) {
				t.Fatalf("original return/calls changed: got err=%v calls=%v; want err=%v calls=%v", got.err, got.calls, want.err, want.calls)
			}
			wantReason := map[string]string{"cold-exact-target": "accepted", "hot": "accepted", "context-done": "context_done", "admission-withdrawn": "admission_current",
				"key-invalid": "key_invalid", "lease-source-unavailable": "lease_current", "chain-count": "candidate_chain_count", "original-missing": "original_candidate_missing",
				"chain-withdrawn": "chain_capture", "chain-missing": "chain_candidate_missing", "chain-duplicate": "chain_candidate_duplicate", "rank-prepare": "rank_prepare",
				"store-busy": "store_busy", "store-prune": "store_prune", "store-capacity": "store_capacity", "rank": "rank", "post-rank-context": "post_rank_context_done",
				"post-rank-admission": "post_rank_admission_current", "post-rank-lease": "post_rank_lease_current", "ticket-current": "ticket_current",
				"publish-store-busy": "publish_store_busy", "publish-store-prune": "publish_store_prune", "publish-store-capacity": "publish_store_capacity"}[scenario]
			if got.reason != wantReason {
				t.Fatalf("reason got %q want %q", got.reason, wantReason)
			}
			if got.ticket != nil {
				if got.ticket.private.issued != want.ticket.private.issued || got.ticket.private.until != want.ticket.private.until ||
					got.ticket.HealthReadStage() != want.ticket.HealthReadStage() || !reflect.DeepEqual(got.ticket.Health(), want.ticket.Health()) ||
					got.ticket.private.key != want.ticket.private.key || !sameScopedSelectionQuery(got.ticket.private.facts.Query, want.ticket.private.facts.Query) {
					t.Fatal("diagnostic changed original target, health or ticket window")
				}
				if scenario == "cold-exact-target" && (got.ticket.private.key.Target != originalFacts.Query.Target.Identity || got.ticket.HealthReadStage() != "view_missing" ||
					got.ranked.OrderedCandidateIdentities[0] != originalFacts.Query.OriginalCandidateIdentity || len(got.ticket.Health().Health) != 0) {
					t.Fatal("cold read was treated as preparation rejection or fabricated target learning")
				}
			}
			if version != f.svc.stateStore().versionLocked() || !reflect.DeepEqual(originalRaw, f.svc.stateStore().state) {
				t.Fatal("selection diagnostic changed durable user state or authority")
			}
		})
	}
}

func selectionPrepareDiagnosticFillTickets(store *runtimeScopedSelectionStore, now int64) {
	for store.ticketCount() < maxRuntimeEnhancementTargetPairs {
		if !store.reserve(&RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{until: now + 1000}}, now) {
			panic("fixture capacity")
		}
	}
}

func TestScopedSelectionPrepareDiagnosticNilSafeAndEarliestGuard(t *testing.T) {
	var learner *RuntimeEnhancementTargetLearner
	for _, row := range []struct {
		ctx     context.Context
		learner *RuntimeEnhancementTargetLearner
		reason  string
	}{
		{nil, nil, "context_missing"}, {context.Background(), learner, "learner_current"}, {context.Background(), &RuntimeEnhancementTargetLearner{}, "learner_current"},
	} {
		ranked, ticket, reason, err := row.learner.PrepareSelectionWithReason(row.ctx, nil)
		if reason != row.reason || ticket != nil || !reflect.DeepEqual(ranked, routing.ScopedNativeRankResult{}) || !errors.Is(err, ErrRuntimeEnhancementTargetLearning) {
			t.Fatal("nil guard fabricated preparation", reason, err)
		}
	}
	f := newSelectionFixture(t)
	for _, w := range []RuntimeEnhancementTargetSelectionAdmissionWitness{nil, (*selectionTestAdmission)(nil)} {
		_, ticket, reason, err := f.learner.PrepareSelectionWithReason(context.Background(), w)
		if reason != "admission_current" || ticket != nil || !errors.Is(err, ErrRuntimeEnhancementTargetLearning) {
			t.Fatal("missing private witness created authority", reason, err)
		}
	}
}

func TestScopedSelectionPrepareDiagnosticChangedLeaseDoesNotRetryOrRevive(t *testing.T) {
	f := newSelectionFixture(t)
	w := &selectionPrepareDiagnosticAdmission{base: f.admission}
	w.onFacts = func(int64) { f.reader.graph.Publication.NativeEpoch++ }
	sourceCalls := f.reader.sourceCalls.Load()
	ranked, ticket, reason, err := f.learner.PrepareSelectionWithReason(context.Background(), w)
	if reason != "lease_current" || ticket != nil || !reflect.DeepEqual(ranked, routing.ScopedNativeRankResult{}) || !errors.Is(err, ErrRuntimeEnhancementTargetLearning) ||
		w.currentCalls.Load() != 1 || w.leases.Load() != 1 || w.facts.Load() != 1 || f.reader.sourceCalls.Load()-sourceCalls != 2 || !f.lease.private.retired.Load() {
		t.Fatal("changed original source was retried or lent diagnostic authority", reason, err)
	}
	f.reader.graph.Publication.NativeEpoch--
	_, ticket, reason, err = f.learner.PrepareSelectionWithReason(context.Background(), w)
	if reason != "learner_current" || ticket != nil || !errors.Is(err, ErrRuntimeEnhancementTargetLearning) || w.facts.Load() != 1 {
		t.Fatal("restoring displayed source revived the original retired lease", reason, err)
	}
}

func TestScopedSelectionPrepareDiagnosticAcceptedLabelDoesNotRenewTicket(t *testing.T) {
	f := newSelectionFixture(t)
	_, ticket, reason, err := f.learner.PrepareSelectionWithReason(context.Background(), f.admission)
	if err != nil || reason != "accepted" || ticket == nil {
		t.Fatal("original cold preparation rejected", reason, err)
	}
	issued, until := ticket.private.issued, ticket.private.until
	f.clock.Store(until)
	if ticket.Current() || ticket.private.issued != issued || ticket.private.until != until || reason != "accepted" {
		t.Fatal("detached accepted label renewed or replaced a live ticket fence")
	}
}

func TestScopedSelectionPrepareDiagnosticConcurrentReasonsAreCallerLocal(t *testing.T) {
	f := newSelectionFixture(t)
	start := make(chan struct{})
	var workers sync.WaitGroup
	for i := 0; i < 32; i++ {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			<-start
			ctx := context.Background()
			w := &selectionTestAdmission{lease: f.lease, facts: cloneSelectionAdmission(f.admission.facts)}
			w.current.Store(true)
			wantReason := "accepted"
			switch i % 4 {
			case 0:
				ctx = nil
				wantReason = "context_missing"
			case 1:
				w.current.Store(false)
				wantReason = "admission_current"
			case 2:
				w.facts.Query.Target.Identity.Port = 0
				wantReason = "key_invalid"
			}
			ranked, ticket, reason, err := f.learner.PrepareSelectionWithReason(ctx, w)
			if wantReason == "accepted" && (reason == "store_busy" || reason == "publish_store_busy") {
				if ticket != nil || !errors.Is(err, context.DeadlineExceeded) {
					t.Error("busy caller borrowed accepted ticket", reason, err)
				}
				return
			}
			if reason != wantReason || (ticket != nil) != (wantReason == "accepted") || (err == nil) != (wantReason == "accepted") {
				t.Error("another caller's decision leaked", reason, wantReason, err)
			}
			if ticket != nil && (ticket.private.key.Target != w.facts.Query.Target.Identity || ranked.OrderedCandidateIdentities[0] != w.facts.Query.OriginalCandidateIdentity) {
				t.Error("accepted diagnostic substituted target/candidate authority")
			}
		}(i)
	}
	close(start)
	workers.Wait()
}

// The historical two-visit oracle uses the same capacity and rollback
// conditions. Production reclaims slots directly, with no global sweep.
func (s *runtimeScopedSelectionStore) pruneReference(now int64) bool {
	if now < s.clock.Load() {
		return false
	}
	s.clock.Store(now)
	for i := range s.tickets {
		if t := s.tickets[i].Load(); t != nil && t.private.vacant(now) {
			s.release(t)
		}
	}
	s.prunePriors(now)
	return true
}
