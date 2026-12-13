import 'dart:async';

import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';

/// Visual semantics, independent of runtime truth and brand selection.
abstract final class ExperienceColors {
  static const ink = NetPilotTheme.ink;
  static const positive = NetPilotTheme.healthy;
  static const positiveSurface = NetPilotTheme.healthySurface;
  static const caution = NetPilotTheme.caution;
  static const cautionSurface = NetPilotTheme.cautionSurface;
}

enum ExperienceTone {
  neutral,
  action,
  positive,
  caution,
  error;

  (Color, Color) palette(ColorScheme colors) => switch (this) {
        neutral => (colors.surfaceContainer, colors.onSurfaceVariant),
        action => (colors.primaryContainer, colors.primary),
        positive => (
            ExperienceColors.positiveSurface,
            ExperienceColors.positive
          ),
        caution => (ExperienceColors.cautionSurface, ExperienceColors.caution),
        error => (colors.errorContainer, colors.error),
      };

  Color border(ColorScheme colors) => switch (this) {
        neutral => colors.outlineVariant,
        action => colors.primary.withValues(alpha: .24),
        positive => NetPilotTheme.healthyBorder,
        caution => NetPilotTheme.cautionBorder,
        error => NetPilotTheme.problemBorder,
      };
}

/// Crisp geometric icon badge for high-density rows and instrument headers.
class ExperienceIconTile extends StatelessWidget {
  const ExperienceIconTile(this.icon,
      {super.key, this.tone = ExperienceTone.neutral, this.size = 32});

  final IconData icon;
  final ExperienceTone tone;
  final double size;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final (background, foreground) = tone.palette(colors);
    final radius = BorderRadius.circular((size * .28).clamp(8.0, 11.0));
    return ExcludeSemantics(
      child: Container(
        width: size,
        height: size,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: Color.lerp(Colors.white, background, .86),
          borderRadius: radius,
          border: Border.all(
            color: foreground.withValues(alpha: .16),
          ),
        ),
        child: Icon(icon, size: size * .54, color: foreground),
      ),
    );
  }
}

/// Compact semantic pill badge used to highlight state categories cleanly.
class ExperienceStatusPill extends StatelessWidget {
  const ExperienceStatusPill({
    super.key,
    required this.label,
    this.icon,
    this.tone = ExperienceTone.neutral,
    this.dot = false,
    this.monospace = false,
    this.maxLines = 1,
  });

  final String label;
  final IconData? icon;
  final ExperienceTone tone;
  final bool dot;
  final bool monospace;
  final int maxLines;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final (surface, foreground) = tone.palette(colors);
    return DecoratedBox(
      decoration: BoxDecoration(
        color: surface,
        borderRadius: BorderRadius.circular(NetPilotRadii.pill),
        border: Border.all(color: tone.border(colors)),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2.5),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            if (dot) ...[
              Container(
                width: 6,
                height: 6,
                decoration: BoxDecoration(
                  color: foreground,
                  shape: BoxShape.circle,
                ),
              ),
              const SizedBox(width: 5),
            ] else if (icon != null) ...[
              Icon(icon, size: 12.5, color: foreground),
              const SizedBox(width: 4),
            ],
            Flexible(
              child: Text(
                label,
                maxLines: maxLines,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.labelSmall?.copyWith(
                  color: foreground,
                  fontWeight: FontWeight.w700,
                  fontFamily: monospace ? 'monospace' : null,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Architectural 1px-divided telemetry strip for dense numerical readouts.
class AeroGridStatStrip extends StatelessWidget {
  const AeroGridStatStrip({
    super.key,
    required this.items,
  });

  final List<({String label, String value, ExperienceTone tone})> items;

  @override
  Widget build(BuildContext context) {
    if (items.isEmpty) return const SizedBox.shrink();
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: colors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
        border: Border.all(color: colors.outlineVariant),
      ),
      child: IntrinsicHeight(
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            for (final (index, item) in items.indexed) ...[
              if (index > 0)
                VerticalDivider(width: 1, color: colors.outlineVariant),
              Expanded(
                child: Semantics(
                  label: item.label,
                  value: item.value,
                  excludeSemantics: true,
                  child: Padding(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 8, vertical: 7),
                    child: Column(
                      mainAxisAlignment: MainAxisAlignment.center,
                      children: [
                        Text(
                          item.value,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.titleSmall?.copyWith(
                            fontWeight: FontWeight.w800,
                            color: item.tone == ExperienceTone.neutral
                                ? colors.onSurface
                                : item.tone.palette(colors).$2,
                          ),
                        ),
                        const SizedBox(height: 1),
                        Text(
                          item.label,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          textAlign: TextAlign.center,
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: colors.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

abstract final class ExperienceMotion {
  static const curve = Curves.easeOutCubic;
  static const springCurve = Curves.easeOutBack;

  static Duration valueChange(BuildContext context) =>
      _duration(context, const Duration(milliseconds: 120));

  static Duration transition(BuildContext context) =>
      _duration(context, const Duration(milliseconds: 180));

  static Duration inspection(BuildContext context) =>
      _duration(context, const Duration(milliseconds: 220));

  static Duration _duration(BuildContext context, Duration duration) =>
      MediaQuery.disableAnimationsOf(context) ||
              MediaQuery.accessibleNavigationOf(context)
          ? Duration.zero
          : duration;
}

// Keep the outgoing step visible during its fade, with input and tickers
// owned only by the current step.
Widget experienceSwitchLayout(Widget? current, List<Widget> previous) {
  Widget entry(Widget child, {required bool active}) => TickerMode(
      key: child.key,
      enabled: active,
      child: ExcludeFocus(
          excluding: !active,
          child: IgnorePointer(
              ignoring: !active,
              child: ExcludeSemantics(excluding: !active, child: child))));
  return Stack(
      alignment: Alignment.topCenter,
      fit: StackFit.passthrough,
      children: [
        for (final child in previous) entry(child, active: false),
        if (current != null) entry(current, active: true),
      ]);
}

class ExperienceAnimatedSize extends StatelessWidget {
  const ExperienceAnimatedSize({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    final duration = ExperienceMotion.transition(context);
    if (duration == Duration.zero) return child;
    return AnimatedSize(
      duration: duration,
      curve: ExperienceMotion.curve,
      alignment: Alignment.topCenter,
      child: child,
    );
  }
}

extension KeyboardDismissAction on VoidCallback {
  VoidCallback get withKeyboardDismissed => () {
        FocusManager.instance.primaryFocus?.unfocus();
        this();
      };
}

void scrollToStart(BuildContext context, ScrollController controller) {
  if (!controller.hasClients) return;
  final duration = ExperienceMotion.inspection(context);
  if (duration == Duration.zero) {
    controller.jumpTo(0);
  } else {
    controller.animateTo(0, duration: duration, curve: ExperienceMotion.curve);
  }
}

/// Defers a route's initial read until after its first frame and entrance.
/// The owning State can cancel while the frame or the route is still pending.
VoidCallback runAfterRouteTransition(
    BuildContext context, VoidCallback action) {
  Animation<double>? animation;
  Timer? fallback;
  var pending = true;
  late final AnimationStatusListener listener;
  void cancel() {
    pending = false;
    animation?.removeStatusListener(listener);
    animation = null;
    fallback?.cancel();
  }

  void run() {
    if (!pending) return;
    cancel();
    if (context.mounted) action();
  }

  listener = (status) {
    if (status == AnimationStatus.completed) run();
    if (status == AnimationStatus.reverse ||
        status == AnimationStatus.dismissed) {
      cancel();
    }
  };
  WidgetsBinding.instance.addPostFrameCallback((_) {
    if (!pending || !context.mounted) return;
    final entrance = ModalRoute.of(context)?.animation;
    if (entrance?.status == AnimationStatus.reverse) return;
    if (ExperienceMotion.transition(context) == Duration.zero ||
        entrance == null ||
        entrance.isCompleted) {
      run();
      return;
    }
    animation = entrance;
    entrance.addStatusListener(listener);
    fallback = Timer(const Duration(milliseconds: 350), run);
  });
  return cancel;
}

/// Owns a deferred read for routes composed by a stateless presenter.
class AfterRouteTransition extends StatefulWidget {
  const AfterRouteTransition(
      {super.key, required this.onReady, required this.child});
  final VoidCallback onReady;
  final Widget child;

  @override
  State<AfterRouteTransition> createState() => _AfterRouteTransitionState();
}

class _AfterRouteTransitionState extends State<AfterRouteTransition> {
  late final VoidCallback _cancel;

  @override
  void initState() {
    super.initState();
    _cancel = runAfterRouteTransition(context, () => widget.onReady());
  }

  @override
  void dispose() {
    _cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.child;
}

/// Reserves the same strip for idle, animated and reduced-motion progress.
class ExperienceProgressSlot extends StatelessWidget {
  const ExperienceProgressSlot(
      {super.key, required this.busy, this.indicatorKey, this.label});

  static const height = 3.0;
  final bool busy;
  final Key? indicatorKey;
  final String? label;

  @override
  Widget build(BuildContext context) => SizedBox(
        height: height,
        width: double.infinity,
        child: !busy
            ? null
            : Semantics(
                label: label,
                liveRegion: true,
                child: ExperienceMotion.transition(context) == Duration.zero
                    ? ColoredBox(
                        key: indicatorKey,
                        color: Theme.of(context).colorScheme.primary)
                    : LinearProgressIndicator(
                        key: indicatorKey, minHeight: height),
              ),
      );
}

/// The surrounding readout owns semantics. Keep the resting child's original layout.
class ExperienceValueTransition extends StatefulWidget {
  const ExperienceValueTransition({super.key, required this.child});
  final Text child;

  @override
  State<ExperienceValueTransition> createState() =>
      _ExperienceValueTransitionState();
}

class _ExperienceValueTransitionState extends State<ExperienceValueTransition>
    with WidgetsBindingObserver {
  late bool _foreground;

  @override
  void initState() {
    super.initState();
    final binding = WidgetsBinding.instance;
    _foreground = binding.lifecycleState == null ||
        binding.lifecycleState == AppLifecycleState.resumed;
    binding.addObserver(this);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    final foreground = state == AppLifecycleState.resumed;
    if (_foreground != foreground) setState(() => _foreground = foreground);
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final duration = ExperienceMotion.valueChange(context);
    if (!_foreground ||
        duration == Duration.zero ||
        !TickerMode.valuesOf(context).enabled) {
      return widget.child;
    }
    return AnimatedSwitcher(
      duration: duration,
      switchInCurve: ExperienceMotion.curve,
      layoutBuilder: (current, previous) => previous.isEmpty
          ? current ?? const SizedBox.shrink()
          : Stack(
              alignment: AlignmentDirectional.centerStart,
              fit: StackFit.passthrough,
              children: [...previous, if (current != null) current]),
      child: widget.child,
    );
  }
}

/// Mounted only during a local read. Short reads never paint a placeholder.
class ExperienceLoadFeedback extends StatefulWidget {
  const ExperienceLoadFeedback(
      {super.key, required this.label, this.refreshing = false});
  final String label;
  final bool refreshing;

  @override
  State<ExperienceLoadFeedback> createState() => _ExperienceLoadFeedbackState();
}

class _ExperienceLoadFeedbackState extends State<ExperienceLoadFeedback> {
  late final Timer _delay;
  bool _visible = false;

  @override
  void initState() {
    super.initState();
    _delay = Timer(const Duration(milliseconds: 150),
        () => setState(() => _visible = true));
  }

  @override
  void dispose() {
    _delay.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedSwitcher(
      duration: ExperienceMotion.transition(context),
      switchInCurve: ExperienceMotion.curve,
      child: !_visible
          ? const SizedBox.shrink()
          : Align(
              alignment: AlignmentDirectional.centerStart,
              child: widget.refreshing
                  ? ExperienceStatusPill(
                      label: widget.label, tone: ExperienceTone.neutral)
                  : Semantics(
                      label: widget.label,
                      liveRegion: true,
                      child: SizedBox(
                        key: const Key('experience-load-skeleton'),
                        height: 56,
                        width: 200,
                        child: Column(
                            mainAxisAlignment: MainAxisAlignment.center,
                            crossAxisAlignment: CrossAxisAlignment.start,
                            spacing: 7,
                            children: [
                              for (final width in [176.0, 112.0])
                                Container(
                                    width: width,
                                    height: 8,
                                    decoration: BoxDecoration(
                                        color: NetPilotTheme.hairline,
                                        borderRadius:
                                            BorderRadius.circular(4))),
                            ]),
                      ))),
    );
  }
}

/// Subtle physical scale response on pointer contact without intercepting gestures.
class ExperienceTactile extends StatefulWidget {
  const ExperienceTactile({
    super.key,
    required this.child,
    this.enabled = true,
    this.pressedScale = 0.985,
  });

  final Widget child;
  final bool enabled;
  final double pressedScale;

  @override
  State<ExperienceTactile> createState() => _ExperienceTactileState();
}

class _ExperienceTactileState extends State<ExperienceTactile> {
  int? _pointer;

  void _release(PointerEvent event) {
    if (event.pointer == _pointer) setState(() => _pointer = null);
  }

  @override
  void didUpdateWidget(ExperienceTactile oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (!widget.enabled) _pointer = null;
  }

  @override
  Widget build(BuildContext context) {
    final duration = ExperienceMotion.transition(context);
    if (!widget.enabled || duration == Duration.zero) return widget.child;
    return Listener(
      behavior: HitTestBehavior.translucent,
      onPointerDown: (event) {
        if (_pointer == null) setState(() => _pointer = event.pointer);
      },
      onPointerUp: _release,
      onPointerCancel: _release,
      child: AnimatedScale(
        scale: _pointer == null ? 1.0 : widget.pressedScale,
        duration:
            _pointer == null ? duration : const Duration(milliseconds: 80),
        curve: ExperienceMotion.curve,
        child: widget.child,
      ),
    );
  }
}

/// Keeps the live page's semantics and touch targets mounted during navigation.
class ExperienceViewTransition extends StatefulWidget {
  const ExperienceViewTransition({
    super.key,
    required this.position,
    required this.child,
    this.axis = Axis.horizontal,
  }) : _sliver = false;

  const ExperienceViewTransition.sliver({
    super.key,
    required this.position,
    required this.child,
  })  : axis = Axis.vertical,
        _sliver = true;

  final int position;
  final Axis axis;
  final bool _sliver;
  final Widget child;

  @override
  State<ExperienceViewTransition> createState() =>
      _ExperienceViewTransitionState();
}

class _ExperienceViewTransitionState extends State<ExperienceViewTransition>
    with SingleTickerProviderStateMixin {
  late final _controller = AnimationController(vsync: this, value: 1);
  late final _progress =
      _controller.drive(CurveTween(curve: ExperienceMotion.curve));
  late final _opacity = _progress.drive(Tween(begin: .88, end: 1.0));
  double _travel = 0;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final duration = ExperienceMotion.transition(context);
    _controller.duration = duration;
    if (duration == Duration.zero) {
      _controller.value = 1;
    }
  }

  @override
  void didUpdateWidget(covariant ExperienceViewTransition oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.position != widget.position &&
        _controller.duration != Duration.zero) {
      _travel = widget.position > oldWidget.position ? 12 : -12;
      _controller.forward(from: 0);
    }
  }

  @override
  Widget build(BuildContext context) => widget._sliver
      ? SliverFadeTransition(
          opacity: _opacity, alwaysIncludeSemantics: true, sliver: widget.child)
      : AnimatedBuilder(
          animation: _progress,
          // Translate the existing opacity layer so the page keeps its recorded
          // picture throughout the transition without another full-screen layer.
          child: FadeTransition(
            opacity: _opacity,
            alwaysIncludeSemantics: true,
            child: widget.child,
          ),
          builder: (context, child) {
            final distance = _travel * (1 - _progress.value);
            final rtl = Directionality.of(context) == TextDirection.rtl;
            return Transform.translate(
              offset: widget.axis == Axis.vertical
                  ? Offset(0, distance)
                  : Offset(rtl ? -distance : distance, 0),
              child: child,
            );
          },
        );

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }
}

/// Choreographed Bento entrance: crisp upward glide + fade + micro-scale.
/// Immediately settles to identity when reduced motion is active.
class AeroGridEntrance extends StatefulWidget {
  const AeroGridEntrance({
    super.key,
    required this.child,
    this.order = 0,
    this.offsetY = 10,
  });

  final Widget child;
  final int order;
  final double offsetY;

  @override
  State<AeroGridEntrance> createState() => _AeroGridEntranceState();
}

class _AeroGridEntranceState extends State<AeroGridEntrance> {
  // Keep the panel mounted when the completed transition sheds its layers.
  final _contentKey = GlobalKey();

  @override
  Widget build(BuildContext context) {
    final content = KeyedSubtree(key: _contentKey, child: widget.child);
    final base = ExperienceMotion.inspection(context);
    if (base == Duration.zero) return content;
    final clampedOrder = widget.order.clamp(0, 6);
    final delayFraction = (clampedOrder * 0.10).clamp(0.0, 0.45);
    final total = Duration(
      milliseconds: base.inMilliseconds + clampedOrder * 45,
    );
    return TweenAnimationBuilder<double>(
      tween: Tween(begin: 0, end: 1),
      duration: total,
      curve: Interval(delayFraction, 1, curve: ExperienceMotion.curve),
      child: content,
      builder: (context, t, child) {
        if (t >= 1.0) return child!;
        final dy = widget.offsetY * (1 - t);
        final scale = 0.988 + 0.012 * t;
        return Opacity(
          opacity: t.clamp(0.0, 1.0),
          child: Transform.translate(
            offset: Offset(0, dy),
            child: Transform.scale(scale: scale, child: child),
          ),
        );
      },
    );
  }
}

/// Mutually exclusive views with equal hit areas and directional keyboard selection.
class ExperienceSegmentedControl<T> extends StatefulWidget {
  const ExperienceSegmentedControl({
    super.key,
    required this.segments,
    required this.selected,
    required this.onChanged,
  }) : assert(segments.length > 1);

  final List<ButtonSegment<T>> segments;
  final T selected;
  final ValueChanged<T>? onChanged;

  @override
  State<ExperienceSegmentedControl<T>> createState() =>
      _ExperienceSegmentedControlState<T>();
}

class _ExperienceSegmentedControlState<T>
    extends State<ExperienceSegmentedControl<T>> {
  final _focus = <T, FocusNode>{};

  @override
  void didUpdateWidget(ExperienceSegmentedControl<T> oldWidget) {
    super.didUpdateWidget(oldWidget);
    final values = widget.segments.map((segment) => segment.value).toSet();
    for (final value
        in _focus.keys.where((key) => !values.contains(key)).toList()) {
      _focus.remove(value)!.dispose();
    }
  }

  @override
  void dispose() {
    for (final node in _focus.values) {
      node.dispose();
    }
    super.dispose();
  }

  void _move(int index, int step) {
    final segments = widget.segments;
    for (var offset = 1; offset <= segments.length; offset++) {
      final next = segments[(index + step * offset) % segments.length];
      if (next.enabled) {
        _focus[next.value]?.requestFocus();
        widget.onChanged?.call(next.value);
        return;
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final segments = widget.segments;
    final index = segments.indexWhere((s) => s.value == widget.selected);
    final direction = Directionality.of(context) == TextDirection.ltr ? 1 : -1;
    final theme = Theme.of(context);
    final radius = BorderRadius.circular(NetPilotRadii.control);
    return DecoratedBox(
      decoration:
          BoxDecoration(color: const Color(0xffeef2f7), borderRadius: radius),
      child: Padding(
        padding: const EdgeInsets.all(3),
        child: IntrinsicWidth(
          child: Stack(children: [
            if (index >= 0)
              Positioned.fill(
                child: AnimatedAlign(
                  duration: ExperienceMotion.transition(context),
                  curve: ExperienceMotion.curve,
                  alignment: AlignmentDirectional(
                      -1 + 2 * index / (segments.length - 1), 0),
                  child: FractionallySizedBox(
                    widthFactor: 1 / segments.length,
                    heightFactor: 1,
                    child: DecoratedBox(
                        decoration: BoxDecoration(
                      color: Colors.white,
                      borderRadius: radius,
                      boxShadow: const [
                        BoxShadow(
                            color: Color(0x160f172a),
                            blurRadius: 3,
                            offset: Offset(0, 1))
                      ],
                    )),
                  ),
                ),
              ),
            Row(mainAxisSize: MainAxisSize.min, children: [
              for (final (i, segment) in segments.indexed)
                Expanded(
                    child: MergeSemantics(
                        child: Semantics(
                  selected: i == index,
                  inMutuallyExclusiveGroup: true,
                  child: Actions(
                    actions: {
                      DirectionalFocusIntent:
                          CallbackAction<DirectionalFocusIntent>(
                              onInvoke: (intent) {
                        switch (intent.direction) {
                          case TraversalDirection.left:
                            _move(i, -direction);
                          case TraversalDirection.right:
                            _move(i, direction);
                          default:
                            _focus[segment.value]
                                ?.focusInDirection(intent.direction);
                        }
                        return null;
                      }),
                    },
                    child: TextButton(
                      focusNode:
                          _focus.putIfAbsent(segment.value, FocusNode.new),
                      onPressed: widget.onChanged == null || !segment.enabled
                          ? null
                          : () {
                              if (i != index) widget.onChanged!(segment.value);
                            },
                      style: TextButton.styleFrom(
                        foregroundColor: i == index
                            ? NetPilotTheme.brand
                            : NetPilotTheme.graphMuted,
                        disabledForegroundColor: NetPilotTheme.graphMuted,
                        minimumSize: const Size(48, 48),
                        padding: const EdgeInsets.symmetric(
                            horizontal: 8, vertical: 5),
                        shape: RoundedRectangleBorder(borderRadius: radius),
                        textStyle: theme.textTheme.labelMedium
                            ?.copyWith(fontWeight: FontWeight.w700),
                      ).copyWith(
                          side: WidgetStateProperty.resolveWith((states) =>
                              states.contains(WidgetState.focused)
                                  ? const BorderSide(color: NetPilotTheme.brand)
                                  : BorderSide.none)),
                      child: Wrap(
                          alignment: WrapAlignment.center,
                          crossAxisAlignment: WrapCrossAlignment.center,
                          spacing: 4,
                          children: [
                            if (segment.icon case final icon?) icon,
                            if (segment.label case final label?) label,
                          ]),
                    ),
                  ),
                ))),
            ]),
          ]),
        ),
      ),
    );
  }
}

/// Keeps native radio-group navigation and checkbox semantics on the full row.
abstract final class ExperienceSelectionRow {
  static const _padding = EdgeInsets.symmetric(horizontal: 12, vertical: 2);
  static const divider = Divider(height: 1, indent: 12, endIndent: 12);

  static Widget _label(Widget child, bool enabled) => enabled
      ? child
      : DefaultTextStyle.merge(
          style: const TextStyle(color: NetPilotTheme.graphMuted),
          child: child);

  static Widget? _subtitle(Widget? subtitle, String? reason) => reason == null
      ? subtitle
      : Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          if (subtitle != null) subtitle,
          Text(reason, style: const TextStyle(color: NetPilotTheme.graphMuted)),
        ]);

  static Widget radio<T>({
    required T value,
    required bool enabled,
    required Widget title,
    Widget? subtitle,
    String? disabledReason,
  }) =>
      RadioListTile<T>(
        value: value,
        enabled: enabled,
        title: _label(title, enabled),
        subtitle: _subtitle(subtitle == null ? null : _label(subtitle, enabled),
            enabled ? null : disabledReason),
        activeColor: NetPilotTheme.brand,
        controlAffinity: ListTileControlAffinity.leading,
        contentPadding: _padding,
        dense: true,
      );

  static Widget checkbox({
    Key? key,
    FocusNode? focusNode,
    required bool value,
    required ValueChanged<bool?>? onChanged,
    required Widget title,
    Widget? subtitle,
    String? disabledReason,
  }) =>
      CheckboxListTile(
        key: key,
        focusNode: focusNode,
        value: value,
        onChanged: onChanged,
        title: _label(title, onChanged != null),
        subtitle:
            _subtitle(subtitle, onChanged == null ? disabledReason : null),
        activeColor: NetPilotTheme.brand,
        checkColor: Colors.white,
        controlAffinity: ListTileControlAffinity.leading,
        contentPadding: _padding,
        dense: true,
      );

  static Widget group(List<Widget> rows) => rows.isEmpty
      ? const SizedBox.shrink()
      : ExperienceSection(
          child: Column(children: [
          for (final (i, row) in rows.indexed) ...[if (i > 0) divider, row],
        ]));
}

/// Crisp 1px-framed architectural bento panel with refined subtle elevation.
class ExperienceSection extends StatelessWidget {
  const ExperienceSection(
      {super.key,
      this.tone = ExperienceTone.neutral,
      this.radius = NetPilotRadii.card,
      this.padding = EdgeInsets.zero,
      this.borderColor,
      required this.child});

  final ExperienceTone tone;
  final double radius;
  final EdgeInsetsGeometry padding;
  final Color? borderColor;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final (surface, _) = tone.palette(colors);
    final needsAttention =
        tone == ExperienceTone.caution || tone == ExperienceTone.error;
    final isAccent = tone == ExperienceTone.action ||
        tone == ExperienceTone.positive ||
        needsAttention;
    final fill = needsAttention
        ? Color.lerp(colors.surfaceContainerLowest, surface, .38)!
        : isAccent
            ? Color.lerp(colors.surfaceContainerLowest, surface, .14)!
            : colors.surfaceContainerLowest;
    final borderRadius = BorderRadius.circular(radius);
    return AnimatedContainer(
      duration: ExperienceMotion.transition(context),
      curve: ExperienceMotion.curve,
      decoration: BoxDecoration(
        borderRadius: borderRadius,
        boxShadow: [
          BoxShadow(
            color: colors.shadow.withValues(alpha: .048),
            blurRadius: 10,
            offset: const Offset(0, 2),
          ),
          BoxShadow(
            color: colors.shadow.withValues(alpha: .02),
            blurRadius: 2,
            offset: const Offset(0, 1),
          ),
        ],
      ),
      child: Material(
        color: fill,
        animateColor: true,
        animationDuration: ExperienceMotion.transition(context),
        shape: RoundedRectangleBorder(
          borderRadius: borderRadius,
          side: BorderSide(color: borderColor ?? tone.border(colors)),
        ),
        clipBehavior: Clip.antiAlias,
        child: padding == EdgeInsets.zero
            ? child
            : Padding(padding: padding, child: child),
      ),
    );
  }
}

/// A neutral section frame that lets its scrollable rows stay viewport-lazy.
class ExperienceSliverSection extends StatelessWidget {
  const ExperienceSliverSection({super.key, required this.sliver});

  final Widget sliver;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return DecoratedSliver(
      decoration: BoxDecoration(
        color: colors.surfaceContainerLowest,
        borderRadius: BorderRadius.circular(NetPilotRadii.card),
        border: Border.all(color: colors.outlineVariant),
        boxShadow: [
          BoxShadow(
            color: colors.shadow.withValues(alpha: .048),
            blurRadius: 10,
            offset: const Offset(0, 2),
          ),
          BoxShadow(
            color: colors.shadow.withValues(alpha: .02),
            blurRadius: 2,
            offset: const Offset(0, 1),
          ),
        ],
      ),
      sliver: SliverPadding(
        padding: const EdgeInsets.all(1),
        sliver: sliver,
      ),
    );
  }
}

class ExperienceSectionHeading extends StatelessWidget {
  const ExperienceSectionHeading(this.label,
      {super.key, this.trailing, this.compact = false});

  final String label;
  final Widget? trailing;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return Semantics(
      header: true,
      child: Padding(
        padding: EdgeInsets.only(
            top: compact ? 2 : 10, bottom: compact ? 2 : 6, left: 2, right: 2),
        child: Row(
          children: [
            Expanded(
              child: Text(
                label,
                style: Theme.of(context).textTheme.titleSmall?.copyWith(
                      fontSize: compact ? 13 : 13.5,
                      color: colors.onSurface,
                      fontWeight: FontWeight.w800,
                      letterSpacing: -0.2,
                    ),
              ),
            ),
            if (trailing != null) trailing!,
          ],
        ),
      ),
    );
  }
}

class ExperiencePageContent extends StatelessWidget {
  const ExperiencePageContent({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) => Align(
        alignment: Alignment.topCenter,
        child: ConstrainedBox(
          constraints: const BoxConstraints(
            maxWidth: NetPilotLayout.maximumContentWidth,
          ),
          child: child,
        ),
      );
}

const compactSheetListLimit = 12;

/// Keeps short sheets compact and leaves room for the list even when the
/// keyboard or a large text scale squeezes the header or footer.
class SheetListLayout extends StatelessWidget {
  const SheetListLayout({
    super.key,
    required this.builder,
    this.shrinkWrap = false,
    this.preferredHeight,
    this.header,
    this.footer,
  });

  final bool shrinkWrap;
  final double? preferredHeight;
  final Widget Function(bool shrinkWrap) builder;
  final Widget? header, footer;

  @override
  Widget build(BuildContext context) {
    final list = builder(shrinkWrap);
    return LayoutBuilder(builder: (context, sheet) {
      Widget fitControls(Widget child) => ConstrainedBox(
            constraints: BoxConstraints(maxHeight: sheet.maxHeight / 2),
            child: SingleChildScrollView(primary: false, child: child),
          );
      return Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (header case final header?) fitControls(header),
          Flexible(
            child: LayoutBuilder(
                builder: (context, available) => SizedBox(
                      height: shrinkWrap
                          ? null
                          : available.constrainHeight(
                              preferredHeight ?? available.maxHeight),
                      child: list,
                    )),
          ),
          if (footer case final footer?) fitControls(footer),
        ],
      );
    });
  }
}

class ExperienceSheetHeader extends StatelessWidget {
  const ExperienceSheetHeader({
    super.key,
    required this.title,
    this.icon,
    this.leading,
    this.trailing,
  }) : assert(icon != null || leading != null);

  final Widget title;
  final IconData? icon;
  final Widget? leading;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) => Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          const SizedBox(height: 10),
          const ExcludeSemantics(
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: Color(0xffcbd5e1),
                borderRadius: BorderRadius.all(Radius.circular(4)),
              ),
              child: SizedBox(width: 36, height: 4),
            ),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 6, 8, 6),
            child: Row(
              children: [
                leading ??
                    ExperienceIconTile(icon!, tone: ExperienceTone.action),
                const SizedBox(width: 10),
                Expanded(
                  child: Semantics(
                    header: true,
                    child: DefaultTextStyle.merge(
                      style: Theme.of(context).textTheme.titleLarge,
                      child: title,
                    ),
                  ),
                ),
                if (trailing != null) trailing!,
              ],
            ),
          ),
        ],
      );
}

/// Secondary information that wraps alongside a decorative icon.
class ExperienceInfoStrip extends StatelessWidget {
  const ExperienceInfoStrip({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final (fill, ink) = ExperienceTone.neutral.palette(theme.colorScheme);
    return DecoratedBox(
      decoration: BoxDecoration(
        color: fill,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 8,
          children: [
            ExcludeSemantics(
              child: Icon(Icons.info_outline_rounded, color: ink, size: 16),
            ),
            Expanded(
              child: DefaultTextStyle.merge(
                style: theme.textTheme.bodySmall!.copyWith(color: ink),
                child: child,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Compact instrument message banner; its action never steals text width.
class ExperienceMessage extends StatelessWidget {
  const ExperienceMessage({
    super.key,
    required this.icon,
    required this.title,
    this.body,
    this.action,
    this.details,
    this.tone = ExperienceTone.neutral,
  });

  final IconData icon;
  final String title;
  final String? body;
  final Widget? action, details;
  final ExperienceTone tone;

  @override
  Widget build(BuildContext context) => ExperienceSection(
        tone: tone,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  ExperienceIconTile(icon, tone: tone, size: 32),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(title,
                            style: Theme.of(context).textTheme.titleSmall),
                        if (body != null) ...[
                          const SizedBox(height: 2),
                          Text(body!,
                              style: Theme.of(context)
                                  .textTheme
                                  .bodySmall
                                  ?.copyWith(
                                      color: Theme.of(context)
                                          .colorScheme
                                          .onSurfaceVariant)),
                        ],
                      ],
                    ),
                  ),
                ],
              ),
              if (details != null) details!,
              if (action != null) ...[
                const SizedBox(height: 8),
                Align(alignment: AlignmentDirectional.centerEnd, child: action),
              ],
            ],
          ),
        ),
      );
}
