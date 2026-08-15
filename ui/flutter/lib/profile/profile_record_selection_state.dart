import '../bridge/models.dart';
import 'profile_action_state.dart';
import 'profile_workspace_state.dart';

class ProfileSummaryActionPlan {
  const ProfileSummaryActionPlan.activate(
    this.summaryToActivate, {
    this.hydrateEditorContent = true,
  }) : immediateUpdate = null;

  const ProfileSummaryActionPlan.apply(this.immediateUpdate)
      : summaryToActivate = null,
        hydrateEditorContent = false;

  final ProfileSummaryView? summaryToActivate;
  final bool hydrateEditorContent;
  final ProfileActionStateUpdate? immediateUpdate;

  bool get requiresSummaryHydration => summaryToActivate != null;
}

ProfileSummaryActionPlan renamedProfileSummaryActionPlan({
  required ProfileWorkspaceSnapshot current,
  required ProfileSummaryView renamed,
  required ProfileListView profileList,
}) {
  if (renamed.id == current.profile?.id) {
    return ProfileSummaryActionPlan.activate(
      renamed,
      hydrateEditorContent: false,
    );
  }
  return ProfileSummaryActionPlan.apply(
    ProfileActionStateUpdate(
      workspace: current.updateProfiles(profileList),
    ),
  );
}

ProfileSummaryActionPlan deletedProfileSummaryActionPlan({
  required ProfileWorkspaceSnapshot current,
  required ProfileListView profileList,
}) {
  final active = profileList.activeSummary;
  if (active != null) {
    try {
      return ProfileSummaryActionPlan.apply(
        ProfileActionStateUpdate(
          workspace: current.updateProfiles(profileList),
        ),
      );
    } on StateError {
      return ProfileSummaryActionPlan.activate(active);
    }
  }
  return ProfileSummaryActionPlan.apply(
    clearProfileActionUpdate(
      current: current,
      profileList: profileList,
    ),
  );
}
