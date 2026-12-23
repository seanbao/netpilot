import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/home/home_network_inspector.dart';
import 'package:netpilot/home/home_network_scene.dart';
import 'package:netpilot/home/home_route_outcome.dart';
import 'package:netpilot/home/home_route_review.dart';

import 'home_traffic_overview_test.dart' show trafficOwner, trafficSnapshot;
import 'support/product_test_fonts.dart';

RuntimeRouteReview? _review(String basis, String detail,
        {String network = 'tcp',
        int count = 4,
        int gap = 0,
        int hello = 0,
        bool raced = false}) =>
    RuntimeRouteReview.read(
        network: network,
        basis: basis,
        count: count,
        directCandidate: true,
        directRaced: raced,
        serverHelloUs: hello,
        selectionDetail: detail,
        priorDeliveryGapMs: gap);

RuntimeConfigView reviewSnapshot() {
  final owner = trafficOwner('4');
  RuntimeRouteDecisionView decision(String basis, String detail,
          {int gap = 0,
          int hello = 0,
          bool raced = false,
          RuntimeRouteChangeReason reason =
              RuntimeRouteChangeReason.unknown}) =>
      RuntimeRouteDecisionView(
          originalAdapter: 'Default',
          reason: reason,
          review: _review(basis, detail, gap: gap, hello: hello, raced: raced));
  return trafficSnapshot(
      owner,
      [
        for (int i = 0; i < 10; i++)
          (
            host: 'service-$i.example',
            exit: i.isEven ? 'DIRECT' : 'Relay',
            sent: 820,
            received: i == 6 ? 0 : 1310,
            concern: false,
            probe: false
          ),
      ],
      routeSource: RuntimeRouteSource.yaml,
      kept: {
        'service-0.example':
            decision('tls_race', '', hello: 34100, raced: true),
        'service-1.example':
            decision('tls_race', '', hello: 68000, raced: true),
        'service-3.example': decision('tls_race', '', hello: 2000),
        'service-5.example': decision('ranked', 'history', gap: 422),
        'service-9.example': decision('original', 'learning'),
      },
      rerouted: {
        'service-2.example':
            decision('tls_race', '', hello: 35900, raced: true),
        'service-4.example': decision('ranked', 'recent', gap: 838),
        'service-6.example': decision('exploration', 'early_review',
            reason: RuntimeRouteChangeReason.trial),
        'service-7.example':
            decision('fallback', '', reason: RuntimeRouteChangeReason.fallback),
        'service-8.example': decision('exploration', 'service',
            reason: RuntimeRouteChangeReason.trial),
      });
}

List<HomeNetworkConnection> reviewLines() {
  return HomeNetworkScene.build(
          snapshot: reviewSnapshot(),
          owner: trafficOwner("4"),
          nowSeconds: 1000)
      .connections;
}

RuntimeConfigView pacedSnapshot({int observedAt = 999}) {
  const kept = {
    'api.example': ('original', 'batch_wait'),
    'images.example': ('ranked', 'cost_guard'),
    'sync.example': ('original', 'history_paused'),
    'text.example': ('original', 'history_context'),
    'events.example': ('original', 'history_expired'),
    'parts.example': ('stable', 'segments'),
    'news.example': ('ranked', 'interactive'),
    'start.example': ('original', 'cold'),
  };
  return trafficSnapshot(
      trafficOwner('4'),
      [
        for (final name in [
          ...kept.keys,
          'files.example',
          'app.example',
          'media.example'
        ])
          (
            host: name,
            exit: kept.containsKey(name) ? 'Relay' : 'DIRECT',
            sent: 650,
            received: name == 'api.example' ? 0 : 1800,
            concern: false,
            probe: false
          ),
      ],
      observedAt: observedAt,
      routeSource: RuntimeRouteSource.yaml,
      kept: {
        for (final e in kept.entries)
          e.key: RuntimeRouteDecisionView(
              originalAdapter: 'Relay',
              review: _review(e.value.$1, e.value.$2)),
      },
      rerouted: {
        'files.example': RuntimeRouteDecisionView(
            originalAdapter: 'Relay',
            review: _review('ranked', 'short_pair', gap: 380)),
        'app.example': RuntimeRouteDecisionView(
            originalAdapter: 'Relay',
            review: _review('tls_race', '', raced: true, hello: 25000)),
        'media.example': RuntimeRouteDecisionView(
            originalAdapter: 'Relay',
            reason: RuntimeRouteChangeReason.fallback,
            review: _review('fallback', '')),
      });
}

void main() {
  setUpAll(loadProductTestFonts);
  test('replay preserves bounded reasons and same-id updates', () {
    for (final c in [
      ('tcp', 'ranked', 'history', 190, true),
      ('tcp', 'ranked', 'short_pair', 180, true),
      ('tcp', 'original', 'batch_wait', 160, true),
      ('tcp', 'ranked', 'cost_guard', 712, true),
      ('tcp', 'fallback', 'batch_wait', 120, false),
      ('tcp', 'original', 'segments', 0, false),
      ('tcp', 'stable', 'segments', 0, true),
      ('tcp', 'ranked', 'interactive', 0, true),
      ('tcp', 'original', 'history_context', 0, true),
      ('tcp', 'original', 'history_expired', 0, true),
      ('tcp', 'original', 'history_paused', 0, true),
      ('udp', 'ranked', 'short_pair', 70, false),
      ('udp', 'original', 'batch_wait', 70, false),
      ('TCP', 'ranked', 'recent', 421, true),
      ('tcp', 'exploration', 'service', 908, true),
      ('tcp', 'ranked', 'service', 903, false),
      ('tcp', 'fallback', 'history', 35, false),
      ('udp', 'exploration', 'quic_trial', 200, true),
      ('udp', 'ranked', 'quic_comparison', 90, true),
      ('tcp', 'exploration', 'quic_recovery', 50, false),
      ('udp', 'original', 'cold', 8, true),
      ('udp', 'original', 'datagram', 0, true),
      ('tcp', 'original', 'private detail', 120, false),
      ('tcp', 'original', '', 0, false),
    ]) {
      final (net, basis, detail, gap, valid) = c;
      final v = _review(basis, detail, network: net, gap: gap)!;
      expect(v.detail?.wire, valid ? detail : null);
      expect(
          v.priorDeliveryGapMs,
          valid &&
                  (detail == 'history' ||
                      detail == 'recent' ||
                      detail == 'short_pair')
              ? gap
              : 0);
      expect(v, _review(basis, detail, network: net, gap: gap));
      if (valid) expect(v, isNot(_review(basis, '', network: net)));
    }
    expect(_review('ranked', 'history', gap: 30001)!.priorDeliveryGapMs, 0);
    expect(_review('ranked', 'history', count: 1, gap: 932)!.detail, isNull);
    expect(_review('ranked', 'history', gap: 100),
        isNot(_review('ranked', 'history', gap: 101)));
  });
  test('only observed direct races count, even when a trial changed the exit',
      () {
    final lines = reviewLines();
    final stats = HomeRouteReviewStats([...lines, ...lines.reversed]);
    expect(lines.length, 10);
    expect((stats.direct, stats.proxy, stats.trials, stats.fallbacks),
        (2, 1, 2, 1));
    expect(stats.total, 8);
    expect((stats.adopted, stats.adoptedDirect, stats.adoptedProxy), (2, 2, 0));
    expect((stats.adoptedSamples, stats.adoptedGapMs), (1, 838));
    final twice = HomeRouteReviewStats([...lines, ...lines]);
    expect((twice.adopted, twice.adoptedSamples), (2, 1));
    final observed = HomeRouteReviewStats(lines.where(
        (line) => line.observation.routeSource == RuntimeRouteSource.yaml));
    expect(observed.adopted, 0);
    expect(observed.adoptedGapMs, isNull);
    expect(stats.histories, 2);
    expect(stats.handshakeMs, 35.9);
    expect(stats.gapMs, 630);
    expect(stats.fallbackReplies, 1);
    expect(stats.trialReplies, 1);
    for (final line in lines) {
      final reason = line.observation.routeDecision?.reason;
      if (reason == RuntimeRouteChangeReason.trial) {
        expect(HomeRouteOutcome.of(line.observation), HomeRouteOutcome.trial);
      }
      if (reason == RuntimeRouteChangeReason.fallback) {
        expect(
            HomeRouteOutcome.of(line.observation), HomeRouteOutcome.fallback);
      }
    }
  });
  test('deferral is not a trial and a reply is not counted twice', () {
    final lines = HomeNetworkScene.build(
            snapshot: pacedSnapshot(),
            owner: trafficOwner('4'),
            nowSeconds: 1000)
        .connections;
    final s = HomeRouteReviewStats([...lines, ...lines]);
    expect((s.visible, s.deferred, s.paced, s.guarded, s.deferredReplies),
        (11, 2, 1, 1, 1));
    expect((s.historyHeld, s.segments, s.interactive, s.firstPairs, s.trials),
        (3, 1, 1, 1, 0));
    expect((s.races, s.fallbackReplies, s.gapMs), (1, 1, 380));
    expect(HomeRouteReviewStats(const []).contextNote(true), isNull);
    expect(
        HomeRouteReviewStats(
                lines.where((l) => l.observation.host == 'start.example'))
            .contextNote(true),
        contains('等待更多样本'));
    expect(
        lines.where((l) =>
            HomeRouteOutcome.of(l.observation) == HomeRouteOutcome.deferred),
        hasLength(2));
  });
  for (final (w, h, scale, lang, dark) in [
    (320, 520, 1.55, AppLanguage.zh, false),
    (390, 844, 1.0, AppLanguage.zh, false),
    (602, 852, 1.0, AppLanguage.zh, true),
    (852, 602, 1.2, AppLanguage.en, false),
    (320, 480, 1.65, AppLanguage.en, true),
  ]) {
    testWidgets('measured choices $w x $h, ${lang.name}, $scale, dark=$dark',
        (tester) async {
      tester.view.physicalSize = Size(w.toDouble(), h.toDouble());
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final lines = HomeNetworkScene.build(
              snapshot: pacedSnapshot(),
              owner: trafficOwner('4'),
              nowSeconds: 1000)
          .connections;
      await tester.pumpWidget(AppStringsScope(
          language: lang,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            theme: dark ? ThemeData.dark() : NetPilotTheme.data(),
            home: Scaffold(
              body: Builder(
                  builder: (context) => MediaQuery(
                      data: MediaQuery.of(context)
                          .copyWith(textScaler: TextScaler.linear(scale)),
                      child: ListView(
                          padding: const EdgeInsets.all(12),
                          children: [
                            HomeRouteReviewSummary(lines: lines),
                            HomeRouteOutcomeFilters(
                                counts: const {
                                  HomeRouteOutcome.deferred: 2,
                                  HomeRouteOutcome.kept: 5
                                },
                                selected: HomeRouteOutcome.deferred,
                                onChanged: (_) {}),
                            const HomeRouteOutcomeBadge(
                                outcome: HomeRouteOutcome.deferred,
                                detail: 'Pending eligibility'),
                          ]))),
            ),
          )));
      await tester.pumpAndSettle();
      final panel = find.byKey(const Key('route-review-summary'));
      final block = find.byKey(const Key('route-deferred'));
      expect(block, findsNothing);
      await tester.tap(panel);
      await tester.pumpAndSettle();
      expect(block, findsOneWidget);
      expect(find.descendant(of: block, matching: find.text('1 / 2')),
          findsOneWidget);
      expect(find.text('380 ms'), findsOneWidget);
      await tester.ensureVisible(find.text('380 ms'));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
    });
  }
  for (final (width, height, lang, scale) in [
    (320, 670, AppLanguage.zh, 1.3),
    (390, 850, AppLanguage.zh, 1.0),
    (852, 602, AppLanguage.zh, 1.0),
    (602, 852, AppLanguage.en, 1.0),
    (320, 480, AppLanguage.en, 1.6),
  ]) {
    testWidgets('review ${lang.name} $width x $height at $scale',
        (tester) async {
      tester.view.physicalSize = Size(width.toDouble(), height.toDouble());
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final lines = reviewLines();
      final historical = lines.firstWhere((l) =>
          l.observation.routeDecision?.review?.priorDeliveryGapMs == 838);
      final zh = lang == AppLanguage.zh;
      await tester.pumpWidget(AppStringsScope(
          language: lang,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: scale > 1.4 ? ThemeData.dark() : NetPilotTheme.data(),
              home: Scaffold(
                  body: Builder(
                      builder: (context) => MediaQuery(
                          data: MediaQuery.of(context)
                              .copyWith(textScaler: TextScaler.linear(scale)),
                          child: ListView(
                              padding: const EdgeInsets.all(14),
                              children: [
                                HomeRouteReviewSummary(lines: lines),
                                Text(homeSelectionEvidence(
                                    context, historical)!),
                              ])))))));
      await tester.pumpAndSettle();
      final panel = find.byKey(const Key('route-review-summary'));
      expect(find.text(zh ? '直连先响应 2' : 'Direct first 2'), findsOneWidget);
      expect(find.byKey(const Key('route-adopted-evidence')), findsOneWidget);
      expect(
          find.descendant(
              of: find.byKey(const Key('route-adopted')),
              matching: find.text(zh ? '改走直连 2' : 'To direct 2')),
          findsOneWidget);
      expect(find.textContaining('838 ms'), findsNWidgets(2));
      await tester.tap(panel);
      await tester.pumpAndSettle();
      expect(find.text('630 ms'), findsOneWidget);
      expect(find.text('35.9 ms'), findsOneWidget);
      expect(find.text('1 / 2'), findsOneWidget);
      expect(find.text('1 / 1'), findsOneWidget);
      expect(tester.takeException(), isNull);
      await tester.ensureVisible(find.text('1 / 1'));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
    });
  }
}
