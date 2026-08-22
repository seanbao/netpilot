package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	nativeconfig "github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
	"google.golang.org/protobuf/proto"
)

const noScopeGrantYAML = `mode: rule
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
    proxies: [test-node, DIRECT]
  - name: URL
    type: url-test
    proxies: [test-node, DIRECT]
    url: http://127.0.0.1:9
    interval: 300
    lazy: true
  - name: FALLBACK
    type: fallback
    proxies: [AUTO, test-node]
    url: http://127.0.0.1:9
    interval: 300
    lazy: true
rules:
  - DOMAIN,direct.example,DIRECT
  - DOMAIN,node.example,test-node
  - DOMAIN,select.example,AUTO
  - DOMAIN,url.example,URL
  - DOMAIN,fallback.example,FALLBACK
  - DOMAIN,reject.example,REJECT
  - MATCH,AUTO
`

// This integration crosses the production importer, artifact issuer, native
// catalog, binary OP141, canonical installer and native selector. The TUN is a
// retained lifecycle fixture; no Android, socket, probe or download is claimed.
func noScopeGrantPipelineFixture(t *testing.T, overlays ...model.RuleOverlay) (routing.RoutePlanSnapshot, map[string]tunnel.RouteResolution) {
	t.Helper()
	return noScopeGrantPipelineFixtureWithYAML(t, noScopeGrantYAML, "DIRECT", overlays...)
}

func noScopeGrantPipelineFixtureWithYAML(t *testing.T, sourceYAML, selectedMember string, overlays ...model.RuleOverlay) (routing.RoutePlanSnapshot, map[string]tunnel.RouteResolution) {
	t.Helper()
	catalogReadFixture(t, 0)
	oldOwner, oldSnapshot := currentRouteAuthorityOwner.Load(), installedRoutePlanSnapshot.Load()
	isolateTemporaryTargetNativeFence(t)
	t.Cleanup(func() {
		currentRouteAuthorityOwner.Store(oldOwner)
		installedRoutePlanSnapshot.Store(oldSnapshot)
	})
	installedRoutePlanSnapshot.Store(nil)
	svc := appservice.New()
	t.Cleanup(func() { _ = svc.Close() })
	ctx := context.Background()
	profile, err := svc.SaveProfile(ctx, model.ImportProfileRequest{SourceName: "native-authority.yaml", Content: sourceYAML})
	if err != nil {
		t.Fatal(err)
	}
	config, err := svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	for i, overlay := range overlays {
		kinds := map[string]contractv1.RuntimeMatchKind{"DOMAIN": contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_DOMAIN,
			"DOMAIN-SUFFIX":  contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_DOMAIN_SUFFIX,
			"DOMAIN-KEYWORD": contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_DOMAIN_KEYWORD,
			"IP-CIDR":        contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_IP_CIDR,
			"IP-CIDR6":       contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_IP_CIDR6,
			"MATCH":          contractv1.RuntimeMatchKind_RUNTIME_MATCH_KIND_MATCH}
		kind, ok := kinds[overlay.Kind]
		if !ok {
			t.Fatalf("unsupported fixture overlay kind %q", overlay.Kind)
		}
		command := &contractv1.RuleOverlayCommand{Enabled: &overlay.Enabled, Kind: kind,
			Value: overlay.Value, Strategy: contractv1.RuntimeStrategy_RUNTIME_STRATEGY_BALANCED, CacheTtlSeconds: 300}
		path := func(p model.PathRef) *contractv1.PathRef {
			if p.Type == "direct" {
				return &contractv1.PathRef{Type: contractv1.PathType_PATH_TYPE_DIRECT}
			}
			if p.Type == "node" {
				return &contractv1.PathRef{Type: contractv1.PathType_PATH_TYPE_NODE, Name: p.Name}
			}
			return &contractv1.PathRef{Type: contractv1.PathType_PATH_TYPE_PROXY_GROUP, Name: p.Name}
		}
		for _, candidate := range overlay.CandidatePaths {
			command.CandidatePaths = append(command.CandidatePaths, path(candidate))
		}
		if overlay.FixedPath != nil {
			command.FixedPath = path(*overlay.FixedPath)
		}
		request := &contractv1.UpsertRuleOverlayRequest{ProfileId: profile.ID, ExpectedConfigurationRevision: &config.ConfigurationRevision,
			Action: &contractv1.UpsertRuleOverlayRequest_Create{Create: command}}
		canonical, err := controlv1.CanonicalMutationPayload(request)
		if err != nil {
			t.Fatal(err)
		}
		created, expires := time.Now().Add(-time.Minute).UnixMilli(), time.Now().Add(time.Hour).UnixMilli()
		ref := &contractv1.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, i+43010),
			Operation: contractv1.Operation_OPERATION_UPSERT_RULE_OVERLAY, PayloadFingerprint: fmt.Sprintf("sha256:%x", sha256.Sum256(canonical)),
			CreatedUnixMs: created, ExpiresUnixMs: expires}
		version, fingerprint, id, deadline := contractv1.ProtocolVersion, contractv1.SchemaFingerprint, "no-grant-retained-overlay", time.Now().Add(time.Minute).UnixMilli()
		input, err := proto.Marshal(&contractv1.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline, MutationRef: ref,
			Request: &contractv1.RequestEnvelope_Execute{Execute: &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_UpsertRuleOverlay{UpsertRuleOverlay: request}}}})
		if err != nil {
			t.Fatal(err)
		}
		var response contractv1.ResponseEnvelope
		if err := proto.Unmarshal(controlv1.NewExecutor(svc).Execute(ctx, input), &response); err != nil || response.GetError() != nil ||
			response.GetExecute().GetUpsertRuleOverlay().GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED {
			t.Fatalf("retained overlay mutation: %v %+v", err, &response)
		}
		config, err = svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: profile.ID})
		if err != nil {
			t.Fatal(err)
		}
	}
	beforeOverlays := config.RuleOverlays
	truth := true
	artifact, err := svc.PrepareTunnelArtifact(ctx, model.PrepareTunnelArtifactRequest{ProfileID: profile.ID, MinimumStateVersion: config.StateVersion,
		Target: model.TunnelArtifactTargetMihomo, SmartRouting: &truth, HostExecutionCapability: &model.TunnelArtifactHostExecutionCapability{
			CapabilityID: "netpilot.android.mihomo", Revision: 1, Platform: model.HostPlatformAndroid, IngressMode: model.TunnelArtifactIngressModeTun,
			Tun: &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000, DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack,
				DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &truth, StrictRoute: &truth, Stack: "system"},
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
	manual := parsed.Proxies["AUTO"].Adapter().(*outboundgroup.Selector)
	if err := manual.Set(selectedMember); err != nil {
		t.Fatal(err)
	}
	for _, provider := range parsed.RuleProviders {
		if err := provider.Initial(); err != nil {
			t.Fatalf("native provider initialize: %v", err)
		}
	}
	operations.Lock()
	noteDNSLoadedArtifact(artifact.ConfigYAML)
	operations.Unlock()
	owner := "rm1:" + strings.Repeat("d", 32) + ":1"
	if _, err := BindRouteAuthorityOwnerJSON(owner, "sha256:"+artifact.ConfigHash); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond).Add(-time.Second)
	reader := runtimecatalog.NewReader(runtimecatalog.NativePort{Owner: RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON,
		Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON})
	executor := controlv1.NewExecutor(svc)
	executor.Now = func() time.Time { return now }
	executor.RuntimeCatalogReader = reader
	protocol, fingerprint, id, deadline := contractv1.ProtocolVersion, contractv1.SchemaFingerprint, "no-scope-grant", now.Add(time.Minute).UnixMilli()
	request := &contractv1.BuildRoutePlanSnapshotRequest{ArtifactSha256: "sha256:" + artifact.ConfigHash, Context: &contractv1.RuntimePathPlanningContext{
		ProfileId: profile.ID, ExpectedStateVersion: &contractv1.StateVersion{Lineage: config.StateVersion.Lineage, Generation: config.StateVersion.Generation},
		NetworkContext: &contractv1.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: 7, Revision: 3,
			Transport: contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI, Ipv4Available: true, DnsEpoch: 3, RouteEpoch: 3}}}
	envelope := &contractv1.RequestEnvelope{ProtocolVersion: &protocol, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline,
		Request: &contractv1.RequestEnvelope_Execute{Execute: &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: request}}}}
	input, err := proto.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	var response contractv1.ResponseEnvelope
	if err := proto.Unmarshal(executor.Execute(ctx, input), &response); err != nil || response.GetError() != nil {
		t.Fatalf("OP141: %v %v", err, response.GetError())
	}
	wire := response.GetExecute().GetBuildRoutePlanSnapshot().GetCanonicalSnapshotJson()
	snapshot, err := routing.ParseCanonicalRoutePlanSnapshot(wire)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallRoutePlanSnapshotForOwnerJSON(string(wire), owner); err != nil {
		t.Fatal(err)
	}
	after, err := svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil || !reflect.DeepEqual(beforeOverlays, after.RuleOverlays) || !reflect.DeepEqual(profile, after.Profile) {
		t.Fatalf("native delegation changed retained source/overlay records: %v", err)
	}
	if manual.Now() != selectedMember || tunnel.Proxies()["AUTO"] != parsed.Proxies["AUTO"] || tunnel.Proxies()["URL"] != parsed.Proxies["URL"] || tunnel.Proxies()["FALLBACK"] != parsed.Proxies["FALLBACK"] {
		t.Fatal("publishing an observation changed native group state/algorithm")
	}
	operations.Lock()
	header := currentRouteAuthorityRead.header
	operations.Unlock()
	if len(header.Pages) == 0 {
		if header.BindingCount != 0 {
			t.Fatal("nonempty native catalog has no captured pages")
		}
		return snapshot, map[string]tunnel.RouteResolution{}
	}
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
		key := row.OriginalAdapter
		if row.ResolutionKind == tunnel.RouteResolutionProfileFallback {
			key = "MATCH"
		}
		resolutions[key] = tunnel.RouteResolution{SchemaVersion: 1, AuthoritySource: header.Source, RuleSpace: row.RuleSpace, RuleIndex: row.RuleIndex, RuleIndexKnown: true,
			Kind: row.ResolutionKind, Mode: "rule", Network: "tcp", OriginalAdapter: row.OriginalAdapter, RuleFingerprint: row.RuleFingerprint,
			MatchedAdapterDisposition: row.Disposition, DestinationPort: 443, Host: "ordinary.example", HostSource: "explicit", HostConfidence: "observed"}
		resolutions[fmt.Sprintf("rule:%d", row.RuleIndex)] = resolutions[key]
	}
	return snapshot, resolutions
}

func TestNoScopeGrantPipelineRetainsCandidateRecordWithoutPrependingCandidateExit(t *testing.T) {
	snapshot, resolutions := noScopeGrantPipelineFixture(t,
		model.RuleOverlay{Enabled: true, Kind: "DOMAIN", Value: "direct.example", CandidatePaths: []model.PathRef{{Type: "proxy_group", Name: "AUTO"}, {Type: "direct"}}},
		model.RuleOverlay{Enabled: true, Kind: "DOMAIN", Value: "manual.example", FixedPath: &model.PathRef{Type: "proxy_group", Name: "AUTO"}},
	)
	execution := snapshot.CatalogExecution
	if len(execution.ExcludedBindings) != 0 || len(snapshot.Entries) != 0 || execution.FixedRouteOperations == nil || len(execution.FixedRouteOperations.Entries) != 1 {
		t.Fatalf("candidate projection survived or fixed instruction lost: %+v", execution)
	}
	direct := resolutions["DIRECT"]
	if direct.RuleIndex != 0 || direct.OriginalAdapter != "DIRECT" {
		t.Fatalf("legacy candidate displaced original DIRECT: %+v", direct)
	}
	assertNoScopeGrantSelection(t, direct, selectInstalledRoutePlan(direct))
	// Catalog receipts/literals have no synchronous native predicate capability.
	// Merely retaining the explicit fixed record cannot turn this test receipt
	// into a executable operation; real socket controls cover its application.
	assertNoScopeGrantSelection(t, resolutions["AUTO"], selectInstalledRoutePlan(resolutions["AUTO"]))
}

func TestNoScopeGrantPipelinePreservesNativeDirectNodeSelectAndAlgorithms(t *testing.T) {
	snapshot, resolutions := noScopeGrantPipelineFixture(t)
	execution := snapshot.CatalogExecution
	if execution == nil || execution.AutomaticRoutingState != routing.AutomaticRoutingMigrationRequired || len(execution.TargetPlans) != 0 || len(execution.Templates) != 5 {
		t.Fatalf("unexpected no-grant execution: %+v", execution)
	}
	for _, template := range execution.Templates {
		if len(template.OrderedCandidates) != 1 || template.OrderedCandidates[0] != template.OriginalPath || template.Secondary != nil || template.HedgeDelayMS != 0 {
			t.Fatalf("observation carried alternate authority: %+v", template)
		}
	}
	for _, original := range []string{"DIRECT", "test-node", "AUTO", "URL", "FALLBACK", "MATCH"} {
		resolution, exists := resolutions[original]
		if !exists {
			t.Fatalf("missing actual native binding for %s", original)
		}
		selection := selectInstalledRoutePlan(resolution)
		assertNoScopeGrantSelection(t, resolution, selection)
	}
	if rejected := selectInstalledRoutePlan(resolutions["REJECT"]); rejected.Adapter != "" || rejected.Enforce {
		t.Fatalf("REJECT acquired routing authority: %+v", rejected)
	}
	raw, err := RoutePlanSnapshotStatusJSON()
	var status RoutePlanSnapshotStatus
	if err != nil || json.Unmarshal([]byte(raw), &status) != nil || status.AutomaticRoutingState != "migration_required" || status.TargetPlanCount != 0 {
		t.Fatalf("native status misrepresented scope grants: %s %v", raw, err)
	}
}
