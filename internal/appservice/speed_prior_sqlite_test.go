package appservice

import (
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func speedPriorTestClock(ms int64) func() time.Time {
	return func() time.Time { return time.UnixMilli(ms) }
}

func (s *sqliteCoreStateStore) speedPriorsAt(now int64) *speedPriorView {
	view, _, _ := s.observeSpeedPriorClock(speedPriorTestClock(now))
	return view
}

func sqlitePriorTestRow(profile string, number int, at int64) speedPriorRow {
	hash := speedPriorHash("test")
	lookup := speedPriorLookup{speedPriorScope{profile, "s1:1234567890abcdef1234567890abcdef", hash, hash, routing.TargetTCP}, routing.SpeedPriorTarget, hash}
	return speedPriorRow{speedPriorKey: speedPriorKey{lookup, hash, hash, hash, fmt.Sprintf("sha256:%064x", number)}, lower: 100, upper: 150, samples: 3, observed: at, used: at, expires: at + speedPriorLifetimeMS}
}

func TestSQLiteSpeedPriorCoalescesTouchesAndFlushesOnClose(t *testing.T) {
	directory := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		service, err := Open(directory)
		if err != nil {
			t.Fatal(err)
		}
		defer service.Close()
		core := service.stateStore().coreState
		row := sqlitePriorTestRow("profile", 1, 1000)
		if err := core.writeSpeedPriors([]speedPriorRow{row}, speedPriorTestClock(1000), nil); err != nil {
			t.Fatal(err)
		}
		checkUsed := func(want int64) {
			t.Helper()
			var got int64
			if err := core.history.db.QueryRow("SELECT last_used_ms FROM core_speed_prior").Scan(&got); err != nil || got != want {
				t.Fatalf("persisted use time = %d, want %d, error %v", got, want, err)
			}
		}
		keys := []speedPriorKey{row.speedPriorKey}
		core.usedSpeedPriors(core.priors.view.Load(), keys, 1010)
		time.Sleep(14 * time.Second)
		synctest.Wait()
		checkUsed(1000)
		core.usedSpeedPriors(core.priors.view.Load(), keys, 1020)
		core.usedSpeedPriors(core.priors.view.Load(), keys, 1015)
		time.Sleep(time.Second)
		synctest.Wait()
		checkUsed(1020)

		core.usedSpeedPriors(core.priors.view.Load(), keys, 1030)
		if err := core.flushSpeedPriorUse(); err != nil {
			t.Fatal(err)
		}
		checkUsed(1030)
		core.usedSpeedPriors(core.priors.view.Load(), keys, 1040)
		core.usedSpeedPriors(core.priors.view.Load(), keys, 1035)
		checkUsed(1030)
		if err := service.Close(); err != nil {
			t.Fatal(err)
		}
	})
	reopened, err := Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var used int64
	if err := reopened.stateStore().coreState.history.db.QueryRow("SELECT last_used_ms FROM core_speed_prior").Scan(&used); err != nil || used != 1040 {
		t.Fatalf("use time after close and reopen = %d, want 1040, error %v", used, err)
	}
}

func TestSQLiteSpeedPriorAtomicReplayTTLAndUse(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = newServiceWithStore(store).Close() })
	core := store.coreState
	now := int64(2000)
	a := sqlitePriorTestRow("profile", 1, now)
	b := a
	b.path = speedPriorHash("other")
	b.won = true
	b.lower, b.upper = 500, 550
	initial := core.priors.view.Load()
	invalid := b
	invalid.samples = 2
	if err := core.writeSpeedPriors([]speedPriorRow{a, invalid}, speedPriorTestClock(now), nil); err == nil || core.priors.view.Load() != initial {
		t.Fatal("partial publication on invalid second side", err)
	}
	var count int
	db := core.history.db
	if err := db.QueryRow("SELECT count(*) FROM core_speed_prior").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	pair := []speedPriorRow{a, b}
	if err := core.writeSpeedPriors(pair, speedPriorTestClock(now), func() bool { return false }); err == nil || core.priors.view.Load() != initial {
		t.Fatal("source fence failed before commit", err)
	}
	if err := db.QueryRow("SELECT count(*) FROM core_speed_prior").Scan(&count); err != nil || count != 0 {
		t.Fatal("withdrawn source left durable contributions", count, err)
	}
	if err := core.writeSpeedPriors(pair, speedPriorTestClock(now), nil); err != nil {
		t.Fatal(err)
	}
	view := core.priors.view.Load()
	if len(view.rows[a.speedPriorLookup]) != 2 {
		t.Fatal(view)
	}
	core.usedSpeedPriors(core.priors.view.Load(), []speedPriorKey{a.speedPriorKey, b.speedPriorKey}, now+55)
	if err := core.flushSpeedPriorUse(); err != nil {
		t.Fatal(err)
	}
	pair[1].upper = 999
	pair[1].expires++
	pair[1].observed++
	pair[1].used++
	if err := core.writeSpeedPriors(pair, speedPriorTestClock(now+100), nil); err != nil {
		t.Fatal(err)
	}
	for _, r := range core.priors.view.Load().rows[a.speedPriorLookup] {
		if r.used != now+55 || r.expires != a.expires || r.observed != now || r.won && r.upper != 550 {
			t.Fatal("replayed cohort changed facts", r)
		}
	}
	loaded, err := core.Load()
	if err != nil || loaded.version != store.version {
		t.Fatal(err)
	}
	fresh := sqlitePriorTestRow("profile", 2, a.expires)
	if err := core.writeSpeedPriors([]speedPriorRow{fresh}, speedPriorTestClock(a.expires), nil); err != nil {
		t.Fatal(err)
	}
	if got := core.priors.view.Load().rows[a.speedPriorLookup]; len(got) != 1 || got[0] != fresh || len(view.rows[a.speedPriorLookup]) != 2 {
		t.Fatal("expiry or immutable publication", got)
	}
}

func TestSQLiteSpeedPriorPerProfileAndGlobalLRU(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer newServiceWithStore(store).Close()
	core := store.coreState
	first := sqlitePriorTestRow("p0", 0, 500)
	var rows []speedPriorRow
	for p := 0; p < 8; p++ {
		for i := 0; i < 512; i++ {
			rows = append(rows, sqlitePriorTestRow(fmt.Sprintf("p%d", p), i, 500))
		}
	}
	if err := core.writeSpeedPriors(rows, speedPriorTestClock(500), nil); err != nil {
		t.Fatal(err)
	}
	core.usedSpeedPriors(core.priors.view.Load(), []speedPriorKey{first.speedPriorKey}, 510)
	rows = []speedPriorRow{sqlitePriorTestRow("p0", 512, 520), sqlitePriorTestRow("p8", 0, 520)}
	if err := core.writeSpeedPriors(rows, speedPriorTestClock(520), nil); err != nil {
		t.Fatal(err)
	}
	view := core.priors.view.Load()
	count := 0
	ids := map[string]bool{}
	for key, group := range view.rows {
		count += len(group)
		if len(group) > 512 {
			t.Fatal("profile cap exceeded", key)
		}
		if key.profile == "p0" {
			for _, r := range group {
				ids[r.cohort] = true
			}
		}
	}
	if count != 4096 || !ids[first.cohort] || ids[sqlitePriorTestRow("p0", 1, 500).cohort] || ids[sqlitePriorTestRow("p0", 2, 500).cohort] || len(ids) != 511 {
		t.Fatal("LRU/tie-break did not honour pending use", count, len(ids))
	}
}

func TestSQLiteSpeedPriorConstraints(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer newServiceWithStore(store).Close()
	for name, mutate := range map[string]func(*speedPriorRow){
		"protocol": func(r *speedPriorRow) { r.protocol = "other" }, "tier": func(r *speedPriorRow) { r.tier = "host" },
		"samples": func(r *speedPriorRow) { r.samples = 2 }, "zero": func(r *speedPriorRow) { r.lower = 0 },
		"bounds": func(r *speedPriorRow) { r.upper = r.lower - 1 }, "overlong": func(r *speedPriorRow) { r.expires++ },
	} {
		t.Run(name, func(t *testing.T) {
			row := sqlitePriorTestRow("p", 1, 1000)
			mutate(&row)
			if err := store.coreState.writeSpeedPriors([]speedPriorRow{row}, speedPriorTestClock(1000), nil); err == nil {
				t.Fatal("accepted invalid evidence")
			}
		})
	}
}

func TestSQLiteSpeedPriorClockRollbackKeepsPastAndLearnsInNewEpoch(t *testing.T) {
	directory := t.TempDir()
	service, err := Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	core := service.stateStore().coreState
	past := sqlitePriorTestRow("p", 1, 100)
	future := sqlitePriorTestRow("p", 2, 300)
	if err := core.writeSpeedPriors([]speedPriorRow{past, future}, speedPriorTestClock(300), nil); err != nil {
		t.Fatal(err)
	}
	old := core.priors.view.Load()
	core.usedSpeedPriors(core.priors.view.Load(), []speedPriorKey{past.speedPriorKey}, 310)
	now := int64(150)
	got := core.speedPriorsAt(now)
	if got == old || len(got.rows[past.speedPriorLookup]) != 1 || got.rows[past.speedPriorLookup][0].cohort != past.cohort {
		t.Fatal("rollback lost past evidence or retained future evidence")
	}
	if err := core.flushSpeedPriorUse(); err != nil {
		t.Fatal(err)
	}
	core.usedSpeedPriors(got, []speedPriorKey{past.speedPriorKey}, 153)
	core.usedSpeedPriors(old, []speedPriorKey{past.speedPriorKey}, 311)
	if err := core.flushSpeedPriorUse(); err != nil {
		t.Fatal(err)
	}
	fresh := sqlitePriorTestRow("p", 3, 155)
	if err := core.writeSpeedPriors([]speedPriorRow{fresh}, speedPriorTestClock(155), nil); err != nil {
		t.Fatal(err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	view := reopened.stateStore().coreState.speedPriorsAt(320)
	rows := view.rows[past.speedPriorLookup]
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	for _, r := range rows {
		if r.cohort != past.cohort && r.cohort != fresh.cohort || r.used > 155 || r.cohort == past.cohort && r.used != 153 {
			t.Fatal("old epoch resurrected or fresh use lost", r)
		}
	}
}

func TestSQLiteSpeedPriorRollbackDuringWriteRejectsOldBatch(t *testing.T) {
	service, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	core := service.stateStore().coreState
	old := sqlitePriorTestRow("p", 1, 300)
	err = core.writeSpeedPriors([]speedPriorRow{old}, speedPriorTestClock(300), func() bool {
		core.speedPriorsAt(150)
		return true
	})
	if !errors.Is(err, ErrRuntimeEnhancementTargetLearning) {
		t.Fatal("write crossed the rollback boundary", err)
	}
	fresh := sqlitePriorTestRow("p", 2, 151)
	if err := core.writeSpeedPriors([]speedPriorRow{fresh}, speedPriorTestClock(151), nil); err != nil {
		t.Fatal(err)
	}
	if rows := core.speedPriorsAt(301).rows[fresh.speedPriorLookup]; len(rows) != 1 || rows[0].cohort != fresh.cohort {
		t.Fatal("stale write survived rollback", rows)
	}
}

func TestSQLiteSpeedPriorEvictsWholeCohortsAtBothBudgets(t *testing.T) {
	service, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	core := service.stateStore().coreState
	var rows []speedPriorRow
	for p := 0; p < 8; p++ {
		for i := 0; i < speedPriorProfileLimit/2; i++ {
			a := sqlitePriorTestRow(fmt.Sprintf("p%d", p), i, 100)
			b := a
			b.path = speedPriorHash("other branch")
			b.won = true
			rows = append(rows, a, b)
		}
	}
	if err := core.writeSpeedPriors(rows, speedPriorTestClock(100), nil); err != nil {
		t.Fatal(err)
	}
	// Force an odd overage first per profile and then globally. Both sides of
	// every original comparison must still have the same eviction outcome.
	overflow := []speedPriorRow{sqlitePriorTestRow("p0", 1000, 120), sqlitePriorTestRow("p8", 1001, 120), sqlitePriorTestRow("p8", 1002, 120)}
	if err := core.writeSpeedPriors(overflow, speedPriorTestClock(120), nil); err != nil {
		t.Fatal(err)
	}
	counts := map[[2]string]int{}
	total := 0
	for _, group := range core.priors.view.Load().rows {
		for _, r := range group {
			total++
			if r.observed == 100 {
				counts[[2]string{r.profile, r.cohort}]++
			}
		}
	}
	for id, n := range counts {
		if n != 2 {
			t.Fatal("orphaned comparison", id, n)
		}
	}
	if total != speedPriorGlobalLimit-1 || core.priors.view.Load().profiles["p0"] > speedPriorProfileLimit {
		t.Fatal(total)
	}
}
