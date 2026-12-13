package routing

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// These identities name already-qualified capture-local branches, never YAML
// proxy names. This projection carries no permission, proxy reference or
// execution capability; only the native consumer can rejoin an opaque branch.
type ScopedNativeRankCandidate struct {
	Identity  string
	Direction string // direct or proxy
	// Optional stable semantics from the trusted actual native branch. This is
	// descriptive evidence identity, never execution permission or a proxy name.
	// Old records without it cannot be matched across runtime incarnations.
	SemanticSHA256 string `json:",omitempty"`
}

// ScopedNativeCandidatePath is the one projection shared by scoped Rank and
// the target-evidence reducer. It is a key, never a global proxy lookup or
// permission. Native must independently rejoin the retained branch.
func ScopedNativeCandidatePath(profile ProfileIdentity, generation uint64, candidate ScopedNativeRankCandidate) (BoundPathRef, error) {
	if generation == 0 || !validProfileIdentity(profile.ID, profile.ContentSHA256) || candidate.Identity == "" ||
		len(candidate.Identity) > MaxPathNameBytes || candidate.Identity != strings.TrimSpace(candidate.Identity) || !utf8.ValidString(candidate.Identity) {
		return BoundPathRef{}, ErrInvalidRankInput
	}
	path := BoundPathRef{ProfileID: profile.ID, ProfileContentSHA256: profile.ContentSHA256, GraphGeneration: generation}
	switch candidate.Direction {
	case "direct":
		path.Type = PathTypeDirect
	case "proxy":
		path.Type = PathTypeNode
		hash := sha256.Sum256([]byte(candidate.Identity))
		path.Name = "native-" + hex.EncodeToString(hash[:])
	default:
		return BoundPathRef{}, ErrInvalidRankInput
	}
	return path, nil
}

type ScopedNativeRankHealth struct {
	Identity string
	Health   PathHealth // Path must be zero; ContextID/evidence are not rewritten.
}

type ScopedNativeRankInput struct {
	ShortExplorationIdentity string
	SpeedPriors              []SpeedPriorPair
	NowUnixMS                int64
	ValidUntilUnixMS         int64 // Fixed admitted scope/branch deadline, never renewed here.
	Network                  NetworkContext
	MatchKey                 RouteMatchKey
	ColdOriginalIdentity     string
	OriginalGroup            []string // Qualified branches rooted in the original group, including DIRECT if it is a member.
	// Set only for an actual MATCH occurrence with proxy-to-DIRECT consent.
	ProfileFallbackProtocol      TargetProtocol
	Health                       []ScopedNativeRankHealth
	HealthObservedAtUnixMS       int64
	HealthValidUntilUnixMS       int64
	RequireIPv4, RequireIPv6     bool
	TransferComparison           *TargetTransferComparison
	TransferTrialPreference      *TransferTrialPreference
	TransferCollectionPreference *TransferCollectionPreference
	// This is a projection of a separately authenticated actual scoped adoption,
	// not permission or a display-name selection. Rank still checks its full
	// graph, policy, match key, network and original time fence.
	PreviousRoutePlan *RoutePlan
}

type ScopedNativeRankResult struct {
	SpeedPriorPairs                   []int `json:"-"`
	strongExactFrom, strongExactUntil int64
	Plan                              RoutePlan
	OrderedCandidateIdentities        []string
}

// Prepared outside the native selector. Private paths are only keys for the
// one Rank pipeline; no executor may look them up in the global proxy map.
type ScopedNativeRanker struct {
	prepared   PreparedRankContext
	paths      map[string]BoundPathRef
	ids        map[BoundPathRef]string
	generation uint64
}

func PrepareScopedNativeRank(profile ProfileIdentity, generation uint64, behavior CanonicalPolicySpec, candidates []ScopedNativeRankCandidate) (*ScopedNativeRanker, error) {
	return prepareScopedNativeRank(profile, generation, behavior, candidates, false)
}

// PrepareScopedNativeTLSHelloRank retains canonical parallelism only for a
// grant-qualified TCP occurrence. Ordinary scoped and UDP projections are serial.
func PrepareScopedNativeTLSHelloRank(profile ProfileIdentity, generation uint64, behavior CanonicalPolicySpec, candidates []ScopedNativeRankCandidate) (*ScopedNativeRanker, error) {
	return prepareScopedNativeRank(profile, generation, behavior, candidates, true)
}

func prepareScopedNativeRank(profile ProfileIdentity, generation uint64, behavior CanonicalPolicySpec, candidates []ScopedNativeRankCandidate, tlsRace bool) (*ScopedNativeRanker, error) {
	if generation == 0 || !validProfileIdentity(profile.ID, profile.ContentSHA256) || len(candidates) == 0 || len(candidates) > MaxPolicyPaths {
		return nil, ErrInvalidRankInput
	}
	r := &ScopedNativeRanker{paths: make(map[string]BoundPathRef, len(candidates)), ids: make(map[BoundPathRef]string, len(candidates)), generation: generation}
	bind := func(kind PathType, name string) BoundPathRef {
		return BoundPathRef{Type: kind, Name: name, ProfileID: profile.ID, ProfileContentSHA256: profile.ContentSHA256, GraphGeneration: generation}
	}
	direct := bind(PathTypeDirect, "")
	graph := PathGraph{SchemaVersion: PathGraphSchemaVersion, Generation: generation, ProfileIdentity: profile,
		Roots: []PathGraphRoot{{Path: direct, Members: []BoundPathRef{}}}}
	allowDirect, allowProxy := false, false
	for _, candidate := range candidates {
		if candidate.Identity == "" || len(candidate.Identity) > MaxPathNameBytes || candidate.Identity != strings.TrimSpace(candidate.Identity) || !utf8.ValidString(candidate.Identity) {
			return nil, ErrInvalidRankInput
		}
		if _, duplicate := r.paths[candidate.Identity]; duplicate {
			return nil, ErrInvalidRankInput
		}
		path, err := ScopedNativeCandidatePath(profile, generation, candidate)
		if err != nil {
			return nil, err
		}
		switch candidate.Direction {
		case "direct":
			// The canonical graph has one DIRECT identity. Do not conflate two
			// distinct native direct branches or silently choose one for them.
			if allowDirect {
				return nil, ErrInvalidRankInput
			}
			allowDirect = true
		case "proxy":
			allowProxy = true
			graph.Roots = append(graph.Roots, PathGraphRoot{Path: path, Members: []BoundPathRef{}})
		default:
			return nil, ErrInvalidRankInput
		}
		if _, collision := r.ids[path]; collision {
			return nil, ErrInvalidRankInput
		}
		r.paths[candidate.Identity], r.ids[path] = path, candidate.Identity
	}
	sort.Slice(graph.Roots[1:], func(i, j int) bool { return boundPathKey(graph.Roots[i+1].Path) < boundPathKey(graph.Roots[j+1].Path) })
	allowed := make([]BoundPathRef, 0, len(r.paths))
	for _, root := range graph.Roots {
		if _, admitted := r.ids[root.Path]; admitted {
			allowed = append(allowed, root.Path)
		}
	}
	// Reuse behavior parameters, but never the old global candidate pool or its
	// fixed-path identity. Rank owns the secondary and its calibrated delay.
	// A single eligible path always produces a serial plan.
	spec := behavior
	spec.SchemaVersion, spec.ProfileIdentity, spec.GraphGeneration = CanonicalPolicySchemaVersion, profile, generation
	spec.AllowedPaths, spec.ForbiddenPaths = allowed, []BoundPathRef{}
	spec.PreferenceOrder = append([]BoundPathRef{}, allowed...)
	spec.AdaptiveScope, spec.EnforcementMode = AdaptiveScopeAllRules, RouteEnforcementEnforce
	spec.MaxParallelAttempts = 1
	spec.FallbackPermissions = FallbackPermissions{AllowDirect: allowDirect, AllowProxy: allowProxy}
	if tlsRace && len(allowed) >= 2 && behavior.MaxParallelAttempts == 2 && behavior.FallbackPermissions.AllowHedge {
		spec.MaxParallelAttempts = 2
		spec.FallbackPermissions.AllowHedge = true
	}
	prepared, err := PrepareRankContext(graph, spec)
	if err != nil {
		return nil, err
	}
	prepared.scopedNative = true
	r.prepared = prepared
	return r, nil
}

func (r *ScopedNativeRanker) Rank(input ScopedNativeRankInput) (ScopedNativeRankResult, error) {
	if r == nil || !r.prepared.ready || input.ValidUntilUnixMS <= input.NowUnixMS || len(input.Health) > MaxPolicyPaths ||
		input.Network.ProfileContentSHA256 != r.prepared.graph.ProfileIdentity.ContentSHA256 {
		return ScopedNativeRankResult{}, ErrRankFence
	}
	network := input.Network
	// The projection changes the policy hash, not the observed network/DNS
	// identity. Evidence ContextID is validated against that unchanged identity.
	network.PolicySHA256 = r.prepared.policySHA256
	flow := FlowContext{MatchKey: input.MatchKey, RequireIPv4: input.RequireIPv4, RequireIPv6: input.RequireIPv6}
	var cold *BoundPathRef
	if input.ColdOriginalIdentity != "" {
		path, found := r.paths[input.ColdOriginalIdentity]
		if !found || len(input.Health) != 0 {
			return ScopedNativeRankResult{}, ErrRankFence
		}
		cold = &path
		flow.MatchKey = RouteMatchKey{Kind: RouteMatchKindColdOriginal}
	}
	health := PathHealthSnapshot{ContextID: network.OpaqueID, ObservedAtUnixMS: input.HealthObservedAtUnixMS,
		ValidUntilUnixMS: input.ValidUntilUnixMS, Paths: make([]PathHealth, 0, len(input.Health))}
	if input.HealthValidUntilUnixMS > 0 {
		health.ValidUntilUnixMS = min(health.ValidUntilUnixMS, input.HealthValidUntilUnixMS)
	} else if input.HealthValidUntilUnixMS < 0 {
		return ScopedNativeRankResult{}, ErrRankFence
	}
	for _, value := range input.Health {
		path, found := r.paths[value.Identity]
		if !found || value.Health.Path != (BoundPathRef{}) {
			return ScopedNativeRankResult{}, ErrRankFence
		}
		row := value.Health
		row.Path = path
		health.Paths = append(health.Paths, row)
	}
	previous := input.PreviousRoutePlan
	if input.TransferComparison != nil || input.TransferTrialPreference != nil || input.TransferCollectionPreference != nil {
		previous = nil // Dedicated qualified transfer lanes retain precedence.
	}
	var speed speedPriorDecision
	var members []BoundPathRef
	for _, id := range input.OriginalGroup {
		path, found := r.paths[id]
		if !found {
			return ScopedNativeRankResult{}, ErrRankFence
		}
		members = append(members, path)
	}
	var short *BoundPathRef
	if input.ShortExplorationIdentity != "" {
		path, ok := r.paths[input.ShortExplorationIdentity]
		if !ok {
			return ScopedNativeRankResult{}, ErrRankFence
		}
		short = &path
	}
	plan, err := rank(RankInput{SpeedPriors: input.SpeedPriors, Prepared: r.prepared, Network: network, Flow: flow, Health: health, ColdOriginalPath: cold, PreviousRoutePlan: previous,
		NowUnixMS: input.NowUnixMS, PlanGeneration: r.generation, TransferComparison: input.TransferComparison,
		TransferTrialPreference: input.TransferTrialPreference, TransferCollectionPreference: input.TransferCollectionPreference}, &speed, members, input.ProfileFallbackProtocol, short)
	if err != nil {
		return ScopedNativeRankResult{}, err
	}
	result := ScopedNativeRankResult{Plan: plan, OrderedCandidateIdentities: make([]string, 0, len(plan.OrderedCandidates))}
	result.SpeedPriorPairs = speed.pairs
	if plan.ReasonCode == RoutePlanReasonTargetTransfer || speed.decisiveLiveBaseline {
		result.strongExactFrom = input.NowUnixMS
		result.strongExactUntil = plan.ValidUntilUnixMS
	} else if plan.Secondary != nil && speed.raceStrongExactUntil > input.NowUnixMS {
		result.strongExactFrom = input.NowUnixMS
		result.strongExactUntil = min(plan.ValidUntilUnixMS, speed.raceStrongExactUntil)
	} else if speed.tier == SpeedPriorTarget && speed.winner == plan.Primary {
		result.strongExactFrom = input.NowUnixMS
		result.strongExactUntil = min(plan.ValidUntilUnixMS, speed.observed+6*60*60*1000)
	}
	for _, path := range plan.OrderedCandidates {
		id, found := r.ids[path]
		if !found {
			return ScopedNativeRankResult{}, fmt.Errorf("%w: scoped candidate projection changed", ErrRankFence)
		}
		result.OrderedCandidateIdentities = append(result.OrderedCandidateIdentities, id)
	}
	return result, nil
}

// InitialTLSRaceHasShortExchangeLead checks the two actors that would first
// run in parallel. A third actor can only replace a failed transport.
func (r ScopedNativeRankResult) InitialTLSRaceHasShortExchangeLead(health []ScopedNativeRankHealth) bool {
	if len(r.OrderedCandidateIdentities) < 2 {
		return false
	}
	waiting := func(identity string) uint32 {
		for _, candidate := range health {
			h := candidate.Health
			if candidate.Identity == identity && h.hasShortExchangeTiming() {
				return h.ShortExchangeWaitingP50MS
			}
		}
		return 0
	}
	primary := waiting(r.OrderedCandidateIdentities[0])
	secondary := waiting(r.OrderedCandidateIdentities[1])
	return primary > 0 && secondary > primary && secondary-primary >= minimumHedgeDelayMS
}

// StrongL1 reports an exact decisive comparison at the supplied time. The
// ticket owner must still verify the original live selection and its fences.
func (r ScopedNativeRankResult) StrongL1(now int64) bool {
	return r.strongExactFrom > 0 && now >= r.strongExactFrom && now < r.strongExactUntil
}
