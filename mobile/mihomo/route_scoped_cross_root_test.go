package mihomo

import (
	"context"
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// Both root groups are real retained manual Selectors. The alternate is not
// an original-group member: only the normal public OtherGroups review names
// it, and the native executor keeps that group's actual selected edge.
func TestScopedEnhancementAuthorizedOtherGroupRealTCPColdThenHot(t *testing.T) {
	testScopedOtherGroupColdThenHot(t, nil)
}

func TestScopedSOCKSConnectRefusalLearnsFallbackAfterOneCompletedRequest(t *testing.T) {
	original := newScopedSOCKSFixture(t)
	original.refuseTCP.Store(true)
	testScopedOtherGroupColdThenHot(t, original)
}

func testScopedOtherGroupColdThenHot(t *testing.T, originalPeer *scopedSOCKSFixture) {
	t.Helper()
	drainScopedTCPQueueForTest()
	socks := newScopedSOCKSFixture(t)
	var yaml string
	if originalPeer == nil {
		yaml = scopedSOCKSYAML(t, socks)
	} else {
		yaml = scopedSOCKSYAMLForPrimary(socks, originalPeer.listener.Addr())
	}
	yaml = strings.Replace(yaml, "{name: Review, type: select, proxies: [Inner, healthy-alt, DIRECT]}",
		"{name: Review, type: select, proxies: [Inner]}\n  - {name: Other, type: select, proxies: [healthy-alt, local-proxy]}", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml, map[string]string{"Other": "healthy-alt"})
	other := tunnel.Proxies()["Other"].Adapter().(*outboundgroup.Selector)
	planning := scopedEnhancementDNSPlanning(t, f)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	deny := false
	review, err := f.service.PreviewEnhancementGroupGrant(context.Background(), appservice.EnhancementGroupGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, GroupName: "Review",
		Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &deny, OtherGroupNames: []string{"Other"},
			DirectToProxy: &deny, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}})
	if err != nil {
		t.Fatal("public explicit cross-group review", err)
	}
	grant := scopedEnhancementIssue(t, f, review, 46901)
	core := scopedCollectionCore(t, f, planning)
	learner, err := f.service.PrepareRuntimeEnhancementTargetLearning(context.Background(), core)
	if err != nil {
		t.Fatal(err)
	}
	native, err := PrepareScopedEnhancementExecutionCollection(context.Background(), core, ScopedEnhancementLearnerHealth(learner))
	if err != nil {
		t.Fatal("real retained cross-root preparation", err)
	}
	if err := InstallScopedEnhancementExecutionCollection(context.Background(), native, nil); err != nil {
		t.Fatal(err)
	}
	oldStatus := tunnel.Status()
	tunnel.OnInnerLoading()
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	t.Cleanup(func() {
		tunnel.ClearRouteResolutionSelector()
		if oldStatus == tunnel.Running {
			tunnel.OnRunning()
		} else if oldStatus == tunnel.Inner {
			tunnel.OnInnerLoading()
		} else {
			tunnel.OnSuspend()
		}
	})
	s := installedScopedEnhancements.Load().sessions[0]
	if len(s.networks["tcp"].branches) != 2 {
		t.Fatal("named other group did not supply exactly original + retained selected alternate")
	}
	source := ruleauthority.Read()
	body, metadata, err := scopedTCPExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 1 {
		t.Fatal("actual cross-root full body", err)
	}
	if metadata.RouteSource != "netpilot" || metadata.RouteChangeReason != "fallback" || metadata.RouteOriginalAdapter != "Review" ||
		metadata.RouteGrantSHA256 != grant.Binding().RecordSHA256 {
		t.Fatal("cross-root fallback lost the executed route or grant", metadata.RouteSource, metadata.RouteChangeReason)
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	if len(rows) != 3 {
		t.Fatal("actual refused / returned / two-way closed receipts", len(rows))
	}
	var original, alternate string
	for _, w := range rows {
		if !w.Current() || w.Lease() == nil {
			t.Fatal("cross-root receipt lost opaque grant/native custody")
		}
		facts := w.Facts()
		if facts.Query.OriginalAdapter != "Review" || facts.Query.Target.Identity.Value != "scope.example" {
			t.Fatal("cross-root execution replaced actual original rule/target")
		}
		if facts.Kind == "adapter_error" {
			if originalPeer != nil && (facts.ErrorKind != "proxy_connect_rejected" || originalPeer.tcpConnects.Load() != 1) {
				t.Fatal("cold request did not record the peer's SOCKS5 CONNECT refusal")
			}
			original = facts.CandidateIdentity
		}
		if facts.Kind == "transport_closed" && facts.UploadBytes > 0 && facts.DownloadBytes >= uint64(len(body)) {
			alternate = facts.CandidateIdentity
		}
	}
	if original == "" || alternate == "" || original == alternate {
		t.Fatal("actual native root IDs were conflated")
	}
	if result, err := learner.Ingest(context.Background(), rows); err != nil || result.Accepted != 3 {
		t.Fatal("real cross-root evidence ingestion", result, err)
	}
	body, metadata, err = scopedTCPExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || socks.tcpConnects.Load() != 2 {
		t.Fatal("actual cross-root hot full body", err)
	}
	if originalPeer != nil && originalPeer.tcpConnects.Load() != 1 {
		t.Fatal("warm request returned to the rejecting SOCKS5 peer")
	}
	if metadata.RouteSource != "netpilot" || metadata.RouteGrantSHA256 != grant.Binding().RecordSHA256 {
		t.Fatal("warm cross-root selection lost the executed grant", metadata.RouteSource)
	}
	hot := DrainScopedEnhancementTCPOutcomes(64)
	if len(hot) != 2 {
		t.Fatal("hot path repeated original refused attempt", len(hot))
	}
	for _, w := range hot {
		if w.Facts().CandidateIdentity != alternate {
			t.Fatal("hot evidence selected a different unauthorized native root")
		}
	}
	if f.outer.Now() != "Inner" || f.inner.Now() != "local-proxy" || other.Now() != "healthy-alt" || ruleauthority.Read() != source {
		t.Fatal("cross-root optimization mutated original/alternate manual choice or publication")
	}
	// A changed alternate's actual native selection invalidates the old lease
	// branch, even after restoring an equal textual choice; no stale hot reuse.
	other.ForceSet("local-proxy")
	other.ForceSet("healthy-alt")
	if body, _, err := scopedTCPExchange(t, "scope.example"); err == nil || len(body) != 0 || socks.tcpConnects.Load() != 2 {
		t.Fatal("changed alternate revived prior hot custody or replayed through stale root", err)
	}
	if stale := DrainScopedEnhancementTCPOutcomes(64); len(stale) != 0 {
		t.Fatal("stale cross-root transfer produced accepted custody", len(stale))
	}
}

func TestScopedEnhancementUnnamedOtherGroupNeverBecomesSocketCandidate(t *testing.T) {
	drainScopedTCPQueueForTest()
	socks := newScopedSOCKSFixture(t)
	yaml := strings.Replace(scopedSOCKSYAML(t, socks), "{name: Review, type: select, proxies: [Inner, healthy-alt, DIRECT]}",
		"{name: Review, type: select, proxies: [Inner]}\n  - {name: Other, type: select, proxies: [healthy-alt, local-proxy]}", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, yaml, map[string]string{"Other": "healthy-alt"})
	planning := scopedEnhancementDNSPlanning(t, f)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	allow, deny := true, false
	review, err := f.service.PreviewEnhancementGroupGrant(context.Background(), appservice.EnhancementGroupGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, GroupName: "Review",
		Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &allow, OtherGroupNames: []string{},
			DirectToProxy: &deny, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}})
	if err != nil {
		t.Fatal(err)
	}
	lease := scopedEnhancementIssue(t, f, review, 46902)
	if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err != nil {
		t.Fatal(err)
	}
	if len(installedScopedEnhancements.Load().sessions[0].networks["tcp"].branches) != 1 {
		t.Fatal("within original group borrowed an unnamed healthy group")
	}
	oldStatus := tunnel.Status()
	tunnel.OnInnerLoading()
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	t.Cleanup(func() {
		tunnel.ClearRouteResolutionSelector()
		if oldStatus == tunnel.Running {
			tunnel.OnRunning()
		} else if oldStatus == tunnel.Inner {
			tunnel.OnInnerLoading()
		} else {
			tunnel.OnSuspend()
		}
	})
	if body, _, err := scopedTCPExchange(t, "scope.example"); err == nil || len(body) != 0 || socks.tcpConnects.Load() != 0 {
		t.Fatal("unnamed group received a real socket", err)
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	if len(rows) != 1 || rows[0].Facts().Kind != "adapter_error" || rows[0].Facts().ErrorKind != "connection_refused" {
		t.Fatal("denied cross-root generated alternate success/failure evidence", len(rows))
	}
}

// This is a native branch preparation positive and independent-permission
// negative, not a claim that localhost is a safe DIRECT target or that a
// production public full-body transfer was performed.
func TestScopedEnhancementExplicitProxyToDirectRetainsActualDirectRoot(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		enabled, within, embedded bool
	}{
		{"explicit_direction_allowed", true, false, false},
		{"within_group_does_not_grant_direction", false, true, true},
		{"membership_and_explicit_root_share_one_actual_direct_leaf", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			enabled := tc.enabled
			socks := newScopedSOCKSFixture(t)
			members := "[Inner]"
			if tc.embedded {
				members = "[Inner, DIRECT]"
			}
			yaml := strings.Replace(scopedSOCKSYAML(t, socks), "{name: Review, type: select, proxies: [Inner, healthy-alt, DIRECT]}", "{name: Review, type: select, proxies: "+members+"}", 1)
			f := newEnhancementGrantNativeFixtureWithYAML(t, yaml)
			planning := scopedEnhancementDNSPlanning(t, f)
			config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
			deny, within := false, tc.within
			review, err := f.service.PreviewEnhancementGroupGrant(context.Background(), appservice.EnhancementGroupGrantReviewRequest{
				ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
				CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, GroupName: "Review",
				Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &within, OtherGroupNames: []string{},
					DirectToProxy: &deny, ProxyToDirect: &enabled, ActiveProbe: &deny, Hedge: &deny}})
			if err != nil {
				t.Fatal(err)
			}
			lease := scopedEnhancementIssue(t, f, review, 46903)
			s, err := PrepareScopedEnhancementExecution(context.Background(), lease, planning)
			if err != nil {
				t.Fatal("committed direction/root preparation", err)
			}
			want := 1
			if enabled {
				want = 2
			}
			if len(s.networks["tcp"].branches) != want {
				t.Fatal("explicit actual direct root missing or direction silently borrowed", len(s.networks["tcp"].branches), want)
			}
			var retained tunnel.RouteScopedNativeRootIdentity
			for _, root := range lease.Binding().Roots {
				if root.Name == "DIRECT" {
					retained = tunnel.RouteScopedNativeRootIdentity{Name: root.Name, Kind: root.Kind, RuntimeIdentity: root.RuntimeIdentity, SemanticSHA256: root.SemanticSHA256, MemberSetSHA256: root.MemberSetSHA256}
				}
			}
			if enabled && (retained.Kind != "Direct" || retained.RuntimeIdentity == "" || !s.AllowsRouteScopedCandidateRoot(retained)) {
				t.Fatal("serialized name replaced actual Direct root provenance")
			}
			if !enabled && (retained.Name != "" || s.AllowsRouteScopedCandidateRoot(retained)) {
				t.Fatal("denied Direct became retained authority")
			}
			if enabled {
				retained.RuntimeIdentity += "-foreign"
				if s.AllowsRouteScopedCandidateRoot(retained) {
					t.Fatal("foreign runtime Direct identity accepted")
				}
			}
		})
	}
}
