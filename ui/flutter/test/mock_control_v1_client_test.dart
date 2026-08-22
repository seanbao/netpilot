import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as control;
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';

import 'support/control_v1_test_support.dart';

void main() {
  setUp(MockBridge.reset);

  test('mock client uses typed binary exchange for profile selection',
      () async {
    final picked = await testMockControlV1Client().pickProfileFile();

    expect(picked?.sourceName, 'mock-profile.yaml');
    expect(picked?.contentLease.descriptor.contentSizeBytes, greaterThan(0));
  });

  test('mock OP165 negotiates truthfully and cannot execute a target control',
      () async {
    final client = testMockControlV1Client();
    // Strict production negotiation validates disabled limits and the durable
    // MutationRef requirement even when this development Host lacks execution.
    await client.getHostSnapshot();
    final command = client.targetTransferControl.prepare(
      control.ExecuteRequest(
        setRuntimeTargetTransferPaused:
            control.SetRuntimeTargetTransferPausedRequest(
          profileId: 'profile-1',
          target: control.RuntimeTargetIdentity(
            kind: 'domain',
            value: 'files.example.test',
            port: 443,
            protocol: 'tcp',
            family: 'any',
          ),
          expectedConfigurationRevision: 'sha256:${'d' * 64}',
          expectedControlRevision: Int64.ZERO,
          paused: true,
        ),
      ),
    );
    var persisted = 0;

    await expectLater(
      client.targetTransferControl.sendPrepared(
        command,
        persistBeforeSend: () async {
          persisted += 1;
        },
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          'operation is not enabled by the negotiated host: '
              'OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED',
        ),
      ),
    );

    expect(persisted, 1);
    final query = await client.targetTransferControl.query(command);
    expect(query.receipt.ref, command.handle.toProto());
    expect(query.receipt.state, common.MutationState.MUTATION_STATE_NOT_FOUND);
    expect(query.hasTargetTransferControl(), isFalse);
  });

  test('mock Host preferences never expose Core profile fields', () {
    final response = MockBridge.executeOperation(
      common.Operation.OPERATION_LOAD_UI_PREFERENCES,
    );
    final preferences = (response['data'] as Map).cast<String, dynamic>();

    expect(preferences.keys, unorderedEquals(['language', 'smart_routing']));
    expect(preferences, isNot(contains('profile_id')));
    expect(preferences, isNot(contains('source_name')));
    expect(preferences, isNot(contains('content')));
  });

  test('mock OP217 pages one stable non-terminal Host command snapshot',
      () async {
    final client = testMockControlV1Client();
    final stopped = await client.getTunnelStatus();
    final start = await client.startTunnel(
      'profile-1',
      expectedTunnel: const TunnelSessionExpectationView.absent(),
      expectedHostStateVersion: stopped.lifecycle.hostStateVersion!,
    );
    expect(start.command.phase, HostCommandPhaseView.dispatched);
    expect(
      start.command.targetTunnel,
      start.tunnel.lifecycle.sessionCursor,
    );
    expect(start.command.targetTunnel?.generation, 1);
    expect(start.command.targetTunnel?.revision, 1);
    final running = await client.getTunnelStatus();
    final stop = await client.stopTunnel(
      expectedTunnel: running.lifecycle.sessionCursor!,
      reason: TunnelStopReasonView.user,
      expectedHostStateVersion: running.lifecycle.hostStateVersion!,
    );

    final first = await client.listHostCommands(
      states: const [common.MutationState.MUTATION_STATE_RUNNING],
      pageSize: 1,
    );
    final second = await client.listHostCommands(
      states: const [common.MutationState.MUTATION_STATE_RUNNING],
      pageSize: 1,
      pageToken: first.nextPageToken,
    );

    expect(first.commands, hasLength(1));
    expect(second.commands, hasLength(1));
    expect(first.nextPageToken, isNotEmpty);
    expect(second.nextPageToken, isEmpty);
    expect(second.snapshotVersion, first.snapshotVersion);
    expect(second.snapshotUnixMs, first.snapshotUnixMs);
    expect(
      {
        first.commands.single.handle.logicalId,
        second.commands.single.handle.logicalId
      },
      {start.command.handle.logicalId, stop.command.handle.logicalId},
    );
    expect(
      [...first.commands, ...second.commands].every(
        (command) =>
            command.state == common.MutationState.MUTATION_STATE_RUNNING &&
            command.hostStateVersion == first.snapshotVersion,
      ),
      isTrue,
    );
  });

  test('mock OP219 returns one atomic durable Host authority snapshot',
      () async {
    final client = testMockControlV1Client();
    final initial = await client.getHostSnapshot();
    final start = await client.startTunnel(
      'profile-1',
      expectedTunnel: const TunnelSessionExpectationView.absent(),
      expectedHostStateVersion: initial.durable.hostStateVersion,
    );
    final running = await client.getHostSnapshot();
    final stop = await client.stopTunnel(
      expectedTunnel: running.durable.tunnelLifecycle.sessionCursor!,
      reason: TunnelStopReasonView.user,
      expectedHostStateVersion: running.durable.hostStateVersion,
    );

    final snapshot = await client.getHostSnapshot();

    expect(
      snapshot.durable.preferences.language,
      initial.durable.preferences.language,
    );
    expect(
      snapshot.durable.preferences.smartRouting,
      initial.durable.preferences.smartRouting,
    );
    expect(
      snapshot.durable.preferences.generation,
      initial.durable.preferences.generation,
    );
    expect(snapshot.durable.dedupeFloorUnixMs, greaterThan(0));
    expect(snapshot.durable.capturedUnixMs, greaterThan(0));
    expect(
      snapshot.durable.tunnelLifecycle.hostStateVersion,
      snapshot.durable.hostStateVersion,
    );
    final expectedCommandIds = [start.command, stop.command]
      ..sort((left, right) {
        final created = right.handle.createdUnixMs.compareTo(
          left.handle.createdUnixMs,
        );
        return created != 0
            ? created
            : left.handle.logicalId.compareTo(right.handle.logicalId);
      });
    expect(
      snapshot.durable.nonterminalPublicCommands
          .map((command) => command.handle.logicalId),
      expectedCommandIds.map((command) => command.handle.logicalId),
    );
    expect(
      snapshot.durable.nonterminalPublicCommands.every(
        (command) =>
            !command.replayed &&
            command.state == common.MutationState.MUTATION_STATE_RUNNING &&
            command.hostStateVersion == snapshot.durable.hostStateVersion &&
            command.terminalAt == 0 &&
            command.terminalError == null,
      ),
      isTrue,
    );
    expect(
      snapshot.durable.tunnelLifecycle.state,
      TunnelLifecycleStateView.stopping,
    );
    expect(snapshot.runtime.hostRuntimeActive, isFalse);
    expect(
      MockBridge.hostStateVersion.generation,
      snapshot.durable.hostStateVersion.generation + 1,
      reason: 'runtime must be observed only after durable vN was captured',
    );

    await client.queryHostCommand(start.command.handle);
    final afterTerminal = await client.getHostSnapshot();
    expect(
      afterTerminal.durable.nonterminalPublicCommands
          .map((command) => command.handle.logicalId),
      [stop.command.handle.logicalId],
      reason: 'terminal public commands must not leak into OP219',
    );
  });

  test('mock OP219 operation mapping preserves configured Host errors',
      () async {
    MockBridge.setOperationError(
      common.Operation.OPERATION_GET_HOST_SNAPSHOT,
      'mock OP219 unavailable',
    );

    await expectLater(
      testMockControlV1Client().getHostSnapshot(),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          'mock OP219 unavailable',
        ),
      ),
    );
  });

  test('mock profile operations reject missing source identity', () {
    for (final operation in <common.Operation>[
      common.Operation.OPERATION_IMPORT_PROFILE,
      common.Operation.OPERATION_SAVE_PROFILE,
    ]) {
      final missing = MockBridge.executeOperation(operation, {
        'content': 'mixed-port: 7890',
      });
      final blank = MockBridge.executeOperation(operation, {
        'content': 'mixed-port: 7890',
        'source_name': '   ',
      });

      expect(missing['ok'], isFalse, reason: operation.name);
      expect(missing['error'], 'source_name is required');
      expect(blank['ok'], isFalse, reason: operation.name);
      expect(blank['error'], 'source_name is required');
    }
  });

  test('mock profile operations preserve an injected desktop source', () {
    final response = MockBridge.executeOperation(
      common.Operation.OPERATION_IMPORT_PROFILE,
      {
        'content': 'mixed-port: 7890',
        'source_name': 'desktop-inline',
      },
    );
    final profile = (response['data'] as Map).cast<String, dynamic>();

    expect(response['ok'], isTrue);
    expect(profile['source_name'], 'desktop-inline');
  });

  test('mock client returns a bounded typed runtime snapshot', () async {
    final runtime = await testMockControlV1Client().getRuntimeConfig(
      'mock-profile',
      observationLimit: 10,
      metricSampleLimit: 10,
      changeHistoryLimit: 10,
    );

    expect(runtime.profileId, 'mock-profile');
    expect(runtime.observations.length, lessThanOrEqualTo(10));
    expect(runtime.metricSamples.length, lessThanOrEqualTo(10));
  });

  test('mock OP202 binds startup probe provenance to the exact Host owner',
      () async {
    final client = testMockControlV1Client();
    final picked = await client.pickProfileFile();
    final saved = await client.saveStagedProfile(
      picked!.contentLease,
      sourceName: picked.sourceName,
    );
    await client.releaseProfileContent(picked.contentLease);
    final stopped = await client.getTunnelStatus();
    final start = await client.startTunnel(
      saved.profileId,
      expectedTunnel: const TunnelSessionExpectationView.absent(),
      expectedHostStateVersion: stopped.lifecycle.hostStateVersion!,
    );
    await client.queryHostCommand(start.command.handle);
    final running = await client.getTunnelStatus();
    final owner = RuntimeEvidenceOwner(
      profileId: running.lifecycle.profileId!,
      session: running.lifecycle.sessionCursor!,
      artifact: running.lifecycle.artifactApply.appliedArtifact!,
    );

    final result = await client.probePaths(
      saved.profileId,
      url: 'https://cp.cloudflare.com/generate_204',
      timeoutMs: 5000,
      expected: 'auto',
      recordSamples: false,
      maxPaths: 4,
    );

    final provenance = result.provenance;
    expect(provenance, isNotNull);
    expect(provenance?.owner, owner);
    expect(provenance?.producerKind, 'startup_self_test');
  });

  test('mock OP127 drains stable pages for the exact runtime owner', () async {
    final client = testMockControlV1Client();
    final picked = await client.pickProfileFile();
    final saved = await client.saveStagedProfile(
      picked!.contentLease,
      sourceName: picked.sourceName,
    );
    await client.releaseProfileContent(picked.contentLease);

    final initialRuntime = await client.getRuntimeConfig(
      saved.profileId,
      observationLimit: 10,
      metricSampleLimit: 10,
      changeHistoryLimit: 10,
    );
    await client.upsertRuntimePolicy(
      saved.profileId,
      initialRuntime.runtimePolicy.copyWith(logLevel: 'debug'),
    );
    await client.getRuntimeConfig(
      saved.profileId,
      observationLimit: 10,
      metricSampleLimit: 10,
      changeHistoryLimit: 10,
    );

    final stopped = await client.getTunnelStatus();
    final start = await client.startTunnel(
      saved.profileId,
      expectedTunnel: const TunnelSessionExpectationView.absent(),
      expectedHostStateVersion: stopped.lifecycle.hostStateVersion!,
    );
    await client.queryHostCommand(start.command.handle);
    final running = await client.getTunnelStatus();
    final owner = RuntimeEvidenceOwner(
      profileId: running.lifecycle.profileId!,
      session: running.lifecycle.sessionCursor!,
      artifact: running.lifecycle.artifactApply.appliedArtifact!,
    );
    final runtime = await client.getRuntimeConfig(
      saved.profileId,
      observationLimit: 10,
      metricSampleLimit: 10,
      changeHistoryLimit: 10,
    );

    final snapshot = await client.getRuntimeObservationSnapshot(
      owner,
      minimumStateVersion: runtime.stateVersion,
      pageSize: 1,
    );

    expect(
      snapshot.observations.map((observation) => observation.id),
      ['obs_mock_suspect', 'obs_mock_ok'],
    );
    expect(
      snapshot.observations.every(
        (observation) =>
            observation.profileId == owner.profileId &&
            observation.provenance?.owner == owner,
      ),
      isTrue,
    );
    expect(snapshot.coverage.owner, owner);
    expect(snapshot.coverage.returnedCount, 2);
    expect(snapshot.coverage.sourceTotal, 2);
    expect(snapshot.coverage.matchedRetainedTotal, 2);
    expect(snapshot.coverage.pageCount, 2);
    expect(snapshot.coverage.snapshotStateVersion, runtime.stateVersion);
    expect(snapshot.coverage.snapshotId, matches(r'^ros1_[0-9a-f]{32}$'));
    expect(snapshot.coverage.snapshotAt, greaterThan(0));
    expect(snapshot.coverage.drainComplete, isTrue);
    expect(snapshot.coverage.retentionSaturationKnown, isTrue);
    expect(snapshot.coverage.retentionSaturated, isFalse);

    final anotherOwner = RuntimeEvidenceOwner(
      profileId: owner.profileId,
      session: TunnelSessionCursorView(
        opaqueId: owner.session.opaqueId,
        generation: owner.session.generation,
        revision: owner.session.revision + 1,
        updatedAt: owner.session.updatedAt + 1,
      ),
      artifact: owner.artifact,
    );
    final empty = await client.getRuntimeObservationSnapshot(
      anotherOwner,
      minimumStateVersion: runtime.stateVersion,
      pageSize: 1,
    );

    expect(empty.owner, anotherOwner);
    expect(empty.observations, isEmpty);
    expect(empty.coverage.owner, anotherOwner);
    expect(empty.coverage.sourceTotal, 2);
    expect(empty.coverage.matchedRetainedTotal, 0);
    expect(empty.coverage.pageCount, 1);

    MockBridge.setOperationError(
      common.Operation.OPERATION_LIST_RUNTIME_OBSERVATIONS,
      'mock OP127 unavailable',
    );
    await expectLater(
      client.getRuntimeObservationSnapshot(
        owner,
        minimumStateVersion: runtime.stateVersion,
        pageSize: 1,
      ),
      throwsA(
        isA<NetPilotControlV1Exception>().having(
          (error) => error.message,
          'message',
          'mock OP127 unavailable',
        ),
      ),
    );
  });

  test('mock OP128 and OP129 drain stable metric and change snapshots',
      () async {
    final client = testMockControlV1Client();
    final picked = await client.pickProfileFile();
    final saved = await client.saveStagedProfile(
      picked!.contentLease,
      sourceName: picked.sourceName,
    );
    await client.releaseProfileContent(picked.contentLease);
    final initialRuntime = await client.getRuntimeConfig(
      saved.profileId,
      observationLimit: 10,
      metricSampleLimit: 10,
      changeHistoryLimit: 10,
    );
    await client.upsertRuntimePolicy(
      saved.profileId,
      initialRuntime.runtimePolicy.copyWith(logLevel: 'debug'),
    );

    final stopped = await client.getTunnelStatus();
    final start = await client.startTunnel(
      saved.profileId,
      expectedTunnel: const TunnelSessionExpectationView.absent(),
      expectedHostStateVersion: stopped.lifecycle.hostStateVersion!,
    );
    await client.queryHostCommand(start.command.handle);
    final running = await client.getTunnelStatus();
    final owner = RuntimeEvidenceOwner(
      profileId: running.lifecycle.profileId!,
      session: running.lifecycle.sessionCursor!,
      artifact: running.lifecycle.artifactApply.appliedArtifact!,
    );
    final runtime = await client.getRuntimeConfig(
      saved.profileId,
      observationLimit: 10,
      metricSampleLimit: 10,
      changeHistoryLimit: 10,
    );

    final metrics = await client.getRuntimeMetricSampleSnapshot(
      owner,
      minimumStateVersion: runtime.stateVersion,
      pageSize: 1,
    );
    expect(metrics.samples, hasLength(2));
    expect(
      metrics.samples.every(
        (sample) =>
            sample.id.isNotEmpty &&
            sample.profileId == owner.profileId &&
            sample.provenance?.owner == owner,
      ),
      isTrue,
    );
    expect(metrics.coverage.owner, owner);
    expect(metrics.coverage.returnedCount, 2);
    expect(metrics.coverage.sourceTotal, 2);
    expect(metrics.coverage.matchedRetainedTotal, 2);
    expect(metrics.coverage.pageCount, 2);
    expect(metrics.coverage.snapshotStateVersion, runtime.stateVersion);
    expect(metrics.coverage.snapshotId, matches(r'^rms1_[0-9a-f]{32}$'));
    expect(metrics.coverage.exactOwnerRetainedWindowComplete, isTrue);

    final changes = await client.getRuntimeChangeSnapshot(
      saved.profileId,
      minimumStateVersion: runtime.stateVersion,
      pageSize: 1,
    );
    expect(
      changes.changes.map((change) => change.id),
      ['change_mock_policy', 'change_mock_cache'],
    );
    expect(
      changes.changes.every(
        (change) => change.profileId == saved.profileId,
      ),
      isTrue,
    );
    expect(changes.coverage.profileId, saved.profileId);
    expect(changes.coverage.returnedCount, 2);
    expect(changes.coverage.sourceTotal, 2);
    expect(changes.coverage.pageCount, 2);
    expect(changes.coverage.snapshotStateVersion, runtime.stateVersion);
    expect(changes.coverage.snapshotId, matches(r'^rcs1_[0-9a-f]{32}$'));
    expect(changes.coverage.exactRetainedWindowComplete, isTrue);
  });

  test('mock binary host settles start and stop commands', () async {
    final client = testMockControlV1Client();
    final picked = await client.pickProfileFile();
    final profileId = await client.saveStagedProfile(
      picked!.contentLease,
      sourceName: picked.sourceName,
    );
    await client.releaseProfileContent(picked.contentLease);
    final stopped = await client.getTunnelStatus();
    final start = await client.startTunnel(
      profileId.profileId,
      expectedTunnel: const TunnelSessionExpectationView.absent(),
      expectedHostStateVersion: stopped.lifecycle.hostStateVersion!,
    );
    await client.queryHostCommand(start.command.handle);
    final running = await client.getTunnelStatus();
    final stop = await client.stopTunnel(
      expectedTunnel: running.lifecycle.sessionCursor!,
      reason: TunnelStopReasonView.user,
      expectedHostStateVersion: running.lifecycle.hostStateVersion!,
    );
    final settled = await client.queryHostCommand(stop.command.handle);
    final finalStatus = await client.getTunnelStatus();

    expect(settled.isTerminal, isTrue);
    expect(
      finalStatus.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );
  });

  test('mock failed Start keeps its admission baseline and settles as rejected',
      () async {
    const message = 'vpn permission denied';
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.failed,
      failure: TunnelFailureView.remote(
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION.value,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST.value,
        message: message,
        retryable: true,
      ),
    );
    final client = testMockControlV1Client();
    final stopped = await client.getTunnelStatus();

    final start = await client.startTunnel(
      'profile-1',
      expectedTunnel: const TunnelSessionExpectationView.absent(),
      expectedHostStateVersion: stopped.lifecycle.hostStateVersion!,
    );

    expect(start.command.state, common.MutationState.MUTATION_STATE_RUNNING);
    expect(start.command.phase, HostCommandPhaseView.preparing);
    expect(start.command.targetTunnel, isNull);
    expect(start.tunnel.lifecycle.state, TunnelLifecycleStateView.failed);
    expect(start.tunnel.lifecycle.sessionCursor, isNull);

    final rejected = await client.queryHostCommand(start.command.handle);

    expect(
      rejected.state,
      common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
    );
    expect(rejected.phase, HostCommandPhaseView.settled);
    expect(rejected.targetTunnel, isNull);
    expect(rejected.terminalError?.message, message);
    expect(
      rejected.hostStateVersion.covers(start.command.hostStateVersion),
      isTrue,
    );
    expect(rejected.hostStateVersion, isNot(start.command.hostStateVersion));
  });

  test('mock save distinguishes create from stable-ID update', () async {
    final client = testMockControlV1Client();

    final first = await client.saveProfile(
      'rules: []',
      sourceName: 'first.yaml',
    );
    final second = await client.saveProfile(
      'rules: []',
      sourceName: 'second.yaml',
    );
    final oldHash = (await client.listProfiles())
        .profiles
        .singleWhere((summary) => summary.id == first.profileId)
        .contentSha256;
    final updated = await client.saveProfile(
      'rules:\n  - MATCH,DIRECT',
      sourceName: 'renamed.yaml',
      profileId: first.profileId,
      expectedProfileContentSha256: oldHash,
    );
    final profiles = await client.listProfiles();

    expect(first.profileId, isNot(second.profileId));
    expect(updated.profileId, first.profileId);
    expect(profiles.profiles, hasLength(2));
    expect(
      profiles.profiles
          .singleWhere((summary) => summary.id == first.profileId)
          .sourceName,
      'renamed.yaml',
    );
  });

  test('mock OP105 honors page size, opaque tokens and minimum fence',
      () async {
    final client = testMockControlV1Client(profileCatalogPageSize: 1);
    final first = await client.saveProfile(
      'rules:\n  - DOMAIN,first.example,DIRECT',
      sourceName: 'first.yaml',
    );
    final second = await client.saveProfile(
      'rules:\n  - DOMAIN,second.example,DIRECT',
      sourceName: 'second.yaml',
    );
    final third = await client.saveProfile(
      'rules:\n  - DOMAIN,third.example,DIRECT',
      sourceName: 'third.yaml',
    );
    final minimum = CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    );

    final catalog = await client.listProfiles(
      minimumStateVersion: minimum,
    );

    expect(
      catalog.profiles.map((summary) => summary.id).toSet(),
      {first.profileId, second.profileId, third.profileId},
    );
    expect(catalog.activeProfileId, third.profileId);
    expect(catalog.activeSummary?.id, third.profileId);
    expect(catalog.stateVersion.generation, 4);

    await expectLater(
      client.listProfiles(
        minimumStateVersion: CoreStateVersionView(
          lineage: minimum.lineage,
          generation: 5,
        ),
      ),
      throwsA(
        isA<NetPilotControlV1Exception>()
            .having((error) => error.retryable, 'retryable', isTrue)
            .having(
              (error) => error.code,
              'code',
              common.ErrorCode.ERROR_CODE_CONFLICT,
            )
            .having(
          (error) => error.fieldViolations.keys,
          'field violations',
          ['list_profiles.minimum_state_version'],
        ),
      ),
    );
  });

  test('mock OP130 reads the independent full profile record with exact fences',
      () async {
    final client = testMockControlV1Client();
    const content = '''
proxies:
  - name: node-a
    type: ss
proxy-groups:
  - name: AUTO
    type: select
rules:
  - MATCH,AUTO
''';
    final saved = await client.saveProfile(
      content,
      sourceName: 'detail.yaml',
    );
    final catalogBefore = await client.listProfiles();
    final summary = catalogBefore.profiles.single;

    final detail = await client.getProfileDetail(
      saved.profileId,
      expectedContentSha256: summary.contentSha256,
      minimumStateVersion: saved.stateVersion,
    );
    final catalogAfter = await client.listProfiles();

    expect(detail.profile.id, saved.profileId);
    expect(detail.profile.contentSha256, summary.contentSha256);
    expect(detail.profile.contentSizeBytes, content.length);
    expect(
      detail.profile.nodes.map((node) => node.displayName),
      ['node-a'],
    );
    expect(
      detail.profile.proxyGroups.map((group) => group.name),
      ['AUTO'],
    );
    expect(detail.updatedAt, greaterThan(0));
    expect(detail.stateVersion, saved.stateVersion);
    expect(catalogAfter.stateVersion, catalogBefore.stateVersion);

    await expectLater(
      client.getProfileDetail(
        saved.profileId,
        expectedContentSha256:
            'sha256:0000000000000000000000000000000000000000000000000000000000000000',
        minimumStateVersion: saved.stateVersion,
      ),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
  });

  test('mock stable-ID update never upserts an unknown profile', () async {
    final client = testMockControlV1Client();

    await expectLater(
      client.saveProfile(
        'rules: []',
        sourceName: 'unknown.yaml',
        profileId: 'profile_000000000000000000000000000000ff',
        expectedProfileContentSha256:
            'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
      ),
      throwsA(isA<NetPilotControlV1Exception>()),
    );
    expect((await client.listProfiles()).profiles, isEmpty);
  });

  test('mock OP214 snapshots advance once per write and stay stable on reads',
      () async {
    final client = testMockControlV1Client();
    final initial = await client.getTunnelStatus();
    final repeatedInitial = await client.getTunnelStatus();
    final picked = await client.pickProfileFile();
    final profileId = await client.saveStagedProfile(
      picked!.contentLease,
      sourceName: picked.sourceName,
    );
    await client.releaseProfileContent(picked.contentLease);

    expect(
      repeatedInitial.lifecycle.hostStateVersion,
      initial.lifecycle.hostStateVersion,
    );

    final start = await client.startTunnel(
      profileId.profileId,
      expectedTunnel: const TunnelSessionExpectationView.absent(),
      expectedHostStateVersion: initial.lifecycle.hostStateVersion!,
    );
    final startedVersion = start.tunnel.lifecycle.hostStateVersion!;
    final startedCursor = start.tunnel.lifecycle.sessionCursor!;

    expect(
      startedVersion.generation,
      initial.lifecycle.hostStateVersion!.generation + 1,
    );

    final firstRunningRead = await client.getTunnelStatus();
    final secondRunningRead = await client.getTunnelStatus();

    expect(firstRunningRead.lifecycle.hostStateVersion, startedVersion);
    expect(secondRunningRead.lifecycle.hostStateVersion, startedVersion);
    expect(firstRunningRead.lifecycle.sessionCursor, startedCursor);
    expect(secondRunningRead.lifecycle.sessionCursor, startedCursor);

    final stop = await client.stopTunnel(
      expectedTunnel: startedCursor,
      reason: TunnelStopReasonView.user,
      expectedHostStateVersion: startedVersion,
    );
    final stoppingVersion = stop.tunnel.lifecycle.hostStateVersion!;

    expect(stop.tunnel.lifecycle.state, TunnelLifecycleStateView.stopping);
    expect(stop.tunnel.lifecycle.sessionCursor, startedCursor);
    expect(stoppingVersion.generation, startedVersion.generation + 1);

    final stopped = await client.getTunnelStatus();
    final repeatedStopped = await client.getTunnelStatus();

    expect(stopped.lifecycle.state, TunnelLifecycleStateView.stopped);
    final stoppedCursor = stopped.lifecycle.sessionCursor!;
    expect(stoppedCursor.opaqueId, isNot(startedCursor.opaqueId));
    expect(stoppedCursor.generation, startedCursor.generation + 1);
    expect(stoppedCursor.revision, 1);
    expect(stoppedCursor.updatedAt, greaterThan(startedCursor.updatedAt));
    expect(
      stopped.lifecycle.hostStateVersion!.generation,
      stoppingVersion.generation + 1,
    );
    expect(
      repeatedStopped.lifecycle.hostStateVersion,
      stopped.lifecycle.hostStateVersion,
    );
    expect(repeatedStopped.lifecycle.sessionCursor, stoppedCursor);
  });

  test('mock OP218 defaults are typed and preserve nullable presence',
      () async {
    final client = testMockControlV1Client();

    final diagnostics = await client.getHostDiagnostics();

    expect(diagnostics.app?.applicationId, 'app.netpilot.android');
    expect(diagnostics.ui?.telemetryOwner?.isHealthy, isTrue);
    expect(diagnostics.android?.os?.sdkInt, 35);
    expect(diagnostics.android?.device?.supportedAbis, ['arm64-v8a']);
    expect(diagnostics.ui?.currentSession?.sessionId, isNull);
    expect(diagnostics.ui?.currentSession?.lifecycle, isNull);
    expect(diagnostics.ui?.currentSession?.tunnelState, isNull);
  });

  test('mock OP214 and OP218 keep independent state truths', () async {
    final client = testMockControlV1Client();
    final tunnelBefore = await client.getTunnelStatus();
    final diagnosticsBefore = await client.getHostDiagnostics();

    MockBridge.seedAndroidProcessExit(
      reason: 'anr',
      reasonCode: 6,
      description: 'typed diagnostic seed',
    );

    final tunnelAfterDiagnosticWrite = await client.getTunnelStatus();
    final seededDiagnostics = await client.getHostDiagnostics();

    expect(
      tunnelAfterDiagnosticWrite.lifecycle.hostStateVersion,
      tunnelBefore.lifecycle.hostStateVersion,
    );
    expect(
      tunnelAfterDiagnosticWrite.lifecycle.session,
      tunnelBefore.lifecycle.session,
    );
    expect(seededDiagnostics.android?.recentApplicationExits, hasLength(1));
    expect(
      seededDiagnostics.android?.recentApplicationExits.single.description,
      'typed diagnostic seed',
    );

    MockBridge.setTunnelStatus(
      state: TunnelLifecycleStateView.running,
      serviceActive: true,
    );

    final diagnosticsAfterTunnelWrite = await client.getHostDiagnostics();

    expect(
      diagnosticsAfterTunnelWrite.ui?.currentSession?.heartbeatCount,
      diagnosticsBefore.ui?.currentSession?.heartbeatCount,
    );
    expect(
      diagnosticsAfterTunnelWrite
          .android?.recentApplicationExits.single.description,
      'typed diagnostic seed',
    );
  });

  test('mock OP218 rotates typed UI sessions on heartbeat ownership change',
      () async {
    final client = testMockControlV1Client();

    await _reportHeartbeat(
      client,
      sessionId: 'session-a',
      clientTimeMs: 10000,
      frameCount: 10,
      pointerDownCount: 1,
      pointerAt: 9990,
    );
    await _reportHeartbeat(
      client,
      sessionId: 'session-b',
      clientTimeMs: 12000,
      frameCount: 2,
      pointerDownCount: 0,
      pointerAt: 0,
    );

    final diagnostics = await client.getHostDiagnostics();
    final ui = diagnostics.ui!;

    expect(ui.currentSession?.sessionId, 'session-b');
    expect(ui.currentSession?.lifecycle, UiLifecycleStateView.resumed);
    expect(ui.currentSession?.tunnelState, TunnelLifecycleStateView.running);
    expect(ui.previousSession?.sessionId, 'session-a');
    expect(ui.previousSession?.restartGapMs, 2000);
    expect(ui.previousFrames?.frameCount, 10);
    expect(ui.previousInput?.pointerDownCount, 1);
    expect(ui.previousInput?.lastPointerKind, UiPointerEventKindView.down);
    expect(ui.previousInput?.lastPointerAgeMs, 2010);
  });

  test('mock binary host commits an edited runtime policy', () async {
    final client = testMockControlV1Client();
    final picked = await client.pickProfileFile();
    final profileId = await client.saveStagedProfile(
      picked!.contentLease,
      sourceName: picked.sourceName,
    );
    await client.releaseProfileContent(picked.contentLease);
    final commit = await client.upsertRuntimePolicy(
      profileId.profileId,
      RuntimePolicyView(
        enabled: true,
        candidatePaths: [PathRefView(type: 'proxy_group', name: 'AUTO')],
        strategy: 'manual_order',
        logLevel: 'error',
        cacheTtlSeconds: 86400,
        suspectThreshold: 3,
        probeTimeoutMs: 10000,
        probeExpected: 'auto',
        bandwidthBytes: 2 * 1024 * 1024,
      ),
    );
    final runtime = await client.getRuntimeConfig(
      profileId.profileId,
      observationLimit: 10,
      metricSampleLimit: 10,
      changeHistoryLimit: 10,
    );

    expect(commit.stateVersion, runtime.stateVersion);
    expect(runtime.runtimePolicy.strategy, 'manual_order');
    expect(runtime.runtimePolicy.candidatePaths.single.name, 'AUTO');
  });
}

Future<void> _reportHeartbeat(
  MockNetPilotControlV1Client client, {
  required String sessionId,
  required int clientTimeMs,
  required int frameCount,
  required int pointerDownCount,
  required int pointerAt,
}) async {
  await client.reportHeartbeat(
    clientTimeMs: clientTimeMs,
    sessionId: sessionId,
    sequence: 1,
    tabIndex: 2,
    busy: false,
    busyPhase: '',
    runtimeRefreshInProgress: false,
    startupSelfTestInProgress: false,
    exportDiagnosticsInProgress: false,
    lifecycle: 'resumed',
    tunnelStatus: 'running',
    eventLoopLagMs: 3,
    maxEventLoopLagMs: 5,
    skippedCount: 0,
    frameCount: frameCount,
    frameSlowCount: 1,
    frameFrozenCount: 0,
    frameMaxBuildMs: 8,
    frameMaxRasterMs: 9,
    frameMaxTotalMs: 17,
    frameLastSlowAt: clientTimeMs - 5,
    inputPointerDownCount: pointerDownCount,
    inputPointerUpCount: 0,
    inputPointerCancelCount: 0,
    inputLastPointerDownAt: pointerAt,
    inputLastPointerUpAt: 0,
    inputLastPointerCancelAt: 0,
    inputLastPointerAt: pointerAt,
    inputLastPointerKind: pointerAt == 0 ? '' : 'down',
    reason: 'periodic',
  );
}
