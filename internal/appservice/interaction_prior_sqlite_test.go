package appservice

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func testInteractionRow(id int, at int64) interactionRow {
	h := speedPriorHash
	return interactionRow{
		interactionKeys: interactionKeys{key: h([]any{"key", id}), profile: "owner", grant: h("grant"), target: h(id), service: h("site")},
		winner:          h("b"), other: h("a"), first: at - 1000, observed: at, expires: at - 1000 + interactionLifetimeMS,
		fastMedian: 30, fastUpper: 40, slowLower: 170, slowMedian: 180,
	}
}

func TestInteractionV8UpgradeAndInvalidPredecessor(t *testing.T) {
	for _, malformed := range []bool{false, true} {
		t.Run(fmt.Sprint(malformed), func(t *testing.T) {
			dir := t.TempDir()
			s, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			f := newSelectionFixtureWithStore(t, s.stateStore())
			id := f.lease.Binding().ProfileID
			original, err := s.ReadEnhancementGrants(t.Context(), id)
			if err != nil || len(original.Slots) != 1 {
				t.Fatal("expected active grant", err)
			}
			if err = s.Close(); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, runtimeHistoryDatabaseName)
			db, err := sql.Open("sqlite3", path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err = db.Exec("DROP TABLE core_interaction_prior; PRAGMA user_version=8"); err != nil {
				t.Fatal(err)
			}
			if malformed {
				if _, err = db.Exec("CREATE TABLE core_interaction_prior (key_hash TEXT)"); err != nil {
					t.Fatal(err)
				}
			}
			s, err = Open(dir)
			if malformed {
				if err == nil {
					s.Close()
					t.Fatal("invalid schema was silently repaired")
				}
				assertSQLiteSchemaVersionForTest(t, db, 8)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			assertSQLiteSchemaVersionForTest(t, db, runtimeHistoryDatabaseSchemaVersion)
			current, err := s.ReadEnhancementGrants(t.Context(), id)
			if err != nil || len(current.Slots) != 1 || current.CollectionRevision != original.CollectionRevision ||
				current.Slots[0].Record.IdentitySHA256 != original.Slots[0].Record.IdentitySHA256 {
				t.Fatal("upgrade changed the existing consent", err)
			}
			if v := s.stateStore().coreState.interactions.Load(); v == nil || len(v.exact) != 0 {
				t.Fatal("upgrade invented history")
			}
		})
	}
}

func TestInteractionIndexAtomicityEvictionAndIsolation(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	core := s.stateStore().coreState
	db := core.history.db
	prior := testInteractionRow(1, 10000)
	other := testInteractionRow(2, 11000)
	other.profile = "other"
	update := func(old *interactionView, items ...interactionRow) *interactionView {
		t.Helper()
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		changes := interactionChanges{before: old}
		if err = changes.apply(tx, items); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return changes.next
	}
	a := update(nil, prior, other)
	replacement := prior
	replacement.first += 2000
	replacement.observed += 2000
	replacement.expires += 2000
	replacement.winner, replacement.other = replacement.other, replacement.winner
	b := update(a, replacement)
	if *a.exact[prior.key] != prior || *b.exact[prior.key] != replacement || b.exact[other.key] != a.exact[other.key] ||
		a.related[prior.service][0].observed != prior.observed {
		t.Fatal("publication mutated an old receipt or reallocated an unrelated one")
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	c := interactionChanges{before: b}
	if err := c.forget(tx, "profile_id=? AND source_target=?", prior.profile, prior.target); err != nil {
		t.Fatal(err)
	}
	if len(c.next.exact) != 1 || c.next.exact[other.key] != b.exact[other.key] {
		t.Fatal("wrong withdrawal")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = db.QueryRow("SELECT count(*) FROM core_interaction_prior").Scan(&n); err != nil || n != 2 || len(b.exact) != 2 {
		t.Fatal("rollback lost comparison", err)
	}
	var batch []interactionRow
	for i := 0; i < interactionProfileLimit; i++ {
		r := testInteractionRow(i+3, int64(13000+i))
		r.service = speedPriorHash(i / 4)
		batch = append(batch, r)
	}
	d := update(b, batch...)
	if len(d.exact) != interactionProfileLimit+1 || d.exact[prior.key] != nil || d.exact[other.key] != a.exact[other.key] {
		t.Fatal("eviction ignored age or removed another profile")
	}
	tx, err = db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	loaded, err := loadInteractionView(tx)
	if err != nil || len(loaded.exact) != len(d.exact) {
		t.Fatal("incomplete prior restore", err)
	}
	for key, v := range loaded.exact {
		if ref := d.exact[key]; ref == nil || *ref != *v {
			t.Fatal("database and memory diverged")
		}
	}
	clear := interactionChanges{before: loaded}
	if err := clear.forget(tx, "profile_id=?", prior.profile); err != nil {
		t.Fatal(err)
	}
	if clear.next == nil || len(clear.next.exact) != 1 || len(clear.next.related) != 1 || clear.next.has(prior.profile) ||
		clear.next.exact[other.key] != loaded.exact[other.key] || len(loaded.exact) != interactionProfileLimit+1 {
		t.Fatal("bulk clear changed unrelated history or a published view")
	}
}

func TestInteractionExpiryAndRelatedEvidence(t *testing.T) {
	const now int64 = 50000
	keys := testInteractionRow(11, now).interactionKeys
	v := emptyInteractionView()
	check := func(want bool) {
		t.Helper()
		id, until := v.corroborated(keys, now, now+6000)
		if (id != "") != want || want && (id != speedPriorHash("b") || until <= now+6000) {
			t.Fatalf("corroborated %t want %t", id != "", want)
		}
	}
	for i := range 3 {
		row := testInteractionRow(i+1, now-2000)
		v.add(&row)
		check(false) // also excludes a burst shared across three hosts
	}
	fourth := testInteractionRow(4, now)
	v.add(&fourth)
	check(true)
	mixed := testInteractionRow(5, now)
	mixed.winner, mixed.other = mixed.other, mixed.winner
	v.add(&mixed)
	check(false)
	v.remove(mixed.key)
	check(true)
	if !fourth.usable(now, now+50) || fourth.usable(now-1, now+50) || fourth.usable(now, fourth.expires) {
		t.Fatal("wrong time boundary")
	}
	if fourth.firstChoiceUntil() != fourth.first+6*3_600_000 {
		t.Fatal("old interaction did not decay")
	}
	fourth.slowLower = 88
	if fourth.firstChoiceUntil() != fourth.first+3_600_000 {
		t.Fatal("narrow lead lasted too long")
	}
	fourth.slowLower = 68
	if fourth.usable(now, now+50) {
		t.Fatal("timing noise treated as a stable lead")
	}
}

func TestInteractionLookupBoundToConsentAndNetwork(t *testing.T) {
	f := newSpeedTestFixture(t, t.TempDir())
	defer f.svc.Close()
	now := f.clock.Load()
	q := f.query
	k, ok := f.learner.private.key(f.lease, q, now)
	if !ok {
		t.Fatal("key")
	}
	base, ok := f.learner.private.interactionLookup(k, q, now, true)
	if !ok || base.key == "" || base.service == "" || base.alias == "" {
		t.Fatal("missing lookup")
	}
	if exact, ok := f.learner.private.interactionLookup(k, q, now, false); !ok || exact.key != base.key || exact.alias != "" || exact.service != "" {
		t.Fatal("exact-only read changed key or calculated sibling buckets")
	}
	for _, tc := range []string{"grant", "network", "epoch", "slot", "rule", "selector", "branch", "family", "port", "UDP", "DNS expired", "proof missing", "group"} {
		t.Run(tc, func(t *testing.T) {
			key, query := k, q
			query.Candidates = append([]routing.ScopedNativeRankCandidate(nil), q.Candidates...)
			switch tc {
			case "grant":
				key.Scope.RecordSHA256 = speedPriorHash(tc)
			case "network":
				key.Scope.Network.StableUnderlaySHA256 = speedPriorHash(tc)
			case "epoch":
				key.Scope.CollectionEpoch++
			case "slot":
				key.Scope.SlotEpoch++
			case "rule":
				key.RuleFingerprint = speedPriorHash(tc)
			case "selector":
				query.OriginalCandidateIdentity = q.Candidates[1].Identity
			case "branch":
				query.Candidates[0].SemanticSHA256 = speedPriorHash(tc)
			case "family":
				query.SpeedDestination.Family = "ipv6"
			case "port":
				key.Target.Port++
				query.Target.Identity = key.Target
			case "UDP":
				key.Target.Protocol = routing.TargetUDP
				query.Target.Identity = key.Target
			case "DNS expired":
				query.Target.DNSValidUntilUnixMS = now
			case "proof missing":
				key.Scope.Network.StableUnderlaySHA256 = ""
			case "group":
				key.AutomaticGroupSHA256 = speedPriorHash(tc)
			}
			if got, ok := f.learner.private.interactionLookup(key, query, now, true); ok && (got.key == base.key || got.service == base.service || got.alias == base.alias) {
				t.Fatal("history escaped scope")
			}
		})
	}
}

func TestInteractionPrefersCurrentDemandToDownloadHistory(t *testing.T) {
	f := newSpeedTestFixture(t, t.TempDir())
	defer f.svc.Close()
	trainSpeedTestPair(t, &f, 64<<10, 512<<10)
	_, ticket := f.prepare(t)
	s, now := ticket.private, f.clock.Load()
	in := routing.ScopedNativeRankInput{NowUnixMS: now}
	var health RuntimeEnhancementTargetHealth
	source := selectionEvidence{unseen: true, through: now + 6000}
	check := func(want bool) {
		t.Helper()
		if got := s.transferHistory(&in, health, source); (len(got.pairs) > 0) != want {
			t.Fatalf("download prior available=%v, want %v", len(got.pairs) > 0, want)
		}
	}
	// The same authenticated download is still available outside MATCH.
	check(true)
	in.ProfileFallbackProtocol = routing.TargetTCP
	check(false)
	e := runtimeEnhancementTargetLearningEntry{bulkActivity: &scopedBulkActivity{at: now - 1, until: now + 5000}}
	testEntry := func(want bool) {
		t.Helper()
		source = selectionEvidence{through: now + 6000, view: &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{s.key: e}}}
		check(want)
	}
	testEntry(true)
	e.bulkActivity.until = now
	testEntry(false)
	e.responseStarts = []runtimeScopedResponseStart{{PayloadMS: 91, ObservedAtUnixMS: now - 5, ValidUntilUnixMS: now + 10000}}
	testEntry(true)
	e.responseStarts = append(e.responseStarts, runtimeScopedResponseStart{ElapsedMS: 32, ObservedAtUnixMS: now - 2, ValidUntilUnixMS: now + 10000})
	testEntry(false)
	e.responseStarts = e.responseStarts[:1]
	e.responseStarts[0].ObservedAtUnixMS = now - responseComparisonTTLMS
	testEntry(false)
}

func TestInteractionAliasCannotMaskMixedSiblingHistory(t *testing.T) {
	const now int64 = 70000
	keys := testInteractionRow(0, now).interactionKeys
	keys.alias, keys.aliasUntil = speedPriorHash("alias"), now+60000
	v := emptyInteractionView()
	for i := 1; i <= 3; i++ {
		r := testInteractionRow(i, now-int64(i)*1600)
		r.alias, r.aliasUntil = keys.alias, keys.aliasUntil
		v.add(&r)
	}
	if w, end := v.corroborated(keys, now, now+6000); w == "" || end != keys.aliasUntil {
		t.Fatal("independent alias consensus not recognized")
	}
	h := relatedInteractionHint{keys: keys, alias: v.related[keys.alias], service: v.related[keys.service]}
	c := interactionChanges{before: v}
	other := testInteractionRow(25, now)
	other.service = speedPriorHash("unrelated")
	c.mutable().add(&other)
	if !h.current(c.next) {
		t.Fatal("unrelated mutation broke suggestion")
	}
	contrary := testInteractionRow(5, now)
	contrary.winner, contrary.other = contrary.other, contrary.winner
	c.next.add(&contrary)
	if w, _ := c.next.corroborated(keys, now, now+6000); w != "" || h.current(c.next) || !h.current(v) {
		t.Fatal("retained an alias vote in a contradictory family, or mutated a published view")
	}
	d := interactionChanges{before: v}
	d.mutable().remove(testInteractionRow(1, now).key)
	if h.current(d.next) {
		t.Fatal("withdrawn receipt did not invalidate a suggestion")
	}
}

func TestInteractionWithdrawalAcrossRestart(t *testing.T) {
	for _, reason := range []string{"clear", "clock", "failure"} {
		t.Run(reason, func(t *testing.T) {
			dir := t.TempDir()
			f := newSpeedTestFixture(t, dir)
			defer f.svc.Close()
			_, ticket := f.prepare(t)
			core := f.svc.stateStore().coreState
			now := f.clock.Load()
			k := ticket.private.key
			row := testInteractionRow(1, now)
			keys, ok := f.learner.private.interactionLookup(k, f.query, now, true)
			if !ok {
				t.Fatal("no keys")
			}
			row.interactionKeys = keys
			row.winner, row.other = f.query.Candidates[0].SemanticSHA256, f.query.Candidates[1].SemanticSHA256
			publish := func(r interactionRow) {
				t.Helper()
				tx, err := core.history.db.Begin()
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback()
				c := interactionChanges{before: core.interactions.Load()}
				if err = c.apply(tx, []interactionRow{r}); err != nil {
					t.Fatal(err)
				}
				if err = tx.Commit(); err != nil {
					t.Fatal(err)
				}
				core.publishInteractions(c)
			}
			publish(row)
			ticket.private.interaction = core.interactions.Load().exact[keys.key]
			if ticket.private.interaction == nil || !ticket.private.historyCurrent() {
				t.Fatal("missing comparison")
			}
			switch reason {
			case "clear":
				_, err := f.svc.ClearRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: k.Scope.ProfileID, Target: &k.Target, NowUnixMS: f.clock.Add(2)})
				if err != nil {
					t.Fatal(err)
				}
			case "clock":
				core.observeSpeedPriorClock(speedPriorTestClock(now - 1))
				if err := core.flushSpeedPriorUse(); err != nil {
					t.Fatal(err)
				}
			case "failure":
				publish(interactionRow{interactionKeys: keys, observed: now + 2})
			}
			if ticket.private.historyCurrent() || len(core.interactions.Load().exact) != 0 {
				t.Fatal("comparison survived withdrawal")
			}
			if err := f.svc.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			if len(reopened.stateStore().coreState.interactions.Load().exact) != 0 {
				t.Fatal("withdrawn record restored")
			}
		})
	}
}
