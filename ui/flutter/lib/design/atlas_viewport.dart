import 'package:flutter/widgets.dart';

/// Read in the home route before opening a full-screen map. The action itself
/// listens to the controller so it stays current across Navigator routes.
class AtlasSessionAction extends InheritedWidget {
  const AtlasSessionAction(
      {super.key, required this.action, required super.child});

  final Widget action;

  static Widget? maybeOf(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<AtlasSessionAction>()?.action;

  @override
  bool updateShouldNotify(AtlasSessionAction oldWidget) =>
      action != oldWidget.action;
}

/// Space left for the live connection surface after system insets, navigation,
/// controller notices and pending operations have been laid out.
class AtlasViewport extends InheritedWidget {
  static const scrollKey = ValueKey('simple-home-page');

  const AtlasViewport({
    super.key,
    required this.height,
    required super.child,
  });

  final double height;

  static AtlasViewport? maybeOf(BuildContext context) =>
      switch (context.dependOnInheritedWidgetOfExactType<AtlasViewport>()) {
        final viewport? when viewport.height > 0 => viewport,
        _ => null,
      };

  @override
  bool updateShouldNotify(AtlasViewport oldWidget) =>
      height != oldWidget.height;
}
