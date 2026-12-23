import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';

/// Preserve the map's direct, proxy and NetPilot accents on evidence cards.
/// The base surface and text always come from the active Material theme.
extension RouteColors on ColorScheme {
  bool get _dark => brightness == Brightness.dark;
  Color get routeDirect =>
      _dark ? const Color(0xff5ce1c3) : NetPilotTheme.healthy;
  Color get routeProxy =>
      _dark ? const Color(0xff96c5ff) : NetPilotTheme.navigation;
  Color get routeSelection =>
      _dark ? const Color(0xffcfb8ff) : NetPilotTheme.selectedRoute;
  Color get routeWarning =>
      _dark ? const Color(0xffffce86) : NetPilotTheme.caution;
  Color get routeBackdrop =>
      _dark ? surfaceContainerHigh : NetPilotTheme.graphDeep;
  Color get routeWash => _dark ? surfaceContainer : NetPilotTheme.graphBlue;
}
