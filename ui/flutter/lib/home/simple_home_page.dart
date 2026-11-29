import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../platform/desktop/desktop_proxy_tile.dart';
import '../bridge/models.dart';
import '../bridge/daily_use_models.dart';
import '../diagnostics/connection_readiness.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../design/experience_strings.dart';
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

  @override
  Widget build(BuildContext context) {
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
    final setupInProgress = introduceProfile && profile != null;
    final connectedForSetup = setupInProgress &&
        healthState == VpnReadinessState.runningHealthy &&
        !statusReadUnconfirmed &&
        !stopInProgress &&
        tunnelStatus.lifecycle.profileId == profile!.id;
    final grants = RoutingGrantStatus.maybeOf(context)?.active;
    final scoped = tunnelStatus.runtime.monitor?.scopedEnhancement;
    final routingAuthorized = grants?.isNotEmpty ??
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
            : 'Approve the system VPN connection request if Android shows one.';
        final permissionInstructions = t.isDesktop
            ? (t.isZh
                ? '使用下方显示的本地代理地址。'
                : 'Use the local proxy address shown below.')
            : notificationPermission?.required != false &&
                    notificationPermission?.granted != true
                ? t.isZh
                    ? '通知权限可跳过。$vpnPrompt'
                    : 'Notifications are optional. $vpnPrompt'
                : vpnPrompt;
        final String instruction;
        if (statusReadUnconfirmed) {
          instruction = t.isZh
              ? '暂时读不到 VPN 的状态。请先打开“连接详情”查看。'
              : 'We couldn’t read the VPN status. Open Connection details to check it.';
        } else if (stopAwaitingConfirmation) {
          instruction = t.isZh
              ? '请先核对断开结果，再连接这份配置。'
              : 'Confirm the disconnection before connecting with this profile.';
        } else if (stopInProgress || action.isStopping) {
          instruction = t.isZh
              ? 'VPN 正在停止。等它停止后，点上方“连接”。'
              : 'The VPN is stopping. When it has stopped, tap Connect above.';
        } else if (action.isPreparingStart ||
            action.isPending ||
            startInProgress) {
          instruction = t.isZh
              ? 'VPN 正在连接。$permissionInstructions'
              : 'The VPN is connecting. $permissionInstructions';
        } else if (healthNeedsAction) {
          instruction = t.isZh
              ? '连接遇到问题。可打开“连接详情”查看如何处理。'
              : 'The connection hit a problem. Open Connection details for help.';
        } else if (action.isRunning) {
          instruction = t.isZh
              ? 'VPN 正在使用另一份配置。先断开，再用这份配置连接。'
              : 'The VPN is using another profile. Disconnect, then connect with this profile.';
        } else if (runtimeConfig == null) {
          instruction = t.isZh
              ? '当前还无法用这份配置连接。请打开“连接详情”查看。'
              : 'This profile can’t connect yet. Open Connection details to check why.';
        } else {
          instruction = t.isZh
              ? '点上方「连接」。$permissionInstructions'
              : 'Tap Connect above. $permissionInstructions';
        }
        introduction = _HomeSetupStep(
          key: const Key('home-import-connect-step'),
          title:
              t.isZh ? '第 1 步 · 连接这份配置' : 'Step 1 · Connect with this profile',
          body: t.isZh ? '配置已保存。$instruction' : 'Profile saved. $instruction',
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
                  onPolicy: onOpenPolicy,
                  onAppScope: appScope,
                  appScopeSummary: introducedProfileAppScopeSummary,
                  guideIncludesRouting: guideIncludesRouting)
              : null,
          action: onDismissProfileIntroduction == null
              ? null
              : TextButton(
                  onPressed: onDismissProfileIntroduction,
                  child: Text(t.isZh ? '跳过引导' : 'Skip setup guide'),
                ),
        );
      } else if (guideIncludesRouting) {
        final configure = busy ? null : onConfigureIntroducedProfileRouting;
        final udpActive = scoped != null && scoped.current && scoped.udpEnabled;
        final instruction = busy
            ? t.isZh
                ? 'VPN 已连接。当前操作完成后，就可以选择规则。'
                : 'The VPN is connected. Wait for the current operation to finish before choosing rules.'
            : configure == null
                ? t.isZh
                    ? 'VPN 已连接，暂时无法读取这份配置的换线规则。'
                    : 'The VPN is connected. Routing rules are temporarily unavailable.'
                : udpActive
                    ? t.isZh
                        ? '允许符合所选规则的新 TCP 连接和符合条件的新 UDP/QUIC 会话换线。'
                        : 'Allow matching new TCP connections and eligible new UDP/QUIC sessions to switch paths.'
                    : t.isZh
                        ? '允许符合所选规则的新 TCP 连接换线。未授权的连接按原配置。'
                        : 'Allow new TCP connections matching the selected rules to switch paths. Other connections follow the original rules.';
        introduction = _HomeSetupStep(
          key: const Key('home-first-connection-next-step'),
          title:
              t.isZh ? '第 2 步 · 允许自动换线' : 'Step 2 · Allow automatic rerouting',
          body: onDismissProfileIntroduction == null
              ? instruction
              : '$instruction ${t.reopenAutomaticRerouting}',
          details: runtimeConfig == null
              ? null
              : Wrap(spacing: 6, runSpacing: 2, children: [
                  ActionChip(
                      key: const Key('home-import-step2-policy'),
                      label: Text(t.isZh
                          ? '排序偏好：$policyLabel'
                          : 'Ranking: $policyLabel'),
                      onPressed: busy ? null : onOpenPolicy),
                  if (appScope != null)
                    ActionChip(
                        key: const Key('home-import-step2-app-scope'),
                        label: Text(t.appScopeTitle),
                        onPressed: busy ? null : appScope),
                ]),
          action: Wrap(
            spacing: 8,
            runSpacing: 4,
            children: [
              FilledButton(
                key: const Key('home-import-configure-routing'),
                onPressed: configure,
                child: Text(t.isZh ? '选择规则' : 'Choose rules'),
              ),
              if (onDismissProfileIntroduction != null)
                TextButton(
                  onPressed: onDismissProfileIntroduction,
                  child: Text(t.keepYamlForNow),
                ),
            ],
          ),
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
            ? '导入并保存配置后，即可一键连接并按需启用智能选路。'
            : 'Import and save a profile to connect and tailor smart routing.';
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
            title: Text(t.isZh ? '刚才访问有问题' : 'Troubleshoot a recent visit'),
            subtitle: showNetworkWorkspace
                ? null
                : Text(
                    t.isZh
                        ? '快速排查近期异常连接，或主动检查指定地址'
                        : 'Inspect recent issues or check a specific address',
                  ),
            trailing: const Icon(Icons.arrow_forward_rounded, size: 20),
          );
    return Align(
      alignment: Alignment.topCenter,
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxWidth: centerSetup ? 680 : NetPilotLayout.maximumContentWidth,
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
                            showProgress: !hasProfileDraft && !combinedSetup,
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
                      : homeHealthConclusion(t, healthState, lifecycle: state),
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
                            firstRun,
                        ] else ...[
                          if (introduction != null &&
                              showIntroductionAboveWorkspace) ...[
                            introduction,
                            const SizedBox(height: 8),
                          ],
                          // Preserve the picker and scroll position during IME reflow.
                          AnimatedSwitcher(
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
                              child: trafficOverview ?? const SizedBox.shrink(),
                            ),
                          ),
                          if (trafficOverview != null &&
                              stoppedSelectorGroups.isEmpty)
                            const SizedBox(height: 8),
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
                            ExperienceSection(
                              child: workspaceColumns &&
                                      activityLink != null &&
                                      routingEntry != null
                                  ? Row(children: [
                                      Expanded(child: activityLink),
                                      const SizedBox(
                                        height:
                                            NetPilotLayout.minimumTouchTarget,
                                        child: VerticalDivider(width: 1),
                                      ),
                                      Expanded(child: routingEntry),
                                    ])
                                  : Column(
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
                                          const Divider(
                                              indent: 14, endIndent: 14),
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
                          ExperienceMessage(
                            icon: Icons.notifications_off_outlined,
                            title: t.isZh
                                ? '连接通知（可选）'
                                : 'Connection notifications (optional)',
                            body: t.isZh
                                ? '开启后可在系统通知栏实时查看连接状态，或随时一键断开。'
                                : 'Turn on notifications to see live VPN status or disconnect from the shade.',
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
  }

  Widget _workspaceList(
      {required List<Widget> beforeGroups, required List<Widget> afterGroups}) {
    const key = ValueKey('simple-home-page');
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
  late final _scope = widget.appScopeSummary?.call();

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    Widget row(Key key, String label, String action, VoidCallback open,
            {double minHeight = kMinInteractiveDimension}) =>
        InkWell(
            key: key,
            onTap: open,
            child: Container(
                constraints: BoxConstraints(minHeight: minHeight),
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
                child: Row(children: [
                  Expanded(
                      child: Text(label,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.bodySmall)),
                  const SizedBox(width: 6),
                  Text(action,
                      style: theme.textTheme.labelMedium
                          ?.copyWith(color: theme.colorScheme.primary)),
                  const Icon(Icons.chevron_right, size: 16),
                ])));
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Text(t.isZh ? '连接前可先配好' : 'Before you connect',
          style: theme.textTheme.labelMedium),
      const SizedBox(height: 2),
      Material(
          color: theme.colorScheme.surfaceContainerLow,
          borderRadius: BorderRadius.circular(8),
          clipBehavior: Clip.antiAlias,
          child: Column(children: [
            row(
                const Key('home-import-setup-policy'),
                '${t.rankingPreference} · ${widget.policyLabel}',
                t.isZh ? '更改' : 'Change',
                widget.onPolicy,
                minHeight: 49),
            if (widget.onAppScope != null)
              FutureBuilder<AppVpnScopeView>(
                future: _scope,
                builder: (context, snapshot) {
                  final scope = snapshot.data;
                  final count = scope?.packages.length;
                  final appCount = count == 1 ? '1 app' : '$count apps';
                  final summary = switch (scope?.mode) {
                    'all' => t.isZh ? '全部应用走 VPN' : 'All apps use the VPN',
                    'exclude' => t.isZh
                        ? '已绕过 $count 个应用'
                        : '$appCount excluded from the VPN',
                    'include' =>
                      t.isZh ? '仅代理 $count 个应用' : 'VPN limited to $appCount',
                    _ => t.isZh
                        ? '选择走 VPN 或绕过的应用'
                        : 'Choose apps to use or bypass the VPN',
                  };
                  return row(
                      const Key('home-import-setup-app-scope'),
                      '${t.appScopeTitle} · $summary',
                      t.isZh ? '设置' : 'Set up',
                      widget.onAppScope!);
                },
              ),
          ])),
      if (widget.guideIncludesRouting)
        Padding(
            padding: const EdgeInsets.only(top: 4),
            child: Text(
                t.isZh
                    ? '连上 VPN 后，第 2 步将继续引导选择允许自动换线的规则。'
                    : 'After connecting, Step 2 guides you through choosing rules allowed to reroute.',
                style: theme.textTheme.bodySmall)),
    ]);
  }
}

class _HomeSetupStep extends StatelessWidget {
  const _HomeSetupStep({
    super.key,
    required this.title,
    required this.body,
    this.action,
    this.details,
  });

  final String title;
  final String body;
  final Widget? action, details;

  @override
  Widget build(BuildContext context) {
    // The shared stacked layout keeps large-text setup readable and its
    // semantics stable when a sheet covers the Home route.
    if (MediaQuery.textScalerOf(context).scale(1) > 1.3) {
      return ExperienceMessage(
        icon: Icons.route_outlined,
        tone: ExperienceTone.action,
        title: title,
        body: body,
        action: action,
        details: details,
      );
    }
    final theme = Theme.of(context);
    final copy = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Semantics(
          header: true,
          child: Text(title, style: theme.textTheme.titleSmall),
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
    return ExperienceSection(
      tone: ExperienceTone.action,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 14, 12, 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const ExperienceIconTile(
                  Icons.dashboard_customize_outlined,
                  tone: ExperienceTone.action,
                  size: 36,
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        t.quickSettingsHintTitle,
                        style: Theme.of(context).textTheme.titleSmall,
                      ),
                      const SizedBox(height: 4),
                      Text(
                        t.quickSettingsHintBody,
                        style: Theme.of(context).textTheme.bodySmall?.copyWith(
                              color: Theme.of(context)
                                  .colorScheme
                                  .onSurfaceVariant,
                            ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 4),
            Wrap(
              alignment: WrapAlignment.end,
              spacing: 4,
              children: [
                Semantics(
                  identifier: simpleHomeQuickSettingsGuideSemanticsIdentifier,
                  button: true,
                  child: TextButton(
                    onPressed: busy ? null : onOpenGuide,
                    child: Text(t.quickSettingsViewGuide),
                  ),
                ),
                Semantics(
                  identifier:
                      simpleHomeQuickSettingsAcknowledgeSemanticsIdentifier,
                  button: true,
                  child: TextButton(
                    onPressed: busy ? null : onAcknowledge,
                    child: Text(t.quickSettingsAcknowledge),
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
    if (selected != null && hasOrigin()) {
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
