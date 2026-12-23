import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/live_connection_telemetry.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/home/home_network_scene.dart';
import 'package:netpilot/home/home_route_review.dart';
import 'package:netpilot/home/home_route_trail.dart';

import 'home_traffic_overview_test.dart' show trafficOwner;
import 'support/product_test_fonts.dart';
import 'support/route_review_capture.dart';
import 'support/target_evidence_fixtures.dart';

List<HomeNetworkConnection> _sample() {
  final owner = trafficOwner('4');
  final provenance = RuntimeEvidenceProvenanceView(
      profileId: owner.profileId,
      tunnelSession: owner.session,
      tunnelArtifact: owner.artifact,
      producerOpaqueId: 'rm1:${'d' * 32}',
      producerGeneration: 1,
      producerKind: 'connection_monitor');
  RuntimeObservationView row(int t, String exit, String basis, String detail,
      {String? host,
      String skip = '',
      int port = 443,
      bool raced = false,
      bool kept = false,
      String network = 'tcp'}) {
    return RuntimeObservationView(
        id: 'id-$t-$exit',
        profileId: owner.profileId,
        state: 'active',
        network: network,
        host: host ?? 'news.example',
        destination: '${host ?? "news.example"}:$port',
        rule: 'MATCH',
        outbound: exit,
        outboundType: exit == 'DIRECT' ? 'direct' : 'proxy',
        chain: [exit],
        uploadBytes: 146,
        downloadBytes: 3230,
        createdAt: t,
        observedAt: t == 986 ? 1000 : t,
        closedAt: 0,
        suspect: false,
        reason: '',
        routeSource:
            kept ? RuntimeRouteSource.yaml : RuntimeRouteSource.netpilot,
        routeDecision: RuntimeRouteDecisionView(
            originalAdapter: 'Daily',
            grantSha256: kept ? '' : 'sha256:${'a' * 64}',
            review: RuntimeRouteReview.read(
                network: network,
                basis: basis,
                count: 5,
                directCandidate: true,
                directRaced: raced,
                serverHelloUs: basis == 'tls_race' ? 17200 : 0,
                selectionDetail: detail,
                tlsRaceSkip: skip,
                priorDeliveryGapMs: 350)),
        provenance: provenance);
  }

  final snapshot = RuntimeConfigView(
      profileId: owner.profileId,
      stateVersion: targetFixtureVersion,
      runtimePolicy: RuntimePolicyView.fromJson(const {}),
      availablePaths: const [],
      ruleOverlays: const [],
      decisionCache: const [],
      observationTotal: 8,
      metricSamples: const [],
      metricSampleTotal: 0,
      observations: [
        row(986, 'A', 'original', 'cold', kept: true, skip: 'primary_ready'),
        row(987, 'DIRECT', 'exploration', 'discovery', skip: 'serial_plan'),
        row(988, 'DIRECT', 'exploration', 'confirmation', skip: 'serial_plan'),
        row(989, 'DIRECT', 'ranked', 'recent', skip: 'measured_lead'),
        row(989, 'B', 'ranked', 'segments'),
        row(990, 'A', 'tls_race', '', raced: true, port: 8443, kept: true),
        row(991, 'DIRECT', 'ranked', 'quic_comparison', network: 'udp'),
        row(992, 'B', 'tls_race', '', host: 'another.example'),
      ]);
  return HomeNetworkScene.build(
          snapshot: snapshot, owner: owner, nowSeconds: 1000)
      .connections;
}

void main() {
  setUpAll(loadProductTestFonts);
  test(
      'candidate, participation, actual direction and past gap remain distinct',
      () {
    final rows = _sample();
    final stats = HomeRouteReviewStats([...rows, ...rows.reversed]);
    expect((
      stats.visible,
      stats.directEligible,
      stats.directParticipation,
      stats.proxy,
      stats.relayRaces
    ), (
      8,
      7,
      1,
      1,
      1
    ));
    expect((
      stats.gapSamples,
      stats.gapMs,
      stats.skipped,
      stats.cold,
      stats.checkingAgain
    ), (
      1,
      350,
      4,
      1,
      1
    ));
    expect((stats.trials, stats.histories, stats.delivery), (2, 1, 3));
    expect(stats.skips[RuntimeTlsRaceSkip.serialPlan], 2);
  });
  test('trail uses starts on one target, one producer and the selected app',
      () {
    final rows = _sample();
    final selected = rows.firstWhere((x) => x.observation.createdAt == 987);
    final a = HomeRouteTrail(selected: selected, matches: [...rows, ...rows]);
    expect(a.entries.map((r) => r.observation.createdAt),
        [989, 989, 988, 987, 986]);
    expect(
        HomeRouteTrail(
                selected: selected,
                matches: rows.where((r) => r != selected).toList())
            .entries,
        isEmpty);
    final b = HomeRouteTrail(
        selected: selected,
        matches: rows,
        telemetry: LiveConnectionTelemetrySnapshot(
            producerEpoch: 'rm1:${'d' * 32}:1',
            capturedMs: 1000000,
            owners: {
              for (final r in rows)
                r.observation.id: (
                  uid: r.observation.createdAt > 987 ? 2 : 1,
                  packageName: 'test.example',
                  label: 'App'
                )
            }));
    expect(b.entries.map((r) => r.observation.createdAt), [987, 986]);
  });
  for (final (w, h, lang, dark, scale) in [
    (320, 570, AppLanguage.en, true, 1.6),
    (390, 844, AppLanguage.zh, false, 1.0),
    (640, 842, AppLanguage.zh, true, 1.2),
    (852, 604, AppLanguage.en, false, 1.0),
  ]) {
    testWidgets('route evidence and bounded timeline $w x $h', (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = Size(w.toDouble(), h.toDouble());
      addTearDown(t.view.reset);
      final rows = _sample();
      final selected = rows.firstWhere((x) => x.observation.createdAt == 987);
      final zh = lang == AppLanguage.zh;
      await t.pumpWidget(AppStringsScope(
          language: lang,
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
                                        HomeRouteReviewSummary(lines: rows),
                                        HomeRouteTrail(
                                            selected: selected, matches: rows),
                                      ])))))))));
      await t.pumpAndSettle();
      expect(
          find.textContaining(zh ? '可选直连 7' : 'eligible on 7'), findsOneWidget);
      expect(find.textContaining('350 ms'), findsOneWidget);
      final panel = find.byKey(const Key('route-review-summary'));
      await t.tap(panel);
      await t.pumpAndSettle();
      expect(find.text(zh ? '跳过 TLS 竞速' : 'TLS races skipped'), findsOneWidget);
      expect(find.text(zh ? '按顺序尝试线路' : 'Serial attempts'), findsOneWidget);
      expect(find.textContaining(zh ? '无法推算本次节省时间' : 'not savings'),
          findsOneWidget);
      expect(t.takeException(), isNull);
      await captureRouteReview(t, 'evidence-$w');
      await t.tapAt(t.getTopLeft(panel) + const Offset(30, 22));
      await t.pumpAndSettle();
      final section = find.byKey(const Key('route-trail'));
      await t.ensureVisible(section);
      await t.tap(section);
      await t.pumpAndSettle();
      expect(find.text(zh ? '所选连接' : 'Selected'), findsOneWidget);
      expect(find.text(zh ? '复测备选' : 'Trial recheck'), findsOneWidget);
      final note = find.textContaining(zh ? '无法区分先后' : 'unordered');
      await t.ensureVisible(note);
      await t.pumpAndSettle();
      expect(t.takeException(), isNull);
      await captureRouteReview(t, 'timeline-$w');
    });
  }
}
