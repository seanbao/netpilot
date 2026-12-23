import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_diagnosis.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/home/home_network_inspector.dart';
import 'package:netpilot/home/home_network_scene.dart';
import 'package:netpilot/home/home_route_evidence.dart';
import 'package:netpilot/home/home_route_outcome.dart';
import 'package:netpilot/home/home_route_review.dart';

import 'home_traffic_overview_test.dart' show trafficOwner, trafficSnapshot;
import 'support/product_test_fonts.dart';
import 'support/route_review_capture.dart';

RuntimeRouteReview? _review(String basis, String detail,
        {String skip = '',
        int gap = 0,
        String network = 'tcp',
        int count = 2,
        bool direct = true}) =>
    RuntimeRouteReview.read(
        network: network,
        basis: basis,
        count: count,
        directCandidate: direct,
        directRaced: basis == 'tls_race',
        serverHelloUs: basis == 'tls_race' ? 12000 : 0,
        selectionDetail: detail,
        priorDeliveryGapMs: gap,
        tlsRaceSkip: skip);

List<HomeNetworkConnection> _cases() {
  final owner = trafficOwner('8');
  final decisions = {
    'live': _review('tls_race', ''),
    'ready': _review('ranked', 'tcp_connect_race', skip: 'non_tls', gap: 500),
    'past': _review('ranked', 'short_pair', gap: 137),
    'hint': _review('ranked', 'history'),
    'trial': _review('exploration', 'service'),
    'backup': _review('fallback', ''),
    'fixed': _review('fixed', ''),
    'single': _review('only_eligible', '', count: 1),
  };
  final snapshot = trafficSnapshot(owner, [
    for (final name in decisions.keys)
      (
        host: '$name.test',
        exit: 'DIRECT',
        sent: 20,
        received: name == 'hint' ? 0 : 8192,
        concern: false,
        probe: false
      )
  ], rerouted: {
    for (final e in decisions.entries)
      '${e.key}.test': RuntimeRouteDecisionView(
          originalAdapter: 'Group', originalLeaf: 'Relay', review: e.value)
  });
  return HomeNetworkScene.build(
          snapshot: snapshot, owner: owner, nowSeconds: 1000)
      .connections;
}

void main() {
  setUpAll(loadProductTestFonts);
  test('TCP setup races need a compatible direct non-TLS receipt', () {
    for (final (network, basis, skip, count, direct, valid) in [
      ('tcp', 'ranked', 'non_tls', 2, true, true),
      ('udp', 'ranked', 'non_tls', 2, true, false),
      ('tcp', 'ranked', 'non_tls', 1, true, false),
      ('tcp', 'ranked', 'non_tls', 2, false, false),
      ('tcp', 'ranked', '', 2, true, false),
      ('tcp', 'ranked', 'primary_ready', 2, true, false),
      ('tcp', 'tls_race', 'non_tls', 2, true, false),
      ('tcp', 'fixed', 'non_tls', 2, true, false),
    ]) {
      final review = _review(basis, 'tcp_connect_race',
          network: network,
          skip: skip,
          count: count,
          direct: direct,
          gap: 696)!;
      expect(
          review.detail, valid ? RuntimeSelectionDetail.tcpConnectRace : null);
      expect(review.priorDeliveryGapMs, 0);
    }
  });
  test('a change with a reply is not necessarily a measured improvement', () {
    final lines = _cases();
    final s = HomeRouteReviewStats([...lines, ...lines]);
    expect((s.adopted, s.adoptedReplies, s.adoptedSamples), (4, 3, 1));
    expect(s.adoptionEvidence, {
      RouteEvidenceKind.tls: 1,
      RouteEvidenceKind.tcp: 1,
      RouteEvidenceKind.paired: 1,
      RouteEvidenceKind.reference: 1,
    });
    expect((s.trials, s.fallbacks, s.single), (1, 1, 2));
    expect((s.tcpRaces, s.directParticipation, s.races), (1, 1, 1));
    expect(s.adoptedGapMs, 137);
    for (final l in lines.where((l) =>
        l.observation.routeDecision!.review!.basis ==
        RuntimeSelectionBasis.fixed)) {
      expect(HomeRouteOutcome.of(l.observation), HomeRouteOutcome.single);
    }
  });
  for (final (w, h, language, scale, dark) in [
    (320, 555, AppLanguage.en, 1.6, true),
    (390, 780, AppLanguage.zh, 1.0, false),
    (602, 852, AppLanguage.zh, 1.2, true),
    (852, 602, AppLanguage.en, 1.0, false),
  ]) {
    testWidgets('explain the scope of timing evidence at $w x $h', (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = Size(w.toDouble(), h.toDouble());
      addTearDown(t.view.reset);
      final zh = language == AppLanguage.zh;
      final lines = _cases();
      final current = ValueNotifier('past.test');
      addTearDown(current.dispose);
      await t.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: dark ? ThemeData.dark() : NetPilotTheme.data(),
              home: Builder(
                  builder: (context) => MediaQuery(
                      data: MediaQuery.of(context)
                          .copyWith(textScaler: TextScaler.linear(scale)),
                      child: RepaintBoundary(
                          key: routeReviewBoundary,
                          child: Scaffold(
                              body: SingleChildScrollView(
                                  padding: const EdgeInsets.all(14),
                                  child: Column(
                                      crossAxisAlignment:
                                          CrossAxisAlignment.stretch,
                                      children: [
                                        ValueListenableBuilder(
                                            valueListenable: current,
                                            builder: (context, name, _) {
                                              final row = lines.firstWhere(
                                                  (l) =>
                                                      l.observation.host ==
                                                      name);
                                              return TargetDiagnosisCard(
                                                  outcome: Text(zh
                                                      ? '双向收发'
                                                      : 'Two-way traffic'),
                                                  exitPath:
                                                      zh ? '直连' : 'Direct',
                                                  routeEvidence: HomeRouteEvidence(
                                                      key: ValueKey(row.id),
                                                      line: row,
                                                      description:
                                                          homeSelectionEvidence(
                                                              context, row)!));
                                            }),
                                        HomeRouteReviewSummary(lines: lines),
                                      ])))))))));
      await t.pumpAndSettle();
      final toggle = find.byKey(const Key('route-evidence-toggle'));
      final note = find.byKey(const Key('route-evidence-limit'));
      expect(note, findsNothing);
      await t.tap(toggle);
      await t.pumpAndSettle();
      expect(note, findsOneWidget);
      expect(find.textContaining(zh ? '本次节省时间' : 'Time saved'), findsOneWidget);
      expect(
          find.descendant(of: toggle, matching: find.textContaining('137 ms')),
          findsOneWidget);
      await captureRouteReview(t, 'proof-$w');
      current.value = 'hint.test';
      await t.pumpAndSettle();
      expect(note, findsNothing);
      await t.tap(toggle);
      await t.pumpAndSettle();
      expect(
          find.descendant(of: toggle, matching: find.textContaining('137 ms')),
          findsNothing);
      expect(
          find.textContaining(zh ? '没有两条线路' : 'No timing gap'), findsOneWidget);
      await t.tap(toggle);
      await t.pumpAndSettle();
      final summary = find.byKey(const Key('route-review-summary'));
      await t.ensureVisible(summary);
      await t.pumpAndSettle();
      await t.tapAt(t.getTopLeft(summary) + const Offset(40, 24));
      await t.pumpAndSettle();
      final coverage = find.byKey(const Key('route-adoption-coverage'));
      expect(coverage, findsOneWidget);
      expect(t.widget<Text>(coverage).data, contains('3/4'));
      await t.ensureVisible(coverage);
      await t.pumpAndSettle();
      expect(t.takeException(), isNull);
    });
  }
}
