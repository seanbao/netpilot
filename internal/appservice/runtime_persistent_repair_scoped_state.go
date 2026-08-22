package appservice

import "github.com/seanbao/netpilot/internal/rulerepair"

func (r RuntimePersistentRepairStoredRecord) ProfileID() string {
	if r.Scoped != nil {
		return r.Scoped.Reviewed.ProfileID
	}
	return r.Record.Reviewed.ProfileID
}
func (r RuntimePersistentRepairStoredRecord) RecordID() string {
	if r.Scoped != nil {
		return r.Scoped.ID
	}
	return r.Record.ID
}
func (r RuntimePersistentRepairStoredRecord) RecordSHA256() string {
	if r.Scoped != nil {
		return r.Scoped.IdentitySHA256
	}
	return r.Record.IdentitySHA256
}
func (r RuntimePersistentRepairStoredRecord) SavedRevision() uint64 {
	if r.Scoped != nil {
		return r.Scoped.Revision
	}
	return r.Record.Revision
}
func (r RuntimePersistentRepairStoredRecord) SavedAtUnixMS() int64 {
	if r.Scoped != nil {
		return r.Scoped.SavedAtUnixMS
	}
	return r.Record.SavedAtUnixMS
}
func (r RuntimePersistentRepairStoredRecord) ConfigurationRevision() string {
	if r.Scoped != nil {
		return r.Scoped.Reviewed.ConfigurationRevision
	}
	return r.Record.Reviewed.ConfigurationRevision
}

func appendRuntimeScopedPersistentRepair(state *stateFile, record rulerepair.ScopedPersistentRepairRecord, lineage, expected string, native RuntimePersistentRepairNativeBinding) error {
	if expected != runtimePersistentRepairRevision(state.RuntimePersistentRepairs, lineage) || rulerepair.ValidateScopedPersistentRepairRecord(record) != nil {
		return ErrRuntimePersistentRepairConflict
	}
	configuration, err := profileConfigurationRevision(*state, record.Reviewed.ProfileID, lineage)
	if err != nil || configuration != record.Reviewed.ConfigurationRevision {
		return ErrRuntimePersistentRepairConflict
	}
	v := cloneRuntimePersistentRepairs(state.RuntimePersistentRepairs)
	if v == nil {
		v = &runtimePersistentRepairState{SchemaVersion: runtimePersistentRepairScopedStateSchema, Epoch: 1, ClockUnixMS: record.SavedAtUnixMS, Records: []RuntimePersistentRepairStoredRecord{}}
	}
	if record.SavedAtUnixMS < v.ClockUnixMS {
		return ErrRuntimePersistentRepairConflict
	}
	revision, err := nextPersistentRepairEpoch(v)
	if err != nil || revision != record.Revision {
		return ErrRuntimePersistentRepairConflict
	}
	v.SchemaVersion = runtimePersistentRepairScopedStateSchema
	r := record
	v.Records = append(v.Records, RuntimePersistentRepairStoredRecord{Scoped: &r, NativeBinding: &native, Revision: revision, State: RuntimePersistentRepairEnabled, ChangedAtUnixMS: record.SavedAtUnixMS})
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

func scopedPersistentUseMatchesStored(u RuntimePersistentRepairScopedUseFacts, r RuntimePersistentRepairStoredRecord) bool {
	if r.Scoped == nil || !runtimeCatalogBoundedText(u.AttemptReference, 256) || u.RecordID != r.RecordID() || u.RecordRevision != r.SavedRevision() || u.RecordSHA256 != r.RecordSHA256() || u.ActivationRevision < r.SavedRevision() || u.CollectionEpoch < u.ActivationRevision || u.StartedAtUnixMS < r.SavedAtUnixMS() || u.EndedAtUnixMS < u.StartedAtUnixMS || u.Rule != r.Scoped.Reviewed.Rule {
		return false
	}
	if u.Target.Port != r.Scoped.Reviewed.Evidence.Target.Identity.Port || u.Target.Protocol != r.Scoped.Reviewed.Evidence.Target.Identity.Protocol || u.DestinationIsFakeIP || len(u.AdapterChain) == 0 || len(u.AdapterChain) > 16 {
		return false
	}
	if u.Outcome != "adapter_return" && u.Outcome != "stream_complete" && u.Outcome != "stream_error" && u.Outcome != "adapter_error" && u.Outcome != "adapter_return_error" {
		return false
	}
	return true
}
