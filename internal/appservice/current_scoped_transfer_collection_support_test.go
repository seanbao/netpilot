package appservice

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Core trusted-port DNS occurrences, not an actual Native resolver/socket.
// Each new occurrence is a separate immutable object. An unchanged DNS epoch
// may use retained samples, but neither that nor a new catalogue capture alters
// any earlier occurrence's deadline or establishes source authenticity.
type currentCollectionDNSOccurrence struct {
	id    uint64
	query RuntimeEnhancementTargetQuery
}

type currentCollectionFlowAdmission struct {
	fixture    *currentScopedCollection
	occurrence *currentCollectionDNSOccurrence
	lease      *RuntimeEnhancementExecutionLease
	facts      RuntimeEnhancementTargetOutcome
}

func (w *currentCollectionFlowAdmission) NativeCurrent() bool {
	return w != nil && w.fixture.sourceCurrent() && w.occurrence != nil && reflect.DeepEqual(w.facts.Query, w.occurrence.query) &&
		w.facts.NativeChain != nil && w.facts.NativeChain.NativeCurrent()
}
func (w *currentCollectionFlowAdmission) Lease() *RuntimeEnhancementExecutionLease { return w.lease }
func (w *currentCollectionFlowAdmission) Facts() RuntimeEnhancementTargetOutcome {
	return cloneScopedTransferFacts(w.facts)
}

type currentCollectionSelectionAdmission struct {
	fixture    *currentScopedCollection
	occurrence *currentCollectionDNSOccurrence
	lease      *RuntimeEnhancementExecutionLease
	facts      RuntimeEnhancementTargetSelectionAdmissionFacts
}

func (w *currentCollectionSelectionAdmission) NativeCurrent() bool {
	if w == nil || !w.fixture.sourceCurrent() || w.occurrence == nil || !reflect.DeepEqual(w.facts.Query, w.occurrence.query) {
		return false
	}
	for _, candidate := range w.facts.CandidateChains {
		if candidate.NativeChain == nil || !candidate.NativeChain.NativeCurrent() {
			return false
		}
	}
	return true
}
func (w *currentCollectionSelectionAdmission) Lease() *RuntimeEnhancementExecutionLease {
	return w.lease
}
func (w *currentCollectionSelectionAdmission) Facts() RuntimeEnhancementTargetSelectionAdmissionFacts {
	return cloneSelectionAdmission(w.facts)
}

type currentScopedCollection struct {
	f          *legacyPositiveScopedTransfer
	chains     map[string]*scopedChainTestCustody
	occurrence *currentCollectionDNSOccurrence
	nextDNS    uint64
	key        runtimeEnhancementLearningKey
}

func newCurrentScopedCollection(t *testing.T, direct bool) *currentScopedCollection {
	t.Helper()
	return newCurrentScopedCollectionWithStore(t, nil, direct)
}

func newCurrentScopedCollectionWithStore(t *testing.T, store *stateStore, direct bool) *currentScopedCollection {
	t.Helper()
	f := newLegacyPositiveScopedTransfer(t, store, direct) // Real public Review/Confirm.
	c := &currentScopedCollection{f: f, chains: map[string]*scopedChainTestCustody{}}
	for _, candidate := range f.query.Candidates {
		c.chains[candidate.Identity] = scopedChainCustodyForTest(candidate.Identity, 1)
	}
	c.newDNS(t, f.query.DNSContextID)
	return c
}

func (c *currentScopedCollection) sourceCurrent() bool {
	return c != nil && c.f != nil && c.f.reader.valid && c.f.reader.graphValid && c.f.reader.sourceErr == nil
}

func (c *currentScopedCollection) newDNS(t *testing.T, epoch string) *currentCollectionDNSOccurrence {
	return c.newDNSTarget(t, epoch, c.f.query.Target.Identity)
}

func (c *currentScopedCollection) newDNSTarget(t *testing.T, epoch string, target routing.TargetIdentity) *currentCollectionDNSOccurrence {
	t.Helper()
	c.nextDNS++
	q := cloneScopedTransferFacts(RuntimeEnhancementTargetOutcome{Query: c.f.query}).Query
	q.DNSContextID = epoch
	q.Target.Identity = target
	q.Target.Source, q.Target.Confidence = routing.TargetSourceHosts, routing.TargetConfidenceCorroborated
	q.Target.DNSValidUntilUnixMS = c.f.clock.Load() + 10_000
	occurrence := &currentCollectionDNSOccurrence{id: c.nextDNS, query: q}
	c.occurrence, c.f.query = occurrence, q
	return occurrence
}

func (c *currentScopedCollection) recapture(t *testing.T) {
	t.Helper()
	c.f.freshCapture(t) // New opaque execution lease, not a DNS renewal.
}

func (c *currentScopedCollection) admission(occurrence *currentCollectionDNSOccurrence, id string, candidate int, trial *RuntimeEnhancementTransferTrial) *currentCollectionFlowAdmission {
	now := c.f.clock.Add(10)
	chain := c.chains[occurrence.query.Candidates[candidate].Identity]
	return &currentCollectionFlowAdmission{fixture: c, occurrence: occurrence, lease: c.f.lease,
		facts: RuntimeEnhancementTargetOutcome{Query: occurrence.query, CandidateIdentity: occurrence.query.Candidates[candidate].Identity,
			AttemptID: fmt.Sprintf("dns-%d:%s", occurrence.id, id), Kind: "transport_opened", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now,
			StartedUnixNS: now * 1_000_000, ObservedUnixNS: now * 1_000_000, RequestedAddress: "198.51.100.1", AdapterChain: chain.Metadata().AdapterChain, NativeChain: chain, Trial: trial}}
}

func (c *currentScopedCollection) stream(t *testing.T, id string, candidate int, trial *RuntimeEnhancementTransferTrial, down int64) *RuntimeEnhancementTargetFlow {
	t.Helper()
	flow := c.opened(t, id, candidate, trial)
	for sequence := int64(1); sequence <= 3; sequence++ {
		scopedTransferWindow(t, c.f.learner, flow, c.f.clock, sequence, time.Second, down)
	}
	if c.f.clock.Load() >= flow.private.facts.Query.Target.DNSValidUntilUnixMS || flow.private.positiveUntil != flow.private.facts.Query.Target.DNSValidUntilUnixMS {
		t.Fatal("positive qualified sample was not wholly within its original short DNS identity")
	}
	c.key = flow.private.key
	return flow
}

func (c *currentScopedCollection) opened(t *testing.T, id string, candidate int, trial *RuntimeEnhancementTransferTrial) *RuntimeEnhancementTargetFlow {
	t.Helper()
	witness := c.admission(c.occurrence, id, candidate, trial)
	flow, err := c.f.learner.AdmitEstablishedFlow(witness)
	if err != nil || flow == nil || !flow.Current() {
		t.Fatal("new independently current DNS occurrence did not admit opaque flow", err)
	}
	return flow
}

func (c *currentScopedCollection) entry() runtimeEnhancementTargetLearningEntry {
	return c.f.learner.private.cache.view.Load().entries[c.key]
}

func (c *currentScopedCollection) prepare(t *testing.T) (routing.ScopedNativeRankResult, *RuntimeEnhancementTargetSelectionTicket) {
	t.Helper()
	witness := &currentCollectionSelectionAdmission{fixture: c, occurrence: c.occurrence, lease: c.f.lease,
		facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: c.occurrence.query}}
	for _, candidate := range c.occurrence.query.Candidates {
		witness.facts.CandidateChains = append(witness.facts.CandidateChains, RuntimeEnhancementTargetSelectionCandidate{CandidateIdentity: candidate.Identity, NativeChain: c.chains[candidate.Identity]})
	}
	ranked, ticket, err := c.f.learner.PrepareSelection(t.Context(), witness)
	if err != nil || ticket == nil || !ticket.Current() || ticket.private.until > c.occurrence.query.Target.DNSValidUntilUnixMS {
		t.Fatal("actual public scoped preallocation/single Rank missing or beyond current DNS", err)
	}
	return ranked, ticket
}

func (c *currentScopedCollection) expiredDNS(t *testing.T, original *currentCollectionDNSOccurrence) {
	t.Helper()
	before, version := cloneScopedTransferState(c.entry().transfer), c.f.svc.stateStore().versionLocked()
	if _, ok := c.f.learner.Read(c.f.lease, original.query, c.f.clock.Load()); ok {
		t.Fatal("expired original DNS query obtained executable health/preferences")
	}
	if flow, err := c.f.learner.AdmitEstablishedFlow(c.admission(original, "expired-new-dial", 0, nil)); err == nil || flow != nil {
		t.Fatal("moving clock or a fresh lease gave the expired occurrence a new dial")
	}
	if !reflect.DeepEqual(before, c.entry().transfer) || version != c.f.svc.stateStore().versionLocked() {
		t.Fatal("expired read/new dial changed original sample identity, quota or TTL")
	}
}

func (c *currentScopedCollection) pause(t *testing.T, paused bool, nonce int) {
	t.Helper()
	target := c.f.query.Target.Identity
	page := targetPageForTest(t, c.f.svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: c.f.lease.Binding().ProfileID, Target: &target, PageSize: 1}}, c.f.clock.Load())
	now := time.UnixMilli(c.f.clock.Load())
	command := mutationRequestForTest(t, now, nonce, CoreMutationSetRuntimeTargetTransferPaused, transferControlPayloadForTest(page, target, paused))
	outcome := executeMutationForTest(t, c.f.svc, command, now)
	if outcome.State != MutationStateCommitted || outcome.TargetTransferControl == nil || outcome.TargetTransferControl.Paused != paused {
		t.Fatal("real public pause/resume command failed", outcome)
	}
}

func currentScopedShortDNSCollectionThresholds(t *testing.T) {
	for _, count := range []int{1, 2, 3} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			c := newCurrentScopedCollection(t, false)
			original := c.occurrence
			for i := 0; i < count; i++ {
				c.stream(t, fmt.Sprintf("baseline-%d", i), 0, nil, 64<<10)
			}
			before := cloneScopedTransferState(c.entry().transfer)
			originalTrial := beforeTrialMetadata(c.entry())
			if before == nil || len(before.Decision.Samples) != count || before.Decision.ValidUntilUnixMS != before.Decision.CreatedUnixMS+defaultTransferDecisionTTLMS {
				t.Fatal("qualified independent 1/2/3 baseline samples or original five-minute expiry missing")
			}
			c.f.clock.Store(original.query.Target.DNSValidUntilUnixMS + 1)
			c.expiredDNS(t, original)
			fresh := c.newDNS(t, original.query.DNSContextID)
			c.recapture(t)
			if fresh == original || fresh.id == original.id || fresh.query.Target.DNSValidUntilUnixMS <= original.query.Target.DNSValidUntilUnixMS {
				t.Fatal("fixture reused old DNS occurrence instead of independent current readmission")
			}
			ranked, ticket := c.prepare(t)
			health := ticket.Health()
			if ranked.OrderedCandidateIdentities[0] != c.f.query.Candidates[0].Identity || ranked.Plan.ConfidenceBPS != 0 || health.TransferComparison != nil || (count < 3 && health.TransferTrialPreference != nil) || (count == 3 && health.TransferTrialPreference == nil) {
				t.Fatal("short DNS expiry erased stable baseline, fabricated health or changed 1/2/3 trial threshold", ranked, health)
			}
			if count == 3 {
				metadata := health.Trial.Metadata()
				if metadata.MaxNewConnections != 3 || metadata.MaxConcurrentConnections != 1 || metadata.DialTimeoutMS != 1000 || metadata != originalTrial {
					t.Fatal("fresh current DNS reissued/expanded original finite trial", metadata)
				}
			}
			version := c.f.svc.stateStore().versionLocked()
			again, _ := c.prepare(t)
			if version != c.f.svc.stateStore().versionLocked() || !reflect.DeepEqual(ranked, again) || !reflect.DeepEqual(before, c.entry().transfer) {
				t.Fatal("rebuilding renewed collection, samples or original trial")
			}
			if count == 1 {
				c.pause(t, true, 965001)
				if ticket.Current() {
					t.Error("previously prepared collection ticket stayed executable after committed target pause")
				}
				paused, pausedTicket := c.prepare(t)
				if pausedTicket.Health().TransferCollectionPreference != nil || pausedTicket.Health().TransferTrialPreference != nil || paused.Plan.ReasonCode == routing.RoutePlanReasonTransferCollection {
					t.Error("public target pause still exposes executable scoped collection preference")
				}
				c.pause(t, false, 965002)
				for i := 0; i < 2; i++ {
					now := c.f.clock.Add(10)
					facts := RuntimeEnhancementTargetOutcome{Query: c.f.query, CandidateIdentity: c.f.query.Candidates[0].Identity, AttemptID: fmt.Sprintf("scoped-current-refusal-%d", i), Kind: "adapter_error", ErrorKind: "connection_refused", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now, ElapsedMS: 5, NativeChain: c.chains[c.f.query.Candidates[0].Identity]}
					result, err := c.f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: c.f.lease, current: true, facts: facts}})
					if err != nil || result.Accepted != 1 {
						t.Fatal("two current actual-shaped connection refusals not admitted", result, err)
					}
				}
				failed, failedTicket := c.prepare(t)
				if failed.OrderedCandidateIdentities[0] == c.f.query.Candidates[0].Identity || failedTicket.Health().TransferTrialPreference != nil {
					t.Fatal("stable collection prevented confirmed availability fallback")
				}
			}
			if count == 3 {
				currentScopedCollectionPausePreparedReferences(t, c, ticket, health.Trial)
			}
		})
	}
}

func currentScopedCollectionPausePreparedReferences(t *testing.T, c *currentScopedCollection, ticket *RuntimeEnhancementTargetSelectionTicket, trial *RuntimeEnhancementTransferTrial) {
	t.Helper()
	if ticket == nil || !ticket.Current() || trial == nil || !trial.Current() || ticket.Health().TransferTrialPreference == nil {
		t.Fatal("counterfactual did not retain genuine current non-consumed trial preparation")
	}
	originalDNS, originalKey := c.occurrence, c.key
	metadata, before := trial.Metadata(), cloneScopedTransferState(c.entry().transfer)
	held := c.opened(t, "normal-body-before-pause", 0, nil)
	otherTarget := originalDNS.query.Target.Identity
	otherTarget.Value = "another-download.example"
	otherDNS := c.newDNSTarget(t, originalDNS.query.DNSContextID, otherTarget)
	c.stream(t, "independent-other-target", 0, nil, 64<<10)
	_, otherTicket := c.prepare(t)
	otherKey := c.key
	otherBefore := cloneScopedTransferState(c.entry().transfer)
	if otherTicket.Health().TransferCollectionPreference == nil || !otherTicket.Current() {
		t.Fatal("independent other-target positive collection absent")
	}
	// The original occurrence remains within its immutable ten-second window;
	// selecting the retained object here neither mutates it nor renews it.
	c.occurrence, c.f.query, c.key = originalDNS, originalDNS.query, originalKey
	c.pause(t, true, 965020)
	if ticket.Current() || trial.Current() {
		t.Error("committed target pause left original non-consumed ticket/trial references current")
	}
	if flow, err := c.f.learner.AdmitEstablishedFlow(c.admission(originalDNS, "paused-old-trial-new-flow", 1, trial)); err == nil || flow != nil {
		t.Error("original issued trial pointer admitted a new connection after committed target pause")
	}
	if !held.Current() || !otherTicket.Current() || !reflect.DeepEqual(otherBefore, c.f.learner.private.cache.view.Load().entries[otherKey].transfer) {
		t.Fatal("target pause interrupted an admitted body or changed another target's opaque preparation/samples")
	}
	other, ok := c.f.learner.Read(c.f.lease, otherDNS.query, c.f.clock.Load())
	if !ok || other.TransferCollectionPreference == nil {
		t.Fatal("target pause suppressed the independently current other-target positive collection")
	}
	c.pause(t, false, 965021)
	_, resumed := c.prepare(t)
	if trial.Metadata() != metadata || !reflect.DeepEqual(before, c.entry().transfer) || !held.Current() || (resumed.Health().Trial != nil && resumed.Health().Trial.Metadata() != metadata) {
		t.Fatal("resume changed original samples/used trial identity/deadline or closed admitted body")
	}
}

func beforeTrialMetadata(entry runtimeEnhancementTargetLearningEntry) RuntimeEnhancementTransferTrialMetadata {
	if entry.trial == nil {
		return RuntimeEnhancementTransferTrialMetadata{}
	}
	return entry.trial.Metadata()
}

func currentScopedShortDNSCompleteComparison(t *testing.T) {
	for _, direct := range []bool{false, true} {
		t.Run(fmt.Sprintf("direct-baseline-%t", direct), func(t *testing.T) {
			c := newCurrentScopedCollection(t, direct)
			original := c.occurrence
			for i := 0; i < 3; i++ {
				c.stream(t, fmt.Sprintf("baseline-%d", i), 0, nil, 64<<10)
			}
			_, ticket := c.prepare(t)
			trial := ticket.Health().Trial
			if trial == nil {
				t.Fatal("three legally observed baseline streams did not issue finite trial")
			}
			metadata, originalDecision := trial.Metadata(), cloneScopedTransferState(c.entry().transfer).Decision
			c.f.clock.Store(original.query.Target.DNSValidUntilUnixMS + 1)
			c.expiredDNS(t, original)
			candidateDNS := c.newDNS(t, original.query.DNSContextID)
			c.recapture(t)
			var lastCandidate *RuntimeEnhancementTargetFlow
			for i := 0; i < 3; i++ {
				lastCandidate = c.stream(t, fmt.Sprintf("candidate-%d", i), 1, trial, 512<<10)
				ranked, current := c.prepare(t)
				health := current.Health()
				if trial.Metadata() != metadata || c.entry().transfer.Decision.ValidUntilUnixMS != originalDecision.ValidUntilUnixMS {
					t.Fatal("candidate readmission renewed original comparison or trial expiry")
				}
				if i < 2 && (health.TransferComparison != nil || health.TransferTrialPreference == nil || ranked.OrderedCandidateIdentities[0] != c.f.query.Candidates[0].Identity) {
					t.Fatal("partial trial promoted or lost original stable baseline", ranked, health)
				}
				if i == 2 && (health.TransferComparison == nil || health.TransferComparison.BaselineSamples != 3 || health.TransferComparison.CandidateSamples != 3 || ranked.OrderedCandidateIdentities[0] != c.f.query.Candidates[1].Identity || ranked.Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer || health.TransferTrialPreference != nil) {
					t.Fatal("legal independent 3+3 current DNS comparison did not promote faster permitted direction", ranked, health)
				}
				if i == 2 {
					before := cloneScopedTransferState(c.entry().transfer)
					if !current.Current() || !lastCandidate.Current() {
						t.Fatal("completed comparison did not retain current non-consumed preparation and actual admitted flow")
					}
					c.pause(t, true, 965030)
					if current.Current() || trial.Current() {
						t.Error("committed pause left the originally prepared comparison ticket/trial current")
					}
					paused, pausedTicket := c.prepare(t)
					if pausedTicket.Health().TransferComparison != nil || paused.Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer {
						t.Error("committed pause left complete comparison executable on a new current read")
					}
					if !lastCandidate.Current() {
						t.Fatal("comparison pause interrupted the existing admitted candidate body")
					}
					c.pause(t, false, 965031)
					_, resumed := c.prepare(t)
					if !reflect.DeepEqual(before, c.entry().transfer) || trial.Metadata() != metadata || resumed.Health().TransferTrialPreference != nil {
						t.Fatal("comparison pause/resume refilled spent cohort, trial preference or original TTL")
					}
				}
			}
			c.f.clock.Store(candidateDNS.query.Target.DNSValidUntilUnixMS + 10_001)
			c.expiredDNS(t, candidateDNS)
			c.newDNS(t, original.query.DNSContextID)
			c.recapture(t)
			ranked, current := c.prepare(t)
			health := current.Health()
			if health.TransferComparison == nil || ranked.OrderedCandidateIdentities[0] != c.f.query.Candidates[1].Identity || ranked.Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer || ranked.Plan.ConfidenceBPS != 0 || health.TransferTrialPreference != nil || trial.Metadata() != metadata {
				t.Fatal("independent current DNS lost original complete speed comparison or fabricated healthy dial", ranked, health)
			}
			// A separately authenticated occurrence under another DNS context
			// cannot borrow the old epoch's fully positive comparison.
			before, version := cloneScopedTransferState(c.entry().transfer), c.f.svc.stateStore().versionLocked()
			c.newDNS(t, "independent-other-DNS-context")
			isolated, isolatedTicket := c.prepare(t)
			isolatedHealth := isolatedTicket.Health()
			if isolatedHealth.TransferComparison != nil || isolatedHealth.TransferTrialPreference != nil || isolatedHealth.TransferCollectionPreference != nil || isolatedHealth.Trial != nil || isolated.OrderedCandidateIdentities[0] != c.f.query.Candidates[0].Identity || version != c.f.svc.stateStore().versionLocked() || !reflect.DeepEqual(before, c.entry().transfer) {
				t.Fatal("different current DNS context borrowed or altered the original positive cohort")
			}
		})
	}
}

func currentScopedShortDNSExpiredIncomplete(t *testing.T) {
	c := newCurrentScopedCollection(t, false)
	for i := 0; i < 3; i++ {
		c.stream(t, fmt.Sprintf("baseline-%d", i), 0, nil, 64<<10)
	}
	_, ticket := c.prepare(t)
	trial := ticket.Health().Trial
	if trial == nil {
		t.Fatal("qualified original baseline did not issue finite trial")
	}
	metadata := trial.Metadata()
	c.f.clock.Store(c.occurrence.query.Target.DNSValidUntilUnixMS + 1)
	c.newDNS(t, c.f.query.DNSContextID)
	c.recapture(t)
	c.stream(t, "only-partial-candidate", 1, trial, 512<<10)
	before, version := cloneScopedTransferState(c.entry().transfer), c.f.svc.stateStore().versionLocked()
	for _, after := range []int64{1, 1000, 10_000, 20_000} {
		c.f.clock.Store(metadata.ValidUntilUnixMS + after)
		c.newDNS(t, c.f.query.DNSContextID)
		c.recapture(t)
		ranked, current := c.prepare(t)
		health := current.Health()
		if ranked.OrderedCandidateIdentities[0] != c.f.query.Candidates[0].Identity || ranked.Plan.ReasonCode != routing.RoutePlanReasonTransferTrialEnded || ranked.Plan.ConfidenceBPS != 0 || health.TransferTrialPreference != nil || health.TransferComparison != nil || health.Trial != nil || trial.Current() {
			t.Fatal("expired incomplete trial promoted, renewed quota or fabricated health", after, ranked, health)
		}
		if version != c.f.svc.stateStore().versionLocked() || !reflect.DeepEqual(before, c.entry().transfer) || trial.Metadata() != metadata {
			t.Fatal("+1ms/+1/+10/+20 second new DNS readmission renewed original evidence")
		}
	}
	for i, paused := range []bool{true, false} {
		c.pause(t, paused, 965101+i)
		ranked, current := c.prepare(t)
		health := current.Health()
		if health.Trial != nil || health.TransferTrialPreference != nil || health.TransferComparison != nil || (ranked.Plan.ReasonCode == routing.RoutePlanReasonTransferTrialEnded) == paused {
			t.Errorf("expired-trial pause/resume failed original baseline control without new allowance: paused=%t rank=%#v", paused, ranked)
		}
		if trial.Metadata() != metadata || !reflect.DeepEqual(before, c.entry().transfer) {
			t.Fatal("pause/resume changed original samples or trial metadata")
		}
	}
	c.f.clock.Store(before.Decision.ValidUntilUnixMS + 1)
	c.newDNS(t, c.f.query.DNSContextID)
	c.recapture(t)
	ranked, current := c.prepare(t)
	health := current.Health()
	if health.TransferComparison != nil || health.TransferTrialPreference != nil || health.TransferCollectionPreference != nil || health.Trial != nil || ranked.Plan.ReasonCode == routing.RoutePlanReasonTransferCollection || ranked.Plan.ReasonCode == routing.RoutePlanReasonTransferTrialEnded {
		t.Fatal("original five-minute sample expiry kept a baseline preference or allowance")
	}
	// Existing independent controls are reused, not new DNS/socket evidence.
	t.Run("reuse-expired-DNS-passive-stops-only", TestScopedTransferDNSExpiredTrialStopsOnlyAndDoesNotRenewBaselineOrHealthyFacts)
	t.Run("reuse-source-ABA", TestScopedTransferNativeSourceABAAndGrantRevokeRetireObservationIndependently)
	t.Run("reuse-public-grant-revoke-and-replay", TestEnhancementExecutionActualJournalRevokeAndReplayCannotRevive)
	t.Run("reuse-network-reissue-isolation", TestEnhancementTargetLearningReissuePreservesDeadlineButNetworkDoesNotReuse)
	t.Run("reuse-actual-chain-retirement", TestScopedChainRetirementExactTargetDurableACKAndEstablishedBodyCustody)
}
