package adapter

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/metacubex/mihomo/adapter/outbound"
	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"
)

var errRouteNativeNodeInspection = errors.New("native node inspection is unavailable")

// The returned struct is a copy. No delegated virtual method, current group
// selection, health state, configuration map, or secret is read here.
func (p *Proxy) RouteNativeNodeInspection() (C.RouteNativeNodeInspection, error) {
	if p == nil {
		return C.RouteNativeNodeInspection{}, errRouteNativeNodeInspection
	}
	value := p.routeNodeInspection
	if !p.routeNativeNodeCurrent() {
		value.Complete = false
		return value, errRouteNativeNodeInspection
	}
	return value, nil
}

func (p *Proxy) routeNativeNodeCurrent() bool {
	return p.routeAdapterComparable && p.ProxyAdapter == p.routeNodeAdapter &&
		(!p.routeNodeInspection.Complete || p.routeNodeValidator != nil && p.routeNodeValidator())
}

// RouteNativeMemberIdentity checks the live wrapper and leaf each time, but
// avoids copying the full node descriptor for group membership checks.
func (p *Proxy) RouteNativeMemberIdentity() (string, C.AdapterType, bool) {
	if p == nil || !p.routeMemberValid || !p.routeNativeNodeCurrent() {
		return "", 0, false
	}
	return p.routeNodeInspection.Name, p.routeNodeInspection.Kind, true
}

// ValidRouteInspectionName accepts bounded member and provider names for native routing.
func ValidRouteInspectionName(value string) bool {
	if value == "" || len(value) > 256 || !utf8.ValidString(value) {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func (p *Proxy) freezeRouteNativeNodeInspection(value C.RouteNativeNodeInspection) {
	// Every wrapper, including opaque groups/custom implementations, receives a
	// fresh immutable identity. Semantic equality must never conceal object ABA.
	value.RuntimeIdentity = "rn1:" + strings.ReplaceAll(utils.NewUUIDV4().String(), "-", "")
	p.routeNodeInspection = value
	p.routeNodeAdapter = p.ProxyAdapter
	p.routeAdapterComparable = p.ProxyAdapter != nil && reflect.TypeOf(p.ProxyAdapter).Comparable()
	p.routeMemberValid = ValidRouteInspectionName(value.Name) && value.Kind.String() != "Unknown"
}

func routeNativeBuiltinInspection(proxy C.ProxyAdapter) C.RouteNativeNodeInspection {
	value := routeNativeUnknownInspection()
	switch proxy.(type) {
	case *outbound.Direct, *outbound.Reject, *outbound.Dns:
		value = routeNativeParsedLeafInspection(proxy)
		if !value.Complete {
			return value
		}
		base, _ := proxy.(interface {
			RouteNativeBaseInspection() (outbound.BaseOption, bool)
		}).RouteNativeBaseInspection()
		value.ConfigurationSHA256 = routeNativeHash(base)
	default:
		value = routeNativeGroupIdentityInspection(proxy)
	}
	return value
}

// Group implementations import adapter/provider, so importing outboundgroup
// here would create a cycle. Check exact native concrete type identity instead;
// an arbitrary adapter implementing a familiar getter must never be called.
// Only the concrete group's exported Base is read, with the pure Base getter.
// These are wrapper identity labels, not leaf capabilities or grant authority.
func routeNativeGroupIdentityInspection(proxy C.ProxyAdapter) C.RouteNativeNodeInspection {
	value := routeNativeUnknownInspection()
	if proxy == nil {
		return value
	}
	rv := reflect.ValueOf(proxy)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return value
	}
	groupType := rv.Type().Elem()
	if groupType.PkgPath() != "github.com/metacubex/mihomo/adapter/outboundgroup" {
		return value
	}
	var expected C.AdapterType
	switch groupType.Name() {
	case "Selector":
		expected = C.Selector
	case "URLTest":
		expected = C.URLTest
	case "Fallback":
		expected = C.Fallback
	case "LoadBalance":
		expected = C.LoadBalance
	default:
		return value
	}
	groupBase := rv.Elem().FieldByName("GroupBase")
	if !groupBase.IsValid() || groupBase.Kind() != reflect.Pointer || groupBase.IsNil() {
		return value
	}
	baseField := groupBase.Elem().FieldByName("Base")
	if !baseField.IsValid() || !baseField.CanInterface() {
		return value
	}
	base, ok := baseField.Interface().(*outbound.Base)
	if !ok {
		return value
	}
	baseFacts, valid := base.RouteNativeBaseInspection()
	if valid && baseFacts.Type == expected {
		value.Name, value.Kind = baseFacts.Name, baseFacts.Type
	}
	return value
}

func routeNativeUnknownInspection() C.RouteNativeNodeInspection {
	return C.RouteNativeNodeInspection{Kind: C.AdapterType(-1), Direction: "unknown", AddressFamily: "unknown"}
}

// An API option is opaque only when the actual concrete constructor consumes
// it. config.Parse supplies TunnelForAPI to every proxy: a leaf without a named
// dialer never reads that tunnel. BasicOption.NewDialer consumes an API dialer
// first, or the tunnel for a named dialer. The native stateless tunnel is the
// only known named-dialer source; its live child graph still needs independent
// source fencing. Direct/control constructors do not use NewDialer at all.
func routeNativeOpaqueAPIConfiguration(proxy C.ProxyAdapter, option outbound.BasicOption) bool {
	switch proxy.(type) {
	case *outbound.Direct, *outbound.Reject, *outbound.Dns, *outbound.Rematch:
		return false
	case *outbound.ShadowSocks, *outbound.ShadowSocksR, *outbound.Socks5, *outbound.Http,
		*outbound.Vmess, *outbound.Vless, *outbound.Snell, *outbound.Trojan,
		*outbound.Hysteria, *outbound.Hysteria2, *outbound.WireGuard, *outbound.Tuic,
		*outbound.GostRelay, *outbound.Ssh, *outbound.Mieru, *outbound.AnyTLS,
		*outbound.Sudoku, *outbound.Masque, *outbound.TrustTunnel, *outbound.OpenVPN, *outbound.Tailscale:
		return option.DialerForAPI != nil || option.DialerProxy != "" && !routeNativeStatelessTunnel(option.TunnelForAPI)
	default:
		return true
	}
}

// Do not import tunnel (it would form a dependency cycle), call SDK methods, or
// identify it by a virtual string. This exact native value type has no fields,
// so there is no mutable/custom receiver state hidden behind the fingerprint.
func routeNativeStatelessTunnel(tunnel C.Tunnel) bool {
	if tunnel == nil {
		return false
	}
	typeOf := reflect.TypeOf(tunnel)
	return typeOf.Kind() == reflect.Struct && typeOf.PkgPath() == "github.com/metacubex/mihomo/tunnel" &&
		typeOf.Name() == "tunnel" && typeOf.NumField() == 0
}

// A hand-constructed concrete builtin exposes its Base pointer in Go. Bind that
// pointer's immutable constructor scalars/identity too; swapping Base must not
// borrow an earlier inspection. Only whitelisted concrete leaves reach here.
func routeNativeLeafValidator(proxy C.ProxyAdapter) func() bool {
	if !routeNativeParsedLeafInspection(proxy).Complete {
		return nil
	}
	baseGetter := proxy.(interface {
		RouteNativeBaseIdentity() [16]byte
		RouteNativeBaseInspection() (outbound.BaseOption, bool)
	})
	base, _ := baseGetter.RouteNativeBaseInspection()
	identity := baseGetter.RouteNativeBaseIdentity()
	return func() bool {
		current, valid := baseGetter.RouteNativeBaseInspection()
		return valid && current == base && baseGetter.RouteNativeBaseIdentity() == identity
	}
}

// Only concrete parser-owned leaf implementations are trusted. Embedding Base
// or advertising a familiar Type cannot turn an arbitrary adapter into a leaf.
func routeNativeParsedLeafInspection(proxy C.ProxyAdapter) C.RouteNativeNodeInspection {
	value := routeNativeUnknownInspection()
	if proxy == nil || reflect.ValueOf(proxy).Kind() != reflect.Pointer || reflect.ValueOf(proxy).IsNil() {
		return value
	}
	var expected []C.AdapterType
	switch proxy.(type) {
	case *outbound.Direct:
		expected = []C.AdapterType{C.Direct, C.Compatible}
	case *outbound.Reject:
		expected = []C.AdapterType{C.Reject, C.RejectDrop, C.Pass, C.PassRule}
	case *outbound.Dns:
		expected = []C.AdapterType{C.Dns}
	case *outbound.Rematch:
		expected = []C.AdapterType{C.Rematch}
	case *outbound.ShadowSocks:
		expected = []C.AdapterType{C.Shadowsocks}
	case *outbound.ShadowSocksR:
		expected = []C.AdapterType{C.ShadowsocksR}
	case *outbound.Socks5:
		expected = []C.AdapterType{C.Socks5}
	case *outbound.Http:
		expected = []C.AdapterType{C.Http}
	case *outbound.Vmess:
		expected = []C.AdapterType{C.Vmess}
	case *outbound.Vless:
		expected = []C.AdapterType{C.Vless}
	case *outbound.Snell:
		expected = []C.AdapterType{C.Snell}
	case *outbound.Trojan:
		expected = []C.AdapterType{C.Trojan}
	case *outbound.Hysteria:
		expected = []C.AdapterType{C.Hysteria}
	case *outbound.Hysteria2:
		expected = []C.AdapterType{C.Hysteria2}
	case *outbound.WireGuard:
		expected = []C.AdapterType{C.WireGuard}
	case *outbound.Tuic:
		expected = []C.AdapterType{C.Tuic}
	case *outbound.GostRelay:
		expected = []C.AdapterType{C.GostRelay}
	case *outbound.Ssh:
		expected = []C.AdapterType{C.Ssh}
	case *outbound.Mieru:
		expected = []C.AdapterType{C.Mieru}
	case *outbound.AnyTLS:
		expected = []C.AdapterType{C.AnyTLS}
	case *outbound.Sudoku:
		expected = []C.AdapterType{C.Sudoku}
	case *outbound.Masque:
		expected = []C.AdapterType{C.Masque}
	case *outbound.TrustTunnel:
		expected = []C.AdapterType{C.TrustTunnel}
	case *outbound.OpenVPN:
		expected = []C.AdapterType{C.OpenVPN}
	case *outbound.Tailscale:
		expected = []C.AdapterType{C.Tailscale}
	default:
		return value
	}
	base, ok := proxy.(interface {
		RouteNativeBaseInspection() (outbound.BaseOption, bool)
	}).RouteNativeBaseInspection()
	if !ok {
		return value
	}
	knownKind := false
	for _, kind := range expected {
		knownKind = knownKind || base.Type == kind
	}
	if !knownKind {
		return value
	}
	value.Name, value.Kind, value.ProviderName = base.Name, base.Type, base.ProviderName
	value.TCP, value.UDP = true, base.UDP // known concrete local implementations only
	switch base.Prefer {
	case C.DualStack, C.IPv4Prefer, C.IPv6Prefer:
		value.AddressFamily = "any"
	case C.IPv4Only:
		value.AddressFamily = "ipv4_only"
	case C.IPv6Only:
		value.AddressFamily = "ipv6_only"
	default:
		return value
	}
	switch base.Type {
	case C.Direct, C.Compatible:
		value.Direction = "direct"
	case C.Reject, C.RejectDrop:
		value.Direction = "reject"
	case C.Pass, C.PassRule, C.Dns, C.Rematch:
		value.Direction = "control"
	default:
		value.Direction = "proxy"
	}
	value.Complete = true
	return value
}

func routeNativeHash(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil || len(encoded) > 1024*1024 {
		return ""
	}
	sum := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Freeze the pure data actually supplied to the native parser, preserving its
// numeric/slice types. Arbitrary custom values are not marshalled: their hooks
// are opaque and cannot provide a trustworthy fingerprint. In that case the
// existing parser remains usable, but this optional inspection is incomplete.
func routeNativeParseMapping(mapping map[string]any, providerName string) (map[string]any, string) {
	budget := 16_384
	copied, ok := cloneRouteNativeData(mapping, 0, &budget)
	if !ok {
		return mapping, ""
	}
	cloned := copied.(map[string]any)
	hash := routeNativeHash(struct {
		Mapping      map[string]any `json:"mapping"`
		ProviderName string         `json:"provider_name"`
	}{cloned, providerName})
	return cloned, hash
}

func cloneRouteNativeData(value any, depth int, budget *int) (any, bool) {
	*budget--
	if depth > 32 || *budget < 0 {
		return nil, false
	}
	if value == nil {
		return nil, true
	}
	rv := reflect.ValueOf(value)
	// json.Number is an ordinary parser scalar, not a user-defined hook.
	if _, ok := value.(json.Number); ok {
		return value, true
	}
	if rv.Type().PkgPath() != "" {
		return nil, false
	}
	switch rv.Kind() {
	case reflect.String, reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		return value, true
	case reflect.Map:
		if rv.Type().Key() != reflect.TypeOf("") {
			return nil, false
		}
		if rv.IsNil() {
			return reflect.Zero(rv.Type()).Interface(), true
		}
		result := reflect.MakeMapWithSize(rv.Type(), rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			cloned, ok := cloneRouteNativeData(iter.Value().Interface(), depth+1, budget)
			if !ok {
				return nil, false
			}
			item := reflect.Zero(rv.Type().Elem())
			if cloned != nil {
				item = reflect.ValueOf(cloned)
			}
			result.SetMapIndex(iter.Key(), item)
		}
		return result.Interface(), true
	case reflect.Slice, reflect.Array:
		if rv.Kind() == reflect.Slice && rv.IsNil() {
			return reflect.Zero(rv.Type()).Interface(), true
		}
		var result reflect.Value
		if rv.Kind() == reflect.Array {
			result = reflect.New(rv.Type()).Elem()
		} else {
			result = reflect.MakeSlice(rv.Type(), rv.Len(), rv.Len())
		}
		for i := 0; i < rv.Len(); i++ {
			cloned, ok := cloneRouteNativeData(rv.Index(i).Interface(), depth+1, budget)
			if !ok {
				return nil, false
			}
			if cloned != nil {
				result.Index(i).Set(reflect.ValueOf(cloned))
			}
		}
		return result.Interface(), true
	default:
		return nil, false
	}
}

func routeNativeDynamicCertificate(mapping map[string]any, kind C.AdapterType) bool {
	switch kind {
	case C.Http, C.Vmess, C.Vless, C.Trojan, C.Hysteria, C.Hysteria2, C.Tuic, C.AnyTLS, C.Masque, C.TrustTunnel, C.OpenVPN, C.Ssh:
		for _, key := range []string{"certificate", "private-key"} {
			if text, ok := mapping[key].(string); ok && text != "" && !strings.Contains(text, "-----BEGIN ") {
				return true
			}
		}
	}
	return false
}
