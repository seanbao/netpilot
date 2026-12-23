import 'dart:async';
import 'dart:collection';

import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;

import 'control_v1_client.dart';
import 'models.dart';

typedef HostControlClock = int Function();
typedef HostControlDelay = Future<void> Function(Duration duration);

/// One atomic, authority-bearing Host observation.
final class HostControlAuthority {
  HostControlAuthority({
    required this.preferences,
    required this.tunnel,
    required this.hostStateVersion,
    required Iterable<HostCommandReceiptView> nonterminalPublicCommands,
    required this.dedupeFloorUnixMs,
    required this.capturedUnixMs,
  }) : nonterminalPublicCommands = List<HostCommandReceiptView>.unmodifiable(
          nonterminalPublicCommands,
        );

  final UiPreferencesView preferences;
  final TunnelStatusView tunnel;
  final HostStateVersionView hostStateVersion;
  final List<HostCommandReceiptView> nonterminalPublicCommands;
  final int dedupeFloorUnixMs;
  final int capturedUnixMs;
}

/// A Host mutation is complete only after its durable command is terminal and
/// a fresh authority read covers that terminal receipt.
final class HostControlMutationResult {
  const HostControlMutationResult({
    required this.before,
    required this.after,
    required this.command,
  });

  final HostControlAuthority before;
  final HostControlAuthority after;
  final HostCommandReceiptView command;
}

/// Read-only reconciliation of one payload-dependent durable Host command.
///
/// Flutter owns only the exact command identity. Android keeps the canonical
/// payload and autonomously advances its durable outbox; this result proves
/// that exact-handle observation reached a terminal receipt and that a later
/// atomic Host authority covers it.
final class HostControlCommandReconciliationResult {
  const HostControlCommandReconciliationResult({
    required this.before,
    required this.after,
    required this.command,
  });

  final HostControlAuthority before;
  final HostControlAuthority after;
  final HostCommandReceiptView command;
}

/// One durably accepted StartTunnel command and its authoritative snapshot.
///
/// Start is intentionally different from the other Host mutations: a command
/// may remain non-terminal while Android waits for system VPN authorization.
/// Once the durable receipt and matching tunnel snapshot are available, the UI
/// must resume status polling and remain able to submit a fenced StopTunnel.
final class HostControlStartResult {
  const HostControlStartResult({
    required this.before,
    required this.tunnel,
    required this.command,
  });

  final HostControlAuthority before;
  final HostTunnelSnapshotView tunnel;
  final HostCommandReceiptView command;

  bool get isPending => !command.isTerminal;
}

final class HostControlCommandTimeoutException
    extends NetPilotControlV1Exception {
  const HostControlCommandTimeoutException({
    required this.handle,
    required String message,
    this.receipt,
  }) : super(message, retryable: true);

  final NetPilotMutationHandle handle;
  final HostCommandReceiptView? receipt;
}

/// Owns the latest Flutter-side Host authority evidence and all Host lifecycle
/// mutations.
///
/// Operations are deliberately serialized. This makes each compare-and-set
/// fence come from the immediately preceding authoritative read and prevents
/// two UI actions from racing with evidence captured by the same isolate.
final class HostControlCoordinator {
  HostControlCoordinator({
    required NetPilotControlV1ClientPort client,
    Duration commandDeadline = const Duration(seconds: 30),
    List<Duration> pollBackoff = const [
      Duration(milliseconds: 25),
      Duration(milliseconds: 50),
      Duration(milliseconds: 100),
      Duration(milliseconds: 250),
      Duration(milliseconds: 500),
      Duration(seconds: 1),
    ],
    int maxPollAttempts = 64,
    int maxAuthorityReadAttempts = 3,
    HostControlClock? nowMs,
    HostControlDelay? delay,
  })  : _client = client,
        _commandDeadline = commandDeadline,
        _pollBackoff = List<Duration>.unmodifiable(pollBackoff),
        _maxPollAttempts = maxPollAttempts,
        _maxAuthorityReadAttempts = maxAuthorityReadAttempts,
        _nowMs = nowMs ?? (() => DateTime.now().millisecondsSinceEpoch),
        _delay = delay ?? Future<void>.delayed {
    if (commandDeadline <= Duration.zero ||
        pollBackoff.isEmpty ||
        pollBackoff.any((value) => value <= Duration.zero) ||
        maxPollAttempts <= 0 ||
        maxAuthorityReadAttempts <= 0) {
      throw ArgumentError('Host control polling bounds must be positive');
    }
  }

  final NetPilotControlV1ClientPort _client;
  final Duration _commandDeadline;
  final List<Duration> _pollBackoff;
  final int _maxPollAttempts;
  final int _maxAuthorityReadAttempts;
  final HostControlClock _nowMs;
  final HostControlDelay _delay;

  final Queue<_HostControlTask> _queue = Queue<_HostControlTask>();
  bool _taskRunning = false;
  HostControlAuthority? _latest;
  Future<HostControlAuthority>? _authorityRead;
  HostStateVersionView? _observedHostVersion;
  TunnelSessionCursorView? _highestObservedCursor;
  UiPreferencesView? _observedPreferences;

  HostControlAuthority? get latest => _latest;

  Future<HostControlAuthority> readAuthority() {
    final active = _authorityRead;
    if (active != null) {
      return active;
    }
    final read = _serialize(_readAuthorityUnlocked);
    _authorityRead = read;
    read.then<void>(
      (_) {
        if (identical(_authorityRead, read)) {
          _authorityRead = null;
        }
      },
      onError: (Object _, StackTrace __) {
        if (identical(_authorityRead, read)) {
          _authorityRead = null;
        }
      },
    );
    return read;
  }

  Future<UiPreferencesView> loadUiPreferences() async =>
      (await readAuthority()).preferences;

  // The OP219 read validates and publishes its entire versioned snapshot in
  // one synchronous turn. A late, older read fails the same monotonic fences.
  Future<HostControlAuthority> readStatusAuthority() =>
      _readAuthorityUnlocked();

  // A status read used after a Core commit must not inherit an older shared
  // authority Future started by another UI action. Keep the existing queue.
  Future<TunnelStatusView> getTunnelStatus() async =>
      (await _serialize(_readAuthorityUnlocked)).tunnel;

  /// Observes one OP219 payload-dependent command to a terminal state.
  ///
  /// This path never invokes a mutation RPC and deliberately accepts UNKNOWN
  /// as a durable non-terminal observation. Android remains the sole owner of
  /// the canonical payload and the outbox work needed to settle it.
  Future<HostControlCommandReconciliationResult>
      reconcilePayloadDependentCommand(
    HostCommandReceiptView initial,
  ) {
    return _serialize(() async {
      if (!_payloadDependentCommandOperations
              .contains(initial.handle.operation) ||
          initial.isTerminal ||
          initial.replayed ||
          !_hostAuthorityCommandStates.contains(initial.state)) {
        throw const NetPilotControlV1Exception(
          'payload-dependent Host recovery requires one non-terminal '
          'OP219 command receipt',
        );
      }
      final before = _latest ?? await _readAuthorityUnlocked();
      if (!before.hostStateVersion.covers(initial.hostStateVersion)) {
        throw const NetPilotControlV1Exception(
          'payload-dependent Host recovery receipt is newer than its '
          'observed authority',
        );
      }
      final terminal = await _awaitTerminal(
        initial.handle,
        initial: initial,
        requireCommitted: false,
        allowUnknownNonterminal: true,
      );
      final after = await _readAuthorityForCommand(
        initial.handle,
        context: 'payload-dependent Host command reconciliation',
        receipt: terminal,
      );
      if (!after.hostStateVersion.covers(terminal.hostStateVersion)) {
        throw HostControlCommandTimeoutException(
          handle: initial.handle,
          receipt: terminal,
          message: 'payload-dependent Host authority does not yet cover '
              'its exact terminal receipt',
        );
      }
      if (after.nonterminalPublicCommands.any(
        (command) => _sameHandle(command.handle, initial.handle),
      )) {
        throw const NetPilotControlV1Exception(
          'covering Host authority retained a terminal command in its '
          'non-terminal inventory',
        );
      }
      return HostControlCommandReconciliationResult(
        before: before,
        after: after,
        command: terminal,
      );
    });
  }

  Future<HostControlMutationResult> updateLanguage(
    String languageTag, {
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _serialize(
        () => _updateUiPreferencesUnlocked(
          languageTag: languageTag,
          resumeHandle: resumeHandle,
        ),
      );

  Future<HostControlAuthority> setLanguagePreference(String languageTag) =>
      _serialize(() async {
        final authority = await _readAuthorityUnlocked();
        if (authority.preferences.language == languageTag) {
          return authority;
        }
        return (await _updateUiPreferencesUnlocked(
          languageTag: languageTag,
          before: authority,
        ))
            .after;
      });

  Future<HostControlAuthority> acknowledgeQuickSettingsHint() =>
      _serialize(() async {
        final authority = await _readAuthorityUnlocked();
        if (authority.preferences.quickSettingsHintAcknowledged) {
          return authority;
        }
        return (await _updateUiPreferencesUnlocked(
          before: authority,
          quickSettingsHintAcknowledged: true,
        ))
            .after;
      });

  Future<HostControlAuthority> setStartupSelfTestEnabled(bool enabled) =>
      _serialize(() async {
        final authority = await _readAuthorityUnlocked();
        if (authority.preferences.startupSelfTestDisabled == !enabled) {
          return authority;
        }
        return (await _updateUiPreferencesUnlocked(
          before: authority,
          startupSelfTestDisabled: !enabled,
        ))
            .after;
      });

  Future<HostControlAuthority> setProfileIntroduction(
    String sha256, {
    String? expectedCurrent,
  }) =>
      _serialize(() async {
        final authority = await _readAuthorityUnlocked();
        final current = authority.preferences.profileIntroductionSha256;
        if (current == sha256 ||
            expectedCurrent != null && current != expectedCurrent) {
          return authority;
        }
        return (await _updateUiPreferencesUnlocked(
          before: authority,
          profileIntroductionSha256: sha256,
        ))
            .after;
      });

  Future<HostControlMutationResult> applyTunnelPreferences(
    bool smartRouting, {
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _serialize(
        () => _applyTunnelPreferencesUnlocked(
          smartRouting,
          resumeHandle: resumeHandle,
        ),
      );

  Future<HostControlStartResult> startTunnel(
    String profileId, {
    required bool smartRouting,
    String? expectedRoutingPolicySha256,
    NetPilotMutationHandle? resumeHandle,
    HostCommandReceiptView? resumeCommand,
    TunnelLifecycleView? expectedSwitchStop,
    bool Function()? canSubmitSwitch,
  }) async {
    final admitted = await _serialize(() async {
      if (expectedSwitchStop != null && resumeHandle != null) {
        throw const NetPilotControlV1Exception(
          'profile switch requires a fresh StartTunnel admission',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        );
      }
      if (resumeHandle != null) {
        return _resumeStartTunnelUnlocked(
          resumeHandle,
          initial: resumeCommand,
        );
      }
      if (resumeCommand != null) {
        throw const NetPilotControlV1Exception(
          'StartTunnel resume receipt requires its exact handle',
        );
      }
      final before = await _readAuthorityUnlocked();
      if (expectedSwitchStop != null &&
          (before.tunnel.lifecycle.state != TunnelLifecycleStateView.stopped ||
              before.hostStateVersion != expectedSwitchStop.hostStateVersion ||
              before.tunnel.lifecycle.sessionCursor !=
                  expectedSwitchStop.sessionCursor ||
              before.tunnel.preparingStart != null ||
              canSubmitSwitch?.call() != true)) {
        throw const NetPilotControlV1Exception(
          'profile switch no longer owns the stopped tunnel',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        );
      }
      if (before.tunnel.lifecycle.corruptSnapshot != null) {
        throw const NetPilotControlV1Exception(
          'corrupt tunnel authority must be recovered before start',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        );
      }
      final expectation = _expectation(before.tunnel);
      late HostCommandReceiptView command;
      late HostTunnelSnapshotView tunnel;
      try {
        final commit = await _client.startTunnel(
          profileId,
          smartRouting: smartRouting,
          expectedRoutingPolicySha256: expectedRoutingPolicySha256,
          expectedTunnel: expectation,
          expectedHostStateVersion: before.hostStateVersion,
        );
        command = commit.command;
        tunnel = commit.tunnel;
        _observeMutationProjection(command, tunnel: tunnel);
      } on NetPilotMutationPendingException catch (pending) {
        command = await _awaitAccepted(pending.handle);
        final authority = await _readAuthorityForCommand(
          pending.handle,
          context: 'StartTunnel durable response reconciliation',
          receipt: command,
        );
        if (!authority.hostStateVersion.covers(command.hostStateVersion)) {
          throw HostControlCommandTimeoutException(
            handle: pending.handle,
            receipt: command,
            message: 'StartTunnel authority does not yet cover its recovered '
                'durable receipt',
          );
        }
        tunnel = authority.tunnel;
      }
      if (command.handle.operation != common.Operation.OPERATION_START_TUNNEL ||
          !command.hostStateVersion.covers(before.hostStateVersion) ||
          command.hostStateVersion == before.hostStateVersion) {
        throw const NetPilotControlV1Exception(
          'start command did not advance its exact Host fence',
        );
      }
      _requireNonUnknownState(command);
      if (command.isTerminal) {
        _requireCommitted(command);
      }
      return HostControlStartResult(
        before: before,
        tunnel: tunnel,
        command: command,
      );
    });
    var tunnel = admitted.tunnel;
    if (!_isRequestedStartWitness(tunnel, profileId)) {
      // Durable admission is complete. Do not retain the lifecycle mutation
      // lane while waiting for its session witness: a user Stop must be able to
      // acquire fresh authority and cancel the pending session.
      tunnel = await _awaitStartSessionWitness(
        profileId: profileId,
        command: admitted.command,
      );
    }
    if (expectedSwitchStop != null) {
      final previous = expectedSwitchStop.sessionCursor;
      final next = tunnel.lifecycle.sessionCursor;
      if (previous == null ||
          next == null ||
          next.generation != previous.generation + 1 ||
          next.opaqueId == previous.opaqueId) {
        throw const NetPilotControlV1Exception(
          'profile switch Start lost its exact successor session',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        );
      }
    }
    if (!_isRequestedStartWitness(tunnel, profileId)) {
      throw const NetPilotControlV1Exception(
        'accepted start is not witnessed by the requested Host session',
      );
    }
    return HostControlStartResult(
      before: admitted.before,
      tunnel: tunnel,
      command: admitted.command,
    );
  }

  Future<HostControlStartResult> _resumeStartTunnelUnlocked(
    NetPilotMutationHandle handle, {
    HostCommandReceiptView? initial,
  }) async {
    _requireHandleOperation(
      handle,
      common.Operation.OPERATION_START_TUNNEL,
    );
    final priorAuthority = _latest;
    final command = await _awaitAccepted(handle, initial: initial);
    final authority = await _readAuthorityForCommand(
      handle,
      context: 'StartTunnel exact recovery',
      receipt: command,
    );
    if (!authority.hostStateVersion.covers(command.hostStateVersion)) {
      throw HostControlCommandTimeoutException(
        handle: handle,
        receipt: command,
        message: 'StartTunnel authority does not yet cover its exact durable '
            'receipt',
      );
    }
    return HostControlStartResult(
      before: priorAuthority ?? authority,
      tunnel: authority.tunnel,
      command: command,
    );
  }

  Future<HostTunnelSnapshotView> _awaitStartSessionWitness({
    required String profileId,
    required HostCommandReceiptView command,
  }) async {
    final deadline = _nowMs() + _commandDeadline.inMilliseconds;
    Object? lastTransientFailure;
    for (var attempt = 0; attempt < _maxPollAttempts; attempt += 1) {
      if (attempt > 0) {
        final remaining = deadline - _nowMs();
        if (remaining <= 0) {
          break;
        }
        final requested =
            _pollBackoff[(attempt - 1).clamp(0, _pollBackoff.length - 1)];
        await _delay(
          Duration(
            milliseconds: requested.inMilliseconds.clamp(1, remaining),
          ),
        );
      }
      if (_nowMs() > deadline) {
        break;
      }
      try {
        final authority = await readAuthority();
        if (!authority.hostStateVersion.covers(command.hostStateVersion)) {
          throw const NetPilotControlV1Exception(
            'start session witness predates its durable Host receipt',
            retryable: true,
          );
        }
        if (_isRequestedStartWitness(authority.tunnel, profileId)) {
          return authority.tunnel;
        }
        lastTransientFailure = null;
      } on NetPilotControlV1Exception catch (error) {
        if (!error.retryable) {
          rethrow;
        }
        lastTransientFailure = error;
      } on FormatException catch (error) {
        lastTransientFailure = error;
      }
    }
    throw HostControlCommandTimeoutException(
      handle: command.handle,
      receipt: command,
      message: lastTransientFailure == null
          ? 'Host start is durable but its session witness was not observed'
          : 'Host start session witness remains unavailable: '
              '$lastTransientFailure',
    );
  }

  bool _isRequestedStartWitness(
    HostTunnelSnapshotView tunnel,
    String profileId,
  ) {
    final lifecycle = tunnel.lifecycle;
    if (lifecycle.profileId != profileId) {
      return false;
    }
    if (lifecycle.state == TunnelLifecycleStateView.failed) {
      return true;
    }
    return lifecycle.sessionCursor != null &&
        (lifecycle.state == TunnelLifecycleStateView.running ||
            lifecycle.state == TunnelLifecycleStateView.starting ||
            lifecycle.state == TunnelLifecycleStateView.awaitingAuthorization);
  }

  Future<HostControlMutationResult> stopTunnel({
    TunnelStopReasonView reason = TunnelStopReasonView.user,
    NetPilotMutationHandle? resumeHandle,
    HostCommandReceiptView? resumeCommand,
    TunnelSessionCursorView? expectedSessionCursor,
    TunnelPreparingStartView? expectedPreparingStart,
    HostStateVersionView? expectedRunningVersion,
    bool Function()? canSubmitSwitch,
  }) =>
      _serialize(() async {
        if (resumeHandle != null) {
          if (expectedPreparingStart != null &&
              resumeCommand?.targetTunnel != null &&
              resumeCommand!.targetTunnel != expectedPreparingStart.cursor) {
            throw const NetPilotControlV1Exception(
              'StopTunnel recovery belongs to a different preparing Start',
              code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            );
          }
          if (expectedSessionCursor != null &&
              resumeCommand != null &&
              resumeCommand.targetTunnel != expectedSessionCursor) {
            throw const NetPilotControlV1Exception(
              'StopTunnel recovery belongs to a different confirmed session',
              code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            );
          }
          final result = await _resumeStopTunnelUnlocked(
            resumeHandle,
            initial: resumeCommand,
          );
          if (expectedPreparingStart != null &&
              result.command.targetTunnel != null &&
              result.command.targetTunnel != expectedPreparingStart.cursor) {
            throw const NetPilotControlV1Exception(
              'StopTunnel recovery belongs to a different preparing Start',
              code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            );
          }
          if (expectedSessionCursor != null &&
              result.command.targetTunnel != expectedSessionCursor) {
            throw const NetPilotControlV1Exception(
              'StopTunnel recovery belongs to a different confirmed session',
              code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            );
          }
          return result;
        }
        if (resumeCommand != null) {
          throw const NetPilotControlV1Exception(
            'StopTunnel recovery receipt requires its exact handle',
          );
        }
        final before = await _readAuthorityUnlocked();
        final cursor = before.tunnel.lifecycle.sessionCursor;
        if (expectedPreparingStart != null) {
          final current = before.tunnel.preparingStart;
          final prior = expectedPreparingStart.command;
          if (current == null ||
              !_sameHandle(current.command.handle, prior.handle) ||
              current.cursor != expectedPreparingStart.cursor ||
              current.profileId != expectedPreparingStart.profileId ||
              current.command.hostStateVersion != prior.hostStateVersion ||
              current.command.updatedAt != prior.updatedAt ||
              current.command.state != prior.state) {
            throw const NetPilotControlV1Exception(
              'preparing Start changed before cancellation admission',
              code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            );
          }
        }
        if (cursor == null || before.tunnel.lifecycle.corruptSnapshot != null) {
          throw const NetPilotControlV1Exception(
            'stop requires one non-corrupt authoritative tunnel session',
            code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          );
        }
        if (expectedSessionCursor != null &&
            (cursor != expectedSessionCursor ||
                before.tunnel.lifecycle.state !=
                    (expectedRunningVersion == null
                        ? TunnelLifecycleStateView.failed
                        : TunnelLifecycleStateView.running))) {
          throw const NetPilotControlV1Exception(
            'tunnel session changed after Stop recovery confirmation',
            code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          );
        }
        if (expectedRunningVersion != null &&
            (expectedSessionCursor == null ||
                before.hostStateVersion != expectedRunningVersion ||
                before.tunnel.preparingStart != null ||
                canSubmitSwitch?.call() != true)) {
          throw const NetPilotControlV1Exception(
            'profile switch no longer owns the running tunnel',
            code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          );
        }
        // The recovery dialog cannot authorize whichever session appeared
        // while Host command rebuilding or this serialized read was awaited.
        late final HostCommandReceiptView command;
        try {
          final commit = await _client.stopTunnel(
            expectedTunnel: cursor,
            reason: reason,
            expectedHostStateVersion: before.hostStateVersion,
          );
          command = commit.command;
          _observeMutationProjection(
            commit.command,
            tunnel: commit.tunnel,
          );
        } on NetPilotMutationPendingException catch (pending) {
          command = await _awaitAccepted(
            pending.handle,
            requireCommittedTerminal: false,
            allowUnknownNonterminal: true,
          );
        }
        _requireHandleOperation(
          command.handle,
          common.Operation.OPERATION_STOP_TUNNEL,
        );
        if (command.state == common.MutationState.MUTATION_STATE_UNKNOWN) {
          throw HostControlCommandTimeoutException(
            handle: command.handle,
            receipt: command,
            message: 'StopTunnel durable admission remains unknown',
          );
        }
        _requireNonUnknownState(command);
        if (command.targetTunnel != cursor) {
          throw const NetPilotControlV1Exception(
            'StopTunnel durable admission changed its exact target session',
          );
        }
        final after = await _readAuthorityForCommand(
          command.handle,
          context: 'StopTunnel durable admission',
          receipt: command,
        );
        if (!after.hostStateVersion.covers(command.hostStateVersion)) {
          throw HostControlCommandTimeoutException(
            handle: command.handle,
            receipt: command,
            message:
                'StopTunnel authority does not yet cover its durable receipt',
          );
        }
        if (command.state == common.MutationState.MUTATION_STATE_COMMITTED) {
          _requireStoppedWitness(
            after.tunnel,
            expectedCursor: cursor,
            command: command,
            allowIdempotent: before.tunnel.lifecycle.state ==
                TunnelLifecycleStateView.stopped,
          );
        }
        // A RESERVED/RUNNING Stop is already the durable lifecycle winner. Do
        // not retain the Flutter mutation lane while an uninterruptible native
        // Start converges; the caller publishes `stopping` and status polling
        // owns terminal reconciliation.
        return HostControlMutationResult(
          before: before,
          after: after,
          command: command,
        );
      });

  Future<HostControlMutationResult> _resumeStopTunnelUnlocked(
    NetPilotMutationHandle handle, {
    HostCommandReceiptView? initial,
  }) async {
    _requireHandleOperation(
      handle,
      common.Operation.OPERATION_STOP_TUNNEL,
    );
    if (initial != null) {
      _requireReceiptForHandle(initial, handle);
    }
    final priorAuthority = _latest;
    late final HostCommandReceiptView terminal;
    if (initial?.isTerminal ?? false) {
      // A prior attempt may have observed the exact terminal receipt and then
      // failed while reading its covering Host authority. Do not discard that
      // progress or issue an unnecessary mutation/query; resume directly at
      // authority reconciliation.
      _observeCommand(initial!);
      terminal = initial;
    } else {
      terminal = await _awaitTerminal(
        handle,
        initial: initial,
        requireCommitted: false,
      );
    }
    final after = await _readAuthorityForCommand(
      handle,
      context: 'StopTunnel exact recovery',
      receipt: terminal,
    );
    if (!after.hostStateVersion.covers(terminal.hostStateVersion)) {
      throw HostControlCommandTimeoutException(
        handle: handle,
        receipt: terminal,
        message: 'StopTunnel authority does not yet cover its exact terminal '
            'receipt',
      );
    }
    if (terminal.state == common.MutationState.MUTATION_STATE_COMMITTED) {
      final cursor = terminal.targetTunnel;
      if (cursor == null) {
        throw const NetPilotControlV1Exception(
          'committed StopTunnel receipt omitted its exact target session',
        );
      }
      _requireStoppedWitness(
        after.tunnel,
        expectedCursor: cursor,
        command: terminal,
        allowIdempotent: priorAuthority?.tunnel.lifecycle.state ==
                TunnelLifecycleStateView.stopped &&
            priorAuthority?.tunnel.lifecycle.sessionCursor == cursor,
      );
    }
    return HostControlMutationResult(
      before: priorAuthority ?? after,
      after: after,
      command: terminal,
    );
  }

  void _requireStoppedWitness(
    TunnelStatusView stopped, {
    required TunnelSessionCursorView expectedCursor,
    required HostCommandReceiptView command,
    required bool allowIdempotent,
  }) {
    final stoppedCursor = stopped.lifecycle.sessionCursor;
    final exactSuccessor = stoppedCursor != null &&
        stoppedCursor.opaqueId != expectedCursor.opaqueId &&
        stoppedCursor.generation == expectedCursor.generation + 1 &&
        stoppedCursor.revision == 1 &&
        stoppedCursor.updatedAt > expectedCursor.updatedAt;
    final exactIdempotent = allowIdempotent &&
        stoppedCursor != null &&
        stoppedCursor == expectedCursor;
    if (stopped.lifecycle.state != TunnelLifecycleStateView.stopped ||
        (!exactSuccessor && !exactIdempotent) ||
        stopped.lifecycle.corruptSnapshot != null) {
      throw HostControlCommandTimeoutException(
        handle: command.handle,
        receipt: command,
        message:
            'committed StopTunnel lacks its exact successor tombstone witness',
      );
    }
  }

  Future<HostControlMutationResult> recoverTunnelSession({
    required CorruptTunnelSnapshotView expectedCorruptSnapshot,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _serialize(() async {
        final before = await _readAuthorityUnlocked();
        final corrupt = before.tunnel.lifecycle.corruptSnapshot;
        if (corrupt == null || corrupt != expectedCorruptSnapshot) {
          throw const NetPilotControlV1Exception(
            'recovery requires the confirmed authoritative corrupt tunnel '
            'snapshot',
            code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          );
        }
        final settled = await _runMutation<RecoverTunnelSessionCommit>(
          before: before,
          resumeHandle: resumeHandle,
          invoke: (handle) => _client.recoverTunnelSession(
            expectedCorruptSnapshot: expectedCorruptSnapshot,
            resumeHandle: handle,
          ),
          receipt: (commit) => commit.command,
          observeInitial: (commit) {
            _observeMutationProjection(
              commit.command,
              tunnel: commit.tunnel,
            );
          },
        );
        if (settled.after.tunnel.lifecycle.corruptSnapshot != null) {
          throw const NetPilotControlV1Exception(
            'committed recovery did not clear the corrupt Host snapshot',
          );
        }
        return settled;
      });

  Future<HostControlMutationResult> _updateUiPreferencesUnlocked({
    String? languageTag,
    bool? quickSettingsHintAcknowledged,
    bool? startupSelfTestDisabled,
    String? profileIntroductionSha256,
    NetPilotMutationHandle? resumeHandle,
    HostControlAuthority? before,
  }) async {
    final authority = before ?? await _readAuthorityUnlocked();
    final language = languageTag ?? authority.preferences.language;
    final settled = await _runMutation<UpdateUiPreferencesCommit>(
      before: authority,
      resumeHandle: resumeHandle,
      invoke: (handle) => _client.updateUiPreferences(
        languageTag: language,
        expectedGeneration: authority.preferences.generation,
        expectedHostStateVersion: authority.hostStateVersion,
        quickSettingsHintAcknowledged: quickSettingsHintAcknowledged,
        startupSelfTestDisabled: startupSelfTestDisabled,
        profileIntroductionSha256: profileIntroductionSha256,
        resumeHandle: handle,
      ),
      receipt: (commit) => commit.command,
      observeInitial: (commit) {
        _observeMutationProjection(
          commit.command,
          preferences: commit.preferences,
        );
      },
    );
    final preferences = settled.after.preferences;
    if (preferences.language != language ||
        startupSelfTestDisabled != null &&
            preferences.startupSelfTestDisabled != startupSelfTestDisabled ||
        quickSettingsHintAcknowledged != null &&
            preferences.quickSettingsHintAcknowledged !=
                quickSettingsHintAcknowledged ||
        profileIntroductionSha256 != null &&
            preferences.profileIntroductionSha256 !=
                profileIntroductionSha256) {
      throw const NetPilotControlV1Exception(
        'committed UI preference is absent from Host authority',
      );
    }
    return settled;
  }

  Future<HostControlMutationResult> _applyTunnelPreferencesUnlocked(
    bool smartRouting, {
    NetPilotMutationHandle? resumeHandle,
    HostControlAuthority? before,
  }) async {
    final authority = before ?? await _readAuthorityUnlocked();
    final settled = await _runMutation<ApplyTunnelPreferencesCommit>(
      before: authority,
      resumeHandle: resumeHandle,
      invoke: (handle) => _client.applyTunnelPreferences(
        smartRouting: smartRouting,
        expectedPreferencesGeneration: authority.preferences.generation,
        expectedTunnel: _expectation(authority.tunnel),
        expectedHostStateVersion: authority.hostStateVersion,
        resumeHandle: handle,
      ),
      receipt: (commit) => commit.command,
      observeInitial: (commit) {
        _observeMutationProjection(
          commit.command,
          tunnel: commit.tunnel,
          preferences: commit.preferences,
        );
      },
    );
    if (settled.after.preferences.smartRouting != smartRouting) {
      throw const NetPilotControlV1Exception(
        'committed tunnel preference is absent from Host authority',
      );
    }
    return settled;
  }

  Future<HostControlMutationResult> _runMutation<T>({
    required HostControlAuthority before,
    required NetPilotMutationHandle? resumeHandle,
    required Future<T> Function(NetPilotMutationHandle? handle) invoke,
    required HostCommandReceiptView Function(T value) receipt,
    required void Function(T value) observeInitial,
    bool requireCommitted = true,
  }) async {
    HostCommandReceiptView? initial;
    late NetPilotMutationHandle handle;
    try {
      final value = await invoke(resumeHandle);
      initial = receipt(value);
      observeInitial(value);
      handle = initial.handle;
    } on NetPilotMutationPendingException catch (pending) {
      handle = pending.handle;
      if (resumeHandle != null) {
        _requireSameHandle(handle, resumeHandle);
      }
    }
    if (resumeHandle != null) {
      _requireSameHandle(handle, resumeHandle);
    }
    final terminal = await _awaitTerminal(
      handle,
      initial: initial,
      requireCommitted: requireCommitted,
    );
    final after = await _readAuthorityForCommand(
      handle,
      context: 'post-command authority reconciliation',
      receipt: terminal,
    );
    if (!after.hostStateVersion.covers(terminal.hostStateVersion)) {
      throw HostControlCommandTimeoutException(
        handle: handle,
        receipt: terminal,
        message:
            'post-command authority does not yet cover the terminal Host receipt',
      );
    }
    return HostControlMutationResult(
      before: before,
      after: after,
      command: terminal,
    );
  }

  Future<HostCommandReceiptView> _awaitTerminal(
    NetPilotMutationHandle handle, {
    HostCommandReceiptView? initial,
    bool requireCommitted = true,
    bool allowUnknownNonterminal = false,
  }) async {
    final deadline = _nowMs() + _commandDeadline.inMilliseconds;
    HostCommandReceiptView? previous = initial;
    if (previous != null) {
      _requireReceiptForHandle(previous, handle);
      _observeCommand(previous);
      _requireSpecifiedState(previous);
    }

    Object? lastTransientFailure;
    for (var attempt = 0; attempt < _maxPollAttempts; attempt += 1) {
      if (attempt > 0) {
        final remaining = deadline - _nowMs();
        if (remaining <= 0) {
          break;
        }
        final requested =
            _pollBackoff[(attempt - 1).clamp(0, _pollBackoff.length - 1)];
        final bounded = Duration(
          milliseconds: requested.inMilliseconds.clamp(1, remaining),
        );
        await _delay(bounded);
      }
      if (_nowMs() > deadline) {
        break;
      }
      try {
        final observed = await _client.queryHostCommand(handle);
        _requireReceiptForHandle(observed, handle);
        if (previous != null) {
          _requireReceiptProgress(observed, previous);
        }
        _observeCommand(observed);
        previous = observed;
        _requireSpecifiedState(observed);
        if (!allowUnknownNonterminal) {
          _requireNonUnknownState(observed);
        }
        lastTransientFailure = null;
        if (observed.isTerminal) {
          return requireCommitted ? _requireCommitted(observed) : observed;
        }
      } on HostControlCommandTimeoutException {
        rethrow;
      } on NetPilotControlV1Exception catch (error) {
        if (!error.retryable) {
          rethrow;
        }
        lastTransientFailure = error;
      } on FormatException catch (error) {
        lastTransientFailure = error;
      }
    }

    // A timeout is itself uncertain. Make one explicit query with the exact
    // ref before surfacing a resumable timeout to the caller.
    try {
      final observed = await _client.queryHostCommand(handle);
      _requireReceiptForHandle(observed, handle);
      if (previous != null) {
        _requireReceiptProgress(observed, previous);
      }
      _observeCommand(observed);
      previous = observed;
      _requireSpecifiedState(observed);
      if (!allowUnknownNonterminal) {
        _requireNonUnknownState(observed);
      }
      if (observed.isTerminal) {
        return requireCommitted ? _requireCommitted(observed) : observed;
      }
    } on HostControlCommandTimeoutException {
      rethrow;
    } on NetPilotControlV1Exception catch (error) {
      if (!error.retryable) {
        rethrow;
      }
      lastTransientFailure = error;
    } on FormatException catch (error) {
      lastTransientFailure = error;
    }
    throw HostControlCommandTimeoutException(
      handle: handle,
      receipt: previous,
      message: lastTransientFailure == null
          ? 'Host command did not become terminal before its bounded deadline'
          : 'Host command outcome remains uncertain after a final query: '
              '$lastTransientFailure',
    );
  }

  Future<HostCommandReceiptView> _awaitAccepted(
    NetPilotMutationHandle handle, {
    HostCommandReceiptView? initial,
    bool requireCommittedTerminal = true,
    bool allowUnknownNonterminal = false,
  }) async {
    final deadline = _nowMs() + _commandDeadline.inMilliseconds;
    Object? lastTransientFailure;
    HostCommandReceiptView? previous = initial;
    if (previous != null) {
      _requireReceiptForHandle(previous, handle);
      _observeCommand(previous);
    }
    for (var attempt = 0; attempt < _maxPollAttempts; attempt += 1) {
      if (attempt > 0) {
        final remaining = deadline - _nowMs();
        if (remaining <= 0) {
          break;
        }
        final requested =
            _pollBackoff[(attempt - 1).clamp(0, _pollBackoff.length - 1)];
        await _delay(
          Duration(
            milliseconds: requested.inMilliseconds.clamp(1, remaining),
          ),
        );
      }
      if (_nowMs() > deadline) {
        break;
      }
      try {
        final observed = await _client.queryHostCommand(handle);
        _requireReceiptForHandle(observed, handle);
        if (previous != null) {
          _requireReceiptProgress(observed, previous);
        }
        _observeCommand(observed);
        previous = observed;
        if (!allowUnknownNonterminal) {
          _requireNonUnknownState(observed);
        }
        return observed.isTerminal && requireCommittedTerminal
            ? _requireCommitted(observed)
            : observed;
      } on HostControlCommandTimeoutException {
        rethrow;
      } on NetPilotControlV1Exception catch (error) {
        if (!error.retryable) {
          rethrow;
        }
        lastTransientFailure = error;
      } on FormatException catch (error) {
        lastTransientFailure = error;
      }
    }
    throw HostControlCommandTimeoutException(
      handle: handle,
      receipt: previous,
      message: lastTransientFailure == null
          ? 'Host start was sent but no durable receipt became observable'
          : 'Host start durable receipt remains unavailable: '
              '$lastTransientFailure',
    );
  }

  Future<HostControlAuthority> _readAuthorityForCommand(
    NetPilotMutationHandle handle, {
    required String context,
    required HostCommandReceiptView receipt,
  }) async {
    _requireReceiptForHandle(receipt, handle);
    final deadline = _nowMs() + _commandDeadline.inMilliseconds;
    Object? lastTransientFailure;
    for (var attempt = 0; attempt < _maxAuthorityReadAttempts; attempt += 1) {
      if (attempt > 0) {
        final remaining = deadline - _nowMs();
        if (remaining <= 0) {
          break;
        }
        final requested =
            _pollBackoff[(attempt - 1).clamp(0, _pollBackoff.length - 1)];
        await _delay(
          Duration(
            milliseconds: requested.inMilliseconds.clamp(1, remaining),
          ),
        );
      }
      if (_nowMs() > deadline) {
        break;
      }
      try {
        final authority = await _readAuthorityUnlocked();
        if (authority.hostStateVersion.covers(receipt.hostStateVersion)) {
          return authority;
        }
        lastTransientFailure = const NetPilotControlV1Exception(
          'Host authority does not yet cover its exact command receipt',
          retryable: true,
        );
      } on FormatException catch (error) {
        lastTransientFailure = error;
      } on NetPilotControlV1Exception catch (error) {
        if (!error.retryable) {
          rethrow;
        }
        lastTransientFailure = error;
      }
    }
    throw HostControlCommandTimeoutException(
      handle: handle,
      receipt: receipt,
      message: lastTransientFailure == null
          ? '$context did not produce a covering Host authority within its '
              'bounded deadline'
          : '$context remains unavailable after '
              '$_maxAuthorityReadAttempts bounded attempts: '
              '$lastTransientFailure',
    );
  }

  Future<HostControlAuthority> _readAuthorityUnlocked() async {
    final snapshot = await _client.getHostSnapshot();
    final durable = snapshot.durable;
    final rawTunnel = snapshot.tunnel;
    final lifecycleVersion = _requireTunnelAuthority(rawTunnel);
    _requireAtomicSnapshot(durable, lifecycleVersion);
    final tunnel = TunnelStatusView(
      lifecycle: rawTunnel.lifecycle,
      runtime: rawTunnel.runtime,
      preparingStart: _preparingStart(durable, rawTunnel.runtime),
    );

    var nextVersion = _nextAuthorityVersion(
      _observedHostVersion,
      durable.hostStateVersion,
    );
    final nextCursor = _nextObservedCursor(
      _highestObservedCursor,
      tunnel.lifecycle.sessionCursor,
    );
    final nextPreferences = _nextObservedPreferences(
      _observedPreferences,
      durable.preferences,
    );
    for (final command in durable.nonterminalPublicCommands) {
      _requireSpecifiedState(command);
      nextVersion = _nextCommandVersion(
        nextVersion,
        command.hostStateVersion,
      );
    }
    final authority = HostControlAuthority(
      preferences: durable.preferences,
      tunnel: tunnel,
      hostStateVersion: durable.hostStateVersion,
      nonterminalPublicCommands: durable.nonterminalPublicCommands,
      dedupeFloorUnixMs: durable.dedupeFloorUnixMs,
      capturedUnixMs: durable.capturedUnixMs,
    );
    _observedHostVersion = nextVersion;
    _highestObservedCursor = nextCursor;
    _observedPreferences = nextPreferences;
    _latest = authority;
    return authority;
  }

  TunnelPreparingStartView? _preparingStart(
    HostDurableSnapshotView durable,
    TunnelRuntimeView runtime,
  ) {
    final lifecycle = durable.tunnelLifecycle;
    if (lifecycle.state != TunnelLifecycleStateView.stopped ||
        lifecycle.sessionCursor == null ||
        durable.nonterminalPublicCommands.length != 1 ||
        runtime.transition.phase != TunnelTransitionPhaseView.idle ||
        runtime.hostRuntimeActive == true ||
        runtime.ingressActive == true ||
        runtime.controlEndpointActive == true ||
        runtime.nativeOwnerConfirmed == true) {
      return null;
    }
    final command = durable.nonterminalPublicCommands.single;
    if (command.handle.operation != common.Operation.OPERATION_START_TUNNEL ||
        command.phase != HostCommandPhaseView.preparing ||
        (command.state != common.MutationState.MUTATION_STATE_RESERVED &&
            command.state != common.MutationState.MUTATION_STATE_RUNNING) ||
        command.targetTunnel != lifecycle.sessionCursor) {
      return null;
    }
    return TunnelPreparingStartView(
      command: command,
      profileId: lifecycle.profileId,
    );
  }

  Future<T> _serialize<T>(Future<T> Function() action) {
    final completer = Completer<T>();
    _queue.add(
      _HostControlTask(
        run: () async => action(),
        succeed: (value) => completer.complete(value as T),
        fail: completer.completeError,
      ),
    );
    _drainQueue();
    return completer.future;
  }

  void _drainQueue() {
    if (_taskRunning || _queue.isEmpty) {
      return;
    }
    _taskRunning = true;
    final task = _queue.removeFirst();
    Future<Object?>.sync(task.run)
        .then<void>(
      task.succeed,
      onError: task.fail,
    )
        .whenComplete(() {
      _taskRunning = false;
      _drainQueue();
    });
  }

  TunnelSessionExpectationView _expectation(TunnelStatusView tunnel) {
    return switch (tunnel.lifecycle.session) {
      CorruptTunnelSessionIdentityView(:final snapshot) =>
        TunnelSessionExpectationView.corrupt(snapshot),
      ActiveTunnelSessionIdentityView(:final cursor) =>
        TunnelSessionExpectationView.session(cursor),
      AbsentTunnelSessionIdentityView() =>
        const TunnelSessionExpectationView.absent(),
    };
  }

  HostStateVersionView _requireTunnelAuthority(TunnelStatusView tunnel) {
    final lifecycle = tunnel.lifecycle;
    final version = lifecycle.hostStateVersion;
    final activeState = lifecycle.state == TunnelLifecycleStateView.running ||
        lifecycle.state == TunnelLifecycleStateView.starting ||
        lifecycle.state == TunnelLifecycleStateView.awaitingAuthorization ||
        lifecycle.state == TunnelLifecycleStateView.stopping;
    if (version == null ||
        (activeState &&
            lifecycle.session is! ActiveTunnelSessionIdentityView) ||
        (lifecycle.session is CorruptTunnelSessionIdentityView &&
            lifecycle.state != TunnelLifecycleStateView.failed)) {
      throw const NetPilotControlV1Exception(
        'tunnel read omitted a coherent Host authority witness',
      );
    }
    return version;
  }

  void _requireAtomicSnapshot(
    HostDurableSnapshotView durable,
    HostStateVersionView lifecycleVersion,
  ) {
    if (durable.hostStateVersion != lifecycleVersion ||
        durable.dedupeFloorUnixMs <= 0 ||
        durable.capturedUnixMs <= 0 ||
        durable.nonterminalPublicCommands.length > 256) {
      throw const NetPilotControlV1Exception(
        'Host snapshot omitted one exact bounded authority witness',
      );
    }
    final logicalIds = <String>{};
    int? previousCreatedUnixMs;
    String? previousLogicalId;
    for (final command in durable.nonterminalPublicCommands) {
      final createdUnixMs = command.handle.createdUnixMs;
      final logicalId = command.handle.logicalId;
      if (!_hostAuthorityCommandOperations.contains(command.handle.operation) ||
          !_hostAuthorityCommandStates.contains(command.state) ||
          command.replayed ||
          command.hostStateVersion != durable.hostStateVersion ||
          !logicalIds.add(logicalId) ||
          previousCreatedUnixMs != null &&
              (createdUnixMs > previousCreatedUnixMs ||
                  createdUnixMs == previousCreatedUnixMs &&
                      logicalId.compareTo(previousLogicalId!) <= 0)) {
        throw const NetPilotControlV1Exception(
          'Host snapshot command inventory is not one exact projection',
        );
      }
      previousCreatedUnixMs = createdUnixMs;
      previousLogicalId = logicalId;
    }
  }

  void _observeMutationProjection(
    HostCommandReceiptView command, {
    HostTunnelSnapshotView? tunnel,
    UiPreferencesView? preferences,
  }) {
    _requireSpecifiedState(command);
    if (tunnel != null &&
        tunnel.lifecycle.hostStateVersion != command.hostStateVersion) {
      throw const NetPilotControlV1Exception(
        'Host command and tunnel snapshots have split versions',
      );
    }
    final nextVersion = _nextAuthorityVersion(
      _observedHostVersion,
      command.hostStateVersion,
    );
    final nextCursor = _nextObservedCursor(
      _highestObservedCursor,
      tunnel?.lifecycle.sessionCursor,
    );
    final nextPreferences = preferences == null
        ? _observedPreferences
        : _nextObservedPreferences(_observedPreferences, preferences);
    _observedHostVersion = nextVersion;
    _highestObservedCursor = nextCursor;
    _observedPreferences = nextPreferences;
  }

  void _observeCommand(HostCommandReceiptView command) {
    _requireSpecifiedState(command);
    final observed = command.hostStateVersion;
    _observedHostVersion = _nextCommandVersion(
      _observedHostVersion,
      observed,
    );
  }

  HostStateVersionView _nextAuthorityVersion(
    HostStateVersionView? prior,
    HostStateVersionView observed,
  ) {
    if (prior != null && !observed.covers(prior)) {
      throw const NetPilotControlV1Exception(
        'Host state lineage or generation regressed',
      );
    }
    return observed;
  }

  HostStateVersionView _nextCommandVersion(
    HostStateVersionView? prior,
    HostStateVersionView observed,
  ) {
    if (prior == null || observed.covers(prior)) {
      return observed;
    }
    if (prior.covers(observed)) {
      // An exact command query may return the immutable receipt at the Host
      // generation where it settled after a newer authority snapshot has
      // already been observed. That receipt is historical evidence, not an
      // authority rollback, so retain the newer high-water mark.
      return prior;
    }
    throw const NetPilotControlV1Exception(
      'Host command receipt lineage is incomparable with current authority',
    );
  }

  TunnelSessionCursorView? _nextObservedCursor(
    TunnelSessionCursorView? prior,
    TunnelSessionCursorView? observed,
  ) {
    if (prior == null || observed == null) {
      return observed ?? prior;
    }
    if (observed.sameRef(prior)) {
      if (observed.revision < prior.revision ||
          observed.updatedAt < prior.updatedAt) {
        throw const NetPilotControlV1Exception(
          'tunnel session cursor regressed within the same ref',
        );
      }
      return observed;
    }
    if (observed.generation <= prior.generation) {
      throw const NetPilotControlV1Exception(
        'tunnel session lineage changed without a newer generation',
      );
    }
    return observed;
  }

  UiPreferencesView _nextObservedPreferences(
    UiPreferencesView? prior,
    UiPreferencesView observed,
  ) {
    if (prior != null &&
        (observed.generation < prior.generation ||
            observed.generation == prior.generation &&
                (observed.language != prior.language ||
                    observed.smartRouting != prior.smartRouting ||
                    observed.startupSelfTestDisabled !=
                        prior.startupSelfTestDisabled ||
                    observed.quickSettingsHintAcknowledged !=
                        prior.quickSettingsHintAcknowledged ||
                    observed.profileIntroductionSha256 !=
                        prior.profileIntroductionSha256))) {
      throw const NetPilotControlV1Exception(
        'UI preference generation regressed or changed in place',
      );
    }
    return observed;
  }

  HostCommandReceiptView _requireCommitted(HostCommandReceiptView receipt) {
    if (receipt.state == common.MutationState.MUTATION_STATE_COMMITTED) {
      return receipt;
    }
    final terminal = receipt.terminalError;
    throw NetPilotControlV1Exception.withFieldViolations(
      terminal?.message ??
          'Host command ended in ${receipt.state.name.toLowerCase()}',
      code: terminal?.code ?? common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
      origin: terminal?.origin ?? common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
      fieldViolations: terminal?.fieldViolations ?? const {},
    );
  }

  void _requireNonUnknownState(HostCommandReceiptView receipt) {
    _requireSpecifiedState(receipt);
    if (receipt.state == common.MutationState.MUTATION_STATE_UNKNOWN) {
      throw HostControlCommandTimeoutException(
        handle: receipt.handle,
        receipt: receipt,
        message: 'Host command outcome is durably unknown; exact-handle '
            'reconciliation remains required',
      );
    }
  }

  void _requireSpecifiedState(HostCommandReceiptView receipt) {
    if (receipt.state == common.MutationState.MUTATION_STATE_UNSPECIFIED) {
      throw const NetPilotControlV1Exception(
        'Host command returned an unspecified durable state',
      );
    }
  }

  void _requireReceiptForHandle(
    HostCommandReceiptView receipt,
    NetPilotMutationHandle handle,
  ) {
    _requireSameHandle(receipt.handle, handle);
  }

  void _requireHandleOperation(
    NetPilotMutationHandle handle,
    common.Operation operation,
  ) {
    if (handle.operation != operation) {
      throw const NetPilotControlV1Exception(
        'Host command recovery handle has the wrong operation',
      );
    }
  }

  void _requireSameHandle(
    NetPilotMutationHandle observed,
    NetPilotMutationHandle expected,
  ) {
    if (!_sameHandle(observed, expected)) {
      throw const NetPilotControlV1Exception(
        'Host command observation changed its durable identity',
      );
    }
  }

  bool _sameHandle(
    NetPilotMutationHandle left,
    NetPilotMutationHandle right,
  ) =>
      left.logicalId == right.logicalId &&
      left.operation == right.operation &&
      left.payloadFingerprint == right.payloadFingerprint &&
      left.createdUnixMs == right.createdUnixMs &&
      left.expiresUnixMs == right.expiresUnixMs;

  void _requireReceiptProgress(
    HostCommandReceiptView current,
    HostCommandReceiptView prior,
  ) {
    _requireSameHandle(current.handle, prior.handle);
    if (!current.hostStateVersion.covers(prior.hostStateVersion) ||
        current.updatedAt < prior.updatedAt ||
        _stateRank(current.state) < _stateRank(prior.state) ||
        _phaseRank(current.phase) < _phaseRank(prior.phase) ||
        !hostCommandTargetProgresses(current, prior) ||
        !hostCommandPreservesTerminalOutcome(current, prior) ||
        !hostCommandPreservesSameVersionProjection(current, prior)) {
      throw const NetPilotControlV1Exception(
        'Host command receipt regressed during terminal polling',
      );
    }
  }

  int _stateRank(common.MutationState state) => switch (state) {
        common.MutationState.MUTATION_STATE_RESERVED => 1,
        common.MutationState.MUTATION_STATE_RUNNING => 2,
        common.MutationState.MUTATION_STATE_UNKNOWN => 3,
        common.MutationState.MUTATION_STATE_COMMITTED ||
        common.MutationState.MUTATION_STATE_REJECTED_TERMINAL ||
        common.MutationState.MUTATION_STATE_OUTCOME_EVICTED ||
        common.MutationState.MUTATION_STATE_EXPIRED =>
          4,
        _ => 0,
      };

  int _phaseRank(HostCommandPhaseView phase) => switch (phase) {
        HostCommandPhaseView.preparing => 1,
        HostCommandPhaseView.waitingExternal => 2,
        HostCommandPhaseView.dispatched => 3,
        HostCommandPhaseView.settled => 4,
      };

  static const _hostAuthorityCommandOperations = <common.Operation>{
    common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
    common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
    common.Operation.OPERATION_START_TUNNEL,
    common.Operation.OPERATION_STOP_TUNNEL,
    common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
  };

  static const _payloadDependentCommandOperations = <common.Operation>{
    common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
    common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
    common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
  };

  static const _hostAuthorityCommandStates = <common.MutationState>{
    common.MutationState.MUTATION_STATE_RESERVED,
    common.MutationState.MUTATION_STATE_RUNNING,
    common.MutationState.MUTATION_STATE_UNKNOWN,
  };
}

final class _HostControlTask {
  const _HostControlTask({
    required this.run,
    required this.succeed,
    required this.fail,
  });

  final Future<Object?> Function() run;
  final void Function(Object? value) succeed;
  final void Function(Object error, StackTrace stackTrace) fail;
}
