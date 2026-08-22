// Package dnsevidence validates bounded native DNS facts independently of
// routing paths. A DNS client error never becomes a node or business failure.
package dnsevidence

// Capture is the actual immutable runtime source supplied by the native owner.
type Capture struct {
	CaptureID                string `json:"capture_id,omitempty"`
	OwnerEpoch               string `json:"owner_epoch,omitempty"`
	ArtifactSHA256           string `json:"artifact_sha256,omitempty"`
	AndroidNetworkGeneration uint64 `json:"android_network_generation,omitempty"`
	NetworkGeneration        uint64 `json:"network_generation,omitempty"`
	DNSEpoch                 uint64 `json:"dns_epoch,omitempty"`
	NetworkContextID         string `json:"network_context_id,omitempty"`
	DNSContextID             string `json:"dns_context_id,omitempty"`
}

// Event mirrors the native observation boundary without importing the engine.
// It contains no BoundPathRef, adapter or inferred business outcome.
type Event struct {
	Capture
	Host                       string   `json:"host,omitempty"`
	HostSource                 string   `json:"host_source,omitempty"`
	HostConfidence             string   `json:"host_confidence,omitempty"`
	DNSValidUntilUnixMS        int64    `json:"dns_valid_until_unix_ms,omitempty"`
	OriginalIP                 string   `json:"original_ip,omitempty"`
	DestinationIP              string   `json:"destination_ip,omitempty"`
	DestinationIsFakeIP        bool     `json:"destination_is_fake_ip,omitempty"`
	DestinationPort            uint16   `json:"destination_port,omitempty"`
	Transport                  string   `json:"transport,omitempty"`
	RecoveryID                 string   `json:"recovery_id,omitempty"`
	RecoveryTriggerOperationID string   `json:"recovery_trigger_operation_id,omitempty"`
	RecoveryCandidateID        string   `json:"recovery_candidate_id,omitempty"`
	SchemaVersion              uint32   `json:"schema_version"`
	OperationID                string   `json:"operation_id"`
	ParentOperationID          string   `json:"parent_operation_id,omitempty"`
	CorrelationKind            string   `json:"correlation_kind,omitempty"`
	CorrelationKey             string   `json:"correlation_key,omitempty"`
	Stage                      string   `json:"stage"`
	Phase                      string   `json:"phase"`
	QueryType                  uint16   `json:"query_type,omitempty"`
	QueryClass                 uint16   `json:"query_class,omitempty"`
	ResolverKind               string   `json:"resolver_kind,omitempty"`
	CacheState                 string   `json:"cache_state,omitempty"`
	CacheValidUntilUnixMS      int64    `json:"cache_valid_until_unix_ms,omitempty"`
	StartedUnixNS              int64    `json:"started_unix_ns"`
	ObservedUnixNS             int64    `json:"observed_unix_ns"`
	EndedUnixNS                int64    `json:"ended_unix_ns,omitempty"`
	ElapsedNS                  int64    `json:"elapsed_ns,omitempty"`
	Outcome                    string   `json:"outcome"`
	FailureKind                string   `json:"failure_kind,omitempty"`
	ContextState               string   `json:"context_state,omitempty"`
	ResponseCode               int      `json:"response_code"` // -1 means no DNS response.
	AnswerCount                int      `json:"answer_count"`
	Addresses                  []string `json:"addresses,omitempty"`
	AddressesOmitted           bool     `json:"addresses_omitted,omitempty"`
	ResponseTTLKnown           bool     `json:"response_ttl_known"`
	ResponseMinTTLSeconds      uint32   `json:"response_min_ttl_seconds"`
	IdentityOmitted            bool     `json:"identity_omitted,omitempty"`
}

type Scope struct {
	ProfileID             string  `json:"profile_id"`
	ConfigurationRevision string  `json:"configuration_revision"`
	Capture               Capture `json:"capture"`
}

type Record struct {
	// ReportScope is the immutable Host preparation-time receipt context. It
	// makes no claim about the runtime which happens to exist when Core commits.
	ReportScope      Scope  `json:"report_scope"`
	Event            Event  `json:"event"`
	ContentSHA256    string `json:"content_sha256"`
	EvidenceClass    string `json:"evidence_class"`
	RetainedAtUnixMS int64  `json:"retained_at_unix_ms"`
}

type Snapshot struct {
	SchemaVersion    uint32   `json:"schema_version"`
	ObservedAtUnixMS int64    `json:"observed_at_unix_ms"`
	Records          []Record `json:"records"`
}

type Receipt struct {
	OperationID string `json:"operation_id"`
	Stage       string `json:"stage"`
	Disposition string `json:"disposition"`
	Reason      string `json:"reason"`
}

type Result struct {
	Snapshot                               Snapshot
	Receipts                               []Receipt
	Accepted, Duplicate, Ignored, Rejected uint32
	Changed                                bool
}
