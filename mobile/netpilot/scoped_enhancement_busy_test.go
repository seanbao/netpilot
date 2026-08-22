package netpilot

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// The held real controller mutex makes contention deterministic. These inert
// handoff values prove orchestration only, not source validity or socket use.
func TestScopedControllerBusyOnlyPreservesOriginalHoldersAndFreshRetry(t *testing.T) {
	c, service, config, network, result, calls := scopedControllerFixture(t)
	old := &native.ScopedEnhancementExecutionCollection{}
	oldCore := &appservice.RuntimeEnhancementExecutionCollection{}
	oldLearner := &appservice.RuntimeEnhancementTargetLearner{}
	c.owned, c.ownedCore, c.learner, c.service = old, oldCore, oldLearner, service
	c.pending = []appservice.RuntimeEnhancementTargetOutcomeWitness{scopedControllerTestOutcome{}}
	c.pendingLearner = oldLearner
	c.pendingUntil = time.Now().Add(scopedEnhancementPendingRetryBudget)
	originalPending := append([]appservice.RuntimeEnhancementTargetOutcomeWitness(nil), c.pending...)
	originalUntil := c.pendingUntil
	request := scopedControllerRequest(config, network, result)
	for _, operation := range []struct {
		name string
		call func() error
	}{
		{"preflush", func() error { return c.flush(t.Context(), service) }},
		{"background-flush", c.flushOwned},
		{"refresh", func() error { return c.refresh(t.Context(), service, request, result) }},
	} {
		t.Run(operation.name, func(t *testing.T) {
			c.mu.Lock()
			err := operation.call()
			c.mu.Unlock()
			if !errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) || errors.Is(err, native.ErrScopedEnhancementUnavailable) {
				t.Fatal("real mutex contention was not distinctly classified", err)
			}
			if len(*calls) != 0 || c.owned != old || c.ownedCore != oldCore || c.learner != oldLearner || c.service != service ||
				c.pendingLearner != oldLearner || !reflect.DeepEqual(c.pending, originalPending) || c.pendingUntil != originalUntil {
				t.Fatal("busy control entered a port or changed original custody/deadline", *calls)
			}
		})
	}
	// Releasing the lane permits the normal exact request path. Busy neither
	// consumes authority nor creates a replacement collection by itself.
	if err := c.refresh(t.Context(), service, request, result); err != nil || c.owned == old ||
		!reflect.DeepEqual(*calls, []string{"core", "learner", "prepare", "install"}) {
		t.Fatal("released controller could not use the normal refresh path", err, *calls)
	}
}

func TestScopedControllerInvalidOrUnavailableIsNeverInventedBusy(t *testing.T) {
	c, service, config, network, result, calls := scopedControllerFixture(t)
	request := scopedControllerRequest(config, network, result)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	invalid := request
	invalid.CatalogIdentitySHA256 = "different-source"
	var absent *scopedEnhancementController
	for _, operation := range []struct {
		name string
		call func() error
	}{
		{"nil-controller-flush", func() error { return absent.flush(t.Context(), service) }},
		{"nil-controller-owned-flush", absent.flushOwned},
		{"nil-controller-refresh", func() error { return absent.refresh(t.Context(), service, request, result) }},
		{"nil-context-flush", func() error { return c.flush(nil, service) }},
		{"cancelled-flush", func() error { return c.flush(cancelled, service) }},
		{"nil-service-flush", func() error { return c.flush(t.Context(), nil) }},
		{"nil-context-refresh", func() error { return c.refresh(nil, service, request, result) }},
		{"cancelled-refresh", func() error { return c.refresh(cancelled, service, request, result) }},
		{"nil-service-refresh", func() error { return c.refresh(t.Context(), nil, request, result) }},
		{"invalid-source-refresh", func() error { return c.refresh(t.Context(), service, invalid, result) }},
	} {
		t.Run(operation.name, func(t *testing.T) {
			// Invalid input still wins over a coincident busy lane.
			c.mu.Lock()
			err := operation.call()
			c.mu.Unlock()
			if !errors.Is(err, native.ErrScopedEnhancementUnavailable) || errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) || len(*calls) != 0 {
				t.Fatal("invalid or unavailable input was relabelled as contention", err, *calls)
			}
		})
	}
	c.ports.prepareCore = func(context.Context, *appservice.Service, appservice.RuntimeEnhancementExecutionCollectionRequest) (*appservice.RuntimeEnhancementExecutionCollection, error) {
		return nil, native.ErrScopedEnhancementUnavailable
	}
	if err := c.refresh(t.Context(), service, request, result); !errors.Is(err, native.ErrScopedEnhancementUnavailable) || errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) {
		t.Fatal("actual preparation unavailability was relabelled as contention", err)
	}
}
