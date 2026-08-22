import '../app_strings.dart';
import '../bridge/models.dart';

enum AdaptiveRoutingConclusion {
  disabled,
  unavailable,
  inactive,
  learning,
  optimized,
  usingAvailablePath,
  noEligiblePath,
  retainedPlan,
}

String adaptiveRoutingConclusionTitle(
  AppStrings t,
  AdaptiveRoutingConclusion conclusion,
) =>
    switch (conclusion) {
      AdaptiveRoutingConclusion.disabled => t.adaptiveRoutingDisabled,
      AdaptiveRoutingConclusion.unavailable => t.adaptiveRoutingUnavailable,
      AdaptiveRoutingConclusion.inactive => t.adaptiveRoutingInactive,
      AdaptiveRoutingConclusion.learning => t.adaptiveRoutingLearning,
      AdaptiveRoutingConclusion.optimized => t.adaptiveRoutingOptimized,
      AdaptiveRoutingConclusion.usingAvailablePath =>
        t.adaptiveRoutingUsingAvailablePath,
      AdaptiveRoutingConclusion.noEligiblePath =>
        t.adaptiveRoutingNoEligiblePath,
      AdaptiveRoutingConclusion.retainedPlan => t.adaptiveRoutingRetainedPlan,
    };

String adaptiveRoutingConclusionBody(
  AppStrings t,
  AdaptiveRoutingConclusion conclusion,
) =>
    switch (conclusion) {
      AdaptiveRoutingConclusion.disabled => t.adaptiveRoutingDisabledBody,
      AdaptiveRoutingConclusion.unavailable => t.adaptiveRoutingUnavailableBody,
      AdaptiveRoutingConclusion.inactive => t.adaptiveRoutingInactiveBody,
      AdaptiveRoutingConclusion.learning => t.adaptiveRoutingLearningBody,
      AdaptiveRoutingConclusion.optimized => t.adaptiveRoutingOptimizedBody,
      AdaptiveRoutingConclusion.usingAvailablePath =>
        t.adaptiveRoutingUsingAvailablePathBody,
      AdaptiveRoutingConclusion.noEligiblePath =>
        t.adaptiveRoutingNoEligiblePathBody,
      AdaptiveRoutingConclusion.retainedPlan =>
        t.adaptiveRoutingRetainedPlanBody,
    };

final class AdaptiveRoutingPresentation {
  const AdaptiveRoutingPresentation({
    required this.conclusion,
    required this.policy,
    required this.migration,
    required this.routePlan,
    required this.lastOutcome,
    required this.desiredMatchesInstalled,
  });

  final AdaptiveRoutingConclusion conclusion;
  final AdaptiveRoutingPolicySummaryView? policy;
  final AdaptiveRoutingMigrationPreviewView? migration;
  final AdaptiveRoutePlanStatusView? routePlan;
  final AdaptiveRoutePlanOutcomeView? lastOutcome;
  final bool desiredMatchesInstalled;

  bool get migrationPreviewRequired =>
      migration?.state == AdaptiveRoutingMigrationStateView.previewRequired;
}

final class AdaptiveRoutingRouteSummary {
  const AdaptiveRoutingRouteSummary({
    required this.routeLine,
    required this.reasonLine,
  });

  final String routeLine;
  final String reasonLine;
}

AdaptiveRoutingRouteSummary? adaptiveRoutingRouteSummary(
  AppStrings t,
  AdaptiveRoutingPresentation presentation,
) {
  final plan = presentation.routePlan;
  if (!presentation.desiredMatchesInstalled ||
      plan?.installed != true ||
      plan?.primary == null) {
    return null;
  }
  final retained =
      presentation.conclusion == AdaptiveRoutingConclusion.retainedPlan ||
          presentation.conclusion == AdaptiveRoutingConclusion.noEligiblePath;
  final primary = _ordinaryPathLabel(t, plan!.primary!);
  final secondary =
      plan.secondary == null ? null : _ordinaryPathLabel(t, plan.secondary!);
  final routeLine = retained
      ? t.retainedRouteSummary(primary, secondary)
      : t.newConnectionRouteSummary(primary, secondary);
  final outcome = presentation.lastOutcome;
  final reasonLine =
      outcome != null && outcome.winnerAdapter != outcome.recommendedAdapter
          ? t.recentFallbackRouteSummary(
              _ordinaryAdapterLabel(t, outcome.winnerAdapter),
            )
          : t.routeReasonSummary(_ordinaryRouteReason(t, plan.reason!));
  return AdaptiveRoutingRouteSummary(
    routeLine: routeLine,
    reasonLine: reasonLine,
  );
}

String _ordinaryPathLabel(AppStrings t, AdaptiveRoutePathView path) {
  if (path.type == 'direct') return t.directRoute;
  final name = path.name.trim();
  return name.isEmpty ? t.unknown : name;
}

String _ordinaryAdapterLabel(AppStrings t, String adapter) {
  final name = adapter.trim();
  return name.toUpperCase() == 'DIRECT' ? t.directRoute : name;
}

String _ordinaryRouteReason(
  AppStrings t,
  AdaptiveRoutePlanReasonView reason,
) =>
    switch (reason) {
      AdaptiveRoutePlanReasonView.fixedPath => t.routeReasonFixed,
      AdaptiveRoutePlanReasonView.onlyEligiblePath => t.routeReasonOnlyEligible,
      AdaptiveRoutePlanReasonView.highestWeightedScore =>
        t.routeReasonBestKnown,
      AdaptiveRoutePlanReasonView.preferenceTieBreak => t.routeReasonPreference,
      AdaptiveRoutePlanReasonView.previousPlanHysteresis =>
        t.routeReasonStablePrevious,
    };

AdaptiveRoutingPresentation adaptiveRoutingPresentation({
  required RuntimeConfigView? config,
  required TunnelStatusView tunnelStatus,
  bool dynamicRulesEnabled = true,
  int? nowUnixMs,
}) {
  final policy = config?.adaptiveRoutingPolicy;
  final migration = config?.adaptiveRoutingMigration;
  final monitor = tunnelStatus.runtime.monitor;
  final routePlan = monitor?.adaptiveRoutePlan;
  final outcome = monitor?.adaptiveRoutePlanOutcome;
  if (!dynamicRulesEnabled) {
    return AdaptiveRoutingPresentation(
      conclusion: AdaptiveRoutingConclusion.disabled,
      policy: policy,
      migration: migration,
      routePlan: routePlan,
      lastOutcome: outcome,
      desiredMatchesInstalled: false,
    );
  }
  if (policy == null) {
    return AdaptiveRoutingPresentation(
      conclusion: AdaptiveRoutingConclusion.unavailable,
      policy: null,
      migration: migration,
      routePlan: routePlan,
      lastOutcome: outcome,
      desiredMatchesInstalled: false,
    );
  }
  if (tunnelStatus.lifecycle.state != TunnelLifecycleStateView.running) {
    return AdaptiveRoutingPresentation(
      conclusion: AdaptiveRoutingConclusion.inactive,
      policy: policy,
      migration: migration,
      routePlan: routePlan,
      lastOutcome: outcome,
      desiredMatchesInstalled: false,
    );
  }
  final desiredProfileContent =
      config?.routingPolicy?.resolvedProfileContentSha256;
  final desiredMatchesInstalled = routePlan?.installed == true &&
      routePlan!.profileId == config?.profileId &&
      (desiredProfileContent == null ||
          routePlan.profileContentSha256 == desiredProfileContent) &&
      routePlan.canonicalPolicySha256 == policy.canonicalPolicySha256;
  if (monitor?.adaptiveRoutePlanRefreshState ==
      AdaptiveRoutePlanRefreshStateView.noEligiblePath) {
    return AdaptiveRoutingPresentation(
      conclusion: AdaptiveRoutingConclusion.noEligiblePath,
      policy: policy,
      migration: migration,
      routePlan: routePlan,
      lastOutcome: outcome,
      desiredMatchesInstalled: desiredMatchesInstalled,
    );
  }
  final now = nowUnixMs ?? DateTime.now().millisecondsSinceEpoch;
  final installedPlanIsCurrent = desiredMatchesInstalled &&
      routePlan.validUntilUnixMs != null &&
      routePlan.validUntilUnixMs! > now;
  if (monitor?.adaptiveRoutePlanRefreshState ==
          AdaptiveRoutePlanRefreshStateView.failed &&
      installedPlanIsCurrent) {
    return AdaptiveRoutingPresentation(
      conclusion: AdaptiveRoutingConclusion.retainedPlan,
      policy: policy,
      migration: migration,
      routePlan: routePlan,
      lastOutcome: outcome,
      desiredMatchesInstalled: true,
    );
  }
  if (!installedPlanIsCurrent) {
    return AdaptiveRoutingPresentation(
      conclusion: AdaptiveRoutingConclusion.learning,
      policy: policy,
      migration: migration,
      routePlan: routePlan,
      lastOutcome: outcome,
      desiredMatchesInstalled: desiredMatchesInstalled,
    );
  }
  final currentOutcome =
      outcome?.generation == routePlan.generation ? outcome : null;
  final usedFallback = currentOutcome != null &&
      (currentOutcome.failedCandidateCount > 0 ||
          currentOutcome.winnerAdapter != currentOutcome.recommendedAdapter);
  return AdaptiveRoutingPresentation(
    conclusion: usedFallback
        ? AdaptiveRoutingConclusion.usingAvailablePath
        : routePlan.confidenceBps == 0
            ? AdaptiveRoutingConclusion.learning
            : AdaptiveRoutingConclusion.optimized,
    policy: policy,
    migration: migration,
    routePlan: routePlan,
    lastOutcome: currentOutcome,
    desiredMatchesInstalled: true,
  );
}
