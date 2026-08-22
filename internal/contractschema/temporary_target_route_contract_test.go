package contractschema

import (
	"testing"

	contract "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestTemporaryTargetRouteOperationNumbersAndMutationSeparation(t *testing.T) {
	for operation, number := range map[contract.Operation]int32{
		contract.Operation_OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE:    146,
		contract.Operation_OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE: 147,
		contract.Operation_OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE:   148,
		contract.Operation_OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE:  149,
	} {
		if int32(operation) != number {
			t.Fatalf("operation identity changed: %v", operation)
		}
	}
	fields := (&contract.ExecuteRequest{}).ProtoReflect().Descriptor().Oneofs().ByName("operation").Fields()
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{
		"read_runtime_temporary_target_route": 146, "preview_runtime_temporary_target_route": 147,
		"apply_runtime_temporary_target_route": 148, "revoke_runtime_temporary_target_route": 149,
	} {
		f := fields.ByName(name)
		if f == nil || f.Number() != number {
			t.Fatalf("missing typed operation %s", name)
		}
	}
	// A persisted pending operation must remain metadata after transport/reopen,
	// never silently become a new execution or reuse the clear/verification arm.
	for _, pending := range []*contract.TargetOperationIntent{
		{Command: &contract.TargetOperationIntent_TemporaryRouteApply{TemporaryRouteApply: &contract.PendingTemporaryTargetRouteApplyIntent{
			Command:     &contract.ApplyRuntimeTemporaryTargetRouteRequest{ProfileId: "profile-a", PreviewId: "reviewed-preview", PreviewSha256: "reviewed-digest", ExpectedSlotRevision: "read-empty-slot"},
			MutationRef: &contract.MutationRef{LogicalId: "retained-apply", Operation: contract.Operation_OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE},
		}}},
		{Command: &contract.TargetOperationIntent_TemporaryRouteRevoke{TemporaryRouteRevoke: &contract.PendingTemporaryTargetRouteRevokeIntent{
			Command:     &contract.RevokeRuntimeTemporaryTargetRouteRequest{ProfileId: "profile-a", RecordId: "exact-record", ExpectedRecordRevision: 9007199254740993, ExpectedRecordSha256: "reviewed-digest", ExpectedSlotRevision: "read-active-slot"},
			MutationRef: &contract.MutationRef{LogicalId: "retained-revoke", Operation: contract.Operation_OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE},
		}}},
	} {
		request := &contract.ExecuteRequest{Operation: &contract.ExecuteRequest_TargetOperationIntent{TargetOperationIntent: &contract.TargetOperationIntentRequest{
			Action: &contract.TargetOperationIntentRequest_Create{Create: &contract.CreateTargetOperationIntent{ExpectedRevision: "observed-intent-slot", Intent: pending}},
		}}}
		body, err := proto.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		var decoded contract.ExecuteRequest
		if err := proto.Unmarshal(body, &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.GetApplyRuntimeTemporaryTargetRoute() != nil || decoded.GetRevokeRuntimeTemporaryTargetRoute() != nil ||
			decoded.GetClearRuntimeTargetEvidence() != nil || decoded.GetVerifyRuntimeTarget() != nil ||
			!proto.Equal(pending, decoded.GetTargetOperationIntent().GetCreate().GetIntent()) {
			t.Fatal("pending command was changed or promoted to execution")
		}
	}
}

func TestTemporaryTargetAddressConjunctionAndRuleZeroSurviveWire(t *testing.T) {
	zero := uint32(0)
	scope := &contract.RuntimeTemporaryTargetMatchScope{Scope: &contract.RuntimeTemporaryTargetMatchScope_DomainAndVerifiedAddresses{
		DomainAndVerifiedAddresses: &contract.RuntimeTemporaryTargetDomainAddresses{
			Target:    &contract.RuntimeTargetIdentity{Kind: "domain", Value: "download.example", Port: 443, Protocol: "tcp", Family: "ipv4"},
			Addresses: []*contract.RuntimeTemporaryTargetVerifiedAddress{{Address: "8.8.8.8", VerificationIdentitySha256: "retained-proof", VerifiedAtUnixMs: 1000, ValidUntilUnixMs: 1100}},
		},
	}}
	request := &contract.ReadRuntimeTemporaryTargetRouteResponse{Records: []*contract.RuntimeTemporaryTargetRouteRecord{{
		RecordId: "exact-record", RecordRevision: 9007199254740993, MatchScope: scope,
		Authority: &contract.RuntimeTemporaryTargetRouteAuthority{NativeEpoch: 9007199254740995,
			Rule: &contract.RuntimeTemporaryTargetRuleBinding{RuleSpace: "main", RuleIndex: &zero}},
		State:           contract.RuntimeTemporaryTargetRouteState_RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE,
		ExecutionStatus: &contract.RuntimeTemporaryTargetRouteExecutionStatus{State: contract.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL},
	}}}
	encoded, err := proto.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	var restored contract.ReadRuntimeTemporaryTargetRouteResponse
	if err := proto.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(request, &restored) {
		t.Fatal("transport lost exact address scope, integer identity or desired/effective separation")
	}
	r := restored.Records[0]
	if r.Authority.Rule.RuleIndex == nil || *r.Authority.Rule.RuleIndex != 0 || r.MatchScope.GetExactTarget() != nil ||
		r.MatchScope.GetDomainAndVerifiedAddresses().GetTarget().GetValue() != "download.example" ||
		len(r.MatchScope.GetDomainAndVerifiedAddresses().GetAddresses()) != 1 {
		t.Fatal("exact conjunction or index-zero presence was broadened")
	}
}

func TestScopedTemporaryPendingContextIsDisplayOnlyAndPreservesExactUnsignedFacts(t *testing.T) {
	zero := uint32(0)
	display := &contract.RuntimeTemporaryTargetScopedContext{SchemaVersion: 1, BindingOrdinal: 7, ActualRuleIndex: &zero,
		Grant:                    &contract.RuntimeTemporaryTargetScopedGrant{RecordRevision: ^uint64(0)},
		SelectedCandidate:        &contract.RuntimeTemporaryTargetScopedCandidate{CandidateReference: "retained-native-branch"},
		OriginalObservedAtUnixMs: 100, ObservationValidUntilUnixMs: 30100, IssuedAtUnixMs: 110, ValidUntilUnixMs: 30000}
	for _, pending := range []*contract.TargetOperationIntent{
		{Command: &contract.TargetOperationIntent_TemporaryRouteApply{TemporaryRouteApply: &contract.PendingTemporaryTargetRouteApplyIntent{
			Command: &contract.ApplyRuntimeTemporaryTargetRouteRequest{ProfileId: "p", PreviewId: "original-preview"}, ReviewedScopedContext: display,
			MutationRef: &contract.MutationRef{LogicalId: "original-exact-apply"}, ReviewedDurationSeconds: 900}}},
		{Command: &contract.TargetOperationIntent_TemporaryRouteRevoke{TemporaryRouteRevoke: &contract.PendingTemporaryTargetRouteRevokeIntent{
			Command:               &contract.RevokeRuntimeTemporaryTargetRouteRequest{ProfileId: "p", RecordId: "original-record", ExpectedRecordRevision: ^uint64(0)},
			ReviewedScopedContext: display, MutationRef: &contract.MutationRef{LogicalId: "original-exact-revoke"}}}},
	} {
		request := &contract.ExecuteRequest{Operation: &contract.ExecuteRequest_TargetOperationIntent{TargetOperationIntent: &contract.TargetOperationIntentRequest{
			Action: &contract.TargetOperationIntentRequest_Create{Create: &contract.CreateTargetOperationIntent{ExpectedRevision: "original-host-slot", Intent: pending}}}}}
		raw, err := proto.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		decoded := &contract.ExecuteRequest{}
		if err := proto.Unmarshal(raw, decoded); err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(request, decoded) || decoded.GetApplyRuntimeTemporaryTargetRoute() != nil || decoded.GetRevokeRuntimeTemporaryTargetRoute() != nil {
			t.Fatal("display persistence promoted a new execution or changed exact metadata")
		}
	}
}
