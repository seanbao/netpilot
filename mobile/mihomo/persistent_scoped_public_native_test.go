package mihomo

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"google.golang.org/protobuf/proto"
)

// Raw optional exports are produced by THIS current public binary execution.
// They never refresh an old fixture header/hash or claim Android/VPN proof.
func TestPersistentScopedPublicBinaryActualNativeBodyCycle(t *testing.T) {
	f, _ := persistentScopedActualFixture(t)
	permissions := &pb.RuntimeScopedPersistentPermissionIntent{WithinOriginalGroup: proto.Bool(true), AllowSelectedOtherRoot: proto.Bool(false), DirectToProxy: proto.Bool(false), ProxyToDirect: proto.Bool(false)}
	persistentScopedPublicCycle(t, f, permissions, "Review", "healthy-alt")
}

func persistentScopedPublicCycle(t *testing.T, f nativeScopedComparisonFixture, permissions *pb.RuntimeScopedPersistentPermissionIntent, root, member string) *pb.RuntimePersistentRepairRecord {
	t.Helper()
	e := controlv1.NewExecutor(f.f.service)
	e.TemporaryTargetReader = persistentScopedActualReader()
	e.RuntimeCatalogReader = temporaryScopedActualReader()
	var installed *PersistentRepairScopedExecutionCollection
	e.RefreshScopedPersistentRepairs = func(ctx context.Context, s *appservice.Service, profile string) error {
		if ctx.Err() != nil || s != f.f.service || profile != f.f.profile.ID {
			return appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		read, err := s.ReadRuntimePersistentRepairs(ctx, profile)
		if err != nil {
			return err
		}
		installed = persistentScopedActualInstall(t, f, read, installed)
		return nil
	}
	call := func(label string, q *pb.ExecuteRequest, ref *pb.MutationRef) *pb.ExecuteResponse {
		t.Helper()
		version, fingerprint, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "actual-persistent-"+label, time.Now().Add(time.Minute).UnixMilli()
		request := &pb.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline, MutationRef: ref, Request: &pb.RequestEnvelope_Execute{Execute: q}}
		raw, err := proto.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		output := e.Execute(t.Context(), raw)
		response := new(pb.ResponseEnvelope)
		if err := proto.Unmarshal(output, response); err != nil || response.GetError() != nil {
			t.Fatal(label, err, response.GetError())
		}
		if dir := os.Getenv("NETPILOT_SCOPED_PERSISTENT_NATIVE_EXPORT_DIR"); dir != "" {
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
	read := func(label string) *pb.ReadRuntimePersistentRepairsResponse {
		return call(label, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimePersistentRepairs{ReadRuntimePersistentRepairs: &pb.ReadRuntimePersistentRepairsRequest{ProfileId: f.f.profile.ID}}}, nil).GetReadRuntimePersistentRepairs()
	}
	empty := read("empty")
	b := f.p.grant.Binding()
	config := enhancementGrantNativeConfig(t, f.f.service, f.f.profile.ID)
	target := f.r.Target
	q := &pb.PreviewRuntimePersistentRepairRequest{ProfileId: f.f.profile.ID, ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedCollectionRevision: empty.CollectionRevision, ComparisonReference: f.r.Ticket.VerificationID, SelectedCandidateReference: f.r.ScopedSelectedCandidateReference,
		Scoped:                &pb.RuntimeTemporaryTargetScopedReference{ExpectedStateVersion: &pb.StateVersion{Lineage: config.StateVersion.Lineage, Generation: config.StateVersion.Generation}, CatalogIdentitySha256: f.f.catalog.Catalog.IdentitySHA256, ObservationReference: f.p.facts.ObservationReference, Target: &pb.RuntimeTargetIdentity{Kind: string(target.Kind), Value: target.Value, Port: uint32(target.Port), Protocol: string(target.Protocol), Family: string(target.Family)}, GrantRecordId: b.RecordID, GrantRecordRevision: b.RecordRevision, GrantRecordSha256: b.RecordSHA256, GrantSlotRevision: b.SlotRevision},
		PersistentPermissions: permissions}
	preview := call("preview", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewRuntimePersistentRepair{PreviewRuntimePersistentRepair: q}}, nil).GetPreviewRuntimePersistentRepair()
	if preview.Scoped == nil || preview.Reviewed != nil || preview.Scoped.Recipe.GetSelectedRoot().GetName() != root || preview.Scoped.Recipe.GetFirstMember().GetName() != member {
		t.Fatal("public actual recipe was lost or downconverted", preview)
	}
	apply := &pb.ApplyRuntimePersistentRepairRequest{ProfileId: f.f.profile.ID, PreviewId: preview.PreviewId, PreviewSha256: preview.PreviewSha256, ExpectedCollectionRevision: preview.CollectionRevision, AcknowledgeExpandedScope: proto.Bool(false), AcknowledgePriority: proto.Bool(false), AcknowledgePersistent: proto.Bool(true)}
	ref := mutation(pb.Operation_OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR, apply, 91921)
	request := &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ApplyRuntimePersistentRepair{ApplyRuntimePersistentRepair: apply}}
	applied := call("apply", request, ref).GetApplyRuntimePersistentRepair()
	if applied.GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED || installed == nil || !installed.Installed() {
		t.Fatal("public apply did not publish actual opaque holder", applied)
	}
	if replay := call("apply-replay", request, ref).GetApplyRuntimePersistentRepair(); !proto.Equal(replay, applied) {
		t.Fatal("public mutation replay changed durable record")
	}
	active := read("active")
	if len(active.Records) != 1 || active.Records[0].Scoped == nil || active.Records[0].Reviewed != nil || active.Records[0].ExecutionStatus.State != "confirmed_active" {
		t.Fatal("public actual installed projection", active)
	}
	body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8"))
	if err != nil || m.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 {
		t.Fatal("public persistent actual next full body", err, m)
	}
	rows := DrainRuntimePersistentRepairScopedUses(128)
	result, err := f.f.service.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.f.profile.ID, rows)
	if err != nil || result.AcceptedCount != 1 {
		t.Fatal("public cycle actual use", err, result)
	}
	AcknowledgeRuntimePersistentRepairScopedUses(rows, result)
	used := read("used")
	if len(used.Records[0].ScopedRecentUses) != 1 || used.Records[0].ScopedRecentUses[0].GetUploadBytes() == 0 || used.ConfigurationRevision != empty.ConfigurationRevision {
		t.Fatal("public native use/config projection", used)
	}
	r := applied.Result
	revoke := &pb.RevokeRuntimePersistentRepairRequest{ProfileId: f.f.profile.ID, RecordId: r.RecordId, ExpectedRecordRevision: r.RecordRevision, ExpectedRecordSha256: r.RecordSha256, ExpectedCollectionRevision: r.CollectionRevision}
	revoked := call("revoke", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_RevokeRuntimePersistentRepair{RevokeRuntimePersistentRepair: revoke}}, mutation(pb.Operation_OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR, revoke, 91922)).GetRevokeRuntimePersistentRepair()
	if revoked.Result.State != pb.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED {
		t.Fatal("public revoke", revoked)
	}
	inactive := read("inactive")
	if inactive.Records[0].ExecutionStatus.State != "confirmed_inactive" {
		t.Fatal("actual empty publication not projected", inactive)
	}
	return inactive.Records[0]
}

func TestPersistentScopedPublicActualApplyCompositionFailureKeepsCommittedReceiptAndExactRecovery(t *testing.T) {
	for _, failure := range []string{"error", "panic"} {
		t.Run(failure, func(t *testing.T) {
			f, p := persistentScopedActualFixture(t)
			e := controlv1.NewExecutor(f.f.service)
			e.TemporaryTargetReader = persistentScopedActualReader()
			refreshes := 0
			e.RefreshScopedPersistentRepairs = func(ctx context.Context, s *appservice.Service, profile string) error {
				refreshes++
				deadline, ok := ctx.Deadline()
				if !ok || time.Until(deadline) > 2*time.Second || s != f.f.service || profile != f.f.profile.ID {
					t.Fatal("trusted callback scope/budget")
				}
				read, err := s.ReadRuntimePersistentRepairs(ctx, profile)
				if err != nil || len(read.Records) != 1 {
					t.Fatal("refresh invoked before actual committed record", err)
				}
				if failure == "panic" {
					panic("controlled actual composition panic")
				}
				return errors.New("controlled actual composition failure")
			}
			call := func(q *pb.ExecuteRequest, ref *pb.MutationRef) *pb.ResponseEnvelope {
				t.Helper()
				version, fingerprint, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "persistent-composition-"+failure, time.Now().Add(time.Minute).UnixMilli()
				raw, err := proto.Marshal(&pb.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline, MutationRef: ref, Request: &pb.RequestEnvelope_Execute{Execute: q}})
				if err != nil {
					t.Fatal(err)
				}
				response := new(pb.ResponseEnvelope)
				if err := proto.Unmarshal(e.Execute(t.Context(), raw), response); err != nil {
					t.Fatal(err)
				}
				return response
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
			apply := &pb.ApplyRuntimePersistentRepairRequest{ProfileId: f.f.profile.ID, PreviewId: p.PreviewID, PreviewSha256: p.PreviewSHA256, ExpectedCollectionRevision: p.CollectionRevision, AcknowledgeExpandedScope: proto.Bool(false), AcknowledgePriority: proto.Bool(false), AcknowledgePersistent: proto.Bool(true)}
			ref := mutation(pb.Operation_OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR, apply, 91971)
			request := &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ApplyRuntimePersistentRepair{ApplyRuntimePersistentRepair: apply}}
			response := call(request, ref)
			applied := response.GetExecute().GetApplyRuntimePersistentRepair()
			if response.GetError() != nil || applied.GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED || refreshes != 1 || !PersistentRepairScopedExecutionRegistryEmpty() {
				t.Fatal("composition failure altered actual commit/claimed install", response, refreshes)
			}
			readResponse := call(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimePersistentRepairs{ReadRuntimePersistentRepairs: &pb.ReadRuntimePersistentRepairsRequest{ProfileId: f.f.profile.ID}}}, nil)
			read := readResponse.GetExecute().GetReadRuntimePersistentRepairs()
			if readResponse.GetError() != nil || len(read.Records) != 1 || read.Records[0].ExecutionStatus.GetState() == "confirmed_active" || refreshes != 2 {
				t.Fatal("failed composition read fabricated active", readResponse, refreshes)
			}
			replayResponse := call(request, ref)
			if replayResponse.GetError() != nil || !proto.Equal(replayResponse.GetExecute().GetApplyRuntimePersistentRepair(), applied) || refreshes != 3 {
				t.Fatal("exact committed replay changed receipt or skipped bounded recovery", replayResponse, refreshes)
			}
			exact := call(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: ref}}}, nil)
			if exact.GetError() != nil || exact.GetExecute().GetQueryMutation().GetReceipt().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED || refreshes != 4 {
				t.Fatal("exact authenticated recovery", exact, refreshes)
			}
			forged := proto.Clone(ref).(*pb.MutationRef)
			forged.PayloadFingerprint = "sha256:" + strings.Repeat("0", 64)
			bad := call(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: forged}}}, nil)
			if bad.GetError() == nil || refreshes != 4 {
				t.Fatal("foreign ref invoked trusted composition", bad, refreshes)
			}
			unknown := proto.Clone(ref).(*pb.MutationRef)
			unknown.LogicalId = fmt.Sprintf("m1:%d:%d:%032x", unknown.CreatedUnixMs, unknown.ExpiresUnixMs, 91972)
			_ = call(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: unknown}}}, nil)
			if refreshes != 4 {
				t.Fatal("unknown ref invoked trusted composition")
			}
			e.RefreshScopedPersistentRepairs = nil
			r := applied.Result
			revoke := &pb.RevokeRuntimePersistentRepairRequest{ProfileId: f.f.profile.ID, RecordId: r.RecordId, ExpectedRecordRevision: r.RecordRevision, ExpectedRecordSha256: r.RecordSha256, ExpectedCollectionRevision: r.CollectionRevision}
			revoked := call(&pb.ExecuteRequest{Operation: &pb.ExecuteRequest_RevokeRuntimePersistentRepair{RevokeRuntimePersistentRepair: revoke}}, mutation(pb.Operation_OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR, revoke, 91973))
			if revoked.GetError() != nil || revoked.GetExecute().GetRevokeRuntimePersistentRepair().GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED || revoked.GetExecute().GetRevokeRuntimePersistentRepair().GetResult().GetState() != pb.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED {
				t.Fatal("missing installer blocked durable revoke", revoked)
			}
			if _, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8")); err == nil || m.RouteScopedExecution != nil || f.good.Load() != 1 {
				t.Fatal("uninstalled/revoked desired metadata executed future selected body", err, m)
			}
		})
	}
}
