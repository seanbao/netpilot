import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/control_v1_mutation_recovery.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';

void main() {
  test('pages a stable snapshot before querying nonterminal mutations',
      () async {
    final calls = <String>[];
    final pages = {
      '': _page(
        mutations: [
          _status(
            'running',
            common.MutationState.MUTATION_STATE_RUNNING,
            stateVersion: _version(5),
          ),
          _status('committed', common.MutationState.MUTATION_STATE_COMMITTED),
        ],
        nextPageToken: 'page-2',
      ),
      'page-2': _page(
        mutations: [
          _status(
            'unknown',
            common.MutationState.MUTATION_STATE_UNKNOWN,
            stateVersion: _version(7),
          ),
          _status(
            'reserved',
            common.MutationState.MUTATION_STATE_RESERVED,
            stateVersion: _version(3),
          ),
        ],
      ),
    };
    final coordinator = NetPilotMutationRecoveryCoordinator(
      listMutations: ({String pageToken = ''}) async {
        calls.add('list:$pageToken');
        return pages[pageToken]!;
      },
      queryMutation: (handle) async {
        calls.add('query:${handle.logicalId}');
        return _status(
          handle.logicalId,
          handle.logicalId == 'unknown'
              ? common.MutationState.MUTATION_STATE_UNKNOWN
              : common.MutationState.MUTATION_STATE_COMMITTED,
        );
      },
    );

    final report = await coordinator.recover();

    expect(calls, [
      'list:',
      'list:page-2',
      'query:reserved',
      'query:running',
      'query:unknown',
    ]);
    expect(report.scanned, 4);
    expect(report.queried, 3);
    expect(report.unresolved, 1);
    expect(report.dedupeFloorUnixMs, 1000);
    expect(report.snapshotVersion, _version(7));
    expect(report.snapshotUnixMs, 1500);
  });

  test('recovers older rename reservation before newer rename reservation',
      () async {
    final calls = <String>[];
    final coordinator = NetPilotMutationRecoveryCoordinator(
      listMutations: ({String pageToken = ''}) async => _page(
        mutations: [
          _status(
            'new-rename',
            common.MutationState.MUTATION_STATE_RESERVED,
            stateVersion: _version(12),
            createdUnixMs: 2000,
            operation: common.Operation.OPERATION_RENAME_PROFILE,
          ),
          _status(
            'old-rename',
            common.MutationState.MUTATION_STATE_RESERVED,
            stateVersion: _version(10),
            createdUnixMs: 1000,
            operation: common.Operation.OPERATION_RENAME_PROFILE,
          ),
        ],
      ),
      queryMutation: (handle) async {
        calls.add(handle.logicalId);
        return _committedStatus(handle);
      },
    );

    final report = await coordinator.recover();

    expect(calls, const ['old-rename', 'new-rename']);
    expect(report.queried, 2);
    expect(report.unresolved, 0);
  });

  test('nonterminal mutations may omit or share a reservation version',
      () async {
    final calls = <String>[];
    final coordinator = NetPilotMutationRecoveryCoordinator(
      listMutations: ({String pageToken = ''}) async => _page(
        mutations: [
          _status(
            'without-version',
            common.MutationState.MUTATION_STATE_RESERVED,
          ),
          _status(
            'shared-a',
            common.MutationState.MUTATION_STATE_RESERVED,
            stateVersion: _version(4),
          ),
          _status(
            'shared-b',
            common.MutationState.MUTATION_STATE_RUNNING,
            stateVersion: _version(4),
          ),
        ],
      ),
      queryMutation: (handle) async {
        calls.add(handle.logicalId);
        return _committedStatus(handle);
      },
    );

    final report = await coordinator.recover();

    expect(calls, const ['shared-a', 'shared-b', 'without-version']);
    expect(report.queried, 3);
  });

  test('rejects a cyclic page token before issuing recovery queries', () async {
    final calls = <String>[];
    final coordinator = NetPilotMutationRecoveryCoordinator(
      listMutations: ({String pageToken = ''}) async {
        calls.add('list:$pageToken');
        return _page(
          mutations: [
            _status(
              'pending-$pageToken',
              common.MutationState.MUTATION_STATE_RESERVED,
              stateVersion: _version(pageToken.isEmpty ? 1 : 2),
            ),
          ],
          nextPageToken: 'cycle',
        );
      },
      queryMutation: (handle) async {
        calls.add('query:${handle.logicalId}');
        return _status(
          handle.logicalId,
          common.MutationState.MUTATION_STATE_COMMITTED,
        );
      },
    );

    await expectLater(
      coordinator.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(calls, ['list:', 'list:cycle']);
  });

  test('rejects duplicate logical IDs across pages', () async {
    final coordinator = NetPilotMutationRecoveryCoordinator(
      listMutations: ({String pageToken = ''}) async => _page(
        mutations: [
          _status('duplicate', common.MutationState.MUTATION_STATE_COMMITTED),
        ],
        nextPageToken: pageToken.isEmpty ? 'next' : '',
      ),
      queryMutation: (_) async => throw StateError('must not query'),
    );

    await expectLater(
      coordinator.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('rejects query responses for another logical mutation', () async {
    final coordinator = NetPilotMutationRecoveryCoordinator(
      listMutations: ({String pageToken = ''}) async => _page(
        mutations: [
          _status('expected', common.MutationState.MUTATION_STATE_RESERVED),
        ],
      ),
      queryMutation: (_) async =>
          _status('other', common.MutationState.MUTATION_STATE_COMMITTED),
    );

    await expectLater(
      coordinator.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('rejects dedupe-floor changes during pagination', () async {
    final coordinator = NetPilotMutationRecoveryCoordinator(
      listMutations: ({String pageToken = ''}) async => pageToken.isEmpty
          ? _page(mutations: const [], nextPageToken: 'next')
          : _page(mutations: const [], dedupeFloorUnixMs: 2000),
      queryMutation: (_) async => throw StateError('must not query'),
    );

    await expectLater(
      coordinator.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('rejects snapshot identity changes during pagination', () async {
    final coordinator = NetPilotMutationRecoveryCoordinator(
      listMutations: ({String pageToken = ''}) async => pageToken.isEmpty
          ? _page(mutations: const [], nextPageToken: 'next')
          : _page(
              mutations: const [],
              snapshotVersion: _version(8),
              snapshotUnixMs: 1600,
            ),
      queryMutation: (_) async => throw StateError('must not query'),
    );

    await expectLater(
      coordinator.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('same snapshot generation from another lineage changes identity',
      () async {
    final coordinator = NetPilotMutationRecoveryCoordinator(
      listMutations: ({String pageToken = ''}) async => pageToken.isEmpty
          ? _page(mutations: const [], nextPageToken: 'next')
          : _page(
              mutations: const [],
              snapshotVersion: _version(
                7,
                lineage: 's1:22222222222222222222222222222222',
              ),
            ),
      queryMutation: (_) async => throw StateError('must not query'),
    );

    await expectLater(
      coordinator.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('restarts one snapshot scan after a retryable stale page token',
      () async {
    var firstPageCalls = 0;
    final coordinator = NetPilotMutationRecoveryCoordinator(
      listMutations: ({String pageToken = ''}) async {
        if (pageToken.isEmpty) {
          firstPageCalls += 1;
          return _page(
            mutations: const [],
            nextPageToken: firstPageCalls == 1 ? 'stale' : '',
          );
        }
        throw const NetPilotControlV1Exception(
          'snapshot changed',
          code: common.ErrorCode.ERROR_CODE_CONFLICT,
          retryable: true,
        );
      },
      queryMutation: (_) async => throw StateError('must not query'),
    );

    final report = await coordinator.recover();

    expect(firstPageCalls, 2);
    expect(report.scanned, 0);
  });
}

NetPilotMutationRecoveryPage _page({
  required List<NetPilotMutationStatus> mutations,
  String nextPageToken = '',
  int dedupeFloorUnixMs = 1000,
  CoreStateVersionView? snapshotVersion,
  int snapshotUnixMs = 1500,
}) {
  return NetPilotMutationRecoveryPage(
    mutations: mutations,
    nextPageToken: nextPageToken,
    dedupeFloorUnixMs: dedupeFloorUnixMs,
    snapshotVersion: snapshotVersion ?? _version(7),
    snapshotUnixMs: snapshotUnixMs,
  );
}

NetPilotMutationStatus _status(
  String logicalId,
  common.MutationState state, {
  CoreStateVersionView? stateVersion,
  int createdUnixMs = 1000,
  common.Operation operation = common.Operation.OPERATION_SAVE_PROFILE,
}) {
  return NetPilotMutationStatus(
    handle: NetPilotMutationHandle(
      common.MutationRef(
        logicalId: logicalId,
        operation: operation,
        payloadFingerprint:
            'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        createdUnixMs: Int64(createdUnixMs),
        expiresUnixMs: Int64(createdUnixMs + 1000),
      ),
    ),
    state: state,
    stateVersion: stateVersion ??
        (state == common.MutationState.MUTATION_STATE_COMMITTED
            ? _version(1)
            : null),
    terminalUnixMs: state == common.MutationState.MUTATION_STATE_COMMITTED
        ? createdUnixMs + 500
        : 0,
  );
}

NetPilotMutationStatus _committedStatus(NetPilotMutationHandle handle) {
  return NetPilotMutationStatus(
    handle: handle,
    state: common.MutationState.MUTATION_STATE_COMMITTED,
    stateVersion: _version(20),
    terminalUnixMs: handle.createdUnixMs + 500,
  );
}

CoreStateVersionView _version(
  int generation, {
  String lineage = 's1:11111111111111111111111111111111',
}) =>
    CoreStateVersionView(lineage: lineage, generation: generation);
