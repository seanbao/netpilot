package appservice

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestScopedQualifiedIdentityWithdrawalPreservesOriginalCohortAndDeniesCorruptWitness(t *testing.T) {
	c := newCurrentScopedReviewFixture(t, nil, 0)
	original, metadata := c.original, c.trial.Metadata()
	ticket := currentScopedContinuationTicket(t, c)
	c.stream(t, "qualified-new-identity", 1, nil, 256_000, false, true)
	stored := defaultScopedTransferStoredEntry(t, c.f)
	if stored.Transfer.IdentityChangedBy == nil || ticket.Current() || c.trial.Current() || c.trial.Metadata() != metadata || !reflect.DeepEqual(original.Samples, stored.Transfer.Decision.Samples) || !reflect.DeepEqual(original.Trial, stored.Transfer.Decision.Trial) {
		t.Fatal("positive qualified identity withdrawal lost original data/old-ticket fence")
	}
	for name, mutate := range map[string]func(*runtimeTransferReviewSample){
		"original-identity": func(w *runtimeTransferReviewSample) { w.Sample.RequestedAddress = "198.51.100.1" },
		"old-admission":     func(w *runtimeTransferReviewSample) { w.AdmissionUnixNS = original.Samples[0].StartedUnixNS },
		"old-stream":        func(w *runtimeTransferReviewSample) { w.Sample.StreamSHA256 = original.Samples[0].StreamSHA256 },
		"trial-credit":      func(w *runtimeTransferReviewSample) { w.Sample.TrialIdentitySHA256 = original.Trial.IdentitySHA256 },
		"future":            func(w *runtimeTransferReviewSample) { w.Sample.ObservedUnixNS = original.ValidUntilUnixMS * 1_000_000 },
		"unqualified":       func(w *runtimeTransferReviewSample) { w.Sample.Windows = 2 },
		"wrong-path":        func(w *runtimeTransferReviewSample) { w.Sample.Path.ProfileID = "foreign" },
		"no-identity":       func(w *runtimeTransferReviewSample) { w.Sample.AdapterChain = nil },
	} {
		bad := defaultScopedTransferStoredEntry(t, c.f)
		mutate(bad.Transfer.IdentityChangedBy)
		if validateScopedTransferState(bad) == nil {
			t.Fatal("corrupt inert identity witness accepted", name)
		}
	}
	c.replayAll(t)
}

func TestScopedComparisonFailureThenExpiryStartsIndependentFreshCohort(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := newCurrentScopedReviewFixture(t, store, 1)
	for n := 0; n < 3; n++ {
		c.stream(t, fmt.Sprintf("expire-first-review-%d", n), 1, nil, 128_000, false, false)
	}
	for n := 0; n < 2; n++ {
		c.stream(t, fmt.Sprintf("expire-second-review-%d", n), 0, nil, 64_000, false, false)
	}
	if c.f.clock.Load()+3100 >= c.f.lease.Binding().ValidUntilUnixMS {
		c.f.freshCapture(t)
	}
	flow := c.f.open(t, "expire-decisive-review", 0, nil)
	for seq := int64(1); seq <= 2; seq++ {
		c.f.window(t, flow, seq, 64_000)
	}
	facts := scopedTransferNextFacts(flow, c.f.clock, 3, time.Second, 64_000)
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER fail_expiry_review BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'injected review failure'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := defaultScopedTransferIngest(c.f, facts); err == nil {
		t.Fatal("real decisive write did not fail")
	}
	if _, err := db.Exec("DROP TRIGGER fail_expiry_review"); err != nil {
		t.Fatal(err)
	}
	if result, err := defaultScopedTransferIngest(c.f, facts); err != nil || result.Accepted != 1 {
		t.Fatal("original pending retry", result, err)
	}
	old := c.f.entry(t)
	oldTrial, oldMetadata := c.trial, c.trial.Metadata()
	if old.comparisonEpoch == 0 || !scopedComparisonWriteCurrent(old) || c.f.health(t).TransferComparison == nil {
		t.Fatal("positive failed/retried old epoch prerequisite absent")
	}
	c.f.clock.Store(old.transfer.Decision.ValidUntilUnixMS + 1)
	c.f.freshCapture(t)
	for n := 0; n < 3; n++ {
		c.stream(t, fmt.Sprintf("fresh-cohort-original-%d", n), 0, nil, 256_000, false, false)
		if n < 2 && c.f.health(t).Trial != nil {
			t.Fatal("partial fresh cohort minted credit")
		}
	}
	fresh := c.f.health(t)
	entry := c.f.entry(t)
	if fresh.Trial == nil || fresh.Trial == oldTrial || fresh.Trial.Metadata().IdentitySHA256 == oldMetadata.IdentitySHA256 || fresh.Trial.Metadata().MaxNewConnections != 3 || fresh.Trial.Metadata().MaxConcurrentConnections != 1 {
		t.Fatalf("three truly fresh admitted flows failed to issue independent bounded trial: trial=%v epoch=%d fence=%d", fresh.Trial, entry.comparisonEpoch, entry.comparisonFence.epoch.Load())
	}
	if entry.comparisonFence == old.comparisonFence || !scopedComparisonWriteCurrent(entry) || entry.transfer.Decision.RelearnAfterUnixMS != old.transfer.Decision.ValidUntilUnixMS || len(entry.transfer.Decision.Samples) != 3 || oldTrial.Current() || oldTrial.Metadata() != oldMetadata {
		t.Fatal("new cohort reused old custody/credit/boundary")
	}
	for _, sample := range entry.transfer.Decision.Samples {
		if sample.StartedUnixNS <= old.transfer.Decision.ValidUntilUnixMS*1_000_000 {
			t.Fatal("old sample became fresh")
		}
	}
	loaded, err := store.coreState.Load()
	if err != nil || !reflect.DeepEqual(loaded.state.RuntimeScopedTargetCache, store.state.RuntimeScopedTargetCache) {
		t.Fatal("independent new cohort not durable", err)
	}
}

func currentScopedContinuationCrossGeneration(t *testing.T) {
	t.Parallel()
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := newCurrentScopedReviewFixture(t, store, 1)
	for n := 0; n < 3; n++ {
		c.stream(t, fmt.Sprintf("cross-first-review-%d", n), 1, nil, 128_000, false, false)
	}
	original := c.original
	metadata := c.trial.Metadata()
	// The actual current public flow factory is used for every new stream.
	// A held pre-barrier flow is admitted before sealing, not relabeled later.
	offer := func(id int, candidate int, rate int64, delay time.Duration, held *RuntimeEnhancementTargetFlow) {
		t.Helper()
		var flow *RuntimeEnhancementTargetFlow
		if held != nil {
			flow = held
		} else {
			if c.f.clock.Load()+3100 >= c.f.lease.Binding().ValidUntilUnixMS {
				c.f.freshCapture(t)
			}
			flow = c.f.open(t, fmt.Sprintf("cross-%d", id), candidate, nil)
		}
		for seq := int64(1); seq <= 3; seq++ {
			start, up, down := flow.private.facts.StartedUnixNS, int64(0), int64(0)
			if last := flow.private.stream.Last; last != nil {
				w := last.Transfer.Windows[len(last.Transfer.Windows)-1]
				start, up, down = w.ObservedUnixNS, w.UploadEndBytes, w.DownloadEndBytes
			}
			if seq == 1 {
				start += int64(time.Millisecond) + int64(delay)
			}
			observed := start + int64(time.Second)
			c.f.clock.Store(max(c.f.clock.Load(), observed/1_000_000))
			facts := cloneScopedTransferFacts(flow.private.facts)
			facts.Flow, facts.Kind, facts.ObservedUnixNS, facts.ObservedAtUnixMS = flow, "transport_progress", observed, observed/1_000_000
			facts.Windows = []RuntimeEnhancementTransferWindow{{Sequence: seq, StartedUnixNS: start, ObservedUnixNS: observed, ElapsedNS: 1_000_000_017, UploadStartBytes: up, UploadEndBytes: up + 100, DownloadStartBytes: down, DownloadEndBytes: down + rate}}
			if result, err := defaultScopedTransferIngest(c.f, facts); err != nil || result.Accepted != 1 {
				t.Fatal("original opaque cross-generation window", result, err)
			}
			c.reports = append(c.reports, facts)
		}
	}
	fresh := func(id, candidate int, rate int64) { offer(id, candidate, rate, 0, nil) }
	fresh(101, 0, 64_000)
	fresh(102, 0, 64_000)
	fresh(103, 1, 512_000)
	fresh(104, 1, 512_000)
	if c.f.clock.Load()+31_100 >= c.f.lease.Binding().ValidUntilUnixMS {
		c.f.freshCapture(t)
	}
	held := c.f.open(t, "cross-old-held-admission", 1, nil)
	fresh(105, 0, 64_000)
	d := c.decision(t)
	if d.ReviewContinuation == nil || d.ReviewContinuation.Generation != 2 || len(d.ReviewContinuation.Pending) != 2 || len(d.ReviewContinuation.Pending[0].Samples) != 0 || len(d.ReviewContinuation.Pending[1].Samples) != 0 {
		t.Fatal("other path half-group survived seal", d.ReviewContinuation)
	}
	before := cloneScopedTransferState(c.f.entry(t).transfer)
	offer(106, 1, 32_000, 20*time.Second, held)
	if !reflect.DeepEqual(before, c.f.entry(t).transfer) {
		t.Fatal("old long connection entered new generation")
	}
	fresh(107, 1, 32_000)
	fresh(108, 1, 256_000)
	d = c.decision(t)
	for _, pending := range d.ReviewContinuation.Pending {
		if pending.Path == original.Trial.Candidate && len(pending.Samples) != 0 {
			t.Fatal("healthy sample did not clear streak")
		}
	}
	for id := 109; id <= 111; id++ {
		fresh(id, 1, 32_000)
		want := uint32(2)
		if id == 111 {
			want = 3
		}
		if c.decision(t).ReviewContinuation.Generation != want {
			t.Fatal("stale/healthy sample advanced generation", id)
		}
	}
	d = c.decision(t)
	if !reflect.DeepEqual(d.Samples, original.Samples) || !reflect.DeepEqual(d.Trial, original.Trial) || d.ValidUntilUnixMS != original.ValidUntilUnixMS || c.trial.Metadata() != metadata || c.trial.Current() {
		t.Fatal("cross-generation minted credits or lifetime")
	}
	loaded, err := store.coreState.Load()
	if err != nil || !reflect.DeepEqual(loaded.state.RuntimeScopedTargetCache, store.state.RuntimeScopedTargetCache) {
		t.Fatal("reload lost latest evidence", err)
	}
	if err := validateScopedTransferState(defaultScopedTransferStoredEntry(t, c.f)); err != nil {
		t.Fatal(err)
	}
	page := scopedReadPage(t, c.f, &c.f.query.Target.Identity, "", c.f.clock.Load())
	if len(page.Read.Entries) != 1 || page.Read.Entries[0].Transfer == nil || page.Read.Entries[0].Transfer.ReviewContinuation == nil || page.Read.Entries[0].Transfer.ReviewContinuation.Generation != 3 {
		t.Fatal("current frozen projection lost continued review")
	}
	currentScopedContinuationFrozenSources(t)
	version := store.versionLocked()
	view := runtimeTransferContinuationSummary(d, c.f.clock.Load())
	view.Latest[0].Path.AdapterChain[0] = "reader mutation"
	if runtimeTransferContinuationSummary(d, c.f.clock.Load()).Latest[0].Path.AdapterChain[0] == "reader mutation" || store.versionLocked() != version {
		t.Fatal("read aliases/mutates state")
	}
	if runtimeTransferContinuationSummary(d, d.ValidUntilUnixMS).CurrentComparisonIdentitySHA256 != "" {
		t.Fatal("expired read exposes active comparison")
	}
	c.replayAll(t)
	// Historical schema24 data is a separate non-executable full3+3 storage
	// fixture. Keep the entire original SQL migration helper byte-identical.
	oldStore, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	oldService := newOldSchema21StorageCohort(t, oldStore)
	defer oldService.Close()
	testTransferContinuationMigration(t, oldStore)
}

// The current wire pages source-key entries rather than old receipt rows.
// Two independently confirmed scopes over the SAME target exercise the actual
// continuation while retaining the whole exact continuation fact per entry.
func currentScopedContinuationFrozenSources(t *testing.T) {
	t.Helper()
	x := newScopedTransferReadFixture(t)
	for _, f := range []*defaultScopedTransferFixture{x.rule, x.group} {
		isGroup := f.lease.Binding().Scope.Group != nil
		refresh := func() {
			f.reader.graph.CaptureID = fmt.Sprintf("%032x", f.clock.Load())
			f.reader.graph.IssuedAtUnixMS, f.reader.graph.ValidUntilUnixMS = f.clock.Load(), f.clock.Load()+29_000
			f.prepare(t, f.lease.Binding().ProfileID)
			if isGroup {
				for _, lease := range f.collection.Leases() {
					if lease.Binding().Scope.Group != nil && lease.Binding().Scope.Group.Name == "AUTO" {
						f.lease = lease
					}
				}
				if f.lease.Binding().Scope.Group == nil {
					t.Fatal("independent group lease disappeared")
				}
			}
		}
		refresh()
		c := &currentScopedReviewFixture{f: f}
		stream := func(id string, candidate int, trial *RuntimeEnhancementTransferTrial, rate int64) {
			if f.clock.Load()+3100 >= f.lease.Binding().ValidUntilUnixMS {
				refresh()
			}
			c.stream(t, id, candidate, trial, rate, false, false)
		}
		for n := 0; n < 3; n++ {
			stream(fmt.Sprintf("frozen-baseline-%s-%d", f.lease.Binding().RecordID, n), 0, nil, 256_000)
		}
		c.trial = f.health(t).Trial
		if c.trial == nil {
			t.Fatal("independent source baseline missing")
		}
		for n := 0; n < 3; n++ {
			stream(fmt.Sprintf("frozen-trial-%s-%d", f.lease.Binding().RecordID, n), 1, c.trial, 1024_000)
		}
		for n := 0; n < 3; n++ {
			stream(fmt.Sprintf("frozen-review-%s-%d", f.lease.Binding().RecordID, n), 1, nil, 128_000)
		}
		stream(fmt.Sprintf("frozen-continuation-%s", f.lease.Binding().RecordID), 0, nil, 64_000)
	}
	store := x.rule.svc.stateStore()
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	version := store.versionLocked()
	now := x.rule.clock.Load()
	whole, err := x.rule.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: x.rule.lease.Binding().ProfileID, Target: &x.rule.query.Target.Identity, NowUnixMS: now})
	if err != nil || len(whole.Entries) != 2 {
		t.Fatal("same-target independent scoped facts missing", err)
	}
	first := scopedReadPage(t, x.rule, &x.rule.query.Target.Identity, "", now)
	if first.TotalRetainedEntries != 2 || len(first.Read.Entries) != 1 || first.Complete || first.Read.Entries[0].Transfer == nil || first.Read.Entries[0].Transfer.ReviewContinuation == nil {
		t.Fatal("continued review lacks actual bounded source-entry pagination")
	}
	for _, entry := range whole.Entries {
		if entry.Target != x.rule.query.Target.Identity || entry.Transfer.ReviewContinuation == nil {
			t.Fatal("unrelated target substituted for continuation")
		}
	}
	tail := scopedReadPage(t, x.rule, &x.rule.query.Target.Identity, first.NextPageToken, now+1)
	if !tail.Complete || tail.Offset != 1 || tail.SnapshotID != first.SnapshotID || tail.Read.SourceStateVersion != first.Read.SourceStateVersion || !reflect.DeepEqual(tail.Read.Entries[0], whole.Entries[1]) || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) || version != store.versionLocked() {
		t.Fatal("frozen continuation changed original source/order/state")
	}
	first.Read.Entries[0].Transfer.ReviewContinuation.Latest[0].Path.AdapterChain[0] = "reader mutation"
	again := scopedReadPage(t, x.rule, nil, first.NextPageToken, now+2)
	if !reflect.DeepEqual(again.Read.Entries[0], whole.Entries[1]) || version != store.versionLocked() {
		t.Fatal("detached read mutated original frozen state")
	}
}
