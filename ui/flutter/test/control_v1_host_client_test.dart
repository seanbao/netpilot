import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as control;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/models.dart';

import 'support/control_v1_test_support.dart';

void main() {
  test('Start policy null and empty retain the exact legacy fingerprint',
      () async {
    final canonicalLegacy = jsonEncode({
      'expected_host_state_version': {
        'generation': 10,
        'lineage': _hostLineage,
      },
      'expected_tunnel': {'absent': true},
      'profile_id': 'profile-1',
      'smart_routing': false,
    });
    final legacyFingerprint =
        'sha256:${sha256.convert(utf8.encode(canonicalLegacy))}';
    for (final expectation in <String?>[null, '']) {
      final host = _HostControlV1Fake();
      final client = _client(host);
      await client.startTunnel(
        'profile-1',
        smartRouting: false,
        expectedRoutingPolicySha256: expectation,
        expectedTunnel: const TunnelSessionExpectationView.absent(),
        expectedHostStateVersion: _hostVersion(10),
      );
      final request = host.requests.singleWhere((request) =>
          request.whichRequest() == control.RequestEnvelope_Request.execute &&
          request.execute.hasStartTunnel());
      expect(request.execute.startTunnel.hasExpectedRoutingPolicySha256(),
          isFalse);
      expect(request.mutationRef.payloadFingerprint, legacyFingerprint);
    }
  });

  test('Start policy expectation is typed and fingerprint bound', () async {
    final host = _HostControlV1Fake();
    final client = _client(host);
    final policy = 'sha256:${'a' * 64}';
    final first = await client.startTunnel(
      'profile-1',
      smartRouting: false,
      expectedRoutingPolicySha256: policy,
      expectedTunnel: const TunnelSessionExpectationView.absent(),
      expectedHostStateVersion: _hostVersion(10),
    );
    final request = host.requests.singleWhere((request) =>
        request.whichRequest() == control.RequestEnvelope_Request.execute &&
        request.execute.hasStartTunnel());
    final canonical = jsonEncode({
      'expected_host_state_version': {
        'generation': 10,
        'lineage': _hostLineage,
      },
      'expected_routing_policy_sha256': policy,
      'expected_tunnel': {'absent': true},
      'profile_id': 'profile-1',
      'smart_routing': false,
    });
    expect(request.execute.startTunnel.expectedRoutingPolicySha256, policy);
    expect(request.mutationRef.payloadFingerprint,
        'sha256:${sha256.convert(utf8.encode(canonical))}');
    final count = host.requests.length;
    await expectLater(
      client.startTunnel(
        'profile-1',
        smartRouting: false,
        expectedRoutingPolicySha256: 'sha256:${'b' * 64}',
        expectedTunnel: const TunnelSessionExpectationView.absent(),
        expectedHostStateVersion: _hostVersion(10),
        resumeHandle: first.command.handle,
      ),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(host.requests, hasLength(count),
        reason: 'changed payload is not sent');
  });

  for (final invalid in [
    'invalid',
    'sha256:${'A' * 64}',
    ' sha256:${'a' * 64}'
  ]) {
    test('Start rejects malformed policy expectation before dispatch: $invalid',
        () async {
      final host = _HostControlV1Fake();
      await expectLater(
        _client(host).startTunnel(
          'profile-1',
          expectedRoutingPolicySha256: invalid,
          expectedTunnel: const TunnelSessionExpectationView.absent(),
          expectedHostStateVersion: _hostVersion(10),
        ),
        throwsA(isA<NetPilotControlV1Exception>()),
      );
      expect(host.requests, isEmpty);
    });
  }

  test(
      'reserved Host control rejects a feature without enabled recovery capabilities',
      () async {
    final host = _HostControlV1Fake(reservedHostControl: true);
    var sequence = 0;
    Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
      final response = control.ResponseEnvelope.fromBuffer(
          await host.exchange(bytes, timeout));
      if (response.hasNegotiate()) {
        response.negotiate.operations.removeWhere((capability) =>
            capability.operation == common.Operation.OPERATION_STOP_TUNNEL);
      }
      return Uint8List.fromList(response.writeToBuffer());
    }

    final client = testControlV1Client(
        exchange: exchange,
        nowMs: () => _now,
        requestId: () => 'missing-reserved-stop-${++sequence}');
    await expectLater(
        client.loadUiPreferences(), throwsA(isA<NetPilotControlV1Exception>()));
    expect(host.requests, hasLength(1));
  });

  test(
      'reserved authority read queue is bounded before creating another envelope',
      () async {
    final host = _HostControlV1Fake(reservedHostControl: true);
    final entered = Completer<void>();
    final release = Completer<void>();
    var queries = 0;
    var sequence = 0;
    Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
      final request = control.RequestEnvelope.fromBuffer(bytes);
      if (request.hasExecute() &&
          request.execute.whichOperation() ==
              control.ExecuteRequest_Operation.queryHostCommand) {
        queries += 1;
        if (queries == 1) {
          entered.complete();
          await release.future;
        }
      }
      return host.exchange(bytes, timeout);
    }

    final client = testControlV1Client(
        exchange: exchange,
        nowMs: () => _now,
        requestId: () => 'bounded-host-read-${++sequence}');
    final seed = await client.updateUiPreferences(
        languageTag: 'en-US',
        expectedGeneration: 7,
        expectedHostStateVersion: _hostVersion(10));
    final first = client.queryHostCommand(seed.command.handle);
    await entered.future;
    final queued = client.queryHostCommand(seed.command.handle);
    try {
      await Future<void>.delayed(Duration.zero);
      await expectLater(
          client.queryHostCommand(seed.command.handle),
          throwsA(isA<NetPilotControlV1Exception>().having(
              (error) => error.message, 'message', contains('queue is full'))));
      expect(queries, 1);
    } finally {
      release.complete();
      await Future.wait([first, queued]);
    }
    expect(queries, 2);
    expect(
        (await client.queryHostCommand(seed.command.handle)).handle.logicalId,
        seed.command.handle.logicalId);
  });

  for (final reserved in [true, false]) {
    test(
        'Host control reservations preserve reachability and legacy limits ($reserved)',
        () async {
      final host = _HostControlV1Fake(reservedHostControl: reserved);
      final ordinaryEntered = Completer<void>();
      final queryEntered = Completer<void>();
      final releaseOrdinary = Completer<void>();
      final releaseQuery = Completer<void>();
      var ordinaryCount = 0;
      var stopEntered = false;
      var block = false;
      var sequence = 0;
      Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
        final request = control.RequestEnvelope.fromBuffer(bytes);
        if (block && request.hasExecute()) {
          switch (request.execute.whichOperation()) {
            case control.ExecuteRequest_Operation.updateUiPreferences:
              ordinaryCount += 1;
              if (ordinaryCount == 2) ordinaryEntered.complete();
              await releaseOrdinary.future;
            case control.ExecuteRequest_Operation.queryHostCommand:
              queryEntered.complete();
              await releaseQuery.future;
            case control.ExecuteRequest_Operation.stopTunnel:
              stopEntered = true;
            default:
              break;
          }
        }
        return host.exchange(bytes, timeout);
      }

      final client = testControlV1Client(
          exchange: exchange,
          nowMs: () => _now,
          requestId: () => 'reserved-$reserved-${++sequence}');
      Future<UpdateUiPreferencesCommit> update() => client.updateUiPreferences(
          languageTag: 'en-US',
          expectedGeneration: 7,
          expectedHostStateVersion: _hostVersion(10));
      final seed = await update();
      block = true;
      final first = update();
      final second = update();
      await ordinaryEntered.future;
      final query = client.queryHostCommand(seed.command.handle);
      final stop = client.stopTunnel(
          expectedTunnel: _cursor,
          reason: TunnelStopReasonView.user,
          expectedHostStateVersion: _hostVersion(10));
      try {
        if (reserved) {
          await queryEntered.future.timeout(const Duration(seconds: 1));
          final stopped = await stop.timeout(const Duration(seconds: 1));
          expect(stopped.command.targetTunnel, _cursor);
          expect(stopEntered, isTrue);
          expect(releaseOrdinary.isCompleted, isFalse);
          expect(releaseQuery.isCompleted, isFalse);
        } else {
          await Future<void>.delayed(Duration.zero);
          expect(queryEntered.isCompleted, isFalse);
          expect(stopEntered, isFalse);
        }
      } finally {
        releaseOrdinary.complete();
        releaseQuery.complete();
        await Future.wait<Object?>([first, second, stop, query]);
      }
      expect((await query).handle.logicalId, seed.command.handle.logicalId);
    });
  }

  test('five Host mutations carry exact fences and canonical durable refs',
      () async {
    final host = _HostControlV1Fake();
    final client = _client(host);

    final update = await client.updateUiPreferences(
      languageTag: 'en-US',
      expectedGeneration: 7,
      expectedHostStateVersion: _hostVersion(10),
      quickSettingsHintAcknowledged: true,
    );
    final apply = await client.applyTunnelPreferences(
      smartRouting: false,
      expectedPreferencesGeneration: 7,
      expectedTunnel: TunnelSessionExpectationView.session(_cursor),
      expectedHostStateVersion: _hostVersion(10),
    );
    final start = await client.startTunnel(
      'profile-1',
      smartRouting: false,
      expectedTunnel: const TunnelSessionExpectationView.absent(),
      expectedHostStateVersion: _hostVersion(10),
    );
    final stop = await client.stopTunnel(
      expectedTunnel: _cursor,
      reason: TunnelStopReasonView.recovery,
      expectedHostStateVersion: _hostVersion(10),
    );
    final recover = await client.recoverTunnelSession(
      expectedCorruptSnapshot: _corruptSnapshot,
    );

    final mutations = host.requests
        .where((request) =>
            request.whichRequest() == control.RequestEnvelope_Request.execute &&
            request.hasMutationRef())
        .toList(growable: false);
    expect(mutations, hasLength(5));
    expect(
      mutations.map((request) => request.mutationRef.operation),
      [
        common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
        common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
        common.Operation.OPERATION_START_TUNNEL,
        common.Operation.OPERATION_STOP_TUNNEL,
        common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
      ],
    );
    expect(
      mutations.map((request) => request.mutationRef.logicalId).toSet(),
      hasLength(5),
    );
    for (final request in mutations) {
      expect(
        request.mutationRef.logicalId,
        matches(RegExp(
          r'^m1:1735689600000:1738281600000:[0-9a-f]{32}$',
        )),
      );
      expect(
        request.mutationRef.payloadFingerprint,
        matches(RegExp(r'^sha256:[0-9a-f]{64}$')),
      );
    }
    final updateRequest = mutations.first.execute.updateUiPreferences;
    final canonicalUpdate = jsonEncode({
      'expected_generation': 7,
      'expected_host_state_version': {
        'generation': 10,
        'lineage': _hostLineage,
      },
      'language_tag': 'en-US',
      'quick_settings_hint_acknowledged': true,
    });
    expect(
      mutations.first.mutationRef.payloadFingerprint,
      'sha256:${sha256.convert(utf8.encode(canonicalUpdate))}',
    );
    expect(updateRequest.expectedGeneration, Int64(7));
    expect(updateRequest.languageTag, 'en-US');
    expect(updateRequest.hasQuickSettingsHintAcknowledged(), isTrue);
    expect(updateRequest.quickSettingsHintAcknowledged, isTrue);
    expect(updateRequest.expectedHostStateVersion.generation, Int64(10));

    final applyRequest = mutations[1].execute.applyTunnelPreferences;
    expect(applyRequest.hasSmartRouting(), isTrue);
    expect(applyRequest.smartRouting, isFalse);
    expect(applyRequest.expectedTunnel.session.hasRef(), isTrue);
    expect(applyRequest.expectedTunnel.session.ref.opaqueId, _cursor.opaqueId);
    expect(
      applyRequest.expectedPreferencesGeneration,
      Int64(7),
    );
    final startRequest = mutations[2].execute.startTunnel;
    expect(startRequest.profileId, 'profile-1');
    expect(startRequest.hasSmartRouting(), isTrue);
    expect(startRequest.smartRouting, isFalse);
    expect(startRequest.expectedTunnel.hasAbsent(), isTrue);
    expect(startRequest.expectedTunnel.absent, isTrue);
    final stopRequest = mutations[3].execute.stopTunnel;
    expect(stopRequest.expectedTunnel.revision, Int64(_cursor.revision));
    expect(
      stopRequest.reason,
      reads.TunnelStopReason.TUNNEL_STOP_REASON_RECOVERY,
    );
    expect(
      mutations[4].execute.recoverTunnelSession.expectedCorruptSnapshot.sha256,
      _corruptSnapshot.sha256,
    );

    expect(update.preferences.language, 'en-US');
    expect(update.preferences.quickSettingsHintAcknowledged, isTrue);
    expect(update.command.hostStateVersion, _hostVersion(11));
    expect(apply.preferences.smartRouting, isFalse);
    expect(apply.command.targetTunnel, _cursor);
    expect(start.command.state, common.MutationState.MUTATION_STATE_RUNNING);
    expect(stop.command.targetTunnel, _cursor);
    expect(recover.evidence?.snapshot, _corruptSnapshot);
  });

  test('transport timeout queries and replays the same Host command identity',
      () async {
    final host = _HostControlV1Fake(dropFirstMutationResponse: true);
    final client = _client(host);

    final committed = await client.updateUiPreferences(
      languageTag: 'en-US',
      expectedGeneration: 7,
      expectedHostStateVersion: _hostVersion(10),
    );

    final executes = host.requests
        .where((request) =>
            request.whichRequest() == control.RequestEnvelope_Request.execute &&
            request.execute.whichOperation() ==
                control.ExecuteRequest_Operation.updateUiPreferences)
        .toList(growable: false);
    final queries = host.requests
        .where((request) =>
            request.whichRequest() == control.RequestEnvelope_Request.execute &&
            request.execute.whichOperation() ==
                control.ExecuteRequest_Operation.queryHostCommand)
        .toList(growable: false);
    expect(executes, hasLength(2));
    expect(queries, hasLength(1));
    expect(
      executes[0].mutationRef.logicalId,
      executes[1].mutationRef.logicalId,
    );
    expect(
      queries.single.execute.queryHostCommand.ref.logicalId,
      executes[0].mutationRef.logicalId,
    );
    expect(host.sideEffectCount, 1);
    expect(committed.command.replayed, isTrue);
    expect(
        committed.command.handle.logicalId, executes[0].mutationRef.logicalId);
  });

  test(
      'Start replay accepts one exact successor only with the same tunnel witness',
      () async {
    final host = _HostControlV1Fake(
      dropFirstMutationResponse: true,
      advanceStartTargetOnReplay: true,
    );
    final client = _client(host);

    final started = await client.startTunnel(
      'profile-1',
      expectedTunnel: const TunnelSessionExpectationView.absent(),
      expectedHostStateVersion: _hostVersion(10),
    );

    expect(started.command.phase, HostCommandPhaseView.waitingExternal);
    expect(started.command.hostStateVersion, _hostVersion(12));
    expect(started.command.targetTunnel, _startSuccessor);
    expect(started.tunnel.lifecycle.sessionCursor, _startSuccessor);
    expect(host.sideEffectCount, 1);

    final split = _client(
      _HostControlV1Fake(
        dropFirstMutationResponse: true,
        advanceStartTargetOnReplay: true,
        omitStartSuccessorWitness: true,
      ),
    );
    await expectLater(
      split.startTunnel(
        'profile-1',
        expectedTunnel: const TunnelSessionExpectationView.absent(),
        expectedHostStateVersion: _hostVersion(10),
      ),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test(
      'explicit same-ref replay is idempotent and payload conflicts fail early',
      () async {
    final host = _HostControlV1Fake();
    final client = _client(host);
    final first = await client.updateUiPreferences(
      languageTag: 'en-US',
      expectedGeneration: 7,
      expectedHostStateVersion: _hostVersion(10),
    );

    final replay = await client.updateUiPreferences(
      languageTag: 'en-US',
      expectedGeneration: 7,
      expectedHostStateVersion: _hostVersion(10),
      resumeHandle: first.command.handle,
    );
    expect(replay.command.handle.logicalId, first.command.handle.logicalId);
    expect(replay.command.replayed, isTrue);
    expect(host.sideEffectCount, 1);
    final exchangesBeforeConflict = host.requests.length;

    await expectLater(
      client.updateUiPreferences(
        languageTag: 'zh-CN',
        expectedGeneration: 7,
        expectedHostStateVersion: _hostVersion(10),
        resumeHandle: first.command.handle,
      ),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect(host.requests, hasLength(exchangesBeforeConflict));
  });

  test('query and list validate exact refs and one stable Host witness',
      () async {
    final host = _HostControlV1Fake();
    final client = _client(host);
    final update = await client.updateUiPreferences(
      languageTag: 'en-US',
      expectedGeneration: 7,
      expectedHostStateVersion: _hostVersion(10),
    );
    await client.startTunnel(
      'profile-1',
      expectedTunnel: const TunnelSessionExpectationView.absent(),
      expectedHostStateVersion: _hostVersion(10),
    );

    final queried = await client.queryHostCommand(update.command.handle);
    expect(queried.handle.logicalId, update.command.handle.logicalId);
    expect(queried.replayed, isFalse);
    final page = await client.listHostCommands(
      states: const [common.MutationState.MUTATION_STATE_COMMITTED],
      pageSize: 16,
    );
    expect(page.commands, hasLength(1));
    expect(
        page.commands.single.handle.logicalId, update.command.handle.logicalId);
    expect(
      page.commands.every(
        (command) => command.hostStateVersion == page.snapshotVersion,
      ),
      isTrue,
    );
  });

  test('Host list accepts logical command time ahead of snapshot wall clock',
      () async {
    final host = _HostControlV1Fake(listSnapshotUnixMs: _now);
    final client = _client(host);
    final update = await client.updateUiPreferences(
      languageTag: 'en-US',
      expectedGeneration: 7,
      expectedHostStateVersion: _hostVersion(10),
    );

    final page = await client.listHostCommands(
      states: const [common.MutationState.MUTATION_STATE_COMMITTED],
    );

    expect(page.snapshotUnixMs, _now);
    expect(page.commands.single.updatedAt, greaterThan(page.snapshotUnixMs));
    expect(
      page.commands.single.handle.logicalId,
      update.command.handle.logicalId,
    );
  });

  test(
      'RESERVED Stop waiting for an external witness survives mutation, query, and list decoding',
      () async {
    final host = _HostControlV1Fake(
      reservedWaitingExternalOperation:
          control.ExecuteRequest_Operation.stopTunnel,
    );
    final client = _client(host);

    final stopped = await client.stopTunnel(
      expectedTunnel: _cursor,
      reason: TunnelStopReasonView.user,
      expectedHostStateVersion: _hostVersion(10),
    );
    expect(
      stopped.command.state,
      common.MutationState.MUTATION_STATE_RESERVED,
    );
    expect(stopped.command.phase, HostCommandPhaseView.waitingExternal);
    expect(stopped.command.isTerminal, isFalse);

    final queried = await client.queryHostCommand(stopped.command.handle);
    expect(queried.state, common.MutationState.MUTATION_STATE_RESERVED);
    expect(queried.phase, HostCommandPhaseView.waitingExternal);

    final listed = await client.listHostCommands(
      states: const [common.MutationState.MUTATION_STATE_RESERVED],
    );
    expect(listed.commands, hasLength(1));
    expect(
      listed.commands.single.handle.logicalId,
      stopped.command.handle.logicalId,
    );
    expect(
      listed.commands.single.phase,
      HostCommandPhaseView.waitingExternal,
    );
  });

  test('RESERVED waiting-external remains invalid for non-Stop commands',
      () async {
    final host = _HostControlV1Fake(
      reservedWaitingExternalOperation:
          control.ExecuteRequest_Operation.startTunnel,
    );
    final client = _client(host);

    NetPilotMutationPendingException? pending;
    try {
      await client.startTunnel(
        'profile-1',
        expectedTunnel: const TunnelSessionExpectationView.absent(),
        expectedHostStateVersion: _hostVersion(10),
      );
      fail('invalid RESERVED StartTunnel response unexpectedly decoded');
    } on NetPilotMutationPendingException catch (error) {
      pending = error;
    }

    expect(pending, isNotNull);
    await expectLater(
      client.queryHostCommand(pending.handle),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    await expectLater(
      client.listHostCommands(
        states: const [common.MutationState.MUTATION_STATE_RESERVED],
      ),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('Host version regression and split response witnesses fail closed',
      () async {
    final regressed = _client(_HostControlV1Fake(regressHostVersion: true));
    await expectLater(
      regressed.updateUiPreferences(
        languageTag: 'en-US',
        expectedGeneration: 7,
        expectedHostStateVersion: _hostVersion(10),
      ),
      throwsA(isA<NetPilotControlV1Exception>()),
    );

    final split = _client(_HostControlV1Fake(splitTunnelWitness: true));
    await expectLater(
      split.applyTunnelPreferences(
        smartRouting: true,
        expectedPreferencesGeneration: 7,
        expectedTunnel: const TunnelSessionExpectationView.absent(),
        expectedHostStateVersion: _hostVersion(10),
      ),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('malformed StartTunnel snapshot preserves its exact durable handle',
      () async {
    final host = _HostControlV1Fake(
      malformedTunnelOperation: control.ExecuteRequest_Operation.startTunnel,
    );
    final client = _client(host);

    NetPilotMutationPendingException? pending;
    try {
      await client.startTunnel(
        'profile-1',
        smartRouting: false,
        expectedTunnel: const TunnelSessionExpectationView.absent(),
        expectedHostStateVersion: _hostVersion(10),
      );
      fail('malformed durable StartTunnel response unexpectedly projected');
    } on NetPilotMutationPendingException catch (error) {
      pending = error;
    }

    expect(pending, isNotNull);
    final startRequest = host.requests.singleWhere(
      (request) =>
          request.whichRequest() == control.RequestEnvelope_Request.execute &&
          request.execute.whichOperation() ==
              control.ExecuteRequest_Operation.startTunnel,
    );
    expect(
      pending.handle.logicalId,
      startRequest.mutationRef.logicalId,
    );
    expect(
      pending.handle.operation,
      common.Operation.OPERATION_START_TUNNEL,
    );
    expect(pending.message, contains('exact reconciliation'));

    final queried = await client.queryHostCommand(pending.handle);
    expect(queried.handle.logicalId, pending.handle.logicalId);
    expect(host.sideEffectCount, 1);
  });

  test('malformed StopTunnel snapshot preserves its exact durable handle',
      () async {
    final host = _HostControlV1Fake(
      malformedTunnelOperation: control.ExecuteRequest_Operation.stopTunnel,
    );
    final client = _client(host);

    NetPilotMutationPendingException? pending;
    try {
      await client.stopTunnel(
        expectedTunnel: _cursor,
        reason: TunnelStopReasonView.user,
        expectedHostStateVersion: _hostVersion(10),
      );
      fail('malformed durable StopTunnel response unexpectedly projected');
    } on NetPilotMutationPendingException catch (error) {
      pending = error;
    }

    expect(pending, isNotNull);
    final stopRequest = host.requests.singleWhere(
      (request) =>
          request.whichRequest() == control.RequestEnvelope_Request.execute &&
          request.execute.whichOperation() ==
              control.ExecuteRequest_Operation.stopTunnel,
    );
    expect(
      pending.handle.logicalId,
      stopRequest.mutationRef.logicalId,
    );
    expect(
      pending.handle.operation,
      common.Operation.OPERATION_STOP_TUNNEL,
    );
    expect(pending.message, contains('exact reconciliation'));

    final queried = await client.queryHostCommand(pending.handle);
    expect(queried.handle.logicalId, pending.handle.logicalId);
    expect(queried.state, common.MutationState.MUTATION_STATE_COMMITTED);
    expect(host.sideEffectCount, 1);
  });

  test('synthetic missing Stop outcomes may omit the retained target',
      () async {
    for (final state in [
      common.MutationState.MUTATION_STATE_OUTCOME_EVICTED,
      common.MutationState.MUTATION_STATE_EXPIRED,
    ]) {
      final host = _HostControlV1Fake(missingQueryTerminalState: state);
      final client = _client(host);
      final stopped = await client.stopTunnel(
        expectedTunnel: _cursor,
        reason: TunnelStopReasonView.recovery,
        expectedHostStateVersion: _hostVersion(10),
      );
      host.forgetOutcome(stopped.command.handle);

      final queried = await client.queryHostCommand(stopped.command.handle);

      expect(queried.state, state);
      expect(queried.targetTunnel, isNull);
      expect(queried.handle.logicalId, stopped.command.handle.logicalId);
    }
  });

  test('disabled Host capability fails closed without executing or fallback',
      () async {
    final host = _HostControlV1Fake(hostCapabilitiesEnabled: false);
    final client = _client(host);

    await expectLater(
      client.updateUiPreferences(
        languageTag: 'en-US',
        expectedGeneration: 7,
        expectedHostStateVersion: _hostVersion(10),
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          contains('not enabled'),
        ),
      ),
    );
    expect(host.requests, hasLength(1));
    expect(
      host.requests.single.whichRequest(),
      control.RequestEnvelope_Request.negotiate,
    );
  });
}

NetPilotControlV1Client _client(_HostControlV1Fake host) {
  var sequence = 0;
  return testControlV1Client(
    exchange: host.exchange,
    nowMs: () => _now,
    requestId: () => 'host-client-${++sequence}',
  );
}

final class _HostControlV1Fake {
  _HostControlV1Fake({
    this.reservedHostControl = false,
    this.hostCapabilitiesEnabled = true,
    this.dropFirstMutationResponse = false,
    this.regressHostVersion = false,
    this.splitTunnelWitness = false,
    this.malformedTunnelOperation,
    this.reservedWaitingExternalOperation,
    this.advanceStartTargetOnReplay = false,
    this.omitStartSuccessorWitness = false,
    this.listSnapshotUnixMs = _now + 2,
    this.missingQueryTerminalState,
  });

  final bool hostCapabilitiesEnabled;
  final bool reservedHostControl;
  final bool dropFirstMutationResponse;
  final bool regressHostVersion;
  final bool splitTunnelWitness;
  final control.ExecuteRequest_Operation? malformedTunnelOperation;
  final control.ExecuteRequest_Operation? reservedWaitingExternalOperation;
  final bool advanceStartTargetOnReplay;
  final bool omitStartSuccessorWitness;
  final int listSnapshotUnixMs;
  final common.MutationState? missingQueryTerminalState;
  final List<control.RequestEnvelope> requests = [];
  final Map<String, control.ExecuteResponse> _outcomes = {};
  bool _dropped = false;
  int sideEffectCount = 0;

  void forgetOutcome(NetPilotMutationHandle handle) {
    _outcomes.remove(handle.logicalId);
  }

  Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
    expect(timeout, const Duration(seconds: 5));
    final request = control.RequestEnvelope.fromBuffer(bytes);
    requests.add(request);
    switch (request.whichRequest()) {
      case control.RequestEnvelope_Request.negotiate:
        return _encoded(
          _response(
            request,
            negotiate: _negotiation(request.negotiate),
          ),
        );
      case control.RequestEnvelope_Request.execute:
        final operation = request.execute.whichOperation();
        if (_hostMutationCases.contains(operation)) {
          final id = request.mutationRef.logicalId;
          final replay = _outcomes.containsKey(id);
          final outcome = _outcomes.putIfAbsent(id, () {
            sideEffectCount += 1;
            return _hostMutationOutcome(request);
          });
          if (replay &&
              advanceStartTargetOnReplay &&
              operation == control.ExecuteRequest_Operation.startTunnel) {
            _advanceStartTarget(outcome);
          }
          if (dropFirstMutationResponse && !_dropped) {
            _dropped = true;
            throw TimeoutException('simulated late Host commit');
          }
          return _encoded(
            _response(
              request,
              execute: _withReplay(outcome, replay),
            ),
          );
        }
        if (operation == control.ExecuteRequest_Operation.queryHostCommand) {
          final ref = request.execute.queryHostCommand.ref;
          final outcome = _outcomes[ref.logicalId];
          if (outcome == null) {
            final missingState = missingQueryTerminalState;
            if (missingState != null) {
              final terminalAt =
                  missingState == common.MutationState.MUTATION_STATE_EXPIRED
                      ? ref.expiresUnixMs
                      : Int64(_now + 1);
              return _encoded(
                _response(
                  request,
                  execute: control.ExecuteResponse(
                    queryHostCommand: reads.QueryHostCommandResponse(
                      command: reads.HostCommandReceipt(
                        ref: ref.clone(),
                        state: missingState,
                        phase:
                            reads.HostCommandPhase.HOST_COMMAND_PHASE_SETTLED,
                        updatedUnixMs: terminalAt,
                        terminalUnixMs: terminalAt,
                        hostStateVersion: _hostVersionProto(11),
                      ),
                    ),
                  ),
                ),
              );
            }
            return _encoded(
              _response(
                request,
                error: common.StructuredError(
                  code: common.ErrorCode.ERROR_CODE_NOT_FOUND,
                  origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
                  message: 'Host command not found',
                ),
              ),
            );
          }
          return _encoded(
            _response(
              request,
              execute: control.ExecuteResponse(
                queryHostCommand: reads.QueryHostCommandResponse(
                  command: _command(outcome).clone()..replayed = false,
                ),
              ),
            ),
          );
        }
        if (operation == control.ExecuteRequest_Operation.listHostCommands) {
          final filter = request.execute.listHostCommands.states.toSet();
          final commands = _outcomes.values
              .map(_command)
              .where(
                  (command) => filter.isEmpty || filter.contains(command.state))
              .map(
                (command) => command.clone()
                  ..replayed = false
                  ..hostStateVersion = _hostVersionProto(11),
              )
              .toList(growable: false);
          return _encoded(
            _response(
              request,
              execute: control.ExecuteResponse(
                listHostCommands: reads.ListHostCommandsResponse(
                  commands: commands,
                  dedupeFloorUnixMs: Int64(_now - 1000),
                  snapshotVersion: _hostVersionProto(11),
                  snapshotUnixMs: Int64(listSnapshotUnixMs),
                ),
              ),
            ),
          );
        }
        throw StateError('unexpected fake operation: $operation');
      case control.RequestEnvelope_Request.cancel:
      case control.RequestEnvelope_Request.notSet:
        throw StateError('unexpected fake request');
    }
  }

  common.NegotiateResponse _negotiation(common.NegotiateRequest request) {
    return common.NegotiateResponse(
      selectedProtocolVersion: netPilotProtocolVersion,
      schemaFingerprint: netPilotSchemaFingerprint,
      platform: common.Platform.PLATFORM_ANDROID,
      platformVersion: 'android-test',
      coreVersion: 'core-test',
      diagnosticSchemaVersion: 11,
      features: [
        'binary_exchange',
        'structured_errors',
        if (reservedHostControl) 'reserved_host_control_v1'
      ],
      limits: common.TransportLimits(
        maxRequestBytes: 64 * 1024,
        maxResponseBytes: 2 * 1024 * 1024,
        maxInFlightRequests: 2,
        defaultDeadlineMs: 5000,
      ),
      operations: request.requestedOperations.map((operation) {
        final optionalHost = _optionalHostOperations.contains(operation);
        final enabled = !optionalHost || hostCapabilitiesEnabled;
        return common.OperationCapability(
          operation: operation,
          owner: operation.value >= 100 && operation.value < 200
              ? common.OperationOwner.OPERATION_OWNER_CORE
              : common.OperationOwner.OPERATION_OWNER_PLATFORM_HOST,
          enabled: enabled,
          cancellable: false,
          mutationRefRequired: _durableOperations.contains(operation),
          maxRequestBytes: enabled ? 64 * 1024 : 0,
          maxResponseBytes: enabled ? 2 * 1024 * 1024 : 0,
          tunnelArtifactHostExecutionCapability: {
                    common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
                    common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
                  }.contains(operation) &&
                  enabled
              ? testTunnelArtifactHostExecutionCapability()
              : null,
        );
      }),
    );
  }

  control.ExecuteResponse _hostMutationOutcome(
    control.RequestEnvelope envelope,
  ) {
    final execute = envelope.execute;
    final ref = envelope.mutationRef;
    final expectedHostGeneration = switch (execute.whichOperation()) {
      control.ExecuteRequest_Operation.updateUiPreferences =>
        execute.updateUiPreferences.expectedHostStateVersion.generation.toInt(),
      control.ExecuteRequest_Operation.applyTunnelPreferences => execute
          .applyTunnelPreferences.expectedHostStateVersion.generation
          .toInt(),
      control.ExecuteRequest_Operation.startTunnel =>
        execute.startTunnel.expectedHostStateVersion.generation.toInt(),
      control.ExecuteRequest_Operation.stopTunnel =>
        execute.stopTunnel.expectedHostStateVersion.generation.toInt(),
      _ => 10,
    };
    final generation = regressHostVersion
        ? expectedHostGeneration
        : expectedHostGeneration + 1;
    final target = switch (execute.whichOperation()) {
      control.ExecuteRequest_Operation.applyTunnelPreferences =>
        execute.applyTunnelPreferences.expectedTunnel.hasSession()
            ? execute.applyTunnelPreferences.expectedTunnel.session
            : null,
      control.ExecuteRequest_Operation.startTunnel =>
        execute.startTunnel.expectedTunnel.hasSession()
            ? execute.startTunnel.expectedTunnel.session
            : null,
      control.ExecuteRequest_Operation.stopTunnel =>
        execute.stopTunnel.expectedTunnel,
      _ => null,
    };
    final operation = execute.whichOperation();
    final reservedWaitingExternal =
        operation == reservedWaitingExternalOperation;
    final running = operation == control.ExecuteRequest_Operation.startTunnel;
    final command = reads.HostCommandReceipt(
      ref: ref.clone(),
      state: reservedWaitingExternal
          ? common.MutationState.MUTATION_STATE_RESERVED
          : running
              ? common.MutationState.MUTATION_STATE_RUNNING
              : common.MutationState.MUTATION_STATE_COMMITTED,
      phase: reservedWaitingExternal
          ? reads.HostCommandPhase.HOST_COMMAND_PHASE_WAITING_EXTERNAL
          : running
              ? reads.HostCommandPhase.HOST_COMMAND_PHASE_PREPARING
              : reads.HostCommandPhase.HOST_COMMAND_PHASE_SETTLED,
      tunnelSession: target,
      updatedUnixMs: running || reservedWaitingExternal
          ? ref.createdUnixMs
          : Int64(_now + 1),
      terminalUnixMs:
          running || reservedWaitingExternal ? Int64.ZERO : Int64(_now + 1),
      hostStateVersion: _hostVersionProto(generation),
    );
    final tunnelGeneration = splitTunnelWitness ? generation + 1 : generation;
    switch (execute.whichOperation()) {
      case control.ExecuteRequest_Operation.updateUiPreferences:
        return control.ExecuteResponse(
          updateUiPreferences: reads.UpdateUiPreferencesResponse(
            preferences: reads.UiPreferences(
              languageTag: execute.updateUiPreferences.languageTag,
              smartRouting: true,
              generation:
                  execute.updateUiPreferences.expectedGeneration + Int64.ONE,
              quickSettingsHintAcknowledged: execute.updateUiPreferences
                      .hasQuickSettingsHintAcknowledged()
                  ? execute.updateUiPreferences.quickSettingsHintAcknowledged
                  : false,
            ),
            command: command,
          ),
        );
      case control.ExecuteRequest_Operation.applyTunnelPreferences:
        return control.ExecuteResponse(
          applyTunnelPreferences: reads.ApplyTunnelPreferencesResponse(
            preferences: reads.UiPreferences(
              languageTag: 'zh-CN',
              smartRouting: execute.applyTunnelPreferences.smartRouting,
              generation:
                  execute.applyTunnelPreferences.expectedPreferencesGeneration +
                      Int64.ONE,
            ),
            command: command,
            tunnel: _stoppedTunnel(tunnelGeneration, target),
          ),
        );
      case control.ExecuteRequest_Operation.startTunnel:
        return control.ExecuteResponse(
          startTunnel: reads.StartTunnelResponse(
            command: command,
            tunnel: _tunnelForOperation(
              execute.whichOperation(),
              tunnelGeneration,
              target,
            ),
          ),
        );
      case control.ExecuteRequest_Operation.stopTunnel:
        return control.ExecuteResponse(
          stopTunnel: reads.StopTunnelResponse(
            command: command,
            tunnel: _tunnelForOperation(
              execute.whichOperation(),
              tunnelGeneration,
              target,
            ),
          ),
        );
      case control.ExecuteRequest_Operation.recoverTunnelSession:
        return control.ExecuteResponse(
          recoverTunnelSession: reads.RecoverTunnelSessionResponse(
            command: command,
            tunnel: _stoppedTunnel(tunnelGeneration, null),
            evidence: reads.TunnelSessionRecoveryEvidence(
              evidenceId: 'recovery-evidence-1',
              snapshot:
                  execute.recoverTunnelSession.expectedCorruptSnapshot.clone(),
            ),
          ),
        );
      default:
        throw StateError('not a Host mutation');
    }
  }

  control.ExecuteResponse _withReplay(
    control.ExecuteResponse outcome,
    bool replay,
  ) {
    final value = outcome.clone();
    final command = _command(value);
    command.replayed = replay &&
        command.state != common.MutationState.MUTATION_STATE_RUNNING &&
        command.state != common.MutationState.MUTATION_STATE_RESERVED &&
        command.state != common.MutationState.MUTATION_STATE_UNKNOWN;
    return value;
  }

  void _advanceStartTarget(control.ExecuteResponse outcome) {
    final response = outcome.startTunnel;
    final command = response.command;
    if (command.phase != reads.HostCommandPhase.HOST_COMMAND_PHASE_PREPARING) {
      return;
    }
    command
      ..phase = reads.HostCommandPhase.HOST_COMMAND_PHASE_WAITING_EXTERNAL
      ..tunnelSession = _tunnelCursorProto(_startSuccessor)
      ..updatedUnixMs = Int64(_now + 1)
      ..hostStateVersion = _hostVersionProto(12);
    response.tunnel.lifecycle.hostStateVersion = _hostVersionProto(12);
    if (!omitStartSuccessorWitness) {
      response.tunnel.lifecycle.session = reads.TunnelSessionExpectation(
          session: _tunnelCursorProto(_startSuccessor));
    }
  }

  reads.HostCommandReceipt _command(control.ExecuteResponse response) =>
      switch (response.whichResult()) {
        control.ExecuteResponse_Result.updateUiPreferences =>
          response.updateUiPreferences.command,
        control.ExecuteResponse_Result.applyTunnelPreferences =>
          response.applyTunnelPreferences.command,
        control.ExecuteResponse_Result.startTunnel =>
          response.startTunnel.command,
        control.ExecuteResponse_Result.stopTunnel =>
          response.stopTunnel.command,
        control.ExecuteResponse_Result.recoverTunnelSession =>
          response.recoverTunnelSession.command,
        _ => throw StateError('outcome has no Host command'),
      };

  reads.TunnelStatusResponse _tunnelForOperation(
    control.ExecuteRequest_Operation operation,
    int generation,
    reads.TunnelSessionCursor? session,
  ) {
    final tunnel = _stoppedTunnel(generation, session);
    if (malformedTunnelOperation == operation) {
      tunnel.lifecycle.artifactApply = reads.TunnelArtifactApplySnapshot(
        state:
            reads.TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED,
        recoveryRequired: false,
      );
    }
    return tunnel;
  }

  reads.TunnelStatusResponse _stoppedTunnel(
    int generation,
    reads.TunnelSessionCursor? session,
  ) =>
      reads.TunnelStatusResponse(
        lifecycle: reads.TunnelLifecycleSnapshot(
          state: reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
          session: session == null
              ? reads.TunnelSessionExpectation(absent: true)
              : reads.TunnelSessionExpectation(session: session),
          hostStateVersion: _hostVersionProto(generation),
          artifactApply: reads.TunnelArtifactApplySnapshot(
            state: reads.TunnelArtifactApplyState
                .TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED,
            recoveryRequired: false,
          ),
        ),
        runtime: reads.TunnelRuntimeSnapshot(
          transition: reads.TunnelTransitionSnapshot(
            phase: reads.TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_IDLE,
          ),
        ),
      );

  control.ResponseEnvelope _response(
    control.RequestEnvelope request, {
    common.NegotiateResponse? negotiate,
    control.ExecuteResponse? execute,
    common.StructuredError? error,
  }) =>
      control.ResponseEnvelope(
        protocolVersion: netPilotProtocolVersion,
        schemaFingerprint: netPilotSchemaFingerprint,
        requestId: request.requestId,
        completedUnixMs: Int64(_now + 1),
        negotiate: negotiate,
        execute: execute,
        error: error,
      );

  Uint8List _encoded(control.ResponseEnvelope response) =>
      Uint8List.fromList(response.writeToBuffer());
}

reads.HostStateVersion _hostVersionProto(int generation) =>
    reads.HostStateVersion(
      lineage: _hostLineage,
      generation: Int64(generation),
    );

HostStateVersionView _hostVersion(int generation) => HostStateVersionView(
      lineage: _hostLineage,
      generation: generation,
    );

reads.TunnelSessionCursor _tunnelCursorProto(TunnelSessionCursorView cursor) =>
    reads.TunnelSessionCursor(
      ref: reads.TunnelSessionRef(
        opaqueId: cursor.opaqueId,
        generation: Int64(cursor.generation),
      ),
      revision: Int64(cursor.revision),
      updatedUnixMs: Int64(cursor.updatedAt),
    );

final _cursor = TunnelSessionCursorView(
  opaqueId: List.filled(64, 'a').join(),
  generation: 3,
  revision: 7,
  updatedAt: _now - 100,
);

final _startSuccessor = TunnelSessionCursorView(
  opaqueId: List.filled(64, 'b').join(),
  generation: 1,
  revision: 1,
  updatedAt: _now,
);

final _corruptSnapshot = CorruptTunnelSnapshotView(
  sha256: List.filled(64, 'b').join(),
  sizeBytes: 4096,
);

const _now = 1735689600000;
const _hostLineage = 'h1:22222222222222222222222222222222';

const _optionalHostOperations = <common.Operation>{
  common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
  common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
};

const _hostMutationCases = <control.ExecuteRequest_Operation>{
  control.ExecuteRequest_Operation.updateUiPreferences,
  control.ExecuteRequest_Operation.applyTunnelPreferences,
  control.ExecuteRequest_Operation.startTunnel,
  control.ExecuteRequest_Operation.stopTunnel,
  control.ExecuteRequest_Operation.recoverTunnelSession,
};

const _durableOperations = <common.Operation>{
  common.Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
  common.Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
  common.Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_APPLY_PROFILE_UPDATE,
  common.Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
  common.Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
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
  common.Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
  common.Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
  common.Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
  common.Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
  common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
  common.Operation.OPERATION_START_TUNNEL,
  common.Operation.OPERATION_STOP_TUNNEL,
  common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
};
