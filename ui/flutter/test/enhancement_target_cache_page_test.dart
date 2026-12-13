import 'dart:async';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:fixnum/fixnum.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/activity/enhancement_target_cache_page.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/target_operation_outcome.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'support/enhancement_cache_fixtures.dart';

TargetOperationCoordinator owner(
        CacheIntentStore store, CacheFixtureClient client) =>
    TargetOperationCoordinator(
        store: store,
        clearClient: null,
        verificationClient: null,
        enhancementCacheClient: client);
Future<void> showPage(WidgetTester tester, CacheFixtureClient client,
    TargetOperationCoordinator operations,
    {bool Function()? current,
    int Function()? clock,
    bool settle = true,
    bool exact = false}) async {
  tester.view.physicalSize = const Size(1000, 1800);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          locale: const Locale('en'),
          home: EnhancementTargetCachePageWidget(
              client: client,
              operations: operations,
              profileId: 'profile-a',
              profileName: 'My original config',
              target: exact ? cacheTarget : null,
              isCurrent: current ?? () => true,
              nowMs: clock ?? () => cacheNow))));
  if (settle) {
    await tester.pumpAndSettle();
  } else {
    await tester.pump();
  }
}

void main() {
  testWidgets(
      'fresh first-page CAS is reviewed before clear, never old captured CAS',
      (tester) async {
    var now = cacheNow;
    final store = CacheIntentStore(), client = CacheFixtureClient();
    client.nowMs = () => now;
    client.onRead = (count) async {
      if (count == 1) return cacheRead();
      return cacheRead(
          entries: [], snapshotUnixMs: now, snapshotId: 'recps1_${'c' * 32}')
        ..cacheRevision = cacheHash('f')
        ..sourceStateVersion.generation = Int64(10);
    };
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await showPage(tester, client, coordinator, exact: true, clock: () => now);
    now += 1000;
    await tester.ensureVisible(find.byKey(const Key('cache-clear-exact')));
    await tester.tap(find.byKey(const Key('cache-clear-exact')));
    await tester.pumpAndSettle();
    expect(client.reads, 2);
    expect(client.prepares, 0);
    await tester.tap(find.byKey(const Key('cache-confirm')));
    await tester.pumpAndSettle();
    expect(
        client.prepared.single.command.clearRuntimeEnhancementTargetCache
            .expectedCacheRevision,
        cacheHash('f'));
    expect(client.prepared.single.target, cacheTarget);
    expect(client.sends, 1);
    await tester.pumpWidget(const SizedBox());
    coordinator.dispose();
  });
  testWidgets(
      'fresh read failure cannot prepare a mutation from retained snapshot',
      (tester) async {
    final store = CacheIntentStore(), client = CacheFixtureClient();
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await showPage(tester, client, coordinator, exact: true);
    client.readError = StateError('current first page unavailable');
    await tester.ensureVisible(find.byKey(const Key('cache-clear-exact')));
    await tester.tap(find.byKey(const Key('cache-clear-exact')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('cache-confirm')), findsNothing);
    expect(find.textContaining('files.example.test'), findsWidgets);
    expect(client.prepares, 0);
    expect(client.sends, 0);
    expect(store.creates, 0);
    await tester.pumpWidget(const SizedBox());
    coordinator.dispose();
  });
  testWidgets(
      'late old client read cannot replace new owner rows or block its read',
      (tester) async {
    final store = CacheIntentStore();
    final oldClient = CacheFixtureClient();
    final pending = Completer<pb.ReadRuntimeEnhancementTargetCacheResponse>();
    oldClient.onRead = (_) => pending.future;
    final coordinator = owner(store, oldClient);
    await coordinator.refresh();
    await showPage(tester, oldClient, coordinator, settle: false);
    final nextClient = CacheFixtureClient()
      ..response = cacheRead(
          entries: [cacheEntry('c', cacheOtherTarget)],
          snapshotId: 'recps1_${'c' * 32}');
    await showPage(tester, nextClient, coordinator);
    expect(nextClient.reads, 1);
    expect(find.textContaining('other.example.test:8443'), findsWidgets);
    pending.complete(cacheRead());
    await tester.pumpAndSettle();
    expect(find.textContaining('files.example.test'), findsNothing);
    expect(find.textContaining('other.example.test:8443'), findsWidgets);
    expect(nextClient.prepares, 0);
    expect(oldClient.prepares, 0);
    await tester.pumpWidget(const SizedBox());
    coordinator.dispose();
  });
  testWidgets(
      'owner loss during fresh mutation read cannot open review or send',
      (tester) async {
    final store = CacheIntentStore(), client = CacheFixtureClient();
    var current = true;
    final pending = Completer<pb.ReadRuntimeEnhancementTargetCacheResponse>();
    client.onRead = (count) async => count == 1 ? cacheRead() : pending.future;
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await showPage(tester, client, coordinator,
        exact: true, current: () => current);
    await tester.ensureVisible(find.byKey(const Key('cache-clear-exact')));
    await tester.tap(find.byKey(const Key('cache-clear-exact')));
    await tester.pump();
    current = false;
    pending.complete(cacheRead());
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('cache-confirm')), findsNothing);
    expect(client.prepares, 0);
    expect(client.sends, 0);
    expect(store.creates, 0);
    await tester.pumpWidget(const SizedBox());
    coordinator.dispose();
  });
  testWidgets('leaving while fresh read is pending opens no dialog or mutation',
      (tester) async {
    final store = CacheIntentStore(), client = CacheFixtureClient();
    final pending = Completer<pb.ReadRuntimeEnhancementTargetCacheResponse>();
    client.onRead = (count) async => count == 1 ? cacheRead() : pending.future;
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await showPage(tester, client, coordinator, exact: true);
    await tester.ensureVisible(find.byKey(const Key('cache-clear-exact')));
    await tester.tap(find.byKey(const Key('cache-clear-exact')));
    await tester.pump();
    await tester.pumpWidget(const SizedBox());
    pending.complete(cacheRead());
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(client.prepares, 0);
    expect(client.sends, 0);
    expect(store.creates, 0);
    coordinator.dispose();
  });
  testWidgets('captured review expiring cannot create a fresh command',
      (tester) async {
    var now = cacheNow;
    final store = CacheIntentStore(), client = CacheFixtureClient();
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await showPage(tester, client, coordinator, exact: true, clock: () => now);
    await tester.ensureVisible(find.byKey(const Key('cache-clear-exact')));
    await tester.tap(find.byKey(const Key('cache-clear-exact')));
    await tester.pumpAndSettle();
    now += 120001;
    await tester.tap(find.byKey(const Key('cache-confirm')));
    await tester.pumpAndSettle();
    expect(client.reads, 2);
    expect(client.prepares, 0);
    expect(client.sends, 0);
    expect(store.creates, 0);
    await tester.pumpWidget(const SizedBox());
    coordinator.dispose();
  });
  testWidgets(
      'global restore pending dialog stays scope-correct across page return',
      (tester) async {
    final store = CacheIntentStore(),
        client = CacheFixtureClient()..response = cacheRead(saved: true);
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await coordinator.changeEnhancementCache(cacheRestore(),
        profileDisplayName: 'Original config', canSendReviewed: () => true);
    await showPage(tester, client, coordinator);
    await tester.tap(find.descendant(
        of: find.byKey(const Key('pending-target-operation')),
        matching: find.byType(TextButton)));
    await tester.pumpAndSettle();
    expect(
        find.descendant(
            of: find.byType(AlertDialog),
            matching:
                find.text('Learning history in the original saved snapshot')),
        findsOneWidget);
    expect(find.textContaining('permissions are not renewed'), findsOneWidget);
    expect(
        find.descendant(
            of: find.byType(AlertDialog),
            matching: find.textContaining('files.example.test')),
        findsNothing);
    await tester.tap(find.byKey(const Key('pending-target-dismiss')));
    await tester.pumpAndSettle();
    expect(coordinator.pending, isNull);
    expect(store.deletes, 1);
    expect(client.sends, 1);
    await tester.pumpWidget(const SizedBox());
    coordinator.dispose();
  });
  test('exact frozen command and Ref are persisted before first send',
      () async {
    final store = CacheIntentStore(), client = CacheFixtureClient();
    final coordinator = owner(store, client);
    await coordinator.refresh();
    client.beforeSend = (command) {
      expect(store.snapshot.intent!.enhancementCacheCommand.command,
          command.command);
      expect(store.snapshot.intent!.enhancementCacheCommand.handle.toProto(),
          command.handle.toProto());
    };
    await coordinator.changeEnhancementCache(cacheClear(),
        profileDisplayName: 'Original config', canSendReviewed: () => true);
    expect(store.creates, 1);
    expect(client.sends, 1);
    expect(coordinator.confirmedTerminal, true);
    expect(TargetOperationOutcome.from(coordinator),
        TargetOperationOutcome.enhancementCacheCleared);
    expect(coordinator.pending!.target, cacheTarget);
    coordinator.dispose();
  });
  test(
      'process reconstruction queries only original Ref; not_found never resends or deletes',
      () async {
    final store = CacheIntentStore(),
        client = CacheFixtureClient()
          ..sendError = TimeoutException('unknown outcome');
    final first = owner(store, client);
    await first.refresh();
    await expectLater(
        first.changeEnhancementCache(cacheClear(),
            profileDisplayName: 'Old profile', canSendReviewed: () => true),
        throwsA(isA<TimeoutException>()));
    final original = store.snapshot.intent!.enhancementCacheCommand;
    first.dispose();
    store.snapshot = TargetOperationIntentSnapshotView(
        pb.TargetOperationIntentSnapshot.fromBuffer(
            store.snapshot.facts.writeToBuffer()));
    client.queryState = common.MutationState.MUTATION_STATE_NOT_FOUND;
    final restored = owner(store, client);
    await restored.refresh();
    expect(restored.pending!.enhancementCacheCommand.handle.toProto(),
        original.handle.toProto());
    expect(client.sends, 1);
    expect(client.queries, 1);
    expect(store.deletes, 0);
    expect(restored.confirmedTerminal, false);
    expect(restored.canCreate, false);
    expect(restored.canEndUnconfirmed, true);
    await restored.endUnconfirmedReviewed(restored.snapshot!);
    expect(store.deletes, 1);
    expect(client.sends, 1);
    restored.dispose();
  });
  test(
      'lost persistence acknowledgement and changed owner both block first send',
      () async {
    for (final loseSave in [true, false]) {
      final store = CacheIntentStore()..failAfterCreate = loseSave;
      final client = CacheFixtureClient();
      var current = true;
      if (!loseSave) {
        store.afterCreate = () {
          current = false;
        };
      }
      final coordinator = owner(store, client);
      await coordinator.refresh();
      await expectLater(
          coordinator.changeEnhancementCache(cacheClear(),
              profileDisplayName: 'A', canSendReviewed: () => current),
          throwsA(anything));
      expect(client.sends, 0);
      expect(store.snapshot.intent, isNotNull);
      expect(coordinator.canCreate, false);
      coordinator.dispose();
    }
  });
  test(
      'saved restore scope has no fabricated single target and outcome is only historical',
      () async {
    final store = CacheIntentStore(), client = CacheFixtureClient();
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await coordinator.changeEnhancementCache(cacheRestore(),
        profileDisplayName: 'A', canSendReviewed: () => true);
    expect(coordinator.pending!.endpoint, isNull);
    expect(() => coordinator.pending!.target, throwsStateError);
    expect(TargetOperationOutcome.from(coordinator),
        TargetOperationOutcome.enhancementCacheRestored);
    coordinator.dispose();
  });
  test(
      'new action cannot overwrite pending clear or swap its observed cache CAS',
      () async {
    final store = CacheIntentStore(),
        client = CacheFixtureClient()..sendError = TimeoutException('unknown');
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await expectLater(
        coordinator.changeEnhancementCache(cacheClear(),
            profileDisplayName: 'A', canSendReviewed: () => true),
        throwsA(anything));
    final frozen = store.snapshot.facts.writeToBuffer();
    await expectLater(
        coordinator.changeEnhancementCache(cacheRestore(),
            profileDisplayName: 'B', canSendReviewed: () => true),
        throwsStateError);
    expect(store.snapshot.facts.writeToBuffer(), frozen);
    expect(client.prepares, 1);
    expect(client.sends, 1);
    coordinator.dispose();
  });
  testWidgets(
      'normal history shows timestamp, exact endpoint and no success claim',
      (tester) async {
    final store = CacheIntentStore(), client = CacheFixtureClient();
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await showPage(tester, client, coordinator, exact: true);
    expect(find.textContaining('files.example.test'), findsWidgets);
    expect(find.textContaining('Snapshot captured'), findsNothing);
    await tester.tap(find.byKey(const Key('cache-history-mode')));
    await tester.pumpAndSettle();
    expect(find.textContaining('Snapshot captured'), findsOneWidget);
    expect(find.textContaining('Page last received'), findsOneWidget);
    expect(find.textContaining('not proof'), findsOneWidget);
    expect(client.sends, 0);
    expect(client.prepares, 0);
    expect(client.queries, 0);
    await tester.pumpWidget(const SizedBox());
    coordinator.dispose();
  });
  testWidgets(
      'clear review cancellation sends nothing; confirmation affects exact target only',
      (tester) async {
    final store = CacheIntentStore(), client = CacheFixtureClient();
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await showPage(tester, client, coordinator, exact: true);
    await tester.ensureVisible(find.byKey(const Key('cache-clear-exact')));
    await tester.tap(find.byKey(const Key('cache-clear-exact')));
    await tester.pumpAndSettle();
    expect(find.textContaining('Original YAML'), findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(client.prepares, 0);
    await tester.tap(find.byKey(const Key('cache-clear-exact')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('cache-confirm')));
    await tester.pumpAndSettle();
    expect(client.sends, 1);
    expect(client.prepared.single.target, cacheTarget);
    expect(
        client.prepared.single.command.clearRuntimeEnhancementTargetCache
            .hasAll(),
        false);
    expect(store.snapshot.intent, isNotNull);
    await tester.pumpWidget(const SizedBox());
    coordinator.dispose();
  });
  testWidgets(
      'restore explicitly reviews full original saved scope, not page target',
      (tester) async {
    final store = CacheIntentStore(),
        client = CacheFixtureClient()..response = cacheRead(saved: true);
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await showPage(tester, client, coordinator, exact: true);
    await tester.ensureVisible(find.byKey(const Key('cache-restore')));
    await tester.tap(find.byKey(const Key('cache-restore')));
    await tester.pumpAndSettle();
    expect(find.textContaining('other.example.test:8443'), findsOneWidget);
    expect(find.textContaining('not only the target'), findsOneWidget);
    expect(find.textContaining('permissions are not renewed'), findsOneWidget);
    await tester.tap(find.byKey(const Key('cache-confirm')));
    await tester.pumpAndSettle();
    expect(
        client.prepared.single.command.restoreRuntimeEnhancementTargetCache
            .snapshotId,
        cacheHash('e'));
    expect(client.sends, 1);
    await tester.pumpWidget(const SizedBox());
    coordinator.dispose();
  });
  testWidgets(
      'owner change during review invalidates submit before preparing Ref',
      (tester) async {
    final store = CacheIntentStore(), client = CacheFixtureClient();
    var current = true;
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await showPage(tester, client, coordinator,
        exact: true, current: () => current);
    await tester.ensureVisible(find.byKey(const Key('cache-clear-exact')));
    await tester.tap(find.byKey(const Key('cache-clear-exact')));
    await tester.pumpAndSettle();
    current = false;
    await tester.tap(find.byKey(const Key('cache-confirm')));
    await tester.pumpAndSettle();
    expect(client.prepares, 0);
    expect(client.sends, 0);
    expect(store.creates, 0);
    await tester.pumpWidget(const SizedBox());
    coordinator.dispose();
  });
  testWidgets(
      'restore deadline elapsing during review cannot renew original history',
      (tester) async {
    final store = CacheIntentStore(),
        client = CacheFixtureClient()..response = cacheRead(saved: true);
    var now = cacheNow;
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await showPage(tester, client, coordinator, clock: () => now);
    await tester.ensureVisible(find.byKey(const Key('cache-restore')));
    await tester.tap(find.byKey(const Key('cache-restore')));
    await tester.pumpAndSettle();
    now += 60001;
    await tester.tap(find.byKey(const Key('cache-confirm')));
    await tester.pumpAndSettle();
    expect(client.prepares, 0);
    expect(client.sends, 0);
    expect(store.creates, 0);
    await tester.pumpWidget(const SizedBox());
    coordinator.dispose();
  });
  testWidgets(
      'empty history differs from failed read; no optimistic clear success',
      (tester) async {
    final store = CacheIntentStore(),
        client = CacheFixtureClient()..response = cacheRead(entries: []);
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await showPage(tester, client, coordinator);
    expect(find.byKey(const Key('cache-empty')), findsOneWidget);
    expect(find.byKey(const Key('cache-clear-all')), findsNothing);
    final summary = find.byKey(const Key('activity-review-overview'));
    final details = find.byKey(const Key('activity-review-details'));
    expect(
        tester.getRect(summary).right, lessThan(tester.getRect(details).left));
    tester.view.physicalSize = const Size(393, 873);
    await tester.pumpAndSettle();
    expect(
        tester.getRect(summary).bottom, lessThan(tester.getRect(details).top));
    expect(client.reads, 1);
    expect(client.prepares, 0);
    client.readError = StateError('unavailable');
    await tester.tap(find.byKey(const Key('cache-refresh')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('cache-read-error')), findsOneWidget);
    expect(find.byKey(const Key('cache-empty')), findsNothing);
    expect(
        tester
            .widget<TextButton>(find.byKey(const Key('cache-clear-all')))
            .onPressed,
        isNull);
    expect(client.sends, 0);
    await tester.pumpWidget(const SizedBox());
    coordinator.dispose();
  });
  testWidgets(
      'partial continuation failure retains rows and blocks mutation until explicit first-page reload',
      (tester) async {
    final store = CacheIntentStore(),
        client = CacheFixtureClient()..response = cacheRead(total: 2);
    final coordinator = owner(store, client);
    await coordinator.refresh();
    await showPage(tester, client, coordinator);
    client.readError = StateError('TTL changed read fence');
    await tester.ensureVisible(find.byKey(const Key('cache-more')));
    await tester.tap(find.byKey(const Key('cache-more')));
    await tester.pumpAndSettle();
    expect(find.textContaining('files.example.test'), findsWidgets);
    expect(find.byKey(const Key('cache-read-error')), findsOneWidget);
    expect(
        tester
            .widget<TextButton>(find.byKey(const Key('cache-clear-all')))
            .onPressed,
        isNull);
    expect(client.prepares, 0);
    await tester.pumpWidget(const SizedBox());
    coordinator.dispose();
  });
}
