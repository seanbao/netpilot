import 'dart:async';

import '../bridge/models.dart';
import 'runtime_refresh_state.dart';

typedef RuntimeRefreshPeriodicTimerFactory = Timer Function(
  Duration interval,
  void Function() callback,
);

class RuntimeRefreshCoordinator {
  RuntimeRefreshCoordinator({
    Duration refreshInterval = const Duration(seconds: 5),
    RuntimeRefreshPeriodicTimerFactory? periodicTimerFactory,
  })  : _refreshInterval = refreshInterval,
        _periodicTimerFactory = periodicTimerFactory ??
            ((interval, callback) =>
                Timer.periodic(interval, (_) => callback()));

  final Duration _refreshInterval;
  final RuntimeRefreshPeriodicTimerFactory _periodicTimerFactory;

  Timer? _periodicTimer;
  void Function()? _onPeriodicRefresh;
  bool _foreground = true;
  bool _disposed = false;
  int _periodicGeneration = 0;
  bool _inProgress = false;
  bool _activeFull = false;
  bool _fullUpgradePending = false;

  bool get inProgress => _inProgress;

  bool get activeFull => _activeFull;

  bool get fullUpgradePending => _fullUpgradePending;

  bool get isPeriodicActive => _periodicTimer != null;

  void startPeriodic({required void Function() onRefresh}) {
    if (_disposed) return;
    _onPeriodicRefresh ??= onRefresh;
    _syncPeriodicTimer();
  }

  void handleLifecycle(String state) {
    if (_disposed) return;
    _foreground = state == 'resumed';
    _syncPeriodicTimer();
  }

  void _syncPeriodicTimer() {
    if (!_foreground) {
      _cancelPeriodicTimer();
      return;
    }
    final onRefresh = _onPeriodicRefresh;
    if (_periodicTimer != null || onRefresh == null) return;
    final generation = ++_periodicGeneration;
    _periodicTimer = _periodicTimerFactory(_refreshInterval, () {
      if (!_disposed && _foreground && generation == _periodicGeneration) {
        onRefresh();
      }
    });
  }

  void _cancelPeriodicTimer() {
    _periodicGeneration++;
    _periodicTimer?.cancel();
    _periodicTimer = null;
  }

  RuntimeRefreshStartUpdate begin({
    required bool hasProfile,
    required bool force,
    required bool full,
    required String lifecycleState,
    required int tabIndex,
    required TunnelLifecycleStateView tunnelState,
  }) {
    if (_inProgress && hasProfile && full && !_activeFull) {
      _fullUpgradePending = true;
    }
    final update = runtimeRefreshStartUpdate(
      hasProfile: hasProfile,
      currentInProgress: _inProgress,
      force: force,
      lifecycleState: lifecycleState,
      tabIndex: tabIndex,
      tunnelState: tunnelState,
    );
    _inProgress = update.inProgress;
    if (update.shouldStart) {
      _activeFull = full;
      _fullUpgradePending = false;
    }
    return update;
  }

  bool shouldApplyResult({required bool full}) => full || !_fullUpgradePending;

  RuntimeRefreshFinishedUpdate finish({required bool force}) {
    final update = runtimeRefreshFinishedUpdate(force: force);
    _inProgress = update.inProgress;
    _activeFull = false;
    _fullUpgradePending = false;
    return update;
  }

  void dispose() {
    _disposed = true;
    _onPeriodicRefresh = null;
    _cancelPeriodicTimer();
  }
}
