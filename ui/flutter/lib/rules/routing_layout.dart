import 'package:flutter/material.dart';

import '../design/atlas_sections.dart';

/// The same subtree stays mounted when an open editor changes posture.
class RoutingColumns extends StatelessWidget {
  const RoutingColumns(
      {super.key, required this.primary, required this.secondary});

  final Widget primary;
  final Widget secondary;

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(builder: (context, constraints) {
      final width = constraints.maxWidth;
      final gap = AtlasPageLayout(width).gap;
      final split =
          width >= 660 && MediaQuery.textScalerOf(context).scale(1) <= 1.3;
      final first = split ? (width - gap) * .46 : width;
      return Wrap(
        spacing: gap,
        runSpacing: gap,
        children: [
          SizedBox(width: first, child: primary),
          SizedBox(
              width: split ? width - first - gap : width, child: secondary),
        ],
      );
    });
  }
}

/// Light blue summary used for the current policy and the link back to it.
class RoutingSummaryCard extends StatelessWidget {
  const RoutingSummaryCard({
    super.key,
    required this.icon,
    required this.title,
    required this.body,
    this.profileName = '',
    this.details,
    this.onTap,
    this.buttonKey,
  });

  final IconData icon;
  final String title, body, profileName;
  final Widget? details;
  final VoidCallback? onTap;
  final Key? buttonKey;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return RoutingPanel(
      highlighted: true,
      padding: EdgeInsets.zero,
      child: InkWell(
        key: buttonKey,
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(20),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(children: [
                Container(
                  height: 38,
                  width: 38,
                  decoration: BoxDecoration(
                    borderRadius: BorderRadius.circular(13),
                    color: colors.primaryContainer,
                  ),
                  child: Icon(icon, size: 22, color: colors.primary),
                ),
                if (profileName.isNotEmpty) ...[
                  const SizedBox(width: 10),
                  Expanded(
                    child: Text(profileName,
                        style: theme.textTheme.bodySmall?.copyWith(
                            color: colors.onSurfaceVariant, height: 1.45)),
                  ),
                ] else if (onTap != null)
                  const Spacer(),
                if (onTap != null)
                  Icon(Icons.chevron_right_rounded,
                      size: 21, color: colors.onSurfaceVariant),
              ]),
              const SizedBox(height: 10),
              Text(title,
                  style: theme.textTheme.titleLarge
                      ?.copyWith(fontSize: 18, height: 1.42)),
              if (body.isNotEmpty) ...[
                const SizedBox(height: 7),
                Text(body,
                    style: theme.textTheme.bodyMedium?.copyWith(
                        height: 1.55, color: colors.onSurfaceVariant)),
              ],
              if (details != null) details!,
            ],
          ),
        ),
      ),
    );
  }
}

/// Shared permission summaries and editable groups.
class RoutingPanel extends StatelessWidget {
  const RoutingPanel({
    super.key,
    this.highlighted = false,
    this.padding = const EdgeInsets.all(18),
    required this.child,
  });

  final bool highlighted;
  final EdgeInsets padding;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final content = Padding(padding: padding, child: child);
    return Material(
      color: colors.surfaceContainerLowest,
      borderRadius: BorderRadius.circular(22),
      clipBehavior: Clip.antiAlias,
      child: !highlighted
          ? content
          : Ink(
              decoration: BoxDecoration(
                gradient: LinearGradient(
                  begin: Alignment.topLeft,
                  end: Alignment.bottomRight,
                  colors: [
                    colors.surfaceContainerLowest,
                    colors.primaryContainer
                  ],
                ),
                borderRadius: BorderRadius.circular(22),
                border: Border.all(color: colors.surfaceContainerLowest),
              ),
              child: content,
            ),
    );
  }
}

class RoutingDockAction extends StatelessWidget {
  const RoutingDockAction({super.key, required this.child, this.notice});

  final Widget child;
  final Widget? notice;

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(builder: (context, box) {
      if (box.maxWidth >= 570 &&
          MediaQuery.textScalerOf(context).scale(1) <= 1.3) {
        return Row(children: [
          Expanded(child: notice ?? const SizedBox.shrink()),
          const SizedBox(width: 16),
          SizedBox(width: 252, child: child),
        ]);
      }
      return Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [if (notice != null) notice!, child],
      );
    });
  }
}
