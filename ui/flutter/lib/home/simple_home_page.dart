import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/connection_readiness.dart';
import '../profile/profile_hydration_state.dart';
import '../profile/profile_name_presentation.dart';
import '../profile/profile_widgets.dart';
import '../widgets/tunnel_presentation.dart';
import 'adaptive_routing_presentation.dart';
import 'routing_policy_presentation.dart';

const simpleHomeStatusSemanticsIdentifier = 'netpilot.home.status';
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
  });

  final ProfileView? profile;
  final List<ProfileSummaryView> profiles;
  final RuntimeConfigView? runtimeConfig;
  final BuiltInPolicyCatalogView? policyCatalog;
  final bool policyCatalogLoading;
  final String policyCatalogError;
  final TunnelStatusView tunnelStatus;
  final NotificationPermissionView? notificationPermission;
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
    final action = TunnelActionState(
      state: state,
      session: tunnelStatus.lifecycle.session,
      hasProfile: profile != null,
      busy: busy,
      stopInProgress: stopInProgress,
      failureResolutionInProgress: failureResolutionInProgress,
    );
    return ListView(
      key: const ValueKey('simple-home-page'),
      restorationId: simpleHomeScrollSemanticsIdentifier,
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 28),
      children: [
        Semantics(
          identifier: simpleHomeStatusSemanticsIdentifier,
          container: true,
          child: Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  CircleAvatar(
                    radius: 22,
                    backgroundColor: running
                        ? Theme.of(context).colorScheme.primaryContainer
                        : Theme.of(context).colorScheme.surfaceContainerHighest,
                    child: Icon(
                      running ? Icons.shield : Icons.shield_outlined,
                      size: 26,
                    ),
                  ),
                  const SizedBox(width: 14),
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
                          style: Theme.of(context).textTheme.titleLarge,
                        ),
                        if (profileAuthorityUnavailable) ...[
                          const SizedBox(height: 6),
                          Text(
                            profileHydration.status ==
                                    ProfileHydrationStatus.failed
                                ? t.activeProfileHydrationFailed
                                : t.profileCatalogLoading,
                          ),
                        ] else if (profile != null) ...[
                          const SizedBox(height: 4),
                          Text(
                            _healthConclusion(t, healthState),
                            style: Theme.of(context)
                                .textTheme
                                .bodyMedium
                                ?.copyWith(
                                  color: Theme.of(context)
                                      .colorScheme
                                      .onSurfaceVariant,
                                ),
                          ),
                          if (healthNeedsAction)
                            Align(
                              alignment: Alignment.centerLeft,
                              child: TextButton(
                                onPressed: onOpenDiagnostics,
                                child: Text(t.diagnostics),
                              ),
                            ),
                        ],
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
        if (profile != null) ...[
          const SizedBox(height: 8),
          _CurrentProfileCard(
            profile: profile!,
            busy: busy,
            onOpenProfiles: onOpenProfiles,
          ),
        ],
        const SizedBox(height: 12),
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
          const SizedBox(height: 8),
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
            child: _CurrentPolicyCard(
              config: runtimeConfig,
              busy: busy,
              refreshing: runtimeRefreshInProgress,
              onRefresh: onRefreshPolicy,
              onOpenPolicy: onOpenPolicy,
              tunnelStatus: tunnelStatus,
              onReviewMigration: onReviewRoutingMigration,
              onChoosePolicy: () => _showPolicyCatalogSheet(context),
            ),
          ),
          const SizedBox(height: 12),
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
          if (showQuickSettingsHint) ...[
            const SizedBox(height: 12),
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
        ],
        if (notificationPermission?.required == true &&
            notificationPermission?.granted == false) ...[
          const SizedBox(height: 12),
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

  Future<void> _showPolicyCatalogSheet(BuildContext context) async {
    final t = context.t;
    final routingPolicy = runtimeConfig?.routingPolicy;
    final selectedPolicyID = routingPolicy?.authoritative == true &&
            routingPolicy?.mode == RoutingPolicyModeView.builtIn
        ? routingPolicy?.builtIn?.id
        : null;
    final selected = await showModalBottomSheet<BuiltInPolicyResolutionView>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (sheetContext) => Semantics(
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
                          style: Theme.of(sheetContext).textTheme.headlineSmall,
                        ),
                      ),
                      IconButton(
                        tooltip: t.closeSettings,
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
                    child: _PolicyCatalog(
                      catalog: policyCatalog,
                      loading: policyCatalogLoading,
                      error: policyCatalogError,
                      selectedPolicyID: selectedPolicyID,
                      busy: busy,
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
    );
    if (selected != null && context.mounted) {
      onSelectPolicy(selected);
    }
  }

  String _healthConclusion(AppStrings t, VpnReadinessState state) =>
      switch (state) {
        VpnReadinessState.profileRequired => t.simpleHealthProfileRequired,
        VpnReadinessState.ready => t.simpleHealthReady,
        VpnReadinessState.pending => t.simpleHealthPending,
        VpnReadinessState.runningHealthy => t.simpleHealthRunning,
        VpnReadinessState.runningUnhealthy => t.simpleHealthRunningUnhealthy,
        VpnReadinessState.error => t.simpleHealthError,
      };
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
    required this.busy,
    required this.refreshing,
    required this.onRefresh,
    required this.onOpenPolicy,
    required this.tunnelStatus,
    required this.onReviewMigration,
    required this.onChoosePolicy,
  });

  final RuntimeConfigView? config;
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
    );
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
    final detail = presentation.kind == RoutingPolicyPresentationKind.builtIn &&
            !presentation.needsAttention
        ? '${t.builtInStrategy} · $description'
        : description;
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
    return Semantics(
      identifier: simpleHomePolicyPickerSemanticsIdentifier,
      button: canChoose,
      child: Card(
        margin: EdgeInsets.zero,
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: canChoose ? onChoosePolicy : null,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(14, 10, 8, 10),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.center,
              children: [
                Icon(icon, size: 22),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        '${t.currentStrategy}：${routingPolicyName(t, presentation)}',
                        style: Theme.of(context).textTheme.titleSmall,
                      ),
                      const SizedBox(height: 2),
                      Text(
                        detail,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                      const SizedBox(height: 2),
                      Text(
                        '${t.adaptiveRouting}：${adaptiveRoutingConclusionTitle(t, adaptive.conclusion)}',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                      if (routeSummary != null) ...[
                        const SizedBox(height: 4),
                        Semantics(
                          identifier: simpleHomeRouteSummarySemanticsIdentifier,
                          container: true,
                          label:
                              '${routeSummary.routeLine}，${routeSummary.reasonLine}',
                          child: ExcludeSemantics(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  routeSummary.routeLine,
                                  maxLines: 2,
                                  overflow: TextOverflow.ellipsis,
                                  style: Theme.of(context).textTheme.bodySmall,
                                ),
                                Text(
                                  routeSummary.reasonLine,
                                  maxLines: 2,
                                  overflow: TextOverflow.ellipsis,
                                  style: Theme.of(context).textTheme.bodySmall,
                                ),
                              ],
                            ),
                          ),
                        ),
                      ],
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
          ),
        ),
      ),
    );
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
  });

  final BuiltInPolicyCatalogView? catalog;
  final bool loading;
  final String error;
  final String? selectedPolicyID;
  final bool busy;
  final ValueChanged<BuiltInPolicyResolutionView> onSelect;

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
    if (widget.loading && widget.catalog == null) {
      return const Center(
          child: Padding(
        padding: EdgeInsets.all(20),
        child: CircularProgressIndicator(),
      ));
    }
    final catalog = widget.catalog;
    if (catalog == null) {
      return Card(
        child: ListTile(
          leading: const Icon(Icons.sync_problem),
          title: Text(t.strategyUnavailable),
          subtitle:
              widget.error.isEmpty ? null : Text(widget.error, maxLines: 2),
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
