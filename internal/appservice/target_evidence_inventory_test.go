package appservice

import (
	"database/sql"
	"reflect"
	"testing"
)

func TestScopedEvidenceInventoryIsBoundToVerifiedTransaction(t *testing.T) {
	for _, scenario := range []string{"same-connection", "second-connection", "trigger", "temporary-trigger", "tamper-history", "tamper-header", "delete", "extra", "reopen", "rolled-back", "marker-lost"} {
		t.Run(scenario, func(t *testing.T) {
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
			defer svc.Close()
			enhancementLearningIngest(t, l, lease, q, clock, "stable", q.Candidates[0].Identity, "two_way", "")
			core := store.coreState
			db := core.history.db
			prior := core.evidence.Load()
			before := store.version
			oldView := l.private.cache.view.Load()
			known := func() bool {
				t.Helper()
				tx, err := core.history.beginWrite()
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback()
				return len(prior.verifiedKeys(tx)) > 0
			}
			if prior == nil || !known() {
				t.Fatal("fresh commit did not establish a reusable inventory")
			}
			const damage = "UPDATE core_target_evidence SET payload=zeroblob(length(payload))"
			bad := true
			switch scenario {
			case "same-connection":
				_, err = db.Exec(damage)
			case "second-connection":
				other, e := sql.Open("sqlite3", core.history.path)
				if e != nil {
					t.Fatal(e)
				}
				defer other.Close()
				_, err = other.Exec(damage)
			case "trigger", "temporary-trigger", "tamper-history", "tamper-header", "delete", "extra":
				ddl := "CREATE "
				if scenario == "temporary-trigger" {
					ddl += "TEMP "
				}
				effect := damage
				switch scenario {
				case "tamper-history":
					effect = "UPDATE core_state_recovery SET business_payload=x'00'"
				case "tamper-header":
					effect = "UPDATE core_business_state SET payload=x'00'"
				case "delete":
					effect = "DELETE FROM core_target_evidence"
				case "extra":
					effect = "INSERT INTO core_target_evidence VALUES (hex(zeroblob(32)),x'00')"
				}
				_, err = db.Exec(ddl + "TRIGGER alter_receipt AFTER UPDATE ON core_business_state BEGIN " + effect + "; END")
			case "reopen":
				db.SetMaxIdleConns(0)
				db.SetMaxIdleConns(1)
				bad = false
			case "rolled-back":
				tx, e := core.history.beginWrite()
				if e != nil {
					t.Fatal(e)
				}
				if _, err = tx.Exec(damage); err != nil {
					t.Fatal(err)
				}
				err = tx.Rollback()
				bad = false
			case "marker-lost":
				_, err = db.Exec("DROP TABLE temp.netpilot_evidence_connection")
				bad = false
			}
			if err != nil {
				t.Fatal(err)
			}
			if known() {
				t.Fatal("reused an invalidated receipt inventory")
			}
			facts := enhancementNonFlowSettlementFacts(lease, q, clock.Add(10), "candidate:1")
			w := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
			result, err := l.IngestPending(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
			if bad {
				if err == nil || result.Accepted != 0 || w.acknowledgements != 0 || core.evidence.Load() != prior || l.private.cache.view.Load() != oldView || store.version != before {
					t.Fatal("damaged predecessor or candidate crossed the SQLite commit boundary", err, w.acknowledgements)
				}
				if scenario != "same-connection" && scenario != "second-connection" {
					loaded, loadErr := core.Load()
					if loadErr != nil || loaded.version != before || !reflect.DeepEqual(loaded.state.RuntimeScopedTargetCache, store.state.RuntimeScopedTargetCache) {
						t.Fatal("failed write changed the last safe generation", loadErr)
					}
				}
				return
			}
			if err != nil || result.Accepted != 1 || w.acknowledgements != 1 || store.version.Generation != before.Generation+1 {
				t.Fatal("could not recover by full verification", err, result)
			}
			if core.evidence.Load().inventory.stamp.connection == "" {
				t.Fatal("a verified transaction never became reusable")
			}
			if _, err = core.Load(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestScopedEvidenceProjectionReuseNeverAliasesLiveOrSealedRows(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, l, lease, q, _, clock := enhancementLearningFixtureWithStore(t, store)
	defer svc.Close()
	for _, name := range []string{"one.example", "two.example"} {
		q.Target.Identity.Value = name
		enhancementLearningIngest(t, l, lease, q, clock, name, q.Candidates[0].Identity, "two_way", "")
	}
	original := store.state.RuntimeScopedTargetCache
	image := store.coreState.evidence.Load()
	keep := &original.Entries[0]
	other := original.Entries[1]
	view := l.private.cache.view.Load()
	copy := store.projectTargetWrite(view)
	if &copy.Entries[0].Snapshot.Records[0].Events[0] != &keep.Snapshot.Records[0].Events[0] {
		t.Fatal("unchanged projection was copied")
	}
	if &copy.Entries[0].Snapshot.Records[0].Events[0] == &image.active[0].entry.Snapshot.Records[0].Events[0] ||
		&copy.Entries[0].Snapshot.Records[0].Events[0] == &view.entries[keep.Key].snapshot.Records[0].Events[0] {
		t.Fatal("aliased a sealed fingerprint or authenticated view")
	}
	predecessor := cloneScopedCacheState(original)
	q.Target.Identity = other.Key.Target
	enhancementLearningIngest(t, l, lease, q, clock, "further:1", q.Candidates[0].Identity, "two_way", "")
	if !reflect.DeepEqual(predecessor, original) {
		t.Fatal("successor mutated the predecessor")
	}
	changed := store.state.RuntimeScopedTargetCache
	if len(changed.Entries[1].Snapshot.Records[0].Events) != 2 || &changed.Entries[1].Snapshot.Records[0].Events[0] == &other.Snapshot.Records[0].Events[0] {
		t.Fatal("changed row borrowed an old event buffer")
	}
	// A same-size key replacement must leave no surviving old value.
	next := l.private.cache.view.Load().successor(clock.Add(10))
	delete(next.entries, keep.Key)
	replacement := other.Key
	replacement.Target.Value = "third.example"
	q.Target.Identity = replacement.Target
	e, err := l.private.newEntry(replacement, q, clock.Load())
	if err != nil {
		t.Fatal(err)
	}
	next.entries[replacement] = e
	rotated := store.projectTargetWrite(next)
	if !reflect.DeepEqual(rotated, runtimeEnhancementTargetCacheStateFromView(next)) {
		t.Fatal("key replacement bypassed canonical sort")
	}
	if rotated.Entries[1].Key != other.Key || &rotated.Entries[1].Snapshot.Records[0].Events[0] != &changed.Entries[1].Snapshot.Records[0].Events[0] {
		t.Fatal("rotation recopied an unaffected stored ledger")
	}
	delete(next.entries, replacement)
	shrunk := store.projectTargetWrite(next)
	if len(shrunk.Entries) != 1 || &shrunk.Entries[0].Snapshot.Records[0].Events[0] != &changed.Entries[1].Snapshot.Records[0].Events[0] {
		t.Fatal("eviction copied or reordered an unaffected ledger")
	}
	next.entries[replacement] = e
	next.entries[keep.Key] = view.entries[keep.Key]
	grown := store.projectTargetWrite(next)
	if len(grown.Entries) != 3 || !reflect.DeepEqual(grown, runtimeEnhancementTargetCacheStateFromView(next)) ||
		&grown.Entries[0].Snapshot.Records[0].Events[0] != &changed.Entries[0].Snapshot.Records[0].Events[0] {
		t.Fatal("addition lost stable references or canonical order")
	}
}
