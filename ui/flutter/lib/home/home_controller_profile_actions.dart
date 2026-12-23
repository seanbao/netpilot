part of 'home_controller.dart';

extension HomeProfileActions on HomeController {
  DailyUseClientPort? get dailyUseClient => _bridge.dailyUse;
  bool get androidConnectionOwnerRulesAvailable =>
      _bridge.androidConnectionOwnerRulesAvailable;

  Future<ProfileView?> subscriptionReviewProfile(
      ProfileSubscriptionSource source) async {
    final lifecycle = await dailyUseClient?.profileLifecycle(source.profileId);
    if (lifecycle?.httpsSubscriptionSource != source ||
        lifecycle?.subscription?.trustedLanHttps != false) {
      return null;
    }
    return _profileWorkflow.loadSavedProfile(source.profileId);
  }

  Future<PickedProfileView?> pickProfileBackupFile() =>
      _bridge.pickProfileFile();

  Future<void> releaseProfileBackupContent(ProfileContentLeaseView lease) =>
      _bridge.releaseProfileContent(lease);

  Future<ExportDiagnosticsResultView> exportProfileBackup(
          String content, String fileName) =>
      _bridge.exportDiagnostics(content, fileName: fileName);

  bool get canExportProfileYaml =>
      isActive && !_operation.busy && !_profileEditor.hasUnsavedChanges;

  Future<String> readSavedProfileYaml(ProfileView profile) async {
    final saved = await _bridge.getProfileContent(profile.id,
        expectedContentSha256: profile.contentSha256);
    final current = _workspace.profile;
    if (!canExportProfileYaml ||
        current?.id != profile.id ||
        current?.contentSha256 != profile.contentSha256 ||
        current?.sourceName != profile.sourceName) {
      throw StateError('The selected saved profile changed during export.');
    }
    return saved.content;
  }

  Future<void> synchronizeProfileMaintenanceCommit(
      RuntimeMutationCommit commit) async {
    if (!isActive) return;
    _beginProfileAction();
    _profileMaintenanceNeedsHydration = commit;
    final generation = _profileActionGeneration;
    final knownProfileIds = _workspace.profiles.map((p) => p.id).toSet();
    final attempt = _profileHydration.attempt + 1;
    final editorOwner = ProfileHydrationEditorOwner.capture(
      workspace: _workspace,
      editor: _profileEditor,
      editorContent: contentController.text,
      profileActionGeneration: generation,
    );
    bool ownsHydration() => isActive && generation == _profileActionGeneration;
    _commit(() => _profileHydration =
        ProfileHydrationState.catalogLoading(attempt: attempt));
    try {
      final catalog =
          await _bridge.listProfiles(minimumStateVersion: commit.stateVersion);
      if (!ownsHydration()) return;
      if (!catalog.stateVersion.covers(commit.stateVersion) ||
          !catalog.profiles.any((profile) => profile.id == commit.profileId)) {
        throw StateError(
            'profile catalog does not cover the maintenance commit');
      }
      final active = catalog.activeSummary;
      if (active == null) {
        throw StateError('maintenance refresh omitted its active Profile');
      }
      _commit(() => _profileHydration = ProfileHydrationState.hydrating(
            ticket: ProfileHydrationRetryTicket(
              target: ProfileHydrationTarget.fromSummary(
                  summary: active, catalogStateVersion: catalog.stateVersion),
              attempt: attempt,
            ),
          ));
      // Hydrate the committed catalogue before publishing it. Startup restore
      // merges a catalogue into its old hydrated Profile and cannot represent
      // a maintenance commit that changed the active Profile or its content.
      // This workflow performs only reads; retry never replays the commit.
      final update = await _profileWorkflow.activateProfileSummary(
        active,
        profileList: catalog,
      );
      if (!ownsHydration()) return;
      final reconciled = editorOwner.reconcile(
        update: update,
        currentEditorContent: contentController.text,
        currentProfileActionGeneration: _profileActionGeneration,
      );
      ProfileView? newProfile;
      _commit(() {
        _applyProfileActionState(reconciled);
        final selected = _workspace.profile;
        if (selected != null &&
            selected.id == commit.profileId &&
            !knownProfileIds.contains(selected.id)) {
          newProfile = selected;
        }
        _profileMaintenanceNeedsHydration = null;
      });
      if (newProfile case final profile?) await _introduceProfile(profile);
    } catch (error, stackTrace) {
      if (!ownsHydration()) return;
      _commit(() => _profileHydration = ProfileHydrationState.failed(
            attempt: attempt,
            failure: ProfileHydrationFailure(
                phase: ProfileHydrationPhase.unknown,
                cause: error,
                stackTrace: stackTrace),
          ));
      rethrow;
    }
    if (!ownsHydration()) return;
    await syncTunnelStatus(ensureFreshAfterActive: true);
  }

  void _wireProfileCoordinators() {
    _profileWorkflow = ProfileWorkflowCoordinator(
      current: () => _workspace,
      saveProfile: (
        content, {
        required sourceName,
        profileId,
        expectedProfileContentSha256,
        resumeHandle,
      }) =>
          _bridge.saveProfile(
        content,
        sourceName: sourceName,
        profileId: profileId,
        expectedProfileContentSha256: expectedProfileContentSha256,
        resumeHandle: resumeHandle,
      ),
      saveProfileWithRoutingPolicyReconcile: (
        content, {
        required sourceName,
        required profileId,
        required expectedProfileContentSha256,
        required routingPolicyReconcile,
        resumeHandle,
      }) =>
          _bridge.saveProfileWithRoutingPolicyReconcile(
        content,
        sourceName: sourceName,
        profileId: profileId,
        expectedProfileContentSha256: expectedProfileContentSha256,
        routingPolicyReconcile: routingPolicyReconcile,
        resumeHandle: resumeHandle,
      ),
      saveStagedProfile: (
        contentLease, {
        required sourceName,
        profileId,
        expectedProfileContentSha256,
        resumeHandle,
      }) =>
          _bridge.saveStagedProfile(
        contentLease,
        sourceName: sourceName,
        profileId: profileId,
        expectedProfileContentSha256: expectedProfileContentSha256,
        resumeHandle: resumeHandle,
      ),
      loadProfileDetail: _bridge.getProfileDetail,
      loadRuntimeConfig: (profileId, {bool preview = false}) =>
          _bridge.runtimeConfig(profileId, preview: preview),
      loadProfileContent: (
        profileId, {
        required expectedContentSha256,
      }) =>
          _bridge.getProfileContent(
        profileId,
        expectedContentSha256: expectedContentSha256,
      ),
      listProfiles: _bridge.listProfiles,
      mutationRecovery: _profileMutationRecovery,
    );
    final profileImport = ProfileImportCoordinator(
      pickProfileFile: _bridge.pickProfileFile,
      importProfile: (draft) {
        final content = draft.content;
        if (content != null) {
          return _bridge.importProfile(
            content,
            sourceName: draft.sourceName,
          );
        }
        return _bridge.importStagedProfile(
          draft.contentLease!,
          sourceName: draft.sourceName,
        );
      },
      listProfiles: _bridge.listProfiles,
      inlineSourceName: _bridge.inlineProfileSourceName,
    );
    _profileImportAction = ProfileImportActionCoordinator(
      profileImport: profileImport,
      runOperation: (action, {required busyPhase}) =>
          runOperation(action, busyPhase: busyPhase),
      releaseContentLease: _bridge.releaseProfileContent,
    );
    final profileCompile = ProfileCompileCoordinator(
      listProfiles: _bridge.listProfiles,
      previewProfileArtifact: (
        content, {
        required sourceName,
        required minimumStateVersion,
        required smartRouting,
        baseProfileId,
        expectedBaseProfileContentSha256,
      }) =>
          _bridge.previewProfileArtifact(
        content,
        sourceName: sourceName,
        minimumStateVersion: minimumStateVersion,
        smartRouting: smartRouting,
        baseProfileId: baseProfileId,
        expectedBaseProfileContentSha256: expectedBaseProfileContentSha256,
      ),
    );
    _profileCompileAction = ProfileCompileActionCoordinator(
      previewDraft: profileCompile.previewDraft,
    );
    final profileRestore = ProfileRestoreCoordinator(
      current: () => _workspace,
      recoverMutations: _bridge.recoverCoreMutations,
      loadPreferences: _bridge.loadUiPreferences,
      listProfiles: _bridge.listProfiles,
      loadProfileDetail: _bridge.getProfileDetail,
      loadProfileContent: (
        profileId, {
        required expectedContentSha256,
      }) =>
          _bridge.getProfileContent(
        profileId,
        expectedContentSha256: expectedContentSha256,
      ),
      loadRuntimeConfig: (profileId, {bool preview = false}) =>
          _bridge.runtimeConfig(profileId, preview: preview),
    );
    _profileRestoreAction = ProfileRestoreActionCoordinator(
      loadPlan: profileRestore.loadPlan,
      resolvePlan: profileRestore.resolvePlan,
      resolveOutcome: profileRestore.resolvePlanOutcome,
    );
    final summaryCommand = ProfileSummaryCommandCoordinator(
      current: () => _workspace,
      activateProfile: (profileId, {resumeHandle}) => _bridge.activateProfile(
        profileId,
        resumeHandle: resumeHandle,
      ),
      renameProfile: (owner, sourceName, {resumeHandle}) =>
          _bridge.renameProfile(
        owner,
        sourceName,
        resumeHandle: resumeHandle,
      ),
      deleteProfile: (owner, {resumeHandle}) => _bridge.deleteProfile(
        owner,
        resumeHandle: resumeHandle,
      ),
      listProfiles: _bridge.listProfiles,
      mutationRecovery: _profileMutationRecovery,
    );
    _profileSummaryAction = ProfileSummaryActionCoordinator(
      selectSummary: summaryCommand.select,
      renameSummary: summaryCommand.rename,
      deleteSummary: summaryCommand.delete,
      hydrateSummary: _profileWorkflow.activateProfileSummary,
      applySummaryPlan: _profileWorkflow.applySummaryActionPlan,
      mutationRecovery: _profileMutationRecovery,
    );
  }

  Future<void> importProfile({
    required HomeProfilePreviewConfirmation confirmPreview,
    int tabIndexAfterImport = 0,
  }) {
    if (!_guardProfileMutation()) {
      return Future<void>.value();
    }
    final submittedContent = contentController.text;
    late ProfileImportEditorOwner importEditorOwner;
    return _profileImportAction.importInline(
      content: submittedContent,
      tabIndexAfterImport: tabIndexAfterImport,
      startAction: () {
        _beginProfileAction();
        importEditorOwner = ProfileImportEditorOwner.inline(
          editor: _profileEditor,
          editorContent: submittedContent,
          profileActionGeneration: _profileActionGeneration,
        );
      },
      settleAction: _recoverInvalidatedProfileHydration,
      ensureProfileText: ensureProfileText,
      isActive: () => isActive,
      confirmPreview: confirmPreview,
      saveProfileContent: (request) => _saveProfileImportRequest(
        request,
        editorOwner: importEditorOwner,
      ),
      useExistingProfile: (summary) => _useExistingProfileImportTarget(
        summary,
        editorOwner: importEditorOwner,
      ),
    );
  }

  Future<void> pickProfileFile({
    required HomeProfilePreviewConfirmation confirmPreview,
    int tabIndexAfterImport = 0,
    ({String name, String content})? openedFile,
    bool Function()? handoffCurrent,
  }) {
    if (openedFile == null && !_guardProfileMutation()) {
      return Future<void>.value();
    }
    late ProfileImportEditorOwner importEditorOwner;
    var started = false;
    bool current() => isActive && (handoffCurrent?.call() ?? true);
    return _profileImportAction.pickFile(
      tabIndexAfterImport: tabIndexAfterImport,
      startAfterConfirmation: openedFile != null,
      loadFile: openedFile == null
          ? null
          : () async => PickedProfileView(
                sourceName: openedFile.name,
                contentLease:
                    await _bridge.putProfileContent(openedFile.content),
              ),
      startAction: () {
        _beginProfileAction();
        started = true;
        importEditorOwner = ProfileImportEditorOwner.picked(
          editor: _profileEditor,
          editorContent: contentController.text,
          profileActionGeneration: _profileActionGeneration,
        );
      },
      settleAction: _recoverInvalidatedProfileHydration,
      isActive: () =>
          current() &&
          (openedFile == null || !started || externalProfileActionsReady),
      confirmPreview: (preview) async {
        final decision = await confirmPreview(preview);
        if (openedFile != null &&
            (!current() || !externalProfileActionsReady || _operation.busy)) {
          return null;
        }
        return decision;
      },
      saveProfileContent: (request) => _saveProfileImportRequest(
        request,
        editorOwner: importEditorOwner,
      ),
      useExistingProfile: (summary) => _useExistingProfileImportTarget(
        summary,
        editorOwner: importEditorOwner,
      ),
    );
  }

  Future<void> _useExistingProfileImportTarget(
    ProfileSummaryView summary, {
    required ProfileImportEditorOwner editorOwner,
  }) async {
    if (summary.active &&
        _workspace.catalogActiveProfileId == summary.id &&
        _workspace.profile?.id == summary.id) {
      return;
    }
    await _profileSummaryAction.select(
      summary,
      isActive: () => isActive,
      applyUpdate: (update) {
        final reconciled = editorOwner.reconcileExistingProfile(
          target: summary,
          update: update,
          currentEditorContent: contentController.text,
          currentProfileActionGeneration: _profileActionGeneration,
        );
        _commit(() => _applyProfileActionState(reconciled));
      },
    );
  }

  Future<ProfileView?> _saveProfileImportRequest(
    ProfileImportSaveRequest request, {
    required ProfileImportEditorOwner editorOwner,
  }) async {
    if (!_guardProfileMutation()) {
      return null;
    }
    final presentationOwner = ProfileImportPresentationOwner.capture(
      operation: _operation,
      tabIndex: _tabIndex,
    );
    final content = request.content;
    final result = content != null
        ? await _profileWorkflow.importProfileContentAsCopy(
            content: content,
            sourceName: request.sourceName,
            nextTabIndex: request.nextTabIndex,
          )
        : await _profileWorkflow.saveStagedProfileContent(
            contentLease: request.contentLease!,
            sourceName: request.sourceName,
            nextTabIndex: request.nextTabIndex,
          );
    if (!isActive) {
      return null;
    }
    final reconciled = editorOwner.reconcile(
      request: request,
      savedProfile: result.profile,
      savedStateVersion: result.stateVersion,
      update: result.update,
      currentEditorContent: contentController.text,
      currentProfileActionGeneration: _profileActionGeneration,
    );
    final ownsPresentation = presentationOwner.matches(
      currentOperation: _operation,
      currentTabIndex: _tabIndex,
    );
    final applicable = ownsPresentation
        ? reconciled
        : profileImportPreserveTabUpdate(result: reconciled);
    _commit(() => _applyProfileActionState(applicable));
    await _introduceProfile(result.profile);
    return result.profile;
  }

  String _currentSourceName() {
    if (_workspace.editorBinding == null) {
      return _bridge.inlineProfileSourceName;
    }
    return currentProfileSourceName(
      _workspace.profile,
      fallbackSourceName: _bridge.inlineProfileSourceName,
    );
  }

  Future<ProfileSavedWorkflowResult?> _saveCurrentProfileWorkflow({
    required ProfileSaveEditorOwner editorOwner,
    RoutingPolicyReconcileDecisionView? routingPolicyReconcile,
  }) async {
    if (!_guardProfileMutation()) {
      return null;
    }
    if (!editorOwner.matchesRequest(
      editor: _profileEditor,
      editorContent: contentController.text,
      sourceName: _currentSourceName(),
      currentProfileActionGeneration: _profileActionGeneration,
    )) {
      return null;
    }
    final result = await _profileWorkflow.saveProfileContent(
      content: editorOwner.content,
      sourceName: editorOwner.sourceName,
      nextTabIndex: editorOwner.nextTabIndex,
      routingPolicyReconcile: routingPolicyReconcile,
    );
    if (!isActive) {
      return null;
    }
    final reconciled = editorOwner.reconcile(
      savedProfile: result.profile,
      savedStateVersion: result.stateVersion,
      update: result.update,
      currentProfileActionGeneration: _profileActionGeneration,
    );
    _commit(() => _applyProfileActionState(reconciled));
    return result;
  }

  bool get _profileAccessBlockedByTunnel =>
      !isActive ||
      !_statusRefresh.hasAuthority ||
      _operation.tunnelReadWarning != null ||
      _profileSwitchInProgress ||
      _tunnelStartOperationId != null ||
      _tunnelStopInProgress ||
      _tunnelFailureResolutionInProgress ||
      _tunnelStatus.preparingStart != null ||
      _tunnelStatus.lifecycle.session is CorruptTunnelSessionIdentityView ||
      isTransientTunnelState(_tunnelStatus.lifecycle.state);

  bool get canPreviewProfile =>
      !_operation.busy &&
      !_profileAccessBlockedByTunnel &&
      (!_profileMutationBlocked || _profileEditor.isSaved) &&
      _profileEditor.canPreview;

  bool get canChangeProfiles =>
      !_recoveringStartup &&
      !_profileAccessBlockedByTunnel &&
      !_profileMutationBlocked;

  bool get externalProfileActionsReady {
    final operations = targetOperations;
    return canChangeProfiles &&
        !_profileEditor.hasUnsavedChanges &&
        (_profileHydration.status == ProfileHydrationStatus.ready ||
            _profileHydration.status ==
                ProfileHydrationStatus.noActiveProfile) &&
        (operations?.store == null ||
            operations!.initialized &&
                operations.storageError == null &&
                operations.pending == null);
  }

  Future<void> previewProfileArtifact() async {
    if (!canPreviewProfile) {
      return;
    }
    if (!ensureProfileText()) {
      return;
    }
    final snapshot = _currentProfileCompileSnapshot();
    if (snapshot == null) {
      return;
    }
    await runOperation(() async {
      await _profileCompileAction.preview(
        snapshot: snapshot,
        isCurrent: (owner) =>
            !_profileAccessBlockedByTunnel &&
            _isCurrentProfileCompileSnapshot(owner),
        applyPreview: _applyProfileArtifactPreview,
      );
    }, busyPhase: 'preview_profile_artifact');
  }

  Future<void> saveProfileChanges({
    HomeProfileSaveImpactReviewer? reviewImpact,
  }) async {
    if (!_profileEditor.canSaveBoundProfile ||
        !_guardProfileMutation() ||
        !ensureProfileText()) {
      return;
    }
    final snapshot = _currentProfileCompileSnapshot();
    if (snapshot == null || snapshot.baseProfileId == null) {
      return;
    }
    _beginProfileAction();
    final saveEditorOwner = ProfileSaveEditorOwner.capture(
      editor: _profileEditor,
      editorContent: contentController.text,
      sourceName: snapshot.sourceName,
      profileActionGeneration: _profileActionGeneration,
      nextTabIndex: null,
    );
    await runOperation(() async {
      final preview = await _profileCompileAction.preview(
        snapshot: snapshot,
        isCurrent: _isCurrentProfileCompileSnapshot,
        applyPreview: _applyProfileArtifactPreview,
      );
      if (preview == null || !_isCurrentProfileCompileSnapshot(snapshot)) {
        return;
      }
      final review = reviewImpact == null
          ? const ProfileSaveReviewDecision()
          : await reviewImpact(
              preview,
              _workspace.runtimeConfig?.routingPolicy,
              _tunnelStatus,
            );
      if (review == null || !_isCurrentProfileCompileSnapshot(snapshot)) {
        return;
      }
      await _saveCurrentProfileWorkflow(
        editorOwner: saveEditorOwner,
        routingPolicyReconcile: review.routingPolicyReconcile,
      );
    }, busyPhase: 'save_profile_changes');
    await _recoverInvalidatedProfileHydration();
  }

  ProfileCompileDraftSnapshot? _currentProfileCompileSnapshot() {
    final editor = _profileEditor;
    if (!editor.canPreview) {
      return null;
    }
    return ProfileCompileDraftSnapshot.fromEditor(
      editor: editor,
      content: contentController.text,
      sourceName: _currentSourceName(),
      smartRouting: _smartRouting,
    );
  }

  bool _isCurrentProfileCompileSnapshot(
    ProfileCompileDraftSnapshot snapshot,
  ) {
    if (!isActive ||
        _smartRouting != snapshot.smartRouting ||
        contentController.text != snapshot.content) {
      return false;
    }
    final editor = _profileEditor;
    final boundProfileId = editor.profileId.isEmpty ? null : editor.profileId;
    final baseContentSha256 =
        editor.baseContentSha256.isEmpty ? null : editor.baseContentSha256;
    return editor.canPreview &&
        editor.contentSha256 == snapshot.contentSha256 &&
        _currentSourceName() == snapshot.sourceName &&
        boundProfileId == snapshot.baseProfileId &&
        baseContentSha256 == snapshot.expectedBaseProfileContentSha256;
  }

  void _applyProfileArtifactPreview(
    ProfileArtifactPreviewView preview,
    ProfileCompileDraftSnapshot snapshot,
  ) {
    _commit(() {
      _workspace = _workspace.applyProfileArtifactPreview(
        preview: preview,
        contentSha256: snapshot.contentSha256,
        sourceName: snapshot.sourceName,
        baseProfileContentSha256: snapshot.expectedBaseProfileContentSha256,
        smartRouting: snapshot.smartRouting,
      );
      _profilePreviewCollapsed = false;
    });
  }

  Future<void> discardProfileChanges() async {
    if (!_profileEditor.hasUnsavedChanges || !_guardProfileMutation()) {
      return;
    }
    _beginProfileAction();
    final activeProfile = _workspace.profile;
    if (activeProfile == null) {
      _commit(() {
        _applyingEditorContent = true;
        try {
          contentController.clear();
          _setProfileEditorWorkspace(_workspace.clearProfile());
          _settleProfileHydrationFromWorkspace();
        } finally {
          _applyingEditorContent = false;
        }
      });
      await _recoverInvalidatedProfileHydration();
      return;
    }

    final discardOwner = ProfileDiscardOwner.capture(
      workspace: _workspace,
      editorContent: contentController.text,
      profileActionGeneration: _profileActionGeneration,
    );
    await runOperation(() async {
      await _profileContentAction.discardBoundProfileChanges(
        owner: discardOwner,
        isActive: () => isActive,
        currentWorkspace: () => _workspace,
        currentEditorContent: () => contentController.text,
        currentProfileActionGeneration: () => _profileActionGeneration,
        hydrateSavedProfile: _profileWorkflow.activateProfileSummary,
        applyUpdate: (update) =>
            _commit(() => _applyProfileActionState(update)),
      );
    }, busyPhase: 'discard_profile_draft');
    await _recoverInvalidatedProfileHydration();
  }

  Future<void> restoreAppState() {
    final maintenanceCommit = _profileMaintenanceNeedsHydration;
    return maintenanceCommit == null
        ? _restoreAppState()
        : synchronizeProfileMaintenanceCommit(maintenanceCommit);
  }

  Future<void> _restoreAppState() async {
    final operationOwner = _operation;
    final recoveryErrorOwner = _profileHydrationErrorOwner;
    final editorOwner = ProfileHydrationEditorOwner.capture(
      workspace: _workspace,
      editor: _profileEditor,
      editorContent: contentController.text,
      profileActionGeneration: _profileActionGeneration,
    );
    await _profileRestoreAction.restore(
      isActive: () => isActive,
      applyStartup: (update) => _commit(() {
        _smartRouting = update.smartRouting;
        _quickSettingsHintAcknowledged = update.quickSettingsHintAcknowledged;
        if (!_savingStartupChecks &&
            update.preferencesGeneration > _startupChecksGeneration) {
          _acceptStartupChecks(
              !update.startupSelfTestDisabled, update.preferencesGeneration);
        }
        _setProfileEditorWorkspace(update.workspace);
        _restoreProfileIntroduction(update.profileIntroductionSha256);
      }),
      applyResolved: (update) => _commit(() {
        final reconciled = editorOwner.reconcile(
          update: update,
          currentEditorContent: contentController.text,
          currentProfileActionGeneration: _profileActionGeneration,
        );
        _applyProfileActionState(
          reconciled,
          settleHydration: false,
        );
      }),
      onFailure: (error, _) => _showProfileHydrationErrorIfOwned(
        error,
        operationOwner: operationOwner,
      ),
      onHydrationStateChanged: (state) =>
          _commit(() => _profileHydration = state),
      isHydrationCurrent: _isProfileHydrationCurrent,
    );
    // A successful read retry retires only the error this restore published.
    // A newer operation or another failed attempt owns its own feedback.
    if (isActive &&
        recoveryErrorOwner != null &&
        identical(_operation.error, recoveryErrorOwner) &&
        (_profileHydration.status == ProfileHydrationStatus.ready ||
            _profileHydration.status ==
                ProfileHydrationStatus.noActiveProfile)) {
      _commit(() {
        _operation = _operation.clearMessages();
        _profileHydrationErrorOwner = null;
      });
    }
  }

  Future<void> retryActiveProfileHydration() async {
    final ticket = _profileRestoreAction.retryTicket;
    if (ticket == null || !_profileHydration.canRetry) {
      return;
    }
    final editorOwner = ProfileHydrationEditorOwner.capture(
      workspace: _workspace,
      editor: _profileEditor,
      editorContent: contentController.text,
      profileActionGeneration: _profileActionGeneration,
    );
    await runOperation(() async {
      final operationOwner = _operation;
      await _profileRestoreAction.retryActiveProfile(
        ticket: ticket,
        isActive: () => isActive,
        applyResolved: (update) => _commit(() {
          final reconciled = editorOwner.reconcile(
            update: update,
            currentEditorContent: contentController.text,
            currentProfileActionGeneration: _profileActionGeneration,
          );
          _applyProfileActionState(
            reconciled,
            settleHydration: false,
          );
        }),
        onFailure: (error, _) => _showProfileHydrationErrorIfOwned(
          error,
          operationOwner: operationOwner,
        ),
        onHydrationStateChanged: (state) =>
            _commit(() => _profileHydration = state),
        isHydrationCurrent: _isProfileHydrationCurrent,
      );
    }, busyPhase: 'retry_active_profile_hydration');
  }

  Future<void> retryProfileHydration() {
    if (_profileHydration.canRetry) {
      return retryActiveProfileHydration();
    }
    return restoreAppState();
  }

  bool _isProfileHydrationCurrent(ProfileHydrationRetryTicket ticket) {
    if (_profileHydration.ticket != ticket) {
      return false;
    }
    return profileHydrationTargetMatchesWorkspace(
      target: ticket.target,
      workspace: _workspace,
    );
  }

  Future<void> selectProfile(ProfileSummaryView summary) async {
    if (!_guardProfileMutation()) {
      return;
    }
    await runOperation(() => _activateSelectedProfile(summary));
    await _recoverInvalidatedProfileHydration();
  }

  Future<void> _activateSelectedProfile(ProfileSummaryView summary,
      {bool Function()? ownsSelection}) async {
    _beginProfileAction();
    final selectionOwner = ProfileSelectionUiOwner.capture(
      target: summary,
      editor: _profileEditor,
      editorContent: contentController.text,
      profileActionGeneration: _profileActionGeneration,
    );
    await _profileSummaryAction.select(
      summary,
      isActive: () => isActive && (ownsSelection?.call() ?? true),
      applyUpdate: (update) {
        final reconciled = selectionOwner.reconcile(
          update: update,
          currentEditorContent: contentController.text,
          currentProfileActionGeneration: _profileActionGeneration,
        );
        _commit(() => _applyProfileActionState(reconciled));
      },
    );
  }

  Future<void> switchConnectedProfile(
    ProfileSummaryView target, {
    required Future<bool> Function() confirm,
  }) async {
    final source = _tunnelStatus.lifecycle;
    final selected = _workspace.profile;
    final smartRouting = _smartRouting;
    final catalogVersion = _workspace.catalogStateVersion;
    if (!isActive ||
        _recoveringStartup ||
        _lifecycleState != 'resumed' ||
        _profileSwitchInProgress ||
        _operation.busy ||
        _profileEditor.hasUnsavedChanges ||
        !_statusRefresh.hasAuthority ||
        _operation.tunnelReadWarning != null ||
        _tunnelStatus.preparingStart != null ||
        _tunnelStopInProgress ||
        source.state != TunnelLifecycleStateView.running ||
        source.sessionCursor == null ||
        source.hostStateVersion == null ||
        selected == null ||
        selected.id != source.profileId ||
        target.active ||
        selected.id == target.id ||
        catalogVersion == null) {
      return;
    }
    final switchEpoch = ++_profileSwitchEpoch;
    final sourceProfileGeneration = _profileActionGeneration;
    _profileSwitchStoppedByUser = false;
    _interruptedSwitchStop = null;
    _profileSwitchInProgress = true;

    bool ownsSwitch() =>
        isActive &&
        _lifecycleState == 'resumed' &&
        _profileSwitchEpoch == switchEpoch &&
        !_profileEditor.hasUnsavedChanges;
    bool ownsSource() =>
        ownsSwitch() &&
        _smartRouting == smartRouting &&
        _profileActionGeneration == sourceProfileGeneration &&
        _workspace.profile?.id == selected.id &&
        _workspace.profile?.contentSha256 == selected.contentSha256 &&
        _tunnelStatus.lifecycle.state == TunnelLifecycleStateView.running &&
        _tunnelStatus.lifecycle.sessionCursor == source.sessionCursor &&
        _tunnelStatus.lifecycle.hostStateVersion == source.hostStateVersion;

    var stopRequested = false;
    TunnelStatusView? confirmedStop;
    try {
      await runOperation(() async {
        try {
          final content = await _bridge.getProfileContent(target.id,
              expectedContentSha256: target.contentSha256);
          if (!ownsSource()) return;
          final targetBefore =
              await _bridge.runtimeConfig(target.id, preview: true);
          if (!ownsSource()) return;
          final targetRouting = targetBefore.routingPolicy;
          final targetSmartRouting = targetRouting?.dynamicRulesEnabled;
          if (targetSmartRouting == null ||
              targetRouting?.authoritative != true ||
              targetRouting?.compatibility !=
                  RoutingPolicyCompatibilityView.applicable) {
            _commit(() => _operation = _operation.showError(
                const UiMessage(UiMessageKind.profileSwitchTargetUnavailable)));
            return;
          }
          final preview = await _bridge.previewProfileArtifact(
            content.content,
            sourceName: target.sourceName,
            minimumStateVersion: content.stateVersion,
            smartRouting: targetSmartRouting,
            baseProfileId: target.id,
            expectedBaseProfileContentSha256: target.contentSha256,
          );
          final impact = preview.routingPolicyImpact;
          if (!ownsSource()) return;
          // The compiler used the saved profile's policy. The impact's new
          // policy describes a hypothetical Save, which switching never does.
          if (!content.stateVersion.covers(catalogVersion) ||
              preview.baseProfileId != target.id ||
              preview.contentDescriptor.contentSha256 != target.contentSha256 ||
              !preview.sourceStateVersion.covers(content.stateVersion) ||
              impact == null ||
              impact.oldProfileContentSha256 != target.contentSha256 ||
              impact.newProfileContentSha256 != target.contentSha256 ||
              impact.oldPolicySha256 != targetRouting!.policySha256) {
            _commit(() => _operation = _operation.showError(
                const UiMessage(UiMessageKind.profileSwitchTargetUnavailable)));
            return;
          }
          final policyHash = impact.oldPolicySha256;
          if (!await confirm() || !ownsSource()) return;
          final targetOwner =
              await _bridge.runtimeConfig(target.id, preview: true);
          if (!ownsSource()) return;
          if (targetOwner.configurationRevision !=
                  targetBefore.configurationRevision ||
              targetOwner.routingPolicy?.policySha256 != policyHash ||
              targetOwner.routingPolicy?.resolvedProfileContentSha256 !=
                  target.contentSha256) {
            _commit(() => _operation = _operation.showError(
                const UiMessage(UiMessageKind.profileSwitchTargetUnavailable)));
            return;
          }
          stopRequested = true;
          _commit(() => _tunnelStopInProgress = true);
          late final TunnelStatusView stopped;
          try {
            stopped = await _bridge.stopTunnelForProfileSwitch(
                source: source, canSubmit: ownsSource);
            confirmedStop = stopped;
          } finally {
            _commit(() => _tunnelStopInProgress = false);
          }
          if (!ownsSwitch()) return;
          final fresh = await _bridge.tunnelStatus();
          if (!ownsSwitch()) return;
          if (fresh.lifecycle.state != TunnelLifecycleStateView.stopped ||
              fresh.lifecycle.hostStateVersion !=
                  stopped.lifecycle.hostStateVersion ||
              fresh.lifecycle.sessionCursor !=
                  stopped.lifecycle.sessionCursor ||
              fresh.preparingStart != null) {
            _publishProfileSwitchStatus(fresh);
            throw StateError('profile switch lost its stopped tunnel');
          }
          _publishProfileSwitchStatus(fresh);

          await _activateSelectedProfile(target, ownsSelection: ownsSwitch);
          if (!ownsSwitch()) return;
          final targetGeneration = _profileActionGeneration;
          bool ownsTarget() =>
              ownsSwitch() &&
              _profileActionGeneration == targetGeneration &&
              _smartRouting == targetSmartRouting &&
              _workspace.profile?.id == target.id &&
              _workspace.profile?.contentSha256 == target.contentSha256 &&
              _workspace.runtimeConfig?.configurationRevision ==
                  targetOwner.configurationRevision &&
              _capturedStartRoutingPolicySha256(target.id) == policyHash;
          if (!ownsTarget()) {
            throw StateError('profile switch target changed');
          }
          final accepted = await _bridge.startTunnelAfterProfileSwitch(
            profileId: target.id,
            smartRouting: targetSmartRouting,
            expectedRoutingPolicySha256: policyHash,
            expectedSwitchStop: stopped.lifecycle,
            canSubmitSwitch: ownsTarget,
          );
          if (!ownsTarget()) return;
          await _settleProfileSwitch(accepted, target.id, ownsTarget);
        } catch (error) {
          if (isActive && _profileSwitchEpoch == switchEpoch) {
            final message = UiMessage.bridgeError(error);
            _commit(() => _operation = _operation.showError(
                message.kind == UiMessageKind.frameworkAlwaysOnStop
                    ? message
                    : UiMessage(stopRequested
                        ? UiMessageKind.profileSwitchInterrupted
                        : UiMessageKind.profileSwitchTargetUnavailable)));
          }
          if (stopRequested && isActive) {
            await syncTunnelStatus(ensureFreshAfterActive: true);
          }
        }
      }, busyPhase: 'switch_connected_profile');
    } finally {
      _profileSwitchInProgress = false;
      // Leaving the foreground invalidates permission to continue the switch.
      // Its Stop may have completed while away. Only a new Host read matching
      // that exact Stop can explain the interruption to the user.
      if (isActive &&
          _profileSwitchEpoch != switchEpoch &&
          !_profileSwitchStoppedByUser &&
          confirmedStop?.lifecycle.state == TunnelLifecycleStateView.stopped) {
        _interruptedSwitchStop = confirmedStop;
        if (_lifecycleState == 'resumed') {
          await syncTunnelStatus(ensureFreshAfterActive: true);
        }
      }
      await _recoverInvalidatedProfileHydration();
    }
  }

  void _publishProfileSwitchStatus(TunnelStatusView status) {
    final update = tunnelStatusRefreshUpdate(status);
    _commit(() => _applyTunnelActionState(update));
    _applyTunnelActionEffect(update);
  }

  Future<void> _settleProfileSwitch(TunnelStatusView accepted, String targetId,
      bool Function() ownsSwitch) async {
    final expected = accepted.lifecycle.sessionCursor;
    _publishProfileSwitchStatus(accepted);
    for (var attempt = 0; attempt < 40 && ownsSwitch(); ++attempt) {
      if (attempt > 0) {
        await Future<void>.delayed(const Duration(milliseconds: 300));
      }
      if (!ownsSwitch()) return;
      final current = await _bridge.tunnelStatus();
      if (!ownsSwitch()) return;
      _publishProfileSwitchStatus(current);
      final lifecycle = current.lifecycle;
      final cursor = lifecycle.sessionCursor;
      if (expected == null ||
          cursor == null ||
          lifecycle.profileId != targetId ||
          cursor.opaqueId != expected.opaqueId ||
          cursor.generation != expected.generation ||
          cursor.revision < expected.revision) {
        break;
      }
      if (lifecycle.state == TunnelLifecycleStateView.running) {
        _commit(() => _operation = _operation
            .showNotice(const UiMessage(UiMessageKind.profileSwitchConnected)));
        _scheduleNoticeDismiss();
        return;
      }
      if (!isPendingTunnelState(lifecycle.state)) break;
    }
    if (ownsSwitch()) {
      throw StateError('profile switch did not observe the target connection');
    }
  }

  Future<void> renameProfile(
    ProfileSummaryView summary, {
    required Future<String?> Function() requestName,
  }) async {
    if (!_guardProfileMutation()) {
      return;
    }
    if (!await _refreshProfileCatalogForReview() || !_guardProfileMutation()) {
      return;
    }
    final reviewed = await _profileSummaryInteraction.reviewRename(
      current: () => _workspace,
      summary: summary,
      requestName: requestName,
      isActive: () => isActive,
    );
    if (!isActive || reviewed == null || !_guardProfileMutation()) {
      return;
    }
    _beginProfileAction();
    final mutationOwner = ProfileSummaryMutationUiOwner.rename(
      workspace: _workspace,
      targetOwner: reviewed.owner,
      sourceName: reviewed.sourceName,
      editor: _profileEditor,
      editorContent: contentController.text,
      profileActionGeneration: _profileActionGeneration,
    );
    await runOperation(() async {
      await _profileSummaryAction.rename(
        owner: reviewed.owner,
        sourceName: reviewed.sourceName,
        isActive: () => isActive,
        applyUpdate: (update) {
          final reconciled = mutationOwner.reconcileRename(
            update: update,
            currentEditor: _profileEditor,
            currentEditorContent: contentController.text,
            currentProfileActionGeneration: _profileActionGeneration,
          );
          _commit(() => _applyProfileActionState(reconciled));
        },
      );
    });
    await _recoverInvalidatedProfileHydration();
  }

  Future<void> deleteProfile(
    ProfileSummaryView summary, {
    required Future<bool> Function() confirmDelete,
  }) async {
    if (!_guardProfileMutation()) {
      return;
    }
    if (!await _refreshProfileCatalogForReview() || !_guardProfileMutation()) {
      return;
    }
    final reviewed = await _profileSummaryInteraction.reviewDelete(
      current: () => _workspace,
      summary: summary,
      confirmDelete: confirmDelete,
      isActive: () => isActive,
    );
    if (reviewed == null || !isActive || !_guardProfileMutation()) {
      return;
    }
    _beginProfileAction();
    final mutationOwner = ProfileSummaryMutationUiOwner.delete(
      workspace: _workspace,
      targetOwner: reviewed.owner,
      editor: _profileEditor,
      editorContent: contentController.text,
      profileActionGeneration: _profileActionGeneration,
    );
    await runOperation(() async {
      await _profileSummaryAction.delete(
        reviewed.owner,
        isActive: () => isActive,
        applyUpdate: (update) {
          final reconciled = mutationOwner.reconcileDelete(
            update: update,
            currentEditor: _profileEditor,
            currentEditorContent: contentController.text,
            currentProfileActionGeneration: _profileActionGeneration,
          );
          _commit(() => _applyProfileActionState(reconciled));
        },
      );
    });
    await _recoverInvalidatedProfileHydration();
  }

  Future<bool> _refreshProfileCatalogForReview() async {
    final generation = _profileActionGeneration;
    final catalogVersion = _workspace.catalogStateVersion;
    final runtimeVersion = _workspace.runtimeConfig?.stateVersion;
    final minimumVersion = runtimeVersion != null &&
            (catalogVersion == null || runtimeVersion.covers(catalogVersion))
        ? runtimeVersion
        : catalogVersion;
    var refreshed = false;
    await runOperation(() async {
      // Runtime commits advance the whole Core generation even when no
      // profile summary changed. Obtain a real catalog before review rather
      // than minting an owner from the older displayed list or rebasing it
      // after confirmation.
      final catalog = await _bridge.listProfiles(
        minimumStateVersion: minimumVersion,
      );
      if (!isActive || generation != _profileActionGeneration) return;
      final currentRuntimeVersion = _workspace.runtimeConfig?.stateVersion;
      if ((minimumVersion != null &&
              !catalog.stateVersion.covers(minimumVersion)) ||
          (currentRuntimeVersion != null &&
              !catalog.stateVersion.covers(currentRuntimeVersion))) {
        throw StateError('profile catalog does not cover the runtime state');
      }
      _commit(() => _workspace = _workspace.updateProfiles(catalog));
      refreshed = true;
    }, busyPhase: 'refresh_profile_catalog');
    return refreshed;
  }

  bool get _profileMutationBlocked => profileMutationBlockedByTunnelAuthority(
        state: _tunnelStatus.lifecycle.state,
        session: _tunnelStatus.lifecycle.session,
      );

  bool _guardProfileMutation() {
    if (_profileSwitchInProgress || !_guardTunnelAuthorityMutation()) {
      return false;
    }
    final update = profileMutationGuardUpdate(
      blocked: _profileMutationBlocked,
      current: _operation,
    );
    if (update.allowed) {
      return true;
    }
    _commit(() => _operation = update.operation);
    if (update.dismissNotice) {
      _scheduleNoticeDismiss();
    }
    return false;
  }

  bool ensureProfileText([String? content]) {
    final update = _profileContentAction.requireContent(
      content: content ?? contentController.text,
      currentOperation: _operation,
    );
    if (update.shouldContinue) {
      return true;
    }
    _commit(() => _applyProfileContentActionUpdate(update));
    return false;
  }

  void loadSampleProfile() {
    if (!_guardProfileMutation()) {
      return;
    }
    _beginProfileAction();
    final recoveryOwner = Object();
    _scheduledProfileHydrationRecoveryOwner = recoveryOwner;
    final update = _profileContentAction.loadSample(
      current: _workspace,
      currentOperation: _operation,
      content: sampleConfig,
    );
    _commit(() => _applyProfileContentActionUpdate(update));
    if (update.dismissNotice) {
      _scheduleNoticeDismiss();
    }
    _scheduleInvalidatedProfileHydrationRecovery(recoveryOwner);
  }

  void _setProfileEditorWorkspace(ProfileWorkspaceSnapshot workspace,
      {BoundProfileEditorContent? savedContent}) {
    _workspace = workspace;
    _profileEditorCache = null;
    final profile = workspace.profile;
    if (profile == null ||
        workspace.editorBinding?.profileId != profile.id ||
        profile.contentSha256.isEmpty) {
      _boundEditor = null;
    } else if (savedContent != null) {
      _boundEditor = savedContent.matches(profile) ? savedContent : null;
    } else if (_boundEditor?.matches(profile) != true) {
      _boundEditor = null;
    }
  }

  void _applyProfileActionState(
    ProfileActionStateUpdate update, {
    bool settleHydration = true,
  }) {
    final editorContent = update.editorContent;
    _applyingEditorContent = true;
    try {
      _setProfileEditorWorkspace(update.workspace,
          savedContent: update.boundContent ??
              (editorContent != null && update.workspace.editorBinding != null
                  ? BoundProfileEditorContent(
                      update.workspace.editorBinding!.profileId, editorContent)
                  : null));
      final dynamicRules =
          _workspace.runtimeConfig?.routingPolicy?.dynamicRulesEnabled;
      if (dynamicRules != null) {
        _smartRouting = dynamicRules;
      }
      if (editorContent != null) {
        contentController.text = editorContent;
      }
    } finally {
      _applyingEditorContent = false;
    }
    final nextTabIndex = update.nextTabIndex;
    if (nextTabIndex != null) {
      _tabIndex = nextTabIndex;
    }
    if (settleHydration) {
      _settleProfileHydrationFromWorkspace();
    }
    final profile = _workspace.profile;
    if (profile == null) {
      _builtInPolicyCatalog = null;
      _policyCatalogError = '';
    } else if (_builtInPolicyCatalog?.profileId != profile.id ||
        _builtInPolicyCatalog?.profileContentSha256 != profile.contentSha256) {
      _builtInPolicyCatalog = null;
      unawaited(Future<void>.microtask(refreshBuiltInPolicyCatalog));
    }
  }

  void _beginProfileAction() {
    _profileActionGeneration += 1;
    _profileMaintenanceNeedsHydration = null;
    _scheduledProfileHydrationRecoveryOwner = null;
    _profileRestoreAction.invalidateRetry();
  }

  Future<void> _recoverInvalidatedProfileHydration() {
    final status = _profileHydration.status;
    final restorationPending =
        status == ProfileHydrationStatus.catalogLoading ||
            status == ProfileHydrationStatus.hydrating;
    if (!isActive ||
        !restorationPending ||
        _profileRestoreAction.retryTicket != null) {
      return Future<void>.value();
    }
    return _restoreAppState();
  }

  void _scheduleInvalidatedProfileHydrationRecovery(Object owner) {
    final operationOwner = _operation;
    unawaited(
      _recoverInvalidatedProfileHydrationSafely(
        owner,
        operationOwner: operationOwner,
      ),
    );
  }

  Future<void> _recoverInvalidatedProfileHydrationSafely(
    Object owner, {
    required UiOperationState operationOwner,
  }) async {
    try {
      await _recoverInvalidatedProfileHydration();
    } catch (error, stackTrace) {
      if (!isActive ||
          !identical(_scheduledProfileHydrationRecoveryOwner, owner)) {
        return;
      }
      _commit(() {
        _profileHydration = ProfileHydrationState.failed(
          attempt: _profileHydration.attempt,
          failure: ProfileHydrationFailure(
            phase: ProfileHydrationPhase.unknown,
            cause: error,
            stackTrace: stackTrace,
          ),
        );
        if (identical(_operation, operationOwner)) {
          _operation = _operation.showBridgeError(error);
        }
      });
    } finally {
      if (identical(_scheduledProfileHydrationRecoveryOwner, owner)) {
        _scheduledProfileHydrationRecoveryOwner = null;
      }
    }
  }

  void _showProfileHydrationErrorIfOwned(
    Object error, {
    required UiOperationState operationOwner,
  }) {
    _commit(() {
      if (identical(_operation, operationOwner)) {
        _operation = _operation.showBridgeError(error);
        _profileHydrationErrorOwner = _operation.error;
      }
    });
  }

  void _settleProfileHydrationFromWorkspace() {
    final catalogStateVersion = _workspace.catalogStateVersion;
    if (catalogStateVersion == null) {
      return;
    }
    final profile = _workspace.profile;
    if (profile == null) {
      if (_workspace.catalogActiveProfileId.isEmpty) {
        _profileRestoreAction.invalidateRetry();
        _profileHydration = ProfileHydrationState.noActiveProfile(
          attempt: _profileHydration.attempt + 1,
          catalogStateVersion: catalogStateVersion,
        );
      }
      return;
    }
    if (_workspace.catalogActiveProfileId != profile.id) {
      throw StateError(
        'hydrated profile does not match the workspace catalog identity',
      );
    }
    ProfileSummaryView? activeSummary;
    for (final summary in _workspace.profiles) {
      if (summary.id == profile.id) {
        activeSummary = summary;
        break;
      }
    }
    if (activeSummary == null ||
        activeSummary.contentSha256 != profile.contentSha256 ||
        activeSummary.contentSizeBytes != profile.contentSizeBytes) {
      throw StateError(
        'hydrated profile does not match the workspace catalog record',
      );
    }
    final target = ProfileHydrationTarget.fromSummary(
      summary: activeSummary,
      catalogStateVersion: catalogStateVersion,
    );
    final ticket = ProfileHydrationRetryTicket(
      target: target,
      attempt: _profileHydration.attempt + 1,
    );
    _profileRestoreAction.invalidateRetry();
    _profileHydration = ProfileHydrationState.ready(ticket: ticket);
  }

  void _applyProfileContentActionUpdate(ProfileContentActionUpdate update) {
    final profileAction = update.profileAction;
    if (profileAction != null) {
      _applyProfileActionState(profileAction);
    }
    _operation = update.operation;
    final nextTabIndex = update.nextTabIndex;
    if (nextTabIndex != null) {
      _tabIndex = nextTabIndex;
    }
  }
}
