package appservice

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

var (
	ErrDecisionCacheExpiryReconciliationRequired = errors.New("decision cache expiry requires reconciliation")
	// ErrDecisionCacheExpiryPersistence marks both pre-install persistence
	// failures and installed-but-durability-uncertain commits. Retrying the
	// Core-clocked maintenance request is safe and required in both cases.
	ErrDecisionCacheExpiryPersistence = errors.New("decision cache expiry persistence failed")
)

type DecisionCacheExpiryReconciliationRequiredError struct {
	ProfileID             string
	EvaluationUnixSeconds int64
	ExpiredCount          int
}

func (e *DecisionCacheExpiryReconciliationRequiredError) Error() string {
	return fmt.Sprintf(
		"%v: profile %q has %d expired entries at %d",
		ErrDecisionCacheExpiryReconciliationRequired,
		e.ProfileID,
		e.ExpiredCount,
		e.EvaluationUnixSeconds,
	)
}

func (e *DecisionCacheExpiryReconciliationRequiredError) Unwrap() error {
	return ErrDecisionCacheExpiryReconciliationRequired
}

func (e *DecisionCacheExpiryReconciliationRequiredError) Retryable() bool {
	return true
}

// ReconcileExpiredDecisionCaches turns wall-clock expiry into an explicit Core
// transaction. It never lets a read or compiler silently relabel time-dependent
// bytes with an unchanged StateVersion.
func (s *Service) ReconcileExpiredDecisionCaches(
	ctx context.Context,
	req model.ReconcileExpiredDecisionCachesRequest,
) (*model.ReconcileExpiredDecisionCachesResult, error) {
	return s.reconcileExpiredDecisionCachesAt(ctx, req, time.Now())
}

// reconcileExpiredDecisionCachesAt is the deterministic test/host boundary.
// Production callers must use ReconcileExpiredDecisionCaches so supplied input
// cannot choose Core's expiry clock.
func (s *Service) reconcileExpiredDecisionCachesAt(
	ctx context.Context,
	req model.ReconcileExpiredDecisionCachesRequest,
	now time.Time,
) (*model.ReconcileExpiredDecisionCachesResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	nowUnixSeconds := now.Unix()
	if nowUnixSeconds <= 0 {
		return nil, fmt.Errorf("reconcile expired decision caches: clock is invalid")
	}
	profileID := strings.TrimSpace(req.ProfileID)
	if profileID == "" || profileID != req.ProfileID {
		return nil, fmt.Errorf("reconcile expired decision caches: profile_id is required")
	}

	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, ok := store.state.Profiles[profileID]; !ok {
		return nil, fmt.Errorf("%w: profile %q", ErrProfileNotFound, profileID)
	}

	// Pending sample batches belong to an earlier logical transaction. Absorb
	// them first so expiry never commits against or rolls back over a deferred
	// baseline. flushLocked also surfaces and repairs replaced-but-uncertain
	// directory durability according to the ordinary Service contract.
	if err := store.flushLocked(); err != nil {
		return nil, fmt.Errorf(
			"%w: reconcile expired decision caches: flush pending runtime state: %w",
			ErrDecisionCacheExpiryPersistence,
			err,
		)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	expiredCount := 0
	err := store.mutateAndSaveIfChangedLocked(func() bool {
		caches := store.state.DecisionCache[profileID]
		if len(caches) == 0 {
			return false
		}
		retained := make([]model.DecisionCache, 0, len(caches))
		expired := make([]model.DecisionCache, 0, len(caches))
		for _, cache := range caches {
			if cache.ExpiresAt <= 0 || cache.ExpiresAt > nowUnixSeconds {
				retained = append(retained, cache)
				continue
			}
			expiredCount++
			expired = append(expired, cache)
			appendRuntimeChangeLockedAt(store, profileID, model.RuntimeChange{
				Kind:           "decision_cache",
				Action:         "expire",
				TargetID:       cache.ID,
				MatchKind:      cache.MatchKind,
				MatchValue:     cache.MatchValue,
				SelectedPath:   runtimeChangePathLabel(cache.SelectedPath),
				Summary:        fmt.Sprintf("expired_path=%s", runtimeChangePathLabel(cache.SelectedPath)),
				RollbackAction: "learn_again",
				CreatedAt:      nowUnixSeconds,
			}, nowUnixSeconds)
		}
		if expiredCount == 0 {
			return false
		}
		// Samples that produced an expired decision cannot immediately
		// recreate the same cache on the next query/compile. New samples for
		// these matches remain able to learn fresh decisions. Diagnostic-only
		// receipts sharing the match are not owned by the cache and are retained.
		store.state.MetricSamples[profileID] = filterMetricSamplesForDecisionCaches(
			store.state.MetricSamples[profileID],
			expired,
		)
		if len(retained) == 0 {
			retained = nil
		}
		store.state.DecisionCache[profileID] = retained
		return true
	})
	if err != nil {
		return nil, fmt.Errorf(
			"%w: reconcile expired decision caches: persist expiry: %w",
			ErrDecisionCacheExpiryPersistence,
			err,
		)
	}
	version := store.versionLocked()
	committedUnixSeconds := int64(0)
	if expiredCount > 0 {
		committedUnixSeconds = nowUnixSeconds
	}
	return &model.ReconcileExpiredDecisionCachesResult{
		ProfileID:             profileID,
		Changed:               expiredCount > 0,
		ExpiredDecisionCount:  expiredCount,
		CommittedStateVersion: version,
		CommittedUnixSeconds:  committedUnixSeconds,
		NextDecisionExpiryUnixSeconds: nextDecisionExpiryAt(
			store.state.DecisionCache[profileID],
			nowUnixSeconds,
		),
	}, nil
}

func expiredDecisionCacheCount(caches []model.DecisionCache, evaluationUnixSeconds int64) int {
	count := 0
	for _, cache := range caches {
		if cache.ExpiresAt > 0 && cache.ExpiresAt <= evaluationUnixSeconds {
			count++
		}
	}
	return count
}
