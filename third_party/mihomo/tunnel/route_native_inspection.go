package tunnel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"reflect"
	"sort"
	"strconv"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
)

const (
	RouteNativeInspectionSchemaVersion = 1
	MaxRouteNativeObjects              = 8192
	MaxRouteNativeEdges                = 32768
	MaxRouteNativeDepth                = 64
	MaxRouteNativeCaptureDuration      = 2 * time.Second
)

// Object IDs are capture-local references, not names or dial capabilities.
// EffectiveMembers keeps native order, including nested manual selectors.
// Neither native health nor the currently fastest node is sampled here.
type RouteNativeObject struct {
	ObjectID            string                `json:"object_id"`
	Name                string                `json:"name"`
	Kind                string                `json:"kind"`
	RuntimeIdentity     string                `json:"runtime_identity"`
	Complete            bool                  `json:"complete"`
	SemanticSHA256      string                `json:"semantic_sha256"`
	ConfigurationSHA256 string                `json:"configuration_sha256"`
	Direction           string                `json:"direction"`
	TCP                 bool                  `json:"tcp"`
	UDP                 bool                  `json:"udp"`
	AddressFamily       string                `json:"address_family"`
	DialerProxy         string                `json:"dialer_proxy"`
	DialerObjectID      string                `json:"dialer_object_id"`
	ProviderName        string                `json:"provider_name"`
	IsGroup             bool                  `json:"is_group"`
	Strategy            string                `json:"strategy"`
	SelectionMode       string                `json:"selection_mode"`
	RawSelected         string                `json:"raw_selected"`
	DisableUDP          bool                  `json:"disable_udp"`
	SettingsSHA256      string                `json:"settings_sha256"`
	MemberSetSHA256     string                `json:"member_set_sha256"`
	EffectiveMembers    []string              `json:"effective_members"`
	Providers           []RouteNativeProvider `json:"providers"`
	EmptyFallbackID     string                `json:"empty_fallback_id"`
	EmptyFallbackUsed   bool                  `json:"empty_fallback_used"`
	dialerNetwork       string
	// Private to the native capture. Permission equality cannot by itself
	// make passive measurements portable across different selector defaults.
	selectionSHA256 string
}

func (row *RouteNativeObject) evidenceSemantic() string {
	if row.selectionSHA256 != "" {
		return row.selectionSHA256
	}
	return row.SemanticSHA256
}

type RouteNativeProvider struct {
	Name             string `json:"name"`
	Type             string `json:"type"`
	Vehicle          string `json:"vehicle"`
	Version          uint32 `json:"version"`
	AuthorityTracked bool   `json:"authority_tracked"`
}

type RouteNativeRoot struct {
	Name     string `json:"name"`
	ObjectID string `json:"object_id"`
}

// The original inspector's detached slices remain private. Rechecking a
// provider compares each live object without constructing the same list again.
type routeNativeGroupCapture struct {
	anchors    routeNativeGroupAnchors
	inspection C.RouteNativeGroupInspection
}

// This snapshot retains native references solely to prevent object-identity
// ABA. It is never installed as a selector, authorization or replacement rule.
// Current is a validation, not a lease; a consumer must recheck at admission.
type RouteNativeInspection struct {
	hasAutomaticGroups bool
	token              ruleauthority.Token
	source             ruleauthority.Source
	objects            []RouteNativeObject
	roots              []RouteNativeRoot
	retained           []C.Proxy
	groups             []*routeNativeGroupCapture
	complete           bool
	semantic           string
	incomplete         uint32
}

func (c *RouteNativeInspection) Current() bool {
	return c != nil && ruleauthority.Current(c.token)
}
func (c *RouteNativeInspection) Source() ruleauthority.Source { return c.source }
func (c *RouteNativeInspection) Len() int                     { return len(c.objects) }
func (c *RouteNativeInspection) Complete() bool               { return c.complete }
func (c *RouteNativeInspection) IncompleteCount() uint32      { return c.incomplete }
func (c *RouteNativeInspection) SemanticSHA256() string       { return c.semantic }

func (c *RouteNativeInspection) Roots() ([]RouteNativeRoot, error) {
	if !c.Current() {
		return nil, ErrRouteAuthorityChanged
	}
	return append([]RouteNativeRoot{}, c.roots...), nil
}

func (c *RouteNativeInspection) Page(offset, limit int) ([]RouteNativeObject, error) {
	if !c.Current() {
		return nil, ErrRouteAuthorityChanged
	}
	if offset < 0 || offset > len(c.objects) || limit < 1 || limit > MaxRouteAuthorityPageSize {
		return nil, ErrRouteAuthorityUnknown
	}
	end := offset + limit
	if end > len(c.objects) {
		end = len(c.objects)
	}
	rows := append([]RouteNativeObject{}, c.objects[offset:end]...)
	for i := range rows {
		rows[i].EffectiveMembers = append([]string{}, rows[i].EffectiveMembers...)
		rows[i].Providers = append([]RouteNativeProvider{}, rows[i].Providers...)
	}
	if !c.Current() {
		return nil, ErrRouteAuthorityChanged
	}
	return rows, nil
}

func routeNativeText(s string, empty bool) bool {
	if !utf8.ValidString(s) || len(s) > 512 || !empty && s == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func routeNativeNil(p C.Proxy) bool {
	if p == nil {
		return true
	}
	v := reflect.ValueOf(p)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// Avoid an import cycle (adapter -> outbound -> DNS -> tunnel). These are
// exact internal concrete types, not claims supplied by a virtual method.
func routeNativeConcrete(value any, pkg string, names ...string) bool {
	if value == nil {
		return false
	}
	t := reflect.TypeOf(value)
	if t.Kind() != reflect.Pointer || reflect.ValueOf(value).IsNil() {
		return false
	}
	t = t.Elem()
	if t.PkgPath() != pkg {
		return false
	}
	for _, name := range names {
		if t.Name() == name {
			return true
		}
	}
	return false
}

func routeNativeDigest(value any) string {
	encoded, _ := json.Marshal(value) // Only private scalar/slice DTOs, never adapters.
	sum := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func routeNativeHash(s string) bool {
	if len(s) != 71 || s[:7] != "sha256:" {
		return false
	}
	for _, r := range s[7:] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}

type routeNativeBuilder struct {
	capture  *RouteNativeInspection
	proxies  map[string]C.Proxy
	seen     map[C.Proxy]int
	visiting map[C.Proxy]bool
	depths   []int
	edges    int
	deadline time.Time
}

// CaptureRouteNativeInspection uses only explicit pure inspection interfaces.
// In particular it never invokes Unwrap, Now, SupportUDP, MarshalJSON, Touch,
// URLTest, a health-based selection algorithm, DNS or network I/O. Unknown
// objects remain visible but incomplete; their type/name is not attestation.
func CaptureRouteNativeInspection() (result *RouteNativeInspection, err error) {
	defer func() {
		if recover() != nil {
			result, err = nil, ErrRouteAuthorityUnknown
		}
	}()
	token := ruleauthority.Read()
	if !ruleauthority.Current(token) {
		return nil, ErrRouteAuthorityChanged
	}
	configMux.RLock()
	currentMode := mode.Load()
	if len(proxies) > MaxRouteNativeObjects {
		configMux.RUnlock()
		return nil, ErrRouteAuthorityCapacity
	}
	ps := maps.Clone(proxies)
	configMux.RUnlock()
	if currentMode != Rule {
		return nil, ErrRouteAuthorityUnknown
	}
	c := &RouteNativeInspection{token: token, source: token.Source(), complete: true,
		objects: []RouteNativeObject{}, roots: []RouteNativeRoot{}}
	b := routeNativeBuilder{capture: c, proxies: ps, seen: make(map[C.Proxy]int), visiting: make(map[C.Proxy]bool), deadline: time.Now().Add(MaxRouteNativeCaptureDuration)}
	names := make([]string, 0, len(ps))
	for name := range ps {
		if !routeNativeText(name, false) {
			return nil, ErrRouteAuthorityUnknown
		}
		names = append(names, name)
	}
	sort.Strings(names) // Root-map order only. Never sort effective group members.
	for _, name := range names {
		id, err := b.visit(ps[name], 0)
		if err != nil {
			return nil, err
		}
		c.roots = append(c.roots, RouteNativeRoot{Name: name, ObjectID: id})
	}
	rootSemantics := make([]struct{ Name, Semantic string }, 0, len(c.roots))
	for _, root := range c.roots {
		index, _ := strconv.Atoi(root.ObjectID[1:])
		rootSemantics = append(rootSemantics, struct{ Name, Semantic string }{root.Name, c.objects[index].SemanticSHA256})
	}
	c.semantic = routeNativeDigest(struct {
		Domain string
		Roots  any
	}{"mihomo-route-native-graph-v1", rootSemantics})
	if !c.Current() {
		return nil, ErrRouteAuthorityChanged
	}
	return c, nil
}

func (b *routeNativeBuilder) visit(p C.Proxy, depth int) (string, error) {
	if !b.capture.Current() {
		return "", ErrRouteAuthorityChanged
	}
	if !time.Now().Before(b.deadline) {
		return "", ErrRouteAuthorityCapacity
	}
	if routeNativeNil(p) || !reflect.TypeOf(p).Comparable() {
		return "", ErrRouteAuthorityUnknown
	}
	if depth > MaxRouteNativeDepth {
		return "", ErrRouteAuthorityCapacity
	}
	if b.visiting[p] {
		return "", ErrRouteAuthorityUnknown // Nested groups/dialers cannot be faithfully flattened through a cycle.
	}
	if index, ok := b.seen[p]; ok {
		if depth+b.depths[index] > MaxRouteNativeDepth {
			return "", ErrRouteAuthorityCapacity
		}
		return b.capture.objects[index].ObjectID, nil
	}
	if len(b.capture.objects) >= MaxRouteNativeObjects {
		return "", ErrRouteAuthorityCapacity
	}
	index := len(b.capture.objects)
	b.seen[p], b.visiting[p] = index, true
	defer delete(b.visiting, p)
	b.capture.retained = append(b.capture.retained, p)
	b.capture.groups = append(b.capture.groups, nil)
	row := RouteNativeObject{ObjectID: "n" + strconv.Itoa(index), Kind: "Unknown",
		Direction: "unknown", AddressFamily: "unknown", EffectiveMembers: []string{}, Providers: []RouteNativeProvider{}}
	b.capture.objects = append(b.capture.objects, row)
	b.depths = append(b.depths, 0)
	var nativeKind C.AdapterType = -1
	if routeNativeConcrete(p, "github.com/metacubex/mihomo/adapter", "Proxy") {
		inspector, ok := p.(C.RouteNativeNodeInspector)
		if !ok {
			return "", ErrRouteAuthorityUnknown
		}
		facts, err := inspector.RouteNativeNodeInspection()
		if err == nil && routeNativeText(facts.RuntimeIdentity, false) {
			row.RuntimeIdentity = facts.RuntimeIdentity
			if routeNativeText(facts.Name, false) && facts.Kind.String() != "Unknown" {
				row.Name, row.Kind, nativeKind = facts.Name, facts.Kind.String(), facts.Kind
			}
			if facts.Complete && nativeKind >= 0 && routeNativeHash(facts.ConfigurationSHA256) && routeNativeText(facts.DialerProxy, true) && routeNativeText(facts.ProviderName, true) {
				switch facts.Direction {
				case "direct", "proxy", "reject", "control":
					row.Complete = facts.AddressFamily == "any" || facts.AddressFamily == "ipv4_only" || facts.AddressFamily == "ipv6_only"
				}
				row.ConfigurationSHA256, row.Direction, row.TCP, row.UDP = facts.ConfigurationSHA256, facts.Direction, facts.TCP, facts.UDP
				row.AddressFamily, row.DialerProxy, row.ProviderName = facts.AddressFamily, facts.DialerProxy, facts.ProviderName
				row.dialerNetwork = facts.DialerNetwork
			}
		}
	}
	if nativeKind == C.URLTest || nativeKind == C.Fallback {
		b.capture.hasAutomaticGroups = true
	}
	selectionChanged := false
	switch nativeKind {
	case C.Selector, C.URLTest, C.Fallback, C.LoadBalance, C.Relay:
		row.IsGroup, row.Complete, row.Direction = true, false, "unknown"
		actualAdapter := p.Adapter() // Only the exact trusted wrapper's scalar getter.
		inspector, ok := actualAdapter.(C.RouteNativeGroupInspector)
		if ok && routeNativeConcrete(actualAdapter, "github.com/metacubex/mihomo/adapter/outboundgroup", "Selector", "URLTest", "Fallback", "LoadBalance") {
			anchors := routeNativeGroupAnchor(actualAdapter)
			facts, err := inspector.RouteNativeGroupInspection()
			if !time.Now().Before(b.deadline) {
				return "", ErrRouteAuthorityCapacity
			}
			if err == nil && facts.Name == row.Name && facts.Kind == nativeKind && routeNativeHash(facts.SemanticsSHA256) &&
				row.RuntimeIdentity != "" && routeNativeText(facts.RawSelected, true) && len(facts.EffectiveMembers) <= C.MaxRouteNativeGroupMembers && len(facts.Providers) <= C.MaxRouteNativeGroupProviders {
				b.capture.groups[index] = &routeNativeGroupCapture{anchors: anchors, inspection: facts}
				row.Complete = true
				row.Strategy, row.SelectionMode, row.RawSelected, row.DisableUDP = facts.Strategy, facts.SelectionMode, facts.RawSelected, facts.DisableUDP
				row.SettingsSHA256, row.EmptyFallbackUsed = facts.SemanticsSHA256, facts.EmptyFallbackUsed
				if nativeKind == C.Selector {
					selector, ok := actualAdapter.(interface{ RouteDefaultSelected() string })
					if !ok {
						return "", ErrRouteAuthorityUnknown
					}
					selectionChanged = row.RawSelected != selector.RouteDefaultSelected()
				}
				for _, provider := range facts.Providers {
					if !routeNativeText(provider.Name, false) || !provider.AuthorityTracked {
						row.Complete = false
					}
					row.Providers = append(row.Providers, RouteNativeProvider(provider))
				}
				for _, member := range facts.EffectiveMembers {
					id, err := b.edge(member, depth+1)
					if err != nil {
						return "", err
					}
					row.EffectiveMembers = append(row.EffectiveMembers, id)
				}
				id, err := b.edge(facts.EmptyFallback, depth+1)
				if err != nil {
					return "", err
				}
				row.EmptyFallbackID = id
			}
		}
	}
	if row.DialerProxy != "" {
		if dialer, exists := b.proxies[row.DialerProxy]; exists {
			id, err := b.edge(dialer, depth+1)
			if err != nil {
				return "", err
			}
			row.DialerObjectID = id
		} else {
			row.Complete = false
		}
	}
	memberSemantics := make([]string, 0, len(row.EffectiveMembers))
	type changedSelection struct {
		Member, Dependency int
		Digest             string
	}
	var selectionChanges []changedSelection
	maximumDepth := 0
	for _, id := range row.EffectiveMembers {
		childIndex, _ := strconv.Atoi(id[1:])
		child := b.capture.objects[childIndex]
		if b.depths[childIndex]+1 > maximumDepth {
			maximumDepth = b.depths[childIndex] + 1
		}
		memberSemantics = append(memberSemantics, child.SemanticSHA256)
		if child.selectionSHA256 != "" {
			selectionChanges = append(selectionChanges, changedSelection{Member: len(memberSemantics), Digest: child.selectionSHA256})
		}
		row.Complete = row.Complete && child.Complete
	}
	dependencySemantics := []string{}
	for _, id := range []string{row.EmptyFallbackID, row.DialerObjectID} {
		if id == "" {
			continue
		}
		childIndex, _ := strconv.Atoi(id[1:])
		child := b.capture.objects[childIndex]
		if b.depths[childIndex]+1 > maximumDepth {
			maximumDepth = b.depths[childIndex] + 1
		}
		dependencySemantics = append(dependencySemantics, child.SemanticSHA256)
		if child.selectionSHA256 != "" {
			selectionChanges = append(selectionChanges, changedSelection{Dependency: len(dependencySemantics), Digest: child.selectionSHA256})
		}
		row.Complete = row.Complete && child.Complete
	}
	if depth+maximumDepth > MaxRouteNativeDepth {
		return "", ErrRouteAuthorityCapacity
	}
	b.depths[index] = maximumDepth
	if row.IsGroup {
		row.MemberSetSHA256 = routeNativeDigest(struct {
			Domain  string
			Ordered []string
		}{"mihomo-route-ordered-members-v1", memberSemantics})
	}
	row.SemanticSHA256 = routeNativeDigest(struct {
		Domain, Name, Kind, Config, Settings, Members string
		Complete                                      bool
		Dependencies                                  []string
	}{"mihomo-route-object-v1", row.Name, row.Kind, row.ConfigurationSHA256, row.SettingsSHA256, row.MemberSetSHA256, row.Complete, dependencySemantics})
	// Retain the exact preference of every reachable selector for historical
	// branch evidence, even if the selected candidate bypasses that group.
	// No override means existing baseline measurements remain comparable.
	if selectionChanged || len(selectionChanges) != 0 {
		row.selectionSHA256 = routeNativeDigest(struct {
			Domain, Object, Selected string
			Changes                  []changedSelection
		}{"mihomo-route-selection-v1", row.SemanticSHA256, row.RawSelected, selectionChanges})
	}
	if !row.Complete {
		b.capture.complete = false
		b.capture.incomplete++
	}
	b.capture.objects[index] = row
	return row.ObjectID, nil
}

func (b *routeNativeBuilder) edge(p C.Proxy, depth int) (string, error) {
	b.edges++
	if b.edges > MaxRouteNativeEdges {
		return "", ErrRouteAuthorityCapacity
	}
	return b.visit(p, depth)
}
