package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/seanbao/netpilot/internal/compiler/mihomo"
	"github.com/seanbao/netpilot/internal/model"
)

const CoreMutationUpdateAppVpnScope CoreMutationOperation = "update_app_vpn_scope"

// ExtractArtifactAppVpnScope exposes a pure artifact projection to the typed
// Host adapter without giving the mobile layer access to compiler internals.
func ExtractArtifactAppVpnScope(config string) (model.AppVpnScope, error) {
	return mihomo.AppVpnScopeFromConfig(config)
}

func effectiveAppVpnScope(state stateFile, profileID string) (model.AppVpnScope, error) {
	stored, ok := state.Profiles[profileID]
	if !ok || stored.Profile == nil {
		return model.AppVpnScope{}, ErrProfileNotFound
	}
	if scope, exists := state.AppVpnScopes[profileID]; exists {
		return scope.Canonical()
	}
	// Imported package lists stay effective until the user explicitly overrides
	// them. Merely opening/saving unrelated settings must never broaden capture.
	return mihomo.AppVpnScopeFromConfig(stored.Content)
}

func (s *Service) GetAppVpnScope(ctx context.Context, profileID string) (*model.GetAppVpnScopeResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	scope, err := effectiveAppVpnScope(store.state, profileID)
	if err != nil {
		return nil, err
	}
	revision, err := profileConfigurationRevision(store.state, profileID, store.version.Lineage)
	if err != nil {
		return nil, err
	}
	return &model.GetAppVpnScopeResult{ProfileID: profileID, Scope: scope, ConfigurationRevision: revision}, nil
}

func canonicalAppVpnScopeMutationPayload(operation CoreMutationOperation, raw json.RawMessage) (json.RawMessage, any, bool, error) {
	if operation != CoreMutationUpdateAppVpnScope {
		return nil, nil, false, nil
	}
	var wire struct {
		ExpectedConfigurationRevision string `json:"expected_configuration_revision"`
		ProfileID                     string `json:"profile_id"`
		Scope                         struct {
			Mode         string   `json:"mode"`
			PackageNames []string `json:"package_names,omitempty"`
		} `json:"scope"`
	}
	if err := decodeStrictJSON(raw, &wire); err != nil {
		return nil, nil, true, err
	}
	mode := map[string]model.AppVpnScopeMode{
		"APP_VPN_SCOPE_MODE_ALL":     model.AppVpnScopeAll,
		"APP_VPN_SCOPE_MODE_INCLUDE": model.AppVpnScopeInclude,
		"APP_VPN_SCOPE_MODE_EXCLUDE": model.AppVpnScopeExclude,
	}[wire.Scope.Mode]
	request := model.UpdateAppVpnScopeRequest{
		ProfileID:                     wire.ProfileID,
		Scope:                         model.AppVpnScope{Mode: mode, PackageNames: wire.Scope.PackageNames},
		ExpectedConfigurationRevision: wire.ExpectedConfigurationRevision,
	}
	if request.ProfileID == "" || request.ProfileID != strings.TrimSpace(request.ProfileID) || len(request.ProfileID) > 256 ||
		!validConfigurationRevision(request.ExpectedConfigurationRevision) {
		return nil, nil, true, errors.New("app VPN scope profile or configuration revision is invalid")
	}
	scope, err := request.Scope.Canonical()
	if err != nil {
		return nil, nil, true, err
	}
	request.Scope = scope
	// The receipt fingerprints the exact typed wire list order. Persisted
	// selection is independently normalized, without rewriting the receipt.
	canonical, err := json.Marshal(wire)
	return canonical, request, true, err
}

func applyAppVpnScopeMutationToState(state *stateFile, validated validatedCoreMutation, current model.StateVersion) (json.RawMessage, *mutationRejection, bool) {
	request, ok := validated.typedPayload.(model.UpdateAppVpnScopeRequest)
	if !ok {
		return nil, nil, false
	}
	if _, exists := state.Profiles[request.ProfileID]; !exists {
		return nil, &mutationRejection{code: "not_found", message: "app VPN scope profile no longer exists"}, true
	}
	revision, err := profileConfigurationRevision(*state, request.ProfileID, current.Lineage)
	if err != nil || revision != request.ExpectedConfigurationRevision {
		return nil, &mutationRejection{code: "conflict", message: "configuration changed; review the application selection again"}, true
	}
	if state.AppVpnScopes == nil {
		state.AppVpnScopes = make(map[string]model.AppVpnScope)
	}
	state.AppVpnScopes[request.ProfileID] = request.Scope.Clone()
	result, rejection := marshalCoreMutationResult(request.ProfileID)
	return result, rejection, true
}

func validateAppVpnScopeState(state *stateFile) error {
	if len(state.AppVpnScopes) > maxProfiles {
		return errors.New("app VPN scope state exceeds profile capacity")
	}
	for id, scope := range state.AppVpnScopes {
		if _, exists := state.Profiles[id]; !exists {
			return errors.New("app VPN scope has no owning profile")
		}
		canonical, err := scope.Canonical()
		if err != nil || !reflect.DeepEqual(canonical, scope) {
			return fmt.Errorf("app VPN scope state is not canonical for profile %q", id)
		}
	}
	return nil
}
