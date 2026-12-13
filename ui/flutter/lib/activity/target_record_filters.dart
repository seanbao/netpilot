import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';
import 'target_recent_result.dart';

enum ObservedPathKind { direct, node, group }

/// Counts are for loaded targets matching the address and protocol. The result
/// filter is applied afterwards, so alternate routes remain easy to discover.
class ObservedPathFilters extends StatelessWidget {
  const ObservedPathFilters({
    super.key,
    required this.selected,
    required this.counts,
    required this.total,
    required this.onChanged,
    required this.hasResultFilter,
    required this.onShowAll,
    this.attention,
  });

  final ObservedPathKind? selected;
  final Map<ObservedPathKind, int> counts;
  final int total;
  final ValueChanged<ObservedPathKind?> onChanged;
  final bool hasResultFilter;
  final VoidCallback onShowAll;
  final Widget? attention;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final compact =
        NetPilotLayout.compactControlsOf(MediaQuery.sizeOf(context));
    Widget chip(ObservedPathKind? kind) {
      final label = switch (kind) {
        null => text('全部', 'All paths'),
        ObservedPathKind.direct => text('直连', 'Direct'),
        ObservedPathKind.node => text('节点', 'Node'),
        ObservedPathKind.group => text('策略组', 'Group'),
      };
      final count = kind == null ? total : counts[kind] ?? 0;
      final active = kind == selected && (kind != null || !hasResultFilter);
      return FilterChip(
        key: ValueKey('target-path-${kind?.name ?? 'all'}'),
        label: Text('$label  $count'),
        tooltip: text('观察路径 · $label · $count 个已加载目标',
            'Observed path · $label · $count loaded targets'),
        selected: active,
        showCheckmark: false,
        padding: EdgeInsets.symmetric(
            horizontal: compact ? 2 : 4, vertical: compact ? 1 : 2),
        labelPadding: const EdgeInsets.symmetric(horizontal: 7),
        shape: const StadiumBorder(),
        side: BorderSide.none,
        backgroundColor: colors.surfaceContainerLowest,
        selectedColor: colors.onSurface,
        labelStyle: theme.textTheme.labelLarge?.copyWith(
          fontSize: compact ? 11.5 : 12,
          color:
              active ? colors.surfaceContainerLowest : colors.onSurfaceVariant,
        ),
        onSelected: (enabled) {
          if (kind == null) {
            onShowAll();
          } else {
            onChanged(enabled ? kind : null);
          }
        },
      );
    }

    return Wrap(spacing: 6, children: [
      chip(null),
      for (final kind in ObservedPathKind.values)
        if (kind == selected || counts.containsKey(kind)) chip(kind),
      if (attention case final shortcut?) shortcut,
    ]);
  }
}

class TargetRecordFilters extends StatelessWidget {
  const TargetRecordFilters({
    super.key,
    required this.expanded,
    required this.result,
    required this.protocol,
    required this.attentionShortcutVisible,
    required this.onResultChanged,
    required this.onProtocolChanged,
    required this.onReset,
    required this.onDone,
  });

  final bool expanded;
  final TargetResultCategory? result;
  final String protocol;
  final bool attentionShortcutVisible;
  final ValueChanged<TargetResultCategory?> onResultChanged;
  final ValueChanged<String> onProtocolChanged;
  final VoidCallback? onReset;
  final VoidCallback onDone;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final theme = Theme.of(context);
    final caption = theme.textTheme.labelMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
      fontWeight: FontWeight.w700,
    );
    // The "Needs attention" shortcut next to the result count is removable too.
    final showResult = result != null &&
        (result != TargetResultCategory.needsAttention ||
            !attentionShortcutVisible);
    final Widget content;
    if (expanded) {
      content = ExperienceSection(
        child: Padding(
          padding: const EdgeInsets.all(NetPilotSpacing.sm),
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            OverflowBar(alignment: MainAxisAlignment.spaceBetween, children: [
              Text(text('访问结果', 'Access result'), style: caption),
              TextButton.icon(
                key: const Key('target-reset-filters'),
                onPressed: onReset,
                icon: const Icon(Icons.restart_alt_rounded, size: 16),
                label: Text(text('重置筛选', 'Reset filters')),
              )
            ]),
            Wrap(spacing: 8, children: [
              for (final category in [null, ...TargetResultCategory.values])
                FilterChip(
                  shape: const StadiumBorder(),
                  label: Text(targetResultCategoryLabel(context, category)),
                  selected: result == category,
                  onSelected: (selected) =>
                      onResultChanged(selected ? category : null),
                ),
            ]),
            const Divider(height: 16),
            Text(text('协议', 'Protocol'), style: caption),
            Wrap(spacing: 8, children: [
              for (final value in ['', 'tcp', 'udp'])
                FilterChip(
                  shape: const StadiumBorder(),
                  label: Text(value.isEmpty
                      ? text('全部协议', 'All protocols')
                      : value.toUpperCase()),
                  selected: protocol == value,
                  onSelected: (selected) =>
                      onProtocolChanged(selected ? value : ''),
                ),
            ]),
            const SizedBox(height: 4),
            Row(children: [
              Expanded(
                  child: Text(
                text('仅筛选已加载的记录。检查结果只适用于对应目标。',
                    'Filters apply to loaded records. Each check covers its own target only.'),
                style: theme.textTheme.bodySmall
                    ?.copyWith(color: theme.colorScheme.onSurfaceVariant),
              )),
              const SizedBox(width: 8),
              TextButton(
                  key: const Key('target-done-filters'),
                  onPressed: onDone,
                  child: Text(text('完成', 'Done'))),
            ]),
          ]),
        ),
      );
    } else {
      ActionChip removable(String label, VoidCallback remove) => ActionChip(
            shape: const StadiumBorder(),
            avatar: const Icon(Icons.close_rounded, size: 16),
            label: Text(label),
            backgroundColor: theme.colorScheme.secondaryContainer,
            tooltip: text('移除筛选条件 $label', 'Remove $label filter'),
            onPressed: remove,
          );
      content = Wrap(spacing: 8, children: [
        if (showResult)
          removable(targetResultCategoryLabel(context, result),
              () => onResultChanged(null)),
        if (protocol.isNotEmpty)
          removable(protocol.toUpperCase(), () => onProtocolChanged('')),
      ]);
    }
    final duration = ExperienceMotion.transition(context);
    if (duration == Duration.zero) return content;
    return AnimatedSize(
      alignment: AlignmentDirectional.topStart,
      duration: duration,
      curve: ExperienceMotion.curve,
      child: AnimatedSwitcher(
        duration: duration,
        switchInCurve: ExperienceMotion.curve,
        layoutBuilder: (current, outgoing) => Stack(
          alignment: AlignmentDirectional.topStart,
          children: [
            for (final previous in outgoing)
              PositionedDirectional(
                  top: 0,
                  start: 0,
                  end: 0,
                  child: ExcludeFocus(
                      child: IgnorePointer(
                          child: ExcludeSemantics(child: previous)))),
            if (current != null) current,
          ],
        ),
        child: KeyedSubtree(key: ValueKey(expanded), child: content),
      ),
    );
  }
}
