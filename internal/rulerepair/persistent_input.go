package rulerepair

import "encoding/json"

// PersistentRepairInput is portable editing data. It deliberately cannot be
// passed to the execution builder: it has no record ID, original rule anchor,
// source binding, comparison, acknowledgement or execution permission.
type PersistentRepairInput struct {
	SchemaVersion  uint32                `json:"schema_version"`
	Target         Target                `json:"target"`
	Scope          PersistentRepairScope `json:"scope"`
	Path           string                `json:"path"`
	PreviousState  string                `json:"previous_state"`
	IdentitySHA256 string                `json:"identity_sha256"`
}

func NewPersistentRepairInput(target Target, scope PersistentRepairScope, path, previousState string) (PersistentRepairInput, error) {
	v := PersistentRepairInput{SchemaVersion: 1, Target: target, Scope: clone(scope), Path: path, PreviousState: previousState}
	v.IdentitySHA256 = persistentRepairInputIdentity(v)
	return v, ValidatePersistentRepairInput(v)
}

func persistentRepairInputIdentity(v PersistentRepairInput) string {
	v.IdentitySHA256 = ""
	return contentHash(struct {
		Domain string
		Input  PersistentRepairInput
	}{"netpilot-portable-repair-input-v1", v})
}

func ValidatePersistentRepairInput(v PersistentRepairInput) error {
	if v.SchemaVersion != 1 || !safePath(v.Path) ||
		(v.PreviousState != "enabled" && v.PreviousState != "disabled" && v.PreviousState != "needs_review") {
		return ErrInput
	}
	if _, err := ExactPersistentRepairScope(v.Target); err != nil {
		return err
	}
	scope, err := canonicalRepairScope(v.Scope)
	if err != nil || !samePersistentScope(scope, v.Scope) {
		return ErrInput
	}
	encoded, err := json.Marshal(v)
	if err != nil || len(encoded) > MaxPersistentRepairBytes || v.IdentitySHA256 != persistentRepairInputIdentity(v) {
		return ErrInput
	}
	return nil
}

func ClonePersistentRepairInputs(values []PersistentRepairInput) []PersistentRepairInput {
	return clone(values)
}
