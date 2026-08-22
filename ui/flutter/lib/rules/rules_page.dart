import 'package:flutter/material.dart';

import '../bridge/models.dart';
import '../control/control_widgets.dart';
import '../profile/profile_hydration_state.dart';
import '../profile/profile_widgets.dart';
import 'runtime_config_panel.dart';

const rulesPageScrollSemanticsIdentifier = 'netpilot.rules.scroll';
const rulesPageScrollKey = ValueKey<String>('netpilot.rules.scroll.view');

class RulesPage extends StatelessWidget {
  const RulesPage({
    required this.profile,
    required this.runtimeConfig,
    this.profileHydration,
    this.hasSavedProfiles = false,
    required this.smartRouting,
    required this.busy,
    this.tunnelStopInProgress = false,
    this.tunnelFailureResolutionInProgress = false,
    required this.tunnelStatus,
    required this.hostDiagnostics,
    required this.notificationPermission,
    required this.onPickFile,
    required this.onOpenConfig,
    required this.onPolicyChanged,
    this.onSmartRoutingChanged,
    this.onReviewRoutingMigration,
    required this.onAddRule,
    required this.onReviewAndAddRule,
    required this.onEditRule,
    required this.onReviewRule,
    required this.onDeleteRule,
    required this.onClearCache,
    required this.onClearCacheEntry,
    required this.onRestoreDecisionCache,
    required this.onStartTunnel,
    required this.onStopTunnel,
    required this.onOpenDiagnostics,
    required this.onExportDiagnostics,
    required this.onOpenAppSettings,
    required this.onOpenBatterySettings,
    this.onRetryProfileHydration,
    this.section = RuntimeConfigSection.combined,
    this.showReadiness = true,
    super.key,
  });

  final ProfileView? profile;
  final RuntimeConfigView? runtimeConfig;
  final ProfileHydrationState? profileHydration;
  final bool hasSavedProfiles;
  final bool smartRouting;
  final bool busy;
  final bool tunnelStopInProgress;
  final bool tunnelFailureResolutionInProgress;
  final TunnelStatusView tunnelStatus;
  final HostDiagnosticsView? hostDiagnostics;
  final NotificationPermissionView? notificationPermission;
  final VoidCallback onPickFile;
  final VoidCallback onOpenConfig;
  final ValueChanged<RuntimePolicyView> onPolicyChanged;
  final ValueChanged<bool>? onSmartRoutingChanged;
  final VoidCallback? onReviewRoutingMigration;
  final ValueChanged<RuleOverlayDraft> onAddRule;
  final ValueChanged<RuleOverlayDraft> onReviewAndAddRule;
  final ValueChanged<RuleOverlayDraft> onEditRule;
  final ValueChanged<RuleOverlayView> onReviewRule;
  final ValueChanged<RuleOverlayView> onDeleteRule;
  final VoidCallback onClearCache;
  final ValueChanged<DecisionCacheView> onClearCacheEntry;
  final ValueChanged<RuntimeChangeView> onRestoreDecisionCache;
  final VoidCallback onStartTunnel;
  final VoidCallback onStopTunnel;
  final VoidCallback onOpenDiagnostics;
  final VoidCallback onExportDiagnostics;
  final VoidCallback onOpenAppSettings;
  final VoidCallback onOpenBatterySettings;
  final VoidCallback? onRetryProfileHydration;
  final RuntimeConfigSection section;
  final bool showReadiness;

  @override
  Widget build(BuildContext context) {
    final config = runtimeConfig;
    return Semantics(
      identifier: rulesPageScrollSemanticsIdentifier,
      child: ListView(
        key: rulesPageScrollKey,
        restorationId: rulesPageScrollSemanticsIdentifier,
        padding: const EdgeInsets.all(16),
        children: [
          if (config == null) ...[
            if (!hasSavedProfiles &&
                (profileHydration == null ||
                    profileHydration!.status ==
                        ProfileHydrationStatus.noActiveProfile))
              SetupCard(
                busy: busy,
                onPickFile: onPickFile,
                onOpenConfig: onOpenConfig,
              )
            else if (profileHydration != null)
              ProfileHydrationCard(
                state: profileHydration!,
                hasSavedProfiles: hasSavedProfiles,
                onRetry: onRetryProfileHydration,
              )
          ] else ...[
            if (showReadiness) ...[
              ReadinessCard(
                profile: profile,
                runtimeConfig: config,
                tunnelStatus: tunnelStatus,
                notificationPermission: notificationPermission,
                onOpenAppSettings: onOpenAppSettings,
              ),
              const SizedBox(height: 12),
            ],
            RuntimeConfigPanel(
              profile: profile,
              config: config,
              smartRouting: smartRouting,
              busy: busy,
              stopInProgress: tunnelStopInProgress,
              failureResolutionInProgress: tunnelFailureResolutionInProgress,
              tunnelStatus: tunnelStatus,
              hostDiagnostics: hostDiagnostics,
              onPolicyChanged: onPolicyChanged,
              onSmartRoutingChanged: onSmartRoutingChanged,
              onReviewRoutingMigration: onReviewRoutingMigration,
              onAddRule: onAddRule,
              onReviewAndAddRule: onReviewAndAddRule,
              onEditRule: onEditRule,
              onReviewRule: onReviewRule,
              onDeleteRule: onDeleteRule,
              onClearCache: onClearCache,
              onClearCacheEntry: onClearCacheEntry,
              onRestoreDecisionCache: onRestoreDecisionCache,
              onStartTunnel: onStartTunnel,
              onStopTunnel: onStopTunnel,
              onOpenDiagnostics: onOpenDiagnostics,
              onExportDiagnostics: onExportDiagnostics,
              onOpenAppSettings: onOpenAppSettings,
              onOpenBatterySettings: onOpenBatterySettings,
              section: section,
            ),
          ],
        ],
      ),
    );
  }
}
