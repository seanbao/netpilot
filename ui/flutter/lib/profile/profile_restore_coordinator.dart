import '../bridge/models.dart';
import 'profile_action_state.dart';
import 'profile_hydration_snapshot_loader.dart';
import 'profile_hydration_state.dart';
import 'profile_restore_state.dart';
import 'profile_workspace_state.dart';

typedef ProfileRestoreWorkspaceProvider = ProfileWorkspaceSnapshot Function();
typedef ProfileRestoreMutationRecovery = Future<void> Function();
typedef ProfileRestorePreferencesLoader = Future<UiPreferencesView> Function();
typedef ProfileRestoreProfileListLoader = Future<ProfileListView> Function({
  CoreStateVersionView? minimumStateVersion,
});
typedef ProfileRestoreContentLoader = Future<ProfileContentView> Function(
  String profileId, {
  required String expectedContentSha256,
});
typedef ProfileRestoreDetailLoader = Future<ProfileDetailView> Function(
  String profileId, {
  required String expectedContentSha256,
  CoreStateVersionView? minimumStateVersion,
});
typedef ProfileRestoreRuntimeConfigLoader = Future<RuntimeConfigView> Function(
  String profileId, {
  bool preview,
});

class ProfileRestoreCoordinator {
  ProfileRestoreCoordinator({
    required ProfileRestoreWorkspaceProvider current,
    required ProfileRestoreMutationRecovery recoverMutations,
    required ProfileRestorePreferencesLoader loadPreferences,
    required ProfileRestoreProfileListLoader listProfiles,
    required ProfileRestoreDetailLoader loadProfileDetail,
    required ProfileRestoreContentLoader loadProfileContent,
    required ProfileRestoreRuntimeConfigLoader loadRuntimeConfig,
  })  : _current = current,
        _recoverMutations = recoverMutations,
        _loadPreferences = loadPreferences,
        _listProfiles = listProfiles,
        _hydrationLoader = ProfileHydrationSnapshotLoader(
          listProfiles: listProfiles,
          loadProfileDetail: loadProfileDetail,
          loadProfileContent: loadProfileContent,
          loadRuntimeConfig: loadRuntimeConfig,
        );

  final ProfileRestoreWorkspaceProvider _current;
  final ProfileRestoreMutationRecovery _recoverMutations;
  final ProfileRestorePreferencesLoader _loadPreferences;
  final ProfileRestoreProfileListLoader _listProfiles;
  final ProfileHydrationSnapshotLoader _hydrationLoader;

  Future<ProfileRestorePlan> loadPlan() async {
    await _recoverMutations();
    final preferences = await _loadPreferences();
    final profileList = await _listProfiles();
    return profileRestorePlan(
      current: _current(),
      preferences: preferences,
      profileList: profileList,
    );
  }

  Future<ProfileActionStateUpdate?> resolvePlan(ProfileRestorePlan plan) async {
    final outcome = await resolvePlanOutcome(plan);
    switch (outcome.kind) {
      case ProfileHydrationOutcomeKind.noActiveProfile:
        return null;
      case ProfileHydrationOutcomeKind.ready:
        return outcome.update;
      case ProfileHydrationOutcomeKind.failed:
        final failure = outcome.failure!;
        Error.throwWithStackTrace(failure, failure.stackTrace);
    }
  }

  Future<ProfileHydrationOutcome> resolvePlanOutcome(
    ProfileRestorePlan plan,
  ) async {
    final active = plan.activeSummary;
    if (active == null) {
      final initialCatalog = _initialCatalog(plan);
      if (initialCatalog != null) {
        try {
          await _hydrationLoader.closeInactive(
            initialCatalog: initialCatalog,
          );
        } on ProfileHydrationSnapshotFailure catch (failure) {
          return ProfileHydrationOutcome.failed(
            ProfileHydrationFailure(
              phase: _hydrationPhase(failure.phase),
              cause: failure.cause,
              stackTrace: failure.stackTrace,
            ),
          );
        }
      }
      return const ProfileHydrationOutcome.noActiveProfile();
    }
    final target = plan.hydrationTarget;
    if (target == null) {
      final error = StateError(
        'active profile restore plan omitted the catalog state version',
      );
      return ProfileHydrationOutcome.failed(
        ProfileHydrationFailure(
          phase: ProfileHydrationPhase.catalog,
          cause: error,
          stackTrace: StackTrace.current,
        ),
      );
    }
    final initialCatalog = _initialCatalog(plan);
    if (initialCatalog == null) {
      final error = StateError(
        'active profile restore plan omitted its authoritative catalog',
      );
      return ProfileHydrationOutcome.failed(
        ProfileHydrationFailure(
          phase: ProfileHydrationPhase.catalog,
          cause: error,
          stackTrace: StackTrace.current,
          target: target,
        ),
      );
    }
    late final ProfileHydrationSnapshot snapshot;
    try {
      snapshot = await _hydrationLoader.loadActive(
        initialCatalog: initialCatalog,
        expectedSummary: active,
        minimumStateVersion: target.catalogStateVersion,
        includeContent: true,
      );
    } on ProfileHydrationSnapshotFailure catch (failure) {
      return ProfileHydrationOutcome.failed(
        ProfileHydrationFailure(
          phase: _hydrationPhase(failure.phase),
          cause: failure.cause,
          stackTrace: failure.stackTrace,
          target: target,
        ),
      );
    } catch (error, stackTrace) {
      return ProfileHydrationOutcome.failed(
        ProfileHydrationFailure(
          phase: ProfileHydrationPhase.unknown,
          cause: error,
          stackTrace: stackTrace,
          target: target,
        ),
      );
    }
    return ProfileHydrationOutcome.ready(
      target: ProfileHydrationTarget.fromSummary(
        summary: snapshot.summary,
        catalogStateVersion: snapshot.catalog.stateVersion,
      ),
      update: profileSummaryActionUpdate(
        current: plan.workspace,
        summary: snapshot.summary,
        profile: snapshot.profile,
        editorContent: snapshot.content!.content,
        runtimeConfig: snapshot.runtimeConfig,
        profileList: snapshot.catalog,
      ),
    );
  }

  ProfileListView? _initialCatalog(ProfileRestorePlan plan) {
    return plan.workspace.catalog;
  }

  ProfileHydrationPhase _hydrationPhase(
    ProfileHydrationSnapshotPhase phase,
  ) {
    return switch (phase) {
      ProfileHydrationSnapshotPhase.catalog => ProfileHydrationPhase.catalog,
      ProfileHydrationSnapshotPhase.detail => ProfileHydrationPhase.detail,
      ProfileHydrationSnapshotPhase.content => ProfileHydrationPhase.content,
      ProfileHydrationSnapshotPhase.runtime => ProfileHydrationPhase.runtime,
    };
  }
}
