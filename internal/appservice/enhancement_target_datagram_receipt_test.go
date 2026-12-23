package appservice

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Public Review/Confirm and opaque Core leases over trusted private Native
// test ports. These storage/reader controls do not prove sockets or QUIC.
func datagramReceiptRead(t *testing.T, f *defaultScopedTransferFixture) RuntimeEnhancementTargetCacheEntry {
	t.Helper()
	read, err := f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{
		ProfileID: f.lease.Binding().ProfileID, Target: &f.query.Target.Identity, NowUnixMS: f.clock.Load(),
	})
	if err != nil || len(read.Entries) != 1 {
		t.Fatal("current detached UDP diagnostic missing", read, err)
	}
	return read.Entries[0]
}

func datagramReceiptNext(f *defaultScopedTransferFixture, original *scopedDatagramTestWitness, id string, candidate int) *scopedDatagramTestWitness {
	at := f.clock.Add(1)
	facts := cloneScopedTransferFacts(original.facts)
	facts.AttemptID, facts.CandidateIdentity = id, f.query.Candidates[candidate].Identity
	facts.StartedAtUnixMS, facts.ObservedAtUnixMS = at-1, at
	exact := original.exchange
	exact.AttemptID, exact.CandidateIdentity = facts.AttemptID, facts.CandidateIdentity
	exact.StartedAtUnixMS, exact.ObservedAtUnixMS = facts.StartedAtUnixMS, facts.ObservedAtUnixMS
	return &scopedDatagramTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{
		lease: f.lease, current: true, facts: facts}, exchange: exact, matched: true}
}

func TestScopedDatagramReceiptDetachedUnsignedCountersAndTotalBound(t *testing.T) {
	f, w := scopedDatagramTest(t, false)
	w.facts.AdapterChain = []string{"actual-leaf", "AUTO"}
	w.facts.UploadBytes, w.facts.DownloadBytes = math.MaxUint64, math.MaxUint64-1
	w.exchange.SentBytes, w.exchange.ReceivedBytes = w.facts.UploadBytes, w.facts.DownloadBytes
	got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || got.Accepted != 1 || w.ack == nil {
		t.Fatal("private matched diagnostic not committed", got, err)
	}
	row := datagramReceiptRead(t, f)
	if row.DatagramAttemptLimit != 16 || row.DatagramAttemptsTruncated || len(row.DatagramAttempts) != 1 {
		t.Fatal("initial diagnostic coverage is wrong", row)
	}
	original := row.DatagramAttempts[0]
	if original.SentBytes != math.MaxUint64 || original.ReceivedBytes != math.MaxUint64-1 || original.PeerIP != w.exchange.PeerIP ||
		original.PeerPort != 443 || original.StartedAtUnixMS != w.facts.StartedAtUnixMS || original.ObservedAtUnixMS != w.facts.ObservedAtUnixMS ||
		original.ValidUntilUnixMS != f.entry(t).snapshot.Records[0].Events[0].ValidUntilUnixMS || row.Transfer != nil {
		t.Fatal("diagnostic lost original peer/unsigned bytes/times or invented transfer", original)
	}
	encoded, err := json.Marshal(row)
	var decoded RuntimeEnhancementTargetCacheEntry
	if err != nil || json.Unmarshal(encoded, &decoded) != nil || !reflect.DeepEqual(row.DatagramAttempts, decoded.DatagramAttempts) {
		t.Fatal("unsigned counters lost in detached JSON roundtrip", err)
	}
	w.facts.AdapterChain[0] = "caller-mutated-native-metadata"
	row.DatagramAttempts[0].AdapterChain[0] = "caller-mutated-read"
	if again := datagramReceiptRead(t, f); again.DatagramAttempts[0].AdapterChain[0] != "actual-leaf" {
		t.Fatal("caller mutated immutable receipt custody")
	}
	w.facts.AdapterChain[0] = "actual-leaf"
	version := f.svc.stateStore().versionLocked()
	w.ack = nil
	got, err = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || got.Accepted != 0 || got.Ignored != 1 || w.ack == nil || f.svc.stateStore().versionLocked() != version {
		t.Fatal("exact repeat mutated original receipt or lost settlement", got, err)
	}
	for i := 0; i < 16; i++ {
		next := datagramReceiptNext(f, w, fmt.Sprintf("actual-udp-receipt:%02d", i), i%2)
		got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{next})
		if err != nil || got.Accepted != 1 || next.ack == nil {
			t.Fatal("bounded distinct actual receipt not committed", i, got, err)
		}
	}
	row = datagramReceiptRead(t, f)
	if len(row.DatagramAttempts) != 16 || !row.DatagramAttemptsTruncated || row.DatagramAttemptLimit != 16 ||
		row.DatagramAttempts[0].AttemptID == original.AttemptID {
		t.Fatal("limit is not TOTAL across candidate paths or truncation was silent", row.DatagramAttempts)
	}
	seen := map[string]bool{}
	for _, value := range row.DatagramAttempts {
		seen[value.CandidateIdentity] = true
		if value.ValidUntilUnixMS != value.ObservedAtUnixMS+f.entry(t).snapshot.Limits.TTLMS || value.ObservedAtUnixMS == original.ObservedAtUnixMS {
			t.Fatal("bounded retention renewed an old observation", value)
		}
	}
	if len(seen) != 2 {
		t.Fatal("total limit control did not exercise both actual candidates")
	}
}

type datagramReceiptAckWitness struct {
	*scopedDatagramTestWitness
	store      *stateStore
	ackCount   int
	notDurable bool
}

func (w *datagramReceiptAckWitness) SettleTargetDatagramExchange(exact RuntimeEnhancementTargetDatagramExchange) {
	w.ackCount++
	raw := w.store.state.RuntimeScopedTargetCache
	found := false
	if raw != nil {
		for _, entry := range raw.Entries {
			for _, value := range entry.DatagramAttempts {
				if value.AttemptID == exact.AttemptID && value.PeerIP == exact.PeerIP && value.SentBytes == exact.SentBytes && value.ReceivedBytes == exact.ReceivedBytes {
					found = true
				}
			}
		}
	}
	w.notDurable = w.notDurable || !found
	w.scopedDatagramTestWitness.SettleTargetDatagramExchange(exact)
}

func TestScopedDatagramReceiptSQLAbortBatchDuplicateAndExactConflict(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f, source := scopedDatagramTestWithStore(t, false, store)
	w := &datagramReceiptAckWitness{scopedDatagramTestWitness: source, store: store}
	originalFacts := cloneScopedTransferFacts(source.facts)
	originalExact := source.exchange
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	version := store.versionLocked()
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER fail_udp_receipt BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'receipt abort'); END"); err != nil {
		t.Fatal(err)
	}
	got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w, w})
	if err == nil || got.Accepted != 0 || w.ackCount != 0 || store.versionLocked() != version || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) {
		t.Fatal("staged duplicate ACKed before failed atomic snapshot+receipt write", got, err, w.ackCount)
	}
	if _, err := db.Exec("DROP TRIGGER fail_udp_receipt"); err != nil {
		t.Fatal(err)
	}
	got, err = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w, w})
	if err != nil || got.Accepted != 1 || got.Ignored != 1 || w.ackCount != 1 || w.notDurable ||
		!reflect.DeepEqual(originalFacts, w.facts) || originalExact != w.exchange || len(datagramReceiptRead(t, f).DatagramAttempts) != 1 {
		t.Fatal("original exact retry did not atomically settle once", got, err, w.ackCount)
	}
	for _, conflict := range []string{"peer", "bytes", "chain", "candidate", "observed"} {
		t.Run(conflict, func(t *testing.T) {
			facts := cloneScopedTransferFacts(originalFacts)
			exact := originalExact
			switch conflict {
			case "peer":
				exact.PeerIP = "183.2.172.178"
			case "bytes":
				facts.DownloadBytes++
				exact.ReceivedBytes++
			case "chain":
				facts.AdapterChain = []string{"another-actual-chain"}
			case "candidate":
				facts.CandidateIdentity, exact.CandidateIdentity = f.query.Candidates[0].Identity, f.query.Candidates[0].Identity
			case "observed":
				facts.ObservedAtUnixMS++
				exact.ObservedAtUnixMS++
				f.clock.Add(1)
			}
			bad := &scopedDatagramTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}, exchange: exact, matched: true}
			raw := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
			v := store.versionLocked()
			got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{bad})
			if err != nil || got.Accepted != 0 || got.Ignored != 1 || bad.ack != nil || store.versionLocked() != v || !reflect.DeepEqual(raw, store.state.RuntimeScopedTargetCache) {
				t.Fatal("conflicting replay changed/ACKed original private receipt", got, err)
			}
		})
	}
}

func TestScopedDatagramReceiptPublicClearUndoSQLiteRestoreRemainInert(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	f, w := scopedDatagramTestWithStore(t, false, store)
	got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || got.Accepted != 1 {
		t.Fatal(got, err)
	}
	original := datagramReceiptRead(t, f).DatagramAttempts
	profile := f.lease.Binding().ProfileID
	f.clock.Add(1)
	read, err := f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: profile, NowUnixMS: f.clock.Load()})
	if err != nil {
		t.Fatal(err)
	}
	target := f.query.Target.Identity
	clear := mutationRequestForTest(t, time.UnixMilli(f.clock.Load()), 996101, CoreMutationClearEnhancementTargetCache,
		map[string]any{"expected_cache_revision": read.CacheRevision, "profile_id": profile, "target": map[string]any{
			"family": target.Family, "kind": target.Kind, "port": target.Port, "protocol": target.Protocol, "value": target.Value}})
	out := executeMutationForTest(t, f.svc, clear, time.UnixMilli(f.clock.Load()))
	receipt, err := DecodeRuntimeEnhancementTargetCacheMutationResult(out.Result)
	if err != nil || out.State != MutationStateCommitted || receipt.AffectedTargets != 1 || !reflect.DeepEqual(original, store.state.RuntimeScopedTargetCache.Saved.Entries[0].DatagramAttempts) {
		t.Fatal("normal journal clear lost exact receipt snapshot", out, err)
	}
	w.ack = nil
	got, err = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || got.Accepted != 0 || got.Ignored != 1 || w.ack != nil || len(store.state.RuntimeScopedTargetCache.Entries) != 0 {
		t.Fatal("late original receipt crossed committed clear barrier", got, err)
	}
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	loaded, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(loaded)
	t.Cleanup(func() { _ = fresh.Close() })
	now := f.clock.Add(1)
	read, err = fresh.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: profile, NowUnixMS: now})
	if err != nil || len(read.Entries) != 0 || read.SavedSnapshotID != receipt.SnapshotID {
		t.Fatal("actual SQLite restart lost clear/undo state", read, err)
	}
	restore := mutationRequestForTest(t, time.UnixMilli(now), 996102, CoreMutationRestoreEnhancementTargetCache,
		RestoreRuntimeEnhancementTargetCacheMutationRequest{ProfileID: profile, ExpectedCacheRevision: read.CacheRevision, SnapshotID: receipt.SnapshotID})
	out = executeMutationForTest(t, fresh, restore, time.UnixMilli(now))
	if out.State != MutationStateCommitted {
		t.Fatal("normal journal restore rejected immutable diagnostic", out)
	}
	read, err = fresh.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: profile, NowUnixMS: now})
	if err != nil || len(read.Entries) != 1 || !reflect.DeepEqual(original, read.Entries[0].DatagramAttempts) || len(loaded.enhancementGrantCommitted) != 0 {
		t.Fatal("restore lost diagnostics or reconstructed private consent", read, err)
	}
	for _, entry := range loaded.scopedEnhancementLearning.view.Load().entries {
		if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil {
			t.Fatal("restored UDP diagnostics minted execution custody")
		}
	}
	before := cloneRuntimeEnhancementTargetCacheState(loaded.state.RuntimeScopedTargetCache)
	out = executeMutationForTest(t, fresh, restore, time.UnixMilli(now+1))
	if !out.Replayed || !reflect.DeepEqual(before, loaded.state.RuntimeScopedTargetCache) {
		t.Fatal("terminal restore replay changed original bytes/deadlines")
	}
	read, err = fresh.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: profile, NowUnixMS: original[0].ValidUntilUnixMS})
	if err != nil || len(read.Entries) != 0 || !reflect.DeepEqual(before, loaded.state.RuntimeScopedTargetCache) {
		t.Fatal("expired diagnostic renewed TTL or read mutated raw state", read, err)
	}
}

func TestScopedDatagramReceiptCopiedHistoryCannotMintAuthorityAndInvalidJoinRejected(t *testing.T) {
	f, w := scopedDatagramTest(t, false)
	got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || got.Accepted != 1 {
		t.Fatal(got, err)
	}
	state := cloneStateFile(f.svc.stateStore().state)
	encoded, err := json.Marshal(state.RuntimeScopedTargetCache)
	var decoded runtimeEnhancementTargetCacheState
	if err != nil || json.Unmarshal(encoded, &decoded) != nil {
		t.Fatal("raw receipt JSON roundtrip failed", err)
	}
	inert := newRuntimeEnhancementTargetLearningStore(&decoded)
	for _, entry := range inert.view.Load().entries {
		if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || len(entry.datagramAttempts) != 1 {
			t.Fatal("raw receipt minted native authority or lost inert history")
		}
	}
	currentCache := f.learner.private.cache
	f.learner.private.cache = inert
	_, hot := f.learner.Read(f.lease, f.query, f.clock.Load())
	f.learner.private.cache = currentCache
	if hot {
		t.Fatal("even the original live public lease promoted decoded receipts into health")
	}
	for _, scenario := range []string{"too-many", "duplicate", "wrong-candidate", "wrong-target", "wrong-peer", "wrong-deadline", "wrong-time", "wrong-layer", "TCP", "zero-bytes"} {
		t.Run(scenario, func(t *testing.T) {
			bad := cloneStateFile(state)
			entry := &bad.RuntimeScopedTargetCache.Entries[0]
			v := &entry.DatagramAttempts[0]
			switch scenario {
			case "too-many":
				for len(entry.DatagramAttempts) <= 16 {
					entry.DatagramAttempts = append(entry.DatagramAttempts, *v)
				}
			case "duplicate":
				entry.DatagramAttempts = append(entry.DatagramAttempts, *v)
			case "wrong-candidate":
				v.CandidateIdentity = "another-native-source"
			case "wrong-target":
				entry.Key.Target.Port++
			case "wrong-peer":
				v.PeerIP = "127.0.0.1"
			case "wrong-deadline":
				v.ValidUntilUnixMS++
			case "wrong-time":
				v.ObservedAtUnixMS--
			case "wrong-layer":
				entry.Snapshot.Records[0].Events[0].Key.Level = routing.TargetEvidenceTLS
			case "TCP":
				entry.Key.Target.Protocol = routing.TargetTCP
			case "zero-bytes":
				v.ReceivedBytes = 0
			}
			if validateRuntimeEnhancementTargetCacheState(&bad) == nil {
				t.Fatal("copied invalid receipt/source/event join was accepted")
			}
		})
	}
}

type datagramReceiptChangingWitness struct {
	*scopedDatagramTestWitness
	after int
}

func (w *datagramReceiptChangingWitness) TargetDatagramExchange() (RuntimeEnhancementTargetDatagramExchange, bool) {
	exact, matched := w.scopedDatagramTestWitness.TargetDatagramExchange()
	if w.reads > w.after {
		exact.PeerIP = "183.2.172.178" // Still canonical, but not the originally captured peer.
	}
	return exact, matched
}

func TestScopedDatagramReceiptChangedFinalFacetCannotAckOrWarmHealth(t *testing.T) {
	for _, after := range []int{1, 2} {
		t.Run(map[int]string{1: "before-commit", 2: "after-commit"}[after], func(t *testing.T) {
			f, original := scopedDatagramTest(t, false)
			w := &datagramReceiptChangingWitness{scopedDatagramTestWitness: original, after: after}
			version := f.svc.stateStore().versionLocked()
			got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
			if err == nil || got.Accepted != 0 || original.ack != nil {
				t.Fatal("changed final private facet was acknowledged", got, err)
			}
			if _, hot := f.learner.Read(f.lease, f.query, f.clock.Load()); hot {
				t.Fatal("changed final peer published authenticated health")
			}
			if after == 1 {
				if f.svc.stateStore().versionLocked() != version || f.svc.stateStore().state.RuntimeScopedTargetCache != nil {
					t.Fatal("pre-commit peer mismatch published raw diagnostics")
				}
			} else {
				row := datagramReceiptRead(t, f)
				if len(row.DatagramAttempts) != 1 || row.DatagramAttempts[0].PeerIP != original.exchange.PeerIP ||
					row.DatagramAttempts[0].ObservedAtUnixMS != original.exchange.ObservedAtUnixMS {
					t.Fatal("post-commit mismatch changed original inert diagnostics", row.DatagramAttempts)
				}
			}
		})
	}
}

func TestScopedDatagramReceiptOriginalRetryCannotCrossCurrentSourceLeaseOrExpiry(t *testing.T) {
	for _, scenario := range []string{"native-source-lost", "another-private-lease", "public-revoke", "original-expiry"} {
		t.Run(scenario, func(t *testing.T) {
			f, w := scopedDatagramTest(t, false)
			got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
			if err != nil || got.Accepted != 1 || w.ack == nil {
				t.Fatal("original genuine matched control not admitted", got, err)
			}
			w.ack = nil
			switch scenario {
			case "native-source-lost":
				w.current = false
			case "another-private-lease":
				other, _ := scopedDatagramTest(t, false)
				w.lease = other.lease
			case "public-revoke":
				grants, err := f.svc.ReadEnhancementGrants(t.Context(), f.lease.Binding().ProfileID)
				if err != nil || len(grants.Slots) != 1 || grants.Slots[0].Record == nil {
					t.Fatal("public current grant read failed", err)
				}
				record := grants.Slots[0].Record
				request := mutationRequestForTest(t, time.Now(), 996103, CoreMutationRevokeEnhancementGrant, revokeEnhancementGrantMutationPayload{
					ProfileID: grants.ProfileID, RecordID: record.ID, ExpectedRecordRevision: record.Revision, ExpectedRecordSHA256: record.IdentitySHA256,
					ExpectedCollectionRevision: grants.CollectionRevision, ExpectedSlotRevision: f.lease.Binding().SlotRevision,
				})
				outcome, err := f.svc.ExecuteCoreMutation(t.Context(), request)
				if err != nil || outcome.State != MutationStateCommitted || f.lease.Current() {
					t.Fatal("public committed revoke did not invalidate the original lease", outcome, err)
				}
			case "original-expiry":
				f.clock.Store(datagramReceiptRead(t, f).DatagramAttempts[0].ValidUntilUnixMS)
			}
			before := cloneRuntimeEnhancementTargetCacheState(f.svc.stateStore().state.RuntimeScopedTargetCache)
			version := f.svc.stateStore().versionLocked()
			got, _ = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
			if got.Accepted != 0 || w.ack != nil || f.svc.stateStore().versionLocked() != version || !reflect.DeepEqual(before, f.svc.stateStore().state.RuntimeScopedTargetCache) {
				t.Fatal("stale or foreign custody ACKed/replaced/renewed a retained receipt", got)
			}
		})
	}
}

func TestScopedDatagramReceiptRetentionLossCannotAckUnstoredExchange(t *testing.T) {
	t.Run("one-batch-overflow", func(t *testing.T) {
		f, original := scopedDatagramTest(t, false)
		var batch []RuntimeEnhancementTargetOutcomeWitness
		var receipts []*datagramReceiptAckWitness
		for i := 0; i < 18; i++ {
			w := &datagramReceiptAckWitness{scopedDatagramTestWitness: datagramReceiptNext(f, original, fmt.Sprintf("actual-batch:%02d", i), i%2), store: f.svc.stateStore()}
			batch = append(batch, w)
			receipts = append(receipts, w)
		}
		got, err := f.learner.Ingest(t.Context(), batch)
		if err != nil || got.Accepted != 18 || len(datagramReceiptRead(t, f).DatagramAttempts) != 16 || !datagramReceiptRead(t, f).DatagramAttemptsTruncated {
			t.Fatal("bounded batch did not preserve explicit diagnostic coverage", got, err)
		}
		for i, w := range receipts {
			if w.notDurable || i < 2 && w.ackCount != 0 || i >= 2 && w.ackCount != 1 {
				t.Fatal("retention loss acknowledged an exchange without durable exact receipt", i, w.ackCount, w.notDurable)
			}
		}
	})
	t.Run("late-older-at-full-path", func(t *testing.T) {
		f, older := scopedDatagramTest(t, false)
		var batch []RuntimeEnhancementTargetOutcomeWitness
		for i := 0; i < 16; i++ {
			batch = append(batch, datagramReceiptNext(f, older, fmt.Sprintf("actual-newer:%02d", i), 1))
		}
		got, err := f.learner.Ingest(t.Context(), batch)
		if err != nil || got.Accepted != 16 {
			t.Fatal("full-path genuine controls not admitted", got, err)
		}
		before := cloneRuntimeEnhancementTargetCacheState(f.svc.stateStore().state.RuntimeScopedTargetCache)
		version := f.svc.stateStore().versionLocked()
		got, err = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{older})
		if err != nil || got.Accepted != 0 || got.Ignored != 1 || older.ack != nil || f.svc.stateStore().versionLocked() != version ||
			!reflect.DeepEqual(before, f.svc.stateStore().state.RuntimeScopedTargetCache) {
			t.Fatal("older unretained event changed or ACKed full immutable history", got, err)
		}
	})
}

func TestScopedDatagramReceiptRetryAfterFinalSourceLoss(t *testing.T) {
	for _, ipv6 := range []bool{false, true} {
		t.Run(fmt.Sprintf("ipv6=%v", ipv6), func(t *testing.T) {
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			f, original := scopedDatagramTestWithStore(t, ipv6, store)
			// Both independent peers are durably diagnostic. Neither passed its last fence.
			other := datagramReceiptNext(f, original, "synthetic:other", 0)
			original.stopAfter = 2
			got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{other, original})
			if err == nil || got.Accepted != 0 || original.ack != nil || other.ack != nil {
				t.Fatal("failed final receipt published or acknowledged", got, err)
			}
			raw := datagramReceiptRead(t, f).DatagramAttempts
			if len(raw) != 2 {
				t.Fatal("missing durable controls")
			}
			original.stopAfter = 0
			f.clock.Add(1)
			original.facts.UploadBytes++
			original.exchange.SentBytes++
			bad, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{original})
			if err != nil || bad.Ignored != 1 || original.ack != nil {
				t.Fatal("mismatched byte count acknowledged", bad, err)
			}
			original.facts.UploadBytes--
			original.exchange.SentBytes--
			got, err = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{original})
			if err != nil || got.Accepted != 1 || original.ack == nil || *original.ack != original.exchange || other.ack != nil {
				t.Fatal("unchanged current original was not confirmed", got, err)
			}
			if !reflect.DeepEqual(raw, datagramReceiptRead(t, f).DatagramAttempts) {
				t.Fatal("retry rewrote, duplicated or renewed the raw diagnostic")
			}
			if health, ok := f.learner.Read(f.lease, f.query, f.clock.Load()); !ok || len(health.Health) != 1 || !scopedDatagramObservationRetained(f.entry(t), original.facts) || scopedDatagramObservationRetained(f.entry(t), other.facts) {
				t.Fatal("retry did not isolate the single re-attested exchange")
			}
			original.ack = nil
			version := store.versionLocked()
			got, err = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{original})
			if err != nil || got.Accepted != 0 || original.ack == nil || store.versionLocked() != version {
				t.Fatal("durable duplicate unnecessarily persisted", got, err)
			}
		})
	}
}

// The canonical reducer evicts by observation, while a native receipt can
// arrive much later than a newer one. Both bounded projections must agree.
func TestScopedDatagramReceiptOutOfOrderCompaction(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f, source := scopedDatagramTestWithStore(t, false, store)
	var rows []*scopedDatagramTestWitness
	for i := 0; i < 17; i++ {
		rows = append(rows, datagramReceiptNext(f, source, fmt.Sprintf("shuffled:%02d", i), 1))
	}
	// The oldest is delivered last in the first group. The next receipt
	// must drop that exact event without stranding a sidecar or losing another.
	batch := make([]RuntimeEnhancementTargetOutcomeWitness, 0, 16)
	for i := 15; i >= 0; i-- {
		batch = append(batch, rows[i])
	}
	if got, err := f.learner.Ingest(t.Context(), batch); err != nil || got.Accepted != 16 {
		t.Fatal("seed", got, err)
	}
	got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{rows[16]})
	if err != nil || got.Accepted != 1 || rows[16].ack == nil {
		t.Fatal("valid successor stalled on an orphan receipt", got, err)
	}
	d := datagramReceiptRead(t, f)
	if !d.DatagramAttemptsTruncated || len(d.DatagramAttempts) != 16 {
		t.Fatal("wrong retained range")
	}
	for i, w := range rows {
		found, exact := scopedDatagramAttemptRetained(f.entry(t), w.exchange, w.facts.AdapterChain)
		if (i > 0) != found || found != exact {
			t.Fatal("incorrect surviving pair", i)
		}
	}
	rows[0].ack = nil
	version := store.versionLocked()
	got, err = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{rows[0]})
	if err != nil || got.Ignored != 1 || rows[0].ack != nil || store.versionLocked() != version {
		t.Fatal("compacted pair replayed", got, err)
	}
}
