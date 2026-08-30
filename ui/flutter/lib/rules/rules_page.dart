import 'package:flutter/material.dart';
import '../app/netpilot_theme.dart';
import '../app_strings.dart';

import '../bridge/models.dart';
import '../control/control_widgets.dart';
import '../profile/profile_hydration_state.dart';
import '../profile/profile_widgets.dart';
import 'runtime_config_panel.dart';
import 'routing_policy_workspace.dart';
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
  final Widget? authorizationSummary;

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
        onOpenCustom: onOpenCustomPolicy,
      );
    }
    final wideHeader = MediaQuery.sizeOf(context).width >= 760 &&
        MediaQuery.textScalerOf(context).scale(1) <= 1.25;
    Widget? grantsEntry() => onOpenEnhancementGrants == null
        ? null
        : ExperienceSection(
            tone: ExperienceTone.action,
            child: ListTile(
              key: const Key('original-rule-enhancement-entry'),
              leading: const ExperienceIconTile(
                Icons.route_outlined,
                tone: ExperienceTone.action,
                size: 32,
              ),
              title: Text(context.t.reroutingPermissionsTitle,
                  style: Theme.of(context).textTheme.titleSmall),
              subtitle: Text(context.appLanguage == AppLanguage.zh
                  ? '按规则、策略组或单目标管理首包换线授权'
                  : 'Manage pre-packet rerouting grants by rule, group, or target'),
              trailing: const Icon(Icons.chevron_right_rounded, size: 19),
              onTap: busy ? null : onOpenEnhancementGrants,
            ));
    Widget? learningEntry() => profile != null &&
            onOpenEnhancementLearning != null
        ? ExperienceSection(
            child: ListTile(
                key: const Key('rules-enhancement-learning'),
                leading: const ExperienceIconTile(
                  Icons.manage_history_rounded,
                  tone: ExperienceTone.action,
                  size: 32,
                ),
                title: Text(
                    context.appLanguage == AppLanguage.zh
                        ? '选路学习记录'
                        : 'Routing learning records',
                    style: Theme.of(context).textTheme.titleSmall),
                subtitle: Text(context.appLanguage == AppLanguage.zh
                    ? '按目标审阅、清除或恢复本机选路观察缓存'
                    : 'Inspect, clear, or restore local routing observations'),
                onTap: busy ? null : onOpenEnhancementLearning,
                trailing: const Icon(Icons.chevron_right_rounded, size: 19)))
        : null;
    final grants = grantsEntry();
    final learning = learningEntry();

    return ExperiencePageContent(
      child: Semantics(
        identifier: rulesPageScrollSemanticsIdentifier,
        child: ListView(
          key: rulesPageScrollKey,
          restorationId: rulesPageScrollSemanticsIdentifier,
          padding: NetPilotLayout.pagePadding,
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
              if (wideHeader && grants != null && learning != null) ...[
                IntrinsicHeight(
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Expanded(child: grants),
                      const SizedBox(width: 10),
                      Expanded(child: learning),
                    ],
                  ),
                ),
                const SizedBox(height: 10),
              ] else if (grants != null) ...[
                grants,
                const SizedBox(height: 10),
              ],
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
              if (authorizationSummary case final fences?)
                LayoutBuilder(builder: (context, constraints) {
                  if (wideHeader && constraints.maxWidth >= 720) {
                    return Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Expanded(flex: 5, child: runtimePanel()),
                        const SizedBox(width: 8),
                        Expanded(flex: 7, child: fences),
                      ],
                    );
                  }
                  return Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      runtimePanel(),
                      const SizedBox(height: 8),
                      fences,
                    ],
                  );
                })
              else
                runtimePanel(),
              const SizedBox(height: 10),
              if (!(wideHeader && grants != null) && learning != null) learning,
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
      ),
    );
  }
}
