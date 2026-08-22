package appservice

import (
	"encoding/json"
	"errors"
	"sort"

	"github.com/seanbao/netpilot/internal/rulerepair"
)

func validatePortableScopedRepairInputs(values []rulerepair.ScopedPersistentRepairInput) error {
	if len(values) > maxProfileRepairInputs {
		return ErrRuntimePersistentRepairCapacity
	}
	seen := make(map[string]bool, len(values))
	for _, input := range values {
		if rulerepair.ValidateScopedPersistentRepairInput(input) != nil || seen[input.IdentitySHA256] {
			return errors.New("profile backup contains an invalid or duplicate scoped repair input")
		}
		seen[input.IdentitySHA256] = true
	}
	return nil
}

// Only portable intent is exported. Neither committed consent, evidence,
// original native actors nor short source leases may travel through a backup.
func backupProfileScopedRepairInputs(state stateFile, profileID string) ([]rulerepair.ScopedPersistentRepairInput, error) {
	var values, retired []rulerepair.ScopedPersistentRepairInput
	seen := make(map[string]bool)
	appendInput := func(input rulerepair.ScopedPersistentRepairInput) {
		key, _ := json.Marshal(struct {
			Target rulerepair.Target
			Scope  rulerepair.PersistentRepairScope
			Recipe rulerepair.ScopedPersistentPathRecipe
		}{input.Target, input.Scope, input.Recipe})
		if !seen[string(key)] {
			seen[string(key)] = true
			values = append(values, input)
		}
	}
	if owner := state.RuntimePersistentRepairs; owner != nil {
		records := append([]RuntimePersistentRepairStoredRecord(nil), owner.Records...)
		sort.Slice(records, func(i, j int) bool { return records[i].SavedRevision() > records[j].SavedRevision() })
		for _, item := range records {
			if item.Scoped == nil || item.ProfileID() != profileID || item.State == RuntimePersistentRepairRevoked {
				continue
			}
			input, err := rulerepair.NewScopedPersistentRepairInput(*item.Scoped, item.State)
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
	if stored := state.Profiles[profileID].RepairInputs; stored != nil {
		for _, input := range stored.ScopedItems {
			appendInput(persistentScopedClone(input))
		}
	}
	for _, input := range retired {
		appendInput(input)
	}
	return values, validatePortableScopedRepairInputs(values)
}
