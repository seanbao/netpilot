import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/tunnel_lifecycle.dart';
import 'package:netpilot/diagnostics/tunnel_status_polling_coordinator.dart';

const _attemptOne = 'session-a:1';
const _requestTimeouts = {
  TunnelStartupTimeoutKind.startRequestDelivery,
  TunnelStartupTimeoutKind.startupSettlement,
};
const _settlementTimeout = {
  TunnelStartupTimeoutKind.startupSettlement,
};

void main() {
  test(
      'background transitions keep leases and startup deadlines with zero poll timers',
      () {
    final timers = <_FakeTimer>[], deadlines = <_FakeTimer>[];
    final polling = TunnelStatusPollingCoordinator(
        periodicTimerFactory: (d, callback) =>
            (timers..add(_FakeTimer(d, callback))).last,
        timerFactory: (d, callback) =>
            (deadlines..add(_FakeTimer(d, callback))).last);
    var polls = 0;
    void start(TunnelStatusPollReason reason) => polling.start(
        reason: reason,
        startupTimeoutKinds: _settlementTimeout,
        startupAttemptKey: _attemptOne,
        snapshot: _resumedStartRequest,
        onPoll: () => polls++,
        onStartupTimeout: (_) {});
    start(TunnelStatusPollReason.tunnelLifecycle);
    polling.setForeground(false);
    start(TunnelStatusPollReason.runtimeApply);
    polling.setForeground(false);
    expect(timers.single.isActive, isFalse);
    expect(deadlines.single.isActive, isTrue);
    timers.single.fire();
    expect(polls, 0);
    polling.setForeground(true);
    polling.setForeground(true);
    expect(timers, hasLength(2));
    expect(polls, 0);
    expect(polling.isPollingFor(TunnelStatusPollReason.runtimeApply), isTrue);
    timers.last.fire();
    expect(polls, 1);
    polling.setForeground(false);
    polling.stop();
    polling.setForeground(true);
    expect(timers, hasLength(2));
    expect(deadlines.single.isActive, isFalse);
    polling.dispose();
  });

  test('starts one poll timer and keeps it across repeated starts', () {
    final periodicTimers = <_FakeTimer>[];
    final coordinator = TunnelStatusPollingCoordinator(
      periodicTimerFactory: (duration, callback) {
        final timer = _FakeTimer(duration, callback);
        periodicTimers.add(timer);
        return timer;
      },
      timerFactory: _fakeTimer,
    );
    var polls = 0;

    for (var index = 0; index < 2; index++) {
      coordinator.start(
        startupTimeoutKinds: const {},
        startupAttemptKey: '',
        snapshot: _resumedStartRequest,
        onPoll: () => polls++,
        onStartupTimeout: (_) {},
      );
    }

    expect(coordinator.isPolling, isTrue);
    expect(periodicTimers, hasLength(1));

    periodicTimers.single.fire();
    expect(polls, 1);
  });

  test('keeps independent 25 second delivery and 135 second settlement timers',
      () {
    final timeoutTimers = <_FakeTimer>[];
    final coordinator = _coordinator(timeoutTimers);
    final fired = <TunnelStartupTimeoutKind>[];

    coordinator.start(
      startupTimeoutKinds: _requestTimeouts,
      startupAttemptKey: _attemptOne,
      snapshot: _resumedStartRequest,
      onPoll: () {},
      onStartupTimeout: fired.add,
    );
    coordinator.start(
      startupTimeoutKinds: _requestTimeouts,
      startupAttemptKey: _attemptOne,
      snapshot: _resumedStartRequest,
      onPoll: () {},
      onStartupTimeout: fired.add,
    );

    expect(timeoutTimers, hasLength(2));
    expect(
      timeoutTimers.map((timer) => timer.duration).toSet(),
      {const Duration(seconds: 25), const Duration(seconds: 135)},
    );
    expect(
      coordinator.hasStartupTimeout(
        TunnelStartupTimeoutKind.startRequestDelivery,
      ),
      isTrue,
    );
    expect(
      coordinator.hasStartupTimeout(
        TunnelStartupTimeoutKind.startupSettlement,
      ),
      isTrue,
    );

    timeoutTimers
        .singleWhere(
          (timer) => timer.duration == const Duration(seconds: 25),
        )
        .fire();

    expect(fired, [TunnelStartupTimeoutKind.startRequestDelivery]);
    expect(coordinator.hasStartTimeout, isFalse);
    expect(
      timeoutTimers
          .singleWhere(
            (timer) => timer.duration == const Duration(seconds: 135),
          )
          .isActive,
      isFalse,
    );
  });

  test('phase progress cancels delivery without resetting settlement deadline',
      () {
    final timeoutTimers = <_FakeTimer>[];
    final coordinator = _coordinator(timeoutTimers);
    var snapshot = _resumedStartRequest();

    coordinator.start(
      startupTimeoutKinds: _requestTimeouts,
      startupAttemptKey: _attemptOne,
      snapshot: () => snapshot,
      onPoll: () {},
      onStartupTimeout: (_) {},
    );
    final delivery = timeoutTimers.singleWhere(
      (timer) => timer.duration == const Duration(seconds: 25),
    );
    final settlement = timeoutTimers.singleWhere(
      (timer) => timer.duration == const Duration(seconds: 135),
    );

    snapshot = const TunnelStatusPollingSnapshot(
      lifecycleState: 'resumed',
      tunnelState: TunnelLifecycleStateView.starting,
      transitionPhase: TunnelTransitionPhaseView.startingRuntime,
    );
    coordinator.start(
      startupTimeoutKinds: _settlementTimeout,
      startupAttemptKey: _attemptOne,
      snapshot: () => snapshot,
      onPoll: () {},
      onStartupTimeout: (_) {},
    );
    snapshot = const TunnelStatusPollingSnapshot(
      lifecycleState: 'resumed',
      tunnelState: TunnelLifecycleStateView.starting,
      transitionPhase: TunnelTransitionPhaseView.idle,
    );
    coordinator.start(
      startupTimeoutKinds: _settlementTimeout,
      startupAttemptKey: _attemptOne,
      snapshot: () => snapshot,
      onPoll: () {},
      onStartupTimeout: (_) {},
    );

    expect(delivery.isActive, isFalse);
    expect(settlement.isActive, isTrue);
    expect(timeoutTimers, hasLength(2));
    expect(
      coordinator.hasStartupTimeout(
        TunnelStartupTimeoutKind.startupSettlement,
      ),
      isTrue,
    );
  });

  test('restored starting idle receives one settlement deadline', () {
    final timeoutTimers = <_FakeTimer>[];
    final coordinator = _coordinator(timeoutTimers);
    var timeouts = 0;
    const snapshot = TunnelStatusPollingSnapshot(
      lifecycleState: 'resumed',
      tunnelState: TunnelLifecycleStateView.starting,
      transitionPhase: TunnelTransitionPhaseView.idle,
    );

    for (var index = 0; index < 4; index++) {
      coordinator.start(
        startupTimeoutKinds: _settlementTimeout,
        startupAttemptKey: _attemptOne,
        snapshot: () => snapshot,
        onPoll: () {},
        onStartupTimeout: (_) => timeouts++,
      );
    }

    expect(timeoutTimers, hasLength(1));
    expect(timeoutTimers.single.duration, const Duration(seconds: 135));
    timeoutTimers.single.fire();
    expect(timeouts, 1);

    coordinator.start(
      startupTimeoutKinds: _settlementTimeout,
      startupAttemptKey: _attemptOne,
      snapshot: () => snapshot,
      onPoll: () {},
      onStartupTimeout: (_) => timeouts++,
    );
    expect(timeoutTimers, hasLength(1));
    expect(timeouts, 1);
  });

  test('background expiry fires immediately after foreground resume', () {
    final timeoutTimers = <_FakeTimer>[];
    final coordinator = _coordinator(timeoutTimers);
    var snapshot = const TunnelStatusPollingSnapshot(
      lifecycleState: 'paused',
      tunnelState: TunnelLifecycleStateView.starting,
      transitionPhase: TunnelTransitionPhaseView.idle,
    );
    final fired = <TunnelStartupTimeoutKind>[];

    coordinator.start(
      startupTimeoutKinds: _settlementTimeout,
      startupAttemptKey: _attemptOne,
      snapshot: () => snapshot,
      onPoll: () {},
      onStartupTimeout: fired.add,
    );
    timeoutTimers.single.fire();
    expect(fired, isEmpty);

    snapshot = const TunnelStatusPollingSnapshot(
      lifecycleState: 'resumed',
      tunnelState: TunnelLifecycleStateView.starting,
      transitionPhase: TunnelTransitionPhaseView.idle,
    );
    coordinator.start(
      startupTimeoutKinds: _settlementTimeout,
      startupAttemptKey: _attemptOne,
      snapshot: () => snapshot,
      onPoll: () {},
      onStartupTimeout: fired.add,
    );

    expect(fired, [TunnelStartupTimeoutKind.startupSettlement]);
  });

  test(
      'authorization wait cancels settlement and a new attempt gets a deadline',
      () {
    final timeoutTimers = <_FakeTimer>[];
    final coordinator = _coordinator(timeoutTimers);

    coordinator.start(
      startupTimeoutKinds: _settlementTimeout,
      startupAttemptKey: _attemptOne,
      snapshot: _resumedStartRequest,
      onPoll: () {},
      onStartupTimeout: (_) {},
    );
    coordinator.start(
      startupTimeoutKinds: const {},
      startupAttemptKey: _attemptOne,
      snapshot: _resumedAuthorizationWait,
      onPoll: () {},
      onStartupTimeout: (_) {},
    );
    expect(timeoutTimers.single.isActive, isFalse);

    coordinator.start(
      startupTimeoutKinds: _settlementTimeout,
      startupAttemptKey: 'session-b:2',
      snapshot: _resumedStartRequest,
      onPoll: () {},
      onStartupTimeout: (_) {},
    );
    expect(timeoutTimers, hasLength(2));
    expect(timeoutTimers.last.isActive, isTrue);
  });

  test('stop and dispose cancel poll and timeout timers', () {
    final periodicTimers = <_FakeTimer>[];
    final timeoutTimers = <_FakeTimer>[];
    final coordinator = TunnelStatusPollingCoordinator(
      periodicTimerFactory: (duration, callback) {
        final timer = _FakeTimer(duration, callback);
        periodicTimers.add(timer);
        return timer;
      },
      timerFactory: (duration, callback) {
        final timer = _FakeTimer(duration, callback);
        timeoutTimers.add(timer);
        return timer;
      },
    );

    coordinator.start(
      startupTimeoutKinds: _settlementTimeout,
      startupAttemptKey: _attemptOne,
      snapshot: _resumedStartRequest,
      onPoll: () {},
      onStartupTimeout: (_) {},
    );
    coordinator.stop();

    expect(coordinator.isPolling, isFalse);
    expect(coordinator.hasStartTimeout, isFalse);
    expect(periodicTimers.single.isActive, isFalse);
    expect(timeoutTimers.single.isActive, isFalse);

    coordinator.start(
      startupTimeoutKinds: _settlementTimeout,
      startupAttemptKey: 'session-b:2',
      snapshot: _resumedStartRequest,
      onPoll: () {},
      onStartupTimeout: (_) {},
    );
    coordinator.dispose();
    expect(periodicTimers.last.isActive, isFalse);
    expect(timeoutTimers.last.isActive, isFalse);
  });

  test('runtime apply lease does not cancel lifecycle settlement timeout', () {
    final periodicTimers = <_FakeTimer>[];
    final timeoutTimers = <_FakeTimer>[];
    final coordinator = TunnelStatusPollingCoordinator(
      periodicTimerFactory: (duration, callback) {
        final timer = _FakeTimer(duration, callback);
        periodicTimers.add(timer);
        return timer;
      },
      timerFactory: (duration, callback) {
        final timer = _FakeTimer(duration, callback);
        timeoutTimers.add(timer);
        return timer;
      },
    );

    coordinator.start(
      startupTimeoutKinds: _settlementTimeout,
      startupAttemptKey: _attemptOne,
      snapshot: _resumedStartRequest,
      onPoll: () {},
      onStartupTimeout: (_) {},
    );
    coordinator.start(
      reason: TunnelStatusPollReason.runtimeApply,
      startupTimeoutKinds: const {},
      startupAttemptKey: '',
      snapshot: _resumedStartRequest,
      onPoll: () {},
      onStartupTimeout: (_) {},
    );

    coordinator.stop(reason: TunnelStatusPollReason.runtimeApply);
    expect(coordinator.isPolling, isTrue);
    expect(timeoutTimers.single.isActive, isTrue);

    coordinator.stop(reason: TunnelStatusPollReason.tunnelLifecycle);
    expect(coordinator.isPolling, isFalse);
    expect(timeoutTimers.single.isActive, isFalse);
  });
}

TunnelStatusPollingCoordinator _coordinator(List<_FakeTimer> timeoutTimers) {
  return TunnelStatusPollingCoordinator(
    periodicTimerFactory: (duration, callback) =>
        _FakeTimer(duration, callback),
    timerFactory: (duration, callback) {
      final timer = _FakeTimer(duration, callback);
      timeoutTimers.add(timer);
      return timer;
    },
  );
}

_FakeTimer _fakeTimer(Duration duration, void Function() callback) =>
    _FakeTimer(duration, callback);

TunnelStatusPollingSnapshot _resumedStartRequest() {
  return const TunnelStatusPollingSnapshot(
    lifecycleState: 'resumed',
    tunnelState: TunnelLifecycleStateView.starting,
    transitionPhase: TunnelTransitionPhaseView.requestingHostRuntime,
  );
}

TunnelStatusPollingSnapshot _resumedAuthorizationWait() {
  return const TunnelStatusPollingSnapshot(
    lifecycleState: 'resumed',
    tunnelState: TunnelLifecycleStateView.awaitingAuthorization,
    transitionPhase: TunnelTransitionPhaseView.awaitingAuthorization,
  );
}

class _FakeTimer implements Timer {
  _FakeTimer(this.duration, this._callback);

  final Duration duration;
  final void Function() _callback;
  bool _active = true;

  void fire() {
    if (!_active) {
      return;
    }
    _active = false;
    _callback();
  }

  @override
  void cancel() {
    _active = false;
  }

  @override
  bool get isActive => _active;

  @override
  int get tick => 0;
}
