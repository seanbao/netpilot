package contractschema

import (
	contract "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
	"testing"
)

func TestTargetIntentSeparatesFrozenCommandsFromExecution(t *testing.T) {
	if contract.Operation_OPERATION_TARGET_OPERATION_INTENT != 227 {
		t.Fatal("wrong Host operation")
	}
	original := &contract.TargetOperationIntent{IntentId: "toi1_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", CreatedUnixMs: 123,
		Command: &contract.TargetOperationIntent_Clear{Clear: &contract.PendingTargetClearIntent{
			Command:     &contract.ClearRuntimeTargetEvidenceRequest{ProfileId: "old-profile", ExpectedScopeEpoch: 42},
			MutationRef: &contract.MutationRef{LogicalId: "old-reference", Operation: contract.Operation_OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE},
		}}}
	request := &contract.ExecuteRequest{Operation: &contract.ExecuteRequest_TargetOperationIntent{TargetOperationIntent: &contract.TargetOperationIntentRequest{
		Action: &contract.TargetOperationIntentRequest_Create{Create: &contract.CreateTargetOperationIntent{ExpectedRevision: "observed-empty-revision", Intent: original}},
	}}}
	encoded, err := proto.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	restored := &contract.ExecuteRequest{}
	if err := proto.Unmarshal(encoded, restored); err != nil {
		t.Fatal(err)
	}
	if restored.GetClearRuntimeTargetEvidence() != nil || restored.GetVerifyRuntimeTarget() != nil || !proto.Equal(original, restored.GetTargetOperationIntent().GetCreate().GetIntent()) {
		t.Fatal("stored metadata became a current execution command")
	}
	oneof := original.ProtoReflect().Descriptor().Oneofs().ByName("command")
	if oneof.Fields().Len() != 13 || oneof.Fields().ByName("clear").Number() != 10 || oneof.Fields().ByName("verification").Number() != 11 ||
		oneof.Fields().ByName("temporary_route_apply").Number() != 12 || oneof.Fields().ByName("temporary_route_revoke").Number() != 13 || oneof.Fields().ByName("persistent_repair_apply").Number() != 14 || oneof.Fields().ByName("persistent_repair_revoke").Number() != 15 || oneof.Fields().ByName("persistent_repair_enabled").Number() != 16 || oneof.Fields().ByName("profile_repair_input_delete").Number() != 17 ||
		oneof.Fields().ByName("enhancement_cache_clear").Number() != 18 || oneof.Fields().ByName("enhancement_cache_restore").Number() != 19 ||
		oneof.Fields().ByName("enhancement_grant_confirm").Number() != 20 || oneof.Fields().ByName("enhancement_grant_revoke").Number() != 21 ||
		oneof.Fields().ByName("target_transfer_control").Number() != 22 {
		t.Fatal("frozen command oneof drift")
	}
	del := (&contract.DeleteTargetOperationIntent{}).ProtoReflect().Descriptor().Fields()
	for name, number := range map[string]int{"expected_revision": 1, "expected_intent_id": 2, "expected_intent_sha256": 3} {
		found := false
		for i := 0; i < del.Len(); i++ {
			if string(del.Get(i).Name()) == name && int(del.Get(i).Number()) == number {
				found = true
			}
		}
		if !found {
			t.Fatal("conditional delete fence missing", name)
		}
	}
}

func TestScopedCachePendingCommandsRoundTripOnlyAsHostMetadata(t *testing.T) {
	for _, original := range []*contract.TargetOperationIntent{
		{IntentId: "toi1_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Command: &contract.TargetOperationIntent_EnhancementCacheClear{EnhancementCacheClear: &contract.PendingEnhancementTargetCacheClearIntent{
			Command:     &contract.ClearRuntimeEnhancementTargetCacheRequest{ProfileId: "old-profile", ExpectedCacheRevision: "frozen-raw-CAS", Scope: &contract.ClearRuntimeEnhancementTargetCacheRequest_Target{Target: &contract.RuntimeTargetIdentity{Kind: "domain", Value: "example.com", Port: 443, Protocol: "tcp", Family: "any"}}},
			MutationRef: &contract.MutationRef{LogicalId: "frozen-clear-ref", Operation: contract.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE},
		}}},
		{IntentId: "toi1_bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Command: &contract.TargetOperationIntent_EnhancementCacheRestore{EnhancementCacheRestore: &contract.PendingEnhancementTargetCacheRestoreIntent{
			Command:     &contract.RestoreRuntimeEnhancementTargetCacheRequest{ProfileId: "old-profile", ExpectedCacheRevision: "frozen-raw-CAS", SnapshotId: "original-snapshot"},
			MutationRef: &contract.MutationRef{LogicalId: "frozen-restore-ref", Operation: contract.Operation_OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE},
		}}},
	} {
		request := &contract.ExecuteRequest{Operation: &contract.ExecuteRequest_TargetOperationIntent{TargetOperationIntent: &contract.TargetOperationIntentRequest{Action: &contract.TargetOperationIntentRequest_Create{Create: &contract.CreateTargetOperationIntent{ExpectedRevision: "observed-empty-revision", Intent: original}}}}}
		wire, err := proto.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		var restored contract.ExecuteRequest
		if err := proto.Unmarshal(wire, &restored); err != nil {
			t.Fatal(err)
		}
		if restored.GetClearRuntimeEnhancementTargetCache() != nil || restored.GetRestoreRuntimeEnhancementTargetCache() != nil ||
			!proto.Equal(original, restored.GetTargetOperationIntent().GetCreate().GetIntent()) {
			t.Fatal("saved cache metadata became an executable command or lost its frozen reference")
		}
	}
}
