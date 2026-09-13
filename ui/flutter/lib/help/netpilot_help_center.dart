import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';

const netPilotHelpCenterSemanticsIdentifier = 'netpilot.help.center';
const netPilotHelpCenterCloseSemanticsIdentifier = 'netpilot.help.close';
const netPilotHelpGettingStartedSemanticsIdentifier =
    'netpilot.help.getting_started';
const netPilotHelpStatusSemanticsIdentifier = 'netpilot.help.status';
const netPilotHelpRoutingSemanticsIdentifier = 'netpilot.help.routing';
const netPilotHelpStrategiesSemanticsIdentifier = 'netpilot.help.strategies';
const netPilotHelpDiagnosticsSemanticsIdentifier = 'netpilot.help.diagnostics';
const netPilotHelpGlossarySemanticsIdentifier = 'netpilot.help.glossary';

enum NetPilotHelpTopic {
  gettingStarted,
  status,
  routing,
  strategies,
  diagnostics,
  glossary,
}

Future<void> showNetPilotHelpCenter(
  BuildContext context, {
  NetPilotHelpTopic? initialTopic,
}) {
  final controls = ConnectionControlsScope.maybeOf(context);
  return showModalBottomSheet<void>(
    context: context,
    barrierLabel: context.t.closeHelp,
    isScrollControlled: true,
    useSafeArea: true,
    showDragHandle: false,
    backgroundColor: NetPilotTheme.canvas,
    constraints: const BoxConstraints(maxWidth: 760),
    builder: (sheetContext) => connectionAwareBottomSheet(
      sheetContext,
      controlsBuilder: controls,
      child: NetPilotHelpCenterSheet(initialTopic: initialTopic),
    ),
  );
}

class NetPilotHelpCenterSheet extends StatefulWidget {
  const NetPilotHelpCenterSheet({
    super.key,
    this.initialTopic,
  });

  final NetPilotHelpTopic? initialTopic;

  @override
  State<NetPilotHelpCenterSheet> createState() => _HelpCenterState();
}

class _HelpCenterState extends State<NetPilotHelpCenterSheet> {
  final _heading = GlobalKey();
  NetPilotHelpTopic get initialTopic =>
      widget.initialTopic ?? NetPilotHelpTopic.gettingStarted;

  @override
  void initState() {
    super.initState();
    if (widget.initialTopic != null) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        final heading = _heading.currentContext;
        if (heading == null) return;
        Focus.of(heading).requestFocus();
        Scrollable.ensureVisible(heading, alignment: 0.04);
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Semantics(
      identifier: netPilotHelpCenterSemanticsIdentifier,
      container: true,
      child: FractionallySizedBox(
        heightFactor: 0.92,
        child: SafeArea(
          top: false,
          child: Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(
                maxWidth: NetPilotLayout.maximumContentWidth,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  ExperienceSheetHeader(
                    icon: Icons.explore_outlined,
                    title: Text(t.helpCenter),
                    trailing: Semantics(
                      identifier: netPilotHelpCenterCloseSemanticsIdentifier,
                      button: true,
                      child: IconButton(
                        tooltip: t.closeHelp,
                        onPressed: () => Navigator.of(context).pop(),
                        icon: const Icon(Icons.close),
                      ),
                    ),
                  ),
                  Expanded(
                    child: SingleChildScrollView(
                      restorationId: netPilotHelpCenterSemanticsIdentifier,
                      padding: const EdgeInsets.fromLTRB(
                        NetPilotSpacing.md,
                        0,
                        NetPilotSpacing.md,
                        NetPilotSpacing.lg,
                      ),
                      child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            Padding(
                              padding: const EdgeInsets.fromLTRB(4, 0, 4, 10),
                              child: Text(
                                t.helpCenterSummary,
                                style: Theme.of(context)
                                    .textTheme
                                    .bodyMedium
                                    ?.copyWith(
                                      color: Theme.of(context)
                                          .colorScheme
                                          .onSurfaceVariant,
                                    ),
                              ),
                            ),
                            _HelpTopicCard(
                              headingKey: _heading,
                              identifier:
                                  netPilotHelpGettingStartedSemanticsIdentifier,
                              icon: Icons.rocket_launch_outlined,
                              title: t.helpGettingStarted,
                              summary: t.helpGettingStartedSummary,
                              initiallyExpanded: initialTopic ==
                                  NetPilotHelpTopic.gettingStarted,
                              children: [
                                _NumberedHelpStep(
                                  number: 1,
                                  text: t.helpStepImport,
                                ),
                                _NumberedHelpStep(
                                  number: 2,
                                  text: t.helpStepChooseStrategy,
                                ),
                                _NumberedHelpStep(
                                  number: 3,
                                  text: t.helpStepStart,
                                ),
                                _NumberedHelpStep(
                                  number: 4,
                                  text: t.helpStepVerify,
                                  last: true,
                                ),
                              ],
                            ),
                            const SizedBox(height: NetPilotSpacing.sm),
                            _HelpTopicCard(
                              headingKey: _heading,
                              identifier: netPilotHelpStatusSemanticsIdentifier,
                              icon: Icons.shield_outlined,
                              title: t.helpUnderstandStatus,
                              summary: t.helpUnderstandStatusSummary,
                              initiallyExpanded:
                                  initialTopic == NetPilotHelpTopic.status,
                              children: [
                                _HelpParagraph(text: t.helpStatusAuthority),
                                _HelpParagraph(
                                    text: t.helpStatusRuntimeBoundary),
                                _HelpParagraph(
                                  text: t.helpStatusEvidenceBoundary,
                                  last: true,
                                ),
                              ],
                            ),
                            const SizedBox(height: NetPilotSpacing.sm),
                            _HelpTopicCard(
                              headingKey: _heading,
                              identifier:
                                  netPilotHelpRoutingSemanticsIdentifier,
                              icon: Icons.account_tree_outlined,
                              title: t.helpRoutingAndYaml,
                              summary: t.helpRoutingAndYamlSummary,
                              initiallyExpanded:
                                  initialTopic == NetPilotHelpTopic.routing,
                              children: [
                                _FlowHelpStep(
                                  label: t.routingInterventionYamlTitle,
                                  text: t.helpRoutingYaml,
                                ),
                                _FlowHelpStep(
                                  label: t.routingInterventionRulesTitle,
                                  text: t.helpRoutingRules,
                                ),
                                _FlowHelpStep(
                                  label: t.routingInterventionPlanTitle,
                                  text: t.helpRoutingPlan,
                                ),
                                _FlowHelpStep(
                                  label: t.routingInterventionEffectTitle,
                                  text: t.helpRoutingTiming,
                                  last: true,
                                ),
                              ],
                            ),
                            const SizedBox(height: NetPilotSpacing.sm),
                            _HelpTopicCard(
                              headingKey: _heading,
                              identifier:
                                  netPilotHelpStrategiesSemanticsIdentifier,
                              icon: Icons.tune_outlined,
                              title: t.helpStrategiesAndRules,
                              summary: t.helpStrategiesAndRulesSummary,
                              initiallyExpanded:
                                  initialTopic == NetPilotHelpTopic.strategies,
                              children: [
                                _HelpParagraph(text: t.helpStrategies),
                                _HelpParagraph(text: t.helpFixedRule),
                                _HelpParagraph(text: t.helpCandidateRule),
                                _HelpParagraph(
                                  text: t.helpExpertParameters,
                                  last: true,
                                ),
                              ],
                            ),
                            const SizedBox(height: NetPilotSpacing.sm),
                            _HelpTopicCard(
                              headingKey: _heading,
                              identifier:
                                  netPilotHelpDiagnosticsSemanticsIdentifier,
                              icon: Icons.health_and_safety_outlined,
                              title: t.helpDiagnosticsAndRecovery,
                              summary: t.helpDiagnosticsAndRecoverySummary,
                              initiallyExpanded:
                                  initialTopic == NetPilotHelpTopic.diagnostics,
                              children: [
                                _NumberedHelpStep(
                                  number: 1,
                                  text: t.helpDiagnosticsReproduce,
                                ),
                                _NumberedHelpStep(
                                  number: 2,
                                  text: t.helpDiagnosticsRefresh,
                                ),
                                _NumberedHelpStep(
                                  number: 3,
                                  text: t.helpDiagnosticsProbe,
                                ),
                                _NumberedHelpStep(
                                  number: 4,
                                  text: t.helpDiagnosticsExport,
                                  last: true,
                                ),
                              ],
                            ),
                            const SizedBox(height: NetPilotSpacing.sm),
                            _HelpTopicCard(
                              headingKey: _heading,
                              identifier:
                                  netPilotHelpGlossarySemanticsIdentifier,
                              icon: Icons.menu_book_outlined,
                              title: t.helpGlossary,
                              summary: t.helpGlossarySummary,
                              initiallyExpanded:
                                  initialTopic == NetPilotHelpTopic.glossary,
                              children: [
                                _HelpDefinition(
                                  term: t.profile,
                                  definition: t.helpGlossaryProfile,
                                ),
                                _HelpDefinition(
                                  term: 'YAML',
                                  definition: t.helpGlossaryYaml,
                                ),
                                _HelpDefinition(
                                  term: 'Mihomo',
                                  definition: t.helpGlossaryMihomo,
                                ),
                                _HelpDefinition(
                                  term: 'TUN',
                                  definition: t.helpGlossaryTun,
                                ),
                                _HelpDefinition(
                                  term: 'RoutePlan',
                                  definition: t.helpGlossaryRoutePlan,
                                ),
                                _HelpDefinition(
                                  term: t.helpNewConnection,
                                  definition: t.helpGlossaryNewConnection,
                                  last: true,
                                ),
                              ],
                            ),
                          ]),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _HelpTopicCard extends StatelessWidget {
  const _HelpTopicCard({
    required this.headingKey,
    required this.identifier,
    required this.icon,
    required this.title,
    required this.summary,
    required this.initiallyExpanded,
    required this.children,
  });

  final GlobalKey headingKey;
  final String identifier;
  final IconData icon;
  final String title;
  final String summary;
  final bool initiallyExpanded;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      identifier: identifier,
      container: true,
      child: ExperienceSection(
        child: ExpansionTile(
          dense: true,
          minTileHeight: 52,
          initiallyExpanded: initiallyExpanded,
          leading: ExperienceIconTile(
            icon,
            tone: ExperienceTone.action,
            size: 34,
          ),
          title: Text(title, key: initiallyExpanded ? headingKey : null),
          subtitle: Text(summary),
          shape: const Border(),
          collapsedShape: const Border(),
          childrenPadding: const EdgeInsets.fromLTRB(
            NetPilotSpacing.md,
            4,
            NetPilotSpacing.md,
            NetPilotSpacing.md,
          ),
          expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
          children: children,
        ),
      ),
    );
  }
}

class _NumberedHelpStep extends StatelessWidget {
  const _NumberedHelpStep({
    required this.number,
    required this.text,
    this.last = false,
  });

  final int number;
  final String text;
  final bool last;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return Padding(
      padding: EdgeInsets.only(bottom: last ? 0 : NetPilotSpacing.xs),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 24,
            height: 24,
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
          Expanded(child: Text(text)),
        ],
      ),
    );
  }
}

class _FlowHelpStep extends StatelessWidget {
  const _FlowHelpStep({
    required this.label,
    required this.text,
    this.last = false,
  });

  final String label;
  final String text;
  final bool last;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: EdgeInsets.only(bottom: last ? 0 : NetPilotSpacing.md),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            last ? Icons.flag_outlined : Icons.arrow_downward,
            size: 20,
            color: Theme.of(context).colorScheme.primary,
          ),
          const SizedBox(width: NetPilotSpacing.sm),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(label, style: Theme.of(context).textTheme.labelLarge),
                const SizedBox(height: NetPilotSpacing.xxs),
                Text(text),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _HelpParagraph extends StatelessWidget {
  const _HelpParagraph({required this.text, this.last = false});

  final String text;
  final bool last;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: EdgeInsets.only(bottom: last ? 0 : NetPilotSpacing.sm),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.only(top: 7),
            child: Container(
              width: 5,
              height: 5,
              decoration: BoxDecoration(
                color: Theme.of(context).colorScheme.primary,
                shape: BoxShape.circle,
              ),
            ),
          ),
          const SizedBox(width: NetPilotSpacing.sm),
          Expanded(child: Text(text)),
        ],
      ),
    );
  }
}

class _HelpDefinition extends StatelessWidget {
  const _HelpDefinition({
    required this.term,
    required this.definition,
    this.last = false,
  });

  final String term;
  final String definition;
  final bool last;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: EdgeInsets.only(bottom: last ? 0 : NetPilotSpacing.sm),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(term, style: Theme.of(context).textTheme.labelLarge),
          const SizedBox(height: NetPilotSpacing.xxs),
          Text(definition),
        ],
      ),
    );
  }
}
