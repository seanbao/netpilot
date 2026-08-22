import 'dart:convert';
import 'dart:io';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/control_v1_persistent_repair_contract.dart';
import 'package:netpilot/bridge/control_v1_persistent_repair_mutations.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/persistent_repair_models.dart';
import 'package:netpilot/bridge/profile_repair_input_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/rules/persistent_repair_draft_store.dart';
import 'support/captured_fixture_replay.dart';

const currentNativePersistentFolder =
    'android/app/src/test/resources/scoped_persistent_core_current';
const currentPortablePersistentFolder =
    'android/app/src/test/resources/scoped_profile_repair_inputs_core_current';

(pb.RequestEnvelope, pb.ResponseEnvelope) currentPersistentPair(String name,
    {bool portable = false}) {
  final dir = portable
      ? currentPortablePersistentFolder
      : currentNativePersistentFolder;
  final q = pb.RequestEnvelope.fromBuffer(
      File('$dir/$name.request.pb').readAsBytesSync());
  final r = pb.ResponseEnvelope.fromBuffer(
      File('$dir/$name.response.pb').readAsBytesSync());
  expect(q.protocolVersion, netPilotProtocolVersion);
  expect(r.protocolVersion, netPilotProtocolVersion);
  verifyCapturedFixture(
      portable
          ? 'scoped_profile_repair_inputs_core_current'
          : 'scoped_persistent_core_current',
      name,
      q,
      r);
  expect(q.schemaFingerprint, capturedFixtureFingerprint);
  expect(r.schemaFingerprint, capturedFixtureFingerprint);
  expect(q.requestId, r.requestId);
  return (q, r);
}

PersistentRepairPreviewView currentPersistentPreview() {
  final (q, r) = currentPersistentPair('preview');
  return PersistentRepairPreviewView(q.execute.previewRuntimePersistentRepair,
      r.execute.previewRuntimePersistentRepair);
}

void main() {
  test('historical scoped whole envelopes stay incompatible and unrepaired',
      () async {
    final historical = {
      'scoped_persistent_current_core': [
        'empty',
        'preview',
        'apply',
        'apply-replay',
        'active',
        'used',
        'revoke',
        'inactive'
      ],
      'scoped_profile_repair_inputs_core': [
        'initial-lifecycle',
        'export',
        'restore-preview',
        'restore',
        'restored-lifecycle',
        'page-first',
        'page-second',
        'page-unfenced',
        'delete',
        'page-stale',
        'delete-query-reopened',
        'delete-replay',
        'page-after-delete',
        'after-delete-lifecycle',
        'stale-restore',
        'stale-delete',
        'stale-delete-query'
      ],
    };
    for (final family in historical.entries) {
      for (final label in family.value) {
        final stem = 'android/app/src/test/resources/${family.key}/$label';
        final q = pb.RequestEnvelope.fromBuffer(
            File('$stem.request.pb').readAsBytesSync());
        final bytes = File('$stem.response.pb').readAsBytesSync();
        final r = pb.ResponseEnvelope.fromBuffer(bytes);
        expect(q.schemaFingerprint, isNot(netPilotSchemaFingerprint));
        expect(r.schemaFingerprint, q.schemaFingerprint);
        expect(r.requestId, q.requestId);
        var exchanges = 0;
        final client = NetPilotControlV1Client(
          hostBinding: ControlV1HostBinding(
            platform: common.Platform.PLATFORM_ANDROID,
            inlineProfileSourceName: 'historical-rejection-only',
            negotiationTimeout: const Duration(seconds: 5),
            requiredOperations: const [
              common.Operation.OPERATION_LIST_PROFILES
            ],
            optionalOperations: const [],
            exchange: (_, __) async {
              exchanges += 1;
              return bytes;
            },
          ),
          requestId: () => q.requestId,
          nowMs: () => r.completedUnixMs.toInt() - 1,
        );
        await expectLater(
            client.listProfiles(),
            throwsA(
              isA<NetPilotControlV1Exception>().having(
                (error) => error.message,
                'strict envelope rejection',
                'host response envelope failed strict correlation validation',
              ),
            ));
        expect(exchanges, 1);
      }
    }
  });
  test(
      'current actual Native raw preview apply replay install body use retirement are typed without rewriting bytes',
      () {
    final preview = currentPersistentPreview();
    expect(preview.isScoped, true);
    expect(preview.facts.hasReviewed(), false);
    expect(preview.facts.scoped.recipe.firstMember.name, 'healthy-alt');
    expect(
        preview.facts.scoped.evidence.original.layers.last.outcome, 'failed');
    expect(preview.facts.scoped.evidence.selected.bodyComplete, true);
    expect(preview.facts.scoped.businessCompletion, 'unconfirmed');
    expect(preview.canApplyAt(preview.facts.validUntilUnixMs.toInt()), false);
    expect(
        () => preview.applyCommand(
            acknowledgeExpandedScope: false, acknowledgePriority: false),
        throwsException);
    final preparedApply = preview.applyCommand(
        acknowledgeExpandedScope: false,
        acknowledgePriority: false,
        acknowledgePersistent: true);
    for (final name in ['apply', 'apply-replay', 'revoke']) {
      final (q, r) = currentPersistentPair(name);
      expect(r.hasError(), false);
      if (name == 'apply') expect(preparedApply, q.execute);
      expect(persistentRepairMutationFingerprint(q.execute),
          q.mutationRef.payloadFingerprint);
      validatePersistentRepairMutationResponse(q.execute, r.execute);
      final prepared = PreparedPersistentRepairMutation(
          q.execute, NetPilotMutationHandle(q.mutationRef));
      final intent = PendingTargetOperationView.persistentRepair(
          command: prepared, scoped: preview.facts.scoped);
      final restored = PendingTargetOperationView(
          pb.TargetOperationIntent.fromBuffer(intent.facts.writeToBuffer()));
      expect(restored.persistentScopedReview, preview.facts.scoped);
      expect(restored.persistentCommand.command.writeToBuffer(),
          q.execute.writeToBuffer());
      expect(restored.persistentPathLabel, contains('healthy-alt'));
      expect(restored.target.value, 'example.com');
    }
    final states = <String>{};
    for (final name in ['empty', 'active', 'used', 'inactive']) {
      final (q, r) = currentPersistentPair(name);
      final v = PersistentRepairsView(
          q.execute.readRuntimePersistentRepairs.profileId,
          r.execute.readRuntimePersistentRepairs);
      for (final record in v.facts.records) {
        expect(record.hasReviewed(), false);
        expect(record.recentUses, isEmpty);
        states.add(record.executionStatus.state);
        if (name == 'used') {
          final u = record.scopedRecentUses.single;
          expect(u.adapterChain, ['healthy-alt', 'Review']);
          expect(u.outcome, 'stream_complete');
          expect(u.uploadBytes.toStringUnsigned(), isNot('0'));
          expect(u.downloadBytes.toStringUnsigned(), isNot('0'));
        }
      }
    }
    expect(states, containsAll(['confirmed_active', 'confirmed_inactive']));
  });

  test(
      'current raw scoped response rejects mixed legacy DTO wrong branch permission and immutable use joins',
      () {
    final (q, r) = currentPersistentPair('preview');
    final request = q.execute.previewRuntimePersistentRepair;
    final response = r.execute.previewRuntimePersistentRepair;
    for (final changed in [
      request.deepCopy()..comparisonIdentitySha256 = 'sha256:${'1' * 64}',
      request.deepCopy()..selectedCandidateReference = 'foreign-opaque-branch',
      request.deepCopy()..persistentPermissions.proxyToDirect = true,
      request.deepCopy()..persistentPermissions.clearDirectToProxy(),
      request.deepCopy()..scoped.target.port = 8443,
    ]) {
      expect(() => PersistentRepairPreviewView(changed, response),
          throwsException);
    }
    final mixed = response.deepCopy()
      ..reviewed = pb.RuntimePersistentRepairReview();
    expect(() => PersistentRepairPreviewView(request, mixed), throwsException);
    final (readQ, readR) = currentPersistentPair('used');
    for (final outcome in [
      'adapter_return',
      'adapter_error',
      'adapter_return_error'
    ]) {
      final admitted = readR.execute.readRuntimePersistentRepairs.deepCopy();
      admitted.records.single.scopedRecentUses.single.outcome = outcome;
      expect(
          PersistentRepairsView(
                  readQ.execute.readRuntimePersistentRepairs.profileId,
                  admitted)
              .facts
              .records
              .single
              .scopedRecentUses
              .single
              .outcome,
          outcome);
    }
    final expanded = readR.execute.readRuntimePersistentRepairs.deepCopy();
    expanded.records.single.scoped.reviewed.scope.domainSuffixes
        .add('example.com');
    expanded.records.single.scoped.reviewed.scopeExpanded = true;
    expanded.records.single.scopedRecentUses.single.target.value =
        'cdn.example.com';
    expect(
        PersistentRepairsView(
                readQ.execute.readRuntimePersistentRepairs.profileId, expanded)
            .facts
            .records
            .single
            .scopedRecentUses
            .single
            .target
            .value,
        'cdn.example.com');
    for (final field in ['branch', 'revision', 'rule', 'fake', 'snapshot']) {
      final bad = readR.execute.readRuntimePersistentRepairs.deepCopy();
      final record = bad.records.single, use = record.scopedRecentUses.single;
      if (field == 'branch') {
        use.adapterChain[use.adapterChain.length - 1] = 'foreign-root';
      }
      if (field == 'revision') use.savedRecordRevision += 1;
      if (field == 'rule') use.rule.ruleIndex += 1;
      if (field == 'fake') use.destinationIsFakeIp = true;
      if (field == 'snapshot') record.executionStatus.snapshotGeneration += 1;
      expect(
          () => PersistentRepairsView(
              readQ.execute.readRuntimePersistentRepairs.profileId, bad),
          throwsException);
    }
  });

  test(
      'portable real SQLite raw recipe pagination stays inert and exact deletion/query/replay survive reopen',
      () async {
    final (firstQ, firstR) =
        currentPersistentPair('page-first', portable: true);
    final (_, secondR) = currentPersistentPair('page-second', portable: true);
    var reads = 0;
    final client = ControlV1ProfileRepairInputClient((op, sent, result,
            {mutation = false,
            timeout,
            resumeHandle,
            profileContentLease,
            validateMutationResult}) async {
      expect(op, common.Operation.OPERATION_READ_PROFILE_REPAIR_INPUTS);
      expect(mutation, false);
      final read = sent.readProfileRepairInputs;
      expect(read.offset, reads == 0 ? 0 : 8);
      if (reads > 0) {
        expect(read.expectedInputsRevision,
            firstR.execute.readProfileRepairInputs.inputsRevision);
        expect(read.expectedConfigurationRevision,
            firstR.execute.readProfileRepairInputs.configurationRevision);
      }
      return reads++ == 0 ? firstR.execute : secondR.execute;
    },
        prepareHandle: (_, __) =>
            throw StateError('read never creates a mutation'));
    final view =
        await client.read(firstQ.execute.readProfileRepairInputs.profileId);
    expect(reads, 2);
    expect(view.inputs, hasLength(10));
    final input = view.inputs.first;
    expect(input.selectedPath, isEmpty);
    expect(input.hasScopedRecipe(), true);
    expect(profileRepairInputPathLabel(input), contains('Original → member'));
    final draft = PersistentRepairDraft(
        profileId: view.profileId,
        configurationRevision: view.configurationRevision,
        target: input.target,
        scopedRecipe: input.scopedRecipe,
        fields: [
          input.scope.domains.join('\n'),
          '',
          input.scope.addressPrefixes.join('\n'),
          ''
        ],
        customScope: true,
        writeId: PersistentRepairDraft.newWriteId(),
        updatedAtMs: 1);
    final restored = PersistentRepairDraft.fromJson(
        jsonDecode(jsonEncode(draft.toJson())) as Map<String, dynamic>);
    expect(restored.scopedRecipe, input.scopedRecipe);
    expect(restored.selectedPath.name, isEmpty);
    expect(restored.toJson().keys, isNot(contains('comparison_reference')));
    final mixed = input.deepCopy()..selectedPath = 'member';
    expect(() => validateProfileRepairInput(mixed), throwsException);
    final changed = input.deepCopy()..scopedRecipe.nestedBehavior = 'flatten';
    expect(() => validateProfileRepairInput(changed), throwsException);
    final (deleteQ, deleteR) = currentPersistentPair('delete', portable: true);
    final prepared = PreparedProfileRepairInputDeletion(
        deleteQ.execute.deleteProfileRepairInput,
        NetPilotMutationHandle(deleteQ.mutationRef));
    var saved = false;
    final writer = ControlV1ProfileRepairInputClient((op, sent, result,
        {mutation = false,
        timeout,
        resumeHandle,
        profileContentLease,
        validateMutationResult}) async {
      expect(saved, true);
      expect(sent, deleteQ.execute);
      expect(resumeHandle!.toProto(), deleteQ.mutationRef);
      return deleteR.execute;
    }, prepareHandle: (_, __) => throw StateError('exact preexisting command'));
    final receipt = await writer.sendPrepared(prepared,
        persistBeforeSend: () async => saved = true);
    expect(
        receipt.mutation.state, common.MutationState.MUTATION_STATE_COMMITTED);
    final intent = PendingTargetOperationView.repairInputDelete(
        command: prepared,
        input: view.inputs.singleWhere(
            (v) => v.identitySha256 == prepared.command.inputSha256));
    final recovered = PendingTargetOperationView(
        pb.TargetOperationIntent.fromBuffer(intent.facts.writeToBuffer()));
    expect(recovered.repairInputDeletion.command, prepared.command);
    final (_, queried) =
        currentPersistentPair('delete-query-reopened', portable: true);
    expect(
        queried.execute.queryMutation.receipt.ref, prepared.handle.toProto());
    for (final name in [
      'page-stale',
      'page-unfenced',
      'stale-delete',
      'stale-restore'
    ]) {
      final (_, failure) = currentPersistentPair(name, portable: true);
      expect(failure.hasError(), true);
    }
  });
}
