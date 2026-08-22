import 'dart:async';
import 'dart:io';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'support/target_evidence_fixtures.dart';
import 'support/temporary_target_fixtures.dart';

class TemporaryIntentStore extends TargetIntentFixtureStore {
  Future<void> Function()? beforeCreate, afterCreate;
  int creates = 0, deletes = 0;
  @override
  Future<TargetOperationIntentSnapshotView> create(
      String revision, PendingTargetOperationView intent) async {
    creates++;
    await beforeCreate?.call();
    final result = await super.create(revision, intent);
    await afterCreate?.call();
    return result;
  }

  @override
  Future<TargetOperationIntentSnapshotView> delete(
      TargetOperationIntentSnapshotView expected) async {
    deletes++;
    return super.delete(expected);
  }
}

TargetOperationCoordinator temporaryCoordinator(
        TemporaryIntentStore store, ScriptedTemporaryMutations client) =>
    TargetOperationCoordinator(
        store: store,
        clearClient: null,
        verificationClient: null,
        temporaryClient: client);

Future<pb.RuntimeTemporaryTargetRouteMutationResponse> changeTemporary(
    TargetOperationCoordinator coordinator,
    {bool apply = true,
    bool Function()? canSend}) {
  final pair = temporaryWirePairs.firstWhere((p) => apply
      ? p.request.execute.hasApplyRuntimeTemporaryTargetRoute()
      : p.request.execute.hasRevokeRuntimeTemporaryTargetRoute());
  final preview =
      temporaryPreviewPair.response.execute.previewRuntimeTemporaryTargetRoute;
  return coordinator.changeTemporaryRoute(pair.request.execute,
      reviewedScope: preview.matchScope,
      reviewedPath: preview.selectedPath.path,
      reviewedDurationSeconds: apply ? preview.durationSeconds : 0,
      profileDisplayName: 'Original subscription',
      canSendReviewed: canSend ?? () => true);
}

void main() {
  for (final apply in [true, false]) {
    test(
        '${apply ? 'apply' : 'revoke'} saves exact frozen identity before send; restart only queries',
        () async {
      final store = TemporaryIntentStore();
      final client = ScriptedTemporaryMutations();
      final state = temporaryCoordinator(store, client);
      addTearDown(state.dispose);
      await state.refresh();
      client.afterSend = () async {
        expect(store.value.intent!.temporaryCommand.command,
            client.sends.single.command);
        expect(store.value.intent!.temporaryCommand.handle.toProto(),
            client.sends.single.handle.toProto());
        expect(store.value.intent!.facts.isFrozen, isTrue);
        expect(state.busy, isTrue);
        expect(state.canCreate, isFalse);
      };
      await changeTemporary(state, apply: apply);
      expect(state.pending!.isTemporaryApply, apply);
      expect(state.pending!.isTemporaryRevoke, !apply);
      expect(state.pending!.profileDisplayName, 'Original subscription');
      expect(
          state.pending!.reviewedDurationSeconds,
          apply
              ? temporaryPreviewPair.response.execute
                  .previewRuntimeTemporaryTargetRoute.durationSeconds
              : 0);
      expect(state.confirmedTerminal, isTrue);
      expect(store.creates, 1);
      expect(store.deletes, 0);
      final restored = temporaryCoordinator(store, client);
      addTearDown(restored.dispose);
      await restored.refresh();
      expect(client.sends, hasLength(1));
      expect(client.queries.single.command, client.sends.single.command);
      expect(client.queries.single.handle.toProto(),
          client.sends.single.handle.toProto());
      expect(restored.temporaryStatus!.receipt.state,
          common.MutationState.MUTATION_STATE_COMMITTED);
      expect(restored.canDismiss, isTrue);
      await restored.dismissReviewed(restored.snapshot!);
      expect(store.deletes, 1);
      expect(client.sends, hasLength(1)); // dismissing recovery is not revoke
    });
  }

  for (final afterSave in [false, true]) {
    test(
        'storage failure ${afterSave ? 'after' : 'before'} durable save forbids send',
        () async {
      final store = TemporaryIntentStore();
      final client = ScriptedTemporaryMutations()
        ..queryState = common.MutationState.MUTATION_STATE_UNKNOWN;
      final state = temporaryCoordinator(store, client);
      addTearDown(state.dispose);
      await state.refresh();
      Future<void> fail() async =>
          throw const FileSystemException('scripted durable write failure');
      if (afterSave) {
        store.afterCreate = fail;
      } else {
        store.beforeCreate = fail;
      }
      await expectLater(
          changeTemporary(state), throwsA(isA<FileSystemException>()));
      expect(client.sends, isEmpty);
      expect(state.storageError, isNotNull);
      expect(state.canCreate, isFalse);
      store.beforeCreate = null;
      store.afterCreate = null;
      await state.refresh();
      expect(client.sends, isEmpty);
      expect(client.queries.length, afterSave ? 1 : 0);
      expect(state.locallyUnsent, afterSave);
      final restored = temporaryCoordinator(store, client);
      addTearDown(restored.dispose);
      await restored.refresh();
      expect(restored.locallyUnsent,
          isFalse); // process-local absence proof is never persisted
      expect(store.deletes, 0);
    });
  }

  test(
      'review change during save blocks send; a second tap never makes a second intent',
      () async {
    final store = TemporaryIntentStore();
    final client = ScriptedTemporaryMutations();
    final state = temporaryCoordinator(store, client);
    addTearDown(state.dispose);
    await state.refresh();
    final saved = Completer<void>();
    store.afterCreate = () => saved.future;
    bool current = true;
    final action = changeTemporary(state, canSend: () => current);
    final failure = expectLater(action, throwsStateError);
    await expectLater(changeTemporary(state), throwsStateError);
    current = false;
    saved.complete();
    await failure;
    expect(store.creates, 1);
    expect(client.sends, isEmpty);
    expect(state.locallyUnsent, isTrue);
    expect(state.canDismiss, isTrue);
  });

  test('lost reply survives leaving and repeated reads without a second send',
      () async {
    final store = TemporaryIntentStore();
    final client = ScriptedTemporaryMutations()..dropReply = true;
    final state = temporaryCoordinator(store, client);
    await state.refresh();
    await expectLater(changeTemporary(state),
        throwsA(isA<NetPilotMutationPendingException>()));
    final identity = state.pending!.contentSha256;
    state.dispose();
    final restored = temporaryCoordinator(store, client);
    addTearDown(restored.dispose);
    await restored.refresh();
    expect(restored.pending!.contentSha256, identity);
    expect(restored.confirmedTerminal, isTrue);
    client.queryState = common.MutationState.MUTATION_STATE_UNKNOWN;
    await restored.refresh();
    expect(restored.confirmedTerminal, isTrue);
    expect(client.sends, hasLength(1));
    expect(client.queries, hasLength(2));
    expect(store.deletes, 0);
  });

  test('tampered persisted command or reviewed scope cannot be restored',
      () async {
    final store = TemporaryIntentStore();
    final state = temporaryCoordinator(store, ScriptedTemporaryMutations());
    addTearDown(state.dispose);
    await state.refresh();
    await changeTemporary(state);
    final tampered = store.value.intent!.facts.deepCopy();
    tampered.temporaryRouteApply.command.previewId = 'ttrp1:${'f' * 32}';
    expect(() => PendingTargetOperationView(tampered),
        throwsA(isA<NetPilotControlV1Exception>()));
    final noScope = store.value.intent!.facts.deepCopy();
    noScope.temporaryRouteApply.clearReviewedScope();
    expect(() => PendingTargetOperationView(noScope), throwsFormatException);
  });
}
