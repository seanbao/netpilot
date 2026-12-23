import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../design/netpilot_mark.dart';
import '../design/relief_background.dart';
import '../design/atlas_viewport.dart';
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
import '../platform/desktop/desktop_proxy_tile.dart';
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
    this.onDismissOperationError,
    this.tunnelAuthorityState = TunnelAuthoritySyncState.ready,
    this.stopAwaitingConfirmation = false,
    this.onRetryTunnelAuthority,
    required this.onRouteSelected,
    this.onOpenSection,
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
    this.hasProfile = false,
    this.liveAtlas = false,
    this.initialHomeRead = false,
    this.connectionIdentity,
    this.connectionAction,
    this.onBack,
  });

  final HomeRoute route;
  final Widget page;
  final UiOperationState operation;
  final ValueChanged<UiMessage>? onDismissOperationError;
  final TunnelAuthoritySyncState tunnelAuthorityState;
  final bool stopAwaitingConfirmation;
  final VoidCallback? onRetryTunnelAuthority;
  final ValueChanged<HomeRoute> onRouteSelected;
  final ValueChanged<HomeRoute>? onOpenSection;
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
  final bool hasProfile;
  final bool liveAtlas;
  final bool initialHomeRead;
  final Widget? connectionIdentity;
  final Widget? connectionAction;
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
    final media = MediaQuery.of(context);
    final largeText = media.textScaler.scale(1) > 1.3;
    final width = media.size.width - media.padding.horizontal;
    final wide = width >= NetPilotLayout.navigationRailMinWidth;
    final short = media.size.height - media.viewInsets.bottom < 440;
    final paired = FoldableWorkspace.hasCompanionOf(context);
    final identity = route.isSecondary ? null : connectionIdentity;
    final compact = NetPilotLayout.compactControlsOf(media.size);
    final landscape = media.size.height <= width && wide;
    final inlineSession =
        route == HomeRoute.home && hasProfile && landscape && !largeText;
    final toolbarHeight = compact
        ? 48.0
        : wide && !short
            ? (landscape ? 52.0 : 58.0)
            : liveAtlas && !short
                ? (width < 380 ? 48.0 : 54.0)
                : 52.0;
    final expandedStatus = route == HomeRoute.home &&
        hasProfile &&
        !short &&
        !largeText &&
        !inlineSession &&
        !(liveAtlas &&
            media.size.height - media.padding.vertical <
                (compact && !wide ? 504 : 590));
    final statusHeight = identity == null
        ? 0.0
        : expandedStatus
            ? NetPilotLayout.sessionHeaderHeight
            : 58.0;
    final inset = wide
        ? 28.0
        : width < 380
            ? 16.0
            : 20.0;
    final navigationWidth =
        (width - 336).clamp(240.0, t.isZh ? (compact ? 274.0 : 310.0) : 342.0);
    final brandWidth =
        wide ? (width - navigationWidth) / 2 - inset : width - 2 * inset - 88;
    final compactReleaseBadge =
        largeText || brandWidth < 47 + media.textScaler.scale(126);
    const sky = Color(0xffeef7ff);
    // AppBar infers system icon brightness from its base color, not the gradient.
    final background = liveAtlas
        ? sky
        : route == HomeRoute.home
            ? NetPilotTheme.graphDeep
            : colors.surface;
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
            : DecoratedBox(
                decoration: BoxDecoration(
                  border:
                      Border.all(color: colors.outline.withValues(alpha: .3)),
                  borderRadius: BorderRadius.circular(6),
                ),
                child: Padding(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 5, vertical: 2),
                  child: Text(t.previewLabel,
                      style: theme.textTheme.labelSmall?.copyWith(
                          color: NetPilotTheme.graphMuted,
                          fontSize: 10,
                          fontWeight: FontWeight.w600)),
                ),
              ),
      ),
    );
    void openSettings() => showNetPilotSettingsSheet(context,
        appDiagnostics: appDiagnostics, onOpenDiagnostics: onOpenDiagnostics);
    final duration = ExperienceMotion.transition(context);
    final hasBack = route.isSecondary && onBack != null;
    final hideNavigation = MediaQuery.viewInsetsOf(context).bottom > 0;
    final showAuthorityNotice =
        tunnelAuthorityState != TunnelAuthoritySyncState.ready &&
            (!initialHomeRead ||
                tunnelAuthorityState == TunnelAuthoritySyncState.failed ||
                tunnelAuthorityState == TunnelAuthoritySyncState.retrying);
    final hasNotices = showAuthorityNotice ||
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
    final brand = switchToolbar(route.isSecondary
        ? Row(
            key: ValueKey(route),
            children: [
              if (hasBack)
                Semantics(
                  identifier: homeBackSemanticsIdentifier,
                  child: BackButton(onPressed: onBack),
                ),
              Flexible(
                child: Text(
                    switch (route) {
                      HomeRoute.advancedPolicy => t.routingWorkspaceTitle,
                      HomeRoute.advancedRules => t.rulesWorkspaceTitle,
                      _ => t.diagnostics,
                    },
                    style: theme.appBarTheme.titleTextStyle
                        ?.copyWith(height: 1.12),
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis),
              ),
            ],
          )
        : Row(
            key: ValueKey(title),
            children: [
              if (!largeText && !paired && width >= 300) ...[
                NetPilotMark(
                    size: compact
                        ? 24
                        : compactReleaseBadge
                            ? 26
                            : 30),
                const SizedBox(width: 9),
              ],
              Flexible(
                child: Text(
                  title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.titleLarge?.copyWith(
                    fontSize: compact || compactReleaseBadge
                        ? 18
                        : landscape
                            ? 20
                            : 22,
                    letterSpacing: -.8,
                    fontWeight: FontWeight.w800,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              previewBadge,
            ],
          ));
    final tools = Row(
      mainAxisSize: MainAxisSize.min,
      mainAxisAlignment: MainAxisAlignment.end,
      children: [
        Semantics(
          identifier: homeHelpSemanticsIdentifier,
          button: true,
          child: IconButton(
            tooltip: t.helpCenter,
            onPressed: () => showNetPilotHelpCenter(context),
            icon: Icon(Icons.help_outline_rounded, size: compact ? 20 : null),
          ),
        ),
        Semantics(
          identifier: homeSettingsSemanticsIdentifier,
          button: true,
          child: IconButton(
            tooltip: t.settings,
            onPressed: onOpenSettings ?? openSettings,
            icon: Icon(Icons.settings_outlined, size: compact ? 20 : null),
          ),
        ),
      ],
    );
    // Leave the profile and Disconnect accessible in a narrow desktop window.
    final proxySpace = width -
        (t.isZh ? 476 : 520) * media.textScaler.scale(1).clamp(1.0, 1.4);
    final header = identity == null
        ? null
        : Container(
            key: const Key('home-session-header'),
            width: double.infinity,
            height: statusHeight,
            padding: EdgeInsets.symmetric(
                horizontal: inset, vertical: expandedStatus ? 0 : 5),
            child: Material(
              color: expandedStatus || inlineSession
                  ? Colors.transparent
                  : colors.surfaceContainerLowest,
              borderRadius: BorderRadius.circular(NetPilotRadii.card),
              child: Padding(
                padding: expandedStatus || inlineSession
                    ? EdgeInsets.zero
                    : const EdgeInsetsDirectional.only(start: 12, end: 5),
                child: Row(
                  children: [
                    Expanded(child: identity),
                    if (!initialHomeRead &&
                        t.isDesktop &&
                        hasProfile &&
                        proxySpace >= 62)
                      ConstrainedBox(
                        constraints: BoxConstraints(maxWidth: proxySpace),
                        child: const DesktopProxyQuickActions(),
                      ),
                    if (connectionAction case final action?) ...[
                      const SizedBox(width: 6),
                      action,
                    ],
                  ],
                ),
              ),
            ),
          );
    final toolbarRow = Padding(
      padding: EdgeInsets.symmetric(horizontal: inset - 13),
      child: Row(
        children: [
          Expanded(
              child: Padding(
            padding: EdgeInsetsDirectional.only(start: hasBack ? 0 : 13),
            child: brand,
          )),
          if (wide)
            SizedBox(
              width: navigationWidth,
              child: ExperienceNavigation(
                route: route,
                onSelected: onRouteSelected,
                inToolbar: true,
              ),
            ),
          if (wide) Expanded(child: tools) else tools,
        ],
      ),
    );
    // Share the whitespace below the wordmark with the status hit area.
    // The right-side tools and the stop action stay in separate rows, and
    // both left-side actions retain their own full 48 dp touch targets.
    final joinRows = liveAtlas &&
        !wide &&
        expandedStatus &&
        header != null &&
        media.textScaler.scale(1) <= 1.1;
    final barHeight = joinRows
        ? toolbarHeight + statusHeight - (width < 380 ? 15 : 12)
        : toolbarHeight;
    final toolbar = AppBar(
      key: const ValueKey('home-connection-ribbon'),
      toolbarHeight: barHeight,
      automaticallyImplyLeading: false,
      titleSpacing: 0,
      centerTitle: false,
      backgroundColor: background,
      shape: const Border(),
      title: joinRows
          ? SizedBox(
              height: barHeight,
              child: Stack(children: [
                Positioned(left: 0, right: 0, bottom: 0, child: header),
                Positioned(
                    left: 0,
                    right: 0,
                    top: 0,
                    height: toolbarHeight,
                    child: toolbarRow),
              ]),
            )
          : toolbarRow,
      flexibleSpace: DecoratedBox(
        decoration: BoxDecoration(
          gradient: liveAtlas || route != HomeRoute.home
              ? const LinearGradient(
                  begin: Alignment.topCenter,
                  end: Alignment.bottomCenter,
                  colors: [Color(0xfff9fcff), Color(0xfff6fbff), sky],
                  stops: [0, .45, 1],
                )
              : null,
        ),
        child: Align(
          alignment: Alignment.bottomCenter,
          child: ExperienceProgressSlot(
            busy: operation.busy && !initialHomeRead,
            label: t.operationInProgress,
          ),
        ),
      ),
      bottom: header == null || joinRows
          ? null
          : PreferredSize(
              preferredSize: Size.fromHeight(statusHeight),
              child: header,
            ),
    );
    // Keep status controls outside the page's scrollable viewport. Both
    // columns then share one clip boundary after a resize or scroll restore.
    Widget viewport(BuildContext context, BoxConstraints constraints) =>
        AtlasViewport(
          height: liveAtlas ? constraints.maxHeight : 0,
          child: ExperienceViewTransition(
            position: route.navigationOrder,
            child: page,
          ),
        );
    final workspace = SafeArea(
      child: LayoutBuilder(
          key: const ValueKey('home-workspace-body'),
          builder: (context, constraints) => Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (pendingTargetOperation != null) pendingTargetOperation!,
                  Expanded(child: LayoutBuilder(builder: viewport)),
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
                                                message: tunnelStatusNotice,
                                                isError: false),
                                            if (onRetryTunnelAuthority != null)
                                              Align(
                                                alignment:
                                                    Alignment.centerRight,
                                                child: TextButton.icon(
                                                  key: const Key(
                                                      'tunnel-read-warning-recheck'),
                                                  onPressed:
                                                      onRetryTunnelAuthority,
                                                  icon:
                                                      const Icon(Icons.refresh),
                                                  label: Text(t.recheckStatus),
                                                ),
                                              ),
                                          ],
                                        ),
                                      ),
                                    ),
                                  if (operation.error case final error?)
                                    HomeOperationFeedback(
                                        message: error,
                                        isError: true,
                                        onDismissError:
                                            onDismissOperationError),
                                  if (showAuthorityNotice)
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
                                                TunnelAuthoritySyncState.failed,
                                          ),
                                          if (tunnelAuthorityState ==
                                                  TunnelAuthoritySyncState
                                                      .failed &&
                                              onRetryTunnelAuthority != null)
                                            Align(
                                              alignment: Alignment.centerRight,
                                              child: TextButton.icon(
                                                onPressed:
                                                    onRetryTunnelAuthority,
                                                icon: const Icon(Icons.refresh),
                                                label: Text(t.retry),
                                              ),
                                            ),
                                        ],
                                      ),
                                    ),
                                  if (operation.notice case final notice?)
                                    HomeOperationFeedback(message: notice),
                                ]),
                          ),
                        )
                      : const SizedBox.shrink()),
                ],
              )),
    );
    Widget shell = Scaffold(
      appBar: toolbar,
      backgroundColor: liveAtlas ? NetPilotTheme.canvas : null,
      body: AtlasWorkspaceBackdrop(
          enabled: route != HomeRoute.home, child: workspace),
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
          onRoute: (shortcut) {
            // Secondary shortcuts keep their origin for Back. Selecting a
            // primary tab instead resets the view to that workspace.
            if (shortcut.isSecondary) {
              (onOpenSection ?? onRouteSelected)(shortcut);
            } else {
              onRouteSelected(shortcut);
            }
          },
          onBack: hasBack ? onBack : null,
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
      {super.key,
      required this.message,
      this.isError = false,
      this.onDismissError});
  final ValueChanged<UiMessage>? onDismissError;
  final UiMessage message;
  final bool isError;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final label = message.text(t);
    final generic = isError &&
        message.kind == UiMessageKind.bridgeError &&
        label == t.operationFailedWithDiagnostics;
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
      child: Semantics(
        identifier: isError ? homeOperationErrorSemanticsIdentifier : null,
        container: isError,
        liveRegion: true,
        child: StatusBanner(
          message: generic
              ? (t.isZh
                  ? '操作未完成，请重试。'
                  : 'Could not complete the action. Try again.')
              : label,
          isError: isError,
          onDismiss: isError && onDismissError != null
              ? () => onDismissError!(message)
              : null,
        ),
      ),
    );
  }
}
