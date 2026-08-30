import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

import 'app/netpilot_app.dart';
import 'bridge/factory.dart';
import 'platform/android/android_control_v1_host_binding.dart';

export 'app/netpilot_app.dart' show NetPilotApp;
export 'home/home_screen.dart' show HomeScreen;

void main([List<String> args = const []]) {
  final hostBinding = AndroidControlV1HostBinding.production();
  runApp(
    NetPilotApp(
      bridge: createNetPilotBridge(hostBinding: hostBinding),
      enableUiHeartbeat: kDebugMode && args.contains('netpilot-ui-heartbeat'),
    ),
  );
}
