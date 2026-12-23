package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func catalogTransferRaw(event RuntimeTargetEvent, profile string, windows int) model.RuntimeObservation {
	start := event.EndedUnixNS + 1_000_000
	o := model.RuntimeObservation{ID: "download-" + event.AttemptID, ProfileID: profile, State: "active", Network: "tcp", Host: event.Host,
		Destination: "198.51.100.1:443", Rule: "DOMAIN", Outbound: event.AdapterChain[len(event.AdapterChain)-1], Chain: append([]string(nil), event.AdapterChain...),
		CreatedAt: start / 1_000_000_000, Transfer: &model.RuntimeTransferObservation{NativeOwnerEpoch: event.OwnerEpoch, AttemptID: event.AttemptID}}
	for i := 0; i < windows; i++ {
		o.Transfer.Windows = append(o.Transfer.Windows, model.RuntimeTransferWindow{Sequence: int64(i + 1), StartedUnixNS: start + int64(i)*1_000_000_000,
			ObservedUnixNS: start + int64(i+1)*1_000_000_000, ElapsedNS: 1_000_000_000, DownloadStartBytes: int64(i) * 256_000, DownloadEndBytes: int64(i+1) * 256_000})
	}
	o.DownloadBytes = int64(windows) * 256_000
	o.ObservedAt = (start + int64(windows)*1_000_000_000) / 1_000_000_000
	return o
}

func catalogTransferSamples(t *testing.T, store *stateStore, row uint32, metered bool, change func(*model.RuntimeObservation)) (*Service, RuntimeCatalogPlanRequest, *runtimeCatalogTestReader, RuntimeCatalogAdmissionRequest, model.RuntimeObservation) {
	t.Helper()
	svc, req, reader, admit := runtimeCatalogTestFixtureWithStore(t, store)
	req.NowUnixMS = time.Now().Add(-30 * time.Second).UnixMilli()
	req.NetworkContext.Metered = metered
	plans := runtimeCatalogTestBuild(t, svc, req)
	path, host := "AUTO", "a.example"
	if row == 1 {
		path, host = "DIRECT", "b.example"
	}
	var last model.RuntimeObservation
	for i := 0; i < 3; i++ {
		now := req.NowUnixMS + int64(i)*5000 + 10
		event := runtimeCatalogTestEvent(t, plans, row, host, path, strings.Repeat("c", 32)+fmt.Sprintf(":%d", i+1), "returned_connection", now)
		event.DestinationIP = "198.51.100.1"
		event.AdapterChain = []string{path}
		if path == "AUTO" {
			event.AdapterChain = []string{"node-a", "AUTO"}
			event.ActualAdapter = "node-a"
		}
		result := runtimeCatalogTestReport(t, svc, req, now+100, event)
		if result.AcceptedCount != 1 {
			t.Fatalf("native admission %+v", result)
		}
		last = catalogTransferRaw(event, req.ProfileID, 3)
		if change != nil {
			change(&last)
		}
		reportTargetTransferFixture(t, svc, last, false)
	}
	req.NowUnixMS = time.Now().UnixMilli()
	return svc, req, reader, admit, last
}

func TestDefaultTransferReportsAutomaticallyIssueFiniteTrialWithoutReplacingBaseline(t *testing.T) {
	for _, row := range []uint32{0, 1} {
		for _, metered := range []bool{false, true} {
			t.Run(fmt.Sprintf("row%d-metered%t", row, metered), func(t *testing.T) {
				f := newDefaultScopedTransfer(t, nil, row, metered)
				store := f.svc.stateStore()
				binding := f.lease.Binding()
				_, raw, before := f.three(t)
				h := f.health(t)
				trial := h.Trial
				metadata := trial.Metadata()
				hot := f.rank(t, h)
				if trial == nil || !trial.Current() || hot.OrderedCandidateIdentities[0] != f.query.OriginalCandidateIdentity ||
					metadata.BaselineIdentity != f.query.OriginalCandidateIdentity || metadata.CandidateIdentity == metadata.BaselineIdentity ||
					store.versionLocked().Lineage != before.Lineage || store.versionLocked().Generation != before.Generation+1 {
					t.Fatalf("default trial not issued by one committed decisive window: %+v %+v", hot, metadata)
				}
				if metadata.MaxNewConnections != 3 || metadata.MaxConcurrentConnections != 1 || metadata.DialTimeoutMS != 1000 {
					t.Fatal("default or metered budget missing")
				}
				entry := f.entry(t)
				if len(store.state.RuntimeScopedTargetCache.Entries) != 1 || len(entry.transfer.Decision.Samples) != 3 || !reflect.DeepEqual(binding, f.lease.Binding()) {
					t.Fatal("one sample per stream was not retained")
				}
				originalTrial := *entry.transfer.Decision.Trial
				version := store.versionLocked()
				f.replay(t, raw)
				again := f.health(t)
				f.rank(t, again)
				if store.versionLocked() != version || again.Trial != trial || again.Trial.Metadata() != metadata {
					t.Fatal("repeat report/build renewed credit or rewrote Core")
				}
				f.clock.Store(metadata.ValidUntilUnixMS + 1)
				// New actual same-source metadata permits only a new ordinary flow;
				// it does not renew the independent grant or old trial deadline.
				f.freshCapture(t)
				flow := f.open(t, "after-expiry", 0, nil)
				f.window(t, flow, 1, 256_000)
				expired := f.health(t)
				if expired.Trial != nil || trial.Current() || !reflect.DeepEqual(originalTrial, *f.entry(t).transfer.Decision.Trial) ||
					f.lease.Binding().CollectionRevision != binding.CollectionRevision || f.lease.Binding().SlotRevision != binding.SlotRevision {
					t.Fatal("expired trial was reissued from old samples")
				}
			})
		}
	}
}

func TestDefaultTransferPersistedSamplesRejectInconsistentEvidence(t *testing.T) {
	f := newDefaultScopedTransfer(t, nil, 0, false)
	f.three(t)
	current := defaultScopedTransferStoredEntry(t, f)
	if current.Transfer == nil || current.Transfer.Decision.Trial == nil || current.Transfer.Decision.Baseline == nil || len(current.Transfer.Decision.Samples) != 3 {
		t.Fatal("positive persisted trial fixture missing")
	}
	if err := validateScopedTransferState(current); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*runtimeTransferDecision){
		"duration":                func(d *runtimeTransferDecision) { d.Samples[0].ElapsedNS = 0 },
		"duplicate stream":        func(d *runtimeTransferDecision) { d.Samples[1].StreamSHA256 = d.Samples[0].StreamSHA256 },
		"sample outside lifetime": func(d *runtimeTransferDecision) { d.Samples[0].ObservedUnixNS = d.ValidUntilUnixMS * 1_000_000 },
		"trial budget":            func(d *runtimeTransferDecision) { d.Trial.MaxNewConnections = 4 },
		"baseline equals trial":   func(d *runtimeTransferDecision) { *d.Baseline = d.Trial.Candidate },
	} {
		t.Run(name, func(t *testing.T) {
			changed := cloneRuntimeEnhancementTargetCacheState(&runtimeEnhancementTargetCacheState{Entries: []runtimeEnhancementTargetCacheStoredEntry{current}}).Entries[0]
			mutate(&changed.Transfer.Decision)
			// Keep the derived identities consistent, so the strong rejection
			// tests the actual bad field rather than only a stale metadata hash.
			defaultScopedTransferRehash(&changed)
			if validateScopedTransferState(changed) == nil {
				t.Fatal("inconsistent persisted transfer evidence accepted")
			}
		})
	}
}

func TestDefaultTransferShortIdleAndMissingSegmentsDoNotIssueTrial(t *testing.T) {
	for name, windows := range map[string][]struct{ sequence, download int64 }{
		"short": {{1, 256_000}},
		"idle":  {{1, 256_000}, {2, 256_000}, {3, 0}},
		"gap":   {{2, 256_000}, {3, 256_000}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDefaultScopedTransfer(t, nil, 0, false)
			for i := 0; i < 3; i++ {
				flow := f.open(t, fmt.Sprintf("incomplete-%d", i), 0, nil)
				for _, window := range windows {
					f.window(t, flow, window.sequence, window.download)
				}
			}
			h, _ := f.learner.Read(f.lease, f.query, f.clock.Load())
			if f.entry(t).transfer != nil || h.Trial != nil || len(f.entry(t).snapshot.Records) == 0 {
				t.Fatal("unknown progress created a trial")
			}
		})
	}
}

func TestDefaultTransferTrialSQLiteRestartAndSchema19MigrationPreserveDecisions(t *testing.T) {
	for _, credits := range []uint32{1, 3} {
		t.Run(fmt.Sprintf("persisted-credits-%d", credits), func(t *testing.T) {
			testDefaultTransferTrialSQLiteRestart(t, credits)
		})
	}
}

func testDefaultTransferTrialSQLiteRestart(t *testing.T, credits uint32) {
	t.Helper()
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	f := newDefaultScopedTransfer(t, store, 0, credits == 1)
	f.three(t)
	trial := f.health(t).Trial
	if trial == nil || !trial.Current() {
		t.Fatal("positive actual original issuance missing")
	}
	if credits == 1 {
		// Persist the exact legacy metered descriptor. Opening it under the new
		// default must preserve its identity and allowance instead of granting
		// two new credits from observations that already issued a trial.
		legacy := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
		legacy.Entries[0].Transfer.Decision.Trial.MaxNewConnections = 1
		defaultScopedTransferRehash(&legacy.Entries[0])
		if err := store.mutateAndSaveLocked(func() { store.state.RuntimeScopedTargetCache = legacy }); err != nil {
			t.Fatal(err)
		}
	}
	beforeState := cloneStateFile(store.state)
	beforeCache := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	if beforeCache.Entries[0].Transfer.Decision.Trial.MaxNewConnections != credits {
		t.Fatal("existing allowance was expanded", beforeCache)
	}
	version := store.versionLocked()
	var originalPayload []byte
	if err := store.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&originalPayload); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	resumed := newServiceWithStore(reopened)
	defer resumed.Close()
	profile := f.lease.Binding().ProfileID
	oldBinding, oldTrialMetadata := f.lease.Binding(), trial.Metadata()
	config := runtimeConfigForMutationTest(t, resumed, profile)
	pub := f.reader.runtimeCatalogTestReader.capture.Publication
	admit := RuntimeCatalogAdmissionRequest{ProfileID: profile, ExpectedStateVersion: reopened.versionLocked(),
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: pub.OwnerEpoch,
		ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: f.clock.Load()}
	if _, err := resumed.AdmitRuntimeRouteCatalog(context.Background(), admit, f.reader); !errors.Is(err, ErrRuntimeCatalogFence) {
		t.Fatal("reopened consent/data replaced actual artifact issuance", err)
	}
	artifact := prepareTunnelArtifactForTest(t, resumed, profile, reopened.versionLocked())
	if "sha256:"+artifact.ConfigHash != pub.ArtifactSHA256 {
		t.Fatal("restart changed original artifact")
	}
	f.reader.runtimeCatalogTestReader.valid = false
	if _, err := resumed.AdmitRuntimeRouteCatalog(context.Background(), admit, f.reader); !errors.Is(err, ErrRuntimeCatalogSource) {
		t.Fatal("retired source was accepted after real artifact compilation", err)
	}
	if lease, err := resumed.issueRuntimeEnhancementExecution(t.Context(), RuntimeEnhancementBindingRequest{ProfileID: profile,
		RecordID: oldBinding.RecordID, ExpectedStateVersion: reopened.versionLocked(), ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: oldBinding.CatalogIdentitySHA256}, func() time.Time { return time.UnixMilli(f.clock.Load()) }); err == nil || lease != nil || len(reopened.enhancementGrantCommitted) != 0 {
		t.Fatal("stored consent or real compile without a current trusted source created execution authority", err)
	}
	var reopenedPayload []byte
	if err := reopened.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&reopenedPayload); err != nil {
		t.Fatal(err)
	}
	originalProfiles, err := json.Marshal(beforeState.Profiles)
	if err != nil {
		t.Fatal(err)
	}
	loadedProfiles, err := json.Marshal(reopened.state.Profiles)
	if err != nil {
		t.Fatal(err)
	}
	// Warnings is omitempty: an empty RAM slice becomes nil on decoding.
	// Compare the complete stored model and actual YAML bytes, not that
	// non-authoritative process representation distinction.
	for id, original := range beforeState.Profiles {
		body, err := resumed.GetProfileContent(t.Context(), model.GetProfileContentRequest{ProfileID: id, ExpectedContentSHA256: original.ContentRef.ContentSHA256})
		if err != nil || body.Content != original.Content || body.ContentSHA256 != original.ContentRef.ContentSHA256 || body.ContentSizeBytes != original.ContentRef.ContentSizeBytes {
			t.Fatal("restart changed original public YAML/content descriptor", err)
		}
	}
	if !bytes.Equal(originalPayload, reopenedPayload) || !reflect.DeepEqual(beforeCache, reopened.state.RuntimeScopedTargetCache) ||
		!bytes.Equal(originalProfiles, loadedProfiles) || !reflect.DeepEqual(beforeState.RuleOverlays, reopened.state.RuleOverlays) ||
		reopened.versionLocked() != version || len(reopened.runtimeTargetTransfers) != 0 || len(reopened.enhancementGrantCommitted) != 0 || trial.Current() || f.lease.Current() {
		t.Fatalf("restart recreated a live stream or renewed durable trial: payload=%t cache=%t profiles=%t overlays=%t version=%t streams=%d anchors=%d oldTrial=%t oldLease=%t",
			bytes.Equal(originalPayload, reopenedPayload), reflect.DeepEqual(beforeCache, reopened.state.RuntimeScopedTargetCache),
			bytes.Equal(originalProfiles, loadedProfiles), reflect.DeepEqual(beforeState.RuleOverlays, reopened.state.RuleOverlays),
			reopened.versionLocked() == version, len(reopened.runtimeTargetTransfers), len(reopened.enhancementGrantCommitted), trial.Current(), f.lease.Current())
	}
	for _, entry := range newRuntimeEnhancementTargetLearningStore(reopened.state.RuntimeScopedTargetCache).view.Load().entries {
		if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || entry.transfer == nil || entry.transfer.Decision.Trial.MaxNewConnections != credits {
			t.Fatal("restart reconstructed opaque quota from historical samples")
		}
	}
	// The original immutable consent receipt remains queryable/replayable but
	// cannot reconstruct its separately retired process-local anchor.
	replayed, err := resumed.ExecuteCoreMutation(t.Context(), f.commands[0])
	if err != nil || !replayed.Replayed || replayed.State != MutationStateCommitted || len(reopened.enhancementGrantCommitted) != 0 {
		t.Fatal("restart replay lost its receipt or reissued private consent", replayed, err)
	}
	// A new trusted owner may revalidate the original permission. Its new
	// execution collection must not restore the old samples' trial custody.
	native := enhancementResumeAdmit(t, resumed, profile, f.reader.enhancementExecutionTestReader, time.UnixMilli(f.clock.Load()))
	if len(reopened.enhancementGrantCommitted) != 0 {
		t.Fatal("new catalog admission alone recreated an execution anchor")
	}
	current := *f
	current.svc, current.reader, current.lease = resumed, &enhancementTargetReviewTestReader{enhancementExecutionTestReader: native, valid: true}, nil
	current.prepare(t, profile) // Real current collection AND learner, without another Preview/Confirm.
	binding := current.lease.Binding()
	if len(current.collection.Leases()) != 1 || !current.lease.private.anchor.ResumedConsent || binding.RecordID != oldBinding.RecordID ||
		binding.RecordSHA256 != oldBinding.RecordSHA256 || binding.CollectionRevision != oldBinding.CollectionRevision || binding.SlotRevision != oldBinding.SlotRevision ||
		binding.Publication != native.capture.Publication || binding.Publication == oldBinding.Publication || reflect.DeepEqual(binding.Roots, oldBinding.Roots) ||
		binding.ValidUntilUnixMS > native.graph.ValidUntilUnixMS || f.collection.Current() || f.learner.Current() || f.lease.Current() || trial.Current() || trial.Metadata() != oldTrialMetadata {
		t.Fatal("fresh runtime permission revived old source/lease/trial or changed its original immutable metadata")
	}
	health, ok := current.learner.Read(current.lease, current.query, f.clock.Load())
	if ok || health.Trial != nil || health.TransferComparison != nil || health.TransferTrialPreference != nil || health.TransferCollectionPreference != nil ||
		health.ChainGuard != nil || health.ComparisonIdentitySHA256 != "" {
		t.Fatal("actual new learner read reconstructed old quota, comparison, custody or unqualified legacy health", health, ok)
	}
	for _, entry := range current.learner.private.cache.view.Load().entries {
		if entry.nativeAuthenticated || entry.transferAuthenticated || entry.trial != nil || len(entry.proxySetups) != 0 || len(entry.responseStarts) != 0 ||
			len(entry.chainCaptures) != 0 || entry.chainFence != nil || entry.comparisonFence != nil || entry.transfer == nil ||
			entry.transfer.Decision.Trial == nil || entry.transfer.Decision.Trial.MaxNewConnections != credits {
			t.Fatal("actual new learner recreated opaque receipt/trial custody from retained raw samples")
		}
	}
	if err := reopened.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&reopenedPayload); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(originalPayload, reopenedPayload) || !reflect.DeepEqual(beforeCache, reopened.state.RuntimeScopedTargetCache) ||
		!reflect.DeepEqual(beforeState.EnhancementGrants, reopened.state.EnhancementGrants) || reopened.versionLocked() != version ||
		len(reopened.runtimeTargetTransfers) != 0 || len(reopened.enhancementGrantPreviews) != 0 || trial.Current() || trial.Metadata() != oldTrialMetadata {
		t.Fatal("resume/read changed original persisted trial credits, identities, samples, timestamps, deadlines or user consent")
	}
	// Use a genuine pre-field payload for migration, separately from the
	// current populated sample/trial persistence test above.
	legacy, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, _ = runtimeCatalogTestFixtureWithStore(t, legacy)
	db := legacy.coreState.history.db
	preparePreEnhancementMigrationFixture(t, db)
	var before, after []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE core_state_meta SET state_schema=19 WHERE singleton=1"); err != nil {
		t.Fatal(err)
	}
	loaded, err := legacy.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, preEnhancementMigrationProjection(t, db, after)) || loaded.version != legacy.versionLocked() {
		t.Fatal("schema19 migration rewrote original data")
	}
}

func TestDefaultTransferTrialAdmissionRequiresActualReservationMarker(t *testing.T) {
	f := newDefaultScopedTransfer(t, nil, 0, false)
	f.three(t)
	trial := f.health(t).Trial
	if trial == nil || !trial.Current() {
		t.Fatal("actual issued private trial absent")
	}
	for i, opaque := range []*RuntimeEnhancementTransferTrial{nil, trial, {}} {
		flow, err := f.learner.AdmitEstablishedFlow(f.admission(fmt.Sprintf("admission-%d", i), 1, opaque))
		if i == 2 {
			if err == nil || flow != nil {
				t.Fatal("unissued trial marker accepted")
			}
			continue
		}
		if err != nil || flow == nil || !flow.Current() {
			t.Fatal("real issued candidate refused", err)
		}
		marker := ""
		if opaque != nil {
			marker = f.entry(t).transfer.Decision.Trial.IdentitySHA256
		}
		if flow.private.trial != opaque || flow.private.stream.Admission.TrialIdentitySHA256 != marker {
			t.Fatal("ordinary candidate use was inferred to be a budgeted trial")
		}
	}
	for _, marker := range []string{"", trial.Metadata().IdentitySHA256, "sha256:" + strings.Repeat("f", 64)} {
		metadata := trial.Metadata()
		metadata.IdentitySHA256 = marker
		body, err := json.Marshal(metadata)
		if err != nil {
			t.Fatal(err)
		}
		var reconstructed RuntimeEnhancementTransferTrial
		if json.Unmarshal(body, &reconstructed) == nil || reconstructed.Current() {
			t.Fatal("serialized marker reconstructed opaque reservation authority")
		}
		if flow, err := f.learner.AdmitEstablishedFlow(f.admission("marker-"+marker, 1, &reconstructed)); err == nil || flow != nil {
			t.Fatal("metadata-only trial admitted a flow")
		}
	}
}

func TestDefaultTransferSQLiteCommitFailureDoesNotIssueOrLoseRetry(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := newDefaultScopedTransfer(t, store, 0, false, 1)
	for i := 0; i < 2; i++ {
		flow := f.open(t, fmt.Sprintf("committed-baseline-%d", i), 0, nil)
		for seq := int64(1); seq <= 3; seq++ {
			f.window(t, flow, seq, 256_000)
		}
	}
	flow := f.open(t, "decisive-third-baseline", 0, nil)
	f.window(t, flow, 1, 256_000)
	f.window(t, flow, 2, 256_000)
	facts := scopedTransferNextFacts(flow, f.clock, 3, time.Second, 256_000)
	version := store.versionLocked()
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER fail_transfer_decision BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT, 'injected transfer commit failure'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := defaultScopedTransferIngest(f, facts); err == nil {
		t.Fatal("failed trial decision commit was ignored")
	}
	if store.versionLocked() != version || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) || f.entry(t).transfer.Decision.Trial != nil || flow.private.stream.Progress.Windows != 2 {
		t.Fatal("failed commit published trial state")
	}
	if _, err := db.Exec("DROP TRIGGER fail_transfer_decision"); err != nil {
		t.Fatal(err)
	}
	if result, err := defaultScopedTransferIngest(f, facts); err != nil || result.Accepted != 1 || f.health(t).Trial == nil || len(f.entry(t).transfer.Decision.Samples) != 3 || store.versionLocked().Generation != version.Generation+1 {
		t.Fatal("retry did not commit trial")
	}
	f.replay(t, facts)
	// An admitted flow retains its prior cursor after a failed material write.
	// The identical original queued window must still commit its unsaved sample.
	other := f.forRow(t, 1)
	secondFlow := other.open(t, "independent-direct-baseline", 0, nil)
	other.window(t, secondFlow, 1, 256_000)
	other.window(t, secondFlow, 2, 256_000)
	raw := scopedTransferNextFacts(secondFlow, f.clock, 3, time.Second, 256_000)
	beforeSample := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	version = store.versionLocked()
	if _, err := db.Exec("CREATE TRIGGER fail_transfer_sample BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT, 'injected sample commit failure'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := defaultScopedTransferIngest(other, raw); err == nil {
		t.Fatal("failed sample commit ignored")
	}
	if store.versionLocked() != version || !reflect.DeepEqual(beforeSample, store.state.RuntimeScopedTargetCache) || other.entry(t).transfer != nil || secondFlow.private.stream.Progress.Windows != 2 {
		t.Fatal("uncommitted sample entered durable decisions")
	}
	if _, err := db.Exec("DROP TRIGGER fail_transfer_sample"); err != nil {
		t.Fatal(err)
	}
	result, err := defaultScopedTransferIngest(other, raw)
	if err != nil || result.Accepted != 1 || other.entry(t).transfer == nil || len(other.entry(t).transfer.Decision.Samples) != 1 || store.versionLocked().Generation != version.Generation+1 {
		t.Fatal("live-view duplicate suppressed material retry")
	}
	f.replay(t, raw)
	decisions := 0
	for _, entry := range store.state.RuntimeScopedTargetCache.Entries {
		if entry.Transfer != nil {
			decisions++
		}
	}
	if decisions != 2 {
		t.Fatal("independent literal DIRECT sample or original decision lost")
	}
}

func TestDatagramSegmentRejectsEarlierCollapseAndPreservesSequenceGap(t *testing.T) {
	const at int64 = 12000
	windows := udpTestWindows(at, 32000)
	for i := int64(4); i <= 6; i++ {
		w := windows[0]
		w.Sequence = i
		w.StartedUnixNS += (i - 1) * w.ElapsedNS
		windows = append(windows, w)
	}
	windows[0].UploadBytes = 40000
	if run, collapse := qualifyDatagramWindows(windows, at, at, at+6000); run != nil || collapse != at+1000 {
		t.Fatal("later good run hid opening collapse", run, collapse)
	}
	if run, collapse := qualifyDatagramWindows(windows, at, at+1000, at+6000); len(run) != 5 || collapse != 0 {
		t.Fatal("pre-establishment traffic entered segment", run, collapse)
	}
	gap := append(windows[1:2:2], windows[3:]...)
	if run, _ := qualifyDatagramWindows(gap, at, at+1000, at+6000); len(run) != 3 || run[0].Sequence != 4 {
		t.Fatal("gap joined independent segments", run)
	}
}
