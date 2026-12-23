import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_grants.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/config/config_policy_presets.dart';
import 'package:netpilot/design/connection_controls.dart';
import 'package:netpilot/design/experience_components.dart';
import 'package:netpilot/home/app_settings_sheet.dart';
import 'package:netpilot/home/current_status_explanation_sheet.dart';
import 'package:netpilot/home/home_shell.dart';
import 'package:netpilot/home/simple_home_page.dart';
import 'package:netpilot/home/home_status_explanation.dart';
import 'package:netpilot/home/ordinary_traffic_entry.dart';
import 'package:netpilot/help/netpilot_help_center.dart';
import 'package:netpilot/rules/routing_intervention_panel.dart';
import 'package:netpilot/rules/routing_grant_status.dart';

import 'support/product_test_fonts.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadProductTestFonts);

  testWidgets(
      'visible saved permissions refresh the runtime with the same reader',
      (tester) async {
    final grants = _LiveMatchGrants();
    var runtimeReads = 0;
    Widget view(bool visible, {bool connected = true}) => MaterialApp(
        home: TickerMode(
            enabled: visible,
            child: RoutingGrantReader(
              client: grants,
              profileId: 'fixture',
              configurationRevision: 'fixture-revision',
              onActiveRead: connected
                  ? () {
                      runtimeReads++;
                    }
                  : null,
              child: const SizedBox.shrink(),
            )));
    await tester.pumpWidget(view(true));
    await tester.pump();
    expect((grants.reads, runtimeReads), (1, 1));
    await tester.pumpWidget(view(true));
    await tester.pump(const Duration(seconds: 21));
    expect((grants.reads, runtimeReads), (2, 2));
    await tester.pumpWidget(view(false));
    await tester.pump(const Duration(seconds: 21));
    expect((grants.reads, runtimeReads), (2, 2));
    await tester.pumpWidget(view(true, connected: false));
    await tester.pump();
    expect((grants.reads, runtimeReads), (3, 2));
    await tester.pumpWidget(view(true));
    await tester.pump();
    expect((grants.reads, runtimeReads), (4, 3));
    grants.state = 'revoked';
    await tester.pump(const Duration(seconds: 21));
    expect((grants.reads, runtimeReads), (5, 3));
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'MATCH direct shows the reviewed backup and boundaries at both widths',
      (tester) async {
    final client = _LiveMatchGrants();
    final record = (await client.read("fixture")).slots.single.record;
    addTearDown(tester.view.reset);
    for (final width in [330.0, 720.0]) {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = Size(width, 750);
      await tester.pumpWidget(_productSurface(
          RoutingGrantStatus(
              active: [record],
              child: OrdinaryTrafficEntry(
                safetyFences: true,
                client: client,
                profileId: "fixture",
                configurationRevision: "fixture-revision",
                connected: true,
                onOpen: () async {},
              )),
          language: AppLanguage.zh));
      await tester.pumpAndSettle();
      for (final label in ['备用策略组', '日常代理', '比较可用节点', '直连 → 代理']) {
        expect(find.text(label), findsOneWidget);
      }
      expect(find.text('未授权'), findsNothing);
      expect(tester.takeException(), isNull);
    }
    record.permissions.otherGroups
        .add(pb.EnhancementGrantGroupBinding(name: 'Other'));
    await tester.pumpWidget(_productSurface(
        RoutingGrantStatus(
            active: [record],
            child: OrdinaryTrafficEntry(
              safetyFences: true,
              client: client,
              profileId: "fixture",
              configurationRevision: "fixture-revision",
              connected: true,
              onOpen: () async {},
            )),
        language: AppLanguage.zh));
    await tester.pumpAndSettle();
    expect(find.text('比较可用节点'), findsNothing);
    expect(find.text('直连 → 代理'), findsOneWidget);
  });

  testWidgets('cached tabs pause grant reads and refresh on return',
      (tester) async {
    final grants = _EmptyVisualGrants();
    Widget tab(bool active) => MaterialApp(
            home: TickerMode(
          enabled: active,
          child: RoutingGrantReader(
            client: grants,
            profileId: 'fixture',
            configurationRevision: 'fixture-revision',
            child: const SizedBox.shrink(),
          ),
        ));
    await tester.pumpWidget(tab(true));
    await tester.pump();
    expect(grants.reads, 1);
    await tester.pumpWidget(tab(false));
    await tester.pump(const Duration(seconds: 21));
    expect(grants.reads, 1);
    await tester.pumpWidget(tab(true));
    await tester.pump();
    expect(grants.reads, 2);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'authorization shows each direction and distinguishes an unknown snapshot',
      (tester) async {
    final client = _EmptyVisualGrants();
    for (final (toProxy, toDirect, label) in [
      (null, null, '待确认'),
      (false, false, '未授权'),
      (true, false, '直连 → 代理'),
      (false, true, '代理 → 直连'),
      (true, true, '双向'),
    ]) {
      final record = pb.EnhancementGrantRecord();
      record.ensurePermissions()
        ..directToProxy = toProxy ?? false
        ..proxyToDirect = toDirect ?? false;
      await tester.pumpWidget(_productSurface(
        RoutingGrantStatus(
          active: toProxy == null ? null : [record],
          child: OrdinaryTrafficEntry(
            safetyFences: true,
            client: client,
            profileId: 'fixture',
            configurationRevision: 'fixture-revision',
            connected: true,
            onOpen: () async {},
          ),
        ),
        language: AppLanguage.zh,
      ));
      await tester.pumpAndSettle();
      expect(find.text(label),
          findsNWidgets(toProxy != true && toDirect != true ? 3 : 1));
    }
  });
  for (final language in AppLanguage.values) {
    testWidgets('authorization cards show complete titles in ${language.name}',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final titles = language == AppLanguage.zh
          ? ['组内选线', '跨策略组选路', '直连与代理互切']
          : ['Within a group', 'Other groups', 'Direct / proxy switching'];
      final grants = _EmptyVisualGrants();
      for (final (viewport, column, scale) in [
        (360.0, 328.0, 1.0),
        (898.0, 424.0, 1.0),
        (898.0, 424.0, 1.3),
        (360.0, 328.0, 2.0),
      ]) {
        tester.view.physicalSize = Size(viewport, 820);
        await tester.pumpWidget(_productSurface(
          Align(
            alignment: Alignment.topRight,
            child: SizedBox(
              width: column,
              child: OrdinaryTrafficEntry(
                safetyFences: true,
                client: grants,
                profileId: 'fixture',
                configurationRevision: 'fixture-revision',
                connected: true,
                onOpen: () async {},
              ),
            ),
          ),
          language: language,
          textScale: scale,
        ));
        await tester.pumpAndSettle();
        for (final title in titles) {
          final text = tester.renderObject<RenderParagraph>(find.text(title));
          expect(text.didExceedMaxLines, isFalse,
              reason: '"$title" was clipped at width $column and scale $scale');
        }
        expect(tester.takeException(), isNull);
      }
    });
  }

  testWidgets('AeroGrid wide policy choices and authorization cards',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(950, 430);
    addTearDown(tester.view.reset);
    final policies = [
      for (final (index, id) in [
        'smart-balanced-v1',
        'stable-v1',
        'large-transfer-v1',
        'direct-first-v1',
      ].indexed)
        BuiltInPolicyResolutionView(
          ref: BuiltInPolicyRefView(id: id, version: 1),
          displayNameKey: id,
          descriptionKey: id,
          iconKey: '',
          displayOrder: index,
          compatibility: RoutingPolicyCompatibilityView.applicable,
          issues: const [],
          requiresProxyPathSelection: false,
        ),
    ];
    final picked = <BuiltInPolicyResolutionView>[];
    final grants = _EmptyVisualGrants();
    Widget surface(double scale) => _productSurface(
          RoutingGrantReader(
              client: grants,
              profileId: _runningVisualProfile.id,
              configurationRevision: 'fixture-revision',
              child: Padding(
                padding: const EdgeInsets.all(10),
                child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(
                        flex: 4,
                        child: ConfigPolicyPresets(
                          catalog: BuiltInPolicyCatalogView(
                            profileId: _runningVisualProfile.id,
                            profileContentSha256:
                                _runningVisualProfile.contentSha256,
                            policies: policies,
                            stateVersion: _runningVisualRuntime.stateVersion,
                            catalogSha256: '',
                          ),
                          current: policies.first.ref,
                          busy: false,
                          loading: false,
                          onLoad: () {},
                          onSelect: picked.add,
                          onOpen: () {},
                          onOpenGrants: () {},
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        flex: 8,
                        child: OrdinaryTrafficEntry(
                          safetyFences: true,
                          client: grants,
                          profileId: _runningVisualProfile.id,
                          configurationRevision: 'fixture-revision',
                          connected: true,
                          onOpen: () async {},
                        ),
                      ),
                    ]),
              )),
          language: AppLanguage.zh,
          textScale: scale,
        );
    await tester.pumpWidget(surface(1));
    await tester.pumpAndSettle();
    expect(find.text('安全边界'), findsOneWidget);
    expect(tester.takeException(), isNull);
    await expectLater(find.byKey(const Key('product-preview')),
        matchesGoldenFile('goldens/aerogrid_policy_wide.png'));
    await tester.pumpWidget(surface(1.3));
    await tester.pumpAndSettle();
    for (final label in ['智能选路', '组内选线', '智能均衡', '稳定优先', '尚未授权换线范围，授权后生效']) {
      final text = tester.renderObject<RenderParagraph>(find.text(label));
      expect(text.didExceedMaxLines, isFalse, reason: label);
    }
    expect(find.byKey(const Key('config-policy-zero-grant-cta')).hitTestable(),
        findsOneWidget);
    expect(tester.takeException(), isNull);
    await _preview(tester, 'smart-routing-policy-1.3x');
    await tester.tap(find.text('稳定优先'));
    expect(picked.single.ref, policies[1].ref);
  });
  for (final language in AppLanguage.values) {
    testWidgets('first-run Home import in ${language.name}', (tester) async {
      _useReferencePhone(tester);
      await precacheReliefBackground(tester);
      var imports = 0;
      await tester.pumpWidget(
        _productSurface(
          SimpleHomePage(
            profile: null,
            profiles: const [],
            runtimeConfig: null,
            tunnelStatus: TunnelStatusView.stopped(),
            notificationPermission: null,
            busy: false,
            stopInProgress: false,
            failureResolutionInProgress: false,
            onImport: () => imports++,
            onImportSubscription: () {},
            onRestoreBackup: () {},
            onSelectProfile: (_) {},
            onOpenPolicy: () {},
            onOpenProfiles: () {},
            onOpenDiagnostics: () {},
            onOpenActivity: () {},
            onStart: () {},
            onStop: () {},
            onOpenSystemSettings: () {},
          ),
          language: language,
        ),
      );
      await tester.pumpAndSettle();

      await expectLater(
        find.byKey(const Key('product-preview')),
        matchesGoldenFile(language == AppLanguage.zh
            ? 'goldens/product_home_first_run_zh.png'
            : 'goldens/product_home_first_run.png'),
      );
      await tester.tap(find
          .bySemanticsIdentifier(simpleHomePickProfileFileSemanticsIdentifier));
      expect(imports, 1);
    });
  }

  testWidgets('modern running Home visual contract', (tester) async {
    _useReferencePhone(tester);
    await tester.pumpWidget(
      _productSurface(
        SimpleHomePage(
          profile: _runningVisualProfile,
          profiles: const [],
          runtimeConfig: _runningVisualRuntime,
          tunnelStatus: _runningVisualStatus,
          notificationPermission: null,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onOpenPolicy: () {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onOpenActivity: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );
    await tester.pumpAndSettle();

    await expectLater(
      find.byKey(const Key('product-preview')),
      matchesGoldenFile('goldens/product_home_running.png'),
    );
  });

  testWidgets('single-theme Settings summary visual contract', (tester) async {
    _useReferencePhone(tester);
    await precacheReliefBackground(tester);
    var diagnostics = 0;
    await tester.pumpWidget(_productSurface(ConnectionControlsScope(
      controlsBuilder: (context,
              {required compact, required localOperationInProgress}) =>
          ConnectionControlBar(
        profile: _runningVisualProfile,
        tunnelStatus: _runningVisualStatus,
        compact: compact,
        busy: false,
        stopInProgress: false,
        failureResolutionInProgress: false,
        onStartTunnel: () {},
        onRunSecondaryTunnelAction: () {},
      ),
      child: HomeShell(
        route: HomeRoute.home,
        page: _runningHome(onStop: () {}),
        operation: const UiOperationState.idle(),
        onRouteSelected: (_) {},
        appDiagnostics: const HostApplicationDiagnosticsView(
            versionName: '0.1.1', versionCode: 2002),
        onOpenDiagnostics: () => diagnostics++,
      ),
    )));
    await tester
        .tap(find.bySemanticsIdentifier(homeSettingsSemanticsIdentifier));
    await tester.pumpAndSettle();
    final stop =
        find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable();
    final close =
        find.bySemanticsIdentifier(appSettingsCloseSemanticsIdentifier);
    expect(stop, findsOneWidget);
    expect(tester.getRect(close).top,
        greaterThanOrEqualTo(tester.getRect(stop).bottom));
    await expectLater(find.byKey(const Key('product-preview')),
        matchesGoldenFile('goldens/product_settings_summary.png'));
    await tester.tap(find
        .bySemanticsIdentifier(appSettingsOpenDiagnosticsSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(diagnostics, 1);
    expect(find.byType(AppSettingsSheet), findsOneWidget);
  });

  testWidgets('catalog-only Home shows routing scope without a global winner',
      (tester) async {
    _useReferencePhone(tester);
    await tester.pumpWidget(_productSurface(
      _runningHome(onStop: () {}, catalogOnly: true),
    ));
    await tester.pumpAndSettle();
    expect(find.textContaining('Start with the original rule;'), findsNothing);
    expect(find.textContaining('AUTO'), findsNothing);
    await _preview(tester, 'home-catalog-en');
    await expectLater(
      find.byKey(const Key('product-preview')),
      matchesGoldenFile('goldens/product_home_catalog.png'),
    );
  });

  testWidgets('routing intervention chain visual contract', (tester) async {
    _useRoutingReference(tester);
    await tester.pumpWidget(
      _productSurface(
        SingleChildScrollView(
          padding: const EdgeInsets.all(16),
          child: RepaintBoundary(
            key: const Key('routing-panel-golden'),
            child: RoutingInterventionPanel(
              config: _routingRuntimeConfig(),
              smartRouting: true,
            ),
          ),
        ),
      ),
    );
    await tester.tap(find.text('How NetPilot works with YAML'));
    await tester.pumpAndSettle();

    final panel = find.byKey(const Key('routing-panel-golden'));
    final bounds = tester.getRect(panel);
    expect(bounds.top, greaterThanOrEqualTo(0));
    expect(bounds.bottom, lessThanOrEqualTo(1280),
        reason: 'The golden must include the complete panel and final guide');
    await expectLater(
      panel,
      matchesGoldenFile('goldens/product_routing_intervention.png'),
    );
  });

  for (final language in AppLanguage.values) {
    testWidgets('connection detail hierarchy ${language.name}', (tester) async {
      _useReferencePhone(tester);
      final t = AppStrings(language);
      await tester.pumpWidget(_productSurface(
        _runningHome(onStop: () {}),
        language: language,
      ));
      await tester.pumpAndSettle();
      await tester.tap(find.bySemanticsIdentifier(
        simpleHomeStatusExplanationSemanticsIdentifier,
      ));
      await tester.pumpAndSettle();
      expect(find.text(t.statusEvidence), findsNothing);
      await _preview(tester, 'connection-detail-${language.name}');
      await expectLater(
        find.byType(BottomSheet),
        matchesGoldenFile(
            'goldens/product_connection_detail_${language.name}.png'),
      );
      await tester.tap(find.text(t.statusDetails));
      await tester.pumpAndSettle();
      await _preview(tester, 'connection-detail-${language.name}-expanded');
      expect(find.text(t.statusEvidence), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }

  for (final language in AppLanguage.values) {
    testWidgets(
        'real-font catalog Home stays usable at default scale ${language.name}',
        (tester) async {
      _useSize(tester, const Size(360, 640));
      var stops = 0;
      final t = AppStrings(language);
      await tester.pumpWidget(_productSurface(
        _runningHome(onStop: () => stops++, catalogOnly: true),
        language: language,
      ));
      await tester.pumpAndSettle();
      await _preview(tester, 'home-${language.name}');
      await tester.pumpWidget(_productSurface(
        _runningHome(onStop: () => stops++, catalogOnly: true),
        language: language,
        textScale: 1,
      ));
      await tester.pumpAndSettle();
      final action = find.widgetWithText(OutlinedButton, t.disconnect);
      _expectWholeWord(tester, find.text(t.disconnect), t.disconnect);
      final before = tester.getRect(action);
      final details = find.byKey(const Key('home-routing-details-toggle'));
      await tester.scrollUntilVisible(details, 200, maxScrolls: 10);
      await tester.pumpAndSettle();
      await tester.tap(details);
      await tester.pumpAndSettle();
      final summary =
          find.bySemanticsIdentifier(simpleHomeRouteSummarySemanticsIdentifier);
      await tester.scrollUntilVisible(summary, 200, maxScrolls: 10);
      await tester.pumpAndSettle();
      expect(tester.getRect(action), before);
      expect(
          find.text(language == AppLanguage.zh
              ? '默认出口由原配置规则决定'
              : 'Original profile rules determine the default route'),
          findsOneWidget);
      expect(
          find.text(language == AppLanguage.zh
              ? '自动调整仅限已明确授权的范围；拒绝和固定路径限制仍有效'
              : 'Automatic adaptation is limited to explicitly authorized scopes; rejection and fixed-path restrictions remain enforced'),
          findsOneWidget);
      expect(find.textContaining('AUTO'), findsNothing);
      await _preview(tester, 'home-catalog-${language.name}-default');
      await tester.tap(action);
      expect(stops, 1);
      expect(tester.takeException(), isNull);
    });
    for (final size in [
      const Size(360, 640),
      const Size(393, 873),
      const Size(640, 360)
    ]) {
      testWidgets(
          'real-font Home keeps whole words and live Stop at default scale ${language.name} $size',
          (tester) async {
        _useSize(tester, size);
        var stops = 0;
        final t = AppStrings(language);
        await tester.pumpWidget(_productSurface(
          _runningHome(onStop: () => stops++),
          language: language,
          textScale: 1,
        ));
        await tester.pumpAndSettle();
        final action = find.widgetWithText(OutlinedButton, t.disconnect);
        final statusText =
            find.text(homeConnectionLabel(t, TunnelLifecycleStateView.running));
        _expectWholeWord(tester, find.text(t.disconnect), t.disconnect);
        if (language == AppLanguage.en) {
          for (final word in t.connectionRunning.split(' ')) {
            _expectWholeWord(tester, statusText, word);
          }
        }
        final text = tester.widget<Text>(statusText);
        expect(
            text.style?.fontSize,
            greaterThanOrEqualTo(Theme.of(tester.element(statusText))
                .textTheme
                .titleLarge!
                .fontSize!));
        final before = tester.getRect(action);
        expect(before.width, greaterThanOrEqualTo(48));
        expect(before.height, greaterThanOrEqualTo(48));
        expect(before.top, greaterThanOrEqualTo(0));
        expect(before.bottom, lessThanOrEqualTo(size.height));
        await tester.drag(find.byKey(const ValueKey('simple-home-page')),
            const Offset(0, -350));
        await tester.pumpAndSettle();
        expect(tester.getRect(action), before,
            reason: 'Stop must stay outside the scrolled content');
        await _preview(
            tester, 'home-${language.name}-${size.width.toInt()}-default');
        await tester.tap(find.bySemanticsIdentifier(
          simpleHomeStatusExplanationSemanticsIdentifier,
        ));
        await tester.pumpAndSettle();
        final detailAction = find.bySemanticsIdentifier(
          currentStatusExplanationPrimaryActionSemanticsIdentifier,
        );
        final close = find.bySemanticsIdentifier(
          currentStatusExplanationCloseSemanticsIdentifier,
        );
        final detailRect = tester.getRect(detailAction);
        expect(detailRect.width, greaterThanOrEqualTo(48));
        expect(detailRect.height, greaterThanOrEqualTo(48));
        expect(tester.getRect(close).width, greaterThanOrEqualTo(48));
        expect(tester.getRect(close).height, greaterThanOrEqualTo(48));
        expect(detailAction.hitTestable(), findsOneWidget);
        expect(close.hitTestable(), findsOneWidget);
        final disclosure = find.text(t.statusDetails);
        await tester.scrollUntilVisible(disclosure, 150,
            scrollable: find
                .descendant(
                  of: find.byType(CurrentStatusExplanationSheet),
                  matching: find.byType(Scrollable),
                )
                .first);
        await tester.tap(disclosure);
        await tester.pumpAndSettle();
        expect(tester.getRect(detailAction), detailRect);
        expect(detailAction.hitTestable(), findsOneWidget);
        expect(close.hitTestable(), findsOneWidget);
        await _preview(tester,
            'connection-detail-${language.name}-${size.width.toInt()}-default');
        await tester.tap(close);
        await tester.pumpAndSettle();
        await tester.tap(action);
        expect(stops, 1);
        expect(tester.takeException(), isNull);
      });
    }
    for (final width in [320.0, 360.0, 393.0, 600.0]) {
      // This phase follows the user's default-font contract, not a separate
      // large-text redesign. Keep both languages, widths and real interaction.
      for (final scale in [1.0]) {
        testWidgets(
            'real-font language selector remains legible ${language.name} $width $scale',
            (tester) async {
          _useSize(tester, Size(width, 873));
          AppLanguage? selected;
          await tester.pumpWidget(_productSurface(
            const AppSettingsSheet(),
            language: language,
            textScale: scale,
            onLanguageChanged: (value) => selected = value,
          ));
          await tester.pumpAndSettle();
          final t = AppStrings(language);
          _expectWholeWord(
              tester, find.text(t.languageSetting), t.languageSetting);
          _expectWholeWord(tester, find.text('English'), 'English');
          final label = tester.getRect(find.text(t.languageSetting));
          final selector = tester
              .getRect(find.byType(ExperienceSegmentedControl<AppLanguage>));
          expect(label.overlaps(selector), isFalse);
          expect(selector.left, greaterThanOrEqualTo(0));
          expect(selector.right, lessThanOrEqualTo(width));
          await _preview(
              tester, 'settings-${language.name}-${width.toInt()}-${scale}x');
          final next =
              language == AppLanguage.en ? AppLanguage.zh : AppLanguage.en;
          await tester
              .tap(find.text(next == AppLanguage.en ? 'English' : '中文'));
          expect(selected, next);
          expect(tester.takeException(), isNull);
        });
      }
    }
    testWidgets(
        'routing explanation scrolls to working final guide at default scale ${language.name}',
        (tester) async {
      _useSize(tester, const Size(360, 640));
      final t = AppStrings(language);
      await tester.pumpWidget(_productSurface(
        SingleChildScrollView(
            padding: const EdgeInsets.all(16),
            child: RoutingInterventionPanel(
                config: _routingRuntimeConfig(), smartRouting: true)),
        language: language,
        textScale: 1,
      ));
      await tester.tap(find.text(t.routingInterventionTitle));
      await tester.pumpAndSettle();
      final help = find.bySemanticsIdentifier(
          runtimePolicyInterventionHelpSemanticsIdentifier);
      await tester.ensureVisible(help);
      await tester.pumpAndSettle();
      final bounds = tester.getRect(help);
      expect(bounds.bottom, lessThanOrEqualTo(640));
      expect(bounds.top, greaterThanOrEqualTo(0));
      await _preview(tester, 'routing-end-${language.name}-default');
      await tester.tap(help);
      await tester.pumpAndSettle();
      expect(find.bySemanticsIdentifier(netPilotHelpCenterSemanticsIdentifier),
          findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
}

Widget _productSurface(
  Widget child, {
  AppLanguage language = AppLanguage.en,
  double textScale = 1,
  ValueChanged<AppLanguage>? onLanguageChanged,
}) {
  return AppStringsScope(
    language: language,
    onLanguageChanged: onLanguageChanged ?? (_) {},
    child: MaterialApp(
      theme: NetPilotTheme.data(),
      themeMode: ThemeMode.light,
      builder: (context, child) => MediaQuery(
        data: MediaQuery.of(context)
            .copyWith(textScaler: TextScaler.linear(textScale)),
        child: RepaintBoundary(
          key: const Key('product-preview'),
          child: child!,
        ),
      ),
      home: Scaffold(
        body: SizedBox.expand(
          child: ColoredBox(color: NetPilotTheme.canvas, child: child),
        ),
      ),
    ),
  );
}

class _EmptyVisualGrants extends Fake implements EnhancementGrantClientPort {
  int reads = 0;
  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId) async {
    reads++;
    return pb.ReadEnhancementGrantsResponse(
      profileId: profileId,
      configurationRevision: 'fixture-revision',
    );
  }
}

SimpleHomePage _runningHome({
  required VoidCallback onStop,
  bool catalogOnly = false,
}) =>
    SimpleHomePage(
      profile: _runningVisualProfile,
      profiles: const [],
      runtimeConfig:
          catalogOnly ? _catalogVisualRuntime : _runningVisualRuntime,
      tunnelStatus: catalogOnly ? _catalogVisualStatus : _runningVisualStatus,
      notificationPermission: null,
      busy: false,
      stopInProgress: false,
      failureResolutionInProgress: false,
      onImport: () {},
      onSelectProfile: (_) {},
      onOpenPolicy: () {},
      onOpenProfiles: () {},
      onOpenDiagnostics: () {},
      onOpenActivity: () {},
      onStart: () {},
      onStop: onStop,
      onOpenSystemSettings: () {},
    );

void _expectWholeWord(WidgetTester tester, Finder finder, String word) {
  final paragraph = tester.renderObject<RenderParagraph>(finder);
  final text = paragraph.text.toPlainText();
  final start = text.indexOf(word);
  expect(start, greaterThanOrEqualTo(0));
  final boxes = paragraph.getBoxesForSelection(
      TextSelection(baseOffset: start, extentOffset: start + word.length));
  expect(boxes, hasLength(1),
      reason: 'Visible word "$word" must not split across lines');
}

Future<void> _preview(WidgetTester tester, String name) async {
  final directory = Platform.environment['NETPILOT_VISUAL_REVIEW_DIR'];
  if (directory == null) return;
  final boundary = tester.renderObject<RenderRepaintBoundary>(
      find.byKey(const Key('product-preview')));
  await tester.runAsync(() async {
    final image = await boundary.toImage();
    final data = await image.toByteData(format: ui.ImageByteFormat.png);
    await Directory(directory).create(recursive: true);
    await File('$directory/$name.png').writeAsBytes(data!.buffer.asUint8List());
    image.dispose();
  });
}

void _useSize(WidgetTester tester, Size size) {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

RuntimeConfigView _routingRuntimeConfig() {
  final direct = PathRefView(type: 'direct', name: '');
  final auto = PathRefView(type: 'proxy_group', name: 'AUTO');
  return RuntimeConfigView(
    profileId: 'profile-visual',
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 9,
    ),
    runtimePolicy: RuntimePolicyView(
      enabled: true,
      candidatePaths: [auto, direct],
      strategy: 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 512 * 1024,
    ),
    availablePaths: [auto, direct],
    ruleOverlays: [
      RuleOverlayView(
        id: 'fixed-rule',
        enabled: true,
        kind: 'DOMAIN',
        value: 'internal.example',
        strategy: 'manual_order',
        cacheTtlSeconds: 604800,
        candidatePaths: const [],
        fixedPath: direct,
      ),
      RuleOverlayView(
        id: 'candidate-rule',
        enabled: true,
        kind: 'DOMAIN-SUFFIX',
        value: 'branch.example',
        strategy: 'balanced',
        cacheTtlSeconds: 604800,
        candidatePaths: [auto, direct],
        fixedPath: null,
      ),
    ],
    decisionCache: const [],
    observations: const [],
    observationTotal: 0,
    metricSamples: const [],
    metricSampleTotal: 0,
  );
}

const _visualProfileHash =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _visualPolicyHash =
    'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';

final _runningVisualProfile = ProfileView(
  id: 'profile-visual',
  sourceName: 'Everyday-network-20260915-892a635f1656.yaml',
  configHash: 'visual-config',
  engine: 'mihomo',
  nodes: const [],
  proxyGroups: const [],
  rules: const [],
  warnings: const [],
  contentSizeBytes: 1024,
  contentSha256: _visualProfileHash,
);

final _runningVisualRuntime = (() {
  final base = _routingRuntimeConfig();
  return base.copyWith(
    routingPolicy: RoutingPolicyBundleView(
      profileId: 'profile-visual',
      mode: RoutingPolicyModeView.builtIn,
      builtIn: const BuiltInPolicyRefView(
        id: 'smart-balanced-v1',
        version: 1,
      ),
      runtimePolicy: base.runtimePolicy,
      dynamicRulesEnabled: true,
      policySha256: _visualPolicyHash,
      resolvedProfileContentSha256: _visualProfileHash,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      issues: const [],
      migrationState: RoutingPolicyMigrationStateView.adopted,
    ),
    adaptiveRoutingPolicy: AdaptiveRoutingPolicySummaryView(
      schemaVersion: 1,
      canonicalPolicySha256: _visualPolicyHash,
      adaptiveScope: AdaptiveRoutingScopeView.fallbackOnly,
      enforcementMode: AdaptiveRoutingEnforcementModeView.enforce,
      optimizationEnabled: true,
      allowedPathCount: 2,
      directAllowed: true,
      proxyAllowed: true,
      connectionFallbackEnabled: true,
      maxParallelAttempts: 2,
    ),
  );
})();

final _runningVisualStatus = TunnelStatusView(
  lifecycle: TunnelLifecycleView(
    state: TunnelLifecycleStateView.running,
    session: TunnelSessionIdentityView.session(
      TunnelSessionCursorView(
        opaqueId: 'visual-session',
        generation: 1,
        revision: 1,
        updatedAt: 1700000000000,
      ),
    ),
    artifactApply: const TunnelArtifactApplyView.notRequired(),
  ),
  runtime: TunnelRuntimeView(
    transition:
        const TunnelTransitionView(phase: TunnelTransitionPhaseView.idle),
    hostRuntimeActive: true,
    ingressActive: true,
    controlEndpointActive: true,
    nativeOwnerConfirmed: true,
    observedAt: 1700000000000,
    monitor: RuntimeMonitorStatusView(
      connectionState: RuntimeMonitorConnectionStateView.connected,
      adaptiveRoutePlanRefreshState: AdaptiveRoutePlanRefreshStateView.ready,
      adaptiveRoutePlan: AdaptiveRoutePlanStatusView(
        installed: true,
        profileId: 'profile-visual',
        profileContentSha256: _visualProfileHash,
        canonicalPolicySha256: _visualPolicyHash,
        networkContextId: 'network:visual',
        generation: 9,
        planCount: 1,
        droppedPlanCount: 0,
        primary: const AdaptiveRoutePathView(
          type: 'proxy_group',
          name: 'AUTO',
        ),
        secondary: const AdaptiveRoutePathView(type: 'direct', name: ''),
        confidenceBps: 8200,
        validUntilUnixMs: DateTime.now().millisecondsSinceEpoch + 60000,
        hedgeDelayMs: 350,
        eligibleCandidateCount: 2,
        constraintClass: AdaptiveRouteConstraintClassView.fallback,
        constraintSource: AdaptiveRouteConstraintSourceView.profileFallback,
        enforcementMode: AdaptiveRouteEnforcementModeView.enforce,
        reason: AdaptiveRoutePlanReasonView.highestWeightedScore,
      ),
    ),
  ),
);

final _catalogVisualRuntime = _runningVisualRuntime.copyWith(
  adaptiveRoutingPolicy: AdaptiveRoutingPolicySummaryView(
    schemaVersion: 1,
    canonicalPolicySha256: _visualPolicyHash,
    adaptiveScope: AdaptiveRoutingScopeView.allRules,
    enforcementMode: AdaptiveRoutingEnforcementModeView.enforce,
    optimizationEnabled: true,
    allowedPathCount: 2,
    directAllowed: true,
    proxyAllowed: true,
    connectionFallbackEnabled: true,
    maxParallelAttempts: 2,
  ),
);

final _catalogVisualStatus = TunnelStatusView(
  lifecycle: _runningVisualStatus.lifecycle,
  runtime: TunnelRuntimeView(
    transition:
        const TunnelTransitionView(phase: TunnelTransitionPhaseView.idle),
    hostRuntimeActive: true,
    ingressActive: true,
    controlEndpointActive: true,
    nativeOwnerConfirmed: true,
    observedAt: 1700000000000,
    monitor: RuntimeMonitorStatusView(
      connectionState: RuntimeMonitorConnectionStateView.connected,
      adaptiveRoutePlanRefreshState: AdaptiveRoutePlanRefreshStateView.ready,
      adaptiveRoutePlan: AdaptiveRoutePlanStatusView(
        installed: true,
        defaultEntryAbsent: true,
        profileId: 'profile-visual',
        profileContentSha256: _visualProfileHash,
        canonicalPolicySha256: _visualPolicyHash,
        networkContextId: 'network:visual',
        generation: 9,
        planCount: 2,
        droppedPlanCount: 0,
        validUntilUnixMs: DateTime.now().millisecondsSinceEpoch + 60000,
        catalogIdentitySha256: 'sha256:${'c' * 64}',
        templateCount: 2,
        targetPlanCount: 0,
        overlayPlanCount: 0,
        enforcementMode: AdaptiveRouteEnforcementModeView.enforce,
      ),
    ),
  ),
);

void _useReferencePhone(WidgetTester tester) {
  tester.view.physicalSize = const Size(393, 873);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

void _useRoutingReference(WidgetTester tester) {
  tester.view.physicalSize = const Size(393, 1280);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

class _LiveMatchGrants extends _EmptyVisualGrants {
  String state = 'active';
  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId) async {
    final v = await super.read(profileId);
    final slot =
        pb.EnhancementGrantSlot(profileId: profileId, desiredState: state);
    final r = slot.ensureRecord()..origin = 'explicit_review_confirm';
    r.ensureSource()
      ..profileId = profileId
      ..configurationRevision = v.configurationRevision;
    r.ensureScope().ensureRule()
      ..ruleSpace = 'main'
      ..kind = 'MATCH'
      ..originalAdapter = 'DIRECT'
      ..originalAdapterType = 'direct';
    r.ensurePermissions()
      ..directToProxy = true
      ..otherGroups.add(pb.EnhancementGrantGroupBinding(name: '日常代理'));
    v.slots.add(slot);
    return v;
  }
}
