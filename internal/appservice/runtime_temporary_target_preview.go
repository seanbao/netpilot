package appservice

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const runtimeTemporaryTargetPreviewLimit = 32

var ErrRuntimeTemporaryTargetRoutePreview = errors.New("temporary target route: preview expired or must be reviewed again")

type RuntimeTemporaryTargetRoutePreviewRequest struct {
	Context                          RuntimeTemporaryTargetRouteContextRequest
	ExpectedSlotRevision             string
	SelectedPath                     *model.PathRef
	DurationSeconds                  uint32
	VerifiedComparisonIdentitySHA256 string
	SelectedCandidateReference       string
	ComparisonReference              string
}

type RuntimeTemporaryTargetRoutePreview struct {
	Scoped                  *RuntimeTemporaryTargetScopedContext
	ProfileID               string
	SourceStateVersion      model.StateVersion
	SlotRevision            string
	Authority               routing.TemporaryTargetRouteAuthority
	MatchScope              routing.TemporaryTargetMatchScope
	Candidates              []routing.BoundPathRef
	SelectedPath            *routing.BoundPathRef
	DurationSeconds         uint32
	PreviewID               string
	PreviewSHA256           string
	ValidUntilUnixMS        int64
	ReplacesRecordID        string
	ReplacesRecordRevision  uint64
	AppliesToNewConnections bool
}

// This capability is process-local and contains its trusted source reader.
// Restart never restores a review lease; a reserved mutation with a lost lease
// must settle as a rejection instead of silently choosing a replacement route.
type runtimeTemporaryTargetPreviewLease struct {
	Scoped                   *runtimeTemporaryTargetScopedPreviewLease
	Preview                  RuntimeTemporaryTargetRoutePreview
	Request                  RuntimeTemporaryTargetRouteContextRequest
	Reader                   RuntimeTemporaryTargetRouteAuthorityReader
	NativeAuthority          RuntimeTemporaryTargetRouteNativeAuthority
	CreatedAtUnixMS          int64
	ComparisonIdentitySHA256 string
}

type RuntimeTemporaryTargetRouteReadRequest struct {
	ProfileID string
	Target    *routing.TargetIdentity
	RecordID  string
}

type RuntimeTemporaryTargetRouteReadResult struct {
	RecordSlotRevisions      map[string]string
	ExecutionStatuses        map[string]RuntimeTemporaryTargetExecutionStatus
	EmptySlotExecutionStatus *RuntimeTemporaryTargetExecutionStatus
	ProfileID                string
	SourceStateVersion       model.StateVersion
	ConfigurationRevision    string
	SlotRevision             string
	Records                  []RuntimeTemporaryTargetRouteStoredRecord
	Epoch                    uint64
	ObservedAtUnixMS         int64
	Complete                 bool
}

func runtimeTemporaryTargetClockLocked(store *stateStore, now int64) error {
	floor := store.runtimeTemporaryTargetClockUnixMS.Load()
	if value := store.state.RuntimeTemporaryTargetRoutes; value != nil {
		floor = max(floor, value.ClockUnixMS)
	}
	if now <= 0 || now < floor {
		return routing.ErrTargetEvidenceClock
	}
	store.runtimeTemporaryTargetClockUnixMS.Store(now)
	return nil
}

func (s *Service) ReadRuntimeTemporaryTargetRoute(ctx context.Context, req RuntimeTemporaryTargetRouteReadRequest) (RuntimeTemporaryTargetRouteReadResult, error) {
	return s.readRuntimeTemporaryTargetRoute(ctx, req, time.Now)
}

func (s *Service) readRuntimeTemporaryTargetRoute(ctx context.Context, req RuntimeTemporaryTargetRouteReadRequest, clock func() time.Time) (RuntimeTemporaryTargetRouteReadResult, error) {
	return s.readRuntimeTemporaryTargetRouteWithExecution(ctx, req, clock, nil)
}

func (s *Service) ReadRuntimeTemporaryTargetRouteWithExecution(ctx context.Context, req RuntimeTemporaryTargetRouteReadRequest, reader RuntimeTemporaryTargetExecutionReader) (RuntimeTemporaryTargetRouteReadResult, error) {
	return s.readRuntimeTemporaryTargetRouteWithExecution(ctx, req, time.Now, reader)
}

func (s *Service) readRuntimeTemporaryTargetRouteWithExecution(ctx context.Context, req RuntimeTemporaryTargetRouteReadRequest, clock func() time.Time, reader RuntimeTemporaryTargetExecutionReader) (RuntimeTemporaryTargetRouteReadResult, error) {
	var zero RuntimeTemporaryTargetRouteReadResult
	if !runtimeCatalogBoundedText(req.ProfileID, 128) || req.Target != nil && req.RecordID != "" ||
		req.RecordID != "" && !runtimeCatalogBoundedText(req.RecordID, 64) {
		return zero, ErrRuntimeTemporaryTargetRouteObservation
	}
	if req.Target != nil {
		if err := routing.ValidateTemporaryTargetMatchScope(routing.TemporaryTargetMatchScope{ExactTarget: req.Target}); err != nil {
			return zero, err
		}
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	now := clock().UnixMilli()
	if err := runtimeTemporaryTargetClockLocked(store, now); err != nil {
		return zero, err
	}
	if err := reconcileRuntimeTemporaryTargetExpiryLocked(store, now); err != nil {
		return zero, err
	}
	if err := reconcileRuntimeTemporaryTargetScopedGrantStateLocked(store, now); err != nil {
		return zero, err
	}
	revision, err := profileConfigurationRevision(store.state, req.ProfileID, store.version.Lineage)
	if err != nil {
		return zero, err
	}
	result := RuntimeTemporaryTargetRouteReadResult{ProfileID: req.ProfileID, SourceStateVersion: store.versionLocked(), ConfigurationRevision: revision,
		Epoch: 1, ObservedAtUnixMS: now, Complete: true, Records: []RuntimeTemporaryTargetRouteStoredRecord{}, RecordSlotRevisions: map[string]string{}}
	if req.Target != nil {
		result.SlotRevision = runtimeTemporaryTargetSlotRevision(store.state.RuntimeTemporaryTargetRoutes, store.version.Lineage, req.ProfileID, *req.Target)
	}
	value := cloneRuntimeTemporaryTargetRoutes(store.state.RuntimeTemporaryTargetRoutes)
	if value != nil {
		result.Epoch = value.Epoch
		for _, stored := range value.Records {
			if temporaryStoredProfileID(stored) == req.ProfileID && (req.RecordID == "" || req.RecordID == temporaryStoredRecordID(stored)) &&
				(req.Target == nil || *req.Target == temporaryStoredTarget(stored)) {
				result.Records = append(result.Records, stored)
				result.RecordSlotRevisions[temporaryStoredRecordID(stored)] = runtimeTemporaryTargetSlotRevision(value, store.version.Lineage, req.ProfileID, temporaryStoredTarget(stored))
			}
		}
	}
	observeRuntimeTemporaryTargetExecutionLocked(ctx, store, req, &result, reader, clock)
	return result, nil
}

func reconcileRuntimeTemporaryTargetExpiryLocked(store *stateStore, now int64) error {
	value := cloneRuntimeTemporaryTargetRoutes(store.state.RuntimeTemporaryTargetRoutes)
	if value == nil {
		return nil
	}
	changed := false
	for i, item := range value.Records {
		if item.State == RuntimeTemporaryTargetActive && temporaryStoredExpiresAt(item) <= now {
			if err := terminateRuntimeTemporaryTargetRecord(value, i, RuntimeTemporaryTargetExpired, now); err != nil {
				return err
			}
			changed = true
		}
	}
	if !changed {
		return nil
	}
	pruneRuntimeTemporaryTargetHistory(value)
	return store.mutateAndSaveLocked(func() { store.state.RuntimeTemporaryTargetRoutes = value })
}

func (s *Service) PreviewRuntimeTemporaryTargetRoute(ctx context.Context, req RuntimeTemporaryTargetRoutePreviewRequest,
	reader RuntimeTemporaryTargetRouteAuthorityReader) (RuntimeTemporaryTargetRoutePreview, error) {
	return s.previewRuntimeTemporaryTargetRoute(ctx, req, reader, time.Now)
}

func (s *Service) previewRuntimeTemporaryTargetRoute(ctx context.Context, req RuntimeTemporaryTargetRoutePreviewRequest,
	reader RuntimeTemporaryTargetRouteAuthorityReader, clock func() time.Time) (RuntimeTemporaryTargetRoutePreview, error) {
	var zero RuntimeTemporaryTargetRoutePreview
	if req.Context.Scoped != nil || req.SelectedCandidateReference != "" || req.ComparisonReference != "" {
		return zero, ErrRuntimeTemporaryTargetRouteObservation
	}
	if req.VerifiedComparisonIdentitySHA256 != "" && (!validConfigurationRevision(req.VerifiedComparisonIdentitySHA256) || req.SelectedPath == nil) {
		return zero, ErrRuntimeTemporaryTargetRouteObservation
	}
	lifetime, err := routing.TemporaryTargetRouteLifetimeMS(req.DurationSeconds)
	if err != nil || !validConfigurationRevision(req.ExpectedSlotRevision) {
		return zero, ErrRuntimeTemporaryTargetRoutePreview
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	now := clock().UnixMilli()
	if err := runtimeTemporaryTargetClockLocked(store, now); err != nil {
		return zero, err
	}
	resolved, err := resolveRuntimeTemporaryTargetRouteContextLocked(ctx, store, req.Context, reader, clock)
	if err != nil {
		return zero, err
	}
	slot := runtimeTemporaryTargetSlotRevision(store.state.RuntimeTemporaryTargetRoutes, store.version.Lineage, req.Context.ProfileID, req.Context.Observation.Target)
	if slot != req.ExpectedSlotRevision {
		return zero, ErrRuntimeTemporaryTargetRouteConflict
	}
	result := RuntimeTemporaryTargetRoutePreview{ProfileID: req.Context.ProfileID, SourceStateVersion: resolved.SourceStateVersion, SlotRevision: slot,
		Authority: resolved.Authority, MatchScope: resolved.MatchScope, Candidates: resolved.AllowedCandidates,
		DurationSeconds: uint32(lifetime / 1000), AppliesToNewConnections: true}
	if value := store.state.RuntimeTemporaryTargetRoutes; value != nil {
		for _, item := range value.Records {
			if item.State == RuntimeTemporaryTargetActive && item.Record.Authority.Source.Profile.ID == req.Context.ProfileID && item.SourceObservation.Target == req.Context.Observation.Target {
				result.ReplacesRecordID, result.ReplacesRecordRevision = item.Record.RecordID, item.Revision
			}
		}
	}
	if req.SelectedPath == nil {
		return result, nil
	}
	for _, path := range result.Candidates {
		if string(path.Type) == req.SelectedPath.Type && path.Name == req.SelectedPath.Name {
			selected := path
			result.SelectedPath = &selected
			break
		}
	}
	if result.SelectedPath == nil {
		return zero, routing.ErrNoCandidateScope
	}
	if req.VerifiedComparisonIdentitySHA256 != "" {
		if err := joinRuntimeTargetComparisonLocked(ctx, store, &resolved, req.VerifiedComparisonIdentitySHA256, *result.SelectedPath, reader, clock); err != nil {
			return zero, err
		}
		result.MatchScope = resolved.MatchScope
	}
	if result.ReplacesRecordID == "" && runtimeTemporaryTargetActiveCount(store.state.RuntimeTemporaryTargetRoutes) >= runtimeTemporaryTargetActiveLimit {
		return zero, ErrRuntimeTemporaryTargetRouteCapacity
	}
	completed := clock().UnixMilli()
	if err := runtimeTemporaryTargetClockLocked(store, completed); err != nil {
		return zero, err
	}
	for id, lease := range store.runtimeTemporaryTargetPreviews {
		if completed >= lease.Preview.ValidUntilUnixMS {
			delete(store.runtimeTemporaryTargetPreviews, id)
		}
	}
	if len(store.runtimeTemporaryTargetPreviews) >= runtimeTemporaryTargetPreviewLimit {
		return zero, ErrRuntimeTemporaryTargetRouteCapacity
	}
	result.ValidUntilUnixMS = min(now+30_000, resolved.SourceValidUntilUnixMS)
	if completed >= result.ValidUntilUnixMS {
		return zero, ErrRuntimeTemporaryTargetRoutePreview
	}
	id, err := freshRuntimeTemporaryTargetID("ttrp1:")
	if err != nil {
		return zero, err
	}
	result.PreviewID = id
	encoded, err := json.Marshal(result)
	if err != nil {
		return zero, err
	}
	digest := sha256.Sum256(encoded)
	result.PreviewSHA256 = "sha256:" + hex.EncodeToString(digest[:])
	if store.runtimeTemporaryTargetPreviews == nil {
		store.runtimeTemporaryTargetPreviews = map[string]runtimeTemporaryTargetPreviewLease{}
	}
	// Detach every caller-owned pointer/slice from the retained review lease.
	encoded, _ = json.Marshal(result)
	var retained RuntimeTemporaryTargetRoutePreview
	if err := json.Unmarshal(encoded, &retained); err != nil {
		return zero, err
	}
	store.runtimeTemporaryTargetPreviews[id] = runtimeTemporaryTargetPreviewLease{Preview: retained, Request: req.Context, Reader: reader,
		NativeAuthority: resolved.NativeAuthority, CreatedAtUnixMS: completed, ComparisonIdentitySHA256: req.VerifiedComparisonIdentitySHA256}
	return result, nil
}

func runtimeTemporaryTargetActiveCount(value *runtimeTemporaryTargetRouteState) int {
	if value == nil {
		return 0
	}
	count := 0
	for _, item := range value.Records {
		if item.State == RuntimeTemporaryTargetActive {
			count++
		}
	}
	return count
}

func freshRuntimeTemporaryTargetID(prefix string) (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(value[:]), nil
}
