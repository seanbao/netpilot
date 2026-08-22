package controlv1

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestScopedTemporaryCompositionCommitReplayQueryReadAndRevoke(t *testing.T) {
	f, _, q := newScopedTemporaryControlFixture(t)
	calls := 0
	f.e.RefreshScopedTemporaryTargets = func(ctx context.Context, svc *appservice.Service, profile string) error {
		calls++
		deadline, has := ctx.Deadline()
		if svc != f.svc || profile != f.profile || !has || time.Until(deadline) > 2*time.Second || ctx.Err() != nil {
			t.Fatal("composition lost trusted Service/profile or bounded context")
		}
		// Real Core read would deadlock if composition ran under its mutex.
		if _, err := svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: profile}); err != nil {
			t.Fatal(err)
		}
		return errors.New("controlled native installation unavailable")
	}
	q.SelectedCandidateReference = "fixture-branch:selected"
	preview := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "composition-preview", &pb.ExecuteRequest{
		Operation: &pb.ExecuteRequest_PreviewRuntimeTemporaryTargetRoute{PreviewRuntimeTemporaryTargetRoute: q}})).GetExecute().GetPreviewRuntimeTemporaryTargetRoute()
	if preview == nil || calls != 0 {
		t.Fatal("preview installed a directive", preview, calls)
	}
	apply := scopedTemporaryCommand(t, &pb.ApplyRuntimeTemporaryTargetRouteRequest{ProfileId: f.profile, PreviewId: preview.PreviewId,
		PreviewSha256: preview.PreviewSha256, ExpectedSlotRevision: preview.SlotRevision}, 982220)
	committed := executeEnvelopeForTest(t, f.e, apply).GetExecute().GetApplyRuntimeTemporaryTargetRoute()
	if committed == nil || committed.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED || calls != 1 {
		t.Fatal("installation failure obscured durable commit", committed, calls)
	}
	if replay := executeEnvelopeForTest(t, f.e, apply).GetExecute().GetApplyRuntimeTemporaryTargetRoute(); !proto.Equal(replay, committed) || calls != 2 {
		t.Fatal("replay changed durable receipt or omitted independent refresh", replay, calls)
	}
	query := coreReadEnvelopeForTest(time.Now(), "composition-query", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{
		QueryMutation: &pb.QueryMutationRequest{Ref: apply.MutationRef}}})
	queried := executeEnvelopeForTest(t, f.e, query).GetExecute().GetQueryMutation()
	if queried == nil || !proto.Equal(queried.TemporaryTargetRoute, committed.Result) || calls != 3 {
		t.Fatal("query replayed business write or lost exact committed result", queried, calls)
	}
	read := executeEnvelopeForTest(t, f.e, scopedTemporaryReadEnvelope(f.profile, q.Scoped.Target)).GetExecute().GetReadRuntimeTemporaryTargetRoute()
	if read == nil || len(read.Records) != 1 || calls != 4 || read.Records[0].ExecutionStatus.State != pb.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE {
		t.Fatal("failed native refresh fabricated an installation", read, calls)
	}
	r := read.Records[0]
	revoke := scopedTemporaryCommand(t, &pb.RevokeRuntimeTemporaryTargetRouteRequest{ProfileId: f.profile, RecordId: r.RecordId,
		ExpectedRecordRevision: r.RecordRevision, ExpectedRecordSha256: r.RecordSha256, ExpectedSlotRevision: r.SlotRevision}, 982221)
	if revoked := executeEnvelopeForTest(t, f.e, revoke).GetExecute().GetRevokeRuntimeTemporaryTargetRoute(); revoked == nil || revoked.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED || calls != 5 {
		t.Fatal("revoke failed without native acknowledgement", revoked, calls)
	}
	forged := proto.Clone(query).(*pb.RequestEnvelope)
	forged.GetExecute().GetQueryMutation().Ref.PayloadFingerprint = "sha256:" + string(make([]byte, 64))
	if response := executeEnvelopeForTest(t, f.e, forged); response.GetError() == nil || calls != 5 {
		t.Fatal("forged query invoked installation composition", response, calls)
	}
}

func TestScopedTemporaryCompositionPanicDoesNotRewriteCommitAndInvalidReadDoesNotRefresh(t *testing.T) {
	f, _, q := newScopedTemporaryControlFixture(t)
	calls := 0
	f.e.RefreshScopedTemporaryTargets = func(context.Context, *appservice.Service, string) error {
		calls++
		panic("controlled native panic")
	}
	if response := executeEnvelopeForTest(t, f.e, scopedTemporaryReadEnvelope("missing-profile", q.Scoped.Target)); response.GetError() == nil || calls != 0 {
		t.Fatal("invalid profile ran trusted installation", response, calls)
	}
	q.SelectedCandidateReference = "fixture-branch:selected"
	preview := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "composition-panic-preview", &pb.ExecuteRequest{
		Operation: &pb.ExecuteRequest_PreviewRuntimeTemporaryTargetRoute{PreviewRuntimeTemporaryTargetRoute: q}})).GetExecute().GetPreviewRuntimeTemporaryTargetRoute()
	if preview == nil {
		t.Fatal("preview failed")
	}
	apply := scopedTemporaryCommand(t, &pb.ApplyRuntimeTemporaryTargetRouteRequest{ProfileId: f.profile, PreviewId: preview.PreviewId,
		PreviewSha256: preview.PreviewSha256, ExpectedSlotRevision: preview.SlotRevision}, 982222)
	response := executeEnvelopeForTest(t, f.e, apply)
	if committed := response.GetExecute().GetApplyRuntimeTemporaryTargetRoute(); response.GetError() != nil || committed == nil || committed.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED || calls != 1 {
		t.Fatal("native panic changed an already committed Core transaction", response, calls)
	}
}
