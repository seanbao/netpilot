package appservice

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
)

const (
	maxBuiltInPoliciesPerResponse = 32
	maxRoutingPolicyIssues        = 16
)

var (
	ErrBuiltInPolicyMinimumStateVersion = errors.New(
		"built-in policy snapshot does not cover the minimum state version",
	)
	ErrBuiltInPolicyCatalogInconsistent = errors.New(
		"built-in policy snapshot is internally inconsistent",
	)
)

// ListBuiltInPolicies resolves the immutable Core catalog against one exact
// content-addressed Profile snapshot. It is a pure read and never advances the
// Core generation.
func (s *Service) ListBuiltInPolicies(
	ctx context.Context,
	request model.ListBuiltInPoliciesRequest,
) (*model.BuiltInPolicyCatalog, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(request.ProfileID) == "" ||
		request.ProfileID != strings.TrimSpace(request.ProfileID) ||
		len(request.ProfileID) > 256 {
		return nil, errors.New("list built-in policies: profile_id is invalid")
	}
	if !validCanonicalProfileContentSHA256(request.ExpectedProfileContentSHA256) {
		return nil, errors.New(
			"list built-in policies: expected_profile_content_sha256 is invalid",
		)
	}
	if request.MinimumStateVersion != nil {
		if err := request.MinimumStateVersion.Validate(); err != nil {
			return nil, fmt.Errorf(
				"list built-in policies: minimum_state_version is invalid: %w",
				err,
			)
		}
	}

	store := s.stateStore()
	store.mu.Lock()
	if err := ctx.Err(); err != nil {
		store.mu.Unlock()
		return nil, err
	}
	stored, exists := store.state.Profiles[request.ProfileID]
	if !exists {
		store.mu.Unlock()
		return nil, fmt.Errorf(
			"list built-in policies: %w: %q",
			ErrProfileNotFound,
			request.ProfileID,
		)
	}
	version := store.versionLocked()
	if err := version.Validate(); err != nil || stored.Profile == nil ||
		stored.Profile.ID != request.ProfileID ||
		stored.Profile.ContentSHA256 != stored.ContentRef.ContentSHA256 ||
		stored.Profile.ContentSizeBytes != stored.ContentRef.ContentSizeBytes {
		store.mu.Unlock()
		return nil, fmt.Errorf(
			"list built-in policies: %w: profile %q",
			ErrBuiltInPolicyCatalogInconsistent,
			request.ProfileID,
		)
	}
	if stored.ContentRef.ContentSHA256 != request.ExpectedProfileContentSHA256 {
		store.mu.Unlock()
		return nil, fmt.Errorf(
			"list built-in policies: %w: profile %q",
			ErrProfileContentHashMismatch,
			request.ProfileID,
		)
	}
	if request.MinimumStateVersion != nil &&
		!version.Covers(*request.MinimumStateVersion) {
		store.mu.Unlock()
		return nil, ErrBuiltInPolicyMinimumStateVersion
	}
	profile := cloneProfile(stored.Profile)
	store.mu.Unlock()

	templates := policycatalog.Templates()
	if len(templates) == 0 || len(templates) > maxBuiltInPoliciesPerResponse {
		return nil, ErrBuiltInPolicyCatalogInconsistent
	}
	policies := make([]model.BuiltInPolicyResolution, 0, len(templates))
	for _, template := range templates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		resolved, err := policycatalog.Resolve(profile, template.Ref, policycatalog.ResolveOptions{})
		if err != nil {
			return nil, fmt.Errorf(
				"list built-in policies: %w: resolve %s@%d: %v",
				ErrBuiltInPolicyCatalogInconsistent,
				template.Ref.ID,
				template.Ref.Version,
				err,
			)
		}
		if len(resolved.Issues) > maxRoutingPolicyIssues ||
			(resolved.Bundle == nil) == (len(resolved.Issues) == 0) {
			return nil, fmt.Errorf(
				"list built-in policies: %w: invalid resolution %s@%d",
				ErrBuiltInPolicyCatalogInconsistent,
				template.Ref.ID,
				template.Ref.Version,
			)
		}
		item := model.BuiltInPolicyResolution{
			Ref:                        template.Ref,
			DisplayNameKey:             template.DisplayNameKey,
			DescriptionKey:             template.DescriptionKey,
			IconKey:                    template.IconKey,
			DisplayOrder:               template.DisplayOrder,
			Compatibility:              resolved.Compatibility,
			Issues:                     cloneRoutingPolicyIssues(resolved.Issues),
			RequiresProxyPathSelection: resolved.RequiresProxyPathSelection,
		}
		if resolved.Bundle != nil {
			bundle := model.CloneRoutingPolicyBundle(*resolved.Bundle)
			item.Resolved = &bundle
		}
		policies = append(policies, item)
	}
	return &model.BuiltInPolicyCatalog{
		ProfileID:            profile.ID,
		ProfileContentSHA256: profile.ContentSHA256,
		Policies:             policies,
		StateVersion:         version,
		CatalogSHA256:        policycatalog.CatalogSHA256(),
	}, nil
}

func cloneRoutingPolicyIssues(issues []model.RoutingPolicyIssue) []model.RoutingPolicyIssue {
	if len(issues) == 0 {
		return nil
	}
	cloned := append([]model.RoutingPolicyIssue(nil), issues...)
	for index := range cloned {
		if cloned[index].Path != nil {
			path := *cloned[index].Path
			cloned[index].Path = &path
		}
	}
	return cloned
}
