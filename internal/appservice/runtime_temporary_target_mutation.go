package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Lexical field order is the cross-language mutation-payload contract.
type applyRuntimeTemporaryTargetMutationPayload struct {
	ExpectedSlotRevision string `json:"expected_slot_revision"`
	PreviewID            string `json:"preview_id"`
	PreviewSHA256        string `json:"preview_sha256"`
	ProfileID            string `json:"profile_id"`
}
type revokeRuntimeTemporaryTargetMutationPayload struct {
	ExpectedRecordRevision uint64 `json:"expected_record_revision"`
	ExpectedRecordSHA256   string `json:"expected_record_sha256"`
	ExpectedSlotRevision   string `json:"expected_slot_revision"`
	ProfileID              string `json:"profile_id"`
	RecordID               string `json:"record_id"`
}

// The profile is already in the immutable command, so it is not duplicated in
// this <=512-byte receipt. No detailed provenance or execution claim is stored
// in the journal. Detailed records are a separate bounded business partition.
type runtimeTemporaryTargetMutationReceipt struct {
	RecordID        string `json:"record_id"`
	Revision        uint64 `json:"revision"`
	RecordSHA256    string `json:"record_sha256"`
	SlotRevision    string `json:"slot_revision"`
	ExpiresAtUnixMS int64  `json:"expires_at_unix_ms"`
	Epoch           uint64 `json:"epoch"`
	State           string `json:"state"`
}

type RuntimeTemporaryTargetRouteMutationResult struct {
	ProfileID               string
	RecordID                string
	RecordRevision          uint64
	RecordSHA256            string
	SlotRevision            string
	ExpiresAtUnixMS         int64
	Epoch                   uint64
	State                   string
	AppliesToNewConnections bool
}

func validRuntimeTemporaryTargetID(value, prefix string) bool {
	return len(value) == len(prefix)+32 && strings.HasPrefix(value, prefix) && validSHA256(strings.TrimPrefix(value, prefix)+strings.Repeat("0", 32))
}

func canonicalRuntimeTemporaryTargetMutation(operation CoreMutationOperation, raw json.RawMessage) (json.RawMessage, any, bool, error) {
	switch operation {
	case CoreMutationApplyRuntimeTemporaryTargetRoute:
		var payload applyRuntimeTemporaryTargetMutationPayload
		if err := decodeStrictJSON(raw, &payload); err != nil {
			return nil, nil, true, err
		}
		if !runtimeCatalogBoundedText(payload.ProfileID, 128) || !validRuntimeTemporaryTargetID(payload.PreviewID, "ttrp1:") ||
			!validConfigurationRevision(payload.PreviewSHA256) || !validConfigurationRevision(payload.ExpectedSlotRevision) {
			return nil, nil, true, ErrRuntimeTemporaryTargetRoutePreview
		}
		return marshalCanonicalRuntimePayload(payload, operation)
	case CoreMutationRevokeRuntimeTemporaryTargetRoute:
		var payload revokeRuntimeTemporaryTargetMutationPayload
		if err := decodeStrictJSON(raw, &payload); err != nil {
			return nil, nil, true, err
		}
		if !runtimeCatalogBoundedText(payload.ProfileID, 128) || !validRuntimeTemporaryTargetID(payload.RecordID, "ttr1:") || payload.ExpectedRecordRevision == 0 ||
			!validConfigurationRevision(payload.ExpectedRecordSHA256) || !validConfigurationRevision(payload.ExpectedSlotRevision) {
			return nil, nil, true, ErrRuntimeTemporaryTargetRouteConflict
		}
		return marshalCanonicalRuntimePayload(payload, operation)
	}
	return nil, nil, false, nil
}

func (s *Service) applyRuntimeTemporaryTargetMutation(ctx context.Context, state *stateFile, validated validatedCoreMutation, now time.Time, samples ...runtimeEnhancementControlClockSample) (json.RawMessage, *mutationRejection, bool) {
	reject := func(err error) (json.RawMessage, *mutationRejection, bool) {
		return nil, &mutationRejection{code: "conflict", message: err.Error()}, true
	}
	store := s.stateStore() // The journal already holds this Core lock.
	switch payload := validated.typedPayload.(type) {
	case applyRuntimeTemporaryTargetMutationPayload:
		lease, exists := store.runtimeTemporaryTargetPreviews[payload.PreviewID]
		if exists && lease.Scoped != nil {
			return applyRuntimeTemporaryTargetScopedLocked(ctx, store, state, payload, lease, now, samples...)
		}
		if !exists || lease.Preview.ProfileID != payload.ProfileID || lease.Preview.PreviewSHA256 != payload.PreviewSHA256 ||
			lease.Preview.SlotRevision != payload.ExpectedSlotRevision || lease.Preview.SelectedPath == nil ||
			now.UnixMilli() < lease.CreatedAtUnixMS || now.UnixMilli() >= lease.Preview.ValidUntilUnixMS {
			return reject(ErrRuntimeTemporaryTargetRoutePreview)
		}
		if err := runtimeTemporaryTargetClockLocked(store, now.UnixMilli()); err != nil {
			return reject(err)
		}
		if runtimeTemporaryTargetSlotRevision(state.RuntimeTemporaryTargetRoutes, store.version.Lineage, payload.ProfileID, lease.Request.Observation.Target) != payload.ExpectedSlotRevision {
			return reject(ErrRuntimeTemporaryTargetRouteConflict)
		}
		// A fresh issued snapshot may contain newer learning. It must still join
		// the exact original rule, candidate permission and current DNS source.
		resolved, err := resolveRuntimeTemporaryTargetRouteContextLocked(ctx, store, lease.Request, lease.Reader, func() time.Time { return now })
		if err != nil {
			return reject(err)
		}
		expected, current := lease.NativeAuthority, resolved.NativeAuthority
		expected.SnapshotIdentitySHA256, current.SnapshotIdentitySHA256 = "", ""
		expected.SnapshotGeneration, current.SnapshotGeneration = 0, 0
		if expected != current || resolved.Authority != lease.Preview.Authority {
			return reject(ErrRuntimeTemporaryTargetRouteSource)
		}
		if lease.ComparisonIdentitySHA256 != "" {
			if err := joinRuntimeTargetComparisonLocked(ctx, store, &resolved, lease.ComparisonIdentitySHA256, *lease.Preview.SelectedPath, lease.Reader, func() time.Time { return now }); err != nil {
				return reject(err)
			}
		}
		value := cloneRuntimeTemporaryTargetRoutes(state.RuntimeTemporaryTargetRoutes)
		if value == nil {
			value = &runtimeTemporaryTargetRouteState{SchemaVersion: runtimeTemporaryTargetStateSchema, Epoch: 1, ClockUnixMS: now.UnixMilli(), Records: []RuntimeTemporaryTargetRouteStoredRecord{}}
		}
		for i, record := range value.Records {
			if record.State == RuntimeTemporaryTargetActive && record.Record.Authority.Source.Profile.ID == payload.ProfileID && record.SourceObservation.Target == lease.Request.Observation.Target {
				if err := terminateRuntimeTemporaryTargetRecord(value, i, RuntimeTemporaryTargetRevoked, now.UnixMilli()); err != nil {
					return reject(err)
				}
			}
		}
		if runtimeTemporaryTargetActiveCount(value) >= runtimeTemporaryTargetActiveLimit {
			return reject(ErrRuntimeTemporaryTargetRouteCapacity)
		}
		revision, err := nextRuntimeTemporaryTargetEpoch(value)
		if err != nil {
			return reject(err)
		}
		id, err := freshRuntimeTemporaryTargetID("ttr1:")
		if err != nil {
			return reject(err)
		}
		record, err := routing.BuildTemporaryTargetRouteRecord(routing.TemporaryTargetRouteBuildInput{Context: resolved.Context, RecordID: id, Revision: revision,
			Rule: resolved.Rule, MatchScope: resolved.MatchScope, SelectedPath: *lease.Preview.SelectedPath, DurationSeconds: lease.Preview.DurationSeconds})
		if err != nil {
			return reject(err)
		}
		stored := RuntimeTemporaryTargetRouteStoredRecord{Record: record, Revision: revision, State: RuntimeTemporaryTargetActive, ChangedAtUnixMS: now.UnixMilli(), SourceObservation: lease.Request.Observation}
		value.Records = append(value.Records, stored)
		value.ClockUnixMS = now.UnixMilli()
		pruneRuntimeTemporaryTargetHistory(value)
		state.RuntimeTemporaryTargetRoutes = value
		return runtimeTemporaryTargetMutationResultBytes(state, store.version.Lineage, stored)
	case revokeRuntimeTemporaryTargetMutationPayload:
		// Revocation needs the exact retained record/slot, not a live owner or
		// current configuration. It is safe even while stopped or after an edit.
		if err := runtimeTemporaryTargetClockLocked(store, now.UnixMilli()); err != nil {
			return reject(err)
		}
		value := cloneRuntimeTemporaryTargetRoutes(state.RuntimeTemporaryTargetRoutes)
		if value == nil {
			return reject(ErrRuntimeTemporaryTargetRouteConflict)
		}
		for i, stored := range value.Records {
			if temporaryStoredRecordID(stored) != payload.RecordID || temporaryStoredProfileID(stored) != payload.ProfileID {
				continue
			}
			if stored.Revision != payload.ExpectedRecordRevision || temporaryStoredRecordDigest(stored) != payload.ExpectedRecordSHA256 ||
				runtimeTemporaryTargetSlotRevision(value, store.version.Lineage, payload.ProfileID, temporaryStoredTarget(stored)) != payload.ExpectedSlotRevision {
				return reject(ErrRuntimeTemporaryTargetRouteConflict)
			}
			if err := terminateRuntimeTemporaryTargetRecord(value, i, RuntimeTemporaryTargetRevoked, now.UnixMilli()); err != nil {
				return reject(err)
			}
			result := value.Records[i]
			pruneRuntimeTemporaryTargetHistory(value)
			state.RuntimeTemporaryTargetRoutes = value
			return runtimeTemporaryTargetMutationResultBytes(state, store.version.Lineage, result)
		}
		return reject(ErrRuntimeTemporaryTargetRouteConflict)
	}
	return nil, nil, false
}

func runtimeTemporaryTargetMutationResultBytes(state *stateFile, lineage string, stored RuntimeTemporaryTargetRouteStoredRecord) (json.RawMessage, *mutationRejection, bool) {
	if err := validateRuntimeTemporaryTargetRoutes(state); err != nil {
		return nil, &mutationRejection{code: "failed_precondition", message: err.Error()}, true
	}
	result := runtimeTemporaryTargetMutationReceipt{RecordID: temporaryStoredRecordID(stored), Revision: stored.Revision, RecordSHA256: temporaryStoredRecordDigest(stored),
		SlotRevision:    runtimeTemporaryTargetSlotRevision(state.RuntimeTemporaryTargetRoutes, lineage, temporaryStoredProfileID(stored), temporaryStoredTarget(stored)),
		ExpiresAtUnixMS: temporaryStoredExpiresAt(stored), Epoch: state.RuntimeTemporaryTargetRoutes.Epoch, State: stored.State}
	encoded, err := json.Marshal(result)
	if err != nil || len(encoded) > maxMutationResultBytes {
		return nil, &mutationRejection{code: "failed_precondition", message: "temporary route receipt exceeds journal capacity"}, true
	}
	return encoded, nil, true
}

func decodeRuntimeTemporaryTargetMutationReceipt(raw json.RawMessage) (runtimeTemporaryTargetMutationReceipt, error) {
	var result runtimeTemporaryTargetMutationReceipt
	if len(raw) == 0 || len(raw) > maxMutationResultBytes {
		return result, ErrRuntimeTemporaryTargetRouteCapacity
	}
	if err := decodeStrictJSON(raw, &result); err != nil {
		return result, err
	}
	if !validRuntimeTemporaryTargetID(result.RecordID, "ttr1:") || result.Revision == 0 || result.Epoch < result.Revision ||
		!validConfigurationRevision(result.RecordSHA256) || !validConfigurationRevision(result.SlotRevision) || result.ExpiresAtUnixMS <= 0 {
		return result, ErrRuntimeTemporaryTargetRouteConflict
	}
	switch result.State {
	case RuntimeTemporaryTargetActive, RuntimeTemporaryTargetRevoked, RuntimeTemporaryTargetExpired, RuntimeTemporaryTargetInvalidated:
	default:
		return result, ErrRuntimeTemporaryTargetRouteConflict
	}
	canonical, err := json.Marshal(result)
	if err != nil || !bytes.Equal(canonical, raw) {
		return result, errors.New("temporary route receipt is not canonical")
	}
	return result, nil
}

func runtimeTemporaryTargetMutationOutcome(record storedMutationRecord) *RuntimeTemporaryTargetRouteMutationResult {
	if record.State != MutationStateCommitted {
		return nil
	}
	_, typed, handled, err := canonicalRuntimeTemporaryTargetMutation(record.Operation, record.Payload)
	if err != nil || !handled {
		return nil
	}
	result, err := decodeRuntimeTemporaryTargetMutationReceipt(record.Result)
	if err != nil {
		return nil
	}
	profileID := ""
	switch payload := typed.(type) {
	case applyRuntimeTemporaryTargetMutationPayload:
		profileID = payload.ProfileID
		if result.State != RuntimeTemporaryTargetActive {
			return nil
		}
	case revokeRuntimeTemporaryTargetMutationPayload:
		profileID = payload.ProfileID
		if result.RecordID != payload.RecordID || result.RecordSHA256 != payload.ExpectedRecordSHA256 || result.Revision < payload.ExpectedRecordRevision || result.State == RuntimeTemporaryTargetActive {
			return nil
		}
	}
	return &RuntimeTemporaryTargetRouteMutationResult{ProfileID: profileID, RecordID: result.RecordID, RecordRevision: result.Revision, RecordSHA256: result.RecordSHA256,
		SlotRevision: result.SlotRevision, ExpiresAtUnixMS: result.ExpiresAtUnixMS, Epoch: result.Epoch, State: result.State, AppliesToNewConnections: true}
}
