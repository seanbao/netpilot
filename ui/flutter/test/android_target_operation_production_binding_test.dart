import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/platform/android/android_control_v1_host_binding.dart';

import 'support/control_v1_test_support.dart';

const _now = 1735689600000;

void main() {
  test(
      'production binding negotiates before the startup intent read and verification context',
      () async {
    final host = _TargetHost();
    final client = host.client();
    final slot = await client.targetOperationIntentClient.read();
    expect(slot.revision, 'pti1_empty');
    expect(slot.intent, isNull);
    final context =
        await client.targetVerificationClient!.context('profile-home');
    expect(context.facts.disposition, 'ready');
    expect(
        host.requests.first.negotiate.requestedOperations,
        containsAll([
          common.Operation.OPERATION_TARGET_OPERATION_INTENT,
          common.Operation.OPERATION_VERIFY_RUNTIME_TARGET,
          common.Operation.OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS,
          common.Operation.OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR,
          common.Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
          common.Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
          common.Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
          common.Operation.OPERATION_READ_PROFILE_REPAIR_INPUTS,
          common.Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
        ]));
    expect(host.requests.where((r) => r.hasNegotiate()), hasLength(1));
    final executes = host.requests.where((r) => r.hasExecute()).toList();
    expect(executes, hasLength(2));
    expect(executes.first.execute.targetOperationIntent.read, isTrue);
    expect(executes.last.execute.verifyRuntimeTarget.hasContext(), isTrue);
    expect(executes.every((r) => !r.hasMutationRef()), isTrue);
  });

  test('a host without OP227 cannot be treated as an empty durable slot',
      () async {
    final host = _TargetHost(enableIntents: false);
    await expectLater(host.client().targetOperationIntentClient.read(),
        throwsA(isA<NetPilotControlV1Exception>()));
    expect(host.requests.where((r) => r.hasExecute()), isEmpty);
  });

  test(
      'lost OP227 read response is not replayed or converted into an empty slot',
      () async {
    final host = _TargetHost(loseIntentResponse: true);
    await expectLater(host.client().targetOperationIntentClient.read(),
        throwsA(isA<Exception>()));
    expect(host.requests.where((r) => r.hasExecute()), hasLength(1));
  });
}

/// Uses the real production operation inventory and full client execution gate.
/// The Host advertises only requested operations, as Android's dispatcher does.
class _TargetHost {
  _TargetHost({this.enableIntents = true, this.loseIntentResponse = false});
  final bool enableIntents;
  final bool loseIntentResponse;
  final requests = <pb.RequestEnvelope>[];
  int _sequence = 0;

  NetPilotControlV1Client client() => NetPilotControlV1Client(
      hostBinding:
          AndroidControlV1HostBinding.production().withExchange(exchange),
      nowMs: () => _now,
      requestId: () => 'target-production-${++_sequence}');

  Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
    final request = pb.RequestEnvelope.fromBuffer(bytes);
    requests.add(request);
    final response = pb.ResponseEnvelope(
        protocolVersion: netPilotProtocolVersion,
        schemaFingerprint: netPilotSchemaFingerprint,
        requestId: request.requestId,
        completedUnixMs: Int64(_now + 1));
    if (request.hasNegotiate()) {
      expect(timeout, const Duration(seconds: 60));
      response.negotiate = common.NegotiateResponse(
          selectedProtocolVersion: netPilotProtocolVersion,
          schemaFingerprint: netPilotSchemaFingerprint,
          platform: common.Platform.PLATFORM_ANDROID,
          features: ['binary_exchange'],
          limits: common.TransportLimits(
              maxRequestBytes: 65536,
              maxResponseBytes: 2097152,
              maxInFlightRequests: 2,
              defaultDeadlineMs: 5000),
          operations: request.negotiate.requestedOperations.map((op) {
            final enabled = androidControlV1RequiredOperations.contains(op) ||
                op == common.Operation.OPERATION_VERIFY_RUNTIME_TARGET ||
                (op == common.Operation.OPERATION_TARGET_OPERATION_INTENT &&
                    enableIntents);
            final artifact =
                op == common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT ||
                    op == common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT;
            return common.OperationCapability(
                operation: op,
                owner: op.value >= 100 && op.value < 200
                    ? common.OperationOwner.OPERATION_OWNER_CORE
                    : common.OperationOwner.OPERATION_OWNER_PLATFORM_HOST,
                enabled: enabled,
                cancellable: false,
                mutationRefRequired: _mutations.contains(op),
                maxRequestBytes: enabled ? 65536 : 0,
                maxResponseBytes: enabled ? 2097152 : 0,
                tunnelArtifactHostExecutionCapability: artifact
                    ? testTunnelArtifactHostExecutionCapability()
                    : null);
          }));
    } else if (request.execute.hasTargetOperationIntent()) {
      expect(request.execute.targetOperationIntent.hasRead(), isTrue);
      if (loseIntentResponse) throw const FormatException('response lost');
      response.execute = pb.ExecuteResponse(
          targetOperationIntent: pb.TargetOperationIntentResponse(
              snapshot:
                  pb.TargetOperationIntentSnapshot(revision: 'pti1_empty')));
    } else if (request.execute.hasVerifyRuntimeTarget()) {
      expect(request.execute.verifyRuntimeTarget.hasContext(), isTrue);
      response.execute = (pb.ResponseEnvelope()
            ..mergeFromProto3Json(jsonDecode(File(
                    '../../contracts/netpilot/v1/testdata/verify_runtime_target/context.response.json')
                .readAsStringSync())))
          .execute;
    } else {
      fail('unexpected operation ${request.execute.whichOperation()}');
    }
    return response.writeToBuffer();
  }
}

const _mutations = <common.Operation>{
  common.Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
  common.Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
  common.Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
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
  common.Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
  common.Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
  common.Operation.OPERATION_START_TUNNEL,
  common.Operation.OPERATION_STOP_TUNNEL,
  common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
  common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
  common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
  common.Operation.OPERATION_APPLY_PROFILE_UPDATE,
  common.Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
  common.Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
};
