package controlv1

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestSelectorOverrideBinaryCommitReadAndRecover(t *testing.T) {
	const content = `proxy-groups:
  - {name: '自动 <&>', type: select, proxies: [DIRECT, REJECT], default-selected: ' DIRECT '}
rules: ['MATCH,DIRECT']
`
	service := appservice.New()
	t.Cleanup(func() { _ = service.Close() })
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "selectors.yaml", Content: content})
	if err != nil {
		t.Fatal(err)
	}
	executor := &Executor{Service: service}
	read := func(id string, op *pb.ExecuteRequest) *pb.ExecuteResponse {
		t.Helper()
		response := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(time.Now(), id, op))
		if response.GetError() != nil {
			t.Fatal(response.GetError())
		}
		return response.GetExecute()
	}
	detail := read("selector-profile", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_GetProfileDetail{
		GetProfileDetail: &pb.GetProfileDetailRequest{ProfileId: profile.ID, ExpectedContentSha256: profile.ContentSHA256},
	}}).GetGetProfileDetail()
	if group := detail.GetProfile().GetProxyGroups()[0]; group.GetDefaultSelected() != "DIRECT" ||
		!slices.Equal(group.GetProxies(), []string{"DIRECT", "REJECT"}) {
		t.Fatalf("OP130 group metadata = %v", group)
	}
	config := func() *pb.RuntimeConfigResponse {
		return read("selector-config", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_GetRuntimeConfig{
			GetRuntimeConfig: &pb.RuntimeConfigRequest{ProfileId: profile.ID},
		}}).GetGetRuntimeConfig()
	}
	before := config()
	command := &pb.SetSelectorGroupSelectionRequest{
		ProfileId: profile.ID, ExpectedConfigurationRevision: before.ConfigurationRevision,
		ExpectedControlRevision: proto.Uint64(0), CloseExistingConnections: proto.Bool(true),
		Action: &pb.SetSelectorGroupSelectionRequest_Select{Select: &pb.SelectGroupMember{GroupName: "自动 <&>", MemberName: "REJECT"}},
	}
	op166 := pb.Operation_OPERATION_SET_SELECTOR_GROUP_SELECTION
	original := runtimeMutationEnvelopeForTest(t, time.Now(), "selector-select", op166, command, 16601)
	response := executeEnvelopeForTest(t, executor, original)
	if response.GetError() != nil {
		t.Fatal(response.GetError())
	}
	committed := response.GetExecute().GetSetSelectorGroupSelection()
	if committed.GetProfileId() != profile.ID || committed.GetControlRevision() != 1 ||
		!committed.GetAppliesToNewConnections() || !committed.GetCloseExistingConnections() ||
		committed.GetMutation().GetState() != pb.MutationState_MUTATION_STATE_COMMITTED ||
		!proto.Equal(committed.GetMutation().GetRef(), original.GetMutationRef()) {
		t.Fatalf("wrong selector receipt: %v", committed)
	}
	after := config()
	want := &pb.SelectorGroupOverridesSnapshot{ControlRevision: 1, Selections: []*pb.SelectorGroupSelection{{GroupName: "自动 <&>", SelectedMember: "REJECT"}}}
	if !proto.Equal(after.SelectorOverrides, want) || after.ConfigurationRevision != before.ConfigurationRevision ||
		after.ProfileContentSha256 != before.ProfileContentSha256 || !proto.Equal(after.StateVersion, committed.Mutation.StateVersion) {
		t.Fatalf("OP110 selector snapshot differs from commit: %v", after.SelectorOverrides)
	}
	query := read("selector-query", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{
		QueryMutation: &pb.QueryMutationRequest{Ref: original.MutationRef},
	}}).GetQueryMutation()
	if query.GetCommittedProfileId() != profile.ID || !proto.Equal(query.GetReceipt(), committed.Mutation) {
		t.Fatalf("query lost the committed receipt: %v", query)
	}
	list := read("selector-list", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ListMutations{
		ListMutations: &pb.ListMutationsRequest{PageSize: 4},
	}}).GetListMutations()
	if len(list.GetMutations()) != 1 || !proto.Equal(list.GetMutations()[0], committed.Mutation) {
		t.Fatalf("list lost selector receipt: %v", list)
	}
	invalid := proto.Clone(command).(*pb.SetSelectorGroupSelectionRequest)
	invalid.ExpectedControlRevision = proto.Uint64(1)
	invalid.GetSelect().MemberName = "unlisted"
	for _, test := range []struct {
		command *pb.SetSelectorGroupSelectionRequest
		code    pb.ErrorCode
	}{
		{command, pb.ErrorCode_ERROR_CODE_CONFLICT},
		{invalid, pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT},
	} {
		fresh := runtimeMutationEnvelopeForTest(t, time.Now(), "selector-rejected", op166, test.command, 16620+int(test.code))
		if got := executeEnvelopeForTest(t, executor, fresh).GetError().GetCode(); got != test.code {
			t.Fatalf("error %s, want %s", got, test.code)
		}
	}
	replay := executeEnvelopeForTest(t, executor, original).GetExecute().GetSetSelectorGroupSelection()
	if !proto.Equal(committed, replay) || !proto.Equal(config().SelectorOverrides, want) {
		t.Fatalf("same MutationRef changed its result or selector state: %v", replay)
	}
}

func TestSelectorOverridePresenceAndActions(t *testing.T) {
	command := &pb.SetSelectorGroupSelectionRequest{
		ProfileId: "profile-one", ExpectedConfigurationRevision: "sha256:" + strings.Repeat("a", 64),
		ExpectedControlRevision: proto.Uint64(0), CloseExistingConnections: proto.Bool(false),
		Action: &pb.SetSelectorGroupSelectionRequest_ResetAll{ResetAll: &pb.ResetAllGroupSelections{}},
	}
	canonical, err := CanonicalMutationPayload(command)
	if err != nil || !strings.Contains(string(canonical), `"close_existing_connections":false`) ||
		!strings.Contains(string(canonical), `"expected_control_revision":0`) || !strings.Contains(string(canonical), `"reset_all":{}`) {
		t.Fatalf("canonical OP166 command lost presence: %s, %v", canonical, err)
	}
	for _, change := range []func(*pb.SetSelectorGroupSelectionRequest){
		func(q *pb.SetSelectorGroupSelectionRequest) { q.ExpectedControlRevision = nil },
		func(q *pb.SetSelectorGroupSelectionRequest) { q.ExpectedConfigurationRevision = "" },
		func(q *pb.SetSelectorGroupSelectionRequest) { q.Action = nil },
		func(q *pb.SetSelectorGroupSelectionRequest) {
			q.Action = &pb.SetSelectorGroupSelectionRequest_ResetGroup{ResetGroup: &pb.ResetGroupSelection{GroupName: " "}}
		},
		func(q *pb.SetSelectorGroupSelectionRequest) {
			q.Action = &pb.SetSelectorGroupSelectionRequest_Select{Select: &pb.SelectGroupMember{GroupName: "Proxy"}}
		},
	} {
		invalid := proto.Clone(command).(*pb.SetSelectorGroupSelectionRequest)
		change(invalid)
		if err := validateSelectorGroupSelection(invalid); err == nil {
			t.Fatalf("admitted malformed OP166 command: %v", invalid)
		}
	}
}
