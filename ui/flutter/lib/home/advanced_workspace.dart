import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_route.dart';
import '../bridge/models.dart';
import '../design/connection_controls.dart';

const advancedConnectionBarSemanticsIdentifier = 'netpilot.advanced.connection';
const advancedProfilesSemanticsIdentifier = 'netpilot.advanced.profiles';
const advancedPolicySemanticsIdentifier = 'netpilot.advanced.policy';
const advancedRulesSemanticsIdentifier = 'netpilot.advanced.rules';
const advancedDiagnosticsSemanticsIdentifier = 'netpilot.advanced.diagnostics';

class AdvancedWorkspace extends StatelessWidget {
  const AdvancedWorkspace({
    super.key,
    required this.route,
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
    required this.child,
  }) : assert(route != HomeRoute.home);

  final HomeRoute route;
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
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        ConnectionControlBar(
          semanticsIdentifier: advancedConnectionBarSemanticsIdentifier,
          profile: profile,
          tunnelStatus: tunnelStatus,
          busy: busy,
          startInProgress: startInProgress,
          canCancelLocalTunnelStart: canCancelLocalTunnelStart,
          statusReadUnconfirmed: statusReadUnconfirmed,
          stopInProgress: stopInProgress,
          failureResolutionInProgress: failureResolutionInProgress,
          onStartTunnel: onStartTunnel,
          onRunSecondaryTunnelAction: onRunSecondaryTunnelAction,
        ),
        const SizedBox(height: NetPilotSpacing.xxs),
        Expanded(
          child: KeyedSubtree(
            key: ValueKey<HomeRoute>(route),
            child: child,
          ),
        ),
      ],
    );
  }
}
