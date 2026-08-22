import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/connection_readiness.dart';
import '../widgets/tunnel_presentation.dart';
import 'experience_components.dart';

const connectionControlsSemanticsIdentifier = 'netpilot.connection.controls';
const connectionStatusRecheckSemanticsIdentifier =
    'netpilot.connection.recheck_status';

typedef ConnectionControlsBuilder = Widget Function(BuildContext context,
    {required bool localOperationInProgress, required bool compact});

/// Supplies live session controls to secondary surfaces opened by a workspace.
/// A modal captures this builder before leaving the originating route's subtree.
class ConnectionControlsScope extends InheritedWidget {
  const ConnectionControlsScope({
    super.key,
    required this.controlsBuilder,
    required super.child,
  });

  final ConnectionControlsBuilder controlsBuilder;

  static ConnectionControlsBuilder? maybeOf(BuildContext context) => context
      .dependOnInheritedWidgetOfExactType<ConnectionControlsScope>()
      ?.controlsBuilder;

  @override
  bool updateShouldNotify(ConnectionControlsScope oldWidget) =>
      controlsBuilder != oldWidget.controlsBuilder;
}

/// The connection dock shares its surface with the Home status controls.
class ConnectionDockSurface extends StatelessWidget {
  const ConnectionDockSurface({
    super.key,
    required this.child,
    this.hero = false,
    this.tone = ExperienceTone.neutral,
  });

  static const pageInset = EdgeInsets.fromLTRB(20, 6, 20, 2);
  static const narrowInset = EdgeInsets.fromLTRB(12, 6, 12, 2);

  final Widget child;
  final bool hero;
  final ExperienceTone tone;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final (surface, _) = tone.palette(colors);
    final background =
        tone == ExperienceTone.error || tone == ExperienceTone.caution
            ? Color.lerp(colors.surfaceContainerLowest, surface, .48)!
            : colors.surfaceContainerLowest;
    return Material(
      animationDuration: ExperienceMotion.transition(context),
      color: background,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(
            hero ? NetPilotRadii.hero : NetPilotRadii.control),
        side: BorderSide(color: colors.outlineVariant),
      ),
      clipBehavior: Clip.antiAlias,
      child: child,
    );
  }
}

ButtonStyle connectionDockActionStyle(BuildContext context,
    {required bool secondary}) {
  final colors = Theme.of(context).colorScheme;
  final disabled = colors.onSurfaceVariant.withValues(alpha: .65);
  return secondary
      ? OutlinedButton.styleFrom(
          foregroundColor: colors.onSurface,
          disabledForegroundColor: disabled,
          backgroundColor: colors.surfaceContainerLowest,
          side: BorderSide(color: colors.outlineVariant),
          shape: const StadiumBorder(),
        )
      : FilledButton.styleFrom(
          backgroundColor: colors.primary,
          foregroundColor: colors.onPrimary,
          disabledBackgroundColor: colors.surfaceContainerHigh,
          disabledForegroundColor: disabled,
        );
}

ExperienceTone connectionStateTone(
  VpnReadinessState readiness, {
  required bool preparing,
  required bool statusReadUnconfirmed,
}) {
  if (statusReadUnconfirmed || preparing) return ExperienceTone.caution;
  return switch (readiness) {
    VpnReadinessState.runningHealthy => ExperienceTone.positive,
    VpnReadinessState.runningUnhealthy ||
    VpnReadinessState.error =>
      ExperienceTone.error,
    VpnReadinessState.pending => ExperienceTone.caution,
    _ => ExperienceTone.neutral,
  };
}

/// Session readiness has the same visual meaning on the connection page,
/// secondary pages and dialogs. A running session with missing runtime
/// resources must not be presented as healthy.
class ConnectionStateIcon extends StatelessWidget {
  const ConnectionStateIcon({
    super.key,
    required this.readiness,
    this.preparing = false,
    this.statusReadUnconfirmed = false,
    this.size = 18,
    this.badgeSize,
  });

  final VpnReadinessState readiness;
  final bool preparing;
  final bool statusReadUnconfirmed;
  final double size;
  final double? badgeSize;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final tone = connectionStateTone(readiness,
        preparing: preparing, statusReadUnconfirmed: statusReadUnconfirmed);
    final (_, color) = tone.palette(colors);
    final icon = switch (tone) {
      ExperienceTone.positive => Icons.check_circle_outline,
      ExperienceTone.error => Icons.error_outline,
      ExperienceTone.caution => statusReadUnconfirmed
          ? Icons.help_outline_rounded
          : Icons.hourglass_top_rounded,
      _ => Icons.circle_outlined,
    };
    final glyph = Icon(icon, size: size, color: color);
    final dimension = badgeSize;
    if (dimension == null) return glyph;
    return SizedBox.square(
      dimension: dimension,
      child: AnimatedContainer(
        duration: ExperienceMotion.inspection(context),
        curve: ExperienceMotion.curve,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: color.withValues(alpha: .10),
          shape: BoxShape.circle,
        ),
        child: glyph,
      ),
    );
  }
}

/// Presents tunnel state and the independently cancellable local permission wait.
class ConnectionControlBar extends StatelessWidget {
  const ConnectionControlBar({
    super.key,
    this.semanticsIdentifier = connectionControlsSemanticsIdentifier,
    this.compact = false,
    required this.profile,
    required this.tunnelStatus,
    required this.busy,
    this.startInProgress = false,
    this.canCancelLocalTunnelStart = false,
    this.statusReadUnconfirmed = false,
    required this.stopInProgress,
    required this.failureResolutionInProgress,
    required this.onStartTunnel,
    required this.onRunSecondaryTunnelAction,
    this.onRecheckTunnelStatus,
  });

  final String semanticsIdentifier;
  final bool compact;
  final ProfileView? profile;
  final TunnelStatusView tunnelStatus;
  final bool busy;
  final bool startInProgress;
  final bool canCancelLocalTunnelStart;
  final bool statusReadUnconfirmed;
  final bool stopInProgress;
  final bool failureResolutionInProgress;
  final VoidCallback onStartTunnel;
  final VoidCallback onRunSecondaryTunnelAction;
  final VoidCallback? onRecheckTunnelStatus;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final action = TunnelActionState(
      status: tunnelStatus,
      hasProfile: profile != null,
      busy: busy,
      startInProgress: startInProgress,
      canCancelLocalTunnelStart: canCancelLocalTunnelStart,
      stopInProgress: stopInProgress,
      failureResolutionInProgress: failureResolutionInProgress,
    );
    final useSecondary = action.hasPreparingStart ||
        action.canCancelLocalTunnelStart ||
        action.isRunning ||
        action.isPending ||
        action.isStopping ||
        action.hasRetainedRecoveryOwner ||
        action.hasCorruptSession;
    final secondaryAvailable = useSecondary && action.canRunSecondaryAction;
    final dialog = _DialogConnectionControls.maybeOf(context);
    final recheck = onRecheckTunnelStatus != null &&
        dialog?.allowStatusRecheck != false &&
        !secondaryAvailable &&
        (statusReadUnconfirmed || action.stopAwaitingConfirmation);
    final outlined = recheck || useSecondary;
    // In a dialog, a disabled Connect action distracts from the current task.
    // Retain live cancellation, disconnection, recovery and preparation status.
    if (dialog != null && !outlined && !action.isPreparingStart) {
      return const SizedBox.shrink();
    }
    final stateLabel = connectionStatusLabel(t, tunnelStatus,
        preparing: action.isPreparingStart,
        stopInProgress: stopInProgress,
        statusReadUnconfirmed: statusReadUnconfirmed);
    final readiness =
        vpnReadiness(hasProfile: profile != null, tunnelStatus: tunnelStatus)
            .state;

    final fullActionLabel = recheck
        ? t.recheckStatus
        : useSecondary
            ? secondaryTunnelLabel(t, action)
            : startTunnelLabel(t, action);
    final onPressed = recheck
        ? onRecheckTunnelStatus
        : useSecondary
            ? (secondaryAvailable ? onRunSecondaryTunnelAction : null)
            : (!statusReadUnconfirmed && action.canStart
                ? onStartTunnel
                : null);

    // A non-opaque route may show the page underneath. Keep its layout and
    // live controller, while the top route owns visible and accessible controls.
    return Visibility(
      visible: ModalRoute.of(context)?.isCurrent ?? true,
      maintainSize: true,
      maintainState: true,
      maintainAnimation: true,
      child: Semantics(
        identifier: semanticsIdentifier,
        container: true,
        explicitChildNodes: true,
        child: LayoutBuilder(builder: (context, outer) {
          final textScale = MediaQuery.textScalerOf(context).scale(1);
          // Reserve room for modal content and full-size text on narrow
          // screens. The status label and independent action take priority
          // over the decorative badge in this layout.
          final tightDock = compact &&
              textScale > 1.3 &&
              (outer.maxWidth < 420 ||
                  MediaQuery.viewInsetsOf(context).bottom > 0);
          return Padding(
            padding: tightDock
                ? const EdgeInsets.fromLTRB(6, 4, 6, 2)
                : outer.maxWidth < 360
                    ? ConnectionDockSurface.narrowInset
                    : ConnectionDockSurface.pageInset,
            child: ConnectionDockSurface(
              tone: connectionStateTone(readiness,
                  preparing: action.isPreparingStart,
                  statusReadUnconfirmed: statusReadUnconfirmed),
              child: Padding(
                padding: EdgeInsets.symmetric(
                    horizontal: tightDock ? 6 : 12, vertical: 4),
                child: LayoutBuilder(builder: (context, constraints) {
                  final shortLabels =
                      constraints.maxWidth < 280 || textScale > 1.3;
                  final shortActionLabel = recheck
                      ? (t.isZh ? '检查状态' : 'Check status')
                      : useSecondary
                          ? switch (action.secondaryButtonKind) {
                              TunnelSecondaryButtonKind.cancelStart => t.cancel,
                              TunnelSecondaryButtonKind.recheckStatus =>
                                context.appLanguage == AppLanguage.zh
                                    ? '检查状态'
                                    : 'Check status',
                              TunnelSecondaryButtonKind.recoverSession =>
                                context.appLanguage == AppLanguage.zh
                                    ? '恢复会话'
                                    : 'Recover',
                              TunnelSecondaryButtonKind.stopRecovery =>
                                t.stopAndRecoverTunnel,
                              TunnelSecondaryButtonKind.stop =>
                                context.appLanguage == AppLanguage.zh
                                    ? t.disconnect
                                    : t.stop,
                            }
                          : action.startButtonKind ==
                                  TunnelStartButtonKind.profileRequired
                              ? t.connect
                              : fullActionLabel;
                  final actionLabel = shortLabels ||
                          (!outlined &&
                              action.startButtonKind ==
                                  TunnelStartButtonKind.profileRequired)
                      ? shortActionLabel
                      : fullActionLabel;
                  final fullStatusLabel = stateLabel;
                  final statusLabel = tightDock && statusReadUnconfirmed
                      ? (t.isZh ? '待确认' : 'Unknown')
                      : shortLabels &&
                              action.isRunning &&
                              stateLabel == t.connectionRunning
                          ? t.running
                          : fullStatusLabel;
                  final textTheme = Theme.of(context).textTheme;
                  final statusStyle = (compact || shortLabels
                          ? textTheme.labelMedium
                          : textTheme.titleMedium)
                      ?.copyWith(
                    color: tightDock && statusReadUnconfirmed
                        ? ExperienceColors.caution
                        : NetPilotTheme.graphInk,
                  );
                  final status = Semantics(
                    identifier: 'netpilot.connection.status',
                    label: fullStatusLabel,
                    excludeSemantics: true,
                    child: Row(children: [
                      if (!tightDock) ...[
                        ConnectionStateIcon(
                          readiness: readiness,
                          preparing: action.isPreparingStart,
                          statusReadUnconfirmed: statusReadUnconfirmed,
                          badgeSize: 28,
                          size: 20,
                        ),
                        const SizedBox(width: 8),
                      ],
                      Expanded(
                          child: Text(
                        statusLabel,
                        maxLines: tightDock ? 2 : null,
                        overflow: tightDock ? TextOverflow.ellipsis : null,
                        style: statusStyle,
                      )),
                    ]),
                  );
                  final buttonPadding = tightDock ? 4.0 : 14.0;
                  final buttonStyle =
                      connectionDockActionStyle(context, secondary: outlined)
                          .merge(ButtonStyle(
                    minimumSize: const WidgetStatePropertyAll(
                        Size(64, NetPilotLayout.minimumTouchTarget)),
                    padding: WidgetStatePropertyAll(EdgeInsets.symmetric(
                        horizontal: buttonPadding, vertical: 10)),
                    textStyle: WidgetStatePropertyAll(textTheme.labelLarge),
                  ));
                  final buttonChild = ExcludeSemantics(
                      child: Text(actionLabel, textAlign: TextAlign.center));
                  final button = Tooltip(
                    message: fullActionLabel,
                    excludeFromSemantics: true,
                    child: Semantics(
                      identifier: recheck
                          ? connectionStatusRecheckSemanticsIdentifier
                          : useSecondary
                              ? tunnelStopSemanticsIdentifier
                              : tunnelStartSemanticsIdentifier,
                      label: fullActionLabel,
                      button: true,
                      enabled: onPressed != null,
                      onTap: onPressed,
                      excludeSemantics: true,
                      child: outlined
                          ? OutlinedButton(
                              style: buttonStyle,
                              onPressed: onPressed,
                              child: buttonChild)
                          : FilledButton(
                              style: buttonStyle,
                              onPressed: onPressed,
                              child: buttonChild),
                    ),
                  );
                  final gap = tightDock ? 8.0 : 12.0;
                  final buttonMaxWidth = constraints.maxWidth * .6;
                  // Grow the status to full width only when its actual label
                  // cannot fit beside the action. A compact modal reserves
                  // height for its form and keeps a bounded status label.
                  var stack = constraints.maxWidth < 220;
                  if (!stack && !tightDock && textScale > 1.3) {
                    final direction = Directionality.of(context);
                    final scaler = MediaQuery.textScalerOf(context);
                    final buttonWidth = (TextPainter.computeWidth(
                              text: TextSpan(
                                  text: actionLabel,
                                  style: textTheme.labelLarge),
                              textDirection: direction,
                              textScaler: scaler,
                            ) +
                            2 * buttonPadding)
                        .clamp(64.0, buttonMaxWidth);
                    final statusWidth =
                        constraints.maxWidth - buttonWidth - gap - 36;
                    final measure = TextPainter(
                      text: TextSpan(text: statusLabel, style: statusStyle),
                      textDirection: direction,
                      textScaler: scaler,
                      maxLines: 2,
                    )..layout(maxWidth: statusWidth > 0 ? statusWidth : 0);
                    stack = measure.didExceedMaxLines;
                    measure.dispose();
                  }
                  if (stack) {
                    return Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        status,
                        const SizedBox(height: 6),
                        Align(
                            alignment: AlignmentDirectional.centerEnd,
                            child: button)
                      ],
                    );
                  }
                  return Row(children: [
                    Expanded(child: status),
                    SizedBox(width: gap),
                    ConstrainedBox(
                      constraints: BoxConstraints(maxWidth: buttonMaxWidth),
                      child: button,
                    ),
                  ]);
                }),
              ),
            ),
          );
        }),
      ),
    );
  }
}

/// Keeps the connection escape action outside a page's scrolling form.
class ConnectionPageBody extends StatelessWidget {
  const ConnectionPageBody(
      {super.key,
      required this.child,
      this.controlsBuilder,
      required this.localOperationInProgress});
  final Widget child;
  final ConnectionControlsBuilder? controlsBuilder;
  final bool localOperationInProgress;

  @override
  Widget build(BuildContext context) {
    final builder = controlsBuilder;
    if (builder == null) return child;
    return LayoutBuilder(
        builder: (context, constraints) => Column(children: [
              ConstrainedBox(
                  constraints: const BoxConstraints(
                      maxWidth: NetPilotLayout.maximumContentWidth),
                  child: builder(context,
                      localOperationInProgress: localOperationInProgress,
                      compact: constraints.maxHeight < 500)),
              Expanded(child: child),
            ]));
  }
}

/// Dialogs retain their result and pending command. The connection control is a
/// sibling of the dialog so modal barriers cannot hide the safety action.
Widget connectionAwareDialog(BuildContext context,
    {required Widget child, ConnectionControlsBuilder? controlsBuilder}) {
  if (controlsBuilder == null) return child;
  return SafeArea(
      child: Padding(
    padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
    child: Column(children: [
      ConstrainedBox(
          constraints: const BoxConstraints(
              maxWidth: NetPilotLayout.maximumContentWidth),
          child: _DialogConnectionControls(
              child: Builder(
                  builder: (context) => controlsBuilder(context,
                      localOperationInProgress: true, compact: true)))),
      Expanded(
          child: MediaQuery.removeViewInsets(
              context: context,
              removeBottom: true,
              child: LayoutBuilder(builder: (context, constraints) {
                // At large text sizes or with the keyboard open, actions must remain
                // reachable too. Scroll the whole dialog rather than collapse its body.
                final compact = constraints.maxHeight < 400 ||
                    MediaQuery.textScalerOf(context).scale(1) > 1.3;
                return compact ? SingleChildScrollView(child: child) : child;
              }))),
    ]),
  ));
}

/// Keeps cancellation, disconnection and recovery outside a sheet's scroll area.
/// Inactive sheets retain their original size and omit an unavailable Connect.
Widget connectionAwareBottomSheet(BuildContext context,
    {required Widget child,
    ConnectionControlsBuilder? controlsBuilder,
    bool allowStatusRecheck = true}) {
  if (controlsBuilder == null) return child;
  return ConnectionControlsScope(
    controlsBuilder: controlsBuilder,
    child: SafeArea(
      top: false,
      child: Padding(
        padding:
            EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ConstrainedBox(
              constraints: const BoxConstraints(
                  maxWidth: NetPilotLayout.maximumContentWidth),
              child: _DialogConnectionControls(
                allowStatusRecheck: allowStatusRecheck,
                child: Builder(
                  builder: (context) => controlsBuilder(context,
                      localOperationInProgress: true, compact: true),
                ),
              ),
            ),
            Flexible(child: child),
          ],
        ),
      ),
    ),
  );
}

/// Only dialog controls omit the inactive connection strip. Page controls keep
/// their existing layout while covered, and reappear when the user returns.
class _DialogConnectionControls extends InheritedWidget {
  const _DialogConnectionControls(
      {required super.child, this.allowStatusRecheck = true});

  final bool allowStatusRecheck;

  static _DialogConnectionControls? maybeOf(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<_DialogConnectionControls>();

  @override
  bool updateShouldNotify(_DialogConnectionControls oldWidget) =>
      oldWidget.allowStatusRecheck != allowStatusRecheck;
}
