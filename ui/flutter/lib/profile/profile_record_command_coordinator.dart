import '../bridge/control_v1_errors.dart';
import '../bridge/models.dart';
import 'profile_mutation_recovery.dart';
import 'profile_record_selection_state.dart';
import 'profile_workspace_state.dart';

typedef ProfileSummaryWorkspaceProvider = ProfileWorkspaceSnapshot Function();
typedef ProfileSummaryActivator = Future<ProfileMutationCommit> Function(
  String profileId, {
  NetPilotMutationHandle? resumeHandle,
});
typedef ProfileSummaryRenamer = Future<ProfileMutationCommit> Function(
  ProfileCatalogMutationOwnerView owner,
  String sourceName, {
  NetPilotMutationHandle? resumeHandle,
});
typedef ProfileSummaryDeleter = Future<ProfileMutationCommit> Function(
  ProfileCatalogMutationOwnerView owner, {
  NetPilotMutationHandle? resumeHandle,
});
typedef ProfileSummaryListLoader = Future<ProfileListView> Function({
  CoreStateVersionView? minimumStateVersion,
});

class ProfileSummaryActivationResult {
  const ProfileSummaryActivationResult({
    required this.summary,
    required this.profileList,
  });

  final ProfileSummaryView summary;
  final ProfileListView profileList;
}

class ProfileSummaryActionPlanResult {
  const ProfileSummaryActionPlanResult({
    required this.plan,
    required this.profileList,
  });

  final ProfileSummaryActionPlan plan;
  final ProfileListView profileList;
}

class ProfileSummaryCommandCoordinator {
  ProfileSummaryCommandCoordinator({
    required ProfileSummaryWorkspaceProvider current,
    required ProfileSummaryActivator activateProfile,
    required ProfileSummaryRenamer renameProfile,
    required ProfileSummaryDeleter deleteProfile,
    required ProfileSummaryListLoader listProfiles,
    required ProfileMutationRecoveryCoordinator mutationRecovery,
  })  : _current = current,
        _activateProfile = activateProfile,
        _renameProfile = renameProfile,
        _deleteProfile = deleteProfile,
        _listProfiles = listProfiles,
        _mutationRecovery = mutationRecovery;

  final ProfileSummaryWorkspaceProvider _current;
  final ProfileSummaryActivator _activateProfile;
  final ProfileSummaryRenamer _renameProfile;
  final ProfileSummaryDeleter _deleteProfile;
  final ProfileSummaryListLoader _listProfiles;
  final ProfileMutationRecoveryCoordinator _mutationRecovery;

  ProfileMutationRecoveryState? get pendingMutationRecovery =>
      _mutationRecovery.pending;

  Future<ProfileSummaryActivationResult> select(
      ProfileSummaryView summary) async {
    final profileId = summary.id;
    final intent = ProfileMutationIntent.activate(profileId);
    final commit = await _executeOrResume(
      intent,
      (resumeHandle) => _activateProfile(
        profileId,
        resumeHandle: resumeHandle,
      ),
    );
    _requireMatchingCommittedProfileHydration(
      intent,
      commit.profileId,
      profileId,
      operation: 'activate',
    );
    final profileList = await _loadProfiles(intent, commit);
    final activated = _authoritativeSummaryHydration(
      intent,
      profileList,
      profileId,
      operation: 'activate',
    );
    if (!activated.active && profileList.activeProfileId != profileId) {
      _failHydration(
        intent,
        stage: 'authoritativeActivation',
        error: StateError(
          'activate profile refresh did not mark profile $profileId active',
        ),
      );
    }
    return ProfileSummaryActivationResult(
      summary: activated,
      profileList: profileList,
    );
  }

  Future<ProfileSummaryActionPlanResult> rename({
    required ProfileCatalogMutationOwnerView owner,
    required String sourceName,
  }) async {
    final profileId = owner.summary.id;
    final intent = ProfileMutationIntent.rename(owner, sourceName);
    final commit = await _executeOrResume(
      intent,
      (resumeHandle) => _renameProfile(
        owner,
        sourceName,
        resumeHandle: resumeHandle,
      ),
    );
    _requireMatchingCommittedProfileHydration(
      intent,
      commit.profileId,
      profileId,
      operation: 'rename',
    );
    final profileList = await _loadProfiles(intent, commit);
    final renamed = _authoritativeSummaryHydration(
      intent,
      profileList,
      profileId,
      operation: 'rename',
    );
    try {
      return ProfileSummaryActionPlanResult(
        plan: renamedProfileSummaryActionPlan(
          current: _current(),
          renamed: renamed,
          profileList: profileList,
        ),
        profileList: profileList,
      );
    } catch (error, stackTrace) {
      _mutationRecovery.hydrationFailed(
        intent,
        stage: 'actionPlanPreparation',
        error: error,
        stackTrace: stackTrace,
      );
    }
  }

  Future<ProfileSummaryActionPlanResult> delete(
    ProfileCatalogMutationOwnerView owner,
  ) async {
    final profileId = owner.summary.id;
    final intent = ProfileMutationIntent.delete(owner);
    final commit = await _executeOrResume(
      intent,
      (resumeHandle) => _deleteProfile(
        owner,
        resumeHandle: resumeHandle,
      ),
    );
    _requireMatchingCommittedProfileHydration(
      intent,
      commit.profileId,
      profileId,
      operation: 'delete',
    );
    final profileList = await _loadProfiles(intent, commit);
    if (profileList.profiles.any((item) => item.id == profileId)) {
      _failHydration(
        intent,
        stage: 'authoritativeDeletion',
        error: StateError(
          'delete profile refresh still contains profile $profileId',
        ),
      );
    }
    try {
      return ProfileSummaryActionPlanResult(
        plan: deletedProfileSummaryActionPlan(
          current: _current(),
          profileList: profileList,
        ),
        profileList: profileList,
      );
    } catch (error, stackTrace) {
      _mutationRecovery.hydrationFailed(
        intent,
        stage: 'actionPlanPreparation',
        error: error,
        stackTrace: stackTrace,
      );
    }
  }

  Future<ProfileMutationCommit> _executeOrResume(
    ProfileMutationIntent intent,
    Future<ProfileMutationCommit> Function(
      NetPilotMutationHandle? resumeHandle,
    ) execute,
  ) async {
    final claim = _mutationRecovery.claim(intent);
    final committed = claim.committed;
    if (committed != null) {
      return committed.commit;
    }
    try {
      final commit = await execute(claim.resumeHandle);
      return _mutationRecovery.mutationCommitted(intent, commit).commit;
    } on NetPilotMutationPendingException catch (error) {
      _mutationRecovery.mutationNeedsResume(intent, error);
      rethrow;
    } catch (_) {
      _mutationRecovery.mutationFailed(intent);
      rethrow;
    }
  }

  Future<ProfileListView> _loadProfiles(
    ProfileMutationIntent intent,
    ProfileMutationCommit commit,
  ) async {
    try {
      final profileList = await _listProfiles(
        minimumStateVersion: commit.stateVersion,
      );
      if (!profileList.stateVersion.covers(commit.stateVersion)) {
        throw StateError(
          'profile catalog does not cover committed state version',
        );
      }
      return profileList;
    } catch (error, stackTrace) {
      _mutationRecovery.hydrationFailed(
        intent,
        stage: 'listProfiles',
        error: error,
        stackTrace: stackTrace,
      );
    }
  }

  ProfileSummaryView _authoritativeSummaryHydration(
    ProfileMutationIntent intent,
    ProfileListView profileList,
    String profileId, {
    required String operation,
  }) {
    try {
      final matches = profileList.profiles
          .where((summary) => summary.id == profileId)
          .toList(growable: false);
      if (matches.length != 1) {
        throw StateError(
          '$operation profile refresh returned ${matches.length} summaries for $profileId',
        );
      }
      return matches.single;
    } catch (error, stackTrace) {
      _mutationRecovery.hydrationFailed(
        intent,
        stage: 'authoritativeProfile',
        error: error,
        stackTrace: stackTrace,
      );
    }
  }

  void _requireMatchingCommittedProfileHydration(
    ProfileMutationIntent intent,
    String committedProfileId,
    String expectedProfileId, {
    required String operation,
  }) {
    if (committedProfileId != expectedProfileId) {
      _failHydration(
        intent,
        stage: 'mutationResponseIdentity',
        error: StateError(
          '$operation mutation committed profile $committedProfileId instead of $expectedProfileId',
        ),
      );
    }
  }

  Never _failHydration(
    ProfileMutationIntent intent, {
    required String stage,
    required Object error,
  }) {
    return _mutationRecovery.hydrationFailed(
      intent,
      stage: stage,
      error: error,
      stackTrace: StackTrace.current,
    );
  }
}
