import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

import 'app/netpilot_app.dart';
import 'bridge/control_v1_transport.dart' show androidLaunchHandoffs;
import 'bridge/factory.dart';
import 'platform/desktop/desktop_app.dart';
import 'platform/android/android_control_v1_host_binding.dart';

export 'app/netpilot_app.dart' show NetPilotApp;
export 'home/home_screen.dart' show HomeScreen;

void main([List<String> args = const []]) {
  if (Platform.isLinux || Platform.isWindows) {
    runApp(DesktopNetPilotApp(
        systemProxy: args.contains('--system-proxy'),
        resumeSession: Platform.isWindows && args.contains('--resume-session'),
        enableTun: Platform.isWindows && args.contains('--enable-tun')));
    return;
  }
  final hostBinding = AndroidControlV1HostBinding.production();
  runApp(
    NetPilotApp(
      bridge: createNetPilotBridge(hostBinding: hostBinding),
      enableUiHeartbeat: kDebugMode && args.contains('netpilot-ui-heartbeat'),
      androidLaunchHandoffs:
          Platform.isAndroid ? androidLaunchHandoffs() : null,
    ),
  );
}
