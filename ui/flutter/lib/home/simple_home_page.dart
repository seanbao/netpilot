import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/connection_readiness.dart';
import '../profile/profile_hydration_state.dart';
import '../profile/profile_name_presentation.dart';
import '../profile/profile_widgets.dart';
import '../widgets/tunnel_presentation.dart';
import 'adaptive_routing_presentation.dart';
import 'current_status_explanation_sheet.dart';
import 'home_status_explanation.dart';
import 'routing_policy_presentation.dart';

const simpleHomeStatusSemanticsIdentifier = 'netpilot.home.status';
const simpleHomeStatusExplanationSemanticsIdentifier =
    'netpilot.home.status.explain';
const simpleHomeCurrentProfileSemanticsIdentifier =
    'netpilot.home.profile.current';
const simpleHomeOnboardingSemanticsIdentifier = 'netpilot.home.onboarding';
const simpleHomePickProfileFileSemanticsIdentifier =
    'netpilot.pick_profile_file';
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
    required this.policyCatalog,
    required this.policyCatalogLoading,
    required this.policyCatalogError,
    required this.tunnelStatus,
    required this.notificationPermission,
    this.smartRouting = true,
    required this.busy,
    required this.stopInProgress,
    required this.failureResolutionInProgress,
    required this.onImport,
    required this.onSelectProfile,
    required this.onSelectPolicy,
    required this.onOpenProfiles,
    required this.onOpenDiagnostics,
    required this.onStart,
    required this.onStop,
    required this.onOpenSystemSettings,
    this.showQuickSettingsHint = false,
    this.onOpenQuickSettingsGuide,
    this.onAcknowledgeQuickSettingsHint,
    this.profileHydration =
        const ProfileHydrationState.noActiveProfile(attempt: 0),
    this.onRetryProfileHydration,
    this.runtimeRefreshInProgress = false,
    this.onRefreshPolicy,
    this.onOpenPolicy,
    this.onReviewRoutingMigration,
    this.onRefreshPolicyCatalog,
  });

  final ProfileView? profile;
  final List<ProfileSummaryView> profiles;
  final RuntimeConfigView? runtimeConfig;
  final BuiltInPolicyCatalogView? policyCatalog;
  final bool policyCatalogLoading;
  final String policyCatalogError;
  final TunnelStatusView tunnelStatus;
  final NotificationPermissionView? notificationPermission;
  final bool smartRouting;
  final bool busy;
  final bool stopInProgress;
  final bool failureResolutionInProgress;
  final VoidCallback onImport;
  final ValueChanged<ProfileSummaryView> onSelectProfile;
  final ValueChanged<BuiltInPolicyResolutionView> onSelectPolicy;
  final VoidCallback onOpenProfiles;
  final VoidCallback onOpenDiagnostics;
  final VoidCallback onStart;
  final VoidCallback onStop;
  final VoidCallback onOpenSystemSettings;
  final bool showQuickSettingsHint;
  final VoidCallback? onOpenQuickSettingsGuide;
  final VoidCallback? onAcknowledgeQuickSettingsHint;
  final ProfileHydrationState profileHydration;
  final VoidCallback? onRetryProfileHydration;
  final bool runtimeRefreshInProgress;
  final VoidCallback? onRefreshPolicy;
  final VoidCallback? onOpenPolicy;
  final VoidCallback? onReviewRoutingMigration;
  final VoidCallback? onRefreshPolicyCatalog;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final state = tunnelStatus.lifecycle.state;
    final running = state == TunnelLifecycleStateView.running;
    final readiness = vpnReadiness(
      hasProfile: profile != null,
      tunnelStatus: tunnelStatus,
    );
    final profileAuthorityUnavailable = profile == null &&
        profileHydration.status != ProfileHydrationStatus.noActiveProfile;
    final healthState = readiness.state;
    final healthNeedsAction = profile != null &&
        (healthState == VpnReadinessState.error ||
            healthState == VpnReadinessState.runningUnhealthy);
    final statusForeground = _statusHeroForeground(context, healthState);
    final statusSupportingForeground =
        _statusHeroSupportingForeground(context, healthState);
    final action = TunnelActionState(
      state: state,
      session: tunnelStatus.lifecycle.session,
      hasProfile: profile != null,
      busy: busy,
      stopInProgress: stopInProgress,
      failureResolutionInProgress: failureResolutionInProgress,
    );
    Widget statusExplanationButton() {
      return Align(
        alignment: Alignment.centerLeft,
        child: Semantics(
          identifier: simpleHomeStatusExplanationSemanticsIdentifier,
          button: true,
          child: TextButton.icon(
            onPressed: () => showCurrentStatusExplanation(
              context,
              profile: profile,
              profileAuthorityUnavailable: profileAuthorityUnavailable,
              runtimeConfig: runtimeConfig,
              tunnelStatus: tunnelStatus,
              smartRouting: smartRouting,
              onImport: onImport,
              onStart: onStart,
              onOpenDiagnostics: onOpenDiagnostics,
            ),
            icon: const Icon(Icons.info_outline, size: 18),
            label: Text(t.whyThisStatus),
          ),
        ),
      );
    }

    return ListView(
      key: const ValueKey('simple-home-page'),
      restorationId: simpleHomeScrollSemanticsIdentifier,
      padding: NetPilotLayout.pagePadding,
      children: [
        Semantics(
          identifier: simpleHomeStatusSemanticsIdentifier,
          container: true,
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 220),
            curve: Curves.easeOutCubic,
            decoration: BoxDecoration(
              color: _statusHeroColor(context, healthState),
              borderRadius: BorderRadius.circular(NetPilotRadii.hero),
              border: Border.all(
                color: _statusHeroBorderColor(context, healthState),
              ),
            ),
            child: Padding(
              padding: const EdgeInsets.all(NetPilotSpacing.lg),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Container(
                    width: 52,
                    height: 52,
                    decoration: BoxDecoration(
                      color: _statusHeroIconColor(context, healthState),
                      shape: BoxShape.circle,
                    ),
                    child: Icon(
                      running ? Icons.shield : Icons.shield_outlined,
                      size: 28,
                      color: _statusHeroIconForeground(context, healthState),
                    ),
                  ),
                  const SizedBox(width: NetPilotSpacing.md),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          tunnelOutcomeLabel(
                            t,
                            state,
                            hasProfile: profile != null,
                          ),
                          style: Theme.of(context)
                              .textTheme
                              .titleLarge
                              ?.copyWith(color: statusForeground),
                        ),
                        if (profileAuthorityUnavailable) ...[
                          const SizedBox(height: NetPilotSpacing.xs),
                          Text(
                            profileHydration.status ==
                                    ProfileHydrationStatus.failed
                                ? t.activeProfileHydrationFailed
                                : t.profileCatalogLoading,
                            style: Theme.of(context)
                                .textTheme
                                .bodyMedium
                                ?.copyWith(color: statusSupportingForeground),
                          ),
                        ] else if (profile != null) ...[
                          const SizedBox(height: NetPilotSpacing.xxs),
                          Text(
                            homeHealthConclusion(t, healthState),
                            style: Theme.of(context)
                                .textTheme
                                .bodyMedium
                                ?.copyWith(
                                  color: statusSupportingForeground,
                                ),
                          ),
                        ],
                        if (healthNeedsAction)
                          Align(
                            alignment: Alignment.centerLeft,
                            child: TextButton(
                              onPressed: onOpenDiagnostics,
                              child: Text(t.diagnostics),
                            ),
                          ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
        if (profile != null) ...[
          const SizedBox(height: NetPilotSpacing.sm),
          _CurrentProfileCard(
            profile: profile!,
            busy: busy,
            onOpenProfiles: onOpenProfiles,
          ),
        ],
        const SizedBox(height: NetPilotSpacing.md),
        if (profileAuthorityUnavailable) ...[
          ProfileHydrationCard(
            state: profileHydration,
            hasSavedProfiles: profiles.isNotEmpty,
            onRetry: onRetryProfileHydration,
          ),
        ] else if (profile == null) ...[
          Semantics(
            identifier: simpleHomeOnboardingSemanticsIdentifier,
            container: true,
            child: Card(
              child: ListTile(
                leading: const Icon(Icons.info_outline),
                title: Text(t.profileSourceRequiredTitle),
                subtitle: Text(t.profileSourceRequiredBody),
              ),
            ),
          ),
          const SizedBox(height: NetPilotSpacing.sm),
          Semantics(
            identifier: simpleHomePickProfileFileSemanticsIdentifier,
            button: true,
            child: FilledButton.icon(
              onPressed: busy ? null : onImport,
              icon: const Icon(Icons.add),
              label: Text(t.chooseProfileFile),
            ),
          ),
        ] else ...[
          Semantics(
            identifier: simpleHomeCurrentPolicySemanticsIdentifier,
            container: true,
            child: _PolicyCatalogLauncher(
              profileId: profile!.id,
              profileContentSha256: profile!.contentSha256,
              catalog: policyCatalog,
              loading: policyCatalogLoading,
              error: policyCatalogError,
              selectedPolicyID: _selectedBuiltInPolicyID(runtimeConfig),
              busy: busy,
              onSelect: onSelectPolicy,
              onRefresh: onRefreshPolicyCatalog,
              builder: (onOpen) => _CurrentPolicyCard(
                config: runtimeConfig,
                smartRouting: smartRouting,
                busy: busy,
                refreshing: runtimeRefreshInProgress,
                onRefresh: onRefreshPolicy,
                onOpenPolicy: onOpenPolicy,
                tunnelStatus: tunnelStatus,
                onReviewMigration: onReviewRoutingMigration,
                onChoosePolicy: onOpen,
              ),
            ),
          ),
        ],
        // Host session ownership survives unavailable Profile content. Keep
        // Stop, Cancel and recovery reachable while the Core view hydrates.
        if (action.hasSecondaryAction || profile != null) ...[
          const SizedBox(height: NetPilotSpacing.md),
          if (action.hasSecondaryAction)
            Semantics(
              identifier: simpleHomeStopSemanticsIdentifier,
              button: true,
              child: OutlinedButton.icon(
                onPressed: action.canRunSecondaryAction ? onStop : null,
                icon: Icon(secondaryTunnelIcon(action)),
                label: Text(secondaryTunnelLabel(t, action)),
              ),
            )
          else
            Semantics(
              identifier: simpleHomeStartSemanticsIdentifier,
              button: true,
              child: FilledButton.icon(
                onPressed:
                    action.canStart && runtimeConfig != null ? onStart : null,
                icon: Icon(startTunnelIcon(action)),
                label: Text(startTunnelLabel(t, action)),
              ),
            ),
        ],
        const SizedBox(height: NetPilotSpacing.xs),
        statusExplanationButton(),
        if (profile != null && showQuickSettingsHint) ...[
          const SizedBox(height: NetPilotSpacing.md),
          Semantics(
            identifier: simpleHomeQuickSettingsHintSemanticsIdentifier,
            container: true,
            child: _QuickSettingsHintCard(
              busy: busy,
              onOpenGuide: onOpenQuickSettingsGuide,
              onAcknowledge: onAcknowledgeQuickSettingsHint,
            ),
          ),
        ],
        if (notificationPermission?.required == true &&
            notificationPermission?.granted == false) ...[
          const SizedBox(height: NetPilotSpacing.md),
          Card(
            child: ListTile(
              leading: const Icon(Icons.notifications_off_outlined),
              title: Text(t.notificationMissing),
              trailing: OutlinedButton(
                onPressed: onOpenSystemSettings,
                child: Text(t.openSystemSettings),
              ),
            ),
          ),
        ],
      ],
    );
  }

  Color _statusHeroColor(
    BuildContext context,
    VpnReadinessState state,
  ) {
    final colors = Theme.of(context).colorScheme;
    return switch (state) {
      VpnReadinessState.runningHealthy => colors.primaryContainer,
      VpnReadinessState.runningUnhealthy ||
      VpnReadinessState.error =>
        colors.errorContainer,
      VpnReadinessState.pending => colors.secondaryContainer,
      VpnReadinessState.profileRequired ||
      VpnReadinessState.ready =>
        colors.surfaceContainerLow,
    };
  }

  Color _statusHeroBorderColor(
    BuildContext context,
    VpnReadinessState state,
  ) {
    final colors = Theme.of(context).colorScheme;
    return switch (state) {
      VpnReadinessState.runningHealthy => colors.primary,
      VpnReadinessState.runningUnhealthy ||
      VpnReadinessState.error =>
        colors.error,
      _ => colors.outlineVariant,
    };
  }

  Color _statusHeroIconColor(
    BuildContext context,
    VpnReadinessState state,
  ) {
    final colors = Theme.of(context).colorScheme;
    return switch (state) {
      VpnReadinessState.runningHealthy => colors.onPrimary,
      VpnReadinessState.runningUnhealthy ||
      VpnReadinessState.error =>
        colors.error,
      VpnReadinessState.pending => colors.secondary,
      _ => colors.surfaceContainerHighest,
    };
  }

  Color _statusHeroIconForeground(
    BuildContext context,
    VpnReadinessState state,
  ) {
    final colors = Theme.of(context).colorScheme;
    return switch (state) {
      VpnReadinessState.runningHealthy => colors.primary,
      VpnReadinessState.runningUnhealthy ||
      VpnReadinessState.error =>
        colors.onError,
      VpnReadinessState.pending => colors.onSecondary,
      _ => colors.onSurfaceVariant,
    };
  }

  Color _statusHeroForeground(
    BuildContext context,
    VpnReadinessState state,
  ) {
    final colors = Theme.of(context).colorScheme;
    return switch (state) {
      VpnReadinessState.runningHealthy => colors.onPrimaryContainer,
      VpnReadinessState.runningUnhealthy ||
      VpnReadinessState.error =>
        colors.onErrorContainer,
      VpnReadinessState.pending => colors.onSecondaryContainer,
      VpnReadinessState.profileRequired ||
      VpnReadinessState.ready =>
        colors.onSurface,
    };
  }

  Color _statusHeroSupportingForeground(
    BuildContext context,
    VpnReadinessState state,
  ) {
    return Theme.of(context).colorScheme.onSurfaceVariant;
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
    final t = context.t;
    return Semantics(
      identifier: simpleHomeCurrentProfileSemanticsIdentifier,
      button: true,
      child: Card(
        margin: EdgeInsets.zero,
        clipBehavior: Clip.antiAlias,
        child: ListTile(
          enabled: !busy,
          onTap: busy ? null : onOpenProfiles,
          leading: const Icon(Icons.description_outlined),
          title: Text(
            profilePresentationName(profile.sourceName),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
          ),
          subtitle: Text(
            '${t.activeProfile} · ${profile.nodes.length} ${t.nodes} · '
            '${profile.rules.length} ${t.staticRules}',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
          ),
          trailing: const Icon(Icons.chevron_right),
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
    return Card(
      margin: EdgeInsets.zero,
      color: Theme.of(context).colorScheme.secondaryContainer,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 14, 10, 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const Icon(Icons.dashboard_customize_outlined, size: 22),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        t.quickSettingsHintTitle,
                        style: Theme.of(context).textTheme.titleSmall,
                      ),
                      const SizedBox(height: 4),
                      Text(t.quickSettingsHintBody),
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
                icon: refreshing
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
    final canChoose = !busy && !needsSync && !adaptive.migrationPreviewRequired;
    final policyCard = Semantics(
      identifier: simpleHomePolicyPickerSemanticsIdentifier,
      button: canChoose,
      child: Card(
        margin: EdgeInsets.zero,
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: canChoose ? onChoosePolicy : null,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(14, 12, 8, 12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  crossAxisAlignment: CrossAxisAlignment.center,
                  children: [
                    Icon(icon, size: 22),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            routingPolicyName(t, presentation),
                            style: Theme.of(context).textTheme.titleSmall,
                          ),
                          const SizedBox(height: 2),
                          Text(
                            description,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: Theme.of(context).textTheme.bodySmall,
                          ),
                        ],
                      ),
                    ),
                    if (action != null) ...[
                      const SizedBox(width: 4),
                      Flexible(child: action),
                    ] else if (canChoose)
                      const Icon(Icons.chevron_right),
                  ],
                ),
                const SizedBox(height: 10),
                Container(
                  width: double.infinity,
                  padding: const EdgeInsets.symmetric(
                    horizontal: 10,
                    vertical: 8,
                  ),
                  decoration: BoxDecoration(
                    color: Theme.of(context)
                        .colorScheme
                        .primaryContainer
                        .withValues(alpha: 0.62),
                    borderRadius: BorderRadius.circular(NetPilotRadii.control),
                  ),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Icon(
                        Icons.account_tree_outlined,
                        size: 18,
                        color: Theme.of(context).colorScheme.primary,
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          '${t.routingInterventionScope}：$scope',
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: Theme.of(context).textTheme.bodySmall,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        policyCard,
        if (routeSummary != null) ...[
          const SizedBox(height: NetPilotSpacing.sm),
          _CurrentRoutePlanCard(
            summary: routeSummary,
            busy: busy,
            onOpenPolicy: onOpenPolicy,
          ),
        ],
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
        child: Card(
          margin: EdgeInsets.zero,
          clipBehavior: Clip.antiAlias,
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
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: Theme.of(context).textTheme.bodySmall,
                        ),
                        Text(
                          summary.reasonLine,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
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
    final origin = (widget.profileId, widget.profileContentSha256);
    bool hasOrigin() =>
        mounted && origin == (widget.profileId, widget.profileContentSha256);
    final selected = await showModalBottomSheet<BuiltInPolicyResolutionView>(
      context: context,
      barrierLabel: t.closeStrategy,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (sheetContext) => ListenableBuilder(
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
                            style:
                                Theme.of(sheetContext).textTheme.headlineSmall,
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
              icon: Icon(
                _expanded ? Icons.expand_less : Icons.expand_more,
              ),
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
