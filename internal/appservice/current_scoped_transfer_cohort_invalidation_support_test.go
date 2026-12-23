package appservice

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Public scope/collection, independent opaque Core flow/trial constructors and
// SQLite transactions over trusted Native-port mocks. No source/actor/socket,
// physical download, wall-clock throughput or device authority is claimed.
type currentScopedCohortFixture struct {
	f                   *legacyPositiveScopedTransfer
	baseline, candidate []*RuntimeEnhancementTargetFlow
	trial               *RuntimeEnhancementTransferTrial
	key                 runtimeEnhancementLearningKey
}

func newCurrentScopedCohort(t *testing.T, store *stateStore, direct, complete bool) *currentScopedCohortFixture {
	t.Helper()
	f := newLegacyPositiveScopedTransfer(t, store, direct)
	c := &currentScopedCohortFixture{f: f}
	for i := 0; i < 3; i++ {
		c.baseline = append(c.baseline, f.stream(t, fmt.Sprintf("cohort-base-%d", i), 0, nil, "198.51.100.1", false, nil, 64<<10))
	}
	h := f.health(t)
	if h.Trial == nil {
		t.Fatal("genuine qualified baseline did not issue finite trial")
	}
	c.trial = h.Trial
	n := 1
	if complete {
		n = 3
	}
	for i := 0; i < n; i++ {
		c.candidate = append(c.candidate, f.stream(t, fmt.Sprintf("cohort-candidate-%d", i), 1, c.trial, "198.51.100.1", false, nil, 512<<10))
	}
	c.key, _ = f.learner.private.key(f.lease, f.query, f.clock.Load())
	h = f.health(t)
	if complete && (h.TransferComparison == nil || f.rank(t, h).OrderedCandidateIdentities[0] != f.query.Candidates[1].Identity) {
		t.Fatal("positive completed cohort/candidate Rank absent")
	}
	if !complete && (h.TransferComparison != nil || f.rank(t, h).OrderedCandidateIdentities[0] != f.query.Candidates[0].Identity) {
		t.Fatal("partial cohort lost baseline before contradiction")
	}
	return c
}

func (c *currentScopedCohortFixture) entry() runtimeEnhancementTargetLearningEntry {
	return c.f.learner.private.cache.view.Load().entries[c.key]
}

func (c *currentScopedCohortFixture) next(t *testing.T, flow *RuntimeEnhancementTargetFlow, seq int64, rate int64) RuntimeEnhancementTargetOutcome {
	t.Helper()
	last := flow.private.stream.Last.Transfer.Windows[len(flow.private.stream.Last.Transfer.Windows)-1]
	// An earlier baseline flow may report later than other candidate streams.
	// Preserve its original monotonic cursor and never roll Core time backward.
	elapsed := time.Second
	if c.f.clock.Load()*1_000_000 >= last.ObservedUnixNS+int64(time.Second) {
		elapsed = time.Duration(c.f.clock.Load()*1_000_000-last.ObservedUnixNS) + time.Second
	}
	down := rate * int64(elapsed) / int64(time.Second)
	return scopedTransferNextFacts(flow, c.f.clock, seq, elapsed, down)
}

func (c *currentScopedCohortFixture) ingest(t *testing.T, flow *RuntimeEnhancementTargetFlow, facts RuntimeEnhancementTargetOutcome) {
	t.Helper()
	r, err := c.f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: flow.private.lease, current: true, facts: facts}})
	if err != nil || r.Accepted != 1 || r.Ignored != 0 {
		t.Fatal("exact original admitted active progress not accepted", r, err)
	}
}

func (c *currentScopedCohortFixture) contrary(t *testing.T, baseline bool) (*RuntimeEnhancementTargetFlow, RuntimeEnhancementTargetOutcome) {
	t.Helper()
	flow, rate := c.candidate[len(c.candidate)-1], int64(16<<10)
	if baseline {
		flow, rate = c.baseline[len(c.baseline)-1], 2<<20
	}
	var last RuntimeEnhancementTargetOutcome
	for seq := int64(4); seq <= 12; seq++ {
		last = c.next(t, flow, seq, rate)
		c.ingest(t, flow, last)
		if c.entry().transfer.Decision.CohortInvalidatedBy != nil {
			return flow, last
		}
	}
	t.Fatal("real continued contrary active segment failed to withdraw optimistic cohort")
	return nil, last
}

func (c *currentScopedCohortFixture) retired(t *testing.T) {
	t.Helper()
	h := c.f.health(t)
	if h.Trial != nil || h.TransferComparison != nil || h.TransferTrialPreference != nil || h.TransferCollectionPreference == nil || !h.TransferCollectionPreference.TrialEnded || c.trial.Current() {
		t.Fatal("retirement still exposes old preference or allowance", h)
	}
	ranked := c.f.rank(t, h)
	if ranked.OrderedCandidateIdentities[0] != c.f.query.Candidates[0].Identity || ranked.Plan.ReasonCode != routing.RoutePlanReasonTransferTrialEnded {
		t.Fatal("single Rank lost authorized stable baseline after retirement", ranked)
	}
	row := scopedTransferReadForTest(t, c.f.svc, c.f.lease, c.f.clock.Load())
	if row.Transfer.State != "incomparable" || row.Transfer.ComparisonIdentitySHA256 != "" || row.Transfer.RequestedDestinationRelation != "" {
		t.Fatal("detached read still promises an executable comparison", row.Transfer)
	}
}

func currentScopedCohortContraryAndRestart(t *testing.T) {
	for _, direct := range []bool{false, true} {
		for _, baseline := range []bool{false, true} {
			t.Run(fmt.Sprintf("direct%t-baseline%t", direct, baseline), func(t *testing.T) {
				dir := t.TempDir()
				store, err := newFileStore(dir)
				if err != nil {
					t.Fatal(err)
				}
				c := newCurrentScopedCohort(t, store, direct, true)
				before := cloneScopedTransferState(c.entry().transfer)
				business := cloneStateFile(store.state)
				flow, last := c.contrary(t, baseline)
				after := c.entry().transfer.Decision
				if after.CohortInvalidatedBy == nil || !reflect.DeepEqual(before.Decision.Samples, after.Samples) || !reflect.DeepEqual(before.Decision.Trial, after.Trial) || after.ValidUntilUnixMS != before.Decision.ValidUntilUnixMS || !flow.Current() {
					t.Fatal("withdrawal changed original cohort/credit/expiry or interrupted existing flow")
				}
				for _, record := range c.entry().snapshot.Records {
					if record.Summary.FailureCount != 0 {
						t.Fatal("speed reversal became target unreachability", record)
					}
				}
				if !reflect.DeepEqual(business.Profiles, store.state.Profiles) || !reflect.DeepEqual(business.MetricSamples, store.state.MetricSamples) || !reflect.DeepEqual(business.DecisionCache, store.state.DecisionCache) {
					t.Fatal("target-local withdrawal changed user/global state")
				}
				if err := validateRuntimeTransferCohortInvalidation(after); err != nil {
					t.Fatal(err)
				}
				c.retired(t)
				raw, version := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache), store.versionLocked()
				r, err := c.f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: flow.private.lease, current: true, facts: last}})
				if err != nil || r.Accepted != 0 || r.Ignored != 1 || !reflect.DeepEqual(raw, store.state.RuntimeScopedTargetCache) || version != store.versionLocked() {
					t.Fatal("exact late replay renewed retirement/raw window", r, err)
				}
				if err := c.f.svc.Close(); err != nil {
					t.Fatal(err)
				}
				reopened, err := newFileStore(dir)
				if err != nil {
					t.Fatal(err)
				}
				resumed := newServiceWithStore(reopened)
				defer resumed.Close()
				if !reflect.DeepEqual(raw, reopened.state.RuntimeScopedTargetCache) || len(reopened.enhancementGrantCommitted) != 0 || c.trial.Current() || flow.Current() {
					t.Fatal("SQLite restart lost original withdrawal or revived private actors")
				}
				inert := newRuntimeEnhancementTargetLearningStore(reopened.state.RuntimeScopedTargetCache)
				for _, entry := range inert.view.Load().entries {
					if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil {
						t.Fatal("raw reload minted current comparison/allowance")
					}
				}
			})
		}
	}
}

func currentScopedCohortCollectionWitness(t *testing.T) {
	c := newCurrentScopedCohort(t, nil, false, false)
	item := cloneScopedTransferState(c.entry().transfer).Decision
	flow, _ := c.contrary(t, false)
	retired := c.entry().transfer.Decision
	if retired.CohortInvalidatedBy == nil || len(item.Samples) != 4 || !flow.Current() {
		t.Fatal("real collection-stage contradiction lacked retained flow witness")
	}
	sample := retired.CohortInvalidatedBy.Evidence.Sample
	admitted, now := retired.CohortInvalidatedBy.Evidence.AdmissionUnixNS, retired.CohortInvalidatedBy.InvalidatedAtUnixMS
	if got, changed := invalidateRuntimeTransferCohort(item, sample, admitted, now); !changed || validateRuntimeTransferCohortInvalidation(got) != nil {
		t.Fatal("exact independently observed witness failed pure validator")
	}
	for name, mutate := range map[string]func(*runtimeTransferSample){
		"continued_fast": func(s *runtimeTransferSample) { s.DownloadBytes = 3_072_000 }, "idle": func(s *runtimeTransferSample) { s.DownloadBytes = 0 }, "too_short": func(s *runtimeTransferSample) { s.Windows = 2 },
		"overlap": func(s *runtimeTransferSample) { s.StartedUnixNS = item.Samples[3].StartedUnixNS }, "other_stream": func(s *runtimeTransferSample) { s.StreamSHA256 = item.Samples[0].StreamSHA256 },
		"other_chain": func(s *runtimeTransferSample) { s.AdapterChain = []string{"unrelated"} }, "other_destination": func(s *runtimeTransferSample) { s.RequestedAddress = "198.51.100.2" },
		"lost_trial": func(s *runtimeTransferSample) { s.TrialIdentitySHA256 = "" }, "future": func(s *runtimeTransferSample) { s.ObservedUnixNS = (now + 1000) * 1_000_000 },
	} {
		t.Run(name, func(t *testing.T) {
			// Corruption is confined to detached PURE validation inputs, never to
			// a retained actual flow, window, actor or execution capability.
			bad := sample
			mutate(&bad)
			if _, changed := invalidateRuntimeTransferCohort(item, bad, admitted, now); changed {
				t.Fatal("ambiguous witness withdrew current cohort")
			}
			corrupt := persistentScopedClone(retired)
			corrupt.CohortInvalidatedBy.Evidence.Sample = bad
			if validateRuntimeTransferCohortInvalidation(corrupt) == nil {
				t.Fatal("invalid persisted withdrawal witness accepted")
			}
		})
	}
	if _, changed := invalidateRuntimeTransferCohort(item, sample, admitted, item.ValidUntilUnixMS); changed {
		t.Fatal("expired cohort revived")
	}
	noisy := persistentScopedClone(item)
	noisy.Samples[3].DownloadBytes = 3 * 65_537
	if _, changed := invalidateRuntimeTransferCohort(noisy, sample, admitted, now); changed {
		t.Fatal("insignificant early rate noise spent trial authority")
	}
}

func currentScopedCohortIdleAndAtomicFailure(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := newCurrentScopedCohort(t, store, false, true)
	flow := c.candidate[len(c.candidate)-1]
	for seq := int64(4); seq <= 6; seq++ {
		c.ingest(t, flow, c.next(t, flow, seq, 0))
	}
	if c.entry().transfer.Decision.CohortInvalidatedBy != nil || !c.trial.Current() {
		t.Fatal("normal pause/idle withdrew active trial")
	}
	var pending RuntimeEnhancementTargetOutcome
	for seq := int64(7); seq <= 15; seq++ {
		facts := c.next(t, flow, seq, 16<<10)
		base := c.entry()
		stream := cloneScopedTransferStream(&flow.private.stream)
		checks := newLearningSourceChecks(t.Context())
		projected, accepted := c.f.learner.private.transferOutcome(&checks, base, facts, c.f.clock.Load(), stream, nil)
		if !accepted {
			t.Fatal("valid original native segment failed detached pre-write projection")
		}
		if projected.transfer.Decision.CohortInvalidatedBy != nil {
			pending = facts
			break
		}
		c.ingest(t, flow, facts)
	}
	if pending.Flow == nil {
		t.Fatal("no qualified contrary pending segment")
	}
	raw, progress, version := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache), flow.private.stream.Progress, store.versionLocked()
	db := store.runtimeHistory.(*sqliteRuntimeHistoryStore).db
	if _, err := db.Exec("CREATE TRIGGER fail_current_cohort BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'controlled cohort write failure'); END"); err != nil {
		t.Fatal(err)
	}
	w := &enhancementLearningTestWitness{lease: flow.private.lease, current: true, facts: pending}
	r, err := c.f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err == nil || r.Accepted != 0 || !reflect.DeepEqual(raw, store.state.RuntimeScopedTargetCache) || !reflect.DeepEqual(progress, flow.private.stream.Progress) || version != store.versionLocked() || c.trial.Current() {
		t.Fatal("failed SQLite withdrawal published raw/cursor/old executable credit", r, err)
	}
	h := c.f.health(t)
	if h.TransferComparison != nil || h.Trial != nil || h.TransferCollectionPreference == nil || !h.TransferCollectionPreference.TrialEnded {
		t.Fatal("failed decisive save republished old speed preference", h)
	}
	if _, err := db.Exec("DROP TRIGGER fail_current_cohort"); err != nil {
		t.Fatal(err)
	}
	c.ingest(t, flow, pending)
	if c.entry().transfer.Decision.CohortInvalidatedBy == nil {
		t.Fatal("same original intact fact could not retry durable withdrawal")
	}
	c.retired(t)
}

func currentScopedCohortIncomplete(t *testing.T) {
	for _, direct := range []bool{false, true} {
		t.Run(fmt.Sprint(direct), func(t *testing.T) {
			c := newCurrentScopedCohort(t, nil, direct, false)
			before := cloneScopedTransferState(c.entry().transfer)
			flow, _ := c.contrary(t, false)
			after := c.entry().transfer.Decision
			if after.CohortInvalidatedBy == nil || len(after.Samples) != 4 || !reflect.DeepEqual(before.Decision.Trial, after.Trial) || !reflect.DeepEqual(before.Decision.Samples, after.Samples) || !flow.Current() || flow.private.stream.Progress.Terminal {
				t.Fatal("incomplete trial retained optimism, renewed credit or closed original flow")
			}
			c.retired(t)
		})
	}
}

func currentScopedCohortExpiredAdmission(t *testing.T) {
	c := newCurrentScopedCohort(t, nil, false, true)
	flow := c.candidate[len(c.candidate)-1]
	originalDeadline := flow.private.positiveUntil
	before := cloneScopedTransferState(c.entry().transfer)
	remaining := time.UnixMilli(originalDeadline).Sub(time.Unix(0, flow.private.stream.Last.Transfer.Windows[len(flow.private.stream.Last.Transfer.Windows)-1].ObservedUnixNS)) + time.Millisecond
	facts := scopedTransferNextFacts(flow, c.f.clock, 4, remaining, 16<<10)
	r, err := c.f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: flow.private.lease, current: true, facts: facts}})
	if err == nil && (r.Accepted != 0 || r.Ignored != 1) {
		t.Fatal("expired original observation admitted positive/contrary evidence", r)
	}
	if !reflect.DeepEqual(before, c.entry().transfer) || flow.Current() || flow.private.positiveUntil != originalDeadline {
		t.Fatal("late progress renewed admission or altered old cohort")
	}
	// Explicit reuse, not new unique source/ABA evidence.
	t.Run("existing-source-ABA-revoke-control", TestScopedTransferNativeSourceABAAndGrantRevokeRetireObservationIndependently)
}
