import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/value_formatters.dart';
import '../design/experience_components.dart';
import '../widgets/presentation.dart';
import 'runtime_change_actions.dart';

class RuleOverlayExplanationTile extends StatelessWidget {
  const RuleOverlayExplanationTile({
    required this.rule,
    required this.busy,
    required this.onEditRule,
    required this.onReviewRule,
    required this.onDeleteRule,
    super.key,
  });

  final RuleOverlayView rule;
  final bool busy;
  final ValueChanged<RuleOverlayDraft> onEditRule;
  final ValueChanged<RuleOverlayView> onReviewRule;
  final ValueChanged<RuleOverlayView> onDeleteRule;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final colors = Theme.of(context).colorScheme;
    final fixedPath = rule.fixedPath;
    final isFixed = fixedPath != null;
    final sourceLabel = isFixed
        ? t.pathSourceLabel('rule_overlay_fixed')
        : t.pathSourceLabel('rule_overlay');
    final candidateLabels = rule.candidatePaths
        .map((path) => path.label)
        .where((label) => label.isNotEmpty)
        .join(' -> ');
    final summaryCandidateLabels = rule.candidatePaths
        .map((path) => path.label)
        .where((label) => label.isNotEmpty)
        .join(', ');
    final summary = isFixed
        ? [
            rule.enabled ? t.enabled : t.disabled,
            '${t.fixedPath}: ${fixedPath.label}',
          ].join(' · ')
        : [
            rule.enabled ? t.enabled : t.disabled,
            t.strategy(rule.strategy),
            t.cacheTtlLabel(rule.cacheTtlSeconds),
            summaryCandidateLabels,
          ].where((value) => value.isNotEmpty).join(' · ');

    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(top: 8),
      padding: const EdgeInsets.all(NetPilotSpacing.md),
      decoration: BoxDecoration(
        border: Border.all(color: colors.outlineVariant),
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: 8,
            runSpacing: 4,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              Icon(
                  rule.enabled
                      ? Icons.alt_route_outlined
                      : Icons.pause_circle_outline,
                  size: 20),
              ExperienceStatusPill(
                  label: isFixed ? t.fixedPathMode : t.candidatePathMode,
                  tone: rule.enabled
                      ? ExperienceTone.action
                      : ExperienceTone.neutral),
              Text(matchTitle(context, rule.kind, rule.value),
                  style: Theme.of(context).textTheme.titleSmall),
            ],
          ),
          Text(summary),
          Align(
            alignment: AlignmentDirectional.centerEnd,
            child:
                Wrap(crossAxisAlignment: WrapCrossAlignment.center, children: [
              Tooltip(
                message: rule.enabled ? t.disableRule : t.enableRule,
                child: SizedBox(
                  width: 52,
                  child: Switch(
                    value: rule.enabled,
                    onChanged: busy
                        ? null
                        : (value) => onEditRule(rule.toDraft(enabled: value)),
                  ),
                ),
              ),
              IconButton(
                tooltip: t.editRule,
                onPressed: busy ? null : () => onReviewRule(rule),
                icon: const Icon(Icons.edit_outlined),
              ),
              IconButton(
                tooltip: t.deleteRule,
                onPressed:
                    busy || rule.id.isEmpty ? null : () => onDeleteRule(rule),
                icon: const Icon(Icons.delete_outline),
              ),
            ]),
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              Metric(label: t.pathSource, value: sourceLabel),
              if (isFixed)
                Metric(label: t.selectedPath, value: fixedPath.label),
              if (!isFixed && candidateLabels.isNotEmpty)
                Metric(label: t.candidatePaths, value: candidateLabels),
              Metric(label: t.ruleStrategy, value: t.strategy(rule.strategy)),
              Metric(
                label: t.cacheTtl,
                value: t.cacheTtlLabel(rule.cacheTtlSeconds),
              ),
            ],
          ),
          ExpansionTile(
            tilePadding: EdgeInsets.zero,
            title: Text(t.technicalDetails),
            children: [
              SelectableText(
                  "${rule.kind} ${rule.value} · ${isFixed ? 'FIXED' : 'CANDIDATE'}"),
            ],
          ),
        ],
      ),
    );
  }
}

class DecisionCacheExplanation extends StatelessWidget {
  const DecisionCacheExplanation({
    required this.cache,
    required this.busy,
    required this.onClear,
    super.key,
  });

  final DecisionCacheView cache;
  final bool busy;
  final VoidCallback onClear;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final colors = Theme.of(context).colorScheme;
    final metrics = <Widget>[
      Metric(label: t.pathSource, value: t.decisionCache),
      Metric(label: t.selectedPath, value: cache.selectedPath.label),
      if (cache.reason.isNotEmpty)
        Metric(label: t.decisionReason, value: t.cacheReason(cache.reason)),
      if (cache.strategy.isNotEmpty)
        Metric(label: t.strategyLabel, value: t.strategy(cache.strategy)),
      if (cache.source.isNotEmpty)
        Metric(label: t.cacheSource, value: t.cacheSourceValue(cache.source)),
      if (cache.sampleCount > 0)
        Metric(label: t.sampleCount, value: '${cache.sampleCount}'),
      if (cache.lastSampleAt > 0)
        Metric(
          label: t.lastSample,
          value: formatUnixTimestampMinute(cache.lastSampleAt),
        ),
      if (cache.successRate > 0)
        Metric(
          label: t.successRate,
          value: formatPercentRatio(cache.successRate),
        ),
      if (cache.confidence > 0)
        Metric(
          label: t.confidence,
          value: formatPercentRatio(cache.confidence),
        ),
      if (cache.latencyMs > 0)
        Metric(label: t.latency, value: '${cache.latencyMs} ms'),
      if (cache.throughputBps > 0)
        Metric(
          label: t.throughput,
          value: formatThroughputBps(cache.throughputBps),
        ),
      if (cache.expiresAt > 0)
        Metric(
          label: t.expiresIn,
          value: t.relativeExpiry(cache.expiresAt),
        ),
    ];
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(top: 8),
      padding: const EdgeInsets.all(NetPilotSpacing.md),
      decoration: BoxDecoration(
        border: Border.all(color: colors.outlineVariant),
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Icon(Icons.memory_outlined, size: 18),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  matchTitle(context, cache.matchKind, cache.matchValue),
                  style: Theme.of(context).textTheme.titleSmall,
                ),
              ),
              IconButton(
                tooltip: t.clearCacheEntry,
                onPressed: busy ? null : onClear,
                icon: const Icon(Icons.delete_sweep_outlined),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Wrap(spacing: 8, runSpacing: 8, children: metrics),
        ],
      ),
    );
  }
}

class RuntimeChangeHistoryPanel extends StatelessWidget {
  const RuntimeChangeHistoryPanel({
    required this.changes,
    this.coverage,
    required this.ruleOverlays,
    required this.decisionCache,
    required this.busy,
    required this.onPolicyChanged,
    required this.onAddRule,
    required this.onEditRule,
    required this.onDeleteRule,
    required this.onClearCache,
    required this.onClearCacheEntry,
    required this.onRestoreDecisionCache,
    super.key,
  });

  final List<RuntimeChangeView> changes;
  final RuntimeChangeCoverageView? coverage;
  final List<RuleOverlayView> ruleOverlays;
  final List<DecisionCacheView> decisionCache;
  final bool busy;
  final ValueChanged<RuntimePolicyView> onPolicyChanged;
  final ValueChanged<RuleOverlayDraft> onAddRule;
  final ValueChanged<RuleOverlayDraft> onEditRule;
  final ValueChanged<RuleOverlayView> onDeleteRule;
  final VoidCallback onClearCache;
  final ValueChanged<DecisionCacheView> onClearCacheEntry;
  final ValueChanged<RuntimeChangeView> onRestoreDecisionCache;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          t.runtimeChangeHistory,
          style: Theme.of(context).textTheme.titleSmall,
        ),
        if (coverage case final coverage?) ...[
          const SizedBox(height: 4),
          Text(
            t.runtimeChangeLoadedCoverage(
              changes.length,
              coverage.sourceTotal,
              exact: coverage.exactRetainedWindowComplete,
              retentionSaturated: coverage.retentionSaturationKnown &&
                  coverage.retentionSaturated,
            ),
            style: Theme.of(context).textTheme.bodySmall,
          ),
        ],
        for (final change in changes.take(8))
          _RuntimeChangeTile(
            change: change,
            rule: _ruleForChange(change, ruleOverlays),
            cache: _cacheForChange(change, decisionCache),
            canClearAllCache:
                change.kind == 'decision_cache' && decisionCache.isNotEmpty,
            busy: busy,
            onPolicyChanged: onPolicyChanged,
            onAddRule: onAddRule,
            onEditRule: onEditRule,
            onDeleteRule: onDeleteRule,
            onClearCache: onClearCache,
            onClearCacheEntry: onClearCacheEntry,
            onRestoreDecisionCache: onRestoreDecisionCache,
          ),
      ],
    );
  }
}

class _RuntimeChangeTile extends StatelessWidget {
  const _RuntimeChangeTile({
    required this.change,
    required this.rule,
    required this.cache,
    required this.canClearAllCache,
    required this.busy,
    required this.onPolicyChanged,
    required this.onAddRule,
    required this.onEditRule,
    required this.onDeleteRule,
    required this.onClearCache,
    required this.onClearCacheEntry,
    required this.onRestoreDecisionCache,
  });

  final RuntimeChangeView change;
  final RuleOverlayView? rule;
  final DecisionCacheView? cache;
  final bool canClearAllCache;
  final bool busy;
  final ValueChanged<RuntimePolicyView> onPolicyChanged;
  final ValueChanged<RuleOverlayDraft> onAddRule;
  final ValueChanged<RuleOverlayDraft> onEditRule;
  final ValueChanged<RuleOverlayView> onDeleteRule;
  final VoidCallback onClearCache;
  final ValueChanged<DecisionCacheView> onClearCacheEntry;
  final ValueChanged<RuntimeChangeView> onRestoreDecisionCache;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final colors = Theme.of(context).colorScheme;
    final title = [
      t.runtimeChangeAction(change.action),
      t.runtimeChangeKind(change.kind),
    ].where((value) => value.isNotEmpty).join(' · ');
    final plan = planRuntimeChangeAction(
      change: change,
      currentRule: rule,
      currentCache: cache,
      canClearAllDecisionCache: canClearAllCache,
    );
    final action = _rollbackAction(context, plan);
    final hasDirectAction = action != null;
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(top: 8),
      padding: const EdgeInsets.all(NetPilotSpacing.md),
      decoration: BoxDecoration(
        border: Border.all(color: colors.outlineVariant),
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(_changeIcon(change.kind), size: 18),
              const SizedBox(width: 8),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      style: Theme.of(context).textTheme.titleSmall,
                    ),
                    if (change.summary.isNotEmpty) ...[
                      const SizedBox(height: 2),
                      Text(t.runtimeChangeSummary(change.summary)),
                    ],
                  ],
                ),
              ),
              if (action != null)
                IconButton(
                  tooltip: action.tooltip,
                  onPressed: busy ? null : action.run,
                  icon: Icon(action.icon),
                ),
            ],
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              if (change.matchKind.isNotEmpty)
                Metric(
                  label: t.match,
                  value: matchTitle(
                    context,
                    change.matchKind,
                    change.matchValue,
                  ),
                ),
              if (change.selectedPath.isNotEmpty)
                Metric(label: t.selectedPath, value: change.selectedPath),
              if (change.rollbackAction.isNotEmpty)
                Metric(
                  label: t.rollbackHint,
                  value: t.runtimeRollbackAction(change.rollbackAction),
                ),
              if (change.createdAt > 0)
                Metric(
                  label: t.observedAt,
                  value: formatUnixTimestampMinute(change.createdAt),
                ),
              if (!hasDirectAction)
                Metric(label: t.status, value: t.noRuntimeChangeAction),
            ],
          ),
        ],
      ),
    );
  }

  _RuntimeRollbackAction? _rollbackAction(
    BuildContext context,
    RuntimeChangeActionPlan plan,
  ) {
    final t = context.t;
    final tooltip = plan.rollbackAction.isEmpty
        ? t.noRuntimeChangeAction
        : t.runtimeRollbackAction(plan.rollbackAction);
    switch (plan.type) {
      case RuntimeChangeActionType.restorePolicy:
        final previousPolicy = change.previousRuntimePolicy!;
        return _RuntimeRollbackAction(
          tooltip: tooltip,
          icon: Icons.restore_outlined,
          run: () => onPolicyChanged(previousPolicy),
        );
      case RuntimeChangeActionType.restoreRule:
        final draft = change.previousRuleOverlay!.toDraft();
        return _RuntimeRollbackAction(
          tooltip: tooltip,
          icon: Icons.restore_outlined,
          run: () {
            if (rule == null) {
              onAddRule(draft);
            } else {
              onEditRule(draft);
            }
          },
        );
      case RuntimeChangeActionType.deleteCreatedRule:
        return _RuntimeRollbackAction(
          tooltip: tooltip,
          icon: Icons.delete_outline,
          run: () => onDeleteRule(rule!),
        );
      case RuntimeChangeActionType.restoreDecisionCache:
        return _RuntimeRollbackAction(
          tooltip: tooltip,
          icon: Icons.restore_outlined,
          run: () => onRestoreDecisionCache(change),
        );
      case RuntimeChangeActionType.clearCacheEntry:
        return _RuntimeRollbackAction(
          tooltip: tooltip,
          icon: Icons.delete_sweep_outlined,
          run: () => onClearCacheEntry(cache!),
        );
      case RuntimeChangeActionType.clearAllDecisionCache:
        return _RuntimeRollbackAction(
          tooltip: tooltip,
          icon: Icons.cleaning_services_outlined,
          run: onClearCache,
        );
      case RuntimeChangeActionType.editRule:
        return _RuntimeRollbackAction(
          tooltip: tooltip,
          icon: Icons.edit_outlined,
          run: () => onEditRule(rule!.toDraft()),
        );
      case RuntimeChangeActionType.none:
        return null;
    }
  }
}

class _RuntimeRollbackAction {
  const _RuntimeRollbackAction({
    required this.tooltip,
    required this.icon,
    required this.run,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback run;
}

RuleOverlayView? _ruleForChange(
  RuntimeChangeView change,
  List<RuleOverlayView> rules,
) {
  if (change.kind != 'rule_overlay' || change.targetId.isEmpty) {
    return null;
  }
  for (final rule in rules) {
    if (rule.id == change.targetId) {
      return rule;
    }
  }
  return null;
}

DecisionCacheView? _cacheForChange(
  RuntimeChangeView change,
  List<DecisionCacheView> caches,
) {
  if (change.kind != 'decision_cache') {
    return null;
  }
  for (final cache in caches) {
    if (change.targetId.isNotEmpty && cache.id == change.targetId) {
      return cache;
    }
    if (change.targetId.isEmpty &&
        cache.matchKind == change.matchKind &&
        cache.matchValue == change.matchValue) {
      return cache;
    }
  }
  return null;
}

IconData _changeIcon(String kind) {
  switch (kind) {
    case 'runtime_policy':
      return Icons.tune_outlined;
    case 'rule_overlay':
      return Icons.alt_route_outlined;
    case 'decision_cache':
      return Icons.memory_outlined;
    case 'runtime_diagnostics':
      return Icons.troubleshoot_outlined;
    default:
      return Icons.history_outlined;
  }
}
