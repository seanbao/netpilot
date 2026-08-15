import 'dart:async';

import '../bridge/models.dart';

typedef NotificationPermissionStatusLoader = Future<NotificationPermissionView>
    Function();
typedef NotificationPermissionApplier = void Function(
  NotificationPermissionView permission,
);

final class _NotificationPermissionSyncRequest {
  _NotificationPermissionSyncRequest({
    required this.generation,
    required this.loadStatus,
    required this.isActive,
    required this.applyPermission,
  });

  final int generation;
  final NotificationPermissionStatusLoader loadStatus;
  final bool Function() isActive;
  final NotificationPermissionApplier applyPermission;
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

class NotificationPermissionSyncCoordinator {
  bool _inProgress = false;
  int _resultGeneration = 0;
  _NotificationPermissionSyncRequest? _pendingSync;

  bool get inProgress => _inProgress;

  /// Publishes the result of an explicit permission request.
  ///
  /// The request is a newer authority than any observational status read that
  /// was already in flight. Advancing the generation prevents that older read
  /// from overwriting the explicit result when it completes later.
  void applyExplicitResult({
    required NotificationPermissionView permission,
    required NotificationPermissionApplier applyPermission,
  }) {
    _resultGeneration += 1;
    _pendingSync?.complete();
    _pendingSync = null;
    applyPermission(permission);
  }

  Future<void> sync({
    required NotificationPermissionStatusLoader loadStatus,
    required bool Function() isActive,
    required NotificationPermissionApplier applyPermission,
    bool ensureFreshAfterActive = false,
  }) {
    if (!isActive() || (_inProgress && !ensureFreshAfterActive)) {
      return Future<void>.value();
    }
    final request = _NotificationPermissionSyncRequest(
      generation: ++_resultGeneration,
      loadStatus: loadStatus,
      isActive: isActive,
      applyPermission: applyPermission,
    );
    if (_inProgress) {
      _pendingSync?.complete();
      _pendingSync = request;
    } else {
      _startSync(request);
    }
    return request.done;
  }

  void _startSync(_NotificationPermissionSyncRequest request) {
    if (!_accepts(request)) {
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

  Future<void> _runSync(_NotificationPermissionSyncRequest request) async {
    late final NotificationPermissionView permission;
    try {
      permission = await request.loadStatus();
    } catch (_) {
      // Permission preflight is best-effort; start action requests it explicitly.
      return;
    }
    if (!_accepts(request)) {
      return;
    }
    request.applyPermission(permission);
  }

  void _finishSync(
    _NotificationPermissionSyncRequest request, [
    Object? error,
    StackTrace? stackTrace,
  ]) {
    _inProgress = false;
    request.complete(error, stackTrace);
    final pending = _pendingSync;
    _pendingSync = null;
    if (pending != null) {
      _startSync(pending);
    }
  }

  bool _accepts(_NotificationPermissionSyncRequest request) =>
      request.isActive() && request.generation == _resultGeneration;
}
