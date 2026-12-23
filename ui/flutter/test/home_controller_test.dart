import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_transport.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/control_v1_path_probe_adapter.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/bridge/runtime_helpers.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/diagnostics/startup_self_test_state.dart';
import 'package:netpilot/diagnostics/diagnostic_export_policy.dart';
import 'package:netpilot/diagnostics/tunnel_status_refresh_coordinator.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_screen.dart';
import 'package:netpilot/home/home_selector_selection_result.dart';
import 'package:netpilot/home/home_shell.dart';
import 'package:netpilot/home/home_traffic_overview.dart';
import 'package:netpilot/home/home_view_state.dart';
import 'package:netpilot/profile/profile_editor_state.dart';
import 'package:netpilot/profile/profile_hydration_state.dart';
import 'package:netpilot/profile/profile_import_state.dart';

import 'support/control_v1_test_support.dart';
import 'support/enhancement_cache_fixtures.dart';
import 'package:netpilot/home/target_memory_clear.dart';
import 'support/selector_group_fixtures.dart';
import 'support/target_evidence_fixtures.dart';
import 'support/tunnel_status_fixtures.dart';

void main() {
  test(
      'group probe does one OP167 and consumes only a matching native post-probe group',
      () async {
    final binding = TestWidgetsFlutterBinding.ensureInitialized();
    const channel = BasicMessageChannel<Object?>(
        'netpilot/android-inspections', StandardMessageCodec());
    MockBridge.reset();
    final client = RecordingSelectorClient(liveSelectorMembers: const {
      'Gateway': ['A', 'B']
    });
    final bridge = _GroupProbeBridge(client);
    await bridge.saveProfile(providerSelectorProfileYaml,
        sourceName: 'probe.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    await controller.startTunnel(confirmRecovery: () async => true);
    final status = controller.state.tunnelStatus;
    var replyProfile = controller.state.profile!.id;
    var network = '1:1:1:1:21';
    final requests = <List<Object?>>[];
    binding.defaultBinaryMessenger.setMockDecodedMessageHandler(channel,
        (raw) async {
      final request = raw! as List<Object?>;
      requests.add(request);
      if (request.first == 'selectorProbeNetwork') return network;
      return {
        'profileId': replyProfile,
        'network': network,
        'selectors': pb.ReadLiveSelectorGroupsResponse(
            tunnelRunning: true,
            ownerEpoch: request[7]! as String,
            proxyRevision: Int64.parseInt(request[8]! as String),
            groups: [
              reads.LiveSelectorGroupState(
                  groupName: 'Gateway',
                  now: 'A',
                  usesProvider: true,
                  effectiveMembers: ['A', 'B'],
                  memberLatencyMs: [const MapEntry('A', 31)])
            ]).writeToBuffer(),
        'delays': {'A': 31, 'B': null},
      };
    });
    addTearDown(() => binding.defaultBinaryMessenger
        .setMockDecodedMessageHandler(channel, null));
    client.operations.clear();
    final result = await controller.probeSelectorGroup('Gateway');
    expect(client.operations.where((op) => op == 'OP167'), ['OP167']);
    expect(requests.single.take(7), [
      'probeSelectorGroup',
      replyProfile,
      status.lifecycle.sessionCursor!.opaqueId,
      status.lifecycle.sessionCursor!.generation,
      status.lifecycle.sessionCursor!.revision,
      status.lifecycle.artifactApply.appliedArtifact!.configSha256,
      'Gateway'
    ]);
    expect(result!.selectors.groups['Gateway']!.memberLatencyMs, {'A': 31});
    expect(result.measurements.results.map((item) => item.ok), [true, false]);
    final first =
        controller.recentSelectorProbes('Gateway', result.selectors)!.latest;
    final second = (await controller.probeSelectorGroup('Gateway'))!;
    expect(
        controller.recentSelectorProbes('Gateway', second.selectors)?.previous,
        same(first));
    network = '1:1:1:2:22';
    final moved = await controller.readLiveSelectorGroups();
    expect(controller.recentSelectorProbes('Gateway', moved), isNull);
    final remeasured = (await controller.probeSelectorGroup('Gateway'))!;
    expect(
        controller
            .recentSelectorProbes('Gateway', remeasured.selectors)!
            .previous,
        isNull);
    final url = controller.probeUrlController.text;
    controller.probeUrlController.text = 'https://other.test';
    // A diagnostics draft is unrelated to the selector test's URL or cache.
    final again = (await controller.probeSelectorGroup('Gateway'))!;
    expect(requests.last[9], url);
    expect(again.measurements.url, url);
    expect(
        controller.recentSelectorProbes('Gateway', again.selectors)?.previous,
        isNotNull);
    expect(controller.probeUrlController.text, 'https://other.test');
    replyProfile = 'other-profile';
    expect(await controller.probeSelectorGroup('Gateway'), isNull);
  });

  test(
      'Home OP110 requests 40/1/1 while a full runtime read retains its limits',
      () async {
    MockBridge.reset();
    final client = RecordingSelectorClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved =
        await bridge.saveProfile(sampleConfig, sourceName: 'home.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    client.runtimeLimits.clear();
    await controller.readHomeTraffic(saved.profileId);
    await bridge.runtimeConfig(saved.profileId);
    expect(client.runtimeLimits, [(40, 1, 1), (200, 200, 50)]);
  });

  test('live provider selectors follow OP166 and drop the pre-stop snapshot',
      () async {
    MockBridge.reset();
    final client = RecordingSelectorClient(liveSelectorMembers: const {
      'Gateway': ['Provider One', 'Provider Two'],
    });
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved = await bridge.saveProfile(providerSelectorProfileYaml,
        sourceName: 'provider.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    expect(controller.state.profile!.proxyGroups.single.proxies, isEmpty);
    expect((await controller.readLiveSelectorGroups())?.tunnelRunning, isFalse);

    await controller.startTunnel(confirmRecovery: () async => true);
    final ready = (await controller.readLiveSelectorGroups())!;
    final group = ready.groups['Gateway']!;
    expect(group.usesProvider, isTrue);
    expect(group.now, 'Provider One');
    expect(group.effectiveMembers, ['Provider One', 'Provider Two']);
    client.operations.clear();

    await controller.setSelectorGroupSelection(
        const SelectorGroupSelectionAction.select(
            groupName: 'Gateway', memberName: 'Provider Two'));
    final selected = (await controller.readLiveSelectorGroups())!;
    expect(selected.ownerEpoch, ready.ownerEpoch);
    expect(selected.proxyRevision, greaterThan(ready.proxyRevision));
    expect(selected.groups['Gateway']!.now, 'Provider Two');

    await controller.setSelectorGroupSelection(
        const SelectorGroupSelectionAction.resetGroup(groupName: 'Gateway'));
    final reset = (await controller.readLiveSelectorGroups())!;
    expect(reset.groups['Gateway']!.now, 'Provider One');
    expect(reset.proxyRevision, greaterThan(selected.proxyRevision));
    expect(client.calls.map((call) => call.profileId),
        [saved.profileId, saved.profileId]);
    expect(client.operations,
        ['OP166', 'OP110', 'OP167', 'OP166', 'OP110', 'OP167']);

    final captured = Completer<void>();
    final release = Completer<void>();
    client.afterLiveRead = (snapshot) async {
      captured.complete();
      await release.future;
      return snapshot;
    };
    final old = controller.readLiveSelectorGroups();
    await captured.future;
    client.afterLiveRead = null;
    await controller.stopTunnel();
    release.complete();
    expect(await old, isNull);
    expect((await controller.readLiveSelectorGroups())?.groups, isEmpty);
  });

  test('selector actions use current CAS revisions and read back each commit',
      () async {
    MockBridge.reset();
    final client = RecordingSelectorClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved = await bridge.saveProfile(selectorProfileYaml,
        sourceName: 'selectors.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final initial = controller.state.runtimeConfig!;
    final barrier = Completer<void>();
    client.beforeSelection = barrier.future;
    client.operations.clear();

    const choose = SelectorGroupSelectionAction.select(
        groupName: 'Gateway', memberName: 'Edge West');
    final selecting = controller.setSelectorGroupSelection(choose);
    expect(controller.state.operation.busy, isTrue);
    expect((await controller.setSelectorGroupSelection(choose)).status,
        HomeSelectorSelectionStatus.busy);
    expect(client.calls, hasLength(1));
    barrier.complete();
    final result = await selecting;
    expect(result.status, HomeSelectorSelectionStatus.confirmed);
    final selected = result.runtimeConfig;
    client.beforeSelection = null;
    expect(client.operations, ['OP166', 'OP110']);
    expect(client.calls.single.profileId, saved.profileId);
    expect(client.calls.single.configurationRevision,
        initial.configurationRevision);
    expect(client.calls.single.controlRevision, BigInt.zero);
    expect(client.calls.single.closeExisting, isFalse);
    expect(selected?.selectorOverrides.selections, {'Gateway': 'Edge West'});
    expect(controller.state.runtimeConfig, same(selected));
    expect(controller.state.operation.busy, isFalse);

    await controller.setSelectorGroupSelection(
        const SelectorGroupSelectionAction.resetGroup(groupName: 'Gateway'),
        closeExistingConnections: true);
    expect(
        controller.state.runtimeConfig?.selectorOverrides.selections, isEmpty);
    expect(client.calls[1].closeExisting, isTrue);
    await controller.setSelectorGroupSelection(choose);
    await controller.setSelectorGroupSelection(
        const SelectorGroupSelectionAction.resetAll());
    expect(
        controller.state.runtimeConfig?.selectorOverrides.selections, isEmpty);
    expect(controller.state.runtimeConfig?.selectorOverrides.controlRevision,
        BigInt.from(4));
    expect(client.calls.map((call) => call.controlRevision),
        [BigInt.zero, BigInt.one, BigInt.two, BigInt.from(3)]);
    expect(client.operations, [
      'OP166',
      'OP110',
      'OP166',
      'OP110',
      'OP166',
      'OP110',
      'OP166',
      'OP110'
    ]);
  });

  test('selector CAS conflict reloads Core before the next tap', () async {
    MockBridge.reset();
    final client = RecordingSelectorClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved = await bridge.saveProfile(selectorProfileYaml,
        sourceName: 'selectors.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final original = controller.state.runtimeConfig!;
    await bridge.setSelectorGroupSelection(saved.profileId,
        expectedConfigurationRevision: original.configurationRevision,
        expectedControlRevision: BigInt.zero,
        action: const SelectorGroupSelectionAction.select(
            groupName: 'Gateway', memberName: 'Edge EU'));
    client.calls.clear();
    client.operations.clear();

    const choose = SelectorGroupSelectionAction.select(
        groupName: 'Gateway', memberName: 'Edge West');
    final conflict = await controller.setSelectorGroupSelection(choose);
    expect(conflict.status, HomeSelectorSelectionStatus.conflict);
    expect(conflict.committed, isFalse);
    expect(client.operations, ['OP166', 'OP110']);
    expect(controller.state.runtimeConfig!.selectorOverrides.selections,
        {'Gateway': 'Edge EU'});

    final retry = await controller.setSelectorGroupSelection(choose);
    expect(retry.status, HomeSelectorSelectionStatus.confirmed);
    expect(client.calls.map((call) => call.controlRevision),
        [BigInt.zero, BigInt.one]);
    expect(retry.runtimeConfig!.selectorOverrides.selections,
        {'Gateway': 'Edge West'});
  });

  for (final failedReads in [1, 2]) {
    test('selector commit survives $failedReads failed Core readbacks',
        () async {
      MockBridge.reset();
      final client = RecordingSelectorClient();
      final bridge = testNetPilotBridge(controlV1Client: client);
      await bridge.saveProfile(selectorProfileYaml,
          sourceName: 'selectors.yaml');
      final controller = HomeController(bridge: bridge);
      addTearDown(controller.dispose);
      await controller.start();
      var remaining = failedReads;
      client.afterRuntimeRead = (runtime) async {
        if (remaining-- > 0) throw TimeoutException('fixture readback');
        return runtime;
      };
      client.operations.clear();

      final select = await controller.setSelectorGroupSelection(
          const SelectorGroupSelectionAction.select(
              groupName: 'Gateway', memberName: 'Edge West'));
      expect(select.committed, isTrue);
      final saved =
          select.runtimeConfig?.selectorOverrides ?? select.committedOverrides!;
      expect(saved.controlRevision, BigInt.one);
      expect(saved.selections['Gateway'], 'Edge West');
      expect(
          select.status,
          failedReads == 1
              ? HomeSelectorSelectionStatus.confirmed
              : HomeSelectorSelectionStatus.failed);
      expect(client.operations, ['OP166', 'OP110', 'OP110']);
      client.operations.clear();

      final reset = await controller.setSelectorGroupSelection(
          const SelectorGroupSelectionAction.resetGroup(groupName: 'Gateway'));
      expect(reset.status, HomeSelectorSelectionStatus.confirmed);
      expect(
          client.operations, [if (failedReads == 2) 'OP110', 'OP166', 'OP110']);
      expect(client.calls.map((call) => call.controlRevision),
          [BigInt.zero, BigInt.one]);
      expect(controller.state.runtimeConfig!.selectorOverrides.selections,
          isEmpty);
    });
  }

  test(
      'target memory reset sends an exact empty clear and distinguishes ownership and failure',
      () async {
    MockBridge.reset();
    final bridge = _TargetMemoryBridge();
    final saved =
        await bridge.saveProfile(sampleConfig, sourceName: 'memory.yaml');
    final id = saved.profileId;
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final profile = controller.state.profile!;
    final cache = bridge.enhancementTargetCache;
    final now = DateTime.now().millisecondsSinceEpoch;
    cache
      ..response = (cacheRead(entries: [], snapshotUnixMs: now)..profileId = id)
      ..nowMs = (() => now);
    bridge.statusReads.add(() async => tunnelStatusFixture(
        state: TunnelLifecycleStateView.running,
        profileId: id,
        monitor: RuntimeMonitorStatusView(
            connectionState: RuntimeMonitorConnectionStateView.connected,
            routeAuthoritySource: RouteAuthoritySourceView(
                profileId: id,
                ownerEpoch: 'rm1:${'a' * 32}:1',
                artifactSha256: cacheHash()))));
    await controller.syncTunnelStatus();
    Future<TargetMemoryClearOutcome> clear({bool current = true}) =>
        controller.resetLearnedRouteMemory(profile, cacheTarget,
            isCurrentOwner: () => current);
    expect(
        await clear(current: false), TargetMemoryClearOutcome.ownershipChanged);
    expect(cache.prepares, 0);
    cache.affectedTargets = 0;
    expect(await clear(), TargetMemoryClearOutcome.alreadyEmpty);
    expect(cache.sends, 1);
    expect(
        cache.prepared.single.command.clearRuntimeEnhancementTargetCache.target
            .value,
        cacheTarget.value);
    cache.affectedTargets = 1;
    expect(await clear(), TargetMemoryClearOutcome.cleared);
    cache.readError = StateError('unavailable');
    expect(await clear(), TargetMemoryClearOutcome.failed);
    expect(cache.sends, 2);
  });

  test(
      'reopened and resumed Home exposes running controls while profile recovery is pending',
      () async {
    MockBridge.reset();
    final client = _BootstrapUnavailableCatalogClient()
      ..catalogUnavailable = false;
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved =
        await bridge.saveProfile(sampleConfig, sourceName: 'running.yaml');
    await bridge.startTunnel(profileId: saved.profileId, smartRouting: false);
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    client.blockProfileRestore();
    final startup = controller.start();
    await client.profileRestoreBlocked;
    try {
      for (final resume in [false, true]) {
        if (resume) {
          controller.handleLifecycle('paused');
          controller.handleLifecycle('resumed');
        }
        await controller.syncTunnelStatus();
        expect(controller.state.recoveringStartup, isTrue);
        expect(controller.state.tunnelStatus.lifecycle.state,
            TunnelLifecycleStateView.running);
        expect(controller.state.tunnelStatusUnconfirmed, isFalse);
        expect(controller.state.tunnelMutationBlocked, isFalse);
      }
    } finally {
      client.releaseProfileRestore();
      await startup;
    }
  });

  test(
      'Home traffic refresh scopes presentation but publishes authority changes',
      () async {
    MockBridge.reset();
    final bridge = _QueuedTunnelStatusBridge();
    await bridge.saveProfile(sampleConfig, sourceName: 'traffic.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final profile = controller.state.workspace.profile!;
    final session = TunnelSessionCursorView(
        opaqueId: 'a' * 64, generation: 1, revision: 1, updatedAt: 1);
    TunnelStatusView running(int bytes, {bool ingress = true}) =>
        tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: profile.id,
          session: session,
          hostRuntimeActive: true,
          ingressActive: ingress,
          controlEndpointActive: true,
          nativeOwnerConfirmed: true,
          observedAt: bytes,
          activeElapsedMs: bytes,
          monitor: RuntimeMonitorStatusView(
            connectionState: RuntimeMonitorConnectionStateView.connected,
            observationsReported: bytes,
            sessionNodeTraffic: {'node': (upload: bytes, download: 1)},
          ),
        );
    bridge.statusReads.add(() async => running(1));
    await controller.syncTunnelStatus();
    expect(controller.state.tunnelAuthorityReady, isTrue);
    var controllerChanges = 0, presentationChanges = 0, byteChanges = 0;
    controller.addListener(() => controllerChanges++);
    controller.presentationChanges.addListener(() => presentationChanges++);
    controller.sessionNodeTraffic.addListener(() => byteChanges++);
    Future<void> refresh(Future<TunnelStatusView> Function() response) async {
      bridge.statusReads.add(response);
      await controller.readHomeTraffic(profile.id);
      await Future<void>.delayed(Duration.zero);
    }

    final inFlight = Completer<TunnelStatusView>();
    bridge.statusReads.add(() => inFlight.future);
    final sync = controller.syncTunnelStatus(ensureFreshAfterActive: true);
    Future<TunnelStatusView> next() async => running(99);
    bridge.statusReads.add(next);
    await controller.readHomeTraffic(profile.id);
    inFlight.complete(running(1));
    await sync;
    await pumpEventQueue();
    expect(bridge.statusReads, [next]);
    bridge.statusReads.clear();
    controllerChanges = presentationChanges = byteChanges = 0;

    final traffic = running(2);
    await refresh(() async => traffic);
    expect(controller.state.tunnelStatus, same(traffic));
    expect(controllerChanges, 1);
    expect(presentationChanges, 0);
    expect(byteChanges, 1);
    expect(controller.sessionNodeTraffic.value!['node']!.upload, 2);

    await refresh(() async => running(2));
    expect(controllerChanges, 2);
    expect(presentationChanges, 0);
    expect(byteChanges, 1);

    await refresh(() async => running(2, ingress: false));
    expect(controller.state.tunnelStatus.runtime.ingressActive, isFalse);
    expect(presentationChanges, 1);
    await refresh(() async => throw StateError('unconfirmed status'));
    expect(controller.state.tunnelStatusUnconfirmed, isTrue);
    expect(presentationChanges, 2);
    await refresh(() async => running(2, ingress: false));
    expect(controller.state.tunnelStatusUnconfirmed, isFalse);
    expect(presentationChanges, 3);
  });

  test(
      'Home Start keeps original policy while notification permission is pending',
      () async {
    MockBridge.reset();
    final client = _DeferredPermissionRoutingPolicyClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(sampleConfig,
        sourceName: 'permission-policy.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releasePermission);
    await controller.start();
    final profile = controller.state.workspace.profile!;
    final catalogVersion = controller.state.workspace.catalogStateVersion;
    final originalPolicy = controller.state.runtimeConfig!.routingPolicy!;
    client.blockPermission = true;

    final start = controller.startTunnel(confirmRecovery: () async => true);
    await client.permissionEntered.future;
    // Independent Core policy mutation and a normal runtime refresh retain the
    // same hydrated profile content and catalog owner during the permission UI.
    await client.selectBuiltInPolicy(
      profile.id,
      const BuiltInPolicyRefView(id: 'stable-v1', version: 1),
      expectedProfileContentSha256: profile.contentSha256,
      expectedCurrentPolicySha256: originalPolicy.policySha256,
    );
    await controller.refreshRuntimeData(force: true);
    final laterPolicy = controller.state.runtimeConfig!.routingPolicy!;
    expect(laterPolicy.policySha256, isNot(originalPolicy.policySha256));
    expect(controller.state.workspace.profile!.id, profile.id);
    expect(controller.state.workspace.profile!.contentSha256,
        profile.contentSha256);
    expect(controller.state.workspace.catalogStateVersion, catalogVersion);
    expect(laterPolicy.resolvedProfileContentSha256, profile.contentSha256);

    client.releasePermission();
    await start;
    expect(client.lastStartRoutingPolicySha256, originalPolicy.policySha256);
    expect(
        client.lastStartRoutingPolicySha256, isNot(laterPolicy.policySha256));
  });

  test('Home Start captures the hydrated authoritative routing-policy hash',
      () async {
    MockBridge.reset();
    final client = _AuthoritativeRoutingPolicyClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(sampleConfig, sourceName: 'start-policy.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final policy = controller.state.runtimeConfig!.routingPolicy!;
    expect(policy.authoritative, isTrue);
    expect(policy.resolvedProfileContentSha256,
        controller.state.workspace.profile!.contentSha256);
    await controller.startTunnel(confirmRecovery: () async => true);
    expect(client.lastStartRoutingPolicySha256, policy.policySha256);
  });

  HomeController createController() {
    return HomeController(
      bridge: testNetPilotBridge(),
    );
  }

  test('import guide waits for its durable marker and exact clear', () async {
    MockBridge.reset();
    final host = testMockControlV1Client();
    final bridge = _GuideCheckpointBarrierBridge(host);
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(bridge.release);
    await controller.start();
    controller.contentController.text = sampleConfig;
    final saving = controller.importProfile(
      confirmPreview: (preview) async =>
          ProfileImportSaveDecision(preview.profile.sourceName),
    );
    await bridge.setEntered.future;
    final profile = controller.state.workspace.profile!;
    expect(controller.showsProfileIntroduction(profile), isFalse);
    final independent = testNetPilotBridge(controlV1Client: host);
    expect((await independent.loadUiPreferences()).profileIntroductionSha256,
        isEmpty);

    bridge.allowSet.complete();
    await saving;
    expect(controller.showsProfileIntroduction(profile), isTrue);
    final marker =
        (await independent.loadUiPreferences()).profileIntroductionSha256;
    expect(marker, matches(r'^[0-9a-f]{64}$'));

    final dismissing = controller.dismissProfileIntroduction(profile);
    await bridge.clearEntered.future;
    expect(controller.showsProfileIntroduction(profile), isTrue);
    await controller.dismissProfileIntroduction(profile);
    expect((await independent.loadUiPreferences()).profileIntroductionSha256,
        marker);
    bridge.allowClear.complete();
    await dismissing;
    expect(controller.showsProfileIntroduction(profile), isFalse);
    expect((await independent.loadUiPreferences()).profileIntroductionSha256,
        isEmpty);
  });

  test('unfinished import guide survives cold restore and skip clears it',
      () async {
    MockBridge.reset();
    final host = testMockControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: host);
    final original = HomeController(bridge: bridge);
    addTearDown(original.dispose);
    await original.start();
    await bridge.updateUiLanguage('en');
    await bridge.acknowledgeQuickSettingsHint();
    original.contentController.text = sampleConfig;
    await original.importProfile(
      confirmPreview: (preview) async =>
          ProfileImportSaveDecision(preview.profile.sourceName),
    );
    final imported = original.state.workspace.profile!;
    expect(original.showsProfileIntroduction(imported), isTrue);
    final marker = (await bridge.loadUiPreferences()).profileIntroductionSha256;
    expect(marker, matches(r'^[0-9a-f]{64}$'));
    original.dispose();

    final coldBridge = testNetPilotBridge(controlV1Client: host);
    final cold = HomeController(bridge: coldBridge);
    addTearDown(cold.dispose);
    await cold.start();
    final restored = cold.state.workspace.profile!;
    expect(restored.id, imported.id);
    expect(cold.showsProfileIntroduction(restored), isTrue);
    final before = await coldBridge.loadUiPreferences();
    expect(before.profileIntroductionSha256, marker);
    expect(before.language, 'en');
    expect(before.quickSettingsHintAcknowledged, isTrue);
    await cold.dismissProfileIntroduction(restored);
    expect(cold.showsProfileIntroduction(restored), isFalse);
    final after = await coldBridge.loadUiPreferences();
    expect(after.profileIntroductionSha256, isEmpty);
    expect(after.language, 'en');
    expect(after.quickSettingsHintAcknowledged, isTrue);
    cold.dispose();

    final reopened =
        HomeController(bridge: testNetPilotBridge(controlV1Client: host));
    addTearDown(reopened.dispose);
    await reopened.start();
    expect(reopened.showsProfileIntroduction(reopened.state.workspace.profile!),
        isFalse);
  });

  test('guide remains hidden when the restored profile content changed',
      () async {
    MockBridge.reset();
    final host = testMockControlV1Client();
    final bridge = testNetPilotBridge(controlV1Client: host);
    final original = HomeController(bridge: bridge);
    addTearDown(original.dispose);
    await original.start();
    original.contentController.text = sampleConfig;
    await original.importProfile(
      confirmPreview: (preview) async =>
          ProfileImportSaveDecision(preview.profile.sourceName),
    );
    final imported = original.state.workspace.profile!;
    final marker = (await bridge.loadUiPreferences()).profileIntroductionSha256;
    original.dispose();
    await bridge.saveProfile(
      sampleConfig.replaceFirst('demo-vmess-1', 'modified'),
      sourceName: imported.sourceName,
      profileId: imported.id,
      expectedProfileContentSha256: imported.contentSha256,
    );
    final coldBridge = testNetPilotBridge(controlV1Client: host);
    final cold = HomeController(bridge: coldBridge);
    addTearDown(cold.dispose);
    await cold.start();
    final active = cold.state.workspace.profile!;
    expect(active.id, imported.id);
    expect(active.contentSha256, isNot(imported.contentSha256));
    expect(cold.showsProfileIntroduction(active), isFalse);
    await cold.dismissProfileIntroduction(imported);
    expect((await coldBridge.loadUiPreferences()).profileIntroductionSha256,
        marker);
  });

  testWidgets('live graph opens the exact target and backs to the same page',
      (tester) async {
    MockBridge.reset();
    final host = _GraphRoutingRecordClient();
    final bridge = testNetPilotBridge(controlV1Client: host);
    final controller = _GraphNavigationTestController(bridge);
    addTearDown(controller.dispose);
    late HomeViewState stopped;
    await tester.runAsync(() async {
      await bridge.saveProfile(sampleConfig, sourceName: 'graph.yaml');
      await controller.start();
      stopped = controller.state;
      await controller.startTunnel(confirmRecovery: () async => true);
    });
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: HomeScreen.withController(controller: controller))));
    await tester.pumpAndSettle();
    final graph = find.byType(HomeTrafficOverview);
    final open = tester.widget<HomeTrafficOverview>(graph).onOpen!;
    const target = TargetIdentityView(
        kind: 'domain',
        value: 'routing-record.example',
        port: 8443,
        protocol: 'tcp',
        family: 'any');
    host.records.profile = controller.state.workspace.profile!;
    host.records.firstDetails = targetFixturePage(
        profile: host.records.profile,
        details: true,
        selected: target,
        revision: controller.state.runtimeConfig!.configurationRevision);

    open(target);
    await tester.pumpAndSettle();
    final record = find.byType(TargetDetailsPage);
    expect(record, findsOneWidget);
    expect(tester.widget<TargetDetailsPage>(record).target, target);
    expect(tester.widget<TargetDetailsPage>(record).prioritizeRoutingHistory,
        isTrue);
    expect(tester.widget<TargetDetailsPage>(record).isCurrentOwner(), isTrue);
    expect(controller.state.route, HomeRoute.home);
    expect(host.records.detailReads, 1);
    expect(host.records.listReads, 0);
    expect(find.byKey(const Key('target-list-scroll')), findsNothing);
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(graph, findsOneWidget);

    open(target);
    await tester.pumpAndSettle();
    controller.showState(stopped);
    await tester.pumpAndSettle();
    expect(tester.widget<TargetDetailsPage>(record).isCurrentOwner(), isFalse);
    expect(find.byKey(const Key('target-previous-owner')), findsOneWidget);
    final check = find.byKey(const Key('target-details-verify'));
    expect(tester.widget<FilledButton>(check).onPressed, isNull);
    await tester.pageBack();
    await tester.pumpAndSettle();

    open(target); // Old graph receipt cannot open a current target.
    await tester.pumpAndSettle();
    expect(record, findsNothing);
    expect(controller.state.route, HomeRoute.home);
    await tester.pumpWidget(const SizedBox.shrink());
  });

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

  test('default UI diagnostic timers stay absent across lifecycle changes',
      () async {
    MockBridge.reset();
    final controller = createController();
    addTearDown(controller.dispose);

    controller.handleLifecycle('paused');
    await controller.start();
    expect(controller.isRuntimeRefreshPeriodicActive, isFalse);
    expect(controller.isUiSessionHeartbeatActive, isFalse);

    controller.handleLifecycle('resumed');
    expect(controller.isRuntimeRefreshPeriodicActive, isFalse);
    expect(controller.isUiSessionHeartbeatActive, isFalse);
    controller.handleLifecycle('inactive');
    expect(controller.isRuntimeRefreshPeriodicActive, isFalse);
    expect(controller.isUiSessionHeartbeatActive, isFalse);
    controller.handleLifecycle('resumed');
    expect(controller.isRuntimeRefreshPeriodicActive, isFalse);
    expect(controller.isUiSessionHeartbeatActive, isFalse);
    await pumpEventQueue();
    expect(controller.state.notificationPermission?.granted, isTrue);
    expect(
        MockBridge.hostDiagnosticsSnapshot.ui?.currentSession?.heartbeatCount ??
            0,
        0);
  });

  test('opted-in UI heartbeat reports lifecycle and resumes sampling',
      () async {
    MockBridge.reset();
    final controller = HomeController(
      bridge: testNetPilotBridge(),
      enableUiHeartbeat: true,
    );
    addTearDown(controller.dispose);
    await controller.start();
    await pumpEventQueue();

    final foreground = MockBridge.hostDiagnosticsSnapshot.ui!.currentSession!;
    expect(foreground.sequence, greaterThan(0));
    expect(foreground.lifecycle, UiLifecycleStateView.resumed);
    expect(controller.isUiSessionHeartbeatActive, isTrue);

    controller.handleLifecycle('paused');
    await pumpEventQueue();
    final paused = MockBridge.hostDiagnosticsSnapshot.ui!.currentSession!;
    expect(paused.sessionId, foreground.sessionId);
    expect(paused.sequence, greaterThan(foreground.sequence!));
    expect(paused.lifecycle, UiLifecycleStateView.paused);
    expect(controller.isUiSessionHeartbeatActive, isFalse);

    controller.handleLifecycle('resumed');
    await pumpEventQueue();
    final resumed = MockBridge.hostDiagnosticsSnapshot.ui!.currentSession!;
    expect(resumed.sessionId, foreground.sessionId);
    expect(resumed.sequence, greaterThan(paused.sequence!));
    expect(resumed.lifecycle, UiLifecycleStateView.resumed);
    expect(controller.isUiSessionHeartbeatActive, isTrue);
  });

  test('manual diagnostic exports keep default heartbeat sampling absent',
      () async {
    MockBridge.reset();
    final controller = createController();
    addTearDown(controller.dispose);
    await controller.start();
    final before = MockBridge.hostDiagnosticsSnapshot.ui;
    for (var attempt = 0; attempt < 2; attempt++) {
      await controller.exportDiagnostics(
          evidenceLevel: DiagnosticExportEvidenceLevel.summary);
      await pumpEventQueue();
      expect(controller.isUiSessionHeartbeatActive, isFalse);
      expect(controller.isRuntimeRefreshPeriodicActive, isFalse);
      expect(MockBridge.hostDiagnosticsSnapshot.ui, same(before));
      expect(MockBridge.lastExportedDiagnosticsText,
          contains('flutter_heartbeat_count=0'));
      expect(MockBridge.lastExportedDiagnosticsText,
          contains('flutter_ui_heartbeat_unavailable'));
      expect(MockBridge.lastExportedDiagnosticsText,
          isNot(contains('flutter_ui_heartbeat_ok')));
      controller.handleLifecycle('paused');
      controller.handleLifecycle('resumed');
      await pumpEventQueue();
    }
  });

  testWidgets('HomeScreen navigation installs no automatic input or UI polling',
      (tester) async {
    MockBridge.reset();
    final controller = createController();
    addTearDown(controller.dispose);
    tester.view.physicalSize = const Size(1200, 1400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: HomeScreen(controllerFactory: () => controller))));
    await tester.pumpAndSettle();

    final shell = tester.widget<HomeShell>(find.byType(HomeShell));
    expect(shell.onPointerDown, isNull);
    expect(shell.onPointerUp, isNull);
    expect(shell.onPointerCancel, isNull);
    expect(controller.isRuntimeRefreshPeriodicActive, isFalse);
    expect(controller.isUiSessionHeartbeatActive, isFalse);
    await tester.tap(find.bySemanticsIdentifier('netpilot.nav.activity'));
    await tester.pumpAndSettle();
    expect(controller.state.route, HomeRoute.activity);
    final runtimeReads = MockBridge.runtimeConfigCallCount;

    await tester.pump(const Duration(seconds: 12));
    expect(MockBridge.runtimeConfigCallCount, runtimeReads);
    expect(controller.isRuntimeRefreshPeriodicActive, isFalse);
    expect(controller.isUiSessionHeartbeatActive, isFalse);
    final shellContext = tester.element(find.byType(HomeShell));
    for (final state in [
      AppLifecycleState.inactive,
      AppLifecycleState.hidden,
      AppLifecycleState.paused,
      AppLifecycleState.resumed
    ]) {
      tester.binding.handleAppLifecycleStateChanged(state);
      await tester.pump();
      expect(TickerMode.valuesOf(shellContext).enabled,
          state == AppLifecycleState.resumed);
    }
    final ui = MockBridge.hostDiagnosticsSnapshot.ui;
    expect(ui?.currentSession?.heartbeatCount ?? 0, 0);
    expect(ui?.currentInput?.pointerDownCount ?? 0, 0);
    expect(ui?.currentInput?.pointerUpCount ?? 0, 0);
    expect(ui?.currentFrames?.frameCount ?? 0, 0);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets(
      'profile preview closes in place before system back leaves profiles',
      (tester) async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    await bridge.saveProfile(sampleConfig, sourceName: 'preview.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    tester.view.physicalSize = const Size(854, 604);
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.zh,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: HomeScreen(controllerFactory: () => controller))));
    await tester.pumpAndSettle();
    controller.selectDestination(HomeRoute.advancedProfiles);
    await tester.pumpAndSettle();
    for (final closeWithBack in [false, true]) {
      await tester.tap(find.text('预览配置'));
      await tester.pumpAndSettle();
      expect(find.text('本次预览'), findsOneWidget);
      expect(find.text('收起预览'), findsOneWidget);
      final result = controller.state.compiledPreview;
      if (closeWithBack) {
        tester.view.physicalSize = const Size(426, 624);
        await tester.pumpAndSettle();
        expect(find.text('收起预览').hitTestable(), findsOneWidget);
        expect(find.text('本次预览'), findsOneWidget);
        await tester.binding.handlePopRoute();
      } else {
        await tester.tap(find.text('收起预览'));
      }
      await tester.pumpAndSettle();
      expect(find.text('本次预览'), findsNothing);
      expect(find.text('预览配置'), findsOneWidget);
      expect(controller.state.route, HomeRoute.advancedProfiles);
      expect(controller.state.compiledPreview, same(result));
    }
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(controller.state.route, HomeRoute.home);
    await tester.pumpWidget(const SizedBox());
  });

  test('profile preview back preserves draft and secondary navigation',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    await bridge.saveProfile(sampleConfig, sourceName: 'preview.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    controller.selectDestination(HomeRoute.advancedProfiles);
    final draft = sampleConfig.replaceFirst('demo-vmess-1', 'previewed');
    controller.contentController.text = draft;
    await controller.previewProfileArtifact();
    controller.selectRoute(HomeRoute.advancedRules);
    controller.navigateBack();
    expect(controller.profilePreviewExpanded, isTrue);
    expect(controller.state.route, HomeRoute.advancedProfiles);
    controller.navigateBack();
    expect(controller.profilePreviewExpanded, isFalse);
    expect(controller.state.route, HomeRoute.advancedProfiles);
    expect(controller.contentController.text, draft);
    expect(controller.state.profileEditor.hasUnsavedChanges, isTrue);
    controller.navigateBack();
    expect(controller.state.route, HomeRoute.home);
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
    expect(() => controller.selectAdvancedSection(5), throwsRangeError);
  });

  test(
      'back follows the entry task and tab selection ends the previous journey',
      () {
    final controller = createController();
    addTearDown(controller.dispose);
    expect(controller.backRoute, isNull);
    controller.selectRoute(HomeRoute.advancedPolicy);
    controller.navigateBack();
    expect(controller.state.route, HomeRoute.home);

    controller.selectDestination(HomeRoute.advancedProfiles);
    controller.contentController.text = 'unsaved: profile text';
    controller.selectRoute(HomeRoute.advancedPolicy);
    controller.navigateBack();
    expect(controller.state.route, HomeRoute.advancedProfiles);
    expect(controller.contentController.text, 'unsaved: profile text');

    controller.selectRoute(HomeRoute.advancedRules);
    controller.selectDestination(HomeRoute.advancedProfiles);
    expect(controller.state.route, HomeRoute.advancedProfiles);
    controller.navigateBack();
    expect(controller.state.route, HomeRoute.home);

    controller.selectDestination(HomeRoute.activity);
    controller.selectRoute(HomeRoute.advancedDiagnostics);
    controller.navigateBack();
    expect(controller.state.route, HomeRoute.activity);
    controller.navigateBack();
    expect(controller.state.route, HomeRoute.home);
    expect(controller.backRoute, isNull);
  });

  test('returning through a content link does not create a navigation loop',
      () {
    final controller = createController();
    addTearDown(controller.dispose);
    controller.selectDestination(HomeRoute.advancedProfiles);
    controller.selectRoute(HomeRoute.advancedRules);
    controller.selectRoute(HomeRoute.advancedProfiles);
    controller.navigateBack();
    expect(controller.state.route, HomeRoute.home);
    controller.navigateBack();
    expect(controller.state.route, HomeRoute.home);
  });

  for (final replaceExisting in [false, true]) {
    test(
        'maintenance commit hydrates ${replaceExisting ? 'updated' : 'new active'} Profile, editor and rules without replay',
        () async {
      MockBridge.reset();
      final bridge = testNetPilotBridge();
      final old = await bridge.saveProfile(sampleConfig,
          sourceName: 'before-maintenance.yaml');
      final controller = HomeController(bridge: bridge);
      addTearDown(controller.dispose);
      await controller.start();
      controller.selectRoute(HomeRoute.advancedRules);
      final oldHash = controller.state.workspace.profile!.contentSha256;
      final content =
          sampleConfig.replaceFirst('demo-vmess-1', 'maintenance-vmess');
      final saved = await bridge.saveProfile(
        content,
        sourceName: 'after-maintenance.yaml',
        profileId: replaceExisting ? old.profileId : null,
        expectedProfileContentSha256: replaceExisting ? oldHash : null,
      );
      final commit = await bridge.upsertRuleOverlay(
          saved.profileId,
          RuleOverlayDraft(
            name: 'Restored direct rule',
            kind: 'DOMAIN',
            value: 'restore.example',
            strategy: 'manual_order',
            candidatePaths: [PathRefView(type: 'direct', name: '')],
            fixedPath: PathRefView(type: 'direct', name: ''),
          ));
      final committedCatalog = await bridge.listProfiles();

      await controller.synchronizeProfileMaintenanceCommit(commit);

      expect(controller.state.workspace.profile?.id, saved.profileId);
      expect(controller.state.workspace.profile?.sourceName,
          'after-maintenance.yaml');
      expect(
          controller.state.workspace.catalogActiveProfileId, saved.profileId);
      expect(
          controller.state.workspace.editorBinding?.profileId, saved.profileId);
      expect(controller.contentController.text, content);
      expect(controller.state.profileEditor.status, ProfileEditorStatus.saved);
      expect(controller.state.runtimeConfig?.profileId, saved.profileId);
      expect(controller.state.runtimeConfig?.ruleOverlays.single.value,
          'restore.example');
      expect(controller.state.runtimeConfig?.ruleOverlays.single.fixedPath?.key,
          'direct:');
      expect(controller.state.profileHydration.status,
          ProfileHydrationStatus.ready);
      expect(controller.state.route, HomeRoute.advancedRules);
      expect(controller.state.operation.error, isNull);
      expect((await bridge.listProfiles()).stateVersion,
          committedCatalog.stateVersion);
    });
  }

  for (final editDuringHydration in [false, true]) {
    test(
        'maintenance hydration preserves ${editDuringHydration ? 'later' : 'existing'} editor draft as detached content',
        () async {
      MockBridge.reset();
      final client = _BlockNextProfileDetailClient();
      final bridge = testNetPilotBridge(controlV1Client: client);
      await bridge.saveProfile(sampleConfig, sourceName: 'draft-owner.yaml');
      final controller = HomeController(bridge: bridge);
      addTearDown(controller.dispose);
      addTearDown(client.releaseProfileDetailRead);
      await controller.start();
      const draft = '# Keep my unrelated unfinished editor content';
      if (!editDuringHydration) controller.contentController.text = draft;
      final saved = await bridge.saveProfile(
        sampleConfig.replaceFirst('demo-vmess-1', 'restored-owner-vmess'),
        sourceName: 'restored-owner.yaml',
      );
      client.blockNextProfileDetailRead();
      final refresh = controller
          .synchronizeProfileMaintenanceCommit(_maintenanceCommit(saved));
      await client.profileDetailReadBlocked;
      if (editDuringHydration) controller.contentController.text = draft;
      client.releaseProfileDetailRead();
      await refresh;

      expect(controller.state.workspace.profile?.id, saved.profileId);
      expect(controller.state.runtimeConfig?.profileId, saved.profileId);
      expect(controller.contentController.text, draft);
      expect(controller.state.workspace.editorBinding, isNull);
      expect(
          controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
      expect(controller.state.profileHydration.status,
          ProfileHydrationStatus.ready);
      expect(controller.state.operation.error, isNull);
    });
  }

  test(
      'maintenance hydration failure retries only reads from its committed receipt',
      () async {
    MockBridge.reset();
    final client = _MaintenanceHydrationFailureClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(sampleConfig, sourceName: 'old-maintenance.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final saved = await bridge.saveProfile(
      sampleConfig.replaceFirst('demo-vmess-1', 'retry-maintenance-vmess'),
      sourceName: 'retry-maintenance.yaml',
    );
    final committedCatalog = await bridge.listProfiles();
    client.failNextDetail = true;

    await expectLater(
      controller.synchronizeProfileMaintenanceCommit(_maintenanceCommit(saved)),
      throwsA(anything),
    );
    expect(controller.state.profileHydration.status,
        ProfileHydrationStatus.failed);
    expect(client.detailReads, 2);
    await controller.retryProfileHydration();

    expect(client.detailReads, 3);
    expect(controller.state.workspace.profile?.id, saved.profileId);
    expect(
        controller.state.workspace.editorBinding?.profileId, saved.profileId);
    expect(
        controller.state.profileHydration.status, ProfileHydrationStatus.ready);
    expect((await bridge.listProfiles()).stateVersion,
        committedCatalog.stateVersion);
    expect((await bridge.listProfiles()).profiles, hasLength(2));
  });

  test('maintenance hydration invalidates an older in-flight startup restore',
      () async {
    MockBridge.reset();
    final client = _BlockNextProfileDetailClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(sampleConfig, sourceName: 'old-restore.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseProfileDetailRead);
    await controller.start();
    client.blockNextProfileDetailRead();
    final oldRestore = controller.restoreAppState();
    await client.profileDetailReadBlocked;
    final saved = await bridge.saveProfile(
      sampleConfig.replaceFirst('demo-vmess-1', 'new-restore-vmess'),
      sourceName: 'new-restore.yaml',
    );

    await controller
        .synchronizeProfileMaintenanceCommit(_maintenanceCommit(saved));
    client.releaseProfileDetailRead();
    await oldRestore;

    expect(controller.state.workspace.profile?.id, saved.profileId);
    expect(controller.state.workspace.profile?.sourceName, 'new-restore.yaml');
    expect(
        controller.state.profileHydration.status, ProfileHydrationStatus.ready);
    expect(controller.state.operation.error, isNull);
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
    expect(controller.isRuntimeRefreshPeriodicActive, isFalse);
    expect(controller.isUiSessionHeartbeatActive, isFalse);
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

  test('diagnostics explicit refresh preserves full runtime coverage',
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

  test('enhancement source reads use bounded positive evidence limits',
      () async {
    MockBridge.reset();
    final client = _RuntimeConfigLimitRecordingClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved = await bridge.saveProfile(sampleConfig,
        sourceName: 'grant-source-limits.yaml');
    final before = await bridge.runtimeConfig(saved.profileId);
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    client.runtimeConfigLimits.clear();

    final source = await controller.enhancementGrantSource(saved.profileId);

    // Zero means the bridge/Core defaults, not an empty evidence collection.
    // Verify the limits at the actual client boundary as well as authority.
    expect(client.runtimeConfigLimits, [(1, 1, 1)]);
    expect(source.config.profileId, saved.profileId);
    expect(source.config.configurationRevision, before.configurationRevision);
    expect(source.config.stateVersion, before.stateVersion);
    expect(source.tunnel.lifecycle.state, TunnelLifecycleStateView.stopped);
  });

  test(
      'enhancement source captures Core after blocked Host and independent evidence commit',
      () async {
    MockBridge.reset();
    final client = _BlockedGrantSourceHostClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved = await bridge.saveProfile(sampleConfig,
        sourceName: 'grant-source-order.yaml');
    final before = await bridge.runtimeConfig(saved.profileId);
    final core = _IndependentGrantSourceCoreState(before.stateVersion);
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    client.blockNextHostRead(core);

    final pending = controller.enhancementGrantSource(saved.profileId);
    await client.hostReadStarted.future;
    // This independent actor models a Core evidence commit while the Host
    // read is suspended. The Host read itself never changes Core state.
    await Future<void>(() => core.commitEvidenceOnly());
    client.releaseHostRead();
    final source = await pending;

    expect(core.commitCount, 1);
    expect(core.version.lineage, before.stateVersion.lineage);
    expect(core.version.generation, before.stateVersion.generation + 1);
    expect(source.config.stateVersion, core.version);
    expect(source.config.profileId, before.profileId);
    expect(source.config.configurationRevision, before.configurationRevision);
    expect(source.config.runtimePolicy.toJson(), before.runtimePolicy.toJson());
    expect(client.runtimeConfigLimits, [(1, 1, 1)]);
    expect(client.capturedCoreVersions, [core.version]);
    expect(source.tunnel.lifecycle.state, TunnelLifecycleStateView.stopped);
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

  test('stopped runtime commit settles on a fresh known inactive Host read',
      () async {
    MockBridge.reset();
    final bridge = _QueuedTunnelStatusBridge();
    await bridge.saveProfile(sampleConfig, sourceName: 'inactive-apply.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final policy = controller.state.runtimeConfig!.runtimePolicy
        .copyWith(strategy: 'latency_first');
    await controller.updateRuntimePolicy(policy);
    expect(controller.state.operation.notice?.kind,
        UiMessageKind.runtimeApplyCommitted);
    expect(controller.isTunnelStatusPolling, isTrue);
    bridge.statusReads.add(() async => _knownStoppedRuntimeStatus());
    await controller.syncTunnelStatus();
    expect(controller.state.operation.notice?.kind,
        UiMessageKind.runtimeApplyNotRequired);
    expect(controller.isTunnelStatusPolling, isFalse);
    expect(
        controller
            .state.tunnelStatus.lifecycle.artifactApply.targetCoreStateVersion,
        isNull);
    expect(
        controller
            .state.tunnelStatus.lifecycle.artifactApply.appliedCoreStateVersion,
        isNull);
  });

  test('Host response started before commit cannot settle its inactive apply',
      () async {
    MockBridge.reset();
    final bridge = _QueuedTunnelStatusBridge();
    await bridge.saveProfile(sampleConfig,
        sourceName: 'inactive-apply-old-read.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final readStarted = Completer<void>();
    final oldResponse = Completer<TunnelStatusView>();
    bridge.statusReads.add(() {
      readStarted.complete();
      return oldResponse.future;
    });
    final oldRead = controller.syncTunnelStatus();
    await readStarted.future;
    await controller.updateRuntimePolicy(controller
        .state.runtimeConfig!.runtimePolicy
        .copyWith(strategy: 'latency_first'));
    oldResponse.complete(_knownStoppedRuntimeStatus());
    await oldRead;
    expect(controller.state.operation.notice?.kind,
        UiMessageKind.runtimeApplyCommitted);
    expect(controller.isTunnelStatusPolling, isTrue);
    bridge.statusReads.add(() async => _knownStoppedRuntimeStatus());
    await controller.syncTunnelStatus();
    expect(controller.state.operation.notice?.kind,
        UiMessageKind.runtimeApplyNotRequired);
    expect(controller.isTunnelStatusPolling, isFalse);
  });

  testWidgets(
      'inactive apply settles after a poll warning without losing notice owner',
      (tester) async {
    MockBridge.reset();
    final bridge = _QueuedTunnelStatusBridge();
    await bridge.saveProfile(sampleConfig,
        sourceName: 'inactive-apply-warning.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    await controller.updateRuntimePolicy(controller
        .state.runtimeConfig!.runtimePolicy
        .copyWith(strategy: 'latency_first'));
    bridge.statusReads
        .add(() => Future.error(StateError('transient Host read failure')));
    await tester.pump(const Duration(seconds: 1));
    expect(controller.state.operation.tunnelReadWarning, isNotNull);
    expect(controller.state.operation.notice?.kind,
        UiMessageKind.runtimeApplyCommitted);
    expect(controller.isTunnelStatusPolling, isTrue);
    bridge.statusReads.add(() async => _knownStoppedRuntimeStatus());
    await tester.pump(const Duration(seconds: 1));
    expect(controller.state.operation.notice?.kind,
        UiMessageKind.runtimeApplyNotRequired);
    expect(controller.state.operation.tunnelReadWarning, isNull);
    expect(controller.isTunnelStatusPolling, isFalse);
    await tester.pump(const Duration(seconds: 4));
    expect(controller.state.operation.notice, isNull);
    controller.dispose();
    await tester.pump();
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

  test('retained failed owner requires its independent Stop confirmation',
      () async {
    MockBridge.reset();
    final bridge = _FailedStopRecoveryBridge();
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.syncTunnelStatus();
    final cursor = controller.state.tunnelStatus.lifecycle.sessionCursor;
    var corruptConfirmations = 0;

    await controller.runTunnelSecondaryAction(confirmRecovery: () async {
      corruptConfirmations += 1;
      return true;
    });
    expect(bridge.stopCalls, 0);
    await controller.runTunnelSecondaryAction(
      confirmRecovery: () async => throw StateError('wrong confirmation'),
      confirmStopRecovery: () async => false,
    );
    expect(bridge.stopCalls, 0);
    await controller.runTunnelSecondaryAction(
      confirmRecovery: () async => throw StateError('wrong confirmation'),
      confirmStopRecovery: () async => true,
    );

    expect(corruptConfirmations, 0);
    expect(bridge.stopCalls, 1);
    expect(bridge.expectedStopCursor, cursor);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopped);
  });

  test('retained Stop confirmation and in-flight Stop reject duplicate taps',
      () async {
    MockBridge.reset();
    final bridge = _FailedStopRecoveryBridge()
      ..stopReply = Completer<TunnelStatusView>();
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.syncTunnelStatus();
    final confirmation = Completer<bool>();
    var confirmations = 0;
    final recovery = controller.runTunnelSecondaryAction(
      confirmRecovery: () async => false,
      confirmStopRecovery: () {
        confirmations += 1;
        return confirmation.future;
      },
    );
    await controller.runTunnelSecondaryAction(
      confirmRecovery: () async => false,
      confirmStopRecovery: () async {
        confirmations += 1;
        return true;
      },
    );
    expect(confirmations, 1);
    confirmation.complete(true);
    await pumpEventQueue();
    expect(bridge.stopCalls, 1);
    expect(controller.state.tunnelStopInProgress, isTrue);
    await controller.runTunnelSecondaryAction(
      confirmRecovery: () async => false,
      confirmStopRecovery: () async => true,
    );
    expect(bridge.stopCalls, 1);
    bridge.stopReply!.complete(_knownStoppedRuntimeStatus());
    await recovery;
    expect(controller.state.tunnelFailureResolutionInProgress, isFalse);
    expect(controller.state.tunnelStopInProgress, isFalse);
  });

  test('equivalent status and profile refresh permit one confirmed Stop',
      () async {
    MockBridge.reset();
    final bridge = _FailedStopRecoveryBridge();
    await bridge.saveProfile(sampleConfig, sourceName: 'same-recovery.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.restoreAppState();
    await controller.syncTunnelStatus();
    final statusOwner = controller.state.tunnelStatus;
    final profileOwner = controller.state.workspace.profile!;
    final cursor = statusOwner.lifecycle.sessionCursor!;
    final confirmation = Completer<bool>();
    final recovery = controller.runTunnelSecondaryAction(
      confirmRecovery: () async => false,
      confirmStopRecovery: () => confirmation.future,
    );

    await controller.restoreAppState();
    bridge.status = _failedTunnelStatus(
      profileId: statusOwner.lifecycle.profileId!,
      hostStateVersion: statusOwner.lifecycle.hostStateVersion!,
      session: TunnelSessionIdentityView.session(TunnelSessionCursorView(
        opaqueId: cursor.opaqueId,
        generation: cursor.generation,
        revision: cursor.revision,
        updatedAt: cursor.updatedAt,
      )),
    );
    await controller.syncTunnelStatus();
    expect(controller.state.tunnelStatus, isNot(same(statusOwner)));
    expect(controller.state.tunnelStatus.lifecycle.sessionCursor, cursor);
    expect(controller.state.workspace.profile?.id, profileOwner.id);
    expect(controller.state.workspace.profile?.contentSha256,
        profileOwner.contentSha256);
    confirmation.complete(true);
    await recovery;

    expect(bridge.stopCalls, 1);
    expect(bridge.expectedStopCursor, cursor);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopped);
  });

  test('changed exact cursor invalidates pending Stop recovery consent',
      () async {
    MockBridge.reset();
    final bridge = _FailedStopRecoveryBridge();
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.syncTunnelStatus();
    final confirmation = Completer<bool>();
    final recovery = controller.runTunnelSecondaryAction(
      confirmRecovery: () async => false,
      confirmStopRecovery: () => confirmation.future,
    );
    final cursor = bridge.status.lifecycle.sessionCursor!;
    final fresh = TunnelSessionCursorView(
      opaqueId: cursor.opaqueId,
      generation: cursor.generation,
      revision: cursor.revision + 1,
      updatedAt: cursor.updatedAt + 1,
    );
    bridge.status = _failedTunnelStatus(
      profileId: 'retained-profile',
      hostStateVersion: MockBridge.hostStateVersion,
      session: TunnelSessionIdentityView.session(fresh),
    );
    await controller.syncTunnelStatus();
    confirmation.complete(true);
    await recovery;

    expect(bridge.stopCalls, 0);
    expect(controller.state.tunnelStatus.lifecycle.sessionCursor, fresh);
  });

  test('profile source change invalidates pending Stop recovery consent',
      () async {
    MockBridge.reset();
    final bridge = _FailedStopRecoveryBridge();
    await bridge.saveProfile(sampleConfig, sourceName: 'before-recovery.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.restoreAppState();
    await controller.syncTunnelStatus();
    final originalProfile = controller.state.workspace.profile!;
    final confirmation = Completer<bool>();
    final recovery = controller.runTunnelSecondaryAction(
      confirmRecovery: () async => false,
      confirmStopRecovery: () => confirmation.future,
    );
    final updated = await bridge.saveProfile(
      sampleConfig.replaceFirst('demo-vmess-1', 'new-recovery-source'),
      sourceName: 'after-recovery.yaml',
      profileId: originalProfile.id,
      expectedProfileContentSha256: originalProfile.contentSha256,
    );
    final savedCatalog = await bridge.listProfiles();
    final savedSummary = savedCatalog.profiles.singleWhere(
      (profile) => profile.id == originalProfile.id,
    );
    expect(savedSummary.contentSha256, isNot(originalProfile.contentSha256));
    await controller.synchronizeProfileMaintenanceCommit(
      _maintenanceCommit(updated),
    );
    expect(controller.state.workspace.profile?.id, originalProfile.id);
    expect(controller.state.workspace.profile?.contentSha256,
        isNot(originalProfile.contentSha256));
    expect(
        controller.state.workspace.profile?.sourceName, 'after-recovery.yaml');
    confirmation.complete(true);
    await recovery;

    expect(bridge.stopCalls, 0);
  });

  test('new Stop command invalidates an older recovery confirmation', () async {
    MockBridge.reset();
    final bridge = _FailedStopRecoveryBridge();
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.syncTunnelStatus();
    final confirmation = Completer<bool>();
    final recovery = controller.runTunnelSecondaryAction(
      confirmRecovery: () async => false,
      confirmStopRecovery: () => confirmation.future,
    );
    await controller.stopTunnel();
    confirmation.complete(true);
    await recovery;

    expect(bridge.stopCalls, 1);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopped);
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

  test('active tunnel allows artifact preview and blocks profile mutations',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    controller.contentController.text = sampleConfig;
    await controller.syncTunnelStatus();
    await controller.importProfile(
      confirmPreview: (preview) async =>
          ProfileImportSaveDecision(preview.profile.sourceName),
    );
    await controller.startTunnel(confirmRecovery: () async => true);
    final running = controller.state.tunnelStatus.lifecycle;
    final catalog = await bridge.listProfiles();
    final active = catalog.activeSummary!;
    expect(running.state, TunnelLifecycleStateView.running);
    expect(controller.canPreviewProfile, isTrue);
    expect(controller.canChangeProfiles, isFalse);

    await controller.previewProfileArtifact();
    final preview = controller.state.compiledPreview;
    expect(preview.hasPreview, isTrue);
    expect(preview.config, isNotEmpty);
    expect(preview.baseProfileContentSha256, active.contentSha256);

    final draft = sampleConfig.replaceAll('demo-vmess-1', 'blocked-draft');
    controller.contentController.text = draft;
    var confirmationCount = 0;

    controller.loadSampleProfile();
    await controller.saveProfileChanges(reviewImpact: (_, __, ___) async {
      confirmationCount++;
      return null;
    });
    await controller.discardProfileChanges();
    await controller.renameProfile(active, requestName: () async {
      confirmationCount++;
      return 'blocked-rename';
    });
    await controller.deleteProfile(active, confirmDelete: () async {
      confirmationCount++;
      return true;
    });
    await controller.importProfile(confirmPreview: (preview) async {
      confirmationCount += 1;
      return ProfileImportSaveDecision(preview.profile.sourceName);
    });
    await controller.pickProfileFile(confirmPreview: (preview) async {
      confirmationCount += 1;
      return ProfileImportSaveDecision(preview.profile.sourceName);
    });

    expect(controller.contentController.text, draft);
    expect(controller.state.workspace.profile?.contentSha256,
        active.contentSha256);
    expect(confirmationCount, 0);
    final afterCatalog = await bridge.listProfiles();
    expect(afterCatalog.activeProfileId, active.id);
    expect(afterCatalog.profiles, catalog.profiles);
    expect(afterCatalog.stateVersion, catalog.stateVersion);
    final afterTunnel = (await bridge.tunnelStatus()).lifecycle;
    expect(afterTunnel.state, TunnelLifecycleStateView.running);
    expect(afterTunnel.sessionCursor, running.sessionCursor);
    expect(MockBridge.lastStopReason, isNull);
  });

  test('artifact preview waits for settled, confirmed tunnel authority',
      () async {
    MockBridge.reset();
    final bridge = _QueuedTunnelStatusBridge();
    final saved =
        await bridge.saveProfile(sampleConfig, sourceName: 'authority.yaml');
    MockBridge.startTunnelSnapshot(saved.profileId);
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    expect(controller.canPreviewProfile, isTrue);

    bridge.statusReads.add(() async => throw StateError('stale tunnel read'));
    await controller.syncTunnelStatus();
    expect(controller.state.tunnelReadWarning, isNotNull);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.running);
    expect(controller.canPreviewProfile, isFalse);
    await controller.previewProfileArtifact();
    expect(controller.state.compiledPreview.hasPreview, isFalse);

    for (final lifecycle in [
      TunnelLifecycleStateView.awaitingAuthorization,
      TunnelLifecycleStateView.starting,
      TunnelLifecycleStateView.stopping,
    ]) {
      bridge.statusReads.add(() async =>
          tunnelStatusFixture(state: lifecycle, profileId: saved.profileId));
      await controller.syncTunnelStatus();
      expect(controller.state.tunnelStatus.lifecycle.state, lifecycle);
      expect(controller.canPreviewProfile, isFalse);
      await controller.previewProfileArtifact();
      expect(controller.state.compiledPreview.hasPreview, isFalse);
    }

    await controller.syncTunnelStatus();
    expect(controller.state.tunnelReadWarning, isNull);
    expect(controller.canPreviewProfile, isTrue);
    await controller.previewProfileArtifact();
    expect(controller.state.compiledPreview.hasPreview, isTrue);
  });

  test(
      'profile switch keeps the running tunnel on cancel and uses the saved built-in toggle',
      () async {
    MockBridge.reset();
    final client = _ConnectedProfileSwitchClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final first =
        await bridge.saveProfile(sampleConfig, sourceName: 'first.yaml');
    await bridge.saveProfile(
        sampleConfig.replaceAll('demo-vmess-1', 'target-vmess'),
        sourceName: 'second.yaml');
    final persistedPolicy =
        await client.saveDisabledBuiltInFixture(first.profileId);
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    await controller.startTunnel(confirmRecovery: () async => true);
    final source = controller.state.tunnelStatus.lifecycle;
    final target = controller.state.profiles
        .singleWhere((value) => value.id == first.profileId);
    expect(source.profileId, isNot(target.id));
    expect(source.state, TunnelLifecycleStateView.running);
    expect(source.hostStateVersion, isNotNull);
    expect(controller.state.tunnelAuthorityReady, isTrue);
    expect(controller.state.operation.busy, isFalse);
    expect(controller.state.profileEditor.hasUnsavedChanges, isFalse);
    var confirmations = 0;
    await controller.switchConnectedProfile(target, confirm: () async {
      ++confirmations;
      return false;
    });
    expect(confirmations, 1,
        reason: controller.state.operation.error?.kind.name);
    expect(controller.state.tunnelStatus.lifecycle.sessionCursor,
        source.sessionCursor);
    expect(controller.state.profile?.id, source.profileId);

    await controller.switchConnectedProfile(target, confirm: () async {
      ++confirmations;
      return true;
    });
    expect(confirmations, 2);
    expect(controller.state.operation.error, isNull,
        reason: '${controller.state.operation.error?.kind.name} '
            'status=${controller.state.tunnelStatus.lifecycle.state} '
            'sourceStillSelected=${controller.state.profile?.id == source.profileId}');
    expect(controller.state.profile?.id, target.id);
    expect(controller.state.smartRouting, isFalse);
    expect(client.lastStartRoutingPolicySha256, persistedPolicy.policySha256);
    expect(client.projectedDifferentDraftPolicy, isTrue);
    expect(controller.state.tunnelStatus.lifecycle.profileId, target.id);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.running);
  });

  for (final interruption in ['paused', 'resumed', 'stop']) {
    test('profile switch interrupted after Stop ($interruption)', () async {
      MockBridge.reset();
      final client = _ConnectedProfileSwitchClient();
      final bridge = testNetPilotBridge(controlV1Client: client);
      final first =
          await bridge.saveProfile(sampleConfig, sourceName: 'first.yaml');
      await bridge.saveProfile(
          sampleConfig.replaceAll('demo-vmess-1', 'target-vmess'),
          sourceName: 'second.yaml');
      final controller = HomeController(bridge: bridge);
      addTearDown(controller.dispose);
      await controller.start();
      await controller.startTunnel(confirmRecovery: () async => true);
      final source = controller.state.profile?.id;
      final target = controller.state.profiles
          .singleWhere((value) => value.id == first.profileId);
      var interrupted = false;
      client.afterStop = () {
        interrupted = true;
        controller.handleLifecycle('paused');
        if (interruption == 'resumed') controller.handleLifecycle('resumed');
      };
      await controller.switchConnectedProfile(target,
          confirm: () async => true);
      expect(interrupted, isTrue);
      if (interruption != 'resumed') {
        expect(controller.state.operation.error, isNull);
        if (interruption == 'stop') await controller.stopTunnel();
        controller.handleLifecycle('resumed');
      }
      await controller.syncTunnelStatus(ensureFreshAfterActive: true);
      expect(controller.state.profile?.id, source);
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.stopped);
      expect(
          controller.state.operation.error?.kind,
          interruption == 'stop'
              ? null
              : UiMessageKind.profileSwitchDisconnected);
    });
  }

  test('profile switch confirmation cannot restart after a user Stop',
      () async {
    MockBridge.reset();
    final bridge =
        testNetPilotBridge(controlV1Client: _ConnectedProfileSwitchClient());
    final first =
        await bridge.saveProfile(sampleConfig, sourceName: 'first.yaml');
    await bridge.saveProfile(
        sampleConfig.replaceAll('demo-vmess-1', 'target-vmess'),
        sourceName: 'second.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    await controller.startTunnel(confirmRecovery: () async => true);
    final source = controller.state.profile?.id;
    final target = controller.state.profiles
        .singleWhere((value) => value.id == first.profileId);
    await controller.switchConnectedProfile(target, confirm: () async {
      await controller.stopTunnel();
      return true;
    });
    await controller.syncTunnelStatus(ensureFreshAfterActive: true);

    expect(controller.state.profile?.id, source);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopped);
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

  test(
      'a concurrent save before catalog refresh keeps submitted bytes as a modified draft',
      () async {
    MockBridge.reset();
    final client = _SupersedingProfileClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final original =
        await bridge.saveProfile(sampleConfig, sourceName: 'race.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    final submitted = sampleConfig.replaceFirst('demo-vmess-1', 'revision-a');
    final newer = sampleConfig.replaceFirst('demo-vmess-1', 'revision-b');
    controller.contentController.text = submitted;
    client.supersedeWith = newer;
    final newerHash = profileEditorContentSha256(newer);
    await controller.saveProfileChanges();
    expect(client.contentReads.last, newerHash);
    expect(controller.state.workspace.profile?.id, original.profileId);
    expect(controller.state.workspace.profile?.contentSha256, newerHash);
    expect(controller.contentController.text, submitted);
    final editor = controller.state.profileEditor;
    expect(editor.status, ProfileEditorStatus.modified);
    expect(editor.baseContentSha256, newerHash);
    expect(editor.contentSha256, profileEditorContentSha256(submitted));
    controller.contentController.text = newer;
    expect(controller.state.profileEditor.status, ProfileEditorStatus.saved);
    controller.contentController.text = submitted;
    expect(controller.state.profileEditor.status, ProfileEditorStatus.modified);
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
    controller.contentController.text = originalContent;
    expect(controller.state.profileEditor.status, ProfileEditorStatus.modified);
    controller.contentController.text = submittedContent;
    expect(controller.state.profileEditor.status, ProfileEditorStatus.saved);
    expect(controller.state.profileEditor.contentSha256,
        same(controller.state.workspace.profile!.contentSha256));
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

    final hydrationPauseArmed = Completer<void>();
    final delete = controller.deleteProfile(
      original,
      confirmDelete: () async {
        // Pause hydration after COMMIT, not the catalog read before review.
        client.blockNextCatalogRead();
        hydrationPauseArmed.complete();
        return true;
      },
    );
    await hydrationPauseArmed.future;
    await client.catalogReadBlocked;
    expect((await bridge.listProfiles()).profiles, isEmpty);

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

    final hydrationPauseArmed = Completer<void>();
    final delete = controller.deleteProfile(
      original,
      confirmDelete: () async {
        // Pause hydration after COMMIT, not the catalog read before review.
        client.blockNextCatalogRead();
        hydrationPauseArmed.complete();
        return true;
      },
    );
    await hydrationPauseArmed.future;
    await client.catalogReadBlocked;
    expect((await bridge.listProfiles()).profiles, isEmpty);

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

  test('editor reuses its snapshot and invalidates preview on a text change',
      () async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final other =
        await bridge.saveProfile(sampleConfig, sourceName: 'same-yaml.yaml');
    final active =
        await bridge.saveProfile(sampleConfig, sourceName: 'invalidate.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();

    final saved = controller.state.profileEditor;
    expect(saved.status, ProfileEditorStatus.saved);
    expect(saved.profileId, active.profileId);
    await controller.refreshRuntimeData(force: true);
    expect(controller.state.profileEditor, same(saved));

    controller.contentController.text =
        sampleConfig.replaceFirst('demo-vmess-1', 'previewed');
    await controller.previewProfileArtifact();
    expect(controller.state.workspace.compiledPreview.hasPreview, isTrue);
    final previewed = controller.state.profileEditor;
    expect(previewed.status, ProfileEditorStatus.modified);

    var notifications = 0;
    controller.addListener(() => notifications++);
    final editor = controller.contentController;
    editor.selection = const TextSelection.collapsed(offset: 1);
    editor.value =
        editor.value.copyWith(composing: const TextRange(start: 0, end: 1));
    expect(notifications, 0);
    expect(controller.state.profileEditor, same(previewed));
    expect(controller.state.workspace.compiledPreview.hasPreview, isTrue);

    editor.text = editor.text.replaceFirst('previewed', 'changed');
    expect(notifications, 1);
    expect(controller.state.workspace.compiledPreview.hasPreview, isFalse);
    expect(controller.state.profileEditor.contentSha256,
        isNot(previewed.contentSha256));

    editor.text = sampleConfig;
    final restored = controller.state.profileEditor;
    expect(restored.status, ProfileEditorStatus.saved);
    expect(restored.contentSha256,
        same(controller.state.workspace.profile!.contentSha256));
    expect(restored.contentSha256, saved.contentSha256);
    expect(restored.profileId, active.profileId);

    await controller.selectProfile(controller.state.workspace.profiles
        .singleWhere((profile) => profile.id == other.profileId));
    final switched = controller.state.profileEditor;
    expect(switched, isNot(same(restored)));
    expect(switched.status, ProfileEditorStatus.saved);
    expect(switched.contentSha256, saved.contentSha256);
    expect(switched.profileId, other.profileId);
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

  testWidgets(
      'catalog bootstrap retry keeps a real failure visible and removes it after recovery',
      (tester) async {
    MockBridge.reset();
    final client = _BootstrapUnavailableCatalogClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'bootstrap-recovery.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await controller.start();
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.zh,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        home: HomeScreen(controllerFactory: () => controller),
      ),
    ));
    await tester.pumpAndSettle();

    const unavailable = '本机服务暂时未就绪';
    expect(
        controller.state.profileHydration.phase, ProfileHydrationPhase.catalog);
    expect(find.text('暂时无法读取已保存配置'), findsOneWidget);
    expect(find.text('选择 YAML 文件'), findsNothing);
    await tester.tap(find.text('重试恢复'));
    await tester.pumpAndSettle();
    expect(controller.state.profileHydration.status,
        ProfileHydrationStatus.failed);
    expect(find.textContaining(unavailable), findsOneWidget);
    expect(find.text('重试恢复'), findsOneWidget);

    client.catalogUnavailable = false;
    await tester.tap(find.text('重试恢复'));
    await tester.pumpAndSettle();
    expect(controller.state.workspace.profile?.id, saved.profileId);
    expect(
        controller.state.profileHydration.status, ProfileHydrationStatus.ready);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.saved);
    expect(find.textContaining(unavailable), findsNothing);
    expect(controller.state.operation.error, isNull);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox());
  });

  test('catalog bootstrap recovery preserves a concurrent newer error',
      () async {
    MockBridge.reset();
    final client = _BootstrapUnavailableCatalogClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'bootstrap-newer-error.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    expect(controller.state.profileHydration.status,
        ProfileHydrationStatus.failed);
    await controller.retryProfileHydration();
    expect(controller.state.operation.error?.detail,
        'control.v1 platform bootstrap failed');

    client.catalogUnavailable = false;
    client.blockProfileRestore();
    final retry = controller.retryProfileHydration();
    await client.profileRestoreBlocked;
    UiMessage? newerError;
    try {
      await controller.runOperation(() async {
        throw StateError('newer independent action failed');
      });
      newerError = controller.state.operation.error;
      expect(newerError?.detail, contains('newer independent action failed'));
    } finally {
      client.releaseProfileRestore();
    }
    await retry;

    expect(controller.state.workspace.profile?.id, saved.profileId);
    expect(
        controller.state.profileHydration.status, ProfileHydrationStatus.ready);
    expect(controller.state.operation.error, same(newerError));
  });

  testWidgets(
      'catalog bootstrap recovery clears its error across a read-warning state copy',
      (tester) async {
    MockBridge.reset();
    final client = _BootstrapUnavailableCatalogClient()
      ..catalogUnavailable = false;
    final bridge = _QueuedTunnelStatusBridge(controlV1Client: client);
    final saved = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'bootstrap-read-warning.yaml',
    );
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    await controller.updateRuntimePolicy(controller
        .state.runtimeConfig!.runtimePolicy
        .copyWith(strategy: 'latency_first'));
    expect(controller.isTunnelStatusPolling, isTrue);

    client.catalogUnavailable = true;
    await controller.restoreAppState();
    final failedOperation = controller.state.operation;
    final recoveryError = failedOperation.error;
    expect(recoveryError?.detail, 'control.v1 platform bootstrap failed');
    client.catalogUnavailable = false;
    client.blockProfileRestore();
    final retry = controller.retryProfileHydration();
    await client.profileRestoreBlocked;
    TunnelStatusReadWarning? warning;
    try {
      bridge.statusReads
          .add(() => Future.error(StateError('transient Host read failure')));
      await tester.pump(const Duration(seconds: 1));
      expect(controller.state.operation, isNot(same(failedOperation)));
      expect(controller.state.operation.error, same(recoveryError));
      warning = controller.state.operation.tunnelReadWarning;
      expect(warning, isNotNull);
    } finally {
      client.releaseProfileRestore();
    }
    await retry;

    expect(controller.state.workspace.profile?.id, saved.profileId);
    expect(
        controller.state.profileHydration.status, ProfileHydrationStatus.ready);
    expect(controller.state.operation.error, isNull);
    expect(controller.state.operation.tunnelReadWarning, same(warning));
    controller.dispose();
    await tester.pump();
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

  test(
      'restored opt-out suppresses automatic checks but leaves manual tests and the VPN alone',
      () async {
    final client = _DelayedProfileRestoreClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved =
        await bridge.saveProfile(sampleConfig, sourceName: 'opt-out.yaml');
    await bridge.setStartupSelfTestEnabled(false);
    await bridge.startTunnel(profileId: saved.profileId, smartRouting: true);
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    await controller.syncTunnelStatus();
    expect(controller.startupChecksEnabled, isFalse);
    expect(client.probeCalls, 0);
    await controller.probeQuickPaths();
    expect(client.probes, [(controller.probeUrlController.text, true)]);
    await controller.updateStartupChecks(true);
    await controller.syncTunnelStatus();
    expect(controller.startupChecksEnabled, isTrue);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.running);
    expect(client.probeCalls, 1);
    expect((await bridge.loadUiPreferences()).startupSelfTestDisabled, isFalse);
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

    final defaultUrl = controller.probeUrlController.text;
    const draft = 'https://draft.example/not-submitted';
    controller.probeUrlController.text = draft;
    client.releaseProfileRestore();
    await start;
    await Future<void>.delayed(Duration.zero);

    expect(controller.state.workspace.profile?.id, profileId.profileId);
    expect(client.probeCalls, 1);
    expect(client.probes, [(defaultUrl, false)]);
    await controller.probeQuickPaths();
    expect(client.probes.last, (defaultUrl, true));
    expect(controller.probeUrlController.text, draft);
  });

  test('diagnostic probes cancel stale drafts and do not change quick probes',
      () async {
    final client = _DelayedProfileRestoreClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    final saved =
        await bridge.saveProfile(sampleConfig, sourceName: 'probe.yaml');
    await bridge.startTunnel(profileId: saved.profileId, smartRouting: true);
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    await Future<void>.delayed(Duration.zero);
    final defaultUrl = controller.probeUrlController.text;

    const submitted = 'https://submitted.example/test';
    controller.probeUrlController.text = submitted;
    final before = client.probeCalls;
    final stale = controller.probePaths();
    controller.probeUrlController.text = 'https://later.example';
    await stale;
    expect(client.probeCalls, before);

    controller.probeUrlController.text = submitted;
    await controller.probePaths();
    expect(client.probes.last, (submitted, true));
    await controller.probeQuickPaths();
    expect(client.probes.last, (defaultUrl, true));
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
    expect(controller.state.tunnelStartInProgress, isTrue);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopped);
    controller.loadSampleProfile();
    expect(controller.state.workspace.editorBinding, isNull);

    client.releaseNotificationPermission();
    await start;

    expect(client.startTunnelCalls, 0);
    expect(controller.state.notificationPermission, isNull);
    expect(controller.state.operation.busy, isFalse);
    expect(controller.state.tunnelStartInProgress, isFalse);
  });

  test(
      'Start preparation retains its owner across duplicate taps and other work',
      () async {
    MockBridge.reset();
    final client = _ControlledTunnelAuthorityClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(sampleConfig, sourceName: 'prepare-once.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    addTearDown(client.releaseNotificationPermission);
    await controller.restoreAppState();
    await controller.syncTunnelStatus();
    client.blockNextNotificationPermission();

    final start = controller.startTunnel(confirmRecovery: () async => true);
    await client.notificationPermissionRequested;
    final unrelated = Completer<void>();
    addTearDown(() {
      if (!unrelated.isCompleted) unrelated.complete();
    });
    final otherWork = controller.runOperation(() => unrelated.future,
        busyPhase: 'unrelated_work');
    expect(controller.state.tunnelStartInProgress, isTrue);
    expect(controller.state.operation.busyPhase, 'unrelated_work');
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopped);
    expect(controller.state.tunnelStatus.lifecycle.session,
        isA<AbsentTunnelSessionIdentityView>());

    var duplicateCompleted = false;
    final duplicate =
        controller.startTunnel(confirmRecovery: () async => true).then((_) {
      duplicateCompleted = true;
    });
    await pumpEventQueue();
    expect(duplicateCompleted, isTrue);
    expect(client.startTunnelCalls, 0);
    expect(controller.state.tunnelStartInProgress, isTrue);

    var completedStartNotification = false;
    controller.addListener(() {
      if (!controller.state.tunnelStartInProgress &&
          controller.state.operation.busy) {
        completedStartNotification = true;
      }
    });
    client.releaseNotificationPermission();
    await Future.wait([start, duplicate]);
    expect(client.startTunnelCalls, 1);
    expect(controller.state.tunnelStartInProgress, isFalse);
    expect(controller.state.operation.busy, isTrue);
    expect(completedStartNotification, isTrue);
    unrelated.complete();
    await otherWork;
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

TunnelStatusView _knownStoppedRuntimeStatus() => TunnelStatusView(
      lifecycle: TunnelLifecycleView(
        state: TunnelLifecycleStateView.stopped,
        session: const TunnelSessionIdentityView.absent(),
        hostStateVersion:
            MockBridge.tunnelStatusSnapshot.lifecycle.hostStateVersion,
        artifactApply: const TunnelArtifactApplyView.notRequired(),
      ),
      runtime: const TunnelRuntimeView(
        transition: TunnelTransitionView(phase: TunnelTransitionPhaseView.idle),
        hostRuntimeActive: false,
        ingressActive: false,
        controlEndpointActive: false,
        nativeOwnerConfirmed: false,
      ),
    );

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

final class _FailedStopRecoveryBridge extends NetPilotBridge {
  _FailedStopRecoveryBridge()
      : super(
          controlV1Client: testMockControlV1Client(),
          inlineProfileSourceName: 'test-inline',
        );

  TunnelStatusView status = _failedTunnelWithRetainedOwner(
    profileId: 'retained-profile',
    hostStateVersion: MockBridge.hostStateVersion,
  );
  int stopCalls = 0;
  TunnelSessionCursorView? expectedStopCursor;
  Completer<TunnelStatusView>? stopReply;

  @override
  Future<TunnelStatusView> tunnelStatus() async => status;

  @override
  Future<TunnelStatusView> stopTunnel({
    TunnelStopReasonView reason = TunnelStopReasonView.user,
    TunnelSessionCursorView? expectedSessionCursor,
  }) async {
    stopCalls += 1;
    expectedStopCursor = expectedSessionCursor;
    final pending = stopReply;
    status =
        pending == null ? _knownStoppedRuntimeStatus() : await pending.future;
    return status;
  }
}

final class _GroupProbeBridge extends NetPilotBridge {
  _GroupProbeBridge(NetPilotControlV1ClientPort client)
      : super(controlV1Client: client, inlineProfileSourceName: 'test');
  @override
  NetPilotAndroidInspections get androidInspections =>
      const NetPilotAndroidInspections();
}

final class _QueuedTunnelStatusBridge extends NetPilotBridge {
  _QueuedTunnelStatusBridge({NetPilotControlV1ClientPort? controlV1Client})
      : super(
          controlV1Client: controlV1Client ?? testMockControlV1Client(),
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

final class _TargetMemoryBridge extends _QueuedTunnelStatusBridge {
  @override
  final CacheIntentStore targetOperationIntentClient = CacheIntentStore();
  @override
  final CacheFixtureClient enhancementTargetCache = CacheFixtureClient();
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

RuntimeMutationCommit _maintenanceCommit(ProfileMutationCommit saved) =>
    RuntimeMutationCommit(
      profileId: saved.profileId,
      handle: saved.handle,
      stateVersion: saved.stateVersion,
    );

final class _MaintenanceHydrationFailureClient
    extends MockNetPilotControlV1Client {
  _MaintenanceHydrationFailureClient()
      : super(hostBinding: testControlV1HostBinding());

  bool failNextDetail = false;
  int detailReads = 0;

  @override
  Future<ProfileDetailView> getProfileDetail(
    String profileId, {
    required String expectedContentSha256,
    CoreStateVersionView? minimumStateVersion,
  }) {
    detailReads++;
    if (failNextDetail) {
      failNextDetail = false;
      throw StateError('fixture maintenance detail read unavailable');
    }
    return super.getProfileDetail(
      profileId,
      expectedContentSha256: expectedContentSha256,
      minimumStateVersion: minimumStateVersion,
    );
  }
}

final class _GuideCheckpointBarrierBridge extends NetPilotBridge {
  _GuideCheckpointBarrierBridge(NetPilotControlV1ClientPort client)
      : super(controlV1Client: client, inlineProfileSourceName: 'guide.yaml');

  final setEntered = Completer<void>();
  final allowSet = Completer<void>();
  final clearEntered = Completer<void>();
  final allowClear = Completer<void>();

  @override
  Future<void> setProfileIntroduction(String sha256,
      {String? expectedCurrent}) async {
    if (sha256.isEmpty) {
      clearEntered.complete();
      await allowClear.future;
    } else {
      setEntered.complete();
      await allowSet.future;
    }
    await super
        .setProfileIntroduction(sha256, expectedCurrent: expectedCurrent);
  }

  void release() {
    if (!allowSet.isCompleted) allowSet.complete();
    if (!allowClear.isCompleted) allowClear.complete();
  }
}

final class _GraphRoutingRecordClient extends MockNetPilotControlV1Client {
  _GraphRoutingRecordClient() : super(hostBinding: testControlV1HostBinding());

  final records = TargetEvidenceFixtureClient();

  @override
  TargetEvidenceClientPort get targetEvidenceClient => records;
}

final class _GraphNavigationTestController extends HomeController {
  _GraphNavigationTestController(NetPilotBridge bridge) : super(bridge: bridge);

  HomeViewState? _presented;

  @override
  HomeViewState get state => _presented ?? super.state;

  @override
  Future<RuntimeConfigView> readHomeTraffic(String profileId) async =>
      state.runtimeConfig!;

  void showState(HomeViewState value) {
    _presented = value;
    notifyListeners();
  }
}

class _AuthoritativeRoutingPolicyClient extends MockNetPilotControlV1Client {
  _AuthoritativeRoutingPolicyClient()
      : super(hostBinding: testControlV1HostBinding());

  final Map<String, String> _profileHashes = {};
  final Map<String, RoutingPolicyBundleView> _routingPolicies = {};
  final List<String> selectedProfileIds = [];
  int _policyHashSequence = 16;
  String? lastStartRoutingPolicySha256;

  @override
  Future<HostTunnelCommandCommit> startTunnel(
    String profileId, {
    bool? smartRouting,
    String? expectedRoutingPolicySha256,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) {
    lastStartRoutingPolicySha256 = expectedRoutingPolicySha256;
    return super.startTunnel(
      profileId,
      smartRouting: smartRouting,
      expectedRoutingPolicySha256: expectedRoutingPolicySha256,
      expectedTunnel: expectedTunnel,
      expectedHostStateVersion: expectedHostStateVersion,
      resumeHandle: resumeHandle,
    );
  }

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
    String? expectedRoutingPolicySha256,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) {
    startTunnelCalls += 1;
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

// Source-order unit fixture only. This independent evidence state is advanced
// by the test's background actor; no Host read, callback or status getter writes it.
final class _IndependentGrantSourceCoreState {
  _IndependentGrantSourceCoreState(this.version);

  CoreStateVersionView version;
  int commitCount = 0;

  void commitEvidenceOnly() {
    version = CoreStateVersionView(
        lineage: version.lineage, generation: version.generation + 1);
    commitCount++;
  }
}

final class _BlockedGrantSourceHostClient extends MockNetPilotControlV1Client {
  _BlockedGrantSourceHostClient()
      : super(hostBinding: testControlV1HostBinding());

  final hostReadStarted = Completer<void>();
  final _hostReadRelease = Completer<void>();
  final List<(int, int, int)> runtimeConfigLimits = [];
  final List<CoreStateVersionView> capturedCoreVersions = [];
  _IndependentGrantSourceCoreState? _core;
  bool _blockNextHostRead = false;

  void blockNextHostRead(_IndependentGrantSourceCoreState core) {
    _core = core;
    _blockNextHostRead = true;
  }

  void releaseHostRead() => _hostReadRelease.complete();

  @override
  Future<HostSnapshotView> getHostSnapshot() async {
    if (_blockNextHostRead) {
      _blockNextHostRead = false;
      hostReadStarted.complete();
      await _hostReadRelease.future;
    }
    return super.getHostSnapshot();
  }

  @override
  Future<RuntimeConfigView> getRuntimeConfig(
    String profileId, {
    required int observationLimit,
    required int metricSampleLimit,
    required int changeHistoryLimit,
  }) async {
    final config = await super.getRuntimeConfig(
      profileId,
      observationLimit: observationLimit,
      metricSampleLimit: metricSampleLimit,
      changeHistoryLimit: changeHistoryLimit,
    );
    final core = _core;
    if (core == null) return config;
    runtimeConfigLimits
        .add((observationLimit, metricSampleLimit, changeHistoryLimit));
    final captured = core.version;
    capturedCoreVersions.add(captured);
    return config.copyWith(stateVersion: captured);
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

final class _SupersedingProfileClient extends MockNetPilotControlV1Client {
  _SupersedingProfileClient() : super(hostBinding: testControlV1HostBinding());
  String? supersedeWith;
  final contentReads = <String>[];

  @override
  Future<ProfileMutationCommit> saveProfile(String content,
      {required String sourceName,
      String? profileId,
      String? expectedProfileContentSha256,
      NetPilotMutationHandle? resumeHandle}) async {
    final commit = await super.saveProfile(content,
        sourceName: sourceName,
        profileId: profileId,
        expectedProfileContentSha256: expectedProfileContentSha256,
        resumeHandle: resumeHandle);
    final newer = supersedeWith;
    if (newer != null) {
      supersedeWith = null;
      await super.saveProfile(newer,
          sourceName: sourceName,
          profileId: commit.profileId,
          expectedProfileContentSha256: profileEditorContentSha256(content));
    }
    return commit;
  }

  @override
  Future<ProfileContentView> getProfileContent(String profileId,
      {required String expectedContentSha256}) {
    contentReads.add(expectedContentSha256);
    return super.getProfileContent(profileId,
        expectedContentSha256: expectedContentSha256);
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
    TunnelSessionCursorView? expectedSessionCursor,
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
    String? expectedRoutingPolicySha256,
  }) async {
    startTunnelCalls += 1;
    return MockBridge.tunnelStatusSnapshot;
  }
}

class _DelayedProfileRestoreClient extends MockNetPilotControlV1Client {
  _DelayedProfileRestoreClient()
      : super(hostBinding: testControlV1HostBinding());

  Completer<void>? _profileRestoreGate;
  Completer<void>? _profileRestoreStarted;
  final probes = <(String, bool)>[];
  int get probeCalls => probes.length;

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
    probes.add((url, recordSamples));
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

final class _BootstrapUnavailableCatalogClient
    extends _DelayedProfileRestoreClient {
  bool catalogUnavailable = true;

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) {
    if (catalogUnavailable) {
      throw const NetPilotControlV1Exception(
        'control.v1 platform bootstrap failed',
        code: common.ErrorCode.ERROR_CODE_UNAVAILABLE,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    }
    return super.listProfiles(minimumStateVersion: minimumStateVersion);
  }
}

final class _ConnectedProfileSwitchClient
    extends _AuthoritativeRoutingPolicyClient {
  void Function()? afterStop;

  @override
  Future<HostTunnelCommandCommit> stopTunnel({
    required TunnelSessionCursorView expectedTunnel,
    required TunnelStopReasonView reason,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final result = await super.stopTunnel(
        expectedTunnel: expectedTunnel,
        reason: reason,
        expectedHostStateVersion: expectedHostStateVersion,
        resumeHandle: resumeHandle);
    afterStop?.call();
    return result;
  }

  String? _disabledBuiltInProfileId;
  bool projectedDifferentDraftPolicy = false;

  Future<RoutingPolicyBundleView> saveDisabledBuiltInFixture(String id) async {
    final current = await getRuntimeConfig(id,
        observationLimit: 1, metricSampleLimit: 1, changeHistoryLimit: 1);
    final routing = current.routingPolicy!;
    final saved = _bundle(
      profileId: id,
      profileHash: routing.resolvedProfileContentSha256,
      policy: current.runtimePolicy,
      mode: RoutingPolicyModeView.builtIn,
      builtIn: const BuiltInPolicyRefView(id: 'smart-balanced-v1', version: 2),
      dynamicRulesEnabled: false,
    );
    _routingPolicies[id] = saved;
    _disabledBuiltInProfileId = id;
    return saved;
  }

  @override
  Future<ProfileArtifactPreviewView> previewProfileArtifact(
    String content, {
    required String sourceName,
    required CoreStateVersionView minimumStateVersion,
    required bool smartRouting,
    String? expectedPolicySha256,
    String? baseProfileId,
    String? expectedBaseProfileContentSha256,
  }) async {
    final preview = await super.previewProfileArtifact(
      content,
      sourceName: sourceName,
      minimumStateVersion: minimumStateVersion,
      smartRouting: smartRouting,
      expectedPolicySha256: expectedPolicySha256,
      baseProfileId: baseProfileId,
      expectedBaseProfileContentSha256: expectedBaseProfileContentSha256,
    );
    final impact = preview.routingPolicyImpact;
    if (baseProfileId == null ||
        baseProfileId != _disabledBuiltInProfileId ||
        impact == null) {
      return preview;
    }
    projectedDifferentDraftPolicy = true;
    return ProfileArtifactPreviewView(
      contentDescriptor: preview.contentDescriptor,
      baseProfileId: preview.baseProfileId,
      sourceStateVersion: preview.sourceStateVersion,
      validUntilUnixSeconds: preview.validUntilUnixSeconds,
      result: preview.result,
      routingPolicyImpact: RoutingPolicyImpactView(
        oldProfileContentSha256: impact.oldProfileContentSha256,
        newProfileContentSha256: impact.newProfileContentSha256,
        oldPolicySha256: impact.oldPolicySha256,
        newPolicySha256: 'sha256:${'f' * 64}',
        compatibility: impact.compatibility,
        issues: impact.issues,
        requiresUserDecision: false,
      ),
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
    final admitted = await super.startTunnel(
      profileId,
      smartRouting: smartRouting,
      expectedRoutingPolicySha256: expectedRoutingPolicySha256,
      expectedTunnel: expectedTunnel,
      expectedHostStateVersion: expectedHostStateVersion,
      resumeHandle: resumeHandle,
    );
    final settled = await queryHostCommand(admitted.command.handle);
    return HostTunnelCommandCommit(
      command: settled,
      tunnel: (await getHostSnapshot()).tunnel,
    );
  }
}

final class _DeferredPermissionRoutingPolicyClient
    extends _AuthoritativeRoutingPolicyClient {
  bool blockPermission = false;
  final permissionEntered = Completer<void>();
  final _permissionRelease = Completer<void>();

  void releasePermission() {
    if (!_permissionRelease.isCompleted) _permissionRelease.complete();
  }

  @override
  Future<NotificationPermissionView> ensureNotificationPermission() async {
    if (blockPermission) {
      if (!permissionEntered.isCompleted) permissionEntered.complete();
      await _permissionRelease.future;
    }
    return super.ensureNotificationPermission();
  }
}
