import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/control_v1_path_probe_adapter.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/bridge/runtime_helpers.dart';
import 'package:netpilot/diagnostics/startup_self_test_state.dart';
import 'package:netpilot/diagnostics/tunnel_status_refresh_coordinator.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/profile/profile_editor_state.dart';
import 'package:netpilot/profile/profile_hydration_state.dart';
import 'package:netpilot/profile/profile_import_state.dart';

import 'support/control_v1_test_support.dart';

void main() {
  HomeController createController() {
    return HomeController(
      bridge: testNetPilotBridge(),
    );
  }

  test('tab selection publishes one coherent render snapshot', () {
    final controller = createController();
    addTearDown(controller.dispose);
    var notifications = 0;
    controller.addListener(() => notifications++);

    controller.selectRoute(HomeRoute.advancedPolicy);

    expect(controller.state.tabIndex, 2);
    expect(controller.state.operation.busy, isFalse);
    expect(notifications, 1);

    controller.selectRoute(HomeRoute.advancedPolicy);
    expect(notifications, 1);
  });

  test('primary navigation remembers one explicit advanced section', () {
    final controller = createController();
    addTearDown(controller.dispose);

    expect(controller.state.route, HomeRoute.home);
    controller.selectPrimaryDestination(1);
    expect(controller.state.route, HomeRoute.advancedProfiles);

    controller.selectAdvancedSection(2);
    expect(controller.state.route, HomeRoute.advancedRules);
    controller.showHome();
    expect(controller.state.route, HomeRoute.home);

    controller.showAdvanced();
    expect(controller.state.route, HomeRoute.advancedRules);
    expect(() => controller.selectPrimaryDestination(2), throwsRangeError);
    expect(() => controller.selectAdvancedSection(4), throwsRangeError);
  });

  test(
      'advanced tab round trip and full refresh preserve and reselect the built-in policy',
      () async {
    MockBridge.reset();
    final client = _AuthoritativeRoutingPolicyClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'policy-round-trip.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final smart = _builtInPolicySelection('smart-balanced-v1');

    await controller.selectBuiltInPolicy(smart);
    expect(
      controller.state.runtimeConfig?.routingPolicy?.builtIn?.id,
      'smart-balanced-v1',
    );

    controller.selectRoute(HomeRoute.advancedRules);
    controller.showHome();
    expect(
      controller.state.runtimeConfig?.routingPolicy?.builtIn?.id,
      'smart-balanced-v1',
    );

    controller.selectRoute(HomeRoute.advancedDiagnostics);
    await controller.refreshRuntimeData(force: true, full: true);
    controller.showHome();
    expect(
      controller.state.runtimeConfig?.routingPolicy?.builtIn?.id,
      'smart-balanced-v1',
    );

    await controller.selectBuiltInPolicy(smart);
    expect(
      controller.state.runtimeConfig?.routingPolicy?.builtIn?.id,
      'smart-balanced-v1',
    );
    expect(controller.state.operation.error, isNull);
  });

  test('policy confirmation cannot target a replacement Profile', () async {
    MockBridge.reset();
    final client = _AuthoritativeRoutingPolicyClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final first =
        await bridge.saveProfile(sampleConfig, sourceName: 'first.yaml');
    await bridge.saveProfile(
      sampleConfig.replaceFirst('demo-vmess-1', 'second-vmess'),
      sourceName: 'second.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final approval = Completer<bool>();
    final review = controller.reviewAndSelectBuiltInPolicy(
      _builtInPolicySelection('stable-v1'),
      confirmSelection: () => approval.future,
    );
    await controller.selectProfile(
      controller.state.workspace.profiles.singleWhere(
        (profile) => profile.id == first.profileId,
      ),
    );
    final replacementPolicy = controller.state.runtimeConfig!.routingPolicy!;

    approval.complete(true);
    await review;

    expect(client.selectedProfileIds, isEmpty);
    expect(controller.state.workspace.profile?.id, first.profileId);
    expect(controller.state.runtimeConfig?.routingPolicy?.policySha256,
        replacementPolicy.policySha256);
  });

  test('policy confirmation cannot overwrite a newer policy', () async {
    MockBridge.reset();
    final client = _AuthoritativeRoutingPolicyClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(sampleConfig, sourceName: 'policy-owner.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final approval = Completer<bool>();
    final review = controller.reviewAndSelectBuiltInPolicy(
      _builtInPolicySelection('stable-v1'),
      confirmSelection: () => approval.future,
    );
    await controller.selectBuiltInPolicy(
      _builtInPolicySelection('low-latency-v1'),
    );

    approval.complete(true);
    await review;

    expect(client.selectedProfileIds, hasLength(1));
    expect(controller.state.runtimeConfig?.routingPolicy?.builtIn?.id,
        'low-latency-v1');
  });

  for (final outcome in ['accept', 'cancel', 'dispose']) {
    test('policy confirmation $outcome preserves the reviewed owner', () async {
      MockBridge.reset();
      final client = _AuthoritativeRoutingPolicyClient();
      final bridge = testNetPilotBridge(controlV1Client: client);
      await bridge.saveProfile(sampleConfig, sourceName: 'review-policy.yaml');
      final controller = HomeController(bridge: bridge);
      addTearDown(controller.dispose);
      await controller.start();
      final approval = Completer<bool>();
      final review = controller.reviewAndSelectBuiltInPolicy(
        _builtInPolicySelection('stable-v1'),
        confirmSelection: () => approval.future,
      );
      expect(client.selectedProfileIds, isEmpty);
      if (outcome == 'dispose') controller.dispose();

      approval.complete(outcome != 'cancel');
      await review;

      expect(client.selectedProfileIds, hasLength(outcome == 'accept' ? 1 : 0));
      if (outcome == 'accept') {
        expect(controller.state.runtimeConfig?.routingPolicy?.builtIn?.id,
            'stable-v1');
      }
    });
  }

  test('policy confirmation waits for a current Profile and policy owner',
      () async {
    final controller = createController();
    addTearDown(controller.dispose);
    var confirmations = 0;
    await controller.reviewAndSelectBuiltInPolicy(
      _builtInPolicySelection('stable-v1'),
      confirmSelection: () async {
        confirmations += 1;
        return true;
      },
    );
    expect(confirmations, 0);
  });

  test('adaptive routing v1 migration previews, rolls back, then applies v2',
      () async {
    MockBridge.reset();
    final client = _AdaptiveRoutingMigrationClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'adaptive-migration.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    await controller.selectBuiltInPolicy(
      _builtInPolicySelection('smart-balanced-v1'),
    );

    expect(
      controller.state.runtimeConfig?.adaptiveRoutingMigration?.state,
      AdaptiveRoutingMigrationStateView.previewRequired,
    );
    var confirmations = 0;
    await controller.migrateAdaptiveRoutingPolicy(
      confirmPreview: (_) async {
        confirmations += 1;
        return false;
      },
    );
    expect(confirmations, 1);
    expect(controller.state.runtimeConfig?.routingPolicy?.builtIn?.version, 1);
    expect(client.upgradeCalls, 0);

    client.failNextUpgrade = true;
    await controller.migrateAdaptiveRoutingPolicy(
      confirmPreview: (_) async => true,
    );
    expect(controller.state.runtimeConfig?.routingPolicy?.builtIn?.version, 1);
    expect(
      controller.state.runtimeConfig?.adaptiveRoutingMigration?.state,
      AdaptiveRoutingMigrationStateView.previewRequired,
    );
    expect(client.upgradeCalls, 1);

    await controller.migrateAdaptiveRoutingPolicy(
      confirmPreview: (_) async => true,
    );
    expect(controller.state.runtimeConfig?.routingPolicy?.builtIn?.version, 2);
    expect(
      controller.state.runtimeConfig?.adaptiveRoutingMigration?.state,
      AdaptiveRoutingMigrationStateView.applied,
    );
    expect(client.upgradeCalls, 2);
  });

  test('built-in selection first recovers a missing policy projection',
      () async {
    MockBridge.reset();
    final client = _FirstRuntimeRoutingPolicyMissingClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'policy-recovery.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();

    expect(controller.state.runtimeConfig?.routingPolicy, isNull);
    await controller.selectBuiltInPolicy(
      _builtInPolicySelection('smart-balanced-v1'),
    );

    expect(
      controller.state.runtimeConfig?.routingPolicy?.builtIn?.id,
      'smart-balanced-v1',
    );
    expect(controller.state.operation.error, isNull);
  });

  test('returning home resynchronizes a missing current policy', () async {
    MockBridge.reset();
    final client = _FirstRuntimeRoutingPolicyMissingClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'policy-home-resync.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    expect(controller.state.runtimeConfig?.routingPolicy, isNull);

    controller.selectRoute(HomeRoute.advancedRules);
    controller.showHome();
    await pumpEventQueue(times: 20);

    expect(controller.state.route, HomeRoute.home);
    expect(
      controller.state.runtimeConfig?.routingPolicy?.mode,
      RoutingPolicyModeView.custom,
    );
    expect(controller.state.operation.error, isNull);
  });

  test('latest Host diagnostics failure clears the prior page snapshot',
      () async {
    final bridge = _QueuedHostDiagnosticsBridge();
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    bridge.diagnosticsReads.add(
      () async => HostDiagnosticsView(observedAt: 1),
    );

    await controller.syncHostDiagnostics();
    expect(controller.state.hostDiagnostics?.observedAt, 1);

    bridge.diagnosticsReads.add(
      () async => throw StateError('OP218 unavailable'),
    );
    await controller.syncHostDiagnostics();

    expect(controller.state.hostDiagnostics, isNull);
  });

  test('diagnostics periodic refresh preserves full runtime coverage',
      () async {
    MockBridge.reset();
    final client = _RuntimeConfigLimitRecordingClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final profile = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'diagnostics-full-refresh.yaml',
    );
    await bridge.startTunnel(
      profileId: profile.profileId,
      smartRouting: true,
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    await pumpEventQueue(times: 20);
    expect(controller.state.startupSelfTestInProgress, isFalse);
    client.runtimeConfigLimits.clear();

    controller.selectRoute(HomeRoute.advancedDiagnostics);
    await controller.refreshRuntimeData(force: true, full: true);
    expect(client.runtimeConfigLimits.last, (
      runtimeBridgeObservationHardLimit,
      runtimeBridgeMetricSampleHardLimit,
      runtimeBridgeChangeHistoryHardLimit,
    ));

    client.runtimeConfigLimits.clear();
    await controller.refreshRuntimeData();

    expect(client.runtimeConfigLimits, [
      (
        runtimeBridgeObservationHardLimit,
        runtimeBridgeMetricSampleHardLimit,
        runtimeBridgeChangeHistoryHardLimit,
      ),
    ]);
  });

  test('overlapping operations keep busy state until the last completion',
      () async {
    final controller = createController();
    addTearDown(controller.dispose);
    final first = Completer<void>();
    final second = Completer<void>();

    final firstRun = controller.runOperation(() => first.future);
    final secondRun = controller.runOperation(() => second.future);
    expect(controller.state.operation.busy, isTrue);

    first.complete();
    await firstRun;
    expect(controller.state.operation.busy, isTrue);

    second.complete();
    await secondRun;
    expect(controller.state.operation.busy, isFalse);
  });

  test('older overlapping operation error cannot overwrite the latest owner',
      () async {
    final controller = createController();
    addTearDown(controller.dispose);
    final older = Completer<void>();
    final latest = Completer<void>();

    final olderRun = controller.runOperation(
      () => older.future,
      busyPhase: 'older_action',
    );
    final latestRun = controller.runOperation(
      () => latest.future,
      busyPhase: 'latest_action',
    );
    expect(controller.state.operation.busyPhase, 'latest_action');

    older.completeError(StateError('stale older failure'));
    await olderRun;

    expect(controller.state.operation.busy, isTrue);
    expect(controller.state.operation.busyPhase, 'latest_action');
    expect(controller.state.operation.error, isNull);

    latest.complete();
    await latestRun;
    expect(controller.state.operation.busy, isFalse);
  });

  test('latest overlapping operation still reports its error', () async {
    final controller = createController();
    addTearDown(controller.dispose);
    final older = Completer<void>();
    final latest = Completer<void>();

    final olderRun = controller.runOperation(
      () => older.future,
      busyPhase: 'older_action',
    );
    final latestRun = controller.runOperation(
      () => latest.future,
      busyPhase: 'latest_action',
    );

    latest.completeError(StateError('latest failure'));
    await latestRun;

    expect(controller.state.operation.busy, isTrue);
    expect(controller.state.operation.busyPhase, 'latest_action');
    expect(
      controller.state.operation.error?.detail,
      contains('latest failure'),
    );

    older.complete();
    await olderRun;
    expect(controller.state.operation.busy, isFalse);
    expect(
      controller.state.operation.error?.detail,
      contains('latest failure'),
    );
  });

  test(
      'runtime commit keeps its authority effects without replacing a newer operation',
      () async {
    MockBridge.reset();
    final client = _BlockingRuntimePolicyMutationClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'runtime-commit-operation-owner.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseRuntimePolicyMutation);
    await controller.start();

    final policy = controller.state.runtimeConfig!.runtimePolicy.copyWith(
      strategy: 'latency_first',
    );
    final mutation = controller.updateRuntimePolicy(policy);
    await client.runtimePolicyMutationBlocked;

    final newerAction = Completer<void>();
    addTearDown(() {
      if (!newerAction.isCompleted) {
        newerAction.complete();
      }
    });
    final newerRun = controller.runOperation(
      () => newerAction.future,
      busyPhase: 'newer_tunnel_action',
    );
    final newerOperation = controller.state.operation;

    client.releaseRuntimePolicyMutation();
    await mutation;

    expect(controller.state.operation, same(newerOperation));
    expect(controller.state.operation.busyPhase, 'newer_tunnel_action');
    expect(controller.state.operation.notice, isNull);
    expect(controller.isTunnelStatusPolling, isTrue);

    newerAction.complete();
    await newerRun;
  });

  test(
      'advanced toggle confirms built-in conversion and rejects a stale dialog owner',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge(
      controlV1Client: _AuthoritativeRoutingPolicyClient(),
    );
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'advanced-policy-confirmation.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    BuiltInPolicyResolutionView selection(String id) =>
        BuiltInPolicyResolutionView(
          ref: BuiltInPolicyRefView(id: id, version: 1),
          displayNameKey: 'policy.$id.name',
          descriptionKey: 'policy.$id.description',
          iconKey: id,
          displayOrder: 1,
          compatibility: RoutingPolicyCompatibilityView.applicable,
          issues: const [],
          requiresProxyPathSelection: false,
        );
    final smart = selection('smart-balanced-v1');
    final lowLatency = selection('low-latency-v1');
    await controller.selectBuiltInPolicy(smart);
    expect(
      controller.state.runtimeConfig!.routingPolicy!.mode,
      RoutingPolicyModeView.builtIn,
    );

    var noOpConfirmations = 0;
    await controller.setSmartRoutingFromAdvanced(
      controller.state.smartRouting,
      confirmCreateCustomPolicy: () async {
        noOpConfirmations += 1;
        return true;
      },
    );
    await controller.updateRuntimePolicyFromAdvanced(
      controller.state.runtimeConfig!.runtimePolicy,
      confirmCreateCustomPolicy: () async {
        noOpConfirmations += 1;
        return true;
      },
    );
    expect(noOpConfirmations, 0);
    expect(
      controller.state.runtimeConfig!.routingPolicy!.mode,
      RoutingPolicyModeView.builtIn,
    );

    var cancelledConfirmations = 0;
    await controller.setSmartRoutingFromAdvanced(
      false,
      confirmCreateCustomPolicy: () async {
        cancelledConfirmations += 1;
        return false;
      },
    );
    expect(cancelledConfirmations, 1);
    expect(
      controller.state.runtimeConfig!.routingPolicy!.mode,
      RoutingPolicyModeView.builtIn,
    );

    final staleConfirmation = Completer<bool>();
    final staleToggle = controller.setSmartRoutingFromAdvanced(
      false,
      confirmCreateCustomPolicy: () => staleConfirmation.future,
    );
    await controller.selectBuiltInPolicy(lowLatency);
    staleConfirmation.complete(true);
    await staleToggle;
    expect(
      controller.state.runtimeConfig!.routingPolicy!.builtIn?.id,
      'low-latency-v1',
    );

    await controller.setSmartRoutingFromAdvanced(
      false,
      confirmCreateCustomPolicy: () async => true,
    );
    final custom = controller.state.runtimeConfig!.routingPolicy!;
    expect(custom.mode, RoutingPolicyModeView.custom);
    expect(custom.builtIn, isNull);
    expect(custom.dynamicRulesEnabled, isFalse);

    await controller.selectBuiltInPolicy(smart);
    final edited = controller.state.runtimeConfig!.runtimePolicy.copyWith(
      logLevel: 'debug',
    );
    await controller.updateRuntimePolicyFromAdvanced(
      edited,
      confirmCreateCustomPolicy: () async => false,
    );
    expect(
      controller.state.runtimeConfig!.routingPolicy!.mode,
      RoutingPolicyModeView.builtIn,
    );
    await controller.updateRuntimePolicyFromAdvanced(
      edited,
      confirmCreateCustomPolicy: () async => true,
    );
    expect(
      controller.state.runtimeConfig!.routingPolicy!.mode,
      RoutingPolicyModeView.custom,
    );
    expect(controller.state.runtimeConfig!.runtimePolicy.logLevel, 'debug');
  });

  test(
      'runtime apply authority without a commit owner preserves the current operation',
      () async {
    MockBridge.reset();
    final bridge = _QueuedTunnelStatusBridge();
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();

    final unrelatedAction = Completer<void>();
    addTearDown(() {
      if (!unrelatedAction.isCompleted) {
        unrelatedAction.complete();
      }
    });
    final unrelatedRun = controller.runOperation(
      () => unrelatedAction.future,
      busyPhase: 'unrelated_diagnostics_action',
    );
    final unrelatedOperation = controller.state.operation;

    MockBridge.setRuntimeApplyOutcome(
      state: 'pending',
      targetGeneration: 1,
    );
    final statusReadStarted = Completer<void>();
    final statusResponse = Completer<TunnelStatusView>();
    bridge.statusReads.add(() {
      statusReadStarted.complete();
      return statusResponse.future;
    });
    final sync = controller.syncTunnelStatus();
    await statusReadStarted.future;
    statusResponse.complete(MockBridge.tunnelStatusSnapshot);
    await sync;

    expect(
      controller.state.tunnelStatus.lifecycle.artifactApply.state,
      TunnelArtifactApplyStateView.pending,
    );
    expect(controller.isTunnelStatusPolling, isTrue);
    expect(controller.state.operation, same(unrelatedOperation));
    expect(
      controller.state.operation.busyPhase,
      'unrelated_diagnostics_action',
    );
    expect(controller.state.operation.notice, isNull);
    expect(controller.state.operation.error, isNull);

    MockBridge.setRuntimeApplyOutcome(
      state: 'failed',
      targetGeneration: 1,
      error: 'runtime apply failed without a presentation owner',
    );
    await controller.syncTunnelStatus();

    expect(
      controller.state.tunnelStatus.lifecycle.artifactApply.state,
      TunnelArtifactApplyStateView.failed,
    );
    expect(controller.isTunnelStatusPolling, isFalse);
    expect(controller.state.operation, same(unrelatedOperation));
    expect(controller.state.operation.notice, isNull);
    expect(controller.state.operation.error, isNull);

    unrelatedAction.complete();
    await unrelatedRun;
  });

  test('runtime apply status advances the exact local commit owner', () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final profile = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'runtime-apply-operation-owner.yaml',
    );
    await bridge.startTunnel(
      profileId: profile.profileId,
      smartRouting: true,
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    await pumpEventQueue(times: 20);

    final policy = controller.state.runtimeConfig!.runtimePolicy.copyWith(
      strategy: 'latency_first',
    );
    await controller.updateRuntimePolicy(policy);
    expect(
      controller.state.operation.notice?.kind,
      UiMessageKind.runtimeApplyCommitted,
    );
    final committedGeneration =
        controller.state.runtimeConfig!.stateVersion.generation;

    MockBridge.setRuntimeApplyOutcome(
      state: 'pending',
      targetGeneration: committedGeneration,
    );
    await controller.syncTunnelStatus();

    expect(
      controller.state.tunnelStatus.lifecycle.artifactApply.state,
      TunnelArtifactApplyStateView.pending,
    );
    expect(
      controller.state.operation.notice?.kind,
      UiMessageKind.runtimeApplyPending,
    );
    expect(controller.isTunnelStatusPolling, isTrue);

    MockBridge.setRuntimeApplyOutcome(
      state: 'applied',
      targetGeneration: committedGeneration,
      appliedGeneration: committedGeneration,
    );
    await controller.syncTunnelStatus();

    expect(
      controller.state.tunnelStatus.lifecycle.artifactApply.state,
      TunnelArtifactApplyStateView.applied,
    );
    expect(
      controller.state.operation.notice?.kind,
      UiMessageKind.runtimeApplyApplied,
    );
    expect(controller.isTunnelStatusPolling, isFalse);
  });

  test('Stop escapes unrelated busy work and coalesces duplicate commands',
      () async {
    MockBridge.reset();
    final client = _BlockingStopClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final profileId = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'escape-stop.yaml',
    );
    await bridge.startTunnel(
      profileId: profileId.profileId,
      smartRouting: true,
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.syncTunnelStatus();

    final unrelated = Completer<void>();
    final unrelatedRun = controller.runOperation(
      () => unrelated.future,
      busyPhase: 'export_diagnostics',
    );
    expect(controller.state.operation.busy, isTrue);

    final firstStop = controller.stopTunnel();
    await client.stopStarted;
    expect(controller.state.tunnelStopInProgress, isTrue);
    expect(client.stopTunnelCalls, 1);

    await controller.stopTunnel();
    expect(client.stopTunnelCalls, 1);

    client.releaseStop();
    await firstStop;
    expect(client.stopTunnelCalls, 1);
    expect(controller.state.tunnelStopInProgress, isFalse);
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );
    expect(controller.state.operation.busy, isTrue);

    unrelated.complete();
    await unrelatedRun;
    expect(controller.state.operation.busy, isFalse);
  });

  test('Start cannot overtake an unsettled Stop after status reaches stopped',
      () async {
    MockBridge.reset();
    final bridge = _SettledBlockingStopBridge();
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'stop-owner-start-guard.yaml',
    );
    MockBridge.setTunnelStatus(
      state: TunnelLifecycleStateView.running,
      serviceActive: true,
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(bridge.releaseStop);
    await controller.start();

    final stop = controller.stopTunnel();
    await bridge.stopStarted;
    expect(controller.state.tunnelStopInProgress, isTrue);
    await controller.syncTunnelStatus();
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );

    await controller.startTunnel(confirmRecovery: () async => true);
    final startCallsBeforeStopSettled = bridge.startTunnelCalls;

    bridge.releaseStop();
    await stop;
    expect(startCallsBeforeStopSettled, 0);
  });

  test('resume status sync is not lost behind an older active read', () async {
    MockBridge.reset();
    MockBridge.setTunnelStatus(
      state: TunnelLifecycleStateView.running,
      serviceActive: true,
    );
    final running = MockBridge.tunnelStatusSnapshot;
    MockBridge.setTunnelStatus(state: TunnelLifecycleStateView.stopped);
    final stopped = MockBridge.tunnelStatusSnapshot;

    final bridge = _QueuedTunnelStatusBridge();
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    bridge.statusReads.add(() async => running);
    await controller.syncTunnelStatus();
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.running,
    );

    final olderResponse = Completer<TunnelStatusView>();
    final olderStarted = Completer<void>();
    bridge.statusReads.add(() {
      olderStarted.complete();
      return olderResponse.future;
    });
    final older = controller.syncTunnelStatus();
    await olderStarted.future;

    bridge.statusReads.add(() async => stopped);
    controller.handleLifecycle('paused');
    controller.handleLifecycle('resumed');
    olderResponse.complete(running);
    await older;
    for (var attempt = 0;
        attempt < 20 &&
            controller.state.tunnelStatus.lifecycle.state !=
                TunnelLifecycleStateView.stopped;
        attempt += 1) {
      await pumpEventQueue();
    }

    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );
  });

  test(
      'external Host authority changes converge Stop then Start while the App stays resumed',
      () async {
    MockBridge.reset();
    MockBridge.setTunnelStatus(
      state: TunnelLifecycleStateView.running,
      serviceActive: true,
    );
    final authorityChanges = StreamController<void>.broadcast(sync: true);
    final controller = HomeController(
      bridge: testNetPilotBridge(
        tunnelAuthorityChanges: authorityChanges.stream,
      ),
    );
    addTearDown(controller.dispose);
    addTearDown(authorityChanges.close);
    await controller.start();
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.running,
    );

    MockBridge.setTunnelStatus(state: TunnelLifecycleStateView.stopped);
    authorityChanges.add(null);
    await pumpEventQueue(times: 20);
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );

    MockBridge.setTunnelStatus(
      state: TunnelLifecycleStateView.running,
      serviceActive: true,
    );
    authorityChanges.add(null);
    await pumpEventQueue(times: 20);
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.running,
    );
  });

  test('external Host hints defer in background and resume with one fresh read',
      () async {
    MockBridge.reset();
    MockBridge.setTunnelStatus(
      state: TunnelLifecycleStateView.running,
      serviceActive: true,
    );
    final authorityChanges = StreamController<void>.broadcast(sync: true);
    final controller = HomeController(
      bridge: testNetPilotBridge(
        tunnelAuthorityChanges: authorityChanges.stream,
      ),
    );
    addTearDown(controller.dispose);
    addTearDown(authorityChanges.close);
    await controller.start();

    controller.handleLifecycle('paused');
    MockBridge.setTunnelStatus(state: TunnelLifecycleStateView.stopped);
    authorityChanges.add(null);
    await pumpEventQueue(times: 20);
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.running,
    );

    controller.handleLifecycle('resumed');
    await pumpEventQueue(times: 20);
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );
  });

  test('disposing the controller detaches the Host authority event owner',
      () async {
    MockBridge.reset();
    final authorityChanges = StreamController<void>.broadcast(sync: true);
    final controller = HomeController(
      bridge: testNetPilotBridge(
        tunnelAuthorityChanges: authorityChanges.stream,
      ),
    );
    await controller.start();
    expect(authorityChanges.hasListener, isTrue);

    controller.dispose();
    await pumpEventQueue();

    expect(authorityChanges.hasListener, isFalse);
    await authorityChanges.close();
  });

  test('corrupt failed tunnel has an explicit verified recovery action',
      () async {
    MockBridge.reset();
    MockBridge.setTunnelSessionCorrupt();
    final controller = createController();
    addTearDown(controller.dispose);
    await controller.syncTunnelStatus();
    var confirmations = 0;

    await controller.resolveTunnelFailure(
      confirmRecovery: () async {
        confirmations += 1;
        return true;
      },
    );

    expect(confirmations, 1);
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );
    expect(
      controller.state.tunnelStatus.lifecycle.session,
      isA<AbsentTunnelSessionIdentityView>(),
    );
    expect(controller.state.tunnelFailureResolutionInProgress, isFalse);
  });

  test('newer Start cancels an older recovery confirmation owner', () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'recovery-command-owner.yaml',
    );
    MockBridge.setTunnelSessionCorrupt();
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.restoreAppState();
    await controller.syncTunnelStatus();
    final firstConfirmationStarted = Completer<void>();
    final releaseFirstConfirmation = Completer<bool>();

    final first = controller.startTunnel(
      confirmRecovery: () {
        firstConfirmationStarted.complete();
        return releaseFirstConfirmation.future;
      },
    );
    await firstConfirmationStarted.future;
    await controller.startTunnel(confirmRecovery: () async => false);
    releaseFirstConfirmation.complete(true);
    await first;

    expect(
      MockBridge.tunnelStatusSnapshot.lifecycle.state,
      TunnelLifecycleStateView.failed,
    );
    expect(
      MockBridge.tunnelStatusSnapshot.lifecycle.session,
      isA<CorruptTunnelSessionIdentityView>(),
    );
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.failed,
    );
  });

  test('newer Start cancels an older explicit recovery owner', () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'explicit-recovery-command-owner.yaml',
    );
    MockBridge.setTunnelSessionCorrupt();
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.restoreAppState();
    await controller.syncTunnelStatus();
    final recoveryConfirmationStarted = Completer<void>();
    final releaseRecoveryConfirmation = Completer<bool>();

    final recovery = controller.resolveTunnelFailure(
      confirmRecovery: () {
        recoveryConfirmationStarted.complete();
        return releaseRecoveryConfirmation.future;
      },
    );
    await recoveryConfirmationStarted.future;
    await controller.startTunnel(confirmRecovery: () async => false);
    releaseRecoveryConfirmation.complete(true);
    await recovery;

    expect(
      MockBridge.tunnelStatusSnapshot.lifecycle.state,
      TunnelLifecycleStateView.failed,
    );
    expect(
      MockBridge.tunnelStatusSnapshot.lifecycle.session,
      isA<CorruptTunnelSessionIdentityView>(),
    );
    expect(controller.state.tunnelFailureResolutionInProgress, isFalse);
  });

  test('failed tunnel without a session only rechecks Host authority',
      () async {
    MockBridge.reset();
    MockBridge.setTunnelStatus(
      state: TunnelLifecycleStateView.failed,
      failure: const TunnelFailureView.remote(
        code: 13,
        origin: 3,
        message: 'start failed',
        retryable: true,
      ),
    );
    expect(
      MockBridge.tunnelStatusSnapshot.lifecycle.state,
      TunnelLifecycleStateView.failed,
    );
    final controller = createController();
    addTearDown(controller.dispose);
    await controller.syncTunnelStatus();
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.failed,
    );
    var confirmations = 0;

    await controller.resolveTunnelFailure(
      confirmRecovery: () async {
        confirmations += 1;
        return true;
      },
    );

    expect(confirmations, 0);
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.failed,
    );
    expect(
      controller.state.tunnelStatus.lifecycle.session,
      isA<AbsentTunnelSessionIdentityView>(),
    );
    expect(controller.state.tunnelFailureResolutionInProgress, isFalse);
  });

  test('late operation completion cannot notify a disposed controller',
      () async {
    final controller = createController();
    final action = Completer<void>();
    var notifications = 0;
    controller.addListener(() => notifications++);

    final run = controller.runOperation(() => action.future);
    expect(notifications, 1);
    controller.dispose();
    action.completeError(StateError('late failure'));
    await run;

    expect(controller.isActive, isFalse);
    expect(notifications, 1);
  });

  test('dispose is idempotent and prevents new work', () async {
    final controller = createController();
    var invoked = false;

    controller.dispose();
    controller.dispose();
    await controller.runOperation(() async => invoked = true);
    await controller.start();

    expect(invoked, isFalse);
    expect(controller.isActive, isFalse);
  });

  test('active tunnel blocks every config profile mutation entry point',
      () async {
    final controller = createController();
    addTearDown(controller.dispose);
    controller.contentController.text = sampleConfig;
    await controller.syncTunnelStatus();
    await controller.importProfile(
      confirmPreview: (preview) async =>
          ProfileImportSaveDecision(preview.profile.sourceName),
    );
    final runningProfileId = controller.state.workspace.profile!.id;

    await controller.startTunnel(confirmRecovery: () async => true);
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.running,
    );

    final draft = sampleConfig.replaceAll('demo-vmess-1', 'blocked-draft');
    controller.contentController.text = draft;
    var confirmationCount = 0;

    controller.loadSampleProfile();
    await controller.previewProfileArtifact();
    await controller.importProfile(confirmPreview: (preview) async {
      confirmationCount += 1;
      return ProfileImportSaveDecision(preview.profile.sourceName);
    });
    await controller.pickProfileFile(confirmPreview: (preview) async {
      confirmationCount += 1;
      return ProfileImportSaveDecision(preview.profile.sourceName);
    });

    expect(controller.contentController.text, draft);
    expect(controller.state.workspace.profile?.id, runningProfileId);
    expect(confirmationCount, 0);
  });

  test('preview is pure and explicit save updates the stable identity in place',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final profileId = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'stable-edit.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    expect(
      controller.state.workspace.editorBinding?.profileId,
      profileId.profileId,
      reason: controller.state.profileHydration.failure?.cause.toString(),
    );

    controller.contentController.text =
        sampleConfig.replaceFirst('demo-vmess-1', 'edited-vmess');
    await controller.previewProfileArtifact();

    var profiles = await bridge.listProfiles();
    expect(controller.state.workspace.profile?.id, profileId.profileId);
    expect(
      controller.state.workspace.editorBinding?.profileId,
      profileId.profileId,
    );
    expect(controller.state.workspace.compiledPreview.hasPreview, isTrue);
    expect(profiles.profiles, hasLength(1));
    expect(profiles.profiles.single.id, profileId.profileId);
    var content = await bridge.getProfileContent(
      profileId.profileId,
      expectedContentSha256: profiles.profiles.single.contentSha256,
    );
    expect(content.content, isNot(contains('edited-vmess')));

    await controller.saveProfileChanges();

    profiles = await bridge.listProfiles();
    content = await bridge.getProfileContent(
      profileId.profileId,
      expectedContentSha256: profiles.profiles.single.contentSha256,
    );
    expect(content.content, contains('edited-vmess'));
    expect(controller.state.profileEditor.status, ProfileEditorStatus.saved);
  });

  test('new local profile action owns the editor while save hydrates',
      () async {
    MockBridge.reset();
    final client = _BlockNextProfileDetailClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final originalContent =
        sampleConfig.replaceFirst('demo-vmess-1', 'save-owner-original');
    final original = await bridge.saveProfile(
      originalContent,
      sourceName: 'save-owner-original.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseProfileDetailRead);

    await controller.start();
    final submittedContent =
        originalContent.replaceFirst('save-owner-original', 'save-submitted');
    controller.contentController.text = submittedContent;

    client.blockNextProfileDetailRead();
    final save = controller.saveProfileChanges();
    await client.profileDetailReadBlocked;

    controller.loadSampleProfile();
    client.releaseProfileDetailRead();
    await save;

    final profiles = await bridge.listProfiles();
    final savedContent = await bridge.getProfileContent(
      original.profileId,
      expectedContentSha256: profiles.profiles.single.contentSha256,
    );
    expect(savedContent.content, submittedContent);
    expect(controller.state.workspace.profile?.id, original.profileId);
    expect(
      controller.state.workspace.catalogActiveProfileId,
      original.profileId,
    );
    expect(controller.contentController.text, sampleConfig);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
  });

  test('typing while save hydrates remains bound to the saved profile',
      () async {
    MockBridge.reset();
    final client = _BlockNextProfileDetailClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final originalContent =
        sampleConfig.replaceFirst('demo-vmess-1', 'save-typing-original');
    final original = await bridge.saveProfile(
      originalContent,
      sourceName: 'save-typing-original.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseProfileDetailRead);

    await controller.start();
    final submittedContent =
        originalContent.replaceFirst('save-typing-original', 'save-submitted');
    controller.contentController.text = submittedContent;

    client.blockNextProfileDetailRead();
    final save = controller.saveProfileChanges();
    await client.profileDetailReadBlocked;

    final newerDraft =
        submittedContent.replaceFirst('save-submitted', 'save-newer-draft');
    controller.contentController.text = newerDraft;
    client.releaseProfileDetailRead();
    await save;

    final profiles = await bridge.listProfiles();
    final savedContent = await bridge.getProfileContent(
      original.profileId,
      expectedContentSha256: profiles.profiles.single.contentSha256,
    );
    expect(savedContent.content, submittedContent);
    expect(controller.contentController.text, newerDraft);
    expect(
      controller.state.workspace.editorBinding?.profileId,
      original.profileId,
    );
    expect(controller.state.profileEditor.status, ProfileEditorStatus.modified);
  });

  test('new local profile action owns the editor while rename hydrates',
      () async {
    MockBridge.reset();
    final client = _BlockNextProfileDetailClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'rename-owner-original.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseProfileDetailRead);

    await controller.start();
    final original = controller.state.workspace.profiles.single;

    client.blockNextProfileDetailRead();
    final rename = controller.renameProfile(
      original,
      requestName: () async => 'rename-owner-committed.yaml',
    );
    await client.profileDetailReadBlocked;

    controller.loadSampleProfile();
    client.releaseProfileDetailRead();
    await rename;

    final profiles = await bridge.listProfiles();
    expect(profiles.profiles.single.sourceName, 'rename-owner-committed.yaml');
    expect(
      controller.state.workspace.profile?.sourceName,
      'rename-owner-committed.yaml',
    );
    expect(controller.contentController.text, sampleConfig);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
  });

  test('new local profile action owns the editor while delete hydrates',
      () async {
    MockBridge.reset();
    final client = _BlockNextCatalogReadClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'delete-owner-original.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseCatalogRead);

    await controller.start();
    final original = controller.state.workspace.profiles.single;

    client.blockNextCatalogRead();
    final delete = controller.deleteProfile(
      original,
      confirmDelete: () async => true,
    );
    await client.catalogReadBlocked;

    controller.loadSampleProfile();
    client.releaseCatalogRead();
    await delete;

    final profiles = await bridge.listProfiles();
    expect(profiles.profiles, isEmpty);
    expect(controller.state.workspace.profile, isNull);
    expect(controller.contentController.text, sampleConfig);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
  });

  test('typing while delete hydrates keeps the text as a detached draft',
      () async {
    MockBridge.reset();
    final client = _BlockNextCatalogReadClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'delete-typing-original.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseCatalogRead);

    await controller.start();
    final original = controller.state.workspace.profiles.single;

    client.blockNextCatalogRead();
    final delete = controller.deleteProfile(
      original,
      confirmDelete: () async => true,
    );
    await client.catalogReadBlocked;

    final newerDraft =
        sampleConfig.replaceFirst('demo-vmess-1', 'delete-newer-draft');
    controller.contentController.text = newerDraft;
    client.releaseCatalogRead();
    await delete;

    expect((await bridge.listProfiles()).profiles, isEmpty);
    expect(controller.state.workspace.profile, isNull);
    expect(controller.contentController.text, newerDraft);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
  });

  test('failed pre-save preview leaves the bound profile untouched', () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final profileId = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'preview-failure.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();

    controller.contentController.text =
        sampleConfig.replaceFirst('demo-vmess-1', 'must-not-save');
    MockBridge.setOperationError(
      common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
      'preview rejected',
    );

    await controller.saveProfileChanges();

    final profiles = await bridge.listProfiles();
    final content = await bridge.getProfileContent(
      profileId.profileId,
      expectedContentSha256: profiles.profiles.single.contentSha256,
    );
    expect(content.content, isNot(contains('must-not-save')));
    expect(controller.state.profileEditor.status, ProfileEditorStatus.modified);
    expect(controller.state.workspace.compiledPreview.hasPreview, isFalse);
    expect(
        controller.state.operation.error?.detail, contains('preview rejected'));
  });

  test('editing after preview immediately invalidates its artifact', () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    await bridge.saveProfile(sampleConfig, sourceName: 'invalidate.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();

    controller.contentController.text =
        sampleConfig.replaceFirst('demo-vmess-1', 'previewed');
    await controller.previewProfileArtifact();
    expect(controller.state.workspace.compiledPreview.hasPreview, isTrue);

    controller.contentController.text =
        controller.contentController.text.replaceFirst('previewed', 'changed');

    expect(controller.state.workspace.compiledPreview.hasPreview, isFalse);
  });

  test('previewing a detached sample creates nothing until import is confirmed',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final originalId = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'existing.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    controller.loadSampleProfile();
    expect(controller.state.workspace.editorBinding, isNull);

    await controller.previewProfileArtifact();

    var profiles = await bridge.listProfiles();
    expect(controller.state.workspace.profile?.id, originalId.profileId);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.state.workspace.compiledPreview.hasPreview, isTrue);
    expect(profiles.profiles, hasLength(1));

    await controller.importProfile(
      confirmPreview: (_) async => ProfileImportSaveDecision('Detached sample'),
    );

    final createdId = controller.state.workspace.profile!.id;
    profiles = await bridge.listProfiles();
    expect(createdId, isNot(originalId.profileId));
    expect(controller.state.workspace.editorBinding?.profileId, createdId);
    expect(profiles.profiles, hasLength(2));
    expect(
      profiles.profiles
          .singleWhere((summary) => summary.id == createdId)
          .sourceName,
      'Detached sample',
    );
  });

  test('joining an active import does not invalidate its editor owner',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    controller.contentController.text = sampleConfig;
    final confirmationStarted = Completer<void>();
    final releaseConfirmation = Completer<ProfileImportDecision?>();
    var firstConfirmationCount = 0;
    var duplicateConfirmationCount = 0;

    final first = controller.importProfile(
      confirmPreview: (_) {
        firstConfirmationCount += 1;
        confirmationStarted.complete();
        return releaseConfirmation.future;
      },
    );
    await confirmationStarted.future;
    final duplicate = controller.importProfile(
      confirmPreview: (preview) async {
        duplicateConfirmationCount += 1;
        return ProfileImportSaveDecision(preview.profile.sourceName);
      },
    );
    await Future<void>.delayed(Duration.zero);

    expect(firstConfirmationCount, 1);
    expect(duplicateConfirmationCount, 0);

    releaseConfirmation.complete(
      ProfileImportSaveDecision(bridge.inlineProfileSourceName),
    );
    await Future.wait([first, duplicate]);

    final profiles = await bridge.listProfiles();
    expect(profiles.profiles, hasLength(1));
    expect(
      controller.state.workspace.profile?.id,
      profiles.profiles.single.id,
    );
    expect(
      controller.state.workspace.editorBinding?.profileId,
      profiles.profiles.single.id,
    );
    expect(controller.contentController.text, sampleConfig);
  });

  test('stale import preview cannot save after the catalog changes', () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'existing.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    final reviewedSummary = controller.state.workspace.profiles.single;

    await controller.importProfile(
      confirmPreview: (preview) async {
        expect(preview.hasExactContentMatch, isTrue);
        await controller.renameProfile(
          reviewedSummary,
          requestName: () async => 'renamed-during-preview.yaml',
        );
        return ProfileImportSaveDecision(preview.profile.sourceName);
      },
    );

    final profiles = await bridge.listProfiles();
    expect(profiles.profiles, hasLength(1));
    expect(profiles.profiles.single.sourceName, 'renamed-during-preview.yaml');
  });

  test(
      'duplicate import keeps an already active existing profile without write',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final existing = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'Existing profile',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    final before = await bridge.listProfiles();
    await controller.importProfile(
      confirmPreview: (preview) async {
        final match = preview.exactContentMatches.single;
        expect(match.id, existing.profileId);
        expect(match.active, isTrue);
        return ProfileImportUseExistingDecision(match.id);
      },
    );

    final after = await bridge.listProfiles();
    expect(after.profiles, hasLength(1));
    expect(after.activeProfileId, existing.profileId);
    expect(after.stateVersion, before.stateVersion);
    expect(controller.state.workspace.profile?.id, existing.profileId);
    expect(controller.state.operation.error, isNull);
  });

  test('duplicate import activates an inactive existing profile without copy',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final existing = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'Existing profile',
    );
    final current = await bridge.saveProfile(
      sampleConfig.replaceFirst('demo-vmess-1', 'different-current-node'),
      sourceName: 'Current profile',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    expect(controller.state.workspace.profile?.id, current.profileId);
    controller.contentController.text = sampleConfig;

    await controller.importProfile(
      confirmPreview: (preview) async {
        final match = preview.exactContentMatches.single;
        expect(match.id, existing.profileId);
        expect(match.active, isFalse);
        return ProfileImportUseExistingDecision(match.id);
      },
    );

    final profiles = await bridge.listProfiles();
    expect(profiles.profiles, hasLength(2));
    expect(profiles.activeProfileId, existing.profileId);
    expect(controller.state.workspace.profile?.id, existing.profileId);
    expect(
      controller.state.workspace.editorBinding?.profileId,
      existing.profileId,
    );
    expect(controller.contentController.text, sampleConfig);
    expect(controller.state.operation.error, isNull);
  });

  test('profile import keeps editor changes made while save hydration waits',
      () async {
    MockBridge.reset();
    final client = _BlockNextProfileDetailClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final originalContent =
        sampleConfig.replaceFirst('demo-vmess-1', 'import-owner-original');
    final original = await bridge.saveProfile(
      originalContent,
      sourceName: 'import-owner-original.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseProfileDetailRead);

    await controller.start();
    final submittedContent =
        originalContent.replaceFirst('import-owner-original', 'import-copy');
    controller.contentController.text = submittedContent;

    client.blockNextProfileDetailRead();
    final import = controller.importProfile(
      confirmPreview: (preview) async =>
          ProfileImportSaveDecision(preview.profile.sourceName),
    );
    await client.profileDetailReadBlocked;

    final newerDraft =
        submittedContent.replaceFirst('import-copy', 'import-newer-draft');
    controller.contentController.text = newerDraft;
    client.releaseProfileDetailRead();
    await import;

    expect(controller.state.workspace.profile?.id, isNot(original.profileId));
    expect(
      controller.state.workspace.catalogActiveProfileId,
      controller.state.workspace.profile?.id,
    );
    expect(controller.contentController.text, newerDraft);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
  });

  test('profile import keeps editor changes made during preview confirmation',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final originalContent =
        sampleConfig.replaceFirst('demo-vmess-1', 'import-confirm-original');
    final original = await bridge.saveProfile(
      originalContent,
      sourceName: 'import-confirm-original.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    final submittedContent = originalContent.replaceFirst(
      'import-confirm-original',
      'import-confirm-copy',
    );
    controller.contentController.text = submittedContent;
    final newerDraft = submittedContent.replaceFirst(
      'import-confirm-copy',
      'import-confirm-newer-draft',
    );

    await controller.importProfile(
      confirmPreview: (preview) async {
        controller.contentController.text = newerDraft;
        return ProfileImportSaveDecision(preview.profile.sourceName);
      },
    );

    expect(controller.state.workspace.profile?.id, isNot(original.profileId));
    expect(
      controller.state.workspace.catalogActiveProfileId,
      controller.state.workspace.profile?.id,
    );
    expect(controller.contentController.text, newerDraft);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
  });

  test('starting with a draft uses the saved active profile without persisting',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final originalContent =
        sampleConfig.replaceFirst('demo-vmess-1', 'saved-vmess');
    final originalId = await bridge.saveProfile(
      originalContent,
      sourceName: 'saved-active.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    controller.loadSampleProfile();
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
    expect(controller.state.workspace.profile?.id, originalId.profileId);

    await controller.startTunnel(confirmRecovery: () async => true);

    final profiles = await bridge.listProfiles();
    final status = await bridge.tunnelStatus();
    expect(profiles.profiles, hasLength(1));
    expect(profiles.profiles.single.id, originalId.profileId);
    expect(status.lifecycle.profileId, originalId.profileId);
  });

  test('discarding a draft restores the authoritative saved editor binding',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final originalContent =
        sampleConfig.replaceFirst('demo-vmess-1', 'saved-vmess');
    final originalId = await bridge.saveProfile(
      originalContent,
      sourceName: 'saved-active.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    controller.loadSampleProfile();
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);

    await controller.discardProfileChanges();

    expect(controller.contentController.text, originalContent);
    expect(controller.state.workspace.profile?.id, originalId.profileId);
    expect(
      controller.state.workspace.editorBinding?.profileId,
      originalId.profileId,
    );
    expect(controller.state.profileEditor.status, ProfileEditorStatus.saved);
    expect((await bridge.listProfiles()).profiles, hasLength(1));
  });

  test('discard result cannot overwrite editor changes made while it waits',
      () async {
    MockBridge.reset();
    final client = _BlockNextProfileDetailClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final originalContent =
        sampleConfig.replaceFirst('demo-vmess-1', 'saved-vmess');
    await bridge.saveProfile(
      originalContent,
      sourceName: 'saved-active.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    controller.contentController.text =
        originalContent.replaceFirst('saved-vmess', 'discarded-draft');
    expect(controller.state.profileEditor.status, ProfileEditorStatus.modified);

    client.blockNextProfileDetailRead();
    final discard = controller.discardProfileChanges();
    await client.profileDetailReadBlocked;

    final newerDraft =
        originalContent.replaceFirst('saved-vmess', 'newer-draft');
    controller.contentController.text = newerDraft;
    client.releaseProfileDetailRead();
    await discard;

    expect(controller.contentController.text, newerDraft);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.modified);
  });

  test('new profile action supersedes a pending discard result', () async {
    MockBridge.reset();
    final client = _BlockNextProfileDetailClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final originalContent =
        sampleConfig.replaceFirst('demo-vmess-1', 'saved-vmess');
    await bridge.saveProfile(
      originalContent,
      sourceName: 'saved-active.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    controller.contentController.text =
        originalContent.replaceFirst('saved-vmess', 'discarded-draft');

    client.blockNextProfileDetailRead();
    final discard = controller.discardProfileChanges();
    await client.profileDetailReadBlocked;

    controller.loadSampleProfile();
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
    client.releaseProfileDetailRead();
    await discard;

    expect(controller.contentController.text, sampleConfig);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
  });

  test('profile selection preserves editor changes made while hydration waits',
      () async {
    MockBridge.reset();
    final client = _BlockNextProfileDetailClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final firstContent =
        sampleConfig.replaceFirst('demo-vmess-1', 'first-profile');
    final secondContent =
        sampleConfig.replaceFirst('demo-vmess-1', 'second-profile');
    final first = await bridge.saveProfile(
      firstContent,
      sourceName: 'first-profile.yaml',
    );
    final second = await bridge.saveProfile(
      secondContent,
      sourceName: 'second-profile.yaml',
    );
    await bridge.activateProfile(first.profileId);
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseProfileDetailRead);

    await controller.start();
    expect(controller.state.workspace.profile?.id, first.profileId);
    final target = controller.state.workspace.profiles.singleWhere(
      (summary) => summary.id == second.profileId,
    );

    client.blockNextProfileDetailRead();
    final selection = controller.selectProfile(target);
    await client.profileDetailReadBlocked;

    final newerDraft =
        firstContent.replaceFirst('first-profile', 'newer-local-draft');
    controller.contentController.text = newerDraft;
    client.releaseProfileDetailRead();
    await selection;

    expect(controller.state.workspace.profile?.id, second.profileId);
    expect(controller.state.workspace.catalogActiveProfileId, second.profileId);
    expect(controller.contentController.text, newerDraft);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
  });

  test('new local profile action owns the editor while selection hydrates',
      () async {
    MockBridge.reset();
    final client = _BlockNextProfileDetailClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final first = await bridge.saveProfile(
      sampleConfig.replaceFirst('demo-vmess-1', 'selection-first'),
      sourceName: 'selection-first.yaml',
    );
    final second = await bridge.saveProfile(
      sampleConfig.replaceFirst('demo-vmess-1', 'selection-second'),
      sourceName: 'selection-second.yaml',
    );
    await bridge.activateProfile(first.profileId);
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseProfileDetailRead);

    await controller.start();
    final target = controller.state.workspace.profiles.singleWhere(
      (summary) => summary.id == second.profileId,
    );

    client.blockNextProfileDetailRead();
    final selection = controller.selectProfile(target);
    await client.profileDetailReadBlocked;

    controller.loadSampleProfile();
    client.releaseProfileDetailRead();
    await selection;

    expect(controller.state.workspace.profile?.id, second.profileId);
    expect(controller.state.workspace.catalogActiveProfileId, second.profileId);
    expect(controller.contentController.text, sampleConfig);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
  });

  test('failed profile hydration preserves Host Stop and later Profile retry',
      () async {
    MockBridge.reset();
    final client = _FailOnceProfileContentClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'running-hydration-failure.yaml',
    );
    await bridge.startTunnel(profileId: saved.profileId, smartRouting: true);
    client.failNextContentRead = true;
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();

    expect(controller.state.workspace.profile, isNull);
    expect(controller.state.profileHydration.status,
        ProfileHydrationStatus.failed);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.running);

    await controller.runTunnelSecondaryAction(
        confirmRecovery: () async => false);
    await controller.syncTunnelStatus();

    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopped);
    expect(controller.state.workspace.profile, isNull);
    expect(controller.state.workspace.profiles.single.id, saved.profileId);

    await controller.retryProfileHydration();

    expect(controller.state.workspace.profile?.id, saved.profileId);
    expect(
        controller.state.profileHydration.status, ProfileHydrationStatus.ready);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopped);
  });

  test('failed active-profile hydration keeps catalog visible and retries',
      () async {
    MockBridge.reset();
    final client = _FailOnceProfileContentClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final profileId = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'restore-retry.yaml',
    );
    client.failNextContentRead = true;
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();

    expect(controller.state.workspace.profiles, hasLength(1));
    expect(controller.state.workspace.profile, isNull);
    expect(
      controller.state.profileHydration.status,
      ProfileHydrationStatus.failed,
    );
    expect(
      controller.state.profileHydration.phase,
      ProfileHydrationPhase.content,
    );
    expect(controller.state.profileHydration.canRetry, isTrue);

    await controller.retryProfileHydration();

    expect(controller.state.workspace.profile?.id, profileId.profileId);
    expect(
      controller.state.profileHydration.status,
      ProfileHydrationStatus.ready,
    );
    expect(controller.state.profileEditor.status, ProfileEditorStatus.saved);
    expect(client.profileContentReadCount, 2);
  });

  test('hydration retry failure cannot overwrite a newer operation owner',
      () async {
    MockBridge.reset();
    final client = _FailOnceProfileContentClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'retry-operation-owner.yaml',
    );
    client.failNextContentRead = true;
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseProfileContentRead);
    await controller.start();
    expect(controller.state.profileHydration.canRetry, isTrue);

    client.blockNextProfileContentRead();
    client.failBlockedContentReadAfterRelease = true;
    final retry = controller.retryProfileHydration();
    await client.profileContentReadBlocked;

    final newerAction = Completer<void>();
    final newerRun = controller.runOperation(
      () => newerAction.future,
      busyPhase: 'newer_tunnel_action',
    );
    final newerOperation = controller.state.operation;

    client.releaseProfileContentRead();
    await retry;

    expect(
      controller.state.profileHydration.status,
      ProfileHydrationStatus.failed,
    );
    expect(controller.state.operation, same(newerOperation));
    expect(controller.state.operation.busyPhase, 'newer_tunnel_action');
    expect(controller.state.operation.error, isNull);

    newerAction.complete();
    await newerRun;
  });

  test('typing while initial profile hydration waits keeps a detached draft',
      () async {
    MockBridge.reset();
    final client = _FailOnceProfileContentClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final profileId = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'restore-editor-owner.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseProfileContentRead);

    client.blockNextProfileContentRead();
    final start = controller.start();
    await client.profileContentReadBlocked;

    final newerDraft =
        sampleConfig.replaceFirst('demo-vmess-1', 'startup-newer-draft');
    controller.contentController.text = newerDraft;
    client.releaseProfileContentRead();
    await start;

    expect(controller.state.workspace.profile?.id, profileId.profileId);
    expect(
      controller.state.workspace.catalogActiveProfileId,
      profileId.profileId,
    );
    expect(controller.contentController.text, newerDraft);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
    expect(
      controller.state.profileHydration.status,
      ProfileHydrationStatus.ready,
    );
  });

  test('typing while profile hydration retry waits keeps a detached draft',
      () async {
    MockBridge.reset();
    final client = _FailOnceProfileContentClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final profileId = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'retry-editor-owner.yaml',
    );
    client.failNextContentRead = true;
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseProfileContentRead);
    await controller.start();

    client.blockNextProfileContentRead();
    final retry = controller.retryProfileHydration();
    await client.profileContentReadBlocked;

    final newerDraft =
        sampleConfig.replaceFirst('demo-vmess-1', 'retry-newer-draft');
    controller.contentController.text = newerDraft;
    client.releaseProfileContentRead();
    await retry;

    expect(controller.state.workspace.profile?.id, profileId.profileId);
    expect(
      controller.state.workspace.catalogActiveProfileId,
      profileId.profileId,
    );
    expect(controller.contentController.text, newerDraft);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
    expect(
      controller.state.profileHydration.status,
      ProfileHydrationStatus.ready,
    );
    expect(client.profileContentReadCount, 2);
  });

  test('Start skips redundant catalog refresh and later profile edits win',
      () async {
    MockBridge.reset();
    final client = _CatalogReadCountingClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final profileId = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'before-start.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final readsAfterRestore = client.catalogReadCount;

    await controller.startTunnel(confirmRecovery: () async => true);
    await controller.stopTunnel();
    expect(client.catalogReadCount, readsAfterRestore);

    await controller.renameProfile(
      controller.state.workspace.profiles.single,
      requestName: () async => 'after-start.yaml',
    );
    final savedContent =
        sampleConfig.replaceFirst('demo-vmess-1', 'saved-after-start');
    controller.contentController.text = savedContent;
    await controller.saveProfileChanges();
    final committedVersion = controller.state.workspace.catalogStateVersion;
    final committedHash = controller.state.workspace.profile?.contentSha256;

    expect(controller.state.workspace.profile?.id, profileId.profileId);
    expect(
      controller.state.workspace.profile?.sourceName,
      'after-start.yaml',
    );
    expect(controller.state.workspace.profile?.contentSha256, committedHash);
    expect(controller.state.workspace.catalogStateVersion, committedVersion);
    expect(
      controller.state.workspace.profiles.single.sourceName,
      'after-start.yaml',
    );
    final authoritative = await bridge.getProfileContent(
      profileId.profileId,
      expectedContentSha256: committedHash!,
    );
    expect(authoritative.content, savedContent);
  });

  test('profile changes committed while Start is pending survive its result',
      () async {
    MockBridge.reset();
    final startRequest = Completer<void>();
    final releaseStart = Completer<void>();
    addTearDown(() {
      if (!releaseStart.isCompleted) {
        releaseStart.complete();
      }
    });
    final client = testMockControlV1Client(
      beforeStartTunnel: () async {
        startRequest.complete();
        await releaseStart.future;
      },
    );
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'before-pending-start.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();

    final start = controller.startTunnel(confirmRecovery: () async => true);
    await startRequest.future;
    await controller.renameProfile(
      controller.state.workspace.profiles.single,
      requestName: () async => 'during-pending-start.yaml',
    );
    expect(
      controller.state.workspace.profile?.sourceName,
      'during-pending-start.yaml',
    );

    releaseStart.complete();
    await start;

    expect(
      controller.state.workspace.profile?.sourceName,
      'during-pending-start.yaml',
    );
    expect(
      controller.state.workspace.profiles.single.sourceName,
      'during-pending-start.yaml',
    );
  });

  test('late Start result preserves a newer tab selection', () async {
    MockBridge.reset();
    final startRequest = Completer<void>();
    final releaseStart = Completer<void>();
    addTearDown(() {
      if (!releaseStart.isCompleted) {
        releaseStart.complete();
      }
    });
    final client = testMockControlV1Client(
      beforeStartTunnel: () async {
        startRequest.complete();
        await releaseStart.future;
      },
    );
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'pending-start-tab-owner.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();

    final start = controller.startTunnel(
      confirmRecovery: () async => true,
      tabIndexAfterStart: 0,
    );
    await startRequest.future;
    controller.selectTab(2);
    expect(controller.state.tabIndex, 2);

    releaseStart.complete();
    await start;

    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.running,
    );
    expect(controller.state.tabIndex, 2);
  });

  test('stale profile rename review cannot overwrite a newer summary',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'before-review.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final reviewed = controller.state.workspace.profiles.single;

    await controller.renameProfile(
      reviewed,
      requestName: () async {
        await controller.renameProfile(
          reviewed,
          requestName: () async => 'newer-name.yaml',
        );
        return 'stale-name.yaml';
      },
    );

    expect(
      controller.state.workspace.profiles.single.sourceName,
      'newer-name.yaml',
    );
    expect(
      (await bridge.listProfiles()).profiles.single.sourceName,
      'newer-name.yaml',
    );
  });

  test('stale profile delete confirmation cannot delete a changed summary',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'before-delete-confirmation.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final reviewed = controller.state.workspace.profiles.single;

    await controller.deleteProfile(
      reviewed,
      confirmDelete: () async {
        await controller.renameProfile(
          reviewed,
          requestName: () async => 'changed-before-delete.yaml',
        );
        return true;
      },
    );

    expect(controller.state.workspace.profiles, hasLength(1));
    expect(
      controller.state.workspace.profiles.single.sourceName,
      'changed-before-delete.yaml',
    );
    expect((await bridge.listProfiles()).profiles, hasLength(1));
  });

  test(
      'manual profile success cancels old same-ID/hash hydration from an older catalog',
      () async {
    MockBridge.reset();
    final client = _BlockedFirstProfileContentClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'before-hydration.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.syncTunnelStatus();

    client.blockNextProfileContentRead();
    final restore = controller.restoreAppState();
    await client.profileContentReadBlocked;
    final oldVersion = controller.state.workspace.catalogStateVersion;
    final record = controller.state.workspace.profiles.single;

    await controller.renameProfile(
      record,
      requestName: () async => 'after-hydration.yaml',
    );
    expect(
      client.profileContentReadCount,
      2,
      reason: 'rename hydrates the active profile missing during stale restore',
    );
    await controller.selectProfile(
      controller.state.workspace.profiles.single,
    );
    final committedVersion = controller.state.workspace.catalogStateVersion;
    expect(committedVersion, isNot(oldVersion));
    expect(
      controller.state.profileHydration.status,
      ProfileHydrationStatus.ready,
    );
    expect(
      controller.state.profileHydration.catalogStateVersion,
      committedVersion,
    );

    client.releaseProfileContentRead();
    await restore;

    expect(
      controller.state.workspace.profile?.sourceName,
      'after-hydration.yaml',
    );
    expect(controller.state.workspace.catalogStateVersion, committedVersion);
    expect(
      controller.state.profileHydration.catalogStateVersion,
      committedVersion,
    );
    expect(client.profileContentReadCount, 3);
  });

  test('sample load replaces a stale catalog-loading restore', () async {
    MockBridge.reset();
    final client = _BlockNextCatalogReadClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved = await bridge.saveProfile(
      sampleConfig.replaceFirst('demo-vmess-1', 'saved-catalog-vmess'),
      sourceName: 'catalog-loading.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseCatalogRead);
    await controller.syncTunnelStatus();

    client.blockNextCatalogRead();
    final staleRestore = controller.restoreAppState();
    await client.catalogReadBlocked;
    expect(
      controller.state.profileHydration.status,
      ProfileHydrationStatus.catalogLoading,
    );

    controller.loadSampleProfile();
    await _pumpUntilProfileHydration(
      controller,
      ProfileHydrationStatus.ready,
    );

    expect(controller.state.workspace.profile?.id, saved.profileId);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.contentController.text, sampleConfig);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);

    client.releaseCatalogRead();
    await staleRestore;

    expect(
      controller.state.profileHydration.status,
      ProfileHydrationStatus.ready,
    );
    expect(controller.state.workspace.profile?.id, saved.profileId);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.contentController.text, sampleConfig);
  });

  test('scheduled hydration failure cannot overwrite a newer operation owner',
      () async {
    MockBridge.reset();
    final client = _StaleThenFailRecoveryCatalogClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig.replaceFirst('demo-vmess-1', 'recovery-owner-vmess'),
      sourceName: 'recovery-owner.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseStaleCatalogRead);
    addTearDown(client.releaseRecoveryCatalogRead);
    await controller.syncTunnelStatus();

    client.arm();
    final staleRestore = controller.restoreAppState();
    await client.staleCatalogReadBlocked;
    expect(
      controller.state.profileHydration.status,
      ProfileHydrationStatus.catalogLoading,
    );

    controller.loadSampleProfile();
    await client.recoveryCatalogReadBlocked;

    final newerAction = Completer<void>();
    final newerRun = controller.runOperation(
      () => newerAction.future,
      busyPhase: 'newer_tunnel_action',
    );
    final newerOperation = controller.state.operation;

    client.releaseRecoveryCatalogRead();
    await _pumpUntilProfileHydration(
      controller,
      ProfileHydrationStatus.failed,
    );

    expect(
      controller.state.profileHydration.status,
      ProfileHydrationStatus.failed,
    );
    expect(controller.state.operation, same(newerOperation));
    expect(controller.state.operation.busyPhase, 'newer_tunnel_action');
    expect(controller.state.operation.error, isNull);

    newerAction.complete();
    await newerRun;
    client.releaseStaleCatalogRead();
    await staleRestore;
  });

  test('sample load replaces a stale OP130 hydration', () async {
    MockBridge.reset();
    final client = _BlockNextProfileDetailClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved = await bridge.saveProfile(
      sampleConfig.replaceFirst('demo-vmess-1', 'saved-detail-vmess'),
      sourceName: 'detail-hydrating.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseProfileDetailRead);
    await controller.syncTunnelStatus();

    client.blockNextProfileDetailRead();
    final staleRestore = controller.restoreAppState();
    await client.profileDetailReadBlocked;
    expect(
      controller.state.profileHydration.status,
      ProfileHydrationStatus.hydrating,
    );

    controller.loadSampleProfile();
    await _pumpUntilProfileHydration(
      controller,
      ProfileHydrationStatus.ready,
    );

    expect(client.profileDetailReadCount, 2);
    expect(controller.state.workspace.profile?.id, saved.profileId);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.contentController.text, sampleConfig);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);

    client.releaseProfileDetailRead();
    await staleRestore;

    expect(
      controller.state.profileHydration.status,
      ProfileHydrationStatus.ready,
    );
    expect(controller.state.workspace.profile?.id, saved.profileId);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.contentController.text, sampleConfig);
  });

  test('picking a file never overwrites the currently selected profile',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final originalContent =
        sampleConfig.replaceFirst('demo-vmess-1', 'original-vmess');
    final originalId = await bridge.saveProfile(
      originalContent,
      sourceName: 'existing.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    expect(controller.contentController.text, originalContent);
    await controller.pickProfileFile(confirmPreview: (preview) async {
      expect(controller.contentController.text, originalContent);
      expect(
        controller.state.workspace.editorBinding?.profileId,
        originalId.profileId,
      );
      return ProfileImportSaveDecision(preview.profile.sourceName);
    });

    final pickedId = controller.state.workspace.profile!.id;
    final profiles = await bridge.listProfiles();
    expect(pickedId, isNot(originalId.profileId));
    expect(controller.state.workspace.editorBinding?.profileId, pickedId);
    expect(controller.contentController.text, sampleConfig);
    expect(profiles.profiles, hasLength(2));
  });

  test('picked import keeps editor changes made while save hydration waits',
      () async {
    MockBridge.reset();
    final client = _BlockNextProfileDetailClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final original = await bridge.saveProfile(
      sampleConfig.replaceFirst('demo-vmess-1', 'picked-owner-original'),
      sourceName: 'picked-owner-original.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseProfileDetailRead);

    await controller.start();
    client.blockNextProfileDetailRead();
    final picked = controller.pickProfileFile(
      confirmPreview: (preview) async =>
          ProfileImportSaveDecision(preview.profile.sourceName),
    );
    await client.profileDetailReadBlocked;

    final newerDraft =
        sampleConfig.replaceFirst('demo-vmess-1', 'picked-newer-draft');
    controller.contentController.text = newerDraft;
    client.releaseProfileDetailRead();
    await picked;

    expect(controller.state.workspace.profile?.id, isNot(original.profileId));
    expect(
      controller.state.workspace.catalogActiveProfileId,
      controller.state.workspace.profile?.id,
    );
    expect(controller.contentController.text, newerDraft);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
  });

  test('late picked import preserves a newer tab selection', () async {
    MockBridge.reset();
    final client = _BlockNextProfileDetailClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseProfileDetailRead);

    await controller.start();
    client.blockNextProfileDetailRead();
    final picked = controller.pickProfileFile(
      confirmPreview: (preview) async =>
          ProfileImportSaveDecision(preview.profile.sourceName),
      tabIndexAfterImport: 0,
    );
    await client.profileDetailReadBlocked;

    controller.selectTab(3);
    expect(controller.state.tabIndex, 3);

    client.releaseProfileDetailRead();
    await picked;

    expect(controller.state.workspace.profile, isNotNull);
    expect(controller.state.workspace.profiles, hasLength(1));
    expect(controller.state.tabIndex, 3);
  });

  test('cancelling picked-file preview preserves editor text and binding',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final originalContent =
        sampleConfig.replaceFirst('demo-vmess-1', 'keep-vmess');
    final originalId = await bridge.saveProfile(
      originalContent,
      sourceName: 'existing.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    await controller.pickProfileFile(confirmPreview: (_) async => null);

    expect(controller.contentController.text, originalContent);
    expect(
      controller.state.workspace.editorBinding?.profileId,
      originalId.profileId,
    );
    expect((await bridge.listProfiles()).profiles, hasLength(1));
  });

  test('cold start runs self-test after a delayed profile restore', () async {
    final client = _DelayedProfileRestoreClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final profileId = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'cold-start.yaml',
    );
    await bridge.startTunnel(
      profileId: profileId.profileId,
      smartRouting: true,
    );

    client.blockProfileRestore();
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    final start = controller.start();

    await client.profileRestoreBlocked;
    await Future<void>.delayed(Duration.zero);
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.running,
    );
    expect(controller.state.workspace.profile, isNull);
    expect(client.probeCalls, 0);

    client.releaseProfileRestore();
    await start;
    await Future<void>.delayed(Duration.zero);

    expect(controller.state.workspace.profile?.id, profileId.profileId);
    expect(client.probeCalls, 1);
  });

  test('startup self-test retries failures only up to the attempt limit',
      () async {
    final client = _FailingStartupProbeClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final profileId = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'retry-startup-self-test.yaml',
    );
    await bridge.startTunnel(
      profileId: profileId.profileId,
      smartRouting: true,
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);

    await controller.start();
    await pumpEventQueue(times: 20);

    expect(client.probeCalls, defaultStartupSelfTestMaxAttempts);
    expect(controller.state.startupSelfTestInProgress, isFalse);
    expect(controller.state.workspace.pathProbeResult, isNull);

    await controller.syncTunnelStatus();
    await pumpEventQueue(times: 5);
    expect(client.probeCalls, defaultStartupSelfTestMaxAttempts);
  });

  test(
      'malformed initial authority retries, blocks duplicate Start, and restores pending polling',
      () async {
    MockBridge.reset();
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.awaitingAuthorization,
    );
    final client = _ControlledTunnelAuthorityClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final profileId = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'pending-start.yaml',
    );
    await bridge.startTunnel(
      profileId: profileId.profileId,
      smartRouting: true,
    );
    expect(client.startTunnelCalls, 1);

    client.snapshotFailures.add(
      const FormatException('malformed initial OP219 authority'),
    );
    final retryDelayStarted = Completer<void>();
    final releaseRetry = Completer<void>();
    final controller = HomeController(
      bridge: bridge,
      statusRefreshCoordinator: TunnelStatusRefreshCoordinator(
        initialRetryBackoff: const [Duration(milliseconds: 1)],
        delay: (_) {
          if (!retryDelayStarted.isCompleted) {
            retryDelayStarted.complete();
          }
          return releaseRetry.future;
        },
      ),
    );
    addTearDown(controller.dispose);
    controller.contentController.text = sampleConfig;

    final sync = controller.syncTunnelStatus();
    await retryDelayStarted.future;

    expect(
      controller.state.tunnelAuthorityState,
      TunnelAuthoritySyncState.retrying,
    );
    expect(controller.state.tunnelMutationBlocked, isTrue);
    expect(controller.state.operation.busy, isTrue);
    expect(
      controller.state.operation.error?.detail,
      contains('malformed initial OP219 authority'),
    );

    await controller.startTunnel(confirmRecovery: () async => true);
    expect(client.startTunnelCalls, 1);

    releaseRetry.complete();
    await sync;

    expect(controller.state.tunnelAuthorityReady, isTrue);
    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.awaitingAuthorization,
    );
    expect(controller.state.operation.busy, isFalse);
    expect(controller.state.operation.error, isNull);
    expect(controller.isTunnelStatusPolling, isTrue);
    await controller.startTunnel(confirmRecovery: () async => true);
    expect(client.startTunnelCalls, 1);
  });

  test('failed authority gate blocks Start and configuration mutations',
      () async {
    MockBridge.reset();
    final client = _ControlledTunnelAuthorityClient()
      ..snapshotFailures.add(
        const NetPilotControlV1Exception(
          'temporary initial OP219 failure',
          retryable: true,
        ),
      );
    final controller = HomeController(
      bridge: testNetPilotBridge(controlV1Client: client),
      statusRefreshCoordinator: TunnelStatusRefreshCoordinator(
        initialRetryBackoff: const [],
      ),
    );
    addTearDown(controller.dispose);
    controller.contentController.text = sampleConfig;

    await controller.syncTunnelStatus();

    expect(
      controller.state.tunnelAuthorityState,
      TunnelAuthoritySyncState.failed,
    );
    expect(controller.state.tunnelMutationBlocked, isTrue);
    expect(controller.state.operation.busy, isFalse);
    expect(
      controller.state.operation.error?.detail,
      contains('temporary initial OP219 failure'),
    );

    client.blockNextSnapshotRead();
    final retry = controller.syncTunnelStatus();
    await client.snapshotReadBlocked;
    await controller.startTunnel(confirmRecovery: () async => true);
    await controller.previewProfileArtifact();
    await controller.setSmartRouting(false);

    expect(client.startTunnelCalls, 0);
    expect(client.saveProfileCalls, 0);
    expect(client.applyTunnelPreferencesCalls, 0);

    controller.dispose();
    client.releaseSnapshotRead();
    await retry;
  });

  test('initial failed authority with a retained owner blocks Start', () async {
    MockBridge.reset();
    final client = _ControlledTunnelAuthorityClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final profileId = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'retained-owner.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.restoreAppState();

    client.queueAuthorityTunnel(
      _failedTunnelWithRetainedOwner(
        profileId: profileId.profileId,
        hostStateVersion: MockBridge.hostStateVersion,
      ),
    );
    await controller.syncTunnelStatus();

    expect(
      controller.state.tunnelStatus.lifecycle.state,
      TunnelLifecycleStateView.failed,
    );
    expect(
      controller.state.tunnelStatus.lifecycle.session,
      isA<ActiveTunnelSessionIdentityView>(),
    );
    expect(controller.state.tunnelAuthorityReady, isTrue);

    await controller.startTunnel(confirmRecovery: () async => true);

    expect(client.startTunnelCalls, 0);
    expect(controller.state.operation.busy, isFalse);
  });

  test('owner-free stopped and failed authority remain Start retry lanes',
      () async {
    for (final state in [
      TunnelLifecycleStateView.stopped,
      TunnelLifecycleStateView.failed,
    ]) {
      MockBridge.reset();
      final client = _ControlledTunnelAuthorityClient();
      final bridge = testNetPilotBridge(controlV1Client: client);
      await bridge.saveProfile(
        sampleConfig,
        sourceName: '${state.name}-owner-free.yaml',
      );
      final controller = HomeController(bridge: bridge);
      try {
        await controller.restoreAppState();
        if (state == TunnelLifecycleStateView.failed) {
          client.queueAuthorityTunnel(
            _failedTunnelWithoutOwner(
              profileId: controller.state.workspace.profile!.id,
              hostStateVersion: MockBridge.hostStateVersion,
            ),
          );
        }
        await controller.syncTunnelStatus();

        expect(
          controller.state.tunnelStatus.lifecycle.state,
          state,
          reason: state.name,
        );
        expect(
          controller.state.tunnelStatus.lifecycle.session,
          isA<AbsentTunnelSessionIdentityView>(),
          reason: state.name,
        );

        await controller.startTunnel(confirmRecovery: () async => true);

        expect(client.startTunnelCalls, 1, reason: state.name);
      } finally {
        controller.dispose();
      }
    }
  });

  test(
      'late notification status sync cannot overwrite newer explicit permission',
      () async {
    MockBridge.reset();
    MockBridge.setNotificationPermissionGranted(false);
    final client = _ControlledTunnelAuthorityClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'notification-permission-race.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseNotificationPermissionStatus);
    await controller.restoreAppState();
    await controller.syncTunnelStatus();
    client.blockNextNotificationPermissionStatus();

    final staleSync = controller.syncNotificationPermission();
    await client.notificationPermissionStatusRequested;
    MockBridge.setNotificationPermissionGranted(true);
    await controller.startTunnel(confirmRecovery: () async => true);

    expect(controller.state.notificationPermission?.granted, isTrue);

    client.releaseNotificationPermissionStatus();
    await staleSync;

    expect(controller.state.notificationPermission?.granted, isTrue);
  });

  test('resume permission sync is not lost behind an older status read',
      () async {
    MockBridge.reset();
    MockBridge.setNotificationPermissionGranted(false);
    final client = _ControlledTunnelAuthorityClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseNotificationPermissionStatus);
    client.blockNextNotificationPermissionStatus();

    final older = controller.syncNotificationPermission();
    await client.notificationPermissionStatusRequested;
    MockBridge.setNotificationPermissionGranted(true);
    controller.handleLifecycle('paused');
    controller.handleLifecycle('resumed');
    client.releaseNotificationPermissionStatus();
    await older;
    for (var attempt = 0;
        attempt < 20 &&
            controller.state.notificationPermission?.granted != true;
        attempt += 1) {
      await pumpEventQueue();
    }

    expect(controller.state.notificationPermission?.granted, isTrue);
  });

  test('authority gaining a retained owner during permission wait blocks Start',
      () async {
    MockBridge.reset();
    final client = _ControlledTunnelAuthorityClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final profileId = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'permission-race.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseNotificationPermission);
    await controller.restoreAppState();
    await controller.syncTunnelStatus();
    client.blockNextNotificationPermission();

    final start = controller.startTunnel(confirmRecovery: () async => true);
    await client.notificationPermissionRequested;

    client.queueAuthorityTunnel(
      _failedTunnelWithRetainedOwner(
        profileId: profileId.profileId,
        hostStateVersion: MockBridge.hostStateVersion,
      ),
    );
    await controller.syncTunnelStatus();
    expect(
      controller.state.tunnelStatus.lifecycle.session,
      isA<ActiveTunnelSessionIdentityView>(),
    );

    client.releaseNotificationPermission();
    await start;

    expect(client.startTunnelCalls, 0);
    expect(controller.state.notificationPermission, isNull);
    expect(controller.state.operation.busy, isFalse);
  });

  test(
      'profile action generation advancing during permission wait blocks Start',
      () async {
    MockBridge.reset();
    final client = _ControlledTunnelAuthorityClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(
      sampleConfig,
      sourceName: 'profile-generation-race.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseNotificationPermission);
    await controller.restoreAppState();
    await controller.syncTunnelStatus();
    client.blockNextNotificationPermission();

    final start = controller.startTunnel(confirmRecovery: () async => true);
    await client.notificationPermissionRequested;
    controller.loadSampleProfile();
    expect(controller.state.workspace.editorBinding, isNull);

    client.releaseNotificationPermission();
    await start;

    expect(client.startTunnelCalls, 0);
    expect(controller.state.notificationPermission, isNull);
    expect(controller.state.operation.busy, isFalse);
  });

  test('dispose isolates a late initial authority result', () async {
    MockBridge.reset();
    final client = _ControlledTunnelAuthorityClient()..blockNextSnapshotRead();
    final controller = HomeController(
      bridge: testNetPilotBridge(controlV1Client: client),
      statusRefreshCoordinator: TunnelStatusRefreshCoordinator(
        initialRetryBackoff: const [],
      ),
    );
    var notifications = 0;
    controller.addListener(() => notifications += 1);

    final sync = controller.syncTunnelStatus();
    await client.snapshotReadBlocked;
    final beforeDispose = notifications;
    controller.dispose();
    client.releaseSnapshotRead();
    await sync;

    expect(notifications, beforeDispose);
    expect(controller.state.tunnelAuthorityReady, isFalse);
    expect(controller.isActive, isFalse);
  });
}

Future<void> _pumpUntilProfileHydration(
  HomeController controller,
  ProfileHydrationStatus status,
) async {
  for (var attempt = 0;
      attempt < 20 && controller.state.profileHydration.status != status;
      attempt += 1) {
    await pumpEventQueue();
  }
}

TunnelStatusView _failedTunnelWithRetainedOwner({
  required String profileId,
  required HostStateVersionView hostStateVersion,
}) {
  return _failedTunnelStatus(
    profileId: profileId,
    hostStateVersion: hostStateVersion,
    session: TunnelSessionIdentityView.session(
      TunnelSessionCursorView(
        opaqueId: List.filled(64, 'a').join(),
        generation: 1,
        revision: 2,
        updatedAt: 2000,
      ),
    ),
  );
}

TunnelStatusView _failedTunnelWithoutOwner({
  required String profileId,
  required HostStateVersionView hostStateVersion,
}) {
  return _failedTunnelStatus(
    profileId: profileId,
    hostStateVersion: hostStateVersion,
    session: const TunnelSessionIdentityView.absent(),
  );
}

TunnelStatusView _failedTunnelStatus({
  required String profileId,
  required HostStateVersionView hostStateVersion,
  required TunnelSessionIdentityView session,
}) {
  return TunnelStatusView(
    lifecycle: TunnelLifecycleView(
      state: TunnelLifecycleStateView.failed,
      session: session,
      hostStateVersion: hostStateVersion,
      artifactApply: const TunnelArtifactApplyView.notRequired(),
      profileId: profileId,
      failure: const TunnelFailureView.local(
        message: 'cleanup owner retained',
        retryable: true,
      ),
    ),
    runtime: const TunnelRuntimeView(
      transition: TunnelTransitionView(
        phase: TunnelTransitionPhaseView.idle,
      ),
    ),
  );
}

final class _QueuedTunnelStatusBridge extends NetPilotBridge {
  _QueuedTunnelStatusBridge()
      : super(
          controlV1Client: testMockControlV1Client(),
          inlineProfileSourceName: 'test-inline',
        );

  final List<Future<TunnelStatusView> Function()> statusReads = [];

  @override
  Future<TunnelStatusView> tunnelStatus() {
    if (statusReads.isEmpty) {
      return super.tunnelStatus();
    }
    return statusReads.removeAt(0)();
  }
}

final class _QueuedHostDiagnosticsBridge extends NetPilotBridge {
  _QueuedHostDiagnosticsBridge()
      : super(
          controlV1Client: testMockControlV1Client(),
          inlineProfileSourceName: 'test-inline',
        );

  final List<Future<HostDiagnosticsView> Function()> diagnosticsReads = [];

  @override
  Future<HostDiagnosticsView> hostDiagnostics() {
    if (diagnosticsReads.isEmpty) {
      return super.hostDiagnostics();
    }
    return diagnosticsReads.removeAt(0)();
  }
}

class _AuthoritativeRoutingPolicyClient extends MockNetPilotControlV1Client {
  _AuthoritativeRoutingPolicyClient()
      : super(hostBinding: testControlV1HostBinding());

  final Map<String, String> _profileHashes = {};
  final Map<String, RoutingPolicyBundleView> _routingPolicies = {};
  final List<String> selectedProfileIds = [];
  int _policyHashSequence = 16;

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    final listed = await super.listProfiles(
      minimumStateVersion: minimumStateVersion,
    );
    for (final profile in listed.profiles) {
      _profileHashes[profile.id] = profile.contentSha256;
    }
    return listed;
  }

  @override
  Future<RuntimeConfigView> getRuntimeConfig(
    String profileId, {
    required int observationLimit,
    required int metricSampleLimit,
    required int changeHistoryLimit,
  }) async {
    final runtime = await super.getRuntimeConfig(
      profileId,
      observationLimit: observationLimit,
      metricSampleLimit: metricSampleLimit,
      changeHistoryLimit: changeHistoryLimit,
    );
    final profileHash = await _profileHash(profileId);
    final routing = _routingPolicies.putIfAbsent(
      profileId,
      () => _bundle(
        profileId: profileId,
        profileHash: profileHash,
        policy: runtime.runtimePolicy,
        mode: RoutingPolicyModeView.custom,
        dynamicRulesEnabled: true,
      ),
    );
    return RuntimeConfigView(
      profileId: runtime.profileId,
      stateVersion: runtime.stateVersion,
      runtimePolicy: routing.runtimePolicy,
      routingPolicy: routing,
      availablePaths: runtime.availablePaths,
      ruleOverlays: runtime.ruleOverlays,
      decisionCache: runtime.decisionCache,
      observations: runtime.observations,
      observationTotal: runtime.observationTotal,
      metricSamples: runtime.metricSamples,
      metricSampleTotal: runtime.metricSampleTotal,
      changeHistory: runtime.changeHistory,
      changeHistoryTotal: runtime.changeHistoryTotal,
      observationCoverage: runtime.observationCoverage,
      metricSampleCoverage: runtime.metricSampleCoverage,
      changeHistoryCoverage: runtime.changeHistoryCoverage,
    );
  }

  @override
  Future<RuntimeMutationCommit> selectBuiltInPolicy(
    String profileId,
    BuiltInPolicyRefView ref, {
    required String expectedProfileContentSha256,
    required String expectedCurrentPolicySha256,
    PathRefView? selectedProxyPath,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final current = await getRuntimeConfig(
      profileId,
      observationLimit: 1,
      metricSampleLimit: 1,
      changeHistoryLimit: 1,
    );
    final routing = current.routingPolicy!;
    if (expectedProfileContentSha256 != routing.resolvedProfileContentSha256 ||
        expectedCurrentPolicySha256 != routing.policySha256 ||
        selectedProxyPath != null) {
      throw StateError('synthetic built-in policy owner is stale');
    }
    selectedProfileIds.add(profileId);
    final strategy = switch (ref.id) {
      'smart-balanced-v1' => 'balanced',
      'low-latency-v1' => 'latency_first',
      'stable-v1' => 'sticky',
      'large-transfer-v1' => 'bandwidth_first',
      _ => throw StateError('synthetic built-in policy is unavailable'),
    };
    final policy = current.runtimePolicy.copyWith(strategy: strategy);
    final commit = await super.upsertRuntimePolicy(
      profileId,
      policy,
      resumeHandle: resumeHandle,
    );
    _routingPolicies[profileId] = _bundle(
      profileId: profileId,
      profileHash: expectedProfileContentSha256,
      policy: policy,
      mode: RoutingPolicyModeView.builtIn,
      dynamicRulesEnabled: true,
      builtIn: ref,
    );
    return commit;
  }

  @override
  Future<RuntimeMutationCommit> upsertCustomRoutingPolicy(
    String profileId,
    RuntimePolicyView policy, {
    required bool dynamicRulesEnabled,
    required String expectedProfileContentSha256,
    required String expectedCurrentPolicySha256,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final current = await getRuntimeConfig(
      profileId,
      observationLimit: 1,
      metricSampleLimit: 1,
      changeHistoryLimit: 1,
    );
    final routing = current.routingPolicy!;
    if (expectedProfileContentSha256 != routing.resolvedProfileContentSha256 ||
        expectedCurrentPolicySha256 != routing.policySha256) {
      throw StateError('synthetic custom policy owner is stale');
    }
    final commit = await super.upsertRuntimePolicy(
      profileId,
      policy,
      resumeHandle: resumeHandle,
    );
    _routingPolicies[profileId] = _bundle(
      profileId: profileId,
      profileHash: expectedProfileContentSha256,
      policy: policy,
      mode: RoutingPolicyModeView.custom,
      dynamicRulesEnabled: dynamicRulesEnabled,
    );
    return commit;
  }

  Future<String> _profileHash(String profileId) async {
    final cached = _profileHashes[profileId];
    if (cached != null) return cached;
    final listed = await listProfiles();
    return listed.profiles
        .firstWhere((profile) => profile.id == profileId)
        .contentSha256;
  }

  RoutingPolicyBundleView _bundle({
    required String profileId,
    required String profileHash,
    required RuntimePolicyView policy,
    required RoutingPolicyModeView mode,
    required bool dynamicRulesEnabled,
    BuiltInPolicyRefView? builtIn,
  }) {
    final sequence = _policyHashSequence++;
    return RoutingPolicyBundleView(
      profileId: profileId,
      mode: mode,
      builtIn: builtIn,
      runtimePolicy: policy,
      dynamicRulesEnabled: dynamicRulesEnabled,
      policySha256: 'sha256:${sequence.toRadixString(16).padLeft(64, '0')}',
      resolvedProfileContentSha256: profileHash,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      issues: const [],
      migrationState: RoutingPolicyMigrationStateView.adopted,
    );
  }
}

final class _FirstRuntimeRoutingPolicyMissingClient
    extends _AuthoritativeRoutingPolicyClient {
  var _omitFirstRuntimePolicy = true;

  @override
  Future<RuntimeConfigView> getRuntimeConfig(
    String profileId, {
    required int observationLimit,
    required int metricSampleLimit,
    required int changeHistoryLimit,
  }) async {
    final runtime = await super.getRuntimeConfig(
      profileId,
      observationLimit: observationLimit,
      metricSampleLimit: metricSampleLimit,
      changeHistoryLimit: changeHistoryLimit,
    );
    if (!_omitFirstRuntimePolicy) {
      return runtime;
    }
    _omitFirstRuntimePolicy = false;
    return RuntimeConfigView(
      profileId: runtime.profileId,
      stateVersion: runtime.stateVersion,
      runtimePolicy: runtime.runtimePolicy,
      availablePaths: runtime.availablePaths,
      ruleOverlays: runtime.ruleOverlays,
      decisionCache: runtime.decisionCache,
      observations: runtime.observations,
      observationTotal: runtime.observationTotal,
      metricSamples: runtime.metricSamples,
      metricSampleTotal: runtime.metricSampleTotal,
      changeHistory: runtime.changeHistory,
      changeHistoryTotal: runtime.changeHistoryTotal,
      observationCoverage: runtime.observationCoverage,
      metricSampleCoverage: runtime.metricSampleCoverage,
      changeHistoryCoverage: runtime.changeHistoryCoverage,
    );
  }
}

final class _AdaptiveRoutingMigrationClient
    extends _AuthoritativeRoutingPolicyClient {
  bool failNextUpgrade = false;
  int upgradeCalls = 0;

  @override
  Future<RuntimeConfigView> getRuntimeConfig(
    String profileId, {
    required int observationLimit,
    required int metricSampleLimit,
    required int changeHistoryLimit,
  }) async {
    final runtime = await super.getRuntimeConfig(
      profileId,
      observationLimit: observationLimit,
      metricSampleLimit: metricSampleLimit,
      changeHistoryLimit: changeHistoryLimit,
    );
    final builtIn = runtime.routingPolicy?.builtIn;
    final summary = AdaptiveRoutingPolicySummaryView(
      schemaVersion: 1,
      canonicalPolicySha256: _adaptivePolicyHash,
      adaptiveScope: AdaptiveRoutingScopeView.fallbackOnly,
      enforcementMode: AdaptiveRoutingEnforcementModeView.enforce,
      optimizationEnabled: true,
      allowedPathCount: runtime.availablePaths.length,
      directAllowed: true,
      proxyAllowed: runtime.availablePaths.length > 1,
      connectionFallbackEnabled: runtime.availablePaths.length > 1,
      maxParallelAttempts: runtime.availablePaths.length > 1 ? 2 : 1,
    );
    final migration = switch (builtIn?.version) {
      1 => AdaptiveRoutingMigrationPreviewView(
          state: AdaptiveRoutingMigrationStateView.previewRequired,
          sourceModelVersion: 1,
          targetModelVersion: 2,
          targetBuiltIn: BuiltInPolicyRefView(
            id: builtIn!.id,
            version: 2,
          ),
          currentCanonicalPolicySha256: _adaptivePolicyHash,
          targetCanonicalPolicySha256: _adaptivePolicyHash,
          behaviorEquivalent: true,
        ),
      2 => AdaptiveRoutingMigrationPreviewView(
          state: AdaptiveRoutingMigrationStateView.applied,
          sourceModelVersion: 2,
          targetModelVersion: 2,
          currentCanonicalPolicySha256: _adaptivePolicyHash,
          targetCanonicalPolicySha256: _adaptivePolicyHash,
          behaviorEquivalent: true,
        ),
      _ => AdaptiveRoutingMigrationPreviewView(
          state: AdaptiveRoutingMigrationStateView.notRequired,
          sourceModelVersion: 2,
          targetModelVersion: 2,
          currentCanonicalPolicySha256: _adaptivePolicyHash,
          targetCanonicalPolicySha256: _adaptivePolicyHash,
          behaviorEquivalent: true,
        ),
    };
    return runtime.copyWith(
      adaptiveRoutingPolicy: summary,
      adaptiveRoutingMigration: migration,
    );
  }

  @override
  Future<BuiltInPolicyCatalogView> listBuiltInPolicies(
    String profileId, {
    required String expectedProfileContentSha256,
    CoreStateVersionView? minimumStateVersion,
  }) async {
    final runtime = await getRuntimeConfig(
      profileId,
      observationLimit: 1,
      metricSampleLimit: 1,
      changeHistoryLimit: 1,
    );
    return BuiltInPolicyCatalogView(
      profileId: profileId,
      profileContentSha256: expectedProfileContentSha256,
      policies: [
        BuiltInPolicyResolutionView(
          ref: const BuiltInPolicyRefView(
            id: 'smart-balanced-v1',
            version: 2,
          ),
          displayNameKey: 'policy.smart_balanced.name',
          descriptionKey: 'policy.smart_balanced.description',
          iconKey: 'sparkles',
          displayOrder: 1,
          compatibility: RoutingPolicyCompatibilityView.applicable,
          resolved: runtime.routingPolicy,
          issues: const [],
          requiresProxyPathSelection: false,
        ),
      ],
      stateVersion: runtime.stateVersion,
      catalogSha256: _adaptiveCatalogHash,
    );
  }

  @override
  Future<RuntimeMutationCommit> selectBuiltInPolicy(
    String profileId,
    BuiltInPolicyRefView ref, {
    required String expectedProfileContentSha256,
    required String expectedCurrentPolicySha256,
    PathRefView? selectedProxyPath,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    if (ref.version == 2) {
      upgradeCalls += 1;
      if (failNextUpgrade) {
        failNextUpgrade = false;
        throw StateError('injected adaptive migration failure');
      }
    }
    return super.selectBuiltInPolicy(
      profileId,
      ref,
      expectedProfileContentSha256: expectedProfileContentSha256,
      expectedCurrentPolicySha256: expectedCurrentPolicySha256,
      selectedProxyPath: selectedProxyPath,
      resumeHandle: resumeHandle,
    );
  }
}

BuiltInPolicyResolutionView _builtInPolicySelection(String id) =>
    BuiltInPolicyResolutionView(
      ref: BuiltInPolicyRefView(id: id, version: 1),
      displayNameKey: 'policy.$id.name',
      descriptionKey: 'policy.$id.description',
      iconKey: id,
      displayOrder: 1,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      issues: const [],
      requiresProxyPathSelection: false,
    );

const _adaptivePolicyHash =
    'sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd';
const _adaptiveCatalogHash =
    'sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee';

final class _ControlledTunnelAuthorityClient
    extends MockNetPilotControlV1Client {
  _ControlledTunnelAuthorityClient()
      : super(hostBinding: testControlV1HostBinding());

  final List<Object> snapshotFailures = [];
  final List<TunnelStatusView> authorityTunnels = [];
  Completer<void>? _snapshotReadGate;
  Completer<void>? _snapshotReadStarted;
  Completer<void>? _notificationPermissionGate;
  Completer<void>? _notificationPermissionStarted;
  Completer<void>? _notificationPermissionStatusGate;
  Completer<void>? _notificationPermissionStatusStarted;
  int startTunnelCalls = 0;
  int saveProfileCalls = 0;
  int applyTunnelPreferencesCalls = 0;

  Future<void> get snapshotReadBlocked => _snapshotReadStarted!.future;

  Future<void> get notificationPermissionRequested =>
      _notificationPermissionStarted!.future;

  Future<void> get notificationPermissionStatusRequested =>
      _notificationPermissionStatusStarted!.future;

  void blockNextSnapshotRead() {
    _snapshotReadGate = Completer<void>();
    _snapshotReadStarted = Completer<void>();
  }

  void queueAuthorityTunnel(TunnelStatusView tunnel) {
    // NetPilotBridge first rebuilds its durable command handles and then asks
    // HostControlCoordinator for the lifecycle. Both reads are independent
    // OP219 snapshots, so keep the same atomic authority visible to both.
    authorityTunnels.addAll([tunnel, tunnel]);
  }

  void releaseSnapshotRead() {
    final gate = _snapshotReadGate;
    if (gate != null && !gate.isCompleted) {
      gate.complete();
    }
  }

  void blockNextNotificationPermission() {
    _notificationPermissionGate = Completer<void>();
    _notificationPermissionStarted = Completer<void>();
  }

  void releaseNotificationPermission() {
    final gate = _notificationPermissionGate;
    if (gate != null && !gate.isCompleted) {
      gate.complete();
    }
  }

  void blockNextNotificationPermissionStatus() {
    _notificationPermissionStatusGate = Completer<void>();
    _notificationPermissionStatusStarted = Completer<void>();
  }

  void releaseNotificationPermissionStatus() {
    final gate = _notificationPermissionStatusGate;
    if (gate != null && !gate.isCompleted) {
      gate.complete();
    }
  }

  @override
  Future<HostSnapshotView> getHostSnapshot() async {
    final gate = _snapshotReadGate;
    if (gate != null && !gate.isCompleted) {
      if (!_snapshotReadStarted!.isCompleted) {
        _snapshotReadStarted!.complete();
      }
      await gate.future;
      _snapshotReadGate = null;
    }
    if (snapshotFailures.isNotEmpty) {
      throw snapshotFailures.removeAt(0);
    }
    final snapshot = await super.getHostSnapshot();
    if (authorityTunnels.isEmpty) {
      return snapshot;
    }
    final tunnel = authorityTunnels.removeAt(0);
    return HostSnapshotView(
      durable: HostDurableSnapshotView(
        hostStateVersion: snapshot.durable.hostStateVersion,
        preferences: snapshot.durable.preferences,
        tunnelLifecycle: tunnel.lifecycle,
        nonterminalPublicCommands: snapshot.durable.nonterminalPublicCommands,
        dedupeFloorUnixMs: snapshot.durable.dedupeFloorUnixMs,
        capturedUnixMs: snapshot.durable.capturedUnixMs,
      ),
      runtime: tunnel.runtime,
    );
  }

  @override
  Future<NotificationPermissionView> ensureNotificationPermission() async {
    final gate = _notificationPermissionGate;
    if (gate != null && !gate.isCompleted) {
      if (!_notificationPermissionStarted!.isCompleted) {
        _notificationPermissionStarted!.complete();
      }
      await gate.future;
      _notificationPermissionGate = null;
    }
    return super.ensureNotificationPermission();
  }

  @override
  Future<NotificationPermissionView> getNotificationPermissionStatus() async {
    final permission = await super.getNotificationPermissionStatus();
    final gate = _notificationPermissionStatusGate;
    if (gate != null && !gate.isCompleted) {
      if (!_notificationPermissionStatusStarted!.isCompleted) {
        _notificationPermissionStatusStarted!.complete();
      }
      await gate.future;
      _notificationPermissionStatusGate = null;
    }
    return permission;
  }

  @override
  Future<ProfileMutationCommit> saveProfile(
    String content, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  }) {
    saveProfileCalls += 1;
    return super.saveProfile(
      content,
      sourceName: sourceName,
      profileId: profileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
      resumeHandle: resumeHandle,
    );
  }

  @override
  Future<ApplyTunnelPreferencesCommit> applyTunnelPreferences({
    required bool smartRouting,
    required int expectedPreferencesGeneration,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) {
    applyTunnelPreferencesCalls += 1;
    return super.applyTunnelPreferences(
      smartRouting: smartRouting,
      expectedPreferencesGeneration: expectedPreferencesGeneration,
      expectedTunnel: expectedTunnel,
      expectedHostStateVersion: expectedHostStateVersion,
      resumeHandle: resumeHandle,
    );
  }

  @override
  Future<HostTunnelCommandCommit> startTunnel(
    String profileId, {
    bool? smartRouting,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) {
    startTunnelCalls += 1;
    return super.startTunnel(
      profileId,
      smartRouting: smartRouting,
      expectedTunnel: expectedTunnel,
      expectedHostStateVersion: expectedHostStateVersion,
      resumeHandle: resumeHandle,
    );
  }
}

final class _RuntimeConfigLimitRecordingClient
    extends MockNetPilotControlV1Client {
  _RuntimeConfigLimitRecordingClient()
      : super(hostBinding: testControlV1HostBinding());

  final List<(int, int, int)> runtimeConfigLimits = [];

  @override
  Future<RuntimeConfigView> getRuntimeConfig(
    String profileId, {
    required int observationLimit,
    required int metricSampleLimit,
    required int changeHistoryLimit,
  }) {
    runtimeConfigLimits.add((
      observationLimit,
      metricSampleLimit,
      changeHistoryLimit,
    ));
    return super.getRuntimeConfig(
      profileId,
      observationLimit: observationLimit,
      metricSampleLimit: metricSampleLimit,
      changeHistoryLimit: changeHistoryLimit,
    );
  }
}

final class _BlockingRuntimePolicyMutationClient
    extends MockNetPilotControlV1Client {
  _BlockingRuntimePolicyMutationClient()
      : super(hostBinding: testControlV1HostBinding());

  final Completer<void> _runtimePolicyMutationStarted = Completer<void>();
  final Completer<void> _runtimePolicyMutationGate = Completer<void>();

  Future<void> get runtimePolicyMutationBlocked =>
      _runtimePolicyMutationStarted.future;

  void releaseRuntimePolicyMutation() {
    if (!_runtimePolicyMutationGate.isCompleted) {
      _runtimePolicyMutationGate.complete();
    }
  }

  @override
  Future<RuntimeMutationCommit> upsertRuntimePolicy(
    String profileId,
    RuntimePolicyView policy, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final commit = await super.upsertRuntimePolicy(
      profileId,
      policy,
      resumeHandle: resumeHandle,
    );
    if (!_runtimePolicyMutationStarted.isCompleted) {
      _runtimePolicyMutationStarted.complete();
    }
    await _runtimePolicyMutationGate.future;
    return commit;
  }
}

final class _FailOnceProfileContentClient extends MockNetPilotControlV1Client {
  _FailOnceProfileContentClient()
      : super(hostBinding: testControlV1HostBinding());

  bool failNextContentRead = false;
  bool failBlockedContentReadAfterRelease = false;
  int profileContentReadCount = 0;
  Completer<void>? _nextProfileContentGate;
  Completer<void>? _blockedProfileContentGate;
  Completer<void>? _profileContentReadStarted;

  Future<void> get profileContentReadBlocked =>
      _profileContentReadStarted!.future;

  void blockNextProfileContentRead() {
    _nextProfileContentGate = Completer<void>();
    _profileContentReadStarted = Completer<void>();
  }

  void releaseProfileContentRead() {
    final gate = _blockedProfileContentGate ?? _nextProfileContentGate;
    if (gate != null && !gate.isCompleted) {
      gate.complete();
    }
  }

  @override
  Future<ProfileContentView> getProfileContent(
    String profileId, {
    required String expectedContentSha256,
  }) async {
    profileContentReadCount += 1;
    if (failNextContentRead) {
      failNextContentRead = false;
      throw StateError('profile content temporarily unavailable');
    }
    final snapshot = await super.getProfileContent(
      profileId,
      expectedContentSha256: expectedContentSha256,
    );
    final gate = _nextProfileContentGate;
    if (gate == null) {
      return snapshot;
    }
    _nextProfileContentGate = null;
    _blockedProfileContentGate = gate;
    _profileContentReadStarted!.complete();
    await gate.future;
    if (failBlockedContentReadAfterRelease) {
      failBlockedContentReadAfterRelease = false;
      throw StateError('blocked profile content temporarily unavailable');
    }
    return snapshot;
  }
}

final class _CatalogReadCountingClient extends MockNetPilotControlV1Client {
  _CatalogReadCountingClient() : super(hostBinding: testControlV1HostBinding());

  int catalogReadCount = 0;

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) {
    catalogReadCount += 1;
    return super.listProfiles(minimumStateVersion: minimumStateVersion);
  }

  @override
  Future<HostTunnelCommandCommit> stopTunnel({
    required TunnelSessionCursorView expectedTunnel,
    required TunnelStopReasonView reason,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final commit = await super.stopTunnel(
      expectedTunnel: expectedTunnel,
      reason: reason,
      expectedHostStateVersion: expectedHostStateVersion,
      resumeHandle: resumeHandle,
    );
    // This fixture models a Stop RPC that returns only after the mock runtime
    // has published its stopped durable successor. OP219 otherwise captures
    // the preceding stopping lifecycle before its runtime sample advances it.
    await super.getHostSnapshot();
    return commit;
  }
}

final class _BlockNextCatalogReadClient extends MockNetPilotControlV1Client {
  _BlockNextCatalogReadClient()
      : super(hostBinding: testControlV1HostBinding());

  Completer<void>? _nextCatalogReadGate;
  Completer<void>? _blockedCatalogReadGate;
  Completer<void>? _catalogReadStarted;

  Future<void> get catalogReadBlocked => _catalogReadStarted!.future;

  void blockNextCatalogRead() {
    _nextCatalogReadGate = Completer<void>();
    _catalogReadStarted = Completer<void>();
  }

  void releaseCatalogRead() {
    final gate = _blockedCatalogReadGate ?? _nextCatalogReadGate;
    if (gate != null && !gate.isCompleted) {
      gate.complete();
    }
  }

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    final gate = _nextCatalogReadGate;
    if (gate == null) {
      return super.listProfiles(minimumStateVersion: minimumStateVersion);
    }
    _nextCatalogReadGate = null;
    _blockedCatalogReadGate = gate;
    final snapshot = await super.listProfiles(
      minimumStateVersion: minimumStateVersion,
    );
    _catalogReadStarted!.complete();
    await gate.future;
    return snapshot;
  }
}

final class _StaleThenFailRecoveryCatalogClient
    extends MockNetPilotControlV1Client {
  _StaleThenFailRecoveryCatalogClient()
      : super(hostBinding: testControlV1HostBinding());

  final Completer<void> _staleCatalogReadStarted = Completer<void>();
  final Completer<void> _staleCatalogReadGate = Completer<void>();
  final Completer<void> _recoveryCatalogReadStarted = Completer<void>();
  final Completer<void> _recoveryCatalogReadGate = Completer<void>();
  bool _armed = false;
  int _armedReadCount = 0;

  Future<void> get staleCatalogReadBlocked => _staleCatalogReadStarted.future;
  Future<void> get recoveryCatalogReadBlocked =>
      _recoveryCatalogReadStarted.future;

  void arm() {
    _armed = true;
  }

  void releaseStaleCatalogRead() {
    if (!_staleCatalogReadGate.isCompleted) {
      _staleCatalogReadGate.complete();
    }
  }

  void releaseRecoveryCatalogRead() {
    if (!_recoveryCatalogReadGate.isCompleted) {
      _recoveryCatalogReadGate.complete();
    }
  }

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    if (!_armed) {
      return super.listProfiles(minimumStateVersion: minimumStateVersion);
    }
    _armedReadCount += 1;
    if (_armedReadCount == 1) {
      final snapshot = await super.listProfiles(
        minimumStateVersion: minimumStateVersion,
      );
      _staleCatalogReadStarted.complete();
      await _staleCatalogReadGate.future;
      return snapshot;
    }
    if (_armedReadCount == 2) {
      _recoveryCatalogReadStarted.complete();
      await _recoveryCatalogReadGate.future;
      throw StateError('scheduled profile hydration failed');
    }
    return super.listProfiles(minimumStateVersion: minimumStateVersion);
  }
}

final class _BlockNextProfileDetailClient extends MockNetPilotControlV1Client {
  _BlockNextProfileDetailClient()
      : super(hostBinding: testControlV1HostBinding());

  Completer<void>? _nextProfileDetailGate;
  Completer<void>? _blockedProfileDetailGate;
  Completer<void>? _profileDetailReadStarted;
  int profileDetailReadCount = 0;

  Future<void> get profileDetailReadBlocked =>
      _profileDetailReadStarted!.future;

  void blockNextProfileDetailRead() {
    _nextProfileDetailGate = Completer<void>();
    _profileDetailReadStarted = Completer<void>();
  }

  void releaseProfileDetailRead() {
    final gate = _blockedProfileDetailGate ?? _nextProfileDetailGate;
    if (gate != null && !gate.isCompleted) {
      gate.complete();
    }
  }

  @override
  Future<ProfileDetailView> getProfileDetail(
    String profileId, {
    required String expectedContentSha256,
    CoreStateVersionView? minimumStateVersion,
  }) async {
    profileDetailReadCount += 1;
    final gate = _nextProfileDetailGate;
    if (gate == null) {
      return super.getProfileDetail(
        profileId,
        expectedContentSha256: expectedContentSha256,
        minimumStateVersion: minimumStateVersion,
      );
    }
    _nextProfileDetailGate = null;
    _blockedProfileDetailGate = gate;
    final snapshot = await super.getProfileDetail(
      profileId,
      expectedContentSha256: expectedContentSha256,
      minimumStateVersion: minimumStateVersion,
    );
    _profileDetailReadStarted!.complete();
    await gate.future;
    return snapshot;
  }
}

final class _BlockedFirstProfileContentClient
    extends MockNetPilotControlV1Client {
  _BlockedFirstProfileContentClient()
      : super(hostBinding: testControlV1HostBinding());

  Completer<void>? _contentReadGate;
  Completer<void>? _blockedContentReadGate;
  Completer<void>? _contentReadStarted;
  int profileContentReadCount = 0;
  int _catalogGeneration = 1;

  Future<void> get profileContentReadBlocked => _contentReadStarted!.future;

  void blockNextProfileContentRead() {
    _contentReadGate = Completer<void>();
    _contentReadStarted = Completer<void>();
  }

  void releaseProfileContentRead() {
    _blockedContentReadGate!.complete();
  }

  @override
  Future<ProfileMutationCommit> renameProfile(
    ProfileCatalogMutationOwnerView owner,
    String sourceName, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final renamed = await super.renameProfile(
      owner,
      sourceName,
      resumeHandle: resumeHandle,
    );
    _catalogGeneration = renamed.stateVersion.generation;
    return renamed;
  }

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    final listed = await super.listProfiles();
    if (listed.stateVersion.generation > _catalogGeneration) {
      _catalogGeneration = listed.stateVersion.generation;
    }
    final projected = ProfileListView(
      activeProfileId: listed.activeProfileId,
      profiles: listed.profiles,
      stateVersion: CoreStateVersionView(
        lineage: listed.stateVersion.lineage,
        generation: _catalogGeneration,
      ),
    );
    if (minimumStateVersion != null &&
        !projected.stateVersion.covers(minimumStateVersion)) {
      throw StateError('synthetic catalog does not cover the requested fence');
    }
    return projected;
  }

  @override
  Future<ProfileContentView> getProfileContent(
    String profileId, {
    required String expectedContentSha256,
  }) async {
    profileContentReadCount += 1;
    final gate = _contentReadGate;
    if (gate == null) {
      return super.getProfileContent(
        profileId,
        expectedContentSha256: expectedContentSha256,
      );
    }
    _contentReadGate = null;
    _blockedContentReadGate = gate;
    final snapshot = await super.getProfileContent(
      profileId,
      expectedContentSha256: expectedContentSha256,
    );
    _contentReadStarted!.complete();
    await gate.future;
    return snapshot;
  }
}

final class _BlockingStopClient extends MockNetPilotControlV1Client {
  _BlockingStopClient() : super(hostBinding: testControlV1HostBinding());

  final Completer<void> _stopGate = Completer<void>();
  final Completer<void> _stopStarted = Completer<void>();
  int stopTunnelCalls = 0;

  Future<void> get stopStarted => _stopStarted.future;

  void releaseStop() => _stopGate.complete();

  @override
  Future<HostTunnelCommandCommit> stopTunnel({
    required TunnelSessionCursorView expectedTunnel,
    required TunnelStopReasonView reason,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    stopTunnelCalls += 1;
    if (!_stopStarted.isCompleted) {
      _stopStarted.complete();
    }
    await _stopGate.future;
    final commit = await super.stopTunnel(
      expectedTunnel: expectedTunnel,
      reason: reason,
      expectedHostStateVersion: expectedHostStateVersion,
      resumeHandle: resumeHandle,
    );
    // Complete the mock Host transition before the coordinator performs its
    // post-command OP219 reconciliation and requires a stopped witness.
    await super.getHostSnapshot();
    return commit;
  }
}

final class _SettledBlockingStopBridge extends NetPilotBridge {
  _SettledBlockingStopBridge()
      : super(
          controlV1Client: testMockControlV1Client(),
          inlineProfileSourceName: 'test-inline',
        );

  final Completer<void> _stopGate = Completer<void>();
  final Completer<void> _stopStarted = Completer<void>();
  int startTunnelCalls = 0;

  Future<void> get stopStarted => _stopStarted.future;

  void releaseStop() {
    if (!_stopGate.isCompleted) {
      _stopGate.complete();
    }
  }

  @override
  Future<TunnelStatusView> tunnelStatus() async =>
      MockBridge.tunnelStatusSnapshot;

  @override
  Future<TunnelStatusView> stopTunnel({
    TunnelStopReasonView reason = TunnelStopReasonView.user,
  }) async {
    MockBridge.setTunnelStatus(state: TunnelLifecycleStateView.stopped);
    if (!_stopStarted.isCompleted) {
      _stopStarted.complete();
    }
    await _stopGate.future;
    return MockBridge.tunnelStatusSnapshot;
  }

  @override
  Future<TunnelStatusView> startTunnel({
    required String profileId,
    required bool smartRouting,
  }) async {
    startTunnelCalls += 1;
    return MockBridge.tunnelStatusSnapshot;
  }
}

final class _DelayedProfileRestoreClient extends MockNetPilotControlV1Client {
  _DelayedProfileRestoreClient()
      : super(hostBinding: testControlV1HostBinding());

  Completer<void>? _profileRestoreGate;
  Completer<void>? _profileRestoreStarted;
  int probeCalls = 0;

  Future<void> get profileRestoreBlocked => _profileRestoreStarted!.future;

  void blockProfileRestore() {
    _profileRestoreGate = Completer<void>();
    _profileRestoreStarted = Completer<void>();
  }

  void releaseProfileRestore() {
    _profileRestoreGate!.complete();
  }

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    final gate = _profileRestoreGate;
    if (gate != null && !gate.isCompleted) {
      _profileRestoreStarted!.complete();
      await gate.future;
    }
    return super.listProfiles(minimumStateVersion: minimumStateVersion);
  }

  @override
  Future<PathProbeResultView> probePaths(
    String profileId, {
    required String url,
    required int timeoutMs,
    required String expected,
    bool recordSamples = true,
    int maxPaths = controlV1PathProbeDefaultMaxPaths,
  }) {
    probeCalls += 1;
    return super.probePaths(
      profileId,
      url: url,
      timeoutMs: timeoutMs,
      expected: expected,
      recordSamples: recordSamples,
      maxPaths: maxPaths,
    );
  }
}

final class _FailingStartupProbeClient extends MockNetPilotControlV1Client {
  _FailingStartupProbeClient() : super(hostBinding: testControlV1HostBinding());

  int probeCalls = 0;

  @override
  Future<PathProbeResultView> probePaths(
    String profileId, {
    required String url,
    required int timeoutMs,
    required String expected,
    bool recordSamples = true,
    int maxPaths = controlV1PathProbeDefaultMaxPaths,
  }) {
    probeCalls += 1;
    return Future<PathProbeResultView>.error(
      StateError('startup probe failed'),
    );
  }
}
