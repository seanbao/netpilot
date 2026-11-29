import '../bridge/models.dart';

typedef ProfileHydrationCatalogLoader = Future<ProfileListView> Function({
  CoreStateVersionView? minimumStateVersion,
});

typedef ProfileHydrationDetailLoader = Future<ProfileDetailView> Function(
  String profileId, {
  required String expectedContentSha256,
  CoreStateVersionView? minimumStateVersion,
});

typedef ProfileHydrationContentLoader = Future<ProfileContentView> Function(
  String profileId, {
  required String expectedContentSha256,
});

typedef ProfileHydrationRuntimeConfigLoader = Future<RuntimeConfigView>
    Function(
  String profileId, {
  bool preview,
});

enum ProfileHydrationSnapshotPhase {
  catalog,
  detail,
  content,
  runtime,
}

final class ProfileHydrationSnapshotFailure implements Exception {
  const ProfileHydrationSnapshotFailure({
    required this.phase,
    required this.stage,
    required this.cause,
    required this.stackTrace,
  });

  final ProfileHydrationSnapshotPhase phase;
  final String stage;
  final Object cause;
  final StackTrace stackTrace;

  @override
  String toString() => 'ProfileHydrationSnapshotFailure($stage): $cause';
}

final class ProfileHydrationSnapshot {
  const ProfileHydrationSnapshot({
    required this.catalog,
    required this.summary,
    required this.detail,
    required this.runtimeConfig,
    this.content,
  });

  final ProfileListView catalog;
  final ProfileSummaryView summary;
  final ProfileDetailView detail;
  final ProfileContentView? content;
  final RuntimeConfigView runtimeConfig;

  ProfileView get profile => detail.profile;
}

/// Loads one full active profile inside a bounded optimistic read window.
///
/// OP105 establishes the lightweight target and its content fence. OP130 is
/// the sole source of parsed profile detail. OP124 is read only when the
/// editor needs the exact raw body. OP110 then establishes the runtime fence,
/// and a closing OP105 proves that the active summary did not drift.
final class ProfileHydrationSnapshotLoader {
  const ProfileHydrationSnapshotLoader({
    required ProfileHydrationCatalogLoader listProfiles,
    required ProfileHydrationDetailLoader loadProfileDetail,
    required ProfileHydrationContentLoader loadProfileContent,
    required ProfileHydrationRuntimeConfigLoader loadRuntimeConfig,
  })  : _listProfiles = listProfiles,
        _loadProfileDetail = loadProfileDetail,
        _loadProfileContent = loadProfileContent,
        _loadRuntimeConfig = loadRuntimeConfig;

  final ProfileHydrationCatalogLoader _listProfiles;
  final ProfileHydrationDetailLoader _loadProfileDetail;
  final ProfileHydrationContentLoader _loadProfileContent;
  final ProfileHydrationRuntimeConfigLoader _loadRuntimeConfig;

  Future<ProfileView> loadSavedProfile(String id) async {
    final catalog = await _listProfiles();
    final summary = _singleSummary(catalog, id);
    final detail = await _loadProfileDetail(id,
        expectedContentSha256: summary.contentSha256,
        minimumStateVersion: catalog.stateVersion);
    if (!detail.stateVersion.covers(catalog.stateVersion)) {
      throw StateError('Profile detail precedes the catalog.');
    }
    _requireDetailMatchesSummary(detail, summary);
    return detail.profile;
  }

  Future<ProfileHydrationSnapshot> loadActive({
    required ProfileListView initialCatalog,
    required ProfileSummaryView expectedSummary,
    required CoreStateVersionView minimumStateVersion,
    required bool includeContent,
  }) async {
    final profileId = expectedSummary.id;
    late final ProfileSummaryView initialSummary;
    try {
      if (!initialCatalog.stateVersion.covers(minimumStateVersion)) {
        throw StateError(
          'initial profile catalog does not cover the required state version',
        );
      }
      initialSummary = _singleSummary(initialCatalog, profileId);
      _requireSameSummary(
        initialSummary,
        expectedSummary,
        message: 'initial profile summary does not match the expected target',
      );
      if (initialCatalog.activeProfileId != profileId ||
          !initialSummary.active) {
        throw StateError(
          'initial profile catalog active identity does not match $profileId',
        );
      }
    } catch (error, stackTrace) {
      _fail(
        ProfileHydrationSnapshotPhase.catalog,
        'authoritativeProfileSummary',
        error,
        stackTrace,
      );
    }

    late final ProfileDetailView detail;
    try {
      detail = await _loadProfileDetail(
        profileId,
        expectedContentSha256: initialSummary.contentSha256,
        minimumStateVersion: initialCatalog.stateVersion,
      );
      if (!detail.stateVersion.covers(initialCatalog.stateVersion) ||
          !detail.stateVersion.covers(minimumStateVersion)) {
        throw StateError(
          'profile detail does not cover the initial catalog',
        );
      }
      _requireDetailMatchesSummary(detail, initialSummary);
    } catch (error, stackTrace) {
      _fail(
        ProfileHydrationSnapshotPhase.detail,
        'profileDetail',
        error,
        stackTrace,
      );
    }

    ProfileContentView? content;
    if (includeContent) {
      try {
        content = await _loadProfileContent(
          profileId,
          expectedContentSha256: initialSummary.contentSha256,
        );
        _requireContentMatchesSummary(content, initialSummary);
        if (!content.stateVersion.covers(detail.stateVersion)) {
          throw StateError(
            'profile content does not cover the parsed detail snapshot',
          );
        }
      } catch (error, stackTrace) {
        _fail(
          ProfileHydrationSnapshotPhase.content,
          'profileContent',
          error,
          stackTrace,
        );
      }
    }

    late final RuntimeConfigView runtimeConfig;
    try {
      runtimeConfig = await _loadRuntimeConfig(profileId, preview: true);
      if (runtimeConfig.profileId != profileId) {
        throw StateError(
          'runtime config response belongs to another profile',
        );
      }
      final latestReadVersion = content?.stateVersion ?? detail.stateVersion;
      if (!runtimeConfig.stateVersion.covers(latestReadVersion) ||
          !runtimeConfig.stateVersion.covers(initialCatalog.stateVersion) ||
          !runtimeConfig.stateVersion.covers(minimumStateVersion)) {
        throw StateError(
          'runtime config response does not cover profile hydration reads',
        );
      }
    } catch (error, stackTrace) {
      _fail(
        ProfileHydrationSnapshotPhase.runtime,
        'runtimeConfig',
        error,
        stackTrace,
      );
    }

    late final ProfileListView closingCatalog;
    late final ProfileSummaryView closingSummary;
    try {
      closingCatalog = await _listProfiles(
        minimumStateVersion: runtimeConfig.stateVersion,
      );
      if (closingCatalog.stateVersion != runtimeConfig.stateVersion) {
        throw StateError(
          'profile catalog changed after the runtime read',
        );
      }
      if (!closingCatalog.stateVersion.covers(minimumStateVersion)) {
        throw StateError(
          'closing profile catalog does not cover the required state version',
        );
      }
      if (closingCatalog.activeProfileId != profileId) {
        throw StateError(
          'profile catalog active identity drifted during hydration',
        );
      }
      closingSummary = _singleSummary(closingCatalog, profileId);
      if (!closingSummary.active) {
        throw StateError(
          'closing profile catalog omitted the active summary marker',
        );
      }
      _requireSameSummary(
        closingSummary,
        initialSummary,
        message: 'profile summary identity drifted during hydration',
      );
      _requireDetailMatchesSummary(detail, closingSummary);
      if (content != null) {
        _requireContentMatchesSummary(content, closingSummary);
      }
    } catch (error, stackTrace) {
      _fail(
        ProfileHydrationSnapshotPhase.catalog,
        'closingCatalog',
        error,
        stackTrace,
      );
    }

    return ProfileHydrationSnapshot(
      catalog: closingCatalog,
      summary: closingSummary,
      detail: detail,
      content: content,
      runtimeConfig: runtimeConfig,
    );
  }

  Future<ProfileListView> closeInactive({
    required ProfileListView initialCatalog,
  }) async {
    try {
      if (initialCatalog.activeSummary != null ||
          initialCatalog.activeProfileId.isNotEmpty) {
        throw StateError(
          'inactive profile hydration received an active initial catalog',
        );
      }
      final closingCatalog = await _listProfiles(
        minimumStateVersion: initialCatalog.stateVersion,
      );
      if (closingCatalog.stateVersion != initialCatalog.stateVersion) {
        throw StateError(
          'profile catalog changed during inactive restore',
        );
      }
      if (closingCatalog.activeSummary != null ||
          closingCatalog.activeProfileId.isNotEmpty) {
        throw StateError(
          'profile catalog gained an active identity during restore',
        );
      }
      _requireSameCatalogSummaries(initialCatalog, closingCatalog);
      return closingCatalog;
    } catch (error, stackTrace) {
      _fail(
        ProfileHydrationSnapshotPhase.catalog,
        'closingCatalog',
        error,
        stackTrace,
      );
    }
  }

  ProfileSummaryView _singleSummary(
    ProfileListView catalog,
    String profileId,
  ) {
    final matches = catalog.profiles
        .where((summary) => summary.id == profileId)
        .toList(growable: false);
    if (matches.length != 1) {
      throw StateError(
        'profile catalog returned ${matches.length} summaries for $profileId',
      );
    }
    return matches.single;
  }

  void _requireDetailMatchesSummary(
    ProfileDetailView detail,
    ProfileSummaryView summary,
  ) {
    final profile = detail.profile;
    if (profile.id != summary.id ||
        profile.sourceName != summary.sourceName ||
        profile.engine != summary.engine ||
        profile.configHash != summary.configHash ||
        profile.contentSha256 != summary.contentSha256 ||
        profile.contentSizeBytes != summary.contentSizeBytes ||
        detail.updatedAt != summary.updatedAt ||
        profile.nodes.length != summary.nodeCount ||
        profile.proxyGroups.length != summary.proxyGroupCount ||
        profile.rules.length != summary.ruleCount ||
        profile.warnings.length != summary.warningCount) {
      throw StateError(
        'profile detail does not match catalog summary metadata',
      );
    }
  }

  void _requireContentMatchesSummary(
    ProfileContentView content,
    ProfileSummaryView summary,
  ) {
    if (content.profileId != summary.id ||
        content.contentSha256 != summary.contentSha256 ||
        content.contentSizeBytes != summary.contentSizeBytes) {
      throw StateError(
        'profile content response does not match catalog summary metadata',
      );
    }
  }

  void _requireSameSummary(
    ProfileSummaryView candidate,
    ProfileSummaryView expected, {
    required String message,
  }) {
    if (candidate.id != expected.id ||
        candidate.sourceName != expected.sourceName ||
        candidate.engine != expected.engine ||
        candidate.configHash != expected.configHash ||
        candidate.importedAt != expected.importedAt ||
        candidate.updatedAt != expected.updatedAt ||
        candidate.contentSizeBytes != expected.contentSizeBytes ||
        candidate.contentSha256 != expected.contentSha256 ||
        candidate.nodeCount != expected.nodeCount ||
        candidate.proxyGroupCount != expected.proxyGroupCount ||
        candidate.ruleCount != expected.ruleCount ||
        candidate.warningCount != expected.warningCount ||
        candidate.active != expected.active) {
      throw StateError(message);
    }
  }

  void _requireSameCatalogSummaries(
    ProfileListView candidate,
    ProfileListView expected,
  ) {
    if (candidate.profiles.length != expected.profiles.length) {
      throw StateError(
        'profile catalog summaries drifted during inactive restore',
      );
    }
    final expectedById = {
      for (final summary in expected.profiles) summary.id: summary,
    };
    for (final summary in candidate.profiles) {
      final expectedSummary = expectedById[summary.id];
      if (expectedSummary == null) {
        throw StateError(
          'profile catalog summaries drifted during inactive restore',
        );
      }
      _requireSameSummary(
        summary,
        expectedSummary,
        message: 'profile catalog summaries drifted during inactive restore',
      );
    }
  }

  Never _fail(
    ProfileHydrationSnapshotPhase phase,
    String stage,
    Object error,
    StackTrace stackTrace,
  ) {
    if (error is ProfileHydrationSnapshotFailure) {
      Error.throwWithStackTrace(error, error.stackTrace);
    }
    final failure = ProfileHydrationSnapshotFailure(
      phase: phase,
      stage: stage,
      cause: error,
      stackTrace: stackTrace,
    );
    Error.throwWithStackTrace(failure, stackTrace);
  }
}
