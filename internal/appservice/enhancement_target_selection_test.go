package appservice

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

type selectionTestAdmission struct {
	lease   *RuntimeEnhancementExecutionLease
	facts   RuntimeEnhancementTargetSelectionAdmissionFacts
	current atomic.Bool
}

func TestSelectionOnlyRecognizesExactNativeMatchOccurrence(t *testing.T) {
	q := RuntimeEnhancementTargetQuery{BindingOrdinal: 1, RuleSpace: "main", RuleFingerprint: "match-fingerprint", OriginalAdapter: "daily"}
	r := RuntimeCatalogNativeRule{BindingOrdinal: 1, RuleSpace: "main", RuleFingerprint: "match-fingerprint", OriginalAdapter: "daily",
		ResolutionKind: routing.RuleResolutionProfileFallback, Disposition: routing.RouteCatalogRoute}
	c := &runtimeCatalogAccepted{NativeRules: []RuntimeCatalogNativeRule{
		{BindingOrdinal: 0, RuleSpace: "main", RuleFingerprint: "explicit-fingerprint", OriginalAdapter: "daily",
			ResolutionKind: routing.RuleResolutionConcreteRule, Disposition: routing.RouteCatalogRoute}, r}}
	if !c.matchedProfileFallback(q) {
		t.Fatal("live MATCH occurrence missing")
	}
	for _, change := range []func(*RuntimeEnhancementTargetQuery){
		func(q *RuntimeEnhancementTargetQuery) {
			q.BindingOrdinal = 0
			q.RuleFingerprint = "explicit-fingerprint"
		},
		func(q *RuntimeEnhancementTargetQuery) { q.RuleSpace = "sub-rules" },
		func(q *RuntimeEnhancementTargetQuery) { q.OriginalAdapter = "another-group" },
		func(q *RuntimeEnhancementTargetQuery) { q.RuleFingerprint = "other-match" },
		func(q *RuntimeEnhancementTargetQuery) { q.BindingOrdinal = ^uint32(0) },
	} {
		other := q
		change(&other)
		if c.matchedProfileFallback(other) {
			t.Fatal("unrelated occurrence acquired MATCH preference", other)
		}
	}
}

func TestMatchComparisonRequiresTheReviewedOppositeDirection(t *testing.T) {
	_, _, flow, outcome := directShortFixture(t)
	q, b := outcome.Query, &flow.lease.private.binding
	if !b.permitsFallbackComparison(q) {
		t.Fatal("DIRECT with a reviewed backup group should compare both directions")
	}
	no, yes := false, true
	b.Permissions.DirectToProxy, b.Permissions.ProxyToDirect = &no, &yes
	if b.permitsFallbackComparison(q) {
		t.Fatal("the reverse permission authorized a proxy")
	}
	b.Permissions.DirectToProxy = &yes
	b.Permissions.OtherGroups[0].Name = "not-reviewed"
	if b.permitsFallbackComparison(q) {
		t.Fatal("a different group inherited authorization")
	}
	_, _, flow, outcome = shortExplorationFixture(t)
	q, b = outcome.Query, &flow.lease.private.binding
	b.Permissions.DirectToProxy, b.Permissions.ProxyToDirect = &no, &yes
	if !b.permitsFallbackComparison(q) {
		t.Fatal("existing proxy-to-direct comparison was lost")
	}
	q.OriginalCandidateIdentity = "missing"
	if b.permitsFallbackComparison(q) {
		t.Fatal("missing original branch authorized comparison")
	}
}

func (w *selectionTestAdmission) NativeCurrent() bool                      { return w != nil && w.current.Load() }
func (w *selectionTestAdmission) Lease() *RuntimeEnhancementExecutionLease { return w.lease }
func (w *selectionTestAdmission) Facts() RuntimeEnhancementTargetSelectionAdmissionFacts {
	return cloneSelectionAdmission(w.facts)
}

type selectionInterleavedChain struct {
	*scopedChainTestCustody
	onMetadata func()
}

func (c *selectionInterleavedChain) Metadata() RuntimeEnhancementTargetNativeChainMetadata {
	if next := c.onMetadata; next != nil {
		c.onMetadata = nil
		next()
	}
	return c.scopedChainTestCustody.Metadata()
}

func TestScopedSelectionLaterRequestSurvivesEarlierPrepareAndAdoption(t *testing.T) {
	for _, phase := range []string{"prepare", "adopt"} {
		t.Run(phase, func(t *testing.T) {
			f := newSelectionFixture(t)
			var newer *RuntimeEnhancementTargetSelectionTicket
			// Complete a later request after the earlier rank timestamp but
			// before its store lock. Neither clock nor route source rolls back.
			interleave := func() {
				f.clock.Add(1)
				_, newer = f.prepare(t)
			}
			if phase == "prepare" {
				w := &selectionTestAdmission{lease: f.lease, facts: cloneSelectionAdmission(f.admission.facts)}
				w.current.Store(true)
				chain := &w.facts.CandidateChains[0]
				chain.NativeChain = &selectionInterleavedChain{f.chains[chain.CandidateIdentity], interleave}
				_, earlier, err := f.learner.PrepareSelection(t.Context(), w)
				if err != nil || earlier == nil || !earlier.Current() {
					t.Fatal("earlier prepare lost its live scope", err)
				}
			} else {
				w := &selectionPrepareDiagnosticAdmission{base: f.admission}
				ranked, earlier, err := f.learner.PrepareSelection(t.Context(), w)
				if err != nil {
					t.Fatal(err)
				}
				w.onCurrent = func(int64) {
					w.onCurrent = nil
					interleave()
				}
				f.adopt(t, ranked, earlier, 0)
			}
			if newer == nil || !newer.Current() {
				t.Fatal("earlier request retired a newer unexpired ticket")
			}
		})
	}
}

func TestScopedSelectionEarlierRankPreservesLaterStickyAdoption(t *testing.T) {
	f := newSelectionFixtureWithPolicy(t, nil, "sticky")
	f.sample(t, 0, "sticky-interleaved-baseline", "transport_closed", 30)
	f.sample(t, 1, "sticky-interleaved-alternate", "transport_closed", 40)
	w := &selectionTestAdmission{lease: f.lease, facts: cloneSelectionAdmission(f.admission.facts)}
	w.current.Store(true)
	chain := &w.facts.CandidateChains[0]
	var prior *runtimeScopedSelectionPrior
	chain.NativeChain = &selectionInterleavedChain{f.chains[chain.CandidateIdentity], func() {
		f.clock.Add(1)
		ranked, ticket := f.prepare(t)
		f.adopt(t, ranked, ticket, 1)
		prior = ticket.private.store.prior(ticket.private.key)
	}}
	if _, _, err := f.learner.PrepareSelection(t.Context(), w); err != nil {
		t.Fatal(err)
	}
	if prior == nil || prior.retired.Load() {
		t.Fatal("earlier ranking retired the later actual path")
	}
	ranked, _ := f.prepare(t)
	if ranked.Plan.ReasonCode != routing.RoutePlanReasonPreviousHysteresis || ranked.OrderedCandidateIdentities[0] != prior.actual {
		t.Fatal("subsequent request lost sticky adoption", ranked)
	}
}

func TestScopedSelectionUsesFailureSettledDuringAdmission(t *testing.T) {
	f := newSelectionFixture(t)
	f.sample(t, 1, "parallel-healthy-backup", "transport_closed", 5)
	start := f.clock.Load()
	w := &selectionTestAdmission{lease: f.lease, facts: cloneSelectionAdmission(f.admission.facts)}
	w.current.Store(true)
	chain := &w.facts.CandidateChains[0]
	chain.NativeChain = &selectionInterleavedChain{f.chains[chain.CandidateIdentity], func() {
		f.sample(t, 0, "parallel-primary-refusal", "adapter_error", 5)
	}}
	ranked, ticket, err := f.learner.PrepareSelection(t.Context(), w)
	if err != nil || ticket == nil || !ticket.Current() || ranked.OrderedCandidateIdentities[0] != f.query.Candidates[1].Identity ||
		ticket.private.issued != start || ticket.private.until > f.lease.Binding().ValidUntilUnixMS {
		t.Fatal("concurrent refusal broke selection or changed the admission bounds", ranked, err)
	}
}

func TestScopedSelectionHealthReadDuringPublicationHonorsClear(t *testing.T) {
	f := newSelectionFixture(t)
	f.sample(t, 0, "prior-target-success", "transport_closed", 5)
	for _, clear := range []bool{false, true} {
		previousClock := f.learner.private.clock
		f.learner.private.clock = func() time.Time {
			f.learner.private.clock = previousClock
			sampled := previousClock()
			next := *f.learner.private.cache.view.Load()
			next.observedAt = f.clock.Add(1)
			if clear {
				next.discardThrough = next.observedAt
				next.entries = nil
			}
			f.learner.private.cache.view.Store(&next)
			return sampled
		}
		health, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
		if ok == clear || ok && len(health.Health) != 1 {
			t.Fatal("concurrent publication lost intact health or ignored its removal", clear, health)
		}
	}
}

type selectionTestAdoption struct {
	ticket    *RuntimeEnhancementTargetSelectionTicket
	flow      *RuntimeEnhancementTargetFlow
	current   atomic.Bool
	onCurrent func()
}

func (w *selectionTestAdoption) NativeCurrent() bool {
	if w != nil && w.onCurrent != nil {
		w.onCurrent()
	}
	return w != nil && w.current.Load()
}
func (w *selectionTestAdoption) Ticket() *RuntimeEnhancementTargetSelectionTicket { return w.ticket }
func (w *selectionTestAdoption) Flow() *RuntimeEnhancementTargetFlow              { return w.flow }

type selectionFixture struct {
	svc       *Service
	learner   *RuntimeEnhancementTargetLearner
	lease     *RuntimeEnhancementExecutionLease
	query     RuntimeEnhancementTargetQuery
	reader    *enhancementExecutionTestReader
	clock     *atomic.Int64
	admission *selectionTestAdmission
	chains    map[string]*scopedChainTestCustody
}

type selectionDeniedPromotedTicket struct {
	*RuntimeEnhancementTargetSelectionTicket
}

func (*selectionDeniedPromotedTicket) Current() bool { return false }

type selectionContextNativeOwner struct{ contextual atomic.Int32 }

func (*selectionContextNativeOwner) NativeCurrent() bool { return true }
func (w *selectionContextNativeOwner) NativeCurrentWithContextFor(ctx context.Context, original interface{ NativeCurrent() bool }) bool {
	if original != w {
		return original.NativeCurrent()
	}
	w.contextual.Add(1)
	return ctx.Err() == nil
}

type selectionDeniedPromotedNative struct{ *selectionContextNativeOwner }

func (*selectionDeniedPromotedNative) NativeCurrent() bool { return false }

func TestScopedSelectionContextFacetPreservesOriginalWrapperDenial(t *testing.T) {
	f := newSelectionFixture(t)
	_, ticket := f.prepare(t)
	ctx, cancel := context.WithTimeout(context.Background(), runtimeEnhancementExecutionCheckBudget)
	defer cancel()
	denied := &selectionDeniedPromotedTicket{ticket}
	if denied.CurrentWithContextFor(ctx, denied) {
		t.Fatal("promoted ticket facet bypassed overridden Current=false")
	}
	owner := &selectionContextNativeOwner{}
	if scopedNativeCurrentWithContext(ctx, &selectionDeniedPromotedNative{owner}) || owner.contextual.Load() != 0 {
		t.Fatal("promoted native facet bypassed overridden NativeCurrent=false")
	}
	if !scopedNativeCurrentWithContext(ctx, owner) || owner.contextual.Load() != 1 {
		t.Fatal("exact contextual native owner was not used once")
	}
}

func TestScopedSelectionRevokeAndChangedNativeSourceDoNotBorrowOldHistory(t *testing.T) {
	for _, reason := range []string{"revoke", "changed-publication", "changed-rule", "changed-target-port", "changed-target-family"} {
		t.Run(reason, func(t *testing.T) {
			f := newSelectionFixture(t)
			f.sample(t, 0, "actual-a", "transport_closed", 30)
			f.sample(t, 1, "actual-b", "transport_closed", 40)
			ranked, ticket := f.prepare(t)
			f.adopt(t, ranked, ticket, 1)
			prior := ticket.private.store.prior(ticket.private.key)
			switch reason {
			case "revoke":
				b := f.lease.Binding()
				command := mutationRequestForTest(t, time.UnixMilli(f.clock.Load()), 927010, CoreMutationRevokeEnhancementGrant, revokeEnhancementGrantMutationPayload{ProfileID: b.ProfileID, RecordID: b.RecordID,
					ExpectedRecordRevision: b.RecordRevision, ExpectedRecordSHA256: b.RecordSHA256, ExpectedCollectionRevision: b.CollectionRevision, ExpectedSlotRevision: b.SlotRevision})
				out, err := f.svc.executeCoreMutationWithClock(context.Background(), command, func() time.Time { return time.UnixMilli(f.clock.Load()) })
				if err != nil || out.State != MutationStateCommitted {
					t.Fatal("normal public command revoke", out, err)
				}
			case "changed-publication":
				f.reader.graph.Publication.NativeEpoch++
			case "changed-rule":
				f.admission.facts.Query.RuleFingerprint = "sha256:" + strings.Repeat("b", 64)
			case "changed-target-port":
				f.admission.facts.Query.Target.Identity.Port++
			case "changed-target-family":
				f.admission.facts.Query.Target.Identity.Family = routing.TargetFamilyIPv4
			}
			if reason == "revoke" || reason == "changed-publication" {
				if selectionPriorCurrent(prior, f.learner.private, f.lease, ticket.private.key, f.query.Candidates, ticket.private.captures, f.clock.Load()) {
					t.Fatal("changed owner/source retained prior", reason)
				}
				if reason == "changed-publication" {
					f.reader.graph.Publication.NativeEpoch--
					if f.lease.Current() || ticket.Current() {
						t.Fatal("source ABA revived original ticket")
					}
				}
			} else {
				_, fresh := f.prepare(t)
				if fresh.private.key == ticket.private.key {
					t.Fatal("different full target/rule borrowed prior key")
				}
			}
		})
	}
}

func newSelectionFixture(t *testing.T) selectionFixture {
	return newSelectionFixtureWithStore(t, nil)
}

func newSelectionFixtureWithStore(t *testing.T, store *stateStore) selectionFixture {
	return newSelectionFixtureWithPolicy(t, store, "")
}

func newSelectionFixtureWithPolicy(t *testing.T, store *stateStore, strategy string) selectionFixture {
	t.Helper()
	return newSelectionFixtureWithGrant(t, store, strategy, false, false)
}

func newSelectionFixtureWithGrant(t *testing.T, store *stateStore, strategy string, hedge, probe bool) selectionFixture {
	t.Helper()
	var svc *Service
	var l *RuntimeEnhancementTargetLearner
	var lease *RuntimeEnhancementExecutionLease
	var q RuntimeEnhancementTargetQuery
	var reader *enhancementExecutionTestReader
	var clock *atomic.Int64
	if strategy == "" {
		svc, l, lease, q, reader, clock = enhancementLearningFixtureWithStore(t, store)
	} else {
		var request EnhancementGroupGrantReviewRequest
		svc, request, reader, _ = enhancementExecutionFixture(t, store)
		request.Permissions.Hedge, request.Permissions.ActiveProbe = &hedge, &probe
		config := runtimeConfigForMutationTest(t, svc, request.ProfileID)
		policy := config.RuntimePolicy
		policy.Strategy = strategy
		upsertRuntimePolicyForTest(t, svc, request.ProfileID, policy)
		config = runtimeConfigForMutationTest(t, svc, request.ProfileID)
		artifact := prepareTunnelArtifactForTest(t, svc, request.ProfileID, config.StateVersion)
		reader.capture.Publication.ArtifactSHA256 = "sha256:" + artifact.ConfigHash
		reader.graph.Publication = reader.capture.Publication
		admitted, err := svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: request.ProfileID, ExpectedStateVersion: config.StateVersion,
			ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: reader.capture.Publication.OwnerEpoch, ExpectedArtifactSHA256: reader.capture.Publication.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli()}, reader)
		if err != nil {
			t.Fatal(err)
		}
		request.ExpectedStateVersion, request.ExpectedConfigurationRevision, request.CatalogIdentitySHA256 = admitted.SourceStateVersion, config.ConfigurationRevision, admitted.Catalog.IdentitySHA256
		review, err := svc.PreviewEnhancementGroupGrant(context.Background(), request)
		if err != nil {
			t.Fatal("public sticky scope review", err)
		}
		command := mutationRequestForTest(t, time.Now(), 927001, CoreMutationConfirmEnhancementGrant, confirmEnhancementGrantMutationPayload{ProfileID: request.ProfileID, ReviewID: review.ReviewID,
			ReviewSHA256: review.ReviewSHA256, ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
		outcome, err := svc.ExecuteCoreMutation(context.Background(), command)
		if err != nil || outcome.State != MutationStateCommitted {
			t.Fatal("public sticky consent", outcome, err)
		}
		clock = &atomic.Int64{}
		clock.Store(time.Now().Add(5 * time.Millisecond).UnixMilli())
		collection := enhancementCollectionPrepare(t, svc, request.ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
		l, err = svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), collection)
		if err != nil {
			t.Fatal(err)
		}
		lease = collection.Leases()[0]
		q = RuntimeEnhancementTargetQuery{Target: routing.TargetDescriptor{Identity: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "same.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved},
			DNSContextID: "native-dns-context-1", RuleSpace: "main", RuleFingerprint: "sha256:" + strings.Repeat("a", 64), OriginalAdapter: "AUTO", BindingOrdinal: 1,
			Candidates: []routing.ScopedNativeRankCandidate{{Identity: "actual-root/actual-original", Direction: "proxy"}, {Identity: "actual-root/actual-alternate", Direction: "proxy"}}}
	}
	q.OriginalCandidateIdentity = q.Candidates[0].Identity
	a := &selectionTestAdmission{lease: lease, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q}}
	a.current.Store(true)
	f := selectionFixture{svc: svc, learner: l, lease: lease, query: q, reader: reader, clock: clock, admission: a, chains: map[string]*scopedChainTestCustody{}}
	for _, c := range q.Candidates {
		chain := scopedChainCustodyForTest(c.Identity, 1)
		f.chains[c.Identity] = chain
		a.facts.CandidateChains = append(a.facts.CandidateChains, RuntimeEnhancementTargetSelectionCandidate{CandidateIdentity: c.Identity, NativeChain: chain})
	}
	return f
}

func TestCancelledTCPClientKeepsEvidenceAndRecoveryTriesOriginal(t *testing.T) {
	f := newSelectionFixture(t)
	original, alternate := f.query.Candidates[0].Identity, f.query.Candidates[1].Identity
	enhancementLearningIngest(t, f.learner, f.lease, f.query, f.clock, "held-original", original, "adapter_error", "dial_error")
	f.sample(t, 1, "alternate-handshake", "transport_closed", 10)
	cache, err := f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{
		ProfileID: f.lease.Binding().ProfileID, Target: &f.query.Target.Identity, NowUnixMS: f.clock.Load(),
	})
	if err != nil || len(cache.Entries) != 1 {
		t.Fatal("retained evidence", err, len(cache.Entries))
	}
	var unknownDial, twoWay bool
	for _, row := range cache.Entries[0].Evidence.Records {
		switch row.Key.Level {
		case routing.TargetEvidenceDial:
			unknownDial = row.Summary.UnknownCount == 1 && row.Summary.FailureCount == 0
		case routing.TargetEvidenceBidirectional:
			twoWay = row.Summary.SuccessCount == 1
		}
	}
	if !unknownDial || !twoWay {
		t.Fatal("inconclusive original and observed fallback bytes must both survive")
	}
	recovery, _ := f.prepare(t)
	if recovery.OrderedCandidateIdentities[0] != original || recovery.Plan.ReasonCode != routing.RoutePlanReasonOriginalPreferred {
		t.Fatal("inconclusive dial displaced the original on the next request", recovery)
	}
	f.sample(t, 0, "new-original-refusal", "adapter_error", 5)
	f.sample(t, 1, "new-complete-fallback", "transport_closed", 10)
	warm, _ := f.prepare(t)
	if warm.OrderedCandidateIdentities[0] != alternate {
		t.Fatal("confirmed recovery did not enable the alternate", warm)
	}
}

func TestScopedFallbackWithoutOriginalReceiptDoesNotWarmFromOneSocket(t *testing.T) {
	for _, recovery := range []string{"original_refused", "dial_timeout", "independent_success"} {
		t.Run(recovery, func(t *testing.T) {
			f := newSelectionFixture(t)
			f.query.Candidates[1].Direction = "direct"
			f.admission.facts.Query = f.query
			original, fallback := f.query.Candidates[0].Identity, f.query.Candidates[1].Identity
			// One fallback socket can publish connect timing, an adapter return
			// and two-way handshake bytes before the original dial is settled.
			start := f.clock.Add(10)
			for _, stage := range []string{"target_tcp_connected", "adapter_return", "transport_closed"} {
				facts := RuntimeEnhancementTargetOutcome{
					Query: f.query, CandidateIdentity: fallback, AttemptID: "only-fallback", Kind: stage,
					StartedAtUnixMS: start, ObservedAtUnixMS: f.clock.Add(1), NativeChain: f.chains[fallback],
					Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: string(routing.RoutePlanReasonOriginalPreferred),
						ActualAttemptLane: "ordered_prebusiness_fallback", SelectedCandidateIdentity: original},
				}
				if stage == "transport_closed" {
					facts.UploadBytes, facts.DownloadBytes = 31, 97
				}
				w := &connectTimingTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{
					lease: f.lease, current: true, facts: facts}, elapsed: time.Millisecond, valid: true}
				if got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || got.Accepted != 1 {
					t.Fatal(stage, got, err)
				}
				plan, _ := f.prepare(t)
				if plan.OrderedCandidateIdentities[0] != original || plan.Plan.ReasonCode != routing.RoutePlanReasonOriginalPreferred {
					t.Fatal(stage, "a single fallback socket displaced an unobserved original", plan.Plan.ReasonCode)
				}
			}
			switch recovery {
			case "original_refused":
				f.sample(t, 0, "confirmed-refusal", "adapter_error", 4)
			case "dial_timeout":
				enhancementLearningIngest(t, f.learner, f.lease, f.query, f.clock, "confirmed-timeout", original, "adapter_error", "dial_timeout")
			default:
				f.sample(t, 1, "second-socket", "transport_closed", 4)
			}
			warm, _ := f.prepare(t)
			if warm.OrderedCandidateIdentities[0] != fallback {
				t.Fatal("independent evidence did not enable the fallback", warm.Plan.ReasonCode)
			}
		})
	}
}

func TestScopedSelectionStickyPublicPolicyRetainsActualPathUntilFailureOrOriginalExpiry(t *testing.T) {
	f := newSelectionFixtureWithPolicy(t, nil, "sticky")
	behavior := f.learner.private.collection.private.planning.Behavior
	if behavior.HysteresisBPS != 1500 || behavior.SwitchPenaltyBPS != 2500 {
		t.Fatal("fixture did not use actual public sticky behavior")
	}
	f.sample(t, 0, "sticky-a-real", "transport_closed", 30)
	f.sample(t, 1, "sticky-b-real", "transport_closed", 40)
	ranked, ticket := f.prepare(t)
	f.adopt(t, ranked, ticket, 1)
	actual := ranked.OrderedCandidateIdentities[1]
	before := ticket.private.store.prior(ticket.private.key)
	f.sample(t, 0, "sticky-unconfirmed", "adapter_return", 1)
	retained, _ := f.prepare(t)
	if retained.OrderedCandidateIdentities[0] != actual || retained.Plan.ReasonCode != routing.RoutePlanReasonPreviousHysteresis ||
		ticket.private.store.prior(ticket.private.key).issued != before.issued || ticket.private.store.prior(ticket.private.key).until != before.until {
		t.Fatal("sticky actual selection/window changed on unknown lazy connection", retained)
	}
	index := 0
	if actual == f.query.Candidates[1].Identity {
		index = 1
	}
	f.sample(t, index, "sticky-refused-1", "adapter_error", 5)
	f.sample(t, index, "sticky-refused-2", "adapter_error", 5)
	failed, _ := f.prepare(t)
	if failed.OrderedCandidateIdentities[0] == actual {
		t.Fatal("sticky refused to leave genuinely cooling actor", failed)
	}
	f.clock.Store(before.until)
	if selectionPriorCurrent(before, f.learner.private, f.lease, ticket.private.key, f.query.Candidates, ticket.private.captures, f.clock.Load()) {
		t.Fatal("sticky original deadline was renewed")
	}
}

func TestScopedSelectionEquivalentRecaptureKeepsOriginalActualPriorWindow(t *testing.T) {
	f := newSelectionFixture(t)
	f.sample(t, 0, "same-source-a", "transport_closed", 30)
	f.sample(t, 1, "same-source-b", "transport_closed", 40)
	ranked, ticket := f.prepare(t)
	f.adopt(t, ranked, ticket, 1)
	prior := ticket.private.store.prior(ticket.private.key)
	originalUntil, originalIssued := prior.until, prior.issued
	f.reader.capture.CaptureID = strings.Repeat("7", 32)
	f.reader.graph.CatalogCaptureID = f.reader.capture.CaptureID
	f.reader.graph.CaptureID = strings.Repeat("8", 32)
	config := runtimeConfigForMutationTest(t, f.svc, f.lease.Binding().ProfileID)
	admitted, err := f.svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: f.reader.capture.Publication.OwnerEpoch, ExpectedArtifactSHA256: f.reader.capture.Publication.ArtifactSHA256, NowUnixMS: f.clock.Load()}, f.reader)
	if err != nil {
		t.Fatal("genuine same-publication recapture", admitted, err)
	}
	collection := enhancementCollectionPrepare(t, f.svc, config.ProfileID, func() time.Time { return time.UnixMilli(f.clock.Load()) })
	learner, err := f.svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), collection)
	if err != nil {
		t.Fatal(err)
	}
	f.learner, f.lease = learner, collection.Leases()[0]
	f.admission.lease = f.lease
	after, newTicket := f.prepare(t)
	if newTicket.private.key != ticket.private.key || after.OrderedCandidateIdentities[0] != prior.actual || after.Plan.ReasonCode != routing.RoutePlanReasonPreviousHysteresis ||
		ticket.private.store.prior(ticket.private.key) != prior || prior.until != originalUntil || prior.issued != originalIssued {
		t.Fatal("equivalent metadata read erased real adoption or renewed its original deadline", after)
	}
}

func TestScopedSelectionRestartLoadsHistoryWithoutAnyActualPriorCustody(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	f := newSelectionFixtureWithStore(t, store)
	f.sample(t, 0, "saved-a", "transport_closed", 30)
	f.sample(t, 1, "saved-b", "transport_closed", 40)
	ranked, ticket := f.prepare(t)
	f.adopt(t, ranked, ticket, 1)
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = fresh.Close() })
	if !reflect.DeepEqual(before, reopened.state.RuntimeScopedTargetCache) || reopened.scopedEnhancementLearning != nil && reopened.scopedEnhancementLearning.selection.Load() != nil ||
		len(reopened.enhancementGrantCommitted) != 0 || ticket.Current() {
		t.Fatal("restart lost raw history or restored actual prior/opaque confirmation")
	}
}

func TestScopedSelectionFailedActualAdmissionAndBoundedIntentHaveNoPrior(t *testing.T) {
	f := newSelectionFixture(t)
	before := cloneStateFile(f.svc.stateStore().state)
	first, err := json.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maxRuntimeEnhancementTargetPairs; i++ {
		f.prepare(t)
	}
	if _, ticket, err := f.learner.PrepareSelection(context.Background(), f.admission); err == nil || ticket != nil {
		t.Fatal("unbounded pending selection ticket")
	}
	state := f.learner.private.selectionStore()
	if state.ticketCount() != maxRuntimeEnhancementTargetPairs || state.priorCount != 0 {
		t.Fatal("intent minted prior or escaped bounded memory")
	}
	after, _ := json.Marshal(f.svc.stateStore().state)
	if string(first) != string(after) {
		t.Fatal("preallocation intent persisted selection data or changed user state")
	}
	f.clock.Store(f.lease.Binding().ValidUntilUnixMS)
	state.reclaim(f.clock.Load())
	if state.ticketCount() != 0 || state.priorCount != 0 {
		t.Fatal("original expiry retained abandoned intents")
	}
}

func (f selectionFixture) sample(t *testing.T, candidate int, id, kind string, latency int64) {
	t.Helper()
	now := f.clock.Add(10)
	facts := RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: f.query.Candidates[candidate].Identity, AttemptID: id, Kind: kind,
		StartedAtUnixMS: now - latency, ObservedAtUnixMS: now, ElapsedMS: latency, NativeChain: f.chains[f.query.Candidates[candidate].Identity]}
	if kind == "transport_closed" {
		facts.UploadBytes, facts.DownloadBytes = 7, 11
	}
	if kind == "adapter_error" {
		facts.ErrorKind = "connection_refused"
	}
	result, err := f.learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}})
	if err != nil || result.Accepted != 1 {
		t.Fatal("actual scoped native sample", result, err)
	}
}

func TestScopedSelectionLateCloseCannotUndoNewDialFailure(t *testing.T) {
	f := newSelectionFixture(t)
	f.clock.Add(100)
	f.sample(t, 0, "new-refusal", "adapter_error", 2)
	f.sample(t, 0, "previously-established", "transport_closed", 50)
	plan, _ := f.prepare(t)
	if plan.OrderedCandidateIdentities[0] != f.query.Candidates[1].Identity {
		t.Fatal("closing an older flow promoted the newly refused path", plan)
	}

	f.sample(t, 0, "reconnected", "transport_closed", 2)
	plan, _ = f.prepare(t)
	if plan.OrderedCandidateIdentities[0] != f.query.Candidates[0].Identity {
		t.Fatal("a successful connection initiated after refusal did not restore the path", plan)
	}
}

func (f selectionFixture) prepare(t *testing.T) (routing.ScopedNativeRankResult, *RuntimeEnhancementTargetSelectionTicket) {
	t.Helper()
	result, ticket, err := f.learner.PrepareSelection(context.Background(), f.admission)
	if err != nil || ticket == nil || !ticket.Current() {
		t.Fatal("actual qualified preallocation ticket", result, ticket, err)
	}
	return result, ticket
}

func (f selectionFixture) adopt(t *testing.T, ranked routing.ScopedNativeRankResult, ticket *RuntimeEnhancementTargetSelectionTicket, index int) *selectionTestAdoption {
	t.Helper()
	id := ranked.OrderedCandidateIdentities[index]
	lane := "rank_selected"
	if index > 0 {
		lane = "ordered_prebusiness_fallback"
	}
	now := f.clock.Add(1)
	chain := f.chains[id]
	native := &scopedTransferTestAdmission{lease: f.lease, live: true, facts: RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: id,
		AttemptID: "actual-selection:" + time.Duration(now).String(), Kind: "transport_opened", StartedAtUnixMS: now, ObservedAtUnixMS: now,
		StartedUnixNS: now * 1000000, ObservedUnixNS: now * 1000000, AdapterChain: slices.Clone(chain.metadata.AdapterChain), RequestedAddress: "203.0.113.20", NativeChain: chain,
		Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: string(ranked.Plan.ReasonCode), ActualAttemptLane: lane, SelectedCandidateIdentity: ranked.OrderedCandidateIdentities[0]}}}
	flow, err := f.learner.AdmitEstablishedFlow(native)
	if err != nil || flow == nil {
		t.Fatal("genuine original flow admission", flow, err)
	}
	adopt := &selectionTestAdoption{ticket: ticket, flow: flow}
	adopt.current.Store(true)
	if ok, err := f.learner.AdoptSelection(context.Background(), adopt); err != nil || !ok {
		t.Fatal("actual flow/ticket/actor join", ok, err)
	}
	return adopt
}

func TestScopedSelectionOnlyActualAdoptionProvidesCanonicalHysteresis(t *testing.T) {
	f := newSelectionFixture(t)
	f.sample(t, 0, "original-available", "transport_closed", 40)
	f.sample(t, 1, "alternate-available", "transport_closed", 42)
	first, ticket := f.prepare(t)
	// Real pre-business fallback adopted another returned actor. Recording the
	// Rank intention would incorrectly remember first[0], rather than this path.
	selected := first.OrderedCandidateIdentities[1]
	if f.learner.private.selectionStore().priorCount != 0 {
		t.Fatal("rank intent minted history")
	}
	adopt := f.adopt(t, first, ticket, 1)
	prior := f.learner.private.selectionStore().prior(ticket.private.key)
	until, issued := prior.until, prior.issued
	// Both branches retain real two-way availability; the deterministic current
	// score tie normally favors first[0]. Actual adopted history must retain the
	// returned fallback. Small health-score changes are separately verified by
	// the canonical routing tests, without claiming business elapsed is latency.
	other := 1
	if selected == f.query.Candidates[1].Identity {
		other = 0
	}
	f.sample(t, other, "small-change", "transport_closed", 39)
	next, nextTicket := f.prepare(t)
	if next.OrderedCandidateIdentities[0] != selected || next.Plan.ReasonCode != routing.RoutePlanReasonPreviousHysteresis {
		t.Fatal("small change displaced actual prior", first, next)
	}
	health, ok := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !ok {
		t.Fatal("qualified actual target health missing")
	}
	ranker, err := routing.PrepareScopedNativeRank(f.learner.private.profile, f.learner.private.generation, f.learner.private.collection.private.planning.Behavior, f.query.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	match, _ := routing.RoutePlanTargetMatchKey(f.query.Target.Identity)
	without, err := ranker.Rank(routing.ScopedNativeRankInput{NowUnixMS: f.clock.Load(), ValidUntilUnixMS: f.lease.Binding().ValidUntilUnixMS, Network: f.learner.private.network, MatchKey: match,
		Health: health.Health, HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS})
	if err != nil || without.OrderedCandidateIdentities[0] == selected {
		t.Fatal("test did not require actual adopted history", without, err)
	}
	f.adopt(t, next, nextTicket, 0)
	retained := f.learner.private.selectionStore().prior(ticket.private.key)
	if retained != prior || retained.until != until || retained.issued != issued {
		t.Fatal("ordinary repeated adoption slid original history window")
	}
	if ok, err := f.learner.AdoptSelection(context.Background(), adopt); err == nil || ok {
		t.Fatal("consumed ticket admitted another prior")
	}
	for _, value := range []any{ticket, RuntimeEnhancementTargetSelectionTicket{}} {
		if _, err := json.Marshal(value); err == nil {
			t.Fatal("opaque ticket became JSON authority")
		}
	}
}

func TestScopedSelectionCurrentFiltersExitAfterConfirmedFailureAndExpiry(t *testing.T) {
	f := newSelectionFixture(t)
	f.sample(t, 0, "a-success", "transport_closed", 30)
	f.sample(t, 1, "b-success", "transport_closed", 40)
	ranked, ticket := f.prepare(t)
	selected := ranked.OrderedCandidateIdentities[0]
	f.adopt(t, ranked, ticket, 0)
	index := 0
	if selected == f.query.Candidates[1].Identity {
		index = 1
	}
	f.sample(t, index, "one-unknown", "adapter_return", 0)
	unknown, _ := f.prepare(t)
	if unknown.OrderedCandidateIdentities[0] != selected {
		t.Fatal("unknown lazy adapter result displaced actual selection", unknown)
	}
	f.sample(t, index, "failed-1", "adapter_error", 5)
	f.sample(t, index, "failed-2", "adapter_error", 5)
	failed, _ := f.prepare(t)
	if failed.OrderedCandidateIdentities[0] == selected {
		t.Fatal("confirmed cooling retained old selection", failed)
	}
	f.clock.Store(ticket.private.until)
	if ticket.Current() {
		t.Fatal("original ticket remained current at exact expiry")
	}
	if prior := ticket.private.store.prior(ticket.private.key); prior != nil && selectionPriorCurrent(prior, f.learner.private, f.lease, ticket.private.key, f.query.Candidates, ticket.private.captures, f.clock.Load()) {
		t.Fatal("prior outlived its original window")
	}
}

func TestScopedSelectionRejectsLiteralForeignFlowChainAndWrongLane(t *testing.T) {
	for _, reason := range []string{"literal-ticket", "foreign-flow", "foreign-chain", "trial-lane", "rank-dto-only", "before-ticket"} {
		t.Run(reason, func(t *testing.T) {
			f := newSelectionFixture(t)
			f.sample(t, 0, "healthy", "transport_closed", 30)
			ranked, ticket := f.prepare(t)
			now := f.clock.Add(1)
			id := ranked.OrderedCandidateIdentities[0]
			chain := f.chains[id]
			native := &scopedTransferTestAdmission{lease: f.lease, live: true, facts: RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: id, AttemptID: "negative-actual-flow", Kind: "transport_opened",
				StartedAtUnixMS: now, ObservedAtUnixMS: now, StartedUnixNS: now * 1000000, ObservedUnixNS: now * 1000000, AdapterChain: slices.Clone(chain.metadata.AdapterChain), NativeChain: chain,
				Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: string(ranked.Plan.ReasonCode), ActualAttemptLane: "rank_selected", SelectedCandidateIdentity: id}}}
			flow, err := f.learner.AdmitEstablishedFlow(native)
			if err != nil {
				t.Fatal(err)
			}
			w := &selectionTestAdoption{ticket: ticket, flow: flow}
			w.current.Store(true)
			switch reason {
			case "literal-ticket":
				w.ticket = &RuntimeEnhancementTargetSelectionTicket{}
			case "foreign-flow":
				w.flow = &RuntimeEnhancementTargetFlow{}
			case "foreign-chain":
				flow.private.facts.NativeChain = scopedChainCustodyForTest(id, 1)
			case "trial-lane":
				flow.private.facts.Selection.ActualAttemptLane = "trial_candidate"
			case "rank-dto-only":
				w.flow = nil
			case "before-ticket":
				flow.private.facts.ObservedAtUnixMS = ticket.private.issued - 1
			}
			if ok, err := f.learner.AdoptSelection(context.Background(), w); err == nil || ok {
				t.Fatal("unjoined intent invented actual selection", reason, ok, err)
			}
			if f.learner.private.selectionStore().priorCount != 0 {
				t.Fatal("failed adoption left prior")
			}
		})
	}
}

func TestScopedSelectionClearAndActualGenerationChangeCannotRevive(t *testing.T) {
	for _, reason := range []string{"clear-restore", "chain-aba", "different-target", "different-dns", "clock-rollback"} {
		t.Run(reason, func(t *testing.T) {
			f := newSelectionFixture(t)
			f.sample(t, 0, "healthy-a", "transport_closed", 30)
			f.sample(t, 1, "healthy-b", "transport_closed", 40)
			ranked, ticket := f.prepare(t)
			f.adopt(t, ranked, ticket, 0)
			before := cloneStateFile(f.svc.stateStore().state)
			switch reason {
			case "clear-restore":
				f.clock.Add(5)
				clear, err := f.svc.ClearRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.lease.Binding().ProfileID, NowUnixMS: f.clock.Load()})
				if err != nil {
					t.Fatal(err)
				}
				f.clock.Add(5)
				if _, err := f.svc.RestoreRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.lease.Binding().ProfileID, NowUnixMS: f.clock.Load(), SnapshotID: clear.SnapshotID}); err != nil {
					t.Fatal(err)
				}
			case "chain-aba":
				chain := f.chains[ranked.OrderedCandidateIdentities[0]]
				chain.metadata.Generations[0].Generation++
				if selectionPriorCurrent(ticket.private.store.prior(ticket.private.key), f.learner.private, f.lease, ticket.private.key, f.query.Candidates, ticket.private.captures, f.clock.Load()) {
					t.Fatal("changed generation retained prior")
				}
				chain.metadata.Generations[0].Generation--
			case "different-target":
				f.admission.facts.Query.Target.Identity.Value = "other.example"
			case "different-dns":
				f.admission.facts.Query.DNSContextID = "other-native-dns"
			case "clock-rollback":
				f.clock.Store(ticket.private.issued - 1)
			}
			if reason == "chain-aba" || reason == "clear-restore" || reason == "clock-rollback" {
				if selectionPriorCurrent(ticket.private.store.prior(ticket.private.key), f.learner.private, f.lease, ticket.private.key, f.query.Candidates, ticket.private.captures, f.clock.Load()) {
					t.Fatal("retired history revived", reason)
				}
			} else {
				_, newTicket := f.prepare(t)
				if newTicket.private.key == ticket.private.key {
					t.Fatal("another exact target/DNS reused prior key")
				}
			}
			if !reflect.DeepEqual(before.Profiles, f.svc.stateStore().state.Profiles) {
				t.Fatal("history changed original profile")
			}
		})
	}
}

func TestScopedSelectionGenuineLeafNeedsNoInventedGeneration(t *testing.T) {
	leaf := &scopedChainTestCustody{metadata: RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{"DIRECT"}}}
	leaf.current.Store(true)
	if _, ok := scopedNativeChainCapture(leaf); !ok {
		t.Fatal("actual single leaf required fake group generation")
	}
	for _, metadata := range []RuntimeEnhancementTargetNativeChainMetadata{{AdapterChain: []string{"leaf", "group"}}, {AdapterChain: []string{"leaf", "inner", "outer"}},
		{AdapterChain: []string{"leaf", "inner", "outer"}, Generations: []RuntimeEnhancementNativeChainGeneration{{ObjectIdentity: "outer", ChildIdentity: "inner", Generation: 1}}}} {
		if scopedNativeChainMetadataValid(metadata) {
			t.Fatal("multilayer group missing generations accepted")
		}
	}
}

// Trusted-port scheduling only. The mobile fixture below separately exercises
// actual native locks and sockets; this checks the complete original ticket.
func TestScopedSelectionTicketContextKeepsOneShotDefaultAndAuthorityFences(t *testing.T) {
	for _, mode := range []string{"released", "deadline", "revoked", "source_changed", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			f := newSelectionFixture(t)
			_, ticket := f.prepare(t)
			var ordinaryCalls atomic.Int32
			f.reader.onSource = func(ctx context.Context) {
				ordinaryCalls.Add(1)
				if RuntimeEnhancementExecutionSourceMayWait(ctx) {
					t.Error("ordinary ticket Current acquired wait intent from a synthetic deadline")
				}
			}
			f.reader.sourceErr = context.DeadlineExceeded
			if ticket.Current() || ordinaryCalls.Load() != 1 || f.lease.private.retired.Load() || ticket.private.retired.Load() {
				t.Fatal("ordinary busy ticket changed its one-shot nonretiring fence")
			}
			f.reader.sourceErr = nil
			entered := make(chan context.Context, 1)
			release := make(chan struct{})
			f.reader.onSource = func(ctx context.Context) {
				if !RuntimeEnhancementExecutionSourceMayWait(ctx) {
					t.Error("bounded ticket source lost explicit wait intent")
				}
				select {
				case entered <- ctx:
				default:
				}
				select {
				case <-release:
				case <-ctx.Done():
				}
			}
			parent, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			done := make(chan bool, 1)
			go func() { done <- ticket.CurrentWithContext(parent) }()
			var check context.Context
			select {
			case check = <-entered:
			case <-time.After(time.Second):
				t.Fatal("original ticket never entered source validation")
			}
			deadline, bounded := check.Deadline()
			parentDeadline, _ := parent.Deadline()
			if !bounded || deadline.After(parentDeadline) || time.Until(deadline) > runtimeEnhancementExecutionCheckBudget {
				t.Fatal("ticket subcheck renewed Core or caller deadline")
			}
			if mode != "deadline" {
				switch mode {
				case "released":
					time.Sleep(2 * time.Millisecond)
				case "revoked":
					b := f.lease.Binding()
					command := mutationRequestForTest(t, time.UnixMilli(f.clock.Load()), 927090, CoreMutationRevokeEnhancementGrant,
						revokeEnhancementGrantMutationPayload{ProfileID: b.ProfileID, RecordID: b.RecordID,
							ExpectedRecordRevision: b.RecordRevision, ExpectedRecordSHA256: b.RecordSHA256,
							ExpectedCollectionRevision: b.CollectionRevision, ExpectedSlotRevision: b.SlotRevision})
					result, err := f.svc.executeCoreMutationWithClock(context.Background(), command, func() time.Time { return time.UnixMilli(f.clock.Load()) })
					if err != nil || result.State != MutationStateCommitted {
						t.Fatal("public revoke during original source check", result, err)
					}
				case "source_changed":
					f.reader.sourceErr = ErrRuntimeCatalogSource
				case "cancelled":
					cancel()
				}
				close(release)
			}
			var current bool
			select {
			case current = <-done:
			case <-time.After(time.Second):
				t.Fatal("ticket exceeded its existing bounded check")
			}
			f.reader.onSource = nil
			f.reader.sourceErr = nil
			if current != (mode == "released") {
				t.Fatal("transient recovery or withdrawal fence changed", mode, current)
			}
			if (mode == "released" || mode == "deadline" || mode == "cancelled") && !ticket.Current() {
				t.Fatal("transient/caller deadline retired an otherwise current original ticket")
			}
			if mode == "source_changed" && ticket.Current() {
				t.Fatal("source ABA revived the original lease")
			}
		})
	}
}

func tlsHelloTestCandidates(ticket *RuntimeEnhancementTargetSelectionTicket) []RuntimeEnhancementTargetSelectionCandidate {
	var candidates []RuntimeEnhancementTargetSelectionCandidate
	for _, id := range ticket.private.ranked.OrderedCandidateIdentities {
		candidates = append(candidates, RuntimeEnhancementTargetSelectionCandidate{id, ticket.private.captures[id].custody})
	}
	return candidates
}

func TestTLSHelloRacePermitActualGrantAndCustody(t *testing.T) {
	for _, mode := range []string{"cold", "probe_only", "collect_after_alternate", "active_trial", "strong_exact", "persisted_exact", "pause", "revoke"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			store, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			f := newSelectionFixtureWithGrant(t, store, "bandwidth_first", mode != "probe_only", mode == "probe_only")
			defer f.svc.Close()
			f.query.Target.Identity.Value = "download.customer.com"
			f.query.SpeedDestination.Family = "ipv4"
			for i := range f.query.Candidates {
				f.query.Candidates[i].SemanticSHA256 = speedPriorHash(i)
			}
			speedTestCollection(t, &f, speedPriorHash("same underlay"))
			if mode == "strong_exact" || mode == "persisted_exact" {
				trainSpeedTestPair(t, &f, 64<<10, 512<<10)
			}
			if mode == "persisted_exact" {
				if err := f.svc.Close(); err != nil {
					t.Fatal(err)
				}
				reopened, err := newFileStore(dir)
				if err != nil {
					t.Fatal(err)
				}
				f.svc = newServiceWithStore(reopened)
				defer f.svc.Close()
				f.reader = enhancementResumeAdmit(t, f.svc, f.lease.Binding().ProfileID, f.reader, time.UnixMilli(f.clock.Add(100)))
				f.query.DNSContextID = "new-process-dns"
				speedTestCollection(t, &f, speedPriorHash("same underlay"))
			}
			if mode == "active_trial" || mode == "collect_after_alternate" {
				count, index := 3, 0
				if mode == "collect_after_alternate" {
					count, index = 1, 1
				}
				for i := 0; i < count; i++ {
					now := f.clock.Add(10)
					branch := f.admission.facts.CandidateChains[index]
					facts := RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: branch.CandidateIdentity, AttemptID: fmt.Sprintf("actual-baseline-%d", i),
						Kind: "transport_opened", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now, StartedUnixNS: now * 1000000, ObservedUnixNS: now * 1000000,
						AdapterChain: branch.NativeChain.Metadata().AdapterChain, NativeChain: branch.NativeChain}
					flow, err := f.learner.AdmitEstablishedFlow(&scopedTransferTestAdmission{lease: f.lease, live: true, facts: facts})
					if err != nil {
						t.Fatal(err)
					}
					for seq := int64(1); seq <= 3; seq++ {
						scopedTransferWindow(t, f.learner, flow, f.clock, seq, time.Second, 64<<10)
					}
				}
			}
			r, ticket := f.prepare(t)
			if mode == "persisted_exact" && (!ticket.StrongL1() || ticket.Health().Trial != nil || ticket.Health().TransferComparison != nil || len(ticket.private.speedKeys) == 0) {
				t.Fatal("exact prior after restart", ticket.StrongL1(), ticket.Health().Trial != nil, ticket.Health().TransferComparison != nil, len(ticket.private.speedKeys), len(f.learner.private.core.priors.view.Load().rows))
			}
			if mode == "strong_exact" && !ticket.StrongL1() || mode == "active_trial" && ticket.Health().Trial == nil ||
				mode == "collect_after_alternate" && ticket.Health().TransferCollectionPreference == nil {
				t.Fatal("missing warm/trial control fixture")
			}
			candidates := tlsHelloTestCandidates(ticket)
			claim := func() func(context.Context) bool {
				_, current := ticket.ClaimTLSHelloRace(t.Context(), candidates)
				return current
			}
			swapped := slices.Clone(candidates)
			swapped[0].NativeChain, swapped[1].NativeChain = swapped[1].NativeChain, swapped[0].NativeChain
			if _, current := ticket.ClaimTLSHelloRace(t.Context(), swapped); current != nil {
				t.Fatal("swapped native handles admitted")
			}
			current := claim()
			if mode == "probe_only" || mode == "active_trial" || mode == "collect_after_alternate" || mode == "strong_exact" || mode == "persisted_exact" {
				if current != nil {
					t.Fatal("ineligible target or probe grant obtained a race")
				}
				return
			}
			if current == nil || !current(t.Context()) || claim() != nil {
				t.Fatal("race permit was missing or replayable", r, ticket.private.healthReadStage)
			}
			b := f.lease.Binding()
			now := time.UnixMilli(f.clock.Load())
			switch mode {
			case "pause":
				revision := uint64(0)
				target := f.query.Target.Identity
				payload := setRuntimeTargetTransferPausedPayload{ProfileID: b.ProfileID, ExpectedConfigurationRevision: b.ConfigurationRevision,
					ExpectedControlRevision: &revision, Paused: new(bool), Target: runtimeTargetMutationIdentity{Kind: string(target.Kind), Value: target.Value, Port: target.Port, Protocol: string(target.Protocol), Family: string(target.Family)}}
				*payload.Paused = true
				command := mutationRequestForTest(t, now, 937010, CoreMutationSetRuntimeTargetTransferPaused, payload)
				out, err := f.svc.executeCoreMutationAt(t.Context(), command, now)
				if err != nil || out.State != MutationStateCommitted {
					t.Fatal("pause", out, err)
				}
			case "revoke":
				command := mutationRequestForTest(t, now, 937011, CoreMutationRevokeEnhancementGrant, revokeEnhancementGrantMutationPayload{ProfileID: b.ProfileID, RecordID: b.RecordID,
					ExpectedRecordRevision: b.RecordRevision, ExpectedRecordSHA256: b.RecordSHA256, ExpectedCollectionRevision: b.CollectionRevision, ExpectedSlotRevision: b.SlotRevision})
				out, err := f.svc.executeCoreMutationAt(t.Context(), command, now)
				if err != nil || out.State != MutationStateCommitted {
					t.Fatal("revoke", out, err)
				}
			case "cold":
				f.clock.Store(ticket.private.until)
			}
			if current(t.Context()) {
				t.Fatal("stale authority remained usable")
			}
		})
	}
}

type tlsHelloTestWitness struct {
	*enhancementLearningTestWitness
	observation RuntimeEnhancementTLSHelloRace
	ticket      *RuntimeEnhancementTargetSelectionTicket
}

func (w *tlsHelloTestWitness) TargetTLSHelloRace() (RuntimeEnhancementTLSHelloRace, *RuntimeEnhancementTargetSelectionTicket) {
	return w.observation, w.ticket
}

func TestTLSHelloRaceOnlyClaimedWinnerEmitsFrozenCacheObservation(t *testing.T) {
	for _, winner := range []int{1, 2} {
		t.Run(fmt.Sprintf("candidate_%d", winner+1), func(t *testing.T) { testTLSHelloWinnerObservation(t, winner) })
	}
}

func testTLSHelloWinnerObservation(t *testing.T, winner int) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := newSelectionFixtureWithGrant(t, store, "bandwidth_first", true, false)
	defer f.svc.Close()
	f.query.Target.Identity.Value = "download.customer.com"
	f.query.SpeedDestination.Family = "ipv4"
	if winner == 2 {
		f.query.Candidates = append(f.query.Candidates, routing.ScopedNativeRankCandidate{Identity: "actual-root/third", Direction: "proxy"})
	}
	for i := range f.query.Candidates {
		f.query.Candidates[i].SemanticSHA256 = speedPriorHash(i)
	}
	speedTestCollection(t, &f, speedPriorHash("same underlay"))
	rank, ticket := f.prepare(t)
	ids := rank.OrderedCandidateIdentities
	candidates := tlsHelloTestCandidates(ticket)
	chain := candidates[winner].NativeChain
	at := f.clock.Add(3)
	facts := RuntimeEnhancementTargetOutcome{Query: f.query, Kind: "adapter_return", AttemptID: "native-scoped-tcp-v1:102", CandidateIdentity: ids[winner], StartedAtUnixMS: at - 1, ObservedAtUnixMS: at, NativeChain: chain, AdapterChain: chain.Metadata().AdapterChain}
	observation := RuntimeEnhancementTLSHelloRace{PrimaryCandidateIdentity: ids[0], SecondaryCandidateIdentity: ids[winner], WinnerCandidateIdentity: ids[winner], WinnerAttemptID: facts.AttemptID, ClientHelloToServerHelloUS: 739, ObservedAtUnixMS: at}
	w := &tlsHelloTestWitness{&enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}, observation, ticket}
	if retainTLSHelloRace(runtimeEnhancementTargetLearningEntry{}, ticket.private.key, w, facts, at).lastTLSHelloRace != nil {
		t.Fatal("unclaimed race emitted evidence")
	}
	if winner == 2 {
		for _, bad := range []RuntimeEnhancementTargetSelectionCandidate{{ids[2], nil}, {ids[2], candidates[1].NativeChain}, {ids[1], chain}} {
			invalid := slices.Clone(candidates)
			invalid[2] = bad
			if _, current := ticket.ClaimTLSHelloRace(t.Context(), invalid); current != nil {
				t.Fatal("claimed a third branch with mismatched identity or custody")
			}
		}
		_, pair := f.prepare(t)
		if _, current := pair.ClaimTLSHelloRace(t.Context(), candidates[:2]); current == nil {
			t.Fatal("missing two-candidate claim")
		}
		w.ticket = pair
		if retainTLSHelloRace(runtimeEnhancementTargetLearningEntry{}, pair.private.key, w, facts, at).lastTLSHelloRace != nil {
			t.Fatal("two-candidate claim emitted evidence for an unclaimed third winner")
		}
		w.ticket = ticket
	}
	if _, current := ticket.ClaimTLSHelloRace(t.Context(), candidates); current == nil || !current(t.Context()) {
		t.Fatal("missing race grant")
	}
	w.observation.WinnerAttemptID = "other"
	if retainTLSHelloRace(runtimeEnhancementTargetLearningEntry{}, ticket.private.key, w, facts, at).lastTLSHelloRace != nil {
		t.Fatal("wrong attempt emitted evidence")
	}
	w.observation = observation
	for _, bad := range []struct{ lead, bound int64 }{{-1, 1}, {1, -1}, {2, 1}, {1, 20}, {0, 2}} {
		w.observation.UnansweredLeadMS, w.observation.PeerWaitLowerBoundMS = bad.lead, bad.bound
		if retainTLSHelloRace(runtimeEnhancementTargetLearningEntry{}, ticket.private.key, w, facts, at).lastTLSHelloRace != nil {
			t.Fatalf("invalid peer wait interval accepted: %+v", bad)
		}
	}
	w.observation = observation
	w.observation.UnansweredLeadMS, w.observation.PeerWaitLowerBoundMS = 1, 2
	if winner == 1 {
		observation = w.observation
	} else {
		if retainTLSHelloRace(runtimeEnhancementTargetLearningEntry{}, ticket.private.key, w, facts, at).lastTLSHelloRace != nil {
			t.Fatal("replacement manufactured a peer wait")
		}
		w.observation = observation
	}
	r, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || r.Accepted != 1 {
		t.Fatal(r, err)
	}
	read := func() *RuntimeEnhancementTLSHelloRace {
		p, e := f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.lease.Binding().ProfileID, Target: &f.query.Target.Identity, NowUnixMS: f.clock.Load()})
		if e != nil || len(p.Entries) != 1 || p.Entries[0].LastTLSHelloRace == nil {
			t.Fatal("live cache observation", p, e)
		}
		transfer := p.Entries[0].Transfer
		if transfer == nil || len(transfer.Adoptions) != 1 {
			t.Fatalf("winner has no retained adapter chain: %+v", transfer)
		}
		a := transfer.Adoptions[0]
		if a.AttemptID != observation.WinnerAttemptID || a.CandidateIdentity != ids[winner] || a.Selection.ActualAttemptLane != "tls_hello_race" || len(a.AdapterChain) == 0 || !slices.Equal(a.AdapterChain, facts.AdapterChain) {
			t.Fatalf("winner was attributed to a different exit: %+v", a)
		}
		return p.Entries[0].LastTLSHelloRace
	}
	first := read()
	if *first != observation {
		t.Fatal(first)
	}
	first.WinnerAttemptID = "local-copy"
	if *read() != observation {
		t.Fatal("response retained writable live storage")
	}
	if cold := newRuntimeEnhancementTargetLearningStore(store.state.RuntimeScopedTargetCache); cold.view.Load().entries[ticket.private.key].lastTLSHelloRace != nil {
		t.Fatal("history recreated live TLS evidence")
	}
}

type retryOnlyRaceWitness struct{ *tlsHelloTestWitness }

func (w retryOnlyRaceWitness) TargetTLSHelloRace() (RuntimeEnhancementTLSHelloRace, *RuntimeEnhancementTargetSelectionTicket) {
	return RuntimeEnhancementTLSHelloRace{}, nil
}

func (w retryOnlyRaceWitness) TargetTLSHelloRetry() (RuntimeEnhancementTLSHelloRace, *RuntimeEnhancementTargetSelectionTicket) {
	return w.observation, w.ticket
}

func TestTLSHelloRetryRotatesOnlyClaimedCompetitorsWithoutTiming(t *testing.T) {
	_, e, flow, facts := directShortFixture(t)
	q, at := facts.Query, facts.ObservedAtUnixMS
	k := runtimeEnhancementLearningKey{OriginalAdapter: "DIRECT", Target: q.Target.Identity}
	ids := []string{q.Candidates[0].Identity, q.Candidates[1].Identity}
	ticket := &RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{
		key: k, lease: flow.lease, issued: at - 1, until: at + 5,
		ranked: routing.ScopedNativeRankResult{OrderedCandidateIdentities: ids},
	}}
	r := RuntimeEnhancementTLSHelloRace{PrimaryCandidateIdentity: ids[0], SecondaryCandidateIdentity: ids[1],
		WinnerCandidateIdentity: ids[0], WinnerAttemptID: facts.AttemptID, ObservedAtUnixMS: at}
	w := retryOnlyRaceWitness{&tlsHelloTestWitness{&enhancementLearningTestWitness{lease: flow.lease, current: true, facts: facts}, r, ticket}}
	if got := retainTLSHelloRace(e, k, w, facts, at); got.recentTLSRace(at) {
		t.Fatal("unclaimed pair counted")
	}
	ticket.private.raceCandidates.Store(2)
	w.observation.WinnerAttemptID = "other"
	if got := retainTLSHelloRace(e, k, w, facts, at); got.recentTLSRace(at) {
		t.Fatal("another socket counted")
	}
	w.observation = r
	got := retainTLSHelloRace(e, k, w, facts, at)
	got = retainTLSHelloRace(got, k, w, facts, at)
	if !got.recentTLSRace(at) || got.backupRounds[0] != 1 || got.backupRounds[1] != 1 || got.lastTLSHelloRace != nil || len(got.adoptions) > 0 {
		t.Fatalf("retry counted twice, fabricated timing, or missed participant: %v", got.backupRounds)
	}
	if got.recentTLSRace(at + shortSlowRetryMS) {
		t.Fatal("old pair blocked remeasurement")
	}
}

// Keep a real policy, graph, grants and Rank implementation. Supply a detached
// learning view to isolate the ordering of competing actions on one request.
func TestSelectionMeasurementArbitration(t *testing.T) {
	for _, kind := range []string{"eligible", "replaced", "response arrived", "bulk arrived", "no live source", "insufficient setup time", "no proof of reply", "prior rejected", "prior used", "related only", "health loss", "transfer trial", "concurrent", "consumed"} {
		t.Run(kind, func(t *testing.T) {
			p, e, f, x, peer := steadyReviewFixture(t, false)
			now, q := x.ObservedAtUnixMS, x.Query
			e = p.stageShortExploration(e, f, x, now, nil)
			offer := e.shortOffer
			if offer == nil || offer.candidate != peer {
				t.Fatal("no comparison")
			}
			key := runtimeEnhancementLearningKey{Target: q.Target.Identity}
			source := selectionEvidence{view: &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}}}
			p.cache.view.Store(source.view)
			ranker, err := routing.PrepareScopedNativeRank(p.profile, p.generation, p.collection.private.planning.Behavior, q.Candidates)
			if err != nil {
				t.Fatal(err)
			}
			match, err := routing.RoutePlanTargetMatchKey(q.Target.Identity)
			if err != nil {
				t.Fatal(err)
			}
			ticket := runtimeScopedSelectionTicket{learner: p, key: key, lease: f.lease, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q}}
			input := routing.ScopedNativeRankInput{Network: p.network, NowUnixMS: now, ValidUntilUnixMS: now + 5500, MatchKey: match,
				ProfileFallbackProtocol: routing.TargetTCP, OriginalGroup: []string{"US", "HK"}, HealthObservedAtUnixMS: now, HealthValidUntilUnixMS: now + 5400}
			var health RuntimeEnhancementTargetHealth
			switch kind {
			case "replaced", "response arrived", "bulk arrived":
				live := source.view.successor(now)
				latest := live.entries[key]
				switch kind {
				case "replaced":
					latest.shortOffer = &runtimeShortExplorationOffer{original: offer.original, candidate: offer.candidate, issued: offer.issued, until: offer.until}
				case "bulk arrived":
					latest.bulkActivity = &scopedBulkActivity{at: now, until: now + 1000}
				case "response arrived":
					latest.responseStarts = append(slices.Clone(latest.responseStarts), shortChangeSamples(t, peer, now-75, 21)...)
				}
				live.entries[key] = latest
				p.cache.view.Store(live)
			case "insufficient setup time":
				source.through = offer.until
			case "no live source":
				source.view = nil
			case "no proof of reply":
				source.empty = true
				input.ColdOriginalIdentity = q.OriginalCandidateIdentity
				input.HealthObservedAtUnixMS = 0
				input.HealthValidUntilUnixMS = 0
			case "health loss":
				input.Health = []routing.ScopedNativeRankHealth{{Identity: peer, Health: routing.PathHealth{ContextID: p.network.OpaqueID, State: routing.PathHealthDegraded, ConsecutiveFailures: 1, LastObservedUnixMS: now}}}
				health.Health = input.Health
			case "transfer trial":
				health.Trial = &RuntimeEnhancementTransferTrial{}
			case "consumed":
				if !offer.claim(t.Context(), now) {
					t.Fatal("initial claim")
				}
			case "prior rejected", "prior used", "related only":
				path := func(i int) routing.BoundPathRef {
					v, err := routing.ScopedNativeCandidatePath(p.profile, p.generation, q.Candidates[i])
					if err != nil {
						t.Fatal(err)
					}
					return v
				}
				input.SpeedPriors = []routing.SpeedPriorPair{{Tier: routing.SpeedPriorTarget, Winner: routing.SpeedPriorSide{Path: path(0), Lower: 6_000_000, Upper: 7_000_000},
					Other: routing.SpeedPriorSide{Path: path(2), Lower: 900_000, Upper: 1_000_000}, ObservedMS: now - 1, ExpiresMS: now + 5000}}
				if kind == "related only" {
					input.SpeedPriors[0].Tier = routing.SpeedPriorRegistrable
				}
				if kind == "prior rejected" {
					conflict := input.SpeedPriors[0]
					conflict.Winner.Path, conflict.Other.Path = conflict.Other.Path, conflict.Winner.Path
					input.SpeedPriors = append(input.SpeedPriors, conflict)
				}
			}
			var claimed atomic.Int32
			rank := func(h RuntimeEnhancementTargetHealth) {
				result, measurement, err := ticket.rankWithMeasurements(t.Context(), ranker, input, h, source)
				taken := measurement.offer
				if h.Trial != nil {
					if measurement != (selectionMeasurement{}) {
						t.Error("transfer trial inherited another call's measurement")
					}
				} else if measurement.observation != measureFirstReply {
					t.Error("ordinary response hint missing")
				}
				if err != nil {
					t.Error("rank", err)
					return
				}
				if taken != nil {
					if result.Plan.ReasonCode != routing.RoutePlanReasonShortExploration || result.OrderedCandidateIdentities[0] != peer || taken != offer || (len(result.SpeedPriorPairs) == 1) != (kind == "related only") {
						t.Error("unrelated receipt gained selection")
					}
					claimed.Add(1)
				} else if result.Plan.ReasonCode == routing.RoutePlanReasonShortExploration {
					t.Error("unclaimed comparison escaped")
				}
				if kind == "prior used" && len(result.SpeedPriorPairs) != 1 {
					t.Error("accepted speed evidence not used")
				}
			}
			if kind == "concurrent" {
				var wg sync.WaitGroup
				for range 32 {
					wg.Go(func() { rank(health) })
					wg.Go(func() { rank(RuntimeEnhancementTargetHealth{Trial: &RuntimeEnhancementTransferTrial{}}) })
				}
				wg.Wait()
			} else {
				rank(health)
			}
			if ticket.observation != measureNone || ticket.shortOffer != nil || input.TransferCollectionPreference != nil || input.BackupChallengers != nil {
				t.Error("rank changed the shared ticket or caller's input")
			}
			expected := kind == "eligible" || kind == "related only" || kind == "prior rejected" || kind == "concurrent"
			if expected && claimed.Load() != 1 || !expected && claimed.Load() != 0 || (offer.claimedAt.Load() > 0) != (expected || kind == "consumed") ||
				(offer.claimedAt.Load() < 0) != (kind == "health loss" || kind == "response arrived") {
				t.Fatalf("claims=%d claimed at=%d", claimed.Load(), offer.claimedAt.Load())
			}
		})
	}
}

func TestScopedRankProjectionIsPureAndBounded(t *testing.T) {
	f := newSelectionFixtureWithGrant(t, nil, "balanced", true, false)
	p := f.learner.private
	src := slices.Clone(f.query.Candidates)
	original, err := p.candidateRanker(src, false)
	if err != nil {
		t.Fatal(err)
	}
	pool := slices.Clone(src)
	src[0].Identity = "changed-by-caller"
	same, err := p.candidateRanker(pool, false)
	if err != nil || same != original {
		t.Fatal("candidate identity alias or miss", err)
	}
	parallel, err := p.candidateRanker(pool, true)
	if err != nil || parallel == original {
		t.Fatal("serial and parallel modes shared their behavior")
	}
	if got, err := p.candidateRanker(pool, false); err != nil || got != original {
		t.Fatal("parallel mode displaced the serial slot")
	}
	copyPool := slices.Clone(pool)
	copyPool[1].SemanticSHA256 = "sha256:" + strings.Repeat("c", 64)
	changed, err := p.candidateRanker(copyPool, false)
	if err != nil || changed == original {
		t.Fatal("changed semantics reused the old projection")
	}
	copyPool[1] = copyPool[0]
	if _, err := p.candidateRanker(copyPool, false); err == nil {
		t.Fatal("duplicate member bypassed validation")
	}
	if got, _ := p.candidateRanker(pool, true); got != parallel {
		t.Fatal("invalid candidate set disturbed an independent mode")
	}

	// Concurrent readers can use the same graph for different actual matches.
	// Every order and deadline must still follow its own request.
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Go(func() {
			c := slices.Clone(pool)
			if i%3 == 1 {
				slices.Reverse(c)
			}
			if i%3 == 2 {
				c[1].Identity = "other-authorized-candidate"
			}
			mode := i%2 == 0
			now := f.clock.Load() + int64(i)
			for turn := range 16 {
				want := c[turn%2].Identity
				r, err := p.candidateRanker(c, mode)
				if err != nil {
					t.Error(err)
					return
				}
				result, err := r.Rank(routing.ScopedNativeRankInput{Network: p.network, NowUnixMS: now, ValidUntilUnixMS: now + 2500, ColdOriginalIdentity: want})
				if err != nil || len(result.OrderedCandidateIdentities) != len(c) || result.OrderedCandidateIdentities[0] != want || result.Plan.ValidUntilUnixMS > now+2500 || (result.Plan.Secondary != nil) != mode {
					t.Errorf("mixed dynamic rank inputs or permissions: mode=%v order=%v err=%v", mode, result.OrderedCandidateIdentities, err)
					return
				}
				result.OrderedCandidateIdentities[0] = "caller"
				result.Plan.OrderedCandidates[0] = routing.BoundPathRef{}
			}
		})
	}
	wg.Wait()
}

func TestScopedSelectionSetupSkipsExpiringMeasurementWithoutRetiringIt(t *testing.T) {
	// A previous reply is still valid when the next connection is admitted,
	// but would retire before the first TLS reply. Its age must not kill the
	// new connection or become authority to extend the original ticket.
	for _, fresh := range []bool{false, true} {
		t.Run(fmt.Sprint("fresh=", fresh), func(t *testing.T) {
			f := newSelectionFixture(t)
			f.sample(t, 0, "first", "transport_closed", 5)
			if fresh {
				f.sample(t, 0, "second", "transport_closed", 5)
			}
			p := f.learner.private
			now := f.clock.Load()
			key, ok := p.key(f.lease, f.query, now)
			if !ok {
				t.Fatal("fixture")
			}
			next := p.cache.view.Load().successor(now)
			e := next.entries[key]
			e.snapshot = cloneScopedCacheEvidence(e.snapshot)
			changed := false
			for i := range e.snapshot.Records {
				for j := range e.snapshot.Records[i].Events {
					v := &e.snapshot.Records[i].Events[j]
					if v.AttemptID == "first" {
						v.ValidUntilUnixMS = now + 36
						changed = true
					}
				}
			}
			if !changed {
				t.Fatal("no original observation")
			}
			next.entries[key] = e
			p.cache.view.Store(next)
			_, first := f.prepare(t)
			if first.private.until != now+36 {
				t.Fatal("immediate view missed early expiry", first.private.until-now)
			}
			ranked, second, reason, err := f.learner.PrepareSelectionForSetup(t.Context(), f.admission, time.Second)
			if err != nil || second == nil || ranked.Plan.ValidUntilUnixMS <= now+1000 || !second.Current() {
				t.Fatal("new setup window", reason, err)
			}
			if (len(second.Health().Health) > 0) != fresh {
				t.Fatal("wrong samples used", second.Health().Health)
			}
			if !first.Current() || first.private.until != now+36 || p.cache.view.Load() != next {
				t.Fatal("selection changed a live ticket or learned history")
			}
			f.clock.Add(36)
			if first.Current() || !second.Current() {
				t.Fatal("new ticket inherited the old deadline or extended the old ticket")
			}
			f.admission.current.Store(false)
			if second.Current() {
				t.Fatal("withdrawal ignored after setup filtering")
			}
		})
	}
}
func TestScopedSelectionSetupReportsOnlyFirstShortBoundary(t *testing.T) {
	f := newSelectionFixture(t)
	now := f.clock.Load()
	remaining := time.Duration(f.lease.Binding().ValidUntilUnixMS-now) * time.Millisecond
	f.admission.facts.Query.Target.DNSValidUntilUnixMS = now + 1000
	for _, tc := range []struct {
		window     time.Duration
		lease, dns int64
	}{
		{remaining, 1, 0}, // Both are too short. Count the first guard only.
		{time.Second, 0, 1},
		{time.Second - time.Nanosecond, 0, 1},
		{-time.Nanosecond, 0, 0}, // Invalid input is not an expiry.
	} {
		l, d, p := learningCounts.setupLease.Load(), learningCounts.setupDNS.Load(), learningCounts.setupPlan.Load()
		_, ticket, reason, err := f.learner.PrepareSelectionForSetup(t.Context(), f.admission, tc.window)
		if err == nil || ticket != nil || reason != "setup_window" ||
			learningCounts.setupLease.Load()-l != tc.lease || learningCounts.setupDNS.Load()-d != tc.dns || learningCounts.setupPlan.Load() != p {
			t.Fatal("wrong boundary or changed setup guard", tc, reason, err)
		}
	}
	_, ticket, reason, err := f.learner.PrepareSelectionForSetup(t.Context(), f.admission, 999*time.Millisecond)
	if err != nil || ticket == nil || !ticket.Current() {
		t.Fatal("valid shorter setup was deferred", reason, err)
	}
	ticket.DiscardPendingSelection()
}

func TestScopedSelectionSetupDoesNotSpendWhenLeaseEnds(t *testing.T) {
	f := newSelectionFixture(t)
	remaining := time.Duration(f.lease.Binding().ValidUntilUnixMS-f.clock.Load()) * time.Millisecond
	for _, window := range []time.Duration{remaining, remaining - time.Nanosecond, remaining + time.Second, -time.Nanosecond} {
		_, ticket, reason, err := f.learner.PrepareSelectionForSetup(t.Context(), f.admission, window)
		if err == nil || ticket != nil || reason != "setup_window" {
			t.Fatal("unsafe budget accepted", window, reason, err)
		}
	}
	if !f.lease.Current() {
		t.Fatal("refusal revoked a valid lease")
	}
}
