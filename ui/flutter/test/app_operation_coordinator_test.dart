import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_coordinator.dart';
import 'package:netpilot/app_operation_state.dart';

void main() {
  test('begin cancels pending notice dismissal and enters busy state', () {
    final timers = <_FakeTimer>[];
    final coordinator = AppOperationCoordinator(
      timerFactory: (duration, callback) {
        final timer = _FakeTimer(callback);
        timers.add(timer);
        return timer;
      },
    );
    var dismissed = 0;

    coordinator.replaceState(
      const UiOperationState.idle()
          .showNotice(const UiMessage(UiMessageKind.routingReloaded)),
    );
    coordinator.scheduleNoticeDismiss(onDismissed: (_) => dismissed++);

    final state = coordinator.begin(busyPhase: 'compile');
    timers.single.fire();

    expect(state.busy, isTrue);
    expect(state.busyPhase, 'compile');
    expect(state.notice, isNull);
    expect(dismissed, 0);
    expect(timers.single.isActive, isFalse);
  });

  test('scheduled notice dismissal clears the current notice once', () {
    final timers = <_FakeTimer>[];
    final coordinator = AppOperationCoordinator(
      timerFactory: (duration, callback) {
        final timer = _FakeTimer(callback);
        timers.add(timer);
        return timer;
      },
    );
    final dismissedStates = <UiOperationState>[];

    coordinator.replaceState(
      const UiOperationState.idle()
          .showNotice(const UiMessage(UiMessageKind.diagnosticsExported)),
    );
    coordinator.scheduleNoticeDismiss(onDismissed: dismissedStates.add);

    timers.single.fire();
    timers.single.fire();

    expect(coordinator.state.notice, isNull);
    expect(dismissedStates, hasLength(1));
    expect(dismissedStates.single.notice, isNull);
  });

  test('rescheduling invalidates the previous dismiss timer', () {
    final timers = <_FakeTimer>[];
    final coordinator = AppOperationCoordinator(
      timerFactory: (duration, callback) {
        final timer = _FakeTimer(callback);
        timers.add(timer);
        return timer;
      },
    );
    var dismissed = 0;

    coordinator.replaceState(
      const UiOperationState.idle().showNotice(UiMessage.text('first')),
    );
    coordinator.scheduleNoticeDismiss(onDismissed: (_) => dismissed++);
    coordinator.replaceState(
      const UiOperationState.idle().showNotice(UiMessage.text('second')),
    );
    coordinator.scheduleNoticeDismiss(onDismissed: (_) => dismissed++);

    timers[0].fire();
    expect(coordinator.state.notice?.detail, 'second');
    expect(dismissed, 0);

    timers[1].fire();
    expect(coordinator.state.notice, isNull);
    expect(dismissed, 1);
  });

  test('old dismiss timer cannot clear a newer persistent notice', () {
    final timers = <_FakeTimer>[];
    final coordinator = AppOperationCoordinator(
      timerFactory: (duration, callback) {
        final timer = _FakeTimer(callback);
        timers.add(timer);
        return timer;
      },
    );
    var dismissed = 0;

    coordinator.replaceState(
      const UiOperationState.idle()
          .showNotice(const UiMessage(UiMessageKind.diagnosticsExported)),
    );
    coordinator.scheduleNoticeDismiss(onDismissed: (_) => dismissed++);
    coordinator.replaceState(
      const UiOperationState.idle()
          .showNotice(const UiMessage(UiMessageKind.runtimeApplyPending)),
    );

    timers.single.fire();

    expect(
      coordinator.state.notice?.kind,
      UiMessageKind.runtimeApplyPending,
    );
    expect(dismissed, 0);
  });

  test('busy changes preserve dismissal for the same notice owner', () {
    final timers = <_FakeTimer>[];
    final coordinator = AppOperationCoordinator(
      timerFactory: (duration, callback) {
        final timer = _FakeTimer(callback);
        timers.add(timer);
        return timer;
      },
    );
    var dismissed = 0;

    coordinator.replaceState(
      const UiOperationState(
        busy: true,
        busyPhase: 'export',
        error: null,
        notice: null,
      ).showNotice(const UiMessage(UiMessageKind.diagnosticsExported)),
    );
    coordinator.scheduleNoticeDismiss(onDismissed: (_) => dismissed++);
    coordinator.replaceState(coordinator.state.complete());

    timers.single.fire();

    expect(coordinator.state.busy, isFalse);
    expect(coordinator.state.notice, isNull);
    expect(dismissed, 1);
  });

  test('manual cancellation prevents a pending dismiss from firing', () {
    final timers = <_FakeTimer>[];
    final coordinator = AppOperationCoordinator(
      timerFactory: (duration, callback) {
        final timer = _FakeTimer(callback);
        timers.add(timer);
        return timer;
      },
    );
    var dismissed = 0;

    coordinator.replaceState(
      const UiOperationState.idle().showNotice(UiMessage.text('persist')),
    );
    coordinator.scheduleNoticeDismiss(onDismissed: (_) => dismissed++);
    coordinator.cancelNoticeDismiss();
    timers.single.fire();

    expect(coordinator.state.notice?.detail, 'persist');
    expect(dismissed, 0);
  });

  test('dispose cancels pending dismiss timers', () {
    final timers = <_FakeTimer>[];
    final coordinator = AppOperationCoordinator(
      timerFactory: (duration, callback) {
        final timer = _FakeTimer(callback);
        timers.add(timer);
        return timer;
      },
    );
    var dismissed = 0;

    coordinator.replaceState(
      const UiOperationState.idle().showNotice(UiMessage.text('done')),
    );
    coordinator.scheduleNoticeDismiss(onDismissed: (_) => dismissed++);
    coordinator.dispose();
    timers.single.fire();

    expect(coordinator.state.notice?.detail, 'done');
    expect(dismissed, 0);
    expect(timers.single.isActive, isFalse);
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
