import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/experience_components.dart';

class Metric extends StatelessWidget {
  const Metric(
      {super.key,
      required this.label,
      required this.value,
      this.wrapValue = false});

  final String label;
  final String value;
  final bool wrapValue;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return Container(
      constraints: const BoxConstraints(
        minHeight: 40,
        maxWidth: 200,
      ),
      padding: const EdgeInsets.symmetric(
        horizontal: 10,
        vertical: 6,
      ),
      decoration: BoxDecoration(
        color: colors.surfaceContainerLow,
        border: Border.all(color: colors.outlineVariant),
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            label,
            style: theme.textTheme.labelSmall?.copyWith(
              color: colors.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 2),
          Text(
            value,
            style: theme.textTheme.titleSmall,
            overflow: wrapValue ? TextOverflow.clip : TextOverflow.ellipsis,
            maxLines: wrapValue ? null : 1,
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
            leading: const ExperienceIconTile(
              Icons.hub_outlined,
              tone: ExperienceTone.action,
              size: 34,
            ),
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
    this.onDismiss,
  });

  final String message;
  final bool isError;
  final VoidCallback? onDismiss;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final accent = isError ? colors.error : colors.primary;
    return Container(
      margin: const EdgeInsets.only(bottom: 12),
      padding: EdgeInsets.symmetric(
        horizontal: NetPilotSpacing.sm,
        vertical: onDismiss == null ? 11 : 4,
      ),
      decoration: BoxDecoration(
        color: isError
            ? colors.errorContainer
            : Color.lerp(
                colors.surfaceContainerLowest, colors.primaryContainer, .55),
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
        border: Border.all(
          color: isError
              ? NetPilotTheme.problemBorder
              : colors.primary.withValues(alpha: .22),
        ),
      ),
      child: Row(
        crossAxisAlignment: onDismiss == null
            ? CrossAxisAlignment.start
            : CrossAxisAlignment.center,
        children: [
          Icon(
            isError ? Icons.error_outline_rounded : Icons.info_outline_rounded,
            size: 20,
            color: accent,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              message,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: isError ? colors.onErrorContainer : colors.onSurface,
                  ),
            ),
          ),
          if (onDismiss != null)
            IconButton(
              key: const Key('dismiss-operation-error'),
              tooltip: context.t.close,
              onPressed: onDismiss,
              color: colors.onErrorContainer,
              icon: const Icon(Icons.close_rounded, size: 20),
            ),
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
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(NetPilotSpacing.md),
      decoration: BoxDecoration(
        color: NetPilotTheme.cautionSurface,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
        border: Border.all(color: NetPilotTheme.cautionBorder),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const Icon(
                Icons.warning_amber_rounded,
                size: 19,
                color: NetPilotTheme.caution,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  title,
                  style: Theme.of(context).textTheme.titleSmall?.copyWith(
                        color: NetPilotTheme.caution,
                      ),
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
