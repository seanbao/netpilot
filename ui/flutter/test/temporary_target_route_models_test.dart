import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_temporary_target_routes.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/temporary_target_route_models.dart';
import 'support/temporary_target_fixtures.dart';
import 'scoped_temporary_target_core_fixture_test.dart';

void main() {
  test('historical legacy comparison does not grant creation authority', () {
    final request = temporaryPreviewPair
        .request.execute.previewRuntimeTemporaryTargetRoute
        .deepCopy()
      ..verifiedComparisonIdentitySha256 = 'sha256:${'e' * 64}';
    expect(() => validateTemporaryTargetPreviewRequest(request),
        throwsFormatException);
  });
  test(
      'historical Core reads preserve installation while old previews cannot create',
      () {
    final states = <pb.RuntimeTemporaryTargetExecutionState>{};
    int reads = 0, previews = 0;
    for (final pair in temporaryWirePairs) {
      final request = pair.request.execute, response = pair.response.execute;
      if (request.hasReadRuntimeTemporaryTargetRoute()) {
        reads++;
        final view = TemporaryTargetRoutesView(
            request.readRuntimeTemporaryTargetRoute,
            response.readRuntimeTemporaryTargetRoute);
        states.addAll(view.records.map((r) => r.executionStatus.state));
        expect(view.facts.isFrozen, isTrue);
        expect(view.isFreshAt(view.facts.observedAtUnixMs.toInt()), isTrue);
        expect(
            view.isFreshAt(view.facts.observedAtUnixMs.toInt() - 1), isFalse);
        expect(view.isFreshAt(view.facts.observedAtUnixMs.toInt() + 15001),
            isFalse);
      }
      if (request.hasPreviewRuntimeTemporaryTargetRoute()) {
        previews++;
        expect(
            () => TemporaryTargetPreviewView(
                request.previewRuntimeTemporaryTargetRoute,
                response.previewRuntimeTemporaryTargetRoute),
            throwsFormatException);
      }
    }
    expect(reads, greaterThanOrEqualTo(4));
    expect(previews, greaterThan(0));
    expect(
        states,
        containsAll([
          pb.RuntimeTemporaryTargetExecutionState
              .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE,
          pb.RuntimeTemporaryTargetExecutionState
              .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE,
          pb.RuntimeTemporaryTargetExecutionState
              .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE,
          pb.RuntimeTemporaryTargetExecutionState
              .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL,
        ]));
  });

  test('misbound, incomplete and contradictory read facts fail closed', () {
    final pair = temporaryReadPair(pb.RuntimeTemporaryTargetExecutionState
        .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE);
    for (final change
        in <void Function(pb.ReadRuntimeTemporaryTargetRouteResponse)>[
      (r) => r.profileId = 'another-profile',
      (r) => r.complete = false,
      (r) => r.records.first.authority.rule.clearRuleIndex(),
      (r) => r.records.first.recordRevision = Int64(-1),
      (r) => r.records.first.executionStatus.ownerEpoch = 'another-owner',
      (r) => r.records.first.executionStatus.observedAtUnixMs =
          r.observedAtUnixMs - Int64.ONE,
      (r) => r.records.first.state = pb.RuntimeTemporaryTargetRouteState
          .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED,
      (r) => r.records.first.slotRevision = 'sha256:${'f' * 64}',
      (r) => r.records.add(r.records.first.deepCopy()),
    ]) {
      final response =
          pair.response.execute.readRuntimeTemporaryTargetRoute.deepCopy();
      change(response);
      expect(
          () => TemporaryTargetRoutesView(
              pair.request.execute.readRuntimeTemporaryTargetRoute, response),
          throwsFormatException);
    }
  });

  test(
      'permitted candidate is never presented as verified; no selection cannot apply',
      () {
    final (listRequest, listResponse) =
        scopedTemporaryCorePair('candidates-only');
    final list = TemporaryTargetPreviewView(
        listRequest.execute.previewRuntimeTemporaryTargetRoute,
        listResponse.execute.previewRuntimeTemporaryTargetRoute);
    expect(list.canApplyAt(list.facts.scoped.issuedAtUnixMs.toInt()), isFalse);
    expect(list.applyCommand, throwsFormatException);
    final (selectedRequest, selectedResponse) =
        scopedTemporaryCorePair('selected-preview');
    final selected = selectedRequest.execute.previewRuntimeTemporaryTargetRoute;
    for (final change
        in <void Function(pb.PreviewRuntimeTemporaryTargetRouteResponse)>[
      (r) =>
          r.scoped.selectedCandidate.candidateReference = 'made-from-a-label',
      (r) =>
          r.scoped.candidates.first.generations.first.generation = Int64.ZERO,
      (r) => r.scoped.selectedCandidate.adapterChain.clear(),
      (r) => r.slotRevision = 'sha256:${'f' * 64}',
      (r) => r.clearPreviewSha256(),
    ]) {
      final response = selectedResponse
          .execute.previewRuntimeTemporaryTargetRoute
          .deepCopy();
      change(response);
      expect(() => TemporaryTargetPreviewView(selected, response),
          throwsFormatException);
    }
  });

  test(
      'public read adapter validates selectors before calling transport and binds replies',
      () async {
    int calls = 0;
    final pair = temporaryReadPair(pb.RuntimeTemporaryTargetExecutionState
        .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE);
    final client = ControlV1TemporaryTargetRouteClient(
        (operation, request, result,
            {mutation = false,
            timeout,
            resumeHandle,
            profileContentLease,
            validateMutationResult}) async {
      calls++;
      expect(mutation, isFalse);
      return pair.response.execute;
    });
    await expectLater(client.readProfile(''), throwsFormatException);
    await expectLater(
        client.readRecord('p', 'bad-record'), throwsFormatException);
    expect(calls, 0);
    final selector =
        pair.request.execute.readRuntimeTemporaryTargetRoute.targetSlot;
    await client.readTarget(
        selector.profileId, temporaryTargetIdentityView(selector.target));
    expect(calls, 1);
    await expectLater(
        client.readTarget(
            'wrong-profile', temporaryTargetIdentityView(selector.target)),
        throwsFormatException);
  });
}
