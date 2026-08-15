import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/host_command_recovery_coordinator.dart';
import 'package:netpilot/bridge/models.dart';

void main() {
  test('loads one bounded stable non-terminal Host snapshot', () async {
    final client = _RecoveryClient((request) async {
      expect(
        request.states,
        const [
          common.MutationState.MUTATION_STATE_RESERVED,
          common.MutationState.MUTATION_STATE_RUNNING,
          common.MutationState.MUTATION_STATE_UNKNOWN,
        ],
      );
      expect(request.pageSize, 2);
      return switch (request.pageToken) {
        '' => _page(
            commands: [
              _command(1, createdAt: 3000),
              _command(2, createdAt: 2000),
            ],
            nextPageToken: 'page-2',
          ),
        'page-2' => _page(
            commands: [_command(3, createdAt: 1000)],
          ),
        _ => throw StateError('unexpected token'),
      };
    });
    final coordinator = HostCommandRecoveryCoordinator(
      client: client,
      pageSize: 2,
      maxPages: 2,
      maxCommands: 4,
    );

    final snapshot = await coordinator.recover();

    expect(
      snapshot.commands.map((command) => command.handle.logicalId),
      [
        _handle(1, createdAt: 3000).logicalId,
        _handle(2, createdAt: 2000).logicalId,
        _handle(3, createdAt: 1000).logicalId,
      ],
    );
    expect(snapshot.snapshotVersion, _hostVersion(20));
    expect(snapshot.snapshotUnixMs, 4000);
    expect(client.requests.map((request) => request.pageToken), ['', 'page-2']);
  });

  test('repeated continuation fails closed without looping', () async {
    final client = _RecoveryClient(
      (_) async => _page(
        commands: [_command(1, createdAt: 3000)],
        nextPageToken: 'same-page',
      ),
    );
    final coordinator = HostCommandRecoveryCoordinator(
      client: client,
      pageSize: 1,
      maxPages: 4,
      maxCommands: 4,
    );

    await expectLater(
      coordinator.recover(),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.code,
          'code',
          common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        ),
      ),
    );
    expect(client.requests, hasLength(2));
  });

  test('duplicate command across pages fails closed', () async {
    final duplicate = _command(1, createdAt: 3000);
    final client = _RecoveryClient((request) async {
      return request.pageToken.isEmpty
          ? _page(commands: [duplicate], nextPageToken: 'page-2')
          : _page(commands: [duplicate]);
    });
    final coordinator = HostCommandRecoveryCoordinator(
      client: client,
      pageSize: 1,
      maxPages: 2,
      maxCommands: 2,
    );

    await expectLater(
      coordinator.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('cross-page snapshot drift fails closed', () async {
    final client = _RecoveryClient((request) async {
      return request.pageToken.isEmpty
          ? _page(
              commands: [_command(1, createdAt: 3000)],
              nextPageToken: 'page-2',
            )
          : _page(
              commands: [
                _command(
                  2,
                  createdAt: 2000,
                  hostStateVersion: _hostVersion(21),
                ),
              ],
              snapshotVersion: _hostVersion(21),
            );
    });
    final coordinator = HostCommandRecoveryCoordinator(
      client: client,
      pageSize: 1,
      maxPages: 2,
      maxCommands: 2,
    );

    await expectLater(
      coordinator.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('retryable Host conflict restarts one complete round', () async {
    var firstPageAttempts = 0;
    final client = _RecoveryClient((request) async {
      if (request.pageToken.isEmpty) {
        firstPageAttempts += 1;
        return _page(
          commands: [_command(firstPageAttempts, createdAt: 3000)],
          nextPageToken: 'page-2',
        );
      }
      if (firstPageAttempts == 1) {
        throw const NetPilotControlV1Exception(
          'stale page token',
          code: common.ErrorCode.ERROR_CODE_CONFLICT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          retryable: true,
        );
      }
      return _page(commands: [_command(3, createdAt: 2000)]);
    });
    final coordinator = HostCommandRecoveryCoordinator(
      client: client,
      pageSize: 1,
      maxPages: 2,
      maxCommands: 2,
    );

    final snapshot = await coordinator.recover();

    expect(firstPageAttempts, 2);
    expect(
      client.requests.map((request) => request.pageToken),
      ['', 'page-2', '', 'page-2'],
    );
    expect(snapshot.commands, hasLength(2));
  });

  test('a second retryable Host conflict is returned without a third round',
      () async {
    final client = _RecoveryClient((_) async {
      throw const NetPilotControlV1Exception(
        'stale page token',
        code: common.ErrorCode.ERROR_CODE_CONFLICT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    });
    final coordinator = HostCommandRecoveryCoordinator(client: client);

    await expectLater(
      coordinator.recover(),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.code,
          'code',
          common.ErrorCode.ERROR_CODE_CONFLICT,
        ),
      ),
    );
    expect(client.requests, hasLength(2));
  });

  test('retryable non-Host conflicts never restart the recovery round',
      () async {
    for (final origin in [
      common.ErrorOrigin.ERROR_ORIGIN_CORE,
      common.ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED,
    ]) {
      final client = _RecoveryClient((_) async {
        throw NetPilotControlV1Exception(
          'conflict outside the Host snapshot protocol',
          code: common.ErrorCode.ERROR_CODE_CONFLICT,
          origin: origin,
          retryable: true,
        );
      });
      final coordinator = HostCommandRecoveryCoordinator(client: client);

      await expectLater(
        coordinator.recover(),
        throwsA(isA<NetPilotControlV1Exception>()),
      );
      expect(client.requests, hasLength(1));
    }
  });

  test('UNKNOWN remains visible to the fail-closed bridge classifier',
      () async {
    final unknown = _command(
      1,
      createdAt: 3000,
      state: common.MutationState.MUTATION_STATE_UNKNOWN,
    );
    final coordinator = HostCommandRecoveryCoordinator(
      client: _RecoveryClient((_) async => _page(commands: [unknown])),
    );

    final snapshot = await coordinator.recover();

    expect(snapshot.commands, [unknown]);
  });

  test('continuation token cycle A to B to A fails before rereading A',
      () async {
    final client = _RecoveryClient((request) async {
      return switch (request.pageToken) {
        '' => _page(
            commands: [_command(1, createdAt: 3000)],
            nextPageToken: 'A',
          ),
        'A' => _page(
            commands: [_command(2, createdAt: 2000)],
            nextPageToken: 'B',
          ),
        'B' => _page(
            commands: [_command(3, createdAt: 1000)],
            nextPageToken: 'A',
          ),
        _ => throw StateError('unexpected token'),
      };
    });
    final coordinator = HostCommandRecoveryCoordinator(
      client: client,
      pageSize: 1,
      maxPages: 4,
      maxCommands: 4,
    );

    await expectLater(
      coordinator.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(
      client.requests.map((request) => request.pageToken),
      ['', 'A', 'B'],
    );
  });

  test('empty page cannot carry a continuation token', () async {
    final client = _RecoveryClient(
      (_) async => _page(commands: const [], nextPageToken: 'next'),
    );
    final coordinator = HostCommandRecoveryCoordinator(client: client);

    await expectLater(
      coordinator.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(client.requests, hasLength(1));
  });

  test('constructor and returned pages enforce every recovery bound', () async {
    expect(
      () => HostCommandRecoveryCoordinator(
        client: _RecoveryClient((_) async => _page(commands: const [])),
        pageSize: 0,
      ),
      throwsArgumentError,
    );
    expect(
      () => HostCommandRecoveryCoordinator(
        client: _RecoveryClient((_) async => _page(commands: const [])),
        pageSize: 257,
      ),
      throwsArgumentError,
    );
    expect(
      () => HostCommandRecoveryCoordinator(
        client: _RecoveryClient((_) async => _page(commands: const [])),
        pageSize: 1,
        maxPages: 1,
        maxCommands: 2,
      ),
      throwsArgumentError,
    );

    final oversizedPage = HostCommandRecoveryCoordinator(
      client: _RecoveryClient(
        (_) async => _page(
          commands: [
            _command(1, createdAt: 3000),
            _command(2, createdAt: 2000),
          ],
        ),
      ),
      pageSize: 1,
      maxPages: 2,
      maxCommands: 2,
    );
    await expectLater(
      oversizedPage.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    final tooManyCommands = HostCommandRecoveryCoordinator(
      client: _RecoveryClient(
        (_) async => _page(
          commands: [
            _command(1, createdAt: 3000),
            _command(2, createdAt: 2000),
          ],
        ),
      ),
      pageSize: 2,
      maxPages: 1,
      maxCommands: 1,
    );
    await expectLater(
      tooManyCommands.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    final tooManyPages = HostCommandRecoveryCoordinator(
      client: _RecoveryClient(
        (_) async => _page(
          commands: [_command(1, createdAt: 3000)],
          nextPageToken: 'next',
        ),
      ),
      pageSize: 1,
      maxPages: 1,
      maxCommands: 1,
    );
    await expectLater(
      tooManyPages.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('same-time logical IDs must remain ascending', () async {
    final high = _command(2, createdAt: 3000);
    final low = _command(1, createdAt: 3000);
    final coordinator = HostCommandRecoveryCoordinator(
      client: _RecoveryClient(
        (_) async => _page(commands: [high, low]),
      ),
    );

    await expectLater(
      coordinator.recover(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('replayed and wrong-state entries fail closed', () async {
    final invalidCommands = [
      _command(1, createdAt: 3000, replayed: true),
      _command(
        1,
        createdAt: 3000,
        state: common.MutationState.MUTATION_STATE_COMMITTED,
      ),
    ];
    for (final command in invalidCommands) {
      final coordinator = HostCommandRecoveryCoordinator(
        client: _RecoveryClient((_) async => _page(commands: [command])),
      );
      await expectLater(
        coordinator.recover(),
        throwsA(isA<NetPilotControlV1Exception>()),
      );
    }
  });

  test('logical command time may lead the frozen snapshot wall clock',
      () async {
    final command = _command(1, createdAt: 3000, updatedAt: 4001);
    final coordinator = HostCommandRecoveryCoordinator(
      client: _RecoveryClient((_) async => _page(commands: [command])),
    );

    final snapshot = await coordinator.recover();

    expect(snapshot.snapshotUnixMs, 4000);
    expect(snapshot.commands.single.updatedAt, 4001);
  });
}

final class _RecoveryRequest {
  const _RecoveryRequest({
    required this.states,
    required this.pageSize,
    required this.pageToken,
  });

  final List<common.MutationState> states;
  final int pageSize;
  final String pageToken;
}

final class _RecoveryClient extends NetPilotControlV1ClientPortStub {
  _RecoveryClient(this.loader);

  final Future<HostCommandRecoveryPage> Function(_RecoveryRequest request)
      loader;
  final List<_RecoveryRequest> requests = [];

  Never _unsupported() => throw UnsupportedError('not configured');

  @override
  Future<UiPreferencesView> loadUiPreferences() => _unsupported();

  @override
  Future<TunnelStatusView> getTunnelStatus() => _unsupported();

  @override
  Future<NotificationPermissionView> getNotificationPermissionStatus() =>
      _unsupported();

  @override
  Future<HostCommandRecoveryPage> listHostCommands({
    List<common.MutationState> states = const [],
    int pageSize = 64,
    String pageToken = '',
  }) {
    final request = _RecoveryRequest(
      states: List.unmodifiable(states),
      pageSize: pageSize,
      pageToken: pageToken,
    );
    requests.add(request);
    return loader(request);
  }
}

HostCommandRecoveryPage _page({
  required List<HostCommandReceiptView> commands,
  String nextPageToken = '',
  HostStateVersionView? snapshotVersion,
}) {
  return HostCommandRecoveryPage(
    commands: List.unmodifiable(commands),
    nextPageToken: nextPageToken,
    dedupeFloorUnixMs: 1,
    snapshotVersion: snapshotVersion ?? _hostVersion(20),
    snapshotUnixMs: 4000,
  );
}

HostCommandReceiptView _command(
  int nonce, {
  required int createdAt,
  HostStateVersionView? hostStateVersion,
  common.MutationState state = common.MutationState.MUTATION_STATE_RUNNING,
  bool replayed = false,
  int? updatedAt,
}) {
  return HostCommandReceiptView(
    handle: _handle(nonce, createdAt: createdAt),
    state: state,
    phase: HostCommandPhaseView.dispatched,
    replayed: replayed,
    targetTunnel: null,
    updatedAt: updatedAt ?? createdAt,
    terminalAt: 0,
    terminalError: null,
    hostStateVersion: hostStateVersion ?? _hostVersion(20),
  );
}

NetPilotMutationHandle _handle(int nonce, {required int createdAt}) {
  return NetPilotMutationHandle(
    common.MutationRef(
      logicalId:
          'm1:$createdAt:2592004000:${nonce.toRadixString(16).padLeft(32, '0')}',
      operation: common.Operation.OPERATION_START_TUNNEL,
      payloadFingerprint: 'sha256:${nonce.toRadixString(16).padLeft(64, '0')}',
      createdUnixMs: Int64(createdAt),
      expiresUnixMs: Int64(2592004000),
    ),
  );
}

HostStateVersionView _hostVersion(int generation) => HostStateVersionView(
      lineage: 'h1:11111111111111111111111111111111',
      generation: generation,
    );
