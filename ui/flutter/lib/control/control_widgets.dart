import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/connection_readiness.dart';

const connectionPickProfileFileSemanticsIdentifier =
    'netpilot.pick_profile_file';

class ReadinessCard extends StatelessWidget {
  const ReadinessCard({
    super.key,
    required this.profile,
    required this.runtimeConfig,
    required this.tunnelStatus,
    required this.notificationPermission,
    required this.onOpenAppSettings,
  });

  final ProfileView? profile;
  final RuntimeConfigView? runtimeConfig;
  final TunnelStatusView tunnelStatus;
  final NotificationPermissionView? notificationPermission;
  final VoidCallback onOpenAppSettings;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final readiness = connectionReadiness(
      profile: profile,
      runtimeConfig: runtimeConfig,
      tunnelStatus: tunnelStatus,
      notificationPermission: notificationPermission,
      busy: false,
    );
    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(t.readiness, style: Theme.of(context).textTheme.titleMedium),
            const SizedBox(height: 8),
            ReadinessRow(
              ok: readiness.hasProfile,
              title: readiness.hasProfile ? t.profileReady : t.profileMissing,
              value: readiness.hasProfile
                  ? readiness.profileSourceName
                  : t.needsAction,
            ),
            ReadinessRow(
              ok: readiness.hasPaths,
              title: readiness.hasPaths ? t.pathsReady : t.pathsMissing,
              value:
                  readiness.hasPaths ? '${readiness.pathCount}' : t.needsAction,
            ),
            ReadinessRow(
              ok: readiness.notification.ok,
              title: _notificationReadinessTitle(t, readiness.notification),
              value: _notificationReadinessValue(t, readiness.notification),
            ),
            if (readiness.notification.needsSystemSettings) ...[
              const SizedBox(height: 4),
              Align(
                alignment: Alignment.centerLeft,
                child: OutlinedButton.icon(
                  onPressed: onOpenAppSettings,
                  icon: const Icon(Icons.settings_outlined),
                  label: Text(t.openSystemSettings),
                ),
              ),
            ],
            ReadinessRow(
              ok: readiness.vpn.ok,
              title: _vpnReadinessTitle(t, readiness.vpn),
              value: _vpnReadinessValue(t, readiness),
            ),
          ],
        ),
      ),
    );
  }
}

class ReadinessRow extends StatelessWidget {
  const ReadinessRow({
    super.key,
    required this.ok,
    required this.title,
    required this.value,
  });

  final bool ok;
  final String title;
  final String value;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 4),
      child: Row(
        children: [
          Icon(
            ok ? Icons.check_circle_outline : Icons.radio_button_unchecked,
            size: 18,
            color: ok ? colors.primary : colors.outline,
          ),
          const SizedBox(width: 8),
          Expanded(child: Text(title)),
          const SizedBox(width: 8),
          Flexible(
            child: Text(
              value,
              overflow: TextOverflow.ellipsis,
              textAlign: TextAlign.right,
              style: Theme.of(context).textTheme.bodySmall,
            ),
          ),
        ],
      ),
    );
  }
}

class SetupCard extends StatelessWidget {
  const SetupCard({
    super.key,
    required this.busy,
    required this.onPickFile,
    required this.onOpenConfig,
  });

  final bool busy;
  final VoidCallback onPickFile;
  final VoidCallback onOpenConfig;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              t.noProfileTitle,
              style: Theme.of(context).textTheme.titleMedium,
            ),
            const SizedBox(height: 6),
            Text(t.noProfileBody),
            const SizedBox(height: 12),
            Row(
              children: [
                Expanded(
                  child: Semantics(
                    identifier: connectionPickProfileFileSemanticsIdentifier,
                    child: FilledButton.icon(
                      onPressed: busy ? null : onPickFile,
                      icon: const Icon(Icons.input),
                      label: Text(t.chooseProfileFile),
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: OutlinedButton.icon(
                    onPressed: onOpenConfig,
                    icon: const Icon(Icons.tune_outlined),
                    label: Text(t.openConfig),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

String _notificationReadinessTitle(
  AppStrings t,
  NotificationReadiness readiness,
) =>
    switch (readiness.state) {
      NotificationReadinessState.unknown => t.notificationUnknown,
      NotificationReadinessState.notRequired => t.notificationNotRequired,
      NotificationReadinessState.ready => t.notificationReady,
      NotificationReadinessState.missing => t.notificationMissing,
    };

String _notificationReadinessValue(
  AppStrings t,
  NotificationReadiness readiness,
) =>
    readiness.state == NotificationReadinessState.unknown
        ? t.needsAction
        : readiness.ok
            ? t.ready
            : t.needsAction;

String _vpnReadinessTitle(AppStrings t, VpnReadiness readiness) =>
    switch (readiness.state) {
      VpnReadinessState.profileRequired => t.profileRequired,
      VpnReadinessState.ready => t.vpnReadyState,
      VpnReadinessState.pending => t.vpnPendingState,
      VpnReadinessState.runningHealthy => t.vpnRunningState,
      VpnReadinessState.runningUnhealthy => t.vpnErrorState,
      VpnReadinessState.error => t.vpnErrorState,
    };

String _vpnReadinessValue(AppStrings t, ConnectionReadiness readiness) {
  final action = readiness.action;
  return readiness.hasProfile ||
          action.isRunning ||
          action.isPending ||
          action.isError
      ? t.statusLabel(action.state.wireName)
      : t.needsAction;
}
