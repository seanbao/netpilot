package appservice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/redaction"
)

// CoreMutationOperation is the stable Core-owned operation name used by the
// durable mutation journal. Transport request IDs deliberately do not appear in
// this API: one logical ID survives transport retries and process restarts.
//
// The journal is intentionally domain-neutral. Profile and runtime commands
// share one serialization point so two user mutations cannot race through
// separate recovery ledgers.
type CoreMutationOperation string

const (
	CoreMutationSaveProfile                       CoreMutationOperation = "save_profile"
	CoreMutationActivateProfile                   CoreMutationOperation = "activate_profile"
	CoreMutationRenameProfile                     CoreMutationOperation = "rename_profile"
	CoreMutationDeleteProfile                     CoreMutationOperation = "delete_profile"
	CoreMutationUpsertRuntimePolicy               CoreMutationOperation = "upsert_runtime_policy"
	CoreMutationUpsertRuleOverlay                 CoreMutationOperation = "upsert_rule_overlay"
	CoreMutationDeleteRuleOverlay                 CoreMutationOperation = "delete_rule_overlay"
	CoreMutationClearDecisionCache                CoreMutationOperation = "clear_decision_cache"
	CoreMutationRestoreDecisionCache              CoreMutationOperation = "restore_decision_cache"
	CoreMutationClearRuntimeDiagnostics           CoreMutationOperation = "clear_runtime_diagnostics"
	CoreMutationClearRuntimeTargetEvidence        CoreMutationOperation = "clear_runtime_target_evidence"
	CoreMutationSetRuntimeTargetTransferPaused    CoreMutationOperation = "set_runtime_target_transfer_paused"
	CoreMutationSetSelectorGroupSelection         CoreMutationOperation = "set_selector_group_selection"
	CoreMutationApplyRuntimePersistentRepair      CoreMutationOperation = "apply_runtime_persistent_repair"
	CoreMutationRevokeRuntimePersistentRepair     CoreMutationOperation = "revoke_runtime_persistent_repair"
	CoreMutationSetRuntimePersistentRepairEnabled CoreMutationOperation = "set_runtime_persistent_repair_enabled"
	CoreMutationApplyRuntimeTemporaryTargetRoute  CoreMutationOperation = "apply_runtime_temporary_target_route"
	CoreMutationRevokeRuntimeTemporaryTargetRoute CoreMutationOperation = "revoke_runtime_temporary_target_route"
	CoreMutationAdoptLegacyRoutingPolicyAuthority CoreMutationOperation = "adopt_legacy_routing_policy_authority"
	CoreMutationConfirmEnhancementGrant           CoreMutationOperation = "confirm_enhancement_grant"
	CoreMutationRevokeEnhancementGrant            CoreMutationOperation = "revoke_enhancement_grant"

	MutationStateReserved         = "reserved"
	MutationStateRunning          = "running"
	MutationStateCommitted        = "committed"
	MutationStateRejectedTerminal = "rejected_terminal"
	MutationStateUnknown          = "unknown"
	MutationStateOutcomeEvicted   = "outcome_evicted"
	MutationStateExpired          = "expired"
	MutationStateNotFound         = "not_found"

	mutationLogicalIDVersion        = "m1"
	mutationLogicalIDRandomHexBytes = 16
	mutationMaxRecoveryHorizon      = 30 * 24 * time.Hour
	mutationMaxCreatedFutureSkew    = 5 * time.Minute
	defaultMutationJournalEntries   = 4096
	defaultMutationJournalBytes     = 64 * 1024 * 1024
	maxMutationPayloadBytes         = 64 * 1024
	maxMutationResultBytes          = 512
	maxMutationListPageSize         = 256
	defaultMutationListPageSize     = 50
	mutationListSnapshotTTL         = 5 * time.Minute
)

type CoreMutationExecuteRequest struct {
	LogicalID          string                `json:"logical_id"`
	Operation          CoreMutationOperation `json:"operation"`
	PayloadFingerprint string                `json:"payload_fingerprint"`
	PayloadSHA256      string                `json:"payload_sha256"`
	CreatedUnixMS      int64                 `json:"created_unix_ms"`
	ExpiresUnixMS      int64                 `json:"expires_unix_ms"`
	Payload            json.RawMessage       `json:"payload"`
	// ProfileContentLease is a transport attachment. It is intentionally
	// excluded from fingerprinting and durable journal serialization.
	ProfileContentLease *model.ProfileContentLease `json:"-"`
	// migratedProfileSourceName is set only by ResumeCoreMutation after a
	// pre-v9 journal record has passed the explicit authority migration checks.
	// External callers cannot opt into this compatibility path.
	migratedProfileSourceName string
}

type CoreMutationQueryRequest struct {
	LogicalID string `json:"logical_id"`
}

type CoreMutationResumeRequest struct {
	LogicalID string `json:"logical_id"`
}

type CoreMutationListRequest struct {
	States    []string `json:"states,omitempty"`
	PageSize  int      `json:"page_size,omitempty"`
	PageToken string   `json:"page_token,omitempty"`
}

type CoreMutationOutcome struct {
	EnhancementGrant       *EnhancementGrantMutationResult             `json:"enhancement_grant,omitempty"`
	TargetTransferControl  *RuntimeTargetTransferControlMutationResult `json:"target_transfer_control,omitempty"`
	SelectorGroupSelection *SelectorGroupSelectionMutationResult       `json:"selector_group_selection,omitempty"`
	PersistentRepair       *RuntimePersistentRepairMutationResult      `json:"persistent_repair,omitempty"`
	TemporaryTargetRoute   *RuntimeTemporaryTargetRouteMutationResult  `json:"temporary_target_route,omitempty"`
	TargetClear            *RuntimeTargetClearMutationResult           `json:"target_clear,omitempty"`
	LogicalID              string                                      `json:"logical_id"`
	Operation              CoreMutationOperation                       `json:"operation,omitempty"`
	Fingerprint            string                                      `json:"fingerprint,omitempty"`
	PayloadSHA256          string                                      `json:"payload_sha256,omitempty"`
	State                  string                                      `json:"state"`
	CreatedUnixMS          int64                                       `json:"created_unix_ms,omitempty"`
	ExpiresUnixMS          int64                                       `json:"expires_unix_ms,omitempty"`
	DedupeUntilUnixMS      int64                                       `json:"dedupe_until_unix_ms,omitempty"`
	CompletedUnixMS        int64                                       `json:"completed_unix_ms,omitempty"`
	StateVersion           model.StateVersion                          `json:"state_version"`
	Terminal               bool                                        `json:"terminal"`
	Replayed               bool                                        `json:"replayed,omitempty"`
	DurabilityUncertain    bool                                        `json:"durability_uncertain,omitempty"`
	ErrorCode              string                                      `json:"error_code,omitempty"`
	Error                  string                                      `json:"error,omitempty"`
	Result                 json.RawMessage                             `json:"result,omitempty"`
}

type CoreMutationListItem struct {
	LogicalID       string                `json:"logical_id"`
	Operation       CoreMutationOperation `json:"operation"`
	Fingerprint     string                `json:"fingerprint"`
	PayloadSHA256   string                `json:"payload_sha256"`
	CreatedUnixMS   int64                 `json:"created_unix_ms"`
	ExpiresUnixMS   int64                 `json:"expires_unix_ms"`
	State           string                `json:"state"`
	StateVersion    model.StateVersion    `json:"state_version"`
	CompletedUnixMS int64                 `json:"completed_unix_ms,omitempty"`
	Terminal        bool                  `json:"terminal"`
}

type CoreMutationList struct {
	Mutations         []CoreMutationListItem `json:"mutations"`
	NextPageToken     string                 `json:"next_page_token,omitempty"`
	DedupeFloorUnixMS int64                  `json:"dedupe_floor_unix_ms,omitempty"`
	SnapshotVersion   model.StateVersion     `json:"snapshot_version"`
	SnapshotUnixMS    int64                  `json:"snapshot_unix_ms"`
}

type storedMutationRecord struct {
	Operation          CoreMutationOperation `json:"operation"`
	Fingerprint        string                `json:"fingerprint"`
	PayloadSHA256      string                `json:"payload_sha256"`
	Payload            json.RawMessage       `json:"payload"`
	State              string                `json:"state"`
	CreatedUnixMS      int64                 `json:"created_unix_ms"`
	ExpiresUnixMS      int64                 `json:"expires_unix_ms"`
	DedupeUntilUnixMS  int64                 `json:"dedupe_until_unix_ms"`
	ReservationVersion model.StateVersion    `json:"reservation_version"`
	TerminalVersion    model.StateVersion    `json:"terminal_version,omitempty"`
	CompletedUnixMS    int64                 `json:"completed_unix_ms,omitempty"`
	ErrorCode          string                `json:"error_code,omitempty"`
	Error              string                `json:"error,omitempty"`
	Result             json.RawMessage       `json:"result,omitempty"`
	ResultSHA256       string                `json:"result_sha256,omitempty"`
	// MigratedProfileSourceName preserves the immutable payload fingerprint of
	// a pre-v9 OP104/OP107 record while supplying its repaired authority value
	// to the private resume path.
	MigratedProfileSourceName string `json:"migrated_profile_source_name,omitempty"`
}

type coreMutationResult struct {
	ObservationOnly               bool    `json:"observation_only,omitempty"`
	ObservationSourceSHA256       string  `json:"observation_source_sha256,omitempty"`
	ProfileID                     string  `json:"profile_id"`
	SelectorControlRevision       *uint64 `json:"selector_control_revision,omitempty"`
	TargetClearEpoch              *uint64 `json:"target_clear_epoch,omitempty"`
	TargetTransferControlRevision *uint64 `json:"target_transfer_control_revision,omitempty"`
}

type validatedCoreMutation struct {
	request      CoreMutationExecuteRequest
	fingerprint  string
	canonical    json.RawMessage
	typedPayload any
}

type mutationRejection struct {
	code    string
	message string
}

type mutationAPIError struct {
	code      string
	field     string
	retryable bool
	cause     error
}

type MutationErrorInfo struct {
	Code      string
	Field     string
	Retryable bool
}

func ClassifyMutationError(err error) (MutationErrorInfo, bool) {
	var classified *mutationAPIError
	if !errors.As(err, &classified) {
		return MutationErrorInfo{}, false
	}
	return MutationErrorInfo{
		Code:      classified.code,
		Field:     classified.field,
		Retryable: classified.retryable,
	}, true
}

func (e *mutationAPIError) Error() string {
	return e.cause.Error()
}

func (e *mutationAPIError) Unwrap() error {
	return e.cause
}

func newMutationAPIError(code, field string, retryable bool, cause error) error {
	if cause == nil {
		cause = errors.New(code)
	}
	return &mutationAPIError{
		code:      code,
		field:     field,
		retryable: retryable,
		cause:     cause,
	}
}

type mutationPageCursor struct {
	CreatedUnixMS     int64              `json:"created_unix_ms"`
	LogicalID         string             `json:"logical_id"`
	StateFilter       string             `json:"state_filter"`
	SnapshotVersion   model.StateVersion `json:"snapshot_version"`
	SnapshotUnixMS    int64              `json:"snapshot_unix_ms"`
	DedupeFloorUnixMS int64              `json:"dedupe_floor_unix_ms"`
}

// ExecuteCoreMutation persists a reservation before touching business
// state. The terminal journal transition and the Core mutation are then
// installed by one mutateAndSaveLocked transaction. A crash can therefore
// leave only a recoverable reservation or a complete terminal outcome, never
// an unprotected committed Core mutation.
func (s *Service) ExecuteCoreMutation(
	ctx context.Context,
	req CoreMutationExecuteRequest,
) (*CoreMutationOutcome, error) {
	return s.executeCoreMutationWithClock(ctx, req, time.Now)
}

func (s *Service) executeCoreMutationAt(
	ctx context.Context,
	req CoreMutationExecuteRequest,
	now time.Time,
) (*CoreMutationOutcome, error) {
	return s.executeCoreMutationWithClock(ctx, req, func() time.Time { return now })
}

func (s *Service) executeCoreMutationWithClock(
	ctx context.Context,
	req CoreMutationExecuteRequest,
	clock func() time.Time,
) (*CoreMutationOutcome, error) {
	validated, err := validateCoreMutationRequest(req, clock())
	if err != nil {
		return nil, newMutationAPIError("invalid_argument", "request", false, err)
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	// Terminal anchor retention/pruning below owns the executable publication;
	// reservation/replay and raw persistence success cannot mint a new grant.
	defer publishRuntimeEnhancementAuthorityLocked(store)
	defer finishRuntimeEnhancementTargetCacheMutationLocked(store)

	if err := store.ensureWritableLocked(); err != nil {
		return nil, newMutationAPIError("failed_precondition", "mutation_journal", false, err)
	}
	if err := repairMutationJournalDurabilityLocked(store); err != nil {
		return nil, err
	}
	now := clock()
	nowMS := now.UnixMilli()
	candidate := cloneStateFile(store.state)
	cleaned, cleanedMutationPins := cleanupMutationJournal(&candidate, nowMS)
	record, exists := candidate.MutationJournal[req.LogicalID]
	if exists {
		if err := ensureMatchingMutation(record, validated); err != nil {
			return nil, err
		}
		deferProfileCatalogCleanup :=
			(record.State == MutationStateReserved ||
				record.State == MutationStateRunning) &&
				(req.Operation == CoreMutationRenameProfile ||
					req.Operation == CoreMutationDeleteProfile)
		if cleaned && !deferProfileCatalogCleanup {
			if err := saveMutationJournalCandidateLocked(store, candidate); err != nil {
				return nil, newMutationAPIError("persistence_failed", "mutation_journal", true, err)
			}
			if err := releaseCleanedMutationPinsLocked(store, cleanedMutationPins); err != nil {
				return nil, err
			}
			record = store.state.MutationJournal[req.LogicalID]
		}
		if nowMS >= record.ExpiresUnixMS {
			if record.State == MutationStateReserved || record.State == MutationStateRunning {
				return s.completeRejectedMutationLocked(
					store,
					req.LogicalID,
					now,
					"expired",
					"mutation recovery handle expired before business execution",
				)
			}
			if err := releaseMutationProfileContentPinLocked(store, req.LogicalID, record); err != nil {
				return nil, err
			}
			outcome := mutationOutcome(req.LogicalID, record, store.versionLocked(), nowMS, false)
			return &outcome, nil
		}
		switch record.State {
		case MutationStateCommitted, MutationStateRejectedTerminal, MutationStateOutcomeEvicted:
			if err := releaseMutationProfileContentPinLocked(store, req.LogicalID, record); err != nil {
				return nil, err
			}
			outcome := mutationOutcome(req.LogicalID, record, store.versionLocked(), nowMS, true)
			return &outcome, nil
		case MutationStateUnknown:
			outcome := mutationOutcome(req.LogicalID, record, store.versionLocked(), nowMS, false)
			return &outcome, nil
		case MutationStateReserved, MutationStateRunning:
			// Core mutations have no external side effects and their business
			// state is committed atomically with the terminal record. A persisted
			// reservation/running record is therefore safe to resume.
		default:
			return nil, fmt.Errorf("mutation journal: unsupported state %q", record.State)
		}
	} else {
		if req.CreatedUnixMS <= candidate.MutationDedupeFloorUnixMS || nowMS >= req.ExpiresUnixMS {
			if cleaned {
				if err := saveMutationJournalCandidateLocked(store, candidate); err != nil {
					return nil, newMutationAPIError("persistence_failed", "mutation_journal", true, err)
				}
				if err := releaseCleanedMutationPinsLocked(store, cleanedMutationPins); err != nil {
					return nil, err
				}
			}
			outcome := newExpiredMutationOutcome(validated, store.versionLocked(), nowMS)
			return &outcome, nil
		}
		reservation := storedMutationRecord{
			Operation:         req.Operation,
			Fingerprint:       validated.fingerprint,
			PayloadSHA256:     req.PayloadSHA256,
			Payload:           validated.canonical,
			State:             MutationStateReserved,
			CreatedUnixMS:     req.CreatedUnixMS,
			ExpiresUnixMS:     req.ExpiresUnixMS,
			DedupeUntilUnixMS: dedupeUntil(req.CreatedUnixMS),
		}
		reservationVersion, err := store.nextVersionLocked()
		if err != nil {
			return nil, newMutationAPIError("failed_precondition", "state_version", false, err)
		}
		record = reservation
		record.Payload = append(json.RawMessage(nil), validated.canonical...)
		record.ReservationVersion = reservationVersion
		candidate.MutationJournal[req.LogicalID] = record
		if err := ensureMutationJournalAdmissionWithinLimits(store, candidate); err != nil {
			return nil, newMutationAPIError("capacity_exhausted", "mutation_journal", true, err)
		}
		if err := ensureMutationProfileContentPinLocked(store, validated, now); err != nil {
			return nil, err
		}
		if err := saveMutationJournalCandidateLocked(store, candidate); err != nil {
			if !snapshotWasReplaced(err) {
				_ = store.profileContentStaging.releasePin(req.LogicalID)
				return nil, newMutationAPIError("persistence_failed", "mutation_journal", true, err)
			}
			installed := store.state.MutationJournal[req.LogicalID]
			outcome := mutationOutcome(req.LogicalID, installed, store.versionLocked(), nowMS, false)
			outcome.DurabilityUncertain = true
			return &outcome, nil
		}
		if err := releaseCleanedMutationPinsLocked(store, cleanedMutationPins); err != nil {
			return nil, err
		}
		record = store.state.MutationJournal[req.LogicalID]
	}
	if err := ensureMutationProfileContentPinLocked(store, validated, now); err != nil {
		return nil, err
	}
	mutationClockSample := sampleRuntimeEnhancementControlClockLocked(store, clock)
	now = mutationClockSample.at
	nowMS = now.UnixMilli()
	if nowMS >= record.ExpiresUnixMS {
		return s.completeRejectedMutationLocked(
			store,
			req.LogicalID,
			now,
			"expired",
			"mutation recovery handle expired before business execution",
		)
	}

	if err := ctx.Err(); err != nil {
		outcome := mutationOutcome(req.LogicalID, record, store.versionLocked(), nowMS, false)
		outcome.ErrorCode = "context_cancelled"
		outcome.Error = redaction.String(err.Error())
		return &outcome, nil
	}

	terminalCandidate := cloneStateFile(store.state)
	nextVersion, err := store.nextVersionLocked()
	if err != nil {
		return nil, newMutationAPIError("failed_precondition", "state_version", false, err)
	}
	result, rejection := s.applyCoreMutation(
		ctx,
		&terminalCandidate,
		validated,
		now,
		store.versionLocked(),
		record.ReservationVersion,
		mutationClockSample,
	)
	completedClockFloor := runtimeEnhancementAuthorityClockFloorLocked(store)
	// Keep the incarnation captured before business/native validation. A
	// rollback during that validation cannot give the old review a new token.
	completedClockEpoch := mutationClockSample.epoch
	completedAt := clock()
	completedMS := completedAt.UnixMilli()
	if rejection == nil && req.Operation == CoreMutationConfirmEnhancementGrant {
		payload := validated.typedPayload.(confirmEnhancementGrantMutationPayload)
		lease, exists := store.enhancementGrantPreviews[payload.ReviewID]
		if !exists {
			rejection = &mutationRejection{code: "conflict", message: ErrEnhancementGrantState.Error()}
		} else if err := validateEnhancementGrantReviewLeasePhaseLocked(ctx, store, lease, completedAt, "terminal_commit"); err != nil {
			rejection = &mutationRejection{code: "conflict", message: err.Error()}
		}
		completedClockFloor = runtimeEnhancementAuthorityClockFloorLocked(store)
		completedAt = clock()
		completedMS = completedAt.UnixMilli()
		if !exists || completedAt.Before(lease.Created) || !completedAt.Before(lease.Deadline) ||
			completedMS < nowMS || completedMS >= lease.Review.ValidUntilUnixMS || ctx.Err() != nil {
			delete(store.enhancementGrantPreviews, payload.ReviewID)
			rejection = &mutationRejection{code: "conflict", message: ErrEnhancementGrantState.Error()}
		}
	}
	if rejection == nil && req.Operation == CoreMutationApplyRuntimeTemporaryTargetRoute {
		payload := validated.typedPayload.(applyRuntimeTemporaryTargetMutationPayload)
		lease, exists := store.runtimeTemporaryTargetPreviews[payload.PreviewID]
		if !exists || completedMS < nowMS || completedMS >= lease.Preview.ValidUntilUnixMS {
			rejection = &mutationRejection{code: "conflict", message: ErrRuntimeTemporaryTargetRoutePreview.Error()}
		} else if err := validateRuntimeTemporaryTargetFinalLeaseLocked(ctx, store, lease, completedAt, runtimeEnhancementControlClockSample{at: completedAt, floor: completedClockFloor, epoch: completedClockEpoch}); err != nil {
			rejection = &mutationRejection{code: "conflict", message: err.Error()}
		}
		// The actual native recheck may cross the original review deadline.
		// Reread time without renewing a preview, slot or directive.
		completedClockFloor = runtimeEnhancementAuthorityClockFloorLocked(store)
		completedAt = clock()
		completedMS = completedAt.UnixMilli()
		if !exists || completedMS < nowMS || completedMS >= lease.Preview.ValidUntilUnixMS || ctx.Err() != nil {
			rejection = &mutationRejection{code: "conflict", message: ErrRuntimeTemporaryTargetRoutePreview.Error()}
		}
	}
	if rejection == nil && req.Operation == CoreMutationApplyRuntimePersistentRepair {
		payload := validated.typedPayload.(applyRuntimePersistentRepairPayload)
		lease, exists := store.runtimePersistentRepairPreviews[payload.PreviewID]
		if !exists || completedMS < nowMS || completedMS >= lease.Preview.ValidUntilUnixMS {
			rejection = &mutationRejection{code: "conflict", message: ErrRuntimePersistentRepairPreview.Error()}
		}
	}
	if completedMS >= record.ExpiresUnixMS {
		return s.completeRejectedMutationLocked(
			store,
			req.LogicalID,
			completedAt,
			"expired",
			"mutation recovery handle expired before terminal commit",
		)
	}
	if rejection != nil {
		// A rejected outcome must never install partial business changes. This
		// also protects against a future result encoder failure after an in-memory
		// candidate was changed.
		terminalCandidate = cloneStateFile(store.state)
	}
	record = terminalCandidate.MutationJournal[req.LogicalID]
	record.CompletedUnixMS = completedMS
	record.TerminalVersion = nextVersion
	if rejection != nil {
		record.State = MutationStateRejectedTerminal
		record.ErrorCode = rejection.code
		record.Error = redaction.String(rejection.message)
		record.Result = nil
		record.ResultSHA256 = ""
	} else {
		if len(result) == 0 || len(result) > maxMutationResultBytes {
			return s.completeRejectedMutationLocked(
				store,
				req.LogicalID,
				completedAt,
				"result_too_large",
				"mutation result exceeds the durable journal entry limit",
			)
		}
		record.State = MutationStateCommitted
		record.Result = append(json.RawMessage(nil), result...)
		record.ResultSHA256 = sha256Hex(result)
		record.ErrorCode = ""
		record.Error = ""
	}
	terminalCandidate.MutationJournal[req.LogicalID] = record
	if err := ensureMutationJournalWithinLimits(store, terminalCandidate); err != nil {
		return s.completeRejectedMutationLocked(
			store,
			req.LogicalID,
			completedAt,
			"journal_capacity",
			err.Error(),
		)
	}
	if err := saveMutationJournalCandidateLocked(store, terminalCandidate); err != nil {
		if errors.Is(err, errProfileBackupTransferLimit) {
			// This is a deterministic configuration admission failure, not a
			// storage failure. The rejected receipt must outlive query/replay;
			// the rolled-back business state and old history stay installed.
			return s.completeRejectedMutationLocked(store, req.LogicalID, completedAt, "invalid_payload", err.Error())
		}
		if !snapshotWasReplaced(err) {
			outcome := mutationOutcome(req.LogicalID, store.state.MutationJournal[req.LogicalID], store.versionLocked(), completedMS, false)
			outcome.ErrorCode = "persistence_failed"
			outcome.Error = redaction.String(err.Error())
			return &outcome, nil
		}
		if rejection == nil {
			clearProcessLocalRuntimeForMutationLocked(store, validated)
		}
		installed := store.state.MutationJournal[req.LogicalID]
		outcome := mutationOutcome(req.LogicalID, installed, store.versionLocked(), completedMS, false)
		outcome.DurabilityUncertain = true
		return &outcome, nil
	}
	if rejection == nil {
		// Retain provenance only after the complete business+journal commit
		// succeeded. Replay and uncertain installation never acquire it.
		retainCommittedEnhancementGrantLocked(store, validated, completedAt, completedClockFloor, completedClockEpoch)
		clearProcessLocalRuntimeForMutationLocked(store, validated)
	}
	installed := store.state.MutationJournal[req.LogicalID]
	if err := releaseMutationProfileContentPinLocked(store, req.LogicalID, installed); err != nil {
		return nil, err
	}
	outcome := mutationOutcome(req.LogicalID, installed, store.versionLocked(), completedMS, false)
	return &outcome, nil
}

func clearProcessLocalRuntimeForMutationLocked(
	store *stateStore,
	validated validatedCoreMutation,
) {
	pruneCommittedEnhancementGrantsLocked(store)
	var profileID string
	switch validated.request.Operation {
	case CoreMutationConfirmEnhancementGrant:
		if payload, ok := validated.typedPayload.(confirmEnhancementGrantMutationPayload); ok {
			delete(store.enhancementGrantPreviews, payload.ReviewID)
		}
	case CoreMutationApplyRuntimePersistentRepair:
		if payload, ok := validated.typedPayload.(applyRuntimePersistentRepairPayload); ok {
			delete(store.runtimePersistentRepairPreviews, payload.PreviewID)
		}
	case CoreMutationApplyRuntimeTemporaryTargetRoute:
		if payload, ok := validated.typedPayload.(applyRuntimeTemporaryTargetMutationPayload); ok {
			delete(store.runtimeTemporaryTargetPreviews, payload.PreviewID)
		}
	case CoreMutationSaveProfile:
		if payload, ok := validated.typedPayload.(model.SaveProfileMutationRequest); ok &&
			payload.ProfileID != nil {
			profileID = strings.TrimSpace(*payload.ProfileID)
		}
	case CoreMutationApplyProfileUpdate:
		if payload, ok := validated.typedPayload.(model.ApplyProfileUpdateRequest); ok {
			profileID = profileIDOrEmpty(payload.Command.ProfileID)
		}
	case CoreMutationClearRuntimeDiagnostics:
		if payload, ok := validated.typedPayload.(clearRuntimeDiagnosticsMutationPayload); ok {
			profileID = payload.ProfileID
		}
	case CoreMutationDeleteProfile:
		if payload, ok := validated.typedPayload.(model.DeleteProfileRequest); ok {
			profileID = strings.TrimSpace(payload.ProfileID)
		}
	}
	if profileID != "" {
		delete(store.liveObservations, profileID)
	}
}

func ensureMutationProfileContentPinLocked(
	store *stateStore,
	validated validatedCoreMutation,
	now time.Time,
) error {
	if validated.request.Operation != CoreMutationSaveProfile && validated.request.Operation != CoreMutationApplyProfileUpdate {
		return nil
	}
	descriptor, unstaged := mutationProfileContentDescriptor(validated.typedPayload)
	if descriptor == nil {
		if validated.request.ProfileContentLease != nil {
			return newMutationAPIError("invalid_argument", "profile_content_lease", false, errors.New("stored revision restore forbids a staged content attachment"))
		}
		return nil
	}
	err := store.profileContentStaging.pinMutation(
		validated.request.LogicalID,
		*descriptor,
		validated.request.ProfileContentLease,
		unstaged,
		now,
	)
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, ErrProfileContentStageInvalid):
		return newMutationAPIError("invalid_argument", "profile_content_lease", false, err)
	case errors.Is(err, ErrProfileContentStageConflict):
		return newMutationAPIError("conflict", "profile_content_lease", false, err)
	case errors.Is(err, ErrProfileContentStageNotFound),
		errors.Is(err, ErrProfileContentStageExpired):
		return newMutationAPIError("failed_precondition", "profile_content_lease", false, err)
	case errors.Is(err, ErrProfileContentStageCapacity):
		return newMutationAPIError("capacity_exhausted", "mutation_profile_content", true, err)
	case errors.Is(err, ErrProfileContentStagePersistence):
		return newMutationAPIError("persistence_failed", "profile_content_lease", true, err)
	default:
		return err
	}
}

func releaseMutationProfileContentPinLocked(
	store *stateStore,
	logicalID string,
	record storedMutationRecord,
) error {
	if record.Operation != CoreMutationSaveProfile && record.Operation != CoreMutationApplyProfileUpdate {
		return nil
	}
	if err := store.profileContentStaging.releasePin(logicalID); err != nil {
		return newMutationAPIError("persistence_failed", "mutation_profile_content", true, err)
	}
	return nil
}

func releaseCleanedMutationPinsLocked(store *stateStore, logicalIDs []string) error {
	for _, logicalID := range logicalIDs {
		if err := store.profileContentStaging.releasePin(logicalID); err != nil {
			return newMutationAPIError("persistence_failed", "mutation_profile_content", true, err)
		}
	}
	return nil
}

func (s *Service) completeRejectedMutationLocked(
	store *stateStore,
	logicalID string,
	completedAt time.Time,
	code string,
	message string,
) (*CoreMutationOutcome, error) {
	nextVersion, err := store.nextVersionLocked()
	if err != nil {
		return nil, newMutationAPIError("failed_precondition", "state_version", false, err)
	}
	candidate := cloneStateFile(store.state)
	record, ok := candidate.MutationJournal[logicalID]
	if !ok {
		return nil, newMutationAPIError(
			"internal",
			"mutation_journal",
			false,
			fmt.Errorf("mutation journal: reservation %q disappeared", logicalID),
		)
	}
	record.State = MutationStateRejectedTerminal
	record.TerminalVersion = nextVersion
	record.CompletedUnixMS = completedAt.UnixMilli()
	record.ErrorCode = code
	record.Error = redaction.String(message)
	record.Result = nil
	record.ResultSHA256 = ""
	candidate.MutationJournal[logicalID] = record
	if err := ensureMutationJournalWithinLimits(store, candidate); err != nil {
		return nil, newMutationAPIError("capacity_exhausted", "mutation_journal", true, err)
	}
	err = saveMutationJournalCandidateLocked(store, candidate)
	if err != nil && !snapshotWasReplaced(err) {
		return nil, newMutationAPIError("persistence_failed", "mutation_journal", true, err)
	}
	installed := store.state.MutationJournal[logicalID]
	if err == nil {
		if err := releaseMutationProfileContentPinLocked(store, logicalID, installed); err != nil {
			return nil, err
		}
	}
	outcome := mutationOutcome(logicalID, installed, store.versionLocked(), completedAt.UnixMilli(), false)
	outcome.DurabilityUncertain = snapshotWasReplaced(err)
	return &outcome, nil
}

func (s *Service) QueryCoreMutation(
	ctx context.Context,
	req CoreMutationQueryRequest,
) (*CoreMutationOutcome, error) {
	return s.queryCoreMutationAt(ctx, req, time.Now())
}

// ResumeCoreMutation is the recovery path for a caller that retained only a
// logical ID (for example after the Dart process was recreated). The exact
// canonical payload remains inside the private Core snapshot and is never
// returned by query/list APIs.
func (s *Service) ResumeCoreMutation(
	ctx context.Context,
	req CoreMutationResumeRequest,
) (*CoreMutationOutcome, error) {
	return s.resumeCoreMutationWithClock(ctx, req, time.Now)
}

func (s *Service) resumeCoreMutationAt(
	ctx context.Context,
	req CoreMutationResumeRequest,
	now time.Time,
) (*CoreMutationOutcome, error) {
	return s.resumeCoreMutationWithClock(ctx, req, func() time.Time { return now })
}

func (s *Service) resumeCoreMutationWithClock(
	ctx context.Context,
	req CoreMutationResumeRequest,
	clock func() time.Time,
) (*CoreMutationOutcome, error) {
	if _, _, err := parseMutationLogicalID(req.LogicalID); err != nil {
		return nil, newMutationAPIError("invalid_argument", "logical_id", false, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, newMutationAPIError("cancelled", "request", true, err)
	}
	store := s.stateStore()
	store.mu.Lock()
	record, exists := store.state.MutationJournal[req.LogicalID]
	record = cloneStoredMutationRecord(record)
	store.mu.Unlock()
	if !exists {
		return s.queryCoreMutationAt(ctx, CoreMutationQueryRequest{LogicalID: req.LogicalID}, clock())
	}
	return s.executeCoreMutationWithClock(ctx, CoreMutationExecuteRequest{
		LogicalID:                 req.LogicalID,
		Operation:                 record.Operation,
		PayloadFingerprint:        record.Fingerprint,
		PayloadSHA256:             record.PayloadSHA256,
		CreatedUnixMS:             record.CreatedUnixMS,
		ExpiresUnixMS:             record.ExpiresUnixMS,
		Payload:                   append(json.RawMessage(nil), record.Payload...),
		migratedProfileSourceName: record.MigratedProfileSourceName,
	}, clock)
}

func (s *Service) queryCoreMutationAt(
	ctx context.Context,
	req CoreMutationQueryRequest,
	now time.Time,
) (*CoreMutationOutcome, error) {
	created, expires, err := parseMutationLogicalID(req.LogicalID)
	if err != nil {
		return nil, newMutationAPIError("invalid_argument", "logical_id", false, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, newMutationAPIError("cancelled", "request", true, err)
	}
	nowMS := now.UnixMilli()
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := repairMutationJournalDurabilityLocked(store); err != nil {
		return nil, err
	}
	candidate := cloneStateFile(store.state)
	if !hasPendingProfileCatalogMutationOwner(store.state) {
		if cleaned, pins := cleanupMutationJournal(&candidate, nowMS); cleaned {
			if err := saveMutationJournalCandidateLocked(store, candidate); err != nil {
				return nil, newMutationAPIError("persistence_failed", "mutation_journal", true, err)
			}
			if err := releaseCleanedMutationPinsLocked(store, pins); err != nil {
				return nil, err
			}
		}
	}
	if record, ok := store.state.MutationJournal[req.LogicalID]; ok {
		outcome := mutationOutcome(req.LogicalID, record, store.versionLocked(), nowMS, false)
		return &outcome, nil
	}
	state := MutationStateNotFound
	terminal := false
	stateVersion := model.StateVersion{}
	completedUnixMS := int64(0)
	if created <= store.state.MutationDedupeFloorUnixMS || nowMS >= expires {
		state = MutationStateExpired
		terminal = true
		stateVersion = store.versionLocked()
		completedUnixMS = nowMS
	}
	return &CoreMutationOutcome{
		LogicalID:         req.LogicalID,
		State:             state,
		CreatedUnixMS:     created,
		ExpiresUnixMS:     expires,
		DedupeUntilUnixMS: dedupeUntil(created),
		CompletedUnixMS:   completedUnixMS,
		StateVersion:      stateVersion,
		Terminal:          terminal,
	}, nil
}

func (s *Service) ListCoreMutations(
	ctx context.Context,
	req CoreMutationListRequest,
) (*CoreMutationList, error) {
	return s.listCoreMutationsAt(ctx, req, time.Now())
}

func (s *Service) listCoreMutationsAt(
	ctx context.Context,
	req CoreMutationListRequest,
	now time.Time,
) (*CoreMutationList, error) {
	if err := ctx.Err(); err != nil {
		return nil, newMutationAPIError("cancelled", "request", true, err)
	}
	pageSize := req.PageSize
	if pageSize == 0 {
		pageSize = defaultMutationListPageSize
	}
	if pageSize < 1 || pageSize > maxMutationListPageSize {
		return nil, newMutationAPIError(
			"invalid_argument",
			"page_size",
			false,
			fmt.Errorf("mutation list: page_size must be between 1 and %d", maxMutationListPageSize),
		)
	}
	filter := make(map[string]struct{}, len(req.States))
	for _, state := range req.States {
		if !validMutationListState(state) {
			return nil, newMutationAPIError(
				"invalid_argument",
				"states",
				false,
				fmt.Errorf("mutation list: unsupported state %q", state),
			)
		}
		filter[state] = struct{}{}
	}
	filterStates := make([]string, 0, len(filter))
	for state := range filter {
		filterStates = append(filterStates, state)
	}
	sort.Strings(filterStates)
	filterKey := strings.Join(filterStates, ",")
	cursor, err := decodeMutationPageToken(req.PageToken)
	if err != nil {
		return nil, newMutationAPIError("invalid_argument", "page_token", false, err)
	}
	nowMS := now.UnixMilli()
	snapshotUnixMS := nowMS
	if cursor != nil {
		if cursor.SnapshotUnixMS > now.Add(mutationMaxCreatedFutureSkew).UnixMilli() {
			return nil, newMutationAPIError(
				"invalid_argument",
				"page_token",
				false,
				errors.New("mutation list: page_token snapshot is in the future"),
			)
		}
		if nowMS-cursor.SnapshotUnixMS > mutationListSnapshotTTL.Milliseconds() {
			return nil, newMutationAPIError(
				"stale_page_token",
				"page_token",
				true,
				errors.New("mutation list: page_token snapshot expired"),
			)
		}
		snapshotUnixMS = cursor.SnapshotUnixMS
	}
	store := s.stateStore()
	store.mu.Lock()
	if err := repairMutationJournalDurabilityLocked(store); err != nil {
		store.mu.Unlock()
		return nil, err
	}
	candidate := cloneStateFile(store.state)
	if !hasPendingProfileCatalogMutationOwner(store.state) {
		if cleaned, pins := cleanupMutationJournal(&candidate, nowMS); cleaned {
			if err := saveMutationJournalCandidateLocked(store, candidate); err != nil {
				store.mu.Unlock()
				return nil, newMutationAPIError("persistence_failed", "mutation_journal", true, err)
			}
			if err := releaseCleanedMutationPinsLocked(store, pins); err != nil {
				store.mu.Unlock()
				return nil, err
			}
		}
	}
	snapshotVersion := store.versionLocked()
	items := make([]CoreMutationListItem, 0, len(store.state.MutationJournal))
	for logicalID, record := range store.state.MutationJournal {
		item := mutationListItem(logicalID, record, snapshotVersion, snapshotUnixMS)
		if len(filter) != 0 {
			if _, ok := filter[item.State]; !ok {
				continue
			}
		}
		items = append(items, item)
	}
	floor := store.state.MutationDedupeFloorUnixMS
	store.mu.Unlock()
	if cursor != nil && (cursor.StateFilter != filterKey ||
		cursor.SnapshotVersion != snapshotVersion ||
		cursor.DedupeFloorUnixMS != floor ||
		cursor.SnapshotUnixMS != snapshotUnixMS) {
		return nil, newMutationAPIError(
			"stale_page_token",
			"page_token",
			true,
			errors.New("mutation list: page_token is stale or belongs to a different filter"),
		)
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedUnixMS != items[j].CreatedUnixMS {
			return items[i].CreatedUnixMS > items[j].CreatedUnixMS
		}
		return items[i].LogicalID < items[j].LogicalID
	})
	start := 0
	if cursor != nil {
		start = sort.Search(len(items), func(index int) bool {
			item := items[index]
			return item.CreatedUnixMS < cursor.CreatedUnixMS ||
				item.CreatedUnixMS == cursor.CreatedUnixMS && item.LogicalID > cursor.LogicalID
		})
	}
	end := start + pageSize
	if end > len(items) {
		end = len(items)
	}
	page := append([]CoreMutationListItem{}, items[start:end]...)
	next := ""
	if end < len(items) && len(page) != 0 {
		next, err = encodeMutationPageToken(
			page[len(page)-1],
			filterKey,
			snapshotVersion,
			snapshotUnixMS,
			floor,
		)
		if err != nil {
			return nil, err
		}
	}
	return &CoreMutationList{
		Mutations:         page,
		NextPageToken:     next,
		DedupeFloorUnixMS: floor,
		SnapshotVersion:   snapshotVersion,
		SnapshotUnixMS:    snapshotUnixMS,
	}, nil
}

func (s *Service) applyCoreMutation(
	ctx context.Context,
	state *stateFile,
	validated validatedCoreMutation,
	now time.Time,
	currentVersion model.StateVersion,
	reservationVersion model.StateVersion,
	samples ...runtimeEnhancementControlClockSample,
) (json.RawMessage, *mutationRejection) {
	switch payload := validated.typedPayload.(type) {
	case model.SaveProfileMutationRequest:
		content, err := s.stateStore().profileContentStaging.readPinned(
			validated.request.LogicalID,
			payload.ContentDescriptor,
		)
		if err != nil {
			return nil, &mutationRejection{code: "failed_precondition", message: err.Error()}
		}
		saveRequest := model.ImportProfileRequest{
			ProfileID:                    payload.ProfileID,
			SourceName:                   payload.SourceName,
			Content:                      string(content),
			ExpectedProfileContentSHA256: payload.ExpectedProfileContentSHA256,
		}
		profile, cfg, err := parseValidatedProfileRequest(ctx, saveRequest)
		if err != nil {
			return nil, &mutationRejection{code: "invalid_payload", message: err.Error()}
		}
		profile, err = s.applyImportedProfileSave(state, saveRequest, profile, cfg, now)
		if err != nil {
			switch {
			case errors.Is(err, ErrProfileNotFound):
				return nil, &mutationRejection{code: "not_found", message: err.Error()}
			case errors.Is(err, ErrProfileContentHashMismatch):
				return nil, &mutationRejection{code: "conflict", message: err.Error()}
			case errors.Is(err, errProfileCapacity):
				return nil, &mutationRejection{code: "failed_precondition", message: err.Error()}
			case errors.Is(err, errProfileIDGeneration):
				return nil, &mutationRejection{code: "unavailable", message: err.Error()}
			default:
				return nil, &mutationRejection{code: "invalid_payload", message: err.Error()}
			}
		}
		if rejection := applyRoutingPolicyForSavedProfile(state, profile, payload); rejection != nil {
			return nil, rejection
		}
		return marshalCoreMutationResult(profile.ID)
	case model.ProfileIDRequest:
		profileID := strings.TrimSpace(payload.ProfileID)
		stored, ok := state.Profiles[profileID]
		if !ok {
			return nil, &mutationRejection{code: "not_found", message: fmt.Sprintf("profile %q not found", profileID)}
		}
		switch validated.request.Operation {
		case CoreMutationActivateProfile:
			stored = cloneStoredProfile(stored)
			stored.UpdatedAt = now.Unix()
			state.Profiles[profileID] = stored
			state.LastProfileID = profileID
			return marshalCoreMutationResult(profileID)
		default:
			return nil, &mutationRejection{code: "invalid_operation", message: "profile ID payload does not match operation"}
		}
	case model.DeleteProfileRequest:
		profileID := strings.TrimSpace(payload.ProfileID)
		if rejection := rejectStaleProfileCatalogMutation(
			state,
			payload.Owner,
			currentVersion,
			reservationVersion,
		); rejection != nil {
			return nil, rejection
		}
		delete(state.Profiles, profileID)
		delete(state.RuntimePolicy, profileID)
		delete(state.RoutingPolicy, profileID)
		delete(state.AppVpnScopes, profileID)
		delete(state.RuleOverlays, profileID)
		delete(state.DecisionCache, profileID)
		delete(state.Observations, profileID)
		delete(state.MetricSamples, profileID)
		delete(state.MetricSampleRetentionSaturated, profileID)
		delete(state.RuntimeChanges, profileID)
		delete(state.RuntimeChangeRetentionSaturated, profileID)
		delete(state.RuntimeChangeSequence, profileID)
		if state.LastProfileID == profileID {
			state.LastProfileID = mostRecentProfileID(state.Profiles)
		}
		return marshalCoreMutationResult(profileID)
	case model.RenameProfileRequest:
		profileID := strings.TrimSpace(payload.ProfileID)
		if err := validateCanonicalProfileSourceName(payload.SourceName); err != nil {
			return nil, &mutationRejection{code: "invalid_payload", message: err.Error()}
		}
		if rejection := rejectStaleProfileCatalogMutation(
			state,
			payload.Owner,
			currentVersion,
			reservationVersion,
		); rejection != nil {
			return nil, rejection
		}
		stored := state.Profiles[profileID]
		if stored.Profile == nil {
			return nil, &mutationRejection{code: "failed_precondition", message: fmt.Sprintf("profile %q is invalid", profileID)}
		}
		stored = cloneStoredProfile(stored)
		stored.Profile.SourceName = payload.SourceName
		stored.UpdatedAt = now.Unix()
		state.Profiles[profileID] = stored
		return marshalCoreMutationResult(profileID)
	default:
		if result, rejection, handled := s.applyRuntimeEnhancementTargetCacheMutation(ctx, state, validated, now); handled {
			return result, rejection
		}
		if result, rejection, handled := s.applyEnhancementGrantMutation(ctx, state, validated, now); handled {
			return result, rejection
		}
		if result, rejection, handled := s.applyRuntimePersistentRepairMutation(ctx, state, validated, now, samples...); handled {
			return result, rejection
		}
		if result, rejection, handled := s.applyRuntimeTemporaryTargetMutation(ctx, state, validated, now, samples...); handled {
			return result, rejection
		}
		if result, rejection, handled := s.applyProfileLifecycleMutationToState(ctx, state, validated, now, currentVersion); handled {
			return result, rejection
		}
		if result, rejection, handled := applyAppVpnScopeMutationToState(state, validated, currentVersion); handled {
			return result, rejection
		}
		if result, rejection, handled := applyRoutingPolicyMutationToState(
			ctx,
			state,
			validated,
			currentVersion,
			reservationVersion,
		); handled {
			return result, rejection
		}
		if payload, ok := validated.typedPayload.(clearRuntimeTargetMutationPayload); ok && payload.ObservationOnly {
			// The command reserved exactly one journal-only successor to its
			// captured business version. An intervening write/recovery cannot
			// borrow that old CAS, even if the diagnostic subject repeats.
			if payload.ExpectedStateVersion == nil {
				return nil, &mutationRejection{code: "conflict", message: "ordinary clear source version is absent"}
			}
			expected := payload.ExpectedStateVersion.version()
			if currentVersion != reservationVersion || expected.Lineage != reservationVersion.Lineage || expected.Generation == math.MaxUint64 || expected.Generation+1 != reservationVersion.Generation {
				return nil, &mutationRejection{code: "conflict", message: "ordinary clear source version changed"}
			}
			return applyClearRuntimeTargetMutation(state, payload, now, expected)
		}
		if result, rejection, handled := applyRuntimeMutationToState(ctx, state, validated, now, currentVersion); handled {
			return result, rejection
		}
		return nil, &mutationRejection{code: "invalid_payload", message: "unsupported typed Core mutation payload"}
	}
}

func validateCoreMutationRequest(
	req CoreMutationExecuteRequest,
	now time.Time,
) (validatedCoreMutation, error) {
	created, expires, err := parseMutationLogicalID(req.LogicalID)
	if err != nil {
		return validatedCoreMutation{}, err
	}
	if req.CreatedUnixMS != created || req.ExpiresUnixMS != expires {
		return validatedCoreMutation{}, errors.New("mutation request: logical_id timestamps do not match created/expires")
	}
	if req.CreatedUnixMS > now.Add(mutationMaxCreatedFutureSkew).UnixMilli() {
		return validatedCoreMutation{}, errors.New("mutation request: created_unix_ms is too far in the future")
	}
	if !validSHA256(req.PayloadSHA256) {
		return validatedCoreMutation{}, errors.New("mutation request: payload_sha256 must be 64 lowercase hex characters")
	}
	if !validPayloadFingerprint(req.PayloadFingerprint) {
		return validatedCoreMutation{}, errors.New("mutation request: payload_fingerprint must use sha256:<64 lowercase hex> format")
	}
	canonical, payload, err := canonicalReplayMutationPayload(
		req.Operation,
		req.Payload,
		req.migratedProfileSourceName,
	)
	if err != nil {
		return validatedCoreMutation{}, err
	}
	computed := sha256Hex(canonical)
	if computed != req.PayloadSHA256 {
		return validatedCoreMutation{}, errors.New("mutation request: payload_sha256 does not match the canonical typed payload")
	}
	if req.PayloadFingerprint != "sha256:"+computed {
		return validatedCoreMutation{}, errors.New("mutation request: payload_fingerprint does not match the canonical typed payload")
	}
	return validatedCoreMutation{
		request:      req,
		fingerprint:  req.PayloadFingerprint,
		canonical:    canonical,
		typedPayload: payload,
	}, nil
}

// A snapshot rename can install complete business and journal state while the
// parent-directory fsync remains uncertain. Every journal entry point repairs
// that process-local uncertainty before it reports durable state. A successful
// process restart already proves that the current snapshot survived and load()
// clears the flag; persisting the flag inside the uncertain snapshot would not
// add safety and could poison a snapshot that was in fact durable.
func repairMutationJournalDurabilityLocked(store *stateStore) error {
	if store.backend == nil || !store.durabilityUncertain {
		return nil
	}
	if err := store.writeLocked(); err != nil {
		return newMutationAPIError("persistence_failed", "mutation_journal", true, err)
	}
	active, err := activeMutationPinDescriptors(store.state)
	if err != nil {
		return newMutationAPIError("persistence_failed", "mutation_profile_content", true, err)
	}
	if err := store.profileContentStaging.reconcilePins(active); err != nil {
		return newMutationAPIError("persistence_failed", "mutation_profile_content", true, err)
	}
	return nil
}

// saveMutationJournalCandidateLocked is the single persistence boundary for a
// transaction that changed the durable mutation journal or its dedupe floor.
// The candidate may also contain the business-state effect of a terminal
// Core mutation, but the journal generation advances exactly once for the
// complete atomic transaction.
func saveMutationJournalCandidateLocked(store *stateStore, candidate stateFile) error {
	candidate.MutationJournalGeneration = store.state.MutationJournalGeneration
	if err := advanceMutationJournalGeneration(&candidate); err != nil {
		return err
	}
	return store.mutateAndSaveLocked(func() { store.state = candidate })
}

func advanceMutationJournalGeneration(state *stateFile) error {
	if state.MutationJournalGeneration == 0 {
		return errors.New("state: mutation journal generation must be positive")
	}
	if state.MutationJournalGeneration == ^uint64(0) {
		return errors.New("state: mutation journal generation exhausted")
	}
	state.MutationJournalGeneration++
	return nil
}

func canonicalCoreMutationPayload(
	operation CoreMutationOperation,
	raw json.RawMessage,
) (json.RawMessage, any, error) {
	return canonicalCoreMutationPayloadWithSourcePolicy(operation, raw, false)
}

func canonicalCoreMutationPayloadWithSourcePolicy(
	operation CoreMutationOperation,
	raw json.RawMessage,
	allowLegacyProfileSourceName bool,
) (json.RawMessage, any, error) {
	if len(raw) == 0 || len(raw) > maxMutationPayloadBytes {
		return nil, nil, fmt.Errorf("mutation request: payload must contain 1-%d bytes", maxMutationPayloadBytes)
	}
	switch operation {
	case CoreMutationSaveProfile:
		var fields map[string]json.RawMessage
		if err := decodeStrictJSON(raw, &fields); err != nil {
			return nil, nil, fmt.Errorf("mutation request: decode save_profile payload: %w", err)
		}
		var payload model.SaveProfileMutationRequest
		if _, legacy := fields["content"]; legacy {
			var direct model.ImportProfileRequest
			if err := decodeStrictJSON(raw, &direct); err != nil {
				return nil, nil, fmt.Errorf("mutation request: decode legacy save_profile payload: %w", err)
			}
			if !utf8.ValidString(direct.Content) ||
				strings.TrimSpace(direct.Content) == "" ||
				len([]byte(direct.Content)) > MaxProfileContentBytes {
				return nil, nil, errors.New("mutation request: legacy save_profile content is invalid")
			}
			size, hash := profileContentMetadata(direct.Content)
			payload = model.SaveProfileMutationRequest{
				ProfileID:                    direct.ProfileID,
				SourceName:                   direct.SourceName,
				ContentDescriptor:            model.ProfileContentDescriptor{ContentSizeBytes: size, ContentSHA256: hash},
				ExpectedProfileContentSHA256: direct.ExpectedProfileContentSHA256,
				InitialRoutingPolicy:         direct.InitialRoutingPolicy,
				RoutingPolicyReconcile:       direct.RoutingPolicyReconcile,
				UnstagedContent:              direct.Content,
			}
		} else {
			if err := decodeStrictJSON(raw, &payload); err != nil {
				return nil, nil, fmt.Errorf("mutation request: decode save_profile payload: %w", err)
			}
		}
		if !allowLegacyProfileSourceName {
			if err := validateCanonicalProfileSourceName(payload.SourceName); err != nil {
				return nil, nil, errors.New("mutation request: save_profile source_name is missing, non-canonical, or too long")
			}
		}
		if err := validateProfileContentDescriptor(payload.ContentDescriptor); err != nil {
			return nil, nil, fmt.Errorf("mutation request: save_profile content_descriptor: %w", err)
		}
		if payload.ContentDescriptor.ContentSizeBytes > MaxProfileContentBytes {
			return nil, nil, ErrProfileContentTooLarge
		}
		canonical := map[string]any{
			"content_descriptor": map[string]any{
				"content_sha256":     payload.ContentDescriptor.ContentSHA256,
				"content_size_bytes": payload.ContentDescriptor.ContentSizeBytes,
			},
			"source_name": payload.SourceName,
		}
		if payload.ProfileID != nil {
			profileID := *payload.ProfileID
			if strings.TrimSpace(profileID) == "" ||
				strings.TrimSpace(profileID) != profileID ||
				len(profileID) > 256 {
				return nil, nil, errors.New("mutation request: save_profile profile_id is invalid")
			}
			canonical["profile_id"] = profileID
			if payload.ExpectedProfileContentSHA256 == nil ||
				!canonicalSHA256String(*payload.ExpectedProfileContentSHA256) {
				return nil, nil, errors.New("mutation request: save_profile update requires expected_profile_content_sha256")
			}
			canonical["expected_profile_content_sha256"] = *payload.ExpectedProfileContentSHA256
		} else if payload.ExpectedProfileContentSHA256 != nil {
			return nil, nil, errors.New("mutation request: save_profile create forbids expected_profile_content_sha256")
		}
		if len(payload.InitialRoutingPolicy) != 0 {
			if payload.ProfileID != nil {
				return nil, nil, errors.New("mutation request: save_profile update forbids initial_routing_policy")
			}
			initial, _, initialErr := canonicalInitialRoutingPolicySelection(payload.InitialRoutingPolicy)
			if initialErr != nil {
				return nil, nil, initialErr
			}
			payload.InitialRoutingPolicy = append(json.RawMessage(nil), initial...)
			canonical["initial_routing_policy"] = json.RawMessage(initial)
		}
		if len(payload.RoutingPolicyReconcile) != 0 {
			if payload.ProfileID == nil {
				return nil, nil, errors.New("mutation request: save_profile create forbids routing_policy_reconcile")
			}
			reconcile, _, reconcileErr := canonicalRoutingPolicyReconcile(payload.RoutingPolicyReconcile)
			if reconcileErr != nil {
				return nil, nil, reconcileErr
			}
			payload.RoutingPolicyReconcile = append(json.RawMessage(nil), reconcile...)
			canonical["routing_policy_reconcile"] = json.RawMessage(reconcile)
		}
		encoded, err := json.Marshal(canonical)
		return encoded, payload, err
	case CoreMutationActivateProfile:
		var payload model.ProfileIDRequest
		if err := decodeStrictJSON(raw, &payload); err != nil {
			return nil, nil, fmt.Errorf("mutation request: decode %s payload: %w", operation, err)
		}
		if strings.TrimSpace(payload.ProfileID) == "" || len(payload.ProfileID) > 256 {
			return nil, nil, fmt.Errorf("mutation request: %s profile_id is missing or too long", operation)
		}
		encoded, err := json.Marshal(map[string]any{"profile_id": payload.ProfileID})
		return encoded, payload, err
	case CoreMutationDeleteProfile:
		var payload model.DeleteProfileRequest
		if err := decodeStrictJSON(raw, &payload); err != nil {
			return nil, nil, fmt.Errorf("mutation request: decode delete_profile payload: %w", err)
		}
		if strings.TrimSpace(payload.ProfileID) == "" || len(payload.ProfileID) > 256 {
			return nil, nil, errors.New("mutation request: delete_profile profile_id is missing or too long")
		}
		if err := validateProfileCatalogMutationOwnerShape(payload.Owner, payload.ProfileID); err != nil {
			return nil, nil, fmt.Errorf("mutation request: delete_profile owner: %w", err)
		}
		encodedPayload := map[string]any{"profile_id": payload.ProfileID}
		if payload.Owner != nil {
			owner, err := canonicalProfileCatalogMutationOwner(payload.Owner)
			if err != nil {
				return nil, nil, fmt.Errorf("mutation request: delete_profile owner: %w", err)
			}
			encodedPayload["owner"] = owner
		}
		encoded, err := json.Marshal(encodedPayload)
		return encoded, payload, err
	case CoreMutationRenameProfile:
		var payload model.RenameProfileRequest
		if err := decodeStrictJSON(raw, &payload); err != nil {
			return nil, nil, fmt.Errorf("mutation request: decode rename_profile payload: %w", err)
		}
		if strings.TrimSpace(payload.ProfileID) == "" || len(payload.ProfileID) > 256 {
			return nil, nil, errors.New("mutation request: rename_profile profile_id is missing or too long")
		}
		if !allowLegacyProfileSourceName {
			if err := validateCanonicalProfileSourceName(payload.SourceName); err != nil {
				return nil, nil, errors.New("mutation request: rename_profile source_name is invalid")
			}
		}
		if err := validateProfileCatalogMutationOwnerShape(payload.Owner, payload.ProfileID); err != nil {
			return nil, nil, fmt.Errorf("mutation request: rename_profile owner: %w", err)
		}
		encodedPayload := map[string]any{
			"profile_id":  payload.ProfileID,
			"source_name": payload.SourceName,
		}
		if payload.Owner != nil {
			owner, err := canonicalProfileCatalogMutationOwner(payload.Owner)
			if err != nil {
				return nil, nil, fmt.Errorf("mutation request: rename_profile owner: %w", err)
			}
			encodedPayload["owner"] = owner
		}
		encoded, err := json.Marshal(encodedPayload)
		return encoded, payload, err
	default:
		if canonical, payload, handled, err := canonicalRuntimeEnhancementTargetCacheMutationPayload(operation, raw); handled {
			return canonical, payload, err
		}
		if canonical, payload, handled, err := canonicalProfileLifecycleMutationPayload(operation, raw); handled {
			return canonical, payload, err
		}
		if canonical, payload, handled, err := canonicalAppVpnScopeMutationPayload(operation, raw); handled {
			return canonical, payload, err
		}
		canonical, payload, handled, err := canonicalRoutingPolicyMutationPayload(operation, raw)
		if handled {
			return canonical, payload, err
		}
		canonical, payload, handled, err = canonicalRuntimeMutationPayload(operation, raw)
		if handled {
			return canonical, payload, err
		}
		return nil, nil, fmt.Errorf("mutation request: unsupported operation %q", operation)
	}
}

func canonicalReplayMutationPayload(
	operation CoreMutationOperation,
	raw json.RawMessage,
	migratedProfileSourceName string,
) (json.RawMessage, any, error) {
	if migratedProfileSourceName == "" {
		return canonicalCoreMutationPayload(operation, raw)
	}
	if operation != CoreMutationSaveProfile && operation != CoreMutationRenameProfile {
		return nil, nil, errors.New("mutation request: migrated source_name is only valid for profile mutations")
	}
	canonical, payload, err := canonicalCoreMutationPayloadWithSourcePolicy(operation, raw, true)
	if err != nil {
		return nil, nil, err
	}
	var original string
	switch typed := payload.(type) {
	case model.SaveProfileMutationRequest:
		original = typed.SourceName
	case model.RenameProfileRequest:
		original = typed.SourceName
	default:
		return nil, nil, errors.New("mutation request: migrated source_name payload is invalid")
	}
	if validateCanonicalProfileSourceName(original) == nil {
		return nil, nil, errors.New("mutation request: canonical source_name must not carry a migration marker")
	}
	expected := migrateLegacyProfileSourceName(original)
	if migratedProfileSourceName != expected || validateCanonicalProfileSourceName(migratedProfileSourceName) != nil {
		return nil, nil, errors.New("mutation request: migrated source_name does not match the deterministic repair")
	}
	switch typed := payload.(type) {
	case model.SaveProfileMutationRequest:
		typed.SourceName = migratedProfileSourceName
		payload = typed
	case model.RenameProfileRequest:
		typed.SourceName = migratedProfileSourceName
		payload = typed
	}
	return canonical, payload, nil
}

func ensureMatchingMutation(record storedMutationRecord, request validatedCoreMutation) error {
	if record.Operation != request.request.Operation ||
		record.Fingerprint != request.fingerprint ||
		record.PayloadSHA256 != request.request.PayloadSHA256 ||
		!bytes.Equal(record.Payload, request.canonical) ||
		record.MigratedProfileSourceName != request.request.migratedProfileSourceName {
		return newMutationAPIError(
			"conflict",
			"logical_id",
			false,
			errors.New("mutation conflict: logical_id was already bound to a different operation or payload"),
		)
	}
	return nil
}

func mutationOutcome(
	logicalID string,
	record storedMutationRecord,
	witnessVersion model.StateVersion,
	nowMS int64,
	replayed bool,
) CoreMutationOutcome {
	state := record.State
	terminal := state == MutationStateCommitted || state == MutationStateRejectedTerminal || state == MutationStateOutcomeEvicted
	result := append(json.RawMessage(nil), record.Result...)
	if nowMS >= record.ExpiresUnixMS {
		state = MutationStateExpired
		terminal = true
		result = nil
	}
	version := record.TerminalVersion
	if version.IsZero() {
		version = record.ReservationVersion
	}
	// A recovery fork deliberately preserves the immutable receipt versions in
	// the private journal. The repaired current snapshot nevertheless attests
	// that the journal outcome and its atomic business state are present. Expose
	// that current watermark so callers can immediately perform authoritative
	// reads and PrepareTunnelArtifact on the new lineage.
	if !version.SameLineage(witnessVersion) {
		version = witnessVersion
	}
	var targetClear *RuntimeTargetClearMutationResult
	var transferControl *RuntimeTargetTransferControlMutationResult
	var selectorSelection *SelectorGroupSelectionMutationResult
	var temporaryRoute *RuntimeTemporaryTargetRouteMutationResult
	var persistentRepair *RuntimePersistentRepairMutationResult
	var enhancementGrant *EnhancementGrantMutationResult
	if state == MutationStateCommitted {
		transferControl = runtimeTargetTransferControlOutcome(record)
		selectorSelection = selectorGroupSelectionOutcome(record)
		targetClear = runtimeTargetClearOutcome(record)
		temporaryRoute = runtimeTemporaryTargetMutationOutcome(record)
		persistentRepair = runtimePersistentRepairMutationOutcome(record)
		enhancementGrant = enhancementGrantMutationOutcome(record)
	}
	return CoreMutationOutcome{
		EnhancementGrant:       enhancementGrant,
		TargetTransferControl:  transferControl,
		SelectorGroupSelection: selectorSelection,
		PersistentRepair:       persistentRepair,
		TemporaryTargetRoute:   temporaryRoute,
		TargetClear:            targetClear,
		LogicalID:              logicalID,
		Operation:              record.Operation,
		Fingerprint:            record.Fingerprint,
		PayloadSHA256:          record.PayloadSHA256,
		State:                  state,
		CreatedUnixMS:          record.CreatedUnixMS,
		ExpiresUnixMS:          record.ExpiresUnixMS,
		DedupeUntilUnixMS:      record.DedupeUntilUnixMS,
		CompletedUnixMS:        record.CompletedUnixMS,
		StateVersion:           version,
		Terminal:               terminal,
		Replayed:               replayed && terminal,
		ErrorCode:              record.ErrorCode,
		Error:                  record.Error,
		Result:                 result,
	}
}

func newExpiredMutationOutcome(
	request validatedCoreMutation,
	stateVersion model.StateVersion,
	completedUnixMS int64,
) CoreMutationOutcome {
	return CoreMutationOutcome{
		LogicalID:         request.request.LogicalID,
		Operation:         request.request.Operation,
		Fingerprint:       request.fingerprint,
		PayloadSHA256:     request.request.PayloadSHA256,
		State:             MutationStateExpired,
		CreatedUnixMS:     request.request.CreatedUnixMS,
		ExpiresUnixMS:     request.request.ExpiresUnixMS,
		DedupeUntilUnixMS: dedupeUntil(request.request.CreatedUnixMS),
		CompletedUnixMS:   completedUnixMS,
		StateVersion:      stateVersion,
		Terminal:          true,
	}
}

func mutationListItem(
	logicalID string,
	record storedMutationRecord,
	witnessVersion model.StateVersion,
	nowMS int64,
) CoreMutationListItem {
	outcome := mutationOutcome(logicalID, record, witnessVersion, nowMS, false)
	return CoreMutationListItem{
		LogicalID:       logicalID,
		Operation:       record.Operation,
		Fingerprint:     record.Fingerprint,
		PayloadSHA256:   record.PayloadSHA256,
		CreatedUnixMS:   record.CreatedUnixMS,
		ExpiresUnixMS:   record.ExpiresUnixMS,
		State:           outcome.State,
		StateVersion:    outcome.StateVersion,
		CompletedUnixMS: record.CompletedUnixMS,
		Terminal:        outcome.Terminal,
	}
}

func cleanupMutationJournal(state *stateFile, nowMS int64) (bool, []string) {
	changed := initializeMutationDedupeFloor(state, nowMS)
	var mutationPins []string
	for logicalID, record := range state.MutationJournal {
		if nowMS < record.DedupeUntilUnixMS || !terminalCoreMutationGC(record.State) {
			continue
		}
		delete(state.MutationJournal, logicalID)
		if record.Operation == CoreMutationSaveProfile || record.Operation == CoreMutationApplyProfileUpdate {
			mutationPins = append(mutationPins, logicalID)
		}
		if record.CreatedUnixMS > state.MutationDedupeFloorUnixMS {
			state.MutationDedupeFloorUnixMS = record.CreatedUnixMS
		}
		changed = true
	}
	sort.Strings(mutationPins)
	return changed, mutationPins
}

func initializeMutationDedupeFloor(state *stateFile, nowMS int64) bool {
	if state.MutationDedupeFloorUnixMS != 0 {
		return false
	}
	floor := nowMS - mutationMaxRecoveryHorizon.Milliseconds()
	if floor <= 0 {
		floor = 1
	}
	state.MutationDedupeFloorUnixMS = floor
	return true
}

func ensureMutationJournalWithinLimits(store *stateStore, state stateFile) error {
	entryLimit, byteLimit := mutationJournalLimits(store)
	if len(state.MutationJournal) > entryLimit {
		return fmt.Errorf("mutation journal capacity exhausted: maximum %d retained logical mutations", entryLimit)
	}
	if used := journalBytes(state.MutationJournal); used > byteLimit {
		return fmt.Errorf("mutation journal capacity exhausted: used %d of %d bytes", used, byteLimit)
	}
	return nil
}

// ensureMutationJournalAdmissionWithinLimits reserves enough bytes for every
// non-terminal mutation to store the maximum supported terminal result. This
// makes terminal capacity a pre-admission decision instead of leaving a
// durable reservation that can never finish.
func ensureMutationJournalAdmissionWithinLimits(store *stateStore, state stateFile) error {
	entryLimit, byteLimit := mutationJournalLimits(store)
	if len(state.MutationJournal) > entryLimit {
		return fmt.Errorf("mutation journal capacity exhausted: maximum %d retained logical mutations", entryLimit)
	}
	if used := journalAdmissionBytes(state.MutationJournal); used > byteLimit {
		return fmt.Errorf("mutation journal capacity exhausted: reserved %d of %d bytes", used, byteLimit)
	}
	return nil
}

func mutationJournalLimits(store *stateStore) (int, int) {
	entries := store.mutationJournalEntryLimit
	if entries <= 0 {
		entries = defaultMutationJournalEntries
	}
	bytesLimit := store.mutationJournalBytesLimit
	if bytesLimit <= 0 {
		bytesLimit = defaultMutationJournalBytes
	}
	return entries, bytesLimit
}

func journalBytes(records map[string]storedMutationRecord) int {
	total := 0
	for logicalID, record := range records {
		total += len(logicalID) + storedMutationRecordSize(record)
	}
	return total
}

func journalAdmissionBytes(records map[string]storedMutationRecord) int {
	total := journalBytes(records)
	for _, record := range records {
		switch record.State {
		case MutationStateReserved, MutationStateRunning:
			total += maxMutationResultBytes
		}
	}
	return total
}

func storedMutationRecordSize(record storedMutationRecord) int {
	return len(record.Operation) + len(record.Fingerprint) + len(record.PayloadSHA256) +
		len(record.Payload) + len(record.State) + len(record.ErrorCode) + len(record.Error) +
		len(record.Result) + len(record.ResultSHA256) + len(record.MigratedProfileSourceName) + 128
}

func cloneStoredMutationRecord(record storedMutationRecord) storedMutationRecord {
	clone := record
	clone.Payload = append(json.RawMessage(nil), record.Payload...)
	clone.Result = append(json.RawMessage(nil), record.Result...)
	return clone
}

func validateAndNormalizeMutationJournal(state *stateFile) (bool, error) {
	return validateAndNormalizeMutationJournalWithPayload(state, true)
}

// Core SQLite rows were canonicalized before their first transaction and are
// protected by SQLite integrity checks plus an exact payload digest. Startup
// validates that bounded representation without allocating a typed request for
// every terminal receipt; the small set of resumable records is decoded by the
// pin reconciler and every resume path still performs full typed validation.
func validateAndNormalizeStoredCoreMutationJournal(state *stateFile) (bool, error) {
	return validateAndNormalizeMutationJournalWithPayload(state, false)
}

func validateAndNormalizeMutationJournalWithPayload(
	state *stateFile,
	validateTypedPayload bool,
) (bool, error) {
	if state.MutationJournalGeneration == 0 {
		return false, errors.New("state: mutation journal generation must be positive")
	}
	if state.MutationDedupeFloorUnixMS < 0 {
		return false, errors.New("state: mutation dedupe floor must not be negative")
	}
	normalized := false
	for logicalID, record := range state.MutationJournal {
		created, expires, err := parseMutationLogicalID(logicalID)
		if err != nil {
			return false, fmt.Errorf("state: mutation journal key: %w", err)
		}
		if created != record.CreatedUnixMS || expires != record.ExpiresUnixMS || record.DedupeUntilUnixMS != dedupeUntil(created) {
			return false, fmt.Errorf("state: mutation journal %q has inconsistent timestamps", logicalID)
		}
		if validateTypedPayload {
			canonical, _, err := canonicalReplayMutationPayload(
				record.Operation,
				record.Payload,
				record.MigratedProfileSourceName,
			)
			if err != nil {
				return false, fmt.Errorf("state: mutation journal %q payload: %w", logicalID, err)
			}
			canonicalSHA256 := sha256Hex(canonical)
			if record.PayloadSHA256 != canonicalSHA256 ||
				record.Fingerprint != "sha256:"+canonicalSHA256 {
				return false, fmt.Errorf("state: mutation journal %q fingerprint mismatch", logicalID)
			}
			if !bytes.Equal(record.Payload, canonical) {
				record.Payload = append(json.RawMessage(nil), canonical...)
				state.MutationJournal[logicalID] = record
				normalized = true
			}
		} else if err := validateStoredCoreMutationPayload(record); err != nil {
			return false, fmt.Errorf("state: mutation journal %q payload: %w", logicalID, err)
		}
		if err := record.ReservationVersion.ValidateCommitted(); err != nil {
			return false, fmt.Errorf("state: mutation journal %q reservation version: %w", logicalID, err)
		}
		switch record.State {
		case MutationStateRunning:
			if !record.TerminalVersion.IsZero() || record.CompletedUnixMS != 0 || len(record.Result) != 0 {
				return false, fmt.Errorf("state: running mutation %q contains terminal fields", logicalID)
			}
			// Owner-aware rename/delete recovery compares the current version
			// with the original reservation. Rewriting Running to Reserved
			// would create a journal-only successor and falsely stale that
			// owner, so retain the equivalent pending state for those two
			// operations. Older operations keep their historical normalization.
			ownerAwareProfileMutation :=
				(record.Operation == CoreMutationRenameProfile ||
					record.Operation == CoreMutationDeleteProfile) &&
					canonicalMutationPayloadHasField(record.Payload, "owner")
			if !ownerAwareProfileMutation {
				record.State = MutationStateReserved
				state.MutationJournal[logicalID] = record
				normalized = true
			}
		case MutationStateReserved, MutationStateUnknown:
			if !record.TerminalVersion.IsZero() || record.CompletedUnixMS != 0 || len(record.Result) != 0 {
				return false, fmt.Errorf("state: pending mutation %q contains terminal fields", logicalID)
			}
		case MutationStateCommitted:
			if !validTerminalMutationVersion(record) || record.CompletedUnixMS <= 0 || record.ResultSHA256 != sha256Hex(record.Result) {
				return false, fmt.Errorf("state: committed mutation %q has invalid result", logicalID)
			}
			if err := validateCoreMutationResult(record.Operation, record.Result); err != nil {
				return false, fmt.Errorf("state: committed mutation %q result: %w", logicalID, err)
			}
			if record.Operation == CoreMutationClearRuntimeTargetEvidence && runtimeTargetClearOutcome(record) == nil {
				return false, fmt.Errorf("state: committed target clear %q result does not match its command", logicalID)
			}
			if record.Operation == CoreMutationSetRuntimeTargetTransferPaused && runtimeTargetTransferControlOutcome(record) == nil {
				return false, errors.New("target transfer control result does not match its command")
			}
			if record.Operation == CoreMutationSetSelectorGroupSelection && selectorGroupSelectionOutcome(record) == nil {
				return false, errors.New("selector override result does not match its command")
			}
			if (record.Operation == CoreMutationApplyRuntimePersistentRepair || record.Operation == CoreMutationRevokeRuntimePersistentRepair || record.Operation == CoreMutationSetRuntimePersistentRepairEnabled) && runtimePersistentRepairMutationOutcome(record) == nil {
				return false, errors.New("persistent repair mutation receipt is invalid")
			}
			if (record.Operation == CoreMutationApplyRuntimeTemporaryTargetRoute || record.Operation == CoreMutationRevokeRuntimeTemporaryTargetRoute) && runtimeTemporaryTargetMutationOutcome(record) == nil {
				return false, fmt.Errorf("state: committed temporary target route %q result does not match its command", logicalID)
			}
			if (record.Operation == CoreMutationConfirmEnhancementGrant || record.Operation == CoreMutationRevokeEnhancementGrant) && enhancementGrantMutationOutcome(record) == nil {
				return false, fmt.Errorf("state: committed enhancement grant %q result does not match its command", logicalID)
			}
		case MutationStateRejectedTerminal:
			if !validTerminalMutationVersion(record) || record.CompletedUnixMS <= 0 || record.ErrorCode == "" || record.Error == "" || len(record.Result) != 0 || record.ResultSHA256 != "" {
				return false, fmt.Errorf("state: rejected mutation %q has invalid terminal error", logicalID)
			}
		case MutationStateOutcomeEvicted:
			if !validTerminalMutationVersion(record) || record.CompletedUnixMS <= 0 || len(record.Result) != 0 || record.ResultSHA256 != "" {
				return false, fmt.Errorf("state: outcome-evicted mutation %q has invalid terminal fields", logicalID)
			}
		default:
			return false, fmt.Errorf("state: mutation journal %q has unsupported state %q", logicalID, record.State)
		}
	}
	if len(state.MutationJournal) > defaultMutationJournalEntries || journalAdmissionBytes(state.MutationJournal) > defaultMutationJournalBytes {
		return false, errors.New("state: mutation journal exceeds the supported capacity")
	}
	return normalized, nil
}

func validateStoredCoreMutationPayload(record storedMutationRecord) error {
	switch record.Operation {
	case CoreMutationSaveProfile,
		CoreMutationApplyProfileUpdate,
		CoreMutationUpdateProfileSubscription,
		CoreMutationDeleteProfileRepairInput,
		CoreMutationUpdateAppVpnScope,
		CoreMutationActivateProfile,
		CoreMutationRenameProfile,
		CoreMutationDeleteProfile,
		CoreMutationUpsertRuntimePolicy,
		CoreMutationUpsertRuleOverlay,
		CoreMutationDeleteRuleOverlay,
		CoreMutationClearDecisionCache,
		CoreMutationRestoreDecisionCache,
		CoreMutationClearRuntimeDiagnostics,
		CoreMutationClearRuntimeTargetEvidence,
		CoreMutationSetRuntimeTargetTransferPaused,
		CoreMutationSetSelectorGroupSelection,
		CoreMutationApplyRuntimePersistentRepair,
		CoreMutationRevokeRuntimePersistentRepair,
		CoreMutationSetRuntimePersistentRepairEnabled,
		CoreMutationApplyRuntimeTemporaryTargetRoute,
		CoreMutationRevokeRuntimeTemporaryTargetRoute,
		CoreMutationConfirmEnhancementGrant,
		CoreMutationRevokeEnhancementGrant,
		CoreMutationClearEnhancementTargetCache,
		CoreMutationRestoreEnhancementTargetCache,
		CoreMutationAdoptLegacyRoutingPolicyAuthority:
	default:
		return errors.New("operation is unsupported")
	}
	if len(record.Payload) == 0 || len(record.Payload) > maxMutationPayloadBytes ||
		record.Payload[0] != '{' || record.Payload[len(record.Payload)-1] != '}' ||
		!json.Valid(record.Payload) {
		return errors.New("canonical payload representation is invalid")
	}
	if !validSHA256(record.PayloadSHA256) ||
		record.PayloadSHA256 != sha256Hex(record.Payload) ||
		record.Fingerprint != "sha256:"+record.PayloadSHA256 {
		return errors.New("fingerprint mismatch")
	}
	if record.MigratedProfileSourceName != "" {
		if record.Operation != CoreMutationSaveProfile &&
			record.Operation != CoreMutationRenameProfile {
			return errors.New("migrated source name belongs to a non-profile operation")
		}
		if err := validateCanonicalProfileSourceName(record.MigratedProfileSourceName); err != nil {
			return err
		}
	}
	return nil
}

func canonicalMutationPayloadHasField(payload json.RawMessage, field string) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(payload, &fields) != nil {
		return false
	}
	_, ok := fields[field]
	return ok
}

func hasPendingProfileCatalogMutationOwner(state stateFile) bool {
	for _, record := range state.MutationJournal {
		if (record.State == MutationStateReserved ||
			record.State == MutationStateRunning) &&
			(record.Operation == CoreMutationRenameProfile ||
				record.Operation == CoreMutationDeleteProfile) &&
			canonicalMutationPayloadHasField(record.Payload, "owner") {
			return true
		}
	}
	return false
}

func validTerminalMutationVersion(record storedMutationRecord) bool {
	if err := record.TerminalVersion.ValidateCommitted(); err != nil {
		return false
	}
	return !record.TerminalVersion.SameLineage(record.ReservationVersion) ||
		record.TerminalVersion.Generation > record.ReservationVersion.Generation
}

func parseMutationLogicalID(logicalID string) (int64, int64, error) {
	parts := strings.Split(logicalID, ":")
	if len(parts) != 4 || parts[0] != mutationLogicalIDVersion {
		return 0, 0, errors.New("mutation logical_id must use m1:<created_unix_ms>:<expires_unix_ms>:<32 lowercase hex> format")
	}
	created, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || created <= 0 || strconv.FormatInt(created, 10) != parts[1] {
		return 0, 0, errors.New("mutation logical_id has an invalid canonical created timestamp")
	}
	expires, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || expires <= created || strconv.FormatInt(expires, 10) != parts[2] {
		return 0, 0, errors.New("mutation logical_id has an invalid canonical expiry timestamp")
	}
	if expires-created > mutationMaxRecoveryHorizon.Milliseconds() {
		return 0, 0, fmt.Errorf("mutation logical_id recovery horizon exceeds %s", mutationMaxRecoveryHorizon)
	}
	if created > int64(^uint64(0)>>1)-mutationMaxRecoveryHorizon.Milliseconds() {
		return 0, 0, errors.New("mutation logical_id created timestamp exceeds the supported range")
	}
	if len(parts[3]) != mutationLogicalIDRandomHexBytes*2 || strings.ToLower(parts[3]) != parts[3] {
		return 0, 0, errors.New("mutation logical_id randomness must be 32 lowercase hex characters")
	}
	random, err := hex.DecodeString(parts[3])
	if err != nil || bytes.Equal(random, make([]byte, mutationLogicalIDRandomHexBytes)) {
		return 0, 0, errors.New("mutation logical_id randomness is invalid")
	}
	return created, expires, nil
}

func dedupeUntil(createdUnixMS int64) int64 {
	return createdUnixMS + mutationMaxRecoveryHorizon.Milliseconds()
}

func validSHA256(value string) bool {
	if len(value) != sha256.Size*2 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func validPayloadFingerprint(value string) bool {
	return strings.HasPrefix(value, "sha256:") && validSHA256(strings.TrimPrefix(value, "sha256:"))
}

func sha256Hex(value []byte) string {
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}

func marshalCoreMutationResult(profileID string) (json.RawMessage, *mutationRejection) {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" || len(profileID) > 256 {
		return nil, &mutationRejection{code: "internal", message: "mutation result has an invalid profile ID"}
	}
	encoded, err := json.Marshal(coreMutationResult{ProfileID: profileID})
	if err != nil {
		return nil, &mutationRejection{code: "internal", message: fmt.Sprintf("encode mutation result: %v", err)}
	}
	return encoded, nil
}

func decodeCoreMutationResult(raw json.RawMessage) (coreMutationResult, error) {
	if len(raw) == 0 || len(raw) > maxMutationResultBytes {
		return coreMutationResult{}, fmt.Errorf("must contain 1-%d bytes", maxMutationResultBytes)
	}
	var result coreMutationResult
	if err := decodeStrictJSON(raw, &result); err != nil {
		return coreMutationResult{}, err
	}
	if result.ProfileID == "" || strings.TrimSpace(result.ProfileID) != result.ProfileID || len(result.ProfileID) > 256 {
		return coreMutationResult{}, errors.New("profile_id is missing or invalid")
	}
	canonical, err := json.Marshal(result)
	if err != nil {
		return coreMutationResult{}, err
	}
	if !bytes.Equal(raw, canonical) {
		return coreMutationResult{}, errors.New("result is not canonical minimal JSON")
	}
	return result, nil
}

func validateCoreMutationResult(operation CoreMutationOperation, raw json.RawMessage) error {
	if operation == CoreMutationClearEnhancementTargetCache || operation == CoreMutationRestoreEnhancementTargetCache {
		_, err := DecodeRuntimeEnhancementTargetCacheMutationResult(raw)
		return err
	}
	if operation == CoreMutationConfirmEnhancementGrant || operation == CoreMutationRevokeEnhancementGrant {
		_, err := decodeEnhancementGrantMutationReceipt(raw)
		return err
	}
	if operation == CoreMutationApplyRuntimePersistentRepair || operation == CoreMutationRevokeRuntimePersistentRepair || operation == CoreMutationSetRuntimePersistentRepairEnabled {
		_, err := decodeRuntimePersistentRepairMutationReceipt(raw)
		return err
	}
	if operation == CoreMutationApplyRuntimeTemporaryTargetRoute || operation == CoreMutationRevokeRuntimeTemporaryTargetRoute {
		_, err := decodeRuntimeTemporaryTargetMutationReceipt(raw)
		return err
	}
	if operation == CoreMutationAdoptLegacyRoutingPolicyAuthority {
		_, err := DecodeRoutingPolicyAdoptionResult(raw)
		return err
	}
	result, err := decodeCoreMutationResult(raw)
	if err != nil {
		return err
	}
	if operation == CoreMutationClearRuntimeTargetEvidence {
		if result.ObservationOnly {
			if result.TargetClearEpoch != nil || !validConfigurationRevision(result.ObservationSourceSHA256) {
				return errors.New("ordinary clear result requires source CAS and no execution epoch")
			}
		} else if result.ObservationSourceSHA256 != "" || result.TargetClearEpoch == nil || *result.TargetClearEpoch == 0 {
			return errors.New("target clear result epoch is missing")
		}
	} else if result.TargetClearEpoch != nil || result.ObservationOnly || result.ObservationSourceSHA256 != "" {
		return errors.New("target clear result belongs to another operation")
	}
	if operation == CoreMutationSetRuntimeTargetTransferPaused {
		if result.TargetTransferControlRevision == nil || *result.TargetTransferControlRevision == 0 {
			return errors.New("transfer control result revision is missing")
		}
	} else if result.TargetTransferControlRevision != nil {
		return errors.New("transfer control result belongs to another operation")
	}
	if operation == CoreMutationSetSelectorGroupSelection {
		if result.SelectorControlRevision == nil || *result.SelectorControlRevision == 0 {
			return errors.New("selector override result revision is missing")
		}
	} else if result.SelectorControlRevision != nil {
		return errors.New("selector override result belongs to another operation")
	}
	return nil
}

func decodeStrictJSON(input []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values are not allowed")
		}
		return err
	}
	return nil
}

func validMutationListState(state string) bool {
	switch state {
	case MutationStateReserved,
		MutationStateRunning,
		MutationStateCommitted,
		MutationStateRejectedTerminal,
		MutationStateUnknown,
		MutationStateOutcomeEvicted,
		MutationStateExpired:
		return true
	default:
		return false
	}
}

func encodeMutationPageToken(
	item CoreMutationListItem,
	stateFilter string,
	snapshotVersion model.StateVersion,
	snapshotUnixMS int64,
	dedupeFloorUnixMS int64,
) (string, error) {
	encoded, err := json.Marshal(mutationPageCursor{
		CreatedUnixMS:     item.CreatedUnixMS,
		LogicalID:         item.LogicalID,
		StateFilter:       stateFilter,
		SnapshotVersion:   snapshotVersion,
		SnapshotUnixMS:    snapshotUnixMS,
		DedupeFloorUnixMS: dedupeFloorUnixMS,
	})
	if err != nil {
		return "", fmt.Errorf("mutation list: encode page token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func decodeMutationPageToken(token string) (*mutationPageCursor, error) {
	if token == "" {
		return nil, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) > 1024 {
		return nil, errors.New("mutation list: page_token is invalid")
	}
	var cursor mutationPageCursor
	if err := decodeStrictJSON(decoded, &cursor); err != nil {
		return nil, errors.New("mutation list: page_token is invalid")
	}
	created, _, err := parseMutationLogicalID(cursor.LogicalID)
	if err != nil || created != cursor.CreatedUnixMS {
		return nil, errors.New("mutation list: page_token is invalid")
	}
	if cursor.DedupeFloorUnixMS < 0 {
		return nil, errors.New("mutation list: page_token is invalid")
	}
	if err := cursor.SnapshotVersion.ValidateCommitted(); err != nil {
		return nil, errors.New("mutation list: page_token is invalid")
	}
	if cursor.SnapshotUnixMS <= 0 {
		return nil, errors.New("mutation list: page_token is invalid")
	}
	return &cursor, nil
}
