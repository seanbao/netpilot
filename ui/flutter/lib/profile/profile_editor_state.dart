import 'dart:convert';

import 'package:crypto/crypto.dart';

import 'profile_workspace_state.dart';

enum ProfileEditorStatus {
  empty,
  newDraft,
  saved,
  modified,
  inconsistent,
}

class ProfileEditorSnapshot {
  const ProfileEditorSnapshot({
    required this.status,
    required this.contentSha256,
    this.profileId = '',
    this.baseContentSha256 = '',
  });

  final ProfileEditorStatus status;
  final String profileId;
  final String baseContentSha256;
  final String contentSha256;

  bool get hasText => status != ProfileEditorStatus.empty;
  bool get isSaved => status == ProfileEditorStatus.saved;
  bool get hasUnsavedChanges =>
      status == ProfileEditorStatus.newDraft ||
      status == ProfileEditorStatus.modified;
  bool get canPreview => hasText && status != ProfileEditorStatus.inconsistent;
  bool get canSaveBoundProfile => status == ProfileEditorStatus.modified;
  bool get canImportAsNew => status == ProfileEditorStatus.newDraft;
}

ProfileEditorSnapshot profileEditorSnapshot({
  required ProfileWorkspaceSnapshot workspace,
  required String content,
}) {
  final contentSha256 = profileEditorContentSha256(content);
  final binding = workspace.editorBinding;
  if (binding == null) {
    return ProfileEditorSnapshot(
      status: content.trim().isEmpty
          ? ProfileEditorStatus.empty
          : ProfileEditorStatus.newDraft,
      contentSha256: contentSha256,
    );
  }

  final profile = workspace.profile;
  if (profile == null ||
      profile.id != binding.profileId ||
      profile.contentSha256.isEmpty) {
    return ProfileEditorSnapshot(
      status: ProfileEditorStatus.inconsistent,
      profileId: binding.profileId,
      baseContentSha256: profile?.contentSha256 ?? '',
      contentSha256: contentSha256,
    );
  }
  return ProfileEditorSnapshot(
    status: contentSha256 == profile.contentSha256
        ? ProfileEditorStatus.saved
        : ProfileEditorStatus.modified,
    profileId: profile.id,
    baseContentSha256: profile.contentSha256,
    contentSha256: contentSha256,
  );
}

String profileEditorContentSha256(String content) =>
    'sha256:${sha256.convert(utf8.encode(content))}';
