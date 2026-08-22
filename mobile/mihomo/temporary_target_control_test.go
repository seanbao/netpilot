package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

// Real binary Core commands and the existing native installer/selector. This
// uses the pipeline's controlled TUN and observed outcomes, not a real socket.
func testTemporaryTargetControlPipeline(t *testing.T, svc *appservice.Service, resolved appservice.RuntimeTemporaryTargetRouteContextResult, reader appservice.RuntimeTemporaryTargetRouteAuthorityReader) {
	t.Helper()
	executor := controlv1.NewExecutor(svc)
	executor.TemporaryTargetReader = reader
	fixtureIndex := 0
	call := func(request *contractv1.ExecuteRequest, ref *contractv1.MutationRef) *contractv1.ExecuteResponse {
		t.Helper()
		version, fingerprint, id, deadline := contractv1.ProtocolVersion, contractv1.SchemaFingerprint, "temporary-control-pipeline", time.Now().Add(time.Minute).UnixMilli()
		envelope := &contractv1.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline, MutationRef: ref,
			Request: &contractv1.RequestEnvelope_Execute{Execute: request}}
		wire, err := proto.Marshal(envelope)
		if err != nil {
			t.Fatal(err)
		}
		var response contractv1.ResponseEnvelope
		if err := proto.Unmarshal(executor.Execute(context.Background(), wire), &response); err != nil {
			t.Fatal(err)
		}
		if response.GetError() != nil {
			t.Fatal(response.GetError())
		}
		// Optional export binds JVM/Dart regression fixtures to this real Core +
		// native pipeline. It is test-only, never enabled by production callers.
		if directory := os.Getenv("NETPILOT_TEMPORARY_ROUTE_FIXTURE_DIR"); directory != "" {
			fixtureIndex++
			if err := os.MkdirAll(directory, 0o755); err != nil {
				t.Fatal(err)
			}
			responseWire, err := proto.Marshal(&response)
			if err != nil {
				t.Fatal(err)
			}
			for suffix, data := range map[string][]byte{"request": wire, "response": responseWire} {
				if err := os.WriteFile(filepath.Join(directory, fmt.Sprintf("%02d.%s.pb", fixtureIndex, suffix)), data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
		return response.GetExecute()
	}
	mutation := func(operation contractv1.Operation, value proto.Message, nonce int) *contractv1.MutationRef {
		t.Helper()
		payload, err := controlv1.CanonicalMutationPayload(value)
		if err != nil {
			t.Fatal(err)
		}
		created, expires := time.Now().Add(-time.Minute).UnixMilli(), time.Now().Add(24*time.Hour).UnixMilli()
		return &contractv1.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%032x", created, expires, nonce), Operation: operation,
			PayloadFingerprint: fmt.Sprintf("sha256:%x", sha256.Sum256(payload)), CreatedUnixMs: created, ExpiresUnixMs: expires}
	}
	target := resolved.Observation.Target
	targetMessage := &contractv1.RuntimeTargetIdentity{Kind: string(target.Kind), Value: target.Value, Port: uint32(target.Port), Protocol: string(target.Protocol), Family: string(target.Family)}
	profileID := resolved.Authority.Source.Profile.ID
	read := func() *contractv1.ReadRuntimeTemporaryTargetRouteResponse {
		return call(&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReadRuntimeTemporaryTargetRoute{ReadRuntimeTemporaryTargetRoute: &contractv1.ReadRuntimeTemporaryTargetRouteRequest{
			Selector: &contractv1.ReadRuntimeTemporaryTargetRouteRequest_TargetSlot{TargetSlot: &contractv1.RuntimeTemporaryTargetSlotSelector{ProfileId: profileID, Target: targetMessage}}}}}, nil).GetReadRuntimeTemporaryTargetRoute()
	}
	empty := read()
	if !empty.Complete || len(empty.Records) != 0 || empty.SlotRevision == "" || empty.EmptySlotExecutionStatus.GetState() == contractv1.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE {
		t.Fatal("empty desired slot invented native installation")
	}
	ref := resolved.Observation
	preview := call(&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_PreviewRuntimeTemporaryTargetRoute{PreviewRuntimeTemporaryTargetRoute: &contractv1.PreviewRuntimeTemporaryTargetRouteRequest{
		ProfileId: profileID, ExpectedConfigurationRevision: resolved.ConfigurationRevision, ExpectedSlotRevision: empty.SlotRevision, DurationSeconds: 300,
		SelectedPath: &contractv1.PathRef{Type: contractv1.PathType_PATH_TYPE_DIRECT}, Observation: &contractv1.RuntimeTemporaryTargetObservationRef{
			ScopeIdentitySha256: ref.ScopeIdentitySHA256, ScopeEpoch: ref.ScopeEpoch, Target: targetMessage, TargetEpoch: ref.TargetEpoch, AttemptId: ref.AttemptID, Stage: ref.Stage}}}}, nil).GetPreviewRuntimeTemporaryTargetRoute()
	if preview.PreviewId == "" || preview.PreviewSha256 == "" || preview.Authority.Rule.RuleIndex == nil || !preview.AppliesToNewConnections || len(read().Records) != 0 {
		t.Fatal("preview lost exact authority or changed desired state")
	}
	for _, candidate := range preview.Candidates {
		if !candidate.Allowed || candidate.VerifiedLayer != "" {
			t.Fatal("permission was presented as verification")
		}
	}
	apply := &contractv1.ApplyRuntimeTemporaryTargetRouteRequest{ProfileId: profileID, PreviewId: preview.PreviewId, PreviewSha256: preview.PreviewSha256, ExpectedSlotRevision: preview.SlotRevision}
	applyRef := mutation(contractv1.Operation_OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE, apply, 10501)
	applyRequest := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ApplyRuntimeTemporaryTargetRoute{ApplyRuntimeTemporaryTargetRoute: apply}}
	applied := call(applyRequest, applyRef).GetApplyRuntimeTemporaryTargetRoute()
	if applied.GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED || applied.Result == nil {
		t.Fatal(applied)
	}
	if replay := call(applyRequest, applyRef).GetApplyRuntimeTemporaryTargetRoute(); !proto.Equal(applied, replay) {
		t.Fatal("duplicate apply changed receipt")
	}
	queried := call(&contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_QueryMutation{QueryMutation: &contractv1.QueryMutationRequest{Ref: applyRef}}}, nil).GetQueryMutation()
	if queried.GetCommittedProfileId() != profileID || !proto.Equal(queried.TemporaryTargetRoute, applied.Result) {
		t.Fatal("query lost independent compact result")
	}
	pending := read()
	if len(pending.Records) != 1 || pending.Records[0].SlotRevision != applied.Result.SlotRevision || pending.Records[0].ExecutionStatus.GetState() != contractv1.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL {
		t.Fatal("saved directive advertised native installation")
	}
	build := func() routing.RoutePlanSnapshot {
		t.Helper()
		config, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
		if err != nil {
			t.Fatal(err)
		}
		n := resolved.Authority.Network
		plans, err := svc.BuildRuntimeCatalogRoutePlans(context.Background(), appservice.RuntimeCatalogPlanRequest{ProfileID: profileID, ExpectedStateVersion: config.StateVersion, CatalogIdentitySHA256: resolved.Authority.CatalogIdentitySHA256,
			NetworkContext: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: n.AndroidNetworkGeneration, Revision: n.Generation, Transport: string(n.Transport), IPv4Available: n.IPv4Available, IPv6Available: n.IPv6Available, Metered: n.Metered, DNSEpoch: n.DNSEpoch, RouteEpoch: n.RouteEpoch}, NowUnixMS: time.Now().UnixMilli()})
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := routing.CanonicalRoutePlanSnapshotBytes(plans.BaselineSnapshot)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := InstallRoutePlanSnapshotForOwnerJSON(string(encoded), resolved.Authority.Source.OwnerEpoch); err != nil {
			t.Fatal(err)
		}
		statusJSON, err := RoutePlanSnapshotStatusJSON()
		if err != nil {
			t.Fatal(err)
		}
		var status RoutePlanSnapshotStatus
		if err := json.Unmarshal([]byte(statusJSON), &status); err != nil {
			t.Fatal(err)
		}
		wantTemporary := uint32(len(plans.BaselineSnapshot.CatalogExecution.TemporaryTargetRoutes.Entries))
		if !status.Installed || !status.DefaultEntryAbsent || status.TemporaryPlanCount != wantTemporary ||
			status.PlanCount != status.TemplateCount+status.TargetPlanCount+status.OverlayPlanCount+status.TemporaryPlanCount {
			t.Fatalf("installed native status omitted an execution class: %+v", status)
		}
		for _, entry := range plans.BaselineSnapshot.CatalogExecution.TemporaryTargetRoutes.Entries {
			if status.ValidUntilUnixMS > entry.ValidUntilUnixMS {
				t.Fatalf("Host refresh deadline %d outlives temporary execution %d", status.ValidUntilUnixMS, entry.ValidUntilUnixMS)
			}
		}
		if directory := os.Getenv("NETPILOT_TEMPORARY_ROUTE_FIXTURE_DIR"); directory != "" && wantTemporary > 0 {
			if err := os.WriteFile(filepath.Join(directory, "active.native-status.json"), []byte(statusJSON+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return plans.BaselineSnapshot
	}
	installed := build()
	publication, err := RuntimeTemporaryTargetExecutionJSON()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateRuntimeTemporaryTargetExecutionJSON(publication); err != nil {
		t.Fatal(err)
	}
	var forged temporaryTargetExecutionWire
	if err := json.Unmarshal([]byte(publication), &forged); err != nil {
		t.Fatal(err)
	}
	forged.ObservedAtUnixMS = time.Now().Add(time.Hour).UnixMilli()
	future, _ := json.Marshal(forged)
	for _, bad := range []string{publication + "{}", strings.Replace(publication, "{", "{\"unknown\":true,", 1), string(future)} {
		if err := ValidateRuntimeTemporaryTargetExecutionJSON(bad); err == nil {
			t.Fatal("malformed native status validated")
		}
	}
	previous := installedRoutePlanSnapshot.Swap(nil)
	if err := ValidateRuntimeTemporaryTargetExecutionJSON(publication); err == nil {
		t.Fatal("cleared snapshot validated old status")
	}
	if unavailable := read(); unavailable.Records[0].ExecutionStatus.GetState() != contractv1.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE {
		t.Fatal("saved record hid unavailable native state")
	}
	installedRoutePlanSnapshot.Store(previous)
	if active := read(); active.Records[0].ExecutionStatus.GetState() != contractv1.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE || active.Records[0].ExecutionStatus.SnapshotSha256 != installed.ContentSHA256 {
		t.Fatal("real installed collection did not confirm exact record", active)
	}
	assertRetired := testInstalledTemporaryTargetSelection(t, installed.CatalogExecution.TemporaryTargetRoutes.Entries[0].Record)
	revoke := &contractv1.RevokeRuntimeTemporaryTargetRouteRequest{ProfileId: profileID, RecordId: applied.Result.RecordId, ExpectedRecordRevision: applied.Result.RecordRevision, ExpectedRecordSha256: applied.Result.RecordSha256, ExpectedSlotRevision: applied.Result.SlotRevision}
	revokeRef := mutation(contractv1.Operation_OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE, revoke, 10502)
	revokeRequest := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_RevokeRuntimeTemporaryTargetRoute{RevokeRuntimeTemporaryTargetRoute: revoke}}
	revoked := call(revokeRequest, revokeRef).GetRevokeRuntimeTemporaryTargetRoute()
	if revoked.Result.GetState() != contractv1.RuntimeTemporaryTargetRouteState_RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED || revoked.Result.RecordRevision <= applied.Result.RecordRevision {
		t.Fatal(revoked)
	}
	if replay := call(revokeRequest, revokeRef).GetRevokeRuntimeTemporaryTargetRoute(); !proto.Equal(revoked, replay) {
		t.Fatal("duplicate revoke changed receipt")
	}
	if pending := read(); pending.Records[0].ExecutionStatus.GetState() != contractv1.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL {
		t.Fatal("saved revoke claimed native removal before installation", pending)
	}
	build()
	assertRetired()
	if got := read(); got.ConfigurationRevision != empty.ConfigurationRevision || len(got.Records) != 1 || got.Records[0].State != revoked.Result.State || got.Records[0].ExecutionStatus.GetState() != contractv1.RuntimeTemporaryTargetExecutionState_RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE {
		t.Fatal("revoke lost history or rewrote configuration")
	}
}
