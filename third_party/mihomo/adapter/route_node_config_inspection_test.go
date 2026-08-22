package adapter_test

import (
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	_ "github.com/metacubex/mihomo/hub/executor" // actual config.temporaryUpdateGeneral linkname implementation
	T "github.com/metacubex/mihomo/tunnel"
)

// Exercise the real config.Parse -> WithTunnelForAPI(T.Tunnel) production
// path, not only bare ParseProxy. No config is applied, provider initialized,
// native decision executed, endpoint dialled, or user credential supplied.
func TestRouteNativeNodeInspectionActualConfigParse(t *testing.T) {
	parsed, err := config.Parse([]byte(`
mode: rule
ipv6: false
geo-auto-update: false
dns:
  enable: false
  nameserver: [127.0.0.1]
  fallback-filter:
    geoip: false
proxies:
  - name: fixture-vless
    type: vless
    server: 127.0.0.1
    port: 443
    uuid: 11111111-1111-4111-8111-111111111111
    udp: true
  - name: fixture-anytls
    type: anytls
    server: 127.0.0.1
    port: 443
    password: fixture-only-secret
    udp: true
  - name: fixture-hysteria2
    type: hysteria2
    server: 127.0.0.1
    port: 443
    password: fixture-only-secret
  - name: fixture-socks
    type: socks5
    server: 127.0.0.1
    port: 1080
    udp: true
  - name: fixture-vless-chain
    type: vless
    server: 127.0.0.1
    port: 443
    uuid: 11111111-1111-4111-8111-111111111111
    dialer-proxy: DIRECT
    udp: true
proxy-groups:
  - name: fixture-manual
    type: select
    proxies: [fixture-vless, fixture-anytls, fixture-hysteria2, fixture-socks]
rules:
  - MATCH,fixture-manual
`))
	if err != nil {
		t.Fatal("real config parsing failed: " + err.Error())
	}
	t.Cleanup(func() {
		for _, provider := range parsed.Providers {
			if closer, ok := provider.(interface{ Close() error }); ok {
				_ = closer.Close()
			}
		}
		for _, proxy := range parsed.Proxies {
			_ = proxy.Close()
		}
	})
	for name, kind := range map[string]C.AdapterType{
		"fixture-vless": C.Vless, "fixture-anytls": C.AnyTLS,
		"fixture-hysteria2": C.Hysteria2, "fixture-socks": C.Socks5,
		"fixture-vless-chain": C.Vless,
	} {
		t.Run(name, func(t *testing.T) {
			inspector, ok := parsed.Proxies[name].(C.RouteNativeNodeInspector)
			if !ok {
				t.Fatal("real profile node lacks optional native inspector")
			}
			facts, err := inspector.RouteNativeNodeInspection()
			if err != nil || !facts.Complete || facts.Kind != kind || facts.Name != name ||
				facts.Direction != "proxy" || !facts.TCP || !facts.UDP || facts.ConfigurationSHA256 == "" || facts.RuntimeIdentity == "" {
				t.Fatalf("real production parser did not retain leaf facts: %+v err=%v", facts, err)
			}
			if name == "fixture-vless-chain" && facts.DialerProxy != "DIRECT" {
				t.Fatal("native named chain was not retained")
			}
		})
	}
	group, err := parsed.Proxies["fixture-manual"].(C.RouteNativeNodeInspector).RouteNativeNodeInspection()
	if err != nil || group.Name != "fixture-manual" || group.Kind != C.Selector || group.Complete || group.RuntimeIdentity == "" {
		t.Fatalf("actual parsed group identity is invalid: %+v err=%v", group, err)
	}
}

func TestRouteNativeNodeInspectionNamedChainRequiresActualNativeTunnel(t *testing.T) {
	mapping := map[string]any{
		"type": "vless", "name": "fixture-chain", "server": "127.0.0.1", "port": 443,
		"uuid": "11111111-1111-4111-8111-111111111111", "dialer-proxy": "DIRECT",
	}
	parse := func(mapping map[string]any, options ...adapter.ProxyOption) C.RouteNativeNodeInspection {
		proxy, err := adapter.ParseProxy(mapping, options...)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = proxy.Close() })
		facts, err := proxy.(C.RouteNativeNodeInspector).RouteNativeNodeInspection()
		if err != nil {
			t.Fatal(err)
		}
		return facts
	}
	bare := parse(mapping)
	native := parse(mapping, adapter.WithTunnelForAPI(T.Tunnel))
	if bare.Complete || !native.Complete || native.DialerProxy != "DIRECT" || native.ConfigurationSHA256 != bare.ConfigurationSHA256 {
		t.Fatal("named chain native source was guessed, omitted, or confused with configuration identity")
	}
	delete(mapping, "dialer-proxy")
	noChain := parse(mapping, adapter.WithTunnelForAPI(T.Tunnel))
	if !noChain.Complete || noChain.DialerProxy != "" || noChain.ConfigurationSHA256 == native.ConfigurationSHA256 {
		t.Fatal("named-chain key was excluded from accepted configuration fingerprint")
	}
}
