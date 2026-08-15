import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/tunnel_action_state.dart';
import 'package:netpilot/diagnostics/tunnel_start_timeout_coordinator.dart';

import 'support/tunnel_status_fixtures.dart';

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
    TunnelActionStateUpdate? statusUpdate;
    var resumedPolling = false;

    await coordinator.handle(
      isActive: () => true,
      stopPolling: () {},
      stopTunnel: () async => throw StateError('stop failed'),
      loadStatus: () async => throw StateError('read failed'),
      currentStatus: TunnelStatusView.stopped,
      resumePolling: () => resumedPolling = true,
      currentOperation: () => const UiOperationState.idle(),
      applyOperation: (_) {},
      applyStatusUpdate: (value) => statusUpdate = value,
      timeoutMessage: const UiMessage(UiMessageKind.startupSettlementTimeout),
    );

    expect(statusUpdate, isNull);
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
