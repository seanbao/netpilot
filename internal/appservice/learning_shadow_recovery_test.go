package appservice

import (
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestOpeningShadowRecoveryBoundaries(t *testing.T) {
	f := newSiblingFixture(t, false)
	f.rank(t)
	ticket := f.ticket.private
	q, k := ticket.facts.Query, ticket.key
	now := ticket.issued
	c := q.Candidates[len(q.Candidates)-1]
	chain, ok := scopedNativeChainCapture(scopedChainCustodyForTest(c.Identity, 1))
	if !ok {
		t.Fatal("no chain")
	}
	db := &sqliteCoreStateStore{}
	ticket.learner.core = db
	keys := openingLookup(k, q, now)
	if keys.exact == "" {
		t.Fatal("no exact lookup")
	}
	e := runtimeEnhancementTargetLearningEntry{candidates: q.Candidates, paths: make([]routing.BoundPathRef, len(q.Candidates))}
	for j, c := range q.Candidates {
		e.paths[j].Name = c.Identity
	}
	path := e.paths[len(e.paths)-1]
	view := emptyInteractionView()
	add := func(id string, at int64, kind string) []openingUpdate {
		e.advanceOpening(k)
		s := runtimeScopedResponseStart{chain: chain, AttemptID: id, CandidateIdentity: c.Identity, StartedAtUnixMS: at,
			ObservedAtUnixMS: at + 30, ValidUntilUnixMS: at + 60000, ElapsedMS: 30, interactionEnd: at + 60,
			interactionOriginal: q.OriginalCandidateIdentity, interactionFamily: q.SpeedDestination.Family}
		event := routing.TargetObservation{Key: routing.TargetEvidenceKey{Target: k.Target, Path: path, Level: routing.TargetEvidenceBidirectional},
			RequestID: id, Source: routing.TargetEvidencePassive, Outcome: routing.TargetEvidenceSuccess, Target: q.Target,
			StartedAtUnixMS: at, ObservedAtUnixMS: at + 60, ValidUntilUnixMS: at + 60000}
		switch kind {
		case "win":
			e.lastTLSHelloRace = &RuntimeEnhancementTLSHelloRace{WinnerAttemptID: id, WinnerCandidateIdentity: c.Identity,
				PrimaryCandidateIdentity: q.OriginalCandidateIdentity, SecondaryCandidateIdentity: c.Identity,
				UnansweredLeadMS: 10, PeerWaitLowerBoundMS: 40, ObservedAtUnixMS: at + 30}
		case "large":
			s.interactionEnd, s.InitialDataMS = 0, 1250
		case "failure":
			event.Outcome = routing.TargetEvidenceFailure
		}
		e.responseStarts = []runtimeScopedResponseStart{s}
		return db.stageOpeningEvidence(t.Context(), k, q, e, map[routing.TargetObservation]bool{event: true}, view,
			e.openingRevision.seed.Swap(nil), keys, at+60, nil)
	}
	first := add("r", now, "win")
	if len(first) != 1 || first[0].seed == nil {
		t.Fatal("first proven race missing")
	}
	seed := first[0].seed
	if row := add("second", now+100, "serial"); len(row) != 0 {
		t.Fatal("unresolved first attempt treated as a known failure")
	}
	seed.finish(false)
	if seed.lookup(keys.exact, now+60+responseComparisonTTLMS) != nil || seed.lookup(keys.exact, now+59) != nil ||
		seed.lookup(speedPriorHash("unrelated"), now+100) != nil {
		t.Fatal("recovery escaped its original identity or lifetime")
	}
	if rows := add("large", now+200, "large"); len(rows) != 0 || e.openingRevision.seed.Load() != seed {
		t.Fatal("neutral receipt consumed recovery")
	}
	retry := add("third", now+2000, "serial")
	if len(retry) != 1 || retry[0].row.races != 1 || retry[0].row.deliveries != 2 ||
		retry[0].row.expires != first[0].row.expires || retry[0].row.lastRace != now+30 {
		t.Fatal("wrong recovered evidence")
	}
	veto := add("loss", now+2500, "failure")
	if len(veto) != 1 || veto[0].row.winner != "" || seed.status.Load() != recoveryDone || e.openingRevision.seed.Load() != nil {
		t.Fatal("veto retained recovery")
	}
	if rows := add("fourth", now+2600, "serial"); len(rows) != 0 {
		t.Fatal("serial receipt revived a withdrawn race")
	}
	// A previously started transaction can still finish after the veto.
	// The in-memory cut must prevent prediction until it can be deleted.
	view.addOpening(first[0].row)
	if view.predictOpening(ticket, now+2700).id != "" {
		t.Fatal("late durable publication bypassed withdrawal")
	}
	rows := add("fifth", now+2800, "serial")
	if len(rows) != 1 || rows[0].row.winner != "" {
		t.Fatal("unwritten withdrawal not retried")
	}
	next := add("new", now+3000, "win")
	if len(next) != 1 || next[0].row.first != now+3000 || next[0].row.deliveries != 1 {
		t.Fatal("fresher race did not start from clean evidence")
	}
}

func TestOpeningShadowStaleAndBusyReceipts(t *testing.T) {
	f := newSpeedTestFixture(t, t.TempDir())
	defer f.svc.Close()
	p := f.learner.private
	now := f.clock.Load()
	k, ok := p.key(f.lease, f.query, now)
	if !ok {
		t.Fatal("missing key")
	}
	v := p.cache.view.Load().successor(now)
	e := runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, openingRevision: &openingRevision{}}
	v.entries[k] = e
	p.cache.view.Store(v)
	pre := p.core.interactions.Load()
	r := openingForTest(openingLookup(k, f.query, now).exact, now-100)
	r.profile, r.grant, r.target = k.Scope.ProfileID, k.Scope.RecordSHA256, speedPriorTargetHash(k.Target)
	p.writeOpenings(v, pre, []openingUpdate{{key: k, row: r}})
	base := p.core.interactions.Load()
	if base.openings[r.key] == nil {
		t.Fatal("no baseline")
	}
	drop := []openingUpdate{{key: k, row: &openingPrior{key: r.key, observed: now}}}
	startVeto := shadowCounts.writeVetoDropped.Load()
	startChanged := shadowCounts.writeBaseChanged.Load()
	p.writeOpenings(v, pre, drop)
	if shadowCounts.writeBaseChanged.Load() != startChanged+1 {
		t.Fatal("stale row accepted")
	}
	newView := v.successor(now)
	e.advanceOpening(k)
	newView.entries[k] = e
	p.cache.view.Store(newView)
	p.writeOpenings(v, base, drop)
	if shadowCounts.writeVetoDropped.Load() != startVeto+2 || p.core.interactions.Load().openings[r.key] == nil {
		t.Fatal("same-ms target replacement accepted an old withdrawal")
	}
	for _, result := range []openingResult{openingIneligible, openingBaseChanged, openingNoop} {
		seed := &openingRecovery{rows: [2]*openingPrior{r}}
		shadowCounts.writeAttempts.Add(1)
		result.finish(time.Now(), []openingUpdate{{key: k, row: r, seed: seed}})
		if seed.lookup(r.key, now) != nil {
			t.Fatal("invalid evidence retained after", result)
		}
	}
}
