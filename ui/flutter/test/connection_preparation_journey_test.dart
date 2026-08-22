import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/control_v1_host_commands.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_screen.dart';
import 'package:netpilot/widgets/tunnel_presentation.dart';

import 'support/control_v1_test_support.dart';
import 'support/product_test_fonts.dart';

void main() {
  setUpAll(loadProductTestFonts);
  for (final language in AppLanguage.values) {
    testWidgets(
        'notification prompt interruption allows a manual retry in ${language.name}',
        (tester) async {
      MockBridge.reset();
      final client = _InterruptedPermissionClient();
      final bridge = testNetPilotBridge(controlV1Client: client);
      await bridge.saveProfile(sampleConfig, sourceName: 'Daily.yaml');
      final controller = HomeController(bridge: bridge);
      final t = AppStrings(language);
      await tester.pumpWidget(AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: HomeScreen(controllerFactory: () => controller),
        ),
      ));
      await tester.pumpAndSettle();
      final start = find.bySemanticsIdentifier(tunnelStartSemanticsIdentifier);
      await tester.tap(start);
      await tester.pumpAndSettle();
      expect(find.text(t.notificationPermissionInterrupted), findsOneWidget);
      expect(find.text(t.notificationPermissionDenied), findsNothing);
      expect(controller.state.tunnelStartInProgress, isFalse);
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.stopped);
      expect(client.requests, 1);
      await tester.tap(start);
      await tester.pumpAndSettle();
      expect(client.requests, 2);
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.running);
      expect(find.text(t.notificationPermissionInterrupted), findsNothing);
      await tester.pumpWidget(const SizedBox.shrink());
    });

    testWidgets(
        'Start preparation survives task navigation in ${language.name}',
        (tester) async {
      tester.view.physicalSize = const Size(393, 873);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      MockBridge.reset();
      final client = _PermissionGateClient();
      addTearDown(client.release);
      final bridge = testNetPilotBridge(controlV1Client: client);
      await bridge.saveProfile(sampleConfig, sourceName: 'Daily.yaml');
      final controller = HomeController(bridge: bridge);
      final t = AppStrings(language);
      await tester.pumpWidget(AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: HomeScreen(controllerFactory: () => controller),
        ),
      ));
      await tester.pumpAndSettle();
      await tester.tap(find.bySemanticsIdentifier('netpilot.nav.profiles'));
      await tester.pumpAndSettle();
      await tester
          .tap(find.bySemanticsIdentifier(tunnelStartSemanticsIdentifier));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));
      expect(client.permissionRequested, isTrue);

      // The same local cancel action stays visible across tabs while Android
      // owns the permission request and has no Host Start command.
      for (final destination in ['profiles', 'activity', 'home']) {
        await tester
            .tap(find.bySemanticsIdentifier('netpilot.nav.$destination'));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 300));
        expect(controller.state.tunnelStartInProgress, isTrue);
        expect(controller.state.canCancelLocalTunnelStart, isTrue);
        expect(controller.state.tunnelStatus.lifecycle.state,
            TunnelLifecycleStateView.stopped);
        expect(controller.state.tunnelStatus.preparingStart, isNull);
        expect(find.text(t.preparingConnection), findsOneWidget);
        expect(find.text(t.cancelConnection), findsOneWidget);
        expect(find.bySemanticsIdentifier(tunnelStartSemanticsIdentifier),
            findsNothing);
        expect(
            find
                .bySemanticsIdentifier(tunnelStopSemanticsIdentifier)
                .hitTestable(),
            findsOneWidget);
        expect(tester.takeException(), isNull);
      }

      final cancel = find.bySemanticsIdentifier(tunnelStopSemanticsIdentifier);
      await tester.tap(cancel);
      await tester.pumpAndSettle();
      expect(controller.state.tunnelStartInProgress, isFalse);
      expect(controller.state.operation.busy, isFalse);
      expect(client.startRequests, 0);
      await tester
          .tap(find.bySemanticsIdentifier(tunnelStartSemanticsIdentifier));
      await tester.pump();
      expect(controller.state.canCancelLocalTunnelStart, isTrue);
      expect(client.permissionRequests, 1);

      client.release();
      await tester.pumpAndSettle();
      expect(controller.state.tunnelStartInProgress, isFalse);
      expect(client.startRequests, 1);
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.running);
      expect(find.text(t.preparingConnection), findsNothing);
      expect(
          find
              .bySemanticsIdentifier(tunnelStopSemanticsIdentifier)
              .hitTestable(),
          findsOneWidget);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  test('late permission result cannot start a locally cancelled connection',
      () async {
    MockBridge.reset();
    final client = _PermissionGateClient();
    addTearDown(client.release);
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(sampleConfig, sourceName: 'Daily.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final started = controller.startTunnel(confirmRecovery: () async => true);
    await client.permissionRequestedFuture;
    await controller.runTunnelSecondaryAction(
        confirmRecovery: () async => true);
    // The Start completes as cancelled while the original Android request is pending.
    await started;
    expect(controller.state.operation.busy, isFalse);
    client.release();
    await pumpEventQueue();
    expect(client.startRequests, 0);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopped);
    expect(controller.state.operation.error, isNull);
  });
}

final class _InterruptedPermissionClient extends MockNetPilotControlV1Client {
  _InterruptedPermissionClient()
      : super(hostBinding: testControlV1HostBinding());
  int requests = 0;

  @override
  Future<NotificationPermissionView> ensureNotificationPermission() async {
    if (++requests == 1) throw const NotificationPermissionRequestCancelled();
    return super.ensureNotificationPermission();
  }
}

final class _PermissionGateClient extends MockNetPilotControlV1Client {
  _PermissionGateClient() : super(hostBinding: testControlV1HostBinding());

  final _permission = Completer<void>();
  final _permissionRequested = Completer<void>();
  int permissionRequests = 0;
  int startRequests = 0;
  bool get permissionRequested => _permissionRequested.isCompleted;
  Future<void> get permissionRequestedFuture => _permissionRequested.future;

  void release() {
    if (!_permission.isCompleted) _permission.complete();
  }

  @override
  Future<NotificationPermissionView> ensureNotificationPermission() async {
    if (++permissionRequests == 1) _permissionRequested.complete();
    await _permission.future;
    return super.ensureNotificationPermission();
  }

  @override
  Future<HostTunnelCommandCommit> startTunnel(
    String profileId, {
    bool? smartRouting,
    String? expectedRoutingPolicySha256,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) {
    startRequests += 1;
    return super.startTunnel(
      profileId,
      smartRouting: smartRouting,
      expectedRoutingPolicySha256: expectedRoutingPolicySha256,
      expectedTunnel: expectedTunnel,
      expectedHostStateVersion: expectedHostStateVersion,
      resumeHandle: resumeHandle,
    );
  }
}
