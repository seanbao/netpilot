//go:build netpilot_native_composition

package netpilot

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// One actual installed-custody failure family. Every Current/source/reader result
// is delegated unchanged. Close/Stop occurs only at the named real handoff;
// no successful response, lease, clock, timeout, ACK or traffic is manufactured.
func TestNativeCompositionRenewalFailurePreservesOriginalCustody(t *testing.T) {
	for _, phase := range []string{"source_after_first_fence", "close_before_second_fence", "close_after_second_fence", "close_before_final_fence", "normal_metadata_close"} {
		t.Run(phase, func(t *testing.T) {
			ports := productionScopedEnhancements.ports
			ports.wake, ports.renewals = nil, nil
			c := &scopedEnhancementController{ports: ports}
			var begins atomic.Int32
			var service *appservice.Service
			armed := false
			reader := renewalCompositionReader(&begins, func() {
				if armed && phase == "normal_metadata_close" {
					armed = false
					if err := service.Close(); err != nil {
						t.Fatal(err)
					}
				}
			})
			f := newCompositionChainFixtureWithController(t, c, reader)
			service = f.service
			work := c.leaseRenewal()
			if work == nil {
				t.Fatal("actual normal cohort has no renewal custody")
			}
			owned, core, learner, request := c.owned, c.ownedCore, c.learner, c.renewalRequest
			deadline := owned.RenewalDeadlineUnixMS()
			before, err := service.ReadEnhancementGrants(t.Context(), f.profile)
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			delegate := c.ports.renewalSource
			c.ports.renewalSource = func(value *native.ScopedEnhancementExecutionCollection, ctx context.Context) (native.ScopedExecutionRenewalReference, error) {
				calls++
				if phase == "close_before_second_fence" && calls == 2 || phase == "close_before_final_fence" && calls == 3 {
					if err := service.Close(); err != nil {
						t.Fatal(err)
					}
				}
				result, err := delegate(value, ctx)
				if phase == "source_after_first_fence" && calls == 1 {
					native.StopTun()
				}
				if phase == "close_after_second_fence" && calls == 2 {
					if err := service.Close(); err != nil {
						t.Fatal(err)
					}
				}
				return result, err
			}
			if phase == "normal_metadata_close" {
				ref, err := owned.ReadContextForRenewal(t.Context())
				if err != nil || !ref.RefreshRequired {
					t.Fatal("real normal metadata refresh is not required", err, ref.RefreshRequired)
				}
				armed = true
			}
			// These cases target a fence after a valid metadata refresh. The
			// reader correctly rejects a new capture issued in the old millisecond;
			// wait for the real issuance floor rather than letting that earlier
			// rejection prevent the named Close boundary from being exercised.
			if phase != "source_after_first_fence" {
				if wait := time.Until(time.UnixMilli(core.Binding().IssuedAtUnixMS + 1)); wait > 0 {
					time.Sleep(wait)
				}
			}
			beginCount := begins.Load()
			err = work.refresh(t.Context())
			c.ports.renewalSource = delegate
			if err == nil || errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) {
				t.Fatal("lifecycle loss masqueraded as successful or busy renewal", err)
			}
			wantCalls := map[string]int{"source_after_first_fence": 1, "close_before_second_fence": 2, "close_after_second_fence": 2, "close_before_final_fence": 3, "normal_metadata_close": 1}[phase]
			if calls != wantCalls || c.owned != owned || c.ownedCore != core || c.learner != learner || c.renewalRequest != request || c.service != service || f.slow.Load() != 0 || f.fast.Load() != 0 {
				t.Fatalf("failed renewal changed custody or sent business: calls=%d want_calls=%d err=%v begins_before=%d begins_after=%d owned_same=%t core_same=%t learner_same=%t request_same=%t service_same=%t slow=%d fast=%d", calls, wantCalls, err, beginCount, begins.Load(), c.owned == owned, c.ownedCore == core, c.learner == learner, c.renewalRequest == request, c.service == service, f.slow.Load(), f.fast.Load())
			}
			if phase == "normal_metadata_close" && (armed || begins.Load() != beginCount+1) {
				t.Fatal("did not cross the original actual metadata return")
			}
			after, readErr := service.ReadEnhancementGrants(t.Context(), f.profile)
			if readErr != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("lifecycle failure changed original explicit grant records", readErr)
			}
			if phase == "source_after_first_fence" {
				if !native.ScopedEnhancementExecutionRegistryEmpty() {
					t.Fatal("Stop revived installation")
				}
			} else if deadline <= 0 || !errors.Is(err, appservice.ErrServiceClosed) && phase != "close_before_second_fence" && phase != "close_before_final_fence" {
				t.Fatal("actual closed Core was not the rejection boundary", err)
			}
			t.Logf("phase=%s delegated_current_calls=%d original_deadline=%d original_holder_retained=true no_business=true", phase, calls, deadline)
		})
	}
	for _, lane := range []string{"temporary", "persistent"} {
		t.Run(lane, func(t *testing.T) {
			productionScopedEnhancements.mu.Lock()
			t.Cleanup(productionScopedEnhancements.mu.Unlock)
			if productionScopedEnhancements.owned != nil || productionScopedEnhancements.service != nil {
				t.Fatal("cannot borrow occupied publisher")
			}
			var begins atomic.Int32
			var service *appservice.Service
			armed := false
			reader := renewalCompositionReader(&begins, func() {
				if armed {
					armed = false
					if err := service.Close(); err != nil {
						t.Fatal(err)
					}
				}
			})
			var f *retirementControllerFixture
			if lane == "persistent" {
				f = observationRetryPersistentFixture(t, reader)
			} else {
				f = observationRetryPersistentFixture(t, reader)
				read, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile, Target: &f.target})
				if err != nil {
					t.Fatal(err)
				}
				preview, err := f.service.PreviewRuntimeScopedTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRoutePreviewRequest{Context: f.context, ExpectedSlotRevision: read.SlotRevision, DurationSeconds: 300, ComparisonReference: "verify:observation-retry-persistent", SelectedCandidateReference: f.selected}, newNativeTemporaryTargetReader().(appservice.RuntimeTemporaryTargetScopedPrepareReader))
				if err != nil {
					t.Fatal(err)
				}
				payload, _ := json.Marshal(map[string]any{"expected_slot_revision": preview.SlotRevision, "preview_id": preview.PreviewID, "preview_sha256": preview.PreviewSHA256, "profile_id": f.profile})
				compositionMutation(t, f.service, appservice.CoreMutationApplyRuntimeTemporaryTargetRoute, payload, 959902)
			}
			service = f.service
			temporary, persistent := &temporaryTargetScopedController{}, &persistentTargetScopedController{}
			if lane == "temporary" {
				if err := temporary.refresh(t.Context(), service, f.profile); err != nil {
					t.Fatal(err)
				}
			} else if err := persistent.refresh(t.Context(), service, f.profile); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { native.StopTun() })
			var work *scopedLeaseRenewal
			var deadline int64
			if lane == "temporary" {
				work = temporary.leaseRenewal()
				deadline = temporary.owned.RenewalDeadlineUnixMS()
			} else {
				work = persistent.leaseRenewal()
				deadline = persistent.owned.RenewalDeadlineUnixMS()
			}
			if work == nil || deadline <= 0 {
				t.Fatal("actual repair holder lacks current renewal ticket")
			}
			oldTemporary, oldPersistent := temporary.owned, persistent.owned
			before, err := service.ReadEnhancementGrants(t.Context(), f.profile)
			if err != nil {
				t.Fatal(err)
			}
			original, chosen, origin := f.original.Load(), f.chosen.Load(), f.origin.Load()
			count := begins.Load()
			// A sustained real controller collision must return typed busy after
			// its one existing wait, without acquiring or discarding the holder.
			if lane == "temporary" {
				temporary.mu.Lock()
			} else {
				persistent.mu.Lock()
			}
			err = work.refresh(t.Context())
			if lane == "temporary" {
				temporary.mu.Unlock()
			} else {
				persistent.mu.Unlock()
			}
			if !errors.Is(err, appservice.ErrRuntimeEnhancementControlBusy) {
				t.Fatal("callback did not preserve typed busy", err)
			}
			if temporary.owned != oldTemporary || persistent.owned != oldPersistent || begins.Load() != count || f.original.Load() != original || f.chosen.Load() != chosen || f.origin.Load() != origin {
				t.Fatal("refused renewal changed holder or performed IO")
			}
			var ref native.ScopedExecutionRenewalReference
			if lane == "temporary" {
				ref, err = temporary.owned.ReadContextForRenewal(t.Context())
			} else {
				ref, err = persistent.owned.ReadContextForRenewal(t.Context())
			}
			if err != nil || !ref.RefreshRequired {
				t.Fatal("real repair metadata refresh is not required", err, ref.RefreshRequired)
			}
			armed = true
			err = work.refresh(t.Context())
			if !errors.Is(err, appservice.ErrServiceClosed) || armed || begins.Load() != count+1 || temporary.owned != oldTemporary || persistent.owned != oldPersistent || f.original.Load() != original || f.chosen.Load() != chosen || f.origin.Load() != origin {
				t.Fatal("metadata return after actual Core Close changed custody or sent IO", err)
			}
			after, readErr := service.ReadEnhancementGrants(t.Context(), f.profile)
			if readErr != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("repair maintenance failure changed explicit grant records", readErr)
			}
			if len(before.Slots) == 0 || deadline <= 0 {
				t.Fatal("missing original explicit grant/deadline")
			}
			t.Logf("lane=%s original_deadline=%d real_metadata_begin_delta=1 no_callback_IO=true", lane, deadline)
		})
	}
}
