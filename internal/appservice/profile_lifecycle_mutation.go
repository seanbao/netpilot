package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
)

type ProfileUpdateRuleTargetError = clash.RuleTargetError

const (
	CoreMutationApplyProfileUpdate        CoreMutationOperation = "apply_profile_update"
	CoreMutationUpdateProfileSubscription CoreMutationOperation = "update_profile_subscription"
	CoreMutationDeleteProfileRepairInput  CoreMutationOperation = "delete_profile_repair_input"
)

func validateProfileUpdateCommand(command model.ProfileUpdateCommand) error {
	newSubscription := command.NewSubscriptionURL != ""
	if newSubscription {
		metadata, err := profileSubscriptionMetadata(command.NewSubscriptionURL, command.NewSubscriptionTrustedLANHTTPS)
		if err != nil {
			return err
		}
		if command.ProfileID != nil || command.Kind != model.ProfileUpdateYAML || command.SourceName == "" || command.SubscriptionURLSHA256 != metadata.URLSHA256 {
			return errors.New("new subscription requires a named new YAML profile and matching source identity")
		}
	}
	if command.NewSubscriptionTrustedLANHTTPS && !newSubscription {
		return errors.New("LAN subscription opt-in requires a new subscription source")
	}
	if command.ExpectedSubscriptionSourceID != "" && (command.ProfileID == nil || command.SubscriptionURLSHA256 == "" || !canonicalSHA256String(command.ExpectedSubscriptionSourceID)) {
		return errors.New("subscription update source owner is invalid")
	}
	if command.ExpectedRepairStateRevision != "" && (command.ProfileID == nil || command.Kind == model.ProfileUpdateYAML || !validConfigurationRevision(command.ExpectedRepairStateRevision)) {
		return errors.New("profile restore repair-state owner is invalid")
	}
	if command.ProfileID != nil {
		id := *command.ProfileID
		if id == "" || len(id) > 256 || id != strings.TrimSpace(id) || !validConfigurationRevision(command.ExpectedConfigurationRevision) {
			return errors.New("profile update owner is invalid")
		}
	} else if command.ExpectedConfigurationRevision != "" || (command.Kind != model.ProfileUpdateBackup && !newSubscription) {
		return errors.New("a new profile requires a portable backup or an explicit subscription import")
	}
	switch command.Kind {
	case model.ProfileUpdateYAML, model.ProfileUpdateBackup:
		if command.ContentDescriptor == nil || command.RevisionID != "" {
			return errors.New("profile update requires one staged content descriptor")
		}
		if err := validateProfileContentDescriptor(*command.ContentDescriptor); err != nil {
			return err
		}
		if command.Kind == model.ProfileUpdateYAML && command.ContentDescriptor.ContentSizeBytes > MaxProfileContentBytes {
			return ErrProfileContentTooLarge
		}
	case model.ProfileUpdateRevision:
		if !canonicalSHA256String(command.RevisionID) || command.ContentDescriptor != nil || command.ProfileID == nil {
			return errors.New("profile revision restore selector is invalid")
		}
	default:
		return errors.New("profile update kind is unsupported")
	}
	if command.SourceName != "" {
		if err := validateCanonicalProfileSourceName(command.SourceName); err != nil {
			return errors.New("profile update source name is invalid")
		}
	}
	if command.SubscriptionURLSHA256 != "" && (command.Kind != model.ProfileUpdateYAML || !canonicalSHA256String(command.SubscriptionURLSHA256)) {
		return errors.New("subscription update source fence is invalid")
	}
	return nil
}

func canonicalProfileLifecycleMutationPayload(operation CoreMutationOperation, raw json.RawMessage) (json.RawMessage, any, bool, error) {
	var payload any
	switch operation {
	case CoreMutationDeleteProfileRepairInput:
		var request DeleteProfileRepairInputRequest
		if err := decodeStrictJSON(raw, &request); err != nil || !runtimeCatalogBoundedText(request.ProfileID, 128) ||
			!validConfigurationRevision(request.ExpectedConfigurationRevision) || !validConfigurationRevision(request.ExpectedInputsRevision) || !validConfigurationRevision(request.InputSHA256) {
			return nil, nil, true, ErrProfileRepairInputsChanged
		}
		payload = request
	case CoreMutationApplyProfileUpdate:
		var request model.ApplyProfileUpdateRequest
		if err := decodeStrictJSON(raw, &request); err != nil {
			return nil, nil, true, errors.New("profile update command is invalid")
		}
		if err := validateProfileUpdateCommand(request.Command); err != nil {
			return nil, nil, true, err
		}
		payload = request
	case CoreMutationUpdateProfileSubscription:
		var request model.UpdateProfileSubscriptionRequest
		if err := decodeStrictJSON(raw, &request); err != nil {
			return nil, nil, true, errors.New("subscription command is invalid")
		}
		if request.ProfileID == "" || len(request.ProfileID) > 256 || request.ProfileID != strings.TrimSpace(request.ProfileID) ||
			!validConfigurationRevision(request.ExpectedConfigurationRevision) || request.URL == nil {
			return nil, nil, true, errors.New("subscription command owner is invalid")
		}
		if *request.URL != "" {
			if _, err := profileSubscriptionMetadata(*request.URL, request.TrustedLANHTTPS); err != nil {
				return nil, nil, true, err
			}
		} else if request.TrustedLANHTTPS {
			return nil, nil, true, errors.New("LAN subscription opt-in requires a subscription URL")
		}
		payload = request
	default:
		return nil, nil, false, nil
	}
	// Sorting recursively through maps matches CanonicalMutationPayload exactly,
	// including the descriptor's lexical fields and optional scalar presence.
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, true, err
	}
	var values map[string]any
	if err = json.Unmarshal(encoded, &values); err != nil {
		return nil, nil, true, err
	}
	canonical, err := json.Marshal(values)
	return canonical, payload, true, err
}

func (s *Service) PreviewProfileUpdate(ctx context.Context, command model.ProfileUpdateCommand, lease *model.ProfileContentLease, now time.Time) (*model.ProfileUpdatePreview, error) {
	if err := validateProfileUpdateCommand(command); err != nil {
		return nil, err
	}
	var body []byte
	if command.ContentDescriptor != nil {
		if lease == nil || lease.Descriptor != *command.ContentDescriptor {
			return nil, errors.New("profile update staged attachment does not match its descriptor")
		}
		var err error
		body, err = s.ResolveProfileContent(ctx, *lease, now)
		if err != nil {
			return nil, err
		}
	} else if lease != nil {
		return nil, errors.New("stored revision preview forbids a content attachment")
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	candidate := cloneStateFile(store.state)
	// Preview identities are ephemeral and never consume the production
	// injected identity generator or advance the store's committed version.
	previewService := newServiceWithStoreAndProfileIDGenerator(store, generateOpaqueProfileID)
	profile, warnings, err := previewService.applyProfileUpdateCandidate(ctx, &candidate, command, body, now, store.version)
	if err != nil {
		return nil, err
	}
	// A standalone YAML or backup can fit its input limit while the complete
	// candidate plus its retained settings cannot be saved as a backup.
	if err := prepareStateSave(store.state, &candidate, store.version.Lineage, now); err != nil {
		return nil, err
	}
	var restoredInputs uint32
	if command.Kind != model.ProfileUpdateYAML {
		restoredInputs = uint32(lenProfileRepairInputs(candidate.Profiles[profile.ID].RepairInputs))
	}
	// Both sides are projected under the same store lock, after the command's
	// existing ownership fences and full candidate validation have succeeded.
	candidateSettings, candidateScope, err := profileUpdateSettingsForState(candidate, profile.ID)
	if err != nil {
		return nil, err
	}
	var currentSettings *model.ProfileUpdateSettingsSummary
	var overlaysChanged, scopeChanged bool
	if command.ProfileID != nil {
		if command.Kind == model.ProfileUpdateYAML && grantSuspendedByUpdate(store.state.EnhancementGrants, candidate.EnhancementGrants, profile.ID) {
			warnings = append(warnings, "current_enhancement_grants_require_review")
		}
		var currentScope model.AppVpnScope
		currentSettings, currentScope, err = profileUpdateSettingsForState(store.state, *command.ProfileID)
		if err != nil {
			return nil, err
		}
		overlaysChanged = !profileUpdateOverlayDesiredEqual(store.state.RuleOverlays[*command.ProfileID], candidate.RuleOverlays[profile.ID])
		scopeChanged = !profileUpdateAppScopeEqual(currentScope, candidateScope)
		// A local edit or restore can make the last applied subscription hash
		// differ from the saved YAML. Compare the live content under this lock.
		if command.Kind == model.ProfileUpdateYAML && command.SubscriptionURLSHA256 != "" &&
			len(warnings) == 0 && !overlaysChanged && !scopeChanged && reflect.DeepEqual(currentSettings, candidateSettings) {
			current := store.state.Profiles[*command.ProfileID]
			if current.Profile.SourceName == profile.SourceName && current.ContentRef.ContentSHA256 == candidate.Profiles[profile.ID].ContentRef.ContentSHA256 {
				warnings = append(warnings, "subscription_content_unchanged")
			}
		}
	}
	return &model.ProfileUpdatePreview{Profile: cloneProfile(profile), ExpectedConfigurationRevision: command.ExpectedConfigurationRevision,
		ExpectedRepairStateRevision: command.ExpectedRepairStateRevision,
		RestoredRepairInputCount:    restoredInputs,
		PreservesUserConfiguration:  command.Kind == model.ProfileUpdateYAML && command.ProfileID != nil,
		RestoredRuleCount:           uint32(len(candidate.RuleOverlays[profile.ID])), Warnings: warnings,
		CurrentSettings: currentSettings, CandidateSettings: candidateSettings,
		OverlayRulesChanged: overlaysChanged, AppScopeSelectionChanged: scopeChanged}, nil
}

func grantSuspendedByUpdate(before, after *model.EnhancementGrantCollection, profileID string) bool {
	if before == nil || after == nil {
		return false
	}
	active := make(map[string]bool)
	for _, slot := range before.Slots {
		if slot.ProfileID == profileID && slot.State == model.EnhancementGrantActive {
			active[slot.ScopeSHA256] = true
		}
	}
	for _, slot := range after.Slots {
		if slot.ProfileID == profileID && slot.State == model.EnhancementGrantNeedsReview && active[slot.ScopeSHA256] {
			return true
		}
	}
	return false
}

func (s *Service) applyProfileUpdateCandidate(ctx context.Context, state *stateFile, command model.ProfileUpdateCommand, body []byte, now time.Time, version model.StateVersion) (*model.Profile, []string, error) {
	var previous storedProfile
	if command.ProfileID != nil {
		var exists bool
		previous, exists = state.Profiles[*command.ProfileID]
		if !exists {
			return nil, nil, ErrProfileNotFound
		}
		revision, err := profileConfigurationRevision(*state, *command.ProfileID, version.Lineage)
		if err != nil || revision != command.ExpectedConfigurationRevision {
			return nil, nil, ErrProfileConfigurationChanged
		}
		if command.SubscriptionURLSHA256 != "" {
			source := previous.Subscription
			if source == nil || source.URLSHA256 != command.SubscriptionURLSHA256 ||
				(command.ExpectedSubscriptionSourceID == "" && source.TrustedLANHTTPS) ||
				(command.ExpectedSubscriptionSourceID != "" && command.ExpectedSubscriptionSourceID != source.EffectiveSourceID()) {
				return nil, nil, ErrProfileConfigurationChanged
			}
		}
		if command.Kind != model.ProfileUpdateYAML && (command.ExpectedRepairStateRevision != "" || profileHasRestoreSensitiveState(*state, *command.ProfileID)) &&
			command.ExpectedRepairStateRevision != profileRepairStateRevision(*state, *command.ProfileID, version.Lineage) {
			return nil, nil, ErrProfileRepairInputsChanged
		}
	}
	var backup *portableProfileBackup
	sourceName, content := command.SourceName, string(body)
	if command.Kind == model.ProfileUpdateRevision {
		for _, revision := range previous.History {
			if revision.Summary.RevisionID == command.RevisionID {
				body = []byte(revision.BackupContent)
				break
			}
		}
		if len(body) == 0 {
			return nil, nil, errors.New("profile revision is no longer retained")
		}
	}
	if command.Kind != model.ProfileUpdateYAML {
		decoded, err := decodePortableProfileBackup(body)
		if err != nil {
			return nil, nil, err
		}
		backup = &decoded
		content = decoded.Content
		if sourceName == "" {
			sourceName = decoded.SourceName
		}
	} else if sourceName == "" && previous.Profile != nil {
		sourceName = previous.Profile.SourceName
	}
	request := model.ImportProfileRequest{ProfileID: command.ProfileID, SourceName: sourceName, Content: content}
	if command.ProfileID != nil {
		hash := previous.ContentRef.ContentSHA256
		request.ExpectedProfileContentSHA256 = &hash
	}
	profile, cfg, err := parseProfileRequest(ctx, request)
	if err != nil {
		return nil, nil, errors.New("updated configuration could not be parsed; current configuration was kept")
	}
	if err := cfg.ValidateProxyGroupTargets(); err != nil {
		return nil, nil, err
	}
	if err := cfg.ValidateRuleTargets(); err != nil {
		return nil, nil, err
	}
	oldBundle := model.CloneRoutingPolicyBundle(state.RoutingPolicy[profileIDOrEmpty(command.ProfileID)])
	profile, err = s.applyImportedProfileSave(state, request, profile, cfg, now)
	if err != nil {
		return nil, nil, err
	}
	var warnings []string
	if backup != nil {
		suspended, err := suspendProfileEnhancementGrantsForRestore(state, profile.ID, now.UnixMilli())
		if err != nil {
			return nil, nil, err
		}
		if err := restoreBackupConfiguration(state, profile, *backup, now); err != nil {
			return nil, nil, err
		}
		if suspended {
			warnings = append(warnings, "current_enhancement_grants_require_review")
		}
		if len(backup.RepairInputs)+len(backup.ScopedRepairInputs) > 0 {
			warnings = append(warnings, "restored_repairs_require_verification")
		}
		if len(backup.EnhancementInputs) > 0 {
			warnings = append(warnings, "restored_enhancement_inputs_require_review")
		}
	} else if command.NewSubscriptionURL != "" && state.RoutingPolicyAuthority.MigrationState == model.RoutingPolicyMigrationAdopted {
		resolution, err := policycatalog.Resolve(profile,
			model.BuiltInPolicyRef{ID: "smart-balanced-v1", Version: policycatalog.CurrentBuiltInPolicyModelVersion}, policycatalog.ResolveOptions{})
		if err != nil || resolution.Bundle == nil || resolution.Compatibility != model.RoutingPolicyCompatibilityApplicable {
			return nil, nil, errors.New("new subscription cannot resolve the default routing policy")
		}
		bundle := model.CloneRoutingPolicyBundle(*resolution.Bundle)
		bundle.MigrationState = model.RoutingPolicyMigrationAdopted
		state.RoutingPolicy[profile.ID] = bundle
		state.RuntimePolicy[profile.ID] = cloneRuntimePolicy(bundle.RuntimePolicy)
	} else if command.ProfileID != nil && state.RoutingPolicyAuthority.MigrationState == model.RoutingPolicyMigrationAdopted {
		next, impact, err := routingPolicyOutcomeForDraft(oldBundle, profile)
		if err != nil || next == nil {
			return nil, nil, errors.New("updated configuration cannot preserve the selected routing policy")
		}
		state.RoutingPolicy[profile.ID] = model.CloneRoutingPolicyBundle(*next)
		state.RuntimePolicy[profile.ID] = cloneRuntimePolicy(next.RuntimePolicy)
		if impact.RequiresUserDecision {
			warnings = append(warnings, "routing_policy_requires_review")
		}
	}
	// History and subscription metadata belong to the stable profile identity,
	// not imported YAML. A restore never imports a remote URL from the backup.
	stored := state.Profiles[profile.ID]
	stored.History = append([]storedProfileRevision(nil), previous.History...)
	if previous.Subscription != nil {
		value := *previous.Subscription
		stored.Subscription = &value
	}
	if command.NewSubscriptionURL != "" {
		metadata, err := profileSubscriptionMetadata(command.NewSubscriptionURL, command.NewSubscriptionTrustedLANHTTPS)
		if err != nil {
			return nil, nil, err
		}
		metadata.SourceID = profileSubscriptionSourceID(profile.ID, metadata.URLSHA256, version)
		stored.Subscription = metadata
	}
	if command.SubscriptionURLSHA256 != "" {
		stored.Subscription.LastAppliedUnixSeconds = now.Unix()
		stored.Subscription.LastContentSHA256 = stored.ContentRef.ContentSHA256
	}
	state.Profiles[profile.ID] = stored
	if err := validateRoutingPolicyState(state, version); err != nil {
		return nil, nil, errors.New("restored routing policy is inconsistent with this configuration")
	}
	if err := validateAppVpnScopeState(state); err != nil {
		return nil, nil, errors.New("restored application selection is invalid")
	}
	return profile, warnings, nil
}

func profileIDOrEmpty(id *string) string {
	if id == nil {
		return ""
	}
	return *id
}

// A removed or replaced URL does not inherit opt-in if the same URL is added
// again. The identifier survives content updates and idempotent URL edits.
func profileSubscriptionSourceID(profileID, urlSHA256 string, version model.StateVersion) string {
	identity := fmt.Sprintf("netpilot-subscription-source-v1\x00%s\x00%d\x00%s\x00%s",
		version.Lineage, version.Generation, profileID, urlSHA256)
	return "sha256:" + sha256Hex([]byte(identity))
}

func (s *Service) applyProfileLifecycleMutationToState(ctx context.Context, state *stateFile, validated validatedCoreMutation, now time.Time, version model.StateVersion) (json.RawMessage, *mutationRejection, bool) {
	switch payload := validated.typedPayload.(type) {
	case DeleteProfileRepairInputRequest:
		if err := deleteProfileRepairInput(state, payload, version.Lineage); err != nil {
			return nil, profileUpdateRejection(err), true
		}
		result, rejection := marshalCoreMutationResult(payload.ProfileID)
		return result, rejection, true
	case model.ApplyProfileUpdateRequest:
		var body []byte
		if payload.Command.ContentDescriptor != nil {
			var err error
			body, err = s.stateStore().profileContentStaging.readPinned(validated.request.LogicalID, *payload.Command.ContentDescriptor)
			if err != nil {
				return nil, profileUpdateRejection(errors.New("profile update staged content is unavailable")), true
			}
		}
		profile, _, err := s.applyProfileUpdateCandidate(ctx, state, payload.Command, body, now, version)
		if err != nil {
			return nil, profileUpdateRejection(err), true
		}
		result, rejection := marshalCoreMutationResult(profile.ID)
		return result, rejection, true
	case model.UpdateProfileSubscriptionRequest:
		stored, exists := state.Profiles[payload.ProfileID]
		if !exists {
			return nil, profileUpdateRejection(ErrProfileNotFound), true
		}
		revision, err := profileConfigurationRevision(*state, payload.ProfileID, version.Lineage)
		if err != nil || revision != payload.ExpectedConfigurationRevision {
			return nil, profileUpdateRejection(ErrProfileConfigurationChanged), true
		}
		stored = cloneStoredProfile(stored)
		if *payload.URL == "" {
			stored.Subscription = nil
		} else {
			metadata, err := profileSubscriptionMetadata(*payload.URL, payload.TrustedLANHTTPS)
			if err != nil {
				return nil, profileUpdateRejection(err), true
			}
			if stored.Subscription == nil || stored.Subscription.URL != metadata.URL || stored.Subscription.TrustedLANHTTPS != metadata.TrustedLANHTTPS {
				metadata.SourceID = profileSubscriptionSourceID(payload.ProfileID, metadata.URLSHA256, version)
				stored.Subscription = metadata
			}
		}
		state.Profiles[payload.ProfileID] = stored
		result, rejection := marshalCoreMutationResult(payload.ProfileID)
		return result, rejection, true
	default:
		return nil, nil, false
	}
}

func mutationProfileContentDescriptor(payload any) (*model.ProfileContentDescriptor, []byte) {
	switch value := payload.(type) {
	case model.SaveProfileMutationRequest:
		descriptor := value.ContentDescriptor
		return &descriptor, []byte(value.UnstagedContent)
	case model.ApplyProfileUpdateRequest:
		return value.Command.ContentDescriptor, nil
	default:
		return nil, nil
	}
}
