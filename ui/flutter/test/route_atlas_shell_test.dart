import 'dart:async';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/access_path_map.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/live_connection_telemetry.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/design/experience_navigation.dart';
import 'package:netpilot/design/atlas_viewport.dart';
import 'package:netpilot/diagnostics/runtime_session_scope.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_screen.dart';
import 'package:netpilot/home/home_initial_read.dart';
import 'package:netpilot/home/home_shell.dart';
import 'package:netpilot/home/home_traffic_overview.dart';
import 'package:netpilot/home/throughput_sparkline.dart';

import 'home_traffic_overview_test.dart' show disableMotion;
import 'support/control_v1_test_support.dart';
import 'support/enhancement_cache_fixtures.dart'
    show CacheFixtureClient, CacheIntentStore, cacheRead;
import 'support/product_test_fonts.dart';
import 'support/target_evidence_fixtures.dart';

// Optional 2x PNG exports of the real Flutter widget tree. All traffic is
// synthetic. No native service, DNS resolution or remote icon requests.
const _export = String.fromEnvironment('NETPILOT_ATLAS_PREVIEW');
// 2026-12-12 09:41:00 UTC+8. Core rows use seconds and host samples use ms.
const _sampleUnixSeconds = 1797039660;
const _sampleUnixMs = _sampleUnixSeconds * 1000;
// This single profile was saved shortly before the 08:12 VPN connection.
const _profileSavedAt = _sampleUnixSeconds - 100 * 60;
const _screen = Key('atlas-preview-screen');
const _views = {
  'slab': Size(393, 873),
  'book': Size(780, 840),
  'passport_portrait': Size(602, 852),
  'passport_landscape': Size(852, 602),
  'wide': Size(1140, 760),
  'outer': Size(360, 780),
};

class _Host extends MockNetPilotControlV1Client {
  _Host() : super(hostBinding: testControlV1HostBinding());

  Completer<void>? initialProfiles;
  Completer<void>? initialTunnel;

  @override
  final TargetEvidenceFixtureClient targetEvidenceClient =
      TargetEvidenceFixtureClient();
  final _cache = CacheFixtureClient();
  @override
  CacheFixtureClient get enhancementTargetCache => _cache;
  final _intents = CacheIntentStore();
  @override
  CacheIntentStore get targetOperationIntentClient => _intents;

  // Keep the catalog and detail snapshots on the same sample clock. The
  // shared mock's default timestamp is only a counter starting at 1000.
  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    if (initialProfiles case final gate?) await gate.future;
    final catalog =
        await super.listProfiles(minimumStateVersion: minimumStateVersion);
    final saved = catalog.profiles.single;
    return ProfileListView(
      activeProfileId: catalog.activeProfileId,
      stateVersion: catalog.stateVersion,
      profiles: [
        ProfileSummaryView(
          id: saved.id,
          sourceName: saved.sourceName,
          engine: saved.engine,
          configHash: saved.configHash,
          importedAt: _profileSavedAt,
          updatedAt: _profileSavedAt,
          contentSizeBytes: saved.contentSizeBytes,
          contentSha256: saved.contentSha256,
          nodeCount: saved.nodeCount,
          proxyGroupCount: saved.proxyGroupCount,
          ruleCount: saved.ruleCount,
          warningCount: saved.warningCount,
          active: saved.active,
        ),
      ],
    );
  }

  @override
  Future<ProfileDetailView> getProfileDetail(
    String profileId, {
    required String expectedContentSha256,
    CoreStateVersionView? minimumStateVersion,
  }) async {
    final detail = await super.getProfileDetail(
      profileId,
      expectedContentSha256: expectedContentSha256,
      minimumStateVersion: minimumStateVersion,
    );
    return ProfileDetailView(
      profile: detail.profile,
      updatedAt: _profileSavedAt,
      stateVersion: detail.stateVersion,
    );
  }
}

// The mock host normally reports a 1.2 second session. Supply the elapsed
// sample used in the design while retaining its exact owner and readiness.
class _PreviewBridge extends NetPilotBridge {
  _PreviewBridge(this.host, {required this.beforeFirstSelection})
      : super(controlV1Client: host, inlineProfileSourceName: 'test-inline');
  final _Host host;
  final bool beforeFirstSelection;

  @override
  Future<TunnelStatusView> tunnelStatus() async {
    if (host.initialTunnel case final gate?) await gate.future;
    final value = await super.tunnelStatus();
    if (value.lifecycle.state != TunnelLifecycleStateView.running) return value;
    final runtime = value.runtime;
    final elapsed = beforeFirstSelection
        ? const Duration(seconds: 57)
        : const Duration(hours: 1, minutes: 28, seconds: 36);
    return TunnelStatusView(
      lifecycle: value.lifecycle,
      runtime: TunnelRuntimeView.withEvents(
        transition: runtime.transition,
        hostRuntimeActive: runtime.hostRuntimeActive,
        ingressActive: runtime.ingressActive,
        controlEndpointActive: runtime.controlEndpointActive,
        nativeOwnerConfirmed: runtime.nativeOwnerConfirmed,
        controlEndpoint: runtime.controlEndpoint,
        monitor: runtime.monitor,
        events: runtime.events,
        observedAt: _sampleUnixMs,
        activeSince: _sampleUnixMs - elapsed.inMilliseconds,
        activeElapsedMs: elapsed.inMilliseconds,
      ),
    );
  }
}

// Keep HomeScreen, presenter, session ownership and the production sampler.
// Use fixture data for traffic and access records in this widget test.
class _AtlasController extends HomeController {
  _AtlasController({required super.bridge, required this.routes});

  final List<(String, String, int, int, int)> routes;
  static const balanced = [
    ('github.com', '香港 01', 462 * 1024, 34183578, 2),
    ('google.com', '香港 01', 118 * 1024, 5452595, 1),
    ('bilibili.com', 'DIRECT', 1887437, 100977869, 3),
    ('weixin.qq.com', 'DIRECT', 290 * 1024, 1887437, 2),
    ('youtube.com', '东京 02', 1153434, 88290099, 3),
    ('telegram.org', '东京 02', 1229, 0, 1),
  ];
  // A busy exit and a single direct destination reproduce the uneven
  // fan-out of the landscape and portrait views of the same session.
  static const busyExit = [
    ('github.com', '香港 Hysteria2', 462 * 1024, 34183578, 2),
    ('mmbiz.qpic.cn', '香港 Hysteria2', 118 * 1024, 5452595, 1),
    ('pdc.micloud.xiaomi.net', '香港 Hysteria2', 1887437, 100977869, 3),
    ('tracking.miui.com', '香港 Hysteria2', 290 * 1024, 1887437, 2),
    ('resolver.msg.xiaomi.net', '香港 Hysteria2', 1153434, 88290099, 3),
    ('telegram.org', 'DIRECT', 1229, 0, 1),
  ];
  // The old connection sheet hid individual targets behind four group
  // counts. Exercise that first minute with 17 destinations, 20 sockets and
  // no reroutes. All routing data here belongs solely to this fixture.
  static const firstMinute = [
    ('youtube.com', '香港 01', 5718, 91043, 2),
    ('google.com', '香港 01', 5290, 32768, 2),
    ('telegram.org', '香港 01', 1206, 8192, 2),
    ('developer.android.com', '香港 01', 1339, 65536, 1),
    ('accounts.example', '香港 01', 1024, 19382, 1),
    ('openai.com', '香港 01', 5200, 125137, 1),
    ('notes.example', '香港 01', 768, 9216, 1),
    ('files.example', '香港 01', 992, 12831, 1),
    ('media.example', '香港 01', 6012, 154921, 1),
    ('cdn.example', '香港 01', 1209, 16582, 1),
    ('images.example', '香港 01', 823, 9855, 1),
    ('app.example', '香港 01', 811, 12422, 1),
    ('assets.example', '香港 01', 963, 242365, 1),
    ('weixin.qq.com', 'DIRECT', 2483, 15123, 1),
    ('bilibili.com', 'DIRECT', 7992, 761283, 1),
    ('1.1.1.1', 'DIRECT', 505, 2455, 1),
    ('tracking.miui.com', 'DIRECT', 1229, 6400, 1),
  ];
  late final activeCount = routes.fold(0, (n, route) => n + route.$5);
  static String protocol(String host) => host == 'bilibili.com' ? 'udp' : 'tcp';

  @override
  Future<RuntimeConfigView> readHomeTraffic(String profileId) async {
    final owner = currentRuntimeEvidenceOwner(
        profileId: profileId, tunnelStatus: state.tunnelStatus)!;
    final config = state.workspace.runtimeConfig!;
    final provenance = RuntimeEvidenceProvenanceView(
      profileId: profileId,
      tunnelSession: owner.session,
      tunnelArtifact: owner.artifact,
      producerOpaqueId: 'rm1:${'d' * 32}',
      producerGeneration: 1,
      producerKind: 'connection_monitor',
    );
    // One recent transfer per domain, with the other open sockets retained
    // as separate observations so the map and list derive matching totals.
    final rows = <RuntimeObservationView>[];
    for (var socket = 0; socket < 3; socket++) {
      for (final (host, exit, upload, download, count) in routes) {
        if (socket >= count) continue;
        final changed = host == 'github.com';
        final direct = exit == 'DIRECT';
        rows.add(RuntimeObservationView(
          id: 'atlas-${rows.length}',
          profileId: profileId,
          state: 'active',
          network: protocol(host),
          host: host,
          destination: '$host:443',
          rule: direct ? 'GEOSITE,CN' : 'MATCH',
          outbound: exit,
          outboundType: direct ? 'direct' : 'proxy',
          chain: [
            if (!direct) exit,
            if (!direct && identical(routes, firstMinute)) '自动选择'
          ],
          uploadBytes: socket == 0 ? upload - (count - 1) : 1,
          downloadBytes: socket == 0 ? download - 1024 * (count - 1) : 1024,
          createdAt: _sampleUnixSeconds -
              (identical(routes, firstMinute) ? 20 : 90) -
              rows.length,
          observedAt: _sampleUnixSeconds - rows.length,
          closedAt: 0,
          suspect: download == 0,
          reason: download == 0 ? 'timeout' : '',
          provenance: provenance,
          routeSource:
              changed ? RuntimeRouteSource.netpilot : RuntimeRouteSource.yaml,
          routeDecision: !changed
              ? null
              : RuntimeRouteDecisionView(
                  originalAdapter: '自动选择',
                  originalLeaf: '东京 02',
                  reason: RuntimeRouteChangeReason.fallback,
                  grantSha256: 'sha256:${'b' * 64}',
                ),
        ));
      }
    }
    return RuntimeConfigView(
      profileId: profileId,
      stateVersion: config.stateVersion,
      configurationRevision: config.configurationRevision,
      runtimePolicy: config.runtimePolicy,
      selectorOverrides: config.selectorOverrides,
      availablePaths: config.availablePaths,
      ruleOverlays: config.ruleOverlays,
      decisionCache: config.decisionCache,
      observationTotal: rows.length,
      observations: rows,
      metricSamples: config.metricSamples,
      metricSampleTotal: config.metricSampleTotal,
    );
  }

  int _sample = 0;
  static const _rates = [
    (37, 612),
    (41, 451),
    (26, 568),
    (62, 730),
    (40, 619),
    (48, 798),
    (42, 695),
    (33, 1234),
    (60, 634),
    (48, 860),
    (68, 712),
    (62, 720),
    (141, 1410),
    (87, 968),
    (157, 1231),
    (73, 600),
    (92, 1048),
    (78, 980),
    (67, 620),
    (90, 691),
    (71, 754),
    (84, 683),
    (61, 921),
    (77, 738),
    (55, 1042),
    (92, 722),
    (112, 760),
    (128, 864),
  ];

  @override
  Future<LiveConnectionTelemetrySnapshot?> Function(String,
          {RuntimeEvidenceOwner? owner})
      get readLiveConnectionTelemetry => (_, {owner}) async {
            final i = _sample++;
            final (down, up) = _rates[i % _rates.length];
            return AndroidLiveConnectionTelemetry(
              producerEpoch: 'rm1:${'d' * 32}:1',
              capturedMs: _sampleUnixMs + 2000 * (i - _rates.length + 1),
              activeCount: activeCount,
              throughput: (
                upBytesPerSec: up * 1024,
                downBytesPerSec: (down * 1024 * 1024 / 10).round(),
              ),
              sessionTraffic: (
                upload: 15842420 + i * 102400,
                download: 513248560 + i * 2560000,
              ),
            );
          };
}

Future<void> _capture(WidgetTester tester, String device, String scene) async {
  expect(tester.takeException(), isNull);
  if (_export.isEmpty) {
    // Guard the real shell, not just the circuit component. A header or
    // navigation height change can displace an otherwise correct diagram.
    if (scene == 'home' ||
        device == 'slab' && scene == 'changed' ||
        device == 'wide' && scene == 'full') {
      await expectLater(find.byKey(_screen),
          matchesGoldenFile('goldens/atlas_${device}_$scene.png'));
    }
    return;
  }
  final boundary =
      tester.renderObject<RenderRepaintBoundary>(find.byKey(_screen));
  await tester.runAsync(() async {
    final image = await boundary.toImage(pixelRatio: 2);
    try {
      final data = await image.toByteData(format: ui.ImageByteFormat.png);
      final file = File('$_export/$device/$scene.png');
      await file.parent.create(recursive: true);
      await file.writeAsBytes(data!.buffer.asUint8List());
    } finally {
      image.dispose();
    }
  });
}

void main() {
  setUpAll(loadProductTestFonts);
  for (final entry in _views.entries) {
    testWidgets(
        'Expand map in the first minute opens the current atlas on ${entry.key}',
        (tester) async {
      final shadows = debugDisableShadows;
      try {
        debugDisableShadows = false;
        await _exerciseHome(tester, entry, firstMinute: true);
      } finally {
        debugDisableShadows = shadows;
        await tester.pumpWidget(const SizedBox.shrink());
      }
    });
    testWidgets('Chinese HomeScreen displays observed paths on ${entry.key}',
        (tester) async {
      final shadows = debugDisableShadows;
      try {
        debugDisableShadows = false;
        await _exerciseHome(tester, entry);
      } finally {
        debugDisableShadows = shadows;
        await tester.pumpWidget(const SizedBox.shrink());
      }
    });
  }
}

Future<void> _exerciseHome(WidgetTester tester, MapEntry<String, Size> entry,
    {bool firstMinute = false}) async {
  void resize(Size size) {
    tester.view.physicalSize = size;
    final insets = FakeViewPadding(top: size.width < 600 ? 34 : 30, bottom: 15);
    tester.view.viewPadding = insets;
    tester.view.padding = insets;
  }

  resize(entry.value);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  disableMotion(tester);
  await precacheReliefBackground(tester);
  MockBridge.reset();
  final host = _Host();
  final bridge = _PreviewBridge(host, beforeFirstSelection: firstMinute);
  final passport = entry.key.startsWith('passport_');
  final routes = firstMinute
      ? _AtlasController.firstMinute
      : passport
          ? _AtlasController.busyExit
          : _AtlasController.balanced;
  final preferredExit = routes.first.$2;
  final saved = await bridge.saveProfile(
    [
      'proxies:',
      for (final (i, code)
          in [preferredExit, '东京 02', 'SG 03', 'DE 04'].indexed) ...[
        '  - name: $code',
        '    type: ss',
        '    server: node-$i.example.test',
        '    port: 443',
        '    cipher: aes-128-gcm',
        '    password: fixture',
      ],
      'proxy-groups:',
      '  - name: 自动选择',
      '    type: select',
      '    proxies: [$preferredExit, 东京 02, SG 03, DE 04]',
      firstMinute
          ? '    default-selected: $preferredExit'
          : '    default-selected: 东京 02',
      'rules:',
      '  - MATCH,自动选择',
    ].join('\n'),
    sourceName: '日常网络.yaml',
  );
  MockBridge.startTunnelSnapshot(saved.profileId);
  host.initialProfiles = Completer<void>();
  host.initialTunnel = Completer<void>();
  final controller = _AtlasController(bridge: bridge, routes: routes);
  await tester.pumpWidget(
    AppStringsScope(
      language: AppLanguage.zh,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        locale: const Locale('zh'),
        supportedLocales: const [Locale('zh'), Locale('en')],
        localizationsDelegates: GlobalMaterialLocalizations.delegates,
        debugShowCheckedModeBanner: false,
        builder: (context, child) => RepaintBoundary(
          key: _screen,
          child: CustomPaint(
            foregroundPainter: _SystemBars(MediaQuery.paddingOf(context)),
            child: child!,
          ),
        ),
        home: HomeScreen(controllerFactory: () => controller),
      ),
    ),
  );
  // Hold the two independent host reads across the first frame. Neither
  // an empty import prompt nor a false "cannot read" failure should flash.
  try {
    for (var frame = 0; frame < 2; frame++) {
      if (frame != 0) await tester.pump(const Duration(milliseconds: 120));
      expect(find.byType(HomeInitialRead), findsOneWidget);
      expect(find.text('正在读取配置和 VPN 状态'), findsOneWidget);
      for (final stale in [
        '暂时无法读取 VPN 状态',
        '重新检查状态',
        '正在读取操作记录',
        'VPN 已连接',
        '尚未连接',
        '断开'
      ]) {
        expect(find.text(stale), findsNothing);
      }
      expect(find.byType(AccessPathCircuit), findsNothing);
    }
    if (!firstMinute) await _capture(tester, entry.key, 'initial');
    // If the system reports a live session first, disconnect must be
    // available immediately, even while the profile is still unavailable.
    if (entry.key == 'slab' || entry.key == 'passport_landscape') {
      host.initialTunnel!.complete();
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 160));
      expect(controller.state.tunnelAuthorityReady, isTrue);
      expect(find.byType(HomeInitialRead), findsNothing);
      expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
          findsOneWidget);
    } else if (entry.key == 'outer' || entry.key == 'book') {
      host.initialProfiles!.complete();
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 160));
      expect(controller.state.profile, isNotNull);
      expect(find.text('正在确认 VPN 状态'), findsOneWidget);
      expect(find.text('暂时无法读取 VPN 状态'), findsNothing);
      expect(find.text('重新检查状态'), findsNothing);
    }
  } finally {
    for (final gate in [host.initialTunnel!, host.initialProfiles!]) {
      if (!gate.isCompleted) gate.complete();
    }
    host.initialProfiles = null;
    host.initialTunnel = null;
  }
  await tester.pumpAndSettle();
  expect(find.byType(HomeInitialRead), findsNothing);
  for (var i = 1; i < _AtlasController._rates.length; i++) {
    await tester.pump(const Duration(seconds: 2));
  }
  await tester.pumpAndSettle();
  // Access results have a 60-second validity window checked against the host
  // wall clock, independently of the map's historical observation timestamps.
  final stamp = DateTime.now().millisecondsSinceEpoch - 1000;
  final profile = controller.state.profile!;
  host.enhancementTargetCache.response = cacheRead(entries: const [])
    ..profileId = profile.id;
  host.targetEvidenceClient
    ..profile = profile
    ..firstList = targetFixturePage(
        profile: profile,
        revision:
            controller.state.workspace.runtimeConfig!.configurationRevision,
        scopeStatus: 'current',
        snapshotUnixMs: stamp,
        items: [
          for (final (domain, exit, _, received, count) in routes)
            TargetEvidenceItemView(
              target: TargetSummaryView(
                target: TargetIdentityView(
                    kind: 'domain',
                    value: domain,
                    port: 443,
                    protocol: _AtlasController.protocol(domain),
                    family: 'any'),
                epoch: 1,
                issuedAtUnixMs: stamp - 100,
                lastUsedUnixMs: stamp - 1,
                retainedRecordCount: count,
                retainedEventCount: count,
                recentResult: TargetRecentResultView(
                  pathType: exit == 'DIRECT' ? 'direct' : 'node',
                  pathName: exit == 'DIRECT' ? '' : exit,
                  pathGraphGeneration: '1',
                  level: 'dial',
                  verificationId: '',
                  source: 'passive',
                  outcome: received > 0 ? 'success' : 'failure',
                  failureCode: received > 0 ? '' : 'connection_refused',
                  observedAtUnixMs: stamp - 1,
                  validUntilUnixMs: stamp + 60000,
                  sameTimeCount: 1,
                ),
              ),
            ),
        ]);
  final circuit = find.byType(AccessPathCircuit);
  AccessPathCircuit map() => tester.widget<AccessPathCircuit>(circuit);
  expect(find.byType(HomeShell), findsOneWidget);
  expect(find.byType(HomeTrafficOverview), findsOneWidget);
  expect(find.byType(ExperienceNavigation), findsOneWidget);
  expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
      findsOneWidget);
  expect(find.text('VPN 已连接'), findsOneWidget);
  expect(find.text(firstMinute ? '00:00:57' : '01:28:36'), findsOneWidget);
  final details = find.bySemanticsIdentifier('netpilot.home.status.explain');
  final stop = find.bySemanticsIdentifier('netpilot.stop_tunnel');
  final tools = find.bySemanticsIdentifier(homeSettingsSemanticsIdentifier);
  expect(details.hitTestable(), findsOneWidget);
  expect(tools.hitTestable(), findsOneWidget);
  expect(tester.getSize(details).height, greaterThanOrEqualTo(48));
  expect(tester.getSize(stop).height, greaterThanOrEqualTo(48));
  expect(tester.getRect(details).overlaps(tester.getRect(stop)), isFalse);
  expect(tester.getRect(tools).overlaps(tester.getRect(stop)), isFalse);
  expect(profile.nodes, hasLength(4));
  expect(profile.proxyGroups, hasLength(1));
  expect(controller.state.profiles.single.updatedAt, _profileSavedAt);
  final viewport = AtlasViewport.maybeOf(tester.element(circuit))!;
  expect(viewport.height,
      tester.getSize(find.byKey(AtlasViewport.scrollKey)).height);
  expect(tester.getSize(find.byType(HomeTrafficOverview)).width,
      entry.value.width);
  expect(find.byType(ThroughputSparkline), findsOneWidget);
  expect(circuit, findsOneWidget);
  expect(map().horizontal, entry.value.aspectRatio > 1);
  if (firstMinute) {
    expect(controller.activeCount, 20);
    final action = find.text('展开线路图');
    expect(action, findsOneWidget);
    await Scrollable.ensureVisible(tester.element(action), alignment: .55);
    await tester.pumpAndSettle();
    expect(action.hitTestable(), findsOneWidget);
    final origin = tester.getCenter(action).dy;
    final group = find.byKey(const ValueKey('group:自动选择'));
    final activeNode = find.byKey(ValueKey('proxy:$preferredExit'));
    expect(group, findsOneWidget);
    expect(activeNode, findsOneWidget);
    expect(tester.getTopLeft(activeNode).dy,
        greaterThanOrEqualTo(tester.getBottomLeft(group).dy));
    await _capture(tester, entry.key, 'expand');
    await tester.tap(action);
    await tester.pumpAndSettle();
    final fullscreen = find.byKey(const Key('atlas-fullscreen'));
    expect(fullscreen, findsOneWidget);
    expect(find.byType(BottomSheet), findsNothing);
    expect(find.byType(AccessPathMap), findsNothing);
    expect(stop.hitTestable(), findsOneWidget);
    expect(find.byType(AccessPathCircuit), findsOneWidget);
    expect(map().paths.map((p) => p.relay).toSet(),
        containsAll(['直连', preferredExit]));
    expect(map().paths.map((p) => p.destination), everyElement(isNotEmpty));
    await _capture(tester, entry.key, 'first');
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(fullscreen, findsNothing);
    expect(action.hitTestable(), findsOneWidget);
    expect(tester.getCenter(action).dy, closeTo(origin, 1),
        reason:
            'Back without changing the map must preserve the original scroll position');

    // A deliberate change on another page returns to that destination,
    // even if it was not part of the compact overview.
    await tester.tap(action);
    await tester.pumpAndSettle();
    final next = find.byTooltip('下一页');
    expect(next.hitTestable(), findsOneWidget);
    await tester.tap(next);
    await tester.pumpAndSettle();
    final target = map().paths.first.destination;
    await tester.tap(find.byKey(const ValueKey(('circuit-target', 0))));
    await tester.pumpAndSettle();
    expect(map().selectedIndex, 0);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(fullscreen, findsNothing);
    expect(map().selectedIndex, isNotNull);
    expect(map().paths[map().selectedIndex!].destination, target);
    expect(circuit.hitTestable(), findsOneWidget);
    expect(tester.takeException(), isNull);
    return;
  }
  expect(map().paths.map((p) => p.destination),
      routes.map((route) => '${route.$1}:443'));
  expect(map().paths.map((p) => p.relay),
      routes.map((r) => r.$2 == 'DIRECT' ? '直连' : r.$2));
  expect(
      map().paths.map((p) => p.relayDetail),
      passport
          ? ['11', '11', '11', '11', '11', '1']
          : ['3', '3', '5', '5', '4', '4']);
  expect(map().paths.any((p) => p.direct), isTrue);
  expect(map().paths.any((p) => !p.direct && !p.rerouted), isTrue);
  expect(map().paths.any((p) => p.problematic), isTrue);
  expect(map().paths.singleWhere((p) => p.rerouted).color,
      NetPilotTheme.selectedRoute);
  expect(
      map()
          .paths
          .where((p) => !p.rerouted)
          .every((p) => p.color != NetPilotTheme.selectedRoute),
      isTrue);
  expect(map().paths.where((p) => p.rerouted).single.compactDestination,
      entry.value.width < 600 ? 'GitHub' : 'github.com');
  expect(tester.getRect(circuit).bottom, lessThan(entry.value.height));
  final device = find.byKey(const Key('circuit-device'));
  final origin = tester.getRect(device);
  expect(device.hitTestable(), findsOneWidget);
  expect(origin.shortestSide, greaterThanOrEqualTo(48));
  expect(origin.height, lessThanOrEqualTo(56));
  final graph = tester.getRect(circuit);
  for (final relay in map().paths.map((p) => p.relay).toSet()) {
    final hub = tester.getRect(find.byKey(ValueKey(('circuit-relay', relay))));
    expect(hub.overlaps(origin), isFalse);
    if (map().horizontal) {
      expect(hub.center.dx - graph.left, lessThan(graph.width * .4));
    } else {
      expect(hub.center.dy - graph.top, greaterThan(graph.height * .60));
    }
  }
  if (map().horizontal) {
    for (final i in Iterable<int>.generate(map().paths.length)) {
      final name = find.byKey(ValueKey(('circuit-target', i)));
      expect(tester.getSize(name).width, greaterThan(graph.width * .34));
    }
  }
  await _capture(tester, entry.key, 'home');

  if (_export.isEmpty ||
      !const bool.fromEnvironment('NETPILOT_ATLAS_PAGES_ONLY')) {
    await _exerciseMap(tester, entry, circuit, map, resize, preferredExit);
  }
  if (entry.key == 'wide') {
    final header = find.byKey(const Key('home-session-header'));
    final bounds = tester.getRect(header);
    expect(bounds.width, entry.value.width);
    final scroll = find.byKey(AtlasViewport.scrollKey);
    final anchor = tester.getRect(stop);
    expect(tester.getRect(scroll).top, greaterThanOrEqualTo(bounds.bottom));
    await tester.drag(scroll, const Offset(0, -195));
    await tester.pumpAndSettle();
    expect(tester.getRect(header), bounds);
    expect(tester.getRect(scroll).top, greaterThanOrEqualTo(bounds.bottom));
    expect(stop.hitTestable(), findsOneWidget);
    expect(tester.getRect(stop), anchor);
    await tester.drag(scroll, const Offset(0, 350));
    await tester.pumpAndSettle();
    expect(tester.getRect(scroll).top, greaterThanOrEqualTo(bounds.bottom));
  }
  for (final (id, scene) in [
    (activityDestinationIdentifier, 'access'),
    (profilesDestinationIdentifier, 'config'),
  ]) {
    await tester.tap(find.bySemanticsIdentifier(id));
    await tester.pumpAndSettle();
    expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
        findsOneWidget);
    await _capture(tester, entry.key, scene);
    if (scene == 'access') {
      expect(find.text('未能完整读取记录'), findsNothing);
      expect(find.byKey(const ValueKey('target-path-direct')), findsOneWidget);
      final decisions = find.byKey(const Key('activity-session-routes'));
      expect(decisions.hitTestable(), findsOneWidget);
      await tester.tap(decisions);
      await tester.pumpAndSettle();
      expect(find.text('本次累计改选 2 条连接'), findsOneWidget);
      expect(find.text('东京 02 → $preferredExit'), findsWidgets);
      await _capture(tester, entry.key, 'decisions');
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
    }
  }
}

Future<void> _exerciseMap(
  WidgetTester tester,
  MapEntry<String, Size> entry,
  Finder circuit,
  AccessPathCircuit Function() map,
  ValueChanged<Size> resize,
  String preferredExit,
) async {
  final guide = find.byKey(const Key('route-legend'));
  if (guide.hitTestable().evaluate().isEmpty) {
    await tester.ensureVisible(guide);
    await tester.pumpAndSettle();
  }
  await tester.tap(guide);
  await tester.pumpAndSettle();
  expect(find.text('读懂线路图'), findsOneWidget);
  await _capture(tester, entry.key, 'legend');
  await tester.binding.handlePopRoute();
  await tester.pumpAndSettle();
  final target = find.descendant(
      of: circuit,
      matching: find.text(entry.value.width < 600 ? 'GitHub' : 'github.com'));
  await tester.tap(target.hitTestable());
  await tester.pumpAndSettle();
  expect(map().paths[map().selectedIndex!].destination, 'github.com:443');
  final compare = find.byKey(const Key('route-compare'));
  expect(compare.hitTestable(), findsOneWidget);
  for (final action in ['route-check', 'route-adjust', 'route-inspect']) {
    expect(find.byKey(Key(action)).hitTestable(), findsOneWidget,
        reason: '${entry.key} • $action');
  }
  await _capture(tester, entry.key, 'detail');

  final pathCount = map().paths.length;
  await tester.tap(compare);
  await tester.pumpAndSettle();
  expect(map().selectedIndex, 0);
  expect(map().paths.single.compactDestination, 'github.com');
  expect(map().paths.single.relay, preferredExit);
  expect(map().originalRelay, '自动选择 → 东京 02');
  final original = find.byKey(const Key('circuit-original'));
  expect(find.descendant(of: original, matching: find.text('原配置')),
      findsOneWidget);
  expect(find.descendant(of: original, matching: find.text('东京 02')),
      findsOneWidget);
  await _capture(tester, entry.key, 'compare');
  await tester.tap(compare);
  await tester.pumpAndSettle();
  expect(map().paths, hasLength(pathCount));
  expect(map().originalRelay, isNull);
  expect(map().paths[map().selectedIndex!].destination, 'github.com:443');

  // Reflow the same app without remounting its controller or reselecting
  // the target. The selected destination can change positions on screen.
  if (entry.key == 'slab') {
    for (final device in [
      'book',
      'passport_portrait',
      'passport_landscape',
      'wide',
      'outer',
      'slab'
    ]) {
      resize(_views[device]!);
      await tester.pumpAndSettle();
      expect(map().paths[map().selectedIndex!].destination, 'github.com:443',
          reason: 'Selection was lost when resizing to $device');
    }
  }
  final expand = find.byTooltip('打开完整线路图');
  if (expand.hitTestable().evaluate().isEmpty) {
    await tester.ensureVisible(expand);
    await tester.pumpAndSettle();
  }
  await tester.tap(expand);
  await tester.pumpAndSettle();
  expect(find.byKey(const Key('atlas-fullscreen')), findsOneWidget);
  expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
      findsOneWidget);
  expect(map().paths[map().selectedIndex!].destination, 'github.com:443');
  await tester.tap(find.byKey(const Key('route-clear')).hitTestable());
  await tester.pumpAndSettle();
  expect(map().selectedIndex, isNull);
  for (final label in ['查看节点列表', '查看连接列表']) {
    final target = find.byTooltip(label);
    expect(target.hitTestable(), findsOneWidget);
    final size = tester.getSize(target);
    expect(size.height, greaterThanOrEqualTo(48), reason: label);
    expect(size.width, greaterThanOrEqualTo(48), reason: label);
  }
  await _capture(tester, entry.key, 'full');
  if (entry.key == 'slab') {
    // Resize while the real, connected screen owns the route. The tools
    // still work even when a split window cannot fit two labelled buttons.
    resize(const Size(300, 630));
    await tester.pumpAndSettle();
    final tools = find.byTooltip('线路图工具');
    final stop = find.bySemanticsIdentifier('netpilot.stop_tunnel');
    expect(tools.hitTestable(), findsOneWidget);
    expect(stop.hitTestable(), findsOneWidget);
    expect(tester.getRect(tools).overlaps(tester.getRect(stop)), isFalse);
    for (final label in ['节点', '连接列表']) {
      await tester.tap(tools);
      await tester.pumpAndSettle();
      await tester.tap(find.text(label).hitTestable());
      await tester.pumpAndSettle();
      expect(find.byType(BottomSheet), findsOneWidget);
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('atlas-fullscreen')), findsOneWidget);
    }
    resize(entry.value);
    await tester.pumpAndSettle();
    expect(find.byTooltip('查看连接列表').hitTestable(), findsOneWidget);
  }
  await tester.binding.handlePopRoute();
  await tester.pumpAndSettle();
  expect(find.byKey(const Key('atlas-fullscreen')), findsNothing);
  // A deliberate clear in the full map should also clear the embedded map.
  expect(map().selectedIndex, isNull);

  for (final (filter, scene) in [
    ('rerouted', 'changed'),
    ('attention', 'alert')
  ]) {
    await tester.tap(find.byKey(ValueKey('live-connections-filter-$filter')));
    await tester.pumpAndSettle();
    final path = map().paths.single;
    expect(path.rerouted, filter == 'rerouted');
    expect(path.problematic, filter == 'attention');
    if (path.rerouted) expect(map().originalRelay, isNotNull);
    if (path.problematic) expect(find.textContaining('连接超时'), findsWidgets);
    await _capture(tester, entry.key, scene);
  }
}

// The engine test surface has no OS compositor. Draw the two system bars in
// the reserved insets of the exported artwork only, outside the app controls.
class _SystemBars extends CustomPainter {
  const _SystemBars(this.padding);
  final EdgeInsets padding;
  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()..color = NetPilotTheme.ink;
    final phone = size.width < 600;
    final inset = phone ? 24.0 : 30.0;
    final center = padding.top / 2 + (phone ? 2.5 : 2);
    final time = TextPainter(
      text: const TextSpan(
          text: '9:41',
          style: TextStyle(
              fontSize: 15,
              fontFamily: 'Roboto',
              height: 1,
              fontWeight: FontWeight.w700,
              color: NetPilotTheme.ink)),
      textDirection: TextDirection.ltr,
    )..layout();
    time.paint(canvas, Offset(inset, center - time.height / 2));
    time.dispose();
    canvas.save();
    canvas.translate(size.width - inset - 66, center - 7);
    for (var bar = 0; bar < 4; bar++) {
      final h = 4.0 + bar * 2.7;
      canvas.drawRect(Rect.fromLTWH(4.5 * bar, 13 - h, 3, h), paint);
    }
    canvas.drawPath(
        Path()
          ..moveTo(21, 4)
          ..quadraticBezierTo(29, -2, 38, 4)
          ..lineTo(29.5, 13)
          ..close(),
        paint);
    canvas.drawRRect(
        RRect.fromLTRBR(44, 2, 63, 12, const Radius.circular(2.8)),
        paint
          ..style = PaintingStyle.stroke
          ..strokeWidth = 1);
    paint.style = PaintingStyle.fill;
    canvas.drawRRect(
        RRect.fromLTRBR(45.5, 3.5, 60.5, 10.5, const Radius.circular(1.5)),
        paint);
    canvas.drawRRect(
        RRect.fromLTRBR(64, 5, 65.8, 9, const Radius.circular(.9)), paint);
    canvas.restore();
    canvas.drawRRect(
        RRect.fromRectAndRadius(
            Rect.fromCenter(
                center:
                    Offset(size.width / 2, size.height - padding.bottom / 2),
                width: 128,
                height: 4),
            const Radius.circular(2)),
        paint..color = NetPilotTheme.ink.withValues(alpha: .88));
  }

  @override
  bool shouldRepaint(_SystemBars oldDelegate) => padding != oldDelegate.padding;
}
