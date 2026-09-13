package controlv1

import (
	"context"
	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
	"strings"
	"testing"
	"time"
)

func TestTargetTransferControlBinaryEmptyTargetPauseReplayQueryResume(t *testing.T) {
	for _, protocol := range []string{"tcp", "udp"} {
		t.Run(protocol, func(t *testing.T) {
			service := appservice.New()
			t.Cleanup(func() { _ = service.Close() })
			profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "transfer-control.yaml", Content: runtimeExecutorProfile})
			if err != nil {
				t.Fatal(err)
			}
			executor := &Executor{Service: service}
			target := &pb.RuntimeTargetIdentity{Kind: "domain", Value: "empty.example", Port: 443, Protocol: protocol, Family: "any"}
			read := func() *pb.ReadRuntimeTargetEvidenceResponse {
				r := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(time.Now(), "transfer-read", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeTargetEvidence{ReadRuntimeTargetEvidence: &pb.ReadRuntimeTargetEvidenceRequest{Selector: &pb.ReadRuntimeTargetEvidenceRequest_FirstPage{FirstPage: &pb.RuntimeTargetEvidenceFirstPage{ProfileId: profile.ID, Target: target, PageSize: 2}}}}}))
				if r.GetError() != nil {
					t.Fatal(r.GetError())
				}
				return r.GetExecute().GetReadRuntimeTargetEvidence()
			}
			before := read()
			if len(before.Items) != 0 || before.TransferControl == nil || before.TransferControl.Paused == nil || before.TransferControl.GetPaused() || before.TransferControl.Revision != 0 {
				t.Fatal("empty TCP omitted explicit independent default", before)
			}
			revision := uint64(0)
			paused := true
			q := &pb.SetRuntimeTargetTransferPausedRequest{ProfileId: profile.ID, Target: target, ExpectedConfigurationRevision: before.ConfigurationRevision, ExpectedControlRevision: &revision, Paused: &paused}
			original := runtimeMutationEnvelopeForTest(t, time.Now(), "transfer-pause", pb.Operation_OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED, q, 97001)
			response := executeEnvelopeForTest(t, executor, original)
			if response.GetError() != nil {
				t.Fatal(response.GetError())
			}
			committed := response.GetExecute().GetSetRuntimeTargetTransferPaused()
			if committed.ProfileId != profile.ID || committed.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED || committed.Result.GetControlRevision() != 1 || !committed.Result.GetPaused() || !committed.Result.AppliesToNewConnections {
				t.Fatal("wrong pause consequence", committed)
			}
			replay := executeEnvelopeForTest(t, executor, original).GetExecute().GetSetRuntimeTargetTransferPaused()
			if !proto.Equal(committed, replay) {
				t.Fatal("replay renewed control", replay)
			}
			queried := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(time.Now(), "transfer-query", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: original.MutationRef}}})).GetExecute().GetQueryMutation()
			if !proto.Equal(queried.TargetTransferControl, committed.Result) || queried.GetCommittedProfileId() != profile.ID {
				t.Fatal("query lost exact consequence", queried)
			}
			after := read()
			if after.ConfigurationRevision != before.ConfigurationRevision || len(after.Items) != 0 || !after.TransferControl.GetPaused() || after.TransferControl.Revision != 1 {
				t.Fatal("pause changed editing config/history", after)
			}
			stale := runtimeMutationEnvelopeForTest(t, time.Now(), "transfer-stale", pb.Operation_OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED, q, 97002)
			if got := executeEnvelopeForTest(t, executor, stale).GetError().GetCode(); got != pb.ErrorCode_ERROR_CODE_CONFLICT {
				t.Fatal("stale CAS accepted", got)
			}
			revision = 1
			paused = false
			q = proto.Clone(q).(*pb.SetRuntimeTargetTransferPausedRequest)
			q.ExpectedControlRevision = &revision
			q.Paused = &paused
			canonical, e := CanonicalMutationPayload(q)
			if e != nil || !strings.Contains(string(canonical), `"paused":false`) {
				t.Fatal("false presence lost", string(canonical), e)
			}
			resumed := executeEnvelopeForTest(t, executor, runtimeMutationEnvelopeForTest(t, time.Now(), "transfer-resume", pb.Operation_OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED, q, 97003))
			if resumed.GetError() != nil || resumed.GetExecute().GetSetRuntimeTargetTransferPaused().GetResult().GetControlRevision() != 2 || read().TransferControl.GetPaused() {
				t.Fatal("resume failed", resumed)
			}
		})
	}
}

func TestTargetTransferControlRejectsMissingPresenceAndUnknownProtocol(t *testing.T) {
	zero := uint64(0)
	no := false
	q := &pb.SetRuntimeTargetTransferPausedRequest{ProfileId: "profile-home", ExpectedConfigurationRevision: "sha256:" + strings.Repeat("a", 64), Target: &pb.RuntimeTargetIdentity{Kind: "domain", Value: "example.test", Port: 443, Protocol: "tcp", Family: "any"}, ExpectedControlRevision: &zero, Paused: &no}
	if e := validateTargetTransferControl(q); e != nil {
		t.Fatal(e)
	}
	b, e := CanonicalMutationPayload(q)
	if e != nil || !strings.Contains(string(b), `"expected_control_revision":0`) || !strings.Contains(string(b), `"paused":false`) {
		t.Fatal("explicit zero/false canonical lost", string(b), e)
	}
	for _, change := range []func(*pb.SetRuntimeTargetTransferPausedRequest){func(v *pb.SetRuntimeTargetTransferPausedRequest) { v.Paused = nil }, func(v *pb.SetRuntimeTargetTransferPausedRequest) { v.ExpectedControlRevision = nil }, func(v *pb.SetRuntimeTargetTransferPausedRequest) { v.Target.Protocol = "sctp" }} {
		bad := proto.Clone(q).(*pb.SetRuntimeTargetTransferPausedRequest)
		change(bad)
		if validateTargetTransferControl(bad) == nil {
			t.Fatal("invalid exact TCP/presence accepted")
		}
	}
}
