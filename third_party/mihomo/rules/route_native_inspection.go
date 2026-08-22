package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	RL "github.com/metacubex/mihomo/rules/logic"
	RP "github.com/metacubex/mihomo/rules/provider"
	RW "github.com/metacubex/mihomo/rules/wrapper"
)

var ErrRouteNativeRuleInspection = errors.New("native rule descriptor unavailable")

const (
	MaxRouteNativeRuleValueBytes  = 65536
	MaxRouteNativeRuleWorkBytes   = 8 << 20
	routeNativeReferenceSlotBytes = 2 * (strconv.IntSize / 8) // Rule interface and string slice slots
)

type routeNativeRuleMemo struct {
	value  C.RouteNativeRuleInspection
	height int
}

// RouteNativeRuleInspector recognizes exact native objects, never optional
// user-supplied inspector interfaces. It has a shared capture-wide node budget.
// Values match native Payload's bytes; logical values are diagnostic native
// renderings, not imported YAML or conditions to replay in another engine.
type RouteNativeRuleInspector struct {
	remaining     int
	remainingWork int
	workExhausted bool
	maxDepth      int
	memo          map[C.Rule]routeNativeRuleMemo
	active        map[C.Rule]bool
}

func NewRouteNativeRuleInspector(nodeBudget, maxDepth int) *RouteNativeRuleInspector {
	return &RouteNativeRuleInspector{remaining: nodeBudget, remainingWork: MaxRouteNativeRuleWorkBytes, maxDepth: maxDepth,
		memo: make(map[C.Rule]routeNativeRuleMemo), active: make(map[C.Rule]bool)}
}

// ConsumeWork shares one bounded byte-work budget between native descriptor
// construction/scanning and catalog fingerprint hashing. It never renews a
// budget on memo reads or repeated SUB-RULE output bindings.
func (i *RouteNativeRuleInspector) ConsumeWork(bytes int) error {
	if i == nil || i.workExhausted || bytes < 0 || bytes > i.remainingWork {
		if i != nil {
			i.workExhausted = true
		}
		return ErrRouteNativeRuleInspection
	}
	i.remainingWork -= bytes
	return nil
}

func (i *RouteNativeRuleInspector) Inspect(rule C.Rule) (C.RouteNativeRuleInspection, error) {
	out, err := i.inspect(rule, 0)
	if err != nil {
		return C.RouteNativeRuleInspection{}, err
	}
	return i.cloneInspection(out)
}

// InspectAtDepth composes SUB-RULE reference depth with predicate/wrapper
// depth. A cached child inspected earlier at the root must still fit here.
func (i *RouteNativeRuleInspector) InspectAtDepth(rule C.Rule, depth int) (C.RouteNativeRuleInspection, error) {
	if depth < 0 {
		return C.RouteNativeRuleInspection{}, ErrRouteNativeRuleInspection
	}
	out, err := i.inspect(rule, depth)
	if err != nil {
		return C.RouteNativeRuleInspection{}, err
	}
	return i.cloneInspection(out)
}

// CachedSubtreeHeight returns only already-recognized immutable memo metadata.
// It performs no rule method invocation and is used to bound output memo reuse.
func (i *RouteNativeRuleInspector) CachedSubtreeHeight(rule C.Rule) (int, bool) {
	if i == nil || rule == nil || !reflect.TypeOf(rule).Comparable() {
		return 0, false
	}
	entry, ok := i.memo[rule]
	return entry.height, ok
}

func (i *RouteNativeRuleInspector) inspect(rule C.Rule, depth int) (C.RouteNativeRuleInspection, error) {
	if i == nil || i.workExhausted || rule == nil || depth > i.maxDepth {
		return C.RouteNativeRuleInspection{}, ErrRouteNativeRuleInspection
	}
	// Reflection is used only for nil/comparability, never to read fields or
	// call custom methods. Unknown non-comparable Rule values fail before maps.
	v := reflect.ValueOf(rule)
	if v.Kind() != reflect.Pointer || v.IsNil() || !v.Type().Comparable() {
		return C.RouteNativeRuleInspection{}, ErrRouteNativeRuleInspection
	}
	if cached, ok := i.memo[rule]; ok {
		if cached.height > i.maxDepth-depth {
			return C.RouteNativeRuleInspection{}, ErrRouteNativeRuleInspection
		}
		return cached.value, nil // internal immutable memo; clone only at public boundary
	}
	if i.remaining <= 0 || i.active[rule] {
		return C.RouteNativeRuleInspection{}, ErrRouteNativeRuleInspection
	}
	i.remaining--
	i.active[rule] = true
	defer delete(i.active, rule)

	var out C.RouteNativeRuleInspection
	children := sha256.New()
	height := 0
	var known bool
	switch r := rule.(type) {
	case *RW.RuleWrapper:
		var err error
		out, err = i.inspect(r.Rule, depth+1) // direct exact-wrapper field, not Unwrap
		if err != nil {
			return C.RouteNativeRuleInspection{}, err
		}
		_, _ = children.Write([]byte(out.SemanticSHA256))
		out.Disabled = out.Disabled || r.IsDisabled() // concrete atomic read only
		height = i.memo[r.Rule].height + 1
		known = true
	case *RP.RuleSet:
		if err := i.ConsumeWork(routeNativeReferenceSlotBytes); err != nil {
			return C.RouteNativeRuleInspection{}, err
		}
		out, known = r.RouteNativeInspection(), true
	case *RL.Logic:
		predicateCount, referencedCount, partsAvailable := r.RouteNativeInspectionCounts()
		if !partsAvailable || predicateCount > i.remaining || referencedCount > 8192 {
			return C.RouteNativeRuleInspection{}, ErrRouteNativeRuleInspection
		}
		// Charge exact parse-reference copies and the logical value slot array
		// before invoking parts() or make(). Shared native table size does not
		// become a free allocation allowance each time this object is visited.
		if err := i.ConsumeWork((2*predicateCount + referencedCount) * routeNativeReferenceSlotBytes); err != nil {
			return C.RouteNativeRuleInspection{}, err
		}
		kind, rawValue, adapter, predicates, referenced, available := r.RouteNativeInspectionParts()
		if !available || len(predicates) != predicateCount || len(referenced) != referencedCount ||
			((kind == C.NOT || kind == C.SubRules) && len(predicates) != 1) {
			return C.RouteNativeRuleInspection{}, ErrRouteNativeRuleInspection
		}
		out.Kind, out.Adapter, out.ReferencedRules = kind, adapter, referenced
		values := make([]string, 0, len(predicates))
		valueBytes := 2 // enclosing native rendering parentheses
		for _, predicate := range predicates {
			child, err := i.inspect(predicate, depth+1)
			if err != nil {
				return C.RouteNativeRuleInspection{}, err
			}
			if err := i.ConsumeWork(len(child.SemanticSHA256)); err != nil {
				return C.RouteNativeRuleInspection{}, err
			}
			_, _ = children.Write([]byte(child.SemanticSHA256))
			newProviderCount := len(out.ProviderNames) + len(child.ProviderNames)
			if newProviderCount > 32768 {
				return C.RouteNativeRuleInspection{}, ErrRouteNativeRuleInspection
			}
			if len(child.ProviderNames) > 0 {
				// Conservative upper bound for append's backing allocation and
				// possible copying of existing slots on growth.
				if err := i.ConsumeWork(2 * newProviderCount * routeNativeReferenceSlotBytes); err != nil {
					return C.RouteNativeRuleInspection{}, err
				}
				out.ProviderNames = append(out.ProviderNames, child.ProviderNames...)
			}
			if childHeight := i.memo[predicate].height + 1; childHeight > height {
				height = childHeight
			}
			if kind != C.SubRules {
				partBytes := len(child.Kind.String()) + len(child.Value) + 3
				valueBytes += partBytes + 4 // AND/OR separators; NOT is no larger
				if valueBytes > MaxRouteNativeRuleValueBytes {
					return C.RouteNativeRuleInspection{}, ErrRouteNativeRuleInspection
				}
				if err := i.ConsumeWork(partBytes); err != nil {
					return C.RouteNativeRuleInspection{}, err
				}
				values = append(values, fmt.Sprintf("(%s,%s)", child.Kind.String(), child.Value))
			}
		}
		switch kind {
		case C.SubRules:
			out.Value = rawValue
		case C.NOT:
			out.Value = "(!" + values[0] + ")"
		case C.AND:
			out.Value = "(" + strings.Join(values, " && ") + ")"
		case C.OR:
			out.Value = "(" + strings.Join(values, " || ") + ")"
		default:
			return C.RouteNativeRuleInspection{}, ErrRouteNativeRuleInspection
		}
		known = true
	default:
		out, known = RC.InspectRouteNativeLeaf(rule)
	}
	if !known || height > i.maxDepth-depth || out.Kind.String() == "Unknown" || len(out.Value) > MaxRouteNativeRuleValueBytes || len(out.Adapter) > 256 {
		return C.RouteNativeRuleInspection{}, ErrRouteNativeRuleInspection
	}
	workBytes := len(out.Value) + len(out.Adapter) + len(out.Kind.String())
	for _, name := range out.ProviderNames {
		workBytes += len(name)
	}
	if err := i.ConsumeWork(workBytes); err != nil {
		return C.RouteNativeRuleInspection{}, err
	}
	if !utf8.ValidString(out.Value) || !utf8.ValidString(out.Adapter) {
		return C.RouteNativeRuleInspection{}, ErrRouteNativeRuleInspection
	}
	// A fixed structural shape, not publication/UUID/health. Exact concrete
	// readers above supplied the option bits and every ordered predicate.
	semantic := sha256.New()
	_, _ = semantic.Write([]byte("netpilot-native-rule-shape-v1\x00"))
	for _, field := range []string{out.Kind.String(), out.Value, out.Adapter, strconv.FormatBool(out.Disabled),
		strconv.FormatBool(out.SourceIP), strconv.FormatBool(out.NoResolveIP)} {
		_, _ = fmt.Fprintf(semantic, "%d:", len(field))
		_, _ = semantic.Write([]byte(field))
	}
	_, _ = semantic.Write(children.Sum(nil))
	out.SemanticSHA256 = "sha256:" + hex.EncodeToString(semantic.Sum(nil))
	i.memo[rule] = routeNativeRuleMemo{out, height}
	return out, nil
}

func (i *RouteNativeRuleInspector) cloneInspection(value C.RouteNativeRuleInspection) (C.RouteNativeRuleInspection, error) {
	if err := i.ConsumeWork((len(value.ProviderNames) + len(value.ReferencedRules)) * routeNativeReferenceSlotBytes); err != nil {
		return C.RouteNativeRuleInspection{}, err
	}
	value.ProviderNames = append([]string(nil), value.ProviderNames...)
	value.ReferencedRules = append([]C.Rule(nil), value.ReferencedRules...)
	return value, nil
}
