import '../app_operation_state.dart';
import '../bridge/models.dart';

const configTabIndex = 3;
const profileFilePickerBusyPhase = 'profile_file_picker';
const profileImportPreviewBusyPhase = 'profile_import_preview';
const profileImportSaveBusyPhase = 'profile_import_save';
const profileImportUseExistingBusyPhase = 'profile_import_use_existing';

sealed class ProfileImportDecision {
  const ProfileImportDecision();
}

final class ProfileImportSaveDecision extends ProfileImportDecision {
  factory ProfileImportSaveDecision(String sourceName) {
    final normalized = sourceName.trim();
    if (normalized.isEmpty) {
      throw ArgumentError.value(
        sourceName,
        'sourceName',
        'must not be blank',
      );
    }
    return ProfileImportSaveDecision._(normalized);
  }

  const ProfileImportSaveDecision._(this.sourceName);

  final String sourceName;
}

final class ProfileImportUseExistingDecision extends ProfileImportDecision {
  factory ProfileImportUseExistingDecision(String profileId) {
    final normalized = profileId.trim();
    if (normalized.isEmpty) {
      throw ArgumentError.value(
        profileId,
        'profileId',
        'must not be blank',
      );
    }
    return ProfileImportUseExistingDecision._(normalized);
  }

  const ProfileImportUseExistingDecision._(this.profileId);

  final String profileId;
}

class ProfileImportDraft {
  factory ProfileImportDraft({
    String? content,
    ProfileContentLeaseView? contentLease,
    required String sourceName,
    required int nextTabIndex,
  }) {
    _requireExactlyOneProfileContentSource(
      content: content,
      contentLease: contentLease,
      owner: 'ProfileImportDraft',
    );
    return ProfileImportDraft._(
      content: content,
      contentLease: contentLease,
      sourceName: sourceName,
      nextTabIndex: nextTabIndex,
    );
  }

  const ProfileImportDraft._({
    required this.content,
    required this.contentLease,
    required this.sourceName,
    required this.nextTabIndex,
  });

  final String? content;
  final ProfileContentLeaseView? contentLease;
  final String sourceName;
  final int nextTabIndex;
}

class ProfileTextRequirementUpdate {
  const ProfileTextRequirementUpdate({
    required this.hasText,
    required this.operation,
    this.nextTabIndex,
  });

  final bool hasText;
  final UiOperationState operation;
  final int? nextTabIndex;
}

class ProfileImportSaveRequest {
  factory ProfileImportSaveRequest({
    String? content,
    ProfileContentLeaseView? contentLease,
    required String sourceName,
    required int nextTabIndex,
  }) {
    _requireExactlyOneProfileContentSource(
      content: content,
      contentLease: contentLease,
      owner: 'ProfileImportSaveRequest',
    );
    return ProfileImportSaveRequest._(
      content: content,
      contentLease: contentLease,
      sourceName: sourceName,
      nextTabIndex: nextTabIndex,
    );
  }

  const ProfileImportSaveRequest._({
    required this.content,
    required this.contentLease,
    required this.sourceName,
    required this.nextTabIndex,
  });

  final String? content;
  final ProfileContentLeaseView? contentLease;
  final String sourceName;
  final int nextTabIndex;
}

ProfileImportDraft inlineProfileImportDraft({
  required String content,
  required String sourceName,
  required int nextTabIndex,
}) {
  return ProfileImportDraft(
    content: content,
    sourceName: _normalizedProfileSourceName(
      sourceName,
      fallbackSourceName: sourceName,
    ),
    nextTabIndex: nextTabIndex,
  );
}

ProfileImportDraft pickedProfileImportDraft({
  required PickedProfileView picked,
  required String fallbackSourceName,
  required int nextTabIndex,
}) {
  return ProfileImportDraft(
    contentLease: picked.contentLease,
    sourceName: _normalizedProfileSourceName(
      picked.sourceName,
      fallbackSourceName: fallbackSourceName,
    ),
    nextTabIndex: nextTabIndex,
  );
}

ProfileImportSaveRequest? confirmedProfileImportSaveRequest({
  required ProfileImportDraft draft,
  required ProfileImportDecision? decision,
}) {
  if (decision is! ProfileImportSaveDecision) {
    return null;
  }
  return ProfileImportSaveRequest(
    content: draft.content,
    contentLease: draft.contentLease,
    sourceName: decision.sourceName,
    nextTabIndex: draft.nextTabIndex,
  );
}

bool profileImportCopyNameConflicts({
  required String sourceName,
  required Iterable<ProfileSummaryView> exactContentMatches,
}) {
  final normalized = sourceName.trim().toLowerCase();
  return exactContentMatches.any(
    (summary) => summary.sourceName.trim().toLowerCase() == normalized,
  );
}

void _requireExactlyOneProfileContentSource({
  required String? content,
  required ProfileContentLeaseView? contentLease,
  required String owner,
}) {
  if ((content == null) == (contentLease == null)) {
    throw ArgumentError(
      '$owner requires exactly one of content or contentLease',
    );
  }
}

String currentProfileSourceName(
  ProfileView? profile, {
  required String fallbackSourceName,
}) {
  return _normalizedProfileSourceName(
    profile?.sourceName ?? '',
    fallbackSourceName: fallbackSourceName,
  );
}

String _normalizedProfileSourceName(
  String sourceName, {
  required String fallbackSourceName,
}) {
  final normalized = sourceName.trim();
  if (normalized.isNotEmpty) {
    return normalized;
  }
  final fallback = fallbackSourceName.trim();
  if (fallback.isEmpty) {
    throw ArgumentError.value(
      fallbackSourceName,
      'fallbackSourceName',
      'must not be blank',
    );
  }
  return fallback;
}

ProfileTextRequirementUpdate profileTextRequirementUpdate({
  required String content,
  required UiOperationState current,
  int nextTabIndex = configTabIndex,
}) {
  if (content.trim().isNotEmpty) {
    return ProfileTextRequirementUpdate(
      hasText: true,
      operation: current,
    );
  }
  return ProfileTextRequirementUpdate(
    hasText: false,
    operation: current.showError(
      const UiMessage(UiMessageKind.profileTextRequired),
    ),
    nextTabIndex: nextTabIndex,
  );
}
