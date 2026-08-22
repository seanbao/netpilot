package controlv1

import (
	"testing"
	"time"

	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

func TestTemporaryTargetReadWireDoesNotClaimInstallationAndEnforcesOneSelector(t *testing.T) {
	_, profileID, _, executor := runtimeHostExecutorForTest(t)
	now := time.Now()
	executor.Now = time.Now
	target := &contractv1.RuntimeTargetIdentity{Kind: "domain", Value: "a.example", Port: 443, Protocol: "tcp", Family: "any"}
	request := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReadRuntimeTemporaryTargetRoute{ReadRuntimeTemporaryTargetRoute: &contractv1.ReadRuntimeTemporaryTargetRouteRequest{
		Selector: &contractv1.ReadRuntimeTemporaryTargetRouteRequest_TargetSlot{TargetSlot: &contractv1.RuntimeTemporaryTargetSlotSelector{ProfileId: profileID, Target: target}}}}}
	envelope := coreReadEnvelopeForTest(now, "temporary-empty", request)
	response := executeEnvelopeForTest(t, executor, envelope)
	value := response.GetExecute().GetReadRuntimeTemporaryTargetRoute()
	if response.GetError() != nil || value == nil || !value.Complete || len(value.Records) != 0 || value.SlotRevision == "" || value.TemporaryRoutesEpoch == 0 ||
		value.EmptySlotExecutionStatus.GetState() != contractv1.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE {
		t.Fatal(response)
	}
	for _, malformed := range []*contractv1.ReadRuntimeTemporaryTargetRouteRequest{
		{}, {Selector: &contractv1.ReadRuntimeTemporaryTargetRouteRequest_Record{Record: &contractv1.RuntimeTemporaryTargetRecordSelector{ProfileId: profileID}}},
		{Selector: &contractv1.ReadRuntimeTemporaryTargetRouteRequest_TargetSlot{TargetSlot: &contractv1.RuntimeTemporaryTargetSlotSelector{ProfileId: profileID}}},
	} {
		changed := proto.Clone(envelope).(*contractv1.RequestEnvelope)
		changed.GetExecute().Operation = &contractv1.ExecuteRequest_ReadRuntimeTemporaryTargetRoute{ReadRuntimeTemporaryTargetRoute: malformed}
		if got := executeEnvelopeForTest(t, executor, changed).GetError().GetCode(); got != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatal(got)
		}
	}
	changed := proto.Clone(envelope).(*contractv1.RequestEnvelope)
	changed.MutationRef = &contractv1.MutationRef{}
	if got := executeEnvelopeForTest(t, executor, changed).GetError().GetCode(); got != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatal("read accepted mutation ref", got)
	}
}

func TestTemporaryTargetMutationRequiresTypedReferenceBeforeCoreReservation(t *testing.T) {
	_, profileID, _, executor := runtimeHostExecutorForTest(t)
	now := time.Now()
	executor.Now = time.Now
	for _, request := range []*contractv1.ExecuteRequest{
		{Operation: &contractv1.ExecuteRequest_ApplyRuntimeTemporaryTargetRoute{ApplyRuntimeTemporaryTargetRoute: &contractv1.ApplyRuntimeTemporaryTargetRouteRequest{ProfileId: profileID}}},
		{Operation: &contractv1.ExecuteRequest_RevokeRuntimeTemporaryTargetRoute{RevokeRuntimeTemporaryTargetRoute: &contractv1.RevokeRuntimeTemporaryTargetRouteRequest{ProfileId: profileID}}},
	} {
		envelope := coreReadEnvelopeForTest(now, "temporary-no-ref", request)
		if got := executeEnvelopeForTest(t, executor, envelope).GetError().GetCode(); got != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatal(got)
		}
		envelope.MutationRef = &contractv1.MutationRef{Operation: contractv1.Operation_OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE}
		if got := executeEnvelopeForTest(t, executor, envelope).GetError().GetCode(); got != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatal("different operation accepted", got)
		}
	}
}
