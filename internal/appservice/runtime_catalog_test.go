package appservice

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	mihomocompiler "github.com/seanbao/netpilot/internal/compiler/mihomo"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const runtimeCatalogTestOwner = "rm1:11111111111111111111111111111111:1"

// This test port is deliberately in-process. Tests supply native facts at this
// trust boundary; none presents a request body as runtime attestation.
type runtimeCatalogTestReader struct {
	capture     RuntimeCatalogCapture
	valid       bool
	validations int
	changeAt    int
}

func (r *runtimeCatalogTestReader) ReadRuntimeRouteCatalog(context.Context) (RuntimeCatalogCapture, error) {
	if !r.valid {
		return RuntimeCatalogCapture{}, ErrRuntimeCatalogSource
	}
	return r.capture, nil
}
func (r *runtimeCatalogTestReader) ValidateRuntimeRouteCatalog(_ context.Context, id string, publication RuntimeCatalogPublication) error {
	r.validations++
	if !r.valid || r.changeAt == r.validations || id != r.capture.CaptureID || publication != r.capture.Publication {
		return ErrRuntimeCatalogSource
	}
	return nil
}

func runtimeCatalogTestFixture(t *testing.T) (*Service, RuntimeCatalogPlanRequest, *runtimeCatalogTestReader, RuntimeCatalogAdmissionRequest) {
	return runtimeCatalogTestFixtureWithStore(t, nil)
}

func runtimeCatalogTestFixtureWithStore(t *testing.T, store *stateStore) (*Service, RuntimeCatalogPlanRequest, *runtimeCatalogTestReader, RuntimeCatalogAdmissionRequest) {
	return runtimeCatalogTestFixtureWithPolicy(t, store, nil)
}

func runtimeCatalogTestFixtureWithPolicy(t *testing.T, store *stateStore, configure func(*Service, *model.Profile)) (*Service, RuntimeCatalogPlanRequest, *runtimeCatalogTestReader, RuntimeCatalogAdmissionRequest) {
	t.Helper()
	if store == nil {
		store = newMemoryStore()
	}
	svc := newServiceWithStore(store)
	t.Cleanup(func() { _ = svc.Close() })
	content := strings.Split(readTunnelArtifactFixture(t), "\nrules:\n")[0] + "\nrules:\n  - DOMAIN,a.example,AUTO\n  - DOMAIN,b.example,DIRECT\n  - DOMAIN,c.example,AUTO\n  - MATCH,REJECT\n"
	profile := saveTunnelArtifactProfile(t, svc, content)
	if configure == nil {
		upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{Enabled: true,
			CandidatePaths: []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}, Strategy: "balanced"})
	} else {
		configure(svc, profile)
	}
	targetReq := RuntimeTargetPlanRequest{ProfileID: profile.ID, NowUnixMS: 1_000_000,
		NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 3, Revision: 2, Transport: "wifi", IPv4Available: true, IPv6Available: true, DNSEpoch: 1, RouteEpoch: 1}}
	config := runtimeConfigForMutationTest(t, svc, profile.ID)
	artifact := prepareTunnelArtifactForTest(t, svc, config.ProfileID, config.StateVersion)
	artifactHash := "sha256:" + artifact.ConfigHash
	reader := &runtimeCatalogTestReader{valid: true, capture: RuntimeCatalogCapture{CaptureID: "11111111111111111111111111111111", Complete: true, RuleObjectCount: 4,
		Publication: RuntimeCatalogPublication{OwnerEpoch: runtimeCatalogTestOwner, ArtifactSHA256: artifactHash,
			NativeEpoch: 2, RuleRevision: "sha256:" + strings.Repeat("c", 64), ProxyRevision: "sha256:" + strings.Repeat("d", 64)},
		Rules: []RuntimeCatalogNativeRule{
			{RuleSpace: "main", RuleIndex: 0, RuleFingerprint: "sha256:" + strings.Repeat("1", 64), ResolutionKind: routing.RuleResolutionConcreteRule,
				OriginalAdapter: "AUTO", AdapterKind: "Selector", AdapterIsGroup: true, Disposition: routing.RouteCatalogRoute, Dependencies: []routing.RouteCatalogDependency{}},
			{RuleSpace: "main", RuleIndex: 1, RuleFingerprint: "sha256:" + strings.Repeat("2", 64), ResolutionKind: routing.RuleResolutionConcreteRule,
				OriginalAdapter: "DIRECT", AdapterKind: "Direct", Disposition: routing.RouteCatalogRoute, Dependencies: []routing.RouteCatalogDependency{}},
			{RuleSpace: "main", RuleIndex: 2, RuleFingerprint: "sha256:" + strings.Repeat("3", 64), ResolutionKind: routing.RuleResolutionConcreteRule,
				OriginalAdapter: "AUTO", AdapterKind: "Selector", AdapterIsGroup: true, Disposition: routing.RouteCatalogRoute, Dependencies: []routing.RouteCatalogDependency{}},
			{RuleSpace: "main", RuleIndex: 3, RuleFingerprint: "sha256:" + strings.Repeat("4", 64), ResolutionKind: routing.RuleResolutionProfileFallback,
				OriginalAdapter: "REJECT", AdapterKind: "Reject", Disposition: routing.RouteCatalogReject, Dependencies: []routing.RouteCatalogDependency{}},
		}}}
	for i, target := range []string{"a.example", "b.example", "c.example"} {
		path := model.PathRef{Type: "proxy_group", Name: "AUTO"}
		if i == 1 {
			path = model.PathRef{Type: "direct"}
		}
		fingerprint, err := mihomocompiler.RuntimeRuleFingerprint("DOMAIN", target, path)
		if err != nil {
			t.Fatal(err)
		}
		reader.capture.Rules[i].RuleFingerprint = fingerprint
	}
	admit := RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: runtimeCatalogTestOwner, ExpectedArtifactSHA256: artifactHash, NowUnixMS: targetReq.NowUnixMS}
	accepted, err := svc.AdmitRuntimeRouteCatalog(context.Background(), admit, reader)
	if err != nil {
		t.Fatal(err)
	}
	return svc, RuntimeCatalogPlanRequest{ProfileID: config.ProfileID, ExpectedStateVersion: accepted.SourceStateVersion,
		CatalogIdentitySHA256: accepted.Catalog.IdentitySHA256, NetworkContext: targetReq.NetworkContext, NowUnixMS: targetReq.NowUnixMS}, reader, admit
}

func runtimeCatalogTestBuild(t *testing.T, svc *Service, req RuntimeCatalogPlanRequest) RuntimeCatalogPlanResult {
	t.Helper()
	req.ExpectedStateVersion = runtimeConfigForMutationTest(t, svc, req.ProfileID).StateVersion
	result, err := svc.BuildRuntimeCatalogRoutePlans(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func runtimeCatalogTestEvent(t *testing.T, plans RuntimeCatalogPlanResult, rowIndex uint32, host, path, attempt, outcome string, now int64) RuntimeTargetEvent {
	t.Helper()
	var row routing.RouteCatalogRule
	for _, candidate := range plans.Catalog.Rules {
		if candidate.RuleSpace == "main" && candidate.RuleIndex == rowIndex {
			row = candidate
			break
		}
	}
	if row.OriginalPath == nil {
		t.Fatal("test event needs routable row")
	}
	template, ok := runtimeCatalogTemplateForOriginal(plans.Templates, *row.OriginalPath)
	if !ok {
		t.Fatal("test event needs original template")
	}
	event := RuntimeTargetEvent{OwnerEpoch: runtimeCatalogTestOwner, SchemaVersion: 1, AttemptID: attempt, Stage: "settled", Host: host,
		HostSource: "explicit", HostConfidence: "observed", DestinationPort: 443, Transport: "tcp", InboundType: "TUN",
		ResolutionKind: string(row.ResolutionKind), ResolutionMode: "rule", RuleFingerprint: row.RuleFingerprint,
		OriginalAdapter: row.ActualAdapter, PlanIdentity: template.IdentitySHA256, PlanGeneration: template.Generation,
		TargetScopeIdentity: plans.LearningScope.IdentitySHA256, TargetScopeEpoch: plans.LearningScope.Epoch,
		CandidateAdapter: path, ActualAdapter: path, StartedUnixNS: now * 1_000_000, EndedUnixNS: (now + 5) * 1_000_000,
		ObservedUnixNS: (now + 6) * 1_000_000, ElapsedNS: 5_000_000, DialOutcome: outcome, Disposition: "winner",
		CatalogIdentitySHA256: plans.CatalogIdentitySHA256, TemplateIdentitySHA256: template.IdentitySHA256,
		RuleSpace: row.RuleSpace, RuleIndex: rowIndex, RuleIndexKnown: true, NativeEpoch: plans.Catalog.Source.NativeEpoch,
		RuleRevision: plans.Catalog.Source.RuleRevision, ProxyRevision: plans.Catalog.Source.ProxyRevision}
	if outcome == "failed" {
		event.Disposition, event.FailureKind, event.ActualAdapter = "failed", "connection_refused", ""
	}
	for _, hot := range plans.TargetPlans {
		if hot.Binding.RuleIndex != nil && *hot.Binding.RuleIndex == rowIndex && hot.Binding.TargetIdentity.Value == host {
			event.PlanIdentity, event.TargetEpoch = hot.PlanIdentitySHA256, hot.Binding.TargetEpoch
			break
		}
	}
	return event
}

func runtimeCatalogTestReport(t *testing.T, svc *Service, req RuntimeCatalogPlanRequest, now int64, events ...RuntimeTargetEvent) RuntimeTargetReportResult {
	t.Helper()
	artifact := "sha256:" + prepareTunnelArtifactForTest(t, svc, req.ProfileID, runtimeConfigForMutationTest(t, svc, req.ProfileID).StateVersion).ConfigHash
	result, err := svc.ReportRuntimeTargetEvidence(context.Background(), RuntimeTargetReportRequest{ExpectedOwnerEpoch: runtimeCatalogTestOwner,
		ProfileID: req.ProfileID, NetworkContext: req.NetworkContext, ArtifactSHA256: artifact, NowUnixMS: now, Events: events})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestRuntimeCatalogColdIssuanceUsesOriginalAndRetainsNoCartesianPairs(t *testing.T) {
	svc, req, _, _ := runtimeCatalogTestFixture(t)
	first := runtimeCatalogTestBuild(t, svc, req)
	if len(first.Templates) != 2 || len(first.TargetPlans) != 0 {
		t.Fatalf("cold decisions = %d/%d", len(first.Templates), len(first.TargetPlans))
	}
	if !first.BaselineSnapshot.DefaultEntryAbsent || !reflect.DeepEqual(first.BaselineSnapshot.DefaultEntry, routing.RoutePlanSnapshotEntry{}) || first.BaselineSnapshot.CatalogExecution == nil {
		t.Fatal("MATCH REJECT was replaced with an executable default")
	}
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	if config.Profile.Rules[len(config.Profile.Rules)-1].Policy != "REJECT" {
		t.Fatal("fixture did not import actual MATCH REJECT")
	}
	if config.AdaptiveRoutingPolicy == nil || config.AdaptiveRoutingPolicy.AdaptiveScope != "all_rules" || config.AdaptiveRoutingPolicy.CanonicalPolicySHA256 != first.BaselineSnapshot.PolicySHA256 {
		t.Fatal("config presentation differs from issued all_rules policy")
	}
	diagnostic, err := PlanRuntimePath(model.RuntimePathPlanRequest{RuntimeConfig: config, NetworkContext: req.NetworkContext, Host: "a.example", NowUnixMS: req.NowUnixMS})
	if err != nil || diagnostic.RoutePlan.PolicySHA256 != first.BaselineSnapshot.PolicySHA256 {
		t.Fatalf("ordinary OP123 differs from all_rules authority: %v", err)
	}
	encoded, err := routing.CanonicalRoutePlanSnapshotBytes(first.BaselineSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := routing.ParseCanonicalRoutePlanSnapshot(encoded)
	if err != nil || !reflect.DeepEqual(parsed, first.BaselineSnapshot) {
		t.Fatalf("catalog-only snapshot round trip: %v", err)
	}
	for _, template := range first.Templates {
		if !template.OriginalEligible || template.OrderedCandidates[0] != template.OriginalPath || template.ReasonCode != routing.RouteColdOriginalPreferred {
			t.Fatalf("lost original baseline: %+v", template)
		}
	}
	req.NowUnixMS += 10
	second := runtimeCatalogTestBuild(t, svc, req)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("idempotent issuance renewed or rewrote bytes")
	}
	first.Templates[0].OrderedCandidates[0].Name = "caller mutation"
	if got := runtimeCatalogTestBuild(t, svc, req); !reflect.DeepEqual(second, got) {
		t.Fatal("caller mutated issuance registry")
	}
	oldReq := RuntimeTargetPlanRequest{ProfileID: req.ProfileID, NetworkContext: req.NetworkContext, ArtifactSHA256: runtimeTargetArtifact, NowUnixMS: req.NowUnixMS}
	if _, err := svc.BuildTargetAwareRuntimeRoutePlanSnapshot(context.Background(), oldReq); !errors.Is(err, ErrRuntimeCatalogFence) {
		t.Fatalf("legacy publisher replaced all_rules: %v", err)
	}
}

func TestRuntimeCatalogFixedOperationsAndPendingCandidatesPreserveOriginalRows(t *testing.T) {
	for _, fixed := range []bool{true, false} {
		t.Run(fmt.Sprint(fixed), func(t *testing.T) {
			svc, req, reader, admit := runtimeCatalogTestFixture(t)
			originalRules := append([]RuntimeCatalogNativeRule(nil), reader.capture.Rules...)
			originalArtifact := reader.capture.Publication.ArtifactSHA256
			overlay := model.RuleOverlay{Enabled: true, Kind: "DOMAIN", Value: "locked.example", CandidatePaths: []model.PathRef{{Type: "proxy_group", Name: "AUTO"}}}
			if fixed {
				overlay.CandidatePaths = nil
				overlay.FixedPath = &model.PathRef{Type: "proxy_group", Name: "AUTO"}
			}
			config, _ := createRuleOverlayForTest(t, svc, req.ProfileID, overlay)
			artifact := prepareTunnelArtifactForTest(t, svc, req.ProfileID, config.StateVersion)
			if "sha256:"+artifact.ConfigHash != originalArtifact {
				t.Fatal("independent operation changed original native rule bytes")
			}
			reader.capture.Publication.ArtifactSHA256 = "sha256:" + artifact.ConfigHash
			reader.capture.Publication.NativeEpoch += 2
			fp, err := mihomocompiler.RuntimeRuleFingerprint("DOMAIN", "locked.example", model.PathRef{Type: "proxy_group", Name: "AUTO"})
			if err != nil {
				t.Fatal(err)
			}
			// Native captures contain actual loaded YAML rules, never fabricated
			// overlay rows. Fixed operations are independently bound after match;
			// candidate preferences carry no automatic execution permission.
			admit.ExpectedStateVersion, admit.ExpectedConfigurationRevision = config.StateVersion, config.ConfigurationRevision
			admit.ExpectedArtifactSHA256 = reader.capture.Publication.ArtifactSHA256
			accepted, err := svc.AdmitRuntimeRouteCatalog(context.Background(), admit, reader)
			if err != nil {
				t.Fatal(err)
			}
			req.ExpectedStateVersion, req.CatalogIdentitySHA256 = accepted.SourceStateVersion, accepted.Catalog.IdentitySHA256
			plans := runtimeCatalogTestBuild(t, svc, req)
			if len(plans.ExcludedBindings) != 0 || len(plans.BaselineSnapshot.Entries) != 0 ||
				!reflect.DeepEqual(reader.capture.Rules, originalRules) || len(plans.Catalog.Rules) != 4 || len(plans.TargetPlans) != 0 {
				t.Fatal("operation fabricated original rules or borrowed an automatic scoped plan")
			}
			operations := plans.BaselineSnapshot.CatalogExecution.FixedRouteOperations
			if fixed {
				if operations == nil || len(operations.Entries) != 1 || operations.Entries[0].MatchKey.Value != "locked.example" || operations.Entries[0].RecordID == "" {
					t.Fatal("retained explicit fixed operation was lost")
				}
			} else if operations != nil {
				t.Fatal("pending candidate became a fixed operation")
			}
			event := runtimeCatalogTestEvent(t, plans, 0, "locked.example", "AUTO", "locked:1", "returned_connection", 1_000_010)
			event.RuleIndex, event.RuleFingerprint = 4, fp // deliberately unbound, not an original native row
			if got := runtimeCatalogTestReport(t, svc, req, 1_000_020, event); got.RejectedCount != 1 {
				t.Fatal("overlay borrowed ordinary template", got)
			}
		})
	}
}

func TestRuntimeCatalogChangedConfigurationCannotReuseActuallyLoadedOldArtifact(t *testing.T) {
	svc, req, reader, admit := runtimeCatalogTestFixture(t)
	oldArtifact := reader.capture.Publication.ArtifactSHA256
	// Change actual imported YAML, not a post-match fixed operation that now
	// deliberately leaves original native rule bytes intact. The same real
	// artifact/configuration fence and loaded-artifact assertions remain.
	before := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	hash := before.Profile.ContentSHA256
	content := strings.Split(readTunnelArtifactFixture(t), "\nrules:\n")[0] + "\nrules:\n  - DOMAIN,changed.example,AUTO\n  - DOMAIN,b.example,DIRECT\n  - DOMAIN,c.example,AUTO\n  - MATCH,REJECT\n"
	if _, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{ProfileID: &req.ProfileID, ExpectedProfileContentSHA256: &hash, SourceName: before.Profile.SourceName, Content: content}); err != nil {
		t.Fatal(err)
	}
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	admit.ExpectedStateVersion, admit.ExpectedConfigurationRevision = config.StateVersion, config.ConfigurationRevision
	if _, err := svc.AdmitRuntimeRouteCatalog(context.Background(), admit, reader); !errors.Is(err, ErrRuntimeCatalogFence) {
		t.Fatalf("new config borrowed old native artifact: %v", err)
	}
	newArtifact := prepareTunnelArtifactForTest(t, svc, req.ProfileID, config.StateVersion)
	if "sha256:"+newArtifact.ConfigHash == oldArtifact {
		t.Fatal("test did not change actual compiled rules")
	}
	if _, err := svc.AdmitRuntimeRouteCatalog(context.Background(), admit, reader); !errors.Is(err, ErrRuntimeCatalogFence) {
		t.Fatalf("issuing different bytes relabelled loaded artifact: %v", err)
	}
	reader.capture.Publication.ArtifactSHA256 = "sha256:" + newArtifact.ConfigHash
	reader.capture.Publication.NativeEpoch += 2
	admit.ExpectedArtifactSHA256 = reader.capture.Publication.ArtifactSHA256
	if _, err := svc.AdmitRuntimeRouteCatalog(context.Background(), admit, reader); err != nil {
		t.Fatalf("actual new artifact rejected: %v", err)
	}
}

func TestRuntimeCatalogSQLitePersistsSparseFactsButRecoveryRequiresRealArtifactIssuance(t *testing.T) {
	scopedMigrationSQLiteSparseRecovery(t)
}

func TestRuntimeCatalogTargetClearRemovesOnlyItsBindingsAndRejectsOldColdTicket(t *testing.T) {
	scopedMigrationExactTargetClear(t)
}

func TestRuntimeCatalogNewCaptureSamePublicationPreservesLearning(t *testing.T) {
	scopedMigrationSamePublicationReadCapture(t)
}

func TestRuntimeCatalogNativePublicationWithOnlyRejectIssuesNoExecutableDefault(t *testing.T) {
	svc, req, reader, admit := runtimeCatalogTestFixture(t)
	reader.capture.Rules = []RuntimeCatalogNativeRule{reader.capture.Rules[3]}
	reader.capture.Rules[0].RuleIndex = 0
	reader.capture.RuleObjectCount = 1
	reader.capture.Publication.NativeEpoch += 2
	accepted, err := svc.AdmitRuntimeRouteCatalog(context.Background(), admit, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.ExpectedStateVersion, req.CatalogIdentitySHA256 = accepted.SourceStateVersion, accepted.Catalog.IdentitySHA256
	plans := runtimeCatalogTestBuild(t, svc, req)
	if len(plans.Templates) != 0 || len(plans.TargetPlans) != 0 || routing.RoutePlanSnapshotPlanCount(plans.BaselineSnapshot) != 0 || !plans.BaselineSnapshot.DefaultEntryAbsent || plans.BaselineSnapshot.CatalogExecution.ValidUntilUnixMS <= req.NowUnixMS {
		t.Fatal("reject-only native publication created authority or lacked honest validity")
	}
	if _, err := routing.CanonicalRoutePlanSnapshotBytes(plans.BaselineSnapshot); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeCatalogHotHysteresisCannotCarryGlobalPriorOrExpiredTargetEvidence(t *testing.T) {
	// Current authority is public scoped consent plus opaque actual adoption,
	// not a catalog DTO/global named-path prior. These are explicit assertion
	// reuses of the strong current positive and original-window/scope fences.
	t.Run("actual-returned-counterfactual", TestScopedSelectionOnlyActualAdoptionProvidesCanonicalHysteresis)
	t.Run("unknown-confirmed-failure-exact-expiry", TestScopedSelectionCurrentFiltersExitAfterConfirmedFailureAndExpiry)
	t.Run("no-intent-or-foreign-flow-prior", TestScopedSelectionRejectsLiteralForeignFlowChainAndWrongLane)
	t.Run("target-dns-generation-clear-fences", TestScopedSelectionClearAndActualGenerationChangeCannotRevive)
	t.Run("revoke-publication-rule-port-family", TestScopedSelectionRevokeAndChangedNativeSourceDoNotBorrowOldHistory)
}

func TestRuntimeCatalogDefaultPolicyKeepsHealthyOriginalNodeInsideGroup(t *testing.T) {
	svc := newServiceWithStore(newMemoryStore())
	defer svc.Close()
	content := strings.Split(readTunnelArtifactFixture(t), "\nrules:\n")[0] + "\nrules:\n  - DOMAIN,a.example,demo-ss-1\n  - MATCH,REJECT\n"
	profile := saveTunnelArtifactProfile(t, svc, content)
	config := runtimeConfigForMutationTest(t, svc, profile.ID)
	artifact := prepareTunnelArtifactForTest(t, svc, profile.ID, config.StateVersion)
	fingerprint, err := mihomocompiler.RuntimeRuleFingerprint("DOMAIN", "a.example", model.PathRef{Type: "node", Name: "demo-ss-1"})
	if err != nil {
		t.Fatal(err)
	}
	reader := &runtimeCatalogTestReader{valid: true, capture: RuntimeCatalogCapture{CaptureID: "11111111111111111111111111111111", Complete: true, RuleObjectCount: 2,
		Publication: RuntimeCatalogPublication{OwnerEpoch: runtimeCatalogTestOwner, ArtifactSHA256: "sha256:" + artifact.ConfigHash, NativeEpoch: 2, RuleRevision: "sha256:" + strings.Repeat("c", 64), ProxyRevision: "sha256:" + strings.Repeat("d", 64)},
		Rules: []RuntimeCatalogNativeRule{
			{RuleSpace: "main", RuleIndex: 0, RuleFingerprint: fingerprint, ResolutionKind: routing.RuleResolutionConcreteRule, OriginalAdapter: "demo-ss-1", AdapterKind: "Shadowsocks", Disposition: routing.RouteCatalogRoute, Dependencies: []routing.RouteCatalogDependency{}},
			{RuleSpace: "main", RuleIndex: 1, RuleFingerprint: "sha256:" + strings.Repeat("4", 64), ResolutionKind: routing.RuleResolutionProfileFallback, OriginalAdapter: "REJECT", AdapterKind: "Reject", Disposition: routing.RouteCatalogReject, Dependencies: []routing.RouteCatalogDependency{}},
		}}}
	accepted, err := svc.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: profile.ID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: runtimeCatalogTestOwner, ExpectedArtifactSHA256: reader.capture.Publication.ArtifactSHA256, NowUnixMS: 1_000_000}, reader)
	if err != nil {
		t.Fatal(err)
	}
	result := runtimeCatalogTestBuild(t, svc, RuntimeCatalogPlanRequest{ProfileID: profile.ID, ExpectedStateVersion: accepted.SourceStateVersion, CatalogIdentitySHA256: accepted.Catalog.IdentitySHA256, NowUnixMS: 1_000_000,
		NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 3, Revision: 2, Transport: "wifi", IPv4Available: true, IPv6Available: true, DNSEpoch: 1, RouteEpoch: 1}})
	if len(result.Templates) != 1 || !result.Templates[0].OriginalEligible || result.Templates[0].OrderedCandidates[0].Name != "demo-ss-1" || result.Templates[0].OrderedCandidates[0].Type != routing.PathTypeNode {
		t.Fatal("default policy erased an original rule node because it belonged to a group")
	}
	group, member := false, false
	for _, path := range result.Templates[0].Candidates {
		group = group || path.Type == routing.PathTypeProxyGroup && path.Name == "AUTO"
		member = member || path.Type == routing.PathTypeNode && path.Name == "demo-ss-1"
	}
	if !group || !member {
		t.Fatal("group route or separately allowed original node disappeared")
	}
}

func TestRuntimeCatalogColdReportBuildsOnlyActuallyObservedRuleTargetPairs(t *testing.T) {
	// Public exact RULE reviews and confirmation issue the two opaque leases.
	// Four trusted native facts enter the actual current learner; raw catalog
	// epochs or global PathRef names grant no enhanced execution authority.
	f := scopedCatalogMigrationNew(t, nil, 0, 1)
	before := cloneStateFile(f.svc.stateStore().state)
	witnesses := []RuntimeEnhancementTargetOutcomeWitness{}
	for _, sample := range []struct {
		ordinal uint32
		id      string
		kind    string
		branch  int
	}{{0, "cold-a:1", "adapter_error", 0}, {0, "cold-a:2", "adapter_error", 0},
		{0, "cold-a:3", "transport_closed", 1}, {1, "cold-b:1", "transport_closed", 0}} {
		q := f.queries[sample.ordinal]
		at := time.Now().UnixMilli()
		facts := RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[sample.branch].Identity,
			AttemptID: sample.id, Kind: sample.kind, StartedAtUnixMS: at, ObservedAtUnixMS: at}
		if sample.kind == "adapter_error" {
			facts.ErrorKind = "connection_refused"
		} else {
			facts.UploadBytes, facts.DownloadBytes = 7, 11
		}
		witnesses = append(witnesses, &enhancementLearningTestWitness{lease: f.leases[sample.ordinal], current: true, facts: facts})
	}
	got, err := f.learner.Ingest(context.Background(), witnesses)
	if err != nil || got.Accepted != 4 || got.Ignored != 0 {
		t.Fatal("four actual scoped cold receipts were not admitted", got, err)
	}
	read, err := f.svc.ReadRuntimeEnhancementTargetCache(context.Background(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.profile, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(read.Entries) != 2 {
		t.Fatal("actual cold pairs were lost or expanded", read, err)
	}
	for _, entry := range read.Entries {
		ordinal := entry.Source.BindingOrdinal
		lease := f.leases[ordinal]
		if lease == nil || entry.Target != f.queries[ordinal].Target.Identity || entry.RecordID != lease.Binding().RecordID ||
			entry.Source.RuleFingerprint != f.queries[ordinal].RuleFingerprint || ordinal == 2 {
			t.Fatal("another row or target borrowed native evidence", entry)
		}
	}
	_, plan := f.rank(t, 0)
	if plan.OrderedCandidateIdentities[0] != f.queries[0].Candidates[1].Identity || plan.Plan.Primary.Type != routing.PathTypeDirect {
		t.Fatal("confirmed failures did not select the explicitly permitted direct branch", plan)
	}
	_, other := f.rank(t, 1)
	if other.OrderedCandidateIdentities[0] != f.queries[1].Candidates[0].Identity {
		t.Fatal("unrelated original DIRECT pair was affected", other)
	}
	hot := f.ingest(t, 0, "hot-a:4", "transport_closed", 1)
	raw := cloneRuntimeEnhancementTargetCacheState(f.svc.stateStore().state.RuntimeScopedTargetCache)
	duplicate := &enhancementLearningTestWitness{lease: f.leases[0], current: true, facts: hot}
	// Accepted acknowledges authenticated custody; the current typed API does
	// not expose the old raw-event DuplicateCount. Assert actual retained facts
	// and their original sample windows/epochs, rather than inventing that arm.
	if result, err := f.learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{duplicate}); err != nil || result.Accepted != 1 || result.Ignored != 0 {
		t.Fatal("authenticated exact replay lost its acknowledgment", result, err)
	}
	afterReplay := f.svc.stateStore().state.RuntimeScopedTargetCache
	if len(afterReplay.Entries) != len(raw.Entries) {
		t.Fatal("duplicate expanded the sparse pair set")
	}
	for i, entry := range raw.Entries {
		after := afterReplay.Entries[i]
		if !reflect.DeepEqual(entry.Key, after.Key) || !reflect.DeepEqual(entry.Snapshot.Records, after.Snapshot.Records) ||
			entry.Snapshot.ScopeEpoch != after.Snapshot.ScopeEpoch || entry.Snapshot.NextTargetEpoch != after.Snapshot.NextTargetEpoch ||
			len(entry.Snapshot.Leases) != len(after.Snapshot.Leases) {
			t.Fatal("duplicate changed actual events, summary deadlines or target epochs")
		}
		for j, lease := range entry.Snapshot.Leases {
			if lease.Epoch != after.Snapshot.Leases[j].Epoch || lease.IssuedAtUnixMS != after.Snapshot.Leases[j].IssuedAtUnixMS || lease.Target != after.Snapshot.Leases[j].Target {
				t.Fatal("duplicate renewed an original target admission")
			}
		}
	}
	foreign := *(witnesses[2].(*enhancementLearningTestWitness))
	foreign.facts.AttemptID = "unobserved-c:1"
	foreign.facts.Query.Target.Identity.Value = "c.example"
	foreign.facts.Query.BindingOrdinal = 2
	foreign.facts.Query.RuleFingerprint = f.reader.runtimeCatalogTestReader.capture.Rules[2].RuleFingerprint
	if result, err := f.learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&foreign}); err != nil || result.Accepted != 0 || result.Ignored != 1 {
		t.Fatal("unobserved same-group rule borrowed another explicit permission", result, err)
	}
	if len(f.svc.stateStore().state.RuntimeScopedTargetCache.Entries) != 2 || !reflect.DeepEqual(before.Profiles, f.svc.stateStore().state.Profiles) ||
		!reflect.DeepEqual(before.RuntimeTargetLearning, f.svc.stateStore().state.RuntimeTargetLearning) {
		t.Fatal("current scoped learning became Cartesian or rewrote original history/configuration")
	}
}

func TestRuntimeCatalogReportsRequireIssuedActualRowSourceAndPath(t *testing.T) {
	mutations := map[string]func(*RuntimeTargetEvent){
		"missing catalog":            func(e *RuntimeTargetEvent) { e.CatalogIdentitySHA256 = "" },
		"forged template":            func(e *RuntimeTargetEvent) { e.TemplateIdentitySHA256 = "sha256:" + strings.Repeat("e", 64) },
		"template as plan mismatch":  func(e *RuntimeTargetEvent) { e.PlanIdentity = "sha256:" + strings.Repeat("e", 64) },
		"missing actual index":       func(e *RuntimeTargetEvent) { e.RuleIndexKnown = false },
		"unmatched row":              func(e *RuntimeTargetEvent) { e.RuleIndex = 2 },
		"subtable collision":         func(e *RuntimeTargetEvent) { e.RuleSpace = "sub:wrong" },
		"unknown original":           func(e *RuntimeTargetEvent) { e.OriginalAdapter = "DIRECT" },
		"foreign candidate":          func(e *RuntimeTargetEvent) { e.CandidateAdapter = "node-not-authorized" },
		"provider changed":           func(e *RuntimeTargetEvent) { e.RuleRevision = "sha256:" + strings.Repeat("e", 64) },
		"native publication changed": func(e *RuntimeTargetEvent) { e.NativeEpoch++ },
		"managed outcome":            func(e *RuntimeTargetEvent) { e.ResolutionKind = "special_proxy" },
		"selected reject":            func(e *RuntimeTargetEvent) { e.ActualAdapter = "REJECT" },
		"selected managed chain":     func(e *RuntimeTargetEvent) { e.AdapterChain = []string{"AUTO", "PASS"} },
		"local service":              func(e *RuntimeTargetEvent) { e.Host = "router.local" },
		"resolved private service":   func(e *RuntimeTargetEvent) { e.DestinationIP = "192.168.1.1" },
		"fake original resolved private service": func(e *RuntimeTargetEvent) {
			e.DestinationIsFakeIP = true
			e.OriginalIP = "198.18.0.2"
			e.DestinationIP = "192.168.1.1"
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			svc, req, _, _ := runtimeCatalogTestFixture(t)
			plans := runtimeCatalogTestBuild(t, svc, req)
			event := runtimeCatalogTestEvent(t, plans, 0, "a.example", "AUTO", "a:1", "returned_connection", 1_000_010)
			mutate(&event)
			if got := runtimeCatalogTestReport(t, svc, req, 1_000_020, event); got.RejectedCount != 1 || got.AcceptedCount != 0 {
				t.Fatalf("forgery accepted: %+v", got)
			}
			if len(svc.stateStore().state.RuntimeTargetLearning.ObservedBindings) != 0 {
				t.Fatal("rejection mutated sparse bindings")
			}
		})
	}
}

func TestRuntimeCatalogProviderChangeRevokesTicketsAndAdvancesLearningEpoch(t *testing.T) {
	svc, req, reader, admit := runtimeCatalogTestFixture(t)
	plans := runtimeCatalogTestBuild(t, svc, req)
	event := runtimeCatalogTestEvent(t, plans, 0, "a.example", "AUTO", "a:1", "returned_connection", 1_000_010)
	if got := runtimeCatalogTestReport(t, svc, req, 1_000_020, event); got.AcceptedCount != 1 {
		t.Fatal(got)
	}
	reader.capture.Publication.NativeEpoch += 2
	reader.capture.Publication.ProxyRevision = "sha256:" + strings.Repeat("e", 64)
	req.NowUnixMS = 1_000_030
	req.ExpectedStateVersion = runtimeConfigForMutationTest(t, svc, req.ProfileID).StateVersion
	if _, err := svc.BuildRuntimeCatalogRoutePlans(context.Background(), req); !errors.Is(err, ErrRuntimeCatalogSource) {
		t.Fatalf("stale native catalog accepted: %v", err)
	}
	if len(svc.stateStore().runtimeCatalogIssued) != 0 {
		t.Fatal("source change left executable tickets")
	}
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	admit.ExpectedStateVersion, admit.NowUnixMS = config.StateVersion, req.NowUnixMS
	accepted, err := svc.AdmitRuntimeRouteCatalog(context.Background(), admit, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.CatalogIdentitySHA256, req.ExpectedStateVersion = accepted.Catalog.IdentitySHA256, accepted.SourceStateVersion
	updated := runtimeCatalogTestBuild(t, svc, req)
	if updated.LearningScope.Epoch <= plans.LearningScope.Epoch || len(updated.TargetPlans) != 0 || updated.CatalogIdentitySHA256 == plans.CatalogIdentitySHA256 {
		t.Fatal("catalog update revived previous facts")
	}
	if got := runtimeCatalogTestReport(t, svc, req, 1_000_040, event); got.RejectedCount != 1 {
		t.Fatal(got)
	}
}

func TestRuntimeCatalogAdmissionRefusesChangingCaptureAndUntrustedRequestLabels(t *testing.T) {
	for _, mode := range []string{"last validate", "artifact", "configuration", "state", "incomplete", "capacity", "missing reader"} {
		t.Run(mode, func(t *testing.T) {
			svc, _, reader, admit := runtimeCatalogTestFixture(t)
			before := svc.stateStore().runtimeCatalogAccepted
			switch mode {
			case "last validate":
				reader.changeAt = reader.validations + 2
			case "artifact":
				admit.ExpectedArtifactSHA256 = "sha256:" + strings.Repeat("e", 64)
			case "configuration":
				admit.ExpectedConfigurationRevision = "sha256:" + strings.Repeat("e", 64)
			case "state":
				admit.ExpectedStateVersion.Generation++
			case "incomplete":
				reader.capture.Complete = false
			case "capacity":
				reader.capture.RuleObjectCount = routing.MaxRouteCatalogRules + 1
			}
			var port RuntimeCatalogReader = reader
			if mode == "missing reader" {
				port = nil
			}
			if _, err := svc.AdmitRuntimeRouteCatalog(context.Background(), admit, port); err == nil {
				t.Fatal("invalid catalog admission succeeded")
			}
			if svc.stateStore().runtimeCatalogAccepted != before {
				t.Fatal("rejected capture replaced accepted catalog")
			}
		})
	}
}

func TestRuntimeCatalogActualSUBRuleVariantsAndUnavailableDependenciesStayDistinct(t *testing.T) {
	svc, req, reader, admit := runtimeCatalogTestFixture(t)
	reader.capture.Rules = append(reader.capture.Rules, RuntimeCatalogNativeRule{RuleSpace: "sub:business", RuleIndex: 0, RuleFingerprint: "sha256:" + strings.Repeat("5", 64),
		ResolutionKind: routing.RuleResolutionConcreteRule, OriginalAdapter: "DIRECT", AdapterKind: "Direct", Disposition: routing.RouteCatalogRoute,
		Dependencies: []routing.RouteCatalogDependency{{Kind: routing.RouteDependencyRuleProvider, Name: "pending", Available: false}}})
	reader.capture.RuleObjectCount++
	reader.capture.Publication.NativeEpoch += 2
	accepted, err := svc.AdmitRuntimeRouteCatalog(context.Background(), admit, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.CatalogIdentitySHA256, req.ExpectedStateVersion = accepted.Catalog.IdentitySHA256, accepted.SourceStateVersion
	plans := runtimeCatalogTestBuild(t, svc, req)
	event := runtimeCatalogTestEvent(t, plans, 1, "a.example", "DIRECT", "sub:1", "returned_connection", 1_000_010)
	index := uint32(0)
	event.RuleSpace, event.RuleIndex, event.RuleFingerprint = "sub:business", index, "sha256:"+strings.Repeat("5", 64)
	if got := runtimeCatalogTestReport(t, svc, req, 1_000_020, event); got.RejectedCount != 1 {
		t.Fatal(got)
	}
	if len(plans.Catalog.Rules) != 5 || plans.Catalog.RuleObjectCount != 5 {
		t.Fatal("unavailable real rule disappeared")
	}
}

func TestRuntimeCatalogBindingCapacityDoesNotPartiallyLearnRejectedEvent(t *testing.T) {
	svc, req, _, _ := runtimeCatalogTestFixture(t)
	plans := runtimeCatalogTestBuild(t, svc, req)
	event := runtimeCatalogTestEvent(t, plans, 0, "a.example", "AUTO", "a:1", "returned_connection", 1_000_010)
	if got := runtimeCatalogTestReport(t, svc, req, 1_000_020, event); got.AcceptedCount != 1 {
		t.Fatal(got)
	}
	learning := svc.stateStore().state.RuntimeTargetLearning
	original := learning.ObservedBindings[0]
	learning.ObservedBindings = nil
	for i := 0; i < routing.MaxRouteObservedBindings; i++ {
		binding := original
		binding.RuleFingerprint = fmt.Sprintf("sha256:%064x", i+100)
		learning.ObservedBindings = append(learning.ObservedBindings, binding)
	}
	before := cloneRuntimeTargetLearning(learning)
	event = runtimeCatalogTestEvent(t, plans, 1, "b.example", "DIRECT", "b:1", "returned_connection", 1_000_030)
	got := runtimeCatalogTestReport(t, svc, req, 1_000_040, event)
	if got.RejectedCount != 1 || got.Receipts[0].ReasonCode != "catalog_binding_fence_or_capacity" || !reflect.DeepEqual(before, svc.stateStore().state.RuntimeTargetLearning) {
		t.Fatalf("capacity partially learned event: %+v", got)
	}
}
