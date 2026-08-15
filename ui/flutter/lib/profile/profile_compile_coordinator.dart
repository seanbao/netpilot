import '../bridge/models.dart';
import 'profile_compile_action_coordinator.dart';

typedef ProfileCompileCatalogLoader = Future<ProfileListView> Function();
typedef ProfileDraftArtifactCompiler = Future<ProfileArtifactPreviewView>
    Function(
  String content, {
  required String sourceName,
  required CoreStateVersionView minimumStateVersion,
  required bool smartRouting,
  String? baseProfileId,
  String? expectedBaseProfileContentSha256,
});

class ProfileCompileCoordinator {
  const ProfileCompileCoordinator({
    required ProfileCompileCatalogLoader listProfiles,
    required ProfileDraftArtifactCompiler previewProfileArtifact,
  })  : _listProfiles = listProfiles,
        _previewProfileArtifact = previewProfileArtifact;

  final ProfileCompileCatalogLoader _listProfiles;
  final ProfileDraftArtifactCompiler _previewProfileArtifact;

  Future<ProfileArtifactPreviewView> previewDraft(
    ProfileCompileDraftSnapshot snapshot,
  ) async {
    final catalog = await _listProfiles();
    final baseProfileId = snapshot.baseProfileId;
    if (baseProfileId != null) {
      ProfileSummaryView? baseSummary;
      for (final summary in catalog.profiles) {
        if (summary.id == baseProfileId) {
          baseSummary = summary;
          break;
        }
      }
      if (baseSummary == null ||
          baseSummary.contentSha256 !=
              snapshot.expectedBaseProfileContentSha256) {
        throw StateError(
          'profile artifact preview base snapshot is no longer authoritative',
        );
      }
    }

    final preview = await _previewProfileArtifact(
      snapshot.content,
      sourceName: snapshot.sourceName,
      minimumStateVersion: catalog.stateVersion,
      smartRouting: snapshot.smartRouting,
      baseProfileId: baseProfileId,
      expectedBaseProfileContentSha256:
          snapshot.expectedBaseProfileContentSha256,
    );
    if (preview.contentDescriptor.contentSha256 != snapshot.contentSha256 ||
        preview.contentDescriptor.contentSizeBytes !=
            snapshot.contentSizeBytes ||
        preview.baseProfileId != baseProfileId ||
        !preview.sourceStateVersion.covers(catalog.stateVersion)) {
      throw StateError(
        'profile artifact preview does not cover the requested draft snapshot',
      );
    }
    return preview;
  }
}
