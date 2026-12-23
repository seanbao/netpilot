package outboundgroup

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	AP "github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
)

// No virtual method, including Name/Type, is safe on an opaque implementation.
type routeInspectionTrapProxy struct {
	C.Proxy
	calls int
}

func (p *routeInspectionTrapProxy) poison()                           { p.calls++; panic("opaque proxy invoked") }
func (p *routeInspectionTrapProxy) Name() string                      { p.poison(); return "spoof" }
func (p *routeInspectionTrapProxy) Type() C.AdapterType               { p.poison(); return C.Direct }
func (p *routeInspectionTrapProxy) Adapter() C.ProxyAdapter           { p.poison(); return nil }
func (p *routeInspectionTrapProxy) MarshalJSON() ([]byte, error)      { p.poison(); return nil, nil }
func (p *routeInspectionTrapProxy) Unwrap(*C.Metadata, bool) C.Proxy  { p.poison(); return nil }
func (p *routeInspectionTrapProxy) SupportUDP() bool                  { p.poison(); return true }
func (p *routeInspectionTrapProxy) AliveForTestUrl(string) bool       { p.poison(); return true }
func (p *routeInspectionTrapProxy) LastDelayForTestUrl(string) uint16 { p.poison(); return 0 }
func (p *routeInspectionTrapProxy) URLTest(context.Context, string, utils.IntRanges[uint16]) (uint16, error) {
	p.poison()
	return 0, nil
}
func (p *routeInspectionTrapProxy) DialContext(context.Context, *C.Metadata) (C.Conn, error) {
	p.poison()
	return nil, nil
}
func (p *routeInspectionTrapProxy) ListenPacketContext(context.Context, *C.Metadata) (C.PacketConn, error) {
	p.poison()
	return nil, nil
}

type routeInspectionTrapProvider struct {
	P.ProxyProvider
	calls int
}

func (p *routeInspectionTrapProvider) poison()                    { p.calls++; panic("opaque provider invoked") }
func (p *routeInspectionTrapProvider) Name() string               { p.poison(); return "spoof" }
func (p *routeInspectionTrapProvider) Type() P.ProviderType       { p.poison(); return P.Proxy }
func (p *routeInspectionTrapProvider) VehicleType() P.VehicleType { p.poison(); return P.HTTP }
func (p *routeInspectionTrapProvider) Version() uint32            { p.poison(); return 1 }
func (p *routeInspectionTrapProvider) AuthorityTracked() bool     { p.poison(); return true }
func (p *routeInspectionTrapProvider) Proxies() []C.Proxy         { p.poison(); return nil }
func (p *routeInspectionTrapProvider) Touch()                     { p.poison() }
func (p *routeInspectionTrapProvider) HealthCheck()               { p.poison() }
func (p *routeInspectionTrapProvider) Initial() error             { p.poison(); return nil }
func (p *routeInspectionTrapProvider) Update() error              { p.poison(); return nil }

type routeInspectionTrapVehicle struct {
	P.Vehicle
	calls int
}

func (v *routeInspectionTrapVehicle) Type() P.VehicleType { v.calls++; panic("opaque vehicle invoked") }

func routeInspectionProxy(t *testing.T, name, kind string) C.Proxy {
	t.Helper()
	mapping := map[string]any{"name": name, "type": kind}
	if kind == "ss" {
		mapping["server"] = "127.0.0.1"
		mapping["port"] = 1
		mapping["cipher"] = "aes-128-gcm"
		mapping["password"] = "disposable-host-fixture"
	}
	p, err := adapter.ParseProxy(mapping)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// The parser is a bounded test port returning real immutable native wrappers;
// the provider, publication/version logic and filtering are production code.
// No Initial/Touch/health/network process is started.
func routeInspectionProvider(t *testing.T, name string, vehicle P.VehicleType, members []C.Proxy) P.ProxyProvider {
	t.Helper()
	hc := AP.NewHealthCheck(members, "", 0, 0, true, nil)
	parser := func([]byte) ([]C.Proxy, error) { return append([]C.Proxy(nil), members...), nil }
	var pd P.ProxyProvider
	var err error
	switch vehicle {
	case P.Compatible:
		pd, err = AP.NewCompatibleProvider(name, members, hc)
	case P.Inline:
		pd, err = AP.NewInlineProvider(name, nil, parser, hc)
	case P.File, P.HTTP:
		path := filepath.Join(t.TempDir(), "provider-fixture.yaml")
		var source P.Vehicle = resource.NewFileVehicle(path)
		if vehicle == P.HTTP {
			source = resource.NewHTTPVehicle("https://inspection.invalid/never-read", path, "", nil, time.Second, 1024)
		}
		pd, err = AP.NewProxySetProvider(name, 0, []map[string]any{{"type": "direct", "name": "parser-fixture"}}, parser, source, hc)
	default:
		t.Fatalf("unsupported test provider vehicle %v", vehicle)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closer, ok := pd.(interface{ Close() error }); ok {
			_ = closer.Close()
		}
	})
	return pd
}
func routeInspectionFixture(t *testing.T) (C.Proxy, C.Proxy, P.ProxyProvider) {
	t.Helper()
	first, second := routeInspectionProxy(t, "first", "direct"), routeInspectionProxy(t, "second", "ss")
	return first, second, routeInspectionProvider(t, "fixture", P.Inline, []C.Proxy{first, second})
}

func TestRouteNativeGroupInspectionPureModesAndCaches(t *testing.T) {
	first, second, pd := routeInspectionFixture(t)
	providers := []P.ProxyProvider{pd}
	option := GroupCommonOption{Name: "fixture-group", URL: "https://inspection.invalid/check", Interval: 300, Lazy: true, DisableUDP: true}
	s, _ := NewSelector(option, SelectorOption{}, first, providers)
	f, _ := NewFallback(option, FallbackOption{}, first, providers)
	u, _ := NewURLTest(option, URLTestOption{Tolerance: 31}, first, providers)
	// Cache/default raw selection is not evidence of user consent.
	f.selected.Store("unresolved-pin")
	u.selected.Store("unresolved-pin")
	u.fastNode = second
	cacheMembers := []C.Proxy{first, second}
	u.cacheFor(cacheMembers).Do(func() (C.Proxy, error) { return first, nil })
	type testGroup struct {
		inspector                C.RouteNativeGroupInspector
		base                     *GroupBase
		mode, selected, strategy string
	}
	groups := []testGroup{{s, s.GroupBase, "selector", "", "manual-select"}, {f, f.GroupBase, "manual_override", "unresolved-pin", "fallback"}, {u, u.GroupBase, "manual_override", "unresolved-pin", "url-test"}}
	for _, strategy := range []string{"", "round-robin", "sticky-sessions"} {
		lb, err := NewLoadBalance(option, LoadBalanceOption{Strategy: strategy}, first, providers)
		if err != nil {
			t.Fatal(err)
		}
		lb.strategyFn = func([]C.Proxy, *C.Metadata, bool) C.Proxy { panic("inspection ran balancing") }
		expected := strategy
		if expected == "" {
			expected = "consistent-hashing"
		}
		groups = append(groups, testGroup{lb, lb.GroupBase, "native_auto", "", expected})
	}
	for _, group := range groups {
		t.Run(group.strategy, func(t *testing.T) {
			group.base.providerVersions = []uint32{999}
			group.base.providerProxies = []C.Proxy{second}
			group.base.failedTimes = 4
			before := ruleauthority.Read()
			out, err := group.inspector.RouteNativeGroupInspection()
			if err != nil {
				t.Fatal(err)
			}
			if out.Name != option.Name || out.SelectionMode != group.mode || out.RawSelected != group.selected || out.Strategy != group.strategy || !out.DisableUDP || out.EmptyFallbackUsed || out.EmptyFallback != first || !reflect.DeepEqual(out.EffectiveMembers, []C.Proxy{first, second}) || len(out.Providers) != 1 || out.Providers[0].Version != pd.Version() || len(out.SemanticsSHA256) != 71 {
				t.Fatalf("incorrect inspection: %+v", out)
			}
			rechecked, err := group.inspector.ReinspectRouteNativeGroup(&out)
			if err != nil || !reflect.DeepEqual(rechecked, out) || &rechecked.EffectiveMembers[0] != &out.EffectiveMembers[0] || &rechecked.Providers[0] != &out.Providers[0] {
				t.Fatal("unfiltered reinspection failed to compare detached input in place")
			}
			base, embedded := group.inspector.RouteNativeGroupAnchors()
			if base != group.base || embedded != group.base.Base {
				t.Fatal("wrong live group identity")
			}
			out.EffectiveMembers[0] = second
			if _, err := group.inspector.ReinspectRouteNativeGroup(&out); err == nil {
				t.Fatal("wrong member identity accepted")
			}
			out.EffectiveMembers[0] = first
			out.Providers[0].Name = "mutated-copy"
			if _, err := group.inspector.ReinspectRouteNativeGroup(&out); err == nil {
				t.Fatal("changed provider accepted")
			}
			again, err := group.inspector.RouteNativeGroupInspection()
			if err != nil || again.EffectiveMembers[0] != first || again.Providers[0].Name != pd.Name() || again.SemanticsSHA256 != out.SemanticsSHA256 {
				t.Fatal("output aliases source or is unstable")
			}
			if !ruleauthority.Current(before) || !reflect.DeepEqual(group.base.providerVersions, []uint32{999}) || !reflect.DeepEqual(group.base.providerProxies, []C.Proxy{second}) || group.base.failedTimes != 4 {
				t.Fatal("source/cache/health changed")
			}
		})
	}
	if f.selected.Load() != "unresolved-pin" || u.selected.Load() != "unresolved-pin" || u.fastNode != second {
		t.Fatal("manual/fast state changed")
	}
	cached, _, shared := u.cacheFor(cacheMembers).Do(func() (C.Proxy, error) { t.Fatal("url-test cache reset"); return nil, nil })
	if cached != first || !shared {
		t.Fatal("cached result changed")
	}
	f.selected.Store("")
	u.selected.Store("")
	for _, group := range []C.RouteNativeGroupInspector{f, u} {
		out, err := group.RouteNativeGroupInspection()
		if err != nil || out.SelectionMode != "native_auto" || out.RawSelected != "" {
			t.Fatal("automatic mode lost")
		}
	}
}

func TestRouteNativeGroupInspectionFilteringMatchesOrdinary(t *testing.T) {
	a, b, c, z := routeInspectionProxy(t, "a", "direct"), routeInspectionProxy(t, "b", "ss"), routeInspectionProxy(t, "c", "direct"), routeInspectionProxy(t, "z", "direct")
	for _, test := range []struct {
		name, filter, exclude, excludeType string
		want                               []string
	}{
		{"unfiltered-order", "", "", "", []string{"b", "a", "a", "c", "z", "a"}},
		{"compatible-bypasses-filter", "^a$", "", "", []string{"a", "z", "a"}},
		{"multi-filter-global-order", "^a$`^b$", "", "", []string{"a", "b", "z"}},
		{"exclusion-and-type", "^a$`^b$", "^z$", "shadowsocks", []string{"a"}},
		{"empty-effective-fallback", "^missing$", ".*", "", []string{"fallback"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			pds := []P.ProxyProvider{routeInspectionProvider(t, "http", P.HTTP, []C.Proxy{b, a, a}), routeInspectionProvider(t, "file", P.File, []C.Proxy{c}), routeInspectionProvider(t, "compatible", P.Compatible, []C.Proxy{z, a})}
			fallback := routeInspectionProxy(t, "fallback", "direct")
			s, _ := NewSelector(GroupCommonOption{Name: "filtered", Filter: test.filter, ExcludeFilter: test.exclude, ExcludeType: test.excludeType}, SelectorOption{}, fallback, pds)
			out, err := s.RouteNativeGroupInspection()
			if err != nil {
				t.Fatal(err)
			}
			names := []string{}
			for _, p := range out.EffectiveMembers {
				names = append(names, p.Name())
			}
			if !reflect.DeepEqual(names, test.want) || !reflect.DeepEqual(out.EffectiveMembers, s.GetProxies(false)) {
				t.Fatalf("native mismatch: %v expected %v", names, test.want)
			}
			if out.EmptyFallbackUsed != (test.name == "empty-effective-fallback") {
				t.Fatal("fallback provenance lost")
			}
		})
	}
}

func TestRouteNativeGroupInspectionSemanticsAndManualABA(t *testing.T) {
	first, second, _ := routeInspectionFixture(t)
	// This provider has not entered the actual tunnel table. SideUpdate changes
	// its private membership/version, never the process publication source. The
	// external-package publication test covers the real UpdateProxies positive.
	members := []C.Proxy{first, second}
	hc := AP.NewHealthCheck(members, "", 0, 0, true, nil)
	constructorSource := ruleauthority.Read()
	pd, err := AP.NewProxySetProvider("published", 0, []map[string]any{{"type": "direct"}}, func([]byte) ([]C.Proxy, error) { return append([]C.Proxy(nil), members...), nil }, resource.NewFileVehicle(filepath.Join(t.TempDir(), "published.yaml")), hc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pd.Close() })
	owner := ruleauthority.ProviderOwnerOf(pd)
	if owner == nil || owner.Published(ruleauthority.Proxies) || !ruleauthority.Current(constructorSource) {
		t.Fatal("private provider constructor changed publication authority")
	}
	s, _ := NewSelector(GroupCommonOption{Name: "manual"}, SelectorOption{}, first, []P.ProxyProvider{pd})
	initial, err := s.RouteNativeGroupInspection()
	if err != nil {
		t.Fatal(err)
	}
	before := ruleauthority.Read()
	s.ForceSet("second")
	manual, err := s.RouteNativeGroupInspection()
	if err != nil || manual.RawSelected != "second" || manual.SemanticsSHA256 != initial.SemanticsSHA256 || ruleauthority.Current(before) {
		t.Fatal("selector preference must update the live choice and retire execution without changing the configured group")
	}
	s.ForceSet("")
	after, err := s.RouteNativeGroupInspection()
	if err != nil || initial.SemanticsSHA256 != after.SemanticsSHA256 || ruleauthority.Current(before) {
		t.Fatal("semantic equality confused with ABA freshness")
	}
	before = ruleauthority.Read()
	members = []C.Proxy{second, first}
	if _, same, err := pd.SideUpdate([]byte("actual-disposable-publication")); err != nil || same {
		t.Fatalf("real private membership update failed: %v", err)
	}
	changed, err := s.RouteNativeGroupInspection()
	if err != nil || changed.SemanticsSHA256 != initial.SemanticsSHA256 || changed.Providers[0].Version == initial.Providers[0].Version || !ruleauthority.Current(before) || before.Source() != ruleauthority.Read().Source() || owner.Published(ruleauthority.Proxies) || !reflect.DeepEqual(changed.EffectiveMembers, members) {
		t.Fatalf("private membership confused with publication/settings: err=%v settings_equal=%v version_changed=%v source_current=%v members_equal=%v owner_published=%v", err,
			changed.SemanticsSHA256 == initial.SemanticsSHA256, changed.Providers[0].Version != initial.Providers[0].Version,
			ruleauthority.Current(before), reflect.DeepEqual(changed.EffectiveMembers, members), owner.Published(ruleauthority.Proxies))
	}
	options := []GroupCommonOption{{Name: "manual", Filter: ".*"}, {Name: "manual", ExcludeFilter: "^absent$"}, {Name: "manual", ExcludeType: "http"}, {Name: "manual", Interval: 300}, {Name: "manual", Lazy: true}, {Name: "manual", DisableUDP: true}, {Name: "manual", TestTimeout: 10}, {Name: "manual", MaxFailedTimes: 9}}
	for _, option := range options {
		other, _ := NewSelector(option, SelectorOption{}, first, []P.ProxyProvider{pd})
		got, err := other.RouteNativeGroupInspection()
		if err != nil || got.SemanticsSHA256 == changed.SemanticsSHA256 {
			t.Fatalf("settings omitted: %+v %v", option, err)
		}
	}
	locked, _ := NewSelector(GroupCommonOption{Name: "manual"}, SelectorOption{DefaultSelected: "second"}, first, []P.ProxyProvider{pd})
	locked.selected.Store("")
	got, err := locked.RouteNativeGroupInspection()
	if err != nil || got.SemanticsSHA256 == changed.SemanticsSHA256 {
		t.Fatal("default selection omitted")
	}
	baseline, _ := NewURLTest(GroupCommonOption{Name: "algorithm", URL: "https://inspection.invalid/a", ExpectedStatus: "200"}, URLTestOption{Tolerance: 1}, first, []P.ProxyProvider{pd})
	base, err := baseline.RouteNativeGroupInspection()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		url, status string
		tolerance   uint16
	}{{"https://inspection.invalid/b", "200", 1}, {"https://inspection.invalid/a", "201", 1}, {"https://inspection.invalid/a", "200", 2}} {
		other, _ := NewURLTest(GroupCommonOption{Name: "algorithm", URL: test.url, ExpectedStatus: test.status}, URLTestOption{Tolerance: test.tolerance}, first, []P.ProxyProvider{pd})
		got, err := other.RouteNativeGroupInspection()
		if err != nil || got.SemanticsSHA256 == base.SemanticsSHA256 {
			t.Fatal("algorithm parameters omitted")
		}
	}
}

func TestRouteNativeAutomaticOverrideStillChangesAlgorithmSemantics(t *testing.T) {
	first, _, pd := routeInspectionFixture(t)
	option := GroupCommonOption{Name: "auto", URL: "https://inspection.invalid/check"}
	f, _ := NewFallback(option, FallbackOption{}, first, []P.ProxyProvider{pd})
	u, _ := NewURLTest(option, URLTestOption{}, first, []P.ProxyProvider{pd})
	for _, group := range []interface {
		C.RouteNativeGroupInspector
		ForceSet(string)
	}{f, u} {
		baseline, err := group.RouteNativeGroupInspection()
		if err != nil {
			t.Fatal(err)
		}
		group.ForceSet("first")
		pinned, err := group.RouteNativeGroupInspection()
		if err != nil || pinned.SelectionMode != "manual_override" || pinned.SemanticsSHA256 == baseline.SemanticsSHA256 {
			t.Fatal("manual override of an automatic algorithm was treated as a selector preference")
		}
		group.ForceSet("second")
		moved, err := group.RouteNativeGroupInspection()
		if err != nil || moved.SemanticsSHA256 == pinned.SemanticsSHA256 {
			t.Fatal("automatic group manual override lost its chosen member identity")
		}
	}
}

func TestRouteNativeGroupInspectionPreservesRoundRobinAndRegexBudget(t *testing.T) {
	first, second := routeInspectionProxy(t, "first", "direct"), routeInspectionProxy(t, "second", "direct")
	pd := routeInspectionProvider(t, "round-robin", P.Inline, []C.Proxy{first, second})
	lb, err := NewLoadBalance(GroupCommonOption{Name: "round-robin"}, LoadBalanceOption{Strategy: "round-robin"}, first, []P.ProxyProvider{pd})
	if err != nil {
		t.Fatal(err)
	}
	// Ordinary control legitimately touches provider/health but no sockets.
	if selected := lb.Unwrap(&C.Metadata{}, true); selected != first {
		t.Fatal("ordinary first choice changed")
	}
	firstState, _ := first.MarshalJSON()
	secondState, _ := second.MarshalJSON()
	before := ruleauthority.Read()
	for i := 0; i < 3; i++ {
		if _, err := lb.RouteNativeGroupInspection(); err != nil {
			t.Fatal(err)
		}
	}
	firstAfter, _ := first.MarshalJSON()
	secondAfter, _ := second.MarshalJSON()
	if !reflect.DeepEqual(firstState, firstAfter) || !reflect.DeepEqual(secondState, secondAfter) || !ruleauthority.Current(before) {
		t.Fatal("health/source mutated")
	}
	if selected := lb.Unwrap(&C.Metadata{}, true); selected != second {
		t.Fatal("round-robin advanced")
	}
	hostile := routeInspectionProvider(t, "hostile", P.Inline, []C.Proxy{routeInspectionProxy(t, strings.Repeat("a", 250)+"!", "direct")})
	s, _ := NewSelector(GroupCommonOption{Name: "budget", Filter: "(a+)+$"}, SelectorOption{}, first, []P.ProxyProvider{hostile})
	nativeTimeout := s.filterRegs[0].MatchTimeout
	start := time.Now()
	if _, err := s.RouteNativeGroupInspection(); !errors.Is(err, ErrRouteNativeGroupInspection) {
		t.Fatal("hostile regex did not fail closed")
	}
	if time.Since(start) > 2*time.Second || s.filterRegs[0].MatchTimeout != nativeTimeout || s.providerVersions != nil || s.providerProxies != nil {
		t.Fatal("native regexp/cache mutated or budget exceeded")
	}
}

func TestRouteNativeGroupInspectionBoundsAndUnknownFailClosed(t *testing.T) {
	first := routeInspectionProxy(t, "first", "direct")
	for _, test := range []struct {
		name      string
		configure func(*testing.T, *Selector)
	}{
		{"nil-provider", func(_ *testing.T, s *Selector) { s.providers[0] = nil }},
		{"typed-nil-provider", func(_ *testing.T, s *Selector) { var pd *AP.InlineProvider; s.providers[0] = pd }},
		{"opaque-provider-spoof-tracked", func(t *testing.T, s *Selector) {
			pd := &routeInspectionTrapProvider{}
			s.providers[0] = pd
			t.Cleanup(func() {
				if pd.calls != 0 {
					t.Fatalf("opaque provider called %d getters", pd.calls)
				}
			})
		}},
		{"opaque-vehicle", func(t *testing.T, s *Selector) {
			v := &routeInspectionTrapVehicle{}
			hc := AP.NewHealthCheck([]C.Proxy{first}, "", 0, 0, true, nil)
			pd, err := AP.NewProxySetProvider("opaque-vehicle", 0, nil, func([]byte) ([]C.Proxy, error) { return nil, nil }, v, hc)
			if err != nil {
				t.Fatal(err)
			}
			s.providers[0] = pd
			t.Cleanup(func() {
				_ = pd.Close()
				if v.calls != 0 {
					t.Fatalf("opaque vehicle called %d getters", v.calls)
				}
			})
		}},
		{"nil-member", func(t *testing.T, s *Selector) {
			s.providers[0] = routeInspectionProvider(t, "nil-member", P.Inline, []C.Proxy{nil})
		}},
		{"opaque-member", func(t *testing.T, s *Selector) {
			p := &routeInspectionTrapProxy{}
			s.providers[0] = routeInspectionProvider(t, "opaque", P.Inline, []C.Proxy{p})
			t.Cleanup(func() {
				if p.calls != 0 {
					t.Fatalf("opaque member called %d methods", p.calls)
				}
			})
		}},
		{"opaque-wrapped-member", func(t *testing.T, s *Selector) {
			p := &routeInspectionTrapProxy{}
			wrapped := adapter.NewProxy(p)
			s.providers[0] = routeInspectionProvider(t, "opaque-wrapped", P.Inline, []C.Proxy{wrapped})
			t.Cleanup(func() {
				if p.calls != 0 {
					t.Fatalf("wrapped opaque called %d methods", p.calls)
				}
			})
		}},
		{"member-overflow", func(t *testing.T, s *Selector) {
			members := make([]C.Proxy, C.MaxRouteNativeGroupMembers+1)
			for i := range members {
				members[i] = first
			}
			s.providers[0] = routeInspectionProvider(t, "overflow", P.Inline, members)
		}},
		{"provider-overflow", func(_ *testing.T, s *Selector) {
			pd := s.providers[0]
			s.providers = make([]P.ProxyProvider, C.MaxRouteNativeGroupProviders+1)
			for i := range s.providers {
				s.providers[i] = pd
			}
		}},
		{"nil-fallback", func(_ *testing.T, s *Selector) { s.emptyFallback = nil }},
		{"opaque-fallback", func(t *testing.T, s *Selector) {
			p := &routeInspectionTrapProxy{}
			s.emptyFallback = p
			t.Cleanup(func() {
				if p.calls != 0 {
					t.Fatalf("opaque fallback called %d methods", p.calls)
				}
			})
		}},
		{"group-fallback", func(_ *testing.T, s *Selector) {
			nested, _ := NewSelector(GroupCommonOption{Name: "nested"}, SelectorOption{}, first, s.providers)
			s.emptyFallback = adapter.NewProxy(nested)
		}},
		{"removed-relay", func(_ *testing.T, s *Selector) {
			s.GroupBase = NewGroupBase(GroupBaseOption{Name: "relay", Type: C.Relay, Providers: s.providers, EmptyFallback: first})
		}},
		{"bad-filter", func(_ *testing.T, s *Selector) { s.routeFilter = "(" }},
		{"too-many-filters", func(_ *testing.T, s *Selector) { s.routeFilter = strings.Repeat("a`", 64) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, _ := NewSelector(GroupCommonOption{Name: "bounded"}, SelectorOption{}, first, []P.ProxyProvider{routeInspectionProvider(t, "known", P.Inline, []C.Proxy{first})})
			test.configure(t, s)
			out, err := s.RouteNativeGroupInspection()
			if !errors.Is(err, ErrRouteNativeGroupInspection) || !reflect.DeepEqual(out, C.RouteNativeGroupInspection{}) {
				t.Fatalf("unknown/partial admitted: %+v %v", out, err)
			}
		})
	}
	for _, inspector := range []C.RouteNativeGroupInspector{(*Selector)(nil), (*URLTest)(nil), (*Fallback)(nil), (*LoadBalance)(nil)} {
		if _, err := inspector.RouteNativeGroupInspection(); err == nil {
			t.Fatal("nil group admitted")
		}
	}
}

func TestRouteNativeGroupInspectionRealProviderAndExactCapacity(t *testing.T) {
	first := routeInspectionProxy(t, "first", "direct")
	members := make([]C.Proxy, C.MaxRouteNativeGroupMembers)
	for i := range members {
		members[i] = first
	}
	pd := routeInspectionProvider(t, "real-compatible", P.Compatible, members)
	s, _ := NewSelector(GroupCommonOption{Name: "exact"}, SelectorOption{}, first, []P.ProxyProvider{pd})
	before := ruleauthority.Read()
	out, err := s.RouteNativeGroupInspection()
	if err != nil || len(out.EffectiveMembers) != C.MaxRouteNativeGroupMembers || out.Providers[0].Version != 0 || out.Providers[0].Vehicle != "Compatible" || !out.Providers[0].AuthorityTracked || !ruleauthority.Current(before) {
		t.Fatalf("real provider/exact cap: %d %v", len(out.EffectiveMembers), err)
	}
	pd = routeInspectionProvider(t, "real-inline", P.Inline, []C.Proxy{first})
	providers := make([]P.ProxyProvider, C.MaxRouteNativeGroupProviders)
	for i := range providers {
		providers[i] = pd
	}
	s, _ = NewSelector(GroupCommonOption{Name: "providers"}, SelectorOption{}, first, providers)
	out, err = s.RouteNativeGroupInspection()
	if err != nil || len(out.Providers) != C.MaxRouteNativeGroupProviders || len(out.EffectiveMembers) != C.MaxRouteNativeGroupProviders {
		t.Fatalf("provider cap rejected: %+v %v", out, err)
	}
	// Nested groups expose only frozen identity, never their chosen node here.
	nested, _ := NewSelector(GroupCommonOption{Name: "nested"}, SelectorOption{}, first, []P.ProxyProvider{pd})
	nested.selected.Store("unresolved-pin")
	wrapped := adapter.NewProxy(nested)
	pd = routeInspectionProvider(t, "nested-provider", P.Inline, []C.Proxy{wrapped})
	s, _ = NewSelector(GroupCommonOption{Name: "parent"}, SelectorOption{}, first, []P.ProxyProvider{pd})
	out, err = s.RouteNativeGroupInspection()
	if err != nil || len(out.EffectiveMembers) != 1 || out.EffectiveMembers[0] != wrapped || nested.selected.Load() != "unresolved-pin" || nested.providerVersions != nil || nested.providerProxies != nil {
		t.Fatalf("nested identity touched group: %+v %v", out, err)
	}
}

func TestLiveGroupReinspectionReadsEveryProviderAndSetting(t *testing.T) {
	first, second, _ := routeInspectionFixture(t)
	a := routeInspectionProvider(t, "a", P.Inline, []C.Proxy{first})
	b := routeInspectionProvider(t, "b", P.Inline, []C.Proxy{second})
	auto, err := NewURLTest(GroupCommonOption{Name: "auto", URL: "https://probe.invalid/a?token=sensitive", ExpectedStatus: "200"}, URLTestOption{Tolerance: 8}, first, []P.ProxyProvider{a, b})
	if err != nil {
		t.Fatal(err)
	}
	original, err := auto.RouteNativeGroupInspection()
	if err != nil {
		t.Fatal(err)
	}
	known := auto.routeSettingsDigest.Load()
	if known == nil || known.settings.algorithm.TestURL != "" || known.digest != original.SemanticsSHA256 {
		t.Fatal("private URL should never enter a stored settings key")
	}
	again, err := auto.ReinspectRouteNativeGroup(&original)
	if err != nil || !reflect.DeepEqual(again, original) || auto.routeSettingsDigest.Load() != known {
		t.Fatal("unchanged live read recomputed canonical settings")
	}
	// A new publication can have the same provider name, type, version,
	// count, proxy name and algorithm, while replacing the actual object.
	other := routeInspectionProxy(t, "second", "ss")
	for _, members := range [][]C.Proxy{{other}, {first}, {second, first}} {
		auto.providers[1] = routeInspectionProvider(t, "b", P.Inline, members)
		if _, err := auto.ReinspectRouteNativeGroup(&original); err == nil {
			t.Fatal("replacement or inserted member was not rejected")
		}
	}
	auto.providers[1] = b
	before := original.SemanticsSHA256
	for _, change := range []func(){
		func() { auto.testUrl = "https://probe.invalid/b" },
		func() { auto.tolerance++ },
		func() { auto.expectedStatus = "204" },
		func() { auto.selected.Store("first") },
	} {
		change()
		result, err := auto.ReinspectRouteNativeGroup(&original)
		cold, checkErr := auto.RouteNativeGroupInspection()
		if err != nil || checkErr != nil || result.SemanticsSHA256 == before || !reflect.DeepEqual(cold, result) {
			t.Fatal("reinspection ignored a live algorithm change")
		}
		before = result.SemanticsSHA256
	}
}
