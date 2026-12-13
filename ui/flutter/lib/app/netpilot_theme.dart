import 'package:flutter/cupertino.dart' show CupertinoPageTransitionsBuilder;
import 'package:flutter/material.dart';

import '../design/experience_components.dart' show ExperienceMotion;

/// Device posture tiers for slab phones, book foldables, and 16:10 wide foldables.
enum NetPilotPosture { slab, bookFold, wideFold }

/// Stable layout values shared by NetPilot product surfaces.
abstract final class NetPilotSpacing {
  static const double xxs = 4;
  static const double xs = 8;
  static const double sm = 10;
  static const double md = 14;
  static const double lg = 20;
  static const double xl = 28;
}

abstract final class NetPilotRadii {
  static const double control = 14;
  static const double card = 18;
  static const double hero = 24;
  static const double pill = 999;
}

abstract final class NetPilotLayout {
  static const double minimumTouchTarget = 48;
  // Status details and the active profile are separate tap targets.
  static const double sessionHeaderHeight = 2 * minimumTouchTarget;
  static const double maximumContentWidth = 1280;
  static const double navigationRailMinWidth = 600;
  static const double bookFoldMinWidth = 640;
  static const double wideFoldMinWidth = 920;
  static const double landscapeFoldMinWidth = 800;
  static const double extendedRailMinWidth = 1040;
  static const double dashboardColumnsMinWidth = 620;
  static const EdgeInsets pagePadding = EdgeInsets.fromLTRB(12, 8, 12, 16);

  // Short cover screens and unfolded landscape windows have less vertical
  // room per row. Compact the artwork, never the hit areas or text scaling.
  static bool compactControlsOf(Size size) =>
      size.height < 560 || (size.height <= 700 && size.aspectRatio >= .60);

  static NetPilotPosture postureOf(Size size) {
    final aspect = size.height > 0 ? size.width / size.height : 1.0;
    if (size.width >= wideFoldMinWidth ||
        (size.width >= landscapeFoldMinWidth && aspect >= 1.34)) {
      return NetPilotPosture.wideFold;
    }
    if (size.width >= navigationRailMinWidth) {
      return NetPilotPosture.bookFold;
    }
    return NetPilotPosture.slab;
  }
}

/// One light AeroGrid 2026 workspace palette with crisp glacier surfaces and electric cobalt accents.
abstract final class NetPilotTheme {
  static const Color canvas = Color(0xfff7f8fb);
  static const Color surfaceCard = Colors.white;
  static const Color graphDeep = Color(0xfff8fafd);
  static const Color graphBlue = Color(0xffeff6ff);
  static const Color graphBorder = Color(0xffdce3ee);
  static const Color hairline = Color(0xffe3ebf4);
  static const Color fieldSurface = Color(0xfff0f5fb);
  static const Color graphInk = Color(0xff0e213f);
  static const Color graphMuted = Color(0xff526983);
  static const Color brand = Color(0xff1762f5);
  static const Color navigation = Color(0xff1059ed);
  // Keep the exit type on the trunk. A violet branch identifies a choice
  // NetPilot actually made for that destination, including a fallback.
  static const Color selectedRoute = Color(0xff7045d6);
  static const Color selectedRouteSurface = Color(0xfff1ecff);
  static const Color brandDeep = Color(0xff264871);
  static const Color engineNavy = Color(0xff0d254c);
  static const Color brandHighlight = Color(0xff9ed8ff);
  static const Color cyan = Color(0xff0099b8);
  static const Color obsidian = Color(0xff0f172a);
  static const Color ink = graphInk;
  static const Color healthy = Color(0xff046c4e);
  static const Color healthyBright = Color(0xff059669);
  static const Color healthySurface = Color(0xffecfdf5);
  static const Color healthyBorder = Color(0xffa7f3d0);
  static const Color caution = Color(0xff92400e);
  static const Color cautionBright = Color(0xffd97706);
  static const Color cautionSurface = Color(0xfffffbeb);
  static const Color cautionBorder = Color(0xfffde68a);
  static const Color problem = Color(0xffb91c1c);
  static const Color problemBright = Color(0xffdc2626);
  static const Color problemSurface = Color(0xfffef2f2);
  static const Color problemBorder = Color(0xfffecaca);

  static final _theme = _build();

  static ThemeData data() => _theme;

  static final _stillPages = PageTransitionsTheme(builders: {
    for (final platform in TargetPlatform.values)
      platform: const _StillPageTransition(),
  });

  static ThemeData routeThemeOf(BuildContext context) {
    final theme = Theme.of(context);
    return MediaQuery.disableAnimationsOf(context) ||
            MediaQuery.accessibleNavigationOf(context)
        ? theme.copyWith(
            pageTransitionsTheme: _stillPages,
            expansionTileTheme: theme.expansionTileTheme
                .copyWith(expansionAnimationStyle: AnimationStyle.noAnimation))
        : theme;
  }

  static ThemeData _build() {
    final colors = ColorScheme.fromSeed(
      seedColor: brand,
      brightness: Brightness.light,
    ).copyWith(
      primary: brand,
      onPrimary: Colors.white,
      primaryContainer: const Color(0xffeaf2ff),
      onPrimaryContainer: const Color(0xff0f399e),
      secondary: graphMuted,
      onSecondary: Colors.white,
      secondaryContainer: const Color(0xffe9eef6),
      onSecondaryContainer: const Color(0xff1e293b),
      tertiary: healthy,
      onTertiary: Colors.white,
      tertiaryContainer: healthySurface,
      onTertiaryContainer: const Color(0xff065f46),
      error: problem,
      onError: Colors.white,
      errorContainer: problemSurface,
      onErrorContainer: const Color(0xff991b1b),
      surface: canvas,
      onSurface: ink,
      surfaceContainerLowest: surfaceCard,
      surfaceContainerLow: fieldSurface,
      surfaceContainer: const Color(0xfff1f5f9),
      surfaceContainerHigh: const Color(0xffe8edf5),
      surfaceContainerHighest: const Color(0xffe2e7f0),
      onSurfaceVariant: graphMuted,
      outline: const Color(0xff64748b),
      outlineVariant: hairline,
      surfaceTint: brand,
      shadow: ink,
      scrim: ink,
    );
    final base = ThemeData(
      useMaterial3: true,
      colorScheme: colors,
      pageTransitionsTheme: const PageTransitionsTheme(builders: {
        TargetPlatform.android: PredictiveBackPageTransitionsBuilder(),
        TargetPlatform.iOS: CupertinoPageTransitionsBuilder(),
        TargetPlatform.macOS: CupertinoPageTransitionsBuilder(),
        TargetPlatform.linux: ZoomPageTransitionsBuilder(),
        TargetPlatform.windows: ZoomPageTransitionsBuilder(),
        TargetPlatform.fuchsia: ZoomPageTransitionsBuilder(),
      }),
      scaffoldBackgroundColor: canvas,
      visualDensity: VisualDensity.standard,
      splashFactory: InkSparkle.splashFactory,
    );
    const tabular = <FontFeature>[FontFeature.tabularFigures()];
    final text = base.textTheme.copyWith(
      headlineSmall: base.textTheme.headlineSmall?.copyWith(
        fontSize: 19,
        fontWeight: FontWeight.w800,
        letterSpacing: -0.45,
        height: 1.18,
        fontFeatures: tabular,
      ),
      titleLarge: base.textTheme.titleLarge?.copyWith(
        fontSize: 17,
        fontWeight: FontWeight.w700,
        letterSpacing: -0.3,
        height: 1.2,
        fontFeatures: tabular,
      ),
      titleMedium: base.textTheme.titleMedium?.copyWith(
        fontSize: 14.5,
        fontWeight: FontWeight.w700,
        letterSpacing: -0.15,
        height: 1.24,
        fontFeatures: tabular,
      ),
      titleSmall: base.textTheme.titleSmall?.copyWith(
        fontSize: 13.5,
        fontWeight: FontWeight.w700,
        letterSpacing: -0.1,
        height: 1.24,
        fontFeatures: tabular,
      ),
      bodyLarge: base.textTheme.bodyLarge?.copyWith(
        fontSize: 14.5,
        height: 1.38,
        fontFeatures: tabular,
      ),
      bodyMedium: base.textTheme.bodyMedium?.copyWith(
        fontSize: 13.5,
        height: 1.36,
        letterSpacing: 0,
        fontFeatures: tabular,
      ),
      bodySmall: base.textTheme.bodySmall?.copyWith(
        fontSize: 12,
        height: 1.34,
        letterSpacing: 0,
        fontFeatures: tabular,
      ),
      labelLarge: base.textTheme.labelLarge?.copyWith(
        fontSize: 13,
        fontWeight: FontWeight.w700,
        letterSpacing: 0,
        fontFeatures: tabular,
      ),
      labelMedium: base.textTheme.labelMedium?.copyWith(
        fontSize: 12,
        fontWeight: FontWeight.w600,
        fontFeatures: tabular,
      ),
      labelSmall: base.textTheme.labelSmall?.copyWith(
        fontSize: 11,
        fontWeight: FontWeight.w600,
        letterSpacing: 0.1,
        fontFeatures: tabular,
      ),
    );
    final cardShape = RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(NetPilotRadii.card),
      side: const BorderSide(color: hairline),
    );
    final controlShape = RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(NetPilotRadii.control),
    );

    return base.copyWith(
      textTheme: text,
      appBarTheme: AppBarTheme(
        elevation: 0,
        scrolledUnderElevation: 0,
        backgroundColor: Colors.white,
        foregroundColor: ink,
        surfaceTintColor: Colors.transparent,
        shape: const Border(bottom: BorderSide(color: hairline)),
        toolbarHeight: 54,
        titleTextStyle: text.titleLarge?.copyWith(
          color: ink,
          fontSize: 16.5,
          fontWeight: FontWeight.w700,
          letterSpacing: -.2,
        ),
      ),
      cardTheme: CardThemeData(
        color: colors.surfaceContainerLowest,
        surfaceTintColor: Colors.transparent,
        shadowColor: colors.shadow.withValues(alpha: 0.04),
        elevation: 0,
        margin: EdgeInsets.zero,
        shape: cardShape,
      ),
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          minimumSize: const Size(64, 48),
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
          shape: controlShape,
          textStyle: text.labelLarge,
          elevation: 0,
        ),
      ),
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          minimumSize: const Size(64, 48),
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
          shape: controlShape,
          textStyle: text.labelLarge,
        ).copyWith(
          side: WidgetStateProperty.resolveWith((states) {
            if (states.contains(WidgetState.disabled)) {
              return BorderSide(color: colors.outlineVariant);
            }
            if (states.contains(WidgetState.focused) ||
                states.contains(WidgetState.pressed)) {
              return BorderSide(color: colors.primary, width: 1.6);
            }
            return BorderSide(color: colors.outline.withValues(alpha: .55));
          }),
        ),
      ),
      expansionTileTheme: const ExpansionTileThemeData(
        expansionAnimationStyle: AnimationStyle(
          curve: ExperienceMotion.curve,
          duration: Duration(milliseconds: 180),
        ),
        shape: Border(),
        collapsedShape: Border(),
      ),
      textButtonTheme: TextButtonThemeData(
        style: TextButton.styleFrom(
          minimumSize: const Size(48, 48),
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
          shape: controlShape,
          textStyle: text.labelLarge,
        ),
      ),
      iconButtonTheme: IconButtonThemeData(
        style: IconButton.styleFrom(
          minimumSize: const Size.square(NetPilotLayout.minimumTouchTarget),
          padding: const EdgeInsets.all(10),
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(NetPilotRadii.control),
          ),
        ),
      ),
      inputDecorationTheme: const InputDecorationTheme(
        isDense: true,
        filled: true,
        fillColor: fieldSurface,
        contentPadding: EdgeInsets.symmetric(horizontal: 12, vertical: 11),
        border: OutlineInputBorder(
          borderRadius:
              BorderRadius.all(Radius.circular(NetPilotRadii.control)),
          borderSide: BorderSide(color: graphBorder),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius:
              BorderRadius.all(Radius.circular(NetPilotRadii.control)),
          borderSide: BorderSide(color: graphBorder),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius:
              BorderRadius.all(Radius.circular(NetPilotRadii.control)),
          borderSide: BorderSide(color: brand, width: 1.5),
        ),
      ),
      navigationBarTheme: NavigationBarThemeData(
        height: 62,
        elevation: 0,
        backgroundColor: colors.surfaceContainerLowest,
        surfaceTintColor: Colors.transparent,
        indicatorColor: colors.primaryContainer,
        labelBehavior: NavigationDestinationLabelBehavior.alwaysShow,
        iconTheme: WidgetStateProperty.resolveWith((states) {
          return IconThemeData(
            color: states.contains(WidgetState.selected)
                ? colors.primary
                : colors.onSurfaceVariant,
          );
        }),
        labelTextStyle: WidgetStateProperty.resolveWith((states) {
          return text.labelMedium?.copyWith(
            color: states.contains(WidgetState.selected)
                ? colors.primary
                : colors.onSurfaceVariant,
            fontWeight: states.contains(WidgetState.selected)
                ? FontWeight.w700
                : FontWeight.w500,
          );
        }),
      ),
      tooltipTheme: TooltipThemeData(
        decoration: BoxDecoration(
          color: colors.onSurface,
          borderRadius: BorderRadius.circular(8),
          boxShadow: [
            BoxShadow(
              color: colors.shadow.withValues(alpha: .14),
              blurRadius: 8,
              offset: const Offset(0, 3),
            ),
          ],
        ),
        textStyle:
            text.bodySmall?.copyWith(color: colors.surfaceContainerLowest),
      ),
      bottomSheetTheme: const BottomSheetThemeData(
        backgroundColor: Colors.white,
        modalBackgroundColor: Colors.white,
        surfaceTintColor: Colors.transparent,
        showDragHandle: true,
        dragHandleColor: Color(0xffcbd5e1),
        dragHandleSize: Size(32, 4),
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(
            top: Radius.circular(NetPilotRadii.hero),
          ),
          side: BorderSide(color: hairline),
        ),
      ),
      dialogTheme: const DialogThemeData(
        backgroundColor: Colors.white,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.all(Radius.circular(18)),
          side: BorderSide(color: hairline),
        ),
      ),
      listTileTheme: ListTileThemeData(
        iconColor: colors.onSurfaceVariant,
        dense: true,
        minVerticalPadding: 6,
        contentPadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 2),
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(NetPilotRadii.control),
        ),
      ),
      dividerTheme: DividerThemeData(
        color: colors.outlineVariant,
        thickness: 1,
        space: 1,
      ),
      chipTheme: base.chipTheme.copyWith(
        backgroundColor: colors.surfaceContainerLowest,
        selectedColor: colors.primaryContainer,
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
        labelStyle: text.labelMedium?.copyWith(color: colors.onSurface),
        secondaryLabelStyle:
            text.labelMedium?.copyWith(color: colors.onPrimaryContainer),
        side: BorderSide(color: colors.outlineVariant),
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(NetPilotRadii.pill),
        ),
      ),
      snackBarTheme: SnackBarThemeData(
        behavior: SnackBarBehavior.floating,
        backgroundColor: colors.onSurface,
        contentTextStyle:
            text.bodyMedium?.copyWith(color: colors.surfaceContainerLowest),
        actionTextColor: brandHighlight,
        closeIconColor: colors.surfaceContainerLowest.withValues(alpha: .75),
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(NetPilotRadii.control),
        ),
      ),
      progressIndicatorTheme: ProgressIndicatorThemeData(
        color: colors.primary,
        linearTrackColor: colors.primaryContainer,
        linearMinHeight: 3,
      ),
      textSelectionTheme: TextSelectionThemeData(
        cursorColor: colors.primary,
        selectionColor: colors.primary.withValues(alpha: 0.2),
        selectionHandleColor: colors.primary,
      ),
      checkboxTheme: CheckboxThemeData(
        fillColor: WidgetStateProperty.resolveWith((states) {
          return !states.contains(WidgetState.disabled) &&
                  states.contains(WidgetState.selected)
              ? colors.primary
              : null;
        }),
        checkColor: WidgetStatePropertyAll(colors.onPrimary),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(4)),
      ),
      radioTheme: RadioThemeData(
        fillColor: WidgetStateProperty.resolveWith((states) {
          return !states.contains(WidgetState.disabled) &&
                  states.contains(WidgetState.selected)
              ? colors.primary
              : null;
        }),
      ),
      switchTheme: SwitchThemeData(
        thumbColor: WidgetStateProperty.resolveWith((states) {
          return !states.contains(WidgetState.disabled) &&
                  states.contains(WidgetState.selected)
              ? colors.primary
              : null;
        }),
        trackColor: WidgetStateProperty.resolveWith((states) {
          if (states.contains(WidgetState.disabled)) return null;
          return states.contains(WidgetState.selected)
              ? colors.primaryContainer
              : colors.surfaceContainerHighest;
        }),
        trackOutlineColor: WidgetStateProperty.resolveWith((states) {
          if (states.contains(WidgetState.disabled)) return null;
          return states.contains(WidgetState.selected)
              ? colors.primary.withValues(alpha: .35)
              : colors.outline.withValues(alpha: .55);
        }),
      ),
    );
  }
}

class _StillPageTransition extends PageTransitionsBuilder {
  const _StillPageTransition();

  @override
  Duration get transitionDuration => Duration.zero;

  @override
  Widget buildTransitions<T>(
          PageRoute<T> route,
          BuildContext context,
          Animation<double> animation,
          Animation<double> secondaryAnimation,
          Widget child) =>
      child;
}
