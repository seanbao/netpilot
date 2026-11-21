import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/experience_components.dart';
import '../widgets/tunnel_presentation.dart';
import 'path_diagnostics_panel_model.dart';
import 'runtime_session_scope.dart';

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
                        child: ExperienceSectionHeading(t.pathDiagnostics,
                            compact: true)),
                  ],
                ),
              ),
              Wrap(
                spacing: 6,
                runSpacing: 4,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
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
                    FilledButton.icon(
                      onPressed: panel.primaryActionEnabled
                          ? (probing ? onProbe : onStartTunnel)
                          : null,
                      icon: panel.primaryActionShowsProgress
                          ? const SizedBox.square(
                              dimension: 18,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : Icon(probing
                              ? Icons.speed_outlined
                              : startTunnelIcon(action)),
                      label: Text(
                          probing ? t.probePaths : startTunnelLabel(t, action)),
                    ),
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
          TextField(
            controller: probeUrlController,
            enabled: panel.probeInputEnabled,
            decoration: InputDecoration(
              labelText: t.probeUrl,
              helperText: action.isRunning ? null : t.vpnRequired,
              border: const OutlineInputBorder(),
            ),
            keyboardType: TextInputType.url,
            textInputAction: TextInputAction.go,
            onSubmitted: (_) {
              if (probing && panel.primaryActionEnabled) onProbe();
            },
          ),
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
                        probeUrlController.text =
                            'https://cp.cloudflare.com/generate_204';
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
                  Text(
                    result!.url,
                    style: Theme.of(context).textTheme.bodySmall,
                    overflow: TextOverflow.ellipsis,
                  ),
                  if (result!.expected.isNotEmpty) ...[
                    const SizedBox(height: 4),
                    Text(
                      '${t.probeExpected}: ${result!.expected}',
                      style: Theme.of(context).textTheme.bodySmall,
                    ),
                  ],
                  const SizedBox(height: 4),
                  Text(
                    t.pathProbeSampleStatus(
                      recordSamples: result!.recordSamples,
                      samplesRecorded: result!.samplesRecorded,
                      sampleCount: result!.sampleCount,
                      sampleError: result!.sampleError,
                    ),
                    style: Theme.of(context).textTheme.bodySmall,
                  ),
                  const SizedBox(height: 4),
                  Text(
                    t.routingCacheStatus(
                      cacheUpdated: result!.cacheUpdated,
                      reloadRequested: result!.reloadRequested,
                    ),
                    style: Theme.of(context).textTheme.bodySmall,
                  ),
                  const SizedBox(height: 4),
                  Text(
                    '${t.pathSource}: ${t.pathSourceLabel(result!.pathSource)}',
                    style: Theme.of(context).textTheme.bodySmall,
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
                ]
              ])),
        ],
      ),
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
        color: const Color(0xfffafbfd),
        border: Border.all(color: NetPilotTheme.hairline),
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
            if (timed || !item.ok)
              ExcludeSemantics(
                child: Container(
                  height: 5,
                  alignment: AlignmentDirectional.centerStart,
                  decoration: BoxDecoration(
                    color: NetPilotTheme.hairline,
                    borderRadius: BorderRadius.circular(NetPilotRadii.pill),
                  ),
                  child: timed
                      ? TweenAnimationBuilder<double>(
                          tween: Tween(
                            begin: motion == Duration.zero ? fraction : 0,
                            end: fraction,
                          ),
                          duration: motion,
                          curve: ExperienceMotion.curve,
                          builder: (context, progress, child) =>
                              FractionallySizedBox(
                            widthFactor: progress,
                            alignment: AlignmentDirectional.centerStart,
                            child: child,
                          ),
                          child: _bar(color),
                        )
                      : SizedBox(width: 18, child: _bar(color)),
                ),
              ),
            if (!item.ok)
              Text(t.pathProbeError(item.error),
                  style: theme.textTheme.bodySmall?.copyWith(color: color))
            else if (!timed)
              Text(t.isZh ? '未记录耗时' : 'Timing unavailable',
                  style: theme.textTheme.bodySmall),
            if (item.tag.isNotEmpty)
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
