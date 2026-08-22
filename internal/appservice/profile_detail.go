package appservice

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
)

var (
	ErrProfileDetailMinimumStateVersion = errors.New(
		"profile detail snapshot does not cover the minimum state version",
	)
	ErrProfileDetailInconsistent = errors.New(
		"profile detail snapshot is internally inconsistent",
	)
)

// GetProfileDetail returns one content-addressed typed profile snapshot.
// Profile, actual raw-content descriptor, update time, and StateVersion are
// captured under the store lock once; this pure read never advances version.
func (s *Service) GetProfileDetail(
	ctx context.Context,
	request model.GetProfileDetailRequest,
) (*model.ProfileDetail, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(request.ProfileID) == "" ||
		request.ProfileID != strings.TrimSpace(request.ProfileID) ||
		len(request.ProfileID) > 256 {
		return nil, errors.New("get profile detail: profile_id is invalid")
	}
	if !validCanonicalProfileContentSHA256(request.ExpectedContentSHA256) {
		return nil, errors.New(
			"get profile detail: expected_content_sha256 is invalid",
		)
	}
	if request.MinimumStateVersion != nil {
		if err := request.MinimumStateVersion.Validate(); err != nil {
			return nil, fmt.Errorf(
				"get profile detail: minimum_state_version is invalid: %w",
				err,
			)
		}
	}

	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stored, exists := store.state.Profiles[request.ProfileID]
	if !exists {
		return nil, fmt.Errorf(
			"get profile detail: %w: %q",
			ErrProfileNotFound,
			request.ProfileID,
		)
	}
	version := store.versionLocked()
	if err := version.Validate(); err != nil {
		return nil, fmt.Errorf(
			"get profile detail: %w: state version: %v",
			ErrProfileDetailInconsistent,
			err,
		)
	}
	if stored.Profile == nil ||
		stored.Profile.ID != request.ProfileID ||
		stored.Profile.ContentSizeBytes != stored.ContentRef.ContentSizeBytes ||
		stored.Profile.ContentSHA256 != stored.ContentRef.ContentSHA256 ||
		stored.UpdatedAt < 0 {
		return nil, fmt.Errorf(
			"get profile detail: %w: profile %q",
			ErrProfileDetailInconsistent,
			request.ProfileID,
		)
	}
	if err := validateProfileContentBody([]byte(stored.Content), stored.ContentRef); err != nil {
		return nil, fmt.Errorf(
			"get profile detail: %w: profile %q blob: %v",
			ErrProfileDetailInconsistent,
			request.ProfileID,
			err,
		)
	}
	if stored.ContentRef.ContentSHA256 != request.ExpectedContentSHA256 {
		return nil, fmt.Errorf(
			"get profile detail: %w: profile %q",
			ErrProfileContentHashMismatch,
			request.ProfileID,
		)
	}
	if request.MinimumStateVersion != nil &&
		!version.Covers(*request.MinimumStateVersion) {
		return nil, fmt.Errorf(
			"get profile detail: %w",
			ErrProfileDetailMinimumStateVersion,
		)
	}
	return &model.ProfileDetail{
		Profile:      projectProfileReadModel(stored.Profile, stored.Content),
		UpdatedAt:    stored.UpdatedAt,
		StateVersion: version,
	}, nil
}
