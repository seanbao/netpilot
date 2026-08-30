import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/experience_components.dart';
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
    this.smartRouting = true,
    this.advanced = false,
    this.onReviewMigration,
  });

  final RuntimeConfigView? runtimeConfig;
  final TunnelStatusView tunnelStatus;
  final bool busy;
  final bool smartRouting;
  final bool advanced;
  final VoidCallback? onReviewMigration;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final presentation = adaptiveRoutingPresentation(
      config: runtimeConfig,
      tunnelStatus: tunnelStatus,
      dynamicRulesEnabled: smartRouting,
    );
    final title = adaptiveRoutingConclusionTitle(t, presentation.conclusion);
    final body = adaptiveRoutingConclusionBody(t, presentation.conclusion);
    final migration = presentation.migration;
    return Semantics(
      identifier: adaptiveRoutingStatusSemanticsIdentifier,
      container: true,
      label: '${t.adaptiveRouting}，$title，$body',
      child: ExperienceSection(
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  ExperienceIconTile(
                    _conclusionIcon(presentation.conclusion),
                    tone: switch (presentation.conclusion) {
                      AdaptiveRoutingConclusion.optimized =>
                        ExperienceTone.positive,
                      AdaptiveRoutingConclusion.unavailable ||
                      AdaptiveRoutingConclusion.noEligiblePath ||
                      AdaptiveRoutingConclusion.retainedPlan =>
                        ExperienceTone.caution,
                      AdaptiveRoutingConclusion.disabled =>
                        ExperienceTone.neutral,
                      _ => ExperienceTone.action,
                    },
                    size: 36,
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          title,
                          style: Theme.of(context).textTheme.titleSmall,
                        ),
                        const SizedBox(height: 3),
                        Text(
                          body,
                          style:
                              Theme.of(context).textTheme.bodyMedium?.copyWith(
                                    color: Theme.of(context)
                                        .colorScheme
                                        .onSurfaceVariant,
                                  ),
                        ),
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
                      borderRadius:
                          BorderRadius.circular(NetPilotRadii.control),
                    ),
                    child: Padding(
                      padding: const EdgeInsets.all(NetPilotSpacing.md),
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
                _RoutingEvent(presentation: presentation),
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
        AdaptiveRoutingConclusion.disabled => Icons.route_outlined,
        AdaptiveRoutingConclusion.unavailable => Icons.sync_problem,
        AdaptiveRoutingConclusion.inactive => Icons.route_outlined,
        AdaptiveRoutingConclusion.learning => Icons.insights_rounded,
        AdaptiveRoutingConclusion.optimized => Icons.auto_awesome,
        AdaptiveRoutingConclusion.usingAvailablePath => Icons.alt_route,
        AdaptiveRoutingConclusion.noEligiblePath => Icons.signal_wifi_bad,
        AdaptiveRoutingConclusion.retainedPlan => Icons.history,
        AdaptiveRoutingConclusion.ruleRouting => Icons.alt_route,
      };
}

class _RoutingEvent extends StatelessWidget {
  const _RoutingEvent({required this.presentation});
  final AdaptiveRoutingPresentation presentation;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final plan = presentation.routePlan;
    final outcome = presentation.lastOutcome;
    // Same-generation matching is essential: an outcome has no separate
    // Profile identity and cannot authorize a cross-profile historical claim.
    final matched = presentation.desiredMatchesInstalled &&
        plan?.installed == true &&
        outcome != null &&
        outcome.generation == plan!.generation;
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Text(t.routingLatestEvent, style: Theme.of(context).textTheme.titleSmall),
      const SizedBox(height: 8),
      if (!matched)
        Text(t.routingEventUnavailable)
      else ...[
        Text(t.routingEventPaths(
            outcome.recommendedAdapter, outcome.winnerAdapter)),
        Text(t.routingEventAttempts(
            outcome.failedCandidateCount, outcome.hedged)),
        ExpansionTile(
            tilePadding: EdgeInsets.zero,
            title: Text(t.routingEventTrace),
            children: [
              Align(
                  alignment: Alignment.centerLeft,
                  child: SelectableText([
                    '${t.observedAt}: ${DateTime.fromMillisecondsSinceEpoch(outcome.observedUnixMs).toLocal()}',
                    '${t.profile}: ${plan.profileId}',
                    '${t.policy}: ${plan.canonicalPolicySha256}',
                    '${t.routePlanGeneration}: ${outcome.generation}',
                  ].join('\n'))),
            ]),
      ],
      Text(t.routingEventBoundary,
          style: Theme.of(context).textTheme.bodySmall),
    ]);
  }
}

class _AdaptiveRoutingDetails extends StatelessWidget {
  const _AdaptiveRoutingDetails({required this.presentation});

  final AdaptiveRoutingPresentation presentation;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    if (presentation.conclusion == AdaptiveRoutingConclusion.disabled) {
      return Align(
        alignment: Alignment.centerLeft,
        child: Text(t.adaptiveRoutingDisabledBody),
      );
    }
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
                value: switch (policy.adaptiveScope) {
                  AdaptiveRoutingScopeView.fallbackOnly => t.fallbackOnlyScope,
                  AdaptiveRoutingScopeView.selectedRules =>
                    t.selectedRulesScope,
                  AdaptiveRoutingScopeView.allRules =>
                    t.isZh ? '全部普通规则' : 'All ordinary rules',
                },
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
        else if (plan!.defaultEntryAbsent)
          Wrap(spacing: 8, runSpacing: 8, children: [
            _DetailChip(
                value: t.isZh ? '按目标选择路径' : 'Choose a path per destination'),
            _DetailChip(
                label: t.isZh ? '原出口方案' : 'Baseline plans',
                value: '${plan.templateCount}'),
            _DetailChip(
                label: t.isZh ? '目标方案' : 'Destination plans',
                value: '${plan.targetPlanCount}'),
            _DetailChip(
                label: t.validUntil, value: _timeLabel(plan.validUntilUnixMs)),
          ])
        else
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              _DetailChip(
                label: t.primaryPath,
                value: _pathLabel(t, plan.primary),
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
          t.isZh ? '单一路径（原规则或固定规则）' : 'Single path (profile or fixed rule)',
        AdaptiveRouteConstraintClassView.adaptive =>
          t.isZh ? '候选规则允许的路径' : 'Paths allowed by a candidate rule',
        AdaptiveRouteConstraintClassView.fallback => t.isZh
            ? '最后 MATCH 兜底或未匹配流量'
            : 'Final MATCH fallback or unmatched traffic',
        null => '—',
      };

  String _reasonLabel(AppStrings t, AdaptiveRoutePlanReasonView? value) =>
      switch (value) {
        AdaptiveRoutePlanReasonView.fixedPath => t.isZh ? '固定路径' : 'Fixed path',
        AdaptiveRoutePlanReasonView.onlyEligiblePath => t.isZh
            ? '唯一符合当前选择条件的路径'
            : 'Only path eligible under current constraints',
        AdaptiveRoutePlanReasonView.highestWeightedScore =>
          t.isZh ? '当前证据评分最高' : 'Highest score from current evidence',
        AdaptiveRoutePlanReasonView.preferenceTieBreak =>
          t.isZh ? '评分相同时按偏好顺序选择' : 'Preference order broke a score tie',
        AdaptiveRoutePlanReasonView.previousPlanHysteresis => t.isZh
            ? '保留上一方案，避免频繁切换'
            : 'Kept the previous plan to avoid frequent switching',
        AdaptiveRoutePlanReasonView.targetTransferPreferred => t.isZh
            ? '根据这个目标的持续传输表现选择路径'
            : 'Selected using sustained transfer observations for this target',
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
