package appservice

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Real report admission and transfer-window custody, not an injected decision.
func trialProgressStopFixture(t *testing.T, store *stateStore, windowsFirst bool) (*Service, RuntimeCatalogPlanRequest, *runtimeCatalogTestReader, RuntimeCatalogAdmissionRequest, RuntimeCatalogPlanResult, model.RuntimeObservation) {
	t.Helper()
	svc, req, reader, admit, _ := catalogTransferSamples(t, store, 0, false, nil)
	plans := runtimeCatalogTestBuild(t, svc, req)
	trial := plans.TargetPlans[0].TransferTrial
	event := runtimeCatalogTestEvent(t, plans, 0, "a.example", runtimeTargetPathName(trial.Candidate), strings.Repeat("d", 32)+":31", "returned_connection", time.Now().UnixMilli())
	event.TransferTrialIdentitySHA256 = trial.IdentitySHA256
	event.DestinationIP, event.AdapterChain = "198.51.100.1", []string{"DIRECT"}
	// Same short hosts lease as the Android counterexample. The established
	// flow remains observable for budget withdrawal, never for fresh DNS/health.
	if !windowsFirst {
		event.HostSource, event.HostConfidence = "hosts", "corroborated"
		event.DNSValidUntilUnixMS, event.OriginalIP = event.StartedUnixNS/1_000_000+10_000, event.DestinationIP
	}
	admitEvent := func() {
		if result := runtimeCatalogTestReport(t, svc, req, time.Now().UnixMilli(), event); result.AcceptedCount != 1 {
			t.Fatal("trial native admission", result)
		}
	}
	time.Sleep(time.Until(time.Unix(0, event.ObservedUnixNS)))
	if !windowsFirst {
		admitEvent()
	}
	raw := catalogTransferRaw(event, req.ProfileID, 3)
	start := raw.Transfer.Windows[0].StartedUnixNS
	for i := range raw.Transfer.Windows {
		w := &raw.Transfer.Windows[i]
		w.StartedUnixNS, w.ObservedUnixNS, w.ElapsedNS = start+int64(i)*4_000_000_000, start+int64(i+1)*4_000_000_000, 4_000_000_000
		w.DownloadStartBytes, w.DownloadEndBytes = 1024, 1024
		w.UploadStartBytes, w.UploadEndBytes = 1024, 1024
		if i == 0 {
			w.DownloadStartBytes, w.UploadStartBytes = 0, 0
		}
	}
	raw.UploadBytes, raw.DownloadBytes = 1024, 1024
	raw.ObservedAt = raw.Transfer.Windows[2].ObservedUnixNS / 1_000_000_000
	time.Sleep(time.Until(time.Unix(0, raw.Transfer.Windows[2].ObservedUnixNS)) + 5*time.Millisecond)
	if windowsFirst {
		reportTargetTransferFixture(t, svc, raw, false)
		if svc.stateStore().state.RuntimeTargetLearning.TransferDecisions[0].TrialStoppedBy != nil {
			t.Fatal("unadmitted telemetry spent a trial")
		}
		admitEvent()
	}
	return svc, req, reader, admit, plans, raw
}

func TestTransferTrialProgressBudgetStopsFutureExplorationAndPersists(t *testing.T) {
	for _, windowsFirst := range []bool{false, true} {
		t.Run(fmt.Sprint(windowsFirst), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			store, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			x := newScopedTrialStopFixture(t, store, windowsFirst)
			f := x.f
			before := *x.entry().transfer.Decision.Trial
			metadata := x.trial.Metadata()
			scopedTrialStopCommit(t, x)
			if !reflect.DeepEqual(x.health, x.entry().snapshot) {
				t.Fatal("progress budget was incorrectly learned as a path failure")
			}
			d := x.entry().transfer.Decision
			stored := x.stored(t)
			if d.TrialStoppedBy == nil || *d.Trial != before || len(d.Samples) != 3 || x.trial.Current() || x.trial.Metadata() != metadata {
				t.Fatal("missing stop or changed baseline/trial", d)
			}
			if err := validateScopedTransferState(stored); err != nil {
				t.Fatal(err)
			}
			health := x.retainedHealth(t)
			next := f.rank(t, health)
			if health.Trial != nil || health.TransferCollectionPreference == nil || !health.TransferCollectionPreference.TrialEnded ||
				next.OrderedCandidateIdentities[0] != metadata.BaselineIdentity || next.Plan.ReasonCode != routing.RoutePlanReasonTransferTrialEnded {
				t.Fatal("stopped trial retained allowance or promoted an unproven candidate", next)
			}
			if !x.flow.Current() || x.flow.TerminalSettled() || x.flow.private.stream.Progress.Terminal || x.third.Kind != "transport_progress" {
				t.Fatal("budget retirement fabricated a closed stream")
			}
			page := scopedReadPage(t, f, &f.query.Target.Identity, "", f.clock.Load())
			fact := page.Read.Entries[0].Transfer
			if fact == nil || fact.State != "trial_stopped" || fact.RequestedDestinationRelation != "" {
				t.Fatal("read model claimed active collection or a successful comparison")
			}
			version := store.versionLocked()
			f.replay(t, x.third)
			f.replay(t, cloneScopedTransferFacts(x.third))
			f.rank(t, x.retainedHealth(t))
			if store.versionLocked() != version || x.trial.Metadata() != metadata {
				t.Fatal("duplicate report/build rewrote or renewed spent allowance")
			}
			cache := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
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
			artifact := prepareTunnelArtifactForTest(t, resumed, profile, reopened.versionLocked())
			pub := f.reader.runtimeCatalogTestReader.capture.Publication
			if "sha256:"+artifact.ConfigHash != pub.ArtifactSHA256 {
				t.Fatal("restart changed original artifact")
			}
			config := runtimeConfigForMutationTest(t, resumed, profile)
			if _, err := resumed.AdmitRuntimeRouteCatalog(t.Context(), RuntimeCatalogAdmissionRequest{ProfileID: profile,
				ExpectedStateVersion: reopened.versionLocked(), ExpectedConfigurationRevision: config.ConfigurationRevision,
				ExpectedOwnerEpoch: pub.OwnerEpoch, ExpectedArtifactSHA256: pub.ArtifactSHA256, NowUnixMS: f.clock.Load()}, f.reader); err != nil {
				t.Fatal(err)
			}
			var reopenedPayload []byte
			if err := reopened.coreState.history.db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&reopenedPayload); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(originalPayload, reopenedPayload) || !reflect.DeepEqual(cache, reopened.state.RuntimeScopedTargetCache) ||
				reopened.versionLocked() != version || len(reopened.runtimeTargetTransfers) != 0 || len(reopened.enhancementGrantCommitted) != 0 ||
				x.trial.Current() || x.flow.Current() {
				t.Fatal("restart replayed a stream or renewed the stopped trial")
			}
			for _, entry := range newRuntimeEnhancementTargetLearningStore(reopened.state.RuntimeScopedTargetCache).view.Load().entries {
				if entry.trial != nil || entry.nativeAuthenticated || entry.transferAuthenticated || entry.transfer == nil ||
					!reflect.DeepEqual(entry.transfer.Decision.TrialStoppedBy, d.TrialStoppedBy) {
					t.Fatal("restart lost original stop or recreated private allowance")
				}
			}
		})
	}
}

func TestTransferTrialProgressBudgetRejectsAmbiguousUnboundAndChangedFacts(t *testing.T) {
	t.Parallel()
	x := newScopedTrialStopFixture(t, nil, false)
	f := x.f
	// Stage the real original pending receipt into a DETACHED stream copy so
	// the common qualifier/stop model can be tested without committing a stop.
	base := *cloneScopedTransferStream(&x.flow.private.stream)
	if !observeScopedTransfer(x.flow.private, &base, x.third, f.clock.Load()) {
		t.Fatal("valid actual pending window fixture did not stage")
	}
	current := scopedTransferLearning(x.entry())
	if _, stop := runtimeTransferTrialProgressStop(current, &base, f.clock.Load()); stop == nil {
		t.Fatal("valid fixture did not qualify")
	}
	for name, change := range map[string]func(*runtimeTargetTransferStream){
		"ordinary idle": func(s *runtimeTargetTransferStream) { s.Admission.TrialIdentitySHA256 = "" },
		"wrong trial": func(s *runtimeTargetTransferStream) {
			s.Admission.TrialIdentitySHA256 = "sha256:" + strings.Repeat("f", 64)
		},
		"baseline":          func(s *runtimeTargetTransferStream) { s.Admission.Path = *current.TransferDecisions[0].Baseline },
		"missing interval":  func(s *runtimeTargetTransferStream) { s.Progress.MissingWindows = true },
		"short":             func(s *runtimeTargetTransferStream) { s.Progress.ElapsedNS = defaultTransferTrialProgressBudgetNS - 1 },
		"no upload":         func(s *runtimeTargetTransferStream) { s.Progress.UploadBytes = 0 },
		"enough bytes":      func(s *runtimeTargetTransferStream) { s.Progress.DownloadBytes = defaultTransferMinBytes },
		"no native binding": func(s *runtimeTargetTransferStream) { s.Admission.CatalogBinding = nil },
	} {
		copy := base
		change(&copy)
		if _, stop := runtimeTransferTrialProgressStop(current, &copy, f.clock.Load()); stop != nil {
			t.Fatal("ambiguous input spent trial", name)
		}
	}
	_, stop := runtimeTransferTrialProgressStop(current, &base, f.clock.Load())
	for name, mutate := range map[string]func(*runtimeTransferTrialStop){
		"early admission":  func(s *runtimeTransferTrialStop) { s.AdmittedUnixNS = x.trial.Metadata().IssuedAtUnixMS*1_000_000 - 1 },
		"future":           func(s *runtimeTransferTrialStop) { s.StoppedAtUnixMS = s.ObservedUnixNS/1_000_000 - 1 },
		"renewal":          func(s *runtimeTransferTrialStop) { s.StoppedAtUnixMS = current.TransferDecisions[0].ValidUntilUnixMS },
		"corrupt identity": func(s *runtimeTransferTrialStop) { s.StreamSHA256 = "bad" },
	} {
		copy := *stop
		mutate(&copy)
		d := current.TransferDecisions[0]
		d.TrialStoppedBy = &copy
		if validateRuntimeTransferTrialStop(d) == nil {
			t.Fatal("invalid persisted stop", name)
		}
	}
	// Original DNS has expired. A previously admitted actor with independently
	// qualified positive byte windows may only withdraw the old trial, never
	// publish a new sample/comparison/health fact or renew its DNS/deadline.
	positive := cloneScopedTransferFacts(x.flow.private.facts)
	positive.Flow, positive.Kind = x.flow, "transport_progress"
	last := x.flow.private.stream.Last.Transfer.Windows[len(x.flow.private.stream.Last.Transfer.Windows)-1]
	start := last.ObservedUnixNS
	for offset := int64(1); offset <= 3; offset++ {
		positive.Windows = append(positive.Windows, RuntimeEnhancementTransferWindow{Sequence: last.Sequence + offset,
			StartedUnixNS: start + (offset-1)*1_000_000_000, ObservedUnixNS: start + offset*1_000_000_000, ElapsedNS: 1_000_000_000,
			UploadStartBytes: last.UploadEndBytes + (offset-1)*100, UploadEndBytes: last.UploadEndBytes + offset*100,
			DownloadStartBytes: last.DownloadEndBytes + (offset-1)*256_000, DownloadEndBytes: last.DownloadEndBytes + offset*256_000})
	}
	positive.ObservedUnixNS, positive.ObservedAtUnixMS = start+3_000_000_000, (start+3_000_000_000)/1_000_000
	fresh := *cloneScopedTransferStream(&x.flow.private.stream)
	if !observeScopedTransfer(x.flow.private, &fresh, positive, f.clock.Load()) {
		t.Fatal("detached positive candidate windows invalid")
	}
	if _, ok := qualifyRuntimeTransferSample(&fresh); !ok || f.clock.Load() < x.flow.private.positiveUntil {
		t.Fatal("fixture must have qualified bytes but expired positive authority")
	}
	prior := x.entry()
	pending := cloneScopedTransferStream(&x.flow.private.stream)
	checks := newLearningSourceChecks(t.Context())
	updated, accepted := f.learner.private.transferOutcome(&checks, prior, positive, f.clock.Load(), pending, nil)
	if !accepted || !reflect.DeepEqual(prior.snapshot, updated.snapshot) || !reflect.DeepEqual(prior.transfer, updated.transfer) || updated.trial != prior.trial {
		t.Fatal("subtractive-only custody generated new positive evidence")
	}
}

func TestTransferTrialProgressBudgetCommitFailureCannotReuseOldPlan(t *testing.T) {
	t.Parallel()
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	x := newScopedTrialStopFixture(t, store, false)
	f := x.f
	version := store.versionLocked()
	before := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	beforeProgress := x.flow.private.stream.Progress
	metadata := x.trial.Metadata()
	db := store.coreState.history.db
	if _, err := db.Exec("CREATE TRIGGER fail_trial_stop BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT, 'injected trial stop failure'); END"); err != nil {
		t.Fatal(err)
	}
	if result, err := defaultScopedTransferIngest(f, x.third); err == nil || result.Accepted != 0 {
		t.Fatal("failed stop ignored", result, err)
	}
	if store.versionLocked() != version || !reflect.DeepEqual(before, store.state.RuntimeScopedTargetCache) ||
		x.entry().transfer.Decision.TrialStoppedBy != nil || !reflect.DeepEqual(beforeProgress, x.flow.private.stream.Progress) || x.trial.Current() {
		t.Fatal("uncommitted stop published or reused old allowance")
	}
	read := x.retainedHealth(t)
	next := f.rank(t, read)
	if read.Trial != nil || read.TransferComparison != nil || read.TransferCollectionPreference == nil || !read.TransferCollectionPreference.TrialEnded ||
		next.OrderedCandidateIdentities[0] != metadata.BaselineIdentity || next.Plan.ReasonCode != routing.RoutePlanReasonTransferTrialEnded {
		t.Fatal("failed stop reused old executable trial", next)
	}
	if _, err := db.Exec("DROP TRIGGER fail_trial_stop"); err != nil {
		t.Fatal(err)
	}
	scopedTrialStopCommit(t, x)
	if x.entry().transfer.Decision.TrialStoppedBy == nil || x.trial.Current() || x.trial.Metadata() != metadata ||
		x.flow.private.stream.Progress.Windows != 3 || !x.flow.Current() {
		t.Fatal("same original queued observation did not commit stop without renewal")
	}
	f.replay(t, x.third)
}

func TestTransferTrialStopSchema25MigrationPreservesExactPayload(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, _, _, _, _ := catalogTransferSamples(t, store, 0, false, nil)
	defer svc.Close()
	db := store.coreState.history.db
	preparePreEnhancementMigrationFixture(t, db)
	var before, after []byte
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE core_state_meta SET state_schema=25 WHERE singleton=1"); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.coreState.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT payload FROM core_business_state WHERE singleton=1").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, preEnhancementMigrationProjection(t, db, after)) || loaded.version != store.versionLocked() {
		t.Fatal("migration rewrote user data or lineage")
	}
}
