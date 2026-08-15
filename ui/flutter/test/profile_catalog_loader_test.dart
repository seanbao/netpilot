import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/profile_catalog_loader.dart';

void main() {
  group('ProfileCatalogLoader', () {
    for (final activePage in [0, 1, 2]) {
      test('aggregates three pages with active on page ${activePage + 1}',
          () async {
        final requestedTokens = <String>[];
        final loader = ProfileCatalogLoader(
          pageSize: 1,
          loadPage: ({
            required pageSize,
            required pageToken,
            minimumStateVersion,
          }) async {
            requestedTokens.add(pageToken);
            final page = switch (pageToken) {
              '' => 0,
              'opaque-a' => 1,
              'opaque-b' => 2,
              _ => throw StateError('unexpected token $pageToken'),
            };
            return _page(
              records: [_record('profile-$page', active: page == activePage)],
              activeProfileId: 'profile-$activePage',
              nextPageToken: switch (page) {
                0 => 'opaque-a',
                1 => 'opaque-b',
                _ => '',
              },
            );
          },
        );

        final catalog = await loader.load();

        expect(
          catalog.profiles.map((summary) => summary.id),
          ['profile-0', 'profile-1', 'profile-2'],
        );
        expect(catalog.activeSummary?.id, 'profile-$activePage');
        expect(requestedTokens, ['', 'opaque-a', 'opaque-b']);
      });
    }

    test('aggregates a multi-page catalog without an active profile', () async {
      final loader = ProfileCatalogLoader(
        pageSize: 1,
        loadPage: ({
          required pageSize,
          required pageToken,
          minimumStateVersion,
        }) async =>
            pageToken.isEmpty
                ? _page(
                    records: [_record('profile-a')],
                    nextPageToken: 'next',
                  )
                : _page(records: [_record('profile-b')]),
      );

      final catalog = await loader.load();

      expect(catalog.profiles, hasLength(2));
      expect(catalog.activeProfileId, isEmpty);
      expect(catalog.activeSummary, isNull);
    });

    test('rejects state-version and active-ID drift between pages', () async {
      for (final drift in ['version', 'active']) {
        final loader = ProfileCatalogLoader(
          pageSize: 1,
          loadPage: ({
            required pageSize,
            required pageToken,
            minimumStateVersion,
          }) async {
            if (pageToken.isEmpty) {
              return _page(
                records: [_record('profile-a', active: true)],
                activeProfileId: 'profile-a',
                nextPageToken: 'next',
              );
            }
            return _page(
              records: [_record('profile-b')],
              activeProfileId: drift == 'active' ? 'profile-b' : 'profile-a',
              stateVersion: drift == 'version' ? _version(8) : _version(7),
            );
          },
        );

        await expectLater(
          loader.load(),
          throwsA(
            isA<NetPilotControlV1Exception>().having(
              (error) => error.message,
              'message',
              contains('snapshot changed'),
            ),
          ),
          reason: drift,
        );
      }
    });

    test('rejects duplicate profile IDs within or across pages', () async {
      for (final duplicateInSamePage in [true, false]) {
        final loader = ProfileCatalogLoader(
          pageSize: 2,
          loadPage: ({
            required pageSize,
            required pageToken,
            minimumStateVersion,
          }) async {
            if (duplicateInSamePage || pageToken.isNotEmpty) {
              return _page(
                records: [
                  _record('duplicate'),
                  if (duplicateInSamePage) _record('duplicate'),
                ],
              );
            }
            return _page(
              records: [_record('duplicate')],
              nextPageToken: 'next',
            );
          },
        );

        await expectLater(
          loader.load(),
          throwsA(
            isA<NetPilotControlV1Exception>().having(
              (error) => error.message,
              'message',
              contains('duplicate profile ID'),
            ),
          ),
          reason: duplicateInSamePage ? 'within page' : 'across pages',
        );
      }
    });

    test('rejects self-repeating and cross-page token cycles', () async {
      for (final crossPageCycle in [false, true]) {
        final loader = ProfileCatalogLoader(
          pageSize: 1,
          loadPage: ({
            required pageSize,
            required pageToken,
            minimumStateVersion,
          }) async {
            if (!crossPageCycle) {
              return _page(nextPageToken: 'same');
            }
            return _page(
              nextPageToken: switch (pageToken) {
                '' => 'a',
                'a' => 'b',
                _ => 'a',
              },
            );
          },
        );

        await expectLater(
          loader.load(),
          throwsA(
            isA<NetPilotControlV1Exception>().having(
              (error) => error.message,
              'message',
              contains('cyclic page token'),
            ),
          ),
          reason: crossPageCycle ? 'cross-page cycle' : 'self repeat',
        );
      }
    });

    test('rejects oversized page tokens', () async {
      final loader = ProfileCatalogLoader(
        loadPage: ({
          required pageSize,
          required pageToken,
          minimumStateVersion,
        }) async =>
            _page(
          nextPageToken:
              List.filled(ProfileCatalogLoader.maxPageTokenBytes + 1, 'x')
                  .join(),
        ),
      );

      await expectLater(
        loader.load(),
        throwsA(
          isA<NetPilotControlV1Exception>().having(
            (error) => error.message,
            'message',
            contains('oversized page token'),
          ),
        ),
      );
    });

    test('rejects catalogs beyond page and record bounds', () async {
      var pageCalls = 0;
      final tooManyPages = ProfileCatalogLoader(
        loadPage: ({
          required pageSize,
          required pageToken,
          minimumStateVersion,
        }) async {
          pageCalls += 1;
          return _page(nextPageToken: 'page-$pageCalls');
        },
      );
      await expectLater(
        tooManyPages.load(),
        throwsA(
          isA<NetPilotControlV1Exception>().having(
            (error) => error.message,
            'message',
            contains('page limit'),
          ),
        ),
      );
      expect(pageCalls, ProfileCatalogLoader.maxPages);

      var offset = 0;
      final tooManyRecords = ProfileCatalogLoader(
        loadPage: ({
          required pageSize,
          required pageToken,
          minimumStateVersion,
        }) async {
          final records = List.generate(
            pageSize,
            (index) => _record('profile-${offset + index}'),
          );
          offset += records.length;
          return _page(
            records: records,
            nextPageToken:
                offset > ProfileCatalogLoader.maxProfiles ? '' : 'at-$offset',
          );
        },
      );
      await expectLater(
        tooManyRecords.load(),
        throwsA(
          isA<NetPilotControlV1Exception>().having(
            (error) => error.message,
            'message',
            contains('record limit'),
          ),
        ),
      );
    });

    test('discards a partial stale scan and restarts from page one once',
        () async {
      final requestedTokens = <String>[];
      var firstPageCalls = 0;
      final loader = ProfileCatalogLoader(
        pageSize: 1,
        loadPage: ({
          required pageSize,
          required pageToken,
          minimumStateVersion,
        }) async {
          requestedTokens.add(pageToken);
          if (pageToken.isEmpty) {
            firstPageCalls += 1;
            return firstPageCalls == 1
                ? _page(
                    records: [_record('discarded')],
                    nextPageToken: 'stale',
                  )
                : _page(records: [_record('authoritative')]);
          }
          throw const NetPilotControlV1Exception(
            'stale token',
            code: common.ErrorCode.ERROR_CODE_CONFLICT,
            retryable: true,
          );
        },
      );

      final catalog = await loader.load();

      expect(
        catalog.profiles.map((summary) => summary.id),
        ['authoritative'],
      );
      expect(requestedTokens, ['', 'stale', '']);
    });

    test('propagates a second retryable conflict without a third scan',
        () async {
      final requestedTokens = <String>[];
      final loader = ProfileCatalogLoader(
        loadPage: ({
          required pageSize,
          required pageToken,
          minimumStateVersion,
        }) async {
          requestedTokens.add(pageToken);
          if (pageToken.isEmpty) {
            return _page(nextPageToken: 'stale');
          }
          throw const NetPilotControlV1Exception(
            'still stale',
            code: common.ErrorCode.ERROR_CODE_CONFLICT,
            retryable: true,
          );
        },
      );

      await expectLater(
        loader.load(),
        throwsA(
          isA<NetPilotControlV1Exception>().having(
            (error) => error.message,
            'message',
            'still stale',
          ),
        ),
      );
      expect(requestedTokens, ['', 'stale', '', 'stale']);
    });

    test('never retries a non-retryable conflict', () async {
      var calls = 0;
      final loader = ProfileCatalogLoader(
        loadPage: ({
          required pageSize,
          required pageToken,
          minimumStateVersion,
        }) async {
          calls += 1;
          throw const NetPilotControlV1Exception(
            'terminal conflict',
            code: common.ErrorCode.ERROR_CODE_CONFLICT,
          );
        },
      );

      await expectLater(
        loader.load(),
        throwsA(isA<NetPilotControlV1Exception>()),
      );
      expect(calls, 1);
    });

    test('forwards and validates the optional minimum state-version fence',
        () async {
      final minimum = _version(6);
      final seenMinimums = <CoreStateVersionView?>[];
      final loader = ProfileCatalogLoader(
        loadPage: ({
          required pageSize,
          required pageToken,
          minimumStateVersion,
        }) async {
          seenMinimums.add(minimumStateVersion);
          return _page(stateVersion: _version(7));
        },
      );

      final catalog = await loader.load(minimumStateVersion: minimum);

      expect(catalog.stateVersion, _version(7));
      expect(seenMinimums, [minimum]);

      final stale = ProfileCatalogLoader(
        loadPage: ({
          required pageSize,
          required pageToken,
          minimumStateVersion,
        }) async =>
            _page(stateVersion: _version(5)),
      );
      await expectLater(
        stale.load(minimumStateVersion: minimum),
        throwsA(
          isA<NetPilotControlV1Exception>().having(
            (error) => error.message,
            'message',
            contains('minimum state version'),
          ),
        ),
      );
    });

    test('publishes immutable page and aggregate record lists', () async {
      final page = _page(records: [_record('profile-a')]);
      expect(
        () => page.profiles.add(_record('profile-b')),
        throwsUnsupportedError,
      );
      final loader = ProfileCatalogLoader(
        loadPage: ({
          required pageSize,
          required pageToken,
          minimumStateVersion,
        }) async =>
            page,
      );
      final catalog = await loader.load();
      expect(
        () => catalog.profiles.add(_record('profile-b')),
        throwsUnsupportedError,
      );
    });
  });
}

ProfileCatalogPageView _page({
  List<ProfileSummaryView> records = const [],
  String activeProfileId = '',
  String nextPageToken = '',
  CoreStateVersionView? stateVersion,
}) {
  return ProfileCatalogPageView(
    activeProfileId: activeProfileId,
    profiles: records,
    nextPageToken: nextPageToken,
    stateVersion: stateVersion ?? _version(7),
  );
}

ProfileSummaryView _record(String id, {bool active = false}) {
  return ProfileSummaryView(
    id: id,
    sourceName: '$id.yaml',
    engine: 'mihomo',
    configHash: 'config-$id',
    importedAt: 1,
    updatedAt: 1,
    contentSizeBytes: 1,
    contentSha256:
        'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
    nodeCount: 0,
    proxyGroupCount: 0,
    ruleCount: 0,
    warningCount: 0,
    active: active,
  );
}

CoreStateVersionView _version(int generation) => CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    );
