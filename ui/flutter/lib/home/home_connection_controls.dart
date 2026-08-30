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
import 'routing_policy_presentation.dart';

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

class HomeConnectionIdentity extends StatelessWidget {
  const HomeConnectionIdentity({
    super.key,
    required this.controller,
    required this.onShowEvidence,
    required this.previewBadge,
  });

  final HomeController controller;
  final VoidCallback onShowEvidence;
  final Widget previewBadge;

  @override
  Widget build(BuildContext context) {
    final state = controller.state;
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
            hasProfile: profile != null, tunnelStatus: state.tunnelStatus)
        .state;
    final (statusSurface, statusAccent, statusBorder, statusDot) = switch (
        connectionStateTone(readiness,
            preparing: action.isPreparingStart,
            statusReadUnconfirmed: state.tunnelStatusUnconfirmed)) {
      ExperienceTone.positive => (
          NetPilotTheme.healthySurface,
          NetPilotTheme.healthy,
          NetPilotTheme.healthyBorder,
          const Color(0xff10b981)
        ),
      ExperienceTone.caution => (
          NetPilotTheme.cautionSurface,
          NetPilotTheme.caution,
          NetPilotTheme.cautionBorder,
          NetPilotTheme.cautionBright
        ),
      ExperienceTone.error => (
          NetPilotTheme.problemSurface,
          NetPilotTheme.problem,
          NetPilotTheme.problemBorder,
          NetPilotTheme.problemBright
        ),
      _ => (
          const Color(0xfff1f5f9),
          const Color(0xff475569),
          const Color(0xffe2e8f0),
          const Color(0xff94a3b8)
        ),
    };
    final available = state.workspace.profiles.where((entry) => !entry.active);
    return LayoutBuilder(builder: (context, constraints) {
      final largeText = MediaQuery.textScalerOf(context).scale(1) > 1.3;
      final wide = MediaQuery.sizeOf(context).width >= 600 && !largeText;
      final name = profile == null
          ? 'NetPilot'
          : profilePresentationName(profile.sourceName);
      final fingerprint = profile?.contentSha256.split(':').last ?? '';
      final labelStyle = theme.textTheme.labelSmall?.copyWith(
        fontWeight: FontWeight.w700,
        color: NetPilotTheme.ink,
      );
      Text label(String value, {Color? color, bool mono = false}) => Text(
            value,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: labelStyle?.copyWith(
              color: color,
              fontFamily: mono ? 'monospace' : null,
            ),
          );
      Widget capsule(Widget child, Color surface, Color border,
              {bool pill = false}) =>
          AnimatedContainer(
            duration: ExperienceMotion.transition(context),
            curve: ExperienceMotion.curve,
            height: 28,
            padding: EdgeInsets.symmetric(horizontal: pill ? 10 : 8),
            decoration: BoxDecoration(
              color: surface,
              border: Border.all(color: border),
              borderRadius: BorderRadius.circular(pill ? 999 : 8),
            ),
            child: Align(
              widthFactor: 1,
              alignment: AlignmentDirectional.centerStart,
              child: child,
            ),
          );
      final isLive = readiness == VpnReadinessState.runningHealthy &&
          !state.tunnelStatusUnconfirmed &&
          !action.isPreparingStart;
      final dotMotion = ExperienceMotion.inspection(context);
      final liveDot = dotMotion != Duration.zero && isLive
          ? TweenAnimationBuilder<double>(
              key: ValueKey((readiness, state.tunnelStatus.lifecycle.session)),
              tween: Tween(begin: 0, end: 1),
              duration: const Duration(milliseconds: 900),
              curve: Curves.easeOutCubic,
              builder: (_, t, __) {
                final ringAlpha = ((1 - t) * 0.45).clamp(0.0, 0.45);
                return SizedBox.square(
                  dimension: 11,
                  child: Stack(
                    alignment: Alignment.center,
                    children: [
                      if (ringAlpha > 0.01)
                        Transform.scale(
                          scale: 0.7 + 0.9 * t,
                          child: DecoratedBox(
                            decoration: BoxDecoration(
                              color: statusDot.withValues(alpha: ringAlpha),
                              shape: BoxShape.circle,
                            ),
                            child: const SizedBox.square(dimension: 9),
                          ),
                        ),
                      DecoratedBox(
                        decoration: BoxDecoration(
                          color: statusDot,
                          shape: BoxShape.circle,
                          boxShadow: [
                            BoxShadow(
                              color: statusDot.withValues(alpha: .38),
                              blurRadius: 4,
                            ),
                          ],
                        ),
                        child: const SizedBox.square(dimension: 7),
                      ),
                    ],
                  ),
                );
              },
            )
          : SizedBox.square(
              dimension: 11,
              child: Center(
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    color: statusDot,
                    shape: BoxShape.circle,
                    boxShadow: isLive
                        ? [
                            BoxShadow(
                              color: statusDot.withValues(alpha: .35),
                              blurRadius: 4,
                            ),
                          ]
                        : null,
                  ),
                  child: const SizedBox.square(dimension: 7),
                ),
              ),
            );
      final statusContents = Semantics(
        identifier: 'netpilot.connection.status',
        label: status,
        excludeSemantics: true,
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            liveDot,
            const SizedBox(width: 5),
            Flexible(child: label(status, color: statusAccent)),
          ],
        ),
      );
      if (!wide) {
        final nameLine = Row(children: [
          Flexible(child: label(name)),
          const SizedBox(width: 5),
          previewBadge,
        ]);
        return Semantics(
          identifier: 'netpilot.home.status.explain',
          child: InkWell(
            onTap: onShowEvidence,
            child: largeText
                ? Row(children: [
                    Expanded(child: statusContents),
                    const SizedBox(width: 5),
                    previewBadge,
                  ])
                : Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [nameLine, statusContents],
                  ),
          ),
        );
      }

      final canSwitch = profile != null &&
          state.route != HomeRoute.advancedProfiles &&
          available.isNotEmpty &&
          !busy &&
          state.tunnelAuthorityReady &&
          (lifecycle.state == TunnelLifecycleStateView.stopped ||
              lifecycle.state == TunnelLifecycleStateView.running);
      final narrowRibbon = constraints.maxWidth < 310;
      final configuration = capsule(
        Row(mainAxisSize: MainAxisSize.min, children: [
          Flexible(flex: 3, child: label(name)),
          if (!narrowRibbon && fingerprint.length >= 4) ...[
            const SizedBox(width: 5),
            Flexible(
              flex: 2,
              child: label('#${fingerprint.substring(0, 4)}',
                  color: const Color(0xff7b89a2), mono: true),
            ),
          ],
          if (state.route != HomeRoute.advancedProfiles)
            const Flexible(
              child: Icon(Icons.expand_more_rounded,
                  size: 14, color: Color(0xff475569)),
            ),
        ]),
        const Color(0xfff3f5f9),
        const Color(0xffdce3ee),
      );
      final profileControl = canSwitch
          ? PopupMenuButton<ProfileSummaryView>(
              tooltip: t.switchProfile,
              itemBuilder: (context) => [
                for (final entry in available)
                  PopupMenuItem(
                    value: entry,
                    child: Text(profilePresentationName(entry.sourceName)),
                  ),
                PopupMenuItem(
                  onTap: () =>
                      controller.selectDestination(HomeRoute.advancedProfiles),
                  child: Text(t.profilesWorkspace),
                ),
              ],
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
              child: Center(widthFactor: 1, child: configuration),
            )
          : Tooltip(
              message: name,
              child: InkWell(
                onTap: state.route == HomeRoute.advancedProfiles
                    ? null
                    : () => controller
                        .selectDestination(HomeRoute.advancedProfiles),
                child: Center(widthFactor: 1, child: configuration),
              ),
            );
      final policy = routingPolicyName(
          t, routingPolicyPresentation(state.workspace.runtimeConfig));
      return Row(mainAxisSize: MainAxisSize.min, children: [
        ConstrainedBox(
          constraints: BoxConstraints(maxWidth: constraints.maxWidth * .34),
          child:
              capsule(statusContents, statusSurface, statusBorder, pill: true),
        ),
        const SizedBox(width: 8),
        Flexible(flex: 5, child: SizedBox(height: 48, child: profileControl)),
        const SizedBox(width: 8),
        Flexible(
          flex: 4,
          child: Tooltip(
            message: policy,
            child: capsule(
              label(policy, color: NetPilotTheme.brand),
              const Color(0xffeff4ff),
              const Color(0xffbfdbfe),
            ),
          ),
        ),
        const SizedBox(width: 8),
        previewBadge,
      ]);
    });
  }
}
