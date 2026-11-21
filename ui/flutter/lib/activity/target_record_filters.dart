import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';
import 'target_recent_result.dart';

class TargetRecordFilters extends StatelessWidget {
  const TargetRecordFilters({
    super.key,
    required this.expanded,
    required this.result,
    required this.protocol,
    required this.attentionShortcutVisible,
    required this.onResultChanged,
    required this.onProtocolChanged,
  });

  final bool expanded;
  final TargetResultCategory? result;
  final String protocol;
  final bool attentionShortcutVisible;
  final ValueChanged<TargetResultCategory?> onResultChanged;
  final ValueChanged<String> onProtocolChanged;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final theme = Theme.of(context);
    final caption = theme.textTheme.labelMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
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
            Text(text('访问结果', 'Access result'), style: caption),
            Wrap(spacing: 8, children: [
              for (final category in [null, ...TargetResultCategory.values])
                FilterChip(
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
                  label: Text(value.isEmpty
                      ? text('全部协议', 'All protocols')
                      : value.toUpperCase()),
                  selected: protocol == value,
                  onSelected: (selected) =>
                      onProtocolChanged(selected ? value : ''),
                ),
            ]),
            Text(
              text('筛选仅覆盖已加载记录，检查通过不代表所有访问正常。',
                  'Filters cover loaded records. A passed check does not confirm all access.'),
              style: theme.textTheme.bodySmall
                  ?.copyWith(color: theme.colorScheme.onSurfaceVariant),
            ),
          ]),
        ),
      );
    } else {
      ActionChip removable(String label, VoidCallback remove) => ActionChip(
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
