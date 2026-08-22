import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';

class Metric extends StatelessWidget {
  const Metric({super.key, required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Container(
      constraints: const BoxConstraints(
        minHeight: NetPilotLayout.minimumTouchTarget,
        maxWidth: 200,
      ),
      padding: const EdgeInsets.symmetric(
        horizontal: NetPilotSpacing.sm,
        vertical: NetPilotSpacing.xs,
      ),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surfaceContainerLow,
        border: Border.all(color: Theme.of(context).colorScheme.outlineVariant),
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label, style: Theme.of(context).textTheme.labelSmall),
          Text(
            value,
            style: Theme.of(context).textTheme.titleSmall,
            overflow: TextOverflow.ellipsis,
            maxLines: 1,
          ),
        ],
      ),
    );
  }
}

class NodeList extends StatelessWidget {
  const NodeList({super.key, required this.nodes});

  final List<NodeView> nodes;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(t.nodeList, style: Theme.of(context).textTheme.titleMedium),
        const SizedBox(height: 4),
        Text(t.nodeListBody, style: Theme.of(context).textTheme.bodySmall),
        const SizedBox(height: 8),
        for (final node in nodes)
          ListTile(
            contentPadding: EdgeInsets.zero,
            leading: const Icon(Icons.hub_outlined),
            title: Text(node.displayName),
            subtitle: Text(
              t.nodeTechnicalSummary(node.type, node.endpointHash),
            ),
          ),
      ],
    );
  }
}

class StatusBanner extends StatelessWidget {
  const StatusBanner({
    super.key,
    required this.message,
    this.isError = false,
  });

  final String message;
  final bool isError;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return Container(
      margin: const EdgeInsets.only(bottom: 12),
      padding: const EdgeInsets.all(NetPilotSpacing.sm),
      decoration: BoxDecoration(
        color: isError ? colors.errorContainer : colors.secondaryContainer,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
        border: Border.all(
          color: isError ? colors.error : colors.outlineVariant,
        ),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            isError ? Icons.error_outline : Icons.info_outline,
            size: 20,
          ),
          const SizedBox(width: NetPilotSpacing.xs),
          Expanded(child: Text(message)),
        ],
      ),
    );
  }
}

String matchTitle(BuildContext context, String kind, String value) {
  final label = context.t.matchKindLabel(kind);
  final normalizedValue = value.trim();
  return normalizedValue.isEmpty ? label : '$label $normalizedValue';
}

class WarningList extends StatelessWidget {
  const WarningList({
    super.key,
    required this.title,
    required this.warnings,
  });

  final String title;
  final List<String> warnings;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(NetPilotSpacing.md),
      decoration: BoxDecoration(
        color: colors.tertiaryContainer,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
        border: Border.all(color: colors.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const Icon(Icons.warning_amber_outlined, size: 18),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  title,
                  style: Theme.of(context).textTheme.titleSmall,
                ),
              ),
            ],
          ),
          const SizedBox(height: 6),
          for (final warning in warnings.take(6))
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Text(context.t.profileWarning(warning)),
            ),
        ],
      ),
    );
  }
}

class ProfileArtifactPreviewPanel extends StatelessWidget {
  const ProfileArtifactPreviewPanel({super.key, required this.config});

  final String config;

  @override
  Widget build(BuildContext context) {
    final preview =
        config.length > 1200 ? '${config.substring(0, 1200)}\n...' : config;
    return InputDecorator(
      decoration: InputDecoration(
        border: const OutlineInputBorder(),
        labelText: context.t.previewArtifactConfig,
      ),
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxHeight: 220),
        child: SingleChildScrollView(
          key: const PageStorageKey('netpilot.profile_artifact_preview.scroll'),
          child: SelectableText(
            preview,
            style: const TextStyle(fontFamily: 'monospace', fontSize: 12),
          ),
        ),
      ),
    );
  }
}

class CompiledExecutionSummaryPanel extends StatelessWidget {
  const CompiledExecutionSummaryPanel({super.key, required this.summary});

  final MihomoExecutionSummaryView summary;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final metrics = [
      Metric(
        label: t.tunExecutionMode,
        value: switch (summary.tunExecutionMode) {
          TunnelTunExecutionModeView.hostExternalFd => t.hostExternalFdTun,
        },
      ),
      Metric(
        label: t.mihomoConfigTun,
        value: summary.configTunEnabled ? t.enabled : t.disabled,
      ),
      Metric(
        label: t.hostAutoRoute,
        value: summary.hostAutoRouteEnabled ? t.enabled : t.disabled,
      ),
      Metric(
        label: t.hostStrictRoute,
        value: summary.hostStrictRouteEnabled ? t.enabled : t.disabled,
      ),
      Metric(
        label: t.mihomoAutoRoute,
        value: summary.configAutoRouteEnabled ? t.enabled : t.disabled,
      ),
      Metric(
        label: t.mihomoStrictRoute,
        value: summary.configStrictRouteEnabled ? t.enabled : t.disabled,
      ),
      Metric(
        label: t.mihomoAutoDetectInterface,
        value: summary.configRouteAutoDetectInterfaceEnabled
            ? t.enabled
            : t.disabled,
      ),
      Metric(
        label: t.dnsHijack,
        value: summary.dnsHijackEnabled ? t.enabled : t.disabled,
      ),
      Metric(
        label: t.tunStackAndMtu,
        value: t.tunStackAndMtuValue(summary.tunStack, summary.tunMtu),
      ),
      Metric(
        label: t.firstMatchRuleTarget,
        value: summary.firstMatchRuleTarget ?? t.notConfigured,
      ),
      Metric(label: t.routeRuleCount, value: '${summary.routeRuleCount}'),
      Metric(label: t.nodes, value: '${summary.proxyCount}'),
      Metric(label: t.groups, value: '${summary.proxyGroupCount}'),
    ];
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(NetPilotSpacing.md),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surfaceContainerLow,
        border: Border.all(color: Theme.of(context).colorScheme.outlineVariant),
        borderRadius: BorderRadius.circular(NetPilotRadii.card),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(t.executionPreview,
              style: Theme.of(context).textTheme.titleMedium),
          const SizedBox(height: 8),
          Wrap(spacing: 8, runSpacing: 8, children: metrics),
        ],
      ),
    );
  }
}
