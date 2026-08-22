import 'package:flutter/material.dart';

import '../design/connection_controls.dart';
import 'home_controller.dart';
import 'home_dialogs.dart';

/// Reads the current controller on every notification, including while another
/// route owns a pending profile operation or a system activity is returning.
class HomeConnectionControls extends StatelessWidget {
  const HomeConnectionControls(
      {super.key,
      required this.controller,
      this.localOperationInProgress = false,
      this.compact = false});
  final HomeController controller;
  final bool localOperationInProgress;
  final bool compact;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
      listenable: controller,
      builder: (context, _) {
        final state = controller.state;
        final dialogs = HomeDialogs(context);
        return ConnectionControlBar(
          compact: compact,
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
