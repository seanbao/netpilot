package routing

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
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

// A live reply preference may only retain the measured endpoint
// against the exact stalled peer. Never displace a third winner.
type scopedShortPath struct {
	path      BoundPathRef
	against   *BoundPathRef
	source    *BoundPathRef // Serving path whose slow response paid for discovery.
	timeoutAt int64
	quiet     []BoundPathRef // Serial fallback order only. No score or health change.
}

// Per-decision hints on already admitted paths. None of these may change
// the shared policy, the candidate set or the applicable authorization.
type scopedRankOptions struct {
	arrival       map[BoundPathRef]uint32
	assessment    *deliveryAssessment
	fastOpening   bool
	quicOpening   bool
	interaction   *scopedShortPath
	originalGroup []BoundPathRef
	protocol      TargetProtocol
	tie           *scopedShortPath // UDP original, or the pair from a completed first TCP trial.
	short         *scopedShortPath
	challengers   []BoundPathRef
	crossGroup    bool
}

type ScopedNativeRankInput struct {
	// Reserved by the bounded, target-local opening batch. This may only
	// shorten an existing authorized MATCH TCP handshake, never add one.
	FastOpening bool
	// Transient comparable elapsed times, never health or persistent history.
	ArrivalCosts map[string]uint32
	// An independently qualified, exact-target comparison with the current
	// original. A sibling hint can only reorder BackupChallengers.
	InteractionWinner        string
	InteractionAgainst       string // The other branch in this exact comparison.
	FirstTrialWinner         string // Only breaks an otherwise equal TCP score with FirstTrialAgainst.
	FirstTrialAgainst        string
	PostHelloAgainst         string
	ShortExplorationIdentity string
	// A live MATCH,DIRECT comparison can put the waiting paths last if
	// its selected standby fails before sending any application data.
	QuietFallbackLast          []string
	ShortExplorationSource     string // Optional restriction on a live TCP measurement.
	ShortTimeoutAtUnixMS       int64  // Exact dial-timeout receipt for a single authorized review.
	CompareGroupAfterCrossover bool
	BackupChallengers          []string // Authorized MATCH siblings or backups for TLS comparison, or a cold UDP tie.
	SpeedPriors                []SpeedPriorPair
	NowUnixMS                  int64
	ValidUntilUnixMS           int64 // Fixed admitted scope/branch deadline, never renewed here.
	Network                    NetworkContext
	MatchKey                   RouteMatchKey
	ColdOriginalIdentity       string
	OriginalGroup              []string // Qualified branches rooted in the original group, including DIRECT if it is a member.
	// Set only for an actual MATCH occurrence with consent to compare directions.
	ProfileFallbackProtocol TargetProtocol
	// The native parser identified an Initial, before any packet is sent.
	// Only an unmeasured backup tie may change. No packet repeat authority.
	QUICOpening                  bool
	UDPOriginalIdentity          string // Warm tie only. Never a cold preference or a fixed path.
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

func (r ScopedNativeRankResult) ArrivalApplied() bool { return r.arrivalApplied }

type ScopedNativeRankResult struct {
	arrivalApplied                    bool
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
	spec.PreferenceOrder = slices.Clone(allowed)
	// The capture-local graph is canonically sorted, with DIRECT first.
	// Do not turn this representation into a direct-first user preference.
	// Project only the explicitly ordered directions on an availability-only
	// policy. No global path name or ungranted node enters the scoped graph.
	order := behavior.PreferenceOrder
	if allowDirect && allowProxy && behavior.Weights == (PolicyWeights{Availability: PolicyWeightScale}) &&
		len(order) > 1 && order[0].Type != PathTypeDirect && slices.ContainsFunc(order, func(v BoundPathRef) bool { return v.Type == PathTypeDirect }) {
		direct := spec.PreferenceOrder[0]
		copy(spec.PreferenceOrder, spec.PreferenceOrder[1:])
		spec.PreferenceOrder[len(spec.PreferenceOrder)-1] = direct
	}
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
	var short *scopedShortPath
	if input.ShortTimeoutAtUnixMS < 0 || input.ShortTimeoutAtUnixMS != 0 && input.ShortExplorationSource == "" {
		return ScopedNativeRankResult{}, ErrRankFence
	}
	if input.PostHelloAgainst != "" || input.ShortExplorationSource != "" {
		if input.ShortExplorationIdentity == "" || input.ProfileFallbackProtocol != TargetTCP ||
			input.PostHelloAgainst != "" && input.ShortExplorationSource != "" {
			return ScopedNativeRankResult{}, ErrRankFence
		}
	}
	if input.ShortExplorationIdentity != "" {
		path, ok := r.paths[input.ShortExplorationIdentity]
		if !ok {
			return ScopedNativeRankResult{}, ErrRankFence
		}
		short = &scopedShortPath{path: path, timeoutAt: input.ShortTimeoutAtUnixMS}
		if id := input.ShortExplorationSource; id != "" {
			source, found := r.paths[id]
			if !found || source == path {
				return ScopedNativeRankResult{}, ErrRankFence
			}
			short.source = &source
		}
		if id := input.PostHelloAgainst; id != "" {
			other, found := r.paths[id]
			if !found || other == path {
				return ScopedNativeRankResult{}, ErrRankFence
			}
			short.against = &other
		}
	}
	var challengers []BoundPathRef
	if len(input.QuietFallbackLast) != 0 {
		if short == nil || input.ProfileFallbackProtocol != TargetTCP || short.path.Type == PathTypeDirect ||
			short.against != nil || short.source != nil || len(input.QuietFallbackLast) >= MaxRoutePlanCandidates {
			return ScopedNativeRankResult{}, ErrRankFence
		}
		for i, id := range input.QuietFallbackLast {
			path, ok := r.paths[id]
			if !ok || path == short.path || (i == 0) != (path.Type == PathTypeDirect) || slices.Contains(short.quiet, path) {
				return ScopedNativeRankResult{}, ErrRankFence
			}
			short.quiet = append(short.quiet, path)
		}
	}
	for _, id := range input.BackupChallengers {
		path, ok := r.paths[id]
		if !ok || path.Type == PathTypeDirect || len(challengers) >= MaxRoutePlanCandidates {
			return ScopedNativeRankResult{}, ErrRankFence
		}
		challengers = append(challengers, path)
	}
	var assessment deliveryAssessment
	opts := scopedRankOptions{assessment: &assessment, crossGroup: input.CompareGroupAfterCrossover && input.ProfileFallbackProtocol == TargetTCP && cold == nil && len(input.Health) > 0 && r.prepared.policy.PrefersInteraction(), originalGroup: members, protocol: input.ProfileFallbackProtocol, short: short, challengers: challengers,
		fastOpening: input.FastOpening && r.prepared.policy.PrefersInteraction(),
		quicOpening: input.QUICOpening && cold != nil && input.ProfileFallbackProtocol == TargetUDP && r.prepared.policy.PrefersInteraction()}
	if id := input.InteractionWinner; id != "" {
		v, ok := r.paths[id]
		against := cold
		if input.InteractionAgainst != "" {
			peer, found := r.paths[input.InteractionAgainst]
			if !found || cold == nil && len(input.Health) == 0 || cold != nil && *cold != peer && *cold != v {
				return ScopedNativeRankResult{}, ErrRankFence
			}
			against = &peer
		}
		if !ok || against == nil || opts.protocol != TargetTCP || (v.Type == PathTypeDirect) == (against.Type == PathTypeDirect) ||
			len(input.SpeedPriors) != 0 || short != nil || input.TransferComparison != nil || input.TransferCollectionPreference != nil ||
			input.TransferTrialPreference != nil || previous != nil || !r.prepared.policy.PrefersInteraction() {
			return ScopedNativeRankResult{}, ErrRankFence
		}
		opts.interaction = &scopedShortPath{path: v, against: against}
	}
	if input.FirstTrialWinner != "" || input.FirstTrialAgainst != "" {
		winner, ok := r.paths[input.FirstTrialWinner]
		against, found := r.paths[input.FirstTrialAgainst]
		if !ok || !found || winner == against || opts.protocol != TargetTCP || cold != nil || previous != nil ||
			opts.interaction != nil || short != nil || len(input.SpeedPriors) != 0 || input.TransferComparison != nil ||
			input.TransferTrialPreference != nil || input.TransferCollectionPreference != nil || !r.prepared.policy.PrefersInteraction() {
			return ScopedNativeRankResult{}, ErrRankFence
		}
		opts.tie = &scopedShortPath{path: winner, against: &against}
	}
	if id := input.UDPOriginalIdentity; id != "" {
		path, ok := r.paths[id]
		if !ok || opts.protocol != TargetUDP || cold != nil || len(input.Health) == 0 {
			return ScopedNativeRankResult{}, ErrRankFence
		}
		opts.tie = &scopedShortPath{path: path}
	}
	if len(input.ArrivalCosts) >= 2 && opts.protocol == TargetTCP && cold == nil && len(input.SpeedPriors) == 0 && input.TransferComparison == nil && input.TransferTrialPreference == nil && input.TransferCollectionPreference == nil {
		opts.arrival = make(map[BoundPathRef]uint32, len(input.ArrivalCosts))
		for id, ms := range input.ArrivalCosts {
			path, ok := r.paths[id]
			if !ok || ms == 0 || ms > 3000 {
				return ScopedNativeRankResult{}, ErrRankFence
			}
			opts.arrival[path] = ms
		}
	}
	plan, err := rank(RankInput{SpeedPriors: input.SpeedPriors, Prepared: r.prepared, Network: network, Flow: flow, Health: health, ColdOriginalPath: cold, PreviousRoutePlan: previous,
		NowUnixMS: input.NowUnixMS, PlanGeneration: r.generation, TransferComparison: input.TransferComparison,
		TransferTrialPreference: input.TransferTrialPreference, TransferCollectionPreference: input.TransferCollectionPreference}, &speed, opts)
	if err != nil {
		return ScopedNativeRankResult{}, err
	}
	result := ScopedNativeRankResult{arrivalApplied: assessment.burst || assessment.partialBurst && opts.arrival[plan.Primary] > 0, Plan: plan, OrderedCandidateIdentities: make([]string, 0, len(plan.OrderedCandidates))}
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

// InitialTLSRaceHasMeasuredLead protects an established lead beyond the
// handshake on the two actors that would actually race.
func (r ScopedNativeRankResult) InitialTLSRaceHasMeasuredLead(health []ScopedNativeRankHealth) bool {
	if len(r.OrderedCandidateIdentities) < 2 {
		return false
	}
	var pair [2]PathHealth
	for _, candidate := range health {
		switch candidate.Identity {
		case r.OrderedCandidateIdentities[0]:
			pair[0] = candidate.Health
		case r.OrderedCandidateIdentities[1]:
			pair[1] = candidate.Health
		}
	}
	return measuredDeliveryLead(pair[0], pair[1])
}

// StrongL1 reports an exact decisive comparison at the supplied time. The
// ticket owner must still verify the original live selection and its fences.
func (r ScopedNativeRankResult) StrongL1(now int64) bool {
	return r.strongExactFrom > 0 && now >= r.strongExactFrom && now < r.strongExactUntil
}

// AllowsTimeoutReview checks only the rank-side state. The scoped
// learner must also validate the actual timeout and both delivery histories.
func (h PathHealth) AllowsTimeoutReview(at, now int64) bool {
	return at > 0 && now-at >= 60_000 && h.State == PathHealthDegraded && h.LastObservedUnixMS == at &&
		h.ConsecutiveFailures == 1 && h.CircuitOpenUntilUnixMS == 0 && h.EvidenceCount == 0 && h.AvailabilityConfidenceBPS == 0
}
