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
}

/// A small icon surface shared by task entry points and their result states.
class ExperienceIconTile extends StatelessWidget {
  const ExperienceIconTile(this.icon,
      {super.key, this.tone = ExperienceTone.neutral, this.size = 36});

  final IconData icon;
  final ExperienceTone tone;
  final double size;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final (background, foreground) = tone.palette(colors);
    return ExcludeSemantics(
      child: Container(
        width: size,
        height: size,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: background,
          borderRadius: BorderRadius.circular(10),
        ),
        child: Icon(icon, size: size * .53, color: foreground),
      ),
    );
  }
}

abstract final class ExperienceMotion {
  static const curve = Curves.easeOutCubic;

  static Duration transition(BuildContext context) =>
      _duration(context, const Duration(milliseconds: 160));

  static Duration inspection(BuildContext context) =>
      _duration(context, const Duration(milliseconds: 220));

  static Duration _duration(BuildContext context, Duration duration) =>
      MediaQuery.disableAnimationsOf(context) ||
              MediaQuery.accessibleNavigationOf(context)
          ? Duration.zero
          : duration;
}

/// Keeps the live page's semantics and touch targets mounted during navigation.
class ExperienceViewTransition extends StatefulWidget {
  const ExperienceViewTransition({
    super.key,
    required this.position,
    required this.child,
    this.axis = Axis.horizontal,
  });

  final int position;
  final Axis axis;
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
  late final _opacity = _progress.drive(Tween(begin: .92, end: 1.0));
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
      _travel = widget.position > oldWidget.position ? 8 : -8;
      _controller.forward(from: 0);
    }
  }

  @override
  Widget build(BuildContext context) => FadeTransition(
        opacity: _opacity,
        alwaysIncludeSemantics: true,
        child: AnimatedBuilder(
          animation: _progress,
          child: widget.child,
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
        ),
      );

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }
}

/// A quiet surface with a consistent shape and a clipped ink response.
class ExperienceSection extends StatelessWidget {
  const ExperienceSection(
      {super.key, this.tone = ExperienceTone.neutral, required this.child});

  final ExperienceTone tone;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final (surface, accent) = tone.palette(colors);
    final needsAttention =
        tone == ExperienceTone.caution || tone == ExperienceTone.error;
    return Material(
      color: needsAttention
          ? Color.lerp(colors.surfaceContainerLowest, surface, .38)
          : colors.surfaceContainerLowest,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(NetPilotRadii.card),
        side: BorderSide(
          color: needsAttention
              ? Color.lerp(surface, accent, .17)!
              : colors.outlineVariant.withValues(alpha: .62),
        ),
      ),
      clipBehavior: Clip.antiAlias,
      child: child,
    );
  }
}

class ExperienceSectionHeading extends StatelessWidget {
  const ExperienceSectionHeading(this.label, {super.key});

  final String label;

  @override
  Widget build(BuildContext context) => Semantics(
        header: true,
        child: Padding(
          padding: const EdgeInsets.only(top: 16, bottom: 8),
          child: Text(
            label,
            style: Theme.of(context).textTheme.titleSmall?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
          ),
        ),
      );
}

/// A message can grow with font size; its action never steals text width.
class ExperienceMessage extends StatelessWidget {
  const ExperienceMessage({
    super.key,
    required this.icon,
    required this.title,
    this.body,
    this.action,
    this.tone = ExperienceTone.neutral,
  });

  final IconData icon;
  final String title;
  final String? body;
  final Widget? action;
  final ExperienceTone tone;

  @override
  Widget build(BuildContext context) => ExperienceSection(
        tone: tone,
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  ExperienceIconTile(icon, tone: tone, size: 36),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(title,
                            style: Theme.of(context).textTheme.titleMedium),
                        if (body != null) ...[
                          const SizedBox(height: 4),
                          Text(body!,
                              style: Theme.of(context)
                                  .textTheme
                                  .bodyMedium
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
              if (action != null) ...[
                const SizedBox(height: 8),
                Align(alignment: Alignment.centerRight, child: action),
              ],
            ],
          ),
        ),
      );
}
