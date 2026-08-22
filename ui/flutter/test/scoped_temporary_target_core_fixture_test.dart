import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_temporary_target_mutations.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/temporary_target_route_models.dart';
import 'support/captured_fixture_replay.dart';

const scopedTemporaryCoreFolder =
    'android/app/src/test/resources/scoped_temporary_target_core_current';
const scopedTemporaryCoreNames = [
  'candidates-only',
  'selected-preview',
  'apply',
  'apply-replay',
  'query',
  'saved-native-unavailable',
  'offline-revoke',
  'revoked-native-unavailable',
  'installed-selected-preview',
  'installed-apply',
  'actual-opaque-holder-installed',
  'actual-opaque-use-history',
  'installed-revoke',
  'actual-holder-retirement-pending',
  'actual-holder-confirmed-inactive',
];

(pb.RequestEnvelope, pb.ResponseEnvelope) scopedTemporaryCorePair(String name) {
  final request = pb.RequestEnvelope.fromBuffer(
      File('$scopedTemporaryCoreFolder/$name.request.pb').readAsBytesSync());
  final response = pb.ResponseEnvelope.fromBuffer(
      File('$scopedTemporaryCoreFolder/$name.response.pb').readAsBytesSync());
  expect(request.protocolVersion, netPilotProtocolVersion);
  expect(response.protocolVersion, netPilotProtocolVersion);
  verifyCapturedFixture(
      'scoped_temporary_target_core_current', name, request, response);
  expect(request.schemaFingerprint, capturedFixtureFingerprint);
  expect(response.schemaFingerprint, capturedFixtureFingerprint);
  expect(response.requestId, request.requestId);
  expect(response.hasError(), false);
  expect(request.hasExecute(), true);
  expect(response.hasExecute(), true);
  return (request, response);
}

TemporaryTargetRoutesView scopedTemporaryCoreRead(String name) {
  final (request, response) = scopedTemporaryCorePair(name);
  return TemporaryTargetRoutesView(
      request.execute.readRuntimeTemporaryTargetRoute,
      response.execute.readRuntimeTemporaryTargetRoute);
}

void main() {
  test('default current Core binary family is present with exact producer SHA',
      () {
    // Missing or historical data fails; no skip, patch, retime or hash refresh.
    expect(Directory(scopedTemporaryCoreFolder).existsSync(), true);
    final proof = jsonDecode(File('$scopedTemporaryCoreFolder/provenance.json')
        .readAsStringSync()) as Map<String, dynamic>;
    expect(proof['schema'], capturedFixtureFingerprint);
    expect(
        proof['pairs'] ?? proof['pair_count'], scopedTemporaryCoreNames.length);
    final files = proof['files'] as List<dynamic>;
    expect(files.length, scopedTemporaryCoreNames.length * 4);
    expect(files.map((e) => (e as Map<String, dynamic>)['name']).toSet(), {
      for (final name in scopedTemporaryCoreNames)
        for (final kind in ['request', 'response'])
          for (final format in ['pb', 'json']) '$name.$kind.$format'
    });
    for (final entry in files) {
      final file = entry as Map<String, dynamic>;
      final bytes =
          File('$scopedTemporaryCoreFolder/${file['name']}').readAsBytesSync();
      expect(bytes.length, file['bytes']);
      expect(sha256.convert(bytes).toString(), file['sha256']);
    }
  });
  for (final name in scopedTemporaryCoreNames) {
    test('production decoder accepts exact current Core binary exchange: $name',
        () async {
      final (request, response) = scopedTemporaryCorePair(name);
      final command = request.execute;
      if (command.hasPreviewRuntimeTemporaryTargetRoute()) {
        final view = TemporaryTargetPreviewView(
            command.previewRuntimeTemporaryTargetRoute,
            response.execute.previewRuntimeTemporaryTargetRoute,
            completedAtUnixMs: response.completedUnixMs);
        expect(view.isScoped, true);
        expect(view.facts.hasAuthority(), false);
        expect(view.facts.hasSelectedPath(), false);
        expect(view.scopedCandidates, isNotEmpty);
        expect(view.scopedCandidates.length, lessThanOrEqualTo(8));
        expect(view.facts.isFrozen, true);
        expect(
            view.canApplyAt(view.facts.previewValidUntilUnixMs.toInt()), false);
        if (command.previewRuntimeTemporaryTargetRoute
            .selectedCandidateReference.isEmpty) {
          expect(view.applyCommand, throwsFormatException);
        } else {
          expect(
              view.selectedScopedCandidate!.candidateReference,
              command.previewRuntimeTemporaryTargetRoute
                  .selectedCandidateReference);
          expect(view.applyCommand().applyRuntimeTemporaryTargetRoute.previewId,
              view.facts.previewId);
        }
      } else if (command.hasReadRuntimeTemporaryTargetRoute()) {
        final view = scopedTemporaryCoreRead(name);
        expect(view.facts.isFrozen, true);
        for (final record in view.records) {
          expect(record.hasScoped(), true);
          expect(record.hasAuthority(), false);
          expect(record.hasSelectedPath(), false);
          expect(
              temporaryTargetRecordTarget(record), record.scoped.source.target);
        }
      } else if (command.hasQueryMutation()) {
        final (original, _) = scopedTemporaryCorePair('apply');
        final prepared = PreparedTemporaryTargetMutation(
            original.execute, NetPilotMutationHandle(original.mutationRef));
        final client = ControlV1TemporaryTargetMutationClient((op, sent, result,
            {mutation = false,
            timeout,
            resumeHandle,
            profileContentLease,
            validateMutationResult}) async {
          expect(op, common.Operation.OPERATION_QUERY_MUTATION);
          expect(sent, command);
          expect(mutation, false);
          return response.execute;
        }, prepareHandle: (_, __) => throw StateError('query only'));
        final query = await client.query(prepared);
        expect(query.receipt.ref, original.mutationRef);
        expect(
            query.receipt.state, common.MutationState.MUTATION_STATE_COMMITTED);
      } else {
        final prepared = PreparedTemporaryTargetMutation(
            command, NetPilotMutationHandle(request.mutationRef));
        var persisted = false;
        final client = ControlV1TemporaryTargetMutationClient((op, sent, result,
            {mutation = false,
            timeout,
            resumeHandle,
            profileContentLease,
            validateMutationResult}) async {
          expect(persisted, true);
          expect(sent, command);
          expect(resumeHandle!.toProto(), request.mutationRef);
          expect(mutation, true);
          return response.execute;
        }, prepareHandle: (_, __) => throw StateError('already prepared'));
        final result = await client.sendPrepared(prepared,
            persistBeforeSend: (value) async {
          expect(value.command, command);
          persisted = true;
        });
        expect(result.mutation.state,
            common.MutationState.MUTATION_STATE_COMMITTED);
      }
    });
  }
  test(
      'actual opaque use preserves immutable identity and full uint64 counters',
      () {
    final view = scopedTemporaryCoreRead('actual-opaque-use-history');
    final record = view.records.single;
    final use = record.scopedRecentUses.single;
    expect(use.recordRevision, record.scoped.revision);
    expect(use.recordSha256, record.scoped.identitySha256);
    expect(use.candidateReference,
        record.scoped.source.selectedCandidate.candidateReference);
    expect(
        use.adapterChain, record.scoped.source.selectedCandidate.adapterChain);
    expect(use.uploadBytes.toStringUnsigned(), '18446744073709551615');
    expect(use.downloadBytes.toStringUnsigned(), '18446744073709551615');
  });
  test(
      'desired/revoked state stays separate from confirmed Native installation',
      () {
    expect(
        scopedTemporaryCoreRead('saved-native-unavailable')
            .records
            .single
            .executionStatus
            .state,
        pb.RuntimeTemporaryTargetExecutionState
            .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE);
    expect(
        scopedTemporaryCoreRead('actual-opaque-holder-installed')
            .records
            .single
            .executionStatus
            .state,
        pb.RuntimeTemporaryTargetExecutionState
            .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE);
    final pending = scopedTemporaryCoreRead('actual-holder-retirement-pending')
        .records
        .single;
    expect(
        pending.state,
        pb.RuntimeTemporaryTargetRouteState
            .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED);
    expect(
        pending.executionStatus.state,
        pb.RuntimeTemporaryTargetExecutionState
            .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL);
    expect(
        scopedTemporaryCoreRead('actual-holder-confirmed-inactive')
            .records
            .single
            .executionStatus
            .state,
        pb.RuntimeTemporaryTargetExecutionState
            .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE);
  });
  test('legacy creation and silent F13 comparison downgrade are rejected', () {
    final (request, response) = scopedTemporaryCorePair('selected-preview');
    final ordinary = request.execute.previewRuntimeTemporaryTargetRoute;
    final legacy = ordinary.deepCopy()
      ..clearScoped()
      ..observation = pb.RuntimeTemporaryTargetObservationRef();
    expect(() => validateTemporaryTargetPreviewRequest(legacy),
        throwsFormatException);
    final comparison = ordinary.deepCopy()
      ..comparisonReference = 'actual-requested-completed-diagnostic-reference';
    expect(
        () => TemporaryTargetPreviewView(
            comparison, response.execute.previewRuntimeTemporaryTargetRoute),
        throwsFormatException);
  });
  test('original finite observation and actual rule-index presence stay intact',
      () {
    final (request, response) = scopedTemporaryCorePair('selected-preview');
    final facts = response.execute.previewRuntimeTemporaryTargetRoute;
    // Native preparation and the settled observation can share the same
    // millisecond. Equality grants no new time beyond the original deadline.
    expect(facts.scoped.observation.settledAtUnixMs,
        lessThanOrEqualTo(facts.scoped.issuedAtUnixMs));
    final futureParent = facts.deepCopy();
    futureParent.scoped.grant.issuedAtUnixMs =
        futureParent.scoped.issuedAtUnixMs + Int64.ONE;
    expect(
        () => TemporaryTargetPreviewView(
            request.execute.previewRuntimeTemporaryTargetRoute, futureParent),
        throwsFormatException);
    final futureObservation = facts.deepCopy();
    futureObservation.scoped.originalObservedAtUnixMs =
        futureObservation.scoped.issuedAtUnixMs + Int64.ONE;
    expect(
        () => TemporaryTargetPreviewView(
            request.execute.previewRuntimeTemporaryTargetRoute,
            futureObservation),
        throwsFormatException);
    final renewed = facts.deepCopy();
    renewed.scoped.observationValidUntilUnixMs =
        renewed.scoped.originalObservedAtUnixMs + Int64(30001);
    expect(
        () => TemporaryTargetPreviewView(
            request.execute.previewRuntimeTemporaryTargetRoute, renewed),
        throwsFormatException);
    expect(facts.scoped.hasActualRuleIndex(), true);
  });
}
