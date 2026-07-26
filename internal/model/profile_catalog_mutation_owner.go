package model

// ProfileCatalogMutationOwner is the immutable catalogue snapshot which
// authorized one rename/delete request. Its JSON field names intentionally
// mirror the protobuf source names because the complete value participates in
// the cross-language mutation fingerprint.
type ProfileCatalogMutationOwner struct {
	CatalogActiveProfileID string                        `json:"catalog_active_profile_id"`
	CatalogStateVersion    StateVersion                  `json:"catalog_state_version"`
	Summary                ProfileCatalogMutationSummary `json:"summary"`
}

// ProfileCatalogMutationSummary mirrors the bounded ProfileSummary wire
// projection. imported/updated use their protobuf source names here; the
// ordinary ProfileSummary model retains its public JSON compatibility names.
type ProfileCatalogMutationSummary struct {
	Active              bool   `json:"active"`
	ConfigHash          string `json:"config_hash"`
	ContentSHA256       string `json:"content_sha256"`
	ContentSizeBytes    uint64 `json:"content_size_bytes"`
	Engine              string `json:"engine"`
	ID                  string `json:"id"`
	ImportedUnixSeconds int64  `json:"imported_unix_seconds"`
	NodeCount           uint32 `json:"node_count"`
	ProxyGroupCount     uint32 `json:"proxy_group_count"`
	RuleCount           uint32 `json:"rule_count"`
	SourceName          string `json:"source_name"`
	UpdatedUnixSeconds  int64  `json:"updated_unix_seconds"`
	WarningCount        uint32 `json:"warning_count"`
}

func (summary ProfileCatalogMutationSummary) ProfileSummary() ProfileSummary {
	return ProfileSummary{
		ID:               summary.ID,
		SourceName:       summary.SourceName,
		Engine:           summary.Engine,
		ConfigHash:       summary.ConfigHash,
		ImportedAt:       summary.ImportedUnixSeconds,
		UpdatedAt:        summary.UpdatedUnixSeconds,
		ContentSizeBytes: summary.ContentSizeBytes,
		ContentSHA256:    summary.ContentSHA256,
		NodeCount:        summary.NodeCount,
		ProxyGroupCount:  summary.ProxyGroupCount,
		RuleCount:        summary.RuleCount,
		WarningCount:     summary.WarningCount,
		Active:           summary.Active,
	}
}

func ProfileCatalogMutationSummaryFrom(summary ProfileSummary) ProfileCatalogMutationSummary {
	return ProfileCatalogMutationSummary{
		Active:              summary.Active,
		ConfigHash:          summary.ConfigHash,
		ContentSHA256:       summary.ContentSHA256,
		ContentSizeBytes:    summary.ContentSizeBytes,
		Engine:              summary.Engine,
		ID:                  summary.ID,
		ImportedUnixSeconds: summary.ImportedAt,
		NodeCount:           summary.NodeCount,
		ProxyGroupCount:     summary.ProxyGroupCount,
		RuleCount:           summary.RuleCount,
		SourceName:          summary.SourceName,
		UpdatedUnixSeconds:  summary.UpdatedAt,
		WarningCount:        summary.WarningCount,
	}
}
