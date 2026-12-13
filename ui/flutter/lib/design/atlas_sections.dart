import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';

/// Shared geometry for the Access and Profiles pages. The available pane may
/// be narrower than the display when a hinge or inspector occupies part of it.
class AtlasPageLayout {
  const AtlasPageLayout(double width)
      : split = width >= 720,
        narrow = width < 375;
  final bool split, narrow;
  double get inset => split
      ? 28
      : narrow
          ? 16
          : 20;
  double get gap => split ? 14 : 12;
  double get radius => split ? 22 : 20;
  double get cardInset => split ? 22 : 17;
  double get cardVertical => split ? 20 : 16;
  EdgeInsets get padding => EdgeInsets.fromLTRB(inset, 0, inset, 24);

  Widget heading(BuildContext context, String title, {Widget? action}) {
    final compact =
        NetPilotLayout.compactControlsOf(MediaQuery.sizeOf(context));
    final label = Semantics(
      header: true,
      child: Text(title,
          style: Theme.of(context).textTheme.headlineSmall?.copyWith(
                fontSize: compact
                    ? 20
                    : split
                        ? 26
                        : 23,
                height: 1.3,
                letterSpacing: -.7,
              )),
    );
    return ConstrainedBox(
      constraints: BoxConstraints(
          minHeight: compact
              ? 56
              : split
                  ? 80
                  : 67),
      child: Center(
          child: OverflowBar(
        alignment: MainAxisAlignment.spaceBetween,
        spacing: 8,
        children: [label, if (action != null) action],
      )),
    );
  }

  Widget group(BuildContext context, List<Widget> entries,
      {Key? key, String? title}) {
    final theme = Theme.of(context);
    return Material(
      key: key,
      color: theme.colorScheme.surfaceContainerLowest,
      borderRadius: BorderRadius.circular(radius),
      child: Padding(
        padding: EdgeInsets.fromLTRB(
            cardInset,
            title == null ? cardVertical - 9 : cardVertical,
            cardInset,
            cardVertical - 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (title != null) ...[
              Semantics(
                header: true,
                child: Text(title,
                    style: theme.textTheme.titleMedium
                        ?.copyWith(fontSize: 16, height: 1.44)),
              ),
              const SizedBox(height: 10),
            ],
            for (final (index, entry) in entries.indexed) ...[
              if (index != 0) const Divider(height: 1),
              entry,
            ],
          ],
        ),
      ),
    );
  }
}

class AtlasEntry extends StatelessWidget {
  const AtlasEntry({
    super.key,
    required this.icon,
    required this.title,
    this.description,
    required this.onPressed,
    this.identifier,
    this.buttonKey,
    this.accent,
  });
  final IconData icon;
  final String title;
  final String? description, identifier;
  final Key? buttonKey;
  final Color? accent;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final compact =
        NetPilotLayout.compactControlsOf(MediaQuery.sizeOf(context));
    final ink =
        onPressed == null ? colors.onSurfaceVariant : accent ?? colors.primary;
    final button = TextButton(
      key: buttonKey,
      onPressed: onPressed,
      style: TextButton.styleFrom(
        minimumSize: Size(48, compact ? 54 : 62),
        foregroundColor: colors.onSurface,
        padding: EdgeInsets.symmetric(vertical: compact ? 6 : 9),
        textStyle: theme.textTheme.titleMedium
            ?.copyWith(fontSize: compact ? 14 : 15, height: 1.4),
      ),
      child: Row(children: [
        Container(
          width: compact ? 32 : 38,
          height: compact ? 32 : 38,
          decoration: BoxDecoration(
              color: Color.alphaBlend(
                  ink.withValues(alpha: .085), colors.surfaceContainerLowest),
              borderRadius: BorderRadius.circular(13)),
          child: Icon(icon, size: compact ? 18 : 21, color: ink),
        ),
        const SizedBox(width: 13),
        Expanded(
            child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(title),
            if (description case final subtitle?) ...[
              const SizedBox(height: 3),
              Text(subtitle,
                  style: theme.textTheme.bodySmall
                      ?.copyWith(color: colors.onSurfaceVariant)),
            ],
          ],
        )),
        const SizedBox(width: 4),
        Icon(
            onPressed == null
                ? Icons.lock_outline_rounded
                : Icons.chevron_right_rounded,
            size: 18,
            color: colors.onSurfaceVariant),
      ]),
    );
    return identifier == null
        ? button
        : Semantics(identifier: identifier, child: button);
  }
}

class AtlasNote extends StatelessWidget {
  const AtlasNote(this.title, this.body, {super.key, this.expandable = false});
  final bool expandable;
  final String title, body;
  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 17, vertical: 15),
      decoration: BoxDecoration(
          color: colors.primaryContainer,
          borderRadius: BorderRadius.circular(17)),
      child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Padding(
            padding: const EdgeInsets.only(top: 2),
            child: Icon(Icons.info_outline_rounded,
                size: 19, color: colors.primary)),
        const SizedBox(width: 10),
        Expanded(
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Expanded(
                child: Text(title,
                    style: theme.textTheme.titleMedium?.copyWith(
                        fontSize: 14, height: 1.6, color: colors.primary))),
            if (expandable)
              Icon(Icons.unfold_more_rounded, size: 16, color: colors.primary)
          ]),
          const SizedBox(height: 3),
          Text(body,
              style: theme.textTheme.bodyMedium?.copyWith(
                  fontSize: 13, height: 1.65, color: colors.onSurfaceVariant)),
        ])),
      ]),
    );
  }
}
