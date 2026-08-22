import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_recent_result.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/control_v1_target_evidence.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'support/captured_fixture_replay.dart';

const _folder = 'android/app/src/test/resources/ordinary_datagram_six_current';
const _oldFolder = 'android/app/src/test/resources/target_datagram_native_core';
const _scenes = [
  'ipv4-cold',
  'ipv4-repeat',
  'ipv6-cold',
  'ipv6-repeat',
  'quic',
  'quic-certificate-mismatch'
];
Object? _json(String label) =>
    jsonDecode(File('$_folder/$label.json').readAsStringSync());

(pb.RequestEnvelope, pb.ResponseEnvelope) _pair(String label) {
  final q = pb.RequestEnvelope.fromBuffer(
      File('$_folder/$label.request.pb').readAsBytesSync());
  final r = pb.ResponseEnvelope.fromBuffer(
      File('$_folder/$label.response.pb').readAsBytesSync());
  expect(q.protocolVersion, netPilotProtocolVersion);
  expect(r.protocolVersion, netPilotProtocolVersion);
  verifyCapturedFixture('ordinary_datagram_six_current', label, q, r);
  expect(q.schemaFingerprint, capturedFixtureFingerprint);
  expect(r.schemaFingerprint, q.schemaFingerprint);
  expect(r.requestId, q.requestId);
  expect(r.hasError(), false);
  return (q, r);
}

Future<
    ({
      TargetEvidencePageView first,
      List<TargetEvidenceItemView> rows,
      List<pb.RuntimeTargetEvidenceItem> raw
    })> _read(String name) async {
  final (q, _) = _pair(name);
  final rows = <TargetEvidenceItemView>[];
  final raw = <pb.RuntimeTargetEvidenceItem>[];
  var reads = 0;
  final client = ControlV1TargetEvidenceClient((op, request, kind,
      {mutation = false,
      timeout,
      resumeHandle,
      profileContentLease,
      validateMutationResult}) async {
    final label = reads == 0 ? name : '$name-page-${reads + 1}';
    final (recorded, r) = _pair(label);
    expect(op, common.Operation.OPERATION_READ_RUNTIME_TARGET_EVIDENCE);
    expect(mutation, false);
    expect(request, recorded.execute);
    expect(r.execute.whichResult(), kind);
    raw.addAll(r.execute.readRuntimeTargetEvidence.items);
    reads++;
    return r.execute;
  });
  final firstRequest = q.execute.readRuntimeTargetEvidence.firstPage;
  final target = firstRequest.target;
  final first = await client.targetDetails(
      firstRequest.profileId,
      TargetIdentityView(
          kind: target.kind,
          value: target.value,
          port: target.port,
          protocol: target.protocol,
          family: target.family),
      pageSize: firstRequest.pageSize);
  var page = first;
  final unique = <String>{};
  while (true) {
    expect(page.observationOnly, true);
    expect(page.scope, isNull);
    expect(page.scopeStatus, 'native_observation');
    expect(page.currentNetworkVerified, false);
    expect(page.selectedTarget!.protocol, 'udp');
    expect(page.offset, rows.length);
    expect(page.items.length, lessThanOrEqualTo(2));
    expect(page.snapshotId, first.snapshotId);
    expect(page.snapshotUnixMs, first.snapshotUnixMs);
    expect(page.sourceStateVersion, first.sourceStateVersion);
    expect(page.configurationRevision, first.configurationRevision);
    expect(page.totalRetainedItems, first.totalRetainedItems);
    for (final row in page.items) {
      final e = row.ordinaryEvent!;
      expect(unique.add('${e.attemptId}:${e.stage}'), true);
    }
    rows.addAll(page.items);
    if (page.complete) {
      expect(page.nextPageToken, isEmpty);
      break;
    }
    expect(page.items, hasLength(2));
    expect(page.nextPageToken, isNotEmpty);
    page = await client.nextPage(page);
  }
  expect(rows.length, first.totalRetainedItems);
  expect(raw.length, rows.length);
  expect(reads, (rows.length + 1) ~/ 2);
  return (first: first, rows: rows, raw: raw);
}

void main() {
  for (final name in _scenes) {
    test(
        'actual ordinary $name preserves Native peer integers bytes and all pages',
        () async {
      final read = await _read(name);
      final native = _json('$name.native') as Map<String, dynamic>;
      final pending = _json('$name.pending') as Map<String, dynamic>;
      final persisted = _json('$name.persist') as Map<String, dynamic>;
      final replay = _json('$name.persist-replay') as Map<String, dynamic>;
      final entries = (native['entries'] as List).cast<Map<String, dynamic>>();
      final sources =
          (_json('$name.source') as List).cast<Map<String, dynamic>>();
      expect(sources, hasLength(entries.length));
      for (final receipt in [persisted, replay]) {
        for (final key in ['buffer_epoch', 'batch_token', 'last_sequence']) {
          expect(receipt[key], native[key]);
          expect(receipt[key], pending[key]);
        }
        final rows = (receipt['rows'] as List).cast<Map<String, dynamic>>();
        expect(rows, hasLength(entries.length));
        for (var i = 0; i < rows.length; i++) {
          expect(rows[i]['sequence'], entries[i]['sequence']);
          expect(rows[i]['disposition'],
              identical(receipt, replay) ? 'duplicate' : 'accepted');
          expect(
              rows[i]['reason_code'],
              identical(receipt, replay)
                  ? 'ordinary_already_recorded'
                  : 'ordinary_native_history_only');
        }
      }
      final matched = read.rows
          .where((r) => r.ordinaryEvent!.ordinaryObservation!.matchedDatagram)
          .toList();
      expect(matched, hasLength(name.endsWith('repeat') ? 2 : 1));
      for (final row in read.rows) {
        expect(row.observationOnly, true);
        expect(row.target.observationOnly, true);
        expect(row.target.epoch, 0);
        expect(row.target.recentResult, isNull);
        expect(row.transfer, isNull);
        expect(row.detail, isNull);
        final e = row.ordinaryEvent!;
        expect(e.targetEpoch, 0);
        expect(e.scopeEpoch, 0);
        expect(e.planGeneration, 0);
        expect(e.planId, isEmpty);
        expect(e.scopeIdentitySha256, isEmpty);
        expect(e.originalAdapter, 'DIRECT');
        expect(e.ordinaryObservation!.uid, isNull);
        expect(BigInt.parse(e.startedUnixNs), greaterThan(BigInt.one << 53));
        expect(BigInt.parse(e.observedUnixNs),
            greaterThanOrEqualTo(BigInt.parse(e.startedUnixNs)));
        if (e.stage == 'started') {
          expect(e.dialOutcome, 'pending');
          expect(e.actualAdapter, isEmpty);
          expect(e.chain, isEmpty);
        } else {
          expect(e.actualAdapter, 'DIRECT');
          expect(e.chain, ['DIRECT']);
        }
      }
      for (final entry in entries) {
        final original = entry['observation'] as Map<String, dynamic>;
        final source = sources.singleWhere((s) =>
            s['attempt_id'] == original['attempt_id'] &&
            s['stage'] == original['stage'])['source'] as Map<String, dynamic>;
        final publication = source['publication'] as Map<String, dynamic>;
        final profile = source['profile'] as Map<String, dynamic>;
        final e = read.rows
            .singleWhere((r) =>
                r.ordinaryEvent!.attemptId == original['attempt_id'] &&
                r.ordinaryEvent!.stage == original['stage'])
            .ordinaryEvent!;
        final m = e.ordinaryObservation!;
        expect(e.startedUnixNs, original['started_unix_ns'].toString());
        expect(e.observedUnixNs, original['observed_unix_ns'].toString());
        expect(e.endedUnixNs, (original['ended_unix_ns'] ?? 0).toString());
        expect(e.destinationIp, original['destination_ip']);
        expect(e.dialOutcome, original['dial_outcome']);
        expect(e.hostnameSource, original['host_source']);
        expect(e.hostnameConfidence, original['host_confidence']);
        expect(m.profileId, profile['id']);
        expect(m.profileContentSha256, profile['content_sha256']);
        expect(m.configurationRevision, source['configuration_revision']);
        expect(m.ownerEpoch, publication['OwnerEpoch']);
        expect(m.artifactSha256, publication['ArtifactSHA256']);
        expect(m.issuedAtUnixMs, source['IssuedAtUnixMS']);
        expect(m.validUntilUnixMs, source['ValidUntilUnixMS']);
        final whole = read.raw
            .singleWhere((r) =>
                r.detail.rawEvent.attemptId == e.attemptId &&
                r.detail.rawEvent.stage == e.stage)
            .detail
            .rawEvent;
        expect(whole.transport, 'udp');
        expect(whole.destinationPort, original['destination_port']);
        expect(whole.nativeEpoch.toStringUnsigned(),
            publication['NativeEpoch'].toString());
        expect(whole.ruleRevision, publication['RuleRevision']);
        expect(whole.proxyRevision, publication['ProxyRevision']);
        expect(whole.hasOrdinaryObservation(), true);
        expect(whole.ordinaryObservation.hasUid(), false);
      }
      final settled = entries.singleWhere((entry) =>
          (entry['observation'] as Map<String, dynamic>)['stage'] ==
          'settled')['observation'] as Map<String, dynamic>;
      final same = matched
          .singleWhere(
              (r) => r.ordinaryEvent!.attemptId == settled['attempt_id'])
          .ordinaryEvent!;
      final m = same.ordinaryObservation!;
      expect(same.dialOutcome, 'returned_packet_connection');
      expect(same.disposition, 'bidirectional_datagram');
      expect(same.chain, ['DIRECT']);
      expect(
          m.peerIp, name.startsWith('ipv6') ? '2001:db8::10' : '198.51.100.10');
      expect(m.peerIp, settled['destination_ip']);
      expect(m.peerPort, settled['destination_port']);
      expect(BigInt.parse(m.sentBytes), greaterThan(BigInt.zero));
      expect(BigInt.parse(m.receivedBytes), greaterThan(BigInt.zero));
      expect(
          m.diagnosticUntilUnixMs,
          (BigInt.parse(same.observedUnixNs) ~/ BigInt.from(1000000)).toInt() +
              300000);
      if (name.startsWith('ipv')) {
        final host =
            name.startsWith('ipv6') ? 'echo6.example' : 'echo4.example';
        final phase = name.endsWith('repeat') ? 'repeat' : 'cold';
        expect(m.sentBytes, utf8.encode('$host:$phase').length.toString());
        expect(m.receivedBytes, m.sentBytes);
      }
    });
  }
  test(
      'actual HTTP3 resources and wrong certificate stay outside passive learning',
      () async {
    final proof = _json('quic-proof') as Map<String, dynamic>;
    expect(proof['server_request_count'], 2);
    expect(proof['business_requests_replayed'], false);
    expect(proof['core_tls_or_http_success'], false);
    expect(proof['held_connection_survived_history_clear'], true);
    expect(proof['core_passive_layer'], 'ordinary_matched_datagram_only');
    expect(proof['negative_tls_error'],
        allOf(contains('certificate'), contains('quic-invalid.example')));
    final resources =
        (proof['complete_resources'] as List).cast<Map<String, dynamic>>();
    expect(resources, hasLength(2));
    final body = utf8.encode(List.filled(8192,
            'complete HTTP/3 content through the actual native UDP path\n')
        .join());
    for (var i = 0; i < resources.length; i++) {
      final r = resources[i];
      expect(r['id'], i == 0 ? 'quic-cold-complete' : 'quic-held-complete');
      expect(r['protocol'], 'HTTP/3.0');
      expect(r['bytes'], 483328);
      expect(r['bytes'], body.length);
      expect(r['sha256'], sha256.convert(body).toString());
      expect(r['verified_tls'], true);
      expect(r['certificate_sha256'], matches(RegExp(r'^[0-9a-f]{64}$')));
      expect(r['certificate_sha256'], resources.first['certificate_sha256']);
    }
    final (_, cleared) = _pair('quic-clear-while-held');
    final (_, replay) = _pair('quic-clear-while-held-replay');
    expect(cleared.execute, replay.execute);
    final result = cleared.execute.clearRuntimeTargetEvidence.result;
    expect(result.observationOnly, true);
    expect(result.appliesToNewConnections, false);
    expect(result.targetEpoch.toString(), '0');
    expect(result.scopeEpoch.toString(), '0');
  });
  test('historical datagram envelopes remain strict schema negatives',
      () async {
    for (final name in [
      'ipv4',
      'ipv6',
      'quic',
      'quic-certificate-mismatch',
      'ipv4-cold-report',
      'ipv4-warm-report',
      'ipv6-cold-report',
      'ipv6-warm-report',
      'quic-report',
      'quic-certificate-mismatch-report'
    ]) {
      final q = pb.RequestEnvelope.fromBuffer(
          File('$_oldFolder/$name.request.pb').readAsBytesSync());
      final bytes = File('$_oldFolder/$name.response.pb').readAsBytesSync();
      final r = pb.ResponseEnvelope.fromBuffer(bytes);
      expect(q.schemaFingerprint, isNot(netPilotSchemaFingerprint));
      expect(r.schemaFingerprint, q.schemaFingerprint);
      expect(r.requestId, q.requestId);
      var sends = 0;
      final client = NetPilotControlV1Client(
          hostBinding: ControlV1HostBinding(
              platform: common.Platform.PLATFORM_ANDROID,
              inlineProfileSourceName: 'historical-header-negative-only',
              negotiationTimeout: const Duration(seconds: 5),
              requiredOperations: const [
                common.Operation.OPERATION_LIST_PROFILES
              ],
              optionalOperations: const [],
              exchange: (_, __) async {
                sends++;
                return bytes;
              }),
          requestId: () => q.requestId,
          nowMs: () => r.completedUnixMs.toInt() - 1);
      await expectLater(
          client.listProfiles(),
          throwsA(isA<NetPilotControlV1Exception>().having(
              (e) => e.message,
              'unchanged old header rejection',
              'host response envelope failed strict correlation validation')));
      expect(sends, 1);
    }
  });
  for (final name in ['quic', 'quic-certificate-mismatch']) {
    testWidgets('real ordinary $name is never presented as a successful access',
        (tester) async {
      final read = await _read(name);
      final item = read.rows.singleWhere(
          (r) => r.ordinaryEvent!.ordinaryObservation!.matchedDatagram);
      expect(item.target.recentResult, isNull);
      expect(item.ordinaryEvent, isNotNull);
      late TargetRecentPresentation presentation;
      await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.zh,
          onLanguageChanged: (_) {},
          child: MaterialApp(home: Builder(builder: (context) {
            presentation = targetRecentPresentation(
                context, item.target.recentResult,
                nowUnixMs: read.first.snapshotUnixMs,
                snapshotUnixMs: read.first.snapshotUnixMs,
                currentNetworkVerified: read.first.currentNetworkVerified);
            return Text(presentation.label);
          }))));
      expect(presentation.category, TargetResultCategory.unconfirmed);
      expect(find.text('暂无可用的访问记录'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
}
