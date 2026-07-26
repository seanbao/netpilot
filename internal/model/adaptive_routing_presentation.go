package model

// AdaptiveRoutingPolicySummary is the bounded Core-owned presentation of one
// CanonicalPolicySpec. UI clients render this projection instead of compiling
// or interpreting legacy RuntimePolicy parameters themselves.
type AdaptiveRoutingPolicySummary struct {
	SchemaVersion             uint32 `json:"schema_version"`
	CanonicalPolicySHA256     string `json:"canonical_policy_sha256"`
	AdaptiveScope             string `json:"adaptive_scope"`
	EnforcementMode           string `json:"enforcement_mode"`
	OptimizationEnabled       bool   `json:"optimization_enabled"`
	AllowedPathCount          int    `json:"allowed_path_count"`
	DirectAllowed             bool   `json:"direct_allowed"`
	ProxyAllowed              bool   `json:"proxy_allowed"`
	ConnectionFallbackEnabled bool   `json:"connection_fallback_enabled"`
	MaxParallelAttempts       int    `json:"max_parallel_attempts"`
}

type AdaptiveRoutingMigrationState string

const (
	AdaptiveRoutingMigrationNotRequired     AdaptiveRoutingMigrationState = "not_required"
	AdaptiveRoutingMigrationPreviewRequired AdaptiveRoutingMigrationState = "preview_required"
	AdaptiveRoutingMigrationApplied         AdaptiveRoutingMigrationState = "applied"
)

// AdaptiveRoutingMigrationPreview describes an exact v1 built-in to v2 model
// transition. It is a read projection; the existing fenced built-in selection
// mutation performs the atomic commit and therefore preserves v1 on failure.
type AdaptiveRoutingMigrationPreview struct {
	State                        AdaptiveRoutingMigrationState `json:"state"`
	SourceModelVersion           uint32                        `json:"source_model_version"`
	TargetModelVersion           uint32                        `json:"target_model_version"`
	TargetBuiltIn                *BuiltInPolicyRef             `json:"target_built_in,omitempty"`
	CurrentCanonicalPolicySHA256 string                        `json:"current_canonical_policy_sha256"`
	TargetCanonicalPolicySHA256  string                        `json:"target_canonical_policy_sha256"`
	BehaviorEquivalent           bool                          `json:"behavior_equivalent"`
	SelectedProxyPath            *PathRef                      `json:"selected_proxy_path,omitempty"`
}

func CloneAdaptiveRoutingMigrationPreview(
	preview *AdaptiveRoutingMigrationPreview,
) *AdaptiveRoutingMigrationPreview {
	if preview == nil {
		return nil
	}
	cloned := *preview
	if preview.TargetBuiltIn != nil {
		ref := *preview.TargetBuiltIn
		cloned.TargetBuiltIn = &ref
	}
	if preview.SelectedProxyPath != nil {
		path := *preview.SelectedProxyPath
		cloned.SelectedProxyPath = &path
	}
	return &cloned
}
