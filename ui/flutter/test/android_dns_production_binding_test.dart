import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/platform/android/android_control_v1_host_binding.dart';
import 'support/control_v1_test_support.dart';

const _now = 1735689600020;
pb.ReadRuntimeDNSEvidenceResponse _page() => (pb.ResponseEnvelope()
      ..mergeFromProto3Json(jsonDecode(File(
              '../../contracts/netpilot/v1/testdata/read_runtime_dns_evidence/first.response.json')
          .readAsStringSync())))
    .execute
    .readRuntimeDnsEvidence;

void main() {
  test(
      'production binary client negotiates Core145 and Host225 and sends exact immutable ticket',
      () async {
    final host = _DnsWireHost();
    final actual = host.client();
    final bridge = NetPilotBridge(
        controlV1Client: actual, inlineProfileSourceName: 'dns-test');
    final dns = bridge.dnsDiagnosticsClient!;
    final page = await dns.read('profile-home');
    final command =
        dns.prepare(trigger: page.records.single, recoveryId: 'recover:wire');
    expect(host.requests.where((r) => r.hasExecute()), hasLength(1));
    expect(
        host.requests.first.negotiate.requestedOperations,
        containsAll([
          common.Operation.OPERATION_READ_RUNTIME_DNS_EVIDENCE,
          common.Operation.OPERATION_RECOVER_RUNTIME_DNS,
        ]));
    expect(
        host.advertisedOwners[145], common.OperationOwner.OPERATION_OWNER_CORE);
    expect(host.advertisedOwners[225],
        common.OperationOwner.OPERATION_OWNER_PLATFORM_HOST);
    expect((await dns.begin(command)).disposition, 'running');
    await dns.query(command);
    await dns.cancel(command);
    final calls = host.requests.where((r) => r.hasExecute()).toList();
    expect(calls, hasLength(4));
    expect(calls.every((r) => !r.hasMutationRef()), isTrue);
    expect(calls[1].execute.recoverRuntimeDns.begin, command.facts);
    expect(calls[2].execute.recoverRuntimeDns.query, command.facts.ticket);
    expect(calls[3].execute.recoverRuntimeDns.cancel, command.facts.ticket);
    expect(
        calls.every((r) =>
            r.execute.whichOperation() !=
            pb.ExecuteRequest_Operation.fetchProfileSubscription),
        isTrue);
    expect(host.hostRecoveryCalls, 3);
    expect(host.coreEvidenceCalls, 1);
  });

  test('a lost Begin response is sent once by the full negotiated transport',
      () async {
    final host = _DnsWireHost()..loseBegin = true;
    final client = host.client().dnsDiagnosticsClient!;
    final p = await client.read('profile-home');
    final c =
        client.prepare(trigger: p.records.single, recoveryId: 'recover:lost');
    await expectLater(client.begin(c), throwsA(isA<Exception>()));
    expect(client.retainedCommand, same(c));
    await expectLater(client.begin(c), throwsFormatException);
    final queried = await client.query(c);
    expect(queried.outcomeUnknown, isTrue);
    expect(
        host.requests.where((r) =>
            r.hasExecute() &&
            r.execute.hasRecoverRuntimeDns() &&
            r.execute.recoverRuntimeDns.hasBegin()),
        hasLength(1));
    expect(
        host.requests.where((r) =>
            r.hasExecute() &&
            r.execute.hasRecoverRuntimeDns() &&
            r.execute.recoverRuntimeDns.hasQuery()),
        hasLength(1));
  });

  test(
      'disabled recovery capability never reaches Host and mock does not advertise fake DNS',
      () async {
    final host = _DnsWireHost()..enableRecovery = false;
    final client = host.client().dnsDiagnosticsClient!;
    final p = await client.read('profile-home');
    final c = client.prepare(
        trigger: p.records.single, recoveryId: 'recover:unsupported');
    await expectLater(
        client.begin(c), throwsA(isA<NetPilotControlV1Exception>()));
    expect(host.hostRecoveryCalls, 0);
    expect(testMockControlV1Client().dnsDiagnosticsClient, isNull);
  });
}

/// Binary round trips through the real production binding/negotiation/gate.
/// Only the final Android Host/Core are simulated; this is not device proof.
class _DnsWireHost {
  bool loseBegin = false, enableRecovery = true;
  int sequence = 0, hostRecoveryCalls = 0, coreEvidenceCalls = 0;
  final requests = <pb.RequestEnvelope>[];
  final advertisedOwners = <int, common.OperationOwner>{};
  pb.RuntimeDNSRecoveryBegin? original;
  NetPilotControlV1Client client() => NetPilotControlV1Client(
      hostBinding:
          AndroidControlV1HostBinding.production().withExchange(exchange),
      nowMs: () => _now,
      requestId: () => 'dns-production-${++sequence}');
  Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async {
    final q = pb.RequestEnvelope.fromBuffer(bytes);
    requests.add(q);
    final r = pb.ResponseEnvelope(
        protocolVersion: netPilotProtocolVersion,
        schemaFingerprint: netPilotSchemaFingerprint,
        requestId: q.requestId,
        completedUnixMs: Int64(_now + 1));
    if (q.hasNegotiate()) {
      r.negotiate = common.NegotiateResponse(
          selectedProtocolVersion: netPilotProtocolVersion,
          schemaFingerprint: netPilotSchemaFingerprint,
          platform: common.Platform.PLATFORM_ANDROID,
          features: ['binary_exchange'],
          limits: common.TransportLimits(
              maxRequestBytes: 65536,
              maxResponseBytes: 2097152,
              maxInFlightRequests: 2,
              defaultDeadlineMs: 5000),
          operations: q.negotiate.requestedOperations.map((op) {
            final enabled = androidControlV1RequiredOperations.contains(op) ||
                op == common.Operation.OPERATION_READ_RUNTIME_DNS_EVIDENCE ||
                op == common.Operation.OPERATION_RECOVER_RUNTIME_DNS &&
                    enableRecovery;
            final owner = op.value >= 100 && op.value < 200
                ? common.OperationOwner.OPERATION_OWNER_CORE
                : common.OperationOwner.OPERATION_OWNER_PLATFORM_HOST;
            advertisedOwners[op.value] = owner;
            return common.OperationCapability(
                operation: op,
                owner: owner,
                enabled: enabled,
                cancellable: false,
                mutationRefRequired: _mutations.contains(op),
                maxRequestBytes: enabled ? 65536 : 0,
                maxResponseBytes: enabled ? 2097152 : 0,
                tunnelArtifactHostExecutionCapability:
                    op == common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT ||
                            op ==
                                common.Operation
                                    .OPERATION_PREVIEW_PROFILE_ARTIFACT
                        ? testTunnelArtifactHostExecutionCapability()
                        : null);
          }));
    } else if (q.execute.hasReadRuntimeDnsEvidence()) {
      coreEvidenceCalls++;
      r.execute = pb.ExecuteResponse(readRuntimeDnsEvidence: _page());
    } else if (q.execute.hasRecoverRuntimeDns()) {
      hostRecoveryCalls++;
      final action = q.execute.recoverRuntimeDns;
      if (action.hasBegin()) {
        original = action.begin.deepCopy();
        if (loseBegin) throw const FormatException('original Begin reply lost');
      }
      final ticket = action.hasBegin()
          ? action.begin.ticket
          : action.hasQuery()
              ? action.query
              : action.cancel;
      final b = original!;
      r.execute = pb.ExecuteResponse(
          recoverRuntimeDns: loseBegin
              ? pb.RecoverRuntimeDNSResponse(
                  ticket: ticket,
                  disposition: 'not_found',
                  reasonCode: 'host_receipt_unavailable')
              : pb.RecoverRuntimeDNSResponse(
                  ticket: ticket,
                  profileId: b.profileId,
                  triggerOperationId: b.triggerOperationId,
                  candidateId: b.candidateId,
                  disposition: 'running',
                  reasonCode: 'admitted'));
    } else {
      fail('unexpected binary operation ${q.execute.whichOperation()}');
    }
    return r.writeToBuffer();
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
