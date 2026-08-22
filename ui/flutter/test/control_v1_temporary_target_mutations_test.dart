import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/control_v1_temporary_target_contract.dart';
import 'package:netpilot/bridge/control_v1_temporary_target_mutations.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'support/control_v1_test_support.dart';

const now = 1800000000000;
String h([String c = 'a']) => 'sha256:${c * 64}';
pb.ExecuteRequest apply({String profile = 'p'}) => pb.ExecuteRequest(
    applyRuntimeTemporaryTargetRoute:
        pb.ApplyRuntimeTemporaryTargetRouteRequest(
            profileId: profile,
            previewId: 'ttrp1:${'b' * 32}',
            previewSha256: h('b'),
            expectedSlotRevision: h()));
pb.ExecuteRequest revoke({Int64? revision}) => pb.ExecuteRequest(
    revokeRuntimeTemporaryTargetRoute:
        pb.RevokeRuntimeTemporaryTargetRouteRequest(
            profileId: 'p',
            recordId: 'ttr1:${'a' * 32}',
            expectedRecordRevision: revision ?? Int64(-1),
            expectedRecordSha256: h(),
            expectedSlotRevision: h()));

class Host {
  bool dropResponses = false,
      wrongRecord = false,
      wrongProfile = false,
      omitResult = false;
  final commands = <pb.RequestEnvelope>[];
  common.MutationReceipt? receipt;
  pb.RuntimeTemporaryTargetRouteMutationResult? result;
  final operations = [
    ...temporaryTargetMutationOperations,
    common.Operation.OPERATION_QUERY_MUTATION,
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
                  temporaryTargetMutationOperations.contains(op),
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
    if (isTemporaryTargetMutation(command)) {
      expect(request.hasMutationRef(), isTrue);
      expect(request.mutationRef.payloadFingerprint,
          temporaryTargetMutationFingerprint(command));
      receipt = common.MutationReceipt(
          ref: request.mutationRef,
          state: common.MutationState.MUTATION_STATE_COMMITTED,
          stateVersion: common.StateVersion(
              lineage: 's1:${'a' * 32}', generation: Int64(8)),
          terminalUnixMs: Int64(now));
      result = pb.RuntimeTemporaryTargetRouteMutationResult(
          profileId: command.hasApplyRuntimeTemporaryTargetRoute()
              ? command.applyRuntimeTemporaryTargetRoute.profileId
              : command.revokeRuntimeTemporaryTargetRoute.profileId,
          recordId: 'ttr1:${'a' * 32}',
          recordRevision: Int64(-1),
          recordSha256: h(),
          slotRevision: h('b'),
          expiresAtUnixMs: Int64(now + 900000),
          temporaryRoutesEpoch: Int64(-1),
          appliesToNewConnections: true,
          state: command.hasApplyRuntimeTemporaryTargetRoute()
              ? pb.RuntimeTemporaryTargetRouteState
                  .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE
              : pb.RuntimeTemporaryTargetRouteState
                  .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED);
      final reply = pb.RuntimeTemporaryTargetRouteMutationResponse(
          profileId: result!.profileId, mutation: receipt, result: result);
      response.execute = command.hasApplyRuntimeTemporaryTargetRoute()
          ? pb.ExecuteResponse(applyRuntimeTemporaryTargetRoute: reply)
          : pb.ExecuteResponse(revokeRuntimeTemporaryTargetRoute: reply);
      if (dropResponses) throw TimeoutException('response lost after commit');
    } else {
      expect(command.hasQueryMutation(), isTrue);
      expect(request.hasMutationRef(), isFalse);
      final r = result!.deepCopy();
      if (wrongRecord) r.recordId = 'ttr1:${'f' * 32}';
      if (wrongProfile) r.profileId = 'other';
      response.execute = pb.ExecuteResponse(
          queryMutation: pb.QueryMutationResponse(
              receipt: receipt,
              committedProfileId: result!.profileId,
              temporaryTargetRoute: omitResult ? null : r));
    }
    return response.writeToBuffer();
  }
}

void main() {
  test(
      'real Core binary fixtures match Dart canonical commands and compact recovery results',
      () {
    final directory =
        Directory('android/app/src/test/resources/temporary_target_core');
    var mutations = 0, queries = 0;
    for (final file in directory
        .listSync()
        .whereType<File>()
        .where((f) => f.path.endsWith('.request.pb'))) {
      final request = pb.RequestEnvelope.fromBuffer(file.readAsBytesSync());
      final response = pb.ResponseEnvelope.fromBuffer(
          File(file.path.replaceFirst('.request.pb', '.response.pb'))
              .readAsBytesSync());
      if (isTemporaryTargetMutation(request.execute)) {
        expect(temporaryTargetMutationFingerprint(request.execute),
            request.mutationRef.payloadFingerprint);
        validateTemporaryTargetMutationResponse(
            request.execute, response.execute);
        PreparedTemporaryTargetMutation(
            request.execute, NetPilotMutationHandle(request.mutationRef));
        mutations++;
      }
      if (request.execute.hasQueryMutation()) {
        validateTemporaryTargetQuery(response.execute.queryMutation);
        expect(response.execute.queryMutation.receipt.ref,
            request.execute.queryMutation.ref);
        queries++;
      }
    }
    expect(mutations, greaterThanOrEqualTo(4));
    expect(queries, greaterThanOrEqualTo(1));
  });
  test('Go canonical fields quote unicode and preserve uint64 maximum', () {
    final command = apply(profile: '配置<&>😀\u2028x');
    final canonical =
        '{"expected_slot_revision":"${h()}","preview_id":"ttrp1:${'b' * 32}","preview_sha256":"${h('b')}","profile_id":"配置\\u003c\\u0026\\u003e😀\\u2028x"}';
    expect(canonicalTemporaryTargetMutation(command), canonical);
    expect(temporaryTargetMutationFingerprint(command),
        'sha256:${sha256.convert(utf8.encode(canonical))}');
    expect(canonicalTemporaryTargetMutation(revoke()),
        '{"expected_record_revision":18446744073709551615,"expected_record_sha256":"${h()}","expected_slot_revision":"${h()}","profile_id":"p","record_id":"ttr1:${'a' * 32}"}');
    expect(() => canonicalTemporaryTargetMutation(revoke(revision: Int64.ZERO)),
        throwsA(isA<NetPilotControlV1Exception>()));
    expect(temporaryTargetRevisionCovers(Int64(-1), Int64(1)), isTrue);
    expect(temporaryTargetRevisionCovers(Int64(1), Int64(-1)), isFalse);
  });
  for (final isApply in [true, false]) {
    test(
        'binary ${isApply ? 'apply' : 'revoke'} persists before send and restores same historical query',
        () async {
      final host = Host();
      final client = host.client().temporaryTargetMutations;
      final command = isApply ? apply() : revoke();
      final prepared = client.prepare(command);
      command.clear();
      PreparedTemporaryTargetMutation? saved;
      final result =
          await client.sendPrepared(prepared, persistBeforeSend: (value) async {
        expect(host.commands, isEmpty);
        saved = PreparedTemporaryTargetMutation(
            pb.ExecuteRequest.fromBuffer(value.command.writeToBuffer()),
            NetPilotMutationHandle(value.handle.toProto()));
      });
      expect(result.result.appliesToNewConnections, isTrue);
      expect(result.isFrozen, isTrue);
      final restored = host.client().temporaryTargetMutations;
      final query = await restored.query(saved!);
      expect(query.temporaryTargetRoute, result.result);
      expect(query.isFrozen, isTrue);
      expect(
          host.commands
              .where((c) => isTemporaryTargetMutation(c.execute))
              .length,
          1);
      expect(host.commands.last.execute.queryMutation.ref,
          prepared.handle.toProto());
      expect((await host.client().queryMutation(saved!.handle)).state,
          common.MutationState.MUTATION_STATE_COMMITTED);
    });
  }
  test('save failure prevents negotiation and the first mutation invocation',
      () async {
    final host = Host();
    final client = host.client().temporaryTargetMutations;
    await expectLater(
        client.sendPrepared(client.prepare(apply()),
            persistBeforeSend: (_) async {
          throw StateError('save failed');
        }),
        throwsStateError);
    expect(host.commands, isEmpty);
  });
  test(
      'lost replies preserve exact reference through bounded replay and new-client query only',
      () async {
    final host = Host()..dropResponses = true;
    final client = host.client().temporaryTargetMutations;
    final prepared = client.prepare(revoke());
    var saved = 0;
    await expectLater(
        client.sendPrepared(prepared, persistBeforeSend: (_) async {
          saved++;
        }),
        throwsA(isA<NetPilotMutationPendingException>().having(
            (e) => e.handle.toProto(), 'same ref', prepared.handle.toProto())));
    expect(saved, 1);
    expect(host.commands.length, 2);
    expect(
        host.commands.every((c) => c.mutationRef == prepared.handle.toProto()),
        isTrue);
    host.dropResponses = false;
    final reply = await host.client().temporaryTargetMutations.query(prepared);
    expect(reply.receipt.state, common.MutationState.MUTATION_STATE_COMMITTED);
    expect(host.commands.length, 3);
    expect(host.commands.last.execute.hasQueryMutation(), isTrue);
  });
  test(
      'altered commands and missing or mismatched compact outcomes cannot be recovered as success',
      () async {
    final host = Host();
    final client = host.client().temporaryTargetMutations;
    final prepared = client.prepare(revoke());
    await client.sendPrepared(prepared, persistBeforeSend: (_) async {});
    expect(
        () => PreparedTemporaryTargetMutation(
            revoke(revision: Int64(1)), prepared.handle),
        throwsA(isA<NetPilotControlV1Exception>()));
    for (final change in [
      () {
        host.wrongRecord = true;
      },
      () {
        host.wrongRecord = false;
        host.wrongProfile = true;
      },
      () {
        host.wrongProfile = false;
        host.omitResult = true;
      }
    ]) {
      change();
      await expectLater(
          client.query(prepared), throwsA(isA<NetPilotControlV1Exception>()));
    }
  });
}
