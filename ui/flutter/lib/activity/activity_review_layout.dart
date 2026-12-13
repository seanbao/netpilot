import 'package:flutter/material.dart';

import '../design/atlas_sections.dart';

AppBar activityReviewBar(BuildContext context, String title,
    {List<Widget>? actions}) {
  final theme = Theme.of(context);
  return AppBar(
    title: Text(title),
    actions: actions,
    backgroundColor: theme.scaffoldBackgroundColor,
    titleTextStyle: theme.textTheme.titleLarge?.copyWith(
      fontSize: 21,
      fontWeight: FontWeight.w700,
      letterSpacing: -.4,
    ),
  );
}

EdgeInsets activityReviewPadding(BuildContext context) =>
    AtlasPageLayout(MediaQuery.sizeOf(context).width).padding.copyWith(top: 8);

/// The overview and its related controls keep the same element hierarchy
/// when the device folds, including the state of fields and expansion tiles.
class ActivityReviewColumns extends StatelessWidget {
  const ActivityReviewColumns(
      {super.key, required this.overview, required this.details});
  final List<Widget> overview, details;

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(builder: (context, constraints) {
      final width = constraints.maxWidth;
      final layout = AtlasPageLayout(width);
      final split =
          width >= 664 && MediaQuery.textScalerOf(context).scale(1) <= 1.3;
      final first = split ? (width - layout.gap) * .44 : width;
      Widget pane(String name, double width, List<Widget> children) => SizedBox(
            key: Key(name),
            width: width,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: children,
            ),
          );
      return Wrap(
        spacing: layout.gap,
        runSpacing: layout.gap,
        children: [
          pane('activity-review-overview', first, overview),
          pane('activity-review-details',
              split ? width - first - layout.gap : width, details),
        ],
      );
    });
  }
}

class ActivityEmptyState extends StatelessWidget {
  const ActivityEmptyState({
    super.key,
    required this.icon,
    required this.title,
    this.body,
    this.action,
  });
  final IconData icon;
  final String title;
  final String? body;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return Material(
      color: colors.surfaceContainerLowest,
      borderRadius: BorderRadius.circular(22),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 26),
        child: Column(children: [
          DecoratedBox(
            decoration: BoxDecoration(
              shape: BoxShape.circle,
              color: colors.primaryContainer,
            ),
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Icon(icon, size: 30, color: colors.primary),
            ),
          ),
          const SizedBox(height: 14),
          Text(title,
              textAlign: TextAlign.center, style: theme.textTheme.titleLarge),
          if (body case final message?) ...[
            const SizedBox(height: 8),
            ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 410),
              child: Text(message,
                  textAlign: TextAlign.center,
                  style: theme.textTheme.bodyMedium?.copyWith(
                    color: colors.onSurfaceVariant,
                    height: 1.55,
                  )),
            ),
          ],
          if (action != null) ...[const SizedBox(height: 10), action!],
        ]),
      ),
    );
  }
}
