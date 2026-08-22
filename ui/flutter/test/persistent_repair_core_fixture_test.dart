import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_persistent_repair_contract.dart';
import 'package:netpilot/bridge/control_v1_persistent_repair_mutations.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/persistent_repair_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'support/captured_fixture_replay.dart';

// Historical real Core/native exchanges. No retiming or hand-authored route
// result: validation here does not pretend that the captured grant is live.
(pb.RequestEnvelope, pb.ResponseEnvelope) pair(int index) {
  final capture = loadCapturedFixture(
      'persistent_repair_core_current', index.toString().padLeft(2, '0'));
  return (capture.request, capture.response);
}

void main() {
  test('any-family review cannot replace a family-specific observation', () {
    final (request, response) = pair(2);
    final original = request.execute.previewRuntimePersistentRepair;
    final reply = response.execute.previewRuntimePersistentRepair;
    expect(reply.scoped.evidence.target.family, 'any');
    for (final family in ['ipv4', 'ipv6']) {
      final changed = original.deepCopy()..scoped.target.family = family;
      expect(
          () => PersistentRepairPreviewView(changed, reply), throwsException);
    }
    final unknown = reply.deepCopy()..scoped.evidence.target.family = 'dual';
    expect(
        () => PersistentRepairPreviewView(original, unknown), throwsException);
  });
  test('real Core review save use and revoke remain coherent in Dart', () {
    final states = <String>{};
    var mutations = 0, queries = 0, uses = 0;
    final (previewRequest, previewResponse) = pair(2);
    final preview = PersistentRepairPreviewView(
        previewRequest.execute.previewRuntimePersistentRepair,
        previewResponse.execute.previewRuntimePersistentRepair);
    expect(preview.isScoped, true);
    expect(preview.facts.hasReviewed(), false);
    expect(preview.facts.scoped.businessCompletion, 'unconfirmed');
    for (var index = 1; index <= 15; index++) {
      final (request, response) = pair(index);
      expect(request.schemaFingerprint, capturedFixtureFingerprint);
      expect(response.schemaFingerprint, capturedFixtureFingerprint);
      expect(response.hasError(), isFalse);
      expect(response.requestId, request.requestId);
      if (request.execute.hasReadRuntimePersistentRepairs()) {
        final view = PersistentRepairsView(
            request.execute.readRuntimePersistentRepairs.profileId,
            response.execute.readRuntimePersistentRepairs);
        for (final record in view.facts.records) {
          states.add(record.executionStatus.state);
          expect(record.recentUses, isEmpty);
          uses += record.scopedRecentUses.length;
          for (final use in record.scopedRecentUses) {
            expect(use.recordId, record.recordId);
            expect(use.outcome, 'stream_complete');
            expect(use.uploadBytes.toStringUnsigned(), isNot('0'));
            expect(use.downloadBytes.toStringUnsigned(), isNot('0'));
          }
        }
      }
      if (isPersistentRepairMutation(request.execute)) {
        expect(persistentRepairMutationFingerprint(request.execute),
            request.mutationRef.payloadFingerprint);
        validatePersistentRepairMutationResponse(
            request.execute, response.execute);
        final prepared = PreparedPersistentRepairMutation(
            request.execute, NetPilotMutationHandle(request.mutationRef));
        final intent = PendingTargetOperationView.persistentRepair(
            command: prepared, scoped: preview.facts.scoped);
        final restored = PendingTargetOperationView(
            pb.TargetOperationIntent.fromBuffer(intent.facts.writeToBuffer()));
        expect(restored.facts, intent.facts);
        mutations++;
      }
      if (request.execute.hasQueryMutation()) {
        validatePersistentRepairQuery(response.execute.queryMutation);
        expect(response.execute.queryMutation.receipt.ref,
            request.execute.queryMutation.ref);
        queries++;
      }
    }
    expect(mutations, 5); // Includes exact replay after actual publication.
    expect(queries, 3); // Includes recovery after actual publication.
    expect(uses, 3);
    expect(states,
        containsAll(['confirmed_active', 'unavailable', 'confirmed_inactive']));
  });
}
