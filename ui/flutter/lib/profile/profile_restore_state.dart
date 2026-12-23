import '../bridge/models.dart';
import 'profile_hydration_state.dart';
import 'profile_workspace_state.dart';

class ProfileRestorePlan {
  const ProfileRestorePlan({
    required this.workspace,
    required this.smartRouting,
    this.quickSettingsHintAcknowledged = false,
    this.startupSelfTestDisabled = false,
    this.preferencesGeneration = 0,
    this.profileIntroductionSha256 = '',
    this.activeSummary,
    this.catalogStateVersion,
  });

  final ProfileWorkspaceSnapshot workspace;
  final bool smartRouting;
  final bool quickSettingsHintAcknowledged;
  final bool startupSelfTestDisabled;
  final int preferencesGeneration;
  final String profileIntroductionSha256;
  final ProfileSummaryView? activeSummary;
  final CoreStateVersionView? catalogStateVersion;

  ProfileHydrationTarget? get hydrationTarget {
    final summary = activeSummary;
    final stateVersion = catalogStateVersion;
    if (summary == null || stateVersion == null) {
      return null;
    }
    return ProfileHydrationTarget.fromSummary(
      summary: summary,
      catalogStateVersion: stateVersion,
    );
  }

  bool matchesHydrationTarget(ProfileHydrationTarget target) {
    final summary = activeSummary;
    final stateVersion = catalogStateVersion;
    return summary != null &&
        stateVersion != null &&
        target.matches(
          summary: summary,
          catalogStateVersion: stateVersion,
        );
  }
}

ProfileRestorePlan profileRestorePlan({
  required ProfileWorkspaceSnapshot current,
  required UiPreferencesView preferences,
  required ProfileListView profileList,
}) {
  return ProfileRestorePlan(
    workspace: current.updateProfiles(profileList),
    smartRouting: preferences.smartRouting,
    quickSettingsHintAcknowledged: preferences.quickSettingsHintAcknowledged,
    startupSelfTestDisabled: preferences.startupSelfTestDisabled,
    preferencesGeneration: preferences.generation,
    profileIntroductionSha256: preferences.profileIntroductionSha256,
    activeSummary: profileList.activeSummary,
    catalogStateVersion: profileList.stateVersion,
  );
}
