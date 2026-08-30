import 'dart:convert';
import 'dart:io';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/bridge/target_verification_models.dart';
import 'support/target_evidence_fixtures.dart';

const command = TargetClearCommandView(
    profileId: 'profile-a',
    configurationRevision: targetFixtureHash,
    scopeIdentitySha256: targetFixtureHash,
    scopeEpoch: 7,
    target: targetFixtureIdentity,
    targetEpoch: 1);

class FaultStore extends TargetIntentFixtureStore {
  Object? readError, beforeCreateError, afterCreateError;
  int reads = 0, creates = 0, deletes = 0;
  void Function()? afterCreate;
  @override
  Future<TargetOperationIntentSnapshotView> read() async {
    reads++;
    if (readError != null) throw readError!;
    return super.read();
  }

  @override
  Future<TargetOperationIntentSnapshotView> create(
      String revision, PendingTargetOperationView intent) async {
    creates++;
    if (beforeCreateError != null) throw beforeCreateError!;
    final saved = await super.create(revision, intent);
    afterCreate?.call();
    if (afterCreateError != null) throw afterCreateError!;
    return saved;
  }

  @override
  Future<TargetOperationIntentSnapshotView> delete(
      TargetOperationIntentSnapshotView expected) async {
    deletes++;
    return super.delete(expected);
  }
}

class RecordingClear extends TargetEvidenceFixtureClient {
  RecordingClear(this.store);
  final FaultStore store;
  @override
  Future<TargetClearCommitView> clearTarget(TargetClearCommandView value,
      {NetPilotMutationHandle? resumeHandle}) async {
    final saved = store.value.intent!;
    expect(saved.clearHandle.toProto(), resumeHandle!.toProto());
    expect(saved.clearCommand.profileId, value.profileId);
    expect(saved.clearCommand.scopeIdentitySha256, value.scopeIdentitySha256);
    expect(saved.clearCommand.targetEpoch, value.targetEpoch);
    return super.clearTarget(value, resumeHandle: resumeHandle);
  }
}

class VerificationClient implements TargetVerificationClientPort {
  final queries = <TargetVerificationCommandView>[];
  int begins = 0, cancels = 0;
  String disposition = 'not_found';
  @override
  Future<TargetVerificationReceiptView> query(
      TargetVerificationCommandView value) async {
    queries.add(value);
    return TargetVerificationReceiptView(pb.VerifyRuntimeTargetResponse(
        ticket: value.facts.ticket,
        disposition: disposition,
        reasonCode: 'verification_unknown',
        manualScope: 'manual_target_no_app_identity'));
  }

  @override
  Future<TargetVerificationReceiptView> begin(
      TargetVerificationCommandView command,
      {required Future<void> Function(TargetVerificationCommandView)
          persistBeforeBegin}) async {
    await persistBeforeBegin(command);
    begins++;
    return query(command);
  }

  @override
  Future<TargetVerificationReceiptView> cancel(
      TargetVerificationCommandView command) async {
    cancels++;
    throw StateError('unexpected cancel');
  }

  @override
  Future<TargetVerificationContextView> context(String profileId) async =>
      throw UnimplementedError();
  @override
  TargetVerificationCommandView prepare(
          {required TargetVerificationContextView context,
          required String verificationId,
          required TargetIdentityView target,
          required List<String> candidateTags,
          bool useRulePaths = false,
          int timeoutMs = 15000,
          TargetVerificationHTTPContractView? httpContract,
          String fixedDestinationIp = '',
          TargetVerificationMode? verificationMode}) =>
      throw UnimplementedError();
}

TargetVerificationCommandView verificationCommand() =>
    TargetVerificationCommandView((pb.RequestEnvelope()
          ..mergeFromProto3Json(jsonDecode(File(
                  '../../contracts/netpilot/v1/testdata/verify_runtime_target/begin.request.json')
              .readAsStringSync())))
        .execute
        .verifyRuntimeTarget
        .begin);

TargetOperationCoordinator coordinator(FaultStore store, RecordingClear clear,
        [VerificationClient? verification]) =>
    TargetOperationCoordinator(
        store: store, clearClient: clear, verificationClient: verification);

void main() {
  test('the original clear is durably present before the only send', () async {
    final store = FaultStore();
    final client = RecordingClear(store);
    final state = coordinator(store, client);
    addTearDown(state.dispose);
    expect(state.canCreate, isFalse);
    await state.refresh();
    await state.clear(command,
        profileDisplayName: '  profile\n\u0085${'界' * 80}',
        isCurrentOwner: () => true);
    expect(client.clearCalls, hasLength(1));
    expect(store.creates, 1);
    expect(state.confirmedTerminal, isTrue);
    expect(state.canCreate, isFalse);
    expect(utf8.encode(state.pending!.profileDisplayName).length,
        lessThanOrEqualTo(160));
    expect(state.pending!.profileDisplayName, isNot(contains('\u0085')));
    expect(store.deletes, 0);
  });

  for (final uncertain in [false, true]) {
    test(
        'storage ${uncertain ? 'uncertainty' : 'failure'} blocks first send and reload only queries',
        () async {
      final store = FaultStore();
      final clear = RecordingClear(store)
        ..queryState = common.MutationState.MUTATION_STATE_UNKNOWN;
      final state = coordinator(store, clear);
      addTearDown(state.dispose);
      await state.refresh();
      if (uncertain) {
        store.afterCreateError = const FileSystemException('directory sync');
      } else {
        store.beforeCreateError = const FileSystemException('disk full');
      }
      await expectLater(
          state.clear(command,
              profileDisplayName: 'old profile', isCurrentOwner: () => true),
          throwsA(isA<FileSystemException>()));
      expect(clear.clearCalls, isEmpty);
      expect(state.canCreate, isFalse);
      expect(state.storageError, isNotNull);
      final frozen = store.value.intent;
      store.beforeCreateError = null;
      store.afterCreateError = null;
      await state.refresh();
      expect(clear.clearCalls, isEmpty);
      expect(store.creates, 1);
      expect(store.deletes, 0);
      expect(state.pending?.facts, frozen?.facts);
      expect(clear.queryCalls.length, uncertain ? 1 : 0);
      expect(state.canCreate, !uncertain);
      expect(state.canDismiss, uncertain);
      expect(state.locallyUnsent, uncertain);
    });
  }

  test(
      'an owner change after persistence prevents send and retains the frozen old scope',
      () async {
    final store = FaultStore();
    var currentOwner = true;
    final clear = RecordingClear(store);
    clear.queryState = common.MutationState.MUTATION_STATE_UNKNOWN;
    final state = coordinator(store, clear);
    addTearDown(state.dispose);
    await state.refresh();
    store.afterCreate = () => currentOwner = false;
    await expectLater(
        state.clear(command,
            profileDisplayName: 'old', isCurrentOwner: () => currentOwner),
        throwsStateError);
    expect(clear.clearCalls, isEmpty);
    expect(state.pending!.profileId, command.profileId);
    expect(store.deletes, 0);
    expect(state.locallyUnsent, isTrue);
    await state.refresh();
    expect(state.locallyUnsent, isTrue);
    expect(state.canDismiss, isTrue);
    await state.dismissReviewed(state.snapshot!);
    expect(store.deletes, 1);
    expect(state.canCreate, isTrue);
    expect(clear.clearCalls, isEmpty);
  });

  test(
      'a new process cannot inherit the local proof that a persisted clear was never sent',
      () async {
    final store = FaultStore();
    final clear = RecordingClear(store)
      ..queryState = common.MutationState.MUTATION_STATE_UNKNOWN;
    final old = coordinator(store, clear);
    await old.refresh();
    var current = true;
    store.afterCreate = () => current = false;
    await expectLater(
        old.clear(command,
            profileDisplayName: 'old', isCurrentOwner: () => current),
        throwsStateError);
    expect(old.locallyUnsent, isTrue);
    final frozen = old.pending!.facts;
    old.dispose();
    final restored = coordinator(store, clear);
    addTearDown(restored.dispose);
    await restored.refresh();
    expect(restored.pending!.facts, frozen);
    expect(restored.locallyUnsent, isFalse);
    expect(restored.canDismiss, isFalse);
    expect(clear.clearCalls, isEmpty);
    expect(store.deletes, 0);
  });

  test(
      'a new controller queries the historical reference while another profile is active',
      () async {
    final store = FaultStore();
    final clear = RecordingClear(store)..pendingClear = true;
    final first = coordinator(store, clear);
    await first.refresh();
    await expectLater(
        first.clear(command,
            profileDisplayName: 'old profile', isCurrentOwner: () => true),
        throwsA(isA<NetPilotMutationPendingException>()));
    final original = first.pending!;
    first.dispose();
    clear.profile = targetFixtureProfile('profile-b');
    clear.queryState = common.MutationState.MUTATION_STATE_UNKNOWN;
    final second = coordinator(store, clear);
    addTearDown(second.dispose);
    await second.refresh();
    expect(second.pending!.facts, original.facts);
    expect(clear.queryCalls.single.$1.profileId, 'profile-a');
    expect(
        clear.queryCalls.single.$2.toProto(), original.clearHandle.toProto());
    expect(clear.clearCalls, hasLength(1));
    expect(second.canDismiss, isFalse);
    expect(store.creates, 1);
    expect(store.deletes, 0);
    store.readError = const FileSystemException('cannot read');
    await second.refresh();
    expect(second.pending!.facts, original.facts);
    expect(second.canCreate, isFalse);
    expect(clear.queryCalls, hasLength(1));
  });

  test(
      'explicit terminal acknowledgement uses the exact reviewed revision and cannot erase newer work',
      () async {
    final store = FaultStore();
    final clear = RecordingClear(store);
    final state = coordinator(store, clear);
    addTearDown(state.dispose);
    await state.refresh();
    await state.clear(command,
        profileDisplayName: 'old', isCurrentOwner: () => true);
    final reviewed = state.snapshot!;
    expect(state.canDismiss, isTrue);
    final empty = await store.delete(reviewed);
    final newer = PendingTargetOperationView.verification(
        command: verificationCommand(), createdUnixMs: 1735689600000);
    await store.create(empty.revision, newer);
    await expectLater(state.dismissReviewed(reviewed), throwsStateError);
    expect(store.value.intent!.facts, newer.facts);
    expect(state.storageError, isNotNull);
    expect(state.canDismiss, isFalse);
    await state.refresh();
    expect(state.pending!.facts, newer.facts);
    expect(state.confirmedTerminal, isFalse);
  });

  test(
      'terminal cleanup is explicit and a second dismissal cannot erase a later intent',
      () async {
    final store = FaultStore();
    final clear = RecordingClear(store);
    final state = coordinator(store, clear);
    addTearDown(state.dispose);
    await state.refresh();
    await state.clear(command,
        profileDisplayName: 'old', isCurrentOwner: () => true);
    final reviewed = state.snapshot!;
    expect(store.deletes, 0);
    await state.dismissReviewed(reviewed);
    expect(state.canCreate, isTrue);
    expect(store.deletes, 1);
    await expectLater(state.dismissReviewed(reviewed), throwsStateError);
    expect(store.deletes, 1);
  });

  test(
      'native unknown after restart keeps the ticket and never invokes Begin Cancel or Delete',
      () async {
    final store = FaultStore();
    final clear = RecordingClear(store), verification = VerificationClient();
    final first = coordinator(store, clear, verification);
    await first.refresh();
    final command = verificationCommand();
    await first.persistVerificationBeforeBegin(command,
        profileDisplayName: 'previous profile');
    final old = first.pending!;
    first.dispose();
    final second = coordinator(store, clear, verification);
    addTearDown(second.dispose);
    await second.refresh();
    expect(verification.queries.single.facts, command.facts);
    expect(second.pending!.facts, old.facts);
    expect(second.verificationReceipt!.outcomeUnknown, isTrue);
    expect(second.canDismiss, isFalse);
    await expectLater(
        second.dismissReviewed(second.snapshot!), throwsStateError);
    expect(verification.begins, 0);
    expect(verification.cancels, 0);
    expect(store.creates, 1);
    expect(store.deletes, 0);
  });
  test(
      'explicit unknown acknowledgement after restart only deletes the reviewed metadata',
      () async {
    final store = FaultStore(),
        clear = RecordingClear(FaultStore()),
        verification = VerificationClient();
    final old = coordinator(store, clear, verification);
    await old.refresh();
    await old.persistVerificationBeforeBegin(verificationCommand());
    old.dispose();
    final restored = coordinator(store, clear, verification);
    addTearDown(restored.dispose);
    await restored.refresh();
    expect(restored.canEndUnconfirmed, isTrue);
    expect(store.deletes, 0);
    await restored.endUnconfirmedReviewed(restored.snapshot!);
    expect(restored.canCreate, isTrue);
    expect(verification.begins, 0);
    expect(verification.cancels, 0);
    expect(store.deletes, 1);
  });
  test(
      'unknown acknowledgement CAS conflict retains a newer operation and never invokes it',
      () async {
    final store = FaultStore(),
        clear = RecordingClear(FaultStore()),
        verification = VerificationClient();
    final state = coordinator(store, clear, verification);
    addTearDown(state.dispose);
    await state.refresh();
    await state.persistVerificationBeforeBegin(verificationCommand());
    await state.refresh();
    final reviewed = state.snapshot!;
    final empty = await store.delete(reviewed);
    final next = verificationCommand().facts.deepCopy();
    next.ticket.verificationId = 'verification:new';
    final newer = PendingTargetOperationView.verification(
        command: TargetVerificationCommandView(next),
        createdUnixMs: 1735689600000);
    await store.create(empty.revision, newer);
    await expectLater(state.endUnconfirmedReviewed(reviewed), throwsStateError);
    expect(store.value.intent!.facts, newer.facts);
    expect(state.storageError, isNotNull);
    expect(verification.begins, 0);
    expect(verification.cancels, 0);
  });
  test(
      'not-sent proof is process local and terminal receipt cannot regress after a late reply',
      () async {
    final store = FaultStore(),
        clear = RecordingClear(FaultStore()),
        verification = VerificationClient();
    final old = coordinator(store, clear, verification);
    await old.refresh();
    final command = verificationCommand();
    await old.persistVerificationBeforeBegin(command);
    old.recordVerificationNotSent(command);
    expect(old.canDismiss, isTrue);
    old.dispose();
    final restored = coordinator(store, clear, verification);
    addTearDown(restored.dispose);
    await restored.refresh();
    expect(restored.locallyUnsent, isFalse);
    expect(restored.canDismiss, isFalse);
    final terminal = TargetVerificationReceiptView(
        pb.VerifyRuntimeTargetResponse(
            ticket: command.facts.ticket, disposition: 'cancelled'));
    restored.recordVerificationReceipt(command, terminal);
    restored.recordVerificationReceipt(
        command,
        TargetVerificationReceiptView(pb.VerifyRuntimeTargetResponse(
            ticket: command.facts.ticket, disposition: 'running')));
    expect(restored.verificationReceipt!.facts.disposition, 'cancelled');
    await restored.refresh();
    expect(restored.verificationReceipt!.facts.disposition, 'cancelled');
  });
}
