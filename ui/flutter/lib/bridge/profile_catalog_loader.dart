import 'dart:convert';

import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;

import 'control_v1_errors.dart';
import 'models.dart';

typedef ProfileCatalogPageLoader = Future<ProfileCatalogPageView> Function({
  required int pageSize,
  required String pageToken,
  CoreStateVersionView? minimumStateVersion,
});

/// Drains one immutable OP105 catalog snapshot before publishing any records.
///
/// Opaque tokens are consumed sequentially. A retryable Core conflict discards
/// the partial scan and restarts from the first page exactly once.
final class ProfileCatalogLoader {
  const ProfileCatalogLoader({
    required ProfileCatalogPageLoader loadPage,
    this.pageSize = defaultPageSize,
  })  : assert(pageSize > 0),
        assert(pageSize <= defaultPageSize),
        _loadPage = loadPage;

  static const int defaultPageSize = 256;
  static const int maxPages = 64;
  static const int maxProfiles = 4096;
  static const int maxPageTokenBytes = 512;

  final ProfileCatalogPageLoader _loadPage;
  final int pageSize;

  Future<ProfileListView> load({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    for (var attempt = 0; attempt < 2; attempt += 1) {
      try {
        return await _loadSnapshot(
          minimumStateVersion: minimumStateVersion,
        );
      } on NetPilotControlV1Exception catch (error) {
        if (attempt == 0 &&
            error.retryable &&
            error.code == common.ErrorCode.ERROR_CODE_CONFLICT) {
          continue;
        }
        rethrow;
      }
    }
    throw const NetPilotControlV1Exception(
      'profile catalog exhausted its snapshot retry',
    );
  }

  Future<ProfileListView> _loadSnapshot({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    final summaries = <ProfileSummaryView>[];
    final seenProfileIds = <String>{};
    final seenPageTokens = <String>{};
    var pageToken = '';
    var pageCount = 0;
    var activeMarkerCount = 0;
    String? activeProfileId;
    CoreStateVersionView? snapshotVersion;

    while (true) {
      if (pageCount >= maxPages) {
        throw const NetPilotControlV1Exception(
          'profile catalog exceeded its page limit',
        );
      }
      pageCount += 1;
      final page = await _loadPage(
        pageSize: pageSize,
        pageToken: pageToken,
        minimumStateVersion: minimumStateVersion,
      );

      if (page.profiles.length > pageSize) {
        throw const NetPilotControlV1Exception(
          'profile catalog page exceeded the requested page size',
        );
      }
      activeProfileId ??= page.activeProfileId;
      snapshotVersion ??= page.stateVersion;
      if (page.activeProfileId != activeProfileId ||
          page.stateVersion != snapshotVersion) {
        throw const NetPilotControlV1Exception(
          'profile catalog snapshot changed while paging',
        );
      }
      if (minimumStateVersion != null &&
          !page.stateVersion.covers(minimumStateVersion)) {
        throw const NetPilotControlV1Exception(
          'profile catalog does not cover the requested minimum state version',
        );
      }

      var pageActiveMarkers = 0;
      for (final summary in page.profiles) {
        final profileId = summary.id;
        if (profileId.trim().isEmpty) {
          throw const NetPilotControlV1Exception(
            'profile catalog returned an empty profile ID',
          );
        }
        if (!seenProfileIds.add(profileId)) {
          throw const NetPilotControlV1Exception(
            'profile catalog returned a duplicate profile ID',
          );
        }
        if (summary.active) {
          pageActiveMarkers += 1;
          activeMarkerCount += 1;
          if (page.activeProfileId.isEmpty ||
              profileId != page.activeProfileId) {
            throw const NetPilotControlV1Exception(
              'profile catalog page has inconsistent active identity',
            );
          }
        }
        summaries.add(summary);
        if (summaries.length > maxProfiles) {
          throw const NetPilotControlV1Exception(
            'profile catalog exceeded its record limit',
          );
        }
      }
      if (pageActiveMarkers > 1) {
        throw const NetPilotControlV1Exception(
          'profile catalog page returned multiple active records',
        );
      }

      final nextPageToken = page.nextPageToken;
      if (nextPageToken.isEmpty) {
        break;
      }
      if (utf8.encode(nextPageToken).length > maxPageTokenBytes) {
        throw const NetPilotControlV1Exception(
          'profile catalog returned an oversized page token',
        );
      }
      if (!seenPageTokens.add(nextPageToken)) {
        throw const NetPilotControlV1Exception(
          'profile catalog returned a cyclic page token',
        );
      }
      pageToken = nextPageToken;
    }

    final resolvedActiveProfileId = activeProfileId;
    if ((resolvedActiveProfileId.isEmpty && activeMarkerCount != 0) ||
        (resolvedActiveProfileId.isNotEmpty && activeMarkerCount != 1)) {
      throw const NetPilotControlV1Exception(
        'profile catalog has inconsistent global active identity',
      );
    }
    return ProfileListView(
      activeProfileId: resolvedActiveProfileId,
      profiles: summaries,
      stateVersion: snapshotVersion,
    );
  }
}
