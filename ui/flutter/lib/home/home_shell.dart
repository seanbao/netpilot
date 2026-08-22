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
    final shell = Scaffold(
      appBar: AppBar(
        toolbarHeight: 56,
        backgroundColor: route.isSecondary ? null : colors.surface,
        leading: route.isSecondary && onBack != null
            ? Semantics(
                identifier: homeBackSemanticsIdentifier,
                child: BackButton(onPressed: onBack),
              )
            : null,
        title: route.isSecondary
            ? Text(
                switch (route) {
                  HomeRoute.advancedPolicy =>
                    t.isZh ? '策略参数与应用范围' : 'Strategy and app scope',
                  HomeRoute.advancedRules =>
                    t.isZh ? '规则与增强授权' : 'Rules and enhancement',
                  _ => t.diagnostics,
                },
                maxLines: 1,
                overflow: TextOverflow.ellipsis)
            : Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  if (!compactReleaseBadge && !paired) ...[
                    const NetPilotMark(size: 29),
                    const SizedBox(width: 10),
                  ],
                  Flexible(
                    child: Text(title,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.titleLarge?.copyWith(
                          fontSize: 20,
                          letterSpacing: -1,
                          fontWeight: FontWeight.w700,
                        )),
                  ),
                  const SizedBox(width: 8),
                  Semantics(
                    identifier: homePreviewBadgeSemanticsIdentifier,
                    label: t.previewStageNotice,
                    child: Tooltip(
                      message: t.previewStageNotice,
                      child: Container(
                        padding: EdgeInsets.symmetric(
                          horizontal: compactReleaseBadge ? 5 : 6,
                          vertical: 3,
                        ),
                        decoration: BoxDecoration(
                          color: colors.surfaceContainer,
                          borderRadius:
                              BorderRadius.circular(NetPilotRadii.pill),
                        ),
                        child: compactReleaseBadge
                            ? Icon(
                                Icons.science_outlined,
                                size: 18,
                                color: colors.onSurfaceVariant,
                              )
                            : Text(
                                t.previewLabel,
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: colors.onSurfaceVariant,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                      ),
                    ),
                  ),
                ],
              ),
        actions: [
          if (compactBusy)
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
          Semantics(
            identifier: homeHelpSemanticsIdentifier,
            button: true,
            child: IconButton(
              tooltip: t.helpCenter,
              onPressed: () => showNetPilotHelpCenter(context),
              icon: const Icon(Icons.help_outline),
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
                extended: width >= NetPilotLayout.extendedRailMinWidth,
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
                                                  minHeight: 2),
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
