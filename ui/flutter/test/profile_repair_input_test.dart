import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/target_operation_outcome.dart';
import 'package:netpilot/bridge/control_v1_adapters.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/control_v1_daily_use.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/profile_repair_input_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'temporary_target_operation_coordinator_test.dart'
    show TemporaryIntentStore;

const inputFixtureDirectory =
    'android/app/src/test/resources/profile_repair_input_core_current';
pb.RequestEnvelope inputRequest(String name) => pb.RequestEnvelope.fromBuffer(
    File('$inputFixtureDirectory/$name.request.pb').readAsBytesSync());
pb.ResponseEnvelope inputResponse(String name) =>
    pb.ResponseEnvelope.fromBuffer(
        File('$inputFixtureDirectory/$name.response.pb').readAsBytesSync());

/// Replays actual captured Core bytes through the production input client.
/// Faults mutate transport replies, not the recorded Core evidence.
class InputWire {
  final sent = <pb.ExecuteRequest>[];
  String? fault;
  bool loseDelete = false, persisted = false;
  late final deletion = inputRequest('delete');
  late final client =
      ControlV1ProfileRepairInputClient(execute, prepareHandle: (op, hash) {
    expect(op, deletion.mutationRef.operation);
    expect(hash, deletion.mutationRef.payloadFingerprint);
    return NetPilotMutationHandle(deletion.mutationRef);
  });
  Future<pb.ExecuteResponse> execute(common.Operation op,
      pb.ExecuteRequest request, pb.ExecuteResponse_Result result,
      {bool mutation = false,
      Duration? timeout,
      NetPilotMutationHandle? resumeHandle,
      ProfileContentLeaseView? profileContentLease,
      void Function(pb.ExecuteResponse)? validateMutationResult}) async {
    sent.add(request.deepCopy());
    if (request.hasReadProfileRepairInputs()) {
      final page = request.readProfileRepairInputs;
      final value =
          inputResponse(page.offset == 0 ? 'page-first' : 'page-second')
              .execute
              .deepCopy();
      expect(page.limit, 8);
      if (page.offset > 0) {
        expect(
            page.expectedConfigurationRevision,
            inputResponse('page-first')
                .execute
                .readProfileRepairInputs
                .configurationRevision);
        expect(
            page.expectedInputsRevision,
            inputResponse('page-first')
                .execute
                .readProfileRepairInputs
                .inputsRevision);
        final data = value.readProfileRepairInputs;
        switch (fault) {
          case 'revision':
            data.inputsRevision = 'sha256:${'f' * 64}';
          case 'configuration':
            data.configurationRevision = 'sha256:${'f' * 64}';
          case 'total':
            data.totalCount = 11;
            data.complete = false;
          case 'duplicate':
            data.inputs[1] = inputResponse('page-first')
                .execute
                .readProfileRepairInputs
                .inputs
                .first;
          case 'lineage':
            data.sourceStateVersion.lineage = 's1:${'f' * 32}';
          case 'generation':
            data.sourceStateVersion.generation = Int64(1);
          case 'empty':
            data.inputs.clear();
            data.complete = false;
          case 'complete':
            data.complete = false;
          case 'offset':
            data.offset = 0;
        }
      }
      return value;
    }
    if (request.hasDeleteProfileRepairInput()) {
      expect(persisted, isTrue);
      expect(request, deletion.execute);
      expect(resumeHandle!.toProto(), deletion.mutationRef);
      expect(mutation, isTrue);
      if (loseDelete) throw StateError('reply lost after Core commit');
      final value = inputResponse('delete').execute;
      validateMutationResult?.call(value);
      return value;
    }
    expect(request.queryMutation.ref, deletion.mutationRef);
    return inputResponse('delete-query-reopened').execute;
  }
}

void main() {
  test('historical portable whole envelopes stay incompatible and unrepaired',
      () async {
    for (final label in [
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
    ]) {
      final stem =
          'android/app/src/test/resources/profile_repair_input_core/$label';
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
          requiredOperations: const [common.Operation.OPERATION_LIST_PROFILES],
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
  });
  test(
      'historical settings-aware lifecycle bodies preserve the repair-state fence without relabelling envelopes',
      () async {
    // This historical d52e Core run already contains the settings summary.
    // Its pinned business bodies can exercise today's DTO validation, while
    // its unmodified outer envelopes remain incompatible with current transport.
    const capturedFingerprint =
        'sha256:d52e035864bb0c552f618cf6a44ad10ecf9d175604fd9b46ed6c695c961241ad';
    const directory =
        'android/app/src/test/resources/profile_repair_input_settings_core_current';
    final proofBytes = File('$directory/provenance.json').readAsBytesSync();
    expect(sha256.convert(proofBytes).toString(),
        '1f47046beee89bc0b63a97901fc5bf1d1c1424bce3a266b60fd23cc8512acdc3');
    final proof = jsonDecode(utf8.decode(proofBytes)) as Map<String, dynamic>;
    expect(proof['producer'],
        'TestProfileRepairInputBinaryRestorePaginationDeleteAndSQLiteReopen');
    expect(proof['schema_fingerprint'], capturedFingerprint);
    expect(proof['schema_fingerprint'], isNot(netPilotSchemaFingerprint));
    expect(
        proof['labels'], ['initial-lifecycle', 'restore-preview', 'restore']);
    expect(proof['pair_count'], 3);
    expect(proof['source_pair_count'], 17);
    expect(proof['selected_PB_bytes_unmodified'], isTrue);
    final producerBytes =
        File('$directory/producer-provenance.json').readAsBytesSync();
    expect(sha256.convert(producerBytes).toString(),
        proof['producer_provenance_sha256']);
    final producer =
        jsonDecode(utf8.decode(producerBytes)) as Map<String, dynamic>;
    expect(producer['producer'], proof['producer']);
    expect(producer['schema_fingerprint'], capturedFingerprint);
    expect(producer['labels'], hasLength(17));
    final files = (proof['files'] as List).cast<Map<String, dynamic>>();
    expect(files, hasLength(6));
    final pairs = <String, (pb.RequestEnvelope, pb.ResponseEnvelope)>{};
    for (final label in ['initial-lifecycle', 'restore-preview', 'restore']) {
      List<int> member(String side) {
        final name = '$label.$side.pb';
        final pin = files.where((row) => row['name'] == name).single;
        final bytes = File('$directory/$name').readAsBytesSync();
        expect(bytes.length, pin['bytes']);
        expect(sha256.convert(bytes).toString(), pin['sha256']);
        return bytes;
      }

      final q = pb.RequestEnvelope.fromBuffer(member('request'));
      final responseBytes = member('response');
      final r = pb.ResponseEnvelope.fromBuffer(responseBytes);
      expect(q.protocolVersion, 1);
      expect(r.protocolVersion, 1);
      expect(q.schemaFingerprint, capturedFingerprint);
      expect(r.schemaFingerprint, q.schemaFingerprint);
      expect(r.requestId, q.requestId);
      expect(r.hasError(), isFalse);
      expect(r.execute.whichResult().name, q.execute.whichOperation().name);
      pairs[label] = (q, r);
      var exchanges = 0;
      final strictClient = NetPilotControlV1Client(
        hostBinding: ControlV1HostBinding(
          platform: common.Platform.PLATFORM_ANDROID,
          inlineProfileSourceName: 'historical-settings-rejection-only',
          negotiationTimeout: const Duration(seconds: 5),
          requiredOperations: const [common.Operation.OPERATION_LIST_PROFILES],
          optionalOperations: const [],
          exchange: (_, __) async {
            exchanges++;
            return Uint8List.fromList(responseBytes);
          },
        ),
        requestId: () => q.requestId,
        nowMs: () => r.completedUnixMs.toInt() - 1,
      );
      await expectLater(
          strictClient.listProfiles(),
          throwsA(isA<NetPilotControlV1Exception>().having(
              (error) => error.message,
              'historical envelope rejection',
              'host response envelope failed strict correlation validation')));
      expect(exchanges, 1);
    }
    pb.RequestEnvelope capturedRequest(String name) =>
        pairs[name]!.$1.deepCopy();
    pb.ResponseEnvelope capturedResponse(String name) =>
        pairs[name]!.$2.deepCopy();
    final original = capturedRequest('restore');
    final command = original.execute.applyProfileUpdate.command;
    final lease = original.profileContentLease;
    final update = ProfileUpdateView(
        kind: ProfileUpdateKindView.backup,
        profileId: command.profileId,
        configurationRevision: command.expectedConfigurationRevision,
        repairStateRevision: command.expectedRepairStateRevision,
        contentLease: ProfileContentLeaseView(
            opaqueToken: lease.opaqueToken,
            createdUnixMs: lease.createdUnixMs.toInt(),
            expiresUnixMs: lease.expiresUnixMs.toInt(),
            descriptor: ProfileContentDescriptorView(
                contentSizeBytes: lease.descriptor.contentSizeBytes.toInt(),
                contentSha256: lease.descriptor.contentSha256)));
    var wrong = false;
    final client = ControlV1DailyUseClient((op, request, result,
        {bool mutation = false,
        Duration? timeout,
        NetPilotMutationHandle? resumeHandle,
        ProfileContentLeaseView? profileContentLease,
        void Function(pb.ExecuteResponse)? validateMutationResult}) async {
      if (request.hasGetProfileLifecycle()) {
        return capturedResponse('initial-lifecycle').execute;
      }
      if (request.hasPreviewProfileUpdate()) {
        expect(request.previewProfileUpdate.command, command);
        final response = capturedResponse('restore-preview').execute;
        expect(response.previewProfileUpdate.hasCurrentSettings(), isTrue);
        expect(response.previewProfileUpdate.hasCandidateSettings(), isTrue);
        expect(response.previewProfileUpdate.hasOverlayRulesChanged(), isTrue);
        expect(response.previewProfileUpdate.hasAppScopeSelectionChanged(),
            isTrue);
        if (wrong) {
          response.previewProfileUpdate.expectedRepairStateRevision =
              'sha256:${'f' * 64}';
        }
        return response;
      }
      expect(request.applyProfileUpdate.command, command);
      expect(profileContentLease, same(update.contentLease));
      final response = capturedResponse('restore').execute;
      validateMutationResult?.call(response);
      return response;
    });
    final lifecycle = await client.profileLifecycle(command.profileId);
    expect(lifecycle.repairStateRevision, command.expectedRepairStateRevision);
    final preview = await client.previewProfileUpdate(update);
    expect(preview.restoredRepairInputCount, 10);
    expect(preview.repairStateRevision, lifecycle.repairStateRevision);
    await client.applyProfileUpdate(update);
    wrong = true;
    await expectLater(
        client.previewProfileUpdate(update), throwsFormatException);
  });
  test('actual Core pages preserve ten editing inputs and pin both revisions',
      () async {
    final wire = InputWire();
    final first = inputResponse('page-first').execute.readProfileRepairInputs;
    final value = await wire.client.read(first.profileId);
    expect(value.inputs, hasLength(10));
    expect(wire.sent, hasLength(2));
    expect(value.inputs.last.target.value, 'cdn9.example.com');
    expect(value.inputs.every((i) => i.previousState == 'disabled'), isTrue);
    expect(() => value.inputs.first.selectedPath = 'changed',
        throwsUnsupportedError);
  });
  for (final fault in [
    'revision',
    'configuration',
    'total',
    'duplicate',
    'lineage',
    'generation',
    'empty',
    'complete',
    'offset'
  ]) {
    test('input pagination rejects $fault without returning a partial list',
        () async {
      final wire = InputWire()..fault = fault;
      await expectLater(
          wire.client
              .read(wire.deletion.execute.deleteProfileRepairInput.profileId),
          throwsA(isA<NetPilotControlV1Exception>()));
      expect(wire.sent, hasLength(2));
    });
  }
  test(
      'actual deletion is persisted before send and round trips its exact intent',
      () async {
    final wire = InputWire();
    final prepared =
        wire.client.prepare(wire.deletion.execute.deleteProfileRepairInput);
    final input = inputResponse('page-first')
        .execute
        .readProfileRepairInputs
        .inputs
        .first;
    final pending = PendingTargetOperationView.repairInputDelete(
        command: prepared, input: input);
    final loaded = PendingTargetOperationView(
        pb.TargetOperationIntent.fromBuffer(pending.facts.writeToBuffer()));
    expect(loaded.contentSha256, pending.contentSha256);
    expect(loaded.target.value, input.target.value);
    expect(loaded.target.port, input.target.port);
    expect(loaded.target.protocol, input.target.protocol);
    expect(loaded.target.family, input.target.family);
    expect(loaded.profileId, prepared.command.profileId);
    final result =
        await wire.client.sendPrepared(prepared, persistBeforeSend: () async {
      wire.persisted = true;
    });
    expect(result.mutation.ref, prepared.handle.toProto());
    final query = await wire.client.query(prepared);
    expect(query.committedProfileId, prepared.command.profileId);
  });
  test(
      'lost delete reply reopens as query only and Done deletes the exact slot',
      () async {
    final wire = InputWire()..loseDelete = true;
    final store = TemporaryIntentStore();
    store.afterCreate = () async {
      wire.persisted = true;
    };
    final owner = TargetOperationCoordinator(
        store: store,
        clearClient: null,
        verificationClient: null,
        repairInputs: wire.client);
    addTearDown(owner.dispose);
    await owner.refresh();
    await expectLater(
        owner.deleteRepairInput(wire.deletion.execute.deleteProfileRepairInput,
            input: inputResponse('page-first')
                .execute
                .readProfileRepairInputs
                .inputs
                .first,
            profileDisplayName: 'fixture',
            canSendReviewed: () => true),
        throwsStateError);
    final saved = owner.pending!;
    expect(wire.sent, hasLength(1));
    final recovered = TargetOperationCoordinator(
        store: store,
        clearClient: null,
        verificationClient: null,
        repairInputs: wire.client);
    addTearDown(recovered.dispose);
    await recovered.refresh();
    await recovered.refresh();
    expect(recovered.pending!.contentSha256, saved.contentSha256);
    expect(recovered.confirmedTerminal, isTrue);
    expect(TargetOperationOutcome.from(recovered),
        TargetOperationOutcome.repairInputDeleted);
    expect(wire.sent.skip(1).every((v) => v.hasQueryMutation()), isTrue);
    await recovered.dismissReviewed(recovered.snapshot!);
    expect(recovered.pending, isNull);
    expect(store.deletes, 1);
  });
  test('changed review during durable save leaves an unsent recoverable intent',
      () async {
    final wire = InputWire();
    final store = TemporaryIntentStore();
    var current = true;
    store.afterCreate = () async {
      current = false;
      wire.persisted = true;
    };
    final owner = TargetOperationCoordinator(
        store: store,
        clearClient: null,
        verificationClient: null,
        repairInputs: wire.client);
    addTearDown(owner.dispose);
    await owner.refresh();
    await expectLater(
        owner.deleteRepairInput(wire.deletion.execute.deleteProfileRepairInput,
            input: inputResponse('page-first')
                .execute
                .readProfileRepairInputs
                .inputs
                .first,
            profileDisplayName: 'fixture',
            canSendReviewed: () => current),
        throwsStateError);
    expect(wire.sent, isEmpty);
    expect(owner.locallyUnsent, isTrue);
    expect(owner.pending, isNotNull);
  });
}

/// Explicit UI fixture; no claim that a subset is the complete Core collection.
class InputPanelClient implements ProfileRepairInputClientPort {
  InputPanelClient(this.wire);
  final InputWire wire;
  String? selectedPath;
  bool fail = false;
  @override
  Future<ProfileRepairInputsView> read(String profile) async {
    if (fail) throw StateError('read failed');
    final p = inputResponse('page-first').execute.readProfileRepairInputs;
    final item = p.inputs.first.deepCopy();
    if (selectedPath != null) item.selectedPath = selectedPath!;
    return ProfileRepairInputsView(
        profileId: profile,
        configurationRevision: p.configurationRevision,
        inputsRevision: p.inputsRevision,
        sourceStateVersion: controlV1StateVersionView(p.sourceStateVersion),
        inputs: [item]);
  }

  @override
  PreparedProfileRepairInputDeletion prepare(
          pb.DeleteProfileRepairInputRequest c) =>
      wire.client.prepare(c);
  @override
  Future<reads.RuntimeMutationResponse> sendPrepared(
          PreparedProfileRepairInputDeletion c,
          {required Future<void> Function() persistBeforeSend}) =>
      wire.client.sendPrepared(c, persistBeforeSend: persistBeforeSend);
  @override
  Future<pb.QueryMutationResponse> query(
          PreparedProfileRepairInputDeletion c) =>
      wire.client.query(c);
}
