package tunnel_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	G "github.com/metacubex/mihomo/adapter/outboundgroup"
	AP "github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/constant/features"
	P "github.com/metacubex/mihomo/constant/provider"
	. "github.com/metacubex/mihomo/tunnel"
)

func nativeBindingRequest(root string, path ...string) RouteNativeBranchRequest {
	return RouteNativeBranchRequest{RootObjectID: root, MemberPath: path, Network: C.TCP, AddressFamily: "any"}
}

func nativeBindingCapture(t *testing.T) (*RouteNativeInspection, map[string]RouteNativeObject) {
	t.Helper()
	c, err := CaptureRouteNativeInspection()
	if err != nil {
		t.Fatal(err)
	}
	return c, nativeInspectionRows(t, c)
}

func nativeBindingGroup(t *testing.T, option G.GroupCommonOption, fallback C.Proxy, members []C.Proxy, auto bool) (C.Proxy, *G.Selector) {
	t.Helper()
	hc := AP.NewHealthCheck(members, "", 1000, 0, true, nil)
	pd, err := AP.NewCompatibleProvider(option.Name+"-members", members, hc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pd.Close() })
	if auto {
		group, err := G.NewURLTest(option, G.URLTestOption{}, fallback, []P.ProxyProvider{pd})
		if err != nil {
			t.Fatal(err)
		}
		return adapter.NewProxy(group), nil
	}
	group, err := G.NewSelector(option, G.SelectorOption{}, fallback, []P.ProxyProvider{pd})
	if err != nil {
		t.Fatal(err)
	}
	return adapter.NewProxy(group), group
}

func TestNativeBindingRealNestedManualBranchAndABA(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	a, z := nativeInspectionLeaf(t, "a", ""), nativeInspectionLeaf(t, "z", "")
	inner, innerProxy := nativeInspectionSelector(t, "inner", "z", direct, []C.Proxy{a, z})
	_, outer := nativeInspectionSelector(t, "outer", "inner", direct, []C.Proxy{innerProxy, direct})
	UpdateProxies(map[string]C.Proxy{"outer": outer, "inner": innerProxy, "DIRECT": direct}, nil)
	c, rows := nativeBindingCapture(t)
	root, in, leaf := nativeInspectionNamed(t, rows, "outer"), nativeInspectionNamed(t, rows, "inner"), nativeInspectionNamed(t, rows, "z")
	before := ruleauthority.Read()
	request := nativeBindingRequest(root.ObjectID, in.ObjectID, leaf.ObjectID)
	b, err := c.BindExecutionBranch(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	request.MemberPath[0] = "forged"
	r, err := b.Resolve(context.Background())
	if err != nil || r.RootProxy() != outer || r.EntryProxy() != innerProxy || r.LeafProxy() != z || len(r.BranchProxies()) != 3 ||
		r.Facts().Direction != "proxy" || r.Facts().RequiresNativeTraversal || !ruleauthority.Current(before) {
		t.Fatalf("nested branch flattened, impure or not actual: %+v %v", r, err)
	}
	refs, facts := r.BranchProxies(), r.Facts()
	refs[1], facts.MemberPath[0] = direct, "forged"
	if r.BranchProxies()[1] != innerProxy || r.Facts().MemberPath[0] != in.ObjectID {
		t.Fatal("returned branch facts alias private binding")
	}
	for _, value := range []any{b, r} {
		if _, err := json.Marshal(value); err == nil {
			t.Fatal("native references escaped into JSON")
		}
	}
	for _, bad := range []RouteNativeBranchRequest{
		nativeBindingRequest(root.ObjectID, leaf.ObjectID),                       // Skip a real edge.
		nativeBindingRequest(root.ObjectID, in.ObjectID, in.EffectiveMembers[0]), // Override inner manual pin.
		nativeBindingRequest(leaf.ObjectID),                                      // A provider-only leaf is not a root.
		nativeBindingRequest(root.ObjectID, in.ObjectID),                         // Stop at a group.
		nativeBindingRequest("n00", in.ObjectID, leaf.ObjectID),
	} {
		if _, err := c.BindExecutionBranch(context.Background(), bad); !errors.Is(err, ErrRouteNativeBranchUnsupported) {
			t.Fatalf("invalid branch admitted: %+v %v", bad, err)
		}
	}
	inner.ForceSet("a")
	inner.ForceSet("z")
	if b.Current() || c.Current() {
		t.Fatal("manual A-B-A revived captured branch")
	}
	if _, err := b.Resolve(context.Background()); !errors.Is(err, ErrRouteAuthorityChanged) {
		t.Fatal("retired handle resolved after manual ABA")
	}
}

func TestNativeBindingActualInlineProviderSameNameNotGlobalLookup(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	global := nativeInspectionLeaf(t, "duplicate", "")
	pd, err := AP.ParseProxyProvider("owned-inline", map[string]any{"type": "inline", "payload": []map[string]any{
		{"type": "socks5", "name": "duplicate", "server": "127.0.0.1", "port": 12346, "udp": true},
	}}, Tunnel)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pd.(*AP.InlineProvider).Close() })
	actual := pd.Proxies()[0]
	s, err := G.NewSelector(G.GroupCommonOption{Name: "provider-group"}, G.SelectorOption{DefaultSelected: "duplicate"}, direct, []P.ProxyProvider{pd})
	if err != nil {
		t.Fatal(err)
	}
	group := adapter.NewProxy(s)
	empty, err := G.NewSelector(G.GroupCommonOption{Name: "filtered-empty", Filter: "^never$"}, G.SelectorOption{}, direct, []P.ProxyProvider{pd})
	if err != nil {
		t.Fatal(err)
	}
	emptyProxy := adapter.NewProxy(empty)
	UpdateProxies(map[string]C.Proxy{"provider-group": group, "duplicate": global, "filtered-empty": emptyProxy}, map[string]P.ProxyProvider{"owned-inline": pd})
	c, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "provider-group")
	member := rows[root.EffectiveMembers[0]]
	if member.ProviderName != "owned-inline" {
		t.Fatal("real provider parser did not retain ownership")
	}
	emptyRow := nativeInspectionNamed(t, rows, "filtered-empty")
	if !emptyRow.EmptyFallbackUsed || len(emptyRow.EffectiveMembers) != 1 || emptyRow.EffectiveMembers[0] != emptyRow.EmptyFallbackID {
		t.Fatal("native filtered-empty fallback not captured")
	}
	emptyBinding, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(emptyRow.ObjectID, emptyRow.EmptyFallbackID))
	if err != nil {
		t.Fatal("actual filtered-empty fallback rejected", err)
	}
	emptyResolved, err := emptyBinding.Resolve(context.Background())
	if err != nil || emptyResolved.LeafProxy() != direct || emptyResolved.Facts().Direction != "direct" {
		t.Fatal("native empty fallback resolved through a global label", err)
	}
	b, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(root.ObjectID, member.ObjectID))
	if err != nil {
		t.Fatal(err)
	}
	r, err := b.Resolve(context.Background())
	if err != nil || r.LeafProxy() != actual || r.LeafProxy() == global {
		t.Fatal("provider-only leaf substituted by same-name global object", err)
	}
	var globalID string
	for _, row := range rows {
		if row.Name == "duplicate" && row.ProviderName == "" {
			globalID = row.ObjectID
		}
	}
	if _, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(root.ObjectID, globalID)); !errors.Is(err, ErrRouteNativeBranchUnsupported) {
		t.Fatal("same-name root object borrowed member eligibility")
	}
	UpdateProxies(map[string]C.Proxy{"provider-group": group, "duplicate": global}, map[string]P.ProxyProvider{"owned-inline": pd})
	if b.Current() {
		t.Fatal("provider publication ABA retained old handle")
	}
}

func TestNativeBindingActualManualOverrideNeedsTraversalAndRejectsDialer(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	a, z := nativeInspectionLeaf(t, "a", ""), nativeInspectionLeaf(t, "z", "")
	auto, _ := nativeBindingGroup(t, G.GroupCommonOption{Name: "manual-override"}, direct, []C.Proxy{a, z}, true)
	auto.Adapter().(*G.URLTest).ForceSet("z")
	chain := nativeInspectionLeaf(t, "override-chain", "manual-override")
	UpdateProxies(map[string]C.Proxy{"manual-override": auto, "override-chain": chain}, nil)
	c, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "manual-override")
	if root.SelectionMode != "manual_override" {
		t.Fatal("actual override was not captured")
	}
	b, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(root.ObjectID, root.EffectiveMembers[1]))
	if err != nil {
		t.Fatal(err)
	}
	r, err := b.Resolve(context.Background())
	if err != nil || r.LeafProxy() != z || !r.Facts().RequiresNativeTraversal {
		t.Fatal("health-dependent manual override falsely proved actual selection", err)
	}
	if _, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(root.ObjectID, root.EffectiveMembers[0])); !errors.Is(err, ErrRouteNativeBranchUnsupported) {
		t.Fatal("manual override bypassed by alternate effective member")
	}
	if _, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(nativeInspectionNamed(t, rows, "override-chain").ObjectID)); !errors.Is(err, ErrRouteNativeBranchUnsupported) {
		t.Fatal("health-dependent manual override dialer falsely resolved")
	}
}

func TestNativeBindingFirstOrderedDuplicateAndUnresolvedFallback(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	first, second := nativeInspectionLeaf(t, "same", ""), nativeInspectionLeaf(t, "same", "")
	_, group := nativeInspectionSelector(t, "dupes", "same", direct, []C.Proxy{first, second})
	_, unresolved := nativeInspectionSelector(t, "unresolved", "missing", direct, []C.Proxy{first, second})
	UpdateProxies(map[string]C.Proxy{"dupes": group, "unresolved": unresolved}, nil)
	c, rows := nativeBindingCapture(t)
	for _, name := range []string{"dupes", "unresolved"} {
		root := nativeInspectionNamed(t, rows, name)
		b, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(root.ObjectID, root.EffectiveMembers[0]))
		if err != nil {
			t.Fatal(err)
		}
		r, _ := b.Resolve(context.Background())
		if r.LeafProxy() != first {
			t.Fatal("native first matching/fallback member was not actual")
		}
		if _, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(root.ObjectID, root.EffectiveMembers[1])); !errors.Is(err, ErrRouteNativeBranchUnsupported) {
			t.Fatal("later duplicate/unresolved fallback selected by name alone")
		}
	}
}

func TestNativeBindingAutoCandidateNotTraversalAndFixedDialerChain(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	a, z := nativeInspectionLeaf(t, "a", ""), nativeInspectionLeaf(t, "z", "")
	_, inner := nativeInspectionSelector(t, "inner", "z", direct, []C.Proxy{a, z})
	auto, _ := nativeBindingGroup(t, G.GroupCommonOption{Name: "auto"}, direct, []C.Proxy{inner, direct}, true)
	chained := nativeInspectionLeaf(t, "chained", "inner")
	autoChained := nativeInspectionLeaf(t, "auto-chained", "auto")
	UpdateProxies(map[string]C.Proxy{"auto": auto, "inner": inner, "chained": chained, "auto-chained": autoChained}, nil)
	c, rows := nativeBindingCapture(t)
	root, in, leaf := nativeInspectionNamed(t, rows, "auto"), nativeInspectionNamed(t, rows, "inner"), nativeInspectionNamed(t, rows, "z")
	before := ruleauthority.Read()
	b, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(root.ObjectID, in.ObjectID, leaf.ObjectID))
	if err != nil {
		t.Fatal(err)
	}
	r, err := b.Resolve(context.Background())
	if err != nil || r.EntryProxy() != inner || r.LeafProxy() != z || !r.Facts().RequiresNativeTraversal || !ruleauthority.Current(before) {
		t.Fatal("auto candidate confused with actual algorithm selection", err)
	}
	chain := nativeInspectionNamed(t, rows, "chained")
	b, err = c.BindExecutionBranch(context.Background(), nativeBindingRequest(chain.ObjectID))
	if err != nil {
		t.Fatal(err)
	}
	r, err = b.Resolve(context.Background())
	deps := r.DependencyProxies()
	if err != nil || r.EntryProxy() != chained || r.LeafProxy() != chained || len(deps) != 2 || deps[0] != inner || deps[1] != z || r.Facts().Direction != "proxy" {
		t.Fatal("fixed actual manual dialer chain flattened or misclassified", err)
	}
	autoChain := nativeInspectionNamed(t, rows, "auto-chained")
	if _, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(autoChain.ObjectID)); !errors.Is(err, ErrRouteNativeBranchUnsupported) {
		t.Fatal("unprovable auto dialer chain resolved without traversal guard")
	}
}

func TestNativeBindingProtocolFamilyOpaqueAndLocalCancellation(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	limited := adapter.NewProxy(outbound.NewDirectWithOption(outbound.DirectOption{Name: "v4", BasicOption: outbound.BasicOption{IPVersion: C.IPv4Only}}))
	proxy, err := adapter.ParseProxy(map[string]any{"type": "socks5", "name": "tcp-only", "server": "127.0.0.1", "port": 12345, "udp": false})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proxy.Close() })
	blocked, _ := nativeBindingGroup(t, G.GroupCommonOption{Name: "no-udp", DisableUDP: true}, direct, []C.Proxy{direct}, false)
	UpdateProxies(map[string]C.Proxy{"DIRECT": direct, "v4": limited, "tcp-only": proxy, "no-udp": blocked,
		"REJECT": adapter.NewProxy(outbound.NewReject()), "opaque": &poisonNativeInspectionProxy{}}, nil)
	c, rows := nativeBindingCapture(t)
	for _, name := range []string{"REJECT", "opaque"} {
		var id string
		for _, root := range func() []RouteNativeRoot { roots, _ := c.Roots(); return roots }() {
			if root.Name == name {
				id = root.ObjectID
			}
		}
		if _, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(id)); !errors.Is(err, ErrRouteNativeBranchUnsupported) {
			t.Fatalf("control/unknown callbacks admitted: %s %v", name, err)
		}
	}
	v4, tcp, group := nativeInspectionNamed(t, rows, "v4"), nativeInspectionNamed(t, rows, "tcp-only"), nativeInspectionNamed(t, rows, "no-udp")
	requests := []RouteNativeBranchRequest{nativeBindingRequest(v4.ObjectID), nativeBindingRequest(v4.ObjectID), nativeBindingRequest(tcp.ObjectID), nativeBindingRequest(group.ObjectID, group.EffectiveMembers[0])}
	requests[0].AddressFamily, requests[1].AddressFamily, requests[2].Network, requests[3].Network = "any", "ipv6", C.UDP, C.UDP
	for _, request := range requests {
		if _, err := c.BindExecutionBranch(context.Background(), request); !errors.Is(err, ErrRouteNativeBranchUnsupported) {
			t.Fatal("unsupported protocol/family admitted", request, err)
		}
	}
	good := nativeBindingRequest(v4.ObjectID)
	good.AddressFamily = "ipv4"
	if _, err := c.BindExecutionBranch(context.Background(), good); err != nil {
		t.Fatal("known supported local family rejected", err)
	}
	id := nativeInspectionNamed(t, rows, "DIRECT").ObjectID
	one, _ := c.BindExecutionBranch(context.Background(), nativeBindingRequest(id))
	two, _ := c.BindExecutionBranch(context.Background(), nativeBindingRequest(id))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := one.Resolve(ctx); !errors.Is(err, context.Canceled) || one.Current() || !two.Current() || !c.Current() {
		t.Fatal("local cancellation poisoned capture or revived handle", err)
	}
}

func TestNativeBindingSilentActualBaseSwapRetiresOnlyHandle(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	s, group := nativeInspectionSelector(t, "manual", "DIRECT", direct, []C.Proxy{direct})
	UpdateProxies(map[string]C.Proxy{"manual": group}, nil)
	c, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "manual")
	b, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(root.ObjectID, root.EffectiveMembers[0]))
	if err != nil {
		t.Fatal(err)
	}
	old := s.GroupBase
	copiedHandle := *b
	other, _ := nativeInspectionSelector(t, "manual", "DIRECT", direct, []C.Proxy{direct})
	s.GroupBase = other.GroupBase
	if b.Current() || !c.Current() {
		t.Fatal("unpublished actual group base swap borrowed capture identity")
	}
	s.GroupBase = old
	if b.Current() || copiedHandle.Current() {
		t.Fatal("restoring exported Base revived retired handle")
	}
}

func TestNativeBindingCurrentSkipsDetachedResultOnly(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	selector, group := nativeInspectionSelector(t, "manual", "DIRECT", direct, []C.Proxy{direct})
	UpdateProxies(map[string]C.Proxy{"manual": group}, nil)
	c, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "manual")
	ctx := context.Background()
	b, err := c.BindExecutionBranch(ctx, nativeBindingRequest(root.ObjectID, root.EffectiveMembers[0]))
	if err != nil {
		t.Fatal(err)
	}
	guard := testing.AllocsPerRun(30, func() {
		if !b.Current() {
			t.Fatal("valid selector rejected")
		}
	})
	full := testing.AllocsPerRun(30, func() {
		r, err := b.Resolve(ctx)
		if err != nil || r.RootProxy() != group || r.LeafProxy() != direct {
			t.Fatal("missing live branch", err)
		}
	})
	t.Logf("allocations per selector validation: guard %.0f, full %.0f", guard, full)
	if guard >= full {
		t.Fatal("guard built an unused resolved branch")
	}
	// Warm guards must not reuse a previous validation after a silent swap.
	other, _ := nativeInspectionSelector(t, "manual", "DIRECT", direct, []C.Proxy{direct})
	selector.GroupBase = other.GroupBase
	if b.Current() || !c.Current() {
		t.Fatal("guard failed to recheck live group identity")
	}
}

func TestNativeBindingNormalDeepManualPathAndDepthCap(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	current := C.Proxy(direct)
	for i := 0; i < MaxRouteNativeDepth; i++ {
		_, current = nativeInspectionSelector(t, fmt.Sprintf("g%02d", i), "", direct, []C.Proxy{current})
	}
	UpdateProxies(map[string]C.Proxy{"deep": current}, nil)
	c, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, fmt.Sprintf("g%02d", MaxRouteNativeDepth-1))
	path := []string{}
	for row := root; row.IsGroup; {
		path = append(path, row.EffectiveMembers[0])
		row = rows[row.EffectiveMembers[0]]
	}
	if _, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(root.ObjectID, path...)); err != nil {
		t.Fatal("bounded ordinary manual path rejected", err)
	}
	if _, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(root.ObjectID, make([]string, MaxRouteNativeDepth+1)...)); !errors.Is(err, ErrRouteAuthorityCapacity) {
		t.Fatal("unbounded supplied path admitted", err)
	}
}

func TestNativeBindingActualUDPDialerTransportAndDisableUDP(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	tcpOnly, err := adapter.ParseProxy(map[string]any{"type": "socks5", "name": "tcp-dialer", "server": "127.0.0.1", "port": 12345, "udp": false})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tcpOnly.Close() })
	blocked, _ := nativeBindingGroup(t, G.GroupCommonOption{Name: "blocked-dialer", DisableUDP: true}, direct, []C.Proxy{direct}, false)
	good := nativeInspectionLeaf(t, "good-udp", "DIRECT")
	badTCP := nativeInspectionLeaf(t, "bad-udp", "tcp-dialer")
	badGroup := nativeInspectionLeaf(t, "bad-group-udp", "blocked-dialer")
	unknownTransport, err := adapter.ParseProxy(map[string]any{"type": "trojan", "name": "unknown-transport", "server": "127.0.0.1", "port": 12345,
		"password": "local-test-only", "dialer-proxy": "DIRECT"}, adapter.WithTunnelForAPI(Tunnel))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unknownTransport.Close() })
	UpdateProxies(map[string]C.Proxy{"DIRECT": direct, "tcp-dialer": tcpOnly, "blocked-dialer": blocked,
		"good-udp": good, "bad-udp": badTCP, "bad-group-udp": badGroup, "unknown-transport": unknownTransport}, nil)
	c, rows := nativeBindingCapture(t)
	for _, name := range []string{"good-udp", "bad-udp", "bad-group-udp"} {
		request := nativeBindingRequest(nativeInspectionNamed(t, rows, name).ObjectID)
		request.Network = C.UDP
		b, err := c.BindExecutionBranch(context.Background(), request)
		if name == "good-udp" {
			if err != nil {
				t.Fatal("proven TCP+UDP direct dialer rejected", err)
			}
			r, err := b.Resolve(context.Background())
			if err != nil || len(r.DependencyProxies()) != 1 || r.DependencyProxies()[0] != direct || r.Facts().Direction != "proxy" {
				t.Fatal("actual UDP dialer dependency misclassified", err)
			}
		} else if !errors.Is(err, ErrRouteNativeBranchUnsupported) {
			t.Fatal("UDP dialer requirements were assumed TCP-only", name, err)
		}
		request.Network = C.TCP
		if _, err := c.BindExecutionBranch(context.Background(), request); err != nil {
			t.Fatal("known TCP dependency unnecessarily requires UDP", name, err)
		}
	}
	if _, err := c.BindExecutionBranch(context.Background(), nativeBindingRequest(nativeInspectionNamed(t, rows, "unknown-transport").ObjectID)); !errors.Is(err, ErrRouteNativeBranchUnsupported) {
		t.Fatal("unproved configurable dialer transport assumed TCP", err)
	}
}

func TestNativeBindingUDPChainedProxyTransports(t *testing.T) {
	preserveNativeInspectionConfig(t)
	direct := adapter.NewProxy(outbound.NewDirect())
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	const uuid = "c8bc94c1-b153-4c79-8ccd-d31250dc9910"
	cases := []struct {
		name, kind string
		options    map[string]any
		needsUDP   bool
	}{
		{"hysteria2", "hysteria2", map[string]any{"password": "fixture"}, true},
		{"hysteria2-realm", "hysteria2", map[string]any{"password": "fixture", "realm-opts": map[string]any{
			"enable": true, "server-url": "https://realm.example", "token": "fixture", "realm-id": "fixture",
		}}, true},
		{"tuic", "tuic", map[string]any{"uuid": uuid, "password": "fixture", "udp-over-stream": true}, true},
		{"wireguard", "wireguard", map[string]any{"ip": "10.0.0.1", "private-key": key, "public-key": key, "udp": true}, true},
		{"trojan", "trojan", map[string]any{"password": "fixture", "udp": true}, false},
		{"vless-xudp", "vless", map[string]any{"uuid": uuid, "udp": true, "packet-encoding": "xudp"}, false},
		{"vless-xhttp-h3", "vless", map[string]any{"uuid": uuid, "udp": true, "network": "xhttp", "tls": true,
			"alpn": []string{"h3"}}, true},
		{"vless-xhttp-mixed", "vless", map[string]any{"uuid": uuid, "udp": true, "network": "xhttp", "tls": true,
			"xhttp-opts": map[string]any{"download-settings": map[string]any{"alpn": []string{"h3"}}}}, true},
	}
	proxies := map[string]C.Proxy{"DIRECT": direct}
	parse := func(mapping map[string]any) C.Proxy {
		t.Helper()
		proxy, err := adapter.ParseProxy(mapping, adapter.WithTunnelForAPI(Tunnel))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = proxy.Close() })
		proxies[proxy.Name()] = proxy
		return proxy
	}
	tcpOnly := parse(map[string]any{"type": "socks5", "name": "tcp-only", "server": "127.0.0.1", "port": 12345})
	for _, tc := range cases {
		if tc.kind == "wireguard" && !features.WithGVisor {
			continue
		}
		for _, dialer := range []string{"DIRECT", tcpOnly.Name()} {
			mapping := map[string]any{"type": tc.kind, "name": tc.name + "-" + dialer,
				"server": "127.0.0.1", "port": 12345, "dialer-proxy": dialer}
			for key, value := range tc.options {
				mapping[key] = value
			}
			parse(mapping)
		}
	}
	UpdateProxies(proxies, nil)
	capture, rows := nativeBindingCapture(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.kind == "wireguard" && !features.WithGVisor {
				t.Skip("WireGuard's actual constructor requires with_gvisor")
			}
			for _, upstream := range []C.Proxy{direct, tcpOnly} {
				row := nativeInspectionNamed(t, rows, tc.name+"-"+upstream.Name())
				request := nativeBindingRequest(row.ObjectID)
				request.Network = C.UDP
				binding, err := capture.BindExecutionBranch(t.Context(), request)
				if tc.needsUDP && upstream == tcpOnly {
					if !errors.Is(err, ErrRouteNativeBranchUnsupported) {
						t.Fatalf("%s admitted a TCP-only dialer for a UDP transport: %v", tc.name, err)
					}
					continue
				}
				if err != nil {
					t.Fatal("failed to bind the immutable transport", err)
				}
				resolved, err := binding.Resolve(t.Context())
				if err != nil || len(resolved.DependencyProxies()) != 1 || resolved.DependencyProxies()[0] != upstream {
					t.Fatal("actual dialer object identity missing", err)
				}
			}
		})
	}
}
