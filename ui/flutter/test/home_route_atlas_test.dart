import 'package:flutter/material.dart';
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
      ValueChanged<TargetIdentityView>? check,
      ValueChanged<TargetIdentityView>? adjust}) async {
    final session = active ?? owner;
    await t.pumpWidget(AppStringsScope(
        language: language,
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
            createdAt: 994,
            observedAt: 999,
            closedAt: 0,
            suspect: false,
            reason: '',
            routeSource: source,
            provenance: sample.observations.first.provenance)
      ]);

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
              ? '即使允许直连，也可能沿用原代理。'
              : 'The proxy can be kept even if direct is allowed.');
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
