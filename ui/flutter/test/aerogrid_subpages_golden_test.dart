import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/enhancement_target_cache_page.dart';
import 'package:netpilot/activity/runtime_dns_diagnostics_page.dart';
import 'package:netpilot/activity/target_evidence_page.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/target_verification_page.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_scope/app_vpn_scope_page.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/config/config_node_field.dart';
import 'package:netpilot/config/config_widgets.dart';
import 'package:netpilot/design/connection_controls.dart';
import 'package:netpilot/design/experience_components.dart';
import 'package:netpilot/diagnostics/path_diagnostics_panel.dart';
import 'package:netpilot/help/netpilot_help_center.dart';
import 'package:netpilot/home/app_settings_sheet.dart';
import 'package:netpilot/home/current_status_explanation_sheet.dart';
import 'package:netpilot/home/home_status_explanation.dart';
import 'package:netpilot/home/home_selector_group_sheet.dart';
import 'package:netpilot/home/home_selector_selection_result.dart';
import 'package:netpilot/profile/profile_lifecycle_page.dart';
import 'package:netpilot/profile/profile_editor_state.dart';
import 'package:netpilot/profile/profile_source_sheet.dart';
import 'package:netpilot/rules/enhancement_grants_page.dart';
import 'package:netpilot/rules/local_drafts_page.dart';
import 'package:netpilot/rules/rule_overlay_dialog.dart';
import 'package:netpilot/widgets/presentation.dart';

import 'enhancement_grants_page_test.dart' as grant_fixture;
import 'runtime_dns_diagnostics_page_test.dart' as dns_fixture;
import 'scoped_persistent_repair_journey_test.dart'
    show CurrentScopedPersistentJourney;
import 'support/enhancement_cache_fixtures.dart'
    show CacheFixtureClient, CacheIntentStore, cacheNow;
import 'support/product_test_fonts.dart';
import 'support/selector_group_fixtures.dart';
import 'support/tunnel_status_fixtures.dart';
import 'temporary_target_route_page_test.dart' show RouteHarness;
import 'target_verification_page_test.dart'
    show QUICPageHost, enterHTTP3Contract;

const _frame = Key('aerogrid-subpage');
const _wide = Size(1070, 760);
final _readAt = DateTime(2026, 11, 27, 10, 15).millisecondsSinceEpoch;
final _profile = ProfileView.fromJson(const {
  'id': 'p',
  'source_name': 'Daily.yaml',
  'engine': 'mihomo',
});
final _session = tunnelStatusFixture(
  state: TunnelLifecycleStateView.running,
  profileId: _profile.id,
  hostRuntimeActive: true,
  ingressActive: true,
  controlEndpointActive: true,
  nativeOwnerConfirmed: true,
  monitor: RuntimeMonitorStatusView(
    connectionState: RuntimeMonitorConnectionStateView.connected,
    scopedEnhancement: grant_fixture.status(_readAt + 90000,
        udpEnabled: true, udpSniffBlocked: true),
    routeAuthoritySource: RouteAuthoritySourceView(
      ownerEpoch: 'rm1:${'a' * 32}:1',
      artifactSha256: grant_fixture.h(),
      profileId: _profile.id,
    ),
  ),
);

void _noop() {}
bool _current() => true;

Widget _sessionStrip(BuildContext context,
        {required bool localOperationInProgress, required bool compact}) =>
    ConnectionControlBar(
      compact: compact,
      profile: _profile,
      tunnelStatus: _session,
      busy: localOperationInProgress,
      stopInProgress: false,
      failureResolutionInProgress: false,
      onStartTunnel: _noop,
      onRunSecondaryTunnelAction: _noop,
    );

Future<void> _show(
  WidgetTester tester,
  Widget page, {
  Size size = _wide,
  double scale = 1,
  AppLanguage language = AppLanguage.zh,
  bool reduceMotion = false,
}) async {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = size;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(
    AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        key: ObjectKey(page),
        debugShowCheckedModeBanner: false,
        theme: NetPilotTheme.data(),
        builder: (context, child) => MediaQuery(
          data: MediaQuery.of(context).copyWith(
            textScaler: TextScaler.linear(scale),
            disableAnimations: reduceMotion,
          ),
          child: RepaintBoundary(key: _frame, child: child!),
        ),
        home: page,
      ),
    ),
  );
  await tester.pumpAndSettle();
}

Future<EnhancementGrantsPage> _permissions(
  WidgetTester tester, {
  bool ordinary = false,
  bool restore = false,
  bool saved = true,
}) async {
  final client = _SavedGrant()..saved = saved;
  final operations = TargetOperationCoordinator(
    store: CacheIntentStore(),
    clearClient: null,
    verificationClient: null,
    enhancementGrantClient: client,
  );
  addTearDown(operations.dispose);
  await operations.refresh();
  return EnhancementGrantsPage(
    client: client,
    operations: operations,
    profileId: _profile.id,
    profileName: _profile.sourceName,
    ordinaryTraffic: ordinary,
    currentPolicyId: 'smart-balanced-v1',
    currentPolicyName: '智能均衡',
    restoreGrantSha256: restore ? grant_fixture.h() : null,
    isCurrent: _current,
    nowMs: () => _readAt,
    connectionControlsBuilder: _sessionStrip,
    loadSource: () async => (config: grant_fixture.config(), tunnel: _session),
  );
}

class _SavedGrant extends grant_fixture.Grants {
  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId) async {
    final result = await super.read(profileId);
    result.slots.singleOrNull?.record.permissions.otherGroups.add(
      pb.EnhancementGrantGroupBinding(
        name: 'Backup',
        semanticSha256: grant_fixture.h('e'),
        memberSetSha256: grant_fixture.h('f'),
      ),
    );
    return result;
  }
}

ProfileLifecyclePage _maintenance() => ProfileLifecyclePage(
      client: _Profiles(),
      profile: _profile,
      initialSection: ProfileMaintenanceSection.history,
      pickFile: () async => null,
      releaseContent: (_) async {},
      exportBackup: (_, __) async => const ExportDiagnosticsResultView(
        exported: false,
        fileName: '',
        uri: '',
      ),
      onSaved: (_) async {},
      connectionControlsBuilder: _sessionStrip,
    );

class _Profiles extends Fake implements DailyUseClientPort {
  @override
  Future<ProfileLifecycleView> profileLifecycle(String profileId) async =>
      ProfileLifecycleView(
        profileId: profileId,
        configurationRevision: 'rev-2026-11-27-04',
        revisions: [
          ProfileRevisionView(
            id: 'rev-2026-11-26-03',
            sourceName: 'Daily.yaml',
            contentSha256:
                '8179a9fde38011543266fbc249fb3f52851a5cc08d784bf6239aaacca25ccae7',
            savedAt: _readAt ~/ 1000 - 86400,
            nodeCount: 7,
            ruleCount: 2,
          ),
        ],
      );

  @override
  Future<AppVpnScopeView> appVpnScope(String profileId) async =>
      AppVpnScopeView(
        mode: 'include',
        packages: const ['com.example.reader'],
      );

  @override
  Future<List<InstalledAppView>> installedApps() async => const [
        InstalledAppView(packageName: 'com.example.reader', label: 'Reader'),
        InstalledAppView(
            packageName: 'com.example.browser.work.profile', label: 'Browser'),
      ];

  @override
  Future<List<RuleDraftMetadataView>> ruleDraftMetadata() async => [
        RuleDraftMetadataView(
          profileId: _profile.id,
          ruleId: 'updates',
          writeId: 'saved-draft',
          updatedAtMs: _readAt,
          contentSizeBytes: 128,
          contentSha256: grant_fixture.h('f'),
        ),
      ];
}

final _probe = PathProbeResultView.fromJson({
  'profile_id': 'p',
  'url': 'https://example.com',
  'expected': '200-599',
  'path_source': 'runtime_policy',
  'record_samples': false,
  'path_count_total': 4,
  'max_paths': 4,
  'results': [
    for (final (name, delay) in [
      ('DIRECT', 34),
      ('Japan Edge', 92),
      ('West Coast', 241),
      ('Backup', -1),
    ])
      {
        'path': {'type': name == 'DIRECT' ? 'direct' : 'node', 'name': name},
        'ok': delay >= 0,
        'delay_ms': delay,
        'status_code': delay < 0 ? 0 : 204,
        'error': delay < 0 ? 'timeout' : '',
      },
  ],
});

Widget _paths(TextEditingController controller,
        {PathProbeResultView? result}) =>
    Scaffold(
      appBar: AppBar(
          title: Builder(builder: (context) => Text(context.t.diagnostics))),
      body: ConnectionPageBody(
        controlsBuilder: _sessionStrip,
        compact: true,
        localOperationInProgress: false,
        child: ExperiencePageContent(
          child: ListView(
            padding: NetPilotLayout.pagePadding,
            children: [
              PathDiagnosticsPanel(
                profile: _profile,
                busy: false,
                tunnelStatus: _session,
                hostDiagnostics: null,
                probeUrlController: controller,
                result: result ?? _probe,
                onProbe: _noop,
                onStartTunnel: _noop,
                onStopTunnel: _noop,
                exportingDiagnostics: false,
                onExportDiagnostics: _noop,
                onOpenAppSettings: _noop,
                onOpenBatterySettings: _noop,
              ),
            ],
          ),
        ),
      ),
    );

const _status = HomeStatusExplanation(
  conclusion: 'VPN 已连接',
  evidence: '连接状态来自当前 VPN 会话。',
  routingScope: '按当前配置处理进入 VPN 的流量。',
  effectTiming: '更改只影响后续连接。',
  nextStep: '查看诊断',
  primaryAction: HomeStatusPrimaryAction.openDiagnostics,
  primaryActionLabel: '查看诊断',
);

void main() {
  setUpAll(loadProductTestFonts);

  testWidgets('AeroGrid QUIC shows verified HTTP/3 and its handshake evidence',
      (tester) async {
    final host = QUICPageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await _show(
      tester,
      TargetVerificationPage(
        client: host.client,
        profile: host.profile,
        targetOperations: host.operations,
        isCurrentOwner: _current,
        initialAddress: 'www.cloudflare.com:443',
        connectionControlsBuilder: _sessionStrip,
      ),
      size: const Size(393, 873),
    );
    await tester.tap(find.byKey(const Key('verification-protocol-quic')));
    await tester.pumpAndSettle();
    await enterHTTP3Contract(tester);
    await tester.tap(find.byKey(const Key('verification-start')));
    await tester.pumpAndSettle();
    await tester.pump(const Duration(seconds: 1));
    await tester.pumpAndSettle();
    for (final label in [
      'HTTP/3 内容已核验',
      'QUIC 握手通过',
      'ALPN h3',
      'QUIC 握手耗时 23 ms',
    ]) {
      expect(find.text(label).hitTestable(), findsWidgets);
    }
    await tester.tap(find.text('检查详情'));
    await tester.pumpAndSettle();
    expect(find.byType(TweenAnimationBuilder<double>), findsWidgets);
    expect(tester.takeException(), isNull);
    await expectLater(find.byKey(_frame),
        matchesGoldenFile('goldens/aerogrid_verification_quic.png'));
  });

  testWidgets(
      'AeroGrid hybrid selector sheet distinguishes group default from smart routing',
      (tester) async {
    const open = Key('selector-golden-open');
    await _show(
        tester,
        Scaffold(
          body: ConnectionControlsScope(
            controlsBuilder: _sessionStrip,
            child: Center(
              child: Builder(
                builder: (context) => TextButton(
                  key: open,
                  onPressed: () => showSelectorGroupSheet(
                    context,
                    group: selectorFixtureGroup,
                    overrides: SelectorGroupOverridesView(
                        controlRevision: BigInt.one,
                        selections: const {'Gateway': 'Edge Japan'}),
                    liveGroup: LiveSelectorGroupView(
                      name: selectorFixtureGroup.name,
                      now: 'Edge Japan',
                      defaultSelected: 'Edge Japan',
                      effectiveMembers: [
                        ...selectorFixtureGroup.proxies,
                        'Provider Asia'
                      ],
                      usesProvider: true,
                      memberLatencyMs: const {'Provider Asia': 46},
                    ),
                    probeSession: selectorProbeFixture(),
                    onSelectGroupMember: (_,
                            {required closeExistingConnections}) async =>
                        const HomeSelectorSelectionResult(
                            HomeSelectorSelectionStatus.failed),
                  ),
                  child: const Text('Gateway'),
                ),
              ),
            ),
          ),
        ),
        size: const Size(393, 873),
        reduceMotion: true);
    await tester.tap(find.byKey(open));
    await tester.pumpAndSettle();
    expect(find.text('当前成员'), findsOneWidget);
    expect(find.text('34 ms'), findsOneWidget);
    expect(find.text('46 ms'), findsOneWidget);
    expect(find.text('动态组'), findsOneWidget);
    expect(find.text('本组默认 · Edge Japan'), findsOneWidget);
    expect(find.text('智能选路仍可在原授权范围内改选。'), findsOneWidget);
    expect(find.text('恢复默认'), findsOneWidget);
    expect(find.text('同时断开该组旧连接'), findsOneWidget);
    await expectLater(find.byKey(_frame),
        matchesGoldenFile('goldens/aerogrid_selector_sheet.png'));
  });

  testWidgets('wide enhancement grants shows the context, slot and session',
      (tester) async {
    await _show(tester, await _permissions(tester));
    expect(find.byKey(const Key('grant-runtime-details')).hitTestable(),
        findsOneWidget);
    expect(find.byKey(const Key('grant-status-deadline')), findsNothing);
    expect(find.text('已加载 · TCP 与 UDP/QUIC'), findsOneWidget);
    expect(find.text('部分 UDP/QUIC 流量的目标识别受限。'), findsOneWidget);
    expect(find.text('跨组'), findsOneWidget);
    expect(find.text('已授权'), findsOneWidget);
    expect(find.byType(ConnectionControlBar), findsOneWidget);
    final presets = find.byKey(const Key('grant-preset-bar'));
    await tester.scrollUntilVisible(presets, 100,
        scrollable: find.byType(Scrollable).first);
    await Scrollable.ensureVisible(tester.element(presets), alignment: .82);
    await tester.pumpAndSettle();
    final group = find.byWidgetPredicate(
        (widget) => widget is RadioListTile<String> && widget.value == 'Proxy');
    expect(group.hitTestable(), findsOneWidget);
    await tester.tap(group);
    await tester.pumpAndSettle();
    final safe = find.byKey(const Key('grant-preset-safe'));
    expect(safe.hitTestable(), findsOneWidget);
    await tester.tap(safe);
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('grant-quick-preview-safe')).hitTestable(),
        findsOneWidget);
    expect(tester.widget<Semantics>(safe).properties.selected, isTrue);
    expect(
        tester
            .widget<OutlinedButton>(find.byKey(const Key('grant-preview')))
            .onPressed,
        isNotNull);
    await expectLater(find.byKey(_frame),
        matchesGoldenFile('goldens/aerogrid_enhancement_grants_wide.png'));
  });

  testWidgets('wide diagnostics compares recorded latency across paths',
      (tester) async {
    final controller = TextEditingController(text: _probe.url);
    addTearDown(controller.dispose);
    await precacheReliefBackground(tester);
    await _show(tester, _paths(controller));
    for (final value in ['34 ms', '92 ms', '241 ms', '探测超时']) {
      expect(find.text(value).hitTestable(), findsOneWidget);
    }
    final bars = find.descendant(
      of: find.byType(PathDiagnosticsPanel),
      matching: find.byType(TweenAnimationBuilder<double>),
    );
    expect(bars, findsNWidgets(3));
    expect(
        tester
            .widgetList<TweenAnimationBuilder<double>>(bars)
            .every((bar) => bar.duration > Duration.zero),
        isTrue);
    await expectLater(find.byKey(_frame),
        matchesGoldenFile('goldens/aerogrid_path_diagnostics_wide.png'));

    await _show(tester, _paths(controller), reduceMotion: true);
    expect(
        tester
            .widgetList<TweenAnimationBuilder<double>>(bars)
            .every((bar) => bar.duration == Duration.zero),
        isTrue);
  });

  testWidgets('wide profile lifecycle shows the session and version metadata',
      (tester) async {
    await precacheReliefBackground(tester);
    await _show(tester, _maintenance());
    expect(find.byType(ConnectionControlBar), findsOneWidget);
    expect(
        tester
            .widget<ConnectionControlBar>(find.byType(ConnectionControlBar))
            .compact,
        isTrue);
    expect(
        find
            .byKey(const ValueKey('profile-maintenance-tab-history'))
            .hitTestable(),
        findsOneWidget);
    expect(find.textContaining('SHA-256', findRichText: true), findsNothing);
    expect(find.text('预览并恢复').hitTestable(), findsOneWidget);
    await expectLater(find.byKey(_frame),
        matchesGoldenFile('goldens/aerogrid_profile_lifecycle_wide.png'));
    await tester.tap(find.text('技术细节'));
    await tester.pumpAndSettle();
    expect(find.text('rev-2026-11-26-03'), findsOneWidget);
    const sha =
        '8179a9fde38011543266fbc249fb3f52851a5cc08d784bf6239aaacca25ccae7';
    expect(find.text(sha), findsOneWidget);
    String? copied;
    tester.binding.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'Clipboard.setData') {
        copied = call.arguments['text'] as String;
      }
      return null;
    });
    addTearDown(() => tester.binding.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, null));
    await tester.tap(find.byTooltip('复制 SHA-256'));
    await tester.pumpAndSettle();
    expect(copied, sha);
  });

  test('AeroGrid label, accent and measurement colors pass AA contrast', () {
    double contrast(Color a, Color b) {
      final x = a.computeLuminance();
      final y = b.computeLuminance();
      return x > y ? (x + .05) / (y + .05) : (y + .05) / (x + .05);
    }

    final colors = NetPilotTheme.data().colorScheme;
    expect(contrast(Colors.white, NetPilotTheme.brand), greaterThan(5));
    expect(contrast(colors.onPrimaryContainer, colors.primaryContainer),
        greaterThanOrEqualTo(4.5));
    expect(contrast(colors.onSurface, colors.surfaceContainerLow),
        greaterThanOrEqualTo(4.5));
    for (final tone in ExperienceTone.values) {
      final (fill, ink) = tone.palette(colors);
      expect(contrast(ink, fill), greaterThanOrEqualTo(4.5), reason: tone.name);
      expect(
        contrast(ink, const Color(0xfffafbfd)),
        greaterThanOrEqualTo(4.5),
        reason: tone.name,
      );
    }
  });

  for (final viewport in [
    const Size(360, 640),
    const Size(393, 873),
    const Size(844, 390),
    const Size(1070, 760),
    const Size(1280, 800),
  ]) {
    for (final scale in [1.0, 1.3, 2.0]) {
      testWidgets('subpage and sheet layout at $viewport, ${scale}x',
          (tester) async {
        final controller = TextEditingController(text: _probe.url);
        addTearDown(controller.dispose);
        final dnsHost = dns_fixture.DnsHost();
        final cacheClient = CacheFixtureClient();
        final cacheOperations = TargetOperationCoordinator(
          store: CacheIntentStore(),
          clearClient: null,
          verificationClient: null,
          enhancementCacheClient: cacheClient,
        );
        await cacheOperations.refresh();
        addTearDown(cacheOperations.dispose);
        Future<void> show(Widget page,
                {AppLanguage language = AppLanguage.en}) =>
            _show(tester, page,
                size: viewport,
                scale: scale,
                language: language,
                reduceMotion: true);

        for (final page in [
          await _permissions(tester),
          await _permissions(tester, ordinary: true),
          await _permissions(tester, restore: true),
          _paths(controller),
          _maintenance(),
          RuntimeDnsDiagnosticsPage(
            client: dnsHost,
            profile: dns_fixture.profile(),
            configurationRevision: dns_fixture.revision,
            isCurrentOwner: _current,
            connectionControlsBuilder: _sessionStrip,
            nowMs: () => dnsHost.now,
          ),
          EnhancementTargetCachePageWidget(
            client: cacheClient,
            operations: cacheOperations,
            profileId: 'profile-a',
            profileName: _profile.sourceName,
            isCurrent: _current,
            connectionControlsBuilder: _sessionStrip,
            nowMs: () => cacheNow,
          ),
          AppVpnScopePage(
              profileId: _profile.id,
              client: _Profiles(),
              connectionControlsBuilder: _sessionStrip),
          LocalDraftsPage(
              client: _Profiles(),
              profiles: const [],
              connectionControlsBuilder: _sessionStrip),
          RuleOverlayDialog(
            title: 'Review a local routing rule',
            draft: RuleOverlayDraft(
                kind: 'DOMAIN-SUFFIX',
                value: 'service.example',
                strategy: 'balanced',
                candidatePaths: const []),
            availablePaths: [PathRefView(type: 'direct', name: '')],
            connectionControlsBuilder: _sessionStrip,
          ),
        ]) {
          await show(page);
          expect(tester.takeException(), isNull,
              reason: page.runtimeType.toString());
        }

        final yaml = TextEditingController(text: 'rules:\n  - MATCH,DIRECT');
        addTearDown(yaml.dispose);
        await show(Scaffold(
          body: ConnectionPageBody(
            controlsBuilder: _sessionStrip,
            compact: true,
            localOperationInProgress: false,
            child: ConfigPage(
              profile: _profile,
              editorSnapshot: ProfileEditorSnapshot(
                status: ProfileEditorStatus.saved,
                contentSha256: grant_fixture.h(),
              ),
              controller: yaml,
              busy: false,
              profileMutationBlocked: true,
              compiledHash: grant_fixture.h(),
              compiledConfig: yaml.text,
              compiledWarnings: const [],
              compiledRuntimeRules: const [],
              profiles: [
                ProfileSummaryView.fromJson({
                  'id': _profile.id,
                  'source_name': _profile.sourceName,
                  'active': true,
                }),
              ],
              profileManagerTunnelStatus: _session,
              onPickFile: _noop,
              onSave: _noop,
              onDiscard: _noop,
              onPreview: _noop,
              onSelectProfile: (_) {},
              onRenameProfile: (_) {},
              onDeleteProfile: (_) {},
            ),
          ),
        ));
        final configScroll = find.descendant(
            of: find.byKey(configPageScrollKey),
            matching: find.byType(Scrollable));
        final preview = find.bySemanticsIdentifier(
            configPreviewProfileArtifactSemanticsIdentifier);
        await tester.scrollUntilVisible(preview, 140,
            scrollable: configScroll.first);
        await tester.pumpAndSettle();
        expect(preview.hitTestable(), findsOneWidget);
        final viewYaml = find.text('View runtime configuration');
        await tester.scrollUntilVisible(viewYaml, 140,
            scrollable: configScroll.first);
        await tester.pumpAndSettle();
        await tester.tap(viewYaml.hitTestable());
        await tester.pumpAndSettle();
        expect(find.byType(ProfileArtifactPreviewPanel), findsOneWidget);
        expect(tester.takeException(), isNull, reason: 'connected Config');

        await show(await _permissions(tester, saved: false));
        await grant_fixture.openGrantBoundaries(tester);
        final details = find.text('Permission details');
        final grantScroll = find.byType(Scrollable).first;
        await tester.scrollUntilVisible(details, 160, scrollable: grantScroll);
        await tester.pumpAndSettle();
        expect(details.hitTestable(), findsOneWidget);
        expect(find.byKey(const Key('grant-within')), findsOneWidget);
        tester.state<ScrollableState>(grantScroll).position.jumpTo(0);
        await tester.pumpAndSettle();
        await grant_fixture.review(tester);
        expect(find.byKey(const Key('grant-review-sheet')).hitTestable(),
            findsOneWidget);
        expect(find.byKey(const Key('grant-confirm')).hitTestable(),
            findsOneWidget);
        expect(tester.takeException(), isNull, reason: 'grant review');

        var dnsOpens = 0;
        await show(Scaffold(
            body: TargetEvidencePage(
          client: null,
          profile: _profile,
          onOpenDiagnostics: _noop,
          onOpenDnsDiagnostics: (_) => dnsOpens++,
          onOpenConfiguration: _noop,
          connectionControlsBuilder: _sessionStrip,
        )));
        final dns = find.byKey(const Key('target-open-dns-diagnostics'));
        expect(find.text('DNS lookups'), findsOneWidget);
        expect(find.text('System diagnostics'), findsOneWidget);
        expect(find.bySemanticsIdentifier('netpilot.activity.dns_diagnostics'),
            findsOneWidget);
        await tester.ensureVisible(dns);
        await tester.pumpAndSettle();
        expect(dns.hitTestable(), findsOneWidget);
        await tester.tap(dns);
        expect(dnsOpens, 1);
        expect(tester.takeException(), isNull);

        await show(Scaffold(
            body: ConnectionControlsScope(
                controlsBuilder: _sessionStrip,
                child: Builder(builder: (context) {
                  return ListView(children: [
                    TextButton(
                        onPressed: () => showNetPilotSettingsSheet(context),
                        child: const Text('Settings sheet')),
                    TextButton(
                        onPressed: () => showNetPilotHelpCenter(context),
                        child: const Text('Help sheet')),
                    TextButton(
                      onPressed: () => showCurrentStatusExplanation(
                        context,
                        readExplanation: () => _status,
                        onImport: _noop,
                        onOpenProfileDraft: _noop,
                        onStart: _noop,
                        onOpenDiagnostics: _noop,
                      ),
                      child: const Text('Status sheet'),
                    ),
                    TextButton(
                      onPressed: () => showProfileSourceSheet(context,
                          onPickFile: _noop,
                          fileSemanticsIdentifier: 'test.source',
                          onImportSubscription: _noop,
                          onRestoreBackup: _noop),
                      child: const Text('Sources sheet'),
                    ),
                  ]);
                }))));
        for (final (button, identifier) in [
          ('Settings sheet', appSettingsCloseSemanticsIdentifier),
          ('Help sheet', netPilotHelpCenterCloseSemanticsIdentifier),
          ('Status sheet', currentStatusExplanationCloseSemanticsIdentifier),
        ]) {
          await tester.tap(find.text(button));
          await tester.pumpAndSettle();
          expect(tester.takeException(), isNull, reason: button);
          if (button == 'Settings sheet') {
            final language =
                tester.widget<ExperienceSegmentedControl<AppLanguage>>(
              find.byType(ExperienceSegmentedControl<AppLanguage>),
            );
            expect(language.selected, AppLanguage.en);
            expect(
                find
                    .descendant(
                        of: find
                            .byType(ExperienceSegmentedControl<AppLanguage>),
                        matching: find.text('English'))
                    .hitTestable(),
                findsOneWidget);
          }
          final close = find.bySemanticsIdentifier(identifier);
          expect(close.hitTestable(), findsOneWidget);
          await tester.tap(close);
          await tester.pumpAndSettle();
        }
        await tester.tap(find.text('Sources sheet'));
        await tester.pumpAndSettle();
        expect(find.bySemanticsIdentifier('test.source'), findsOneWidget);
        expect(tester.takeException(), isNull);

        await show(Scaffold(
            body: ConfiguredNodeField(
          nodes: [
            for (var i = 1; i <= 10; i++)
              NodeView(
                displayName: 'Edge $i',
                type: 'hysteria2',
                endpointHash: 'de' * 16,
              ),
          ],
        )));
        await tester.tap(find.byKey(const Key('configured-nodes-browse')));
        await tester.pumpAndSettle();
        expect(
            find.bySemanticsIdentifier('netpilot.config.node_browser.search'),
            findsOneWidget);
        await tester.tap(find.widgetWithText(ListTile, 'Edge 1'));
        await tester.pumpAndSettle();
        expect(find.bySemanticsIdentifier('netpilot.config.node_details.close'),
            findsOneWidget);
        expect(tester.takeException(), isNull,
            reason: 'configured node sheets');

        final temporary = RouteHarness();
        await temporary.state.refresh();
        addTearDown(temporary.dispose);
        await tester.pumpWidget(temporary.app(scale: scale));
        await tester.pumpAndSettle();
        await temporary.open(tester);
        await temporary.choose(tester);
        expect(find.byKey(const Key('temporary-apply-confirm')).hitTestable(),
            findsOneWidget);
        expect(tester.takeException(), isNull,
            reason: 'temporary route review');

        await tester.pumpWidget(const SizedBox.shrink());
        tester.platformDispatcher.textScaleFactorTestValue = scale;
        addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
        final persistent = CurrentScopedPersistentJourney();
        addTearDown(persistent.operations.dispose);
        await persistent.open(tester);
        await persistent.review(tester);
        expect(find.byKey(const Key('persistent-save')).hitTestable(),
            findsOneWidget);
        expect(tester.takeException(), isNull,
            reason: 'persistent repair review');
      });
    }
  }
}
