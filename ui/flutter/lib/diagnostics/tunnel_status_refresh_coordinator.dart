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
    required this.warningOwner,
    required this.currentOperation,
    required this.applyOperation,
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
  final TunnelStatusReadWarning? warningOwner;
  final OperationStateReader? currentOperation;
  final OperationStateApplier? applyOperation;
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
  int? _pollWarningGeneration;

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
    OperationStateReader? currentOperation,
    OperationStateApplier? applyOperation,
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
      warningOwner: currentOperation?.call().tunnelReadWarning,
      currentOperation: currentOperation,
      applyOperation: applyOperation,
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
          // Preserve the exact Host owner and mutation outcome, but do not
          // present the retained point-in-time snapshot as a fresh read. A
          // settled lifecycle has no periodic poll to repair this implicitly.
          final operation = request.currentOperation?.call();
          if (operation != null &&
              operation.tunnelReadWarning == null &&
              request.applyOperation != null) {
            final previousWarningGeneration = _pollWarningGeneration;
            _pollWarningGeneration = request.generation;
            try {
              request.applyOperation!(operation.withTunnelReadWarning(
                TunnelStatusReadWarning(generation: request.generation),
              ));
            } catch (_) {
              _pollWarningGeneration = previousWarningGeneration;
              rethrow;
            }
          }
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
        // Only this accepted read may clear the exact warning it captured.
        // Publication may change business fields or start a newer read; use
        // the current operation without replacing either owner's result.
        if (_accepts(request.generation, request.isActive)) {
          final current = request.currentOperation?.call();
          final warning = current?.tunnelReadWarning;
          if (warning != null &&
              identical(warning, request.warningOwner) &&
              warning.generation == _pollWarningGeneration &&
              request.applyOperation != null) {
            request.applyOperation!(current!.withTunnelReadWarning(null));
            _pollWarningGeneration = null;
          }
        }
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
    void Function(Object error)? onReadFailure,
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
        _pollWarningGeneration = generation;
        onReadFailure?.call(error);
        applyOperation(operationOwner.withTunnelReadWarning(
          TunnelStatusReadWarning(generation: generation),
        ));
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
      // Publication can preserve/change a business error or notice. Clear
      // only the exact read-warning owner, never replace that operation.
      final current = currentOperation();
      final warning = current.tunnelReadWarning;
      if (warning != null &&
          identical(warning, operationOwner.tunnelReadWarning) &&
          warning.generation == _pollWarningGeneration) {
        applyOperation(current.withTunnelReadWarning(null));
        _pollWarningGeneration = null;
      }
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
