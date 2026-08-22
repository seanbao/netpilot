import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/factory.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/host_control_coordinator.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/models/host_command_models.dart';
import 'package:netpilot/bridge/models/tunnel_models.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_screen.dart';

import 'support/control_v1_test_support.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('createNetPilotBridge can use mock fallback for local development',
      () async {
    MockBridge.reset();
    final bridge = createNetPilotBridge(
      hostBinding: testControlV1HostBinding(),
      useMockHost: true,
    );

    final preferences = await bridge.loadUiPreferences();
    final permission = await bridge.notificationPermissionStatus();
    final tunnel = await bridge.tunnelStatus();
    final updated = await bridge.updateUiLanguage('en');

    expect(preferences.language, 'zh');
    expect(preferences.smartRouting, isTrue);
    expect(permission.granted, isTrue);
    expect(tunnel.lifecycle.state, TunnelLifecycleStateView.stopped);
    expect(updated.language, 'en');
  });

  test('createNetPilotBridge disables mock fallback by default', () async {
    final bridge = createNetPilotBridge(
      hostBinding: testControlV1HostBinding(),
    );

    expect(
      bridge.loadUiPreferences,
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(
      () => bridge.updateUiLanguage('en'),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('development mock exercises typed Host start and stop lifecycle',
      () async {
    MockBridge.reset();
    final bridge = createNetPilotBridge(
      hostBinding: testControlV1HostBinding(),
      useMockHost: true,
    );

    final running = await bridge.startTunnel(
      profileId: 'mock_profile',
      smartRouting: true,
    );
    final stopped = await _stopAfterAtomicHostProjection(bridge);

    expect(running.lifecycle.state, TunnelLifecycleStateView.running);
    expect(stopped.lifecycle.state, TunnelLifecycleStateView.stopped);
    final runningCursor = running.lifecycle.sessionCursor!;
    final stoppedCursor = stopped.lifecycle.sessionCursor!;
    expect(stopped.lifecycle.session, isA<ActiveTunnelSessionIdentityView>());
    expect(stoppedCursor.opaqueId, isNot(runningCursor.opaqueId));
    expect(stoppedCursor.generation, runningCursor.generation + 1);
    expect(stoppedCursor.revision, 1);
    expect(stoppedCursor.updatedAt, greaterThan(runningCursor.updatedAt));
    expect(
      stopped.lifecycle.hostStateVersion!.generation,
      greaterThan(running.lifecycle.hostStateVersion!.generation),
    );
    expect(MockBridge.lastStopReason, TunnelStopReasonView.user);
  });

  test('development bridge forwards an explicit startup timeout stop reason',
      () async {
    MockBridge.reset();
    final bridge = createNetPilotBridge(
      hostBinding: testControlV1HostBinding(),
      useMockHost: true,
    );

    await bridge.startTunnel(
      profileId: 'mock_profile',
      smartRouting: true,
    );
    await _stopAfterAtomicHostProjection(
      bridge,
      reason: TunnelStopReasonView.startTimeout,
    );

    expect(MockBridge.lastStopReason, TunnelStopReasonView.startTimeout);
  });

  test('factory propagates the injected inline source identity', () {
    final bridge = createNetPilotBridge(
      hostBinding: testControlV1HostBinding(
        inlineProfileSourceName: 'desktop-inline',
      ),
      useMockHost: true,
    );

    expect(bridge.inlineProfileSourceName, 'desktop-inline');
  });

  test('HomeScreen requires exactly one controller dependency', () {
    final bridge = createNetPilotBridge(
      hostBinding: testControlV1HostBinding(),
      useMockHost: true,
    );

    expect(() => HomeScreen(), throwsAssertionError);
    expect(
      () => HomeScreen(
        bridge: bridge,
        controllerFactory: () => HomeController(bridge: bridge),
      ),
      throwsAssertionError,
    );
    expect(() => HomeScreen(bridge: bridge), returnsNormally);
    expect(
      () => HomeScreen(
        controllerFactory: () => HomeController(bridge: bridge),
      ),
      returnsNormally,
    );
  });
}

Future<TunnelStatusView> _stopAfterAtomicHostProjection(
  NetPilotBridge bridge, {
  TunnelStopReasonView reason = TunnelStopReasonView.user,
}) async {
  try {
    final admitted = await bridge.stopTunnel(reason: reason);
    if (admitted.lifecycle.state != TunnelLifecycleStateView.stopping) {
      return admitted;
    }
    // Stop returns once Host has durably accepted the escape intent. The mock
    // settles its native blocker on exact-handle reconciliation, mirroring the
    // subsequent status-poll/recovery pass in production.
    await Future<void>.delayed(Duration.zero);
    return bridge.stopTunnel(reason: reason);
  } on HostControlCommandTimeoutException catch (error) {
    // OP219 captures durable authority before sampling volatile runtime. The
    // mock may therefore return committed Stop vN with a stopping lifecycle,
    // then publish the stopped successor while sampling runtime. Only that
    // exact committed projection lag is safe to reconcile here.
    expect(
      error.handle.operation,
      common.Operation.OPERATION_STOP_TUNNEL,
    );
    expect(
      error.receipt?.state,
      common.MutationState.MUTATION_STATE_COMMITTED,
    );
    final authority = await bridge.tunnelStatus();
    expect(
      authority.lifecycle.hostStateVersion!.covers(
        error.receipt!.hostStateVersion,
      ),
      isTrue,
      reason: 'fresh OP219 authority must cover the committed Stop receipt',
    );
    return authority;
  }
}
