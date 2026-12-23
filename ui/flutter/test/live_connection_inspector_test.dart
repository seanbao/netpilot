import 'dart:async';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart' show RenderParagraph;
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/access_path_map.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/target_diagnosis.dart';
import 'package:netpilot/activity/target_evidence_page.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_scope/app_vpn_scope_page.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_transport.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/live_connection_telemetry.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/design/experience_components.dart';
import 'package:netpilot/design/netpilot_haptics.dart';
import 'package:netpilot/diagnostics/runtime_session_scope.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/fastest_route_insights_card.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_screen.dart';
import 'package:netpilot/home/home_live_connections.dart';
import 'package:netpilot/home/home_network_inspector.dart';
import 'package:netpilot/home/home_network_scene.dart';
import 'package:netpilot/home/home_session_routing_wins.dart';
import 'package:netpilot/home/home_traffic_overview.dart';
import 'package:netpilot/home/throughput_sparkline.dart';

import 'home_traffic_overview_test.dart'
    show trafficOwner, trafficSnapshot, disableMotion;
import 'support/control_v1_test_support.dart';
import 'support/product_test_fonts.dart';
import 'support/target_evidence_fixtures.dart';

const _browser =
    (uid: 10423, packageName: 'org.browser.app', label: 'Research Browser');
const _video = (uid: 10424, packageName: 'org.video.app', label: 'Video App');
final _producer = 'rm1:${'d' * 32}:1';

class _RoutingWinsController extends HomeController {
  _RoutingWinsController({required super.bridge});
  @override
  final TargetEvidenceFixtureClient targetEvidenceClient =
      TargetEvidenceFixtureClient();

  @override
  Future<RuntimeConfigView> readHomeTraffic(String profileId) async {
    final owner = currentRuntimeEvidenceOwner(
        profileId: profileId, tunnelStatus: state.tunnelStatus)!;
    return _snapshot(owner, learned: true)
        .copyWith(stateVersion: state.runtimeConfig!.stateVersion);
  }
}

RuntimeConfigView _snapshot(RuntimeEvidenceOwner owner,
        {bool learned = false, bool includeStream = true}) =>
    trafficSnapshot(owner, [
      const (
        host: 'download.example',
        exit: 'Edge West',
        sent: 93490,
        received: 14580332,
        concern: false,
        probe: false
      ),
      if (includeStream)
        const (
          host: 'stream.example',
          exit: 'DIRECT',
          sent: 42428,
          received: 6581722,
          concern: false,
          probe: false
        ),
    ], observedNodes: const {
      'Edge West'
    }, rerouted: {
      if (learned)
        'download.example': const RuntimeRouteDecisionView(
          originalAdapter: 'DIRECT',
          originalLeaf: 'DIRECT',
          reason: RuntimeRouteChangeReason.transferComparison,
          grantSha256: '',
        ),
    });

class _DailyUse extends Fake implements DailyUseClientPort {
  _DailyUse(this.mode);
  final String mode;

  @override
  Future<AppVpnScopeView> appVpnScope(String profileId) async =>
      AppVpnScopeView(
          mode: mode,
          packages: mode == 'include' ? [_video.packageName] : const [],
          configurationRevision: 'revision-a');

  @override
  Future<List<InstalledAppView>> installedApps() async => const [
        InstalledAppView(
            packageName: 'org.browser.app', label: 'Research Browser'),
        InstalledAppView(
            packageName: 'org.browser.app.beta', label: 'Browser Beta'),
        InstalledAppView(packageName: 'org.video.app', label: 'Video App'),
      ];
}

Widget _panel(AppLanguage language, double scale, Widget home) =>
    AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        builder: (context, child) => MediaQuery(
          data: MediaQuery.of(context)
              .copyWith(textScaler: TextScaler.linear(scale)),
          child: child!,
        ),
        home: home,
      ),
    );

Finder _row(String endpoint) => find.descendant(
      of: find.descendant(
          of: find.byType(HomeLiveConnections),
          matching: find.byWidgetPredicate(
            (widget) => widget is InkWell && widget.key is ValueKey<String>,
          )),
      matching: find.text(endpoint),
    );

const _detailKey = Key('live-connection-master-detail');
const _routeKey = Key('network-line-adjust-routing');
const _manageKey = Key('network-line-app-scope');
const _copyKey = Key('target-copy-endpoint');
final _sheet = find.byType(BottomSheet);

void main() {
  setUpAll(loadProductTestFonts);

  testWidgets(
      'dense live rows adapt to the evidence panel, retain readable owner and exit, and open the full projection',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    // Simulate a tablet with a narrow split, then a wide pane, without
    // changing MediaQuery. Field widths must follow the pane.
    tester.view.physicalSize = const Size(1440, 900);
    addTearDown(tester.view.reset);
    disableMotion(tester);
    final owner = trafficOwner('7');
    const oldExit = 'Edge South Hysteria2';
    const newExit = 'Cloud Pacific';
    const count = 10;
    final profile = ProfileView.fromJson({
      'id': owner.profileId,
      'nodes': [
        for (final name in [
          newExit,
          oldExit,
          'Edge A',
          'Edge B',
          'Edge C',
          'Edge D'
        ])
          {'display_name': name, 'type': 'ss'}
      ]
    });
    final hosts = [
      for (int i = 0; i < count; i++) 'accounts-$i.synchronization.example.test'
    ];
    final snapshot = trafficSnapshot(owner, [
      for (final (i, host) in hosts.indexed)
        (
          host: host,
          exit: newExit,
          sent: 23000 + i,
          received: 409600 + i,
          concern: false,
          probe: false
        ),
    ], observedNodes: {
      newExit
    }, rerouted: {
      for (final host in hosts)
        host: RuntimeRouteDecisionView(
            originalAdapter: 'Preferred',
            originalLeaf: oldExit,
            reason: RuntimeRouteChangeReason.fallback,
            grantSha256: 'sha256:${'a' * 64}'),
    });
    final scene = HomeNetworkScene.build(
        profile: profile, snapshot: snapshot, owner: owner);
    final row = find.byKey(ValueKey(scene.connections.first.id));
    final telemetry = AndroidLiveConnectionTelemetry(
        producerEpoch: _producer,
        capturedMs: 1,
        owners: {for (var i = 0; i < count; i++) 'activity-$i': _browser});
    int opened = 0;
    HomeNetworkConnection? selected;
    for (final width in [350.0, 740.0, 850.0, 1070.0, 1320.0]) {
      await tester.pumpWidget(_panel(
          AppLanguage.en,
          1,
          Scaffold(
              body: Align(
                  alignment: Alignment.topLeft,
                  child: SizedBox(
                      width: width,
                      child: SingleChildScrollView(
                          child: HomeLiveConnections(
                        scene: scene,
                        sessionTraffic: null,
                        telemetry: telemetry,
                        loadAppIcon: (_, {uid}) async => null,
                        onInspectNode: (_) {},
                        onInspectLine: (line) => selected = line,
                        onBrowseNodes: () {},
                        onBrowseLines: () => opened++,
                        onExpandSelection: (focus) async => focus,
                      )))))));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      await tester.ensureVisible(row);
      await tester.pumpAndSettle();
      for (final label in [
        '${hosts.first}:443',
        _browser.label,
        '$oldExit → $newExit',
        'TCP',
        'MATCH'
      ]) {
        final text = find.descendant(of: row, matching: find.text(label));
        expect(text, findsOneWidget);
        final paragraph = tester.renderObject<RenderParagraph>(text);
        expect(paragraph.didExceedMaxLines, isFalse,
            reason: '${width}dp · $label');
      }
      final address =
          find.descendant(of: row, matching: find.text('${hosts.first}:443'));
      expect(tester.getSize(address).width, greaterThan(184));
      await tester.tap(address);
      await tester.pumpAndSettle();
      expect(selected, scene.connections.first);
      selected = null;
    }
    final more = find.text('View all $count connections');
    await tester.ensureVisible(more);
    await tester.pumpAndSettle();
    await tester.tap(more);
    expect(opened, 1);
  });

  testWidgets(
      'inspecting a routing win dismisses both sheets and focuses Activity',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1200, 1000);
    addTearDown(tester.view.reset);
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final saved =
        await bridge.saveProfile(sampleConfig, sourceName: 'routing.yaml');
    MockBridge.startTunnelSnapshot(saved.profileId);
    final controller = _RoutingWinsController(bridge: bridge);
    await tester.pumpWidget(_panel(
        AppLanguage.en, 1, HomeScreen(controllerFactory: () => controller)));
    await tester.pumpAndSettle();
    controller.targetEvidenceClient.profile = controller.state.profile!;
    final browse = find.byTooltip('Browse all observations');
    await tester.ensureVisible(browse);
    await tester.pumpAndSettle();
    await tester.tap(browse);
    await tester.pumpAndSettle();
    final wins = find.descendant(
        of: _sheet, matching: find.byKey(const Key('routing-wins-view-all')));
    await tester.ensureVisible(wins);
    await tester.tap(wins);
    await tester.pumpAndSettle();
    expect(find.byType(BottomSheet, skipOffstage: false), findsNWidgets(2));
    final inspect = find.widgetWithText(TextButton, 'Inspect destination');
    await tester.ensureVisible(inspect);
    await tester.tap(inspect);
    await tester.pumpAndSettle();
    expect(find.byType(BottomSheet, skipOffstage: false), findsNothing);
    expect(controller.state.route, HomeRoute.activity);
    expect(find.byType(TargetEvidencePage), findsOneWidget);
    final detail =
        tester.widget<TargetDetailsPage>(find.byType(TargetDetailsPage));
    expect(detail.embedded, isTrue);
    expect((detail.target.value, detail.target.port, detail.target.protocol),
        ('download.example', 443, 'tcp'));
    final visibleDetail = find.byType(TargetDetailsPage).hitTestable();
    expect(visibleDetail, findsOneWidget);
    await tester.tap(find.bySemanticsIdentifier('netpilot.nav.home'));
    await tester.pumpAndSettle();
    await tester.tap(find.bySemanticsIdentifier('netpilot.nav.activity'));
    await tester.pumpAndSettle();
    expect(
        tester.widget<TargetDetailsPage>(visibleDetail).target, detail.target);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  test('2000 rotating wins keep exact totals and at most 512 connection IDs',
      () {
    final wins = HomeSessionRoutingWins();
    final owner = trafficOwner('7');
    final rows = trafficSnapshot(owner, [
      for (var i = 0; i < 2000; i++)
        (
          host: 'flow-$i.test',
          exit: 'DIRECT',
          sent: 1,
          received: 1,
          concern: false,
          probe: false
        ),
    ], rerouted: {
      for (var i = 0; i < 2000; i++)
        'flow-$i.test': RuntimeRouteDecisionView(
          originalAdapter: 'Exit A',
          reason: i.isEven
              ? RuntimeRouteChangeReason.fallback
              : RuntimeRouteChangeReason.transferComparison,
        )
    }).observations;
    for (var i = 0; i < rows.length; i++) {
      final snapshot = trafficSnapshot(owner, [], retained: [
        rows.first,
        if (i > 1) rows[i - 1],
        rows[i],
      ]);
      for (var poll = 0; poll < 2; poll++) {
        wins.observe(HomeNetworkScene.build(owner: owner, snapshot: snapshot),
            _producer);
      }
      expect(wins.retainedIdCount, lessThanOrEqualTo(512));
      expect(wins.reroutes, i + 1);
    }
    expect((wins.fallbacks, wins.comparisons, wins.recent.length),
        (1000, 1000, 8));
    wins.clear();
    expect((wins.retainedIdCount, wins.reroutes), (0, 0));
  });

  testWidgets('cockpit entrance drops its layers and keeps its panel mounted',
      (tester) async {
    const panel = SizedBox(key: Key('panel'));
    await tester
        .pumpWidget(const MaterialApp(home: AeroGridEntrance(child: panel)));
    final entrance = find.byType(AeroGridEntrance);
    final opacity =
        find.descendant(of: entrance, matching: find.byType(Opacity));
    final transforms =
        find.descendant(of: entrance, matching: find.byType(Transform));
    final element = tester.element(find.byWidget(panel));
    await tester.pump(const Duration(milliseconds: 50));
    expect(opacity, findsOneWidget);
    expect(transforms, findsNWidgets(2));
    await tester.pumpAndSettle();
    expect(opacity, findsNothing);
    expect(transforms, findsNothing);
    expect(tester.element(find.byWidget(panel)), same(element));
  });

  for (final impact in [true, false]) {
    testWidgets(
        '${impact ? 'rerouting' : 'node traffic'} sheet virtualizes large sessions',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(520, 320);
      addTearDown(tester.view.reset);
      final owner = trafficOwner('7');
      final rows = List.generate(
          72,
          (i) => (
                host: 'flow-$i.example',
                exit: 'Relay',
                sent: 12,
                received: 24,
                concern: false,
                probe: false,
              ));
      final scene = HomeNetworkScene.build(
          owner: owner,
          snapshot: trafficSnapshot(owner, rows, observedNodes: {
            'Relay'
          }, rerouted: {
            for (final row in rows)
              row.host: const RuntimeRouteDecisionView(
                originalAdapter: 'DIRECT',
                originalLeaf: 'DIRECT',
                reason: RuntimeRouteChangeReason.fallback,
                grantSha256: '',
              ),
          }));
      HomeNetworkConnection? opened;
      await tester.pumpWidget(_panel(
          AppLanguage.en,
          1,
          Scaffold(
              body: Builder(
            builder: (context) => TextButton(
              onPressed: () {
                if (impact) {
                  showAutopilotImpactSheet(context,
                      rerouted: scene.connections,
                      fallbackCount: rows.length,
                      comparisonCount: 0,
                      onOpenLine: (line) => opened = line);
                } else {
                  showHomeNodeDetails(
                      context,
                      Future.value((
                        node: scene.nodes.single,
                        connections: scene.connections,
                        sessionTraffic: null,
                      )), onInspectConnection: (line) async {
                    opened = line;
                  });
                }
              },
              child: const Text('Inspect'),
            ),
          ))));
      await tester.tap(find.text('Inspect'));
      await tester.pumpAndSettle();
      final list = find.byType(ListView);
      expect(tester.widget<ListView>(list).shrinkWrap, isFalse);
      expect(tester.getSize(list).height, inExclusiveRange(0, 320));
      final last = find.text('flow-71.example:443');
      expect(last, findsNothing);
      final scroll =
          find.descendant(of: list, matching: find.byType(Scrollable)).first;
      await tester.scrollUntilVisible(last, 600, scrollable: scroll);
      expect(last.hitTestable(), findsOneWidget);
      expect(find.text('flow-0.example:443'), findsNothing);
      await tester.tap(last);
      await tester.pumpAndSettle();
      expect(opened, same(scene.connections.last));
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets(
      'first live activity refreshes an empty map before the next scheduled read',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(854, 604);
    addTearDown(tester.view.reset);
    disableMotion(tester);
    final owner = trafficOwner('7');
    var reads = 0, tick = 0, active = 0;
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              liveWorkspace: true,
              read: (_) async {
                reads++;
                return active == 0
                    ? trafficSnapshot(owner, const [])
                    : _snapshot(owner);
              },
              readLiveConnectionTelemetry: (_) async =>
                  AndroidLiveConnectionTelemetry(
                      producerEpoch: _producer,
                      capturedMs: ++tick,
                      activeCount: active))
        ]))));
    await tester.pumpAndSettle();
    expect(reads, 1);
    expect(_row('stream.example:443'), findsNothing);
    active = 1;
    await tester.pump(const Duration(seconds: 2));
    await tester.pumpAndSettle();
    expect(reads, 2);
    expect(_row('stream.example:443'), findsOneWidget);
    active = 2;
    await tester.pump(const Duration(seconds: 2));
    await tester.pumpAndSettle();
    expect(reads, 2);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'live map and open sheet expire closed rows without a new snapshot',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1070, 900);
    addTearDown(tester.view.reset);
    disableMotion(tester);
    final owner = trafficOwner('7');
    final wins = HomeSessionRoutingWins();
    final snapshot = trafficSnapshot(
        owner,
        [
          const (
            host: 'media.test',
            exit: 'DIRECT',
            sent: 78,
            received: 0,
            concern: true,
            probe: false
          )
        ],
        retained: [_snapshot(owner).observations.last],
        closed: true,
        rerouted: {
          'media.test': const RuntimeRouteDecisionView(
            originalAdapter: 'Proxy',
            originalLeaf: 'Proxy',
            reason: RuntimeRouteChangeReason.transferComparison,
            grantSha256: '',
          )
        });
    var now = 1116;
    var reads = 0;
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
            owner: owner,
            minimumStateVersion: targetFixtureVersion,
            liveWorkspace: true,
            sessionRoutingWins: wins,
            observationClock: () =>
                DateTime.fromMillisecondsSinceEpoch(now * 1000),
            read: (_) async {
              reads++;
              return snapshot;
            },
          ),
        ]))));
    await tester.pumpAndSettle();
    final workspace = find.byType(HomeLiveConnections);
    HomeNetworkScene scene() =>
        tester.widget<HomeLiveConnections>(workspace).scene;
    expect(scene().connections, hasLength(2));
    expect(wins.reroutes, 1);
    final row = _row('media.test:443');
    await tester.ensureVisible(row);
    await tester.pumpAndSettle();
    await tester.tap(row);
    await tester.pumpAndSettle();
    expect(find.byType(HomeLineDetails), findsOneWidget);
    final before = reads;
    now = 1120;
    await tester.pump(const Duration(seconds: 4));
    await tester.pumpAndSettle();
    expect(reads, before);
    expect(find.byType(HomeLineDetails), findsNothing);
    expect(find.descendant(of: _sheet, matching: find.text('media.test:443')),
        findsNothing);
    expect(
        find.descendant(of: _sheet, matching: find.text('stream.example:443')),
        findsOneWidget);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(scene().connections.single.target.value, 'stream.example');
    expect(scene().unresolvedSuspects, isEmpty);
    expect(wins.reroutes, 1);
    expect(snapshot.observations, hasLength(2));
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    expect(scene().connections.single.target.value, 'stream.example');
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'close all uses a fresh aggregate even when all forty displayed observations have closed',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1070, 900);
    addTearDown(tester.view.reset);
    final owner = trafficOwner('7');
    var calls = 0;
    final snapshot = trafficSnapshot(
        owner,
        [
          for (var i = 0; i < 40; i++)
            (
              host: 'closed-$i.test',
              exit: 'DIRECT',
              sent: 8,
              received: 12,
              concern: false,
              probe: false
            )
        ],
        closed: true);
    var tick = 0;
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              liveWorkspace: true,
              read: (_) async => snapshot,
              observationClock: () =>
                  DateTime.fromMillisecondsSinceEpoch(999000),
              readLiveConnectionTelemetry: (_) async =>
                  LiveConnectionTelemetrySnapshot(
                      producerEpoch: _producer,
                      capturedMs: ++tick,
                      activeCount: 3),
              closeAllConnections: (epoch) async {
                expect(epoch, _producer);
                calls++;
                return LiveConnectionsCloseResult.closed;
              })
        ]))));
    await tester.pumpAndSettle();
    final browse = find.byTooltip('Browse all observations');
    await tester.ensureVisible(browse);
    await tester.pumpAndSettle();
    await tester.tap(browse);
    await tester.pumpAndSettle();
    final close = find.byKey(const Key('live-connections-close-all'));
    await tester.ensureVisible(close);
    await tester.pumpAndSettle();
    await tester.tap(close);
    await tester.pumpAndSettle();
    await tester.tap(find.descendant(
        of: find.byType(AlertDialog), matching: find.text('Close all')));
    await tester.pumpAndSettle();
    expect(calls, 1);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'close all confirms the displayed owner and refreshes the split sheet',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1070, 900);
    addTearDown(tester.view.reset);
    disableMotion(tester);
    final owner = trafficOwner('7');
    var snapshot = _snapshot(owner);
    var producer = _producer;
    var reads = 0;
    const channel = BasicMessageChannel<Object?>(
        'netpilot/android-inspections', StandardMessageCodec());
    final messenger = tester.binding.defaultBinaryMessenger;
    final requests = <Object?>[];
    messenger.setMockDecodedMessageHandler(channel, (request) async {
      requests.add(request);
      if (requests.length == 1) return {'status': 'error'};
      if (requests.length == 2) {
        return {'status': 'partial', 'closedCount': 1, 'failedCount': 1};
      }
      snapshot = trafficSnapshot(owner, const []);
      return {'status': 'closed'};
    });
    addTearDown(() => messenger.setMockDecodedMessageHandler(channel, null));
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              liveWorkspace: true,
              read: (_) async => snapshot,
              readLiveConnectionTelemetry: (_) async =>
                  AndroidLiveConnectionTelemetry(
                      producerEpoch: producer, capturedMs: ++reads),
              closeAllConnections:
                  const NetPilotAndroidInspections().closeAllConnections),
        ]))));
    await tester.pumpAndSettle();
    final row = _row('stream.example:443');
    await tester.ensureVisible(row);
    await tester.pumpAndSettle();
    await tester.tap(row);
    await tester.pumpAndSettle();
    final button = find.byKey(const Key('live-connections-close-all'));
    final search =
        find.descendant(of: _sheet, matching: find.byType(TextField));
    expect(button, findsOneWidget);
    await tester.enterText(search, 'stream.example');
    await tester.pumpAndSettle();
    expect(button, findsNothing);
    await tester.enterText(search, '');
    await tester.pumpAndSettle();
    expect(button, findsOneWidget);
    Future<void> openConfirmation() async {
      await tester.tap(button);
      await tester.pumpAndSettle();
      expect(find.text('Close all active connections?'), findsOneWidget);
    }

    Future<void> answer(String label) async {
      await tester.tap(find.descendant(
          of: find.byType(AlertDialog), matching: find.text(label)));
      await tester.pumpAndSettle();
    }

    await openConfirmation();
    await answer('Cancel');
    expect(requests, isEmpty);
    expect(find.byType(HomeLineDetails), findsOneWidget);

    await openConfirmation();
    producer = 'rm1:${'e' * 32}:1';
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    await answer('Close all');
    expect(requests, isEmpty);
    expect(find.text('Could not close active connections'), findsOneWidget);
    expect(button, findsNothing);
    producer = _producer;
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();

    await openConfirmation();
    await answer('Close all');
    expect(requests, [
      ['closeAllConnections', _producer]
    ]);
    expect(find.text('Could not close active connections'), findsOneWidget);
    expect(find.byType(HomeLineDetails), findsOneWidget);
    await openConfirmation();
    await answer('Close all');
    expect(find.text('Could not confirm that all connections closed.'),
        findsOneWidget);
    expect(find.byType(HomeLineDetails), findsOneWidget);
    final before = reads;
    await openConfirmation();
    await answer('Close all');
    expect(requests, List.filled(3, ['closeAllConnections', _producer]));
    expect(reads, greaterThan(before));
    expect(find.text('Closed active connections'), findsOneWidget);
    expect(button, findsNothing);
    expect(find.byType(HomeLineDetails), findsNothing);
    expect(find.byKey(_detailKey), findsOneWidget);
    expect(find.text('This connection ended or is outside the current filter'),
        findsOneWidget);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final terminal in ['closed', 'already_closed']) {
    testWidgets(
        'a failed Android close keeps its row and retries until $terminal',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(360, 790);
      addTearDown(tester.view.reset);
      disableMotion(tester);
      final owner = trafficOwner('7');
      final snapshot = _snapshot(owner);
      const channel = BasicMessageChannel<Object?>(
          'netpilot/android-inspections', StandardMessageCodec());
      final messenger = tester.binding.defaultBinaryMessenger;
      final requests = <Object?>[];
      messenger.setMockDecodedMessageHandler(channel, (request) async {
        requests.add(request);
        return requests.length == 1 ? 'failed' : terminal;
      });
      addTearDown(() => messenger.setMockDecodedMessageHandler(channel, null));
      final icons = <(String, int?)>[];
      var reads = 0;
      await tester.pumpWidget(_panel(
          AppLanguage.en,
          1.3,
          Scaffold(
              body: ListView(
            children: [
              HomeTrafficOverview(
                owner: owner,
                minimumStateVersion: targetFixtureVersion,
                liveWorkspace: true,
                read: (_) async {
                  reads++;
                  return snapshot;
                },
                readLiveConnectionTelemetry: (_) async =>
                    AndroidLiveConnectionTelemetry(
                        producerEpoch: _producer,
                        capturedMs: 1,
                        owners: const {'activity-0': _browser}),
                loadAppIcon: (package, {uid}) async {
                  icons.add((package, uid));
                  return null;
                },
                closeConnection:
                    const NetPilotAndroidInspections().closeConnection,
              )
            ],
          ))));
      await tester.pumpAndSettle();
      final row = _row('download.example:443');
      await tester.ensureVisible(row);
      await tester.pumpAndSettle();
      await tester.tap(row);
      await tester.pumpAndSettle();
      final close = find.byKey(const Key('network-line-close-connection'));
      expect(tester.getSize(close).height, greaterThanOrEqualTo(48));
      expect(icons, contains((_browser.packageName, _browser.uid)));
      final beforeClose = reads;
      await tester.tap(close);
      await tester.pumpAndSettle();
      final request = [
        'closeConnection',
        owner.profileId,
        owner.session.opaqueId,
        owner.session.generation,
        owner.session.revision,
        owner.artifact.configSha256,
        _producer,
        'activity-0'
      ];
      expect(requests, [request]);
      expect(find.text('Could not close connection'), findsOneWidget);
      expect(find.text('Connection closed'), findsNothing);
      expect(find.text('Connection already ended'), findsNothing);
      expect(close, findsOneWidget);
      expect(row, findsOneWidget);
      await tester.tap(close);
      await tester.pumpAndSettle();
      expect(requests, [request, request]);
      expect(
          find.text(terminal == 'closed'
              ? 'Connection closed'
              : 'Connection already ended'),
          findsOneWidget);
      expect(reads, greaterThan(beforeClose));
      expect(row, findsNothing);
      expect(_row('stream.example:443'), findsOneWidget);
      expect(find.byType(BottomSheet), findsNothing);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  test('Android payload accepts bounded owner data and real rates', () {
    final id = 'connection-${'a' * 64}';
    final payload = {
      'producerEpoch': _producer,
      'capturedMs': 123,
      'hasTraffic': true,
      'upload': 10,
      'download': 20,
      'owners': {
        id: [10423, 'org.browser.app', 'Research Browser'],
        'old': [10424, 'org.old.app', 'Old App'],
        'connection-${'b' * 64}': [10425, '/bin/not-a-package', 'Untrusted'],
      },
    };
    final telemetry = AndroidLiveConnectionTelemetry.decode(payload)!;
    expect(telemetry.owners[id], _browser);
    expect(telemetry.owners.containsKey('old'), isFalse);
    expect(telemetry.owners['connection-${'b' * 64}'],
        (uid: 10425, packageName: null, label: null));
    expect(telemetry.throughput, (upBytesPerSec: 10, downBytesPerSec: 20));
    expect(telemetry.sessionTraffic, isNull);
    expect(
        AndroidLiveConnectionTelemetry.decode({
          ...payload,
          'sessionUpload': 0,
          'sessionDownload': 0,
        })?.sessionTraffic,
        (upload: 0, download: 0));
    expect(
        AndroidLiveConnectionTelemetry.decode({
          ...payload,
          'sessionUpload': 12,
          'sessionDownload': -1,
        })?.sessionTraffic,
        isNull);
    expect(AndroidLiveConnectionTelemetry.decode({...payload, 'upload': -1}),
        isNull);
    expect(
        AndroidLiveConnectionTelemetry.decode({...payload, 'hasTraffic': false})
            ?.throughput,
        isNull);
  });

  testWidgets(
      'three credited hops display one session total and fall back to active bytes',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1140, 760);
    addTearDown(tester.view.reset);
    disableMotion(tester);
    const mb = 1024 * 1024;
    const perHop = (upload: 0, download: 100 * mb);
    final owner = trafficOwner('7');
    final snapshot = trafficSnapshot(owner, const [
      (
        host: 'example.test',
        exit: 'Node1',
        sent: 5,
        received: 10,
        concern: false,
        probe: false
      ),
    ]);
    int? sessionBytes = 100 * mb;
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
            owner: owner,
            minimumStateVersion: targetFixtureVersion,
            liveWorkspace: true,
            sessionNodeTraffic: const AlwaysStoppedAnimation({
              'Proxy': perHop,
              'HK': perHop,
              'Node1': perHop,
            }),
            read: (_) async => snapshot,
            readLiveConnectionTelemetry: (_) async => sessionBytes == null
                ? null
                : AndroidLiveConnectionTelemetry.decode({
                    'producerEpoch': _producer,
                    'capturedMs': 1,
                    'hasTraffic': true,
                    'upload': 0,
                    'download': 0,
                    'owners': {},
                    'sessionUpload': 0,
                    'sessionDownload': sessionBytes,
                  }),
          ),
        ]))));
    await tester.pumpAndSettle();
    final strip = find.byKey(const Key('live-connections-session-traffic'));
    Finder displayed(String text) =>
        find.descendant(of: strip, matching: find.text(text));
    expect(displayed('↑0 B  ↓100.0 MB'), findsOneWidget);
    sessionBytes = 101 * mb;
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    expect(displayed('↑0 B  ↓101.0 MB'), findsOneWidget);
    sessionBytes = null;
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    expect(displayed('↑5 B  ↓10 B'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('a shared UID shows no unique app and offers no app scope action',
      (tester) async {
    final owner = trafficOwner('7');
    final line =
        HomeNetworkScene.build(owner: owner, snapshot: _snapshot(owner))
            .connections
            .first;
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1.3,
        Scaffold(
          body: HomeLineDetails(
            line: line,
            appOwner: const (uid: 10424, packageName: null, label: null),
            onManageAppScope: (_) => fail('shared UID has no app scope'),
          ),
        )));
    expect(find.text('UID 10424'), findsOneWidget);
    expect(find.text('App could not be identified'), findsOneWidget);
    expect(find.byKey(_manageKey), findsNothing);
  });

  for (final language in AppLanguage.values) {
    for (final size in const [
      Size(360, 640),
      Size(420, 840),
      Size(760, 900),
      Size(1070, 900)
    ]) {
      for (final scale in [1.0, 1.2, 1.3]) {
        testWidgets(
            '${language.name} ${size.width.toInt()}×${size.height.toInt()} at $scale inspects and routes the selected connection',
            (tester) async {
          tester.view.devicePixelRatio = 1;
          tester.view.physicalSize = size;
          addTearDown(tester.view.reset);
          disableMotion(tester);
          final owner = trafficOwner('7');
          final snapshot = _snapshot(owner);
          final routed = <TargetIdentityView>[];
          final wide = size.width >= 760;
          final zh = language == AppLanguage.zh;
          await tester.pumpWidget(_panel(
              language,
              scale,
              Scaffold(
                  body: ListView(
                padding: const EdgeInsets.all(10),
                children: [
                  HomeTrafficOverview(
                    owner: owner,
                    minimumStateVersion: targetFixtureVersion,
                    liveWorkspace: true,
                    read: (_) async => snapshot,
                    readLiveConnectionTelemetry: (_) async =>
                        AndroidLiveConnectionTelemetry(
                      producerEpoch: _producer,
                      capturedMs: 1,
                      owners: const {
                        'activity-0': _browser,
                        'activity-1': _video
                      },
                    ),
                    onAdjustRouting: routed.add,
                  )
                ],
              ))));
          await tester.pumpAndSettle();
          expect(find.byType(HomeConnectionOwnerBadge), findsNWidgets(2));
          final first = _row('download.example:443');
          await tester.ensureVisible(first);
          await tester.pumpAndSettle();
          expect(
              tester
                  .getSize(find
                      .ancestor(of: first, matching: find.byType(InkWell))
                      .first)
                  .height,
              greaterThanOrEqualTo(48));
          await tester.tap(first);
          await tester.pumpAndSettle();
          final details = find.byType(HomeLineDetails);
          expect(_sheet, findsOneWidget);
          expect(details, findsOneWidget);
          expect(tester.widget<HomeLineDetails>(details).line.target.value,
              'download.example');
          expect(find.byKey(_manageKey), findsNothing);
          final inspector = find.byKey(_detailKey);
          if (wide) {
            expect(inspector, findsOneWidget);
            final next = find.descendant(
                of: inspector, matching: find.text('stream.example:443'));
            expect(next, findsOneWidget);
            expect(tester.getRect(next).right,
                lessThan(tester.getRect(details).left));
            await tester.tap(next);
            await tester.pumpAndSettle();
            expect(_sheet, findsOneWidget);
            expect(inspector, findsOneWidget);
            expect(tester.widget<HomeLineDetails>(details).line.target.value,
                'stream.example');
          } else {
            expect(inspector, findsNothing);
            expect(
                find.descendant(of: _sheet, matching: find.byType(TextField)),
                findsNothing);
          }
          final route = find.byKey(_routeKey);
          expect(find.text(zh ? '为此目标设置路线' : 'Route this destination'),
              findsOneWidget);
          expect(tester.getSize(route).height, greaterThanOrEqualTo(48));
          expect(
              find.bySemanticsIdentifier(
                  homeNetworkInspectionCloseSemanticsIdentifier),
              findsOneWidget);
          await tester.tap(route);
          await tester.pumpAndSettle();
          expect(routed.single.value,
              wide ? 'stream.example' : 'download.example');
          expect(routed.single.port, 443);
          expect(_sheet, findsNothing);
          expect(tester.takeException(), isNull);
          await tester.pumpWidget(const SizedBox.shrink());
        });
      }
    }
  }

  for (final (mode, language, size) in [
    ('all', AppLanguage.en, const Size(360, 640)),
    ('exclude', AppLanguage.zh, const Size(760, 900)),
    ('include', AppLanguage.en, const Size(390, 900)),
  ]) {
    testWidgets('owner scope tap opens the exact installed app in $mode mode',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = size;
      addTearDown(tester.view.reset);
      disableMotion(tester);
      final owner = trafficOwner('7');
      final snapshot = _snapshot(owner);
      final client = _DailyUse(mode);
      await tester.pumpWidget(_panel(
          language,
          1.3,
          Scaffold(
              body: Builder(
                  builder: (context) => ListView(
                        children: [
                          HomeTrafficOverview(
                            owner: owner,
                            minimumStateVersion: targetFixtureVersion,
                            liveWorkspace: true,
                            read: (_) async => snapshot,
                            readLiveConnectionTelemetry: (_) async =>
                                AndroidLiveConnectionTelemetry(
                              producerEpoch: _producer,
                              capturedMs: 1,
                              owners: const {'activity-0': _browser},
                            ),
                            onManageAppScope: (package) => Navigator.of(context)
                                .push<void>(MaterialPageRoute(
                                    builder: (_) => AppVpnScopePage(
                                          client: client,
                                          profileId: owner.profileId,
                                          initialHighlightPackage: package,
                                          loadAppLabel: (name) async =>
                                              name == _browser.packageName
                                                  ? _browser.label
                                                  : null,
                                        ))),
                          )
                        ],
                      )))));
      await tester.pumpAndSettle();
      final row = _row('download.example:443');
      await tester.ensureVisible(row);
      await tester.pumpAndSettle();
      await tester.tap(row);
      await tester.pumpAndSettle();
      final manage = find.byKey(_manageKey);
      expect(
          find.text(language == AppLanguage.zh
              ? '在应用分流中定位此应用'
              : 'Manage in App VPN scope'),
          findsOneWidget);
      expect(tester.getSize(manage).height, greaterThanOrEqualTo(48));
      expect(find.byKey(_routeKey), findsNothing);
      await tester.tap(manage);
      await tester.pumpAndSettle();
      expect(_sheet, findsNothing);
      final scope =
          tester.widget<AppVpnScopePage>(find.byType(AppVpnScopePage));
      expect(scope.initialHighlightPackage, _browser.packageName);
      expect(scope.profileId, owner.profileId);
      expect(
          tester
              .widget<TextField>(find.byKey(const Key('app-scope-search')))
              .controller!
              .text,
          'org.browser.app');
      expect(find.byKey(const Key('app-scope-org.browser.app')).hitTestable(),
          findsOneWidget);
      expect(find.byKey(const Key('app-scope-org.browser.app.beta')),
          findsNothing);
      expect(
          tester
              .widget<FilledButton>(find.byKey(const Key('app-scope-save')))
              .onPressed,
          isNull);
      final exact = find.byKey(const Key('app-scope-org.browser.app'));
      if (mode == 'all') {
        expect(tester.widget<ListTile>(exact).shape,
            isA<RoundedRectangleBorder>());
        await tester.tap(find.text('Bypass VPN'));
      } else {
        expect(tester.widget<CheckboxListTile>(exact).shape,
            isA<RoundedRectangleBorder>());
        await tester.tap(exact);
      }
      await tester.pumpAndSettle();
      expect(tester.widget<CheckboxListTile>(exact).value, isTrue);
      expect(
          tester
              .widget<FilledButton>(find.byKey(const Key('app-scope-save')))
              .onPressed,
          isNotNull);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  for (final (width, scale, split) in [
    (390.0, 1.0, false),
    (760.0, 1.3, true),
    (900.0, 1.4, false)
  ]) {
    testWidgets(
        'app filter and live detail at ${width}dp with text scale $scale',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = Size(width, 900);
      addTearDown(tester.view.reset);
      disableMotion(tester);
      final owner = trafficOwner('7');
      const lookalike = (
        uid: 10424,
        packageName: 'org.browser.app.beta',
        label: 'Research Browser'
      );
      var bytes = 20000000;
      await tester.pumpWidget(_panel(
          AppLanguage.en,
          scale,
          Scaffold(
              body: ListView(children: [
            HomeTrafficOverview(
                owner: owner,
                minimumStateVersion: targetFixtureVersion,
                liveWorkspace: true,
                read: (_) async => _snapshot(owner, learned: true),
                readLiveConnectionTelemetry: (_) async =>
                    LiveConnectionTelemetrySnapshot(
                      producerEpoch: _producer,
                      capturedMs: bytes,
                      owners: const {
                        'activity-0': _browser,
                        'activity-1': lookalike
                      },
                      connections: {
                        'activity-0': (upload: 100000, download: bytes)
                      },
                    ),
                onManageAppScope: (_) {},
                onOpen: (_) {},
                closeConnection: (_, __, ___) async =>
                    LiveConnectionCloseResult.closed),
          ]))));
      await tester.pumpAndSettle();
      final homeRow = _row('download.example:443');
      await tester.ensureVisible(homeRow);
      await tester.pumpAndSettle();
      await tester.tap(homeRow);
      await tester.pumpAndSettle();
      expect(find.byKey(_detailKey), split ? findsOneWidget : findsNothing);
      final detail = find.byType(HomeLineDetails);
      expect(tester.widget<HomeLineDetails>(detail).inPane, split);
      expect(tester.widget<HomeLineDetails>(detail).traffic?.download, bytes);
      expect(
          find.descendant(
              of: detail, matching: find.text('Direct → Edge West')),
          findsOneWidget);
      expect(
          find.descendant(
              of: detail, matching: find.byType(HomeConnectionOwnerBadge)),
          findsOneWidget);
      if (split) {
        final other = find.descendant(
            of: _sheet,
            matching: find.widgetWithText(ListTile, 'stream.example:443'));
        expect(
            tester.getRect(other).right, lessThan(tester.getRect(detail).left));
        bytes += 1000000;
        await tester.pump(const Duration(seconds: 8));
        await tester.pumpAndSettle();
        expect(tester.widget<HomeLineDetails>(detail).traffic?.download, bytes);
      }
      final filter = find.text('Filter by this app');
      await tester.ensureVisible(filter);
      await tester.pumpAndSettle();
      await tester.tap(filter);
      await tester.pumpAndSettle();
      expect(_sheet, findsNothing);
      final chip = find.byKey(const Key('live-connections-app-filter'));
      expect(chip, findsOneWidget);
      expect(_row('download.example:443'), findsOneWidget);
      expect(_row('stream.example:443'), findsNothing);
      final browse = find.byTooltip('Browse all observations');
      await tester.ensureVisible(browse);
      await tester.pumpAndSettle();
      await tester.tap(browse);
      await tester.pumpAndSettle();
      expect(find.descendant(of: _sheet, matching: chip), findsOneWidget);
      expect(
          find.descendant(
              of: _sheet,
              matching: find.widgetWithText(ListTile, 'stream.example:443')),
          findsNothing);
      final clear = find.descendant(
          of: _sheet, matching: find.byTooltip('Clear app filter'));
      await tester.tap(clear);
      await tester.pumpAndSettle();
      expect(
          find.descendant(
              of: _sheet,
              matching: find.widgetWithText(ListTile, 'stream.example:443')),
          findsOneWidget);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets(
      'copy destination triggers one selection haptic and visible feedback',
      (tester) async {
    final owner = trafficOwner('7');
    final line =
        HomeNetworkScene.build(owner: owner, snapshot: _snapshot(owner))
            .connections
            .first;
    final calls = <MethodCall>[];
    final messenger = tester.binding.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      calls.add(call);
      return null;
    });
    addTearDown(() =>
        messenger.setMockMethodCallHandler(SystemChannels.platform, null));
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1.3,
        Scaffold(
            body: Builder(
          builder: (context) => TextButton(
              onPressed: () => showHomeNetworkInspectionSheet<void>(context,
                  builder: (context) => SizedBox(
                      height: 440,
                      child: HomeLineDetails(
                          line: line,
                          haptics: const NetPilotHaptics.forTesting(
                              isAndroid: true)))),
              child: const Text('Inspect')),
        ))));
    await tester.tap(find.text('Inspect'));
    await tester.pumpAndSettle();
    expect(
        find.descendant(
            of: find.byKey(const Key('target-diagnosis')),
            matching: find.byKey(_copyKey)),
        findsOneWidget);
    await tester.tap(find.byKey(_copyKey));
    await tester.pumpAndSettle();
    expect(
        calls
            .where((call) => call.method == 'HapticFeedback.vibrate')
            .single
            .arguments,
        'HapticFeedbackType.selectionClick');
    expect(
        calls
            .where((call) => call.method == 'Clipboard.setData')
            .single
            .arguments,
        {'text': 'download.example:443'});
    expect(find.text('Target copied').hitTestable(), findsOneWidget);
    expect(_sheet, findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('wide foldable uses a single column on its narrow subscreen',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1100, 900);
    tester.view.displayFeatures = const [
      ui.DisplayFeature(
          bounds: Rect.fromLTWH(540, 0, 20, 900),
          type: ui.DisplayFeatureType.hinge,
          state: ui.DisplayFeatureState.postureFlat),
    ];
    addTearDown(tester.view.reset);
    disableMotion(tester);
    final owner = trafficOwner('7');
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1.3,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              liveWorkspace: true,
              read: (_) async => _snapshot(owner)),
        ]))));
    await tester.pumpAndSettle();
    final browse = find.byTooltip('Browse all observations');
    await tester.ensureVisible(browse);
    await tester.pumpAndSettle();
    await tester.tap(browse);
    await tester.pumpAndSettle();
    expect(tester.getSize(_sheet).width, 540);
    expect(find.byKey(_detailKey), findsNothing);
    final row = find.descendant(
        of: _sheet, matching: find.text('download.example:443'));
    await tester.tap(row);
    await tester.pumpAndSettle();
    expect(find.byType(HomeLineDetails), findsOneWidget);
    expect(find.byKey(_detailKey), findsNothing);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'list keeps its route, IME back order, query and scroll through detail and folding',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(420, 840);
    addTearDown(tester.view.reset);
    final owner = trafficOwner('8');
    final snapshot = trafficSnapshot(owner, [
      for (var i = 0; i < 36; i++)
        (
          host: 'host-$i.example',
          exit: 'DIRECT',
          sent: 10,
          received: 20,
          concern: false,
          probe: false
        ),
    ]);
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1.3,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              liveWorkspace: true,
              read: (_) async => snapshot),
        ]))));
    await tester.pumpAndSettle();
    final browse = find.byTooltip('Browse all observations');
    await tester.ensureVisible(browse);
    await tester.pumpAndSettle();
    await tester.tap(browse);
    await tester.pumpAndSettle();
    final route = ModalRoute.of(tester.element(_sheet));
    final field = find.descendant(of: _sheet, matching: find.byType(TextField));
    await tester.enterText(field, 'host-');
    tester.view.viewInsets = const FakeViewPadding(bottom: 200);
    await tester.pumpAndSettle();
    await tester.binding.handlePopRoute();
    tester.view.resetViewInsets();
    await tester.pumpAndSettle();
    expect(tester.testTextInput.isVisible, isFalse);
    expect(field, findsOneWidget);
    final list =
        find.descendant(of: _sheet, matching: find.byType(CustomScrollView));
    final scroll = tester.widget<CustomScrollView>(list).controller!;
    scroll.jumpTo(980);
    await tester.pumpAndSettle();
    final offset = scroll.offset;
    final row = find
        .descendant(of: list, matching: find.byType(ListTile))
        .hitTestable()
        .first;
    final name = (tester.widget<ListTile>(row).title! as Text).data!;
    Future<void> select() async {
      await tester.tap(row);
      await tester.pumpAndSettle();
      expect(ModalRoute.of(tester.element(_sheet)), same(route));
      expect(
          tester
              .widget<HomeLineDetails>(find.byType(HomeLineDetails))
              .line
              .target
              .value,
          name.split(':').first);
    }

    await select();
    expect(find.byType(BackButton).hitTestable(), findsOneWidget);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(field).controller!.text, 'host-');
    expect(scroll.offset, offset);
    await select();
    for (final physical in [const Size(2248, 2480), const Size(2364, 1672)]) {
      tester.view.devicePixelRatio = 2.75;
      tester.view.physicalSize = physical;
      await tester.pumpAndSettle();
      expect(find.byKey(_detailKey), findsOneWidget);
      expect(
          find.descendant(
              of: _sheet, matching: find.widgetWithText(ListTile, name)),
          findsOneWidget);
      expect(
          tester
              .widget<HomeLineDetails>(find.byType(HomeLineDetails))
              .line
              .target
              .value,
          name.split(':').first);
      expect(tester.widget<TextField>(field).controller!.text, 'host-');
      expect(scroll.offset, offset);
    }
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(420, 840);
    await tester.pumpAndSettle();
    expect(find.byType(HomeLineDetails), findsOneWidget);
    await tester.tap(find.byType(BackButton));
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(field).controller!.text, 'host-');
    expect(scroll.offset, offset);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(_sheet, findsNothing);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'wide search offers a safe first result without retargeting actions',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(832, 752);
    addTearDown(tester.view.reset);
    disableMotion(tester);
    final owner = trafficOwner('7');
    RuntimeConfigView rows(List<String> hosts) => trafficSnapshot(owner, [
          for (final host in hosts)
            (
              host: host,
              exit: 'DIRECT',
              sent: 120,
              received: 250,
              concern: false,
              probe: false
            ),
        ]);
    var snapshot = rows(['start.test', 'files.test', 'files.test']);
    await tester.pumpWidget(_panel(
        AppLanguage.zh,
        1.3,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
            owner: owner,
            minimumStateVersion: targetFixtureVersion,
            liveWorkspace: true,
            read: (_) async => snapshot,
            readLiveConnectionTelemetry: (_) async =>
                AndroidLiveConnectionTelemetry(
                    producerEpoch: _producer, capturedMs: 1),
            closeConnection: (owner, epoch, id) =>
                fail('search must never close a connection'),
          ),
        ]))));
    await tester.pumpAndSettle();
    final row = _row('start.test:443');
    await tester.ensureVisible(row);
    await tester.pumpAndSettle();
    await tester.tap(row);
    await tester.pumpAndSettle();

    final detail = find.byType(HomeLineDetails);
    final search =
        find.descendant(of: _sheet, matching: find.byType(TextField));
    final close = find.byKey(const Key('network-line-close-connection'));
    final open = find.text('查看首条结果');
    expect(close, findsOneWidget);
    await tester.enterText(search, 'files');
    await tester.pumpAndSettle();
    expect(detail, findsNothing);
    expect(close, findsNothing);
    expect(find.text('找到 2 条线路'), findsOneWidget);
    expect(open.hitTestable(), findsOneWidget);
    await tester.tap(open);
    await tester.pumpAndSettle();
    expect(tester.widget<HomeLineDetails>(detail).line.observation.id,
        'activity-1');
    expect(close, findsOneWidget);
    // Simulate a replaced observation while a search is active.
    snapshot = rows(['start.test', 'files-new.test', 'files.test']);
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    expect(close, findsNothing);
    expect(detail, findsNothing);
    expect(open.hitTestable(), findsOneWidget);
    // Don't deliver an in-flight tap to a replacement result.
    final gesture = await tester.startGesture(tester.getCenter(open));
    snapshot = rows(['start.test', 'files-later.test', 'files.test']);
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    await gesture.up();
    await tester.pumpAndSettle();
    expect(detail, findsNothing);
    expect(close, findsNothing);
    final tile = find.widgetWithText(ListTile, 'files-later.test:443');
    await tester.ensureVisible(tile);
    await tester.pumpAndSettle();
    final rowGesture = await tester.startGesture(tester.getCenter(tile));
    snapshot = rows(['start.test', 'files-different.test', 'files.test']);
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    await rowGesture.up();
    await tester.pumpAndSettle();
    expect(detail, findsNothing);
    expect(close, findsNothing);
    await tester.enterText(search, 'missing');
    await tester.pumpAndSettle();
    expect(open, findsNothing);
    expect(find.text('没有匹配的记录'), findsOneWidget);
    await tester.tap(find.text('清空搜索'));
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller!.text, isEmpty);
    expect(detail, findsNothing);
    expect(find.text('选择左侧的线路查看详情'), findsOneWidget);
    snapshot = rows([]);
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    expect(open, findsNothing);
    expect(find.text('暂无近期线路'), findsOneWidget);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('wide connection inspector clears a removed selection in place',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(760, 900);
    addTearDown(tester.view.reset);
    disableMotion(tester);
    final owner = trafficOwner('7');
    var snapshot = _snapshot(owner);
    var captured = 0;
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
            owner: owner,
            minimumStateVersion: targetFixtureVersion,
            liveWorkspace: true,
            read: (_) async => snapshot,
            readLiveConnectionTelemetry: (_) async =>
                AndroidLiveConnectionTelemetry(
                    producerEpoch: _producer,
                    capturedMs: ++captured,
                    throughput: (upBytesPerSec: captured, downBytesPerSec: 0),
                    owners: {'activity-0': _browser}),
          ),
        ]))));
    await tester.pumpAndSettle();
    final row = _row('stream.example:443');
    await tester.ensureVisible(row);
    await tester.pumpAndSettle();
    await tester.tap(row);
    await tester.pumpAndSettle();

    final detail = find.byType(HomeLineDetails);
    String target() => tester.widget<HomeLineDetails>(detail).line.target.value;
    expect(target(), 'stream.example');
    final searchField =
        find.descendant(of: _sheet, matching: find.byType(TextField));
    await tester.enterText(searchField, 'example');
    await tester.pumpAndSettle();
    final inventory =
        find.descendant(of: _sheet, matching: find.byType(ListView));
    final unchangedList = tester.widget<ListView>(inventory);
    final diagnosis =
        find.descendant(of: detail, matching: find.byType(TargetDiagnosisCard));
    final originalDiagnosis = tester.widget<TargetDiagnosisCard>(diagnosis);
    final before = captured;
    for (var tick = 0; tick < 3; tick++) {
      snapshot = _snapshot(owner);
      await tester.pump(const Duration(seconds: 8));
      await tester.pumpAndSettle();
      expect(tester.widget<ListView>(inventory), same(unchangedList));
      expect(tester.widget<TargetDiagnosisCard>(diagnosis),
          same(originalDiagnosis));
    }
    expect(captured, before + 3);
    snapshot = _snapshot(owner, includeStream: false);
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    expect(find.byKey(_detailKey), findsOneWidget);
    const ended = 'This connection ended or is outside the current filter';
    final search =
        find.descendant(of: _sheet, matching: find.byType(TextField));
    final download = find.descendant(
        of: _sheet, matching: find.text('download.example:443'));
    expect(detail, findsNothing);
    expect(find.text(ended), findsOneWidget);
    expect(
        find.byKey(const Key('network-line-close-connection')), findsNothing);
    await tester.tap(download);
    await tester.pumpAndSettle();
    expect(target(), 'download.example');

    snapshot = _snapshot(owner);
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    await tester.enterText(search, 'stream.example');
    await tester.pumpAndSettle();
    expect(find.text(ended), findsNothing);
    expect(find.text('1 matching connection'), findsOneWidget);
    expect(detail, findsNothing);
    await tester.testTextInput.receiveAction(TextInputAction.search);
    await tester.pumpAndSettle();
    expect(detail, findsNothing);
    await tester.enterText(search, '');
    await tester.pumpAndSettle();
    expect(detail, findsNothing);
    await tester.tap(download);
    await tester.pumpAndSettle();
    expect(target(), 'download.example');

    tester.view.physicalSize = const Size(540, 900);
    await tester.pumpAndSettle();
    expect(find.byKey(_detailKey), findsNothing);
    expect(target(), 'download.example');
    tester.view.physicalSize = const Size(760, 900);
    await tester.pumpAndSettle();
    snapshot = trafficSnapshot(owner, const []);
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    expect(detail, findsNothing);
    expect(find.byKey(_detailKey), findsOneWidget);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('an open empty full map follows the current observations',
      (tester) async {
    disableMotion(tester);
    final owner = trafficOwner('7');
    var snapshot = trafficSnapshot(owner, const []);
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              liveWorkspace: true,
              onProbePaths: () {},
              read: (_) async => snapshot),
        ]))));
    await tester.pumpAndSettle();
    final button = find.text('Full map');
    await tester.ensureVisible(button);
    await tester.pumpAndSettle();
    await tester.tap(button);
    await tester.pumpAndSettle();
    final fullscreen = find.byKey(const Key('atlas-fullscreen'));
    final route = tester.element(fullscreen);
    final waiting = find.descendant(
        of: fullscreen, matching: find.text('Waiting for access records'));
    final graph = find.descendant(
        of: fullscreen, matching: find.byType(AccessPathCircuit));
    expect(waiting, findsOneWidget);
    expect(graph, findsNothing);
    snapshot = _snapshot(owner);
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    expect(tester.element(fullscreen), same(route));
    final map = tester.widget<AccessPathCircuit>(graph);
    expect(map.paths, hasLength(2));
    expect(
        map.paths.map((path) => (path.destination, path.direct, path.relay)),
        unorderedEquals([
          ('download.example:443', false, 'Edge West'),
          ('stream.example:443', true, 'Direct'),
        ]));
    expect(waiting, findsNothing);
    snapshot = trafficSnapshot(owner, const []);
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    expect(tester.element(fullscreen), same(route));
    expect(waiting, findsOneWidget);
    expect(graph, findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'stalled and out-of-order telemetry cannot freeze or rewind the live map',
      (tester) async {
    disableMotion(tester);
    final owner = trafficOwner('7');
    final snapshot = _snapshot(owner);
    final stalled = Completer<LiveConnectionTelemetrySnapshot?>();
    var calls = 0;
    AndroidLiveConnectionTelemetry sample(int tick) =>
        AndroidLiveConnectionTelemetry(
            producerEpoch: _producer,
            capturedMs: tick,
            throughput: (upBytesPerSec: tick, downBytesPerSec: 0),
            owners: {'activity-0': tick < 10 ? _browser : _video});
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              liveWorkspace: true,
              read: (_) async => snapshot,
              readLiveConnectionTelemetry: (_) {
                calls++;
                return calls == 1
                    ? stalled.future
                    : Future.value(sample(calls == 3 ? 9 : 12));
              }),
        ]))));
    await tester.pumpAndSettle();
    final panel =
        tester.widget<HomeLiveConnections>(find.byType(HomeLiveConnections));
    await tester.pump(const Duration(seconds: 9));
    await tester.pump(const Duration(seconds: 2));
    await tester.pumpAndSettle();
    expect(calls, greaterThanOrEqualTo(2));
    expect(panel.liveTelemetry!.value!.capturedMs, 12);
    stalled.complete(sample(7));
    await tester.pump(const Duration(seconds: 2));
    await tester.pumpAndSettle();
    expect(panel.liveTelemetry!.value!.owners['activity-0'], _video);
    expect(panel.throughput!.value, hasLength(1));
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'a slow telemetry poll does not overlap or block OP110 and a covered route stops polling',
      (tester) async {
    disableMotion(tester);
    final owner = trafficOwner('7');
    final snapshot = _snapshot(owner);
    final pending = Completer<LiveConnectionTelemetrySnapshot?>();
    var reads = 0, polls = 0;
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              liveWorkspace: true,
              read: (_) async {
                reads++;
                return snapshot;
              },
              readLiveConnectionTelemetry: (_) {
                polls++;
                return polls == 2
                    ? pending.future
                    : Future.value(AndroidLiveConnectionTelemetry(
                        producerEpoch: _producer, capturedMs: polls));
              }),
        ]))));
    await tester.pumpAndSettle();
    expect((reads, polls), (1, 1));
    await tester.pump(const Duration(seconds: 2));
    expect((reads, polls), (1, 2));
    await tester.pump(const Duration(seconds: 6));
    expect((reads, polls), (2, 2));
    final navigator =
        Navigator.of(tester.element(find.byType(HomeTrafficOverview)));
    unawaited(navigator
        .push<void>(MaterialPageRoute(builder: (_) => const Scaffold())));
    await tester.pumpAndSettle();
    pending.complete(null);
    await tester.pump(const Duration(seconds: 16));
    expect((reads, polls), (2, 2));
    navigator.pop();
    await tester.pumpAndSettle();
    expect((reads, polls), (3, 3));
    await tester.pump(const Duration(seconds: 2));
    expect((reads, polls), (3, 4));
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'one granted proxy-to-direct fallback opens the wins sheet and reports its source in connection detail',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(980, 900);
    addTearDown(tester.view.reset);
    disableMotion(tester);
    final owner = trafficOwner('7');
    final grant = 'sha256:${'a' * 64}';
    var snapshot = trafficSnapshot(owner, [
      (
        host: 'app.example',
        exit: 'DIRECT',
        sent: 40,
        received: 160,
        concern: false,
        probe: false
      ),
    ], rerouted: {
      'app.example': RuntimeRouteDecisionView(
          originalAdapter: 'Gateway',
          reason: RuntimeRouteChangeReason.fallback,
          grantSha256: grant),
    });
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              liveWorkspace: true,
              read: (_) async => snapshot,
              readLiveConnectionTelemetry: (_) async =>
                  LiveConnectionTelemetrySnapshot(
                      producerEpoch: _producer, capturedMs: 1)),
        ]))));
    await tester.pumpAndSettle();
    final impact = find.byKey(const Key('live-connections-impact-report'));
    await tester.ensureVisible(impact);
    await tester.tap(impact);
    await tester.pumpAndSettle();
    final wins = find.byKey(const Key('routing-wins-view-all'));
    await tester.ensureVisible(wins);
    await tester.tap(wins);
    await tester.pumpAndSettle();
    Finder inside(Finder view, String label) =>
        find.descendant(of: view, matching: find.text(label));
    final winsSheet = _sheet.last;
    expect(inside(winsSheet, '1 reroute this session'), findsOneWidget);
    expect(inside(winsSheet, 'Backup path'), findsOneWidget);
    expect(inside(winsSheet, 'Gateway → Direct'), findsOneWidget);
    Navigator.of(tester.element(winsSheet)).pop();
    await tester.pumpAndSettle();
    Navigator.of(tester.element(_sheet)).pop();
    await tester.pumpAndSettle();
    final row = _row('app.example:443');
    await tester.ensureVisible(row);
    await tester.pumpAndSettle();
    await tester.tap(row);
    await tester.pumpAndSettle();
    final detail = find.byType(HomeLineDetails);
    expect(inside(detail, 'Selected by NetPilot'), findsOneWidget);
    expect(inside(detail, 'Backup path'), findsOneWidget);
    expect(
        inside(detail,
            'The first path could not connect. This connection used a backup.'),
        findsOneWidget);
    expect(inside(detail, 'Routing source unconfirmed'), findsNothing);
    Navigator.of(tester.element(_sheet)).pop();
    await tester.pumpAndSettle();
    snapshot = trafficSnapshot(owner, [
      (
        host: 'app.example',
        exit: 'DIRECT',
        sent: 40,
        received: 160,
        concern: false,
        probe: false
      ),
      (
        host: 'warm.example',
        exit: 'DIRECT',
        sent: 30,
        received: 120,
        concern: false,
        probe: false
      ),
    ], rerouted: {
      'app.example': RuntimeRouteDecisionView(
          originalAdapter: 'Gateway',
          reason: RuntimeRouteChangeReason.fallback,
          grantSha256: grant),
      'warm.example': RuntimeRouteDecisionView(
          originalAdapter: 'Gateway', grantSha256: grant),
    });
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    await tester.ensureVisible(wins);
    await tester.pumpAndSettle();
    expect(wins.hitTestable(), findsOneWidget);
    await tester.tap(wins);
    await tester.pumpAndSettle();
    expect(inside(_sheet, '2 reroutes this session'), findsOneWidget);
    expect(inside(_sheet, 'Approved route'), findsOneWidget);
    expect(inside(_sheet, 'Transfer history'), findsNothing);
    Navigator.of(tester.element(_sheet)).pop();
    await tester.pumpAndSettle();
    final warm = _row('warm.example:443');
    await tester.ensureVisible(warm);
    await tester.pumpAndSettle();
    await tester.tap(warm);
    await tester.pumpAndSettle();
    expect(
        inside(detail,
            'NetPilot selected this path under the routing permission for this connection.'),
        findsOneWidget);
    expect(inside(detail, 'Backup path'), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'session wins survive row rotation, count each reroute once and reset on a new producer',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(980, 900);
    addTearDown(tester.view.reset);
    disableMotion(tester);
    final owner = trafficOwner('7');
    final first = trafficSnapshot(owner, [
      for (final name in ['rescue', 'learned', 'trial'])
        (
          host: '$name.example',
          exit: 'DIRECT',
          sent: 100,
          received: 500,
          concern: false,
          probe: false
        ),
    ], rerouted: {
      'rescue.example': const RuntimeRouteDecisionView(
          originalAdapter: 'Exit A', reason: RuntimeRouteChangeReason.fallback),
      'learned.example': const RuntimeRouteDecisionView(
          originalAdapter: 'Exit B',
          reason: RuntimeRouteChangeReason.transferComparison),
      'trial.example': const RuntimeRouteDecisionView(
          originalAdapter: 'Exit C', reason: RuntimeRouteChangeReason.trial),
    });
    var snapshot = first;
    var producer = _producer;
    var rate = 1250000, tick = 0;
    await tester.pumpWidget(_panel(
        AppLanguage.en,
        1,
        Scaffold(
            body: ListView(children: [
          HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              liveWorkspace: true,
              read: (_) async => snapshot,
              readLiveConnectionTelemetry: (_) async =>
                  LiveConnectionTelemetrySnapshot(
                      producerEpoch: producer,
                      capturedMs: ++tick,
                      throughput: (upBytesPerSec: 0, downBytesPerSec: rate))),
        ]))));
    await tester.pumpAndSettle();
    final link = find.text('View 2 recent decisions ›');
    await tester.ensureVisible(link);
    await tester.pumpAndSettle();
    expect(link.hitTestable(), findsOneWidget);
    await tester.tap(link);
    await tester.pumpAndSettle();
    final sheet = find.byType(BottomSheet);
    Finder inside(String text) =>
        find.descendant(of: sheet, matching: find.text(text));
    expect(inside('2 reroutes this session'), findsOneWidget);
    expect(inside('Peak measured download: 10.0 Mbps'), findsNothing);
    expect(inside('Approved trials: 1'), findsOneWidget);
    expect(inside('Exit A → Direct'), findsOneWidget);
    expect(inside('trial.example:443'), findsNothing);
    expect(inside('Backup path'), findsOneWidget);
    snapshot = trafficSnapshot(owner, []);
    rate = 10;
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    expect(inside('rescue.example:443'), findsOneWidget);
    expect(inside('Peak measured download: 10.0 Mbps'), findsNothing);
    expect(inside('Approved trials: 1'), findsOneWidget);
    Navigator.of(tester.element(sheet)).pop();
    await tester.pumpAndSettle();
    final reroutes = find.text('View routes');
    await tester.ensureVisible(reroutes);
    await tester.pumpAndSettle();
    await tester.tap(reroutes);
    await tester.pumpAndSettle();
    expect(inside('NetPilot routes'), findsOneWidget);
    expect(inside('View 2 recent decisions ›'), findsOneWidget);
    Navigator.of(tester.element(sheet)).pop();
    await tester.pumpAndSettle();
    await tester.ensureVisible(link);
    await tester.pumpAndSettle();
    expect(link.hitTestable(), findsOneWidget);
    await tester.tap(link);
    await tester.pumpAndSettle();
    snapshot = first;
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    expect(inside('2 reroutes this session'), findsOneWidget);
    producer = 'rm1:${'e' * 32}:1';
    await tester.pump(const Duration(seconds: 8));
    await tester.pumpAndSettle();
    expect(inside('rescue.example:443'), findsNothing);
    expect(inside('No verified observations'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'home samples only fresh foreground telemetry and resets when authority is lost',
      (tester) async {
    disableMotion(tester);
    final owner = trafficOwner('7');
    final snapshot = _snapshot(owner, learned: true);
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1070, 900);
    addTearDown(tester.view.reset);
    var reads = 0, coreReads = 0;
    String producer = _producer;
    Future<LiveConnectionTelemetrySnapshot> telemetry(
            RuntimeEvidenceOwner _) async =>
        LiveConnectionTelemetrySnapshot(
          producerEpoch: producer,
          capturedMs: ++reads,
          activeCount: 20 + reads,
          connections: {
            'activity-0': (upload: reads * 102400, download: reads * 16777216),
          },
          movingConnections: const {'activity-0'},
          sessionTraffic: (upload: reads * 1000, download: reads * 2000),
          throughput: (upBytesPerSec: reads, downBytesPerSec: 1000 * reads),
          owners: const {'activity-0': _browser},
        );
    Future<void> show(bool connected) async {
      await tester.pumpWidget(_panel(
          AppLanguage.en,
          1.0,
          Scaffold(
              body: ListView(children: [
            HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: targetFixtureVersion,
              liveWorkspace: true,
              snapshotAuthorityConfirmed: connected,
              read: (_) async {
                coreReads++;
                return snapshot;
              },
              readLiveConnectionTelemetry: telemetry,
            ),
          ]))));
      await tester.pumpAndSettle();
    }

    final graph = find.byType(ThroughputSparkline);
    await show(true);
    expect(reads, 1);
    expect(graph, findsNothing);
    expect(find.byType(FastestRouteInsightsCard), findsOneWidget);
    expect(find.textContaining('Download measurements favored Edge West'),
        findsOneWidget);
    final circuit =
        tester.widget<AccessPathCircuit>(find.byType(AccessPathCircuit));
    // A single exit no longer needs an intrinsic-height placeholder.
    // Check identity of the actual grid and of every keyed node tile.
    final grid = find.byKey(const ValueKey('live-exit-grid'));
    final beforeGrid = tester.widget<Column>(grid);
    final tiles =
        find.descendant(of: grid, matching: find.byType(KeyedSubtree));
    final beforeTiles = tester.widgetList<KeyedSubtree>(tiles).toList();
    expect(beforeTiles, isNotEmpty);
    await tester.pump(const Duration(seconds: 2));
    await tester.pumpAndSettle();
    expect(tester.widget<AccessPathCircuit>(find.byType(AccessPathCircuit)),
        same(circuit));
    expect(tester.widget<Column>(grid), same(beforeGrid));
    expect(tester.widgetList<KeyedSubtree>(tiles),
        orderedEquals(beforeTiles.map(same)));
    expect(
        find.text('22 active now · 1 rerouted this session'), findsOneWidget);
    expect(find.text('↑ 200.0 KB'), findsOneWidget);
    expect(tester.widget<ThroughputSparkline>(graph).samples.length, 2);
    final home =
        tester.widget<HomeLiveConnections>(find.byType(HomeLiveConnections));
    final pilot = find.byTooltip('Session traffic total');
    expect(pilot, findsOneWidget);
    final priorText = tester
        .widget<Text>(
            find.descendant(of: pilot, matching: find.byType(Text)).first)
        .data;
    await tester.pump(const Duration(seconds: 2));
    await tester.pumpAndSettle();
    expect(tester.widget<HomeLiveConnections>(find.byType(HomeLiveConnections)),
        same(home));
    expect(
        tester
            .widget<Text>(
                find.descendant(of: pilot, matching: find.byType(Text)).first)
            .data,
        isNot(priorText));
    expect(tester.widget<ThroughputSparkline>(graph).samples.length, 3);
    expect(coreReads, 1);
    producer = 'rm1:${'c' * 32}:1';
    await tester.pump(const Duration(seconds: 2));
    await tester.pumpAndSettle();
    expect(graph, findsNothing);
    expect(find.byType(HomeConnectionOwnerBadge), findsNothing);
    expect(find.byType(FastestRouteInsightsCard), findsNothing);
    await tester.pump(const Duration(seconds: 2));
    await tester.pumpAndSettle();
    expect(tester.widget<ThroughputSparkline>(graph).samples.length, 2);
    await show(false);
    final disconnectedReads = reads;
    await tester.pump(const Duration(seconds: 24));
    expect(reads, disconnectedReads);
    expect(graph, findsNothing);
    await show(true);
    expect(reads, disconnectedReads + 1);
    expect(graph, findsNothing);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    await tester.pump(const Duration(seconds: 24));
    expect(reads, disconnectedReads + 1);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpAndSettle();
    expect(reads, disconnectedReads + 2);
    expect(graph, findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });
}
