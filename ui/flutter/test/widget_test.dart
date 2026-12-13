import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/widgets/presentation.dart'
    show CompiledExecutionSummaryPanel;
import 'package:netpilot/design/connection_choice_field.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;

import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/factory.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/config/config_widgets.dart';
import 'package:netpilot/diagnostics/diagnostics_page.dart';
import 'package:netpilot/diagnostics/runtime_observations_panel.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/advanced_workspace.dart';
import 'package:netpilot/home/app_settings_sheet.dart';
import 'package:netpilot/home/current_status_explanation_sheet.dart';
import 'package:netpilot/home/home_dialogs.dart';
import 'package:netpilot/home/home_shell.dart';
import 'package:netpilot/design/experience_navigation.dart';
import 'package:netpilot/home/simple_home_page.dart';
import 'package:netpilot/main.dart';

import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/rules/enhancement_grants_page.dart';

import 'enhancement_grants_page_test.dart' as grant_fixture;
import 'support/enhancement_cache_fixtures.dart' show CacheIntentStore;
import 'support/control_v1_test_support.dart';
import 'support/tunnel_status_fixtures.dart';

const _requestingHostRuntimeTransition = TunnelTransitionView(
  phase: TunnelTransitionPhaseView.requestingHostRuntime,
  startedAt: 1000,
  elapsedMs: 500,
  timeoutMs: 15000,
);

const _awaitingAuthorizationTransition = TunnelTransitionView(
  phase: TunnelTransitionPhaseView.awaitingAuthorization,
  startedAt: 1000,
  timeoutMs: 15000,
);

const _startingRuntimeTransition = TunnelTransitionView(
  phase: TunnelTransitionPhaseView.startingRuntime,
  startedAt: 1000,
  timeoutMs: 45000,
);

const _requestingHostRuntimeEvents = <TunnelRuntimeEventView>[
  TunnelRuntimeEventView(
    kind: TunnelRuntimeEventKindView.startRequested,
    observedAt: 100,
    detail: 'request received',
    lifecycleState: TunnelLifecycleStateView.starting,
  ),
  TunnelRuntimeEventView(
    kind: TunnelRuntimeEventKindView.lifecycleChanged,
    observedAt: 200,
    detail: 'requesting VPN start',
    lifecycleState: TunnelLifecycleStateView.starting,
  ),
];

TunnelFailureView _platformHostFailure(String message) =>
    TunnelFailureView.remote(
      code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION.value,
      origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST.value,
      message: message,
      retryable: true,
    );

void main() {
  late NetPilotBridge bridge;

  void expectRedactedDiagnosticFinding(
    String data,
    String key, {
    required String severity,
  }) {
    final pattern = RegExp(
      'diagnostic_finding_\\d+_key=${RegExp.escape(key)}\\n'
      'diagnostic_finding_\\d+_severity=${RegExp.escape(severity)}\\n'
      'diagnostic_finding_\\d+_title=<redacted-free-text>\\n'
      'diagnostic_finding_\\d+_detail=<redacted-free-text>',
    );
    expect(
      pattern.hasMatch(data),
      isTrue,
      reason: 'finding $key must keep typed metadata and redact free text',
    );
  }

  setUp(() {
    MockBridge.reset();
    bridge = createNetPilotBridge(
      hostBinding: testControlV1HostBinding(),
      useMockHost: true,
    );
  });

  Future<void> revealText(WidgetTester tester, String text) async {
    await tester.scrollUntilVisible(
      find.text(text),
      120,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
  }

  Future<void> revealInScroll(
    WidgetTester tester,
    Finder scrollable,
    Finder target,
  ) async {
    final position = tester.state<ScrollableState>(scrollable).position;
    Offset scrollGutter() {
      final rect = tester.getRect(scrollable);
      return Offset(rect.left + 2, rect.center.dy);
    }

    await tester.dragFrom(scrollGutter(), const Offset(0, 10000));
    await tester.pumpAndSettle();
    for (var attempt = 0; attempt < 80; attempt += 1) {
      // A lazy ListView may not have built the target yet. A `.first` finder
      // throws until that child exists; keep scrolling the owned list.
      var matches = <Element>[];
      try {
        matches = target.evaluate().toList(growable: false);
      } on StateError {
        matches = <Element>[];
      }
      if (matches.isNotEmpty) {
        await tester.ensureVisible(find.byWidget(matches.first.widget));
        await tester.pumpAndSettle();
        return;
      }
      await tester.dragFrom(scrollGutter(), const Offset(0, -160));
      await tester.pump(const Duration(milliseconds: 50));
    }
    final visibleButtonLabels = tester
        .widgetList<Text>(
          find.descendant(
            of: find.byType(ButtonStyleButton),
            matching: find.byType(Text),
          ),
        )
        .map((widget) => widget.data)
        .whereType<String>()
        .toList(growable: false);
    final visibleTexts = tester
        .widgetList<Text>(find.byType(Text))
        .map((widget) => widget.data)
        .whereType<String>()
        .take(40)
        .toList(growable: false);
    final scrollElement = tester.element(scrollable);
    final ancestorListView =
        scrollElement.findAncestorWidgetOfExactType<ListView>();
    fail(
      'Target was not found in the requested scrollable; '
      'buttons=$visibleButtonLabels, texts=$visibleTexts, '
      'scroll=${tester.widget<Scrollable>(scrollable)}, '
      'ancestorListKey=${ancestorListView?.key}, '
      'max=${position.maxScrollExtent}.',
    );
  }

  Future<void> revealDiagnostics(
    WidgetTester tester,
    Finder target,
  ) async {
    final diagnosticsScroll = find.byWidgetPredicate(
      (widget) =>
          widget is Scrollable &&
          widget.restorationId == diagnosticsPageScrollSemanticsIdentifier,
    );
    expect(diagnosticsScroll, findsOneWidget);
    await revealInScroll(tester, diagnosticsScroll, target);
  }

  Future<void> expandDiagnosticOverviewDetails(WidgetTester tester) async {
    final details = find.bySemanticsIdentifier(
      diagnosticsOverviewDetailsSemanticsIdentifier,
    );
    if (details.evaluate().isEmpty) return;
    final tile = find.descendant(
      of: details,
      matching: find.byType(ExpansionTile),
    );
    expect(tile, findsOneWidget);
    await revealDiagnostics(tester, tile);
    await tester.tap(tile);
    await tester.pumpAndSettle();
  }

  Future<void> revealConfig(WidgetTester tester, Finder target) async {
    final configScroll = find.byWidgetPredicate(
      (widget) =>
          widget is Scrollable &&
          widget.restorationId == configPageScrollSemanticsIdentifier,
    );
    expect(configScroll, findsOneWidget);
    await revealInScroll(tester, configScroll, target);
  }

  Future<void> revealHome(WidgetTester tester, Finder target) async {
    if (target.hitTestable().evaluate().isNotEmpty) return;
    final homeScroll = find.byWidgetPredicate(
      (widget) =>
          widget is Scrollable &&
          widget.restorationId == simpleHomeScrollSemanticsIdentifier,
    );
    expect(homeScroll, findsOneWidget);
    await revealInScroll(tester, homeScroll, target);
  }

  Future<void> tapPickProfileFileButton(WidgetTester tester) async {
    Finder pickButton = find.widgetWithText(FilledButton, '选择 YAML 文件');
    final homeImport = find.descendant(
        of: find.byType(SimpleHomePage),
        matching: find.bySemanticsIdentifier(
            simpleHomePickProfileFileSemanticsIdentifier));
    if (homeImport.evaluate().isNotEmpty) {
      await tester.ensureVisible(homeImport);
      await tester.tap(homeImport);
      await tester.pumpAndSettle();
      pickButton =
          find.bySemanticsIdentifier(configPickProfileFileSemanticsIdentifier);
      if (pickButton.evaluate().isEmpty) {
        return; // Home opens the picker directly.
      }
    } else if (find
        .bySemanticsIdentifier(configPageScrollSemanticsIdentifier)
        .evaluate()
        .isNotEmpty) {
      final sources =
          find.bySemanticsIdentifier(configSourcesSemanticsIdentifier);
      await revealConfig(tester, sources);
      await tester.tap(sources);
      await tester.pumpAndSettle();
      pickButton =
          find.bySemanticsIdentifier(configPickProfileFileSemanticsIdentifier);
    }
    await tester.ensureVisible(pickButton);
    await tester.pumpAndSettle();
    await tester.tap(pickButton);
  }

  Future<void> chooseFullDiagnosticExport(WidgetTester tester) async {
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 200));
    final fullEvidence = find.bySemanticsIdentifier(
      diagnosticExportFullEvidenceSemanticsIdentifier,
    );
    expect(fullEvidence, findsOneWidget);
    await tester.tap(fullEvidence);
  }

  Future<void> chooseSummaryDiagnosticExport(WidgetTester tester) async {
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 200));
    final summary = find.bySemanticsIdentifier(
      diagnosticExportSummarySemanticsIdentifier,
    );
    expect(summary, findsOneWidget);
    await tester.tap(summary);
  }

  Future<void> openDiagnosticExportDialog(WidgetTester tester) async {
    var tooltip = find.byTooltip('导出诊断');
    var outlinedButton = find.widgetWithText(OutlinedButton, '导出诊断');
    var iconButton = find.ancestor(
      of: tooltip,
      matching: find.byType(IconButton),
    );
    if (outlinedButton.evaluate().isEmpty && iconButton.evaluate().isEmpty) {
      await tester.tap(
        find.bySemanticsIdentifier(activityDestinationIdentifier),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('target-open-diagnostics')));
      await tester.pumpAndSettle();
      await revealDiagnostics(tester, outlinedButton);
      tooltip = find.byTooltip('导出诊断');
      outlinedButton = find.widgetWithText(OutlinedButton, '导出诊断');
      iconButton = find.ancestor(
        of: tooltip,
        matching: find.byType(IconButton),
      );
    }
    for (final element in [
      ...outlinedButton.evaluate(),
      ...iconButton.evaluate(),
    ]) {
      final widget = element.widget;
      if (widget is OutlinedButton) {
        if (widget.onPressed == null) continue;
        widget.onPressed!();
        return;
      }
      if (widget is IconButton) {
        if (widget.onPressed == null) continue;
        widget.onPressed!();
        return;
      }
    }
    fail('No enabled diagnostics export action was found.');
  }

  Future<void> exportFullDiagnostics(WidgetTester tester) async {
    await openDiagnosticExportDialog(tester);
    await chooseFullDiagnosticExport(tester);
    await tester.pumpAndSettle();
  }

  Future<void> exportSummaryDiagnostics(WidgetTester tester) async {
    await openDiagnosticExportDialog(tester);
    await chooseSummaryDiagnosticExport(tester);
    await tester.pumpAndSettle();
  }

  Future<void> pickProfileFile(WidgetTester tester) async {
    await tapPickProfileFileButton(tester);
    await tester.pumpAndSettle();
    expect(find.text('导入预览'), findsOneWidget);
    expect(find.text('确认后才会保存这份 YAML，并切换为当前配置。'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(importProfilePreviewNameSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('导入来源：mock-profile.yaml'), findsOneWidget);
    await tester.ensureVisible(find.widgetWithText(FilledButton, '确认导入'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, '确认导入'));
    await tester.pumpAndSettle();
  }

  Future<void> openHome(WidgetTester tester) async {
    if (find.byKey(const Key('routing-custom-page')).evaluate().isNotEmpty) {
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('routing-custom-page')), findsNothing);
    }
    await tester.tap(
      find.bySemanticsIdentifier(homePrimaryHomeSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
  }

  Future<void> switchToEnglish(WidgetTester tester) async {
    await tester.tap(
      find.bySemanticsIdentifier(homeSettingsSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('English'));
    await tester.pumpAndSettle();
    await tester.tap(
      find.bySemanticsIdentifier(appSettingsCloseSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
  }

  Future<void> openAdvancedSection(
    WidgetTester tester,
    String sectionIdentifier,
  ) async {
    if (find.byKey(const Key('routing-custom-page')).evaluate().isNotEmpty) {
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('routing-custom-page')), findsNothing);
    }
    final destinationIdentifier = switch (sectionIdentifier) {
      advancedProfilesSemanticsIdentifier => profilesDestinationIdentifier,
      advancedDiagnosticsSemanticsIdentifier => activityDestinationIdentifier,
      _ => profilesDestinationIdentifier,
    };
    await tester.tap(find.bySemanticsIdentifier(destinationIdentifier));
    await tester.pumpAndSettle();
    if (sectionIdentifier == advancedDiagnosticsSemanticsIdentifier) {
      await tester.tap(find.byKey(const Key('target-open-diagnostics')));
      await tester.pumpAndSettle();
    }
    if (sectionIdentifier == advancedPolicySemanticsIdentifier ||
        sectionIdentifier == advancedRulesSemanticsIdentifier) {
      final section = find.bySemanticsIdentifier(sectionIdentifier);
      await revealConfig(tester, section);
      expect(section, findsOneWidget);
      await tester.tap(section);
      await tester.pumpAndSettle();
    }
  }

  Future<void> openAdvancedProfiles(WidgetTester tester) async {
    await openAdvancedSection(tester, advancedProfilesSemanticsIdentifier);
    final rawYaml =
        find.bySemanticsIdentifier(configRawYamlSemanticsIdentifier);
    await revealConfig(tester, rawYaml);
    if (find
        .descendant(of: rawYaml, matching: find.byType(TextField))
        .evaluate()
        .isEmpty) {
      await tester.tap(rawYaml);
      await tester.pumpAndSettle();
    }
  }

  Future<void> openAdvancedPolicy(WidgetTester tester) async {
    await openAdvancedSection(tester, advancedPolicySemanticsIdentifier);
    await tester.tap(find.byKey(const Key('routing-custom-open')));
    await tester.pumpAndSettle();
  }

  Future<void> openAdvancedRules(WidgetTester tester) =>
      openAdvancedSection(tester, advancedRulesSemanticsIdentifier);

  Future<void> openNewRuleEditor(WidgetTester tester) async {
    final valueField = find.widgetWithText(TextField, '域名后缀');
    if (valueField.evaluate().isNotEmpty) return;
    final disclosure = find.text('新建规则');
    await tester.ensureVisible(disclosure);
    await tester.pumpAndSettle();
    await tester.tap(disclosure);
    await tester.pumpAndSettle();
    expect(valueField, findsOneWidget);
  }

  Future<void> openAdvancedDiagnostics(WidgetTester tester) =>
      openAdvancedSection(tester, advancedDiagnosticsSemanticsIdentifier);

  Future<void> importCurrentText(WidgetTester tester) async {
    final importButton = find.widgetWithText(FilledButton, '预览并导入');
    if (importButton.evaluate().isEmpty) {
      await revealConfig(tester, importButton);
    }
    await tester.ensureVisible(importButton);
    await tester.pumpAndSettle();
    await tester.tap(importButton);
    await tester.pumpAndSettle();
    expect(find.text('导入预览'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, '确认导入'));
    await tester.pumpAndSettle();
  }

  test('NetPilotBridge caps runtime config payload size', () async {
    await bridge.runtimeConfig('mock-profile');
    expect(MockBridge.lastRuntimeConfigMaxObservations, 200);
    expect(MockBridge.lastRuntimeConfigMaxMetricSamples, 200);

    await bridge.runtimeConfig('mock-profile', preview: true);
    expect(MockBridge.lastRuntimeConfigMaxObservations, 40);
    expect(MockBridge.lastRuntimeConfigMaxMetricSamples, 40);

    await bridge.runtimeConfig(
      'mock-profile',
      maxObservations: 1000,
      maxMetricSamples: 1000,
    );
    expect(MockBridge.lastRuntimeConfigMaxObservations, 200);
    expect(MockBridge.lastRuntimeConfigMaxMetricSamples, 200);
  });

  testWidgets('Chinese app and modal controls use Chinese semantics', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    final context =
        tester.element(find.byKey(const ValueKey('simple-home-page')));
    final material = MaterialLocalizations.of(context);
    expect(Localizations.localeOf(context).languageCode, 'zh');
    expect(material.modalBarrierDismissLabel, isNot('Dismiss'));

    await tester.tap(find.byTooltip('设置'));
    await tester.pumpAndSettle();
    expect(find.bySemanticsLabel('关闭设置'), findsWidgets);
    expect(find.bySemanticsLabel('Dismiss'), findsNothing);
  });

  testWidgets(
      'Android uses predictive back and reduced motion removes route time in both directions',
      (tester) async {
    final navigator = GlobalKey<NavigatorState>();
    addTearDown(tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
    await tester
        .pumpWidget(NetPilotApp(bridge: bridge, navigatorKey: navigator));
    await tester.pumpAndSettle();
    PageTransitionsTheme transitions() =>
        Theme.of(navigator.currentContext!).pageTransitionsTheme;
    expect(transitions().builders[TargetPlatform.android],
        isA<PredictiveBackPageTransitionsBuilder>());
    tester.platformDispatcher.accessibilityFeaturesTestValue =
        const FakeAccessibilityFeatures(disableAnimations: true);
    await tester.pump();
    final route = MaterialPageRoute<void>(
        builder: (_) => const Scaffold(body: Text('Detail')));
    navigator.currentState!.push(route);
    await tester.pump();
    expect(route.transitionDuration, Duration.zero);
    expect(route.reverseTransitionDuration, Duration.zero);
    expect(route.animation!.isCompleted, isTrue);
    navigator.currentState!.pop();
    await tester.pumpAndSettle();
    expect(find.text('Detail'), findsNothing);
  });

  testWidgets('NetPilot home renders actions', (WidgetTester tester) async {
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    expect(find.text('NetPilot'), findsOneWidget);
    expect(find.text('预览版'), findsOneWidget);
    expect(find.text('连接'), findsOneWidget);
    expect(
      find.descendant(
        of: find.bySemanticsIdentifier(activityDestinationIdentifier),
        matching: find.text('访问'),
      ),
      findsOneWidget,
    );
    expect(find.text('控制'), findsNothing);
    expect(find.text('规则'), findsNothing);
    expect(find.text('系统诊断'), findsNothing);
    expect(find.text('配置'), findsOneWidget);
    expect(find.text('导入连接配置'), findsOneWidget);
    expect(find.text('尚未连接'), findsOneWidget);
    expect(find.text('YAML 文件'), findsOneWidget);
    expect(find.text('打开高级工作区'), findsNothing);
    expect(find.byKey(const ValueKey('simple-home-page')), findsOneWidget);
  });

  testWidgets('Home and connection details reopen the unsaved profile draft',
      (tester) async {
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();
    await openAdvancedProfiles(tester);
    const draft = 'mode: rule\nrules: [MATCH,DIRECT]';
    await tester.enterText(find.byType(TextField).first, draft);
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();

    for (final useDetails in [false, true]) {
      await openHome(tester);
      expect(find.text('有一份未保存的配置'), findsOneWidget);
      expect(find.text('导入连接配置'), findsNothing);
      if (useDetails) {
        await tester.tap(find.bySemanticsIdentifier(
            simpleHomeStatusExplanationSemanticsIdentifier));
        await tester.pumpAndSettle();
        final primary = find.bySemanticsIdentifier(
            currentStatusExplanationPrimaryActionSemanticsIdentifier);
        expect(find.descendant(of: primary, matching: find.text('继续编辑配置')),
            findsOneWidget);
        await tester.tap(primary);
      } else {
        await tester.tap(find.bySemanticsIdentifier(
            simpleHomeResumeProfileDraftSemanticsIdentifier));
      }
      await tester.pumpAndSettle();
      expect(find.bySemanticsIdentifier(configPageScrollSemanticsIdentifier),
          findsOneWidget);
      final rawYaml =
          find.bySemanticsIdentifier(configRawYamlSemanticsIdentifier);
      await revealConfig(tester, rawYaml);
      final field =
          find.descendant(of: rawYaml, matching: find.byType(TextField));
      if (field.evaluate().isEmpty) {
        await tester.tap(rawYaml);
        await tester.pumpAndSettle();
      }
      expect(tester.widget<TextField>(field).controller?.text, draft);
    }
    expect((await bridge.listProfiles()).profiles, isEmpty);
  });

  testWidgets(
      'current policy stays stable and selectable after an advanced rules round trip',
      (WidgetTester tester) async {
    final policyBridge = testNetPilotBridge(
      controlV1Client: _WidgetRoutingPolicyClient(),
    );
    await tester.pumpWidget(NetPilotApp(bridge: policyBridge));
    await tester.pumpAndSettle();
    await pickProfileFile(tester);

    final listed = await policyBridge.listProfiles();
    final runtime = await policyBridge.runtimeConfig(listed.activeProfileId);
    expect(runtime.routingPolicy?.builtIn?.id, 'smart-balanced-v1');

    final ribbonPolicy = find.descendant(
      of: find.byKey(const ValueKey('home-connection-ribbon')),
      matching: find.text('智能均衡'),
    );
    expect(ribbonPolicy, findsNothing);
    final ordinaryRouting =
        find.bySemanticsIdentifier('netpilot.home.daily_routing');
    expect(ordinaryRouting, findsNothing);
    await tester.tap(find.widgetWithText(TextButton, '跳过引导'));
    await tester.pumpAndSettle();
    expect(ordinaryRouting, findsOneWidget);
    await openAdvancedRules(tester);
    expect(find.textContaining('当前策略'), findsNothing);
    await openHome(tester);
    expect(ribbonPolicy, findsNothing);
    await openAdvancedSection(tester, advancedPolicySemanticsIdentifier);
    expect(find.text('智能选路'), findsOneWidget);
    expect(
        find.descendant(
          of: find
              .bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
          matching: find.text('智能均衡'),
        ),
        findsOneWidget);
    await tester.tap(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    await tester.tap(
      find.byKey(const ValueKey('simple-policy-smart-balanced-v1')),
    );
    await tester.pumpAndSettle();
    expect(
      find.descendant(
        of: find.byType(AlertDialog),
        matching: find.textContaining('自动兼顾速度与可用性'),
      ),
      findsOneWidget,
    );
    await tester.tap(find.widgetWithText(FilledButton, '使用此策略'));
    await tester.pumpAndSettle();

    expect(find.text('智能均衡'), findsOneWidget);
    await tester.ensureVisible(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    await tester.tap(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    expect(
      find.descendant(
        of: find.byKey(
          const ValueKey('simple-policy-smart-balanced-v1'),
        ),
        matching: find.byIcon(Icons.check_circle),
      ),
      findsOneWidget,
    );
  });

  testWidgets(
      'post-import guide reads the saved Android VPN scope after each edit',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(820, 1100);
    addTearDown(tester.view.reset);
    final host = _ScopeHost();
    await tester.pumpWidget(
        NetPilotApp(bridge: testNetPilotBridge(controlV1Client: host)));
    await tester.pumpAndSettle();
    expect(host.dailyUse.reads, 0);
    await pickProfileFile(tester);
    expect(find.text('应用分流 · 全部应用走 VPN'), findsOneWidget);

    Future<void> tap(Key key) async {
      final item = find.byKey(key);
      await tester.ensureVisible(item);
      await tester.tap(item);
      await tester.pumpAndSettle();
    }

    for (final mode in ['exclude', 'include']) {
      await tap(const Key('home-import-setup-app-scope'));
      await tap(ValueKey('app-scope-mode-$mode'));
      final app = tester.widget<CheckboxListTile>(
          find.byKey(const ValueKey('app-scope-test.reader')));
      if (app.value != true) await tap(app.key!);
      await tap(const Key('app-scope-save'));
      await tap(const Key('app-scope-confirm'));
      expect(host.dailyUse.scope.mode, mode);
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(
          find.text(
              mode == 'exclude' ? '应用分流 · 1 个应用绕过 VPN' : '应用分流 · 仅 1 个应用走 VPN'),
          findsOneWidget);
    }
  });

  testWidgets(
      'Smart routing uses confirmed scopes and reviews a suggested ranking change',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1070, 760);
    addTearDown(tester.view.reset);
    final host = _HubPolicyClient();
    final bridge = testNetPilotBridge(controlV1Client: host);
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();
    await pickProfileFile(tester);
    final id = (await bridge.listProfiles()).activeProfileId;
    Future<String?> currentPolicy() async =>
        (await bridge.runtimeConfig(id)).routingPolicy?.builtIn?.id;
    final sourceHash =
        (await bridge.listProfiles()).profiles.single.contentSha256;
    Future<void> tap(Finder action) async {
      await tester.ensureVisible(action);
      await tester.pumpAndSettle();
      await tester.tap(action);
      await tester.pumpAndSettle();
    }

    final grantsPage = find.byType(EnhancementGrantsPage);
    await tap(find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier));
    await tap(find.widgetWithText(TextButton, '暂按原配置'));
    for (final key in [
      'live-connections-enable-adaptive',
      'home-ordinary-routing'
    ]) {
      final entry = find.byKey(Key(key));
      await revealHome(tester, entry);
      await tap(entry);
      final page = tester.widget<EnhancementGrantsPage>(grantsPage);
      expect(page.ordinaryTraffic, isTrue);
      expect(page.openAdvanced, isNotNull);
      expect(host.enhancementGrants.sends, 0);
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
    }
    await openAdvancedSection(tester, advancedProfilesSemanticsIdentifier);
    final routingDetails =
        find.byKey(const PageStorageKey('config-routing-details'));
    await revealConfig(tester, routingDetails);
    await tap(routingDetails);
    final zeroHint = find.byKey(const Key('config-policy-zero-grant-cta'));
    await revealConfig(tester, zeroHint);
    await tap(zeroHint);
    expect(tester.widget<EnhancementGrantsPage>(grantsPage).showPresetsFirst,
        isTrue);
    expect(tester.widget<EnhancementGrantsPage>(grantsPage).currentPolicyName,
        '智能均衡');
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    await openAdvancedRules(tester);
    expect(find.text('安全边界'), findsNothing);
    expect(
        find.byKey(const Key('original-rule-enhancement-entry')), findsNothing);
    await tap(find.byKey(const Key('rules-open-smart-routing')));
    expect(find.byKey(const Key('original-rule-enhancement-entry')),
        findsOneWidget);
    expect(find.byKey(const Key('rules-enhancement-learning')), findsOneWidget);
    final authorize = find.byKey(const Key('smart-routing-authorize-cta'));
    expect(authorize, findsOneWidget);
    await tap(
        find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier));
    await tap(find.byKey(const ValueKey('simple-policy-stable-v1')));
    await tap(find.widgetWithText(FilledButton, '使用此策略'));
    expect(await currentPolicy(), 'stable-v1');
    expect(host.enhancementGrants.sends, 0);
    await tap(authorize);
    expect(tester.widget<EnhancementGrantsPage>(grantsPage).showPresetsFirst,
        isTrue);
    // Core independently reports a confirmed scope when the workspace becomes visible again.
    host.enhancementGrants.saved = true;
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(find.text('已保存 1 条授权 · 加载状态待确认'), findsOneWidget);
    expect(find.text('握手竞速'), findsOneWidget);
    expect(find.byKey(const Key('smart-routing-mismatch')), findsOneWidget);
    final switchRanking =
        find.byKey(const Key('smart-routing-mismatch-policy'));
    tester.platformDispatcher.textScaleFactorTestValue = 1.3;
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    for (final size in const [
      Size(360, 640),
      Size(393, 873),
      Size(844, 390),
      Size(1070, 760),
      Size(2248, 2480),
      Size(2364, 1672)
    ]) {
      tester.view.physicalSize = size;
      await tester.pumpAndSettle();
      await tester.ensureVisible(switchRanking);
      expect(switchRanking.hitTestable(), findsOneWidget, reason: '$size');
      expect(tester.takeException(), isNull, reason: '$size');
    }
    expect(await currentPolicy(), 'stable-v1');
    await tap(switchRanking);
    expect(find.byType(AlertDialog), findsOneWidget);
    expect(await currentPolicy(), 'stable-v1');
    await tap(find.widgetWithText(TextButton, '取消'));
    expect(await currentPolicy(), 'stable-v1');
    await tap(switchRanking);
    await tap(find.widgetWithText(FilledButton, '使用此策略'));
    expect(await currentPolicy(), 'low-latency-v1');
    expect(find.byKey(const Key('smart-routing-mismatch')), findsNothing);
    expect(authorize, findsNothing);
    await openHome(tester);
    final routing = find.byKey(const Key('home-ordinary-routing'));
    await revealHome(tester, routing);
    expect(find.text('已授权 1 个策略组'), findsOneWidget);
    await tap(routing);
    final management = tester.widget<EnhancementGrantsPage>(grantsPage);
    expect(management.ordinaryTraffic, isFalse);
    expect(management.showPresetsFirst, isFalse);
    expect(find.text('已保存的授权'), findsOneWidget);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(host.enhancementGrants.sends, 0);
    expect((await bridge.listProfiles()).profiles.single.contentSha256,
        sourceHash);
    expect(tester.takeException(), isNull);
  });

  testWidgets('NetPilot switches between Chinese and English', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    expect(find.text('导入连接配置'), findsOneWidget);

    await switchToEnglish(tester);

    expect(find.text('中文'), findsNothing);
    expect(find.text('Connect'), findsOneWidget);
    expect(find.text('Setup'), findsOneWidget);
    await revealText(tester, 'Import a connection profile');
    expect(find.text('Import a connection profile'), findsOneWidget);
    expect((await bridge.loadUiPreferences()).language, 'en');

    await tester.pumpWidget(const SizedBox());
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await revealText(tester, 'Import a connection profile');
    expect(find.text('Import a connection profile'), findsOneWidget);
  });

  testWidgets('NetPilot restores language from typed preferences only', (
    WidgetTester tester,
  ) async {
    final typed = _EnglishPreferencesControlClient();
    final appBridge = testNetPilotBridge(
      controlV1Client: typed,
    );

    await tester.pumpWidget(NetPilotApp(bridge: appBridge));
    await tester.pumpAndSettle();

    await revealText(tester, 'Import a connection profile');
    expect(find.text('Import a connection profile'), findsOneWidget);
    expect(typed.hostSnapshotLoads, greaterThan(0));
    expect(typed.legacyPreferencesLoads, 0);
    expect(typed.legacyHostCommandLists, 0);
  });

  test('path source labels include fixed overlay diagnostics source', () {
    expect(
      const AppStrings(AppLanguage.zh).pathSourceLabel('rule_overlay_fixed'),
      '固定路径规则',
    );
    expect(
      const AppStrings(AppLanguage.en).pathSourceLabel('rule_overlay_fixed'),
      'Fixed-path rule',
    );
  });

  testWidgets('NetPilot relocalizes active banners after language switch', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(
      NetPilotApp(
        bridge: bridge,
        enableDevelopmentSampleProfile: true,
      ),
    );
    await tester.pumpAndSettle();

    await openAdvancedProfiles(tester);
    await revealConfig(
      tester,
      find.widgetWithText(OutlinedButton, '载入示例'),
    );
    await tester.tap(find.widgetWithText(OutlinedButton, '载入示例'));
    await tester.pumpAndSettle();

    expect(find.textContaining('示例配置已载入'), findsOneWidget);

    await tester.tap(
      find.bySemanticsIdentifier(homeSettingsSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('English'));
    await tester.pump();

    expect(find.textContaining('Sample profile loaded'), findsOneWidget);
    expect(find.textContaining('示例配置已载入'), findsNothing);

    await tester.tap(find.text('中文'));
    await tester.pump();

    expect(find.textContaining('示例配置已载入'), findsOneWidget);
    await tester.tap(
      find.bySemanticsIdentifier(appSettingsCloseSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
  });

  testWidgets('NetPilot rules empty state imports and stays on rules', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await openAdvancedSection(tester, advancedProfilesSemanticsIdentifier);
    expect(find.bySemanticsIdentifier(configSourcesSemanticsIdentifier),
        findsOneWidget);
    expect(find.bySemanticsIdentifier(configRoutingSemanticsIdentifier),
        findsNothing);
    expect(find.bySemanticsIdentifier(configRulesSemanticsIdentifier),
        findsNothing);

    // A restored rules route must still recover if its profile is missing.
    final home = tester.widget<HomeScreen>(find.byType(HomeScreen));
    home.controller!.selectRoute(HomeRoute.advancedRules);
    await tester.pumpAndSettle();

    expect(find.text('先导入一个配置'), findsWidgets);
    expect(find.widgetWithText(FilledButton, '选择 YAML 文件'), findsOneWidget);
    expect(find.widgetWithText(OutlinedButton, '打开配置'), findsOneWidget);

    await pickProfileFile(tester);

    expect(find.text('NetPilot 规则'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '连接'), findsOneWidget);
    expect(find.text('概览'), findsNothing);
  });

  testWidgets(
    'NetPilot diagnostics empty state imports and stays on diagnostics',
    (WidgetTester tester) async {
      await tester.pumpWidget(NetPilotApp(bridge: bridge));
      await tester.pumpAndSettle();

      await openAdvancedDiagnostics(tester);

      expect(find.text('先导入一个配置'), findsWidgets);
      expect(find.widgetWithText(FilledButton, '选择 YAML 文件'), findsOneWidget);
      expect(find.widgetWithText(OutlinedButton, '打开配置'), findsOneWidget);

      await pickProfileFile(tester);

      await revealDiagnostics(tester, find.text('诊断总览'));
      expect(find.text('诊断总览'), findsOneWidget);
      await expandDiagnosticOverviewDetails(tester);
      expect(find.text('运行状态'), findsOneWidget);

      await revealDiagnostics(tester, find.text('路径诊断'));
      expect(find.text('路径诊断'), findsOneWidget);
      expect(find.text('启动 VPN 后可用'), findsOneWidget);
      expect(find.widgetWithText(FilledButton, '连接'), findsOneWidget);
      expect(find.text('概览'), findsNothing);
    },
  );

  testWidgets('NetPilot shows readiness once in diagnostics and never in rules',
      (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);

    await openAdvancedRules(tester);

    expect(find.text('运行准备'), findsNothing);
    expect(
      find.bySemanticsIdentifier(advancedConnectionBarSemanticsIdentifier),
      findsOneWidget,
    );

    await openAdvancedDiagnostics(tester);

    // The diagnostics summary includes readiness even on the short viewport.
    expect(find.text('运行准备'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(advancedConnectionBarSemanticsIdentifier),
      findsOneWidget,
    );
  });

  testWidgets('NetPilot development fixture can opt into the sample action', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(
      NetPilotApp(
        bridge: bridge,
        enableDevelopmentSampleProfile: true,
      ),
    );
    await tester.pumpAndSettle();

    await openAdvancedProfiles(tester);

    expect(
      find.bySemanticsIdentifier(configSaveProfileSemanticsIdentifier),
      findsNothing,
    );
    await revealConfig(tester, find.text('还没有配置'));
    expect(
      find.text('还没有配置'),
      findsOneWidget,
    );

    await revealConfig(tester, find.byType(TextField).first);
    var profileField = tester.widget<TextField>(find.byType(TextField).first);
    expect(profileField.controller?.text, isEmpty);

    await revealConfig(
      tester,
      find.widgetWithText(OutlinedButton, '载入示例'),
    );
    await tester.tap(find.widgetWithText(OutlinedButton, '载入示例'));
    await tester.pumpAndSettle();

    expect(profileField.controller?.text, contains('demo-ss-1'));
    expect(find.textContaining('示例配置已载入'), findsOneWidget);
  });

  testWidgets('NetPilot product app omits the development sample action', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await openAdvancedProfiles(tester);
    await revealConfig(tester, find.text('还没有配置'));
    expect(find.text('还没有配置'), findsOneWidget);
    expect(find.text('载入示例'), findsNothing);
    expect(find.byIcon(Icons.science_outlined), findsNothing);
  });

  testWidgets('NetPilot previews imported YAML before saving', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await tapPickProfileFileButton(tester);
    await tester.pumpAndSettle();

    expect(find.text('导入预览'), findsOneWidget);
    expect(tester.widget<TextField>(find.byType(TextField)).controller?.text,
        'mock-profile');
    expect(find.text('导入来源：mock-profile.yaml'), findsOneWidget);
    expect(find.text('配置内容指纹'), findsNothing);
    expect(find.text('确认后才会保存这份 YAML，并切换为当前配置。'), findsOneWidget);

    final details = find.text('配置详情');
    await tester.ensureVisible(details);
    await tester.tap(details);
    await tester.pumpAndSettle();
    expect(find.text('配置内容指纹'), findsOneWidget);

    await tester.tap(find.widgetWithText(TextButton, '取消'));
    await tester.pumpAndSettle();

    await tester.drag(
      find.byKey(const ValueKey('simple-home-page')),
      const Offset(0, 1000),
    );
    await tester.pumpAndSettle();

    expect(find.text('尚未连接'), findsOneWidget);
    expect(find.text('mock-profile.yaml'), findsNothing);
  });

  testWidgets('YAML preview and save fit a 720dp foldable viewport',
      (tester) async {
    tester.view.physicalSize = const Size(720, 510);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await tapPickProfileFileButton(tester);
    await tester.pumpAndSettle();

    expect(tester.takeException(), isNull);
    expect(find.text('导入预览'), findsOneWidget);
    final save = find.bySemanticsIdentifier(
      importProfilePreviewConfirmSemanticsIdentifier,
    );
    expect(save.hitTestable(), findsOneWidget);
    await tester.tap(save);
    await tester.pumpAndSettle();
    expect((await bridge.listProfiles()).profiles, hasLength(1));
  });

  for (final size in [const Size(400, 880), const Size(1100, 780)]) {
    testWidgets('YAML import shows file read failure at width ${size.width}',
        (tester) async {
      tester.view.physicalSize = size;
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final importBridge =
          testNetPilotBridge(controlV1Client: _ProfileFileReadFailureClient());
      await tester.pumpWidget(NetPilotApp(bridge: importBridge));
      await tester.pumpAndSettle();

      await tapPickProfileFileButton(tester);
      await tester.pumpAndSettle();

      const strings = AppStrings(AppLanguage.zh);
      expect(find.text(strings.profileFileReadFailed), findsOneWidget);
      expect(find.text(strings.operationFailedWithDiagnostics), findsNothing);
      expect(find.textContaining('private-provider'), findsNothing);
      expect(find.text('导入预览'), findsNothing);
      expect((await importBridge.listProfiles()).profiles, isEmpty);
    });
  }

  testWidgets('NetPilot imports bound editor text as an explicit copy', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    final originalProfiles = await bridge.listProfiles();
    expect(originalProfiles.profiles, hasLength(1));

    await openAdvancedProfiles(tester);
    await tapPickProfileFileButton(tester);
    await tester.pumpAndSettle();

    expect(find.text('已存在内容完全相同的配置：'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '使用已有配置'), findsOneWidget);
    expect(find.widgetWithText(OutlinedButton, '另存为副本'), findsOneWidget);
    await tester.tap(find.widgetWithText(OutlinedButton, '另存为副本'));
    await tester.pump();
    expect(find.text('副本名称需要与已有配置不同。'), findsOneWidget);
    await tester.enterText(find.byType(TextField).last, 'mock-profile copy');
    await tester.tap(find.widgetWithText(OutlinedButton, '另存为副本'));
    await tester.pumpAndSettle();

    final copiedProfiles = await bridge.listProfiles();
    expect(copiedProfiles.profiles, hasLength(2));
    expect(
      copiedProfiles.profiles.map((summary) => summary.id).toSet(),
      hasLength(2),
    );
    expect(
      copiedProfiles.profiles.map((summary) => summary.contentSha256).toSet(),
      hasLength(1),
    );
    expect(
      copiedProfiles.profiles.map((summary) => summary.sourceName).toSet(),
      {'mock-profile', 'mock-profile copy'},
    );
  });

  testWidgets('NetPilot reuses an exact existing profile without a copy', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    final before = await bridge.listProfiles();
    expect(before.profiles, hasLength(1));

    await openAdvancedProfiles(tester);
    await tapPickProfileFileButton(tester);
    await tester.pumpAndSettle();

    expect(find.text('已存在内容完全相同的配置：'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, '使用已有配置'));
    await tester.pumpAndSettle();

    final after = await bridge.listProfiles();
    expect(after.profiles, hasLength(1));
    expect(after.profiles.single.id, before.profiles.single.id);
    expect(after.stateVersion, before.stateVersion);
    expect(find.text('已存在内容完全相同的配置：'), findsNothing);
    expect(
      find.bySemanticsIdentifier(configPageScrollSemanticsIdentifier),
      findsOneWidget,
    );
  });

  testWidgets('NetPilot shows import and artifact preview warnings', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await openAdvancedProfiles(tester);
    await tester.enterText(
      find.byType(TextField).first,
      '$sampleConfig\n# unsupported-demo\n',
    );
    await importCurrentText(tester);

    await openAdvancedProfiles(tester);

    expect(find.text('导入提示'), findsOneWidget);
    expect(find.textContaining('不支持的节点类型“tuic”'), findsOneWidget);

    await tester.tap(find.widgetWithText(OutlinedButton, '预览配置'));
    await tester.pumpAndSettle();

    expect(find.text('预览提示'), findsOneWidget);
    expect(find.textContaining('不支持的节点类型“tuic”'), findsWidgets);
    expect(find.text('运行配置中的 NetPilot 规则'), findsNothing);
    await tester.tap(find.text('路径规则（1）'));
    await tester.pumpAndSettle();
    expect(find.text('运行配置中的 NetPilot 规则'), findsOneWidget);
    expect(find.text('域名后缀 fixed.example'), findsOneWidget);
    expect(find.textContaining('固定路径规则'), findsWidgets);
    expect(find.textContaining('决策缓存'), findsNothing);
    await tester.ensureVisible(find.text('运行参数'));
    await tester.tap(find.text('运行参数'));
    await tester.pumpAndSettle();
    expect(find.text('运行方式预览'), findsOneWidget);
    expect(find.text('系统 VPN 接口由谁创建'), findsOneWidget);
    expect(find.text('Android 创建并交给代理内核'), findsOneWidget);
    expect(find.text('DNS 请求接管'), findsOneWidget);
    expect(find.text('Android 严格路由'), findsOneWidget);
    expect(find.text('其余流量出口（MATCH）'), findsOneWidget);
    expect(find.text('AUTO'), findsWidgets);
    final preview = find.byType(CompiledExecutionSummaryPanel);
    for (final label in ['路由规则', '节点', '代理组']) {
      expect(find.descendant(of: preview, matching: find.text(label)),
          findsOneWidget);
    }

    await openHome(tester);

    expect(find.text('最近编译'), findsNothing);
    expect(find.text('编译配置哈希'), findsNothing);

    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('profile_warnings=1'));
    expect(data, isNot(contains('compile_target=')));
    expect(
      data,
      contains(
        'diagnostics_flutter_compiled_preview_binding=exact_bound_draft',
      ),
    );
    expect(
      data,
      contains('diagnostics_flutter_compiled_preview_included=true'),
    );
    expect(data, contains('compile_config_hash='));
    expect(data, isNot(contains('compile_config_hash=mock')));
    expect(data, contains('compile_warning_count=1'));
    expect(data, contains('compile_warnings=1'));
    expect(data, contains('compile_runtime_rules=1'));
    expect(data, contains('compile_runtime_rule_1_source=fixed_overlay'));
    expect(
      data,
      contains('compile_runtime_rule_1_match=DOMAIN-SUFFIX fixed.example'),
    );
    expect(data, matches(RegExp(r'compile_runtime_rule_1_path=route-\d+')));
  });

  testWidgets('NetPilot shows localized bridge errors in Chinese', (
    WidgetTester tester,
  ) async {
    MockBridge.setOperationError(
      common.Operation.OPERATION_PICK_PROFILE_FILE,
      'selected file is empty',
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await tapPickProfileFileButton(tester);
    await tester.pumpAndSettle();

    expect(find.text('选择的文件为空。'), findsOneWidget);
    expect(find.textContaining('Bad state:'), findsNothing);
    expect(find.textContaining('selected file is empty'), findsNothing);
  });

  testWidgets('NetPilot shows localized bridge errors in English', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2200);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    MockBridge.setOperationError(
      common.Operation.OPERATION_PICK_PROFILE_FILE,
      'selected file is empty',
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await switchToEnglish(tester);
    await tapPickProfileFileButton(tester);
    await tester.pumpAndSettle();

    expect(find.text('The selected file is empty.'), findsOneWidget);
    expect(find.textContaining('Bad state:'), findsNothing);
  });

  testWidgets('NetPilot previews edited YAML without saving it', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await openAdvancedProfiles(tester);

    final editedConfig = sampleConfig.replaceAll('demo-ss-1', 'edited-ss-node');
    await tester.enterText(find.byType(TextField).first, editedConfig);
    await tester.tap(find.widgetWithText(OutlinedButton, '预览配置'));
    await tester.pumpAndSettle();

    final fields =
        tester.widgetList<TextField>(find.byType(TextField)).toList();
    expect(fields.last.controller?.text, contains('edited-ss-node'));
    expect(fields.last.controller?.text, isNot(contains('demo-ss-1')));
  });

  testWidgets('NetPilot reviews exact Profile impact before saving', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();
    await pickProfileFile(tester);
    await openAdvancedProfiles(tester);

    final editedConfig =
        sampleConfig.replaceAll('demo-ss-1', 'impact-reviewed-node');
    await revealConfig(tester, find.byType(TextField).first);
    await tester.enterText(find.byType(TextField).first, editedConfig);
    final save =
        find.bySemanticsIdentifier(configSaveProfileSemanticsIdentifier);
    await revealConfig(tester, save);
    await tester.tap(save);
    final impactDialog =
        find.bySemanticsIdentifier(profileSaveImpactSemanticsIdentifier);
    for (var attempt = 0;
        attempt < 30 && impactDialog.evaluate().isEmpty;
        attempt += 1) {
      await tester.pump(const Duration(milliseconds: 100));
    }

    expect(
      impactDialog,
      findsOneWidget,
    );
    expect(find.text('保存前影响确认'), findsOneWidget);
    expect(find.textContaining('当前草稿的实际配置检查'), findsOneWidget);
    expect(find.textContaining('不会回写你最初选择的 YAML'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(profileSaveImpactConfirmSemanticsIdentifier),
      findsOneWidget,
    );

    await tester.tap(
      find.bySemanticsIdentifier(profileSaveImpactConfirmSemanticsIdentifier),
    );
    await tester.pumpAndSettle();

    expect(
      find.bySemanticsIdentifier(profileSaveImpactSemanticsIdentifier),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(configSaveProfileSemanticsIdentifier),
      findsNothing,
    );
  });

  for (final language in AppLanguage.values) {
    for (final scale in [1.0, 2.0]) {
      testWidgets(
          'routing overview separates custom editing and system Back in ${language.name} at $scale',
          (tester) async {
        tester.view.physicalSize = const Size(393, 873);
        tester.view.devicePixelRatio = 1;
        tester.platformDispatcher.textScaleFactorTestValue = scale;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
        await tester.pumpWidget(NetPilotApp(bridge: bridge));
        await tester.pumpAndSettle();
        await pickProfileFile(tester);
        if (language == AppLanguage.en) await switchToEnglish(tester);
        final t = AppStrings(language);
        await openAdvancedSection(tester, advancedPolicySemanticsIdentifier);
        expect(find.text(language == AppLanguage.zh ? '智能选路' : 'Smart routing'),
            findsOneWidget);
        expect(find.byType(SwitchListTile), findsNothing);
        final open = find.byKey(const Key('routing-custom-open'));
        await tester.scrollUntilVisible(open, 200,
            scrollable: find
                .descendant(
                    of: find.byKey(const Key('routing-overview')),
                    matching: find.byType(Scrollable))
                .first);
        await tester.pumpAndSettle();
        await tester.tap(open);
        await tester.pumpAndSettle();
        expect(find.byKey(const Key('routing-custom-page')), findsOneWidget);
        final routingSwitch =
            find.widgetWithText(SwitchListTile, t.smartRouting);
        await tester.scrollUntilVisible(routingSwitch, 160,
            scrollable: find
                .descendant(
                    of: find.byKey(const Key('routing-custom-page')),
                    matching: find.byType(Scrollable))
                .first,
            maxScrolls: 20);
        await Scrollable.ensureVisible(tester.element(routingSwitch),
            alignment: 0.5);
        await tester.pumpAndSettle();
        expect(find.widgetWithText(SwitchListTile, t.smartRouting),
            findsOneWidget);
        expect(routingSwitch.hitTestable(), findsOneWidget);
        expect(
            find
                .bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier)
                .hitTestable(),
            findsOneWidget);
        await tester.binding.handlePopRoute();
        await tester.pumpAndSettle();
        expect(find.byKey(const Key('routing-custom-page')), findsNothing);
        expect(find.byKey(const Key('routing-overview')), findsOneWidget);
        expect(find.byType(SwitchListTile), findsNothing);
        expect(tester.takeException(), isNull);
      });
    }
  }

  testWidgets('NetPilot mock bridge imports sample profile', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);

    expect(find.text('mock-profile'), findsOneWidget);
    expect(find.text('mock-profile.yaml'), findsNothing);
    expect(find.byKey(const ValueKey('simple-home-page')), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '连接'), findsOneWidget);
    expect(find.text('打开高级工作区'), findsNothing);

    await openAdvancedPolicy(tester);
    expect(find.text('生效层级'), findsOneWidget);
    expect(find.text('1. 固定路径规则 · 未生成'), findsNothing);
    await tester.tap(find.text('生效层级'));
    await tester.pumpAndSettle();
    expect(find.text('1. 固定路径规则 · 未生成'), findsOneWidget);
    expect(find.text('2. 候选路径规则 · 未生成'), findsOneWidget);
    expect(find.text('3. 静态规则 · 启用'), findsOneWidget);
    expect(find.text('4. 规则匹配后的选路方案 · 启用'), findsOneWidget);
    expect(find.text('5. 执行层默认 · 启用'), findsOneWidget);
    expect(find.textContaining('2. 路径学习记录 ·'), findsNothing);
    final importedRulesSwitch = find.widgetWithText(
      SwitchListTile,
      '允许 NetPilot 参与选路',
    );
    expect(importedRulesSwitch, findsOneWidget);
    expect(tester.widget<SwitchListTile>(importedRulesSwitch).value, isTrue);
    expect(find.text('NetPilot 规则'), findsNothing);

    await openAdvancedProfiles(tester);

    final inventory = find.byKey(const Key('config-open-nodes'));
    await revealConfig(tester, inventory);
    await tester.tap(inventory);
    await tester.pumpAndSettle();
    expect(find.text('demo-ss-1'), findsWidgets);
    expect(find.text('demo-vmess-1'), findsWidgets);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();

    await openAdvancedRules(tester);

    expect(find.text('NetPilot 规则'), findsOneWidget);

    await tester.pumpWidget(const SizedBox());
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    expect(find.text('mock-profile'), findsOneWidget);
    expect(find.text('mock-profile.yaml'), findsNothing);
    expect(find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier),
        findsOneWidget);
  });

  testWidgets(
      'disconnected Chinese Home distinguishes navigation from starting the VPN',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(814, 898);
    addTearDown(tester.view.reset);
    await bridge.saveProfile(sampleConfig, sourceName: 'fold.yaml');
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();
    final home = find.bySemanticsIdentifier(connectionDestinationIdentifier);
    final start =
        find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier);
    expect(tester.getSemantics(home).label, '连接主页');
    expect(tester.getSemantics(start).label, '连接');
    expect(
        find.descendant(of: home, matching: find.text('连接')), findsOneWidget);
    expect(
        find.descendant(of: start, matching: find.text('连接')), findsOneWidget);
  });

  testWidgets('NetPilot switches and deletes saved profiles', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 3200);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      NetPilotApp(
        bridge: bridge,
        enableDevelopmentSampleProfile: true,
      ),
    );
    await tester.pumpAndSettle();

    await pickProfileFile(tester);

    await openAdvancedProfiles(tester);
    await revealConfig(tester, find.text('已保存配置'));
    expect(find.text('已保存配置'), findsOneWidget);
    expect(find.text('mock-profile'), findsWidgets);
    expect(find.text('mock-profile.yaml'), findsNothing);

    final secondProfile = sampleConfig.replaceAll(
      'demo-vmess-1',
      'second-vmess-node',
    );
    await revealConfig(
      tester,
      find.widgetWithText(OutlinedButton, '载入示例'),
    );
    await tester.tap(find.widgetWithText(OutlinedButton, '载入示例'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).first, secondProfile);
    await importCurrentText(tester);

    expect(find.byKey(const Key('home-import-connect-step')), findsOneWidget);
    await openAdvancedProfiles(tester);
    await revealConfig(tester, find.text('已保存配置'));
    expect(find.text('已保存配置'), findsOneWidget);
    expect(find.text('test-inline'), findsWidgets);
    expect(find.text('mock-profile'), findsWidgets);
    expect(find.text('mock-profile.yaml'), findsNothing);

    await tester.tap(find.byTooltip('配置操作：test-inline'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('重命名配置'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).last, 'Work profile');
    await tester.tap(find.widgetWithText(FilledButton, '重命名配置'));
    await tester.pumpAndSettle();

    expect(find.text('Work profile'), findsWidgets);
    expect(find.text('test-inline'), findsNothing);

    await tester.tap(find.byTooltip('切换配置'));
    await tester.pumpAndSettle();
    await openAdvancedProfiles(tester);

    final restored =
        tester.widget<TextField>(find.byType(TextField).first).controller?.text;
    expect(restored, contains('demo-vmess-1'));
    expect(restored, isNot(contains('second-vmess-node')));

    await openAdvancedProfiles(tester);
    await revealConfig(tester, find.byTooltip('配置操作：Work profile'));
    await tester.tap(find.byTooltip('配置操作：Work profile'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('删除配置'));
    await tester.pumpAndSettle();

    expect(find.text('删除配置'), findsWidgets);
    expect(
      find.text(
          '删除 Work profile 后，这份 YAML、NetPilot 规则和路径学习记录都会被移除。本机草稿会保留，可在“本机草稿”中查看或丢弃。'),
      findsOneWidget,
    );

    await tester.tap(find.widgetWithText(FilledButton, '删除配置'));
    await tester.pumpAndSettle();

    expect(find.text('Work profile'), findsNothing);
    expect(find.text('mock-profile'), findsWidgets);
    expect(find.text('mock-profile.yaml'), findsNothing);
  });

  testWidgets('NetPilot previews the active profile while VPN stays connected',
      (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 3200);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      NetPilotApp(
        bridge: bridge,
        enableDevelopmentSampleProfile: true,
      ),
    );
    await tester.pumpAndSettle();

    await pickProfileFile(tester);

    await openAdvancedProfiles(tester);
    final secondProfile = sampleConfig.replaceAll(
      'demo-vmess-1',
      'second-vmess-node',
    );
    await revealConfig(
      tester,
      find.widgetWithText(OutlinedButton, '载入示例'),
    );
    await tester.tap(find.widgetWithText(OutlinedButton, '载入示例'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField).first, secondProfile);
    await importCurrentText(tester);

    expect(find.byKey(const Key('home-import-connect-step')), findsOneWidget);
    await openAdvancedProfiles(tester);
    expect(find.byTooltip('切换配置'), findsOneWidget);

    await openHome(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();
    final running = (await bridge.tunnelStatus()).lifecycle;
    final catalog = await bridge.listProfiles();
    expect(running.state, TunnelLifecycleStateView.running);

    await openAdvancedProfiles(tester);
    await revealConfig(tester, find.byType(TextField).first);
    final rawYaml = tester.widget<TextField>(
        find.byKey(const PageStorageKey('netpilot.config.raw_yaml.editor')));
    expect(rawYaml.enabled, isTrue);
    expect(rawYaml.readOnly, isTrue);
    await revealConfig(
      tester,
      find.widgetWithText(FilledButton, '添加配置'),
    );
    final sourceButton = find.widgetWithText(FilledButton, '添加配置');
    expect(find.text('断开 VPN 后可添加或编辑，预览不受影响。'), findsOneWidget);
    expect(tester.widget<FilledButton>(sourceButton).onPressed, isNull);

    expect(find.text('已保存'), findsNothing);
    expect(
        tester
            .widget<OutlinedButton>(find.widgetWithText(OutlinedButton, '载入示例'))
            .onPressed,
        isNull);

    final preview = find
        .bySemanticsIdentifier(configPreviewProfileArtifactSemanticsIdentifier);
    await revealConfig(tester, preview);
    expect(
        tester
            .widget<OutlinedButton>(find.widgetWithText(OutlinedButton, '预览配置'))
            .onPressed,
        isNotNull);
    await tester.tap(preview);
    await tester.pumpAndSettle();
    final artifact = find
        .bySemanticsIdentifier(configProfileArtifactPreviewSemanticsIdentifier);
    await revealConfig(tester, artifact);
    expect(find.bySemanticsIdentifier(configPreviewResultSemanticsIdentifier),
        findsOneWidget);
    final compiled = find.text('查看运行配置');
    await tester.tap(compiled);
    await tester.pumpAndSettle();
    final yaml =
        find.descendant(of: artifact, matching: find.byType(SelectableText));
    expect(tester.widget<SelectableText>(yaml).data,
        contains('second-vmess-node'));

    final after = (await bridge.tunnelStatus()).lifecycle;
    expect(after.state, TunnelLifecycleStateView.running);
    expect(after.sessionCursor, running.sessionCursor);
    expect(MockBridge.lastStopReason, isNull);
    final saved = await bridge.listProfiles();
    expect(saved.activeProfileId, catalog.activeProfileId);
    expect(saved.profiles, catalog.profiles);
    expect(saved.stateVersion, catalog.stateVersion);

    await revealConfig(tester, find.byTooltip('切换配置'));
    expect(find.text('选择其他配置可切换并重新连接 VPN。'), findsOneWidget);
    expect(find.text('切换并连接'), findsOneWidget);
  });

  testWidgets(
    'NetPilot mock bridge starts tunnel with imported rules enabled',
    (WidgetTester tester) async {
      tester.view.physicalSize = const Size(1080, 3200);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);

      await tester.pumpWidget(NetPilotApp(bridge: bridge));
      await tester.pumpAndSettle();

      expect(find.text('尚未连接'), findsOneWidget);
      await pickProfileFile(tester);
      await tester.tap(find.widgetWithText(FilledButton, '连接'));
      await tester.pumpAndSettle();

      await openAdvancedDiagnostics(tester);
      expect(find.textContaining('运行中'), findsWidgets);
      expect(find.text('实时连接'), findsWidgets);
      await revealDiagnostics(tester, find.text('诊断总览'));
      expect(find.text('诊断总览'), findsOneWidget);
      final runtimeDetails = find.widgetWithText(ExpansionTile, '运行与系统明细');
      await revealDiagnostics(tester, runtimeDetails);
      await tester.tap(runtimeDetails);
      await tester.pumpAndSettle();
      expect(find.text('本机代理控制接口'), findsOneWidget);
      expect(find.text('39100'), findsOneWidget);
      expect(find.text('Android VPN 服务'), findsOneWidget);
      expect(find.text('活跃'), findsWidgets);
      expect(find.text('系统 VPN 接口'), findsOneWidget);
      expect(find.text('本机代理内核'), findsOneWidget);
      expect(MockBridge.lastProbeMaxPaths, 4);
      await revealDiagnostics(tester, find.text('路径诊断'));
      expect(
        find.textContaining('https://cp.cloudflare.com/generate_204'),
        findsWidgets,
      );
      expect(find.textContaining('路径学习没有产生新的排序'), findsOneWidget);

      await revealDiagnostics(
        tester,
        find.widgetWithText(FilledButton, '探测路径'),
      );
      await tester.tap(find.widgetWithText(FilledButton, '探测路径'));
      await tester.pumpAndSettle();

      expect(MockBridge.lastProbeMaxPaths, 16);
      expect(find.text('路径学习已更新，将用于后续新连接'), findsOneWidget);
      expect(find.text('DIRECT'), findsWidgets);
      expect(find.text('最近编译'), findsNothing);

      await openAdvancedProfiles(tester);
      await revealConfig(tester, find.text('Clash/mihomo YAML'));
      expect(find.text('Clash/mihomo YAML'), findsOneWidget);
      expect(find.text('运行方式预览'), findsNothing);
    },
  );

  testWidgets(
    'successful connection offers one durable Quick Settings guide',
    (WidgetTester tester) async {
      tester.view.physicalSize = const Size(1080, 3200);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);

      await tester.pumpWidget(NetPilotApp(bridge: bridge));
      await tester.pumpAndSettle();
      await pickProfileFile(tester);

      expect(find.byKey(const Key('home-import-connect-step')), findsOneWidget);
      expect(
        find.bySemanticsIdentifier(
          simpleHomeQuickSettingsHintSemanticsIdentifier,
        ),
        findsNothing,
      );
      await tester.tap(find.widgetWithText(FilledButton, '连接'));
      await tester.pumpAndSettle();

      final introduction =
          find.byKey(const Key('home-first-connection-next-step'));
      expect(introduction, findsOneWidget);
      expect(find.byKey(const Key('ordinary-routing-refresh')), findsNothing);
      await tester
          .tap(find.descendant(of: introduction, matching: find.text('暂按原配置')));
      await tester.pumpAndSettle();
      expect(
        find.bySemanticsIdentifier(
          simpleHomeQuickSettingsHintSemanticsIdentifier,
        ),
        findsOneWidget,
      );
      expect(find.text('从控制中心开关 VPN'), findsOneWidget);
      expect(
        find.bySemanticsIdentifier(
          simpleHomeQuickSettingsGuideSemanticsIdentifier,
        ),
        findsOneWidget,
      );
      expect(
        find.bySemanticsIdentifier(
          simpleHomeQuickSettingsAcknowledgeSemanticsIdentifier,
        ),
        findsOneWidget,
      );
      await tester.tap(
        find.bySemanticsIdentifier(homeSettingsSemanticsIdentifier),
      );
      await tester.pumpAndSettle();
      expect(find.textContaining('点“编辑”或铅笔图标'), findsNothing);
      await tester.tap(find.byTooltip('关闭设置'));
      await tester.pumpAndSettle();
      expect(
        (await bridge.loadUiPreferences()).quickSettingsHintAcknowledged,
        isFalse,
      );
      await tester.tap(find.text('查看添加方法'));
      await tester.pumpAndSettle();

      expect(
        find.bySemanticsIdentifier(
          appSettingsQuickSettingsSemanticsIdentifier,
        ),
        findsOneWidget,
      );
      expect(find.textContaining('点“编辑”或铅笔图标'), findsOneWidget);
      expect(
        find.bySemanticsIdentifier(appSettingsCloseSemanticsIdentifier),
        findsOneWidget,
      );
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(
        (await bridge.loadUiPreferences()).quickSettingsHintAcknowledged,
        isFalse,
      );
      expect(
          find.bySemanticsIdentifier(
              simpleHomeQuickSettingsHintSemanticsIdentifier),
          findsOneWidget);
      await tester.tap(find.text('查看添加方法'));
      await tester.pumpAndSettle();
      expect(find.textContaining('点“编辑”或铅笔图标'), findsOneWidget);
      await tester
          .tap(find.byKey(const Key('quick-settings-guide-acknowledge')));
      await tester.pumpAndSettle();

      expect(
        (await bridge.loadUiPreferences()).quickSettingsHintAcknowledged,
        isTrue,
      );
      expect(
        find.bySemanticsIdentifier(
          simpleHomeQuickSettingsHintSemanticsIdentifier,
        ),
        findsNothing,
      );

      await tester.pumpWidget(const SizedBox());
      await tester.pumpWidget(NetPilotApp(bridge: bridge));
      await tester.pumpAndSettle();
      expect(
        find.bySemanticsIdentifier(
          simpleHomeQuickSettingsHintSemanticsIdentifier,
        ),
        findsNothing,
      );

      await tester.tap(
        find.bySemanticsIdentifier(homeSettingsSemanticsIdentifier),
      );
      await tester.pumpAndSettle();
      expect(
        find.bySemanticsIdentifier(
          appSettingsQuickSettingsSemanticsIdentifier,
        ),
        findsOneWidget,
      );
    },
  );

  testWidgets('Quick Settings hint can be acknowledged without opening guide',
      (WidgetTester tester) async {
    tester.view.physicalSize = const Size(1080, 3200);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();
    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();

    final introduction =
        find.byKey(const Key('home-first-connection-next-step'));
    await tester
        .tap(find.descendant(of: introduction, matching: find.text('暂按原配置')));
    await tester.pumpAndSettle();
    await tester.tap(
      find.bySemanticsIdentifier(
        simpleHomeQuickSettingsAcknowledgeSemanticsIdentifier,
      ),
    );
    await tester.pumpAndSettle();

    expect(
      find.bySemanticsIdentifier(appSettingsSemanticsIdentifier),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(
        simpleHomeQuickSettingsHintSemanticsIdentifier,
      ),
      findsNothing,
    );
    expect(
      (await bridge.loadUiPreferences()).quickSettingsHintAcknowledged,
      isTrue,
    );
  });

  testWidgets(
    'NetPilot confirms corrupt tunnel session recovery before retry',
    (WidgetTester tester) async {
      tester.view.physicalSize = const Size(1080, 3200);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      await bridge.saveProfile(
        sampleConfig,
        sourceName: 'corrupt-session-recovery.yaml',
      );
      MockBridge.setTunnelSessionCorrupt();

      await tester.pumpWidget(NetPilotApp(bridge: bridge));
      await tester.pumpAndSettle();

      expect(
        find.widgetWithText(OutlinedButton, '恢复 VPN 会话'),
        findsOneWidget,
      );
      await tester.tap(find.widgetWithText(OutlinedButton, '恢复 VPN 会话'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.text('恢复 VPN 会话'), findsWidgets);
      expect(find.textContaining('先保留损坏记录用于诊断'), findsOneWidget);
      await tester.tap(find.widgetWithText(FilledButton, '恢复 VPN 会话'));
      await tester.pumpAndSettle();

      expect(find.text('恢复 VPN 会话'), findsNothing);
      expect(find.text('尚未连接'), findsOneWidget);
      await revealHome(
        tester,
        find.widgetWithText(FilledButton, '连接'),
      );
      expect(find.widgetWithText(FilledButton, '连接'), findsOneWidget);
    },
  );

  testWidgets('NetPilot highlights failed startup self-test', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    MockBridge.setProbeResult(
      cacheUpdated: false,
      allFailed: true,
      secondError: '{"message":"An error occurred in the delay test"}',
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();

    await openAdvancedDiagnostics(tester);
    await revealDiagnostics(tester, find.text('路径诊断'));
    expect(
      find.text('路径探测未完成。导出诊断可查看原始原因。'),
      findsOneWidget,
    );
    expect(find.text('路径无法访问当前探测 URL'), findsOneWidget);
    expect(find.textContaining('{"message"'), findsNothing);
    expect(find.textContaining('路径学习没有产生新的排序'), findsOneWidget);

    await openAdvancedDiagnostics(tester);
    expect(find.textContaining('启动时的候选出口探测未写入样本'), findsOneWidget);
    expect(find.widgetWithText(OutlinedButton, '导出诊断'), findsWidgets);
  });

  testWidgets('NetPilot publishes stopped state after Host stop settles', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pump();

    await tester.tap(find.widgetWithText(OutlinedButton, '断开'));
    await tester.pumpAndSettle();

    // OP219 captures the durable `stopping` lifecycle before its subsequent
    // volatile runtime read advances the mock Host to `stopped`. The next
    // lifecycle poll must publish that newer durable authority.
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    await tester.pump();
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pump();
    await tester.pumpAndSettle();

    expect(find.text('正在断开'), findsNothing);
    expect(find.text('尚未连接'), findsOneWidget);
    await revealHome(
      tester,
      find.widgetWithText(FilledButton, '连接'),
    );
    expect(
      tester
          .widget<FilledButton>(
            find.widgetWithText(FilledButton, '连接'),
          )
          .onPressed,
      isNotNull,
    );
  });

  testWidgets('Settings opens diagnostics and Back keeps its origin and Stop', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(960, 1080);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final profile = await bridge.saveProfile(
      sampleConfig,
      sourceName: 'settings-diagnostics.yaml',
    );
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();
    await tester
        .tap(find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier));
    await tester.pumpAndSettle();

    final stop = find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier);
    final diagnosticPage = find.byType(DiagnosticsPage);
    Future<void> openSettingsDiagnostics() async {
      await tester
          .tap(find.bySemanticsIdentifier(homeSettingsSemanticsIdentifier));
      await tester.pumpAndSettle();
      expect(stop.hitTestable(), findsOneWidget);
      final shortcut = find.bySemanticsIdentifier(
        appSettingsOpenDiagnosticsSemanticsIdentifier,
      );
      await tester.ensureVisible(shortcut);
      await tester.tap(shortcut);
      await tester.pumpAndSettle();
      expect(find.byType(AppSettingsSheet), findsNothing);
      expect(diagnosticPage, findsOneWidget);
      expect(stop.hitTestable(), findsOneWidget);
    }

    await openSettingsDiagnostics();
    await tester.tap(find.bySemanticsIdentifier(homeBackSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(diagnosticPage, findsNothing);
    expect(find.byType(AppSettingsSheet), findsOneWidget);
    await tester
        .tap(find.bySemanticsIdentifier(appSettingsCloseSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(find.byType(SimpleHomePage), findsOneWidget);
    expect(stop.hitTestable(), findsOneWidget);

    await tester.tap(find.bySemanticsIdentifier(activityDestinationIdentifier));
    await tester.pumpAndSettle();
    final search = find.byKey(ValueKey('target-search-${profile.profileId}'));
    const query = 'settings-diagnostics.example';
    await tester.enterText(search, query);
    FocusManager.instance.primaryFocus?.unfocus();
    await tester.pumpAndSettle();

    await openSettingsDiagnostics();
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(diagnosticPage, findsNothing);
    expect(find.byType(AppSettingsSheet), findsOneWidget);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller!.text, query);
    expect(stop.hitTestable(), findsOneWidget);

    await openSettingsDiagnostics();
    await tester.tap(stop.hitTestable());
    await tester.pumpAndSettle();
    expect(diagnosticPage, findsOneWidget);
    expect((await bridge.tunnelStatus()).lifecycle.state,
        TunnelLifecycleStateView.stopped);
    expect(tester.takeException(), isNull);
  });

  testWidgets('NetPilot cancels diagnostics export before OP210', (
    WidgetTester tester,
  ) async {
    var exportCalled = false;
    bridge = testNetPilotBridge(
      controlV1Client: _HangingDiagnosticsExportControlClient(
        onExport: () => exportCalled = true,
      ),
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();
    await pickProfileFile(tester);
    await openAdvancedDiagnostics(tester);

    final exportButtons = find.widgetWithText(OutlinedButton, '导出诊断');
    await revealDiagnostics(tester, exportButtons);
    final exportButton = exportButtons.first;
    await tester.tap(exportButton);
    await tester.pumpAndSettle();
    expect(
      find.bySemanticsIdentifier(
        diagnosticExportFullEvidenceSemanticsIdentifier,
      ),
      findsOneWidget,
    );

    await tester.tap(
      find.bySemanticsIdentifier(
        diagnosticExportPrivacyCancelSemanticsIdentifier,
      ),
    );
    await tester.pumpAndSettle();

    expect(exportCalled, isFalse);
    expect(MockBridge.lastExportedDiagnosticsText, isEmpty);
    expect(
      find.descendant(
        of: exportButton,
        matching: find.byType(CircularProgressIndicator),
      ),
      findsNothing,
    );
    expect(tester.widget<OutlinedButton>(exportButton).onPressed, isNotNull);
  });

  testWidgets('NetPilot exports privacy-safe diagnostics summary', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();
    await openAdvancedDiagnostics(tester);
    await revealDiagnostics(
      tester,
      find.widgetWithText(FilledButton, '探测路径'),
    );
    await tester.tap(find.widgetWithText(FilledButton, '探测路径'));
    await tester.pumpAndSettle();
    await exportSummaryDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('diagnostics_export_evidence_level=summary'));
    expect(data, contains('diagnostics_export_domains_included=false'));
    expect(data, contains('path_probe_results_total=2'));
    expect(data, contains('path_probe_detail_export_count=0'));
    expect(data, contains('runtime_host_summary_count=1'));
    expect(data, contains('runtime_host_summary_export_count=0'));
    expect(data, contains('runtime_connection_export_count=0'));
    expect(data, contains('runtime_metric_sample_export_count=0'));
    expect(data, isNot(contains('path_probe_url=')));
    expect(data, isNot(contains('path_probe_1_path=')));
    expect(data, isNot(contains('profile_source=')));
    expect(
      data,
      isNot(contains('runtime_host_summary_1_host=blocked.example.invalid')),
    );
    expect(
      data,
      isNot(contains('runtime_connection_1_host=blocked.example.invalid')),
    );
    expect(
      data,
      isNot(contains('runtime_suspect_1_host=blocked.example.invalid')),
    );
    expect(data, isNot(contains('runtime_metric_sample_1_match=')));
  });

  testWidgets('NetPilot exports fresh preferences and notification permission',
      (WidgetTester tester) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await bridge.applyImportedRules(false);
    MockBridge.setNotificationPermissionGranted(false);
    await exportSummaryDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(
      data,
      contains(
        'diagnostics_host_preferences_binding=stable_within_host_bracket',
      ),
    );
    expect(data, contains('diagnostics_host_preferences_included=true'));
    expect(
      data,
      contains(
        'diagnostics_report_language_binding=stable_host_preferences',
      ),
    );
    expect(data, contains('diagnostics_report_language_tag=zh'));
    expect(
      data,
      contains(
        'diagnostics_report_clock_source=capture_completed_unix_ms',
      ),
    );
    final fields = <String, String>{
      for (final line in data.split('\n'))
        if (line.contains('='))
          line.substring(0, line.indexOf('=')):
              line.substring(line.indexOf('=') + 1),
    };
    expect(
      DateTime.parse(fields['generated_at']!).millisecondsSinceEpoch,
      int.parse(fields['diagnostics_capture_completed_unix_ms']!),
    );
    expect(
      fields['diagnostics_report_generated_at_unix_ms'],
      fields['diagnostics_capture_completed_unix_ms'],
    );
    expect(data, contains('smart_routing=false'));
    expect(data, contains('smart_routing_authority=host_preferences'));
    expect(
      data,
      contains(
        'diagnostics_notification_permission_binding=fresh_point_read',
      ),
    );
    expect(
      data,
      contains('diagnostics_notification_permission_included=true'),
    );
    expect(data, contains('notification_granted=false'));
  });

  testWidgets('NetPilot exports startup self-test only with its exact owner', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();
    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();
    await exportSummaryDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(
      data,
      contains(
        'diagnostics_flutter_startup_self_test_binding=exact_runtime_owner',
      ),
    );
    expect(
      data,
      contains('diagnostics_flutter_startup_self_test_included=true'),
    );
    expect(data, contains('startup_self_test_available=true'));
    expect(data, contains('startup_self_test_outcome=succeeded'));
    expect(data, contains('startup_self_test_attempt_count=1'));
  });

  testWidgets('NetPilot exports tunnel diagnostics', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();
    expect(MockBridge.lastRuntimeConfigMaxObservations, 40);
    expect(MockBridge.lastRuntimeConfigMaxMetricSamples, 1);
    await openAdvancedDiagnostics(tester);
    await revealDiagnostics(
      tester,
      find.widgetWithText(FilledButton, '探测路径'),
    );
    await tester.tap(find.widgetWithText(FilledButton, '探测路径'));
    await tester.pumpAndSettle();
    await exportFullDiagnostics(tester);
    expect(MockBridge.maxRuntimeConfigMaxObservationsSeen, 200);
    expect(MockBridge.maxRuntimeConfigMaxMetricSamplesSeen, 200);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(
      data,
      contains(
        'diagnostics_export_evidence_level=full_connection_evidence',
      ),
    );
    expect(data, contains('NetPilot diagnostics'));
    expect(data, contains('diagnostic_state=path_probe_partial_failure'));
    expect(data, isNot(contains('部分路径探测失败')));
    expectRedactedDiagnosticFinding(
      data,
      'path_probe_partial_failure',
      severity: 'warning',
    );
    expect(data, contains('application_id=app.netpilot.android'));
    expect(data, contains('application_version_name=0.1.0'));
    expect(data, contains('application_version_code=1'));
    expect(data, contains('diagnostic_findings='));
    expect(data, contains('diagnostic_finding_1_key=config_ok'));
    expect(data, contains('diagnostic_finding_2_key=runtime_running'));
    expect(data,
        contains('diagnostic_finding_3_key=flutter_ui_heartbeat_unavailable'));
    expect(
      data,
      contains('diagnostic_finding_4_key=path_probe_partial_failure'),
    );
    expect(data, contains('diagnostic_finding_5_key=runtime_inconclusive'));
    expectRedactedDiagnosticFinding(data, 'runtime_inconclusive',
        severity: 'info');
    expect(data, contains('status=running'));
    expect(data, contains('clash_port=39100'));
    expect(
      data,
      contains('diagnostics_flutter_startup_self_test_binding=not_run'),
    );
    expect(
      data,
      contains('diagnostics_flutter_startup_self_test_included=false'),
    );
    expect(data, contains('startup_self_test_available=false'));
    expect(data, isNot(contains('startup_self_test_outcome=')));
    expect(data, contains('flutter_heartbeat_count='));
    expect(data, contains('flutter_heartbeat_last_at='));
    expect(data, contains('flutter_heartbeat_max_foreground_gap_ms='));
    expect(data, contains('flutter_frame_count='));
    expect(data, contains('flutter_frame_slow_count='));
    expect(data, contains('flutter_frame_frozen_count='));
    expect(data, contains('flutter_frame_max_total_ms='));
    expect(data, contains('flutter_input_pointer_down_count='));
    expect(data, contains('flutter_input_pointer_up_count='));
    expect(data, contains('flutter_input_pointer_cancel_count='));
    expect(data, contains('flutter_heartbeat_count=0'));
    expect(data, isNot(contains('flutter_heartbeat_lifecycle=resumed')));
    expect(data, isNot(contains('flutter_heartbeat_tunnel_status=running')));
    expect(
      data,
      contains('flutter_heartbeat_export_diagnostics_in_progress=false'),
    );
    expect(data, contains('flutter_heartbeat_watchdog_stall_count=0'));
    expect(data, contains('service_active=true'));
    expect(data, contains('tun_active=true'));
    expect(data, contains('command_server_active=true'));
    expect(data, contains('runtime_monitor_state=connected'));
    expect(data, contains('runtime_monitor_skipped_event_count=0'));
    expect(data, contains('runtime_monitor_pending_event_batches=0'));
    expect(data, contains('runtime_monitor_dropped_event_batches=0'));
    expect(data, contains('tunnel_session_identity_state=cursor_present'));
    expect(data, contains('tunnel_session_phase=cursor_present'));
    expect(data, contains('android_sdk=35'));
    expect(data, contains('android_release=15'));
    expect(data, contains('device_manufacturer=Mock'));
    expect(data, contains('device_model=Pixel'));
    expect(data, contains('device_abis=arm64-v8a'));
    expect(data, contains('battery_optimization_ignored=false'));
    expect(data, contains('ui_telemetry_owner_state=open'));
    expect(data, contains('android_main_watchdog_session_started_at=1000'));
    expect(data, contains('android_main_watchdog_pending=false'));
    expect(data, contains('android_main_watchdog_max_lag_ms=3'));
    expect(data, contains('android_main_watchdog_stall_count=0'));
    expect(
      data,
      isNot(contains('android_pending_notification_permission_request=')),
    );
    expect(data, contains('runtime_event_1_lifecycle_state=starting'));
    expect(data, contains('runtime_event_1_detail=<redacted-free-text>'));
    expect(data, contains('runtime_event_2_lifecycle_state=running'));
    expect(data, contains('runtime_event_2_detail=<redacted-free-text>'));
    expect(
      data,
      contains(
        'diagnostics_flutter_profile_detail_binding=exact_core_state',
      ),
    );
    expect(
      data,
      contains('diagnostics_flutter_profile_detail_included=true'),
    );
    expect(data, contains('profile_engine=mihomo'));
    expect(data, contains('profile_config_hash='));
    expect(data, isNot(contains('compile_target=')));
    expect(
      data,
      contains('path_probe_url=https://cp.cloudflare.com'),
    );
    expect(data, contains('path_probe_source=runtime_policy'));
    expect(data, contains('path_probe_expected=204'));
    expect(data, contains('path_probe_results=2'));
    expect(data, contains('path_probe_results_total=2'));
    expect(data, contains('path_probe_truncated=false'));
    expect(data, contains('path_probe_ok=1'));
    expect(data, contains('path_probe_record_samples=true'));
    expect(data, contains('path_probe_samples_recorded=true'));
    expect(data, contains('path_probe_cache_updated=true'));
    expect(data, contains('path_probe_reload_requested=false'));
    expect(data, contains('path_probe_1_path=DIRECT'));
    expect(data, contains('path_probe_1_delay_ms=12'));
    expect(data, contains('path_probe_1_status_code=200'));
    expect(data, contains('path_probe_1_expected=204'));
    expect(data, matches(RegExp(r'path_probe_2_path=route-\d+')));
    expect(data, contains('path_probe_2_error=<redacted-free-text>'));
    expect(data, contains('profile_source_present=true'));
    expect(data, contains('profile_config_hash='));
    expect(data, contains('profile_nodes=2'));
    expect(data, contains('runtime_strategy=balanced'));
    expect(data, contains('runtime_log_level=error'));
    expect(data, contains('runtime_probe_expected=auto'));
    expect(data, contains('decision_cache=1'));
    expect(
      data,
      contains('decision_cache_1_match=DOMAIN cached.example.invalid'),
    );
    expect(data, contains('decision_cache_1_path=DIRECT'));
    expect(data, contains('decision_cache_1_reason=<redacted-free-text>'));
    expect(data, contains('decision_cache_1_source=runtime'));
    expect(data, contains('decision_cache_1_samples=3'));
    expect(data, contains('runtime_observations=1'));
    expect(data, contains('runtime_observations_returned=1'));
    expect(data, contains('runtime_observations_total=1'));
    expect(data, contains('runtime_observations_truncated=false'));
    expect(data, contains('runtime_observation_export_limit=200'));
    expect(data, contains('runtime_suspect_observations=1'));
    expect(data, contains('runtime_metric_samples=1'));
    expect(data, contains('runtime_metric_samples_returned=1'));
    expect(data, contains('runtime_metric_samples_total=1'));
    expect(data, contains('runtime_metric_samples_truncated=false'));
    expect(data, contains('runtime_metric_sample_export_limit=200'));
    expect(data, contains('runtime_host_summary_count=1'));
    expect(
      data,
      contains('runtime_host_summary_1_host=blocked.example.invalid'),
    );
    expect(data, contains('runtime_host_summary_1_suspect=0'));
    expect(data, contains('runtime_host_summary_1_failed_samples=0'));
    expect(data, contains('runtime_actionable_observations=0'));
    expect(data, contains('runtime_metric_sample_inconclusive_count=1'));
    expect(data, contains('runtime_connection_export_count=1'));
    expect(data, contains('runtime_connection_1_state=closed'));
    expect(data, contains('runtime_connection_1_host=blocked.example.invalid'));
    expect(data, contains('runtime_connection_1_suspect=true'));
    expect(
      data,
      isNot(contains('runtime_connection_2_host=ok.example.invalid')),
    );
    expect(data, contains('runtime_suspect_1_host=blocked.example.invalid'));
    expect(
      data,
      contains('runtime_suspect_1_reason=<redacted-free-text>'),
    );
    expect(data, contains('runtime_metric_sample_export_count=1'));
    expect(data, contains('diagnostics_runtime_refresh_ms='));
    expect(data, contains('diagnostics_text_generation_ms='));
    expect(find.text('诊断日志已导出'), findsOneWidget);
  });

  testWidgets('NetPilot flags interrupted previous UI session', (
    WidgetTester tester,
  ) async {
    MockBridge.seedInterruptedFlutterSession(
      lastAt: 1000,
      lastForegroundAt: 500,
      lifecycle: UiLifecycleStateView.inactive,
      tunnelState: TunnelLifecycleStateView.running,
      cleanShutdown: false,
      frameSlowCount: 3,
      frameFrozenCount: 1,
      frameMaxTotalMs: 900,
      inputPointerDownCount: 4,
      inputPointerUpCount: 3,
      inputLastPointerAt: 900,
      inputLastPointerKind: UiPointerEventKindView.down,
    );

    seedDiagnosticMonitorSample(timeMs: 3000);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('diagnostic_finding_'));
    expect(data, contains('flutter_previous_session_interrupted'));
    expect(data, isNot(contains('上一次页面会话没有正常退出标记')));
    expectRedactedDiagnosticFinding(
      data,
      'flutter_previous_session_interrupted',
      severity: 'warning',
    );
    expect(data, contains('flutter_previous_session_id=previous-session'));
    expect(data, contains('flutter_previous_session_lifecycle=inactive'));
    expect(data, contains('flutter_previous_session_tunnel_status=running'));
    expect(data, contains('flutter_previous_session_clean_shutdown=false'));
    expect(data, contains('flutter_previous_session_last_foreground_at=500'));
    expect(data, contains('flutter_previous_session_long_frames'));
    expect(data, isNot(contains('上一次页面会话记录到绘制卡顿')));
    expectRedactedDiagnosticFinding(
      data,
      'flutter_previous_session_long_frames',
      severity: 'warning',
    );
    expect(data, contains('flutter_previous_session_frame_slow_count=3'));
    expect(data, contains('flutter_previous_session_frame_frozen_count=1'));
    expect(data, contains('flutter_previous_session_frame_max_total_ms=900'));
    expect(data, contains('flutter_previous_session_input_events'));
    expect(data, isNot(contains('上一次页面会话记录到触摸输入')));
    expectRedactedDiagnosticFinding(
      data,
      'flutter_previous_session_input_events',
      severity: 'info',
    );
    expect(
      data,
      contains('flutter_previous_session_input_pointer_down_count=4'),
    );
    expect(data, contains('flutter_previous_session_input_pointer_up_count=3'));
    expect(
      data,
      contains('flutter_previous_session_input_last_pointer_at=900'),
    );
    expect(
      data,
      contains('flutter_previous_session_input_last_pointer_kind=down'),
    );
    expect(
      data,
      contains('flutter_previous_session_input_last_pointer_age_ms='),
    );
    expect(
      data,
      contains('flutter_previous_session_since_last_foreground_ms='),
    );
  });

  testWidgets('NetPilot flags Android main-thread stalls', (
    WidgetTester tester,
  ) async {
    MockBridge.seedAndroidMainWatchdogStall(count: 2, lagMs: 6500);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('android_main_thread_stalled'));
    expect(data, isNot(contains('Android 主线程无响应监控记录到 2 次卡顿')));
    expectRedactedDiagnosticFinding(
      data,
      'android_main_thread_stalled',
      severity: 'warning',
    );
    expect(data, contains('android_main_watchdog_stall_count=2'));
    expect(data, contains('android_main_watchdog_last_stall_lag_ms=6500'));
    expect(data, contains('android_main_watchdog_last_stall_stack='));
    expect(
      data,
      contains('android_main_watchdog_last_stall_stack=<redacted-free-text>'),
    );
    expect(data, isNot(contains('MainActivity.runDiagnosticsCallAsync')));
  });

  testWidgets('NetPilot classifies Android window teardown stalls', (
    WidgetTester tester,
  ) async {
    MockBridge.seedAndroidMainWatchdogStall(
      count: 4,
      lagMs: 5000,
      stack:
          'io.flutter.embedding.engine.FlutterJNI.nativeSurfaceDestroyed(FlutterJNI.java:-2) | android.view.SurfaceView.notifySurfaceDestroyed(SurfaceView.java:2639) | android.view.WindowManagerGlobal.setStoppedState(WindowManagerGlobal.java:761)',
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('android_main_thread_teardown_stall'));
    expect(data, isNot(contains('窗口销毁路径')));
    expectRedactedDiagnosticFinding(
      data,
      'android_main_thread_teardown_stall',
      severity: 'info',
    );
    expect(data, contains('android_main_watchdog_stall_count=4'));
    expect(
      data,
      contains('android_main_watchdog_last_stall_stack=<redacted-free-text>'),
    );
    expect(data, isNot(contains('nativeSurfaceDestroyed')));
  });

  testWidgets('NetPilot flags Flutter heartbeat watchdog stalls', (
    WidgetTester tester,
  ) async {
    seedDiagnosticMonitorSample(timeMs: 3000);
    MockBridge.seedFlutterHeartbeatWatchdogStall(
      count: 2,
      ageMs: 12000,
      tunnelState: TunnelLifecycleStateView.running,
      busyPhase: 'path_probe',
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('flutter_heartbeat_watchdog_stalled'));
    expect(data, isNot(contains('页面前台心跳停摆 2 次')));
    expectRedactedDiagnosticFinding(
      data,
      'flutter_heartbeat_watchdog_stalled',
      severity: 'warning',
    );
    expect(data, contains('flutter_heartbeat_watchdog_stall_count=2'));
    expect(
      data,
      contains('flutter_heartbeat_watchdog_last_stall_age_ms=12000'),
    );
    expect(
      data,
      contains('flutter_heartbeat_watchdog_last_stall_tunnel_status=running'),
    );
    expect(
      data,
      contains(
        'flutter_heartbeat_watchdog_last_stall_busy_phase=<redacted-free-text>',
      ),
    );
  });

  testWidgets('NetPilot flags Android process exits', (
    WidgetTester tester,
  ) async {
    MockBridge.seedAndroidProcessExit(reason: 'anr', reasonCode: 6);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('android_process_exit_anr'));
    expect(
      RegExp(
        r'diagnostic_finding_\d+_key=android_process_exit_anr\n'
        r'diagnostic_finding_\d+_severity=error',
      ).hasMatch(data),
      isTrue,
    );
    expect(data, isNot(contains('Android 系统记录到上一次进程退出原因：anr')));
    expectRedactedDiagnosticFinding(
      data,
      'android_process_exit_anr',
      severity: 'error',
    );
    expect(data, contains('android_process_exit_count=1'));
    expect(data, contains('android_process_exit_1_reason=anr'));
  });

  testWidgets('NetPilot flags vendor stop process exits', (
    WidgetTester tester,
  ) async {
    MockBridge.seedAndroidProcessExit(
      reason: 'other',
      reasonCode: 13,
      description: '[UNKNOWN] stop app.netpilot.android due to o-stop(40)',
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('android_process_exit_other'));
    expect(
      RegExp(
        r'diagnostic_finding_\d+_key=android_process_exit_other\n'
        r'diagnostic_finding_\d+_severity=info',
      ).hasMatch(data),
      isTrue,
    );
    expect(
      data,
      contains('android_process_exit_1_description=<redacted-free-text>'),
    );
    expectRedactedDiagnosticFinding(
      data,
      'android_process_exit_other',
      severity: 'info',
    );
    expect(data, isNot(contains('o-stop(40)')));
    expect(data, contains('android_process_exit_1_reason_code=13'));
  });

  testWidgets('NetPilot does not overstate manual vendor stop as UI freeze', (
    WidgetTester tester,
  ) async {
    final now = DateTime.now().millisecondsSinceEpoch;
    MockBridge.seedAndroidProcessExit(
      reason: 'other',
      reasonCode: 13,
      description: '[UNKNOWN] o-kill(40)',
    );
    MockBridge.seedInterruptedFlutterSession(
      lastAt: now - 1000,
      lastForegroundAt: now - 1000,
      lifecycle: UiLifecycleStateView.inactive,
      tunnelState: TunnelLifecycleStateView.running,
      cleanShutdown: false,
    );

    seedDiagnosticMonitorSample(timeMs: now);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('android_process_exit_other'));
    expect(
      data,
      contains('android_process_exit_1_description=<redacted-free-text>'),
    );
    expect(data, isNot(contains('o-kill(40)')));
    expect(data, contains('flutter_previous_session_interrupted'));
    expect(
      RegExp(
        r'diagnostic_finding_\d+_key=flutter_previous_session_interrupted\n'
        r'diagnostic_finding_\d+_severity=info',
      ).hasMatch(data),
      isTrue,
    );
    expect(data, isNot(contains('不能单独证明卡死根因')));
    expectRedactedDiagnosticFinding(
      data,
      'flutter_previous_session_interrupted',
      severity: 'info',
    );
    expect(
      data,
      contains(
        'android_process_exit_1_interpretation=process_end_evidence_not_root_cause',
      ),
    );
    expect(data, isNot(contains('flutter_previous_session_long_frames')));
  });

  testWidgets(
    'NetPilot keeps silent foreground heartbeat gap as freeze evidence',
    (WidgetTester tester) async {
      final now = DateTime.now().millisecondsSinceEpoch;
      MockBridge.seedAndroidProcessExit(
        reason: 'other',
        reasonCode: 13,
        description: '[UNKNOWN] o-kill(40)',
      );
      MockBridge.seedInterruptedFlutterSession(
        lastAt: now - 26000,
        lastForegroundAt: now - 26000,
        lifecycle: UiLifecycleStateView.inactive,
        tunnelState: TunnelLifecycleStateView.running,
        cleanShutdown: false,
      );

      seedDiagnosticMonitorSample(timeMs: now);

      await tester.pumpWidget(NetPilotApp(bridge: bridge));
      await tester.pumpAndSettle();

      await exportFullDiagnostics(tester);

      final data = MockBridge.lastExportedDiagnosticsText;
      expect(data, contains('android_process_exit_other'));
      expect(
        data,
        contains('android_process_exit_1_description=<redacted-free-text>'),
      );
      expect(data, isNot(contains('o-kill(40)')));
      expect(data, contains('flutter_previous_session_interrupted'));
      expect(
        RegExp(
          r'diagnostic_finding_\d+_key=flutter_previous_session_interrupted\n'
          r'diagnostic_finding_\d+_severity=warning',
        ).hasMatch(data),
        isTrue,
      );
      expect(data, isNot(contains('距离上次前台状态更新 26')));
      expect(data, isNot(contains('只能作为强关前后时序旁证')));
      expectRedactedDiagnosticFinding(
        data,
        'flutter_previous_session_interrupted',
        severity: 'warning',
      );
      expect(
        data,
        contains(
          'android_process_exit_1_interpretation=process_end_evidence_not_root_cause',
        ),
      );
      expect(data, isNot(contains('flutter_previous_session_long_frames')));
    },
  );

  testWidgets('NetPilot highlights running tunnel without TUN', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.running,
      serviceActive: true,
      tunActive: false,
      commandServerActive: true,
      runtimeMonitorActive: true,
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();

    await revealHome(
      tester,
      find.text('VPN 已连接，但部分运行资源尚未就绪'),
    );
    expect(find.text('VPN 已连接，但部分运行资源尚未就绪'), findsOneWidget);
    expect(find.text('VPN 需要处理'), findsNothing);
    await tester.tap(find.widgetWithText(TextButton, '系统诊断'));
    await tester.pumpAndSettle();
    await revealDiagnostics(tester, find.text('运行状态需要处理'));
    expect(find.text('运行状态需要处理'), findsOneWidget);
    expect(find.textContaining('系统 VPN 接口尚未建立'), findsWidgets);
    expect(find.widgetWithText(OutlinedButton, '打开电池优化'), findsOneWidget);

    await tester.tap(find.widgetWithText(OutlinedButton, '打开电池优化'));
    await tester.pumpAndSettle();

    expect(find.textContaining('已打开电池优化设置'), findsOneWidget);

    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('diagnostic_state=running_without_tun'));
    expect(data, contains('tun_active=false'));
  });

  testWidgets('NetPilot offers optional notifications after setup', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2200);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    MockBridge.setNotificationPermissionGranted(false);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    const notificationTitle = '连接通知（可选）';
    expect(find.text(notificationTitle), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '打开系统设置'), findsNothing);

    await pickProfileFile(tester);
    expect(find.textContaining('通知权限可跳过'), findsOneWidget);
    expect(find.text(notificationTitle), findsNothing);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pump();

    expect(find.textContaining('未授予通知权限'), findsOneWidget);
    expect(find.text('VPN 已连接'), findsOneWidget);
    expect(find.text(notificationTitle), findsNothing);

    await tester.tap(find.widgetWithText(TextButton, '暂按原配置'));
    await tester.pumpAndSettle();
    final settings = find.widgetWithText(OutlinedButton, '打开系统设置');
    await revealHome(tester, settings);
    expect(find.text(notificationTitle), findsOneWidget);
    await tester.tap(settings);
    await tester.pumpAndSettle();
    expect(find.text('已打开 NetPilot 应用详情。可在此查看通知和后台运行设置。'), findsOneWidget);
  });

  testWidgets('NetPilot does not show independent VPN authorization', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await tester.drag(find.byType(ListView).first, const Offset(0, -260));
    await tester.pumpAndSettle();

    expect(find.textContaining('VPN 授权'), findsNothing);
    expect(find.textContaining('系统确认'), findsNothing);
    expect(find.text('启动时确认'), findsNothing);
    expect(find.text('通知权限已就绪'), findsNothing);
  });

  testWidgets('NetPilot start timeout stops pending attempt and allows retry', (
    WidgetTester tester,
  ) async {
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.starting,
      transition: _requestingHostRuntimeTransition,
      events: _requestingHostRuntimeEvents,
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pump();

    await openAdvancedDiagnostics(tester);
    await revealDiagnostics(tester, find.text('启动状态'));
    expect(find.text('正在连接'), findsOneWidget);
    expect(find.text('启动请求'), findsOneWidget);
    expect(find.text('最长等待时间'), findsOneWidget);
    expect(find.text('启动状态'), findsOneWidget);
    expect(find.text('Android 服务还没有收到启动请求。'), findsOneWidget);
    expect(find.text('启动请求: 500ms / 15s'), findsOneWidget);
    expect(
      find.text('超过最长等待时间后会标记为错误，避免一直停留在“正在连接”。'),
      findsOneWidget,
    );
    expect(find.text('启动事件'), findsOneWidget);
    expect(find.text('启动中: 已收到启动请求'), findsOneWidget);
    expect(find.text('启动中: 正在请求 Android 启动 VPN 服务'), findsWidgets);
    expect(find.textContaining('requesting VPN start'), findsNothing);
    expect(find.textContaining('request received'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '取消连接'), findsOneWidget);

    await tester.pump(const Duration(seconds: 26));
    await tester.pump();
    await tester.pump();

    expect(find.textContaining('VPN 启动请求仍未送达 Android 服务'), findsOneWidget);
    expect(find.text('尚未连接'), findsOneWidget);
    final startButton = tester.widget<FilledButton>(
      find.widgetWithText(FilledButton, '连接'),
    );
    expect(startButton.onPressed, isNotNull);
  });

  testWidgets(
    'late timeout recovery cannot overwrite a newer user Stop',
    (WidgetTester tester) async {
      final racingBridge = _TimeoutRecoveryRaceBridge();
      bridge = racingBridge;
      addTearDown(racingBridge.releaseRecoveryRead);
      MockBridge.setStartTunnelStatus(
        TunnelLifecycleStateView.starting,
        transition: _requestingHostRuntimeTransition,
        events: _requestingHostRuntimeEvents,
      );

      await tester.pumpWidget(NetPilotApp(bridge: bridge));
      await tester.pumpAndSettle();
      await pickProfileFile(tester);
      await tester.tap(find.widgetWithText(FilledButton, '连接'));
      await tester.pump();

      await tester.pump(const Duration(seconds: 26));
      for (var index = 0;
          index < 20 && !racingBridge.recoveryReadStarted.isCompleted;
          index++) {
        await tester.pump();
      }
      expect(racingBridge.recoveryReadStarted.isCompleted, isTrue);
      await revealHome(
        tester,
        find.widgetWithText(OutlinedButton, '取消连接'),
      );
      expect(find.widgetWithText(OutlinedButton, '取消连接'), findsOneWidget);

      await tester.ensureVisible(
        find.widgetWithText(OutlinedButton, '取消连接'),
      );
      await tester.pump();
      await tester.tap(find.widgetWithText(OutlinedButton, '取消连接'));
      for (var index = 0;
          index < 20 && find.text('尚未连接').evaluate().isEmpty;
          index++) {
        await tester.pump();
      }
      expect(racingBridge.stopTunnelCalls, 2);
      expect(find.text('尚未连接'), findsOneWidget);

      racingBridge.releaseRecoveryRead();
      await tester.pump();
      await tester.pump();

      expect(find.text('尚未连接'), findsOneWidget);
      expect(find.textContaining('启动中'), findsNothing);
    },
  );

  testWidgets('NetPilot settles restored starting idle with a bounded timeout',
      (
    WidgetTester tester,
  ) async {
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.starting,
      transition: const TunnelTransitionView(
        phase: TunnelTransitionPhaseView.idle,
      ),
      serviceActive: true,
      tunActive: false,
      commandServerActive: false,
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pump();

    expect(find.text('正在连接'), findsOneWidget);
    await tester.pump(const Duration(seconds: 134));
    await tester.pump();

    expect(find.textContaining('135 秒内未能确认'), findsNothing);
    expect(find.text('正在连接'), findsOneWidget);

    await tester.pump(const Duration(seconds: 2));
    await tester.pump();
    await tester.pump();

    expect(find.textContaining('135 秒内未能确认'), findsOneWidget);
    expect(find.textContaining('不要重复连接'), findsOneWidget);
    expect(find.text('尚未连接'), findsOneWidget);
    expect(find.text('正在连接'), findsNothing);
    expect(find.textContaining('本次尝试已停止'), findsNothing);
    expect(MockBridge.lastStopReason, TunnelStopReasonView.startTimeout);
    final startButton = tester.widget<FilledButton>(
      find.widgetWithText(FilledButton, '连接'),
    );
    expect(startButton.onPressed, isNotNull);
  });

  testWidgets('NetPilot recovers when a bridge start call does not return', (
    WidgetTester tester,
  ) async {
    var startTunnelCalled = false;
    final typedClient = testMockControlV1Client(
      beforeStartTunnel: () async {
        startTunnelCalled = true;
        await Future<void>.delayed(const Duration(seconds: 60));
        throw TimeoutException('typed Host start transport timed out');
      },
    );
    bridge = testNetPilotBridge(
      controlV1Client: typedClient,
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    for (var index = 0; index < 10 && !startTunnelCalled; index++) {
      await tester.pump();
    }
    expect(startTunnelCalled, isTrue);

    await tester.pump(const Duration(seconds: 61));
    await tester.pump();

    expect(find.byType(LinearProgressIndicator), findsNothing);
    final startButton = tester.widget<FilledButton>(
      find.widgetWithText(FilledButton, '连接'),
    );
    expect(startButton.onPressed, isNotNull);
  });

  testWidgets('NetPilot keeps UI interactive when diagnostics export hangs', (
    WidgetTester tester,
  ) async {
    var exportCalled = false;
    bridge = testNetPilotBridge(
      controlV1Client: _HangingDiagnosticsExportControlClient(
        onExport: () => exportCalled = true,
      ),
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await openAdvancedDiagnostics(tester);
    final exportButtons = find.widgetWithText(OutlinedButton, '导出诊断');
    await revealDiagnostics(tester, exportButtons);
    final exportButton = exportButtons.first;
    await tester.tap(exportButton);
    await chooseFullDiagnosticExport(tester);
    for (var index = 0; index < 10 && !exportCalled; index++) {
      await tester.pump();
    }
    expect(exportCalled, isTrue);

    expect(find.byType(LinearProgressIndicator), findsNothing);
    await openAdvancedRules(tester);
    expect(find.text('NetPilot 规则'), findsWidgets);

    await tester.pump(const Duration(seconds: 90));
    await tester.pump();

    await openAdvancedDiagnostics(tester);
    await revealDiagnostics(
      tester,
      find.widgetWithText(OutlinedButton, '导出诊断'),
    );
    final recoveredExportButton = tester.widget<OutlinedButton>(
      find.widgetWithText(OutlinedButton, '导出诊断').first,
    );
    expect(recoveredExportButton.onPressed, isNotNull);
    expect(find.byType(LinearProgressIndicator), findsNothing);
  });

  testWidgets('NetPilot skips pending status polling while backgrounded', (
    WidgetTester tester,
  ) async {
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.starting,
      transition: _requestingHostRuntimeTransition,
      events: _requestingHostRuntimeEvents,
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pump();

    expect(find.text('正在连接'), findsOneWidget);

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    await tester.pump();
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    await tester.pump();
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    await tester.pump();
    final beforePaused = MockBridge.tunnelStatusCallCount;

    await tester.pump(const Duration(seconds: 2));

    expect(MockBridge.tunnelStatusCallCount, beforePaused);

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    await tester.pump();
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    await tester.pump();
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pump();

    expect(MockBridge.tunnelStatusCallCount, greaterThan(beforePaused));
  });

  testWidgets('NetPilot shows start request diagnostics outside control', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.starting,
      transition: _requestingHostRuntimeTransition,
      events: _requestingHostRuntimeEvents,
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await openAdvancedDiagnostics(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pump();

    expect(find.text('启动状态'), findsOneWidget);
    expect(find.text('Android 服务还没有收到启动请求。'), findsOneWidget);
    expect(find.text('启动请求: 500ms / 15s'), findsOneWidget);
    expect(find.text('启动中: 正在请求 Android 启动 VPN 服务'), findsWidgets);
    expect(find.textContaining('requesting VPN start'), findsNothing);

    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('diagnostic_state=starting'));
    expect(
        data, isNot(contains('diagnostic_state=start_request_not_delivered')));
    expect(data, contains('status=starting'));
    expect(data, isNot(contains('\nmessage=')));
    expect(data, contains('tunnel_transition_phase=requesting_host_runtime'));
    expect(data, contains('start_request_elapsed_ms=500'));
    expect(data, contains('start_request_timeout_ms=15000'));
    expect(data, contains('android_sdk=35'));
    expect(data, contains('device_abis=arm64-v8a'));
    expect(data, contains('battery_optimization_ignored=false'));
  });

  testWidgets(
    'NetPilot waits for system VPN confirmation without local timeout',
    (WidgetTester tester) async {
      MockBridge.setStartTunnelStatus(
        TunnelLifecycleStateView.awaitingAuthorization,
        transition: _awaitingAuthorizationTransition,
      );

      await tester.pumpWidget(NetPilotApp(bridge: bridge));
      await tester.pumpAndSettle();

      await pickProfileFile(tester);
      await tester.tap(find.widgetWithText(FilledButton, '连接'));
      await tester.pump();

      await openAdvancedDiagnostics(tester);
      await revealDiagnostics(tester, find.text('启动状态'));
      expect(find.textContaining('等待系统确认'), findsWidgets);
      expect(find.textContaining('等待系统弹窗'), findsNothing);
      expect(
        find.text('Android 正在请求系统 VPN 确认，请在弹窗中确认。确认后 NetPilot 会继续启动。'),
        findsOneWidget,
      );
      expect(find.text('如果没有看到系统弹窗，请回到 NetPilot 或最近任务界面后再确认。'), findsOneWidget);
      expect(
        find.text('超过最长等待时间后会标记为错误，避免一直停留在“正在连接”。'),
        findsNothing,
      );

      await tester.pump(const Duration(seconds: 136));
      await tester.pump();

      expect(find.textContaining('等待系统确认'), findsWidgets);
      expect(find.textContaining('等待系统弹窗'), findsNothing);
      expect(find.textContaining('VPN 启动请求仍未送达 Android 服务'), findsNothing);
      expect(find.text('尚未连接'), findsNothing);
      expect(find.widgetWithText(OutlinedButton, '取消连接'), findsOneWidget);

      await tester.tap(find.widgetWithText(OutlinedButton, '取消连接'));
      await tester.pumpAndSettle();
      expect(find.text('尚未连接'), findsOneWidget);
    },
  );

  testWidgets(
    'durable pending releases start busy and cancel overtakes unresolved start',
    (WidgetTester tester) async {
      final releaseStartResult = Completer<void>();
      addTearDown(() {
        if (!releaseStartResult.isCompleted) {
          releaseStartResult.complete();
        }
      });
      final delayedBridge = _DelayedPendingStartBridge(
        releaseStartResult: releaseStartResult.future,
      );
      bridge = delayedBridge;
      MockBridge.setStartTunnelStatus(
        TunnelLifecycleStateView.awaitingAuthorization,
        transition: _awaitingAuthorizationTransition,
      );

      await tester.pumpWidget(NetPilotApp(bridge: bridge));
      await tester.pumpAndSettle();
      await pickProfileFile(tester);
      await tester.tap(find.widgetWithText(FilledButton, '连接'));
      for (var index = 0;
          index < 20 && !delayedBridge.startDurablyPending.isCompleted;
          index++) {
        await tester.pump();
      }
      expect(delayedBridge.startDurablyPending.isCompleted, isTrue);
      expect(find.byType(LinearProgressIndicator), findsOneWidget);

      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
      await tester.pump();
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      for (var index = 0;
          index < 20 &&
              find.widgetWithText(OutlinedButton, '取消连接').evaluate().isEmpty;
          index++) {
        await tester.pump();
      }

      expect(find.textContaining('等待系统确认'), findsWidgets);
      final availableCancel = tester.widget<OutlinedButton>(
        find.widgetWithText(OutlinedButton, '取消连接'),
      );
      expect(availableCancel.onPressed, isNotNull);
      expect(find.byType(LinearProgressIndicator), findsNothing);
      expect(
        find.textContaining('applied artifact snapshot is inconsistent'),
        findsNothing,
      );

      await tester.tap(find.widgetWithText(OutlinedButton, '取消连接'));
      for (var index = 0;
          index < 20 && find.text('尚未连接').evaluate().isEmpty;
          index++) {
        await tester.pump();
      }
      expect(delayedBridge.stopCalls, 1);
      expect(find.text('尚未连接'), findsOneWidget);

      releaseStartResult.complete();
      await tester.pumpAndSettle();

      expect(find.text('尚未连接'), findsOneWidget);
      expect(find.textContaining('等待系统确认'), findsNothing);
      expect(find.byType(LinearProgressIndicator), findsNothing);
    },
  );

  testWidgets(
    'superseded late start error cannot replace a successful cancel',
    (WidgetTester tester) async {
      final releaseStartResult = Completer<void>();
      addTearDown(() {
        if (!releaseStartResult.isCompleted) {
          releaseStartResult.complete();
        }
      });
      final delayedBridge = _DelayedPendingStartBridge(
        releaseStartResult: releaseStartResult.future,
        failLateStart: true,
      );
      bridge = delayedBridge;
      MockBridge.setStartTunnelStatus(
        TunnelLifecycleStateView.awaitingAuthorization,
        transition: _awaitingAuthorizationTransition,
      );

      await tester.pumpWidget(NetPilotApp(bridge: bridge));
      await tester.pumpAndSettle();
      await pickProfileFile(tester);
      await tester.tap(find.widgetWithText(FilledButton, '连接'));
      for (var index = 0;
          index < 20 && !delayedBridge.startDurablyPending.isCompleted;
          index++) {
        await tester.pump();
      }
      expect(delayedBridge.startDurablyPending.isCompleted, isTrue);

      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
      await tester.pump();
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      for (var index = 0;
          index < 20 &&
              find.widgetWithText(OutlinedButton, '取消连接').evaluate().isEmpty;
          index++) {
        await tester.pump();
      }
      final availableCancel = tester.widget<OutlinedButton>(
        find.widgetWithText(OutlinedButton, '取消连接'),
      );
      expect(availableCancel.onPressed, isNotNull);

      await tester.tap(find.widgetWithText(OutlinedButton, '取消连接'));
      for (var index = 0;
          index < 20 && find.text('尚未连接').evaluate().isEmpty;
          index++) {
        await tester.pump();
      }
      expect(find.text('尚未连接'), findsOneWidget);

      releaseStartResult.complete();
      await tester.pumpAndSettle();

      expect(find.text('尚未连接'), findsOneWidget);
      expect(
          find.textContaining('superseded start completed late'), findsNothing);
      expect(find.textContaining('等待系统确认'), findsNothing);
      expect(find.byType(LinearProgressIndicator), findsNothing);
    },
  );

  testWidgets(
    'pending start stays interactive without redundant profile hydration',
    (WidgetTester tester) async {
      tester.view.physicalSize = const Size(1080, 3200);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final releaseMetadata = Completer<void>();
      addTearDown(() {
        if (!releaseMetadata.isCompleted) {
          releaseMetadata.complete();
        }
      });
      final delayedBridge = _DelayedStartMetadataBridge(
        releaseMetadata: releaseMetadata.future,
      );
      bridge = delayedBridge;
      MockBridge.setStartTunnelStatus(
        TunnelLifecycleStateView.awaitingAuthorization,
        transition: _awaitingAuthorizationTransition,
      );

      await tester.pumpWidget(NetPilotApp(bridge: bridge));
      await tester.pumpAndSettle();
      await pickProfileFile(tester);
      await tester.tap(find.widgetWithText(FilledButton, '连接'));
      for (var index = 0; index < 20; index++) {
        await tester.pump();
      }

      expect(delayedBridge.metadataRequested.isCompleted, isFalse);
      expect(find.textContaining('等待系统确认'), findsWidgets);
      expect(find.byType(LinearProgressIndicator), findsNothing);
      final cancel = tester.widget<OutlinedButton>(
        find.widgetWithText(OutlinedButton, '取消连接'),
      );
      expect(cancel.onPressed, isNotNull);

      await tester.tap(find.widgetWithText(OutlinedButton, '取消连接'));
      await tester.pumpAndSettle();
    },
  );

  testWidgets('NetPilot localizes cancelled start status', (
    WidgetTester tester,
  ) async {
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.awaitingAuthorization,
      transition: _awaitingAuthorizationTransition,
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pump();
    await tester.tap(find.widgetWithText(OutlinedButton, '取消连接'));
    await tester.pumpAndSettle();

    expect(find.text('尚未连接'), findsOneWidget);
    expect(find.textContaining('start cancelled'), findsNothing);

    await switchToEnglish(tester);

    expect(find.text('Not connected'), findsOneWidget);
    expect(find.text('尚未连接'), findsNothing);
  });

  testWidgets(
    'NetPilot refreshes VPN status after returning from system dialog',
    (WidgetTester tester) async {
      MockBridge.setStartTunnelStatus(
        TunnelLifecycleStateView.awaitingAuthorization,
        transition: _awaitingAuthorizationTransition,
      );

      await tester.pumpWidget(NetPilotApp(bridge: bridge));
      await tester.pumpAndSettle();

      await pickProfileFile(tester);
      await tester.tap(find.widgetWithText(FilledButton, '连接'));
      await tester.pump();

      expect(find.textContaining('等待系统确认'), findsWidgets);
      expect(find.textContaining('等待系统弹窗'), findsNothing);
      expect(find.widgetWithText(OutlinedButton, '取消连接'), findsOneWidget);

      MockBridge.setTunnelStatus(
        state: TunnelLifecycleStateView.running,
        serviceActive: true,
        events: const [
          TunnelRuntimeEventView(
            kind: TunnelRuntimeEventKindView.startRequested,
            observedAt: 100,
            detail: 'request received',
            lifecycleState: TunnelLifecycleStateView.starting,
          ),
          TunnelRuntimeEventView(
            kind: TunnelRuntimeEventKindView.lifecycleChanged,
            observedAt: 200,
            detail: 'VPN running',
            lifecycleState: TunnelLifecycleStateView.running,
          ),
        ],
      );

      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
      await tester.pump();
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await tester.pump();
      await tester.pumpAndSettle();

      expect(find.textContaining('等待系统弹窗'), findsNothing);
      expect(find.text('VPN 已连接'), findsOneWidget);
      expect(find.widgetWithText(OutlinedButton, '断开'), findsOneWidget);
    },
  );

  testWidgets('NetPilot can cancel pending start from rules and diagnostics', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.awaitingAuthorization,
      transition: _awaitingAuthorizationTransition,
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await openAdvancedRules(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pump();

    expect(find.text('取消连接'), findsOneWidget);
    expect(find.text('启动状态'), findsNothing);

    await tester.tap(find.widgetWithText(OutlinedButton, '取消连接'));
    await tester.pumpAndSettle();
    expect(find.text('尚未连接'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '连接'), findsOneWidget);

    // Exercise the diagnostics entry point against a separate Host lifetime.
    // Each surface owns an independent cancellation scenario, so its OP219
    // inventory contains only the command history created by that scenario.
    await tester.pumpWidget(const SizedBox());
    await tester.pumpAndSettle();
    MockBridge.reset();
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.awaitingAuthorization,
      transition: _awaitingAuthorizationTransition,
    );
    bridge = createNetPilotBridge(
      hostBinding: testControlV1HostBinding(),
      useMockHost: true,
    );
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();
    await pickProfileFile(tester);
    await openAdvancedDiagnostics(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pump();

    await revealDiagnostics(tester, find.text('启动状态'));
    expect(find.text('取消连接'), findsOneWidget);
    expect(find.text('启动状态'), findsOneWidget);
    expect(
      find.text('Android 正在请求系统 VPN 确认，请在弹窗中确认。确认后 NetPilot 会继续启动。'),
      findsOneWidget,
    );

    await tester.tap(find.widgetWithText(OutlinedButton, '取消连接'));
    await tester.pumpAndSettle();
    expect(find.text('尚未连接'), findsOneWidget);
  });

  testWidgets('NetPilot localizes native start request watchdog errors', (
    WidgetTester tester,
  ) async {
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.failed,
      transition: _requestingHostRuntimeTransition,
      failure: _platformHostFailure(
        'Android did not deliver VpnService start within 15s',
      ),
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();

    await openAdvancedDiagnostics(tester);
    await revealDiagnostics(tester, find.text('启动故障处理'));
    expect(find.textContaining('错误'), findsWidgets);
    expect(find.textContaining('Android 没有在 15 秒内启动 VPN 服务'), findsWidgets);
    expect(find.text('启动故障处理'), findsOneWidget);
    expect(find.text('启动未完成。可以先导出诊断日志，再重试。'), findsOneWidget);
    expect(
      find.text('请先重试一次；如果反复出现，检查系统后台限制、电池优化或前台服务权限，然后导出诊断日志。'),
      findsOneWidget,
    );
    expect(find.text('启动事件'), findsOneWidget);
    expect(find.text('启动中: 已收到启动请求'), findsOneWidget);
    expect(find.textContaining('request received'), findsNothing);
    expect(
      find.text('错误: Android 没有在 15 秒内启动 VPN 服务。请检查系统后台限制、前台服务权限或重试。'),
      findsWidgets,
    );
    expect(find.widgetWithText(FilledButton, '重试'), findsOneWidget);
    expect(find.widgetWithText(OutlinedButton, '重新检查状态'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '打开系统设置'), findsOneWidget);

    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('diagnostic_state=start_request_not_delivered'));
    expect(data, contains('runtime_start_request_not_delivered'));
    expect(data, isNot(contains('Android 服务还没有收到启动请求')));
    expectRedactedDiagnosticFinding(
      data,
      'runtime_start_request_not_delivered',
      severity: 'error',
    );
    expect(data, contains('status=failed'));
    expect(
      data,
      contains(
        'last_error=<redacted-free-text>',
      ),
    );
    expect(data, contains('runtime_event_1_lifecycle_state=starting'));
    expect(data, contains('runtime_event_1_detail=<redacted-free-text>'));
    expect(
      data,
      contains(
        'runtime_event_2_detail=<redacted-free-text>',
      ),
    );
  });

  testWidgets('NetPilot opens Android settings from startup errors', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2200);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.failed,
      transition: _requestingHostRuntimeTransition,
      failure: _platformHostFailure(
        'Android did not deliver VpnService start within 15s',
      ),
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();

    await openAdvancedDiagnostics(tester);
    await revealDiagnostics(
      tester,
      find.widgetWithText(OutlinedButton, '打开系统设置'),
    );
    expect(find.widgetWithText(OutlinedButton, '打开系统设置'), findsOneWidget);
    expect(find.widgetWithText(OutlinedButton, '打开电池优化'), findsOneWidget);

    await tester.tap(find.widgetWithText(OutlinedButton, '打开系统设置'));
    await tester.pumpAndSettle();

    expect(find.text('已打开 NetPilot 应用详情。可在此查看通知和后台运行设置。'), findsOneWidget);

    await tester.tap(find.widgetWithText(OutlinedButton, '打开电池优化'));
    await tester.pumpAndSettle();

    expect(find.textContaining('已打开电池优化设置'), findsOneWidget);
  });

  testWidgets('NetPilot localizes native tunnel startup watchdog errors', (
    WidgetTester tester,
  ) async {
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.failed,
      transition: _startingRuntimeTransition,
      failure: _platformHostFailure('VPN startup did not finish within 45s'),
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();

    await openAdvancedDiagnostics(tester);
    await revealDiagnostics(tester, find.text('启动故障处理'));
    expect(find.textContaining('错误'), findsWidgets);
    expect(find.textContaining('VPN 核心在 45 秒内未完成启动'), findsWidgets);
    expect(
      find.textContaining('VPN startup did not finish within 45s'),
      findsNothing,
    );
    expect(find.text('启动故障处理'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '重试'), findsOneWidget);
    expect(find.widgetWithText(OutlinedButton, '重新检查状态'), findsNothing);

    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('status=failed'));
    expect(data, contains('last_error=<redacted-free-text>'));
  });

  testWidgets('NetPilot localizes missing VPN confirmation pending config', (
    WidgetTester tester,
  ) async {
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.failed,
      transition: _awaitingAuthorizationTransition,
      failure: _platformHostFailure(
        'vpn permission result missing pending config',
      ),
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();

    await openAdvancedDiagnostics(tester);
    await revealDiagnostics(tester, find.text('启动故障处理'));
    expect(find.textContaining('错误'), findsWidgets);
    expect(find.textContaining('系统 VPN 弹窗返回时启动配置已丢失'), findsWidgets);
    expect(find.widgetWithText(FilledButton, '重试'), findsOneWidget);
  });

  testWidgets('NetPilot localizes denied system VPN dialog', (
    WidgetTester tester,
  ) async {
    MockBridge.setStartTunnelStatus(
      TunnelLifecycleStateView.failed,
      transition: _awaitingAuthorizationTransition,
      failure: _platformHostFailure('vpn permission denied'),
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();

    await openAdvancedDiagnostics(tester);
    await revealDiagnostics(tester, find.text('启动故障处理'));
    expect(find.textContaining('错误'), findsWidgets);
    expect(find.textContaining('系统 VPN 弹窗已取消或被拒绝'), findsWidgets);
    expect(find.textContaining('vpn permission denied'), findsNothing);
    expect(find.widgetWithText(FilledButton, '重试'), findsOneWidget);

    await switchToEnglish(tester);

    expect(
      find.textContaining('System VPN dialog was cancelled or denied'),
      findsWidgets,
    );
    expect(find.textContaining('系统 VPN 弹窗已取消或被拒绝'), findsNothing);
  });

  test('NetPilot localizes native stop and reload status messages', () {
    const zh = AppStrings(AppLanguage.zh);
    const en = AppStrings(AppLanguage.en);

    expect(
      zh.statusMessage('request VPN stop failed: background restricted'),
      'Android 未接受 VPN 停止请求。NetPilot 不会假定已经断开；请重试或从系统 VPN 设置中断开。',
    );
    expect(
      en.statusMessage('request VPN stop failed: background restricted'),
      'Android did not accept the VPN stop request. NetPilot will not assume it disconnected; retry or disconnect it from system VPN settings.',
    );
    expect(
      zh.statusMessage('reload requested: runtime policy changed'),
      '已请求应用运行配置变更；只影响后续新连接',
    );
    expect(
      zh.statusMessage('reload skipped: inactive service'),
      'VPN 当前未运行，无需更新现有连接；下次连接时使用新配置',
    );
    expect(
      zh.statusMessage('reload compile failed: invalid rule'),
      '新配置未能通过运行检查，当前 VPN 保留原配置；请查看诊断日志。',
    );
    expect(
      zh.statusMessage('reload apply failed: closed'),
      '新配置未能应用，当前 VPN 未将其视为成功；请重试或重新连接。',
    );
    expect(
      en.statusMessage('reload applied: probe cache updated'),
      'The runtime configuration change is applied and will affect subsequent connections',
    );
    expect(
      zh.pathProbeError('An error occurred in the delay test'),
      '路径无法访问当前探测 URL',
    );
    expect(
      zh.pathProbeError('probe URL unreachable through this path'),
      '路径无法访问当前探测 URL',
    );
    expect(en.pathProbeError('timeout'), 'Probe timed out');
    expect(
      zh.pathProbeSampleStatus(
        recordSamples: false,
        samplesRecorded: false,
        sampleCount: 0,
      ),
      '启动时的候选出口探测未写入样本；点“探测路径”会写入样本并更新缓存。',
    );
    expect(
      zh.pathProbeSampleStatus(
        recordSamples: true,
        samplesRecorded: false,
        sampleCount: 2,
        sampleError: 'metric store unavailable',
      ),
      '未写入样本: 路径探测未完成。导出诊断可查看原始原因。',
    );
    expect(
      zh.bridgeError('probe URL must be http or https and include a host'),
      '探测 URL 必须是包含主机名的 http 或 https 地址。',
    );
  });

  testWidgets('NetPilot mock bridge probes paths after VPN starts', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    MockBridge.setProbeResult(
      secondError: '{"message":"An error occurred in the delay test"}',
    );

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();
    await openAdvancedDiagnostics(tester);
    await revealDiagnostics(
      tester,
      find.widgetWithText(TextField, '探测 URL'),
    );
    await tester.enterText(
      find.widgetWithText(TextField, '探测 URL'),
      'https://example.com/generate_204',
    );
    await tester.tap(find.text('探测路径'));
    await tester.pumpAndSettle();

    expect(find.text('路径诊断'), findsOneWidget);
    expect(find.text('https://example.com/generate_204'), findsWidgets);
    expect(find.text('已写入样本: 2'), findsOneWidget);
    expect(find.text('路径学习已更新，将用于后续新连接'), findsOneWidget);
    expect(find.text('路径学习没有产生新的排序'), findsNothing);
    expect(find.text('路径来源: 运行策略'), findsOneWidget);
    expect(find.textContaining('runtime_policy'), findsNothing);
    expect(find.text('DIRECT'), findsWidgets);
    expect(find.text('12 ms'), findsOneWidget);
    expect(find.text('路径无法访问当前探测 URL'), findsOneWidget);
    expect(find.textContaining('{"message"'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '导出诊断'), findsWidgets);
    expect(find.text('实时连接'), findsWidgets);
    final metrics = find.widgetWithText(ExpansionTile, '采样与选路设置');
    await revealDiagnostics(tester, metrics);
    await tester.tap(metrics);
    await tester.pumpAndSettle();
    expect(find.text('自动学习'), findsOneWidget);
    expect(find.text('路径学习记录'), findsWidgets);
    expect(find.text('路径降级所需失败次数'), findsWidgets);
    expect(find.text('探测超时'), findsWidgets);
    expect(find.text('需核对记录'), findsWidgets);
    expect(find.text('blocked.example.invalid'), findsWidgets);
    expect(
      find.textContaining('不等同于确定失败'),
      findsWidgets,
    );
    expect(find.text('最近样本'), findsWidgets);
    expect(find.text('精确域名 blocked.example.invalid'), findsOneWidget);
    expect(find.textContaining('2.0 KB'), findsWidgets);

    final observationTitle = find.descendant(
      of: find.byWidgetPredicate(
        (widget) =>
            widget is Semantics &&
            (widget.properties.identifier ?? '')
                .startsWith('$runtimeObservationResultSemanticsIdentifier.'),
      ),
      matching: find.text('blocked.example.invalid'),
    );
    await revealDiagnostics(tester, observationTitle);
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
    final createRuleButton = find.descendant(
      of: observationDetails,
      matching: find.widgetWithText(OutlinedButton, '生成规则'),
    );
    await revealDiagnostics(tester, createRuleButton);
    expect(createRuleButton.hitTestable(), findsOneWidget);
    await tester.tap(createRuleButton);
    await tester.pumpAndSettle();
    expect(find.text('确认生成规则'), findsOneWidget);
    await tester.enterText(
      find.widgetWithText(TextField, '精确域名'),
      'fixed.example.invalid',
    );
    await tester.tap(find.widgetWithText(FilledButton, '添加规则'));
    await tester.pumpAndSettle();
    await openAdvancedRules(tester);

    expect(find.text('期望状态码'), findsNothing);
    expect(find.text('精确域名 fixed.example.invalid'), findsOneWidget);
    expect(
      find.textContaining(
        '手动顺序 · 7 天 · AUTO, SELECT, demo-ss-1, demo-vmess-1, DIRECT',
      ),
      findsOneWidget,
    );

    await openAdvancedDiagnostics(tester);
    await tester.tap(find.text('探测路径'));
    await tester.pumpAndSettle();
    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('generated_at='));
    expect(data, contains('path_probe_record_samples=true'));
    expect(data, contains('path_probe_expected=204'));
    expect(
      data,
      contains('path_probe_2_error=<redacted-free-text>'),
    );
    expect(data, isNot(contains('{"message"')));
    expect(data, contains('runtime_metric_sample_1_match='));
  });

  testWidgets('NetPilot explains diagnostics when route cache is unchanged', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    MockBridge.setProbeResult(cacheUpdated: false, reloadRequested: false);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();
    await openAdvancedDiagnostics(tester);
    await tester.tap(find.text('探测路径'));
    await tester.pumpAndSettle();

    expect(find.text('已写入样本: 2'), findsOneWidget);
    expect(find.text('路径学习没有产生新的排序'), findsOneWidget);
    expect(find.text('运行配置已更新，将用于后续新连接'), findsNothing);
  });

  testWidgets('NetPilot diagnostics keeps one-way targets searchable', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();
    await openAdvancedDiagnostics(tester);

    expect(find.text('诊断总览'), findsOneWidget);
    await expandDiagnosticOverviewDetails(tester);
    expect(find.text('运行状态'), findsOneWidget);
    expect(find.text('路径探测'), findsWidgets);
    expect(find.text('Cloudflare 204'), findsOneWidget);
    expect(find.text('百度'), findsOneWidget);
    expect(find.text('示例站点'), findsOneWidget);
    expect(find.text('需关注目标'), findsNothing);
    expect(find.text('blocked.example.invalid'), findsWidgets);

    final examplePreset = find.widgetWithText(ActionChip, '示例站点');
    await tester.ensureVisible(examplePreset);
    await tester.pumpAndSettle();
    await tester.tap(examplePreset.hitTestable());
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, '探测路径'));
    await tester.pumpAndSettle();

    expect(find.text('https://example.com'), findsWidgets);
    expect(find.text('期望状态码: 200-599'), findsOneWidget);

    final filter = find.widgetWithText(TextField, '筛选运行数据');
    await tester.ensureVisible(filter);
    await tester.pumpAndSettle();
    await tester.enterText(filter, 'blocked.example.invalid');
    await tester.pumpAndSettle();

    expect(find.text('访问记录摘要'), findsOneWidget);
    expect(find.text('目标：blocked.example.invalid'), findsOneWidget);
    expect(find.textContaining('仅发送数据也可能是正常行为'), findsWidgets);
    expect(find.text('需关注目标'), findsNothing);
  });

  testWidgets('NetPilot skips periodic runtime refresh while backgrounded', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();
    await openAdvancedDiagnostics(tester);

    final beforePaused = MockBridge.runtimeConfigCallCount;
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    await tester.pump();
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    await tester.pump();
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    await tester.pump();
    await tester.pump(const Duration(seconds: 6));

    expect(MockBridge.runtimeConfigCallCount, beforePaused);

    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    await tester.pump();
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    await tester.pump();
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpAndSettle();

    expect(MockBridge.runtimeConfigCallCount, greaterThan(beforePaused));
  });

  testWidgets('NetPilot filters runtime observations and samples', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();
    await openAdvancedDiagnostics(tester);

    final filterField = find.widgetWithText(TextField, '筛选运行数据');
    await tester.ensureVisible(filterField);
    await tester.pumpAndSettle();

    expect(find.text('筛选结果：1 条观察，1 条样本'), findsOneWidget);
    expect(find.text('blocked.example.invalid'), findsWidgets);
    expect(find.text('ok.example.invalid'), findsNothing);

    await tester.enterText(filterField, 'ok.example.invalid');
    await tester.pumpAndSettle();

    expect(find.text('筛选结果：0 条观察，0 条样本'), findsOneWidget);
    expect(find.text('ok.example.invalid'), findsWidgets);
    expect(find.text('blocked.example.invalid'), findsNothing);

    await tester.tap(find.widgetWithText(ChoiceChip, '样本'));
    await tester.pumpAndSettle();

    expect(find.text('筛选结果：0 条观察，0 条样本'), findsOneWidget);
    expect(find.text('精确域名 ok.example.invalid'), findsNothing);

    await tester.tap(find.widgetWithText(ChoiceChip, '活跃'));
    await tester.pumpAndSettle();

    expect(find.text('筛选结果：0 条观察，0 条样本'), findsOneWidget);
    expect(find.textContaining('状态: 传输中'), findsNothing);

    await tester.tap(find.byTooltip('清除筛选'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(ChoiceChip, '待核对'));
    await tester.pumpAndSettle();

    expect(find.text('筛选结果：0 条观察，0 条样本'), findsOneWidget);
    expect(find.text('blocked.example.invalid'), findsNothing);
    expect(find.text('ok.example.invalid'), findsNothing);

    await tester.ensureVisible(find.byTooltip('清除诊断数据'));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('清除诊断数据'));
    await tester.pumpAndSettle();

    expect(find.text('清除诊断数据'), findsWidgets);
    expect(find.textContaining('配置名称 ·'), findsOneWidget);
    expect(find.textContaining('将清除当前配置的连接记录、最近样本'), findsOneWidget);

    await tester.tap(find.widgetWithText(FilledButton, '清除诊断数据'));
    await tester.pumpAndSettle();

    expect(find.text('本次连接暂无记录。打开目标应用后刷新。'), findsOneWidget);
    expect(find.text('blocked.example.invalid'), findsNothing);
  });

  testWidgets('NetPilot starts VPN from diagnostics before probing', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await openAdvancedDiagnostics(tester);

    expect(find.text('路径诊断'), findsOneWidget);
    expect(find.text('启动 VPN 后可用'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '连接'), findsOneWidget);

    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();

    expect(find.text('启动 VPN 后可用'), findsNothing);
    expect(find.widgetWithText(FilledButton, '探测路径'), findsOneWidget);
  });

  testWidgets('NetPilot applies direct/proxy fallback policy preset', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await openAdvancedPolicy(tester);

    expect(find.text('快速设置候选顺序'), findsOneWidget);
    expect(find.text('域名后缀'), findsNothing);
    await tester.tap(
      find.widgetWithText(OutlinedButton, '直连优先 · TCP 建连失败尝试代理'),
    );
    await tester.pumpAndSettle();

    expect(find.text('手动顺序'), findsWidgets);
    expect(find.text('缓存有效期'), findsWidgets);
    expect(find.text('7 天'), findsWidgets);
    await tester.tap(find.text('7 天').first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('1 天').last);
    await tester.pumpAndSettle();
    expect(find.text('1 天'), findsWidgets);

    expect(find.text('专家参数'), findsOneWidget);
    expect(find.text('路径降级所需失败次数'), findsNothing);
    await tester.tap(find.text('专家参数'));
    await tester.pumpAndSettle();
    expect(find.text('路径降级所需失败次数'), findsOneWidget);
    expect(find.text('2 次'), findsWidgets);
    await tester.tap(find.text('2 次').first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('3 次').last);
    await tester.pumpAndSettle();
    expect(find.text('3 次'), findsWidgets);

    expect(find.text('探测超时'), findsOneWidget);
    expect(find.text('5 秒'), findsWidgets);
    await tester.tap(find.text('5 秒').first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('10 秒').last);
    await tester.pumpAndSettle();
    expect(find.text('10 秒'), findsWidgets);

    expect(find.text('带宽采样门槛'), findsOneWidget);
    expect(find.text('512 KB'), findsWidgets);
    await tester.tap(find.text('512 KB').first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('2 MB').last);
    await tester.pumpAndSettle();
    expect(find.text('2 MB'), findsWidgets);

    expect(find.widgetWithText(ActionChip, 'DIRECT'), findsNothing);
    expect(find.widgetWithText(ActionChip, 'AUTO'), findsNothing);
    expect(find.widgetWithText(ActionChip, 'SELECT'), findsOneWidget);

    expect(find.text('1. DIRECT'), findsWidgets);
    expect(find.text('2. AUTO'), findsWidgets);

    await tester.tap(find.byTooltip('DIRECT 的路径操作').first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('下移').last);
    await tester.pumpAndSettle();

    expect(find.text('1. AUTO'), findsOneWidget);
    expect(find.text('2. DIRECT'), findsOneWidget);

    await tester.tap(find.byTooltip('DIRECT 的路径操作').first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('移除路径').last);
    await tester.pumpAndSettle();
    expect(find.text('1. AUTO'), findsOneWidget);
    expect(find.text('2. DIRECT'), findsNothing);

    await tester.tap(find.byTooltip('AUTO 的路径操作').first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('移除路径').last);
    await tester.pumpAndSettle();
    expect(find.text('请至少保留一条全局候选路径。'), findsOneWidget);
    expect(find.text('1. AUTO'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '连接'), findsOneWidget);

    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();

    expect(find.widgetWithText(FilledButton, '路径诊断'), findsNothing);
    await openAdvancedDiagnostics(tester);
    expect(find.text('路径诊断'), findsOneWidget);
  });

  testWidgets('NetPilot can disable runtime override', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await openAdvancedPolicy(tester);

    final overrideSwitch = find.widgetWithText(
      SwitchListTile,
      '根据网络质量自动排序',
    );
    expect(overrideSwitch, findsOneWidget);
    expect(tester.widget<SwitchListTile>(overrideSwitch).value, isTrue);

    await tester.tap(find.text('生效层级'));
    await tester.pumpAndSettle();

    await tester.tap(overrideSwitch);
    await tester.pumpAndSettle();

    expect(tester.widget<SwitchListTile>(overrideSwitch).value, isFalse);
    expect(find.text('1. 固定路径规则 · 未生成'), findsOneWidget);
    expect(find.text('2. 候选路径规则 · 未生成'), findsOneWidget);
    expect(find.text('3. 静态规则 · 启用'), findsOneWidget);
    expect(find.text('4. 规则匹配后的选路方案 · 启用'), findsOneWidget);
    expect(find.textContaining('2. 路径学习记录 ·'), findsNothing);

    await openAdvancedDiagnostics(tester);
    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('runtime_policy_enabled=false'));
  });

  testWidgets(
      'NetPilot updates runtime policy without claiming artifact reload', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await tester.tap(find.widgetWithText(FilledButton, '连接'));
    await tester.pumpAndSettle();
    await openAdvancedPolicy(tester);

    await tester.tap(
      find.widgetWithText(OutlinedButton, '直连优先 · TCP 建连失败尝试代理'),
    );
    await tester.pumpAndSettle();

    // RuntimeConfig is now a pure Core snapshot. The UI must not infer a
    // platform reload outcome until control.v1 exposes one explicitly.
    expect(find.text('运行配置已更新，将用于后续新连接'), findsNothing);

    await openAdvancedDiagnostics(tester);
    await exportFullDiagnostics(tester);

    final data = MockBridge.lastExportedDiagnosticsText;
    expect(data, contains('runtime_strategy=manual_order'));
    expect(data, contains('runtime_apply_state=applied'));
    expect(data, contains('runtime_apply_target_core_state_version='));
    expect(data, contains('runtime_apply_applied_core_state_version='));
  });

  testWidgets(
    'NetPilot reloads running VPN after imported rules toggle changes',
    (WidgetTester tester) async {
      tester.view.physicalSize = const Size(1080, 2600);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);

      await tester.pumpWidget(NetPilotApp(bridge: bridge));
      await tester.pumpAndSettle();

      await pickProfileFile(tester);
      await tester.tap(find.widgetWithText(FilledButton, '连接'));
      await tester.pumpAndSettle();
      await openAdvancedPolicy(tester);

      final importedRulesSwitch = find.widgetWithText(
        SwitchListTile,
        '允许 NetPilot 参与选路',
      );
      expect(importedRulesSwitch, findsOneWidget);
      expect(tester.widget<SwitchListTile>(importedRulesSwitch).value, isTrue);

      await tester.tap(importedRulesSwitch);
      await tester.pumpAndSettle();

      expect(tester.widget<SwitchListTile>(importedRulesSwitch).value, isFalse);
      expect(find.text('运行配置已更新，将用于后续新连接'), findsOneWidget);
      expect(find.textContaining('当前仅执行导入 YAML'), findsOneWidget);

      await openHome(tester);
      expect(find.text('自动选路：已关闭，仅执行导入 YAML'), findsNothing);
      expect(find.text('介入范围：关闭，仅执行导入 YAML'), findsNothing);
      final ordinaryRouting = find.byKey(const Key('home-ordinary-routing'));
      expect(ordinaryRouting, findsNothing);
      await tester.tap(find.widgetWithText(TextButton, '暂按原配置'));
      await tester.pumpAndSettle();
      await revealHome(tester, ordinaryRouting);
      expect(
          find.descendant(of: ordinaryRouting, matching: find.text('自动换线已暂停')),
          findsOneWidget);

      // Both shortcuts should lead to settings and leave the switch off.
      for (final entry in [
        find.byKey(const Key('live-connections-enable-adaptive')),
        ordinaryRouting,
      ]) {
        await revealHome(tester, entry);
        await tester.tap(entry);
        await tester.pumpAndSettle();
        expect(find.byType(EnhancementGrantsPage), findsNothing);
        expect(find.text('开启智能选路'), findsOneWidget);
        await openHome(tester);
      }

      await exportFullDiagnostics(tester);

      final data = MockBridge.lastExportedDiagnosticsText;
      expect(data, contains('smart_routing=false'));
      expect(data, contains('smart_routing_authority=host_preferences'));
      expect(data, contains('effective_rule_layer_4_status=disabled'));
      expect(data, contains('runtime_apply_state=applied'));
      expect(data, contains('applied_artifact_smart_routing=false'));
    },
  );

  testWidgets('NetPilot localizes rule match kind labels', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await openAdvancedRules(tester);
    await openNewRuleEditor(tester);

    expect(find.text('域名后缀'), findsWidgets);

    await tester.tap(find.byTooltip('取消'));
    await tester.pumpAndSettle();

    await switchToEnglish(tester);
    await openAdvancedRules(tester);
    await tester.tap(find.text('New rule'));
    await tester.pumpAndSettle();

    expect(find.text('Reorder by network quality'), findsNothing);
    expect(find.text('Domain suffix'), findsWidgets);
    expect(find.text('Domain keyword'), findsNothing);
  });

  testWidgets('NetPilot clears one decision cache entry', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await openAdvancedRules(tester);
    final details =
        find.bySemanticsIdentifier('netpilot.rules.effective_layers');
    await tester.ensureVisible(details);
    await tester.tap(details);
    await tester.pumpAndSettle();

    expect(find.text('精确域名 cached.example.invalid'), findsOneWidget);
    expect(find.textContaining('2. 路径学习记录 ·'), findsNothing);
    expect(find.text('DOMAIN cached.example.invalid'), findsNothing);
    expect(find.text('选择路径'), findsOneWidget);
    expect(find.text('DIRECT'), findsWidgets);
    expect(find.text('选择原因'), findsOneWidget);
    expect(find.text('模拟缓存'), findsOneWidget);
    expect(find.text('来源'), findsOneWidget);
    expect(find.text('运行时样本'), findsOneWidget);
    expect(find.text('样本数'), findsOneWidget);
    expect(find.text('3'), findsOneWidget);
    expect(find.text('最近样本'), findsOneWidget);
    expect(find.text('成功率'), findsOneWidget);
    expect(find.text('置信度'), findsOneWidget);
    expect(find.text('75%'), findsAtLeastNWidgets(2));
    expect(find.text('延迟'), findsOneWidget);
    expect(find.text('48 ms'), findsOneWidget);
    expect(find.text('吞吐量'), findsOneWidget);
    expect(find.text('12.0 Mbps'), findsOneWidget);
    expect(find.text('有效期'), findsOneWidget);
    expect(find.textContaining('mock cache'), findsNothing);
    expect(find.byTooltip('清除此学习记录'), findsOneWidget);

    await tester.tap(find.byTooltip('清除此学习记录'));
    await tester.pumpAndSettle();

    expect(find.text('精确域名 cached.example.invalid'), findsNothing);
    expect(find.textContaining('2. 路径学习记录 ·'), findsNothing);
  });

  testWidgets('NetPilot confirms before clearing all decision cache', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await openAdvancedRules(tester);
    final details =
        find.bySemanticsIdentifier('netpilot.rules.effective_layers');
    await tester.ensureVisible(details);
    await tester.tap(details);
    await tester.pumpAndSettle();

    expect(find.text('精确域名 cached.example.invalid'), findsOneWidget);

    await tester.tap(find.widgetWithText(OutlinedButton, '清除学习记录'));
    await tester.pumpAndSettle();

    expect(find.text('清除全部学习记录'), findsWidgets);
    expect(find.text('清除全部路径学习记录和相关运行样本后，NetPilot 会重新了解当前网络。'), findsOneWidget);

    await tester.tap(find.widgetWithText(TextButton, '取消'));
    await tester.pumpAndSettle();

    expect(find.text('精确域名 cached.example.invalid'), findsOneWidget);

    await tester.tap(find.widgetWithText(OutlinedButton, '清除学习记录'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, '清除全部学习记录'));
    await tester.pumpAndSettle();

    expect(find.text('精确域名 cached.example.invalid'), findsNothing);
    expect(find.textContaining('2. 路径学习记录 ·'), findsNothing);
  });

  testWidgets('NetPilot validates runtime rule form', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 3000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await openAdvancedRules(tester);
    await openNewRuleEditor(tester);

    await tester.tap(find.widgetWithText(FilledButton, '添加规则'));
    await tester.pumpAndSettle();

    expect(find.text('请填写这条规则的匹配内容。'), findsOneWidget);

    await tester.enterText(
      find.widgetWithText(TextField, '域名后缀'),
      'example.com',
    );
    await tester.pumpAndSettle();

    expect(find.text('请填写这条规则的匹配内容。'), findsNothing);

    final candidatePaths =
        find.byKey(const PageStorageKey('rule-editor-paths'));
    await tester.ensureVisible(candidatePaths);
    await tester.tap(candidatePaths);
    await tester.pumpAndSettle();
    for (final label in [
      'DIRECT',
      'AUTO',
      'SELECT',
      'demo-ss-1',
      'demo-vmess-1',
    ]) {
      final actions = find.byTooltip('$label 的路径操作').last;
      await tester.ensureVisible(actions);
      await tester.tap(actions);
      await tester.pumpAndSettle();
      await tester.tap(find.text('移除路径').last);
      await tester.pumpAndSettle();
    }

    await tester.tap(find.widgetWithText(FilledButton, '添加规则'));
    await tester.pumpAndSettle();

    expect(find.text('请至少为这条规则选择一条候选路径。'), findsOneWidget);
    expect(find.text('域名后缀 example.com'), findsNothing);
  });

  testWidgets('NetPilot mock bridge adds and deletes a runtime rule', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await openAdvancedRules(tester);
    await openNewRuleEditor(tester);
    await tester.enterText(
      find.widgetWithText(TextField, '域名后缀'),
      'example.com',
    );
    final ruleOptions = find.text('选择偏好与记忆时间');
    await tester.ensureVisible(ruleOptions);
    await tester.tap(ruleOptions);
    await tester.pumpAndSettle();
    final ruleCacheTtl = find.widgetWithText(ConnectionChoiceField<int>, '7 天');
    expect(ruleCacheTtl, findsOneWidget);
    await tester.ensureVisible(ruleCacheTtl);
    await tester.pumpAndSettle();
    await tester.tap(ruleCacheTtl);
    await tester.pumpAndSettle();
    await tester.tap(find.text('1 小时').last);
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, '添加规则'));
    await tester.pumpAndSettle();

    expect(find.text('域名后缀 example.com'), findsOneWidget);
    expect(find.textContaining('启用 · 均衡 · 1 小时'), findsOneWidget);
    expect(find.text('DOMAIN-SUFFIX example.com'), findsNothing);
    expect(find.byTooltip('编辑规则'), findsOneWidget);
    expect(find.byTooltip('删除规则'), findsOneWidget);

    await tester.tap(find.byTooltip('编辑规则'));
    await tester.pumpAndSettle();

    expect(find.text('编辑规则'), findsWidgets);
    await tester.enterText(
      find.widgetWithText(TextField, '域名后缀').last,
      'edited.example.com',
    );
    final editSubmit = find.widgetWithText(FilledButton, '保存规则');
    await tester.ensureVisible(editSubmit);
    await tester.tap(editSubmit);
    await tester.pumpAndSettle();

    expect(find.text('域名后缀 edited.example.com'), findsOneWidget);
    expect(find.text('域名后缀 example.com'), findsNothing);
    expect(find.textContaining('启用 · 均衡 · 1 小时'), findsOneWidget);
    expect(find.byTooltip('停用规则'), findsOneWidget);
    expect(find.byTooltip('编辑规则'), findsOneWidget);
    expect(find.byTooltip('删除规则'), findsOneWidget);

    await tester.tap(find.byTooltip('停用规则'));
    await tester.pumpAndSettle();

    expect(find.textContaining('关闭 · 均衡 · 1 小时'), findsOneWidget);
    expect(find.byTooltip('启用规则'), findsOneWidget);

    await tester.tap(find.byTooltip('启用规则'));
    await tester.pumpAndSettle();

    expect(find.textContaining('启用 · 均衡 · 1 小时'), findsOneWidget);
    expect(find.byTooltip('停用规则'), findsOneWidget);

    await tester.tap(find.byTooltip('删除规则'));
    await tester.pumpAndSettle();

    expect(find.text('删除规则'), findsWidgets);
    expect(
      find.text('删除 域名后缀 edited.example.com 后，这条 NetPilot 动态规则将不再参与路径选择。'),
      findsOneWidget,
    );

    await tester.tap(find.widgetWithText(TextButton, '取消'));
    await tester.pumpAndSettle();

    expect(find.text('域名后缀 edited.example.com'), findsOneWidget);

    await tester.tap(find.byTooltip('删除规则'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, '删除规则'));
    await tester.pumpAndSettle();

    expect(find.text('域名后缀 edited.example.com'), findsNothing);
  });

  testWidgets('NetPilot mock bridge saves a fixed-path runtime rule', (
    WidgetTester tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();

    await pickProfileFile(tester);
    await openAdvancedRules(tester);
    await openNewRuleEditor(tester);
    await tester.enterText(
      find.widgetWithText(TextField, '域名后缀'),
      'fixed.example.com',
    );
    await tester.tap(find.widgetWithText(ChoiceChip, '固定线路'));
    await tester.pumpAndSettle();

    expect(find.text('规则策略'), findsNothing);
    expect(find.text('缓存有效期'), findsNothing);

    await tester.tap(find.widgetWithText(FilledButton, '添加规则'));
    await tester.pumpAndSettle();

    expect(find.text('域名后缀 fixed.example.com'), findsOneWidget);
    expect(find.textContaining('启用 · 固定路径: DIRECT'), findsOneWidget);

    await tester.tap(find.byTooltip('删除规则'));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, '删除规则'));
    await tester.pumpAndSettle();

    expect(find.text('域名后缀 fixed.example.com'), findsNothing);
  });
}

class _EnglishPreferencesControlClient extends NetPilotControlV1ClientPortStub {
  int hostSnapshotLoads = 0;
  int legacyPreferencesLoads = 0;
  int legacyHostCommandLists = 0;

  HostStateVersionView get _hostStateVersion => HostStateVersionView(
        lineage: 'h1:11111111111111111111111111111111',
        generation: 1,
      );

  @override
  Future<HostSnapshotView> getHostSnapshot() async {
    hostSnapshotLoads += 1;
    final tunnel = tunnelStatusFixture(
      hostStateVersion: _hostStateVersion,
    );
    return HostSnapshotView(
      durable: HostDurableSnapshotView(
        hostStateVersion: _hostStateVersion,
        preferences: const UiPreferencesView(
          language: 'en',
          smartRouting: true,
          generation: 1,
        ),
        tunnelLifecycle: tunnel.lifecycle,
        nonterminalPublicCommands: const [],
        dedupeFloorUnixMs: 1,
        capturedUnixMs: 1,
      ),
      runtime: tunnel.runtime,
    );
  }

  @override
  Future<HostCommandRecoveryPage> listHostCommands({
    List<common.MutationState> states = const [],
    int pageSize = 64,
    String pageToken = '',
  }) async {
    legacyHostCommandLists += 1;
    return HostCommandRecoveryPage(
      commands: const [],
      nextPageToken: '',
      dedupeFloorUnixMs: 1,
      snapshotVersion: HostStateVersionView(
        lineage: 'h1:11111111111111111111111111111111',
        generation: 1,
      ),
      snapshotUnixMs: 1,
    );
  }

  @override
  Future<UiPreferencesView> loadUiPreferences() async {
    legacyPreferencesLoads += 1;
    return const UiPreferencesView(
      language: 'en',
      smartRouting: true,
      generation: 1,
    );
  }

  @override
  Future<NotificationPermissionView> getNotificationPermissionStatus() async {
    return NotificationPermissionView(
      granted: true,
      required: true,
      requested: false,
    );
  }

  @override
  Future<TunnelStatusView> getTunnelStatus() async {
    return tunnelStatusFixture(
      hostStateVersion: HostStateVersionView(
        lineage: 'h1:11111111111111111111111111111111',
        generation: 1,
      ),
    );
  }

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    return ProfileListView(
      activeProfileId: '',
      profiles: const [],
      stateVersion: CoreStateVersionView(
        lineage: 's1:11111111111111111111111111111111',
        generation: 1,
      ),
    );
  }

  @override
  Future<NetPilotMutationRecoveryPage> listRecoverableMutations({
    String pageToken = '',
  }) async {
    return NetPilotMutationRecoveryPage(
      mutations: const [],
      nextPageToken: '',
      dedupeFloorUnixMs: 1,
      snapshotVersion: CoreStateVersionView(
        lineage: 's1:11111111111111111111111111111111',
        generation: 1,
      ),
      snapshotUnixMs: 1,
    );
  }
}

class _HangingDiagnosticsExportControlClient
    extends MockNetPilotControlV1Client {
  _HangingDiagnosticsExportControlClient({required this.onExport})
      : super(hostBinding: testControlV1HostBinding());

  final void Function() onExport;

  @override
  Future<ExportDiagnosticsResultView> exportDiagnostics(
    String text, {
    required String fileName,
  }) {
    onExport();
    return Future<ExportDiagnosticsResultView>.delayed(
      const Duration(days: 1),
    );
  }
}

class _DelayedPendingStartBridge extends NetPilotBridge {
  _DelayedPendingStartBridge({
    required this.releaseStartResult,
    this.failLateStart = false,
  }) : super(
          controlV1Client: testMockControlV1Client(),
          inlineProfileSourceName: 'test-inline',
        );

  final Future<void> releaseStartResult;
  final bool failLateStart;
  final Completer<void> startDurablyPending = Completer<void>();
  int stopCalls = 0;

  @override
  Future<TunnelStatusView> startTunnel({
    required String profileId,
    required bool smartRouting,
    String? expectedRoutingPolicySha256,
  }) async {
    final status = await super.startTunnel(
      profileId: profileId,
      smartRouting: smartRouting,
      expectedRoutingPolicySha256: expectedRoutingPolicySha256,
    );
    if (!startDurablyPending.isCompleted) {
      startDurablyPending.complete();
    }
    await releaseStartResult;
    if (failLateStart) {
      throw StateError('superseded start completed late');
    }
    return status;
  }

  @override
  Future<TunnelStatusView> stopTunnel({
    TunnelStopReasonView reason = TunnelStopReasonView.user,
    TunnelSessionCursorView? expectedSessionCursor,
  }) {
    stopCalls += 1;
    return super.stopTunnel(
      reason: reason,
      expectedSessionCursor: expectedSessionCursor,
    );
  }
}

class _TimeoutRecoveryRaceBridge extends NetPilotBridge {
  _TimeoutRecoveryRaceBridge()
      : super(
          controlV1Client: testMockControlV1Client(),
          inlineProfileSourceName: 'test-inline',
        );

  final Completer<void> recoveryReadStarted = Completer<void>();
  final Completer<void> _recoveryReadGate = Completer<void>();
  TunnelStatusView _status = TunnelStatusView.stopped();
  TunnelStatusView? _staleStartingStatus;
  bool _recoveryReadPending = false;
  bool _recoveryReadClaimed = false;
  int stopTunnelCalls = 0;

  void releaseRecoveryRead() {
    if (!_recoveryReadGate.isCompleted) {
      _recoveryReadGate.complete();
    }
  }

  @override
  Future<TunnelStatusView> tunnelStatus() async {
    if (_recoveryReadPending && !_recoveryReadClaimed) {
      _recoveryReadClaimed = true;
      if (!recoveryReadStarted.isCompleted) {
        recoveryReadStarted.complete();
      }
      await _recoveryReadGate.future;
      return _staleStartingStatus!;
    }
    return _status;
  }

  @override
  Future<TunnelStatusView> startTunnel({
    required String profileId,
    required bool smartRouting,
    String? expectedRoutingPolicySha256,
  }) async {
    _status = MockBridge.startTunnelSnapshot(profileId);
    _staleStartingStatus = _status;
    return _status;
  }

  @override
  Future<TunnelStatusView> stopTunnel({
    TunnelStopReasonView reason = TunnelStopReasonView.user,
    TunnelSessionCursorView? expectedSessionCursor,
  }) async {
    stopTunnelCalls += 1;
    if (reason == TunnelStopReasonView.startTimeout && !_recoveryReadPending) {
      _recoveryReadPending = true;
      throw StateError('synthetic timeout Stop failure');
    }
    MockBridge.setTunnelStatus(state: TunnelLifecycleStateView.stopped);
    _status = MockBridge.tunnelStatusSnapshot;
    return _status;
  }
}

class _DelayedStartMetadataBridge extends NetPilotBridge {
  _DelayedStartMetadataBridge({required this.releaseMetadata})
      : super(
          controlV1Client: testMockControlV1Client(),
          inlineProfileSourceName: 'test-inline',
        );

  final Future<void> releaseMetadata;
  final Completer<void> metadataRequested = Completer<void>();
  bool _startAccepted = false;

  @override
  Future<TunnelStatusView> startTunnel({
    required String profileId,
    required bool smartRouting,
    String? expectedRoutingPolicySha256,
  }) async {
    final status = await super.startTunnel(
      profileId: profileId,
      smartRouting: smartRouting,
      expectedRoutingPolicySha256: expectedRoutingPolicySha256,
    );
    _startAccepted = true;
    return status;
  }

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    if (_startAccepted) {
      if (!metadataRequested.isCompleted) {
        metadataRequested.complete();
      }
      await releaseMetadata;
    }
    return super.listProfiles(minimumStateVersion: minimumStateVersion);
  }
}

final class _ProfileFileReadFailureClient extends MockNetPilotControlV1Client {
  _ProfileFileReadFailureClient()
      : super(hostBinding: testControlV1HostBinding());

  @override
  Future<PickedProfileView?> pickProfileFile() async =>
      throw const NetPilotControlV1Exception(
        'content://private-provider/secret',
        code: common.ErrorCode.ERROR_CODE_UNAVAILABLE,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        activityRequestBrokerCode: 'PROFILE_FILE_READ_FAILED',
      );
}

final class _ScopeHost extends MockNetPilotControlV1Client {
  _ScopeHost() : super(hostBinding: testControlV1HostBinding());
  @override
  late final _SavedAppScope dailyUse =
      _SavedAppScope(() async => (await listProfiles()).stateVersion);
}

final class _SavedAppScope extends Fake implements DailyUseClientPort {
  _SavedAppScope(this.version);
  final Future<CoreStateVersionView> Function() version;
  var scope = AppVpnScopeView(
      mode: 'all', packages: [], configurationRevision: 'initial');
  var reads = 0;

  @override
  Future<AppVpnScopeView> appVpnScope(String profileId) async {
    reads++;
    return scope;
  }

  @override
  Future<List<InstalledAppView>> installedApps() async =>
      const [InstalledAppView(packageName: 'test.reader', label: 'Reader')];

  @override
  Future<RuntimeMutationCommit> updateAppVpnScope(
      String profileId, AppVpnScopeView selection,
      {NetPilotMutationHandle? resumeHandle}) async {
    scope = selection;
    return RuntimeMutationCommit(
        profileId: profileId,
        stateVersion: await version(),
        handle: NetPilotMutationHandle(common.MutationRef()));
  }
}

final class _HubPolicyClient extends _WidgetRoutingPolicyClient {
  final _grants = _HubGrants();
  final _intents = CacheIntentStore();

  @override
  _HubGrants get enhancementGrants => _grants;
  @override
  CacheIntentStore get targetOperationIntentClient => _intents;

  @override
  Future<RuntimeConfigView> getRuntimeConfig(String profileId,
          {required int observationLimit,
          required int metricSampleLimit,
          required int changeHistoryLimit}) async =>
      (await super.getRuntimeConfig(profileId,
              observationLimit: observationLimit,
              metricSampleLimit: metricSampleLimit,
              changeHistoryLimit: changeHistoryLimit))
          .copyWith(configurationRevision: grant_fixture.h());
}

final class _HubGrants extends grant_fixture.Grants {
  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId) async {
    final response = await super.read(profileId);
    for (final slot in response.slots) {
      slot.record
        ..origin = 'explicit_review_confirm'
        ..source.profileId = profileId
        ..source.configurationRevision = response.configurationRevision
        ..permissions.hedge = true;
    }
    return response;
  }
}

final class _WidgetRoutingPolicyClient extends MockNetPilotControlV1Client {
  _WidgetRoutingPolicyClient() : super(hostBinding: testControlV1HostBinding());

  final Map<String, String> _profileHashes = {};
  final Map<String, RoutingPolicyBundleView> _routingPolicies = {};
  var _policySequence = 32;

  @override
  Future<ProfileMutationCommit> saveProfile(
    String content, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final commit = await super.saveProfile(
      content,
      sourceName: sourceName,
      profileId: profileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
      resumeHandle: resumeHandle,
    );
    final listed = await super.listProfiles();
    final summary = listed.profiles.firstWhere(
      (profile) => profile.id == commit.profileId,
    );
    _profileHashes[commit.profileId] = summary.contentSha256;
    if (profileId == null) {
      final runtime = await super.getRuntimeConfig(
        commit.profileId,
        observationLimit: 1,
        metricSampleLimit: 1,
        changeHistoryLimit: 1,
      );
      final policy = runtime.runtimePolicy.copyWith(strategy: 'balanced');
      _routingPolicies[commit.profileId] = _bundle(
        profileId: commit.profileId,
        profileHash: summary.contentSha256,
        policy: policy,
        ref: const BuiltInPolicyRefView(
          id: 'smart-balanced-v1',
          version: 1,
        ),
      );
    }
    return commit;
  }

  @override
  Future<RuntimeConfigView> getRuntimeConfig(
    String profileId, {
    required int observationLimit,
    required int metricSampleLimit,
    required int changeHistoryLimit,
  }) async {
    final runtime = await super.getRuntimeConfig(
      profileId,
      observationLimit: observationLimit,
      metricSampleLimit: metricSampleLimit,
      changeHistoryLimit: changeHistoryLimit,
    );
    var routing = _routingPolicies[profileId];
    if (routing == null) {
      final listed = await super.listProfiles();
      final summary = listed.profiles.firstWhere(
        (profile) => profile.id == profileId,
      );
      _profileHashes[profileId] = summary.contentSha256;
      final policy = runtime.runtimePolicy.copyWith(strategy: 'balanced');
      routing = _bundle(
        profileId: profileId,
        profileHash: summary.contentSha256,
        policy: policy,
        ref: const BuiltInPolicyRefView(
          id: 'smart-balanced-v1',
          version: 1,
        ),
      );
      _routingPolicies[profileId] = routing;
    }
    return runtime.copyWith(
      runtimePolicy: routing.runtimePolicy,
      routingPolicy: routing,
    );
  }

  @override
  Future<BuiltInPolicyCatalogView> listBuiltInPolicies(
    String profileId, {
    required String expectedProfileContentSha256,
    CoreStateVersionView? minimumStateVersion,
  }) async {
    final runtime = await getRuntimeConfig(
      profileId,
      observationLimit: 1,
      metricSampleLimit: 1,
      changeHistoryLimit: 1,
    );
    if (_profileHashes[profileId] != expectedProfileContentSha256 ||
        minimumStateVersion != null &&
            !runtime.stateVersion.covers(minimumStateVersion)) {
      throw StateError('widget policy catalog owner is stale');
    }
    final definitions = [
      ('smart-balanced-v1', 'balanced'),
      ('low-latency-v1', 'latency_first'),
      ('stable-v1', 'sticky'),
    ];
    return BuiltInPolicyCatalogView(
      profileId: profileId,
      profileContentSha256: expectedProfileContentSha256,
      stateVersion: runtime.stateVersion,
      catalogSha256:
          'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
      policies: [
        for (var index = 0; index < definitions.length; index += 1)
          BuiltInPolicyResolutionView(
            ref: BuiltInPolicyRefView(
              id: definitions[index].$1,
              version: 1,
            ),
            displayNameKey: 'policy.${definitions[index].$1}.name',
            descriptionKey: 'policy.${definitions[index].$1}.description',
            iconKey: definitions[index].$1,
            displayOrder: index + 1,
            compatibility: RoutingPolicyCompatibilityView.applicable,
            resolved: _bundle(
              profileId: profileId,
              profileHash: expectedProfileContentSha256,
              policy: runtime.runtimePolicy.copyWith(
                strategy: definitions[index].$2,
              ),
              ref: BuiltInPolicyRefView(
                id: definitions[index].$1,
                version: 1,
              ),
            ),
            issues: const [],
            requiresProxyPathSelection: false,
          ),
      ],
    );
  }

  @override
  Future<RuntimeMutationCommit> selectBuiltInPolicy(
    String profileId,
    BuiltInPolicyRefView ref, {
    required String expectedProfileContentSha256,
    required String expectedCurrentPolicySha256,
    PathRefView? selectedProxyPath,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final current = await getRuntimeConfig(
      profileId,
      observationLimit: 1,
      metricSampleLimit: 1,
      changeHistoryLimit: 1,
    );
    final routing = current.routingPolicy;
    if (routing == null ||
        routing.policySha256 != expectedCurrentPolicySha256 ||
        routing.resolvedProfileContentSha256 != expectedProfileContentSha256 ||
        selectedProxyPath != null) {
      throw StateError('widget built-in policy owner is stale');
    }
    final strategy = switch (ref.id) {
      'smart-balanced-v1' => 'balanced',
      'low-latency-v1' => 'latency_first',
      'stable-v1' => 'sticky',
      _ => throw StateError('widget built-in policy is unavailable'),
    };
    final policy = current.runtimePolicy.copyWith(strategy: strategy);
    final commit = await super.upsertRuntimePolicy(
      profileId,
      policy,
      resumeHandle: resumeHandle,
    );
    _routingPolicies[profileId] = _bundle(
      profileId: profileId,
      profileHash: expectedProfileContentSha256,
      policy: policy,
      ref: ref,
    );
    return commit;
  }

  RoutingPolicyBundleView _bundle({
    required String profileId,
    required String profileHash,
    required RuntimePolicyView policy,
    required BuiltInPolicyRefView ref,
  }) {
    final sequence = _policySequence++;
    return RoutingPolicyBundleView(
      profileId: profileId,
      mode: RoutingPolicyModeView.builtIn,
      builtIn: ref,
      runtimePolicy: policy,
      dynamicRulesEnabled: true,
      policySha256: 'sha256:${sequence.toRadixString(16).padLeft(64, '0')}',
      resolvedProfileContentSha256: profileHash,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      issues: const [],
      migrationState: RoutingPolicyMigrationStateView.adopted,
    );
  }
}

// Explicitly seeded continuous-monitor evidence for diagnostic presentation tests.
// Export itself must leave default monitoring disabled.
void seedDiagnosticMonitorSample({required int timeMs}) {
  MockBridge.recordUiHeartbeat(
    clientTimeMs: timeMs,
    sessionId: 'explicit-diagnostic-monitor',
    sequence: 1,
    tabIndex: 4,
    busy: false,
    busyPhase: '',
    runtimeRefreshInProgress: false,
    startupSelfTestInProgress: false,
    exportDiagnosticsInProgress: false,
    lifecycle: UiLifecycleStateView.resumed,
    tunnelState: TunnelLifecycleStateView.running,
    eventLoopLagMs: 0,
    maxEventLoopLagMs: 0,
    frameCount: 0,
    frameSlowCount: 0,
    frameFrozenCount: 0,
    frameMaxBuildMs: 0,
    frameMaxRasterMs: 0,
    frameMaxTotalMs: 0,
    frameLastSlowAt: 0,
    inputPointerDownCount: 0,
    inputPointerUpCount: 0,
    inputPointerCancelCount: 0,
    inputLastPointerDownAt: 0,
    inputLastPointerUpAt: 0,
    inputLastPointerCancelAt: 0,
    inputLastPointerAt: 0,
    inputLastPointerKind: null,
  );
}
