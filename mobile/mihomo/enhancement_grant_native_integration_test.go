package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/common/ruleauthority"
	nativeconfig "github.com/metacubex/mihomo/config"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
)

const enhancementGrantNativeYAML = `mode: rule
proxies:
  - {name: local-proxy, type: socks5, server: 127.0.0.1, port: 9, udp: true}
proxy-groups:
  - {name: Inner, type: select, proxies: [local-proxy, DIRECT]}
  - {name: Review, type: select, proxies: [Inner, DIRECT]}
rules:
  - DOMAIN,direct.example,DIRECT
  - DOMAIN,blocked.example,REJECT
  - MATCH,Review
`

type enhancementGrantNativeFixture struct {
	service      *appservice.Service
	profile      *model.Profile
	catalog      appservice.RuntimeCatalogAdmissionResult
	outer        *outboundgroup.Selector
	inner        *outboundgroup.Selector
	reviewReader *atomic.Pointer[nativeEnhancementReviewReader]
}

// Only the retained TUN lifecycle is a test fixture. Everything admitted by
// Core is read from the actual parser, compiled artifact and native source.
// No listener, provider initialisation, URL test, probe or dial is performed.
func newEnhancementGrantNativeFixture(t *testing.T) enhancementGrantNativeFixture {
	return newEnhancementGrantNativeFixtureWithYAML(t, enhancementGrantNativeYAML)
}

func newEnhancementGrantNativeFixtureWithYAML(t *testing.T, content string, selections ...map[string]string) enhancementGrantNativeFixture {
	return newEnhancementGrantNativeFixtureWithYAMLStrategy(t, content, "RUNTIME_STRATEGY_LATENCY_FIRST", selections...)
}

func newEnhancementGrantNativeFixtureWithYAMLStrategy(t *testing.T, content, strategy string, selections ...map[string]string) enhancementGrantNativeFixture {
	return newEnhancementGrantNativeFixtureWithYAMLStrategyAndOwner(t, content, strategy, model.TunnelArtifactOwnerRuleResolutionUnavailable, selections...)
}
func newEnhancementGrantNativeFixtureWithYAMLStrategyAndOwner(t *testing.T, content, strategy string, ownerResolution model.TunnelArtifactOwnerRuleResolution, selections ...map[string]string) enhancementGrantNativeFixture {
	return newEnhancementGrantNativeFixtureWithYAMLStrategyOwnerAndService(t, content, strategy, ownerResolution, nil, selections...)
}
func newEnhancementGrantNativeFixtureWithYAMLStrategyOwnerAndService(t *testing.T, content, strategy string, ownerResolution model.TunnelArtifactOwnerRuleResolution, service *appservice.Service, selections ...map[string]string) enhancementGrantNativeFixture {
	return newEnhancementGrantNativeFixtureWithInitialChoice(t, content, strategy, ownerResolution, service, true, selections...)
}

func newEnhancementGrantNativeFixtureWithInitialChoice(t *testing.T, content, strategy string, ownerResolution model.TunnelArtifactOwnerRuleResolution, service *appservice.Service, initialChoice bool, selections ...map[string]string) enhancementGrantNativeFixture {
	return retainedEnhancementGrantNativeFixture(t, content, strategy, ownerResolution, service, initialChoice, nil, "", selections...)
}

// A restarted real Native parser/owner can use the retained profile and policy.
// This path issues no profile save, policy update, Preview or Confirm.
func retainedEnhancementGrantNativeFixture(t *testing.T, content, strategy string, ownerResolution model.TunnelArtifactOwnerRuleResolution, service *appservice.Service, initialChoice bool, retained *model.Profile, owner string, selections ...map[string]string) enhancementGrantNativeFixture {
	t.Helper()
	operations.Lock()
	oldInspection, oldOwner := currentRouteNativeInspection, currentRouteAuthorityOwner.Load()
	oldSnapshot := installedRoutePlanSnapshot.Load()
	currentRouteNativeInspection = nil
	operations.Unlock()
	t.Cleanup(func() {
		operations.Lock()
		currentRouteNativeInspection = oldInspection
		currentRouteAuthorityOwner.Store(oldOwner)
		installedRoutePlanSnapshot.Store(oldSnapshot)
		operations.Unlock()
	})
	catalogReadFixture(t, 0)
	installedRoutePlanSnapshot.Store(nil)
	ctx := context.Background()
	svc := service
	if svc == nil {
		svc = appservice.New()
	}
	t.Cleanup(func() { _ = svc.Close() })
	profile := retained
	var err error
	if profile == nil {
		profile, err = svc.SaveProfile(ctx, model.ImportProfileRequest{SourceName: "native-enhancement-review.yaml", Content: content})
		if err != nil {
			t.Fatal(err)
		}
		policyPayload := []byte(fmt.Sprintf(`{"policy":{"bandwidth_bytes":524288,"cache_ttl_seconds":3600,"candidate_paths":[{"type":"PATH_TYPE_DIRECT"},{"name":"Review","type":"PATH_TYPE_PROXY_GROUP"}],"enabled":true,"log_level":"RUNTIME_LOG_LEVEL_INFO","probe_expected":"auto","probe_timeout_ms":5000,"strategy":%q,"suspect_threshold":2},"profile_id":%q}`, strategy, profile.ID))
		policyReq := enhancementGrantNativeMutation(t, appservice.CoreMutationUpsertRuntimePolicy, policyPayload, 41001)
		policyResult, err := svc.ExecuteCoreMutation(ctx, policyReq)
		if err != nil || policyResult == nil || policyResult.State != appservice.MutationStateCommitted {
			t.Fatalf("public runtime policy command: %v %+v", err, policyResult)
		}
	}
	config := enhancementGrantNativeConfig(t, svc, profile.ID)
	truth := true
	artifact, err := svc.PrepareTunnelArtifact(ctx, model.PrepareTunnelArtifactRequest{ProfileID: profile.ID, MinimumStateVersion: config.StateVersion,
		Target: model.TunnelArtifactTargetMihomo, SmartRouting: &truth, HostExecutionCapability: &model.TunnelArtifactHostExecutionCapability{
			CapabilityID: "netpilot.android.mihomo", Revision: 1, Platform: model.HostPlatformAndroid, IngressMode: model.TunnelArtifactIngressModeTun,
			Tun: &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000, DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack,
				DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &truth, StrictRoute: &truth, Stack: "system"},
			RouteAutoDetectInterface: &truth, RuleSetPolicy: model.TunnelArtifactRuleSetPolicyEngineManagedRemote, OwnerRuleResolution: ownerResolution}})
	if err != nil {
		t.Fatal(err)
	}
	if artifact.ConfigHash != fmt.Sprintf("%x", sha256.Sum256([]byte(artifact.ConfigYAML))) || len(artifact.RuntimeRulesApplied) != 0 {
		t.Fatal("issuer did not preserve exact original compiled-rule bytes")
	}
	parsed, err := nativeconfig.Parse([]byte(artifact.ConfigYAML))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, pd := range parsed.Providers {
			if closer, ok := pd.(interface{ Close() error }); ok {
				_ = closer.Close()
			}
		}
		for _, proxy := range parsed.Proxies {
			_ = proxy.Close()
		}
	})
	for _, provider := range parsed.RuleProviders {
		if provider.VehicleType() != P.Inline {
			t.Fatal("fixture unexpectedly contains a remote rule provider")
		}
	}
	tunnel.UpdateProxies(parsed.Proxies, parsed.Providers)
	tunnel.UpdateRules(parsed.Rules, parsed.SubRules, parsed.RuleProviders)
	outer, outerManual := parsed.Proxies["Review"].Adapter().(*outboundgroup.Selector)
	inner, innerManual := parsed.Proxies["Inner"].Adapter().(*outboundgroup.Selector)
	if initialChoice {
		if outerManual {
			outer.ForceSet("Inner")
		} else if current, ok := parsed.Proxies["Review"].Adapter().(interface{ Now() string }); ok {
			_ = current.Now() // Ordinary native cached choice, before owner admission.
		}
		if innerManual {
			inner.ForceSet("local-proxy")
		} else if current, ok := parsed.Proxies["Inner"].Adapter().(interface{ Now() string }); ok {
			_ = current.Now()
		}
	}
	// Explicit fixture choices precede owner/catalog admission. Changing a
	// retained manual selector after admission must invalidate that source.
	for _, choices := range selections {
		for name, member := range choices {
			selector, ok := parsed.Proxies[name].Adapter().(*outboundgroup.Selector)
			if !ok {
				t.Fatalf("fixture manual group %s is unavailable", name)
			}
			selector.ForceSet(member)
		}
	}
	operations.Lock()
	noteDNSLoadedArtifact(artifact.ConfigYAML)
	operations.Unlock()
	if owner == "" {
		owner = "rm1:" + strings.Repeat("e", 32) + ":1"
	}
	if _, err := BindRouteAuthorityOwnerJSON(owner, "sha256:"+artifact.ConfigHash); err != nil {
		t.Fatal(err)
	}
	reviewReader := &atomic.Pointer[nativeEnhancementReviewReader]{}
	reader := runtimecatalog.NewReader(runtimecatalog.NativePort{NewEnhancementReviewPort: func() runtimecatalog.EnhancementReviewNativePort {
		port, private := newEnhancementReviewNativePort()
		reviewReader.Store(private)
		return runtimecatalog.EnhancementReviewNativePort(port)
	}, Owner: RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON,
		ExecutionSourceValidate:         ValidateRuntimeEnhancementExecutionSource,
		RetainedExecutionSourceValidate: ValidateInstalledScopedExecutionSource,
		ObservationSourceValidate:       ValidateRuntimeEnhancementObservationSource,
		TransferCurrentRead:             ReadRuntimeEnhancementTargetTransferCurrent,
		TargetCaptureRead:               ReadRuntimeEnhancementTargetCapture, TargetCaptureValidate: ValidateRuntimeEnhancementTargetCapture, TargetChoicesRead: ReadRuntimeEnhancementTargetChoices,
		Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON,
		InspectionBegin: BeginRouteNativeInspectionReadJSON, InspectionPage: ReadRouteNativeInspectionPageJSON, InspectionValidate: ValidateRouteNativeInspectionReadJSON})
	admitted, err := svc.AdmitRuntimeRouteCatalog(ctx, appservice.RuntimeCatalogAdmissionRequest{ProfileID: profile.ID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: owner, ExpectedArtifactSHA256: "sha256:" + artifact.ConfigHash, NowUnixMS: time.Now().UnixMilli()}, reader)
	if err != nil {
		t.Fatal(err)
	}
	nativeRows, err := tunnel.CaptureRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(admitted.Catalog.Rules) != nativeRows.Len() || admitted.Catalog.Source.OwnerEpoch != owner || admitted.Catalog.Source.ArtifactSHA256 != "sha256:"+artifact.ConfigHash {
		t.Fatal("admission lost the actual original rule catalog or native owner")
	}
	for i, compiledRule := range parsed.Rules {
		if len(parsed.SubRules) != 0 {
			break
		} // Sub-rule outputs have their own native occurrence ordinals.
		adapter := compiledRule.Adapter()
		row := admitted.Catalog.Rules[i]
		if row.RuleSpace != "main" || row.RuleIndex != uint32(i) || row.ActualAdapter != adapter || row.RuleFingerprint == "" {
			t.Fatal("compiled original first-match catalog was reordered or rewritten")
		}
	}
	// Preview must itself perform the FIRST enhancement read. Pre-reading here
	// would conceal request-start vs native-issuance ordering regressions.
	operations.Lock()
	inspection := currentRouteNativeInspection
	operations.Unlock()
	if inspection != nil {
		t.Fatal("catalog admission unexpectedly pre-created enhancement capture")
	}
	return enhancementGrantNativeFixture{service: svc, profile: profile, catalog: admitted, outer: outer, inner: inner, reviewReader: reviewReader}
}

func nativeEnhancementReviewPortForTest() runtimecatalog.EnhancementReviewNativePort {
	return runtimecatalog.EnhancementReviewNativePort(NewEnhancementReviewNativePort())
}

func (f enhancementGrantNativeFixture) privateReviewSession(t *testing.T) *routeNativeInspectionSession {
	t.Helper()
	operations.Lock()
	defer operations.Unlock()
	private := f.reviewReader.Load()
	if private == nil || private.session.Load() == nil {
		t.Fatal("explicit preview did not obtain an actual private native session")
	}
	return private.session.Load()
}

func enhancementGrantNativeConfig(t *testing.T, svc *appservice.Service, profileID string) model.RuntimeConfig {
	t.Helper()
	config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatal(err)
	}
	return *config
}

func enhancementGrantNativeMutation(t *testing.T, operation appservice.CoreMutationOperation, payload []byte, nonce uint64) appservice.CoreMutationExecuteRequest {
	t.Helper()
	now := time.Now()
	created, expires := now.Add(-time.Minute).UnixMilli(), now.Add(time.Hour).UnixMilli()
	sha := fmt.Sprintf("%x", sha256.Sum256(payload))
	return appservice.CoreMutationExecuteRequest{LogicalID: fmt.Sprintf("m1:%d:%d:%032x", created, expires, nonce), Operation: operation,
		PayloadFingerprint: "sha256:" + sha, PayloadSHA256: sha, CreatedUnixMS: created, ExpiresUnixMS: expires, Payload: payload}
}

func enhancementGrantNativePreview(t *testing.T, f enhancementGrantNativeFixture) appservice.EnhancementGrantReview {
	t.Helper()
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	allow, deny := true, false
	review, err := f.service.PreviewEnhancementGroupGrant(context.Background(), appservice.EnhancementGroupGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, GroupName: "Review", Permissions: appservice.EnhancementGrantPermissionIntent{
			WithinOriginalGroup: &allow, OtherGroupNames: []string{}, DirectToProxy: &deny, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}})
	if err != nil {
		t.Fatal(err)
	}
	if review.OriginalGroup.Name != "Review" || review.OriginalGroup.Kind != "Selector" || review.OriginalGroup.SelectionMode != "selector" ||
		review.OriginalGroup.RawSelected != "Inner" || review.OriginalGroup.EffectiveMemberCount != 2 || review.Scope.Kind != "group" || review.Scope.Group == nil ||
		review.Scope.Rule != nil || review.Scope.Target != nil || review.Scope.Group.Name != "Review" ||
		review.Scope.Group.SemanticSHA256 == "" || review.Scope.Group.MemberSetSHA256 == "" || review.ReviewSHA256 == "" {
		t.Fatalf("review did not bind the actual original nested manual group: %+v", review)
	}
	inspection := f.privateReviewSession(t)
	if inspection == nil || review.ValidUntilUnixMS > inspection.header.ValidUntilUnixMS ||
		review.ValidUntilUnixMS <= inspection.header.IssuedAtUnixMS || inspection.header.IssuedAtUnixMS <= 0 {
		t.Fatal("review deadline was not clamped to its actual private native issuance")
	}
	if after := enhancementGrantNativeConfig(t, f.service, f.profile.ID); !reflect.DeepEqual(config, after) {
		t.Fatal("read-only native preview changed imported configuration or desired state")
	}
	return review
}

func enhancementGrantNativeConfirm(t *testing.T, f enhancementGrantNativeFixture, review appservice.EnhancementGrantReview, nonce uint64) appservice.CoreMutationExecuteRequest {
	t.Helper()
	// json.Marshal sorts map keys lexically. The public command carries ONLY
	// review references and CAS fences, never caller-supplied native facts.
	payload, err := json.Marshal(map[string]string{"expected_collection_revision": review.CollectionRevision,
		"expected_slot_revision": review.SlotRevision, "profile_id": f.profile.ID, "review_id": review.ReviewID, "review_sha256": review.ReviewSHA256})
	if err != nil {
		t.Fatal(err)
	}
	return enhancementGrantNativeMutation(t, appservice.CoreMutationConfirmEnhancementGrant, payload, nonce)
}

func TestEnhancementGrantActualNativeIntegration(t *testing.T) {
	t.Run("first_native_preview_confirm_replay_is_desired_only", func(t *testing.T) {
		f := newEnhancementGrantNativeFixture(t)
		ctx := context.Background()
		source := ruleauthority.Read()
		review := enhancementGrantNativePreview(t, f)
		req := enhancementGrantNativeConfirm(t, f, review, 41002)
		outcome, err := f.service.ExecuteCoreMutation(ctx, req)
		if err != nil || outcome == nil || outcome.State != appservice.MutationStateCommitted || !outcome.Terminal || outcome.Replayed ||
			outcome.EnhancementGrant == nil || outcome.EnhancementGrant.State != model.EnhancementGrantActive {
			t.Fatalf("actual native-backed confirm: %v %+v", err, outcome)
		}
		beforeReplay, err := f.service.ReadEnhancementGrants(ctx, f.profile.ID)
		if err != nil || len(beforeReplay.Slots) != 1 || beforeReplay.Slots[0].Record == nil {
			t.Fatalf("public desired grant read: %v %+v", err, beforeReplay)
		}
		slot, record := beforeReplay.Slots[0], beforeReplay.Slots[0].Record
		if slot.State != model.EnhancementGrantActive || slot.ScopeSHA256 != review.ScopeSHA256 ||
			record.ID != outcome.EnhancementGrant.RecordID || record.Revision != outcome.EnhancementGrant.Revision ||
			record.IdentitySHA256 != outcome.EnhancementGrant.RecordSHA256 || record.Origin != "explicit_review_confirm" ||
			record.ReviewSHA256 != review.ReviewSHA256 || record.Source.ProfileID != f.profile.ID || record.Source.ContentSHA256 != f.profile.ContentSHA256 ||
			record.Source.ConfigurationRevision != review.ConfigurationRevision || !reflect.DeepEqual(record.Scope, review.Scope) || !reflect.DeepEqual(record.Permissions, review.Permissions) {
			t.Fatalf("desired provenance or explicit permission changed: %+v", record)
		}
		if record.Permissions.WithinOriginalGroup == nil || !*record.Permissions.WithinOriginalGroup || len(record.Permissions.OtherGroups) != 0 ||
			record.Permissions.DirectToProxy == nil || *record.Permissions.DirectToProxy || record.Permissions.ProxyToDirect == nil || *record.Permissions.ProxyToDirect ||
			record.Permissions.ActiveProbe == nil || *record.Permissions.ActiveProbe || record.Permissions.Hedge == nil || *record.Permissions.Hedge {
			t.Fatal("mixed DIRECT membership broadened explicit direction/probe/hedge denials")
		}
		replay, err := f.service.ExecuteCoreMutation(ctx, req)
		if err != nil || replay == nil || !replay.Replayed || replay.State != appservice.MutationStateCommitted ||
			!reflect.DeepEqual(replay.EnhancementGrant, outcome.EnhancementGrant) || replay.StateVersion != outcome.StateVersion {
			t.Fatalf("journal did not replay exact desired receipt: %v %+v", err, replay)
		}
		afterReplay, err := f.service.ReadEnhancementGrants(ctx, f.profile.ID)
		if err != nil || !reflect.DeepEqual(beforeReplay, afterReplay) {
			t.Fatal("replay changed desired slot/revision")
		}
		// The public read is a detached clone, not a way to seed another grant.
		beforeReplay.Slots[0].Record.Permissions.DirectToProxy = new(bool)
		*beforeReplay.Slots[0].Record.Permissions.DirectToProxy = true
		cloneRead, err := f.service.ReadEnhancementGrants(ctx, f.profile.ID)
		if err != nil || !reflect.DeepEqual(afterReplay, cloneRead) {
			t.Fatal("public desired read leaked mutable internal permissions")
		}
		config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
		if config.ConfigurationRevision != review.ConfigurationRevision || !reflect.DeepEqual(config.Profile, f.profile) || len(config.DecisionCache) != 0 {
			t.Fatal("desired confirm changed source configuration or materialized target choice")
		}
		plans, err := f.service.BuildRuntimeCatalogRoutePlans(ctx, appservice.RuntimeCatalogPlanRequest{ProfileID: f.profile.ID,
			ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, NowUnixMS: time.Now().UnixMilli(),
			NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, DNSEpoch: 3, RouteEpoch: 3}})
		if err != nil || plans.BaselineSnapshot.CatalogExecution == nil || plans.BaselineSnapshot.CatalogExecution.AutomaticRoutingState.GrantsAutomaticRouting() ||
			len(plans.TargetPlans) != 0 || len(plans.Templates) != 2 || len(plans.BaselineSnapshot.Entries) != 0 {
			t.Fatalf("desired grant was incorrectly consumed as execution permission: %v %+v", err, plans)
		}
		for _, template := range plans.Templates {
			// Candidates retains the configured policy pool; OrderedCandidates
			// is the actual executable order and must remain original-only.
			if len(template.Candidates) != 2 || template.Candidates[0].Type != "direct" ||
				template.Candidates[1].Type != "proxy_group" || template.Candidates[1].Name != "Review" || len(template.OrderedCandidates) != 1 ||
				template.OrderedCandidates[0] != template.OriginalPath || template.Secondary != nil || template.HedgeDelayMS != 0 {
				t.Fatalf("desired confirmation broadened ordinary original path: %+v", template)
			}
		}
		// Check selection through the pure production inspection, not Now or
		// Unwrap, which would trigger health-dependent native selection calls.
		outer, err := f.outer.RouteNativeGroupInspection()
		if err != nil || outer.RawSelected != "Inner" || !ruleauthority.Current(source) {
			t.Fatal("review/confirm/replay changed actual native source or manual outer selection")
		}
		inner, err := f.inner.RouteNativeGroupInspection()
		if err != nil || inner.RawSelected != "local-proxy" || installedRoutePlanSnapshot.Load() != nil {
			t.Fatal("review changed nested manual selection or installed a route snapshot")
		}
	})
	t.Run("actual_nested_manual_selection_source_aba_rejects_old_review", func(t *testing.T) {
		f := newEnhancementGrantNativeFixture(t)
		ctx := context.Background()
		review := enhancementGrantNativePreview(t, f)
		source := ruleauthority.Read()
		// Final selected name is identical, but real native source epoch changed.
		f.inner.ForceSet("DIRECT")
		f.inner.ForceSet("local-proxy")
		if ruleauthority.Current(source) {
			t.Fatal("actual native selection ABA failed to advance authority source")
		}
		req := enhancementGrantNativeConfirm(t, f, review, 41003)
		outcome, err := f.service.ExecuteCoreMutation(ctx, req)
		if err != nil || outcome == nil || outcome.State != appservice.MutationStateRejectedTerminal || !outcome.Terminal ||
			outcome.EnhancementGrant != nil || outcome.ErrorCode != "conflict" {
			t.Fatalf("source-ABA review was not rejected: %v %+v", err, outcome)
		}
		grants, err := f.service.ReadEnhancementGrants(ctx, f.profile.ID)
		if err != nil || len(grants.Slots) != 0 {
			t.Fatalf("rejected review created a desired grant: %v %+v", err, grants)
		}
		replay, err := f.service.ExecuteCoreMutation(ctx, req)
		if err != nil || replay == nil || !replay.Replayed || replay.State != outcome.State || replay.ErrorCode != outcome.ErrorCode ||
			replay.EnhancementGrant != nil || replay.StateVersion != outcome.StateVersion {
			t.Fatalf("rejected journal receipt reacquired native authority: %v %+v", err, replay)
		}
		config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
		allow, deny := true, false
		if _, err := f.service.PreviewEnhancementGroupGrant(ctx, appservice.EnhancementGroupGrantReviewRequest{ProfileID: f.profile.ID,
			ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256,
			GroupName: "Review", Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &allow, OtherGroupNames: []string{},
				DirectToProxy: &deny, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}}); err == nil {
			t.Fatal("stale actual catalog was silently recaptured as a fresh review")
		}
	})
}
