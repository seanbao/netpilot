package tunnel

import (
	"context"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
)

type RouteScopedNativeChainGeneration struct {
	ObjectIdentity, ChildIdentity string
	Generation                    uint64
}

type RouteScopedNativeChainMetadata struct {
	AdapterChain []string
	Generations  []RouteScopedNativeChainGeneration
}

type RouteScopedCandidateFact struct {
	AutomaticGroupVersion string
	CandidateWindow       uint16
	Identity, Direction   string
	Original              bool
	SemanticSHA256        string
}

// A companion observation handle confers no dial permission. It is attached
// to an already admitted synchronous selection and kept by the real actor.
type RouteScopedObservationCustody interface{ NativeCurrent() bool }

func (s *RouteScopedSelection) BindObservationCustody(c RouteScopedObservationCustody) bool {
	return s.BindObservationCustodyWithContext(nil, c)
}

func (s *RouteScopedSelection) BindObservationCustodyWithContext(ctx context.Context, c RouteScopedObservationCustody) bool {
	if s == nil || s.actor == nil || s.occurrence == nil || !s.occurrence.active.Load() || s.consumed.Load() ||
		s.actor.observationCustody != nil || c == nil {
		return false
	}
	current := false
	if scopedBoundedSourceCheck(ctx) {
		if owner, ok := c.(interface {
			NativeCurrentWithContextFor(context.Context, interface{ NativeCurrent() bool }) bool
		}); ok {
			current = ctx.Err() == nil && owner.NativeCurrentWithContextFor(ctx, c) && ctx.Err() == nil
		} else {
			current = c.NativeCurrent()
		}
	} else {
		current = c.NativeCurrent()
	}
	if !current {
		return false
	}
	s.actor.observationCustody = c
	return true
}

func (s *RouteScopedSelection) ObservationCustody() RouteScopedObservationCustody {
	if s == nil || s.actor == nil {
		return nil
	}
	return s.actor.observationCustody
}

func BindRouteScopedCandidateSet(ctx context.Context, selections []*RouteScopedSelection) bool {
	return BindRouteScopedCandidateWindow(ctx, selections, 0)
}

// The window labels this bounded set of already qualified branches in outcome
// receipts. It supplies no new membership or allocation authority.
func BindRouteScopedCandidateWindow(ctx context.Context, selections []*RouteScopedSelection, window uint16) bool {
	if ctx == nil || ctx.Err() != nil || len(selections) == 0 || len(selections) > 8 {
		return false
	}
	first := selections[0]
	if first == nil || first.occurrence == nil || !first.occurrence.active.Load() {
		return false
	}
	facts := make([]RouteScopedCandidateFact, 0, len(selections))
	for _, s := range selections {
		if s == nil || s.actor == nil || s.occurrence != first.occurrence || s.consumed.Load() || !s.actor.allocationCurrent(ctx, s.occurrence.metadata) {
			return false
		}
		facts = append(facts, RouteScopedCandidateFact{AutomaticGroupVersion: s.AutomaticGroupVersion(), CandidateWindow: window, Identity: s.CandidateIdentity(), Direction: s.Direction(), Original: s.Original(), SemanticSHA256: s.CandidateSemanticSHA256()})
	}
	for _, s := range selections {
		s.actor.candidateFacts = append([]RouteScopedCandidateFact(nil), facts...)
	}
	return true
}

type routeScopedChainEdge struct {
	originalIdentity       string
	automatic              bool
	group, original, child C.Proxy
	generation             uint64
	objectIdentity         string
	childIdentity          string
}

// This custody is minted only from retained native objects and an actual
// cached selection. A name, object ordinal, or serialized receipt cannot make
// it executable. The generation retains transitions even if A returns after B.
type RouteScopedNativeChainCustody struct {
	fixedChoices bool
	capture      *RouteNativeInspection
	branch       []C.Proxy
	edges        []routeScopedChainEdge
	binding      *RouteNativeExecutionBinding
	retired      atomic.Bool
}

func (*RouteScopedNativeChainCustody) MarshalJSON() ([]byte, error) {
	return nil, errRouteNativeBindingJSON
}

func (c *RouteScopedNativeChainCustody) Metadata() RouteScopedNativeChainMetadata {
	if c == nil {
		return RouteScopedNativeChainMetadata{}
	}
	m := RouteScopedNativeChainMetadata{}
	if n := len(c.branch); n != 0 {
		m.AdapterChain = make([]string, n)
		for i := n - 1; i >= 0; i-- {
			m.AdapterChain[n-1-i] = c.branch[i].Name()
		}
	}
	if n := len(c.edges); n != 0 {
		m.Generations = make([]RouteScopedNativeChainGeneration, n)
		for i, edge := range c.edges {
			m.Generations[i] = RouteScopedNativeChainGeneration{edge.objectIdentity, edge.childIdentity, edge.generation}
		}
	}
	return m
}

// Pure native-only try-read: Core calls this while holding its store lock.
// In particular this never invokes a permit, refreshes a choice or writes any
// clock/generation/retirement state. Unknown is simply unavailable.
func (c *RouteScopedNativeChainCustody) NativeCurrent() bool {
	return c.NativeCurrentContext(context.Background())
}

// NativeCurrentContext is the same non-refreshing native-only try-read, with
// the caller's existing bounded observation context. It creates no authority
// and never retries or renews an expired source.
func (c *RouteScopedNativeChainCustody) NativeCurrentContext(ctx context.Context) bool {
	return c.validateNativeCurrent(ctx) == nil
}

func (c *RouteScopedNativeChainCustody) validateNativeCurrent(ctx context.Context) error {
	if c == nil || c.binding == nil || ctx == nil || ctx.Err() != nil {
		return ErrRouteAuthorityUnknown
	}
	if !scopedSmallBinding(c.binding) {
		return ErrRouteNativeBranchUnsupported
	}
	if err := c.binding.validateBranch(ctx, validateObservation, nil, c); err != nil {
		return err
	}
	if current, changed := c.checkAutomaticChoices(ctx, false); !current {
		if changed {
			return ErrRouteAuthorityChanged
		}
		return ErrRouteAuthorityUnknown
	}
	return nil
}

// A sealed transition remains an actual historical native fact after a later
// selection. Validate original source and monotonic real object generations;
// do not ask the changed original allocation to become Current again.
func (c *RouteScopedNativeChainCustody) TransitionFrom(old *RouteScopedNativeChainCustody) bool {
	if c == nil || old == nil || c.capture == nil || old.capture == nil || old.capture.source != c.capture.source || !ruleauthority.IsCurrent(c.capture.source) {
		return false
	}
	// Validate configuration/provider/strong-reference source custody only.
	// These established resolvers do not check or revive old choice validity.
	for _, chain := range []*RouteScopedNativeChainCustody{old, c} {
		if chain.binding == nil || !scopedSmallBinding(chain.binding) {
			return false
		}
		if err := chain.binding.validate(context.Background(), validateObservation, nil); err != nil {
			return false
		}
	}
	advanced := false
	for _, previous := range old.edges {
		for _, observed := range c.edges {
			if observed.group != previous.group {
				continue
			}
			if observed.generation < previous.generation || observed.generation == previous.generation && observed.child != previous.child {
				return false
			}
			reader, ok := observed.group.Adapter().(interface {
				ReadNativeAutoChoice(context.Context) (C.Proxy, uint64, bool)
			})
			if !ok {
				return false
			}
			_, generation, known := reader.ReadNativeAutoChoice(context.Background())
			if !known || generation < observed.generation {
				return false
			}
			advanced = advanced || observed.generation > previous.generation
		}
	}
	return advanced
}

// Selector defaults and generations are checked against the live member
// list by validateBranch. Automatic groups additionally require their real
// cached health choice; only an allocation may ask them to refresh.
func (c *RouteScopedNativeChainCustody) checkAutomaticChoices(ctx context.Context, refresh bool) (current, changed bool) {
	if c == nil || c.capture == nil || c.retired.Load() || ctx == nil || ctx.Err() != nil {
		return false, false
	}
	if !ruleauthority.IsCurrent(c.capture.source) {
		return false, true
	}
	for _, edge := range c.edges {
		if !edge.automatic {
			continue
		}
		reader, ok := edge.group.Adapter().(interface {
			ReadNativeAutoChoice(context.Context) (C.Proxy, uint64, bool)
			TryNativeAutoChoice(context.Context) (C.Proxy, uint64, error)
		})
		if !ok {
			return false, true
		}
		var child C.Proxy
		var generation uint64
		if refresh {
			var err error
			child, generation, err = reader.TryNativeAutoChoice(ctx)
			if err != nil {
				return false, false
			}
		} else {
			var known bool
			child, generation, known = reader.ReadNativeAutoChoice(ctx)
			if !known {
				return false, false
			}
		}
		if child != edge.original || generation != edge.generation || generation == 0 {
			return false, true
		}
	}
	return ctx.Err() == nil && !c.retired.Load() && ruleauthority.IsCurrent(c.capture.source), false
}

func scopedNativeChainPath(ctx context.Context, c *RouteNativeInspection, root, first string) ([]string, *RouteScopedNativeChainCustody, error) {
	v := routeNativeBranchValidator{capture: c}
	path, seen := []string{}, map[string]bool{}
	chain := &RouteScopedNativeChainCustody{capture: c, fixedChoices: true}
	id := root
	for depth := 0; depth < MaxRouteScopedBranchNodes; depth++ {
		index, err := v.index(id)
		if err != nil || seen[id] || ctx == nil || ctx.Err() != nil {
			return nil, nil, ErrRouteNativeBranchUnsupported
		}
		seen[id] = true
		row, proxy := c.objects[index], c.retained[index]
		if !row.Complete || row.DialerObjectID != "" || row.DialerProxy != "" {
			return nil, nil, ErrRouteNativeBranchUnsupported
		}
		if row.IsGroup && (row.Kind != C.Selector.String() || row.SelectionMode != "selector") {
			chain.fixedChoices = false
		}
		chain.branch = append(chain.branch, proxy)
		if !row.IsGroup {
			return path, chain, nil
		}
		if !scopedSmallGroup(proxy) {
			return nil, nil, ErrRouteNativeBranchUnsupported
		}
		reader, ok := proxy.Adapter().(interface {
			TryNativeAutoChoice(context.Context) (C.Proxy, uint64, error)
		})
		if !ok {
			return nil, nil, ErrRouteNativeBranchUnsupported
		}
		original, generation, err := reader.TryNativeAutoChoice(ctx)
		if err != nil || original == nil || generation == 0 {
			return nil, nil, ErrRouteAuthorityUnknown
		}
		// Resolve the actual child and the optional root override together.
		// An ID elsewhere in the capture is not proof of group membership.
		originalIndex, childIndex := -1, -1
		override := depth == 0 && first != ""
		for _, memberID := range row.EffectiveMembers {
			memberIndex, err := v.index(memberID)
			if err != nil {
				return nil, nil, err
			}
			if originalIndex < 0 && c.retained[memberIndex] == original {
				originalIndex = memberIndex
				if !override {
					childIndex = memberIndex
				}
			}
			if override && memberID == first {
				childIndex = memberIndex
			}
			if originalIndex >= 0 && childIndex >= 0 {
				break
			}
		}
		if originalIndex < 0 {
			return nil, nil, ErrRouteAuthorityChanged
		}
		if childIndex < 0 {
			return nil, nil, ErrRouteNativeBranchUnsupported
		}
		originalIdentity := c.objects[originalIndex].RuntimeIdentity
		next := c.objects[childIndex].ObjectID
		chain.edges = append(chain.edges, routeScopedChainEdge{originalIdentity: originalIdentity, automatic: row.Kind == C.URLTest.String() || row.Kind == C.Fallback.String(), group: proxy, original: original, child: c.retained[childIndex], generation: generation,
			objectIdentity: row.RuntimeIdentity, childIdentity: c.objects[childIndex].RuntimeIdentity})
		path = append(path, next)
		id = next
	}
	return nil, nil, ErrRouteAuthorityCapacity
}

func (s *RouteScopedSelection) NativeChain() *RouteScopedNativeChainCustody {
	if s == nil || s.actor == nil || s.actor.execution == nil {
		return nil
	}
	return s.actor.execution.chain
}

// Automatic choices can change the immediate candidate UUID or the nested
// branch semantics. Their real monotonic generations distinguish A -> B -> A.
func (s *RouteScopedSelection) AutomaticGroupVersion() string {
	chain := s.NativeChain()
	if chain == nil {
		return ""
	}
	var versions []string
	for _, edge := range chain.edges {
		if edge.automatic {
			versions = append(versions, edge.objectIdentity+"/"+strconv.FormatUint(edge.generation, 10)+"/"+edge.originalIdentity)
		}
	}
	return strings.Join(versions, ",")
}

// Read the current choices along the captured branch template without
// refreshing selection, touching providers or acquiring allocation authority.
// Unknown cannot match a stamp produced by a qualified native selection.
func (e *RouteScopedExecution) ReadAutomaticGroupVersion(ctx context.Context) string {
	if e == nil || e.capture == nil || !e.capture.hasAutomaticGroups || !e.candidateRootIsGroup {
		return ""
	}
	var versions []string
	node := e.candidateRoot
	for depth := 0; depth < MaxRouteScopedBranchNodes && node != nil; depth++ {
		object, ok := scopedAutomaticGroupNode(node)
		if !ok {
			return "unknown"
		}
		if object.Kind != C.Selector && object.Kind != C.URLTest && object.Kind != C.Fallback {
			return strings.Join(versions, ",")
		}
		reader, ok := node.Adapter().(interface {
			ReadNativeAutoChoice(context.Context) (C.Proxy, uint64, bool)
		})
		if !ok {
			return "unknown"
		}
		pinned := depth == 0 && e.candidate.rootOverrideMember != ""
		if object.Kind == C.Selector && pinned {
			node = e.chain.edges[0].child
			continue
		}
		child, generation, known := reader.ReadNativeAutoChoice(ctx)
		if !known || generation == 0 {
			return "unknown"
		}
		if object.Kind != C.Selector {
			// A cached Fallback health read may already return its next child
			// before a fresh occurrence records the next monotonic generation.
			selected, known := scopedAutomaticGroupNode(child)
			if !known {
				return "unknown"
			}
			versions = append(versions, object.RuntimeIdentity+"/"+strconv.FormatUint(generation, 10)+"/"+selected.RuntimeIdentity)
		}
		if pinned {
			child = e.chain.edges[0].child
		}
		node = child
	}
	return "unknown"
}

func scopedAutomaticGroupNode(node C.Proxy) (C.RouteNativeNodeInspection, bool) {
	if !routeNativeConcrete(node, "github.com/metacubex/mihomo/adapter", "Proxy") {
		return C.RouteNativeNodeInspection{}, false
	}
	inspector, ok := node.(C.RouteNativeNodeInspector)
	if !ok {
		return C.RouteNativeNodeInspection{}, false
	}
	object, err := inspector.RouteNativeNodeInspection()
	return object, err == nil && object.RuntimeIdentity != ""
}

func (s *RouteScopedSelection) CandidateIdentity() string {
	if s == nil || s.actor == nil {
		return ""
	}
	return s.actor.execution.candidateIdentity
}

func (s *RouteScopedSelection) CandidateSemanticSHA256() string {
	if s == nil || s.actor == nil || s.actor.execution == nil {
		return ""
	}
	return s.actor.execution.candidateSemanticSHA256
}

func (s *RouteScopedSelection) Direction() string {
	if s == nil || s.actor == nil {
		return ""
	}
	return s.actor.execution.direction
}

func (s *RouteScopedSelection) Original() bool {
	return s != nil && s.actor != nil && s.actor.execution.original
}

func (e *RouteScopedExecution) Direction() string         { return e.direction }
func (e *RouteScopedExecution) CandidateIdentity() string { return e.candidateIdentity }

func (e *RouteScopedExecution) CandidateSemanticSHA256() string {
	if e == nil {
		return ""
	}
	return e.candidateSemanticSHA256
}
func (e *RouteScopedExecution) Original() bool { return e.original }

func (e *RouteScopedExecution) LeafIdentity() string {
	if e == nil || e.chain == nil || len(e.chain.branch) == 0 {
		return ""
	}
	leaf := e.chain.branch[len(e.chain.branch)-1]
	for i, retained := range e.capture.retained {
		if retained == leaf {
			return e.capture.objects[i].RuntimeIdentity
		}
	}
	return ""
}

// StableSpeedPriorExit identifies a particular retained leaf branch. Automatic
// selection, balancing and implicit dialer hops cannot identify a stable exit.
func (c *RouteScopedNativeChainCustody) StableSpeedPriorExit() bool {
	return c != nil && c.fixedChoices
}
