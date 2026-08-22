package outboundgroup_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	G "github.com/metacubex/mihomo/adapter/outboundgroup"
	AP "github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/tunnel"
)

// L2 actual table/owner/capture integration, not sockets, Android or physical acceptance.
// Publication occurs only through tunnel.UpdateProxies; no clock, Current or owner mock.
func TestRouteNativeGroupInspectionActualTunnelPublicationAndRetirement(t *testing.T) {
	previousProxies, previousProviders, previousMode := tunnel.Proxies(), tunnel.Providers(), tunnel.Mode()
	var ownedProviders []*AP.ProxySetProvider
	var ownedProxies []C.Proxy
	t.Cleanup(func() {
		tunnel.UpdateProxies(previousProxies, previousProviders)
		tunnel.SetMode(previousMode)
		if !reflect.DeepEqual(tunnel.Proxies(), previousProxies) || !reflect.DeepEqual(tunnel.Providers(), previousProviders) || tunnel.Mode() != previousMode {
			t.Error("actual original native tables/mode were not restored")
		}
		for _, provider := range ownedProviders {
			if err := provider.Close(); err != nil {
				t.Error("owned provider cleanup", err)
			}
		}
		for _, proxy := range ownedProxies {
			if err := proxy.Close(); err != nil {
				t.Error("owned proxy cleanup", err)
			}
		}
	})
	parseProxy := func(name, kind string) C.Proxy {
		t.Helper()
		mapping := map[string]any{"name": name, "type": kind}
		if kind == "ss" {
			mapping["server"], mapping["port"] = "127.0.0.1", 1
			mapping["cipher"], mapping["password"] = "aes-128-gcm", "disposable-publication-fixture"
		}
		proxy, err := adapter.ParseProxy(mapping)
		if err != nil {
			t.Fatal(err)
		}
		ownedProxies = append(ownedProxies, proxy)
		return proxy
	}
	first, second := parseProxy("publication-first", "direct"), parseProxy("publication-second", "ss")
	makeProvider := func(label string, members *[]C.Proxy) *AP.ProxySetProvider {
		t.Helper()
		before := ruleauthority.Read()
		provider, err := AP.NewProxySetProvider("actual-publication-provider", 0, []map[string]any{{"type": "direct"}},
			func([]byte) ([]C.Proxy, error) { return append([]C.Proxy(nil), (*members)...), nil },
			resource.NewFileVehicle(filepath.Join(t.TempDir(), label+".yaml")), AP.NewHealthCheck(*members, "", 0, 0, true, nil))
		if err != nil {
			t.Fatal(err)
		}
		ownedProviders = append(ownedProviders, provider)
		owner := ruleauthority.ProviderOwnerOf(provider)
		if owner == nil || owner.Published(ruleauthority.Proxies) || !ruleauthority.Current(before) || before.Source() != ruleauthority.Read().Source() {
			t.Fatal("real private constructor borrowed or mutated live publication")
		}
		return provider
	}
	makeGroup := func(provider *AP.ProxySetProvider) (*G.Selector, C.Proxy) {
		t.Helper()
		group, err := G.NewSelector(G.GroupCommonOption{Name: "actual-publication-group"}, G.SelectorOption{}, first, []P.ProxyProvider{provider})
		if err != nil {
			t.Fatal(err)
		}
		wrapped := adapter.NewProxy(group)
		ownedProxies = append(ownedProxies, wrapped)
		return group, wrapped
	}
	inspect := func(group *G.Selector) C.RouteNativeGroupInspection {
		t.Helper()
		facts, err := group.RouteNativeGroupInspection()
		if err != nil || len(facts.Providers) != 1 {
			t.Fatal("real group inspection", err)
		}
		return facts
	}
	capture := func() (*tunnel.RouteNativeInspection, tunnel.RouteNativeObject) {
		t.Helper()
		current, err := tunnel.CaptureRouteNativeInspection()
		if err != nil || current == nil || !current.Current() || !current.Complete() {
			t.Fatal("real current complete table capture", err)
		}
		rows, err := current.Page(0, tunnel.MaxRouteAuthorityPageSize)
		if err != nil || len(rows) != current.Len() {
			t.Fatal("complete small actual capture page", err)
		}
		for _, row := range rows {
			if row.Name == "actual-publication-group" && row.IsGroup {
				return current, row
			}
		}
		t.Fatal("actual published group missing from native capture")
		return nil, tunnel.RouteNativeObject{}
	}
	tunnel.SetMode(tunnel.Rule)
	membersA := []C.Proxy{first, second}
	providerA := makeProvider("first-owner", &membersA)
	groupA, wrappedA := makeGroup(providerA)
	tableA := map[string]C.Proxy{"actual-publication-group": wrappedA, first.Name(): first, second.Name(): second}
	providersA := map[string]P.ProxyProvider{"actual-publication-provider": providerA}
	ownerA := ruleauthority.ProviderOwnerOf(providerA)
	tunnel.UpdateProxies(tableA, providersA)
	initialFacts := inspect(groupA)
	initial, initialRow := capture()
	beforeRepublish := ruleauthority.Read()
	tunnel.UpdateProxies(tableA, providersA) // Same actual objects, settings and member bytes.
	republished, republishedRow := capture()
	if !ownerA.Published(ruleauthority.Proxies) || ruleauthority.Current(beforeRepublish) || initial.Current() ||
		initial.Source() == republished.Source() || initial.SemanticSHA256() != republished.SemanticSHA256() ||
		initialRow.SettingsSHA256 != republishedRow.SettingsSHA256 || initialRow.MemberSetSHA256 != republishedRow.MemberSetSHA256 ||
		initialRow.SemanticSHA256 != republishedRow.SemanticSHA256 || !reflect.DeepEqual(initialFacts, inspect(groupA)) {
		t.Fatal("same-byte actual table republish confused source freshness with settings/members")
	}
	membersB := []C.Proxy{first, second}
	providerB := makeProvider("same-name-new-owner", &membersB)
	groupB, wrappedB := makeGroup(providerB)
	ownerB := ruleauthority.ProviderOwnerOf(providerB)
	if ownerA == ownerB {
		t.Fatal("distinct real provider wrappers shared an owner")
	}
	tableB := map[string]C.Proxy{"actual-publication-group": wrappedB, first.Name(): first, second.Name(): second}
	providersB := map[string]P.ProxyProvider{"actual-publication-provider": providerB}
	tunnel.UpdateProxies(tableB, providersB)
	replaced, replacedRow := capture()
	if ownerA.Published(ruleauthority.Proxies) || !ownerB.Published(ruleauthority.Proxies) || republished.Current() ||
		republished.Source() == replaced.Source() || republishedRow.RuntimeIdentity == replacedRow.RuntimeIdentity ||
		republishedRow.SettingsSHA256 != replacedRow.SettingsSHA256 || republishedRow.MemberSetSHA256 != replacedRow.MemberSetSHA256 ||
		republishedRow.SemanticSHA256 != replacedRow.SemanticSHA256 || !reflect.DeepEqual(initialFacts, inspect(groupB)) {
		t.Fatal("same-byte same-name replacement lost exact owner/source identity")
	}
	beforeLive := ruleauthority.Read()
	membersB = []C.Proxy{second, first}
	if _, same, err := providerB.SideUpdate([]byte("actual-owned-live-membership")); err != nil || same {
		t.Fatal("actual published provider membership update", err)
	}
	liveFacts := inspect(groupB)
	live, liveRow := capture()
	if ruleauthority.Current(beforeLive) || replaced.Current() || beforeLive.Source().ProxyRevision == live.Source().ProxyRevision ||
		beforeLive.Source().RuleRevision != live.Source().RuleRevision || liveFacts.Providers[0].Version != initialFacts.Providers[0].Version+1 ||
		liveFacts.SemanticsSHA256 != initialFacts.SemanticsSHA256 || !reflect.DeepEqual(liveFacts.EffectiveMembers, membersB) ||
		liveRow.SettingsSHA256 != replacedRow.SettingsSHA256 || liveRow.MemberSetSHA256 == replacedRow.MemberSetSHA256 ||
		liveRow.SemanticSHA256 == replacedRow.SemanticSHA256 {
		t.Fatal("real membership publication lost version/source or confused settings with member semantics")
	}
	beforeRetired := ruleauthority.Read()
	membersA = []C.Proxy{second}
	if _, same, err := providerA.SideUpdate([]byte("actual-retired-private-membership")); err != nil || same {
		t.Fatal("actual retired provider private update", err)
	}
	if ownerA.Published(ruleauthority.Proxies) || !ownerB.Published(ruleauthority.Proxies) || !ruleauthority.Current(beforeRetired) ||
		beforeRetired.Source() != ruleauthority.Read().Source() || !live.Current() || providerA.Version() != 1 ||
		!reflect.DeepEqual(providerA.Proxies(), membersA) || !reflect.DeepEqual(providerB.Proxies(), membersB) ||
		tunnel.Providers()["actual-publication-provider"] != providerB || tunnel.Proxies()["actual-publication-group"] != wrappedB ||
		!reflect.DeepEqual(inspect(groupB), liveFacts) {
		t.Fatal("retired real owner polluted newer same-name native table/capture")
	}
}
