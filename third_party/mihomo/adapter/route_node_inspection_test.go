package adapter

import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/component/ca"
	C "github.com/metacubex/mihomo/constant"
)

// Host-only parsing/getter tests. The fixture endpoints are never dialled and
// capabilities assert local implementation, not credentials or reachability.
func TestRouteNativeNodeInspectionParsedLeafFacts(t *testing.T) {
	cases := []struct {
		name, kind, family, direction string
		udp                           bool
		mapping                       map[string]any
	}{
		{"vless", "Vless", "ipv4_only", "proxy", true, map[string]any{
			"type": "vless", "name": "vless-node", "server": "127.0.0.1", "port": 443,
			"uuid": "11111111-1111-4111-8111-111111111111", "udp": true, "ip-version": "ipv4"}},
		{"anytls", "AnyTLS", "ipv6_only", "proxy", true, map[string]any{
			"type": "anytls", "name": "anytls-node", "server": "127.0.0.1", "port": 443,
			"password": "fixture-only-anytls-secret", "udp": true, "ip-version": "ipv6"}},
		{"hysteria2", "Hysteria2", "any", "proxy", true, map[string]any{
			"type": "hysteria2", "name": "hysteria2-node", "server": "127.0.0.1", "port": 443,
			"password": "fixture-only-hysteria-secret", "udp": false}}, // native implementation ignores this raw UDP flag
		{"socks-udp", "Socks5", "any", "proxy", true, map[string]any{
			"type": "socks5", "name": "socks-node", "server": "127.0.0.1", "port": 1080, "udp": true}},
		{"socks-tcp", "Socks5", "any", "proxy", false, map[string]any{
			"type": "socks5", "name": "socks-node", "server": "127.0.0.1", "port": 1080, "udp": false}},
		{"http", "Http", "any", "proxy", false, map[string]any{
			"type": "http", "name": "http-node", "server": "127.0.0.1", "port": 8080}},
		{"direct", "Direct", "ipv6_only", "direct", true, map[string]any{
			"type": "direct", "name": "direct-node", "ip-version": "ipv6"}},
		{"reject", "Reject", "any", "reject", true, map[string]any{"type": "reject", "name": "reject-node"}},
		{"dns", "Dns", "any", "control", true, map[string]any{"type": "dns", "name": "dns-node"}},
		{"rematch", "Rematch", "any", "control", true, map[string]any{
			"type": "rematch", "name": "rematch-node", "target-sub-rule": "fixture-sub-rule"}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			proxy := mustParseRouteNode(t, test.mapping, WithProviderName("fixture-provider"))
			facts := mustRouteNodeInspection(t, proxy)
			if !facts.Complete || facts.Name != test.mapping["name"] || facts.Kind.String() != test.kind ||
				facts.Direction != test.direction || facts.AddressFamily != test.family || !facts.TCP || facts.UDP != test.udp ||
				!strings.HasPrefix(facts.ConfigurationSHA256, "sha256:") || !strings.HasPrefix(facts.RuntimeIdentity, "rn1:") {
				t.Fatalf("incorrect native scalar facts: %+v", facts)
			}
			if test.name != "reject" && facts.ProviderName != "fixture-provider" {
				t.Fatal("actual native provider option was not retained")
			}
		})
	}
}

func TestRouteNativeNodeInspectionConfigurationHashAndObjectABA(t *testing.T) {
	first := map[string]any{"type": "socks5", "name": "same-node", "port": 1080, "server": "127.0.0.1", "udp": true}
	reordered := map[string]any{"udp": true, "server": "127.0.0.1", "port": 1080, "name": "same-node", "type": "socks5"}
	left := mustRouteNodeInspection(t, mustParseRouteNode(t, first, WithProviderName("provider-one")))
	rightProxy := mustParseRouteNode(t, reordered, WithProviderName("provider-one"))
	right := mustRouteNodeInspection(t, rightProxy)
	if left.ConfigurationSHA256 != right.ConfigurationSHA256 || left.RuntimeIdentity == right.RuntimeIdentity {
		t.Fatal("semantic hash or distinct native object identity did not preserve ABA boundary")
	}
	if again := mustRouteNodeInspection(t, rightProxy); again != right {
		t.Fatal("inspection changed without reconstruction")
	}
	changedProvider := mustRouteNodeInspection(t, mustParseRouteNode(t, reordered, WithProviderName("provider-two")))
	if changedProvider.ConfigurationSHA256 == left.ConfigurationSHA256 {
		t.Fatal("provider option was excluded from configuration identity")
	}
	reordered["udp"] = false
	changedUDP := mustRouteNodeInspection(t, mustParseRouteNode(t, reordered, WithProviderName("provider-one")))
	if changedUDP.ConfigurationSHA256 == left.ConfigurationSHA256 || changedUDP.UDP {
		t.Fatal("accepted capability change did not change the hash")
	}
}

func TestRouteNativeNodeInspectionFreezesCallerDataAndNeverOutputsSecrets(t *testing.T) {
	const password = "fixture-only-secret-never-in-descriptor"
	alpn := []string{"h2", "http/1.1"}
	mapping := map[string]any{"type": "anytls", "name": "secret-node", "server": "127.0.0.1", "port": 443,
		"password": password, "udp": true, "alpn": alpn}
	cloned, clonedHash := routeNativeParseMapping(mapping, "")
	proxy := mustParseRouteNode(t, mapping)
	before := mustRouteNodeInspection(t, proxy)
	mapping["password"] = "fixture-replacement-secret"
	mapping["udp"] = false
	alpn[0] = "mutated"
	if cloned["alpn"].([]string)[0] != "h2" || cloned["password"] != password || clonedHash != before.ConfigurationSHA256 {
		t.Fatal("the mapping supplied to native parsing was not isolated")
	}
	if after := mustRouteNodeInspection(t, proxy); after != before {
		t.Fatal("caller mutation rewrote immutable accepted facts")
	}
	encoded, err := json.Marshal(before)
	if err != nil || strings.Contains(string(encoded), password) || strings.Contains(string(encoded), "fixture-replacement-secret") {
		t.Fatal("inspection leaked secret configuration")
	}
	changed := mustRouteNodeInspection(t, mustParseRouteNode(t, mapping))
	if changed.ConfigurationSHA256 == before.ConfigurationSHA256 {
		t.Fatal("accepted secret/configuration change was omitted from fingerprint")
	}
}

func TestRouteNativeNodeInspectionClonePreservesTypedNilAndNumericTypes(t *testing.T) {
	var protocols []string
	var nested map[string]any
	mapping := map[string]any{"alpn": protocols, "nested": nested, "port": uint16(1080), "explicit_empty": []string{}}
	cloned, hash := routeNativeParseMapping(mapping, "")
	if hash == "" || cloned["alpn"].([]string) != nil || cloned["nested"].(map[string]any) != nil ||
		cloned["port"].(uint16) != 1080 || cloned["explicit_empty"].([]string) == nil {
		t.Fatal("immutable input clone changed native decoder semantics")
	}
}

func TestRouteNativeNodeInspectionCertificatesAreHashedWithoutExposure(t *testing.T) {
	cert1, key1, _, err := ca.NewRandomTLSKeyPair(ca.KeyPairTypeEd25519)
	if err != nil {
		t.Fatal("ephemeral test key generation failed")
	}
	cert2, key2, _, err := ca.NewRandomTLSKeyPair(ca.KeyPairTypeEd25519)
	if err != nil {
		t.Fatal("ephemeral test key generation failed")
	}
	mapping := map[string]any{"type": "anytls", "name": "certificate-node", "server": "127.0.0.1", "port": 443,
		"password": "fixture-password", "certificate": cert1, "private-key": key1}
	first := mustRouteNodeInspection(t, mustParseRouteNode(t, mapping))
	mapping["certificate"], mapping["private-key"] = cert2, key2
	second := mustRouteNodeInspection(t, mustParseRouteNode(t, mapping))
	encoded, err := json.Marshal(first)
	if err != nil || !first.Complete || !second.Complete || first.ConfigurationSHA256 == second.ConfigurationSHA256 ||
		strings.Contains(string(encoded), "PRIVATE KEY") || strings.Contains(string(encoded), cert1) || strings.Contains(string(encoded), key1) {
		t.Fatal("inline certificate identity was missing or exposed")
	}
	mapping["certificate"], mapping["private-key"] = "missing-fixture-certificate.pem", "missing-fixture-key.pem"
	dynamic := mustRouteNodeInspection(t, mustParseRouteNode(t, mapping))
	if dynamic.Complete || dynamic.ConfigurationSHA256 == "" {
		t.Fatal("dynamic certificate file was falsely attested as immutable")
	}
}

func TestRouteNativeNodeInspectionBuiltinsAndOpaqueManualObjects(t *testing.T) {
	for _, original := range []C.ProxyAdapter{outbound.NewDirect(), outbound.NewCompatible(), outbound.NewReject(), outbound.NewRejectDrop(), outbound.NewPass(), outbound.NewPassRule()} {
		proxy := NewProxy(original)
		facts := mustRouteNodeInspection(t, proxy)
		if !facts.Complete || facts.ConfigurationSHA256 == "" || facts.RuntimeIdentity == "" {
			t.Fatal("concrete built-in did not provide immutable facts")
		}
		if facts.Kind == C.Compatible && facts.Direction != "direct" {
			t.Fatal("COMPATIBLE is native Direct, not proxy egress")
		}
		if NewProxy(original).routeNodeInspection.RuntimeIdentity == facts.RuntimeIdentity {
			t.Fatal("fresh proxy wrapper reused an object identity")
		}
	}
	manualSocks, err := outbound.NewSocks5(outbound.Socks5Option{Name: "opaque-socks", Server: "127.0.0.1", Port: 1080, UDP: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, original := range []C.ProxyAdapter{manualSocks, outbound.NewBase(outbound.BaseOption{Name: "opaque-group", Type: C.Selector, UDP: true})} {
		facts := mustRouteNodeInspection(t, NewProxy(original))
		if facts.Complete || facts.RuntimeIdentity == "" || facts.Kind != C.AdapterType(-1) || facts.Direction != "unknown" {
			t.Fatal("manually constructed unparsed object gained leaf authority")
		}
	}
}

func TestRouteNativeNodeInspectionOpaqueCallbacksAreNeverInvoked(t *testing.T) {
	custom := &routeNodeOpaqueAdapter{Base: outbound.NewBase(outbound.BaseOption{Name: "forged-vless", Type: C.Vless, UDP: true})}
	proxy := NewProxy(custom)
	for i := 0; i < 3; i++ {
		facts := mustRouteNodeInspection(t, proxy)
		if facts.Complete || facts.ConfigurationSHA256 != "" || facts.RuntimeIdentity == "" {
			t.Fatal("custom advertised type was trusted")
		}
	}
	if custom.calls.Load() != 0 {
		t.Fatal("inspection called an opaque virtual method")
	}
	proxy.ProxyAdapter = outbound.NewDirect()
	facts, err := proxy.RouteNativeNodeInspection()
	if err == nil || facts.Complete {
		t.Fatal("replacement of the wrapped adapter retained frozen authority")
	}
}

// Keep the fast constructor comparison equivalent to a full inspection,
// including any future BaseOption fields. Never accept another instance.
func TestRouteNativeBaseComparisonCoversEveryOption(t *testing.T) {
	opts := outbound.BaseOption{Name: "a", Addr: "localhost:443", Type: C.Vless, ProviderName: "p", UDP: true, XUDP: true, TFO: true, MPTCP: true, Interface: "lo", RoutingMark: 7, Prefer: 1}
	b := outbound.NewBase(opts)
	id := b.RouteNativeBaseIdentity()
	if got, ok := b.RouteNativeBaseInspection(); !ok || got != opts || !b.MatchesRouteNativeBase(&got, id) {
		t.Fatal("original constructor rejected")
	}
	if (*outbound.Base)(nil).MatchesRouteNativeBase(&opts, id) || b.MatchesRouteNativeBase(nil, id) || outbound.NewBase(opts).MatchesRouteNativeBase(&opts, id) {
		t.Fatal("nil or replacement Base accepted")
	}
	for i := 0; i < reflect.TypeOf(opts).NumField(); i++ {
		changed := opts
		v := reflect.ValueOf(&changed).Elem()
		f := v.Field(i)
		name := v.Type().Field(i).Name
		switch f.Kind() {
		case reflect.Bool:
			f.SetBool(!f.Bool())
		case reflect.String:
			f.SetString(f.String() + "-other")
		case reflect.Int:
			f.SetInt(f.Int() + 1)
		default:
			t.Fatalf("add coverage for %s", name)
		}
		if b.MatchesRouteNativeBase(&changed, id) {
			t.Errorf("accepted changed %s", name)
		}
	}
}

func TestRouteNativeNodeInspectionBuiltinBaseReplacementCannotBorrowFrozenFacts(t *testing.T) {
	direct := outbound.NewDirect()
	proxy := NewProxy(direct)
	original := mustRouteNodeInspection(t, proxy)
	if name, kind, valid := proxy.RouteNativeMemberIdentity(); !valid || name != original.Name || kind != original.Kind {
		t.Fatal("group member and full node inspection disagree")
	}
	// Recreate every scalar exactly. Only the constructor UUID changes.
	options, ok := direct.RouteNativeBaseInspection()
	if !ok {
		t.Fatal("missing builtin base")
	}
	direct.Base = outbound.NewBase(options)
	if _, _, valid := proxy.RouteNativeMemberIdentity(); valid {
		t.Fatal("group member retained the replaced base's authority")
	}
	changed, err := proxy.RouteNativeNodeInspection()
	if err == nil || changed.Complete || changed.RuntimeIdentity != original.RuntimeIdentity {
		t.Fatal("replaced underlying builtin Base borrowed old immutable receipt")
	}
}

func TestRouteNativeMemberIdentityRejectsInvalidNamesAndLiveAdapterChanges(t *testing.T) {
	for _, name := range []string{"", "bad\nname", "\xff", strings.Repeat("a", 257)} {
		if ValidRouteInspectionName(name) {
			t.Fatalf("accepted invalid group member name %q", name)
		}
	}
	if !ValidRouteInspectionName("香港 AnyTLS") || !ValidRouteInspectionName(strings.Repeat("a", 256)) {
		t.Fatal("valid name rejected")
	}
	proxy := NewProxy(outbound.NewDirect())
	proxy.ProxyAdapter = outbound.NewDirect()
	if _, _, valid := proxy.RouteNativeMemberIdentity(); valid {
		t.Fatal("replacement adapter retained a previously valid group member")
	}
}

func TestRouteNativeNodeInspectionOpaqueAPIOptionsCannotBecomeComplete(t *testing.T) {
	mapping := map[string]any{"type": "anytls", "name": "opaque-api", "server": "127.0.0.1", "port": 443, "password": "fixture-secret"}
	dialer := &routeNodeOpaqueDialer{}
	facts := mustRouteNodeInspection(t, mustParseRouteNode(t, mapping, WithDialerForAPI(dialer)))
	if facts.Complete || facts.ConfigurationSHA256 == "" || facts.Kind != C.AnyTLS {
		t.Fatal("consumed opaque API dialer was falsely complete")
	}
	mapping["dialer-proxy"] = "opaque-parent"
	withoutTunnel := mustRouteNodeInspection(t, mustParseRouteNode(t, mapping))
	if withoutTunnel.Complete || withoutTunnel.DialerProxy != "opaque-parent" {
		t.Fatal("named dialer without an actual tunnel source was falsely complete")
	}
	facts = mustRouteNodeInspection(t, mustParseRouteNode(t, mapping, WithTunnelForAPI(routeNodeOpaqueTunnel{})))
	if facts.Complete || facts.ConfigurationSHA256 == "" || facts.DialerProxy != "opaque-parent" {
		t.Fatal("consumed opaque named-dialer tunnel was falsely complete")
	}
	if dialer.calls.Load() != 0 {
		t.Fatal("getter or parser contacted opaque dialer")
	}
}

func TestRouteNativeNodeInspectionUnusedAPIOptionsDoNotDisableActualLeaves(t *testing.T) {
	for _, mapping := range []map[string]any{
		{"type": "anytls", "name": "unused-tunnel", "server": "127.0.0.1", "port": 443, "password": "fixture-secret"},
		{"type": "vless", "name": "unused-tunnel", "server": "127.0.0.1", "port": 443, "uuid": "11111111-1111-4111-8111-111111111111"},
		{"type": "hysteria2", "name": "unused-tunnel", "server": "127.0.0.1", "port": 443, "password": "fixture-secret"},
		{"type": "socks5", "name": "unused-tunnel", "server": "127.0.0.1", "port": 1080},
	} {
		t.Run(mapping["type"].(string), func(t *testing.T) {
			plain := mustRouteNodeInspection(t, mustParseRouteNode(t, mapping))
			withUnusedTunnel := mustRouteNodeInspection(t, mustParseRouteNode(t, mapping, WithTunnelForAPI(routeNodeOpaqueTunnel{})))
			if !withUnusedTunnel.Complete || withUnusedTunnel.ConfigurationSHA256 != plain.ConfigurationSHA256 ||
				withUnusedTunnel.Kind != plain.Kind || withUnusedTunnel.RuntimeIdentity == plain.RuntimeIdentity {
				t.Fatal("unused API tunnel blocked or changed native scalar facts")
			}
		})
	}
	dialer := &routeNodeOpaqueDialer{}
	for _, mapping := range []map[string]any{
		{"type": "direct", "name": "unused-api-direct"},
		{"type": "dns", "name": "unused-api-dns"},
		{"type": "reject", "name": "unused-api-reject"},
		{"type": "rematch", "name": "unused-api-rematch", "target-sub-rule": "fixture-rule"},
	} {
		facts := mustRouteNodeInspection(t, mustParseRouteNode(t, mapping, WithDialerForAPI(dialer), WithTunnelForAPI(routeNodeOpaqueTunnel{})))
		if !facts.Complete {
			t.Fatal("unused API option disabled native direct/control leaf")
		}
	}
	if dialer.calls.Load() != 0 {
		t.Fatal("unused opaque API dialer was called")
	}
}

func TestRouteNativeNodeInspectionOpaqueAPIL3DialerRemainsIncomplete(t *testing.T) {
	dialer := &routeNodeOpaqueDialer{}
	certificate, privateKey, _, err := ca.NewRandomTLSKeyPair(ca.KeyPairTypeEd25519)
	if err != nil {
		t.Fatal("ephemeral test key generation failed")
	}
	mapping := map[string]any{
		"type": "openvpn", "name": "opaque-l3", "server": "127.0.0.1", "port": 1194,
		"ca": certificate, "cert": certificate, "key": privateKey,
	}
	facts := mustRouteNodeInspection(t, mustParseRouteNode(t, mapping, WithDialerForAPI(dialer)))
	if facts.Complete || facts.Kind != C.OpenVPN || facts.ConfigurationSHA256 == "" || dialer.calls.Load() != 0 {
		t.Fatal("consumed opaque L3 dialer obtained immutable inspection authority")
	}
}

func TestRouteNativeNodeInspectionSMuxAndAutoClosePreserveNativeLeafFacts(t *testing.T) {
	for _, onlyTCP := range []bool{false, true} {
		mapping := map[string]any{"type": "socks5", "name": "mux-leaf", "server": "127.0.0.1", "port": 1080, "udp": false,
			"smux": map[string]any{"enabled": true, "protocol": "smux", "only-tcp": onlyTCP}}
		facts := mustRouteNodeInspection(t, mustParseRouteNode(t, mapping))
		if !facts.Complete || facts.Kind != C.Socks5 || !facts.TCP || facts.UDP != !onlyTCP {
			t.Fatalf("real smux capabilities were not preserved through auto-close: %+v", facts)
		}
	}
}

func TestRouteNativeNodeInspectionNonPureMappingIsIncompleteWithoutMarshallingHooks(t *testing.T) {
	var hooks atomic.Int64
	mapping := map[string]any{"type": "socks5", "name": "non-pure-input", "server": "127.0.0.1", "port": 1080,
		"ignored-custom": routeNodeOpaqueJSON{calls: &hooks}}
	facts := mustRouteNodeInspection(t, mustParseRouteNode(t, mapping))
	if facts.Complete || facts.ConfigurationSHA256 != "" || hooks.Load() != 0 {
		t.Fatal("opaque mapping obtained a fingerprint or executed user marshalling")
	}
	mapping["ignored-custom"] = mapping
	facts = mustRouteNodeInspection(t, mustParseRouteNode(t, mapping))
	if facts.Complete || facts.ConfigurationSHA256 != "" {
		t.Fatal("cyclic configuration was attested")
	}
}

func mustParseRouteNode(t *testing.T, mapping map[string]any, options ...ProxyOption) C.Proxy {
	t.Helper()
	proxy, err := ParseProxy(mapping, options...)
	if err != nil {
		t.Fatal("native fixture parsing failed: " + err.Error())
	}
	t.Cleanup(func() { _ = proxy.Close() })
	return proxy
}

func mustRouteNodeInspection(t *testing.T, proxy C.Proxy) C.RouteNativeNodeInspection {
	t.Helper()
	facts, err := proxy.(C.RouteNativeNodeInspector).RouteNativeNodeInspection()
	if err != nil {
		t.Fatal(err)
	}
	return facts
}

type routeNodeOpaqueAdapter struct {
	*outbound.Base
	calls atomic.Int64
}

func (p *routeNodeOpaqueAdapter) MarshalJSON() ([]byte, error) {
	p.calls.Add(1)
	panic("must not marshal opaque adapter")
}
func (p *routeNodeOpaqueAdapter) Name() string { p.calls.Add(1); panic("must not read opaque name") }
func (p *routeNodeOpaqueAdapter) Type() C.AdapterType {
	p.calls.Add(1)
	panic("must not read opaque kind")
}
func (p *routeNodeOpaqueAdapter) ProxyInfo() C.ProxyInfo {
	p.calls.Add(1)
	panic("must not read opaque info")
}
func (p *routeNodeOpaqueAdapter) SupportUDP() bool {
	p.calls.Add(1)
	panic("must not read opaque capability")
}
func (p *routeNodeOpaqueAdapter) Unwrap(*C.Metadata, bool) C.Proxy {
	p.calls.Add(1)
	panic("must not select opaque adapter")
}

type routeNodeOpaqueDialer struct{ calls atomic.Int64 }

func (d *routeNodeOpaqueDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	d.calls.Add(1)
	panic("no network allowed")
}
func (d *routeNodeOpaqueDialer) ListenPacket(context.Context, string, string, netip.AddrPort) (net.PacketConn, error) {
	d.calls.Add(1)
	panic("no network allowed")
}

type routeNodeOpaqueTunnel struct{}

func (routeNodeOpaqueTunnel) HandleTCPConn(net.Conn, *C.Metadata) {
	panic("opaque tunnel must not be used")
}
func (routeNodeOpaqueTunnel) HandleUDPPacket(C.UDPPacket, *C.Metadata) {
	panic("opaque tunnel must not be used")
}
func (routeNodeOpaqueTunnel) NatTable() C.NatTable { panic("opaque tunnel must not be used") }

type routeNodeOpaqueJSON struct{ calls *atomic.Int64 }

func (v routeNodeOpaqueJSON) MarshalJSON() ([]byte, error) {
	v.calls.Add(1)
	panic("opaque marshalling must not be used")
}
