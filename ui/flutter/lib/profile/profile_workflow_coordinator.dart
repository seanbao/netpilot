import '../bridge/models.dart';
import '../bridge/control_v1_errors.dart';
import 'profile_action_state.dart';
import 'profile_editor_state.dart';
import 'profile_hydration_snapshot_loader.dart';
import 'profile_mutation_recovery.dart';
import 'profile_record_selection_state.dart';
import 'profile_workspace_state.dart';

export 'profile_mutation_recovery.dart';

typedef ProfileWorkspaceProvider = ProfileWorkspaceSnapshot Function();

typedef ProfileSaveProfile = Future<ProfileMutationCommit> Function(
  String content, {
  required String sourceName,
  String? profileId,
  String? expectedProfileContentSha256,
  NetPilotMutationHandle? resumeHandle,
});

typedef ProfileSaveProfileWithRoutingPolicyReconcile
    = Future<ProfileMutationCommit> Function(
  String content, {
  required String sourceName,
  required String profileId,
  required String expectedProfileContentSha256,
  required RoutingPolicyReconcileDecisionView routingPolicyReconcile,
  NetPilotMutationHandle? resumeHandle,
});

typedef ProfileSaveStagedProfile = Future<ProfileMutationCommit> Function(
  ProfileContentLeaseView contentLease, {
  required String sourceName,
  String? profileId,
  String? expectedProfileContentSha256,
  NetPilotMutationHandle? resumeHandle,
});

typedef ProfileRuntimeConfigLoader = Future<RuntimeConfigView> Function(
  String profileId, {
  bool preview,
});

typedef ProfileContentLoader = Future<ProfileContentView> Function(
  String profileId, {
  required String expectedContentSha256,
});

typedef ProfileDetailLoader = Future<ProfileDetailView> Function(
  String profileId, {
  required String expectedContentSha256,
  CoreStateVersionView? minimumStateVersion,
});

typedef ProfileListLoader = Future<ProfileListView> Function({
  CoreStateVersionView? minimumStateVersion,
});

class ProfileSavedWorkflowResult {
  const ProfileSavedWorkflowResult({
    required this.profile,
    required this.stateVersion,
    required this.update,
  });

  final ProfileView profile;
  final CoreStateVersionView stateVersion;
  final ProfileActionStateUpdate update;
}

class ProfileWorkflowCoordinator {
  ProfileWorkflowCoordinator({
    required ProfileWorkspaceProvider current,
    required ProfileSaveProfile saveProfile,
    ProfileSaveProfileWithRoutingPolicyReconcile?
        saveProfileWithRoutingPolicyReconcile,
    ProfileSaveStagedProfile? saveStagedProfile,
    required ProfileDetailLoader loadProfileDetail,
    required ProfileContentLoader loadProfileContent,
    required ProfileRuntimeConfigLoader loadRuntimeConfig,
    required ProfileListLoader listProfiles,
    required ProfileMutationRecoveryCoordinator mutationRecovery,
  })  : _current = current,
        _saveProfile = saveProfile,
        _saveProfileWithRoutingPolicyReconcile =
            saveProfileWithRoutingPolicyReconcile,
        _saveStagedProfile = saveStagedProfile,
        _listProfiles = listProfiles,
        _hydrationLoader = ProfileHydrationSnapshotLoader(
          listProfiles: listProfiles,
          loadProfileDetail: loadProfileDetail,
          loadProfileContent: loadProfileContent,
          loadRuntimeConfig: loadRuntimeConfig,
        ),
        _mutationRecovery = mutationRecovery;

  final ProfileWorkspaceProvider _current;
  final ProfileSaveProfile _saveProfile;
  final ProfileSaveProfileWithRoutingPolicyReconcile?
      _saveProfileWithRoutingPolicyReconcile;
  final ProfileSaveStagedProfile? _saveStagedProfile;
  final ProfileListLoader _listProfiles;
  final ProfileHydrationSnapshotLoader _hydrationLoader;

  Future<ProfileView> loadSavedProfile(String id) =>
      _hydrationLoader.loadSavedProfile(id);
  final ProfileMutationRecoveryCoordinator _mutationRecovery;

  ProfileMutationRecoveryState? get pendingMutationRecovery =>
      _mutationRecovery.pending;

  Future<ProfileSavedWorkflowResult> saveProfileContent({
    required String content,
    required String sourceName,
    required int? nextTabIndex,
    RoutingPolicyReconcileDecisionView? routingPolicyReconcile,
  }) async {
    final editorProfileId = _current().editorBinding?.profileId;
    return _saveInlineProfileContent(
      content: content,
      sourceName: sourceName,
      nextTabIndex: nextTabIndex,
      profileId: editorProfileId,
      expectedProfileContentSha256:
          _expectedProfileContentSha256(editorProfileId),
      routingPolicyReconcile: routingPolicyReconcile,
    );
  }

  Future<ProfileSavedWorkflowResult> importProfileContentAsCopy({
    required String content,
    required String sourceName,
    required int? nextTabIndex,
  }) {
    return _saveInlineProfileContent(
      content: content,
      sourceName: sourceName,
      nextTabIndex: nextTabIndex,
      profileId: null,
      expectedProfileContentSha256: null,
      routingPolicyReconcile: null,
    );
  }

  Future<ProfileSavedWorkflowResult> _saveInlineProfileContent({
    required String content,
    required String sourceName,
    required int? nextTabIndex,
    required String? profileId,
    required String? expectedProfileContentSha256,
    required RoutingPolicyReconcileDecisionView? routingPolicyReconcile,
  }) {
    if (routingPolicyReconcile != null &&
        (profileId == null || expectedProfileContentSha256 == null)) {
      throw StateError(
        'routing-policy reconcile requires an exact bound Profile save',
      );
    }
    final intent = ProfileMutationIntent.save(
      content: content,
      sourceName: sourceName,
      profileId: profileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
      nextTabIndex: nextTabIndex,
      routingPolicyReconcile: routingPolicyReconcile,
    );
    return _saveProfileSource(
      intent: intent,
      nextTabIndex: nextTabIndex,
      submittedContent: content,
      executeMutation: (resumeHandle) {
        final reconcile = routingPolicyReconcile;
        if (reconcile == null) {
          return _saveProfile(
            content,
            sourceName: sourceName,
            profileId: profileId,
            expectedProfileContentSha256: expectedProfileContentSha256,
            resumeHandle: resumeHandle,
          );
        }
        final saveWithReconcile = _saveProfileWithRoutingPolicyReconcile;
        if (saveWithReconcile == null) {
          throw StateError('routing-policy reconcile save is not configured');
        }
        return saveWithReconcile(
          content,
          sourceName: sourceName,
          profileId: profileId!,
          expectedProfileContentSha256: expectedProfileContentSha256!,
          routingPolicyReconcile: reconcile,
          resumeHandle: resumeHandle,
        );
      },
    );
  }

  Future<ProfileSavedWorkflowResult> saveStagedProfileContent({
    required ProfileContentLeaseView contentLease,
    required String sourceName,
    required int? nextTabIndex,
  }) async {
    final saveStagedProfile = _saveStagedProfile;
    if (saveStagedProfile == null) {
      throw StateError('staged profile save is not configured');
    }
    // A picked file is an imported document, not an edit of the currently
    // bound profile. Keep the old binding untouched through preview, then
    // create and bind the new profile only after the mutation is committed.
    const String? editorProfileId = null;
    const String? expectedProfileContentSha256 = null;
    final intent = ProfileMutationIntent.saveStaged(
      contentDescriptor: contentLease.descriptor,
      sourceName: sourceName,
      profileId: editorProfileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
      nextTabIndex: nextTabIndex,
    );
    return _saveProfileSource(
      intent: intent,
      nextTabIndex: nextTabIndex,
      submittedContent: null,
      executeMutation: (resumeHandle) => saveStagedProfile(
        contentLease,
        sourceName: sourceName,
        profileId: editorProfileId,
        expectedProfileContentSha256: expectedProfileContentSha256,
        resumeHandle: resumeHandle,
      ),
    );
  }

  Future<ProfileSavedWorkflowResult> _saveProfileSource({
    required ProfileMutationIntent intent,
    required int? nextTabIndex,
    required String? submittedContent,
    required Future<ProfileMutationCommit> Function(
      NetPilotMutationHandle? resumeHandle,
    ) executeMutation,
  }) async {
    final claim = _mutationRecovery.claim(intent);
    var committed = claim.committed;
    if (claim.requiresMutation) {
      late final ProfileMutationCommit commit;
      try {
        commit = await executeMutation(claim.resumeHandle);
      } on NetPilotMutationPendingException catch (error) {
        _mutationRecovery.mutationNeedsResume(intent, error);
        rethrow;
      } catch (_) {
        _mutationRecovery.mutationFailed(intent);
        rethrow;
      }
      committed = _mutationRecovery.mutationCommitted(intent, commit);
    }
    final commit = committed!.commit;
    final profileId = commit.profileId;
    late final ProfileListView initialProfileList;
    try {
      initialProfileList = await _listProfiles(
        minimumStateVersion: commit.stateVersion,
      );
      if (!initialProfileList.stateVersion.covers(commit.stateVersion)) {
        throw StateError(
          'profile catalog does not cover committed state version',
        );
      }
    } catch (error, stackTrace) {
      _mutationRecovery.hydrationFailed(
        intent,
        stage: 'listProfiles',
        error: error,
        stackTrace: stackTrace,
      );
    }
    final submitted = submittedContent == null
        ? null
        : BoundProfileEditorContent(profileId, submittedContent);
    final submittedContentSha256 = submitted?.sha256;
    late final ProfileSummaryView initialSummary;
    try {
      initialSummary = _authoritativeSavedSummary(
        initialProfileList,
        profileId,
      );
      if (submittedContentSha256 != null &&
          submittedContentSha256 != initialSummary.contentSha256 &&
          initialProfileList.stateVersion == commit.stateVersion) {
        throw StateError(
            'committed catalog revision differs from the submitted bytes');
      }
    } catch (error, stackTrace) {
      _mutationRecovery.hydrationFailed(
        intent,
        stage: 'authoritativeProfile',
        error: error,
        stackTrace: stackTrace,
      );
    }
    late final ProfileHydrationSnapshot snapshot;
    try {
      snapshot = await _hydrationLoader.loadActive(
        initialCatalog: initialProfileList,
        expectedSummary: initialSummary,
        minimumStateVersion: commit.stateVersion,
        includeContent: submittedContentSha256 != initialSummary.contentSha256,
      );
    } on ProfileHydrationSnapshotFailure catch (failure) {
      _mutationRecovery.hydrationFailed(
        intent,
        stage: failure.stage,
        error: failure.cause,
        stackTrace: failure.stackTrace,
      );
    } catch (error, stackTrace) {
      _mutationRecovery.hydrationFailed(
        intent,
        stage: 'hydrationSnapshot',
        error: error,
        stackTrace: stackTrace,
      );
    }
    late final ProfileSavedWorkflowResult result;
    try {
      final hydrated = snapshot.content;
      final boundContent = hydrated == null
          ? submitted
          : BoundProfileEditorContent(profileId, hydrated.content);
      if (boundContent == null || !boundContent.matches(snapshot.profile)) {
        throw StateError('editor bytes differ from the authoritative revision');
      }
      final update = savedProfileActionUpdate(
        current: _current(),
        profile: snapshot.profile,
        profileList: snapshot.catalog,
        runtimeConfig: snapshot.runtimeConfig,
        editorContent: submittedContent == null ? hydrated?.content : null,
        boundContent: boundContent,
        submittedContent: submittedContent,
        nextTabIndex: nextTabIndex,
      );
      result = ProfileSavedWorkflowResult(
        profile: snapshot.profile,
        stateVersion: snapshot.catalog.stateVersion,
        update: update,
      );
    } catch (error, stackTrace) {
      _mutationRecovery.hydrationFailed(
        intent,
        stage: 'workspaceProjection',
        error: error,
        stackTrace: stackTrace,
      );
    }
    _mutationRecovery.complete(intent);
    return result;
  }

  String? _expectedProfileContentSha256(String? editorProfileId) {
    if (editorProfileId == null) {
      return null;
    }
    final profile = _current().profile;
    if (profile == null ||
        profile.id != editorProfileId ||
        profile.contentSha256.isEmpty) {
      throw StateError(
        'bound profile update has no authoritative old content hash',
      );
    }
    return profile.contentSha256;
  }

  Future<ProfileActionStateUpdate?> applySummaryActionPlan(
    ProfileSummaryActionPlan plan, {
    ProfileListView? profileList,
  }) async {
    final summary = plan.summaryToActivate;
    if (summary != null) {
      return activateProfileSummary(
        summary,
        profileList: profileList,
        includeContent: plan.hydrateEditorContent,
      );
    }

    final update = plan.immediateUpdate;
    if (update == null) {
      return null;
    }
    return update;
  }

  Future<ProfileActionStateUpdate> activateProfileSummary(
    ProfileSummaryView summary, {
    ProfileListView? profileList,
    bool includeContent = true,
  }) async {
    final initialCatalog = profileList ?? _currentCatalog();
    final snapshot = await _hydrationLoader.loadActive(
      initialCatalog: initialCatalog,
      expectedSummary: summary,
      minimumStateVersion: initialCatalog.stateVersion,
      includeContent: includeContent,
    );
    final update = profileSummaryActionUpdate(
      current: _current(),
      summary: snapshot.summary,
      profile: snapshot.profile,
      editorContent: snapshot.content?.content,
      runtimeConfig: snapshot.runtimeConfig,
      profileList: snapshot.catalog,
    );
    return update;
  }

  ProfileListView _currentCatalog() {
    final current = _current();
    final catalog = current.catalog;
    if (catalog == null) {
      throw StateError(
        'profile activation hydration requires an authoritative catalog',
      );
    }
    return catalog;
  }

  ProfileSummaryView _authoritativeSavedSummary(
    ProfileListView profileList,
    String profileId,
  ) {
    final matches = profileList.profiles
        .where((summary) => summary.id == profileId)
        .toList(growable: false);
    if (matches.length != 1) {
      throw StateError(
        'save profile refresh returned ${matches.length} summaries for $profileId',
      );
    }
    return matches.single;
  }
}
