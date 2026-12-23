package appservice

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestScopedSelectionSetupCooldownDoesNotReopenSilentPath(t *testing.T) {
	f, w := scopedDatagramTest(t, false)
	w.facts.Kind = routing.TargetFailureQUICInitialTimeout
	w.facts.DownloadBytes, w.facts.ElapsedMS = 0, 0
	w.facts.AdapterChain = []string{"original-udp"}
	w.exchange.ReceivedBytes, w.exchange.FirstReplyElapsedMS, w.exchange.QUICInitialAttemptCount = 0, 0, 1
	timeout := &scopedQUICInitialTimeoutTestWitness{w}
	if got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{timeout}); err != nil || got.Accepted != 1 {
		t.Fatal("missing timeout", got, err)
	}
	until := datagramReceiptRead(t, f).Evidence.Records[0].Summary.CooldownUntilUnixMS
	f.clock.Store(until - 4200)
	f.freshCapture(t)
	f.query.Target.Identity.Protocol = routing.TargetUDP
	admission := &selectionTestAdmission{lease: f.lease, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: f.query}}
	admission.current.Store(true)
	for _, candidate := range f.query.Candidates {
		admission.facts.CandidateChains = append(admission.facts.CandidateChains, RuntimeEnhancementTargetSelectionCandidate{CandidateIdentity: candidate.Identity, NativeChain: scopedChainCustodyForTest(candidate.Identity, 1)})
	}
	initial, hot := f.learner.Read(f.lease, f.query, f.clock.Load())
	if !hot || initial.ValidUntilUnixMS != until {
		t.Fatal("not in cooldown", hot, initial.ValidUntilUnixMS, until)
	}
	for _, remaining := range []int64{4200, 100, 1, 0} {
		f.clock.Store(until - remaining)
		ranked, ticket, reason, err := f.learner.PrepareSelectionForSetup(t.Context(), admission, 5*time.Second)
		if err != nil || ticket == nil || !ticket.Current() {
			t.Fatalf("remaining=%d decision=%s err=%v", remaining, reason, err)
		}
		excluded := !slices.Contains(ranked.OrderedCandidateIdentities, w.facts.CandidateIdentity)
		if excluded != (remaining > 0) || ranked.Plan.ValidUntilUnixMS <= f.clock.Load()+5000 {
			t.Fatal("wrong eligibility or deadline", remaining, ranked.OrderedCandidateIdentities, ranked.Plan.ValidUntilUnixMS)
		}
		ticket.DiscardPendingSelection()
	}
}

// Issue a normal scoped grant in each direction, then capture the same
// authority again while the old dial circuit has less than one setup left.
func TestScopedSelectionSetupCooldownOnlySuppressesCurrentTCPAdmission(t *testing.T) {
	for _, row := range []uint32{0, 1} {
		t.Run([]string{"proxy", "direct"}[row], func(t *testing.T) {
			f := newDefaultScopedTransfer(t, nil, row, false)
			selection := func() selectionFixture {
				a := &selectionTestAdmission{lease: f.lease, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: f.query}}
				a.current.Store(true)
				s := selectionFixture{learner: f.learner, lease: f.lease, query: f.query, clock: f.clock, admission: a, chains: map[string]*scopedChainTestCustody{}}
				for _, c := range f.query.Candidates {
					ch := scopedChainCustodyForTest(c.Identity, 1)
					s.chains[c.Identity] = ch
					a.facts.CandidateChains = append(a.facts.CandidateChains, RuntimeEnhancementTargetSelectionCandidate{CandidateIdentity: c.Identity, NativeChain: ch})
				}
				return s
			}
			s := selection()
			s.sample(t, 0, "failed-1", "adapter_error", 3)
			s.sample(t, 0, "failed-2", "adapter_error", 3)
			s.sample(t, 1, "answered", "transport_closed", 3)
			until := f.health(t).ValidUntilUnixMS
			f.clock.Store(until - 2500)
			f.freshCapture(t)
			s = selection()
			initial := f.health(t)
			original := f.svc.stateStore().versionLocked()
			plan, ticket, reason, err := f.learner.PrepareSelectionForSetup(t.Context(), s.admission, 5*time.Second)
			if err != nil || ticket == nil || !ticket.Current() || len(plan.OrderedCandidateIdentities) != 1 || plan.OrderedCandidateIdentities[0] != f.query.Candidates[1].Identity {
				t.Fatal("cooling original cancelled the alternate", reason, err, plan.OrderedCandidateIdentities)
			}
			if !reflect.DeepEqual(initial, f.health(t)) || f.svc.stateStore().versionLocked() != original || initial.ValidUntilUnixMS != until {
				t.Fatal("an opening modified the source view or its expiry")
			}
			s.adopt(t, plan, ticket, 0)
			prior := f.learner.private.selectionStore().prior(ticket.private.key)
			if !prior.retainsPlan(until-1) || prior.retainsPlan(until) {
				t.Fatal("temporary exclusion extended hysteresis", prior)
			}
			f.clock.Store(until)
			next, issued, why, err := f.learner.PrepareSelectionForSetup(t.Context(), s.admission, 5*time.Second)
			if err != nil || issued == nil || !issued.Current() || !slices.Contains(next.OrderedCandidateIdentities, f.query.Candidates[0].Identity) {
				t.Fatal("old circuit survived its own deadline", why, err, next.OrderedCandidateIdentities)
			}
			s.admission.current.Store(false)
			if issued.Current() {
				t.Fatal("retired admission kept ticket")
			}
			issued.DiscardPendingSelection()
		})
	}
}

func TestScopedSelectionSetupCooldownPreservesBounds(t *testing.T) {
	target := routing.TargetIdentity{Protocol: routing.TargetUDP}
	for _, tc := range []struct {
		name                               string
		raw, second, through, cutoff, want int64
	}{
		{"another circuit later", 4900, 2900, 2000, 1510, 2900},
		{"another circuit crosses", 4900, 1760, 2000, 1510, 4900},
		{"another circuit still outside", 4900, 2900, 1509, 0, 1510},
		{"raw event expiring", 1750, 2900, 2000, 0, 1510},
		{"expires exactly at setup", 2000, 2900, 2000, 0, 1510},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var paths []routing.PathHealth
			evidence := routing.TargetEvidenceSnapshot{}
			for _, deadline := range []int64{1510, tc.second} {
				var record routing.TargetEvidenceRecord
				record.Key.Target = target
				record.Summary.State = routing.TargetEvidenceCooling
				record.Summary.ValidUntilUnixMS = deadline
				record.Summary.CooldownUntilUnixMS = deadline
				record.Events = []routing.TargetObservation{{ValidUntilUnixMS: tc.raw}}
				evidence.Records = append(evidence.Records, record)
				paths = append(paths, routing.PathHealth{State: routing.PathHealthUnhealthy, CircuitOpenUntilUnixMS: deadline, EvidenceCount: 1})
			}
			v := routing.PathHealthSnapshot{ValidUntilUnixMS: 1510, Paths: paths}
			if got := isolateSetupCooldown(&v, evidence, target, 1000, tc.through); got != tc.cutoff || v.ValidUntilUnixMS != tc.want {
				t.Fatal("unrelated expiry changed", got, v.ValidUntilUnixMS)
			}
			for i, p := range v.Paths {
				old := evidence.Records[i].Summary.CooldownUntilUnixMS
				frozen := tc.cutoff != 0 && old <= tc.through
				if p.State != routing.PathHealthUnhealthy || frozen != (p.CircuitOpenUntilUnixMS == 0) || frozen != (p.EvidenceCount == 0) || !frozen && p.CircuitOpenUntilUnixMS != old {
					t.Fatal("wrong eligibility", p)
				}
			}
		})
	}
}
