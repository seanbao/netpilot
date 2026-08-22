package appservice

import (
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

type RuntimeTargetPlanRequest struct {
	ProfileID            string
	ExpectedStateVersion model.StateVersion
	NetworkContext       *model.RuntimeNetworkContextObservation
	NowUnixMS            int64
	// ArtifactSHA256 is the actual applied runtime configuration identity,
	// supplied by the Host from its successful production apply receipt.
	ArtifactSHA256 string
}

// RuntimeTargetEvent is a typed copy of the native dial-observer contract.
// Core validates and normalizes these raw facts. In particular, TargetEpoch=0
// and nanosecond producer timestamps must survive transport unchanged.
// Rule type/provider fields are original Native match diagnostics; an empty
// value stays unrecorded rather than being inferred from a later catalogue.
type RuntimeTargetEvent struct {
	OrdinaryObservation               *RuntimeOrdinaryTargetObservationMetadata `json:"ordinary_observation,omitempty"`
	TransferTrialIdentitySHA256       string                                    `json:"transfer_trial_identity_sha256,omitempty"`
	PersistentRecordID                string                                    `json:"persistent_record_id,omitempty"`
	PersistentRecordRevision          uint64                                    `json:"persistent_record_revision,omitempty"`
	PersistentExecutionIdentitySHA256 string                                    `json:"persistent_execution_identity_sha256,omitempty"`
	PersistentRoutesEpoch             uint64                                    `json:"persistent_routes_epoch,omitempty"`

	RouteSelectionKind               string   `json:"route_selection_kind,omitempty"`
	TemporaryRecordID                string   `json:"temporary_record_id,omitempty"`
	TemporaryRecordRevision          uint64   `json:"temporary_record_revision,omitempty"`
	TemporaryExecutionIdentitySHA256 string   `json:"temporary_execution_identity_sha256,omitempty"`
	TemporaryRoutesEpoch             uint64   `json:"temporary_routes_epoch,omitempty"`
	CatalogIdentitySHA256            string   `json:"catalog_identity_sha256,omitempty"`
	TemplateIdentitySHA256           string   `json:"template_identity_sha256,omitempty"`
	RuleSpace                        string   `json:"rule_space,omitempty"`
	RuleIndex                        uint32   `json:"rule_index,omitempty"`
	RuleIndexKnown                   bool     `json:"rule_index_known,omitempty"`
	NativeEpoch                      uint64   `json:"native_epoch,omitempty"`
	RuleRevision                     string   `json:"rule_revision,omitempty"`
	ProxyRevision                    string   `json:"proxy_revision,omitempty"`
	OwnerEpoch                       string   `json:"owner_epoch"`
	SchemaVersion                    uint32   `json:"schema_version"`
	AttemptID                        string   `json:"attempt_id"`
	Stage                            string   `json:"stage"`
	Host                             string   `json:"host,omitempty"`
	HostSource                       string   `json:"host_source,omitempty"`
	HostConfidence                   string   `json:"host_confidence,omitempty"`
	DNSValidUntilUnixMS              int64    `json:"dns_valid_until_unix_ms,omitempty"`
	OriginalIP                       string   `json:"original_ip,omitempty"`
	DestinationIsFakeIP              bool     `json:"destination_is_fake_ip,omitempty"`
	DestinationIP                    string   `json:"destination_ip,omitempty"`
	DestinationPort                  uint16   `json:"destination_port"`
	Transport                        string   `json:"transport"`
	InboundType                      string   `json:"inbound_type"`
	ResolutionKind                   string   `json:"resolution_kind,omitempty"`
	ResolutionMode                   string   `json:"resolution_mode,omitempty"`
	RuleFingerprint                  string   `json:"rule_fingerprint,omitempty"`
	RuleType                         string   `json:"rule_type,omitempty"`
	RuleProviderName                 string   `json:"rule_provider_name,omitempty"`
	RuleProviderRevision             string   `json:"rule_provider_revision,omitempty"`
	OriginalAdapter                  string   `json:"original_adapter,omitempty"`
	PlanIdentity                     string   `json:"plan_identity,omitempty"`
	PlanGeneration                   uint64   `json:"plan_generation"`
	TargetScopeIdentity              string   `json:"target_scope_identity,omitempty"`
	TargetScopeEpoch                 uint64   `json:"target_scope_epoch"`
	TargetEpoch                      uint64   `json:"target_epoch"`
	CandidateAdapter                 string   `json:"candidate_adapter"`
	ActualAdapter                    string   `json:"actual_adapter,omitempty"`
	AdapterChain                     []string `json:"adapter_chain,omitempty"`
	StartedUnixNS                    int64    `json:"started_unix_ns"`
	ObservedUnixNS                   int64    `json:"observed_unix_ns"`
	EndedUnixNS                      int64    `json:"ended_unix_ns,omitempty"`
	ElapsedNS                        int64    `json:"elapsed_ns,omitempty"`
	DialOutcome                      string   `json:"dial_outcome"`
	FailureKind                      string   `json:"failure_kind,omitempty"`
	ContextState                     string   `json:"context_state,omitempty"`
	Disposition                      string   `json:"disposition,omitempty"`
	CancellationReason               string   `json:"cancellation_reason,omitempty"`
	ConnectionCloseRequested         bool     `json:"connection_close_requested,omitempty"`
	CloseFailureKind                 string   `json:"close_failure_kind,omitempty"`
	IdentityOmitted                  bool     `json:"identity_omitted,omitempty"`
}

type RuntimeTargetReportRequest struct {
	ExpectedOwnerEpoch string
	ProfileID          string
	NetworkContext     *model.RuntimeNetworkContextObservation
	ArtifactSHA256     string
	NowUnixMS          int64
	Events             []RuntimeTargetEvent
}

type RuntimeTargetEventReceipt struct {
	AttemptID           string                  `json:"attempt_id"`
	Stage               string                  `json:"stage"`
	Disposition         string                  `json:"disposition"`
	ReasonCode          string                  `json:"reason_code,omitempty"`
	Target              *routing.TargetIdentity `json:"target,omitempty"`
	ProducerTargetEpoch uint64                  `json:"producer_target_epoch"`
	AcceptedTargetEpoch uint64                  `json:"accepted_target_epoch"`
}

type RuntimeTargetReportResult struct {
	AcceptedCount         uint32                      `json:"accepted_count"`
	DuplicateCount        uint32                      `json:"duplicate_count"`
	IgnoredCount          uint32                      `json:"ignored_count"`
	RejectedCount         uint32                      `json:"rejected_count"`
	Receipts              []RuntimeTargetEventReceipt `json:"receipts"`
	SourceStateVersion    model.StateVersion          `json:"source_state_version"`
	ConfigurationRevision string                      `json:"configuration_revision"`
	ScopeIdentitySHA256   string                      `json:"scope_identity_sha256"`
	ScopeEpoch            uint64                      `json:"scope_epoch"`
}

type RuntimeTargetReadRequest struct {
	ProfileID      string
	NetworkContext *model.RuntimeNetworkContextObservation
	NowUnixMS      int64
}

type RuntimeTargetReadResult struct {
	ObservationOnly         bool                            `json:"observation_only,omitempty"`
	ObservationSourceSHA256 string                          `json:"observation_source_sha256,omitempty"`
	SourceStateVersion      model.StateVersion              `json:"source_state_version"`
	ConfigurationRevision   string                          `json:"configuration_revision"`
	ScopeIdentitySHA256     string                          `json:"scope_identity_sha256"`
	ScopeEpoch              uint64                          `json:"scope_epoch"`
	Learning                *routing.TargetEvidenceSnapshot `json:"learning,omitempty"`
	RecentEvents            []RuntimeTargetEvent            `json:"recent_events"`
}

type RuntimeTargetClearRequest struct {
	ObservationOnly                 bool
	ExpectedObservationSourceSHA256 string
	ExpectedStateVersion            model.StateVersion
	ProfileID                       string
	NetworkContext                  *model.RuntimeNetworkContextObservation
	ExpectedConfigurationRevision   string
	ExpectedScopeEpoch              uint64
	ExpectedTargetEpoch             uint64
	Target                          routing.TargetIdentity
	NowUnixMS                       int64
}
