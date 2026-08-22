import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/tunnel_command_coordinator.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  test('requestNotificationPermission maps denied permission to notice',
      () async {
    final coordinator = _coordinator(
      requestNotificationPermission: () async => _permission(granted: false),
    );

    final update = await coordinator.requestNotificationPermission(
      current: const UiOperationState.idle(),
    );

    expect(update.permission.granted, isFalse);
    expect(update.operation.notice?.kind,
        UiMessageKind.notificationPermissionDenied);
    expect(update.dismissNotice, isTrue);
  });

  test('startSavedProfile returns accepted status without extra hydration',
      () async {
    final calls = <String>[];
    var receivedProfileId = '';
    var receivedSmartRouting = false;
    String? receivedPolicy;
    final policy = 'sha256:${'a' * 64}';
    final profile = _profile('profile-a');
    final coordinator = _coordinator(
      startTunnel: (
          {required profileId,
          required smartRouting,
          expectedRoutingPolicySha256}) async {
        calls.add('start');
        receivedProfileId = profileId;
        receivedSmartRouting = smartRouting;
        receivedPolicy = expectedRoutingPolicySha256;
        return tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          message: 'VPN running',
        );
      },
    );

    final update = await coordinator.startSavedProfile(
      profile: profile,
      smartRouting: true,
      tabIndexAfterStart: 2,
      expectedRoutingPolicySha256: policy,
    );

    expect(calls, const ['start']);
    expect(receivedProfileId, 'profile-a');
    expect(receivedSmartRouting, isTrue);
    expect(receivedPolicy, policy);
    expect(
      update.status.lifecycle.state,
      TunnelLifecycleStateView.running,
    );
    expect(update.nextTabIndex, 2);
    expect(update.clearStartupSelfTestKey, isTrue);
  });

  test('startSavedProfile propagates start failure', () async {
    final coordinator = _coordinator(
      startTunnel: (
          {required profileId,
          required smartRouting,
          expectedRoutingPolicySha256}) async {
        throw StateError('start failed');
      },
    );

    await expectLater(
      coordinator.startSavedProfile(
        profile: _profile('profile-a'),
        smartRouting: true,
        tabIndexAfterStart: 0,
      ),
      throwsA(isA<StateError>()),
    );
  });

  test('stop maps native status to tunnel action update', () async {
    final coordinator = _coordinator(
      stopTunnel: () async {
        return tunnelStatusFixture(
          state: TunnelLifecycleStateView.stopped,
          message: 'stopped',
        );
      },
    );

    final update = await coordinator.stop();

    expect(update.status.lifecycle.state, TunnelLifecycleStateView.stopped);
    expect(update.clearStartupSelfTestKey, isTrue);
    expect(update.effect.shouldPoll, isFalse);
  });
}

TunnelCommandCoordinator _coordinator({
  TunnelNotificationPermissionRequester? requestNotificationPermission,
  TunnelStarter? startTunnel,
  TunnelStopper? stopTunnel,
}) {
  return TunnelCommandCoordinator(
    requestNotificationPermission:
        requestNotificationPermission ?? () async => _permission(granted: true),
    startTunnel: startTunnel ??
        (
            {required profileId,
            required smartRouting,
            expectedRoutingPolicySha256}) async {
          return tunnelStatusFixture(state: TunnelLifecycleStateView.running);
        },
    stopTunnel: stopTunnel ??
        () async {
          return tunnelStatusFixture(state: TunnelLifecycleStateView.stopped);
        },
  );
}

NotificationPermissionView _permission({required bool granted}) {
  return NotificationPermissionView.fromJson({
    'required': true,
    'requested': !granted,
    'granted': granted,
  });
}

ProfileView _profile(String id) {
  return ProfileView.fromJson({
    'id': id,
    'source_name': '$id.yaml',
    'config_hash': 'profile-$id',
  });
}
