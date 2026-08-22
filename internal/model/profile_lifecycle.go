package model

type ProfileSubscriptionMetadata struct {
	URL                    string `json:"url"`
	DisplayURL             string `json:"display_url"`
	URLSHA256              string `json:"url_sha256"`
	SourceID               string `json:"source_id,omitempty"`
	TrustedLANHTTPS        bool   `json:"trusted_lan_https,omitempty"`
	LastAppliedUnixSeconds int64  `json:"last_applied_unix_seconds,omitempty"`
	LastContentSHA256      string `json:"last_content_sha256,omitempty"`
}

func (source ProfileSubscriptionMetadata) EffectiveSourceID() string {
	if source.SourceID != "" {
		return source.SourceID
	}
	return source.URLSHA256
}

type ProfileRevisionSummary struct {
	RevisionID       string `json:"revision_id"`
	SourceName       string `json:"source_name"`
	ContentSHA256    string `json:"content_sha256"`
	SavedUnixSeconds int64  `json:"saved_unix_seconds"`
	NodeCount        uint32 `json:"node_count"`
	RuleCount        uint32 `json:"rule_count"`
}

type ProfileLifecycle struct {
	ProfileID             string
	ConfigurationRevision string
	RepairStateRevision   string
	Revisions             []ProfileRevisionSummary
	Subscription          *ProfileSubscriptionMetadata
}

type GetProfileRevisionRequest struct {
	ProfileID                     string
	RevisionID                    string
	ExpectedConfigurationRevision string
	OffsetBytes                   uint64
	MaxChunkBytes                 uint32
}

type ProfileRevisionChunk struct {
	BackupDescriptor ProfileContentDescriptor
	OffsetBytes      uint64
	Chunk            []byte
	Complete         bool
}

type ProfileUpdateKind string

const (
	ProfileUpdateYAML     ProfileUpdateKind = "PROFILE_UPDATE_KIND_YAML"
	ProfileUpdateBackup   ProfileUpdateKind = "PROFILE_UPDATE_KIND_BACKUP"
	ProfileUpdateRevision ProfileUpdateKind = "PROFILE_UPDATE_KIND_REVISION"
)

// Lexical field order matches the canonical typed mutation fingerprint.
type ProfileUpdateCommand struct {
	ContentDescriptor              *ProfileContentDescriptor `json:"content_descriptor,omitempty"`
	ExpectedConfigurationRevision  string                    `json:"expected_configuration_revision,omitempty"`
	ExpectedRepairStateRevision    string                    `json:"expected_repair_state_revision,omitempty"`
	ExpectedSubscriptionSourceID   string                    `json:"expected_subscription_source_id,omitempty"`
	Kind                           ProfileUpdateKind         `json:"kind"`
	NewSubscriptionTrustedLANHTTPS bool                      `json:"new_subscription_trusted_lan_https,omitempty"`
	NewSubscriptionURL             string                    `json:"new_subscription_url,omitempty"`
	ProfileID                      *string                   `json:"profile_id,omitempty"`
	RevisionID                     string                    `json:"revision_id,omitempty"`
	SourceName                     string                    `json:"source_name,omitempty"`
	SubscriptionURLSHA256          string                    `json:"subscription_url_sha256,omitempty"`
}

type ApplyProfileUpdateRequest struct {
	Command ProfileUpdateCommand `json:"command"`
}

// ProfileUpdateSettingsSummary excludes YAML, overlay targets and package names.
// Policy ownership is the actual current or ephemeral candidate profile owner.
type ProfileUpdateSettingsSummary struct {
	RoutingPolicy        RoutingPolicyBundle
	OverlayRuleCount     uint32
	AppScopeMode         AppVpnScopeMode
	AppScopePackageCount uint32
}

type ProfileUpdatePreview struct {
	Profile                       *Profile
	ExpectedConfigurationRevision string
	ExpectedRepairStateRevision   string
	RestoredRepairInputCount      uint32
	PreservesUserConfiguration    bool
	RestoredRuleCount             uint32
	Warnings                      []string
	CurrentSettings               *ProfileUpdateSettingsSummary
	CandidateSettings             *ProfileUpdateSettingsSummary
	OverlayRulesChanged           bool
	AppScopeSelectionChanged      bool
}

type UpdateProfileSubscriptionRequest struct {
	ExpectedConfigurationRevision string  `json:"expected_configuration_revision"`
	ProfileID                     string  `json:"profile_id"`
	TrustedLANHTTPS               bool    `json:"trusted_lan_https,omitempty"`
	URL                           *string `json:"url"`
}
