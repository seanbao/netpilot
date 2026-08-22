import 'dart:convert';
import 'dart:io';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/control_v1_target_evidence.dart';
import 'package:netpilot/bridge/control_v1_target_operation_intent.dart';
import 'package:netpilot/bridge/control_v1_target_verification.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/bridge/target_operation_intent_recovery.dart';
import 'package:netpilot/bridge/target_verification_models.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;

pb.RequestEnvelope request(String name) => pb.RequestEnvelope()
  ..mergeFromProto3Json(jsonDecode(
      File('../../contracts/netpilot/v1/testdata/$name.request.json')
          .readAsStringSync()));
pb.ExecuteResponse response(String name) => (pb.ResponseEnvelope()
      ..mergeFromProto3Json(jsonDecode(
          File('../../contracts/netpilot/v1/testdata/$name.response.json')
              .readAsStringSync())))
    .execute;

PendingTargetOperationView clearIntent() {
  final r = request('clear_runtime_target_evidence/minimal');
  return PendingTargetOperationView(pb.TargetOperationIntent(
      intentId: 'toi1_${'a' * 32}',
      createdUnixMs: r.mutationRef.createdUnixMs,
      clear_10: pb.PendingTargetClearIntent(
          command: r.execute.clearRuntimeTargetEvidence,
          mutationRef: r.mutationRef)));
}

PendingTargetOperationView verificationIntent() =>
    PendingTargetOperationView.verification(
        command: TargetVerificationCommandView(
            request('verify_runtime_target/begin')
                .execute
                .verifyRuntimeTarget
                .begin),
        createdUnixMs: 1735689600000,
        intentId: 'toi1_${'b' * 32}');
TargetOperationIntentSnapshotView snapshot(PendingTargetOperationView? intent,
        [String? revision]) =>
    TargetOperationIntentSnapshotView(pb.TargetOperationIntentSnapshot(
        revision: revision ?? 'pti1_${'c' * 32}', intent: intent?.facts));

class Transport {
  final calls = <pb.ExecuteRequest>[];
  final handles = <NetPilotMutationHandle?>[];
  late pb.ExecuteResponse Function(pb.ExecuteRequest) reply;
  Future<pb.ExecuteResponse> execute(common.Operation operation,
      pb.ExecuteRequest r, pb.ExecuteResponse_Result result,
      {bool mutation = false,
      Duration? timeout,
      NetPilotMutationHandle? resumeHandle,
      ProfileContentLeaseView? profileContentLease,
      void Function(pb.ExecuteResponse)? validateMutationResult}) async {
    calls.add(r.deepCopy());
    handles.add(resumeHandle);
    if (operation == common.Operation.OPERATION_TARGET_OPERATION_INTENT) {
      expect(mutation, isFalse);
      expect(resumeHandle, isNull);
    }
    final value = reply(r);
    expect(value.whichResult(), result);
    validateMutationResult?.call(value);
    return value;
  }
}

class Store implements TargetOperationIntentClientPort {
  Store(this.value);
  TargetOperationIntentSnapshotView value;
  int reads = 0, creates = 0, deletes = 0;
  Object? readError;
  @override
  Future<TargetOperationIntentSnapshotView> read() async {
    reads++;
    if (readError != null) throw readError!;
    return value;
  }

  @override
  Future<TargetOperationIntentSnapshotView> create(
      String expectedRevision, PendingTargetOperationView intent) async {
    creates++;
    throw StateError('recovery attempted create');
  }

  @override
  Future<TargetOperationIntentSnapshotView> delete(
      TargetOperationIntentSnapshotView expected) async {
    deletes++;
    throw StateError('recovery attempted deletion');
  }
}

void main() {
  test('both frozen commands restore exactly and expose immutable bytes', () {
    for (final intent in [clearIntent(), verificationIntent()]) {
      final wire = intent.facts.writeToBuffer();
      final restored =
          PendingTargetOperationView(pb.TargetOperationIntent.fromBuffer(wire));
      expect(restored.facts, intent.facts);
      expect(restored.contentSha256, intent.contentSha256);
      expect(() => restored.facts.profileDisplayName = 'changed',
          throwsUnsupportedError);
      wire[0] ^= 1;
      expect(restored.facts, intent.facts);
    }
    expect(clearIntent().clearHandle.toProto(),
        request('clear_runtime_target_evidence/minimal').mutationRef);
    expect(
        verificationIntent().verificationCommand.facts,
        request('verify_runtime_target/begin')
            .execute
            .verifyRuntimeTarget
            .begin);
  });

  test(
      'metadata rejects mismatched clear fingerprint and credential-shaped input',
      () {
    final original = clearIntent().facts;
    final changed = original.deepCopy();
    changed.clear_10.command.expectedTargetEpoch = Int64(99);
    expect(() => PendingTargetOperationView(changed), throwsFormatException);
    final invalid = original.deepCopy()..profileDisplayName = 'a\nb';
    expect(() => PendingTargetOperationView(invalid), throwsFormatException);
    final verification = verificationIntent().facts.deepCopy();
    verification.verification.httpContract =
        pb.RuntimeTargetVerificationHTTPContract(
            path: '/check?token=secret', statusCode: 200, bodySha256: 'a' * 64);
    expect(
        () => PendingTargetOperationView(verification), throwsFormatException);
  });

  test(
      'typed client requires correlated create and delete and never treats a missing response as empty',
      () async {
    final transport = Transport();
    final client = ControlV1TargetOperationIntentClient(transport.execute);
    final intent = clearIntent(), saved = snapshot(clearIntent());
    transport.reply = (_) => pb.ExecuteResponse(
        targetOperationIntent: pb.TargetOperationIntentResponse(
            snapshot: snapshot(null, 'pti1_empty').facts));
    expect((await client.read()).intent, isNull);
    transport.reply = (_) => pb.ExecuteResponse(
        targetOperationIntent:
            pb.TargetOperationIntentResponse(snapshot: saved.facts));
    expect((await client.create('pti1_empty', intent)).intent!.facts,
        intent.facts);
    expect(transport.calls.last.targetOperationIntent.create_2.expectedRevision,
        'pti1_empty');
    expect(transport.calls.last.targetOperationIntent.create_2.intent,
        intent.facts);
    transport.reply = (_) => pb.ExecuteResponse(
        targetOperationIntent: pb.TargetOperationIntentResponse(
            snapshot: snapshot(null, 'pti1_${'d' * 32}').facts));
    expect((await client.delete(saved)).intent, isNull);
    expect(
        transport.calls.last.targetOperationIntent.delete.expectedIntentSha256,
        intent.contentSha256);
    transport.reply = (_) => pb.ExecuteResponse(
        targetOperationIntent: pb.TargetOperationIntentResponse());
    await expectLater(client.read(), throwsFormatException);
    transport.reply =
        (_) => throw const NetPilotControlV1Exception('storage unavailable');
    await expectLater(
        client.read(), throwsA(isA<NetPilotControlV1Exception>()));
  });

  test('response mismatch cannot confirm persistence or deletion', () async {
    final t = Transport();
    final c = ControlV1TargetOperationIntentClient(t.execute);
    t.reply = (_) => pb.ExecuteResponse(
        targetOperationIntent: pb.TargetOperationIntentResponse(
            snapshot: snapshot(verificationIntent()).facts));
    await expectLater(
        c.create('pti1_empty', clearIntent()), throwsFormatException);
    await expectLater(c.delete(snapshot(clearIntent())), throwsFormatException);
  });

  test(
      'prepare clear does not send and persistence failure prevents first mutation',
      () async {
    final transport = Transport();
    final old = clearIntent();
    final client = ControlV1TargetEvidenceClient(transport.execute,
        prepareClearHandle: (fingerprint) {
      expect(fingerprint, old.clearHandle.payloadFingerprint);
      return old.clearHandle;
    });
    final handle = client.prepareClear(old.clearCommand);
    expect(transport.calls, isEmpty);
    await expectLater(
        client.sendPreparedClear(old.clearCommand, handle,
            persistBeforeSend: (_, __) async {
          throw const FileSystemException('disk full');
        }),
        throwsA(isA<FileSystemException>()));
    expect(transport.calls, isEmpty);
    var persisted = false;
    transport.reply = (_) {
      expect(persisted, isTrue);
      return response('clear_runtime_target_evidence/minimal');
    };
    await client.sendPreparedClear(old.clearCommand, handle,
        persistBeforeSend: (command, ref) async {
      expect(ref.toProto(), handle.toProto());
      expect(command.profileId, old.profileId);
      persisted = true;
    });
    expect(transport.calls.length, 1);
    expect(transport.handles.single!.toProto(), handle.toProto());
  });

  test(
      'startup recovery queries historical clear only and retains the global slot',
      () async {
    final store = Store(snapshot(clearIntent()));
    final t = Transport();
    t.reply = (r) {
      expect(r.hasQueryMutation(), isTrue);
      return response('query_mutation/target-clear');
    };
    final result = await recoverPendingTargetOperation(
        store: store,
        clearClient: ControlV1TargetEvidenceClient(t.execute),
        verificationClient: ControlV1TargetVerificationClient(t.execute));
    expect(result.clearStatus!.status.isTerminal, isTrue);
    expect(result.snapshot.intent!.facts, clearIntent().facts);
    expect(
        t.calls.single.queryMutation.ref, clearIntent().clearHandle.toProto());
    expect(store.creates, 0);
    expect(store.deletes, 0);
  });

  test(
      'a matching clear payload with a different nonce cannot settle the saved intent',
      () async {
    final t = Transport();
    final original = clearIntent();
    final reply = response('clear_runtime_target_evidence/minimal').deepCopy();
    final ref = reply.clearRuntimeTargetEvidence.mutation.ref;
    ref.logicalId = 'm1:${ref.createdUnixMs}:${ref.expiresUnixMs}:${'e' * 32}';
    t.reply = (_) => reply;
    final client = ControlV1TargetEvidenceClient(t.execute);
    await expectLater(
        client.sendPreparedClear(original.clearCommand, original.clearHandle,
            persistBeforeSend: (_, __) async {}),
        throwsA(isA<NetPilotControlV1Exception>()));
    expect(t.calls, hasLength(1));
  });

  test(
      'verification not_found after process restart cannot begin or discard old ticket',
      () async {
    final intent = verificationIntent(),
        store = Store(snapshot(verificationIntent()));
    final t = Transport();
    t.reply = (r) {
      expect(r.verifyRuntimeTarget.hasQuery(), isTrue);
      return pb.ExecuteResponse(
          verifyRuntimeTarget: pb.VerifyRuntimeTargetResponse(
              ticket: intent.verificationCommand.facts.ticket,
              disposition: 'not_found',
              reasonCode: 'verification_unknown',
              manualScope: 'manual_target_no_app_identity'));
    };
    final result = await recoverPendingTargetOperation(
        store: store,
        clearClient: ControlV1TargetEvidenceClient(t.execute),
        verificationClient: ControlV1TargetVerificationClient(t.execute,
            nowMs: () => 1800000000000));
    expect(t.calls.length, 1);
    expect(t.calls.single.verifyRuntimeTarget.query,
        intent.verificationCommand.facts.ticket);
    // Whether the strict result decoder accepts the synthetic not_found or
    // reports a query error, recovery must preserve the original pending bytes.
    expect(result.snapshot.intent!.facts, intent.facts);
    expect(store.creates, 0);
    expect(store.deletes, 0);
  });

  test(
      'storage failure blocks recovery and query errors preserve the original pending metadata',
      () async {
    final store = Store(snapshot(clearIntent()))
      ..readError = const FileSystemException('corrupt');
    final t = Transport()
      ..reply =
          (_) => throw const NetPilotControlV1Exception('owner unavailable');
    Future<TargetOperationRecoveryView> recover() =>
        recoverPendingTargetOperation(
            store: store,
            clearClient: ControlV1TargetEvidenceClient(t.execute),
            verificationClient: ControlV1TargetVerificationClient(t.execute));
    await expectLater(recover(), throwsA(isA<FileSystemException>()));
    expect(t.calls, isEmpty);
    store.readError = null;
    final value = await recover();
    expect(value.queryError, isNotNull);
    expect(value.snapshot.intent!.facts, clearIntent().facts);
    expect(store.creates, 0);
    expect(store.deletes, 0);
  });
}
