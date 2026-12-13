import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/tunnel_action_state.dart';
import 'package:netpilot/diagnostics/tunnel_lifecycle.dart';

import 'support/runtime_evidence_fixtures.dart';
import 'support/tunnel_status_fixtures.dart';

void main() {
  test('start update clears transient state', () {
    final status = tunnelStatusFixture(
      state: TunnelLifecycleStateView.starting,
      transitionPhase: TunnelTransitionPhaseView.requestingHostRuntime,
    );

    final update = tunnelStartActionUpdate(
      status: status,
      tabIndexAfterStart: 2,
    );

    expect(update.status, same(status));
    expect(update.clearPathProbeResult, isTrue);
    expect(update.clearStartupSelfTestKey, isTrue);
    expect(update.nextTabIndex, 2);
    expect(update.effect.kind, TunnelStatusEffectKind.poll);
    expect(
      update.effect.startupTimeoutKinds,
      {
        TunnelStartupTimeoutKind.startRequestDelivery,
        TunnelStartupTimeoutKind.startupSettlement,
      },
    );
    expect(update.effect.startupAttemptKey, isNotEmpty);
  });

  test('notification permission update only shows notice when denied', () {
    const current = UiOperationState.idle();
    final granted = tunnelNotificationPermissionUpdate(
      permission: NotificationPermissionView.fromJson({
        'granted': true,
        'required': true,
        'requested': false,
      }),
      current: current,
    );
    final denied = tunnelNotificationPermissionUpdate(
      permission: NotificationPermissionView.fromJson({
        'granted': false,
        'required': true,
        'requested': true,
      }),
      current: current,
    );

    expect(granted.operation, same(current));
    expect(granted.dismissNotice, isFalse);
    expect(denied.operation.notice?.kind,
        UiMessageKind.notificationPermissionDenied);
    expect(denied.operation.error, isNull);
    expect(denied.dismissNotice, isTrue);
  });

  test('reconnecting after denial refreshes permission without a new notice',
      () {
    const current = UiOperationState(
      busy: true,
      busyPhase: 'connecting',
      error: null,
      notice: UiMessage(UiMessageKind.rawText, 'connecting'),
    );
    final permission = NotificationPermissionView(
        granted: false, required: true, requested: false);
    final update = tunnelNotificationPermissionUpdate(
      permission: permission,
      current: current,
    );

    expect(update.permission, same(permission));
    expect(update.operation, same(current));
    expect(update.dismissNotice, isFalse);
  });

  test('preserved permission update keeps authority and current operation', () {
    const newerOperation = UiOperationState(
      busy: true,
      busyPhase: 'newer_action',
      error: null,
      notice: UiMessage(UiMessageKind.rawText, 'newer operation'),
    );
    final result = TunnelNotificationPermissionUpdate(
      permission: NotificationPermissionView.fromJson({
        'granted': false,
        'required': true,
        'requested': true,
      }),
      operation: const UiOperationState.idle().showNotice(
        const UiMessage(UiMessageKind.notificationPermissionDenied),
      ),
      dismissNotice: true,
    );

    final update = tunnelNotificationPermissionPreserveOperationUpdate(
      result: result,
      current: newerOperation,
    );

    expect(update.permission, same(result.permission));
    expect(update.operation, same(newerOperation));
    expect(update.dismissNotice, isFalse);
  });

  test(
      'stop update clears probes and clears self-test key after stopped status',
      () {
    final stopped = tunnelStatusFixture(
      state: TunnelLifecycleStateView.stopped,
      message: 'stopped',
    );
    final stopping = tunnelStatusFixture(
      state: TunnelLifecycleStateView.stopping,
      message: 'stopping VPN',
    );

    final stoppedUpdate = tunnelStopActionUpdate(stopped);
    final stoppingUpdate = tunnelStopActionUpdate(stopping);

    expect(stoppedUpdate.clearPathProbeResult, isTrue);
    expect(stoppingUpdate.clearPathProbeResult, isTrue);
    expect(stoppedUpdate.clearStartupSelfTestKey, isTrue);
    expect(stoppedUpdate.effect.shouldPoll, isFalse);
    expect(stoppingUpdate.clearStartupSelfTestKey, isFalse);
    expect(stoppingUpdate.effect.shouldPoll, isTrue);
    expect(stoppingUpdate.effect.startupTimeoutKinds, isEmpty);
  });

  test('status refresh update leaves profile and navigation state unchanged',
      () {
    final status = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      message: 'VPN running',
    );

    final update = tunnelStatusRefreshUpdate(status);

    expect(update.status, same(status));
    expect(update.clearPathProbeResult, isFalse);
    expect(update.clearStartupSelfTestKey, isFalse);
    expect(update.nextTabIndex, isNull);
    expect(update.effect.kind, TunnelStatusEffectKind.settled);
  });

  test('path probes survive only the exact current Host owner', () {
    final owner = runtimeEvidenceOwnerFixture(
      sessionRevision: 1,
      sessionUpdatedAt: 100,
    );
    final result = pathProbeResultFixtureForOwner(owner);
    final exact = runningTunnelStatusFixtureForOwner(owner);
    final revised = runningTunnelStatusFixtureForOwner(
      runtimeEvidenceOwnerFixture(
        sessionRevision: 2,
        sessionUpdatedAt: 200,
      ),
    );
    final restarted = runningTunnelStatusFixtureForOwner(
      runtimeEvidenceOwnerFixture(
        sessionGeneration: 2,
        sessionRevision: 1,
        sessionUpdatedAt: 300,
      ),
    );
    final reloaded = runningTunnelStatusFixtureForOwner(
      runtimeEvidenceOwnerFixture(
        sessionRevision: 1,
        sessionUpdatedAt: 100,
        artifactSha256:
            'eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee',
      ),
    );

    expect(
      tunnelStatusInvalidatesPathProbeResult(
        next: exact,
        result: result,
      ),
      isFalse,
    );
    expect(
      tunnelStatusInvalidatesPathProbeResult(
        next: revised,
        result: result,
      ),
      isTrue,
    );
    expect(
      tunnelStatusInvalidatesPathProbeResult(
        next: restarted,
        result: result,
      ),
      isTrue,
    );
    expect(
      tunnelStatusInvalidatesPathProbeResult(
        next: reloaded,
        result: result,
      ),
      isTrue,
    );
    expect(
      tunnelStatusInvalidatesPathProbeResult(
        next: tunnelStatusFixture(state: TunnelLifecycleStateView.stopped),
        result: result,
      ),
      isTrue,
    );
    expect(
      tunnelStatusInvalidatesPathProbeResult(
        next: exact,
        result: null,
      ),
      isFalse,
    );
  });

  test('restored starting status keeps a settlement timeout', () {
    final update = tunnelStatusRefreshUpdate(
      tunnelStatusFixture(
        state: TunnelLifecycleStateView.starting,
        transitionPhase: TunnelTransitionPhaseView.idle,
      ),
    );

    expect(update.effect.shouldPoll, isTrue);
    expect(
      update.effect.startupTimeoutKinds,
      {TunnelStartupTimeoutKind.startupSettlement},
    );
    expect(update.effect.startupAttemptKey, isNotEmpty);
  });

  test('startup self-test key is cleared only by stopped status helper', () {
    expect(
      shouldClearStartupSelfTestKey(TunnelLifecycleStateView.stopped),
      isTrue,
    );
    expect(
      shouldClearStartupSelfTestKey(TunnelLifecycleStateView.stopping),
      isFalse,
    );
    expect(
      shouldClearStartupSelfTestKey(TunnelLifecycleStateView.running),
      isFalse,
    );
    expect(
      shouldClearStartupSelfTestKey(TunnelLifecycleStateView.failed),
      isFalse,
    );
  });
}
