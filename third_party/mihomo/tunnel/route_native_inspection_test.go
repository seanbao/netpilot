package tunnel_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	G "github.com/metacubex/mihomo/adapter/outboundgroup"
	AP "github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	. "github.com/metacubex/mihomo/tunnel"
)

func preserveNativeInspectionConfig(t *testing.T) {
	t.Helper()
	oldProxies, oldProviders, oldMode := Proxies(), Providers(), Mode()
	t.Cleanup(func() { UpdateProxies(oldProxies, oldProviders); SetMode(oldMode) })
	SetMode(Rule)
}

type opaqueNativeInspectionProxy struct {
	C.Proxy
	name string
}

func (p *opaqueNativeInspectionProxy) Name() string      { return p.name }
func (*opaqueNativeInspectionProxy) Type() C.AdapterType { return C.Socks5 }

func nativeInspectionLeaf(t *testing.T, name, dialer string) C.Proxy {
	t.Helper()
	mapping := map[string]any{"type": "socks5", "name": name, "server": "127.0.0.1", "port": 12345, "udp": true}
	if dialer != "" {
		mapping["dialer-proxy"] = dialer
	}
	options := []adapter.ProxyOption{}
	if dialer != "" {
		options = append(options, adapter.WithTunnelForAPI(Tunnel))
	}
	p, err := adapter.ParseProxy(mapping, options...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	return p
}

func nativeInspectionSelector(t *testing.T, name, selected string, fallback C.Proxy, members []C.Proxy) (*G.Selector, C.Proxy) {
	t.Helper()
	hc := AP.NewHealthCheck(members, "", 1000, 0, true, nil)
	pd, err := AP.NewCompatibleProvider(name+"-members", members, hc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pd.Close() })
	s, err := G.NewSelector(G.GroupCommonOption{Name: name}, G.SelectorOption{DefaultSelected: selected}, fallback, []P.ProxyProvider{pd})
	if err != nil {
		t.Fatal(err)
	}
	return s, adapter.NewProxy(s)
}

func nativeInspectionRows(t *testing.T, c *RouteNativeInspection) map[string]RouteNativeObject {
	t.Helper()
	rows := map[string]RouteNativeObject{}
	for offset := 0; offset < c.Len(); {
		page, err := c.Page(offset, MaxRouteAuthorityPageSize)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range page {
			rows[row.ObjectID] = row
		}
		offset += len(page)
	}
	return rows
}

func nativeInspectionNamed(t *testing.T, rows map[string]RouteNativeObject, name string) RouteNativeObject {
	t.Helper()
	for _, row := range rows {
		if row.Name == name {
			return row
		}
	}
	t.Fatalf("missing object %q", name)
	return RouteNativeObject{}
}

func TestNativeInspectionPreservesNestedManualOrderAndCompatibleDirection(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct, compatible := adapter.NewProxy(outbound.NewDirect()), adapter.NewProxy(outbound.NewCompatible())
	proxy := nativeInspectionLeaf(t, "z-proxy", "")
	inner, innerProxy := nativeInspectionSelector(t, "inner", "z-proxy", compatible, []C.Proxy{proxy, direct})
	_, outer := nativeInspectionSelector(t, "outer", "inner", compatible, []C.Proxy{innerProxy, direct})
	UpdateProxies(map[string]C.Proxy{"DIRECT": direct, "COMPATIBLE": compatible, "z-proxy": proxy, "inner": innerProxy, "outer": outer}, nil)
	before := ruleauthority.Read()
	c, err := CaptureRouteNativeInspection()
	if err != nil {
		t.Fatal(err)
	}
	if !c.Complete() || c.IncompleteCount() != 0 || !ruleauthority.Current(before) {
		t.Fatal("pure native graph incomplete or changed source")
	}
	rows := nativeInspectionRows(t, c)
	innerRow, outerRow := nativeInspectionNamed(t, rows, "inner"), nativeInspectionNamed(t, rows, "outer")
	if innerRow.SelectionMode != "selector" || innerRow.RawSelected != "z-proxy" || outerRow.RawSelected != "inner" ||
		rows[innerRow.EffectiveMembers[0]].Name != "z-proxy" || rows[innerRow.EffectiveMembers[1]].Name != "DIRECT" ||
		rows[outerRow.EffectiveMembers[0]].ObjectID != innerRow.ObjectID || rows[outerRow.EmptyFallbackID].Direction != "direct" {
		t.Fatalf("lost native nested order/manual state/compatible direction: %+v / %+v", innerRow, outerRow)
	}
	page, _ := c.Page(0, MaxRouteAuthorityPageSize)
	for i := range page {
		if page[i].ObjectID == innerRow.ObjectID {
			page[i].EffectiveMembers[0] = "forged"
			page[i].Providers[0].Name = "forged"
		}
	}
	if nativeInspectionNamed(t, nativeInspectionRows(t, c), "inner").EffectiveMembers[0] != innerRow.EffectiveMembers[0] {
		t.Fatal("page aliases frozen graph")
	}
	inner.ForceSet("DIRECT")
	inner.ForceSet("z-proxy")
	if c.Current() {
		t.Fatal("manual A-B-A revived old source capture")
	}
	if _, err := c.Page(0, 1); !errors.Is(err, ErrRouteAuthorityChanged) {
		t.Fatal("stale page remained readable")
	}
}

func TestNativeInspectionSemanticMemberOrderSeparateFromRuntimeABA(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	a, b := nativeInspectionLeaf(t, "a", ""), nativeInspectionLeaf(t, "b", "")
	_, group := nativeInspectionSelector(t, "ordered", "", direct, []C.Proxy{b, a})
	UpdateProxies(map[string]C.Proxy{"ordered": group}, nil)
	first, err := CaptureRouteNativeInspection()
	if err != nil {
		t.Fatal(err)
	}
	firstRow := nativeInspectionNamed(t, nativeInspectionRows(t, first), "ordered")
	_, same := nativeInspectionSelector(t, "ordered", "", direct, []C.Proxy{b, a})
	UpdateProxies(map[string]C.Proxy{"ordered": same}, nil)
	second, err := CaptureRouteNativeInspection()
	if err != nil {
		t.Fatal(err)
	}
	secondRow := nativeInspectionNamed(t, nativeInspectionRows(t, second), "ordered")
	if first.Current() || firstRow.RuntimeIdentity == secondRow.RuntimeIdentity || firstRow.SemanticSHA256 != secondRow.SemanticSHA256 || first.Source() == second.Source() {
		t.Fatal("runtime replacement confused with immutable semantic identity")
	}
	_, reversed := nativeInspectionSelector(t, "ordered", "", direct, []C.Proxy{a, b})
	UpdateProxies(map[string]C.Proxy{"ordered": reversed}, nil)
	third, err := CaptureRouteNativeInspection()
	if err != nil {
		t.Fatal(err)
	}
	thirdRow := nativeInspectionNamed(t, nativeInspectionRows(t, third), "ordered")
	if thirdRow.MemberSetSHA256 == secondRow.MemberSetSHA256 || thirdRow.SemanticSHA256 == secondRow.SemanticSHA256 {
		t.Fatal("sorting hid native member ordering")
	}
}

func TestNativeInspectionDialerDependenciesAndOpaqueNodes(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	leaf := nativeInspectionLeaf(t, "chained", "DIRECT")
	UpdateProxies(map[string]C.Proxy{"DIRECT": direct, "chained": leaf}, nil)
	c, err := CaptureRouteNativeInspection()
	if err != nil {
		t.Fatal(err)
	}
	rows := nativeInspectionRows(t, c)
	chained := nativeInspectionNamed(t, rows, "chained")
	if !c.Complete() || chained.DialerProxy != "DIRECT" || rows[chained.DialerObjectID].Direction != "direct" {
		t.Fatal("dialer chain silently flattened")
	}
	UpdateProxies(map[string]C.Proxy{"chained": leaf}, nil)
	missing, err := CaptureRouteNativeInspection()
	if err != nil {
		t.Fatal(err)
	}
	if missing.Complete() || missing.IncompleteCount() == 0 {
		t.Fatal("missing dialer authorized by label")
	}
	opaque := &opaqueNativeInspectionProxy{name: "looks-like-socks"}
	UpdateProxies(map[string]C.Proxy{"opaque": opaque}, nil)
	unknown, err := CaptureRouteNativeInspection()
	if err != nil {
		t.Fatal(err)
	}
	unknownRow := nativeInspectionRows(t, unknown)["n0"]
	if unknown.Complete() || unknownRow.Complete || unknownRow.Direction != "unknown" || unknownRow.ConfigurationSHA256 != "" {
		t.Fatal("type/name became attestation")
	}
}

type poisonNativeInspectionProxy struct{ C.Proxy }

func (*poisonNativeInspectionProxy) Name() string            { panic("opaque name called") }
func (*poisonNativeInspectionProxy) Type() C.AdapterType     { panic("opaque type called") }
func (*poisonNativeInspectionProxy) Adapter() C.ProxyAdapter { panic("opaque adapter called") }
func (*poisonNativeInspectionProxy) RouteNativeNodeInspection() (C.RouteNativeNodeInspection, error) {
	panic("opaque inspection called")
}

func TestNativeInspectionOpaqueCallbacksAreNeverInvoked(t *testing.T) {
	preserveNativeInspectionConfig(t)
	UpdateProxies(map[string]C.Proxy{"opaque-label": &poisonNativeInspectionProxy{}}, nil)
	c, err := CaptureRouteNativeInspection()
	if err != nil || c.Complete() || c.IncompleteCount() != 1 {
		t.Fatalf("unknown callback was invoked or authorized: %v", err)
	}
	row := nativeInspectionRows(t, c)["n0"]
	if row.Name != "" || row.Kind != "Unknown" || row.RuntimeIdentity != "" {
		t.Fatal("opaque virtual identity was inferred")
	}
}

func TestNativeInspectionCyclesModesSourceAndBoundsFailClosed(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	a, b := nativeInspectionLeaf(t, "a", "b"), nativeInspectionLeaf(t, "b", "a")
	UpdateProxies(map[string]C.Proxy{"a": a, "b": b}, nil)
	if _, err := CaptureRouteNativeInspection(); !errors.Is(err, ErrRouteAuthorityUnknown) {
		t.Fatal("dialer cycle accepted")
	}
	UpdateProxies(map[string]C.Proxy{"DIRECT": direct}, nil)
	SetMode(Direct)
	if _, err := CaptureRouteNativeInspection(); !errors.Is(err, ErrRouteAuthorityUnknown) {
		t.Fatal("direct mode minted rule grant facts")
	}
	SetMode(Rule)
	end := ruleauthority.Begin(ruleauthority.Proxies)
	if _, err := CaptureRouteNativeInspection(); !errors.Is(err, ErrRouteAuthorityChanged) {
		t.Fatal("in-progress source readable")
	}
	end()
	UpdateProxies(map[string]C.Proxy{strings.Repeat("a", 513): direct}, nil)
	if _, err := CaptureRouteNativeInspection(); !errors.Is(err, ErrRouteAuthorityUnknown) {
		t.Fatal("unbounded native identity")
	}
}

func TestNativeInspectionLongestSharedChainCannotBypassDepthBound(t *testing.T) {
	preserveNativeInspectionConfig(t)
	ps := map[string]C.Proxy{}
	for i := 0; i <= MaxRouteNativeDepth; i++ {
		name, dialer := fmt.Sprintf("n%03d", i), ""
		if i > 0 {
			dialer = fmt.Sprintf("n%03d", i-1)
		}
		ps[name] = nativeInspectionLeaf(t, name, dialer)
	}
	UpdateProxies(ps, nil)
	if c, err := CaptureRouteNativeInspection(); err != nil || !c.Complete() {
		t.Fatalf("exact longest depth bound failed: %v", err)
	}
	// Sorted roots visit the short suffixes first; memoizing those objects must
	// not let a subsequently discovered longer root evade the aggregate bound.
	ps["n065"] = nativeInspectionLeaf(t, "n065", "n064")
	UpdateProxies(ps, nil)
	if _, err := CaptureRouteNativeInspection(); !errors.Is(err, ErrRouteAuthorityCapacity) {
		t.Fatalf("shared suffix bypassed depth cap: %v", err)
	}
}
