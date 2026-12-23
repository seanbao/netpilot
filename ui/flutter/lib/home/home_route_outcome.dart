import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';

/// Classify only what this connection recorded. An eligible backup may never
/// have been dialed. Today's grants cannot explain an earlier connection.
enum HomeRouteOutcome {
  changed,
  trial,
  fallback,
  compared,
  kept,
  single,
  originalRule,
  deferred,
  unrecorded;

  static HomeRouteOutcome of(RuntimeObservationView flow) {
    final review = flow.routeDecision?.review;
    if (flow.routeSource == RuntimeRouteSource.unknown) return unrecorded;
    // The policy receipt takes precedence over a changed exit name. Neither
    // a fixed route nor a single eligible exit demonstrates a better path.
    if (review?.basis == RuntimeSelectionBasis.fixed ||
        review?.basis == RuntimeSelectionBasis.onlyEligible) {
      return single;
    }
    if (flow.routeSource == RuntimeRouteSource.netpilot) {
      return switch (flow.routeDecision?.reason) {
        RuntimeRouteChangeReason.trial => trial,
        RuntimeRouteChangeReason.fallback => fallback,
        _
            when flow.routeDecision?.review?.basis ==
                RuntimeSelectionBasis.exploration =>
          trial,
        _
            when flow.routeDecision?.review?.basis ==
                RuntimeSelectionBasis.fallback =>
          fallback,
        _ => changed,
      };
    }
    if (review == null) {
      return flow.routeDecision?.originalAdapter.isNotEmpty == true
          ? originalRule
          : unrecorded;
    }
    if (review.detail?.deferredTrial == true) return deferred;
    if (review.detail == RuntimeSelectionDetail.tcpConnectRace) return compared;
    return switch (review.basis) {
      RuntimeSelectionBasis.exploration => trial,
      RuntimeSelectionBasis.fallback => fallback,
      RuntimeSelectionBasis.tlsRace ||
      RuntimeSelectionBasis.transferRetained =>
        compared,
      RuntimeSelectionBasis.onlyEligible ||
      RuntimeSelectionBasis.fixed =>
        single,
      _ => kept,
    };
  }

  String label(bool zh) => switch (this) {
        changed => zh ? '智能改选' : 'Rerouted',
        trial => zh ? '试用线路' : 'Trial',
        fallback => zh ? '备用接手' : 'Fallback',
        compared => zh ? '比较后保留' : 'Kept after testing',
        kept => zh ? '沿用原路' : 'Kept original',
        single => zh ? '固定或单路' : 'Fixed or single',
        originalRule => zh ? '按配置' : 'Configured',
        deferred => zh ? '暂缓试路' : 'Deferred',
        unrecorded => zh ? '依据未记录' : 'No evidence',
      };

  Color get color => switch (this) {
        changed => NetPilotTheme.selectedRoute,
        trial => NetPilotTheme.brandDeep,
        fallback => NetPilotTheme.navigation,
        compared => NetPilotTheme.healthy,
        kept => NetPilotTheme.navigation,
        single => NetPilotTheme.brandDeep,
        originalRule => NetPilotTheme.graphMuted,
        deferred => NetPilotTheme.selectedRoute,
        unrecorded => NetPilotTheme.graphMuted,
      };

  IconData get icon => switch (this) {
        changed => Icons.auto_awesome_rounded,
        trial => Icons.explore_outlined,
        fallback => Icons.alt_route_rounded,
        compared => Icons.done_all_rounded,
        kept => Icons.east_rounded,
        single => Icons.linear_scale_rounded,
        originalRule => Icons.rule_rounded,
        deferred => Icons.schedule_rounded,
        unrecorded => Icons.help_outline_rounded,
      };
}

/// The counts and filter always refer to the same live, app-scoped set.
class HomeRouteOutcomeFilters extends StatelessWidget {
  const HomeRouteOutcomeFilters({
    super.key,
    required this.counts,
    required this.selected,
    required this.onChanged,
  });

  final Map<HomeRouteOutcome, int> counts;
  final HomeRouteOutcome? selected;
  final ValueChanged<HomeRouteOutcome?> onChanged;

  @override
  Widget build(BuildContext context) {
    final zh = context.t.isZh;
    final total = counts.values.fold<int>(0, (a, b) => a + b);
    Widget chip(HomeRouteOutcome? kind) {
      final active = kind == selected;
      final theme = Theme.of(context);
      final accent = kind?.color ?? NetPilotTheme.engineNavy;
      final dark = theme.brightness == Brightness.dark;
      final color = dark ? Color.lerp(accent, Colors.white, .57)! : accent;
      final selectedInk = dark ? NetPilotTheme.engineNavy : Colors.white;
      final count = kind == null ? total : counts[kind] ?? 0;
      final label = kind?.label(zh) ?? (zh ? '全部' : 'All');
      return ChoiceChip(
        key: ValueKey('route-outcome-${kind?.name ?? 'all'}'),
        label: Text('$label $count'),
        showCheckmark: false,
        selected: active,
        selectedColor: color,
        backgroundColor: color.withValues(alpha: .065),
        labelStyle: Theme.of(context).textTheme.labelMedium?.copyWith(
            fontWeight: FontWeight.w700, color: active ? selectedInk : color),
        side: BorderSide.none,
        shape: const StadiumBorder(),
        padding: const EdgeInsets.symmetric(horizontal: 3),
        onSelected: (_) => onChanged(active ? null : kind),
      );
    }

    return Wrap(
        spacing: 5,
        crossAxisAlignment: WrapCrossAlignment.center,
        children: [
          chip(null),
          for (final kind in HomeRouteOutcome.values)
            if (counts.containsKey(kind) || kind == selected) chip(kind),
        ]);
  }
}

class HomeRouteOutcomeBadge extends StatelessWidget {
  const HomeRouteOutcomeBadge(
      {super.key, required this.outcome, required this.detail});
  final HomeRouteOutcome outcome;
  final String detail;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final dark = theme.brightness == Brightness.dark;
    final color =
        dark ? Color.lerp(outcome.color, Colors.white, .55)! : outcome.color;
    final label = outcome.label(context.t.isZh);
    return Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Padding(
          padding: const EdgeInsets.only(top: 1),
          child: Icon(outcome.icon, size: 16, color: color)),
      const SizedBox(width: 5),
      Expanded(
          child: Text.rich(
              TextSpan(children: [
                TextSpan(
                    text: label,
                    style:
                        TextStyle(color: color, fontWeight: FontWeight.w700)),
                if (detail.isNotEmpty) TextSpan(text: ' · $detail'),
              ]),
              style: Theme.of(context).textTheme.bodySmall?.copyWith(
                  color: dark
                      ? theme.colorScheme.onSurfaceVariant
                      : NetPilotTheme.graphMuted,
                  height: 1.45),
              maxLines: 3,
              overflow: TextOverflow.ellipsis))
    ]);
  }
}
