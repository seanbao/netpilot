package mihomo

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/adapter/outboundgroup"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/seanbao/netpilot/internal/appservice"
)

func TestSelectorControlKeepsOrdinaryObservations(t *testing.T) {
	apply := func(t *testing.T, f enhancementGrantNativeFixture, member string) {
		t.Helper()
		receipt := selectGroupForTest(t, f.catalog.Catalog.Source.OwnerEpoch, "Inner", member, false, false, false)
		if f.inner.Now() != member || !slices.Equal(receipt.AppliedGroups, []string{"Inner"}) || receipt.ClosedConnections != 0 {
			t.Fatalf("unexpected live selector result: %+v current=%s", receipt, f.inner.Now())
		}
	}
	t.Run("yaml observation and retained owner", func(t *testing.T) {
		ordinarySelectorSourceActual(t, false, false, false, apply)
	})
	t.Run("capacity failure preserves selection", func(t *testing.T) {
		ordinarySelectorSourceActual(t, false, true, false, apply)
	})
}

func TestLiveSelectorSwitchAndResetRebuildFromFreshNativeCatalog(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	owner := f.catalog.Catalog.Source.OwnerEpoch
	installed := scopedMigrationBuildCatalog(t, f)
	for _, reset := range []bool{false, true} {
		previous := currentRouteAuthorityRead.header
		if _, err := applySelectorGroupSelection(f.service, owner, "Inner", "DIRECT", reset, false, false); err != nil {
			t.Fatal(err)
		}
		if _, err := ValidateRouteAuthorityCatalogReadJSON(previous.CaptureID); err == nil {
			t.Fatal("selector change left the old native capture usable")
		}
		next := scopedMigrationBuildCatalog(t, f) // First OP133 after the live command must succeed.
		current := currentRouteAuthorityRead.header
		if current.CaptureID == previous.CaptureID || current.Source.NativeEpoch <= previous.Source.NativeEpoch ||
			current.Source.ProxyRevision == previous.Source.ProxyRevision || current.NativeRuntimeToken != previous.NativeRuntimeToken ||
			next.CatalogExecution.CatalogIdentitySHA256 == installed.CatalogExecution.CatalogIdentitySHA256 {
			t.Fatal("selector rebuild did not bind the new publication on the same tunnel")
		}
		installed = next
	}
	previous := currentRouteAuthorityRead.header.CaptureID
	if _, err := applySelectorGroupSelection(f.service, owner+"-stale", "Inner", "DIRECT", false, false, false); err == nil {
		t.Fatal("a stale owner changed the selector")
	}
	scopedMigrationBuildCatalog(t, f)
	if currentRouteAuthorityRead.header.CaptureID != previous {
		t.Fatal("a rejected selector command discarded the current catalog")
	}
	ClearRouteAuthorityOwner(owner)
	if reply := scopedMigrationCatalogResponse(t, f); reply.GetError() == nil {
		t.Fatal("OP133 accepted a withdrawn native owner")
	}
}

func TestLiveSelectorSwitchRetainsMatchConsentAndAllowsFallback(t *testing.T) {
	ordinal := uint32(2)
	testLiveSelectorConsentAndFallback(t, &ordinal)
}

func TestLiveSelectorSwitchRetainsGroupConsentAndAllowsFallback(t *testing.T) {
	testLiveSelectorConsentAndFallback(t, nil)
}

// Only the initial MATCH or group consent goes through Preview/Confirm. A
// default member change must fence the old handles, yet the first OP133 on the
// same owner must allow a fresh scoped execution, including a real fallback.
func testLiveSelectorConsentAndFallback(t *testing.T, ruleOrdinal *uint32) {
	t.Helper()
	drainScopedTCPQueueForTest()
	primary, alt := newScopedSOCKSFixture(t), newScopedSOCKSFixture(t)
	f := newEnhancementGrantNativeFixtureWithYAML(t, scopedSOCKSYAMLForPrimary(alt, primary.listener.Addr()))
	owner := f.catalog.Catalog.Source.OwnerEpoch
	scopedMigrationIngress(t)
	build := func() {
		t.Helper()
		snapshot := scopedMigrationBuildCatalog(t, f)
		c := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
		current, ref, err := f.service.ReadRuntimeCatalogSnapshotReference(t.Context(), appservice.RuntimeCatalogAdmissionRequest{
			ProfileID: f.profile.ID, ExpectedStateVersion: c.StateVersion, ExpectedConfigurationRevision: c.ConfigurationRevision,
			ExpectedArtifactSHA256: f.catalog.Catalog.Source.ArtifactSHA256, NowUnixMS: time.Now().UnixMilli(),
		})
		if err != nil || ref == nil || current.Catalog.Source.OwnerEpoch != owner ||
			current.Catalog.IdentitySHA256 != snapshot.CatalogExecution.CatalogIdentitySHA256 {
			t.Fatal("first OP133 did not retain the new publication", err)
		}
		f.catalog = current
	}
	build()
	planning := scopedEnhancementDNSPlanning(t, f)
	native, _ := scopedMigrationInstall(t, f, planning, ruleOrdinal, 48801)
	grants, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
	if err != nil || len(grants.Slots) != 1 {
		t.Fatal("initial routing consent", err)
	}
	scopedMigrationBody(t, primary, "scope.example", 80, 2)
	var controlRevision uint64
	switchMember := func(resets ...bool) {
		t.Helper()
		old := native
		for _, reset := range resets {
			action := map[string]any{"profile_id": f.profile.ID, "expected_configuration_revision": f.catalog.Catalog.Source.ConfigurationRevision,
				"expected_control_revision": controlRevision}
			if reset {
				action["reset_group"] = map[string]string{"group_name": "Review"}
			} else {
				action["select"] = map[string]string{"group_name": "Review", "member_name": "healthy-alt"}
			}
			payload, err := json.Marshal(action)
			if err != nil {
				t.Fatal(err)
			}
			req := enhancementGrantNativeMutation(t, appservice.CoreMutationSetSelectorGroupSelection, payload, 48802+controlRevision)
			result, err := f.service.ExecuteCoreMutation(t.Context(), req)
			if err != nil || result == nil || result.State != appservice.MutationStateCommitted || result.SelectorGroupSelection == nil {
				t.Fatal("OP166 default preference", result, err)
			}
			controlRevision = result.SelectorGroupSelection.ControlRevision
			if _, err := applySelectorGroupSelection(f.service, owner, "Review", "healthy-alt", reset, false, false); err != nil {
				t.Fatal(err)
			}
		}
		if old.Current() {
			t.Fatal("previous selector execution remained current")
		}
		build()
		native, _ = scopedMigrationRefresh(t, f, planning, old)
		current, err := f.service.ReadEnhancementGrants(t.Context(), f.profile.ID)
		if err != nil || current.CollectionRevision != grants.CollectionRevision || !native.Current() || native.Len() != 1 || old.Current() {
			t.Fatal("manual choice lost or rewrote routing consent", err)
		}
	}
	switchMember(false)
	scopedMigrationBody(t, alt, "scope.example", 80, 2)
	if f.outer.Now() != "healthy-alt" || alt.httpRequests.Load() != 1 || primary.httpRequests.Load() != 1 {
		t.Fatal("manual preference did not become the new default")
	}
	alt.refuseTCP.Store(true)
	scopedMigrationBody(t, primary, "scope.example", 80, 3)
	if f.outer.Now() != "healthy-alt" || alt.httpRequests.Load() != 1 || primary.httpRequests.Load() != 2 {
		t.Fatal("scoped fallback pinned or mutated the selected member")
	}
	switchMember(false, true) // Re-select the same member and reset before the next OP133.
	scopedMigrationBody(t, primary, "scope.example", 80, 2)
	if f.outer.Now() != "Inner" || primary.httpRequests.Load() != 3 {
		t.Fatal("reset did not restore the original default")
	}
}

func TestSelectorControlResetGroupAndAll(t *testing.T) {
	content := strings.Replace(enhancementGrantNativeYAML, "name: Review, type: select, proxies:", "name: Review, type: select, default-selected: DIRECT, proxies:", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, content)
	owner := f.catalog.Catalog.Source.OwnerEpoch
	receipt := selectGroupForTest(t, owner, "Review", "ignored", true, false, false)
	if f.outer.Now() != "DIRECT" || f.inner.Now() != "local-proxy" || !slices.Equal(receipt.AppliedGroups, []string{"Review"}) {
		t.Fatalf("group reset did not restore YAML default: %+v Review=%s Inner=%s", receipt, f.outer.Now(), f.inner.Now())
	}
	selectGroupForTest(t, owner, "Review", "Inner", false, false, false)
	selectGroupForTest(t, owner, "Inner", "DIRECT", false, false, false)
	receipt = selectGroupForTest(t, owner, "", "", false, true, false)
	if f.outer.Now() != "DIRECT" || f.inner.Now() != "local-proxy" || !slices.IsSorted(receipt.AppliedGroups) ||
		!slices.Contains(receipt.AppliedGroups, "Inner") || !slices.Contains(receipt.AppliedGroups, "Review") || slices.Contains(receipt.AppliedGroups, "DIRECT") {
		t.Fatalf("reset all did not restore configured and first-member defaults: %+v Review=%s Inner=%s", receipt, f.outer.Now(), f.inner.Now())
	}
}

type changingSelectorProvider struct {
	P.ProxyProvider
	members []C.Proxy
	version uint32
}

func (p *changingSelectorProvider) Proxies() []C.Proxy       { return p.members }
func (p *changingSelectorProvider) Version() uint32          { return p.version }
func (*changingSelectorProvider) VehicleType() P.VehicleType { return P.Inline }

func TestSelectorControlResetsFollowChangedProviderOrder(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	owner := f.catalog.Catalog.Source.OwnerEpoch
	proxies := maps.Clone(tunnel.Proxies())
	a, b := proxies["local-proxy"], proxies["DIRECT"]
	p := &changingSelectorProvider{members: []C.Proxy{a, b}, version: 1}
	selector, err := outboundgroup.NewSelector(outboundgroup.GroupCommonOption{Name: "Provider", Use: []string{"demo"}},
		outboundgroup.SelectorOption{}, b, []P.ProxyProvider{p})
	if err != nil {
		t.Fatal(err)
	}
	proxies[selector.Name()] = adapter.NewProxy(selector)
	tunnel.UpdateProxies(proxies, tunnel.Providers())
	for _, resetAll := range []bool{false, true} {
		p.members = []C.Proxy{a, b}
		p.version++
		selectGroupForTest(t, owner, "Provider", b.Name(), false, false, false)
		selectGroupForTest(t, owner, "Provider", "", !resetAll, resetAll, false)
		if got := selector.Now(); got != a.Name() {
			t.Fatalf("reset (all=%v) chose %q, want first provider member %q", resetAll, got, a.Name())
		}
		p.members = []C.Proxy{b, a}
		p.version++
		if got := selector.Now(); got != b.Name() {
			t.Fatalf("reset (all=%v) pinned a previous provider member: %q", resetAll, got)
		}
	}
}

func TestSelectorControlReadsLiveMembershipAndSelection(t *testing.T) {
	content := strings.Replace(enhancementGrantNativeYAML, "proxy-groups:\n", `  - {name: local-extra, type: socks5, server: 127.0.0.1, port: 10}
proxy-providers:
  Demo:
    type: inline
    payload:
      - {name: edge-one, type: socks5, server: 127.0.0.1, port: 11}
      - {name: edge-two, type: direct}
      - {name: edge-excluded, type: socks5, server: 127.0.0.1, port: 13}
      - {name: unrelated, type: socks5, server: 127.0.0.1, port: 14}
proxy-groups:
  - {name: Provider, type: select, use: [Demo], filter: '^edge-', exclude-filter: 'excluded', default-selected: edge-two}
  - {name: Mixed, type: select, use: [Demo], proxies: [DIRECT], filter: '^edge-', exclude-filter: 'excluded'}
  - {name: Expanded, type: select, include-all: true, filter: '^(local-|edge-)', exclude-filter: 'excluded'}
  - {name: Local, type: select, include-all-proxies: true, filter: '^local-', exclude-filter: 'extra'}
  - {name: Auto, type: url-test, proxies: [DIRECT]}
`, 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, content)
	owner := f.catalog.Catalog.Source.OwnerEpoch
	// Match the real runtime sequence: initialize providers after parsing.
	demo := tunnel.Providers()["Demo"]
	if err := demo.Initial(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(10 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)
	index := slices.IndexFunc(demo.Proxies(), func(proxy C.Proxy) bool { return proxy.Name() == "edge-two" })
	if index == -1 {
		t.Fatal("provider did not load edge-two")
	}
	delay, err := demo.Proxies()[index].URLTest(t.Context(), server.URL, nil)
	if err != nil || delay == 0 {
		t.Fatalf("controlled provider latency measurement: %d, %v", delay, err)
	}
	read := func() (liveSelectorGroups, map[string]liveSelectorGroup) {
		t.Helper()
		encoded, err := ReadLiveSelectorGroupsJSON(owner)
		if err != nil {
			t.Fatal(err)
		}
		var snapshot liveSelectorGroups
		if err := json.Unmarshal([]byte(encoded), &snapshot); err != nil {
			t.Fatal(err)
		}
		groups := make(map[string]liveSelectorGroup)
		names := make([]string, 0, len(snapshot.Groups))
		for _, row := range snapshot.Groups {
			var group liveSelectorGroup
			if err := json.Unmarshal(row, &group); err != nil {
				t.Fatal(err)
			}
			groups[group.GroupName] = group
			names = append(names, group.GroupName)
		}
		if !snapshot.TunnelRunning || snapshot.OwnerEpoch != owner || snapshot.ProxyRevision == 0 ||
			!slices.Equal(names, []string{"Expanded", "GLOBAL", "Inner", "Local", "Mixed", "Provider", "Review"}) {
			t.Fatalf("unbound or unordered snapshot: %v %v", snapshot.ProxyRevision, names)
		}
		return snapshot, groups
	}
	initial, groups := read()
	for name, want := range map[string][]string{
		"Inner": {"local-proxy", "DIRECT"}, "Provider": {"edge-one", "edge-two"},
		"Mixed": {"DIRECT", "edge-one", "edge-two"}, "Local": {"local-proxy"},
		"Expanded": {"local-extra", "local-proxy", "edge-one", "edge-two"},
	} {
		group := groups[name]
		if !slices.Equal(group.EffectiveMembers, want) || group.UsesProvider != (name != "Inner") || group.ImplicitGlobal {
			t.Fatalf("%s members: %+v, want %v", name, group, want)
		}
	}
	if !groups["GLOBAL"].ImplicitGlobal || groups["Provider"].Now != "edge-two" || groups["Provider"].DefaultSelected != "edge-two" {
		t.Fatalf("unexpected default or GLOBAL: %+v", groups)
	}
	if delays := groups["Provider"].MemberLatencyMS; len(delays) != 1 || delays["edge-two"] != delay {
		t.Fatalf("provider latency was lost or fabricated: %v, measured %d", delays, delay)
	}
	unchanged, _ := read()
	if unchanged.ProxyRevision != initial.ProxyRevision {
		t.Fatal("read advanced the native publication")
	}
	selectGroupForTest(t, owner, "Provider", "edge-one", false, false, false)
	selected, groups := read()
	if groups["Provider"].Now != "edge-one" || selected.ProxyRevision <= initial.ProxyRevision {
		t.Fatalf("live selection is stale: %+v", groups["Provider"])
	}
	selectGroupForTest(t, owner, "Provider", "", true, false, false)
	reset, groups := read()
	if groups["Provider"].Now != "edge-two" || reset.ProxyRevision <= selected.ProxyRevision {
		t.Fatalf("live reset is stale: %+v", groups["Provider"])
	}
	if _, err := ReadLiveSelectorGroupsJSON(owner + "-stale"); !errors.Is(err, errRouteAuthorityReadStale) {
		t.Fatalf("stale owner read failed open: %v", err)
	}
	ClearRouteAuthorityOwner(owner)
	stopped, err := ReadLiveSelectorGroupsJSON("")
	if err != nil || stopped != `{"tunnel_running":false,"groups":[]}` {
		t.Fatalf("stopped snapshot = %s, %v", stopped, err)
	}
}

func TestSelectorControlDistinguishesAuthoredGlobal(t *testing.T) {
	content := strings.Replace(enhancementGrantNativeYAML, "proxy-groups:\n",
		"proxy-groups:\n  - {name: GLOBAL, type: select, proxies: [DIRECT]}\n", 1)
	f := newEnhancementGrantNativeFixtureWithYAML(t, content)
	global := readLiveSelectorGroup("GLOBAL", runtimeSelector(tunnel.Proxies()["GLOBAL"]))
	if global.ImplicitGlobal || global.UsesProvider || global.Now != "DIRECT" {
		t.Fatalf("authored GLOBAL misclassified for %s: %+v", f.profile.ID, global)
	}
}

func TestSelectorControlClosesOnlyMatchingTrackers(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	owner := f.catalog.Catalog.Source.OwnerEpoch
	manager := statistic.DefaultManager
	track := func(chain ...string) (statistic.Tracker, net.Conn) {
		t.Helper()
		client, peer := net.Pipe()
		proxies := tunnel.Proxies()
		conn := outbound.NewConn(client, proxies[chain[0]].Adapter())
		for _, name := range chain[1:] {
			conn.AppendToChains(proxies[name].Adapter())
		}
		tracker := statistic.NewTCPTracker(conn, manager, &C.Metadata{}, nil, 0, 0, false)
		t.Cleanup(func() {
			if manager.Get(tracker.ID()) != nil {
				_ = tracker.Close()
			}
			_ = peer.Close()
		})
		return tracker, peer
	}
	matching, matchingPeer := track("DIRECT", "Inner")
	nested, nestedPeer := track("DIRECT", "Inner", "Review")
	direct, _ := track("DIRECT")
	otherGroup, _ := track("DIRECT", "Review")

	receipt := selectGroupForTest(t, owner, "Inner", "DIRECT", false, false, false)
	if receipt.ClosedConnections != 0 || manager.Get(matching.ID()) == nil || manager.Get(nested.ID()) == nil {
		t.Fatal("a default switch closed existing connections", receipt)
	}
	receipt = selectGroupForTest(t, owner, "Inner", "", true, false, true)
	if receipt.ClosedConnections != 2 || manager.Get(direct.ID()) != direct || manager.Get(otherGroup.ID()) != otherGroup {
		t.Fatal("selector closure affected unrelated connections", receipt)
	}
	for _, pair := range []struct {
		tracker statistic.Tracker
		peer    net.Conn
	}{{matching, matchingPeer}, {nested, nestedPeer}} {
		if manager.Get(pair.tracker.ID()) != nil {
			t.Fatal("matching tracker remained live", pair.tracker.ID())
		}
		_ = pair.peer.SetWriteDeadline(time.Now().Add(time.Second))
		if _, err := pair.peer.Write([]byte{1}); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatal("matching tracker socket was not closed", err)
		}
	}
}

func TestSelectorControlStaleOwnerFailsClosed(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	owner := f.catalog.Catalog.Source.OwnerEpoch
	oldChoice := f.inner.Now()
	oldAuthority, err := tunnel.CurrentRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplySelectorGroupSelectionJSON(owner+"-stale", "Inner", "DIRECT", false, false, true); !errors.Is(err, errRouteAuthorityReadStale) {
		t.Fatalf("stale owner error = %v", err)
	}
	if _, err := ApplySelectorGroupSelectionJSON(owner, "DIRECT", "DIRECT", false, false, false); err == nil {
		t.Fatal("a non-selector proxy accepted a selection")
	}
	if _, err := ApplySelectorGroupSelectionJSON(owner, "Inner", "missing", false, false, false); err == nil {
		t.Fatal("an unavailable member accepted a selection")
	}
	current, err := tunnel.CurrentRouteAuthorityCatalog()
	if err != nil || current != oldAuthority || f.inner.Now() != oldChoice {
		t.Fatal("rejected request changed the selection or catalog")
	}
}

type gatedSelectorClose struct {
	net.Conn
	entered chan struct{}
	release chan struct{}
}

func (c *gatedSelectorClose) Close() error {
	close(c.entered)
	<-c.release
	return c.Conn.Close()
}

func TestSelectorControlReleasesOperationsBeforeClosingTrackers(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	owner := f.catalog.Catalog.Source.OwnerEpoch
	client, peer := net.Pipe()
	defer peer.Close()
	gated := &gatedSelectorClose{Conn: client, entered: make(chan struct{}), release: make(chan struct{})}
	defer func() {
		select {
		case <-gated.release:
		default:
			close(gated.release)
		}
	}()
	conn := outbound.NewConn(gated, f.inner)
	tracker := statistic.NewTCPTracker(conn, statistic.DefaultManager, &C.Metadata{}, nil, 0, 0, false)
	t.Cleanup(func() {
		if statistic.DefaultManager.Get(tracker.ID()) != nil {
			_ = tracker.Close()
		}
	})
	apply := make(chan error, 1)
	go func() {
		_, err := ApplySelectorGroupSelectionJSON(owner, "Inner", "DIRECT", false, false, true)
		apply <- err
	}()
	scopedQUICFallbackTake(t, gated.entered)
	read := make(chan error, 1)
	go func() {
		_, err := ReadLiveSelectorGroupsJSON(owner)
		read <- err
	}()
	if err := scopedQUICFallbackTake(t, read); err != nil {
		t.Fatal(err)
	}
	close(gated.release)
	if err := scopedQUICFallbackTake(t, apply); err != nil {
		t.Fatal(err)
	}
}

func TestSelectorControlInitialReplayPublishesUpdatedCatalog(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	old, err := tunnel.CurrentRouteAuthorityCatalog()
	if err != nil {
		t.Fatal(err)
	}
	ClearRouteAuthorityOwner(f.catalog.Catalog.Source.OwnerEpoch)
	encoded, err := ApplyInitialSelectorOverridesJSON(`{"Inner":"DIRECT"}`)
	if got := selectorTestReceipt(t, encoded, err); !slices.Equal(got.AppliedGroups, []string{"Inner"}) {
		t.Fatal(got)
	}
	current, err := tunnel.CurrentRouteAuthorityCatalog()
	if err != nil || current == old {
		t.Fatalf("cold-start selector replay did not publish current route authority: %v", err)
	}
}

func TestSelectorControlReplaysValidOverrides(t *testing.T) {
	f := newEnhancementGrantNativeFixture(t)
	ClearRouteAuthorityOwner(f.catalog.Catalog.Source.OwnerEpoch)
	encoded, err := ApplyInitialSelectorOverridesJSON(`{"Review":"DIRECT","Inner":"DIRECT","missing":"DIRECT","DIRECT":"missing"}`)
	if got := selectorTestReceipt(t, encoded, err); !slices.Equal(got.AppliedGroups, []string{"Inner", "Review"}) || got.ClosedConnections != 0 {
		t.Fatalf("replay receipt = %+v", got)
	}
	encoded, err = ApplyInitialSelectorOverridesJSON(`{"Inner":"missing"}`)
	if got := selectorTestReceipt(t, encoded, err); len(got.AppliedGroups) != 0 || f.inner.Now() != "DIRECT" || f.outer.Now() != "DIRECT" {
		t.Fatalf("invalid replay changed a valid choice: %+v", got)
	}
}

func selectGroupForTest(t *testing.T, owner, group, member string, reset, resetAll, closeExisting bool) selectorSelectionReceipt {
	t.Helper()
	encoded, err := ApplySelectorGroupSelectionJSON(owner, group, member, reset, resetAll, closeExisting)
	return selectorTestReceipt(t, encoded, err)
}

func selectorTestReceipt(t *testing.T, encoded string, err error) selectorSelectionReceipt {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	var receipt selectorSelectionReceipt
	if err := json.Unmarshal([]byte(encoded), &receipt); err != nil {
		t.Fatal(err)
	}
	return receipt
}

type inventoryMember struct {
	C.Proxy
	label string
}

func (m inventoryMember) Name() string { return m.label }
func TestSelectorInventoryKeepsCurrentBeyondBoundedRoster(t *testing.T) {
	proxy := adapter.NewProxy(outbound.NewDirect())
	p := &changingSelectorProvider{version: 1}
	for i := 1; i <= 513; i++ {
		p.members = append(p.members, inventoryMember{proxy, fmt.Sprintf("member-%03d", i)})
	}
	selector, err := outboundgroup.NewSelector(outboundgroup.GroupCommonOption{Name: "Large", Use: []string{"demo"}}, outboundgroup.SelectorOption{}, proxy, []P.ProxyProvider{p})
	if err != nil {
		t.Fatal(err)
	}
	if err := selector.Set("member-513"); err != nil {
		t.Fatal(err)
	}
	g := readLiveSelectorGroup("Large", selector)
	if len(g.EffectiveMembers) != 512 || g.EffectiveMembers[511] != "member-512" || g.Now != "member-513" || slices.Contains(g.EffectiveMembers, g.Now) {
		t.Fatal("incorrect bounded inventory", g.Now, len(g.EffectiveMembers))
	}
}
