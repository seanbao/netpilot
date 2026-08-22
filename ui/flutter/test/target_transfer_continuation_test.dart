import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';

final _folder =
    Platform.environment['NETPILOT_TRANSFER_CONTINUATION_FIXTURE_DIR'] ??
        'android/app/src/test/resources/target_transfer_continuation_core';

void main() {
  // Both-direction nineteen-resource positives, all twelve deep continuation
  // negatives, unsigned graph bits and bilingual/scaled widgets are migrated
  // to scoped_transfer_repeated_native_core_fixture_test.dart. These original
  // historical whole PB pairs remain unchanged, including their older header.
  // A schema rejection here is not credited as a deep semantic control.
  for (final direction in [
    'proxy_to_direct_repeated',
    'direct_to_proxy_repeated'
  ]) {
    for (final name in [
      'initial',
      'first-review-1',
      'first-review-2',
      'first-review-3',
      'seeded',
      'second-review-1',
      'second-review-2',
      'second-review-3',
      'adopted',
      'held-complete'
    ]) {
      test('historical $direction $name remains a strict schema negative',
          () async {
        final q = pb.RequestEnvelope.fromBuffer(
            File('$_folder/$direction/$name.request.pb').readAsBytesSync());
        final bytes =
            File('$_folder/$direction/$name.response.pb').readAsBytesSync();
        final r = pb.ResponseEnvelope.fromBuffer(bytes);
        expect(q.schemaFingerprint, isNot(netPilotSchemaFingerprint));
        expect(r.schemaFingerprint, q.schemaFingerprint);
        expect(r.requestId, q.requestId);
        expect(r.execute.hasReadRuntimeTargetEvidence(), true);
        var sends = 0;
        final client = NetPilotControlV1Client(
            hostBinding: ControlV1HostBinding(
                platform: common.Platform.PLATFORM_ANDROID,
                inlineProfileSourceName:
                    'historical-continuation-header-negative',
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
                'unchanged historical envelope rejection',
                'host response envelope failed strict correlation validation')));
        expect(sends, 1);
      });
    }
  }
}
