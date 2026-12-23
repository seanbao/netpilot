package appservice

import (
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// A sealed, clean win is useful for scheduling. A losing hedge has no
// response time. Use one real terminal ID at every qualification boundary.
func TestSiblingTLSOpeningQualification(t *testing.T) {
	f := newSiblingFixture(t, false)
	f.rank(t)
	st := f.ticket.private
	q := st.facts.Query
	start := st.issued
	peer := q.Candidates[len(q.Candidates)-1]
	hello := RuntimeEnhancementTLSHelloRace{PrimaryCandidateIdentity: q.OriginalCandidateIdentity, SecondaryCandidateIdentity: peer.Identity, WinnerCandidateIdentity: peer.Identity,
		WinnerAttemptID: "won", ObservedAtUnixMS: start + 30, UnansweredLeadMS: 10, ClientHelloToServerHelloUS: 18_000}
	e := runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, candidates: q.Candidates, paths: make([]routing.BoundPathRef, len(q.Candidates))}
	for i, c := range q.Candidates {
		e.paths[i].Name = c.Identity
	}
	e.observeSiblingOpening(f.ticket.private.key, q, st, hello, start+50)
	if e.siblingTLS != nil {
		t.Fatal("a recommendation reinforced itself")
	}
	st.siblingTiming = nil
	for _, gap := range []int64{0, 1, 4, 45} {
		bad := hello
		bad.UnansweredLeadMS = gap
		e.observeSiblingOpening(st.key, q, st, bad, start+50)
		if e.siblingTLS != nil {
			t.Fatal("unverified lead counted", gap)
		}
	}
	e.observeSiblingOpening(st.key, q, st, hello, start+50)
	if e.siblingTLS == nil || e.siblingTLS.complete || e.siblingTLS.until > q.Target.DNSValidUntilUnixMS {
		t.Fatal("handshake was not a pending observation")
	}
	r := runtimeScopedResponseStart{AttemptID: hello.WinnerAttemptID, CandidateIdentity: peer.Identity,
		StartedAtUnixMS: start + 10, ObservedAtUnixMS: start + 29, ValidUntilUnixMS: start + 50000, ElapsedMS: 19, interactionEnd: start + 42, interactionOriginal: q.OriginalCandidateIdentity, interactionFamily: q.SpeedDestination.Family}
	x := routing.TargetObservation{Key: routing.TargetEvidenceKey{Target: st.key.Target, Path: e.paths[len(e.paths)-1], Level: routing.TargetEvidenceBidirectional},
		Target: q.Target, Outcome: routing.TargetEvidenceSuccess, Source: routing.TargetEvidencePassive, RequestID: r.AttemptID, StartedAtUnixMS: r.StartedAtUnixMS, ObservedAtUnixMS: start + 35, ValidUntilUnixMS: start + 40000}
	for _, kind := range []string{"unconfirmed", "wrong request", "wrong branch", "wrong target", "active", "old", "progress only", "bulk", "slow", "missing closure", "post hello", "expired", "confirmed"} {
		t.Run(kind, func(t *testing.T) {
			row, response, event := e, r, x
			switch kind {
			case "wrong request":
				event.RequestID = "other"
			case "wrong branch":
				event.Key.Path = row.paths[0]
			case "wrong target":
				event.Target.Identity.Value = "other.customer.com"
			case "active":
				event.Source = "active"
			case "old":
				event.StartedAtUnixMS--
			case "progress only":
				event.ObservedAtUnixMS = response.ObservedAtUnixMS - 1
			case "bulk":
				response.PayloadMS = 15
			case "slow":
				response.interactionEnd = start + 300
			case "missing closure":
				response.interactionEnd = 0
			case "post hello":
				response.postHelloClosed = start + 30
			case "expired":
				event.ValidUntilUnixMS = start + 300
			}
			row.responseStarts = []runtimeScopedResponseStart{response}
			row.confirmSiblingOpening(map[routing.TargetObservation]bool{event: kind != "unconfirmed"}, start+301)
			s := row.siblingTLS
			if (s.complete && !s.veto) != (kind == "confirmed") || kind == "confirmed" && (s.until != event.ValidUntilUnixMS || s.end != response.interactionEnd) {
				t.Fatal("wrong admission", kind, s.complete, s.veto)
			}
			if e.siblingTLS.complete {
				t.Fatal("mutated predecessor")
			}
		})
	}
	failed := x
	failed.RequestID = "other"
	failed.Outcome = routing.TargetEvidenceFailure
	for i := range 128 {
		row := e
		row.responseStarts = []runtimeScopedResponseStart{r}
		events := make(map[routing.TargetObservation]bool, 2)
		if i%2 == 0 {
			events[x] = true
		}
		events[failed] = true
		events[x] = true
		row.confirmSiblingOpening(events, start+50)
		if !row.siblingTLS.veto || !row.siblingTLS.complete {
			t.Fatal("failure lost to map order", i)
		}
	}
}

func TestSiblingTLSIncompleteAndDurableVotesStaySeparate(t *testing.T) {
	f := newSiblingFixture(t, false)
	st := f.ticket.private
	q := st.facts.Query
	at := st.issued
	key := f.keys
	current := st.learner.cache.view.Load()
	for i, row := range f.v.related[key.service][:2] {
		other := st.key
		other.Target.Value = []string{"a.customer.com", "b.customer.com"}[i]
		s := &siblingTLSObservation{key: other, service: key.service, primary: q.Candidates[0].SemanticSHA256, standby: row.winner,
			start: at - 1000*int64(i+1), end: at - 1000*int64(i+1) + 50, until: at + 20000, complete: true}
		current.entries[other] = runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, siblingTLS: s}
		current.siblingTLS = append(current.siblingTLS, s)
	}
	f.v.remove(f.v.related[key.service][2].key)
	if st.siblingProposal(key, f.v, current, at, at+5000) != nil {
		t.Fatal("two live and two durable votes were added together")
	}
}
