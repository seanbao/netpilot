package appservice

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Actual public Core artifact/catalog APIs and trusted original-source ports;
// this is storage/source-boundary proof, not Native socket authentication.
func catalogOrdinaryWitness(t *testing.T, svc *Service, profile string, publication RuntimeCatalogPublication, network model.RuntimeNetworkContextObservation, now int64, id, host string) *ordinaryObservationTestWitness {
	t.Helper()
	config := runtimeConfigForMutationTest(t, svc, profile)
	source := RuntimeOrdinaryTargetObservationSource{Profile: routing.ProfileIdentity{ID: profile, ContentSHA256: config.Profile.ContentSHA256}, ConfigurationRevision: config.ConfigurationRevision,
		Publication: publication, NetworkContext: network, DNSContextID: "actual-original-dns", IssuedAtUnixMS: now - 10, ValidUntilUnixMS: now + 30000}
	event := RuntimeTargetEvent{SchemaVersion: 1, AttemptID: id, Stage: "settled", OwnerEpoch: publication.OwnerEpoch, NativeEpoch: publication.NativeEpoch, RuleRevision: publication.RuleRevision, ProxyRevision: publication.ProxyRevision,
		RuleSpace: "main", RuleIndex: 1, RuleIndexKnown: true, RuleFingerprint: "sha256:" + strings.Repeat("c", 64), Host: host, HostSource: "explicit", HostConfidence: "observed", OriginalIP: "183.2.172.177", DestinationIP: "183.2.172.177", DestinationPort: 443,
		Transport: "tcp", InboundType: "TUN", ResolutionKind: "concrete_rule", ResolutionMode: "rule", OriginalAdapter: "DIRECT", CandidateAdapter: "DIRECT", ActualAdapter: "DIRECT", AdapterChain: []string{"DIRECT"},
		StartedUnixNS: now * 1000000, ObservedUnixNS: (now + 1) * 1000000, EndedUnixNS: (now + 1) * 1000000, DialOutcome: "returned_connection", Disposition: "winner"}
	return &ordinaryObservationTestWitness{source: source, facts: RuntimeOrdinaryTargetObservationFacts{Event: event, InboundID: "original-native-inbound"}, live: true}
}

func catalogOrdinaryRefresh(t *testing.T, svc *Service, profile string, reader *runtimeCatalogTestReader, now int64) (RuntimeCatalogAdmissionResult, error) {
	t.Helper()
	config := runtimeConfigForMutationTest(t, svc, profile)
	return svc.AdmitRuntimeRouteCatalog(t.Context(), RuntimeCatalogAdmissionRequest{ProfileID: profile, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: reader.capture.Publication.OwnerEpoch, ExpectedArtifactSHA256: reader.capture.Publication.ArtifactSHA256, NowUnixMS: now}, reader)
}

func TestRuntimeCatalogChangedAdmissionPreservesOriginalOrdinaryHistoryAndBarriers(t *testing.T) {
	for _, mixed := range []bool{false, true} {
		t.Run(map[bool]string{false: "pure-raw", true: "mixed-legacy"}[mixed], func(t *testing.T) {
			dir := t.TempDir()
			store, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			svc, req, reader, _ := runtimeCatalogTestFixtureWithStore(t, store)
			if mixed {
				runtimeCatalogTestBuild(t, svc, req)
			}
			now := time.Now().UnixMilli()
			old := catalogOrdinaryWitness(t, svc, req.ProfileID, reader.capture.Publication, *req.NetworkContext, now, "original:kept", "kept.example")
			cleared := catalogOrdinaryWitness(t, svc, req.ProfileID, reader.capture.Publication, *req.NetworkContext, now, "original:cleared", "cleared.example")
			got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{old, cleared}, time.UnixMilli(now+2))
			if err != nil || got.AcceptedCount != 2 {
				t.Fatal(got, err)
			}
			target, _ := runtimeTargetDescriptor(cleared.facts.Event)
			page, err := svc.ListRuntimeTargetEvidencePage(t.Context(), RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: req.ProfileID, Target: &target.Identity}}, time.UnixMilli(now+2))
			if err != nil || len(page.Items) != 1 {
				t.Fatal(page, err)
			}
			_, err = svc.ClearRuntimeTargetEvidence(t.Context(), RuntimeTargetClearRequest{ObservationOnly: true, ProfileID: req.ProfileID, Target: target.Identity, ExpectedConfigurationRevision: page.ConfigurationRevision,
				ExpectedStateVersion: page.SourceStateVersion, ExpectedObservationSourceSHA256: page.Items[0].ObservationSourceSHA256, NowUnixMS: now + 3})
			if err != nil {
				t.Fatal(err)
			}
			before := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
			reader.capture.CaptureID = "22222222222222222222222222222222"
			reader.capture.Publication.NativeEpoch++
			reader.capture.Publication.ProxyRevision = "sha256:" + strings.Repeat("e", 64)
			accepted, err := catalogOrdinaryRefresh(t, svc, req.ProfileID, reader, now+4)
			if err != nil {
				t.Fatal("actual public catalog refresh rejected valid ordinary history", err)
			}
			after := store.state.RuntimeTargetLearning
			if after == nil || !after.ObservationOnly || after.Snapshot != nil || after.CatalogIdentitySHA256 != "" || len(after.ObservedBindings) != 0 || len(after.TransferDecisions) != 0 || len(after.TargetColdFloors) != 0 ||
				!reflect.DeepEqual(before.RecentEvents, after.RecentEvents) || !reflect.DeepEqual(before.OrdinaryClearBarriers, after.OrdinaryClearBarriers) || store.runtimeCatalogAccepted.Catalog.IdentitySHA256 != accepted.Catalog.IdentitySHA256 {
				t.Fatal("changed admission dropped history/barriers or promoted raw data to legacy scope", before, after)
			}
			if mixed && after.ScopeEpoch != before.ScopeEpoch+1 || !mixed && after.ScopeEpoch != before.ScopeEpoch {
				t.Fatal("ordinary-only metadata pretended a new execution scope epoch", before.ScopeEpoch, after.ScopeEpoch)
			}
			if err := validateRuntimeTargetLearningState(&store.state); err != nil {
				t.Fatal("refresh persisted incompatible raw-only catalog state", err)
			}
			req.CatalogIdentitySHA256 = accepted.Catalog.IdentitySHA256
			req.ExpectedStateVersion = store.versionLocked()
			req.NowUnixMS = now + 5
			observationBeforeBuild := cloneRuntimeTargetLearning(after)
			plans, err := svc.BuildRuntimeCatalogRoutePlans(t.Context(), req)
			if err != nil {
				t.Fatal("current catalog could not build an independent original-only snapshot", err)
			}
			assertNoScopeGrantCatalog(t, plans)
			if len(plans.TargetPlans) != 0 || len(plans.BaselineSnapshot.CatalogExecution.TargetPlans) != 0 ||
				!plans.BaselineSnapshot.DefaultEntryAbsent || len(plans.BaselineSnapshot.Entries) != 0 {
				t.Fatal("retained raw history authorized a target plan or global default route")
			}
			encoded, err := routing.CanonicalRoutePlanSnapshotBytes(plans.BaselineSnapshot)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := routing.ParseCanonicalRoutePlanSnapshot(encoded); err != nil {
				t.Fatal("original-only snapshot is not canonical native input", err)
			}
			if !reflect.DeepEqual(observationBeforeBuild, store.state.RuntimeTargetLearning) {
				t.Fatal("snapshot planning rewrote retained ordinary state, source, barriers, or marker")
			}
			old.live = false
			got, err = svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{old}, time.UnixMilli(now+5))
			if err != nil || got.AcceptedCount != 0 || got.DuplicateCount != 0 || got.RejectedCount != 1 {
				t.Fatal("late old native source rebound to current publication", got, err)
			}
			got, err = svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{cleared}, time.UnixMilli(now+5))
			if err != nil || got.AcceptedCount != 0 || got.RejectedCount != 1 {
				t.Fatal("catalog refresh removed original clear barrier", got, err)
			}
			fresh := catalogOrdinaryWitness(t, svc, req.ProfileID, reader.capture.Publication, *req.NetworkContext, now+6, "new-owner:1", "new.example")
			got, err = svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{fresh}, time.UnixMilli(now+8))
			if err != nil || got.AcceptedCount != 1 {
				t.Fatal("genuine independent new source not admitted", got, err)
			}
			if store.state.RuntimeTargetLearning.RecentEvents[0].OrdinaryObservation.Source.Publication != old.source.Publication {
				t.Fatal("refresh silently reattributed retained old source")
			}
			original := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
			if err := svc.Close(); err != nil {
				t.Fatal(err)
			}
			loaded, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			service := newServiceWithStore(loaded)
			t.Cleanup(func() { _ = service.Close() })
			if !reflect.DeepEqual(original, loaded.state.RuntimeTargetLearning) || loaded.runtimeCatalogAccepted != nil || len(loaded.runtimeArtifactIssued) != 0 {
				t.Fatal("SQLite reopen changed history or revived private catalog/source")
			}
			read, err := service.ReadRuntimeTargetEvidence(t.Context(), RuntimeTargetReadRequest{ProfileID: req.ProfileID, NowUnixMS: now + 9})
			if err != nil || len(read.RecentEvents) != 2 || !read.ObservationOnly {
				t.Fatal("reopen lost retained old+new diagnostic sources", read, err)
			}
		})
	}
}

func TestRuntimeCatalogProfileSwitchRetainsOtherProfileOrdinarySource(t *testing.T) {
	svc, req, reader, _ := runtimeCatalogTestFixture(t)
	now := time.Now().UnixMilli()
	w := catalogOrdinaryWitness(t, svc, req.ProfileID, reader.capture.Publication, *req.NetworkContext, now, "profile-a:1", "a.example")
	got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now+2))
	if err != nil || got.AcceptedCount != 1 {
		t.Fatal(got, err)
	}
	before := cloneRuntimeTargetLearning(svc.stateStore().state.RuntimeTargetLearning)
	profile := saveTunnelArtifactProfile(t, svc, strings.Replace(readTunnelArtifactFixture(t), "demo-ss-1", "other-ss-1", -1))
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{Enabled: true, CandidatePaths: []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}, Strategy: "balanced"})
	config := runtimeConfigForMutationTest(t, svc, profile.ID)
	artifact := prepareTunnelArtifactForTest(t, svc, profile.ID, config.StateVersion)
	other := &runtimeCatalogTestReader{valid: true, capture: reader.capture}
	other.capture.CaptureID = "33333333333333333333333333333333"
	other.capture.Publication.OwnerEpoch = "rm1:33333333333333333333333333333333:1"
	other.capture.Publication.ArtifactSHA256 = "sha256:" + artifact.ConfigHash
	other.capture.Publication.NativeEpoch++
	accepted, err := catalogOrdinaryRefresh(t, svc, profile.ID, other, now+3)
	if err != nil {
		t.Fatal("profile switch catalog admission failed", err)
	}
	after := svc.stateStore().state.RuntimeTargetLearning
	if !after.ObservationOnly || after.CatalogIdentitySHA256 != "" || !reflect.DeepEqual(before.RecentEvents, after.RecentEvents) || svc.stateStore().runtimeCatalogAccepted.Catalog.IdentitySHA256 != accepted.Catalog.IdentitySHA256 {
		t.Fatal("profile switch dropped/rebound old ordinary history")
	}
	read, err := svc.ReadRuntimeTargetEvidence(t.Context(), RuntimeTargetReadRequest{ProfileID: req.ProfileID, NowUnixMS: now + 4})
	if err != nil || len(read.RecentEvents) != 1 || read.RecentEvents[0].OrdinaryObservation.Source.Profile.ID != req.ProfileID {
		t.Fatal("old profile history not independently readable", read, err)
	}
	read, err = svc.ReadRuntimeTargetEvidence(t.Context(), RuntimeTargetReadRequest{ProfileID: profile.ID, NowUnixMS: now + 4})
	if err != nil || len(read.RecentEvents) != 0 {
		t.Fatal(fmt.Sprintf("new profile borrowed old observations: %+v %v", read, err))
	}
}
