package contractschema

import (
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"testing"
)

func TestTargetTransferControlIsTypedAndZeroFalseSurviveAsFrozenMetadata(t *testing.T) {
	_, files := loadSchema(t)
	assertExactFields(t, messageDescriptor(t, files, "SetRuntimeTargetTransferPausedRequest"), map[protoreflect.Name]protoreflect.FieldNumber{
		"profile_id": 1, "target": 2, "expected_configuration_revision": 3, "expected_control_revision": 4, "paused": 5})
	command := &pb.SetRuntimeTargetTransferPausedRequest{ProfileId: "profile-home", Target: &pb.RuntimeTargetIdentity{Kind: "domain", Value: "empty.example", Port: 443, Protocol: "tcp", Family: "any"}, ExpectedConfigurationRevision: "frozen-config", ExpectedControlRevision: proto.Uint64(0), Paused: proto.Bool(false)}
	original := &pb.TargetOperationIntent{IntentId: "toi1_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Command: &pb.TargetOperationIntent_TargetTransferControl{TargetTransferControl: &pb.PendingTargetTransferControlIntent{Command: command, MutationRef: &pb.MutationRef{Operation: pb.Operation_OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED, LogicalId: "old-reference"}}}}
	b, e := proto.Marshal(original)
	if e != nil {
		t.Fatal(e)
	}
	restored := new(pb.TargetOperationIntent)
	if e = proto.Unmarshal(b, restored); e != nil {
		t.Fatal(e)
	}
	if !proto.Equal(original, restored) || restored.GetTargetTransferControl().Command.ExpectedControlRevision == nil || restored.GetTargetTransferControl().Command.Paused == nil {
		t.Fatal("zero/false or frozen intent lost")
	}
	if int(pb.Operation_OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED) != 165 {
		t.Fatal("operation number drift")
	}
	if f := messageDescriptor(t, files, "ReadRuntimeTargetEvidenceResponse").Fields().ByName("transfer_control"); f == nil || f.Number() != 18 || f.Message().FullName() != contractPackage+"RuntimeTargetTransferControl" {
		t.Fatal("independent control read projection drift")
	}
	if f := messageDescriptor(t, files, "QueryMutationResponse").Fields().ByName("target_transfer_control"); f == nil || f.Number() != 8 {
		t.Fatal("query receipt omitted")
	}
	for _, name := range []protoreflect.Name{"RuntimeTargetTransferControl", "RuntimeTargetTransferControlMutationResult"} {
		m := messageDescriptor(t, files, name)
		for _, forbidden := range []protoreflect.Name{"grant", "lease", "native_runtime_token", "trial_identity", "execution_current"} {
			if m.Fields().ByName(forbidden) != nil {
				t.Fatal("control DTO became execution authority", name, forbidden)
			}
		}
	}
}
