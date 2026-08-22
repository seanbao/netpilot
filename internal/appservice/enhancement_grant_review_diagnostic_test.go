package appservice

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// These tests observe the original trusted-port review/journal fixtures; they
// do not attest native provenance, Android execution, or routing effects.
func TestEnhancementGrantReviewDiagnosticOriginalPhasesAndCalls(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(map[bool]string{false: "default_off", true: "observed"}[enabled], func(t *testing.T) {
			svc, req, reader, now := enhancementReviewTestFixture(t, nil)
			var rows []EnhancementGrantReviewDiagnosticResult
			if enabled {
				restore := SetEnhancementGrantReviewDiagnosticObserver(func(row EnhancementGrantReviewDiagnosticResult) { rows = append(rows, row) })
				defer restore()
			} else if installedEnhancementGrantReviewDiagnosticObserver.Load() != nil {
				t.Fatal("diagnostics not default-off")
			}
			beforeRoute := reader.validations
			clockCalls := 0
			review, err := svc.previewEnhancementGroupGrant(context.Background(), req, func() time.Time { clockCalls++; return now })
			if err != nil {
				t.Fatal(err)
			}
			if clockCalls != 3 || reader.graphReads != 1 || reader.graphValidations != 1 || reader.validations-beforeRoute != 2 {
				t.Fatalf("preview repeated original clock/source calls: clocks=%d reads=%d graph=%d route=%d", clockCalls, reader.graphReads, reader.graphValidations, reader.validations-beforeRoute)
			}
			command := mutationRequestForTest(t, now, 861001, CoreMutationConfirmEnhancementGrant,
				confirmEnhancementGrantMutationPayload{ProfileID: req.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
					ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
			beforeRoute = reader.validations
			outcome, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(time.Millisecond))
			if err != nil || outcome == nil || outcome.State != MutationStateCommitted || len(svc.stateStore().enhancementGrantPreviews) != 0 {
				t.Fatalf("observer changed original committed result/consumption: %v %+v", err, outcome)
			}
			if reader.graphReads != 1 || reader.graphValidations != 3 || reader.validations-beforeRoute != 2 {
				t.Fatal("confirmation repeated original source calls")
			}
			if !enabled {
				if len(rows) != 0 {
					t.Fatal("disabled observation produced rows")
				}
				return
			}
			if len(rows) != 3 {
				t.Fatalf("expected exactly 3 original validation returns, got %d", len(rows))
			}
			for i, phase := range []string{"preview", "execution", "terminal_commit"} {
				row := rows[i]
				if row.Phase != phase || row.Stage != "accepted" || !row.Accepted || row.Publication != reader.graph.Publication || row.RuleFingerprint != "" ||
					row.StartedUnixNS <= 0 || row.FinishedUnixNS < row.StartedUnixNS {
					t.Fatalf("wrong detached original phase row: %+v", row)
				}
			}
		})
	}
}

func TestEnhancementGrantReviewDiagnosticRejectStageSentinelAndConsumption(t *testing.T) {
	cases := []struct {
		name, stage string
		wantError   error
		alter       func(*stateStore, *enhancementReviewTestReader, *enhancementGrantReviewLease, *time.Time)
		graphCalls  int
		routeCalls  int
	}{
		{name: "exact_deadline", stage: "review_time_invalid", wantError: ErrEnhancementGrantReview,
			alter: func(_ *stateStore, _ *enhancementReviewTestReader, lease *enhancementGrantReviewLease, at *time.Time) {
				*at = lease.Deadline
			}},
		{name: "created_clock_rollback", stage: "review_time_invalid", wantError: ErrEnhancementGrantReview,
			alter: func(_ *stateStore, _ *enhancementReviewTestReader, lease *enhancementGrantReviewLease, at *time.Time) {
				*at = lease.Created.Add(-time.Millisecond)
			}},
		{name: "review_clock_rollback", stage: "review_clock_rollback", wantError: ErrEnhancementGrantReview,
			alter: func(store *stateStore, _ *enhancementReviewTestReader, _ *enhancementGrantReviewLease, at *time.Time) {
				store.enhancementGrantReviewClockUnixMS = at.Add(time.Millisecond).UnixMilli()
			}},
		{name: "configuration", stage: "configuration_changed", wantError: ErrEnhancementGrantReview,
			alter: func(store *stateStore, _ *enhancementReviewTestReader, lease *enhancementGrantReviewLease, _ *time.Time) {
				profile := store.state.Profiles[lease.Review.ProfileID]
				profile.Profile.SourceName = "changed-source.yaml"
				store.state.Profiles[lease.Review.ProfileID] = profile
			}},
		{name: "publication", stage: "catalog_publication_changed", wantError: ErrEnhancementGrantReview,
			alter: func(store *stateStore, _ *enhancementReviewTestReader, _ *enhancementGrantReviewLease, _ *time.Time) {
				store.runtimeCatalogAccepted.Publication.OwnerEpoch = "different-owner"
			}},
		{name: "catalog_source", stage: "route_catalog_validation_declined", wantError: ErrRuntimeCatalogSource, routeCalls: 1,
			alter: func(_ *stateStore, reader *enhancementReviewTestReader, _ *enhancementGrantReviewLease, _ *time.Time) {
				reader.valid = false
			}},
		{name: "native_source", stage: "capture_validation_declined", wantError: ErrRuntimeCatalogSource, routeCalls: 1, graphCalls: 1,
			alter: func(_ *stateStore, reader *enhancementReviewTestReader, _ *enhancementGrantReviewLease, _ *time.Time) {
				reader.graphValid = false
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, req, reader, now := enhancementReviewTestFixture(t, nil)
			review, err := svc.previewEnhancementGroupGrant(context.Background(), req, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			store := svc.stateStore()
			lease := store.enhancementGrantPreviews[review.ReviewID]
			publication := lease.Capture.Publication
			at := now.Add(time.Millisecond)
			tc.alter(store, reader, &lease, &at)
			beforeRoute, beforeGraph := reader.validations, reader.graphValidations
			var rows []EnhancementGrantReviewDiagnosticResult
			restore := SetEnhancementGrantReviewDiagnosticObserver(func(row EnhancementGrantReviewDiagnosticResult) { rows = append(rows, row) })
			defer restore()
			if err := validateEnhancementGrantReviewLeaseLocked(context.Background(), store, lease, at); !errors.Is(err, tc.wantError) || err.Error() != tc.wantError.Error() || EnhancementGrantReadRejectionFieldSuffix(err) != "review.lease."+tc.stage {
				t.Fatalf("original sentinel identity changed: got %v, want %v", err, tc.wantError)
			}
			if len(store.enhancementGrantPreviews) != 0 || reader.validations-beforeRoute != tc.routeCalls || reader.graphValidations-beforeGraph != tc.graphCalls {
				t.Fatal("rejection changed consumption or original short-circuit source calls")
			}
			if len(rows) != 1 || rows[0].Phase != "validation" || rows[0].Stage != tc.stage || rows[0].Accepted || rows[0].Publication != publication {
				t.Fatalf("wrong original rejection observation: %+v", rows)
			}
			// A consumed lease must not be renewed by observation or source ABA.
			reader.valid, reader.graphValid = true, true
			store.runtimeCatalogAccepted.Publication = publication
			if err := validateEnhancementGrantReviewLeaseLocked(context.Background(), store, lease, now.Add(2*time.Millisecond)); !errors.Is(err, ErrEnhancementGrantReview) || EnhancementGrantReadRejectionFieldSuffix(err) != "review.lease.review_absent" || rows[1].Stage != "review_absent" {
				t.Fatal("observed consumed review revived")
			}
		})
	}
}

type enhancementReviewDiagnosticExceptionReader struct {
	*enhancementReviewTestReader
	failure error
	calls   int
}

func (r *enhancementReviewDiagnosticExceptionReader) ValidateRuntimeEnhancementCaptureBinding(context.Context, RuntimeEnhancementCapture) error {
	r.calls++
	return r.failure
}

func TestEnhancementGrantReviewDiagnosticOriginalPrivateException(t *testing.T) {
	svc, req, reader, now := enhancementReviewTestFixture(t, nil)
	review, err := svc.previewEnhancementGroupGrant(context.Background(), req, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	store := svc.stateStore()
	lease := store.enhancementGrantPreviews[review.ReviewID]
	privateErr := errors.New("private source details must not enter diagnostics")
	bound := &enhancementReviewDiagnosticExceptionReader{enhancementReviewTestReader: reader, failure: privateErr}
	lease.Reader = bound // Explicit model-only trusted-reader fixture, not native authority.
	var rows []EnhancementGrantReviewDiagnosticResult
	restore := SetEnhancementGrantReviewDiagnosticObserver(func(row EnhancementGrantReviewDiagnosticResult) { rows = append(rows, row) })
	defer restore()
	beforeGraph := reader.graphValidations
	if err := validateEnhancementGrantReviewLeaseLocked(context.Background(), store, lease, now.Add(time.Millisecond)); err != privateErr {
		t.Fatal("original private exception identity changed")
	}
	if bound.calls != 1 || reader.graphValidations != beforeGraph || len(store.enhancementGrantPreviews) != 0 || len(rows) != 1 || rows[0].Stage != "capture_binding_validation_declined" {
		t.Fatal("binding validation repeated/fell through/retained review")
	}
	if strings.Contains(rows[0].Stage, privateErr.Error()) || rows[0].Accepted {
		t.Fatal("private exception entered observation")
	}
}

func TestEnhancementGrantReviewDiagnosticRuleFingerprintAndTerminalReject(t *testing.T) {
	svc, req, reader, now := enhancementRuleReviewTestFixture(t, nil)
	var rows []EnhancementGrantReviewDiagnosticResult
	restore := SetEnhancementGrantReviewDiagnosticObserver(func(row EnhancementGrantReviewDiagnosticResult) { rows = append(rows, row) })
	defer restore()
	review, err := svc.previewEnhancementRuleGrant(context.Background(), req, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	reader.graphChangeAt = reader.graphValidations + 2 // Execution passes; original terminal recheck rejects.
	beforeRoute, beforeGraph := reader.validations, reader.graphValidations
	command := mutationRequestForTest(t, now, 861002, CoreMutationConfirmEnhancementGrant,
		confirmEnhancementGrantMutationPayload{ProfileID: req.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
	outcome, err := svc.executeCoreMutationAt(context.Background(), command, now.Add(time.Millisecond))
	if err != nil || outcome == nil || outcome.State != MutationStateRejectedTerminal || outcome.EnhancementGrant != nil ||
		len(svc.stateStore().enhancementGrantPreviews) != 0 || len(svc.stateStore().state.EnhancementGrants.Slots) != 0 {
		t.Fatal("observed terminal rejection installed desired consent or retained review", err, outcome)
	}
	if reader.validations-beforeRoute != 2 || reader.graphValidations-beforeGraph != 2 || len(rows) != 3 {
		t.Fatal("original execution/terminal source validations repeated")
	}
	for i, phase := range []string{"preview", "execution", "terminal_commit"} {
		if rows[i].Phase != phase || rows[i].RuleFingerprint != review.Scope.Rule.RuleFingerprint || rows[i].Publication != reader.graph.Publication {
			t.Fatal("observed rule fingerprint/source is not original detached lease")
		}
	}
	if !rows[0].Accepted || !rows[1].Accepted || rows[2].Accepted || rows[2].Stage != "capture_validation_declined" {
		t.Fatal("terminal native rejection attributed to wrong original phase")
	}
}

type enhancementReviewDiagnosticCancelReader struct {
	*enhancementReviewTestReader
	cancel context.CancelFunc
}

func (r *enhancementReviewDiagnosticCancelReader) ValidateRuntimeEnhancementCaptureBinding(context.Context, RuntimeEnhancementCapture) error {
	r.graphValidations++
	r.cancel()
	return nil
}

func TestEnhancementGrantReviewDiagnosticContextShortCircuit(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(map[bool]string{false: "before_source", true: "after_source"}[late], func(t *testing.T) {
			svc, req, reader, now := enhancementReviewTestFixture(t, nil)
			review, err := svc.previewEnhancementGroupGrant(context.Background(), req, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			store := svc.stateStore()
			lease := store.enhancementGrantPreviews[review.ReviewID]
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			stage, calls := "context_before_source", 0
			if late {
				stage, calls = "context_after_source", 1
				lease.Reader = &enhancementReviewDiagnosticCancelReader{enhancementReviewTestReader: reader, cancel: cancel}
			} else {
				cancel()
			}
			beforeRoute, beforeGraph := reader.validations, reader.graphValidations
			var rows []EnhancementGrantReviewDiagnosticResult
			restore := SetEnhancementGrantReviewDiagnosticObserver(func(row EnhancementGrantReviewDiagnosticResult) { rows = append(rows, row) })
			defer restore()
			if err := validateEnhancementGrantReviewLeaseLocked(ctx, store, lease, now.Add(time.Millisecond)); err != context.Canceled ||
				len(store.enhancementGrantPreviews) != 0 || reader.validations-beforeRoute != calls || reader.graphValidations-beforeGraph != calls ||
				len(rows) != 1 || rows[0].Stage != stage || rows[0].Accepted {
				t.Fatal("context sentinel, consumption, or original short-circuit changed", err, rows)
			}
		})
	}
}

func TestEnhancementGrantReviewDiagnosticPanicAndDetachedPublication(t *testing.T) {
	svc, req, reader, now := enhancementReviewTestFixture(t, nil)
	before := cloneStateFile(svc.stateStore().state)
	restore := SetEnhancementGrantReviewDiagnosticObserver(func(row EnhancementGrantReviewDiagnosticResult) {
		row.Publication.OwnerEpoch = "observer-local-mutation"
		panic("observer panic")
	})
	defer restore()
	review, err := svc.previewEnhancementGroupGrant(context.Background(), req, func() time.Time { return now })
	if err != nil || review.ReviewID == "" || !reflect.DeepEqual(before, svc.stateStore().state) ||
		reader.graph.Publication.OwnerEpoch == "observer-local-mutation" || svc.stateStore().enhancementGrantPreviews[review.ReviewID].Capture.Publication != reader.graph.Publication {
		t.Fatal("diagnostic panic or detached copy changed original acceptance/state/source", err)
	}
}

func TestEnhancementGrantReviewDiagnosticCleanupExactRegistrationAndRace(t *testing.T) {
	if installedEnhancementGrantReviewDiagnosticObserver.Load() != nil {
		t.Fatal("observer leaked from another test")
	}
	var first, second, third atomic.Int64
	a := SetEnhancementGrantReviewDiagnosticObserver(func(EnhancementGrantReviewDiagnosticResult) { first.Add(1) })
	b := SetEnhancementGrantReviewDiagnosticObserver(func(EnhancementGrantReviewDiagnosticResult) { second.Add(1) })
	c := SetEnhancementGrantReviewDiagnosticObserver(func(EnhancementGrantReviewDiagnosticResult) { third.Add(1) })
	a() // A stale End may neither remove C nor be resurrected by C/B cleanup.
	observer := installedEnhancementGrantReviewDiagnosticObserver.Load()
	observer.publish("validation", "accepted", true, enhancementGrantReviewLease{}, time.Now())
	if first.Load() != 0 || second.Load() != 0 || third.Load() != 1 {
		t.Fatal("stale cleanup removed newer exact registration")
	}
	c()
	installedEnhancementGrantReviewDiagnosticObserver.Load().publish("validation", "accepted", true, enhancementGrantReviewLease{}, time.Now())
	if second.Load() != 1 {
		t.Fatal("cleanup did not restore live predecessor")
	}
	b()
	if installedEnhancementGrantReviewDiagnosticObserver.Load() != nil {
		t.Fatal("cleanup resurrected retired predecessor")
	}
	var group sync.WaitGroup
	for i := 0; i < 16; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for j := 0; j < 32; j++ {
				restore := SetEnhancementGrantReviewDiagnosticObserver(func(EnhancementGrantReviewDiagnosticResult) {})
				installedEnhancementGrantReviewDiagnosticObserver.Load().publish("validation", "accepted", true, enhancementGrantReviewLease{}, time.Now())
				restore()
				restore()
			}
		}()
	}
	group.Wait()
	if installedEnhancementGrantReviewDiagnosticObserver.Load() != nil {
		t.Fatal("concurrent cleanup retained observer or retired predecessors")
	}
}
