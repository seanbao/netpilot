import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/target_operation_outcome.dart';
import 'package:netpilot/activity/target_operation_pending_card.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'support/temporary_target_fixtures.dart';
import 'temporary_target_operation_coordinator_test.dart'
    show TemporaryIntentStore, temporaryCoordinator, changeTemporary;

class _FailingDeleteStore extends TemporaryIntentStore {
  bool failDelete = false;
  @override
  Future<TargetOperationIntentSnapshotView> delete(
      TargetOperationIntentSnapshotView expected) {
    if (failDelete) throw StateError('scripted storage failure');
    return super.delete(expected);
  }
}

Future<
        ({
          TemporaryIntentStore store,
          ScriptedTemporaryMutations client,
          TargetOperationCoordinator owner
        })>
    _saved(
        {common.MutationState state =
            common.MutationState.MUTATION_STATE_COMMITTED,
        bool apply = true,
        TemporaryIntentStore? store}) async {
  store ??= TemporaryIntentStore();
  final client = ScriptedTemporaryMutations();
  final original = temporaryCoordinator(store, client);
  await original.refresh();
  await changeTemporary(original, apply: apply);
  original.dispose();
  // A restarted presenter has only the queried receipt, not the earlier commit.
  client.queryState = state;
  final owner = temporaryCoordinator(store, client);
  await owner.refresh();
  return (store: store, client: client, owner: owner);
}

Widget _app(TargetOperationCoordinator owner,
        {AppLanguage language = AppLanguage.en,
        double scale = 1,
        bool compact = false}) =>
    AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context).copyWith(
                    textScaler: TextScaler.linear(scale),
                    disableAnimations: true),
                child: child!),
            home: Scaffold(
                body: ListView(children: [
              TargetOperationPendingCard(coordinator: owner, compact: compact),
            ]))));

Future<void> _tap(WidgetTester tester, Finder finder) async {
  await tester.ensureVisible(finder);
  await tester.pumpAndSettle();
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

Finder _dialog(Finder finder) =>
    find.descendant(of: find.byType(AlertDialog).last, matching: finder);

void main() {
  for (final language in AppLanguage.values) {
    testWidgets(
        'everyday notice discloses the retained record without resolving it ${language.name}',
        (tester) async {
      final h =
          await _saved(state: common.MutationState.MUTATION_STATE_EXPIRED);
      addTearDown(h.owner.dispose);
      final record = h.store.value;
      final queries = h.client.queries.length;
      await tester.pumpWidget(_app(h.owner, language: language, compact: true));
      expect(h.owner.canCreate, isFalse);
      await _tap(
          tester, find.bySemanticsIdentifier('netpilot.pending-operation'));
      expect(find.byKey(const Key('pending-outcome-target')), findsOneWidget);
      expect(find.byKey(const Key('pending-end-unconfirmed')), findsOneWidget);
      expect(find.byKey(const Key('pending-target-dismiss')), findsNothing);
      await _tap(tester,
          _dialog(find.text(language == AppLanguage.en ? 'Back' : '返回')));
      expect(find.byType(AlertDialog), findsNothing);
      expect(find.bySemanticsIdentifier('netpilot.pending-operation'),
          findsOneWidget);
      expect(h.store.value, same(record));
      expect(h.store.deletes, 0);
      expect(h.client.queries, hasLength(queries));
      expect(h.client.sends, hasLength(1));
      expect(h.owner.canCreate, isFalse);
    });
  }

  testWidgets('query is primary and only reads the retained operation',
      (tester) async {
    final h = await _saved(state: common.MutationState.MUTATION_STATE_UNKNOWN);
    addTearDown(h.owner.dispose);
    final saved = h.store.value;
    final queries = h.client.queries.length;
    await tester.pumpWidget(_app(h.owner));
    await _tap(tester, find.text('Review'));
    final dialog = tester.widget<AlertDialog>(find.byType(AlertDialog));
    expect(dialog.actions, hasLength(2));
    expect(dialog.actions!.last, isA<FilledButton>());
    expect(find.byKey(const Key('pending-end-unconfirmed')), findsOneWidget);
    await _tap(tester, find.byKey(const Key('pending-query-result')));
    expect(h.client.queries, hasLength(queries + 1));
    expect(h.client.sends, hasLength(1));
    expect(h.store.value, same(saved));
    expect(h.store.deletes, 0);
    await _tap(tester, _dialog(find.text('Back')));
    expect(h.store.value, same(saved));
    expect(h.client.queries, hasLength(queries + 1));
  });

  for (final rejected in [false, true]) {
    testWidgets(
        'terminal route receipt distinguishes rejection=$rejected from installation',
        (tester) async {
      final h = await _saved(
          state: rejected
              ? common.MutationState.MUTATION_STATE_REJECTED_TERMINAL
              : common.MutationState.MUTATION_STATE_COMMITTED);
      addTearDown(h.owner.dispose);
      expect(h.owner.confirmedTerminal, isTrue);
      await tester.pumpWidget(_app(h.owner));
      expect(find.text('Original subscription'), findsNothing);
      expect(find.textContaining('Original subscription ·'), findsNothing);
      expect(
          find.textContaining(h.owner.pending!.target.value), findsOneWidget);
      await _tap(tester, find.text('Review'));
      expect(
          _dialog(find.text(rejected
              ? 'Routing change rejected'
              : 'Temporary route setting saved')),
          findsOneWidget);
      expect(_dialog(find.text('Temporary route installed')), findsNothing);
      expect(_dialog(find.text('Check result')), findsNothing);
      expect(_dialog(find.byType(FilledButton)), findsOneWidget);
      expect(
          _dialog(find.textContaining('Original subscription')), findsNothing);
      final queries = h.client.queries.length;
      await _tap(tester, find.byKey(const Key('pending-outcome-details')));
      expect(_dialog(find.textContaining('Original subscription')),
          findsOneWidget);
      expect(_dialog(find.textContaining('Reviewed route')), findsOneWidget);
      expect(h.client.queries, hasLength(queries));
      expect(h.client.sends, hasLength(1));
      expect(h.store.deletes, 0);
      await _tap(tester, find.byKey(const Key('pending-target-dismiss')));
      expect(h.owner.canCreate, isTrue);
      expect(h.store.deletes, 1);
      expect(h.client.sends, hasLength(1));
    });
  }

  for (final state in [
    common.MutationState.MUTATION_STATE_EXPIRED,
    common.MutationState.MUTATION_STATE_OUTCOME_EVICTED
  ]) {
    testWidgets('$state requires explicit unconfirmed removal, never Done',
        (tester) async {
      final h = await _saved(state: state);
      addTearDown(h.owner.dispose);
      await tester.pumpWidget(_app(h.owner));
      await _tap(tester, find.text('Review'));
      expect(_dialog(find.text('Outcome no longer available')), findsOneWidget);
      expect(find.byKey(const Key('pending-target-dismiss')), findsNothing);
      await _tap(tester, find.byKey(const Key('pending-end-unconfirmed')));
      expect(h.store.deletes, 0);
      await _tap(tester, find.text('Keep record'));
      expect(h.store.deletes, 0);
      await _tap(tester, find.byKey(const Key('pending-end-unconfirmed')));
      await _tap(
          tester, find.byKey(const Key('pending-confirm-end-unconfirmed')));
      expect(h.store.deletes, 1);
      expect(h.owner.pending, isNull);
      expect(h.client.sends, hasLength(1));
    });
  }

  testWidgets(
      'failed acknowledgement retains record and offers read-only retry',
      (tester) async {
    final store = _FailingDeleteStore();
    final h = await _saved(store: store);
    addTearDown(h.owner.dispose);
    await tester.pumpWidget(_app(h.owner));
    await _tap(tester, find.text('Review'));
    store.failDelete = true;
    await _tap(tester, find.byKey(const Key('pending-target-dismiss')));
    expect(h.owner.pending, isNotNull);
    expect(h.owner.canCreate, isFalse);
    expect(_dialog(find.text('Operation record unavailable')), findsOneWidget);
    expect(find.byKey(const Key('pending-target-dismiss')), findsNothing);
    final queries = h.client.queries.length;
    store.failDelete = false;
    await _tap(tester, find.text('Retry read'));
    expect(h.client.queries, hasLength(queries + 1));
    expect(h.client.sends, hasLength(1));
    expect(h.store.deletes, 0);
    await _tap(tester, find.byKey(const Key('pending-target-dismiss')));
    expect(h.store.deletes, 1);
  });

  testWidgets('a stale displayed result cannot remove a replacement operation',
      (tester) async {
    final h = await _saved();
    addTearDown(h.owner.dispose);
    await tester.pumpWidget(_app(h.owner));
    await _tap(tester, find.text('Review'));
    await h.store.delete(h.store.value);
    final replacement = temporaryCoordinator(h.store, h.client);
    addTearDown(replacement.dispose);
    await replacement.refresh();
    await changeTemporary(replacement, apply: false);
    final saved = h.store.value;
    await _tap(tester, find.byKey(const Key('pending-target-dismiss')));
    expect(h.store.value, same(saved));
    expect(h.store.value.intent!.isTemporaryRevoke, isTrue);
    expect(h.owner.storageError, isNotNull);
    expect(h.owner.canCreate, isFalse);
    expect(h.client.sends, hasLength(2));
  });

  testWidgets(
      'failed removal of an expired result still permits storage recovery',
      (tester) async {
    final store = _FailingDeleteStore();
    final h = await _saved(
        state: common.MutationState.MUTATION_STATE_EXPIRED, store: store);
    addTearDown(h.owner.dispose);
    await tester.pumpWidget(_app(h.owner));
    await _tap(tester, find.text('Review'));
    await _tap(tester, find.byKey(const Key('pending-end-unconfirmed')));
    store.failDelete = true;
    await _tap(
        tester, find.byKey(const Key('pending-confirm-end-unconfirmed')));
    expect(h.owner.storageError, isNotNull);
    expect(h.owner.pending, isNotNull);
    final queries = h.client.queries.length;
    store.failDelete = false;
    await _tap(tester, find.text('Retry read'));
    expect(h.client.queries, hasLength(queries + 1));
    expect(_dialog(find.text('Outcome no longer available')), findsOneWidget);
    expect(find.byKey(const Key('pending-target-dismiss')), findsNothing);
    expect(h.store.deletes, 0);
    expect(h.client.sends, hasLength(1));
  });

  for (final language in AppLanguage.values) {
    for (final scale in [1.0, 1.3, 2.0]) {
      testWidgets(
          'saved revoke result remains actionable ${language.name} at $scale',
          (tester) async {
        final h = await _saved(apply: false);
        addTearDown(h.owner.dispose);
        expect(TargetOperationOutcome.from(h.owner),
            TargetOperationOutcome.restoreSaved);
        tester.view.physicalSize = const Size(360, 800);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        await tester
            .pumpWidget(_app(h.owner, language: language, scale: scale));
        await _tap(
            tester, find.text(language == AppLanguage.en ? 'Review' : '查看'));
        expect(
            _dialog(find.text(language == AppLanguage.en
                ? 'Automatic routing setting saved'
                : '恢复自动的设置已保存')),
            findsOneWidget);
        expect(find.byKey(const Key('pending-outcome-target')), findsOneWidget);
        expect(_dialog(find.textContaining('Original subscription')),
            findsNothing);
        expect(tester.takeException(), isNull);
        await _tap(tester, find.byKey(const Key('pending-target-dismiss')));
        expect(h.owner.pending, isNull);
        expect(h.client.sends, hasLength(1));
        expect(tester.takeException(), isNull);
      });
    }
  }
}
