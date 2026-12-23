package routing

import (
	"errors"
	"fmt"
)

// TargetFailureQUICInitialTimeout is reserved for Core-admitted scoped UDP receipts.
const TargetFailureQUICInitialTimeout = "quic_initial_timeout"

// Legacy receipts only measured stream age and bytes. Keep them readable for
// the original evidence ledger, but never use them as proof of failure.
const TargetFailureZeroDownloadStall = "zero_download_stall"

// TargetFailureTCPResponseTimeout requires the original socket's private
// timeout receipt after a complete, response-bearing TLS opening flight.
const TargetFailureTCPResponseTimeout = "tcp_response_timeout"

const (
	TargetEvidenceSchemaVersion uint32 = 1
	MaxTargetEvidenceEntries           = 256
	MaxTargetEvidencePerEntry          = 16
	MaxTargetEvidenceBatch             = 256
)

var (
	ErrInvalidTargetEvidence = errors.New("adaptive routing: invalid target evidence")
	ErrTargetEvidenceFence   = errors.New("adaptive routing: target evidence identity or epoch mismatch")
	// The exact identity was validated but a newer bounded history has
	// already passed this event. Retrying it cannot restore its position.
	ErrTargetEvidenceSuperseded = fmt.Errorf("%w: observation already compacted", ErrTargetEvidenceFence)
	ErrTargetEvidenceClock      = errors.New("adaptive routing: target evidence clock moved backwards")
	ErrTargetEvidenceCapacity   = errors.New("adaptive routing: target evidence capacity exceeded")
)

// TargetEvidenceScope is independent of telemetry revisions. The graph digest
// must change when provider/node contents change, even if a display name does not.
type TargetEvidenceScope struct {
	Profile               ProfileIdentity `json:"profile"`
	ConfigurationRevision string          `json:"configuration_revision"`
	PolicySHA256          string          `json:"policy_sha256"`
	PathGraphSHA256       string          `json:"path_graph_sha256"`
	NetworkContextID      string          `json:"network_context_id"`
	DNSContextID          string          `json:"dns_context_id"`
}

type TargetEvidenceLimits struct {
	// MaxEntries counts distinct target×path pairs, across all protocol layers.
	MaxEntries uint16 `json:"max_entries"`
	// EventsPerEntry is the combined history budget for one target×path pair.
	EventsPerEntry   uint16 `json:"events_per_entry"`
	TTLMS            int64  `json:"ttl_ms"`
	FailureThreshold uint16 `json:"failure_threshold"`
	CooldownMS       int64  `json:"cooldown_ms"`
}

func DefaultTargetEvidenceLimits() TargetEvidenceLimits {
	return TargetEvidenceLimits{MaxEntries: 256, EventsPerEntry: 16, TTLMS: 300_000, FailureThreshold: 2, CooldownMS: 30_000}
}

type TargetEvidenceLevel string

const (
	TargetEvidenceDNS           TargetEvidenceLevel = "dns"
	TargetEvidenceDial          TargetEvidenceLevel = "dial"
	TargetEvidenceBidirectional TargetEvidenceLevel = "bidirectional"
	TargetEvidenceTLS           TargetEvidenceLevel = "tls"
	TargetEvidenceHTTP          TargetEvidenceLevel = "http"
	TargetEvidenceApplication   TargetEvidenceLevel = "application"
)

type TargetEvidenceSource string

const (
	TargetEvidencePassive     TargetEvidenceSource = "passive"
	TargetEvidenceActiveProbe TargetEvidenceSource = "active_probe"
	TargetEvidenceAppFeedback TargetEvidenceSource = "application_feedback"
)

type TargetEvidenceOutcome string

const (
	TargetEvidenceSuccess   TargetEvidenceOutcome = "success"
	TargetEvidenceFailure   TargetEvidenceOutcome = "failure"
	TargetEvidenceUnknown   TargetEvidenceOutcome = "unknown"
	TargetEvidenceCancelled TargetEvidenceOutcome = "cancelled"
)

// VerificationID is an opaque check/task contract, not a URL. Distinct HTTP
// resources or application tasks cannot share a fact merely because their
// destination host and port are equal. DNS checks likewise name their contract.
type TargetEvidenceKey struct {
	Target         TargetIdentity      `json:"target"`
	Path           BoundPathRef        `json:"path"`
	Level          TargetEvidenceLevel `json:"level"`
	VerificationID string              `json:"verification_id,omitempty"`
}

type TargetObservation struct {
	Key                TargetEvidenceKey     `json:"key"`
	Target             TargetDescriptor      `json:"target"`
	Scope              TargetEvidenceScope   `json:"scope"`
	ScopeEpoch         uint64                `json:"scope_epoch"`
	TargetEpoch        uint64                `json:"target_epoch"`
	PlanGeneration     uint64                `json:"plan_generation"`
	PlanIdentitySHA256 string                `json:"plan_identity_sha256"`
	CoreAdmission      TargetColdAdmission   `json:"core_admission"`
	RequestID          string                `json:"request_id"`
	AttemptID          string                `json:"attempt_id"`
	ArtifactSHA256     string                `json:"artifact_sha256"`
	Source             TargetEvidenceSource  `json:"source"`
	Outcome            TargetEvidenceOutcome `json:"outcome"`
	FailureCode        string                `json:"failure_code,omitempty"`
	ConfidenceBPS      uint16                `json:"confidence_bps"`
	StartedAtUnixMS    int64                 `json:"started_at_unix_ms"`
	ObservedAtUnixMS   int64                 `json:"observed_at_unix_ms"`
	ValidUntilUnixMS   int64                 `json:"valid_until_unix_ms"`
	LatencyMS          uint32                `json:"latency_ms"`
}

// TargetColdAdmission is Core's separate admission fact. Producer TargetEpoch
// and event times remain unchanged; an epoch-zero receipt is never rewritten
// into a receipt supposedly emitted under the subsequently issued target plan.
type TargetColdAdmission struct {
	TargetEpoch              uint64 `json:"target_epoch"`
	SourcePlanIdentitySHA256 string `json:"source_plan_identity_sha256"`
	SourcePlanGeneration     uint64 `json:"source_plan_generation"`
	AdmittedAtUnixMS         int64  `json:"admitted_at_unix_ms"`
}

type TargetEvidenceState string

const (
	TargetEvidenceUnconfirmed TargetEvidenceState = "unconfirmed"
	TargetEvidenceAvailable   TargetEvidenceState = "available"
	TargetEvidenceDegraded    TargetEvidenceState = "degraded"
	TargetEvidenceCooling     TargetEvidenceState = "cooling"
)

// A summary is a fact about exactly one key, never a global node-health score
// or an assertion about a stronger protocol layer. Rank integration is owned by
// the existing Core planner, outside this reducer.
type TargetEvidenceSummary struct {
	State               TargetEvidenceState `json:"state"`
	SuccessCount        uint16              `json:"success_count"`
	FailureCount        uint16              `json:"failure_count"`
	UnknownCount        uint16              `json:"unknown_count"`
	CancelledCount      uint16              `json:"cancelled_count"`
	ConsecutiveFailures uint16              `json:"consecutive_failures"`
	ConfidenceBPS       uint16              `json:"confidence_bps"`
	LatencyP50MS        uint32              `json:"latency_p50_ms"`
	LastObservedUnixMS  int64               `json:"last_observed_unix_ms"`
	CooldownUntilUnixMS int64               `json:"cooldown_until_unix_ms"`
	ValidUntilUnixMS    int64               `json:"valid_until_unix_ms"`
}

type TargetEvidenceRecord struct {
	Key                  TargetEvidenceKey     `json:"key"`
	TargetEpoch          uint64                `json:"target_epoch"`
	DiscardThroughUnixMS int64                 `json:"discard_through_unix_ms"`
	Events               []TargetObservation   `json:"events"`
	Summary              TargetEvidenceSummary `json:"summary"`
}

// Leases double as bounded clear tombstones. Re-admitting an evicted target
// allocates a never-reused epoch; unregistered/old receipts cannot recreate it.
type TargetEvidenceLease struct {
	Target         TargetIdentity `json:"target"`
	Epoch          uint64         `json:"epoch"`
	IssuedAtUnixMS int64          `json:"issued_at_unix_ms"`
	LastUsedUnixMS int64          `json:"last_used_unix_ms"`
}

type TargetEvidenceSnapshot struct {
	SchemaVersion    uint32                 `json:"schema_version"`
	Scope            TargetEvidenceScope    `json:"scope"`
	ScopeEpoch       uint64                 `json:"scope_epoch"`
	NextTargetEpoch  uint64                 `json:"next_target_epoch"`
	ObservedAtUnixMS int64                  `json:"observed_at_unix_ms"`
	Limits           TargetEvidenceLimits   `json:"limits"`
	Paths            []BoundPathRef         `json:"paths"`
	Leases           []TargetEvidenceLease  `json:"leases"`
	Records          []TargetEvidenceRecord `json:"records"`
}

type ReduceTargetEvidenceInput struct {
	Previous   TargetEvidenceSnapshot
	Scope      TargetEvidenceScope
	ScopeEpoch uint64
	NowUnixMS  int64
	Events     []TargetObservation
}

type TargetEvidenceQuery struct {
	Scope       TargetEvidenceScope
	ScopeEpoch  uint64
	TargetEpoch uint64
	Key         TargetEvidenceKey
	NowUnixMS   int64
}
