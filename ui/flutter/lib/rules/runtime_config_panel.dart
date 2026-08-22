import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/connection_readiness.dart';
import '../diagnostics/diagnostic_findings.dart';
import '../diagnostics/runtime_overview.dart';
import '../diagnostics/status_classifier.dart';
import '../widgets/tunnel_presentation.dart';
import '../home/adaptive_routing_status_card.dart';
import 'rule_overlay_dialog.dart';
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
      state: widget.tunnelStatus.lifecycle.state,
      session: widget.tunnelStatus.lifecycle.session,
      hasProfile: widget.profile != null,
      busy: widget.busy,
      stopInProgress: widget.stopInProgress,
      failureResolutionInProgress: widget.failureResolutionInProgress,
    );
    final diagnosticStateKey = diagnosticState(
      widget.tunnelStatus,
      null,
      runtimeConfig: widget.config,
    );
    final showRuntimeAttention =
        runtimeStatusNeedsAttention(diagnosticStateKey);
    final hasLearningData = config.decisionCache.isNotEmpty ||
        config.observations.isNotEmpty ||
        config.observationTotal > 0 ||
        config.metricSamples.isNotEmpty ||
        config.metricSampleTotal > 0;
    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (widget.section == RuntimeConfigSection.policy) ...[
              Text(
                t.policyAndPaths,
                style: Theme.of(context).textTheme.titleMedium,
              ),
              const SizedBox(height: 12),
            ],
            if (widget.section == RuntimeConfigSection.rules) ...[
              Text(
                t.netpilotRules,
                style: Theme.of(context).textTheme.titleMedium,
              ),
              const SizedBox(height: 8),
              _RulesEffectiveLayersDetails(
                layers: runtimeOverview(
                  config: config,
                  smartRouting: widget.smartRouting,
                ).layers,
              ),
              if (hasLearningData) ...[
                const SizedBox(height: 8),
                Align(
                  alignment: Alignment.centerRight,
                  child: OutlinedButton.icon(
                    onPressed: widget.busy ? null : widget.onClearCache,
                    icon: const Icon(Icons.cleaning_services_outlined),
                    label: Text(t.clearCache),
                  ),
                ),
              ],
              const SizedBox(height: 12),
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
                  if (action.isPending || action.isError)
                    OutlinedButton.icon(
                      onPressed: action.canRunSecondaryAction
                          ? widget.onStopTunnel
                          : null,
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
              if (action.isPending ||
                  action.isError ||
                  showRuntimeAttention) ...[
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
                if (action.isPending || action.isError)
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
              AdaptiveRoutingStatusCard(
                runtimeConfig: config,
                tunnelStatus: widget.tunnelStatus,
                busy: widget.busy,
                smartRouting: widget.smartRouting,
                advanced: true,
                onReviewMigration: widget.onReviewRoutingMigration,
              ),
              const SizedBox(height: 12),
              RuntimePolicyPanel(
                config: config,
                smartRouting: widget.smartRouting,
                busy: widget.busy,
                onPolicyChanged: widget.onPolicyChanged,
                onSmartRoutingChanged: widget.onSmartRoutingChanged,
              ),
            ],
            if (widget.section != RuntimeConfigSection.policy) ...[
              if (widget.section == RuntimeConfigSection.combined)
                const Divider(height: 24),
              if (widget.section == RuntimeConfigSection.rules) ...[
                if (config.ruleOverlays.isEmpty)
                  Card(
                    margin: EdgeInsets.zero,
                    child: ListTile(
                      leading: const Icon(Icons.rule_outlined),
                      title: Text(t.noNetpilotRules),
                      subtitle: Text(t.noNetpilotRulesBody),
                    ),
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
                const SizedBox(height: 12),
                Semantics(
                  identifier: runtimeRuleEditorSemanticsIdentifier,
                  button: true,
                  child: SizedBox(
                    width: double.infinity,
                    child: FilledButton.tonalIcon(
                      onPressed: widget.busy ? null : _createRule,
                      icon: const Icon(Icons.add_road_outlined),
                      label: Text(t.newRule),
                    ),
                  ),
                ),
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
            ],
          ],
        ),
      ),
    );
  }

  Future<void> _createRule() async {
    final t = context.t;
    final draft = await showRuleOverlayDraftDialog(
      context: context,
      title: t.newRule,
      submitLabel: t.addRule,
      availablePaths: widget.config.availablePaths,
      draft: RuleOverlayDraft(
        kind: 'DOMAIN-SUFFIX',
        value: '',
        strategy: 'balanced',
        candidatePaths: widget.config.availablePaths,
      ),
    );
    if (!mounted || draft == null) return;
    widget.onAddRule(draft);
  }
}

class _RulesEffectiveLayersDetails extends StatelessWidget {
  const _RulesEffectiveLayersDetails({required this.layers});

  final List<EffectiveLayer> layers;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Semantics(
      identifier: runtimeRulesEffectiveLayersSemanticsIdentifier,
      container: true,
      child: Card(
        margin: EdgeInsets.zero,
        child: ExpansionTile(
          leading: const Icon(Icons.layers_outlined),
          title: Text(t.effectiveLayers),
          subtitle: Text(t.effectiveLayersBody),
          childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
          children: [
            EffectiveLayersPanel(layers: layers, showTitle: false),
          ],
        ),
      ),
    );
  }
}
