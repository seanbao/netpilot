import 'dart:async';

import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_route.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../design/experience_strings.dart';
import '../diagnostics/connection_readiness.dart';
import '../profile/profile_name_presentation.dart';
import '../widgets/tunnel_presentation.dart';
import 'home_controller.dart';
import 'home_dialogs.dart';

/// Reads the current controls state even while another route owns a pending
/// profile operation or a system activity is returning.
class HomeConnectionControls extends StatelessWidget {
  const HomeConnectionControls(
      {super.key,
      required this.controller,
      this.localOperationInProgress = false,
      this.compact = false,
      this.actionOnly = false});
  final HomeController controller;
  final bool localOperationInProgress;
  final bool compact;
  final bool actionOnly;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
      listenable: controller.presentationChanges,
      builder: (context, _) {
        final state = controller.state;
        if (state.initialTunnelRead) {
          return actionOnly
              ? const SizedBox.shrink()
              : const _CheckingTunnelStatus();
        }
        final dialogs = HomeDialogs(context);
        return ConnectionControlBar(
          compact: compact,
          actionOnly: actionOnly,
          allowStart: !actionOnly || state.workspace.runtimeConfig != null,
          profile: state.workspace.profile,
          tunnelStatus: state.tunnelStatus,
          busy: localOperationInProgress ||
              state.operation.busy ||
              state.tunnelMutationBlocked,
          startInProgress: state.tunnelStartInProgress,
          canCancelLocalTunnelStart: state.canCancelLocalTunnelStart,
          statusReadUnconfirmed: state.tunnelStatusUnconfirmed,
          stopInProgress: state.tunnelStopInProgress,
          failureResolutionInProgress: state.tunnelFailureResolutionInProgress,
          onStartTunnel: () => controller.startTunnel(
              tabIndexAfterStart: state.route.index,
              confirmRecovery: dialogs.confirmTunnelRecovery),
          onRunSecondaryTunnelAction: () => controller.runTunnelSecondaryAction(
              confirmRecovery: dialogs.confirmTunnelRecovery,
              confirmStopRecovery: dialogs.confirmStopTunnelRecovery),
          onRecheckTunnelStatus: () =>
              controller.syncTunnelStatus(ensureFreshAfterActive: true),
        );
      });
}

class _CheckingTunnelStatus extends StatelessWidget {
  const _CheckingTunnelStatus();
  @override
  Widget build(BuildContext context) {
    final label = context.t.initialTunnelStatus;
    return Semantics(
      liveRegion: true,
      identifier: 'netpilot.connection.reading',
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (MediaQuery.disableAnimationsOf(context))
            const Icon(Icons.sync_rounded, size: 16, color: NetPilotTheme.brand)
          else
            const SizedBox.square(
              dimension: 14,
              child: CircularProgressIndicator(
                  strokeWidth: 2, color: NetPilotTheme.brand),
            ),
          const SizedBox(width: 10),
          Flexible(
              child: Text(label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: Theme.of(context).textTheme.labelLarge)),
        ],
      ),
    );
  }
}

class HomeConnectionIdentity extends StatelessWidget {
  const HomeConnectionIdentity({
    super.key,
    required this.controller,
    required this.onShowEvidence,
  });

  final HomeController controller;
  final VoidCallback onShowEvidence;

  @override
  Widget build(BuildContext context) {
    final state = controller.state;
    if (state.initialTunnelRead) return const _CheckingTunnelStatus();
    final t = context.t;
    final theme = Theme.of(context);
    final profile = state.workspace.profile;
    final lifecycle = state.tunnelStatus.lifecycle;
    final busy = state.operation.busy || state.profileEditor.hasUnsavedChanges;
    final action = TunnelActionState(
      status: state.tunnelStatus,
      hasProfile: profile != null,
      busy: busy,
      startInProgress: state.tunnelStartInProgress,
      canCancelLocalTunnelStart: state.canCancelLocalTunnelStart,
      stopInProgress: state.tunnelStopInProgress,
      failureResolutionInProgress: state.tunnelFailureResolutionInProgress,
    );
    final status = connectionStatusLabel(t, state.tunnelStatus,
        preparing: action.isPreparingStart,
        stopInProgress: state.tunnelStopInProgress,
        statusReadUnconfirmed: state.tunnelStatusUnconfirmed);
    final readiness = vpnReadiness(
            desktopHost: t.isDesktop,
            hasProfile: profile != null,
            tunnelStatus: state.tunnelStatus)
        .state;
    final tone = !t.isDesktop &&
            !state.tunnelStatusUnconfirmed &&
            !action.isPreparingStart &&
            !state.tunnelStopInProgress &&
            state.tunnelStatus.lastStartNetworkIssue != null
        ? ExperienceTone.caution
        : connectionStateTone(readiness,
            preparing: action.isPreparingStart,
            statusReadUnconfirmed: state.tunnelStatusUnconfirmed);
    final dotColor = switch (tone) {
      ExperienceTone.positive => const Color(0xff07b586),
      ExperienceTone.caution => NetPilotTheme.cautionBright,
      ExperienceTone.error => NetPilotTheme.problemBright,
      _ => const Color(0xff8596a9),
    };
    final available = state.workspace.profiles.where((entry) => !entry.active);
    final name =
        profile == null ? null : profilePresentationName(profile.sourceName);
    final compact =
        NetPilotLayout.compactControlsOf(MediaQuery.sizeOf(context));
    final metadata = theme.textTheme.bodyMedium?.copyWith(
      color: NetPilotTheme.graphMuted,
      fontSize: compact ? 12 : 13,
      fontWeight: compact ? FontWeight.w500 : FontWeight.w600,
    );
    final showElapsed = tone == ExperienceTone.positive &&
        profile != null &&
        lifecycle.profileId == profile.id &&
        lifecycle.sessionCursor != null;
    // Home receives Host samples alongside live traffic. Other tabs do not
    // read traffic, so advance only the visible label between accepted reads.
    Widget elapsed({required bool expanded}) => ListenableBuilder(
          listenable: controller,
          builder: (context, _) {
            final current = controller.state;
            final status = current.tunnelStatus;
            final ms = status.runtime.activeElapsedMs;
            if (current.tunnelStatusUnconfirmed ||
                status.lifecycle.state != TunnelLifecycleStateView.running ||
                status.lifecycle.session != lifecycle.session ||
                status.lifecycle.profileId != current.profile?.id ||
                ms == null ||
                ms < 0) {
              return const SizedBox.shrink();
            }
            final advance = current.route != HomeRoute.home &&
                current.lifecycleState == 'resumed' &&
                TickerMode.valuesOf(context).enabled;
            return Row(mainAxisSize: MainAxisSize.min, children: [
              if (!expanded) const SizedBox(width: 10),
              _SessionDuration(
                  key: ValueKey(advance),
                  elapsed: Duration(milliseconds: ms),
                  sampleAge: advance ? controller.tunnelSampleAge : null,
                  style: metadata?.copyWith(
                    fontWeight: FontWeight.w700,
                    letterSpacing: .25,
                    fontFeatures: const [FontFeature.tabularFigures()],
                  )),
              if (expanded) ...[
                const SizedBox(width: 10),
                Container(
                    width: 1, height: 12, color: NetPilotTheme.graphBorder),
                const SizedBox(width: 10),
              ],
            ]);
          },
        );
    return LayoutBuilder(builder: (context, constraints) {
      final expanded =
          constraints.maxHeight >= NetPilotLayout.sessionHeaderHeight &&
              name != null;
      final wide = MediaQuery.sizeOf(context).width >=
          NetPilotLayout.navigationRailMinWidth;
      final largeText = MediaQuery.textScalerOf(context).scale(1) > 1.3;
      final inline = !expanded &&
          wide &&
          !largeText &&
          state.route == HomeRoute.home &&
          name != null &&
          constraints.maxWidth >= 380;
      final statusContents = Semantics(
        identifier: 'netpilot.connection.status',
        label: status,
        excludeSemantics: true,
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Padding(
              padding: const EdgeInsetsDirectional.only(start: 4, end: 14),
              child: AnimatedContainer(
                curve: ExperienceMotion.curve,
                duration: ExperienceMotion.transition(context),
                width: expanded && !compact ? 10 : 8,
                height: expanded && !compact ? 10 : 8,
                decoration: BoxDecoration(
                  color: dotColor,
                  shape: BoxShape.circle,
                  boxShadow: [
                    BoxShadow(
                        color: dotColor.withValues(alpha: .14),
                        spreadRadius: expanded ? 5 : 4),
                    if (expanded)
                      BoxShadow(
                          color: dotColor.withValues(alpha: .20),
                          blurRadius: 13),
                  ],
                ),
              ),
            ),
            Flexible(
              child: _StatusLabel(
                status: status,
                inline: inline,
                expanded: expanded,
                error: tone == ExperienceTone.error,
              ),
            ),
            if (!expanded &&
                showElapsed &&
                constraints.maxWidth >= (t.isZh ? 205 : 300) &&
                !largeText)
              elapsed(expanded: false),
            if (expanded) const SizedBox(width: 4),
            if (!largeText)
              const Icon(Icons.chevron_right_rounded,
                  size: 19, color: NetPilotTheme.graphMuted),
          ],
        ),
      );
      final details = Semantics(
        identifier: 'netpilot.home.status.explain',
        button: true,
        label: t.openStatusDetails,
        child: Tooltip(
          message: t.openStatusDetails,
          excludeFromSemantics: true,
          child: InkWell(
            onTap: onShowEvidence,
            borderRadius: BorderRadius.circular(NetPilotRadii.control),
            child: Container(
              alignment: inline
                  ? null
                  : expanded
                      ? AlignmentDirectional.bottomStart
                      : AlignmentDirectional.centerStart,
              constraints: const BoxConstraints(minHeight: 48),
              child: statusContents,
            ),
          ),
        ),
      );
      if (name == null ||
          (!expanded &&
              (!wide ||
                  largeText ||
                  constraints.maxWidth < 380 ||
                  state.route == HomeRoute.advancedProfiles))) {
        return details;
      }
      final canSwitch = state.route != HomeRoute.advancedProfiles &&
          available.isNotEmpty &&
          !busy &&
          !state.tunnelMutationBlocked &&
          (lifecycle.state == TunnelLifecycleStateView.stopped ||
              lifecycle.state == TunnelLifecycleStateView.running);
      final configuration = ConstrainedBox(
          constraints:
              const BoxConstraints(minWidth: NetPilotLayout.minimumTouchTarget),
          child: Align(
            alignment: expanded
                ? AlignmentDirectional.topStart
                : AlignmentDirectional.centerStart,
            widthFactor: 1,
            child: Padding(
              padding: EdgeInsets.only(
                  top: expanded
                      ? (compact
                          ? 6
                          : wide
                              ? 8
                              : 10)
                      : 0),
              child: Row(mainAxisSize: MainAxisSize.min, children: [
                if (expanded && showElapsed && constraints.maxWidth >= 165)
                  elapsed(expanded: true),
                Flexible(
                  child: Text(name,
                      style: metadata,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis),
                ),
                const Icon(Icons.expand_more_rounded,
                    size: 16, color: NetPilotTheme.graphMuted),
              ]),
            ),
          ));
      final profileControl = canSwitch
          ? PopupMenuButton<ProfileSummaryView>(
              tooltip: t.switchProfile,
              itemBuilder: (context) {
                final subtitles =
                    profileMenuSubtitles(state.workspace.profiles);
                return [
                  for (final entry in available)
                    PopupMenuItem(
                      value: entry,
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(profilePresentationName(entry.sourceName)),
                          if (subtitles[entry.id] case final subtitle?)
                            Text(subtitle, style: theme.textTheme.bodySmall),
                        ],
                      ),
                    ),
                  PopupMenuItem(
                    onTap: () => controller
                        .selectDestination(HomeRoute.advancedProfiles),
                    child: Text(t.profilesWorkspace),
                  ),
                ];
              },
              onSelected: (target) {
                if (controller.state.tunnelStatus.lifecycle.state ==
                    TunnelLifecycleStateView.running) {
                  controller.switchConnectedProfile(target,
                      confirm: () => HomeDialogs(context)
                          .confirmConnectedProfileSwitch(target,
                              profiles: controller.state.workspace.profiles));
                } else {
                  controller.selectProfile(target);
                }
              },
              child: configuration,
            )
          : Tooltip(
              message: name,
              child: InkWell(
                borderRadius: BorderRadius.circular(NetPilotRadii.control),
                onTap: () =>
                    controller.selectDestination(HomeRoute.advancedProfiles),
                child: configuration,
              ),
            );
      if (expanded) {
        return Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(child: details),
            SizedBox(height: 48, child: profileControl),
          ],
        );
      }
      return Row(children: [
        Flexible(flex: 3, child: details),
        if (inline)
          Container(
              width: 1,
              height: 16,
              color: NetPilotTheme.graphBorder,
              margin: const EdgeInsets.symmetric(horizontal: 16))
        else
          const SizedBox(width: 12),
        Flexible(flex: 2, child: SizedBox(height: 48, child: profileControl)),
      ]);
    });
  }
}

class _SessionDuration extends StatefulWidget {
  const _SessionDuration({
    required super.key,
    required this.elapsed,
    required this.sampleAge,
    required this.style,
  });

  final Duration elapsed;
  final Duration Function()? sampleAge;
  final TextStyle? style;

  @override
  State<_SessionDuration> createState() => _SessionDurationState();
}

class _SessionDurationState extends State<_SessionDuration> {
  Timer? _timer;
  @override
  void initState() {
    super.initState();
    if (widget.sampleAge != null) {
      _timer =
          Timer.periodic(const Duration(seconds: 1), (_) => setState(() {}));
    }
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final elapsed =
        widget.elapsed + (widget.sampleAge?.call() ?? Duration.zero);
    String digits(int value) => value.toString().padLeft(2, '0');
    return Text(
        '${digits(elapsed.inHours)}:${digits(elapsed.inMinutes % 60)}:${digits(elapsed.inSeconds % 60)}',
        style: widget.style);
  }
}

/// Give long localized lifecycle messages the space of two body lines rather
/// than truncating them at the larger connected-state headline size.
class _StatusLabel extends StatelessWidget {
  const _StatusLabel(
      {required this.status,
      required this.expanded,
      required this.inline,
      required this.error});
  final String status;
  final bool expanded;
  final bool inline;
  final bool error;

  @override
  Widget build(BuildContext context) {
    final scale = MediaQuery.textScalerOf(context);
    final compact =
        NetPilotLayout.compactControlsOf(MediaQuery.sizeOf(context));
    final wide = MediaQuery.sizeOf(context).width >=
        NetPilotLayout.navigationRailMinWidth;
    final style = Theme.of(context).textTheme.titleMedium!.copyWith(
          fontSize: expanded
              ? (compact
                  ? 19
                  : wide
                      ? 23
                      : 22)
              : inline
                  ? (compact ? 17 : 19)
                  : 14,
          color: error ? NetPilotTheme.problem : NetPilotTheme.ink,
          fontWeight: expanded || inline ? FontWeight.w700 : FontWeight.w600,
          letterSpacing: expanded && wide ? -.35 : 0,
          height: 1.18,
        );
    return LayoutBuilder(builder: (context, box) {
      final naturalWidth = TextPainter.computeWidth(
        text: TextSpan(text: status, style: style),
        textScaler: scale,
        textDirection: Directionality.of(context),
        maxLines: 1,
      );
      final fontSize = style.fontSize!;
      final fitted = naturalWidth > box.maxWidth
          ? (fontSize * box.maxWidth / naturalWidth).clamp(14.0, fontSize)
          : fontSize;
      return Text(status,
          style: style.copyWith(fontSize: fitted),
          maxLines: box.maxHeight >= scale.scale(fitted) * 2.36 ? 2 : 1,
          overflow: TextOverflow.ellipsis);
    });
  }
}
