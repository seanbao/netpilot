package appservice

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"sort"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// rankLegacyDecisionPath keeps DecisionCache as a temporary persistence and
// compiler projection while removing its independent decision engine. All
// scores, ordering, sticky behavior, and fallback now come from routing.Rank.
func rankLegacyDecisionPath(
	profile *model.Profile,
	profileID string,
	policy model.RuntimePolicy,
	stats map[string]pathStats,
	previous *model.DecisionCache,
	matchKind string,
	matchValue string,
	nowUnixSeconds int64,
) (model.PathRef, string, bool) {
	profile, candidates := legacyRankProfile(profile, profileID, policy.CandidatePaths, stats)
	if profile == nil || len(candidates) == 0 {
		return model.PathRef{}, "", false
	}
	policy.ProfileID = profile.ID
	policy.CandidatePaths = candidates
	graph, err := routing.BuildPathGraph(
		profile,
		runtimeProfileGraphGeneration(profile.ContentSHA256),
	)
	if err != nil {
		return model.PathRef{}, "", false
	}
	spec, err := routing.CompileCanonicalPolicy(routing.PolicyCompileInput{
		Graph:         graph,
		RuntimePolicy: policy,
	})
	if err != nil {
		return model.PathRef{}, "", false
	}
	prepared, err := routing.PrepareRankContext(graph, spec)
	if err != nil {
		return model.PathRef{}, "", false
	}
	policySHA256, err := routing.CanonicalPolicySHA256(spec)
	if err != nil {
		return model.PathRef{}, "", false
	}
	contextID := "legacy-learning:" + shortHash([]byte(strings.Join([]string{
		profile.ContentSHA256,
		policySHA256,
		matchKind,
		matchValue,
	}, "\x00")))
	nowUnixMS := nowUnixSeconds * 1_000
	if nowUnixSeconds <= 0 || nowUnixSeconds > math.MaxInt64/1_000 {
		nowUnixMS = 1_000
	}
	health := routing.PathHealthSnapshot{
		ContextID:        contextID,
		ObservedAtUnixMS: nowUnixMS,
		Paths:            make([]routing.PathHealth, 0, len(stats)),
	}
	observedPaths := make([]routing.BoundPathRef, 0, len(stats))
	for _, path := range spec.AllowedPaths {
		stat, exists := stats[pathKey(model.PathRef{Type: string(path.Type), Name: path.Name})]
		if !exists {
			continue
		}
		observedPaths = append(observedPaths, path)
		state := routing.PathHealthUnhealthy
		if stat.isHealthy(policy.SuspectThreshold) {
			state = routing.PathHealthHealthy
		}
		availability := ratioBPS(stat.success, stat.total)
		if state == routing.PathHealthHealthy && availability < spec.MinimumHealthBPS {
			availability = spec.MinimumHealthBPS
		}
		health.Paths = append(health.Paths, routing.PathHealth{
			AvailabilityConfidenceBPS: availability,
			ConnectLatencyP50MS:       boundedUint32(stat.avgLatency()),
			ConnectLatencyP95MS:       boundedUint32(stat.avgLatency()),
			ConsecutiveFailures:       boundedUint16(stat.recentFailures),
			ContextID:                 contextID,
			EvidenceCount:             boundedUint32(stat.total),
			LastObservedUnixMS:        boundedUnixMS(stat.latestRecordedAt),
			Path:                      path,
			State:                     state,
			ThroughputEWMABPS:         boundedHealthThroughput(stat.avgThroughput()),
		})
	}
	network := routing.NetworkContext{
		Generation:           1,
		IPv4Available:        true,
		IPv6Available:        true,
		OpaqueID:             contextID,
		PolicySHA256:         policySHA256,
		ProfileContentSHA256: profile.ContentSHA256,
		Transport:            routing.NetworkTransportOther,
	}
	matchKind = strings.ToUpper(strings.TrimSpace(matchKind))
	matchValue = strings.TrimSpace(matchValue)
	if matchKind == "" {
		matchKind = "MATCH"
	}
	input := routing.RankInput{
		Flow: routing.FlowContext{
			AllowedPaths: observedPaths,
			MatchKey:     routing.RouteMatchKey{Kind: matchKind, Value: matchValue},
		},
		Health:         health,
		Network:        network,
		NowUnixMS:      nowUnixMS,
		PlanGeneration: 1,
		Prepared:       prepared,
	}
	if previous != nil {
		input.PreviousRoutePlan = legacyPreviousRoutePlan(
			graph,
			spec,
			policySHA256,
			contextID,
			input.Flow.MatchKey,
			previous.SelectedPath,
			nowUnixMS,
		)
	}
	plan, err := routing.Rank(input)
	if err != nil {
		return model.PathRef{}, "", false
	}
	return model.PathRef{Type: string(plan.Primary.Type), Name: plan.Primary.Name}, string(plan.ReasonCode), true
}

func legacyRankProfile(
	profile *model.Profile,
	profileID string,
	candidates []model.PathRef,
	stats map[string]pathStats,
) (*model.Profile, []model.PathRef) {
	if profile != nil {
		if len(candidates) == 0 {
			for _, stat := range stats {
				candidates = append(candidates, stat.path)
			}
			sort.Slice(candidates, func(i, j int) bool { return pathKey(candidates[i]) < pathKey(candidates[j]) })
		} else {
			candidates = append([]model.PathRef(nil), candidates...)
		}
		return profile, candidates
	}
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		profileID = "legacy-runtime"
	}
	if len(candidates) == 0 {
		for _, stat := range stats {
			candidates = append(candidates, stat.path)
		}
		sort.Slice(candidates, func(i, j int) bool { return pathKey(candidates[i]) < pathKey(candidates[j]) })
	} else {
		candidates = append([]model.PathRef(nil), candidates...)
	}
	seen := make(map[string]struct{}, len(candidates))
	canonicalKeys := make([]string, 0, len(candidates))
	synthetic := &model.Profile{ID: profileID}
	unique := candidates[:0]
	for _, path := range candidates {
		key := pathKey(path)
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		canonicalKeys = append(canonicalKeys, key)
		unique = append(unique, path)
		switch path.Type {
		case "direct":
		case "proxy_group":
			synthetic.ProxyGroups = append(synthetic.ProxyGroups, model.ProxyGroup{Name: path.Name})
		case "node":
			synthetic.Nodes = append(synthetic.Nodes, model.Node{DisplayName: path.Name})
		default:
			return nil, nil
		}
	}
	sort.Strings(canonicalKeys)
	digest := sha256.Sum256([]byte(profileID + "\x00" + strings.Join(canonicalKeys, "\x00")))
	synthetic.ContentSHA256 = "sha256:" + hex.EncodeToString(digest[:])
	return synthetic, unique
}

func legacyPreviousRoutePlan(
	graph routing.PathGraph,
	spec routing.CanonicalPolicySpec,
	policySHA256 string,
	contextID string,
	match routing.RouteMatchKey,
	selected model.PathRef,
	nowUnixMS int64,
) *routing.RoutePlan {
	var primary routing.BoundPathRef
	ordered := make([]routing.BoundPathRef, 0, min(len(spec.PreferenceOrder), routing.MaxRoutePlanCandidates))
	for _, path := range spec.PreferenceOrder {
		if string(path.Type) == selected.Type && path.Name == selected.Name {
			primary = path
			ordered = append(ordered, path)
			break
		}
	}
	if primary.ProfileID == "" {
		return nil
	}
	for _, path := range spec.PreferenceOrder {
		if path != primary && len(ordered) < routing.MaxRoutePlanCandidates {
			ordered = append(ordered, path)
		}
	}
	graphSHA256, err := routing.PathGraphSHA256(graph)
	if err != nil {
		return nil
	}
	validUntil := nowUnixMS + int64(spec.PlanTTLSeconds)*1_000
	return &routing.RoutePlan{
		EligibleCandidateCount: uint16(len(spec.AllowedPaths)),
		Generation:             1,
		GraphGeneration:        graph.Generation,
		GraphSHA256:            graphSHA256,
		MatchKey:               match,
		NetworkContextID:       contextID,
		OrderedCandidates:      ordered,
		PolicySHA256:           policySHA256,
		Primary:                primary,
		ReasonCode:             routing.RoutePlanReasonWeightedScore,
		SchemaVersion:          routing.RoutePlanSchemaVersion,
		ValidUntilUnixMS:       validUntil,
	}
}

func ratioBPS(numerator int64, denominator int64) uint16 {
	if numerator <= 0 || denominator <= 0 {
		return 0
	}
	if numerator >= denominator {
		return routing.PolicyWeightScale
	}
	return uint16(numerator * routing.PolicyWeightScale / denominator)
}

func boundedUint32(value int64) uint32 {
	if value <= 0 {
		return 0
	}
	if value > math.MaxUint32 {
		return math.MaxUint32
	}
	return uint32(value)
}

func boundedUint16(value int64) uint16 {
	if value <= 0 {
		return 0
	}
	if value > math.MaxUint16 {
		return math.MaxUint16
	}
	return uint16(value)
}

func boundedHealthThroughput(value int64) uint64 {
	if value <= 0 {
		return 0
	}
	if uint64(value) > routing.MaxHealthThroughputBPS {
		return routing.MaxHealthThroughputBPS
	}
	return uint64(value)
}

func boundedUnixMS(seconds int64) int64 {
	if seconds <= 0 {
		return 0
	}
	if seconds > math.MaxInt64/1_000 {
		return math.MaxInt64
	}
	return seconds * 1_000
}
