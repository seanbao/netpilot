package netpilot

import (
	"context"
	"errors"
	"testing"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// These are real boundary failures, not executable fake collections/Current.
// No native initialization, grant, health, traffic or user data is synthesized.
func TestControllerBoundaryNilCancellationAndBusyAdmission(t *testing.T) {
	service := appservice.New()
	t.Cleanup(func() { _ = service.Close() })
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, test := range []struct {
		name string
		ctx  context.Context
		svc  *appservice.Service
	}{{"nil-context", nil, service}, {"cancelled-context", cancelled, service}, {"nil-service", t.Context(), nil}} {
		t.Run(test.name, func(t *testing.T) {
			var nilTemporary *temporaryTargetScopedController
			var nilPersistent *persistentTargetScopedController
			var nilEnhancement *scopedEnhancementController
			for _, call := range []func() error{
				func() error { return nilTemporary.flush(test.ctx, test.svc) },
				func() error { return nilTemporary.refresh(test.ctx, test.svc, "absent") },
				func() error { return nilPersistent.refresh(test.ctx, test.svc, "absent") },
			} {
				if err := call(); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
					t.Fatal("nil/cancelled controller admitted native work", err)
				}
			}
			if err := nilEnhancement.flush(test.ctx, test.svc); !errors.Is(err, native.ErrScopedEnhancementUnavailable) {
				t.Fatal("nil enhancement flush admitted work", err)
			}
			for _, call := range []func() error{
				func() error { return (&temporaryTargetScopedController{}).flush(test.ctx, test.svc) },
				func() error { return (&temporaryTargetScopedController{}).refresh(test.ctx, test.svc, "absent") },
				func() error { return (&persistentTargetScopedController{}).refresh(test.ctx, test.svc, "absent") },
			} {
				if err := call(); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
					t.Fatal("invalid input entered controller", err)
				}
			}
		})
	}
	for _, test := range []struct {
		name string
		ctx  context.Context
	}{{"nil-context", nil}, {"cancelled-context", cancelled}} {
		t.Run("owned-"+test.name, func(t *testing.T) {
			var nilTemporary *temporaryTargetScopedController
			var nilPersistent *persistentTargetScopedController
			for _, call := range []func() error{
				func() error { return nilTemporary.flushOwned(test.ctx) },
				func() error { return nilPersistent.flushOwned(test.ctx) },
				func() error { return (&temporaryTargetScopedController{}).flushOwned(test.ctx) },
				func() error { return (&persistentTargetScopedController{}).flushOwned(test.ctx) },
			} {
				if err := call(); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
					t.Fatal("invalid owned flush entered native lane", err)
				}
			}
		})
	}
	temporary := &temporaryTargetScopedController{service: service, profile: "retained-original"}
	persistent := &persistentTargetScopedController{service: service, profile: "retained-original"}
	temporary.mu.Lock()
	if err := temporary.flush(t.Context(), service); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Error("busy temporary flush entered source lane", err)
	}
	if err := temporary.flushOwned(t.Context()); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Error("busy temporary owned flush entered source lane", err)
	}
	if err := temporary.refresh(t.Context(), service, "replacement"); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Error("busy temporary refresh entered source lane", err)
	}
	temporary.mu.Unlock()
	persistent.mu.Lock()
	if err := persistent.flushOwned(t.Context()); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Error("busy persistent owned flush entered source lane", err)
	}
	if err := persistent.refresh(t.Context(), service, "replacement"); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
		t.Error("busy persistent refresh entered source lane", err)
	}
	persistent.mu.Unlock()
	if temporary.service != service || persistent.service != service || temporary.profile != "retained-original" || persistent.profile != "retained-original" {
		t.Fatal("refused controller boundary changed owner/service/profile")
	}
}

func TestControllerBoundaryActualAbsentProfileAndClosedCoreRefuseRefresh(t *testing.T) {
	for _, closed := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent-profile", true: "closed-core"}[closed], func(t *testing.T) {
			service := appservice.New()
			t.Cleanup(func() { _ = service.Close() })
			profileID := "absent-profile"
			if closed {
				profile, err := service.SaveProfile(t.Context(), model.ImportProfileRequest{SourceName: "actual-boundary.yaml", Content: "rules:\n  - MATCH,REJECT\n"})
				if err != nil {
					t.Fatal(err)
				}
				profileID = profile.ID
				if err := service.Close(); err != nil {
					t.Fatal(err)
				}
			}
			temporary := &temporaryTargetScopedController{profile: "retained-original"}
			persistent := &persistentTargetScopedController{profile: "retained-original"}
			if err := temporary.refresh(t.Context(), service, profileID); err == nil {
				t.Fatal("absent/closed actual Core admitted temporary publication")
			}
			if err := persistent.refresh(t.Context(), service, profileID); err == nil {
				t.Fatal("absent/closed actual Core admitted persistent publication")
			}
			if temporary.service != nil || persistent.service != nil || temporary.owned != nil || persistent.owned != nil ||
				temporary.profile != "retained-original" || persistent.profile != "retained-original" {
				t.Fatal("failed actual Core read fabricated publication or forgot previous profile")
			}
		})
	}
}

func TestControllerBoundaryEnhancementPanicAndNilRowsCannotCreateCustody(t *testing.T) {
	var nilController *scopedEnhancementController
	if err := nilController.flushOwned(); !errors.Is(err, native.ErrScopedEnhancementUnavailable) {
		t.Fatal("nil owned enhancement did not fail closed", err)
	}
	if scopedUnsettledTerminal(nil) {
		t.Fatal("nil raw row invented pending terminal custody")
	}
	c, service, config, network, result, _ := scopedControllerFixture(t)
	c.ports.prepareCore = func(context.Context, *appservice.Service, appservice.RuntimeEnhancementExecutionCollectionRequest) (*appservice.RuntimeEnhancementExecutionCollection, error) {
		panic("controlled prepare port failure")
	}
	if err := c.refresh(t.Context(), service, scopedControllerRequest(config, network, result), result); !errors.Is(err, native.ErrScopedEnhancementUnavailable) || c.owned != nil || c.learner != nil || c.service != nil {
		t.Fatal("preparation panic acquired a collection or source", err)
	}
	c.ports.drain = func(int) []appservice.RuntimeEnhancementTargetOutcomeWitness { panic("controlled queue port failure") }
	c.service, c.learner = service, &appservice.RuntimeEnhancementTargetLearner{}
	if err := c.flush(t.Context(), service); !errors.Is(err, native.ErrScopedEnhancementUnavailable) || c.pending != nil {
		t.Fatal("flush panic fabricated retained raw rows", err)
	}
}
