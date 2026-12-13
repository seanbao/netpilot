import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/access_path_map.dart';
import 'package:netpilot/activity/target_evidence_presentation.dart';
import 'package:netpilot/activity/target_recent_result.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models/runtime_models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';

import 'package:netpilot/design/experience_components.dart';
import 'support/target_evidence_fixtures.dart';

Finder _paintLayer(String name) => find.byWidgetPredicate(
      (widget) =>
          widget is CustomPaint &&
          widget.painter.runtimeType.toString() == name,
    );

void main() {
  for (final language in AppLanguage.values) {
    testWidgets(
        'unverified destinations keep a neutral overview ${language.name}',
        (tester) async {
      await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: SingleChildScrollView(
                      child: AccessPathMap(
            liveSession: true,
            startInOverview: true,
            targets: [
              for (final target in [targetFixtureIdentity, targetFixtureOther])
                (
                  identity: target,
                  result: const TargetRecentPresentation('Unconfirmed',
                      TargetResultCategory.unconfirmed, Icons.help_outline)
                ),
            ],
          ))))));
      await tester.pumpAndSettle();
      final pill = tester.widget<ExperienceStatusPill>(find
          .descendant(
              of: find.byKey(const Key('access-map-overview')),
              matching: find.byType(ExperienceStatusPill))
          .first);
      expect(
          pill.label,
          language == AppLanguage.zh
              ? '已读记录中暂无异常 · 2 个目标待确认'
              : 'No issues flagged in these records · 2 destinations unverified');
      expect(pill.tone, ExperienceTone.neutral);
    });
  }

  testWidgets('circuit retains its backdrop and plays only topology bursts',
      (tester) async {
    AccessCircuitPath path(String destination,
            {bool active = true, int? sample = 1}) =>
        (
          destination: destination,
          compactDestination: destination,
          relay: 'Exit A',
          relayDetail: 'Recent',
          color: NetPilotTheme.brand,
          active: active,
          packet: active && sample != null ? (destination, sample) : null,
          direct: false,
          problematic: false,
          rerouted: false,
          onRelay: null,
          onDestination: () {},
        );
    Widget app(List<AccessCircuitPath> paths,
            {String filter = 'all', Set<AccessCircuitTopology>? topology}) =>
        AppStringsScope(
          language: AppLanguage.en,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            home: Scaffold(
              body: AccessPathCircuit(
                paths: paths,
                motionScope: filter,
                motionTopology: topology,
                deviceLabel: 'Device apps',
                deviceDetail: 'Recent',
                engineLabel: 'Rules engine',
                engineDetail: 'In session',
                height: 170,
              ),
            ),
          ),
        );
    final backdrop = _paintLayer('_CircuitPainter');
    final comet = _paintLayer('_CircuitCometPainter');
    final idle = path('idle.example', sample: null);
    await tester.pumpWidget(app([idle]));
    expect(comet, findsNothing);
    expect(tester.hasRunningAnimations, isFalse);
    await tester.tap(find.text('idle.example'));
    await tester.pump();
    expect(comet, findsOneWidget);
    await tester.pump(const Duration(milliseconds: 1349));
    expect(comet, findsOneWidget);
    await tester.pump(const Duration(milliseconds: 1));
    await tester.pump(const Duration(microseconds: 1));
    expect(comet, findsNothing);
    expect(tester.binding.hasScheduledFrame, isFalse);
    await tester.pumpWidget(app([path('idle.example', sample: 2)]));
    expect(comet, findsOneWidget);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    await tester.pump();
    expect(comet, findsNothing);
    await tester.pumpWidget(app([path('idle.example', sample: 3)]));
    expect(tester.hasRunningAnimations, isFalse);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pump();
    expect(tester.hasRunningAnimations, isFalse);
    final paths = [path('one.example'), path('two.example')];
    await tester.pumpWidget(app(paths));
    expect(comet, findsOneWidget);
    final staticPaint = tester.renderObject<RenderCustomPaint>(backdrop);
    final boundary = staticPaint.parent! as RenderRepaintBoundary;
    final picture = boundary.debugLayer!.firstChild;
    expect(picture, isA<PictureLayer>());
    await tester.pump(const Duration(milliseconds: 390));
    expect(boundary.debugLayer!.firstChild, same(picture));

    final oldBackdrop = tester.widget<CustomPaint>(backdrop).painter!;
    final oldComet = tester.widget<CustomPaint>(comet).painter!;
    await tester.pumpWidget(app([path('one.example'), path('two.example')]));
    expect(
        tester
            .widget<CustomPaint>(backdrop)
            .painter!
            .shouldRepaint(oldBackdrop),
        isFalse);
    expect(tester.widget<CustomPaint>(comet).painter!.shouldRepaint(oldComet),
        isFalse);
    await tester.pumpAndSettle();
    expect(boundary.debugLayer!.firstChild, same(picture));

    await tester
        .pumpWidget(app([path('two.example', active: false), paths[0]]));
    expect(comet, findsNothing);
    final allPaths = [...paths, path('third.example')];
    final fullTopology = <AccessCircuitTopology>{
      for (final path in allPaths)
        (
          destination: path.destination,
          relay: path.relay,
          rerouted: path.rerouted,
          problematic: path.problematic,
        ),
    };
    await tester.pumpWidget(app(paths, topology: fullTopology));
    expect(comet, findsOneWidget);
    await tester.pumpAndSettle();
    await tester.pumpWidget(
        app([allPaths[2], paths[0]], topology: fullTopology.toSet()));
    expect(comet, findsNothing);
    await tester
        .pumpWidget(app(paths, filter: 'rerouted', topology: fullTopology));
    expect(comet, findsOneWidget);
    await tester.pumpAndSettle();
    await tester
        .pumpWidget(app([paths[0], path('third.example')], filter: 'rerouted'));
    expect(comet, findsOneWidget);
    expect(tester.hasRunningAnimations, isTrue);

    final platform = tester.binding.platformDispatcher;
    platform.accessibilityFeaturesTestValue =
        const FakeAccessibilityFeatures(disableAnimations: true);
    addTearDown(platform.clearAccessibilityFeaturesTestValue);
    await tester.pumpAndSettle();
    expect(comet, findsNothing);
    expect(tester.hasRunningAnimations, isFalse);
    await tester.pumpWidget(app([path('idle.example', sample: 4)]));
    await tester.tap(find.text('idle.example'));
    await tester.pumpAndSettle();
    expect(comet, findsNothing);
    expect(tester.binding.hasScheduledFrame, isFalse);
  });

  testWidgets('shared exits animate only confirmed rerouted groups and lines',
      (tester) async {
    Future<void> finishTransition() async {
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));
    }

    final destinations = [
      for (var index = 0; index < 8; index++)
        TargetIdentityView(
          kind: 'domain',
          value: 'route$index.example',
          port: 443,
          protocol: 'tcp',
          family: 'any',
        ),
    ];
    Widget app() => AppStringsScope(
          language: AppLanguage.zh,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: Scaffold(
              body: AccessPathMap(
                liveSession: true,
                startInOverview: true,
                packetSamples: {
                  for (final id in destinations.skip(3).take(3))
                    id: (id.value, 1)
                },
                routeVisuals: {
                  for (final destination in destinations)
                    destination: (
                      relay: (id: 'proxy:gateway', label: 'Gateway'),
                      lowerRate: false,
                    ),
                },
                targets: [
                  for (final (index, destination) in destinations.indexed)
                    (
                      identity: destination,
                      result: TargetRecentPresentation(
                        '已收发数据',
                        TargetResultCategory.checkPassed,
                        Icons.swap_vert_rounded,
                        path: 'Gateway',
                        routeSource: switch (index) {
                          < 3 => RuntimeRouteSource.yaml,
                          < 6 => RuntimeRouteSource.netpilot,
                          _ => RuntimeRouteSource.unknown,
                        },
                      ),
                    ),
                ],
              ),
            ),
          ),
        );
    await tester.pumpWidget(app());
    await finishTransition();
    final motion = find.byKey(const Key('access-map-reroute-motion'));
    final canvas = find.byKey(const Key('access-map-canvas'));
    final wideReadings = find.byKey(const Key('access-map-wide-readings'));
    final flowLayer = _paintLayer('_FlowPainter');
    final motionLayer = _paintLayer('_RerouteMotionPainter');
    CustomPainter painter(Finder finder) =>
        tester.widget<CustomPaint>(finder).painter!;
    final flow = painter(flowLayer), reroute = painter(motionLayer);
    final boundary = tester.renderObject<RenderCustomPaint>(flowLayer).parent!
        as RenderRepaintBoundary;
    final picture = boundary.debugLayer!.firstChild;
    await tester.pumpWidget(app());
    expect(painter(flowLayer).shouldRepaint(flow), isFalse);
    expect(painter(motionLayer).shouldRepaint(reroute), isFalse);
    expect(boundary.debugLayer!.firstChild, same(picture));
    await tester.pump(const Duration(milliseconds: 17));
    expect(boundary.debugLayer!.firstChild, same(picture));
    final initialCanvas = tester.getRect(canvas);
    expect(tester.getTopLeft(wideReadings).dx, initialCanvas.right);
    expect(find.text('按原配置'), findsOneWidget);
    expect(find.text('NetPilot 选线'), findsOneWidget);
    expect(find.text('原配置 · 经节点'), findsOneWidget);
    expect(find.text('NetPilot 选线 · 经节点'), findsOneWidget);
    expect(find.byKey(const ValueKey('access-map-group-2')), findsOneWidget);
    expect(motion, findsOneWidget);
    expect(tester.hasRunningAnimations, isTrue);
    await tester.tap(find.byKey(const ValueKey('access-map-group-0')));
    await finishTransition();
    expect(motion, findsNothing);
    await tester.tap(find.byKey(const Key('access-map-zoom-out')));
    await finishTransition();

    await tester.tap(find.byKey(const ValueKey('access-map-group-1')));
    await finishTransition();
    expect(tester.getRect(canvas).left, initialCanvas.left);
    expect(tester.getRect(canvas).size, initialCanvas.size);
    expect(motion, findsOneWidget);
    expect(tester.hasRunningAnimations, isTrue);
    expect(find.byKey(ValueKey(('access-map-target', destinations[0]))),
        findsNothing);
    final destination =
        find.byKey(ValueKey(('access-map-target', destinations[3])));
    await tester.tap(destination);
    await finishTransition();
    expect(motion, findsOneWidget);

    final platform = tester.binding.platformDispatcher;
    platform.accessibilityFeaturesTestValue =
        const FakeAccessibilityFeatures(disableAnimations: true);
    addTearDown(platform.clearAccessibilityFeaturesTestValue);
    await tester.pumpAndSettle();
    expect(motion, findsNothing);
    expect(
      tester
          .widget<Text>(
              find.byKey(const Key('access-map-selected-route-source')))
          .data,
      'NetPilot 选线',
    );
    expect(find.text('已收发数据'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('six named relay targets fit a 320 logical pixel canvas',
      (tester) async {
    tester.view.physicalSize = const Size(320, 700);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final visited = <String>[];
    final endpoints = [
      for (var i = 0; i < 6; i++)
        TargetIdentityView(
            kind: 'domain',
            value: 'edge$i.example',
            port: 443,
            protocol: 'tcp',
            family: 'any'),
    ];
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: AccessPathMap(
            onInspectRelay: visited.add,
            routeVisuals: {
              for (final (i, endpoint) in endpoints.indexed)
                endpoint: (
                  relay: (id: 'proxy:$i', label: 'Office gateway $i'),
                  lowerRate: false,
                ),
            },
            targets: [
              for (final (i, endpoint) in endpoints.indexed)
                (
                  identity: endpoint,
                  result: TargetRecentPresentation('Observed',
                      TargetResultCategory.checkPassed, Icons.swap_vert,
                      path: 'Office gateway $i'),
                ),
            ],
          ),
        ),
      ),
    ));
    final hitboxes = <Rect>[];
    for (var i = 0; i < 6; i++) {
      final relay = find.byKey(ValueKey(('access-map-relay', 'proxy:$i')));
      final rect = tester.getRect(relay);
      expect(rect.width, greaterThanOrEqualTo(48));
      expect(hitboxes.any((earlier) => earlier.overlaps(rect)), isFalse);
      hitboxes.add(rect);
      await tester.tap(relay);
    }
    expect(visited, [for (var i = 0; i < 6; i++) 'proxy:$i']);
  });

  testWidgets('a line and its relay open their own inspections',
      (tester) async {
    tester.view.physicalSize = const Size(393, 700);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final lines = <TargetIdentityView>[];
    final relays = <String>[];
    final destinations = <TargetIdentityView>[];
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: AccessPathMap(
            liveSession: true,
            onOpen: destinations.add,
            onInspectLine: lines.add,
            onInspectRelay: relays.add,
            relayConnectionCounts: const {'proxy:Core': 2},
            routeVisuals: {
              targetFixtureOther: (
                relay: (id: 'proxy:Core', label: 'Core'),
                lowerRate: true,
              ),
            },
            targets: const [
              (
                identity: targetFixtureIdentity,
                result: TargetRecentPresentation('Two-way traffic observed',
                    TargetResultCategory.checkPassed, Icons.swap_vert,
                    path: 'Direct'),
              ),
              (
                identity: targetFixtureOther,
                result: TargetRecentPresentation('Two-way traffic observed',
                    TargetResultCategory.checkPassed, Icons.swap_vert,
                    path: 'Core'),
              ),
            ],
          ),
        ),
      ),
    ));
    await tester.pumpAndSettle();
    expect(find.text('Download slowed'), findsOneWidget);
    final device = find.byKey(const Key('access-map-device'));
    final first = find
        .byKey(const ValueKey(('access-map-target', targetFixtureIdentity)));
    final relay =
        find.byKey(const ValueKey(('access-map-relay', 'proxy:Core')));
    expect(find.descendant(of: relay, matching: find.text('Core')),
        findsOneWidget);
    expect(
        find.descendant(of: relay, matching: find.text('2')), findsOneWidget);
    expect(
        tester.getCenter(device).dy, greaterThan(tester.getCenter(relay).dy));
    expect(tester.getCenter(relay).dy, greaterThan(tester.getCenter(first).dy));
    final plot = tester.getRect(find.byKey(const Key('access-map-canvas')));
    final stamp = tester.getRect(relay);
    for (var x = plot.left + 6; x < stamp.left && lines.isEmpty; x += 6) {
      await tester.tapAt(Offset(x, stamp.center.dy));
    }
    expect(lines, [targetFixtureIdentity]);
    expect(destinations, isEmpty);
    await tester.tap(relay);
    expect(relays, ['proxy:Core']);
    expect(lines, hasLength(1));
  });

  testWidgets(
      'swiping changes destination groups and keeps the device fixed at the bottom',
      (tester) async {
    tester.view.physicalSize = const Size(393, 700);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final opened = <TargetIdentityView>[];
    final more = [
      for (var i = 0; i < 5; i++)
        TargetIdentityView(
            kind: 'domain',
            value: 'route$i.example',
            port: 443,
            protocol: 'tcp',
            family: 'any'),
    ];
    const unknown = TargetRecentPresentation('Access unconfirmed',
        TargetResultCategory.unconfirmed, Icons.info_outline);
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          theme: NetPilotTheme.data(),
          home: Scaffold(
            body: AccessPathMap(onOpen: opened.add, targets: [
              const (
                identity: targetFixtureIdentity,
                result: TargetRecentPresentation(
                    'TLS check passed',
                    TargetResultCategory.checkPassed,
                    Icons.check_circle_outline,
                    path: 'Direct')
              ),
              const (
                identity: targetFixtureOther,
                result: unknown,
              ),
              for (final identity in more)
                (
                  identity: identity,
                  result: TargetRecentPresentation('Access unconfirmed',
                      TargetResultCategory.unconfirmed, Icons.info_outline,
                      path: identity.value),
                ),
            ]),
          )),
    ));
    final first = find
        .byKey(const ValueKey(('access-map-target', targetFixtureIdentity)));
    final second =
        find.byKey(const ValueKey(('access-map-target', targetFixtureOther)));
    final device = find.byKey(const Key('access-map-device'));
    final origin = tester.getCenter(device);
    final canvas = find.byKey(const Key('access-map-canvas'));
    expect(find.text('Observed path · Direct'), findsOneWidget);
    await tester.drag(canvas, const Offset(-100, 0));
    await tester.pumpAndSettle();
    expect(first, findsNothing);
    expect(find.text('7 / 7'), findsOneWidget);
    expect(tester.getCenter(device), origin);
    expect(opened, isEmpty);
    await tester.drag(canvas, const Offset(100, 0));
    await tester.pumpAndSettle();
    expect(first, findsOneWidget);
    expect(tester.getCenter(device), origin);
    await tester.tap(second);
    await tester.pumpAndSettle();
    expect(
        tester
            .widget<Text>(find.byKey(const Key('access-map-selected-path')))
            .data,
        'No route recorded');
    expect(opened, isEmpty);
    await tester.tap(find.byKey(const Key('access-map-open')));
    expect(opened, [targetFixtureOther]);
  });

  testWidgets(
      'similar connections expand by tap or pinch without hiding faults',
      (tester) async {
    tester.view.physicalSize = const Size(393, 720);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final destinations = [
      for (var i = 0; i < 7; i++)
        TargetIdentityView(
            kind: 'domain',
            value: 'direct$i.example',
            port: 443,
            protocol: 'tcp',
            family: 'any'),
    ];
    final opened = <TargetIdentityView>[];
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: AccessPathMap(
            liveSession: true,
            onInspectLine: opened.add,
            targets: [
              for (final id in destinations)
                (
                  identity: id,
                  result: const TargetRecentPresentation(
                      'Two-way traffic observed',
                      TargetResultCategory.checkPassed,
                      Icons.swap_vert,
                      path: 'Direct'),
                ),
              const (
                identity: targetFixtureIdentity,
                result: TargetRecentPresentation('Needs attention',
                    TargetResultCategory.needsAttention, Icons.error_outline,
                    path: 'Direct'),
              ),
            ],
          ),
        ),
      ),
    ));
    final group = find.byKey(const ValueKey('access-map-group-0'));
    final fault = find
        .byKey(const ValueKey(('access-map-target', targetFixtureIdentity)));
    expect(
        find.descendant(
            of: find.byKey(const ValueKey(
                ('access-map-legend', TargetResultCategory.needsAttention))),
            matching: find.byIcon(Icons.error_outline_rounded)),
        findsOneWidget);
    final first =
        find.byKey(ValueKey(('access-map-target', destinations.first)));
    final second = find.byKey(ValueKey(('access-map-target', destinations[1])));
    final ghost = find.byKey(const Key('access-map-zoom-ghost'));
    final zoomOut = find.byKey(const Key('access-map-zoom-out'));
    final canvas = find.byKey(const Key('access-map-canvas'));
    final overviewSize = tester.getSize(canvas);
    expect(group, findsOneWidget);
    expect(fault, findsOneWidget);
    expect(first, findsNothing);
    final groupCenter = tester.getCenter(group);
    await tester.tap(group);
    await tester.pump();
    expect(ghost, findsOneWidget);
    final grid = _paintLayer('_FlowGridPainter');
    expect(grid, findsOneWidget);
    expect(find.descendant(of: ghost, matching: grid), findsNothing);
    expect(tester.getSize(canvas), overviewSize);
    expect(tester.getCenter(second).dx, closeTo(groupCenter.dx, 1));
    await tester.pump(const Duration(milliseconds: 55));
    final mid = tester.getCenter(second).dx;
    expect(mid, greaterThan(groupCenter.dx + 1));
    await tester.pumpAndSettle();
    expect(ghost, findsNothing);
    expect(tester.getCenter(second).dx, greaterThan(mid + 1));
    expect(first, findsOneWidget);
    expect(fault, findsNothing);
    expect(zoomOut, findsOneWidget);
    expect(tester.getSize(canvas), overviewSize);
    await tester.tap(second);
    await tester.pumpAndSettle();
    await tester.tap(zoomOut);
    await tester.pump();
    expect(ghost, findsOneWidget);
    await tester.pumpAndSettle();
    expect(group, findsOneWidget);
    expect(tester.getCenter(group).dx, closeTo(groupCenter.dx, 1));
    expect(ghost, findsNothing);
    final center = tester.getCenter(canvas);
    final left = await tester.startGesture(center - const Offset(38, 0));
    final right = await tester.startGesture(center + const Offset(38, 0));
    await left.moveBy(const Offset(-30, 0));
    await right.moveBy(const Offset(30, 0));
    await tester.pumpAndSettle();
    await left.up();
    await right.up();
    expect(first, findsOneWidget);
    expect(zoomOut, findsOneWidget);
    expect(tester.widget<TargetAddress>(find.byType(TargetAddress)).target,
        destinations[1]);
    final afterZoom =
        tester.getCenter(find.byKey(const Key('access-map-canvas')));
    final inwardLeft =
        await tester.startGesture(afterZoom - const Offset(55, 0));
    final inwardRight =
        await tester.startGesture(afterZoom + const Offset(55, 0));
    await inwardLeft.moveBy(const Offset(32, 0));
    await inwardRight.moveBy(const Offset(-32, 0));
    await inwardLeft.up();
    await inwardRight.up();
    await tester.pumpAndSettle();
    expect(group, findsOneWidget);
    expect(fault, findsOneWidget);
    expect(opened, isEmpty);
  });

  testWidgets('reduced motion exposes the selected object immediately',
      (tester) async {
    final oldStrategy = FocusManager.instance.highlightStrategy;
    FocusManager.instance.highlightStrategy =
        FocusHighlightStrategy.alwaysTraditional;
    addTearDown(() => FocusManager.instance.highlightStrategy = oldStrategy);
    final targets = [
      for (var i = 0; i < 7; i++)
        (
          identity: TargetIdentityView(
              kind: 'domain',
              value: 'zoom$i.example',
              port: 443,
              protocol: 'tcp',
              family: 'any'),
          result: const TargetRecentPresentation('Two-way traffic observed',
              TargetResultCategory.checkPassed, Icons.swap_vert,
              path: 'Direct'),
        ),
    ];
    final live = ValueNotifier<List<AccessPathTarget>>(targets);
    addTearDown(live.dispose);
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: MediaQuery(
            data: const MediaQueryData(disableAnimations: true),
            child: ValueListenableBuilder(
              valueListenable: live,
              builder: (_, targets, __) => AccessPathMap(targets: targets),
            ),
          ),
        ),
      ),
    ));
    final group = find.byKey(const ValueKey('access-map-group-0'));
    final member =
        find.byKey(ValueKey(('access-map-target', targets.first.identity)));
    final ghost = find.byKey(const Key('access-map-zoom-ghost'));
    await tester.tap(group);
    await tester.pump();
    await tester.pump();
    expect(member, findsOneWidget);
    expect(tester.widget<InkResponse>(member).focusNode!.hasFocus, isTrue);
    expect(ghost, findsNothing);
    await tester.tap(find.byKey(const Key('access-map-zoom-out')));
    await tester.pump();
    await tester.pump();
    expect(group, findsOneWidget);
    expect(tester.widget<InkResponse>(group).focusNode!.hasFocus, isTrue);
    expect(ghost, findsNothing);

    await tester.tap(group);
    await tester.pumpAndSettle();
    live.value = [
      (
        identity: targets.first.identity,
        result: const TargetRecentPresentation('Needs attention',
            TargetResultCategory.needsAttention, Icons.error_outline,
            path: 'Direct'),
      ),
      ...targets.skip(1),
    ];
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('access-map-zoom-out')), findsNothing);
    expect(tester.widget<TargetAddress>(find.byType(TargetAddress)).target,
        targets.first.identity);
    expect(tester.widget<InkResponse>(member).focusNode!.hasFocus, isTrue);
  });

  testWidgets(
      'an expanded map follows its selected destination into the new group',
      (tester) async {
    final targets = [
      for (var i = 0; i < 8; i++)
        (
          identity: TargetIdentityView(
              kind: 'domain',
              value: 'move$i.example',
              port: 443,
              protocol: 'tcp',
              family: 'any'),
          result: TargetRecentPresentation('Two-way traffic observed',
              TargetResultCategory.checkPassed, Icons.swap_vert,
              path: i < 6 ? 'Direct' : 'Relay'),
        ),
    ];
    final live = ValueNotifier<List<AccessPathTarget>>(targets);
    addTearDown(live.dispose);
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: ValueListenableBuilder(
            valueListenable: live,
            builder: (_, rows, __) => AccessPathMap(targets: rows),
          ),
        ),
      ),
    ));
    Finder marker(int index) =>
        find.byKey(ValueKey(('access-map-target', targets[index].identity)));
    await tester.tap(find.byKey(const ValueKey('access-map-group-0')));
    await tester.pumpAndSettle();
    expect(marker(1), findsOneWidget);
    expect(marker(6), findsNothing);

    live.value = [
      (
        identity: targets.first.identity,
        result: const TargetRecentPresentation('Two-way traffic observed',
            TargetResultCategory.checkPassed, Icons.swap_vert,
            path: 'Relay'),
      ),
      ...targets.skip(1),
    ];
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('access-map-zoom-out')), findsOneWidget);
    expect(marker(0), findsOneWidget);
    expect(marker(1), findsNothing);
    expect(marker(6), findsOneWidget);
    expect(tester.widget<TargetAddress>(find.byType(TargetAddress)).target,
        targets.first.identity);
  });

  testWidgets(
      'a remounted Live map restores explicit selection only for the same scope',
      (tester) async {
    final scope = ValueNotifier<String?>('scope-a');
    addTearDown(scope.dispose);
    final targets = [
      for (var i = 0; i < 7; i++)
        (
          identity: TargetIdentityView(
              kind: 'domain',
              value: 'tab$i.example',
              port: 443,
              protocol: 'tcp',
              family: 'any'),
          result: const TargetRecentPresentation('Two-way traffic observed',
              TargetResultCategory.checkPassed, Icons.swap_vert,
              path: 'Direct'),
        ),
    ];
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: ValueListenableBuilder(
            valueListenable: scope,
            builder: (_, current, __) => current == null
                ? const SizedBox.shrink()
                : AccessPathMap(
                    liveSession: true,
                    selectionScope: current,
                    targets: targets,
                  ),
          ),
        ),
      ),
    ));
    final group = find.byKey(const ValueKey('access-map-group-0'));
    final chosen = targets[1].identity;
    final marker = find.byKey(ValueKey(('access-map-target', chosen)));
    final zoomOut = find.byKey(const Key('access-map-zoom-out'));
    await tester.tap(group);
    await tester.pumpAndSettle();
    await tester.tap(marker);
    await tester.pumpAndSettle();

    scope.value = null;
    await tester.pumpAndSettle();
    scope.value = 'scope-a';
    await tester.pumpAndSettle();
    expect(zoomOut, findsOneWidget);
    expect(tester.widget<TargetAddress>(find.byType(TargetAddress)).target,
        chosen);

    scope.value = null;
    await tester.pumpAndSettle();
    scope.value = 'scope-b';
    await tester.pumpAndSettle();
    expect(group, findsOneWidget);
    expect(zoomOut, findsNothing);
    expect(marker, findsNothing);
  });

  testWidgets(
      'a wide readout keeps the evidence and action alongside each other',
      (tester) async {
    tester.view.physicalSize = const Size(980, 700);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final checked = <TargetIdentityView>[];
    final adjusted = <TargetIdentityView>[];
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: AccessPathMap(
            liveSession: true,
            targets: const [
              (
                identity: targetFixtureIdentity,
                result: TargetRecentPresentation('Needs attention',
                    TargetResultCategory.needsAttention, Icons.error_outline,
                    path: 'Direct'),
              ),
            ],
            lineReadings: (_) =>
                (sent: '1 KB', received: '1.5 MiB', facts: ['4 rate windows']),
            onCheckLine: checked.add,
            onAdjustRouting: adjusted.add,
          ),
        ),
      ),
    ));
    await tester.pumpAndSettle();
    final heading = tester.getRect(find.byType(TargetAddress));
    final facts =
        tester.getRect(find.byKey(const Key('access-map-inline-volumes')));
    final check = find.byKey(const Key('access-map-check-line'));
    final adjust = find.byKey(const Key('access-map-adjust-routing'));
    final canvas = find.byKey(const Key('access-map-canvas'));
    expect(tester.getSize(canvas).height, lessThan(160));
    expect(
        find.byKey(const ValueKey(
            ('access-map-legend', TargetResultCategory.checkPassed))),
        findsNothing);
    expect(facts.left, greaterThan(heading.right));
    expect(facts.top, closeTo(heading.top, 2));
    expect(tester.getRect(check).left, closeTo(facts.left, 2));
    expect(tester.widget<TextButton>(check).style?.backgroundColor?.resolve({}),
        NetPilotTheme.data().colorScheme.primaryContainer);
    expect(tester.widget<TextButton>(adjust).style?.backgroundColor, isNull);
    await tester.tap(check);
    await tester.tap(adjust);
    expect(checked, [targetFixtureIdentity]);
    expect(adjusted, [targetFixtureIdentity]);
  });

  testWidgets('a single line through a relay leaves separate touch areas',
      (tester) async {
    tester.view.physicalSize = const Size(320, 640);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final visited = <String>[];
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: AccessPathMap(
            liveSession: true,
            targets: const [
              (
                identity: targetFixtureIdentity,
                result: TargetRecentPresentation('Data sent and received',
                    TargetResultCategory.checkPassed, Icons.swap_vert_rounded,
                    path: 'Office gateway'),
              ),
            ],
            routeVisuals: {
              targetFixtureIdentity: (
                relay: (id: 'proxy:office', label: 'Office gateway'),
                lowerRate: false,
              ),
            },
            onInspectRelay: visited.add,
          ),
        ),
      ),
    ));
    final canvas = find.byKey(const Key('access-map-canvas'));
    final marker = find
        .byKey(const ValueKey(('access-map-target', targetFixtureIdentity)));
    final relay =
        find.byKey(const ValueKey(('access-map-relay', 'proxy:office')));
    final device = find.byKey(const Key('access-map-device'));
    expect(tester.getSize(canvas).height, lessThan(200));
    expect(tester.getRect(marker).bottom, lessThan(tester.getRect(relay).top));
    expect(tester.getRect(relay).bottom, lessThan(tester.getRect(device).top));
    await tester.tap(relay);
    expect(visited, ['proxy:office']);
    expect(tester.takeException(), isNull);
  });
}
