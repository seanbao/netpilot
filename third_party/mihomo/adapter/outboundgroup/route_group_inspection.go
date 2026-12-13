package outboundgroup

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/metacubex/mihomo/adapter"
	AP "github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"

	"github.com/dlclark/regexp2"
)

var ErrRouteNativeGroupInspection = errors.New("native group cannot be inspected faithfully")

type routeGroupAlgorithm struct {
	TestURL         string
	ExpectedStatus  string
	Tolerance       uint16
	DefaultSelected string
}

type routeMemberIdentity struct {
	name string
	kind C.AdapterType
}

func routeInspectionMemberIdentity(proxy C.Proxy) (routeMemberIdentity, error) {
	wrapped, ok := proxy.(*adapter.Proxy)
	if !ok || wrapped == nil {
		return routeMemberIdentity{}, ErrRouteNativeGroupInspection
	}
	name, kind, valid := wrapped.RouteNativeMemberIdentity()
	if !valid {
		return routeMemberIdentity{}, ErrRouteNativeGroupInspection
	}
	return routeMemberIdentity{name, kind}, nil
}

// Only actual factory-owned provider implementations can expose member lists.
// Even a familiar provider wrapper must not delegate Type to an opaque vehicle.
func routeInspectionProviderVehicle(provider P.ProxyProvider) (P.VehicleType, error) {
	switch pd := provider.(type) {
	case *AP.CompatibleProvider:
		if pd != nil {
			return P.Compatible, nil
		}
	case *AP.InlineProvider:
		if pd != nil {
			return P.Inline, nil
		}
	case *AP.ProxySetProvider:
		if pd != nil && pd.Fetcher != nil {
			switch vehicle := pd.Vehicle().(type) {
			case *resource.FileVehicle:
				if vehicle != nil {
					return P.File, nil
				}
			case *resource.HTTPVehicle:
				if vehicle != nil {
					return P.HTTP, nil
				}
			}
		}
	}
	return 0, ErrRouteNativeGroupInspection
}

func routeInspectionNil(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		return v.IsNil()
	}
	return false
}

func routeInspectionFilters(value string) ([]*regexp2.Regexp, error) {
	if value == "" {
		return nil, nil
	}
	parts := strings.Split(value, "`")
	if len(parts) > 64 {
		return nil, ErrRouteNativeGroupInspection
	}
	filters := make([]*regexp2.Regexp, 0, len(parts))
	for _, part := range parts {
		filter, err := regexp2.Compile(part, regexp2.None)
		if err != nil {
			return nil, err
		}
		// Independent matchers avoid modifying native regexp runner caches or
		// timeout settings. A pathological filter cannot hang the control lane.
		filter.MatchTimeout = 25 * time.Millisecond
		filters = append(filters, filter)
	}
	return filters, nil
}

// inspectRouteGroup does not enter GetProxies or any native selection/health
// algorithm. Provider getters only inspect immutable published member lists;
// the enclosing native capture must additionally fence its actual Source.
func (gb *GroupBase) inspectRouteGroup(strategy, selectionMode, rawSelected string, disableUDP bool, algorithm routeGroupAlgorithm) (out C.RouteNativeGroupInspection, err error) {
	defer func() {
		if recover() != nil || err != nil {
			out, err = C.RouteNativeGroupInspection{}, ErrRouteNativeGroupInspection
		}
	}()
	if gb == nil || gb.Base == nil || !adapter.ValidRouteInspectionName(gb.Name()) || len(gb.providers) > C.MaxRouteNativeGroupProviders ||
		len(gb.providers) == 0 || routeInspectionNil(gb.emptyFallback) || rawSelected != "" && !adapter.ValidRouteInspectionName(rawSelected) ||
		len(gb.routeFilter) > 16384 || len(gb.routeExcludeFilter) > 16384 || len(gb.routeExcludeType) > 16384 ||
		len(algorithm.TestURL) > 16384 || len(algorithm.ExpectedStatus) > 4096 || len(gb.filterRegs) > 64 || len(gb.excludeFilterRegs) > 64 {
		return out, ErrRouteNativeGroupInspection
	}
	switch gb.Type() {
	case C.Selector:
		if strategy != "manual-select" || selectionMode != "selector" {
			return out, ErrRouteNativeGroupInspection
		}
	case C.URLTest, C.Fallback:
		if gb.Type() == C.URLTest && strategy != "url-test" || gb.Type() == C.Fallback && strategy != "fallback" ||
			selectionMode != "manual_override" && selectionMode != "native_auto" {
			return out, ErrRouteNativeGroupInspection
		}
	case C.LoadBalance:
		if strategy != "consistent-hashing" && strategy != "round-robin" && strategy != "sticky-sessions" || selectionMode != "native_auto" || rawSelected != "" {
			return out, ErrRouteNativeGroupInspection
		}
	default:
		return out, ErrRouteNativeGroupInspection
	}
	emptyIdentity, err := routeInspectionMemberIdentity(gb.emptyFallback)
	if err != nil {
		return out, ErrRouteNativeGroupInspection
	}
	switch emptyIdentity.kind {
	case C.Relay, C.Selector, C.URLTest, C.Fallback, C.LoadBalance:
		return out, ErrRouteNativeGroupInspection
	}
	members := make([][]C.Proxy, len(gb.providers))
	vehicles := make([]P.VehicleType, len(gb.providers))
	providers := make([]C.RouteNativeProviderInspection, len(gb.providers))
	total := 0
	// Unfiltered groups still validate every live member. They need only the
	// ordered projection, so avoid a per-member hash table and three copies
	// on every scoped choice and authority check.
	filtered := gb.routeFilter != "" || gb.routeExcludeFilter != "" || len(gb.excludeTypeArray) != 0
	var identities map[C.Proxy]routeMemberIdentity
	var effective []C.Proxy
	if filtered {
		identities = make(map[C.Proxy]routeMemberIdentity)
	}
	for i, pd := range gb.providers {
		vehicle, err := routeInspectionProviderVehicle(pd)
		if err != nil {
			return out, err
		}
		if !adapter.ValidRouteInspectionName(pd.Name()) || pd.Type() != P.Proxy {
			return out, ErrRouteNativeGroupInspection
		}
		tracked, ok := pd.(interface{ AuthorityTracked() bool })
		if !ok || !tracked.AuthorityTracked() {
			return out, ErrRouteNativeGroupInspection
		}
		vehicles[i] = vehicle
		version := pd.Version()
		published := pd.Proxies()
		if len(published) > C.MaxRouteNativeGroupMembers-total {
			return out, ErrRouteNativeGroupInspection
		}
		total += len(published)
		if filtered {
			members[i] = append([]C.Proxy(nil), published...)
		} else {
			start := len(effective)
			effective = append(effective, published...)
			members[i] = effective[start:]
		}
		for _, p := range members[i] {
			identity, err := routeInspectionMemberIdentity(p)
			if err != nil {
				return out, ErrRouteNativeGroupInspection
			}
			if filtered {
				identities[p] = identity
			}
		}
		if pd.Version() != version {
			return out, ErrRouteNativeGroupInspection
		}
		providers[i] = C.RouteNativeProviderInspection{Name: pd.Name(), Type: pd.Type().String(), Vehicle: vehicles[i].String(), Version: version, AuthorityTracked: true}
	}
	if filtered {
		filters, err := routeInspectionFilters(gb.routeFilter)
		if err != nil {
			return out, err
		}
		exclusions, err := routeInspectionFilters(gb.routeExcludeFilter)
		if err != nil {
			return out, err
		}
		pureFilters := &GroupBase{filterRegs: filters, excludeFilterRegs: exclusions, excludeTypeArray: gb.excludeTypeArray}
		effective, err = pureFilters.filteredRouteMembers(len(members), func(i int) P.VehicleType { return vehicles[i] }, func(i int) []C.Proxy { return members[i] }, true,
			func(p C.Proxy) (string, C.AdapterType, error) {
				identity, ok := identities[p]
				if !ok {
					return "", C.AdapterType(-1), ErrRouteNativeGroupInspection
				}
				return identity.name, identity.kind, nil
			})
		if err != nil || len(effective) > C.MaxRouteNativeGroupMembers {
			return out, ErrRouteNativeGroupInspection
		}

	}
	for i, pd := range gb.providers {
		if pd.Version() != providers[i].Version {
			return out, ErrRouteNativeGroupInspection
		}
	}
	out = C.RouteNativeGroupInspection{Name: gb.Name(), Kind: gb.Type(), Strategy: strategy, SelectionMode: selectionMode, RawSelected: rawSelected,
		DisableUDP: disableUDP, EffectiveMembers: effective, Providers: providers, EmptyFallback: gb.emptyFallback, EmptyFallbackUsed: len(effective) == 0}
	if out.EmptyFallbackUsed {
		out.EffectiveMembers = []C.Proxy{gb.emptyFallback}
	}
	// A select preference changes the baseline, not the approved membership.
	// Keep the configured default in the original digest format so existing
	// grants on the YAML baseline still match. RawSelected and the publication
	// token independently bind the live choice. A manual override of an
	// automatic group changes its algorithm and remains part of its digest.
	settingsSelection := rawSelected
	if out.Kind == C.Selector {
		settingsSelection = algorithm.DefaultSelected
	}
	// Preserve the original JSON bytes/hash without reflection or a second
	// provider projection. Fresh member/version/source checks above and in the
	// enclosing native custody remain unchanged. Larger settings grow locally.
	var scratch [1024]byte
	encoded := appendRouteGroupSettingsJSON(scratch[:0], gb, out, strategy, selectionMode, settingsSelection, disableUDP, algorithm, emptyIdentity)
	sum := sha256.Sum256(encoded)
	out.SemanticsSHA256 = "sha256:" + hex.EncodeToString(sum[:])
	return out, nil
}

func (s *Selector) RouteNativeGroupInspection() (C.RouteNativeGroupInspection, error) {
	if s == nil {
		return C.RouteNativeGroupInspection{}, ErrRouteNativeGroupInspection
	}
	return s.inspectRouteGroup("manual-select", "selector", s.selected.Load(), s.disableUDP,
		routeGroupAlgorithm{TestURL: s.testUrl, DefaultSelected: s.routeDefaultSelected})
}

func (u *URLTest) RouteNativeGroupInspection() (C.RouteNativeGroupInspection, error) {
	if u == nil {
		return C.RouteNativeGroupInspection{}, ErrRouteNativeGroupInspection
	}
	selected, mode := u.selected.Load(), "native_auto"
	if selected != "" {
		mode = "manual_override"
	}
	return u.inspectRouteGroup("url-test", mode, selected, u.disableUDP, routeGroupAlgorithm{TestURL: u.testUrl, ExpectedStatus: u.expectedStatus, Tolerance: u.tolerance})
}

func (f *Fallback) RouteNativeGroupInspection() (C.RouteNativeGroupInspection, error) {
	if f == nil {
		return C.RouteNativeGroupInspection{}, ErrRouteNativeGroupInspection
	}
	selected, mode := f.selected.Load(), "native_auto"
	if selected != "" {
		mode = "manual_override"
	}
	return f.inspectRouteGroup("fallback", mode, selected, f.disableUDP, routeGroupAlgorithm{TestURL: f.testUrl, ExpectedStatus: f.expectedStatus})
}

func (lb *LoadBalance) RouteNativeGroupInspection() (C.RouteNativeGroupInspection, error) {
	if lb == nil {
		return C.RouteNativeGroupInspection{}, ErrRouteNativeGroupInspection
	}
	return lb.inspectRouteGroup(lb.routeStrategy, "native_auto", "", lb.disableUDP, routeGroupAlgorithm{TestURL: lb.testUrl, ExpectedStatus: lb.expectedStatus})
}

var (
	_ C.RouteNativeGroupInspector = (*Selector)(nil)
	_ C.RouteNativeGroupInspector = (*URLTest)(nil)
	_ C.RouteNativeGroupInspector = (*Fallback)(nil)
	_ C.RouteNativeGroupInspector = (*LoadBalance)(nil)
)
