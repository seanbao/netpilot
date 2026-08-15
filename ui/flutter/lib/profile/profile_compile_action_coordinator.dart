import 'dart:convert';

import '../bridge/models.dart';
import 'profile_editor_state.dart';

class ProfileCompileDraftSnapshot {
  ProfileCompileDraftSnapshot({
    required this.content,
    required this.sourceName,
    required this.contentSha256,
    required this.smartRouting,
    this.baseProfileId,
    this.expectedBaseProfileContentSha256,
  }) : contentSizeBytes = utf8.encode(content).length {
    if (content.trim().isEmpty ||
        sourceName.trim().isEmpty ||
        sourceName != sourceName.trim() ||
        contentSha256 != profileEditorContentSha256(content) ||
        (baseProfileId == null) != (expectedBaseProfileContentSha256 == null)) {
      throw ArgumentError('profile compile draft snapshot is inconsistent');
    }
  }

  factory ProfileCompileDraftSnapshot.fromEditor({
    required ProfileEditorSnapshot editor,
    required String content,
    required String sourceName,
    required bool smartRouting,
  }) {
    if (!editor.canPreview ||
        editor.contentSha256 != profileEditorContentSha256(content)) {
      throw StateError('profile editor cannot produce an exact preview');
    }
    final bound = editor.profileId.isNotEmpty;
    return ProfileCompileDraftSnapshot(
      content: content,
      sourceName: sourceName,
      contentSha256: editor.contentSha256,
      smartRouting: smartRouting,
      baseProfileId: bound ? editor.profileId : null,
      expectedBaseProfileContentSha256: bound ? editor.baseContentSha256 : null,
    );
  }

  final String content;
  final String sourceName;
  final String contentSha256;
  final int contentSizeBytes;
  final bool smartRouting;
  final String? baseProfileId;
  final String? expectedBaseProfileContentSha256;
}

typedef ProfileDraftArtifactPreviewer = Future<ProfileArtifactPreviewView>
    Function(ProfileCompileDraftSnapshot snapshot);
typedef ProfileCompileSnapshotCurrentChecker = bool Function(
  ProfileCompileDraftSnapshot snapshot,
);
typedef ProfileCompilePreviewApplier = void Function(
  ProfileArtifactPreviewView preview,
  ProfileCompileDraftSnapshot snapshot,
);

final class _ProfileCompileActionOwner {
  const _ProfileCompileActionOwner(this.snapshot);

  final ProfileCompileDraftSnapshot snapshot;
}

class ProfileCompileActionCoordinator {
  ProfileCompileActionCoordinator({
    required ProfileDraftArtifactPreviewer previewDraft,
  }) : _previewDraft = previewDraft;

  final ProfileDraftArtifactPreviewer _previewDraft;
  _ProfileCompileActionOwner? _activePreview;

  Future<ProfileArtifactPreviewView?> preview({
    required ProfileCompileDraftSnapshot snapshot,
    required ProfileCompileSnapshotCurrentChecker isCurrent,
    required ProfileCompilePreviewApplier applyPreview,
  }) async {
    final owner = _ProfileCompileActionOwner(snapshot);
    _activePreview = owner;
    try {
      if (!_ownsPreview(owner, isCurrent)) {
        return null;
      }

      late final ProfileArtifactPreviewView preview;
      try {
        preview = await _previewDraft(snapshot);
      } catch (error, stackTrace) {
        if (!_ownsPreview(owner, isCurrent)) {
          return null;
        }
        Error.throwWithStackTrace(error, stackTrace);
      }

      if (!_ownsPreview(owner, isCurrent)) {
        return null;
      }
      applyPreview(preview, snapshot);
      return preview;
    } finally {
      if (identical(_activePreview, owner)) {
        _activePreview = null;
      }
    }
  }

  bool _ownsPreview(
    _ProfileCompileActionOwner owner,
    ProfileCompileSnapshotCurrentChecker isCurrent,
  ) =>
      identical(_activePreview, owner) && isCurrent(owner.snapshot);
}
