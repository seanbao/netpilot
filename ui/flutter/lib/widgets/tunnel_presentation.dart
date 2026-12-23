import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/connection_readiness.dart';
import '../diagnostics/runtime_attention.dart';
import '../diagnostics/runtime_apply_status.dart';
import '../diagnostics/start_network_guidance.dart';
import '../diagnostics/tunnel_attention.dart';
import '../diagnostics/tunnel_status_summary.dart';
import '../diagnostics/value_formatters.dart';
import 'presentation.dart';

const tunnelStartSemanticsIdentifier = 'netpilot.start_tunnel';
const tunnelStopSemanticsIdentifier = 'netpilot.stop_tunnel';

String connectionStatusLabel(
  AppStrings t,
  TunnelStatusView status, {
  bool preparing = false,
  bool stopInProgress = false,
  bool statusReadUnconfirmed = false,
}) {
  if (statusReadUnconfirmed) return t.connectionStatusUnconfirmed;
  if (preparing) return t.preparingConnection;
  if (!stopInProgress && !t.isDesktop) {
    if (status.currentStartStage == 'vpn_start_stage=waiting_for_underlay') {
      return t.isZh ? '等待网络' : 'Waiting for network';
    }
    if (status.lastStartNetworkIssue != null) {
      return t.isZh ? '未能连接' : 'Couldn’t connect';
    }
  }
  if (status.lifecycle.state == TunnelLifecycleStateView.stopping) {
    return tunnelStopAwaitingReconciliation(status,
            stopInProgress: stopInProgress)
        ? t.connectionStopAwaitingConfirmation
        : t.disconnecting;
  }
  if (status.lifecycle.state == TunnelLifecycleStateView.running &&
      (status.runtime.ingressActive != true ||
          status.runtime.proxyEngineActive(desktopHost: t.isDesktop) != true)) {
    return t.connectionNeedsAttention;
  }
  return tunnelOutcomeLabel(t, status.lifecycle.state);
}

String tunnelOutcomeLabel(
  AppStrings t,
  TunnelLifecycleStateView state,
) =>
    switch (state) {
      TunnelLifecycleStateView.stopped => t.connectionStopped,
      TunnelLifecycleStateView.awaitingAuthorization => t.waitingPermission,
      TunnelLifecycleStateView.starting => t.connecting,
      TunnelLifecycleStateView.running => t.connectionRunning,
      TunnelLifecycleStateView.stopping => t.connectionStopAwaitingConfirmation,
      TunnelLifecycleStateView.failed => t.connectionFailed,
    };

String startTunnelLabel(AppStrings t, TunnelActionState action) {
  if (action.isPreparingStart) return t.preparingConnection;
  return switch (action.startButtonKind) {
    TunnelStartButtonKind.profileRequired => t.profileRequired,
    TunnelStartButtonKind.retry => t.retry,
    TunnelStartButtonKind.pendingStatus =>
      action.state == TunnelLifecycleStateView.awaitingAuthorization
          ? t.waitingPermission
          : t.connecting,
    TunnelStartButtonKind.stopping => action.stopAwaitingConfirmation
        ? t.connectionStopAwaitingConfirmation
        : t.disconnecting,
    TunnelStartButtonKind.startVpn => t.connect,
  };
}

IconData startTunnelIcon(TunnelActionState action) {
  return action.isError ? Icons.refresh_outlined : Icons.vpn_lock_outlined;
}

String secondaryTunnelLabel(AppStrings t, TunnelActionState action) {
  return switch (action.secondaryButtonKind) {
    TunnelSecondaryButtonKind.recheckStatus => t.recheckStatus,
    TunnelSecondaryButtonKind.recoverSession => t.recoverTunnelSession,
    TunnelSecondaryButtonKind.stopRecovery => t.stopAndRecoverTunnel,
    TunnelSecondaryButtonKind.cancelStart => t.cancelConnection,
    TunnelSecondaryButtonKind.stop => t.disconnect,
  };
}

IconData secondaryTunnelIcon(TunnelActionState action) {
  return switch (action.secondaryButtonKind) {
    TunnelSecondaryButtonKind.recheckStatus => Icons.sync_outlined,
    TunnelSecondaryButtonKind.recoverSession => Icons.restore_outlined,
    TunnelSecondaryButtonKind.stopRecovery => Icons.stop_circle_outlined,
    TunnelSecondaryButtonKind.cancelStart => Icons.cancel_outlined,
    TunnelSecondaryButtonKind.stop => Icons.stop_circle_outlined,
  };
}

class TunnelStatusPanel extends StatelessWidget {
  const TunnelStatusPanel({
    super.key,
    required this.status,
    required this.healthState,
  });

  final TunnelStatusView status;
  final String healthState;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final colors = Theme.of(context).colorScheme;
    final summary = tunnelStatusSummary(status, healthState: healthState);
    final networkIssue = t.isDesktop ? null : status.lastStartNetworkIssue;
    final statusLabel = summary.state == TunnelLifecycleStateView.stopping
        ? connectionStatusLabel(t, status)
        : t.statusLabel(summary.state.wireName);
    final statusText = networkIssue?.title(t) ??
        (summary.message.isEmpty
            ? statusLabel
            : '$statusLabel: ${t.statusMessage(summary.message)}');
    final runtimeApply = runtimeApplyPresentation(
      outcome: status.lifecycle.artifactApply,
    );
    final color = _tunnelStatusColor(colors, summary.tone);
    return Container(
      padding: const EdgeInsets.symmetric(
        horizontal: NetPilotSpacing.sm,
        vertical: NetPilotSpacing.xs,
      ),
      decoration: BoxDecoration(
        color: color,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(_tunnelStatusIcon(summary.icon), size: 18),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  statusText,
                ),
              ),
            ],
          ),
          if (runtimeApply.isVisible) ...[
            const SizedBox(height: 8),
            Row(
              children: [
                Icon(
                  _runtimeApplyIcon(runtimeApply.state),
                  size: 16,
                  color:
                      runtimeApply.state == RuntimeApplyPresentationState.failed
                          ? colors.error
                          : null,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    networkIssue?.reason(t) ??
                        _runtimeApplyText(t, runtimeApply),
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                          color: runtimeApply.state ==
                                  RuntimeApplyPresentationState.failed
                              ? colors.error
                              : null,
                        ),
                  ),
                ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}

String _runtimeApplyText(
  AppStrings t,
  RuntimeApplyPresentation presentation,
) {
  return switch (presentation.state) {
    RuntimeApplyPresentationState.idle => '',
    RuntimeApplyPresentationState.committed => t.runtimeApplyCommitted,
    RuntimeApplyPresentationState.notRequired => t.runtimeApplyNotRequired,
    RuntimeApplyPresentationState.pending => t.runtimeApplyPending,
    RuntimeApplyPresentationState.applied => t.runtimeApplyApplied,
    RuntimeApplyPresentationState.failed =>
      t.runtimeApplyFailed(presentation.error),
  };
}

IconData _runtimeApplyIcon(RuntimeApplyPresentationState state) {
  return switch (state) {
    RuntimeApplyPresentationState.idle => Icons.info_outline,
    RuntimeApplyPresentationState.committed => Icons.cloud_done_outlined,
    RuntimeApplyPresentationState.notRequired => Icons.cloud_off_outlined,
    RuntimeApplyPresentationState.pending => Icons.sync_outlined,
    RuntimeApplyPresentationState.applied => Icons.check_circle_outline,
    RuntimeApplyPresentationState.failed => Icons.error_outline,
  };
}

class TunnelDiagnosticsMetrics extends StatelessWidget {
  const TunnelDiagnosticsMetrics({
    super.key,
    required this.status,
    required this.hostDiagnostics,
    this.profileName = '',
  });

  final TunnelStatusView status;
  final HostDiagnosticsView? hostDiagnostics;
  final String profileName;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final networkIssue = t.isDesktop ? null : status.lastStartNetworkIssue;
    final items = tunnelDiagnosticMetrics(
      status: status,
      hostDiagnostics: hostDiagnostics,
      profileName: profileName,
      desktopHost: t.isDesktop,
    )
        .map(
          (metric) => Metric(
            label: _tunnelMetricLabel(t, metric.key),
            value: metric.key == TunnelDiagnosticMetricKey.lastError &&
                    networkIssue != null
                ? networkIssue.reason(t)
                : _tunnelMetricValue(t, metric.value),
          ),
        )
        .toList();
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: items,
    );
  }
}

class TunnelAttentionPanel extends StatelessWidget {
  const TunnelAttentionPanel({
    super.key,
    required this.status,
    required this.hostDiagnostics,
    required this.onExportDiagnostics,
    required this.onOpenAppSettings,
    required this.onOpenBatterySettings,
  });

  final TunnelStatusView status;
  final HostDiagnosticsView? hostDiagnostics;
  final VoidCallback? onExportDiagnostics;
  final VoidCallback? onOpenAppSettings;
  final VoidCallback? onOpenBatterySettings;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final colors = Theme.of(context).colorScheme;
    final model = tunnelAttentionModel(
      status: status,
      hostDiagnostics: hostDiagnostics,
      exportDiagnosticsAvailable: onExportDiagnostics != null,
      appSettingsAvailable: !t.isDesktop && onOpenAppSettings != null,
      batterySettingsAvailable: !t.isDesktop && onOpenBatterySettings != null,
    );
    final isError = model.tone == TunnelAttentionTone.error;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(NetPilotSpacing.md),
      decoration: BoxDecoration(
        color: isError ? colors.errorContainer : colors.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
        border: Border.all(
          color: isError ? colors.error : colors.outlineVariant,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                _tunnelAttentionIcon(model.icon),
                size: 18,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  _tunnelAttentionTitle(t, model.title),
                  style: Theme.of(context).textTheme.titleSmall,
                ),
              ),
              if (model.showExportAction)
                IconButton(
                  tooltip: t.exportDiagnostics,
                  onPressed: onExportDiagnostics,
                  icon: const Icon(Icons.file_download_outlined),
                ),
            ],
          ),
          const SizedBox(height: 6),
          Text(_tunnelAttentionBody(t, model.body)),
          if (model.showAppSettingsAction ||
              model.showBatterySettingsAction) ...[
            const SizedBox(height: 8),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                if (model.showAppSettingsAction)
                  OutlinedButton.icon(
                    onPressed: onOpenAppSettings,
                    icon: const Icon(Icons.settings_outlined),
                    label: Text(t.openSystemSettings),
                  ),
                if (model.showBatterySettingsAction)
                  OutlinedButton.icon(
                    onPressed: onOpenBatterySettings,
                    icon: const Icon(Icons.battery_saver_outlined),
                    label: Text(t.openBatterySettings),
                  ),
              ],
            ),
          ],
          const SizedBox(height: 8),
          for (final line in model.lines.where(
            (line) => line.kind != TunnelAttentionLineKind.event,
          ))
            _AttentionLine(
              icon: _tunnelAttentionLineIcon(line),
              text: _tunnelAttentionLineText(t, line),
            ),
          if (model.lines
              .any((line) => line.kind == TunnelAttentionLineKind.event)) ...[
            const SizedBox(height: 8),
            Text(
              t.startupEvents,
              style: Theme.of(context).textTheme.labelMedium,
            ),
            const SizedBox(height: 4),
            for (final line in model.lines.where(
              (line) => line.kind == TunnelAttentionLineKind.event,
            ))
              _AttentionLine(
                icon: Icons.history_outlined,
                text: _tunnelStartupEventText(t, line.event!),
              ),
          ],
        ],
      ),
    );
  }
}

class RuntimeAttentionPanel extends StatelessWidget {
  const RuntimeAttentionPanel({
    super.key,
    required this.state,
    required this.status,
    required this.hostDiagnostics,
    required this.onExportDiagnostics,
    required this.onOpenBatterySettings,
  });

  final String state;
  final TunnelStatusView status;
  final HostDiagnosticsView? hostDiagnostics;
  final VoidCallback? onExportDiagnostics;
  final VoidCallback? onOpenBatterySettings;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final colors = Theme.of(context).colorScheme;
    final model = runtimeAttentionModel(
      state: state,
      status: status,
      hostDiagnostics: hostDiagnostics,
      exportDiagnosticsAvailable: onExportDiagnostics != null,
      batterySettingsAvailable: !t.isDesktop && onOpenBatterySettings != null,
    );
    final action = _runtimeAttentionActionText(t, model.action);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(NetPilotSpacing.md),
      decoration: BoxDecoration(
        color: _runtimeAttentionColor(colors, model.tone),
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
        border: Border.all(
          color: model.isSevere ? colors.error : colors.outlineVariant,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                _runtimeAttentionIcon(model.icon),
                size: 18,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  t.runtimeAttention,
                  style: Theme.of(context).textTheme.titleSmall,
                ),
              ),
              if (model.showExportAction)
                IconButton(
                  tooltip: t.exportDiagnostics,
                  onPressed: onExportDiagnostics,
                  icon: const Icon(Icons.file_download_outlined),
                ),
            ],
          ),
          if (action.isNotEmpty) ...[
            const SizedBox(height: 6),
            Text(action),
          ],
          if (model.showBatterySettingsAction) ...[
            const SizedBox(height: 8),
            OutlinedButton.icon(
              onPressed: onOpenBatterySettings,
              icon: const Icon(Icons.battery_saver_outlined),
              label: Text(t.openBatterySettings),
            ),
          ],
        ],
      ),
    );
  }
}

Color _tunnelStatusColor(ColorScheme colors, TunnelStatusTone tone) {
  return switch (tone) {
    TunnelStatusTone.error => colors.errorContainer,
    TunnelStatusTone.running => colors.primaryContainer,
    TunnelStatusTone.normal => colors.surfaceContainerHighest,
  };
}

IconData _tunnelStatusIcon(TunnelStatusIconKind icon) {
  return switch (icon) {
    TunnelStatusIconKind.verified => Icons.verified_user_outlined,
    TunnelStatusIconKind.info => Icons.info_outline,
  };
}

String _tunnelMetricLabel(AppStrings t, TunnelDiagnosticMetricKey key) {
  return switch (key) {
    TunnelDiagnosticMetricKey.profile => t.profile,
    TunnelDiagnosticMetricKey.clashApi => t.clashApi,
    TunnelDiagnosticMetricKey.elapsed => t.elapsed,
    TunnelDiagnosticMetricKey.startRequest => t.startRequest,
    TunnelDiagnosticMetricKey.startLimit => t.startLimit,
    TunnelDiagnosticMetricKey.serviceActive => t.serviceActive,
    TunnelDiagnosticMetricKey.tunActive => t.tunActive,
    TunnelDiagnosticMetricKey.commandServerActive => t.commandServerActive,
    TunnelDiagnosticMetricKey.runtimeMonitorActive => t.runtimeMonitorActive,
    TunnelDiagnosticMetricKey.androidRuntime => t.androidRuntime,
    TunnelDiagnosticMetricKey.device => t.device,
    TunnelDiagnosticMetricKey.deviceAbis => t.deviceAbis,
    TunnelDiagnosticMetricKey.batteryOptimization => t.batteryOptimization,
    TunnelDiagnosticMetricKey.lastError => t.lastError,
  };
}

String _tunnelMetricValue(AppStrings t, TunnelDiagnosticMetricValue value) {
  return switch (value.kind) {
    TunnelDiagnosticMetricValueKind.text => value.text,
    TunnelDiagnosticMetricValueKind.activeState =>
      value.boolValue == true ? t.active : t.inactive,
    TunnelDiagnosticMetricValueKind.batteryOptimization =>
      value.boolValue == true
          ? t.batteryOptimizationIgnored
          : t.batteryOptimizationMayRestrict,
    TunnelDiagnosticMetricValueKind.statusMessage =>
      t.statusMessage(value.text),
  };
}

IconData _tunnelAttentionIcon(TunnelAttentionIconKind icon) {
  return switch (icon) {
    TunnelAttentionIconKind.error => Icons.error_outline,
    TunnelAttentionIconKind.status => Icons.manage_search_outlined,
  };
}

String _tunnelAttentionTitle(AppStrings t, TunnelAttentionTitleKind title) {
  return switch (title) {
    TunnelAttentionTitleKind.help => t.vpnStartupHelp,
    TunnelAttentionTitleKind.status => t.vpnStartupStatus,
  };
}

String _tunnelAttentionBody(AppStrings t, TunnelAttentionBodyKind body) {
  return switch (body) {
    TunnelAttentionBodyKind.pending => t.vpnStartupPending,
    TunnelAttentionBodyKind.waitingPermission => t.vpnStartupWaitingPermission,
    TunnelAttentionBodyKind.error => t.vpnStartupError,
  };
}

IconData _tunnelAttentionLineIcon(TunnelAttentionLine line) {
  return switch (line.kind) {
    TunnelAttentionLineKind.nextStep => Icons.task_alt_outlined,
    TunnelAttentionLineKind.serviceState => line.serviceActive == true
        ? Icons.check_circle_outline
        : Icons.pending_outlined,
    TunnelAttentionLineKind.startProgress => Icons.timer_outlined,
    TunnelAttentionLineKind.watchdog => Icons.flag_outlined,
    TunnelAttentionLineKind.event => Icons.history_outlined,
  };
}

String _tunnelAttentionLineText(AppStrings t, TunnelAttentionLine line) {
  return switch (line.kind) {
    TunnelAttentionLineKind.nextStep =>
      _tunnelAttentionNextStepText(t, line.nextStep),
    TunnelAttentionLineKind.serviceState => line.serviceActive == true
        ? t.vpnStartupServiceActive
        : t.vpnStartupServiceInactive,
    TunnelAttentionLineKind.startProgress =>
      '${t.startRequest}: ${formatDurationMs(line.startRequestElapsedMs)} / ${formatDurationMs(line.startRequestTimeoutMs)}',
    TunnelAttentionLineKind.watchdog => t.vpnStartupWatchdog,
    TunnelAttentionLineKind.event => _tunnelStartupEventText(t, line.event!),
  };
}

String _tunnelAttentionNextStepText(
  AppStrings t,
  TunnelAttentionNextStepKind kind,
) {
  return switch (kind) {
    TunnelAttentionNextStepKind.none => '',
    TunnelAttentionNextStepKind.waitingPermission => t.vpnStartupNextStep(
        'waiting_permission',
        '',
      ),
    TunnelAttentionNextStepKind.startRequestNotDelivered =>
      t.vpnStartupNextStep(
        'error',
        'Android did not deliver VpnService start within',
      ),
    TunnelAttentionNextStepKind.startupNotFinished => t.vpnStartupNextStep(
        'error',
        'VPN startup did not finish within',
      ),
    TunnelAttentionNextStepKind.permissionDenied =>
      t.vpnStartupNextStep('error', 'vpn permission denied'),
    TunnelAttentionNextStepKind.genericError => t.vpnStartupNextStep(
        'error',
        '',
      ),
  };
}

String _tunnelStartupEventText(AppStrings t, TunnelStartupEvent event) {
  if (!event.hasStatus) {
    return t.statusMessage(event.message);
  }
  return '${t.statusLabel(event.status)}: ${t.statusMessage(event.message)}';
}

Color _runtimeAttentionColor(ColorScheme colors, RuntimeAttentionTone tone) {
  return switch (tone) {
    RuntimeAttentionTone.severe => colors.errorContainer,
    RuntimeAttentionTone.normal => colors.surfaceContainerHighest,
  };
}

IconData _runtimeAttentionIcon(RuntimeAttentionIconKind icon) {
  return switch (icon) {
    RuntimeAttentionIconKind.error => Icons.error_outline,
    RuntimeAttentionIconKind.warning => Icons.report_problem_outlined,
  };
}

String _runtimeAttentionActionText(
  AppStrings t,
  RuntimeAttentionAction action,
) {
  final state = switch (action.kind) {
    RuntimeAttentionActionKind.none => '',
    RuntimeAttentionActionKind.startRequestNotDelivered =>
      'start_request_not_delivered',
    RuntimeAttentionActionKind.waitingSystemVpnConfirmation =>
      'waiting_system_vpn_confirmation',
    RuntimeAttentionActionKind.vpnCoreStartTimeout => 'vpn_core_start_timeout',
    RuntimeAttentionActionKind.vpnPermissionDenied => 'vpn_permission_denied',
    RuntimeAttentionActionKind.runningWithoutTun => 'running_without_tun',
    RuntimeAttentionActionKind.runningWithoutCore => 'running_without_core',
    RuntimeAttentionActionKind.runningDataPlaneUnverified =>
      'running_data_plane_unverified',
    RuntimeAttentionActionKind.pathProbeAllFailed => 'path_probe_all_failed',
    RuntimeAttentionActionKind.pathProbePartialFailure =>
      'path_probe_partial_failure',
    RuntimeAttentionActionKind.ready => 'ready',
    RuntimeAttentionActionKind.stopped => 'stopped',
    RuntimeAttentionActionKind.error => 'error',
    RuntimeAttentionActionKind.statusMessage => '',
  };
  if (action.kind == RuntimeAttentionActionKind.statusMessage) {
    return t.statusMessage(action.message);
  }
  return state.isEmpty
      ? ''
      : t.diagnosticNextAction(state, message: action.message);
}

class _AttentionLine extends StatelessWidget {
  const _AttentionLine({required this.icon, required this.text});

  final IconData icon;
  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(top: 4),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, size: 16),
          const SizedBox(width: 8),
          Expanded(child: Text(text)),
        ],
      ),
    );
  }
}
