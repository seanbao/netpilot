part of 'home_controller.dart';

extension HomeProfileActions on HomeController {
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
  }) {
    if (!_guardProfileMutation()) {
      return Future<void>.value();
    }
    late ProfileImportEditorOwner importEditorOwner;
    return _profileImportAction.pickFile(
      tabIndexAfterImport: tabIndexAfterImport,
      startAction: () {
        _beginProfileAction();
        importEditorOwner = ProfileImportEditorOwner.picked(
          editor: _profileEditor,
          editorContent: contentController.text,
          profileActionGeneration: _profileActionGeneration,
        );
      },
      settleAction: _recoverInvalidatedProfileHydration,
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

  Future<void> previewProfileArtifact() async {
    if (!_guardProfileMutation()) {
      return;
    }
    if (!ensureProfileText()) {
      return;
    }
    final snapshot = _currentProfileCompileSnapshot();
    if (snapshot == null) {
      return;
    }
    _beginProfileAction();
    await runOperation(() async {
      await _profileCompileAction.preview(
        snapshot: snapshot,
        isCurrent: _isCurrentProfileCompileSnapshot,
        applyPreview: _applyProfileArtifactPreview,
      );
    }, busyPhase: 'preview_profile_artifact');
    await _recoverInvalidatedProfileHydration();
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
          _workspace = _workspace.clearProfile();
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

  Future<void> restoreAppState() => _restoreAppState();

  Future<void> _restoreAppState() {
    final operationOwner = _operation;
    final editorOwner = ProfileHydrationEditorOwner.capture(
      workspace: _workspace,
      editor: _profileEditor,
      editorContent: contentController.text,
      profileActionGeneration: _profileActionGeneration,
    );
    return _profileRestoreAction.restore(
      isActive: () => isActive,
      applyStartup: (update) => _commit(() {
        _smartRouting = update.smartRouting;
        _quickSettingsHintAcknowledged = update.quickSettingsHintAcknowledged;
        _workspace = update.workspace;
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
    _beginProfileAction();
    final selectionOwner = ProfileSelectionUiOwner.capture(
      target: summary,
      editor: _profileEditor,
      editorContent: contentController.text,
      profileActionGeneration: _profileActionGeneration,
    );
    await runOperation(() async {
      await _profileSummaryAction.select(
        summary,
        isActive: () => isActive,
        applyUpdate: (update) {
          final reconciled = selectionOwner.reconcile(
            update: update,
            currentEditorContent: contentController.text,
            currentProfileActionGeneration: _profileActionGeneration,
          );
          _commit(() => _applyProfileActionState(reconciled));
        },
      );
    });
    await _recoverInvalidatedProfileHydration();
  }

  Future<void> renameProfile(
    ProfileSummaryView summary, {
    required Future<String?> Function() requestName,
  }) async {
    if (!_guardProfileMutation()) {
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

  bool get _profileMutationBlocked => profileMutationBlockedByTunnelAuthority(
        state: _tunnelStatus.lifecycle.state,
        session: _tunnelStatus.lifecycle.session,
      );

  bool _guardProfileMutation() {
    if (!_guardTunnelAuthorityMutation()) {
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

  void _applyProfileActionState(
    ProfileActionStateUpdate update, {
    bool settleHydration = true,
  }) {
    final editorContent = update.editorContent;
    _applyingEditorContent = true;
    try {
      _workspace = update.workspace;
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
