package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

const generatedProfileIDAttempts = 16

var (
	errProfileCapacity            = errors.New("profile capacity reached")
	errProfileIDGeneration        = errors.New("profile ID generation failed")
	ErrProfileContentHashMismatch = errors.New("profile content hash mismatch")
	ErrProfileContentTooLarge     = errors.New("profile content exceeds read limit")
)

func (s *Service) ImportProfile(ctx context.Context, req model.ImportProfileRequest) (*model.Profile, error) {
	profile, _, err := parseValidatedProfileRequest(ctx, req)
	return profile, err
}

func parseValidatedProfileRequest(ctx context.Context, req model.ImportProfileRequest) (*model.Profile, *clash.Config, error) {
	profile, cfg, err := parseProfileRequest(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	if err := cfg.ValidateProxyGroupTargets(); err != nil {
		return nil, nil, err
	}
	return profile, cfg, nil
}

func parseProfileRequest(ctx context.Context, req model.ImportProfileRequest) (*model.Profile, *clash.Config, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if err := validateProfileContentInput(req.Content); err != nil {
		return nil, nil, fmt.Errorf("import profile: %w", err)
	}
	sourceName, err := normalizeProfileSourceName(req.SourceName, "inline")
	if err != nil {
		return nil, nil, fmt.Errorf("import profile: %w", err)
	}
	profile, cfg, err := clash.ImportProfile(sourceName, []byte(req.Content))
	if err != nil {
		return nil, nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	applyProfileContentMetadata(profile, req.Content)
	return profile, cfg, nil
}

func (s *Service) ImportProfileFile(ctx context.Context, path string) (*model.Profile, error) {
	content, err := readProfileContentFile(ctx, path)
	if err != nil {
		return nil, err
	}
	return s.ImportProfile(ctx, model.ImportProfileRequest{
		SourceName: path,
		Content:    content,
	})
}

func (s *Service) SaveProfile(ctx context.Context, req model.ImportProfileRequest) (*model.Profile, error) {
	profile, cfg, err := parseValidatedProfileRequest(ctx, req)
	if err != nil {
		return nil, err
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	candidate := cloneStateFile(store.state)
	explicitUpdate := req.ProfileID != nil
	profile, err = s.applyImportedProfileSave(&candidate, req, profile, cfg, time.Now())
	if err != nil {
		return nil, err
	}
	if err := store.mutateAndSaveLocked(func() { store.state = candidate }); err != nil {
		return nil, err
	}
	if explicitUpdate {
		delete(store.liveObservations, profile.ID)
	}
	return cloneProfile(profile), nil
}

func (s *Service) applyImportedProfileSave(
	state *stateFile,
	req model.ImportProfileRequest,
	imported *model.Profile,
	cfg *clash.Config,
	now time.Time,
) (*model.Profile, error) {
	if state == nil || imported == nil {
		return nil, errors.New("save profile: imported profile is missing")
	}
	profile := cloneProfile(imported)
	if err := validateCanonicalProfileSourceName(profile.SourceName); err != nil {
		return nil, fmt.Errorf("save profile: %w", err)
	}
	profileID := ""
	creating := req.ProfileID == nil
	if creating {
		if req.ExpectedProfileContentSHA256 != nil {
			return nil, errors.New("save profile: expected_profile_content_sha256 is forbidden for create")
		}
		if len(state.Profiles) >= maxProfiles {
			return nil, fmt.Errorf("%w: save profile: profile limit %d reached", errProfileCapacity, maxProfiles)
		}
		var err error
		profileID, err = s.nextAvailableProfileID(state)
		if err != nil {
			return nil, err
		}
	} else {
		profileID = *req.ProfileID
		if strings.TrimSpace(profileID) == "" ||
			strings.TrimSpace(profileID) != profileID ||
			len(profileID) > 256 {
			return nil, errors.New("save profile: profile_id is invalid")
		}
		existing, exists := state.Profiles[profileID]
		if !exists {
			return nil, fmt.Errorf("save profile: %w: %q", ErrProfileNotFound, profileID)
		}
		if req.ExpectedProfileContentSHA256 == nil ||
			!canonicalSHA256String(*req.ExpectedProfileContentSHA256) {
			return nil, errors.New("save profile: expected_profile_content_sha256 is required for update")
		}
		if existing.Profile == nil {
			return nil, fmt.Errorf("save profile: existing profile %q is invalid", profileID)
		}
		if existing.ContentRef.ContentSHA256 != *req.ExpectedProfileContentSHA256 {
			return nil, fmt.Errorf(
				"save profile: %w: expected %q",
				ErrProfileContentHashMismatch,
				*req.ExpectedProfileContentSHA256,
			)
		}
	}
	existing := state.Profiles[profileID]
	profile.ID = profileID
	if !creating && (existing.Profile == nil || existing.Profile.ConfigHash != profile.ConfigHash) {
		delete(state.DecisionCache, profileID)
		delete(state.Observations, profileID)
		delete(state.MetricSamples, profileID)
		delete(state.MetricSampleRetentionSaturated, profileID)
		delete(state.RuntimeChanges, profileID)
		delete(state.RuntimeChangeRetentionSaturated, profileID)
		delete(state.RuntimeChangeSequence, profileID)
	}
	state.Profiles[profileID] = storedProfile{
		SelectorOverrides: pruneSelectorOverrides(existing.SelectorOverrides, cfg),
		TransferControls:  cloneTargetTransferControls(existing.TransferControls),
		RepairInputs:      cloneProfileRepairInputs(existing.RepairInputs),
		Profile:           cloneProfile(profile),
		ContentRef:        profileContentDescriptor(req.Content),
		Content:           req.Content,
		UpdatedAt:         now.Unix(),
		Subscription:      existing.Subscription,
		History:           existing.History,
	}
	if creating {
		state.LastProfileID = profileID
	}
	if _, exists := state.RuntimePolicy[profileID]; !exists {
		state.RuntimePolicy[profileID] = defaultRuntimePolicy(profileID, availablePaths(profile))
	}
	if state.RoutingPolicyAuthority.MigrationState != model.RoutingPolicyMigrationAdopted {
		setLegacyRoutingPolicyProjection(state, profile, state.RuntimePolicy[profileID])
	}
	return profile, nil
}

func (s *Service) nextAvailableProfileID(state *stateFile) (string, error) {
	generator := s.newProfileID
	if generator == nil {
		generator = generateOpaqueProfileID
	}
	for attempt := 0; attempt < generatedProfileIDAttempts; attempt++ {
		profileID, err := generator()
		if err != nil {
			return "", fmt.Errorf("%w: %v", errProfileIDGeneration, err)
		}
		if !validGeneratedProfileID(profileID) {
			return "", fmt.Errorf("%w: generated identity is not profile_<32 lowercase hex>", errProfileIDGeneration)
		}
		if _, exists := state.Profiles[profileID]; !exists {
			return profileID, nil
		}
	}
	return "", fmt.Errorf("%w: %d consecutive identity collisions", errProfileIDGeneration, generatedProfileIDAttempts)
}

func validGeneratedProfileID(profileID string) bool {
	if len(profileID) != len("profile_")+32 || !strings.HasPrefix(profileID, "profile_") {
		return false
	}
	encoded := strings.TrimPrefix(profileID, "profile_")
	if encoded != strings.ToLower(encoded) {
		return false
	}
	decoded, err := hex.DecodeString(encoded)
	return err == nil && len(decoded) == 16
}

func (s *Service) ListProfiles(ctx context.Context) (*model.ProfileList, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return listProfilesLocked(store), nil
}

func (s *Service) ActivateProfile(ctx context.Context, req model.ProfileIDRequest) (*model.ProfileRecord, error) {
	_ = ctx
	profileID := strings.TrimSpace(req.ProfileID)
	if profileID == "" {
		return nil, fmt.Errorf("profile_id is required")
	}
	store := s.stateStore()
	store.mu.Lock()
	stored, ok := store.state.Profiles[profileID]
	if !ok {
		store.mu.Unlock()
		return nil, fmt.Errorf("profile %q not found", profileID)
	}
	stored = cloneStoredProfile(stored)
	err := store.mutateAndSaveLocked(func() {
		store.state.LastProfileID = profileID
		stored.UpdatedAt = time.Now().Unix()
		store.state.Profiles[profileID] = stored
	})
	store.mu.Unlock()
	if err != nil {
		return nil, err
	}
	record := profileRecordFromStored(stored, true)
	return &record, nil
}

func listProfilesLocked(store *stateStore) *model.ProfileList {
	return listProfilesFromState(store.state, store.versionLocked())
}

func listProfilesFromState(state stateFile, version model.StateVersion) *model.ProfileList {
	summaries := make([]model.ProfileSummary, 0, len(state.Profiles))
	for id, stored := range state.Profiles {
		summaries = append(
			summaries,
			profileSummaryFromStored(stored, id == state.LastProfileID),
		)
	}
	sort.SliceStable(summaries, func(i, j int) bool {
		if summaries[i].Active != summaries[j].Active {
			return summaries[i].Active
		}
		if summaries[i].UpdatedAt != summaries[j].UpdatedAt {
			return summaries[i].UpdatedAt > summaries[j].UpdatedAt
		}
		return summaries[i].ID < summaries[j].ID
	})
	return &model.ProfileList{
		ActiveProfileID: state.LastProfileID,
		Profiles:        summaries,
		StateVersion:    version,
	}
}

func profileSummaryFromStored(stored storedProfile, active bool) model.ProfileSummary {
	profile := stored.Profile
	if profile == nil {
		return model.ProfileSummary{
			UpdatedAt: stored.UpdatedAt,
			Active:    active,
		}
	}
	return model.ProfileSummary{
		ID:               profile.ID,
		SourceName:       profile.SourceName,
		Engine:           profile.Engine,
		ConfigHash:       profile.ConfigHash,
		ImportedAt:       profile.ImportedAt,
		UpdatedAt:        stored.UpdatedAt,
		ContentSizeBytes: stored.ContentRef.ContentSizeBytes,
		ContentSHA256:    stored.ContentRef.ContentSHA256,
		NodeCount:        uint32(len(profile.Nodes)),
		ProxyGroupCount:  uint32(len(profile.ProxyGroups)),
		RuleCount:        uint32(len(profile.Rules)),
		WarningCount:     uint32(len(profile.Warnings)),
		Active:           active,
	}
}

func profileRecordFromStored(stored storedProfile, active bool) model.ProfileRecord {
	profile := projectProfileReadModel(stored.Profile, stored.Content)
	if profile != nil {
		profile.ContentSizeBytes = stored.ContentRef.ContentSizeBytes
		profile.ContentSHA256 = stored.ContentRef.ContentSHA256
	}
	return model.ProfileRecord{
		Profile:   profile,
		UpdatedAt: stored.UpdatedAt,
		Active:    active,
	}
}

func mostRecentProfileID(profiles map[string]storedProfile) string {
	next := ""
	var updatedAt int64
	for id, stored := range profiles {
		if next == "" || stored.UpdatedAt > updatedAt || stored.UpdatedAt == updatedAt && id < next {
			next = id
			updatedAt = stored.UpdatedAt
		}
	}
	return next
}

func (s *Service) profileContent(profileID string) (string, error) {
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if profileID == "" {
		profileID = store.state.LastProfileID
	}
	stored, ok := store.state.Profiles[profileID]
	if !ok {
		return "", fmt.Errorf("profile %q not found", profileID)
	}
	if err := validateProfileContentBody([]byte(stored.Content), stored.ContentRef); err != nil {
		return "", fmt.Errorf("profile %q content blob: %w", profileID, err)
	}
	return stored.Content, nil
}

// GetProfileContent returns one immutable content-addressed snapshot. The
// profile, exact raw bytes, content metadata, and StateVersion are all captured
// while holding the store lock once.
func (s *Service) GetProfileContent(
	ctx context.Context,
	req model.GetProfileContentRequest,
) (*model.ProfileContent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.ProfileID) == "" ||
		strings.TrimSpace(req.ProfileID) != req.ProfileID ||
		len(req.ProfileID) > 256 {
		return nil, errors.New("get profile content: profile_id is invalid")
	}
	if !validCanonicalProfileContentSHA256(req.ExpectedContentSHA256) {
		return nil, errors.New("get profile content: expected_content_sha256 is invalid")
	}

	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stored, ok := store.state.Profiles[req.ProfileID]
	if !ok {
		return nil, fmt.Errorf("get profile content: %w: %q", ErrProfileNotFound, req.ProfileID)
	}
	if stored.ContentRef.ContentSHA256 != req.ExpectedContentSHA256 {
		return nil, fmt.Errorf(
			"get profile content: %w: profile %q",
			ErrProfileContentHashMismatch,
			req.ProfileID,
		)
	}
	if stored.ContentRef.ContentSizeBytes > MaxProfileContentBytes {
		return nil, fmt.Errorf(
			"get profile content: %w: profile %q has %d bytes",
			ErrProfileContentTooLarge,
			req.ProfileID,
			stored.ContentRef.ContentSizeBytes,
		)
	}
	if err := validateProfileContentBody([]byte(stored.Content), stored.ContentRef); err != nil {
		return nil, fmt.Errorf(
			"get profile content: %w: profile %q blob: %v",
			ErrProfileContentHashMismatch,
			req.ProfileID,
			err,
		)
	}
	return &model.ProfileContent{
		ProfileID:        req.ProfileID,
		ContentSHA256:    stored.ContentRef.ContentSHA256,
		ContentSizeBytes: stored.ContentRef.ContentSizeBytes,
		Content:          stored.Content,
		StateVersion:     store.versionLocked(),
	}, nil
}

func applyProfileContentMetadata(profile *model.Profile, content string) {
	if profile == nil {
		return
	}
	profile.ContentSizeBytes, profile.ContentSHA256 = profileContentMetadata(content)
}

func profileContentMetadata(content string) (uint64, string) {
	return uint64(len(content)), canonicalProfileContentStringSHA256(content)
}

func validCanonicalProfileContentSHA256(value string) bool {
	const prefix = "sha256:"
	if len(value) != len(prefix)+sha256.Size*2 ||
		!strings.HasPrefix(value, prefix) ||
		value != strings.ToLower(value) {
		return false
	}
	decoded, err := hex.DecodeString(strings.TrimPrefix(value, prefix))
	return err == nil && len(decoded) == sha256.Size
}
