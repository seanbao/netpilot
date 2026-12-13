import 'package:flutter/material.dart';

import '../design/atlas_sections.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/connection_readiness.dart';
import '../diagnostics/diagnostic_findings.dart';
import '../diagnostics/runtime_overview.dart';
import '../diagnostics/status_classifier.dart';
import '../widgets/tunnel_presentation.dart';
import '../home/adaptive_routing_status_card.dart';
import '../design/experience_components.dart';
import 'runtime_policy_panel.dart';
import 'runtime_rule_widgets.dart';

enum RuntimeConfigSection { combined, policy, rules }

const runtimeRuleEditorSemanticsIdentifier = 'netpilot.rules.editor';
const runtimeRulesEffectiveLayersSemanticsIdentifier =
    'netpilot.rules.effective_layers';

class RuntimeConfigPanel extends StatefulWidget {
  const RuntimeConfigPanel({
    required this.profile,
    required this.config,
    required this.smartRouting,
    required this.busy,
    this.stopInProgress = false,
    this.failureResolutionInProgress = false,
    required this.tunnelStatus,
    required this.hostDiagnostics,
    required this.onPolicyChanged,
    this.onSmartRoutingChanged,
    this.onReviewRoutingMigration,
    required this.onAddRule,
    required this.onReviewAndAddRule,
    required this.onEditRule,
    required this.onReviewRule,
    required this.onDeleteRule,
    required this.onClearCache,
    required this.onClearCacheEntry,
    required this.onRestoreDecisionCache,
    required this.onStartTunnel,
    required this.onStopTunnel,
    required this.onOpenDiagnostics,
    required this.onExportDiagnostics,
    required this.onOpenAppSettings,
    required this.onOpenBatterySettings,
    this.section = RuntimeConfigSection.combined,
    super.key,
  });

  final ProfileView? profile;
  final RuntimeConfigView config;
  final bool smartRouting;
  final bool busy;
  final bool stopInProgress;
  final bool failureResolutionInProgress;
  final TunnelStatusView tunnelStatus;
  final HostDiagnosticsView? hostDiagnostics;
  final ValueChanged<RuntimePolicyView> onPolicyChanged;
  final ValueChanged<bool>? onSmartRoutingChanged;
  final VoidCallback? onReviewRoutingMigration;
  final ValueChanged<RuleOverlayDraft> onAddRule;
  final ValueChanged<RuleOverlayDraft> onReviewAndAddRule;
  final ValueChanged<RuleOverlayDraft> onEditRule;
  final ValueChanged<RuleOverlayView> onReviewRule;
  final ValueChanged<RuleOverlayView> onDeleteRule;
  final VoidCallback onClearCache;
  final ValueChanged<DecisionCacheView> onClearCacheEntry;
  final ValueChanged<RuntimeChangeView> onRestoreDecisionCache;
  final VoidCallback onStartTunnel;
  final VoidCallback onStopTunnel;
  final VoidCallback onOpenDiagnostics;
  final VoidCallback onExportDiagnostics;
  final VoidCallback onOpenAppSettings;
  final VoidCallback onOpenBatterySettings;
  final RuntimeConfigSection section;

  @override
  State<RuntimeConfigPanel> createState() => _RuntimeConfigPanelState();
}

class _RuntimeConfigPanelState extends State<RuntimeConfigPanel> {
  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final config = widget.config;
    final action = TunnelActionState(
      status: widget.tunnelStatus,
      hasProfile: widget.profile != null,
      busy: widget.busy,
      stopInProgress: widget.stopInProgress,
      failureResolutionInProgress: widget.failureResolutionInProgress,
    );
    final diagnosticStateKey = diagnosticState(
      widget.tunnelStatus,
      null,
      runtimeConfig: widget.config,
      desktopHost: t.isDesktop,
    );
    final showRuntimeAttention =
        runtimeStatusNeedsAttention(diagnosticStateKey);
    final hasLearningData = config.decisionCache.isNotEmpty ||
        config.observations.isNotEmpty ||
        config.observationTotal > 0 ||
        config.metricSamples.isNotEmpty ||
        config.metricSampleTotal > 0;
    final theme = Theme.of(context);
    final contents = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (widget.section == RuntimeConfigSection.policy) ...[
          Semantics(
              header: true,
              child: Text(t.policyAndPaths,
                  style: theme.textTheme.titleLarge?.copyWith(fontSize: 18))),
          const SizedBox(height: 12),
        ],
        if (widget.section == RuntimeConfigSection.rules) ...[
          SizedBox(
              width: double.infinity,
              child: Wrap(
                  alignment: WrapAlignment.spaceBetween,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  runSpacing: 8,
                  spacing: 8,
                  children: [
                    Semantics(
                      header: true,
                      child: Text(t.netpilotRules,
                          style: theme.textTheme.titleLarge
                              ?.copyWith(fontSize: 18, height: 1.42)),
                    ),
                    Semantics(
                      identifier: runtimeRuleEditorSemanticsIdentifier,
                      button: true,
                      child: FilledButton.icon(
                        onPressed: widget.busy ? null : _createRule,
                        icon: const Icon(Icons.add_road_outlined),
                        label: Text(t.newRule),
                      ),
                    ),
                  ])),
          const SizedBox(height: 14),
        ],
        if (widget.section == RuntimeConfigSection.combined) ...[
          Row(
            children: [
              Expanded(
                child: Text(
                  t.netpilotRules,
                  style: Theme.of(context).textTheme.titleMedium,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              if (action.isRunning)
                FilledButton.icon(
                  onPressed: widget.onOpenDiagnostics,
                  icon: const Icon(Icons.speed_outlined),
                  label: Text(t.pathDiagnostics),
                )
              else
                FilledButton.icon(
                  onPressed: action.canStart ? widget.onStartTunnel : null,
                  icon: action.isPending
                      ? const SizedBox.square(
                          dimension: 18,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : Icon(startTunnelIcon(action)),
                  label: Text(startTunnelLabel(t, action)),
                ),
              if (action.hasCancelableStart || action.isError)
                OutlinedButton.icon(
                  onPressed:
                      action.canRunSecondaryAction ? widget.onStopTunnel : null,
                  icon: Icon(secondaryTunnelIcon(action)),
                  label: Text(secondaryTunnelLabel(t, action)),
                ),
              OutlinedButton.icon(
                onPressed: widget.busy ? null : widget.onClearCache,
                icon: const Icon(Icons.cleaning_services_outlined),
                label: Text(t.clearCache),
              ),
            ],
          ),
          if (action.isPending || action.isError || showRuntimeAttention) ...[
            const SizedBox(height: 8),
            TunnelStatusPanel(
              status: widget.tunnelStatus,
              healthState: diagnosticStateKey,
            ),
            if (widget.tunnelStatus.runtime.hasEvidence ||
                widget.hostDiagnostics?.hasDiagnostics == true) ...[
              const SizedBox(height: 8),
              TunnelDiagnosticsMetrics(
                status: widget.tunnelStatus,
                hostDiagnostics: widget.hostDiagnostics,
                profileName: widget.profile?.sourceName ?? '',
              ),
            ],
            const SizedBox(height: 8),
            if (action.hasCancelableStart || action.isError)
              TunnelAttentionPanel(
                status: widget.tunnelStatus,
                hostDiagnostics: widget.hostDiagnostics,
                onExportDiagnostics: widget.onExportDiagnostics,
                onOpenAppSettings: widget.onOpenAppSettings,
                onOpenBatterySettings: widget.onOpenBatterySettings,
              )
            else
              RuntimeAttentionPanel(
                state: diagnosticStateKey,
                status: widget.tunnelStatus,
                hostDiagnostics: widget.hostDiagnostics,
                onExportDiagnostics: widget.onExportDiagnostics,
                onOpenBatterySettings: widget.onOpenBatterySettings,
              ),
          ],
        ],
        if (widget.section != RuntimeConfigSection.rules) ...[
          RuntimePolicyPanel(
            config: config,
            smartRouting: widget.smartRouting,
            busy: widget.busy,
            onPolicyChanged: widget.onPolicyChanged,
            onSmartRoutingChanged: widget.onSmartRoutingChanged,
          ),
          const SizedBox(height: 20),
          AdaptiveRoutingStatusCard(
            runtimeConfig: config,
            tunnelStatus: widget.tunnelStatus,
            busy: widget.busy,
            smartRouting: widget.smartRouting,
            advanced: true,
            onReviewMigration: widget.onReviewRoutingMigration,
          ),
        ],
        if (widget.section != RuntimeConfigSection.policy) ...[
          if (widget.section == RuntimeConfigSection.combined)
            const Divider(height: 24),
          if (widget.section == RuntimeConfigSection.rules) ...[
            if (config.ruleOverlays.isEmpty)
              Padding(
                padding: const EdgeInsets.only(bottom: 12),
                child: Text(t.noNetpilotRulesBody,
                    style: theme.textTheme.bodyMedium?.copyWith(
                        height: 1.6,
                        color: theme.colorScheme.onSurfaceVariant)),
              )
            else ...[
              Text(
                t.existingRules(config.ruleOverlays.length),
                style: Theme.of(context).textTheme.titleSmall,
              ),
              const SizedBox(height: 8),
              for (final rule in config.ruleOverlays)
                RuleOverlayExplanationTile(
                  rule: rule,
                  busy: widget.busy,
                  onEditRule: widget.onEditRule,
                  onReviewRule: widget.onReviewRule,
                  onDeleteRule: widget.onDeleteRule,
                ),
            ],
          ],
          if (widget.section == RuntimeConfigSection.combined) ...[
            Semantics(
              identifier: runtimeRuleEditorSemanticsIdentifier,
              button: true,
              child: Align(
                alignment: Alignment.centerRight,
                child: FilledButton.tonalIcon(
                  onPressed: widget.busy ? null : _createRule,
                  icon: const Icon(Icons.add_road_outlined),
                  label: Text(t.newRule),
                ),
              ),
            ),
          ],
          if (widget.section != RuntimeConfigSection.rules &&
              config.ruleOverlays.isNotEmpty) ...[
            const Divider(height: 24),
            for (final rule in config.ruleOverlays)
              RuleOverlayExplanationTile(
                rule: rule,
                busy: widget.busy,
                onEditRule: widget.onEditRule,
                onReviewRule: widget.onReviewRule,
                onDeleteRule: widget.onDeleteRule,
              ),
          ],
          if (widget.section == RuntimeConfigSection.rules)
            _RulesEffectiveLayersDetails(
              layers: runtimeOverview(
                config: config,
                smartRouting: widget.smartRouting,
              ).layers,
              children: [
                if (hasLearningData)
                  Align(
                    alignment: Alignment.centerRight,
                    child: OutlinedButton.icon(
                      onPressed: widget.busy ? null : widget.onClearCache,
                      icon: const Icon(Icons.cleaning_services_outlined),
                      label: Text(t.clearCache),
                    ),
                  ),
                ..._learningRecords(context),
              ],
            ),
          if (widget.section == RuntimeConfigSection.combined)
            ..._learningRecords(context),
        ],
      ],
    );
    if (widget.section == RuntimeConfigSection.combined) {
      return ExperienceSection(
          child: Padding(padding: const EdgeInsets.all(14), child: contents));
    }
    return LayoutBuilder(builder: (context, constraints) {
      final layout = AtlasPageLayout(constraints.maxWidth);
      return Material(
        color: theme.colorScheme.surfaceContainerLowest,
        borderRadius: BorderRadius.circular(layout.radius),
        child: Padding(
          padding: EdgeInsets.symmetric(
            horizontal: layout.cardInset,
            vertical: layout.cardVertical,
          ),
          child: contents,
        ),
      );
    });
  }

  List<Widget> _learningRecords(BuildContext context) {
    final config = widget.config;
    final t = context.t;
    return [
      if (config.decisionCache.isNotEmpty) ...[
        const Divider(height: 24),
        Text(
          t.decisionCache,
          style: Theme.of(context).textTheme.titleSmall,
        ),
        for (final cache in config.decisionCache.take(5))
          DecisionCacheExplanation(
            cache: cache,
            busy: widget.busy,
            onClear: () => widget.onClearCacheEntry(cache),
          ),
      ],
      if (config.changeHistory.isNotEmpty) ...[
        const Divider(height: 24),
        RuntimeChangeHistoryPanel(
          changes: config.changeHistory,
          coverage: config.changeHistoryCoverage,
          ruleOverlays: config.ruleOverlays,
          decisionCache: config.decisionCache,
          busy: widget.busy,
          onPolicyChanged: widget.onPolicyChanged,
          onAddRule: widget.onAddRule,
          onEditRule: widget.onEditRule,
          onDeleteRule: widget.onDeleteRule,
          onClearCache: widget.onClearCache,
          onClearCacheEntry: widget.onClearCacheEntry,
          onRestoreDecisionCache: widget.onRestoreDecisionCache,
        ),
      ],
    ];
  }

  void _createRule() {
    widget.onReviewAndAddRule(
      RuleOverlayDraft(
        kind: 'DOMAIN-SUFFIX',
        value: '',
        strategy: 'balanced',
        candidatePaths: widget.config.availablePaths
            .take(runtimePolicyPathLimit)
            .toList(growable: false),
      ),
    );
  }
}

class _RulesEffectiveLayersDetails extends StatelessWidget {
  const _RulesEffectiveLayersDetails(
      {required this.layers, required this.children});

  final List<EffectiveLayer> layers;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Semantics(
      identifier: runtimeRulesEffectiveLayersSemanticsIdentifier,
      container: true,
      child: ExpansionTile(
        tilePadding: EdgeInsets.zero,
        minTileHeight: 62,
        shape: const Border(),
        collapsedShape: const Border(),
        leading: Container(
          height: 38,
          width: 38,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(13),
            color: Theme.of(context).colorScheme.primaryContainer,
          ),
          child: Icon(Icons.layers_outlined,
              size: 22, color: Theme.of(context).colorScheme.primary),
        ),
        title: Text(t.effectiveLayers),
        subtitle: Text(t.decisionCache),
        childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
        children: [
          EffectiveLayersPanel(layers: layers, showTitle: false),
          ...children,
        ],
      ),
    );
  }
}
