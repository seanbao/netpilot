import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/runtime_overview.dart';
import '../widgets/presentation.dart';
import 'path_order_editor.dart';
import 'routing_intervention_panel.dart';
import 'rule_overlay_editor.dart';
import 'runtime_policy_editor.dart';

const runtimePolicySuspectThresholdOptions = <int>[
  1,
  2,
  3,
  5,
];

const runtimePolicyProbeTimeoutOptions = <int>[
  3000,
  5000,
  10000,
  15000,
];

const runtimePolicyProbeExpectedOptions = <String>[
  'auto',
  '204',
  '200-399',
  '200-599',
];

const runtimePolicyLogLevelOptions = <String>[
  'error',
  'info',
  'debug',
];

const runtimePolicyBandwidthBytesOptions = <int>[
  128 * 1024,
  512 * 1024,
  2 * 1024 * 1024,
  8 * 1024 * 1024,
];

const runtimePolicyStrategyOptions = <String>[
  'balanced',
  'latency_first',
  'bandwidth_first',
  'manual_order',
  'sticky',
];

const runtimePolicyExpertParametersSemanticsIdentifier =
    'netpilot.policy.expert_parameters';
const runtimePolicyEffectiveLayersSemanticsIdentifier =
    'netpilot.policy.effective_layers';

class RuntimePolicyPanel extends StatefulWidget {
  const RuntimePolicyPanel({
    super.key,
    required this.config,
    required this.smartRouting,
    required this.busy,
    required this.onPolicyChanged,
    this.onSmartRoutingChanged,
  });

  final RuntimeConfigView config;
  final bool smartRouting;
  final bool busy;
  final ValueChanged<RuntimePolicyView> onPolicyChanged;
  final ValueChanged<bool>? onSmartRoutingChanged;

  @override
  State<RuntimePolicyPanel> createState() => _RuntimePolicyPanelState();
}

class _RuntimePolicyPanelState extends State<RuntimePolicyPanel> {
  String? _validationErrorKey;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final config = widget.config;
    final policy = config.runtimePolicy;
    final proxyPath = firstNonDirectPath(config.availablePaths);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          value: widget.smartRouting,
          onChanged: widget.busy ? null : widget.onSmartRoutingChanged,
          title: Text(t.smartRouting),
          subtitle: Text(t.smartRoutingBody),
        ),
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          value: policy.enabled,
          onChanged: widget.busy
              ? null
              : (value) => _submitPolicy(policy.copyWith(enabled: value)),
          title: Text(t.netpilotOverride),
          subtitle: Text(t.netpilotOverrideBody),
        ),
        const SizedBox(height: NetPilotSpacing.sm),
        RoutingInterventionPanel(
          config: config,
          smartRouting: widget.smartRouting,
        ),
        const SizedBox(height: NetPilotSpacing.md),
        Align(
          alignment: Alignment.centerLeft,
          child: Text(
            t.commonPolicies,
            style: Theme.of(context).textTheme.labelLarge,
          ),
        ),
        const SizedBox(height: 8),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            OutlinedButton.icon(
              onPressed: widget.busy || proxyPath == null
                  ? null
                  : () => _applyFallbackPolicy(directFirst: true),
              icon: const Icon(Icons.call_split_outlined),
              label: Text(t.directThenProxy),
            ),
            OutlinedButton.icon(
              onPressed: widget.busy || proxyPath == null
                  ? null
                  : () => _applyFallbackPolicy(directFirst: false),
              icon: const Icon(Icons.swap_horiz_outlined),
              label: Text(t.proxyThenDirect),
            ),
          ],
        ),
        const SizedBox(height: 12),
        DropdownButtonFormField<String>(
          isExpanded: true,
          initialValue: runtimePolicyStrategyOptions.contains(policy.strategy)
              ? policy.strategy
              : 'balanced',
          decoration: InputDecoration(
            labelText: t.selectionStrategy,
            border: const OutlineInputBorder(),
          ),
          items: [
            for (final strategy in runtimePolicyStrategyOptions)
              DropdownMenuItem(
                value: strategy,
                child: Text(t.strategy(strategy)),
              ),
          ],
          onChanged: widget.busy
              ? null
              : (value) {
                  if (value == null) return;
                  _submitPolicy(policy.copyWith(strategy: value));
                },
        ),
        const SizedBox(height: 8),
        DropdownButtonFormField<int>(
          isExpanded: true,
          initialValue: ruleCacheTtlOptions.contains(policy.cacheTtlSeconds)
              ? policy.cacheTtlSeconds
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
              : (value) {
                  if (value == null) return;
                  _submitPolicy(policy.copyWith(cacheTtlSeconds: value));
                },
        ),
        const SizedBox(height: 8),
        PathOrderEditor(
          paths: config.availablePaths,
          selectedPaths: policy.candidatePaths,
          enabled: !widget.busy,
          onChanged: (paths) => _submitPolicyPaths(policy, paths),
        ),
        const SizedBox(height: 12),
        _EffectiveLayersDetails(
          layers: runtimeOverview(
            config: config,
            smartRouting: widget.smartRouting,
          ).layers,
        ),
        const SizedBox(height: 12),
        _ExpertPolicyParameters(
          policy: policy,
          busy: widget.busy,
          onChanged: _submitPolicy,
        ),
        if (_validationErrorKey != null) ...[
          const SizedBox(height: 8),
          StatusBanner(
            message: _validationMessage(context),
            isError: true,
          ),
        ],
      ],
    );
  }

  void _submitPolicy(RuntimePolicyView policy) {
    setState(() => _validationErrorKey = null);
    if (runtimePoliciesEqual(policy, widget.config.runtimePolicy)) {
      return;
    }
    widget.onPolicyChanged(policy);
  }

  void _submitPolicyPaths(
    RuntimePolicyView policy,
    List<PathRefView> paths,
  ) {
    final result = buildRuntimePolicyWithCandidatePaths(
      policy: policy,
      selectedPaths: paths,
      availablePaths: widget.config.availablePaths,
    );
    final nextPolicy = result.policy;
    if (nextPolicy == null) {
      setState(() {
        _validationErrorKey = result.error?.validationKey ?? 'paths';
      });
      return;
    }
    _submitPolicy(nextPolicy);
  }

  void _applyFallbackPolicy({required bool directFirst}) {
    final result = buildDirectProxyFallbackPolicy(
      policy: widget.config.runtimePolicy,
      availablePaths: widget.config.availablePaths,
      directFirst: directFirst,
    );
    final nextPolicy = result.policy;
    if (nextPolicy == null) {
      setState(() {
        _validationErrorKey = result.error?.validationKey ?? 'paths';
      });
      return;
    }
    _submitPolicy(nextPolicy);
  }

  String _validationMessage(BuildContext context) {
    final t = context.t;
    return switch (_validationErrorKey) {
      'paths' => t.globalPathRequired,
      _ => t.globalPathRequired,
    };
  }
}

class _EffectiveLayersDetails extends StatelessWidget {
  const _EffectiveLayersDetails({required this.layers});

  final List<EffectiveLayer> layers;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Semantics(
      identifier: runtimePolicyEffectiveLayersSemanticsIdentifier,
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

class _ExpertPolicyParameters extends StatelessWidget {
  const _ExpertPolicyParameters({
    required this.policy,
    required this.busy,
    required this.onChanged,
  });

  final RuntimePolicyView policy;
  final bool busy;
  final ValueChanged<RuntimePolicyView> onChanged;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Semantics(
      identifier: runtimePolicyExpertParametersSemanticsIdentifier,
      container: true,
      child: Card(
        margin: EdgeInsets.zero,
        child: ExpansionTile(
          leading: const Icon(Icons.settings_suggest_outlined),
          title: Text(t.expertParameters),
          subtitle: Text(t.expertParametersBody),
          childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
          children: [
            DropdownButtonFormField<String>(
              isExpanded: true,
              initialValue:
                  runtimePolicyLogLevelOptions.contains(policy.logLevel)
                      ? policy.logLevel
                      : 'error',
              decoration: InputDecoration(
                labelText: t.runtimeLogLevel,
                border: const OutlineInputBorder(),
              ),
              items: [
                for (final level in runtimePolicyLogLevelOptions)
                  DropdownMenuItem(
                    value: level,
                    child: Text(
                      t.runtimeLogLevelLabel(level),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
              ],
              onChanged: busy
                  ? null
                  : (value) {
                      if (value == null) return;
                      onChanged(policy.copyWith(logLevel: value));
                    },
            ),
            const SizedBox(height: 8),
            LayoutBuilder(
              builder: (context, constraints) {
                final stacked = constraints.maxWidth < 520 ||
                    MediaQuery.textScalerOf(context).scale(1) > 1.3;
                final threshold = DropdownButtonFormField<int>(
                  isExpanded: true,
                  initialValue: runtimePolicySuspectThresholdOptions.contains(
                    policy.suspectThreshold,
                  )
                      ? policy.suspectThreshold
                      : 2,
                  decoration: InputDecoration(
                    labelText: t.suspectThreshold,
                    border: const OutlineInputBorder(),
                  ),
                  items: [
                    for (final count in runtimePolicySuspectThresholdOptions)
                      DropdownMenuItem(
                        value: count,
                        child: Text(t.suspectThresholdLabel(count)),
                      ),
                  ],
                  onChanged: busy
                      ? null
                      : (value) {
                          if (value == null) return;
                          onChanged(policy.copyWith(suspectThreshold: value));
                        },
                );
                final timeout = DropdownButtonFormField<int>(
                  isExpanded: true,
                  initialValue: runtimePolicyProbeTimeoutOptions.contains(
                    policy.probeTimeoutMs,
                  )
                      ? policy.probeTimeoutMs
                      : 5000,
                  decoration: InputDecoration(
                    labelText: t.probeTimeout,
                    border: const OutlineInputBorder(),
                  ),
                  items: [
                    for (final milliseconds in runtimePolicyProbeTimeoutOptions)
                      DropdownMenuItem(
                        value: milliseconds,
                        child: Text(t.probeTimeoutLabel(milliseconds)),
                      ),
                  ],
                  onChanged: busy
                      ? null
                      : (value) {
                          if (value == null) return;
                          onChanged(policy.copyWith(probeTimeoutMs: value));
                        },
                );
                if (stacked) {
                  return Column(
                    children: [
                      threshold,
                      const SizedBox(height: 8),
                      timeout,
                    ],
                  );
                }
                return Row(
                  children: [
                    Expanded(child: threshold),
                    const SizedBox(width: 8),
                    Expanded(child: timeout),
                  ],
                );
              },
            ),
            const SizedBox(height: 8),
            DropdownButtonFormField<String>(
              isExpanded: true,
              initialValue: runtimePolicyProbeExpectedOptions.contains(
                policy.probeExpected,
              )
                  ? policy.probeExpected
                  : 'auto',
              decoration: InputDecoration(
                labelText: t.probeExpected,
                border: const OutlineInputBorder(),
              ),
              items: [
                for (final expected in runtimePolicyProbeExpectedOptions)
                  DropdownMenuItem(
                    value: expected,
                    child: Text(t.probeExpectedLabel(expected)),
                  ),
              ],
              onChanged: busy
                  ? null
                  : (value) {
                      if (value == null) return;
                      onChanged(policy.copyWith(probeExpected: value));
                    },
            ),
            const SizedBox(height: 8),
            DropdownButtonFormField<int>(
              isExpanded: true,
              initialValue: runtimePolicyBandwidthBytesOptions.contains(
                policy.bandwidthBytes,
              )
                  ? policy.bandwidthBytes
                  : 512 * 1024,
              decoration: InputDecoration(
                labelText: t.bandwidthBytes,
                border: const OutlineInputBorder(),
              ),
              items: [
                for (final bytes in runtimePolicyBandwidthBytesOptions)
                  DropdownMenuItem(
                    value: bytes,
                    child: Text(t.bandwidthBytesLabel(bytes)),
                  ),
              ],
              onChanged: busy
                  ? null
                  : (value) {
                      if (value == null) return;
                      onChanged(policy.copyWith(bandwidthBytes: value));
                    },
            ),
          ],
        ),
      ),
    );
  }
}

class EffectiveLayersPanel extends StatelessWidget {
  const EffectiveLayersPanel({
    super.key,
    required this.layers,
    this.showTitle = true,
  });

  final List<EffectiveLayer> layers;
  final bool showTitle;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (showTitle) ...[
          Text(
            t.effectiveLayers,
            style: Theme.of(context).textTheme.labelLarge,
          ),
          const SizedBox(height: 8),
        ],
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final layer in layers)
              _LayerPill(
                order: layer.order,
                label: _effectiveLayerLabel(t, layer.key),
                status: layer.status,
              ),
          ],
        ),
      ],
    );
  }
}

String _effectiveLayerLabel(AppStrings t, EffectiveLayerKey key) {
  return switch (key) {
    EffectiveLayerKey.fixedRuleOverlays => t.fixedRuleOverlays,
    EffectiveLayerKey.candidateRuleOverlays => t.candidateRuleOverlays,
    EffectiveLayerKey.importedStaticRules => t.staticRules,
    EffectiveLayerKey.runtimeRoutePlan => t.runtimeRoutePlanLayer,
    EffectiveLayerKey.engineDefaults => t.engineDefaults,
  };
}

class _LayerPill extends StatelessWidget {
  const _LayerPill({
    required this.order,
    required this.label,
    required this.status,
  });

  final int order;
  final String label;
  final EffectiveLayerStatus status;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final colors = Theme.of(context).colorScheme;
    final isEnabled = status == EffectiveLayerStatus.enabled;
    final statusText = switch (status) {
      EffectiveLayerStatus.enabled => t.enabled,
      EffectiveLayerStatus.disabled => t.disabled,
      EffectiveLayerStatus.empty => t.notGenerated,
    };
    return Container(
      constraints: const BoxConstraints(maxWidth: 220),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: isEnabled ? colors.secondaryContainer : colors.surface,
        border: Border.all(
          color: isEnabled ? colors.secondary : colors.outlineVariant,
        ),
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Text(
        '$order. $label · $statusText',
        overflow: TextOverflow.ellipsis,
        maxLines: 1,
        style: Theme.of(context).textTheme.bodySmall,
      ),
    );
  }
}
