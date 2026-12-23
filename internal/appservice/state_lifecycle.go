package appservice

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrServiceClosed              = errors.New("appservice: state service is closed")
	ErrServiceReinitializing      = errors.New("appservice: state service is being reinitialized")
	errMissingRuntimeSaveBaseline = errors.New("state: pending runtime batch has no durable baseline")
)

type stateLifecycle uint8

const (
	stateLifecycleOpen stateLifecycle = iota
	stateLifecycleFrozen
	stateLifecycleClosed
)

// Flush synchronously absorbs a pending runtime batch and reports any deferred
// persistence outcome. A previous uncertain directory sync is retried before
// Flush returns, while the original deferred error is still delivered once.
func (s *Service) Flush(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	switch store.lifecycle {
	case stateLifecycleClosed:
		return ErrServiceClosed
	case stateLifecycleFrozen:
		return ErrServiceReinitializing
	default:
		return store.flushLocked()
	}
}

// Close is idempotent. It only transitions to closed after pending state has
// been flushed successfully. A flush failure leaves the service open so callers
// can inspect the error and retry. Once the flush succeeds, the service fails
// closed even if releasing an underlying persistence resource reports an error.
func (s *Service) Close() error {
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	switch store.lifecycle {
	case stateLifecycleClosed:
		s.profileCatalogSnapshots.clear()
		s.runtimePages.clear()
		return nil
	case stateLifecycleFrozen:
		return ErrServiceReinitializing
	}
	authorityMutation := beginRuntimeEnhancementAuthorityMutationLocked(store)
	defer endRuntimeEnhancementAuthorityMutationLocked(store, authorityMutation)
	if err := store.flushLocked(); err != nil {
		return err
	}
	store.clearProfileExportLocked()
	store.lifecycle = stateLifecycleClosed
	var closeErr error
	if store.runtimeHistory != nil {
		closeErr = store.runtimeHistory.Close()
	}
	s.profileCatalogSnapshots.clear()
	s.runtimePages.clear()
	return closeErr
}

func (s *stateStore) ensureWritableLocked() error {
	switch s.lifecycle {
	case stateLifecycleClosed:
		return ErrServiceClosed
	case stateLifecycleFrozen:
		return ErrServiceReinitializing
	}
	if s.runtimeSavePending && s.runtimeSaveBaseline == nil {
		return errMissingRuntimeSaveBaseline
	}
	return nil
}

func (s *stateStore) flushLocked() error {
	deferredErr := s.takeRuntimeSaveErrorLocked()
	flushErr := s.flushPendingRuntimeSaveLocked()

	// A replaced-but-uncertain snapshot is complete and installed, but a fresh
	// generation is committed to establish directory durability before shutdown
	// or replacement. The initial error remains observable to the caller.
	var durabilityErr error
	if s.backend != nil && s.durabilityUncertain {
		durabilityErr = s.writeLocked()
	}
	var priorErr error
	if s.coreState != nil {
		priorErr = s.coreState.flushSpeedPriorUse()
	}
	return errors.Join(deferredErr, flushErr, durabilityErr, priorErr)
}

func (s *stateStore) flushPendingRuntimeSaveLocked() error {
	defer publishRuntimeEnhancementAuthorityLocked(s)
	if s.runtimeSavePending && s.runtimeSaveBaseline == nil {
		return errMissingRuntimeSaveBaseline
	}
	if s.runtimeSaveTimer != nil {
		s.runtimeSaveTimer.Stop()
		s.runtimeSaveTimer = nil
	}
	if !s.runtimeSavePending {
		return nil
	}
	evidenceMutation := beginRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(s)
	defer endRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(s, evidenceMutation)
	// Compare the actual deferred candidate before dropping its committed
	// baseline. A runtime-only batch keeps the head usable; an unexpected
	// authority delta must remain unavailable through any write and rollback.
	authorityMutation := beginRuntimeEnhancementAuthorityCandidateMutationLocked(s)
	defer endRuntimeEnhancementAuthorityMutationLocked(s, authorityMutation)
	s.runtimeSavePending = false
	baseline := s.runtimeSaveBaseline
	s.runtimeSaveBaseline = nil
	s.runtimeSaveBaselineSharedBusiness = false
	err := s.writeLockedFrom(baseline)
	if err != nil && !persistenceWasInstalled(err) && baseline != nil {
		s.state = *baseline
	}
	if err == nil || persistenceWasInstalled(err) {
		s.lastRuntimeSaveAt = time.Now()
	}
	return err
}

func (s *stateStore) flushRuntimeSave() {
	s.mu.Lock()
	s.mu.label(writerTelemetry)
	defer s.mu.Unlock()
	err := s.flushPendingRuntimeSaveLocked()
	if err != nil {
		s.runtimeSaveErr = errors.Join(s.runtimeSaveErr, err)
	}
}

// freezeForReplacement establishes a quiescent persistence point before a new
// store is loaded. Existing callers holding the old Service may still read its
// final snapshot, but all later mutations fail until the freeze is rolled back
// or the store is permanently closed.
func (s *stateStore) freezeForReplacement() (wasClosed bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch s.lifecycle {
	case stateLifecycleClosed:
		return true, nil
	case stateLifecycleFrozen:
		return false, ErrServiceReinitializing
	}
	authorityMutation := beginRuntimeEnhancementAuthorityMutationLocked(s)
	defer endRuntimeEnhancementAuthorityMutationLocked(s, authorityMutation)
	if err := s.flushLocked(); err != nil {
		return false, err
	}
	s.lifecycle = stateLifecycleFrozen
	return false, nil
}

func (s *stateStore) thawReplacement(wasClosed bool) {
	if wasClosed {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lifecycle == stateLifecycleFrozen {
		authorityMutation := beginRuntimeEnhancementAuthorityMutationLocked(s)
		defer endRuntimeEnhancementAuthorityMutationLocked(s, authorityMutation)
		s.lifecycle = stateLifecycleOpen
	}
}

func (s *stateStore) finishReplacement() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lifecycle == stateLifecycleFrozen {
		authorityMutation := beginRuntimeEnhancementAuthorityMutationLocked(s)
		defer endRuntimeEnhancementAuthorityMutationLocked(s, authorityMutation)
		s.lifecycle = stateLifecycleClosed
		// The replacement is already loaded and authoritative. Closing an old
		// handle is best-effort here: surfacing a cleanup error after publishing
		// the replacement would falsely imply that initialization did not occur.
		if s.runtimeHistory != nil {
			_ = s.runtimeHistory.Close()
		}
	}
}

// replaceDefaultStoreLocked is called with defaultState held. Freezing the old
// store before loading the new snapshot prevents a same-directory initialize
// from installing a stale view while a caller still owns the old Service.
func replaceDefaultStoreLocked(old *Service, dataDir string) error {
	oldStore := old.stateStore()
	wasClosed, err := oldStore.freezeForReplacement()
	if err != nil {
		return fmt.Errorf("initialize: flush current state: %w", err)
	}
	store, err := newFileStore(dataDir)
	if err != nil {
		oldStore.thawReplacement(wasClosed)
		return err
	}
	oldStore.finishReplacement()
	defaultState.service = newServiceWithStore(store)
	return nil
}
