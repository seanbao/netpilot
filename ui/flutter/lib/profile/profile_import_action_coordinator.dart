import 'dart:async';
import 'dart:convert';

import '../app_operation_state.dart';
import '../bridge/models.dart';
import 'profile_action_state.dart';
import 'profile_editor_state.dart';
import 'profile_import_coordinator.dart';
import 'profile_import_state.dart';

typedef ProfileImportOperationRunner = Future<void> Function(
  Future<void> Function() action, {
  required String busyPhase,
});

typedef ProfileImportActionStarter = void Function();
typedef ProfileImportActionSettler = Future<void> Function();
typedef ProfileImportTextRequirement = bool Function(String content);
typedef ProfileImportActiveChecker = bool Function();
typedef ProfileImportPreviewConfirmer = Future<ProfileImportDecision?> Function(
  ProfileImportPreviewResult preview,
);
typedef ProfileImportContentSaver = Future<ProfileView?> Function(
  ProfileImportSaveRequest request,
);
typedef ProfileImportExistingProfileSelector = Future<void> Function(
  ProfileSummaryView summary,
);
typedef ProfileImportLeaseReleaser = Future<void> Function(
  ProfileContentLeaseView lease,
);

Future<void> _unsupportedExistingProfileSelection(
  ProfileSummaryView summary,
) async {
  throw StateError(
    'profile import use-existing decision requires a selection callback',
  );
}

/// Owns the editor state visible when one import action begins.
///
/// The imported profile remains the authoritative active Core record after
/// COMMIT. A later editor action, however, keeps its text as a detached draft
/// instead of letting delayed import hydration overwrite or rebind it.
final class ProfileImportEditorOwner {
  const ProfileImportEditorOwner._({
    required this.editorContentSha256,
    required this.profileActionGeneration,
    required this.inlineDraftContentSha256,
  });

  final String editorContentSha256;
  final int profileActionGeneration;
  final String? inlineDraftContentSha256;

  factory ProfileImportEditorOwner.inline({
    required ProfileEditorSnapshot editor,
    required String editorContent,
    required int profileActionGeneration,
  }) {
    return ProfileImportEditorOwner._capture(
      editor: editor,
      editorContent: editorContent,
      profileActionGeneration: profileActionGeneration,
      inlineDraftContentSha256: profileEditorContentSha256(editorContent),
    );
  }

  factory ProfileImportEditorOwner.picked({
    required ProfileEditorSnapshot editor,
    required String editorContent,
    required int profileActionGeneration,
  }) {
    return ProfileImportEditorOwner._capture(
      editor: editor,
      editorContent: editorContent,
      profileActionGeneration: profileActionGeneration,
      inlineDraftContentSha256: null,
    );
  }

  factory ProfileImportEditorOwner._capture({
    required ProfileEditorSnapshot editor,
    required String editorContent,
    required int profileActionGeneration,
    required String? inlineDraftContentSha256,
  }) {
    final actualContentSha256 = profileEditorContentSha256(editorContent);
    if (profileActionGeneration <= 0 ||
        editor.contentSha256 != actualContentSha256) {
      throw StateError(
        'profile import requires one exact editor UI owner',
      );
    }
    return ProfileImportEditorOwner._(
      editorContentSha256: actualContentSha256,
      profileActionGeneration: profileActionGeneration,
      inlineDraftContentSha256: inlineDraftContentSha256,
    );
  }

  ProfileActionStateUpdate reconcile({
    required ProfileImportSaveRequest request,
    required ProfileView savedProfile,
    required CoreStateVersionView savedStateVersion,
    required ProfileActionStateUpdate update,
    required String currentEditorContent,
    required int currentProfileActionGeneration,
  }) {
    final inlineContent = request.content;
    final contentLease = request.contentLease;
    final requestIsInline = inlineContent != null;
    if (requestIsInline != (inlineDraftContentSha256 != null)) {
      throw StateError('profile import request changed its content source');
    }
    final expectedContentSha256 = requestIsInline
        ? profileEditorContentSha256(inlineContent)
        : contentLease!.descriptor.contentSha256;
    final expectedContentSizeBytes = requestIsInline
        ? utf8.encode(inlineContent).length
        : contentLease!.descriptor.contentSizeBytes;
    if (requestIsInline && expectedContentSha256 != inlineDraftContentSha256) {
      throw StateError('profile import request changed its inline draft');
    }

    final workspace = update.workspace;
    final hydratedEditorContent = update.editorContent;
    final hydratedEditorIsExact = requestIsInline
        ? hydratedEditorContent == null
        : hydratedEditorContent != null &&
            profileEditorContentSha256(hydratedEditorContent) ==
                expectedContentSha256 &&
            utf8.encode(hydratedEditorContent).length ==
                expectedContentSizeBytes;
    final revisionChanged = savedProfile.sourceName != request.sourceName ||
        savedProfile.contentSha256 != expectedContentSha256 ||
        savedProfile.contentSizeBytes != expectedContentSizeBytes;
    if (!identical(workspace.profile, savedProfile) ||
        savedProfile.id.isEmpty ||
        (revisionChanged &&
            !(requestIsInline &&
                update.hasSupersedingRevision(inlineContent))) ||
        workspace.catalogActiveProfileId != savedProfile.id ||
        workspace.editorBinding?.profileId != savedProfile.id ||
        workspace.catalogStateVersion != savedStateVersion ||
        update.nextTabIndex != request.nextTabIndex ||
        !hydratedEditorIsExact) {
      throw StateError(
        'profile import result does not match its exact saved source',
      );
    }

    final ownerIsCurrent = currentProfileActionGeneration ==
            profileActionGeneration &&
        profileEditorContentSha256(currentEditorContent) == editorContentSha256;
    if (ownerIsCurrent) {
      return update;
    }
    return ProfileActionStateUpdate(
      workspace: workspace.detachEditorBinding(),
      nextTabIndex: update.nextTabIndex,
    );
  }

  ProfileActionStateUpdate reconcileExistingProfile({
    required ProfileSummaryView target,
    required ProfileActionStateUpdate update,
    required String currentEditorContent,
    required int currentProfileActionGeneration,
  }) {
    final workspace = update.workspace;
    final profile = workspace.profile;
    if (profile == null ||
        profile.id != target.id ||
        profile.sourceName != target.sourceName ||
        profile.contentSha256 != target.contentSha256 ||
        profile.contentSizeBytes != target.contentSizeBytes ||
        workspace.catalogActiveProfileId != target.id ||
        workspace.editorBinding?.profileId != target.id ||
        update.nextTabIndex != null) {
      throw StateError(
        'profile import existing result does not match its exact target',
      );
    }
    final ownerIsCurrent = currentProfileActionGeneration ==
            profileActionGeneration &&
        profileEditorContentSha256(currentEditorContent) == editorContentSha256;
    if (ownerIsCurrent) {
      return update;
    }
    return ProfileActionStateUpdate(
      workspace: workspace.detachEditorBinding(),
    );
  }
}

/// Owns the operation and tab presentation visible when one import save begins.
///
/// Core's committed profile remains authoritative even if this owner becomes
/// stale. Requested navigation is presentation-only and must not reclaim the
/// UI from a newer operation or tab selection.
final class ProfileImportPresentationOwner {
  const ProfileImportPresentationOwner._({
    required this.operation,
    required this.tabIndex,
  });

  final UiOperationState operation;
  final int tabIndex;

  factory ProfileImportPresentationOwner.capture({
    required UiOperationState operation,
    required int tabIndex,
  }) {
    return ProfileImportPresentationOwner._(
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

class ProfileImportActionCoordinator {
  ProfileImportActionCoordinator({
    required ProfileImportCoordinator profileImport,
    required ProfileImportOperationRunner runOperation,
    required ProfileImportLeaseReleaser releaseContentLease,
  })  : _profileImport = profileImport,
        _runOperation = runOperation,
        _releaseContentLease = releaseContentLease;

  final ProfileImportCoordinator _profileImport;
  final ProfileImportOperationRunner _runOperation;
  final ProfileImportLeaseReleaser _releaseContentLease;
  Future<void>? _activeAction;

  Future<void> importInline({
    required String content,
    int tabIndexAfterImport = 0,
    required ProfileImportActionStarter startAction,
    required ProfileImportActionSettler settleAction,
    required ProfileImportTextRequirement ensureProfileText,
    required ProfileImportActiveChecker isActive,
    required ProfileImportPreviewConfirmer confirmPreview,
    required ProfileImportContentSaver saveProfileContent,
    ProfileImportExistingProfileSelector useExistingProfile =
        _unsupportedExistingProfileSelection,
  }) {
    return _runExclusive(
      () => _runStartedAction(
        startAction: startAction,
        settleAction: settleAction,
        action: () => _importInlineOnce(
          content: content,
          tabIndexAfterImport: tabIndexAfterImport,
          ensureProfileText: ensureProfileText,
          isActive: isActive,
          confirmPreview: confirmPreview,
          saveProfileContent: saveProfileContent,
          useExistingProfile: useExistingProfile,
        ),
      ),
    );
  }

  Future<void> _importInlineOnce({
    required String content,
    required int tabIndexAfterImport,
    required ProfileImportTextRequirement ensureProfileText,
    required ProfileImportActiveChecker isActive,
    required ProfileImportPreviewConfirmer confirmPreview,
    required ProfileImportContentSaver saveProfileContent,
    required ProfileImportExistingProfileSelector useExistingProfile,
  }) async {
    final draft = _profileImport.inlineDraft(
      content: content,
      nextTabIndex: tabIndexAfterImport,
    );
    if (!ensureProfileText(draft.content!)) {
      return;
    }
    await _previewAndSave(
      draft,
      isActive: isActive,
      confirmPreview: confirmPreview,
      saveProfileContent: saveProfileContent,
      useExistingProfile: useExistingProfile,
    );
  }

  Future<void> pickFile({
    required int tabIndexAfterImport,
    ProfileFilePicker? loadFile,
    bool startAfterConfirmation = false,
    required ProfileImportActionStarter startAction,
    required ProfileImportActionSettler settleAction,
    required ProfileImportActiveChecker isActive,
    required ProfileImportPreviewConfirmer confirmPreview,
    required ProfileImportContentSaver saveProfileContent,
    ProfileImportExistingProfileSelector useExistingProfile =
        _unsupportedExistingProfileSelection,
  }) {
    if (startAfterConfirmation) {
      // A shared file can be read while startup is still restoring the editor.
      // Reserve the interaction now and claim the editor only for a decision.
      return _runExclusive(() async {
        var started = false;
        try {
          await _pickFileOnce(
            tabIndexAfterImport: tabIndexAfterImport,
            loadFile: loadFile,
            isActive: isActive,
            confirmPreview: (preview) async {
              final decision = await confirmPreview(preview);
              if (decision == null || !isActive()) return null;
              started = true;
              startAction();
              return decision;
            },
            saveProfileContent: saveProfileContent,
            useExistingProfile: useExistingProfile,
          );
        } finally {
          if (started) await settleAction();
        }
      });
    }
    return _runExclusive(
      () => _runStartedAction(
        startAction: startAction,
        settleAction: settleAction,
        action: () => _pickFileOnce(
          tabIndexAfterImport: tabIndexAfterImport,
          loadFile: loadFile,
          isActive: isActive,
          confirmPreview: confirmPreview,
          saveProfileContent: saveProfileContent,
          useExistingProfile: useExistingProfile,
        ),
      ),
    );
  }

  Future<void> _runStartedAction({
    required ProfileImportActionStarter startAction,
    required ProfileImportActionSettler settleAction,
    required Future<void> Function() action,
  }) async {
    try {
      startAction();
      await action();
    } finally {
      await settleAction();
    }
  }

  Future<void> _pickFileOnce({
    required int tabIndexAfterImport,
    required ProfileFilePicker? loadFile,
    required ProfileImportActiveChecker isActive,
    required ProfileImportPreviewConfirmer confirmPreview,
    required ProfileImportContentSaver saveProfileContent,
    required ProfileImportExistingProfileSelector useExistingProfile,
  }) async {
    ProfileImportDraft? draft;
    await _runOperation(
      () async {
        draft = await _profileImport.pickFileDraft(
          nextTabIndex: tabIndexAfterImport,
          loadFile: loadFile,
        );
      },
      busyPhase: profileFilePickerBusyPhase,
    );
    final selected = draft;
    if (selected == null) {
      return;
    }
    try {
      if (!isActive()) {
        return;
      }
      await _previewAndSave(
        selected,
        isActive: isActive,
        confirmPreview: confirmPreview,
        saveProfileContent: saveProfileContent,
        useExistingProfile: useExistingProfile,
      );
    } finally {
      final lease = selected.contentLease;
      if (lease != null) {
        await _releasePickedLease(lease);
      }
    }
  }

  Future<void> _previewAndSave(
    ProfileImportDraft draft, {
    required ProfileImportActiveChecker isActive,
    required ProfileImportPreviewConfirmer confirmPreview,
    required ProfileImportContentSaver saveProfileContent,
    required ProfileImportExistingProfileSelector useExistingProfile,
  }) async {
    ProfileImportPreviewResult? preview;
    await _runOperation(
      () async {
        preview = await _profileImport.preview(draft);
      },
      busyPhase: profileImportPreviewBusyPhase,
    );
    final parsed = preview;
    if (parsed == null || !isActive()) {
      return;
    }

    final decision = await confirmPreview(parsed);
    if (decision == null || !isActive()) {
      return;
    }
    if (decision is ProfileImportUseExistingDecision) {
      final matches = parsed.exactContentMatches
          .where((summary) => summary.id == decision.profileId)
          .toList(growable: false);
      if (matches.length != 1) {
        throw StateError(
          'profile import existing decision does not name one exact match',
        );
      }
      await _runOperation(
        () async {
          if (!await _profileImport.catalogOwnerIsCurrent(
                parsed.catalogOwner,
              ) ||
              !isActive()) {
            return;
          }
          await useExistingProfile(matches.single);
        },
        busyPhase: profileImportUseExistingBusyPhase,
      );
      return;
    }
    if (decision is! ProfileImportSaveDecision) {
      throw StateError('profile import returned an unsupported decision');
    }
    if (parsed.hasExactContentMatch &&
        profileImportCopyNameConflicts(
          sourceName: decision.sourceName,
          exactContentMatches: parsed.exactContentMatches,
        )) {
      throw StateError(
        'profile import copy name must differ from exact content matches',
      );
    }
    final saveRequest = confirmedProfileImportSaveRequest(
      draft: parsed.draft,
      decision: decision,
    );
    if (saveRequest == null || !isActive()) {
      return;
    }

    await _runOperation(
      () async {
        if (!await _profileImport.catalogOwnerIsCurrent(
              parsed.catalogOwner,
            ) ||
            !isActive()) {
          return;
        }
        await saveProfileContent(saveRequest);
      },
      busyPhase: profileImportSaveBusyPhase,
    );
  }

  Future<void> _runExclusive(Future<void> Function() action) {
    final active = _activeAction;
    if (active != null) {
      return active;
    }

    final completion = Completer<void>();
    final tracked = completion.future;
    // Reserve the owner before invoking any callback. runOperation notifies
    // listeners synchronously, so assigning after action() would leave a
    // reentrant double-submit window before the next Flutter frame.
    _activeAction = tracked;
    unawaited(
      Future<void>.sync(action).then<void>(
        (_) {
          if (identical(_activeAction, tracked)) {
            _activeAction = null;
          }
          completion.complete();
        },
        onError: (Object error, StackTrace stackTrace) {
          if (identical(_activeAction, tracked)) {
            _activeAction = null;
          }
          completion.completeError(error, stackTrace);
        },
      ),
    );
    return tracked;
  }

  Future<void> _releasePickedLease(ProfileContentLeaseView lease) async {
    try {
      await _releaseContentLease(lease);
    } catch (_) {
      // Leases expire automatically. Cleanup must not turn a user cancel or
      // an already-completed save into a visible product-flow failure.
    }
  }
}
