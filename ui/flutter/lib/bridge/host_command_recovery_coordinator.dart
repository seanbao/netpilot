import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;

import 'control_v1_client.dart';
import 'models.dart';

/// One complete, stable inventory of non-terminal durable Host commands.
///
/// This snapshot is only a recovery index. It never supersedes a fresh Host
/// tunnel snapshot and it never contains enough original intent to replay a
/// command after Flutter process death.
final class HostCommandRecoverySnapshot {
  HostCommandRecoverySnapshot({
    required Iterable<HostCommandReceiptView> commands,
    required this.dedupeFloorUnixMs,
    required this.snapshotVersion,
    required this.snapshotUnixMs,
  }) : commands = List<HostCommandReceiptView>.unmodifiable(commands);

  final List<HostCommandReceiptView> commands;
  final int dedupeFloorUnixMs;
  final HostStateVersionView snapshotVersion;
  final int snapshotUnixMs;
}

/// Loads the bounded set of non-terminal durable Host commands.
///
/// OP217 page tokens are bound to one Host snapshot. A retryable Host
/// conflict therefore restarts the entire scan once; individual pages are
/// never spliced across rounds.
final class HostCommandRecoveryCoordinator {
  HostCommandRecoveryCoordinator({
    required NetPilotControlV1ClientPort client,
    int pageSize = 64,
    int maxPages = 16,
    int maxCommands = 512,
  })  : _client = client,
        _pageSize = pageSize,
        _maxPages = maxPages,
        _maxCommands = maxCommands {
    if (pageSize <= 0 ||
        pageSize > 256 ||
        maxPages <= 0 ||
        maxCommands <= 0 ||
        maxCommands > pageSize * maxPages) {
      throw ArgumentError(
        'Host command recovery bounds must be positive and coherent',
      );
    }
  }

  static const _recoverableStates = <common.MutationState>[
    common.MutationState.MUTATION_STATE_RESERVED,
    common.MutationState.MUTATION_STATE_RUNNING,
    common.MutationState.MUTATION_STATE_UNKNOWN,
  ];

  final NetPilotControlV1ClientPort _client;
  final int _pageSize;
  final int _maxPages;
  final int _maxCommands;

  Future<HostCommandRecoverySnapshot> recover() async {
    for (var round = 0; round < 2; round += 1) {
      try {
        return await _readRound();
      } on NetPilotControlV1Exception catch (error) {
        if (round == 0 &&
            error.retryable &&
            error.code == common.ErrorCode.ERROR_CODE_CONFLICT &&
            error.origin == common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST) {
          continue;
        }
        rethrow;
      }
    }
    throw StateError('unreachable Host command recovery round');
  }

  Future<HostCommandRecoverySnapshot> _readRound() async {
    final commands = <HostCommandReceiptView>[];
    final logicalIds = <String>{};
    final consumedTokens = <String>{};
    String pageToken = '';
    int? dedupeFloorUnixMs;
    HostStateVersionView? snapshotVersion;
    int? snapshotUnixMs;
    NetPilotMutationHandle? previous;

    for (var pageIndex = 0; pageIndex < _maxPages; pageIndex += 1) {
      if (!consumedTokens.add(pageToken)) {
        throw const NetPilotControlV1Exception(
          'Host command recovery repeated a consumed page token',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        );
      }
      final page = await _client.listHostCommands(
        states: _recoverableStates,
        pageSize: _pageSize,
        pageToken: pageToken,
      );
      if (page.dedupeFloorUnixMs <= 0 || page.snapshotUnixMs <= 0) {
        throw const NetPilotControlV1Exception(
          'Host command recovery returned invalid snapshot metadata',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        );
      }
      if (page.commands.length > _pageSize) {
        throw const NetPilotControlV1Exception(
          'Host command recovery page exceeded its requested bound',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        );
      }
      if (dedupeFloorUnixMs == null) {
        dedupeFloorUnixMs = page.dedupeFloorUnixMs;
        snapshotVersion = page.snapshotVersion;
        snapshotUnixMs = page.snapshotUnixMs;
      } else if (page.dedupeFloorUnixMs != dedupeFloorUnixMs ||
          page.snapshotVersion != snapshotVersion ||
          page.snapshotUnixMs != snapshotUnixMs) {
        throw const NetPilotControlV1Exception(
          'Host command recovery pages do not share one stable snapshot',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        );
      }
      if (page.nextPageToken.isNotEmpty &&
          (page.commands.isEmpty ||
              page.nextPageToken == pageToken ||
              consumedTokens.contains(page.nextPageToken))) {
        throw const NetPilotControlV1Exception(
          'Host command recovery returned an invalid repeated continuation',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        );
      }
      for (final command in page.commands) {
        if (!_recoverableStates.contains(command.state) ||
            command.hostStateVersion != page.snapshotVersion ||
            command.replayed ||
            !logicalIds.add(command.handle.logicalId) ||
            (previous != null && !_isStrictlyAfter(previous, command.handle))) {
          throw const NetPilotControlV1Exception(
            'Host command recovery returned duplicate or unstable commands',
            code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          );
        }
        commands.add(command);
        previous = command.handle;
        if (commands.length > _maxCommands) {
          throw const NetPilotControlV1Exception(
            'Host command recovery exceeded its command bound',
            code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          );
        }
      }
      pageToken = page.nextPageToken;
      if (pageToken.isEmpty) {
        return HostCommandRecoverySnapshot(
          commands: commands,
          dedupeFloorUnixMs: dedupeFloorUnixMs,
          snapshotVersion: snapshotVersion!,
          snapshotUnixMs: snapshotUnixMs!,
        );
      }
    }
    throw const NetPilotControlV1Exception(
      'Host command recovery exceeded its page bound',
      code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
      origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
    );
  }

  bool _isStrictlyAfter(
    NetPilotMutationHandle previous,
    NetPilotMutationHandle current,
  ) {
    if (current.createdUnixMs < previous.createdUnixMs) {
      return true;
    }
    return current.createdUnixMs == previous.createdUnixMs &&
        current.logicalId.compareTo(previous.logicalId) > 0;
  }
}
