package appservice

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"golang.org/x/net/publicsuffix"
)

// Extra plans exist only for a monitor read. They are leaves in request
// order, never a second source of policy or a persisted decision.
type RuntimePathPlanResult struct {
	Additional  []RuntimePathPlanResult
	MatchKey    model.RuntimeMatchKey
	ProbePolicy model.RuntimeProbePolicy
	RoutePlan   *routing.RoutePlan
	Source      string
}

// One immutable policy input per matched rule, local to this read. Different
// hosts still have distinct match keys and go through Rank independently.
type runtimePlanInput struct {
	prepared routing.PreparedRankContext
	network  routing.NetworkContext
	health   routing.PathHealthSnapshot
	probe    model.RuntimeProbePolicy
	source   string
}

const MaxRuntimePlanAdditionalHosts = 16

// PlanRuntimePath consumes one authoritative state, network observation and
// clock. A monitor may include the hosts of a single close batch alongside
// its empty-host policy read. Nothing is cached across calls or generations.
func PlanRuntimePath(req model.RuntimePathPlanRequest, additionalHosts ...string) (RuntimePathPlanResult, error) {
	config := req.RuntimeConfig
	if len(additionalHosts) > MaxRuntimePlanAdditionalHosts || len(additionalHosts) > 0 && (config == nil || req.Host != "") {
		return RuntimePathPlanResult{}, fmt.Errorf("runtime planner: invalid companion batch")
	}
	if config == nil {
		return RuntimePathPlanResult{
			MatchKey:    runtimeMatchKeyForHost(req.Host),
			ProbePolicy: runtimeProbePolicy(nil),
			Source:      "available_paths",
		}, nil
	}
	if config.Profile == nil || config.Profile.ID != config.ProfileID ||
		config.RuntimePolicy.ProfileID != config.ProfileID ||
		config.StateVersion.ValidateCommitted() != nil || req.NowUnixMS <= 0 {
		return RuntimePathPlanResult{}, fmt.Errorf("runtime planner: authoritative Profile, policy, version, or clock is invalid")
	}

	graph, err := routing.BuildPathGraph(config.Profile, runtimeProfileGraphGeneration(config.Profile.ContentSHA256))
	if err != nil {
		return RuntimePathPlanResult{}, fmt.Errorf("runtime planner: build PathGraph: %w", err)
	}
	// Pointer identity is local to config.RuleOverlays, including nil for the
	// profile default. Equal-looking rules must not share compiled inputs.
	var inputs map[*model.RuleOverlay]*runtimePlanInput
	if len(additionalHosts) > 0 {
		inputs = make(map[*model.RuleOverlay]*runtimePlanInput)
	}
	planFor := func(host string) (RuntimePathPlanResult, error) {
		overlay := firstRuntimeOverlay(config.RuleOverlays, host)
		match := runtimeMatchKeyForHost(host)
		if overlay != nil {
			match = model.RuntimeMatchKey{Kind: strings.ToUpper(strings.TrimSpace(overlay.Kind)), Value: strings.TrimSpace(overlay.Value)}
		}
		in := inputs[overlay]
		if in == nil {
			input, err := prepareRuntimePlanInput(req, graph, overlay)
			if err != nil {
				return RuntimePathPlanResult{}, err
			}
			in = &input
			if inputs != nil {
				inputs[overlay] = in
			}
		}
		plan, err := routing.Rank(routing.RankInput{
			Flow:   routing.FlowContext{MatchKey: routing.RouteMatchKey{Kind: match.Kind, Value: match.Value}},
			Health: in.health, Network: in.network, NowUnixMS: req.NowUnixMS,
			PlanGeneration: config.StateVersion.Generation, Prepared: in.prepared,
		})
		if err != nil {
			return RuntimePathPlanResult{}, fmt.Errorf("runtime planner: Rank: %w", err)
		}
		return RuntimePathPlanResult{RoutePlan: &plan, Source: in.source, MatchKey: match, ProbePolicy: in.probe}, nil
	}
	root, err := planFor(req.Host)
	if err != nil || len(additionalHosts) == 0 {
		return root, err
	}
	root.Additional = make([]RuntimePathPlanResult, len(additionalHosts))
	for i, h := range additionalHosts {
		item, err := planFor(h)
		if err != nil {
			return RuntimePathPlanResult{}, err
		}
		root.Additional[i] = item
	}
	return root, nil
}

func prepareRuntimePlanInput(req model.RuntimePathPlanRequest, graph routing.PathGraph, overlay *model.RuleOverlay) (runtimePlanInput, error) {
	config := req.RuntimeConfig
	legacyPolicy := config.RuntimePolicy
	source := "runtime_policy"
	if overlay != nil {
		source = "rule_overlay"
		if overlay.FixedPath != nil {
			source = "rule_overlay_fixed"
		}
	} else if !legacyPolicy.Enabled {
		source = "available_paths"
		legacyPolicy.CandidatePaths = model.DefaultPolicyPaths(config.AvailablePaths)
	}
	spec, err := runtimeCanonicalPolicy(config.Profile, graph, legacyPolicy, overlay)
	if err != nil {
		return runtimePlanInput{}, fmt.Errorf("runtime planner: compile CanonicalPolicySpec: %w", err)
	}
	prepared, err := routing.PrepareRankContext(graph, spec)
	if err != nil {
		return runtimePlanInput{}, fmt.Errorf("runtime planner: prepare Rank input: %w", err)
	}
	policySHA256, err := routing.CanonicalPolicySHA256(spec)
	if err != nil {
		return runtimePlanInput{}, fmt.Errorf("runtime planner: hash CanonicalPolicySpec: %w", err)
	}
	network, err := runtimeRankNetworkContext(config, policySHA256, req.NetworkContext)
	if err != nil {
		return runtimePlanInput{}, err
	}
	health, err := runtimePathHealthSnapshot(spec, network, config.MetricSamples, req.NowUnixMS)
	if err != nil {
		return runtimePlanInput{}, fmt.Errorf("runtime planner: reduce PathHealth: %w", err)
	}
	return runtimePlanInput{source: source, prepared: prepared, network: network, health: health,
		probe: runtimeProbePolicyFromCanonical(config.RuntimePolicy, spec)}, nil
}

func runtimeUnobservedContextID(config *model.RuntimeConfig) string {
	digest := sha256.Sum256([]byte(strings.Join([]string{
		"network-context-unobserved-v2",
		config.ProfileID,
		config.Profile.ContentSHA256,
	}, "\x00")))
	return "unobserved:" + hex.EncodeToString(digest[:16])
}

func runtimeRankNetworkContext(
	config *model.RuntimeConfig,
	policySHA256 string,
	observation *model.RuntimeNetworkContextObservation,
) (routing.NetworkContext, error) {
	if observation == nil {
		return routing.NetworkContext{
			Generation:           1,
			IPv4Available:        true,
			IPv6Available:        true,
			OpaqueID:             runtimeUnobservedContextID(config),
			PolicySHA256:         policySHA256,
			ProfileContentSHA256: config.Profile.ContentSHA256,
			Transport:            routing.NetworkTransportOther,
		}, nil
	}
	if observation.AndroidNetworkGeneration == 0 || observation.Revision == 0 ||
		observation.DNSEpoch == 0 || observation.RouteEpoch == 0 ||
		observation.StableUnderlaySHA256 != "" && !validConfigurationRevision(observation.StableUnderlaySHA256) ||
		!observation.IPv4Available && !observation.IPv6Available {
		return routing.NetworkContext{}, fmt.Errorf("runtime planner: NetworkContext observation is invalid")
	}
	var transport routing.NetworkTransport
	switch observation.Transport {
	case "wifi":
		transport = routing.NetworkTransportWiFi
	case "ethernet":
		transport = routing.NetworkTransportEthernet
	case "cellular":
		transport = routing.NetworkTransportCellular
	case "other":
		transport = routing.NetworkTransportOther
	default:
		return routing.NetworkContext{}, fmt.Errorf("runtime planner: NetworkContext transport is invalid")
	}
	identity := []string{
		"network-context-v2",
		config.Profile.ContentSHA256,
		strconv.FormatUint(observation.AndroidNetworkGeneration, 10),
		strconv.FormatUint(observation.Revision, 10),
		observation.Transport,
		strconv.FormatBool(observation.Metered),
		strconv.FormatBool(observation.IPv4Available),
		strconv.FormatBool(observation.IPv6Available),
		strconv.FormatUint(observation.DNSEpoch, 10),
		strconv.FormatUint(observation.RouteEpoch, 10),
	}
	if observation.StableUnderlaySHA256 != "" {
		identity = append(identity, observation.StableUnderlaySHA256)
	}
	digest := sha256.Sum256([]byte(strings.Join(identity, "\x00")))
	return routing.NetworkContext{
		StableUnderlaySHA256:     observation.StableUnderlaySHA256,
		AndroidNetworkGeneration: observation.AndroidNetworkGeneration,
		DNSEpoch:                 observation.DNSEpoch,
		Generation:               observation.Revision,
		IPv4Available:            observation.IPv4Available,
		IPv6Available:            observation.IPv6Available,
		Metered:                  observation.Metered,
		OpaqueID:                 "network:" + hex.EncodeToString(digest[:16]),
		PolicySHA256:             policySHA256,
		ProfileContentSHA256:     config.Profile.ContentSHA256,
		RouteEpoch:               observation.RouteEpoch,
		Transport:                transport,
	}, nil
}

// runtimeProfileGraphGeneration is stable for equivalent Profile content and
// changes whenever the content fence changes. It deliberately does not reuse
// global Core StateVersion, which also advances for unrelated runtime writes.
func runtimeProfileGraphGeneration(contentSHA256 string) uint64 {
	digest := sha256.Sum256([]byte(contentSHA256))
	generation := binary.BigEndian.Uint64(digest[:8])
	if generation == 0 {
		return 1
	}
	return generation
}

func runtimeProbePolicyFromCanonical(
	legacy model.RuntimePolicy,
	spec routing.CanonicalPolicySpec,
) model.RuntimeProbePolicy {
	threshold := min(max(int(spec.ProbeBudget.FailureThreshold), 1), 10)
	timeout := min(max(int(spec.ProbeBudget.TimeoutMS), 1000), 30000)
	return model.RuntimeProbePolicy{
		Enabled:          spec.OptimizationEnabled && runtimeAutomaticRoutingState().GrantsAutomaticRouting(),
		LogLevel:         normalizeRuntimeLogLevel(legacy.LogLevel),
		SuspectThreshold: threshold,
		ProbeTimeoutMS:   timeout,
		ProbeExpected:    spec.ProbeBudget.ExpectedOutcome,
	}
}

func runtimeProbePolicy(config *model.RuntimeConfig) model.RuntimeProbePolicy {
	policy := model.RuntimePolicy{Enabled: true}
	if config != nil {
		policy = config.RuntimePolicy
	}
	threshold := policy.SuspectThreshold
	if threshold <= 0 {
		threshold = 2
	}
	threshold = min(max(threshold, 1), 10)
	timeout := policy.ProbeTimeoutMS
	if timeout <= 0 {
		timeout = 5000
	}
	timeout = min(max(timeout, 1000), 30000)
	expected := strings.TrimSpace(policy.ProbeExpected)
	if expected == "" {
		expected = "auto"
	}
	return model.RuntimeProbePolicy{
		Enabled:          policy.Enabled && runtimeAutomaticRoutingState().GrantsAutomaticRouting(),
		LogLevel:         normalizeRuntimeLogLevel(policy.LogLevel),
		SuspectThreshold: threshold,
		ProbeTimeoutMS:   timeout,
		ProbeExpected:    expected,
	}
}

func firstRuntimeOverlay(overlays []model.RuleOverlay, host string) *model.RuleOverlay {
	for index := range overlays {
		overlay := &overlays[index]
		if overlay.Enabled && runtimeOverlayMatchesHost(*overlay, host) {
			return overlay
		}
	}
	return nil
}

func runtimeOverlayMatchesHost(overlay model.RuleOverlay, host string) bool {
	kind := strings.ToUpper(strings.TrimSpace(overlay.Kind))
	value := normalizeRuntimeHost(overlay.Value)
	host = normalizeRuntimeHost(host)
	if kind == "MATCH" {
		return true
	}
	if value == "" || host == "" {
		return false
	}
	switch kind {
	case "DOMAIN":
		return host == value
	case "DOMAIN-SUFFIX":
		return domainHasSuffix(host, value)
	case "DOMAIN-KEYWORD":
		return strings.Contains(host, value)
	case "IP-CIDR", "IP-CIDR6":
		return cidrContainsValue(value, host)
	default:
		return false
	}
}

func runtimeMatchKeyForHost(host string) model.RuntimeMatchKey {
	normalized := normalizeRuntimeHost(host)
	if normalized == "" {
		return model.RuntimeMatchKey{Kind: "MATCH"}
	}
	if address, err := netip.ParseAddr(normalized); err == nil {
		bits := address.BitLen()
		kind := "IP-CIDR"
		if bits == 128 {
			kind = "IP-CIDR6"
		}
		return model.RuntimeMatchKey{Kind: kind, Value: address.String() + "/" + intString(bits)}
	}
	suffix := runtimeDomainSuffix(normalized)
	kind := "DOMAIN-SUFFIX"
	if suffix == normalized {
		kind = "DOMAIN"
	}
	return model.RuntimeMatchKey{Kind: kind, Value: suffix}
}

func runtimeDomainSuffix(host string) string {
	host = normalizeRuntimeHost(host)
	registrable, err := registrableRuntimeDomain(host)
	if err != nil {
		return host
	}
	return registrable
}

func registrableRuntimeDomain(host string) (string, error) {
	return publicsuffix.EffectiveTLDPlusOne(host)
}

func normalizeRuntimeHost(value string) string {
	return strings.ToLower(strings.Trim(strings.TrimSpace(value), "[]."))
}

func cloneRuntimePaths(paths []model.PathRef) []model.PathRef {
	return append([]model.PathRef(nil), paths...)
}

func intString(value int) string {
	if value == 32 {
		return "32"
	}
	return "128"
}
