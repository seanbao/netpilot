import 'package:flutter/material.dart';

/// Shared illustration and action for empty local profile collections.
class ProfileEmptyPanel extends StatelessWidget {
  const ProfileEmptyPanel({
    super.key,
    required this.icon,
    required this.title,
    required this.body,
    this.action,
  });

  final IconData icon;
  final String title, body;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return Material(
      color: colors.surfaceContainerLowest,
      borderRadius: BorderRadius.circular(22),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 22, vertical: 26),
        child: Column(children: [
          ExcludeSemantics(
            child: SizedBox(
              width: 168,
              height: 120,
              child: Stack(alignment: Alignment.center, children: [
                for (final size in [120.0, 88.0])
                  Container(
                    width: size,
                    height: size,
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      color: colors.primary
                          .withValues(alpha: size == 120 ? .045 : .08),
                    ),
                  ),
                Transform.rotate(
                  angle: -.16,
                  child: Container(
                    width: 54,
                    height: 60,
                    decoration: BoxDecoration(
                      color: colors.primary.withValues(alpha: .22),
                      borderRadius: BorderRadius.circular(15),
                    ),
                  ),
                ),
                Container(
                  width: 50,
                  height: 58,
                  decoration: BoxDecoration(
                    color: colors.surfaceContainerLowest,
                    borderRadius: BorderRadius.circular(14),
                    boxShadow: [
                      BoxShadow(
                          color: colors.primary.withValues(alpha: .12),
                          blurRadius: 12,
                          offset: const Offset(0, 5))
                    ],
                  ),
                  child: Icon(icon, color: colors.primary, size: 30),
                ),
                Positioned(
                    top: 16,
                    right: 26,
                    child: Icon(Icons.auto_awesome,
                        size: 20, color: colors.primary)),
                Positioned(
                    bottom: 24,
                    left: 25,
                    child: Icon(Icons.auto_awesome,
                        size: 14,
                        color: colors.primary.withValues(alpha: .55))),
              ]),
            ),
          ),
          const SizedBox(height: 16),
          Semantics(
              header: true,
              child: Text(title,
                  textAlign: TextAlign.center,
                  style: theme.textTheme.headlineSmall)),
          const SizedBox(height: 8),
          ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 390),
              child: Text(body,
                  textAlign: TextAlign.center,
                  style: theme.textTheme.bodyLarge?.copyWith(
                      height: 1.55, color: colors.onSurfaceVariant))),
          if (action != null) ...[const SizedBox(height: 20), action!],
        ]),
      ),
    );
  }
}
