import 'dart:io';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_target_evidence.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';

void main() {
  final dir = Platform.environment['NETPILOT_ORDINARY_TARGET_FIXTURE_DIR'];
  if (dir == null) {
    test('actual ordinary Native fixture requires explicit evidence directory',
        () {},
        skip: 'No actual producer fixture selected; not Native proof');
    return;
  }
  (pb.RequestEnvelope, pb.ResponseEnvelope) pair(String name) {
    final q = pb.RequestEnvelope.fromBuffer(
        File('$dir/$name.request.pb').readAsBytesSync());
    final r = pb.ResponseEnvelope.fromBuffer(
        File('$dir/$name.response.pb').readAsBytesSync());
    expect(q.schemaFingerprint, netPilotSchemaFingerprint);
    expect(r.schemaFingerprint, netPilotSchemaFingerprint);
    expect(q.requestId, r.requestId);
    expect(r.hasError(), false);
    return (q, r);
  }

  for (final family in ['udp4', 'udp6']) {
    test(
        'actual ordinary $family complete PB decodes without fabricated learning',
        () async {
      final (q, r) = pair(family);
      final first = q.execute.readRuntimeTargetEvidence.firstPage;
      final client = ControlV1TargetEvidenceClient((op, command, result,
          {mutation = false,
          timeout,
          resumeHandle,
          profileContentLease,
          validateMutationResult}) async {
        expect(command, q.execute);
        expect(mutation, false);
        return r.execute;
      });
      final t = first.target;
      final page = await client.targetDetails(
          first.profileId,
          TargetIdentityView(
              kind: t.kind,
              value: t.value,
              port: t.port,
              protocol: t.protocol,
              family: t.family),
          pageSize: first.pageSize);
      expect(page.observationOnly, true);
      expect(page.scope, null);
      expect(page.currentNetworkVerified, false);
      expect(page.items, isNotEmpty);
      expect(
          page.items.every((item) =>
              item.observationOnly &&
              item.target.epoch == 0 &&
              item.detail == null &&
              item.transfer == null),
          true);
      final item = page.items
          .where((item) =>
              item.ordinaryEvent?.ordinaryObservation?.matchedDatagram == true)
          .single;
      expect(item.target.epoch, 0);
      expect(item.target.recentResult, null);
      expect(item.detail, null);
      expect(item.transfer, null);
      final meta = item.ordinaryEvent!.ordinaryObservation!;
      expect(meta.uid, null);
      expect(meta.matchedDatagram, true);
      expect(meta.peerIp, family == 'udp4' ? '127.0.0.1' : '::1');
      expect(meta.sentBytes, '42');
      expect(meta.receivedBytes, '42');
      expect(meta.diagnosticUntilUnixMs, greaterThan(meta.validUntilUnixMs));
      expect(item.observationSourceSha256, startsWith('sha256:'));
    });
    for (final control in [
      'recent',
      'summary',
      'epoch',
      'owner',
      'peer',
      'count',
      'lease',
      'ttl',
      'sourceflag'
    ]) {
      test('actual ordinary $family rejects $control forgery', () async {
        final (q, original) = pair(family);
        final r = original.deepCopy();
        final page = r.execute.readRuntimeTargetEvidence;
        final item = page.items
            .where((item) =>
                item.detail.rawEvent.ordinaryObservation.matchedDatagram)
            .single;
        final event = item.detail.rawEvent;
        final meta = event.ordinaryObservation;
        switch (control) {
          case 'recent':
            item.target.recentResult = pb.RuntimeTargetRecentResult();
          case 'summary':
            item.detail.summary = pb.RuntimeTargetLayerSummary();
          case 'epoch':
            item.target.epoch = Int64.ONE;
          case 'owner':
            meta.source.publication.ownerEpoch = 'wrong';
          case 'peer':
            meta.peerPort++;
          case 'count':
            meta.sentBytes = Int64.ZERO;
          case 'lease':
            event.targetScopeEpoch = Int64.ONE;
          case 'ttl':
            meta.source.validUntilUnixMs =
                meta.source.issuedAtUnixMs + Int64(30001);
          case 'sourceflag':
            item.observationOnly = false;
        }
        final client = ControlV1TargetEvidenceClient((op, command, result,
                {mutation = false,
                timeout,
                resumeHandle,
                profileContentLease,
                validateMutationResult}) async =>
            r.execute);
        final t = q.execute.readRuntimeTargetEvidence.firstPage.target;
        await expectLater(
            client.targetDetails(
                page.profileId,
                TargetIdentityView(
                    kind: t.kind,
                    value: t.value,
                    port: t.port,
                    protocol: t.protocol,
                    family: t.family)),
            throwsA(isA<NetPilotControlV1Exception>()));
      });
    }
    test('actual ordinary $family clear command survives exact durable intent',
        () async {
      final (q, r) = pair('$family.clear');
      final c = q.execute.clearRuntimeTargetEvidence;
      final t = c.target;
      final command = TargetClearCommandView(
          profileId: c.profileId,
          configurationRevision: c.expectedConfigurationRevision,
          scopeIdentitySha256: '',
          scopeEpoch: 0,
          targetEpoch: 0,
          target: TargetIdentityView(
              kind: t.kind,
              value: t.value,
              port: t.port,
              protocol: t.protocol,
              family: t.family),
          observationOnly: true,
          observationSourceSha256: c.expectedObservationSourceSha256,
          expectedStateVersion: CoreStateVersionView(
              lineage: c.expectedStateVersion.lineage,
              generation: c.expectedStateVersion.generation.toInt()));
      final handle = NetPilotMutationHandle(q.mutationRef);
      final pending =
          PendingTargetOperationView.clear(command: command, handle: handle);
      final restored = PendingTargetOperationView(
          pb.TargetOperationIntent.fromBuffer(pending.facts.writeToBuffer()));
      expect(restored.facts.clear_10.command, c);
      expect(restored.clearCommand.expectedStateVersion,
          command.expectedStateVersion);
      expect(restored.clearCommand.observationSourceSha256,
          command.observationSourceSha256);
      expect(restored.clearCommand.observationOnly, true);
      final client = ControlV1TargetEvidenceClient((op, sent, result,
          {mutation = false,
          timeout,
          resumeHandle,
          profileContentLease,
          validateMutationResult}) async {
        expect(sent, q.execute);
        expect(resumeHandle!.toProto(), q.mutationRef);
        validateMutationResult?.call(r.execute);
        return r.execute;
      });
      final committed =
          await client.clearTarget(restored.clearCommand, resumeHandle: handle);
      expect(committed.result.observationOnly, true);
      expect(committed.result.targetEpoch, 0);
      expect(committed.result.appliesToNewConnections, false);
      expect(committed.result.observationSourceSha256,
          isNot(command.observationSourceSha256));
      var queries = 0;
      final queryClient = ControlV1TargetEvidenceClient((op, sent, result,
          {mutation = false,
          timeout,
          resumeHandle,
          profileContentLease,
          validateMutationResult}) async {
        queries++;
        expect(op, common.Operation.OPERATION_QUERY_MUTATION);
        expect(mutation, false);
        expect(sent.queryMutation.ref, q.mutationRef);
        return pb.ExecuteResponse(
            queryMutation: pb.QueryMutationResponse(
                receipt: r.execute.clearRuntimeTargetEvidence.mutation,
                committedProfileId: c.profileId,
                targetClear: r.execute.clearRuntimeTargetEvidence.result));
      });
      final queried = await queryClient.queryClear(
          restored.clearCommand, restored.clearHandle);
      expect(queries, 1);
      expect(queried.result!.observationOnly, true);
      expect(queried.result!.appliesToNewConnections, false);
      // This synthetic query response reuses the actual immutable commit;
      // it is codec/recovery coverage, not another Native producer exchange.
    });
  }
}
