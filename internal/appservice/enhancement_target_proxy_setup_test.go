package appservice

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Core trusted-port logic only, not actual Native protocol/socket provenance.
type proxySetupTestWitness struct {
	*enhancementLearningTestWitness
	timing RuntimeEnhancementProxySetupTiming
	valid  bool
}

func (w *proxySetupTestWitness) ProxySetupTiming() (RuntimeEnhancementProxySetupTiming, bool) {
	return w.timing, w.valid
}

func TestScopedProxySetupPriorNeedsIndependentAvailabilityAndNeverBecomesTargetConnect(t *testing.T) {
	svc, l, lease, q, reader, clock := enhancementLearningFixture(t)
	q.OriginalCandidateIdentity = q.Candidates[0].Identity
	for candidate, ms := range []int64{160, 42} {
		for i := 0; i < 3; i++ {
			clock.Add(ms + 10)
			now := clock.Load()
			id := fmt.Sprintf("setup-%d-%d", candidate, i)
			facts := RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[candidate].Identity, AttemptID: id, Kind: "adapter_return", StartedAtUnixMS: now - ms - 5, ObservedAtUnixMS: now, ElapsedMS: ms + 5,
				NativeChain: scopedChainCustodyForTest(q.Candidates[candidate].Identity, 1)}
			w := &proxySetupTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}, valid: true,
				timing: RuntimeEnhancementProxySetupTiming{AttemptID: id, CandidateIdentity: facts.CandidateIdentity, Protocol: "socks5_connect", RequestedAddress: "same.example:443", StartedAtUnixMS: now - ms, FinishedAtUnixMS: now, Elapsed: time.Duration(ms) * time.Millisecond}}
			if r, err := l.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || r.Accepted != 1 {
				t.Fatal(r, err)
			}
		}
	}
	if h, hot := l.Read(lease, q, clock.Load()); hot || len(h.Health) != 0 {
		t.Fatal("ACK alone created target availability or ranking health", h)
	}
	for index, candidate := range q.Candidates {
		for i := 0; i < 3; i++ {
			enhancementLearningIngest(t, l, lease, q, clock, fmt.Sprintf("actual-bidi-%d-%d", index, i), candidate.Identity, "two_way", "")
		}
	}
	h, ok := l.Read(lease, q, clock.Load())
	if !ok || len(h.Health) != 2 {
		t.Fatal("independent current two-way health missing", h)
	}
	for _, row := range h.Health {
		want := uint32(160)
		if row.Identity == q.Candidates[1].Identity {
			want = 42
		}
		if row.Health.ConnectLatencyP50MS != 0 || row.Health.ConnectLatencyP95MS != 0 || row.Health.ProxySetupLatencyP50MS != want || row.Health.ProxySetupSampleCount != 3 {
			t.Fatal("proxy waiting masqueraded as target TCP connect or lost its independent prior", row)
		}
	}
	ranker, err := routing.PrepareScopedNativeRank(l.private.profile, l.private.generation, l.private.collection.Planning().Behavior, q.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	rank, err := ranker.Rank(routing.ScopedNativeRankInput{NowUnixMS: clock.Load(), ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS, Network: l.private.network,
		MatchKey: routing.RouteMatchKey{Kind: "MATCH"}, Health: h.Health, HealthObservedAtUnixMS: h.ObservedAtUnixMS, HealthValidUntilUnixMS: h.ValidUntilUnixMS})
	if err != nil || rank.OrderedCandidateIdentities[0] != q.Candidates[1].Identity {
		t.Fatal("healthy independently measured waiting prior did not affect canonical future Rank", rank, err)
	}
	oldLease, oldBinding, originalHealth := lease, lease.Binding(), h
	clock.Store(oldBinding.ValidUntilUnixMS - 1_000)
	l, lease = reissuePassiveLearningCaptureForTest(t, svc, oldBinding.ProfileID, reader, clock)
	clock.Store(oldBinding.ValidUntilUnixMS + 1_000)
	h, ok = l.Read(lease, q, clock.Load())
	if !ok || oldLease.Current() || !lease.Current() || !reflect.DeepEqual(oldBinding, oldLease.Binding()) ||
		h.ValidUntilUnixMS != originalHealth.ValidUntilUnixMS || !reflect.DeepEqual(h.Health, originalHealth.Health) {
		t.Fatal("current new cohort lost or renewed the original authenticated setup receipts", h)
	}
	// Serialized snapshots/ordinary newly authenticated bytes cannot resurrect
	// the private sidecar after restart/restore.
	inert := newRuntimeEnhancementTargetLearningStore(svc.stateStore().state.RuntimeScopedTargetCache)
	for _, e := range inert.view.Load().entries {
		if len(e.proxySetups) != 0 {
			t.Fatal("raw storage restored private setup timing")
		}
	}
	before := cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
	version := svc.stateStore().versionLocked()
	h.Health[0].Health.ProxySetupLatencyP50MS = 999
	again, _ := l.Read(lease, q, clock.Load())
	if again.Health[0].Health.ProxySetupLatencyP50MS == 999 || !reflect.DeepEqual(before, svc.stateStore().state.RuntimeScopedTargetCache) || version != svc.stateStore().versionLocked() {
		t.Fatal("read aliases or persists private prior")
	}
}

func TestScopedProxySetupTimingInvalidFacetCannotCreatePriorOrRewriteUnknownAvailability(t *testing.T) {
	for _, bad := range []string{"attempt", "candidate", "protocol", "future", "negative", "duration", "direct", "invalid-facet", "wrong-kind", "wrong-port", "wrong-host", "local-peer", "zero-network", "missing-chain", "changed-chain"} {
		t.Run(bad, func(t *testing.T) {
			_, l, lease, q, _, clock := enhancementLearningFixture(t)
			clock.Add(50)
			now := clock.Load()
			facts := RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[0].Identity, AttemptID: "invalid-setup", Kind: "adapter_return", StartedAtUnixMS: now - 45, ObservedAtUnixMS: now, ElapsedMS: 45,
				NativeChain: scopedChainCustodyForTest(q.Candidates[0].Identity, 1)}
			w := &proxySetupTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}, valid: true,
				timing: RuntimeEnhancementProxySetupTiming{AttemptID: facts.AttemptID, CandidateIdentity: facts.CandidateIdentity, Protocol: "http_connect", RequestedAddress: "same.example:443", StartedAtUnixMS: now - 42, FinishedAtUnixMS: now, Elapsed: 42 * time.Millisecond}}
			switch bad {
			case "attempt":
				w.timing.AttemptID = "other"
			case "candidate":
				w.timing.CandidateIdentity = q.Candidates[1].Identity
			case "protocol":
				w.timing.Protocol = "target_tcp"
			case "future":
				w.timing.FinishedAtUnixMS++
			case "negative":
				w.timing.StartedAtUnixMS = 0
			case "duration":
				w.timing.Elapsed = 121 * time.Second
			case "direct":
				w.facts.Query.Candidates[0].Direction = "direct"
			case "invalid-facet":
				w.valid = false
			case "wrong-kind":
				w.facts.Kind = "transport_closed"
			case "wrong-port":
				w.timing.RequestedAddress = "same.example:8443"
			case "wrong-host":
				w.timing.RequestedAddress = "foreign.example:443"
			case "local-peer":
				w.timing.RequestedAddress = "127.0.0.1:443"
			case "zero-network":
				w.timing.RequestedAddress = "0.1.2.3:443"
			case "missing-chain":
				w.facts.NativeChain = nil
			case "changed-chain":
				w.facts.NativeChain.(*scopedChainTestCustody).current.Store(false)
			}
			if _, valid := scopedProxySetupTiming(w, w.facts); valid {
				t.Fatal("invalid/private protocol facet accepted", bad)
			}
			if bad == "direct" || bad == "wrong-kind" {
				return
			} // Unit-only invalid query/kind does not claim a positive outcome.
			if r, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w}); err != nil || r.Accepted != 1 {
				t.Fatal("invalid optional observation changed normal unknown adapter behavior", r, err)
			}
			for _, entry := range l.private.cache.view.Load().entries {
				if len(entry.proxySetups) != 0 {
					t.Fatal("invalid facet minted a private prior")
				}
			}
			if _, hot := l.Read(lease, q, clock.Load()); hot {
				t.Fatal("invalid ACK facet became available target")
			}
		})
	}
}

func TestScopedProxySetupPriorIndependentSixteenBoundAndOriginalDeadline(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	clock.Add(10)
	key, ok := l.private.key(lease, q, clock.Load())
	if !ok {
		t.Fatal("actual current scope key unavailable")
	}
	e, err := l.private.newEntry(key, q, clock.Load())
	if err != nil {
		t.Fatal(err)
	}
	q.Target.DNSValidUntilUnixMS = clock.Load() + 1000
	for i := 0; i < 20; i++ {
		at := clock.Add(10)
		e = retainScopedProxySetup(e, RuntimeEnhancementProxySetupTiming{AttemptID: fmt.Sprint(i), CandidateIdentity: q.Candidates[0].Identity, Protocol: "http_connect", RequestedAddress: "same.example:443", FinishedAtUnixMS: at, Elapsed: 42 * time.Millisecond}, lease, q, at)
	}
	if len(e.proxySetups) != 16 || e.proxySetups[0].AttemptID != "4" || e.proxySetups[15].AttemptID != "19" {
		t.Fatal("private sidecar exceeded bounded per-candidate retention", len(e.proxySetups))
	}
	original := append([]runtimeScopedProxySetup(nil), e.proxySetups...)
	e = retainScopedProxySetup(e, RuntimeEnhancementProxySetupTiming{AttemptID: "19", CandidateIdentity: q.Candidates[0].Identity, Protocol: "http_connect", RequestedAddress: "same.example:443", FinishedAtUnixMS: clock.Add(10), Elapsed: 1 * time.Millisecond}, lease, q, clock.Load())
	if !reflect.DeepEqual(original, e.proxySetups) {
		t.Fatal("duplicate private attempt renewed time or changed prior")
	}
	h := RuntimeEnhancementTargetHealth{Health: []routing.ScopedNativeRankHealth{{Identity: q.Candidates[0].Identity, Health: routing.PathHealth{State: routing.PathHealthHealthy, EvidenceCount: 3}}}}
	evidence, err := runtimeEnhancementTargetEvidenceAt(e.snapshot, q.Target.DNSValidUntilUnixMS)
	if err != nil {
		t.Fatal(err)
	}
	projectScopedTimings(e, q.Target.Identity, evidence, &h, evidence.ObservedAtUnixMS)
	if h.Health[0].Health.ProxySetupLatencyP50MS != 0 {
		t.Fatal("expired DNS setup facts revived after original deadline")
	}
}
