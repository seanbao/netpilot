import '../bridge/models.dart';
import 'profile_editor_state.dart';
import 'profile_workspace_state.dart';

class ProfileActionStateUpdate {
  const ProfileActionStateUpdate({
    required this.workspace,
    this.editorContent,
    this.submittedContent,
    this.boundContent,
    this.nextTabIndex,
  });

  final ProfileWorkspaceSnapshot workspace;
  final String? editorContent;

  /// Text submitted by this inline save, even if a later revision is now current.
  final String? submittedContent;
  final BoundProfileEditorContent? boundContent;
  final int? nextTabIndex;

  bool hasSupersedingRevision(String submitted) =>
      submittedContent == submitted &&
      boundContent != null &&
      boundContent!.content != submitted &&
      boundContent!.matches(workspace.profile);
}

ProfileActionStateUpdate profileImportPreserveTabUpdate({
  required ProfileActionStateUpdate result,
}) {
  return ProfileActionStateUpdate(
    workspace: result.workspace,
    editorContent: result.editorContent,
    submittedContent: result.submittedContent,
    boundContent: result.boundContent,
  );
}

ProfileActionStateUpdate savedProfileActionUpdate({
  required ProfileWorkspaceSnapshot current,
  required ProfileView profile,
  required ProfileListView profileList,
  required RuntimeConfigView runtimeConfig,
  String? editorContent,
  String? submittedContent,
  BoundProfileEditorContent? boundContent,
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
    boundContent: boundContent,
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
