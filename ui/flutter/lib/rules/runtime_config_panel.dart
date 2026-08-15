import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/connection_readiness.dart';
import '../diagnostics/diagnostic_findings.dart';
import '../diagnostics/runtime_overview.dart';
import '../diagnostics/status_classifier.dart';
import '../widgets/presentation.dart';
import '../widgets/tunnel_presentation.dart';
import '../home/adaptive_routing_status_card.dart';
import 'path_order_editor.dart';
import 'rule_overlay_editor.dart';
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
  final _ruleValueController = TextEditingController();
  String _ruleKind = 'DOMAIN-SUFFIX';
  String _ruleStrategy = 'balanced';
  int _ruleCacheTtlSeconds = 604800;
  String _rulePathMode = 'candidate';
  String? _ruleFixedPathKey;
  String? _ruleValidationErrorKey;
  bool _rulePathKeysInitialized = false;
  final List<String> _rulePathKeys = [];
  bool _ruleEditorOpen = false;

  @override
  void dispose() {
    _ruleValueController.dispose();
    super.dispose();
  }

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
    final diagnosticStateKey = diagnosticState(widget.tunnelStatus, null);
    final showRuntimeAttention =
        runtimeStatusNeedsAttention(diagnosticStateKey);
    final hasLearningData = config.decisionCache.isNotEmpty ||
        config.observations.isNotEmpty ||
        config.observationTotal > 0 ||
        config.metricSamples.isNotEmpty ||
        config.metricSampleTotal > 0;
    final availableKeys = config.availablePaths.map((path) => path.key).toSet();
    if (!_rulePathKeysInitialized && config.availablePaths.isNotEmpty) {
      _rulePathKeys.addAll(config.availablePaths.map((path) => path.key));
      _rulePathKeysInitialized = true;
    } else {
      _rulePathKeys.removeWhere((key) => !availableKeys.contains(key));
    }
    if (_ruleFixedPathKey == null ||
        !availableKeys.contains(_ruleFixedPathKey)) {
      _ruleFixedPathKey = config.availablePaths.isEmpty
          ? null
          : config.availablePaths.first.key;
    }
    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(12),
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
                  expanded: _ruleEditorOpen,
                  child: Card(
                    margin: EdgeInsets.zero,
                    child: ListTile(
                      leading: const Icon(Icons.add_road_outlined),
                      title: Text(t.newRule),
                      subtitle: Text(t.newRuleBody),
                      trailing: Icon(
                        _ruleEditorOpen ? Icons.expand_less : Icons.expand_more,
                      ),
                      onTap: widget.busy
                          ? null
                          : () => setState(
                                () => _ruleEditorOpen = !_ruleEditorOpen,
                              ),
                    ),
                  ),
                ),
                if (_ruleEditorOpen) const SizedBox(height: 12),
              ],
              if (widget.section != RuntimeConfigSection.rules ||
                  _ruleEditorOpen) ...[
                Row(
                  children: [
                    SizedBox(
                      width: 150,
                      child: DropdownButtonFormField<String>(
                        isExpanded: true,
                        initialValue: _ruleKind,
                        decoration: InputDecoration(
                          labelText: t.match,
                          border: const OutlineInputBorder(),
                        ),
                        items: [
                          DropdownMenuItem(
                            value: 'DOMAIN-SUFFIX',
                            child: Text(t.matchKindLabel('DOMAIN-SUFFIX')),
                          ),
                          DropdownMenuItem(
                            value: 'DOMAIN',
                            child: Text(t.matchKindLabel('DOMAIN')),
                          ),
                          DropdownMenuItem(
                            value: 'DOMAIN-KEYWORD',
                            child: Text(t.matchKindLabel('DOMAIN-KEYWORD')),
                          ),
                          DropdownMenuItem(
                            value: 'IP-CIDR',
                            child: Text(t.matchKindLabel('IP-CIDR')),
                          ),
                          DropdownMenuItem(
                            value: 'IP-CIDR6',
                            child: Text(t.matchKindLabel('IP-CIDR6')),
                          ),
                          DropdownMenuItem(
                            value: 'MATCH',
                            child: Text(t.matchKindLabel('MATCH')),
                          ),
                        ],
                        onChanged: widget.busy
                            ? null
                            : (value) => setState(() {
                                  _ruleKind = value!;
                                  _ruleValidationErrorKey = null;
                                }),
                      ),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: TextField(
                        controller: _ruleValueController,
                        enabled: !widget.busy && _ruleKind != 'MATCH',
                        decoration: InputDecoration(
                          labelText: t.value,
                          border: const OutlineInputBorder(),
                        ),
                        onChanged: (_) => setState(() {
                          _ruleValidationErrorKey = null;
                        }),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 8),
                Align(
                  alignment: Alignment.centerLeft,
                  child: Text(
                    t.rulePathMode,
                    style: Theme.of(context).textTheme.labelLarge,
                  ),
                ),
                const SizedBox(height: 4),
                Align(
                  alignment: Alignment.centerLeft,
                  child: SegmentedButton<String>(
                    segments: [
                      ButtonSegment(
                        value: 'candidate',
                        icon: const Icon(Icons.route_outlined),
                        label: Text(t.candidatePathMode),
                      ),
                      ButtonSegment(
                        value: 'fixed',
                        icon: const Icon(Icons.push_pin_outlined),
                        label: Text(t.fixedPathMode),
                      ),
                    ],
                    selected: {_rulePathMode},
                    onSelectionChanged: widget.busy
                        ? null
                        : (selected) => setState(() {
                              _rulePathMode = selected.first;
                              _ruleValidationErrorKey = null;
                            }),
                  ),
                ),
                const SizedBox(height: 8),
                if (_rulePathMode == 'candidate') ...[
                  DropdownButtonFormField<String>(
                    initialValue: _ruleStrategy,
                    decoration: InputDecoration(
                      labelText: t.ruleStrategy,
                      border: const OutlineInputBorder(),
                    ),
                    items: [
                      DropdownMenuItem(
                        value: 'balanced',
                        child: Text(t.strategy('balanced')),
                      ),
                      DropdownMenuItem(
                        value: 'latency_first',
                        child: Text(t.strategy('latency_first')),
                      ),
                      DropdownMenuItem(
                        value: 'bandwidth_first',
                        child: Text(t.strategy('bandwidth_first')),
                      ),
                      DropdownMenuItem(
                        value: 'manual_order',
                        child: Text(t.strategy('manual_order')),
                      ),
                      DropdownMenuItem(
                        value: 'sticky',
                        child: Text(t.strategy('sticky')),
                      ),
                    ],
                    onChanged: widget.busy
                        ? null
                        : (value) => setState(() => _ruleStrategy = value!),
                  ),
                  const SizedBox(height: 8),
                  DropdownButtonFormField<int>(
                    initialValue:
                        ruleCacheTtlOptions.contains(_ruleCacheTtlSeconds)
                            ? _ruleCacheTtlSeconds
                            : 604800,
                    decoration: InputDecoration(
                      labelText: t.cacheTtl,
                      border: const OutlineInputBorder(),
                    ),
                    items: [
                      for (final seconds in ruleCacheTtlOptions)
                        DropdownMenuItem(
                          value: seconds,
                          child: Text(t.cacheTtlLabel(seconds)),
                        ),
                    ],
                    onChanged: widget.busy
                        ? null
                        : (value) => setState(() {
                              if (value != null) {
                                _ruleCacheTtlSeconds = value;
                              }
                            }),
                  ),
                  const SizedBox(height: 8),
                  PathOrderEditor(
                    paths: config.availablePaths,
                    selectedPaths:
                        pathRefsForKeys(_rulePathKeys, config.availablePaths),
                    enabled: !widget.busy,
                    onChanged: (paths) => setState(() {
                      _rulePathKeys
                        ..clear()
                        ..addAll(paths.map((path) => path.key));
                      _ruleValidationErrorKey = null;
                    }),
                  ),
                ] else
                  DropdownButtonFormField<String>(
                    initialValue: _ruleFixedPathKey,
                    decoration: InputDecoration(
                      labelText: t.fixedPath,
                      border: const OutlineInputBorder(),
                    ),
                    items: [
                      for (final path in config.availablePaths)
                        DropdownMenuItem(
                          value: path.key,
                          child: Text(path.label),
                        ),
                    ],
                    onChanged: widget.busy
                        ? null
                        : (value) => setState(() {
                              _ruleFixedPathKey = value;
                              _ruleValidationErrorKey = null;
                            }),
                  ),
                const SizedBox(height: 8),
                if (_ruleValidationErrorKey != null) ...[
                  StatusBanner(
                    message: _ruleValidationMessage(context),
                    isError: true,
                  ),
                  const SizedBox(height: 8),
                ],
                Align(
                  alignment: Alignment.centerRight,
                  child: FilledButton.icon(
                    onPressed: widget.busy ? null : _submitRule,
                    icon: const Icon(Icons.add_road_outlined),
                    label: Text(t.addRule),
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

  void _submitRule() {
    final result = buildRuleOverlayDraft(
      kind: _ruleKind,
      value: _ruleValueController.text,
      pathMode: _rulePathMode,
      strategy: _ruleStrategy,
      cacheTtlSeconds: _ruleCacheTtlSeconds,
      candidatePathKeys: _rulePathKeys,
      fixedPathKey: _ruleFixedPathKey,
      availablePaths: widget.config.availablePaths,
    );
    final draft = result.draft;
    if (draft == null) {
      setState(() {
        _ruleValidationErrorKey = result.error?.validationKey ?? 'value';
      });
      return;
    }
    widget.onAddRule(draft);
    _ruleValueController.clear();
    setState(() {
      _ruleValidationErrorKey = null;
      if (widget.section == RuntimeConfigSection.rules) {
        _ruleEditorOpen = false;
      }
    });
  }

  String _ruleValidationMessage(BuildContext context) {
    final t = context.t;
    return switch (_ruleValidationErrorKey) {
      'paths' => t.rulePathRequired,
      'fixed_path' => t.fixedPathRequired,
      _ => t.ruleValueRequired,
    };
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
