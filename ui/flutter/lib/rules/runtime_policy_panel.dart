import 'dart:convert';

import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/connection_choice_field.dart';
import '../diagnostics/runtime_overview.dart';
import '../widgets/presentation.dart';
import 'path_order_editor.dart';
import 'routing_intervention_panel.dart';
import 'routing_layout.dart';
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
const runtimePolicySwitchScopeSemanticsIdentifier =
    'netpilot.policy.switch_scope';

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
    // Editable identity is stable across telemetry-only polling. Older Hosts
    // without it retain their original full StateVersion fence.
    final selectionAuthority = jsonEncode([
      config.profileId,
      config.stateVersion.lineage,
      config.configurationRevision,
      if (config.configurationRevision.isEmpty) config.stateVersion.generation,
      widget.smartRouting,
      policy.toJson(),
      config.availablePaths.map((path) => path.key).toList(),
    ]);
    final proxyPath = firstNonDirectPath(config.availablePaths);
    final options = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          value: widget.smartRouting,
          onChanged: widget.busy ? null : widget.onSmartRoutingChanged,
          title: Text(t.smartRouting),
          subtitle: Text(
            widget.smartRouting
                ? (t.isZh
                    ? '原配置规则默认决定出口；仅已明确授权的范围可自动调整新连接。'
                    : 'Original profile rules control routing by default; only explicitly authorized scopes may adapt new connections.')
                : (t.isZh
                    ? '仅使用导入配置的规则。'
                    : 'Use only the imported profile rules.'),
          ),
        ),
        SwitchListTile(
          contentPadding: EdgeInsets.zero,
          value: policy.enabled,
          onChanged: widget.busy
              ? null
              : (value) => _submitPolicy(policy.copyWith(enabled: value)),
          title: Text(t.netpilotOverride),
          subtitle: Text(
            !widget.smartRouting
                ? (t.isZh
                    ? '偏好已保存；开启选路后也仅在已明确授权的范围内生效。'
                    : 'Preference saved; when routing is on, it still applies only within explicitly authorized scopes.')
                : policy.enabled
                    ? (t.isZh
                        ? '仅在已明确授权的范围内，依据获准探测和真实连接样本调整顺序。'
                        : 'Reorder only within explicitly authorized scopes, using authorized probes and real connection observations.')
                    : (t.isZh
                        ? '仅在已明确授权的范围内保持候选顺序；候选名单不是授权。'
                        : 'Keep candidate order only within explicitly authorized scopes; a candidate list is not authorization.'),
          ),
        ),
        _PolicySwitchScope(),
        const SizedBox(height: NetPilotSpacing.md),
        Align(
          alignment: Alignment.centerLeft,
          child: Text(
            t.isZh ? '快速设置候选顺序' : 'Set candidate order',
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
        ConnectionChoiceField<String>(
          selectionAuthority: selectionAuthority,
          initialValue: runtimePolicyStrategyOptions.contains(policy.strategy)
              ? policy.strategy
              : 'balanced',
          decoration: InputDecoration(
            labelText: t.selectionStrategy,
            border: const OutlineInputBorder(),
          ),
          items: [
            for (final strategy in runtimePolicyStrategyOptions)
              ConnectionChoiceOption(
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
        ConnectionChoiceField<int>(
          selectionAuthority: selectionAuthority,
          initialValue: ruleCacheTtlOptions.contains(policy.cacheTtlSeconds)
              ? policy.cacheTtlSeconds
              : 604800,
          decoration: InputDecoration(
            labelText: t.cacheTtl,
            border: const OutlineInputBorder(),
          ),
          items: [
            for (final seconds in ruleCacheTtlOptions)
              ConnectionChoiceOption(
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
      ],
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        RoutingColumns(
          primary: options,
          secondary: PathOrderEditor(
            selectionAuthority: selectionAuthority,
            paths: config.availablePaths,
            selectedPaths: policy.candidatePaths,
            enabled: !widget.busy,
            onChanged: (paths) => _submitPolicyPaths(policy, paths),
          ),
        ),
        const SizedBox(height: 18),
        RoutingInterventionPanel(
          config: config,
          smartRouting: widget.smartRouting,
        ),
        const SizedBox(height: NetPilotSpacing.md),
        _EffectiveLayersDetails(
          layers: runtimeOverview(
            config: config,
            smartRouting: widget.smartRouting,
          ).layers,
        ),
        const SizedBox(height: 12),
        _ExpertPolicyParameters(
          selectionAuthority: selectionAuthority,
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

/// Keep the effect of each control beside it; expose the complete boundaries
/// separately so large text does not turn each switch into an explanation page.
class _PolicySwitchScope extends StatelessWidget {
  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Semantics(
      identifier: runtimePolicySwitchScopeSemanticsIdentifier,
      container: true,
      child: ExpansionTile(
        tilePadding: EdgeInsets.zero,
        childrenPadding: const EdgeInsets.only(bottom: NetPilotSpacing.sm),
        title: Text(t.isZh ? '开关作用与边界' : 'What these switches control'),
        children: [
          Align(
            alignment: Alignment.centerLeft,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(t.smartRouting,
                    style: Theme.of(context).textTheme.labelLarge),
                const SizedBox(height: NetPilotSpacing.xxs),
                Text(t.smartRoutingBody),
                const SizedBox(height: NetPilotSpacing.sm),
                Text(t.netpilotOverride,
                    style: Theme.of(context).textTheme.labelLarge),
                const SizedBox(height: NetPilotSpacing.xxs),
                Text(t.netpilotOverrideBody),
              ],
            ),
          ),
        ],
      ),
    );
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
    required this.selectionAuthority,
    required this.policy,
    required this.busy,
    required this.onChanged,
  });

  final RuntimePolicyView policy;
  final bool busy;
  final ValueChanged<RuntimePolicyView> onChanged;
  final Object selectionAuthority;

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
            ConnectionChoiceField<String>(
              selectionAuthority: selectionAuthority,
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
                  ConnectionChoiceOption(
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
                final threshold = ConnectionChoiceField<int>(
                  selectionAuthority: selectionAuthority,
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
                      ConnectionChoiceOption(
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
                final timeout = ConnectionChoiceField<int>(
                  selectionAuthority: selectionAuthority,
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
                      ConnectionChoiceOption(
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
            ConnectionChoiceField<String>(
              selectionAuthority: selectionAuthority,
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
                  ConnectionChoiceOption(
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
            ConnectionChoiceField<int>(
              selectionAuthority: selectionAuthority,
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
                  ConnectionChoiceOption(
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
