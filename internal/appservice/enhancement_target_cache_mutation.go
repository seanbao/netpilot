package appservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

const (
	CoreMutationClearEnhancementTargetCache   CoreMutationOperation = "clear_enhancement_target_cache"
	CoreMutationRestoreEnhancementTargetCache CoreMutationOperation = "restore_enhancement_target_cache"
)

// Commands contain only current CAS references, never evidence, permissions,
// desired records, private anchors, or a caller-supplied source clock.
type ClearRuntimeEnhancementTargetCacheMutationRequest struct {
	All                   *struct{}               `json:"all,omitempty"`
	ExpectedCacheRevision string                  `json:"expected_cache_revision"`
	ProfileID             string                  `json:"profile_id"`
	Target                *routing.TargetIdentity `json:"target,omitempty"`
}
type RestoreRuntimeEnhancementTargetCacheMutationRequest struct {
	ExpectedCacheRevision string `json:"expected_cache_revision"`
	ProfileID             string `json:"profile_id"`
	SnapshotID            string `json:"snapshot_id"`
}
type RuntimeEnhancementTargetCacheMutationReceipt struct {
	AffectedTargets uint32 `json:"affected_targets"`
	ProfileID       string `json:"profile_id"`
	SnapshotID      string `json:"snapshot_id,omitempty"`
}

func DecodeRuntimeEnhancementTargetCacheMutationResult(raw json.RawMessage) (RuntimeEnhancementTargetCacheMutationReceipt, error) {
	var result RuntimeEnhancementTargetCacheMutationReceipt
	if err := decodeStrictJSON(raw, &result); err != nil {
		return result, err
	}
	if !runtimeCatalogBoundedText(result.ProfileID, 256) || result.AffectedTargets > maxRuntimeEnhancementTargetPairs || result.SnapshotID != "" && !validConfigurationRevision(result.SnapshotID) || result.AffectedTargets != 0 && result.SnapshotID == "" {
		return result, ErrRuntimeEnhancementTargetLearning
	}
	canonical, err := json.Marshal(result)
	if err != nil || !bytes.Equal(canonical, raw) {
		return result, ErrRuntimeEnhancementTargetLearning
	}
	return result, nil
}

type runtimeEnhancementTargetCacheMutation struct {
	cache     *runtimeEnhancementTargetLearningStore
	next      *runtimeEnhancementTargetLearningView
	persisted *runtimeEnhancementTargetCacheState
	logicalID string
	savedAuth map[string]map[runtimeEnhancementLearningKey]bool
}

func runtimeEnhancementTargetCacheRevision(v *runtimeEnhancementTargetCacheState) string {
	b, _ := json.Marshal(v)
	return "sha256:" + sha256Hex(b)
}
func canonicalRuntimeEnhancementTargetCacheMutationPayload(operation CoreMutationOperation, raw json.RawMessage) (json.RawMessage, any, bool, error) {
	var payload any
	switch operation {
	case CoreMutationClearEnhancementTargetCache:
		var p ClearRuntimeEnhancementTargetCacheMutationRequest
		if err := decodeStrictJSON(raw, &p); err != nil {
			return nil, nil, true, err
		}
		if (p.All == nil) == (p.Target == nil) || !validConfigurationRevision(p.ExpectedCacheRevision) || !runtimeCatalogBoundedText(p.ProfileID, 256) || p.Target != nil && routing.ValidateTargetIdentity(*p.Target) != nil {
			return nil, nil, true, ErrRuntimeEnhancementTargetLearning
		}
		payload = p
	case CoreMutationRestoreEnhancementTargetCache:
		var p RestoreRuntimeEnhancementTargetCacheMutationRequest
		if err := decodeStrictJSON(raw, &p); err != nil {
			return nil, nil, true, err
		}
		if !validConfigurationRevision(p.ExpectedCacheRevision) || !validConfigurationRevision(p.SnapshotID) || !runtimeCatalogBoundedText(p.ProfileID, 256) {
			return nil, nil, true, ErrRuntimeEnhancementTargetLearning
		}
		payload = p
	default:
		return nil, nil, false, nil
	}
	canonicalPayload := payload
	if p, ok := payload.(ClearRuntimeEnhancementTargetCacheMutationRequest); ok {
		// The unique protobuf/Android fingerprint contract recursively sorts
		// map keys. TargetIdentity's storage struct order is unrelated and must
		// not make a normal exact-target command unexecutable.
		fields := map[string]any{"expected_cache_revision": p.ExpectedCacheRevision, "profile_id": p.ProfileID}
		if p.All != nil {
			fields["all"] = struct{}{}
		} else {
			fields["target"] = map[string]any{"family": p.Target.Family, "kind": p.Target.Kind, "port": p.Target.Port, "protocol": p.Target.Protocol, "value": p.Target.Value}
		}
		canonicalPayload = fields
	}
	canonical, err := json.Marshal(canonicalPayload)
	if err == nil && !bytes.Equal(canonical, raw) {
		err = errors.New("scoped cache command must use the exact current canonical fields")
	}
	return canonical, payload, true, err
}

// ExecuteCoreMutation holds Core.mu. Ingest takes cache.mu then only TryLocks
// Core.mu, so acquiring this bounded writer cannot deadlock with an ingestion.
// The caller must defer finishRuntimeEnhancementTargetCacheMutationLocked
// until after its complete business+journal terminal commit.
func (s *Service) applyRuntimeEnhancementTargetCacheMutation(ctx context.Context, state *stateFile, validated validatedCoreMutation, now time.Time) (json.RawMessage, *mutationRejection, bool) {
	var req RuntimeEnhancementTargetCacheRequest
	var expected string
	restore := false
	switch p := validated.typedPayload.(type) {
	case ClearRuntimeEnhancementTargetCacheMutationRequest:
		req.ProfileID, req.Target, expected = p.ProfileID, p.Target, p.ExpectedCacheRevision
	case RestoreRuntimeEnhancementTargetCacheMutationRequest:
		req.ProfileID, req.SnapshotID, expected, restore = p.ProfileID, p.SnapshotID, p.ExpectedCacheRevision, true
	default:
		return nil, nil, false
	}
	reject := func(err error) (json.RawMessage, *mutationRejection, bool) {
		return nil, &mutationRejection{code: "conflict", message: err.Error()}, true
	}
	store := s.stateStore()
	req.NowUnixMS = now.UnixMilli()
	if ctx == nil || ctx.Err() != nil || store.scopedEnhancementCacheMutation != nil || expected != runtimeEnhancementTargetCacheRevision(state.RuntimeScopedTargetCache) {
		return reject(ErrRuntimeEnhancementTargetLearning)
	}
	if err := validRuntimeEnhancementTargetCacheRequest(store, req); err != nil {
		return reject(err)
	}
	cache := store.scopedEnhancementLearning
	if cache == nil {
		cache = newRuntimeEnhancementTargetLearningStore(state.RuntimeScopedTargetCache)
		store.scopedEnhancementLearning = cache
	}
	if !cache.mu.TryLock() {
		return reject(context.DeadlineExceeded)
	}
	previous := cache.view.Load()
	if previous == nil {
		previous = &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{}}
	}
	next := newRuntimeEnhancementTargetLearningStore(runtimeEnhancementTargetCacheStateFromView(previous)).view.Load()
	next.observedAt = req.NowUnixMS
	for key, entry := range previous.entries {
		// This same-process view already owns the exact immutable record and
		// private receipts. Raw deserialization must not discard unrelated
		// response/setup priors, chain fences or spent comparison custody.
		// Restored saved records below still use the inert raw-history path.
		next.entries[key] = entry
	}
	persisted := cloneRuntimeEnhancementTargetCacheState(state.RuntimeScopedTargetCache)
	var saved *runtimeEnhancementTargetCacheSaved
	if persisted != nil {
		saved = persisted.Saved
	}
	savedAuth := cache.savedAuthenticated
	receipt := RuntimeEnhancementTargetCacheMutationReceipt{ProfileID: req.ProfileID}
	changedTargets := map[routing.TargetIdentity]bool{}
	if restore {
		if saved == nil || saved.ProfileID != req.ProfileID || saved.ID != req.SnapshotID || saved.ValidUntilUnixMS <= req.NowUnixMS {
			cache.mu.Unlock()
			return reject(errors.New("scoped cache: saved facts unavailable or expired"))
		}
		for _, stored := range saved.Entries {
			if scopedCacheDiagnosticUntil(stored) <= req.NowUnixMS {
				continue
			}
			if _, exists := next.entries[stored.Key]; exists {
				continue // no downgrade of newer post-clear evidence or cooling
			}
			entry := runtimeEnhancementTargetLearningEntry{passiveQualification: stored.PassiveQualification, candidates: stored.Candidates, paths: stored.Snapshot.Paths, snapshot: stored.Snapshot, lastUsed: stored.LastUsedUnixMS, nativeAuthenticated: cache.savedAuthenticated[req.SnapshotID][stored.Key], udpTransfer: cloneUDPTransferLedger(stored.UDPTransfer), transfer: cloneScopedTransferState(stored.Transfer), adoptions: cloneScopedAdoptions(stored.Adoptions), datagramAttempts: cloneScopedDatagramAttempts(stored.DatagramAttempts), datagramAttemptsTruncated: stored.DatagramAttemptsTruncated}
			if !entry.nativeAuthenticated {
				entry.nativeAuthenticationOrigin = nativeAuthenticationRawLoad
			}
			encoded, _ := json.Marshal(stored.Key)
			entry.order = string(encoded)
			next.entries[stored.Key] = entry
			changedTargets[stored.Key.Target] = true
		}
		receipt.SnapshotID = req.SnapshotID
	} else {
		captured := &runtimeEnhancementTargetCacheSaved{ProfileID: req.ProfileID}
		auth := map[runtimeEnhancementLearningKey]bool{}
		for key, entry := range previous.entries {
			if key.Scope.ProfileID == req.ProfileID && (req.Target == nil || key.Target == *req.Target) {
				captured.Entries = append(captured.Entries, runtimeEnhancementTargetCacheStoredEntry{PassiveQualification: entry.passiveQualification, Key: key, Candidates: entry.candidates, Snapshot: entry.snapshot, LastUsedUnixMS: entry.lastUsed, UDPTransfer: entry.udpTransfer, Transfer: entry.transfer, Adoptions: cloneScopedAdoptions(entry.adoptions), DatagramAttempts: cloneScopedDatagramAttempts(entry.datagramAttempts), DatagramAttemptsTruncated: entry.datagramAttemptsTruncated})
				captured.ValidUntilUnixMS = max(captured.ValidUntilUnixMS, scopedCacheDiagnosticUntil(captured.Entries[len(captured.Entries)-1]))
				auth[key] = entry.nativeAuthenticated
				delete(next.entries, key)
				changedTargets[key.Target] = true
			}
		}
		barrier := runtimeEnhancementTargetClearBarrier{ProfileID: req.ProfileID, ClearedAtUnixMS: req.NowUnixMS}
		if req.Target != nil {
			barrier.Target = *req.Target
		}
		replaced := false
		for i, old := range next.barriers {
			if old.ProfileID == barrier.ProfileID && old.Target == barrier.Target {
				next.barriers[i], replaced = barrier, true
				break
			}
		}
		if !replaced {
			if len(next.barriers) >= 256 {
				cache.mu.Unlock()
				return reject(errors.New("scoped cache clear barrier capacity"))
			}
			next.barriers = append(next.barriers, barrier)
		}
		if len(captured.Entries) != 0 {
			sort.Slice(captured.Entries, func(i, j int) bool {
				a, _ := json.Marshal(captured.Entries[i].Key)
				b, _ := json.Marshal(captured.Entries[j].Key)
				return string(a) < string(b)
			})
			encoded, _ := json.Marshal(captured)
			captured.ID = "sha256:" + sha256Hex(encoded)
			saved, receipt.SnapshotID = captured, captured.ID
			savedAuth = map[string]map[runtimeEnhancementLearningKey]bool{captured.ID: auth}
		}
	}
	receipt.AffectedTargets = uint32(len(changedTargets))
	pruneEnhancementLearningView(next, req.NowUnixMS)
	persisted = runtimeEnhancementTargetCacheStateFromView(next)
	persisted.Saved = saved
	state.RuntimeScopedTargetCache = persisted
	invalidateRuntimeEnhancementTargetDeletedProfiles(state)
	if err := validateRuntimeEnhancementTargetCacheState(state); err != nil {
		cache.mu.Unlock()
		return reject(err)
	}
	result, err := json.Marshal(receipt)
	if err != nil {
		cache.mu.Unlock()
		return reject(err)
	}
	store.scopedEnhancementCacheMutation = &runtimeEnhancementTargetCacheMutation{cache: cache, next: next, persisted: persisted, logicalID: validated.request.LogicalID, savedAuth: savedAuth}
	return result, nil, true
}

// This runs while Core.mu is still held. Rejected/expired/uninstalled outcomes
// publish no cache mutation. Uncertain installed history remains diagnostic
// and cannot reconstruct authenticated health. Terminal replay never enters it.
func finishRuntimeEnhancementTargetCacheMutationLocked(store *stateStore) {
	tx := store.scopedEnhancementCacheMutation
	if tx == nil {
		return
	}
	store.scopedEnhancementCacheMutation = nil
	defer tx.cache.mu.Unlock()
	record := store.state.MutationJournal[tx.logicalID]
	if record.State != MutationStateCommitted || !reflect.DeepEqual(store.state.RuntimeScopedTargetCache, tx.persisted) {
		return
	}
	if store.durabilityUncertain {
		for key, entry := range tx.next.entries {
			entry.nativeAuthenticated = false
			entry.completedPassive = nil
			entry.nativeAuthenticationOrigin = nativeAuthenticationUncertainPersist
			tx.next.entries[key] = entry
		}
		tx.savedAuth = nil
	}
	tx.cache.savedAuthenticated = tx.savedAuth
	tx.cache.view.Store(tx.next)
}
