import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/target_operation_outcome.dart';
import 'package:netpilot/activity/target_operation_pending_card.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/control_v1_persistent_repair_mutations.dart';
import 'package:netpilot/bridge/control_v1_target_evidence.dart';
import 'package:netpilot/bridge/control_v1_temporary_target_mutations.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/profile_repair_input_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';

import 'profile_repair_input_test.dart' show inputRequest, inputResponse;
import 'scoped_persistent_repair_current_fixture_test.dart'
    show currentPersistentPair;
import 'scoped_temporary_target_core_fixture_test.dart'
    show scopedTemporaryCorePair;
import 'target_operation_coordinator_test.dart' show command;
import 'temporary_target_operation_coordinator_test.dart'
    show TemporaryIntentStore;

enum _Operation { temporaryRoute, persistentRepair, repairInputDelete, clear }

/// Exercises the real preparation, mandatory persistence callback and query
/// decoders. Captured commands supply inert test input only: no native grant,
/// actor, traffic or successful mutation is fabricated by this transport.
class _Recovery {
  _Recovery(this.operation);
  final _Operation operation;
  final store = TemporaryIntentStore();
  final queries = <common.MutationRef>[];
  int mutationSends = 0;

  NetPilotMutationHandle _handle(common.Operation operation, String hash) =>
      NetPilotMutationHandle(common.MutationRef(
          operation: operation,
          logicalId: 'm1:1800000000000:1802592000000:${'b' * 32}',
          createdUnixMs: Int64(1800000000000),
          expiresUnixMs: Int64(1802592000000),
          payloadFingerprint: hash));

  late final temporary =
      ControlV1TemporaryTargetMutationClient(_execute, prepareHandle: _handle);
  late final persistent =
      ControlV1PersistentRepairMutationClient(_execute, prepareHandle: _handle);
  late final inputs =
      ControlV1ProfileRepairInputClient(_execute, prepareHandle: _handle);
  late final clear = ControlV1TargetEvidenceClient(_execute,
      prepareClearHandle: (hash) => _handle(
          common.Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE, hash));

  TargetOperationCoordinator owner() => TargetOperationCoordinator(
      store: store,
      clearClient: clear,
      verificationClient: null,
      temporaryClient: temporary,
      persistentClient: persistent,
      repairInputs: inputs);

  Future<pb.ExecuteResponse> _execute(common.Operation operation,
      pb.ExecuteRequest request, pb.ExecuteResponse_Result result,
      {bool mutation = false,
      Duration? timeout,
      NetPilotMutationHandle? resumeHandle,
      ProfileContentLeaseView? profileContentLease,
      void Function(pb.ExecuteResponse)? validateMutationResult}) async {
    if (mutation) {
      mutationSends++;
      throw StateError('recovery must not send the original mutation');
    }
    expect(operation, common.Operation.OPERATION_QUERY_MUTATION);
    expect(result, pb.ExecuteResponse_Result.queryMutation);
    expect(request.hasQueryMutation(), true);
    expect(resumeHandle, isNull);
    final ref = request.queryMutation.ref.deepCopy()..freeze();
    queries.add(ref);
    // A legitimate absent journal entry has no StateVersion, terminal time,
    // committed result or error. Production decoders must accept this shape.
    return pb.ExecuteResponse(
        queryMutation: pb.QueryMutationResponse(
            receipt: common.MutationReceipt(
                ref: ref,
                state: common.MutationState.MUTATION_STATE_NOT_FOUND)));
  }

  Future<void> _submit(TargetOperationCoordinator owner) async {
    switch (operation) {
      case _Operation.temporaryRoute:
        final q = scopedTemporaryCorePair('installed-apply').$1;
        final review = scopedTemporaryCorePair('installed-selected-preview')
            .$2
            .execute
            .previewRuntimeTemporaryTargetRoute;
        await owner.changeTemporaryRoute(q.execute,
            reviewedScopedContext: review.scoped,
            reviewedDurationSeconds: review.durationSeconds,
            profileDisplayName: 'Original profile',
            canSendReviewed: () => true);
      case _Operation.persistentRepair:
        final q = currentPersistentPair('apply').$1;
        final review = currentPersistentPair('preview')
            .$2
            .execute
            .previewRuntimePersistentRepair;
        await owner.changePersistentRepair(q.execute,
            scoped: review.scoped,
            priorityChanges: review.potentialPriorityChanges,
            profileDisplayName: 'Original profile',
            canSendReviewed: () => true);
      case _Operation.repairInputDelete:
        await owner.deleteRepairInput(
            inputRequest('delete').execute.deleteProfileRepairInput,
            input: inputResponse('page-first')
                .execute
                .readProfileRepairInputs
                .inputs
                .first,
            profileDisplayName: 'Original profile',
            canSendReviewed: () => true);
      case _Operation.clear:
        await owner.clear(command,
            profileDisplayName: 'Original profile', isCurrentOwner: () => true);
    }
  }

  Future<TargetOperationCoordinator> restartBeforeSend() async {
    final before = owner();
    await before.refresh();
    // The atomic Host save happened, but its response was lost before the
    // mandatory callback returned. OP Execute is therefore never invoked.
    store.afterCreate = () async =>
        throw const FileSystemException('reply lost after Host intent save');
    await expectLater(_submit(before), throwsA(isA<FileSystemException>()));
    expect(store.value.intent, isNotNull);
    expect(mutationSends, 0);
    // Recover the saved rename in this process first. Only this presenter can
    // retain the failed pre-send callback's proof; a new presenter cannot.
    await before.refresh();
    expect(before.locallyUnsent, true);
    final bytes = store.value.intent!.facts.writeToBuffer();
    before.dispose();
    store.afterCreate = null;
    final restored = owner();
    await restored.refresh();
    expect(restored.pending!.facts.writeToBuffer(), bytes);
    expect(restored.locallyUnsent, false);
    expect(restored.queryError, isNull);
    expect(restored.storageError, isNull);
    return restored;
  }
}

PendingTargetOperationView _replacement(PendingTargetOperationView original) {
  final value = original.facts.deepCopy()..intentId = 'toi1_${'f' * 32}';
  final ref = switch (value.whichCommand()) {
    pb.TargetOperationIntent_Command.temporaryRouteApply =>
      value.temporaryRouteApply.mutationRef,
    pb.TargetOperationIntent_Command.persistentRepairApply =>
      value.persistentRepairApply.mutationRef,
    pb.TargetOperationIntent_Command.profileRepairInputDelete =>
      value.profileRepairInputDelete.mutationRef,
    pb.TargetOperationIntent_Command.clear_10 => value.clear_10.mutationRef,
    _ => throw StateError('unexpected recovery fixture'),
  };
  ref.logicalId = ref.logicalId
      .replaceRange(ref.logicalId.length - 32, ref.logicalId.length, 'e' * 32);
  return PendingTargetOperationView(value);
}

Widget _app(TargetOperationCoordinator owner, AppLanguage language) =>
    AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: Scaffold(
                body: ListView(children: [
              TargetOperationPendingCard(coordinator: owner),
            ]))));

Future<void> _tap(WidgetTester tester, Finder finder) async {
  await tester.ensureVisible(finder);
  await tester.pumpAndSettle();
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

void main() {
  for (final operation in _Operation.values) {
    test(
        '${operation.name} NOT_FOUND after restart remains explicit and query-only',
        () async {
      final h = _Recovery(operation);
      final owner = await h.restartBeforeSend();
      addTearDown(owner.dispose);
      final reviewed = owner.snapshot!;
      expect(owner.confirmedTerminal, false);
      expect(owner.canDismiss, false);
      expect(owner.canCreate, false);
      expect(owner.canEndUnconfirmed, true);
      expect(TargetOperationOutcome.from(owner),
          TargetOperationOutcome.unconfirmed);
      await owner.refresh();
      expect(h.store.value, same(reviewed));
      expect(h.store.creates, 1);
      expect(h.store.deletes, 0);
      expect(h.queries, hasLength(3));
      expect(h.queries.first, h.queries.last);
      expect(h.mutationSends, 0);
      await owner.endUnconfirmedReviewed(reviewed);
      expect(owner.canCreate, true);
      expect(h.store.value.intent, isNull);
      expect(h.store.deletes, 1);
      expect(h.mutationSends, 0);
      expect(h.queries, hasLength(3));
    });

    test(
        '${operation.name} explicit removal CAS failure preserves the newer slot',
        () async {
      final h = _Recovery(operation);
      final owner = await h.restartBeforeSend();
      addTearDown(owner.dispose);
      final reviewed = owner.snapshot!;
      final empty = await h.store.delete(reviewed);
      final newer =
          await h.store.create(empty.revision, _replacement(reviewed.intent!));
      final deletes = h.store.deletes;
      final creates = h.store.creates;
      await expectLater(
          owner.endUnconfirmedReviewed(reviewed), throwsStateError);
      expect(h.store.value, same(newer));
      expect(h.store.value.intent!.contentSha256,
          isNot(reviewed.intent!.contentSha256));
      expect(owner.storageError, isNotNull);
      expect(owner.canCreate, false);
      expect(h.store.deletes, deletes + 1);
      expect(h.store.creates, creates);
      expect(h.mutationSends, 0);
      await owner.refresh();
      expect(owner.pending!.facts, newer.intent!.facts);
      expect(owner.canEndUnconfirmed, true);
      expect(h.store.value, same(newer));
      expect(h.store.deletes, deletes + 1);
      expect(h.mutationSends, 0);
    });

    for (final language in AppLanguage.values) {
      testWidgets(
          '${operation.name} NOT_FOUND card requires explicit removal ${language.name}',
          (tester) async {
        final h = _Recovery(operation);
        final owner = await h.restartBeforeSend();
        addTearDown(owner.dispose);
        final original = h.store.value;
        await tester.pumpWidget(_app(owner, language));
        await _tap(
            tester, find.text(language == AppLanguage.en ? 'Review' : '查看'));
        expect(find.byType(AlertDialog), findsOneWidget);
        expect(find.byKey(const Key('pending-target-dismiss')), findsNothing);
        expect(
            find.byKey(const Key('pending-end-unconfirmed')), findsOneWidget);
        await _tap(tester, find.byKey(const Key('pending-end-unconfirmed')));
        expect(find.byKey(const Key('pending-confirm-end-unconfirmed')),
            findsOneWidget);
        await _tap(tester,
            find.text(language == AppLanguage.en ? 'Keep record' : '保留记录'));
        expect(h.store.value, same(original));
        expect(h.store.deletes, 0);
        expect(owner.canCreate, false);
        await _tap(tester, find.byKey(const Key('pending-query-result')));
        expect(h.store.value, same(original));
        expect(h.store.deletes, 0);
        expect(h.mutationSends, 0);
        await _tap(tester, find.byKey(const Key('pending-end-unconfirmed')));
        await _tap(
            tester, find.byKey(const Key('pending-confirm-end-unconfirmed')));
        expect(h.store.value.intent, isNull);
        expect(h.store.deletes, 1);
        expect(h.store.creates, 1);
        expect(h.mutationSends, 0);
        expect(owner.canCreate, true);
        expect(find.byType(AlertDialog), findsNothing);
      });
    }
  }
}
