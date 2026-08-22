package controlv1

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestMutationQueryChecksCompleteRefBeforeRecoveringReservedBusiness(t *testing.T) {
	for _, grant := range []bool{false, true} {
		name := "clear"
		if grant {
			name = "confirm"
		}
		t.Run(name, func(t *testing.T) {
			f := newEnhancementControlFixture(t, true)
			cache := readScopedCacheForTest(t, f, &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 8}}}).GetExecute().GetReadRuntimeEnhancementTargetCache()
			var envelope *pb.RequestEnvelope
			operation := appservice.CoreMutationClearEnhancementTargetCache
			if grant {
				envelope = enhancementControlConfirm(t, f.preview(t, f.previewRequest(true)), 863501)
				operation = appservice.CoreMutationConfirmEnhancementGrant
			} else {
				q := &pb.ClearRuntimeEnhancementTargetCacheRequest{ProfileId: f.profile, ExpectedCacheRevision: cache.CacheRevision, Scope: &pb.ClearRuntimeEnhancementTargetCacheRequest_All{All: &pb.ClearAllEnhancementTargetCache{}}}
				envelope = runtimeMutationEnvelopeForTest(t, time.Now(), "pending-clear", pb.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE, q, 863500)
			}
			var payload proto.Message = envelope.GetExecute().GetClearRuntimeEnhancementTargetCache()
			if grant {
				payload = envelope.GetExecute().GetConfirmEnhancementGrant()
			}
			canonical, err := CanonicalMutationPayload(payload)
			if err != nil {
				t.Fatal(err)
			}
			ref := envelope.MutationRef
			// Cancellation after admission leaves a real SQLite reservation, not
			// a manually inserted journal row or simulated recovery outcome.
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			reserved, err := f.svc.ExecuteCoreMutation(ctx, appservice.CoreMutationExecuteRequest{
				LogicalID: ref.LogicalId, Operation: operation, PayloadFingerprint: ref.PayloadFingerprint,
				PayloadSHA256: strings.TrimPrefix(ref.PayloadFingerprint, "sha256:"), Payload: canonical,
				CreatedUnixMS: ref.CreatedUnixMs, ExpiresUnixMS: ref.ExpiresUnixMs,
			})
			if err != nil || reserved == nil || reserved.State != appservice.MutationStateReserved || reserved.Terminal {
				t.Fatal("cancelled admission did not leave a recoverable reservation", reserved, err)
			}
			before, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
			if err != nil {
				t.Fatal(err)
			}
			for _, badKind := range []string{"fingerprint", "operation", "created", "expires"} {
				bad := proto.Clone(ref).(*pb.MutationRef)
				switch badKind {
				case "fingerprint":
					bad.PayloadFingerprint = "sha256:" + strings.Repeat("f", 64)
				case "operation":
					bad.Operation = pb.Operation_OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE
				case "created":
					bad.CreatedUnixMs++
				case "expires":
					bad.ExpiresUnixMs--
				}
				response := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "wrong-ref-query", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: bad}}}))
				if response.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CONFLICT || response.GetExecute() != nil {
					t.Fatal("wrong "+badKind+" was not rejected", response)
				}
				pending, err := f.svc.QueryCoreMutation(context.Background(), appservice.CoreMutationQueryRequest{LogicalID: ref.LogicalId})
				current, readErr := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
				currentCache := readScopedCacheForTest(t, f, &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 8}}}).GetExecute().GetReadRuntimeEnhancementTargetCache()
				if err != nil || readErr != nil || pending.State != appservice.MutationStateReserved || current.StateVersion != before.StateVersion || current.ConfigurationRevision != before.ConfigurationRevision || currentCache.CacheRevision != cache.CacheRevision || len(f.read(t).Slots) != 0 {
					t.Fatal("wrong "+badKind+" recovered business or changed authority/cache", pending, err, readErr)
				}
			}
			correct := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "exact-ref-query", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: ref}}}))
			if correct.GetError() != nil || correct.GetExecute().GetQueryMutation().GetReceipt().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED {
				t.Fatal("exact original ref no longer recovers normally", correct)
			}
			if grant {
				if len(f.read(t).Slots) != 1 || correct.GetExecute().GetQueryMutation().EnhancementGrant == nil {
					t.Fatal("exact confirm ref lost its original consent transaction", correct)
				}
			} else if currentCache := readScopedCacheForTest(t, f, &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 8}}}).GetExecute().GetReadRuntimeEnhancementTargetCache(); currentCache.CacheRevision == cache.CacheRevision || correct.GetExecute().GetQueryMutation().EnhancementTargetCache == nil {
				t.Fatal("exact clear ref did not install its original clear barrier", correct)
			}
		})
	}
}
