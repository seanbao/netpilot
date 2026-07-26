package tunnel

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync/atomic"

	C "github.com/metacubex/mihomo/constant"
)

const RouteResolutionSchemaVersion uint32 = 1

type RouteResolutionKind string

const (
	RouteResolutionConcreteRule    RouteResolutionKind = "concrete_rule"
	RouteResolutionProfileFallback RouteResolutionKind = "profile_fallback"
	RouteResolutionUnmatched       RouteResolutionKind = "unmatched"
	RouteResolutionEngineMode      RouteResolutionKind = "engine_mode"
	RouteResolutionSpecialProxy    RouteResolutionKind = "special_proxy"
)

// RouteResolution is immutable evidence produced after Mihomo has performed
// its real rule match and before the caller starts the outbound dial. It omits
// the raw rule payload; RuleFingerprint binds that payload and the selected
// adapter without exposing it to the observer.
type RouteResolution struct {
	DestinationIP   string              `json:"destination_ip,omitempty"`
	DestinationPort uint16              `json:"destination_port"`
	Host            string              `json:"host,omitempty"`
	Kind            RouteResolutionKind `json:"kind"`
	Mode            string              `json:"mode"`
	Network         string              `json:"network"`
	OriginalAdapter string              `json:"original_adapter"`
	RuleFingerprint string              `json:"rule_fingerprint"`
	RuleType        string              `json:"rule_type,omitempty"`
	SchemaVersion   uint32              `json:"schema_version"`
}

// RouteResolutionObserver must return immediately and must not perform disk,
// network, platform-channel, or blocking work. A panic is contained so an
// optional observation consumer can never break Mihomo's original route.
type RouteResolutionObserver func(RouteResolution)

type RouteResolutionSelection struct {
	Adapter            string
	Enforce            bool
	FallbackAdapters   []string
	HedgeDelayMS       uint32
	PlanIdentitySHA256 string
	SecondaryAdapter   string
	SnapshotGeneration uint64
}

type RouteResolutionSelector func(RouteResolution) RouteResolutionSelection

type routeResolutionObserverHolder struct {
	observe RouteResolutionObserver
}

type routeResolutionSelectorHolder struct {
	selectRoute RouteResolutionSelector
}

var installedRouteResolutionObserver atomic.Pointer[routeResolutionObserverHolder]
var installedRouteResolutionSelector atomic.Pointer[routeResolutionSelectorHolder]

func SetRouteResolutionObserver(observer RouteResolutionObserver) {
	if observer == nil {
		ClearRouteResolutionObserver()
		return
	}
	installedRouteResolutionObserver.Store(&routeResolutionObserverHolder{observe: observer})
}

func ClearRouteResolutionObserver() {
	installedRouteResolutionObserver.Store(nil)
}

func SetRouteResolutionSelector(selector RouteResolutionSelector) {
	if selector == nil {
		ClearRouteResolutionSelector()
		return
	}
	installedRouteResolutionSelector.Store(&routeResolutionSelectorHolder{selectRoute: selector})
}

func ClearRouteResolutionSelector() {
	installedRouteResolutionSelector.Store(nil)
}

func publishRouteResolution(
	metadata *C.Metadata,
	originalAdapter string,
	rule C.Rule,
	currentMode TunnelMode,
	specialProxy string,
) RouteResolution {
	resolution := newRouteResolution(metadata, originalAdapter, rule, currentMode, specialProxy)
	if metadata != nil {
		metadata.RouteResolutionKind = string(resolution.Kind)
		metadata.RouteResolutionMode = resolution.Mode
		metadata.RouteOriginalAdapter = resolution.OriginalAdapter
		metadata.RouteRuleFingerprint = resolution.RuleFingerprint
	}
	holder := installedRouteResolutionObserver.Load()
	if holder == nil || holder.observe == nil {
		return resolution
	}
	func() {
		defer func() {
			_ = recover()
		}()
		holder.observe(resolution)
	}()
	return resolution
}

func applyRouteResolutionSelection(
	metadata *C.Metadata,
	original C.Proxy,
	resolution RouteResolution,
) C.Proxy {
	if original == nil {
		return nil
	}
	holder := installedRouteResolutionSelector.Load()
	if holder == nil || holder.selectRoute == nil {
		return original
	}
	selection := func() (selected RouteResolutionSelection) {
		defer func() {
			if recover() != nil {
				selected = RouteResolutionSelection{}
			}
		}()
		return holder.selectRoute(resolution)
	}()
	if selection.Adapter == "" || selection.Adapter != strings.TrimSpace(selection.Adapter) ||
		selection.SnapshotGeneration == 0 ||
		!validRoutePlanSelectionSHA256(selection.PlanIdentitySHA256) {
		return original
	}
	if metadata != nil {
		metadata.RoutePlanRecommendedAdapter = selection.Adapter
		metadata.RoutePlanIdentity = selection.PlanIdentitySHA256
		metadata.RoutePlanGeneration = selection.SnapshotGeneration
	}
	if !selection.Enforce {
		return original
	}
	primary := original
	if selection.Adapter != original.Name() {
		configMux.RLock()
		candidate, exists := proxies[selection.Adapter]
		configMux.RUnlock()
		if !exists || candidate == nil || metadata != nil && metadata.NetWork == C.UDP && !candidate.SupportUDP() {
			return original
		}
		primary = candidate
		if metadata != nil {
			metadata.RoutePlanApplied = true
		}
	}
	if metadata == nil || metadata.NetWork != C.TCP || metadata.Type == C.INNER ||
		selection.SecondaryAdapter == "" ||
		selection.SecondaryAdapter != strings.TrimSpace(selection.SecondaryAdapter) ||
		selection.SecondaryAdapter == primary.Name() ||
		selection.HedgeDelayMS < 50 || selection.HedgeDelayMS > 2_000 {
		return primary
	}
	configMux.RLock()
	secondary, exists := proxies[selection.SecondaryAdapter]
	configMux.RUnlock()
	if !exists || secondary == nil {
		return primary
	}
	metadata.RoutePlanSecondaryAdapter = selection.SecondaryAdapter
	metadata.RoutePlanHedgeDelayMS = selection.HedgeDelayMS
	seen := map[string]struct{}{primary.Name(): {}, selection.SecondaryAdapter: {}}
	fallbackCapacity := len(selection.FallbackAdapters)
	if fallbackCapacity > 6 {
		fallbackCapacity = 6
	}
	fallbacks := make([]string, 0, fallbackCapacity)
	for _, name := range selection.FallbackAdapters {
		if len(fallbacks) == 6 || name == "" || name != strings.TrimSpace(name) {
			continue
		}
		if _, duplicate := seen[name]; duplicate {
			continue
		}
		configMux.RLock()
		fallback := proxies[name]
		configMux.RUnlock()
		if fallback == nil {
			continue
		}
		seen[name] = struct{}{}
		fallbacks = append(fallbacks, name)
	}
	metadata.RoutePlanFallbackAdapters = fallbacks
	return primary
}

func validRoutePlanSelectionSHA256(value string) bool {
	if len(value) != len("sha256:")+sha256.Size*2 || !strings.HasPrefix(value, "sha256:") {
		return false
	}
	raw := strings.TrimPrefix(value, "sha256:")
	if raw != strings.ToLower(raw) {
		return false
	}
	_, err := hex.DecodeString(raw)
	return err == nil
}

func newRouteResolution(
	metadata *C.Metadata,
	originalAdapter string,
	rule C.Rule,
	currentMode TunnelMode,
	specialProxy string,
) RouteResolution {
	kind := RouteResolutionUnmatched
	ruleType := ""
	rulePayload := ""
	ruleAdapter := ""
	switch {
	case specialProxy != "":
		kind = RouteResolutionSpecialProxy
	case currentMode == Direct || currentMode == Global:
		kind = RouteResolutionEngineMode
	case rule != nil && rule.RuleType() == C.MATCH:
		kind = RouteResolutionProfileFallback
	case rule != nil:
		kind = RouteResolutionConcreteRule
	}
	if rule != nil {
		ruleType = rule.RuleType().String()
		rulePayload = rule.Payload()
		ruleAdapter = rule.Adapter()
	}
	host := ""
	network := "invalid"
	destinationIP := ""
	destinationPort := uint16(0)
	if metadata != nil {
		host = metadata.RuleHost()
		network = metadata.NetWork.String()
		destinationPort = metadata.DstPort
		if metadata.DstIP.IsValid() {
			destinationIP = metadata.DstIP.Unmap().String()
		}
	}
	fingerprint := routeResolutionFingerprint(
		string(kind),
		currentMode.String(),
		ruleType,
		rulePayload,
		ruleAdapter,
		originalAdapter,
		specialProxy,
	)
	return RouteResolution{
		DestinationIP:   destinationIP,
		DestinationPort: destinationPort,
		Host:            host,
		Kind:            kind,
		Mode:            currentMode.String(),
		Network:         network,
		OriginalAdapter: originalAdapter,
		RuleFingerprint: fingerprint,
		RuleType:        ruleType,
		SchemaVersion:   RouteResolutionSchemaVersion,
	}
}

func routeResolutionFingerprint(parts ...string) string {
	digest := sha256.New()
	for _, part := range parts {
		_, _ = digest.Write([]byte(part))
		_, _ = digest.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(digest.Sum(nil))
}
