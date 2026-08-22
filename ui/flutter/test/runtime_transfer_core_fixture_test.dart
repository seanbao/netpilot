import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'support/captured_fixture_replay.dart';

void main() {
  test('actual Core transfer report retains exact binary counters and identity',
      () {
    const stem =
        'android/app/src/test/resources/runtime_transfer_core_current/report';
    final request = pb.RequestEnvelope.fromBuffer(
        File('$stem.request.pb').readAsBytesSync());
    final response = pb.ResponseEnvelope.fromBuffer(
        File('$stem.response.pb').readAsBytesSync());
    verifyCapturedFixture(
        'runtime_transfer_core_current', 'report', request, response);
    expect(request.schemaFingerprint, capturedFixtureFingerprint);
    expect(response.schemaFingerprint, capturedFixtureFingerprint);
    expect(response.requestId, request.requestId);
    expect(response.hasError(), isFalse);
    final result = response.execute.reportRuntimeObservations;
    expect(result.acceptedCount, 1);
    expect(result.ignoredCount, 1);
    final transfer = result.runtimeConfig.observations.single.transfer;
    expect(transfer,
        request.execute.reportRuntimeObservations.observations.first.transfer);
    expect(transfer.windows.single.startedUnixNs.toString(),
        '1700000000123456789');
    expect(transfer.windows.single.downloadEndBytes.toString(), '1000');
    expect(transfer.attemptId, endsWith(':18446744073709551615'));
    expect(transfer.nativeOwnerEpoch, endsWith(':9007199254740993'));
  });
}
