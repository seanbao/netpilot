package appservice

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

type transportTestWitness struct {
	*responseStartTestWitness
	sensor  RuntimeTransportObservation
	explode bool
}

func (w *transportTestWitness) TargetTransportObservation() (RuntimeTransportObservation, bool) {
	if w.explode {
		panic("test adapter")
	}
	return w.sensor, true
}

func TestTransportReceiptBindingAndCommit(t *testing.T) {
	svc, learner, lease, q, _, clock := enhancementLearningFixture(t)
	defer svc.Close()
	id := q.Candidates[0].Identity
	flow := scopedChainOpenedForTest(t, learner, lease, q, clock, "link-once", id, nil, scopedChainCustodyForTest(id, 1))
	f := responseStartFirstFacts(flow, 50*time.Millisecond)
	f.UploadBytes, f.DownloadBytes = 100, 25
	clock.Store(f.ObservedAtUnixMS)
	s := RuntimeTransportObservation{AttemptID: f.AttemptID, CandidateIdentity: id, Kind: "tcp", Family: 4, AtUnixMS: f.ObservedAtUnixMS, RTT: 15 * time.Millisecond, Minimum: 10 * time.Millisecond, Window: 10, Sent: 36, Retransmitted: 1}
	w := &transportTestWitness{responseStartTestWitness: &responseStartTestWitness{
		enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: f},
		valid:                          true, timing: RuntimeEnhancementResponseStartTiming{AttemptID: f.AttemptID, CandidateIdentity: id, StartedAtUnixMS: flow.private.facts.ObservedAtUnixMS, FinishedAtUnixMS: f.ObservedAtUnixMS, Elapsed: 50 * time.Millisecond},
	}, sensor: s}
	if _, err := json.Marshal(s); err == nil {
		t.Fatal("telemetry escaped through JSON")
	}
	if err := json.Unmarshal([]byte("{}"), &s); err == nil {
		t.Fatal("accepted serialized evidence")
	}
	for _, mutate := range []func(*RuntimeTransportObservation){
		func(x *RuntimeTransportObservation) { x.AttemptID = "foreign" },
		func(x *RuntimeTransportObservation) { x.CandidateIdentity = "other" },
		func(x *RuntimeTransportObservation) { x.AtUnixMS++ },
		func(x *RuntimeTransportObservation) { x.AtUnixMS = f.StartedAtUnixMS - 1 },
		func(x *RuntimeTransportObservation) { x.Lost = 2 },
		func(x *RuntimeTransportObservation) { x.RTT = 0 },
		func(x *RuntimeTransportObservation) { x.Kind = "quic" },
		func(x *RuntimeTransportObservation) { x.Concurrent = true },
		func(x *RuntimeTransportObservation) { x.Family = 1 },
		func(x *RuntimeTransportObservation) { x.Suppressed = true },
		func(x *RuntimeTransportObservation) { x.Terminal = "peer_stop_eof" },
	} {
		w.sensor = s
		mutate(&w.sensor)
		if v := transportReceipt(w, f); v.AtUnixMS != 0 {
			t.Fatal("accepted unsupported evidence", v)
		}
	}
	w.sensor = s
	w.explode = true
	if v := transportReceipt(w, f); v.AtUnixMS != 0 {
		t.Fatal("adapter panic minted evidence")
	}
	w.explode = false
	b := []RuntimeEnhancementTargetOutcomeWitness{w}
	before := transportTotals.tcp.Load()
	w.current = false
	_, _ = learner.Ingest(t.Context(), b)
	if transportTotals.tcp.Load() != before {
		t.Fatal("stale sample counted")
	}
	w.current = true
	if r, err := learner.Ingest(t.Context(), b); err != nil || r.Accepted != 1 {
		t.Fatal("expected authenticated body", r, err)
	}
	_, _ = learner.Ingest(t.Context(), b)
	if transportTotals.tcp.Load() != before+1 {
		t.Fatal("replay or missing sample", transportTotals.tcp.Load()-before)
	}
}

func TestTransportPeerStopShortOnly(t *testing.T) {
	f := RuntimeEnhancementTargetOutcome{Kind: "transport_closed", CloseFailed: true, UploadBytes: 50, DownloadBytes: 577,
		Windows: []RuntimeEnhancementTransferWindow{{Terminal: true, UploadEndBytes: 50, DownloadEndBytes: 577}}}
	for _, reason := range []string{"peer_stop_late_write", "peer_stop_io", "peer_stop_unconfirmed", "peer_reset", "other_error", "io_error", "closed", "peer_stop_eof", ""} {
		s := RuntimeTransportObservation{Terminal: reason}
		if s.interactionAllowed(f) != (reason == "peer_stop_eof") {
			t.Fatal(reason)
		}
		for _, kind := range []string{"badCounter", "alert", "bulk", "progress"} {
			other := f
			switch kind {
			case "badCounter":
				other.UploadBytes++
			case "alert":
				other.TLSReplyExcluded = true
			case "bulk":
				other.ClosedBulkProgress = true
			case "progress":
				other.Kind = "transport_progress"
			}
			if s.interactionAllowed(other) {
				t.Fatal("unearned recovery", reason, kind)
			}
		}
	}
	if !f.CloseFailed || responseMeasurementAllowed(f) {
		t.Fatal("lost raw close error")
	}
}

const testTransportNow = 500_000

func experimentTransport() (*runtimeEnhancementTargetLearningView, *runtimeScopedSelectionTicket) {
	q := RuntimeEnhancementTargetQuery{OriginalCandidateIdentity: "direct"}
	k := runtimeEnhancementLearningKey{DNSContextID: "dns", RuleFingerprint: "rule", Target: routing.TargetIdentity{Value: "new.test", Port: 443, Protocol: routing.TargetTCP}}
	k.Scope.ProfileID = "p"
	k.Scope.Network.IPv4Available = true
	q.Target.Identity = k.Target
	st := &runtimeScopedSelectionTicket{key: k, captures: map[string]runtimeScopedNativeChainCapture{}}
	for _, id := range []string{"one", "two", "three"} {
		q.Candidates = append(q.Candidates, routing.ScopedNativeRankCandidate{Identity: id, Direction: "proxy", SemanticSHA256: speedPriorHash(id)})
		st.captures[id] = runtimeScopedNativeChainCapture{metadata: RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{id}}}
	}
	q.Candidates = append(q.Candidates, routing.ScopedNativeRankCandidate{Identity: "direct", Direction: "direct"})
	st.facts.Query = q
	v := &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{}, transport: &transportHistory{}}
	return v, st
}

func addTransportSite(v *runtimeEnhancementTargetLearningView, st *runtimeScopedSelectionTicket, i, path int, wait time.Duration, review transportVerdict) *transportRecord {
	h := v.transport
	candidate := st.facts.Query.Candidates[path]
	target := fmt.Sprintf("site-%d-%d.test", i, path)
	at := testTransportNow - int64(i)*1000
	r := &transportRecord{sensor: RuntimeTransportObservation{AtUnixMS: at, Kind: "tcp", Family: 4, RTT: wait, Terminal: "closed"},
		target: target, path: candidate, scope: trialScopeFor(st.key, st.facts.Query), chain: st.captures[candidate.Identity].metadata,
		start: at - 600, end: at, until: at + transportLifetimeMS, review: review}
	h.add(r)
	v.entries[r.key()] = runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, candidates: st.facts.Query.Candidates}
	return r
}

func TestTransportForecastBoundaries(t *testing.T) {
	for _, kind := range []string{"ok", "unconfirmed", "same_target", "overlap", "family", "reuse", "authority", "dns", "port", "other_chain", "eviction", "withdraw", "future", "expiry", "network", "clock", "contrary", "failed", "corrected", "unknown", "own", "retracted"} {
		t.Run(kind, func(t *testing.T) {
			v, st := experimentTransport()
			a := addTransportSite(v, st, 1, 0, 40*time.Millisecond, reviewRaceHit)
			b := addTransportSite(v, st, 2, 0, 50*time.Millisecond, reviewRaceHit)
			c := addTransportSite(v, st, 3, 0, 48*time.Millisecond, reviewRaceHit)
			now := int64(testTransportNow)
			switch kind {
			case "unconfirmed":
				c.review = reviewNone
			case "same_target":
				b.target = a.target
			case "overlap":
				a.start = b.end
			case "family":
				a.sensor.Family = 6
			case "reuse":
				b.sensor.Reused = true
			case "authority":
				st.key.Scope.RecordSHA256 = "new"
			case "dns":
				st.key.Scope.Network.DNSEpoch++
			case "port":
				st.key.Target.Port = 8443
			case "other_chain":
				a.chain.AdapterChain = []string{"new"}
			case "eviction":
				delete(v.entries, b.key())
			case "withdraw":
				v.barriers = []runtimeEnhancementTargetClearBarrier{{ProfileID: st.key.Scope.ProfileID, Target: b.key().Target, ClearedAtUnixMS: b.end}}
			case "future":
				v.observedAt = now + 1
			case "expiry":
				now += 21_000
			case "network":
				st.key.Scope.Network.Generation++
			case "clock":
				a.end = now + 1
			case "contrary":
				a.sensor.RTT = time.Second
			case "failed":
				a.sensor.Terminal = "peer_reset"
			case "corrected":
				b.sensor.Correction = true
			case "unknown":
				b.sensor.AtUnixMS = 0
			case "own":
				st.key.Target.Value = b.target
			case "retracted":
				a.review = reviewMiss
			}
			st.forecastTransport(v, now)
			p := st.transport.find("one")
			if (p.cost == challengerPrompt) != (kind == "ok" || kind == "unconfirmed") || p.confirmed != (kind == "ok") || p.raced != (kind == "ok") {
				t.Fatal(kind, p)
			}
		})
	}
}

func TestTransportCommonPressureAndTieOrder(t *testing.T) {
	v, st := experimentTransport()
	for i := 1; i <= 3; i++ {
		addTransportSite(v, st, i, 0, 800*time.Millisecond, reviewHit)
		addTransportSite(v, st, i, 1, 25*time.Millisecond, reviewHit)
	}
	for i := 0; !st.transportPilot() && i < 128; i++ {
		st.key.Target.Value = fmt.Sprintf("fresh%d.test", i)
	}
	st.forecastTransport(v, testTransportNow)
	e := runtimeEnhancementTargetLearningEntry{candidates: st.facts.Query.Candidates}
	order := func() []string { return st.orderChallengers(v, &e, []string{"one", "two", "three"}, testTransportNow) }
	if got := order(); !slices.Equal(got, []string{"two", "one", "three"}) {
		t.Fatal("eligible tie", got)
	}
	e.tlsComparedAt[0] = testTransportNow - 1
	if got := order(); got[0] != "one" {
		t.Fatal("displaced target evidence")
	}
	e.tlsComparedAt[0] = 0
	st.transport.nodes[0].confirmed = false
	if got := order(); got[0] != "one" {
		t.Fatal("unreviewed score influenced routing")
	}
	for i := 1; i <= 3; i++ {
		addTransportSite(v, st, i, 1, 700*time.Millisecond, reviewHit)
		addTransportSite(v, st, i, 2, 500*time.Millisecond, reviewHit)
	}
	// At equal timestamps a later commit alone cannot displace an earlier
	// sample. Insert a newer independent observation on the second member.
	last := addTransportSite(v, st, 0, 1, 600*time.Millisecond, reviewHit)
	last.end--
	last.sensor.AtUnixMS--
	st.forecastTransport(v, testTransportNow)
	if !st.transport.common || len(st.transport.nodes) != 0 || order()[0] != "one" {
		t.Fatal("network-wide pressure gave a node score", st.transport)
	}
}

func TestTransportPressureUnits(t *testing.T) {
	for _, x := range []struct {
		s    RuntimeTransportObservation
		cost challengerCost
	}{
		{RuntimeTransportObservation{Kind: "tcp", Sent: 100, Retransmitted: 1}, challengerUnknown},
		{RuntimeTransportObservation{Kind: "tcp", Sent: 100, Retransmitted: 3}, challengerLate},
		{RuntimeTransportObservation{Kind: "quic", Sent: 100, Lost: 3}, challengerLate},
		{RuntimeTransportObservation{Kind: "quic", Sent: 100, Lost: 3, Correction: true}, challengerUnknown},
		{RuntimeTransportObservation{Kind: "tcp", Sent: 30, Congested: true}, challengerLate},
		{RuntimeTransportObservation{Kind: "tcp", Sent: 6}, challengerPrompt},
	} {
		x.s.AtUnixMS = 1
		x.s.RTT = 25 * time.Millisecond
		if got := x.s.cost(); got != x.cost {
			t.Fatal(x.s, got, x.cost)
		}
	}
}

func TestTransportHistoryCapacityAndDelayedBatch(t *testing.T) {
	var h transportHistory
	// Every position is unique but ends arrive in a different order.
	for i := 0; i < 257; i++ {
		end := int64((i*49)%257 + 1)
		h.add(&transportRecord{end: end, until: end + transportLifetimeMS})
	}
	if h.count != len(h.samples) {
		t.Fatal(h.count)
	}
	for i, r := range h.samples {
		if r.end != 257-int64(i) {
			t.Fatalf("row %d ends at %d", i, r.end)
		}
	}
	old := h
	h.add(&transportRecord{end: 1})
	if h != old {
		t.Fatal("late callback displaced recent evidence")
	}
	previous := &runtimeEnhancementTargetLearningView{transport: &h}
	current := &runtimeEnhancementTargetLearningView{}
	current.indexTransport(previous, nil, 200+transportLifetimeMS)
	if current.transport == &h || current.transport.count != 57 || h != old {
		t.Fatal("expired intervals survived or old view was mutated")
	}
	previous.observedAt = 100
	current.indexTransport(previous, nil, 99)
	if current.transport != nil {
		t.Fatal("clock rollback retained history")
	}
}

func TestTransportRecheckBothMembers(t *testing.T) {
	for _, mode := range []string{"valid", "expired", "no data", "retire promoted", "retire displaced", "miss", "direction", "mode", "withdrawn"} {
		t.Run(mode, func(t *testing.T) {
			v, st := experimentTransport()
			var quick, late *transportRecord
			for i := 3; i > 0; i-- {
				quick = addTransportSite(v, st, i, 1, 25*time.Millisecond, reviewHit)
				late = addTransportSite(v, st, i, 0, 500*time.Millisecond, reviewHit)
			}
			now := int64(testTransportNow)
			st.forecastTransport(v, now)
			st.transport.promoted, st.transport.displaced = "two", "one"
			st.ranked.OrderedCandidateIdentities = []string{"direct", "two", "one"}
			switch mode {
			case "expired":
				now += 19_000
			case "no data":
				v = nil
			case "retire promoted":
				delete(v.entries, quick.key())
			case "retire displaced":
				delete(v.entries, late.key())
			case "miss":
				quick.review = reviewMiss
			case "direction":
				quick.path.Direction = "direct"
			case "mode":
				quick.sensor.Shared = true
			case "withdrawn":
				late.veto = "one"
			}
			if st.transportOrderCurrent(v, now) != (mode == "valid") {
				t.Fatal("stale order", mode)
			}
			st.ranked.OrderedCandidateIdentities = []string{"direct", "one", "two"}
			if !st.transportOrderCurrent(v, now) {
				t.Fatal("inactive hint invalidated normal order")
			}
		})
	}
}

func BenchmarkTransportColdEightPaths(b *testing.B) {
	v, st := experimentTransport()
	for i := 0; i < 128; i++ {
		addTransportSite(v, st, i/3+1, i%3, 30*time.Millisecond, reviewHit)
	}
	for i := 0; i < 4; i++ {
		c := routing.ScopedNativeRankCandidate{Direction: "proxy", Identity: fmt.Sprint(i)}
		st.facts.Query.Candidates = append(st.facts.Query.Candidates, c)
		st.captures[c.Identity] = runtimeScopedNativeChainCapture{metadata: RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{c.Identity}}}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st.forecastTransport(v, testTransportNow)
	}
}
