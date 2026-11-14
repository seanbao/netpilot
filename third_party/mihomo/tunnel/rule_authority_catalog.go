package tunnel

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"sort"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	R "github.com/metacubex/mihomo/rules"
)

const (
	RouteAuthorityCatalogSchemaVersion = 2
	MaxRouteAuthorityRules             = 9216 // 8192 user rules plus 1024 compiled rules
	MaxRouteAuthorityBindings          = 32768
	MaxRouteAuthorityDependencies      = 64
	MaxRouteAuthorityPageSize          = 128
	MaxRouteAuthorityCaptureDuration   = 2 * time.Second
	routeAuthorityStringSlotBytes      = 2 * (strconv.IntSize / 8)
)

var (
	ErrRouteAuthorityChanged  = errors.New("routing structure is unavailable or changed")
	ErrRouteAuthorityCapacity = errors.New("routing structure exceeds catalog capacity")
	ErrRouteAuthorityUnknown  = errors.New("routing structure cannot be faithfully enumerated")
)

// RouteAuthorityRuleFacts contains only immutable scalar facts. Route means an
// ordinary native route, NOT permission to replace it. A group remains a group;
// its final dial node and the user's locks are not inferred from this catalog.
type RouteAuthorityRuleFacts struct {
	// BindingOrdinal identifies a row in this captured source, not a rule
	// array offset. One SUB-RULE object can produce several distinct rows.
	BindingOrdinal             uint32              `json:"binding_ordinal"`
	RuleSpace                  string              `json:"rule_space"`
	RuleIndex                  uint32              `json:"rule_index"`
	RuleFingerprint            string              `json:"rule_fingerprint"`
	RuleKind                   string              `json:"rule_kind"`
	RuleValue                  string              `json:"rule_value"`
	RuleProviderSemanticSHA256 string              `json:"rule_provider_semantic_sha256,omitempty"`
	RuleDescriptorKnown        bool                `json:"rule_descriptor_known"`
	ResolutionKind             RouteResolutionKind `json:"resolution_kind"`
	OriginalAdapter            string              `json:"original_adapter"`
	AdapterKind                string              `json:"adapter_kind"`
	AdapterIsGroup             bool                `json:"adapter_is_group"`
	Disposition                string              `json:"disposition"`
	Disabled                   bool                `json:"disabled"`
}

type RouteAuthorityDependency struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Revision  string `json:"revision"`
	Available bool   `json:"available"`
}

type RouteAuthorityRule struct {
	RouteAuthorityRuleFacts
	Dependencies []RouteAuthorityDependency `json:"dependencies"`
}

type routeAuthorityKey struct {
	space, fingerprint, adapter string
	index                       uint32
}

// RouteAuthorityCatalog owns an immutable structural snapshot and index. Its
// Source is independent of the later Host owner/artifact/Core authorization.
// A capture failure never installs a partial catalog or clears newer state.
type RouteAuthorityCatalog struct {
	token           ruleauthority.Token
	source          ruleauthority.Source
	mode            string
	ruleObjectCount int
	rules           []RouteAuthorityRule
	bindings        map[routeAuthorityKey]RouteAuthorityRuleFacts
}

var installedRouteAuthorityCatalog atomic.Pointer[RouteAuthorityCatalog]

func (c *RouteAuthorityCatalog) Source() ruleauthority.Source { return c.source }
func (c *RouteAuthorityCatalog) Current() bool {
	return c != nil && ruleauthority.Current(c.token)
}
func (c *RouteAuthorityCatalog) Len() int { return len(c.rules) }

// RuleObjectCount includes actual route objects with no possible output, such
// as a SUB-RULE referring to an empty table. It is not the binding-row count.
func (c *RouteAuthorityCatalog) RuleObjectCount() int { return c.ruleObjectCount }

// Page is a control-path copy; a caller cannot mutate the installed catalog.
// Source must be rechecked after all pages are assembled by the Host.
func (c *RouteAuthorityCatalog) Page(offset, limit int) ([]RouteAuthorityRule, error) {
	if !c.Current() {
		return nil, ErrRouteAuthorityChanged
	}
	if offset < 0 || offset > len(c.rules) || limit < 1 || limit > MaxRouteAuthorityPageSize {
		return nil, errors.New("invalid route authority page")
	}
	end := offset + limit
	if end > len(c.rules) {
		end = len(c.rules)
	}
	out := append([]RouteAuthorityRule(nil), c.rules[offset:end]...)
	for i := range out {
		out[i].Dependencies = append([]RouteAuthorityDependency(nil), out[i].Dependencies...)
	}
	if !c.Current() {
		return nil, ErrRouteAuthorityChanged
	}
	return out, nil
}

func (c *RouteAuthorityCatalog) MarshalJSON() ([]byte, error) {
	if !c.Current() {
		return nil, ErrRouteAuthorityChanged
	}
	// Full encoding is for bounded control-path export, never a connection.
	data, err := json.Marshal(struct {
		SchemaVersion uint32               `json:"schema_version"`
		Source        ruleauthority.Source `json:"source"`
		Mode          string               `json:"mode"`
		Rules         []RouteAuthorityRule `json:"rules"`
		Complete      bool                 `json:"complete"`
		OmittedCount  uint32               `json:"omitted_rule_count"`
	}{RouteAuthorityCatalogSchemaVersion, c.source, c.mode, c.rules, true, 0})
	if !c.Current() {
		return nil, ErrRouteAuthorityChanged
	}
	return data, err
}

// LookupRouteAuthorityBinding does constant-time reads of one immutable map.
// It does not scan rules, match predicates, choose a group node or grant route
// permission. A final caller must still enforce actual reject/control facts,
// Core locks, issued authorization and current source at execution admission.
func LookupRouteAuthorityBinding(resolution RouteResolution) (RouteAuthorityRuleFacts, bool) {
	c := installedRouteAuthorityCatalog.Load()
	if c == nil || !resolution.RuleIndexKnown || resolution.AuthoritySource != c.source || !c.Current() {
		return RouteAuthorityRuleFacts{}, false
	}
	row, ok := c.bindings[routeAuthorityKey{resolution.RuleSpace, resolution.RuleFingerprint, resolution.OriginalAdapter, resolution.RuleIndex}]
	if !ok || !row.RuleDescriptorKnown || row.Disabled || row.ResolutionKind != resolution.Kind || !c.Current() {
		return RouteAuthorityRuleFacts{}, false
	}
	return row, true
}

func CurrentRouteAuthorityCatalog() (*RouteAuthorityCatalog, error) {
	c := installedRouteAuthorityCatalog.Load()
	if c == nil || !c.Current() {
		return nil, ErrRouteAuthorityChanged
	}
	return c, nil
}

// CountRouteAuthorityRules checks the same compiled limits before and after publication.
func CountRouteAuthorityRules(main []C.Rule, sub map[string][]C.Rule) (int, error) {
	total := len(main)
	if total > MaxRouteAuthorityRules || len(sub) > MaxRouteAuthorityRules {
		return 0, fmt.Errorf("%w: rule_objects=%d sub_rule_spaces=%d limit=%d", ErrRouteAuthorityCapacity, total, len(sub), MaxRouteAuthorityRules)
	}
	for _, rows := range sub {
		total += len(rows)
		if total > MaxRouteAuthorityRules {
			return 0, fmt.Errorf("%w: rule_objects=%d limit=%d", ErrRouteAuthorityCapacity, total, MaxRouteAuthorityRules)
		}
	}
	return total, nil
}

// CaptureRouteAuthorityCatalog performs no matching, DNS, dialing or provider
// payload expansion. It enumerates actual route objects in every rule space.
// SUB-RULE uses the outer object's fingerprint with each structurally reachable
// actual adapter, matching Logic.Match's real return semantics. Logical
// AND/OR/NOT conditions are not independent routing rows or re-evaluated here.
func CaptureRouteAuthorityCatalog() (*RouteAuthorityCatalog, error) {
	started := time.Now() // retain the monotonic component; wall-clock changes cannot extend capture
	token := ruleauthority.Read()
	if !ruleauthority.Current(token) {
		return nil, ErrRouteAuthorityChanged
	}
	configMux.RLock()
	currentMode := mode.Load()
	totalRules, err := CountRouteAuthorityRules(rules, subRules)
	if err != nil {
		configMux.RUnlock()
		return nil, err
	}
	spaces := map[string][]C.Rule{"main": append([]C.Rule(nil), rules...)}
	for name, rows := range subRules {
		spaces["sub:"+name] = append([]C.Rule(nil), rows...)
	}
	ps, rps := maps.Clone(proxies), maps.Clone(ruleProviders)
	configMux.RUnlock()
	if !ruleauthority.Current(token) {
		return nil, ErrRouteAuthorityChanged
	}
	if currentMode != Rule {
		// Engine-mode routing does not match these rows. Never mint concrete
		// rule fingerprints that a flow in this mode cannot actually produce.
		return nil, ErrRouteAuthorityUnknown
	}
	c := &RouteAuthorityCatalog{token: token, source: token.Source(), mode: currentMode.String(), ruleObjectCount: totalRules,
		bindings: make(map[routeAuthorityKey]RouteAuthorityRuleFacts)}
	names := make([]string, 0, len(spaces))
	for name := range spaces {
		names = append(names, name)
	}
	sort.Strings(names)
	outputMemo := make(map[C.Rule]routeAuthorityOutputs)
	ruleInspector := R.NewRouteNativeRuleInspector(MaxRouteAuthorityBindings, 64)
	proxyDeps := make(map[string][]RouteAuthorityDependency)
	providerShapeMemo := make(map[C.Rule]string)
	for _, space := range names {
		for index, rule := range spaces[space] {
			if !routeAuthorityCaptureWithinBudget(started) {
				return nil, ErrRouteAuthorityCapacity
			}
			if rule == nil {
				return nil, ErrRouteAuthorityUnknown
			}
			descriptor, err := ruleInspector.Inspect(rule)
			if err != nil {
				return nil, ErrRouteAuthorityUnknown
			}
			adapters, providerNames, err := routeAuthorityRuleOutputs(rule, 0, make(map[C.Rule]bool), outputMemo, ruleInspector)
			if err != nil {
				return nil, err
			}
			providerSemantic := routeAuthorityRuleProviderSemantic(rule, providerNames, rps, ruleInspector, providerShapeMemo)
			for _, adapter := range adapters {
				if len(c.rules) >= MaxRouteAuthorityBindings || !routeAuthorityCaptureWithinBudget(started) {
					return nil, ErrRouteAuthorityCapacity
				}
				row := RouteAuthorityRule{RouteAuthorityRuleFacts: RouteAuthorityRuleFacts{
					BindingOrdinal: uint32(len(c.rules)), RuleKind: descriptor.Kind.String(), RuleValue: descriptor.Value, RuleDescriptorKnown: true, RuleProviderSemanticSHA256: providerSemantic,
					RuleSpace: space, RuleIndex: uint32(index), OriginalAdapter: adapter, ResolutionKind: RouteResolutionConcreteRule,
					Disposition: "unavailable", Disabled: descriptor.Disabled}, Dependencies: []RouteAuthorityDependency{}}
				if descriptor.Kind == C.MATCH {
					row.ResolutionKind = RouteResolutionProfileFallback
				}
				if p := ps[adapter]; p != nil {
					row.OriginalAdapter, row.AdapterKind = p.Name(), p.Type().String()
					row.AdapterIsGroup = routeAuthorityIsGroup(p.Type())
					row.Disposition = routeAuthorityAdapterDisposition(p.Type())
					dependencies, cached := proxyDeps[adapter]
					if !cached {
						dependencies, err = routeAuthorityProxyDependencies(p, c.source.ProxyRevision)
						if err != nil {
							return nil, err
						}
						proxyDeps[adapter] = dependencies
					}
					row.Dependencies = append(row.Dependencies, dependencies...)
				}
				for _, name := range providerNames {
					revision := c.source.RuleRevision
					if !authorityTracked(rps[name]) {
						revision = ""
						if row.Disposition == "route" {
							row.Disposition = "unavailable"
						}
					}
					row.Dependencies = append(row.Dependencies, RouteAuthorityDependency{"rule_provider", name, revision, revision != ""})
				}
				if len(row.Dependencies) > MaxRouteAuthorityDependencies {
					return nil, ErrRouteAuthorityCapacity
				}
				// Same exact bytes as the actual match fingerprint. Charge each
				// output row, not just each rule object, before hashing.
				fingerprintBytes := len(string(row.ResolutionKind)) + len(c.mode) + len(descriptor.Kind.String()) + len(descriptor.Value) + len(descriptor.Adapter) + len(row.OriginalAdapter) + 7
				if err := ruleInspector.ConsumeWork(fingerprintBytes); err != nil {
					return nil, ErrRouteAuthorityCapacity
				}
				row.RuleFingerprint = routeResolutionFingerprint(string(row.ResolutionKind), c.mode,
					descriptor.Kind.String(), descriptor.Value, descriptor.Adapter, row.OriginalAdapter, "")
				c.rules = append(c.rules, row)
				c.bindings[routeAuthorityKey{space, row.RuleFingerprint, row.OriginalAdapter, uint32(index)}] = row.RouteAuthorityRuleFacts
				if !routeAuthorityCaptureWithinBudget(started) {
					return nil, ErrRouteAuthorityCapacity
				}
			}
		}
	}
	if !routeAuthorityCaptureWithinBudget(started) {
		return nil, ErrRouteAuthorityCapacity
	}
	if !c.Current() {
		return nil, ErrRouteAuthorityChanged
	}
	// If a writer races this store, Current/Lookup reject this retained old
	// source. A stale capture must not overwrite a newer current catalog.
	for {
		previous := installedRouteAuthorityCatalog.Load()
		if !c.Current() {
			return nil, ErrRouteAuthorityChanged
		}
		if installedRouteAuthorityCatalog.CompareAndSwap(previous, c) {
			break
		}
	}
	if !c.Current() {
		return nil, ErrRouteAuthorityChanged
	}
	return c, nil
}

func routeAuthorityCaptureWithinBudget(started time.Time) bool {
	return time.Since(started) < MaxRouteAuthorityCaptureDuration
}

// Outputs are structurally possible returns, not claims that a predicate has
// matched. Actual flow admission must find its real fingerprint/index in this
// set. Repeated adapters are deduplicated only within the same outer rule.
type routeAuthorityOutputs struct {
	adapters, providers []string
	height              int // whole referenced output subtree, including native predicates
}

func routeAuthorityRuleOutputs(rule C.Rule, depth int, active map[C.Rule]bool, memo map[C.Rule]routeAuthorityOutputs, inspector *R.RouteNativeRuleInspector) ([]string, []string, error) {
	if rule == nil || depth > 64 {
		return nil, nil, ErrRouteAuthorityUnknown
	}
	descriptor, err := inspector.InspectAtDepth(rule, depth)
	if err != nil {
		return nil, nil, ErrRouteAuthorityUnknown
	}
	if descriptor.Kind != C.SubRules {
		if err := inspector.ConsumeWork(routeAuthorityStringSlotBytes); err != nil {
			return nil, nil, ErrRouteAuthorityCapacity
		}
		adapters := []string{descriptor.Adapter}
		providers, err := routeAuthoritySortedUnique(descriptor.ProviderNames, inspector)
		if err != nil {
			return nil, nil, err
		}
		return adapters, providers, nil
	}
	// Only the exact built-in inspector can produce references. No custom
	// AuthoritySubRules/Unwrap/ProviderNames callbacks run during capture.
	if active[rule] {
		return nil, nil, ErrRouteAuthorityUnknown
	}
	if cached, ok := memo[rule]; ok {
		if cached.height > 64-depth {
			return nil, nil, ErrRouteAuthorityUnknown
		}
		return routeAuthorityCloneOutputs(cached, inspector)
	}
	active[rule] = true
	defer delete(active, rule)
	children := descriptor.ReferencedRules
	if len(children) > MaxRouteAuthorityRules {
		return nil, nil, ErrRouteAuthorityUnknown
	}
	names, err := routeAuthorityCopyStrings(descriptor.ProviderNames, inspector)
	if err != nil {
		return nil, nil, err
	}
	height, _ := inspector.CachedSubtreeHeight(rule)
	var adapters []string
	for _, child := range children {
		outputs, deps, err := routeAuthorityRuleOutputs(child, depth+1, active, memo, inspector)
		if err != nil {
			return nil, nil, err
		}
		adapters, err = routeAuthorityAppendStrings(adapters, outputs, inspector)
		if err != nil {
			return nil, nil, err
		}
		names, err = routeAuthorityAppendStrings(names, deps, inspector)
		if err != nil {
			return nil, nil, err
		}
		childHeight, cachedChild := inspector.CachedSubtreeHeight(child)
		if !cachedChild {
			return nil, nil, ErrRouteAuthorityUnknown
		}
		if childOutputs, ok := memo[child]; ok {
			if childOutputs.height > childHeight {
				childHeight = childOutputs.height
			}
		}
		if childHeight+1 > height {
			height = childHeight + 1
		}
		if len(adapters) > MaxRouteAuthorityBindings || len(names) > MaxRouteAuthorityBindings {
			return nil, nil, ErrRouteAuthorityCapacity
		}
	}
	if height > 64-depth {
		return nil, nil, ErrRouteAuthorityUnknown
	}
	uniqueAdapters, err := routeAuthoritySortedUnique(adapters, inspector)
	if err != nil {
		return nil, nil, err
	}
	uniqueNames, err := routeAuthoritySortedUnique(names, inspector)
	if err != nil {
		return nil, nil, err
	}
	result := routeAuthorityOutputs{uniqueAdapters, uniqueNames, height}
	memo[rule] = result
	return routeAuthorityCloneOutputs(result, inspector)
}

// Output-enumeration copies share the inspector's capture-wide byte budget.
// Strings remain immutable references: charge their actual header slots, not
// len(payload) as if every copied reference duplicated the backing string.
func routeAuthorityCopyStrings(values []string, inspector *R.RouteNativeRuleInspector) ([]string, error) {
	if err := inspector.ConsumeWork(len(values) * routeAuthorityStringSlotBytes); err != nil {
		return nil, ErrRouteAuthorityCapacity
	}
	if len(values) == 0 {
		return nil, nil
	}
	out := make([]string, len(values))
	copy(out, values)
	return out, nil
}

func routeAuthorityCloneOutputs(value routeAuthorityOutputs, inspector *R.RouteNativeRuleInspector) ([]string, []string, error) {
	// Reserve both copies before either allocation; an exhausted budget cannot
	// make one array and then discover that the second copy was not admitted.
	if err := inspector.ConsumeWork((len(value.adapters) + len(value.providers)) * routeAuthorityStringSlotBytes); err != nil {
		return nil, nil, ErrRouteAuthorityCapacity
	}
	adapters, providers := make([]string, len(value.adapters)), make([]string, len(value.providers))
	copy(adapters, value.adapters)
	copy(providers, value.providers)
	return adapters, providers, nil
}

func routeAuthorityAppendStrings(destination, additional []string, inspector *R.RouteNativeRuleInspector) ([]string, error) {
	if len(additional) == 0 {
		return destination, nil
	}
	if len(additional) > MaxRouteAuthorityBindings-len(destination) {
		return nil, ErrRouteAuthorityCapacity
	}
	length := len(destination) + len(additional)
	if length <= cap(destination) {
		if err := inspector.ConsumeWork(len(additional) * routeAuthorityStringSlotBytes); err != nil {
			return nil, ErrRouteAuthorityCapacity
		}
		return append(destination, additional...), nil
	}
	capacity := cap(destination) * 2
	if capacity < length {
		capacity = length
	}
	if capacity > MaxRouteAuthorityBindings {
		capacity = MaxRouteAuthorityBindings
	}
	// Charge requested backing capacity and the actual old/new slot copies
	// before make. Explicit geometric growth avoids hidden append reallocations.
	if err := inspector.ConsumeWork((capacity + length) * routeAuthorityStringSlotBytes); err != nil {
		return nil, ErrRouteAuthorityCapacity
	}
	out := make([]string, length, capacity)
	copy(out, destination)
	copy(out[len(destination):], additional)
	return out, nil
}

func routeAuthoritySortedUnique(values []string, inspector *R.RouteNativeRuleInspector) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	// Each possible unique map key contains one string header. The output
	// array is reserved separately after the exact unique count is available.
	if err := inspector.ConsumeWork(len(values) * routeAuthorityStringSlotBytes); err != nil {
		return nil, ErrRouteAuthorityCapacity
	}
	set := make(map[string]struct{}, len(values))
	for _, v := range values {
		set[v] = struct{}{}
	}
	if err := inspector.ConsumeWork(len(set) * routeAuthorityStringSlotBytes); err != nil {
		return nil, ErrRouteAuthorityCapacity
	}
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Strings(out)
	return out, nil
}

func routeAuthorityProxyDependencies(p C.Proxy, revision string) ([]RouteAuthorityDependency, error) {
	deps := make(map[string]RouteAuthorityDependency)
	visited := make(map[string]bool)
	var visit func(C.Proxy, int) error
	visit = func(proxy C.Proxy, depth int) error {
		if proxy == nil || depth > 64 {
			return ErrRouteAuthorityUnknown
		}
		if !routeAuthorityIsGroup(proxy.Type()) || visited[proxy.Name()] {
			return nil
		}
		visited[proxy.Name()] = true
		deps["proxy_group\x00"+proxy.Name()] = RouteAuthorityDependency{"proxy_group", proxy.Name(), revision, true}
		group, ok := proxy.Adapter().(interface {
			Providers() []P.ProxyProvider
			Proxies() []C.Proxy
		})
		if !ok {
			// The group identity is still real; a custom group's members cannot
			// be called known. An empty revision makes this dependency unknown.
			deps["proxy_group\x00"+proxy.Name()] = RouteAuthorityDependency{"proxy_group", proxy.Name(), "", false}
			return nil
		}
		for _, provider := range group.Providers() {
			if provider == nil {
				return ErrRouteAuthorityUnknown
			}
			dep := RouteAuthorityDependency{"proxy_provider", provider.Name(), revision, true}
			if !authorityTracked(provider) {
				dep.Revision, dep.Available = "", false
			}
			deps["proxy_provider\x00"+provider.Name()] = dep
		}
		// Proxies() uses the native group's filters and actual provider lists;
		// it does not select, touch or health-check any node. Only capture calls
		// it; the connection lookup never walks this graph.
		for _, member := range group.Proxies() {
			if err := visit(member, depth+1); err != nil {
				return err
			}
		}
		if len(deps) > MaxRouteAuthorityDependencies {
			return ErrRouteAuthorityCapacity
		}
		return nil
	}
	if err := visit(p, 0); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(deps))
	for key := range deps {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]RouteAuthorityDependency, 0, len(keys))
	for _, key := range keys {
		out = append(out, deps[key])
	}
	return out, nil
}

func authorityTracked(provider any) bool {
	tracked, ok := provider.(interface{ AuthorityTracked() bool })
	return ok && tracked.AuthorityTracked()
}

func routeAuthorityIsGroup(kind C.AdapterType) bool {
	switch kind {
	case C.Relay, C.Selector, C.Fallback, C.URLTest, C.LoadBalance:
		return true
	}
	return false
}

func routeAuthorityAdapterDisposition(kind C.AdapterType) string {
	switch kind {
	case C.Reject, C.RejectDrop:
		return "reject"
	case C.Pass, C.PassRule, C.Rematch, C.Dns:
		return "managed"
	default:
		if kind.String() == "Unknown" || kind.String() == "" {
			return "unknown"
		}
		return "route"
	}
}

func clearMatchedRuleAuthority(metadata *C.Metadata) {
	metadata.RouteAuthorityEpoch, metadata.RouteAuthorityRuleRevision, metadata.RouteAuthorityProxyRevision = 0, "", ""
	metadata.RouteRuleSpace, metadata.RouteRuleIndex, metadata.RouteRuleIndexKnown = "", 0, false
	metadata.RouteMatchedAdapter, metadata.RouteMatchedAdapterKind, metadata.RouteMatchedAdapterDisposition = "", "", ""
}

func bindMatchedRuleAuthority(metadata *C.Metadata, token ruleauthority.Token) {
	if !ruleauthority.Current(token) {
		return
	}
	source := token.Source()
	metadata.RouteAuthorityEpoch = source.NativeEpoch
	metadata.RouteAuthorityRuleRevision, metadata.RouteAuthorityProxyRevision = source.RuleRevision, source.ProxyRevision
}

// String is deliberately content-free for diagnostics; raw rule predicates and
// provider credentials are never part of this authority projection.
func (c *RouteAuthorityCatalog) String() string {
	return fmt.Sprintf("native rule authority epoch=%d bindings=%d current=%t", c.source.NativeEpoch, len(c.rules), c.Current())
}
