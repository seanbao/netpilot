import 'package:flutter/widgets.dart';

import '../app_route.dart';
import '../config/config_widgets.dart';
import '../diagnostics/diagnostics_page.dart';
import '../diagnostics/tunnel_lifecycle.dart';
import '../rules/rules_page.dart';
import '../rules/runtime_config_panel.dart';
import 'advanced_workspace.dart';
import 'app_settings_sheet.dart';
import 'home_controller.dart';
import 'home_dialogs.dart';
import 'simple_home_page.dart';

/// Maps one immutable controller snapshot to exactly one visible product route.
class HomePagePresenter {
  const HomePagePresenter({
    required this.controller,
    required this.dialogs,
    this.enableDevelopmentSampleProfile = false,
  });

  final HomeController controller;
  final HomeDialogs dialogs;
  final bool enableDevelopmentSampleProfile;

  Widget build(BuildContext context) {
    final state = controller.state;
    final workspace = state.workspace;
    final profile = workspace.profile;
    final interactionsBlocked =
        state.operation.busy || state.tunnelMutationBlocked;

    Future<void> pickFile(HomeRoute route) => controller.pickProfileFile(
          tabIndexAfterImport: route.index,
          confirmPreview: dialogs.confirmProfileImport,
        );
    Future<void> startTunnel(HomeRoute route) => controller.startTunnel(
          tabIndexAfterStart: route.index,
          confirmRecovery: dialogs.confirmTunnelRecovery,
        );
    Future<void> runTunnelSecondaryAction() =>
        controller.runTunnelSecondaryAction(
          confirmRecovery: dialogs.confirmTunnelRecovery,
        );
    Future<void> exportDiagnostics() async {
      final evidenceLevel = await dialogs.chooseDiagnosticExportEvidenceLevel();
      if (evidenceLevel == null || !context.mounted) return;
      await controller.exportDiagnostics(evidenceLevel: evidenceLevel);
    }

    if (state.route == HomeRoute.home) {
      return SimpleHomePage(
        profile: profile,
        profiles: workspace.profiles,
        runtimeConfig: workspace.runtimeConfig,
        policyCatalog: state.builtInPolicyCatalog,
        policyCatalogLoading: state.policyCatalogLoading,
        policyCatalogError: state.policyCatalogError,
        onRefreshPolicyCatalog: controller.refreshBuiltInPolicyCatalog,
        tunnelStatus: state.tunnelStatus,
        notificationPermission: state.notificationPermission,
        smartRouting: state.smartRouting,
        profileHydration: state.profileHydration,
        busy: interactionsBlocked,
        stopInProgress: state.tunnelStopInProgress,
        failureResolutionInProgress: state.tunnelFailureResolutionInProgress,
        onImport: () => pickFile(HomeRoute.home),
        onSelectProfile: controller.selectProfile,
        onSelectPolicy: (policy) => controller.reviewAndSelectBuiltInPolicy(
          policy,
          confirmSelection: () => dialogs.confirmBuiltInPolicySelection(policy),
        ),
        onOpenProfiles: () =>
            controller.selectRoute(HomeRoute.advancedProfiles),
        onOpenDiagnostics: () =>
            controller.selectRoute(HomeRoute.advancedDiagnostics),
        onStart: () => startTunnel(HomeRoute.home),
        onStop: runTunnelSecondaryAction,
        onOpenSystemSettings: controller.openAppSettings,
        showQuickSettingsHint: state.showQuickSettingsHint,
        onOpenQuickSettingsGuide: () async {
          await showNetPilotSettingsSheet(
            context,
            appDiagnostics: state.hostDiagnostics?.app,
          );
          if (context.mounted) {
            await controller.acknowledgeQuickSettingsHint();
          }
        },
        onAcknowledgeQuickSettingsHint: controller.acknowledgeQuickSettingsHint,
        onRetryProfileHydration: () => controller.retryProfileHydration(),
        runtimeRefreshInProgress: state.runtimeRefreshInProgress,
        onRefreshPolicy: () => controller.refreshRuntimeData(force: true),
        onOpenPolicy: () => controller.selectRoute(HomeRoute.advancedPolicy),
        onReviewRoutingMigration: () => controller.migrateAdaptiveRoutingPolicy(
          confirmPreview: dialogs.confirmAdaptiveRoutingMigration,
        ),
      );
    }

    final route = state.route;
    final advancedChild = switch (route) {
      HomeRoute.advancedProfiles => ConfigPage(
          profile: profile,
          editorSnapshot: state.profileEditor,
          profileHydration: state.profileHydration,
          hasSavedProfiles: workspace.profiles.isNotEmpty,
          controller: controller.contentController,
          busy: interactionsBlocked,
          profileMutationBlocked: state.tunnelMutationBlocked ||
              profileMutationBlockedByTunnelAuthority(
                state: state.tunnelStatus.lifecycle.state,
                session: state.tunnelStatus.lifecycle.session,
              ),
          compiledHash: workspace.compiledPreview.hash,
          compiledConfig: workspace.compiledPreview.config,
          compiledWarnings: workspace.compiledPreview.warnings,
          compiledRuntimeRules: workspace.compiledPreview.runtimeRules,
          compiledExecutionSummary: workspace.compiledPreview.executionSummary,
          runtimeConfig: workspace.runtimeConfig,
          onEditRuleSource: (rule) => controller.reviewAndEditRuleOverlay(
            rule,
            editRule: dialogs.editRuleOverlay,
          ),
          onClearCacheSource: controller.clearDecisionCacheEntry,
          onPickFile: () => pickFile(HomeRoute.advancedProfiles),
          onLoadSample: enableDevelopmentSampleProfile
              ? controller.loadSampleProfile
              : null,
          onSave: () => state.profileEditor.canImportAsNew
              ? controller.importProfile(
                  confirmPreview: dialogs.confirmProfileImport,
                  tabIndexAfterImport: HomeRoute.advancedProfiles.index,
                )
              : controller.saveProfileChanges(
                  reviewImpact: (
                    preview,
                    currentPolicy,
                    tunnelStatus,
                  ) =>
                      dialogs.reviewProfileSaveImpact(
                    preview: preview,
                    currentPolicy: currentPolicy,
                    tunnelStatus: tunnelStatus,
                  ),
                ),
          onDiscard: controller.discardProfileChanges,
          onPreview: controller.previewProfileArtifact,
          onRetryProfileHydration: controller.retryProfileHydration,
          profiles: workspace.profiles,
          profileEditorHasUnsavedChanges: state.profileEditor.hasUnsavedChanges,
          profileManagerTunnelStatus: state.tunnelStatus,
          onSelectProfile: controller.selectProfile,
          onRenameProfile: (summary) => controller.renameProfile(
            summary,
            requestName: () => dialogs.requestProfileName(summary),
          ),
          onDeleteProfile: (summary) => controller.deleteProfile(
            summary,
            confirmDelete: () => dialogs.confirmDeleteProfile(summary),
          ),
        ),
      HomeRoute.advancedPolicy || HomeRoute.advancedRules => RulesPage(
          section: route == HomeRoute.advancedPolicy
              ? RuntimeConfigSection.policy
              : RuntimeConfigSection.rules,
          showReadiness: false,
          profile: profile,
          runtimeConfig: workspace.runtimeConfig,
          profileHydration: state.profileHydration,
          hasSavedProfiles: workspace.profiles.isNotEmpty,
          smartRouting: state.smartRouting,
          busy: interactionsBlocked,
          tunnelStopInProgress: state.tunnelStopInProgress,
          tunnelFailureResolutionInProgress:
              state.tunnelFailureResolutionInProgress,
          tunnelStatus: state.tunnelStatus,
          hostDiagnostics: state.hostDiagnostics,
          notificationPermission: state.notificationPermission,
          onPickFile: () => pickFile(route),
          onOpenConfig: () =>
              controller.selectRoute(HomeRoute.advancedProfiles),
          onPolicyChanged: (policy) =>
              controller.updateRuntimePolicyFromAdvanced(
            policy,
            confirmCreateCustomPolicy: dialogs.confirmCreateCustomPolicy,
          ),
          onSmartRoutingChanged: (value) =>
              controller.setSmartRoutingFromAdvanced(
            value,
            confirmCreateCustomPolicy: dialogs.confirmCreateCustomPolicy,
          ),
          onReviewRoutingMigration: () =>
              controller.migrateAdaptiveRoutingPolicy(
            confirmPreview: dialogs.confirmAdaptiveRoutingMigration,
          ),
          onAddRule: controller.addRuleOverlay,
          onReviewAndAddRule: (draft) => controller.reviewAndAddRuleOverlay(
            draft,
            editRule: dialogs.createRuleOverlay,
          ),
          onEditRule: controller.addRuleOverlay,
          onReviewRule: (rule) => controller.reviewAndEditRuleOverlay(
            rule,
            editRule: dialogs.editRuleOverlay,
          ),
          onDeleteRule: (rule) => controller.deleteRuleOverlay(
            rule,
            confirmDelete: () => dialogs.confirmDeleteRuleOverlay(rule),
          ),
          onClearCache: () => controller.clearDecisionCache(
            confirmClear: dialogs.confirmClearDecisionCache,
          ),
          onClearCacheEntry: controller.clearDecisionCacheEntry,
          onRestoreDecisionCache: controller.restoreDecisionCache,
          onStartTunnel: () => startTunnel(route),
          onStopTunnel: runTunnelSecondaryAction,
          onOpenDiagnostics: () =>
              controller.selectRoute(HomeRoute.advancedDiagnostics),
          onExportDiagnostics: exportDiagnostics,
          onOpenAppSettings: controller.openAppSettings,
          onOpenBatterySettings: controller.openBatteryOptimizationSettings,
          onRetryProfileHydration: controller.retryProfileHydration,
        ),
      HomeRoute.advancedDiagnostics => DiagnosticsPage(
          showReadiness: false,
          showTunnelActions: false,
          profile: profile,
          runtimeConfig: workspace.runtimeConfig,
          profileHydration: state.profileHydration,
          hasSavedProfiles: workspace.profiles.isNotEmpty,
          busy: interactionsBlocked,
          tunnelStopInProgress: state.tunnelStopInProgress,
          tunnelFailureResolutionInProgress:
              state.tunnelFailureResolutionInProgress,
          smartRouting: state.smartRouting,
          compileWarningCount: workspace.compiledPreview.warnings.length,
          tunnelStatus: state.tunnelStatus,
          hostDiagnostics: state.hostDiagnostics,
          notificationPermission: state.notificationPermission,
          probeUrlController: controller.probeUrlController,
          result: workspace.pathProbeResult,
          runtimeRefreshedAt: state.runtimeConfigRefreshedAt,
          runtimeRefreshInProgress: state.runtimeRefreshInProgress,
          exportDiagnosticsInProgress: state.exportDiagnosticsInProgress,
          onPickFile: () => pickFile(HomeRoute.advancedDiagnostics),
          onOpenConfig: () =>
              controller.selectRoute(HomeRoute.advancedProfiles),
          onProbe: controller.probePaths,
          onRefreshRuntimeData: () =>
              controller.refreshRuntimeData(force: true, full: true),
          onClearRuntimeDiagnostics: () => controller.clearRuntimeDiagnostics(
            confirmClear: dialogs.confirmClearRuntimeDiagnostics,
          ),
          onReviewAndAddRule: (draft) => controller.reviewAndAddRuleOverlay(
            draft,
            editRule: dialogs.reviewRuleOverlay,
          ),
          onReviewAndEditRule: (rule) => controller.reviewAndEditRuleOverlay(
            rule,
            editRule: dialogs.editRuleOverlay,
          ),
          onClearCacheEntry: controller.clearDecisionCacheEntry,
          onStartTunnel: () => startTunnel(HomeRoute.advancedDiagnostics),
          onStopTunnel: runTunnelSecondaryAction,
          onExportDiagnostics: exportDiagnostics,
          onOpenAppSettings: controller.openAppSettings,
          onOpenBatterySettings: controller.openBatteryOptimizationSettings,
          onRetryProfileHydration: controller.retryProfileHydration,
        ),
      HomeRoute.home => throw StateError('home route escaped its presenter'),
    };

    return AdvancedWorkspace(
      route: route,
      profile: profile,
      tunnelStatus: state.tunnelStatus,
      busy: interactionsBlocked,
      stopInProgress: state.tunnelStopInProgress,
      failureResolutionInProgress: state.tunnelFailureResolutionInProgress,
      onSectionSelected: controller.selectAdvancedSection,
      onStartTunnel: () => startTunnel(route),
      onRunSecondaryTunnelAction: runTunnelSecondaryAction,
      child: advancedChild,
    );
  }
}
