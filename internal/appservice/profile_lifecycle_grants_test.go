package appservice

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestProfileLifecycleRestoreSuspendsOnlyDestinationEnhancementGrants(t *testing.T) {
	for _, kind := range []model.ProfileUpdateKind{model.ProfileUpdateBackup, model.ProfileUpdateRevision} {
		t.Run(string(kind), func(t *testing.T) {
			ctx := t.Context()
			service, id, directory := enhancementFixtureService(t, true)
			store := service.stateStore()
			original := store.state.Profiles[id]
			other, err := service.SaveProfile(ctx, model.ImportProfileRequest{
				SourceName: "unrelated.yaml", Content: original.Content,
			})
			if err != nil {
				t.Fatal(err)
			}
			current := seedEnhancementStorageFixture(t, service, id)
			owner := lifecycleForTest(t, service, id)
			seedEnhancementStorageFixture(t, service, other.ID)
			revisionID := owner.Revisions[0].RevisionID

			store.mu.Lock()
			err = store.mutateAndSaveLocked(func() {
				grants := store.state.EnhancementGrants
				revoked := cloneEnhancementGrantRecord(current)
				revoked.ID = "revoked-restore-fixture"
				revoked.Scope.Rule.Value = "revoked.example"
				revoked.Revision = grants.Epoch + 1
				revoked.IdentitySHA256 = enhancementGrantRecordSHA256(revoked)
				grants.Epoch = revoked.Revision
				grants.Slots = append(grants.Slots, model.EnhancementGrantSlot{
					ProfileID: id, ScopeSHA256: enhancementGrantScopeSHA256(revoked.Scope),
					Revision: revoked.Revision, State: model.EnhancementGrantRevoked,
					Reason: "explicit_revoke", ChangedAtUnixMS: grants.ClockUnixMS, Record: &revoked,
				})
			})
			store.mu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			before := cloneEnhancementGrants(store.state.EnhancementGrants)
			command := model.ProfileUpdateCommand{
				ProfileID: &id, Kind: kind, ExpectedConfigurationRevision: owner.ConfigurationRevision,
				ExpectedRepairStateRevision: owner.RepairStateRevision,
			}
			var lease *model.ProfileContentLease
			if kind == model.ProfileUpdateRevision {
				// This snapshot predates consent, but its YAML and policy match.
				command.RevisionID = revisionID
			} else {
				// This backup contains the exact currently active grant.
				staged := stageLifecycleBody(t, service, currentBackupForTest(t, service, id), now, "matching-grant-restore")
				lease, command.ContentDescriptor = &staged, &staged.Descriptor
			}
			preview, err := service.PreviewProfileUpdate(ctx, command, lease, now)
			if err != nil || preview.Profile.ContentSHA256 != original.ContentRef.ContentSHA256 || !reflect.DeepEqual(before, store.state.EnhancementGrants) {
				t.Fatalf("preview changed live state or lost the original YAML: %v", err)
			}
			request := mutationRequestForTest(t, now, 91321, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
			request.ProfileContentLease = lease
			if outcome := executeMutationForTest(t, service, request, now); outcome.State != MutationStateCommitted {
				t.Fatalf("same-YAML restore failed: %+v", outcome)
			}
			if err := service.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := newFileStore(directory)
			if err != nil {
				t.Fatal(err)
			}
			defer newServiceWithStore(reopened).Close()
			slots := reopened.state.EnhancementGrants.Slots
			if len(slots) != len(before.Slots) {
				t.Fatal("restore lost an existing grant record")
			}
			for i, previous := range before.Slots {
				actual := slots[i]
				if previous.ProfileID != id || previous.State != model.EnhancementGrantActive {
					if !reflect.DeepEqual(previous, actual) {
						t.Fatal("restore changed a revoked record or an unrelated profile")
					}
					continue
				}
				if actual.State != model.EnhancementGrantNeedsReview || actual.Revision <= previous.Revision || !reflect.DeepEqual(previous.Record, actual.Record) {
					t.Fatalf("same-YAML restore did not suspend its existing consent: %s", actual.State)
				}
			}
			if reopened.state.Profiles[id].Content != original.Content ||
				!slices.Contains(preview.Warnings, "current_enhancement_grants_require_review") {
				t.Fatal("restore changed YAML or its preview omitted the authorization impact")
			}
		})
	}
}

func TestProfileLifecycleRestoreRejectsConsentChangedAfterPreview(t *testing.T) {
	service, id, _ := enhancementFixtureService(t, false)
	ctx := t.Context()
	now := time.Now()
	lease := stageLifecycleBody(t, service, currentBackupForTest(t, service, id), now, "before-consent-restore")
	owner := lifecycleForTest(t, service, id)
	command := model.ProfileUpdateCommand{
		ProfileID: &id, Kind: model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor,
		ExpectedConfigurationRevision: owner.ConfigurationRevision, ExpectedRepairStateRevision: owner.RepairStateRevision,
	}
	if _, err := service.PreviewProfileUpdate(ctx, command, &lease, now); err != nil {
		t.Fatal(err)
	}
	seedEnhancementStorageFixture(t, service, id)
	now = time.Now()
	store := service.stateStore()
	before := cloneEnhancementGrants(store.state.EnhancementGrants)
	request := mutationRequestForTest(t, now, 91322, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	request.ProfileContentLease = &lease
	if outcome := executeMutationForTest(t, service, request, now); outcome.State != MutationStateRejectedTerminal || outcome.ErrorCode != "conflict" {
		t.Fatalf("restore accepted a confirmation from before the authorization changed: %+v", outcome)
	}
	if !reflect.DeepEqual(before, store.state.EnhancementGrants) {
		t.Fatal("rejected restore changed the current grant")
	}
	if _, err := service.PreviewProfileUpdate(ctx, command, &lease, now); !errors.Is(err, ErrProfileRepairInputsChanged) {
		t.Fatalf("preview accepted the obsolete repair-state revision: %v", err)
	}
}
