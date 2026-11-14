import '../bridge/models.dart';
import 'profile_workspace_state.dart';

class ProfileActionStateUpdate {
  const ProfileActionStateUpdate({
    required this.workspace,
    this.editorContent,
    this.submittedContent,
    this.nextTabIndex,
  });

  final ProfileWorkspaceSnapshot workspace;
  final String? editorContent;

  /// An inline save's canonical text, even if the user kept typing during it.
  final String? submittedContent;
  final int? nextTabIndex;
}

ProfileActionStateUpdate profileImportPreserveTabUpdate({
  required ProfileActionStateUpdate result,
}) {
  return ProfileActionStateUpdate(
    workspace: result.workspace,
    editorContent: result.editorContent,
    submittedContent: result.submittedContent,
  );
}

ProfileActionStateUpdate savedProfileActionUpdate({
  required ProfileWorkspaceSnapshot current,
  required ProfileView profile,
  required ProfileListView profileList,
  required RuntimeConfigView runtimeConfig,
  String? editorContent,
  String? submittedContent,
  int? nextTabIndex,
}) {
  return ProfileActionStateUpdate(
    workspace: current.activateSavedProfile(
      profile: profile,
      profileList: profileList,
      runtimeConfig: runtimeConfig,
    ),
    editorContent: editorContent,
    submittedContent: submittedContent,
    nextTabIndex: nextTabIndex,
  );
}

ProfileActionStateUpdate profileSummaryActionUpdate({
  required ProfileWorkspaceSnapshot current,
  required ProfileSummaryView summary,
  required ProfileView profile,
  String? editorContent,
  required RuntimeConfigView runtimeConfig,
  ProfileListView? profileList,
}) {
  return ProfileActionStateUpdate(
    workspace: current.activateProfileSummary(
      summary: summary,
      profile: profile,
      runtimeConfig: runtimeConfig,
      profileList: profileList,
    ),
    editorContent: editorContent,
  );
}

ProfileActionStateUpdate clearProfileActionUpdate({
  required ProfileWorkspaceSnapshot current,
  required ProfileListView profileList,
  int nextTabIndex = 0,
}) {
  return ProfileActionStateUpdate(
    workspace: current.clearProfile(profileList: profileList),
    editorContent: '',
    nextTabIndex: nextTabIndex,
  );
}

ProfileActionStateUpdate sampleProfileActionUpdate({
  required ProfileWorkspaceSnapshot current,
  required String content,
  int? nextTabIndex,
}) {
  return ProfileActionStateUpdate(
    workspace: current.detachEditorBinding(),
    editorContent: content,
    nextTabIndex: nextTabIndex,
  );
}
