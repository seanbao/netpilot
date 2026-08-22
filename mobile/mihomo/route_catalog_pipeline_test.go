package mihomo

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	nativeconfig "github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
	"google.golang.org/protobuf/proto"
)

const catalogPipelineYAML = `mode: rule
proxies:
  - name: test-node
    type: ss
    server: example.invalid
    port: 8388
    cipher: aes-128-gcm
    password: fixture-only
proxy-groups:
  - name: AUTO
    type: select
    proxies: [test-node]
rules:
  - DOMAIN,a.example,AUTO
  - DOMAIN,b.example,DIRECT
  - DOMAIN,c.example,AUTO
  - MATCH,REJECT
`

// This host integration uses the real importer, artifact issuer, native YAML
// parser/catalog reader, binary OP133, canonical installer and selector. The
// retained TUN object is a lifecycle fixture; this test makes no Android or
// actual socket/download claim.
func TestCatalogPipelineRealCoreControlInstallsConcreteRulesWithRejectDefault(t *testing.T) {
	testScopedCatalogRealPipeline(t)
}

func TestCatalogPipelineCoreTrialContractUsesPersistentNativeBudget(t *testing.T) {
	testScopedCatalogDefaultTransferNativeTrial(t, "persistent-budget")
}

func TestCatalogPipelineDefaultTransferSamplesIssueNativeTrialWithoutEditingPlan(t *testing.T) {
	testScopedCatalogDefaultTransferNativeTrial(t, "default")
}

func TestCatalogPipelineTransferGuardChecksActualDialMember(t *testing.T) {
	testScopedCatalogActualDialMemberGuard(t)
}

func TestCatalogPipelineExpiredTargetKeepsOriginalRuleBinding(t *testing.T) {
	testScopedCatalogNaturalTargetExpiry(t)
}

func testCatalogPipeline(t *testing.T, trialMode string) {
	transferTrial := trialMode == "explicit" || trialMode == "default" || trialMode == "path_guard"
	catalogReadFixture(t, 0)
	oldOwner := currentRouteAuthorityOwner.Load()
	oldSnapshot := installedRoutePlanSnapshot.Load()
	// Each fixture is a fresh simulated process even when it reuses a textual
	// owner ID. Restore the independent fence as well as the installed pointer.
	isolateTemporaryTargetNativeFence(t)
	t.Cleanup(func() { currentRouteAuthorityOwner.Store(oldOwner); installedRoutePlanSnapshot.Store(oldSnapshot) })
	installedRoutePlanSnapshot.Store(nil)
	svc := appservice.New()
	t.Cleanup(func() { _ = svc.Close() })
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "catalog-pipeline.yaml", Content: catalogPipelineYAML})
	if err != nil {
		t.Fatal(err)
	}
	config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	truth := true
	artifact, err := svc.PrepareTunnelArtifact(context.Background(), model.PrepareTunnelArtifactRequest{ProfileID: profile.ID, MinimumStateVersion: config.StateVersion,
		Target: model.TunnelArtifactTargetMihomo, SmartRouting: &truth, HostExecutionCapability: &model.TunnelArtifactHostExecutionCapability{
			CapabilityID: "netpilot.android.mihomo", Revision: 1, Platform: model.HostPlatformAndroid, IngressMode: model.TunnelArtifactIngressModeTun,
			Tun:                      &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000, DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack, DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &truth, StrictRoute: &truth, Stack: "system"},
			RouteAutoDetectInterface: &truth, RuleSetPolicy: model.TunnelArtifactRuleSetPolicyEngineManagedRemote, OwnerRuleResolution: model.TunnelArtifactOwnerRuleResolutionUnavailable}})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := nativeconfig.Parse([]byte(artifact.ConfigYAML))
	if err != nil {
		t.Fatal(err)
	}
	tunnel.UpdateProxies(parsed.Proxies, parsed.Providers)
	tunnel.UpdateRules(parsed.Rules, parsed.SubRules, parsed.RuleProviders)
	operations.Lock()
	noteDNSLoadedArtifact(artifact.ConfigYAML)
	operations.Unlock()
	owner := "rm1:" + strings.Repeat("c", 32) + ":1"
	if _, err := BindRouteAuthorityOwnerJSON(owner, "sha256:"+artifact.ConfigHash); err != nil {
		t.Fatal(err)
	}
	// Controlled event times remain in the past so the production read-only
	// context resolver can use its real clock without a test-only time override.
	now := time.Now().UTC().Truncate(time.Millisecond).Add(-time.Second)
	if trialMode == "default" || trialMode == "path_guard" {
		now = now.Add(-4 * time.Second)
	}
	build := func() routing.RoutePlanSnapshot {
		t.Helper()
		config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
		if err != nil {
			t.Fatal(err)
		}
		reader := runtimecatalog.NewReader(runtimecatalog.NativePort{Owner: RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON, Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON})
		executor := controlv1.NewExecutor(svc)
		executor.Now = func() time.Time { return now }
		executor.RuntimeCatalogReader = reader
		version := &contractv1.StateVersion{Lineage: config.StateVersion.Lineage, Generation: config.StateVersion.Generation}
		request := &contractv1.BuildRoutePlanSnapshotRequest{ArtifactSha256: "sha256:" + artifact.ConfigHash, Context: &contractv1.RuntimePathPlanningContext{ProfileId: profile.ID, ExpectedStateVersion: version,
			NetworkContext: &contractv1.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: 7, Revision: 3, Transport: contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI, Ipv4Available: true, DnsEpoch: 3, RouteEpoch: 3}}}
		protocol, fingerprint, id, deadline := contractv1.ProtocolVersion, contractv1.SchemaFingerprint, "catalog-pipeline", now.Add(time.Minute).UnixMilli()
		envelope := &contractv1.RequestEnvelope{ProtocolVersion: &protocol, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline,
			Request: &contractv1.RequestEnvelope_Execute{Execute: &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: request}}}}
		input, err := proto.Marshal(envelope)
		if err != nil {
			t.Fatal(err)
		}
		var response contractv1.ResponseEnvelope
		if err := proto.Unmarshal(executor.Execute(context.Background(), input), &response); err != nil {
			t.Fatal(err)
		}
		if response.GetError() != nil {
			t.Fatalf("OP133 actual composition: %v", response.GetError())
		}
		built := response.GetExecute().GetBuildRoutePlanSnapshot()
		snapshot, err := routing.ParseCanonicalRoutePlanSnapshot(built.GetCanonicalSnapshotJson())
		if err != nil {
			t.Fatal(err)
		}
		if trialMode == "expiry" {
			_, err = installRoutePlanSnapshotForOwnerAt(string(built.GetCanonicalSnapshotJson()), owner, now.UnixMilli())
		} else {
			_, err = InstallRoutePlanSnapshotForOwnerJSON(string(built.GetCanonicalSnapshotJson()), owner)
		}
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	snapshot := build()
	if !snapshot.DefaultEntryAbsent || snapshot.CatalogExecution == nil || len(snapshot.CatalogExecution.Templates) != 2 {
		t.Fatalf("missing unified rules: %+v", snapshot.CatalogExecution)
	}
	operations.Lock()
	header := currentRouteAuthorityRead.header
	operations.Unlock()
	pageRaw, err := ReadRouteAuthorityCatalogPageJSON(header.CaptureID, 0)
	if err != nil {
		t.Fatal(err)
	}
	var page routeAuthorityReadPage
	if err := json.Unmarshal([]byte(pageRaw), &page); err != nil {
		t.Fatal(err)
	}
	resolutions := make(map[string]tunnel.RouteResolution)
	for _, raw := range page.Rows {
		var row tunnel.RouteAuthorityRule
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		resolution := tunnel.RouteResolution{SchemaVersion: 1, AuthoritySource: header.Source, RuleSpace: row.RuleSpace, RuleIndex: row.RuleIndex, RuleIndexKnown: true,
			Kind: row.ResolutionKind, Mode: "rule", Network: "tcp", OriginalAdapter: row.OriginalAdapter, RuleFingerprint: row.RuleFingerprint,
			MatchedAdapterDisposition: row.Disposition, DestinationPort: 443, Host: "a.example", HostSource: "explicit", HostConfidence: "observed"}
		selection := selectInstalledRoutePlan(resolution)
		if row.OriginalAdapter == "REJECT" {
			if selection.Adapter != "" || selection.Enforce {
				t.Fatal("MATCH REJECT acquired a template")
			}
			continue
		}
		if selection.Adapter != row.OriginalAdapter || selection.DiagnosticReason != "catalog_cold_template" || selection.TargetEpoch != 0 || selection.CatalogIdentitySHA256 != snapshot.CatalogExecution.CatalogIdentitySHA256 || !selection.RuleIndexKnown {
			t.Fatalf("actual concrete binding lost baseline/authority: row=%+v selection=%+v", row, selection)
		}
		if _, exists := resolutions[row.OriginalAdapter]; !exists {
			resolutions[row.OriginalAdapter] = resolution
		}
	}
	for name, change := range map[string]func(*tunnel.RouteResolution){
		"foreign-index":    func(r *tunnel.RouteResolution) { r.RuleIndex = 100 },
		"foreign-original": func(r *tunnel.RouteResolution) { r.OriginalAdapter = "DIRECT" },
		"selected-reject":  func(r *tunnel.RouteResolution) { r.MatchedAdapterDisposition = "reject" },
		"local-service":    func(r *tunnel.RouteResolution) { r.DestinationIP = "192.168.1.1" },
		"fake-original-local-current": func(r *tunnel.RouteResolution) {
			r.DestinationIsFakeIP = true
			r.OriginalDestinationIP = "198.18.0.2"
			r.DestinationIP = "192.168.1.1"
		},
		"mapped-local-name":         func(r *tunnel.RouteResolution) { r.Host = "printer.local" },
		"unmapped-private-original": func(r *tunnel.RouteResolution) { r.OriginalDestinationIP = "10.0.0.1" },
	} {
		t.Run(name, func(t *testing.T) {
			resolution := resolutions["AUTO"]
			change(&resolution)
			if selected := selectInstalledRoutePlan(resolution); selected.Adapter != "" {
				t.Fatalf("boundary borrowed template: %+v", selected)
			}
		})
	}
	// Dial facts below are controlled observer inputs, not actual network
	// outcomes. Their authority is captured from the installed native selector;
	// Core must admit only that one actual rule/target pair and the next OP141
	// must return a sparse hot plan consumed by the same native selector.
	resolution := resolutions["AUTO"]
	selection := selectInstalledRoutePlan(resolution)
	events := []appservice.RuntimeTargetEvent{}
	for i, path := range []string{"AUTO", "DIRECT", "AUTO", "DIRECT", "AUTO", "DIRECT"} {
		if (trialMode == "default" || trialMode == "path_guard") && path != "AUTO" {
			continue // Only the original path has been used before default exploration.
		}
		start := now.UnixMilli() + int64(i) + 1
		event := appservice.RuntimeTargetEvent{SchemaVersion: 1, OwnerEpoch: selection.OwnerEpoch, AttemptID: "pipeline-dial-" + strconv.Itoa(i), Stage: "settled",
			OriginalIP: "183.2.172.177", DestinationIP: "183.2.172.177",
			Host: resolution.Host, HostSource: "explicit", HostConfidence: "observed", DestinationPort: 443, Transport: "tcp", InboundType: "TUN",
			ResolutionKind: string(resolution.Kind), ResolutionMode: "rule", RuleFingerprint: resolution.RuleFingerprint, OriginalAdapter: resolution.OriginalAdapter,
			PlanIdentity: selection.PlanIdentitySHA256, PlanGeneration: selection.SnapshotGeneration, TargetScopeIdentity: selection.TargetScopeIdentity,
			TargetScopeEpoch: selection.TargetScopeEpoch, TargetEpoch: selection.TargetEpoch, CandidateAdapter: path, ActualAdapter: path,
			StartedUnixNS: start * 1_000_000, EndedUnixNS: (start + 1) * 1_000_000, ObservedUnixNS: (start + 2) * 1_000_000, ElapsedNS: 1_000_000, DialOutcome: "returned_connection", Disposition: "winner",
			CatalogIdentitySHA256: selection.CatalogIdentitySHA256, TemplateIdentitySHA256: selection.TemplateIdentitySHA256,
			RuleSpace: selection.RuleSpace, RuleIndex: selection.RuleIndex, RuleIndexKnown: selection.RuleIndexKnown, NativeEpoch: selection.NativeEpoch, RuleRevision: selection.RuleRevision, ProxyRevision: selection.ProxyRevision}
		if path == "AUTO" && !transferTrial {
			event.DialOutcome, event.Disposition, event.FailureKind, event.ActualAdapter = "failed", "failed", "connection_refused", ""
		}
		if trialMode == "default" || trialMode == "path_guard" {
			event.AttemptID = strings.Repeat("d", 32) + ":" + strconv.Itoa(i+1)
			event.AdapterChain = []string{path}
			if path == "AUTO" {
				event.AdapterChain, event.ActualAdapter = []string{"test-node", path}, "test-node"
			}
		}
		events = append(events, event)
	}
	reported, err := svc.ReportRuntimeTargetEvidence(context.Background(), appservice.RuntimeTargetReportRequest{ExpectedOwnerEpoch: owner, ProfileID: profile.ID,
		ArtifactSHA256: "sha256:" + artifact.ConfigHash, NowUnixMS: now.UnixMilli() + 20, Events: events,
		NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, DNSEpoch: 3, RouteEpoch: 3}})
	if err != nil || reported.AcceptedCount != uint32(len(events)) {
		t.Fatalf("issued cold facts were not admitted: %+v %v", reported, err)
	}
	now = now.Add(21 * time.Millisecond)
	hotSnapshot := build()
	if len(hotSnapshot.CatalogExecution.TargetPlans) != 1 {
		t.Fatalf("sparse actual pair expanded: %d", len(hotSnapshot.CatalogExecution.TargetPlans))
	}
	hotSelection := selectInstalledRoutePlan(resolution)
	if hotSelection.DiagnosticReason != "catalog_target_plan" || hotSelection.TargetEpoch == 0 || (!transferTrial && hotSelection.Adapter != "DIRECT") || hotSelection.PlanIdentitySHA256 == selection.PlanIdentitySHA256 {
		t.Fatalf("hot plan failed native original-rule selection: %+v", hotSelection)
	}
	if trialMode == "expiry" {
		testCatalogTargetExpiry(t, hotSnapshot, resolutions, owner, func(at int64) routing.RoutePlanSnapshot {
			now = time.UnixMilli(at).UTC()
			return build()
		})
		return
	}
	if transferTrial {
		if trialMode == "default" || trialMode == "path_guard" {
			testDefaultTransferSamples(t, svc, profile.ID, artifact.ConfigHash, artifact.SourceStateVersion, events)
			now = time.Now().UTC().Truncate(time.Millisecond)
			issued := build()
			if issued.CatalogExecution.TargetPlans[0].TransferTrial == nil {
				t.Fatalf("default Core policy did not issue a trial from admitted transfer samples: %+v", issued.CatalogExecution.TargetPlans[0])
			}
			if trialMode == "path_guard" {
				testNativeTransferPathGuardDialRace(t, issued, resolution)
				return
			}
			assertNativeTransferTrialBudget(t, issued, resolution, false)
			testTargetTransferReadPipeline(t, svc, profile.ID, issued.CatalogExecution.TargetPlans[0].Binding.TargetIdentity, now)
			return
		}
		testTransferTrialNativePublication(t, hotSnapshot, resolution)
		return
	}
	testTemporaryTargetNativeAuthorityPipeline(t, svc, hotSnapshot, reported, events[len(events)-1])
	operations.Lock()
	bindingCapture := currentRouteAuthorityRead.header.CaptureID
	operations.Unlock()
	contentBinding, err := ReadRuntimePersistentRepairBinding(bindingCapture, profile.ID, hotSnapshot.CatalogExecution.Source.ConfigurationRevision)
	if err != nil || len(contentBinding) != 71 {
		t.Fatalf("actual current rule definition inspection: %s %v", contentBinding, err)
	}
	if again, err := ReadRuntimePersistentRepairBinding(bindingCapture, profile.ID, hotSnapshot.CatalogExecution.Source.ConfigurationRevision); err != nil || again != contentBinding {
		t.Fatal("read-only inspection changed definitions")
	}
	inspectionJSON, err := ReadRuntimePersistentRepairInspectionJSON(bindingCapture, profile.ID, hotSnapshot.CatalogExecution.Source.ConfigurationRevision)
	var inspectionInput rulerepair.SnapshotInput
	if err != nil || json.Unmarshal([]byte(inspectionJSON), &inspectionInput) != nil {
		t.Fatal("actual inspection JSON unavailable", err)
	}
	inspection, err := rulerepair.FreezeSnapshot(inspectionInput)
	if err != nil || rulerepair.PersistentRepairSourceBinding(inspection) != contentBinding {
		t.Fatal("inspection lost original source", err)
	}
	tunnel.UpdateRules(parsed.Rules, parsed.SubRules, parsed.RuleProviders)
	if _, err := ReadRuntimePersistentRepairBinding(bindingCapture, profile.ID, hotSnapshot.CatalogExecution.Source.ConfigurationRevision); err == nil {
		t.Fatal("equal-content native rule replacement accepted old persistent inspection")
	}
	if _, err := ReadRuntimePersistentRepairInspectionJSON(bindingCapture, profile.ID, hotSnapshot.CatalogExecution.Source.ConfigurationRevision); err == nil {
		t.Fatal("stale inspection capture returned full source")
	}
	if selection := selectInstalledRoutePlan(resolutions["AUTO"]); selection.Adapter != "" {
		t.Fatal("provider/rule publication retained old authority")
	}
	if status, err := RoutePlanSnapshotStatusJSON(); err != nil || status != `{"installed":false}` {
		t.Fatalf("stale execution advertised installed: %s %v", status, err)
	}
	// A new OP141 gets a new reader and catalog. No stale capture is silently
	// resumed and no rule-set publication can leave this reader stuck forever.
	now = time.Now().UTC().Truncate(time.Millisecond)
	next := build()
	if next.CatalogExecution.CatalogIdentitySHA256 == snapshot.CatalogExecution.CatalogIdentitySHA256 {
		t.Fatal("new native publication reused old catalog identity")
	}
}
