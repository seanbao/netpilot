import 'package:flutter/material.dart';
import '../../bridge/control_v1_transport.dart'
    show DesktopNavigationShortcuts, desktopControlKey;

import '../../app_route.dart';

class DesktopShortcuts extends StatelessWidget {
  const DesktopShortcuts(
      {super.key,
      required this.onRoute,
      required this.onSettings,
      required this.onRefresh,
      this.onBack,
      this.onImport,
      this.onQuit,
      required this.child});

  final ValueChanged<HomeRoute> onRoute;
  final VoidCallback onSettings;
  final VoidCallback onRefresh;
  final VoidCallback? onBack;
  final VoidCallback? onImport;
  final VoidCallback? onQuit;
  final Widget child;

  @override
  Widget build(BuildContext context) => Focus(
        autofocus: true,
        skipTraversal: true,
        onKeyEvent: (_, event) {
          if (ModalRoute.of(context)?.isCurrent != true) {
            return KeyEventResult.ignored;
          }
          final key = desktopControlKey(event);
          if (key == 'Q' && onQuit != null) {
            onQuit!();
            return KeyEventResult.handled;
          }
          final focus = FocusManager.instance.primaryFocus?.context;
          if (focus?.widget is EditableText ||
              focus?.findAncestorStateOfType<EditableTextState>() != null) {
            return KeyEventResult.ignored;
          }
          if (onBack != null && DesktopNavigationShortcuts.isBack(event)) {
            onBack!();
            return KeyEventResult.handled;
          }
          switch (key) {
            case '1':
              onRoute(HomeRoute.home);
            case '2':
              onRoute(HomeRoute.activity);
            case '3':
              onRoute(HomeRoute.advancedProfiles);
            case '4':
              onRoute(HomeRoute.advancedPolicy);
            case ',':
              onSettings();
            case 'R':
              onRefresh();
            case 'O' when onImport != null:
              onImport!();
            default:
              return KeyEventResult.ignored;
          }
          return KeyEventResult.handled;
        },
        child: child,
      );
}
