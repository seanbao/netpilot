package mihomo

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
	"google.golang.org/protobuf/proto"
)

// Actual public binary commands use the parsed/imported original YAML catalog,
// genuine settled ordinary socket and exact native actors. Only the TUN host
// lifecycle and closed loopback proxy/origin are fixtures; no fake native port
// or caller asserted installed/completed boolean is used.
func TestTemporaryScopedPublicBinaryActualNativeSocketCycle(t *testing.T) {
	socks := newScopedSOCKSFixture(t)
	f, observed, _ := temporaryScopedRealFixture(t, socks)
	e := controlv1.NewExecutor(f.service)
	e.TemporaryTargetReader = runtimecatalog.NewTemporaryTargetReader(runtimecatalog.TemporaryTargetNativePort{PrepareScoped: PrepareRuntimeTemporaryTargetScoped, PrepareComparison: PrepareRuntimeTemporaryTargetScopedComparison, PrepareRecord: PrepareRuntimeTemporaryTargetScopedRecord, ReadScopedExecution: ReadRuntimeTemporaryTargetScopedExecution, ReadScopedComparison: ReadRuntimeTemporaryTargetScopedComparison})
	var installed *TemporaryTargetScopedExecutionCollection
	e.RefreshScopedTemporaryTargets = func(ctx context.Context, svc *appservice.Service, profile string) error {
		if svc != f.service || profile != f.profile.ID {
			return appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		next, _ := temporaryScopedRealCollection(t, f, observed)
		if err := InstallTemporaryTargetScopedExecutionCollection(ctx, next, installed); err != nil {
			return err
		}
		installed = next
		return nil
	}
	call := func(label string, request *pb.ExecuteRequest, ref *pb.MutationRef) *pb.ExecuteResponse {
		t.Helper()
		protocol, fingerprint, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "actual-native-"+label, time.Now().Add(time.Minute).UnixMilli()
		envelope := &pb.RequestEnvelope{ProtocolVersion: &protocol, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline, MutationRef: ref, Request: &pb.RequestEnvelope_Execute{Execute: request}}
		raw, err := proto.Marshal(envelope)
		if err != nil {
			t.Fatal(err)
		}
		output := e.Execute(t.Context(), raw)
		response := new(pb.ResponseEnvelope)
		if err := proto.Unmarshal(output, response); err != nil || response.GetError() != nil {
			t.Fatal(label, err, response.GetError())
		}
		if dir := os.Getenv("NETPILOT_SCOPED_TEMPORARY_NATIVE_EXPORT_DIR"); dir != "" {
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			for suffix, data := range map[string][]byte{"request.pb": raw, "response.pb": output} {
				if err := os.WriteFile(filepath.Join(dir, label+"."+suffix), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
		return response.GetExecute()
	}
	mutation := func(operation pb.Operation, message proto.Message, nonce uint64) *pb.MutationRef {
		t.Helper()
		payload, err := controlv1.CanonicalMutationPayload(message)
		if err != nil {
			t.Fatal(err)
		}
		created, expires := time.Now().Add(-time.Minute).UnixMilli(), time.Now().Add(time.Hour).UnixMilli()
		return &pb.MutationRef{Operation: operation, LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, nonce), PayloadFingerprint: fmt.Sprintf("sha256:%x", sha256.Sum256(payload)), CreatedUnixMs: created, ExpiresUnixMs: expires}
	}
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	review := call("grant-review", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewEnhancementGrant{PreviewEnhancementGrant: &pb.PreviewEnhancementGrantRequest{ProfileId: f.profile.ID,
		ExpectedStateVersion: &pb.StateVersion{Lineage: config.StateVersion.Lineage, Generation: config.StateVersion.Generation}, ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySha256: f.catalog.Catalog.IdentitySHA256,
		Scope: &pb.PreviewEnhancementGrantRequest_Group{Group: &pb.EnhancementGrantGroupReference{GroupName: "Review"}}, Permissions: &pb.EnhancementGrantPermissionIntent{WithinOriginalGroup: proto.Bool(true), DirectToProxy: proto.Bool(false), ProxyToDirect: proto.Bool(false), ActiveProbe: proto.Bool(false), Hedge: proto.Bool(false)}}}}, nil).GetPreviewEnhancementGrant().GetReview()
	if review == nil || review.ReviewId == "" {
		t.Fatal("real public review missing")
	}
	confirm := &pb.ConfirmEnhancementGrantRequest{ProfileId: f.profile.ID, ReviewId: review.ReviewId, ReviewSha256: review.ReviewSha256, ExpectedSlotRevision: review.SlotRevision, ExpectedCollectionRevision: review.CollectionRevision}
	confirmed := call("grant-confirm", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ConfirmEnhancementGrant{ConfirmEnhancementGrant: confirm}}, mutation(pb.Operation_OPERATION_CONFIRM_ENHANCEMENT_GRANT, confirm, 49851)).GetConfirmEnhancementGrant()
	if confirmed.GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatal("real public confirm failed", confirmed)
	}
	config = enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	target := observed.target.Identity
	targetPB := &pb.RuntimeTargetIdentity{Kind: string(target.Kind), Value: target.Value, Port: uint32(target.Port), Protocol: string(target.Protocol), Family: string(target.Family)}
	read := func(label string) *pb.ReadRuntimeTemporaryTargetRouteResponse {
		return call(label, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeTemporaryTargetRoute{ReadRuntimeTemporaryTargetRoute: &pb.ReadRuntimeTemporaryTargetRouteRequest{Selector: &pb.ReadRuntimeTemporaryTargetRouteRequest_TargetSlot{TargetSlot: &pb.RuntimeTemporaryTargetSlotSelector{ProfileId: f.profile.ID, Target: targetPB}}}}}, nil).GetReadRuntimeTemporaryTargetRoute()
	}
	empty := read("empty")
	q := &pb.PreviewRuntimeTemporaryTargetRouteRequest{ProfileId: f.profile.ID, ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedSlotRevision: empty.SlotRevision, DurationSeconds: 300,
		Scoped: &pb.RuntimeTemporaryTargetScopedReference{ExpectedStateVersion: &pb.StateVersion{Lineage: config.StateVersion.Lineage, Generation: config.StateVersion.Generation}, CatalogIdentitySha256: f.catalog.Catalog.IdentitySHA256,
			ObservationReference: observed.native.Facts().Reference, Target: targetPB, GrantRecordId: confirmed.Result.RecordId, GrantRecordRevision: confirmed.Result.Revision, GrantRecordSha256: confirmed.Result.RecordSha256, GrantSlotRevision: confirmed.Result.SlotRevision}}
	choices := call("choices", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewRuntimeTemporaryTargetRoute{PreviewRuntimeTemporaryTargetRoute: q}}, nil).GetPreviewRuntimeTemporaryTargetRoute()
	if choices.Scoped == nil || len(choices.Scoped.Candidates) != 2 || choices.PreviewId != "" {
		t.Fatal("public choices minted preview or lost actual branches", choices)
	}
	for _, candidate := range choices.Scoped.Candidates {
		if strings.Join(candidate.AdapterChain, "/") == "healthy-alt/Review" {
			q.SelectedCandidateReference = candidate.CandidateReference
		}
	}
	if q.SelectedCandidateReference == "" {
		t.Fatal("actual exact alternate absent")
	}
	preview := call("preview", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewRuntimeTemporaryTargetRoute{PreviewRuntimeTemporaryTargetRoute: q}}, nil).GetPreviewRuntimeTemporaryTargetRoute()
	apply := &pb.ApplyRuntimeTemporaryTargetRouteRequest{ProfileId: f.profile.ID, ExpectedSlotRevision: preview.SlotRevision, PreviewId: preview.PreviewId, PreviewSha256: preview.PreviewSha256}
	applyRef := mutation(pb.Operation_OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE, apply, 49852)
	applyRequest := &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ApplyRuntimeTemporaryTargetRoute{ApplyRuntimeTemporaryTargetRoute: apply}}
	applied := call("apply", applyRequest, applyRef).GetApplyRuntimeTemporaryTargetRoute()
	if applied.GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED || installed == nil || !installed.Installed() {
		t.Fatal("public Apply did not publish actual holder", applied)
	}
	if replay := call("apply-replay", applyRequest, applyRef).GetApplyRuntimeTemporaryTargetRoute(); !proto.Equal(replay, applied) {
		t.Fatal("same ref reissued business record")
	}
	active := read("active")
	if len(active.Records) != 1 || active.Records[0].ExecutionStatus.GetState() != pb.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE {
		t.Fatal("actual public active status", active)
	}
	body, m, err := temporaryScopedExchange(t)
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution == nil || socks.httpRequests.Load() != 2 {
		t.Fatal("actual future socket/body", err)
	}
	rows := DrainRuntimeTemporaryTargetScopedUses(128)
	if len(rows) != 1 {
		t.Fatal("actual use missing")
	}
	uses, err := f.service.ReportRuntimeScopedTemporaryTargetUses(t.Context(), f.profile.ID, rows)
	if err != nil || uses.AcceptedCount != 1 {
		t.Fatal("real opaque use report", err, uses)
	}
	AcknowledgeRuntimeTemporaryTargetScopedUses(rows, uses)
	history := read("used")
	if len(history.Records[0].ScopedRecentUses) != 1 || history.ConfigurationRevision != empty.ConfigurationRevision {
		t.Fatal("public use/config boundary", history)
	}
	r := applied.Result
	revoke := &pb.RevokeRuntimeTemporaryTargetRouteRequest{ProfileId: f.profile.ID, RecordId: r.RecordId, ExpectedRecordRevision: r.RecordRevision, ExpectedRecordSha256: r.RecordSha256, ExpectedSlotRevision: r.SlotRevision}
	revoked := call("revoke", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_RevokeRuntimeTemporaryTargetRoute{RevokeRuntimeTemporaryTargetRoute: revoke}}, mutation(pb.Operation_OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE, revoke, 49853)).GetRevokeRuntimeTemporaryTargetRoute()
	if revoked.Result.GetState() != pb.RuntimeTemporaryTargetRouteState_RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED {
		t.Fatal("public revoke failed", revoked)
	}
	inactive := read("inactive")
	if inactive.Records[0].ExecutionStatus.GetState() != pb.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE || installed.private.binding.CollectionEpoch <= active.TemporaryRoutesEpoch {
		t.Fatal("actual public empty collection ACK", inactive)
	}
	if body, m, err := temporaryScopedExchange(t); err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) || m.RouteScopedExecution != nil || socks.httpRequests.Load() != 3 {
		t.Fatal("revoke did not preserve ordinary future flow", err)
	}
}
