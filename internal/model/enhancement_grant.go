package model

// Enhancement grants are desired, reviewed metadata. They never attest to a
// native installation, source owner, network context or permission to execute.
// The runtime must independently admit a current trusted binding before use.
type EnhancementGrantRecord struct {
	SchemaVersion   uint32                      `json:"schema_version"`
	ID              string                      `json:"id"`
	Revision        uint64                      `json:"revision"`
	IdentitySHA256  string                      `json:"identity_sha256"`
	Source          EnhancementGrantSource      `json:"source"`
	Scope           EnhancementGrantScope       `json:"scope"`
	Permissions     EnhancementGrantPermissions `json:"permissions"`
	Origin          string                      `json:"origin"`
	ReviewSHA256    string                      `json:"review_sha256"`
	CreatedAtUnixMS int64                       `json:"created_at_unix_ms"`
	ExpiresAtUnixMS int64                       `json:"expires_at_unix_ms,omitempty"`
}

type EnhancementGrantSource struct {
	ProfileID             string `json:"profile_id"`
	ContentSHA256         string `json:"content_sha256"`
	ConfigurationRevision string `json:"configuration_revision"`
}

// Exactly one arm is present. There is deliberately no all_rules arm. Rule
// indexes and display names cannot substitute for semantic identity.
type EnhancementGrantScope struct {
	Kind   string                         `json:"kind"`
	Rule   *EnhancementGrantRuleBinding   `json:"rule,omitempty"`
	Target *EnhancementGrantTargetBinding `json:"target,omitempty"`
	Group  *EnhancementGrantGroupBinding  `json:"group,omitempty"`
}

// Specificity orders matching declarations for a single rule occurrence.
// Only the unique highest scope may be checked for execution. A broader
// grant cannot lend it permissions or take over if that check fails.
func (s EnhancementGrantScope) Specificity() int {
	switch s.Kind {
	case "target":
		return 3
	case "rule":
		return 2
	case "group":
		return 1
	default:
		return 0
	}
}

type EnhancementGrantRuleBinding struct {
	RuleSpace string `json:"rule_space"`
	// BindingOrdinal identifies one actual output occurrence in the current
	// trusted capture. Identical predicates and SUB-RULE outputs remain distinct;
	// this position alone never supplies semantic or configuration authority.
	BindingOrdinal        uint32                        `json:"binding_ordinal"`
	RuleFingerprint       string                        `json:"rule_fingerprint"`
	Kind                  string                        `json:"kind"`
	Value                 string                        `json:"value"`
	OriginalAdapterType   string                        `json:"original_adapter_type"`
	OriginalAdapter       string                        `json:"original_adapter"`
	OriginalAdapterSHA256 string                        `json:"original_adapter_sha256"`
	OriginalGroup         *EnhancementGrantGroupBinding `json:"original_group,omitempty"`
	// Stable contents of actual rule providers, not their process publication.
	// Empty legacy records cannot be automatically resumed for RULE-SET scopes.
	RuleProviderSemanticSHA256 string `json:"rule_provider_semantic_sha256,omitempty"`
}

// This is the semantic identity of a reviewed group, not a native runtime
// generation, a flattened pool or an execution lease. The current trusted
// capture supplies its semantic and ordered-member hashes.
type EnhancementGrantGroupBinding struct {
	Name            string `json:"name"`
	SemanticSHA256  string `json:"semantic_sha256"`
	MemberSetSHA256 string `json:"member_set_sha256"`
}

// Kept independent from routing to avoid model/routing import cycles. Core
// validates these fields using the canonical routing TargetIdentity validator.
type EnhancementGrantTargetBinding struct {
	Kind     string                      `json:"kind"`
	Value    string                      `json:"value"`
	Port     uint16                      `json:"port"`
	Protocol string                      `json:"protocol"`
	Family   string                      `json:"family"`
	Rule     EnhancementGrantRuleBinding `json:"rule"`
}

// Required presence distinguishes explicit denial from missing review. Group
// membership (including DIRECT) never supplies a direction permission.
type EnhancementGrantPermissions struct {
	WithinOriginalGroup *bool                          `json:"within_original_group"`
	OtherGroups         []EnhancementGrantGroupBinding `json:"other_groups"`
	DirectToProxy       *bool                          `json:"direct_to_proxy"`
	ProxyToDirect       *bool                          `json:"proxy_to_direct"`
	ActiveProbe         *bool                          `json:"active_probe"`
	Hedge               *bool                          `json:"hedge"`
	// Pre-8362 ActiveProbe meant "save intent". Requiring a second,
	// hash-bound field preserves both the original digest and its meaning.
	BackgroundHandshake bool `json:"background_handshake,omitempty"`
}

// Background comparison can never authorize an exit. A fresh review has
// to include a cross-direction pair as well as explicit network contact.
func (p EnhancementGrantPermissions) AllowsBackgroundHandshake() bool {
	return p.BackgroundHandshake && p.ActiveProbe != nil && *p.ActiveProbe &&
		(p.ProxyToDirect != nil && *p.ProxyToDirect ||
			p.DirectToProxy != nil && *p.DirectToProxy && len(p.OtherGroups) == 1)
}

const (
	EnhancementGrantActive                = "active"
	EnhancementGrantNeedsReview           = "needs_review"
	EnhancementGrantRevoked               = "revoked"
	EnhancementGrantExpired               = "expired"
	EnhancementGrantImportedPendingReview = "imported_pending_review"
	EnhancementMigrationPendingReview     = "pending_review"
)

// The local owner may differ from immutable Source.ProfileID after portable
// import. Such a record stays imported_pending_review; provenance is not edited.
type EnhancementGrantSlot struct {
	ProfileID       string                  `json:"profile_id"`
	ScopeSHA256     string                  `json:"scope_sha256"`
	Revision        uint64                  `json:"revision"`
	State           string                  `json:"state"`
	Reason          string                  `json:"reason"`
	ChangedAtUnixMS int64                   `json:"changed_at_unix_ms"`
	Record          *EnhancementGrantRecord `json:"record,omitempty"`
}

type EnhancementMigrationReview struct {
	State  string `json:"state"`
	Reason string `json:"reason"`
}

// Epoch is separate from content-addressed configuration revisions. Removed
// slots use the collection epoch as their bounded tombstone floor. Revision
// fences also include Core lineage, so recovery cannot revive an old review.
type EnhancementGrantCollection struct {
	SchemaVersion uint32                                `json:"schema_version"`
	Epoch         uint64                                `json:"epoch"`
	ClockUnixMS   int64                                 `json:"clock_unix_ms"`
	Migration     map[string]EnhancementMigrationReview `json:"migration"`
	Slots         []EnhancementGrantSlot                `json:"slots"`
}
