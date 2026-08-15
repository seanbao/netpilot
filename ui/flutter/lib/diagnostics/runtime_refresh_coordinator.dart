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
  bool _inProgress = false;
  bool _activeFull = false;
  bool _fullUpgradePending = false;

  bool get inProgress => _inProgress;

  bool get activeFull => _activeFull;

  bool get fullUpgradePending => _fullUpgradePending;

  bool get isPeriodicActive => _periodicTimer != null;

  void startPeriodic({required void Function() onRefresh}) {
    _periodicTimer ??= _periodicTimerFactory(_refreshInterval, onRefresh);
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
    _periodicTimer?.cancel();
    _periodicTimer = null;
  }
}
