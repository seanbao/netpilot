package appservice

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

type temporaryStatusReader struct {
	value                RuntimeTemporaryTargetExecutionPublication
	readErr, validateErr error
	validated            bool
	onValidate           func()
}

func (r *temporaryStatusReader) ReadRuntimeTemporaryTargetExecution(context.Context) (RuntimeTemporaryTargetExecutionPublication, error) {
	raw, _ := json.Marshal(r.value)
	var owned RuntimeTemporaryTargetExecutionPublication
	_ = json.Unmarshal(raw, &owned)
	return owned, r.readErr
}
func (r *temporaryStatusReader) ValidateRuntimeTemporaryTargetExecution(context.Context, RuntimeTemporaryTargetExecutionPublication) error {
	r.validated = true
	if r.onValidate != nil {
		r.onValidate()
	}
	return r.validateErr
}

func TestTemporaryTargetStatusValidationWaitCannotExtendEligibility(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryNativeValidationClockCrossingCannotExtendCapture", TestScopedTemporaryNativeValidationClockCrossingCannotExtendCapture)
	t.Run("current-public/TestScopedTemporaryStatusRequiresActualOpaqueInstalledHolderAndRetirementAck", TestScopedTemporaryStatusRequiresActualOpaqueInstalledHolderAndRetirementAck)
	t.Run("current-public/TestScopedTemporaryStatusSourceRecordCancelAndFinalClockMatrix", TestScopedTemporaryStatusSourceRecordCancelAndFinalClockMatrix)
}

func temporaryStatusFixture(t *testing.T) (temporaryTargetAuthorityFixture, *temporaryStatusReader) {
	t.Helper()
	f, _ := temporaryUseFixture(t)
	issued := f.svc.stateStore().runtimeTemporaryTargetIssued
	ticket := issued[len(issued)-1]
	a := f.reader.native
	a.SnapshotGeneration = ticket.Generation
	a.SnapshotIdentitySHA256 = ticket.SnapshotIdentitySHA256
	return f, &temporaryStatusReader{value: RuntimeTemporaryTargetExecutionPublication{Authority: a, Collection: ticket.Collection, ObservedAtUnixMS: f.now + 12,
		LiveRecordIDs: []string{ticket.Collection.Entries[0].Record.RecordID}}}
}

func readTemporaryStatus(t *testing.T, f temporaryTargetAuthorityFixture, reader RuntimeTemporaryTargetExecutionReader) RuntimeTemporaryTargetRouteReadResult {
	t.Helper()
	result, err := f.svc.readRuntimeTemporaryTargetRouteWithExecution(context.Background(), RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.request.ProfileID, Target: &f.request.Observation.Target}, func() time.Time { return time.UnixMilli(f.now + 12) }, reader)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestTemporaryTargetStatusRequiresExactIssuedAndValidatedNativePublication(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryStatusRequiresActualOpaqueInstalledHolderAndRetirementAck", TestScopedTemporaryStatusRequiresActualOpaqueInstalledHolderAndRetirementAck)
	t.Run("current-public/TestScopedTemporaryStatusSourceRecordCancelAndFinalClockMatrix", TestScopedTemporaryStatusSourceRecordCancelAndFinalClockMatrix)
	t.Run("current-public/TestScopedTemporaryCatalogReplacementAndForwardContentABARejectOldAuthority", TestScopedTemporaryCatalogReplacementAndForwardContentABARejectOldAuthority)
}

func TestTemporaryTargetStatusRejectsStaleForgedOrUncertainRead(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryStatusRequiresActualOpaqueInstalledHolderAndRetirementAck", TestScopedTemporaryStatusRequiresActualOpaqueInstalledHolderAndRetirementAck)
	t.Run("current-public/TestScopedTemporaryStatusSourceRecordCancelAndFinalClockMatrix", TestScopedTemporaryStatusSourceRecordCancelAndFinalClockMatrix)
}

func TestTemporaryTargetStatusClearLearningRetainsIndependentInstallationWitness(t *testing.T) {
	// Current public scoped capability assertions replace the old named-plan
	// authority. This is assertion reuse, not additional unique coverage or
	// proof of native actors, actual fake-pool classification or Android.
	t.Run("current-public/TestScopedTemporaryStatusRequiresActualOpaqueInstalledHolderAndRetirementAck", TestScopedTemporaryStatusRequiresActualOpaqueInstalledHolderAndRetirementAck)
	t.Run("current-public/TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse", TestScopedTemporaryTargetLearningClearRetainsDirectiveHolderAndUse)
}
