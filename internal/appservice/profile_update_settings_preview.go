package appservice

import (
	"errors"
	"reflect"

	"github.com/seanbao/netpilot/internal/model"
)

// The caller owns the store lock. This projects validated desired settings,
// not live runtime state, and never exports overlay matches or package names.
func profileUpdateSettingsForState(state stateFile, profileID string) (*model.ProfileUpdateSettingsSummary, model.AppVpnScope, error) {
	bundle, exists := state.RoutingPolicy[profileID]
	if !exists {
		return nil, model.AppVpnScope{}, errors.New("profile update routing policy is unavailable")
	}
	// No explicit override means the imported YAML scope remains effective;
	// it is ALL only when the YAML also has no application package selection.
	scope, err := effectiveAppVpnScope(state, profileID)
	if err != nil {
		return nil, model.AppVpnScope{}, err
	}
	return &model.ProfileUpdateSettingsSummary{
		RoutingPolicy:    model.CloneRoutingPolicyBundle(bundle),
		OverlayRuleCount: uint32(len(state.RuleOverlays[profileID])),
		AppScopeMode:     scope.Mode, AppScopePackageCount: uint32(len(scope.PackageNames)),
	}, scope, nil
}

func profileUpdateAppScopeEqual(left, right model.AppVpnScope) bool {
	// Both scopes came from effectiveAppVpnScope and are already canonical.
	return reflect.DeepEqual(left, right)
}

func profileUpdateOverlayDesiredEqual(left, right []model.RuleOverlay) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		a, b := left[index], right[index]
		// Restore-as-new rebinds the owner; timestamps are not desired behavior.
		// Keep rule IDs and ordered matches/paths: same counts are insufficient.
		a.ProfileID, b.ProfileID = "", ""
		a.CreatedAt, b.CreatedAt, a.UpdatedAt, b.UpdatedAt = 0, 0, 0, 0
		if len(a.CandidatePaths) == 0 {
			a.CandidatePaths = nil
		}
		if len(b.CandidatePaths) == 0 {
			b.CandidatePaths = nil
		}
		if !reflect.DeepEqual(a, b) {
			return false
		}
	}
	return true
}
