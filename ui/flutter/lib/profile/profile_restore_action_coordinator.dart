import 'dart:convert';

import 'profile_action_state.dart';
import 'profile_editor_state.dart';
import 'profile_hydration_state.dart';
import 'profile_restore_state.dart';
import 'profile_workspace_state.dart';

typedef ProfileRestorePlanLoader = Future<ProfileRestorePlan> Function();
typedef ProfileRestorePlanResolver = Future<ProfileActionStateUpdate?> Function(
    ProfileRestorePlan plan);
typedef ProfileHydrationOutcomeResolver = Future<ProfileHydrationOutcome>
    Function(ProfileRestorePlan plan);
typedef ProfileRestoreStartupApplier = void Function(
  ProfileRestoreStartupUpdate update,
);
typedef ProfileRestoreResolvedApplier = void Function(
  ProfileActionStateUpdate update,
);
typedef ProfileRestoreFailureHandler = void Function(
  Object error,
  StackTrace stackTrace,
);
typedef ProfileHydrationStateApplier = void Function(
  ProfileHydrationState state,
);
typedef ProfileHydrationCurrentChecker = bool Function(
  ProfileHydrationRetryTicket ticket,
);

/// Owns the editor snapshot visible when profile hydration starts.
///
/// Hydration always publishes the authoritative profile workspace. It may
/// replace and bind the editor only while the original settled editor still
/// owns the same text and profile-action generation. An existing draft or
/// later local edit remains detached from the hydrated profile.
final class ProfileHydrationEditorOwner {
  const ProfileHydrationEditorOwner._({
    required this.editorContentSha256,
    required this.profileActionGeneration,
    required this.mayReplaceEditor,
  });

  final String editorContentSha256;
  final int profileActionGeneration;
  final bool mayReplaceEditor;

  factory ProfileHydrationEditorOwner.capture({
    required ProfileWorkspaceSnapshot workspace,
    required ProfileEditorSnapshot editor,
    required String editorContent,
    required int profileActionGeneration,
  }) {
    final editorBindingId = workspace.editorBinding?.profileId ?? '';
    if (profileActionGeneration < 0 ||
        editor.contentSha256 != profileEditorContentSha256(editorContent) ||
        editor.profileId != editorBindingId) {
      throw StateError(
        'profile hydration requires one exact editor UI owner',
      );
    }
    return ProfileHydrationEditorOwner._(
      editorContentSha256: editor.contentSha256,
      profileActionGeneration: profileActionGeneration,
      mayReplaceEditor: editor.status == ProfileEditorStatus.empty ||
          editor.status == ProfileEditorStatus.saved,
    );
  }

  ProfileActionStateUpdate reconcile({
    required ProfileActionStateUpdate update,
    required String currentEditorContent,
    required int currentProfileActionGeneration,
  }) {
    final workspace = update.workspace;
    final profile = workspace.profile;
    final hydratedContent = update.editorContent;
    if (profile == null ||
        workspace.catalogActiveProfileId != profile.id ||
        workspace.editorBinding?.profileId != profile.id ||
        hydratedContent == null ||
        profileEditorContentSha256(hydratedContent) != profile.contentSha256 ||
        utf8.encode(hydratedContent).length != profile.contentSizeBytes) {
      throw StateError(
        'profile hydration result does not own one exact saved editor',
      );
    }
    final ownerIsCurrent = mayReplaceEditor &&
        currentProfileActionGeneration == profileActionGeneration &&
        profileEditorContentSha256(currentEditorContent) == editorContentSha256;
    if (ownerIsCurrent) {
      return update;
    }
    return ProfileActionStateUpdate(
      workspace: workspace.detachEditorBinding(),
      nextTabIndex: update.nextTabIndex,
    );
  }
}

class ProfileRestoreStartupUpdate {
  const ProfileRestoreStartupUpdate({
    required this.smartRouting,
    this.quickSettingsHintAcknowledged = false,
    this.startupSelfTestDisabled = false,
    this.preferencesGeneration = 0,
    this.profileIntroductionSha256 = '',
    required this.workspace,
  });

  final bool smartRouting;
  final bool quickSettingsHintAcknowledged;
  final bool startupSelfTestDisabled;
  final int preferencesGeneration;
  final String profileIntroductionSha256;
  final ProfileWorkspaceSnapshot workspace;
}

class ProfileRestoreActionCoordinator {
  ProfileRestoreActionCoordinator({
    required ProfileRestorePlanLoader loadPlan,
    required ProfileRestorePlanResolver resolvePlan,
    ProfileHydrationOutcomeResolver? resolveOutcome,
  })  : _loadPlan = loadPlan,
        _resolvePlan = resolvePlan,
        _resolveOutcome = resolveOutcome;

  final ProfileRestorePlanLoader _loadPlan;
  final ProfileRestorePlanResolver _resolvePlan;
  final ProfileHydrationOutcomeResolver? _resolveOutcome;
  int? _inProgressEpoch;
  int _attemptSequence = 0;
  int _operationEpoch = 0;
  ProfileHydrationState? _hydrationState;
  ProfileRestorePlan? _retryPlan;
  ProfileHydrationRetryTicket? _retryTicket;

  bool get inProgress => _inProgressEpoch != null;
  ProfileHydrationState? get hydrationState => _hydrationState;
  ProfileHydrationRetryTicket? get retryTicket => _retryTicket;

  Future<void> restore({
    required bool Function() isActive,
    required ProfileRestoreStartupApplier applyStartup,
    required ProfileRestoreResolvedApplier applyResolved,
    required ProfileRestoreFailureHandler onFailure,
    ProfileHydrationStateApplier? onHydrationStateChanged,
    ProfileHydrationCurrentChecker? isHydrationCurrent,
  }) async {
    if (inProgress) {
      return;
    }
    final operationEpoch = ++_operationEpoch;
    _inProgressEpoch = operationEpoch;
    final attempt = ++_attemptSequence;
    _retryPlan = null;
    _retryTicket = null;
    _publish(
      ProfileHydrationState.catalogLoading(attempt: attempt),
      onHydrationStateChanged,
    );
    try {
      late final ProfileRestorePlan plan;
      try {
        plan = await _loadPlan();
      } catch (error, stackTrace) {
        if (isActive() && operationEpoch == _operationEpoch) {
          final failure = ProfileHydrationFailure(
            phase: ProfileHydrationPhase.catalog,
            cause: error,
            stackTrace: stackTrace,
          );
          _publish(
            ProfileHydrationState.failed(
              attempt: attempt,
              failure: failure,
            ),
            onHydrationStateChanged,
          );
          onFailure(error, stackTrace);
        }
        return;
      }
      if (!isActive() || operationEpoch != _operationEpoch) {
        return;
      }
      applyStartup(
        ProfileRestoreStartupUpdate(
          smartRouting: plan.smartRouting,
          quickSettingsHintAcknowledged: plan.quickSettingsHintAcknowledged,
          startupSelfTestDisabled: plan.startupSelfTestDisabled,
          preferencesGeneration: plan.preferencesGeneration,
          profileIntroductionSha256: plan.profileIntroductionSha256,
          workspace: plan.workspace,
        ),
      );
      final target = plan.hydrationTarget;
      final ticket = target == null
          ? null
          : ProfileHydrationRetryTicket(
              target: target,
              attempt: attempt,
            );
      if (ticket != null) {
        _retryPlan = plan;
        _retryTicket = ticket;
        _publish(
          ProfileHydrationState.hydrating(ticket: ticket),
          onHydrationStateChanged,
        );
      }
      final outcome = await _resolve(plan);
      if (!isActive() || operationEpoch != _operationEpoch) {
        return;
      }
      switch (outcome.kind) {
        case ProfileHydrationOutcomeKind.noActiveProfile:
          _retryPlan = null;
          _retryTicket = null;
          _publish(
            ProfileHydrationState.noActiveProfile(
              attempt: attempt,
              catalogStateVersion: plan.catalogStateVersion,
            ),
            onHydrationStateChanged,
          );
          return;
        case ProfileHydrationOutcomeKind.ready:
          if (ticket != null &&
              isHydrationCurrent != null &&
              !isHydrationCurrent(ticket)) {
            return;
          }
          applyResolved(outcome.update!);
          _retryPlan = null;
          _retryTicket = null;
          if (ticket != null) {
            final resolvedTicket = ProfileHydrationRetryTicket(
              target: outcome.target ?? ticket.target,
              attempt: ticket.attempt,
            );
            _publish(
              ProfileHydrationState.ready(ticket: resolvedTicket),
              onHydrationStateChanged,
            );
          }
          return;
        case ProfileHydrationOutcomeKind.failed:
          final failure = outcome.failure!;
          final failedTicket =
              ticket != null && failure.target == ticket.target ? ticket : null;
          if (failedTicket == null) {
            _retryPlan = null;
            _retryTicket = null;
          }
          _publish(
            ProfileHydrationState.failed(
              attempt: attempt,
              failure: failure,
              ticket: failedTicket,
            ),
            onHydrationStateChanged,
          );
          onFailure(failure.cause, failure.stackTrace);
          return;
      }
    } finally {
      if (_inProgressEpoch == operationEpoch) {
        _inProgressEpoch = null;
      }
    }
  }

  Future<bool> retryActiveProfile({
    required ProfileHydrationRetryTicket ticket,
    required bool Function() isActive,
    required ProfileRestoreResolvedApplier applyResolved,
    required ProfileRestoreFailureHandler onFailure,
    ProfileHydrationStateApplier? onHydrationStateChanged,
    ProfileHydrationCurrentChecker? isHydrationCurrent,
  }) async {
    final plan = _retryPlan;
    if (inProgress ||
        plan == null ||
        ticket != _retryTicket ||
        !plan.matchesHydrationTarget(ticket.target) ||
        !isActive()) {
      return false;
    }
    final operationEpoch = ++_operationEpoch;
    _inProgressEpoch = operationEpoch;
    final nextTicket = ticket.nextAttempt(++_attemptSequence);
    _retryTicket = nextTicket;
    _publish(
      ProfileHydrationState.hydrating(ticket: nextTicket),
      onHydrationStateChanged,
    );
    try {
      final outcome = await _resolve(plan);
      if (!isActive() ||
          operationEpoch != _operationEpoch ||
          _retryTicket != nextTicket ||
          (isHydrationCurrent != null && !isHydrationCurrent(nextTicket))) {
        return false;
      }
      switch (outcome.kind) {
        case ProfileHydrationOutcomeKind.noActiveProfile:
          final error = StateError(
            'active profile retry resolved without an active profile',
          );
          final failure = ProfileHydrationFailure(
            phase: ProfileHydrationPhase.unknown,
            cause: error,
            stackTrace: StackTrace.current,
            target: nextTicket.target,
          );
          _publish(
            ProfileHydrationState.failed(
              attempt: nextTicket.attempt,
              failure: failure,
              ticket: nextTicket,
            ),
            onHydrationStateChanged,
          );
          onFailure(error, failure.stackTrace);
          return false;
        case ProfileHydrationOutcomeKind.ready:
          applyResolved(outcome.update!);
          _retryPlan = null;
          _retryTicket = null;
          final resolvedTicket = ProfileHydrationRetryTicket(
            target: outcome.target ?? nextTicket.target,
            attempt: nextTicket.attempt,
          );
          _publish(
            ProfileHydrationState.ready(ticket: resolvedTicket),
            onHydrationStateChanged,
          );
          return true;
        case ProfileHydrationOutcomeKind.failed:
          final failure = outcome.failure!;
          final failedTicket =
              failure.target == nextTicket.target ? nextTicket : null;
          if (failedTicket == null) {
            _retryPlan = null;
            _retryTicket = null;
          }
          _publish(
            ProfileHydrationState.failed(
              attempt: nextTicket.attempt,
              failure: failure,
              ticket: failedTicket,
            ),
            onHydrationStateChanged,
          );
          onFailure(failure.cause, failure.stackTrace);
          return false;
      }
    } finally {
      if (_inProgressEpoch == operationEpoch) {
        _inProgressEpoch = null;
      }
    }
  }

  void invalidateRetry() {
    _operationEpoch += 1;
    _inProgressEpoch = null;
    _retryPlan = null;
    _retryTicket = null;
  }

  Future<ProfileHydrationOutcome> _resolve(ProfileRestorePlan plan) async {
    final resolver = _resolveOutcome;
    if (resolver != null) {
      try {
        return await resolver(plan);
      } on ProfileHydrationFailure catch (failure) {
        return ProfileHydrationOutcome.failed(failure);
      } catch (error, stackTrace) {
        return ProfileHydrationOutcome.failed(
          ProfileHydrationFailure(
            phase: ProfileHydrationPhase.unknown,
            cause: error,
            stackTrace: stackTrace,
            target: plan.hydrationTarget,
          ),
        );
      }
    }
    try {
      final update = await _resolvePlan(plan);
      if (update == null) {
        if (plan.activeSummary == null) {
          return const ProfileHydrationOutcome.noActiveProfile();
        }
        final error = StateError(
          'active profile resolver returned no hydrated update',
        );
        return ProfileHydrationOutcome.failed(
          ProfileHydrationFailure(
            phase: ProfileHydrationPhase.unknown,
            cause: error,
            stackTrace: StackTrace.current,
            target: plan.hydrationTarget,
          ),
        );
      }
      return ProfileHydrationOutcome.ready(
        target: plan.hydrationTarget,
        update: update,
      );
    } on ProfileHydrationFailure catch (failure) {
      return ProfileHydrationOutcome.failed(failure);
    } catch (error, stackTrace) {
      return ProfileHydrationOutcome.failed(
        ProfileHydrationFailure(
          phase: ProfileHydrationPhase.unknown,
          cause: error,
          stackTrace: stackTrace,
          target: plan.hydrationTarget,
        ),
      );
    }
  }

  void _publish(
    ProfileHydrationState state,
    ProfileHydrationStateApplier? applier,
  ) {
    _hydrationState = state;
    applier?.call(state);
  }
}
