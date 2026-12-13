import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../diagnostics/connection_readiness.dart';
import '../widgets/tunnel_presentation.dart';
import 'experience_components.dart';
import 'relief_background.dart';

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

  static const pageInset = EdgeInsets.fromLTRB(12, 4, 12, 2);
  static const narrowInset = EdgeInsets.fromLTRB(8, 4, 8, 2);

  final Widget child;
  final bool hero;
  final ExperienceTone tone;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final radius = BorderRadius.circular(hero ? NetPilotRadii.hero : 10);
    final borderColor = switch (tone) {
      ExperienceTone.caution =>
        Color.lerp(NetPilotTheme.hairline, NetPilotTheme.cautionBorder, .6)!,
      ExperienceTone.error =>
        Color.lerp(NetPilotTheme.hairline, NetPilotTheme.problemBorder, .65)!,
      _ => NetPilotTheme.hairline,
    };
    return AnimatedContainer(
      duration: ExperienceMotion.inspection(context),
      curve: ExperienceMotion.curve,
      decoration: BoxDecoration(
        borderRadius: radius,
        boxShadow: [
          BoxShadow(
            color: colors.shadow.withValues(alpha: hero ? .045 : .025),
            blurRadius: hero ? 12 : 8,
            offset: Offset(0, hero ? 3 : 2),
          ),
        ],
      ),
      child: Material(
        animationDuration: ExperienceMotion.transition(context),
        color: _DialogConnectionControls.maybeOf(context) == null
            ? Colors.white
            : NetPilotTheme.fieldSurface,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: radius,
          side: BorderSide(color: borderColor),
        ),
        clipBehavior: Clip.antiAlias,
        child: child,
      ),
    );
  }
}

ButtonStyle connectionDockActionStyle(BuildContext context,
    {required bool secondary}) {
  final colors = Theme.of(context).colorScheme;
  final shape = RoundedRectangleBorder(
    borderRadius: BorderRadius.circular(NetPilotRadii.control),
  );
  final style = secondary
      ? OutlinedButton.styleFrom(
          backgroundColor: NetPilotTheme.obsidian,
          foregroundColor: Colors.white,
          disabledBackgroundColor: colors.surfaceContainerHigh,
          disabledForegroundColor: NetPilotTheme.graphMuted,
          side: BorderSide.none,
          elevation: 1,
          shadowColor: NetPilotTheme.obsidian.withValues(alpha: .24),
          shape: shape,
        )
      : FilledButton.styleFrom(
          backgroundColor: NetPilotTheme.brand,
          foregroundColor: Colors.white,
          disabledBackgroundColor: colors.surfaceContainerHigh,
          disabledForegroundColor: NetPilotTheme.graphMuted,
          elevation: 1,
          shadowColor: NetPilotTheme.brand.withValues(alpha: .24),
          shape: shape,
        );
  return style.copyWith(
    minimumSize: const WidgetStatePropertyAll(Size(56, 36)),
    padding: const WidgetStatePropertyAll(
      EdgeInsets.symmetric(horizontal: 12, vertical: 5),
    ),
    tapTargetSize: MaterialTapTargetSize.padded,
    visualDensity: VisualDensity.standard,
    textStyle: WidgetStatePropertyAll(Theme.of(context).textTheme.labelLarge),
  );
}

ButtonStyle _headerActionStyle(BuildContext context,
    {required bool secondary, required bool compact}) {
  final colors = Theme.of(context).colorScheme;
  final narrow = compact ||
      MediaQuery.sizeOf(context).width < 340 ||
      NetPilotLayout.compactControlsOf(MediaQuery.sizeOf(context));
  final height = narrow ? 36.0 : 42.0;
  final base = secondary
      ? OutlinedButton.styleFrom(
          backgroundColor:
              compact ? colors.primaryContainer : colors.surfaceContainerLowest,
          foregroundColor:
              compact ? NetPilotTheme.navigation : colors.onSurface,
          side: BorderSide.none,
        )
      : FilledButton.styleFrom(
          backgroundColor: colors.primary, foregroundColor: colors.onPrimary);
  return base.copyWith(
    shape: const WidgetStatePropertyAll(StadiumBorder()),
    minimumSize: WidgetStatePropertyAll(Size(48, height)),
    maximumSize: WidgetStatePropertyAll(Size(double.infinity, height)),
    padding: WidgetStatePropertyAll(
        EdgeInsets.symmetric(horizontal: narrow ? 13 : 18, vertical: 5)),
    tapTargetSize: MaterialTapTargetSize.padded,
    visualDensity: VisualDensity.standard,
    elevation: WidgetStatePropertyAll(compact ? 0 : 3),
    shadowColor: const WidgetStatePropertyAll(Color(0x3821508a)),
    textStyle:
        WidgetStatePropertyAll(Theme.of(context).textTheme.labelLarge?.copyWith(
              fontSize: narrow ? 13 : 14,
              height: 1,
              fontWeight: FontWeight.w700,
            )),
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
    final (surface, color) = tone.palette(colors);
    final icon = switch (tone) {
      ExperienceTone.positive => Icons.check_circle_rounded,
      ExperienceTone.error => Icons.error_rounded,
      ExperienceTone.caution => statusReadUnconfirmed
          ? Icons.help_outline_rounded
          : Icons.hourglass_top_rounded,
      _ => Icons.power_settings_new_rounded,
    };
    final duration = ExperienceMotion.inspection(context);
    final rawGlyph = Icon(
      icon,
      key: ValueKey((tone, statusReadUnconfirmed)),
      size: tone == ExperienceTone.neutral ? size * .92 : size,
      color: color,
    );
    final glyph = duration == Duration.zero
        ? rawGlyph
        : AnimatedSwitcher(
            duration: duration,
            switchInCurve: ExperienceMotion.springCurve,
            switchOutCurve: ExperienceMotion.curve,
            transitionBuilder: (child, animation) => ScaleTransition(
              scale: Tween<double>(begin: .78, end: 1.0).animate(animation),
              child: FadeTransition(opacity: animation, child: child),
            ),
            child: rawGlyph,
          );
    final dimension = badgeSize;
    if (dimension == null) return glyph;
    return SizedBox.square(
      dimension: dimension,
      child: AnimatedContainer(
        duration: duration,
        curve: ExperienceMotion.curve,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: tone == ExperienceTone.neutral
              ? colors.surfaceContainer
              : surface,
          shape: BoxShape.circle,
          border: Border.all(
            color: tone.border(colors),
            width: tone == ExperienceTone.positive ? 1.3 : 1.0,
          ),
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
    this.actionOnly = false,
    this.allowStart = true,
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
  final bool actionOnly;
  final bool allowStart;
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
    final readiness = vpnReadiness(
            desktopHost: t.isDesktop,
            hasProfile: profile != null,
            tunnelStatus: tunnelStatus)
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
            : (allowStart && !statusReadUnconfirmed && action.canStart
                ? onStartTunnel
                : null);

    final actionIdentifier = recheck
        ? connectionStatusRecheckSemanticsIdentifier
        : useSecondary
            ? tunnelStopSemanticsIdentifier
            : tunnelStartSemanticsIdentifier;
    Widget actionButton(String label, ButtonStyle style) {
      final text = Text(
        label,
        textAlign: TextAlign.center,
        maxLines: actionOnly ? 1 : null,
        overflow: actionOnly ? TextOverflow.ellipsis : null,
      );
      final showPower = actionOnly &&
          (label == t.disconnect || label == t.connect) &&
          MediaQuery.textScalerOf(context).scale(1) <= 1.1 &&
          (t.isZh || MediaQuery.sizeOf(context).width >= 360);
      final child = ExcludeSemantics(
        child: showPower
            ? Row(mainAxisSize: MainAxisSize.min, children: [
                Icon(Icons.power_settings_new_rounded,
                    size: NetPilotLayout.compactControlsOf(
                            MediaQuery.sizeOf(context))
                        ? 18
                        : 21,
                    color: outlined && onPressed != null
                        ? NetPilotTheme.brand
                        : null),
                const SizedBox(width: 7),
                Flexible(child: text),
              ])
            : text,
      );
      return Tooltip(
        message: fullActionLabel,
        excludeFromSemantics: true,
        child: Semantics(
          identifier: actionIdentifier,
          label: fullActionLabel,
          button: true,
          enabled: onPressed != null,
          onTap: onPressed,
          excludeSemantics: true,
          child: ExperienceTactile(
            enabled: onPressed != null,
            child: outlined
                ? OutlinedButton(
                    style: style, onPressed: onPressed, child: child)
                : FilledButton(
                    style: style, onPressed: onPressed, child: child),
          ),
        ),
      );
    }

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
        child: actionOnly
            ? (profile == null && !outlined
                ? const SizedBox.shrink()
                : ConstrainedBox(
                    constraints: BoxConstraints(
                      maxWidth: (MediaQuery.sizeOf(context).width * .39)
                          .clamp(80, 176)
                          .toDouble(),
                    ),
                    child: LayoutBuilder(
                      builder: (context, box) => Center(
                        widthFactor: 1,
                        child: actionButton(
                          fullActionLabel,
                          _headerActionStyle(context,
                              secondary: outlined,
                              compact: compact ||
                                  box.maxHeight <
                                      NetPilotLayout.sessionHeaderHeight),
                        ),
                      ),
                    ),
                  ))
            : LayoutBuilder(builder: (context, outer) {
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
                          horizontal: tightDock ? 6 : 10, vertical: 1),
                      child: LayoutBuilder(builder: (context, constraints) {
                        final shortLabels =
                            constraints.maxWidth < 280 || textScale > 1.3;
                        final shortActionLabel = recheck
                            ? (t.isZh ? '检查状态' : 'Check status')
                            : useSecondary
                                ? switch (action.secondaryButtonKind) {
                                    TunnelSecondaryButtonKind.cancelStart =>
                                      t.cancel,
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
                                : textTheme.titleSmall)
                            ?.copyWith(
                          fontWeight: FontWeight.w600,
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
                                badgeSize: 24,
                                size: 14,
                              ),
                              const SizedBox(width: 8),
                            ],
                            Expanded(
                                child: ExperienceValueTransition(
                                    child: Text(
                              statusLabel,
                              key: ValueKey(statusLabel),
                              maxLines: tightDock ? 2 : null,
                              overflow:
                                  tightDock ? TextOverflow.ellipsis : null,
                              style: statusStyle,
                            ))),
                          ]),
                        );
                        final buttonPadding = tightDock ? 5.0 : 12.0;
                        final buttonStyle = connectionDockActionStyle(context,
                                secondary: outlined)
                            .copyWith(
                          padding: WidgetStatePropertyAll(EdgeInsets.symmetric(
                              horizontal: buttonPadding, vertical: 5)),
                        );
                        final button = actionButton(actionLabel, buttonStyle);
                        final gap = tightDock ? 6.0 : 10.0;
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
                              .clamp(56.0, buttonMaxWidth);
                          final statusWidth =
                              constraints.maxWidth - buttonWidth - gap - 32;
                          final measure = TextPainter(
                            text:
                                TextSpan(text: statusLabel, style: statusStyle),
                            textDirection: direction,
                            textScaler: scaler,
                            maxLines: 2,
                          )..layout(
                              maxWidth: statusWidth > 0 ? statusWidth : 0);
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
                            constraints:
                                BoxConstraints(maxWidth: buttonMaxWidth),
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

/// Anchors a page action and the live session controls to the same surface.
class ConnectionActionDock extends StatelessWidget {
  const ConnectionActionDock({
    super.key,
    required this.controls,
    this.action,
    this.keyboardInset = 0,
    this.contentWidth = maxWidth,
  });

  static const maxWidth = 760.0;

  final Widget controls;
  final Widget? action;
  final double keyboardInset;
  final double contentWidth;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: EdgeInsets.only(bottom: keyboardInset),
      child: DecoratedBox(
        decoration: const BoxDecoration(
          color: Colors.white,
          border: Border(top: BorderSide(color: NetPilotTheme.hairline)),
        ),
        child: SafeArea(
          top: false,
          child: Align(
            alignment: Alignment.center,
            heightFactor: 1,
            child: ConstrainedBox(
              constraints: BoxConstraints(maxWidth: contentWidth),
              child: LayoutBuilder(builder: (context, constraints) {
                final button = action;
                if (button == null) return controls;
                final sideBySide = constraints.maxWidth >= 570 &&
                    MediaQuery.textScalerOf(context).scale(1) <= 1.3;
                final actionPadding = Padding(
                  padding: EdgeInsets.fromLTRB(sideBySide ? 0 : 12, 5, 12, 5),
                  child: button,
                );
                return sideBySide
                    ? Row(children: [
                        Expanded(child: controls),
                        SizedBox(width: 246, child: actionPadding),
                      ])
                    : Column(
                        mainAxisSize: MainAxisSize.min,
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [actionPadding, controls],
                      );
              }),
            ),
          ),
        ),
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
      this.compact = false,
      required this.localOperationInProgress});
  final Widget child;
  final ConnectionControlsBuilder? controlsBuilder;
  final bool localOperationInProgress;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final builder = controlsBuilder;
    if (builder == null) return child;
    return AtlasWorkspaceBackdrop(
        child: LayoutBuilder(
            builder: (context, constraints) => Column(children: [
                  ConstrainedBox(
                      constraints: const BoxConstraints(
                          maxWidth: NetPilotLayout.maximumContentWidth),
                      child: builder(context,
                          localOperationInProgress: localOperationInProgress,
                          compact: compact || constraints.maxHeight < 500)),
                  Expanded(child: child),
                ])));
  }
}

/// Dialogs retain their result and pending command. The connection control is a
/// sibling of the dialog so modal barriers cannot hide the safety action.
Widget connectionAwareDialog(BuildContext context,
    {required Widget child,
    ConnectionControlsBuilder? controlsBuilder,
    bool scrollableContent = false}) {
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
                // Dialogs with an internal scroll area keep actions in this bounded slot.
                // The fallback scroll also exposes actions on short screens.
                final compact = constraints.maxHeight < 400 ||
                    MediaQuery.textScalerOf(context).scale(1) > 1.3;
                return compact && !scrollableContent
                    ? SingleChildScrollView(child: child)
                    : child;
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
