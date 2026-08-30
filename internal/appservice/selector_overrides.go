package appservice

import (
	"encoding/json"
	"errors"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/importer/clash"
	"github.com/seanbao/netpilot/internal/model"
)

// An empty collection with a nonzero revision retains the CAS fence after reset.
type storedSelectorOverrides struct {
	Revision   uint64            `json:"revision"`
	Selections map[string]string `json:"selections,omitempty"`
}

// Field order matches the cross-language canonical JSON used by MutationRef.
type setSelectorGroupSelectionPayload struct {
	CloseExistingConnections      *bool                `json:"close_existing_connections,omitempty"`
	ExpectedConfigurationRevision string               `json:"expected_configuration_revision"`
	ExpectedControlRevision       *uint64              `json:"expected_control_revision"`
	ProfileID                     string               `json:"profile_id"`
	ResetAll                      *struct{}            `json:"reset_all,omitempty"`
	ResetGroup                    *selectorGroupReset  `json:"reset_group,omitempty"`
	Select                        *selectorGroupSelect `json:"select,omitempty"`
}

type selectorGroupReset struct {
	GroupName string `json:"group_name"`
}

type selectorGroupSelect struct {
	GroupName  string `json:"group_name"`
	MemberName string `json:"member_name"`
}

type SelectorGroupSelectionMutationResult struct {
	ControlRevision          uint64
	CloseExistingConnections bool
}

func cloneSelectorOverrides(overrides *storedSelectorOverrides) *storedSelectorOverrides {
	if overrides == nil {
		return nil
	}
	return &storedSelectorOverrides{Revision: overrides.Revision, Selections: maps.Clone(overrides.Selections)}
}

func (overrides *storedSelectorOverrides) validate() error {
	if overrides.Revision == 0 {
		return errors.New("selector overrides: missing control revision")
	}
	for group, member := range overrides.Selections {
		if strings.TrimSpace(group) == "" || strings.TrimSpace(member) == "" {
			return errors.New("selector overrides: invalid group or member name")
		}
	}
	return nil
}

func (overrides *storedSelectorOverrides) snapshot() *model.SelectorGroupOverridesSnapshot {
	if overrides == nil {
		return nil
	}
	result := &model.SelectorGroupOverridesSnapshot{ControlRevision: overrides.Revision}
	for group, member := range overrides.Selections {
		result.Selections = append(result.Selections, model.SelectorGroupSelection{GroupName: group, SelectedMember: member})
	}
	slices.SortFunc(result.Selections, func(left, right model.SelectorGroupSelection) int {
		return strings.Compare(left.GroupName, right.GroupName)
	})
	return result
}

func pruneSelectorOverrides(existing *storedSelectorOverrides, cfg *clash.Config) *storedSelectorOverrides {
	overrides := cloneSelectorOverrides(existing)
	if overrides == nil || len(overrides.Selections) == 0 {
		return overrides
	}
	groups := cfg.SelectorGroupMembers()
	for group, member := range overrides.Selections {
		members, exists := groups[group]
		if !exists || len(members) != 0 && !slices.Contains(members, member) {
			delete(overrides.Selections, group)
		}
	}
	// Deleting an override changes its CAS fence, including when an old
	// configuration revision becomes current again. An exhausted fence
	// already denies every future OP166 mutation.
	if len(overrides.Selections) != len(existing.Selections) && overrides.Revision < math.MaxUint64 {
		overrides.Revision++
	}
	if len(overrides.Selections) == 0 {
		overrides.Selections = nil
	}
	return overrides
}

func validateSetSelectorGroupSelection(payload setSelectorGroupSelectionPayload) error {
	if err := validateRuntimeProfileID(payload.ProfileID, CoreMutationSetSelectorGroupSelection); err != nil {
		return err
	}
	if !validConfigurationRevision(payload.ExpectedConfigurationRevision) || payload.ExpectedControlRevision == nil {
		return errors.New("selector override requires configuration and explicit control revisions")
	}
	switch {
	case payload.Select != nil && payload.ResetGroup == nil && payload.ResetAll == nil:
		if strings.TrimSpace(payload.Select.GroupName) != "" && strings.TrimSpace(payload.Select.MemberName) != "" {
			return nil
		}
	case payload.ResetGroup != nil && payload.Select == nil && payload.ResetAll == nil:
		if strings.TrimSpace(payload.ResetGroup.GroupName) != "" {
			return nil
		}
	case payload.ResetAll != nil && payload.Select == nil && payload.ResetGroup == nil:
		return nil
	}
	return errors.New("selector override requires exactly one selection or reset action with nonblank names")
}

func applySetSelectorGroupSelection(state *stateFile, payload setSelectorGroupSelectionPayload, version model.StateVersion, now time.Time) (json.RawMessage, *mutationRejection) {
	reject := func(code, message string) (json.RawMessage, *mutationRejection) {
		return nil, &mutationRejection{code: code, message: message}
	}
	profile, exists := state.Profiles[payload.ProfileID]
	if !exists {
		return reject("not_found", "selector override profile no longer exists")
	}
	var controlRevision uint64
	if profile.SelectorOverrides != nil {
		controlRevision = profile.SelectorOverrides.Revision
	}
	configurationRevision, err := profileConfigurationRevision(*state, payload.ProfileID, version.Lineage)
	if err != nil || configurationRevision != payload.ExpectedConfigurationRevision || controlRevision != *payload.ExpectedControlRevision {
		return reject("conflict", "selector override changed; refresh before submitting")
	}
	if controlRevision == math.MaxUint64 {
		return reject("failed_precondition", "selector override revision exhausted")
	}
	if payload.ResetAll == nil {
		cfg, err := clash.Parse([]byte(profile.Content))
		if err != nil {
			return reject("failed_precondition", "selector groups could not be read from the saved profile")
		}
		var group string
		if payload.Select != nil {
			group = payload.Select.GroupName
		} else {
			group = payload.ResetGroup.GroupName
		}
		members, exists := cfg.SelectorGroupMembers()[group]
		if !exists {
			return reject("invalid_argument", "group is not a selector in the saved profile")
		}
		if payload.Select != nil && len(members) != 0 && !slices.Contains(members, payload.Select.MemberName) {
			return reject("invalid_argument", "member is not declared in the selector group")
		}
	}
	overrides := cloneSelectorOverrides(profile.SelectorOverrides)
	if overrides == nil {
		overrides = &storedSelectorOverrides{}
	}
	var affectedGroup string
	var clearedGroups map[string]string
	switch {
	case payload.Select != nil:
		if overrides.Selections == nil {
			overrides.Selections = make(map[string]string)
		}
		overrides.Selections[payload.Select.GroupName] = payload.Select.MemberName
		affectedGroup = payload.Select.GroupName
	case payload.ResetGroup != nil:
		if _, exists := overrides.Selections[payload.ResetGroup.GroupName]; exists {
			affectedGroup = payload.ResetGroup.GroupName
		}
		delete(overrides.Selections, payload.ResetGroup.GroupName)
	case payload.ResetAll != nil:
		clearedGroups = overrides.Selections
		overrides.Selections = nil
	}
	if len(overrides.Selections) == 0 {
		overrides.Selections = nil
	}
	overrides.Revision++
	result, err := json.Marshal(coreMutationResult{ProfileID: payload.ProfileID, SelectorControlRevision: &overrides.Revision})
	if err != nil {
		return reject("internal", "selector override receipt could not be encoded")
	}
	if affectedGroup != "" || len(clearedGroups) > 0 {
		// A return to the same member can reproduce the native group digest.
		// Preserve the saved record but require fresh consent after a manual choice.
		if _, err := suspendProfileEnhancementGrants(state, payload.ProfileID, "selector_selection_changed", now.UnixMilli(), func(scope model.EnhancementGrantScope) bool {
			if scope.Group == nil {
				return false
			}
			_, cleared := clearedGroups[scope.Group.Name]
			return cleared || scope.Group.Name == affectedGroup
		}); err != nil {
			return reject("failed_precondition", "selector group grant could not be paused")
		}
	}
	profile.SelectorOverrides = overrides
	state.Profiles[payload.ProfileID] = profile
	return result, nil
}

func selectorGroupSelectionOutcome(record storedMutationRecord) *SelectorGroupSelectionMutationResult {
	if record.Operation != CoreMutationSetSelectorGroupSelection || record.State != MutationStateCommitted {
		return nil
	}
	var payload setSelectorGroupSelectionPayload
	if decodeStrictJSON(record.Payload, &payload) != nil || validateSetSelectorGroupSelection(payload) != nil {
		return nil
	}
	result, err := decodeCoreMutationResult(record.Result)
	if err != nil || result.ProfileID != payload.ProfileID || result.SelectorControlRevision == nil ||
		*payload.ExpectedControlRevision == math.MaxUint64 || *result.SelectorControlRevision != *payload.ExpectedControlRevision+1 {
		return nil
	}
	return &SelectorGroupSelectionMutationResult{
		ControlRevision:          *result.SelectorControlRevision,
		CloseExistingConnections: payload.CloseExistingConnections != nil && *payload.CloseExistingConnections,
	}
}
