package mihomo

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

func scopedEnhancementDNSPlanning(t *testing.T, f enhancementGrantNativeFixture) ScopedEnhancementPlanningContext {
	t.Helper()
	operations.Lock()
	previousDNS, previousPublication := dnsCapture, dnsSystemDNSPublicationToken
	dnsCapture = nil
	dnsSystemDNSPublicationToken = freshDNSRuntimeToken()
	request := dnsCaptureInstall{ExpectedRuntimeToken: dnsRuntimeToken, ExpectedSystemDNSPublicationToken: dnsSystemDNSPublicationToken,
		Source: resolver.DNSObservationSource{OwnerEpoch: f.catalog.Catalog.Source.OwnerEpoch, ArtifactSHA256: dnsLoadedArtifactSHA256,
			AndroidNetworkGeneration: 7, NetworkGeneration: 3, DNSEpoch: 2, NetworkContextID: "dns-network-v1:7:3", DNSContextID: "dns-network-v1:7:3:dns:2"}}
	previousSet := installedScopedEnhancements.Swap(nil)
	operations.Unlock()
	t.Cleanup(func() {
		clearInstalledScopedEnhancements()
		operations.Lock()
		if dnsCapture != nil {
			dnsCapture.revoked.Store(true)
		}
		dnsCapture, dnsSystemDNSPublicationToken = previousDNS, previousPublication
		installedScopedEnhancements.Store(previousSet)
		if previousDNS != nil {
			_ = resolver.SetDNSObservationSource(previousDNS.source)
		} else {
			resolver.ClearDNSObservationSource()
		}
		operations.Unlock()
	})
	encoded, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallDNSCaptureContextJSON(string(encoded)); err != nil {
		t.Fatal(err)
	}
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	graph, err := routing.BuildPathGraph(f.profile, 1)
	if err != nil {
		t.Fatal(err)
	}
	behavior, err := routing.CompileCanonicalPolicy(routing.PolicyCompileInput{Graph: graph, RuntimePolicy: config.RuntimePolicy,
		AdaptiveScope: routing.AdaptiveScopeAllRules, EnforcementMode: routing.RouteEnforcementEnforce})
	if err != nil {
		t.Fatal(err)
	}
	return ScopedEnhancementPlanningContext{Profile: graph.ProfileIdentity, Generation: graph.Generation, Behavior: behavior,
		Network: routing.NetworkContext{AndroidNetworkGeneration: 7, Generation: 3, DNSEpoch: 2, RouteEpoch: 1,
			OpaqueID: "dns-network-v1:7:3", ProfileContentSHA256: graph.ProfileIdentity.ContentSHA256, IPv4Available: true, Transport: routing.NetworkTransportWiFi}}
}

func scopedEnhancementIssue(t *testing.T, f enhancementGrantNativeFixture, review appservice.EnhancementGrantReview, nonce uint64) *appservice.RuntimeEnhancementExecutionLease {
	t.Helper()
	outcome, err := f.service.ExecuteCoreMutation(context.Background(), enhancementGrantNativeConfirm(t, f, review, nonce))
	if err != nil || outcome == nil || outcome.State != appservice.MutationStateCommitted || outcome.EnhancementGrant == nil {
		t.Fatal("normal public Confirm", err, outcome)
	}
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	lease, err := f.service.IssueRuntimeEnhancementExecution(context.Background(), appservice.RuntimeEnhancementBindingRequest{
		ProfileID: f.profile.ID, RecordID: outcome.EnhancementGrant.RecordID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256})
	if err != nil || lease == nil || !lease.Current() {
		t.Fatal("private committed execution issue", err)
	}
	return lease
}

func TestScopedEnhancementOpaqueInstallerRejectsMetadataAndStaleContexts(t *testing.T) {
	for _, reason := range []string{"nil-lease", "literal-lease", "profile", "network", "dns-epoch", "source", "owner", "header", "nested-manual-aba", "cancelled-setup", "clear-lifecycle"} {
		t.Run(reason, func(t *testing.T) {
			f := newEnhancementGrantNativeFixture(t)
			planning := scopedEnhancementDNSPlanning(t, f)
			lease := scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46001)
			ctx := context.Background()
			switch reason {
			case "nil-lease":
				lease = nil
			case "literal-lease":
				lease = &appservice.RuntimeEnhancementExecutionLease{}
			case "profile":
				planning.Profile.ContentSHA256 = "sha256:" + strings.Repeat("f", 64)
			case "network":
				planning.Network.Generation++
			case "dns-epoch":
				planning.Network.DNSEpoch++
			case "source":
				tunnel.UpdateRules(tunnel.Rules(), nil, tunnel.RuleProviders())
			case "owner":
				ClearRouteAuthorityOwner(f.catalog.Catalog.Source.OwnerEpoch)
			case "header":
				operations.Lock()
				currentRouteNativeInspection.header.CaptureID = freshDNSRuntimeToken()
				operations.Unlock()
			case "nested-manual-aba":
				f.inner.ForceSet("DIRECT")
				f.inner.ForceSet("local-proxy")
			case "cancelled-setup":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			if reason == "clear-lifecycle" {
				if err := InstallScopedEnhancementExecution(ctx, lease, planning); err != nil {
					t.Fatal(err)
				}
				s := installedScopedEnhancements.Load().sessions[0]
				clearInstalledRoutePlanSnapshot()
				if s.Current() || installedScopedEnhancements.Load() != nil {
					t.Fatal("Stop/snapshot lifecycle retained scoped authority")
				}
				return
			}
			if s, err := PrepareScopedEnhancementExecution(ctx, lease, planning); err == nil || s != nil {
				t.Fatal("invalid metadata/context became native authority", reason)
			}
			if installedScopedEnhancements.Load() != nil {
				t.Fatal("failed preparation published a session")
			}
		})
	}
}

func TestScopedEnhancementCurrentNetworkABAAndContention(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	lease := scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46002)
	s, err := PrepareScopedEnhancementExecution(context.Background(), lease, planning)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.networks["tcp"].branches) != 1 || len(s.networks["udp"].branches) != 0 {
		t.Fatal("direction-denied DIRECT membership or unsupported scoped UDP became a candidate")
	}
	operations.Lock()
	if s.Current() || s.retired.Load() {
		operations.Unlock()
		t.Fatal("contention either allowed or permanently consumed authority")
	}
	operations.Unlock()
	if !s.Current() {
		t.Fatal("uncontended same context did not recover")
	}
	// A receipt alone cannot reproduce the native synchronous occurrence.
	r := tunnel.RouteResolution{Mode: "rule", Network: "tcp", OriginalAdapter: "Review", RuleSpace: "main", RuleIndex: 2, RuleIndexKnown: true}
	if s.Select(r).ScopedExecution != nil {
		t.Fatal("literal rule receipt created scoped selection")
	}
	operations.Lock()
	original := dnsCapture
	dnsCapture = &dnsCaptureState{source: original.source}
	operations.Unlock()
	if s.Current() || !s.retired.Load() {
		t.Fatal("same-metadata replacement failed exact pointer lifetime fence")
	}
	operations.Lock()
	dnsCapture = original
	operations.Unlock()
	if s.Current() {
		t.Fatal("DNS pointer A-B-A revived retired execution")
	}
}

func TestScopedEnhancementFactsDetachedAndSetupContextNotLifetime(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	lease := scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46003)
	ctx, cancel := context.WithCancel(context.Background())
	s, err := PrepareScopedEnhancementExecution(ctx, lease, planning)
	cancel()
	if err != nil || !s.Current() {
		t.Fatal("completed setup context cancellation retired authority", err)
	}
	facts := s.Facts()
	facts.WithinOriginalGroup = false
	facts.OriginalRootName = "caller-edit"
	if !s.Facts().WithinOriginalGroup || s.Facts().OriginalRootName != "Review" {
		t.Fatal("returned facts alias private authority")
	}
	if _, err := json.Marshal(lease); err == nil {
		t.Fatal("opaque Core lease exported through JSON")
	}
	if _, err := json.Marshal(s); err == nil {
		t.Fatal("opaque mobile execution exported through JSON")
	}
	cancelled, stop := context.WithCancel(context.Background())
	stop()
	if s.SelectContext(cancelled, tunnel.RouteResolution{}).ScopedExecution != nil || !s.Current() {
		t.Fatal("cancelled selector minted authority or consumed a current session")
	}
}

func TestScopedEnhancementDirectRuleOtherGroupPermissionRetainsActualRoots(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	allow, deny := true, false
	review, err := f.service.PreviewEnhancementRuleGrant(context.Background(), appservice.EnhancementRuleGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: 0,
		Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &deny, OtherGroupNames: []string{"Review"},
			DirectToProxy: &allow, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}})
	if err != nil {
		t.Fatal("actual direct-rule desired review", err)
	}
	lease := scopedEnhancementIssue(t, f, review, 46005)
	s, err := PrepareScopedEnhancementExecution(context.Background(), lease, planning)
	if err != nil || s == nil || installedScopedEnhancements.Load() != nil || len(s.networks["tcp"].branches) != 2 {
		t.Fatal("actual DIRECT baseline and explicitly named manual root were not prepared atomically", err)
	}
	if s.networks["tcp"].branches[0].info.Direction != "direct" || !s.networks["tcp"].branches[0].info.Original ||
		s.networks["tcp"].branches[1].info.Direction != "proxy" || s.networks["tcp"].branches[1].info.Original || !s.Current() {
		t.Fatal("actual retained root direction or original identity lost")
	}
	// Public metadata still does not provide a synchronous native occurrence.
	if s.Select(tunnel.RouteResolution{Mode: "rule", Network: "tcp", OriginalAdapter: "DIRECT", Host: "direct.example", DestinationPort: 443}).ScopedExecution != nil {
		t.Fatal("literal target/rule metadata minted execution")
	}
}

func TestScopedEnhancementFailedReplacementPreservesOldSession(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	planning := scopedEnhancementDNSPlanning(t, f)
	lease := scopedEnhancementIssue(t, f, enhancementGrantNativePreview(t, f), 46004)
	if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err != nil {
		t.Fatal(err)
	}
	old := installedScopedEnhancements.Load().sessions[0]
	// These capacity-only slots are deliberately NOT executable authority.
	// They exercise failure after same-record replacement collection, not a
	// claimed grant/native positive fixture.
	set := &installedScopedEnhancementSet{sessions: []*ScopedEnhancementExecution{old}}
	for i := 0; i < routing.MaxPolicyPaths; i++ {
		set.sessions = append(set.sessions, &ScopedEnhancementExecution{facts: tunnel.RouteScopedPermitFacts{RecordID: fmt.Sprintf("capacity-fixture-%d", i)}})
	}
	installedScopedEnhancements.Store(set)
	if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err == nil {
		t.Fatal("over-capacity replacement installed")
	}
	if installedScopedEnhancements.Load() != set || old.retired.Load() || !old.Current() {
		t.Fatal("failed replacement consumed the unchanged old execution")
	}
}
