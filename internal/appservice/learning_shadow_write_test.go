package appservice

import (
	"database/sql"
	"testing"
	"time"
)

// Exercise the production admission, validation, SQL, and bookkeeping inline.
func (p *runtimeEnhancementTargetLearner) writeOpenings(live *runtimeEnhancementTargetLearningView, before *interactionView, batch []openingUpdate) {
	p.submitOpenings(live, before, batch, false)
}

func TestOpeningShadowTimestampPrecedence(t *testing.T) {
	svc, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	db := svc.stateStore().coreState
	r := openingForTest(speedPriorHash("tied"), 1000)
	veto := &openingPrior{key: r.key, observed: r.observed}
	putOpeningForTest(t, db, r)
	before := db.interactions.Load()
	putOpeningForTest(t, db, r, &openingPrior{key: r.key, observed: r.observed - 1})
	if db.interactions.Load() != before {
		t.Fatal("stale or duplicate record cloned the published index")
	}
	for _, batch := range [][]*openingPrior{{veto}, {r, veto}, {veto, r}} {
		putOpeningForTest(t, db, batch...)
		var n int
		if err := db.history.db.QueryRow("SELECT count(*) FROM core_opening_prior").Scan(&n); err != nil || n != 0 || db.interactions.Load().openings[r.key] != nil {
			t.Fatal("same-ms veto lost", n, err)
		}
	}
}

func TestOpeningShadowStoreIsolation(t *testing.T) {
	f := newSpeedTestFixture(t, t.TempDir())
	defer f.svc.Close()
	s, p := f.svc.stateStore(), f.learner.private
	now := f.clock.Load()
	k, ok := p.key(f.lease, f.query, now)
	if !ok {
		t.Fatal("key")
	}
	live := p.cache.view.Load().successor(now)
	live.entries[k] = runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, openingRevision: &openingRevision{}}
	p.cache.view.Store(live)
	r := openingForTest(openingLookup(k, f.query, now).exact, now-100)
	r.profile, r.grant, r.target = k.Scope.ProfileID, k.Scope.RecordSHA256, speedPriorTargetHash(k.Target)
	db, before := p.core.history.db, p.core.interactions.Load()
	version := func() int64 {
		t.Helper()
		var v int64
		if err := db.QueryRow("SELECT generation FROM runtime_history_meta").Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	original := version()
	write := func() {
		row := *r
		p.writeOpenings(live, before, []openingUpdate{{key: k, row: &row}})
	}
	check := func() {
		t.Helper()
		var timeout, n int
		if err := db.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != 10000 {
			t.Fatal("connection lost its production timeout", err, timeout)
		}
		if err := db.QueryRow("SELECT count(*) FROM core_opening_prior").Scan(&n); err != nil || n != 0 ||
			p.core.interactions.Load() != before || version() != original {
			t.Fatal("dropped update changed persistent state or the published index", n, err)
		}
	}

	busy := shadowCounts.writeBusy.Load()
	s.mu.Lock()
	write()
	s.mu.Unlock()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	write()
	if err = tx.Rollback(); err != nil || shadowCounts.writeBusy.Load() != busy+2 {
		t.Fatal("waited for the foreground writer", err)
	}
	check()

	stale := shadowCounts.writeStale.Load()
	changed := live.successor(now)
	entry := changed.entries[k]
	entry.advanceOpening(k)
	changed.entries[k] = entry
	p.cache.view.Store(changed)
	write()
	p.cache.view.Store(live)
	live.barriers = []runtimeEnhancementTargetClearBarrier{{ProfileID: k.Scope.ProfileID, Target: k.Target, ClearedAtUnixMS: now}}
	write()
	live.barriers = nil
	if shadowCounts.writeStale.Load() != stale+2 {
		t.Fatal("accepted expired or cleared view")
	}
	check()

	failed := shadowCounts.writeFailed.Load()
	block, err := sql.Open("sqlite3", p.core.history.path)
	if err != nil {
		t.Fatal(err)
	}
	defer block.Close()
	if _, err = block.Exec("BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	write()
	waited := time.Since(start)
	if _, err = block.Exec("ROLLBACK"); err != nil || waited > time.Second || shadowCounts.writeFailed.Load() != failed+1 {
		t.Fatal("shadow waited for another SQLite writer or failed to notice it", waited, err)
	}
	check()
	if _, err = db.Exec("CREATE TRIGGER shadow_abort BEFORE INSERT ON core_opening_prior BEGIN SELECT RAISE(ABORT,'injected'); END"); err != nil {
		t.Fatal(err)
	}
	write()
	if _, err = db.Exec("DROP TRIGGER shadow_abort"); err != nil || shadowCounts.writeFailed.Load() != failed+2 {
		t.Fatal("failed to exercise a shadow-only abort", err)
	}
	check()
	write()
	if p.core.interactions.Load().openings[r.key] == nil || p.cache.view.Load() != live || version() != original {
		t.Fatal("shadow-only commit missing or advanced production state")
	}
}
