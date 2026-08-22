import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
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
      label: '${t.routingInterventionTitle}，$summary',
      child: Card(
        margin: EdgeInsets.zero,
        child: ExpansionTile(
          leading: const Icon(Icons.account_tree_outlined),
          title: Text(t.routingInterventionTitle),
          subtitle: Text(summary),
          childrenPadding: const EdgeInsets.fromLTRB(
            NetPilotSpacing.md,
            0,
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
            const SizedBox(height: NetPilotSpacing.sm),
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
                  icon: const Icon(Icons.menu_book_outlined),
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
    return Padding(
      padding: EdgeInsets.only(bottom: last ? 0 : NetPilotSpacing.md),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 28,
            height: 28,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              color: colors.secondaryContainer,
              shape: BoxShape.circle,
            ),
            child: Text(
              '$number',
              style: Theme.of(context).textTheme.labelMedium?.copyWith(
                    color: colors.onSecondaryContainer,
                  ),
            ),
          ),
          const SizedBox(width: NetPilotSpacing.sm),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, style: Theme.of(context).textTheme.labelLarge),
                const SizedBox(height: NetPilotSpacing.xxs),
                Text(body),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
