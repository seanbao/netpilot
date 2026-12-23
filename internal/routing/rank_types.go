package routing

import "errors"

const (
	RoutePlanSchemaVersion uint32 = 1
	MaxRoutePlanCandidates        = 8
	MaxRoutePlanBytes             = 256 * 1024
	MaxRouteMatchTextBytes        = 2_048
	MaxHealthThroughputBPS        = 1 << 50
	// This control-plane decision key is never a matched rule or target key.
	RouteMatchKindColdOriginal = "COLD_ORIGINAL"
)

var (
	ErrInvalidRankInput = errors.New("adaptive routing: Rank input is invalid")
	ErrRankFence        = errors.New("adaptive routing: Rank input fence mismatch")
	ErrNoEligiblePath   = errors.New("adaptive routing: no eligible path")
	ErrInvalidRoutePlan = errors.New("adaptive routing: RoutePlan is invalid")
)

type RouteMatchKey struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

type FlowContext struct {
	AllowedPaths   []BoundPathRef `json:"allowed_paths"`
	ForbiddenPaths []BoundPathRef `json:"forbidden_paths"`
	MatchKey       RouteMatchKey  `json:"match_key"`
	// Required destination families. A proxy's transport to its server may
	// use another family; these fields do not describe that transport.
	RequireIPv4 bool `json:"require_ipv4"`
	RequireIPv6 bool `json:"require_ipv6"`
}

type NetworkTransport string

const (
	NetworkTransportWiFi     NetworkTransport = "wifi"
	NetworkTransportEthernet NetworkTransport = "ethernet"
	NetworkTransportCellular NetworkTransport = "cellular"
	NetworkTransportOther    NetworkTransport = "other"
)

type NetworkContext struct {
	StableUnderlaySHA256     string           `json:"stable_underlay_sha256,omitempty"`
	AndroidNetworkGeneration uint64           `json:"android_network_generation"`
	DNSEpoch                 uint64           `json:"dns_epoch"`
	Generation               uint64           `json:"generation"`
	IPv4Available            bool             `json:"ipv4_available"`
	IPv6Available            bool             `json:"ipv6_available"`
	Metered                  bool             `json:"metered"`
	OpaqueID                 string           `json:"opaque_context_id"`
	PolicySHA256             string           `json:"policy_sha256"`
	ProfileContentSHA256     string           `json:"profile_content_sha256"`
	RouteEpoch               uint64           `json:"route_epoch"`
	Transport                NetworkTransport `json:"transport"`
}

type PathHealthState string

const (
	PathHealthUnknown     PathHealthState = "unknown"
	PathHealthWarming     PathHealthState = "warming"
	PathHealthHealthy     PathHealthState = "healthy"
	PathHealthDegraded    PathHealthState = "degraded"
	PathHealthUnhealthy   PathHealthState = "unhealthy"
	PathHealthQuarantined PathHealthState = "quarantined"
)

type PathHealth struct {
	AvailabilityConfidenceBPS uint16          `json:"availability_confidence_bps"`
	CircuitOpenUntilUnixMS    int64           `json:"circuit_open_until_unix_ms"`
	ConnectLatencyP50MS       uint32          `json:"connect_latency_p50_ms"`
	ConnectLatencyP95MS       uint32          `json:"connect_latency_p95_ms"`
	ProxySetupLatencyP50MS    uint32          `json:"proxy_setup_latency_p50_ms,omitempty"`
	ProxySetupSampleCount     uint32          `json:"proxy_setup_sample_count,omitempty"`
	ResponseStartWaitingP50MS uint32          `json:"response_start_waiting_p50_ms,omitempty"`
	ResponseStartSampleCount  uint32          `json:"response_start_sample_count,omitempty"`
	Initial64KiBWaitingP50MS  uint32          `json:"initial_64_kib_waiting_p50_ms,omitempty"`
	Initial64KiBSampleCount   uint32          `json:"initial_64_kib_sample_count,omitempty"`
	Initial512KiBWaitingP50MS uint32          `json:"initial_512_kib_waiting_p50_ms,omitempty"`
	Initial512KiBSampleCount  uint32          `json:"initial_512_kib_sample_count,omitempty"`
	ShortExchangeWaitingP50MS uint32          `json:"short_exchange_waiting_p50_ms,omitempty"`
	ShortExchangeSampleCount  uint32          `json:"short_exchange_sample_count,omitempty"`
	ConsecutiveFailures       uint16          `json:"consecutive_failures"`
	ContextID                 string          `json:"context_id"`
	EvidenceCount             uint32          `json:"evidence_count"`
	JitterMS                  uint32          `json:"jitter_ms"`
	LastObservedUnixMS        int64           `json:"last_observed_unix_ms"`
	LossRateBPS               uint16          `json:"loss_rate_bps"`
	MeteredCostBPS            uint16          `json:"metered_cost_bps"`
	Path                      BoundPathRef    `json:"path"`
	State                     PathHealthState `json:"state"`
	ThroughputEWMABPS         uint64          `json:"throughput_ewma_bps"`
}

type PathHealthSnapshot struct {
	ContextID        string       `json:"context_id"`
	ObservedAtUnixMS int64        `json:"observed_at_unix_ms"`
	Paths            []PathHealth `json:"paths"`
	// ValidUntilUnixMS is the next evidence transition, which may precede the
	// freshest sample's TTL when the aggregate contains differently aged inputs.
	ValidUntilUnixMS int64 `json:"valid_until_unix_ms,omitempty"`
}

type RoutePlanReasonCode string

const (
	RoutePlanReasonShortExploration         RoutePlanReasonCode = "short_connection_exploration"
	RoutePlanReasonPostHelloReply           RoutePlanReasonCode = "post_hello_reply_preferred"
	RoutePlanReasonInteractionHistory       RoutePlanReasonCode = "interaction_history_preferred"
	RoutePlanReasonFixedPath                RoutePlanReasonCode = "fixed_path"
	RoutePlanReasonOnlyEligible             RoutePlanReasonCode = "only_eligible_path"
	RoutePlanReasonWeightedScore            RoutePlanReasonCode = "highest_weighted_score"
	RoutePlanReasonPreferenceTieBreak       RoutePlanReasonCode = "preference_tie_break"
	RoutePlanReasonPreviousHysteresis       RoutePlanReasonCode = "previous_plan_hysteresis"
	RoutePlanReasonOriginalPreferred        RoutePlanReasonCode = "original_rule_preferred"
	RoutePlanReasonTargetTransfer           RoutePlanReasonCode = "target_transfer_preferred"
	RoutePlanReasonTransferConsistency      RoutePlanReasonCode = "transfer_consistency_preferred"
	RoutePlanReasonTransferBaselineRetained RoutePlanReasonCode = "transfer_baseline_retained"
	RoutePlanReasonTransferTrial            RoutePlanReasonCode = "transfer_trial_collecting"
	RoutePlanReasonTransferCollection       RoutePlanReasonCode = "transfer_baseline_collecting"
	RoutePlanReasonTransferTrialEnded       RoutePlanReasonCode = "transfer_trial_ended"
)

type RoutePlan struct {
	ConfidenceBPS          uint16              `json:"confidence_bps"`
	EligibleCandidateCount uint16              `json:"eligible_candidate_count"`
	Generation             uint64              `json:"generation"`
	GraphGeneration        uint64              `json:"graph_generation"`
	GraphSHA256            string              `json:"graph_sha256"`
	HedgeDelayMS           uint32              `json:"hedge_delay_ms"`
	MatchKey               RouteMatchKey       `json:"match_key"`
	NetworkContextID       string              `json:"network_context_id"`
	OrderedCandidates      []BoundPathRef      `json:"ordered_candidates"`
	PolicySHA256           string              `json:"policy_sha256"`
	Primary                BoundPathRef        `json:"primary"`
	ReasonCode             RoutePlanReasonCode `json:"reason_code"`
	SchemaVersion          uint32              `json:"schema_version"`
	Secondary              *BoundPathRef       `json:"secondary,omitempty"`
	ValidUntilUnixMS       int64               `json:"valid_until_unix_ms"`
}

// PreparedRankContext is the immutable, validated part of RankInput. Profile
// parsing, canonical validation, SHA-256, and path indexes are performed once
// when a Core snapshot changes, never on the per-flow Rank fast path.
// Unexported fields prevent platform adapters from inventing a prepared value.
type PreparedRankContext struct {
	scopedNative bool
	allowed      []BoundPathRef
	forbidden    map[pathIdentity]struct{}
	graph        PathGraph
	graphPaths   map[pathIdentity]struct{}
	graphSHA256  string
	policy       CanonicalPolicySpec
	policySHA256 string
	preference   map[pathIdentity]int
	ready        bool
}

// SpeedPriorPair describes both sides of one sealed comparison after unique
// remapping into this native graph. Neither side supplies candidate authority.
type SpeedPriorTier string

const (
	SpeedPriorTarget      SpeedPriorTier = "target"
	SpeedPriorCNAME       SpeedPriorTier = "cname"
	SpeedPriorRegistrable SpeedPriorTier = "registrable"
	SpeedPriorPrefix      SpeedPriorTier = "prefix"
	SpeedPriorExit        SpeedPriorTier = "exit"
)

type SpeedPriorSide struct {
	Path         BoundPathRef
	Lower, Upper uint64
}
type SpeedPriorPair struct {
	Tier                  SpeedPriorTier
	Winner, Other         SpeedPriorSide
	ObservedMS, ExpiresMS int64
}

type speedPriorDecision struct {
	decisiveLiveBaseline bool
	raceStrongExactUntil int64
	recheckOnly          bool // No score or race veto. Only a tie between cold backups.
	tier                 SpeedPriorTier
	winner               BoundPathRef
	observed, until      int64
	pairs                []int
}

type RankInput struct {
	SpeedPriors []SpeedPriorPair `json:"-"`

	TransferComparison           *TargetTransferComparison
	TransferTrialPreference      *TransferTrialPreference
	TransferCollectionPreference *TransferCollectionPreference
	// ColdOriginalPath is only for all-rules cold templates, before target
	// evidence exists. It prefers an already eligible original rule outlet;
	// it never grants access to an excluded or unhealthy path. Hot target
	// decisions must leave it nil so target evidence can change the outlet.
	ColdOriginalPath  *BoundPathRef
	Flow              FlowContext
	Health            PathHealthSnapshot
	Network           NetworkContext
	NowUnixMS         int64
	PlanGeneration    uint64
	Prepared          PreparedRankContext
	PreviousRoutePlan *RoutePlan
}
