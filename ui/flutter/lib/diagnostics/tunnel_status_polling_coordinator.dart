import 'dart:async';

import '../bridge/models.dart';
import 'tunnel_lifecycle.dart';

typedef TunnelStatusTimerFactory = Timer Function(
  Duration duration,
  void Function() callback,
);

typedef TunnelStatusPeriodicTimerFactory = Timer Function(
  Duration interval,
  void Function() callback,
);

enum TunnelStatusPollReason { tunnelLifecycle, runtimeApply }

class TunnelStatusPollingSnapshot {
  const TunnelStatusPollingSnapshot({
    required this.lifecycleState,
    required this.tunnelState,
    required this.transitionPhase,
  });

  final String lifecycleState;
  final TunnelLifecycleStateView tunnelState;
  final TunnelTransitionPhaseView transitionPhase;
}

class TunnelStatusPollingCoordinator {
  TunnelStatusPollingCoordinator({
    Duration pollInterval = const Duration(seconds: 1),
    Duration startRequestDeliveryTimeout = const Duration(seconds: 25),
    Duration startupSettlementTimeout = const Duration(seconds: 135),
    TunnelStatusTimerFactory? timerFactory,
    TunnelStatusPeriodicTimerFactory? periodicTimerFactory,
  })  : _pollInterval = pollInterval,
        _startRequestDeliveryTimeout = startRequestDeliveryTimeout,
        _startupSettlementTimeout = startupSettlementTimeout,
        _timerFactory =
            timerFactory ?? ((duration, callback) => Timer(duration, callback)),
        _periodicTimerFactory = periodicTimerFactory ??
            ((interval, callback) =>
                Timer.periodic(interval, (_) => callback()));

  final Duration _pollInterval;
  final Duration _startRequestDeliveryTimeout;
  final Duration _startupSettlementTimeout;
  final TunnelStatusTimerFactory _timerFactory;
  final TunnelStatusPeriodicTimerFactory _periodicTimerFactory;

  Timer? _pollTimer;
  void Function()? _onPoll;
  bool _foreground = true;
  final Map<TunnelStartupTimeoutKind, Timer> _startupTimeoutTimers = {};
  final Set<TunnelStartupTimeoutKind> _expiredStartupTimeouts = {};
  Set<TunnelStartupTimeoutKind> _enabledStartupTimeouts = const {};
  String _startupAttemptKey = '';
  String _timedOutStartupAttemptKey = '';
  TunnelStatusPollingSnapshot Function()? _snapshot;
  void Function(TunnelStartupTimeoutKind kind)? _onStartupTimeout;
  final Set<TunnelStatusPollReason> _reasons = {};

  bool get isPolling => _pollTimer != null;

  bool get hasStartTimeout => _startupTimeoutTimers.isNotEmpty;

  bool hasStartupTimeout(TunnelStartupTimeoutKind kind) =>
      _startupTimeoutTimers.containsKey(kind);

  bool isPollingFor(TunnelStatusPollReason reason) => _reasons.contains(reason);

  void setForeground(bool foreground) {
    _foreground = foreground;
    _syncPollTimer();
  }

  void _syncPollTimer() {
    final callback = _onPoll;
    if (_foreground && callback != null) {
      _pollTimer ??= _periodicTimerFactory(_pollInterval, callback);
    } else {
      _pollTimer?.cancel();
      _pollTimer = null;
    }
  }

  void start({
    TunnelStatusPollReason reason = TunnelStatusPollReason.tunnelLifecycle,
    required Set<TunnelStartupTimeoutKind> startupTimeoutKinds,
    required String startupAttemptKey,
    required TunnelStatusPollingSnapshot Function() snapshot,
    required void Function() onPoll,
    required void Function(TunnelStartupTimeoutKind kind) onStartupTimeout,
  }) {
    _reasons.add(reason);
    _onPoll ??= onPoll;
    _syncPollTimer();
    if (reason != TunnelStatusPollReason.tunnelLifecycle) {
      return;
    }
    _snapshot = snapshot;
    _onStartupTimeout = onStartupTimeout;
    _syncStartupTimeouts(
      startupTimeoutKinds: startupTimeoutKinds,
      startupAttemptKey: startupAttemptKey,
    );
  }

  void stop({TunnelStatusPollReason? reason}) {
    if (reason == null) {
      _reasons.clear();
      _cancelStartupTimeouts();
    } else {
      _reasons.remove(reason);
      if (reason == TunnelStatusPollReason.tunnelLifecycle) {
        _cancelStartupTimeouts();
      }
    }
    if (_reasons.isNotEmpty) {
      return;
    }
    _onPoll = null;
    _syncPollTimer();
  }

  void dispose() {
    stop();
    _timedOutStartupAttemptKey = '';
  }

  void _syncStartupTimeouts({
    required Set<TunnelStartupTimeoutKind> startupTimeoutKinds,
    required String startupAttemptKey,
  }) {
    if (startupTimeoutKinds.isNotEmpty && startupAttemptKey.isEmpty) {
      throw ArgumentError(
        'startup timeout kinds require a durable startup attempt key',
      );
    }
    if (startupAttemptKey != _startupAttemptKey) {
      _cancelStartupTimeouts();
      _startupAttemptKey = startupAttemptKey;
      if (_timedOutStartupAttemptKey != startupAttemptKey) {
        _timedOutStartupAttemptKey = '';
      }
    }
    _enabledStartupTimeouts = Set.unmodifiable(startupTimeoutKinds);

    for (final kind in TunnelStartupTimeoutKind.values) {
      if (!startupTimeoutKinds.contains(kind)) {
        _startupTimeoutTimers.remove(kind)?.cancel();
        _expiredStartupTimeouts.remove(kind);
      }
    }
    if (_timedOutStartupAttemptKey == startupAttemptKey) {
      return;
    }
    for (final kind in startupTimeoutKinds) {
      if (_expiredStartupTimeouts.contains(kind)) {
        _fireExpiredStartupTimeout(kind);
        if (_timedOutStartupAttemptKey == startupAttemptKey) {
          return;
        }
        continue;
      }
      _startupTimeoutTimers.putIfAbsent(
        kind,
        () => _timerFactory(_timeoutFor(kind), () {
          _startupTimeoutTimers.remove(kind);
          if (!_enabledStartupTimeouts.contains(kind)) {
            return;
          }
          _expiredStartupTimeouts.add(kind);
          _fireExpiredStartupTimeout(kind);
        }),
      );
    }
  }

  Duration _timeoutFor(TunnelStartupTimeoutKind kind) => switch (kind) {
        TunnelStartupTimeoutKind.startRequestDelivery =>
          _startRequestDeliveryTimeout,
        TunnelStartupTimeoutKind.startupSettlement => _startupSettlementTimeout,
      };

  void _fireExpiredStartupTimeout(TunnelStartupTimeoutKind kind) {
    final snapshot = _snapshot;
    final onStartupTimeout = _onStartupTimeout;
    if (snapshot == null || onStartupTimeout == null) {
      return;
    }
    final current = snapshot();
    if (!shouldFireTunnelStartupTimeout(
      kind: kind,
      lifecycleState: current.lifecycleState,
      tunnelState: current.tunnelState,
      transitionPhase: current.transitionPhase,
    )) {
      return;
    }
    _timedOutStartupAttemptKey = _startupAttemptKey;
    _cancelStartupTimeouts();
    onStartupTimeout(kind);
  }

  void _cancelStartupTimeouts() {
    for (final timer in _startupTimeoutTimers.values) {
      timer.cancel();
    }
    _startupTimeoutTimers.clear();
    _expiredStartupTimeouts.clear();
    _enabledStartupTimeouts = const {};
  }
}
