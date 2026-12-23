package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
)

type routeObservedTargetMatchContextKey struct{}

// Adapter settlement only; this does not prove TLS/HTTP, a completed business
// body, or a proxy's remotely resolved origin IP. The original private match
// retains actual UID/inbound/subrule facts. Public DTOs cannot mint this object.
type RouteObservedTCPAttemptFacts struct {
	ObservationReference, AttemptReference string
	StartedAtUnixMS, SettledAtUnixMS       int64
	DialOutcome                            string
	OriginalDestinationIP, DestinationIP   string
	DestinationIsFakeIP                    bool
	AdapterChain                           []string
	ReturnedConnection                     bool
	AdapterError                           bool
	// This is the actual target-address metadata entering/returning from the
	// adapter; a domain-proxy destination is not silently promoted to remote IP.
	DestinationAddressBasis string
}

type RouteObservedTCPAttempt struct {
	match            *RouteObservedTargetMatch
	root             C.Proxy
	adapter          C.ProxyAdapter
	node             C.RouteNativeNodeInspection
	anchor           routeNativeGroupAnchors
	group            *C.RouteNativeGroupInspection
	facts            RouteObservedTCPAttemptFacts
	started          time.Time
	settled          atomic.Bool
	traceMu          sync.Mutex
	traceUnavailable atomic.Bool
	trace            []routeObservedTCPNode
	edges            []routeScopedChainEdge
	scopedActor      *routeScopedProxy
	tracePrefix      int
	returnedConn     C.Conn
}

type routeObservedTCPNode struct {
	proxy   C.Proxy
	adapter C.ProxyAdapter
	node    C.RouteNativeNodeInspection
	anchor  routeNativeGroupAnchors
	group   *C.RouteNativeGroupInspection
}

type routeObservedTCPDepthKey struct{}

func (a *RouteObservedTCPAttempt) ObserveNativeRouteAdapter(ctx context.Context, metadata *C.Metadata, adapter C.ProxyAdapter) context.Context {
	if a == nil || a.settled.Load() || a.traceUnavailable.Load() || metadata == nil || a.match == nil ||
		!a.match.matchesOriginalOccurrence(metadata) || !a.traceMu.TryLock() {
		if a != nil {
			a.traceUnavailable.Store(true)
		}
		return ctx
	}
	defer a.traceMu.Unlock()
	if a.settled.Load() {
		a.traceUnavailable.Store(true)
		return ctx
	}
	depth, hasDepth := ctx.Value(routeObservedTCPDepthKey{}).(int)
	if !hasDepth {
		depth = a.tracePrefix
	}
	proxy, ok := adapter.(C.Proxy)
	if !ok || depth != len(a.trace) || depth >= MaxRouteScopedBranchNodes || !routeNativeConcrete(proxy, "github.com/metacubex/mihomo/adapter", "Proxy") ||
		depth == 0 && proxy != a.root || a.scopedActor != nil && (depth >= len(a.scopedActor.execution.baselineChain.branch) || proxy != a.scopedActor.execution.baselineChain.branch[depth]) {
		a.traceUnavailable.Store(true)
		return ctx
	}
	node, err := proxy.(C.RouteNativeNodeInspector).RouteNativeNodeInspection()
	actual := proxy.Adapter()
	retained := routeObservedTCPNode{proxy: proxy, adapter: actual, node: node, anchor: routeNativeGroupAnchor(actual)}
	if err != nil || node.RuntimeIdentity == "" || node.DialerProxy != "" {
		a.traceUnavailable.Store(true)
		return ctx
	}
	if retained.anchor.group != nil {
		if !scopedSmallGroup(proxy) {
			a.traceUnavailable.Store(true)
			return ctx
		}
		group, err := actual.(C.RouteNativeGroupInspector).RouteNativeGroupInspection()
		if err != nil {
			a.traceUnavailable.Store(true)
			return ctx
		}
		retained.group = &group
	} else if !node.Complete || node.Direction != "direct" && node.Direction != "proxy" {
		a.traceUnavailable.Store(true)
		return ctx
	}
	if depth > 0 {
		parent := a.trace[depth-1]
		reader, ok := parent.adapter.(interface {
			ReadNativeAutoChoice(context.Context) (C.Proxy, uint64, bool)
		})
		if parent.group == nil || !ok {
			a.traceUnavailable.Store(true)
			return ctx
		}
		child, generation, known := reader.ReadNativeAutoChoice(ctx)
		if !known || child != proxy || generation == 0 {
			a.traceUnavailable.Store(true)
			return ctx
		}
		a.edges = append(a.edges, routeScopedChainEdge{group: parent.proxy, original: proxy, child: proxy, generation: generation,
			objectIdentity: parent.node.RuntimeIdentity, childIdentity: node.RuntimeIdentity})
	}
	a.trace = append(a.trace, retained)
	return context.WithValue(ctx, routeObservedTCPDepthKey{}, depth+1)
}

func (a *RouteObservedTCPAttempt) NativeChainMetadata() RouteScopedNativeChainMetadata {
	if a == nil || !a.settled.Load() || a.traceUnavailable.Load() {
		return RouteScopedNativeChainMetadata{}
	}
	m := RouteScopedNativeChainMetadata{}
	for i := len(a.trace) - 1; i >= 0; i-- {
		m.AdapterChain = append(m.AdapterChain, a.trace[i].node.Name)
	}
	for _, edge := range a.edges {
		m.Generations = append(m.Generations, RouteScopedNativeChainGeneration{edge.objectIdentity, edge.childIdentity, edge.generation})
	}
	return m
}

// Traversed nodes/edges come from actual Proxy.DialContext invocations. A
// skipped Selector root is retained by its exact original scoped actor custody;
// returned display names are never mapped back into the global proxy catalog.
func (a *RouteObservedTCPAttempt) NativeChainCurrent() bool {
	if a == nil || !a.settled.Load() || a.traceUnavailable.Load() || len(a.trace) == 0 || a.trace[0].proxy != a.root ||
		a.trace[len(a.trace)-1].group != nil || len(a.edges) != len(a.trace)-1 || !a.NativeSourceCurrent() ||
		a.facts.ReturnedConnection && len(a.facts.AdapterChain) != len(a.trace) {
		return false
	}
	// The immutable receipt is leaf first. Compare the retained trace
	// directly without constructing public metadata or copying generations.
	for i, retained := range a.trace {
		if a.facts.ReturnedConnection && a.facts.AdapterChain[len(a.trace)-1-i] != retained.node.Name {
			return false
		}
		if retained.proxy.Adapter() != retained.adapter || routeNativeGroupAnchor(retained.adapter) != retained.anchor {
			return false
		}
		node, err := retained.proxy.(C.RouteNativeNodeInspector).RouteNativeNodeInspection()
		if err != nil || node != retained.node {
			return false
		}
		if retained.group != nil {
			if !scopedSmallGroup(retained.proxy) {
				return false
			}
			current, err := retained.adapter.(C.RouteNativeGroupInspector).ReinspectRouteNativeGroup(retained.group)
			if err != nil || !sameObservedGroupSource(current, *retained.group) {
				return false
			}
		}
	}
	for _, edge := range a.edges {
		reader, ok := edge.group.Adapter().(interface {
			ReadNativeAutoChoice(context.Context) (C.Proxy, uint64, bool)
		})
		if !ok {
			return false
		}
		child, generation, known := reader.ReadNativeAutoChoice(context.Background())
		if !known || child != edge.original || generation != edge.generation {
			return false
		}
	}
	return true
}

func sameObservedGroupSource(current, original C.RouteNativeGroupInspection) bool {
	if current.SemanticsSHA256 != original.SemanticsSHA256 || current.RawSelected != original.RawSelected ||
		len(current.EffectiveMembers) != len(original.EffectiveMembers) || len(current.Providers) != len(original.Providers) {
		return false
	}
	for i, member := range current.EffectiveMembers {
		if member != original.EffectiveMembers[i] {
			return false
		}
	}
	for i, provider := range current.Providers {
		if provider != original.Providers[i] {
			return false
		}
	}
	return true
}

var routeObservedTCPAttemptSequence atomic.Uint64

func (*RouteObservedTCPAttempt) MarshalJSON() ([]byte, error) { return nil, errRouteNativeBindingJSON }
func (*RouteObservedTCPAttempt) UnmarshalJSON([]byte) error   { return errRouteNativeBindingJSON }

func (m *RouteObservedTargetMatch) SettledTCPAttempt() *RouteObservedTCPAttempt {
	if m == nil {
		return nil
	}
	return m.settledTCP.Load()
}

func (a *RouteObservedTCPAttempt) Facts() RouteObservedTCPAttemptFacts {
	if a == nil || !a.settled.Load() {
		return RouteObservedTCPAttemptFacts{}
	}
	f := a.facts
	f.AdapterChain = append([]string(nil), f.AdapterChain...)
	return f
}

// A pure source read for eventual prepared/use custody. Expiry of the original
// 30s observation grants no new preparation but cannot erase an already real
// historical adapter return. This does not call Core or touch selection/cache.
func (a *RouteObservedTCPAttempt) NativeSourceCurrent() (current bool) {
	defer func() {
		if recover() != nil {
			current = false
		}
	}()
	if a == nil || !a.settled.Load() || a.match == nil || a.root == nil || a.root != a.match.root || a.root.Adapter() != a.adapter ||
		!a.match.nativeSourceCurrent() || a.facts.ObservationReference != a.match.reference ||
		a.scopedActor != nil && !observedScopedOriginalActorSource(a.match, a.scopedActor) {
		return false
	}
	node, err := a.root.(C.RouteNativeNodeInspector).RouteNativeNodeInspection()
	if err != nil || node != a.node || routeNativeGroupAnchor(a.adapter) != a.anchor {
		return false
	}
	if a.group != nil {
		if !scopedSmallGroup(a.root) {
			return false
		}
		current, err := a.adapter.(C.RouteNativeGroupInspector).ReinspectRouteNativeGroup(a.group)
		if err != nil || !sameObservedGroupSource(current, *a.group) {
			return false
		}
	}
	return true
}

func (a *RouteObservedTCPAttempt) NativeCurrent() bool {
	return a != nil && a.match.liveAttempt(a) && a.NativeSourceCurrent() && a.match.liveAttempt(a)
}

// SettledTCPChainCurrent joins the exact observation and terminal attempt,
// including the live 30s window. NativeChainCurrent already reads the actual
// root, rule and every edge. Re-reading them separately here would traverse
// the same native objects several times for a single authorization check.
func (m *RouteObservedTargetMatch) SettledTCPChainCurrent(a *RouteObservedTCPAttempt) bool {
	return m.liveAttempt(a) && a.NativeChainCurrent() && m.liveAttempt(a)
}

func (m *RouteObservedTargetMatch) liveAttempt(a *RouteObservedTCPAttempt) bool {
	return m != nil && a != nil && a.match == m && m.settledTCP.Load() == a && m.observationLive()
}

func (m *RouteObservedTargetMatch) observationLive() bool {
	if m == nil || m.retired.Load() {
		return false
	}
	now := time.Now()
	return now.UnixMilli() >= m.observed.UnixMilli() && now.Before(m.observed.Add(30*time.Second))
}

func (m *RouteObservedTargetMatch) NativeCurrent() bool {
	return m.observationLive() && m.nativeSourceCurrent()
}

func (m *RouteObservedTargetMatch) nativeSourceCurrent() bool {
	if m == nil || m.metadata == nil || m.rule == nil || m.root == nil || m.reference == "" || Mode() != Rule ||
		!ruleauthority.IsCurrent(m.resolution.AuthoritySource) || !configMux.TryRLock() {
		return false
	}
	actualRules := rules
	if sub, exists := subRules[m.metadata.SpecialRules]; exists {
		actualRules = sub
	}
	valid := int(m.resolution.RuleIndex) < len(actualRules) && actualRules[m.resolution.RuleIndex] == m.rule
	configMux.RUnlock()
	actual, bound := LookupRouteAuthorityBinding(m.resolution)
	return valid && bound && actual == m.binding && ruleauthority.IsCurrent(m.resolution.AuthoritySource)
}

func beginRouteObservedTCPAttempt(ctx context.Context, metadata *C.Metadata, root C.Proxy) *RouteObservedTCPAttempt {
	m, _ := ctx.Value(routeObservedTargetMatchContextKey{}).(*RouteObservedTargetMatch)
	if m == nil || metadata == nil || root == nil || !m.NativeCurrent() || metadata.NetWork != C.TCP ||
		metadata.RoutePlanHedged || metadata.RoutePlanSecondaryAdapter != "" || !m.matchesOriginalOccurrence(metadata) {
		return nil
	}
	var scopedActor *routeScopedProxy
	if metadata.RouteScopedExecution != nil {
		actor, ok := root.(*routeScopedProxy)
		if !ok || metadata.RouteScopedExecution != actor || !actor.current(ctx, metadata) || !observedScopedOriginalActorSource(m, actor) {
			return nil
		}
		scopedActor, root = actor, m.root
	}
	if root != m.root ||
		!routeNativeConcrete(root, "github.com/metacubex/mihomo/adapter", "Proxy") {
		return nil
	}
	node, err := root.(C.RouteNativeNodeInspector).RouteNativeNodeInspection()
	if err != nil || node.RuntimeIdentity == "" || !node.Complete && !scopedSmallGroup(root) {
		return nil
	}
	sequence := routeObservedTCPAttemptSequence.Add(1)
	if sequence == 0 {
		return nil
	}
	now := time.Now()
	a := &RouteObservedTCPAttempt{match: m, root: root, adapter: root.Adapter(), node: node, anchor: routeNativeGroupAnchor(root.Adapter()), started: now, scopedActor: scopedActor,
		facts: RouteObservedTCPAttemptFacts{ObservationReference: m.reference,
			AttemptReference: fmt.Sprintf("native-observed-tcp-v1:%s:%d", observedTargetMatchProcess, sequence), StartedAtUnixMS: now.UnixMilli()}}
	if a.anchor.group != nil {
		group, err := a.adapter.(C.RouteNativeGroupInspector).RouteNativeGroupInspection()
		if err != nil {
			return nil
		}
		a.group = &group
	}
	if scopedActor != nil && scopedActor.entry != root {
		// The authorized Selector actor retains its exact original first edge
		// while entering the child directly. This prefix is actor custody; every
		// remaining node below it must still be observed in the actual dial.
		a.trace = append(a.trace, routeObservedTCPNode{proxy: root, adapter: a.adapter, node: node, anchor: a.anchor, group: a.group})
		a.tracePrefix = 1
	}
	identity := metadata.RouteTargetIdentity()
	a.facts.OriginalDestinationIP, a.facts.DestinationIsFakeIP = identity.OriginalIP, identity.DestinationIsFakeIP
	if metadata.DstIP.IsValid() {
		a.facts.DestinationIP = metadata.DstIP.Unmap().String()
		a.facts.DestinationAddressBasis = "actual_adapter_target_metadata"
	}
	if metadata.Host == "" {
		a.facts.DestinationAddressBasis = "literal_adapter_target"
	}
	return a
}

func (a *RouteObservedTCPAttempt) settle(ctx context.Context, metadata *C.Metadata, conn C.Conn, err error) {
	if a == nil || a.settled.Load() || metadata == nil || a.match == nil || a.root == nil || !a.match.matchesOriginalOccurrence(metadata) {
		return
	}
	now := time.Now()
	if now.Before(a.started) || now.UnixMilli() < a.facts.StartedAtUnixMS {
		return
	}
	a.facts.SettledAtUnixMS, a.facts.ReturnedConnection, a.facts.AdapterError = now.UnixMilli(), conn != nil, err != nil
	a.returnedConn = conn
	a.facts.DialOutcome = "failed"
	if conn != nil {
		a.facts.DialOutcome = "returned_connection"
		a.facts.AdapterChain = append([]string(nil), conn.Chains()...)
	} else if errors.Is(err, context.Canceled) || ctx.Err() == context.Canceled {
		a.facts.DialOutcome = "cancelled"
	} else if errors.Is(err, context.DeadlineExceeded) || ctx.Err() == context.DeadlineExceeded {
		a.facts.DialOutcome = "deadline"
	}
	if metadata.DstIP.IsValid() {
		a.facts.DestinationIP = metadata.DstIP.Unmap().String()
	}
	if original, parseErr := netip.ParseAddr(a.facts.OriginalDestinationIP); parseErr == nil {
		a.facts.OriginalDestinationIP = original.Unmap().String()
	}
	// Seal traversal together with publication. A delayed adapter callback
	// cannot append into a published receipt; contention makes trace unknown
	// without waiting on or changing the business adapter result.
	if !a.traceMu.TryLock() {
		a.traceUnavailable.Store(true)
		a.settled.Store(true)
	} else {
		a.settled.Store(true)
		a.traceMu.Unlock()
	}
	// Publish once the immutable facts are complete; only this actual adapter
	// invocation can populate the original match's private atomic receipt slot.
	if a.NativeSourceCurrent() {
		a.match.completedTCP.Store(a)
	}
}

// Only handleTCPConn publishes the final original dial's settled frame. The
// exact original scoped actor may retain that frame; an alternative, completed
// intermediate retry or hedge never stands in for the original occurrence.
func finishRouteObservedTCPAttempt(m *RouteObservedTargetMatch, metadata *C.Metadata, winner C.Proxy, conn C.Conn, err error) {
	if m == nil || metadata == nil || metadata.RoutePlanHedged || !m.matchesOriginalOccurrence(metadata) {
		return
	}
	a := m.completedTCP.Load()
	if a == nil || !a.NativeSourceCurrent() || a.returnedConn != conn {
		return
	}
	if actor, scoped := winner.(*routeScopedProxy); scoped {
		if a.scopedActor != actor || metadata.RouteScopedExecution != actor || !observedScopedOriginalActorSource(m, actor) ||
			err != nil && (conn != nil || len(actor.fallbacks) != 0 || actor.trialCandidate != nil) || !a.NativeChainCurrent() {
			return
		}
	} else if winner != m.root || a.scopedActor != nil || metadata.RouteScopedExecution != nil {
		return
	}
	if m.settledTCP.CompareAndSwap(nil, a) {
		notifyRouteObservedTCPSettlement(m)
	}
}

type routeObservedTCPSettlementObserver struct {
	observe func(*RouteObservedTargetMatch)
}

var routeObservedTCPSettlementWake atomic.Pointer[routeObservedTCPSettlementObserver]

// A settled ordinary original attempt may wake the existing asynchronous
// control worker. This callback never prepares, probes or writes Core state.
func SetRouteObservedTCPSettlementObserver(observe func(*RouteObservedTargetMatch)) {
	if observe == nil {
		routeObservedTCPSettlementWake.Store(nil)
		return
	}
	routeObservedTCPSettlementWake.Store(&routeObservedTCPSettlementObserver{observe: observe})
}
func notifyRouteObservedTCPSettlement(m *RouteObservedTargetMatch) {
	defer func() { _ = recover() }()
	if observer := routeObservedTCPSettlementWake.Load(); observer != nil {
		observer.observe(m)
	}
}
