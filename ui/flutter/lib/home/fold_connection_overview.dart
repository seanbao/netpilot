import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../design/experience_strings.dart';
import '../design/netpilot_mark.dart';
import '../diagnostics/connection_readiness.dart';
import '../profile/profile_name_presentation.dart';
import '../widgets/tunnel_presentation.dart';
import 'home_controller.dart';
import 'routing_policy_presentation.dart';

/// High-density companion pane beside the active task on split-hinge foldables.
class FoldConnectionOverview extends StatelessWidget {
  const FoldConnectionOverview({super.key, required this.controller});
  final HomeController controller;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final caption =
        theme.textTheme.labelSmall?.copyWith(color: colors.onSurfaceVariant);
    final value = theme.textTheme.titleSmall;
    return Material(
      color: colors.surfaceContainerLow,
      child: SafeArea(
        child: SingleChildScrollView(
          primary: false,
          padding: const EdgeInsets.all(14),
          child: ListenableBuilder(
            listenable: controller,
            builder: (context, _) {
              final state = controller.state;
              final profile = state.profile;
              final action = TunnelActionState(
                status: state.tunnelStatus,
                hasProfile: profile != null,
                busy: state.operation.busy,
                startInProgress: state.tunnelStartInProgress,
                stopInProgress: state.tunnelStopInProgress,
              );
              final unconfirmed = !state.tunnelAuthorityReady ||
                  state.tunnelReadWarning != null;
              final readiness = vpnReadiness(
                desktopHost: t.isDesktop,
                hasProfile: profile != null,
                tunnelStatus: state.tunnelStatus,
              ).state;
              final status = connectionStatusLabel(
                t,
                state.tunnelStatus,
                preparing: action.isPreparingStart,
                stopInProgress: state.tunnelStopInProgress,
                statusReadUnconfirmed: unconfirmed,
              );
              final summary = profile == null
                  ? null
                  : state.profiles
                      .where((s) =>
                          s.id == profile.id &&
                          s.contentSha256 == profile.contentSha256)
                      .firstOrNull;
              return Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(children: [
                    const NetPilotMark(size: 28),
                    const SizedBox(width: 8),
                    Flexible(
                      child: Text(
                        'NetPilot',
                        style: theme.textTheme.titleLarge?.copyWith(
                          fontWeight: FontWeight.w800,
                          letterSpacing: -0.4,
                        ),
                      ),
                    ),
                  ]),
                  const SizedBox(height: 12),
                  ConnectionDockSurface(
                    hero: true,
                    tone: connectionStateTone(
                      readiness,
                      preparing: action.isPreparingStart,
                      statusReadUnconfirmed: unconfirmed,
                    ),
                    child: Padding(
                      padding: const EdgeInsets.all(12),
                      child: Row(
                        children: [
                          ConnectionStateIcon(
                            readiness: readiness,
                            preparing: action.isPreparingStart,
                            statusReadUnconfirmed: unconfirmed,
                            size: 20,
                            badgeSize: 34,
                          ),
                          const SizedBox(width: 10),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(t.connectionOverview, style: caption),
                                const SizedBox(height: 1),
                                Text(
                                  status,
                                  style: theme.textTheme.titleLarge?.copyWith(
                                    color: NetPilotTheme.graphInk,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                  if (profile != null) ...[
                    const SizedBox(height: 10),
                    ExperienceSection(
                      child: Padding(
                        padding: const EdgeInsets.all(12),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            Text(t.currentProfile, style: caption),
                            const SizedBox(height: 2),
                            Text(
                              profilePresentationName(profile.sourceName),
                              style: value,
                            ),
                            if (summary != null) ...[
                              const SizedBox(height: 8),
                              AeroGridStatStrip(
                                items: [
                                  (
                                    label: t.nodes,
                                    value: '${summary.nodeCount}',
                                    tone: ExperienceTone.action,
                                  ),
                                  (
                                    label: t.groups,
                                    value: '${summary.proxyGroupCount}',
                                    tone: ExperienceTone.neutral,
                                  ),
                                  (
                                    label: t.staticRules,
                                    value: '${summary.ruleCount}',
                                    tone: ExperienceTone.neutral,
                                  ),
                                ],
                              ),
                            ],
                            if (state.runtimeConfig case final config?
                                when config.profileId == profile.id) ...[
                              const Padding(
                                padding: EdgeInsets.symmetric(vertical: 10),
                                child: Divider(height: 1),
                              ),
                              Text(t.routingPreferences, style: caption),
                              const SizedBox(height: 2),
                              Text(
                                routingPolicyName(
                                    t, routingPolicyPresentation(config)),
                                style: value,
                              ),
                            ],
                          ],
                        ),
                      ),
                    ),
                  ],
                ],
              );
            },
          ),
        ),
      ),
    );
  }
}
