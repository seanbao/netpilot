import 'package:flutter/material.dart';

/// A shared, local backdrop. The terrain conveys no location information.
class ReliefBackground extends StatelessWidget {
  const ReliefBackground({super.key, required this.child, this.mapInsets});

  static const asset = AssetImage('assets/brand/relief.webp');
  final Widget child;

  /// Align the ridges with the map's edges, not the white traffic surface.
  final EdgeInsets? mapInsets;

  @override
  Widget build(BuildContext context) {
    if (mapInsets case final insets?) {
      return Material(
          color: const Color(0xffe5f3ff),
          child: Stack(fit: StackFit.expand, children: [
            Positioned(
                left: insets.left,
                right: insets.right,
                top: insets.top,
                bottom: insets.bottom,
                child: const RepaintBoundary(
                    child: DecoratedBox(
                        decoration: BoxDecoration(
                            image: DecorationImage(
                                image: asset, fit: BoxFit.fill))))),
            const IgnorePointer(
                child: DecoratedBox(
                    decoration: BoxDecoration(
                        gradient: LinearGradient(
                            begin: Alignment.topCenter,
                            end: Alignment.bottomCenter,
                            stops: [
                  0,
                  .27,
                  .74,
                  1
                ],
                            colors: [
                  Color(0xffeef7ff),
                  Color(0x26eef7ff),
                  Color(0x13eef7ff),
                  Color(0x32f0f7ff)
                ])))),
            child
          ]));
    }
    return DecoratedBox(
      decoration: const BoxDecoration(
        color: Color(0xffd9eeff),
        image: DecorationImage(
          image: asset,
          fit: BoxFit.fill,
        ),
      ),
      child: DecoratedBox(
        decoration: const BoxDecoration(
          gradient: LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            stops: [0, .35, 1],
            colors: [Color(0xeef7fbff), Color(0x50f7fbff), Color(0x18f7fbff)],
          ),
        ),
        child: Material(type: MaterialType.transparency, child: child),
      ),
    );
  }
}

/// The same terrain as the connection map, quieter under searchable data.
/// Keep it out of list rows so scrolling never repositions the background.
class AtlasWorkspaceBackdrop extends StatelessWidget {
  const AtlasWorkspaceBackdrop(
      {super.key, required this.child, this.enabled = true});

  final Widget child;
  final bool enabled;

  @override
  Widget build(BuildContext context) => DecoratedBox(
        decoration: enabled
            ? const BoxDecoration(
                gradient: LinearGradient(
                  begin: Alignment.topCenter,
                  end: Alignment.bottomCenter,
                  colors: [
                    Color(0xfff6fbff),
                    Color(0xffeaf5ff),
                    Color(0xffe2f0ff)
                  ],
                  stops: [0, .45, 1],
                ),
                image: DecorationImage(
                  image: ReliefBackground.asset,
                  fit: BoxFit.fill,
                  opacity: .20,
                ),
              )
            : const BoxDecoration(),
        // A transparent material keeps ink responses above the painted surface.
        child: Material(type: MaterialType.transparency, child: child),
      );
}
