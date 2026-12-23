package appservice

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// This fixture is the existing public Core source/custody path. No native actor
// or network behavior is modeled by the admission mutex tests.
type temporaryCollectionAdmissionCall struct {
	name string
	call func(*Service, context.Context, RuntimeTemporaryTargetScopedExecutionCollectionRequest) (bool, error)
}

func temporaryCollectionAdmissionCalls() []temporaryCollectionAdmissionCall {
	return []temporaryCollectionAdmissionCall{
		{"strict", func(s *Service, ctx context.Context, req RuntimeTemporaryTargetScopedExecutionCollectionRequest) (bool, error) {
			value, err := s.PrepareRuntimeTemporaryTargetScopedCollection(ctx, req)
			return value != nil, err
		}},
		{"state", func(s *Service, ctx context.Context, req RuntimeTemporaryTargetScopedExecutionCollectionRequest) (bool, error) {
			value, err := s.PrepareRuntimeTemporaryTargetScopedStateCollection(ctx, req)
			return value != nil, err
		}},
	}
}

func TestTemporaryScopedCollectionAdmissionBusyIsTypedZeroWorkAndOriginalRequestSucceeds(t *testing.T) {
	for _, api := range temporaryCollectionAdmissionCalls() {
		t.Run(api.name, func(t *testing.T) {
			svc, req, _, reader := temporaryScopedFixture(t, nil)
			// This helper itself reads Core. Construct it before acquiring the real mutex.
			q := temporaryScopedCollectionRequest(t, svc, req)
			store := svc.stateStore()
			before, version := cloneStateFile(store.state), store.versionLocked()
			clocks := []int64{store.runtimeTemporaryTargetClockUnixMS.Load(), store.enhancementRuntimeClockUnixMS,
				store.runtimeDNSClockUnixMS, store.runtimeTargetClockUnixMS}
			accepted := store.runtimeCatalogAccepted
			reads, validations, sources := reader.graphReads, reader.graphValidations, reader.sourceCalls.Load()
			callbacks := 0
			reader.onSource = func(context.Context) { callbacks++ }
			reader.onMetadataRead = func() { callbacks++ }
			reader.onRead = func() { callbacks++ }
			var busy error
			func() {
				store.mu.Lock()
				defer store.mu.Unlock()
				present, err := api.call(svc, t.Context(), q)
				busy = err
				if present || err == nil || !IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy(err) ||
					!errors.Is(err, context.DeadlineExceeded) {
					t.Fatal("real occupied Store admission did not return only the typed compatible busy", present, err)
				}
				clockCalls := 0
				_, err = svc.prepareRuntimeTemporaryTargetScopedCollectionWithPending(t.Context(), q, func() time.Time {
					clockCalls++
					return time.Now()
				}, api.name == "state")
				if !IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy(err) || clockCalls != 0 {
					t.Fatal("occupied admission reached the clock or lower work", clockCalls, err)
				}
				if !reflect.DeepEqual(before, store.state) || version != store.versionLocked() || accepted != store.runtimeCatalogAccepted ||
					!reflect.DeepEqual(clocks, []int64{store.runtimeTemporaryTargetClockUnixMS.Load(), store.enhancementRuntimeClockUnixMS,
						store.runtimeDNSClockUnixMS, store.runtimeTargetClockUnixMS}) || callbacks != 0 ||
					reader.graphReads != reads || reader.graphValidations != validations || reader.sourceCalls.Load() != sources {
					t.Fatal("busy admission changed state/version/clocks or entered a trusted reader")
				}
			}()
			if !IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy(fmt.Errorf("admission: %w", busy)) {
				t.Fatal("wrapping discarded exact typed admission busy identity")
			}
			if IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy(errors.New(busy.Error())) ||
				IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy(temporaryCollectionAdmissionFakeBusy{busy.Error()}) {
				t.Fatal("copied text or forged Error.Is acquired admission retry identity")
			}
			present, err := api.call(svc, t.Context(), q)
			if !present || err != nil {
				t.Fatal("same original request did not succeed after the mutex was released", present, err)
			}
		})
	}
}

type temporaryCollectionAdmissionFakeBusy struct{ message string }

func (e temporaryCollectionAdmissionFakeBusy) Error() string { return e.message }
func (temporaryCollectionAdmissionFakeBusy) Is(error) bool   { return true }

func TestTemporaryScopedCollectionAdmissionBusyCannotBeForgedByDeadlineControlOrErrorIs(t *testing.T) {
	for _, err := range []error{
		nil,
		context.DeadlineExceeded,
		context.Canceled,
		fmt.Errorf("native source: %w", context.DeadlineExceeded),
		ErrRuntimeEnhancementControlBusy,
		ErrRuntimeTemporaryTargetRouteSource,
		&runtimeTemporaryTargetScopedCollectionAdmissionBusyError{identity: 1},
		temporaryCollectionAdmissionFakeBusy{"runtime temporary scoped collection admission is busy"},
	} {
		if IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy(err) {
			t.Fatal("non-admission error became permission to retry Core preparation", err)
		}
	}
}

// Cancel after the public method's initial Err check, when its child timeout
// asks for the original parent deadline. This exercises the failed-TryLock recheck.
type temporaryCollectionAdmissionCancelAtDeadline struct {
	context.Context
	cancel context.CancelFunc
}

func (c temporaryCollectionAdmissionCancelAtDeadline) Deadline() (time.Time, bool) {
	c.cancel()
	return c.Context.Deadline()
}

func TestTemporaryScopedCollectionAdmissionCancelledOrExpiredParentIsNeverBusy(t *testing.T) {
	for _, api := range temporaryCollectionAdmissionCalls() {
		for _, mode := range []string{"cancelled", "expired", "cancelled_at_admission"} {
			t.Run(api.name+"/"+mode, func(t *testing.T) {
				svc, req, _, reader := temporaryScopedFixture(t, nil)
				q := temporaryScopedCollectionRequest(t, svc, req)
				store := svc.stateStore()
				before, version := cloneStateFile(store.state), store.versionLocked()
				sources := reader.sourceCalls.Load()
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				var parent context.Context = ctx
				var want error = context.Canceled
				if mode == "cancelled" {
					cancel()
				} else if mode == "expired" {
					var expiredCancel context.CancelFunc
					parent, expiredCancel = context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
					defer expiredCancel()
					want = context.DeadlineExceeded
				} else {
					parent = temporaryCollectionAdmissionCancelAtDeadline{Context: ctx, cancel: cancel}
				}
				store.mu.Lock()
				defer store.mu.Unlock()
				present, err := api.call(svc, parent, q)
				if present || !errors.Is(err, want) || IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy(err) {
					t.Fatal("cancelled/expired input was relabelled as retryable admission", present, err)
				}
				if !reflect.DeepEqual(before, store.state) || version != store.versionLocked() || reader.sourceCalls.Load() != sources {
					t.Fatal("cancelled admission entered work or changed original state")
				}
			})
		}
	}
}

func TestTemporaryScopedCollectionSourceDeadlineAfterAdmissionIsNotTypedBusy(t *testing.T) {
	for _, api := range temporaryCollectionAdmissionCalls() {
		t.Run(api.name, func(t *testing.T) {
			svc, req, _, reader := temporaryScopedFixture(t, nil)
			q := temporaryScopedCollectionRequest(t, svc, req)
			calls := reader.sourceCalls.Load()
			reader.sourceErr = context.DeadlineExceeded
			present, err := api.call(svc, t.Context(), q)
			if present || !errors.Is(err, context.DeadlineExceeded) || IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy(err) || reader.sourceCalls.Load() <= calls {
				t.Fatal("a lower source deadline was not kept distinct from failed Store admission", present, err)
			}
		})
	}
}

func TestTemporaryScopedCollectionOldRequestConflictsAfterRealMutationFollowingBusy(t *testing.T) {
	for _, api := range temporaryCollectionAdmissionCalls() {
		t.Run(api.name, func(t *testing.T) {
			svc, req, port, _ := temporaryScopedFixture(t, nil)
			q := temporaryScopedCollectionRequest(t, svc, req)
			store := svc.stateStore()
			func() {
				store.mu.Lock()
				defer store.mu.Unlock()
				if present, err := api.call(svc, t.Context(), q); present || !IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy(err) {
					t.Fatal("controlled busy precondition", present, err)
				}
			}()
			// Public Preview/Apply, not a synthetic version/epoch assignment, changes
			// the actual source while the caller still holds its original request.
			_, applied := temporaryScopedApply(t, svc, temporaryScopedPreview(t, svc, req, port, 300), 899490)
			if applied.State != MutationStateCommitted || store.versionLocked() == q.ExpectedStateVersion ||
				temporaryScopedCollectionEpochLocked(store) == q.ExpectedCollectionEpoch {
				t.Fatal("actual mutation did not change the version and collection epoch")
			}
			present, err := api.call(svc, t.Context(), q)
			if present || !errors.Is(err, ErrRuntimeTemporaryTargetRouteConflict) || IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy(err) {
				t.Fatal("busy allowed a stale request to rebase or retry a changed source", present, err)
			}
		})
	}
}
