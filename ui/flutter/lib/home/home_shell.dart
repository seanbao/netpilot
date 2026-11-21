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
import '../platform/desktop/desktop_shortcuts.dart';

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
    this.onOpenSettings,
    this.onRefresh,
    this.onImport,
    this.onQuit,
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
  final VoidCallback? onOpenSettings;
  final VoidCallback? onRefresh;
  final VoidCallback? onImport;
  final VoidCallback? onQuit;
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
    final textScaler = MediaQuery.textScalerOf(context);
    final textScale = textScaler.scale(1);
    final largeText = textScale > 1.3;
    final width = MediaQuery.sizeOf(context).width;
    final narrowScaled = width < 400 && textScale > 1;
    final wrapTitle = route.isSecondary && narrowScaled;
    final compactReleaseBadge = largeText || width < 340 || narrowScaled;
    final compactBusy =
        operation.busy && MediaQuery.sizeOf(context).height < 440;
    final wide = homeNavigationRailWidth(context) > 0;
    final paired = FoldableWorkspace.hasCompanionOf(context);
    final identity = route.isSecondary ? null : connectionIdentity;
    // A standalone brand header shares its last two pixels with the page
    // gutter. Both shell styles reserve the same toolbar on every route.
    final brandGutter = connectionIdentity == null ? 2.0 : 0.0;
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
        child: compactReleaseBadge
            ? const Icon(Icons.science_outlined,
                size: 15, color: NetPilotTheme.graphMuted)
            : Text(t.previewLabel,
                style: theme.textTheme.labelSmall?.copyWith(
                    color: NetPilotTheme.graphMuted,
                    fontWeight: FontWeight.w600)),
      ),
    );
    void openSettings() => showNetPilotSettingsSheet(context,
        appDiagnostics: appDiagnostics, onOpenDiagnostics: onOpenDiagnostics);
    final duration = ExperienceMotion.transition(context);
    final hasBack = route.isSecondary && onBack != null;
    final hideNavigation = MediaQuery.viewInsetsOf(context).bottom > 0;
    final hasNotices = tunnelAuthorityState != TunnelAuthoritySyncState.ready ||
        operation.error != null ||
        operation.notice != null ||
        tunnelStatusNotice != null;
    Widget noticeDock(Widget child) => duration == Duration.zero
        ? child
        : AnimatedSize(
            duration: duration,
            curve: ExperienceMotion.curve,
            alignment: Alignment.bottomCenter,
            child: child);
    Widget switchToolbar(Widget child) => AnimatedSwitcher(
          duration: duration,
          switchInCurve: ExperienceMotion.curve,
          layoutBuilder: (current, outgoing) => Stack(
            alignment: AlignmentDirectional.centerStart,
            children: [
              for (final previous in outgoing)
                ExcludeFocus(
                    child: ExcludeSemantics(
                        child: IgnorePointer(child: previous))),
              if (current != null) current,
            ],
          ),
          child: child,
        );
    AppBar toolbar(double leadingWidth) => AppBar(
          key: const ValueKey('home-connection-ribbon'),
          toolbarHeight: 52,
          automaticallyImplyLeading: false,
          leadingWidth: leadingWidth,
          titleSpacing: identity == null ? null : 10,
          backgroundColor: colors.surfaceContainerLowest,
          shape: brandGutter == 0
              ? Border(bottom: BorderSide(color: colors.outlineVariant))
              : const Border(),
          bottom: brandGutter == 0
              ? null
              : PreferredSize(
                  preferredSize: Size.fromHeight(brandGutter),
                  child: Container(
                      height: brandGutter,
                      decoration: BoxDecoration(
                        color: theme.scaffoldBackgroundColor,
                        boxShadow: [
                          BoxShadow(
                              color: colors.outlineVariant,
                              offset: const Offset(0, -1)),
                        ],
                      )),
                ),
          flexibleSpace: Padding(
              padding: EdgeInsets.only(bottom: brandGutter),
              child: Align(
                  alignment: Alignment.bottomCenter,
                  child: ExperienceProgressSlot(
                      busy: operation.busy && !compactBusy,
                      label: t.operationInProgress))),
          leading: ClipRect(
              child: switchToolbar(hasBack
                  ? Semantics(
                      identifier: homeBackSemanticsIdentifier,
                      child: BackButton(onPressed: onBack),
                    )
                  : const SizedBox.shrink())),
          title: switchToolbar(route.isSecondary
              ? Text(
                  switch (route) {
                    HomeRoute.advancedPolicy => t.routingWorkspaceTitle,
                    HomeRoute.advancedRules => t.rulesWorkspaceTitle,
                    _ => t.diagnostics,
                  },
                  key: ValueKey(route),
                  maxLines: wrapTitle ? 2 : 1,
                  overflow: TextOverflow.ellipsis)
              : Row(
                  key: ValueKey(title),
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    if (!largeText &&
                        !narrowScaled &&
                        !paired &&
                        (!compactReleaseBadge || identity != null)) ...[
                      const NetPilotMark(size: 26),
                      const SizedBox(width: 9),
                    ],
                    Flexible(
                      child: identity?.call(previewBadge) ??
                          Text(title,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.titleLarge?.copyWith(
                                fontSize: 18,
                                letterSpacing: -0.5,
                                fontWeight: FontWeight.w800,
                              )),
                    ),
                    if (identity == null) ...[
                      const SizedBox(width: 8),
                      previewBadge,
                    ],
                  ],
                )),
          actions: [
            if (compactBusy && identity == null)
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
                    message: t.openStatusDetails,
                    child: TextButton(
                      onPressed: onShowConnectionEvidence,
                      style: TextButton.styleFrom(
                        foregroundColor: NetPilotTheme.graphMuted,
                        visualDensity: VisualDensity.standard,
                        tapTargetSize: MaterialTapTargetSize.padded,
                        minimumSize: const Size(48, 30),
                        padding: const EdgeInsets.symmetric(
                            horizontal: 8, vertical: 3),
                        textStyle: theme.textTheme.labelSmall?.copyWith(
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                      child: Text(t.openStatusDetails),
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
                onPressed: onOpenSettings ?? openSettings,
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
        );
    final workspace = SafeArea(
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
                          noticeDock(hasNotices
                              ? ConstrainedBox(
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
                                              padding:
                                                  const EdgeInsets.fromLTRB(
                                                      16, 8, 16, 0),
                                              child: Semantics(
                                                identifier: readWarning != null
                                                    ? 'netpilot.tunnel_status_read_warning'
                                                    : 'netpilot.tunnel_stop_awaiting_confirmation',
                                                container: true,
                                                child: Column(
                                                  crossAxisAlignment:
                                                      CrossAxisAlignment
                                                          .stretch,
                                                  children: [
                                                    StatusBanner(
                                                        message:
                                                            tunnelStatusNotice,
                                                        isError: false),
                                                    if (onRetryTunnelAuthority !=
                                                        null)
                                                      Align(
                                                        alignment: Alignment
                                                            .centerRight,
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
                                          if (operation.error case final error?)
                                            HomeOperationFeedback(
                                                message: error, isError: true),
                                          if (tunnelAuthorityState !=
                                              TunnelAuthoritySyncState.ready)
                                            Padding(
                                              padding:
                                                  const EdgeInsets.fromLTRB(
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
                                          if (operation.notice
                                              case final notice?)
                                            HomeOperationFeedback(
                                                message: notice),
                                        ]),
                                  ),
                                )
                              : const SizedBox.shrink()),
                        ],
                      ))),
        ],
      ),
    );
    Widget shell = Scaffold(
      appBar: PreferredSize(
        preferredSize: const Size.fromHeight(52),
        child: TweenAnimationBuilder<double>(
          tween: Tween(end: hasBack ? kToolbarHeight : 0),
          duration: duration,
          curve: ExperienceMotion.curve,
          builder: (_, leadingWidth, __) => toolbar(leadingWidth),
        ),
      ),
      body: Stack(clipBehavior: Clip.none, children: [
        Positioned.fill(top: -brandGutter, child: workspace),
      ]),
      bottomNavigationBar: wide
          ? null
          : ClipRect(
              child: AnimatedAlign(
                  heightFactor: hideNavigation ? 0 : 1,
                  duration: duration,
                  curve: ExperienceMotion.curve,
                  alignment: Alignment.topCenter,
                  child: ExcludeFocus(
                      excluding: hideNavigation,
                      child: ExcludeSemantics(
                          excluding: hideNavigation,
                          child: IgnorePointer(
                              ignoring: hideNavigation,
                              child: ExperienceNavigation(
                                route: route,
                                onSelected: onRouteSelected,
                              )))))),
    );
    if (t.isDesktop && onRefresh != null) {
      shell = DesktopShortcuts(
          onRoute: onRouteSelected,
          onSettings: onOpenSettings ?? openSettings,
          onRefresh: onRefresh!,
          onImport: onImport,
          onQuit: onQuit,
          child: shell);
    }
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

class HomeOperationFeedback extends StatelessWidget {
  const HomeOperationFeedback(
      {super.key, required this.message, this.isError = false});
  final UiMessage message;
  final bool isError;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
      child: Semantics(
        identifier: isError ? homeOperationErrorSemanticsIdentifier : null,
        container: isError,
        liveRegion: true,
        child: StatusBanner(message: message.text(context.t), isError: isError),
      ),
    );
  }
}
