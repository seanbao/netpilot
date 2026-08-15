import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/models.dart';
import 'adaptive_routing_presentation.dart';

const adaptiveRoutingStatusSemanticsIdentifier = 'netpilot.routing.status';
const adaptiveRoutingMigrationSemanticsIdentifier =
    'netpilot.routing.migration';
const adaptiveRoutingDetailsSemanticsIdentifier = 'netpilot.routing.details';

class AdaptiveRoutingStatusCard extends StatelessWidget {
  const AdaptiveRoutingStatusCard({
    super.key,
    required this.runtimeConfig,
    required this.tunnelStatus,
    required this.busy,
    this.advanced = false,
    this.onReviewMigration,
  });

  final RuntimeConfigView? runtimeConfig;
  final TunnelStatusView tunnelStatus;
  final bool busy;
  final bool advanced;
  final VoidCallback? onReviewMigration;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final presentation = adaptiveRoutingPresentation(
      config: runtimeConfig,
      tunnelStatus: tunnelStatus,
    );
    final title = adaptiveRoutingConclusionTitle(t, presentation.conclusion);
    final body = adaptiveRoutingConclusionBody(t, presentation.conclusion);
    final migration = presentation.migration;
    return Semantics(
      identifier: adaptiveRoutingStatusSemanticsIdentifier,
      container: true,
      label: '${t.adaptiveRouting}，$title，$body',
      child: Card(
        margin: EdgeInsets.zero,
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Icon(_conclusionIcon(presentation.conclusion), size: 24),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          title,
                          style: Theme.of(context).textTheme.titleSmall,
                        ),
                        const SizedBox(height: 2),
                        Text(body),
                      ],
                    ),
                  ),
                ],
              ),
              if (presentation.migrationPreviewRequired &&
                  migration != null) ...[
                const SizedBox(height: 12),
                Semantics(
                  identifier: adaptiveRoutingMigrationSemanticsIdentifier,
                  container: true,
                  child: DecoratedBox(
                    decoration: BoxDecoration(
                      color: Theme.of(context)
                          .colorScheme
                          .secondaryContainer
                          .withValues(alpha: 0.55),
                      borderRadius: BorderRadius.circular(12),
                    ),
                    child: Padding(
                      padding: const EdgeInsets.all(12),
                      child: Wrap(
                        spacing: 12,
                        runSpacing: 8,
                        alignment: WrapAlignment.spaceBetween,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        children: [
                          ConstrainedBox(
                            constraints: const BoxConstraints(maxWidth: 480),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  t.routingModelUpgrade,
                                  style: Theme.of(context).textTheme.labelLarge,
                                ),
                                Text(
                                  t.routingModelVersion(
                                    migration.sourceModelVersion,
                                    migration.targetModelVersion,
                                  ),
                                ),
                              ],
                            ),
                          ),
                          OutlinedButton(
                            onPressed: busy || !migration.behaviorEquivalent
                                ? null
                                : onReviewMigration,
                            child: Text(t.reviewUpgrade),
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              ],
              if (advanced) ...[
                const Divider(height: 24),
                Semantics(
                  identifier: adaptiveRoutingDetailsSemanticsIdentifier,
                  container: true,
                  child: ExpansionTile(
                    tilePadding: EdgeInsets.zero,
                    childrenPadding: const EdgeInsets.only(bottom: 4),
                    leading: const Icon(Icons.info_outline),
                    title: Text(t.routingDetails),
                    subtitle: Text(t.routingDetailsBody),
                    children: [
                      _AdaptiveRoutingDetails(presentation: presentation),
                    ],
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }

  IconData _conclusionIcon(AdaptiveRoutingConclusion conclusion) =>
      switch (conclusion) {
        AdaptiveRoutingConclusion.unavailable => Icons.sync_problem,
        AdaptiveRoutingConclusion.inactive => Icons.route_outlined,
        AdaptiveRoutingConclusion.learning => Icons.radar,
        AdaptiveRoutingConclusion.optimized => Icons.auto_awesome,
        AdaptiveRoutingConclusion.usingAvailablePath => Icons.alt_route,
        AdaptiveRoutingConclusion.noEligiblePath => Icons.signal_wifi_bad,
        AdaptiveRoutingConclusion.retainedPlan => Icons.history,
      };
}

class _AdaptiveRoutingDetails extends StatelessWidget {
  const _AdaptiveRoutingDetails({required this.presentation});

  final AdaptiveRoutingPresentation presentation;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final policy = presentation.policy;
    final plan = presentation.routePlan;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(t.unifiedPolicyModel,
            style: Theme.of(context).textTheme.titleSmall),
        const SizedBox(height: 8),
        if (policy == null)
          Text(t.adaptiveRoutingUnavailableBody)
        else
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              _DetailChip(
                label: t.adaptiveScope,
                value: policy.adaptiveScope ==
                        AdaptiveRoutingScopeView.fallbackOnly
                    ? t.fallbackOnlyScope
                    : t.selectedRulesScope,
              ),
              _DetailChip(
                label: t.routingExecution,
                value: policy.enforcementMode ==
                        AdaptiveRoutingEnforcementModeView.enforce
                    ? t.automaticEnforcement
                    : t.observeOnlyEnforcement,
              ),
              _DetailChip(
                value: t.allowedPathCount(policy.allowedPathCount),
              ),
              _DetailChip(
                value: policy.connectionFallbackEnabled
                    ? t.preconnectFallbackEnabled
                    : t.fixedSinglePath,
              ),
              if (presentation.migration case final migration?)
                _DetailChip(
                  label: t.policyModelState,
                  value: migration.state ==
                          AdaptiveRoutingMigrationStateView.previewRequired
                      ? t.policyModelPreview(
                          migration.sourceModelVersion,
                          migration.targetModelVersion,
                        )
                      : t.policyModelApplied(migration.targetModelVersion),
                ),
            ],
          ),
        const SizedBox(height: 16),
        Text(t.currentRoutePlan, style: Theme.of(context).textTheme.titleSmall),
        const SizedBox(height: 8),
        if (plan?.installed != true || !presentation.desiredMatchesInstalled)
          Text(t.adaptiveRoutingLearningBody)
        else
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              _DetailChip(
                label: t.primaryPath,
                value: _pathLabel(t, plan!.primary),
              ),
              _DetailChip(
                label: t.secondaryPath,
                value: plan.secondary == null
                    ? t.noSecondaryPath
                    : _pathLabel(t, plan.secondary),
              ),
              _DetailChip(
                label: t.routeConfidence,
                value:
                    '${((plan.confidenceBps ?? 0) / 100).toStringAsFixed(0)}%',
              ),
              _DetailChip(
                label: t.routePlanGeneration,
                value: '${plan.generation}',
              ),
              _DetailChip(
                label: t.networkContext,
                value: plan.networkContextId ?? '—',
              ),
              _DetailChip(
                label: t.validUntil,
                value: _timeLabel(plan.validUntilUnixMs),
              ),
              _DetailChip(
                label: t.routeConstraint,
                value: _constraintLabel(t, plan.constraintClass),
              ),
              _DetailChip(
                label: t.routeReason,
                value: _reasonLabel(t, plan.reason),
              ),
            ],
          ),
      ],
    );
  }

  String _pathLabel(AppStrings t, AdaptiveRoutePathView? path) {
    if (path == null) return '—';
    if (path.type == 'direct') return t.isZh ? '直连' : 'Direct';
    return path.name;
  }

  String _constraintLabel(
    AppStrings t,
    AdaptiveRouteConstraintClassView? value,
  ) =>
      switch (value) {
        AdaptiveRouteConstraintClassView.fixed =>
          t.isZh ? '按原配置或固定路径' : 'Profile or fixed path',
        AdaptiveRouteConstraintClassView.adaptive =>
          t.isZh ? '已选择规则' : 'Selected rule',
        AdaptiveRouteConstraintClassView.fallback =>
          t.isZh ? '最终兜底' : 'Final fallback',
        null => '—',
      };

  String _reasonLabel(AppStrings t, AdaptiveRoutePlanReasonView? value) =>
      switch (value) {
        AdaptiveRoutePlanReasonView.fixedPath => t.isZh ? '固定路径' : 'Fixed path',
        AdaptiveRoutePlanReasonView.onlyEligiblePath =>
          t.isZh ? '唯一可用路径' : 'Only eligible path',
        AdaptiveRoutePlanReasonView.highestWeightedScore =>
          t.isZh ? '综合表现更合适' : 'Best weighted evidence',
        AdaptiveRoutePlanReasonView.preferenceTieBreak =>
          t.isZh ? '偏好顺序' : 'Preference order',
        AdaptiveRoutePlanReasonView.previousPlanHysteresis =>
          t.isZh ? '保持稳定，避免频繁切换' : 'Stability hysteresis',
        null => '—',
      };

  String _timeLabel(int? value) {
    if (value == null || value <= 0) return '—';
    return DateTime.fromMillisecondsSinceEpoch(value)
        .toLocal()
        .toIso8601String()
        .replaceFirst('T', ' ')
        .split('.')
        .first;
  }
}

class _DetailChip extends StatelessWidget {
  const _DetailChip({this.label, required this.value});

  final String? label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final text = label == null
        ? value
        : context.t.isZh
            ? '$label：$value'
            : '$label: $value';
    return Semantics(
      label: text,
      child: ExcludeSemantics(
        child: Chip(label: Text(text)),
      ),
    );
  }
}
