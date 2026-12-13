import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../design/experience_components.dart';
import '../design/netpilot_mark.dart';

/// First-use welcome and compact profile prompts share the same actions.
class ProfileSetupCard extends StatelessWidget {
  const ProfileSetupCard({
    super.key,
    required this.title,
    required this.body,
    required this.action,
    this.showProgress = false,
    this.embedded = false,
    this.illustrationSize = 0,
  });

  final String title;
  final String body;
  final Widget action;
  final bool showProgress;
  final bool embedded;
  final double illustrationSize;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final welcome = illustrationSize > 0;
    final viewport = MediaQuery.sizeOf(context);
    final fold = viewport.width >= NetPilotLayout.navigationRailMinWidth;
    final outer = viewport.width < 380;
    final heading = Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment:
          welcome ? CrossAxisAlignment.center : CrossAxisAlignment.start,
      children: [
        if (welcome) ...[
          ProfileImportOrbit(size: illustrationSize),
          const SizedBox(height: 10),
        ],
        Semantics(
          header: true,
          child: Text(
            title,
            textAlign: welcome ? TextAlign.center : TextAlign.start,
            style: theme.textTheme.headlineSmall?.copyWith(
              fontSize: welcome ? (fold ? 26 : 23) : 19,
              letterSpacing: welcome ? -.7 : null,
              height: welcome ? 1.3 : null,
              color: colors.onSurface,
            ),
          ),
        ),
        const SizedBox(height: 7),
        Text(
          body,
          textAlign: welcome ? TextAlign.center : TextAlign.start,
          style: theme.textTheme.bodyMedium?.copyWith(
            color: colors.onSurfaceVariant,
            height: welcome ? 1.65 : 1.45,
          ),
        ),
        if (showProgress) ...[
          const SizedBox(height: 10),
          const ProfileImportProgress(),
        ],
      ],
    );
    final content = LayoutBuilder(
      builder: (context, size) {
        final columns = size.maxWidth >= 560 &&
            MediaQuery.textScalerOf(context).scale(1) <= 1.3;
        if (columns && welcome) {
          return Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Flexible(child: heading),
              SizedBox(width: size.maxWidth * .07),
              SizedBox(
                  width: math.min(360, size.maxWidth * .52), child: action),
            ],
          );
        }
        if (columns) {
          return Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Expanded(child: heading),
              const SizedBox(width: 16),
              Expanded(child: action),
            ],
          );
        }
        return Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            heading,
            SizedBox(height: illustrationSize >= 180 ? 24 : 14),
            action,
          ],
        );
      },
    );
    final inset = embedded
        ? 12.0
        : welcome && outer
            ? 4.0
            : 8.0;
    return Padding(
      padding: EdgeInsets.fromLTRB(inset, 6, inset,
          welcome && fold && !embedded && viewport.height >= 620 ? 56 : 6),
      child: welcome || embedded
          ? content
          : ExperienceSection(
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: content,
              ),
            ),
    );
  }
}

// Keep each source recognisable across the welcome artwork and its actions.
Color _sourceColor(IconData icon) => switch (icon) {
      Icons.link_rounded => NetPilotTheme.selectedRoute,
      Icons.restore_rounded => NetPilotTheme.healthy,
      _ => NetPilotTheme.navigation,
    };

Widget _sourceIcon(IconData icon, Color color) {
  final glyph = Icon(icon, color: color, size: 22);
  return icon == Icons.link_rounded
      ? Transform.rotate(angle: -math.pi / 4, child: glyph)
      : glyph;
}

/// Decorative only. The named source controls remain the single tap targets.
class ProfileImportOrbit extends StatelessWidget {
  const ProfileImportOrbit({super.key, required this.size});
  final double size;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    Widget ring(double diameter, double thickness, Color color) =>
        SizedBox.square(
          dimension: diameter,
          child: DecoratedBox(
            decoration: BoxDecoration(
              border: Border.all(color: color, width: thickness),
              shape: BoxShape.circle,
            ),
          ),
        );
    Widget satellite(IconData icon, double x, double y) => Positioned(
          left: x,
          top: y,
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: colors.surfaceContainerLowest,
              borderRadius: BorderRadius.circular(13),
              boxShadow: const [
                BoxShadow(
                  color: Color(0x1021508a),
                  blurRadius: 16,
                  offset: Offset(0, 4),
                ),
                BoxShadow(
                  color: Color(0x12315b90),
                  blurRadius: 3,
                  offset: Offset(0, 1),
                ),
              ],
            ),
            child: SizedBox.square(
              dimension: 38,
              child: _sourceIcon(icon, _sourceColor(icon)),
            ),
          ),
        );

    final orbit = ExcludeSemantics(
      child: SizedBox(
        height: size,
        child: FittedBox(
          child: SizedBox.square(
            dimension: 228,
            child: Stack(
              alignment: Alignment.center,
              clipBehavior: Clip.none,
              children: [
                Positioned.fill(
                  left: -29,
                  right: -29,
                  top: -29,
                  bottom: -29,
                  child: ring(286, 34, const Color(0x093682ff)),
                ),
                ring(218, 31, const Color(0x224382ed)),
                ring(156, 1, const Color(0x775296f7)),
                const Positioned.fill(
                  child: CustomPaint(painter: _ImportRoutes()),
                ),
                DecoratedBox(
                  decoration: BoxDecoration(
                    borderRadius: BorderRadius.circular(21),
                    boxShadow: const [
                      BoxShadow(
                        color: Color(0x3d105ad7),
                        blurRadius: 23,
                        offset: Offset(0, 9),
                      ),
                    ],
                  ),
                  child: const NetPilotMark(size: 74),
                ),
                satellite(Icons.description_outlined, 26, 53),
                satellite(Icons.link_rounded, 171, 72),
                satellite(Icons.restore_rounded, 83, 171),
              ],
            ),
          ),
        ),
      ),
    );
    final motion = ExperienceMotion.inspection(context);
    if (motion == Duration.zero) return orbit;
    return TweenAnimationBuilder<double>(
      tween: Tween(begin: .91, end: 1),
      duration: motion,
      curve: ExperienceMotion.curve,
      builder: (context, scale, child) =>
          Transform.scale(scale: scale, child: child),
      child: orbit,
    );
  }
}

/// The branches end beneath the mark and the matching source icons. This
/// drawing is in the same 228-unit coordinate space as the surrounding orbit.
class _ImportRoutes extends CustomPainter {
  const _ImportRoutes();

  @override
  void paint(Canvas canvas, Size size) {
    final paint = Paint()
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round;
    void branch(IconData source, Path line, Offset node) {
      final color = _sourceColor(source);
      canvas
        ..drawPath(
            line,
            paint
              ..color = Colors.white.withValues(alpha: .84)
              ..strokeWidth = 5)
        ..drawPath(
            line,
            paint
              ..color = color
              ..strokeWidth = 2.25)
        ..drawCircle(node, 5, Paint()..color = Colors.white)
        ..drawCircle(node, 3, Paint()..color = color);
    }

    branch(
        Icons.description_outlined,
        Path()
          ..moveTo(45, 72)
          ..cubicTo(87, 72, 59, 115, 104, 115),
        const Offset(71, 93.5));
    branch(
        Icons.link_rounded,
        Path()
          ..moveTo(190, 91)
          ..cubicTo(160, 91, 169, 119, 136, 119),
        const Offset(164, 105));
    branch(
        Icons.restore_rounded,
        Path()
          ..moveTo(102, 190)
          ..cubicTo(102, 164, 127, 175, 127, 141),
        const Offset(115, 167));
  }

  @override
  bool shouldRepaint(_ImportRoutes oldDelegate) => false;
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
    final outer = MediaQuery.sizeOf(context).width < 380;
    final inset = outer ? 16.0 : 24.0;
    Widget source({
      required String identifier,
      required IconData icon,
      required String title,
      required String caption,
      required VoidCallback onTap,
    }) {
      final foreground = enabled ? _sourceColor(icon) : colors.onSurfaceVariant;
      final background = enabled
          ? foreground.withValues(alpha: .085)
          : colors.surfaceContainer;
      return Semantics(
        identifier: identifier,
        button: true,
        enabled: enabled,
        child: ExperienceTactile(
          enabled: enabled,
          child: InkWell(
            onTap: enabled ? onTap : null,
            child: ConstrainedBox(
              constraints: BoxConstraints(minHeight: outer ? 60 : 72),
              child: Padding(
                padding: EdgeInsets.symmetric(horizontal: inset, vertical: 9),
                child: Row(
                  children: [
                    Container(
                      width: 38,
                      height: 38,
                      decoration: BoxDecoration(
                        color: background,
                        borderRadius: BorderRadius.circular(13),
                      ),
                      child: _sourceIcon(icon, foreground),
                    ),
                    SizedBox(width: outer ? 8 : 13),
                    Expanded(
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            title,
                            style: theme.textTheme.titleMedium?.copyWith(
                              fontSize: 15,
                              color: enabled
                                  ? colors.onSurface
                                  : colors.onSurfaceVariant,
                            ),
                          ),
                          const SizedBox(height: 3),
                          Text(
                            caption,
                            style: theme.textTheme.bodySmall?.copyWith(
                              fontSize: 12,
                              fontWeight: FontWeight.w500,
                              color: colors.onSurfaceVariant,
                            ),
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(width: 4),
                    Icon(Icons.chevron_right_rounded,
                        size: 21, color: colors.onSurfaceVariant),
                  ],
                ),
              ),
            ),
          ),
        ),
      );
    }

    final divider =
        Divider(height: 1, indent: inset + (outer ? 46 : 51), endIndent: inset);
    return Material(
      color: colors.surfaceContainerLowest,
      borderRadius: BorderRadius.circular(22),
      clipBehavior: Clip.antiAlias,
      child: Padding(
        padding: EdgeInsets.only(top: inset - 9, bottom: 12),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            source(
              identifier: fileIdentifier,
              icon: Icons.description_outlined,
              title: t.isZh ? 'YAML 文件' : 'YAML file',
              caption: t.isZh
                  ? '从设备选择 Clash 或 Mihomo 配置'
                  : 'Choose a Clash or Mihomo profile',
              onTap: onPickFile,
            ),
            if (onImportSubscription case final open?) ...[
              divider,
              source(
                identifier: 'netpilot.home.profile.import_subscription',
                icon: Icons.link_rounded,
                title: t.isZh ? 'HTTPS 订阅' : 'HTTPS subscription',
                caption: t.isZh ? '输入订阅地址' : 'Enter a subscription link',
                onTap: open,
              ),
            ],
            if (onRestoreBackup case final restore?) ...[
              divider,
              source(
                identifier: 'netpilot.home.profile.restore_backup',
                icon: Icons.restore_rounded,
                title: t.isZh ? '从备份恢复' : 'Restore from backup',
                caption:
                    t.isZh ? '选择 NetPilot 备份文件' : 'Choose a NetPilot backup',
                onTap: restore,
              ),
            ],
            Container(
              margin: const EdgeInsets.fromLTRB(12, 8, 12, 0),
              decoration: BoxDecoration(
                color: NetPilotTheme.graphBlue,
                borderRadius: BorderRadius.circular(13),
              ),
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 9),
              child:
                  Row(mainAxisAlignment: MainAxisAlignment.center, children: [
                const Icon(Icons.verified_user_outlined,
                    size: 16, color: NetPilotTheme.brand),
                const SizedBox(width: 7),
                Flexible(
                  child: Text(
                    t.isZh
                        ? '默认按原规则连接，智能选线需另行授权。'
                        : 'Original rules apply. Smart routing is opt-in.',
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: NetPilotTheme.graphMuted,
                    ),
                  ),
                ),
              ]),
            ),
          ],
        ),
      ),
    );
  }
}
