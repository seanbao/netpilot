import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';

const _folder = 'android/app/src/test/resources/target_transfer_core';

void main() {
  for (final direction in ['proxy_to_direct', 'direct_to_proxy']) {
    test('historical $direction stopped trial remains a strict schema negative',
        () async {
      // The current both-direction STOP positive, its three completeness
      // negatives and default-font bilingual panel coverage now live in
      // scoped_transfer_stop_native_core_fixture_test.dart. Preserve these
      // historical whole envelopes byte-for-byte, including their header.
      const folder =
          'android/app/src/test/resources/target_transfer_trial_stop_core';
      final name = '${direction}_progress_budget';
      final q = pb.RequestEnvelope.fromBuffer(
          File('$folder/$name.request.pb').readAsBytesSync());
      final bytes = File('$folder/$name.response.pb').readAsBytesSync();
      final r = pb.ResponseEnvelope.fromBuffer(bytes);
      expect(q.schemaFingerprint, isNot(netPilotSchemaFingerprint));
      expect(r.schemaFingerprint, q.schemaFingerprint);
      expect(r.requestId, q.requestId);
      expect(r.execute.readRuntimeTargetEvidence.items.single.transfer.state,
          'trial_stopped');
      var sends = 0;
      final client = NetPilotControlV1Client(
          hostBinding: ControlV1HostBinding(
              platform: common.Platform.PLATFORM_ANDROID,
              inlineProfileSourceName: 'historical-stopped-header-negative',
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
              'unchanged old stopped-envelope rejection',
              'host response envelope failed strict correlation validation')));
      expect(sends, 1);
    });
  }
  test(
      'historical transfer first and continuation remain strict schema negatives',
      () async {
    // Current Native scope-unit pagination and independent ordinary raw rows
    // are consumed in scoped_transfer_page_native_core_fixture_test.dart.
    // Preserve these old whole envelopes unchanged, including their header.
    for (final name in ['first', 'continuation']) {
      final q = pb.RequestEnvelope.fromBuffer(
          File('$_folder/$name.request.pb').readAsBytesSync());
      final bytes = File('$_folder/$name.response.pb').readAsBytesSync();
      final r = pb.ResponseEnvelope.fromBuffer(bytes);
      expect(q.schemaFingerprint, isNot(netPilotSchemaFingerprint));
      expect(r.schemaFingerprint, q.schemaFingerprint);
      expect(r.requestId, q.requestId);
      var sends = 0;
      final client = NetPilotControlV1Client(
          hostBinding: ControlV1HostBinding(
              platform: common.Platform.PLATFORM_ANDROID,
              inlineProfileSourceName: 'historical-transfer-header-negative',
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
              'unchanged old envelope rejection',
              'host response envelope failed strict correlation validation')));
      expect(sends, 1);
    }
  });
  test('historical retired review remains a strict schema negative', () async {
    // First-retirement semantics, their seven negative controls and the
    // bilingual/scaled widget capability now use the real current nineteen
    // TLS-resource producer in scoped_transfer_repeated_native_core_fixture_test.
    // The historical PB, including its older header, remains unchanged.
    const folder = 'android/app/src/test/resources/target_transfer_review_core';
    final q = pb.RequestEnvelope.fromBuffer(
        File('$folder/retired.request.pb').readAsBytesSync());
    final bytes = File('$folder/retired.response.pb').readAsBytesSync();
    final r = pb.ResponseEnvelope.fromBuffer(bytes);
    expect(q.schemaFingerprint, isNot(netPilotSchemaFingerprint));
    expect(r.schemaFingerprint, q.schemaFingerprint);
    expect(r.requestId, q.requestId);
    expect(r.execute.readRuntimeTargetEvidence.items.single.transfer.state,
        'preference_retired');
    var sends = 0;
    final client = NetPilotControlV1Client(
        hostBinding: ControlV1HostBinding(
            platform: common.Platform.PLATFORM_ANDROID,
            inlineProfileSourceName:
                'historical-retired-review-header-negative',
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
            'unchanged retired-review envelope rejection',
            'host response envelope failed strict correlation validation')));
    expect(sends, 1);
  });
  // The eight deep basic-transfer negatives and bilingual/scaled detail/clear
  // controls now consume current whole Native OP162 envelopes in
  // scoped_transfer_basic_native_core_fixture_test.dart. Old producer PBs and
  // their strict historical-header negatives remain unchanged.
  // Current ordinary-to-scoped durable clear and time-only expiry positive
  // coverage is in target_scoped_clear_expiry_test.dart; never relabel raw
  // ordinary observations as authorized transfer to revive legacy fixtures.
}
