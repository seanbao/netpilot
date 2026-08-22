// Package routing owns NetPilot's one canonical adaptive-routing model.
//
// Legacy RuntimePolicy and RuleOverlay values are accepted only at the compile
// boundary while persisted/control contracts migrate. Rankers and executors
// must consume CanonicalPolicySpec and PathGraph instead of branching on a
// built-in policy identity or legacy strategy name.
package routing

import (
	"errors"

	"github.com/seanbao/netpilot/internal/model"
)

const (
	PathGraphSchemaVersion       uint32 = 1
	CanonicalPolicySchemaVersion uint32 = 2

	MaxPathGraphRoots          = 8_193
	MaxPathGraphMembers        = 16_384
	MaxPathNameBytes           = 512
	MaxPolicyPaths             = model.MaxRuntimePolicyPaths
	MaxCanonicalPathGraphBytes = 4 * 1024 * 1024
	MaxCanonicalPolicyBytes    = 1024 * 1024
	PolicyWeightScale          = 10_000
	MaxPolicyTTLSeconds        = 365 * 24 * 60 * 60
	MaxPolicyProbeTimeoutMS    = 120_000
	MaxPolicyFailureThreshold  = 1_000
	MaxThroughputSampleBytes   = 1 << 40
)

var (
	ErrInvalidPathGraph = errors.New("adaptive routing: path graph is invalid")
	ErrGraphCapacity    = errors.New("adaptive routing: path graph capacity exceeded")
	ErrGraphFence       = errors.New("adaptive routing: path graph fence mismatch")
	ErrInvalidPolicy    = errors.New("adaptive routing: canonical policy is invalid")
	ErrPolicyCapacity   = errors.New("adaptive routing: canonical policy capacity exceeded")
)

type PathType string

const (
	PathTypeDirect     PathType = "direct"
	PathTypeProxyGroup PathType = "proxy_group"
	PathTypeNode       PathType = "node"

	// Standalone nodes retain the data-plane node vocabulary. The alias names
	// their graph ownership without creating a second executable path type.
	PathTypeStandaloneNode = PathTypeNode
)

type ProfileIdentity struct {
	ContentSHA256 string `json:"content_sha256"`
	ID            string `json:"id"`
}

// BoundPathRef cannot be reused after either Profile content or graph
// generation changes. Repeating the fence on each path makes accidental
// extraction from a snapshot fail closed instead of becoming an unbound name.
type BoundPathRef struct {
	GraphGeneration      uint64   `json:"graph_generation"`
	Name                 string   `json:"name,omitempty"`
	ProfileContentSHA256 string   `json:"profile_content_sha256"`
	ProfileID            string   `json:"profile_id"`
	Type                 PathType `json:"type"`
}

type PathGraphRoot struct {
	Members []BoundPathRef `json:"members"`
	Path    BoundPathRef   `json:"path"`
}

type PathGraph struct {
	Generation      uint64          `json:"generation"`
	ProfileIdentity ProfileIdentity `json:"profile_identity"`
	Roots           []PathGraphRoot `json:"roots"`
	SchemaVersion   uint32          `json:"schema_version"`
}

type PolicyWeights struct {
	Availability   uint16 `json:"availability"`
	ConnectLatency uint16 `json:"connect_latency"`
	JitterLoss     uint16 `json:"jitter_loss"`
	MeteredCost    uint16 `json:"metered_cost"`
	Stability      uint16 `json:"stability"`
	Throughput     uint16 `json:"throughput"`
}

type ProbeBudget struct {
	ExpectedOutcome        string `json:"expected_outcome"`
	FailureThreshold       uint16 `json:"failure_threshold"`
	MaxConcurrent          uint8  `json:"max_concurrent"`
	MaxPerMinute           uint16 `json:"max_per_minute"`
	MinimumThroughputBytes uint64 `json:"minimum_throughput_bytes"`
	TimeoutMS              uint32 `json:"timeout_ms"`
}

type FallbackPermissions struct {
	AllowDirect        bool `json:"allow_direct"`
	AllowHedge         bool `json:"allow_hedge"`
	AllowProxy         bool `json:"allow_proxy"`
	AllowReactiveProbe bool `json:"allow_reactive_probe"`
}

// CanonicalPolicySpec contains behavior parameters only. It deliberately has
// no built-in ID, display name, mode, or legacy strategy enum.
type CanonicalPolicySpec struct {
	AdaptiveScope       AdaptiveScope        `json:"adaptive_scope"`
	AllowedPaths        []BoundPathRef       `json:"allowed_paths"`
	EnforcementMode     RouteEnforcementMode `json:"enforcement_mode"`
	FallbackPermissions FallbackPermissions  `json:"fallback_permissions"`
	ForbiddenPaths      []BoundPathRef       `json:"forbidden_paths"`
	GraphGeneration     uint64               `json:"graph_generation"`
	HedgeDelayMS        uint32               `json:"hedge_delay_ms"`
	HysteresisBPS       uint16               `json:"hysteresis_bps"`
	MaxParallelAttempts uint8                `json:"max_parallel_attempts"`
	MinimumHealthBPS    uint16               `json:"minimum_health_bps"`
	OptimizationEnabled bool                 `json:"optimization_enabled"`
	PlanTTLSeconds      uint32               `json:"plan_ttl_seconds"`
	PreferenceOrder     []BoundPathRef       `json:"preference_order"`
	ProbeBudget         ProbeBudget          `json:"probe_budget"`
	ProfileIdentity     ProfileIdentity      `json:"profile_identity"`
	SchemaVersion       uint32               `json:"schema_version"`
	SwitchPenaltyBPS    uint16               `json:"switch_penalty_bps"`
	Weights             PolicyWeights        `json:"weights"`
}
