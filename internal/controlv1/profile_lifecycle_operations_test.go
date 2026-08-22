package controlv1

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestExecutorProfileUpdateReportsSafeConfigurationLocation(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	service := appservice.New()
	executor := &Executor{Service: service, Now: func() time.Time { return now }}
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "home.yaml", Content: "rules: ['MATCH,DIRECT']\n"})
	if err != nil {
		t.Fatal(err)
	}
	before, err := service.GetProfileLifecycle(context.Background(), profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct{ source, field string }{
		{"rules: ['MATCH,DIRECT','MATCH,token=secret']\n", "profile_lifecycle.rules[1]"},
		{"sub-rules: {private-table: ['MATCH,token=secret']}\n", "profile_lifecycle.sub-rules[0].rules[0]"},
		{"proxy-groups: [{name: private-table, type: select, proxies: ['DIRECT','token=secret']}]\n", "profile_lifecycle.proxy-groups[0].proxies[1]"},
		{"proxy-groups: [{name: private-table, type: select, use: ['token=secret']}]\n", "profile_lifecycle.proxy-groups[0].use[0]"},
	} {
		lease := stageProfileContentForTest(t, executor, now, tc.source, 98501+i)
		command := &contractv1.ProfileUpdateCommand{Kind: contractv1.ProfileUpdateKind_PROFILE_UPDATE_KIND_YAML, ProfileId: &profile.ID,
			ExpectedConfigurationRevision: before.ConfigurationRevision, ContentDescriptor: lease.GetDescriptor_()}
		preview := coreReadEnvelopeForTest(now, "invalid-preview", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_PreviewProfileUpdate{PreviewProfileUpdate: &contractv1.PreviewProfileUpdateRequest{Command: command}}})
		preview.ProfileContentLease = lease
		failure := executeEnvelopeForTest(t, executor, preview).GetError()
		if failure.GetCode() != contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || len(failure.GetFieldViolations()) != 1 ||
			failure.GetFieldViolations()[0].GetField() != tc.field || strings.Contains(failure.String(), "secret") || strings.Contains(failure.String(), "private-table") {
			t.Fatalf("unexpected validation detail for %s: %v", tc.field, failure)
		}
	}
}

func TestExecutorProfileLifecycleTypedBackupPreviewApplyAndSubscription(t *testing.T) {
	service := appservice.New()
	base := time.Now().UTC().Truncate(time.Millisecond)
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "home.yaml", Content: "proxies: []\n"})
	if err != nil {
		t.Fatal(err)
	}
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	read := func() *contractv1.GetProfileLifecycleResponse {
		response := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(base, "lifecycle-read", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_GetProfileLifecycle{GetProfileLifecycle: &contractv1.GetProfileLifecycleRequest{ProfileId: profile.ID}}}))
		if response.GetError() != nil {
			t.Fatalf("lifecycle read: %s", response.GetError().GetMessage())
		}
		return response.GetExecute().GetGetProfileLifecycle()
	}
	owner := read().GetConfigurationRevision()
	url := "https://example.com/feed?token=fixture"
	request := runtimeMutationEnvelopeForTest(t, base, "subscription-update", contractv1.Operation_OPERATION_UPDATE_PROFILE_SUBSCRIPTION, &contractv1.UpdateProfileSubscriptionRequest{ProfileId: profile.ID, ExpectedConfigurationRevision: owner, Url: &url}, 95001)
	response := executeEnvelopeForTest(t, executor, request)
	if response.GetError() != nil || response.GetExecute().GetUpdateProfileSubscription().GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatalf("typed subscription mutation failed: %s", response.GetError().GetMessage())
	}
	owner = read().GetConfigurationRevision()
	backupRead := coreReadEnvelopeForTest(base, "backup-read", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_GetProfileRevision{GetProfileRevision: &contractv1.GetProfileRevisionRequest{ProfileId: profile.ID, ExpectedConfigurationRevision: owner, MaxChunkBytes: 48 << 10}}})
	response = executeEnvelopeForTest(t, executor, backupRead)
	backup := response.GetExecute().GetGetProfileRevision()
	if response.GetError() != nil || !backup.GetComplete() || len(backup.GetChunk()) == 0 {
		t.Fatalf("typed backup read failed: %s", response.GetError().GetMessage())
	}
	lease := stageProfileContentForTest(t, executor, base, string(backup.GetChunk()), 95002)
	command := &contractv1.ProfileUpdateCommand{Kind: contractv1.ProfileUpdateKind_PROFILE_UPDATE_KIND_BACKUP, ContentDescriptor: proto.Clone(lease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor)}
	preview := coreReadEnvelopeForTest(base, "backup-preview", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_PreviewProfileUpdate{PreviewProfileUpdate: &contractv1.PreviewProfileUpdateRequest{Command: command}}})
	preview.ProfileContentLease = lease
	response = executeEnvelopeForTest(t, executor, preview)
	if response.GetError() != nil || response.GetExecute().GetPreviewProfileUpdate().GetProfile() == nil {
		t.Fatalf("typed backup preview failed: %s", response.GetError().GetMessage())
	}
	apply := runtimeMutationEnvelopeForTest(t, base, "backup-apply", contractv1.Operation_OPERATION_APPLY_PROFILE_UPDATE, &contractv1.ApplyProfileUpdateRequest{Command: command}, 95003)
	apply.ProfileContentLease = lease
	response = executeEnvelopeForTest(t, executor, apply)
	if response.GetError() != nil {
		t.Fatalf("typed backup apply failed: %s", response.GetError().GetMessage())
	}
	created := response.GetExecute().GetApplyProfileUpdate().GetProfileId()
	if created == "" || created == profile.ID {
		t.Fatal("typed restore did not create stable identity")
	}
	apply.ProfileContentLease = nil
	apply.RequestId = stringPointer("backup-replay")
	response = executeEnvelopeForTest(t, executor, apply)
	if response.GetError() != nil || response.GetExecute().GetApplyProfileUpdate().GetProfileId() != created {
		t.Fatal("typed restore replay lost its receipt")
	}
	query := coreReadEnvelopeForTest(base, "backup-query", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_QueryMutation{QueryMutation: &contractv1.QueryMutationRequest{Ref: apply.MutationRef}}})
	response = executeEnvelopeForTest(t, executor, query)
	if response.GetError() != nil {
		t.Fatalf("typed restore receipt query failed: %s", response.GetError().GetMessage())
	}
}

func TestExecutorAppVpnScopeTypedEnumAndEmptyPackageCanonicalPayload(t *testing.T) {
	service := appservice.New()
	base := time.Now().UTC().Truncate(time.Millisecond)
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "home.yaml", Content: "proxies: []\n"})
	if err != nil {
		t.Fatal(err)
	}
	executor := &Executor{Service: service, Now: func() time.Time { return base }}
	for i, scope := range []*contractv1.AppVpnScope{{Mode: contractv1.AppVpnScopeMode_APP_VPN_SCOPE_MODE_EXCLUDE, PackageNames: []string{"org.example.z", "org.example.a"}}, {Mode: contractv1.AppVpnScopeMode_APP_VPN_SCOPE_MODE_ALL}} {
		current, err := service.GetAppVpnScope(context.Background(), profile.ID)
		if err != nil {
			t.Fatal(err)
		}
		request := runtimeMutationEnvelopeForTest(t, base, "scope-update", contractv1.Operation_OPERATION_UPDATE_APP_VPN_SCOPE, &contractv1.UpdateAppVpnScopeRequest{ProfileId: profile.ID, ExpectedConfigurationRevision: current.ConfigurationRevision, Scope: scope}, 95100+i)
		response := executeEnvelopeForTest(t, executor, request)
		if response.GetError() != nil {
			t.Fatalf("typed scope canonical enum/list %d: %s", i, response.GetError().GetMessage())
		}
		read := coreReadEnvelopeForTest(base, "scope-read", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_GetAppVpnScope{GetAppVpnScope: &contractv1.GetAppVpnScopeRequest{ProfileId: profile.ID}}})
		response = executeEnvelopeForTest(t, executor, read)
		if response.GetError() != nil || response.GetExecute().GetGetAppVpnScope().GetScope().GetMode() != scope.Mode {
			t.Fatal("typed scope read differs")
		}
	}
}

func TestExecutorNewSubscriptionUsesOneTypedAtomicMutation(t *testing.T) {
	service := appservice.New()
	now := time.Now().UTC().Truncate(time.Millisecond)
	executor := &Executor{Service: service, Now: func() time.Time { return now }}
	lease := stageProfileContentForTest(t, executor, now, "proxies: []\n", 95101)
	url := "https://example.com/feed?token=private-fixture"
	command := &contractv1.ProfileUpdateCommand{Kind: contractv1.ProfileUpdateKind_PROFILE_UPDATE_KIND_YAML, SourceName: "Travel", NewSubscriptionUrl: url, SubscriptionUrlSha256: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(url))), ContentDescriptor: proto.Clone(lease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor)}
	preview := coreReadEnvelopeForTest(now, "subscription-preview", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_PreviewProfileUpdate{PreviewProfileUpdate: &contractv1.PreviewProfileUpdateRequest{Command: command}}})
	preview.ProfileContentLease = lease
	response := executeEnvelopeForTest(t, executor, preview)
	if response.GetError() != nil || response.GetExecute().GetPreviewProfileUpdate().GetPreservesUserConfiguration() {
		t.Fatalf("new subscription preview invalid: %v", response.GetError())
	}
	apply := runtimeMutationEnvelopeForTest(t, now, "subscription-create", contractv1.Operation_OPERATION_APPLY_PROFILE_UPDATE, &contractv1.ApplyProfileUpdateRequest{Command: command}, 95102)
	apply.ProfileContentLease = lease
	response = executeEnvelopeForTest(t, executor, apply)
	result := response.GetExecute().GetApplyProfileUpdate()
	if response.GetError() != nil || result.GetMutation().GetState() != contractv1.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatalf("typed create failed: %v", response.GetError())
	}
	id := result.GetProfileId()
	lifecycle, err := service.GetProfileLifecycle(context.Background(), id)
	if err != nil || lifecycle.Subscription == nil || lifecycle.Subscription.URL != url {
		t.Fatal("typed create lost subscription metadata")
	}
	apply.ProfileContentLease = nil
	replay := executeEnvelopeForTest(t, executor, apply)
	if replay.GetError() != nil || replay.GetExecute().GetApplyProfileUpdate().GetProfileId() != id {
		t.Fatal("typed recovery did not retain the same profile")
	}
}
