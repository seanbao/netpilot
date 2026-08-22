import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/runtime_refresh_coordinator.dart';

void main() {
  test('starts one periodic refresh timer', () {
    final timers = <_FakeTimer>[];
    final coordinator = RuntimeRefreshCoordinator(
      periodicTimerFactory: (interval, callback) {
        final timer = _FakeTimer(callback);
        timers.add(timer);
        return timer;
      },
    );
    var refreshes = 0;

    coordinator.startPeriodic(onRefresh: () => refreshes++);
    coordinator.startPeriodic(onRefresh: () => refreshes++);

    expect(coordinator.isPeriodicActive, isTrue);
    expect(timers, hasLength(1));

    timers.single.fire();
    expect(refreshes, 1);
  });

  test('begin follows runtime refresh gating and records in-progress state',
      () {
    final coordinator = RuntimeRefreshCoordinator();

    final hidden = coordinator.begin(
      hasProfile: true,
      force: false,
      full: false,
      lifecycleState: 'resumed',
      tabIndex: 0,
      tunnelState: TunnelLifecycleStateView.running,
    );
    expect(hidden.shouldStart, isFalse);
    expect(coordinator.inProgress, isFalse);

    final started = coordinator.begin(
      hasProfile: true,
      force: true,
      full: false,
      lifecycleState: 'paused',
      tabIndex: 0,
      tunnelState: TunnelLifecycleStateView.stopped,
    );
    expect(started.shouldStart, isTrue);
    expect(started.notifyUi, isTrue);
    expect(coordinator.inProgress, isTrue);

    final duplicate = coordinator.begin(
      hasProfile: true,
      force: true,
      full: false,
      lifecycleState: 'paused',
      tabIndex: 0,
      tunnelState: TunnelLifecycleStateView.stopped,
    );
    expect(duplicate.shouldStart, isFalse);
    expect(coordinator.inProgress, isTrue);
  });

  test('full request queues an upgrade and supersedes an active preview', () {
    final coordinator = RuntimeRefreshCoordinator();
    final preview = coordinator.begin(
      hasProfile: true,
      force: true,
      full: false,
      lifecycleState: 'resumed',
      tabIndex: 2,
      tunnelState: TunnelLifecycleStateView.running,
    );

    expect(preview.shouldStart, isTrue);
    expect(coordinator.activeFull, isFalse);
    expect(coordinator.shouldApplyResult(full: false), isTrue);

    final full = coordinator.begin(
      hasProfile: true,
      force: true,
      full: true,
      lifecycleState: 'resumed',
      tabIndex: 2,
      tunnelState: TunnelLifecycleStateView.running,
    );

    expect(full.shouldStart, isFalse);
    expect(coordinator.fullUpgradePending, isTrue);
    expect(coordinator.shouldApplyResult(full: false), isFalse);
    expect(coordinator.shouldApplyResult(full: true), isTrue);

    coordinator.finish(force: true);
    expect(coordinator.inProgress, isFalse);
    expect(coordinator.fullUpgradePending, isFalse);

    final upgraded = coordinator.begin(
      hasProfile: true,
      force: true,
      full: true,
      lifecycleState: 'resumed',
      tabIndex: 2,
      tunnelState: TunnelLifecycleStateView.running,
    );
    expect(upgraded.shouldStart, isTrue);
    expect(coordinator.activeFull, isTrue);
  });

  test('finish clears in-progress and preserves forced repaint semantics', () {
    final coordinator = RuntimeRefreshCoordinator();
    coordinator.begin(
      hasProfile: true,
      force: true,
      full: false,
      lifecycleState: 'paused',
      tabIndex: 0,
      tunnelState: TunnelLifecycleStateView.stopped,
    );

    final update = coordinator.finish(force: true);

    expect(update.inProgress, isFalse);
    expect(update.notifyUi, isTrue);
    expect(coordinator.inProgress, isFalse);
  });

  test('dispose cancels the periodic timer', () {
    final timers = <_FakeTimer>[];
    final coordinator = RuntimeRefreshCoordinator(
      periodicTimerFactory: (interval, callback) {
        final timer = _FakeTimer(callback);
        timers.add(timer);
        return timer;
      },
    );
    var refreshes = 0;

    coordinator.startPeriodic(onRefresh: () => refreshes++);
    coordinator.dispose();
    timers.single.fire();

    expect(coordinator.isPeriodicActive, isFalse);
    expect(timers.single.isActive, isFalse);
    expect(refreshes, 0);
  });

  test('background suspends UI polling and resume rejects old callbacks', () {
    final timers = <_FakeTimer>[];
    final coordinator = RuntimeRefreshCoordinator(
      periodicTimerFactory: (_, callback) {
        final timer = _FakeTimer(callback);
        timers.add(timer);
        return timer;
      },
    );
    var refreshes = 0;
    coordinator.startPeriodic(onRefresh: () => refreshes++);
    timers.single.fire();
    expect(refreshes, 1);

    for (final state in ['inactive', 'hidden', 'paused', 'detached']) {
      coordinator.handleLifecycle(state);
      expect(coordinator.isPeriodicActive, isFalse);
      expect(timers.single.isActive, isFalse);
      timers.single.fireAlreadyQueued();
    }
    expect(refreshes, 1);

    coordinator.handleLifecycle('resumed');
    coordinator.handleLifecycle('resumed');
    expect(timers, hasLength(2));
    timers.first.fireAlreadyQueued();
    expect(refreshes, 1);
    timers.last.fire();
    expect(refreshes, 2);

    coordinator.dispose();
    timers.last.fireAlreadyQueued();
    coordinator.handleLifecycle('resumed');
    coordinator.startPeriodic(onRefresh: () => refreshes++);
    expect(coordinator.isPeriodicActive, isFalse);
    expect(timers, hasLength(2));
    expect(refreshes, 2);
  });

  test('start while background waits for resume without cancelling work', () {
    final timers = <_FakeTimer>[];
    final coordinator = RuntimeRefreshCoordinator(
      periodicTimerFactory: (_, callback) {
        final timer = _FakeTimer(callback);
        timers.add(timer);
        return timer;
      },
    );
    coordinator.begin(
      hasProfile: true,
      force: true,
      full: true,
      lifecycleState: 'resumed',
      tabIndex: 2,
      tunnelState: TunnelLifecycleStateView.running,
    );
    coordinator.handleLifecycle('paused');
    coordinator.startPeriodic(onRefresh: () {});
    expect(timers, isEmpty);
    expect(coordinator.inProgress, isTrue);
    expect(coordinator.activeFull, isTrue);
    expect(coordinator.shouldApplyResult(full: true), isTrue);

    coordinator.finish(force: true);
    coordinator.handleLifecycle('resumed');
    expect(timers, hasLength(1));
    expect(coordinator.inProgress, isFalse);
    coordinator.dispose();
  });
}

class _FakeTimer implements Timer {
  _FakeTimer(this._callback);

  final void Function() _callback;
  bool _active = true;

  void fire() {
    if (!_active) {
      return;
    }
    _callback();
  }

  void fireAlreadyQueued() => _callback();

  @override
  void cancel() {
    _active = false;
  }

  @override
  bool get isActive => _active;

  @override
  int get tick => 0;
}
