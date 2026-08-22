package controlv1

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
	"google.golang.org/protobuf/proto"
)

// Actual SQLite Core transactions and binary responses, with portable editing
// inputs. These inputs are deliberately not network verification evidence.
func TestProfileRepairInputBinaryRestorePaginationDeleteAndSQLiteReopen(t *testing.T) {
	testProfileRepairInputBinaryRestore(t, false)
}

func TestProfileScopedRepairInputBinaryRestorePaginationDeleteAndSQLiteReopen(t *testing.T) {
	testProfileRepairInputBinaryRestore(t, true)
}

func testProfileRepairInputBinaryRestore(t *testing.T, scoped bool) {
	t.Helper()
	dir := t.TempDir()
	svc, err := appservice.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.Close() }()
	now := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: svc, Now: func() time.Time { return now }}
	fixtureDir := os.Getenv("NETPILOT_REPAIR_INPUT_FIXTURE_DIR")
	producer := "TestProfileRepairInputBinaryRestorePaginationDeleteAndSQLiteReopen"
	if scoped {
		fixtureDir = os.Getenv("NETPILOT_SCOPED_REPAIR_INPUT_FIXTURE_DIR")
		producer = "TestProfileScopedRepairInputBinaryRestorePaginationDeleteAndSQLiteReopen"
	}
	labels := []string{}
	execute := func(label string, req *pb.RequestEnvelope) *pb.ResponseEnvelope {
		t.Helper()
		response := executeEnvelopeForTest(t, executor, req)
		if fixtureDir != "" {
			if err := os.MkdirAll(fixtureDir, 0755); err != nil {
				t.Fatal(err)
			}
			for suffix, message := range map[string]proto.Message{"request": req, "response": response} {
				b, err := proto.Marshal(message)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(fixtureDir, label+"."+suffix+".pb"), b, 0644); err != nil {
					t.Fatal(err)
				}
			}
			labels = append(labels, label)
		}
		return response
	}
	readEnvelope := func(label string, request *pb.ExecuteRequest) *pb.RequestEnvelope {
		return coreReadEnvelopeForTest(now, label, request)
	}
	lifecycle := func(label, id string) *pb.GetProfileLifecycleResponse {
		r := execute(label, readEnvelope(label, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_GetProfileLifecycle{GetProfileLifecycle: &pb.GetProfileLifecycleRequest{ProfileId: id}}}))
		if r.GetError() != nil {
			t.Fatal(r.GetError())
		}
		return r.GetExecute().GetGetProfileLifecycle()
	}
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "restore-inputs.yaml", Content: "proxies: []\nrules:\n  - MATCH,DIRECT\n"})
	if err != nil {
		t.Fatal(err)
	}
	owner := lifecycle("initial-lifecycle", profile.ID)
	backup := execute("export", readEnvelope("export", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_GetProfileRevision{GetProfileRevision: &pb.GetProfileRevisionRequest{ProfileId: profile.ID, ExpectedConfigurationRevision: owner.ConfigurationRevision, MaxChunkBytes: 48 << 10}}})).GetExecute().GetGetProfileRevision()
	var body map[string]any
	if !backup.Complete || json.Unmarshal(backup.Chunk, &body) != nil {
		t.Fatal("backup not complete JSON")
	}
	inputs := []rulerepair.PersistentRepairInput{}
	for i := 0; i < 10; i++ {
		target := rulerepair.Target{Identity: routing.TargetIdentity{Kind: routing.TargetDomain, Value: fmt.Sprintf("cdn%d.example.com", i), Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Address: "8.8.8.8"}
		scope, err := rulerepair.ExactPersistentRepairScope(target)
		if err != nil {
			t.Fatal(err)
		}
		input, err := rulerepair.NewPersistentRepairInput(target, scope, "DIRECT", "disabled")
		if err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, input)
	}
	body["repair_inputs"] = inputs
	if scoped {
		hash := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
		root := rulerepair.ScopedPersistentRouteRole{SourceKind: "configured", Name: "Original", Kind: "Selector", SemanticSHA256: hash("1"), MemberSetSHA256: hash("2")}
		member := rulerepair.ScopedPersistentRouteRole{SourceKind: "configured", Name: "member", Kind: "Shadowsocks", ConfigurationSHA256: hash("3"), SemanticSHA256: hash("4")}
		recipe := rulerepair.ScopedPersistentPathRecipe{SchemaVersion: 1, Kind: rulerepair.ScopedPersistentOriginalGroupMember, OriginalRoot: root, SelectedRoot: root, FirstMember: &member, NestedBehavior: "native", OriginalDirection: "proxy", SelectedDirection: "proxy"}
		recipe.IdentitySHA256 = rulerepair.ScopedPersistentPathRecipeIdentity(recipe)
		scopedInputs := []rulerepair.ScopedPersistentRepairInput{}
		for _, input := range inputs {
			value := rulerepair.ScopedPersistentRepairInput{SchemaVersion: 1, Target: input.Target, Scope: input.Scope, Recipe: recipe, PreviousState: input.PreviousState}
			value.IdentitySHA256 = rulerepair.ScopedPersistentRepairInputIdentity(value)
			if err := rulerepair.ValidateScopedPersistentRepairInput(value); err != nil {
				t.Fatal(err)
			}
			scopedInputs = append(scopedInputs, value)
		}
		delete(body, "repair_inputs")
		body["version"], body["scoped_repair_inputs"] = 4, scopedInputs
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	lease := stageProfileContentForTest(t, executor, now, string(encoded), 96001)
	command := &pb.ProfileUpdateCommand{Kind: pb.ProfileUpdateKind_PROFILE_UPDATE_KIND_BACKUP, ProfileId: &profile.ID, ExpectedConfigurationRevision: owner.ConfigurationRevision, ExpectedRepairStateRevision: owner.RepairStateRevision, ContentDescriptor: lease.GetDescriptor_()}
	previewRequest := readEnvelope("restore-preview", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewProfileUpdate{PreviewProfileUpdate: &pb.PreviewProfileUpdateRequest{Command: command}}})
	previewRequest.ProfileContentLease = lease
	preview := execute("restore-preview", previewRequest)
	if preview.GetError() != nil || preview.GetExecute().GetPreviewProfileUpdate().RestoredRepairInputCount != 10 || preview.GetExecute().GetPreviewProfileUpdate().ExpectedRepairStateRevision != owner.RepairStateRevision {
		t.Fatal("preview lost restored count or repair state", preview)
	}
	restore := runtimeMutationEnvelopeForTest(t, now, "restore", pb.Operation_OPERATION_APPLY_PROFILE_UPDATE, &pb.ApplyProfileUpdateRequest{Command: command}, 96002)
	restore.ProfileContentLease = lease
	if r := execute("restore", restore); r.GetError() != nil {
		t.Fatal(r.GetError())
	}
	owner = lifecycle("restored-lifecycle", profile.ID)
	pageRequest := &pb.ReadProfileRepairInputsRequest{ProfileId: profile.ID, Limit: 8}
	page := func(label string, req *pb.ReadProfileRepairInputsRequest) *pb.ResponseEnvelope {
		return execute(label, readEnvelope(label, &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadProfileRepairInputs{ReadProfileRepairInputs: req}}))
	}
	first := page("page-first", pageRequest).GetExecute().GetReadProfileRepairInputs()
	if len(first.Inputs) != 8 || first.TotalCount != 10 || first.Complete {
		t.Fatal(first)
	}
	if scoped {
		for _, input := range first.Inputs {
			if input.ScopedRecipe == nil || input.SelectedPath != "" || input.ScopedRecipe.GetFirstMember().GetName() != "member" {
				t.Fatal("scoped editing recipe downcast to old path permission", input)
			}
		}
	}
	continuation := &pb.ReadProfileRepairInputsRequest{ProfileId: profile.ID, Limit: 8, Offset: 8, ExpectedConfigurationRevision: first.ConfigurationRevision, ExpectedInputsRevision: first.InputsRevision}
	second := page("page-second", continuation).GetExecute().GetReadProfileRepairInputs()
	if len(second.Inputs) != 2 || !second.Complete || second.Inputs[1].Target.Value != inputs[9].Target.Identity.Value {
		t.Fatal(second)
	}
	missing := proto.Clone(continuation).(*pb.ReadProfileRepairInputsRequest)
	missing.ExpectedInputsRevision = ""
	if r := page("page-unfenced", missing); r.GetError() == nil {
		t.Fatal("unfenced continuation accepted")
	}
	deleteCommand := &pb.DeleteProfileRepairInputRequest{ProfileId: profile.ID, ExpectedConfigurationRevision: first.ConfigurationRevision, ExpectedInputsRevision: first.InputsRevision, InputSha256: first.Inputs[0].IdentitySha256}
	deletion := runtimeMutationEnvelopeForTest(t, now, "delete", pb.Operation_OPERATION_DELETE_PROFILE_REPAIR_INPUT, deleteCommand, 96003)
	deleted := execute("delete", deletion)
	if deleted.GetError() != nil || deleted.GetExecute().GetDeleteProfileRepairInput().GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatal(deleted)
	}
	if r := page("page-stale", continuation); r.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CONFLICT {
		t.Fatal("mixed snapshot accepted", r)
	}
	// Reopen the real SQLite owner without touching the global DefaultService.
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	svc, err = appservice.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	executor.Service = svc
	query := readEnvelope("delete-query-reopened", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: deletion.MutationRef}}})
	queried := execute("delete-query-reopened", query)
	if queried.GetError() != nil || queried.GetExecute().GetQueryMutation().Receipt.State != pb.MutationState_MUTATION_STATE_COMMITTED || queried.GetExecute().GetQueryMutation().GetCommittedProfileId() != profile.ID {
		t.Fatal(queried)
	}
	replayed := execute("delete-replay", deletion)
	if replayed.GetError() != nil || !proto.Equal(deleted.GetExecute(), replayed.GetExecute()) {
		t.Fatal("replay changed receipt", replayed)
	}
	remaining := page("page-after-delete", pageRequest).GetExecute().GetReadProfileRepairInputs()
	if remaining.TotalCount != 9 || remaining.ConfigurationRevision != first.ConfigurationRevision || remaining.Inputs[0].IdentitySha256 != first.Inputs[1].IdentitySha256 {
		t.Fatal("delete changed configuration or wrong input", remaining)
	}
	current := lifecycle("after-delete-lifecycle", profile.ID)
	if current.ConfigurationRevision != owner.ConfigurationRevision || current.RepairStateRevision == owner.RepairStateRevision {
		t.Fatal("delete did not invalidate restore confirmation")
	}
	staleRestore := proto.Clone(command).(*pb.ProfileUpdateCommand)
	staleRestore.ExpectedConfigurationRevision = owner.ConfigurationRevision
	staleRestore.ExpectedRepairStateRevision = owner.RepairStateRevision
	freshLease := stageProfileContentForTest(t, executor, now, string(encoded), 96004)
	staleRestore.ContentDescriptor = freshLease.GetDescriptor_()
	stale := runtimeMutationEnvelopeForTest(t, now, "stale-restore", pb.Operation_OPERATION_APPLY_PROFILE_UPDATE, &pb.ApplyProfileUpdateRequest{Command: staleRestore}, 96005)
	stale.ProfileContentLease = freshLease
	if r := execute("stale-restore", stale); r.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CONFLICT {
		t.Fatal("old restore confirmation accepted", r)
	}
	staleDelete := runtimeMutationEnvelopeForTest(t, now, "stale-delete", pb.Operation_OPERATION_DELETE_PROFILE_REPAIR_INPUT, deleteCommand, 96006)
	if r := execute("stale-delete", staleDelete); r.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CONFLICT {
		t.Fatal("old deletion accepted", r)
	}
	if r := execute("stale-delete-query", readEnvelope("stale-delete-query", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: staleDelete.MutationRef}}})); r.GetError() != nil || r.GetExecute().GetQueryMutation().GetReceipt().GetState() != pb.MutationState_MUTATION_STATE_REJECTED_TERMINAL {
		t.Fatal(r)
	}
	if fixtureDir != "" {
		b, _ := json.MarshalIndent(map[string]any{"producer": producer, "schema_fingerprint": pb.SchemaFingerprint, "scope": "Core SQLite and binary editing-input transactions; no network or Android VPN evidence", "labels": labels}, "", "  ")
		if err := os.WriteFile(filepath.Join(fixtureDir, "provenance.json"), b, 0644); err != nil {
			t.Fatal(err)
		}
	}
}
