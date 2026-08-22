import 'package:netpilot/app_strings.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/home/adaptive_routing_presentation.dart';

void main() {
  test('ordinary conclusion uses desired policy and exact installed plan', () {
    final config = _runtimeConfig();

    expect(
      adaptiveRoutingPresentation(
        config: config,
        tunnelStatus: _status(TunnelLifecycleStateView.stopped),
        nowUnixMs: 1000,
      ).conclusion,
      AdaptiveRoutingConclusion.inactive,
    );
    expect(
      adaptiveRoutingPresentation(
        config: config,
        tunnelStatus: _status(
          TunnelLifecycleStateView.running,
          monitor: const RuntimeMonitorStatusView(
            connectionState: RuntimeMonitorConnectionStateView.connected,
          ),
        ),
        nowUnixMs: 1000,
      ).conclusion,
      AdaptiveRoutingConclusion.learning,
    );

    final optimized = adaptiveRoutingPresentation(
      config: config,
      tunnelStatus: _status(
        TunnelLifecycleStateView.running,
        monitor: RuntimeMonitorStatusView(
          connectionState: RuntimeMonitorConnectionStateView.connected,
          adaptiveRoutePlanRefreshState:
              AdaptiveRoutePlanRefreshStateView.ready,
          adaptiveRoutePlan: _routePlan(),
        ),
      ),
      nowUnixMs: 1000,
    );
    expect(optimized.conclusion, AdaptiveRoutingConclusion.optimized);
    expect(optimized.desiredMatchesInstalled, isTrue);
    final summary = adaptiveRoutingRouteSummary(
      const AppStrings(AppLanguage.zh),
      optimized,
    );
    expect(summary?.routeLine, '新连接首选：AUTO · 备用：直连');
    expect(summary?.reasonLine, '选择原因：综合当前速度与可用性');
    final englishSummary = adaptiveRoutingRouteSummary(
      const AppStrings(AppLanguage.en),
      optimized,
    );
    expect(
      englishSummary?.routeLine,
      'New connections prefer AUTO · Backup: Direct',
    );
    expect(
      englishSummary?.reasonLine,
      'Selection reason: Best known balance of speed and availability',
    );
  });

  test('master switch off suppresses an otherwise installed RoutePlan', () {
    final disabled = adaptiveRoutingPresentation(
      config: _runtimeConfig(),
      tunnelStatus: _status(
        TunnelLifecycleStateView.running,
        monitor: RuntimeMonitorStatusView(
          connectionState: RuntimeMonitorConnectionStateView.connected,
          adaptiveRoutePlanRefreshState:
              AdaptiveRoutePlanRefreshStateView.ready,
          adaptiveRoutePlan: _routePlan(),
        ),
      ),
      dynamicRulesEnabled: false,
      nowUnixMs: 1000,
    );

    expect(disabled.conclusion, AdaptiveRoutingConclusion.disabled);
    expect(disabled.desiredMatchesInstalled, isFalse);
    expect(
      adaptiveRoutingRouteSummary(
        const AppStrings(AppLanguage.zh),
        disabled,
      ),
      isNull,
    );
  });

  test('fallback, no-path, refresh failure and stale owner stay distinct', () {
    final config = _runtimeConfig();
    final fallback = adaptiveRoutingPresentation(
      config: config,
      tunnelStatus: _status(
        TunnelLifecycleStateView.running,
        monitor: RuntimeMonitorStatusView(
          connectionState: RuntimeMonitorConnectionStateView.connected,
          adaptiveRoutePlanRefreshState:
              AdaptiveRoutePlanRefreshStateView.ready,
          adaptiveRoutePlan: _routePlan(),
          adaptiveRoutePlanOutcome: AdaptiveRoutePlanOutcomeView(
            generation: 9,
            recommendedAdapter: 'AUTO',
            winnerAdapter: 'DIRECT',
            failedCandidateCount: 1,
            hedged: true,
            observedUnixMs: 900,
          ),
        ),
      ),
      nowUnixMs: 1000,
    );
    expect(
      fallback.conclusion,
      AdaptiveRoutingConclusion.usingAvailablePath,
    );
    expect(
      adaptiveRoutingRouteSummary(
        const AppStrings(AppLanguage.zh),
        fallback,
      )?.reasonLine,
      '最近一次新连接：已改用 直连',
    );

    final noPath = adaptiveRoutingPresentation(
      config: config,
      tunnelStatus: _status(
        TunnelLifecycleStateView.running,
        monitor: RuntimeMonitorStatusView(
          connectionState: RuntimeMonitorConnectionStateView.connected,
          adaptiveRoutePlanRefreshState:
              AdaptiveRoutePlanRefreshStateView.noEligiblePath,
          adaptiveRoutePlan: _routePlan(),
        ),
      ),
      nowUnixMs: 1000,
    );
    expect(noPath.conclusion, AdaptiveRoutingConclusion.noEligiblePath);

    final retained = adaptiveRoutingPresentation(
      config: config,
      tunnelStatus: _status(
        TunnelLifecycleStateView.running,
        monitor: RuntimeMonitorStatusView(
          connectionState: RuntimeMonitorConnectionStateView.connected,
          adaptiveRoutePlanRefreshState:
              AdaptiveRoutePlanRefreshStateView.failed,
          adaptiveRoutePlan: _routePlan(),
        ),
      ),
      nowUnixMs: 1000,
    );
    expect(retained.conclusion, AdaptiveRoutingConclusion.retainedPlan);

    final staleOwner = adaptiveRoutingPresentation(
      config: config,
      tunnelStatus: _status(
        TunnelLifecycleStateView.running,
        monitor: RuntimeMonitorStatusView(
          connectionState: RuntimeMonitorConnectionStateView.connected,
          adaptiveRoutePlanRefreshState:
              AdaptiveRoutePlanRefreshStateView.ready,
          adaptiveRoutePlan: _routePlan(
            canonicalPolicySha256: _otherHash,
          ),
        ),
      ),
      nowUnixMs: 1000,
    );
    expect(staleOwner.conclusion, AdaptiveRoutingConclusion.learning);
    expect(staleOwner.desiredMatchesInstalled, isFalse);
    expect(
      adaptiveRoutingRouteSummary(
        const AppStrings(AppLanguage.zh),
        staleOwner,
      ),
      isNull,
    );
  });
}

RuntimeConfigView _runtimeConfig() => RuntimeConfigView(
      profileId: 'profile-a',
      stateVersion: CoreStateVersionView(
        lineage: 's1:11111111111111111111111111111111',
        generation: 9,
      ),
      runtimePolicy: RuntimePolicyView(
        enabled: true,
        candidatePaths: [PathRefView(type: 'direct', name: '')],
        strategy: 'balanced',
        logLevel: 'error',
        cacheTtlSeconds: 604800,
        suspectThreshold: 2,
        probeTimeoutMs: 5000,
        probeExpected: 'auto',
        bandwidthBytes: 524288,
      ),
      adaptiveRoutingPolicy: AdaptiveRoutingPolicySummaryView(
        schemaVersion: 1,
        canonicalPolicySha256: _policyHash,
        adaptiveScope: AdaptiveRoutingScopeView.fallbackOnly,
        enforcementMode: AdaptiveRoutingEnforcementModeView.enforce,
        optimizationEnabled: true,
        allowedPathCount: 2,
        directAllowed: true,
        proxyAllowed: true,
        connectionFallbackEnabled: true,
        maxParallelAttempts: 2,
      ),
      availablePaths: [PathRefView(type: 'direct', name: '')],
      ruleOverlays: const [],
      decisionCache: const [],
      observations: const [],
      observationTotal: 0,
      metricSamples: const [],
      metricSampleTotal: 0,
    );

AdaptiveRoutePlanStatusView _routePlan({
  String canonicalPolicySha256 = _policyHash,
}) =>
    AdaptiveRoutePlanStatusView(
      installed: true,
      profileId: 'profile-a',
      profileContentSha256: _profileHash,
      canonicalPolicySha256: canonicalPolicySha256,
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
      validUntilUnixMs: 10000,
      hedgeDelayMs: 350,
      eligibleCandidateCount: 2,
      constraintClass: AdaptiveRouteConstraintClassView.fallback,
      constraintSource: AdaptiveRouteConstraintSourceView.profileFallback,
      enforcementMode: AdaptiveRouteEnforcementModeView.enforce,
      reason: AdaptiveRoutePlanReasonView.highestWeightedScore,
    );

TunnelStatusView _status(
  TunnelLifecycleStateView lifecycle, {
  RuntimeMonitorStatusView? monitor,
}) =>
    TunnelStatusView(
      lifecycle: TunnelLifecycleView(
        state: lifecycle,
        session: const TunnelSessionIdentityView.absent(),
        artifactApply: const TunnelArtifactApplyView.notRequired(),
      ),
      runtime: TunnelRuntimeView(
        transition: const TunnelTransitionView(
          phase: TunnelTransitionPhaseView.idle,
        ),
        monitor: monitor,
      ),
    );

const _profileHash =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _policyHash =
    'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
const _otherHash =
    'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc';
