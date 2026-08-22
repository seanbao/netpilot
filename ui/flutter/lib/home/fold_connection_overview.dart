import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../design/experience_strings.dart';
import '../design/netpilot_mark.dart';
import '../diagnostics/connection_readiness.dart';
import '../profile/profile_name_presentation.dart';
import '../widgets/tunnel_presentation.dart';
import 'home_controller.dart';
import 'routing_policy_presentation.dart';

/// A read-only reference beside the active task, including during editing.
class FoldConnectionOverview extends StatelessWidget {
  const FoldConnectionOverview({super.key, required this.controller});
  final HomeController controller;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final caption = theme.textTheme.labelLarge
        ?.copyWith(color: theme.colorScheme.onSurfaceVariant);
    final value = theme.textTheme.titleMedium;
    return Material(
      color: theme.colorScheme.surfaceContainerLow,
      child: SafeArea(
          child: SingleChildScrollView(
        primary: false,
        padding: const EdgeInsets.all(24),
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
                  stopInProgress: state.tunnelStopInProgress);
              final status = connectionStatusLabel(t, state.tunnelStatus,
                  preparing: action.isPreparingStart,
                  stopInProgress: state.tunnelStopInProgress,
                  statusReadUnconfirmed: !state.tunnelAuthorityReady ||
                      state.tunnelReadWarning != null);
              return Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Row(children: [
                      const NetPilotMark(size: 32),
                      const SizedBox(width: 8),
                      Flexible(child: Text('NetPilot', style: value))
                    ]),
                    const SizedBox(height: 24),
                    DecoratedBox(
                      decoration: BoxDecoration(
                          color: NetPilotTheme.graphDeep,
                          border: Border.all(color: NetPilotTheme.graphBorder),
                          borderRadius:
                              BorderRadius.circular(NetPilotRadii.card)),
                      child: Padding(
                          padding: const EdgeInsets.all(16),
                          child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(t.connectionOverview,
                                    style: theme.textTheme.labelLarge?.copyWith(
                                        color: NetPilotTheme.graphMuted)),
                                const SizedBox(height: 4),
                                Text(status,
                                    style: theme.textTheme.headlineSmall
                                        ?.copyWith(
                                            color: NetPilotTheme.graphInk)),
                              ])),
                    ),
                    if (profile != null) ...[
                      const SizedBox(height: 24),
                      Text(t.currentProfile, style: caption),
                      Text(profilePresentationName(profile.sourceName),
                          style: value),
                      if (state.profiles
                              .where((s) =>
                                  s.id == profile.id &&
                                  s.contentSha256 == profile.contentSha256)
                              .firstOrNull
                          case final summary?)
                        Text(
                            '${summary.nodeCount} ${t.nodes} · ${summary.ruleCount} ${t.staticRules}',
                            style: theme.textTheme.bodyMedium),
                      if (state.runtimeConfig case final config?
                          when config.profileId == profile.id) ...[
                        const SizedBox(height: 12),
                        Text(t.routingPreferences, style: caption),
                        Text(
                            routingPolicyName(
                                t, routingPolicyPresentation(config)),
                            style: value),
                      ],
                    ],
                  ]);
            }),
      )),
    );
  }
}
