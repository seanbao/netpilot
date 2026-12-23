package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func assertNoScopeGrantCatalog(t *testing.T, result RuntimeCatalogPlanResult) {
	t.Helper()
	execution := result.BaselineSnapshot.CatalogExecution
	if execution == nil || execution.AutomaticRoutingState != routing.AutomaticRoutingMigrationRequired || len(result.TargetPlans) != 0 {
		t.Fatalf("missing native-delegate migration fence: %+v", execution)
	}
	for _, template := range result.Templates {
		if len(template.OrderedCandidates) != 1 || template.OrderedCandidates[0] != template.OriginalPath ||
			template.Secondary != nil || template.HedgeDelayMS != 0 || !template.OriginalEligible {
			t.Fatalf("observation authorized another exit: %+v", template)
		}
	}
}

func noScopeGrantProfilesEquivalent(before, after map[string]storedProfile) bool {
	// SQLite rehydration may normalize nil/empty omitted parsed slices. Compare
	// all persisted fields and separately the hydrated byte contents (json:-),
	// not those nondurable Go representations.
	a, errA := json.Marshal(before)
	b, errB := json.Marshal(after)
	if errA != nil || errB != nil || !bytes.Equal(a, b) || len(before) != len(after) {
		return false
	}
	for id, saved := range before {
		current, exists := after[id]
		if !exists || saved.Content != current.Content || len(saved.History) != len(current.History) {
			return false
		}
		for i := range saved.History {
			if saved.History[i].BackupContent != current.History[i].BackupContent {
				return false
			}
		}
	}
	return true
}

func TestNoScopeGrantPreservesPolicyIdentityAndDisablesAutomaticProbes(t *testing.T) {
	svc, req, _, _ := runtimeCatalogTestFixture(t)
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	before := cloneStateFile(svc.stateStore().state)
	graph, err := routing.BuildPathGraph(config.Profile, runtimeProfileGraphGeneration(config.Profile.ContentSHA256))
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := routing.CompileCanonicalPolicy(routing.PolicyCompileInput{Graph: graph, RuntimePolicy: config.RuntimePolicy,
		OriginalRulePaths: runtimeOriginalRuleNodePaths(config.Profile), AdaptiveScope: routing.AdaptiveScopeAllRules, EnforcementMode: routing.RouteEnforcementEnforce})
	if err != nil {
		t.Fatal(err)
	}
	wantPolicy, err := routing.CanonicalPolicySHA256(legacy)
	if err != nil {
		t.Fatal(err)
	}
	plans := runtimeCatalogTestBuild(t, svc, req)
	assertNoScopeGrantCatalog(t, plans)
	if plans.BaselineSnapshot.PolicySHA256 != wantPolicy || !reflect.DeepEqual(before.RoutingPolicy, svc.stateStore().state.RoutingPolicy) ||
		!reflect.DeepEqual(before.Profiles, svc.stateStore().state.Profiles) || len(plans.Templates) != 2 {
		t.Fatal("migration changed desired policy/profile or lost native observations")
	}
	for _, host := range []string{"", "a.example", "b.example", "c.example"} {
		decision, err := PlanRuntimePath(model.RuntimePathPlanRequest{RuntimeConfig: runtimeConfigForMutationTest(t, svc, req.ProfileID),
			Host: host, NetworkContext: req.NetworkContext, NowUnixMS: req.NowUnixMS + 1})
		if err != nil || decision.ProbePolicy.Enabled {
			t.Fatalf("ungranted automatic probe for %q: %+v %v", host, decision.ProbePolicy, err)
		}
	}
	if runtimeProbePolicy(nil).Enabled {
		t.Fatal("missing runtime config enabled an automatic probe")
	}
}

// The custom permission is saved, but is not a switch for the legacy global
// reactive-probe queue. It also cannot stand in for an independent TLS hedge.
func TestSavedProbePermissionKeepsLegacyPlannerOff(t *testing.T) {
	for _, hedge := range []bool{false, true} {
		f := newSelectionFixtureWithGrant(t, nil, "balanced", hedge, true)
		t.Cleanup(func() { _ = f.svc.Close() })
		binding := f.lease.Binding()
		if binding.Permissions.ActiveProbe == nil || !*binding.Permissions.ActiveProbe ||
			binding.Permissions.Hedge == nil || *binding.Permissions.Hedge != hedge {
			t.Fatal("probe and handshake permissions must remain independent")
		}
		config := runtimeConfigForMutationTest(t, f.svc, binding.ProfileID)
		net := enhancementCollectionRequest(t, f.svc, binding.ProfileID).NetworkContext
		if !config.RuntimePolicy.Enabled || runtimeProbePolicy(config).Enabled {
			t.Fatal("expected enabled sorting with no global active probing")
		}
		for _, host := range []string{f.query.Target.Identity.Value, "other.example", ""} {
			plan, err := PlanRuntimePath(model.RuntimePathPlanRequest{
				RuntimeConfig: config, Host: host, NetworkContext: net, NowUnixMS: f.clock.Load(),
			})
			if err != nil || plan.ProbePolicy.Enabled {
				t.Fatalf("legacy reactive probe permission escaped the grant for %q: %v", host, err)
			}
		}
	}
}

func TestNoScopeGrantRetainsHistoryAndRejectsLegacyAutomaticPlanCache(t *testing.T) {
	svc, req, _, _ := runtimeCatalogTestFixture(t)
	cold := runtimeCatalogTestBuild(t, svc, req)
	events := []RuntimeTargetEvent{
		runtimeCatalogTestEvent(t, cold, 0, "a.example", "AUTO", "no-grant:failed:1", "failed", req.NowUnixMS+10),
		runtimeCatalogTestEvent(t, cold, 0, "a.example", "AUTO", "no-grant:failed:2", "failed", req.NowUnixMS+20),
	}
	if report := runtimeCatalogTestReport(t, svc, req, req.NowUnixMS+30, events...); report.AcceptedCount != uint32(len(events)) {
		t.Fatal("original-outlet observations were lost", report)
	}
	req.NowUnixMS += 40
	fresh := runtimeCatalogTestBuild(t, svc, req)
	assertNoScopeGrantCatalog(t, fresh)
	store := svc.stateStore()
	before := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
	if before == nil || len(before.ObservedBindings) == 0 || len(before.RecentEvents) == 0 {
		t.Fatal("fixture did not retain actual target observations")
	}
	// An in-process legacy cache entry is not durable user data. Simulate an
	// earlier issuer's automatic payload; the new publisher must not reuse it.
	last := &store.runtimeCatalogIssued[len(store.runtimeCatalogIssued)-1]
	last.Result.BaselineSnapshot.CatalogExecution.AutomaticRoutingState = ""
	last.Result.TargetPlans = []RuntimeCatalogTargetPlan{{TransferTrial: &routing.RouteTransferTrial{IdentitySHA256: "old-trial"}}}
	req.NowUnixMS++
	current := runtimeCatalogTestBuild(t, svc, req)
	assertNoScopeGrantCatalog(t, current)
	if !reflect.DeepEqual(before, store.state.RuntimeTargetLearning) {
		t.Fatal("disabled automatic execution deleted or rewrote retained learning")
	}
}

func TestNoScopeGrantPreservesExplicitTemporaryInstruction(t *testing.T) {
	// Explicit scoped consent does not activate the old global/all_rules
	// automatic publisher or grant the unrelated original DIRECT rule.
	svc, req, port, _ := temporaryScopedFixture(t, nil)
	outcome, use := temporaryScopedUseFixture(t, svc, req, port)
	before := cloneRuntimeTemporaryTargetRoutes(svc.stateStore().state.RuntimeTemporaryTargetRoutes)
	policy := cloneStateFile(svc.stateStore().state).RoutingPolicy
	plans := runtimeCatalogTestBuild(t, svc, RuntimeCatalogPlanRequest{ProfileID: req.ProfileID, CatalogIdentitySHA256: req.Scoped.CatalogIdentitySHA256,
		NowUnixMS: time.Now().UnixMilli(), NetworkContext: enhancementCollectionRequest(t, svc, req.ProfileID).NetworkContext})
	assertNoScopeGrantCatalog(t, plans)
	collection, err := svc.PrepareRuntimeTemporaryTargetScopedCollection(context.Background(), temporaryScopedCollectionRequest(t, svc, req, use.execution))
	if err != nil || !collection.Current() || len(collection.Leases()) != 1 || collection.Leases()[0].Record().RecordID != outcome.TemporaryTargetRoute.RecordID ||
		!reflect.DeepEqual(before, svc.stateStore().state.RuntimeTemporaryTargetRoutes) || !reflect.DeepEqual(policy, svc.stateStore().state.RoutingPolicy) {
		t.Fatal("native delegation revoked a precise current scoped instruction", collection, err)
	}
	other := req.Scoped.Target
	other.Value = "b.example"
	read, err := svc.ReadRuntimeTemporaryTargetRoute(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: req.ProfileID, Target: &other})
	if err != nil || len(read.Records) != 0 || plans.Templates[1].OriginalPath != plans.Templates[1].OrderedCandidates[0] {
		t.Fatal("explicit temporary target widened another original flow", read, err)
	}
}

func TestNoScopeGrantPreservesExplicitPersistentInstruction(t *testing.T) {
	// Independent current persistent consent remains usable through the opaque
	// factory; it must not reactivate the legacy global/all_rules publisher.
	f := currentPersistent(t, nil)
	saved := f.apply(t, 929001).PersistentRepair
	before := cloneRuntimePersistentRepairs(f.svc.stateStore().state.RuntimePersistentRepairs)
	policy := cloneStateFile(f.svc.stateStore().state).RoutingPolicy
	plans := runtimeCatalogTestBuild(t, f.svc, RuntimeCatalogPlanRequest{
		ProfileID: f.req.Context.ProfileID, CatalogIdentitySHA256: f.req.Context.Scoped.CatalogIdentitySHA256,
		NowUnixMS: time.Now().UnixMilli(), NetworkContext: enhancementCollectionRequest(t, f.svc, f.req.Context.ProfileID).NetworkContext,
	})
	assertNoScopeGrantCatalog(t, plans)
	collection := f.execution(t)
	if !collection.Current() || len(collection.Leases()) != 1 || collection.Leases()[0].Record().ID != saved.RecordID ||
		!reflect.DeepEqual(before, f.svc.stateStore().state.RuntimePersistentRepairs) || !reflect.DeepEqual(policy, f.svc.stateStore().state.RoutingPolicy) {
		t.Fatal("automatic migration revoked a reviewed persistent instruction")
	}
	lease := collection.Leases()[0]
	record := lease.Record()
	if !lease.MatchesScope(record.Reviewed.Rule, record.Reviewed.Evidence.Target.Identity, record.Reviewed.Evidence.Target.Address, false) {
		t.Fatal("the actual current factory lost the reviewed positive scope")
	}
	other := record.Reviewed.Evidence.Target.Identity
	other.Value = "b.example"
	if lease.MatchesScope(record.Reviewed.Rule, other, record.Reviewed.Evidence.Target.Address, false) {
		t.Fatal("precise persistent consent widened to an unrelated target")
	}
}

func TestNoScopeGrantCatalogOwnerChangeCannotReviveOldReceipt(t *testing.T) {
	svc, req, reader, admit := runtimeCatalogTestFixture(t)
	old := runtimeCatalogTestBuild(t, svc, req)
	event := runtimeCatalogTestEvent(t, old, 0, "a.example", "AUTO", "no-grant:old-owner", "returned_connection", req.NowUnixMS+10)
	reader.capture.Publication.OwnerEpoch = "rm1:" + strings.Repeat("2", 32) + ":1"
	reader.capture.Publication.NativeEpoch++
	reader.capture.CaptureID = strings.Repeat("2", 32)
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	admit.ExpectedStateVersion, admit.ExpectedOwnerEpoch, admit.NowUnixMS = config.StateVersion, reader.capture.Publication.OwnerEpoch, req.NowUnixMS+20
	accepted, err := svc.AdmitRuntimeRouteCatalog(context.Background(), admit, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.CatalogIdentitySHA256, req.NowUnixMS = accepted.Catalog.IdentitySHA256, req.NowUnixMS+30
	current := runtimeCatalogTestBuild(t, svc, req)
	assertNoScopeGrantCatalog(t, current)
	if current.CatalogIdentitySHA256 == old.CatalogIdentitySHA256 || current.LearningScope.Epoch <= old.LearningScope.Epoch {
		t.Fatal("new owner retained the old observation capability")
	}
	if report := runtimeCatalogTestReport(t, svc, req, req.NowUnixMS+10, event); report.AcceptedCount != 0 || report.RejectedCount != 1 {
		t.Fatal("old owner receipt revived automatic authority", report)
	}
}

func TestNoScopeGrantSQLiteReopenKeepsUserPolicyAndLearningFacts(t *testing.T) {
	directory := t.TempDir()
	store, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	svc, req, reader, admit := runtimeCatalogTestFixtureWithStore(t, store)
	plans := runtimeCatalogTestBuild(t, svc, req)
	event := runtimeCatalogTestEvent(t, plans, 0, "a.example", "AUTO", "no-grant:retained", "returned_connection", req.NowUnixMS+10)
	if report := runtimeCatalogTestReport(t, svc, req, req.NowUnixMS+20, event); report.AcceptedCount != 1 {
		t.Fatal(report)
	}
	before := cloneStateFile(store.state)
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	replacement := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = replacement.Close() })
	if !noScopeGrantProfilesEquivalent(before.Profiles, reopened.state.Profiles) || !reflect.DeepEqual(before.RoutingPolicy, reopened.state.RoutingPolicy) ||
		!reflect.DeepEqual(before.RuntimeTargetLearning, reopened.state.RuntimeTargetLearning) || len(reopened.runtimeCatalogIssued) != 0 {
		t.Fatalf("reopen equality: profiles=%v policy=%v learning=%v processTickets=%d", noScopeGrantProfilesEquivalent(before.Profiles, reopened.state.Profiles), reflect.DeepEqual(before.RoutingPolicy, reopened.state.RoutingPolicy), reflect.DeepEqual(before.RuntimeTargetLearning, reopened.state.RuntimeTargetLearning), len(reopened.runtimeCatalogIssued))
	}
	config := runtimeConfigForMutationTest(t, replacement, req.ProfileID)
	admit.ExpectedStateVersion, admit.NowUnixMS = config.StateVersion, req.NowUnixMS+30
	if _, err := replacement.AdmitRuntimeRouteCatalog(context.Background(), admit, reader); !errors.Is(err, ErrRuntimeCatalogFence) {
		t.Fatalf("reopen fabricated artifact issuance: %v", err)
	}
	prepareTunnelArtifactForTest(t, replacement, req.ProfileID, config.StateVersion)
	accepted, err := replacement.AdmitRuntimeRouteCatalog(context.Background(), admit, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.CatalogIdentitySHA256, req.NowUnixMS = accepted.Catalog.IdentitySHA256, req.NowUnixMS+40
	assertNoScopeGrantCatalog(t, runtimeCatalogTestBuild(t, replacement, req))
	if !reflect.DeepEqual(before.RuntimeTargetLearning, reopened.state.RuntimeTargetLearning) {
		t.Fatal("native delegation discarded persisted observation history")
	}
}
