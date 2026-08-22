import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/control_v1_persistent_repair_contract.dart';
import 'package:netpilot/bridge/control_v1_persistent_repair_mutations.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'support/control_v1_test_support.dart';

const now = 1800000000000;
String h([String c = 'a']) => 'sha256:${c * 64}';
pb.ExecuteRequest apply({String profile = 'p'}) => pb.ExecuteRequest(
    applyRuntimePersistentRepair: pb.ApplyRuntimePersistentRepairRequest(
        profileId: profile,
        previewId: 'prp1:${'b' * 32}',
        previewSha256: h('b'),
        expectedCollectionRevision: h(),
        acknowledgeExpandedScope: false,
        acknowledgePriority: false));
pb.ExecuteRequest revoke({Int64? revision}) => pb.ExecuteRequest(
    revokeRuntimePersistentRepair: pb.RevokeRuntimePersistentRepairRequest(
        profileId: 'p',
        recordId: 'prr1:${'a' * 32}',
        expectedRecordRevision: revision ?? Int64(-2),
        expectedRecordSha256: h(),
        expectedCollectionRevision: h()));

class PersistentWireHost {
  Int64 resultRevision = Int64(-1);
  pb.ExecuteResponse? Function(pb.ExecuteRequest)? readResponse;
  bool dropResponses = false,
      wrongRecord = false,
      wrongProfile = false,
      omitResult = false;
  final commands = <pb.RequestEnvelope>[];
  common.MutationReceipt? receipt;
  pb.RuntimePersistentRepairMutationResult? result;
  final operations = [
    ...persistentRepairMutationOperations,
    common.Operation.OPERATION_QUERY_MUTATION,
    common.Operation.OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS,
    common.Operation.OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR,
    common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
    common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
  ];
  NetPilotControlV1Client client() => NetPilotControlV1Client(
      nowMs: () => now,
      hostBinding: ControlV1HostBinding(
          platform: common.Platform.PLATFORM_ANDROID,
          exchange: exchange,
          inlineProfileSourceName: 'test',
          negotiationTimeout: const Duration(seconds: 5),
          requiredOperations: operations,
          optionalOperations: []));
  Future<Uint8List> exchange(Uint8List raw, Duration timeout) async {
    final request = pb.RequestEnvelope.fromBuffer(raw);
    final response = pb.ResponseEnvelope(
        protocolVersion: 1,
        schemaFingerprint: netPilotSchemaFingerprint,
        requestId: request.requestId,
        completedUnixMs: Int64(now),
        traceContext: request.hasTraceContext() ? request.traceContext : null);
    if (request.hasNegotiate()) {
      response.negotiate = common.NegotiateResponse(
          selectedProtocolVersion: 1,
          schemaFingerprint: netPilotSchemaFingerprint,
          platform: common.Platform.PLATFORM_ANDROID,
          platformVersion: 'test',
          coreVersion: 'test',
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
              cancellable: false,
              mutationRefRequired:
                  persistentRepairMutationOperations.contains(op),
              maxRequestBytes: 65536,
              maxResponseBytes: 2097152,
              tunnelArtifactHostExecutionCapability: op ==
                          common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT ||
                      op == common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT
                  ? testTunnelArtifactHostExecutionCapability()
                  : null)));
      return response.writeToBuffer();
    }
    commands.add(request.deepCopy());
    final command = request.execute;
    final read = readResponse?.call(command);
    if (read != null) {
      expect(request.hasMutationRef(), isFalse);
      response.execute = read;
      return response.writeToBuffer();
    }
    if (isPersistentRepairMutation(command)) {
      expect(request.hasMutationRef(), isTrue);
      expect(request.mutationRef.payloadFingerprint,
          persistentRepairMutationFingerprint(command));
      receipt = common.MutationReceipt(
          ref: request.mutationRef,
          state: common.MutationState.MUTATION_STATE_COMMITTED,
          stateVersion: common.StateVersion(
              lineage: 's1:${'a' * 32}', generation: Int64(8)),
          terminalUnixMs: Int64(now));
      result = pb.RuntimePersistentRepairMutationResult(
          profileId: persistentRepairMutationProfile(command),
          recordId: command.hasSetRuntimePersistentRepairEnabled()
              ? command.setRuntimePersistentRepairEnabled.recordId
              : command.hasRevokeRuntimePersistentRepair()
                  ? command.revokeRuntimePersistentRepair.recordId
                  : 'prr1:${'a' * 32}',
          recordRevision: resultRevision,
          recordSha256: h(),
          collectionRevision: h('b'),
          collectionEpoch: resultRevision,
          state: command.hasSetRuntimePersistentRepairEnabled()
              ? (command.setRuntimePersistentRepairEnabled.enabled
                  ? pb.RuntimePersistentRepairState
                      .RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED
                  : pb.RuntimePersistentRepairState
                      .RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED)
              : command.hasApplyRuntimePersistentRepair()
                  ? pb.RuntimePersistentRepairState
                      .RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED
                  : pb.RuntimePersistentRepairState
                      .RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED);
      final reply = pb.RuntimePersistentRepairMutationResponse(
          profileId: result!.profileId, mutation: receipt, result: result);
      response.execute = command.hasSetRuntimePersistentRepairEnabled()
          ? pb.ExecuteResponse(setRuntimePersistentRepairEnabled: reply)
          : command.hasApplyRuntimePersistentRepair()
              ? pb.ExecuteResponse(applyRuntimePersistentRepair: reply)
              : pb.ExecuteResponse(revokeRuntimePersistentRepair: reply);
      if (dropResponses) throw TimeoutException('response lost after commit');
    } else {
      expect(command.hasQueryMutation(), isTrue);
      expect(request.hasMutationRef(), isFalse);
      final r = result!.deepCopy();
      if (wrongRecord) r.recordId = 'prr1:${'f' * 32}';
      if (wrongProfile) r.profileId = 'other';
      response.execute = pb.ExecuteResponse(
          queryMutation: pb.QueryMutationResponse(
              receipt: receipt,
              committedProfileId: result!.profileId,
              persistentRepair: omitResult ? null : r));
    }
    return response.writeToBuffer();
  }
}

void main() {
  test('canonical booleans retain explicit false and unsigned revisions', () {
    final c = canonicalPersistentRepairMutation(apply());
    expect(c,
        '{"acknowledge_expanded_scope":false,"acknowledge_priority":false,"expected_collection_revision":"${h()}","preview_id":"prp1:${'b' * 32}","preview_sha256":"${h('b')}","profile_id":"p"}');
    expect(persistentRepairMutationFingerprint(apply()),
        'sha256:${sha256.convert(utf8.encode(c))}');
    expect(canonicalPersistentRepairMutation(revoke()),
        contains('18446744073709551614'));
    final missing = apply()
      ..applyRuntimePersistentRepair.clearAcknowledgePriority();
    expect(() => canonicalPersistentRepairMutation(missing),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  for (final isApply in [true, false]) {
    test(
        'binary ${isApply ? 'save' : 'revoke'} persists before send and only queries after restart',
        () async {
      final host = PersistentWireHost();
      final port = host.client().persistentRepairMutations;
      final command = isApply ? apply() : revoke();
      final prepared = port.prepare(command);
      command.clear();
      PreparedPersistentRepairMutation? saved;
      final result =
          await port.sendPrepared(prepared, persistBeforeSend: (value) async {
        expect(host.commands, isEmpty);
        saved = PreparedPersistentRepairMutation(
            pb.ExecuteRequest.fromBuffer(value.command.writeToBuffer()),
            NetPilotMutationHandle(value.handle.toProto()));
      });
      expect(result.isFrozen, isTrue);
      final restored = host.client().persistentRepairMutations;
      final query = await restored.query(saved!);
      expect(query.persistentRepair, result.result);
      expect(host.commands.where((r) => isPersistentRepairMutation(r.execute)),
          hasLength(1));
      expect(host.commands.last.execute.queryMutation.ref,
          prepared.handle.toProto());
      expect((await host.client().queryMutation(saved!.handle)).state,
          common.MutationState.MUTATION_STATE_COMMITTED);
    });
  }
  test(
      'storage failure prevents send; lost reply replays only the exact journal reference before query recovery',
      () async {
    final host = PersistentWireHost()..dropResponses = true;
    final port = host.client().persistentRepairMutations;
    final prepared = port.prepare(apply());
    await expectLater(
        port.sendPrepared(prepared, persistBeforeSend: (_) async {
          throw StateError('disk failure');
        }),
        throwsStateError);
    expect(host.commands, isEmpty);
    await expectLater(
        port.sendPrepared(prepared, persistBeforeSend: (_) async {}),
        throwsA(isA<NetPilotMutationPendingException>()));
    expect(
        (await host.client().persistentRepairMutations.query(prepared))
            .persistentRepair
            .profileId,
        'p');
    final sends = host.commands
        .where((r) => isPersistentRepairMutation(r.execute))
        .toList();
    expect(sends, hasLength(2));
    expect(sends.last.mutationRef, sends.first.mutationRef);
    expect(sends.last.execute, sends.first.execute);
  });
  for (final corrupt in ['profile', 'record', 'missing', 'revision']) {
    test('query rejects miscorrelated $corrupt result', () async {
      final host = PersistentWireHost();
      final port = host.client().persistentRepairMutations;
      final prepared = port.prepare(revoke());
      await port.sendPrepared(prepared, persistBeforeSend: (_) async {});
      if (corrupt == 'profile') host.wrongProfile = true;
      if (corrupt == 'record') host.wrongRecord = true;
      if (corrupt == 'missing') host.omitResult = true;
      if (corrupt == 'revision') host.result!.recordRevision = Int64(-2);
      await expectLater(
          port.query(prepared), throwsA(isA<NetPilotControlV1Exception>()));
    });
  }
}
