import 'dart:async';

import 'package:flutter/material.dart';

import '../app_route.dart';
import '../app_strings.dart';
import '../app_scope/app_vpn_scope_page.dart';
import '../widgets/presentation.dart';
import '../activity/target_evidence_page.dart';
import '../activity/target_evidence_presentation.dart' show targetEndpoint;
import '../activity/target_details_page.dart';
import '../activity/target_verification_page.dart';
import '../activity/runtime_dns_diagnostics_page.dart';
import '../activity/target_operation_pending_card.dart';
import '../activity/enhancement_target_cache_page.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/target_verification_models.dart';
import '../bridge/daily_use_models.dart';
import '../bridge/control_v1_transport.dart' show scanAndroidSubscriptionQr;
import '../bridge/models.dart';
import '../design/connection_controls.dart';
import '../design/relief_background.dart';
import '../design/experience_components.dart';
import '../config/config_node_field.dart';
import '../config/config_policy_presets.dart';
import '../config/config_widgets.dart';
import '../diagnostics/diagnostics_page.dart';
import '../diagnostics/connection_readiness.dart';
import '../diagnostics/runtime_session_scope.dart';
import '../rules/rules_page.dart';
import '../rules/smart_routing_status_banner.dart';
import '../rules/routing_grant_status.dart';
import 'routing_policy_presentation.dart';
import '../rules/local_drafts_page.dart';
import '../rules/enhancement_grants_page.dart';
import '../rules/runtime_config_panel.dart';
import '../profile/profile_lifecycle_page.dart';
import '../profile/profile_source_sheet.dart';
import '../profile/profile_hydration_state.dart';
import 'advanced_workspace.dart';
import 'app_settings_sheet.dart';
import 'fastest_route_insights_card.dart';
import 'home_controller.dart';
import 'home_dialogs.dart';
import 'home_shell.dart'
    show HomeOperationFeedback, homeBackSemanticsIdentifier;
import 'home_connection_controls.dart';
import 'current_status_explanation_sheet.dart';
import 'home_status_explanation.dart';
import 'simple_home_page.dart';
import 'ordinary_traffic_entry.dart';
import 'home_traffic_overview.dart';
import 'home_network_inspector.dart';
import 'home_network_scene.dart';
import 'home_selector_selection_result.dart';
import '../rules/ordinary_traffic_scope.dart';

/// Maps one immutable controller snapshot to exactly one visible product route.
class HomePagePresenter {
  const HomePagePresenter({
    required this.controller,
    required this.dialogs,
    this.enableDevelopmentSampleProfile = false,
    this.activityBrowseStorage,
    this.accessNavigation,
    this.onOpenRecentProblems,
    this.preferRecentProblems = false,
    this.spatialAccess = false,
    this.accessRefresh = 0,
    this.onSpatialAccessChanged,
    this.focusedTarget,
    this.onFocusTarget,
  });

  final HomeController controller;
  final HomeDialogs dialogs;
  final bool enableDevelopmentSampleProfile;
  final PageStorageBucket? activityBrowseStorage;
  final AccessNavigation? accessNavigation;
  final VoidCallback? onOpenRecentProblems;
  final bool preferRecentProblems;
  final bool spatialAccess;
  final int accessRefresh;
  final ValueChanged<bool>? onSpatialAccessChanged;
  final TargetIdentityView? focusedTarget;
  final ValueChanged<TargetIdentityView>? onFocusTarget;

  Future<void> pickFile(HomeRoute route) => controller.pickProfileFile(
        tabIndexAfterImport: route.index,
        confirmPreview: dialogs.confirmProfileImport,
      );

  void openStatusExplanation(BuildContext context, {VoidCallback? onImport}) {
    showCurrentStatusExplanation(
      context,
      changes: controller,
      readExplanation: () {
        final current = controller.state;
        return homeStatusExplanation(
          t: context.t,
          profile: current.profile,
          hasProfileDraft: current.profileEditor.hasUnsavedChanges,
          profileAuthorityUnavailable: current.profile == null &&
              current.profileHydration.status !=
                  ProfileHydrationStatus.noActiveProfile,
          runtimeConfig: current.runtimeConfig,
          tunnelStatus: current.tunnelStatus,
          statusReadUnconfirmed: current.tunnelStatusUnconfirmed,
          smartRouting: current.smartRouting,
          busy: current.operation.busy || current.tunnelMutationBlocked,
          startInProgress: current.tunnelStartInProgress,
          stopInProgress: current.tunnelStopInProgress,
        );
      },
      onImport: onImport ??
          () => controller.selectDestination(HomeRoute.advancedProfiles),
      onOpenProfileDraft: () =>
          controller.selectRoute(HomeRoute.advancedProfiles),
      onStart: () => controller.startTunnel(
          tabIndexAfterStart: controller.state.route.index,
          confirmRecovery: dialogs.confirmTunnelRecovery),
      onOpenDiagnostics: () =>
          controller.selectRoute(HomeRoute.advancedDiagnostics),
      onRecheckTunnelStatus: () =>
          controller.syncTunnelStatus(ensureFreshAfterActive: true),
    );
  }

  Future<void> openSettings(BuildContext context,
          {bool openQuickSettingsGuide = false}) =>
      showNetPilotSettingsSheet(
        context,
        appDiagnostics: controller.state.hostDiagnostics?.app,
        controller: controller,
        openQuickSettingsGuide: openQuickSettingsGuide,
        onQuickSettingsAcknowledged: controller.acknowledgeQuickSettingsHint,
        onOpenDiagnostics: () => openDetailDiagnostics(context),
      );

  Future<void> saveProfileDraft() =>
      controller.state.profileEditor.canImportAsNew
          ? controller.importProfile(
              confirmPreview: dialogs.confirmProfileImport,
              tabIndexAfterImport: HomeRoute.home.index,
            )
          : controller.saveProfileChanges(
              reviewImpact: (preview, currentPolicy, tunnelStatus) =>
                  dialogs.reviewProfileSaveImpact(
                preview: preview,
                currentPolicy: currentPolicy,
                tunnelStatus: tunnelStatus,
              ),
            );

  Future<void> openProfileMaintenance(
    BuildContext context, {
    ProfileCreationSource? creationSource,
    ProfileSubscriptionReview? subscriptionUpdate,
    ProfileView? notificationProfile,
    ({String url, String? name})? initialSubscription,
  }) async {
    final client = controller.dailyUseClient;
    final latest = controller.state;
    final prefilled = initialSubscription != null;
    if (client == null ||
        latest.profileEditor.hasUnsavedChanges ||
        (!prefilled &&
            notificationProfile == null &&
            (latest.operation.busy || latest.tunnelMutationBlocked))) {
      return;
    }
    if (subscriptionUpdate != null &&
        subscriptionUpdate.source.profileId !=
            (notificationProfile ?? latest.workspace.profile)?.id) {
      return;
    }
    if (!prefilled && creationSource != null && !controller.canChangeProfiles) {
      return;
    }
    bool canChangeProfiles() =>
        controller.canChangeProfiles &&
        (!prefilled ||
            (!controller.state.operation.busy &&
                controller.externalProfileActionsReady));

    await Navigator.of(context).push<void>(MaterialPageRoute(
      builder: (_) => ListenableBuilder(
        listenable: controller.profileMaintenanceChanges,
        builder: (_, __) => ProfileLifecyclePage(
          client: client,
          androidConnectionOwnerRulesAvailable:
              controller.androidConnectionOwnerRulesAvailable,
          creationSource: creationSource,
          initialSubscription: initialSubscription,
          recoveringStartup: controller.state.recoveringStartup,
          scanSubscriptionQr: controller.androidInspections == null
              ? null
              : scanAndroidSubscriptionQr,
          reviewSubscriptionUpdate: subscriptionUpdate,
          canChangeProfiles: canChangeProfiles,
          authority: controller.profileMaintenanceChanges,
          connectionControlsBuilder: (context,
              {required localOperationInProgress, required compact}) {
            if (creationSource != null && canChangeProfiles()) {
              return const SizedBox.shrink();
            }
            return HomeConnectionControls(
                controller: controller,
                localOperationInProgress: localOperationInProgress,
                compact: compact);
          },
          profile: notificationProfile ?? controller.state.workspace.profile,
          pickFile: controller.pickProfileBackupFile,
          releaseContent: controller.releaseProfileBackupContent,
          exportBackup: controller.exportProfileBackup,
          readSavedYaml: controller.canExportProfileYaml &&
                  (notificationProfile == null ||
                      notificationProfile.id ==
                          controller.state.workspace.profile?.id)
              ? controller.readSavedProfileYaml
              : null,
          onSaved: controller.synchronizeProfileMaintenanceCommit,
          onConnectProfile: (created) async {
            final selected = controller.state.profile;
            if (!context.mounted ||
                selected?.id != created.id ||
                selected?.contentSha256 != created.contentSha256) {
              return;
            }
            controller.showHome();
            await controller.startTunnel(
              tabIndexAfterStart: HomeRoute.home.index,
              confirmRecovery: dialogs.confirmTunnelRecovery,
            );
          },
        ),
      ),
    ));
  }

  // A secondary page opened from a sheet or a target lives above that caller.
  // The main destinations continue to use the controller's route history.
  void _refreshDiagnostics() {
    unawaited(controller.refreshRuntimeData(force: true, full: true));
    unawaited(controller.syncHostDiagnostics());
    unawaited(
        controller.syncNotificationPermission(ensureFreshAfterActive: true));
  }

  Future<void> openDetailDiagnostics(BuildContext context) {
    return Navigator.of(context).push<void>(MaterialPageRoute(
      builder: (routeContext) => AfterRouteTransition(
          onReady: _refreshDiagnostics,
          child: ConnectionControlsScope(
            controlsBuilder: (context,
                    {required localOperationInProgress, required compact}) =>
                HomeConnectionControls(
                    controller: controller,
                    localOperationInProgress: localOperationInProgress,
                    compact: compact),
            child: Scaffold(
              appBar: AppBar(
                leading: Semantics(
                    identifier: homeBackSemanticsIdentifier,
                    child: const BackButton()),
                title: Text(routeContext.t.diagnostics),
              ),
              body: AtlasWorkspaceBackdrop(
                  child: SafeArea(
                      child: ListenableBuilder(
                listenable: controller.presentationChanges,
                builder: (context, _) => LayoutBuilder(
                    builder: (context, constraints) => Column(
                          children: [
                            Expanded(
                                child: _buildPage(
                                    context, HomeRoute.advancedDiagnostics,
                                    stacked: true)),
                            if (controller.state.operation.error ??
                                    controller.state.operation.notice
                                case final message?)
                              ConstrainedBox(
                                  constraints: BoxConstraints(
                                      maxHeight: constraints.maxHeight * .34),
                                  child: SingleChildScrollView(
                                      child: HomeOperationFeedback(
                                          message: message,
                                          isError: controller
                                                  .state.operation.error !=
                                              null))),
                          ],
                        )),
              ))),
            ),
          )),
    ));
  }

  Widget build(BuildContext context, {(String, String)? customPolicyOwner}) {
    final state = controller.state;
    if (state.route == HomeRoute.home && customPolicyOwner == null) {
      final home = LayoutBuilder(builder: (context, pane) {
        // Both toolbar and bottom navigation preserve the full pane width.
        final paneWidth = pane.hasBoundedWidth
            ? pane.maxWidth
            : MediaQuery.sizeOf(context).width -
                MediaQuery.paddingOf(context).horizontal;
        return _buildPage(context, HomeRoute.home,
            inlineTargetDetail:
                TargetEvidencePage.supportsInlineDetail(context, paneWidth));
      });
      final profile = state.workspace.profile;
      final grants = controller.enhancementGrants;
      if (profile == null || grants == null) return home;
      return RoutingGrantReader(
          client: grants,
          profileId: profile.id,
          configurationRevision:
              state.workspace.runtimeConfig?.configurationRevision ?? '',
          child: home);
    }
    return _buildPage(context,
        customPolicyOwner == null ? state.route : HomeRoute.advancedPolicy,
        customPolicyOwner: customPolicyOwner);
  }

  RuntimeEvidenceOwner? liveNetworkOwner({bool requireConfirmed = true}) {
    final latest = controller.state;
    final activeProfile = latest.workspace.profile;
    if (activeProfile == null ||
        !latest.tunnelAuthorityReady ||
        (requireConfirmed && latest.operation.tunnelReadWarning != null) ||
        latest.tunnelStopInProgress ||
        latest.tunnelStatus.lifecycle.state !=
            TunnelLifecycleStateView.running) {
      return null;
    }
    return currentRuntimeEvidenceOwner(
        profileId: activeProfile.id, tunnelStatus: latest.tunnelStatus);
  }

  bool showsLiveAtlas(BuildContext context) {
    final state = controller.state;
    final profile = state.profile;
    return state.route == HomeRoute.home &&
        profile != null &&
        state.runtimeConfig != null &&
        liveNetworkOwner() != null &&
        vpnReadiness(
              desktopHost: context.t.isDesktop,
              hasProfile: true,
              tunnelStatus: state.tunnelStatus,
            ).state ==
            VpnReadinessState.runningHealthy;
  }

  Widget _buildPage(BuildContext context, HomeRoute route,
      {bool inlineTargetDetail = false,
      bool stacked = false,
      (String, String)? customPolicyOwner}) {
    final state = controller.state;
    final workspace = state.workspace;
    final profile = workspace.profile;
    final interactionsBlocked =
        state.operation.busy || state.tunnelMutationBlocked;

    final liveOwner = liveNetworkOwner();
    final readTelemetry = controller.readLiveConnectionTelemetry;
    final monitorSource =
        state.tunnelStatus.runtime.monitor?.routeAuthoritySource;
    final desktopOwnerEpoch = context.t.isDesktop &&
            liveOwner != null &&
            monitorSource != null &&
            monitorSource.profileId == liveOwner.profileId &&
            monitorSource.artifactSha256 ==
                'sha256:${liveOwner.artifact.configSha256}'
        ? monitorSource.ownerEpoch
        : null;
    final mapOwner = liveNetworkOwner(requireConfirmed: false);
    final liveVersion = workspace.runtimeConfig?.stateVersion;
    final liveRevision = workspace.runtimeConfig?.configurationRevision;
    final targetEvidenceClient = controller.targetEvidenceClient;
    final verificationClient = controller.targetVerificationClient;
    final targetOperations = controller.targetOperations;

    TunnelStatusView? readDailyTunnelStatus() {
      final latest = controller.state;
      return latest.tunnelAuthorityReady ? latest.tunnelStatus : null;
    }

    bool currentLiveScope() {
      if (!controller.isActive || liveOwner == null || profile == null) {
        return false;
      }
      final currentWorkspace = controller.state.workspace;
      return currentWorkspace.profile?.id == profile.id &&
          currentWorkspace.profile?.contentSha256 == profile.contentSha256 &&
          currentWorkspace.runtimeConfig?.configurationRevision ==
              liveRevision &&
          liveNetworkOwner() == liveOwner;
    }

    final clearTargetMemory = liveOwner == null ||
            profile == null ||
            targetOperations?.enhancementCacheClient == null
        ? null
        : (TargetIdentityView target) => controller.resetLearnedRouteMemory(
            profile, target,
            isCurrentOwner: currentLiveScope);

    void openObservedTargetCheck(TargetIdentityView target) {
      if (!context.mounted ||
          !currentLiveScope() ||
          !canVerifyObservedTarget(target) ||
          profile == null ||
          verificationClient == null ||
          targetOperations == null) {
        return;
      }
      showNewTargetVerification(
        context,
        client: verificationClient,
        profile: profile,
        operations: targetOperations,
        target: target,
        authority: controller,
        isCurrentOwner: currentLiveScope,
        readTunnelStatus: readDailyTunnelStatus,
        connectionControlsBuilder: (context,
                {required localOperationInProgress, required compact}) =>
            HomeConnectionControls(
          controller: controller,
          localOperationInProgress: localOperationInProgress,
          compact: compact,
        ),
      );
    }

    final checkObserved = verificationClient == null ||
            targetOperations == null ||
            liveOwner == null
        ? null
        : openObservedTargetCheck;

    void openDnsDiagnostics([String host = '']) {
      final client = controller.dnsDiagnosticsClient;
      if (client == null || profile == null) return;
      final owner = profile;
      final revision = workspace.runtimeConfig?.configurationRevision ?? '';
      Navigator.of(context).push<void>(MaterialPageRoute(
          builder: (_) => RuntimeDnsDiagnosticsPage(
                initialSearch: host,
                client: client,
                profile: owner,
                configurationRevision: revision,
                authority: controller,
                isCurrentOwner: () =>
                    controller.state.workspace.profile?.id == owner.id &&
                    controller.state.workspace.profile?.contentSha256 ==
                        owner.contentSha256 &&
                    (controller.state.workspace.runtimeConfig
                                ?.configurationRevision ??
                            '') ==
                        revision &&
                    controller.state.tunnelAuthorityReady &&
                    controller.state.tunnelStatus.lifecycle.state ==
                        TunnelLifecycleStateView.running &&
                    !controller.state.tunnelStopInProgress,
                connectionControlsBuilder: (context,
                        {required localOperationInProgress,
                        required compact}) =>
                    HomeConnectionControls(
                        controller: controller,
                        localOperationInProgress: localOperationInProgress,
                        compact: compact),
              )));
    }

    Widget targetConnectionControls(BuildContext context,
            {required bool localOperationInProgress, required bool compact}) =>
        HomeConnectionControls(
            controller: controller,
            localOperationInProgress: localOperationInProgress,
            compact: compact);

    late final Widget Function(String revision, Widget saved)? savedScopeAction;

    void openAppScope(
        {String? initialSearchQuery, String? initialHighlightPackage}) {
      final client = controller.dailyUseClient;
      final latest = controller.state;
      if (!context.mounted ||
          client == null ||
          profile == null ||
          latest.workspace.profile?.id != profile.id ||
          latest.workspace.profile?.contentSha256 != profile.contentSha256 ||
          latest.operation.busy ||
          latest.tunnelMutationBlocked ||
          latest.profileEditor.hasUnsavedChanges ||
          ((initialSearchQuery != null || initialHighlightPackage != null) &&
              !currentLiveScope())) {
        return;
      }
      Navigator.of(context).push<void>(MaterialPageRoute(
        builder: (_) => AppVpnScopePage(
          client: client,
          profileId: profile.id,
          initialSearchQuery: initialSearchQuery,
          initialHighlightPackage: initialHighlightPackage,
          loadAppLabel: controller.androidInspections?.loadInstalledAppLabel,
          loadAppIcon: controller.androidInspections?.loadInstalledAppIcon,
          clearInstalledAppCaches:
              controller.androidInspections?.clearInstalledAppCaches,
          readLockdownEnabled:
              controller.androidInspections?.readVpnLockdownEnabled,
          onSaved: controller.synchronizeProfileMaintenanceCommit,
          savedActionBuilder: savedScopeAction,
          connectionControlsBuilder: targetConnectionControls,
        ),
      ));
    }

    final hasAppScope =
        controller.dailyUseClient != null && !context.t.isDesktop;
    final setupAppScope = hasAppScope &&
            !interactionsBlocked &&
            !state.profileEditor.hasUnsavedChanges
        ? openAppScope
        : null;
    final routingPaused =
        isSmartRoutingPaused(state.smartRouting, workspace.runtimeConfig);
    void openSmartRouting() => controller.selectRoute(HomeRoute.advancedPolicy);

    Future<void> openEnhancementGrants(
        {TargetIdentityView? target,
        bool ordinary = false,
        bool showPresetsFirst = false,
        bool targetOnly = false,
        bool requireLiveScope = false,
        String? restoreGrantSha256,
        VoidCallback? onOrdinarySetupFinished,
        DailyRuleHint? hint}) async {
      final client = controller.enhancementGrants;
      final needsLiveScope = requireLiveScope || restoreGrantSha256 != null;
      if (!context.mounted ||
          client == null ||
          profile == null ||
          controller.targetOperations == null ||
          ((needsLiveScope || onOrdinarySetupFinished != null) &&
              !currentLiveScope())) {
        return;
      }
      final ownerProfile = profile;
      await Navigator.of(context).push<void>(MaterialPageRoute(
          builder: (grantContext) => ListenableBuilder(
                listenable: controller.presentationChanges,
                builder: (context, _) {
                  final latest = controller.state;
                  final currentConfig = latest.workspace.runtimeConfig;
                  final policy = routingPolicyPresentation(currentConfig);
                  final sameProfile =
                      latest.workspace.profile?.id == ownerProfile.id &&
                          latest.workspace.profile?.contentSha256 ==
                              ownerProfile.contentSha256;
                  return EnhancementGrantsPage(
                    currentPolicyName: sameProfile &&
                            (policy.kind ==
                                    RoutingPolicyPresentationKind.builtIn ||
                                policy.kind ==
                                    RoutingPolicyPresentationKind.custom)
                        ? routingPolicyName(context.t, policy)
                        : null,
                    currentPolicyId: sameProfile ? policy.builtInId : null,
                    onOpenRoutingPolicy: sameProfile
                        ? () {
                            Navigator.of(grantContext)
                                .popUntil((route) => route.isFirst);
                            openSmartRouting();
                          }
                        : null,
                    onOpenAppScope: sameProfile &&
                            hasAppScope &&
                            !latest.operation.busy &&
                            !latest.tunnelMutationBlocked &&
                            !latest.profileEditor.hasUnsavedChanges
                        ? openAppScope
                        : null,
                    client: client,
                    operations: controller.targetOperations!,
                    initialTarget: target,
                    targetOnly: targetOnly,
                    restoreGrantSha256: restoreGrantSha256,
                    ordinaryTraffic: ordinary,
                    showPresetsFirst: showPresetsFirst,
                    onOrdinarySetupFinished: onOrdinarySetupFinished,
                    suggestedRule: hint,
                    openAdvanced: ordinary || targetOnly
                        ? () => openEnhancementGrants(
                            requireLiveScope: requireLiveScope)
                        : null,
                    authority: controller,
                    observedRuntime:
                        sameProfile ? latest.tunnelStatus.runtime : null,
                    authorityToken: () {
                      final current = controller.state;
                      return EnhancementGrantAuthorityToken.fromSnapshot(
                          profileId: current.workspace.profile?.id,
                          profileContentSha256:
                              current.workspace.profile?.contentSha256,
                          config: current.workspace.runtimeConfig,
                          tunnel: current.tunnelStatus,
                          authorityReady: current.tunnelAuthorityReady,
                          stopInProgress: current.tunnelStopInProgress);
                    },
                    profileId: ownerProfile.id,
                    profileName: ownerProfile.sourceName,
                    loadSource: () =>
                        controller.enhancementGrantSource(ownerProfile.id),
                    isCurrent: () =>
                        (!needsLiveScope || currentLiveScope()) &&
                        controller.state.workspace.profile?.id ==
                            ownerProfile.id &&
                        controller.state.workspace.profile?.contentSha256 ==
                            ownerProfile.contentSha256,
                    connectionControlsBuilder: (context,
                            {required localOperationInProgress,
                            required compact}) =>
                        HomeConnectionControls(
                            controller: controller,
                            localOperationInProgress: localOperationInProgress,
                            compact: compact),
                  );
                },
              )));
    }

    final scopeGrants = controller.enhancementGrants;
    savedScopeAction =
        profile == null || scopeGrants == null || targetOperations == null
            ? null
            : (revision, saved) => RoutingGrantReader(
                client: scopeGrants,
                profileId: profile.id,
                configurationRevision: revision,
                child: ListenableBuilder(
                  listenable: controller.presentationChanges,
                  builder: (context, _) {
                    final latest = controller.state;
                    final status = RoutingGrantStatus.maybeOf(context);
                    if (status == null ||
                        status.reviewCount == 0 ||
                        latest.workspace.profile?.id != profile.id ||
                        latest.workspace.profile?.contentSha256 !=
                            profile.contentSha256 ||
                        latest.workspace.runtimeConfig?.configurationRevision !=
                            revision) {
                      return saved;
                    }
                    final tunnel = latest.tunnelStatus.lifecycle;
                    final canReview =
                        tunnel.state == TunnelLifecycleStateView.running &&
                            tunnel.profileId == profile.id &&
                            !latest.tunnelStatusUnconfirmed;
                    return AppScopeReviewAction(
                      connected: canReview,
                      onPressed: !canReview ||
                              latest.operation.busy ||
                              latest.tunnelMutationBlocked ||
                              latest.profileEditor.hasUnsavedChanges
                          ? null
                          : () => openEnhancementGrants(
                              ordinary: !status.needsFullReview),
                    );
                  },
                ));
    final openTargetPermission = profile == null ||
            controller.enhancementGrants == null ||
            targetOperations == null
        ? null
        : (TargetIdentityView target) =>
            openEnhancementGrants(target: target, targetOnly: true);
    final adjustObserved = liveOwner == null ? null : openTargetPermission;
    final restoreObserved = liveOwner == null ||
            controller.enhancementGrants == null ||
            targetOperations == null
        ? null
        : (HomeNetworkConnection line) {
            final grant = line.observation.routeDecision?.grantSha256;
            if (line.observation.routeSource != RuntimeRouteSource.netpilot ||
                grant == null ||
                grant.isEmpty ||
                !currentLiveScope()) {
              return;
            }
            openEnhancementGrants(
                    target: line.target, restoreGrantSha256: grant)
                .ignore();
          };

    Future<String?> resolveOwnerPackage(
        OrdinaryTargetObservationView event) async {
      final uid = event.uid;
      if (!currentLiveScope() ||
          liveOwner == null ||
          uid == null ||
          event.profileId != profile?.id ||
          event.profileContentSha256 != profile?.contentSha256 ||
          event.configurationRevision != liveRevision ||
          event.artifactSha256 != liveOwner.artifact.configSha256 ||
          event.validUntilUnixMs <= DateTime.now().millisecondsSinceEpoch) {
        return null;
      }
      return controller.androidInspections?.packageForUid(uid);
    }

    final manageOwnerScope = controller.dailyUseClient != null &&
            liveOwner != null &&
            !interactionsBlocked &&
            !state.profileEditor.hasUnsavedChanges
        ? (String package) => openAppScope(initialSearchQuery: package)
        : null;

    final openTarget = targetEvidenceClient == null || liveOwner == null
        ? null
        : (TargetIdentityView target) {
            if (!context.mounted || profile == null || !currentLiveScope()) {
              return;
            }
            final navigator = Navigator.of(context);
            navigator.push<void>(MaterialPageRoute(
                builder: (_) => TargetDetailsPage(
                      key: ValueKey(target),
                      client: targetEvidenceClient,
                      profile: profile,
                      target: target,
                      prioritizeRoutingHistory: true,
                      resolveOwnerPackage: resolveOwnerPackage,
                      onOpenAppScope: manageOwnerScope,
                      reviewedConfigurationRevision: liveRevision ?? '',
                      authority: controller,
                      isCurrentOwner: currentLiveScope,
                      targetOperations: targetOperations,
                      verificationClient: verificationClient,
                      temporaryClient: controller.temporaryTargetRoutes,
                      loadTemporaryAuthoritySource: () =>
                          controller.enhancementGrantSource(profile.id),
                      dailyRoutingClient: controller.enhancementGrants,
                      readDailyTunnelStatus: readDailyTunnelStatus,
                      onOpenDailyRule: (hint) => openEnhancementGrants(
                          ordinary: true, hint: hint, requireLiveScope: true),
                      onOpenEnhancementGrant: adjustObserved,
                      connectionControlsBuilder: targetConnectionControls,
                      onChanged: (_) {},
                      onOpenDiagnostics: () => openDetailDiagnostics(context),
                    )));
          };

    void openConfiguredNodeTraffic(NodeView node) {
      final capturedProfile = profile;
      final expectedOwner = liveOwner;
      final version = liveVersion;
      if (capturedProfile == null ||
          expectedOwner == null ||
          version == null ||
          !capturedProfile.nodes.contains(node) ||
          !currentLiveScope()) {
        return;
      }
      Future<HomeNodeInspection?> read() async {
        final reply = await controller
            .readHomeTraffic(expectedOwner.profileId)
            .timeout(const Duration(seconds: 5));
        if (!currentLiveScope() ||
            reply.profileId != expectedOwner.profileId ||
            !reply.stateVersion.covers(version)) {
          return null;
        }
        final scene = HomeNetworkScene.build(
            profile: capturedProfile, snapshot: reply, owner: expectedOwner);
        final matches = scene.nodes.where((item) =>
            item.configured &&
            item.kind == HomeNetworkNodeKind.proxy &&
            item.name == node.displayName &&
            item.protocol == node.type);
        if (matches.length != 1) return null;
        final match = matches.single;
        final traffic =
            controller.state.tunnelStatus.runtime.monitor?.sessionNodeTraffic;
        return (
          node: match,
          connections: scene.connectionsForNode(match.id),
          sessionTraffic: traffic == null
              ? null
              : traffic[match.name] ?? (upload: 0, download: 0),
        );
      }

      showHomeNodeDetails(context, read(),
          onCheck: checkObserved,
          onOpen: openTarget,
          onRestoreRouting: restoreObserved);
    }

    Future<void> startTunnel(HomeRoute route) => controller.startTunnel(
          tabIndexAfterStart: route.index,
          confirmRecovery: dialogs.confirmTunnelRecovery,
        );
    Future<void> runTunnelSecondaryAction() =>
        controller.runTunnelSecondaryAction(
          confirmRecovery: dialogs.confirmTunnelRecovery,
          confirmStopRecovery: dialogs.confirmStopTunnelRecovery,
        );
    Future<void> exportDiagnostics() async {
      final evidenceLevel = await dialogs.chooseDiagnosticExportEvidenceLevel();
      if (evidenceLevel == null || !context.mounted) return;
      await controller.exportDiagnostics(evidenceLevel: evidenceLevel);
    }

    // These are exact-session decisions, independent of grouped access
    // results. Never infer a route change from a matching destination name.
    Widget? sessionRouteHistory() {
      if (liveOwner == null || state.route != HomeRoute.activity) return null;
      final wins = controller.routingWinsFor(liveOwner);
      if (wins.recent.isEmpty ||
          desktopOwnerEpoch != null &&
              !wins.matchesProducer(desktopOwnerEpoch)) {
        return null;
      }
      return FastestRouteInsightsCard(
        key: ValueKey((wins, desktopOwnerEpoch)),
        observations: wins.recent,
        activityEntry: true,
        reroutes: wins.reroutes,
        trials: wins.trials,
        peakDownloadBps: wins.peakDownloadBps,
        onInspectTarget: openTarget,
      );
    }

    Widget targetPage({
      String initialSearch = '',
      PageStorageBucket? browseStorage,
      bool preferRecentProblems = false,
      bool spatialByDefault = false,
      ValueChanged<bool>? onSpatialChanged,
    }) =>
        TargetEvidencePage(
          key: browseStorage == null ? null : ValueKey(browseStorage),
          browseStorage: browseStorage,
          navigation: browseStorage == null ? null : accessNavigation,
          initialSearch: initialSearch,
          inlineDetails: state.route == HomeRoute.activity,
          sessionRouteHistory: sessionRouteHistory(),
          refreshRevision: accessRefresh,
          initialFocusedTarget:
              state.route == HomeRoute.activity ? focusedTarget : null,
          preferRecentProblems: preferRecentProblems,
          resolveOwnerPackage: resolveOwnerPackage,
          onOpenAppScope: manageOwnerScope,
          spatialByDefault: spatialByDefault,
          onSpatialChanged: onSpatialChanged,
          tunnelStatus: state.tunnelAuthorityReady ? state.tunnelStatus : null,
          readDailyTunnelStatus: readDailyTunnelStatus,
          client: targetEvidenceClient,
          onOpenDnsDiagnostics:
              controller.dnsDiagnosticsClient == null || profile == null
                  ? null
                  : openDnsDiagnostics,
          verificationClient: controller.targetVerificationClient,
          temporaryClient: controller.temporaryTargetRoutes,
          loadTemporaryAuthoritySource: profile == null
              ? null
              : () => controller.enhancementGrantSource(profile.id),
          targetOperations: controller.targetOperations,
          dailyRoutingClient: controller.enhancementGrants,
          onOpenDailyRule: (hint) =>
              openEnhancementGrants(ordinary: true, hint: hint),
          onOpenEnhancementGrant: openTargetPermission,
          onAdjustRouting: adjustObserved,
          profile: profile,
          authority: controller,
          configurationRevision:
              workspace.runtimeConfig?.configurationRevision ?? '',
          isCurrentOwner: (id, hash, revision) =>
              controller.state.workspace.profile?.id == id &&
              controller.state.workspace.profile?.contentSha256 == hash &&
              (controller.state.workspace.runtimeConfig
                          ?.configurationRevision ??
                      '') ==
                  revision,
          connectionControlsBuilder: targetConnectionControls,
          onOpenDetailDiagnostics: () => openDetailDiagnostics(context),
          onOpenDiagnostics: browseStorage == null
              ? () => openDetailDiagnostics(context)
              : () => controller.selectRoute(HomeRoute.advancedDiagnostics),
          onOpenConfiguration: () =>
              controller.selectRoute(HomeRoute.advancedProfiles),
        );

    void openMaintenance({
      ProfileCreationSource? creationSource,
      ProfileSubscriptionReview? subscriptionUpdate,
    }) =>
        openProfileMaintenance(context,
            creationSource: creationSource,
            subscriptionUpdate: subscriptionUpdate);

    final canUseProfileSources = controller.dailyUseClient != null;
    void importSubscription() =>
        openMaintenance(creationSource: ProfileCreationSource.subscription);
    void restoreBackup() =>
        openMaintenance(creationSource: ProfileCreationSource.backup);

    void chooseImportSource() {
      final latest = controller.state;
      if (latest.operation.busy ||
          latest.tunnelMutationBlocked ||
          latest.profileEditor.hasUnsavedChanges) {
        return;
      }
      showProfileSourceSheet(context,
          title: context.t.importProfile,
          fileSemanticsIdentifier: configPickProfileFileSemanticsIdentifier,
          profileMutationBlocked: !controller.canChangeProfiles,
          onPickFile: () => pickFile(HomeRoute.home),
          onImportSubscription:
              canUseProfileSources ? importSubscription : null,
          onRestoreBackup: canUseProfileSources ? restoreBackup : null);
    }

    void selectPolicy(BuiltInPolicyResolutionView policy) =>
        controller.reviewAndSelectBuiltInPolicy(policy,
            confirmSelection: () =>
                dialogs.confirmBuiltInPolicySelection(policy));

    if (route == HomeRoute.home) {
      final introduceProfile =
          profile != null && controller.showsProfileIntroduction(profile);
      // Match the onboarding actions after the guide has been dismissed.
      // Only the policy screen can resume a paused routing preference.
      Future<void> openHomeRouting({bool requireLiveScope = false}) async {
        if (routingPaused) {
          if (!requireLiveScope || currentLiveScope()) openSmartRouting();
          return;
        }
        final full =
            RoutingGrantStatus.maybeOf(context)?.needsFullReview ?? false;
        await openEnhancementGrants(
            ordinary: !full,
            requireLiveScope: requireLiveScope,
            onOrdinarySetupFinished:
                requireLiveScope && !full && introduceProfile
                    ? () => controller.dismissProfileIntroduction(profile)
                    : null);
      }

      final canGuideRouting = profile != null &&
          controller.enhancementGrants != null &&
          targetOperations != null;
      final probeInProgress = state.pathProbeInProgress;
      final selectorOverrides = workspace.runtimeConfig?.selectorOverrides;
      final stoppedSelectors = state.tunnelStatus.lifecycle.state ==
                  TunnelLifecycleStateView.stopped &&
              !state.tunnelStatusUnconfirmed
          ? profile?.proxyGroups
              .where((group) =>
                  group.type.toLowerCase() == 'select' &&
                  (group.proxies.isEmpty ||
                      selectorOverrides?.selections.containsKey(group.name) ==
                          true))
              .toList(growable: false)
          : null;
      return SimpleHomePage(
        connectionInHeader: true,
        networkWorkspaceActive: mapOwner != null && liveVersion != null,
        trafficOverview: mapOwner == null || liveVersion == null
            ? profile == null || profile.nodes.isEmpty
                ? null
                : ConfiguredNodeField(nodes: profile.nodes)
            : HomeTrafficOverview(
                owner: mapOwner,
                sessionRoutingWins: controller.routingWinsFor(mapOwner),
                desktopOwnerEpoch: desktopOwnerEpoch,
                liveWorkspace: true,
                snapshotAuthorityConfirmed: liveOwner != null,
                minimumStateVersion: liveVersion,
                profile: profile,
                runtimeConfig: workspace.runtimeConfig,
                sessionNodeTraffic:
                    liveOwner == null ? null : controller.sessionNodeTraffic,
                pathProbeResult: workspace.pathProbeResult,
                readLiveSelectorGroups: controller.readLiveSelectorGroups,
                recheckSelectorAuthority: () =>
                    controller.syncTunnelStatus(ensureFreshAfterActive: true),
                onSelectGroupMember: liveOwner == null || profile == null
                    ? null
                    : (action, {required closeExistingConnections}) async {
                        if (!currentLiveScope()) {
                          return const HomeSelectorSelectionResult(
                              HomeSelectorSelectionStatus.failed);
                        }
                        return controller.setSelectorGroupSelection(action,
                            closeExistingConnections: closeExistingConnections);
                      },
                probeInProgress: probeInProgress,
                recentSelectorProbes: controller.recentSelectorProbes,
                selectorProbeChanges: controller.selectorProbeChanges,
                onProbeGroup:
                    !controller.supportsSelectorGroupProbes || liveOwner == null
                        ? null
                        : (groupName) async => currentLiveScope()
                            ? controller.probeSelectorGroup(groupName)
                            : null,
                onProbePaths: !controller.supportsPathProbes ||
                        liveOwner == null ||
                        interactionsBlocked && !probeInProgress
                    ? null
                    : () {
                        final latest = controller.state;
                        if (currentLiveScope() &&
                            !latest.operation.busy &&
                            !latest.tunnelMutationBlocked) {
                          controller.probeQuickPaths();
                        }
                      },
                smartRoutingEnabled: canGuideRouting ? !routingPaused : null,
                onConfigureAdaptiveRouting:
                    liveOwner != null && canGuideRouting && !interactionsBlocked
                        ? () => openHomeRouting(requireLiveScope: true)
                        : null,
                read: controller.readHomeTraffic,
                readLiveConnectionTelemetry: readTelemetry == null
                    ? null
                    : (owner) =>
                        readTelemetry(desktopOwnerEpoch ?? '', owner: owner),
                liveTelemetryChanges: desktopOwnerEpoch == null
                    ? null
                    : controller.liveTelemetryChanges,
                loadAppIcon:
                    controller.androidInspections?.loadInstalledAppIcon,
                closeConnection: controller.runtimeInspections?.closeConnection,
                closeAllConnections: interactionsBlocked
                    ? null
                    : controller.runtimeInspections?.closeAllConnections,
                onClearTargetMemory: clearTargetMemory,
                onManageAppScope: !context.t.isDesktop &&
                        liveOwner != null &&
                        controller.dailyUseClient != null &&
                        !interactionsBlocked &&
                        !state.profileEditor.hasUnsavedChanges
                    ? (package) =>
                        openAppScope(initialHighlightPackage: package)
                    : null,
                onOpen: openTarget,
                onOpenWorkspaceTarget: openTarget != null &&
                        onFocusTarget != null &&
                        inlineTargetDetail
                    ? (target) {
                        if (currentLiveScope()) onFocusTarget!(target);
                      }
                    : null,
                onCheck: checkObserved,
                onAdjustRouting: adjustObserved,
                onRestoreRouting: restoreObserved,
                onViewConfiguredNodeConnections:
                    liveOwner == null ? null : openConfiguredNodeTraffic,
                onOpenConfiguration: () =>
                    controller.selectRoute(HomeRoute.advancedProfiles),
              ),
        stoppedSelectorGroups: stoppedSelectors ?? const [],
        selectorOverrides: selectorOverrides,
        introduceProfile: introduceProfile,
        introducedProfileAppScopeSummary: introduceProfile && hasAppScope
            ? () => controller.dailyUseClient!.appVpnScope(profile.id)
            : null,
        introducedProfileRoutingAvailable: canGuideRouting,
        onConfigureIntroducedProfileRouting: canGuideRouting &&
                introduceProfile &&
                liveOwner != null &&
                !interactionsBlocked
            ? () => openEnhancementGrants(
                ordinary: true,
                onOrdinarySetupFinished: () =>
                    controller.dismissProfileIntroduction(profile))
            : null,
        onDismissProfileIntroduction: introduceProfile
            ? () => controller.dismissProfileIntroduction(profile)
            : null,
        ordinaryTrafficEntry: profile == null ||
                controller.enhancementGrants == null ||
                controller.targetOperations == null
            ? null
            : OrdinaryTrafficEntry(
                client: controller.enhancementGrants!,
                cache: controller.targetOperations?.enhancementCacheClient,
                owner: state.tunnelStatus.runtime.monitor?.routeAuthoritySource
                        ?.ownerEpoch ??
                    '',
                artifact: state.tunnelStatus.runtime.monitor
                        ?.routeAuthoritySource?.artifactSha256 ??
                    '',
                network: state.tunnelStatus.runtime.monitor?.adaptiveRoutePlan
                    ?.networkContextId,
                paused: routingPaused,
                profileId: profile.id,
                configurationRevision:
                    workspace.runtimeConfig?.configurationRevision ?? '',
                connected: state.tunnelStatus.lifecycle.state ==
                        TunnelLifecycleStateView.running &&
                    state.tunnelStatus.lifecycle.profileId == profile.id,
                onInspectTarget: openTarget,
                onClearTargetMemory: clearTargetMemory,
                onOpenSaved: () => openEnhancementGrants(),
                onOpen: openHomeRouting),
        profile: profile,
        profiles: workspace.profiles,
        runtimeConfig: workspace.runtimeConfig,
        tunnelStatus: state.tunnelStatus,
        notificationPermission: state.notificationPermission,
        smartRouting: state.smartRouting,
        profileHydration: state.profileHydration,
        hasProfileDraft: state.profileEditor.hasUnsavedChanges,
        busy: interactionsBlocked,
        startInProgress: state.tunnelStartInProgress,
        canCancelLocalTunnelStart: state.canCancelLocalTunnelStart,
        statusReadUnconfirmed: state.tunnelStatusUnconfirmed,
        onOpenConnectionDetails: () =>
            openStatusExplanation(context, onImport: chooseImportSource),
        stopInProgress: state.tunnelStopInProgress,
        failureResolutionInProgress: state.tunnelFailureResolutionInProgress,
        onImport: chooseImportSource,
        onPickFirstProfileFile: () => pickFile(HomeRoute.home),
        onImportSubscription: canUseProfileSources ? importSubscription : null,
        onRestoreBackup: canUseProfileSources ? restoreBackup : null,
        onSelectProfile: controller.selectProfile,
        onOpenProfiles: () =>
            controller.selectRoute(HomeRoute.advancedProfiles),
        onOpenActivity: onOpenRecentProblems ??
            () => controller.selectRoute(HomeRoute.activity),
        onOpenDiagnostics: () =>
            controller.selectRoute(HomeRoute.advancedDiagnostics),
        onStart: () => startTunnel(HomeRoute.home),
        onStop: runTunnelSecondaryAction,
        onOpenSystemSettings: controller.openAppSettings,
        showQuickSettingsHint: state.showQuickSettingsHint,
        onOpenQuickSettingsGuide: () =>
            openSettings(context, openQuickSettingsGuide: true),
        onAcknowledgeQuickSettingsHint: controller.acknowledgeQuickSettingsHint,
        onRetryProfileHydration: () => controller.retryProfileHydration(),
        runtimeRefreshInProgress: state.runtimeRefreshInProgress,
        onRefreshPolicy: () => controller.refreshRuntimeData(force: true),
        onOpenPolicy: openSmartRouting,
        introductionRanking: introduceProfile
            ? (
                catalog: state.builtInPolicyCatalog,
                loading: state.policyCatalogLoading,
                error: state.policyCatalogError,
                onRefresh: controller.refreshBuiltInPolicyCatalog,
                onSelect: selectPolicy,
              )
            : null,
        onOpenIntroducedProfileAppScope: setupAppScope,
        onReviewRoutingMigration: () => controller.migrateAdaptiveRoutingPolicy(
          confirmPreview: dialogs.confirmAdaptiveRoutingMigration,
        ),
      );
    }

    void openCustomPolicy() {
      if (profile == null) return;
      final owner = (profile.id, profile.contentSha256);
      Navigator.of(context).push<void>(MaterialPageRoute(
        builder: (pageContext) => ListenableBuilder(
          listenable: controller,
          builder: (pageContext, _) =>
              build(pageContext, customPolicyOwner: owner),
        ),
      ));
    }

    final openGrants = profile != null &&
            controller.enhancementGrants != null &&
            controller.targetOperations != null
        ? () => openEnhancementGrants(showPresetsFirst: true)
        : null;
    final routingConnected = !state.tunnelStatusUnconfirmed &&
        !state.tunnelStopInProgress &&
        state.tunnelStatus.lifecycle.state ==
            TunnelLifecycleStateView.running &&
        state.tunnelStatus.lifecycle.profileId == profile?.id;

    Widget? routingAuthorization() => profile == null || openGrants == null
        ? null
        : OrdinaryTrafficEntry(
            safetyFences: true,
            client: controller.enhancementGrants!,
            profileId: profile.id,
            configurationRevision:
                workspace.runtimeConfig?.configurationRevision ?? '',
            connected: routingConnected,
            paused: routingPaused,
            onOpen: openGrants,
          );

    final authorizationSummary = routingAuthorization();
    final advancedChild = switch (route) {
      HomeRoute.advancedProfiles => ConfigPage(
          policyPresets: profile == null
              ? null
              : ConfigPolicyPresets(
                  key: ValueKey((profile.id, profile.contentSha256)),
                  catalog: state.builtInPolicyCatalog,
                  current: workspace.runtimeConfig?.routingPolicy?.builtIn,
                  busy: interactionsBlocked ||
                      state.profileEditor.hasUnsavedChanges,
                  loading: state.policyCatalogLoading,
                  onLoad: controller.refreshBuiltInPolicyCatalog,
                  onSelect: selectPolicy,
                  onOpen: openSmartRouting,
                  onOpenGrants: openGrants,
                ),
          authorizationSummary: authorizationSummary,
          onViewNodeConnections: liveOwner == null || liveVersion == null
              ? null
              : openConfiguredNodeTraffic,
          onOpenLocalDrafts: controller.localDrafts == null
              ? null
              : () {
                  Navigator.of(context).push<void>(MaterialPageRoute(
                      builder: (_) => ListenableBuilder(
                          listenable: controller,
                          builder: (_, __) => LocalDraftsPage(
                              client: controller.localDrafts!,
                              profiles: controller.state.workspace.profiles,
                              connectionControlsBuilder: (context,
                                      {required localOperationInProgress,
                                      required compact}) =>
                                  HomeConnectionControls(
                                      controller: controller,
                                      localOperationInProgress:
                                          localOperationInProgress,
                                      compact: compact)))));
                },
          onOpenRouting: openSmartRouting,
          onOpenAppScope: hasAppScope ? openAppScope : null,
          onOpenRules: () => controller.selectRoute(HomeRoute.advancedRules),
          profileMaintenanceClient: controller.dailyUseClient,
          onReviewSubscriptionUpdate: (update) =>
              openMaintenance(subscriptionUpdate: update),
          onMaintainProfile: controller.dailyUseClient == null
              ? null
              : () => openMaintenance(),
          onRestoreBackup: controller.dailyUseClient == null
              ? null
              : () =>
                  openMaintenance(creationSource: ProfileCreationSource.backup),
          onImportSubscription: controller.dailyUseClient == null
              ? null
              : () => openMaintenance(
                  creationSource: ProfileCreationSource.subscription),
          profile: profile,
          editorSnapshot: state.profileEditor,
          profileHydration: state.profileHydration,
          hasSavedProfiles: workspace.profiles.isNotEmpty,
          controller: controller.contentController,
          busy: interactionsBlocked,
          profileMutationBlocked: !controller.canChangeProfiles,
          compiledHash: workspace.compiledPreview.hash,
          previewExpanded: controller.profilePreviewExpanded,
          onCollapsePreview: controller.collapseProfilePreview,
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
          onPickFile: () => pickFile(HomeRoute.home),
          onLoadSample: enableDevelopmentSampleProfile
              ? controller.loadSampleProfile
              : null,
          onSave: saveProfileDraft,
          onDiscard: controller.discardProfileChanges,
          onPreview: controller.canPreviewProfile
              ? controller.previewProfileArtifact
              : null,
          onRetryProfileHydration: controller.retryProfileHydration,
          profiles: workspace.profiles,
          profileEditorHasUnsavedChanges: state.profileEditor.hasUnsavedChanges,
          profileManagerTunnelStatus: state.tunnelStatus,
          onSelectProfile: controller.selectProfile,
          onSwitchConnectedProfile: state.lifecycleState == 'resumed' &&
                  state.tunnelReadWarning == null
              ? (summary) => controller.switchConnectedProfile(summary,
                  confirm: () => dialogs.confirmConnectedProfileSwitch(summary,
                      profiles: workspace.profiles))
              : null,
          onRenameProfile: (summary) => controller.renameProfile(
            summary,
            requestName: () => dialogs.requestProfileName(summary),
          ),
          onDeleteProfile: (summary) => controller.deleteProfile(
            summary,
            confirmDelete: () => dialogs.confirmDeleteProfile(summary,
                profiles: workspace.profiles),
          ),
        ),
      HomeRoute.advancedPolicy || HomeRoute.advancedRules => RulesPage(
          authorizationSummary:
              route == HomeRoute.advancedPolicy ? authorizationSummary : null,
          onOpenSmartRouting: openSmartRouting,
          routingStatus: workspace.runtimeConfig == null
              ? null
              : SmartRoutingStatusBanner(
                  config: workspace.runtimeConfig!,
                  profileName: profile?.sourceName ?? '',
                  paused: routingPaused,
                  connected: routingConnected,
                  source: monitorSource,
                  execution:
                      state.tunnelStatus.runtime.monitor?.scopedEnhancement,
                  busy: interactionsBlocked ||
                      state.profileEditor.hasUnsavedChanges,
                  catalog: state.builtInPolicyCatalog,
                  onSelect: selectPolicy,
                  onOpenGrants: openGrants,
                  onOpenCustom: openCustomPolicy,
                  onResumeSmartRouting: state.smartRouting
                      ? null
                      : () => controller.setSmartRoutingFromAdvanced(true,
                          confirmCreateCustomPolicy:
                              dialogs.confirmCreateCustomPolicy),
                  showBoundaryPills: route != HomeRoute.advancedPolicy ||
                      authorizationSummary == null,
                ),
          onOpenEnhancementLearning:
              controller.enhancementTargetCache == null ||
                      controller.targetOperations == null ||
                      profile == null
                  ? null
                  : () {
                      final owned = profile;
                      Navigator.of(context).push<void>(MaterialPageRoute(
                          builder: (_) => EnhancementTargetCachePageWidget(
                              client: controller.enhancementTargetCache!,
                              operations: controller.targetOperations!,
                              profileId: owned.id,
                              profileName: owned.sourceName,
                              authority: controller,
                              isCurrent: () =>
                                  controller.state.workspace.profile?.id ==
                                      owned.id &&
                                  controller.state.workspace.profile
                                          ?.contentSha256 ==
                                      owned.contentSha256,
                              connectionControlsBuilder: (context,
                                      {required localOperationInProgress,
                                      required compact}) =>
                                  HomeConnectionControls(
                                      controller: controller,
                                      localOperationInProgress:
                                          localOperationInProgress,
                                      compact: compact))));
                    },
          onOpenEnhancementGrants:
              openGrants == null ? null : openEnhancementGrants,
          onOpenCustomPolicy: openCustomPolicy,
          policyOverviewBuilder: customPolicyOwner != null
              ? null
              : (context) => Card(
                    margin: EdgeInsets.zero,
                    child: RoutingPolicyControl(
                      profile: profile!,
                      config: workspace.runtimeConfig,
                      catalog: state.builtInPolicyCatalog,
                      loading: state.policyCatalogLoading,
                      error: state.policyCatalogError,
                      smartRouting: state.smartRouting,
                      busy: interactionsBlocked,
                      refreshing: state.runtimeRefreshInProgress,
                      tunnelStatus: state.tunnelStatus,
                      onSelect: selectPolicy,
                      onRefreshCatalog: controller.refreshBuiltInPolicyCatalog,
                      onRefresh: () => controller.refreshRuntimeData(
                          force: true, full: true),
                      onOpenPolicy: openCustomPolicy,
                      onReviewMigration: () =>
                          controller.migrateAdaptiveRoutingPolicy(
                        confirmPreview: dialogs.confirmAdaptiveRoutingMigration,
                      ),
                    ),
                  ),
          appScopeEntry: hasAppScope
              ? Card(
                  margin: EdgeInsets.zero,
                  child: ListTile(
                    key: const Key('routing-app-scope'),
                    dense: true,
                    leading: const Icon(Icons.apps_outlined),
                    title: Text(context.t.isZh
                        ? '应用分流（VPN 入口）'
                        : 'App VPN scope (VPN entry)'),
                    trailing: const Icon(Icons.chevron_right),
                    onTap: setupAppScope,
                  ),
                )
              : null,
          persistentRepairs: controller.persistentRepairs,
          targetOperations: controller.targetOperations,
          connectionControlsBuilder: (context,
                  {required localOperationInProgress, required compact}) =>
              HomeConnectionControls(
                  controller: controller,
                  localOperationInProgress: localOperationInProgress,
                  compact: compact),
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
          ruleDraftStore: controller.ruleDraftStore,
          onContinueRepairDraft: (draft) {
            final target = draft.target;
            final endpoint = targetEndpoint(TargetIdentityView(
              kind: target.kind,
              value: target.value,
              port: target.port,
              protocol: target.protocol,
              family: target.family,
            ));
            Navigator.of(context).push<void>(MaterialPageRoute(
              builder: (routeContext) => Scaffold(
                appBar: AppBar(
                    title:
                        Text(routeContext.t.isZh ? '继续处理草稿' : 'Resume draft')),
                body: SafeArea(
                    child: ConnectionPageBody(
                  controlsBuilder: targetConnectionControls,
                  localOperationInProgress: false,
                  child: ListenableBuilder(
                    listenable: controller.presentationChanges,
                    child: targetPage(initialSearch: endpoint),
                    builder: (context, page) {
                      final latest = controller.state.workspace;
                      if (latest.profile?.id == draft.profileId &&
                          latest.profile?.contentSha256 ==
                              profile?.contentSha256 &&
                          latest.runtimeConfig?.configurationRevision ==
                              workspace.runtimeConfig?.configurationRevision) {
                        return page!;
                      }
                      return Center(
                          child: TextButton(
                        onPressed: Navigator.of(context).pop,
                        child: Text(context.t.isZh
                            ? '配置已变更，返回草稿'
                            : 'Profile changed. Return to drafts'),
                      ));
                    },
                  ),
                )),
              ),
            ));
          },
          onResumeRuleDraft: (draft) => controller.reviewAndAddRuleOverlay(
            draft,
            editRule: dialogs.createRuleOverlay,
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
      HomeRoute.activity => targetPage(
          browseStorage: activityBrowseStorage,
          preferRecentProblems: preferRecentProblems,
          spatialByDefault: spatialAccess,
          onSpatialChanged: onSpatialAccessChanged),
      HomeRoute.advancedDiagnostics => DiagnosticsPage(
          onRefreshOverview: _refreshDiagnostics,
          onOpenDnsDiagnostics:
              controller.dnsDiagnosticsClient == null || profile == null
                  ? null
                  : openDnsDiagnostics,
          showReadiness: true,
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
          onPickFile: () => pickFile(stacked ? state.route : route),
          onOpenConfig: () {
            if (stacked) {
              Navigator.of(context).popUntil((route) => route.isFirst);
            }
            controller.selectRoute(HomeRoute.advancedProfiles);
          },
          onProbe: controller.supportsPathProbes ? controller.probePaths : null,
          onRefreshRuntimeData: () =>
              controller.refreshRuntimeData(force: true, full: true),
          onClearRuntimeDiagnostics: () => controller.clearRuntimeDiagnostics(
            confirmClear: () => dialogs.confirmClearRuntimeDiagnostics(
              profileName: profile?.sourceName,
            ),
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
          onStartTunnel: () => startTunnel(stacked ? state.route : route),
          onStopTunnel: runTunnelSecondaryAction,
          onExportDiagnostics: exportDiagnostics,
          onOpenAppSettings: controller.openAppSettings,
          onOpenBatterySettings: controller.openBatteryOptimizationSettings,
          onRetryProfileHydration: controller.retryProfileHydration,
        ),
      HomeRoute.home => throw StateError('home route escaped its presenter'),
    };

    if (customPolicyOwner != null) {
      final zh = context.appLanguage == AppLanguage.zh;
      final currentOwner =
          profile == null ? null : (profile.id, profile.contentSha256);
      return ConnectionControlsScope(
        controlsBuilder: (context,
                {required localOperationInProgress, required compact}) =>
            HomeConnectionControls(
          controller: controller,
          localOperationInProgress: localOperationInProgress,
          compact: compact,
        ),
        child: Scaffold(
          key: const Key('routing-custom-page'),
          appBar: AppBar(title: Text(zh ? '高级自定义' : 'Advanced customization')),
          bottomNavigationBar: HomeConnectionControls(
            controller: controller,
            localOperationInProgress: false,
            compact: true,
          ),
          body: currentOwner != customPolicyOwner
              ? Padding(
                  padding: const EdgeInsets.all(24),
                  child: Text(zh
                      ? '当前配置已变更。请返回后重新打开设置。'
                      : 'The current configuration changed. Go back and reopen settings.'),
                )
              : Column(
                  children: [
                    if (controller.targetOperations != null)
                      TargetOperationPendingCard(
                        coordinator: controller.targetOperations!,
                        compact: true,
                        connectionControlsBuilder: (context,
                                {required localOperationInProgress,
                                required compact}) =>
                            HomeConnectionControls(
                                controller: controller,
                                localOperationInProgress:
                                    localOperationInProgress,
                                compact: compact),
                      ),
                    if (state.operation.error != null ||
                        state.operation.notice != null)
                      Padding(
                        padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                        child: Semantics(
                          liveRegion: true,
                          child: StatusBanner(
                            isError: state.operation.error != null,
                            message: (state.operation.error ??
                                    state.operation.notice)!
                                .text(context.t),
                          ),
                        ),
                      ),
                    Padding(
                      padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                      child: Text(zh
                          ? '已确认的更改会保存。返回不会撤销，修改预设会先审阅自定义策略。'
                          : 'Confirmed changes are saved. Going back does not undo them. Editing a preset first opens the custom policy review.'),
                    ),
                    Expanded(child: advancedChild),
                  ],
                ),
        ),
      );
    }

    final client = controller.enhancementGrants;
    final child = (route == HomeRoute.advancedProfiles ||
                route == HomeRoute.advancedPolicy) &&
            profile != null &&
            client != null
        ? RoutingGrantReader(
            key: ValueKey((profile.id, profile.contentSha256)),
            client: client,
            profileId: profile.id,
            configurationRevision: liveRevision ?? '',
            onActiveRead: route == HomeRoute.advancedPolicy &&
                    routingConnected &&
                    !routingPaused
                ? () {
                    if (!controller.isActive) return;
                    final current = controller.state;
                    if (current.lifecycleState != 'resumed' ||
                        current.operation.busy ||
                        current.route != HomeRoute.advancedPolicy ||
                        current.workspace.profile?.id != profile.id ||
                        current.workspace.runtimeConfig
                                ?.configurationRevision !=
                            liveRevision) {
                      return;
                    }
                    // Coalesce with resume and lifecycle reads. Never supersede a
                    // pending command or force another host read behind one.
                    unawaited(controller.syncTunnelStatus());
                  }
                : null,
            child: advancedChild)
        : advancedChild;
    if (!route.isSecondary) return child;
    return AdvancedWorkspace(
      route: route,
      profile: profile,
      tunnelStatus: state.tunnelStatus,
      busy: interactionsBlocked,
      startInProgress: state.tunnelStartInProgress,
      canCancelLocalTunnelStart: state.canCancelLocalTunnelStart,
      statusReadUnconfirmed: state.tunnelStatusUnconfirmed,
      stopInProgress: state.tunnelStopInProgress,
      failureResolutionInProgress: state.tunnelFailureResolutionInProgress,
      onStartTunnel: () => startTunnel(stacked ? state.route : route),
      onRunSecondaryTunnelAction: runTunnelSecondaryAction,
      child: child,
    );
  }
}
