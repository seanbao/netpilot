package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"sort"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

const maxProfileRepairInputs = 256

func lenProfileRepairInputs(v *storedProfileRepairInputs) int {
	if v == nil {
		return 0
	}
	return len(v.Items) + len(v.ScopedItems)
}

type ReadProfileRepairInputsRequest struct {
	ProfileID                                             string
	Offset, Limit                                         uint32
	ExpectedConfigurationRevision, ExpectedInputsRevision string
}

type ProfileRepairInputsPage struct {
	ProfileID, ConfigurationRevision, InputsRevision string
	SourceStateVersion                               model.StateVersion
	Offset, TotalCount                               uint32
	Complete                                         bool
	Inputs                                           []rulerepair.PersistentRepairInput
	ScopedInputs                                     []rulerepair.ScopedPersistentRepairInput
}

// Pages copy only selected immutable editing data. Revision checks, rather
// than a process-local cursor, make pagination survive restart without mixing
// a replacement collection into an earlier read.
func (s *Service) ReadProfileRepairInputs(ctx context.Context, req ReadProfileRepairInputsRequest) (ProfileRepairInputsPage, error) {
	var zero ProfileRepairInputsPage
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if !runtimeCatalogBoundedText(req.ProfileID, 128) || req.Limit < 1 || req.Limit > 8 || req.Offset > maxProfileRepairInputs ||
		(req.ExpectedConfigurationRevision != "" && !validConfigurationRevision(req.ExpectedConfigurationRevision)) ||
		(req.ExpectedInputsRevision != "" && !validConfigurationRevision(req.ExpectedInputsRevision)) ||
		(req.Offset > 0 && (req.ExpectedConfigurationRevision == "" || req.ExpectedInputsRevision == "")) {
		return zero, ErrProfileRepairInputsChanged
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	configuration, err := profileConfigurationRevision(store.state, req.ProfileID, store.version.Lineage)
	if err != nil {
		return zero, err
	}
	v := store.state.Profiles[req.ProfileID].RepairInputs
	inputs := profileRepairInputsRevision(v, req.ProfileID, store.version.Lineage)
	if (req.ExpectedConfigurationRevision != "" && req.ExpectedConfigurationRevision != configuration) || (req.ExpectedInputsRevision != "" && req.ExpectedInputsRevision != inputs) || int(req.Offset) > lenProfileRepairInputs(v) {
		return zero, ErrProfileRepairInputsChanged
	}
	end := min(req.Offset+req.Limit, uint32(lenProfileRepairInputs(v)))
	page := ProfileRepairInputsPage{ProfileID: req.ProfileID, ConfigurationRevision: configuration, InputsRevision: inputs,
		SourceStateVersion: store.versionLocked(), Offset: req.Offset, TotalCount: uint32(lenProfileRepairInputs(v)), Complete: end == uint32(lenProfileRepairInputs(v))}
	if v != nil {
		legacyEnd := min(end, uint32(len(v.Items)))
		if req.Offset < legacyEnd {
			page.Inputs = rulerepair.ClonePersistentRepairInputs(v.Items[req.Offset:legacyEnd])
		}
		if end > uint32(len(v.Items)) {
			start := max(req.Offset, uint32(len(v.Items))) - uint32(len(v.Items))
			page.ScopedInputs = persistentScopedClone(v.ScopedItems[start : end-uint32(len(v.Items))])
		}
	}
	return page, nil
}

func profileRepairInputsEqual(left, right *storedProfileRepairInputs) bool {
	var a, b []rulerepair.PersistentRepairInput
	var scopedA, scopedB []rulerepair.ScopedPersistentRepairInput
	if left != nil {
		a = left.Items
		scopedA = left.ScopedItems
	}
	if right != nil {
		b = right.Items
		scopedB = right.ScopedItems
	}
	if len(a) == 0 && len(b) == 0 && len(scopedA) == 0 && len(scopedB) == 0 {
		return true
	}
	return reflect.DeepEqual(a, b) && reflect.DeepEqual(scopedA, scopedB)
}

var ErrProfileRepairInputsChanged = errors.New("restored repair inputs changed; refresh before editing")

// Kept under the destination profile in the same SQLite transaction as restore.
// The counter is never imported from a backup. An empty collection retains its
// counter so a delayed deletion cannot delete a subsequent identical restore.
type storedProfileRepairInputs struct {
	Revision    uint64                                   `json:"revision"`
	Items       []rulerepair.PersistentRepairInput       `json:"items"`
	ScopedItems []rulerepair.ScopedPersistentRepairInput `json:"scoped_items,omitempty"`
}

func cloneProfileRepairInputs(v *storedProfileRepairInputs) *storedProfileRepairInputs {
	if v == nil {
		return nil
	}
	return &storedProfileRepairInputs{Revision: v.Revision, Items: rulerepair.ClonePersistentRepairInputs(v.Items), ScopedItems: persistentScopedClone(v.ScopedItems)}
}

func profileRepairInputsRevision(v *storedProfileRepairInputs, profileID, lineage string) string {
	var revision uint64
	if v != nil {
		revision = v.Revision
	}
	b, _ := json.Marshal(struct {
		Domain, ProfileID, Lineage string
		Revision                   uint64
	}{"netpilot-restored-repair-inputs-v1", profileID, lineage, revision})
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:])
}

// Restore replaces editing data and retires permissions. Its review must cover
// both owners, including a disable/enable or empty/restore ABA after preview.
func profileRepairStateRevision(state stateFile, profileID, lineage string) string {
	// The existing restore fence covers the active grants that a restore would
	// suspend. Keep the original v1 digest when there are none, including for
	// older clients and commands unrelated to this profile's permissions.
	var activeGrantRevisions []uint64
	if state.EnhancementGrants != nil {
		for _, slot := range state.EnhancementGrants.Slots {
			if slot.ProfileID == profileID && slot.State == model.EnhancementGrantActive {
				activeGrantRevisions = append(activeGrantRevisions, slot.Revision)
			}
		}
	}
	sort.Slice(activeGrantRevisions, func(i, j int) bool {
		return activeGrantRevisions[i] < activeGrantRevisions[j]
	})
	b, _ := json.Marshal(struct {
		Domain, Inputs, SavedRepairs string
		ActiveGrantRevisions         []uint64 `json:",omitempty"`
	}{
		Domain:               "netpilot-profile-repair-state-v1",
		Inputs:               profileRepairInputsRevision(state.Profiles[profileID].RepairInputs, profileID, lineage),
		SavedRepairs:         runtimePersistentRepairRevision(state.RuntimePersistentRepairs, lineage),
		ActiveGrantRevisions: activeGrantRevisions,
	})
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:])
}

func profileHasRestoreSensitiveState(state stateFile, profileID string) bool {
	if state.Profiles[profileID].RepairInputs != nil {
		return true
	}
	if v := state.RuntimePersistentRepairs; v != nil {
		for _, item := range v.Records {
			if item.ProfileID() == profileID {
				return true
			}
		}
	}
	if state.EnhancementGrants != nil {
		for _, slot := range state.EnhancementGrants.Slots {
			if slot.ProfileID == profileID && slot.State == model.EnhancementGrantActive {
				return true
			}
		}
	}
	return false
}

func validatePortableRepairInputs(values []rulerepair.PersistentRepairInput) error {
	if len(values) > maxProfileRepairInputs {
		return ErrRuntimePersistentRepairCapacity
	}
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		if rulerepair.ValidatePersistentRepairInput(v) != nil || seen[v.IdentitySHA256] {
			return errors.New("profile backup contains an invalid or duplicate repair input")
		}
		seen[v.IdentitySHA256] = true
	}
	return nil
}

func validateProfileRepairInputs(state *stateFile) error {
	count, bytes := 0, 0
	for _, p := range state.Profiles {
		v := p.RepairInputs
		if v == nil {
			continue
		}
		if p.Profile == nil || v.Revision == 0 || v.Revision > maxSQLiteIntegerGeneration {
			return ErrProfileRepairInputsChanged
		}
		if err := validatePortableRepairInputs(v.Items); err != nil {
			return err
		}
		if err := validatePortableScopedRepairInputs(v.ScopedItems); err != nil {
			return err
		}
		encoded, err := json.Marshal(v)
		if err != nil {
			return err
		}
		count += lenProfileRepairInputs(v)
		bytes += len(encoded)
	}
	// Share a bounded editing budget with current saved repairs. The entry count
	// fits the portable limit; the complete backup still has its 4 MiB limit.
	if v := state.RuntimePersistentRepairs; v != nil {
		for _, item := range v.Records {
			if item.State != RuntimePersistentRepairRevoked {
				count++
			}
		}
	}
	if count > maxProfileRepairInputs || bytes > runtimePersistentRepairMaxBytes {
		return ErrRuntimePersistentRepairCapacity
	}
	return nil
}

func backupProfileRepairInputs(state stateFile, profileID string) ([]rulerepair.PersistentRepairInput, error) {
	var values []rulerepair.PersistentRepairInput
	seen := map[string]bool{}
	appendInput := func(v rulerepair.PersistentRepairInput) {
		// An old retired record and its restored input describe the same edit.
		// Prefer current settings, then pending input, over historical retirement.
		key, _ := json.Marshal(struct {
			Target rulerepair.Target
			Scope  rulerepair.PersistentRepairScope
			Path   string
		}{v.Target, v.Scope, v.Path})
		if !seen[string(key)] {
			values = append(values, v)
			seen[string(key)] = true
		}
	}
	var retired []rulerepair.PersistentRepairInput
	if v := state.RuntimePersistentRepairs; v != nil {
		// Preserve original saved priority as presentation order. The order is
		// not restored execution priority; fresh review decides any overlap.
		records := append([]RuntimePersistentRepairStoredRecord(nil), v.Records...)
		sort.Slice(records, func(i, j int) bool { return records[i].SavedRevision() > records[j].SavedRevision() })
		for _, item := range records {
			if item.Scoped != nil || item.ProfileID() != profileID || item.State == RuntimePersistentRepairRevoked {
				continue
			}
			r := item.Record.Reviewed
			input, err := rulerepair.NewPersistentRepairInput(r.Target, r.Scope, r.Path, item.State)
			if err != nil {
				return nil, err
			}
			if item.State == RuntimePersistentRepairNeedsReview {
				retired = append(retired, input)
			} else {
				appendInput(input)
			}
		}
	}
	if v := state.Profiles[profileID].RepairInputs; v != nil {
		for _, input := range v.Items {
			appendInput(input)
		}
	}
	for _, input := range retired {
		appendInput(input)
	}
	return values, validatePortableRepairInputs(values)
}

func restoreProfileRepairInputs(state *stateFile, profileID string, values []rulerepair.PersistentRepairInput, nowMS int64) error {
	return restoreProfileRepairInputsWithScoped(state, profileID, values, nil, nowMS)
}

func restoreProfileRepairInputsWithScoped(state *stateFile, profileID string, values []rulerepair.PersistentRepairInput, scoped []rulerepair.ScopedPersistentRepairInput, nowMS int64) error {
	p := state.Profiles[profileID]
	if p.Profile == nil {
		return ErrProfileNotFound
	}
	var revision uint64
	if p.RepairInputs != nil {
		revision = p.RepairInputs.Revision
	}
	if revision >= maxSQLiteIntegerGeneration {
		return ErrRuntimePersistentRepairCapacity
	}
	p.RepairInputs = &storedProfileRepairInputs{Revision: revision + 1, Items: rulerepair.ClonePersistentRepairInputs(values), ScopedItems: persistentScopedClone(scoped)}
	state.Profiles[profileID] = p
	// Restore is an explicit replacement, even when YAML and policy are byte
	// identical. It must retire existing permissions independently of a content
	// digest comparison. Revoked records and their receipts remain untouched.
	if v := state.RuntimePersistentRepairs; v != nil {
		for i, item := range v.Records {
			if item.ProfileID() == profileID && item.State != RuntimePersistentRepairRevoked {
				if err := transitionRuntimePersistentRepair(v, i, RuntimePersistentRepairNeedsReview, nowMS); err != nil {
					return err
				}
			}
		}
	}
	return validateProfileRepairInputs(state)
}

// Only editing data is deleted. This command never changes a saved repair,
// native collection, original YAML or Host-owned draft.
type DeleteProfileRepairInputRequest struct {
	ExpectedConfigurationRevision string `json:"expected_configuration_revision"`
	ExpectedInputsRevision        string `json:"expected_inputs_revision"`
	InputSHA256                   string `json:"input_sha256"`
	ProfileID                     string `json:"profile_id"`
}

func deleteProfileRepairInput(state *stateFile, p DeleteProfileRepairInputRequest, lineage string) error {
	profile, ok := state.Profiles[p.ProfileID]
	if !ok {
		return ErrProfileNotFound
	}
	config, err := profileConfigurationRevision(*state, p.ProfileID, lineage)
	if err != nil || config != p.ExpectedConfigurationRevision || profileRepairInputsRevision(profile.RepairInputs, p.ProfileID, lineage) != p.ExpectedInputsRevision {
		return ErrProfileRepairInputsChanged
	}
	v := cloneProfileRepairInputs(profile.RepairInputs)
	if v == nil || v.Revision >= uint64(math.MaxInt64) {
		return ErrProfileRepairInputsChanged
	}
	for i, input := range v.Items {
		if input.IdentitySHA256 == p.InputSHA256 {
			v.Items = append(v.Items[:i], v.Items[i+1:]...)
			v.Revision++
			profile.RepairInputs = v
			state.Profiles[p.ProfileID] = profile
			return nil
		}
	}
	for i, input := range v.ScopedItems {
		if input.IdentitySHA256 == p.InputSHA256 {
			v.ScopedItems = append(v.ScopedItems[:i], v.ScopedItems[i+1:]...)
			v.Revision++
			profile.RepairInputs = v
			state.Profiles[p.ProfileID] = profile
			return nil
		}
	}
	return ErrProfileRepairInputsChanged
}
