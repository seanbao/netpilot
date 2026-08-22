package model

const (
	TunnelArtifactTargetMihomo = "mihomo"
)

// PrepareTunnelArtifactRequest identifies the minimum Core snapshot that a
// caller has already committed before asking Core to compile a tunnel config.
// The request is intentionally narrower than CompileProfileRequest: tunnel
// startup always compiles a stored profile and never accepts caller-owned
// runtime policy or cache state.
type PrepareTunnelArtifactRequest struct {
	ProfileID               string                                 `json:"profile_id"`
	MinimumStateVersion     StateVersion                           `json:"minimum_state_version"`
	Target                  string                                 `json:"target"`
	SmartRouting            *bool                                  `json:"smart_routing,omitempty"`
	ExpectedPolicySHA256    string                                 `json:"expected_policy_sha256,omitempty"`
	ClashAPI                *ClashAPI                              `json:"clash_api,omitempty"`
	HostExecutionCapability *TunnelArtifactHostExecutionCapability `json:"host_execution_capability"`
}

// PrepareTunnelArtifactResult is compiled from exactly SourceStateVersion.
// Generation comparisons are meaningful only inside its lineage.
type PrepareTunnelArtifactResult struct {
	AppScope                AppVpnScope                            `json:"app_scope"`
	ProfileID               string                                 `json:"profile_id"`
	SourceStateVersion      StateVersion                           `json:"source_state_version"`
	ProfileContentSHA256    string                                 `json:"profile_content_sha256"`
	ConfigurationRevision   string                                 `json:"configuration_revision"`
	Target                  string                                 `json:"target"`
	ConfigYAML              string                                 `json:"config_yaml"`
	ConfigHash              string                                 `json:"config_hash"`
	Warnings                []string                               `json:"warnings,omitempty"`
	RuntimeRulesApplied     []CompiledRuntimeRule                  `json:"runtime_rules_applied,omitempty"`
	ExecutionSummary        *MihomoExecutionSummary                `json:"execution_summary"`
	HostExecutionCapability *TunnelArtifactHostExecutionCapability `json:"host_execution_capability"`
	// ValidUntilUnixSeconds is the earliest expiry of a decision-cache rule
	// actually compiled into ConfigYAML. Zero means the artifact has no
	// decision-cache deadline known to Core.
	ValidUntilUnixSeconds int64                  `json:"valid_until_unix_seconds,omitempty"`
	RoutingPolicyEvidence *RoutingPolicyEvidence `json:"routing_policy_evidence,omitempty"`
}

// PreviewProfileArtifactRequest compiles one immutable staged draft. Content
// is resolved from the transport lease before entering appservice. Base fields
// are either both nil (new draft) or both present (bound draft).
type PreviewProfileArtifactRequest struct {
	SourceName                       string                                 `json:"source_name"`
	ContentDescriptor                ProfileContentDescriptor               `json:"content_descriptor"`
	Content                          string                                 `json:"-"`
	BaseProfileID                    *string                                `json:"base_profile_id,omitempty"`
	ExpectedBaseProfileContentSHA256 *string                                `json:"expected_base_profile_content_sha256,omitempty"`
	MinimumStateVersion              StateVersion                           `json:"minimum_state_version"`
	Target                           string                                 `json:"target"`
	SmartRouting                     *bool                                  `json:"smart_routing,omitempty"`
	ExpectedPolicySHA256             string                                 `json:"expected_policy_sha256,omitempty"`
	ClashAPI                         *ClashAPI                              `json:"clash_api,omitempty"`
	HostExecutionCapability          *TunnelArtifactHostExecutionCapability `json:"host_execution_capability"`
}

// PreviewProfileArtifactResult is evidence from exactly SourceStateVersion.
// ContentDescriptor is the draft identity; BaseProfileID is never synthesized.
type PreviewProfileArtifactResult struct {
	ContentDescriptor       ProfileContentDescriptor               `json:"content_descriptor"`
	BaseProfileID           *string                                `json:"base_profile_id,omitempty"`
	SourceStateVersion      StateVersion                           `json:"source_state_version"`
	Target                  string                                 `json:"target"`
	ConfigYAML              string                                 `json:"config_yaml"`
	ConfigHash              string                                 `json:"config_hash"`
	Warnings                []string                               `json:"warnings,omitempty"`
	RuntimeRulesApplied     []CompiledRuntimeRule                  `json:"runtime_rules_applied,omitempty"`
	ExecutionSummary        *MihomoExecutionSummary                `json:"execution_summary"`
	HostExecutionCapability *TunnelArtifactHostExecutionCapability `json:"host_execution_capability"`
	ValidUntilUnixSeconds   int64                                  `json:"valid_until_unix_seconds,omitempty"`
	RoutingPolicyEvidence   *RoutingPolicyEvidence                 `json:"routing_policy_evidence,omitempty"`
	RoutingPolicyImpact     *RoutingPolicyImpact                   `json:"routing_policy_impact,omitempty"`
}
