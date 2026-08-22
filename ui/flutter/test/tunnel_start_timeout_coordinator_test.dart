import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/tunnel_action_state.dart';
import 'package:netpilot/diagnostics/tunnel_start_timeout_coordinator.dart';

import 'support/tunnel_status_fixtures.dart';

void expectUnconfirmedStartupMessage(UiOperationState operation) {
  expect(operation.error?.kind, UiMessageKind.startupSettlementTimeout);
  for (final language in AppLanguage.values) {
    final t = AppStrings(language);
    final message = operation.error!.text(t);
    expect(message, contains('135'));
    expect(message, contains(t.isZh ? '请先核对当前状态' : 'Check the current status'));
    expect(message,
        contains(t.isZh ? '不要重复连接' : 'do not start another connection'));
    expect(message, isNot(contains(t.isZh ? '已停止' : 'was stopped')));
    expect(message, isNot(contains(t.isZh ? '请重试' : 'Retry')));
  }
}

void main() {
  test(
      'stops polling, shows selected timeout error, and applies stopped status',
      () async {
    final coordinator = TunnelStartTimeoutCoordinator();
    var stoppedPolling = false;
    UiOperationState operation = const UiOperationState.idle();
    TunnelActionStateUpdate? statusUpdate;

    await coordinator.handle(
      isActive: () => true,
      stopPolling: () => stoppedPolling = true,
      stopTunnel: () async {
        expect(coordinator.inProgress, isTrue);
        return tunnelStatusFixture(state: TunnelLifecycleStateView.stopped);
      },
      loadStatus: () async => throw StateError('not used'),
      currentStatus: () => statusUpdate?.status ?? TunnelStatusView.stopped(),
      resumePolling: () {},
      currentOperation: () => operation,
      applyOperation: (value) => operation = value,
      applyStatusUpdate: (value) => statusUpdate = value,
      timeoutMessage: const UiMessage(UiMessageKind.startupSettlementTimeout),
    );

    expect(stoppedPolling, isTrue);
    expect(
      operation.error?.kind,
      UiMessageKind.startupSettlementTimeout,
    );
    expect(
      statusUpdate?.status.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );
    expectUnconfirmedStartupMessage(operation);
    expect(coordinator.inProgress, isFalse);
  });

  test('pending Stop cannot publish a stopped claim or settled status',
      () async {
    final coordinator = TunnelStartTimeoutCoordinator();
    final stopEntered = Completer<void>();
    final stopGate = Completer<TunnelStatusView>();
    final stopped =
        tunnelStatusFixture(state: TunnelLifecycleStateView.stopped);
    var operation = const UiOperationState.idle();
    var status = tunnelStatusFixture(state: TunnelLifecycleStateView.starting);
    TunnelActionStateUpdate? statusUpdate;
    var recoveryReads = 0;

    final handling = coordinator.handle(
      isActive: () => true,
      stopPolling: () {},
      stopTunnel: () {
        stopEntered.complete();
        return stopGate.future;
      },
      loadStatus: () async {
        recoveryReads += 1;
        return stopped;
      },
      currentStatus: () => status,
      resumePolling: () {},
      currentOperation: () => operation,
      applyOperation: (value) => operation = value,
      applyStatusUpdate: (value) {
        statusUpdate = value;
        status = value.status;
      },
      timeoutMessage: const UiMessage(UiMessageKind.startupSettlementTimeout),
    );

    try {
      await stopEntered.future;
      expect(coordinator.inProgress, isTrue);
      expectUnconfirmedStartupMessage(operation);
      expect(statusUpdate, isNull);
      expect(status.lifecycle.state, TunnelLifecycleStateView.starting);
      expect(recoveryReads, 0);
    } finally {
      stopGate.complete(stopped);
      await handling;
    }

    expect(statusUpdate?.status, same(stopped));
    expect(status.lifecycle.state, TunnelLifecycleStateView.stopped);
    expect(recoveryReads, 0);
    expect(coordinator.inProgress, isFalse);
  });

  test('successful Stop publication failure does not trigger recovery read',
      () async {
    final coordinator = TunnelStartTimeoutCoordinator();
    final publicationError = StateError('timeout status publication failed');
    var recoveryReads = 0;
    var pollingResumes = 0;

    await expectLater(
      coordinator.handle(
        isActive: () => true,
        stopPolling: () {},
        stopTunnel: () async =>
            tunnelStatusFixture(state: TunnelLifecycleStateView.stopped),
        loadStatus: () async {
          recoveryReads += 1;
          return TunnelStatusView.stopped();
        },
        currentStatus: TunnelStatusView.stopped,
        resumePolling: () => pollingResumes += 1,
        currentOperation: () => const UiOperationState.idle(),
        applyOperation: (_) {},
        applyStatusUpdate: (_) => throw publicationError,
        timeoutMessage: const UiMessage(UiMessageKind.startTimeout),
      ),
      throwsA(same(publicationError)),
    );

    expect(recoveryReads, 0);
    expect(pollingResumes, 0);
    expect(coordinator.inProgress, isFalse);
  });

  test('recovery status publication failure is not swallowed', () async {
    final coordinator = TunnelStartTimeoutCoordinator();
    final publicationError = StateError('recovery publication failed');
    var pollingResumes = 0;

    await expectLater(
      coordinator.handle(
        isActive: () => true,
        stopPolling: () {},
        stopTunnel: () async => throw StateError('stop failed'),
        loadStatus: () async => tunnelStatusFixture(
          state: TunnelLifecycleStateView.starting,
          transitionPhase: TunnelTransitionPhaseView.idle,
        ),
        currentStatus: TunnelStatusView.stopped,
        resumePolling: () => pollingResumes += 1,
        currentOperation: () => const UiOperationState.idle(),
        applyOperation: (_) {},
        applyStatusUpdate: (_) => throw publicationError,
        timeoutMessage: const UiMessage(UiMessageKind.startTimeout),
      ),
      throwsA(same(publicationError)),
    );

    expect(pollingResumes, 0);
    expect(coordinator.inProgress, isFalse);
  });

  test('owner-change polling resume failure is invoked only once', () async {
    final coordinator = TunnelStartTimeoutCoordinator();
    final resumeError = StateError('polling resume failed');
    var status = tunnelStatusFixture(
      state: TunnelLifecycleStateView.starting,
    );
    var pollingResumes = 0;

    await expectLater(
      coordinator.handle(
        isActive: () => true,
        stopPolling: () {},
        stopTunnel: () async => throw StateError('stop failed'),
        loadStatus: () async {
          status = tunnelStatusFixture(
            state: TunnelLifecycleStateView.stopped,
          );
          return tunnelStatusFixture(
            state: TunnelLifecycleStateView.starting,
          );
        },
        currentStatus: () => status,
        resumePolling: () {
          pollingResumes += 1;
          throw resumeError;
        },
        currentOperation: () => const UiOperationState.idle(),
        applyOperation: (_) {},
        applyStatusUpdate: (_) => fail('stale status must not publish'),
        timeoutMessage: const UiMessage(UiMessageKind.startTimeout),
      ),
      throwsA(same(resumeError)),
    );

    expect(pollingResumes, 1);
    expect(coordinator.inProgress, isFalse);
  });

  test('suppresses duplicate timeout handling while one is active', () async {
    final coordinator = TunnelStartTimeoutCoordinator();
    final completer = Completer<TunnelStatusView>();
    var stopPollingCalls = 0;
    var stopTunnelCalls = 0;

    Future<void> handle() => coordinator.handle(
          isActive: () => true,
          stopPolling: () => stopPollingCalls++,
          stopTunnel: () {
            stopTunnelCalls++;
            return completer.future;
          },
          loadStatus: () async => throw StateError('not used'),
          currentStatus: TunnelStatusView.stopped,
          resumePolling: () {},
          currentOperation: () => const UiOperationState.idle(),
          applyOperation: (_) {},
          applyStatusUpdate: (_) {},
          timeoutMessage: const UiMessage(UiMessageKind.startTimeout),
        );

    final first = handle();
    await handle();
    completer.complete(
      tunnelStatusFixture(state: TunnelLifecycleStateView.stopped),
    );
    await first;

    expect(stopPollingCalls, 1);
    expect(stopTunnelCalls, 1);
    expect(coordinator.inProgress, isFalse);
  });

  test(
      'stop failure applies authoritative active session instead of fake failed',
      () async {
    final coordinator = TunnelStartTimeoutCoordinator();
    final authoritative = tunnelStatusFixture(
      state: TunnelLifecycleStateView.starting,
      transitionPhase: TunnelTransitionPhaseView.idle,
    );
    TunnelActionStateUpdate? statusUpdate;
    var resumedDirectly = false;

    await coordinator.handle(
      isActive: () => true,
      stopPolling: () {},
      stopTunnel: () async => throw StateError('stop failed'),
      loadStatus: () async => authoritative,
      currentStatus: TunnelStatusView.stopped,
      resumePolling: () => resumedDirectly = true,
      currentOperation: () => const UiOperationState.idle(),
      applyOperation: (_) {},
      applyStatusUpdate: (value) => statusUpdate = value,
      timeoutMessage: const UiMessage(UiMessageKind.startTimeout),
    );

    expect(statusUpdate?.status, same(authoritative));
    expect(statusUpdate?.status.lifecycle.sessionCursor, isNotNull);
    expect(statusUpdate?.effect.shouldPoll, isTrue);
    expect(resumedDirectly, isFalse);
  });

  test('late recovery status cannot overwrite a successor status', () async {
    final coordinator = TunnelStartTimeoutCoordinator();
    final loadStarted = Completer<void>();
    final loadGate = Completer<TunnelStatusView>();
    final successor = tunnelStatusFixture(
      state: TunnelLifecycleStateView.stopped,
    );
    final stale = tunnelStatusFixture(
      state: TunnelLifecycleStateView.starting,
      transitionPhase: TunnelTransitionPhaseView.idle,
    );
    var current = tunnelStatusFixture(
      state: TunnelLifecycleStateView.starting,
    );
    var resumedPolling = false;

    final handling = coordinator.handle(
      isActive: () => true,
      stopPolling: () {},
      stopTunnel: () async => throw StateError('stop failed'),
      loadStatus: () {
        loadStarted.complete();
        return loadGate.future;
      },
      currentStatus: () => current,
      resumePolling: () => resumedPolling = true,
      currentOperation: () => const UiOperationState.idle(),
      applyOperation: (_) {},
      applyStatusUpdate: (value) => current = value.status,
      timeoutMessage: const UiMessage(UiMessageKind.startTimeout),
    );

    await loadStarted.future;
    current = successor;
    loadGate.complete(stale);
    await handling;

    expect(current, same(successor));
    expect(resumedPolling, isTrue);
  });

  test('stop and status read failure resumes polling without inventing state',
      () async {
    final coordinator = TunnelStartTimeoutCoordinator();
    final starting =
        tunnelStatusFixture(state: TunnelLifecycleStateView.starting);
    var operation = const UiOperationState.idle();
    TunnelActionStateUpdate? statusUpdate;
    var resumedPolling = false;

    await coordinator.handle(
      isActive: () => true,
      stopPolling: () {},
      stopTunnel: () async => throw StateError('stop failed'),
      loadStatus: () async => throw StateError('read failed'),
      currentStatus: () => starting,
      resumePolling: () => resumedPolling = true,
      currentOperation: () => operation,
      applyOperation: (value) => operation = value,
      applyStatusUpdate: (value) => statusUpdate = value,
      timeoutMessage: const UiMessage(UiMessageKind.startupSettlementTimeout),
    );

    expect(statusUpdate, isNull);
    expectUnconfirmedStartupMessage(operation);
    expect(starting.lifecycle.state, TunnelLifecycleStateView.starting);
    expect(resumedPolling, isTrue);
    expect(coordinator.inProgress, isFalse);
  });

  test('ignores async status updates after page becomes inactive', () async {
    final coordinator = TunnelStartTimeoutCoordinator();
    var active = true;
    var operationApplied = false;
    var statusApplied = false;

    await coordinator.handle(
      isActive: () => active,
      stopPolling: () {},
      stopTunnel: () async {
        active = false;
        return tunnelStatusFixture(state: TunnelLifecycleStateView.stopped);
      },
      loadStatus: () async => throw StateError('not used'),
      currentStatus: TunnelStatusView.stopped,
      resumePolling: () {},
      currentOperation: () => const UiOperationState.idle(),
      applyOperation: (_) => operationApplied = true,
      applyStatusUpdate: (_) => statusApplied = true,
      timeoutMessage: const UiMessage(UiMessageKind.startTimeout),
    );

    expect(operationApplied, isTrue);
    expect(statusApplied, isFalse);
    expect(coordinator.inProgress, isFalse);
  });

  test('still stops the tunnel if page is inactive before stop returns',
      () async {
    final coordinator = TunnelStartTimeoutCoordinator();
    var stopTunnelCalls = 0;
    var operationApplied = false;
    var statusApplied = false;

    await coordinator.handle(
      isActive: () => false,
      stopPolling: () {},
      stopTunnel: () async {
        stopTunnelCalls++;
        return tunnelStatusFixture(state: TunnelLifecycleStateView.stopped);
      },
      loadStatus: () async => throw StateError('not used'),
      currentStatus: TunnelStatusView.stopped,
      resumePolling: () {},
      currentOperation: () => const UiOperationState.idle(),
      applyOperation: (_) => operationApplied = true,
      applyStatusUpdate: (_) => statusApplied = true,
      timeoutMessage: const UiMessage(UiMessageKind.startTimeout),
    );

    expect(stopTunnelCalls, 1);
    expect(operationApplied, isFalse);
    expect(statusApplied, isFalse);
    expect(coordinator.inProgress, isFalse);
  });
}
