import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/access_path_map.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_grants.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/live_connection_telemetry.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/design/atlas_viewport.dart';
import 'package:netpilot/design/experience_navigation.dart';
import 'package:netpilot/diagnostics/runtime_session_scope.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_screen.dart';

import 'home_traffic_overview_test.dart' show disableMotion, trafficSnapshot;
import 'support/control_v1_test_support.dart';
import 'support/enhancement_cache_fixtures.dart'
    show CacheFixtureClient, CacheIntentStore;
import 'support/product_test_fonts.dart';
import 'support/target_evidence_fixtures.dart';

const _export = String.fromEnvironment('NETPILOT_DENSE_PREVIEW');
const _screen = Key('dense-home');
const _sizes = [
  Size(854, 604),
  Size(830, 586),
  Size(640, 360),
  Size(814, 576),
  Size(1070, 756),
  Size(760, 840),
  Size(510, 600),
  Size(426, 624),
  Size(414, 607),
  Size(360, 780),
];
const _nodes = ['东京 Reality', '东京 Hysteria2', '东京节点', '香港 VPS'];
const _groups = ['日常代理', 'AI 服务'];
const _sockets = 34;
const _observedAt = 1797039660;

// When the guide is dismissed with "Use original rules", no new access
// is granted. Previously observed reroutes remain in the session history.
class _Scope extends Fake
    implements DailyUseClientPort, EnhancementGrantClientPort {
  late final String Function() revision;
  @override
  Future<AppVpnScopeView> appVpnScope(String profileId) async =>
      AppVpnScopeView(
          mode: 'all', packages: const [], configurationRevision: revision());
  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId) async =>
      pb.ReadEnhancementGrantsResponse(
          profileId: profileId, configurationRevision: revision());
}

class _Host extends MockNetPilotControlV1Client {
  _Host() : super(hostBinding: testControlV1HostBinding());

  @override
  final TargetEvidenceFixtureClient targetEvidenceClient =
      TargetEvidenceFixtureClient();
  final _cache = CacheFixtureClient();
  final _intents = CacheIntentStore();
  final _scope = _Scope();
  @override
  CacheFixtureClient get enhancementTargetCache => _cache;
  @override
  CacheIntentStore get targetOperationIntentClient => _intents;
  @override
  _Scope get dailyUse => _scope;
  @override
  _Scope get enhancementGrants => dailyUse;
}

// Keep shell, presenter, filter projection and live sampling together. Only
// the first-run marker, locally owned test traffic and app labels are synthetic.
class _DenseController extends HomeController {
  _DenseController({required super.bridge});
  var _guide = true;
  @override
  bool showsProfileIntroduction(ProfileView profile) => _guide;
  @override
  Future<void> dismissProfileIntroduction(ProfileView profile) async {
    _guide = false;
    notifyListeners();
  }

  @override
  Future<RuntimeConfigView> readHomeTraffic(String profileId) async {
    final owner = currentRuntimeEvidenceOwner(
        profileId: profileId, tunnelStatus: state.tunnelStatus)!;
    final targets = [
      '[2001:db8:3000:1000:abcd:1234:abcd:1234]',
      '192.0.2.70',
      '192.0.2.153',
      'system.update-assistant.example.test',
      '198.51.100.12',
      for (int i = 5; i < _sockets; i++)
        'accounts-$i.synchronization.example.test',
    ];
    final decision = RuntimeRouteDecisionView(
        originalAdapter: _groups.first,
        originalLeaf: _nodes.first,
        reason: RuntimeRouteChangeReason.fallback,
        grantSha256: 'sha256:${'a' * 64}');
    final provenance = RuntimeEvidenceProvenanceView(
        profileId: profileId,
        tunnelSession: owner.session,
        tunnelArtifact: owner.artifact,
        producerOpaqueId: 'rm1:${'d' * 32}',
        producerGeneration: 1,
        producerKind: 'connection_monitor');
    final rows = <RuntimeObservationView>[];
    for (final (i, host) in targets.indexed) {
      final direct = i % 3 == 1;
      final changed = direct && i <= 19;
      final exit = direct ? 'DIRECT' : _nodes[i % 3 == 0 ? 0 : 1];
      rows.add(RuntimeObservationView(
          id: 'activity-$i',
          profileId: profileId,
          state: 'active',
          network: 'tcp',
          host: host,
          destination: '$host:443',
          rule: 'MATCH',
          outbound: exit,
          outboundType: direct ? 'direct' : 'proxy',
          chain: [if (!direct) exit],
          uploadBytes: 1000 * i,
          downloadBytes: 8100 * i,
          suspect: i == 0,
          createdAt: _observedAt - 5,
          observedAt: _observedAt,
          closedAt: 0,
          reason: i == 0 ? 'timeout' : '',
          routeSource:
              changed ? RuntimeRouteSource.netpilot : RuntimeRouteSource.yaml,
          routeDecision: changed ? decision : null,
          provenance: provenance));
    }
    return trafficSnapshot(owner, const [], retained: rows);
  }

  int _sample = 0;
  @override
  Future<LiveConnectionTelemetrySnapshot?> Function(String,
          {RuntimeEvidenceOwner? owner})
      get readLiveConnectionTelemetry => (_, {owner}) async {
            final i = _sample++;
            return AndroidLiveConnectionTelemetry(
              producerEpoch: 'rm1:${'d' * 32}:1',
              capturedMs: _observedAt * 1000 + i * 2000,
              activeCount: _sockets,
              throughput: (
                upBytesPerSec: 100 + i * 12,
                downBytesPerSec: 1620 - i % 3 * 430
              ),
              owners: {
                for (int j = 0; j < _sockets; j += 2)
                  'activity-$j': (
                    uid: 10000 + j,
                    packageName: 'test.sample.app$j',
                    label: '模拟应用 $j'
                  )
              },
            );
          };
}

Future<void> _capture(WidgetTester tester, String name) async {
  expect(tester.takeException(), isNull);
  if (_export.isEmpty) return;
  final boundary =
      tester.renderObject<RenderRepaintBoundary>(find.byKey(_screen));
  await tester.runAsync(() async {
    final image = await boundary.toImage(pixelRatio: 1.5);
    try {
      final data = await image.toByteData(format: ui.ImageByteFormat.png);
      final file = File('$_export/$name.png');
      await file.parent.create(recursive: true);
      await file.writeAsBytes(data!.buffer.asUint8List());
    } finally {
      image.dispose();
    }
  });
}

Future<void> _mount(WidgetTester tester) async {
  disableMotion(tester);
  await precacheReliefBackground(tester);
  MockBridge.reset();
  final host = _Host();
  final bridge =
      NetPilotBridge(controlV1Client: host, inlineProfileSourceName: 'sample');
  final saved = await bridge.saveProfile(
      [
        'proxies:',
        for (final (i, name) in _nodes.indexed) ...[
          '  - name: $name',
          '    type: ss',
          '    server: node-$i.example.test',
          '    port: 443',
          '    cipher: aes-128-gcm',
          '    password: fixture',
        ],
        'proxy-groups:',
        for (final (i, name) in _groups.indexed) ...[
          '  - name: $name',
          '    type: select',
          '    proxies: [${_nodes.join(', ')}]',
          '    default-selected: ${_nodes[i]}',
        ],
        'rules:',
        '  - MATCH,${_groups.first}',
      ].join('\n'),
      sourceName: 'netpilot_sample_observe.yaml');
  MockBridge.startTunnelSnapshot(saved.profileId);
  final controller = _DenseController(bridge: bridge);
  host.dailyUse.revision = () =>
      controller.state.workspace.runtimeConfig?.configurationRevision ?? '';
  await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.zh,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          theme: NetPilotTheme.data(),
          locale: const Locale('zh'),
          supportedLocales: const [Locale('zh'), Locale('en')],
          localizationsDelegates: GlobalMaterialLocalizations.delegates,
          debugShowCheckedModeBanner: false,
          builder: (_, child) => RepaintBoundary(key: _screen, child: child),
          home: HomeScreen(controllerFactory: () => controller))));
  await tester.pumpAndSettle();
  for (var i = 0; i < 3; i++) {
    await tester.pump(const Duration(seconds: 2));
  }
  await tester.pumpAndSettle();
  expect(controller.state.profile!.proxyGroups, hasLength(_groups.length));
}

void main() {
  setUpAll(loadProductTestFonts);

  for (final size in const [
    Size(640, 360),
    Size(426, 624),
    Size(814, 898),
    Size(854, 604),
  ]) {
    testWidgets('atlas details and exit lists stay reachable at $size',
        (tester) async {
      addTearDown(tester.view.reset);
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = size;
      const insets = FakeViewPadding(top: 32, bottom: 20);
      tester.view.viewPadding = insets;
      tester.view.padding = insets;
      final graph = find.byType(AccessPathCircuit);
      final clear = find.byKey(const Key('route-clear'));
      final inspect = find.byKey(const Key('route-inspect'));
      final first = find.byKey(const ValueKey(('circuit-target', 0)));
      final filter = find.byKey(const ValueKey('live-connections-filter-all'));
      final expand = find.byTooltip('打开完整线路图');
      AccessPathCircuit map() => tester.widget<AccessPathCircuit>(graph);

      Future<void> press(Finder f) async {
        // Reproduce a real tap. No ensureVisible assistance inside the map.
        expect(f.hitTestable(), findsOneWidget, reason: f.toString());
        await tester.tap(f.hitTestable());
        await tester.pumpAndSettle();
      }

      Future<void> checkGroups() async {
        final exits = map().paths.map((p) => p.relay).toSet();
        expect(exits, containsAll(_nodes.take(2)));
        final outer =
            Scrollable.of(tester.element(graph), axis: Axis.vertical).position;
        for (final name in _nodes.take(2)) {
          await press(find.byKey(ValueKey(('circuit-relay', name))));
          expect(map().selectedRelay, name);
          final header = tester.getRect(clear);
          final scroll = find.byKey(ValueKey(('route-group-records', name)));
          final inner = tester
              .state<ScrollableState>(find.descendant(
                  of: scroll, matching: find.byType(Scrollable)))
              .position;
          expect(inner.pixels, 0,
              reason: 'Changing exits resets only the list');
          final offset = outer.pixels;
          await tester.drag(scroll, const Offset(0, -180));
          await tester.pumpAndSettle();
          expect(inner.pixels, greaterThan(0));
          expect(outer.pixels, offset);
          expect(tester.getRect(clear), header);
          expect(clear.hitTestable(), findsOneWidget);
          expect(find.text('出口详情').hitTestable(), findsOneWidget);
        }
        await press(clear);
        expect(map().selectedRelay, isNull);
      }

      try {
        await _mount(tester);
        final dismiss = find.text('暂按原配置');
        await tester.ensureVisible(dismiss);
        await press(dismiss);
        Scrollable.of(tester.element(graph), axis: Axis.vertical)
            .position
            .jumpTo(0);
        await tester.pumpAndSettle();
        if (size.width >= 800) await checkGroups();

        await press(expand);
        expect(find.byKey(const Key('atlas-fullscreen')), findsOneWidget);
        await press(find.byTooltip('下一页'));
        final pageStart = map().paths.first.destination;
        await press(first);
        expect(map().selectedIndex, isNotNull);
        expect(inspect.hitTestable(), findsOneWidget);
        await press(clear);
        expect(map().paths.first.destination, pageStart);
        expect(filter.hitTestable(), findsOneWidget);
        expect(first.hitTestable(), findsOneWidget);
        if (size.width >= 800) await checkGroups();
        await tester.binding.handlePopRoute();
        await tester.pumpAndSettle();
        expect(find.byKey(const Key('atlas-fullscreen')), findsNothing);
        expect(filter.hitTestable(), findsOneWidget);
        expect(map().selectedIndex, isNull);

        // A filter with a single target opens on its selected path.
        await press(
            find.byKey(const ValueKey('live-connections-filter-attention')));
        final target = map().paths.single.destination;
        final anchor = tester.getTopLeft(graph);
        await press(expand);
        expect(map().paths.single.destination, target);
        expect(inspect.hitTestable(), findsOneWidget);
        if (size == const Size(814, 898)) {
          // A shorter window may still use the same bottom-panel layout.
          for (final next in [const Size(640, 360), size]) {
            tester.view.physicalSize = next;
            await tester.pumpAndSettle();
            expect(map().paths.single.destination, target);
            expect(clear.hitTestable(), findsOneWidget);
            expect(inspect.hitTestable(), findsOneWidget);
          }
        }
        await press(find.byTooltip('关闭完整图'));
        expect(tester.getTopLeft(graph), anchor);
        expect(map().paths.single.destination, target);
        expect(map().selectedIndex, 0);
        expect(tester.takeException(), isNull);
      } finally {
        await tester.pumpWidget(const SizedBox.shrink());
      }
    });
  }

  testWidgets(
      'dense rerouted paths survive opening and closing a short foldable',
      (tester) async {
    const outer = Size(426, 624);
    const split = Size(414, 607);
    const inner = Size(854, 604);
    const insets = FakeViewPadding(top: 32, bottom: 20);
    final shadows = debugDisableShadows;
    addTearDown(tester.view.reset);
    try {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = outer;
      tester.view.viewPadding = insets;
      tester.view.padding = insets;
      debugDisableShadows = false;
      await _mount(tester);
      final state = tester.state(find.byType(HomeScreen));
      final circuit = find.byType(AccessPathCircuit);
      final list = find.byKey(AtlasViewport.scrollKey);
      final legend = find.byKey(const Key('route-legend'));
      final expand = find.byTooltip('打开完整线路图');
      final changed =
          find.byKey(const ValueKey('live-connections-filter-rerouted'));
      final stop = find.bySemanticsIdentifier('netpilot.stop_tunnel');
      AccessPathCircuit map() => tester.widget<AccessPathCircuit>(circuit);
      Future<void> back() async {
        await tester.binding.handlePopRoute();
        await tester.pumpAndSettle();
      }

      Future<void> press(Finder f) async {
        expect(f.hitTestable(), findsOneWidget);
        await tester.tap(f.hitTestable());
        await tester.pumpAndSettle();
      }

      Future<void> checkMap(String name) async {
        await _capture(tester, 'fold-$name');
        final width = tester.view.physicalSize.width;
        final header =
            tester.getRect(find.byKey(const Key('home-session-header')));
        final viewport = tester.getRect(list);
        final bar = tester.getRect(find.byType(ExperienceNavigation));
        expect(tester.state(find.byType(HomeScreen)), same(state));
        expect(stop.hitTestable(), findsOneWidget);
        expect(header.width, width);
        expect(header.bottom, lessThanOrEqualTo(viewport.top));
        expect(viewport.overlaps(bar), isFalse);
        expect(tester.widget<Text>(find.text('VPN 已连接')).style!.fontSize,
            lessThanOrEqualTo(21));
        expect(map().horizontal, width == inner.width);
        for (final item in [
          legend,
          expand,
          for (final name in map().paths.map((p) => p.relay).toSet())
            find.byKey(ValueKey(('circuit-relay', name))),
          for (int i = 0; i < map().paths.length; i++)
            find.byKey(ValueKey(('circuit-target', i))),
        ]) {
          expect(item.hitTestable(), findsOneWidget, reason: name);
          final rect = tester.getRect(item);
          expect(rect.top, greaterThanOrEqualTo(viewport.top - .1),
              reason: '$item above $viewport in $name');
          expect(rect.bottom, lessThanOrEqualTo(viewport.bottom + .1),
              reason: '$item below $viewport in $name');
        }
      }

      await _capture(tester, 'fold-start');
      await press(find.text('暂按原配置'));
      await checkMap('all');
      await press(changed);
      await _capture(tester, 'fold-initial');
      expect(map().paths.length, greaterThan(1));
      expect(map().paths.every((p) => p.rerouted), isTrue);
      expect(map().selectedIndex, isNull);
      await checkMap('changed');
      final index = map().paths.indexWhere(
          (p) => p.destination.contains('synchronization.example.test'));
      expect(index, isNonNegative);
      final target = map().paths[index].destination;
      await press(find.byKey(ValueKey(('circuit-target', index))));
      await _capture(tester, 'fold-selected');
      await press(find.byKey(const Key('route-show-address')));
      expect(
          find.byWidgetPredicate(
            (widget) =>
                widget is SelectableText &&
                widget.data == target.split(':').first,
          ),
          findsOneWidget);
      expect(find.byKey(const Key('route-copy-address')).hitTestable(),
          findsOneWidget);
      expect(find.text('TCP  ·  端口 443'), findsOneWidget);
      await _capture(tester, 'fold-address');
      await back();
      expect(map().paths.single.destination, target);
      for (final (name, size) in [
        ('open', inner),
        ('narrow', split),
        ('reopen', inner),
        ('closed', outer)
      ]) {
        tester.view.physicalSize = size;
        await tester.pumpAndSettle();
        await checkMap(name);
        expect(map().paths.single.destination, target);
        expect(map().originalRelay, isNotNull);
      }
      await press(legend);
      expect(find.text('读懂线路图'), findsOneWidget);
      await back();
      await press(expand);
      expect(find.byKey(const Key('atlas-fullscreen')), findsOneWidget);
      expect(map().paths.single.destination, target);
      await _capture(tester, 'fold-full');
      await back();
      expect(map().paths.single.destination, target);
      await back();
      expect(map().selectedIndex, isNull);
      await checkMap('back');
      expect(map().paths.every((p) => p.rerouted), isTrue);
    } finally {
      debugDisableShadows = shadows;
      await tester.pumpWidget(const SizedBox.shrink());
    }
  });
  for (final size in _sizes) {
    final label = '${size.width.toInt()}x${size.height.toInt()}';
    testWidgets('dense connected home $label remains usable while scrolling',
        (tester) async {
      final shadows = debugDisableShadows;
      addTearDown(tester.view.reset);
      try {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = size;
        const insets = FakeViewPadding(top: 32, bottom: 20);
        tester.view.viewPadding = insets;
        tester.view.padding = insets;
        debugDisableShadows = false;
        await _mount(tester);
        final stop = find.bySemanticsIdentifier('netpilot.stop_tunnel');
        final header = find.byKey(const Key('home-session-header'));
        final list = find.byKey(AtlasViewport.scrollKey);
        final circuit = find.byType(AccessPathCircuit);
        final dismiss = find.text('暂按原配置');
        void checkPinnedHeader() {
          final bounds = tester.getRect(header);
          expect(bounds.left, 0);
          expect(bounds.width, closeTo(tester.view.physicalSize.width, .01));
          expect(tester.getRect(list).top, greaterThanOrEqualTo(bounds.bottom));
          expect(stop.hitTestable(), findsOneWidget);
        }

        void checkFullDiagram() {
          final clip = tester.getRect(list);
          final map = tester.widget<AccessPathCircuit>(circuit);
          expect(map.horizontal, size.width >= 800);
          expect(map.paths.length, greaterThanOrEqualTo(3));
          for (final control in [
            circuit,
            find.byKey(const Key('route-legend')),
            find.byTooltip('打开完整线路图'),
            for (final name in map.paths.map((p) => p.relay).toSet())
              find.byKey(ValueKey(('circuit-relay', name))),
            for (int i = 0; i < map.paths.length; i++)
              find.byKey(ValueKey(('circuit-target', i))),
          ]) {
            final rect = tester.getRect(control);
            expect(rect.top, greaterThanOrEqualTo(clip.top - .1),
                reason: '$control above $clip');
            expect(rect.bottom, lessThanOrEqualTo(clip.bottom + .1),
                reason: '$control below $clip');
          }
          expect(find.byKey(const Key('route-legend')).hitTestable(),
              findsOneWidget);
          expect(find.byTooltip('打开完整线路图').hitTestable(), findsOneWidget);
        }

        checkPinnedHeader();
        await _capture(tester, '$label-guide');
        if (size.width >= 800) checkFullDiagram();
        if (dismiss.hitTestable().evaluate().isEmpty) {
          await tester.ensureVisible(dismiss);
          await tester.pumpAndSettle();
        }
        await tester.tap(dismiss);
        await tester.pumpAndSettle();
        expect(dismiss, findsNothing);
        final pos = Scrollable.of(tester.element(circuit), axis: Axis.vertical)
            .position;
        final anchor = tester.getRect(stop);
        Future<void> at(double offset, String scene) async {
          pos.jumpTo(offset.clamp(0, pos.maxScrollExtent));
          await tester.pumpAndSettle();
          checkPinnedHeader();
          expect(tester.getRect(stop), anchor);
          await _capture(tester, '$label-$scene');
        }

        await at(0, 'home');
        checkFullDiagram();
        if (size.width >= 800) {
          expect(tester.getSize(header).height, lessThanOrEqualTo(62));
          final status = tester.widget<Text>(find.text('VPN 已连接'));
          expect(status.style!.fontSize, inInclusiveRange(17.0, 21.0));
          final target = find.byKey(const ValueKey(('circuit-target', 0)));
          // Reproduce selecting a target with the upper part already off screen.
          await tester.ensureVisible(target);
          await tester.pumpAndSettle();
          await tester.tap(target.hitTestable());
          await tester.pumpAndSettle();
          final clear = find.byKey(const Key('route-clear'));
          expect(clear.hitTestable(), findsOneWidget);
          expect(find.byKey(const Key('route-inspect')).hitTestable(),
              findsOneWidget);
          checkPinnedHeader();
          await _capture(tester, '$label-focus');
          await tester.tap(clear);
          await tester.pumpAndSettle();
        }
        final stream = find.text('连接明细');
        final top = tester.getRect(list).top;
        await at(tester.getRect(stream).top - top - 20, 'stream');
        expect(tester.getRect(stream).top, greaterThanOrEqualTo(top));
        final first = find
            .byWidgetPredicate((w) => switch (w.key) {
                  ValueKey(value: ('connection-row', _)) => true,
                  _ => false,
                })
            .first;
        await at(pos.pixels + tester.getRect(first).top - top - 10, 'rows');
        expect(first.hitTestable(), findsOneWidget);
        // Jump only a viewport at a time while the sliver list is still
        // estimating how much room its dynamically loaded footer needs.
        final problem = find.byKey(const Key('home-recent-access-problem'));
        for (int j = 0;
            j < 12 &&
                pos.extentAfter > 1 &&
                problem.hitTestable().evaluate().isEmpty;
            j++) {
          pos.jumpTo(pos.pixels +
              pos.extentAfter.clamp(0, pos.viewportDimension * .75));
          await tester.pumpAndSettle();
        }
        // On short landscape screens the two shortcuts plus the hint are
        // taller than the viewport. Check reachability as we pass them.
        await tester.ensureVisible(problem);
        await tester.pumpAndSettle();
        expect(problem.hitTestable(), findsOneWidget);
        await at(pos.maxScrollExtent, 'end');
        if (size == _sizes.first) {
          // Fold and rotate while the page is below the map. Neither
          // the compact nor the split layout may slide behind the header.
          final state = tester.state(find.byType(HomeScreen));
          for (final next in [
            const Size(420, 650),
            const Size(604, 854),
            const Size(1070, 756),
            size
          ]) {
            tester.view.physicalSize = next;
            await tester.pumpAndSettle();
            checkPinnedHeader();
            expect(tester.state(find.byType(HomeScreen)), same(state));
            expect(dismiss, findsNothing);
            await _capture(
                tester, 'resize-${next.width.toInt()}x${next.height.toInt()}');
          }
        }
        await at(0, 'back');
        expect(circuit, findsOneWidget);
      } finally {
        debugDisableShadows = shadows;
        await tester.pumpWidget(const SizedBox.shrink());
      }
    });
  }
}
