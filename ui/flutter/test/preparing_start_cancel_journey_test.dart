import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/host_control_coordinator.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/diagnostics/connection_readiness.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_screen.dart';

import 'support/control_v1_test_support.dart';
import 'support/product_test_fonts.dart';
import 'support/tunnel_status_fixtures.dart';

void main() {
  setUpAll(loadProductTestFonts);
  setUp(MockBridge.reset);

  test('only a sole pure preparing owner projects a cancellation capability',
      () async {
    final host = _PreparingHost()..admitPreparing();
    final coordinator = HostControlCoordinator(client: host);
    final initial = await coordinator.getTunnelStatus();
    expect(initial.preparingStart, isNotNull);
    expect(initial.lifecycle.profileId, isNull);
    final action = TunnelActionState(
      status: initial,
      hasProfile: false,
      busy: true,
    );
    expect(action.isPreparingStart, isTrue);
    expect(action.canStart, isFalse);
    expect(action.canCancelStart, isTrue);
    expect(action.canRunSecondaryAction, isTrue);
    expect(action.secondaryButtonKind, TunnelSecondaryButtonKind.cancelStart);

    for (final phase in [
      HostCommandPhaseView.waitingExternal,
      HostCommandPhaseView.dispatched,
    ]) {
      host.phase = phase;
      expect((await coordinator.getTunnelStatus()).preparingStart, isNull);
    }
    host.phase = HostCommandPhaseView.preparing;
    host.unknownStart = true;
    expect((await coordinator.getTunnelStatus()).preparingStart, isNull);
    host.unknownStart = false;
    host.runtimeActive = true;
    expect((await coordinator.getTunnelStatus()).preparingStart, isNull);
    host.runtimeActive = false;
    host.otherOwner = true;
    expect((await coordinator.getTunnelStatus()).preparingStart, isNull);
  });

  for (final drift in [
    'command',
    'fingerprint',
    'cursor',
    'profile',
    'owner'
  ]) {
    test('Cancel rejects fresh $drift drift without admitting a Stop',
        () async {
      final host = _PreparingHost()..admitPreparing();
      final bridge = _bridge(host);
      final captured = (await bridge.tunnelStatus()).preparingStart!;
      host.advance();
      switch (drift) {
        case 'command':
          host.startNonce += 1;
        case 'fingerprint':
          host.fingerprintNonce += 1;
        case 'cursor':
          host.cursor = TunnelSessionCursorView(
            opaqueId: host.cursor.opaqueId,
            generation: host.cursor.generation,
            revision: host.cursor.revision + 1,
            updatedAt: host.cursor.updatedAt + 1,
          );
        case 'profile':
          host.baselineProfile = 'replacement-profile';
        case 'owner':
          host.otherOwner = true;
      }
      await expectLater(bridge.cancelPreparingTunnelStart(captured),
          throwsA(isA<NetPilotControlV1Exception>()));
      expect(host.stopCalls, 0);
      expect(host.startCalls, 0);
    });
  }

  test('uncertain preparing Cancel queries the same Stop without new admission',
      () async {
    final host = _PreparingHost()
      ..admitPreparing()
      ..uncertainStop = true;
    final bridge = _bridge(host);
    final preparing = (await bridge.tunnelStatus()).preparingStart!;
    await expectLater(bridge.cancelPreparingTunnelStart(preparing),
        throwsA(isA<HostControlCommandTimeoutException>()));
    expect(host.stopCalls, 1);
    final originalStop = host.stopHandle!;
    host.settleStop();
    final stopped = await bridge.cancelPreparingTunnelStart(preparing);
    expect(stopped.lifecycle.state, TunnelLifecycleStateView.stopped);
    expect(stopped.preparingStart, isNull);
    expect(host.stopCalls, 1);
    expect(host.queriedStops, [originalStop.logicalId, originalStop.logicalId]);
    expect(host.startCalls, 0);
  });

  test('late original Start completion cannot restore busy after Cancel',
      () async {
    final host = _PreparingHost();
    final changes = StreamController<void>.broadcast();
    addTearDown(changes.close);
    final bridge = _bridge(host, waitForStart: true, changes: changes.stream);
    await bridge.saveProfile(sampleConfig, sourceName: 'late-start.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(host.releaseStart);
    await controller.start();
    final start = controller.startTunnel(confirmRecovery: () async => true);
    await host.startAdmitted.future;
    changes.add(null);
    await pumpEventQueue();
    expect(controller.state.tunnelStatus.preparingStart, isNotNull);
    expect(controller.state.tunnelStartInProgress, isFalse);
    expect(controller.state.operation.busy, isFalse);
    expect(controller.isTunnelStatusPolling, isTrue);
    await controller.runTunnelSecondaryAction(
        confirmRecovery: () async => true);
    expect(host.stopCalls, 1);
    expect(host.stoppedCursor, host.originalCursor);
    host.releaseStart();
    await start;
    expect(controller.state.tunnelStatus.preparingStart, isNull);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopped);
    expect(controller.state.tunnelStartInProgress, isFalse);
    expect(controller.state.operation.busy, isFalse);
    expect(controller.state.operation.error, isNull);
    expect(host.startCalls, 1);
    expect(host.stopCalls, 1);
  });

  for (final language in AppLanguage.values) {
    for (final destination in ['home', 'profiles']) {
      testWidgets(
          'restored preparing owner has a real Cancel ${language.name} $destination',
          (tester) async {
        tester.view.physicalSize = const Size(393, 873);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        final host = _PreparingHost();
        final bridge = _bridge(host);
        await bridge.saveProfile(sampleConfig,
            sourceName: 'durable-prepare.yaml');
        host.admitPreparing();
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
        await tester
            .tap(find.bySemanticsIdentifier('netpilot.nav.$destination'));
        await tester.pumpAndSettle();
        expect(controller.state.tunnelStartInProgress, isFalse);
        expect(controller.state.tunnelStatus.preparingStart, isNotNull);
        expect(find.text(t.preparingConnection), findsWidgets);
        final cancel = find.bySemanticsIdentifier('netpilot.stop_tunnel');
        expect(cancel.hitTestable(), findsOneWidget);
        expect(
            find.bySemanticsIdentifier('netpilot.start_tunnel'), findsNothing);
        await tester.tap(cancel);
        await tester.pumpAndSettle();
        expect(host.stopCalls, 1);
        expect(host.stoppedCursor, host.originalCursor);
        expect(host.startCalls, 0);
        expect(controller.state.tunnelStatus.preparingStart, isNull);
        expect(controller.state.operation.busy, isFalse);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
      });
    }
  }
}

NetPilotBridge _bridge(_PreparingHost host,
        {bool waitForStart = false, Stream<void>? changes}) =>
    testNetPilotBridge(
      tunnelAuthorityChanges: changes,
      controlV1Client: host,
      hostControlCoordinator: HostControlCoordinator(
        client: host,
        maxPollAttempts: waitForStart ? 2 : 1,
        maxAuthorityReadAttempts: 1,
        delay: (_) => host._startRelease.future,
      ),
    );

final class _PreparingHost extends MockNetPilotControlV1Client {
  _PreparingHost() : super(hostBinding: testControlV1HostBinding());

  final originalCursor = TunnelSessionCursorView(
    opaqueId: 'retained-stopped',
    generation: 1,
    revision: 1,
    updatedAt: 2000,
  );
  late TunnelSessionCursorView cursor = originalCursor;
  int generation = 10;
  int startNonce = 1;
  int fingerprintNonce = 1;
  bool preparing = false;
  bool unknownStart = false;
  bool otherOwner = false;
  bool runtimeActive = false;
  bool uncertainStop = false;
  String? baselineProfile;
  HostCommandPhaseView phase = HostCommandPhaseView.preparing;
  int startCalls = 0;
  int stopCalls = 0;
  TunnelSessionCursorView? stoppedCursor;
  NetPilotMutationHandle? stopHandle;
  HostCommandReceiptView? stopReceipt;
  final queriedStops = <String>[];
  final startAdmitted = Completer<void>();
  final _startRelease = Completer<void>();

  HostStateVersionView get version => HostStateVersionView(
        lineage: 'h1:11111111111111111111111111111111',
        generation: generation,
      );

  void advance() => generation += 1;
  void admitPreparing() {
    preparing = true;
    advance();
  }

  void releaseStart() {
    if (!_startRelease.isCompleted) _startRelease.complete();
  }

  NetPilotMutationHandle handle(common.Operation operation, int nonce) =>
      NetPilotMutationHandle(common.MutationRef(
        logicalId:
            'm1:1000:2592001000:${nonce.toRadixString(16).padLeft(32, '0')}',
        operation: operation,
        payloadFingerprint:
            'sha256:${fingerprintNonce.toRadixString(16).padLeft(64, '0')}',
        createdUnixMs: Int64(1000),
        expiresUnixMs: Int64(2592001000),
      ));

  HostCommandReceiptView receipt(NetPilotMutationHandle handle,
          {bool terminal = false,
          bool unknown = false,
          TunnelSessionCursorView? target}) =>
      HostCommandReceiptView(
        handle: handle,
        state: terminal
            ? common.MutationState.MUTATION_STATE_COMMITTED
            : unknown
                ? common.MutationState.MUTATION_STATE_UNKNOWN
                : common.MutationState.MUTATION_STATE_RUNNING,
        phase: terminal
            ? HostCommandPhaseView.settled
            : handle.operation == common.Operation.OPERATION_START_TUNNEL
                ? phase
                : HostCommandPhaseView.dispatched,
        replayed: false,
        targetTunnel: target ?? cursor,
        updatedAt: 3000 + generation,
        terminalAt: terminal ? 3000 + generation : 0,
        terminalError: null,
        hostStateVersion: version,
      );

  TunnelStatusView get status => tunnelStatusFixture(
        session: cursor,
        hostStateVersion: version,
        profileId: baselineProfile,
        hostRuntimeActive: runtimeActive,
        ingressActive: false,
        controlEndpointActive: false,
        nativeOwnerConfirmed: false,
      );

  @override
  Future<HostSnapshotView> getHostSnapshot() async {
    final commands = <HostCommandReceiptView>[
      if (preparing)
        receipt(handle(common.Operation.OPERATION_START_TUNNEL, startNonce),
            unknown: unknownStart),
      if (otherOwner)
        receipt(handle(common.Operation.OPERATION_UPDATE_UI_PREFERENCES, 100)),
      if (stopReceipt != null && !stopReceipt!.isTerminal) stopReceipt!,
    ]..sort((a, b) => a.handle.logicalId.compareTo(b.handle.logicalId));
    return HostSnapshotView(
      durable: HostDurableSnapshotView(
        hostStateVersion: version,
        preferences: const UiPreferencesView(
            language: 'zh-CN', smartRouting: true, generation: 1),
        tunnelLifecycle: status.lifecycle,
        nonterminalPublicCommands: commands,
        dedupeFloorUnixMs: 1,
        capturedUnixMs: 5000,
      ),
      runtime: status.runtime,
    );
  }

  @override
  Future<HostTunnelCommandCommit> startTunnel(
    String profileId, {
    bool? smartRouting,
    String? expectedRoutingPolicySha256,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    startCalls += 1;
    admitPreparing();
    if (!startAdmitted.isCompleted) startAdmitted.complete();
    final admitted = HostTunnelCommandCommit(
      command:
          receipt(handle(common.Operation.OPERATION_START_TUNNEL, startNonce)),
      tunnel: status,
    );
    return admitted;
  }

  @override
  Future<HostTunnelCommandCommit> stopTunnel({
    required TunnelSessionCursorView expectedTunnel,
    required TunnelStopReasonView reason,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    stopCalls += 1;
    expect(expectedTunnel, cursor);
    expect(expectedHostStateVersion, version);
    stoppedCursor = expectedTunnel;
    preparing = false;
    advance();
    stopHandle = handle(common.Operation.OPERATION_STOP_TUNNEL, 200);
    if (uncertainStop) {
      stopReceipt = receipt(stopHandle!, target: expectedTunnel);
      throw NetPilotMutationPendingException(
          handle: stopHandle!, message: 'lost Stop response');
    }
    settleStop();
    return HostTunnelCommandCommit(command: stopReceipt!, tunnel: status);
  }

  void settleStop() {
    advance();
    cursor = TunnelSessionCursorView(
      opaqueId: 'stopped-successor',
      generation: originalCursor.generation + 1,
      revision: 1,
      updatedAt: originalCursor.updatedAt + 10,
    );
    baselineProfile = null;
    stopReceipt = receipt(stopHandle!, terminal: true, target: stoppedCursor);
  }

  @override
  Future<HostCommandReceiptView> queryHostCommand(
      NetPilotMutationHandle handle) async {
    if (handle.operation == common.Operation.OPERATION_STOP_TUNNEL) {
      queriedStops.add(handle.logicalId);
      if (!stopReceipt!.isTerminal) {
        return receipt(handle, unknown: true, target: stoppedCursor);
      }
      return stopReceipt!;
    }
    return receipt(handle, unknown: unknownStart);
  }
}
