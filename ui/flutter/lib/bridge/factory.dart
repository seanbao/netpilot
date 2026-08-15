import 'dart:async';

import 'control_v1_host_binding.dart';
import 'control_v1_client.dart';
import 'control_v1_transport.dart';
import 'mock_control_v1_client.dart';
import 'netpilot_bridge.dart';

NetPilotBridge createNetPilotBridge({
  required ControlV1HostBinding hostBinding,
  bool useMockHost = false,
  NetPilotControlV1ClientPort? controlV1Client,
  Stream<void>? tunnelAuthorityChanges,
}) {
  final client = controlV1Client ??
      (useMockHost
          ? MockNetPilotControlV1Client(hostBinding: hostBinding)
          : NetPilotControlV1Client(hostBinding: hostBinding));
  return NetPilotBridge(
    controlV1Client: client,
    inlineProfileSourceName: hostBinding.inlineProfileSourceName,
    tunnelAuthorityChanges: tunnelAuthorityChanges ??
        NetPilotTunnelAuthorityEventsTransport().changes,
  );
}
