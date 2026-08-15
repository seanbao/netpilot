import 'dart:async';

import '../app_operation_state.dart';
import '../bridge/models.dart';
import 'tunnel_action_state.dart';

const _activeLifecycleState = 'resumed';
const tunnelStartBusyPhase = 'start_tunnel';
const tunnelAuthoritySyncBusyPhase = 'tunnel_authority_sync';

typedef TunnelStatusFetcher = Future<TunnelStatusView> Function();
typedef TunnelStatusReader = TunnelStatusView Function();
typedef TunnelStatusUpdateApplier = void Function(
  TunnelActionStateUpdate update,
);
typedef OperationStateReader = UiOperationState Function();
typedef OperationStateApplier = void Function(UiOperationState operation);
typedef TunnelStatusRefreshDelay = Future<void> Function(Duration duration);
typedef TunnelAuthoritySyncStarted = void Function();
typedef TunnelAuthorityFailureApplier = void Function(
  Object error, {
  required bool willRetry,
});

final class _TunnelStatusSyncRequest {
  _TunnelStatusSyncRequest({
    required this.generation,
    required this.hadAuthority,
    required this.statusOwner,
    required this.fetchStatus,
    required this.isActive,
    required this.currentStatus,
    required this.applyStatusUpdate,
    required this.applyAuthoritySyncStarted,
    required this.applyAuthorityFailure,
  });

  final int generation;
  final bool hadAuthority;
  final TunnelStatusView statusOwner;
  final TunnelStatusFetcher fetchStatus;
  final bool Function() isActive;
  final TunnelStatusReader currentStatus;
  final TunnelStatusUpdateApplier applyStatusUpdate;
  final TunnelAuthoritySyncStarted? applyAuthoritySyncStarted;
  final TunnelAuthorityFailureApplier? applyAuthorityFailure;
  final Completer<void> _completion = Completer<void>();

  Future<void> get done => _completion.future;

  void complete([Object? error, StackTrace? stackTrace]) {
    if (_completion.isCompleted) {
      return;
    }
    if (error == null) {
      _completion.complete();
    } else {
      _completion.completeError(error, stackTrace);
    }
  }
}

enum TunnelAuthoritySyncState {
  unknown,
  syncing,
  retrying,
  failed,
  ready,
}

class TunnelStatusRefreshCoordinator {
  TunnelStatusRefreshCoordinator({
    List<Duration> initialRetryBackoff = const [
      Duration(milliseconds: 100),
      Duration(milliseconds: 300),
    ],
    TunnelStatusRefreshDelay? delay,
  })  : _initialRetryBackoff = List<Duration>.unmodifiable(initialRetryBackoff),
        _delay = delay ?? Future<void>.delayed {
    if (initialRetryBackoff.any((duration) => duration <= Duration.zero)) {
      throw ArgumentError('initial authority retry delays must be positive');
    }
  }

  final List<Duration> _initialRetryBackoff;
  final TunnelStatusRefreshDelay _delay;

  bool _inProgress = false;
  bool _disposed = false;
  int _generation = 0;
  _TunnelStatusSyncRequest? _pendingSync;
  TunnelAuthoritySyncState _authorityState = TunnelAuthoritySyncState.unknown;
  Object? _lastAuthorityError;

  bool get inProgress => _inProgress;
  TunnelAuthoritySyncState get authorityState => _authorityState;
  Object? get lastAuthorityError => _lastAuthorityError;
  bool get hasAuthority => _authorityState == TunnelAuthoritySyncState.ready;
  bool get mutationBlocked => !hasAuthority;

  Future<void> sync({
    required TunnelStatusFetcher fetchStatus,
    required bool Function() isActive,
    required TunnelStatusReader currentStatus,
    required TunnelStatusUpdateApplier applyStatusUpdate,
    bool ensureFreshAfterActive = false,
    TunnelAuthoritySyncStarted? applyAuthoritySyncStarted,
    TunnelAuthorityFailureApplier? applyAuthorityFailure,
  }) {
    if (_disposed || !isActive() || (_inProgress && !ensureFreshAfterActive)) {
      return Future<void>.value();
    }
    final request = _TunnelStatusSyncRequest(
      generation: ++_generation,
      hadAuthority: hasAuthority,
      statusOwner: currentStatus(),
      fetchStatus: fetchStatus,
      isActive: isActive,
      currentStatus: currentStatus,
      applyStatusUpdate: applyStatusUpdate,
      applyAuthoritySyncStarted: applyAuthoritySyncStarted,
      applyAuthorityFailure: applyAuthorityFailure,
    );
    if (_inProgress) {
      _pendingSync?.complete();
      _pendingSync = request;
    } else {
      _startSync(request);
    }
    return request.done;
  }

  void _startSync(_TunnelStatusSyncRequest request) {
    if (!_accepts(request.generation, request.isActive)) {
      request.complete();
      return;
    }
    _inProgress = true;
    unawaited(
      _runSync(request).then<void>(
        (_) => _finishSync(request),
        onError: (Object error, StackTrace stackTrace) {
          _finishSync(request, error, stackTrace);
        },
      ),
    );
  }

  Future<void> _runSync(_TunnelStatusSyncRequest request) async {
    if (!request.hadAuthority) {
      _authorityState = TunnelAuthoritySyncState.syncing;
      request.applyAuthoritySyncStarted?.call();
    }
    final attempts = request.hadAuthority ? 1 : _initialRetryBackoff.length + 1;
    for (var attempt = 0; attempt < attempts; attempt += 1) {
      late final TunnelStatusView status;
      try {
        status = await request.fetchStatus();
      } catch (error) {
        if (!_accepts(request.generation, request.isActive) ||
            !identical(request.currentStatus(), request.statusOwner)) {
          return;
        }
        if (request.hadAuthority) {
          // Once authority has been established, a later best-effort sync
          // failure cannot erase the last coherent Host observation.
          return;
        }
        final willRetry = attempt < _initialRetryBackoff.length;
        _lastAuthorityError = error;
        _authorityState = willRetry
            ? TunnelAuthoritySyncState.retrying
            : TunnelAuthoritySyncState.failed;
        request.applyAuthorityFailure?.call(error, willRetry: willRetry);
        if (!willRetry) {
          return;
        }
        await _delay(_initialRetryBackoff[attempt]);
        if (!_accepts(request.generation, request.isActive) ||
            !identical(request.currentStatus(), request.statusOwner)) {
          return;
        }
        _authorityState = TunnelAuthoritySyncState.syncing;
        continue;
      }
      if (!_accepts(request.generation, request.isActive) ||
          !identical(request.currentStatus(), request.statusOwner)) {
        return;
      }
      final previousAuthorityState = _authorityState;
      final previousAuthorityError = _lastAuthorityError;
      _authorityState = TunnelAuthoritySyncState.ready;
      _lastAuthorityError = null;
      try {
        request.applyStatusUpdate(tunnelStatusRefreshUpdate(status));
      } catch (_) {
        // Publication is not Host I/O. Preserve fail-closed authority state,
        // then let the exact callback failure reach its caller unchanged.
        _authorityState = previousAuthorityState;
        _lastAuthorityError = previousAuthorityError;
        rethrow;
      }
      return;
    }
  }

  void _finishSync(
    _TunnelStatusSyncRequest request, [
    Object? error,
    StackTrace? stackTrace,
  ]) {
    _inProgress = false;
    request.complete(error, stackTrace);
    _startPendingSync();
  }

  void _startPendingSync() {
    final pending = _pendingSync;
    _pendingSync = null;
    if (pending != null) {
      _startSync(pending);
    }
  }

  Future<void> poll({
    required String lifecycleState,
    required TunnelStatusFetcher fetchStatus,
    required bool Function() isActive,
    required TunnelStatusReader currentStatus,
    required OperationStateReader currentOperation,
    required TunnelStatusUpdateApplier applyStatusUpdate,
    required OperationStateApplier applyOperation,
    required void Function() stopPolling,
  }) async {
    if (_disposed || _inProgress || lifecycleState != _activeLifecycleState) {
      return;
    }
    final generation = ++_generation;
    final statusOwner = currentStatus();
    final operationOwner = currentOperation();
    _inProgress = true;
    try {
      late final TunnelStatusView status;
      try {
        status = await fetchStatus();
      } catch (error) {
        if (!_accepts(generation, isActive) ||
            !identical(currentStatus(), statusOwner) ||
            !identical(currentOperation(), operationOwner)) {
          return;
        }
        var failed = operationOwner.showBridgeError(error);
        if (operationOwner.busy &&
            operationOwner.busyPhase == tunnelStartBusyPhase) {
          failed = failed.complete();
        }
        applyOperation(failed);
        // A typed status read can fail transiently while either the tunnel
        // lifecycle or a committed runtime apply is still pending. The owner
        // decides when each polling reason is terminal.
        return;
      }
      if (!_accepts(generation, isActive) ||
          !identical(currentStatus(), statusOwner)) {
        return;
      }
      applyStatusUpdate(tunnelStatusRefreshUpdate(status));
    } finally {
      _inProgress = false;
      _startPendingSync();
    }
  }

  void dispose() {
    if (_disposed) {
      return;
    }
    _disposed = true;
    _generation += 1;
    _pendingSync?.complete();
    _pendingSync = null;
  }

  bool _accepts(int generation, bool Function() isActive) {
    return !_disposed && generation == _generation && isActive();
  }
}
