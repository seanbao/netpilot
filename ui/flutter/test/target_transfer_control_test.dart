import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/target_operation_outcome.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/control_v1_target_transfer_control.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'support/enhancement_cache_fixtures.dart';
import 'support/control_v1_test_support.dart';

pb.ExecuteRequest transferCommand({bool paused = true, Int64? revision}) =>
    pb.ExecuteRequest(
        setRuntimeTargetTransferPaused:
            pb.SetRuntimeTargetTransferPausedRequest(
                profileId: 'profile-a',
                target: enhancementCacheTarget(cacheTarget),
                expectedConfigurationRevision: cacheHash('d'),
                expectedControlRevision: revision ?? Int64.ZERO,
                paused: paused));

pb.RuntimeTargetTransferControlMutationResult transferResult(
        PreparedTargetTransferControlMutation command) =>
    pb.RuntimeTargetTransferControlMutationResult(
        configurationRevision: command.request.expectedConfigurationRevision,
        previousControlRevision: command.request.expectedControlRevision,
        controlRevision: command.request.expectedControlRevision + Int64.ONE,
        target: command.request.target.deepCopy(),
        paused: command.paused,
        appliesToNewConnections: true);

pb.RuntimeTargetTransferControlMutationResponse transferCommit(
        PreparedTargetTransferControlMutation command) =>
    pb.RuntimeTargetTransferControlMutationResponse(
        profileId: command.profileId,
        mutation: common.MutationReceipt(
            ref: command.handle.toProto(),
            state: common.MutationState.MUTATION_STATE_COMMITTED,
            stateVersion: cacheVersion(),
            terminalUnixMs: Int64(cacheNow)),
        result: transferResult(command));

class TransferFixtureClient implements TargetTransferControlClientPort {
  int prepares = 0, sends = 0, queries = 0;
  Object? sendError;
  PreparedTargetTransferControlMutation? lastPrepared, lastQueried;
  common.MutationState queryState =
      common.MutationState.MUTATION_STATE_COMMITTED;
  @override
  PreparedTargetTransferControlMutation prepare(pb.ExecuteRequest command) {
    prepares++;
    return lastPrepared = PreparedTargetTransferControlMutation(
        command,
        cacheHandle(
            common.Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
            targetTransferControlFingerprint(command)));
  }

  @override
  Future<pb.RuntimeTargetTransferControlMutationResponse> sendPrepared(
      PreparedTargetTransferControlMutation command,
      {required Future<void> Function() persistBeforeSend}) async {
    await persistBeforeSend();
    sends++;
    if (sendError != null) throw sendError!;
    return transferCommit(command);
  }

  @override
  Future<pb.QueryMutationResponse> query(
      PreparedTargetTransferControlMutation command) async {
    queries++;
    lastQueried = command;
    return pb.QueryMutationResponse(
        receipt: common.MutationReceipt(
            ref: command.handle.toProto(),
            state: queryState,
            stateVersion:
                queryState == common.MutationState.MUTATION_STATE_NOT_FOUND
                    ? null
                    : cacheVersion(),
            terminalUnixMs:
                queryState == common.MutationState.MUTATION_STATE_COMMITTED
                    ? Int64(cacheNow)
                    : Int64.ZERO),
        committedProfileId:
            queryState == common.MutationState.MUTATION_STATE_COMMITTED
                ? command.profileId
                : null,
        targetTransferControl:
            queryState == common.MutationState.MUTATION_STATE_COMMITTED
                ? transferResult(command)
                : null);
  }
}

class TransferTransport {
  final commands = <pb.ExecuteRequest>[];
  final handles = <NetPilotMutationHandle?>[];
  pb.ExecuteResponse Function(pb.ExecuteRequest)? respond;
  Object? failure;
  Future<pb.ExecuteResponse> execute(common.Operation operation,
      pb.ExecuteRequest request, pb.ExecuteResponse_Result expected,
      {bool mutation = false,
      Duration? timeout,
      NetPilotMutationHandle? resumeHandle,
      ProfileContentLeaseView? profileContentLease,
      void Function(pb.ExecuteResponse)? validateMutationResult}) async {
    commands.add(request.deepCopy());
    handles.add(resumeHandle);
    if (failure != null) throw failure!;
    final response = respond!(request);
    expect(response.whichResult(), expected);
    validateMutationResult?.call(response);
    return response;
  }

  ControlV1TargetTransferControlClient get client =>
      ControlV1TargetTransferControlClient(execute, prepareHandle: cacheHandle);
}

class BinaryTransferHost {
  final requests = <pb.RequestEnvelope>[];
  bool loseAcknowledgement = true;
  pb.RuntimeTargetTransferControlMutationResponse? committed;
  static final operations = [
    common.Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
    common.Operation.OPERATION_QUERY_MUTATION,
    common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
    common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
  ];
  NetPilotControlV1Client client() => NetPilotControlV1Client(
      nowMs: () => cacheNow,
      hostBinding: ControlV1HostBinding(
          platform: common.Platform.PLATFORM_ANDROID,
          exchange: exchange,
          inlineProfileSourceName: 'test',
          negotiationTimeout: const Duration(seconds: 5),
          requiredOperations: operations,
          optionalOperations: []));
  Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
    final request = pb.RequestEnvelope.fromBuffer(bytes);
    final response = pb.ResponseEnvelope(
        protocolVersion: 1,
        schemaFingerprint: netPilotSchemaFingerprint,
        requestId: request.requestId,
        completedUnixMs: Int64(cacheNow),
        traceContext: request.hasTraceContext() ? request.traceContext : null);
    if (request.hasNegotiate()) {
      response.negotiate = common.NegotiateResponse(
          selectedProtocolVersion: 1,
          schemaFingerprint: netPilotSchemaFingerprint,
          platform: common.Platform.PLATFORM_ANDROID,
          coreVersion: 'test',
          platformVersion: 'test',
          diagnosticSchemaVersion: 11,
          features: ['binary_exchange'],
          limits: common.TransportLimits(
              maxRequestBytes: 65536,
              maxResponseBytes: 2097152,
              maxInFlightRequests: 2,
              defaultDeadlineMs: 5000),
          operations: operations.map((op) => common.OperationCapability(
              operation: op,
              owner: common.OperationOwner.OPERATION_OWNER_CORE,
              enabled: true,
              mutationRefRequired: op ==
                  common.Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
              tunnelArtifactHostExecutionCapability: op ==
                          common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT ||
                      op == common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT
                  ? testTunnelArtifactHostExecutionCapability()
                  : null,
              maxRequestBytes: 65536,
              maxResponseBytes: 2097152)));
    } else {
      requests.add(request.deepCopy());
      if (request.execute.hasQueryMutation()) {
        response.execute = pb.ExecuteResponse(
            queryMutation: pb.QueryMutationResponse(
                receipt: committed!.mutation,
                committedProfileId: committed!.profileId,
                targetTransferControl: committed!.result));
      } else {
        final command = PreparedTargetTransferControlMutation(
            request.execute, NetPilotMutationHandle(request.mutationRef));
        committed = transferCommit(command);
        if (loseAcknowledgement) throw TimeoutException('commit reply lost');
        response.execute =
            pb.ExecuteResponse(setRuntimeTargetTransferPaused: committed);
      }
    }
    return response.writeToBuffer();
  }
}

void main() {
  test(
      'production binary client sends OP165 once and recovers exact original Ref',
      () async {
    final host = BinaryTransferHost();
    final client = host.client().targetTransferControl;
    final command = client.prepare(transferCommand(paused: false));
    var persisted = false;
    await expectLater(
        client.sendPrepared(command, persistBeforeSend: () async {
          persisted = true;
        }),
        throwsA(isA<NetPilotMutationPendingException>()));
    expect(persisted, true);
    expect(host.requests, hasLength(1));
    await client.query(command);
    expect(host.requests, hasLength(2));
    expect(
        host.requests.last.execute.queryMutation.ref, command.handle.toProto());
    expect(host.requests.last.hasMutationRef(), false);
    expect(
        host.requests
            .where((r) => r.execute.hasSetRuntimeTargetTransferPaused()),
        hasLength(1));
  });
  test(
      'explicit false and zero CAS have canonical fingerprint; protocol is part of the exact target',
      () {
    final command = transferCommand(paused: false);
    final json =
        '{"expected_configuration_revision":"${cacheHash('d')}","expected_control_revision":0,"paused":false,"profile_id":"profile-a","target":{"family":"any","kind":"domain","port":443,"protocol":"tcp","value":"files.example.test"}}';
    expect(targetTransferControlFingerprint(command),
        'sha256:${sha256.convert(utf8.encode(json))}');
    final udp = command.deepCopy()
      ..setRuntimeTargetTransferPaused.target.protocol = 'udp';
    expect(targetTransferControlFingerprint(udp),
        isNot(targetTransferControlFingerprint(command)));
    for (final mutate
        in <void Function(pb.SetRuntimeTargetTransferPausedRequest)>[
      (c) => c.clearPaused(),
      (c) => c.clearExpectedControlRevision(),
      (c) => c.expectedControlRevision = Int64(-1),
      (c) => c.target.protocol = 'sctp',
      (c) => c.target.port = 0,
      (c) => c.expectedConfigurationRevision = '',
    ]) {
      final invalid = command.deepCopy();
      mutate(invalid.setRuntimeTargetTransferPaused);
      expect(() => targetTransferControlFingerprint(invalid),
          throwsA(isA<NetPilotControlV1Exception>()));
    }
  });

  test(
      'pre-send failure is zero Execute; lost result only queries original Ref',
      () async {
    final transport = TransferTransport();
    final client = transport.client;
    final command = client.prepare(transferCommand(paused: false));
    await expectLater(
        client.sendPrepared(command, persistBeforeSend: () async {
          throw StateError('owner changed');
        }),
        throwsStateError);
    expect(transport.commands, isEmpty);
    transport.failure = TimeoutException('lost acknowledgement');
    await expectLater(
        client.sendPrepared(command, persistBeforeSend: () async {}),
        throwsA(isA<TimeoutException>()));
    expect(transport.commands, hasLength(1));
    transport.failure = null;
    transport.respond = (_) => pb.ExecuteResponse(
        queryMutation: pb.QueryMutationResponse(
            receipt: transferCommit(command).mutation,
            committedProfileId: command.profileId,
            targetTransferControl: transferResult(command)));
    await client.query(command);
    expect(transport.commands, hasLength(2));
    expect(transport.commands.last.queryMutation.ref, command.handle.toProto());
    expect(transport.handles.last, isNull);
    expect(
        transport.commands.where((c) => c.hasSetRuntimeTargetTransferPaused()),
        hasLength(1));
  });

  test(
      'compact query rejects different identity, CAS, bool absence and unrelated result',
      () async {
    for (final mutate in <void Function(pb.QueryMutationResponse)>[
      (r) => r.receipt.ref.logicalId =
          'm1:$cacheNow:${cacheNow + 60000}:${'b' * 32}',
      (r) => r.committedProfileId = 'profile-b',
      (r) => r.clearTargetTransferControl(),
      (r) => r.targetTransferControl.target.port = 8443,
      (r) => r.targetTransferControl.previousControlRevision = Int64(1),
      (r) => r.targetTransferControl.controlRevision = Int64(9),
      (r) => r.targetTransferControl.clearPaused(),
      (r) => r.targetTransferControl.paused = false,
      (r) => r.targetTransferControl.appliesToNewConnections = false,
      (r) => r.enhancementTargetCache =
          pb.RuntimeEnhancementTargetCacheMutationResult(),
    ]) {
      final transport = TransferTransport(), client = transport.client;
      final command = client.prepare(transferCommand());
      final query = pb.QueryMutationResponse(
          receipt: transferCommit(command).mutation,
          committedProfileId: command.profileId,
          targetTransferControl: transferResult(command));
      mutate(query);
      transport.respond = (_) => pb.ExecuteResponse(queryMutation: query);
      await expectLater(
          client.query(command), throwsA(isA<NetPilotControlV1Exception>()));
    }
  });

  test('frozen pending command restores endpoint and original Ref', () {
    final client = TransferFixtureClient();
    final prepared = client.prepare(transferCommand(paused: false));
    final pending =
        PendingTargetOperationView.transferControl(command: prepared);
    final restored = PendingTargetOperationView(
        pb.TargetOperationIntent.fromBuffer(pending.facts.writeToBuffer()));
    expect(restored.isTransferControl, true);
    expect(restored.profileId, 'profile-a');
    expect(restored.endpoint, cacheTarget);
    expect(restored.transferControlCommand.paused, false);
    expect(restored.transferControlCommand.handle.toProto(),
        prepared.handle.toProto());
    expect(restored.facts.isFrozen, true);
    expect(restored.contentSha256, pending.contentSha256);
  });

  test(
      'owner loss after durable save is locally unsent; restored metadata is query only',
      () async {
    var current = true;
    final store = CacheIntentStore()..afterCreate = () => current = false;
    final client = TransferFixtureClient();
    final owner = TargetOperationCoordinator(
        store: store,
        clearClient: null,
        verificationClient: null,
        transferControlClient: client);
    await owner.refresh();
    await expectLater(
        owner.changeTransferControl(transferCommand(),
            profileDisplayName: 'Original', canSendReviewed: () => current),
        throwsStateError);
    expect(store.creates, 1);
    expect(client.sends, 0);
    expect(owner.locallyUnsent, true);
    client.queryState = common.MutationState.MUTATION_STATE_NOT_FOUND;
    final original = store.snapshot.intent!.transferControlCommand;
    final recovered = TargetOperationCoordinator(
        store: store,
        clearClient: null,
        verificationClient: null,
        transferControlClient: client);
    await recovered.refresh();
    expect(recovered.locallyUnsent, false);
    expect(client.lastQueried!.handle.toProto(), original.handle.toProto());
    expect(client.sends, 0);
    expect(recovered.canEndUnconfirmed, true);
    expect(store.deletes, 0);
  });

  test('sent unknown cannot be resent and committed receipt cannot regress',
      () async {
    final store = CacheIntentStore();
    final client = TransferFixtureClient()
      ..sendError = TimeoutException('lost');
    final owner = TargetOperationCoordinator(
        store: store,
        clearClient: null,
        verificationClient: null,
        transferControlClient: client);
    await owner.refresh();
    await expectLater(
        owner.changeTransferControl(transferCommand(paused: false),
            profileDisplayName: 'Original', canSendReviewed: () => true),
        throwsA(isA<TimeoutException>()));
    expect(client.sends, 1);
    expect(owner.canCreate, false);
    await owner.refresh();
    expect(owner.confirmedTerminal, true);
    expect(TargetOperationOutcome.from(owner),
        TargetOperationOutcome.transferResumed);
    client.queryState = common.MutationState.MUTATION_STATE_UNKNOWN;
    await owner.refresh();
    expect(owner.confirmedTerminal, true);
    expect(client.sends, 1);
    expect(store.deletes, 0);
  });
}
