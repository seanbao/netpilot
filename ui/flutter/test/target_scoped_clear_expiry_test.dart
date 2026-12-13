import 'dart:io';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/enhancement_target_cache_page.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'support/enhancement_cache_fixtures.dart';
import 'support/target_evidence_fixtures.dart';

// UI routing/time scaffolding, not a new source-authority or wholePB capture.
// The independent real Native/current-envelope tests remain separate.
pb.RuntimeEnhancementTargetCacheEntry _uiEntry(int now, {int? deadline}) {
  final rows = <pb.RuntimeEnhancementTargetCacheEntry>[];
  for (final name in ['page-first', 'page-next']) {
    final bytes = File(
            'android/app/src/test/resources/scoped_transfer_page_final_current/$name.response.pb')
        .readAsBytesSync();
    rows.addAll(pb.ResponseEnvelope.fromBuffer(bytes)
        .execute
        .readRuntimeEnhancementTargetCache
        .entries);
  }
  final entry = rows.singleWhere((e) => e.transfer.hasTrial()).deepCopy();
  // These timed UI copies do not claim the original producer's unrelated
  // setup/datagram priors at a different target or capture time.
  entry.setupPriors.clear();
  entry.responseStartPriors.clear();
  entry.datagramAttempts.clear();
  entry.target = pb.RuntimeTargetIdentity(
      kind: targetFixtureIdentity.kind,
      value: targetFixtureIdentity.value,
      port: targetFixtureIdentity.port,
      protocol: targetFixtureIdentity.protocol,
      family: targetFixtureIdentity.family);
  if (deadline != null) {
    entry.validUntilUnixMs = Int64(deadline + 120000);
    entry.transfer.createdAtUnixMs = Int64(now - 1000);
    entry.transfer.validUntilUnixMs = Int64(deadline);
  }
  return entry;
}

Future<void> _click(WidgetTester t, Key key) async {
  final finder = find.byKey(key);
  await t.scrollUntilVisible(finder, 250,
      scrollable: find.byType(Scrollable).last);
  await t.ensureVisible(finder);
  await t.pumpAndSettle();
  expect(finder.hitTestable(), findsOneWidget);
  await t.tap(finder);
  await t.pumpAndSettle();
}

void main() {
  testWidgets(
      'normal target details opens scoped transfer and confirms exactly one durable target clear',
      (t) async {
    final targetClient = TargetEvidenceFixtureClient();
    final store = CacheIntentStore(), cache = CacheFixtureClient();
    var persistedBeforeSend = false;
    final operations = TargetOperationCoordinator(
        store: store,
        clearClient: targetClient,
        verificationClient: null,
        enhancementCacheClient: cache);
    await operations.refresh();
    final now = DateTime.now().millisecondsSinceEpoch;
    cache.nowMs = () => now;
    cache.onRead = (count) async => cacheRead(
        entries: [_uiEntry(now)],
        selectedTarget: targetFixtureIdentity,
        snapshotUnixMs: now,
        snapshotId: 'recps1_${count.toString().padLeft(32, 'a')}');
    cache.beforeSend = (command) {
      expect(store.creates, 1);
      expect(store.snapshot.intent, isNotNull);
      expect(store.snapshot.intent!.enhancementCacheCommand.command,
          command.command);
      expect(store.snapshot.intent!.enhancementCacheCommand.handle.toProto(),
          command.handle.toProto());
      persistedBeforeSend = true;
    };
    await t.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: TargetDetailsPage(
                client: targetClient,
                profile: targetClient.profile,
                target: targetFixtureIdentity,
                targetOperations: operations,
                isCurrentOwner: () => true,
                onOpenDiagnostics: () {},
                onChanged: (_) {},
                connectionControlsBuilder: (context,
                        {required localOperationInProgress,
                        required compact}) =>
                    const SizedBox.shrink()))));
    await t.pumpAndSettle();
    await _click(t, const Key('target-enhancement-learning'));
    expect(find.byType(EnhancementTargetCachePageWidget), findsOneWidget);
    expect(find.textContaining('Original issued ceiling'), findsNothing);
    await _click(t, const Key('cache-history-mode'));
    await t.scrollUntilVisible(
        find.textContaining('Original issued ceiling'), 250,
        scrollable: find.byType(Scrollable).last);
    await t.pumpAndSettle();
    expect(find.textContaining('Original issued ceiling'), findsWidgets);
    await _click(t, const Key('cache-clear-exact'));
    expect(cache.sends, 0);
    expect(cache.prepares, 0);
    expect(store.creates, 0);
    await t.tap(find.byKey(const Key('cache-confirm')));
    await t.pumpAndSettle();
    expect(cache.sends, 1);
    expect(cache.prepares, 1);
    expect(persistedBeforeSend, true);
    expect(cache.prepared.single.target, targetFixtureIdentity);
    expect(
        cache.prepared.single.command.clearRuntimeEnhancementTargetCache
            .hasAll(),
        false);
    expect(targetClient.clearCalls, isEmpty);
    await t.pumpWidget(const SizedBox.shrink());
    operations.dispose();
    targetClient.targetOperations.dispose();
  });

  testWidgets(
      'open scoped history crosses original expiry without reading querying or changing its snapshot',
      (t) async {
    final store = CacheIntentStore(), cache = CacheFixtureClient();
    final operations = TargetOperationCoordinator(
        store: store,
        clearClient: null,
        verificationClient: null,
        enhancementCacheClient: cache);
    await operations.refresh();
    const start = cacheNow;
    var now = start;
    final entry = _uiEntry(start, deadline: start + 1000);
    final frozen = entry.deepCopy();
    cache.nowMs = () => now;
    cache.response = cacheRead(
        entries: [entry],
        selectedTarget: targetFixtureIdentity,
        snapshotUnixMs: start);
    await t.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: EnhancementTargetCachePageWidget(
                client: cache,
                operations: operations,
                profileId: 'profile-a',
                profileName: 'Original config',
                target: targetFixtureIdentity,
                isCurrent: () => true,
                nowMs: () => now))));
    await t.pumpAndSettle();
    expect(find.text('Expired connection record'), findsNothing);
    expect(cache.reads, 1);
    now = start + 1100;
    await t.pump(const Duration(milliseconds: 1100));
    await t.pump();
    expect(find.text('Expired connection record'), findsOneWidget);
    await _click(t, const Key('cache-history-mode'));
    expect(find.text('This transfer history expired'), findsOneWidget);
    expect(cache.reads, 1);
    expect(cache.queries, 0);
    expect(cache.prepares, 0);
    expect(cache.sends, 0);
    expect(store.creates, 0);
    expect(entry, frozen);
    expect(cache.response.snapshotUnixMs, Int64(start));
    await t.pumpWidget(const SizedBox.shrink());
    await t.pump(const Duration(minutes: 6));
    expect(cache.reads, 1);
    operations.dispose();
  });
}
