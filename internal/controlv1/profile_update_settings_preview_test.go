package controlv1

import (
	"context"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestExecutorProfileUpdateSettingsPreviewPreservesTypedSidesAndFalsePresence(t *testing.T) {
	service := appservice.New()
	now := time.Now().UTC().Truncate(time.Millisecond)
	content := "proxies: []\n# typed settings fixture\n"
	profile, err := service.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "settings.yaml", Content: content})
	if err != nil {
		t.Fatal(err)
	}
	lifecycle, err := service.GetProfileLifecycle(context.Background(), profile.ID)
	if err != nil {
		t.Fatal(err)
	}
	executor := &Executor{Service: service, Now: func() time.Time { return now }}
	yamlLease := stageProfileContentForTest(t, executor, now, content, 147201)
	backup, err := service.GetProfileRevision(context.Background(), model.GetProfileRevisionRequest{
		ProfileID: profile.ID, ExpectedConfigurationRevision: lifecycle.ConfigurationRevision, MaxChunkBytes: 48 << 10,
	})
	if err != nil || backup == nil || !backup.Complete {
		t.Fatal("bounded backup fixture is unavailable")
	}
	backupLease := stageProfileContentForTest(t, executor, now, string(backup.Chunk), 147202)
	for _, test := range []struct {
		name           string
		command        *contractv1.ProfileUpdateCommand
		lease          *contractv1.ProfileContentLease
		currentPresent bool
	}{
		{name: "existing", command: &contractv1.ProfileUpdateCommand{ProfileId: &profile.ID,
			ExpectedConfigurationRevision: lifecycle.ConfigurationRevision, Kind: contractv1.ProfileUpdateKind_PROFILE_UPDATE_KIND_YAML,
			ContentDescriptor: proto.Clone(yamlLease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor)}, lease: yamlLease, currentPresent: true},
		{name: "restore-as-new", command: &contractv1.ProfileUpdateCommand{Kind: contractv1.ProfileUpdateKind_PROFILE_UPDATE_KIND_BACKUP,
			ContentDescriptor: proto.Clone(backupLease.GetDescriptor_()).(*contractv1.ProfileContentDescriptor)}, lease: backupLease},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := coreReadEnvelopeForTest(now, "settings-preview-"+test.name, &contractv1.ExecuteRequest{
				Operation: &contractv1.ExecuteRequest_PreviewProfileUpdate{PreviewProfileUpdate: &contractv1.PreviewProfileUpdateRequest{Command: test.command}},
			})
			request.ProfileContentLease = test.lease
			response := executeEnvelopeForTest(t, executor, request)
			if response.GetError() != nil {
				t.Fatalf("typed settings preview failed: %s", response.GetError().GetMessage())
			}
			preview := response.GetExecute().GetPreviewProfileUpdate()
			if preview == nil || (preview.CurrentSettings != nil) != test.currentPresent || preview.CandidateSettings == nil ||
				preview.OverlayRulesChanged == nil || preview.AppScopeSelectionChanged == nil || *preview.OverlayRulesChanged || *preview.AppScopeSelectionChanged {
				t.Fatal("typed preview lost sides or explicit false changed-marker presence")
			}
			candidate := preview.CandidateSettings
			if candidate.RoutingPolicy == nil || candidate.RoutingPolicy.ProfileId != preview.Profile.Id ||
				candidate.RoutingPolicy.RuntimePolicy.ProfileId != preview.Profile.Id || candidate.OverlayRuleCount != preview.RestoredRuleCount ||
				candidate.AppScopeMode != contractv1.AppVpnScopeMode_APP_VPN_SCOPE_MODE_ALL || candidate.AppScopePackageCount != 0 {
				t.Fatal("typed candidate settings are not bound to this preview")
			}
			if test.currentPresent && !proto.Equal(preview.CurrentSettings, candidate) {
				t.Fatal("same-YAML existing settings changed during mapping")
			}
			// Optional false must survive the actual generated wire boundary;
			// an old producer's absent markers must remain distinguishable.
			wire, err := proto.Marshal(preview)
			if err != nil {
				t.Fatal(err)
			}
			var decoded contractv1.PreviewProfileUpdateResponse
			if err := proto.Unmarshal(wire, &decoded); err != nil || decoded.OverlayRulesChanged == nil || decoded.AppScopeSelectionChanged == nil ||
				*decoded.OverlayRulesChanged || *decoded.AppScopeSelectionChanged || !proto.Equal(preview, &decoded) {
				t.Fatal("wire round trip lost explicit settings-review presence")
			}
		})
	}
	var oldProducer contractv1.PreviewProfileUpdateResponse
	if oldProducer.OverlayRulesChanged != nil || oldProducer.AppScopeSelectionChanged != nil || oldProducer.CandidateSettings != nil {
		t.Fatal("missing old-producer review data became false/current settings")
	}
}
