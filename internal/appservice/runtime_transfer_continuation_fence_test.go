package appservice

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestTransferContinuationCrossGenerationAdmissionAndHealthyWatermarks(t *testing.T) {
	currentScopedContinuationCrossGeneration(t)
}

// Historical body retained for exact protection audit, not implicit execution.
func legacyTransferContinuationCrossGeneration(t *testing.T) {
	t.Parallel()
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, req, _, _, plans, _ := promotedTransferFixture(t, store, 1)
	defer svc.Close()
	original := store.state.RuntimeTargetLearning.TransferDecisions[0]
	for n := 1; n <= 3; n++ {
		reportTargetTransferFixture(t, svc, continuationReport(t, svc, req, plans, 1, original.Trial.Candidate, n, 128_000, false), false)
	}
	retired := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
	testTransferContinuationMigration(t, store)
	var source runtimeTargetTransferStream
	for _, s := range store.runtimeTargetTransfers {
		if s.Last != nil && len(s.Last.Transfer.Windows) == 3 {
			source = *s
			break
		}
	}
	if source.Last == nil {
		t.Fatal("missing admitted stream")
	}
	now := retired.TransferDecisions[0].RetiredAtUnixMS + 1
	// Controlled Core clock after the real admission/report prelude. These
	// windows test custody/order and are not native elapsed download evidence.
	offer := func(id int, path routing.BoundPathRef, rate, admittedMS, windowDelayMS int64) {
		t.Helper()
		a := source.Admission
		a.Key.attempt = fmt.Sprintf("%032x:%d", 0xabc, id)
		a.Path, a.TrialIdentitySHA256 = path, ""
		a.EndedUnixNS = admittedMS * 1_000_000
		a.ValidUntilUnixMS = admittedMS + defaultTransferDecisionTTLMS
		for _, s := range original.Samples {
			if s.Path == path {
				a.AdapterChain = s.AdapterChain
				a.ActualAdapter = s.AdapterChain[0]
				a.DestinationIP = s.RequestedAddress
			}
		}
		raw := cloneRuntimeObservations([]model.RuntimeObservation{*source.Last})[0]
		raw.ID = fmt.Sprint(id)
		raw.Chain = a.AdapterChain
		raw.Outbound = a.AdapterChain[len(a.AdapterChain)-1]
		raw.Transfer.AttemptID = a.Key.attempt
		start := a.EndedUnixNS + (1+windowDelayMS)*1_000_000
		for i := range raw.Transfer.Windows {
			w := &raw.Transfer.Windows[i]
			w.StartedUnixNS = start + int64(i)*1_000_000_000
			w.ObservedUnixNS = w.StartedUnixNS + 1_000_000_000
			w.ElapsedNS = 1_000_000_017 // deliberately distinct monotonic and wall clocks
			w.DownloadStartBytes = int64(i) * rate
			w.DownloadEndBytes = int64(i+1) * rate
		}
		raw.CreatedAt = start / 1_000_000_000
		raw.ObservedAt = raw.Transfer.Windows[2].ObservedUnixNS / 1_000_000_000
		raw.DownloadBytes = 3 * rate
		now = max(now, raw.Transfer.Windows[2].ObservedUnixNS/1_000_000)
		admitRuntimeTargetTransfersLocked(store, []runtimeTransferAdmission{a}, now)
		stream := store.runtimeTargetTransfers[a.Key]
		if stream == nil {
			t.Fatal("fresh admission missing")
		}
		stream.observe(raw, now)
		if err := commitRuntimeTransferSamplesLocked(store, now); err != nil {
			t.Fatal(err)
		}
	}
	fresh := func(id int, path routing.BoundPathRef, rate int64) { offer(id, path, rate, now+2, 0) }
	fresh(101, *original.Baseline, 64_000)
	fresh(102, *original.Baseline, 64_000)
	fresh(103, original.Trial.Candidate, 512_000)
	fresh(104, original.Trial.Candidate, 512_000)
	oldAdmission := now + 1
	fresh(105, *original.Baseline, 64_000)
	c := store.state.RuntimeTargetLearning.TransferDecisions[0].ReviewContinuation
	if c.Generation != 2 || len(c.Pending) != 2 || len(c.Pending[0].Samples) != 0 || len(c.Pending[1].Samples) != 0 {
		t.Fatal("other path half-group survived seal", c)
	}
	before := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
	// New progress cannot relabel admission from before the sealing barrier.
	offer(106, original.Trial.Candidate, 32_000, oldAdmission, 20_000)
	if !reflect.DeepEqual(before.TransferDecisions, store.state.RuntimeTargetLearning.TransferDecisions) {
		t.Fatal("old long connection entered new generation")
	}
	fresh(107, original.Trial.Candidate, 32_000)
	fresh(108, original.Trial.Candidate, 256_000) // healthy clears prior adverse streak
	c = store.state.RuntimeTargetLearning.TransferDecisions[0].ReviewContinuation
	for _, r := range c.Pending {
		if r.Path == original.Trial.Candidate && len(r.Samples) != 0 {
			t.Fatal("healthy sample did not clear streak")
		}
	}
	for id := 109; id <= 111; id++ {
		fresh(id, original.Trial.Candidate, 32_000)
		want := uint32(2)
		if id == 111 {
			want = 3
		}
		if store.state.RuntimeTargetLearning.TransferDecisions[0].ReviewContinuation.Generation != want {
			t.Fatal("stale/healthy sample advanced generation", id)
		}
	}
	d := store.state.RuntimeTargetLearning.TransferDecisions[0]
	if d.Trial.IdentitySHA256 != original.Trial.IdentitySHA256 || d.ValidUntilUnixMS != original.ValidUntilUnixMS {
		t.Fatal("fence test minted credits or lifetime")
	}
	loaded, err := store.coreState.Load()
	if err != nil || !reflect.DeepEqual(loaded.state.RuntimeTargetLearning.TransferDecisions, store.state.RuntimeTargetLearning.TransferDecisions) {
		t.Fatal("reload lost latest evidence", err)
	}
	if err := validateRuntimeTransferDecisions(store.state.RuntimeTargetLearning); err != nil {
		t.Fatal(err)
	}
	page := targetPageForTest(t, svc, RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: req.ProfileID,
		Target: &d.Binding.TargetIdentity, PageSize: 2}}, now)
	if len(page.Items) != 1 || page.Items[0].Transfer == nil || page.Items[0].Transfer.ReviewContinuation == nil || page.Complete {
		t.Fatal("continued review did not use bounded frozen pagination")
	}
	continued := targetPageForTest(t, svc, RuntimeTargetPageRequest{PageToken: page.NextPageToken}, now+1)
	if len(continued.Items) != 1 || continued.Offset != 1 || continued.SnapshotID != page.SnapshotID || continued.SourceStateVersion != page.SourceStateVersion {
		t.Fatal("continued review changed pagination identity or order")
	}
	// Reading a detached summary never seeds, consumes, ranks or changes Core.
	version := store.versionLocked()
	view := runtimeTransferContinuationSummary(d, now)
	view.Latest[0].Path.AdapterChain[0] = "mutated by reader"
	if runtimeTransferContinuationSummary(d, now).Latest[0].Path.AdapterChain[0] == "mutated by reader" || store.versionLocked() != version {
		t.Fatal("read aliases or mutates state")
	}
	if runtimeTransferContinuationSummary(d, d.ValidUntilUnixMS).CurrentComparisonIdentitySHA256 != "" {
		t.Fatal("expired read exposes active comparison")
	}
}

func testTransferContinuationMigration(t *testing.T, store *stateStore) {
	t.Helper()
	db := store.coreState.history.db
	preparePreEnhancementMigrationFixture(t, db)
	var before, after []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&before); err != nil {
		t.Fatal(err)
	}
	version := store.versionLocked()
	for _, fail := range []bool{true, false} {
		preparePreEnhancementMigrationFixture(t, db)
		if _, err := db.Exec("UPDATE core_state_meta SET state_schema=24 WHERE singleton=1"); err != nil {
			t.Fatal(err)
		}
		if fail {
			if _, err := db.Exec("CREATE TRIGGER fail_continuation_migration BEFORE UPDATE ON core_state_meta BEGIN SELECT RAISE(ABORT,'injected migration failure'); END"); err != nil {
				t.Fatal(err)
			}
		}
		loaded, err := store.coreState.Load()
		if fail && err == nil || !fail && err != nil {
			t.Fatal("schema 24 migration outcome", err)
		}
		var schema int
		if err := db.QueryRow("SELECT state_schema FROM core_state_meta WHERE singleton=1").Scan(&schema); err != nil {
			t.Fatal(err)
		}
		want := coreStateSQLiteStorageSchema
		if fail {
			want = 24
		}
		if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&after); err != nil {
			t.Fatal(err)
		}
		if schema != want || fail && !bytes.Equal(before, after) || !fail && (!bytes.Equal(before, preEnhancementMigrationProjection(t, db, after)) || loaded.version != version) {
			t.Fatal("migration changed payload or lineage, or partially committed")
		}
		if fail {
			if _, err := db.Exec("DROP TRIGGER fail_continuation_migration"); err != nil {
				t.Fatal(err)
			}
		}
	}
}
