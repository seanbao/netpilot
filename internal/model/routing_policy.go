package model

// MaxRuntimePolicyPaths bounds one ranking policy, independently of how many
// outlets the source YAML or the user-facing catalogue contains.
const MaxRuntimePolicyPaths = 256

// DefaultPolicyPaths takes a bounded window of the ordered outlet catalogue.
// Explicit selections are validated separately and may name any catalogue item.
func DefaultPolicyPaths(available []PathRef) []PathRef {
	n := min(len(available), MaxRuntimePolicyPaths)
	return available[:n:n]
}

type RoutingPolicyMode string

const (
	RoutingPolicyModeBuiltIn RoutingPolicyMode = "built_in"
	RoutingPolicyModeCustom  RoutingPolicyMode = "custom"
)

type RoutingPolicyMigrationState string

const (
	RoutingPolicyMigrationNotRequired                RoutingPolicyMigrationState = "not_required"
	RoutingPolicyMigrationLegacyHostPreferenceNeeded RoutingPolicyMigrationState = "legacy_host_preference_required"
	RoutingPolicyMigrationAdopted                    RoutingPolicyMigrationState = "adopted"
)

type RoutingPolicyCompatibility string

const (
	RoutingPolicyCompatibilityApplicable          RoutingPolicyCompatibility = "applicable"
	RoutingPolicyCompatibilityNeedsPathSelection  RoutingPolicyCompatibility = "needs_path_selection"
	RoutingPolicyCompatibilityProfileChanged      RoutingPolicyCompatibility = "profile_changed"
	RoutingPolicyCompatibilityTemplateUnavailable RoutingPolicyCompatibility = "template_unavailable"
	RoutingPolicyCompatibilityMigrationRequired   RoutingPolicyCompatibility = "migration_required"
)

type BuiltInPolicyRef struct {
	ID      string `json:"id"`
	Version uint32 `json:"version"`
}

type RoutingPolicyIssue struct {
	Code       string   `json:"code"`
	MessageKey string   `json:"message_key"`
	Field      string   `json:"field,omitempty"`
	Path       *PathRef `json:"path,omitempty"`
}

type RoutingPolicyBundle struct {
	ProfileID                    string                      `json:"profile_id"`
	Mode                         RoutingPolicyMode           `json:"mode"`
	BuiltIn                      *BuiltInPolicyRef           `json:"built_in,omitempty"`
	RuntimePolicy                RuntimePolicy               `json:"runtime_policy"`
	DynamicRulesEnabled          *bool                       `json:"dynamic_rules_enabled,omitempty"`
	PolicySHA256                 string                      `json:"policy_sha256,omitempty"`
	ResolvedProfileContentSHA256 string                      `json:"resolved_profile_content_sha256"`
	Compatibility                RoutingPolicyCompatibility  `json:"compatibility"`
	Issues                       []RoutingPolicyIssue        `json:"issues,omitempty"`
	MigrationState               RoutingPolicyMigrationState `json:"migration_state"`
}

type ListBuiltInPoliciesRequest struct {
	ProfileID                    string        `json:"profile_id"`
	ExpectedProfileContentSHA256 string        `json:"expected_profile_content_sha256"`
	MinimumStateVersion          *StateVersion `json:"minimum_state_version,omitempty"`
}

type BuiltInPolicyResolution struct {
	Ref                        BuiltInPolicyRef           `json:"ref"`
	DisplayNameKey             string                     `json:"display_name_key"`
	DescriptionKey             string                     `json:"description_key"`
	IconKey                    string                     `json:"icon_key"`
	DisplayOrder               uint32                     `json:"display_order"`
	Compatibility              RoutingPolicyCompatibility `json:"compatibility"`
	Resolved                   *RoutingPolicyBundle       `json:"resolved,omitempty"`
	Issues                     []RoutingPolicyIssue       `json:"issues,omitempty"`
	RequiresProxyPathSelection bool                       `json:"requires_proxy_path_selection"`
}

type BuiltInPolicyCatalog struct {
	ProfileID            string                    `json:"profile_id"`
	ProfileContentSHA256 string                    `json:"profile_content_sha256"`
	Policies             []BuiltInPolicyResolution `json:"policies"`
	StateVersion         StateVersion              `json:"state_version"`
	CatalogSHA256        string                    `json:"catalog_sha256"`
}

type RoutingPolicyAuthority struct {
	Version                 uint32                      `json:"version"`
	MigrationState          RoutingPolicyMigrationState `json:"migration_state"`
	AdoptionWitnessSHA256   string                      `json:"adoption_witness_sha256,omitempty"`
	AdoptedCoreStateVersion *StateVersion               `json:"adopted_core_state_version,omitempty"`
}

type RoutingPolicyEvidence struct {
	PolicySHA256         string            `json:"policy_sha256"`
	Mode                 RoutingPolicyMode `json:"mode"`
	BuiltIn              *BuiltInPolicyRef `json:"built_in,omitempty"`
	DynamicRulesEnabled  *bool             `json:"dynamic_rules_enabled,omitempty"`
	ProfileContentSHA256 string            `json:"profile_content_sha256"`
}

type RoutingPolicyImpact struct {
	OldProfileContentSHA256 string                     `json:"old_profile_content_sha256"`
	NewProfileContentSHA256 string                     `json:"new_profile_content_sha256"`
	OldPolicySHA256         string                     `json:"old_policy_sha256"`
	NewPolicySHA256         string                     `json:"new_policy_sha256"`
	Compatibility           RoutingPolicyCompatibility `json:"compatibility"`
	Issues                  []RoutingPolicyIssue       `json:"issues,omitempty"`
	RequiresUserDecision    bool                       `json:"requires_user_decision"`
}

func CloneRoutingPolicyEvidence(evidence *RoutingPolicyEvidence) *RoutingPolicyEvidence {
	if evidence == nil {
		return nil
	}
	cloned := *evidence
	if evidence.BuiltIn != nil {
		ref := *evidence.BuiltIn
		cloned.BuiltIn = &ref
	}
	if evidence.DynamicRulesEnabled != nil {
		value := *evidence.DynamicRulesEnabled
		cloned.DynamicRulesEnabled = &value
	}
	return &cloned
}

type AdoptLegacyRoutingPolicyAuthorityRequest struct {
	ExpectedCatalogStateVersion StateVersion     `json:"expected_catalog_state_version"`
	LegacyHostStateVersion      HostStateVersion `json:"legacy_host_state_version"`
	LegacyPreferencesGeneration uint64           `json:"legacy_preferences_generation"`
	LegacySmartRouting          *bool            `json:"legacy_smart_routing,omitempty"`
}

func CloneRoutingPolicyBundle(bundle RoutingPolicyBundle) RoutingPolicyBundle {
	cloned := bundle
	if bundle.BuiltIn != nil {
		value := *bundle.BuiltIn
		cloned.BuiltIn = &value
	}
	if bundle.DynamicRulesEnabled != nil {
		value := *bundle.DynamicRulesEnabled
		cloned.DynamicRulesEnabled = &value
	}
	cloned.RuntimePolicy.CandidatePaths = append(
		[]PathRef(nil),
		bundle.RuntimePolicy.CandidatePaths...,
	)
	cloned.Issues = append([]RoutingPolicyIssue(nil), bundle.Issues...)
	for index, issue := range bundle.Issues {
		if issue.Path != nil {
			path := *issue.Path
			cloned.Issues[index].Path = &path
		}
	}
	return cloned
}
