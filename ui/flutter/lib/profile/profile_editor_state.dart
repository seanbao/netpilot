import 'dart:convert';

import 'package:crypto/crypto.dart';

import '../bridge/models.dart';
import 'profile_workspace_state.dart';

/// Hash once when binding text. Status checks can then compare strings while typing.
final class BoundProfileEditorContent {
  BoundProfileEditorContent(this.profileId, this.content)
      : sha256 = profileEditorContentSha256(content);

  final String profileId;
  final String content;
  final String sha256;

  bool matches(ProfileView? profile) =>
      profileId == profile?.id && sha256 == profile?.contentSha256;
}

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
    required String contentSha256,
    this.profileId = '',
    this.baseContentSha256 = '',
  })  : _knownContentSha256 = contentSha256,
        _readContentSha256 = null;

  ProfileEditorSnapshot._deferred(
    this.status,
    String Function() readContentSha256, {
    this.profileId = '',
    this.baseContentSha256 = '',
  })  : _readContentSha256 = readContentSha256,
        _knownContentSha256 = null;

  final ProfileEditorStatus status;
  final String profileId;
  final String baseContentSha256;
  final String? _knownContentSha256;
  final String Function()? _readContentSha256;

  String get contentSha256 => _knownContentSha256 ?? _readContentSha256!();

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
  BoundProfileEditorContent? boundContent,
  String Function(String) hashContent = profileEditorContentSha256,
}) {
  late final contentSha256 = hashContent(content);
  final binding = workspace.editorBinding;
  if (binding == null) {
    return ProfileEditorSnapshot._deferred(
      content.trim().isEmpty
          ? ProfileEditorStatus.empty
          : ProfileEditorStatus.newDraft,
      () => contentSha256,
    );
  }

  final profile = workspace.profile;
  if (profile == null ||
      profile.id != binding.profileId ||
      profile.contentSha256.isEmpty) {
    return ProfileEditorSnapshot._deferred(
      ProfileEditorStatus.inconsistent,
      () => contentSha256,
      profileId: binding.profileId,
      baseContentSha256: profile?.contentSha256 ?? '',
    );
  }
  if (boundContent != null && boundContent.matches(profile)) {
    if (content != boundContent.content) {
      return ProfileEditorSnapshot._deferred(
        ProfileEditorStatus.modified,
        () => contentSha256,
        profileId: profile.id,
        baseContentSha256: profile.contentSha256,
      );
    }
    return ProfileEditorSnapshot(
      status: ProfileEditorStatus.saved,
      contentSha256: profile.contentSha256,
      profileId: profile.id,
      baseContentSha256: profile.contentSha256,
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
