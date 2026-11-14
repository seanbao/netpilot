package appservice

import (
	"errors"
	"fmt"

	"github.com/seanbao/netpilot/internal/model"
)

var errProfileCatalogMutationConflict = errors.New(
	"profile catalog changed after the mutation was reviewed",
)

func validateProfileCatalogMutationOwnerShape(
	owner *model.ProfileCatalogMutationOwner,
	profileID string,
) error {
	if owner == nil {
		// Owner-less records can exist in a pre-owner durable journal. They are
		// decoded so recovery remains possible, but apply rejects them
		// terminally instead of replaying the historical blind write.
		return nil
	}
	if err := owner.CatalogStateVersion.ValidateCommitted(); err != nil {
		return fmt.Errorf("catalog_state_version: %w", err)
	}
	if !validProfileSummaryText(
		owner.CatalogActiveProfileID,
		maxProfileSummaryIDBytes,
		false,
	) {
		return errors.New("catalog_active_profile_id is invalid")
	}
	summary := owner.Summary.ProfileSummary()
	if !validProfileSummaryText(summary.ID, maxProfileSummaryIDBytes, false) ||
		summary.ID != profileID {
		return errors.New("summary.id does not match profile_id")
	}
	if validateCanonicalProfileSourceName(summary.SourceName) != nil ||
		!validProfileSummaryText(summary.Engine, maxProfileSummaryEngineBytes, false) ||
		!validProfileSummaryText(summary.ConfigHash, maxProfileSummaryConfigHashBytes, true) ||
		summary.ImportedAt < 0 ||
		summary.UpdatedAt < 0 ||
		summary.ContentSizeBytes == 0 ||
		summary.ContentSizeBytes > MaxProfileContentBytes ||
		!validCanonicalProfileContentSHA256(summary.ContentSHA256) ||
		summary.NodeCount > maxProfileSummaryItems ||
		summary.ProxyGroupCount > maxProfileSummaryItems ||
		summary.RuleCount > model.MaxProfileRuleItems ||
		summary.WarningCount > maxProfileSummaryItems {
		return errors.New("summary is invalid")
	}
	if summary.Active != (summary.ID == owner.CatalogActiveProfileID) {
		return errors.New("summary.active does not match catalog_active_profile_id")
	}
	return nil
}

func canonicalProfileCatalogMutationOwner(
	owner *model.ProfileCatalogMutationOwner,
) (map[string]any, error) {
	if owner == nil {
		return nil, nil
	}
	summary := owner.Summary
	encodedSummary := map[string]any{
		"content_sha256":     summary.ContentSHA256,
		"content_size_bytes": summary.ContentSizeBytes,
		"engine":             summary.Engine,
		"id":                 summary.ID,
		"source_name":        summary.SourceName,
	}
	if summary.Active {
		encodedSummary["active"] = true
	}
	if summary.ConfigHash != "" {
		encodedSummary["config_hash"] = summary.ConfigHash
	}
	if summary.ImportedUnixSeconds != 0 {
		encodedSummary["imported_unix_seconds"] = summary.ImportedUnixSeconds
	}
	if summary.NodeCount != 0 {
		encodedSummary["node_count"] = summary.NodeCount
	}
	if summary.ProxyGroupCount != 0 {
		encodedSummary["proxy_group_count"] = summary.ProxyGroupCount
	}
	if summary.RuleCount != 0 {
		encodedSummary["rule_count"] = summary.RuleCount
	}
	if summary.UpdatedUnixSeconds != 0 {
		encodedSummary["updated_unix_seconds"] = summary.UpdatedUnixSeconds
	}
	if summary.WarningCount != 0 {
		encodedSummary["warning_count"] = summary.WarningCount
	}
	return map[string]any{
		"catalog_active_profile_id": owner.CatalogActiveProfileID,
		"catalog_state_version": map[string]any{
			"generation": owner.CatalogStateVersion.Generation,
			"lineage":    owner.CatalogStateVersion.Lineage,
		},
		"summary": encodedSummary,
	}, nil
}

func rejectStaleProfileCatalogMutation(
	state *stateFile,
	owner *model.ProfileCatalogMutationOwner,
	currentVersion model.StateVersion,
	reservationVersion model.StateVersion,
) *mutationRejection {
	if owner == nil ||
		currentVersion != reservationVersion ||
		owner.CatalogStateVersion.Lineage != reservationVersion.Lineage ||
		owner.CatalogStateVersion.Generation == ^uint64(0) ||
		owner.CatalogStateVersion.Generation+1 != reservationVersion.Generation ||
		state.LastProfileID != owner.CatalogActiveProfileID {
		return &mutationRejection{
			code:    "conflict",
			message: errProfileCatalogMutationConflict.Error(),
		}
	}
	stored, ok := state.Profiles[owner.Summary.ID]
	if !ok {
		return &mutationRejection{
			code:    "conflict",
			message: errProfileCatalogMutationConflict.Error(),
		}
	}
	actual := profileSummaryFromStored(
		stored,
		owner.Summary.ID == state.LastProfileID,
	)
	if actual != owner.Summary.ProfileSummary() {
		return &mutationRejection{
			code:    "conflict",
			message: errProfileCatalogMutationConflict.Error(),
		}
	}
	return nil
}
