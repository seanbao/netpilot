import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../widgets/tunnel_presentation.dart';
import 'path_diagnostics_panel_model.dart';

class PathDiagnosticsPanel extends StatelessWidget {
  const PathDiagnosticsPanel({
    super.key,
    required this.profile,
    this.runtimeConfig,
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
      busy: busy,
      stopInProgress: stopInProgress,
      failureResolutionInProgress: failureResolutionInProgress,
      tunnelStatus: tunnelStatus,
      result: result,
      exportingDiagnostics: exportingDiagnostics,
    );
    final action = panel.action;
    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    t.pathDiagnostics,
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                ),
                Flexible(
                  child: Wrap(
                    alignment: WrapAlignment.end,
                    spacing: 8,
                    runSpacing: 8,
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
                      if (panel.primaryAction ==
                          PathDiagnosticsPrimaryActionKind.probePaths)
                        FilledButton.icon(
                          onPressed:
                              panel.primaryActionEnabled ? onProbe : null,
                          icon: const Icon(Icons.speed_outlined),
                          label: Text(t.probePaths),
                        )
                      else if (showTunnelActions)
                        FilledButton.icon(
                          onPressed:
                              panel.primaryActionEnabled ? onStartTunnel : null,
                          icon: panel.primaryActionShowsProgress
                              ? const SizedBox.square(
                                  dimension: 18,
                                  child:
                                      CircularProgressIndicator(strokeWidth: 2),
                                )
                              : Icon(startTunnelIcon(action)),
                          label: Text(startTunnelLabel(t, action)),
                        ),
                    ],
                  ),
                ),
                if (showTunnelActions && panel.showSecondaryAction) ...[
                  const SizedBox(width: 8),
                  OutlinedButton.icon(
                    onPressed:
                        panel.secondaryActionEnabled ? onStopTunnel : null,
                    icon: Icon(secondaryTunnelIcon(action)),
                    label: Text(secondaryTunnelLabel(t, action)),
                  ),
                ],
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
                          probeUrlController.text = 'https://www.baidu.com';
                        }
                      : null,
                ),
                ActionChip(
                  avatar: const Icon(Icons.public_outlined, size: 18),
                  label: Text(t.probePresetExample),
                  onPressed: panel.probePresetEnabled
                      ? () {
                          probeUrlController.text = 'https://example.com';
                        }
                      : null,
                ),
              ],
            ),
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
                    borderRadius: BorderRadius.circular(NetPilotRadii.control),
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
                ListTile(
                  contentPadding: EdgeInsets.zero,
                  leading: Icon(
                    item.ok ? Icons.check_circle_outline : Icons.error_outline,
                  ),
                  title: Text(item.path.label),
                  subtitle: Text(
                    item.ok
                        ? '${item.delayMs} ms'
                        : t.pathProbeError(item.error),
                  ),
                  trailing: Text(item.tag),
                ),
            ],
          ],
        ),
      ),
    );
  }
}
