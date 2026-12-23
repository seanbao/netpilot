package model

import "encoding/json"

type Node struct {
	ID           string            `json:"id"`
	Source       string            `json:"source"`
	Engine       string            `json:"engine"`
	Type         string            `json:"type"`
	DisplayName  string            `json:"display_name"`
	Tags         []string          `json:"tags,omitempty"`
	Score        float64           `json:"score"`
	LastProbeAt  int64             `json:"last_probe_at"`
	EndpointHash string            `json:"endpoint_hash,omitempty"`
	Attributes   map[string]string `json:"attributes,omitempty"`
}

type ProxyGroup struct {
	Name            string   `json:"name"`
	Type            string   `json:"type"`
	Proxies         []string `json:"proxies,omitempty"`
	DefaultSelected string   `json:"default_selected,omitempty"`
}

type RouteRule struct {
	Raw    string `json:"raw"`
	Kind   string `json:"kind,omitempty"`
	Target string `json:"target,omitempty"`
	Policy string `json:"policy,omitempty"`
}

// MaxProfileRuleItems bounds all user rule entries across the main and sub-rule tables.
const MaxProfileRuleItems = 8192

type Profile struct {
	ID               string       `json:"id"`
	SourceName       string       `json:"source_name"`
	SourceType       string       `json:"source_type"`
	Engine           string       `json:"engine"`
	ImportedAt       int64        `json:"imported_at"`
	ConfigHash       string       `json:"config_hash"`
	ContentSizeBytes uint64       `json:"content_size_bytes"`
	ContentSHA256    string       `json:"content_sha256"`
	Nodes            []Node       `json:"nodes"`
	ProxyGroups      []ProxyGroup `json:"proxy_groups,omitempty"`
	Rules            []RouteRule  `json:"rules,omitempty"`
	Warnings         []string     `json:"warnings,omitempty"`
}

type ProfileRecord struct {
	Profile   *Profile `json:"profile"`
	UpdatedAt int64    `json:"updated_at,omitempty"`
	// Deprecated: compile outcomes are operation-scoped and are no longer
	// retained as profile catalogue state.
	CompileSummary *CompileSummary `json:"compile_summary,omitempty"`
	Active         bool            `json:"active,omitempty"`
}

// ProfileSummary is the bounded catalogue projection returned by OP105. It
// deliberately contains no parsed nodes, groups, rules, warnings, raw content,
// or compile outcome. Callers that need the parsed Profile must use OP130 with
// this summary's stable identity, content hash, and catalogue StateVersion.
type ProfileSummary struct {
	ID               string `json:"id"`
	SourceName       string `json:"source_name"`
	Engine           string `json:"engine"`
	ConfigHash       string `json:"config_hash"`
	ImportedAt       int64  `json:"imported_at"`
	UpdatedAt        int64  `json:"updated_at"`
	ContentSizeBytes uint64 `json:"content_size_bytes"`
	ContentSHA256    string `json:"content_sha256"`
	NodeCount        uint32 `json:"node_count"`
	ProxyGroupCount  uint32 `json:"proxy_group_count"`
	RuleCount        uint32 `json:"rule_count"`
	WarningCount     uint32 `json:"warning_count"`
	Active           bool   `json:"active"`
}

type ProfileList struct {
	ActiveProfileID string           `json:"active_profile_id,omitempty"`
	Profiles        []ProfileSummary `json:"profiles"`
	StateVersion    StateVersion     `json:"state_version"`
}

// ProfileCatalogPage is one immutable page from a bounded Core-owned
// catalogue snapshot. NextPageToken is an opaque process-local continuation
// capability; callers must never derive or persist it as business state.
type ProfileCatalogPage struct {
	ActiveProfileID string           `json:"active_profile_id,omitempty"`
	Profiles        []ProfileSummary `json:"profiles"`
	NextPageToken   string           `json:"next_page_token,omitempty"`
	StateVersion    StateVersion     `json:"state_version"`
}

type ProfileCatalogPageRequest struct {
	PageSize            uint32        `json:"page_size,omitempty"`
	PageToken           string        `json:"page_token,omitempty"`
	MinimumStateVersion *StateVersion `json:"minimum_state_version,omitempty"`
}

type ImportProfileRequest struct {
	// ProfileID is used only by SaveProfile. Nil creates a new stable identity;
	// a non-nil value updates exactly that existing identity.
	ProfileID                    *string         `json:"profile_id,omitempty"`
	SourceName                   string          `json:"source_name,omitempty"`
	Content                      string          `json:"content"`
	ExpectedProfileContentSHA256 *string         `json:"expected_profile_content_sha256,omitempty"`
	InitialRoutingPolicy         json.RawMessage `json:"initial_routing_policy,omitempty"`
	RoutingPolicyReconcile       json.RawMessage `json:"routing_policy_reconcile,omitempty"`
}

type ProfileContentDescriptor struct {
	ContentSizeBytes uint64 `json:"content_size_bytes"`
	ContentSHA256    string `json:"content_sha256"`
}

// ProfileContentLease is a transport attachment. OpaqueToken and its lifetime
// must never be included in a mutation fingerprint or persisted in the
// mutation journal.
type ProfileContentLease struct {
	OpaqueToken   string                   `json:"-"`
	Descriptor    ProfileContentDescriptor `json:"descriptor"`
	CreatedUnixMS int64                    `json:"-"`
	ExpiresUnixMS int64                    `json:"-"`
}

// SaveProfileMutationRequest is the durable, canonical business payload for
// OP104. The staged body and bearer lease deliberately live outside it.
type SaveProfileMutationRequest struct {
	ProfileID                    *string                  `json:"profile_id,omitempty"`
	SourceName                   string                   `json:"source_name"`
	ContentDescriptor            ProfileContentDescriptor `json:"content_descriptor"`
	ExpectedProfileContentSHA256 *string                  `json:"expected_profile_content_sha256,omitempty"`
	InitialRoutingPolicy         json.RawMessage          `json:"initial_routing_policy,omitempty"`
	RoutingPolicyReconcile       json.RawMessage          `json:"routing_policy_reconcile,omitempty"`
	// UnstagedContent only supports direct in-package legacy callers while
	// they migrate to the descriptor protocol. It is converted to a private
	// mutation pin before reservation and is never canonicalized or journaled.
	UnstagedContent string `json:"-"`
}

type PutProfileContentState string

const (
	PutProfileContentUploading PutProfileContentState = "uploading"
	PutProfileContentComplete  PutProfileContentState = "complete"
	PutProfileContentReleased  PutProfileContentState = "released"
)

type PutProfileContentResult struct {
	Lease         ProfileContentLease
	State         PutProfileContentState
	BytesReceived uint64
	Replayed      bool
}

type GetProfileContentRequest struct {
	ProfileID             string `json:"profile_id"`
	ExpectedContentSHA256 string `json:"expected_content_sha256"`
}

type ProfileContent struct {
	ProfileID        string       `json:"profile_id"`
	ContentSHA256    string       `json:"content_sha256"`
	ContentSizeBytes uint64       `json:"content_size_bytes"`
	Content          string       `json:"content"`
	StateVersion     StateVersion `json:"state_version"`
}

type GetProfileDetailRequest struct {
	ProfileID             string        `json:"profile_id"`
	ExpectedContentSHA256 string        `json:"expected_content_sha256"`
	MinimumStateVersion   *StateVersion `json:"minimum_state_version,omitempty"`
}

type ProfileDetail struct {
	Profile      *Profile     `json:"profile"`
	UpdatedAt    int64        `json:"updated_at"`
	StateVersion StateVersion `json:"state_version"`
}

type CompileProfileRequest struct {
	ProfileID                    string                                 `json:"profile_id,omitempty"`
	SourceName                   string                                 `json:"source_name,omitempty"`
	Content                      string                                 `json:"content,omitempty"`
	Target                       string                                 `json:"target,omitempty"`
	SmartRouting                 *bool                                  `json:"smart_routing,omitempty"`
	ApplyCache                   *bool                                  `json:"apply_cache,omitempty"`
	RuntimePolicy                *RuntimePolicy                         `json:"runtime_policy,omitempty"`
	RuleOverlays                 []RuleOverlay                          `json:"rule_overlays,omitempty"`
	DecisionCache                []DecisionCache                        `json:"decision_cache,omitempty"`
	ClashAPI                     *ClashAPI                              `json:"clash_api,omitempty"`
	HostExecutionCapability      *TunnelArtifactHostExecutionCapability `json:"host_execution_capability,omitempty"`
	RuntimeEvaluationUnixSeconds int64                                  `json:"runtime_evaluation_unix_seconds,omitempty"`
	// RuntimeStateAuthoritative is an internal pure-compilation fence. When set,
	// even empty runtime slices are complete caller-owned snapshot projections;
	// compile must not rebuild them from mutable Store samples.
	RuntimeStateAuthoritative bool `json:"-"`
}

type CompileResult struct {
	AppVpnScope         AppVpnScope             `json:"-"` // Derived from the same document as ConfigYAML.
	ProfileID           string                  `json:"profile_id"`
	Target              string                  `json:"target"`
	ConfigYAML          string                  `json:"config_yaml"`
	ConfigFormat        string                  `json:"config_format,omitempty"`
	ConfigHash          string                  `json:"config_hash"`
	GeneratedAt         int64                   `json:"generated_at"`
	Warnings            []string                `json:"warnings,omitempty"`
	RuntimeRulesApplied []CompiledRuntimeRule   `json:"runtime_rules_applied,omitempty"`
	ExecutionSummary    *MihomoExecutionSummary `json:"execution_summary,omitempty"`
}

// CompileSummary is retained temporarily for wire and UI compatibility.
// Deprecated: compile outcomes are not durable profile state.
type CompileSummary struct {
	Target       string `json:"target,omitempty"`
	ConfigHash   string `json:"config_hash,omitempty"`
	ConfigFormat string `json:"config_format,omitempty"`
	GeneratedAt  int64  `json:"generated_at,omitempty"`
	WarningCount int    `json:"warning_count,omitempty"`
	LastError    string `json:"last_error,omitempty"`
	UpdatedAt    int64  `json:"updated_at,omitempty"`
}

type PathRef struct {
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
}

type RuntimeEvidenceProducerKind string

const (
	RuntimeEvidenceProducerConnectionMonitor RuntimeEvidenceProducerKind = "connection_monitor"
	RuntimeEvidenceProducerAutomaticProbe    RuntimeEvidenceProducerKind = "automatic_probe"
	RuntimeEvidenceProducerManualProbe       RuntimeEvidenceProducerKind = "manual_probe"
	RuntimeEvidenceProducerStartupSelfTest   RuntimeEvidenceProducerKind = "startup_self_test"
)

type RuntimeEvidenceTunnelSession struct {
	OpaqueID      string `json:"opaque_id"`
	Generation    uint64 `json:"generation"`
	Revision      uint64 `json:"revision"`
	UpdatedUnixMS int64  `json:"updated_unix_ms"`
}

type RuntimeEvidenceTunnelArtifact struct {
	ConfigSHA256        string       `json:"config_sha256"`
	SourceStateVersion  StateVersion `json:"source_state_version"`
	SmartRouting        bool         `json:"smart_routing"`
	RoutingPolicySHA256 string       `json:"routing_policy_sha256,omitempty"`
}

type RuntimeEvidenceProducerRef struct {
	OpaqueID   string                      `json:"opaque_id"`
	Generation uint64                      `json:"generation"`
	Kind       RuntimeEvidenceProducerKind `json:"kind"`
}

// RuntimeEvidenceProvenance proves that one Host-produced runtime record came
// from an exact native session, immutable artifact, and producer generation.
// ProfileID is repeated deliberately so a persisted item remains self-contained.
type RuntimeEvidenceProvenance struct {
	ProfileID      string                        `json:"profile_id"`
	TunnelSession  RuntimeEvidenceTunnelSession  `json:"tunnel_session"`
	TunnelArtifact RuntimeEvidenceTunnelArtifact `json:"tunnel_artifact"`
	Producer       RuntimeEvidenceProducerRef    `json:"producer"`
}

// RuntimeEvidenceOwner identifies one exact tunnel session and immutable
// artifact without selecting a producer. It is the authority used by Core-owned
// observation queries that must combine records from multiple Host producers.
type RuntimeEvidenceOwner struct {
	ProfileID      string                        `json:"profile_id"`
	TunnelSession  RuntimeEvidenceTunnelSession  `json:"tunnel_session"`
	TunnelArtifact RuntimeEvidenceTunnelArtifact `json:"tunnel_artifact"`
}

// RuntimeObservationPageRequest selects either a first exact-owner snapshot or
// one opaque continuation. Continuations deliberately omit owner and page size:
// both are bound into the process-local capability created by the first page.
type RuntimeObservationPageRequest struct {
	Owner               *RuntimeEvidenceOwner `json:"owner,omitempty"`
	PageSize            uint32                `json:"page_size,omitempty"`
	PageToken           string                `json:"page_token,omitempty"`
	MinimumStateVersion *StateVersion         `json:"minimum_state_version,omitempty"`
}

// RuntimeObservationPage is one page from an immutable exact-owner snapshot.
// SourceTotal counts the complete profile observation projection before owner
// filtering; MatchedTotal counts the frozen exact-owner records.
type RuntimeObservationPage struct {
	Owner          RuntimeEvidenceOwner `json:"owner"`
	Observations   []RuntimeObservation `json:"observations"`
	SourceTotal    int                  `json:"source_total"`
	MatchedTotal   int                  `json:"matched_total"`
	NextPageToken  string               `json:"next_page_token,omitempty"`
	StateVersion   StateVersion         `json:"state_version"`
	SnapshotID     string               `json:"snapshot_id"`
	SnapshotUnixMS int64                `json:"snapshot_unix_ms"`
	// SourceRetentionSaturated means Core froze the complete currently retained
	// window, but an older durable or live record may already have been evicted.
	SourceRetentionSaturated bool `json:"source_retention_saturated"`
}

type RuntimeMetricSamplePageRequest struct {
	Owner               *RuntimeEvidenceOwner `json:"owner,omitempty"`
	PageSize            uint32                `json:"page_size,omitempty"`
	PageToken           string                `json:"page_token,omitempty"`
	MinimumStateVersion *StateVersion         `json:"minimum_state_version,omitempty"`
}

type RuntimeMetricSamplePage struct {
	Owner                    RuntimeEvidenceOwner `json:"owner"`
	Samples                  []MetricSample       `json:"samples"`
	SourceTotal              int                  `json:"source_total"`
	MatchedTotal             int                  `json:"matched_total"`
	NextPageToken            string               `json:"next_page_token,omitempty"`
	StateVersion             StateVersion         `json:"state_version"`
	SnapshotID               string               `json:"snapshot_id"`
	SnapshotUnixMS           int64                `json:"snapshot_unix_ms"`
	SourceRetentionSaturated bool                 `json:"source_retention_saturated"`
}

type RuntimeChangePageRequest struct {
	ProfileID           string        `json:"profile_id,omitempty"`
	PageSize            uint32        `json:"page_size,omitempty"`
	PageToken           string        `json:"page_token,omitempty"`
	MinimumStateVersion *StateVersion `json:"minimum_state_version,omitempty"`
}

type RuntimeChangePage struct {
	ProfileID                string          `json:"profile_id"`
	Changes                  []RuntimeChange `json:"changes"`
	SourceTotal              int             `json:"source_total"`
	NextPageToken            string          `json:"next_page_token,omitempty"`
	StateVersion             StateVersion    `json:"state_version"`
	SnapshotID               string          `json:"snapshot_id"`
	SnapshotUnixMS           int64           `json:"snapshot_unix_ms"`
	SourceRetentionSaturated bool            `json:"source_retention_saturated"`
}

type RuntimePolicy struct {
	ProfileID        string    `json:"profile_id,omitempty"`
	Enabled          bool      `json:"enabled"`
	CandidatePaths   []PathRef `json:"candidate_paths,omitempty"`
	Strategy         string    `json:"strategy,omitempty"`
	LogLevel         string    `json:"log_level,omitempty"`
	CacheTTLSeconds  int64     `json:"cache_ttl_seconds,omitempty"`
	SuspectThreshold int       `json:"suspect_threshold,omitempty"`
	ProbeTimeoutMS   int       `json:"probe_timeout_ms,omitempty"`
	ProbeExpected    string    `json:"probe_expected,omitempty"`
	BandwidthBytes   int64     `json:"bandwidth_bytes,omitempty"`
}

type RuleOverlay struct {
	ID              string    `json:"id"`
	ProfileID       string    `json:"profile_id,omitempty"`
	Name            string    `json:"name,omitempty"`
	Enabled         bool      `json:"enabled"`
	Kind            string    `json:"kind"`
	Value           string    `json:"value,omitempty"`
	CandidatePaths  []PathRef `json:"candidate_paths,omitempty"`
	Strategy        string    `json:"strategy,omitempty"`
	CacheTTLSeconds int64     `json:"cache_ttl_seconds,omitempty"`
	FixedPath       *PathRef  `json:"fixed_path,omitempty"`
	CreatedAt       int64     `json:"created_at,omitempty"`
	UpdatedAt       int64     `json:"updated_at,omitempty"`
}

type DecisionCache struct {
	ID            string  `json:"id"`
	ProfileID     string  `json:"profile_id,omitempty"`
	MatchKind     string  `json:"match_kind"`
	MatchValue    string  `json:"match_value,omitempty"`
	SelectedPath  PathRef `json:"selected_path"`
	Strategy      string  `json:"strategy,omitempty"`
	Reason        string  `json:"reason,omitempty"`
	Confidence    float64 `json:"confidence,omitempty"`
	LatencyMS     int64   `json:"latency_ms,omitempty"`
	ThroughputBPS int64   `json:"throughput_bps,omitempty"`
	SuccessRate   float64 `json:"success_rate,omitempty"`
	Source        string  `json:"source,omitempty"`
	SampleCount   int     `json:"sample_count,omitempty"`
	LastSampleAt  int64   `json:"last_sample_at,omitempty"`
	CreatedAt     int64   `json:"created_at,omitempty"`
	UpdatedAt     int64   `json:"updated_at,omitempty"`
	ExpiresAt     int64   `json:"expires_at,omitempty"`
}

type MetricSample struct {
	AttemptSource       string                     `json:"attempt_source,omitempty"`
	ID                  string                     `json:"id,omitempty"`
	ProfileID           string                     `json:"profile_id,omitempty"`
	Provenance          *RuntimeEvidenceProvenance `json:"provenance,omitempty"`
	MatchKind           string                     `json:"match_kind"`
	MatchValue          string                     `json:"match_value,omitempty"`
	Path                PathRef                    `json:"path"`
	NetworkContextID    string                     `json:"network_context_id,omitempty"`
	RoutePlanGeneration uint64                     `json:"route_plan_generation,omitempty"`
	Success             bool                       `json:"success"`
	LatencyMS           int64                      `json:"latency_ms,omitempty"`
	ThroughputBPS       int64                      `json:"throughput_bps,omitempty"`
	TransferBytes       int64                      `json:"transfer_bytes,omitempty"`
	FailureReason       string                     `json:"failure_reason,omitempty"`
	RecordedAt          int64                      `json:"recorded_at,omitempty"`
}

type RuntimeChange struct {
	ID                    string         `json:"id"`
	ProfileID             string         `json:"profile_id,omitempty"`
	Kind                  string         `json:"kind"`
	Action                string         `json:"action"`
	TargetID              string         `json:"target_id,omitempty"`
	MatchKind             string         `json:"match_kind,omitempty"`
	MatchValue            string         `json:"match_value,omitempty"`
	SelectedPath          string         `json:"selected_path,omitempty"`
	Summary               string         `json:"summary,omitempty"`
	RollbackAction        string         `json:"rollback_action,omitempty"`
	PreviousRuntimePolicy *RuntimePolicy `json:"previous_runtime_policy,omitempty"`
	PreviousRuleOverlay   *RuleOverlay   `json:"previous_rule_overlay,omitempty"`
	PreviousDecisionCache *DecisionCache `json:"previous_decision_cache,omitempty"`
	PreviousMetricSamples []MetricSample `json:"previous_metric_samples,omitempty"`
	CreatedAt             int64          `json:"created_at,omitempty"`
}

type RuntimeRouteSource string

const (
	RuntimeRouteSourceYAML     RuntimeRouteSource = "yaml"
	RuntimeRouteSourceNetPilot RuntimeRouteSource = "netpilot"
)

type RuntimeRouteChangeReason string

const (
	RuntimeRouteFallback           RuntimeRouteChangeReason = "fallback"
	RuntimeRouteTransferComparison RuntimeRouteChangeReason = "transfer_comparison"
	RuntimeRouteTrial              RuntimeRouteChangeReason = "trial"
)

type RuntimeObservation struct {
	ID                   string                      `json:"id,omitempty"`
	ProfileID            string                      `json:"profile_id,omitempty"`
	Provenance           *RuntimeEvidenceProvenance  `json:"provenance,omitempty"`
	State                string                      `json:"state,omitempty"`
	Network              string                      `json:"network,omitempty"`
	Host                 string                      `json:"host,omitempty"`
	Destination          string                      `json:"destination,omitempty"`
	Rule                 string                      `json:"rule,omitempty"`
	Outbound             string                      `json:"outbound,omitempty"`
	OutboundType         string                      `json:"outbound_type,omitempty"`
	Chain                []string                    `json:"chain,omitempty"`
	UploadBytes          int64                       `json:"upload_bytes,omitempty"`
	DownloadBytes        int64                       `json:"download_bytes,omitempty"`
	CreatedAt            int64                       `json:"created_at,omitempty"`
	ObservedAt           int64                       `json:"observed_at,omitempty"`
	ClosedAt             int64                       `json:"closed_at,omitempty"`
	Suspect              bool                        `json:"suspect,omitempty"`
	Reason               string                      `json:"reason,omitempty"`
	Transfer             *RuntimeTransferObservation `json:"transfer,omitempty"`
	RouteSource          RuntimeRouteSource          `json:"route_source,omitempty"`
	RouteOriginalAdapter string                      `json:"route_original_adapter,omitempty"`
	RouteOriginalLeaf    string                      `json:"route_original_leaf,omitempty"`
	RouteChangeReason    RuntimeRouteChangeReason    `json:"route_change_reason,omitempty"`
	RouteGrantSHA256     string                      `json:"route_grant_sha256,omitempty"`
	// Display-only provenance. No policy or eligibility is read from this.
	RouteSelectionBasis         string `json:"route_selection_basis,omitempty"`
	RouteCandidateCount         uint32 `json:"route_candidate_count,omitempty"`
	RouteDirectCandidate        bool   `json:"route_direct_candidate,omitempty"`
	RouteDirectRaced            bool   `json:"route_direct_raced,omitempty"`
	RouteServerHelloUS          uint64 `json:"route_server_hello_us,omitempty"`
	RouteDirectMissingIPVersion uint32 `json:"route_direct_missing_ip_version,omitempty"`
	RouteTLSRaceSkip            string `json:"route_tls_race_skip,omitempty"`
	RouteSelectionDetail        string `json:"route_selection_detail,omitempty"`
	RoutePriorDeliveryGapMS     uint32 `json:"route_prior_delivery_gap_ms,omitempty"`
}

type ClashAPI struct {
	Enabled            bool   `json:"enabled"`
	ExternalController string `json:"external_controller,omitempty"`
	Secret             string `json:"secret,omitempty"`
}

type CompiledRuntimeRule struct {
	Source     string  `json:"source"`
	SourceID   string  `json:"source_id,omitempty"`
	MatchKind  string  `json:"match_kind"`
	MatchValue string  `json:"match_value,omitempty"`
	Path       PathRef `json:"path"`
	Reason     string  `json:"reason,omitempty"`
}

type SelectorGroupSelection struct {
	GroupName      string `json:"group_name"`
	SelectedMember string `json:"selected_member"`
}

type SelectorGroupOverridesSnapshot struct {
	ControlRevision uint64                   `json:"control_revision"`
	Selections      []SelectorGroupSelection `json:"selections,omitempty"`
}

type RuntimeConfig struct {
	ProfileID                string                           `json:"profile_id"`
	StateVersion             StateVersion                     `json:"state_version"`
	ConfigurationRevision    string                           `json:"configuration_revision"`
	SelectorOverrides        *SelectorGroupOverridesSnapshot  `json:"selector_overrides,omitempty"`
	Profile                  *Profile                         `json:"profile,omitempty"`
	RuntimePolicy            RuntimePolicy                    `json:"runtime_policy"`
	RoutingPolicy            *RoutingPolicyBundle             `json:"routing_policy,omitempty"`
	RuleOverlays             []RuleOverlay                    `json:"rule_overlays,omitempty"`
	DecisionCache            []DecisionCache                  `json:"decision_cache,omitempty"`
	Observations             []RuntimeObservation             `json:"observations,omitempty"`
	ObservationTotal         int                              `json:"observation_total,omitempty"`
	MetricSamples            []MetricSample                   `json:"metric_samples,omitempty"`
	MetricSampleTotal        int                              `json:"metric_sample_total,omitempty"`
	ChangeHistory            []RuntimeChange                  `json:"change_history,omitempty"`
	ChangeHistoryTotal       int                              `json:"change_history_total,omitempty"`
	AvailablePaths           []PathRef                        `json:"available_paths,omitempty"`
	AdaptiveRoutingPolicy    *AdaptiveRoutingPolicySummary    `json:"adaptive_routing_policy,omitempty"`
	AdaptiveRoutingMigration *AdaptiveRoutingMigrationPreview `json:"adaptive_routing_migration,omitempty"`
}

type RuntimePathPlanRequest struct {
	RuntimeConfig  *RuntimeConfig                    `json:"runtime_config,omitempty"`
	Host           string                            `json:"host,omitempty"`
	NetworkContext *RuntimeNetworkContextObservation `json:"network_context,omitempty"`
	NowUnixMS      int64                             `json:"now_unix_ms,omitempty"`
}

type RuntimeNetworkContextObservation struct {
	StableUnderlaySHA256     string `json:"stable_underlay_sha256,omitempty"`
	AndroidNetworkGeneration uint64 `json:"android_network_generation"`
	Revision                 uint64 `json:"revision"`
	Transport                string `json:"transport"`
	Metered                  bool   `json:"metered"`
	IPv4Available            bool   `json:"ipv4_available"`
	IPv6Available            bool   `json:"ipv6_available"`
	DNSEpoch                 uint64 `json:"dns_epoch"`
	RouteEpoch               uint64 `json:"route_epoch"`
}

type RuntimeProbePolicy struct {
	Enabled          bool   `json:"enabled"`
	LogLevel         string `json:"log_level"`
	SuspectThreshold int    `json:"suspect_threshold"`
	ProbeTimeoutMS   int    `json:"probe_timeout_ms"`
	ProbeExpected    string `json:"probe_expected"`
}

type RuntimeMatchKey struct {
	Kind  string `json:"kind"`
	Value string `json:"value,omitempty"`
}

type InitializeRequest struct {
	DataDir string `json:"data_dir,omitempty"`
}

type ListRuntimeConfigRequest struct {
	ProfileID        string `json:"profile_id,omitempty"`
	MaxObservations  int    `json:"max_observations,omitempty"`
	MaxMetricSamples int    `json:"max_metric_samples,omitempty"`
	MaxChangeHistory int    `json:"max_change_history,omitempty"`
	// IncludeHealthEvidence is a Core-internal Rank projection fence. It is
	// never accepted from control.v1 callers and bypasses diagnostic log-level
	// filtering only for the bounded health reducer.
	IncludeHealthEvidence bool `json:"-"`
	// OP110 maps only the profile ID and content hash. Other Core callers
	// receive a detached copy of the entire parsed profile by default.
	ProfileIdentityOnly bool `json:"-"`
}

type ProfileIDRequest struct {
	ProfileID string `json:"profile_id"`
}

type RenameProfileRequest struct {
	ProfileID  string                       `json:"profile_id"`
	SourceName string                       `json:"source_name"`
	Owner      *ProfileCatalogMutationOwner `json:"owner,omitempty"`
}

type DeleteProfileRequest struct {
	ProfileID string                       `json:"profile_id"`
	Owner     *ProfileCatalogMutationOwner `json:"owner,omitempty"`
}

type ReportMetricSampleRequest struct {
	EvidenceBatchID  string                     `json:"evidence_batch_id,omitempty"`
	ProfileID        string                     `json:"profile_id,omitempty"`
	Provenance       *RuntimeEvidenceProvenance `json:"provenance,omitempty"`
	Samples          []MetricSample             `json:"samples"`
	MaxObservations  int                        `json:"max_observations,omitempty"`
	MaxMetricSamples int                        `json:"max_metric_samples,omitempty"`
}

// ReportMetricSamplesResult distinguishes durable executable routing evidence
// from high-frequency samples that remain in Core's deferred persistence batch.
type ReportMetricSamplesResult struct {
	EvidenceBatchID        string                     `json:"evidence_batch_id,omitempty"`
	Provenance             *RuntimeEvidenceProvenance `json:"provenance,omitempty"`
	RuntimeConfig          *RuntimeConfig             `json:"runtime_config"`
	ExecutableRouteChanged bool                       `json:"executable_route_changed"`
	CommittedStateVersion  StateVersion               `json:"committed_state_version"`
	// CommittedUnixSeconds is set only when this report durably changed an
	// executable route. Zero means there was no executable-route transition and
	// must not be used to invent a Host command identity.
	CommittedUnixSeconds          int64 `json:"committed_unix_seconds,omitempty"`
	NextDecisionExpiryUnixSeconds int64 `json:"next_decision_expiry_unix_seconds,omitempty"`
	AcceptedCount                 int   `json:"accepted_count,omitempty"`
	IgnoredCount                  int   `json:"ignored_count,omitempty"`
	DuplicateCount                int   `json:"duplicate_count,omitempty"`
}

type ReconcileExpiredDecisionCachesRequest struct {
	ProfileID string `json:"profile_id"`
}

// ReconcileExpiredDecisionCachesResult is Core-owned durable evidence. A false
// Changed result never advances StateVersion beyond any pending runtime batch
// that had to be absorbed before the expiry decision.
type ReconcileExpiredDecisionCachesResult struct {
	ProfileID             string       `json:"profile_id"`
	Changed               bool         `json:"changed"`
	ExpiredDecisionCount  int          `json:"expired_decision_count"`
	CommittedStateVersion StateVersion `json:"committed_state_version"`
	// CommittedUnixSeconds is the Core-owned expiry transition time. It is zero
	// for a no-op reconciliation, even if an older pending batch was flushed.
	CommittedUnixSeconds          int64 `json:"committed_unix_seconds,omitempty"`
	NextDecisionExpiryUnixSeconds int64 `json:"next_decision_expiry_unix_seconds,omitempty"`
}

type ReportRuntimeObservationRequest struct {
	EvidenceBatchID  string                     `json:"evidence_batch_id,omitempty"`
	ProfileID        string                     `json:"profile_id,omitempty"`
	Provenance       *RuntimeEvidenceProvenance `json:"provenance,omitempty"`
	Observations     []RuntimeObservation       `json:"observations"`
	MaxObservations  int                        `json:"max_observations,omitempty"`
	MaxMetricSamples int                        `json:"max_metric_samples,omitempty"`
	ReceiptOnly      bool                       `json:"receipt_only,omitempty"`
}

type RuntimeObservationReportReceipt struct {
	ProfileID             string       `json:"profile_id"`
	CommittedStateVersion StateVersion `json:"committed_state_version"`
}

type ReportRuntimeObservationsResult struct {
	EvidenceBatchID string                           `json:"evidence_batch_id,omitempty"`
	Provenance      *RuntimeEvidenceProvenance       `json:"provenance,omitempty"`
	RuntimeConfig   *RuntimeConfig                   `json:"runtime_config,omitempty"`
	Receipt         *RuntimeObservationReportReceipt `json:"receipt,omitempty"`
	AcceptedCount   int                              `json:"accepted_count,omitempty"`
	IgnoredCount    int                              `json:"ignored_count,omitempty"`
	DuplicateCount  int                              `json:"duplicate_count,omitempty"`
}
