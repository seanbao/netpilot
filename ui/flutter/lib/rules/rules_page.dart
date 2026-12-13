import 'package:flutter/material.dart';
import '../design/atlas_sections.dart';
import '../app_strings.dart';

import '../bridge/models.dart';
import '../control/control_widgets.dart';
import '../profile/profile_hydration_state.dart';
import '../profile/profile_widgets.dart';
import 'runtime_config_panel.dart';
import 'routing_policy_workspace.dart';
import 'routing_layout.dart';
import 'rule_draft_store.dart';
import 'rule_drafts_card.dart';
import '../bridge/persistent_repair_models.dart';
import 'persistent_repairs_panel.dart';
import '../activity/target_operation_coordinator.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import 'persistent_repair_draft_store.dart';
import 'repair_drafts_section.dart';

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
    this.onOpenEnhancementLearning,
    required this.onAddRule,
    required this.onReviewAndAddRule,
    this.ruleDraftStore,
    this.persistentRepairs,
    this.targetOperations,
    this.connectionControlsBuilder,
    this.onResumeRuleDraft,
    this.onContinueRepairDraft,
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
    this.policyOverviewBuilder,
    this.onOpenCustomPolicy,
    this.onOpenEnhancementGrants,
    this.authorizationSummary,
    this.routingStatus,
    this.onOpenSmartRouting,
    this.appScopeEntry,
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
  final RuleDraftStore? ruleDraftStore;
  final PersistentRepairClientPort? persistentRepairs;
  final TargetOperationCoordinator? targetOperations;
  final VoidCallback? onOpenEnhancementLearning;
  final ConnectionControlsBuilder? connectionControlsBuilder;
  final Future<void> Function(RuleOverlayDraft)? onResumeRuleDraft;
  final ValueChanged<PersistentRepairDraft>? onContinueRepairDraft;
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
  final WidgetBuilder? policyOverviewBuilder;
  final VoidCallback? onOpenCustomPolicy;
  final VoidCallback? onOpenEnhancementGrants;
  final Widget? authorizationSummary, routingStatus, appScopeEntry;
  final VoidCallback? onOpenSmartRouting;

  @override
  Widget build(BuildContext context) {
    final config = runtimeConfig;
    Widget runtimePanel() => RuntimeConfigPanel(
          profile: profile,
          config: config!,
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
        );
    if (section == RuntimeConfigSection.policy &&
        config != null &&
        profile != null &&
        policyOverviewBuilder != null) {
      return RoutingPolicyWorkspace(
        key: ValueKey('routing:${profile!.id}:${profile!.contentSha256}'),
        overview: policyOverviewBuilder!(context),
        status: routingStatus,
        authorizationSummary: authorizationSummary,
        onOpenGrants: busy ? null : onOpenEnhancementGrants,
        onOpenLearning: busy ? null : onOpenEnhancementLearning,
        onOpenCustom: onOpenCustomPolicy,
        appScopeEntry: appScopeEntry,
      );
    }
    return ExperiencePageContent(
      child: LayoutBuilder(builder: (context, constraints) {
        final layout = AtlasPageLayout(constraints.maxWidth);
        return Semantics(
          identifier: rulesPageScrollSemanticsIdentifier,
          child: ListView(
            keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
            key: rulesPageScrollKey,
            restorationId: rulesPageScrollSemanticsIdentifier,
            padding: layout.padding.copyWith(top: layout.gap),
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
                  const SizedBox(height: 10),
                ],
                if (section == RuntimeConfigSection.rules &&
                    onOpenSmartRouting != null)
                  RoutingColumns(
                    primary: RoutingSummaryCard(
                      buttonKey: const Key('rules-open-smart-routing'),
                      icon: Icons.alt_route_rounded,
                      title: context.t.routingWorkspaceTitle,
                      body: context.t.isZh
                          ? '管理换线授权和排序偏好。本页的静态覆盖规则先于 YAML 匹配。'
                          : 'Manage rerouting permissions and ranking here. Static overrides match before YAML rules.',
                      onTap: onOpenSmartRouting,
                    ),
                    secondary: runtimePanel(),
                  )
                else
                  runtimePanel(),
                SizedBox(height: layout.gap),
                if (section != RuntimeConfigSection.policy &&
                    profile != null &&
                    persistentRepairs != null)
                  PersistentRepairsPanel(
                      hideWhenEmpty: true,
                      showPendingOperation: false,
                      operations: targetOperations,
                      connectionControlsBuilder: connectionControlsBuilder,
                      profileDisplayName: profile!.sourceName,
                      key: ValueKey('repairs:${config.profileId}'),
                      client: persistentRepairs!,
                      profileId: config.profileId),
                if (section != RuntimeConfigSection.policy &&
                    !(targetOperations?.persistentDrafts != null &&
                        connectionControlsBuilder != null &&
                        onContinueRepairDraft != null) &&
                    ruleDraftStore != null &&
                    onResumeRuleDraft != null)
                  RuleDraftsCard(
                    hideWhenEmpty: true,
                    key: ValueKey('drafts:${config.profileId}'),
                    store: ruleDraftStore!,
                    profileId: config.profileId,
                    configurationRevision: config.configurationRevision,
                    busy: busy,
                    onResume: onResumeRuleDraft!,
                  ),
                if (section != RuntimeConfigSection.policy &&
                    targetOperations?.persistentDrafts != null &&
                    connectionControlsBuilder != null &&
                    onContinueRepairDraft != null)
                  RepairDraftsSection(
                      hideEmptyDrafts: true,
                      key: ValueKey('repair-draft-section:${config.profileId}'),
                      ruleDraftStore: ruleDraftStore,
                      onResumeRule: onResumeRuleDraft,
                      busy: busy,
                      profileId: config.profileId,
                      profile: profile,
                      configurationRevision: config.configurationRevision,
                      operations: targetOperations!,
                      connectionControlsBuilder: connectionControlsBuilder!,
                      onContinue: onContinueRepairDraft!),
              ],
            ],
          ),
        );
      }),
    );
  }
}
