import '../bridge/models.dart';
import 'profile_workspace_state.dart';

typedef ProfileSummaryWorkspaceProvider = ProfileWorkspaceSnapshot Function();
typedef ProfileSummaryInteractionActiveChecker = bool Function();
typedef ProfileSummaryNameRequester = Future<String?> Function();
typedef ProfileSummaryDeleteConfirmer = Future<bool> Function();

/// Exact profile catalog entry authorized by one asynchronous user review.
ProfileCatalogMutationOwnerView? captureProfileCatalogMutationOwner({
  required ProfileWorkspaceSnapshot workspace,
  required ProfileSummaryView summary,
}) {
  final catalog = workspace.catalog;
  if (catalog == null || catalog.activeProfileId.isEmpty) {
    return null;
  }
  final current = _singleSummary(catalog, summary.id);
  if (current == null || current != summary) {
    return null;
  }
  return ProfileCatalogMutationOwnerView(
    catalogStateVersion: catalog.stateVersion,
    catalogActiveProfileId: catalog.activeProfileId,
    summary: current,
  );
}

bool profileCatalogMutationOwnerMatches(
  ProfileCatalogMutationOwnerView owner,
  ProfileWorkspaceSnapshot workspace,
) {
  final catalog = workspace.catalog;
  if (catalog == null ||
      catalog.stateVersion != owner.catalogStateVersion ||
      catalog.activeProfileId != owner.catalogActiveProfileId) {
    return false;
  }
  return _singleSummary(catalog, owner.summary.id) == owner.summary;
}

ProfileSummaryView? _singleSummary(
  ProfileListView catalog,
  String profileId,
) {
  ProfileSummaryView? match;
  for (final candidate in catalog.profiles) {
    if (candidate.id != profileId) {
      continue;
    }
    if (match != null) {
      return null;
    }
    match = candidate;
  }
  return match;
}

final class ReviewedProfileRename {
  const ReviewedProfileRename({
    required this.owner,
    required this.sourceName,
  });

  final ProfileCatalogMutationOwnerView owner;
  final String sourceName;
}

final class ReviewedProfileDelete {
  const ReviewedProfileDelete(this.owner);

  final ProfileCatalogMutationOwnerView owner;
}

class ProfileSummaryInteractionCoordinator {
  const ProfileSummaryInteractionCoordinator();

  Future<ReviewedProfileRename?> reviewRename({
    required ProfileSummaryWorkspaceProvider current,
    required ProfileSummaryView summary,
    required ProfileSummaryNameRequester requestName,
    required ProfileSummaryInteractionActiveChecker isActive,
  }) async {
    final owner = captureProfileCatalogMutationOwner(
      workspace: current(),
      summary: summary,
    );
    if (owner == null) {
      return null;
    }
    final newName = await requestName();
    if (newName == null ||
        newName == owner.summary.sourceName ||
        !isActive() ||
        !profileCatalogMutationOwnerMatches(owner, current())) {
      return null;
    }
    return ReviewedProfileRename(owner: owner, sourceName: newName);
  }

  Future<ReviewedProfileDelete?> reviewDelete({
    required ProfileSummaryWorkspaceProvider current,
    required ProfileSummaryView summary,
    required ProfileSummaryDeleteConfirmer confirmDelete,
    required ProfileSummaryInteractionActiveChecker isActive,
  }) async {
    final owner = captureProfileCatalogMutationOwner(
      workspace: current(),
      summary: summary,
    );
    if (owner == null || !await confirmDelete()) {
      return null;
    }
    if (!isActive() || !profileCatalogMutationOwnerMatches(owner, current())) {
      return null;
    }
    return ReviewedProfileDelete(owner);
  }
}
