import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/design/relief_background.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/diagnostics_page.dart';
import 'package:netpilot/diagnostics/diagnostic_findings.dart';
import 'package:netpilot/diagnostics/runtime_observations_panel.dart';
import 'package:netpilot/profile/profile_hydration_state.dart';

import 'support/tunnel_status_fixtures.dart';
import 'support/product_test_fonts.dart';

void main() {
  setUpAll(loadProductTestFonts);
  for (final (device, size, language, scale) in const [
    ('phone', Size(393, 873), AppLanguage.zh, 1.0),
    ('outer', Size(408, 598), AppLanguage.zh, 1.0),
    ('wide', Size(852, 602), AppLanguage.zh, 1.0),
    ('book', Size(814, 898), AppLanguage.zh, 1.0),
    ('short', Size(844, 390), AppLanguage.zh, 1.0),
    ('large', Size(320, 640), AppLanguage.en, 2.0),
  ]) {
    testWidgets(
        'diagnostic shortcuts preserve search and never run a probe $device',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = size;
      addTearDown(tester.view.reset);
      final probe = TextEditingController();
      addTearDown(probe.dispose);
      var probes = 0, refreshes = 0, reads = 0;
      final stamp = DateTime.now().millisecondsSinceEpoch ~/ 1000;
      final config = _runtimeConfig(observations: [
        _observation(
            host: 'api.example.org',
            observedAt: stamp,
            suspect: true,
            reason: 'connection refused'),
        for (var i = 0; i < 11; i++)
          _observation(host: 'cdn$i.example.org', observedAt: stamp - i - 1),
      ]);
      await tester.pumpWidget(AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          debugShowCheckedModeBanner: false,
          theme: NetPilotTheme.data(),
          builder: (context, child) => MediaQuery(
              data: MediaQuery.of(context)
                  .copyWith(textScaler: TextScaler.linear(scale)),
              child: RepaintBoundary(
                  key: const Key('diagnostics-preview'), child: child!)),
          home: Scaffold(
            appBar: AppBar(
                leading: const BackButton(),
                title: Text(language == AppLanguage.zh
                    ? '系统诊断'
                    : 'System diagnostics')),
            body: AtlasWorkspaceBackdrop(
                child: DiagnosticsPage(
              profile: _profile(),
              runtimeConfig: config,
              busy: false,
              showTunnelActions: false,
              smartRouting: true,
              compileWarningCount: 0,
              tunnelStatus: tunnelStatusFixture(
                state: TunnelLifecycleStateView.running,
                profileId: 'profile_123',
                hostRuntimeActive: true,
                ingressActive: true,
                controlEndpointActive: true,
                nativeOwnerConfirmed: true,
                monitor: const RuntimeMonitorStatusView(
                    connectionState:
                        RuntimeMonitorConnectionStateView.connected),
                session: _currentSession(),
                artifactApply: _appliedArtifact(),
              ),
              hostDiagnostics: null,
              notificationPermission: NotificationPermissionView(
                  granted: true, required: true, requested: true),
              probeUrlController: probe,
              result: _pathProbeResult(),
              runtimeRefreshedAt: DateTime(2026, 12, 12, 21, 51),
              runtimeRefreshInProgress: false,
              exportDiagnosticsInProgress: false,
              onPickFile: () {},
              onOpenConfig: () {},
              onProbe: () => probes++,
              onRefreshOverview: () => refreshes++,
              onRefreshRuntimeData: () => reads++,
              onClearRuntimeDiagnostics: () {},
              onReviewAndAddRule: (_) {},
              onReviewAndEditRule: (_) {},
              onClearCacheEntry: (_) {},
              onStartTunnel: () {},
              onStopTunnel: () {},
              onExportDiagnostics: () {},
              onOpenAppSettings: () {},
              onOpenBatterySettings: () {},
              onOpenDnsDiagnostics: () {},
            )),
          ),
        ),
      ));
      await tester.pumpAndSettle();
      Future<void> tap(String key) async {
        final target = find.byKey(ValueKey(key));
        await tester.ensureVisible(target);
        await tester.pumpAndSettle();
        await tester.tap(target);
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
      }

      await tap('diagnostics-refresh-overview');
      expect(refreshes, 1);
      expect(reads, 0);
      await tap('diagnostics-connections');
      expect(
          find
              .byKey(const ValueKey('diagnostics-connections-overview'))
              .hitTestable(),
          findsOneWidget);
      final field = find.descendant(
          of: find.bySemanticsIdentifier(
              runtimeObservationsFilterSemanticsIdentifier),
          matching: find.byType(TextField));
      await tester.enterText(field, 'cdn5.example.org');
      await tester.pumpAndSettle();
      expect(
          tester.widget<TextField>(field).controller!.text, 'cdn5.example.org');
      await tap('diagnostics-connections-overview');
      expect(
          find
              .byKey(const ValueKey('diagnostics-refresh-overview'))
              .hitTestable(),
          findsOneWidget);
      await tap('diagnostics-probe');
      expect(
          find
              .byKey(const ValueKey('diagnostics-probe-overview'))
              .hitTestable(),
          findsOneWidget);
      await tap('diagnostics-probe-overview');
      await tap('diagnostics-connections');
      expect(
          tester.widget<TextField>(field).controller!.text, 'cdn5.example.org');
      expect(find.byKey(const ValueKey('diagnostics-current-traffic')),
          findsOneWidget);
      expect(find.text(language == AppLanguage.zh ? '仅发送  1' : 'Sent only  1'),
          findsOneWidget);
      await tap('diagnostics-connections-overview');
      await tap('diagnostics-next-step');
      expect(tester.widget<TextField>(field).controller!.text, isEmpty);
      final selected = tester
          .widgetList<ChoiceChip>(find.byType(ChoiceChip))
          .where((chip) => chip.selected)
          .single;
      expect((selected.label as Text).data,
          AppStrings(language).runtimeFilterSuspect);
      expect(find.text('cdn5.example.org'), findsNothing);
      expect(find.text('api.example.org'), findsOneWidget);
      await tester.enterText(field, 'unknown.test');
      await tester.pumpAndSettle();
      await tap('diagnostics-reset-filter');
      expect(tester.widget<TextField>(field).controller!.text, isEmpty);
      expect(find.text('cdn5.example.org'), findsOneWidget);
      expect(probes, 0);
    });
  }

  testWidgets('diagnostics export wraps and stays reachable at 2x text',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(320, 600);
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    const language = AppLanguage.en;
    const t = AppStrings(language);
    var exports = 0;
    await tester.pumpWidget(AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: ThemeData.dark(),
        home: Scaffold(
          body: Builder(builder: (context) {
            return MediaQuery(
              data: MediaQuery.of(context)
                  .copyWith(textScaler: const TextScaler.linear(2)),
              child: SingleChildScrollView(
                child: DiagnosticsOverviewCard(
                  profile: _profile(),
                  runtimeConfig: _runtimeConfig(),
                  smartRouting: true,
                  compileWarningCount: 0,
                  tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
                  hostDiagnostics: null,
                  notificationPermission: null,
                  pathProbeResult: null,
                  exportingDiagnostics: false,
                  onExportDiagnostics: () => exports++,
                ),
              ),
            );
          }),
        ),
      ),
    ));
    final exportButton =
        find.bySemanticsIdentifier(diagnosticsExportSemanticsIdentifier);
    expect(tester.getTopLeft(exportButton).dy,
        greaterThan(tester.getTopLeft(find.text(t.diagnosticOverview)).dy));
    await tester.tap(exportButton);
    expect(exports, 1);
    expect(tester.takeException(), isNull);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'diagnostics keeps the next step visible and discloses limitations ${language.name}',
        (tester) async {
      final t = AppStrings(language);
      await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: SingleChildScrollView(
                      child: DiagnosticsOverviewCard(
            profile: _profile(),
            runtimeConfig: _runtimeConfig(),
            smartRouting: true,
            compileWarningCount: 0,
            tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
            hostDiagnostics: null,
            notificationPermission: null,
            pathProbeResult: null,
            exportingDiagnostics: false,
            onExportDiagnostics: () {},
          ))))));
      expect(find.textContaining('${t.diagnosticNext} · '), findsOneWidget);
      expect(find.text(t.diagnosticTrafficUnknown), findsNothing);
      final details = find
          .bySemanticsIdentifier(diagnosticsOverviewDetailsSemanticsIdentifier);
      await tester.ensureVisible(details);
      await tester.tap(details);
      await tester.pumpAndSettle();
      expect(find.text(t.diagnosticNoCurrentEvidence), findsOneWidget);
      expect(find.text(t.diagnosticTrafficUnknown), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }

  test('diagnostic overview prioritizes two alerts and collapses the rest', () {
    const findings = [
      DiagnosticFinding(
        key: 'ok',
        severity: DiagnosticSeverity.ok,
        title: 'ok',
        detail: 'ok',
      ),
      DiagnosticFinding(
        key: 'warning-1',
        severity: DiagnosticSeverity.warning,
        title: 'warning 1',
        detail: 'warning 1',
      ),
      DiagnosticFinding(
        key: 'error',
        severity: DiagnosticSeverity.error,
        title: 'error',
        detail: 'error',
      ),
      DiagnosticFinding(
        key: 'warning-2',
        severity: DiagnosticSeverity.warning,
        title: 'warning 2',
        detail: 'warning 2',
      ),
    ];

    final presentation = diagnosticsOverviewPresentation(findings);

    expect(presentation.primary.map((item) => item.key), [
      'error',
      'warning-1',
    ]);
    expect(presentation.details.map((item) => item.key), [
      'warning-2',
      'ok',
    ]);
  });

  testWidgets('DiagnosticsPage renders setup actions without runtime config',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);
    var picked = false;
    var openedConfig = false;

    await tester.pumpWidget(
      _wrap(
        DiagnosticsPage(
          profile: null,
          runtimeConfig: null,
          busy: false,
          smartRouting: true,
          compileWarningCount: 0,
          tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
          hostDiagnostics: null,
          notificationPermission: null,
          probeUrlController: controller,
          result: null,
          runtimeRefreshedAt: null,
          runtimeRefreshInProgress: false,
          exportDiagnosticsInProgress: false,
          onPickFile: () => picked = true,
          onOpenConfig: () => openedConfig = true,
          onProbe: () {},
          onRefreshRuntimeData: () {},
          onClearRuntimeDiagnostics: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    expect(find.text('先导入一个配置'), findsOneWidget);
    expect(find.textContaining('在“配置”中导入 YAML、HTTPS 订阅或备份'), findsOneWidget);

    await tester.tap(find.widgetWithText(FilledButton, '选择 YAML 文件'));
    await tester.tap(find.widgetWithText(OutlinedButton, '打开配置'));
    await tester.pump();

    expect(picked, isTrue);
    expect(openedConfig, isTrue);
  });

  testWidgets(
      'DiagnosticsPage keeps saved-profile hydration distinct from setup',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);

    await tester.pumpWidget(
      _wrap(
        DiagnosticsPage(
          profile: null,
          runtimeConfig: null,
          profileHydration:
              const ProfileHydrationState.noActiveProfile(attempt: 1),
          hasSavedProfiles: true,
          busy: false,
          smartRouting: true,
          compileWarningCount: 0,
          tunnelStatus: _tunnelStatus(TunnelLifecycleStateView.stopped),
          hostDiagnostics: null,
          notificationPermission: null,
          probeUrlController: controller,
          result: null,
          runtimeRefreshedAt: null,
          runtimeRefreshInProgress: false,
          exportDiagnosticsInProgress: false,
          onPickFile: () {},
          onOpenConfig: () {},
          onProbe: () {},
          onRefreshRuntimeData: () {},
          onClearRuntimeDiagnostics: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    expect(find.text('先导入一个配置'), findsNothing);
    expect(find.text('请选择一个已保存配置'), findsOneWidget);
  });

  testWidgets('DiagnosticsOverviewCard summarizes findings and exports',
      (tester) async {
    _useLargeViewport(tester);
    var exported = false;

    await tester.pumpWidget(
      _wrap(
        DiagnosticsOverviewCard(
          profile: _profile(),
          runtimeConfig: _runtimeConfig(),
          smartRouting: true,
          compileWarningCount: 1,
          tunnelStatus: _tunnelStatus(
            TunnelLifecycleStateView.running,
            tunActive: true,
            commandServerActive: true,
          ),
          hostDiagnostics: null,
          notificationPermission: NotificationPermissionView(
            granted: true,
            required: true,
            requested: true,
          ),
          pathProbeResult: _pathProbeResult(),
          exportingDiagnostics: false,
          onExportDiagnostics: () => exported = true,
        ),
      ),
    );

    expect(find.text('诊断总览'), findsOneWidget);
    expect(find.text('问题'), findsWidgets);
    expect(find.text('提醒'), findsWidgets);
    expect(find.text('正常'), findsWidgets);
    expect(
      find.bySemanticsIdentifier(diagnosticsExportSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(
        diagnosticsOverviewDetailsSemanticsIdentifier,
      ),
      findsOneWidget,
    );
    expect(find.textContaining('查看其余'), findsOneWidget);

    await tester.tap(find.widgetWithText(OutlinedButton, '导出诊断'));
    await tester.pump();

    expect(exported, isTrue);
  });

  testWidgets('DiagnosticsPage wires path and runtime observation actions',
      (tester) async {
    _usePhoneViewport(tester);
    final controller =
        TextEditingController(text: 'https://cp.cloudflare.com/generate_204');
    addTearDown(controller.dispose);
    var probed = false;
    var refreshed = false;
    var cleared = false;
    RuleOverlayDraft? addedRule;

    await tester.pumpWidget(
      _wrap(
        DiagnosticsPage(
          profile: _profile(),
          runtimeConfig: _runtimeConfig(
            observations: [
              _observation(
                host: 'blocked.example.com',
                outbound: 'Proxy',
                suspect: true,
                reason: 'timeout',
                observedAt: 300,
              ),
            ],
            metricSamples: [
              _metricSample(
                matchValue: 'blocked.example.com',
                path: _path(type: 'proxy_group', name: 'Proxy'),
                success: false,
                failureReason: 'timeout',
                recordedAt: 350,
              ),
            ],
          ),
          busy: false,
          smartRouting: true,
          compileWarningCount: 0,
          tunnelStatus: _tunnelStatus(
            TunnelLifecycleStateView.running,
            tunActive: true,
            commandServerActive: true,
          ),
          hostDiagnostics: null,
          notificationPermission: NotificationPermissionView(
            granted: true,
            required: true,
            requested: true,
          ),
          probeUrlController: controller,
          result: _pathProbeResult(),
          runtimeRefreshedAt: DateTime.fromMillisecondsSinceEpoch(
            1700000000000,
          ),
          runtimeRefreshInProgress: false,
          exportDiagnosticsInProgress: false,
          onPickFile: () {},
          onOpenConfig: () {},
          onProbe: () => probed = true,
          onRefreshRuntimeData: () => refreshed = true,
          onClearRuntimeDiagnostics: () => cleared = true,
          onReviewAndAddRule: (draft) => addedRule = draft,
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    expect(find.text('实时连接', skipOffstage: false), findsWidgets);
    expect(find.text('home.yaml', skipOffstage: false), findsWidgets);
    expect(
      find.textContaining('profile_123', skipOffstage: false),
      findsNothing,
    );
    expect(
      find.text(
        'blocked.example.com · 待核对1 · 失败1',
        skipOffstage: false,
      ),
      findsOneWidget,
    );
    final overview = find.bySemanticsIdentifier(
      diagnosticsOverviewSemanticsIdentifier,
      skipOffstage: false,
    );
    final connection = find.bySemanticsIdentifier(
      diagnosticsCurrentConnectionSemanticsIdentifier,
      skipOffstage: false,
    );
    expect(overview, findsOneWidget);
    expect(connection, findsOneWidget);
    expect(
      tester.getTopLeft(overview).dy,
      lessThan(tester.getTopLeft(connection).dy),
    );
    expect(
      find.bySemanticsIdentifier(diagnosticsExportSemanticsIdentifier),
      findsOneWidget,
    );
    final diagnosticsScroll =
        find.bySemanticsIdentifier(diagnosticsPageScrollSemanticsIdentifier);
    expect(diagnosticsScroll, findsOneWidget);
    final diagnosticsScrollable = find.descendant(
      of: diagnosticsScroll,
      matching: find.byWidgetPredicate(
        (widget) =>
            widget is Scrollable &&
            widget.restorationId == diagnosticsPageScrollSemanticsIdentifier,
      ),
    );
    expect(diagnosticsScrollable, findsOneWidget);
    final refreshRuntime = find.byTooltip('刷新连接', skipOffstage: false);
    await tester.scrollUntilVisible(
      refreshRuntime,
      300,
      scrollable: diagnosticsScrollable,
    );
    await tester.pumpAndSettle();
    expect(refreshRuntime.hitTestable(), findsOneWidget);
    await tester.tap(refreshRuntime);
    await tester.tap(find.byTooltip('清除诊断数据'));
    await tester.pump();
    final probePath = find.widgetWithText(
      FilledButton,
      '探测路径',
      skipOffstage: false,
    );
    await tester.scrollUntilVisible(
      probePath,
      300,
      scrollable: diagnosticsScrollable,
    );
    await tester.pumpAndSettle();
    expect(find.text('路径诊断'), findsOneWidget);
    await tester.tap(probePath);

    expect(probed, isTrue);
    expect(refreshed, isTrue);
    expect(cleared, isTrue);

    final observationTitle = find.descendant(
      of: find.byWidgetPredicate(
        (widget) =>
            widget is Semantics &&
            (widget.properties.identifier ?? '')
                .startsWith('$runtimeObservationResultSemanticsIdentifier.'),
      ),
      matching: find.text('blocked.example.com'),
    );
    await tester.scrollUntilVisible(
      observationTitle,
      -300,
      scrollable: diagnosticsScrollable,
    );
    await tester.pumpAndSettle();
    expect(observationTitle.hitTestable(), findsOneWidget);
    await tester.tap(observationTitle);
    await tester.pumpAndSettle();
    final observationHeader = find.ancestor(
      of: observationTitle,
      matching: find.byWidgetPredicate(
        (widget) =>
            widget is Semantics &&
            (widget.properties.identifier ?? '')
                .startsWith('$runtimeObservationResultSemanticsIdentifier.'),
      ),
    );
    expect(observationHeader, findsOneWidget);
    final headerIdentifier =
        tester.widget<Semantics>(observationHeader).properties.identifier!;
    final observationDetails = find.bySemanticsIdentifier(
      headerIdentifier.replaceFirst(runtimeObservationResultSemanticsIdentifier,
          runtimeObservationDetailsSemanticsIdentifier),
    );
    expect(observationDetails, findsOneWidget);
    final createRuleButton = find.descendant(
      of: observationDetails,
      matching: find.widgetWithText(OutlinedButton, '生成规则'),
    );
    await tester.scrollUntilVisible(
      createRuleButton,
      300,
      scrollable: diagnosticsScrollable,
    );
    await tester.pumpAndSettle();
    expect(createRuleButton.hitTestable(), findsOneWidget);
    await tester.tap(createRuleButton);
    await tester.pump();

    expect(addedRule, isNotNull);
    expect(addedRule!.kind, 'DOMAIN');
    expect(addedRule!.value, 'blocked.example.com');
    expect(addedRule!.candidatePaths.map((path) => path.label), [
      'DIRECT',
      'Proxy',
    ]);
  });

  testWidgets('folding retains a single diagnostics overview and DNS action',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(814, 890);
    addTearDown(tester.view.reset);
    final probe = TextEditingController();
    addTearDown(probe.dispose);
    var opens = 0;
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.zh,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        debugShowCheckedModeBanner: false,
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: DiagnosticsPage(
            profile: _profile(),
            runtimeConfig: _runtimeConfig(),
            busy: false,
            smartRouting: true,
            compileWarningCount: 0,
            tunnelStatus: _tunnelStatus(
              TunnelLifecycleStateView.running,
              tunActive: true,
              commandServerActive: true,
            ),
            hostDiagnostics: null,
            notificationPermission: NotificationPermissionView(
                granted: false, required: true, requested: true),
            probeUrlController: probe,
            result: null,
            runtimeRefreshedAt: null,
            runtimeRefreshInProgress: false,
            exportDiagnosticsInProgress: false,
            onPickFile: () {},
            onOpenConfig: () {},
            onProbe: null,
            onRefreshRuntimeData: () {},
            onClearRuntimeDiagnostics: () {},
            onReviewAndAddRule: (_) {},
            onReviewAndEditRule: (_) {},
            onClearCacheEntry: (_) {},
            onStartTunnel: () {},
            onStopTunnel: () {},
            onExportDiagnostics: () {},
            onOpenAppSettings: () {},
            onOpenBatterySettings: () {},
            onOpenDnsDiagnostics: () => opens++,
          ),
        ),
      ),
    ));
    final overview =
        find.bySemanticsIdentifier(diagnosticsOverviewSemanticsIdentifier);
    final connection = find
        .bySemanticsIdentifier(diagnosticsCurrentConnectionSemanticsIdentifier);
    final dns = find.byKey(const ValueKey('diagnostics-dns-records'));
    final overviewElement = tester.element(overview);
    final firstFinding = tester
        .widget<DiagnosticFindingTile>(find.byType(DiagnosticFindingTile).first)
        .finding;
    expect(firstFinding.action, isNotEmpty);
    expect(find.textContaining(firstFinding.action), findsOneWidget);
    for (final size in const [
      Size(814, 890),
      Size(1140, 760),
      Size(360, 780)
    ]) {
      tester.view.physicalSize = size;
      await tester.pumpAndSettle();
      expect(tester.element(overview), same(overviewElement));
      expect(find.bySemanticsIdentifier(diagnosticsExportSemanticsIdentifier),
          findsOneWidget);
      expect(dns, findsOneWidget);
      final summaryRect = tester.getRect(overview);
      final connectionRect = tester.getRect(connection);
      if (size.width >= 720) {
        expect(summaryRect.right, lessThan(connectionRect.left));
        expect(summaryRect.contains(tester.getCenter(dns)), isTrue);
      } else {
        expect(summaryRect.bottom, lessThan(connectionRect.top));
      }
      expect(tester.getSize(dns).height, greaterThanOrEqualTo(48));
      expect(tester.takeException(), isNull);
    }
    await tester.ensureVisible(dns);
    await tester.pumpAndSettle();
    await tester.tap(dns);
    expect(opens, 1);
  });

  testWidgets('DiagnosticsPage hides observations from a different owner',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);

    await tester.pumpWidget(
      _wrap(
        DiagnosticsPage(
          profile: _profile(),
          runtimeConfig: _runtimeConfig(
            observations: [
              _observation(
                host: 'previous-session.example',
                suspect: true,
                reason: 'closed without downstream traffic',
                observedAt: 1784250405,
                provenance: _runtimeProvenance(
                  session: TunnelSessionCursorView(
                    opaqueId:
                        'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
                    generation: 2,
                    revision: 3,
                    updatedAt: 1784265419000,
                  ),
                ),
              ),
              _observation(
                host: 'current-session.example',
                observedAt: 1784265425,
              ),
            ],
          ),
          busy: false,
          smartRouting: false,
          compileWarningCount: 0,
          tunnelStatus: _tunnelStatus(
            TunnelLifecycleStateView.running,
            tunActive: true,
            commandServerActive: true,
          ),
          hostDiagnostics: null,
          notificationPermission: null,
          probeUrlController: controller,
          result: null,
          runtimeRefreshedAt: null,
          runtimeRefreshInProgress: false,
          exportDiagnosticsInProgress: false,
          onPickFile: () {},
          onOpenConfig: () {},
          onProbe: () {},
          onRefreshRuntimeData: () {},
          onClearRuntimeDiagnostics: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
          onStartTunnel: () {},
          onStopTunnel: () {},
          onExportDiagnostics: () {},
          onOpenAppSettings: () {},
          onOpenBatterySettings: () {},
        ),
      ),
    );

    expect(find.textContaining('current-session.example'), findsWidgets);
    expect(find.textContaining('previous-session.example'), findsNothing);
  });
}

void _useLargeViewport(WidgetTester tester) {
  tester.view.physicalSize = const Size(1000, 2200);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

void _usePhoneViewport(WidgetTester tester) {
  tester.view.physicalSize = const Size(692, 763);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

Widget _wrap(Widget child) {
  return AppStringsScope(
    language: AppLanguage.zh,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      home: Scaffold(
        body: SizedBox(
          width: 1000,
          height: 2200,
          child: child,
        ),
      ),
    ),
  );
}

ProfileView _profile() {
  return ProfileView.fromJson({
    'id': 'profile_123',
    'source_name': 'home.yaml',
    'engine': 'mihomo',
  });
}

TunnelStatusView _tunnelStatus(
  TunnelLifecycleStateView state, {
  bool tunActive = false,
  bool commandServerActive = false,
  TunnelSessionCursorView? session,
}) {
  final currentSession = session ?? _currentSession();
  final active = state == TunnelLifecycleStateView.running ||
      state == TunnelLifecycleStateView.stopping;
  return tunnelStatusFixture(
    state: state,
    profileId: active ? 'profile_123' : null,
    ingressActive: tunActive,
    controlEndpointActive: commandServerActive,
    session: active ? currentSession : session,
    artifactApply: active
        ? _appliedArtifact()
        : const TunnelArtifactApplyView.notRequired(),
  );
}

RuntimeConfigView _runtimeConfig({
  List<RuntimeObservationView> observations = const [],
  List<MetricSampleView> metricSamples = const [],
}) {
  final paths = [
    _path(type: 'direct', name: ''),
    _path(type: 'proxy_group', name: 'Proxy'),
  ];
  return RuntimeConfigView(
    profileId: 'profile_123',
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    ),
    runtimePolicy: RuntimePolicyView(
      enabled: true,
      candidatePaths: paths,
      strategy: 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 512 * 1024,
    ),
    availablePaths: paths,
    ruleOverlays: const [],
    decisionCache: const [],
    observations: observations,
    observationTotal: observations.length,
    metricSamples: metricSamples,
    metricSampleTotal: metricSamples.length,
  );
}

RuntimeObservationView _observation({
  required String host,
  String outbound = 'DIRECT',
  bool suspect = false,
  String reason = '',
  int observedAt = 0,
  RuntimeEvidenceProvenanceView? provenance,
}) {
  return RuntimeObservationView(
    state: 'closed',
    host: host,
    destination: '203.0.113.$observedAt:443',
    rule: '',
    outbound: outbound,
    outboundType: outbound == 'DIRECT' ? 'direct' : 'proxy_group',
    chain: [outbound],
    uploadBytes: suspect ? 512 : 2048,
    downloadBytes: suspect ? 0 : 4096,
    createdAt: observedAt - 1,
    observedAt: observedAt,
    closedAt: observedAt,
    suspect: suspect,
    reason: reason,
    provenance: provenance ?? _runtimeProvenance(),
  );
}

MetricSampleView _metricSample({
  required String matchValue,
  required PathRefView path,
  required bool success,
  String failureReason = '',
  int recordedAt = 0,
  RuntimeEvidenceProvenanceView? provenance,
}) {
  return MetricSampleView(
    matchKind: 'DOMAIN',
    matchValue: matchValue,
    path: path,
    success: success,
    latencyMs: success ? 50 : 0,
    throughputBps: success ? 4096 : 0,
    transferBytes: success ? 8192 : 0,
    failureReason: failureReason,
    recordedAt: recordedAt,
    provenance: provenance ?? _runtimeProvenance(),
  );
}

TunnelSessionCursorView _currentSession() => TunnelSessionCursorView(
      opaqueId:
          'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
      generation: 2,
      revision: 3,
      updatedAt: 1784265419000,
    );

TunnelArtifactIdentityView _currentArtifact() => TunnelArtifactIdentityView(
      configSha256:
          'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
      sourceStateVersion: CoreStateVersionView(
        lineage: 's1:11111111111111111111111111111111',
        generation: 1,
      ),
      smartRouting: true,
    );

TunnelArtifactApplyView _appliedArtifact() {
  final artifact = _currentArtifact();
  return TunnelArtifactApplyView.checked(
    state: TunnelArtifactApplyStateView.applied,
    targetCoreStateVersion: artifact.sourceStateVersion,
    appliedCoreStateVersion: artifact.sourceStateVersion,
    desiredArtifact: artifact,
    appliedArtifact: artifact,
  );
}

RuntimeEvidenceProvenanceView _runtimeProvenance({
  TunnelSessionCursorView? session,
}) =>
    RuntimeEvidenceProvenanceView(
      profileId: 'profile_123',
      tunnelSession: session ?? _currentSession(),
      tunnelArtifact: _currentArtifact(),
      producerOpaqueId: 'rm1:11111111111111111111111111111111',
      producerGeneration: 1,
      producerKind: 'connection_monitor',
    );

PathProbeResultView _pathProbeResult() {
  return PathProbeResultView.fromJson({
    'url': 'https://blocked.example.com',
    'expected': '200-599',
    'results': [
      {
        'path': {'type': 'direct'},
        'tag': 'direct',
        'ok': false,
        'error': 'timeout',
      },
      {
        'path': {'type': 'proxy_group', 'name': 'Proxy'},
        'tag': 'Proxy',
        'ok': true,
        'delay_ms': 200,
      },
    ],
  });
}

PathRefView _path({required String type, required String name}) {
  return PathRefView(type: type, name: name);
}
