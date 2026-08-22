import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/home/adaptive_routing_status_card.dart';

void main() {
  for (final language in AppLanguage.values) {
    testWidgets(
        'routing event shows traceable attempt and excludes unmatched generation ${language.name}',
        (tester) async {
      final t = AppStrings(language);
      Widget app(int generation) => AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: SingleChildScrollView(
                      child: AdaptiveRoutingStatusCard(
            runtimeConfig: _runtimeConfig(migrationRequired: false),
            tunnelStatus: _runningStatus(
                outcome: AdaptiveRoutePlanOutcomeView(
                    generation: generation,
                    recommendedAdapter: 'AUTO',
                    winnerAdapter: 'DIRECT',
                    failedCandidateCount: 1,
                    hedged: true,
                    observedUnixMs: 1700000000000)),
            busy: false,
            advanced: true,
          )))));
      await tester.pumpWidget(app(9));
      expect(find.text(t.routingEventPaths('AUTO', 'DIRECT')), findsOneWidget);
      expect(find.text(t.routingEventAttempts(1, true)), findsOneWidget);
      expect(find.text(t.routingEventBoundary), findsOneWidget);
      expect(find.textContaining(_canonicalHash, findRichText: true),
          findsNothing);
      await tester.ensureVisible(find.text(t.routingEventTrace));
      await tester.tap(find.text(t.routingEventTrace));
      await tester.pumpAndSettle();
      expect(find.textContaining(_canonicalHash, findRichText: true),
          findsOneWidget);
      expect(
          find.textContaining('${t.routePlanGeneration}: 9',
              findRichText: true),
          findsOneWidget);
      await tester.pumpWidget(app(8));
      await tester.pumpAndSettle();
      expect(find.text(t.routingEventPaths('AUTO', 'DIRECT')), findsNothing);
      expect(find.text(t.routingEventUnavailable), findsOneWidget);
    });
  }

  testWidgets('ordinary routing conclusion and migration remain usable at 2x',
      (tester) async {
    tester.view.physicalSize = const Size(320, 640);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    var reviews = 0;

    await tester.pumpWidget(
      _app(
        MediaQuery(
          data: const MediaQueryData(textScaler: TextScaler.linear(2)),
          child: SingleChildScrollView(
            child: AdaptiveRoutingStatusCard(
              runtimeConfig: _runtimeConfig(migrationRequired: true),
              tunnelStatus: TunnelStatusView.stopped(),
              busy: false,
              onReviewMigration: () => reviews += 1,
            ),
          ),
        ),
      ),
    );

    expect(
      find.bySemanticsIdentifier(adaptiveRoutingStatusSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(adaptiveRoutingMigrationSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('连接后生成选路方案'), findsOneWidget);
    await tester.ensureVisible(find.text('查看升级'));
    await tester.tap(find.text('查看升级'));
    expect(reviews, 1);
    expect(tester.takeException(), isNull);
  });

  testWidgets('advanced RoutePlan details fit landscape and expose semantics',
      (tester) async {
    tester.view.physicalSize = const Size(800, 400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      _app(
        SingleChildScrollView(
          child: AdaptiveRoutingStatusCard(
            runtimeConfig: _runtimeConfig(migrationRequired: false),
            tunnelStatus: _runningStatus(),
            busy: false,
            advanced: true,
          ),
        ),
      ),
    );

    expect(
      find.bySemanticsIdentifier(adaptiveRoutingDetailsSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('选路详情'), findsOneWidget);
    expect(find.text('统一策略模型'), findsNothing);
    expect(find.textContaining('主路径：AUTO'), findsNothing);

    await tester.tap(find.text('选路详情'));
    await tester.pumpAndSettle();

    expect(find.text('统一策略模型'), findsOneWidget);
    expect(find.textContaining('主路径：AUTO'), findsOneWidget);
    expect(find.textContaining('备用路径：直连'), findsOneWidget);
    expect(find.textContaining('方案版本：9'), findsOneWidget);
    expect(find.textContaining('network:opaque'), findsNothing);
    expect(find.textContaining('模型状态：统一模型 v2 已应用'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('disabled master switch explains YAML-only execution',
      (tester) async {
    await tester.pumpWidget(
      _app(
        AdaptiveRoutingStatusCard(
          runtimeConfig: _runtimeConfig(migrationRequired: false),
          tunnelStatus: _runningStatus(),
          smartRouting: false,
          busy: false,
        ),
      ),
    );

    expect(find.text('已关闭，仅执行导入 YAML'), findsOneWidget);
    expect(
      find.textContaining('NetPilot 规则和自动选路方案不参与实际选路'),
      findsOneWidget,
    );
  });
}

Widget _app(Widget child) => AppStringsScope(
      language: AppLanguage.zh,
      onLanguageChanged: (_) {},
      child: MaterialApp(home: Scaffold(body: child)),
    );

RuntimeConfigView _runtimeConfig({required bool migrationRequired}) {
  final policy = RuntimePolicyView(
    enabled: true,
    candidatePaths: [
      PathRefView(type: 'direct', name: ''),
      PathRefView(type: 'proxy_group', name: 'AUTO'),
    ],
    strategy: 'balanced',
    logLevel: 'error',
    cacheTtlSeconds: 604800,
    suspectThreshold: 2,
    probeTimeoutMs: 5000,
    probeExpected: 'auto',
    bandwidthBytes: 524288,
  );
  return RuntimeConfigView(
    profileId: 'profile-a',
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 9,
    ),
    runtimePolicy: policy,
    routingPolicy: RoutingPolicyBundleView(
      profileId: 'profile-a',
      mode: RoutingPolicyModeView.builtIn,
      builtIn: BuiltInPolicyRefView(
        id: 'smart-balanced-v1',
        version: migrationRequired ? 1 : 2,
      ),
      runtimePolicy: policy,
      dynamicRulesEnabled: true,
      policySha256: _bundleHash,
      resolvedProfileContentSha256: _profileHash,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      issues: const [],
      migrationState: RoutingPolicyMigrationStateView.adopted,
    ),
    adaptiveRoutingPolicy: AdaptiveRoutingPolicySummaryView(
      schemaVersion: 1,
      canonicalPolicySha256: _canonicalHash,
      adaptiveScope: AdaptiveRoutingScopeView.fallbackOnly,
      enforcementMode: AdaptiveRoutingEnforcementModeView.enforce,
      optimizationEnabled: true,
      allowedPathCount: 2,
      directAllowed: true,
      proxyAllowed: true,
      connectionFallbackEnabled: true,
      maxParallelAttempts: 2,
    ),
    adaptiveRoutingMigration: AdaptiveRoutingMigrationPreviewView(
      state: migrationRequired
          ? AdaptiveRoutingMigrationStateView.previewRequired
          : AdaptiveRoutingMigrationStateView.applied,
      sourceModelVersion: migrationRequired ? 1 : 2,
      targetModelVersion: 2,
      targetBuiltIn: migrationRequired
          ? const BuiltInPolicyRefView(
              id: 'smart-balanced-v1',
              version: 2,
            )
          : null,
      currentCanonicalPolicySha256: _canonicalHash,
      targetCanonicalPolicySha256: _canonicalHash,
      behaviorEquivalent: true,
    ),
    availablePaths: policy.candidatePaths,
    ruleOverlays: const [],
    decisionCache: const [],
    observations: const [],
    observationTotal: 0,
    metricSamples: const [],
    metricSampleTotal: 0,
  );
}

TunnelStatusView _runningStatus({AdaptiveRoutePlanOutcomeView? outcome}) =>
    TunnelStatusView(
      lifecycle: const TunnelLifecycleView(
        state: TunnelLifecycleStateView.running,
        session: TunnelSessionIdentityView.absent(),
        artifactApply: TunnelArtifactApplyView.notRequired(),
      ),
      runtime: TunnelRuntimeView(
        transition: const TunnelTransitionView(
          phase: TunnelTransitionPhaseView.idle,
        ),
        monitor: RuntimeMonitorStatusView(
          connectionState: RuntimeMonitorConnectionStateView.connected,
          adaptiveRoutePlanOutcome: outcome,
          adaptiveRoutePlanRefreshState:
              AdaptiveRoutePlanRefreshStateView.ready,
          adaptiveRoutePlan: AdaptiveRoutePlanStatusView(
            installed: true,
            profileId: 'profile-a',
            profileContentSha256: _profileHash,
            canonicalPolicySha256: _canonicalHash,
            networkContextId: 'network:opaque',
            generation: 9,
            planCount: 1,
            droppedPlanCount: 0,
            primary: const AdaptiveRoutePathView(
              type: 'proxy_group',
              name: 'AUTO',
            ),
            secondary: const AdaptiveRoutePathView(type: 'direct', name: ''),
            confidenceBps: 8000,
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

const _profileHash =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _bundleHash =
    'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
const _canonicalHash =
    'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc';
