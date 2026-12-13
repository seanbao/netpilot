package tunnel

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
)

const (
	// Precharge each bounded pure group inspection at its maximum published
	// input size, not merely the filtered effective members. Depth 64 permits
	// at most 64 group inspections in one main-path plus fixed-dialer traversal.
	MaxRouteNativeBindingInspectionSlots = MaxRouteNativeDepth * (C.MaxRouteNativeGroupMembers + C.MaxRouteNativeGroupProviders)
	// Conservative cumulative reference/header copy-slot bound for the current
	// inspector's bounded member arrays, append growth and identity/filter maps.
	// This is a slot bound (not an 8 MiB byte/payload claim); regex/settings remain
	// independently bounded by the existing pure inspector and elapsed guard.
	MaxRouteNativeBindingInspectionCopySlots = MaxRouteNativeDepth * (64*C.MaxRouteNativeGroupMembers + 16*C.MaxRouteNativeGroupProviders)
)

// A branch binding is native candidate identity, not scope consent, admission,
// a replacement selector or permission to dial. Object IDs have meaning only
// within the capture receiving this request. No caller-supplied node facts are
// accepted. MemberPath excludes the root and includes the terminal leaf.
type RouteNativeBranchRequest struct {
	RootObjectID  string
	MemberPath    []string
	Network       C.NetWork
	AddressFamily string // any, ipv4 or ipv6; local implementation support only
}

// Facts contain no proxy references and make no network/reachability claim.
// A health-dependent group still requires a subsequent real native traversal
// guard; resolving this candidate does not predict what that group will dial.
type RouteNativeBranchFacts struct {
	Source                  ruleauthority.Source
	RootObjectID            string
	EntryObjectID           string
	LeafObjectID            string
	MemberPath              []string
	DependencyObjectIDs     []string
	Network                 C.NetWork
	AddressFamily           string
	Direction               string
	RequiresNativeTraversal bool
}

type RouteNativeExecutionBinding struct {
	capture *RouteNativeInspection
	request RouteNativeBranchRequest
	retired *atomic.Bool // Handle copies share permanent retirement state.
	// Set only by the trusted scoped factory, never by BindExecutionBranch.
	rootOverrideMember string
	scopedChain        *RouteScopedNativeChainCustody
}

// Resolved references are intentionally private and non-serializable. Only a
// trusted native consumer may access them. Entry preserves a nested group; it
// is not replaced by the leaf or by a same-name global proxy.
type RouteNativeResolvedBranch struct {
	facts        RouteNativeBranchFacts
	root, entry  C.Proxy
	leaf         C.Proxy
	branch       []C.Proxy
	dependencies []C.Proxy
}

var (
	ErrRouteNativeBranchUnsupported = errors.New("native branch cannot be faithfully bound")
	errRouteNativeBindingJSON       = errors.New("native branch references cannot be serialized")
)

func (*RouteNativeExecutionBinding) MarshalJSON() ([]byte, error) {
	return nil, errRouteNativeBindingJSON
}
func (*RouteNativeResolvedBranch) MarshalJSON() ([]byte, error) {
	return nil, errRouteNativeBindingJSON
}
func (r *RouteNativeResolvedBranch) RootProxy() C.Proxy  { return r.root }
func (r *RouteNativeResolvedBranch) EntryProxy() C.Proxy { return r.entry }
func (r *RouteNativeResolvedBranch) LeafProxy() C.Proxy  { return r.leaf }
func (r *RouteNativeResolvedBranch) BranchProxies() []C.Proxy {
	return append([]C.Proxy{}, r.branch...)
}
func (r *RouteNativeResolvedBranch) DependencyProxies() []C.Proxy {
	return append([]C.Proxy{}, r.dependencies...)
}
func (r *RouteNativeResolvedBranch) Facts() RouteNativeBranchFacts {
	facts := r.facts
	facts.MemberPath = append([]string{}, facts.MemberPath...)
	facts.DependencyObjectIDs = append([]string{}, facts.DependencyObjectIDs...)
	return facts
}

// GroupBase and its exported Base must remain the actual captured objects.
// Retain strong references, not addresses susceptible to allocation ABA. Only
// exact built-ins reach this reflection; no virtual getters are invoked.
type routeNativeGroupAnchors struct{ group, base any }

func routeNativeGroupAnchor(adapter C.ProxyAdapter) routeNativeGroupAnchors {
	if !routeNativeConcrete(adapter, "github.com/metacubex/mihomo/adapter/outboundgroup", "Selector", "URLTest", "Fallback", "LoadBalance") {
		return routeNativeGroupAnchors{}
	}
	group := reflect.ValueOf(adapter).Elem().FieldByName("GroupBase")
	if !group.IsValid() || group.Kind() != reflect.Pointer || group.IsNil() || !group.CanInterface() {
		return routeNativeGroupAnchors{}
	}
	base := group.Elem().FieldByName("Base")
	if !base.IsValid() || base.Kind() != reflect.Pointer || base.IsNil() || !base.CanInterface() {
		return routeNativeGroupAnchors{}
	}
	return routeNativeGroupAnchors{group.Interface(), base.Interface()}
}

func (c *RouteNativeInspection) BindExecutionBranch(ctx context.Context, request RouteNativeBranchRequest) (binding *RouteNativeExecutionBinding, err error) {
	defer func() {
		if recover() != nil {
			binding, err = nil, ErrRouteAuthorityUnknown
		}
	}()
	if !c.Current() {
		return nil, ErrRouteAuthorityChanged
	}
	if ctx == nil || request.Network != C.TCP && request.Network != C.UDP ||
		request.AddressFamily != "any" && request.AddressFamily != "ipv4" && request.AddressFamily != "ipv6" {
		return nil, ErrRouteNativeBranchUnsupported
	}
	if len(request.MemberPath) > MaxRouteNativeDepth {
		return nil, ErrRouteAuthorityCapacity
	}
	request.MemberPath = append([]string{}, request.MemberPath...)
	b := &RouteNativeExecutionBinding{capture: c, request: request, retired: &atomic.Bool{}}
	_, err = b.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// Current revalidates actual native references as well as the source fence.
// Any failed validation permanently retires this handle, never the capture.
func (b *RouteNativeExecutionBinding) Current() bool {
	_, err := b.Resolve(context.Background())
	return err == nil
}

func (b *RouteNativeExecutionBinding) Resolve(ctx context.Context) (resolved *RouteNativeResolvedBranch, err error) {
	return b.resolve(ctx, true)
}

// Scoped admission uses a non-consuming validation: cancellation/contention is
// not evidence that the retained native structure has changed. The public
// baseline handle preserves its original conservative retirement semantics.
func (b *RouteNativeExecutionBinding) resolve(ctx context.Context, retireOnError bool) (resolved *RouteNativeResolvedBranch, err error) {
	return b.resolveCustody(ctx, retireOnError, false)
}

// This private observation lane is reachable only from an already-established
// scoped flow. It does not renew a capture or make a branch executable: retained
// references, group/provider inputs and the original native source are still
// checked, but expiry of the read token alone cannot erase ongoing byte facts.
func (b *RouteNativeExecutionBinding) resolveEstablished(ctx context.Context) (*RouteNativeResolvedBranch, error) {
	return b.resolveCustody(ctx, false, true)
}

func (b *RouteNativeExecutionBinding) resolveCustody(ctx context.Context, retireOnError, established bool) (resolved *RouteNativeResolvedBranch, err error) {
	defer func() {
		if recover() != nil {
			resolved, err = nil, ErrRouteAuthorityUnknown
		}
		if err != nil && retireOnError && b != nil && b.retired != nil {
			b.retired.Store(true)
		}
	}()
	if b == nil || b.retired == nil || b.capture == nil ||
		!established && (b.retired.Load() || !b.capture.Current()) || established && !ruleauthority.IsCurrent(b.capture.source) {
		return nil, ErrRouteAuthorityChanged
	}
	if ctx == nil {
		return nil, ErrRouteAuthorityUnknown
	}
	v := routeNativeBranchValidator{capture: b.capture, ctx: ctx, deadline: time.Now().Add(MaxRouteNativeCaptureDuration), established: established,
		checked: make(map[string]bool), active: make(map[string]bool), family: b.request.AddressFamily,
		resolved: &RouteNativeResolvedBranch{facts: RouteNativeBranchFacts{Source: b.capture.source, RootObjectID: b.request.RootObjectID,
			Network: b.request.Network, AddressFamily: b.request.AddressFamily, Direction: "direct"}}}
	root := false
	for _, r := range b.capture.roots {
		if r.ObjectID == b.request.RootObjectID {
			root = true
			break
		}
	}
	if !root {
		return nil, ErrRouteNativeBranchUnsupported
	}
	path := append([]string{b.request.RootObjectID}, b.request.MemberPath...)
	for i, id := range path {
		row, proxy, err := v.node(id, i)
		if err != nil {
			return nil, err
		}
		if v.active[id] {
			return nil, ErrRouteNativeBranchUnsupported
		}
		v.active[id] = true
		v.resolved.branch = append(v.resolved.branch, proxy)
		if row.IsGroup {
			if i == len(path)-1 || b.request.Network == C.UDP && row.DisableUDP {
				return nil, ErrRouteNativeBranchUnsupported
			}
			if b.scopedChain != nil && (row.SelectionMode == "selector" || row.SelectionMode == "native_auto") {
				childIndex, err := v.index(path[i+1])
				if err != nil || i >= len(b.scopedChain.edges) || b.scopedChain.edges[i].group != proxy || b.scopedChain.edges[i].child != b.capture.retained[childIndex] {
					return nil, ErrRouteNativeBranchUnsupported
				}
			} else if i == 0 && b.rootOverrideMember == path[i+1] && row.Kind == C.Selector.String() && row.SelectionMode == "selector" {
				found := false
				for _, member := range row.EffectiveMembers {
					if member == path[i+1] {
						found = true
						break
					}
				}
				if !found {
					return nil, ErrRouteNativeBranchUnsupported
				}
			} else if err := v.member(row, path[i+1], false); err != nil {
				return nil, err
			}
		} else {
			if i != len(path)-1 {
				return nil, ErrRouteNativeBranchUnsupported
			}
			if err := v.leaf(row, b.request.Network); err != nil {
				return nil, err
			}
			if row.DialerObjectID != "" {
				network, err := routeNativeDialerNetwork(row, b.request.Network, b.request.Network == C.UDP)
				if err != nil {
					return nil, err
				}
				if err := v.dialer(row.DialerObjectID, i+1, network); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := v.check(); err != nil {
		return nil, err
	}
	if !established && b.retired.Load() {
		return nil, ErrRouteAuthorityChanged
	}
	r := v.resolved
	r.root, r.entry, r.leaf = r.branch[0], r.branch[0], r.branch[len(r.branch)-1]
	r.facts.EntryObjectID, r.facts.LeafObjectID = path[0], path[len(path)-1]
	if len(path) > 1 {
		r.entry, r.facts.EntryObjectID = r.branch[1], path[1]
	}
	r.facts.MemberPath = append([]string{}, b.request.MemberPath...)
	return r, nil
}

type routeNativeBranchValidator struct {
	capture     *RouteNativeInspection
	ctx         context.Context
	deadline    time.Time
	checked     map[string]bool
	active      map[string]bool
	work        int
	edges       int
	family      string
	resolved    *RouteNativeResolvedBranch
	established bool // Private byte-observation custody; never a dial admission.
}

func (v *routeNativeBranchValidator) chargeGroupInspection() error {
	const slots = C.MaxRouteNativeGroupMembers + C.MaxRouteNativeGroupProviders
	if v.work < 0 || v.work > MaxRouteNativeBindingInspectionSlots-slots {
		return ErrRouteAuthorityCapacity
	}
	v.work += slots
	return nil
}

func (v *routeNativeBranchValidator) check() error {
	if err := v.ctx.Err(); err != nil {
		return err
	}
	if !v.established && !v.capture.Current() || v.established && !ruleauthority.IsCurrent(v.capture.source) {
		return ErrRouteAuthorityChanged
	}
	if !time.Now().Before(v.deadline) {
		return ErrRouteAuthorityCapacity
	}
	return nil
}

func (v *routeNativeBranchValidator) index(id string) (int, error) {
	// Node IDs are n followed by one to five canonical decimal digits.
	// This check runs once per member on each live authority validation.
	if len(id) < 2 || len(id) > 6 || id[0] != 'n' || len(id) > 2 && id[1] == '0' {
		return 0, ErrRouteNativeBranchUnsupported
	}
	i := 0
	for j := 1; j < len(id); j++ {
		digit := id[j] - '0'
		if digit > 9 {
			return 0, ErrRouteNativeBranchUnsupported
		}
		i = i*10 + int(digit)
	}
	if i >= len(v.capture.objects) || i >= len(v.capture.retained) || v.capture.objects[i].ObjectID != id {
		return 0, ErrRouteNativeBranchUnsupported
	}
	return i, nil
}

func (v *routeNativeBranchValidator) node(id string, depth int) (RouteNativeObject, C.Proxy, error) {
	if err := v.check(); err != nil {
		return RouteNativeObject{}, nil, err
	}
	if depth > MaxRouteNativeDepth || len(v.checked) >= MaxRouteNativeObjects {
		return RouteNativeObject{}, nil, ErrRouteAuthorityCapacity
	}
	i, err := v.index(id)
	if err != nil {
		return RouteNativeObject{}, nil, err
	}
	row, p := v.capture.objects[i], v.capture.retained[i]
	if !row.Complete || !routeNativeConcrete(p, "github.com/metacubex/mihomo/adapter", "Proxy") {
		return row, nil, ErrRouteNativeBranchUnsupported
	}
	if v.checked[id] {
		return row, p, nil
	}
	n, err := p.(C.RouteNativeNodeInspector).RouteNativeNodeInspection()
	if err != nil || n.Name != row.Name || n.Kind.String() != row.Kind || n.RuntimeIdentity != row.RuntimeIdentity {
		return row, nil, ErrRouteAuthorityChanged
	}
	if !row.IsGroup {
		if !n.Complete || n.ConfigurationSHA256 != row.ConfigurationSHA256 || n.Direction != row.Direction || n.TCP != row.TCP ||
			n.UDP != row.UDP || n.AddressFamily != row.AddressFamily || n.DialerProxy != row.DialerProxy ||
			n.DialerNetwork != row.dialerNetwork || n.ProviderName != row.ProviderName {
			return row, nil, ErrRouteAuthorityChanged
		}
	} else {
		actual := p.Adapter() // Exact wrapper getter, not arbitrary C.Proxy code.
		anchor := routeNativeGroupAnchor(actual)
		if i >= len(v.capture.groupBases) || anchor.group == nil || anchor != v.capture.groupBases[i] {
			return row, nil, ErrRouteAuthorityChanged
		}
		// Charge maximum published inputs before the bounded inspector allocates.
		// Neither effective filtering nor memo reuse hides its input/copy cost.
		if err := v.chargeGroupInspection(); err != nil {
			return row, nil, err
		}
		g, err := actual.(C.RouteNativeGroupInspector).RouteNativeGroupInspection()
		if err != nil || g.Name != row.Name || g.Kind.String() != row.Kind || g.SemanticsSHA256 != row.SettingsSHA256 ||
			g.Strategy != row.Strategy || g.SelectionMode != row.SelectionMode || g.RawSelected != row.RawSelected || g.DisableUDP != row.DisableUDP ||
			g.EmptyFallbackUsed != row.EmptyFallbackUsed || len(g.EffectiveMembers) != len(row.EffectiveMembers) || len(g.Providers) != len(row.Providers) {
			return row, nil, ErrRouteAuthorityChanged
		}
		for j, member := range g.EffectiveMembers {
			index, err := v.index(row.EffectiveMembers[j])
			if err != nil || member != v.capture.retained[index] {
				return row, nil, ErrRouteAuthorityChanged
			}
		}
		fallback, err := v.index(row.EmptyFallbackID)
		if err != nil || g.EmptyFallback != v.capture.retained[fallback] {
			return row, nil, ErrRouteAuthorityChanged
		}
		for j, provider := range g.Providers {
			if RouteNativeProvider(provider) != row.Providers[j] || !provider.AuthorityTracked {
				return row, nil, ErrRouteAuthorityChanged
			}
		}
	}
	v.checked[id] = true
	if err := v.check(); err != nil {
		return row, nil, err
	}
	return row, p, nil
}

func (v *routeNativeBranchValidator) selected(row RouteNativeObject) (string, error) {
	if len(row.EffectiveMembers) == 0 {
		return "", ErrRouteNativeBranchUnsupported
	}
	for _, id := range row.EffectiveMembers {
		i, err := v.index(id)
		if err != nil {
			return "", err
		}
		if v.capture.objects[i].Name == row.RawSelected {
			return id, nil // The native selector's first matching ordered edge.
		}
	}
	return row.EffectiveMembers[0], nil // Native unresolved-selection fallback.
}

func (v *routeNativeBranchValidator) member(row RouteNativeObject, next string, dialer bool) error {
	v.edges++
	if v.edges > MaxRouteNativeEdges {
		return ErrRouteAuthorityCapacity
	}
	found := false
	for _, id := range row.EffectiveMembers {
		if id == next {
			found = true
			break
		}
	}
	if !found {
		return ErrRouteNativeBranchUnsupported
	}
	switch row.SelectionMode {
	case "selector", "manual_override":
		selected, err := v.selected(row)
		if err != nil || next != selected || dialer && row.SelectionMode != "selector" {
			return ErrRouteNativeBranchUnsupported
		}
		if row.SelectionMode == "manual_override" {
			v.resolved.facts.RequiresNativeTraversal = true
		}
	case "native_auto":
		if dialer {
			return ErrRouteNativeBranchUnsupported
		}
		v.resolved.facts.RequiresNativeTraversal = true
	default:
		return ErrRouteNativeBranchUnsupported
	}
	return v.check()
}

func (v *routeNativeBranchValidator) leaf(row RouteNativeObject, network C.NetWork) error {
	if row.IsGroup || (network == C.TCP || network == C.ALLNet) && !row.TCP || (network == C.UDP || network == C.ALLNet) && !row.UDP ||
		row.Direction != "direct" && row.Direction != "proxy" {
		return ErrRouteNativeBranchUnsupported
	}
	if v.family == "any" && row.AddressFamily != "any" || v.family == "ipv4" && row.AddressFamily == "ipv6_only" ||
		v.family == "ipv6" && row.AddressFamily == "ipv4_only" {
		return ErrRouteNativeBranchUnsupported
	}
	if row.Direction == "proxy" {
		v.resolved.facts.Direction = "proxy"
	}
	if (row.DialerProxy == "") != (row.DialerObjectID == "") {
		return ErrRouteNativeBranchUnsupported
	}
	return nil
}

// Validate the transport to the proxy separately from the proxied traffic.
// UDP bindings can use the parser's immutable descriptor for options that
// change that transport. Preserve the existing TCP binding support boundary.
func routeNativeDialerNetwork(row RouteNativeObject, target C.NetWork, udpBranch bool) (C.NetWork, error) {
	switch row.Kind {
	case C.Socks5.String():
		if target == C.TCP {
			return C.TCP, nil
		}
		if target == C.UDP || target == C.ALLNet {
			return C.ALLNet, nil // TCP association plus UDP packet dialer.
		}
	case C.Http.String():
		if target == C.TCP {
			return C.TCP, nil
		}
	}
	if udpBranch {
		switch row.Kind {
		case C.Tuic.String(), C.WireGuard.String():
			return C.UDP, nil
		case C.Trojan.String():
			return C.TCP, nil
		case C.Hysteria2.String(), C.Vless.String():
			switch row.dialerNetwork {
			case "tcp":
				return C.TCP, nil
			case "udp":
				return C.UDP, nil
			case "all":
				return C.ALLNet, nil
			}
		}
	}
	return C.InvalidNet, ErrRouteNativeBranchUnsupported
}

func (v *routeNativeBranchValidator) dialer(id string, depth int, network C.NetWork) error {
	if v.active[id] {
		return ErrRouteNativeBranchUnsupported
	}
	row, p, err := v.node(id, depth)
	if err != nil {
		return err
	}
	v.active[id] = true
	defer delete(v.active, id)
	v.resolved.dependencies = append(v.resolved.dependencies, p)
	v.resolved.facts.DependencyObjectIDs = append(v.resolved.facts.DependencyObjectIDs, id)
	if row.IsGroup {
		// Auto/manual-override dialers cannot be faithfully resolved without
		// modifying or entering their actual health-dependent traversal.
		if row.SelectionMode != "selector" || (network == C.UDP || network == C.ALLNet) && row.DisableUDP {
			return ErrRouteNativeBranchUnsupported
		}
		next, err := v.selected(row)
		if err != nil {
			return err
		}
		if err := v.member(row, next, true); err != nil {
			return err
		}
		return v.dialer(next, depth+1, network)
	}
	if err := v.leaf(row, network); err != nil {
		return err
	}
	if row.DialerObjectID != "" {
		required, err := routeNativeDialerNetwork(row, network, v.resolved.facts.Network == C.UDP)
		if err != nil {
			return err
		}
		return v.dialer(row.DialerObjectID, depth+1, required)
	}
	return v.check()
}
