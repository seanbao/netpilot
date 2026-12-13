import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/experience_components.dart';
import '../widgets/tunnel_presentation.dart';
import 'path_diagnostics_panel_model.dart';
import 'path_probe_state.dart' show defaultPathProbeUrl;
import 'runtime_session_scope.dart';

// An empty address asks the bridge to use its default probe URL.
String? _probeAddressError(String text, AppStrings t) {
  final value = text.trim();
  if (value.isEmpty) return null;
  final uri = Uri.tryParse(value);
  if (uri == null ||
      (uri.scheme != 'https' && uri.scheme != 'http') ||
      uri.host.isEmpty ||
      RegExp(r'\s').hasMatch(value)) {
    return t.isZh
        ? '请输入含域名或 IP 的 HTTP 或 HTTPS 地址'
        : 'Enter an HTTP or HTTPS URL with a host';
  }
  if (uri.hasPort && (uri.port < 1 || uri.port > 65535)) {
    return t.isZh ? '端口范围为 1 至 65535' : 'Use a port from 1 to 65535';
  }
  return null;
}

class PathDiagnosticsPanel extends StatelessWidget {
  const PathDiagnosticsPanel({
    super.key,
    required this.profile,
    this.runtimeConfig,
    this.evidenceScope,
    required this.busy,
    this.stopInProgress = false,
    this.failureResolutionInProgress = false,
    required this.tunnelStatus,
    required this.hostDiagnostics,
    required this.probeUrlController,
    required this.result,
    required this.onProbe,
    required this.onStartTunnel,
    required this.onStopTunnel,
    required this.exportingDiagnostics,
    required this.onExportDiagnostics,
    required this.onOpenAppSettings,
    required this.onOpenBatterySettings,
    this.showTunnelActions = true,
    this.showExportAction = true,
    this.onBackToOverview,
  });

  final ProfileView? profile;
  final RuntimeConfigView? runtimeConfig;
  final RuntimeSessionScope? evidenceScope;
  final bool busy;
  final bool stopInProgress;
  final bool failureResolutionInProgress;
  final TunnelStatusView tunnelStatus;
  final HostDiagnosticsView? hostDiagnostics;
  final TextEditingController probeUrlController;
  final PathProbeResultView? result;
  final VoidCallback onProbe;
  final VoidCallback onStartTunnel;
  final VoidCallback onStopTunnel;
  final bool exportingDiagnostics;
  final VoidCallback onExportDiagnostics;
  final VoidCallback onOpenAppSettings;
  final VoidCallback onOpenBatterySettings;
  final bool showTunnelActions;
  final bool showExportAction;
  final VoidCallback? onBackToOverview;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final panel = pathDiagnosticsPanelModel(
      profile: profile,
      runtimeConfig: runtimeConfig,
      evidenceScope: evidenceScope,
      busy: busy,
      stopInProgress: stopInProgress,
      failureResolutionInProgress: failureResolutionInProgress,
      tunnelStatus: tunnelStatus,
      result: result,
      exportingDiagnostics: exportingDiagnostics,
    );
    final action = panel.action;
    final probing =
        panel.primaryAction == PathDiagnosticsPrimaryActionKind.probePaths;
    final timings = panel.resultItems
        .where((item) => item.ok && item.delayMs >= 0)
        .map((item) => item.delayMs);
    final slowest = timings.fold(0, math.max);
    final fastest = timings.fold(slowest, math.min);
    return ExperienceSection(
      padding: const EdgeInsets.all(NetPilotSpacing.md),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          OverflowBar(
            alignment: MainAxisAlignment.spaceBetween,
            overflowAlignment: OverflowBarAlignment.start,
            spacing: 8,
            overflowSpacing: 4,
            children: [
              ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 250),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  spacing: 8,
                  children: [
                    const ExperienceIconTile(Icons.speed_outlined,
                        tone: ExperienceTone.action),
                    Flexible(
                        child: Semantics(
                            header: true,
                            child: Text(t.pathDiagnostics,
                                style:
                                    Theme.of(context).textTheme.titleMedium))),
                  ],
                ),
              ),
              Wrap(
                spacing: 6,
                runSpacing: 4,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  if (onBackToOverview != null)
                    Tooltip(
                      message:
                          t.isZh ? '返回诊断总览' : 'Back to diagnostics overview',
                      child: TextButton.icon(
                        key: const ValueKey('diagnostics-probe-overview'),
                        onPressed: onBackToOverview,
                        icon: const Icon(Icons.vertical_align_top_rounded,
                            size: 18),
                        label: Text(t.isZh ? '总览' : 'Overview'),
                      ),
                    ),
                  if (showExportAction)
                    OutlinedButton.icon(
                      onPressed: panel.exportDiagnosticsEnabled
                          ? onExportDiagnostics
                          : null,
                      icon: panel.exportDiagnosticsInProgress
                          ? const SizedBox.square(
                              dimension: 18,
                              child: CircularProgressIndicator(
                                strokeWidth: 2,
                              ),
                            )
                          : const Icon(Icons.ios_share_outlined),
                      label: Text(t.exportDiagnostics),
                    ),
                  if (probing || showTunnelActions)
                    ValueListenableBuilder<TextEditingValue>(
                        valueListenable: probeUrlController,
                        builder: (context, value, _) => FilledButton.icon(
                              onPressed: panel.primaryActionEnabled &&
                                      (!probing ||
                                          _probeAddressError(value.text, t) ==
                                              null)
                                  ? (probing
                                      ? () {
                                          FocusManager.instance.primaryFocus
                                              ?.unfocus();
                                          onProbe();
                                        }
                                      : onStartTunnel)
                                  : null,
                              icon: panel.primaryActionShowsProgress
                                  ? const SizedBox.square(
                                      dimension: 18,
                                      child: CircularProgressIndicator(
                                          strokeWidth: 2),
                                    )
                                  : Icon(probing
                                      ? Icons.speed_outlined
                                      : startTunnelIcon(action)),
                              label: Text(probing
                                  ? t.probePaths
                                  : startTunnelLabel(t, action)),
                            )),
                  if (showTunnelActions && panel.showSecondaryAction)
                    OutlinedButton.icon(
                      onPressed:
                          panel.secondaryActionEnabled ? onStopTunnel : null,
                      icon: Icon(secondaryTunnelIcon(action)),
                      label: Text(secondaryTunnelLabel(t, action)),
                    ),
                ],
              ),
            ],
          ),
          if (panel.showTunnelDetails) ...[
            // The full diagnostics page already owns the session and raw
            // runtime metrics. Keep the actionable recovery controls here.
            if (onBackToOverview == null) ...[
              const SizedBox(height: 8),
              TunnelStatusPanel(
                status: tunnelStatus,
                healthState: panel.diagnosticState,
              ),
              if (panel.showTunnelDiagnostics) ...[
                const SizedBox(height: 8),
                TunnelDiagnosticsMetrics(
                  status: tunnelStatus,
                  hostDiagnostics: hostDiagnostics,
                  profileName: profile?.sourceName ?? '',
                ),
              ],
            ],
            const SizedBox(height: 8),
            if (panel.attention == PathDiagnosticsAttentionKind.tunnel)
              TunnelAttentionPanel(
                status: tunnelStatus,
                hostDiagnostics: hostDiagnostics,
                onExportDiagnostics:
                    showExportAction ? onExportDiagnostics : null,
                onOpenAppSettings: onOpenAppSettings,
                onOpenBatterySettings: onOpenBatterySettings,
              )
            else if (panel.attention == PathDiagnosticsAttentionKind.runtime)
              RuntimeAttentionPanel(
                state: panel.diagnosticState,
                status: tunnelStatus,
                hostDiagnostics: hostDiagnostics,
                onExportDiagnostics:
                    showExportAction ? onExportDiagnostics : null,
                onOpenBatterySettings: onOpenBatterySettings,
              ),
          ],
          const SizedBox(height: 8),
          ValueListenableBuilder<TextEditingValue>(
              valueListenable: probeUrlController,
              builder: (context, value, _) => TextField(
                    controller: probeUrlController,
                    enableIMEPersonalizedLearning: false,
                    enableSuggestions: false,
                    autocorrect: false,
                    enabled: panel.probeInputEnabled,
                    decoration: InputDecoration(
                      labelText: t.probeUrl,
                      helperText: !action.isRunning
                          ? t.vpnRequired
                          : value.text.trim().isEmpty
                              ? (t.isZh
                                  ? '留空将探测默认地址'
                                  : 'Leave blank to probe the default URL')
                              : value.text.trim() != defaultPathProbeUrl
                                  ? (t.isZh
                                      ? '仅用于手动探测，自检和快捷测速仍使用默认地址'
                                      : 'Manual probes only. Self-tests and quick tests use the default URL.')
                                  : null,
                      errorText: _probeAddressError(value.text, t),
                      errorMaxLines: 3,
                      helperMaxLines: 3,
                      suffixIcon: value.text.isEmpty
                          ? null
                          : IconButton(
                              tooltip: t.isZh ? '清空探测地址' : 'Clear probe URL',
                              icon: const Icon(Icons.close_rounded),
                              onPressed: panel.probeInputEnabled
                                  ? probeUrlController.clear
                                  : null,
                            ),
                      border: const OutlineInputBorder(),
                    ),
                    keyboardType: TextInputType.url,
                    textInputAction: TextInputAction.go,
                    onSubmitted: (_) {
                      if (probing &&
                          panel.primaryActionEnabled &&
                          _probeAddressError(probeUrlController.text, t) ==
                              null) {
                        onProbe();
                      }
                    },
                  )),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              ActionChip(
                avatar: const Icon(Icons.bolt_outlined, size: 18),
                label: Text(t.probePresetCloudflare),
                onPressed: panel.probePresetEnabled
                    ? () {
                        FocusManager.instance.primaryFocus?.unfocus();
                        probeUrlController.text = defaultPathProbeUrl;
                      }
                    : null,
              ),
              ActionChip(
                avatar: const Icon(Icons.language_outlined, size: 18),
                label: Text(t.probePresetBaidu),
                onPressed: panel.probePresetEnabled
                    ? () {
                        FocusManager.instance.primaryFocus?.unfocus();
                        probeUrlController.text = 'https://www.baidu.com';
                      }
                    : null,
              ),
              ActionChip(
                avatar: const Icon(Icons.public_outlined, size: 18),
                label: Text(t.probePresetExample),
                onPressed: panel.probePresetEnabled
                    ? () {
                        FocusManager.instance.primaryFocus?.unfocus();
                        probeUrlController.text = 'https://example.com';
                      }
                    : null,
              ),
            ],
          ),
          ExperienceAnimatedSize(
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                if (result != null) ...[
                  const SizedBox(height: 8),
                  _ProbeResultHeading(
                    controller: probeUrlController,
                    result: result!,
                    editable: panel.probeInputEnabled,
                    passed: panel.resultCoverage!.okCount,
                  ),
                  const SizedBox(height: 8),
                  Wrap(
                    runSpacing: 5,
                    spacing: 16,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      Text(
                        t.pathProbeSampleStatus(
                          recordSamples: result!.recordSamples,
                          samplesRecorded: result!.samplesRecorded,
                          sampleCount: result!.sampleCount,
                          sampleError: result!.sampleError,
                        ),
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                      Text(
                        t.routingCacheStatus(
                          cacheUpdated: result!.cacheUpdated,
                          reloadRequested: result!.reloadRequested,
                        ),
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                    ],
                  ),
                  if (panel.resultCoverage?.incomplete == true) ...[
                    const SizedBox(height: 8),
                    Container(
                      width: double.infinity,
                      padding: const EdgeInsets.all(NetPilotSpacing.sm),
                      decoration: BoxDecoration(
                        color: Theme.of(context).colorScheme.tertiaryContainer,
                        borderRadius:
                            BorderRadius.circular(NetPilotRadii.control),
                      ),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Icon(
                            Icons.warning_amber_outlined,
                            color: Theme.of(context).colorScheme.tertiary,
                          ),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Text(
                              t.diagnosticPathTruncated(
                                panel.resultCoverage!.okCount,
                                panel.resultCoverage!.returnedCount,
                                panel.resultCoverage!.totalCount,
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                  const SizedBox(height: 8),
                  for (final item in panel.resultItems)
                    Padding(
                      key: ValueKey((item.path.key, item.tag)),
                      padding: const EdgeInsets.only(bottom: 6),
                      child: _ProbeMeasurement(
                        item: item,
                        fastest: fastest,
                        slowest: slowest,
                      ),
                    ),
                  Wrap(
                    spacing: 16,
                    runSpacing: 4,
                    children: [
                      Text(
                        '${t.pathSource}: ${t.pathSourceLabel(result!.pathSource)}',
                        style: Theme.of(context).textTheme.bodySmall?.copyWith(
                            color:
                                Theme.of(context).colorScheme.onSurfaceVariant),
                      ),
                      if (result!.expected.isNotEmpty)
                        Text(
                          '${t.probeExpected}: ${result!.expected}',
                          style: Theme.of(context)
                              .textTheme
                              .bodySmall
                              ?.copyWith(
                                  color: Theme.of(context)
                                      .colorScheme
                                      .onSurfaceVariant),
                        ),
                    ],
                  ),
                ]
              ])),
        ],
      ),
    );
  }
}

class _ProbeResultHeading extends StatelessWidget {
  const _ProbeResultHeading({
    required this.controller,
    required this.result,
    required this.editable,
    required this.passed,
  });

  final TextEditingController controller;
  final PathProbeResultView result;
  final bool editable;
  final int passed;

  @override
  Widget build(BuildContext context) {
    final zh = context.t.isZh;
    final theme = Theme.of(context);
    final returned = result.results.length;
    return ValueListenableBuilder<TextEditingValue>(
      valueListenable: controller,
      builder: (context, value, child) {
        final changed =
            result.url.isNotEmpty && result.url != value.text.trim();
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: 6,
          children: [
            const Divider(height: 8),
            Wrap(
              alignment: WrapAlignment.spaceBetween,
              runSpacing: 6,
              spacing: 8,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                Text(zh ? '上次探测' : 'Last probe',
                    style: theme.textTheme.titleMedium),
                ExperienceStatusPill(
                  tone: returned == 0
                      ? ExperienceTone.neutral
                      : passed == returned
                          ? ExperienceTone.positive
                          : passed == 0
                              ? ExperienceTone.error
                              : ExperienceTone.caution,
                  label: returned == 0
                      ? (zh ? '未返回结果' : 'No results')
                      : (zh
                          ? '已测线路 · $passed/$returned 通过'
                          : '$passed/$returned tested paths passed'),
                  maxLines: 2,
                ),
              ],
            ),
            if (changed)
              ExperienceInfoStrip(
                key: const Key('probe-previous-target'),
                child: Wrap(
                  alignment: WrapAlignment.spaceBetween,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  spacing: 8,
                  children: [
                    Text(zh
                        ? '地址已更改，下方仍为上次结果。'
                        : 'The address changed. These results are from the last probe.'),
                    TextButton(
                      key: const Key('probe-restore-address'),
                      onPressed: !editable
                          ? null
                          : () {
                              FocusManager.instance.primaryFocus?.unfocus();
                              controller.text = result.url;
                            },
                      child: Text(zh ? '填回上次地址' : 'Restore previous URL'),
                    ),
                  ],
                ),
              ),
            if (result.url.isNotEmpty)
              Text(result.url,
                  style: theme.textTheme.bodySmall,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis),
          ],
        );
      },
    );
  }
}

class _ProbeMeasurement extends StatelessWidget {
  const _ProbeMeasurement({
    required this.item,
    required this.fastest,
    required this.slowest,
  });

  final PathProbeItemView item;
  final int fastest, slowest;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final timed = item.ok && item.delayMs >= 0;
    final motion = ExperienceMotion.inspection(context);
    final fraction = slowest == 0 ? 0.0 : item.delayMs / slowest;
    final tone = !item.ok
        ? ExperienceTone.error
        : !timed
            ? ExperienceTone.neutral
            : item.delayMs == fastest
                ? ExperienceTone.positive
                : item.delayMs - fastest <= (slowest - fastest) / 2
                    ? ExperienceTone.action
                    : ExperienceTone.caution;
    final color = tone.palette(theme.colorScheme).$2;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerLow,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(10, 6, 10, 8),
        child: Column(
          spacing: 5,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              spacing: 8,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                ExperienceIconTile(
                  item.ok ? Icons.check_rounded : Icons.error_outline,
                  tone: tone,
                  size: 28,
                ),
                Expanded(
                  child: Padding(
                    padding: const EdgeInsets.only(top: 4),
                    child: Text(item.path.label,
                        style: theme.textTheme.titleSmall),
                  ),
                ),
                if (timed)
                  ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 176),
                    child: Padding(
                      padding: const EdgeInsets.only(top: 4),
                      child: Text('${item.delayMs} ms',
                          textAlign: TextAlign.end,
                          style: theme.textTheme.labelLarge?.copyWith(
                            color: color,
                            fontFamily: 'monospace',
                            fontWeight: FontWeight.w700,
                          )),
                    ),
                  ),
              ],
            ),
            if (timed)
              ExcludeSemantics(
                child: Container(
                  height: 5,
                  alignment: AlignmentDirectional.centerStart,
                  decoration: BoxDecoration(
                    color: NetPilotTheme.hairline,
                    borderRadius: BorderRadius.circular(NetPilotRadii.pill),
                  ),
                  child: TweenAnimationBuilder<double>(
                    tween: Tween(
                      begin: motion == Duration.zero ? fraction : 0,
                      end: fraction,
                    ),
                    duration: motion,
                    curve: ExperienceMotion.curve,
                    builder: (context, progress, child) => FractionallySizedBox(
                      widthFactor: progress,
                      alignment: AlignmentDirectional.centerStart,
                      child: child,
                    ),
                    child: _bar(color),
                  ),
                ),
              ),
            if (!item.ok)
              Text(t.pathProbeError(item.error),
                  style: theme.textTheme.bodySmall?.copyWith(color: color))
            else if (!timed)
              Text(t.isZh ? '未记录耗时' : 'Timing unavailable',
                  style: theme.textTheme.bodySmall),
            if (item.tag.isNotEmpty &&
                item.tag.toLowerCase() != item.path.label.toLowerCase())
              Text(item.tag, style: theme.textTheme.labelSmall),
          ],
        ),
      ),
    );
  }

  Widget _bar(Color color) => DecoratedBox(
        decoration: BoxDecoration(
          color: color,
          borderRadius: BorderRadius.circular(NetPilotRadii.pill),
        ),
        child: const SizedBox(height: 5),
      );
}
