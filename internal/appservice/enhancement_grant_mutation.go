package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

// These commands contain references and CAS fences only. Neither a desired
// record nor native observations can enter through a public mutation payload.
// Field order is the existing cross-language lexical JSON contract.
type confirmEnhancementGrantMutationPayload struct {
	ExpectedCollectionRevision string `json:"expected_collection_revision"`
	ExpectedSlotRevision       string `json:"expected_slot_revision"`
	ProfileID                  string `json:"profile_id"`
	ReviewID                   string `json:"review_id"`
	ReviewSHA256               string `json:"review_sha256"`
}

type revokeEnhancementGrantMutationPayload struct {
	ExpectedCollectionRevision string `json:"expected_collection_revision"`
	ExpectedRecordRevision     uint64 `json:"expected_record_revision"`
	ExpectedRecordSHA256       string `json:"expected_record_sha256"`
	ExpectedSlotRevision       string `json:"expected_slot_revision"`
	ProfileID                  string `json:"profile_id"`
	RecordID                   string `json:"record_id"`
}

// A journal receipt proves only the desired-state transition. It does not
// retain a native capture, execute a path, or restore an admission capability.
type enhancementGrantMutationReceipt struct {
	RecordID     string `json:"record_id"`
	Revision     uint64 `json:"revision"`
	RecordSHA256 string `json:"record_sha256"`
	SlotRevision string `json:"slot_revision"`
	Epoch        uint64 `json:"epoch"`
	State        string `json:"state"`
}

type EnhancementGrantMutationResult struct {
	ProfileID    string
	RecordID     string
	Revision     uint64
	RecordSHA256 string
	SlotRevision string
	Epoch        uint64
	State        string
}

func canonicalEnhancementGrantMutationPayload(operation CoreMutationOperation, raw json.RawMessage) (json.RawMessage, any, bool, error) {
	switch operation {
	case CoreMutationConfirmEnhancementGrant:
		var p confirmEnhancementGrantMutationPayload
		if err := decodeStrictJSON(raw, &p); err != nil {
			return nil, nil, true, err
		}
		if !runtimeCatalogBoundedText(p.ProfileID, 256) || !validRuntimeTemporaryTargetID(p.ReviewID, "egrp1:") ||
			!validConfigurationRevision(p.ReviewSHA256) || !validConfigurationRevision(p.ExpectedCollectionRevision) || !validConfigurationRevision(p.ExpectedSlotRevision) {
			return nil, nil, true, ErrEnhancementGrantState
		}
		return marshalCanonicalEnhancementGrantPayload(p, raw, operation)
	case CoreMutationRevokeEnhancementGrant:
		var p revokeEnhancementGrantMutationPayload
		if err := decodeStrictJSON(raw, &p); err != nil {
			return nil, nil, true, err
		}
		if !runtimeCatalogBoundedText(p.ProfileID, 256) || !runtimeCatalogBoundedText(p.RecordID, 128) || p.ExpectedRecordRevision == 0 ||
			!validConfigurationRevision(p.ExpectedRecordSHA256) || !validConfigurationRevision(p.ExpectedCollectionRevision) || !validConfigurationRevision(p.ExpectedSlotRevision) {
			return nil, nil, true, ErrEnhancementGrantState
		}
		return marshalCanonicalEnhancementGrantPayload(p, raw, operation)
	}
	return nil, nil, false, nil
}

func marshalCanonicalEnhancementGrantPayload(payload any, raw json.RawMessage, operation CoreMutationOperation) (json.RawMessage, any, bool, error) {
	canonical, typed, handled, err := marshalCanonicalRuntimePayload(payload, operation)
	if err == nil && !bytes.Equal(canonical, raw) {
		err = errors.New("enhancement grant command must use the exact current canonical fields")
	}
	return canonical, typed, handled, err
}

func (s *Service) applyEnhancementGrantMutation(ctx context.Context, state *stateFile, validated validatedCoreMutation, now time.Time) (json.RawMessage, *mutationRejection, bool) {
	reject := func(err error) (json.RawMessage, *mutationRejection, bool) {
		return nil, &mutationRejection{code: "conflict", message: err.Error()}, true
	}
	store := s.stateStore() // ExecuteCoreMutation already holds this Core lock.
	switch p := validated.typedPayload.(type) {
	case confirmEnhancementGrantMutationPayload:
		lease, exists := store.enhancementGrantPreviews[p.ReviewID]
		if !exists || lease.Review.ProfileID != p.ProfileID || lease.Review.ReviewSHA256 != p.ReviewSHA256 ||
			lease.Review.CollectionRevision != p.ExpectedCollectionRevision || lease.Review.SlotRevision != p.ExpectedSlotRevision ||
			!enhancementReviewScopeSupported(lease.Scope) {
			return reject(ErrEnhancementGrantState)
		}
		if err := validateEnhancementGrantReviewLeasePhaseLocked(ctx, store, lease, now, "execution"); err != nil {
			return reject(err)
		}
		v := cloneEnhancementGrants(state.EnhancementGrants)
		if v == nil || now.UnixMilli() < v.ClockUnixMS || now.UnixMilli() <= 0 ||
			p.ExpectedCollectionRevision != enhancementGrantCollectionRevision(v, store.version.Lineage) ||
			p.ExpectedSlotRevision != enhancementGrantSlotRevision(v, store.version.Lineage, p.ProfileID, lease.Review.ScopeSHA256) ||
			lease.Review.ScopeSHA256 != enhancementGrantScopeSHA256(lease.Scope) {
			return reject(ErrEnhancementGrantState)
		}
		replaceIndex := -1
		for i, slot := range v.Slots {
			if slot.ProfileID == p.ProfileID && slot.ScopeSHA256 == lease.Review.ScopeSHA256 {
				if slot.Record == nil || slot.State == model.EnhancementGrantImportedPendingReview ||
					slot.Record.ID != lease.Review.ReplacesRecordID || slot.Record.Revision != lease.Review.ReplacesRecordRevision || slot.State != lease.Review.ReplacesState {
					return reject(ErrEnhancementGrantState)
				}
				replaceIndex = i
			}
		}
		if replaceIndex < 0 && (lease.Review.ReplacesRecordID != "" || lease.Review.ReplacesRecordRevision != 0 || lease.Review.ReplacesState != "") {
			return reject(ErrEnhancementGrantState)
		}
		epoch, err := nextEnhancementGrantEpoch(v)
		if err != nil {
			return reject(err)
		}
		id, err := freshRuntimeTemporaryTargetID("egr1:")
		if err != nil {
			return reject(err)
		}
		for _, previous := range v.Slots {
			if previous.Record != nil && previous.Record.ID == id {
				return reject(ErrEnhancementGrantState)
			}
		}
		configuration, err := profileConfigurationRevision(*state, p.ProfileID, store.version.Lineage)
		if err != nil || configuration != lease.Review.ConfigurationRevision {
			return reject(ErrEnhancementGrantState)
		}
		record := model.EnhancementGrantRecord{SchemaVersion: enhancementGrantSchema, ID: id, Revision: epoch,
			Source: model.EnhancementGrantSource{ProfileID: p.ProfileID, ContentSHA256: state.Profiles[p.ProfileID].ContentRef.ContentSHA256, ConfigurationRevision: configuration},
			Scope:  lease.Scope, Permissions: lease.Permissions, Origin: "explicit_review_confirm", ReviewSHA256: p.ReviewSHA256, CreatedAtUnixMS: now.UnixMilli()}
		record = cloneEnhancementGrantRecord(record)
		record.IdentitySHA256 = enhancementGrantRecordSHA256(record)
		v.ClockUnixMS = now.UnixMilli()
		slot := model.EnhancementGrantSlot{ProfileID: p.ProfileID, ScopeSHA256: lease.Review.ScopeSHA256, Revision: epoch,
			State: model.EnhancementGrantActive, Reason: "explicit_review_confirm", ChangedAtUnixMS: now.UnixMilli(), Record: &record}
		if replaceIndex < 0 {
			v.Slots = append(v.Slots, slot)
		} else {
			// This replaces only the exact displayed semantic slot with a fresh
			// consent ID/epoch. It never changes or revives the prior record;
			// immutable old journal receipts retain their original transition.
			v.Slots[replaceIndex] = slot
		}
		state.EnhancementGrants = v
		return enhancementGrantMutationResultBytes(state, store.version.Lineage, slot)
	case revokeEnhancementGrantMutationPayload:
		v := state.EnhancementGrants
		if v == nil || p.ExpectedCollectionRevision != enhancementGrantCollectionRevision(v, store.version.Lineage) {
			return reject(ErrEnhancementGrantState)
		}
		for _, slot := range v.Slots {
			if slot.ProfileID != p.ProfileID || slot.Record == nil || slot.Record.ID != p.RecordID {
				continue
			}
			if slot.Record.Revision != p.ExpectedRecordRevision || slot.Record.IdentitySHA256 != p.ExpectedRecordSHA256 {
				return reject(ErrEnhancementGrantState)
			}
			if err := transitionEnhancementGrantSlot(state, store.version.Lineage, p.ExpectedCollectionRevision, p.ExpectedSlotRevision,
				p.ProfileID, slot.ScopeSHA256, model.EnhancementGrantRevoked, "explicit_revoke", now.UnixMilli()); err != nil {
				return reject(err)
			}
			for _, result := range state.EnhancementGrants.Slots {
				if result.ProfileID == p.ProfileID && result.ScopeSHA256 == slot.ScopeSHA256 {
					return enhancementGrantMutationResultBytes(state, store.version.Lineage, result)
				}
			}
			return reject(ErrEnhancementGrantState)
		}
		return reject(ErrEnhancementGrantState)
	}
	return nil, nil, false
}

func enhancementGrantMutationResultBytes(state *stateFile, lineage string, slot model.EnhancementGrantSlot) (json.RawMessage, *mutationRejection, bool) {
	if slot.Record == nil || validateEnhancementGrantBindings(state, lineage) != nil {
		return nil, &mutationRejection{code: "failed_precondition", message: ErrEnhancementGrantState.Error()}, true
	}
	result := enhancementGrantMutationReceipt{RecordID: slot.Record.ID, Revision: slot.Revision, RecordSHA256: slot.Record.IdentitySHA256,
		SlotRevision: enhancementGrantSlotRevision(state.EnhancementGrants, lineage, slot.ProfileID, slot.ScopeSHA256), Epoch: state.EnhancementGrants.Epoch, State: slot.State}
	encoded, err := json.Marshal(result)
	if err != nil || len(encoded) > maxMutationResultBytes {
		return nil, &mutationRejection{code: "failed_precondition", message: "enhancement grant receipt exceeds journal capacity"}, true
	}
	return encoded, nil, true
}

func decodeEnhancementGrantMutationReceipt(raw json.RawMessage) (enhancementGrantMutationReceipt, error) {
	var result enhancementGrantMutationReceipt
	if len(raw) == 0 || len(raw) > maxMutationResultBytes || decodeStrictJSON(raw, &result) != nil ||
		!runtimeCatalogBoundedText(result.RecordID, 128) || result.Revision == 0 || result.Epoch < result.Revision ||
		!validConfigurationRevision(result.RecordSHA256) || !validConfigurationRevision(result.SlotRevision) ||
		result.State != model.EnhancementGrantActive && result.State != model.EnhancementGrantRevoked {
		return result, ErrEnhancementGrantState
	}
	canonical, err := json.Marshal(result)
	if err != nil || !bytes.Equal(canonical, raw) {
		return result, errors.New("enhancement grant receipt is not canonical")
	}
	return result, nil
}

func enhancementGrantMutationOutcome(record storedMutationRecord) *EnhancementGrantMutationResult {
	if record.State != MutationStateCommitted {
		return nil
	}
	_, typed, handled, err := canonicalEnhancementGrantMutationPayload(record.Operation, record.Payload)
	if err != nil || !handled {
		return nil
	}
	result, err := decodeEnhancementGrantMutationReceipt(record.Result)
	if err != nil {
		return nil
	}
	profileID := ""
	switch p := typed.(type) {
	case confirmEnhancementGrantMutationPayload:
		profileID = p.ProfileID
		if result.State != model.EnhancementGrantActive || !validRuntimeTemporaryTargetID(result.RecordID, "egr1:") {
			return nil
		}
	case revokeEnhancementGrantMutationPayload:
		profileID = p.ProfileID
		// Imported immutable record revisions may be foreign MaxUint64 values.
		// Only the local slot/collection transition is our anti-ABA clock.
		if result.State != model.EnhancementGrantRevoked || result.RecordID != p.RecordID || result.RecordSHA256 != p.ExpectedRecordSHA256 || result.SlotRevision == p.ExpectedSlotRevision {
			return nil
		}
	}
	return &EnhancementGrantMutationResult{ProfileID: profileID, RecordID: result.RecordID, Revision: result.Revision,
		RecordSHA256: result.RecordSHA256, SlotRevision: result.SlotRevision, Epoch: result.Epoch, State: result.State}
}
