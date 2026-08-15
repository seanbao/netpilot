import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;

import 'control_v1_errors.dart';
import 'models.dart';

typedef NetPilotMutationPageLoader = Future<NetPilotMutationRecoveryPage>
    Function({String pageToken});
typedef NetPilotMutationStatusLoader = Future<NetPilotMutationStatus> Function(
  NetPilotMutationHandle handle,
);

class NetPilotMutationRecoveryReport {
  const NetPilotMutationRecoveryReport({
    required this.scanned,
    required this.queried,
    required this.unresolved,
    required this.dedupeFloorUnixMs,
    required this.snapshotVersion,
    required this.snapshotUnixMs,
  });

  final int scanned;
  final int queried;
  final int unresolved;
  final int dedupeFloorUnixMs;
  final CoreStateVersionView snapshotVersion;
  final int snapshotUnixMs;
}

/// Reconciles durable Core mutations before startup reads profile state.
///
/// Pagination is completed before any query so query-triggered recovery cannot
/// invalidate the list snapshot. Limits match the Core journal hard capacity
/// and make a malformed or cyclic host response fail closed.
class NetPilotMutationRecoveryCoordinator {
  const NetPilotMutationRecoveryCoordinator({
    required NetPilotMutationPageLoader listMutations,
    required NetPilotMutationStatusLoader queryMutation,
  })  : _listMutations = listMutations,
        _queryMutation = queryMutation;

  static const int maxPages = 64;
  static const int maxMutations = 4096;

  final NetPilotMutationPageLoader _listMutations;
  final NetPilotMutationStatusLoader _queryMutation;

  Future<NetPilotMutationRecoveryReport> recover() async {
    for (var attempt = 0; attempt < 2; attempt += 1) {
      try {
        return await _recoverSnapshot();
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
      'mutation recovery exhausted its snapshot retries',
    );
  }

  Future<NetPilotMutationRecoveryReport> _recoverSnapshot() async {
    final seenPageTokens = <String>{};
    final seenLogicalIds = <String>{};
    final pending = <NetPilotMutationStatus>[];
    var pageToken = '';
    var pageCount = 0;
    var scanned = 0;
    int? dedupeFloorUnixMs;
    CoreStateVersionView? snapshotVersion;
    int? snapshotUnixMs;

    while (true) {
      if (pageCount >= maxPages) {
        throw const NetPilotControlV1Exception(
          'mutation recovery exceeded its page limit',
        );
      }
      pageCount += 1;
      final page = await _listMutations(pageToken: pageToken);
      dedupeFloorUnixMs ??= page.dedupeFloorUnixMs;
      snapshotVersion ??= page.snapshotVersion;
      snapshotUnixMs ??= page.snapshotUnixMs;
      if (page.dedupeFloorUnixMs != dedupeFloorUnixMs ||
          page.snapshotVersion != snapshotVersion ||
          page.snapshotUnixMs != snapshotUnixMs) {
        throw const NetPilotControlV1Exception(
          'mutation recovery snapshot changed while paging',
        );
      }
      for (final mutation in page.mutations) {
        scanned += 1;
        if (scanned > maxMutations) {
          throw const NetPilotControlV1Exception(
            'mutation recovery exceeded the journal capacity',
          );
        }
        if (!seenLogicalIds.add(mutation.handle.logicalId)) {
          throw const NetPilotControlV1Exception(
            'mutation recovery returned a duplicate logical ID',
          );
        }
        if (_requiresQuery(mutation.state)) {
          pending.add(mutation);
        }
      }

      final nextPageToken = page.nextPageToken;
      if (nextPageToken.isEmpty) {
        break;
      }
      if (!seenPageTokens.add(nextPageToken)) {
        throw const NetPilotControlV1Exception(
          'mutation recovery returned a cyclic page token',
        );
      }
      pageToken = nextPageToken;
    }

    var unresolved = 0;
    pending.sort((left, right) {
      final byCreated =
          left.handle.createdUnixMs.compareTo(right.handle.createdUnixMs);
      if (byCreated != 0) {
        return byCreated;
      }
      return left.handle.logicalId.compareTo(right.handle.logicalId);
    });
    for (final mutation in pending) {
      final reconciled = await _queryMutation(mutation.handle);
      if (!_sameMutation(mutation.handle, reconciled.handle)) {
        throw const NetPilotControlV1Exception(
          'query mutation returned a different logical mutation',
        );
      }
      if (!reconciled.isTerminal) {
        unresolved += 1;
      }
    }

    return NetPilotMutationRecoveryReport(
      scanned: scanned,
      queried: pending.length,
      unresolved: unresolved,
      dedupeFloorUnixMs: dedupeFloorUnixMs,
      snapshotVersion: snapshotVersion,
      snapshotUnixMs: snapshotUnixMs,
    );
  }

  bool _requiresQuery(common.MutationState state) {
    return state == common.MutationState.MUTATION_STATE_RESERVED ||
        state == common.MutationState.MUTATION_STATE_RUNNING ||
        state == common.MutationState.MUTATION_STATE_UNKNOWN;
  }

  bool _sameMutation(
    NetPilotMutationHandle expected,
    NetPilotMutationHandle actual,
  ) {
    return expected.logicalId == actual.logicalId &&
        expected.operation == actual.operation &&
        expected.payloadFingerprint == actual.payloadFingerprint &&
        expected.createdUnixMs == actual.createdUnixMs &&
        expected.expiresUnixMs == actual.expiresUnixMs;
  }
}
