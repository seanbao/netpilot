import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../platform/desktop/desktop_proxy_tile.dart';
import '../bridge/models.dart';
import '../bridge/daily_use_models.dart';
import '../diagnostics/connection_readiness.dart';
import '../diagnostics/start_network_guidance.dart';
import '../design/connection_controls.dart';
import '../design/atlas_viewport.dart';
import '../design/experience_components.dart';
import '../design/experience_strings.dart';
import '../design/relief_background.dart';
import '../profile/profile_hydration_state.dart';
import '../profile/profile_name_presentation.dart';
import '../profile/profile_setup_card.dart';
import '../profile/profile_widgets.dart';
import '../widgets/tunnel_presentation.dart';
import '../rules/routing_grant_status.dart';
import 'adaptive_routing_presentation.dart';
import 'current_status_explanation_sheet.dart';
import 'home_status_explanation.dart';
import 'home_traffic_overview.dart';
import 'home_selector_group_sheet.dart';
import 'ordinary_traffic_entry.dart';
import 'routing_policy_presentation.dart';

const simpleHomeStatusSemanticsIdentifier = 'netpilot.home.status';
const simpleHomeStatusExplanationSemanticsIdentifier =
    'netpilot.home.status.explain';
const simpleHomeCurrentProfileSemanticsIdentifier =
    'netpilot.home.profile.current';
const simpleHomeOnboardingSemanticsIdentifier = 'netpilot.home.onboarding';
const simpleHomePickProfileFileSemanticsIdentifier =
    'netpilot.pick_profile_file';
const simpleHomeResumeProfileDraftSemanticsIdentifier =
    'netpilot.home.profile.resume_draft';
const simpleHomePolicySemanticsIdentifier = 'netpilot.home.policy';
const simpleHomePolicyPickerSemanticsIdentifier = 'netpilot.home.policy.open';
const simpleHomePolicySheetSemanticsIdentifier = 'netpilot.home.policy.sheet';
const simpleHomeCurrentPolicySemanticsIdentifier =
    'netpilot.home.policy.current';
const simpleHomeRouteSummarySemanticsIdentifier =
    'netpilot.home.routing.summary';
const simpleHomeQuickSettingsHintSemanticsIdentifier =
    'netpilot.home.quick_settings_hint';
const simpleHomeQuickSettingsGuideSemanticsIdentifier =
    'netpilot.home.quick_settings_hint.guide';
const simpleHomeQuickSettingsAcknowledgeSemanticsIdentifier =
    'netpilot.home.quick_settings_hint.acknowledge';
const simpleHomeMorePoliciesSemanticsIdentifier = 'netpilot.home.policy.more';
const simpleHomeStartSemanticsIdentifier = tunnelStartSemanticsIdentifier;
const simpleHomeStopSemanticsIdentifier = tunnelStopSemanticsIdentifier;
const simpleHomeScrollSemanticsIdentifier = 'netpilot.home.scroll';

typedef IntroductionRanking = ({
  BuiltInPolicyCatalogView? catalog,
  bool loading,
  String error,
  VoidCallback onRefresh,
  ValueChanged<BuiltInPolicyResolutionView> onSelect,
});

// A saved ranking policy can pause routing independently of the app switch.
bool isSmartRoutingPaused(bool smartRouting, RuntimeConfigView? config) =>
    !smartRouting ||
    config?.adaptiveRoutingPolicy?.optimizationEnabled == false ||
    config?.routingPolicy?.dynamicRulesEnabled == false;

class SimpleHomePage extends StatelessWidget {
  const SimpleHomePage({
    super.key,
    required this.profile,
    required this.profiles,
    required this.runtimeConfig,
    required this.tunnelStatus,
    required this.notificationPermission,
    this.smartRouting = true,
    this.hasProfileDraft = false,
    required this.busy,
    this.startInProgress = false,
    this.canCancelLocalTunnelStart = false,
    this.statusReadUnconfirmed = false,
    this.onOpenConnectionDetails,
    required this.stopInProgress,
    required this.failureResolutionInProgress,
    required this.onImport,
    this.onPickFirstProfileFile,
    this.onImportSubscription,
    this.onRestoreBackup,
    required this.onSelectProfile,
    required this.onOpenPolicy,
    required this.onOpenProfiles,
    required this.onOpenDiagnostics,
    this.onOpenActivity,
    this.ordinaryTrafficEntry,
    this.trafficOverview,
    this.stoppedSelectorGroups = const [],
    this.selectorOverrides,
    this.networkWorkspaceActive = false,
    this.connectionInHeader = false,
    required this.onStart,
    required this.onStop,
    required this.onOpenSystemSettings,
    this.showQuickSettingsHint = false,
    this.introduceProfile = false,
    this.introducedProfileRoutingAvailable = false,
    this.onConfigureIntroducedProfileRouting,
    this.introductionRanking,
    this.currentPolicyLabel,
    this.onOpenIntroducedProfileAppScope,
    this.introducedProfileAppScopeSummary,
    this.onDismissProfileIntroduction,
    this.onOpenQuickSettingsGuide,
    this.onAcknowledgeQuickSettingsHint,
    this.profileHydration = const ProfileHydrationState.noActiveProfile(
      attempt: 0,
    ),
    this.onRetryProfileHydration,
    this.runtimeRefreshInProgress = false,
    this.onRefreshPolicy,
    this.onReviewRoutingMigration,
  });

  final ProfileView? profile;
  final List<ProfileSummaryView> profiles;
  final RuntimeConfigView? runtimeConfig;
  final TunnelStatusView tunnelStatus;
  final NotificationPermissionView? notificationPermission;
  final bool smartRouting;
  final bool hasProfileDraft;
  final bool busy;
  final bool startInProgress;
  final bool canCancelLocalTunnelStart;
  final bool statusReadUnconfirmed;
  final VoidCallback? onOpenConnectionDetails;
  final bool stopInProgress;
  final bool failureResolutionInProgress;
  final VoidCallback onImport;
  final VoidCallback? onPickFirstProfileFile;
  final VoidCallback? onImportSubscription;
  final VoidCallback? onRestoreBackup;
  final ValueChanged<ProfileSummaryView> onSelectProfile;
  final VoidCallback onOpenProfiles;
  final VoidCallback onOpenDiagnostics;
  final VoidCallback? onOpenActivity;
  final Widget? ordinaryTrafficEntry;
  final Widget? trafficOverview;
  final List<ProxyGroupView> stoppedSelectorGroups;
  final SelectorGroupOverridesView? selectorOverrides;
  final bool networkWorkspaceActive;
  final bool connectionInHeader;
  final VoidCallback onStart;
  final VoidCallback onStop;
  final VoidCallback onOpenSystemSettings;
  final bool showQuickSettingsHint;
  final bool introduceProfile;
  final bool introducedProfileRoutingAvailable;
  final VoidCallback? onConfigureIntroducedProfileRouting;
  final IntroductionRanking? introductionRanking;
  final String? currentPolicyLabel;
  final Future<AppVpnScopeView> Function()? introducedProfileAppScopeSummary;
  final VoidCallback? onOpenIntroducedProfileAppScope;
  final VoidCallback? onDismissProfileIntroduction;
  final VoidCallback? onOpenQuickSettingsGuide;
  final VoidCallback? onAcknowledgeQuickSettingsHint;
  final ProfileHydrationState profileHydration;
  final VoidCallback? onRetryProfileHydration;
  final bool runtimeRefreshInProgress;
  final VoidCallback? onRefreshPolicy;
  final VoidCallback onOpenPolicy;
  final VoidCallback? onReviewRoutingMigration;

  bool get _routingPaused => isSmartRoutingPaused(smartRouting, runtimeConfig);

  @override
  Widget build(BuildContext context) {
    final picker = introductionRanking;
    final owner = profile;
    if (!introduceProfile || picker == null || owner == null) {
      return _buildHome(context, onOpenPolicy);
    }
    // Only the ranking shortcuts use the catalog. Resume and migration
    // stay on the settings page, with their own review and authorization.
    final canChoose = !_routingPaused &&
        runtimeConfig?.profileId == owner.id &&
        runtimeConfig?.routingPolicy?.authoritative == true &&
        !adaptiveRoutingPresentation(
          config: runtimeConfig,
          tunnelStatus: tunnelStatus,
          dynamicRulesEnabled: smartRouting,
        ).migrationPreviewRequired;
    return _PolicyCatalogLauncher(
      profileId: owner.id,
      profileContentSha256: owner.contentSha256,
      catalog: picker.catalog,
      loading: picker.loading,
      error: picker.error,
      selectedPolicyID: _selectedBuiltInPolicyID(runtimeConfig),
      busy: busy || !canChoose,
      onSelect: picker.onSelect,
      onRefresh: picker.onRefresh,
      builder: (open) => _buildHome(context, canChoose ? open : onOpenPolicy),
    );
  }

  Widget _buildHome(BuildContext context, VoidCallback onRanking) {
    final t = context.t;
    final state = tunnelStatus.lifecycle.state;
    final readiness = vpnReadiness(
      desktopHost: t.isDesktop,
      hasProfile: profile != null,
      tunnelStatus: tunnelStatus,
    );
    final profileAuthorityUnavailable = profile == null &&
        profileHydration.status != ProfileHydrationStatus.noActiveProfile;
    final healthState = readiness.state;
    final healthNeedsAction = healthState == VpnReadinessState.error ||
        healthState == VpnReadinessState.runningUnhealthy;
    final showNetworkWorkspace = networkWorkspaceActive &&
        trafficOverview != null &&
        profile != null &&
        healthState == VpnReadinessState.runningHealthy &&
        !statusReadUnconfirmed;
    final action = TunnelActionState(
      status: tunnelStatus,
      hasProfile: profile != null,
      busy: busy,
      startInProgress: startInProgress,
      canCancelLocalTunnelStart: canCancelLocalTunnelStart,
      stopInProgress: stopInProgress,
      failureResolutionInProgress: failureResolutionInProgress,
    );
    final stopAwaitingConfirmation = action.stopAwaitingConfirmation;
    final statusLabel = connectionStatusLabel(
      t,
      tunnelStatus,
      preparing: action.isPreparingStart,
      stopInProgress: stopInProgress,
      statusReadUnconfirmed: statusReadUnconfirmed,
    );

    void openConnectionDetails() {
      if (onOpenConnectionDetails case final open?) {
        open();
        return;
      }
      showCurrentStatusExplanation(
        context,
        readExplanation: () => homeStatusExplanation(
          t: context.t,
          profile: profile,
          profileAuthorityUnavailable: profileAuthorityUnavailable,
          hasProfileDraft: hasProfileDraft,
          runtimeConfig: runtimeConfig,
          tunnelStatus: tunnelStatus,
          statusReadUnconfirmed: statusReadUnconfirmed,
          smartRouting: smartRouting,
          busy: busy,
          startInProgress: startInProgress,
          stopInProgress: stopInProgress,
        ),
        onImport: onImport,
        onOpenProfileDraft: onOpenProfiles,
        onStart: onStart,
        onOpenDiagnostics: onOpenDiagnostics,
      );
    }

    final setupLabel = hasProfileDraft ? t.resumeProfileDraft : t.importProfile;
    final setupIdentifier = hasProfileDraft
        ? simpleHomeResumeProfileDraftSemanticsIdentifier
        : simpleHomePickProfileFileSemanticsIdentifier;
    final onSetup = busy ? null : (hasProfileDraft ? onOpenProfiles : onImport);
    Widget profileSetupAction() => Semantics(
          identifier: setupIdentifier,
          button: true,
          child: FilledButton.icon(
            onPressed: onSetup,
            iconAlignment: IconAlignment.end,
            icon: Icon(
                hasProfileDraft
                    ? Icons.edit_outlined
                    : Icons.arrow_forward_rounded,
                size: 18),
            label: Text(setupLabel, textAlign: TextAlign.center),
          ),
        );

    // Host session ownership survives unavailable Profile content. This dock
    // stays outside the scrollable content, including while another task runs.
    final String? actionIdentifier;
    final String actionLabel;
    final VoidCallback? onAction;
    if (action.hasSecondaryAction) {
      actionIdentifier = simpleHomeStopSemanticsIdentifier;
      actionLabel = secondaryTunnelLabel(t, action);
      onAction = action.canRunSecondaryAction ? onStop : null;
    } else if (profile != null) {
      actionIdentifier = simpleHomeStartSemanticsIdentifier;
      actionLabel = startTunnelLabel(t, action);
      onAction =
          !statusReadUnconfirmed && action.canStart && runtimeConfig != null
              ? onStart
              : null;
    } else {
      actionIdentifier = profileAuthorityUnavailable ? null : setupIdentifier;
      actionLabel = setupLabel;
      onAction = onSetup;
    }
    // Only a settled, configured phone session belongs in the offline view.
    // The header owns the single, always reachable Connect action.
    final offline = connectionInHeader &&
        !t.isDesktop &&
        !networkWorkspaceActive &&
        profile != null &&
        runtimeConfig != null &&
        !hasProfileDraft &&
        !action.hasSecondaryAction &&
        !startInProgress &&
        !stopInProgress &&
        !statusReadUnconfirmed &&
        healthState == VpnReadinessState.ready &&
        state == TunnelLifecycleStateView.stopped;
    final networkIssue = !t.isDesktop &&
            !statusReadUnconfirmed &&
            !startInProgress &&
            !stopInProgress &&
            profile != null &&
            runtimeConfig != null
        ? tunnelStatus.lastStartNetworkIssue
        : null;
    final setupInProgress = introduceProfile && profile != null;
    final connectedForSetup = setupInProgress &&
        healthState == VpnReadinessState.runningHealthy &&
        !statusReadUnconfirmed &&
        !stopInProgress &&
        tunnelStatus.lifecycle.profileId == profile!.id;
    final grants = RoutingGrantStatus.maybeOf(context)?.active;
    final scoped = tunnelStatus.runtime.monitor?.scopedEnhancement;
    // A one-off exception for a destination does not configure everyday
    // traffic. Keep the rule picker available when that's the only grant.
    final routingAuthorized =
        grants?.any((g) => g.scope.hasGroup() || g.scope.hasRule()) ??
            (connectedForSetup &&
                scoped != null &&
                scoped.current &&
                scoped.installed &&
                scoped.scopeCount > 0);
    final guideIncludesRouting = !routingAuthorized &&
        (introducedProfileRoutingAvailable ||
            onConfigureIntroducedProfileRouting != null);
    Widget? introduction;
    if (setupInProgress) {
      final policyLabel = currentPolicyLabel ??
          routingPolicyName(t, routingPolicyPresentation(runtimeConfig));
      final appScope = t.isDesktop ? null : onOpenIntroducedProfileAppScope;
      if (!connectedForSetup) {
        final vpnPrompt = t.isZh
            ? '若弹出系统的 VPN 连接请求，请同意。'
            : 'Allow the VPN connection if Android asks.';
        final permissionInstructions = t.isDesktop
            ? (t.isZh
                ? '连接后可复制顶部的代理地址，或开启系统代理。'
                : 'Then copy the proxy address above or enable the system proxy.')
            : notificationPermission?.required != false &&
                    notificationPermission?.granted != true
                ? t.isZh
                    ? '通知权限可跳过。$vpnPrompt'
                    : 'Notifications are optional. $vpnPrompt'
                : vpnPrompt;
        final String instruction;
        // Only point at the persistent Connect button when it is actionable.
        final readyInHeader = offline && action.canStart && !healthNeedsAction;
        if (statusReadUnconfirmed) {
          instruction = t.isDesktop
              ? (t.isZh
                  ? '请打开连接详情核对代理状态。'
                  : 'Check the proxy in Connection details.')
              : t.isZh
                  ? '暂时读不到 VPN 的状态。请先打开“连接详情”查看。'
                  : 'We couldn’t read the VPN status. Open Connection details to check it.';
        } else if (stopAwaitingConfirmation) {
          instruction = t.isZh
              ? '请先核对断开结果，再连接这份配置。'
              : 'Confirm the disconnection before connecting with this profile.';
        } else if (stopInProgress || action.isStopping) {
          instruction = t.isDesktop
              ? (t.isZh ? '代理正在停止，请稍候。' : 'Waiting for the proxy to stop.')
              : t.isZh
                  ? 'VPN 正在停止。等它停止后，点上方“连接”。'
                  : 'The VPN is stopping. When it has stopped, tap Connect above.';
        } else if (action.isPreparingStart ||
            action.isPending ||
            startInProgress) {
          instruction = t.isDesktop
              ? t.startingVpn
              : t.isZh
                  ? 'VPN 正在连接。$permissionInstructions'
                  : 'The VPN is connecting. $permissionInstructions';
        } else if (healthNeedsAction) {
          instruction = t.isZh
              ? '连接遇到问题。可打开“连接详情”查看如何处理。'
              : 'The connection hit a problem. Open Connection details for help.';
        } else if (action.isRunning) {
          instruction = t.isDesktop
              ? t.profileSwitchBlocked
              : t.isZh
                  ? 'VPN 正在使用另一份配置。先断开，再用这份配置连接。'
                  : 'The VPN is using another profile. Disconnect, then connect with this profile.';
        } else if (runtimeConfig == null) {
          instruction = t.isZh
              ? '当前还无法用这份配置连接。请打开“连接详情”查看。'
              : 'This profile can’t connect yet. Open Connection details to check why.';
        } else if (networkIssue != null) {
          instruction = networkIssue.help(t);
        } else if (readyInHeader) {
          instruction = permissionInstructions;
        } else {
          instruction = t.isZh
              ? '点上方「连接」。$permissionInstructions'
              : 'Tap Connect above. $permissionInstructions';
        }
        introduction = _HomeSetupStep(
          key: const Key('home-import-connect-step'),
          featured: offline,
          step: t.isZh ? '第 1 步' : 'Step 1',
          title: networkIssue != null
              ? networkIssue.title(t)
              : readyInHeader
                  ? (t.isZh ? '点右上角「连接」' : 'Tap Connect above')
                  : (t.isZh ? '连接这份配置' : 'Connect with this profile'),
          body: instruction,
          details: runtimeConfig != null &&
                  action.canStart &&
                  !healthNeedsAction &&
                  !statusReadUnconfirmed
              ? _BeforeConnectSettings(
                  key: ValueKey((
                    profile?.id,
                    profile?.contentSha256,
                    runtimeConfig!.configurationRevision,
                    profileHydration.attempt
                  )),
                  policyLabel: policyLabel,
                  onPolicy: onRanking,
                  onAppScope: appScope,
                  appScopeSummary: introducedProfileAppScopeSummary,
                  guideIncludesRouting: guideIncludesRouting)
              : null,
          action: onDismissProfileIntroduction == null
              ? null
              : TextButton(
                  onPressed: onDismissProfileIntroduction,
                  child: Text(t.isZh ? '跳过引导' : 'Skip guide'),
                ),
        );
      } else if (guideIncludesRouting) {
        final paused = _routingPaused;
        // Review is disabled when routing is paused. Lead to the policy
        // screen first, where only the user can decide to resume routing.
        final configure = busy
            ? null
            : paused
                ? onOpenPolicy
                : onConfigureIntroducedProfileRouting;
        final udpActive = scoped != null && scoped.current && scoped.udpEnabled;
        final instruction = busy
            ? t.isZh
                ? '操作完成后可继续设置。'
                : 'Continue setup when this operation finishes.'
            : configure == null
                ? t.isZh
                    ? '暂时无法读取这份配置的换线规则。'
                    : 'Routing rules are temporarily unavailable.'
                : paused
                    ? t.isZh
                        ? '智能选路已暂停。恢复后可选择规则。'
                        : 'Resume smart routing in settings to choose rules.'
                    : udpActive
                        ? t.isZh
                            ? '仅为匹配规则的新 TCP 连接和符合条件的新 UDP/QUIC 会话择优。'
                            : 'Compare routes for matching new TCP and eligible new UDP/QUIC sessions.'
                        : t.isZh
                            ? '为新 TCP 连接选线，仅限你授权的规则。'
                            : 'Compare paths for new TCP connections under rules you approve.';
        introduction = _RoutingSetupCard(
          key: const Key('home-first-connection-next-step'),
          instruction: instruction,
          policyLabel: policyLabel,
          paused: paused,
          showSettings: runtimeConfig != null,
          busy: busy,
          onPolicy: onRanking,
          onAppScope: appScope,
          onConfigure: configure,
          onDismiss: onDismissProfileIntroduction,
        );
      } else {
        introduction = _HomeSetupStep(
          key: const Key('home-first-connection-next-step'),
          title: t.isZh ? '回到常用应用试一次' : 'Try the app you want to use',
          body: t.isZh
              ? '如果刚才的访问仍有问题，可以回来查看访问记录。'
              : 'If the visit still fails, return here to review the access record.',
          action: onDismissProfileIntroduction == null
              ? null
              : TextButton(
                  onPressed: onDismissProfileIntroduction,
                  child: Text(t.isZh ? '知道了' : 'Got it'),
                ),
        );
      }
    }
    if (introduction != null) {
      introduction = ExperienceAnimatedSize(child: introduction);
    }
    final needsSetup = profile == null && !profileAuthorityUnavailable;
    final setupTitle =
        hasProfileDraft ? t.unsavedProfileDraft : t.profileSourceRequiredTitle;
    final setupBody = hasProfileDraft
        ? t.resumeProfileDraftBody
        : t.isZh
            ? '先预览再保存，连接后查看实时线路。'
            : 'Preview and save, then connect to see live routes.';
    final profileCard = profile == null || showNetworkWorkspace
        ? null
        : _CurrentProfileCard(
            profile: profile!,
            busy: busy,
            onOpenProfiles: onOpenProfiles,
          );
    final centerSetup = needsSetup ||
        (setupInProgress && !connectedForSetup && !showNetworkWorkspace);
    final routingEntry = profile == null ||
            (setupInProgress &&
                guideIncludesRouting &&
                ordinaryTrafficEntry != null)
        ? null
        : ordinaryTrafficEntry ??
            RoutingPolicyControl.overview(
              profile: profile!,
              config: runtimeConfig,
              smartRouting: smartRouting,
              busy: busy,
              refreshing: runtimeRefreshInProgress,
              tunnelStatus: tunnelStatus,
              onRefresh: onRefreshPolicy,
              onOpenOverview: onOpenPolicy,
              onReviewMigration: onReviewRoutingMigration,
            );
    final activityLink = onOpenActivity == null || profile == null
        ? null
        : ListTile(
            key: const Key('home-recent-access-problem'),
            onTap: onOpenActivity,
            leading: ExperienceIconTile(
              Icons.route_outlined,
              tone: ExperienceTone.action,
              size: showNetworkWorkspace ? 32 : 40,
            ),
            title: Text(t.isZh ? '排查访问问题' : 'Troubleshoot a recent visit',
                style: Theme.of(context).textTheme.titleSmall),
            subtitle: showNetworkWorkspace
                ? Text(
                    t.isZh
                        ? '查看近期访问，检查连接异常'
                        : 'Check the destination and route',
                    style: Theme.of(context).textTheme.bodySmall)
                : Text(
                    t.isZh
                        ? '查看异常记录，或检查指定地址'
                        : 'Inspect recent issues or check a specific address',
                  ),
            trailing: const Icon(Icons.arrow_forward_rounded, size: 20),
          );
    final welcome = needsSetup &&
        !hasProfileDraft &&
        !action.hasSecondaryAction &&
        !healthNeedsAction &&
        !statusReadUnconfirmed;
    final edgeToEdge = showNetworkWorkspace &&
        connectionInHeader &&
        AtlasViewport.maybeOf(context) != null;
    final workspace = Align(
      alignment: Alignment.topCenter,
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxWidth: edgeToEdge
              ? double.infinity
              : offline || (welcome && connectionInHeader)
                  ? 800
                  : centerSetup
                      ? 680
                      : NetPilotLayout.maximumContentWidth,
        ),
        child: LayoutBuilder(
          builder: (context, constraints) {
            final largeText = MediaQuery.textScalerOf(context).scale(1) > 1.3;
            final columns = !connectionInHeader &&
                !centerSetup &&
                !showNetworkWorkspace &&
                constraints.maxWidth >=
                    (largeText ? 860 : NetPilotLayout.dashboardColumnsMinWidth);
            final workspaceColumns = showNetworkWorkspace &&
                !largeText &&
                constraints.maxWidth - NetPilotLayout.pagePadding.horizontal >=
                    NetPilotLayout.dashboardColumnsMinWidth;
            final roomySetup = !action.hasSecondaryAction &&
                !largeText &&
                constraints.maxHeight >= 460;
            final showSources = needsSetup &&
                !hasProfileDraft &&
                !largeText &&
                !action.hasSecondaryAction &&
                constraints.maxHeight >= 300;
            final combinedSetup = needsSetup &&
                roomySetup &&
                constraints.maxWidth >= NetPilotLayout.dashboardColumnsMinWidth;
            final moveSetupAction =
                needsSetup && (connectionInHeader || roomySetup || showSources);
            final showWelcome = welcome && showSources;
            // Shrink decorative art before pushing source choices below the fold.
            final illustrationSize = showWelcome
                ? (constraints.maxHeight - (combinedSetup ? 220 : 396))
                    .clamp(72.0, 228.0)
                : 0.0;
            final firstRun = needsSetup
                ? Semantics(
                    identifier: simpleHomeOnboardingSemanticsIdentifier,
                    container: true,
                    child: moveSetupAction
                        ? ProfileSetupCard(
                            title: setupTitle,
                            body: setupBody,
                            action: showSources
                                ? FirstProfileSources(
                                    fileIdentifier: setupIdentifier,
                                    onPickFile:
                                        onPickFirstProfileFile ?? onImport,
                                    onImportSubscription: onImportSubscription,
                                    onRestoreBackup: onRestoreBackup,
                                    enabled: !busy && !statusReadUnconfirmed,
                                  )
                                : Align(
                                    alignment: AlignmentDirectional.centerStart,
                                    child: profileSetupAction(),
                                  ),
                            embedded: combinedSetup && !connectionInHeader,
                            illustrationSize: illustrationSize,
                            showProgress: !hasProfileDraft &&
                                !combinedSetup &&
                                !showWelcome,
                          )
                        : ExperienceMessage(
                            icon: hasProfileDraft
                                ? Icons.edit_note_rounded
                                : Icons.folder_open_outlined,
                            tone: ExperienceTone.action,
                            title: setupTitle,
                            body: setupBody,
                            action: action.hasSecondaryAction
                                ? profileSetupAction()
                                : null,
                          ),
                  )
                : null;
            final dockGuide = connectionInHeader
                ? null
                : combinedSetup
                    ? firstRun
                    : !connectedForSetup && roomySetup
                        ? introduction
                        : null;
            final showIntroductionAboveWorkspace = dockGuide == null &&
                (!showNetworkWorkspace || guideIncludesRouting);
            final prominent = !connectionInHeader &&
                !showNetworkWorkspace &&
                !moveSetupAction &&
                dockGuide == null &&
                !largeText &&
                constraints.maxHeight >= 390 &&
                constraints.maxWidth >= 360;
            final setupProfile =
                prominent || connectionInHeader ? null : profileCard;
            final statusCard = _HomeConnectionCard(
              statusLabel: statusLabel,
              statusValue: statusReadUnconfirmed
                  ? t.connectionStatusUnconfirmed
                  : action.isPreparingStart || stopAwaitingConfirmation
                      ? statusLabel
                      : networkIssue?.help(t) ??
                          homeHealthConclusion(t, healthState,
                              lifecycle: state),
              readiness: healthState,
              preparing: action.isPreparingStart,
              statusReadUnconfirmed: statusReadUnconfirmed,
              onOpenDetails: openConnectionDetails,
              actionLabel: actionLabel,
              actionIdentifier: moveSetupAction ? null : actionIdentifier,
              isSecondary: action.hasSecondaryAction,
              onAction: onAction,
              prominent: prominent,
              compact:
                  showNetworkWorkspace || dockGuide != null || moveSetupAction,
              guide: dockGuide,
              profileEntry: prominent && profile != null
                  ? _CurrentProfileCard(
                      profile: profile!,
                      busy: busy,
                      onOpenProfiles: onOpenProfiles,
                    )
                  : null,
            );
            final summary = Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                statusCard,
                if (columns && activityLink != null)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(12, 8, 12, 12),
                    child: ExperienceSection(child: activityLink),
                  ),
              ],
            );
            return Flex(
              direction: columns ? Axis.horizontal : Axis.vertical,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (!connectionInHeader)
                  SizedBox(
                    key: const ValueKey('home-connection-summary'),
                    width: columns ? constraints.maxWidth * .41 : null,
                    child: columns || constraints.maxHeight < 240
                        ? ConstrainedBox(
                            constraints: BoxConstraints(
                              maxHeight:
                                  constraints.maxHeight * (columns ? 1 : .65),
                            ),
                            child: SingleChildScrollView(
                              primary: false,
                              child: summary,
                            ),
                          )
                        : summary,
                  ),
                Expanded(
                  child: HomeRoutingGuideScope(
                    key: ValueKey(
                        (profile?.id, setupInProgress && !connectedForSetup)),
                    visible: showIntroductionAboveWorkspace &&
                        connectedForSetup &&
                        guideIncludesRouting,
                    child: _workspaceList(
                      edgeToEdge: edgeToEdge,
                      overview: profile != null && !profileAuthorityUnavailable
                          ? AnimatedSwitcher(
                              key: ValueKey((
                                'home-traffic-overview',
                                profile!.id,
                                profile!.contentSha256
                              )),
                              duration: ExperienceMotion.inspection(context),
                              switchInCurve: ExperienceMotion.curve,
                              switchOutCurve: ExperienceMotion.curve,
                              layoutBuilder: experienceSwitchLayout,
                              child: KeyedSubtree(
                                key: ValueKey((
                                  networkWorkspaceActive,
                                  trafficOverview?.runtimeType,
                                  trafficOverview?.key
                                )),
                                child:
                                    trafficOverview ?? const SizedBox.shrink(),
                              ),
                            )
                          : null,
                      beforeGroups: [
                        if (healthNeedsAction) ...[
                          ExperienceMessage(
                            icon: Icons.troubleshoot,
                            tone: ExperienceTone.caution,
                            title: homeHealthConclusion(
                              t,
                              healthState,
                              lifecycle: state,
                            ),
                            action: TextButton(
                              onPressed: onOpenDiagnostics,
                              child: Text(t.diagnostics),
                            ),
                          ),
                          const SizedBox(height: 8),
                        ],
                        if (profileAuthorityUnavailable)
                          ProfileHydrationCard(
                            state: profileHydration,
                            hasSavedProfiles: profiles.isNotEmpty,
                            onRetry: onRetryProfileHydration,
                          )
                        else if (profile == null) ...[
                          if (firstRun != null &&
                              (!combinedSetup || connectionInHeader))
                            if (showWelcome && connectionInHeader)
                              Container(
                                alignment: Alignment.center,
                                constraints: BoxConstraints(
                                  minHeight: constraints.maxHeight -
                                      NetPilotLayout.pagePadding.vertical,
                                ),
                                child: firstRun,
                              )
                            else
                              firstRun,
                        ] else ...[
                          if (offline) ...[
                            _OfflineWelcome(
                              networkIssue: networkIssue,
                              onDiagnostics: busy ? null : onOpenDiagnostics,
                              width: constraints.maxWidth,
                              height: constraints.maxHeight,
                              introduction: introduction,
                              onImport: busy ? null : onImport,
                            ),
                            const SizedBox(height: 12),
                          ] else if (introduction != null &&
                              showIntroductionAboveWorkspace) ...[
                            introduction,
                            const SizedBox(height: 8),
                          ],
                        ],
                      ],
                      afterGroups: [
                        if (profile != null) ...[
                          if (stoppedSelectorGroups.isNotEmpty)
                            const SizedBox(height: 8),
                          if (introduction != null &&
                              showNetworkWorkspace &&
                              !guideIncludesRouting) ...[
                            introduction,
                            const SizedBox(height: 10),
                          ],
                          if (!columns &&
                              !showNetworkWorkspace &&
                              activityLink != null) ...[
                            ExperienceSection(child: activityLink),
                            const SizedBox(height: 8),
                          ],
                          if (setupProfile != null ||
                              routingEntry != null ||
                              (showNetworkWorkspace &&
                                  activityLink != null)) ...[
                            if (!prominent && !showNetworkWorkspace)
                              ExperienceSectionHeading(t.connectionSetup),
                            if (showNetworkWorkspace &&
                                activityLink != null &&
                                routingEntry is OrdinaryTrafficEntry &&
                                !routingEntry.safetyFences)
                              routingEntry.withHomeShortcut(activityLink,
                                  sideBySide: workspaceColumns)
                            else
                              ExperienceSection(
                                child: Column(
                                  children: [
                                    if (showNetworkWorkspace &&
                                        activityLink != null) ...[
                                      activityLink,
                                      if (routingEntry != null)
                                        const Divider(
                                            indent: 14, endIndent: 14),
                                    ],
                                    if (setupProfile != null) setupProfile,
                                    if (setupProfile != null &&
                                        routingEntry != null)
                                      const Divider(indent: 14, endIndent: 14),
                                    if (routingEntry != null) routingEntry,
                                  ],
                                ),
                              ),
                          ],
                        ],
                        if (t.isDesktop && profile != null) ...[
                          const SizedBox(height: NetPilotSpacing.xs),
                          const ExperienceSection(child: DesktopProxyTile()),
                        ],
                        if (!t.isDesktop &&
                            profile != null &&
                            showQuickSettingsHint &&
                            !setupInProgress) ...[
                          const SizedBox(height: 12),
                          Semantics(
                            identifier:
                                simpleHomeQuickSettingsHintSemanticsIdentifier,
                            container: true,
                            child: _QuickSettingsHintCard(
                              busy: busy,
                              onOpenGuide: onOpenQuickSettingsGuide,
                              onAcknowledge: onAcknowledgeQuickSettingsHint,
                            ),
                          ),
                        ],
                        if (!t.isDesktop &&
                            profile != null &&
                            !setupInProgress &&
                            notificationPermission?.required == true &&
                            notificationPermission?.granted == false) ...[
                          const SizedBox(height: 12),
                          _HomeHintCard(
                            icon: Icons.notifications_off_outlined,
                            title: t.isZh
                                ? '连接通知（可选）'
                                : 'Connection notifications (optional)',
                            body: t.isZh
                                ? '开启后，可在通知栏查看连接状态或断开 VPN。'
                                : 'Check your VPN status or disconnect from the notification.',
                            action: OutlinedButton(
                              onPressed: onOpenSystemSettings,
                              child: Text(t.openSystemSettings),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ),
              ],
            );
          },
        ),
      ),
    );
    return welcome || offline ? ReliefBackground(child: workspace) : workspace;
  }

  Widget _workspaceList(
      {required bool edgeToEdge,
      required Widget? overview,
      required List<Widget> beforeGroups,
      required List<Widget> afterGroups}) {
    const key = AtlasViewport.scrollKey;
    if (edgeToEdge && overview != null && stoppedSelectorGroups.isEmpty) {
      // The guide wraps differently across locales, text sizes and folds.
      // Use its measured extent, independent of scroll offset, so scrolling
      // never changes the map's geometry or moves a selected target.
      return CustomScrollView(
        key: key,
        restorationId: simpleHomeScrollSemanticsIdentifier,
        slivers: [
          SliverPadding(
              padding: NetPilotLayout.pagePadding.copyWith(
                  bottom: 0,
                  top: beforeGroups.isEmpty
                      ? 0
                      : NetPilotLayout.pagePadding.top),
              sliver: SliverList.list(children: beforeGroups)),
          SliverLayoutBuilder(builder: (context, constraints) {
            final remaining = constraints.viewportMainAxisExtent -
                constraints.precedingScrollExtent;
            return SliverToBoxAdapter(
                child: AtlasViewport(
                    height: remaining.clamp(1.0, double.infinity),
                    pastHeader: constraints.scrollOffset > 0,
                    child: overview));
          }),
          SliverPadding(
              padding: NetPilotLayout.pagePadding,
              sliver: SliverList.list(children: afterGroups)),
        ],
      );
    }
    if (overview != null) {
      beforeGroups.add(overview);
      if (trafficOverview != null && stoppedSelectorGroups.isEmpty) {
        beforeGroups.add(const SizedBox(height: 8));
      }
    }
    if (stoppedSelectorGroups.isEmpty) {
      return ListView(
          key: key,
          restorationId: simpleHomeScrollSemanticsIdentifier,
          padding: NetPilotLayout.pagePadding,
          children: [...beforeGroups, ...afterGroups]);
    }
    // Both inventories use the same scrollable so the overview can crossfade
    // in place when a running session replaces the configured nodes.
    final afterStart = beforeGroups.length + stoppedSelectorGroups.length;
    return ListView.builder(
      key: key,
      restorationId: simpleHomeScrollSemanticsIdentifier,
      padding: NetPilotLayout.pagePadding,
      itemCount: afterStart + afterGroups.length,
      findChildIndexCallback: (key) {
        final before = beforeGroups.indexWhere((child) => child.key == key);
        if (before >= 0) return before;
        final after = afterGroups.indexWhere((child) => child.key == key);
        return after < 0 ? null : afterStart + after;
      },
      itemBuilder: (_, index) {
        if (index < beforeGroups.length) return beforeGroups[index];
        if (index >= afterStart) return afterGroups[index - afterStart];
        return HomeStoppedSelectorGroup(
          group: stoppedSelectorGroups[index - beforeGroups.length],
          overrides: selectorOverrides,
        );
      },
    );
  }
}

class _OfflineWelcome extends StatelessWidget {
  const _OfflineWelcome({
    required this.width,
    required this.height,
    required this.introduction,
    required this.onImport,
    required this.onDiagnostics,
    required this.networkIssue,
  });

  final double width;
  final double height;
  final Widget? introduction;
  final VoidCallback? onImport;
  final VoidCallback? onDiagnostics;
  final StartNetworkIssue? networkIssue;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final largeText = MediaQuery.textScalerOf(context).scale(1) > 1.3;
    final guide = introduction;
    final issue = networkIssue;
    // Use spare space for artwork. In landscape or at a large text scale
    // the permission instructions and the settings take precedence.
    final content = guide ??
        Column(
          children: [
            Semantics(
              header: true,
              child: Text(
                issue != null
                    ? issue.title(t)
                    : t.isDesktop
                        ? (t.isZh ? '代理未连接' : 'Proxy offline')
                        : t.isZh
                            ? 'VPN 未连接'
                            : 'VPN disconnected',
                textAlign: TextAlign.center,
                style: theme.textTheme.headlineSmall?.copyWith(
                  fontSize: height > 580 ? 26 : 23,
                  height: 1.3,
                  fontWeight: FontWeight.w700,
                  letterSpacing: -.7,
                ),
              ),
            ),
            const SizedBox(height: 12),
            Text(
              issue?.help(t, stacked: width < 620 || largeText) ??
                  (t.isZh
                      ? '连接后，打开常用应用即可在这里查看线路。'
                      : 'Connect and open your usual apps to see their routes here.'),
              textAlign: TextAlign.center,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
                height: 1.5,
              ),
            ),
            const SizedBox(height: 6),
            Center(
              widthFactor: 1,
              child: TextButton.icon(
                onPressed: issue == null ? onImport : onDiagnostics,
                icon: Icon(
                    issue == null
                        ? Icons.add_rounded
                        : Icons.monitor_heart_outlined,
                    size: 18),
                label: Text(issue != null
                    ? t.diagnostics
                    : (t.isZh ? '导入其他配置' : 'Import another profile')),
              ),
            ),
          ],
        );
    if (largeText) return content;
    if (guide != null) {
      // Keep the guide beneath the header action. Leave the lower part of
      // the first screen for actual node and group information.
      if (width >= 620 && height >= 280) {
        final size = (width * .20).clamp(108.0, 160.0);
        return Row(children: [
          SizedBox(
            width: size + 24,
            child: Center(child: ProfileImportOrbit(size: size)),
          ),
          const SizedBox(width: 16),
          Expanded(child: guide),
        ]);
      }
      if (height < 480) return guide;
      final size = (height * .17).clamp(80.0, 124.0);
      return Column(children: [
        Center(child: ProfileImportOrbit(size: size)),
        const SizedBox(height: 8),
        guide,
      ]);
    }
    if (width >= 620 && height < 520) {
      return Row(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          const ProfileImportOrbit(size: 106),
          const SizedBox(width: 32),
          Flexible(child: content),
        ],
      );
    }
    if (height < 370) return content;
    final size = (height - 320).clamp(94.0, 228.0);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SizedBox(height: size * .16),
        Center(child: ProfileImportOrbit(size: size)),
        SizedBox(height: size * .14),
        content,
      ],
    );
  }
}

class _BeforeConnectSettings extends StatefulWidget {
  const _BeforeConnectSettings(
      {super.key,
      required this.policyLabel,
      required this.onPolicy,
      required this.onAppScope,
      required this.appScopeSummary,
      required this.guideIncludesRouting});
  final String policyLabel;
  final Future<AppVpnScopeView> Function()? appScopeSummary;
  final VoidCallback onPolicy;
  final VoidCallback? onAppScope;
  final bool guideIncludesRouting;

  @override
  State<_BeforeConnectSettings> createState() => _BeforeConnectSettingsState();
}

class _BeforeConnectSettingsState extends State<_BeforeConnectSettings> {
  Future<AppVpnScopeView>? _scope;
  bool _visible = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    // App scope can change without a new profile revision. Reread once on
    // return from its editor, never on every network status update.
    final visible = ModalRoute.isCurrentOf(context) ?? true;
    if (visible && !_visible && widget.onAppScope != null) {
      _scope = widget.appScopeSummary?.call();
    }
    _visible = visible;
  }

  @override
  void didUpdateWidget(_BeforeConnectSettings oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (_visible &&
        widget.onAppScope != null &&
        (oldWidget.onAppScope == null ||
            (oldWidget.appScopeSummary == null) !=
                (widget.appScopeSummary == null))) {
      _scope = widget.appScopeSummary?.call();
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    Widget row(Key key, IconData icon, String label, VoidCallback open) =>
        Material(
          color: theme.colorScheme.surfaceContainerLow,
          borderRadius: BorderRadius.circular(12),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            key: key,
            onTap: open,
            child: Container(
                constraints: const BoxConstraints(minHeight: 50),
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
                child: Row(children: [
                  Icon(icon, size: 18, color: theme.colorScheme.primary),
                  const SizedBox(width: 8),
                  Expanded(
                      child: Text(label, style: theme.textTheme.bodyMedium)),
                  const SizedBox(width: 4),
                  Icon(Icons.chevron_right_rounded,
                      size: 17, color: theme.colorScheme.onSurfaceVariant),
                ])),
          ),
        );
    final policy = row(
        const Key('home-import-setup-policy'),
        Icons.tune_rounded,
        '${t.rankingPreference} · ${widget.policyLabel}',
        widget.onPolicy);
    final openApps = widget.onAppScope;
    final apps = openApps == null
        ? null
        : FutureBuilder<AppVpnScopeView>(
            future: _scope,
            builder: (context, snapshot) {
              final scope = snapshot.connectionState == ConnectionState.done
                  ? snapshot.data
                  : null;
              final count = scope?.packages.length;
              final appCount = count == 1 ? '1 app' : '$count apps';
              final summary = switch (scope?.mode) {
                'all' => t.isZh ? '全部应用走 VPN' : 'All apps use the VPN',
                'exclude' => t.isZh
                    ? '$count 个应用绕过 VPN'
                    : '$appCount excluded from the VPN',
                'include' =>
                  t.isZh ? '仅 $count 个应用走 VPN' : 'VPN limited to $appCount',
                _ => t.isZh ? '选择走 VPN 的应用' : 'Choose apps',
              };
              return row(
                  const Key('home-import-setup-app-scope'),
                  Icons.apps_rounded,
                  '${t.appScopeTitle} · $summary',
                  openApps);
            });
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Text(t.isZh ? '连接前设置（可选）' : 'Optional settings',
          style: theme.textTheme.labelLarge),
      const SizedBox(height: 6),
      if (apps == null)
        policy
      else
        LayoutBuilder(builder: (context, box) {
          final scale = MediaQuery.textScalerOf(context).scale(14) / 14;
          if (box.maxWidth >= (t.isZh ? 496 : 646) * scale.clamp(1, 2)) {
            return IntrinsicHeight(
                child: Row(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                  Expanded(child: policy),
                  const SizedBox(width: 8),
                  Expanded(child: apps)
                ]));
          }
          return Column(children: [policy, const SizedBox(height: 6), apps]);
        }),
      if (widget.guideIncludesRouting)
        Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Text(
                t.isZh
                    ? '默认按原配置连接。连接后可设置智能选线。'
                    : 'Your profile applies first. Set up smart routing after connecting.',
                style: theme.textTheme.bodySmall?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant, height: 1.4))),
    ]);
  }
}

/// The map and its inspection panel share the remaining viewport. Keep the
/// rule choice and the two settings on one row when there is room.
class _RoutingSetupCard extends StatelessWidget {
  const _RoutingSetupCard({
    super.key,
    required this.instruction,
    required this.policyLabel,
    required this.paused,
    required this.showSettings,
    required this.busy,
    required this.onPolicy,
    required this.onAppScope,
    required this.onConfigure,
    required this.onDismiss,
  });

  final String instruction, policyLabel;
  final bool paused, showSettings, busy;
  final VoidCallback onPolicy;
  final VoidCallback? onAppScope, onConfigure, onDismiss;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final scale = MediaQuery.textScalerOf(context).scale(1);
    final step = t.isZh ? '第 2 步' : 'Step 2';
    final title = t.isZh ? '智能选线（可选）' : 'Smart routing (optional)';
    // The setup is optional. Separate secondary shortcuts from the decision
    // and reserve the accent colour for the action that opens rule selection.
    final decisionStyle = theme.textTheme.labelLarge
        ?.copyWith(fontSize: 13, fontWeight: FontWeight.w600);
    final actions = Wrap(
      spacing: 4,
      runSpacing: 4,
      alignment: WrapAlignment.end,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        if (onDismiss != null)
          // Dismissing restores the regular routing entry. Keep the map's
          // legend and full-screen button free of any transient overlay.
          Tooltip(
            message: t.reopenAutomaticRerouting,
            child: TextButton(
              key: const Key('home-import-keep-routing'),
              onPressed: onDismiss,
              style: TextButton.styleFrom(
                foregroundColor: theme.colorScheme.onSurfaceVariant,
                textStyle: decisionStyle,
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
              ),
              child: Text(t.keepYamlForNow),
            ),
          ),
        FilledButton(
          key: paused
              ? const Key('home-import-open-routing-settings')
              : const Key('home-import-configure-routing'),
          onPressed: onConfigure,
          style: FilledButton.styleFrom(
            minimumSize: const Size(48, 36),
            tapTargetSize: MaterialTapTargetSize.padded,
            visualDensity: VisualDensity.standard,
            shape: const StadiumBorder(),
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 6),
            textStyle: decisionStyle,
          ),
          child: Text(paused
              ? (t.isZh ? '选路设置' : 'Routing settings')
              : (t.isZh ? '选择规则' : 'Choose rules')),
        ),
      ],
    );
    Widget shortcut(Key key, IconData icon, String label, String description,
        VoidCallback open) {
      if (scale > 1.3) {
        return ActionChip(
          key: key,
          label: Text(description),
          onPressed: busy ? null : open,
        );
      }
      return Tooltip(
        message: description,
        child: TextButton(
          key: key,
          style: TextButton.styleFrom(
            foregroundColor: theme.colorScheme.onSurfaceVariant,
            minimumSize: const Size(48, 48),
            padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 3),
          ),
          onPressed: busy ? null : open,
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            Icon(icon, size: 17),
            const SizedBox(height: 2),
            Text(label,
                style: const TextStyle(
                    fontSize: 11.5, height: 1.2, fontWeight: FontWeight.w500)),
          ]),
        ),
      );
    }

    final settings = showSettings && (!paused || onAppScope != null)
        ? Wrap(spacing: 2, children: [
            if (!paused)
              shortcut(
                const Key('home-import-step2-policy'),
                Icons.tune_rounded,
                t.isZh ? '排序偏好' : 'Ranking',
                t.isZh ? '排序偏好：$policyLabel' : 'Ranking: $policyLabel',
                onPolicy,
              ),
            if (onAppScope case final open?)
              shortcut(
                  const Key('home-import-step2-app-scope'),
                  Icons.apps_rounded,
                  t.isZh ? t.appScopeTitle : 'Apps',
                  t.appScopeTitle,
                  open),
          ])
        : null;
    if (scale > 1.3) {
      return _HomeSetupStep(
          title: '$step · $title',
          body: instruction,
          details: settings,
          action: actions);
    }

    final heading = Semantics(
      header: true,
      label: '$step · $title',
      excludeSemantics: true,
      child: Wrap(
        crossAxisAlignment: WrapCrossAlignment.center,
        spacing: 8,
        runSpacing: 3,
        children: [
          Container(
            decoration: BoxDecoration(
              color: NetPilotTheme.selectedRouteSurface,
              borderRadius: BorderRadius.circular(10),
            ),
            padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
            child: Row(mainAxisSize: MainAxisSize.min, children: [
              const Icon(Icons.auto_awesome_rounded,
                  size: 13, color: NetPilotTheme.selectedRoute),
              const SizedBox(width: 4),
              Text(step,
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: NetPilotTheme.selectedRoute,
                    height: 1.3,
                    fontWeight: FontWeight.w700,
                  )),
            ]),
          ),
          Text(title,
              style: theme.textTheme.titleSmall?.copyWith(
                fontSize: 14,
                height: 1.35,
                fontWeight: FontWeight.w700,
              )),
        ],
      ),
    );
    final explanation = Text(
      instruction,
      style: theme.textTheme.bodySmall!.copyWith(
        color: theme.colorScheme.onSurfaceVariant,
        height: 1.36,
      ),
    );
    return ExperienceSection(
      borderColor: NetPilotTheme.selectedRoute.withValues(alpha: .12),
      radius: 18,
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 6),
      child: LayoutBuilder(builder: (context, constraints) {
        if (constraints.maxWidth >=
            (t.isZh
                    ? 610
                    : t.isDesktop && onAppScope == null
                        ? 700
                        : 760) *
                scale.clamp(1, 1.3)) {
          return Row(children: [
            Expanded(
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    heading,
                    const SizedBox(height: 3),
                    explanation,
                  ]),
            ),
            const SizedBox(width: 10),
            if (settings != null) ...[
              settings,
              Container(
                  height: 24,
                  width: 1,
                  margin: const EdgeInsets.symmetric(horizontal: 8),
                  color: theme.colorScheme.outlineVariant),
            ],
            actions,
          ]);
        }
        if (settings == null ||
            constraints.maxWidth >=
                (t.isZh ? 290 : 396) * scale.clamp(1, 1.3)) {
          return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                heading,
                const SizedBox(height: 3),
                explanation,
                const SizedBox(height: 2),
                if (settings == null)
                  Align(
                      alignment: AlignmentDirectional.centerEnd, child: actions)
                else
                  Wrap(
                      alignment: WrapAlignment.spaceBetween,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      children: [settings, actions]),
              ]);
        }
        return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Expanded(child: heading),
            settings,
          ]),
          Padding(
            padding: const EdgeInsets.only(top: 2, right: 8, bottom: 6),
            child: explanation,
          ),
          Align(alignment: AlignmentDirectional.centerEnd, child: actions),
        ]);
      }),
    );
  }
}

class _HomeSetupStep extends StatelessWidget {
  const _HomeSetupStep({
    super.key,
    required this.title,
    required this.body,
    this.action,
    this.details,
    this.featured = false,
    this.step,
  });

  final bool featured;
  final String? step;
  final String title;
  final String body;
  final Widget? action, details;

  @override
  Widget build(BuildContext context) {
    final step = this.step;
    final heading = step == null ? title : '$step · $title';
    // The shared stacked layout keeps large-text setup readable and its
    // semantics stable when a sheet covers the Home route.
    if (MediaQuery.textScalerOf(context).scale(1) > 1.3) {
      return ExperienceMessage(
        icon: Icons.route_outlined,
        tone: ExperienceTone.action,
        title: heading,
        body: body,
        action: action,
        details: details,
      );
    }
    final theme = Theme.of(context);
    if (featured) {
      return ExperienceSection(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 6, 14, 14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Semantics(
                      header: true,
                      label: heading,
                      excludeSemantics: true,
                      child: Wrap(
                        alignment: WrapAlignment.start,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        spacing: 8,
                        runSpacing: 3,
                        children: [
                          if (step != null)
                            Container(
                              decoration: BoxDecoration(
                                color: theme.colorScheme.primaryContainer,
                                borderRadius: BorderRadius.circular(6),
                              ),
                              padding: const EdgeInsets.symmetric(
                                  horizontal: 6, vertical: 2),
                              child: Text(step,
                                  style: theme.textTheme.labelSmall?.copyWith(
                                    color: theme.colorScheme.primary,
                                    fontWeight: FontWeight.w600,
                                  )),
                            ),
                          Text(title,
                              style: theme.textTheme.titleMedium?.copyWith(
                                  fontSize: 16,
                                  fontWeight: FontWeight.w700,
                                  height: 1.3)),
                        ],
                      ),
                    ),
                  ),
                  if (action != null) action!,
                ],
              ),
              Text(
                body,
                style: theme.textTheme.bodyMedium?.copyWith(
                  height: 1.45,
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
              if (details != null) ...[const SizedBox(height: 12), details!],
            ],
          ),
        ),
      );
    }
    final copy = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Semantics(
          header: true,
          child: Text(heading, style: theme.textTheme.titleSmall),
        ),
        const SizedBox(height: 4),
        Text(
          body,
          style: theme.textTheme.bodySmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
        if (details != null) ...[const SizedBox(height: 4), details!],
      ],
    );
    final control = action;
    return Container(
      decoration: BoxDecoration(
        color: theme.colorScheme.surface,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
      child: control == null
          ? copy
          : LayoutBuilder(
              builder: (context, constraints) {
                if (constraints.maxWidth >= 620) {
                  return Row(
                    children: [
                      Expanded(child: copy),
                      const SizedBox(width: 16),
                      control,
                    ],
                  );
                }
                return Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [copy, const SizedBox(height: 4), control],
                );
              },
            ),
    );
  }
}

class _HomeConnectionCard extends StatelessWidget {
  const _HomeConnectionCard({
    required this.statusLabel,
    required this.statusValue,
    required this.readiness,
    required this.preparing,
    required this.statusReadUnconfirmed,
    required this.onOpenDetails,
    required this.actionLabel,
    required this.actionIdentifier,
    required this.isSecondary,
    required this.onAction,
    required this.prominent,
    required this.compact,
    this.guide,
    this.profileEntry,
  });

  final String statusLabel;
  final String statusValue;
  final VpnReadinessState readiness;
  final bool preparing;
  final bool statusReadUnconfirmed;
  final VoidCallback onOpenDetails;
  final String actionLabel;
  final String? actionIdentifier;
  final bool isSecondary;
  final VoidCallback? onAction;
  final bool prominent;
  final bool compact;
  final Widget? guide;
  final Widget? profileEntry;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final foreground = colors.onSurface;
    final secondaryInk = colors.onSurfaceVariant;
    final title = (compact
            ? theme.textTheme.titleSmall
            : prominent
                ? theme.textTheme.headlineSmall
                : theme.textTheme.titleLarge)
        ?.copyWith(color: foreground);
    final scaler = MediaQuery.textScalerOf(context);
    final compactText = scaler.scale(1) > 1.3;
    final badgeSize = compactText || compact
        ? 24.0
        : prominent
            ? 42.0
            : 36.0;
    final badge = ConnectionStateIcon(
      readiness: readiness,
      preparing: preparing,
      statusReadUnconfirmed: statusReadUnconfirmed,
      size: compact ? 20 : 22,
      badgeSize: badgeSize,
    );
    final status = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(statusLabel, style: title),
        const SizedBox(height: NetPilotSpacing.xxs),
        Row(
          children: [
            if (compactText) ...[
              badge,
              const SizedBox(width: NetPilotSpacing.xs),
            ],
            Flexible(
              child: Text(
                t.connectionDetails,
                style: theme.textTheme.labelMedium?.copyWith(
                  color: secondaryInk,
                ),
              ),
            ),
            Icon(
              Icons.chevron_right_rounded,
              size: 16,
              color: secondaryInk,
            ),
          ],
        ),
      ],
    );
    final details = Semantics(
      identifier: simpleHomeStatusExplanationSemanticsIdentifier,
      button: true,
      label: compact ? '$statusLabel · ${t.connectionDetails}' : null,
      child: InkWell(
        onTap: onOpenDetails,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
        child: ConstrainedBox(
          constraints: const BoxConstraints(
            minHeight: NetPilotLayout.minimumTouchTarget,
          ),
          child: compact
              ? ExcludeSemantics(
                  child: Row(
                    children: [
                      badge,
                      const SizedBox(width: NetPilotSpacing.xs),
                      Expanded(child: Text(statusLabel, style: title)),
                      Icon(
                        Icons.chevron_right_rounded,
                        size: 18,
                        color: secondaryInk,
                      ),
                    ],
                  ),
                )
              : compactText
                  ? status
                  : Row(
                      children: [
                        badge,
                        const SizedBox(width: NetPilotSpacing.sm),
                        Expanded(child: status),
                      ],
                    ),
        ),
      ),
    );
    final actionStyle =
        connectionDockActionStyle(context, secondary: isSecondary);
    final action = Semantics(
      identifier: actionIdentifier,
      button: true,
      child: ExperienceTactile(
        enabled: onAction != null,
        child: isSecondary
            ? OutlinedButton(
                style: actionStyle,
                onPressed: onAction,
                child: Text(actionLabel, textAlign: TextAlign.center),
              )
            : FilledButton(
                style: actionStyle,
                onPressed: onAction,
                child: Text(actionLabel, textAlign: TextAlign.center),
              ),
      ),
    );
    Widget controls(BuildContext context, BoxConstraints constraints) {
      if (actionIdentifier == null) return details;
      double width(String text, TextStyle? style) => TextPainter.computeWidth(
            text: TextSpan(text: text, style: style),
            textDirection: Directionality.of(context),
            textScaler: scaler,
          );
      final longestWord = statusLabel
          .split(RegExp(r'\s+'))
          .map((word) => width(word, title))
          .reduce((a, b) => a > b ? a : b);
      final actionWidth = width(actionLabel, theme.textTheme.labelLarge) + 40;
      if (badgeSize + NetPilotSpacing.sm * 2 + longestWord + actionWidth >
          constraints.maxWidth) {
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            details,
            const SizedBox(height: NetPilotSpacing.xs),
            Align(alignment: AlignmentDirectional.centerEnd, child: action),
          ],
        );
      }
      return Row(
        children: [
          Expanded(child: details),
          const SizedBox(width: NetPilotSpacing.sm),
          action,
        ],
      );
    }

    return Padding(
      padding: compact
          ? ConnectionDockSurface.pageInset
          : const EdgeInsets.fromLTRB(12, 8, 12, 4),
      child: Semantics(
        identifier: simpleHomeStatusSemanticsIdentifier,
        container: true,
        liveRegion: true,
        value: statusValue,
        child: ConnectionDockSurface(
          hero: !compact,
          tone: connectionStateTone(readiness,
              preparing: preparing,
              statusReadUnconfirmed: statusReadUnconfirmed),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Padding(
                padding: EdgeInsets.symmetric(
                  horizontal: compact ? 10 : 14,
                  vertical: compact ? 3 : (prominent ? 11 : 9),
                ),
                child: LayoutBuilder(builder: controls),
              ),
              if (guide != null) ...[
                const Divider(height: 1, indent: 12, endIndent: 12),
                guide!,
              ],
              if (profileEntry != null) ...[
                const Divider(height: 1, indent: 14, endIndent: 14),
                profileEntry!,
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _CurrentProfileCard extends StatelessWidget {
  const _CurrentProfileCard({
    required this.profile,
    required this.busy,
    required this.onOpenProfiles,
  });

  final ProfileView profile;
  final bool busy;
  final VoidCallback onOpenProfiles;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final muted = colors.onSurfaceVariant;
    final compactScale = MediaQuery.textScalerOf(context).scale(1) > 1.3;
    return Semantics(
      identifier: simpleHomeCurrentProfileSemanticsIdentifier,
      button: true,
      child: ListTile(
        enabled: !busy,
        onTap: busy ? null : onOpenProfiles,
        leading: const ExperienceIconTile(
          Icons.description_outlined,
          tone: ExperienceTone.action,
          size: 32,
        ),
        title: Text(
          context.t.currentProfile,
          style: theme.textTheme.labelSmall?.copyWith(
            color: muted,
            fontWeight: FontWeight.w600,
          ),
        ),
        subtitle: Tooltip(
          message: profile.sourceName,
          child: Text(
            profilePresentationName(profile.sourceName),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: theme.textTheme.titleSmall,
          ),
        ),
        trailing: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            if (!compactScale && profile.nodes.isNotEmpty) ...[
              ExcludeSemantics(
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    color: colors.surfaceContainerLow,
                    borderRadius: BorderRadius.circular(6),
                    border: Border.all(color: colors.outlineVariant),
                  ),
                  child: Padding(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                    child: Text(
                      '${profile.nodes.length}N · ${profile.rules.length}R',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: muted,
                      ),
                    ),
                  ),
                ),
              ),
              const SizedBox(width: 4),
            ],
            Icon(Icons.chevron_right_rounded, color: muted, size: 19),
          ],
        ),
      ),
    );
  }
}

class _QuickSettingsHintCard extends StatelessWidget {
  const _QuickSettingsHintCard({
    required this.busy,
    required this.onOpenGuide,
    required this.onAcknowledge,
  });

  final bool busy;
  final VoidCallback? onOpenGuide;
  final VoidCallback? onAcknowledge;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return _HomeHintCard(
      icon: Icons.dashboard_customize_outlined,
      title: t.quickSettingsHintTitle,
      body: t.quickSettingsHintBody,
      action: Wrap(
        alignment: WrapAlignment.end,
        spacing: 4,
        children: [
          Semantics(
            identifier: simpleHomeQuickSettingsAcknowledgeSemanticsIdentifier,
            button: true,
            child: TextButton(
              onPressed: busy ? null : onAcknowledge,
              child: Text(t.quickSettingsAcknowledge),
            ),
          ),
          Semantics(
            identifier: simpleHomeQuickSettingsGuideSemanticsIdentifier,
            button: true,
            child: OutlinedButton(
              onPressed: busy ? null : onOpenGuide,
              child: Text(t.quickSettingsViewGuide),
            ),
          ),
        ],
      ),
    );
  }
}

class _HomeHintCard extends StatelessWidget {
  const _HomeHintCard({
    required this.icon,
    required this.title,
    required this.body,
    required this.action,
  });

  final IconData icon;
  final String title;
  final String body;
  final Widget action;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final copy = Row(
      children: [
        ExperienceIconTile(icon, tone: ExperienceTone.action),
        const SizedBox(width: 12),
        Expanded(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(title, style: theme.textTheme.titleSmall),
              const SizedBox(height: 2),
              Text(body,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant,
                  )),
            ],
          ),
        ),
      ],
    );
    return ExperienceSection(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      child: LayoutBuilder(builder: (context, constraints) {
        final labelSize = MediaQuery.textScalerOf(context)
            .scale(theme.textTheme.labelLarge?.fontSize ?? 14);
        // Use the same breakpoint for both reminders, including resized windows.
        if (constraints.maxWidth >= 56 + labelSize * 36) {
          return Row(
            children: [
              Expanded(child: copy),
              const SizedBox(width: 12),
              ConstrainedBox(
                constraints:
                    BoxConstraints(maxWidth: constraints.maxWidth * .45),
                child: action,
              ),
            ],
          );
        }
        return Column(
          crossAxisAlignment: CrossAxisAlignment.end,
          mainAxisSize: MainAxisSize.min,
          children: [copy, const SizedBox(height: 4), action],
        );
      }),
    );
  }
}

/// Shared policy entry for connection and configuration workspaces.
/// Selection still resolves through the controller's existing review and owner checks.
class RoutingPolicyControl extends StatelessWidget {
  const RoutingPolicyControl({
    super.key,
    required this.profile,
    required this.config,
    required this.catalog,
    required this.loading,
    required this.error,
    required this.smartRouting,
    required this.busy,
    required this.refreshing,
    required this.tunnelStatus,
    required ValueChanged<BuiltInPolicyResolutionView> onSelect,
    this.onRefreshCatalog,
    this.onRefresh,
    this.onOpenPolicy,
    this.onReviewMigration,
    // The picker requires a callback; only the overview variant may omit it.
    // ignore: prefer_initializing_formals
  })  : onSelect = onSelect,
        onOpenOverview = null;

  /// The connection workspace navigates to the shared settings task. It does
  /// not retain a second, unreachable preset picker or catalog owner.
  const RoutingPolicyControl.overview({
    super.key,
    required this.profile,
    required this.config,
    required this.smartRouting,
    required this.busy,
    required this.refreshing,
    required this.tunnelStatus,
    required VoidCallback onOpenOverview,
    this.onRefresh,
    this.onReviewMigration,
  })  : catalog = null,
        loading = false,
        error = '',
        onSelect = null,
        onRefreshCatalog = null,
        onOpenPolicy = onOpenOverview,
        onOpenOverview = onOpenOverview;

  final ProfileView profile;
  final RuntimeConfigView? config;
  final BuiltInPolicyCatalogView? catalog;
  final bool loading;
  final String error;
  final bool smartRouting;
  final bool busy;
  final bool refreshing;
  final TunnelStatusView tunnelStatus;
  final ValueChanged<BuiltInPolicyResolutionView>? onSelect;
  final VoidCallback? onRefreshCatalog;
  final VoidCallback? onRefresh;
  final VoidCallback? onOpenPolicy;
  final VoidCallback? onOpenOverview;
  final VoidCallback? onReviewMigration;

  @override
  Widget build(BuildContext context) {
    Widget card(VoidCallback onChoosePolicy) => _CurrentPolicyCard(
          config: config,
          smartRouting: smartRouting,
          busy: busy,
          refreshing: refreshing,
          onRefresh: onRefresh,
          onOpenPolicy: onOpenPolicy,
          tunnelStatus: tunnelStatus,
          onReviewMigration: onReviewMigration,
          onChoosePolicy: onChoosePolicy,
          onOpenOverview: onOpenOverview,
        );

    return Semantics(
      identifier: simpleHomeCurrentPolicySemanticsIdentifier,
      container: true,
      child: onOpenOverview != null
          ? card(onOpenOverview!)
          : _PolicyCatalogLauncher(
              profileId: profile.id,
              profileContentSha256: profile.contentSha256,
              catalog: catalog,
              loading: loading,
              error: error,
              selectedPolicyID: _selectedBuiltInPolicyID(config),
              busy: busy,
              onSelect: onSelect!,
              onRefresh: onRefreshCatalog,
              builder: card,
            ),
    );
  }
}

class _CurrentPolicyCard extends StatelessWidget {
  const _CurrentPolicyCard({
    required this.config,
    required this.smartRouting,
    required this.busy,
    required this.refreshing,
    required this.onRefresh,
    required this.onOpenPolicy,
    required this.tunnelStatus,
    required this.onReviewMigration,
    required this.onChoosePolicy,
    this.onOpenOverview,
  });

  final RuntimeConfigView? config;
  final bool smartRouting;
  final bool busy;
  final bool refreshing;
  final VoidCallback? onRefresh;
  final VoidCallback? onOpenPolicy;
  final TunnelStatusView tunnelStatus;
  final VoidCallback? onReviewMigration;
  final VoidCallback onChoosePolicy;
  final VoidCallback? onOpenOverview;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final presentation = routingPolicyPresentation(config);
    final adaptive = adaptiveRoutingPresentation(
      config: config,
      tunnelStatus: tunnelStatus,
      dynamicRulesEnabled: smartRouting,
    );
    final fixedRuleCount = config?.ruleOverlays
            .where((rule) => rule.enabled && rule.fixedPath != null)
            .length ??
        0;
    final candidateRuleCount = config?.ruleOverlays
            .where(
              (rule) =>
                  rule.enabled &&
                  rule.fixedPath == null &&
                  rule.candidatePaths.isNotEmpty,
            )
            .length ??
        0;
    final routeSummary = adaptiveRoutingRouteSummary(t, adaptive);
    final needsSync =
        presentation.kind == RoutingPolicyPresentationKind.loading ||
            presentation.kind == RoutingPolicyPresentationKind.unavailable;
    final isCustom = presentation.kind == RoutingPolicyPresentationKind.custom;
    final needsDetails = isCustom || presentation.needsAttention;
    final icon = switch (presentation.kind) {
      RoutingPolicyPresentationKind.loading => Icons.sync,
      RoutingPolicyPresentationKind.builtIn => presentation.needsAttention
          ? Icons.warning_amber_outlined
          : Icons.auto_awesome_outlined,
      RoutingPolicyPresentationKind.custom => Icons.tune,
      RoutingPolicyPresentationKind.unavailable => Icons.sync_problem,
    };
    final description = routingPolicyDescription(t, presentation);
    final taskDescription = needsDetails || needsSync
        ? description
        : !smartRouting
            ? (t.isZh
                ? '已关闭自动选路，使用原配置规则'
                : 'Automatic routing is off; using original rules')
            : presentation.builtInId == 'smart-balanced-v1'
                ? (t.isZh
                    ? '原配置默认决定出口；仅已明确授权的范围可自动调整新连接'
                    : 'Original profile rules control routing by default; only explicitly authorized scopes may adapt new connections')
                : description;
    final scope = t.routingInterventionHomeSummary(
      smartRouting,
      fixedRuleCount,
      candidateRuleCount,
    );
    final Widget? action = adaptive.migrationPreviewRequired
        ? TextButton(
            onPressed: busy || adaptive.migration?.behaviorEquivalent != true
                ? null
                : onReviewMigration,
            child: Text(t.reviewUpgrade),
          )
        : needsSync
            ? TextButton.icon(
                onPressed: busy || refreshing ? null : onRefresh,
                icon: refreshing &&
                        ExperienceMotion.transition(context) != Duration.zero
                    ? const SizedBox.square(
                        dimension: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.refresh, size: 18),
                label: Text(refreshing ? t.strategyLoading : t.refreshStrategy),
              )
            : needsDetails
                ? TextButton(
                    onPressed: busy ? null : onOpenPolicy,
                    child: Text(t.viewStrategy),
                  )
                : null;
    final canChoose = !busy &&
        (onOpenOverview != null ||
            !needsSync && !adaptive.migrationPreviewRequired);
    final policyCard = Semantics(
      identifier: simpleHomePolicyPickerSemanticsIdentifier,
      button: canChoose,
      child: InkWell(
        onTap: canChoose ? (onOpenOverview ?? onChoosePolicy) : null,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 14, 12, 12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  ExperienceIconTile(
                    icon,
                    tone: needsDetails
                        ? ExperienceTone.caution
                        : smartRouting
                            ? ExperienceTone.action
                            : ExperienceTone.neutral,
                    size: 38,
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          routingPolicyName(t, presentation),
                          style: Theme.of(context).textTheme.titleMedium,
                        ),
                        const SizedBox(height: 3),
                        Text(
                          taskDescription,
                          key: const Key('home-policy-purpose'),
                          style:
                              Theme.of(context).textTheme.bodySmall?.copyWith(
                                    color: Theme.of(context)
                                        .colorScheme
                                        .onSurfaceVariant,
                                  ),
                        ),
                      ],
                    ),
                  ),
                  if (action != null) ...[
                    const SizedBox(width: 4),
                    Flexible(child: action),
                  ] else if (canChoose)
                    Padding(
                      padding: const EdgeInsets.only(top: 8),
                      child: Icon(
                        Icons.chevron_right_rounded,
                        size: 20,
                        color: Theme.of(context).colorScheme.onSurfaceVariant,
                      ),
                    ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        policyCard,
        ExpansionTile(
          key: const Key('home-routing-details'),
          tilePadding: const EdgeInsets.symmetric(horizontal: 20),
          childrenPadding: const EdgeInsets.fromLTRB(20, 0, 20, 16),
          expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
          shape: const Border(),
          collapsedShape: const Border(),
          title: Text(
            t.fallbackScope,
            key: const Key('home-routing-details-toggle'),
            style: Theme.of(context).textTheme.labelMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
          ),
          children: [
            Text(adaptiveRoutingConclusionTitle(t, adaptive.conclusion)),
            const SizedBox(height: 12),
            Text('${t.routingInterventionScope}：$scope'),
            if (routeSummary != null) ...[
              const SizedBox(height: 12),
              _CurrentRoutePlanCard(
                summary: routeSummary,
                busy: busy,
                onOpenPolicy: onOpenPolicy,
              ),
            ],
          ],
        ),
      ],
    );
  }
}

class _CurrentRoutePlanCard extends StatelessWidget {
  const _CurrentRoutePlanCard({
    required this.summary,
    required this.busy,
    required this.onOpenPolicy,
  });

  final AdaptiveRoutingRouteSummary summary;
  final bool busy;
  final VoidCallback? onOpenPolicy;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final enabled = !busy && onOpenPolicy != null;
    return Semantics(
      identifier: simpleHomeRouteSummarySemanticsIdentifier,
      container: true,
      button: enabled,
      label: '${t.currentRoutePlan}，${summary.routeLine}，${summary.reasonLine}',
      child: ExcludeSemantics(
        child: ExperienceSection(
          child: InkWell(
            onTap: enabled ? onOpenPolicy : null,
            child: Padding(
              padding: const EdgeInsets.fromLTRB(14, 12, 8, 12),
              child: Row(
                children: [
                  Icon(
                    Icons.route_outlined,
                    color: Theme.of(context).colorScheme.primary,
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          t.currentRoutePlan,
                          style: Theme.of(context).textTheme.titleSmall,
                        ),
                        const SizedBox(height: 2),
                        Text(
                          summary.routeLine,
                          style: Theme.of(context).textTheme.bodySmall,
                        ),
                        Text(
                          summary.reasonLine,
                          style: Theme.of(context).textTheme.bodySmall,
                        ),
                      ],
                    ),
                  ),
                  if (enabled) const Icon(Icons.chevron_right),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

String? _selectedBuiltInPolicyID(RuntimeConfigView? config) {
  final policy = config?.routingPolicy;
  return policy?.authoritative == true &&
          policy?.mode == RoutingPolicyModeView.builtIn
      ? policy?.builtIn?.id
      : null;
}

class _PolicyCatalogLauncher extends StatefulWidget {
  const _PolicyCatalogLauncher({
    required this.profileId,
    required this.profileContentSha256,
    required this.catalog,
    required this.loading,
    required this.error,
    required this.selectedPolicyID,
    required this.busy,
    required this.onSelect,
    required this.onRefresh,
    required this.builder,
  });

  final String profileId;
  final String profileContentSha256;
  final BuiltInPolicyCatalogView? catalog;
  final bool loading;
  final String error;
  final String? selectedPolicyID;
  final bool busy;
  final ValueChanged<BuiltInPolicyResolutionView> onSelect;
  final VoidCallback? onRefresh;
  final Widget Function(VoidCallback onOpen) builder;

  @override
  State<_PolicyCatalogLauncher> createState() => _PolicyCatalogLauncherState();
}

class _PolicyCatalogPresentationChanges extends ChangeNotifier {
  void refresh() => notifyListeners();
}

class _PolicyCatalogLauncherState extends State<_PolicyCatalogLauncher> {
  // A modal route is outside the home subtree. This only invalidates its
  // presentation; every value is still read from the controller-supplied widget.
  final _presentationChanges = _PolicyCatalogPresentationChanges();
  bool _refreshScheduled = false;

  @override
  void didUpdateWidget(covariant _PolicyCatalogLauncher oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (identical(oldWidget.catalog, widget.catalog) &&
        oldWidget.profileId == widget.profileId &&
        oldWidget.profileContentSha256 == widget.profileContentSha256 &&
        oldWidget.loading == widget.loading &&
        oldWidget.error == widget.error &&
        oldWidget.selectedPolicyID == widget.selectedPolicyID &&
        oldWidget.busy == widget.busy &&
        oldWidget.onRefresh == widget.onRefresh) {
      return;
    }
    if (_refreshScheduled) return;
    _refreshScheduled = true;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _refreshScheduled = false;
      if (mounted) _presentationChanges.refresh();
    });
  }

  @override
  void dispose() {
    _presentationChanges.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.builder(_open);

  Future<void> _open() async {
    if (widget.busy) return;
    final t = context.t;
    final controls = ConnectionControlsScope.maybeOf(context);
    final origin = (widget.profileId, widget.profileContentSha256);
    bool hasOrigin() =>
        mounted && origin == (widget.profileId, widget.profileContentSha256);
    final selected = await showModalBottomSheet<BuiltInPolicyResolutionView>(
      context: context,
      barrierLabel: t.closeStrategy,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (sheetContext) => connectionAwareBottomSheet(
        sheetContext,
        controlsBuilder: controls,
        child: ListenableBuilder(
          listenable: _presentationChanges,
          builder: (sheetContext, _) => Semantics(
            identifier: simpleHomePolicySheetSemanticsIdentifier,
            container: true,
            child: SafeArea(
              top: false,
              child: ConstrainedBox(
                constraints: BoxConstraints(
                  maxHeight: MediaQuery.sizeOf(sheetContext).height * 0.82,
                ),
                child: SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Row(
                        children: [
                          Expanded(
                            child: Text(
                              t.chooseStrategy,
                              style: Theme.of(
                                sheetContext,
                              ).textTheme.headlineSmall,
                            ),
                          ),
                          IconButton(
                            tooltip: t.closeStrategy,
                            onPressed: () => Navigator.of(sheetContext).pop(),
                            icon: const Icon(Icons.close),
                          ),
                        ],
                      ),
                      Text(t.chooseStrategyHint),
                      const SizedBox(height: 12),
                      Semantics(
                        identifier: simpleHomePolicySemanticsIdentifier,
                        container: true,
                        child: !hasOrigin()
                            ? Text(t.strategySelectionProfileChanged)
                            : _PolicyCatalog(
                                catalog: widget.catalog,
                                loading: widget.loading,
                                error: widget.error,
                                selectedPolicyID: widget.selectedPolicyID,
                                busy: widget.busy,
                                onRefresh: widget.onRefresh,
                                onSelect: (policy) =>
                                    Navigator.of(sheetContext).pop(policy),
                              ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
    if (selected != null && hasOrigin() && !widget.busy) {
      widget.onSelect(selected);
    }
  }
}

class _PolicyCatalog extends StatefulWidget {
  const _PolicyCatalog({
    required this.catalog,
    required this.loading,
    required this.error,
    required this.selectedPolicyID,
    required this.busy,
    required this.onSelect,
    required this.onRefresh,
  });

  final BuiltInPolicyCatalogView? catalog;
  final bool loading;
  final String error;
  final String? selectedPolicyID;
  final bool busy;
  final ValueChanged<BuiltInPolicyResolutionView> onSelect;
  final VoidCallback? onRefresh;

  @override
  State<_PolicyCatalog> createState() => _PolicyCatalogState();
}

class _PolicyCatalogState extends State<_PolicyCatalog> {
  static const _primaryPolicyCount = 3;

  bool _expanded = false;

  @override
  void didUpdateWidget(covariant _PolicyCatalog oldWidget) {
    super.didUpdateWidget(oldWidget);
    final oldCatalog = oldWidget.catalog;
    final catalog = widget.catalog;
    if (oldCatalog?.profileId != catalog?.profileId ||
        oldCatalog?.catalogSha256 != catalog?.catalogSha256) {
      _expanded = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    if (widget.loading) {
      return Padding(
        padding: const EdgeInsets.all(NetPilotSpacing.lg),
        child: Column(
          children: [
            const CircularProgressIndicator(),
            const SizedBox(height: NetPilotSpacing.md),
            Text(t.strategyLoading),
          ],
        ),
      );
    }
    final catalog = widget.catalog;
    if (catalog == null || widget.error.isNotEmpty) {
      return Card(
        child: Padding(
          padding: const EdgeInsets.all(NetPilotSpacing.md),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const Icon(Icons.sync_problem),
              const SizedBox(height: NetPilotSpacing.sm),
              Text(t.strategyUnavailable),
              Text(t.strategyCatalogRetryHint),
              if (widget.error.isNotEmpty) Text(t.bridgeError(widget.error)),
              const SizedBox(height: NetPilotSpacing.sm),
              OutlinedButton.icon(
                onPressed: widget.busy ? null : widget.onRefresh,
                icon: const Icon(Icons.refresh),
                label: Text(t.retry),
              ),
            ],
          ),
        ),
      );
    }
    final policies = catalog.policies;
    final visible = _expanded
        ? policies
        : _collapsedPolicies(
            policies,
            selectedPolicyID: widget.selectedPolicyID,
          );
    final hiddenCount = policies.length - visible.length;
    final hasExtras = policies.length > _primaryPolicyCount;
    return Column(
      children: [
        for (final policy in visible)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: Card(
              key: ValueKey('simple-policy-${policy.ref.id}'),
              color: widget.selectedPolicyID == policy.ref.id
                  ? Theme.of(context).colorScheme.primaryContainer
                  : null,
              clipBehavior: Clip.antiAlias,
              child: ListTile(
                enabled: !widget.busy && policy.resolved != null,
                onTap: widget.busy || policy.resolved == null
                    ? null
                    : () => widget.onSelect(policy),
                leading: Icon(
                  widget.selectedPolicyID == policy.ref.id
                      ? Icons.check_circle
                      : Icons.circle_outlined,
                  color: widget.selectedPolicyID == policy.ref.id
                      ? Theme.of(context).colorScheme.primary
                      : null,
                ),
                title: Text(t.policyName(policy.ref.id)),
                subtitle: Text(
                  policy.resolved == null
                      ? t.strategyNeedsPath
                      : t.policyDescription(policy.ref.id),
                ),
              ),
            ),
          ),
        if (hasExtras)
          Semantics(
            identifier: simpleHomeMorePoliciesSemanticsIdentifier,
            button: true,
            child: TextButton.icon(
              onPressed: widget.busy
                  ? null
                  : () => setState(() => _expanded = !_expanded),
              icon: Icon(_expanded ? Icons.expand_less : Icons.expand_more),
              label: Text(
                _expanded
                    ? t.collapseMoreStrategies
                    : t.moreStrategies(hiddenCount),
              ),
            ),
          ),
      ],
    );
  }

  List<BuiltInPolicyResolutionView> _collapsedPolicies(
    List<BuiltInPolicyResolutionView> policies, {
    required String? selectedPolicyID,
  }) {
    final visible = policies.take(_primaryPolicyCount).toList(growable: true);
    if (selectedPolicyID == null ||
        visible.any((policy) => policy.ref.id == selectedPolicyID)) {
      return visible;
    }
    for (final policy in policies.skip(_primaryPolicyCount)) {
      if (policy.ref.id == selectedPolicyID) {
        visible.add(policy);
        break;
      }
    }
    return visible;
  }
}
