import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_grants.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart'
    show RuntimeEnhancementTLSHelloRace;
import 'package:netpilot/bridge/models.dart'
    show CoreStateVersionView, ProfileView, TunnelLifecycleStateView;
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/home/fastest_route_insights_card.dart';
import 'package:netpilot/home/ordinary_traffic_entry.dart';
import 'package:netpilot/home/simple_home_page.dart';

import 'support/product_test_fonts.dart';
import 'support/tunnel_status_fixtures.dart';

const _profile = 'profile-a';
const _owner = 'monitor-owner';
const _artifact = 'artifact-a';
const _network = 'network-a';
const _revision = 'revision-a';

pb.RuntimeEnhancementTargetCacheSource _source() =>
    pb.RuntimeEnhancementTargetCacheSource(
      recordSha256: 'record-a',
      scopeSha256: 'scope-a',
      configurationRevision: _revision,
      networkContextId: _network,
      publication: pb.RuntimeEnhancementTargetCachePublication(
          ownerEpoch: _owner, artifactSha256: _artifact),
    );

pb.ReadEnhancementGrantsResponse _grants() => pb.ReadEnhancementGrantsResponse(
      profileId: _profile,
      configurationRevision: _revision,
      slots: [
        pb.EnhancementGrantSlot(
          desiredState: 'active',
          scopeSha256: 'scope-a',
          record: pb.EnhancementGrantRecord(
            identitySha256: 'record-a',
            origin: 'explicit_review_confirm',
            source: pb.EnhancementGrantSource(
                profileId: _profile, configurationRevision: _revision),
          ),
        )
      ],
    );

pb.ReadRuntimeEnhancementTargetCacheResponse _observed(int now) {
  final at = Int64(now - 100);
  final until = Int64(now + 30000);
  final race = pb.RuntimeEnhancementTargetCacheEntry(
    id: 'race',
    source: _source(),
    validUntilUnixMs: until,
    target: pb.RuntimeTargetIdentity(
        kind: 'domain',
        value: 'tls.example',
        port: 443,
        protocol: 'tcp',
        family: 'any'),
    paths: [
      pb.RuntimeEnhancementTargetCachePathSummary(
        candidateIdentity: 'primary',
        path: pb.RuntimeTargetPath(type: 'direct'),
      )
    ],
    lastTlsHelloRace: RuntimeEnhancementTLSHelloRace(
      primaryCandidateIdentity: 'primary',
      secondaryCandidateIdentity: 'backup',
      winnerCandidateIdentity: 'primary',
      winnerAttemptId: 'race-winner',
      clientHelloToServerHelloUs: Int64(18300),
      observedAtUnixMs: at,
    ),
  );
  final learned = pb.RuntimeEnhancementTargetCacheEntry(
    id: 'learned',
    source: _source(),
    validUntilUnixMs: until,
    target: pb.RuntimeTargetIdentity(
        kind: 'domain',
        value: 'download.example',
        port: 443,
        protocol: 'tcp',
        family: 'any'),
    transfer: pb.RuntimeEnhancementTargetTransferEvidence(
      state: 'comparison_ready',
      createdAtUnixMs: Int64(now - 2000),
      validUntilUnixMs: until,
      comparisonIdentitySha256: 'comparison',
      current: pb.RuntimeEnhancementTargetTransferCurrent(
          sourceCurrent: true,
          permissionCurrent: true,
          receiptCustodyCurrent: true),
      paths: [
        pb.RuntimeEnhancementTargetTransferPathSummary(
          candidateIdentity: 'learned-exit',
          direction: 'proxy',
          lowerBytesPerSecond: Int64(5000000),
        )
      ],
      adoptions: [
        pb.RuntimeEnhancementTargetTransferAdoption(
          attemptId: 'download-attempt',
          observedAtUnixMs: at,
          stage: 'transport_progress',
          uploadBytes: Int64(230),
          downloadBytes: Int64(1192),
          candidateIdentity: 'learned-exit',
          adapterChain: ['Edge Japan', 'Gateway'],
          selection: pb.RuntimeEnhancementTargetSelectionFacts(
            rankBasis: 'target_transfer_preferred',
            actualAttemptLane: 'rank_selected',
            comparisonIdentitySha256: 'comparison',
            selectedCandidateIdentity: 'learned-exit',
          ),
        )
      ],
    ),
  );
  return pb.ReadRuntimeEnhancementTargetCacheResponse(
      profileId: _profile,
      snapshotUnixMs: Int64(now),
      entries: [race, learned]);
}

class _Observations extends Fake implements EnhancementGrantClientPort {
  _Observations({required this.hasObservations});

  final bool hasObservations;
  pb.ReadEnhancementGrantsResponse? desired;

  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId) async =>
      desired ?? _grants();

  EnhancementTargetCachePage recent() {
    final now = DateTime.now().millisecondsSinceEpoch;
    final facts = _observed(now);
    if (!hasObservations) facts.entries.clear();
    return EnhancementTargetCachePage(facts,
        target: null, limit: 16, receivedUnixMs: now);
  }
}

// The two production read ports use different signatures for `read`.
class _Cache extends Fake implements EnhancementTargetCacheClientPort {
  _Cache(this.observations);
  final _Observations observations;
  Future<EnhancementTargetCachePage>? pending;
  EnhancementTargetCachePage? continuation;
  int continuationsRead = 0;

  @override
  Future<EnhancementTargetCachePage> read(String profileId,
      {TargetIdentityView? target,
      int? limit,
      CoreStateVersionView? minimumStateVersion}) async {
    expect(limit, inInclusiveRange(1, 8));
    return pending ?? Future.value(observations.recent());
  }

  @override
  Future<EnhancementTargetCachePage> next(
      EnhancementTargetCachePage previous) async {
    continuationsRead++;
    return continuation!;
  }
}

void main() {
  setUpAll(loadProductTestFonts);

  for (final lang in [AppLanguage.zh, AppLanguage.en]) {
    testWidgets(
        'A retained history never claims to include all session decisions (${lang.name})',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(355, 740);
      addTearDown(tester.view.reset);
      final zh = lang == AppLanguage.zh;
      final records = <FastestRouteObservation>[
        for (var i = 0; i < 10; i++)
          FastestRouteObservation(
              target: TargetIdentityView(
                  kind: 'domain',
                  value: 'site-$i.example',
                  protocol: 'tcp',
                  port: 443,
                  family: 'any'),
              kind: FastestRouteObservationKind.authorized,
              at: 0,
              attempt: 'test-$i',
              original: 'Proxy',
              direct: true),
      ];
      await tester.pumpWidget(AppStringsScope(
          language: lang,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            theme: zh ? ThemeData.light() : ThemeData.dark(),
            builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context)
                    .copyWith(textScaler: const TextScaler.linear(1.25)),
                child: child!),
            home: Scaffold(
                body: FastestRouteInsightsCard(
              observations: records,
              reroutes: 22,
              linkOnly: true,
            )),
          )));
      final link = find.text(zh ? '最近 8 条选路记录 ›' : 'View 8 recent decisions ›');
      expect(link, findsOneWidget);
      await tester.tap(link);
      await tester.pumpAndSettle();
      expect(find.text(zh ? '本次累计改选 22 条连接' : '22 reroutes this session'),
          findsOneWidget);
      expect(find.text(zh ? '仅显示最近 8 条' : 'Showing the latest 8 decisions'),
          findsOneWidget);
      expect(find.text('site-0.example:443'), findsOneWidget);
      expect(find.text('site-8.example:443'), findsNothing);
      expect(tester.takeException(), isNull);
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(link.hitTestable(), findsOneWidget);
    });
  }

  testWidgets(
      'Home keeps shortcuts compact above full-width routing insights '
      'when folding or resizing a window', (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1280, 905);
    addTearDown(tester.view.reset);
    final grants = _Observations(hasObservations: true);
    final cache = _Cache(grants);
    var reviews = 0, diagnoses = 0;
    final opened = <TargetIdentityView>[];
    final home = SimpleHomePage(
      profile:
          ProfileView.fromJson({'id': _profile, 'source_name': 'Daily.yaml'}),
      profiles: const [],
      runtimeConfig: null,
      tunnelStatus: tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          profileId: _profile,
          ingressActive: true,
          controlEndpointActive: true),
      notificationPermission: null,
      busy: false,
      stopInProgress: false,
      failureResolutionInProgress: false,
      networkWorkspaceActive: true,
      connectionInHeader: true,
      trafficOverview: const SizedBox(height: 8),
      onOpenActivity: () => diagnoses++,
      onImport: () {},
      onSelectProfile: (_) {},
      onOpenPolicy: () {},
      onOpenProfiles: () {},
      onOpenDiagnostics: () {},
      onStart: () {},
      onStop: () {},
      onOpenSystemSettings: () {},
      ordinaryTrafficEntry: OrdinaryTrafficEntry(
        client: grants,
        cache: cache,
        profileId: _profile,
        configurationRevision: _revision,
        owner: _owner,
        artifact: _artifact,
        network: _network,
        connected: true,
        onInspectTarget: opened.add,
        onClearTargetMemory: (_) async => TargetMemoryClearOutcome.cleared,
        onOpen: () async {
          reviews++;
        },
      ),
    );
    final activity = find.byKey(const Key('home-recent-access-problem'));
    final routing = find.byKey(const Key('home-ordinary-routing'));
    final card = find.byType(FastestRouteInsightsCard);
    final windows = [
      (850.0, true, true),
      (360.0, false, false),
      (660.0, true, false),
      (700.0, true, true),
      (1140.0, true, true),
    ];
    for (final (width, paired, columns) in windows) {
      // Keep MediaQuery wide, as for a pane on a larger display.
      await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.zh,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: Scaffold(
              body: Align(
                  alignment: Alignment.topCenter,
                  child: SizedBox(width: width, child: home)),
            )),
      ));
      await tester.pumpAndSettle();
      final problem = tester.getRect(activity);
      final permission = tester.getRect(routing);
      final insights = tester.getRect(card);
      expect(problem.overlaps(permission), isFalse);
      expect(problem.bottom, lessThanOrEqualTo(permission.bottom));
      expect(insights.top, greaterThan(permission.bottom));
      expect(insights.left, closeTo(problem.left, 1));
      expect(insights.right, closeTo(permission.right, 1));
      expect((problem.center.dy - permission.center.dy).abs() < 1, paired);
      final first = tester.getTopLeft(find.text('tls.example:443'));
      final second = tester.getTopLeft(find.text('download.example:443'));
      expect(first.dx, lessThan(insights.center.dx));
      expect(second.dx > insights.center.dx, columns);
      expect(first.dy == second.dy, columns);
      expect(find.text('清除选路记忆'), findsNWidgets(2));
      await tester.tap(activity);
      await tester.tap(routing);
      await tester.tap(find.text('查看目标详情').last);
      expect(tester.takeException(), isNull);
    }
    expect(reviews, windows.length);
    expect(diagnoses, windows.length);
    expect(
        opened.map((target) => target.value), everyElement('download.example'));
    expect(opened, hasLength(windows.length));
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final outcome in TargetMemoryClearOutcome.values) {
    testWidgets(
        'target memory reset reports $outcome and preserves retry when needed',
        (tester) async {
      final now = DateTime.now().millisecondsSinceEpoch;
      final observations = latestFastestRouteInsights(
        EnhancementTargetCachePage(_observed(now),
            target: null, limit: 16, receivedUnixMs: now),
        _grants(),
        owner: _owner,
        artifact: _artifact,
        network: _network,
        now: now,
      ).map((item) => item.observation).toList();
      final cleared = <TargetIdentityView>[];
      final receipt = Completer<TargetMemoryClearOutcome>();
      await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: Scaffold(
                body: FastestRouteInsightsCard(
          observations: observations,
          onClearTargetMemory: (target) {
            cleared.add(target);
            return receipt.future;
          },
        ))),
      ));
      final reset = find.text('Reset memory').last;
      expect(find.text('Reset memory'), findsNWidgets(2));
      expect(tester.getSize(find.byType(TextButton).last).height,
          greaterThanOrEqualTo(48));
      await tester.tap(reset);
      await tester.pumpAndSettle();
      expect(
          find.descendant(
              of: find.byType(AlertDialog),
              matching: find.text('download.example:443')),
          findsOneWidget);
      expect(cleared, isEmpty);
      await tester.tap(find.byKey(const Key('routing-win-confirm-reset')));
      await tester.pump();
      expect(cleared.map((target) => target.value), ['download.example']);
      receipt.complete(outcome);
      await tester.pumpAndSettle();
      expect(
          find.text('Reset memory'), findsNWidgets(outcome.confirmed ? 1 : 2));
      expect(find.text(outcome.message(false)), findsWidgets);
    });
  }

  test('insights require the current source and a matching learned selection',
      () {
    const now = 100000;
    final response = _observed(now);
    final grants = _grants();
    List<FastestRouteObservationKind> kinds(
            {String owner = _owner, String network = _network, int at = now}) =>
        latestFastestRouteInsights(
          EnhancementTargetCachePage(response,
              target: null, limit: 16, receivedUnixMs: now),
          grants,
          owner: owner,
          artifact: _artifact,
          network: network,
          now: at,
        ).map((row) => row.observation.kind).toList();
    const verified = [
      FastestRouteObservationKind.tlsHello,
      FastestRouteObservationKind.learned
    ];
    expect(kinds(), verified);
    final race = response.entries.first;
    race.paths.add(race.paths.single.deepCopy()..level = 'tls_hello');
    expect(kinds(), verified);
    race.paths.clear();
    expect(kinds(), verified);
    expect(kinds(owner: 'old'), isEmpty);
    expect(kinds(network: 'old'), isEmpty);
    expect(kinds(at: now + 30000), isEmpty);
    final observed = response.entries.last.transfer.adoptions.single;
    final conflict = observed.deepCopy()
      ..attemptId = race.lastTlsHelloRace.winnerAttemptId;
    race.ensureTransfer().adoptions.add(conflict);
    expect(kinds(), [FastestRouteObservationKind.learned]);
    conflict
      ..candidateIdentity = 'primary'
      ..selection.actualAttemptLane = 'tls_hello_race'
      ..stage = 'adapter_error';
    expect(kinds(), [FastestRouteObservationKind.learned]);
    race.clearTransfer();
    observed.stage = 'adapter_return';
    expect(kinds(), [FastestRouteObservationKind.tlsHello]);
    observed
      ..stage = 'transport_closed'
      ..clearDownloadBytes();
    expect(kinds(), [FastestRouteObservationKind.tlsHello]);
    observed
      ..downloadBytes = Int64(400)
      ..selection.rankBasis = 'transfer_consistency_preferred';
    expect(kinds(), verified);
    final selected = response.entries.last.transfer.adoptions.single.selection;
    selected.rankBasis = 'highest_weighted_score';
    expect(kinds(), [FastestRouteObservationKind.tlsHello]);
    selected.rankBasis = 'target_transfer_preferred';
    selected.selectedCandidateIdentity = 'another-exit';
    expect(kinds(), [FastestRouteObservationKind.tlsHello]);
    grants.slots.single.desiredState = 'revoked';
    expect(kinds(), isEmpty);
  });

  testWidgets(
      'grant revocation clears insights while the cache read is pending',
      (tester) async {
    final grants = _Observations(hasObservations: true);
    final cache = _Cache(grants);
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          home: Scaffold(
              body: OrdinaryTrafficEntry(
        client: grants,
        cache: cache,
        profileId: _profile,
        configurationRevision: _revision,
        connected: true,
        owner: _owner,
        artifact: _artifact,
        network: _network,
        onInspectTarget: (_) {},
        onOpen: () async {},
      ))),
    ));
    await tester.pumpAndSettle();
    final insights = find.byType(FastestRouteInsightsCard);
    expect(insights, findsOneWidget);

    final desired = _grants();
    final other = desired.slots.single.deepCopy()
      ..record.identitySha256 = 'other';
    desired.slots.single.desiredState = 'revoked';
    desired.slots.add(other);
    grants.desired = desired;
    final response = Completer<EnhancementTargetCachePage>();
    cache.pending = response.future;
    await tester.pump(const Duration(seconds: 20));
    await tester.pump();
    expect(insights, findsNothing);
    response.complete(grants.recent());
    await tester.pumpAndSettle();
    expect(insights, findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'expired cache pages cannot add wins, and revocation retires session history',
      (tester) async {
    final now = DateTime.now().millisecondsSinceEpoch;
    final grants = _Observations(hasObservations: true);
    final cache = _Cache(grants);
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          home: Scaffold(
              body: OrdinaryTrafficEntry(
        client: grants,
        cache: cache,
        profileId: _profile,
        configurationRevision: _revision,
        connected: true,
        owner: _owner,
        artifact: _artifact,
        network: _network,
        onOpen: () async {},
        onInspectTarget: (_) {},
      ))),
    ));
    await tester.pumpAndSettle();
    expect(find.text('tls.example:443'), findsOneWidget);
    final stale = _observed(now - enhancementCacheSnapshotTtlMs - 10000);
    stale.entries.first.target.value = 'unverified.example';
    final advanced = _grants()
      ..ensureSourceStateVersion().generation = Int64(2);
    advanced.slots.add(advanced.slots.single.deepCopy()
      ..record.identitySha256 = 'another-grant');
    grants.desired = advanced;
    cache.pending = Future.value(EnhancementTargetCachePage(stale,
        target: null, limit: 8, receivedUnixMs: now));
    await tester.pump(const Duration(seconds: 20));
    await tester.pumpAndSettle();
    expect(find.text('tls.example:443'), findsOneWidget);
    expect(find.text('unverified.example:443'), findsNothing);
    grants.desired = _grants()..slots.single.desiredState = 'revoked';
    await tester.pump(const Duration(seconds: 20));
    await tester.pumpAndSettle();
    expect(find.byType(FastestRouteInsightsCard), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'Home expands the eight newest distinct attempts and resets the confirmed destination',
      (tester) async {
    final now = DateTime.now().millisecondsSinceEpoch;
    final response = _observed(now);
    final race = response.entries.first;
    final learned = response.entries.last;
    learned.source.originalAdapter = 'DIRECT';
    learned.transfer.paths.single.upperBytesPerSecond = Int64(8000000);
    final earlier = learned.deepCopy()..id = 'earlier-stage';
    earlier.transfer.adoptions.single
      ..stage = 'adapter_return'
      ..observedAtUnixMs = Int64(now - 150);
    response.entries.add(earlier);
    for (var i = 1; i <= 9; i++) {
      final item = race.deepCopy()..id = 'observation-$i';
      item.target.value = 'race-$i.example';
      item.source.originalAdapter = 'Exit-$i';
      item.lastTlsHelloRace
        ..winnerAttemptId = 'attempt-$i'
        ..observedAtUnixMs = Int64(now - 110 - i);
      response.entries.add(item);
    }
    response.entries.add(race.deepCopy()..id = 'duplicate');
    final cachePage = EnhancementTargetCachePage(response,
        target: null, limit: 16, receivedUnixMs: now);
    final grants = _Observations(hasObservations: true);
    final entries = [...response.entries.where((e) => e != learned), learned];
    EnhancementTargetCachePage page(int offset, bool last) {
      final part = response.deepCopy()
        ..offset = offset
        ..totalEntries = entries.length
        ..nextOffset = last ? entries.length : 8
        ..nextPageToken = last ? '' : 'continuation'
        ..complete = last;
      part.entries
        ..clear()
        ..addAll(entries.skip(offset).take(8));
      return EnhancementTargetCachePage(part,
          target: null, limit: 8, receivedUnixMs: now);
    }

    final cache = _Cache(grants)
      ..pending = Future.value(page(0, false))
      ..continuation = page(8, true);
    final rows = latestFastestRouteInsights(cachePage, _grants(),
        owner: _owner, artifact: _artifact, network: _network, now: now);
    expect(rows.map((row) => row.observation.target.value), [
      'tls.example',
      'download.example',
      for (var i = 1; i <= 6; i++) 'race-$i.example',
    ]);
    final cleared = <TargetIdentityView>[];
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          home: Scaffold(
              body: ListView(children: [
        OrdinaryTrafficEntry(
            client: grants,
            cache: cache,
            profileId: _profile,
            configurationRevision: _revision,
            connected: true,
            owner: _owner,
            artifact: _artifact,
            network: _network,
            onOpen: () async {},
            onInspectTarget: (_) {},
            onClearTargetMemory: (target) async {
              cleared.add(target);
              return TargetMemoryClearOutcome.cleared;
            }),
      ]))),
    ));
    await tester.pumpAndSettle();
    expect(cache.continuationsRead, 1);
    expect(find.text('race-1.example:443'), findsNothing);
    final link = find.text('View 8 recent decisions ›');
    await tester.ensureVisible(link);
    await tester.tap(link);
    await tester.pumpAndSettle();
    final sheet = find.byType(BottomSheet);
    Finder inside(Finder f) => find.descendant(of: sheet, matching: f);
    expect(
        inside(find.text('Peak measured download: 64.0 Mbps')), findsOneWidget);
    expect(inside(find.text('Direct → Edge Japan')), findsOneWidget);
    expect(inside(find.text('Cold-start race')), findsWidgets);
    expect(inside(find.text('Transfer history')), findsOneWidget);
    expect(inside(find.textContaining('18.30 ms')), findsWidgets);
    final list = inside(find.byType(Scrollable)).last;
    final lastTarget = inside(find.text('race-6.example:443'));
    await tester.scrollUntilVisible(lastTarget, 250, scrollable: list);
    final row =
        find.ancestor(of: lastTarget, matching: find.byType(Column)).first;
    final reset =
        find.descendant(of: row, matching: find.text('Clear target memory'));
    await tester.ensureVisible(reset);
    await tester.pumpAndSettle();
    expect(reset.hitTestable(), findsOneWidget);
    await tester.tap(reset);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(cleared, isEmpty);
    await tester.tap(reset);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('routing-win-confirm-reset')));
    await tester.pumpAndSettle();
    expect(cleared.single.value, 'race-6.example');
    expect(cleared.single.port, 443);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'current cache wins appear in Home with exact destination actions ${language.name}',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(360, 640);
      addTearDown(tester.view.reset);
      final opened = <TargetIdentityView>[];
      Future<void> show(
          {required bool hasObservations, bool connected = true}) async {
        final observations = _Observations(hasObservations: hasObservations);
        await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            theme: NetPilotTheme.data(),
            builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context)
                    .copyWith(textScaler: const TextScaler.linear(1.3)),
                child: child!),
            home: Scaffold(
                body: ListView(padding: const EdgeInsets.all(16), children: [
              OrdinaryTrafficEntry(
                client: observations,
                cache: _Cache(observations),
                profileId: _profile,
                configurationRevision: _revision,
                connected: connected,
                owner: _owner,
                artifact: _artifact,
                network: _network,
                onInspectTarget: opened.add,
                onOpen: () async {},
              ),
            ])),
          ),
        ));
        await tester.pumpAndSettle();
      }

      await show(hasObservations: false);
      expect(find.byType(FastestRouteInsightsCard), findsNothing);
      await show(hasObservations: true);
      final zh = language == AppLanguage.zh;
      expect(
          find.text(zh ? '近期选路结果' : 'Recent route decisions'), findsOneWidget);
      expect(find.text('tls.example:443'), findsOneWidget);
      expect(find.textContaining(zh ? 'TLS 握手响应' : 'TLS ClientHello'),
          findsOneWidget);
      expect(find.textContaining('18.30 ms'), findsOneWidget);
      expect(find.textContaining(zh ? '直连' : 'Direct'), findsOneWidget);
      expect(find.text('download.example:443'), findsOneWidget);
      expect(find.textContaining(zh ? 'Edge Japan (代理)' : 'Edge Japan (Proxy)'),
          findsOneWidget);
      expect(find.textContaining('40.0 Mbps'), findsOneWidget);
      final buttons = find.widgetWithText(
          TextButton, zh ? '查看目标详情' : 'Inspect destination');
      expect(buttons, findsNWidgets(2));
      for (final button in [buttons.first, buttons.last]) {
        await tester.ensureVisible(button);
        expect(tester.getSize(button).height, greaterThanOrEqualTo(48));
        await tester.tap(button);
      }
      expect(
          opened.map((target) => (target.value, target.port, target.protocol)),
          [
            ('tls.example', 443, 'tcp'),
            ('download.example', 443, 'tcp'),
          ]);
      expect(tester.takeException(), isNull);
      await show(hasObservations: true, connected: false);
      expect(find.byType(FastestRouteInsightsCard), findsNothing);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
}
