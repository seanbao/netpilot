import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_route.dart';
import '../app_strings.dart';
import 'experience_components.dart';
import 'experience_strings.dart';

const connectionDestinationIdentifier = 'netpilot.nav.home';
const activityDestinationIdentifier = 'netpilot.nav.activity';
const profilesDestinationIdentifier = 'netpilot.nav.profiles';

/// Three daily tasks map to existing authoritative controller routes.
class ExperienceNavigation extends StatelessWidget {
  const ExperienceNavigation({
    super.key,
    required this.route,
    required this.onSelected,
    this.rail = false,
    this.extended = false,
  });

  final HomeRoute route;
  final ValueChanged<HomeRoute> onSelected;
  final bool rail;
  final bool extended;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final destinations = [
      (
        HomeRoute.home,
        t.connectionWorkspace,
        Icons.power_settings_new_rounded,
        connectionDestinationIdentifier
      ),
      (
        HomeRoute.activity,
        t.accessWorkspace,
        Icons.route_outlined,
        activityDestinationIdentifier
      ),
      (
        HomeRoute.advancedProfiles,
        t.profilesWorkspace,
        Icons.folder_open_outlined,
        profilesDestinationIdentifier
      ),
    ];
    final colors = Theme.of(context).colorScheme;
    final shortScreen = MediaQuery.sizeOf(context).height < 440;
    final items = <Widget>[
      for (final (target, label, icon, identifier) in destinations)
        _TaskDestination(
          target: target,
          label: label,
          icon: icon,
          identifier: identifier,
          selected: route.primaryDestination == target,
          rail: rail,
          extended: extended,
          compact: rail
              ? !extended && MediaQuery.textScalerOf(context).scale(1) > 1.3
              : shortScreen,
          onSelected: onSelected,
        ),
    ];
    return Material(
      color: colors.surfaceContainerLowest,
      child: DecoratedBox(
        decoration: BoxDecoration(
          border: rail
              ? BorderDirectional(end: BorderSide(color: colors.outlineVariant))
              : Border(top: BorderSide(color: colors.outlineVariant)),
        ),
        child: SafeArea(
          top: false,
          child: rail
              ? SizedBox(
                  width: extended ? 184 : 80,
                  child: SingleChildScrollView(
                    padding: EdgeInsets.symmetric(
                        vertical: 12, horizontal: extended ? 12 : 4),
                    child: Column(children: items),
                  ),
                )
              : Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 8),
                  child: Stack(
                    children: [
                      Positioned.fill(
                        child: _BottomSelection(
                            index: route.primaryDestinationIndex),
                      ),
                      IntrinsicHeight(
                        child: Row(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            for (final item in items) Expanded(child: item)
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
        ),
      ),
    );
  }
}

class _BottomSelection extends StatelessWidget {
  const _BottomSelection({required this.index});

  final int index;

  @override
  Widget build(BuildContext context) {
    final duration = ExperienceMotion.inspection(context);
    final alignment = AlignmentDirectional((index - 1).toDouble(), 0);
    final marker = FractionallySizedBox(
      widthFactor: 1 / 3,
      child: Center(
          child: DecoratedBox(
        key: const ValueKey('primary-destination-marker'),
        decoration: BoxDecoration(
          color: Theme.of(context).colorScheme.primaryContainer,
          borderRadius: BorderRadius.circular(NetPilotRadii.control),
        ),
        child: const SizedBox(width: 88, height: 42),
      )),
    );
    return IgnorePointer(
        child: duration == Duration.zero
            ? Align(alignment: alignment, child: marker)
            : AnimatedAlign(
                duration: duration,
                curve: ExperienceMotion.curve,
                alignment: alignment,
                child: marker));
  }
}

class _TaskDestination extends StatelessWidget {
  const _TaskDestination({
    required this.target,
    required this.label,
    required this.icon,
    required this.identifier,
    required this.selected,
    required this.rail,
    required this.extended,
    required this.compact,
    required this.onSelected,
  });

  final HomeRoute target;
  final String label;
  final IconData icon;
  final String identifier;
  final bool selected;
  final bool rail;
  final bool extended;
  final bool compact;
  final ValueChanged<HomeRoute> onSelected;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final foreground = selected ? colors.primary : colors.onSurfaceVariant;
    final duration = ExperienceMotion.transition(context);
    final horizontal = rail
        ? extended
        : !compact &&
            MediaQuery.sizeOf(context).width >= 340 &&
            MediaQuery.textScalerOf(context).scale(1) <= 1.3;
    final text = Text(
      label,
      textAlign: rail && extended ? TextAlign.start : TextAlign.center,
      style: Theme.of(context).textTheme.labelMedium?.copyWith(
            color: foreground,
            fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
          ),
    );
    final glyph = Icon(
      selected && target == HomeRoute.advancedProfiles
          ? Icons.folder_rounded
          : selected && target == HomeRoute.activity
              ? Icons.route_rounded
              : icon,
      color: foreground,
      size: 20,
    );
    final radius = BorderRadius.circular(NetPilotRadii.control);
    return Semantics(
      identifier: identifier,
      label: label,
      selected: selected,
      button: true,
      onTap: () => onSelected(target),
      child: ExcludeSemantics(
        child: Padding(
          padding: EdgeInsets.symmetric(
              horizontal: 2, vertical: rail || compact ? 4 : 7),
          child: Material(
            color: rail && selected
                ? colors.secondaryContainer
                : Colors.transparent,
            animateColor: rail,
            animationDuration: duration,
            borderRadius: radius,
            child: Tooltip(
              message: label,
              child: InkWell(
                onTap: () => onSelected(target),
                borderRadius: radius,
                focusColor: colors.primary.withValues(alpha: .16),
                child: Container(
                  width: rail ? double.infinity : null,
                  constraints: BoxConstraints(
                      minHeight: rail || compact ? 48 : 52, minWidth: 48),
                  padding: EdgeInsets.symmetric(
                      horizontal: extended ? 12 : 4, vertical: compact ? 2 : 7),
                  alignment: extended
                      ? AlignmentDirectional.centerStart
                      : Alignment.center,
                  child: compact
                      ? glyph
                      : horizontal
                          ? Row(
                              mainAxisSize: extended
                                  ? MainAxisSize.max
                                  : MainAxisSize.min,
                              children: [
                                glyph,
                                SizedBox(width: extended ? 10 : 6),
                                Flexible(child: text),
                              ],
                            )
                          : Column(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                glyph,
                                const SizedBox(height: 2),
                                text
                              ],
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
