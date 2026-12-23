import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/access_path_map.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/home/home_traffic_overview.dart';

import 'home_traffic_overview_test.dart'
    show disableMotion, trafficOwner, trafficSnapshot;
import 'support/product_test_fonts.dart';
import 'support/target_evidence_fixtures.dart';

void main() {
  setUpAll(loadProductTestFonts);
  final owner = trafficOwner('3');
  final sample = trafficSnapshot(
      owner,
      [
        for (var i = 0; i < 12; i++)
          (
            host: 'host-$i.example',
            exit: i == 1 ? 'DIRECT' : '出口 $i',
            sent: 10 + i,
            received: i == 2 ? 0 : 500 + i,
            concern: i == 2,
            probe: false,
          ),
      ],
      observedNodes: {for (var i = 0; i < 12; i++) '出口 $i'},
      routeSource: RuntimeRouteSource.yaml,
      rerouted: {
        'host-1.example': RuntimeRouteDecisionView(
          originalAdapter: 'Gateway',
          originalLeaf: '出口 0',
          reason: RuntimeRouteChangeReason.fallback,
          grantSha256: 'sha256:${'b' * 64}',
        ),
      });
  final graph = find.byType(AccessPathCircuit);
  AccessPathCircuit map(WidgetTester t) => t.widget<AccessPathCircuit>(graph);
  Future<void> show(WidgetTester t,
      {RuntimeEvidenceOwner? active,
      RuntimeConfigView? snapshot,
      AppLanguage language = AppLanguage.en,
      TargetPlatform? desktop,
      ValueChanged<TargetIdentityView>? check,
      ValueChanged<TargetIdentityView>? adjust}) async {
    final session = active ?? owner;
    await t.pumpWidget(AppStringsScope(
        language: language,
        desktopPlatform: desktop,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: Scaffold(
                body: ListView(children: [
              HomeTrafficOverview(
                  owner: session,
                  liveWorkspace: true,
                  minimumStateVersion: targetFixtureVersion,
                  read: (_) async => active == null
                      ? snapshot ?? sample
                      : trafficSnapshot(session, const [
                          (
                            host: 'other.example',
                            exit: 'DIRECT',
                            sent: 20,
                            received: 100,
                            concern: false,
                            probe: false
                          ),
                        ]),
                  onCheck: check,
                  onAdjustRouting: adjust),
            ])))));
    await t.pumpAndSettle();
  }

  Future<void> press(WidgetTester t, Finder finder) async {
    await t.ensureVisible(finder);
    await t.pumpAndSettle();
    expect(finder.hitTestable(), findsOneWidget);
    await t.tap(finder);
    await t.pumpAndSettle();
  }

  RuntimeConfigView observed({
    String rule = 'Match',
    RuntimeRouteSource source = RuntimeRouteSource.yaml,
    String exit = 'Exit 1',
    RuntimeRouteReview? review,
    int createdAt = 994,
  }) =>
      trafficSnapshot(owner, const [], retained: [
        RuntimeObservationView(
            id: 'proxy-observed',
            profileId: owner.profileId,
            state: 'active',
            network: 'tcp',
            host: 'stream.example',
            destination: 'stream.example:80',
            rule: rule,
            outbound: exit == 'DIRECT' ? exit : 'Gateway',
            outboundType: exit == 'DIRECT' ? 'direct' : 'proxy',
            chain: [exit, if (exit != 'DIRECT') 'Gateway'],
            uploadBytes: 1221,
            downloadBytes: 997,
            createdAt: createdAt,
            observedAt: 999,
            closedAt: 0,
            suspect: false,
            reason: '',
            routeSource: source,
            routeDecision: review == null
                ? null
                : RuntimeRouteDecisionView(
                    originalAdapter: 'Gateway',
                    originalLeaf: 'Exit 1',
                    review: review),
            provenance: sample.observations.first.provenance)
      ]);

  for (final desktop in [TargetPlatform.linux, TargetPlatform.windows]) {
    testWidgets('desktop full map takes keyboard focus on $desktop',
        (tester) async {
      disableMotion(tester);
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(1180, 780);
      addTearDown(tester.view.reset);
      await show(tester, desktop: desktop);
      await press(tester, find.byTooltip('Open full path map'));
      final first = map(tester).paths.first.destination;
      expect(find.byTooltip('Next paths'), findsOneWidget);
      await tester.sendKeyEvent(LogicalKeyboardKey.pageDown);
      await tester.pumpAndSettle();
      expect(map(tester).paths.first.destination, isNot(first));
      await tester.sendKeyEvent(LogicalKeyboardKey.pageUp);
      await tester.pumpAndSettle();
      expect(map(tester).paths.first.destination, first);
      await tester.sendKeyEvent(LogicalKeyboardKey.escape);
      await tester.pumpAndSettle();
      expect(find.byTooltip('Open full path map'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }

  test('a direct candidate does not imply a race or a winning time', () {
    RuntimeRouteReview? parse(
            String basis, int count, bool candidate, bool raced, int us) =>
        RuntimeRouteReview.read(
            network: 'tcp',
            basis: basis,
            count: count,
            directCandidate: candidate,
            directRaced: raced,
            serverHelloUs: us);
    expect(parse('tls_race', 2, false, true, 1000), isNull);
    expect(parse('tls_race', 1, true, true, 1000), isNull);
    expect(parse('ranked', 3, true, true, 0), isNull);
    expect(parse('original', 3, true, false, 1000), isNull);
    expect(parse('missing', 2, true, false, 0), isNull);
    expect(parse('original', 3, true, false, 0)?.directRaced, isFalse);
  });
  for (final (width, height, family) in [(360, 780, 6), (852, 602, 4)]) {
    testWidgets('filtered IPv$family is explained at $width', (t) async {
      disableMotion(t);
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = Size(width.toDouble(), height.toDouble());
      addTearDown(t.view.reset);
      final review = RuntimeRouteReview.read(
          network: 'tcp',
          basis: 'tls_race',
          count: 5,
          directCandidate: false,
          directRaced: false,
          serverHelloUs: 76000,
          directMissingIpVersion: family);
      await show(t,
          snapshot: observed(review: review, createdAt: 101),
          language: AppLanguage.zh,
          check: (_) {},
          adjust: (_) {});
      await press(t, find.byKey(const ValueKey(('circuit-target', 0))));
      final note = find.byKey(const Key('route-selection-evidence'));
      expect(
          find.descendant(
              of: note, matching: find.textContaining('当时网络无 IPv$family 直连')),
          findsOneWidget);
      expect(find.descendant(of: note, matching: find.textContaining('含直连')),
          findsNothing);
      expect(t.takeException(), isNull);
    });
  }
  for (final (detail, label, width, height) in [
    ('recent', '参考近期收发', 360.0, 760.0),
    ('history', '参考历史收发', 856.0, 605.0),
    ('early_review', '提前试路', 602.0, 852.0),
    ('service', '同服务表现', 780.0, 392.0),
    ('waiting', '上次试路', 320.0, 610.0),
  ]) {
    testWidgets('connection-specific evidence $detail', (t) async {
      disableMotion(t);
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = Size(width, height);
      addTearDown(t.view.reset);
      final history = detail == 'history' || detail == 'recent';
      final review = RuntimeRouteReview.read(
          network: 'tcp',
          basis: history || detail == 'waiting' ? 'ranked' : 'exploration',
          count: 6,
          directCandidate: true,
          directRaced: false,
          serverHelloUs: 0,
          selectionDetail: detail,
          priorDeliveryGapMs: 690);
      await show(t,
          snapshot: observed(review: review, createdAt: 992),
          language: AppLanguage.zh,
          check: (_) {},
          adjust: (_) {});
      await press(t, find.byKey(const ValueKey(('circuit-target', 0))));
      final note = find.byKey(const Key('route-selection-evidence'));
      expect(find.descendant(of: note, matching: find.textContaining(label)),
          findsOneWidget);
      expect(find.descendant(of: note, matching: find.textContaining('690 ms')),
          history ? findsOneWidget : findsNothing);
      expect(find.textContaining('节省'), findsNothing);
      expect(t.takeException(), isNull);
    });
  }
  for (final (basis, label, opened, wide) in [
    ('collecting', '测量下载基准', 101, true),
    ('trial_ended', '试用结束，回到基准线路', 101, false),
    ('transfer_retained', '下载对比后保留基准线路', 101, true),
    ('stable', '沿用已有线路', 101, false),
    ('original', '原线路优先', 0, true),
    ('original', '原线路优先', 994, true),
  ]) {
    testWidgets('selection cause $basis opened $opened, no race receipt',
        (t) async {
      disableMotion(t);
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = wide ? const Size(852, 602) : const Size(360, 780);
      addTearDown(t.view.reset);
      final review = RuntimeRouteReview.read(
          network: 'tcp',
          basis: basis,
          count: 6,
          directCandidate: true,
          directRaced: false,
          serverHelloUs: 0);
      expect(review, isNotNull);
      await show(t,
          snapshot: observed(review: review, createdAt: opened),
          language: AppLanguage.zh,
          check: (_) {},
          adjust: (_) {});
      await press(t, find.byKey(const ValueKey(('circuit-target', 0))));
      final note = find.byKey(const Key('route-selection-evidence'));
      // A missing skip code and missing TLS receipt don't prove a skipped race.
      expect(find.textContaining('本次未竞速'), findsNothing);
      for (final fragment in [label, '含直连', '未记录竞速']) {
        expect(
            find.descendant(of: note, matching: find.textContaining(fragment)),
            findsOneWidget);
      }
      expect(find.textContaining('新连接再选路'),
          opened == 101 ? findsOneWidget : findsNothing);
      expect(find.text(opened == 0 ? '观测时间' : '建立时间'), findsOneWidget);
      if (opened == 101) expect(find.textContaining(':41'), findsOneWidget);
      expect(find.byKey(const Key('route-inspect')), findsOneWidget);
      expect(t.takeException(), isNull);
    });
  }
  for (final (width, height, lang) in [
    (852, 602, AppLanguage.zh),
    (784, 561, AppLanguage.en),
    (360, 780, AppLanguage.zh),
    (640, 810, AppLanguage.en)
  ]) {
    for (final raced in [true, false]) {
      testWidgets(
          'kept proxy shows actual comparison $raced at $width in $lang',
          (t) async {
        disableMotion(t);
        t.view.devicePixelRatio = 1;
        t.view.physicalSize = Size(width.toDouble(), height.toDouble());
        addTearDown(t.view.reset);
        final review = RuntimeRouteReview.read(
            network: 'tcp',
            basis: raced ? 'tls_race' : 'original',
            count: 6,
            directCandidate: true,
            directRaced: raced,
            serverHelloUs: raced ? 45200 : 0,
            tlsRaceSkip: 'non_tls');
        await show(t,
            snapshot: observed(review: review),
            check: (_) {},
            adjust: (_) {},
            language: lang);
        await press(t, find.byKey(const ValueKey(('circuit-target', 0))));
        expect(map(t).paths.single.rerouted, isFalse);
        final pane = find.byKey(const Key('route-selection-evidence'));
        expect(pane, findsOneWidget);
        expect(
            find.descendant(
                of: pane,
                matching: find.textContaining(raced
                    ? '45.2 ms'
                    : (lang == AppLanguage.zh ? '含直连' : 'incl. direct'))),
            findsOneWidget);
        expect(
            find.descendant(
                of: pane,
                matching: find.textContaining(
                    lang == AppLanguage.zh ? '本次未竞速' : 'No race')),
            raced ? findsNothing : findsOneWidget);
        expect(
            find.descendant(
                of: pane,
                matching: find.textContaining(lang == AppLanguage.zh
                    ? '首包未见 TLS 握手'
                    : 'No TLS handshake')),
            raced ? findsNothing : findsOneWidget);
        expect(find.byKey(const Key('route-kept-proxy')), findsNothing);
        expect(find.byKey(const Key('route-inspect')), findsOneWidget);
        expect(t.takeException(), isNull);
      });
    }
  }
  testWidgets('TCP setup evidence opens for one line across fold rotation',
      (t) async {
    disableMotion(t);
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(854, 604);
    addTearDown(t.view.reset);
    final review = RuntimeRouteReview.read(
      network: 'tcp',
      basis: 'ranked',
      count: 5,
      directCandidate: true,
      directRaced: false,
      serverHelloUs: 0,
      selectionDetail: 'tcp_connect_race',
      tlsRaceSkip: 'non_tls',
      priorDeliveryGapMs: 500,
    );
    await show(t,
        snapshot: observed(review: review, createdAt: 992),
        language: AppLanguage.zh,
        check: (_) {},
        adjust: (_) {});
    await press(t, find.byKey(const ValueKey(('circuit-target', 0))));
    final note = find.byKey(const Key('route-selection-evidence'));
    expect(find.descendant(of: note, matching: find.textContaining('并行建连')),
        findsOneWidget);
    expect(find.textContaining('500 ms'), findsNothing);
    await press(t, note);
    final toggle = find.byKey(const Key('route-evidence-toggle'));
    await press(t, toggle);
    expect(find.textContaining('请求只交给先就绪的线路'), findsOneWidget);
    expect(find.descendant(of: toggle, matching: find.textContaining('5 条候选')),
        findsOneWidget);
    expect(find.textContaining('先于直连响应'), findsNothing);
    t.view.physicalSize = const Size(604, 854);
    await t.pumpAndSettle();
    expect(toggle, findsOneWidget);
    if (find.byKey(const Key('route-evidence-limit')).evaluate().isEmpty) {
      await press(t, toggle);
    }
    expect(find.textContaining('请求只交给先就绪的线路'), findsOneWidget);
    await press(t, toggle);
    expect(find.byKey(const Key('route-evidence-limit')), findsNothing);
    expect(t.takeException(), isNull);
  });
  const proxyNote = Key('route-kept-proxy');
  for (final (size, language) in [
    (const Size(852, 602), AppLanguage.zh),
    (const Size(780, 840), AppLanguage.en),
    (const Size(360, 780), AppLanguage.zh),
    (const Size(320, 692), AppLanguage.en),
  ]) {
    testWidgets(
        'MATCH keeping the proxy explains optional direct routing ($size)',
        (t) async {
      disableMotion(t);
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = size;
      addTearDown(t.view.reset);
      final adjusted = <TargetIdentityView>[];
      await show(t,
          snapshot: observed(),
          check: (_) {},
          adjust: adjusted.add,
          language: language);
      await press(t, find.byKey(const ValueKey(('circuit-target', 0))));
      expect(map(t).paths.single.rerouted, isFalse);
      expect(find.byKey(const Key('route-compare')), findsNothing);
      expect(
          t.widget<Text>(find.byKey(proxyNote)).data,
          language == AppLanguage.zh
              ? '沿用原代理，未记录与直连的比较结果。'
              : 'Original proxy kept. No direct comparison recorded.');
      expect(find.byKey(const Key('route-inspect')), findsOneWidget);
      await press(t, find.byKey(const Key('route-adjust')));
      expect(adjusted.single.value, 'stream.example');
      expect(adjusted.single.port, 80);
      expect(t.takeException(), isNull);
    });
  }
  for (final (name, snapshot) in [
    ('unknown source', observed(source: RuntimeRouteSource.unknown)),
    ('specific rule', observed(rule: 'DomainSuffix')),
    ('direct', observed(exit: 'DIRECT')),
  ]) {
    testWidgets('no MATCH proxy explanation for $name', (t) async {
      disableMotion(t);
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(852, 602);
      addTearDown(t.view.reset);
      await show(t, snapshot: snapshot);
      await press(t, find.byKey(const ValueKey(('circuit-target', 0))));
      expect(map(t).selectedIndex, 0);
      expect(find.byKey(proxyNote), findsNothing);
      expect(t.takeException(), isNull);
    });
  }

  for (final wide in [false, true]) {
    testWidgets(
        'locate unsampled and rerouted connections from search (wide=$wide)',
        (t) async {
      disableMotion(t);
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = wide ? const Size(1070, 760) : const Size(360, 780);
      addTearDown(t.view.reset);
      await show(t);
      Future<void> locate(String query, String host) async {
        await press(t, find.byTooltip('Browse connections').first);
        await t.enterText(find.byType(TextField), query);
        await t.pumpAndSettle();
        final row = find.widgetWithText(ListTile, '$host:443');
        expect(row, findsOneWidget);
        await press(t, row);
        await press(t, find.byKey(const Key('network-line-locate')));
        expect(find.byType(TextField), findsNothing);
        expect(map(t).paths[map(t).selectedIndex!].destination, '$host:443');
      }

      expect(map(t).paths.any((p) => p.destination == 'host-11.example:443'),
          isFalse);
      await locate('TCP host-11 Match', 'host-11.example');
      await press(t, find.byTooltip('Open full path map'));
      await press(t, find.byTooltip('Browse nodes'));
      expect(find.text('Network nodes'), findsOneWidget);
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      expect(find.byKey(const Key('atlas-fullscreen')), findsOneWidget);
      expect(map(t).paths[map(t).selectedIndex!].destination,
          'host-11.example:443');
      await locate('gateway host-1.', 'host-1.example');
      expect(map(t).originalRelay, 'Gateway → 出口 0');
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      expect(map(t).originalRelay, 'Gateway → 出口 0');
      await press(
          t, find.byKey(const ValueKey('live-connections-filter-attention')));
      await press(t, find.byKey(const Key('route-inspect')));
      await press(t, find.byKey(const Key('network-line-locate')));
      expect(map(t).paths.single.destination, 'host-2.example:443');
      expect(map(t).selectedIndex, 0);
      expect(t.takeException(), isNull);
      await t.pumpWidget(const SizedBox.shrink());
    });

    testWidgets(
        'map sampling, scoped full view, actions and session rollover (wide=$wide)',
        (t) async {
      disableMotion(t);
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = wide ? const Size(1070, 760) : const Size(360, 780);
      addTearDown(t.view.reset);
      final checked = <TargetIdentityView>[], adjusted = <TargetIdentityView>[];
      await show(t, check: checked.add, adjust: adjusted.add);
      final paths = map(t).paths;
      expect(paths.map((e) => e.relay).toSet().length, 3);
      expect(paths.any((p) => p.rerouted && p.direct), isTrue);
      expect(paths.any((p) => p.problematic), isTrue);
      expect(find.byTooltip('Browse connections'), findsWidgets);
      await press(t, find.byKey(const Key('route-legend')));
      expect(find.text('Reading the map'), findsOneWidget);
      expect(find.textContaining('geographic locations'), findsOneWidget);
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      final exit = find.byKey(ValueKey(('circuit-relay', paths.first.relay)));
      await press(t, exit);
      expect(map(t).selectedRelay, paths.first.relay);
      await press(t, find.byTooltip('Open full path map'));
      expect(map(t).selectedRelay, paths.first.relay);
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      expect(map(t).selectedRelay, paths.first.relay);
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      expect(map(t).selectedRelay, isNull);
      await press(t, find.byKey(const ValueKey(('circuit-target', 0))));
      expect(map(t).selectedIndex, isNotNull);
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      expect(map(t).selectedIndex, isNull);
      expect(find.byKey(const Key('route-adjust')), findsNothing);
      // A full map is another viewport on this selection. Keep the explicit
      // compare toggle in either direction, even when "All" is selected.
      final index = map(t).paths.indexWhere((path) => path.rerouted);
      await press(t, find.byKey(ValueKey(('circuit-target', index))));
      await press(t, find.byKey(const Key('route-compare')));
      expect(map(t).originalRelay, 'Gateway → 出口 0');
      await press(t, find.byTooltip('Open full path map'));
      expect(map(t).originalRelay, 'Gateway → 出口 0');
      await press(t, find.byKey(const Key('route-compare')));
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      expect(map(t).originalRelay, isNull);
      expect(map(t).paths[map(t).selectedIndex!].rerouted, isTrue);
      await press(t, find.byTooltip('Open full path map'));
      await press(
          t, find.byKey(const ValueKey('live-connections-filter-attention')));
      await press(t, find.byTooltip('Exit full screen'));
      expect(map(t).paths.single.problematic, isTrue);
      final changed =
          find.byKey(const ValueKey('live-connections-filter-rerouted'));
      await press(t, changed);
      expect(map(t).paths.single.destination, 'host-1.example:443');
      expect(map(t).originalRelay, 'Gateway → 出口 0');
      expect(map(t).selectedIndex, 0);
      expect(checked, isEmpty);
      expect(adjusted, isEmpty);
      await press(t, find.byKey(const Key('route-compare')));
      expect(map(t).originalRelay, isNull);
      await press(t, find.byKey(const Key('route-compare')));
      await press(t, find.byKey(const Key('route-adjust')));
      expect(adjusted.single.value, 'host-1.example');
      expect(adjusted.single.protocol, 'tcp');
      expect(adjusted.single.port, 443);
      await press(t, find.byTooltip('Open full path map'));
      expect(find.byKey(const Key('atlas-fullscreen')), findsOneWidget);
      expect(map(t).paths.single.destination, 'host-1.example:443');
      expect(map(t).paths.single.direct, isTrue);
      expect(map(t).paths.single.rerouted, isTrue);
      expect(map(t).selectedIndex, 0);
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      expect(map(t).selectedIndex, 0);
      await press(
          t, find.byKey(const ValueKey('live-connections-filter-attention')));
      expect(map(t).selectedIndex, 0);
      expect(map(t).paths.single.problematic, isTrue);
      await press(t, find.byTooltip('Open full path map'));
      expect(map(t).paths.single.destination, 'host-2.example:443');
      expect(map(t).paths.single.rerouted, isFalse);
      await press(t, find.byKey(const Key('route-check')));
      expect(checked.single.value, 'host-2.example');
      expect(checked.single.port, 443);
      expect(checked.single.protocol, 'tcp');
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      await press(t, changed);
      final stale = t
          .widget<FilledButton>(find.byKey(const Key('route-adjust')))
          .onPressed!;
      await show(t,
          active: trafficOwner('9'), check: checked.add, adjust: adjusted.add);
      stale();
      expect(adjusted.length, 1);
      expect(map(t).selectedIndex, isNull);
      expect(map(t).paths.single.destination, 'other.example:443');
      expect(find.byKey(const Key('route-adjust')), findsNothing);
      expect(t.takeException(), isNull);
    });
  }

  testWidgets('short landscape preserves both comparison badges and actions',
      (t) async {
    disableMotion(t);
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(844, 268);
    addTearDown(t.view.reset);
    await show(t, check: (_) {}, adjust: (_) {});
    await press(
        t, find.byKey(const ValueKey('live-connections-filter-rerouted')));
    expect(map(t).horizontal, isTrue);
    final circuit = t.getRect(graph);
    final actual = t.getRect(
        find.descendant(of: graph, matching: find.text('Actual exit')));
    final original = t.getRect(find.byKey(const Key('circuit-original')));
    expect(actual.top, greaterThanOrEqualTo(circuit.top));
    expect(original.bottom, lessThanOrEqualTo(circuit.bottom));
    for (final key in [
      'route-compare',
      'route-adjust',
      'route-check',
      'route-inspect'
    ]) {
      expect(find.byKey(Key(key)).hitTestable(), findsOneWidget, reason: key);
    }
    expect(t.takeException(), isNull);
  });

  testWidgets(
      'status action expands the focused route and preserves an empty filter',
      (t) async {
    disableMotion(t);
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(393, 576);
    addTearDown(t.view.reset);
    await show(t, snapshot: observed());
    final open = find.text('Expand map');
    final full = find.byKey(const Key('atlas-fullscreen'));
    final first = find.byKey(const ValueKey(('circuit-target', 0)));
    await press(t, first);
    final before = map(t).paths[map(t).selectedIndex!].destination;
    await press(t, open);
    expect(full, findsOneWidget);
    expect(find.byType(BottomSheet), findsNothing);
    expect(map(t).paths[map(t).selectedIndex!].destination, before);
    expect(
        find.byKey(const Key('route-inspect')).hitTestable(), findsOneWidget);
    await press(t, find.byKey(const Key('route-clear')));
    await press(
        t, find.byKey(const ValueKey('live-connections-filter-attention')));
    expect(graph, findsNothing);
    await press(t, find.byTooltip('Close full map'));
    expect(full, findsNothing);
    expect(graph, findsNothing);
    // Re-entering through the status action must use the current filter.
    await press(t, open);
    expect(graph, findsNothing);
    await press(t, find.text('Show all paths'));
    expect(map(t).paths.single.destination, before);
    await t.binding.handlePopRoute();
    await t.pumpAndSettle();
    expect(full, findsNothing);
    expect(map(t).paths.single.destination, before);
    expect(t.takeException(), isNull);
  });

  testWidgets('one finger scrolls past the map and two expand it once',
      (t) async {
    disableMotion(t);
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(393, 740);
    addTearDown(t.view.reset);
    await show(t);
    final top = t.getTopLeft(graph).dy;
    await t.dragFrom(t.getCenter(graph), const Offset(0, -146));
    await t.pumpAndSettle();
    expect(t.getTopLeft(graph).dy, lessThan(top));
    expect(find.byType(BottomSheet), findsNothing);
    await t.ensureVisible(graph);
    await t.pumpAndSettle();
    final center = t.getCenter(graph);
    final first = await t.startGesture(center - const Offset(26, 0));
    final second = await t.startGesture(center + const Offset(26, 0));
    await first.moveBy(const Offset(-32, 0));
    await second.moveBy(const Offset(32, 0));
    await first.up();
    await second.up();
    await t.pumpAndSettle();
    expect(find.byKey(const Key('atlas-fullscreen')), findsOneWidget);
    final destinations = <String>{};
    final next = find.byTooltip('Next paths');
    for (int page = 0; page < 4; page++) {
      final view = map(t);
      expect(view.paths.length, 3);
      destinations.addAll(view.paths.map((line) => line.destination));
      if (page == 1) {
        final relay = view.paths.first.relay;
        final pageTargets = view.paths.map((line) => line.destination).toList();
        await press(t, find.byKey(ValueKey(('circuit-relay', relay))));
        expect(map(t).selectedRelay, relay);
        expect(map(t).paths.map((line) => line.destination), pageTargets);
        await press(t, find.byKey(const Key('route-clear')));
        expect(map(t).paths.map((line) => line.destination), pageTargets);
      }
      if (page < 3) await press(t, next);
    }
    expect(destinations, {for (int i = 0; i < 12; i++) 'host-$i.example:443'});
    expect(
        t
            .widget<IconButton>(
                find.ancestor(of: next, matching: find.byType(IconButton)))
            .onPressed,
        isNull);
    await press(t, find.byTooltip('Previous paths'));
    expect(find.text('3 / 4'), findsOneWidget);
    expect(t.takeException(), isNull);
  });
}
