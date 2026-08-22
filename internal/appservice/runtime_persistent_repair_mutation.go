package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"github.com/seanbao/netpilot/internal/rulerepair"
)

// Lexical field order is part of the immutable mutation command contract.
type applyRuntimePersistentRepairPayload struct {
	AcknowledgeExpandedScope   bool   `json:"acknowledge_expanded_scope"`
	AcknowledgePersistent      *bool  `json:"acknowledge_persistent,omitempty"`
	AcknowledgePriority        bool   `json:"acknowledge_priority"`
	ExpectedCollectionRevision string `json:"expected_collection_revision"`
	PreviewID                  string `json:"preview_id"`
	PreviewSHA256              string `json:"preview_sha256"`
	ProfileID                  string `json:"profile_id"`
}

type revokeRuntimePersistentRepairPayload struct {
	ExpectedCollectionRevision string `json:"expected_collection_revision"`
	ExpectedRecordRevision     uint64 `json:"expected_record_revision"`
	ExpectedRecordSHA256       string `json:"expected_record_sha256"`
	ProfileID                  string `json:"profile_id"`
	RecordID                   string `json:"record_id"`
}

// Toggling preserves the immutable reviewed scope and original priority. A
// restored setting still needs a current, admitted native publication to run.
type setRuntimePersistentRepairEnabledPayload struct {
	Enabled                       *bool  `json:"enabled"`
	ExpectedCollectionRevision    string `json:"expected_collection_revision"`
	ExpectedConfigurationRevision string `json:"expected_configuration_revision"`
	ExpectedRecordRevision        uint64 `json:"expected_record_revision"`
	ExpectedRecordSHA256          string `json:"expected_record_sha256"`
	ProfileID                     string `json:"profile_id"`
	RecordID                      string `json:"record_id"`
}

// This is a desired-state receipt, with no claim of native installation or
// successful business traffic. The immutable provenance is stored separately.
type runtimePersistentRepairMutationReceipt struct {
	RecordID           string `json:"record_id"`
	Revision           uint64 `json:"revision"`
	RecordSHA256       string `json:"record_sha256"`
	CollectionRevision string `json:"collection_revision"`
	Epoch              uint64 `json:"epoch"`
	State              string `json:"state"`
}

type RuntimePersistentRepairMutationResult struct {
	ProfileID          string
	RecordID           string
	RecordRevision     uint64
	RecordSHA256       string
	CollectionRevision string
	Epoch              uint64
	State              string
}

func canonicalRuntimePersistentRepairMutation(operation CoreMutationOperation, raw json.RawMessage) (json.RawMessage, any, bool, error) {
	switch operation {
	case CoreMutationSetRuntimePersistentRepairEnabled:
		var p setRuntimePersistentRepairEnabledPayload
		if err := decodeStrictJSON(raw, &p); err != nil {
			return nil, nil, true, err
		}
		if p.Enabled == nil || !runtimeCatalogBoundedText(p.ProfileID, 128) || !validRuntimeTemporaryTargetID(p.RecordID, "prr1:") || p.ExpectedRecordRevision == 0 ||
			!validConfigurationRevision(p.ExpectedRecordSHA256) || !validConfigurationRevision(p.ExpectedCollectionRevision) || !validConfigurationRevision(p.ExpectedConfigurationRevision) {
			return nil, nil, true, ErrRuntimePersistentRepairConflict
		}
		return marshalCanonicalRuntimePayload(p, operation)
	case CoreMutationApplyRuntimePersistentRepair:
		var p applyRuntimePersistentRepairPayload
		if err := decodeStrictJSON(raw, &p); err != nil {
			return nil, nil, true, err
		}
		if !runtimeCatalogBoundedText(p.ProfileID, 128) || !validRuntimeTemporaryTargetID(p.PreviewID, "prp1:") ||
			!validConfigurationRevision(p.PreviewSHA256) || !validConfigurationRevision(p.ExpectedCollectionRevision) {
			return nil, nil, true, ErrRuntimePersistentRepairPreview
		}
		return marshalCanonicalRuntimePayload(p, operation)
	case CoreMutationRevokeRuntimePersistentRepair:
		var p revokeRuntimePersistentRepairPayload
		if err := decodeStrictJSON(raw, &p); err != nil {
			return nil, nil, true, err
		}
		if !runtimeCatalogBoundedText(p.ProfileID, 128) || !validRuntimeTemporaryTargetID(p.RecordID, "prr1:") || p.ExpectedRecordRevision == 0 ||
			!validConfigurationRevision(p.ExpectedRecordSHA256) || !validConfigurationRevision(p.ExpectedCollectionRevision) {
			return nil, nil, true, ErrRuntimePersistentRepairConflict
		}
		return marshalCanonicalRuntimePayload(p, operation)
	}
	return nil, nil, false, nil
}

func (s *Service) applyRuntimePersistentRepairMutation(ctx context.Context, state *stateFile, validated validatedCoreMutation, now time.Time, samples ...runtimeEnhancementControlClockSample) (json.RawMessage, *mutationRejection, bool) {
	reject := func(err error) (json.RawMessage, *mutationRejection, bool) {
		return nil, &mutationRejection{code: "conflict", message: err.Error()}, true
	}
	store := s.stateStore() // The shared durable journal owns the Core lock.
	switch p := validated.typedPayload.(type) {
	case setRuntimePersistentRepairEnabledPayload:
		if err := runtimePersistentRepairClockLocked(store, now.UnixMilli()); err != nil {
			return reject(err)
		}
		configuration, err := profileConfigurationRevision(*state, p.ProfileID, store.version.Lineage)
		if err != nil || configuration != p.ExpectedConfigurationRevision || runtimePersistentRepairRevision(state.RuntimePersistentRepairs, store.version.Lineage) != p.ExpectedCollectionRevision {
			return reject(ErrRuntimePersistentRepairConflict)
		}
		v := cloneRuntimePersistentRepairs(state.RuntimePersistentRepairs)
		if v == nil {
			return reject(ErrRuntimePersistentRepairConflict)
		}
		for i, item := range v.Records {
			if item.RecordID() != p.RecordID || item.ProfileID() != p.ProfileID {
				continue
			}
			// A historical V1 named path cannot acquire current forward
			// authorization through a toggle. Disable/revoke remain available.
			if *p.Enabled && item.Scoped == nil {
				return reject(rulerepair.ErrPersistentRepairNeedsReview)
			}
			from, to := RuntimePersistentRepairEnabled, RuntimePersistentRepairDisabled
			if *p.Enabled {
				from, to = to, from
			}
			if item.State != from || item.Revision != p.ExpectedRecordRevision || item.RecordSHA256() != p.ExpectedRecordSHA256 || item.ConfigurationRevision() != configuration {
				return reject(ErrRuntimePersistentRepairConflict)
			}
			if err := transitionRuntimePersistentRepair(v, i, to, now.UnixMilli()); err != nil {
				return reject(err)
			}
			state.RuntimePersistentRepairs = v
			return runtimePersistentRepairResultBytes(state, store.version.Lineage, v.Records[i])
		}
		return reject(ErrRuntimePersistentRepairConflict)
	case applyRuntimePersistentRepairPayload:
		lease, exists := store.runtimePersistentRepairPreviews[p.PreviewID]
		if exists && lease.Scoped != nil {
			return s.applyRuntimeScopedPersistentRepairMutation(ctx, state, p, lease, now, samples...)
		}
		// Keep canonical decoding and historical committed journal replay,
		// but never turn a retained V1 preview into new persistent consent.
		return reject(ErrRuntimePersistentRepairPreview)
	case revokeRuntimePersistentRepairPayload:
		if err := runtimePersistentRepairClockLocked(store, now.UnixMilli()); err != nil {
			return reject(err)
		}
		if runtimePersistentRepairRevision(state.RuntimePersistentRepairs, store.version.Lineage) != p.ExpectedCollectionRevision {
			return reject(ErrRuntimePersistentRepairConflict)
		}
		v := cloneRuntimePersistentRepairs(state.RuntimePersistentRepairs)
		if v == nil {
			return reject(ErrRuntimePersistentRepairConflict)
		}
		for i, item := range v.Records {
			if item.RecordID() != p.RecordID || item.ProfileID() != p.ProfileID {
				continue
			}
			if item.Revision != p.ExpectedRecordRevision || item.RecordSHA256() != p.ExpectedRecordSHA256 {
				return reject(ErrRuntimePersistentRepairConflict)
			}
			if err := transitionRuntimePersistentRepair(v, i, RuntimePersistentRepairRevoked, now.UnixMilli()); err != nil {
				return reject(err)
			}
			result := v.Records[i]
			pruneRuntimePersistentRepairHistory(v)
			state.RuntimePersistentRepairs = v
			return runtimePersistentRepairResultBytes(state, store.version.Lineage, result)
		}
		return reject(ErrRuntimePersistentRepairConflict)
	}
	return nil, nil, false
}

func runtimePersistentRepairResultBytes(state *stateFile, lineage string, item RuntimePersistentRepairStoredRecord) (json.RawMessage, *mutationRejection, bool) {
	if err := validateRuntimePersistentRepairs(state); err != nil {
		return nil, &mutationRejection{code: "failed_precondition", message: err.Error()}, true
	}
	result := runtimePersistentRepairMutationReceipt{RecordID: item.RecordID(), Revision: item.Revision, RecordSHA256: item.RecordSHA256(),
		CollectionRevision: runtimePersistentRepairRevision(state.RuntimePersistentRepairs, lineage), Epoch: state.RuntimePersistentRepairs.Epoch, State: item.State}
	b, err := json.Marshal(result)
	if err != nil || len(b) > maxMutationResultBytes {
		return nil, &mutationRejection{code: "failed_precondition", message: ErrRuntimePersistentRepairCapacity.Error()}, true
	}
	return b, nil, true
}

func decodeRuntimePersistentRepairMutationReceipt(raw json.RawMessage) (runtimePersistentRepairMutationReceipt, error) {
	var result runtimePersistentRepairMutationReceipt
	if len(raw) == 0 || len(raw) > maxMutationResultBytes {
		return result, ErrRuntimePersistentRepairCapacity
	}
	if err := decodeStrictJSON(raw, &result); err != nil {
		return result, err
	}
	if !validRuntimeTemporaryTargetID(result.RecordID, "prr1:") || result.Revision == 0 || result.Epoch < result.Revision ||
		!validConfigurationRevision(result.RecordSHA256) || !validConfigurationRevision(result.CollectionRevision) ||
		(result.State != RuntimePersistentRepairEnabled && result.State != RuntimePersistentRepairDisabled && result.State != RuntimePersistentRepairRevoked) {
		return result, ErrRuntimePersistentRepairConflict
	}
	b, err := json.Marshal(result)
	if err != nil || !bytes.Equal(b, raw) {
		return result, ErrRuntimePersistentRepairConflict
	}
	return result, nil
}

func runtimePersistentRepairMutationOutcome(record storedMutationRecord) *RuntimePersistentRepairMutationResult {
	if record.State != MutationStateCommitted {
		return nil
	}
	_, typed, handled, err := canonicalRuntimePersistentRepairMutation(record.Operation, record.Payload)
	if err != nil || !handled {
		return nil
	}
	result, err := decodeRuntimePersistentRepairMutationReceipt(record.Result)
	if err != nil {
		return nil
	}
	profileID := ""
	switch p := typed.(type) {
	case setRuntimePersistentRepairEnabledPayload:
		profileID = p.ProfileID
		expected := RuntimePersistentRepairDisabled
		if *p.Enabled {
			expected = RuntimePersistentRepairEnabled
		}
		if result.State != expected || result.RecordID != p.RecordID || result.RecordSHA256 != p.ExpectedRecordSHA256 || result.Revision <= p.ExpectedRecordRevision {
			return nil
		}
	case applyRuntimePersistentRepairPayload:
		profileID = p.ProfileID
		if result.State != RuntimePersistentRepairEnabled {
			return nil
		}
	case revokeRuntimePersistentRepairPayload:
		profileID = p.ProfileID
		if result.State != RuntimePersistentRepairRevoked || result.RecordID != p.RecordID || result.RecordSHA256 != p.ExpectedRecordSHA256 || result.Revision < p.ExpectedRecordRevision {
			return nil
		}
	}
	return &RuntimePersistentRepairMutationResult{ProfileID: profileID, RecordID: result.RecordID, RecordRevision: result.Revision, RecordSHA256: result.RecordSHA256,
		CollectionRevision: result.CollectionRevision, Epoch: result.Epoch, State: result.State}
}
