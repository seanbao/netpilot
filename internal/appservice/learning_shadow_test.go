package appservice

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func openingForTest(key string, at int64) *openingPrior {
	return &openingPrior{key: key, profile: "p", grant: speedPriorHash("grant"), target: speedPriorHash("target"), winner: speedPriorHash("winner"),
		first: at, observed: at + 100, lastRace: at + 50, expires: at + interactionLifetimeMS, races: 1, deliveries: 1, firstByte: 30, completion: 55, headStart: 10, peerFloor: 40}
}

func putOpeningForTest(t *testing.T, db *sqliteCoreStateStore, items ...*openingPrior) {
	t.Helper()
	tx, err := db.history.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	changes := interactionChanges{before: db.interactions.Load()}
	if err = changes.applyOpenings(tx, items); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if changes.next != nil {
		db.publishInteractions(changes)
	}
}

func TestOpeningShadowV9MigrationAndMalformedLayout(t *testing.T) {
	for _, broken := range []bool{false, true} {
		dir := t.TempDir()
		svc, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		f := newSelectionFixtureWithStore(t, svc.stateStore())
		profile := f.lease.Binding().ProfileID
		if err = svc.Close(); err != nil {
			t.Fatal(err)
		}
		db, err := sql.Open("sqlite3", filepath.Join(dir, runtimeHistoryDatabaseName))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err = db.Exec("DROP TABLE core_opening_prior; PRAGMA user_version=9"); err != nil {
			t.Fatal(err)
		}
		if broken {
			if _, err = db.Exec("CREATE TABLE core_opening_prior (id INTEGER)"); err != nil {
				t.Fatal(err)
			}
		}
		svc, err = Open(dir)
		if broken {
			if err == nil {
				svc.Close()
				t.Fatal("invalid predecessor accepted")
			}
			assertSQLiteSchemaVersionForTest(t, db, 9)
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		defer svc.Close()
		assertSQLiteSchemaVersionForTest(t, db, 10)
		g, err := svc.ReadEnhancementGrants(t.Context(), profile)
		if err != nil || len(g.Slots) != 1 || len(svc.stateStore().coreState.interactions.Load().openings) != 0 {
			t.Fatal("changed permissions or invented data", err)
		}
	}
}

func TestOpeningShadowLifecycle(t *testing.T) {
	svc, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	db := svc.stateStore().coreState
	old := openingForTest(speedPriorHash(0), 10000)
	putOpeningForTest(t, db, old)
	prior := db.interactions.Load()
	if len(prior.openings) != 1 || len(prior.exact) != 0 || prior.has(old.profile) || prior.latest != 0 || prior.openingLatest != old.observed {
		t.Fatal("weak record reached rankable history")
	}
	tx, err := db.history.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := loadInteractionView(tx)
	if err != nil || loaded.openings[old.key] == nil || *loaded.openings[old.key] != *old {
		t.Fatal("reload", err)
	}
	clear := interactionChanges{before: prior}
	if err := clear.forgetOpenings(tx, "profile_id = ?", old.profile); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(); err != nil || len(prior.openings) != 1 || len(clear.next.openings) != 0 {
		t.Fatal("rollback leaked", err)
	}
	if len(prior.through(old.observed-1).openings) != 0 {
		t.Fatal("future observation survived rollback")
	}
	var batch []*openingPrior
	for i := 1; i <= openingProfileLimit; i++ {
		batch = append(batch, openingForTest(speedPriorHash(i), 10000+int64(i)))
	}
	putOpeningForTest(t, db, batch...)
	after := db.interactions.Load()
	if len(after.openings) != openingProfileLimit || after.openings[old.key] != nil || prior.openings[old.key] == nil {
		t.Fatal("age eviction mutated old snapshot")
	}
	fresh := openingForTest(old.key, batch[len(batch)-1].expires+1)
	putOpeningForTest(t, db, fresh)
	if len(db.interactions.Load().openings) != 1 {
		t.Fatal("expired rows retained")
	}
	putOpeningForTest(t, db, &openingPrior{key: fresh.key, observed: fresh.observed - 1})
	if len(db.interactions.Load().openings) != 1 {
		t.Fatal("stale withdrawal")
	}
	putOpeningForTest(t, db, &openingPrior{key: fresh.key, observed: fresh.observed + 1})
	if len(db.interactions.Load().openings) != 0 {
		t.Fatal("failed to withdraw")
	}
}

func TestOpeningShadowContextIsolation(t *testing.T) {
	f := newSpeedTestFixture(t, t.TempDir())
	defer f.svc.Close()
	q, now := f.query, f.clock.Load()
	k, ok := f.learner.private.key(f.lease, q, now)
	if !ok {
		t.Fatal("key")
	}
	n := k.Scope.Network
	previous := currentLearningEnvironment.Load()
	defer currentLearningEnvironment.Store(previous)
	environment := speedPriorHash("untrusted similarity")
	send := func(network routing.NetworkContext) {
		ObserveLearningEnvironment(int64(network.AndroidNetworkGeneration), int64(network.Generation), network.StableUnderlaySHA256, environment)
	}
	send(n)
	base := openingLookup(k, q, now)
	if base.exact == "" || base.similar == "" || base.exact == base.similar {
		t.Fatal("keys not isolated")
	}
	k.Scope.Network.Generation++
	k.Scope.Network.StableUnderlaySHA256 = ""
	if got := openingLookup(k, q, now); got != (openingKeys{}) {
		t.Fatal("stale environment", got)
	}
	send(k.Scope.Network)
	if got := openingLookup(k, q, now); got.exact != "" || got.similar != base.similar {
		t.Fatal("missing proof incorrectly bound", got)
	}
	if _, ok := f.learner.private.interactionLookup(k, q, now, false); ok {
		t.Fatal("similar environment created a decision key")
	}
	for _, test := range []string{"revoke", "target", "dns", "candidate", "port", "metered", "protocol", "family", "rule"} {
		t.Run(test, func(t *testing.T) {
			a, b := k, q
			switch test {
			case "revoke":
				a.Scope.SlotEpoch++
			case "target":
				a.Target.Value = "other.example.org"
				b.Target.Identity = a.Target
			case "dns":
				b.Target.DNSValidUntilUnixMS = now
			case "candidate":
				b.Candidates = slices.Clone(q.Candidates)
				b.Candidates[1].SemanticSHA256 = speedPriorHash(512)
			case "port":
				a.Target.Port++
				b.Target.Identity = a.Target
			case "metered":
				a.Scope.Network.Metered = !n.Metered
			case "protocol":
				a.Target.Protocol = routing.TargetUDP
				b.Target.Identity = a.Target
			case "family":
				b.SpeedDestination.Family = "ipv6"
			case "rule":
				a.RuleFingerprint = speedPriorHash("changed")
			}
			if got := openingLookup(a, b, now); got.exact != "" || got.similar == base.similar {
				t.Fatal("escaped scope")
			}
		})
	}
}

func TestOpeningShadowDecayAndEvidence(t *testing.T) {
	initial := openingWeight(0, 1, 1, 30, 60, 10)
	if initial <= 0 || openingWeight(6*3600000, 1, 1, 30, 60, 10) != initial/2 ||
		openingWeight(0, 1, 1, 450, 500, 10) >= initial || openingWeight(0, 1, 3, 30, 60, 10) <= initial ||
		openingWeight(0, 3, 3, 30, 60, 10) <= openingWeight(0, 1, 3, 30, 60, 10) ||
		openingWeight(0, 0, 9, 30, 60, 10) != 0 || openingWeight(-1, 1, 1, 30, 60, 10) != 0 {
		t.Fatal("invalid evidence weighting")
	}
}

// A negative callback may predate the win at dial time and arrive afterwards.
// An earlier or later position in the same asynchronous batch must not matter.
func TestOpeningShadowSameBatchVeto(t *testing.T) {
	f := newSiblingFixture(t, false)
	f.rank(t)
	ticket := f.ticket.private
	q, k := ticket.facts.Query, ticket.key
	start := ticket.issued
	i := len(q.Candidates) - 1
	c := q.Candidates[i]
	chain, ok := scopedNativeChainCapture(scopedChainCustodyForTest(c.Identity, 1))
	if !ok {
		t.Fatal("chain")
	}
	e := runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, candidates: q.Candidates, paths: make([]routing.BoundPathRef, len(q.Candidates))}
	for j, c := range q.Candidates {
		e.paths[j].Name = c.Identity
	}
	e.lastTLSHelloRace = &RuntimeEnhancementTLSHelloRace{WinnerAttemptID: "win", WinnerCandidateIdentity: c.Identity, PrimaryCandidateIdentity: q.OriginalCandidateIdentity, SecondaryCandidateIdentity: c.Identity,
		UnansweredLeadMS: 10, PeerWaitLowerBoundMS: 40, ObservedAtUnixMS: start + 42, ClientHelloToServerHelloUS: 20000}
	e.responseStarts = []runtimeScopedResponseStart{{chain: chain, AttemptID: "win", CandidateIdentity: c.Identity, StartedAtUnixMS: start + 10, ObservedAtUnixMS: start + 40, ValidUntilUnixMS: start + 60000, ElapsedMS: 30, interactionEnd: start + 50, interactionOriginal: q.OriginalCandidateIdentity, interactionFamily: q.SpeedDestination.Family}}
	success := routing.TargetObservation{Key: routing.TargetEvidenceKey{Target: k.Target, Path: e.paths[i], Level: routing.TargetEvidenceBidirectional}, RequestID: "win", Source: routing.TargetEvidencePassive, Outcome: routing.TargetEvidenceSuccess,
		Target: q.Target, StartedAtUnixMS: start + 10, ObservedAtUnixMS: start + 48, ValidUntilUnixMS: start + 60000}
	events := map[routing.TargetObservation]bool{success: true}
	key := speedPriorHash("label")
	revise := func(r *openingPrior) *openingPrior { return r.revise(&e, events, k, q, key, start+250, t.Context()) }
	first := revise(nil)
	if first == nil || first.races != 1 || first.deliveries != 1 || first.winner != c.SemanticSHA256 {
		t.Fatal("fresh race unavailable", first)
	}
	if revise(first) != nil {
		t.Fatal("one receipt counted twice")
	}
	failure := success
	failure.RequestID = "other"
	failure.StartedAtUnixMS = start
	failure.ObservedAtUnixMS = start + 80
	failure.Outcome = routing.TargetEvidenceFailure
	events[failure] = true
	if revise(nil) != nil {
		t.Fatal("failure did not veto the first win")
	}
	if r := revise(first); r == nil || r.winner != "" || r.observed != failure.ObservedAtUnixMS {
		t.Fatal("late failure did not retract confidence")
	}
	delete(events, failure)
	e.lastTLSHelloRace.PeerWaitLowerBoundMS = 0
	if revise(nil) != nil {
		t.Fatal("missing bound supplied a preference")
	}
}
