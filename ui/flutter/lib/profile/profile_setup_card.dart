import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../design/experience_components.dart';
import '../design/netpilot_mark.dart';

/// High-density AeroGrid onboarding bay shared across first-run and empty states.
class ProfileSetupCard extends StatelessWidget {
  const ProfileSetupCard({
    super.key,
    required this.title,
    required this.body,
    required this.action,
    this.showProgress = false,
    this.embedded = false,
  });

  final String title;
  final String body;
  final Widget action;
  final bool showProgress;
  final bool embedded;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final boundaries = t.isZh
        ? const ['源文件只读不改', '默认按原规则', '按需授权首包换线']
        : const [
            'Read-only YAML source',
            'Original rules by default',
            'Opt-in pre-packet reroute'
          ];

    final header = DecoratedBox(
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [
            Colors.white,
            Color.lerp(Colors.white, colors.primaryContainer, .52)!,
          ],
        ),
        borderRadius: BorderRadius.circular(NetPilotRadii.card),
        border: Border.all(color: colors.outlineVariant),
      ),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(NetPilotRadii.card),
        child: CustomPaint(
          painter: const _SwitchCircuitGridPainter(),
          child: Padding(
            padding: EdgeInsets.all(embedded ? 14 : 16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Row(
                  children: [
                    const NetPilotMark(size: 32),
                    const SizedBox(width: 10),
                    Flexible(
                      child: ExperienceStatusPill(
                        label: t.isZh
                            ? 'CLASH / MIHOMO 兼容引擎'
                            : 'CLASH / MIHOMO ENGINE',
                        tone: ExperienceTone.action,
                        dot: true,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                Semantics(
                  header: true,
                  child: Text(
                    title,
                    style: theme.textTheme.headlineSmall?.copyWith(
                      fontSize: 20,
                      color: colors.onSurface,
                    ),
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  body,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: colors.onSurfaceVariant,
                    height: 1.4,
                  ),
                ),
                const SizedBox(height: 10),
                ExcludeSemantics(
                  child: Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: [
                      for (final tag in boundaries)
                        DecoratedBox(
                          decoration: BoxDecoration(
                            color: Colors.white.withValues(alpha: .88),
                            borderRadius: BorderRadius.circular(6),
                            border: Border.all(color: colors.outlineVariant),
                          ),
                          child: Padding(
                            padding: const EdgeInsets.symmetric(
                                horizontal: 7, vertical: 3),
                            child: Text(
                              tag,
                              style: theme.textTheme.labelSmall?.copyWith(
                                color: colors.onSurfaceVariant,
                              ),
                            ),
                          ),
                        ),
                    ],
                  ),
                ),
                if (showProgress) ...[
                  const SizedBox(height: 12),
                  Divider(color: colors.outlineVariant, height: 1),
                  const SizedBox(height: 9),
                  const ProfileImportProgress(),
                ],
              ],
            ),
          ),
        ),
      ),
    );

    return LayoutBuilder(builder: (context, size) {
      final columns = size.maxWidth >= 560 &&
          MediaQuery.textScalerOf(context).scale(1) <= 1.3;
      if (!columns) {
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: [
            header,
            const SizedBox(height: 10),
            action,
          ],
        );
      }
      final leftWidth = (size.maxWidth * .46).clamp(250.0, 440.0);
      return Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(width: leftWidth, child: header),
          const SizedBox(width: 12),
          Expanded(child: action),
        ],
      );
    });
  }
}

class ProfileImportProgress extends StatelessWidget {
  const ProfileImportProgress(
      {super.key, this.review = false, this.onDark = false});

  final bool review;
  final bool onDark;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final activeColor =
        onDark ? NetPilotTheme.brandHighlight : theme.colorScheme.primary;
    final mutedColor =
        onDark ? const Color(0xffd1dedf) : theme.colorScheme.onSurfaceVariant;
    final steps = t.isZh
        ? const ['01 选择来源', '02 预览核对', '03 启动连接']
        : const ['01 Source', '02 Inspect', '03 Connect'];
    final activeIndex = review ? 1 : 0;
    return Wrap(
      spacing: 6,
      runSpacing: 4,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        for (final (index, label) in steps.indexed) ...[
          if (index != 0)
            ExcludeSemantics(
              child: Icon(Icons.chevron_right_rounded,
                  size: 14, color: mutedColor),
            ),
          Semantics(
            selected: index == activeIndex,
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: index == activeIndex
                    ? (onDark
                        ? Colors.white.withValues(alpha: .14)
                        : theme.colorScheme.primaryContainer)
                    : Colors.transparent,
                borderRadius: BorderRadius.circular(6),
              ),
              child: Padding(
                padding: EdgeInsets.symmetric(
                  horizontal: index == activeIndex ? 6 : 2,
                  vertical: 2,
                ),
                child: Text(
                  label,
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: index == activeIndex ? activeColor : mutedColor,
                    fontWeight: index == activeIndex
                        ? FontWeight.w800
                        : FontWeight.w600,
                  ),
                ),
              ),
            ),
          ),
        ],
      ],
    );
  }
}

/// Subtle orthogonal PCB traces with cyan terminal endpoints.
class _SwitchCircuitGridPainter extends CustomPainter {
  const _SwitchCircuitGridPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 1.1
      ..strokeCap = StrokeCap.round
      ..color = NetPilotTheme.brand.withValues(alpha: .10);
    final nodePaint = Paint()
      ..color = NetPilotTheme.cyan.withValues(alpha: .35);
    final right = size.width;
    for (var i = 0; i < 3; i++) {
      final y = 18.0 + i * 16.0;
      final turnX = right - 92.0 + i * 16.0;
      canvas.drawPath(
        Path()
          ..moveTo(turnX - 36, 0)
          ..lineTo(turnX - 20, y)
          ..lineTo(right, y),
        paint,
      );
      canvas.drawCircle(Offset(turnX - 20, y), 2.1, nodePaint);
    }
  }

  @override
  bool shouldRepaint(_SwitchCircuitGridPainter oldDelegate) => false;
}

/// Entry points for creating the first profile, using the normal import flows.
class FirstProfileSources extends StatelessWidget {
  const FirstProfileSources({
    super.key,
    required this.fileIdentifier,
    required this.onPickFile,
    required this.enabled,
    this.onImportSubscription,
    this.onRestoreBackup,
  });

  final String fileIdentifier;
  final VoidCallback onPickFile;
  final bool enabled;
  final VoidCallback? onImportSubscription;
  final VoidCallback? onRestoreBackup;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;

    Widget sourceTile({
      required String identifier,
      required IconData icon,
      required String title,
      required String caption,
      required VoidCallback onTap,
      bool primary = false,
    }) {
      final tone = primary ? ExperienceTone.action : ExperienceTone.neutral;
      return Semantics(
        identifier: identifier,
        child: ExperienceTactile(
          enabled: enabled,
          pressedScale: 0.975,
          child: ExperienceSection(
            tone: tone,
            child: InkWell(
              onTap: enabled ? onTap : null,
              hoverColor: const Color(0xfff5f9ff),
              child: ConstrainedBox(
                constraints: const BoxConstraints(
                  minHeight: NetPilotLayout.minimumTouchTarget,
                ),
                child: Padding(
                  padding: EdgeInsets.symmetric(
                    horizontal: 12,
                    vertical: primary ? 11 : 9,
                  ),
                  child: Row(
                    children: [
                      ExperienceIconTile(
                        icon,
                        tone: primary
                            ? ExperienceTone.action
                            : (enabled
                                ? ExperienceTone.action
                                : ExperienceTone.neutral),
                        size: primary ? 36 : 30,
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Text(
                              title,
                              style: (primary
                                      ? theme.textTheme.titleMedium
                                      : theme.textTheme.titleSmall)
                                  ?.copyWith(
                                color: enabled
                                    ? colors.onSurface
                                    : colors.onSurfaceVariant,
                              ),
                            ),
                            const SizedBox(height: 1),
                            Text(
                              caption,
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: colors.onSurfaceVariant,
                              ),
                            ),
                          ],
                        ),
                      ),
                      const SizedBox(width: 6),
                      Icon(
                        primary
                            ? Icons.arrow_forward_rounded
                            : Icons.chevron_right_rounded,
                        size: 18,
                        color:
                            enabled ? colors.primary : colors.onSurfaceVariant,
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      );
    }

    final primary = sourceTile(
      identifier: fileIdentifier,
      icon: Icons.file_open_outlined,
      title: t.isZh ? 'YAML 文件' : 'YAML file',
      caption: t.isZh
          ? '选择本地 Clash / Mihomo 配置，即时解析预览'
          : 'Pick a local Clash / Mihomo YAML and inspect before saving',
      onTap: onPickFile,
      primary: true,
    );

    final subTile = onImportSubscription == null
        ? null
        : sourceTile(
            identifier: 'netpilot.home.profile.import_subscription',
            icon: Icons.link_rounded,
            title: t.isZh ? 'HTTPS 订阅' : 'HTTPS subscription',
            caption: t.isZh ? '粘贴链接并校验内容' : 'Paste URL & verify',
            onTap: onImportSubscription!,
          );

    final backupTile = onRestoreBackup == null
        ? null
        : sourceTile(
            identifier: 'netpilot.home.profile.restore_backup',
            icon: Icons.restore_rounded,
            title: t.isZh ? '从备份添加' : 'Add from backup',
            caption: t.isZh ? '恢复配置与规则快照' : 'Restore saved archive',
            onTap: onRestoreBackup!,
          );

    return LayoutBuilder(builder: (context, constraints) {
      final sideBySideSecondary = subTile != null &&
          backupTile != null &&
          constraints.maxWidth >= 340 &&
          MediaQuery.textScalerOf(context).scale(1) <= 1.25;
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          primary,
          if (sideBySideSecondary) ...[
            const SizedBox(height: 8),
            IntrinsicHeight(
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Expanded(child: subTile),
                  const SizedBox(width: 8),
                  Expanded(child: backupTile),
                ],
              ),
            ),
          ] else ...[
            if (subTile != null) ...[
              const SizedBox(height: 8),
              subTile,
            ],
            if (backupTile != null) ...[
              const SizedBox(height: 8),
              backupTile,
            ],
          ],
        ],
      );
    });
  }
}
