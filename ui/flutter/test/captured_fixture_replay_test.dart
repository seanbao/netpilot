import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';

import 'support/captured_fixture_replay.dart';

void main() {
  test(
      'pinned raw capture and explicit current stub retain exact body and owner',
      () {
    final capture =
        loadCapturedFixture('scoped_transfer_page_final_current', 'page-first');
    final (q, r) = capture.currentTransport();
    expect(capture.request.schemaFingerprint, capturedFixtureFingerprint);
    expect(capture.response.schemaFingerprint, capturedFixtureFingerprint);
    expect(q.schemaFingerprint, netPilotSchemaFingerprint);
    expect(r.schemaFingerprint, netPilotSchemaFingerprint);
    expect(q.execute, capture.request.execute);
    expect(r.execute, capture.response.execute);
    expect(q.deepCopy()..schemaFingerprint = capturedFixtureFingerprint,
        capture.request);
    expect(r.deepCopy()..schemaFingerprint = capturedFixtureFingerprint,
        capture.response);
    final bytes = capture.responseBytes;
    final original = Uint8List.fromList(bytes);
    bytes[0] ^= 1;
    expect(capture.responseBytes, original);
    final detached = capture.request..schemaFingerprint = 'unreviewed';
    expect(capture.request.schemaFingerprint, capturedFixtureFingerprint);
    expect(
        () => verifyCapturedFixture('scoped_transfer_page_final_current',
            'page-first', detached, capture.response),
        throwsStateError);
  });

  test(
      'diagnostics and stable underlay proof absent from historical bodies stay unknown',
      () {
    final capture = loadCapturedFixture(
        'scoped_transfer_page_final_current', 'ordinary-dial');
    final rawRequest = capture.requestBytes;
    final rawResponse = capture.responseBytes;
    final original = capture.response.execute.readRuntimeTargetEvidence;
    final (q, r) = capture.currentTransport();
    final derived = r.execute.readRuntimeTargetEvidence;
    expect(original.items, isNotEmpty);
    expect(derived, original);
    expect(q.execute.writeToBuffer(), capture.request.execute.writeToBuffer());
    expect(r.execute.writeToBuffer(), capture.response.execute.writeToBuffer());
    for (var i = 0; i < original.items.length; i++) {
      final oldEvent = original.items[i].detail.rawEvent;
      final event = derived.items[i].detail.rawEvent;
      expect(oldEvent.hasOrdinaryObservation(), true);
      expect(event.ruleType, isEmpty);
      expect(event.ruleProviderName, isEmpty);
      expect(event.ruleProviderRevision, isEmpty);
      final oldMetadata = oldEvent.ordinaryObservation;
      final metadata = event.ordinaryObservation;
      expect(metadata.configurationSourceKind, isEmpty);
      expect(metadata.configurationSourceName, isEmpty);
      expect(metadata.subscriptionUrlSha256, isEmpty);
      expect(oldMetadata.source.hasNetworkContext(), true);
      expect(metadata.source.networkContext.stableUnderlaySha256, isEmpty);
      expect(metadata.source.networkContext.writeToBuffer(),
          oldMetadata.source.networkContext.writeToBuffer());
      expect(metadata.source, oldMetadata.source);
      expect(
          metadata.source.writeToBuffer(), oldMetadata.source.writeToBuffer());
      expect(metadata.writeToBuffer(), oldMetadata.writeToBuffer());
      expect(event.writeToBuffer(), oldEvent.writeToBuffer());
    }
    expect(capture.requestBytes, rawRequest);
    expect(capture.responseBytes, rawResponse);
    expect(capture.response.schemaFingerprint, capturedFixtureFingerprint);
    expect(r.schemaFingerprint, netPilotSchemaFingerprint);
    expect(r.schemaFingerprint, isNot(capture.response.schemaFingerprint));
  });

  test('historical grant review cannot acquire current provider semantic proof',
      () {
    final capture = loadCapturedFixture(
        'scoped_transfer_repeated_review_current',
        'direct_to_proxy/public-independent-rule-preview');
    final original = capture.response.execute.previewEnhancementGrant.review;
    expect(original.scope.hasRule(), true);
    expect(original.scope.rule.ruleFingerprint, isNotEmpty);
    final (q, r) = capture.currentTransport();
    final derived = r.execute.previewEnhancementGrant.review;

    expect(derived.scope.rule.ruleProviderSemanticSha256, isEmpty);
    expect(derived.scope.rule.writeToBuffer(),
        original.scope.rule.writeToBuffer());
    expect(derived.writeToBuffer(), original.writeToBuffer());
    expect(q.execute.writeToBuffer(), capture.request.execute.writeToBuffer());
    expect(r.execute.writeToBuffer(), capture.response.execute.writeToBuffer());
    expect(capture.response.schemaFingerprint, capturedFixtureFingerprint);
  });

  test(
      'unknown family traversal mixed headers and old settings preview cannot be promoted',
      () {
    expect(() => loadCapturedFixture('unreviewed', 'page-first'),
        throwsStateError);
    expect(
        () => loadCapturedFixture(
            'scoped_transfer_page_final_current', '../page-first'),
        throwsStateError);
    final capture =
        loadCapturedFixture('scoped_transfer_page_final_current', 'page-first');
    final currentQ = capture.currentTransport().$1;
    expect(
        () => verifyCapturedFixture('scoped_transfer_page_final_current',
            'page-first', currentQ, capture.response),
        throwsStateError);
    final preview = loadCapturedFixture(
        'profile_repair_input_core_current', 'restore-preview');
    expect(preview.response.execute.previewProfileUpdate.hasCandidateSettings(),
        false);
    expect(preview.response.execute.previewProfileUpdate.hasCurrentSettings(),
        false);
    expect(
        preview.response.execute.previewProfileUpdate.hasOverlayRulesChanged(),
        false);
    expect(
        preview.response.execute.previewProfileUpdate
            .hasAppScopeSelectionChanged(),
        false);
    expect(preview.currentTransport, throwsStateError);
  });

  test(
      'production client still rejects the original captured response fingerprint',
      () async {
    final capture =
        loadCapturedFixture('scoped_transfer_page_final_current', 'page-first');
    var exchanges = 0;
    final client = NetPilotControlV1Client(
      hostBinding: ControlV1HostBinding(
        platform: common.Platform.PLATFORM_ANDROID,
        inlineProfileSourceName: 'captured-fingerprint-negative',
        negotiationTimeout: const Duration(seconds: 5),
        requiredOperations: const [common.Operation.OPERATION_LIST_PROFILES],
        optionalOperations: const [],
        exchange: (_, __) async {
          exchanges++;
          return capture.responseBytes;
        },
      ),
      requestId: () => capture.request.requestId,
      nowMs: () => capture.response.completedUnixMs.toInt() - 1,
    );
    await expectLater(
        client.listProfiles(),
        throwsA(isA<NetPilotControlV1Exception>().having(
            (error) => error.message,
            'strict correlation',
            'host response envelope failed strict correlation validation')));
    expect(exchanges, 1);
  });
}
