package appservice

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"sort"

	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

const (
	runtimePersistentRepairStateSchema       = 1
	runtimePersistentRepairScopedStateSchema = 2
	runtimePersistentRepairActiveLimit       = 64
	runtimePersistentRepairHistoryLimit      = 128
	runtimePersistentRepairMaxBytes          = 4 * 1024 * 1024
	RuntimePersistentRepairEnabled           = "enabled"
	RuntimePersistentRepairDisabled          = "disabled"
	RuntimePersistentRepairNeedsReview       = "needs_review"
	RuntimePersistentRepairRevoked           = "revoked"
)

var ErrRuntimePersistentRepairConflict = errors.New("persistent repair: reviewed rule collection changed")
var ErrRuntimePersistentRepairCapacity = errors.New("persistent repair: rule capacity exhausted")

// Desired-state transitions never rewrite the original immutable record or
// verification provenance. Enabled is a setting, never an installation receipt.
type RuntimePersistentRepairStoredRecord struct {
	Scoped           *rulerepair.ScopedPersistentRepairRecord `json:"scoped,omitempty"`
	ScopedRecentUses []RuntimePersistentRepairScopedUseFacts  `json:"scoped_recent_uses,omitempty"`
	RecentUses       []RuntimePersistentRepairUse             `json:"recent_uses,omitempty"`
	NativeBinding    *RuntimePersistentRepairNativeBinding    `json:"native_binding,omitempty"`
	Record           rulerepair.PersistentRepairRecord        `json:"record,omitzero"`
	Revision         uint64                                   `json:"revision"`
	State            string                                   `json:"state"`
	ChangedAtUnixMS  int64                                    `json:"changed_at_unix_ms"`
}

// A last-seen structural publication is distinct from the durable content
// binding. Under one owner it detects even equal-content A -> B -> A updates.
type RuntimePersistentRepairNativeBinding struct {
	OwnerEpoch    string `json:"owner_epoch"`
	RuleRevision  string `json:"rule_revision"`
	ProxyRevision string `json:"proxy_revision,omitempty"`
}

type runtimePersistentRepairState struct {
	SchemaVersion uint32                                `json:"schema_version"`
	Epoch         uint64                                `json:"epoch"`
	ClockUnixMS   int64                                 `json:"clock_unix_ms"`
	Records       []RuntimePersistentRepairStoredRecord `json:"records"`
}

func cloneRuntimePersistentRepairs(value *runtimePersistentRepairState) *runtimePersistentRepairState {
	if value == nil {
		return nil
	}
	clone := *value
	clone.Records = cloneStateSlice(value.Records)
	for i := range clone.Records {
		row := &clone.Records[i]
		row.Record.Reviewed.Scope = routing.ClonePersistentTargetScope(row.Record.Reviewed.Scope)
		if row.NativeBinding != nil {
			binding := *row.NativeBinding
			row.NativeBinding = &binding
		}
		if row.Scoped != nil {
			record := *row.Scoped
			review := &record.Reviewed
			review.Scope = routing.ClonePersistentTargetScope(review.Scope)
			if review.Recipe.FirstMember != nil {
				member := *review.Recipe.FirstMember
				review.Recipe.FirstMember = &member
			}
			review.ProviderBindings = cloneStateSlice(review.ProviderBindings)
			evidence := &review.Evidence
			evidence.Original.Layers = cloneStateSlice(evidence.Original.Layers)
			evidence.Selected.Layers = cloneStateSlice(evidence.Selected.Layers)
			if evidence.HTTP != nil {
				http := *evidence.HTTP
				evidence.HTTP = &http
			}
			row.Scoped = &record
		}
		// Only the outer use lists omit empty values on disk.
		row.RecentUses = append([]RuntimePersistentRepairUse(nil), row.RecentUses...)
		for j := range row.RecentUses {
			use := &row.RecentUses[j]
			use.Event = cloneRecentEvent(use.Event)
			use.Execution.Scope = routing.ClonePersistentTargetScope(use.Execution.Scope)
		}
		row.ScopedRecentUses = append([]RuntimePersistentRepairScopedUseFacts(nil), row.ScopedRecentUses...)
		for j := range row.ScopedRecentUses {
			use := &row.ScopedRecentUses[j]
			use.AdapterChain = cloneStateSlice(use.AdapterChain)
		}
	}
	return &clone
}

func validateRuntimePersistentRepairs(state *stateFile) error {
	v := state.RuntimePersistentRepairs
	if v == nil {
		return nil
	}
	if (v.SchemaVersion != runtimePersistentRepairStateSchema && v.SchemaVersion != runtimePersistentRepairScopedStateSchema) || v.Epoch == 0 || v.ClockUnixMS <= 0 || len(v.Records) > runtimePersistentRepairActiveLimit+runtimePersistentRepairHistoryLimit {
		return ErrRuntimePersistentRepairCapacity
	}
	ids := map[string]bool{}
	active, terminal := 0, 0
	seenAttempts := map[string]bool{}
	useCount := 0
	for _, item := range v.Records {
		if item.Scoped != nil {
			if v.SchemaVersion != runtimePersistentRepairScopedStateSchema || !reflect.DeepEqual(item.Record, rulerepair.PersistentRepairRecord{}) || len(item.RecentUses) != 0 || rulerepair.ValidateScopedPersistentRepairRecord(*item.Scoped) != nil ||
				item.NativeBinding == nil || !runtimeCatalogBoundedText(item.NativeBinding.OwnerEpoch, 128) || !validConfigurationRevision(item.NativeBinding.RuleRevision) || !validConfigurationRevision(item.NativeBinding.ProxyRevision) {
				return ErrRuntimePersistentRepairConflict
			}
			r := item.Scoped
			if ids[r.ID] || item.Revision < r.Revision || item.Revision > v.Epoch || item.ChangedAtUnixMS < r.SavedAtUnixMS || item.ChangedAtUnixMS > v.ClockUnixMS || len(item.ScopedRecentUses) > 8 {
				return ErrRuntimePersistentRepairConflict
			}
			ids[r.ID] = true
			for _, use := range item.ScopedRecentUses {
				if seenAttempts[use.AttemptReference] || !scopedPersistentUseMatchesStored(use, item) || use.EndedAtUnixMS > v.ClockUnixMS {
					return ErrRuntimePersistentRepairConflict
				}
				seenAttempts[use.AttemptReference] = true
				useCount++
			}
			switch item.State {
			case RuntimePersistentRepairEnabled:
				active++
				if item.Revision == r.Revision && item.ChangedAtUnixMS != r.SavedAtUnixMS || state.Profiles[r.Reviewed.ProfileID].Profile == nil {
					return ErrRuntimePersistentRepairConflict
				}
			case RuntimePersistentRepairDisabled, RuntimePersistentRepairNeedsReview:
				active++
				if item.Revision <= r.Revision || state.Profiles[r.Reviewed.ProfileID].Profile == nil {
					return ErrRuntimePersistentRepairConflict
				}
			case RuntimePersistentRepairRevoked:
				terminal++
				if item.Revision <= r.Revision {
					return ErrRuntimePersistentRepairConflict
				}
			default:
				return ErrRuntimePersistentRepairConflict
			}
			continue
		}
		if len(item.ScopedRecentUses) != 0 {
			return ErrRuntimePersistentRepairConflict
		}
		r := item.Record
		if item.NativeBinding != nil && (!runtimeCatalogBoundedText(item.NativeBinding.OwnerEpoch, 128) || !validConfigurationRevision(item.NativeBinding.RuleRevision)) ||
			r.Reviewed.EvidenceKind == "native_fixed_address_comparison" && item.NativeBinding == nil {
			return ErrRuntimePersistentRepairConflict
		}
		if err := rulerepair.ValidatePersistentRepairRecord(r); err != nil {
			return err
		}
		if ids[r.ID] || item.Revision < r.Revision || item.Revision > v.Epoch || item.ChangedAtUnixMS < r.SavedAtUnixMS || item.ChangedAtUnixMS > v.ClockUnixMS {
			return ErrRuntimePersistentRepairConflict
		}
		ids[r.ID] = true
		if len(item.RecentUses) > 8 {
			return ErrRuntimePersistentRepairCapacity
		}
		for _, use := range item.RecentUses {
			if seenAttempts[use.Event.AttemptID] || use.Event.ObservedUnixNS/1_000_000 > v.ClockUnixMS || use.Event.PersistentRoutesEpoch > v.Epoch || !runtimePersistentRepairUseMatchesRecord(use, r) {
				return ErrRuntimePersistentRepairConflict
			}
			seenAttempts[use.Event.AttemptID] = true
			useCount++
		}
		switch item.State {
		case RuntimePersistentRepairEnabled:
			active++
			if item.Revision == r.Revision && item.ChangedAtUnixMS != r.SavedAtUnixMS || state.Profiles[r.Reviewed.ProfileID].Profile == nil {
				return ErrRuntimePersistentRepairConflict
			}
		case RuntimePersistentRepairDisabled, RuntimePersistentRepairNeedsReview:
			active++
			if item.Revision <= r.Revision || state.Profiles[r.Reviewed.ProfileID].Profile == nil {
				return ErrRuntimePersistentRepairConflict
			}
		case RuntimePersistentRepairRevoked:
			terminal++
			if item.Revision <= r.Revision {
				return ErrRuntimePersistentRepairConflict
			}
		default:
			return ErrRuntimePersistentRepairConflict
		}
	}
	if active > runtimePersistentRepairActiveLimit || terminal > runtimePersistentRepairHistoryLimit || useCount > runtimePersistentRepairRecentLimit {
		return ErrRuntimePersistentRepairCapacity
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) > runtimePersistentRepairMaxBytes {
		return ErrRuntimePersistentRepairCapacity
	}
	return nil
}

// The collection revision includes the Core lineage. Bounded history pruning
// never makes an old empty collection or a recovered predecessor review valid.
func runtimePersistentRepairRevision(v *runtimePersistentRepairState, lineage string) string {
	epoch := uint64(1)
	if v != nil {
		epoch = v.Epoch
	}
	b, _ := json.Marshal(struct {
		Domain, Lineage string
		Epoch           uint64
	}{"netpilot-persistent-repair-collection-v1", lineage, epoch})
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:])
}

func nextPersistentRepairEpoch(v *runtimePersistentRepairState) (uint64, error) {
	if v.Epoch == math.MaxUint64 {
		return 0, ErrRuntimePersistentRepairCapacity
	}
	v.Epoch++
	return v.Epoch, nil
}

// This private reducer requires a record produced by the trusted review owner.
// It must be called inside the journal transaction, not from a transport body.
func appendRuntimePersistentRepair(state *stateFile, record rulerepair.PersistentRepairRecord, lineage, expectedRevision string, native ...RuntimePersistentRepairNativeBinding) error {
	if expectedRevision != runtimePersistentRepairRevision(state.RuntimePersistentRepairs, lineage) || lineage == "" {
		return ErrRuntimePersistentRepairConflict
	}
	if err := rulerepair.ValidatePersistentRepairRecord(record); err != nil {
		return err
	}
	encoded, _ := json.Marshal(record)
	record, _ = rulerepair.DecodePersistentRepairRecord(encoded)
	current, err := profileConfigurationRevision(*state, record.Reviewed.ProfileID, lineage)
	if err != nil || current != record.Reviewed.ConfigurationRevision {
		return ErrRuntimePersistentRepairConflict
	}
	v := cloneRuntimePersistentRepairs(state.RuntimePersistentRepairs)
	if v == nil {
		v = &runtimePersistentRepairState{SchemaVersion: runtimePersistentRepairStateSchema, Epoch: 1, ClockUnixMS: record.SavedAtUnixMS, Records: []RuntimePersistentRepairStoredRecord{}}
	}
	if record.SavedAtUnixMS < v.ClockUnixMS {
		return ErrRuntimePersistentRepairConflict
	}
	next, err := nextPersistentRepairEpoch(v)
	if err != nil {
		return err
	}
	if record.Revision != next {
		return ErrRuntimePersistentRepairConflict
	}
	// Ascending admission supplies an explicit total priority; each consumer
	// must use newest first and still match the SAME original rule anchor.
	item := RuntimePersistentRepairStoredRecord{Record: record, Revision: next, State: RuntimePersistentRepairEnabled, ChangedAtUnixMS: record.SavedAtUnixMS}
	if len(native) > 1 {
		return ErrRuntimePersistentRepairConflict
	}
	if len(native) == 1 {
		binding := native[0]
		item.NativeBinding = &binding
	}
	v.Records = append(v.Records, item)
	v.ClockUnixMS = record.SavedAtUnixMS
	pruneRuntimePersistentRepairHistory(v)
	check := *state
	check.RuntimePersistentRepairs = v
	if err := validateRuntimePersistentRepairs(&check); err != nil {
		return err
	}
	if err := validateProfileRepairInputs(&check); err != nil {
		return err
	}
	state.RuntimePersistentRepairs = v
	return nil
}

func transitionRuntimePersistentRepair(v *runtimePersistentRepairState, index int, status string, nowMS int64) error {
	if v == nil || index < 0 || index >= len(v.Records) || nowMS < v.ClockUnixMS {
		return ErrRuntimePersistentRepairConflict
	}
	if status != RuntimePersistentRepairEnabled && status != RuntimePersistentRepairDisabled && status != RuntimePersistentRepairNeedsReview && status != RuntimePersistentRepairRevoked {
		return ErrRuntimePersistentRepairConflict
	}
	item := v.Records[index]
	if status == RuntimePersistentRepairEnabled && item.State != RuntimePersistentRepairDisabled {
		return ErrRuntimePersistentRepairConflict
	}
	if item.State == RuntimePersistentRepairRevoked || item.State == status {
		return nil
	}
	if item.State == RuntimePersistentRepairNeedsReview && status != RuntimePersistentRepairRevoked {
		return ErrRuntimePersistentRepairConflict
	}
	next, err := nextPersistentRepairEpoch(v)
	if err != nil {
		return err
	}
	v.Records[index].Revision = next
	v.Records[index].State = status
	v.Records[index].ChangedAtUnixMS = nowMS
	v.ClockUnixMS = nowMS
	return nil
}

func pruneRuntimePersistentRepairHistory(v *runtimePersistentRepairState) {
	sort.Slice(v.Records, func(i, j int) bool { return v.Records[i].Revision > v.Records[j].Revision })
	terminal := 0
	kept := v.Records[:0]
	for _, item := range v.Records {
		if item.State == RuntimePersistentRepairRevoked {
			terminal++
			if terminal > runtimePersistentRepairHistoryLimit {
				continue
			}
		}
		kept = append(kept, item)
	}
	v.Records = kept
}

// Configuration edits retire permission in the same business transaction.
// Undoing to identical YAML must not revive a rule that now needs review.
func invalidateRuntimePersistentRepairConfiguration(state *stateFile, lineage string) error {
	v := state.RuntimePersistentRepairs
	if v == nil {
		return nil
	}
	for i, item := range v.Records {
		if item.State == RuntimePersistentRepairRevoked {
			continue
		}
		id := item.ProfileID()
		status := ""
		if state.Profiles[id].Profile == nil {
			status = RuntimePersistentRepairRevoked
		} else if item.State != RuntimePersistentRepairNeedsReview {
			revision, err := profileConfigurationRevision(*state, id, lineage)
			if err != nil || revision != item.ConfigurationRevision() {
				status = RuntimePersistentRepairNeedsReview
			}
		}
		if status != "" {
			if err := transitionRuntimePersistentRepair(v, i, status, v.ClockUnixMS); err != nil {
				return err
			}
		}
	}
	pruneRuntimePersistentRepairHistory(v)
	return nil
}

func invalidateRuntimeTargetDirectives(state *stateFile, lineage string) error {
	if err := invalidateRuntimeTemporaryTargetConfiguration(state, lineage); err != nil {
		return err
	}
	return invalidateRuntimePersistentRepairConfiguration(state, lineage)
}
