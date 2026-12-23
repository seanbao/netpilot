import 'package:flutter/foundation.dart' show defaultTargetPlatform;
import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../design/experience_components.dart';
import '../design/relief_background.dart';
import '../home/home_network_inspector.dart'
    show HomeNetworkInspectionCloseButton, showHomeNetworkInspectionSheet;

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
  return showHomeNetworkInspectionSheet<void>(
    context,
    barrierLabel: context.t.closeHelp,
    backgroundColor: const Color(0xfff6fbff),
    constraints: const BoxConstraints(maxWidth: 760),
    builder: (_) => NetPilotHelpCenterSheet(initialTopic: initialTopic),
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
  late NetPilotHelpTopic _active =
      widget.initialTopic ?? NetPilotHelpTopic.gettingStarted;
  final _headings = {
    for (final topic in NetPilotHelpTopic.values) topic: GlobalKey()
  };
  bool? _wasSplit;
  bool _collapsed = false;

  void _reveal(NetPilotHelpTopic topic, {bool focus = false}) {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || topic != _active) return;
      final heading = _headings[topic]!.currentContext;
      if (heading == null) return;
      if (focus) Focus.of(heading).requestFocus();
      Scrollable.ensureVisible(heading,
          alignment: 0.04,
          duration:
              focus ? Duration.zero : ExperienceMotion.transition(context),
          curve: ExperienceMotion.curve);
    });
  }

  _HelpTopic _topic(AppStrings t, NetPilotHelpTopic topic) {
    String label(String zh, String en) => t.isZh ? zh : en;
    return switch (topic) {
      NetPilotHelpTopic.gettingStarted => _HelpTopic(
            netPilotHelpGettingStartedSemanticsIdentifier,
            Icons.rocket_launch_outlined,
            t.helpGettingStarted,
            t.helpGettingStartedSummary, [
          _NumberedHelpStep(number: 1, text: t.helpStepImport),
          _NumberedHelpStep(number: 2, text: t.helpStepChooseStrategy),
          _NumberedHelpStep(number: 3, text: t.helpStepStart),
          _NumberedHelpStep(number: 4, text: t.helpStepVerify, last: true),
        ]),
      NetPilotHelpTopic.status => _HelpTopic(
            netPilotHelpStatusSemanticsIdentifier,
            Icons.route_outlined,
            t.helpUnderstandStatus,
            t.helpUnderstandStatusSummary, [
          const _MapKey(),
          _HelpDefinition(
              term: label('原配置与实际出口', 'Original and actual exit'),
              definition: t.helpStatusRuntimeBoundary),
          _HelpDefinition(
              term: label('选线计数为 0', 'Zero smart routes'),
              definition: t.helpStatusZeroReroutes),
          _HelpDefinition(
              term: label('仅见发送', 'Sent only'),
              definition: t.helpStatusEvidenceBoundary),
          _HelpDefinition(
              term: label('连接状态', 'Connection status'),
              definition: t.helpStatusAuthority,
              last: true),
        ]),
      NetPilotHelpTopic.routing => _HelpTopic(
            netPilotHelpRoutingSemanticsIdentifier,
            Icons.alt_route_rounded,
            t.helpRoutingAndYaml,
            t.helpRoutingAndYamlSummary, [
          _HelpDefinition(
              term: label('导入配置', 'Imported profile'),
              definition: t.helpRoutingYaml),
          _HelpDefinition(
              term: label('匹配规则', 'Rule matching'),
              definition: t.helpRoutingRules),
          _HelpDefinition(
              term: label('智能选路', 'Smart routing'),
              definition: t.helpRoutingPlan),
          _HelpDefinition(
              term: label('授权优先级', 'Permission priority'),
              definition: t.helpRoutingPriority),
          if (defaultTargetPlatform == TargetPlatform.android && !t.isDesktop)
            _HelpDefinition(
                term: label(
                    '并发尝试与后台比较', 'Parallel attempts and background checks'),
                definition: t.helpRoutingComparisons),
          _HelpDefinition(
              term: label('生效时间', 'When changes apply'),
              definition: t.helpRoutingTiming,
              last: true),
        ]),
      NetPilotHelpTopic.strategies => _HelpTopic(
            netPilotHelpStrategiesSemanticsIdentifier,
            Icons.tune_rounded,
            t.helpStrategiesAndRules,
            t.helpStrategiesAndRulesSummary, [
          _HelpDefinition(
              term: label('管理入口', 'Where to edit'),
              definition: t.helpExpertParameters),
          _HelpDefinition(
              term: label('固定出口', 'Fixed exit'), definition: t.helpFixedRule),
          _HelpDefinition(
              term: label('候选范围', 'Candidates'),
              definition: t.helpCandidateRule),
          _HelpDefinition(
              term: label('备用线路', 'Fallback'),
              definition: t.helpStrategies,
              last: true),
        ]),
      NetPilotHelpTopic.diagnostics => _HelpTopic(
            netPilotHelpDiagnosticsSemanticsIdentifier,
            Icons.monitor_heart_outlined,
            t.helpDiagnosticsAndRecovery,
            t.helpDiagnosticsAndRecoverySummary, [
          _NumberedHelpStep(number: 1, text: t.helpDiagnosticsReproduce),
          _NumberedHelpStep(number: 2, text: t.helpDiagnosticsRefresh),
          _NumberedHelpStep(number: 3, text: t.helpDiagnosticsProbe),
          _NumberedHelpStep(
              number: 4, text: t.helpDiagnosticsExport, last: true),
        ]),
      NetPilotHelpTopic.glossary => _HelpTopic(
            netPilotHelpGlossarySemanticsIdentifier,
            Icons.menu_book_outlined,
            t.helpGlossary,
            t.helpGlossarySummary, [
          _HelpDefinition(term: t.profile, definition: t.helpGlossaryProfile),
          _HelpDefinition(term: 'YAML', definition: t.helpGlossaryYaml),
          _HelpDefinition(term: 'Mihomo', definition: t.helpGlossaryMihomo),
          _HelpDefinition(term: 'TUN', definition: t.helpGlossaryTun),
          _HelpDefinition(
              term: 'RoutePlan', definition: t.helpGlossaryRoutePlan),
          _HelpDefinition(
              term: t.helpNewConnection,
              definition: t.helpGlossaryNewConnection,
              last: true),
        ]),
    };
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final header = Row(children: [
      Expanded(
          child: Semantics(
              header: true,
              child: Text(
                t.helpCenter,
                style: Theme.of(context)
                    .textTheme
                    .headlineSmall
                    ?.copyWith(fontSize: 22, height: 1.3),
              ))),
      HomeNetworkInspectionCloseButton(
        identifier: netPilotHelpCenterCloseSemanticsIdentifier,
        label: t.closeHelp,
      ),
    ]);
    return Semantics(
      identifier: netPilotHelpCenterSemanticsIdentifier,
      container: true,
      child: SafeArea(
        top: false,
        child: LayoutBuilder(builder: (context, constraints) {
          final scale = MediaQuery.textScalerOf(context).scale(1);
          final split = constraints.maxWidth >= 660 && scale <= 1.2;
          final available = constraints.maxHeight * .92;
          return SizedBox(
            height: split
                ? available.clamp(0.0, 640 * scale.clamp(1.0, 1.2))
                : available,
            child: AtlasWorkspaceBackdrop(
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Padding(
                        padding: const EdgeInsets.fromLTRB(18, 0, 12, 6),
                        child: header),
                    Expanded(
                        child:
                            _workspace(context, constraints.maxWidth, split)),
                  ]),
            ),
          );
        }),
      ),
    );
  }

  Widget _workspace(BuildContext context, double width, bool split) {
    if (_wasSplit != split) {
      if (_wasSplit == null && widget.initialTopic != null) {
        _reveal(_active, focus: true);
      } else if (_wasSplit != null && (split || !_collapsed)) {
        _reveal(_active);
      }
      _wasSplit = split;
    }
    final topics = {
      for (final id in NetPilotHelpTopic.values) id: _topic(context.t, id)
    };
    final menu = SingleChildScrollView(
      restorationId: netPilotHelpCenterSemanticsIdentifier,
      padding: EdgeInsets.fromLTRB(14, 0, split ? 10 : 14, 10),
      child: Column(children: [
        for (final entry in topics.entries)
          _menuEntry(context, entry.key, entry.value, split: split),
      ]),
    );
    if (!split) return menu;
    final selected = topics[_active]!;
    final detail = SingleChildScrollView(
      key: ValueKey(_active),
      primary: false,
      padding: const EdgeInsets.all(18),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(children: [
            ExperienceIconTile(selected.icon,
                size: 34, tone: ExperienceTone.action),
            const SizedBox(width: 10),
            Expanded(
                child: Semantics(
                    header: true,
                    child: Text(selected.summary,
                        style: Theme.of(context)
                            .textTheme
                            .titleMedium
                            ?.copyWith(
                                fontWeight: FontWeight.w800,
                                color: NetPilotTheme.graphInk)))),
          ]),
          const SizedBox(height: 18),
          selected.content(context),
        ],
      ),
    );
    return Row(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      SizedBox(width: width * .405, child: menu),
      Expanded(
          child: Padding(
        padding: const EdgeInsets.fromLTRB(2, 0, 14, 18),
        child: Material(
            color: Colors.white,
            borderRadius: BorderRadius.circular(20),
            clipBehavior: Clip.antiAlias,
            child: detail),
      )),
    ]);
  }

  Widget _menuEntry(
      BuildContext context, NetPilotHelpTopic topic, _HelpTopic data,
      {required bool split}) {
    final selected = _active == topic && (split || !_collapsed);
    final inline = selected && !split;
    final highlighted = selected && split;
    final titleColor = highlighted ? Colors.white : NetPilotTheme.graphInk;
    final subtitleColor = highlighted ? Colors.white : NetPilotTheme.graphMuted;
    final textTheme = Theme.of(context).textTheme;
    final heading = Row(children: [
      ExperienceIconTile(data.icon, size: 34, tone: ExperienceTone.action),
      const SizedBox(width: 10),
      Expanded(
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(data.title,
            style: textTheme.titleSmall?.copyWith(
                fontSize: 15, fontWeight: FontWeight.w700, color: titleColor)),
        if (!inline) ...[
          const SizedBox(height: 2),
          Text(data.summary,
              style: textTheme.bodySmall?.copyWith(color: subtitleColor)),
        ],
      ])),
      // Keep text wrapping identical when the selection arrow appears.
      if (split && !selected)
        const SizedBox(width: 20)
      else
        Icon(
            split
                ? Icons.chevron_right_rounded
                : selected
                    ? Icons.keyboard_arrow_up_rounded
                    : Icons.keyboard_arrow_down_rounded,
            size: 20,
            color: subtitleColor),
    ]);
    return Padding(
        padding: const EdgeInsets.only(bottom: 8),
        child: Material(
          color: highlighted ? NetPilotTheme.navigation : Colors.white,
          borderRadius: BorderRadius.circular(18),
          clipBehavior: Clip.antiAlias,
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Semantics(
              identifier: data.identifier,
              button: true,
              selected: split ? selected : null,
              expanded: split ? null : selected,
              child: InkWell(
                onTap: () {
                  setState(() {
                    _active = topic;
                    _collapsed = inline;
                  });
                  if (!inline && !split) {
                    _reveal(topic);
                  }
                },
                child: Padding(
                    key: _headings[topic],
                    padding: const EdgeInsets.symmetric(
                        horizontal: 12, vertical: 11),
                    child: heading),
              ),
            ),
            if (inline)
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 6, 16, 18),
                child: data.content(context),
              ),
          ]),
        ));
  }
}

class _HelpTopic {
  const _HelpTopic(
      this.identifier, this.icon, this.title, this.summary, this.body);
  final String identifier;
  final IconData icon;
  final String title, summary;
  final List<Widget> body;

  Widget content(BuildContext context) => DefaultTextStyle.merge(
      style: Theme.of(context)
          .textTheme
          .bodyMedium
          ?.copyWith(height: 1.5, color: NetPilotTheme.brandDeep),
      child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch, children: body));
}

class _MapKey extends StatelessWidget {
  const _MapKey();
  @override
  Widget build(BuildContext context) {
    final zh = context.t.isZh;
    Widget legend(IconData icon, Color color, String label) =>
        Row(mainAxisSize: MainAxisSize.min, children: [
          Icon(icon, color: color, size: 16),
          const SizedBox(width: 4),
          Flexible(
              child: Text(label,
                  style: Theme.of(context)
                      .textTheme
                      .labelMedium
                      ?.copyWith(color: color))),
        ]);
    return Padding(
        padding: const EdgeInsets.only(bottom: 14),
        child: Wrap(spacing: 12, runSpacing: 6, children: [
          legend(Icons.horizontal_rule_rounded, NetPilotTheme.navigation,
              zh ? '代理' : 'Proxy'),
          legend(Icons.horizontal_rule_rounded, NetPilotTheme.healthy,
              zh ? '直连' : 'Direct'),
          legend(Icons.auto_awesome_rounded, NetPilotTheme.selectedRoute,
              zh ? '智能选线' : 'Smart routing'),
          legend(Icons.error_outline_rounded, NetPilotTheme.problem,
              zh ? '需关注' : 'Check'),
        ]));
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
      padding: EdgeInsets.only(bottom: last ? 0 : 12),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 24,
            height: 24,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              color: colors.primaryContainer,
              shape: BoxShape.circle,
            ),
            child: Text(
              '$number',
              style: Theme.of(context).textTheme.labelMedium?.copyWith(
                    color: colors.primary,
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
      padding: EdgeInsets.only(bottom: last ? 0 : 14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(term,
              style: Theme.of(context).textTheme.titleSmall?.copyWith(
                  color: NetPilotTheme.navigation,
                  fontWeight: FontWeight.w700)),
          const SizedBox(height: NetPilotSpacing.xxs),
          Text(definition),
        ],
      ),
    );
  }
}
