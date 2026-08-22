package appservice

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Public exact-rule0/1 consent and the actual opaque Core collection/flow/trial
// constructors over existing trusted Native test ports. This proves Core and
// SQLite contracts, not native sockets, real rates or Android/device behavior.
type currentScopedReviewFixture struct {
	f        *defaultScopedTransferFixture
	trial    *RuntimeEnhancementTransferTrial
	original runtimeTransferDecision
	reports  []RuntimeEnhancementTargetOutcome
}

const currentScopedReviewOriginalRate int64 = 256000

func newCurrentScopedReviewFixture(t *testing.T, store *stateStore, row uint32) *currentScopedReviewFixture {
	t.Helper()
	c := &currentScopedReviewFixture{f: newDefaultScopedTransfer(t, store, row, false)}
	for i := 0; i < 3; i++ {
		c.stream(t, fmt.Sprintf("review-original-%d", i), 0, nil, currentScopedReviewOriginalRate, false, false)
	}
	h := c.f.health(t)
	if h.Trial == nil || h.TransferTrialPreference == nil {
		t.Fatal("three independent original streams did not issue actual bounded trial")
	}
	c.trial = h.Trial
	for i := 0; i < 3; i++ {
		c.stream(t, fmt.Sprintf("review-trial-%d", i), 1, c.trial, currentScopedReviewOriginalRate*4, false, false)
	}
	c.original = c.decision(t)
	h = c.f.health(t)
	if h.TransferComparison == nil || h.TransferComparison.BaselineSamples != 3 || h.TransferComparison.CandidateSamples != 3 ||
		c.f.rank(t, h).OrderedCandidateIdentities[0] != c.f.query.Candidates[1].Identity || len(c.original.Samples) != 6 || c.original.Trial == nil {
		t.Fatal("full public-scope original3+trial3 cohort/comparison not established", h)
	}
	return c
}

func (c *currentScopedReviewFixture) decision(t *testing.T) runtimeTransferDecision {
	t.Helper()
	entry := c.f.entry(t)
	if entry.transfer == nil {
		t.Fatal("actual scoped review decision missing")
	}
	return cloneScopedTransferState(entry.transfer).Decision
}

func (c *currentScopedReviewFixture) stream(t *testing.T, id string, candidate int, trial *RuntimeEnhancementTransferTrial, rate int64, rawFirst, changed bool) RuntimeEnhancementTargetOutcome {
	t.Helper()
	if c.f.clock.Load()+3100 >= c.f.lease.Binding().ValidUntilUnixMS {
		c.f.freshCapture(t) // New metadata only; original samples/trial/deadline stay fixed.
	}
	admission := c.f.admission(id, candidate, trial)
	if changed {
		admission.facts.RequestedAddress = "198.51.100.2"
	}
	if rawFirst {
		before, version := cloneRuntimeEnhancementTargetCacheState(c.f.svc.stateStore().state.RuntimeScopedTargetCache), c.f.svc.stateStore().versionLocked()
		detached := cloneScopedTransferFacts(admission.facts)
		detached.Kind = "transport_progress"
		detached.ObservedUnixNS += int64(time.Second)
		detached.ObservedAtUnixMS = detached.ObservedUnixNS / 1_000_000
		detached.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, StartedUnixNS: admission.facts.StartedUnixNS,
			ObservedUnixNS: detached.ObservedUnixNS, ElapsedNS: int64(time.Second), UploadEndBytes: 100, DownloadEndBytes: rate}}
		c.f.clock.Store(detached.ObservedAtUnixMS)
		result, err := c.f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{
			lease: c.f.lease, current: true, facts: detached}})
		if err != nil || result.Accepted != 0 || result.Ignored != 1 || !reflect.DeepEqual(before, c.f.svc.stateStore().state.RuntimeScopedTargetCache) || version != c.f.svc.stateStore().versionLocked() {
			t.Fatal("unadmitted raw-first bytes changed current comparison/authority", result, err)
		}
	}
	flow, err := c.f.learner.AdmitEstablishedFlow(admission)
	if err != nil || flow == nil || !flow.Current() {
		t.Fatal("ordinary later stream lacked independent opaque admission", err)
	}
	var facts RuntimeEnhancementTargetOutcome
	for seq := int64(1); seq <= 3; seq++ {
		facts = c.f.window(t, flow, seq, rate)
		c.reports = append(c.reports, facts)
	}
	return facts
}

func (c *currentScopedReviewFixture) replayAll(t *testing.T) {
	t.Helper()
	before, version := cloneRuntimeEnhancementTargetCacheState(c.f.svc.stateStore().state.RuntimeScopedTargetCache), c.f.svc.stateStore().versionLocked()
	for _, facts := range c.reports {
		result, err := c.f.learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{
			lease: facts.Flow.private.lease, current: true, facts: facts}})
		if err != nil || result.Accepted != 0 || result.Ignored != 1 {
			t.Fatal("old immutable flow window replayed", result, err)
		}
	}
	if !reflect.DeepEqual(before, c.f.svc.stateStore().state.RuntimeScopedTargetCache) || version != c.f.svc.stateStore().versionLocked() {
		t.Fatal("old flow reports renewed original review/credit/deadline")
	}
}

func currentScopedReviewConsecutiveRateReversal(t *testing.T) {
	for _, row := range []uint32{0, 1} {
		for _, baseline := range []bool{false, true} {
			for _, rawFirst := range []bool{false, true} {
				// Each case commits real SQLite snapshots under the production
				// ingest deadline. Run sequentially so this matrix tests review
				// semantics without competing with its own persistence fixtures.
				t.Run(fmt.Sprintf("row%d-baseline%t-rawFirst%t", row, baseline, rawFirst), func(t *testing.T) {
					dir := t.TempDir()
					store, err := newFileStore(dir)
					if err != nil {
						t.Fatal(err)
					}
					c := newCurrentScopedReviewFixture(t, store, row)
					candidate, scales := 1, []int64{1, 1, 4, 1, 1, 1}
					if baseline {
						candidate, scales = 0, []int64{4, 4, 1, 4, 4, 4}
					}
					for i, scale := range scales {
						c.stream(t, fmt.Sprintf("ordinary-review-%d", i), candidate, nil, currentScopedReviewOriginalRate*scale, rawFirst, false)
						d := c.decision(t)
						if !reflect.DeepEqual(c.original.Samples, d.Samples) || !reflect.DeepEqual(c.original.Trial, d.Trial) || c.original.ValidUntilUnixMS != d.ValidUntilUnixMS {
							t.Fatal("ordinary reviews renewed original cohort/trial/deadline")
						}
						if i < 5 && (d.RetiredAtUnixMS != 0 || c.f.rank(t, c.f.health(t)).Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer) {
							t.Fatal("isolated/interrupted new rate reversal changed original preference", i)
						}
						if i == 2 && (len(d.Reviews) != 1 || len(d.Reviews[0].Samples) != 0) {
							t.Fatal("healthy middle stream did not reset adverse streak")
						}
						if err := validateScopedTransferState(defaultScopedTransferStoredEntry(t, c.f)); err != nil {
							t.Fatal(err)
						}
					}
					retired := c.decision(t)
					h := c.f.health(t)
					if retired.RetiredAtUnixMS == 0 || c.trial.Current() || h.Trial != nil || h.TransferTrialPreference != nil || h.TransferComparison == nil ||
						h.TransferComparison.Baseline != c.original.Trial.Candidate || h.TransferComparison.Candidate != *c.original.Baseline ||
						h.TransferComparison.ValidUntilUnixMS > c.original.ValidUntilUnixMS || c.f.rank(t, h).Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer {
						t.Fatal("three independent ordinary reversals did not withdraw/promote opposite original bounded comparison", h)
					}
					page := scopedTransferReadForTest(t, c.f.svc, c.f.lease, c.f.clock.Load())
					if page.Transfer == nil || page.Transfer.State != "preference_retired" || len(page.Transfer.ReviewPaths) != 1 ||
						page.Transfer.ReviewPaths[0].SampleCount != 3 || page.Transfer.ReviewPaths[0].TrialSampleCount != 0 {
						t.Fatal("read confused ordinary review with trial samples", page.Transfer)
					}
					if row == 0 && !baseline && !rawFirst {
						for name, corrupt := range map[string]func(*runtimeTransferDecision){
							"retirement_without_three": func(d *runtimeTransferDecision) { d.Reviews[0].Samples = d.Reviews[0].Samples[1:] },
							"third_without_retirement": func(d *runtimeTransferDecision) { d.RetiredAtUnixMS = 0 },
							"duplicate_stream":         func(d *runtimeTransferDecision) { d.Reviews[0].Samples[1] = d.Reviews[0].Samples[0] },
							"old_admission":            func(d *runtimeTransferDecision) { d.Reviews[0].Samples[0].AdmissionUnixNS = d.Samples[0].StartedUnixNS },
							"invented_trial": func(d *runtimeTransferDecision) {
								d.Reviews[0].Samples[0].Sample.TrialIdentitySHA256 = d.Trial.IdentitySHA256
							},
							"changed_chain":     func(d *runtimeTransferDecision) { d.Reviews[0].Samples[0].Sample.AdapterChain = []string{"different"} },
							"future_retirement": func(d *runtimeTransferDecision) { d.RetiredAtUnixMS = d.ValidUntilUnixMS },
						} {
							invalid := defaultScopedTransferStoredEntry(t, c.f)
							corrupt(&invalid.Transfer.Decision)
							if validateScopedTransferState(invalid) == nil {
								t.Fatal("invalid persisted full original review accepted", name)
							}
						}
					}
					c.replayAll(t)
					other := c.f.query
					other.DNSContextID += "-foreign"
					if _, ok := c.f.learner.Read(c.f.lease, other, c.f.clock.Load()); ok {
						t.Fatal("review borrowed another DNS source")
					}
					other = c.f.query
					other.Target.Identity.Value = "unrelated.example"
					if _, ok := c.f.learner.Read(c.f.lease, other, c.f.clock.Load()); ok {
						t.Fatal("review crossed target source")
					}
					c.stream(t, "new-changed-review-peer", candidate, nil, currentScopedReviewOriginalRate, rawFirst, true)
					invalidated := c.decision(t)
					h = c.f.health(t)
					if invalidated.ReviewInvalidatedBy == nil || h.TransferComparison != nil || h.Trial != nil || h.TransferTrialPreference != nil ||
						!reflect.DeepEqual(c.original.Samples, invalidated.Samples) || !reflect.DeepEqual(c.original.Trial, invalidated.Trial) || invalidated.ValidUntilUnixMS != c.original.ValidUntilUnixMS {
						t.Fatal("new peer retained old reverse comparison or renewed original cohort/credit/expiry", h)
					}
					c.replayAll(t)
					raw, version := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache), store.versionLocked()
					if err := c.f.svc.Close(); err != nil {
						t.Fatal(err)
					}
					reopened, err := newFileStore(dir)
					if err != nil {
						t.Fatal(err)
					}
					resumed := newServiceWithStore(reopened)
					defer resumed.Close()
					if !reflect.DeepEqual(raw, reopened.state.RuntimeScopedTargetCache) || version != reopened.versionLocked() || len(reopened.enhancementGrantCommitted) != 0 || c.trial.Current() {
						t.Fatal("restart lost durable review or reconstructed executable preference/allowance")
					}
					for _, entry := range newRuntimeEnhancementTargetLearningStore(reopened.state.RuntimeScopedTargetCache).view.Load().entries {
						if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil {
							t.Fatal("inert raw restart fabricated private actors")
						}
					}
				})
			}
		}
	}
}

func currentScopedReviewWriteFailure(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := newCurrentScopedReviewFixture(t, store, 1)
	for i := 0; i < 2; i++ {
		c.stream(t, fmt.Sprintf("pre-failure-review-%d", i), 1, nil, currentScopedReviewOriginalRate, false, false)
	}
	if c.f.rank(t, c.f.health(t)).Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer {
		t.Fatal("two real later reversals lost original preference")
	}
	admission := c.f.admission("decisive-third-review", 1, nil)
	flow, err := c.f.learner.AdmitEstablishedFlow(admission)
	if err != nil {
		t.Fatal(err)
	}
	for seq := int64(1); seq <= 2; seq++ {
		c.f.window(t, flow, seq, currentScopedReviewOriginalRate)
	}
	facts := scopedTransferNextFacts(flow, c.f.clock, 3, time.Second, currentScopedReviewOriginalRate)
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER fail_review_write BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'injected review failure'); END"); err != nil {
		t.Fatal(err)
	}
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	if _, err := defaultScopedTransferIngest(c.f, facts); err == nil {
		t.Fatal("actual decisive review SQL ABORT was ignored")
	}
	if !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) {
		t.Fatal("failed transaction changed durable comparison")
	}
	h := c.f.health(t)
	if h.TransferComparison != nil || h.Trial != nil || h.TransferTrialPreference != nil || c.trial.Current() || c.f.rank(t, h).Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer {
		t.Fatal("failed decisive write returned cached optimistic preference/allowance", h)
	}
	if _, err := db.Exec("DROP TRIGGER fail_review_write"); err != nil {
		t.Fatal(err)
	}
	if result, err := defaultScopedTransferIngest(c.f, facts); err != nil || result.Accepted != 1 || result.Ignored != 0 {
		t.Fatal("original actual pending window could not persist on retry", result, err)
	}
	if c.decision(t).RetiredAtUnixMS == 0 || c.f.rank(t, c.f.health(t)).OrderedCandidateIdentities[0] != c.f.query.Candidates[0].Identity {
		t.Fatal("retry did not preserve fail-closed original baseline after retirement")
	}
}

// Historical schema21 storage data only. These archived typed values cannot
// issue an actor, route, trial handle or permission. In particular this fixture
// starts without any enhancement consent instead of deleting populated grants
// from a current scoped fixture to counterfeit an old payload.
func newOldSchema21StorageCohort(t *testing.T, store *stateStore) *Service {
	t.Helper()
	svc, req, _, _ := runtimeCatalogTestFixtureWithStore(t, store)
	plans := runtimeCatalogTestBuild(t, svc, req)
	value := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
	if value == nil || value.Snapshot == nil || store.state.EnhancementGrants != nil && len(store.state.EnhancementGrants.Slots) != 0 {
		t.Fatal("old storage fixture unexpectedly lacks original business scope or contains modern consent")
	}
	var baseline, candidate routing.BoundPathRef
	for _, path := range value.Snapshot.Paths {
		if path.Type == routing.PathTypeDirect {
			baseline = path
		}
		if path.Type == routing.PathTypeProxyGroup && path.Name == "AUTO" {
			candidate = path
		}
	}
	if baseline.ProfileID != req.ProfileID || candidate.ProfileID != req.ProfileID {
		t.Fatal("old canonical DIRECT/proxy data paths missing")
	}
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "b.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	snapshot, lease, err := routing.AcquireTargetEvidenceLease(*value.Snapshot, target, req.NowUnixMS)
	if err != nil {
		t.Fatal(err)
	}
	value.Snapshot = &snapshot
	scopeID, err := routing.TargetEvidenceScopeSHA256(snapshot.Scope)
	if err != nil {
		t.Fatal(err)
	}
	index := uint32(1)
	binding := routing.RouteObservedBinding{CatalogIdentitySHA256: req.CatalogIdentitySHA256, RuleSpace: "main", RuleIndex: &index,
		RuleFingerprint: plans.Catalog.Rules[1].RuleFingerprint, OriginalPath: baseline, ScopeIdentitySHA256: scopeID,
		ScopeEpoch: value.ScopeEpoch, TargetIdentity: target, TargetEpoch: lease.Epoch}
	value.CatalogIdentitySHA256 = req.CatalogIdentitySHA256
	value.ObservedBindings = []routing.RouteObservedBinding{binding}
	created := req.NowUnixMS + 1
	plan := routing.RouteCatalogTargetPlan{Binding: binding, Scope: routing.CandidateScope{Candidates: []routing.BoundPathRef{baseline, candidate}},
		Constraint: routing.RuleConstraint{EnforcementMode: routing.RouteEnforcementEnforce, Class: routing.RuleConstraintAdaptive},
		Plan:       routing.RoutePlan{Primary: baseline, OrderedCandidates: []routing.BoundPathRef{baseline, candidate}}}
	trial, err := routing.BuildRouteTransferTrial(plan, candidate, created+12000, created+12000+defaultTransferTrialTTLMS, 3, 1, 1000)
	if err != nil {
		t.Fatal(err)
	}
	decision := runtimeTransferDecision{Binding: binding, CreatedUnixMS: created, ValidUntilUnixMS: created + defaultTransferDecisionTTLMS, Baseline: &baseline, Trial: &trial}
	for i := 0; i < 6; i++ {
		path, chain, rate, trialID := baseline, []string{"DIRECT"}, int64(256000), ""
		if i >= 3 {
			path, chain, rate, trialID = candidate, []string{"node-a", "AUTO"}, 1024000, trial.IdentitySHA256
		}
		start := (created + int64(i)*4000 + 100) * 1_000_000
		decision.Samples = append(decision.Samples, runtimeTransferSample{StreamSHA256: transferStreamSHA256(runtimeTransferKey{owner: runtimeCatalogTestOwner, attempt: fmt.Sprintf("archived-schema21-stream-%d", i)}),
			Path: path, AdapterChain: chain, RequestedAddress: "198.51.100.1", TrialIdentitySHA256: trialID,
			StartedUnixNS: start, ObservedUnixNS: start + int64(3*time.Second), ElapsedNS: int64(3 * time.Second), DownloadBytes: rate * 3, Windows: 3})
	}
	value.TransferDecisions = []runtimeTransferDecision{decision}
	if err := validateRuntimeTransferDecisions(value); err != nil {
		t.Fatal("full archived original3+trial3 storage cohort invalid", err)
	}
	comparison := runtimeTransferDecisionComparison(decision, created+25000)
	if comparison == nil || comparison.BaselineSamples != 3 || comparison.CandidateSamples != 3 || comparison.CandidateLowerBPS <= comparison.BaselineUpperBPS {
		t.Fatal("nonempty old storage cohort lost its original comparison", comparison)
	}
	if err := store.mutateAndSaveLocked(func() { store.state.RuntimeTargetLearning = value }); err != nil {
		t.Fatal(err)
	}
	if len(store.enhancementGrantCommitted) != 0 || store.state.RuntimeScopedTargetCache != nil {
		t.Fatal("archived storage fixture created current scoped authority")
	}
	return svc
}
