package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"google.golang.org/protobuf/proto"
)

// Real settled original, independently completed manual ledger and parsed
// branches from the SAME actual source as the current public8pair producer.
func currentPersistentRepairBinaryPipeline(t *testing.T, toggle bool) {
	t.Helper()
	f, _ := persistentScopedActualFixture(t)
	e := controlv1.NewExecutor(f.f.service)
	e.TemporaryTargetReader = persistentScopedActualReader()
	e.RuntimeCatalogReader = temporaryScopedActualReader()
	var installed *PersistentRepairScopedExecutionCollection
	holdPublication := true
	e.RefreshScopedPersistentRepairs = func(ctx context.Context, s *appservice.Service, profile string) error {
		if ctx.Err() != nil || s != f.f.service || profile != f.f.profile.ID {
			return appservice.ErrRuntimeTemporaryTargetRouteSource
		}
		if holdPublication {
			return errors.New("controlled current publication unavailable")
		}
		read, err := s.ReadRuntimePersistentRepairs(ctx, profile)
		if err != nil {
			return err
		}
		installed = persistentScopedActualInstall(t, f, read, installed)
		return nil
	}
	directory := os.Getenv("NETPILOT_PERSISTENT_REPAIR_FIXTURE_DIR")
	producer := "TestPersistentRepairBinaryCoreNativeHTTPAndRevocation"
	if toggle {
		directory = os.Getenv("NETPILOT_PERSISTENT_REPAIR_TOGGLE_FIXTURE_DIR")
		producer = "TestPersistentRepairToggleBinaryCoreNativeHTTPAndRevocation"
	}
	if directory != "" {
		if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory {
			t.Fatal("current whole export requires a clean absolute directory")
		}
		entries, err := os.ReadDir(directory)
		if err != nil || len(entries) != 0 {
			t.Fatal("current whole export requires a fresh existing empty directory", err)
		}
	}
	stages := []map[string]any{}
	files := []map[string]any{}
	count := 0
	toggleWireCount := 0
	call := func(label string, q *pb.ExecuteRequest, ref *pb.MutationRef) *pb.ExecuteResponse {
		t.Helper()
		count++
		version, fingerprint, id, deadline := pb.ProtocolVersion, pb.SchemaFingerprint, "current-persistent-gate-"+label, time.Now().Add(time.Minute).UnixMilli()
		raw, err := proto.Marshal(&pb.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline, MutationRef: ref, Request: &pb.RequestEnvelope_Execute{Execute: q}})
		if err != nil {
			t.Fatal(err)
		}
		output := e.Execute(t.Context(), raw)
		response := new(pb.ResponseEnvelope)
		if err := proto.Unmarshal(output, response); err != nil || response.GetError() != nil {
			t.Fatal(label, err, response.GetError())
		}
		if q.GetSetRuntimePersistentRepairEnabled() != nil {
			toggleWireCount++
		}
		operation := q.ProtoReflect().WhichOneof(q.ProtoReflect().Descriptor().Oneofs().ByName("operation")).Name()
		stage := map[string]any{"index": count, "label": label, "operation": string(operation), "request_file": fmt.Sprintf("%02d.request.pb", count), "response_file": fmt.Sprintf("%02d.response.pb", count)}
		if page := response.GetExecute().GetReadRuntimePersistentRepairs(); page != nil && len(page.Records) == 1 {
			stage["execution_state"] = page.Records[0].ExecutionStatus.State
		}
		stages = append(stages, stage)
		if directory != "" {
			for side, bytes := range map[string][]byte{"request": raw, "response": output} {
				name := fmt.Sprintf("%02d.%s.pb", count, side)
				file, err := os.OpenFile(filepath.Join(directory, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
				if err != nil {
					t.Fatal("original whole envelope cannot overwrite another capture", err)
				}
				_, writeErr := file.Write(bytes)
				closeErr := file.Close()
				if writeErr != nil || closeErr != nil {
					t.Fatal(writeErr, closeErr)
				}
				files = append(files, map[string]any{"name": name, "bytes": len(bytes), "sha256": fmt.Sprintf("%x", sha256.Sum256(bytes))})
			}
		}
		return response.GetExecute()
	}
	queryExact := func(label string, ref *pb.MutationRef, expected *pb.RuntimePersistentRepairMutationResponse) {
		t.Helper()
		query := call(label, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: ref}}}, nil).GetQueryMutation()
		if !proto.Equal(query.GetPersistentRepair(), expected.GetResult()) || !proto.Equal(query.GetReceipt(), expected.GetMutation()) {
			t.Fatal("exact query changed immutable original result/receipt", label, query)
		}
	}
	mutation := func(op pb.Operation, q proto.Message, nonce uint64) *pb.MutationRef {
		t.Helper()
		payload, err := controlv1.CanonicalMutationPayload(q)
		if err != nil {
			t.Fatal(err)
		}
		created, expires := time.Now().Add(-time.Minute).UnixMilli(), time.Now().Add(time.Hour).UnixMilli()
		return &pb.MutationRef{Operation: op, LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, nonce), PayloadFingerprint: fmt.Sprintf("sha256:%x", sha256.Sum256(payload)), CreatedUnixMs: created, ExpiresUnixMs: expires}
	}
	read := func(label string) *pb.ReadRuntimePersistentRepairsResponse {
		return call(label, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimePersistentRepairs{ReadRuntimePersistentRepairs: &pb.ReadRuntimePersistentRepairsRequest{ProfileId: f.f.profile.ID}}}, nil).GetReadRuntimePersistentRepairs()
	}
	empty := read("empty")
	if len(empty.Records) != 0 || !empty.Complete {
		t.Fatal("current empty collection", empty)
	}
	b := f.p.grant.Binding()
	config := enhancementGrantNativeConfig(t, f.f.service, f.f.profile.ID)
	target := f.r.Target
	q := &pb.PreviewRuntimePersistentRepairRequest{ProfileId: f.f.profile.ID, ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedCollectionRevision: empty.CollectionRevision, ComparisonReference: f.r.Ticket.VerificationID, SelectedCandidateReference: f.r.ScopedSelectedCandidateReference,
		Scoped:                &pb.RuntimeTemporaryTargetScopedReference{ExpectedStateVersion: &pb.StateVersion{Lineage: config.StateVersion.Lineage, Generation: config.StateVersion.Generation}, CatalogIdentitySha256: f.f.catalog.Catalog.IdentitySHA256, ObservationReference: f.p.facts.ObservationReference, Target: &pb.RuntimeTargetIdentity{Kind: string(target.Kind), Value: target.Value, Port: uint32(target.Port), Protocol: string(target.Protocol), Family: string(target.Family)}, GrantRecordId: b.RecordID, GrantRecordRevision: b.RecordRevision, GrantRecordSha256: b.RecordSHA256, GrantSlotRevision: b.SlotRevision},
		PersistentPermissions: &pb.RuntimeScopedPersistentPermissionIntent{WithinOriginalGroup: proto.Bool(true), AllowSelectedOtherRoot: proto.Bool(false), DirectToProxy: proto.Bool(false), ProxyToDirect: proto.Bool(false)}}
	preview := call("preview", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewRuntimePersistentRepair{PreviewRuntimePersistentRepair: q}}, nil).GetPreviewRuntimePersistentRepair()
	if preview.Scoped == nil || preview.Reviewed != nil || preview.Scoped.Recipe.Kind != "original_group_member" || preview.Scoped.Recipe.FirstMember.Name != "healthy-alt" || preview.Scoped.BusinessCompletion != "unconfirmed" {
		t.Fatal("actual scope/recipe/comparison missing or flattened", preview)
	}
	apply := &pb.ApplyRuntimePersistentRepairRequest{ProfileId: f.f.profile.ID, PreviewId: preview.PreviewId, PreviewSha256: preview.PreviewSha256, ExpectedCollectionRevision: preview.CollectionRevision, AcknowledgeExpandedScope: proto.Bool(false), AcknowledgePriority: proto.Bool(false), AcknowledgePersistent: proto.Bool(true)}
	ref := mutation(pb.Operation_OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR, apply, 93901)
	op := &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ApplyRuntimePersistentRepair{ApplyRuntimePersistentRepair: apply}}
	applied := call("apply", op, ref).GetApplyRuntimePersistentRepair()
	if applied.GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED || installed != nil {
		t.Fatal("independent consent fabricated publication during controlled failure", applied)
	}
	if replay := call("apply-replay", op, ref).GetApplyRuntimePersistentRepair(); !proto.Equal(applied, replay) {
		t.Fatal("public replay changed immutable receipt")
	}
	queryExact("apply-query", ref, applied)
	awaiting := read("awaiting-publication")
	if len(awaiting.Records) != 1 || awaiting.Records[0].ExecutionStatus.State != "unavailable" || installed != nil || awaiting.Records[0].State != pb.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED || awaiting.ConfigurationRevision != empty.ConfigurationRevision {
		t.Fatal("unpublished committed desired state invented an active actor", awaiting)
	}
	holdPublication = false
	active := read("active")
	if len(active.Records) != 1 || active.Records[0].Scoped == nil || active.Records[0].Reviewed != nil || active.Records[0].ExecutionStatus.State != "confirmed_active" || active.Records[0].ExecutionStatus.SnapshotSha256 != "" {
		t.Fatal("actual opaque installation absent or fabricated legacy snapshot", active)
	}
	if installed == nil || !installed.Installed() || !proto.Equal(awaiting.Records[0].Scoped, active.Records[0].Scoped) {
		t.Fatal("actual publication changed original consent or omitted opaque actor")
	}
	if replay := call("apply-replay-after-publication", op, ref).GetApplyRuntimePersistentRepair(); !proto.Equal(applied, replay) {
		t.Fatal("publication changed committed apply replay")
	}
	queryExact("apply-query-after-publication", ref, applied)
	originalRecord := proto.Clone(active.Records[0].Scoped)
	good, bad, origin := f.good.Load(), f.bad.Load(), f.originCalls.Load()
	body, m, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8"))
	if err != nil || m.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 || f.good.Load() != good+1 || f.bad.Load() != bad || f.originCalls.Load() != origin+1 {
		t.Fatal("actual future HTTP content or no-replay receipt", err, m)
	}
	uses := DrainRuntimePersistentRepairScopedUses(128)
	receipt, err := f.f.service.ReportRuntimeScopedPersistentRepairUses(t.Context(), f.f.profile.ID, uses)
	if err != nil || receipt.AcceptedCount != 1 {
		t.Fatal("actual retained original use", err, receipt)
	}
	AcknowledgeRuntimePersistentRepairScopedUses(uses, receipt)
	used := read("used")
	if len(used.Records[0].ScopedRecentUses) != 1 || len(used.Records[0].RecentUses) != 0 || used.ConfigurationRevision != empty.ConfigurationRevision || !proto.Equal(originalRecord, used.Records[0].Scoped) {
		t.Fatal("read-only positive lost actual use or changed YAML/record", used)
	}
	if toggle {
		for i, enabled := range []bool{false, true} {
			holdPublication = true
			priorHolder := installed
			r := used.Records[0]
			command := &pb.SetRuntimePersistentRepairEnabledRequest{ProfileId: f.f.profile.ID, RecordId: r.RecordId, ExpectedRecordRevision: r.RecordRevision, ExpectedRecordSha256: r.RecordSha256, ExpectedCollectionRevision: used.CollectionRevision, ExpectedConfigurationRevision: used.ConfigurationRevision, Enabled: proto.Bool(enabled)}
			ref := mutation(pb.Operation_OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED, command, uint64(93910+i))
			operation := &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_SetRuntimePersistentRepairEnabled{SetRuntimePersistentRepairEnabled: command}}
			result := call(fmt.Sprintf("toggle-%d", i), operation, ref).GetSetRuntimePersistentRepairEnabled()
			expected := pb.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED
			if enabled {
				expected = pb.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED
			}
			if result.GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED || result.Result.State != expected || result.Result.RecordRevision <= r.RecordRevision || result.Result.RecordSha256 != r.RecordSha256 {
				t.Fatal("toggle changed reviewed permission instead of activation", result)
			}
			if replay := call(fmt.Sprintf("toggle-replay-%d", i), operation, ref).GetSetRuntimePersistentRepairEnabled(); !proto.Equal(replay, result) {
				t.Fatal("toggle replay changed receipt")
			}
			queryExact(fmt.Sprintf("toggle-query-%d", i), ref, result)
			awaiting := read(fmt.Sprintf("toggle-awaiting-publication-%d", i))
			if len(awaiting.Records) != 1 || awaiting.Records[0].State != expected || awaiting.Records[0].ExecutionStatus.State != "unavailable" || installed != priorHolder || !proto.Equal(originalRecord, awaiting.Records[0].Scoped) {
				t.Fatal("toggle commit impersonated activation/retirement before actual publication", awaiting)
			}
			holdPublication = false
			used = read(fmt.Sprintf("toggle-read-%d", i))
			status := "confirmed_inactive"
			if enabled {
				status = "confirmed_active"
			}
			if used.Records[0].ExecutionStatus.State != status || !proto.Equal(originalRecord, used.Records[0].Scoped) {
				t.Fatal("actual toggle installation or review changed", used)
			}
			queryExact(fmt.Sprintf("toggle-query-after-publication-%d", i), ref, result)
			good, origin, bad := f.good.Load(), f.originCalls.Load(), f.bad.Load()
			body, meta, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8"))
			if enabled {
				if err != nil || meta.RouteScopedExecution == nil || fmt.Sprintf("%x", sha256.Sum256(body)) != f.r.HTTP.BodySHA256 || f.good.Load() != good+1 || f.originCalls.Load() != origin+1 || f.bad.Load() != bad {
					t.Fatal("reenabled real future body did not retain selected first edge", err, meta)
				}
			} else {
				if err == nil || meta.RouteScopedExecution != nil || f.good.Load() != good || f.originCalls.Load() != origin || f.bad.Load() != bad+1 {
					t.Fatal("disabled new connection did not take original native failure", err, meta)
				}
			}
		}
	}
	r := used.Records[0]
	holdPublication = true
	priorHolder := installed
	revoke := &pb.RevokeRuntimePersistentRepairRequest{ProfileId: f.f.profile.ID, RecordId: r.RecordId, ExpectedRecordRevision: r.RecordRevision, ExpectedRecordSha256: r.RecordSha256, ExpectedCollectionRevision: used.CollectionRevision}
	revokeRef := mutation(pb.Operation_OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR, revoke, 93902)
	revokeOp := &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_RevokeRuntimePersistentRepair{RevokeRuntimePersistentRepair: revoke}}
	revoked := call("revoke", revokeOp, revokeRef).GetRevokeRuntimePersistentRepair()
	if revoked.GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED || revoked.Result.State != pb.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED {
		t.Fatal("current revoke receipt", revoked)
	}
	if replay := call("revoke-replay", revokeOp, revokeRef).GetRevokeRuntimePersistentRepair(); !proto.Equal(replay, revoked) {
		t.Fatal("public revoke replay changed immutable receipt")
	}
	queryExact("revoke-query", revokeRef, revoked)
	retiring := read("awaiting-retirement")
	if len(retiring.Records) != 1 || retiring.Records[0].State != pb.RuntimePersistentRepairState_RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED || retiring.Records[0].ExecutionStatus.State != "unavailable" || installed != priorHolder || len(retiring.Records[0].ScopedRecentUses) != 1 || !proto.Equal(originalRecord, retiring.Records[0].Scoped) || retiring.ConfigurationRevision != empty.ConfigurationRevision {
		t.Fatal("durable revoke fabricated actual retirement or lost original history", retiring)
	}
	holdPublication = false
	inactive := read("inactive")
	if inactive.Records[0].ExecutionStatus.State != "confirmed_inactive" || len(inactive.Records[0].ScopedRecentUses) != 1 || !proto.Equal(originalRecord, inactive.Records[0].Scoped) || inactive.ConfigurationRevision != empty.ConfigurationRevision {
		t.Fatal("actual empty publication/history/original config", inactive)
	}
	good, origin, bad = f.good.Load(), f.originCalls.Load(), f.bad.Load()
	if _, meta, err := scopedComparisonFutureTLS(t, f, netip.MustParseAddr("8.8.8.8")); err == nil || meta.RouteScopedExecution != nil || f.good.Load() != good || f.originCalls.Load() != origin || f.bad.Load() != bad+1 {
		t.Fatal("revoked new connection crossed original rule", err, meta)
	}
	if !proto.Equal(preview.Scoped, active.Records[0].Scoped.Reviewed) {
		t.Fatal("actual persisted review differs from public review")
	}
	expectedCount, expectedToggleWireCount := 15, 0
	if toggle {
		expectedCount, expectedToggleWireCount = 27, 4
	}
	if count != expectedCount || toggleWireCount != expectedToggleWireCount {
		t.Fatalf("current whole family lost stages or counted replay as another activation: pairs=%d/%d toggles=%d/%d", count, expectedCount, toggleWireCount, expectedToggleWireCount)
	}
	if directory != "" {
		source, err := os.ReadFile("persistent_repair_current_binary_pipeline_test.go")
		if err != nil {
			t.Fatal(err)
		}
		proof := map[string]any{"schema": pb.SchemaFingerprint, "producer_test": producer, "producer_source_sha256": fmt.Sprintf("%x", sha256.Sum256(source)), "pairs": count, "stages": stages, "files": files,
			"toggle_wire_count": toggleWireCount, "real_toggle_count": expectedToggleWireCount / 2, "profile_id": f.f.profile.ID, "configuration_revision": empty.ConfigurationRevision, "comparison_reference": f.r.Ticket.VerificationID,
			"actual_body_sha256": f.r.HTTP.BodySHA256, "actual_good_connections": f.good.Load(), "actual_original_connections": f.bad.Load(), "actual_origin_requests": f.originCalls.Load(),
			"scope": "Actual public Core/SQLite and Native scoped actors/opaque publication with original TLS/HTTP full body/no replay. Controlled callback error keeps desired commit separate from true publication; unavailable is not forged pending_install. Host TUN lifecycle and closed loopback origin fixtures; not JNI/Android/VPN/public-effect/whole Goal acceptance."}
		data, err := json.MarshalIndent(proof, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "provenance.json"), append(data, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
