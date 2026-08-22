package controlv1

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

// A missing query ref is unknown. A replay of an admitted command that was
// terminally rejected for a missing Profile is a different, durable outcome.
// Exercise the actual binary executor across a real SQLite close/reopen.
func TestProfileLifecycleMissingTargetTerminalReplaySurvivesSQLiteReopen(t *testing.T) {
	for _, kind := range []string{"profile_update", "subscription", "app_scope"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			svc, err := appservice.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = svc.Close() }()
			now := time.Now().UTC().Truncate(time.Millisecond)
			e := &Executor{Service: svc, Now: func() time.Time { return now }}
			victim, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "reviewed.yaml", Content: "proxies: []\n"})
			if err != nil {
				t.Fatal(err)
			}
			keeper, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "kept.yaml", Content: "proxies: []\n# kept\n"})
			if err != nil {
				t.Fatal(err)
			}
			owner, err := svc.GetProfileLifecycle(context.Background(), victim.ID)
			if err != nil {
				t.Fatal(err)
			}
			var operation pb.Operation
			var payload proto.Message
			var lease *pb.ProfileContentLease
			switch kind {
			case "profile_update":
				operation = pb.Operation_OPERATION_APPLY_PROFILE_UPDATE
				lease = stageProfileContentForTest(t, e, now, "proxies: []\n# reviewed replacement\n", 953001)
				command := &pb.ProfileUpdateCommand{ProfileId: &victim.ID, ExpectedConfigurationRevision: owner.ConfigurationRevision,
					Kind: pb.ProfileUpdateKind_PROFILE_UPDATE_KIND_YAML, ContentDescriptor: proto.Clone(lease.GetDescriptor_()).(*pb.ProfileContentDescriptor)}
				preview := coreReadEnvelopeForTest(now, "review-before-delete", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_PreviewProfileUpdate{PreviewProfileUpdate: &pb.PreviewProfileUpdateRequest{Command: command}}})
				preview.ProfileContentLease = lease
				if r := executeEnvelopeForTest(t, e, preview); r.GetError() != nil {
					t.Fatal("valid replacement preview failed", r)
				}
				payload = &pb.ApplyProfileUpdateRequest{Command: command}
			case "subscription":
				operation = pb.Operation_OPERATION_UPDATE_PROFILE_SUBSCRIPTION
				url := "https://example.com/feed?token=fixture"
				payload = &pb.UpdateProfileSubscriptionRequest{ProfileId: victim.ID, ExpectedConfigurationRevision: owner.ConfigurationRevision, Url: &url}
			case "app_scope":
				operation = pb.Operation_OPERATION_UPDATE_APP_VPN_SCOPE
				payload = &pb.UpdateAppVpnScopeRequest{ProfileId: victim.ID, ExpectedConfigurationRevision: owner.ConfigurationRevision,
					Scope: &pb.AppVpnScope{Mode: pb.AppVpnScopeMode_APP_VPN_SCOPE_MODE_INCLUDE, PackageNames: []string{"org.browser.app"}}}
			}
			command := runtimeMutationEnvelopeForTest(t, now, "reviewed-command", operation, payload, 953002)
			command.ProfileContentLease = lease
			commandBody, _ := proto.Marshal(command.GetExecute())
			originalRef := proto.Clone(command.MutationRef).(*pb.MutationRef)
			deletion := runtimeMutationEnvelopeForTest(t, now, "delete-reviewed-target", pb.Operation_OPERATION_DELETE_PROFILE,
				&pb.DeleteProfileRequest{ProfileId: victim.ID, Owner: profileCatalogMutationOwnerMessageForTest(t, svc, victim.ID)}, 953003)
			if r := executeEnvelopeForTest(t, e, deletion); r.GetError() != nil {
				t.Fatal("exact-owner deletion failed", r)
			}
			first := executeEnvelopeForTest(t, e, command)
			if failure := first.GetError(); failure.GetCode() != pb.ErrorCode_ERROR_CODE_NOT_FOUND || failure.GetOrigin() != pb.ErrorOrigin_ERROR_ORIGIN_CORE || failure.GetRetryable() {
				t.Fatal("missing target is not a definitive Core rejection", first)
			}
			// The first reply may be lost by transport. Reopening must preserve
			// the same rejected command, without a fresh submission or body lease.
			if err := svc.Close(); err != nil {
				t.Fatal(err)
			}
			svc, err = appservice.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			e.Service = svc
			now = now.Add(time.Second)
			before, err := svc.ListProfiles(context.Background())
			if err != nil || len(before.Profiles) != 1 || before.Profiles[0].ID != keeper.ID {
				t.Fatal("deletion changed the independent profile", before, err)
			}
			query := func(ref *pb.MutationRef) *pb.ResponseEnvelope {
				return executeEnvelopeForTest(t, e, coreReadEnvelopeForTest(now, "query-original-ref", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: ref}}}))
			}
			known := query(originalRef)
			receipt := known.GetExecute().GetQueryMutation()
			if known.GetError() != nil || receipt.GetReceipt().GetState() != pb.MutationState_MUTATION_STATE_REJECTED_TERMINAL ||
				!proto.Equal(receipt.GetReceipt().GetRef(), originalRef) || receipt.GetTerminalError().GetCode() != pb.ErrorCode_ERROR_CODE_NOT_FOUND ||
				receipt.GetTerminalError().GetOrigin() != pb.ErrorOrigin_ERROR_ORIGIN_CORE || receipt.GetTerminalError().GetRetryable() || receipt.GetCommittedProfileId() != "" {
				t.Fatal("original missing-target rejection was not durable", known)
			}
			unknownCommand := runtimeMutationEnvelopeForTest(t, now, "never-admitted-command", operation, payload, 953004)
			unknown := query(unknownCommand.MutationRef)
			unknownReceipt := unknown.GetExecute().GetQueryMutation()
			if unknown.GetError() != nil || unknownReceipt.GetReceipt().GetState() != pb.MutationState_MUTATION_STATE_NOT_FOUND || unknownReceipt.TerminalError != nil || unknownReceipt.GetReceipt().GetTerminalUnixMs() != 0 {
				t.Fatal("unknown query was promoted to a terminal rejection", unknown)
			}
			for attempt := 0; attempt < 2; attempt++ {
				replay := proto.Clone(command).(*pb.RequestEnvelope)
				replay.RequestId = stringPointer(fmt.Sprintf("same-command-replay-%d", attempt))
				deadline := now.Add(time.Minute).UnixMilli()
				replay.DeadlineUnixMs = &deadline
				replay.ProfileContentLease = nil
				response := executeEnvelopeForTest(t, e, replay)
				if failure := response.GetError(); failure.GetCode() != pb.ErrorCode_ERROR_CODE_NOT_FOUND || failure.GetOrigin() != pb.ErrorOrigin_ERROR_ORIGIN_CORE || failure.GetRetryable() {
					t.Fatal("same command replay lost its terminal rejection", response)
				}
				body, _ := proto.Marshal(replay.GetExecute())
				if string(body) != string(commandBody) || !proto.Equal(replay.MutationRef, originalRef) {
					t.Fatal("replay changed its command or strong reference")
				}
			}
			after, err := svc.ListProfiles(context.Background())
			if err != nil || after.StateVersion != before.StateVersion || len(after.Profiles) != 1 || after.Profiles[0] != before.Profiles[0] {
				t.Fatal("query/rejection replay mutated configuration or advanced business state", after, err)
			}
			if again := query(originalRef); !proto.Equal(known.GetExecute(), again.GetExecute()) {
				t.Fatal("replay rewrote the durable terminal receipt", again)
			}
		})
	}
}
