import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/home/app_settings_sheet.dart';
import 'package:netpilot/home/simple_home_page.dart';
import 'package:netpilot/rules/routing_intervention_panel.dart';

void main() {
  testWidgets('single-theme first-run Home visual contract', (tester) async {
    _useReferencePhone(tester);
    await tester.pumpWidget(
      _productSurface(
        SimpleHomePage(
          profile: null,
          profiles: const [],
          runtimeConfig: null,
          policyCatalog: null,
          policyCatalogLoading: false,
          policyCatalogError: '',
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: null,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onSelectPolicy: (_) {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );
    await tester.pumpAndSettle();

    await expectLater(
      find.byKey(const ValueKey('simple-home-page')),
      matchesGoldenFile('goldens/product_home_first_run.png'),
    );
  });

  testWidgets('olive-lime running Home visual contract', (tester) async {
    _useReferencePhone(tester);
    await tester.pumpWidget(
      _productSurface(
        SimpleHomePage(
          profile: _runningVisualProfile,
          profiles: const [],
          runtimeConfig: _runningVisualRuntime,
          policyCatalog: null,
          policyCatalogLoading: false,
          policyCatalogError: '',
          tunnelStatus: _runningVisualStatus,
          notificationPermission: null,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onSelectPolicy: (_) {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );
    await tester.pumpAndSettle();

    await expectLater(
      find.byKey(const ValueKey('simple-home-page')),
      matchesGoldenFile('goldens/product_home_running.png'),
    );
  });

  testWidgets('single-theme Settings summary visual contract', (tester) async {
    _useReferencePhone(tester);
    await tester.pumpWidget(
      _productSurface(
        const AppSettingsSheet(
          appDiagnostics: HostApplicationDiagnosticsView(
            versionName: '0.1.1',
            versionCode: 2002,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    await expectLater(
      find.bySemanticsIdentifier(appSettingsSemanticsIdentifier),
      matchesGoldenFile('goldens/product_settings_summary.png'),
    );
  });

  testWidgets('routing intervention chain visual contract', (tester) async {
    _useRoutingReference(tester);
    await tester.pumpWidget(
      _productSurface(
        SingleChildScrollView(
          padding: const EdgeInsets.all(16),
          child: RoutingInterventionPanel(
            config: _routingRuntimeConfig(),
            smartRouting: true,
          ),
        ),
      ),
    );
    await tester.tap(find.text('How NetPilot works with YAML'));
    await tester.pumpAndSettle();

    await expectLater(
      find.bySemanticsIdentifier(
        runtimePolicyInterventionSemanticsIdentifier,
      ),
      matchesGoldenFile('goldens/product_routing_intervention.png'),
    );
  });
}

Widget _productSurface(
  Widget child, {
  AppLanguage language = AppLanguage.en,
}) {
  return AppStringsScope(
    language: language,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      theme: NetPilotTheme.data(),
      themeMode: ThemeMode.light,
      home: Scaffold(body: child),
    ),
  );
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
  sourceName: 'clash-meta-android.yaml',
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
