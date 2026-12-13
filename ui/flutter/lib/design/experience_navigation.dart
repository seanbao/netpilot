import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_route.dart';
import '../app_strings.dart';
import 'experience_components.dart';
import 'experience_strings.dart';

const connectionDestinationIdentifier = 'netpilot.nav.home';
const activityDestinationIdentifier = 'netpilot.nav.activity';
const profilesDestinationIdentifier = 'netpilot.nav.profiles';

/// The same three task destinations move between the tablet toolbar and the
/// phone's bottom edge without changing the controller's selected route.
class ExperienceNavigation extends StatelessWidget {
  const ExperienceNavigation({
    super.key,
    required this.route,
    required this.onSelected,
    this.inToolbar = false,
  });

  final HomeRoute route;
  final ValueChanged<HomeRoute> onSelected;
  final bool inToolbar;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final destinations = [
      (HomeRoute.home, t.connectionWorkspace, connectionDestinationIdentifier),
      (HomeRoute.activity, t.accessWorkspace, activityDestinationIdentifier),
      (
        HomeRoute.advancedProfiles,
        t.profilesWorkspace,
        profilesDestinationIdentifier
      ),
    ];
    final colors = Theme.of(context).colorScheme;
    final shortScreen = MediaQuery.sizeOf(context).height < 440;
    final large = MediaQuery.textScalerOf(context).scale(1) > 1.3;
    final compact = inToolbar ? large : shortScreen;
    final navigation = Stack(
      children: [
        Positioned.fill(
          child: _Selection(
            index: route.primaryDestinationIndex,
            inToolbar: inToolbar,
            compact: compact,
          ),
        ),
        Row(children: [
          for (final (target, label, identifier) in destinations)
            Expanded(
              child: _TaskDestination(
                target: target,
                label: label,
                identifier: identifier,
                selected: route.primaryDestination == target,
                inToolbar: inToolbar,
                compact: compact,
                onSelected: onSelected,
              ),
            ),
        ]),
      ],
    );
    if (inToolbar) {
      return Material(
        color: Colors.white.withValues(alpha: .58),
        shape: const StadiumBorder(side: BorderSide(color: Colors.white)),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 4),
          child: navigation,
        ),
      );
    }
    return Material(
      color: colors.surfaceContainerLowest,
      shape: const Border(top: BorderSide(color: NetPilotTheme.hairline)),
      child: SafeArea(
        top: false,
        minimum: const EdgeInsets.symmetric(horizontal: 6),
        child: LayoutBuilder(builder: (context, constraints) {
          // Even a very narrow split window needs three full-size tap targets.
          final minimum =
              NetPilotLayout.minimumTouchTarget * destinations.length;
          if (constraints.maxWidth >= minimum) return navigation;
          return SingleChildScrollView(
            scrollDirection: Axis.horizontal,
            child: SizedBox(width: minimum, child: navigation),
          );
        }),
      ),
    );
  }
}

class _Selection extends StatelessWidget {
  const _Selection({
    required this.index,
    required this.inToolbar,
    required this.compact,
  });

  final int index;
  final bool inToolbar;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final duration = ExperienceMotion.inspection(context);
    final alignment = AlignmentDirectional((index - 1).toDouble(), 0);
    final marker = FractionallySizedBox(
      widthFactor: 1 / 3,
      child: Align(
        alignment:
            inToolbar || compact ? Alignment.center : Alignment.topCenter,
        child: Padding(
          padding: EdgeInsets.symmetric(
            horizontal: inToolbar ? 3 : 0,
            vertical: inToolbar || compact ? 0 : 7,
          ),
          child: DecoratedBox(
            key: const ValueKey('primary-destination-marker'),
            decoration: BoxDecoration(
              color: inToolbar
                  ? colors.surfaceContainerLowest
                  : colors.primaryContainer,
              borderRadius: BorderRadius.circular(NetPilotRadii.pill),
              boxShadow: inToolbar
                  ? const [
                      BoxShadow(
                        color: Color(0x1821508a),
                        blurRadius: 10,
                        offset: Offset(0, 3),
                      ),
                      BoxShadow(color: Color(0x12315b90), blurRadius: 2),
                    ]
                  : null,
            ),
            child: SizedBox(
              width: inToolbar ? double.infinity : 52,
              height: inToolbar
                  ? (NetPilotLayout.compactControlsOf(
                          MediaQuery.sizeOf(context))
                      ? 34
                      : 38)
                  : 29,
            ),
          ),
        ),
      ),
    );
    return IgnorePointer(
      child: duration == Duration.zero
          ? Align(alignment: alignment, child: marker)
          : AnimatedAlign(
              duration: duration,
              curve: ExperienceMotion.curve,
              alignment: alignment,
              child: marker),
    );
  }
}

class _TaskDestination extends StatelessWidget {
  const _TaskDestination({
    required this.target,
    required this.label,
    required this.identifier,
    required this.selected,
    required this.inToolbar,
    required this.compact,
    required this.onSelected,
  });

  final HomeRoute target;
  final String label;
  final String identifier;
  final bool selected;
  final bool inToolbar;
  final bool compact;
  final ValueChanged<HomeRoute> onSelected;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final foreground =
        selected ? NetPilotTheme.navigation : colors.onSurfaceVariant;
    final dense = NetPilotLayout.compactControlsOf(MediaQuery.sizeOf(context));
    final text = Text(
      label,
      textAlign: TextAlign.center,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: Theme.of(context).textTheme.labelMedium?.copyWith(
            fontSize: inToolbar ? (dense ? 13 : 14) : 12,
            letterSpacing: .2,
            color: foreground,
            height: 1.25,
            fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
          ),
    );
    final glyph = SizedBox.square(
      dimension: inToolbar ? (dense ? 18 : 20) : (dense ? 20 : 23),
      child: CustomPaint(painter: _NavigationGlyph(target, foreground)),
    );
    return Semantics(
      identifier: identifier,
      label: target == HomeRoute.home
          ? (context.t.isZh ? '连接主页' : 'Connection home')
          : label,
      selected: selected,
      button: true,
      onTap: () => onSelected(target),
      child: ExcludeSemantics(
        child: ExperienceTactile(
          pressedScale: 0.95,
          child: Material(
            color: Colors.transparent,
            child: Tooltip(
              message: label,
              child: InkWell(
                onTap: () => onSelected(target),
                borderRadius: BorderRadius.circular(inToolbar ? 24 : 16),
                hoverColor: colors.primary.withValues(alpha: .05),
                focusColor: colors.primary.withValues(alpha: .16),
                child: ConstrainedBox(
                  constraints: const BoxConstraints(minHeight: 48),
                  child: Center(
                    heightFactor: 1,
                    child: compact
                        ? glyph
                        : inToolbar
                            ? Row(
                                mainAxisAlignment: MainAxisAlignment.center,
                                children: [
                                  glyph,
                                  const SizedBox(width: 8),
                                  Flexible(child: text),
                                ],
                              )
                            : Padding(
                                padding: EdgeInsets.only(
                                    top: 7, bottom: dense ? 6 : 12),
                                child: Column(
                                  mainAxisSize: MainAxisSize.min,
                                  children: [
                                    SizedBox(
                                        height: 29,
                                        child: Center(child: glyph)),
                                    const SizedBox(height: 2),
                                    text,
                                  ],
                                ),
                              ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// The toolbar and bottom bar share the same 24-unit outline symbols.
class _NavigationGlyph extends CustomPainter {
  const _NavigationGlyph(this.target, this.color);
  final HomeRoute target;
  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.scale(size.width / 24, size.height / 24);
    final stroke = Paint()
      ..color = color
      ..strokeWidth = 2
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round;
    final path = Path();
    switch (target.primaryDestination) {
      case HomeRoute.home:
        path
          ..moveTo(12, 2)
          ..lineTo(12, 12)
          ..moveTo(6.2, 5.1)
          ..arcToPoint(const Offset(17.8, 5.1),
              radius: const Radius.circular(9),
              largeArc: true,
              clockwise: false);
      case HomeRoute.activity:
        path
          ..moveTo(3, 12)
          ..lineTo(7, 12)
          ..lineTo(10, 4)
          ..lineTo(14.2, 20)
          ..lineTo(17, 12)
          ..lineTo(21, 12)
          ..moveTo(4, 18)
          ..lineTo(6, 18)
          ..moveTo(18, 6)
          ..lineTo(20, 6);
      default:
        path
          ..addRRect(RRect.fromRectAndRadius(
              const Rect.fromLTWH(3, 3, 18, 18), const Radius.circular(1.5)))
          ..moveTo(7, 9)
          ..lineTo(11, 9)
          ..moveTo(14, 9)
          ..lineTo(17, 9)
          ..moveTo(11, 7.5)
          ..lineTo(11, 10.5)
          ..moveTo(7, 15)
          ..lineTo(14, 15)
          ..moveTo(17, 15)
          ..lineTo(17.01, 15)
          ..moveTo(14, 13.5)
          ..lineTo(14, 16.5);
    }
    canvas.drawPath(path, stroke);
  }

  @override
  bool shouldRepaint(_NavigationGlyph oldDelegate) =>
      target != oldDelegate.target || color != oldDelegate.color;
}
