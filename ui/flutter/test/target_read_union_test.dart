import 'dart:async';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/scoped_target_result_panel.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/target_evidence_page.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as wire;
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/bridge/target_verification_models.dart';

import 'enhancement_grants_page_test.dart' show config;
import 'ordinary_traffic_setup_test.dart' show OrdinaryHost, rule;
import 'support/enhancement_cache_fixtures.dart';
import 'support/product_test_fonts.dart';
import 'support/tunnel_status_fixtures.dart';
import 'package:netpilot/bridge/models.dart';
import 'support/target_address_finder.dart';
import 'support/target_evidence_fixtures.dart';

void main() {
  setUpAll(loadProductTestFonts);

  for (final sameOwner in [true, false]) {
    testWidgets(
        'routing mode uses scoped fallback time only for the matching owner $sameOwner',
        (tester) async {
      final pair = _ReadPair();
      pair.ordinary.firstDetails =
          targetFixturePage(details: true, found: false, items: []);
      final entry = cacheEntry('b', targetFixtureIdentity);
      final capture = pb.ResponseEnvelope.fromBuffer(File(
              'android/app/src/test/resources/scoped_target_transfer_core_current/actual-fallback/actual-original-failed-alternate-returned.response.pb')
          .readAsBytesSync());
      final recorded = capture
          .execute.readRuntimeEnhancementTargetCache.entries.single.transfer;
      entry.transfer = recorded.deepCopy();
      final latest = entry.transfer.adoptions
          .reduce((a, b) => a.observedAtUnixMs > b.observedAtUnixMs ? a : b);
      entry.observedAtUnixMs = latest.observedAtUnixMs;
      pair.scoped.response = _scopedRead(entries: [entry]);
      await pair.initialize();
      addTearDown(pair.operations.dispose);
      final status = tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: pair.ordinary.profile.id,
          monitor: RuntimeMonitorStatusView(
              connectionState: RuntimeMonitorConnectionStateView.connected,
              routeAuthoritySource: RouteAuthoritySourceView(
                  profileId: pair.ordinary.profile.id,
                  ownerEpoch: sameOwner
                      ? entry.source.publication.ownerEpoch
                      : 'rm1:other:1',
                  artifactSha256: entry.source.publication.artifactSha256)));
      await tester.pumpWidget(_app(pair, details: true, tunnel: status));
      await tester.pumpAndSettle();
      final cell = find.byKey(const ValueKey('target-evidence-hop-3'));
      await _reveal(tester, cell);
      expect(
          find.descendant(
              of: cell,
              matching:
                  find.textContaining('NetPilot · First-packet fallback · ')),
          sameOwner ? findsOneWidget : findsNothing);
      expect(
          find.descendant(of: cell, matching: find.text('Awaiting evidence')),
          sameOwner ? findsNothing : findsOneWidget);
      expect(find.text('This HTTP check passed'), findsNothing);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  for (final (direct, named) in [
    (true, false),
    (false, true),
    (false, false)
  ]) {
    testWidgets(
        'scoped TLS winner shows the bound rule and actual exit without adoption direct=$direct named=$named',
        (tester) async {
      final profile = targetFixtureProfile('p');
      final pair =
          _ReadPair(ordinary: TargetEvidenceFixtureClient(profile: profile));
      pair.ordinary.firstDetails = targetFixturePage(
          profile: profile, details: true, found: false, items: []);
      final entry = cacheEntry('b', targetFixtureIdentity);
      final original = entry.paths.single;
      final alternate = original.deepCopy()
        ..candidateIdentity = 'actual-root/alternate';
      alternate.path.type = direct ? 'direct' : 'node';
      if (named) {
        entry.transfer = pb.RuntimeEnhancementTargetTransferEvidence(
            state: 'collecting',
            historicalOnly: true,
            createdAtUnixMs: Int64(cacheNow - 10000),
            validUntilUnixMs: Int64(cacheNow + 60000));
        entry.transfer.paths.add(pb.RuntimeEnhancementTargetTransferPathSummary(
            identityKind: 'scoped_branch',
            candidateIdentity: alternate.candidateIdentity,
            direction: 'proxy',
            sampleCount: 1,
            minSampleDurationMs: Int64(3000),
            maxSampleDurationMs: Int64(3000),
            lowerBytesPerSecond: Int64(1000),
            upperBytesPerSecond: Int64(2000),
            firstObservedUnixMs: Int64(cacheNow - 9000),
            lastObservedUnixMs: Int64(cacheNow - 5000),
            consistentIdentity: true,
            adapterChain: ['HK', 'Gateway']));
      }
      entry.paths
          .addAll([alternate, alternate.deepCopy()..level = 'bidirectional']);
      final observed = Int64(cacheNow - 3000);
      entry.lastTlsHelloRace = wire.RuntimeEnhancementTLSHelloRace(
          primaryCandidateIdentity: original.candidateIdentity,
          secondaryCandidateIdentity: alternate.candidateIdentity,
          winnerCandidateIdentity: alternate.candidateIdentity,
          winnerAttemptId: 'winner-1',
          clientHelloToServerHelloUs: Int64(227700),
          observedAtUnixMs: observed);
      pair.scoped.response =
          _scopedRead(profileId: profile.id, entries: [entry]);
      await pair.initialize();
      addTearDown(pair.operations.dispose);
      final status = tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: pair.ordinary.profile.id,
          monitor: RuntimeMonitorStatusView(
              connectionState: RuntimeMonitorConnectionStateView.connected,
              routeAuthoritySource: RouteAuthoritySourceView(
                  profileId: pair.ordinary.profile.id,
                  ownerEpoch: entry.source.publication.ownerEpoch,
                  artifactSha256: entry.source.publication.artifactSha256)));
      final catalog = named
          ? OrdinaryHost([
              rule(0, exit: entry.source.originalAdapter)
                ..value = 'example.test',
              rule(1, kind: 'Match')
            ])
          : null;
      await tester.pumpWidget(
          _app(pair, details: true, tunnel: status, catalog: catalog));
      await tester.pumpAndSettle();
      final cell = find.byKey(const ValueKey('target-evidence-hop-3'));
      await _reveal(tester, cell);
      final time = DateTime.fromMillisecondsSinceEpoch(observed.toInt())
          .toLocal()
          .toString()
          .split('.')
          .first;
      expect(
          find.descendant(
              of: cell,
              matching: find.text('NetPilot · TLS handshake race · $time')),
          findsOneWidget);
      expect(
          find.descendant(
              of: find.byKey(const ValueKey('target-evidence-hop-4')),
              matching: find.text(direct
                  ? 'DIRECT'
                  : named
                      ? 'Gateway → HK'
                      : 'Proxy (node name unavailable)')),
          findsOneWidget);
      expect(
          find.descendant(
              of: find.byKey(const ValueKey('target-evidence-hop-2')),
              matching: find.text(named
                  ? 'Exact domain example.test'
                  : 'main · aaaaaaaaaaaa → Original Proxy')),
          findsOneWidget);
    });
  }

  testWidgets(
      'scoped-only passive target is discoverable and stays unconfirmed',
      (tester) async {
    final pair = _ReadPair();
    pair.ordinary
      ..firstList = targetFixturePage(items: [])
      ..firstDetails =
          targetFixturePage(details: true, found: false, items: []);
    final entry = cacheEntry('b', targetFixtureIdentity);
    entry.paths.add(entry.paths.single.deepCopy()..level = 'bidirectional');
    pair.scoped.response = _scopedRead(entries: [entry]);
    await pair.initialize();
    addTearDown(pair.operations.dispose);
    await tester.pumpWidget(_app(pair));
    await tester.pumpAndSettle();

    expect(find.byKey(const Key('target-list-initial-empty')), findsNothing);
    await _tap(tester, targetAddressFinder('example.test:443'));
    expect(find.byType(TargetDetailsPage), findsOneWidget);
    expect(find.text('No usable access records yet'), findsOneWidget);
    expect(find.text('This TLS check passed'), findsNothing);
    expect(find.text('This HTTP check passed'), findsNothing);
    expect(
        tester
            .widget<FilledButton>(
                find.byKey(const Key('target-details-verify')))
            .onPressed,
        isNotNull);
    await _reveal(tester, find.byKey(const Key('target-scoped-observations')));
    expect(find.byKey(const Key('target-scoped-observations')), findsOneWidget);
    expect(pair.scoped.readTargets.last, targetFixtureIdentity);
    _expectReadOnly(pair);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'reload more and Back keep independent read cursors without writes',
      (tester) async {
    final pair = _ReadPair();
    final ordinaryFirst = targetFixturePage(complete: false, total: 2);
    pair.ordinary
      ..firstList = ordinaryFirst
      ..continuation = targetFixturePage(offset: 1, total: 2, items: [
        TargetEvidenceItemView(target: targetFixtureSummary(targetFixtureOther))
      ]);
    pair.scoped
      ..response = _scopedRead(total: 2)
      ..nextResponse = _scopedRead(
          entries: [cacheEntry('c', targetFixtureOther)], offset: 1, total: 2);
    await pair.initialize();
    addTearDown(pair.operations.dispose);
    await tester.pumpWidget(_app(pair));
    await tester.pumpAndSettle();

    await _tap(tester, find.byKey(const Key('target-load-more')));
    expect(pair.ordinary.nextCalls.single, same(ordinaryFirst));
    expect(pair.scoped.nextCalls, hasLength(1));
    expect(pair.scoped.nextCalls.single.facts.snapshotId, 'recps1_${'a' * 32}');
    expect(pair.scoped.nextCalls.single.facts.sourceStateVersion.generation,
        Int64(9));
    expect(ordinaryFirst.sourceStateVersion, targetFixtureVersion);
    await _reveal(tester, targetAddressFinder('[2001:db8::1]:8443'));
    expect(targetAddressFinder('[2001:db8::1]:8443'), findsOneWidget);

    await _tap(tester, targetAddressFinder('example.test:443'));
    await _tap(tester, find.byKey(const Key('target-details-refresh')));
    await tester.pageBack();
    await tester.pumpAndSettle();
    await _tap(tester, find.byKey(const Key('target-list-refresh')));
    _expectReadOnly(pair);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('ordinary clear leaves scoped evidence and names only its source',
      (tester) async {
    final pair = _ReadPair();
    await pair.initialize();
    addTearDown(pair.operations.dispose);
    await tester.pumpWidget(_app(pair, details: true));
    await tester.pumpAndSettle();
    await _tap(tester, find.byKey(const Key('target-troubleshoot')));
    await _tap(tester, find.byKey(const Key('target-clear')));
    await _tap(tester, find.byKey(const Key('target-clear-confirm')));

    expect(pair.ordinary.clearCalls, hasLength(1));
    await _reveal(tester, find.byKey(const Key('target-clear-success')));
    expect(find.byKey(const Key('target-clear-success')), findsOneWidget);
    expect(find.text('All records were cleared'), findsNothing);
    expect(find.text('No retained path evidence'), findsNothing);
    await _reveal(tester, find.byKey(const Key('target-scoped-observations')));
    expect(find.byKey(const Key('target-scoped-observations')), findsOneWidget);
    expect(pair.scoped.prepares, 0);
    expect(pair.scoped.sends, 0);
    expect(pair.scoped.queries, 0);
    expect(pair.verification.begins, 0);
    await _tap(tester, find.byKey(const Key('target-details-refresh')));
    expect(pair.ordinary.clearCalls, hasLength(1));
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('target history can read its frozen next page above the cards',
      (tester) async {
    final pair = _ReadPair();
    pair.scoped
      ..response = _scopedRead(entries: [
        cacheEntry('b', targetFixtureIdentity),
        cacheEntry('c', targetFixtureIdentity),
      ], total: 3)
      ..nextResponse = _scopedRead(
          entries: [cacheEntry('d', targetFixtureIdentity)],
          offset: 2,
          total: 3);
    await pair.initialize();
    addTearDown(pair.operations.dispose);
    await tester.pumpWidget(_app(pair, details: true));
    await tester.pumpAndSettle();
    final more = find.byKey(const Key('target-details-scoped-more'));
    final cards = find.byType(ScopedTargetResultPanel);
    await _reveal(tester, more);
    expect(tester.getTopLeft(more).dy,
        lessThan(tester.getTopLeft(cards.first).dy));
    await _tap(tester, more);
    expect(pair.scoped.nextCalls.single.seenEntryIds, hasLength(2));
    expect(pair.scoped.nextCalls.single.target, targetFixtureIdentity);
    expect(cards, findsNWidgets(3));
    expect(more, findsNothing);
    _expectReadOnly(pair);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('a failed source reload does not block independent continuation',
      (tester) async {
    final pair = _ReadPair();
    final ordinaryFirst = targetFixturePage(complete: false, total: 2);
    pair.ordinary
      ..firstList = ordinaryFirst
      ..continuation = targetFixturePage(offset: 1, total: 2, items: [
        TargetEvidenceItemView(target: targetFixtureSummary(targetFixtureOther))
      ]);
    pair.scoped.response = _scopedRead(total: 2);
    await pair.initialize();
    addTearDown(pair.operations.dispose);
    await tester.pumpWidget(_app(pair));
    await tester.pumpAndSettle();

    pair.scoped.readError = StateError('scoped first page unavailable');
    await _tap(tester, find.byKey(const Key('target-list-refresh')));
    final more = find.byKey(const Key('target-load-more'));
    await _tap(tester, more);
    expect(pair.ordinary.nextCalls.single, same(ordinaryFirst));
    expect(pair.scoped.nextCalls, isEmpty);
    await _reveal(tester, targetAddressFinder('[2001:db8::1]:8443'));
    expect(targetAddressFinder('example.test:443'), findsOneWidget);
    expect(find.byKey(const Key('target-list-error')), findsOneWidget);

    pair.scoped
      ..readError = null
      ..response = _scopedRead();
    pair.ordinary.firstList = targetFixturePage();
    await _tap(tester, find.byKey(const Key('target-reload-from-pagination')));
    expect(pair.scoped.nextCalls, isEmpty);
    expect(pair.scoped.reads, 3);
    expect(find.byKey(const Key('target-list-error')), findsNothing);
    _expectReadOnly(pair);
  });

  testWidgets(
      'source failures and late owner pages never form a mixed snapshot',
      (tester) async {
    final oldList = Completer<TargetEvidencePageView>();
    final oldScoped = Completer<pb.ReadRuntimeEnhancementTargetCacheResponse>();
    final old = _ReadPair()
      ..ordinary.listWait = oldList
      ..scoped.onRead = (_) => oldScoped.future;
    await old.initialize();
    addTearDown(old.operations.dispose);
    await tester.pumpWidget(_app(old));
    await tester.pump();

    final profile = targetFixtureProfile('profile-b');
    final next =
        _ReadPair(ordinary: TargetEvidenceFixtureClient(profile: profile));
    next.ordinary.firstList =
        targetFixturePage(profile: profile, complete: false, total: 2, items: [
      TargetEvidenceItemView(target: targetFixtureSummary(targetFixtureOther))
    ]);
    next.scoped.response = _scopedRead(
        profileId: profile.id,
        entries: [cacheEntry('b', targetFixtureOther)],
        total: 2);
    await next.initialize();
    addTearDown(next.operations.dispose);
    await tester.pumpWidget(_app(next));
    await tester.pumpAndSettle();
    oldList.complete(targetFixturePage());
    oldScoped.complete(_scopedRead());
    await tester.pumpAndSettle();
    expect(targetAddressFinder('example.test:443'), findsNothing);
    await _reveal(tester, targetAddressFinder('[2001:db8::1]:8443'));

    const leaked = TargetIdentityView(
        kind: 'domain',
        value: 'stale.example',
        port: 443,
        protocol: 'tcp',
        family: 'any');
    next.ordinary.continuation = targetFixturePage(
        profile: profile,
        snapshot: 'wrong-142-snapshot',
        offset: 1,
        total: 2,
        items: [TargetEvidenceItemView(target: targetFixtureSummary(leaked))]);
    next.scoped.nextResponse = _scopedRead(
        profileId: profile.id,
        snapshotId: 'recps1_${'c' * 32}',
        entries: [cacheEntry('c', leaked)],
        offset: 1,
        total: 2);
    await _tap(tester, find.byKey(const Key('target-load-more')));
    expect(targetAddressFinder('stale.example:443'), findsNothing);
    expect(find.byKey(const Key('target-list-error')), findsOneWidget);

    next.ordinary.listError = StateError('142 unavailable');
    await _tap(tester, find.byKey(const Key('target-list-refresh')));
    await _reveal(tester, targetAddressFinder('[2001:db8::1]:8443'));
    expect(targetAddressFinder('[2001:db8::1]:8443'), findsOneWidget);
    expect(find.byKey(const Key('target-list-error')), findsOneWidget);
    next.ordinary.listError = null;
    next.scoped.readError = StateError('162 unavailable');
    await _tap(tester, find.byKey(const Key('target-list-refresh')));
    await _reveal(tester, targetAddressFinder('[2001:db8::1]:8443'));
    expect(targetAddressFinder('[2001:db8::1]:8443'), findsOneWidget);
    expect(targetAddressFinder('example.test:443'), findsNothing);
    expect(targetAddressFinder('stale.example:443'), findsNothing);
    _expectReadOnly(old);
    _expectReadOnly(next);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
}

pb.ReadRuntimeEnhancementTargetCacheResponse _scopedRead({
  String profileId = 'profile-a',
  List<pb.RuntimeEnhancementTargetCacheEntry>? entries,
  int offset = 0,
  int? total,
  String? snapshotId,
}) =>
    cacheRead(
        entries: entries ?? [cacheEntry('b', targetFixtureIdentity)],
        offset: offset,
        total: total,
        snapshotId: snapshotId)
      ..profileId = profileId
      ..sourceStateVersion = common.StateVersion(
          lineage: targetFixtureVersion.lineage, generation: Int64(9));

class _Cache extends CacheFixtureClient {
  _Cache() {
    response = _scopedRead();
  }
  pb.ReadRuntimeEnhancementTargetCacheResponse? nextResponse;
  final nextCalls = <EnhancementTargetCachePage>[];
  @override
  Future<EnhancementTargetCachePage> next(
      EnhancementTargetCachePage page) async {
    reads++;
    nextCalls.add(page);
    if (readError != null) throw readError!;
    final next = (nextResponse ?? response).deepCopy();
    if (page.target == null) {
      next.clearSelectedTarget();
    } else {
      next.selectedTarget = enhancementCacheTarget(page.target!);
    }
    return EnhancementTargetCachePage(next,
        target: page.target,
        limit: page.limit,
        receivedUnixMs: nowMs(),
        previousEntryIds: page.seenEntryIds);
  }
}

class _Verification extends Fake implements TargetVerificationClientPort {
  int begins = 0;
  @override
  Future<TargetVerificationReceiptView> begin(
      TargetVerificationCommandView command,
      {required Future<void> Function(TargetVerificationCommandView)
          persistBeforeBegin}) async {
    begins++;
    throw StateError('Read-only navigation must not begin verification');
  }
}

class _IntentStore extends TargetIntentFixtureStore {
  int creates = 0, deletes = 0;
  @override
  Future<TargetOperationIntentSnapshotView> create(
      String revision, PendingTargetOperationView intent) {
    creates++;
    return super.create(revision, intent);
  }

  @override
  Future<TargetOperationIntentSnapshotView> delete(
      TargetOperationIntentSnapshotView expected) {
    deletes++;
    return super.delete(expected);
  }
}

class _ReadPair {
  _ReadPair({TargetEvidenceFixtureClient? ordinary, _Cache? scoped})
      : ordinary = ordinary ?? TargetEvidenceFixtureClient(),
        scoped = scoped ?? _Cache();
  final TargetEvidenceFixtureClient ordinary;
  final _Cache scoped;
  final verification = _Verification();
  final store = _IntentStore();
  late final operations = TargetOperationCoordinator(
      store: store,
      clearClient: ordinary,
      verificationClient: verification,
      enhancementCacheClient: scoped);
  Future<void> initialize() => operations.refresh();
}

void _expectReadOnly(_ReadPair pair) {
  expect(pair.verification.begins, 0);
  expect(pair.ordinary.clearCalls, isEmpty);
  expect(pair.ordinary.queryCalls, isEmpty);
  expect(pair.scoped.prepares, 0);
  expect(pair.scoped.sends, 0);
  expect(pair.scoped.queries, 0);
  expect(pair.store.creates, 0);
  expect(pair.store.deletes, 0);
}

Widget _app(_ReadPair pair,
    {bool details = false, TunnelStatusView? tunnel, OrdinaryHost? catalog}) {
  Widget controls(BuildContext context,
          {required bool localOperationInProgress, required bool compact}) =>
      const SizedBox.shrink();
  return AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: details
              ? TargetDetailsPage(
                  client: pair.ordinary,
                  profile: pair.ordinary.profile,
                  target: targetFixtureIdentity,
                  targetOperations: pair.operations,
                  verificationClient: pair.verification,
                  connectionControlsBuilder: controls,
                  reviewedConfigurationRevision: targetFixtureHash,
                  readDailyTunnelStatus: () => tunnel,
                  dailyRoutingClient: catalog,
                  onOpenDailyRule: catalog == null ? null : (_) {},
                  loadTemporaryAuthoritySource:
                      catalog == null || tunnel == null
                          ? null
                          : () async => (config: config(), tunnel: tunnel),
                  nowUnixMs: cacheNow,
                  onOpenDiagnostics: () {},
                  onChanged: (_) {},
                  isCurrentOwner: () => true)
              : Scaffold(
                  body: TargetEvidencePage(
                      client: pair.ordinary,
                      profile: pair.ordinary.profile,
                      targetOperations: pair.operations,
                      verificationClient: pair.verification,
                      connectionControlsBuilder: controls,
                      configurationRevision: targetFixtureHash,
                      nowUnixMs: cacheNow,
                      onOpenDiagnostics: () {},
                      onOpenConfiguration: () {}))));
}

Future<void> _reveal(WidgetTester tester, Finder target) async {
  if (target.evaluate().isNotEmpty) {
    await tester.ensureVisible(target);
  } else {
    final details = find.descendant(
        of: find.byKey(const Key('target-details-scroll')),
        matching: find.byType(Scrollable));
    final list = find.descendant(
        of: find.byKey(const Key('target-list-scroll')),
        matching: find.byType(Scrollable));
    final scroll = (details.evaluate().isNotEmpty ? details : list).first;
    // A clear result is inserted above the already-scrolled management panel.
    // Search from the beginning so an unmounted earlier child is reachable.
    tester.state<ScrollableState>(scroll).position.jumpTo(0);
    await tester.pumpAndSettle();
    if (target.evaluate().isEmpty) {
      await tester.scrollUntilVisible(target, 200, scrollable: scroll);
    } else {
      await tester.ensureVisible(target);
    }
  }
  await tester.pumpAndSettle();
}

Future<void> _tap(WidgetTester tester, Finder target) async {
  await _reveal(tester, target);
  expect(target.hitTestable(), findsOneWidget);
  await tester.tap(target);
  await tester.pumpAndSettle();
}
