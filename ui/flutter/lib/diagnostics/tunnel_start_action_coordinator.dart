import '../app_operation_state.dart';
import '../bridge/models.dart';
import '../profile/profile_workspace_state.dart';
import 'tunnel_action_state.dart';

typedef TunnelStartNotificationRequester
    = Future<TunnelNotificationPermissionUpdate?> Function({
  required UiOperationState current,
});

typedef TunnelStartSavedProfileStarter = Future<TunnelActionStateUpdate>
    Function({
  required ProfileView profile,
  required bool smartRouting,
  required int tabIndexAfterStart,
});

typedef TunnelStartActiveChecker = bool Function();
typedef TunnelStartSubmissionChecker = bool Function();
typedef TunnelStartOperationProvider = UiOperationState Function();
typedef TunnelStartTabIndexProvider = int Function();
typedef TunnelStartWorkspaceProvider = ProfileWorkspaceSnapshot Function();
typedef TunnelStartPermissionApplier = void Function(
  TunnelNotificationPermissionUpdate update,
);
typedef TunnelStartAppliedApplier = void Function(
  TunnelActionStateUpdate update,
);
typedef TunnelStartNoticeScheduler = void Function();
typedef TunnelStartPreparer = Future<bool> Function();

final class TunnelStartWorkspaceOwner {
  const TunnelStartWorkspaceOwner._({
    required this.catalogStateVersion,
    required this.activeProfileId,
    required this.profileContentSha256,
  });

  final CoreStateVersionView catalogStateVersion;
  final String activeProfileId;
  final String profileContentSha256;

  factory TunnelStartWorkspaceOwner.capture({
    required ProfileWorkspaceSnapshot current,
    required ProfileView requestedProfile,
  }) {
    final catalog = current.catalog;
    final profile = current.profile;
    final activeSummary = catalog?.activeSummary;
    if (catalog == null ||
        profile == null ||
        catalog.activeProfileId.isEmpty ||
        catalog.activeProfileId != requestedProfile.id ||
        profile.id != requestedProfile.id ||
        profile.contentSha256.isEmpty ||
        profile.contentSha256 != requestedProfile.contentSha256 ||
        activeSummary == null ||
        activeSummary.id != requestedProfile.id ||
        activeSummary.contentSha256 != requestedProfile.contentSha256) {
      throw StateError(
        'tunnel start requires one exact hydrated active profile owner',
      );
    }
    return TunnelStartWorkspaceOwner._(
      catalogStateVersion: catalog.stateVersion,
      activeProfileId: catalog.activeProfileId,
      profileContentSha256: profile.contentSha256,
    );
  }

  bool matches(ProfileWorkspaceSnapshot current) {
    final catalog = current.catalog;
    final profile = current.profile;
    final activeSummary = catalog?.activeSummary;
    return catalog != null &&
        catalog.stateVersion == catalogStateVersion &&
        catalog.activeProfileId == activeProfileId &&
        profile?.id == activeProfileId &&
        profile?.contentSha256 == profileContentSha256 &&
        activeSummary?.id == activeProfileId &&
        activeSummary?.contentSha256 == profileContentSha256;
  }
}

final class TunnelStartPresentationOwner {
  const TunnelStartPresentationOwner._({
    required this.operation,
    required this.tabIndex,
  });

  final UiOperationState operation;
  final int tabIndex;

  factory TunnelStartPresentationOwner.capture({
    required UiOperationState operation,
    required int tabIndex,
  }) {
    return TunnelStartPresentationOwner._(
      operation: operation,
      tabIndex: tabIndex,
    );
  }

  bool matches({
    required UiOperationState currentOperation,
    required int currentTabIndex,
  }) {
    return identical(currentOperation, operation) &&
        currentTabIndex == tabIndex;
  }
}

class TunnelStartActionCoordinator {
  const TunnelStartActionCoordinator({
    required TunnelStartPreparer prepareTunnelStart,
    required TunnelStartNotificationRequester requestNotificationPermission,
    required TunnelStartSavedProfileStarter startSavedProfile,
  })  : _prepareTunnelStart = prepareTunnelStart,
        _requestNotificationPermission = requestNotificationPermission,
        _startSavedProfile = startSavedProfile;

  final TunnelStartPreparer _prepareTunnelStart;
  final TunnelStartNotificationRequester _requestNotificationPermission;
  final TunnelStartSavedProfileStarter _startSavedProfile;

  Future<void> start({
    required ProfileView profile,
    required bool smartRouting,
    required int tabIndexAfterStart,
    required TunnelStartActiveChecker isActive,
    TunnelStartSubmissionChecker? canSubmitStart,
    required TunnelStartOperationProvider currentOperation,
    required TunnelStartTabIndexProvider currentTabIndex,
    required TunnelStartWorkspaceProvider currentWorkspace,
    required TunnelStartPermissionApplier applyPermission,
    required TunnelStartAppliedApplier applyStarted,
    required TunnelStartNoticeScheduler scheduleNoticeDismiss,
  }) async {
    final owner = TunnelStartWorkspaceOwner.capture(
      current: currentWorkspace(),
      requestedProfile: profile,
    );
    if (!await _prepareTunnelStart() || !isActive()) {
      return;
    }
    if (!owner.matches(currentWorkspace())) {
      return;
    }

    final permissionOperationOwner = currentOperation();
    final permissionUpdate = await _requestNotificationPermission(
      current: permissionOperationOwner,
    );
    if (permissionUpdate == null || !isActive()) {
      return;
    }
    final workspace = currentWorkspace();
    if (!owner.matches(workspace)) {
      return;
    }
    if (!(canSubmitStart?.call() ?? true)) {
      return;
    }
    final ownsPermissionOperation = identical(
      currentOperation(),
      permissionOperationOwner,
    );
    applyPermission(
      ownsPermissionOperation
          ? permissionUpdate
          : tunnelNotificationPermissionPreserveOperationUpdate(
              result: permissionUpdate,
              current: currentOperation(),
            ),
    );
    if (ownsPermissionOperation && permissionUpdate.dismissNotice) {
      scheduleNoticeDismiss();
    }
    if (!isActive() ||
        !owner.matches(currentWorkspace()) ||
        !(canSubmitStart?.call() ?? true)) {
      return;
    }

    final presentationOwner = TunnelStartPresentationOwner.capture(
      operation: currentOperation(),
      tabIndex: currentTabIndex(),
    );
    final startUpdate = await _startSavedProfile(
      profile: profile,
      smartRouting: smartRouting,
      tabIndexAfterStart: tabIndexAfterStart,
    );
    if (!isActive()) {
      return;
    }
    final ownsPresentation = presentationOwner.matches(
      currentOperation: currentOperation(),
      currentTabIndex: currentTabIndex(),
    );
    applyStarted(
      ownsPresentation
          ? startUpdate
          : tunnelStartAuthorityOnlyUpdate(result: startUpdate),
    );
  }
}
