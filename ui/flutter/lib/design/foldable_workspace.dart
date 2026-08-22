import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:flutter/material.dart';

/// Keeps the Navigator, including its overlays and focused editor, in one
/// continuous region. Flat, non-occluding creases leave the full window usable.
class FoldableWorkspace extends StatelessWidget {
  const FoldableWorkspace(
      {super.key, required this.child, required this.companion});

  final Widget child;
  final Widget companion;

  static bool hasCompanionOf(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<_PaneLayout>()?.paired ??
      false;

  @override
  Widget build(BuildContext context) {
    final media = MediaQuery.of(context);
    final window = Offset.zero & media.size;
    final barriers = media.displayFeatures.where((feature) =>
        feature.type == ui.DisplayFeatureType.hinge ||
        feature.type == ui.DisplayFeatureType.fold &&
            (feature.bounds.shortestSide > 0 ||
                feature.state == ui.DisplayFeatureState.postureHalfOpened));
    final panes = DisplayFeatureSubScreen.subScreensInBounds(
        window, barriers.map((feature) => feature.bounds)).toList();
    final unobscured = media.viewInsets.deflateRect(window);
    double usableArea(Rect pane) {
      final visible = pane.intersect(unobscured);
      return visible.isEmpty ? 0 : visible.width * visible.height;
    }

    // Prefer the larger work surface. On equal panes use the trailing or
    // lower one, keeping the leading/upper pane for connection information.
    // If the keyboard covers a pane, keep the editor on the usable surface.
    final rtl = Directionality.of(context) == TextDirection.rtl;
    panes.sort((a, b) {
      final area = usableArea(b).compareTo(usableArea(a));
      if (area != 0) return area;
      final top = b.top.compareTo(a.top);
      return top != 0
          ? top
          : (rtl ? a.left.compareTo(b.left) : b.left.compareTo(a.left));
    });
    final work = panes.isEmpty ? window : panes.first;
    final other = panes.skip(1).where((pane) {
      final visible = pane.intersect(unobscured);
      return visible.width >= 220 && visible.height >= 120;
    }).firstOrNull;
    Widget place(String id, Rect rect, Widget content) => Positioned.fromRect(
        key: ValueKey(id),
        rect: rect,
        child: ClipRect(
            child: MediaQuery(data: _localMedia(media, rect), child: content)));

    return ColoredBox(
      color: Theme.of(context).colorScheme.surfaceContainerLow,
      child: Stack(fit: StackFit.expand, children: [
        if (other != null) place('fold-companion', other, companion),
        place('fold-workspace', work,
            _PaneLayout(paired: other != null, child: child)),
      ]),
    );
  }

  static MediaQueryData _localMedia(MediaQueryData media, Rect pane) {
    if (pane == (Offset.zero & media.size)) return media;
    final local = media.removeDisplayFeatures(pane);
    // removeDisplayFeatures adjusts edge insets, but keeps the original
    // size and feature coordinates. Routes and sheets work in pane coordinates.
    EdgeInsets clipInsets(EdgeInsets i) => EdgeInsets.fromLTRB(
        i.left.clamp(0, pane.width).toDouble(),
        i.top.clamp(0, pane.height).toDouble(),
        i.right.clamp(0, pane.width).toDouble(),
        i.bottom.clamp(0, pane.height).toDouble());
    final gestures = media.systemGestureInsets;
    return local.copyWith(
      size: pane.size,
      padding: clipInsets(local.padding),
      viewPadding: clipInsets(local.viewPadding),
      viewInsets: clipInsets(local.viewInsets),
      systemGestureInsets: clipInsets(EdgeInsets.fromLTRB(
          math.max(0, gestures.left - pane.left),
          math.max(0, gestures.top - pane.top),
          math.max(0, gestures.right - (media.size.width - pane.right)),
          math.max(0, gestures.bottom - (media.size.height - pane.bottom)))),
      displayFeatures: [
        for (final feature in local.displayFeatures)
          ui.DisplayFeature(
              bounds: feature.bounds.intersect(pane).shift(-pane.topLeft),
              type: feature.type,
              state: feature.state)
      ],
    );
  }
}

class _PaneLayout extends InheritedWidget {
  const _PaneLayout({required this.paired, required super.child});
  final bool paired;

  @override
  bool updateShouldNotify(_PaneLayout oldWidget) => paired != oldWidget.paired;
}
