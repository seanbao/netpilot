import 'package:netpilot/app_strings.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/home/adaptive_routing_presentation.dart';

void main() {
  test(
      'permission wording preserves migration metadata without creating an installed plan',
      () {
    final migration = AdaptiveRoutingMigrationPreviewView(
      state: AdaptiveRoutingMigrationStateView.previewRequired,
      sourceModelVersion: 1,
      targetModelVersion: 2,
      targetBuiltIn:
          const BuiltInPolicyRefView(id: 'smart-balanced-v1', version: 2),
      currentCanonicalPolicySha256: _policyHash,
      targetCanonicalPolicySha256: _otherHash,
      behaviorEquivalent: true,
    );
    final result = adaptiveRoutingPresentation(
      config: _runtimeConfig().copyWith(adaptiveRoutingMigration: migration),
      tunnelStatus: _status(TunnelLifecycleStateView.stopped),
      nowUnixMs: 1000,
    );
    expect(result.conclusion, AdaptiveRoutingConclusion.inactive);
    expect(result.migration, same(migration));
    expect(result.migrationPreviewRequired, isTrue);
    expect(result.desiredMatchesInstalled, isFalse);
    expect(
        adaptiveRoutingRouteSummary(const AppStrings(AppLanguage.zh), result),
        isNull);
  });
  test(
      'static scope copy does not infer authorization from enabled switches or rule counts',
      () {
    for (final language in AppLanguage.values) {
      final t = AppStrings(language);
      for (final counts in [(0, 0), (3, 9)]) {
        final body =
            t.routingInterventionHomeSummary(true, counts.$1, counts.$2);
        expect(
            t.isZh ? body : body.toLowerCase(),
            contains(t.isZh
                ? '原配置规则默认决定出口'
                : 'original profile rules control routing by default'));
        expect(
            body,
            contains(t.isZh
                ? '仅限已明确授权'
                : 'limited to explicitly authorized scopes'));
        expect(
            body,
            isNot(contains(
                'other traffic starts with original rules and adapts per destination')));
      }
      expect(
          t.smartRoutingBody,
          contains(t.isZh
              ? '开启选路不等于授权'
              : 'Turning routing on does not grant authorization'));
      expect(t.netpilotOverrideBody,
          contains(t.isZh ? '不会授权主动探测' : 'does not authorize active probes'));
      expect(t.routingInterventionHomeSummary(false, 3, 9),
          t.isZh ? '关闭，仅执行导入 YAML' : 'Off; imported YAML only');
    }
  });
  test(
      'transport comparison explains subsequent routing without claiming completed download improvement',
      () {
    final result = adaptiveRoutingPresentation(
      config: _runtimeConfig(),
      nowUnixMs: 1000,
      tunnelStatus: _status(TunnelLifecycleStateView.running,
          monitor: RuntimeMonitorStatusView(
            connectionState: RuntimeMonitorConnectionStateView.connected,
            adaptiveRoutePlanRefreshState:
                AdaptiveRoutePlanRefreshStateView.ready,
            adaptiveRoutePlan: _routePlan(
                reason: AdaptiveRoutePlanReasonView.targetTransferPreferred),
          )),
    );
    final summary =
        adaptiveRoutingRouteSummary(const AppStrings(AppLanguage.zh), result)!;
    expect(summary.reasonLine, contains('后续连接'));
    expect(summary.reasonLine, isNot(contains('已提速')));
    expect(result.lastOutcome, isNull);
  });
  test('catalog-only readiness does not infer permission or target adaptation',
      () {
    final route = AdaptiveRoutePlanStatusView(
        installed: true,
        defaultEntryAbsent: true,
        profileId: 'profile-a',
        profileContentSha256: _profileHash,
        canonicalPolicySha256: _policyHash,
        networkContextId: 'network:opaque',
        generation: 9,
        planCount: 2,
        droppedPlanCount: 0,
        validUntilUnixMs: 10000,
        catalogIdentitySha256: 'sha256:${'c' * 64}',
        templateCount: 2,
        targetPlanCount: 0,
        overlayPlanCount: 0,
        enforcementMode: AdaptiveRouteEnforcementModeView.enforce);
    final result = adaptiveRoutingPresentation(
        config: _runtimeConfig(),
        nowUnixMs: 1000,
        tunnelStatus: _status(TunnelLifecycleStateView.running,
            monitor: RuntimeMonitorStatusView(
                connectionState: RuntimeMonitorConnectionStateView.connected,
                adaptiveRoutePlanRefreshState:
                    AdaptiveRoutePlanRefreshStateView.ready,
                adaptiveRoutePlan: route)));
    expect(result.conclusion, AdaptiveRoutingConclusion.ruleRouting);
    expect(result.lastOutcome, isNull);
    expect(result.routePlan!.primary, isNull);
    for (final language in AppLanguage.values) {
      final t = AppStrings(language);
      final summary = adaptiveRoutingRouteSummary(t, result)!;
      expect(
          summary.routeLine,
          t.isZh
              ? '默认出口由原配置规则决定'
              : 'Original profile rules determine the default route');
      expect(summary.routeLine, isNot(contains('DIRECT')));
      expect(
          summary.reasonLine,
          contains(
              t.isZh ? '仅限已明确授权' : 'limited to explicitly authorized scopes'));
      expect(
          adaptiveRoutingConclusionBody(t, result.conclusion),
          contains(
              t.isZh ? '仅限已明确授权' : 'limited to explicitly authorized scopes'));
    }
  });
  test(
      'absent global entry preserves correlated actual outlet without inferring permission',
      () {
    final result = adaptiveRoutingPresentation(
      config: _runtimeConfig(),
      nowUnixMs: 1000,
      tunnelStatus: _status(TunnelLifecycleStateView.running,
          monitor: RuntimeMonitorStatusView(
            connectionState: RuntimeMonitorConnectionStateView.connected,
            adaptiveRoutePlanRefreshState:
                AdaptiveRoutePlanRefreshStateView.ready,
            adaptiveRoutePlan: AdaptiveRoutePlanStatusView(
              installed: true,
              defaultEntryAbsent: true,
              profileId: 'profile-a',
              profileContentSha256: _profileHash,
              canonicalPolicySha256: _policyHash,
              networkContextId: 'network:opaque',
              generation: 9,
              planCount: 3,
              droppedPlanCount: 0,
              validUntilUnixMs: 10000,
              catalogIdentitySha256: 'sha256:${'c' * 64}',
              templateCount: 3,
              targetPlanCount: 0,
              overlayPlanCount: 0,
              enforcementMode: AdaptiveRouteEnforcementModeView.enforce,
            ),
            adaptiveRoutePlanOutcome: AdaptiveRoutePlanOutcomeView(
              generation: 9,
              recommendedAdapter: 'AUTO',
              winnerAdapter: 'DIRECT',
              failedCandidateCount: 1,
              hedged: false,
              observedUnixMs: 900,
            ),
          )),
    );
    expect(result.conclusion, AdaptiveRoutingConclusion.usingAvailablePath);
    for (final language in AppLanguage.values) {
      final summary =
          adaptiveRoutingRouteSummary(AppStrings(language), result)!;
      expect(
          summary.reasonLine,
          language == AppLanguage.zh
              ? '最近一次新连接实际出口：直连'
              : 'Latest new connection actually used Direct');
      expect(summary.reasonLine, isNot(contains('authorized')));
    }
  });
  test(
      'inactive and insufficient evidence explain permission boundaries without current adaptation claims',
      () {
    for (final language in AppLanguage.values) {
      for (final conclusion in [
        AdaptiveRoutingConclusion.inactive,
        AdaptiveRoutingConclusion.learning
      ]) {
        final body =
            adaptiveRoutingConclusionBody(AppStrings(language), conclusion);
        expect(
            body, contains(language == AppLanguage.zh ? '授权' : 'authorized'));
        expect(body, isNot(contains('Candidate order is used first')));
      }
    }
  });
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
  AdaptiveRoutePlanReasonView reason =
      AdaptiveRoutePlanReasonView.highestWeightedScore,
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
      reason: reason,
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
