import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../design/netpilot_mark.dart';
import '../app_operation_state.dart';
import '../app_route.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/tunnel_status_refresh_coordinator.dart';
import '../design/experience_components.dart';
import '../design/experience_navigation.dart';
import '../design/experience_strings.dart';
import '../design/foldable_workspace.dart';
import '../help/netpilot_help_center.dart';
import '../widgets/presentation.dart';
import 'app_settings_sheet.dart';

const homePrimaryHomeSemanticsIdentifier = 'netpilot.nav.home';
const homePrimaryAdvancedSemanticsIdentifier = 'netpilot.nav.advanced';
const homeOperationErrorSemanticsIdentifier = 'netpilot.operation_error';
const homeSettingsSemanticsIdentifier = 'netpilot.settings.open';
const homeHelpSemanticsIdentifier = 'netpilot.help.open';
const homePreviewBadgeSemanticsIdentifier = 'netpilot.release_stage.preview';
const homeBackSemanticsIdentifier = 'netpilot.nav.back';

class HomeShell extends StatelessWidget {
  const HomeShell({
    super.key,
    required this.route,
    required this.page,
    required this.operation,
    this.tunnelAuthorityState = TunnelAuthoritySyncState.ready,
    this.stopAwaitingConfirmation = false,
    this.onRetryTunnelAuthority,
    required this.onRouteSelected,
    this.onOpenDiagnostics,
    this.onPointerDown,
    this.onPointerUp,
    this.onPointerCancel,
    this.appDiagnostics,
    this.pendingTargetOperation,
    this.connectionIdentity,
    this.connectionAction,
    this.onShowConnectionEvidence,
    this.onBack,
  });

  final HomeRoute route;
  final Widget page;
  final UiOperationState operation;
  final TunnelAuthoritySyncState tunnelAuthorityState;
  final bool stopAwaitingConfirmation;
  final VoidCallback? onRetryTunnelAuthority;
  final ValueChanged<HomeRoute> onRouteSelected;
  final VoidCallback? onOpenDiagnostics;
  // Explicit diagnostic hooks; the production HomeScreen leaves them unset.
  final VoidCallback? onPointerDown;
  final VoidCallback? onPointerUp;
  final VoidCallback? onPointerCancel;
  final HostApplicationDiagnosticsView? appDiagnostics;
  final Widget? pendingTargetOperation;
  final Widget Function(Widget previewBadge)? connectionIdentity;
  final Widget? connectionAction;
  final VoidCallback? onShowConnectionEvidence;
  final VoidCallback? onBack;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final readWarning = operation.tunnelReadWarning;
    final tunnelStatusNotice = readWarning?.message.text(t) ??
        (stopAwaitingConfirmation
            ? t.connectionStopAwaitingConfirmationBody
            : null);
    final largeText = MediaQuery.textScalerOf(context).scale(1) > 1.3;
    final width = MediaQuery.sizeOf(context).width;
    final compactReleaseBadge = largeText || width < 340;
    final compactBusy =
        operation.busy && MediaQuery.sizeOf(context).height < 440;
    final wide = width >= NetPilotLayout.navigationRailMinWidth;
    final paired = FoldableWorkspace.hasCompanionOf(context);
    final title = paired
        ? switch (route.primaryDestination) {
            HomeRoute.home => t.connectionWorkspace,
            HomeRoute.activity => t.accessWorkspace,
            _ => t.profilesWorkspace,
          }
        : 'NetPilot';
    final previewBadge = Semantics(
      identifier: homePreviewBadgeSemanticsIdentifier,
      label: t.previewStageNotice,
      child: Tooltip(
        message: t.previewStageNotice,
        child: Container(
          padding: EdgeInsets.symmetric(
            horizontal: compactReleaseBadge ? 5 : 7,
            vertical: 2,
          ),
          decoration: BoxDecoration(
            color: colors.primaryContainer,
            border: Border.all(
              color: colors.primary.withValues(alpha: .20),
            ),
            borderRadius: BorderRadius.circular(6),
          ),
          child: compactReleaseBadge
              ? Icon(
                  Icons.science_outlined,
                  size: 15,
                  color: colors.onPrimaryContainer,
                )
              : Text(
                  t.previewLabel,
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: colors.onPrimaryContainer,
                    fontWeight: FontWeight.w700,
                  ),
                ),
        ),
      ),
    );
    final shell = Scaffold(
      appBar: AppBar(
        key: connectionIdentity == null
            ? null
            : const ValueKey('home-connection-ribbon'),
        toolbarHeight: connectionIdentity == null ? 50 : 52,
        titleSpacing: connectionIdentity == null ? null : 10,
        backgroundColor: colors.surfaceContainerLowest,
        shape: Border(bottom: BorderSide(color: colors.outlineVariant)),
        leading: route.isSecondary && onBack != null
            ? Semantics(
                identifier: homeBackSemanticsIdentifier,
                child: BackButton(onPressed: onBack),
              )
            : null,
        title: route.isSecondary
            ? Text(
                switch (route) {
                  HomeRoute.advancedPolicy => t.routingWorkspaceTitle,
                  HomeRoute.advancedRules => t.rulesWorkspaceTitle,
                  _ => t.diagnostics,
                },
                maxLines: 1,
                overflow: TextOverflow.ellipsis)
            : Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  if (!largeText &&
                      !paired &&
                      (!compactReleaseBadge || connectionIdentity != null)) ...[
                    const NetPilotMark(size: 26),
                    const SizedBox(width: 9),
                  ],
                  Flexible(
                    child: connectionIdentity?.call(previewBadge) ??
                        Text(title,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.titleLarge?.copyWith(
                              fontSize: 18,
                              letterSpacing: -0.5,
                              fontWeight: FontWeight.w800,
                            )),
                  ),
                  if (connectionIdentity == null) ...[
                    const SizedBox(width: 8),
                    previewBadge,
                  ],
                ],
              ),
        actions: [
          if (compactBusy && connectionIdentity == null)
            Semantics(
              label: t.operationInProgress,
              liveRegion: true,
              child: Tooltip(
                message: t.operationInProgress,
                child: const Padding(
                  padding: EdgeInsets.symmetric(horizontal: 8),
                  child: Icon(Icons.hourglass_top_rounded, size: 20),
                ),
              ),
            ),
          if (onShowConnectionEvidence != null && width >= 600 && !largeText)
            Semantics(
              identifier: 'netpilot.home.status.explain',
              child: Center(
                widthFactor: 1,
                child: Tooltip(
                  message: t.isZh ? '依据与边界' : 'Evidence and limits',
                  child: TextButton(
                    onPressed: onShowConnectionEvidence,
                    style: TextButton.styleFrom(
                      foregroundColor: NetPilotTheme.graphMuted,
                      side: BorderSide(
                        color: NetPilotTheme.graphMuted.withValues(alpha: .17),
                      ),
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(7),
                      ),
                      visualDensity: VisualDensity.standard,
                      tapTargetSize: MaterialTapTargetSize.padded,
                      minimumSize: const Size(48, 30),
                      padding: const EdgeInsets.symmetric(
                          horizontal: 8, vertical: 3),
                      textStyle: theme.textTheme.labelSmall?.copyWith(
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    child: Text(t.isZh ? '依据与边界' : 'Evidence'),
                  ),
                ),
              ),
            ),
          Semantics(
            identifier: homeHelpSemanticsIdentifier,
            button: true,
            child: IconButton(
              tooltip: t.helpCenter,
              onPressed: () => showNetPilotHelpCenter(context),
              icon: const Icon(Icons.help_outline_rounded),
            ),
          ),
          Semantics(
            identifier: homeSettingsSemanticsIdentifier,
            button: true,
            child: IconButton(
              tooltip: t.settings,
              onPressed: () => showNetPilotSettingsSheet(
                context,
                appDiagnostics: appDiagnostics,
                onOpenDiagnostics: onOpenDiagnostics,
              ),
              icon: const Icon(Icons.settings_outlined),
            ),
          ),
          if (connectionAction case final action?)
            Padding(
              padding: const EdgeInsetsDirectional.only(end: 4),
              child: action,
            ),
          const SizedBox(width: 4),
        ],
      ),
      body: SafeArea(
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (wide)
              ExperienceNavigation(
                route: route,
                onSelected: onRouteSelected,
                rail: true,
                extended: false,
              ),
            Expanded(
                key: const ValueKey('home-workspace-body'),
                child: LayoutBuilder(
                    builder: (context, constraints) => Column(
                          children: [
                            if (pendingTargetOperation != null)
                              pendingTargetOperation!,
                            Expanded(
                              child: ExperienceViewTransition(
                                position: route.navigationOrder,
                                child: page,
                              ),
                            ),
                            // Keep the page's top connection controls anchored when a
                            // notice appears or expires. Feedback stays visible above
                            // navigation and scrollable when several notices need space.
                            if (tunnelAuthorityState !=
                                    TunnelAuthoritySyncState.ready ||
                                operation.error != null ||
                                operation.notice != null ||
                                tunnelStatusNotice != null ||
                                operation.busy && !compactBusy)
                              ConstrainedBox(
                                constraints: BoxConstraints(
                                    maxHeight: constraints.maxHeight *
                                        (largeText ? 0.34 : 0.25)),
                                child: SingleChildScrollView(
                                  key: const Key('home-status-notices'),
                                  child: Column(
                                      mainAxisSize: MainAxisSize.min,
                                      children: [
                                        if (tunnelStatusNotice != null)
                                          Padding(
                                            padding: const EdgeInsets.fromLTRB(
                                                16, 8, 16, 0),
                                            child: Semantics(
                                              identifier: readWarning != null
                                                  ? 'netpilot.tunnel_status_read_warning'
                                                  : 'netpilot.tunnel_stop_awaiting_confirmation',
                                              container: true,
                                              child: Column(
                                                crossAxisAlignment:
                                                    CrossAxisAlignment.stretch,
                                                children: [
                                                  StatusBanner(
                                                      message:
                                                          tunnelStatusNotice,
                                                      isError: false),
                                                  if (onRetryTunnelAuthority !=
                                                      null)
                                                    Align(
                                                      alignment:
                                                          Alignment.centerRight,
                                                      child: TextButton.icon(
                                                        key: const Key(
                                                            'tunnel-read-warning-recheck'),
                                                        onPressed:
                                                            onRetryTunnelAuthority,
                                                        icon: const Icon(
                                                            Icons.refresh),
                                                        label: Text(
                                                            t.recheckStatus),
                                                      ),
                                                    ),
                                                ],
                                              ),
                                            ),
                                          ),
                                        if (operation.error != null)
                                          Padding(
                                            padding: const EdgeInsets.fromLTRB(
                                                16, 8, 16, 0),
                                            child: Semantics(
                                              identifier:
                                                  homeOperationErrorSemanticsIdentifier,
                                              container: true,
                                              child: StatusBanner(
                                                message:
                                                    operation.error!.text(t),
                                                isError: true,
                                              ),
                                            ),
                                          ),
                                        if (tunnelAuthorityState !=
                                            TunnelAuthoritySyncState.ready)
                                          Padding(
                                            padding: const EdgeInsets.fromLTRB(
                                                16, 8, 16, 0),
                                            child: Column(
                                              crossAxisAlignment:
                                                  CrossAxisAlignment.stretch,
                                              children: [
                                                StatusBanner(
                                                  message: tunnelAuthorityState ==
                                                          TunnelAuthoritySyncState
                                                              .failed
                                                      ? t.tunnelAuthorityUnavailable
                                                      : t.tunnelAuthoritySyncing,
                                                  isError: tunnelAuthorityState ==
                                                      TunnelAuthoritySyncState
                                                          .failed,
                                                ),
                                                if (tunnelAuthorityState ==
                                                        TunnelAuthoritySyncState
                                                            .failed &&
                                                    onRetryTunnelAuthority !=
                                                        null)
                                                  Align(
                                                    alignment:
                                                        Alignment.centerRight,
                                                    child: TextButton.icon(
                                                      onPressed:
                                                          onRetryTunnelAuthority,
                                                      icon: const Icon(
                                                          Icons.refresh),
                                                      label: Text(t.retry),
                                                    ),
                                                  ),
                                              ],
                                            ),
                                          ),
                                        if (operation.notice != null)
                                          Padding(
                                            padding: const EdgeInsets.fromLTRB(
                                                16, 8, 16, 0),
                                            child: Semantics(
                                              liveRegion: true,
                                              child: StatusBanner(
                                                  message: operation.notice!
                                                      .text(t)),
                                            ),
                                          ),
                                        if (operation.busy && !compactBusy)
                                          MediaQuery.of(context)
                                                      .disableAnimations ||
                                                  MediaQuery.of(context)
                                                      .accessibleNavigation
                                              ? Padding(
                                                  padding:
                                                      const EdgeInsets.all(8),
                                                  child: Text(
                                                      t.operationInProgress),
                                                )
                                              : const LinearProgressIndicator(
                                                  minHeight: 2.5),
                                      ]),
                                ),
                              ),
                          ],
                        ))),
          ],
        ),
      ),
      bottomNavigationBar: wide || MediaQuery.viewInsetsOf(context).bottom > 0
          ? null
          : ExperienceNavigation(
              route: route,
              onSelected: onRouteSelected,
            ),
    );
    if (onPointerDown == null &&
        onPointerUp == null &&
        onPointerCancel == null) {
      return shell;
    }
    return Listener(
      behavior: HitTestBehavior.translucent,
      onPointerDown: onPointerDown == null ? null : (_) => onPointerDown!(),
      onPointerUp: onPointerUp == null ? null : (_) => onPointerUp!(),
      onPointerCancel:
          onPointerCancel == null ? null : (_) => onPointerCancel!(),
      child: shell,
    );
  }
}
