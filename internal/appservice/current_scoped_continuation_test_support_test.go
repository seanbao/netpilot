package appservice

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ncruces/go-sqlite3/driver"
	"github.com/seanbao/netpilot/internal/routing"
)

// Current public exact-rule consent and opaque Core flows over the trusted
// Native test port. Controlled windows prove Core custody and SQLite behavior,
// not actual socket throughput, Android performance or download completion.
func currentScopedContinuationRepeatedReversals(t *testing.T) {
	for _, row := range []uint32{0, 1} {
		for _, rawFirst := range []bool{false, true} {
			// Like the consecutive reversal matrix, each independent database
			// performs real synchronous commits. Keep the production deadline
			// per window without racing four unrelated SQLite fixtures.
			t.Run(fmt.Sprintf("row%d-rawFirst%t", row, rawFirst), func(t *testing.T) {
				store, err := newFileStore(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				c := newCurrentScopedReviewFixture(t, store, row)
				original, trialMetadata := c.original, c.trial.Metadata()
				guard := c.f.health(t).ChainGuard
				phases := []struct {
					candidate    int
					rate         int64
					want         int
					upper, lower uint64
				}{
					{1, 128_000, 0, 128_000, 256_000},
					{0, 64_000, 1, 64_000, 128_000},
					{1, 32_000, 0, 32_000, 64_000},
					{0, 32_000, 0, 0, 0},
					{0, 128_000, 0, 32_000, 128_000},
				}
				var firstReviews []runtimeTransferReview
				for phase, p := range phases {
					for n := 1; n <= 3; n++ {
						c.stream(t, fmt.Sprintf("continuation-%d-%d", phase, n), p.candidate, nil, p.rate, rawFirst, false)
						d := c.decision(t)
						if !reflect.DeepEqual(original.Samples, d.Samples) || !reflect.DeepEqual(original.Trial, d.Trial) ||
							!reflect.DeepEqual(original.Baseline, d.Baseline) || original.CreatedUnixMS != d.CreatedUnixMS ||
							original.ValidUntilUnixMS != d.ValidUntilUnixMS || original.RelearnAfterUnixMS != d.RelearnAfterUnixMS || c.trial.Metadata() != trialMetadata {
							t.Fatal("continuation changed immutable cohort, identity, lifetime or allowance")
						}
						if err := validateScopedTransferState(defaultScopedTransferStoredEntry(t, c.f)); err != nil {
							t.Fatalf("phase%d stream%d: %v", phase, n, err)
						}
						if phase > 0 {
							if !reflect.DeepEqual(firstReviews, d.Reviews) || d.ReviewContinuation == nil {
								t.Fatal("continuation overwrote first review history")
							}
							want := uint32(phase)
							if n == 3 {
								want++
							}
							if d.ReviewContinuation.Generation != want {
								t.Fatal("wrong evidence generation", d.ReviewContinuation.Generation, want)
							}
						}
						if n < 3 {
							continue
						}
						if phase == 0 {
							firstReviews = d.Reviews
						}
						h := c.f.health(t)
						rank := c.f.rank(t, h)
						comparison := h.TransferComparison
						wantPath, ok := scopedTransferCandidatePath(c.f.learner.private, c.f.query, c.f.query.Candidates[p.want].Identity)
						if !ok {
							t.Fatal("actual candidate path missing")
						}
						if p.lower == 0 {
							if comparison != nil || rank.Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer {
								t.Fatal("equal intervals recovered stale preference")
							}
						} else if comparison == nil || comparison.Candidate != wantPath || comparison.BaselineUpperBPS != p.upper || comparison.CandidateLowerBPS != p.lower || rank.OrderedCandidateIdentities[0] != c.f.query.Candidates[p.want].Identity {
							t.Fatalf("phase%d reused superseded samples or failed routing: comparison=%+v rank=%+v", phase, comparison, rank)
						}
						if h.Trial != nil || h.TransferTrialPreference != nil || c.trial.Current() {
							t.Fatal("new review reissued credits")
						}
						if h.ChainGuard != nil && (guard == nil || !reflect.DeepEqual(h.ChainGuard.Metadata(), guard.Metadata())) {
							t.Fatal("review minted another native guard identity or lifetime")
						}
						loaded, err := store.coreState.Load()
						if err != nil || !reflect.DeepEqual(loaded.state.RuntimeScopedTargetCache, store.state.RuntimeScopedTargetCache) {
							t.Fatal("persisted comparison/watermarks lost", err)
						}
					}
				}
				c.replayAll(t)
				d := c.decision(t)
				if runtimeTransferDecisionComparison(d, original.ValidUntilUnixMS) != nil {
					t.Fatal("continuation renewed original TTL")
				}
				currentScopedContinuationCorruption(t, c)
				c.stream(t, "continuation-changed-peer", 0, nil, 256_000, rawFirst, true)
				d = c.decision(t)
				h := c.f.health(t)
				if d.ReviewInvalidatedBy == nil || h.TransferComparison != nil || h.Trial != nil || h.TransferTrialPreference != nil {
					t.Fatal("actual identity change retained current comparison")
				}
				if err := validateScopedTransferState(defaultScopedTransferStoredEntry(t, c.f)); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

// Cancel the delivery context at the actual SQLite COMMIT. The raw record
// may survive, but no live authorization, ACK or extra sample may escape.
// A retry can reuse only the original, still-current flow and observation.
func TestTransferProgressCancelledDuringCommit(t *testing.T) {
	for _, row := range []uint32{0, 1} {
		for _, seq := range []int64{1, 2} {
			t.Run(fmt.Sprintf("row%d-window%d", row, seq), func(t *testing.T) {
				store, err := newFileStore(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				f := newDefaultScopedTransfer(t, store, row, false)
				flow := f.open(t, "original-stream", 0, nil)
				const rate = currentScopedReviewOriginalRate
				if seq == 2 {
					f.window(t, flow, 1, rate)
				}
				facts := scopedProgressWindowFacts(flow, f.clock, seq, time.Second, rate)
				w := &enhancementLearningTestWitness{lease: flow.private.lease, current: true, facts: facts}
				batch := []RuntimeEnhancementTargetOutcomeWitness{w}
				original := cloneScopedTransferStream(&flow.private.stream)
				before := store.versionLocked()
				db := store.coreState.history.db
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				hook := func(fn func() bool) {
					t.Helper()
					conn, err := db.Conn(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					defer conn.Close()
					if err := conn.Raw(func(c any) error {
						c.(driver.Conn).Raw().CommitHook(fn)
						return nil
					}); err != nil {
						t.Fatal(err)
					}
				}
				hook(func() bool {
					cancel()
					return true
				})
				res, err := f.learner.IngestPending(ctx, batch)
				hook(nil)
				entry := f.entry(t)
				if ctx.Err() == nil || err == nil || res.Accepted != 0 || store.versionLocked().Generation != before.Generation+1 ||
					entry.nativeAuthenticated || entry.nativeAuthenticationOrigin != nativeAuthenticationPostPersistFlowWithdraw ||
					!flow.Current() || !reflect.DeepEqual(original, &flow.private.stream) {
					t.Fatal("cancelled commit lost custody or advanced a live cursor", ctx.Err(), err, res, entry.nativeAuthenticationOrigin)
				}
				res, err = f.learner.IngestPending(t.Context(), batch)
				if err != nil || res.Accepted != 1 || !f.entry(t).nativeAuthenticated || !flow.Current() {
					t.Fatal("same pending window did not recover", res, err)
				}
				version := store.versionLocked()
				res, err = f.learner.IngestPending(t.Context(), batch)
				if err != nil || res.Accepted != 0 || res.Ignored != 1 || store.versionLocked() != version {
					t.Fatal("duplicate progress advanced the ledger", res, err)
				}
				for i := seq + 1; i <= 3; i++ {
					f.window(t, flow, i, rate)
				}
				entry = f.entry(t)
				if entry.transfer == nil || len(entry.transfer.Decision.Samples) != 1 || f.health(t).Trial != nil {
					t.Fatal("retried stream counted as more than one sample or earned another trial")
				}
			})
		}
	}
}

func currentScopedContinuationCorruption(t *testing.T, c *currentScopedReviewFixture) {
	t.Helper()
	for name, mutate := range map[string]func(*runtimeTransferDecision){
		"orphan":         func(d *runtimeTransferDecision) { d.RetiredAtUnixMS = 0 },
		"generation":     func(d *runtimeTransferDecision) { d.ReviewContinuation.Generation = 0 },
		"old source":     func(d *runtimeTransferDecision) { d.ReviewContinuation.Latest[0].Source = "initial_baseline" },
		"duplicate path": func(d *runtimeTransferDecision) { d.ReviewContinuation.Latest[1] = d.ReviewContinuation.Latest[0] },
		"old admission":  func(d *runtimeTransferDecision) { d.ReviewContinuation.Latest[0].Samples[0].AdmissionUnixNS = 1 },
		"trial marker": func(d *runtimeTransferDecision) {
			d.ReviewContinuation.Latest[0].Samples[0].Sample.TrialIdentitySHA256 = d.Trial.IdentitySHA256
		},
		"foreign node": func(d *runtimeTransferDecision) {
			d.ReviewContinuation.Latest[0].Samples[0].Sample.AdapterChain = []string{"other"}
		},
		"old floor":          func(d *runtimeTransferDecision) { d.ReviewContinuation.AdmissionFloorUnixNS = 1 },
		"missing watermarks": func(d *runtimeTransferDecision) { d.ReviewContinuation.Pending = nil },
		"forged comparison": func(d *runtimeTransferDecision) {
			d.ReviewContinuation.CurrentComparisonIdentitySHA256 = "sha256:" + strings.Repeat("e", 64)
		},
		"unbounded paths": func(d *runtimeTransferDecision) {
			d.ReviewContinuation.Latest = append(d.ReviewContinuation.Latest, d.ReviewContinuation.Latest[0])
		},
	} {
		bad := defaultScopedTransferStoredEntry(t, c.f)
		mutate(&bad.Transfer.Decision)
		if validateScopedTransferState(bad) == nil {
			t.Fatal("corrupt continuation accepted", name)
		}
	}
}

func currentScopedContinuationWriteFailure(t *testing.T) {
	t.Parallel()
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := newCurrentScopedReviewFixture(t, store, 1)
	trialMetadata := c.trial.Metadata()
	for n := 1; n <= 5; n++ {
		candidate, rate := 1, int64(128_000)
		if n > 3 {
			candidate, rate = 0, 64_000
		}
		c.stream(t, fmt.Sprintf("continuation-before-failure-%d", n), candidate, nil, rate, false, false)
	}
	if c.f.clock.Load()+3100 >= c.f.lease.Binding().ValidUntilUnixMS {
		c.f.freshCapture(t)
	}
	flow := c.f.open(t, "continuation-decisive-sixth", 0, nil)
	for seq := int64(1); seq <= 2; seq++ {
		c.f.window(t, flow, seq, 64_000)
	}
	facts := scopedTransferNextFacts(flow, c.f.clock, 3, time.Second, 64_000)
	oldEntry := c.f.entry(t)
	oldTicket := currentScopedContinuationTicket(t, c)
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER fail_continuation BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'injected review failure'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := defaultScopedTransferIngest(c.f, facts); err == nil {
		t.Fatal("write failure ignored")
	}
	if !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) {
		t.Fatal("failed commit partially changed comparison")
	}
	h := c.f.health(t)
	if h.TransferComparison != nil || h.Trial != nil || h.TransferTrialPreference != nil || c.f.rank(t, h).Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer {
		t.Fatal("write failure returned executable stale plan")
	}
	if oldTicket.Current() {
		t.Fatal("failure left the previously issued comparison ticket executable")
	}
	if _, err := db.Exec("DROP TRIGGER fail_continuation"); err != nil {
		t.Fatal(err)
	}
	// An unrelated public-scoped target and a healthy non-decisive stream must
	// not unblock this key or let its old comparison ticket execute again.
	other := c.f.query
	other.Target.Identity.Value = "unrelated-continuation.example"
	admission := c.f.admission("unrelated-after-failure", 0, nil)
	admission.facts.Query = other
	unrelated, err := c.f.learner.AdmitEstablishedFlow(admission)
	if err != nil {
		t.Fatal(err)
	}
	c.f.window(t, unrelated, 1, 256_000)
	if c.f.health(t).TransferComparison != nil || oldTicket.Current() {
		t.Fatal("unrelated target write restored failed comparison")
	}
	healthy := c.f.open(t, "same-key-nondecisive-after-failure", 1, nil)
	c.f.window(t, healthy, 1, 128_000)
	if c.f.health(t).TransferComparison != nil || oldTicket.Current() {
		t.Fatal("nondecisive same-key window restored failed comparison")
	}
	// Keep the ORIGINAL decisive event time; unrelated observation moved the
	// controlled clock forward, not that old immutable pending window.
	if result, err := defaultScopedTransferIngest(c.f, facts); err != nil || result.Accepted != 1 || result.Ignored != 0 {
		t.Fatal("original pending window retry failed", result, err)
	}
	h = c.f.health(t)
	if h.TransferComparison == nil || c.f.rank(t, h).OrderedCandidateIdentities[0] != c.f.query.Candidates[1].Identity || c.decision(t).ReviewContinuation.Generation != 2 {
		t.Fatalf("retry did not atomically replace current comparison: comparison=%+v continuation=%+v suspended=%t", h.TransferComparison, c.decision(t).ReviewContinuation, c.trial.private.suspended.Load())
	}
	if oldTicket.Current() || scopedComparisonWriteCurrent(oldEntry) || !c.trial.private.suspended.Load() || c.trial.Current() || c.trial.Metadata() != trialMetadata {
		t.Fatal("new durable comparison revived old snapshot/ticket/trial credit")
	}
	fresh := currentScopedContinuationTicket(t, c)
	if !fresh.Current() || fresh.Health().Trial != nil || fresh.Health().TransferComparison == nil {
		t.Fatal("durable new comparison cannot issue a fresh no-trial ticket")
	}
}

func currentScopedContinuationTicket(t *testing.T, c *currentScopedReviewFixture) *RuntimeEnhancementTargetSelectionTicket {
	t.Helper()
	a := &selectionTestAdmission{lease: c.f.lease, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: c.f.query}}
	a.current.Store(true)
	for _, candidate := range c.f.query.Candidates {
		a.facts.CandidateChains = append(a.facts.CandidateChains, RuntimeEnhancementTargetSelectionCandidate{CandidateIdentity: candidate.Identity, NativeChain: scopedChainCustodyForTest(candidate.Identity, 3)})
	}
	_, ticket, err := c.f.learner.PrepareSelection(t.Context(), a)
	if err != nil || ticket == nil || !ticket.Current() || ticket.Health().TransferComparison == nil {
		t.Fatal("actual comparison preallocation ticket absent", err)
	}
	return ticket
}

func TestScopedComparisonWriteFenceSaturatesWithoutRevivingOldEpoch(t *testing.T) {
	fence := &runtimeScopedComparisonWriteFence{}
	fence.epoch.Store(math.MaxUint64 - 1)
	old := runtimeEnhancementTargetLearningEntry{comparisonFence: fence, comparisonEpoch: math.MaxUint64 - 1}
	if !scopedComparisonWriteCurrent(old) {
		t.Fatal("positive prior epoch unexpectedly denied")
	}
	fence.withdraw()
	fence.withdraw()
	if fence.epoch.Load() != math.MaxUint64 || scopedComparisonWriteCurrent(old) {
		t.Fatal("overflow revived the old epoch")
	}
	old.comparisonEpoch = math.MaxUint64
	if scopedComparisonWriteCurrent(old) {
		t.Fatal("exhausted epoch reconstructed comparison authority")
	}
}
