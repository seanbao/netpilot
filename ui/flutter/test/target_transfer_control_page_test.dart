import 'dart:async';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/enhancement_target_cache_page.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'support/enhancement_cache_fixtures.dart';
import 'support/target_evidence_fixtures.dart';
import 'target_transfer_control_test.dart' show TransferFixtureClient;

TargetEvidencePageView controlPage(
    {bool? paused = false,
    int revision = 4,
    int snapshotUnixMs = cacheNow,
    TargetIdentityView selected = cacheTarget,
    String? profile}) {
  final base = targetFixturePage(details: true, items: [], found: false);
  return TargetEvidencePageView(
      profileId: profile ?? 'profile-a',
      sourceStateVersion: base.sourceStateVersion,
      configurationRevision: cacheHash('d'),
      scopeStatus: base.scopeStatus,
      currentNetworkVerified: base.currentNetworkVerified,
      retention: base.retention,
      targetFound: false,
      items: [],
      snapshotId: 'rts1_empty',
      snapshotUnixMs: snapshotUnixMs,
      offset: 0,
      totalRetainedItems: 0,
      nextPageToken: '',
      complete: true,
      selectedTarget: selected,
      transferControl: paused == null
          ? null
          : TargetTransferControlView(
              revision: Int64(revision), paused: paused));
}

class ControlReadFixture extends TargetEvidenceFixtureClient {
  int reads = 0;
  TargetEvidencePageView page = controlPage();
  Completer<TargetEvidencePageView>? waiting;
  final targets = <TargetIdentityView>[];
  @override
  Future<TargetEvidencePageView> targetDetails(
      String profileId, TargetIdentityView target,
      {int pageSize = 2, CoreStateVersionView? minimumStateVersion}) async {
    reads++;
    targets.add(target);
    if (waiting != null) return waiting!.future;
    return reads == 1 ? page : controlPage(paused: true, revision: 5);
  }
}

Future<void> showControl(WidgetTester tester, CacheFixtureClient cache,
    TargetOperationCoordinator owner,
    {bool Function()? current,
    TargetIdentityView? target = cacheTarget}) async {
  tester.view.physicalSize = const Size(1000, 1800);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          home: EnhancementTargetCachePageWidget(
              client: cache,
              operations: owner,
              profileId: 'profile-a',
              profileName: 'Original config',
              target: target,
              isCurrent: current ?? () => true,
              nowMs: () => cacheNow))));
  await tester.pumpAndSettle();
}

Future<void> openControl(WidgetTester tester) async {
  final button = find.byKey(const Key('cache-transfer-control-exact'));
  await tester.ensureVisible(button);
  await tester.tap(button);
  await tester.pumpAndSettle();
}

TargetOperationCoordinator coordinator(CacheIntentStore store,
        ControlReadFixture evidence, TransferFixtureClient transfer) =>
    TargetOperationCoordinator(
        store: store,
        clearClient: evidence,
        verificationClient: null,
        transferControlClient: transfer);

void main() {
  testWidgets(
      'empty learning still offers exact TCP control; cancellation is zero intent/send',
      (tester) async {
    final store = CacheIntentStore(), evidence = ControlReadFixture();
    final transfer = TransferFixtureClient();
    final owner = coordinator(store, evidence, transfer);
    await owner.refresh();
    final cache = CacheFixtureClient()..response = cacheRead(entries: []);
    await showControl(tester, cache, owner);
    await openControl(tester);
    expect(evidence.targets.single, cacheTarget);
    expect(find.byKey(const Key('transfer-control-confirm')), findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(store.creates, 0);
    expect(transfer.prepares, 0);
    expect(transfer.sends, 0);
  });

  testWidgets(
      'fresh control CAS and configuration are independent of cache revision',
      (tester) async {
    final store = CacheIntentStore(), evidence = ControlReadFixture();
    final transfer = TransferFixtureClient();
    final owner = coordinator(store, evidence, transfer);
    await owner.refresh();
    final cache = CacheFixtureClient()..response = cacheRead(entries: []);
    cache.response.cacheRevision = cacheHash('f');
    await showControl(tester, cache, owner);
    await openControl(tester);
    await tester.tap(find.byKey(const Key('transfer-control-confirm')));
    await tester.pumpAndSettle();
    expect(transfer.sends, 1);
    expect(store.creates, 1);
    expect(transfer.lastPrepared!.request.expectedConfigurationRevision,
        cacheHash('d'));
    expect(transfer.lastPrepared!.request.expectedControlRevision, Int64(4));
    expect(transfer.lastPrepared!.request.paused, true);
    expect(evidence.reads, 2);
    expect(find.text('Resume automatic download assessment'), findsOneWidget);
  });

  testWidgets(
      'missing control does not manufacture false or prepare a mutation',
      (tester) async {
    final store = CacheIntentStore();
    final evidence = ControlReadFixture()..page = controlPage(paused: null);
    final transfer = TransferFixtureClient();
    final owner = coordinator(store, evidence, transfer);
    await owner.refresh();
    await showControl(tester, CacheFixtureClient(), owner);
    await openControl(tester);
    expect(find.byKey(const Key('transfer-control-confirm')), findsNothing);
    expect(transfer.prepares, 0);
    expect(store.creates, 0);
  });

  testWidgets(
      'owner loss during fresh read and during confirmation creates no intent',
      (tester) async {
    var current = true;
    final store = CacheIntentStore();
    final evidence = ControlReadFixture()
      ..waiting = Completer<TargetEvidencePageView>();
    final transfer = TransferFixtureClient();
    final owner = coordinator(store, evidence, transfer);
    await owner.refresh();
    final cache = CacheFixtureClient();
    await showControl(tester, cache, owner, current: () => current);
    final button = find.byKey(const Key('cache-transfer-control-exact'));
    await tester.ensureVisible(button);
    await tester.tap(button);
    await tester.pump();
    current = false;
    evidence.waiting!.complete(controlPage());
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('transfer-control-confirm')), findsNothing);
    expect(store.creates, 0);
    expect(transfer.prepares, 0);
    current = true;
    evidence.waiting = null;
    await tester.pumpWidget(const SizedBox.shrink());
    await showControl(tester, cache, owner, current: () => current);
    await openControl(tester);
    current = false;
    await tester.tap(find.byKey(const Key('transfer-control-confirm')));
    await tester.pumpAndSettle();
    expect(store.creates, 0);
    expect(transfer.prepares, 0);
  });

  testWidgets('leaving a pending fresh read cannot open dialog or mutate',
      (tester) async {
    final store = CacheIntentStore();
    final evidence = ControlReadFixture()
      ..waiting = Completer<TargetEvidencePageView>();
    final transfer = TransferFixtureClient();
    final owner = coordinator(store, evidence, transfer);
    await owner.refresh();
    await showControl(tester, CacheFixtureClient(), owner);
    final button = find.byKey(const Key('cache-transfer-control-exact'));
    await tester.ensureVisible(button);
    await tester.tap(button);
    await tester.pump();
    await tester.pumpWidget(const MaterialApp(home: SizedBox()));
    evidence.waiting!.complete(controlPage());
    await tester.pumpAndSettle();
    expect(store.creates, 0);
    expect(transfer.prepares, 0);
    expect(transfer.sends, 0);
  });

  testWidgets('UDP empty history reads the exact UDP pause control',
      (tester) async {
    final store = CacheIntentStore(),
        evidence = ControlReadFixture()
          ..page = controlPage(selected: cacheOtherTarget);
    final transfer = TransferFixtureClient();
    final owner = coordinator(store, evidence, transfer);
    await owner.refresh();
    final cache = CacheFixtureClient()..response = cacheRead(entries: []);
    await showControl(tester, cache, owner, target: cacheOtherTarget);
    expect(
        find.byKey(const Key('cache-transfer-control-exact')), findsOneWidget);
    await openControl(tester);
    expect(evidence.targets, [cacheOtherTarget]);
    expect(find.textContaining('UDP'), findsWidgets);
    expect(transfer.prepares, 0);
  });

  testWidgets('Multiple records for one destination share one set of actions',
      (tester) async {
    final store = CacheIntentStore();
    final owner =
        coordinator(store, ControlReadFixture(), TransferFixtureClient());
    await owner.refresh();
    final first = cacheEntry('b');
    final second = cacheEntry('c')..source = cacheSource(network: 'network-b');
    final cache = CacheFixtureClient()
      ..response =
          cacheRead(entries: [first, second], selectedTarget: cacheTarget);
    await showControl(tester, cache, owner);
    for (final entry in [first, second]) {
      expect(find.byKey(ValueKey('cache-record:${entry.id}')), findsOneWidget);
    }
    expect(find.text('Manage download trials for this target'), findsOneWidget);
    expect(find.text('Clear enhancement learning for this target'),
        findsOneWidget);
    expect(cache.reads, 1);
    expect(cache.prepares, 0);
    expect(store.creates, 0);
  });

  testWidgets('one exact UDP record has a single pair of target actions',
      (tester) async {
    final evidence = ControlReadFixture()
      ..page = controlPage(selected: cacheOtherTarget);
    final owner =
        coordinator(CacheIntentStore(), evidence, TransferFixtureClient());
    await owner.refresh();
    final entry = cacheEntry('b', cacheOtherTarget);
    final cache = CacheFixtureClient()..response = cacheRead(entries: [entry]);
    await showControl(tester, cache, owner, target: cacheOtherTarget);
    expect(find.text('Manage UDP download assessment'), findsOneWidget);
    expect(find.text('Clear enhancement learning for this target'),
        findsOneWidget);
    for (final action in ['transfer-control', 'clear']) {
      expect(
          find.descendant(
              of: find.byKey(Key('cache-$action:${entry.id}')),
              matching: find.byKey(Key('cache-$action-exact'))),
          findsOneWidget);
    }
    await openControl(tester);
    expect(evidence.targets, [cacheOtherTarget]);
  });
}
