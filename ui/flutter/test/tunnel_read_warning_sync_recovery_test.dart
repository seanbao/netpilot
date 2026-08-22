import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/home_controller.dart';

import 'support/control_v1_test_support.dart';

// Host-only UI composition regression. Existing typed mock command receipts
// exercise the public controller path; they are not native/device authority.
void main() {
  for (final trigger in ['resumed', 'authority-invalidation']) {
    testWidgets(
        'settled running $trigger read failure remains explicitly stale',
        (tester) async {
      MockBridge.reset();
      MockBridge.setStartTunnelStatus(TunnelLifecycleStateView.running);
      final events = StreamController<void>.broadcast(sync: true);
      addTearDown(events.close);
      final bridge = _ReadWarningBridge(changes: events.stream);
      final profile = await bridge.saveProfile(sampleConfig,
          sourceName: 'settled-status-fixture.yaml');
      await bridge.startTunnel(
          profileId: profile.profileId, smartRouting: true);
      final controller = HomeController(bridge: bridge);
      addTearDown(controller.dispose);
      await controller.start();
      final owner = controller.state.tunnelStatus;
      expect(owner.lifecycle.state, TunnelLifecycleStateView.running);
      expect(controller.isTunnelStatusPolling, isFalse);
      expect(controller.state.operation.tunnelReadWarning, isNull);
      final reads = bridge.statusReads;
      bridge.failNextStatusRead = true;
      if (trigger == 'resumed') {
        controller.handleLifecycle('paused');
        controller.handleLifecycle('resumed');
      } else {
        events.add(null);
      }
      await tester.pump();
      await tester.pump();
      expect(bridge.statusReads, reads + 1);
      expect(controller.state.tunnelStatus, same(owner));
      expect(controller.state.tunnelAuthorityReady, isTrue);
      expect(controller.state.operation.tunnelReadWarning, isNotNull);
      expect(controller.isTunnelStatusPolling, isFalse);
      // Explicit recheck owns no mutation, preserves the exact session, and
      // clears only its accepted warning; a later Stop still uses that owner.
      await controller.syncTunnelStatus(ensureFreshAfterActive: true);
      expect(controller.state.operation.tunnelReadWarning, isNull);
      expect(controller.state.tunnelStatus.lifecycle.sessionCursor,
          owner.lifecycle.sessionCursor);
      await controller.stopTunnel();
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.stopping);
      await controller.syncTunnelStatus(ensureFreshAfterActive: true);
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.stopped);
      expect(controller.state.operation.error, isNull);
    });
  }
  testWidgets('fresh explicit sync clears poll warning after Stop ends polling',
      (tester) async {
    MockBridge.reset();
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.awaitingAuthorization,
    );
    final bridge = _ReadWarningBridge();
    final profile = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'warning-sync-recovery-fixture.yaml',
    );
    await bridge.startTunnel(
      profileId: profile.profileId,
      smartRouting: true,
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.syncTunnelStatus();
    expect(controller.state.tunnelAuthorityReady, isTrue);
    expect(controller.isTunnelStatusPolling, isTrue);
    final lastCoherentStatus = controller.state.tunnelStatus;

    bridge.failNextStatusRead = true;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();
    final warning = controller.state.operation.tunnelReadWarning;
    expect(warning, isNotNull);
    expect(controller.state.operation.error, isNull);
    expect(controller.state.tunnelStatus, same(lastCoherentStatus));

    await controller.stopTunnel();
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopped);
    expect(controller.isTunnelStatusPolling, isFalse);
    expect(controller.state.operation.busy, isFalse);
    expect(controller.state.operation.error, isNull);
    expect(controller.state.operation.tunnelReadWarning, same(warning));

    final readsBeforeRefresh = bridge.statusReads;
    await controller.syncTunnelStatus(ensureFreshAfterActive: true);
    expect(bridge.statusReads, readsBeforeRefresh + 1);
    expect(controller.state.tunnelAuthorityReady, isTrue);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopped);
    expect(controller.isTunnelStatusPolling, isFalse);
    expect(controller.state.operation.error, isNull);
    // A successful fresh read must clear its own stale read warning, even
    // when no lifecycle poll will run again. It must not settle a mutation.
    expect(controller.state.operation.tunnelReadWarning, isNull);
  });
}

final class _ReadWarningBridge extends NetPilotBridge {
  _ReadWarningBridge({Stream<void>? changes})
      : super(
          controlV1Client: testMockControlV1Client(),
          inlineProfileSourceName: 'test-inline',
          tunnelAuthorityChanges: changes,
        );

  bool failNextStatusRead = false;
  int statusReads = 0;

  @override
  Future<TunnelStatusView> tunnelStatus() {
    statusReads += 1;
    if (failNextStatusRead) {
      failNextStatusRead = false;
      return Future<TunnelStatusView>.error(
        const FormatException('fixture typed status read failure'),
      );
    }
    return super.tunnelStatus();
  }
}
