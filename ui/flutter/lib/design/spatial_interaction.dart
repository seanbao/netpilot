import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../app/netpilot_theme.dart';
import 'experience_components.dart';

/// A raised action gives physical press feedback. The child still owns the
/// action, focus, keyboard activation and enabled state.
class SpatialPress extends StatefulWidget {
  const SpatialPress(
      {super.key,
      required this.child,
      required this.enabled,
      required this.baseColor,
      this.depth = 4});

  final Widget child;
  final bool enabled;
  final Color baseColor;
  final double depth;

  @override
  State<SpatialPress> createState() => _SpatialPressState();
}

class _SpatialPressState extends State<SpatialPress> {
  int? _pointer;

  void _release(PointerEvent event) {
    if (event.pointer == _pointer) setState(() => _pointer = null);
  }

  @override
  void didUpdateWidget(SpatialPress oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (!widget.enabled) _pointer = null;
  }

  @override
  Widget build(BuildContext context) {
    final motion = ExperienceMotion.transition(context);
    if (!widget.enabled || motion == Duration.zero) return widget.child;
    final depth = widget.depth;
    return Listener(
      onPointerDown: (event) {
        if (_pointer == null) setState(() => _pointer = event.pointer);
      },
      onPointerUp: _release,
      onPointerCancel: _release,
      child: Stack(children: [
        Positioned.fill(
            top: depth,
            child: IgnorePointer(
                child: DecoratedBox(
              decoration: BoxDecoration(
                  color: widget.baseColor,
                  borderRadius: BorderRadius.circular(12)),
            ))),
        Padding(
            padding: EdgeInsets.only(bottom: depth),
            child: AnimatedContainer(
              duration:
                  _pointer == null ? motion : const Duration(milliseconds: 80),
              curve: ExperienceMotion.curve,
              transform:
                  Matrix4.translationValues(0, _pointer == null ? 0 : depth, 0),
              child: widget.child,
            )),
      ]),
    );
  }
}

typedef SpatialPanel = ({Object id, Widget child});

/// The facing surface shows the evidence that belongs to the focused item.
class SpatialEvidenceFace extends StatelessWidget {
  const SpatialEvidenceFace(
      {super.key,
      required this.title,
      required this.status,
      required this.icon,
      required this.tone,
      this.contextLabel,
      this.detail,
      this.actionLabel,
      this.onTap});

  final String title, status;
  final IconData icon;
  final ExperienceTone tone;
  final String? contextLabel, detail, actionLabel;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final rounding = BorderRadius.circular(NetPilotRadii.hero);
    final signalColor = switch (tone) {
      ExperienceTone.positive => ExperienceColors.positive,
      ExperienceTone.error => colors.error,
      ExperienceTone.caution => ExperienceColors.caution,
      _ => colors.onSurfaceVariant,
    };
    return DecoratedBox(
      decoration: BoxDecoration(borderRadius: rounding, boxShadow: [
        BoxShadow(
            color: colors.shadow.withValues(alpha: .12),
            offset: const Offset(0, 6),
            blurRadius: 13,
            spreadRadius: -4),
      ]),
      child: Material(
        color: colors.surfaceContainerLowest,
        borderRadius: rounding,
        clipBehavior: Clip.antiAlias,
        child: Ink(
          decoration: BoxDecoration(
            borderRadius: rounding,
            border: Border.all(color: colors.outlineVariant),
            gradient: LinearGradient(
                begin: Alignment.topRight,
                end: Alignment.bottomLeft,
                colors: [
                  colors.primaryContainer,
                  colors.surfaceContainerLowest,
                  colors.surfaceContainerLowest
                ],
                stops: const [
                  0,
                  .72,
                  1
                ]),
          ),
          child: InkWell(
            onTap: onTap,
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(children: [
                    ExperienceIconTile(icon, tone: tone, size: 34),
                    if (contextLabel != null) ...[
                      const SizedBox(width: 8),
                      Expanded(
                          child: Text(contextLabel!,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.labelMedium
                                  ?.copyWith(color: colors.onSurfaceVariant))),
                    ],
                  ]),
                  const SizedBox(height: 8),
                  Tooltip(
                      message: title,
                      child: Text(title,
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.titleLarge)),
                  const SizedBox(height: 4),
                  Text(status,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.labelLarge
                          ?.copyWith(color: signalColor)),
                  if (detail != null)
                    Text(detail!,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.bodySmall
                            ?.copyWith(color: colors.onSurfaceVariant)),
                  if (actionLabel != null && onTap != null) ...[
                    const SizedBox(height: 8),
                    Row(children: [
                      Expanded(
                          child: Text(actionLabel!,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.labelMedium
                                  ?.copyWith(color: colors.primary))),
                      Icon(Icons.arrow_forward_rounded,
                          size: 18, color: colors.primary),
                    ]),
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// Perspective makes the item being acted on distinct from its neighbours.
/// Swiping, tapping a side item and the step buttons all select actual items.
class SpatialDeck extends StatefulWidget {
  const SpatialDeck(
      {super.key,
      required this.panels,
      required this.height,
      this.onFocused,
      this.initialId})
      : assert(panels.length > 0);

  final List<SpatialPanel> panels;
  final double height;
  final ValueChanged<Object>? onFocused;
  final Object? initialId;

  @override
  State<SpatialDeck> createState() => _SpatialDeckState();
}

class _SpatialDeckState extends State<SpatialDeck> {
  late final PageController _controller;
  late int _focused;

  @override
  void initState() {
    super.initState();
    _focused = math.max(
        0, widget.panels.indexWhere((panel) => panel.id == widget.initialId));
    _controller = PageController(
        initialPage: _focused, viewportFraction: .81, keepPage: false);
  }

  @override
  void didUpdateWidget(SpatialDeck oldWidget) {
    super.didUpdateWidget(oldWidget);
    final id = oldWidget.panels[_focused].id;
    final index = widget.panels.indexWhere((panel) => panel.id == id);
    final next =
        index < 0 ? math.min(_focused, widget.panels.length - 1) : index;
    if (next != _focused || index < 0) {
      _focused = next;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted || _focused != next) return;
        if (_controller.hasClients) _controller.jumpToPage(next);
        widget.onFocused?.call(widget.panels[next].id);
      });
    }
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _move(int index) {
    if (!_controller.hasClients || index < 0 || index >= widget.panels.length) {
      return;
    }
    if (ExperienceMotion.transition(context) == Duration.zero) {
      _controller.jumpToPage(index);
    } else {
      _controller.animateToPage(index,
          duration: const Duration(milliseconds: 270),
          curve: ExperienceMotion.curve);
    }
  }

  @override
  Widget build(BuildContext context) {
    final panels = widget.panels;
    if (panels.length == 1) return panels.single.child;
    final t = context.t;
    final motion = ExperienceMotion.transition(context) != Duration.zero;
    final colors = Theme.of(context).colorScheme;
    return Column(children: [
      SizedBox(
          height: widget.height,
          child: PageView.builder(
            key: const Key('spatial-deck-page-view'),
            controller: _controller,
            itemCount: panels.length,
            allowImplicitScrolling: true,
            onPageChanged: (index) {
              setState(() => _focused = index);
              widget.onFocused?.call(panels[index].id);
            },
            itemBuilder: (context, index) {
              final focused = index == _focused;
              return AnimatedBuilder(
                animation: _controller,
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(5, 8, 5, 12),
                  child: ExcludeSemantics(
                    excluding: !focused,
                    child: GestureDetector(
                      behavior: HitTestBehavior.opaque,
                      onTap: focused ? null : () => _move(index),
                      child: IgnorePointer(
                          ignoring: !focused, child: panels[index].child),
                    ),
                  ),
                ),
                builder: (context, child) {
                  if (!motion) return child!;
                  final page = _controller.hasClients &&
                          _controller.position.hasContentDimensions
                      ? _controller.page ?? _focused.toDouble()
                      : _focused.toDouble();
                  final offset = (index - page).clamp(-1.0, 1.0).toDouble();
                  final distance = offset.abs();
                  return Transform(
                    alignment: Alignment.center,
                    transform: Matrix4.identity()
                      ..setEntry(3, 2, .0015)
                      ..rotateY(-offset * .38)
                      ..rotateZ(offset * .035),
                    child: Transform.translate(
                      offset: Offset(0, 8 * distance),
                      child: Transform.scale(
                          scale: 1 - distance * .07, child: child),
                    ),
                  );
                },
              );
            },
          )),
      Row(mainAxisAlignment: MainAxisAlignment.center, children: [
        IconButton(
          key: const Key('spatial-deck-previous'),
          tooltip: t.isZh ? '上一项' : 'Previous item',
          onPressed: _focused == 0 ? null : () => _move(_focused - 1),
          icon: const Icon(Icons.arrow_back_rounded, size: 18),
        ),
        Semantics(
          liveRegion: true,
          label: t.isZh
              ? '第 ${_focused + 1} 项，共 ${panels.length} 项'
              : 'Item ${_focused + 1} of ${panels.length}',
          child: ExcludeSemantics(
              child: Container(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
            decoration: BoxDecoration(
                color: colors.surfaceContainer,
                borderRadius: BorderRadius.circular(20)),
            child: Text('${_focused + 1} / ${panels.length}',
                style: Theme.of(context).textTheme.labelMedium),
          )),
        ),
        IconButton(
          key: const Key('spatial-deck-next'),
          tooltip: t.isZh ? '下一项' : 'Next item',
          onPressed:
              _focused == panels.length - 1 ? null : () => _move(_focused + 1),
          icon: const Icon(Icons.arrow_forward_rounded, size: 18),
        ),
      ]),
    ]);
  }
}
