package controlv1

import (
	"context"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/rulerepair"
	"google.golang.org/protobuf/proto"
)

func TestScopedPersistentInvalidReadAndLegacyPreviewCannotInvokeInstallation(t *testing.T) {
	_, profile, _, executor := runtimeHostExecutorForTest(t)
	executor.Now = time.Now
	calls := 0
	executor.RefreshScopedPersistentRepairs = func(context.Context, *appservice.Service, string) error {
		calls++
		panic("controlled native installation unavailable")
	}
	read := func(id string) *pb.ResponseEnvelope {
		return executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(time.Now(), "persistent-invalid-read", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimePersistentRepairs{ReadRuntimePersistentRepairs: &pb.ReadRuntimePersistentRepairsRequest{ProfileId: id}}}))
	}
	for _, id := range []string{"", "missing-profile"} {
		if response := read(id); response.GetError() == nil || calls != 0 {
			t.Fatal("invalid profile invoked trusted composition", response, calls)
		}
	}
	if response := read(profile); response.GetError() != nil || calls != 1 || len(response.GetExecute().GetReadRuntimePersistentRepairs().Records) != 0 {
		t.Fatal("panic obscured ordinary read or fabricated installation", response, calls)
	}
	legacy := &pb.PreviewRuntimePersistentRepairRequest{ProfileId: profile, Observation: &pb.RuntimeTemporaryTargetObservationRef{}, SelectedPath: &pb.PathRef{Type: pb.PathType_PATH_TYPE_DIRECT}}
	response := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(time.Now(), "persistent-legacy-preview", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewRuntimePersistentRepair{PreviewRuntimePersistentRepair: legacy}}))
	if response.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || calls != 1 {
		t.Fatal("historical observation/path created current persistent authority", response, calls)
	}
}

// Pure projection shape test, not original Native/verification evidence.
func TestScopedPersistentPriorityProjectionUsesReviewedScope(t *testing.T) {
	scope := rulerepair.PersistentRepairScope{Domains: []string{"download.example"}, AddressPrefixes: []string{"8.8.8.8/32"}}
	input := appservice.RuntimePersistentRepairPriorityReview{RecordID: "current-record", Revision: 3, Scoped: &rulerepair.ScopedPersistentRepairPreview{Scope: scope}}
	item := persistentRepairPriorityChangeMessage(input)
	if item.Scoped == nil || item.SelectedPath != "" || !proto.Equal(item.Scope, item.Scoped.Scope) || !proto.Equal(item.Scope, persistentRepairScopeMessage(scope)) {
		t.Fatal("scoped priority used empty legacy scope or lost tagged review", item)
	}
	item.Scope.Domains[0] = "edited.example"
	if input.Scoped.Scope.Domains[0] != "download.example" || item.Scoped.Scope.Domains[0] != "download.example" {
		t.Fatal("priority projection aliases reviewed source or its independent scope copy")
	}
}
