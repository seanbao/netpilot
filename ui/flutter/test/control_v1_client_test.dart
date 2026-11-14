import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_activity_request_adapter.dart'
    show controlV1ActivityRequestMaxTtlMs;
import 'package:netpilot/bridge/control_v1_adapters.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/control_v1_path_probe_adapter.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as control;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/models.dart';

import 'support/control_v1_test_support.dart';

void main() {
  test('profile summaries decode up to 8192 rules with separate item limits',
      () {
    for (final count in [5000, 8192]) {
      final summary = _summary()..ruleCount = count;
      expect(
          controlV1ProfileSummaryView(
                  reads.ProfileSummary.fromBuffer(summary.writeToBuffer()))
              .ruleCount,
          count);
    }
    for (final summary in [
      _summary()..ruleCount = 8193,
      _summary()..nodeCount = 4097,
      _summary()..proxyGroupCount = 4097,
      _summary()..warningCount = 4097,
    ]) {
      expect(() => controlV1ProfileSummaryView(summary), throwsFormatException);
    }
  });

  test('OP219 roundtrip retains fixed temporary and persistent catalog counts',
      () async {
    for (final counts in [
      (0, 0, 0),
      (0, 0, 1),
      (1, 0, 0),
      (0, 1, 0),
      (1, 1, 1),
      (16, 64, 1024),
    ]) {
      final (temporary, persistent, fixed) = counts;
      final host = _FakeControlV1Host(
        hostSnapshotResponse: () => _catalogCountSnapshot(
          temporary: temporary,
          persistent: persistent,
          fixed: fixed,
        ),
      );
      var sequence = 0;
      final client = testControlV1Client(
        exchange: host.exchange,
        nowMs: () => _now,
        requestId: () => 'six-counts-${++sequence}',
      );
      final snapshot = await client.getHostSnapshot();
      final plan = snapshot.runtime.monitor!.adaptiveRoutePlan!;
      expect(plan.defaultEntryAbsent, isTrue);
      expect(plan.primary, isNull);
      expect(plan.planCount, 4 + temporary + persistent + fixed);
      expect(plan.templateCount, 2);
      expect(plan.targetPlanCount, 1);
      expect(plan.overlayPlanCount, 1);
      expect(plan.temporaryPlanCount, temporary);
      expect(plan.persistentPlanCount, persistent);
      expect(plan.fixedOperationCount, fixed);
      expect(host.requests, hasLength(2));
    }
  });

  test('catalog counts reject omitted totals and each independent limit', () {
    final mutations = <void Function(reads.AdaptiveRoutePlanStatus)>[
      (plan) => plan.planCount -= 1,
      (plan) => plan.clearFixedOperationCount(),
      (plan) => plan.clearTemporaryPlanCount(),
      (plan) => plan.clearPersistentPlanCount(),
      (plan) {
        plan.temporaryPlanCount = 17;
        plan.planCount += 16;
      },
      (plan) {
        plan.persistentPlanCount = 65;
        plan.planCount += 64;
      },
      (plan) {
        plan.fixedOperationCount = 1025;
        plan.planCount += 1024;
      },
    ];
    for (final mutate in mutations) {
      final snapshot =
          _catalogCountSnapshot(temporary: 1, persistent: 1, fixed: 1);
      mutate(snapshot.runtime.monitor.adaptiveRoutePlan);
      expect(
        () => controlV1TunnelStatusView(reads.TunnelStatusResponse(
          lifecycle: snapshot.durable.tunnelLifecycle,
          runtime: snapshot.runtime,
        )),
        throwsFormatException,
      );
    }
    for (final counts in [(1, 0, 0), (0, 1, 0), (0, 0, 1)]) {
      final response = _tunnelStatus();
      response.runtime.monitor.adaptiveRoutePlan
        ..temporaryPlanCount = counts.$1
        ..persistentPlanCount = counts.$2
        ..fixedOperationCount = counts.$3;
      expect(() => controlV1TunnelStatusView(response), throwsFormatException);
    }
  });

  test(
      'catalog-only status preserves absence of a global route and exact counts',
      () {
    final response = _tunnelStatus();
    final old = response.runtime.monitor.adaptiveRoutePlan;
    response.runtime.monitor.adaptiveRoutePlan = reads.AdaptiveRoutePlanStatus(
        installed: true,
        defaultEntryAbsent: true,
        profileId: old.profileId,
        profileContentSha256: old.profileContentSha256,
        canonicalPolicySha256: old.canonicalPolicySha256,
        networkContextId: old.networkContextId,
        generation: old.generation,
        validUntilUnixMs: old.validUntilUnixMs,
        planCount: 4,
        droppedPlanCount: 0,
        catalogIdentitySha256: 'sha256:${'c' * 64}',
        templateCount: 2,
        targetPlanCount: 1,
        overlayPlanCount: 1,
        enforcementMode: reads.AdaptiveRoutingEnforcementMode
            .ADAPTIVE_ROUTING_ENFORCEMENT_MODE_ENFORCE);
    final plan =
        controlV1TunnelStatusView(response).runtime.monitor!.adaptiveRoutePlan!;
    expect(plan.defaultEntryAbsent, isTrue);
    expect(plan.primary, isNull);
    expect(plan.reason, isNull);
    expect(plan.planCount, 4);
    expect(plan.templateCount, 2);
    expect(plan.targetPlanCount, 1);
    expect(plan.overlayPlanCount, 1);
    response.runtime.monitor.adaptiveRoutePlan.planCount = 5;
    expect(() => controlV1TunnelStatusView(response), throwsFormatException);
    response.runtime.monitor.adaptiveRoutePlan.planCount = 4;
    response.runtime.monitor.adaptiveRoutePlan.primary =
        reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT);
    expect(() => controlV1TunnelStatusView(response), throwsFormatException);
  });
  test('path probe uses typed OP202 payload and its bounded timeout budget',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'dart-${++sequence}',
    );

    final result = await client.probePaths(
      'profile-1',
      url: 'https://example.com/generate_204',
      timeoutMs: 5000,
      expected: 'auto',
      maxPaths: 4,
    );

    expect(result.expected, '204');
    expect(result.maxPaths, 4);
    final request = host.requests.last;
    expect(request.execute.whichOperation(),
        control.ExecuteRequest_Operation.probePaths);
    expect(request.execute.probePaths.profileId, 'profile-1');
    expect(request.execute.probePaths.maxPaths, 4);
    expect(request.deadlineUnixMs, Int64(_now + 25000));
  });

  test('negotiates once then maps lifecycle and diagnostics as separate reads',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'dart-${++sequence}',
    );

    final preferences = await client.loadUiPreferences();
    final permission = await client.getNotificationPermissionStatus();
    final tunnel = await client.getTunnelStatus();
    final diagnostics = await client.getHostDiagnostics();

    expect(preferences.language, 'zh-CN');
    expect(preferences.smartRouting, isFalse);
    expect(preferences.generation, 7);
    expect(permission.granted, isFalse);
    expect(permission.required, isTrue);
    expect(permission.requested, isFalse);
    expect(tunnel.lifecycle.state, TunnelLifecycleStateView.running);
    expect(
      tunnel.runtime.monitor?.connectionState,
      RuntimeMonitorConnectionStateView.connected,
    );
    expect(tunnel.lifecycle.hostStateVersion, _hostVersion(17));
    expect(tunnel.lifecycle.sessionCursor?.generation, 9);
    expect(tunnel.lifecycle.sessionCursor?.revision, 2);
    expect(diagnostics.app?.versionName, '0.1.0');
    expect(
      diagnostics.android?.batteryOptimization,
      AndroidBatteryOptimizationStateView.exempt,
    );
    expect(diagnostics.android?.recentApplicationExits, hasLength(1));
    expect(
      diagnostics.android?.recentApplicationExits.single.reason,
      'low_memory',
    );
    expect(
      diagnostics.android?.recentApplicationExits.single.reasonCode,
      3,
    );
    expect(diagnostics.android?.recentApplicationExits.single.pssKb, 2048);
    expect(diagnostics.android?.recentApplicationExits.single.rssKb, 4096);
    expect(host.requests, hasLength(5));
    expect(
      host.requests.first.whichRequest(),
      control.RequestEnvelope_Request.negotiate,
    );
    expect(
      host.requests.skip(1).map((request) => request.requestId).toSet(),
      hasLength(4),
    );
    for (final request in host.requests) {
      expect(request.protocolVersion, netPilotProtocolVersion);
      expect(request.schemaFingerprint, netPilotSchemaFingerprint);
      expect(request.hasDeadlineUnixMs(), isTrue);
      expect(request.deadlineUnixMs.toInt(), _now + 5000);
    }
  });

  test('OP219 returns one atomic Host authority and runtime snapshot',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'host-snapshot-${++sequence}',
    );

    final snapshot = await client.getHostSnapshot();

    expect(snapshot.durable.hostStateVersion, _hostVersion(17));
    expect(snapshot.durable.preferences.language, 'zh-CN');
    expect(snapshot.durable.preferences.generation, 7);
    expect(snapshot.durable.tunnelLifecycle.hostStateVersion,
        snapshot.durable.hostStateVersion);
    expect(
      snapshot.durable.nonterminalPublicCommands.map((value) => value.state),
      [
        common.MutationState.MUTATION_STATE_RESERVED,
        common.MutationState.MUTATION_STATE_RUNNING,
        common.MutationState.MUTATION_STATE_UNKNOWN,
      ],
    );
    expect(
      snapshot.durable.nonterminalPublicCommands
          .every((value) => value.hostStateVersion == _hostVersion(17)),
      isTrue,
    );
    expect(snapshot.durable.dedupeFloorUnixMs, _now - 2000);
    expect(snapshot.durable.capturedUnixMs, _now);
    expect(snapshot.runtime.observedAt, _now);
    expect(snapshot.tunnel.lifecycle.state, TunnelLifecycleStateView.running);
    expect(host.requests, hasLength(2));
    expect(
      host.requests.last.execute.whichOperation(),
      control.ExecuteRequest_Operation.getHostSnapshot,
    );
  });

  test('OP217 may be absent while OP219 remains the startup authority',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
      final request = control.RequestEnvelope.fromBuffer(bytes);
      final responseBytes = await host.exchange(bytes, timeout);
      if (request.whichRequest() != control.RequestEnvelope_Request.negotiate) {
        return responseBytes;
      }
      final response = control.ResponseEnvelope.fromBuffer(responseBytes);
      response.negotiate.operations.removeWhere(
        (capability) =>
            capability.operation ==
            common.Operation.OPERATION_LIST_HOST_COMMANDS,
      );
      return Uint8List.fromList(response.writeToBuffer());
    }

    final client = testControlV1Client(
      exchange: exchange,
      nowMs: () => _now,
      requestId: () => 'host-snapshot-without-op217-${++sequence}',
    );

    final snapshot = await client.getHostSnapshot();

    expect(snapshot.durable.hostStateVersion, _hostVersion(17));
    expect(
      host.requests.map((request) => request.whichRequest()),
      [
        control.RequestEnvelope_Request.negotiate,
        control.RequestEnvelope_Request.execute,
      ],
    );
  });

  test('OP219 strictly rejects split, terminal, replayed, and unbounded data',
      () async {
    final mutations = <void Function(reads.HostSnapshotResponse)>[
      (response) => response.clearDurable(),
      (response) => response.clearRuntime(),
      (response) => response.durable.clearHostStateVersion(),
      (response) => response.durable.clearPreferences(),
      (response) => response.durable.clearTunnelLifecycle(),
      (response) => response.runtime.clearTransition(),
      (response) => response.durable.hostStateVersion.generation = Int64(18),
      (response) => response.durable.nonterminalPublicCommands.first
          .hostStateVersion.generation = Int64(18),
      (response) => response.durable.nonterminalPublicCommands.first.ref
          .operation = common.Operation.OPERATION_SAVE_PROFILE,
      (response) {
        final command = response.durable.nonterminalPublicCommands.first;
        command
          ..state = common.MutationState.MUTATION_STATE_COMMITTED
          ..phase = reads.HostCommandPhase.HOST_COMMAND_PHASE_SETTLED
          ..terminalUnixMs = command.updatedUnixMs;
      },
      (response) =>
          response.durable.nonterminalPublicCommands[1].replayed = true,
      (response) {
        response.durable.nonterminalPublicCommands[1] =
            response.durable.nonterminalPublicCommands.first.clone();
      },
      (response) {
        final commands = response.durable.nonterminalPublicCommands;
        final first = commands.first;
        commands[0] = commands[1];
        commands[1] = first;
      },
      (response) {
        final commands = response.durable.nonterminalPublicCommands..clear();
        for (var nonce = 1; nonce <= 257; nonce += 1) {
          commands.add(
            _hostSnapshotCommand(
              operation: common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
              state: common.MutationState.MUTATION_STATE_RUNNING,
              phase: reads.HostCommandPhase.HOST_COMMAND_PHASE_DISPATCHED,
              nonce: nonce,
              createdUnixMs: _now - 1000,
            ),
          );
        }
      },
      (response) => response.durable.dedupeFloorUnixMs = Int64.ZERO,
      (response) => response.durable.capturedUnixMs = Int64.ZERO,
    ];

    for (var index = 0; index < mutations.length; index += 1) {
      var requestSequence = 0;
      final host = _FakeControlV1Host(
        hostSnapshotResponse: () {
          final response = _hostSnapshot();
          mutations[index](response);
          return response;
        },
      );
      final client = testControlV1Client(
        exchange: host.exchange,
        nowMs: () => _now,
        requestId: () => 'invalid-host-snapshot-$index-${++requestSequence}',
      );

      await expectLater(
        client.getHostSnapshot(),
        throwsA(
          anyOf(
            isA<NetPilotControlV1Exception>(),
            isA<FormatException>(),
          ),
        ),
        reason: 'invalid Host snapshot case $index must fail closed',
      );
    }
  });

  test('OP219 is a replay-safe read after one local transport loss', () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    var attempts = 0;

    Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
      final request = control.RequestEnvelope.fromBuffer(bytes);
      final response = await host.exchange(bytes, timeout);
      if (request.whichRequest() == control.RequestEnvelope_Request.execute &&
          request.execute.whichOperation() ==
              control.ExecuteRequest_Operation.getHostSnapshot) {
        attempts += 1;
        if (attempts == 1) {
          throw TimeoutException('first OP219 response was lost');
        }
      }
      return response;
    }

    final client = testControlV1Client(
      exchange: exchange,
      nowMs: () => _now,
      requestId: () => 'host-snapshot-replay-${++sequence}',
    );

    expect((await client.getHostSnapshot()).durable.hostStateVersion,
        _hostVersion(17));
    expect(attempts, 2);
  });

  test('OP207 and OP208 use typed requests with no busy polling fallback',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    var delays = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'activity-${++sequence}',
      activityRequestNonce: () => '1234567890abcdef1234567890abcdef',
      activityRequestDelay: (_) async => delays += 1,
    );

    final permission = await client.ensureNotificationPermission();
    final settings = await client.openPlatformSettings(
      ControlV1PlatformSettingsDestination.batteryOptimization,
    );

    expect(permission.granted, isTrue);
    expect(permission.required, isTrue);
    expect(permission.requested, isFalse);
    expect(
      settings.requestedDestination,
      ControlV1PlatformSettingsDestination.batteryOptimization,
    );
    expect(settings.launchedDestination, settings.requestedDestination);
    expect(settings.usedFallback, isFalse);
    expect(settings.launchFence.resumeSequence, 1);
    expect(settings.resumedFence.resumeSequence, 2);
    expect(delays, 0);
    expect(
      host.requests.skip(1).map((request) => request.execute.whichOperation()),
      [
        control.ExecuteRequest_Operation.ensureNotificationPermission,
        control.ExecuteRequest_Operation.openAppSettings,
      ],
    );
    expect(
      host.requests[1].execute.ensureNotificationPermission.begin.ref.logicalId,
      startsWith('a1:207:$_now:'),
    );
    expect(
      host.requests[2].execute.openAppSettings.begin.destination,
      reads.SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION,
    );
  });

  test('Activity request polling waits between same-ref bounded queries',
      () async {
    final host = _FakeControlV1Host(activityPendingResponses: 1);
    final delays = <Duration>[];
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'activity-poll-${++sequence}',
      activityRequestNonce: () => 'abcdef1234567890abcdef1234567890',
      activityRequestDelay: (delay) async => delays.add(delay),
    );

    await client.ensureNotificationPermission();

    expect(controlV1ActivityRequestDefaultMaxQueries, 120);
    expect(delays, [const Duration(seconds: 1)]);
    final requests = host.requests
        .where(
          (request) =>
              request.whichRequest() ==
                  control.RequestEnvelope_Request.execute &&
              request.execute.whichOperation() ==
                  control.ExecuteRequest_Operation.ensureNotificationPermission,
        )
        .toList();
    expect(requests, hasLength(2));
    expect(
      requests.first.execute.ensureNotificationPermission.begin.ref.logicalId,
      requests.last.execute.ensureNotificationPermission.query.ref.logicalId,
    );
  });

  test('cancelled OP207 permission query is a retryable interruption',
      () async {
    final host = _FakeControlV1Host(activityPendingResponses: 1);
    var sequence = 0;
    final client = testControlV1Client(
      exchange: (bytes, timeout) async {
        final response = control.ResponseEnvelope.fromBuffer(
            await host.exchange(bytes, timeout));
        if (response.hasExecute() &&
            response.execute.hasEnsureNotificationPermission()) {
          final permission = response.execute.ensureNotificationPermission;
          if (permission.hasCompleted()) {
            permission.receipt.state =
                reads.ActivityRequestState.ACTIVITY_REQUEST_STATE_CANCELLED;
            permission.cancelled = reads.ActivityRequestCancelled(
                reason: 'permission_request_interrupted');
          }
        }
        return Uint8List.fromList(response.writeToBuffer());
      },
      nowMs: () => _now,
      requestId: () => 'permission-cancel-${++sequence}',
      activityRequestDelay: (_) async {},
    );
    await expectLater(
        client.ensureNotificationPermission(),
        throwsA(isA<NotificationPermissionRequestCancelled>()
            .having((error) => error.retryable, 'retryable', isTrue)));
  });

  testWidgets('OP207 stops waiting and polling when its lifetime expires',
      (tester) async {
    final host = _FakeControlV1Host(activityPendingResponses: 1);
    final pendingDelay = Completer<void>();
    final pollScheduled = Completer<void>();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'permission-expiry-${++sequence}',
      activityRequestDelay: (_) {
        pollScheduled.complete();
        return pendingDelay.future;
      },
    );
    final failure = expectLater(
      client.ensureNotificationPermission(),
      throwsA(isA<NotificationPermissionRequestTimedOut>()
          .having((error) => error.retryable, 'retryable', isTrue)),
    );
    await pollScheduled.future;
    await tester
        .pump(const Duration(milliseconds: controlV1ActivityRequestMaxTtlMs));
    await failure;
    pendingDelay.complete();
    await tester.pump();
    expect(host.requests.skip(1).map((r) => r.execute.whichOperation()), [
      control.ExecuteRequest_Operation.ensureNotificationPermission,
    ]);
  });

  test('UI telemetry builds complete typed requests and validates receipts',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'telemetry-${++sequence}',
    );

    final heartbeat = await client.reportHeartbeat(
      clientTimeMs: _now - 10,
      sessionId: 'session-1',
      sequence: 7,
      tabIndex: 2,
      busy: true,
      busyPhase: 'start_tunnel',
      runtimeRefreshInProgress: true,
      startupSelfTestInProgress: false,
      exportDiagnosticsInProgress: true,
      lifecycle: 'resumed',
      tunnelStatus: 'running',
      eventLoopLagMs: 3,
      maxEventLoopLagMs: 5,
      skippedCount: 1,
      frameCount: 9,
      frameSlowCount: 2,
      frameFrozenCount: 1,
      frameMaxBuildMs: 4,
      frameMaxRasterMs: 6,
      frameMaxTotalMs: 8,
      frameLastSlowAt: _now - 20,
      inputPointerDownCount: 3,
      inputPointerUpCount: 2,
      inputPointerCancelCount: 1,
      inputLastPointerDownAt: _now - 40,
      inputLastPointerUpAt: _now - 30,
      inputLastPointerCancelAt: _now - 20,
      inputLastPointerAt: _now - 20,
      inputLastPointerKind: 'cancel',
      reason: 'input',
    );
    final ended = await client.reportSessionEnd(
      clientTimeMs: _now,
      sessionId: 'session-1',
      sequence: 8,
      lifecycle: 'detached',
      tunnelStatus: 'stopped',
      reason: 'dispose',
    );

    expect(heartbeat.acceptedSequence, 7);
    expect(heartbeat.disposition, UiTelemetryDispositionView.accepted);
    expect(ended.acceptedSequence, 8);
    expect(ended.disposition, UiTelemetryDispositionView.ended);
    expect(ended.durableSequence, 8);
    expect(ended.endedSequence, 8);
    final heartbeatRequest = host.requests[1].execute.reportUiHeartbeat;
    expect(heartbeatRequest.sessionId, 'session-1');
    expect(heartbeatRequest.sequence.toInt(), 7);
    expect(heartbeatRequest.tabIndex, 2);
    expect(heartbeatRequest.busy, isTrue);
    expect(heartbeatRequest.busyPhase, 'start_tunnel');
    expect(heartbeatRequest.runtimeRefreshInProgress, isTrue);
    expect(heartbeatRequest.exportDiagnosticsInProgress, isTrue);
    expect(heartbeatRequest.lifecycle,
        reads.UiLifecycleState.UI_LIFECYCLE_STATE_RESUMED);
    expect(
      heartbeatRequest.tunnelState,
      reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
    );
    expect(heartbeatRequest.inputLastPointerKind,
        reads.UiPointerEventKind.UI_POINTER_EVENT_KIND_CANCEL);
    expect(heartbeatRequest.reason, 'input');
    final endRequest = host.requests[2].execute.reportUiSessionEnd;
    expect(endRequest.sequence.toInt(), 8);
    expect(endRequest.lifecycle,
        reads.UiLifecycleState.UI_LIFECYCLE_STATE_DETACHED);
    expect(
      endRequest.tunnelState,
      reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
    );
  });

  test('UI heartbeat is not queued behind an in-flight path probe', () async {
    final host = _FakeControlV1Host(maxInFlightRequests: 2);
    final pathStarted = Completer<void>();
    final heartbeatStarted = Completer<void>();
    final releasePath = Completer<void>();
    var sequence = 0;

    Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
      final request = control.RequestEnvelope.fromBuffer(bytes);
      if (request.whichRequest() == control.RequestEnvelope_Request.execute) {
        switch (request.execute.whichOperation()) {
          case control.ExecuteRequest_Operation.probePaths:
            pathStarted.complete();
            await releasePath.future;
            break;
          case control.ExecuteRequest_Operation.reportUiHeartbeat:
            heartbeatStarted.complete();
            break;
          default:
            break;
        }
      }
      return host.exchange(bytes, timeout);
    }

    final client = testControlV1Client(
      exchange: exchange,
      nowMs: () => _now,
      requestId: () => 'probe-heartbeat-${++sequence}',
    );
    await client.loadUiPreferences();
    final probe = client.probePaths(
      'profile-1',
      url: 'https://example.com/generate_204',
      timeoutMs: 5000,
      expected: 'auto',
      maxPaths: 4,
    );
    await pathStarted.future;
    final heartbeat = client.reportHeartbeat(
      clientTimeMs: _now,
      sessionId: 'probe-session',
      sequence: 1,
      tabIndex: 1,
      busy: true,
      busyPhase: 'path_probe',
      runtimeRefreshInProgress: false,
      startupSelfTestInProgress: false,
      exportDiagnosticsInProgress: false,
      lifecycle: 'resumed',
      tunnelStatus: 'running',
      eventLoopLagMs: 0,
      maxEventLoopLagMs: 0,
      skippedCount: 0,
      frameCount: 1,
      frameSlowCount: 0,
      frameFrozenCount: 0,
      frameMaxBuildMs: 0,
      frameMaxRasterMs: 0,
      frameMaxTotalMs: 0,
      frameLastSlowAt: 0,
      inputPointerDownCount: 1,
      inputPointerUpCount: 1,
      inputPointerCancelCount: 0,
      inputLastPointerDownAt: _now,
      inputLastPointerUpAt: _now,
      inputLastPointerCancelAt: 0,
      inputLastPointerAt: _now,
      inputLastPointerKind: 'up',
      reason: 'timer',
    );

    await heartbeatStarted.future.timeout(const Duration(seconds: 1));
    expect((await heartbeat).acceptedSequence, 1);
    expect(releasePath.isCompleted, isFalse);
    releasePath.complete();
    await probe;
  });

  test('ALREADY_ENDED receipt preserves the existing durable fence', () async {
    final host = _FakeControlV1Host(
      sessionEndReceipt: reads.UiTelemetryReceipt(
        sessionId: 'session-1',
        acceptedSequence: Int64(4),
        disposition:
            reads.UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_ALREADY_ENDED,
        durableSequence: Int64(3),
        endedSequence: Int64(4),
        acceptedUnixMs: Int64(_now),
      ),
    );
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'already-ended-${host.requests.length + 1}',
    );

    final receipt = await client.reportSessionEnd(
      clientTimeMs: _now,
      sessionId: 'session-1',
      sequence: 9,
      lifecycle: 'detached',
      tunnelStatus: 'stopped',
      reason: 'retry',
    );

    expect(receipt.disposition, UiTelemetryDispositionView.alreadyEnded);
    expect(receipt.acceptedSequence, 4);
    expect(receipt.durableSequence, 3);
    expect(receipt.endedSequence, 4);
    expect(host.requests.last.execute.reportUiSessionEnd.sequence.toInt(), 9);
  });

  test('profile workspace tranche is typed and mutations carry durable refs',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'profile-${++sequence}',
    );

    final imported = await client.importProfile(
      'proxies: []',
      sourceName: 'import.yaml',
    );
    final saved = await client.saveProfile(
      'rules: []',
      sourceName: 'save.yaml',
    );
    final listed = await client.listProfiles();
    final content = await client.getProfileContent(
      'profile-1',
      expectedContentSha256: _profileContentSha256,
    );
    final catalogMutationOwner = _profileCatalogMutationOwner();
    final activated = await client.activateProfile('profile-1');
    final renamed = await client.renameProfile(
      catalogMutationOwner,
      'renamed.yaml',
    );
    final deleted = await client.deleteProfile(catalogMutationOwner);

    expect(imported.id, 'profile-1');
    expect(saved.profileId, 'profile-1');
    expect(saved.handle.operation, common.Operation.OPERATION_SAVE_PROFILE);
    expect(saved.stateVersion.generation, 41);
    expect(listed.activeProfileId, 'profile-1');
    expect(listed.stateVersion.generation, 41);
    expect(listed.profiles.single.contentSha256, _profileContentSha256);
    expect(content.content, 'proxies: []');
    expect(content.contentSha256, _profileContentSha256);
    expect(content.stateVersion.generation, 41);
    expect(listed.profiles.single.engine, 'mihomo');
    expect(listed.profiles.single.warningCount, 1);
    expect(activated.profileId, 'profile-1');
    expect(
      activated.handle.operation,
      common.Operation.OPERATION_ACTIVATE_PROFILE,
    );
    expect(renamed.profileId, 'profile-1');
    expect(
      renamed.handle.operation,
      common.Operation.OPERATION_RENAME_PROFILE,
    );
    expect(deleted.profileId, 'profile-1');
    expect(
      deleted.handle.operation,
      common.Operation.OPERATION_DELETE_PROFILE,
    );
    expect(saved.stateVersion, _viewVersion(41));
    expect(activated.stateVersion, _viewVersion(41));
    expect(renamed.stateVersion, _viewVersion(41));
    expect(deleted.stateVersion, _viewVersion(42));

    final stagingActions = host.requests
        .where(
          (request) =>
              request.whichRequest() ==
                  control.RequestEnvelope_Request.execute &&
              request.execute.whichOperation() ==
                  control.ExecuteRequest_Operation.putProfileContent,
        )
        .map((request) => request.execute.putProfileContent.whichAction())
        .toList();
    expect(stagingActions, [
      for (var index = 0; index < 2; index += 1) ...const [
        reads.PutProfileContentRequest_Action.begin,
        reads.PutProfileContentRequest_Action.query,
        reads.PutProfileContentRequest_Action.append,
        reads.PutProfileContentRequest_Action.finalize,
        reads.PutProfileContentRequest_Action.release,
      ],
    ]);
    final profileRequests = host.requests
        .skip(1)
        .where(
          (request) =>
              request.execute.whichOperation() !=
              control.ExecuteRequest_Operation.putProfileContent,
        )
        .toList();
    expect(profileRequests, hasLength(7));
    final createRequest = profileRequests.singleWhere(
      (request) =>
          request.execute.whichOperation() ==
          control.ExecuteRequest_Operation.saveProfile,
    );
    expect(createRequest.execute.saveProfile.hasProfileId(), isFalse);
    final renameRequest = profileRequests.singleWhere(
      (request) =>
          request.execute.whichOperation() ==
          control.ExecuteRequest_Operation.renameProfile,
    );
    final deleteRequest = profileRequests.singleWhere(
      (request) =>
          request.execute.whichOperation() ==
          control.ExecuteRequest_Operation.deleteProfile,
    );
    expect(
      renameRequest.execute.renameProfile.owner,
      _profileCatalogMutationOwnerProto(),
    );
    expect(
      deleteRequest.execute.deleteProfile.owner,
      _profileCatalogMutationOwnerProto(),
    );
    for (final request in profileRequests) {
      final operation = request.execute.whichOperation();
      final mutation = {
        control.ExecuteRequest_Operation.saveProfile,
        control.ExecuteRequest_Operation.activateProfile,
        control.ExecuteRequest_Operation.renameProfile,
        control.ExecuteRequest_Operation.deleteProfile,
      }.contains(operation);
      expect(request.hasMutationRef(), mutation, reason: operation.name);
      if (mutation) {
        final logical = RegExp(
          r'^m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$',
        ).firstMatch(request.mutationRef.logicalId);
        expect(logical, isNotNull);
        expect(int.parse(logical!.group(1)!), _now);
        expect(int.parse(logical.group(2)!),
            _now + const Duration(days: 30).inMilliseconds);
        expect(
          logical.group(3),
          isNot('00000000000000000000000000000000'),
        );
        expect(request.mutationRef.operation,
            isNot(common.Operation.OPERATION_UNSPECIFIED));
        expect(request.mutationRef.payloadFingerprint,
            matches(RegExp(r'^sha256:[0-9a-f]{64}$')));
        if (operation == control.ExecuteRequest_Operation.saveProfile) {
          expect(
            request
                .execute.saveProfile.initialRoutingPolicy.builtIn.ref.version,
            2,
          );
          expect(
            request.mutationRef.payloadFingerprint,
            'sha256:e8e6ab1493c753727ba80eb40cee166877210932b2c5c553b51cf9736e9f7893',
          );
        }
      }
    }
  });

  test('OP105 drains opaque pages and repeats the exact minimum fence',
      () async {
    final host = _FakeControlV1Host(
      listProfilesResponse: (request) {
        return switch (request.pageToken) {
          '' => reads.ListProfilesResponse(
              activeProfileId: 'profile-3',
              profiles: [_summaryFor('profile-1')],
              nextPageToken: 'opaque:first-to-middle',
              stateVersion: _protoVersion(41),
            ),
          'opaque:first-to-middle' => reads.ListProfilesResponse(
              activeProfileId: 'profile-3',
              profiles: [_summaryFor('profile-2')],
              nextPageToken: 'opaque:middle-to-last',
              stateVersion: _protoVersion(41),
            ),
          'opaque:middle-to-last' => reads.ListProfilesResponse(
              activeProfileId: 'profile-3',
              profiles: [_summaryFor('profile-3', active: true)],
              stateVersion: _protoVersion(41),
            ),
          _ => throw StateError('unexpected page token ${request.pageToken}'),
        };
      },
    );
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'profile-page-${++sequence}',
      profileCatalogPageSize: 1,
    );
    final minimum = _viewVersion(40);

    final catalog = await client.listProfiles(
      minimumStateVersion: minimum,
    );

    expect(
      catalog.profiles.map((summary) => summary.id),
      ['profile-1', 'profile-2', 'profile-3'],
    );
    expect(catalog.activeSummary?.id, 'profile-3');
    final requests = host.requests
        .where(
          (request) =>
              request.whichRequest() ==
                  control.RequestEnvelope_Request.execute &&
              request.execute.whichOperation() ==
                  control.ExecuteRequest_Operation.listProfiles,
        )
        .map((request) => request.execute.listProfiles)
        .toList(growable: false);
    expect(
      requests.map((request) => request.pageToken),
      ['', 'opaque:first-to-middle', 'opaque:middle-to-last'],
    );
    expect(requests.map((request) => request.pageSize), everyElement(1));
    expect(
      requests.map((request) => request.minimumStateVersion),
      everyElement(_protoVersion(40)),
    );
  });

  test('profile content read rejects a stale or inconsistent snapshot', () {
    final valid = reads.GetProfileContentResponse(
      profileId: 'profile-1',
      contentSha256: _profileContentSha256,
      contentSizeBytes: Int64('proxies: []'.length),
      content: 'proxies: []',
      stateVersion: _protoVersion(41),
    );

    expect(
      controlV1ProfileContentView(
        valid,
        expectedProfileId: 'profile-1',
        expectedContentSha256: _profileContentSha256,
      ).content,
      'proxies: []',
    );
    expect(
      () => controlV1ProfileContentView(
        valid.clone()
          ..contentSha256 =
              'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        expectedProfileId: 'profile-1',
        expectedContentSha256: _profileContentSha256,
      ),
      throwsFormatException,
    );
    expect(
      () => controlV1ProfileContentView(
        valid.clone()..contentSizeBytes = Int64(1),
        expectedProfileId: 'profile-1',
        expectedContentSha256: _profileContentSha256,
      ),
      throwsFormatException,
    );
  });

  test('OP130 sends exact detail fences and validates the typed snapshot',
      () async {
    final host = _FakeControlV1Host(
      getProfileDetailResponse: (request) => reads.GetProfileDetailResponse(
        profile: _profile(),
        updatedUnixSeconds: Int64(1735689550),
        stateVersion: _protoVersion(41),
      ),
    );
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'profile-detail-${++sequence}',
    );

    final detail = await client.getProfileDetail(
      'profile-1',
      expectedContentSha256: _profileContentSha256,
      minimumStateVersion: _viewVersion(40),
    );

    expect(detail.profile.id, 'profile-1');
    expect(detail.profile.contentSha256, _profileContentSha256);
    expect(detail.profile.nodes.single.displayName, 'node-a');
    expect(detail.updatedAt, 1735689550);
    expect(detail.stateVersion, _viewVersion(41));
    final request = host.requests.last.execute;
    expect(
      request.whichOperation(),
      control.ExecuteRequest_Operation.getProfileDetail,
    );
    expect(request.getProfileDetail.profileId, 'profile-1');
    expect(
      request.getProfileDetail.expectedContentSha256,
      _profileContentSha256,
    );
    expect(request.getProfileDetail.minimumStateVersion, _protoVersion(40));
  });

  test('OP130 retries one transport loss with a fresh request identity',
      () async {
    final host = _FakeControlV1Host(
      getProfileDetailResponse: (request) => reads.GetProfileDetailResponse(
        profile: _profile(),
        updatedUnixSeconds: Int64(1735689550),
        stateVersion: _protoVersion(41),
      ),
    );
    var sequence = 0;
    var detailAttempts = 0;

    Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
      final request = control.RequestEnvelope.fromBuffer(bytes);
      final response = await host.exchange(bytes, timeout);
      if (request.whichRequest() == control.RequestEnvelope_Request.execute &&
          request.execute.whichOperation() ==
              control.ExecuteRequest_Operation.getProfileDetail) {
        detailAttempts += 1;
        if (detailAttempts == 1) {
          throw TimeoutException('first profile detail response was lost');
        }
      }
      return response;
    }

    final client = testControlV1Client(
      exchange: exchange,
      nowMs: () => _now,
      requestId: () => 'profile-detail-replay-${++sequence}',
    );

    final detail = await client.getProfileDetail(
      'profile-1',
      expectedContentSha256: _profileContentSha256,
      minimumStateVersion: _viewVersion(40),
    );
    expect(detail.profile.id, 'profile-1');
    final attempts = host.requests
        .where(
          (request) =>
              request.whichRequest() ==
                  control.RequestEnvelope_Request.execute &&
              request.execute.whichOperation() ==
                  control.ExecuteRequest_Operation.getProfileDetail,
        )
        .toList();
    expect(attempts, hasLength(2));
    expect(attempts[0].requestId, isNot(attempts[1].requestId));
    expect(attempts.every((request) => !request.hasMutationRef()), isTrue);
    expect(
      attempts.map(
        (request) => request.execute.getProfileDetail.minimumStateVersion,
      ),
      everyElement(_protoVersion(40)),
    );
    expect(
      attempts.map(
        (request) => request.execute.getProfileDetail.profileId,
      ),
      everyElement('profile-1'),
    );
    expect(
      attempts.map(
        (request) => request.execute.getProfileDetail.expectedContentSha256,
      ),
      everyElement(_profileContentSha256),
    );
  });

  test('OP130 rejects miscorrelated, malformed, and oversized detail results',
      () async {
    Future<void> expectRejected(
      reads.GetProfileDetailResponse Function(
        reads.GetProfileDetailRequest request,
      ) response,
    ) async {
      final host = _FakeControlV1Host(getProfileDetailResponse: response);
      final client = testControlV1Client(
        exchange: host.exchange,
        nowMs: () => _now,
        requestId: () => 'profile-detail-invalid',
      );
      await expectLater(
        client.getProfileDetail(
          'profile-1',
          expectedContentSha256: _profileContentSha256,
          minimumStateVersion: _viewVersion(40),
        ),
        throwsA(isA<NetPilotControlV1Exception>()),
      );
    }

    await expectRejected(
      (_) => reads.GetProfileDetailResponse(
        profile: _profile()..id = 'profile-other',
        updatedUnixSeconds: Int64(1735689550),
        stateVersion: _protoVersion(41),
      ),
    );
    await expectRejected(
      (_) => reads.GetProfileDetailResponse(
        profile: _profile()
          ..contentSha256 = 'sha256:${List.filled(64, 'f').join()}',
        updatedUnixSeconds: Int64(1735689550),
        stateVersion: _protoVersion(41),
      ),
    );
    await expectRejected(
      (_) => reads.GetProfileDetailResponse(
        updatedUnixSeconds: Int64(1735689550),
        stateVersion: _protoVersion(41),
      ),
    );
    await expectRejected(
      (_) => reads.GetProfileDetailResponse(
        profile: _profile(),
        updatedUnixSeconds: Int64(1735689550),
        stateVersion: _protoVersion(39),
      ),
    );
    await expectRejected(
      (_) => reads.GetProfileDetailResponse(
        profile: _profile()
          ..warnings.add(List.filled(2 * 1024 * 1024, 'x').join()),
        updatedUnixSeconds: Int64(1735689550),
        stateVersion: _protoVersion(41),
      ),
    );
  });

  test('profile metadata uses the same 1 MiB content bound as staging', () {
    final maximum = _profile()..contentSizeBytes = Int64(1024 * 1024);
    expect(controlV1ProfileView(maximum).contentSizeBytes, 1024 * 1024);
    expect(
      () => controlV1ProfileView(
        maximum.clone()..contentSizeBytes = Int64(1024 * 1024 + 1),
      ),
      throwsFormatException,
    );
  });

  test('mutation fingerprint uses canonical JSON rather than protobuf bytes',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'canonical-${++sequence}',
    );

    await client.saveProfile(
      'line\n<>&\u2028\u2029😀',
      sourceName: r'name"\\.yaml',
    );

    final request = host.requests.singleWhere(
      (candidate) =>
          candidate.whichRequest() == control.RequestEnvelope_Request.execute &&
          candidate.execute.whichOperation() ==
              control.ExecuteRequest_Operation.saveProfile,
    );
    expect(
      request.mutationRef.payloadFingerprint,
      'sha256:6c954eba0bcb5c41e161a65c5bccd0a2b3aa1548ffe5e21d8f8584189a1e0f24',
    );
  });

  test('rename and delete fingerprints bind the full profile catalog owner',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'profile-owner-${++sequence}',
    );
    final owners = [
      _profileCatalogMutationOwner(),
      _profileCatalogMutationOwner(catalogGeneration: 42),
      _profileCatalogMutationOwner(summaryUpdatedAt: 1735689551),
    ];

    for (final owner in owners) {
      await client.renameProfile(owner, 'renamed.yaml');
      await client.deleteProfile(owner);
    }

    final requests = host.requests.where(
      (request) =>
          request.whichRequest() == control.RequestEnvelope_Request.execute,
    );
    final renameRequests = requests
        .where(
          (request) =>
              request.execute.whichOperation() ==
              control.ExecuteRequest_Operation.renameProfile,
        )
        .toList();
    final deleteRequests = requests
        .where(
          (request) =>
              request.execute.whichOperation() ==
              control.ExecuteRequest_Operation.deleteProfile,
        )
        .toList();
    final expectedOwners = [
      _profileCatalogMutationOwnerProto(),
      _profileCatalogMutationOwnerProto(catalogGeneration: 42),
      _profileCatalogMutationOwnerProto(summaryUpdatedAt: 1735689551),
    ];

    expect(renameRequests, hasLength(expectedOwners.length));
    expect(deleteRequests, hasLength(expectedOwners.length));
    for (var index = 0; index < expectedOwners.length; index += 1) {
      expect(
        renameRequests[index].execute.renameProfile.owner,
        expectedOwners[index],
      );
      expect(
        deleteRequests[index].execute.deleteProfile.owner,
        expectedOwners[index],
      );
    }
    expect(
      renameRequests
          .map((request) => request.mutationRef.payloadFingerprint)
          .toSet(),
      hasLength(expectedOwners.length),
    );
    expect(
      deleteRequests
          .map((request) => request.mutationRef.payloadFingerprint)
          .toSet(),
      hasLength(expectedOwners.length),
    );
  });

  for (final fixture in [
    (name: 'saved zero-count', active: false, nodes: 0, sparse: false),
    (name: 'current zero-count', active: true, nodes: 0, sparse: false),
    (name: 'saved populated', active: false, nodes: 7, sparse: false),
    (name: 'saved sparse-metadata', active: false, nodes: 0, sparse: true),
  ]) {
    test(
        'rename and delete admit a ${fixture.name} profile with Core canonical fingerprints',
        () async {
      final host = _FakeControlV1Host();
      final summary = _summary()
        ..nodeCount = fixture.nodes
        ..proxyGroupCount = 0
        ..ruleCount = 0
        ..warningCount = 0
        ..active = fixture.active;
      if (fixture.sparse) {
        summary
          ..configHash = ''
          ..importedUnixSeconds = Int64.ZERO
          ..updatedUnixSeconds = Int64.ZERO;
      }
      final owner = ProfileCatalogMutationOwnerView(
        catalogStateVersion: _viewVersion(41),
        catalogActiveProfileId:
            fixture.active ? summary.id : 'other-active-profile',
        summary: controlV1ProfileSummaryView(summary),
      );
      // These lexical JSON objects match Go's protoreflect.Has contract and
      // AndroidControlV1MutationCanonicalizer.profileSummary: implicit proto3
      // zero values are absent, whereas a true active flag remains present.
      final canonicalOwner = {
        'catalog_active_profile_id': owner.catalogActiveProfileId,
        'catalog_state_version': {
          'generation': 41,
          'lineage': owner.catalogStateVersion.lineage,
        },
        'summary': {
          if (fixture.active) 'active': true,
          if (!fixture.sparse) 'config_hash': 'profile-hash',
          'content_sha256': _profileContentSha256,
          'content_size_bytes': 'proxies: []'.length,
          'engine': 'mihomo',
          'id': 'profile-1',
          if (!fixture.sparse) 'imported_unix_seconds': 1735689500,
          if (fixture.nodes != 0) 'node_count': fixture.nodes,
          'source_name': 'home.yaml',
          if (!fixture.sparse) 'updated_unix_seconds': 1735689550,
        },
      };
      var admittedMutations = 0;
      final client = testControlV1Client(
        nowMs: () => _now,
        exchange: (bytes, timeout) async {
          final request = control.RequestEnvelope.fromBuffer(bytes);
          if (request.hasMutationRef()) {
            final isRename = request.execute.whichOperation() ==
                control.ExecuteRequest_Operation.renameProfile;
            final canonicalPayload = jsonEncode({
              'owner': canonicalOwner,
              'profile_id': 'profile-1',
              if (isRename) 'source_name': 'renamed.yaml',
            });
            expect(
              request.mutationRef.payloadFingerprint,
              'sha256:${sha256.convert(utf8.encode(canonicalPayload))}',
            );
            admittedMutations += 1;
          }
          return host.exchange(bytes, timeout);
        },
      );

      expect((await client.renameProfile(owner, 'renamed.yaml')).profileId,
          'profile-1');
      expect((await client.deleteProfile(owner)).profileId, 'profile-1');
      expect(admittedMutations, 2);
    });
  }

  test('save profile serializes stable update identity with distinct intent',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'stable-profile-${++sequence}',
    );

    await client.saveProfile('rules: []', sourceName: 'stable.yaml');
    await client.saveProfile(
      'rules: []',
      sourceName: 'stable.yaml',
      profileId: 'profile-1',
      expectedProfileContentSha256: _profileContentSha256,
    );

    final saves = host.requests
        .where(
          (request) =>
              request.whichRequest() ==
                  control.RequestEnvelope_Request.execute &&
              request.execute.whichOperation() ==
                  control.ExecuteRequest_Operation.saveProfile,
        )
        .toList();
    expect(saves, hasLength(2));
    expect(saves.first.execute.saveProfile.hasProfileId(), isFalse);
    expect(saves.last.execute.saveProfile.hasProfileId(), isTrue);
    expect(saves.last.execute.saveProfile.profileId, 'profile-1');
    expect(
      saves.last.execute.saveProfile.expectedProfileContentSha256,
      _profileContentSha256,
    );
    expect(
      saves.first.mutationRef.payloadFingerprint,
      isNot(saves.last.mutationRef.payloadFingerprint),
    );
  });

  test('save profile serializes the exact reviewed routing-policy reconcile',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'profile-reconcile-${++sequence}',
    );
    final decision = RoutingPolicyReconcileDecisionView.acceptBuiltInResolution(
      expectedCurrentPolicySha256: _oldPolicySha256,
      expectedProfileContentSha256: _rulesContentSha256,
      ref: const BuiltInPolicyRefView(id: 'proxy-first-v1', version: 2),
      selectedProxyPath: PathRefView(type: 'proxy_group', name: 'AUTO'),
    );

    await client.saveProfileWithRoutingPolicyReconcile(
      'rules: []',
      sourceName: 'stable.yaml',
      profileId: 'profile-1',
      expectedProfileContentSha256: _profileContentSha256,
      routingPolicyReconcile: decision,
    );

    final envelope = host.requests.singleWhere(
      (request) =>
          request.whichRequest() == control.RequestEnvelope_Request.execute &&
          request.execute.whichOperation() ==
              control.ExecuteRequest_Operation.saveProfile,
    );
    final save = envelope.execute.saveProfile;
    expect(save.profileId, 'profile-1');
    expect(save.routingPolicyReconcile.expectedCurrentPolicySha256,
        _oldPolicySha256);
    expect(
      save.routingPolicyReconcile.whichDecision(),
      reads.RoutingPolicyReconcileDecision_Decision.acceptBuiltinResolution,
    );
    expect(
      save.routingPolicyReconcile.acceptBuiltinResolution.ref.id,
      'proxy-first-v1',
    );
    expect(
      save.routingPolicyReconcile.acceptBuiltinResolution.selectedProxyPath
          .name,
      'AUTO',
    );
    expect(
      save.routingPolicyReconcile.acceptBuiltinResolution
          .expectedProfileContentSha256,
      _rulesContentSha256,
    );
    expect(
      envelope.mutationRef.payloadFingerprint,
      matches(RegExp(r'^sha256:[0-9a-f]{64}$')),
    );
  });

  test('pure tunnel artifact preview uses typed OP109 and exact minimum fence',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'artifact-${++sequence}',
    );

    final result = await client.prepareTunnelArtifact(
      'profile-1',
      minimumStateVersion: _viewVersion(41),
      smartRouting: true,
    );

    expect(result.configHash,
        'e5f1eb4d806641698a35efe20e098efd20d7d57a9b90ee69079d5bb650920726');
    expect(result.configYaml, '{"ok":true}\n');
    expect(result.warnings, ['preview warning']);
    expect(result.runtimeRulesApplied.single.path.type, 'proxy_group');
    final request = host.requests.last.execute.prepareTunnelArtifact;
    expect(request.profileId, 'profile-1');
    expect(request.minimumStateVersion, _protoVersion(41));
    expect(request.smartRouting, isTrue);
    expect(request.hasHostExecutionCapability(), isTrue);
    expect(
      request.hostExecutionCapability,
      testTunnelArtifactHostExecutionCapability(),
    );
    expect(host.requests.last.hasMutationRef(), isFalse);
  });

  test('OP109 negotiation rejects a missing Host execution capability',
      () async {
    final host = _FakeControlV1Host(omitTunnelArtifactCapability: true);
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'artifact-missing-capability',
    );

    await expectLater(
      client.prepareTunnelArtifact(
        'profile-1',
        minimumStateVersion: _viewVersion(41),
        smartRouting: true,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          contains('omitted Host execution details'),
        ),
      ),
    );
  });

  test('OP109 negotiation rejects capability platform mismatch', () async {
    final host = _FakeControlV1Host(
      tunnelArtifactCapabilityOverride:
          testTunnelArtifactHostExecutionCapability(
        platform: common.Platform.PLATFORM_ANDROID,
      ),
      platform: common.Platform.PLATFORM_LINUX,
    );
    final client = testControlV1Client(
      exchange: host.exchange,
      platform: common.Platform.PLATFORM_LINUX,
      nowMs: () => _now,
      requestId: () => 'artifact-platform-mismatch',
    );

    await expectLater(
      client.prepareTunnelArtifact(
        'profile-1',
        minimumStateVersion: _viewVersion(41),
        smartRouting: true,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          contains('platform must match'),
        ),
      ),
    );
  });

  test('OP109 negotiation rejects unspecified owner-rule resolution', () async {
    final capability = testTunnelArtifactHostExecutionCapability()
      ..ownerRuleResolution = common.TunnelArtifactOwnerRuleResolution
          .TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNSPECIFIED;
    final host = _FakeControlV1Host(
      tunnelArtifactCapabilityOverride: capability,
    );
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'artifact-owner-rule-resolution-missing',
    );

    await expectLater(
      client.prepareTunnelArtifact(
        'profile-1',
        minimumStateVersion: _viewVersion(41),
        smartRouting: true,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          contains('owner_rule_resolution must be specified'),
        ),
      ),
    );
  });

  test('Linux Host capability is transmitted without an Android fallback',
      () async {
    final host = _FakeControlV1Host(
      platform: common.Platform.PLATFORM_LINUX,
    );
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      platform: common.Platform.PLATFORM_LINUX,
      nowMs: () => _now,
      requestId: () => 'artifact-linux-capability-${++sequence}',
    );

    await client.prepareTunnelArtifact(
      'profile-1',
      minimumStateVersion: _viewVersion(41),
      smartRouting: true,
    );

    final capability = host
        .requests.last.execute.prepareTunnelArtifact.hostExecutionCapability;
    expect(capability.platform, common.Platform.PLATFORM_LINUX);
  });

  test('OP109 rejects a response that changes the negotiated capability',
      () async {
    final host = _FakeControlV1Host(
      mismatchTunnelArtifactResponseCapability: true,
    );
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'artifact-response-mismatch-${++sequence}',
    );

    await expectLater(
      client.prepareTunnelArtifact(
        'profile-1',
        minimumStateVersion: _viewVersion(41),
        smartRouting: true,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          contains('does not match its typed request'),
        ),
      ),
    );
  });

  test(
      'OP126 stages raw content, preserves explicit false and base fences, then releases',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'profile-preview-${++sequence}',
    );

    final preview = await client.previewProfileArtifact(
      'proxies: []\nrules: []\n',
      sourceName: 'draft.yaml',
      minimumStateVersion: _viewVersion(41),
      smartRouting: false,
      baseProfileId: 'profile-1',
      expectedBaseProfileContentSha256: _profileContentSha256,
    );

    expect(preview.baseProfileId, 'profile-1');
    expect(preview.sourceStateVersion, _viewVersion(41));
    expect(preview.result.configYaml, '{"ok":true}\n');
    expect(
      preview.result.configHash,
      'e5f1eb4d806641698a35efe20e098efd20d7d57a9b90ee69079d5bb650920726',
    );

    final executeRequests = host.requests
        .where(
          (request) =>
              request.whichRequest() == control.RequestEnvelope_Request.execute,
        )
        .toList();
    final previewEnvelope = executeRequests.singleWhere(
      (request) =>
          request.execute.whichOperation() ==
          control.ExecuteRequest_Operation.previewProfileArtifact,
    );
    final request = previewEnvelope.execute.previewProfileArtifact;
    expect(previewEnvelope.hasProfileContentLease(), isTrue);
    expect(previewEnvelope.hasMutationRef(), isFalse);
    expect(request.sourceName, 'draft.yaml');
    expect(request.hasSmartRouting(), isTrue);
    expect(request.smartRouting, isFalse);
    expect(request.hasBaseProfileId(), isTrue);
    expect(request.baseProfileId, 'profile-1');
    expect(request.hasExpectedBaseProfileContentSha256(), isTrue);
    expect(request.expectedBaseProfileContentSha256, _profileContentSha256);
    expect(request.minimumStateVersion, _protoVersion(41));
    expect(request.contentDescriptor,
        previewEnvelope.profileContentLease.descriptor);
    expect(request.hostExecutionCapability,
        testTunnelArtifactHostExecutionCapability());

    final stagingActions = executeRequests
        .where(
          (request) =>
              request.execute.whichOperation() ==
              control.ExecuteRequest_Operation.putProfileContent,
        )
        .map((request) => request.execute.putProfileContent.whichAction())
        .toList();
    expect(stagingActions, const [
      reads.PutProfileContentRequest_Action.begin,
      reads.PutProfileContentRequest_Action.query,
      reads.PutProfileContentRequest_Action.append,
      reads.PutProfileContentRequest_Action.finalize,
      reads.PutProfileContentRequest_Action.release,
    ]);
    expect(
      host._profileContentStates[
          previewEnvelope.profileContentLease.opaqueToken],
      reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED,
    );
    expect(host.saveExecutionCount, 0);
    expect(
      executeRequests.where(
        (request) => const {
          control.ExecuteRequest_Operation.importProfile,
          control.ExecuteRequest_Operation.saveProfile,
          control.ExecuteRequest_Operation.activateProfile,
          control.ExecuteRequest_Operation.renameProfile,
          control.ExecuteRequest_Operation.deleteProfile,
        }.contains(request.execute.whichOperation()),
      ),
      isEmpty,
      reason: 'OP126 preview is a pure read and must not mutate Profiles',
    );
  });

  test('OP126 maps authoritative routing-policy impact for a bound draft',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'profile-policy-impact-${++sequence}',
    );

    final preview = await client.previewProfileArtifact(
      'proxies: []\nrules: []\n',
      sourceName: 'draft.yaml',
      minimumStateVersion: _viewVersion(41),
      smartRouting: false,
      expectedPolicySha256: _oldPolicySha256,
      baseProfileId: 'profile-1',
      expectedBaseProfileContentSha256: _profileContentSha256,
    );

    final impact = preview.routingPolicyImpact!;
    expect(impact.oldProfileContentSha256, _profileContentSha256);
    expect(impact.newProfileContentSha256,
        preview.contentDescriptor.contentSha256);
    expect(impact.oldPolicySha256, _oldPolicySha256);
    expect(impact.newPolicySha256, _newPolicySha256);
    expect(impact.compatibility, RoutingPolicyCompatibilityView.applicable);
    expect(impact.requiresUserDecision, isTrue);

    final request = host.requests
        .singleWhere(
          (envelope) =>
              envelope.whichRequest() ==
                  control.RequestEnvelope_Request.execute &&
              envelope.execute.whichOperation() ==
                  control.ExecuteRequest_Operation.previewProfileArtifact,
        )
        .execute
        .previewProfileArtifact;
    expect(request.hasSmartRouting(), isFalse);
    expect(request.expectedPolicySha256, _oldPolicySha256);
  });

  test('OP126 accepts the canonical zero no-decision-cache deadline', () async {
    final host = _FakeControlV1Host(
      zeroPreviewValidUntilUnixSeconds: true,
    );
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'profile-preview-zero-deadline-${++sequence}',
    );

    final preview = await client.previewProfileArtifact(
      'proxies: []\nrules: []\n',
      sourceName: 'draft.yaml',
      minimumStateVersion: _viewVersion(41),
      smartRouting: false,
      baseProfileId: 'profile-1',
      expectedBaseProfileContentSha256: _profileContentSha256,
    );

    expect(preview.validUntilUnixSeconds, 0);
    final response = host.responses.singleWhere(
      (envelope) =>
          envelope.whichResponse() ==
              control.ResponseEnvelope_Response.execute &&
          envelope.execute.whichResult() ==
              control.ExecuteResponse_Result.previewProfileArtifact,
    );
    final wireResponse = control.ResponseEnvelope.fromBuffer(
      response.writeToBuffer(),
    );
    expect(
      wireResponse.execute.previewProfileArtifact.hasValidUntilUnixSeconds(),
      isFalse,
      reason:
          'proto3 omits the canonical zero scalar on the wire; zero itself is the contract',
    );
  });

  for (final mismatch in _PreviewProfileArtifactMismatch.values) {
    test('OP126 fails closed when ${mismatch.name} evidence is inconsistent',
        () async {
      final host = _FakeControlV1Host(
        previewProfileArtifactMismatch: mismatch,
      );
      var sequence = 0;
      final client = testControlV1Client(
        exchange: host.exchange,
        nowMs: () => _now,
        requestId: () => 'profile-preview-${mismatch.name}-${++sequence}',
      );

      await expectLater(
        client.previewProfileArtifact(
          'proxies: []\nrules: []\n',
          sourceName: 'draft.yaml',
          minimumStateVersion: _viewVersion(41),
          smartRouting: false,
          baseProfileId: 'profile-1',
          expectedBaseProfileContentSha256: _profileContentSha256,
        ),
        throwsA(isA<NetPilotControlV1Exception>()),
      );

      final previewEnvelope = host.requests.singleWhere(
        (request) =>
            request.whichRequest() == control.RequestEnvelope_Request.execute &&
            request.execute.whichOperation() ==
                control.ExecuteRequest_Operation.previewProfileArtifact,
      );
      expect(
        host._profileContentStates[
            previewEnvelope.profileContentLease.opaqueToken],
        reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED,
        reason: 'a rejected preview must still release its staged content',
      );
      expect(host.saveExecutionCount, 0);
    });
  }

  test('runtime read and six compact mutations use canonical typed control',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'runtime-${++sequence}',
    );
    final policy = RuntimePolicyView(
      enabled: true,
      candidatePaths: [PathRefView(type: 'direct', name: '')],
      strategy: 'balanced',
      logLevel: 'info',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 524288,
    );
    final rule = RuleOverlayDraft(
      name: 'Example',
      kind: 'DOMAIN-SUFFIX',
      value: 'example.com',
      strategy: 'manual_order',
      cacheTtlSeconds: 604800,
      candidatePaths: [PathRefView(type: 'direct', name: '')],
      fixedPath: PathRefView(type: 'direct', name: ''),
    );

    final config = await client.getRuntimeConfig(
      'profile-home',
      observationLimit: 200,
      metricSampleLimit: 200,
      changeHistoryLimit: 50,
    );
    final commits = [
      await client.upsertRuntimePolicy('profile-home', policy),
      await client.upsertRuleOverlay('profile-home', rule),
      await client.deleteRuleOverlay('profile-home', 'rule-example'),
      await client.clearDecisionCache(
        'profile-home',
        matchKind: 'DOMAIN',
        matchValue: 'example.com',
      ),
      await client.restoreDecisionCache(
        'profile-home',
        'change-clear-example',
      ),
      await client.clearRuntimeDiagnostics('profile-home'),
    ];

    expect(config.profileId, 'profile-home');
    expect(config.stateVersion.generation, 60);
    expect(config.runtimePolicy.strategy, 'balanced');
    expect(commits.map((commit) => commit.profileId),
        everyElement('profile-home'));
    expect(commits.map((commit) => commit.stateVersion.generation),
        orderedEquals([51, 52, 53, 54, 55, 56]));

    final fingerprints = <control.ExecuteRequest_Operation, String>{
      for (final request in host.requests.where((request) =>
          request.whichRequest() == control.RequestEnvelope_Request.execute &&
          request.hasMutationRef()))
        request.execute.whichOperation():
            request.mutationRef.payloadFingerprint,
    };
    expect(fingerprints, {
      control.ExecuteRequest_Operation.upsertRuntimePolicy:
          'sha256:f9a26124255f37fc0de1d405dd1045cff517fbc5d30d0f82fd1c1718581c39b8',
      control.ExecuteRequest_Operation.upsertRuleOverlay:
          'sha256:30437dadad5e8403b579c3542457f2a87fd117bc8f752acf7d1923a34f85f990',
      control.ExecuteRequest_Operation.deleteRuleOverlay:
          'sha256:d654f68e6d36a9ba2790f645b4495315542cde846893f874750d930104a63fb7',
      control.ExecuteRequest_Operation.clearDecisionCache:
          'sha256:b6795136cea117b90b569b0b645815c5271f059707ab0ba4f94ef7ae20f06cad',
      control.ExecuteRequest_Operation.restoreDecisionCache:
          'sha256:5b8b5459f89912ae3ce5f2bdf9a36015ceae577701460ac2782ab33d716101b6',
      control.ExecuteRequest_Operation.clearRuntimeDiagnostics:
          'sha256:1af21c45b620219f8dbca3d559bd3d2cb1d1f6137b7f5692423c984a1255bd25',
    });
  });

  test(
      'OP127 drains multiple exact-owner pages across all producers and preserves saturation',
      () async {
    final ownerProto = _runtimeObservationOwnerProto();
    final owner = controlV1RuntimeEvidenceOwnerView(ownerProto);
    final pages = [
      _runtimeObservationPage(
        owner: ownerProto,
        observations: [
          _runtimeObservationRecord(
            owner: ownerProto,
            id: 'connection-record',
            observedAt: 40,
            producerKind: reads.RuntimeEvidenceProducerKind
                .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
            producerIdentity: 1,
          ),
          _runtimeObservationRecord(
            owner: ownerProto,
            id: 'automatic-record',
            observedAt: 30,
            producerKind: reads.RuntimeEvidenceProducerKind
                .RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE,
            producerIdentity: 2,
          ),
        ],
        sourceTotal: 7,
        matchedTotal: 4,
        nextPageToken: _runtimeObservationPageToken(1),
        stateGeneration: 42,
        retentionSaturated: true,
      ),
      _runtimeObservationPage(
        owner: ownerProto,
        observations: [
          _runtimeObservationRecord(
            owner: ownerProto,
            id: 'manual-record',
            observedAt: 20,
            producerKind: reads.RuntimeEvidenceProducerKind
                .RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE,
            producerIdentity: 3,
          ),
          _runtimeObservationRecord(
            owner: ownerProto,
            id: 'startup-record',
            observedAt: 10,
            producerKind: reads.RuntimeEvidenceProducerKind
                .RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST,
            producerIdentity: 4,
          ),
        ],
        sourceTotal: 7,
        matchedTotal: 4,
        stateGeneration: 42,
        retentionSaturated: true,
      ),
    ];
    final host = _FakeControlV1Host(
      listRuntimeObservationsResponse: (request, pageIndex) {
        if (pageIndex == 0) {
          expect(
            request.whichPage(),
            control.ListRuntimeObservationsRequest_Page.start,
          );
          expect(request.start.pageSize, 2);
          expect(request.start.minimumStateVersion, _protoVersion(41));
          expect(
            request.start.owner.writeToBuffer(),
            ownerProto.writeToBuffer(),
          );
        } else {
          expect(
            request.whichPage(),
            control.ListRuntimeObservationsRequest_Page.pageToken,
          );
          expect(request.pageToken, _runtimeObservationPageToken(1));
        }
        return pages[pageIndex];
      },
    );
    final snapshot =
        await _runtimeObservationTestClient(host).getRuntimeObservationSnapshot(
      owner,
      minimumStateVersion: _viewVersion(41),
      pageSize: 2,
    );

    expect(
      snapshot.observations.map((observation) => observation.id),
      [
        'connection-record',
        'automatic-record',
        'manual-record',
        'startup-record',
      ],
    );
    expect(
      snapshot.observations.map((observation) => observation.network).toSet(),
      {'tcp'},
    );
    expect(
      snapshot.observations
          .map((observation) => observation.provenance?.producerKind)
          .toSet(),
      {
        'connection_monitor',
        'automatic_probe',
        'manual_probe',
        'startup_self_test',
      },
    );
    expect(snapshot.coverage.isExactOwnerSnapshot, isTrue);
    expect(snapshot.coverage.returnedCount, 4);
    expect(snapshot.coverage.sourceTotal, 7);
    expect(snapshot.coverage.matchedRetainedTotal, 4);
    expect(snapshot.coverage.pageCount, 2);
    expect(snapshot.coverage.snapshotStateVersion, _viewVersion(42));
    expect(snapshot.coverage.retentionSaturated, isTrue);
    expect(snapshot.coverage.retentionSaturationKnown, isTrue);
    expect(snapshot.coverage.exactOwnerRetainedWindowComplete, isTrue);
    expect(snapshot.coverage.supportsHealthyConclusion, isFalse);
  });

  test('OP127 accepts an empty exact-owner terminal snapshot', () async {
    final ownerProto = _runtimeObservationOwnerProto();
    final owner = controlV1RuntimeEvidenceOwnerView(ownerProto);
    final host = _FakeControlV1Host(
      listRuntimeObservationsResponse: (request, pageIndex) {
        expect(pageIndex, 0);
        expect(
          request.whichPage(),
          control.ListRuntimeObservationsRequest_Page.start,
        );
        return _runtimeObservationPage(
          owner: ownerProto,
          observations: const [],
          sourceTotal: 5,
          matchedTotal: 0,
        );
      },
    );

    final snapshot =
        await _runtimeObservationTestClient(host).getRuntimeObservationSnapshot(
      owner,
      minimumStateVersion: _viewVersion(41),
      pageSize: 4,
    );

    expect(snapshot.observations, isEmpty);
    expect(snapshot.coverage.returnedCount, 0);
    expect(snapshot.coverage.sourceTotal, 5);
    expect(snapshot.coverage.matchedRetainedTotal, 0);
    expect(snapshot.coverage.pageCount, 1);
    expect(snapshot.coverage.supportsHealthyConclusion, isTrue);
  });

  test('OP127 rejects owner or frozen metadata drift between pages', () async {
    final ownerProto = _runtimeObservationOwnerProto();
    final owner = controlV1RuntimeEvidenceOwnerView(ownerProto);
    final first = _runtimeObservationPage(
      owner: ownerProto,
      observations: [
        _runtimeObservationRecord(
          owner: ownerProto,
          id: 'drift-first',
          observedAt: 20,
          producerKind: reads.RuntimeEvidenceProducerKind
              .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
          producerIdentity: 1,
        ),
      ],
      sourceTotal: 4,
      matchedTotal: 2,
      nextPageToken: _runtimeObservationPageToken(1),
    );
    final driftCases = <(
      String,
      String,
      void Function(control.ListRuntimeObservationsResponse)
    )>[
      (
        'owner',
        'runtime observation page metadata is inconsistent',
        (page) {
          page.owner = page.owner.clone()..tunnelSession.revision = Int64(99);
        },
      ),
      (
        'StateVersion',
        'runtime observation snapshot changed between pages',
        (page) => page.stateVersion.generation = Int64(42),
      ),
      (
        'snapshot identity',
        'runtime observation snapshot changed between pages',
        (page) => page.snapshotId = _runtimeObservationSnapshotId('b'),
      ),
      (
        'snapshot time',
        'runtime observation snapshot changed between pages',
        (page) => page.snapshotUnixMs = Int64(_now + 1),
      ),
      (
        'source total',
        'runtime observation snapshot changed between pages',
        (page) => page.sourceTotal = 5,
      ),
      (
        'matched total',
        'runtime observation snapshot changed between pages',
        (page) => page.matchedTotal = 3,
      ),
      (
        'retention saturation',
        'runtime observation snapshot changed between pages',
        (page) => page.sourceRetentionSaturated = true,
      ),
    ];

    for (final (name, message, mutate) in driftCases) {
      final second = _runtimeObservationPage(
        owner: ownerProto,
        observations: [
          _runtimeObservationRecord(
            owner: ownerProto,
            id: 'drift-second',
            observedAt: 10,
            producerKind: reads.RuntimeEvidenceProducerKind
                .RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE,
            producerIdentity: 2,
          ),
        ],
        sourceTotal: 4,
        matchedTotal: 2,
      );
      mutate(second);
      final host = _FakeControlV1Host(
        listRuntimeObservationsResponse: (_, pageIndex) =>
            pageIndex == 0 ? first.clone() : second,
      );

      await expectLater(
        _runtimeObservationTestClient(host).getRuntimeObservationSnapshot(
          owner,
          minimumStateVersion: _viewVersion(41),
          pageSize: 1,
        ),
        throwsA(
          isA<NetPilotControlV1Exception>()
              .having((error) => error.message, 'message', message),
        ),
        reason: name,
      );
    }
  });

  test('OP127 rejects a duplicate evidence identity across pages', () async {
    final ownerProto = _runtimeObservationOwnerProto();
    final owner = controlV1RuntimeEvidenceOwnerView(ownerProto);
    final duplicate = _runtimeObservationRecord(
      owner: ownerProto,
      id: 'duplicate',
      observedAt: 20,
      producerKind: reads.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
      producerIdentity: 1,
    );
    final host = _FakeControlV1Host(
      listRuntimeObservationsResponse: (_, pageIndex) => pageIndex == 0
          ? _runtimeObservationPage(
              owner: ownerProto,
              observations: [duplicate],
              sourceTotal: 2,
              matchedTotal: 2,
              nextPageToken: _runtimeObservationPageToken(1),
            )
          : _runtimeObservationPage(
              owner: ownerProto,
              observations: [
                duplicate.clone()..observedUnixSeconds = Int64(19),
              ],
              sourceTotal: 2,
              matchedTotal: 2,
            ),
    );

    await expectLater(
      _runtimeObservationTestClient(host).getRuntimeObservationSnapshot(
        owner,
        minimumStateVersion: _viewVersion(41),
        pageSize: 1,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          'runtime observation snapshot contains duplicate records',
        ),
      ),
    );
  });

  test('OP127 orders producer generations numerically and rejects 10 before 2',
      () async {
    final ownerProto = _runtimeObservationOwnerProto();
    final owner = controlV1RuntimeEvidenceOwnerView(ownerProto);
    reads.RuntimeObservation record(int generation) =>
        _runtimeObservationRecord(
          owner: ownerProto,
          id: 'generation-order',
          observedAt: 20,
          producerKind: reads.RuntimeEvidenceProducerKind
              .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
          producerIdentity: 1,
          producerGeneration: generation,
        );

    final orderedHost = _FakeControlV1Host(
      listRuntimeObservationsResponse: (_, __) => _runtimeObservationPage(
        owner: ownerProto,
        observations: [record(2), record(10)],
        sourceTotal: 2,
        matchedTotal: 2,
      ),
    );
    final ordered = await _runtimeObservationTestClient(orderedHost)
        .getRuntimeObservationSnapshot(
      owner,
      minimumStateVersion: _viewVersion(41),
      pageSize: 2,
    );
    expect(
      ordered.observations
          .map((observation) => observation.provenance?.producerGeneration),
      [2, 10],
    );

    final unorderedHost = _FakeControlV1Host(
      listRuntimeObservationsResponse: (_, __) => _runtimeObservationPage(
        owner: ownerProto,
        observations: [record(10), record(2)],
        sourceTotal: 2,
        matchedTotal: 2,
      ),
    );
    await expectLater(
      _runtimeObservationTestClient(unorderedHost)
          .getRuntimeObservationSnapshot(
        owner,
        minimumStateVersion: _viewVersion(41),
        pageSize: 2,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          'runtime observation snapshot ordering is inconsistent',
        ),
      ),
    );
  });

  test('OP127 rejects empty continuations token cycles and early termination',
      () async {
    final ownerProto = _runtimeObservationOwnerProto();
    final owner = controlV1RuntimeEvidenceOwnerView(ownerProto);
    final cases = <(
      String,
      String,
      control.ListRuntimeObservationsResponse Function(int)
    )>[
      (
        'empty continuation',
        'runtime observation continuation is invalid or cyclic',
        (_) => _runtimeObservationPage(
              owner: ownerProto,
              observations: const [],
              sourceTotal: 1,
              matchedTotal: 1,
              nextPageToken: _runtimeObservationPageToken(1),
            ),
      ),
      (
        'cyclic token',
        'runtime observation continuation is invalid or cyclic',
        (pageIndex) => _runtimeObservationPage(
              owner: ownerProto,
              observations: [
                _runtimeObservationRecord(
                  owner: ownerProto,
                  id: 'cycle-$pageIndex',
                  observedAt: 20 - pageIndex,
                  producerKind: reads.RuntimeEvidenceProducerKind
                      .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
                  producerIdentity: pageIndex + 1,
                ),
              ],
              sourceTotal: 3,
              matchedTotal: 3,
              nextPageToken: _runtimeObservationPageToken(1),
            ),
      ),
      (
        'early termination',
        'runtime observation snapshot ended before its declared total',
        (_) => _runtimeObservationPage(
              owner: ownerProto,
              observations: [
                _runtimeObservationRecord(
                  owner: ownerProto,
                  id: 'ended-early',
                  observedAt: 20,
                  producerKind: reads.RuntimeEvidenceProducerKind
                      .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
                  producerIdentity: 1,
                ),
              ],
              sourceTotal: 2,
              matchedTotal: 2,
            ),
      ),
    ];

    for (final (name, message, response) in cases) {
      final host = _FakeControlV1Host(
        listRuntimeObservationsResponse: (_, pageIndex) => response(pageIndex),
      );
      await expectLater(
        _runtimeObservationTestClient(host).getRuntimeObservationSnapshot(
          owner,
          minimumStateVersion: _viewVersion(41),
          pageSize: 1,
        ),
        throwsA(
          isA<NetPilotControlV1Exception>()
              .having((error) => error.message, 'message', message),
        ),
        reason: name,
      );
    }
  });

  test('OP127 stops before requesting a sixty-fifth page', () async {
    final ownerProto = _runtimeObservationOwnerProto();
    final owner = controlV1RuntimeEvidenceOwnerView(ownerProto);
    final host = _FakeControlV1Host(
      listRuntimeObservationsResponse: (_, pageIndex) =>
          _runtimeObservationPage(
        owner: ownerProto,
        observations: [
          _runtimeObservationRecord(
            owner: ownerProto,
            id: 'bounded-$pageIndex',
            observedAt: 1000 - pageIndex,
            producerKind: reads.RuntimeEvidenceProducerKind
                .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
            producerIdentity: pageIndex + 1,
          ),
        ],
        sourceTotal: 65,
        matchedTotal: 65,
        nextPageToken: _runtimeObservationPageToken(pageIndex + 1),
      ),
    );

    await expectLater(
      _runtimeObservationTestClient(host).getRuntimeObservationSnapshot(
        owner,
        minimumStateVersion: _viewVersion(41),
        pageSize: 1,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          'runtime observation pagination exceeded its page bound',
        ),
      ),
    );
    expect(host._runtimeObservationPagesReturned, 64);
    expect(
      host.requests
          .where(
            (request) =>
                request.whichRequest() ==
                    control.RequestEnvelope_Request.execute &&
                request.execute.whichOperation() ==
                    control.ExecuteRequest_Operation.listRuntimeObservations,
          )
          .length,
      64,
    );
  });

  test('OP127 rejects a snapshot below its minimum StateVersion', () async {
    final ownerProto = _runtimeObservationOwnerProto();
    final owner = controlV1RuntimeEvidenceOwnerView(ownerProto);
    final host = _FakeControlV1Host(
      listRuntimeObservationsResponse: (request, pageIndex) {
        expect(pageIndex, 0);
        expect(request.start.minimumStateVersion, _protoVersion(41));
        return _runtimeObservationPage(
          owner: ownerProto,
          observations: const [],
          sourceTotal: 0,
          matchedTotal: 0,
          stateGeneration: 40,
        );
      },
    );

    await expectLater(
      _runtimeObservationTestClient(host).getRuntimeObservationSnapshot(
        owner,
        minimumStateVersion: _viewVersion(41),
        pageSize: 2,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          'runtime observation page metadata is inconsistent',
        ),
      ),
    );
  });

  test('OP128 drains an exact-owner metric snapshot with frozen metadata',
      () async {
    final ownerProto = _runtimeObservationOwnerProto();
    final owner = controlV1RuntimeEvidenceOwnerView(ownerProto);
    final pages = [
      _runtimeMetricSamplePage(
        owner: ownerProto,
        samples: [
          _runtimeMetricSampleRecord(
            owner: ownerProto,
            id: 'same-id',
            recordedAt: 30,
            producerIdentity: 1,
            producerGeneration: 2,
          ),
          _runtimeMetricSampleRecord(
            owner: ownerProto,
            id: 'same-id',
            recordedAt: 30,
            producerIdentity: 1,
            producerGeneration: 10,
          ),
        ],
        sourceTotal: 5,
        matchedTotal: 3,
        nextPageToken: _runtimeMetricSamplePageToken(1),
        stateGeneration: 42,
        retentionSaturated: true,
      ),
      _runtimeMetricSamplePage(
        owner: ownerProto,
        samples: [
          _runtimeMetricSampleRecord(
            owner: ownerProto,
            id: 'older',
            recordedAt: 20,
            producerIdentity: 2,
          ),
        ],
        sourceTotal: 5,
        matchedTotal: 3,
        stateGeneration: 42,
        retentionSaturated: true,
      ),
    ];
    final host = _FakeControlV1Host(
      listRuntimeMetricSamplesResponse: (request, pageIndex) {
        if (pageIndex == 0) {
          expect(
            request.whichPage(),
            control.ListRuntimeMetricSamplesRequest_Page.start,
          );
          expect(request.start.pageSize, 2);
          expect(request.start.minimumStateVersion, _protoVersion(41));
          expect(
            request.start.owner.writeToBuffer(),
            ownerProto.writeToBuffer(),
          );
        } else {
          expect(
            request.whichPage(),
            control.ListRuntimeMetricSamplesRequest_Page.pageToken,
          );
          expect(request.pageToken, _runtimeMetricSamplePageToken(1));
        }
        return pages[pageIndex];
      },
    );

    final snapshot = await _runtimeObservationTestClient(host)
        .getRuntimeMetricSampleSnapshot(
      owner,
      minimumStateVersion: _viewVersion(41),
      pageSize: 2,
    );

    expect(snapshot.samples.map((sample) => sample.id), [
      'same-id',
      'same-id',
      'older',
    ]);
    expect(
      snapshot.samples.take(2).map(
            (sample) => sample.provenance?.producerGeneration,
          ),
      [2, 10],
    );
    expect(snapshot.coverage.isExactOwnerSnapshot, isTrue);
    expect(snapshot.coverage.returnedCount, 3);
    expect(snapshot.coverage.sourceTotal, 5);
    expect(snapshot.coverage.matchedRetainedTotal, 3);
    expect(snapshot.coverage.pageCount, 2);
    expect(snapshot.coverage.snapshotStateVersion, _viewVersion(42));
    expect(snapshot.coverage.retentionSaturated, isTrue);
    expect(snapshot.coverage.exactOwnerRetainedWindowComplete, isTrue);
  });

  test('OP128 rejects metadata drift foreign owners and duplicates', () async {
    final ownerProto = _runtimeObservationOwnerProto();
    final owner = controlV1RuntimeEvidenceOwnerView(ownerProto);
    final firstSample = _runtimeMetricSampleRecord(
      owner: ownerProto,
      id: 'first',
      recordedAt: 20,
      producerIdentity: 1,
    );
    final first = _runtimeMetricSamplePage(
      owner: ownerProto,
      samples: [firstSample],
      sourceTotal: 2,
      matchedTotal: 2,
      nextPageToken: _runtimeMetricSamplePageToken(1),
    );
    final drift = _runtimeMetricSamplePage(
      owner: ownerProto,
      samples: [
        _runtimeMetricSampleRecord(
          owner: ownerProto,
          id: 'second',
          recordedAt: 10,
          producerIdentity: 2,
        ),
      ],
      sourceTotal: 2,
      matchedTotal: 2,
      snapshotId: _runtimeMetricSampleSnapshotId('b'),
    );
    await expectLater(
      _runtimeObservationTestClient(
        _FakeControlV1Host(
          listRuntimeMetricSamplesResponse: (_, pageIndex) =>
              pageIndex == 0 ? first : drift,
        ),
      ).getRuntimeMetricSampleSnapshot(
        owner,
        minimumStateVersion: _viewVersion(41),
        pageSize: 1,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          'runtime metric-sample snapshot changed between pages',
        ),
      ),
    );

    final foreignOwner = ownerProto.clone()..profileId = 'profile-2';
    await expectLater(
      _runtimeObservationTestClient(
        _FakeControlV1Host(
          listRuntimeMetricSamplesResponse: (_, __) => _runtimeMetricSamplePage(
            owner: ownerProto,
            samples: [
              _runtimeMetricSampleRecord(
                owner: foreignOwner,
                id: 'foreign',
                recordedAt: 10,
                producerIdentity: 2,
              ),
            ],
            sourceTotal: 1,
            matchedTotal: 1,
          ),
        ),
      ).getRuntimeMetricSampleSnapshot(
        owner,
        minimumStateVersion: _viewVersion(41),
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          'runtime metric-sample page contains another owner',
        ),
      ),
    );

    await expectLater(
      _runtimeObservationTestClient(
        _FakeControlV1Host(
          listRuntimeMetricSamplesResponse: (_, pageIndex) => pageIndex == 0
              ? first
              : _runtimeMetricSamplePage(
                  owner: ownerProto,
                  samples: [firstSample.clone()],
                  sourceTotal: 2,
                  matchedTotal: 2,
                ),
        ),
      ).getRuntimeMetricSampleSnapshot(
        owner,
        minimumStateVersion: _viewVersion(41),
        pageSize: 1,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          'runtime metric-sample snapshot contains duplicate records',
        ),
      ),
    );
  });

  test('OP128 rejects numeric-order token and total violations', () async {
    final ownerProto = _runtimeObservationOwnerProto();
    final owner = controlV1RuntimeEvidenceOwnerView(ownerProto);
    reads.MetricSample generation(int value) => _runtimeMetricSampleRecord(
          owner: ownerProto,
          id: 'ordered',
          recordedAt: 20,
          producerIdentity: 1,
          producerGeneration: value,
        );
    final cases = <(
      String,
      String,
      control.ListRuntimeMetricSamplesResponse Function(int)
    )>[
      (
        'numeric generation',
        'runtime metric-sample snapshot ordering is inconsistent',
        (_) => _runtimeMetricSamplePage(
              owner: ownerProto,
              samples: [generation(10), generation(2)],
              sourceTotal: 2,
              matchedTotal: 2,
            ),
      ),
      (
        'empty continuation',
        'runtime metric-sample continuation is invalid or cyclic',
        (_) => _runtimeMetricSamplePage(
              owner: ownerProto,
              samples: const [],
              sourceTotal: 1,
              matchedTotal: 1,
              nextPageToken: _runtimeMetricSamplePageToken(1),
            ),
      ),
      (
        'invalid token',
        'runtime metric-sample continuation is invalid or cyclic',
        (_) => _runtimeMetricSamplePage(
              owner: ownerProto,
              samples: [
                _runtimeMetricSampleRecord(
                  owner: ownerProto,
                  id: 'invalid-token',
                  recordedAt: 20,
                  producerIdentity: 1,
                ),
              ],
              sourceTotal: 2,
              matchedTotal: 2,
              nextPageToken: 'not-a-token',
            ),
      ),
      (
        'early termination',
        'runtime metric-sample snapshot ended before its declared total',
        (_) => _runtimeMetricSamplePage(
              owner: ownerProto,
              samples: [
                _runtimeMetricSampleRecord(
                  owner: ownerProto,
                  id: 'early',
                  recordedAt: 20,
                  producerIdentity: 1,
                ),
              ],
              sourceTotal: 2,
              matchedTotal: 2,
            ),
      ),
    ];

    for (final (name, message, response) in cases) {
      await expectLater(
        _runtimeObservationTestClient(
          _FakeControlV1Host(
            listRuntimeMetricSamplesResponse: (_, pageIndex) =>
                response(pageIndex),
          ),
        ).getRuntimeMetricSampleSnapshot(
          owner,
          minimumStateVersion: _viewVersion(41),
          pageSize: 2,
        ),
        throwsA(
          isA<NetPilotControlV1Exception>().having(
            (error) => error.message,
            'message',
            message,
          ),
        ),
        reason: name,
      );
    }
  });

  test('OP128 stops before requesting a sixty-fifth page', () async {
    final ownerProto = _runtimeObservationOwnerProto();
    final owner = controlV1RuntimeEvidenceOwnerView(ownerProto);
    final host = _FakeControlV1Host(
      listRuntimeMetricSamplesResponse: (_, pageIndex) =>
          _runtimeMetricSamplePage(
        owner: ownerProto,
        samples: [
          _runtimeMetricSampleRecord(
            owner: ownerProto,
            id: 'bounded-$pageIndex',
            recordedAt: 1000 - pageIndex,
            producerIdentity: pageIndex + 1,
          ),
        ],
        sourceTotal: 65,
        matchedTotal: 65,
        nextPageToken: _runtimeMetricSamplePageToken(pageIndex + 1),
      ),
    );

    await expectLater(
      _runtimeObservationTestClient(host).getRuntimeMetricSampleSnapshot(
        owner,
        minimumStateVersion: _viewVersion(41),
        pageSize: 1,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          'runtime metric-sample pagination exceeded its page bound',
        ),
      ),
    );
    expect(host._runtimeMetricSamplePagesReturned, 64);
  });

  test('OP129 drains an exact-profile runtime-change snapshot', () async {
    final pages = [
      _runtimeChangePage(
        changes: [
          _runtimeChangeRecord(id: 'a', createdAt: 30),
          _runtimeChangeRecord(id: 'b', createdAt: 30),
        ],
        sourceTotal: 3,
        nextPageToken: _runtimeChangePageToken(1),
        stateGeneration: 42,
        retentionSaturated: true,
      ),
      _runtimeChangePage(
        changes: [_runtimeChangeRecord(id: 'c', createdAt: 20)],
        sourceTotal: 3,
        stateGeneration: 42,
        retentionSaturated: true,
      ),
    ];
    final host = _FakeControlV1Host(
      listRuntimeChangesResponse: (request, pageIndex) {
        if (pageIndex == 0) {
          expect(
            request.whichPage(),
            control.ListRuntimeChangesRequest_Page.start,
          );
          expect(request.start.profileId, 'profile-1');
          expect(request.start.pageSize, 2);
          expect(request.start.minimumStateVersion, _protoVersion(41));
        } else {
          expect(
            request.whichPage(),
            control.ListRuntimeChangesRequest_Page.pageToken,
          );
          expect(request.pageToken, _runtimeChangePageToken(1));
        }
        return pages[pageIndex];
      },
    );

    final snapshot =
        await _runtimeObservationTestClient(host).getRuntimeChangeSnapshot(
      'profile-1',
      minimumStateVersion: _viewVersion(41),
      pageSize: 2,
    );

    expect(snapshot.changes.map((change) => change.id), ['a', 'b', 'c']);
    expect(
      snapshot.changes.every((change) => change.profileId == 'profile-1'),
      isTrue,
    );
    expect(snapshot.coverage.isExactProfileSnapshot, isTrue);
    expect(snapshot.coverage.returnedCount, 3);
    expect(snapshot.coverage.sourceTotal, 3);
    expect(snapshot.coverage.pageCount, 2);
    expect(snapshot.coverage.snapshotStateVersion, _viewVersion(42));
    expect(snapshot.coverage.retentionSaturated, isTrue);
    expect(snapshot.coverage.exactRetainedWindowComplete, isTrue);
  });

  test('OP129 rejects metadata profile duplicate ordering and token violations',
      () async {
    final first = _runtimeChangePage(
      changes: [_runtimeChangeRecord(id: 'first', createdAt: 20)],
      sourceTotal: 2,
      nextPageToken: _runtimeChangePageToken(1),
    );
    final cases =
        <(String, String, control.ListRuntimeChangesResponse Function(int))>[
      (
        'snapshot drift',
        'runtime-change snapshot changed between pages',
        (pageIndex) => pageIndex == 0
            ? first
            : _runtimeChangePage(
                changes: [_runtimeChangeRecord(id: 'second', createdAt: 10)],
                sourceTotal: 2,
                snapshotId: _runtimeChangeSnapshotId('b'),
              ),
      ),
      (
        'foreign profile',
        'runtime-change page contains another profile',
        (_) => _runtimeChangePage(
              changes: [
                _runtimeChangeRecord(
                  id: 'foreign',
                  createdAt: 10,
                  profileId: 'profile-2',
                ),
              ],
              sourceTotal: 1,
            ),
      ),
      (
        'duplicate',
        'runtime-change snapshot contains duplicate records',
        (pageIndex) => pageIndex == 0
            ? first
            : _runtimeChangePage(
                changes: [_runtimeChangeRecord(id: 'first', createdAt: 10)],
                sourceTotal: 2,
              ),
      ),
      (
        'ordering',
        'runtime-change snapshot ordering is inconsistent',
        (_) => _runtimeChangePage(
              changes: [
                _runtimeChangeRecord(id: 'b', createdAt: 20),
                _runtimeChangeRecord(id: 'a', createdAt: 20),
              ],
              sourceTotal: 2,
            ),
      ),
      (
        'empty continuation',
        'runtime-change continuation is invalid or cyclic',
        (_) => _runtimeChangePage(
              changes: const [],
              sourceTotal: 1,
              nextPageToken: _runtimeChangePageToken(1),
            ),
      ),
      (
        'invalid token',
        'runtime-change continuation is invalid or cyclic',
        (_) => _runtimeChangePage(
              changes: [_runtimeChangeRecord(id: 'token', createdAt: 20)],
              sourceTotal: 2,
              nextPageToken: 'not-a-token',
            ),
      ),
      (
        'early termination',
        'runtime-change snapshot ended before its declared total',
        (_) => _runtimeChangePage(
              changes: [_runtimeChangeRecord(id: 'early', createdAt: 20)],
              sourceTotal: 2,
            ),
      ),
    ];

    for (final (name, message, response) in cases) {
      await expectLater(
        _runtimeObservationTestClient(
          _FakeControlV1Host(
            listRuntimeChangesResponse: (_, pageIndex) => response(pageIndex),
          ),
        ).getRuntimeChangeSnapshot(
          'profile-1',
          minimumStateVersion: _viewVersion(41),
          pageSize: 2,
        ),
        throwsA(
          isA<NetPilotControlV1Exception>().having(
            (error) => error.message,
            'message',
            message,
          ),
        ),
        reason: name,
      );
    }
  });

  test('OP129 stops before requesting a sixty-fifth page', () async {
    final host = _FakeControlV1Host(
      listRuntimeChangesResponse: (_, pageIndex) => _runtimeChangePage(
        changes: [
          _runtimeChangeRecord(
            id: 'bounded-${pageIndex.toString().padLeft(2, '0')}',
            createdAt: 1000 - pageIndex,
          ),
        ],
        sourceTotal: 65,
        nextPageToken: _runtimeChangePageToken(pageIndex + 1),
      ),
    );

    await expectLater(
      _runtimeObservationTestClient(host).getRuntimeChangeSnapshot(
        'profile-1',
        minimumStateVersion: _viewVersion(41),
        pageSize: 1,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          'runtime-change pagination exceeded its page bound',
        ),
      ),
    );
    expect(host._runtimeChangePagesReturned, 64);
  });

  test('mutation profile IDs are strict and command IDs must match the request',
      () async {
    Future<void> expectContractFailure(
      _FakeControlV1Host host,
      Future<ProfileMutationCommit> Function(
        NetPilotControlV1Client client,
      ) operation,
    ) async {
      var sequence = 0;
      final client = testControlV1Client(
        exchange: host.exchange,
        nowMs: () => _now,
        requestId: () => 'profile-id-${++sequence}',
      );
      await expectLater(
        operation(client),
        throwsA(isA<NetPilotMutationPendingException>()),
      );
      expect(
        host.requests.where(
          (request) =>
              request.whichRequest() ==
                  control.RequestEnvelope_Request.execute &&
              request.hasMutationRef(),
        ),
        hasLength(1),
      );
    }

    for (final invalidProfileId in [
      '',
      ' profile-1 ',
      List.filled(257, 'a').join(),
    ]) {
      await expectContractFailure(
        _FakeControlV1Host(saveResponseProfileId: invalidProfileId),
        (client) => client.saveProfile('rules: []', sourceName: 'save.yaml'),
      );
    }
    await expectContractFailure(
      _FakeControlV1Host(saveResponseProfileId: 'other'),
      (client) => client.saveProfile(
        'rules: []',
        sourceName: 'save.yaml',
        profileId: 'profile-1',
        expectedProfileContentSha256: _profileContentSha256,
      ),
    );
    await expectContractFailure(
      _FakeControlV1Host(activateResponseProfileId: 'other'),
      (client) => client.activateProfile('profile-1'),
    );
    await expectContractFailure(
      _FakeControlV1Host(renameResponseProfileId: 'other'),
      (client) => client.renameProfile(
        _profileCatalogMutationOwner(),
        'renamed.yaml',
      ),
    );
    await expectContractFailure(
      _FakeControlV1Host(deleteResponseProfileId: 'other'),
      (client) => client.deleteProfile(_profileCatalogMutationOwner()),
    );
  });

  test('invalid compact result retains the same logical mutation for replay',
      () async {
    final host = _FakeControlV1Host(saveResponseProfileId: ' profile-1 ');
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'invalid-result-${++sequence}',
    );

    late NetPilotMutationHandle pending;
    try {
      await client.saveProfile('rules: []', sourceName: 'invalid.yaml');
      fail('expected the malformed committed result to remain pending');
    } on NetPilotMutationPendingException catch (error) {
      pending = error.handle;
    }
    try {
      await client.saveProfile(
        'rules: []',
        sourceName: 'invalid.yaml',
        resumeHandle: pending,
      );
      fail('expected explicit replay to preserve the malformed outcome');
    } on NetPilotMutationPendingException catch (error) {
      expect(error.handle.logicalId, pending.logicalId);
    }

    final requests = host.requests
        .where(
          (request) =>
              request.whichRequest() ==
                  control.RequestEnvelope_Request.execute &&
              request.execute.whichOperation() ==
                  control.ExecuteRequest_Operation.saveProfile,
        )
        .toList();
    expect(requests, hasLength(2));
    expect(
      requests.map((request) => request.mutationRef.logicalId).toSet(),
      {pending.logicalId},
    );
    expect(host.saveExecutionCount, 1);
  });

  test('negotiation accepts two in-flight requests and rejects three',
      () async {
    final supportedHost = _FakeControlV1Host(maxInFlightRequests: 2);
    final supported = testControlV1Client(
      exchange: supportedHost.exchange,
      nowMs: () => _now,
      requestId: () => 'supported-${supportedHost.requests.length + 1}',
    );
    expect((await supported.loadUiPreferences()).generation, 7);

    final unsafeHost = _FakeControlV1Host(maxInFlightRequests: 3);
    final unsafe = testControlV1Client(
      exchange: unsafeHost.exchange,
      nowMs: () => _now,
      requestId: () => 'unsafe-${unsafeHost.requests.length + 1}',
    );
    await expectLater(
      unsafe.loadUiPreferences(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(unsafeHost.requests, hasLength(1));
    expect(
      unsafeHost.requests.single.whichRequest(),
      control.RequestEnvelope_Request.negotiate,
    );
  });

  test(
      'negotiated execution limit queues FIFO before request deadline creation',
      () async {
    final host = _FakeControlV1Host(maxInFlightRequests: 1);
    final firstStarted = Completer<void>();
    final releaseFirst = Completer<void>();
    var now = _now;
    var sequence = 0;
    var enteredExecutions = 0;
    var activeExecutions = 0;
    var maximumActiveExecutions = 0;

    Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
      final request = control.RequestEnvelope.fromBuffer(bytes);
      if (request.whichRequest() != control.RequestEnvelope_Request.execute) {
        return host.exchange(bytes, timeout);
      }
      enteredExecutions += 1;
      activeExecutions += 1;
      if (activeExecutions > maximumActiveExecutions) {
        maximumActiveExecutions = activeExecutions;
      }
      try {
        if (enteredExecutions == 1) {
          firstStarted.complete();
          await releaseFirst.future;
        }
        return await host.exchange(bytes, timeout);
      } finally {
        activeExecutions -= 1;
      }
    }

    final client = testControlV1Client(
      exchange: exchange,
      nowMs: () => now,
      requestId: () => 'limited-${++sequence}',
    );
    final first = client.loadUiPreferences();
    await firstStarted.future;
    final second = client.getNotificationPermissionStatus();
    await Future<void>.delayed(Duration.zero);

    expect(enteredExecutions, 1);
    now += 4000;
    releaseFirst.complete();
    await Future.wait<Object?>([first, second]);

    expect(maximumActiveExecutions, 1);
    final executeDeadlines = host.requests
        .where(
          (request) =>
              request.whichRequest() == control.RequestEnvelope_Request.execute,
        )
        .map((request) => request.deadlineUnixMs.toInt())
        .toList();
    expect(executeDeadlines, [_now + 5000, _now + 9000]);
  });

  test('queued work stays FIFO before a replay-safe read retries transport',
      () async {
    final host = _FakeControlV1Host(maxInFlightRequests: 1);
    final firstStarted = Completer<void>();
    final failFirst = Completer<void>();
    var sequence = 0;
    var enteredExecutions = 0;
    final operationOrder = <control.ExecuteRequest_Operation>[];

    Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
      final request = control.RequestEnvelope.fromBuffer(bytes);
      if (request.whichRequest() != control.RequestEnvelope_Request.execute) {
        return host.exchange(bytes, timeout);
      }
      enteredExecutions += 1;
      operationOrder.add(request.execute.whichOperation());
      if (enteredExecutions == 1) {
        firstStarted.complete();
        await failFirst.future;
        throw StateError('first transport failed');
      }
      return host.exchange(bytes, timeout);
    }

    final client = testControlV1Client(
      exchange: exchange,
      nowMs: () => _now,
      requestId: () => 'release-${++sequence}',
    );
    final first = client.loadUiPreferences();
    await firstStarted.future;
    final second = client.getNotificationPermissionStatus();
    await Future<void>.delayed(Duration.zero);
    expect(enteredExecutions, 1);

    failFirst.complete();
    final results = await Future.wait<Object?>([first, second]);
    expect((results[0] as UiPreferencesView).generation, 7);
    expect((results[1] as NotificationPermissionView).required, isTrue);
    expect(enteredExecutions, 3);
    expect(
      operationOrder,
      [
        control.ExecuteRequest_Operation.loadUiPreferences,
        control.ExecuteRequest_Operation.getNotificationPermissionStatus,
        control.ExecuteRequest_Operation.loadUiPreferences,
      ],
    );
  });

  test('replay-safe read retries one local transport loss with fresh fences',
      () async {
    final host = _FakeControlV1Host(maxInFlightRequests: 1);
    var now = _now;
    var sequence = 0;
    var readAttempts = 0;

    Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
      final request = control.RequestEnvelope.fromBuffer(bytes);
      final response = await host.exchange(bytes, timeout);
      if (request.whichRequest() == control.RequestEnvelope_Request.execute &&
          request.execute.whichOperation() ==
              control.ExecuteRequest_Operation.loadUiPreferences) {
        readAttempts += 1;
        if (readAttempts == 1) {
          now += 1000;
          throw TimeoutException('first read response was lost');
        }
      }
      return response;
    }

    final client = testControlV1Client(
      exchange: exchange,
      nowMs: () => now,
      requestId: () => 'read-replay-${++sequence}',
    );

    expect((await client.loadUiPreferences()).generation, 7);
    final attempts = host.requests
        .where(
          (request) =>
              request.whichRequest() ==
                  control.RequestEnvelope_Request.execute &&
              request.execute.whichOperation() ==
                  control.ExecuteRequest_Operation.loadUiPreferences,
        )
        .toList();
    expect(attempts, hasLength(2));
    expect(attempts[0].requestId, isNot(attempts[1].requestId));
    expect(attempts.every((request) => !request.hasMutationRef()), isTrue);
    expect(
      attempts.map((request) => request.deadlineUnixMs.toInt()),
      [_now + 5000, _now + 6000],
    );
  });

  test('replay-safe read stops after two local transport losses', () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    var readAttempts = 0;

    Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
      final request = control.RequestEnvelope.fromBuffer(bytes);
      final response = await host.exchange(bytes, timeout);
      if (request.whichRequest() == control.RequestEnvelope_Request.execute &&
          request.execute.whichOperation() ==
              control.ExecuteRequest_Operation.loadUiPreferences) {
        readAttempts += 1;
        throw TimeoutException('read response $readAttempts was lost');
      }
      return response;
    }

    final client = testControlV1Client(
      exchange: exchange,
      nowMs: () => _now,
      requestId: () => 'read-bounded-${++sequence}',
    );

    await expectLater(
      client.loadUiPreferences(),
      throwsA(
        isA<NetPilotControlV1Exception>()
            .having((error) => error.retryable, 'retryable', isTrue)
            .having(
              (error) => error.message,
              'message',
              contains('binary bridge transport failed'),
            ),
      ),
    );
    expect(readAttempts, 2);
    expect(
      host.requests.where(
        (request) =>
            request.whichRequest() == control.RequestEnvelope_Request.execute &&
            request.execute.whichOperation() ==
                control.ExecuteRequest_Operation.loadUiPreferences,
      ),
      hasLength(2),
    );
  });

  test('mutation retries once with a new request ID and the same durable ref',
      () async {
    final host = _FakeControlV1Host(dropSaveResponseCount: 1);
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'retry-${++sequence}',
    );

    final saved = await client.saveProfile(
      'rules: []',
      sourceName: 'retry.yaml',
    );

    expect(saved.profileId, 'profile-1');
    expect(saved.stateVersion, _viewVersion(41));
    final attempts = host.requests
        .where(
          (request) =>
              request.whichRequest() ==
                  control.RequestEnvelope_Request.execute &&
              request.execute.whichOperation() ==
                  control.ExecuteRequest_Operation.saveProfile,
        )
        .toList();
    expect(attempts, hasLength(2));
    expect(attempts[0].requestId, isNot(attempts[1].requestId));
    expect(attempts[0].mutationRef, attempts[1].mutationRef);
    expect(host.saveExecutionCount, 1);
  });

  test('ambiguous mutation is resumed only with its explicit handle', () async {
    final host = _FakeControlV1Host(dropSaveResponseCount: 2);
    var sequence = 0;
    var now = _now;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => now,
      requestId: () => 'pending-${++sequence}',
    );

    late NetPilotMutationHandle pending;
    try {
      await client.saveProfile('rules: []', sourceName: 'pending.yaml');
      fail('expected an ambiguous mutation outcome');
    } on NetPilotMutationPendingException catch (error) {
      pending = error.handle;
      expect(error.retryable, isTrue);
    }

    final queried = await client.queryMutation(pending);
    expect(queried.state, common.MutationState.MUTATION_STATE_COMMITTED);
    expect(queried.handle.logicalId, pending.logicalId);
    expect(queried.stateVersion?.generation, 41);

    now += const Duration(minutes: 11).inMilliseconds;
    final saved = await client.saveProfile(
      'rules: []',
      sourceName: 'pending.yaml',
      resumeHandle: pending,
    );
    expect(saved.profileId, 'profile-1');
    expect(saved.handle.logicalId, pending.logicalId);
    expect(saved.stateVersion, _viewVersion(41));
    final attempts = host.requests
        .where((request) =>
            request.execute.whichOperation() ==
            control.ExecuteRequest_Operation.saveProfile)
        .toList();
    expect(attempts, hasLength(3));
    expect(
      attempts.map((request) => request.mutationRef.logicalId).toSet(),
      {pending.logicalId},
    );
    expect(attempts[0].hasProfileContentLease(), isTrue);
    expect(attempts[1].hasProfileContentLease(), isTrue);
    expect(
      attempts[2].hasProfileContentLease(),
      isFalse,
      reason: 'explicit durable replay must not depend on an expired lease',
    );
    expect(
      now,
      greaterThan(attempts.first.profileContentLease.expiresUnixMs.toInt()),
    );
    expect(
      host._profileContentStates[
          attempts.first.profileContentLease.opaqueToken],
      reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED,
    );
    expect(host.saveExecutionCount, 1);
  });

  test('reserved save resumes without its released and expired original lease',
      () async {
    final host = _FakeControlV1Host(reserveSaveResponseCount: 2);
    var sequence = 0;
    var now = _now;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => now,
      requestId: () => 'reserved-${++sequence}',
    );

    late NetPilotMutationHandle pending;
    try {
      await client.saveProfile('rules: []', sourceName: 'reserved.yaml');
      fail('expected an ambiguous reserved mutation');
    } on NetPilotMutationPendingException catch (error) {
      pending = error.handle;
    }

    now += const Duration(minutes: 11).inMilliseconds;
    final committed = await client.saveProfile(
      'rules: []',
      sourceName: 'reserved.yaml',
      resumeHandle: pending,
    );
    expect(committed.profileId, 'profile-1');
    expect(committed.handle.logicalId, pending.logicalId);
    expect(committed.stateVersion, _viewVersion(41));
    final attempts = host.requests
        .where(
          (request) =>
              request.execute.whichOperation() ==
              control.ExecuteRequest_Operation.saveProfile,
        )
        .toList();
    expect(attempts, hasLength(3));
    expect(
      attempts.map((request) => request.mutationRef.logicalId).toSet(),
      {pending.logicalId},
    );
    expect(
        attempts.take(2).every((request) => request.hasProfileContentLease()),
        isTrue);
    expect(attempts.last.hasProfileContentLease(), isFalse);
    expect(
      now,
      greaterThan(attempts.first.profileContentLease.expiresUnixMs.toInt()),
    );
    expect(
      host._profileContentStates[
          attempts.first.profileContentLease.opaqueToken],
      reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED,
    );
    expect(host.saveExecutionCount, 1);
  });

  test('ordinary same-payload call after ambiguity creates a new intent',
      () async {
    final host = _FakeControlV1Host(dropSaveResponseCount: 2);
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'new-intent-${++sequence}',
    );

    late NetPilotMutationHandle pending;
    try {
      await client.saveProfile('rules: []', sourceName: 'new-intent.yaml');
      fail('expected an ambiguous mutation outcome');
    } on NetPilotMutationPendingException catch (error) {
      pending = error.handle;
    }

    expect(
      (await client.saveProfile(
        'rules: []',
        sourceName: 'new-intent.yaml',
      ))
          .profileId,
      'profile-1',
    );
    final refs = host.requests
        .where((request) =>
            request.execute.whichOperation() ==
            control.ExecuteRequest_Operation.saveProfile)
        .map((request) => request.mutationRef.logicalId)
        .toSet();
    expect(refs, hasLength(2));
    expect(refs, contains(pending.logicalId));
    expect(host.saveExecutionCount, 2);
  });

  test(
      'resume handle must match the exact typed command before mutation replay',
      () async {
    final host = _FakeControlV1Host(dropSaveResponseCount: 2);
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'resume-mismatch-${++sequence}',
    );

    late NetPilotMutationHandle pending;
    try {
      await client.saveProfile('rules: []', sourceName: 'resume.yaml');
      fail('expected an ambiguous mutation outcome');
    } on NetPilotMutationPendingException catch (error) {
      pending = error.handle;
    }
    final mutationRequestsBeforeMismatch =
        host.requests.where((request) => request.hasMutationRef()).length;

    await expectLater(
      client.activateProfile('profile-1', resumeHandle: pending),
      throwsA(
        allOf(
          isA<NetPilotControlV1Exception>(),
          isNot(isA<NetPilotMutationPendingException>()),
        ),
      ),
    );
    await expectLater(
      client.saveProfile(
        'different: true',
        sourceName: 'resume.yaml',
        resumeHandle: pending,
      ),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(
      host.requests.where((request) => request.hasMutationRef()),
      hasLength(mutationRequestsBeforeMismatch),
    );
  });

  test('rejected mutation query requires its compact terminal error', () async {
    Future<NetPilotMutationHandle> pendingHandle(
        _FakeControlV1Host host) async {
      var sequence = 0;
      final client = testControlV1Client(
        exchange: host.exchange,
        nowMs: () => _now,
        requestId: () => 'query-rejected-${++sequence}',
      );
      try {
        await client.saveProfile('rules: []', sourceName: 'rejected.yaml');
      } on NetPilotMutationPendingException catch (error) {
        final status = await client.queryMutation(error.handle);
        expect(
          status.state,
          common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
        );
        return error.handle;
      }
      fail('expected an ambiguous mutation outcome');
    }

    await pendingHandle(
      _FakeControlV1Host(
        dropSaveResponseCount: 2,
        queryMutationState:
            common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      ),
    );

    final invalidHost = _FakeControlV1Host(
      dropSaveResponseCount: 2,
      queryMutationState: common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      omitRejectedTerminalError: true,
    );
    var sequence = 0;
    final invalidClient = testControlV1Client(
      exchange: invalidHost.exchange,
      nowMs: () => _now,
      requestId: () => 'query-invalid-${++sequence}',
    );
    late NetPilotMutationHandle handle;
    try {
      await invalidClient.saveProfile(
        'rules: []',
        sourceName: 'invalid-rejected.yaml',
      );
    } on NetPilotMutationPendingException catch (error) {
      handle = error.handle;
    }
    await expectLater(
      invalidClient.queryMutation(handle),
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    final unexpectedHost = _FakeControlV1Host(
      dropSaveResponseCount: 2,
      includeUnexpectedTerminalError: true,
    );
    sequence = 0;
    final unexpectedClient = testControlV1Client(
      exchange: unexpectedHost.exchange,
      nowMs: () => _now,
      requestId: () => 'query-unexpected-${++sequence}',
    );
    late NetPilotMutationHandle unexpectedHandle;
    try {
      await unexpectedClient.saveProfile(
        'rules: []',
        sourceName: 'unexpected-terminal-error.yaml',
      );
    } on NetPilotMutationPendingException catch (error) {
      unexpectedHandle = error.handle;
    }
    await expectLater(
      unexpectedClient.queryMutation(unexpectedHandle),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('query mutation rejects a receipt for another durable mutation',
      () async {
    final host = _FakeControlV1Host(
      dropSaveResponseCount: 2,
      queryWrongMutationRef: true,
    );
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'query-correlation-${++sequence}',
    );

    late NetPilotMutationHandle pending;
    try {
      await client.saveProfile('rules: []', sourceName: 'correlation.yaml');
      fail('expected an ambiguous mutation outcome');
    } on NetPilotMutationPendingException catch (error) {
      pending = error.handle;
    }

    await expectLater(
      client.queryMutation(pending),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('non-retryable structured mutation error remains a terminal error',
      () async {
    final host = _FakeControlV1Host(nonRetryableSaveErrors: 1);
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'internal-${++sequence}',
    );

    try {
      await client.saveProfile('rules: []', sourceName: 'internal.yaml');
      fail('expected a terminal mutation error');
    } on NetPilotControlV1Exception catch (error) {
      expect(error, isNot(isA<NetPilotMutationPendingException>()));
      expect(error.code, common.ErrorCode.ERROR_CODE_CONFLICT);
      expect(error.retryable, isFalse);
    }

    final saved = await client.saveProfile(
      'rules: []',
      sourceName: 'internal.yaml',
    );
    expect(saved.profileId, 'profile-1');
    final attempts = host.requests
        .where((request) =>
            request.execute.whichOperation() ==
            control.ExecuteRequest_Operation.saveProfile)
        .toList();
    expect(attempts, hasLength(2));
    expect(
      attempts.map((request) => request.mutationRef.logicalId).toSet(),
      hasLength(2),
      reason: 'a new user action must create a new logical mutation',
    );
  });

  test('pre-send input and negotiation failures remain direct errors',
      () async {
    final invalidInputHost = _FakeControlV1Host();
    final invalidInputClient = testControlV1Client(
      exchange: invalidInputHost.exchange,
      nowMs: () => _now,
    );

    await expectLater(
      invalidInputClient.saveProfile('', sourceName: 'invalid.yaml'),
      throwsA(
        allOf(
          isA<NetPilotControlV1Exception>(),
          isNot(isA<NetPilotMutationPendingException>()),
        ),
      ),
    );
    expect(invalidInputHost.requests, isEmpty);

    final negotiationHost = _FakeControlV1Host(staleNegotiationResponses: 1);
    final negotiationClient = testControlV1Client(
      exchange: negotiationHost.exchange,
      nowMs: () => _now,
      requestId: () => 'negotiation-${negotiationHost.requests.length + 1}',
    );

    await expectLater(
      negotiationClient.saveProfile(
        'rules: []',
        sourceName: 'negotiation.yaml',
      ),
      throwsA(
        allOf(
          isA<NetPilotControlV1Exception>(),
          isNot(isA<NetPilotMutationPendingException>()),
        ),
      ),
    );
    expect(negotiationHost.requests, hasLength(1));
    expect(
      negotiationHost.requests.single.whichRequest(),
      control.RequestEnvelope_Request.negotiate,
    );
  });

  test('lists recoverable mutation state with a durable dedupe floor',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'list-mutations-${++sequence}',
    );

    final page = await client.listRecoverableMutations();

    expect(page.mutations, isEmpty);
    expect(page.nextPageToken, isEmpty);
    expect(page.dedupeFloorUnixMs, _now - 1);
  });

  test('lists the internal routing authority adoption receipt', () async {
    const createdAt = _now - 2000;
    const expiresAt = createdAt + 30 * 24 * 60 * 60 * 1000;
    final adoption = common.MutationReceipt(
      ref: common.MutationRef(
        logicalId: 'm1:$createdAt:$expiresAt:13213213213213213213213213213213',
        operation:
            common.Operation.OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY,
        payloadFingerprint:
            'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        createdUnixMs: Int64(createdAt),
        expiresUnixMs: Int64(expiresAt),
      ),
      state: common.MutationState.MUTATION_STATE_COMMITTED,
      stateVersion: _protoVersion(5),
      terminalUnixMs: Int64(_now - 1000),
    );
    final host = _FakeControlV1Host(listMutationReceipts: [adoption]);
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'list-adoption-${++sequence}',
    );

    final page = await client.listRecoverableMutations();

    expect(page.mutations, hasLength(1));
    expect(
      page.mutations.single.handle.operation,
      common.Operation.OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY,
    );
    expect(page.mutations.single.isTerminal, isTrue);
  });

  test('rejects a recovery handle whose logical ID does not bind timestamps',
      () async {
    final host = _FakeControlV1Host();
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
    );
    final handle = NetPilotMutationHandle(
      common.MutationRef(
        logicalId:
            'm1:${_now + 1}:${_now + const Duration(days: 30).inMilliseconds}:11111111111111111111111111111111',
        operation: common.Operation.OPERATION_SAVE_PROFILE,
        payloadFingerprint:
            'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        createdUnixMs: Int64(_now),
        expiresUnixMs: Int64(_now + const Duration(days: 30).inMilliseconds),
      ),
    );

    await expectLater(
      client.queryMutation(handle),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(host.requests, isEmpty);
  });

  test('concurrent identical mutations remain distinct logical intents',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'join-${++sequence}',
    );

    final results = await Future.wait([
      client.saveProfile('rules: []', sourceName: 'join.yaml'),
      client.saveProfile('rules: []', sourceName: 'join.yaml'),
    ]);

    expect(
      results.map((commit) => commit.profileId),
      everyElement('profile-1'),
    );
    final attempts = host.requests.where((request) =>
        request.execute.whichOperation() ==
        control.ExecuteRequest_Operation.saveProfile);
    expect(attempts, hasLength(2));
    expect(
      attempts.map((request) => request.mutationRef.logicalId).toSet(),
      hasLength(2),
    );
    expect(host.saveExecutionCount, 2);
  });

  test('concurrent profile operations never coalesce', () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'distinct-operation-${++sequence}',
    );

    final activate = client.activateProfile('profile-1');
    final delete = client.deleteProfile(_profileCatalogMutationOwner());
    await Future.wait([activate, delete]);

    final requests = host.requests
        .where((request) =>
            request.whichRequest() == control.RequestEnvelope_Request.execute &&
            {
              control.ExecuteRequest_Operation.activateProfile,
              control.ExecuteRequest_Operation.deleteProfile,
            }.contains(request.execute.whichOperation()))
        .toList();
    expect(requests, hasLength(2));
    expect(
      requests.map((request) => request.mutationRef.operation).toSet(),
      {
        common.Operation.OPERATION_ACTIVATE_PROFILE,
        common.Operation.OPERATION_DELETE_PROFILE,
      },
    );
    expect(
      requests.map((request) => request.mutationRef.logicalId).toSet(),
      hasLength(2),
    );
    expect(
      requests.map((request) => request.mutationRef.payloadFingerprint).toSet(),
      hasLength(2),
    );
  });

  test('client platform is injected instead of fixed to Android', () async {
    final host = _FakeControlV1Host(platform: common.Platform.PLATFORM_LINUX);
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      platform: common.Platform.PLATFORM_LINUX,
      nowMs: () => _now,
      requestId: () => 'linux-${++sequence}',
    );

    final preferences = await client.loadUiPreferences();

    expect(preferences.language, 'zh-CN');
    expect(
        host.requests.first.negotiate.platform, common.Platform.PLATFORM_LINUX);
    expect(host.responses.first.negotiate.platform,
        common.Platform.PLATFORM_LINUX);
  });

  test('failed negotiation resets the one-shot future and can be retried',
      () async {
    final host = _FakeControlV1Host(staleNegotiationResponses: 1);
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'failed-${++sequence}',
    );

    await expectLater(
      client.loadUiPreferences(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    final tunnel = await client.getTunnelStatus();

    expect(tunnel.lifecycle.state, TunnelLifecycleStateView.running);
    expect(host.requests, hasLength(3));
    expect(host.requests[0].whichRequest(),
        control.RequestEnvelope_Request.negotiate);
    expect(host.requests[1].whichRequest(),
        control.RequestEnvelope_Request.negotiate);
    expect(host.requests[2].whichRequest(),
        control.RequestEnvelope_Request.execute);
  });

  test('structured errors preserve code origin retryability and violations',
      () async {
    final host = _FakeControlV1Host(failTunnelRead: true);
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'error-${++sequence}',
    );

    try {
      await client.getTunnelStatus();
      fail('expected a structured bridge error');
    } on NetPilotControlV1Exception catch (error) {
      expect(error.code, common.ErrorCode.ERROR_CODE_UNAVAILABLE);
      expect(error.origin, common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST);
      expect(error.retryable, isTrue);
      expect(error.fieldViolations, {'get_tunnel_status': 'temporarily busy'});
    }
    expect(host.requests, hasLength(2),
        reason: 'structured Host errors must not trigger transport replay');
  });

  test('subscription HTTP failures survive the binary Host exchange', () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    var failureType = '';
    const fetch = common.Operation.OPERATION_FETCH_PROFILE_SUBSCRIPTION;
    final client = testControlV1Client(
      exchange: (bytes, timeout) async {
        final request = control.RequestEnvelope.fromBuffer(bytes);
        if (request.hasNegotiate()) {
          final response = control.ResponseEnvelope.fromBuffer(
              await host.exchange(bytes, timeout));
          response.negotiate.operations.add(common.OperationCapability(
              operation: fetch,
              owner: controlV1OperationOwner(fetch),
              enabled: true,
              maxRequestBytes: 64 * 1024,
              maxResponseBytes: 2 * 1024 * 1024));
          return response.writeToBuffer();
        }
        expect(request.execute.hasFetchProfileSubscription(), isTrue);
        final error = common.StructuredError(
            code: common.ErrorCode.ERROR_CODE_UNAVAILABLE,
            origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message: 'subscription download failed');
        error.metadata['subscription_failure_types'] = failureType;
        return host._response(request, error: error).writeToBuffer();
      },
      nowMs: () => _now,
      requestId: () => 'subscription-http-${++sequence}',
    );
    for (final expected in [...SubscriptionHttpFailure.values, null]) {
      failureType = expected?.wireName ?? 'OTHER';
      await expectLater(
          client.dailyUse!.fetchSubscription(
              'https://fixture.test/feed', 'sha256:${'a' * 64}'),
          throwsA(isA<NetPilotControlV1Exception>().having(
              (e) => e.subscriptionHttpFailure, 'HTTP class', expected)));
    }
  });

  test('cancel is queryable but negotiation never claims cancellation support',
      () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'cancel-${++sequence}',
    );

    final disposition = await client.cancel('unknown-target');

    expect(disposition, common.CancelDisposition.CANCEL_DISPOSITION_NOT_FOUND);
    final negotiation = host.responses.first.negotiate;
    expect(negotiation.operations, isNotEmpty);
    expect(negotiation.operations.every((item) => !item.cancellable), isTrue);
    expect(
      negotiation.operations.where((item) => item.enabled).map(
            (item) => item.operation,
          ),
      unorderedEquals(_enabledOperations),
    );
  });

  test('replay-safe read never replays protocol or typed-result failures',
      () async {
    for (final failure in ['wrong-correlation', 'malformed', 'wrong-result']) {
      final host = _FakeControlV1Host();
      var sequence = 0;
      var executeAttempts = 0;

      Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
        final request = control.RequestEnvelope.fromBuffer(bytes);
        final responseBytes = await host.exchange(bytes, timeout);
        if (request.whichRequest() != control.RequestEnvelope_Request.execute) {
          return responseBytes;
        }
        executeAttempts += 1;
        switch (failure) {
          case 'wrong-correlation':
            final response = control.ResponseEnvelope.fromBuffer(responseBytes)
              ..requestId = 'wrong-response-id';
            return Uint8List.fromList(response.writeToBuffer());
          case 'malformed':
            return Uint8List.fromList([0xff]);
          case 'wrong-result':
            final response = control.ResponseEnvelope.fromBuffer(responseBytes)
              ..execute = control.ExecuteResponse(
                getNotificationPermissionStatus:
                    reads.NotificationPermissionStatusResponse(),
              );
            return Uint8List.fromList(response.writeToBuffer());
        }
        throw StateError('unknown failure fixture');
      }

      final client = testControlV1Client(
        exchange: exchange,
        nowMs: () => _now,
        requestId: () => '$failure-${++sequence}',
      );
      await expectLater(
        client.loadUiPreferences(),
        throwsA(isA<NetPilotControlV1Exception>()),
        reason: failure,
      );
      expect(executeAttempts, 1, reason: '$failure must not be replayed');
    }
  });

  test('operation outside the replay-safe read set is never retried', () async {
    final host = _FakeControlV1Host();
    var sequence = 0;
    var importAttempts = 0;

    Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
      final request = control.RequestEnvelope.fromBuffer(bytes);
      final response = await host.exchange(bytes, timeout);
      if (request.whichRequest() == control.RequestEnvelope_Request.execute &&
          request.execute.whichOperation() ==
              control.ExecuteRequest_Operation.importProfile) {
        importAttempts += 1;
        throw TimeoutException('non-whitelisted response was lost');
      }
      return response;
    }

    final client = testControlV1Client(
      exchange: exchange,
      nowMs: () => _now,
      requestId: () => 'non-replay-${++sequence}',
    );
    await expectLater(
      client.importProfile('rules: []', sourceName: 'non-replay.yaml'),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(importAttempts, 1);
  });

  test('success completed exactly at the deadline fails closed', () async {
    final host = _FakeControlV1Host(completeAtDeadline: true);
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'deadline-${host.requests.length + 1}',
    );

    await expectLater(
      client.loadUiPreferences(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    expect(host.requests, hasLength(1));
  });

  test('duplicate injected request IDs fail before a second exchange',
      () async {
    final host = _FakeControlV1Host();
    final client = testControlV1Client(
      exchange: host.exchange,
      nowMs: () => _now,
      requestId: () => 'duplicate-id',
    );

    await expectLater(
      client.loadUiPreferences(),
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    expect(host.requests, hasLength(1));
    expect(
      host.requests.single.whichRequest(),
      control.RequestEnvelope_Request.negotiate,
    );
  });

  test('tunnel adapter maps durable lifecycle and volatile runtime sections',
      () {
    final view = controlV1TunnelStatusView(_tunnelStatus());

    expect(view.lifecycle.state, TunnelLifecycleStateView.running);
    expect(view.lifecycle.profileId, 'profile-1');
    expect(view.lifecycle.hostStateVersion, _hostVersion(17));
    expect(view.lifecycle.sessionCursor?.opaqueId, _tunnelSessionOpaqueId);
    expect(view.lifecycle.sessionCursor?.generation, 9);
    expect(view.lifecycle.sessionCursor?.revision, 2);
    expect(view.lifecycle.sessionCursor?.updatedAt, _now - 1100);
    expect(
      view.lifecycle.artifactApply.state,
      TunnelArtifactApplyStateView.applied,
    );
    expect(
      view.lifecycle.artifactApply.targetCoreStateVersion,
      _viewVersion(12),
    );
    expect(
      view.lifecycle.artifactApply.appliedCoreStateVersion,
      _viewVersion(12),
    );
    expect(
      view.lifecycle.artifactApply.desiredArtifact?.configSha256,
      _desiredArtifactSha256,
    );
    expect(
      view.lifecycle.artifactApply.appliedArtifact,
      view.lifecycle.artifactApply.desiredArtifact,
    );
    expect(view.lifecycle.corruptSnapshot, isNull);

    expect(view.runtime.hostRuntimeActive, isTrue);
    expect(view.runtime.ingressActive, isTrue);
    expect(view.runtime.controlEndpointActive, isTrue);
    expect(view.runtime.nativeOwnerConfirmed, isTrue);
    expect(view.runtime.controlEndpoint?.host, '127.0.0.1');
    expect(view.runtime.controlEndpoint?.port, 39100);
    expect(
      view.runtime.monitor?.connectionState,
      RuntimeMonitorConnectionStateView.connected,
    );
    expect(view.runtime.monitor?.eventCount, 12);
    expect(view.runtime.monitor?.observationReports, 11);
    expect(view.runtime.monitor?.metricSamplesReported, 8);
    expect(view.runtime.monitor?.successfulMetricSamplesSkipped, 7);
    expect(view.runtime.monitor?.droppedEventBatches, 2);
    expect(
      view.runtime.monitor?.adaptiveRoutePlanRefreshState,
      AdaptiveRoutePlanRefreshStateView.ready,
    );
    expect(view.runtime.monitor?.adaptiveRoutePlan?.generation, 12);
    expect(view.runtime.monitor?.adaptiveRoutePlan?.primary?.name, 'AUTO');
    expect(view.runtime.monitor?.adaptiveRoutePlan?.secondary?.type, 'direct');
    expect(view.runtime.monitor?.adaptiveRoutePlanOutcome?.winnerAdapter,
        'DIRECT');
    expect(view.runtime.monitor?.adaptiveRoutePlanOutcome?.hedged, isTrue);
    expect(view.runtime.transition.phase, TunnelTransitionPhaseView.idle);
    expect(view.runtime.events.single.kind,
        TunnelRuntimeEventKindView.lifecycleChanged);
    expect(view.runtime.events.single.lifecycleState,
        TunnelLifecycleStateView.running);
    expect(view.runtime.events.single.detail, 'VPN running');
  });

  test('pending artifact apply retains the previously applied artifact', () {
    final response = _tunnelStatus();
    response.lifecycle.artifactApply = reads.TunnelArtifactApplySnapshot(
      state: reads.TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING,
      targetCoreStateVersion: _protoVersion(13),
      appliedCoreStateVersion: _protoVersion(12),
      appliedArtifact: _protoTunnelArtifact(),
      recoveryRequired: false,
    );

    final apply = controlV1TunnelStatusView(response).lifecycle.artifactApply;

    expect(apply.state, TunnelArtifactApplyStateView.pending);
    expect(apply.targetCoreStateVersion, _viewVersion(13));
    expect(apply.appliedCoreStateVersion, _viewVersion(12));
    expect(apply.appliedArtifact?.sourceStateVersion, _viewVersion(12));
  });

  test('pending reload adapter accepts different same-version artifacts', () {
    final response = _tunnelStatus();
    response.lifecycle.artifactApply = reads.TunnelArtifactApplySnapshot(
      state: reads.TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING,
      targetCoreStateVersion: _protoVersion(12),
      appliedCoreStateVersion: _protoVersion(12),
      desiredArtifact: _protoTunnelArtifact(
        configSha256: List.filled(64, 'd').join(),
        smartRouting: false,
      ),
      appliedArtifact: _protoTunnelArtifact(),
      recoveryRequired: false,
    );

    final apply = controlV1TunnelStatusView(response).lifecycle.artifactApply;

    expect(apply.state, TunnelArtifactApplyStateView.pending);
    expect(apply.targetCoreStateVersion, _viewVersion(12));
    expect(apply.appliedCoreStateVersion, _viewVersion(12));
    expect(apply.desiredArtifact, isNot(apply.appliedArtifact));
    expect(
      apply.desiredArtifact?.sourceStateVersion,
      apply.appliedArtifact?.sourceStateVersion,
    );
  });

  test('pending reload adapter rejects an unchanged same-version artifact', () {
    final response = _tunnelStatus();
    response.lifecycle.artifactApply = reads.TunnelArtifactApplySnapshot(
      state: reads.TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING,
      targetCoreStateVersion: _protoVersion(12),
      appliedCoreStateVersion: _protoVersion(12),
      desiredArtifact: _protoTunnelArtifact(),
      appliedArtifact: _protoTunnelArtifact(),
      recoveryRequired: false,
    );

    expect(
      () => controlV1TunnelStatusView(response),
      throwsA(isA<FormatException>()),
    );
  });

  test('host diagnostics adapter maps OP218 without tunnel-state coupling', () {
    final view = controlV1HostDiagnosticsView(_hostDiagnostics());

    expect(view.observedAt, _now);
    expect(view.app?.applicationId, 'com.example.netpilot');
    expect(view.app?.versionName, '0.1.0');
    expect(view.app?.versionCode, 7);
    expect(view.ui?.currentSession?.lastHeartbeatAt, _now - 25);
    expect(view.ui?.currentSession?.busy, isTrue);
    expect(view.ui?.currentSession?.lifecycle, UiLifecycleStateView.resumed);
    expect(
      view.ui?.currentSession?.tunnelState,
      TunnelLifecycleStateView.running,
    );
    expect(
        view.ui?.currentInput?.lastPointerKind, UiPointerEventKindView.cancel);
    expect(view.ui?.telemetryOwner?.state, UiTelemetryOwnerStateView.open);
    expect(view.ui?.telemetryOwner?.ownerGeneration, 12);
    expect(view.ui?.telemetryOwner?.activeClaimId, 44);
    expect(
      view.ui?.telemetryOwner?.lastTerminal,
      UiTelemetryTerminalKindView.runningDeadlineExceededOutcomeUnknown,
    );
    expect(view.ui?.telemetryOwner?.runningTimeoutCount, 2);
    expect(view.ui?.telemetryOwner?.laneRotationCount, 3);
    expect(view.ui?.telemetryOwner?.isHealthy, isFalse);
    expect(view.android?.os?.label, 'Android 15 / SDK 35');
    expect(view.android?.device?.label, 'Google Pixel 9');
    expect(
      view.android?.batteryOptimization,
      AndroidBatteryOptimizationStateView.exempt,
    );
    expect(view.android?.mainLooper?.stallCount, 2);
    expect(view.android?.recentApplicationExits.single.reason, 'low_memory');
    expect(
        view.android?.recentApplicationExits.single.description, 'low memory');
    expect(view.android?.vpnDataPlane?.tunOpen, isTrue);
    expect(view.android?.vpnDataPlane?.owningAppRoutedInsideVpn, isTrue);
    expect(view.android?.vpnDataPlane?.networkReady, isTrue);
    expect(view.android?.vpnDataPlane?.systemDnsPublished, isTrue);
    expect(
      view.android?.vpnDataPlane?.publishedSystemDnsServers,
      ['223.5.5.5', '1.1.1.1'],
    );
    expect(view.android?.vpnDataPlane?.socketProtectorAttached, isTrue);
    expect(view.android?.vpnDataPlane?.protectAttemptCount, 8);
    expect(view.android?.vpnDataPlane?.protectFailureCount, 0);
    final exactRoute = view.android?.vpnDataPlane?.exactPhysicalRoute;
    expect(exactRoute, isNotNull);
    expect(exactRoute?.serviceGeneration, 7);
    expect(exactRoute?.tunGeneration, 11);
    expect(exactRoute?.monitorGeneration, 13);
    expect(exactRoute?.transactionStateRevision, 17);
    expect(exactRoute?.networkRevision, 19);
    expect(exactRoute?.commitRevision, 23);
    expect(exactRoute?.routeGateGeneration, 29);
    expect(exactRoute?.networkHandle, 101);
    expect(exactRoute?.dnsServers, ['223.5.5.5', '1.1.1.1']);
    expect(exactRoute?.running, isTrue);
    expect(exactRoute?.ready, isFalse);
    expect(exactRoute?.cleanupPending, isTrue);
    expect(exactRoute?.coordinatorPhase, 'cleanup_pending');
    expect(exactRoute?.failureStage, 'clear');
    expect(exactRoute?.failureKind, 'IllegalStateException');
    expect(exactRoute?.failureDetail, 'route cleanup pending');
    expect(exactRoute?.sessionGeneration, 31);
    expect(exactRoute?.sessionRevision, 37);
    expect(exactRoute?.exactOwnerConsistent, isTrue);
    expect(exactRoute?.exactTunGenerationConsistent, isTrue);
    expect(exactRoute?.readyInvariantsSatisfied, isFalse);
    expect(exactRoute?.routeAttemptCount, 13);
    expect(exactRoute?.routeSuccessCount, 8);
    expect(exactRoute?.protectRejectedCount, 1);
    expect(exactRoute?.bindFailureCount, 1);
    expect(exactRoute?.staleLeaseRejectedCount, 2);
    expect(exactRoute?.invalidFdRejectedCount, 1);
    final serviceBinding = view.android?.vpnDataPlane?.serviceBinding;
    expect(serviceBinding?.servicePresent, isTrue);
    expect(serviceBinding?.serviceGeneration, 7);
    expect(serviceBinding?.resourceRevision, 10);
    expect(serviceBinding?.resourceRouteAtomic, isTrue);
    expect(serviceBinding?.capturedAt, _now - 5);
    expect(serviceBinding?.tunnelSession?.opaqueId, _tunnelSessionOpaqueId);
    expect(serviceBinding?.tunnelSession?.generation, 31);
    expect(serviceBinding?.tunnelSession?.revision, 37);
    expect(view.collectionIssues.single.section, HostDiagnosticSectionView.ui);
  });

  test('host diagnostics adapter keeps absent exact route evidence absent', () {
    final response = _hostDiagnostics();
    response.diagnostics.android.vpnDataPlane
      ..clearExactPhysicalRoute()
      ..clearServiceBinding();

    final view = controlV1HostDiagnosticsView(response);

    expect(view.android?.vpnDataPlane, isNotNull);
    expect(view.android?.vpnDataPlane?.exactPhysicalRoute, isNull);
  });

  test('host diagnostics adapter rejects atomic binding without metadata', () {
    final response = _hostDiagnostics();
    response.diagnostics.android.vpnDataPlane.serviceBinding
        .clearCapturedUnixMs();

    expect(
      () => controlV1HostDiagnosticsView(response),
      throwsA(isA<FormatException>()),
    );
  });

  test('host diagnostics adapter rejects no-Service owner evidence', () {
    final response = _hostDiagnostics();
    response.diagnostics.android.vpnDataPlane.serviceBinding =
        reads.AndroidVpnServiceDiagnosticsBinding(
      servicePresent: false,
      resourceRouteAtomic: true,
      capturedUnixMs: Int64(_now - 5),
    );

    expect(
      () => controlV1HostDiagnosticsView(response),
      throwsA(isA<FormatException>()),
    );
  });

  test('host diagnostics adapter keeps uncollected typed sections absent', () {
    final view = controlV1HostDiagnosticsView(
      reads.HostDiagnosticsResponse(
        diagnostics: reads.HostDiagnosticsSnapshot(),
      ),
    );

    expect(view.app, isNull);
    expect(view.ui, isNull);
    expect(view.platform, isNull);
    expect(view.observedAt, isNull);
    expect(view.collectionIssues, isEmpty);
    expect(view.hasDiagnostics, isFalse);
  });

  test('host diagnostics adapter requires its typed snapshot', () {
    expect(
      () => controlV1HostDiagnosticsView(reads.HostDiagnosticsResponse()),
      throwsA(isA<FormatException>()),
    );
  });

  test('host diagnostics adapter rejects an unspecified typed enum', () {
    final response = _hostDiagnostics();
    response.diagnostics.android.batteryOptimization = reads
        .AndroidBatteryOptimizationState
        .ANDROID_BATTERY_OPTIMIZATION_STATE_UNSPECIFIED;

    expect(
      () => controlV1HostDiagnosticsView(response),
      throwsA(isA<FormatException>()),
    );
  });

  test('host diagnostics adapter rejects an owner without typed identity', () {
    final response = _hostDiagnostics();
    response.diagnostics.ui.telemetryOwner
      ..clearState()
      ..clearOwnerGeneration();

    expect(
      () => controlV1HostDiagnosticsView(response),
      throwsA(isA<FormatException>()),
    );
  });

  test('tunnel adapter rejects an unknown lifecycle enum on the wire', () {
    final response = _tunnelStatus();
    response.lifecycle
      ..clearState()
      ..mergeFromBuffer(const [0x08, 0x63]);

    expect(response.lifecycle.hasState(), isFalse);
    expect(
      () => controlV1TunnelStatusView(response),
      throwsA(isA<FormatException>()),
    );
  });

  test('tunnel adapter rejects incomplete lifecycle and runtime sections', () {
    final missingLifecycle = _tunnelStatus()..clearLifecycle();
    final missingRuntime = _tunnelStatus()..clearRuntime();
    final missingSession = _tunnelStatus()..lifecycle.clearSession();
    final missingHostVersion = _tunnelStatus()
      ..lifecycle.clearHostStateVersion();
    final missingArtifactApply = _tunnelStatus()
      ..lifecycle.clearArtifactApply();
    final missingTransition = _tunnelStatus()..runtime.clearTransition();

    for (final response in [
      missingLifecycle,
      missingRuntime,
      missingSession,
      missingHostVersion,
      missingArtifactApply,
      missingTransition,
    ]) {
      expect(
        () => controlV1TunnelStatusView(response),
        throwsA(isA<FormatException>()),
      );
    }
  });

  test('tunnel adapter requires explicit artifact recovery presence', () {
    final response = _tunnelStatus()
      ..lifecycle.artifactApply.clearRecoveryRequired();

    expect(
      () => controlV1TunnelStatusView(response),
      throwsA(isA<FormatException>()),
    );
  });

  test('tunnel adapter requires an exact cursor for a live lifecycle', () {
    final response = _tunnelStatus()
      ..lifecycle.session = reads.TunnelSessionExpectation(absent: true);

    expect(
      () => controlV1TunnelStatusView(response),
      throwsA(isA<FormatException>()),
    );
  });

  test('tunnel adapter maps a corrupt identity as the sole failure authority',
      () {
    final response = _tunnelStatus()
      ..lifecycle.state =
          reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED
      ..lifecycle.session = reads.TunnelSessionExpectation(
        corrupt: reads.CorruptTunnelSnapshot(
          sha256: _corruptSnapshotSha256,
          sizeBytes: Int64(27),
        ),
      )
      ..lifecycle.artifactApply = reads.TunnelArtifactApplySnapshot(
        state: reads
            .TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED,
        recoveryRequired: false,
      )
      ..lifecycle.failure = common.StructuredError(
        code: common.ErrorCode.ERROR_CODE_PERSISTENCE_FAILED,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message: 'durable session snapshot is corrupt',
        retryable: false,
      );

    final view = controlV1TunnelStatusView(response);

    expect(view.lifecycle.sessionCursor, isNull);
    expect(
      view.lifecycle.corruptSnapshot?.sha256,
      _corruptSnapshotSha256,
    );
    expect(view.lifecycle.corruptSnapshot?.sizeBytes, 27);
    expect(view.lifecycle.artifactApply.recoveryRequired, isFalse);
    expect(view.lifecycle.failure?.retryable, isFalse);
  });

  test('tunnel adapter rejects a session expectation with no identity', () {
    final response = _tunnelStatus()
      ..lifecycle.session = reads.TunnelSessionExpectation();

    expect(
      () => controlV1TunnelStatusView(response),
      throwsA(isA<FormatException>()),
    );
  });

  test('tunnel adapter rejects malformed host state versions', () {
    final wrongLineage = _tunnelStatus()
      ..lifecycle.hostStateVersion = reads.HostStateVersion(
        lineage: 's1:11111111111111111111111111111111',
        generation: Int64(17),
      );
    final zeroGeneration = _tunnelStatus()
      ..lifecycle.hostStateVersion = reads.HostStateVersion(
        lineage: _hostStateLineage,
        generation: Int64.ZERO,
      );

    expect(
      () => controlV1TunnelStatusView(wrongLineage),
      throwsA(isA<FormatException>()),
    );
    expect(
      () => controlV1TunnelStatusView(zeroGeneration),
      throwsA(isA<FormatException>()),
    );
  });
}

enum _PreviewProfileArtifactMismatch {
  descriptor,
  base,
  state,
  capability,
  configHash,
}

class _FakeControlV1Host {
  _FakeControlV1Host({
    this.staleNegotiationResponses = 0,
    this.failTunnelRead = false,
    this.completeAtDeadline = false,
    this.dropSaveResponseCount = 0,
    this.reserveSaveResponseCount = 0,
    this.nonRetryableSaveErrors = 0,
    this.platform = common.Platform.PLATFORM_ANDROID,
    this.maxInFlightRequests = 2,
    this.saveResponseProfileId,
    this.activateResponseProfileId,
    this.renameResponseProfileId,
    this.deleteResponseProfileId,
    this.queryWrongMutationRef = false,
    this.queryMutationState = common.MutationState.MUTATION_STATE_COMMITTED,
    this.omitRejectedTerminalError = false,
    this.includeUnexpectedTerminalError = false,
    this.sessionEndReceipt,
    this.activityPendingResponses = 0,
    this.omitTunnelArtifactCapability = false,
    this.tunnelArtifactCapabilityOverride,
    this.mismatchTunnelArtifactResponseCapability = false,
    this.previewProfileArtifactMismatch,
    this.zeroPreviewValidUntilUnixSeconds = false,
    this.listMutationReceipts = const [],
    this.listProfilesResponse,
    this.getProfileDetailResponse,
    this.listRuntimeObservationsResponse,
    this.listRuntimeMetricSamplesResponse,
    this.listRuntimeChangesResponse,
    this.hostSnapshotResponse,
  });

  final int staleNegotiationResponses;
  final bool failTunnelRead;
  final bool completeAtDeadline;
  final int dropSaveResponseCount;
  final int reserveSaveResponseCount;
  final int nonRetryableSaveErrors;
  final common.Platform platform;
  final int maxInFlightRequests;
  final String? saveResponseProfileId;
  final String? activateResponseProfileId;
  final String? renameResponseProfileId;
  final String? deleteResponseProfileId;
  final bool queryWrongMutationRef;
  final common.MutationState queryMutationState;
  final bool omitRejectedTerminalError;
  final bool includeUnexpectedTerminalError;
  final reads.UiTelemetryReceipt? sessionEndReceipt;
  final int activityPendingResponses;
  final bool omitTunnelArtifactCapability;
  final common.TunnelArtifactHostExecutionCapability?
      tunnelArtifactCapabilityOverride;
  final bool mismatchTunnelArtifactResponseCapability;
  final _PreviewProfileArtifactMismatch? previewProfileArtifactMismatch;
  final bool zeroPreviewValidUntilUnixSeconds;
  final List<common.MutationReceipt> listMutationReceipts;
  final reads.ListProfilesResponse Function(reads.ListProfilesRequest request)?
      listProfilesResponse;
  final reads.GetProfileDetailResponse Function(
    reads.GetProfileDetailRequest request,
  )? getProfileDetailResponse;
  final control.ListRuntimeObservationsResponse Function(
    control.ListRuntimeObservationsRequest request,
    int pageIndex,
  )? listRuntimeObservationsResponse;
  final control.ListRuntimeMetricSamplesResponse Function(
    control.ListRuntimeMetricSamplesRequest request,
    int pageIndex,
  )? listRuntimeMetricSamplesResponse;
  final control.ListRuntimeChangesResponse Function(
    control.ListRuntimeChangesRequest request,
    int pageIndex,
  )? listRuntimeChangesResponse;
  final reads.HostSnapshotResponse Function()? hostSnapshotResponse;
  final List<control.RequestEnvelope> requests = [];
  final List<control.ResponseEnvelope> responses = [];
  int _negotiationResponses = 0;
  int _saveResponsesDropped = 0;
  int _saveReservationsDropped = 0;
  int _saveErrorsReturned = 0;
  int _activityPendingReturned = 0;
  int _runtimeObservationPagesReturned = 0;
  int _runtimeMetricSamplePagesReturned = 0;
  int _runtimeChangePagesReturned = 0;
  int saveExecutionCount = 0;
  final Map<String, control.ExecuteResponse> _savedMutationOutcomes = {};
  final Map<String, int> _profileContentBytes = {};
  final Map<String, reads.PutProfileContentState> _profileContentStates = {};

  Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
    final request = control.RequestEnvelope.fromBuffer(bytes);
    final expectedTimeout =
        request.whichRequest() == control.RequestEnvelope_Request.execute &&
                request.execute.whichOperation() ==
                    control.ExecuteRequest_Operation.probePaths
            ? controlV1PathProbeTimeout(
                request.execute.probePaths.timeoutMs,
                request.execute.probePaths.maxPaths,
              )
            : const Duration(seconds: 5);
    expect(timeout, expectedTimeout);
    requests.add(request);
    late final control.ResponseEnvelope response;
    switch (request.whichRequest()) {
      case control.RequestEnvelope_Request.negotiate:
        _negotiationResponses += 1;
        response = _response(
          request,
          negotiate: common.NegotiateResponse(
            selectedProtocolVersion: 1,
            schemaFingerprint:
                _negotiationResponses <= staleNegotiationResponses
                    ? 'sha256:${List.filled(64, '0').join()}'
                    : netPilotSchemaFingerprint,
            platform: platform,
            platformVersion: 'android-test',
            coreVersion: 'core-test',
            diagnosticSchemaVersion: 11,
            features: const [
              'binary_exchange',
              'structured_errors',
              'typed_platform_reads',
              'truthful_cancel_disposition',
            ],
            limits: common.TransportLimits(
              maxRequestBytes: 64 * 1024,
              maxResponseBytes: 2 * 1024 * 1024,
              maxInFlightRequests: maxInFlightRequests,
              defaultDeadlineMs: 5000,
            ),
            operations: _enabledOperations
                .map(
                  (operation) => common.OperationCapability(
                    operation: operation,
                    owner: controlV1OperationOwner(operation),
                    enabled: true,
                    cancellable: false,
                    mutationRefRequired:
                        _durableMutationOperations.contains(operation),
                    maxRequestBytes: 64 * 1024,
                    maxResponseBytes: 2 * 1024 * 1024,
                    tunnelArtifactHostExecutionCapability: {
                              common
                                  .Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
                              common
                                  .Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
                            }.contains(operation) &&
                            !omitTunnelArtifactCapability
                        ? (tunnelArtifactCapabilityOverride ??
                                testTunnelArtifactHostExecutionCapability(
                                  platform: platform,
                                ))
                            .clone()
                        : null,
                  ),
                )
                .toList(),
          ),
        );
        break;
      case control.RequestEnvelope_Request.execute:
        if (failTunnelRead &&
            request.execute.whichOperation() ==
                control.ExecuteRequest_Operation.getTunnelStatus) {
          response = _response(
            request,
            error: common.StructuredError(
              code: common.ErrorCode.ERROR_CODE_UNAVAILABLE,
              origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
              message: 'tunnel status is temporarily unavailable',
              retryable: true,
              fieldViolations: [
                common.FieldViolation(
                  field_1: 'get_tunnel_status',
                  description: 'temporarily busy',
                ),
              ],
            ),
          );
          break;
        }
        if (request.execute.whichOperation() ==
            control.ExecuteRequest_Operation.saveProfile) {
          if (_saveErrorsReturned < nonRetryableSaveErrors) {
            _saveErrorsReturned += 1;
            response = _response(
              request,
              error: common.StructuredError(
                code: common.ErrorCode.ERROR_CODE_CONFLICT,
                origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
                message: 'profile changed since it was loaded',
                retryable: false,
              ),
            );
            break;
          }
          final key = request.mutationRef.logicalId;
          if (_saveReservationsDropped < reserveSaveResponseCount) {
            _saveReservationsDropped += 1;
            throw TimeoutException(
              'simulated lost response after durable reservation',
            );
          }
          final cached = _savedMutationOutcomes[key];
          if (cached != null) {
            if (_saveResponsesDropped < dropSaveResponseCount) {
              _saveResponsesDropped += 1;
              throw TimeoutException('simulated lost mutation response');
            }
            response = _response(request, execute: cached);
            break;
          }
          saveExecutionCount += 1;
          final outcome =
              _executeResponse(request.execute, request.mutationRef);
          _savedMutationOutcomes[key] = outcome;
          if (_saveResponsesDropped < dropSaveResponseCount) {
            _saveResponsesDropped += 1;
            throw TimeoutException('simulated lost mutation response');
          }
          response = _response(request, execute: outcome);
          break;
        }
        response = _response(
          request,
          execute: _executeResponse(
            request.execute,
            request.hasMutationRef() ? request.mutationRef : null,
          ),
        );
        break;
      case control.RequestEnvelope_Request.cancel:
        response = _response(
          request,
          cancel: common.CancelResponse(
            targetRequestId: request.cancel.targetRequestId,
            disposition: common.CancelDisposition.CANCEL_DISPOSITION_NOT_FOUND,
          ),
        );
        break;
      case control.RequestEnvelope_Request.notSet:
        throw StateError('request operation missing');
    }
    responses.add(response);
    return Uint8List.fromList(response.writeToBuffer());
  }

  control.ExecuteResponse _executeResponse(
    control.ExecuteRequest request,
    common.MutationRef? mutationRef,
  ) {
    switch (request.whichOperation()) {
      case control.ExecuteRequest_Operation.loadUiPreferences:
        return control.ExecuteResponse(
          loadUiPreferences: reads.LoadUiPreferencesResponse(
            preferences: reads.UiPreferences(
              languageTag: 'zh-CN',
              smartRouting: false,
              generation: Int64(7),
            ),
          ),
        );
      case control.ExecuteRequest_Operation.getNotificationPermissionStatus:
        return control.ExecuteResponse(
          getNotificationPermissionStatus:
              reads.NotificationPermissionStatusResponse(
            granted: false,
            required: true,
            requested: false,
            permanentlyDenied: true,
          ),
        );
      case control.ExecuteRequest_Operation.ensureNotificationPermission:
        final activity = request.ensureNotificationPermission;
        final ref = activity.whichAction() ==
                reads.EnsureNotificationPermissionRequest_Action.begin
            ? activity.begin.ref
            : activity.query.ref;
        if (_activityPendingReturned < activityPendingResponses) {
          _activityPendingReturned += 1;
          return control.ExecuteResponse(
            ensureNotificationPermission:
                reads.EnsureNotificationPermissionResponse(
              receipt: reads.ActivityRequestReceipt(
                ref: ref.clone(),
                state:
                    reads.ActivityRequestState.ACTIVITY_REQUEST_STATE_PENDING,
                replayed: false,
                updatedUnixMs: Int64(_now),
              ),
            ),
          );
        }
        return control.ExecuteResponse(
          ensureNotificationPermission:
              reads.EnsureNotificationPermissionResponse(
            receipt: _completedActivityReceipt(ref),
            completed: reads.NotificationPermissionStatusResponse(
              granted: true,
              required: true,
              requested: false,
              permanentlyDenied: false,
            ),
          ),
        );
      case control.ExecuteRequest_Operation.openAppSettings:
        final activity = request.openAppSettings;
        final begin =
            activity.whichAction() == reads.OpenSettingsRequest_Action.begin;
        final ref = begin ? activity.begin.ref : activity.query.ref;
        final requested = begin
            ? activity.begin.destination
            : reads
                .SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION;
        return control.ExecuteResponse(
          openAppSettings: reads.OpenSettingsResponse(
            receipt: _completedActivityReceipt(ref),
            activity: reads.SettingsActivityStatus(
              requestedDestination: requested,
              launchedDestination: requested,
              requested: true,
              launched: true,
              launchFence: reads.ActivityResumeFence(
                activityGeneration: Int64.ONE,
                resumeSequence: Int64.ONE,
              ),
              resumedFence: reads.ActivityResumeFence(
                activityGeneration: Int64.ONE,
                resumeSequence: Int64(2),
              ),
            ),
            completed: reads.SettingsActivityCompleted(),
          ),
        );
      case control.ExecuteRequest_Operation.getTunnelStatus:
        return control.ExecuteResponse(getTunnelStatus: _tunnelStatus());
      case control.ExecuteRequest_Operation.getHostSnapshot:
        return control.ExecuteResponse(
          getHostSnapshot: hostSnapshotResponse?.call() ?? _hostSnapshot(),
        );
      case control.ExecuteRequest_Operation.getHostDiagnostics:
        return control.ExecuteResponse(
          getHostDiagnostics: _hostDiagnostics(),
        );
      case control.ExecuteRequest_Operation.getRuntimeConfig:
        return control.ExecuteResponse(
          getRuntimeConfig:
              _runtimeConfigResponse(request.getRuntimeConfig.profileId),
        );
      case control.ExecuteRequest_Operation.listRuntimeObservations:
        final responder = listRuntimeObservationsResponse;
        if (responder == null) {
          throw StateError('runtime observation page responder is missing');
        }
        return control.ExecuteResponse(
          listRuntimeObservations: responder(
            request.listRuntimeObservations,
            _runtimeObservationPagesReturned++,
          ),
        );
      case control.ExecuteRequest_Operation.listRuntimeMetricSamples:
        final responder = listRuntimeMetricSamplesResponse;
        if (responder == null) {
          throw StateError('runtime metric-sample page responder is missing');
        }
        return control.ExecuteResponse(
          listRuntimeMetricSamples: responder(
            request.listRuntimeMetricSamples,
            _runtimeMetricSamplePagesReturned++,
          ),
        );
      case control.ExecuteRequest_Operation.listRuntimeChanges:
        final responder = listRuntimeChangesResponse;
        if (responder == null) {
          throw StateError('runtime-change page responder is missing');
        }
        return control.ExecuteResponse(
          listRuntimeChanges: responder(
            request.listRuntimeChanges,
            _runtimeChangePagesReturned++,
          ),
        );
      case control.ExecuteRequest_Operation.probePaths:
        final probe = request.probePaths;
        final expected =
            probe.expected.toLowerCase() == 'auto' ? '204' : probe.expected;
        return control.ExecuteResponse(
          probePaths: reads.ProbePathsResponse(
            profileId: probe.profileId,
            url: probe.url,
            timeoutMs: probe.timeoutMs,
            expected: expected,
            pathSource: reads.PathProbeSource.PATH_PROBE_SOURCE_RUNTIME_POLICY,
            pathCount: 1,
            pathCountTotal: 1,
            maxPaths: probe.maxPaths,
            pathsTruncated: false,
            recordSamples: probe.recordSamples,
            sampleMode: probe.recordSamples
                ? reads.PathProbeSampleMode.PATH_PROBE_SAMPLE_MODE_MANUAL
                : reads.PathProbeSampleMode
                    .PATH_PROBE_SAMPLE_MODE_STARTUP_SELF_TEST,
            samplesRecorded: probe.recordSamples,
            sampleCount: probe.recordSamples ? 1 : 0,
            sampleError: '',
            cacheUpdated: false,
            reloadRequested: false,
            provenance: _pathProbeProvenance(probe),
            results: [
              reads.PathProbeResult(
                path: reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT),
                tag: 'direct',
                elapsedMs: Int64(7),
                ok: true,
                expected: expected,
                statusCode: 200,
                delayMs: Int64(12),
              ),
            ],
          ),
        );
      case control.ExecuteRequest_Operation.prepareTunnelArtifact:
        final responseCapability =
            request.prepareTunnelArtifact.hostExecutionCapability.clone();
        if (mismatchTunnelArtifactResponseCapability) {
          responseCapability.revision += 1;
        }
        return control.ExecuteResponse(
          prepareTunnelArtifact: reads.PrepareTunnelArtifactResponse(
            profileId: request.prepareTunnelArtifact.profileId,
            sourceStateVersion: _protoVersion(41),
            target: reads.TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO,
            configYaml: '{"ok":true}\n',
            configHash:
                'e5f1eb4d806641698a35efe20e098efd20d7d57a9b90ee69079d5bb650920726',
            warnings: const ['preview warning'],
            runtimeRulesApplied: [
              reads.CompiledRuntimeRule(
                source: 'fixed_overlay',
                sourceId: 'overlay-1',
                matchKind: 'DOMAIN',
                matchValue: 'example.com',
                path: reads.PathRef(
                  type: reads.PathType.PATH_TYPE_PROXY_GROUP,
                  name: 'AUTO',
                ),
                reason: 'fixed preview path',
              ),
            ],
            hostExecutionCapability: responseCapability,
            executionSummary: reads.TunnelArtifactExecutionSummary(
              mihomo: reads.MihomoExecutionSummary(
                tunExecutionMode: reads.TunnelArtifactTunExecutionMode
                    .TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD,
                hostAutoRouteEnabled: true,
                hostStrictRouteEnabled: true,
                configTunEnabled: false,
                configAutoRouteEnabled: false,
                configStrictRouteEnabled: false,
                configRouteAutoDetectInterfaceEnabled: false,
                dnsHijackEnabled: true,
                tunStack: 'mixed',
                tunMtu: 9000,
                routeRuleCount: 1,
                proxyCount: 1,
                proxyGroupCount: 1,
                firstMatchRuleTarget: 'AUTO',
              ),
            ),
          ),
        );
      case control.ExecuteRequest_Operation.previewProfileArtifact:
        final preview = request.previewProfileArtifact;
        final descriptor = preview.contentDescriptor.clone();
        final sourceStateVersion = _protoVersion(41);
        final responseCapability = preview.hostExecutionCapability.clone();
        var baseProfileId =
            preview.hasBaseProfileId() ? preview.baseProfileId : null;
        var configHash =
            'e5f1eb4d806641698a35efe20e098efd20d7d57a9b90ee69079d5bb650920726';
        switch (previewProfileArtifactMismatch) {
          case _PreviewProfileArtifactMismatch.descriptor:
            descriptor.contentSha256 = 'sha256:${List.filled(64, '0').join()}';
          case _PreviewProfileArtifactMismatch.base:
            baseProfileId = 'profile-other';
          case _PreviewProfileArtifactMismatch.state:
            sourceStateVersion.generation = Int64(40);
          case _PreviewProfileArtifactMismatch.capability:
            responseCapability.revision += 1;
          case _PreviewProfileArtifactMismatch.configHash:
            configHash = List.filled(64, '0').join();
          case null:
            break;
        }
        final response = reads.PreviewProfileArtifactResponse(
          contentDescriptor: descriptor,
          sourceStateVersion: sourceStateVersion,
          target: reads.TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO,
          configYaml: '{"ok":true}\n',
          configHash: configHash,
          warnings: const ['preview warning'],
          runtimeRulesApplied: [
            reads.CompiledRuntimeRule(
              source: 'fixed_overlay',
              sourceId: 'overlay-1',
              matchKind: 'DOMAIN',
              matchValue: 'example.com',
              path: reads.PathRef(
                type: reads.PathType.PATH_TYPE_PROXY_GROUP,
                name: 'AUTO',
              ),
              reason: 'fixed preview path',
            ),
          ],
          validUntilUnixSeconds: zeroPreviewValidUntilUnixSeconds
              ? null
              : Int64(_now ~/ 1000 + 60),
          hostExecutionCapability: responseCapability,
          executionSummary: reads.TunnelArtifactExecutionSummary(
            mihomo: reads.MihomoExecutionSummary(
              tunExecutionMode: reads.TunnelArtifactTunExecutionMode
                  .TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD,
              hostAutoRouteEnabled: true,
              hostStrictRouteEnabled: true,
              configTunEnabled: false,
              configAutoRouteEnabled: false,
              configStrictRouteEnabled: false,
              configRouteAutoDetectInterfaceEnabled: false,
              dnsHijackEnabled: true,
              tunStack: 'mixed',
              tunMtu: 9000,
              routeRuleCount: 1,
              proxyCount: 1,
              proxyGroupCount: 1,
              firstMatchRuleTarget: 'AUTO',
            ),
          ),
        );
        if (baseProfileId != null) {
          response.baseProfileId = baseProfileId;
        }
        if (preview.expectedPolicySha256.isNotEmpty) {
          response
            ..routingPolicyEvidence = reads.RoutingPolicyEvidence(
              policySha256: preview.expectedPolicySha256,
              mode: reads.RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN,
              builtIn: reads.BuiltInPolicyRef(
                id: 'smart-balanced-v1',
                version: 2,
              ),
              dynamicRulesEnabled: true,
              profileContentSha256: preview.expectedBaseProfileContentSha256,
            )
            ..routingPolicyImpact = reads.RoutingPolicyImpact(
              oldProfileContentSha256: preview.expectedBaseProfileContentSha256,
              newProfileContentSha256: descriptor.contentSha256,
              oldPolicySha256: preview.expectedPolicySha256,
              newPolicySha256: _newPolicySha256,
              compatibility: reads.RoutingPolicyCompatibility
                  .ROUTING_POLICY_COMPATIBILITY_APPLICABLE,
              requiresUserDecision: true,
            );
        }
        return control.ExecuteResponse(
          previewProfileArtifact: response,
        );
      case control.ExecuteRequest_Operation.putProfileContent:
        return control.ExecuteResponse(
          putProfileContent: _putProfileContent(request.putProfileContent),
        );
      case control.ExecuteRequest_Operation.importProfile:
        return control.ExecuteResponse(
          importProfile: reads.ImportProfileResponse(profile: _profile()),
        );
      case control.ExecuteRequest_Operation.saveProfile:
        return control.ExecuteResponse(
          saveProfile: reads.SaveProfileResponse(
            profileId: saveResponseProfileId ?? 'profile-1',
            mutation: _committedMutation(mutationRef!, 41),
          ),
        );
      case control.ExecuteRequest_Operation.listProfiles:
        return control.ExecuteResponse(
          listProfiles: listProfilesResponse?.call(request.listProfiles) ??
              _profileList(),
        );
      case control.ExecuteRequest_Operation.getProfileContent:
        return control.ExecuteResponse(
          getProfileContent: reads.GetProfileContentResponse(
            profileId: request.getProfileContent.profileId,
            contentSha256: _profileContentSha256,
            contentSizeBytes: Int64('proxies: []'.length),
            content: 'proxies: []',
            stateVersion: _protoVersion(41),
          ),
        );
      case control.ExecuteRequest_Operation.getProfileDetail:
        return control.ExecuteResponse(
          getProfileDetail:
              getProfileDetailResponse?.call(request.getProfileDetail) ??
                  reads.GetProfileDetailResponse(
                    profile: _profile(),
                    updatedUnixSeconds: Int64(1735689550),
                    stateVersion: _protoVersion(41),
                  ),
        );
      case control.ExecuteRequest_Operation.activateProfile:
        return control.ExecuteResponse(
          activateProfile: reads.ActivateProfileResponse(
            profileId:
                activateResponseProfileId ?? request.activateProfile.profileId,
            mutation: _committedMutation(mutationRef!, 41),
          ),
        );
      case control.ExecuteRequest_Operation.renameProfile:
        return control.ExecuteResponse(
          renameProfile: reads.RenameProfileResponse(
            profileId:
                renameResponseProfileId ?? request.renameProfile.profileId,
            mutation: _committedMutation(mutationRef!, 41),
          ),
        );
      case control.ExecuteRequest_Operation.deleteProfile:
        return control.ExecuteResponse(
          deleteProfile: reads.DeleteProfileResponse(
            profileId:
                deleteResponseProfileId ?? request.deleteProfile.profileId,
            mutation: _committedMutation(mutationRef!, 42),
          ),
        );
      case control.ExecuteRequest_Operation.upsertRuntimePolicy:
        return control.ExecuteResponse(
          upsertRuntimePolicy: reads.RuntimeMutationResponse(
            profileId: request.upsertRuntimePolicy.profileId,
            mutation: _committedMutation(mutationRef!, 51),
          ),
        );
      case control.ExecuteRequest_Operation.upsertRuleOverlay:
        return control.ExecuteResponse(
          upsertRuleOverlay: reads.RuntimeMutationResponse(
            profileId: request.upsertRuleOverlay.profileId,
            mutation: _committedMutation(mutationRef!, 52),
          ),
        );
      case control.ExecuteRequest_Operation.deleteRuleOverlay:
        return control.ExecuteResponse(
          deleteRuleOverlay: reads.RuntimeMutationResponse(
            profileId: request.deleteRuleOverlay.profileId,
            mutation: _committedMutation(mutationRef!, 53),
          ),
        );
      case control.ExecuteRequest_Operation.clearDecisionCache:
        return control.ExecuteResponse(
          clearDecisionCache: reads.RuntimeMutationResponse(
            profileId: request.clearDecisionCache.profileId,
            mutation: _committedMutation(mutationRef!, 54),
          ),
        );
      case control.ExecuteRequest_Operation.restoreDecisionCache:
        return control.ExecuteResponse(
          restoreDecisionCache: reads.RuntimeMutationResponse(
            profileId: request.restoreDecisionCache.profileId,
            mutation: _committedMutation(mutationRef!, 55),
          ),
        );
      case control.ExecuteRequest_Operation.clearRuntimeDiagnostics:
        return control.ExecuteResponse(
          clearRuntimeDiagnostics: reads.RuntimeMutationResponse(
            profileId: request.clearRuntimeDiagnostics.profileId,
            mutation: _committedMutation(mutationRef!, 56),
          ),
        );
      case control.ExecuteRequest_Operation.reportUiHeartbeat:
        return control.ExecuteResponse(
          reportUiHeartbeat: reads.ReportUiHeartbeatResponse(
            receipt: reads.UiTelemetryReceipt(
              sessionId: request.reportUiHeartbeat.sessionId,
              acceptedSequence: request.reportUiHeartbeat.sequence,
              disposition: reads
                  .UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_ACCEPTED,
              acceptedUnixMs: Int64(_now),
            ),
          ),
        );
      case control.ExecuteRequest_Operation.reportUiSessionEnd:
        final sequence = request.reportUiSessionEnd.sequence;
        return control.ExecuteResponse(
          reportUiSessionEnd: reads.ReportUiSessionEndResponse(
            receipt: sessionEndReceipt?.clone() ??
                reads.UiTelemetryReceipt(
                  sessionId: request.reportUiSessionEnd.sessionId,
                  acceptedSequence: sequence,
                  disposition: reads
                      .UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_ENDED,
                  durableSequence: sequence,
                  endedSequence: sequence,
                  acceptedUnixMs: Int64(_now),
                ),
          ),
        );
      case control.ExecuteRequest_Operation.queryMutation:
        final ref = request.queryMutation.ref;
        final cached = _savedMutationOutcomes[ref.logicalId];
        if (cached == null) {
          return control.ExecuteResponse(
            queryMutation: control.QueryMutationResponse(
              receipt: common.MutationReceipt(
                ref: ref.clone(),
                state: common.MutationState.MUTATION_STATE_NOT_FOUND,
              ),
            ),
          );
        }
        final receiptRef = queryWrongMutationRef
            ? (ref.clone()
              ..logicalId =
                  'm1:${ref.createdUnixMs}:${ref.expiresUnixMs}:22222222222222222222222222222222')
            : ref;
        final query = control.QueryMutationResponse(
          receipt: _terminalMutation(receiptRef, queryMutationState, 41),
        );
        if ((queryMutationState ==
                    common.MutationState.MUTATION_STATE_REJECTED_TERMINAL &&
                !omitRejectedTerminalError) ||
            includeUnexpectedTerminalError) {
          query.terminalError = common.StructuredError(
            code: common.ErrorCode.ERROR_CODE_NOT_FOUND,
            origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
            message: 'profile not found',
            retryable: false,
          );
        }
        return control.ExecuteResponse(queryMutation: query);
      case control.ExecuteRequest_Operation.listMutations:
        return control.ExecuteResponse(
          listMutations: control.ListMutationsResponse(
            mutations: listMutationReceipts
                .map((receipt) => receipt.clone())
                .toList(growable: false),
            dedupeFloorUnixMs: Int64(_now - 1),
            snapshotVersion: _protoVersion(41),
            snapshotUnixMs: Int64(_now),
          ),
        );
      default:
        throw StateError('unexpected operation: ${request.whichOperation()}');
    }
  }

  common.MutationReceipt _committedMutation(
    common.MutationRef ref,
    int generation,
  ) =>
      common.MutationReceipt(
        ref: ref.clone(),
        state: common.MutationState.MUTATION_STATE_COMMITTED,
        stateVersion: _protoVersion(generation),
        terminalUnixMs: Int64(_now + 1),
      );

  reads.PutProfileContentResponse _putProfileContent(
    reads.PutProfileContentRequest request,
  ) {
    final lease = switch (request.whichAction()) {
      reads.PutProfileContentRequest_Action.begin => request.begin.lease,
      reads.PutProfileContentRequest_Action.append => request.append.lease,
      reads.PutProfileContentRequest_Action.query => request.query.lease,
      reads.PutProfileContentRequest_Action.finalize => request.finalize.lease,
      reads.PutProfileContentRequest_Action.release => request.release.lease,
      reads.PutProfileContentRequest_Action.notSet =>
        throw StateError('profile content action missing'),
    };
    final token = lease.opaqueToken;
    switch (request.whichAction()) {
      case reads.PutProfileContentRequest_Action.begin:
        _profileContentBytes.putIfAbsent(token, () => 0);
        _profileContentStates.putIfAbsent(
          token,
          () =>
              reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING,
        );
      case reads.PutProfileContentRequest_Action.append:
        final offset = request.append.offsetBytes.toInt();
        expect(offset, _profileContentBytes[token] ?? 0);
        _profileContentBytes[token] = offset + request.append.chunk.length;
        _profileContentStates[token] =
            reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING;
      case reads.PutProfileContentRequest_Action.query:
        if (!_profileContentBytes.containsKey(token)) {
          throw StateError('profile content lease not found');
        }
      case reads.PutProfileContentRequest_Action.finalize:
        expect(
          _profileContentBytes[token],
          lease.descriptor.contentSizeBytes.toInt(),
        );
        _profileContentStates[token] =
            reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE;
      case reads.PutProfileContentRequest_Action.release:
        _profileContentBytes.putIfAbsent(token, () => 0);
        _profileContentStates[token] =
            reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED;
      case reads.PutProfileContentRequest_Action.notSet:
        throw StateError('profile content action missing');
    }
    return reads.PutProfileContentResponse(
      lease: lease.clone(),
      state: _profileContentStates[token],
      bytesReceived: Int64(_profileContentBytes[token] ?? 0),
      replayed:
          request.whichAction() == reads.PutProfileContentRequest_Action.query,
    );
  }

  reads.ActivityRequestReceipt _completedActivityReceipt(
    reads.ActivityRequestRef ref,
  ) =>
      reads.ActivityRequestReceipt(
        ref: ref.clone(),
        state: reads.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
        replayed: false,
        updatedUnixMs: Int64(_now + 1),
        terminalUnixMs: Int64(_now + 1),
      );

  common.MutationReceipt _terminalMutation(
    common.MutationRef ref,
    common.MutationState state,
    int generation,
  ) =>
      common.MutationReceipt(
        ref: ref.clone(),
        state: state,
        stateVersion: _protoVersion(generation),
        terminalUnixMs: Int64(_now + 1),
      );

  control.ResponseEnvelope _response(
    control.RequestEnvelope request, {
    common.NegotiateResponse? negotiate,
    control.ExecuteResponse? execute,
    common.CancelResponse? cancel,
    common.StructuredError? error,
  }) {
    return control.ResponseEnvelope(
      protocolVersion: 1,
      schemaFingerprint: netPilotSchemaFingerprint,
      requestId: request.requestId,
      completedUnixMs:
          completeAtDeadline ? request.deadlineUnixMs : Int64(_now + 1),
      negotiate: negotiate,
      execute: execute,
      cancel: cancel,
      error: error,
    );
  }
}

reads.TunnelStatusResponse _tunnelStatus() {
  return reads.TunnelStatusResponse(
    lifecycle: reads.TunnelLifecycleSnapshot(
      state: reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
      session: reads.TunnelSessionExpectation(
        session: reads.TunnelSessionCursor(
          ref: reads.TunnelSessionRef(
            opaqueId: _tunnelSessionOpaqueId,
            generation: Int64(9),
          ),
          revision: Int64(2),
          updatedUnixMs: Int64(_now - 1100),
        ),
      ),
      hostStateVersion: reads.HostStateVersion(
        lineage: _hostStateLineage,
        generation: Int64(17),
      ),
      profileId: 'profile-1',
      artifactApply: reads.TunnelArtifactApplySnapshot(
        state:
            reads.TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED,
        targetCoreStateVersion: _protoVersion(12),
        appliedCoreStateVersion: _protoVersion(12),
        desiredArtifact: _protoTunnelArtifact(),
        appliedArtifact: _protoTunnelArtifact(),
        recoveryRequired: false,
      ),
    ),
    runtime: reads.TunnelRuntimeSnapshot(
      hostRuntimeActive: true,
      ingressActive: true,
      controlEndpointActive: true,
      nativeOwnerConfirmed: true,
      controlEndpoint: reads.TunnelControlEndpoint(
        host: '127.0.0.1',
        port: 39100,
      ),
      monitor: reads.RuntimeMonitorStatus(
        connectionState: reads.RuntimeMonitorConnectionState
            .RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED,
        eventCount: Int64(12),
        observationReports: Int64(11),
        observationsReported: Int64(10),
        metricReports: Int64(9),
        metricSamplesReported: Int64(8),
        successfulMetricSamplesSkipped: Int64(7),
        skippedEventCount: Int64(6),
        probeQueued: Int64(5),
        probeRun: Int64(4),
        reportFailures: Int64(2),
        lastError: 'transient monitor error',
        pendingEventBatches: Int64(1),
        droppedEventBatches: Int64(2),
        adaptiveRoutePlanRefreshState: reads.AdaptiveRoutePlanRefreshState
            .ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_READY,
        adaptiveRoutePlan: reads.AdaptiveRoutePlanStatus(
          installed: true,
          profileId: 'profile-1',
          profileContentSha256:
              'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
          canonicalPolicySha256:
              'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
          networkContextId: 'network:opaque',
          generation: Int64(12),
          planCount: 1,
          droppedPlanCount: 0,
          primary: reads.PathRef(
            type: reads.PathType.PATH_TYPE_PROXY_GROUP,
            name: 'AUTO',
          ),
          secondary: reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT),
          confidenceBps: 8000,
          validUntilUnixMs: Int64(_now + 60000),
          hedgeDelayMs: 350,
          eligibleCandidateCount: 2,
          constraintClass: reads.AdaptiveRouteConstraintClass
              .ADAPTIVE_ROUTE_CONSTRAINT_CLASS_FALLBACK,
          constraintSource: reads.AdaptiveRouteConstraintSource
              .ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_PROFILE_FALLBACK,
          enforcementMode: reads.AdaptiveRoutingEnforcementMode
              .ADAPTIVE_ROUTING_ENFORCEMENT_MODE_ENFORCE,
          reason: reads.AdaptiveRoutePlanReason
              .ADAPTIVE_ROUTE_PLAN_REASON_HIGHEST_WEIGHTED_SCORE,
        ),
        adaptiveRoutePlanOutcome: reads.AdaptiveRoutePlanOutcome(
          generation: Int64(12),
          recommendedAdapter: 'AUTO',
          winnerAdapter: 'DIRECT',
          failedCandidateCount: 1,
          hedged: true,
          observedUnixMs: Int64(_now),
        ),
      ),
      events: [
        reads.TunnelRuntimeEvent(
          kind: reads.TunnelRuntimeEventKind
              .TUNNEL_RUNTIME_EVENT_KIND_LIFECYCLE_CHANGED,
          observedUnixMs: Int64(_now),
          lifecycleState:
              reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
          detail: 'VPN running',
        ),
      ],
      observedUnixMs: Int64(_now),
      activeSinceUnixMs: Int64(_now - 1200),
      activeElapsedMs: Int64(1200),
      transition: reads.TunnelTransitionSnapshot(
        phase: reads.TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_IDLE,
      ),
    ),
  );
}

reads.HostSnapshotResponse _catalogCountSnapshot({
  required int temporary,
  required int persistent,
  required int fixed,
}) {
  final response = _hostSnapshot();
  final old = response.runtime.monitor.adaptiveRoutePlan;
  response.runtime.monitor.adaptiveRoutePlan = reads.AdaptiveRoutePlanStatus(
    installed: true,
    defaultEntryAbsent: true,
    profileId: old.profileId,
    profileContentSha256: old.profileContentSha256,
    canonicalPolicySha256: old.canonicalPolicySha256,
    networkContextId: old.networkContextId,
    generation: old.generation,
    validUntilUnixMs: old.validUntilUnixMs,
    planCount: 4 + temporary + persistent + fixed,
    droppedPlanCount: 0,
    catalogIdentitySha256: 'sha256:${'c' * 64}',
    templateCount: 2,
    targetPlanCount: 1,
    overlayPlanCount: 1,
    temporaryPlanCount: temporary,
    persistentPlanCount: persistent,
    fixedOperationCount: fixed,
    enforcementMode: reads.AdaptiveRoutingEnforcementMode
        .ADAPTIVE_ROUTING_ENFORCEMENT_MODE_ENFORCE,
  );
  return response;
}

reads.HostSnapshotResponse _hostSnapshot() {
  final tunnel = _tunnelStatus();
  const createdUnixMs = _now - 1000;
  return reads.HostSnapshotResponse(
    durable: reads.HostDurableSnapshot(
      hostStateVersion: tunnel.lifecycle.hostStateVersion.clone(),
      preferences: reads.UiPreferences(
        languageTag: 'zh-CN',
        smartRouting: false,
        generation: Int64(7),
      ),
      tunnelLifecycle: tunnel.lifecycle.clone(),
      nonterminalPublicCommands: [
        _hostSnapshotCommand(
          operation: common.Operation.OPERATION_STOP_TUNNEL,
          state: common.MutationState.MUTATION_STATE_RESERVED,
          phase: reads.HostCommandPhase.HOST_COMMAND_PHASE_WAITING_EXTERNAL,
          nonce: 1,
          createdUnixMs: createdUnixMs,
          target: reads.TunnelSessionCursor(
            ref: reads.TunnelSessionRef(
              opaqueId: _tunnelSessionOpaqueId,
              generation: Int64(9),
            ),
            revision: Int64(2),
            updatedUnixMs: Int64(_now - 1100),
          ),
        ),
        _hostSnapshotCommand(
          operation: common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
          state: common.MutationState.MUTATION_STATE_RUNNING,
          phase: reads.HostCommandPhase.HOST_COMMAND_PHASE_DISPATCHED,
          nonce: 2,
          createdUnixMs: createdUnixMs,
        ),
        _hostSnapshotCommand(
          operation: common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
          state: common.MutationState.MUTATION_STATE_UNKNOWN,
          phase: reads.HostCommandPhase.HOST_COMMAND_PHASE_DISPATCHED,
          nonce: 3,
          createdUnixMs: createdUnixMs,
        ),
      ],
      dedupeFloorUnixMs: Int64(_now - 2000),
      capturedUnixMs: Int64(_now),
    ),
    runtime: tunnel.runtime.clone(),
  );
}

reads.HostCommandReceipt _hostSnapshotCommand({
  required common.Operation operation,
  required common.MutationState state,
  required reads.HostCommandPhase phase,
  required int nonce,
  required int createdUnixMs,
  reads.TunnelSessionCursor? target,
}) {
  final expiresUnixMs = createdUnixMs + const Duration(days: 30).inMilliseconds;
  final nonceHex = nonce.toRadixString(16).padLeft(32, '0');
  return reads.HostCommandReceipt(
    ref: common.MutationRef(
      logicalId: 'm1:$createdUnixMs:$expiresUnixMs:$nonceHex',
      operation: operation,
      payloadFingerprint: 'sha256:${nonce.toRadixString(16).padLeft(64, '0')}',
      createdUnixMs: Int64(createdUnixMs),
      expiresUnixMs: Int64(expiresUnixMs),
    ),
    state: state,
    phase: phase,
    replayed: false,
    tunnelSession: target,
    updatedUnixMs: Int64(_now - 900),
    hostStateVersion: reads.HostStateVersion(
      lineage: _hostStateLineage,
      generation: Int64(17),
    ),
  );
}

reads.TunnelArtifactIdentity _protoTunnelArtifact({
  String configSha256 = _desiredArtifactSha256,
  bool smartRouting = true,
}) =>
    reads.TunnelArtifactIdentity(
      configSha256: configSha256,
      sourceStateVersion: _protoVersion(12),
      smartRouting: smartRouting,
    );

reads.RuntimeEvidenceProvenance _pathProbeProvenance(
  reads.ProbePathsRequest request,
) =>
    reads.RuntimeEvidenceProvenance(
      profileId: request.profileId,
      tunnelSession: reads.TunnelSessionCursor(
        ref: reads.TunnelSessionRef(
          opaqueId: _tunnelSessionOpaqueId,
          generation: Int64(9),
        ),
        revision: Int64(2),
        updatedUnixMs: Int64(_now - 1100),
      ),
      tunnelArtifact: _protoTunnelArtifact(),
      producer: reads.RuntimeEvidenceProducerRef(
        opaqueId: request.recordSamples
            ? 'mp1:dddddddddddddddddddddddddddddddd'
            : 'sp1:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee',
        generation: Int64.ONE,
        kind: request.recordSamples
            ? reads.RuntimeEvidenceProducerKind
                .RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE
            : reads.RuntimeEvidenceProducerKind
                .RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST,
      ),
    );

reads.HostDiagnosticsResponse _hostDiagnostics() =>
    reads.HostDiagnosticsResponse(
      diagnostics: reads.HostDiagnosticsSnapshot(
        app: reads.HostApplicationDiagnostics(
          applicationId: 'com.example.netpilot',
          versionName: '0.1.0',
          versionCode: Int64(7),
        ),
        ui: reads.UiHostDiagnostics(
          currentSession: reads.UiSessionDiagnostics(
            sessionId: 'session-1',
            sequence: Int64(7),
            startedUnixMs: Int64(_now - 1000),
            lastHeartbeatUnixMs: Int64(_now - 25),
            lastForegroundUnixMs: Int64(_now - 30),
            heartbeatCount: Int64(9),
            lastHeartbeatGapMs: Int64(25),
            maxHeartbeatGapMs: Int64(50),
            lastEventLoopLagMs: Int64(3),
            maxEventLoopLagMs: Int64(5),
            maxForegroundGapMs: Int64(30),
            tabIndex: 2,
            busy: true,
            busyPhase: 'start_tunnel',
            runtimeRefreshInProgress: true,
            startupSelfTestInProgress: false,
            exportDiagnosticsInProgress: false,
            lifecycle: reads.UiLifecycleState.UI_LIFECYCLE_STATE_RESUMED,
            tunnelState:
                reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
            cleanShutdown: false,
          ),
          currentFrames: reads.UiFrameDiagnostics(
            frameCount: Int64(9),
            slowFrameCount: Int64(2),
            frozenFrameCount: Int64(1),
            maxBuildMs: Int64(4),
            maxRasterMs: Int64(6),
            maxTotalMs: Int64(8),
            lastSlowFrameUnixMs: Int64(_now - 20),
          ),
          currentInput: reads.PointerInputDiagnostics(
            pointerDownCount: Int64(3),
            pointerUpCount: Int64(2),
            pointerCancelCount: Int64(1),
            lastPointerDownUnixMs: Int64(_now - 40),
            lastPointerUpUnixMs: Int64(_now - 30),
            lastPointerCancelUnixMs: Int64(_now - 20),
            lastPointerUnixMs: Int64(_now - 20),
            lastPointerKind:
                reads.UiPointerEventKind.UI_POINTER_EVENT_KIND_CANCEL,
            lastPointerAgeMs: Int64(20),
          ),
          watchdog: reads.UiWatchdogDiagnostics(
            stallCount: Int64(1),
            lastStallUnixMs: Int64(_now - 100),
            lastStallAgeMs: Int64(100),
            maxStallAgeMs: Int64(100),
            lastStallSessionId: 'session-1',
            lastStallLifecycle:
                reads.UiLifecycleState.UI_LIFECYCLE_STATE_RESUMED,
            lastStallTunnelState:
                reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
            lastStallBusyPhase: 'start_tunnel',
          ),
          telemetryOwner: reads.UiTelemetryOwnerDiagnostics(
            state: reads.UiTelemetryOwnerState.UI_TELEMETRY_OWNER_STATE_OPEN,
            ownerGeneration: Int64(12),
            activeClaimId: Int64(44),
            lastTerminal: reads.UiTelemetryTerminalKind
                .UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_EXCEEDED_OUTCOME_UNKNOWN,
            acceptedCount: Int64(21),
            rejectedCount: Int64(1),
            startTimeoutCount: Int64(1),
            runningTimeoutCount: Int64(2),
            lateCompletionCount: Int64(1),
            laneRotationCount: Int64(3),
            laneExhaustionCount: Int64(1),
            terminalCallbackErrorCount: Int64(1),
          ),
        ),
        observedUnixMs: Int64(_now),
        collectionIssues: [
          reads.HostDiagnosticCollectionIssue(
            section: reads.HostDiagnosticSection.HOST_DIAGNOSTIC_SECTION_UI,
            code: common.ErrorCode.ERROR_CODE_UNAVAILABLE,
            message: 'previous UI session was not collected',
            retryable: true,
          ),
        ],
        android: reads.AndroidHostDiagnostics(
          os: reads.AndroidOsDiagnostics(sdkInt: 35, release: '15'),
          device: reads.AndroidDeviceDiagnostics(
            manufacturer: 'Google',
            model: 'Pixel 9',
            brand: 'google',
            supportedAbis: const ['arm64-v8a'],
          ),
          batteryOptimization: reads.AndroidBatteryOptimizationState
              .ANDROID_BATTERY_OPTIMIZATION_STATE_EXEMPT,
          mainLooper: reads.AndroidMainLooperDiagnostics(
            sessionStartedUnixMs: Int64(_now - 1000),
            lastPingUnixMs: Int64(_now - 10),
            lastAckUnixMs: Int64(_now - 9),
            pending: false,
            pendingLagMs: Int64.ZERO,
            lastLagMs: Int64(1),
            maxLagMs: Int64(25),
            stallCount: Int64(2),
            lastStallUnixMs: Int64(_now - 500),
            lastStallLagMs: Int64(25),
            lastStallStack: 'main stack',
          ),
          nativeInput: reads.PointerInputDiagnostics(
            pointerDownCount: Int64(3),
            pointerUpCount: Int64(2),
            pointerCancelCount: Int64(1),
            lastPointerKind:
                reads.UiPointerEventKind.UI_POINTER_EVENT_KIND_CANCEL,
          ),
          recentApplicationExits: [
            reads.AndroidApplicationExitInfo(
              reason: 'low_memory',
              reasonCode: 3,
              timestampUnixMs: Int64(_now - 3000),
              importance: 100,
              status: 0,
              pssKb: Int64(2048),
              rssKb: Int64(4096),
              description: 'low memory',
            ),
          ],
          vpnDataPlane: reads.AndroidVpnDataPlaneDiagnostics(
            resourceRevision: Int64(10),
            tunOpen: true,
            networkMonitorRunning: true,
            networkReady: true,
            establishedVpnUnderlayApplied: true,
            systemDnsPublished: true,
            lastAcceptedNetworkRevision: Int64(4),
            publishedSystemDnsServers: const ['223.5.5.5', '1.1.1.1'],
            socketProtectorAttached: true,
            socketProtectorGeneration: Int64(2),
            protectAttemptCount: Int64(8),
            protectSuccessCount: Int64(8),
            protectFailureCount: Int64.ZERO,
            protectWithoutOwnerCount: Int64.ZERO,
            owningAppRoutedInsideVpn: true,
            serviceBinding: reads.AndroidVpnServiceDiagnosticsBinding(
              servicePresent: true,
              serviceGeneration: Int64(7),
              tunnelSession: reads.TunnelSessionCursor(
                ref: reads.TunnelSessionRef(
                  opaqueId: _tunnelSessionOpaqueId,
                  generation: Int64(31),
                ),
                revision: Int64(37),
                updatedUnixMs: Int64(_now - 100),
              ),
              resourceRevision: Int64(10),
              resourceRouteAtomic: true,
              capturedUnixMs: Int64(_now - 5),
            ),
            exactPhysicalRoute: reads.AndroidVpnExactRouteDiagnostics(
              serviceGeneration: Int64(7),
              tunGeneration: Int64(11),
              monitorGeneration: Int64(13),
              transactionStateRevision: Int64(17),
              networkRevision: Int64(19),
              commitRevision: Int64(23),
              routeGateGeneration: Int64(29),
              networkHandle: Int64(101),
              dnsServers: const ['223.5.5.5', '1.1.1.1'],
              running: true,
              ready: false,
              cleanupPending: true,
              coordinatorPhase: 'cleanup_pending',
              failureStage: 'clear',
              failureKind: 'IllegalStateException',
              failureDetail: 'route cleanup pending',
              sessionGeneration: Int64(31),
              sessionRevision: Int64(37),
              exactOwnerConsistent: true,
              exactTunGenerationConsistent: true,
              readyInvariantsSatisfied: false,
              routeAttemptCount: Int64(13),
              routeSuccessCount: Int64(8),
              protectRejectedCount: Int64(1),
              bindFailureCount: Int64(1),
              staleLeaseRejectedCount: Int64(2),
              invalidFdRejectedCount: Int64(1),
            ),
          ),
        ),
      ),
    );

reads.RuntimeConfigResponse _runtimeConfigResponse(String profileId) {
  return reads.RuntimeConfigResponse(
    profileId: profileId,
    stateVersion: _protoVersion(60),
    runtimePolicy: reads.RuntimePolicy(
      profileId: profileId,
      enabled: true,
      candidatePaths: [reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT)],
      strategy: reads.RuntimeStrategy.RUNTIME_STRATEGY_BALANCED,
      logLevel: reads.RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO,
      cacheTtlSeconds: Int64(604800),
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: Int64(524288),
    ),
    availablePaths: [reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT)],
  );
}

reads.Profile _profile() => reads.Profile(
      id: 'profile-1',
      sourceName: 'profile.yaml',
      configHash: 'source-hash',
      engine: 'mihomo',
      nodes: [
        reads.ProfileNode(
          displayName: 'node-a',
          type: 'ss',
          endpointHash: 'redacted',
        ),
      ],
      proxyGroups: [reads.ProfileProxyGroup(name: 'AUTO', type: 'url-test')],
      rules: [
        reads.ProfileRouteRule(
          raw: 'MATCH,DIRECT',
          kind: 'MATCH',
          policy: 'DIRECT',
        ),
      ],
      warnings: const ['demo warning'],
      contentSizeBytes: Int64('proxies: []'.length),
      contentSha256: _profileContentSha256,
    );

ProfileCatalogMutationOwnerView _profileCatalogMutationOwner({
  int catalogGeneration = 41,
  int summaryUpdatedAt = 1735689550,
}) =>
    ProfileCatalogMutationOwnerView(
      catalogStateVersion: _viewVersion(catalogGeneration),
      catalogActiveProfileId: 'profile-1',
      summary: controlV1ProfileSummaryView(
        _summary()..updatedUnixSeconds = Int64(summaryUpdatedAt),
      ),
    );

reads.ProfileCatalogMutationOwner _profileCatalogMutationOwnerProto({
  int catalogGeneration = 41,
  int summaryUpdatedAt = 1735689550,
}) =>
    reads.ProfileCatalogMutationOwner(
      catalogStateVersion: _protoVersion(catalogGeneration),
      catalogActiveProfileId: 'profile-1',
      summary: _summary()..updatedUnixSeconds = Int64(summaryUpdatedAt),
    );

reads.ProfileSummary _summary() => reads.ProfileSummary(
      id: 'profile-1',
      sourceName: 'home.yaml',
      engine: 'mihomo',
      configHash: 'profile-hash',
      importedUnixSeconds: Int64(1735689500),
      updatedUnixSeconds: Int64(1735689550),
      nodeCount: 1,
      proxyGroupCount: 1,
      ruleCount: 1,
      warningCount: 1,
      active: true,
      contentSizeBytes: Int64('proxies: []'.length),
      contentSha256: _profileContentSha256,
    );

reads.ProfileSummary _summaryFor(String profileId, {bool active = false}) {
  final summary = _summary()
    ..id = profileId
    ..sourceName = '$profileId.yaml'
    ..active = active;
  return summary;
}

reads.ListProfilesResponse _profileList() => reads.ListProfilesResponse(
      activeProfileId: 'profile-1',
      profiles: [_summary()],
      stateVersion: _protoVersion(41),
    );

final _enabledOperations = <common.Operation>[
  common.Operation.OPERATION_IMPORT_PROFILE,
  common.Operation.OPERATION_SAVE_PROFILE,
  common.Operation.OPERATION_PUT_PROFILE_CONTENT,
  common.Operation.OPERATION_LIST_PROFILES,
  common.Operation.OPERATION_GET_PROFILE_CONTENT,
  common.Operation.OPERATION_GET_PROFILE_DETAIL,
  common.Operation.OPERATION_LIST_BUILT_IN_POLICIES,
  common.Operation.OPERATION_ACTIVATE_PROFILE,
  common.Operation.OPERATION_RENAME_PROFILE,
  common.Operation.OPERATION_DELETE_PROFILE,
  common.Operation.OPERATION_QUERY_MUTATION,
  common.Operation.OPERATION_LIST_MUTATIONS,
  common.Operation.OPERATION_LOAD_UI_PREFERENCES,
  common.Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS,
  common.Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION,
  common.Operation.OPERATION_OPEN_APP_SETTINGS,
  common.Operation.OPERATION_EXPORT_DIAGNOSTICS,
  common.Operation.OPERATION_PICK_PROFILE_FILE,
  common.Operation.OPERATION_GET_TUNNEL_STATUS,
  common.Operation.OPERATION_GET_HOST_SNAPSHOT,
  common.Operation.OPERATION_GET_HOST_DIAGNOSTICS,
  common.Operation.OPERATION_GET_RUNTIME_CONFIG,
  common.Operation.OPERATION_LIST_RUNTIME_OBSERVATIONS,
  common.Operation.OPERATION_LIST_RUNTIME_METRIC_SAMPLES,
  common.Operation.OPERATION_LIST_RUNTIME_CHANGES,
  common.Operation.OPERATION_PROBE_PATHS,
  common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
  common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
  common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
  common.Operation.OPERATION_UPSERT_RULE_OVERLAY,
  common.Operation.OPERATION_DELETE_RULE_OVERLAY,
  common.Operation.OPERATION_CLEAR_DECISION_CACHE,
  common.Operation.OPERATION_RESTORE_DECISION_CACHE,
  common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
  common.Operation.OPERATION_REPORT_UI_HEARTBEAT,
  common.Operation.OPERATION_REPORT_UI_SESSION_END,
  common.Operation.OPERATION_START_TUNNEL,
  common.Operation.OPERATION_STOP_TUNNEL,
  common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
  common.Operation.OPERATION_QUERY_HOST_COMMAND,
  common.Operation.OPERATION_LIST_HOST_COMMANDS,
];

final _durableMutationOperations = <common.Operation>{
  common.Operation.OPERATION_SAVE_PROFILE,
  common.Operation.OPERATION_ACTIVATE_PROFILE,
  common.Operation.OPERATION_RENAME_PROFILE,
  common.Operation.OPERATION_DELETE_PROFILE,
  common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
  common.Operation.OPERATION_UPSERT_RULE_OVERLAY,
  common.Operation.OPERATION_DELETE_RULE_OVERLAY,
  common.Operation.OPERATION_CLEAR_DECISION_CACHE,
  common.Operation.OPERATION_RESTORE_DECISION_CACHE,
  common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
  common.Operation.OPERATION_START_TUNNEL,
  common.Operation.OPERATION_STOP_TUNNEL,
  common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
};

NetPilotControlV1Client _runtimeObservationTestClient(
  _FakeControlV1Host host,
) {
  var sequence = 0;
  return testControlV1Client(
    exchange: host.exchange,
    nowMs: () => _now,
    requestId: () => 'runtime-observation-${++sequence}',
  );
}

reads.RuntimeEvidenceOwner _runtimeObservationOwnerProto() =>
    reads.RuntimeEvidenceOwner(
      profileId: 'profile-1',
      tunnelSession: reads.TunnelSessionCursor(
        ref: reads.TunnelSessionRef(
          opaqueId: _tunnelSessionOpaqueId,
          generation: Int64(9),
        ),
        revision: Int64(2),
        updatedUnixMs: Int64(_now - 1100),
      ),
      tunnelArtifact: reads.TunnelArtifactIdentity(
        configSha256: _desiredArtifactSha256,
        sourceStateVersion: _protoVersion(41),
        smartRouting: true,
      ),
    );

reads.RuntimeObservation _runtimeObservationRecord({
  required reads.RuntimeEvidenceOwner owner,
  required String id,
  required int observedAt,
  required reads.RuntimeEvidenceProducerKind producerKind,
  required int producerIdentity,
  int producerGeneration = 1,
}) {
  final prefix = switch (producerKind) {
    reads.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR =>
      'rm1',
    reads.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE =>
      'ap1',
    reads.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE =>
      'mp1',
    reads.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST =>
      'sp1',
    _ => throw ArgumentError.value(producerKind, 'producerKind'),
  };
  return reads.RuntimeObservation(
    id: id,
    profileId: owner.profileId,
    state: 'closed',
    network: 'tcp',
    host: '$id.example',
    destination: '203.0.113.1:443',
    rule: 'MATCH',
    outbound: 'DIRECT',
    outboundType: 'direct',
    chain: const ['DIRECT'],
    uploadBytes: Int64(producerIdentity),
    downloadBytes: Int64(producerIdentity + 1),
    createdUnixSeconds: Int64(observedAt),
    observedUnixSeconds: Int64(observedAt),
    closedUnixSeconds: Int64(observedAt),
    suspect: true,
    reason: 'runtime observation paging fixture',
    provenance: reads.RuntimeEvidenceProvenance(
      profileId: owner.profileId,
      tunnelSession: owner.tunnelSession.clone(),
      tunnelArtifact: owner.tunnelArtifact.clone(),
      producer: reads.RuntimeEvidenceProducerRef(
        opaqueId:
            '$prefix:${producerIdentity.toRadixString(16).padLeft(32, '0')}',
        generation: Int64(producerGeneration),
        kind: producerKind,
      ),
    ),
  );
}

control.ListRuntimeObservationsResponse _runtimeObservationPage({
  required reads.RuntimeEvidenceOwner owner,
  required List<reads.RuntimeObservation> observations,
  required int sourceTotal,
  required int matchedTotal,
  String nextPageToken = '',
  int stateGeneration = 41,
  String snapshotId = 'ros1_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
  int snapshotAt = _now,
  bool retentionSaturated = false,
}) =>
    control.ListRuntimeObservationsResponse(
      owner: owner.clone(),
      observations: observations,
      sourceTotal: sourceTotal,
      matchedTotal: matchedTotal,
      nextPageToken: nextPageToken,
      stateVersion: _protoVersion(stateGeneration),
      snapshotId: snapshotId,
      snapshotUnixMs: Int64(snapshotAt),
      sourceRetentionSaturated: retentionSaturated,
    );

String _runtimeObservationPageToken(int page) =>
    'roc1_${page.toRadixString(16).padLeft(32, '0')}';

String _runtimeObservationSnapshotId(String fill) =>
    'ros1_${List.filled(32, fill).join()}';

reads.MetricSample _runtimeMetricSampleRecord({
  required reads.RuntimeEvidenceOwner owner,
  required String id,
  required int recordedAt,
  required int producerIdentity,
  int producerGeneration = 1,
  reads.RuntimeEvidenceProducerKind producerKind = reads
      .RuntimeEvidenceProducerKind
      .RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE,
}) =>
    reads.MetricSample(
      id: id,
      profileId: owner.profileId,
      matchKind: 'domain',
      matchValue: '$id.example',
      path: reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT),
      success: true,
      latencyMs: Int64(12),
      throughputBps: Int64(1024),
      transferBytes: Int64(2048),
      recordedUnixSeconds: Int64(recordedAt),
      provenance: reads.RuntimeEvidenceProvenance(
        profileId: owner.profileId,
        tunnelSession: owner.tunnelSession.clone(),
        tunnelArtifact: owner.tunnelArtifact.clone(),
        producer: reads.RuntimeEvidenceProducerRef(
          opaqueId:
              'ap1:${producerIdentity.toRadixString(16).padLeft(32, '0')}',
          generation: Int64(producerGeneration),
          kind: producerKind,
        ),
      ),
    );

control.ListRuntimeMetricSamplesResponse _runtimeMetricSamplePage({
  required reads.RuntimeEvidenceOwner owner,
  required List<reads.MetricSample> samples,
  required int sourceTotal,
  required int matchedTotal,
  String nextPageToken = '',
  int stateGeneration = 41,
  String snapshotId = 'rms1_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
  int snapshotAt = _now,
  bool retentionSaturated = false,
}) =>
    control.ListRuntimeMetricSamplesResponse(
      owner: owner.clone(),
      samples: samples,
      sourceTotal: sourceTotal,
      matchedTotal: matchedTotal,
      nextPageToken: nextPageToken,
      stateVersion: _protoVersion(stateGeneration),
      snapshotId: snapshotId,
      snapshotUnixMs: Int64(snapshotAt),
      sourceRetentionSaturated: retentionSaturated,
    );

String _runtimeMetricSamplePageToken(int page) =>
    'rmc1_${page.toRadixString(16).padLeft(32, '0')}';

String _runtimeMetricSampleSnapshotId(String fill) =>
    'rms1_${List.filled(32, fill).join()}';

reads.RuntimeChange _runtimeChangeRecord({
  required String id,
  required int createdAt,
  String profileId = 'profile-1',
}) =>
    reads.RuntimeChange(
      id: id,
      profileId: profileId,
      kind: 'runtime_policy',
      action: 'upsert',
      targetId: 'policy-$id',
      summary: 'change $id',
      rollbackAction: 'restore',
      createdUnixSeconds: Int64(createdAt),
    );

control.ListRuntimeChangesResponse _runtimeChangePage({
  required List<reads.RuntimeChange> changes,
  required int sourceTotal,
  String profileId = 'profile-1',
  String nextPageToken = '',
  int stateGeneration = 41,
  String snapshotId = 'rcs1_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
  int snapshotAt = _now,
  bool retentionSaturated = false,
}) =>
    control.ListRuntimeChangesResponse(
      profileId: profileId,
      changes: changes,
      sourceTotal: sourceTotal,
      nextPageToken: nextPageToken,
      stateVersion: _protoVersion(stateGeneration),
      snapshotId: snapshotId,
      snapshotUnixMs: Int64(snapshotAt),
      sourceRetentionSaturated: retentionSaturated,
    );

String _runtimeChangePageToken(int page) =>
    'rcc1_${page.toRadixString(16).padLeft(32, '0')}';

String _runtimeChangeSnapshotId(String fill) =>
    'rcs1_${List.filled(32, fill).join()}';

const _now = 1735689600000;
const _profileContentSha256 =
    'sha256:7cae06b9cd46df1043f0b9043e9e7055998384fc9a69449fd88c517ea13decee';
const _rulesContentSha256 =
    'sha256:00eb8a0ecfecb77c25d7e28890b0a2d479966fd1b88274af09fd5c70b7fc0f71';
const _oldPolicySha256 =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _newPolicySha256 =
    'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
const _hostStateLineage = 'h1:22222222222222222222222222222222';
const _tunnelSessionOpaqueId =
    'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _desiredArtifactSha256 =
    'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
const _corruptSnapshotSha256 =
    'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc';

common.StateVersion _protoVersion(
  int generation, {
  String lineage = 's1:11111111111111111111111111111111',
}) =>
    common.StateVersion(
      lineage: lineage,
      generation: Int64(generation),
    );

CoreStateVersionView _viewVersion(
  int generation, {
  String lineage = 's1:11111111111111111111111111111111',
}) =>
    CoreStateVersionView(lineage: lineage, generation: generation);

HostStateVersionView _hostVersion(int generation) => HostStateVersionView(
      lineage: _hostStateLineage,
      generation: generation,
    );
