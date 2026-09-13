import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/experience_components.dart';
import '../help/netpilot_help_center.dart';

const runtimePolicyInterventionSemanticsIdentifier =
    'netpilot.policy.routing_intervention';
const runtimePolicyInterventionHelpSemanticsIdentifier =
    'netpilot.policy.routing_intervention.help';

/// A product-language explanation of the executable YAML and RoutePlan layers.
///
/// This intentionally derives counts and enabled state from the same immutable
/// RuntimeConfig/Host preference snapshot rendered by the surrounding policy
/// page. It does not attempt to reimplement Mihomo matching.
class RoutingInterventionPanel extends StatelessWidget {
  const RoutingInterventionPanel({
    super.key,
    required this.config,
    required this.smartRouting,
  });

  final RuntimeConfigView config;
  final bool smartRouting;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final fixedCount = config.ruleOverlays
        .where((rule) => rule.enabled && rule.fixedPath != null)
        .length;
    final candidateCount = config.ruleOverlays
        .where(
          (rule) =>
              rule.enabled &&
              rule.fixedPath == null &&
              rule.candidatePaths.isNotEmpty,
        )
        .length;
    final summary = t.routingInterventionSummary(smartRouting);
    return Semantics(
      identifier: runtimePolicyInterventionSemanticsIdentifier,
      container: true,
      label: '${t.routingInterventionTitle}${t.isZh ? '，' : ', '}$summary',
      child: ExperienceSection(
        child: ExpansionTile(
          leading: const ExperienceIconTile(
            Icons.account_tree_outlined,
            tone: ExperienceTone.action,
            size: 36,
          ),
          shape: const Border(),
          collapsedShape: const Border(),
          title: Text(t.routingInterventionTitle),
          subtitle: Text(summary),
          childrenPadding: const EdgeInsets.fromLTRB(
            NetPilotSpacing.md,
            4,
            NetPilotSpacing.md,
            NetPilotSpacing.md,
          ),
          children: [
            _RoutingInterventionStep(
              number: 1,
              title: t.routingInterventionYamlTitle,
              body: t.routingInterventionYamlBody,
            ),
            _RoutingInterventionStep(
              number: 2,
              title: t.routingInterventionRulesTitle,
              body: t.routingInterventionRulesBody(
                smartRouting,
                fixedCount,
                candidateCount,
              ),
            ),
            _RoutingInterventionStep(
              number: 3,
              title: t.routingInterventionPlanTitle,
              body: t.routingInterventionPlanBody(
                smartRouting,
                config.runtimePolicy.enabled,
              ),
            ),
            _RoutingInterventionStep(
              number: 4,
              title: t.routingInterventionEffectTitle,
              body: t.routingInterventionEffectBody(smartRouting),
              last: true,
            ),
            const SizedBox(height: NetPilotSpacing.xs),
            Align(
              alignment: Alignment.centerRight,
              child: Semantics(
                identifier: runtimePolicyInterventionHelpSemanticsIdentifier,
                button: true,
                child: TextButton.icon(
                  onPressed: () => showNetPilotHelpCenter(
                    context,
                    initialTopic: NetPilotHelpTopic.routing,
                  ),
                  icon: const Icon(Icons.menu_book_outlined, size: 18),
                  label: Text(t.viewRoutingGuide),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _RoutingInterventionStep extends StatelessWidget {
  const _RoutingInterventionStep({
    required this.number,
    required this.title,
    required this.body,
    this.last = false,
  });

  final int number;
  final String title;
  final String body;
  final bool last;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return IntrinsicHeight(
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Column(
            children: [
              Container(
                width: 24,
                height: 24,
                alignment: Alignment.center,
                decoration: BoxDecoration(
                  color: colors.primaryContainer,
                  borderRadius: BorderRadius.circular(6),
                  border: Border.all(
                    color: colors.primary.withValues(alpha: .24),
                  ),
                ),
                child: Text(
                  '0$number',
                  style: Theme.of(context).textTheme.labelSmall?.copyWith(
                        color: colors.primary,
                        fontWeight: FontWeight.w800,
                      ),
                ),
              ),
              if (!last)
                Expanded(
                  child: Container(
                    width: 1.5,
                    margin: const EdgeInsets.symmetric(vertical: 4),
                    color: colors.primary.withValues(alpha: .18),
                  ),
                ),
            ],
          ),
          const SizedBox(width: NetPilotSpacing.sm),
          Expanded(
            child: Padding(
              padding: EdgeInsets.only(bottom: last ? 0 : NetPilotSpacing.sm),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(title, style: Theme.of(context).textTheme.labelLarge),
                  const SizedBox(height: NetPilotSpacing.xxs),
                  Text(
                    body,
                    style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                          color: colors.onSurfaceVariant,
                        ),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}
