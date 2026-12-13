import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/experience_components.dart';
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
    this.compactLabels = false,
  });

  final ProfileView? profile;
  final RuntimeConfigView? runtimeConfig;
  final TunnelStatusView tunnelStatus;
  final NotificationPermissionView? notificationPermission;
  final VoidCallback onOpenAppSettings;
  final bool compactLabels;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final readiness = connectionReadiness(
      desktopHost: t.isDesktop,
      profile: profile,
      runtimeConfig: runtimeConfig,
      tunnelStatus: tunnelStatus,
      notificationPermission: notificationPermission,
      busy: false,
    );
    final rows = [
      ReadinessRow(
        ok: readiness.hasProfile,
        title: !readiness.hasProfile
            ? t.profileMissing
            : compactLabels
                ? (t.isZh ? '当前配置' : 'Profile')
                : t.profileReady,
        value:
            readiness.hasProfile ? readiness.profileSourceName : t.needsAction,
      ),
      ReadinessRow(
        ok: readiness.hasPaths,
        title: !readiness.hasPaths
            ? t.pathsMissing
            : compactLabels
                ? (t.isZh ? '候选线路' : 'Candidate routes')
                : t.pathsReady,
        value: readiness.hasPaths ? '${readiness.pathCount}' : t.needsAction,
      ),
      if (!t.isDesktop)
        ReadinessRow(
          ok: readiness.notification.ok,
          title: compactLabels &&
                  readiness.notification.state ==
                      NotificationReadinessState.ready
              ? (t.isZh ? '通知权限' : 'Notifications')
              : _notificationReadinessTitle(t, readiness.notification),
          value: _notificationReadinessValue(t, readiness.notification),
        ),
      ReadinessRow(
        ok: readiness.vpn.ok,
        title: compactLabels &&
                readiness.vpn.state == VpnReadinessState.runningHealthy
            ? (t.isDesktop ? (t.isZh ? '本机代理' : 'Local proxy') : 'VPN')
            : _vpnReadinessTitle(t, readiness.vpn),
        value: _vpnReadinessValue(t, readiness),
      ),
    ];
    return ExperienceSection(
      child: Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.sm),
        child: LayoutBuilder(builder: (context, constraints) {
          final twoCol = constraints.maxWidth >= 480 &&
              MediaQuery.textScalerOf(context).scale(1) <= 1.25;
          Widget cell(Widget row) => Expanded(
                child: DecoratedBox(
                  decoration: BoxDecoration(
                      color: Theme.of(context).colorScheme.surfaceContainerLow,
                      borderRadius: BorderRadius.circular(6)),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 8),
                    child: row,
                  ),
                ),
              );
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  const ExperienceIconTile(
                    Icons.verified_user_outlined,
                    tone: ExperienceTone.action,
                    size: 30,
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      t.readiness,
                      style: Theme.of(context).textTheme.titleMedium,
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              if (twoCol) ...[
                IntrinsicHeight(
                  child: Row(
                    children: [
                      cell(rows[0]),
                      const SizedBox(width: 6),
                      cell(rows[1]),
                    ],
                  ),
                ),
                const SizedBox(height: 6),
                IntrinsicHeight(
                  child: Row(
                    children: [
                      cell(rows[2]),
                      if (rows.length == 4) ...[
                        const SizedBox(width: 6),
                        cell(rows[3]),
                      ],
                    ],
                  ),
                ),
              ] else
                ...rows,
              if (!t.isDesktop &&
                  readiness.notification.needsSystemSettings) ...[
                const SizedBox(height: 6),
                Align(
                  alignment: Alignment.centerLeft,
                  child: OutlinedButton.icon(
                    onPressed: onOpenAppSettings,
                    icon: const Icon(Icons.settings_outlined, size: 17),
                    label: Text(t.openSystemSettings),
                  ),
                ),
              ],
            ],
          );
        }),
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
      padding: const EdgeInsets.symmetric(vertical: 5),
      child: Row(
        children: [
          Icon(
            ok ? Icons.check_circle_rounded : Icons.radio_button_unchecked,
            size: 18,
            color: ok ? ExperienceColors.positive : colors.outline,
          ),
          const SizedBox(width: 8),
          Expanded(child: Text(title)),
          const SizedBox(width: 8),
          Flexible(
            child: Text(
              value,
              overflow: TextOverflow.ellipsis,
              textAlign: TextAlign.right,
              style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: ok ? colors.onSurfaceVariant : colors.primary,
                    fontWeight: ok ? FontWeight.w500 : FontWeight.w600,
                  ),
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
    return ExperienceSection(
      child: Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.md),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                const ExperienceIconTile(
                  Icons.folder_open_outlined,
                  tone: ExperienceTone.action,
                  size: 38,
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Text(
                    t.noProfileTitle,
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(
              t.noProfileBody,
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
            ),
            const SizedBox(height: 14),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                Semantics(
                  identifier: connectionPickProfileFileSemanticsIdentifier,
                  child: FilledButton.icon(
                    onPressed: busy ? null : onPickFile,
                    icon: const Icon(Icons.file_open_outlined, size: 18),
                    label: Text(t.chooseProfileFile),
                  ),
                ),
                OutlinedButton.icon(
                  onPressed: onOpenConfig,
                  icon: const Icon(Icons.tune_outlined, size: 18),
                  label: Text(t.openConfig),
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
