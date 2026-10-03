import '../bridge/models.dart';
import 'profile_import_state.dart';

typedef ProfileFilePicker = Future<PickedProfileView?> Function();
typedef ProfileImporter = Future<ProfileView> Function(
  ProfileImportDraft draft,
);
typedef ProfileImportProfileListLoader = Future<ProfileListView> Function();

/// Exact profile catalog observed while one import preview was built.
final class ProfileImportCatalogOwner {
  const ProfileImportCatalogOwner._({
    required this.stateVersion,
    required this.activeProfileId,
  });

  final CoreStateVersionView stateVersion;
  final String activeProfileId;

  factory ProfileImportCatalogOwner.capture(ProfileListView catalog) {
    return ProfileImportCatalogOwner._(
      stateVersion: catalog.stateVersion,
      activeProfileId: catalog.activeProfileId,
    );
  }

  bool matches(ProfileListView? catalog) =>
      catalog != null &&
      catalog.stateVersion == stateVersion &&
      catalog.activeProfileId == activeProfileId;
}

class ProfileImportPreviewResult {
  ProfileImportPreviewResult({
    required this.draft,
    required this.profile,
    required this.catalogOwner,
    required Iterable<ProfileSummaryView> exactContentMatches,
  }) : exactContentMatches =
            List<ProfileSummaryView>.unmodifiable(exactContentMatches);

  final ProfileImportDraft draft;
  final ProfileView profile;
  final ProfileImportCatalogOwner catalogOwner;
  final List<ProfileSummaryView> exactContentMatches;

  bool get hasExactContentMatch => exactContentMatches.isNotEmpty;
}

class ProfileImportCoordinator {
  ProfileImportCoordinator({
    required ProfileFilePicker pickProfileFile,
    required ProfileImporter importProfile,
    required ProfileImportProfileListLoader listProfiles,
    required String inlineSourceName,
  })  : _pickProfileFile = pickProfileFile,
        _importProfile = importProfile,
        _listProfiles = listProfiles,
        _inlineSourceName = _requireSourceName(inlineSourceName);

  final ProfileFilePicker _pickProfileFile;
  final ProfileImporter _importProfile;
  final ProfileImportProfileListLoader _listProfiles;
  final String _inlineSourceName;

  ProfileImportDraft inlineDraft({
    required String content,
    required int nextTabIndex,
  }) {
    return inlineProfileImportDraft(
      content: content,
      sourceName: _inlineSourceName,
      nextTabIndex: nextTabIndex,
    );
  }

  Future<ProfileImportDraft?> pickFileDraft({
    required int nextTabIndex,
    ProfileFilePicker? loadFile,
  }) async {
    final picked = await (loadFile ?? _pickProfileFile)();
    if (picked == null) {
      return null;
    }
    return pickedProfileImportDraft(
      picked: picked,
      fallbackSourceName: _inlineSourceName,
      nextTabIndex: nextTabIndex,
    );
  }

  Future<ProfileImportPreviewResult> preview(ProfileImportDraft draft) async {
    final profile = await _importProfile(draft);
    final profileList = await _listProfiles();
    return ProfileImportPreviewResult(
      draft: draft,
      profile: profile,
      catalogOwner: ProfileImportCatalogOwner.capture(profileList),
      exactContentMatches: exactContentProfileMatches(
        importedProfile: profile,
        profileList: profileList,
      ),
    );
  }

  Future<bool> catalogOwnerIsCurrent(
    ProfileImportCatalogOwner owner,
  ) async {
    final current = await _listProfiles();
    return owner.matches(current);
  }

  static String _requireSourceName(String sourceName) {
    final normalized = sourceName.trim();
    if (normalized.isEmpty) {
      throw ArgumentError.value(
        sourceName,
        'inlineSourceName',
        'must not be blank',
      );
    }
    return normalized;
  }
}

List<ProfileSummaryView> exactContentProfileMatches({
  required ProfileView importedProfile,
  required ProfileListView profileList,
}) {
  final contentSha256 = importedProfile.contentSha256;
  if (contentSha256.isEmpty) {
    return const [];
  }
  return [
    for (final summary in profileList.profiles)
      if (summary.contentSha256 == contentSha256 &&
          summary.contentSizeBytes == importedProfile.contentSizeBytes)
        summary,
  ];
}
