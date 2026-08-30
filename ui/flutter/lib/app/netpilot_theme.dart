import 'package:flutter/material.dart';

/// Stable layout values shared by NetPilot product surfaces.
abstract final class NetPilotSpacing {
  static const double xxs = 4;
  static const double xs = 8;
  static const double sm = 12;
  static const double md = 16;
  static const double lg = 24;
  static const double xl = 32;
}

abstract final class NetPilotRadii {
  static const double control = 14;
  static const double card = 20;
  static const double hero = 26;
  static const double pill = 999;
}

abstract final class NetPilotLayout {
  static const double minimumTouchTarget = 48;
  static const double maximumContentWidth = 880;
  static const double navigationRailMinWidth = 600;
  static const double extendedRailMinWidth = 1040;
  static const double dashboardColumnsMinWidth = 640;
  static const EdgeInsets pagePadding = EdgeInsets.fromLTRB(16, 10, 16, 20);
}

/// One light workspace palette with shared colors for routes and status.
abstract final class NetPilotTheme {
  static const Color canvas = Color(0xfff7f8fb);
  static const Color graphDeep = Color(0xfff6f9fd);
  static const Color graphBlue = Color(0xffedf3fa);
  static const Color graphBorder = Color(0xffbfd2e8);
  static const Color graphInk = Color(0xff172c44);
  static const Color graphMuted = Color(0xff4e627c);
  static const Color brand = Color(0xff315c91);
  static const Color brandDeep = Color(0xff264871);
  static const Color brandHighlight = Color(0xff9ed8ff);
  static const Color ink = graphInk;
  static const Color healthy = Color(0xff23725f);
  static const Color healthySurface = Color(0xffe9f4ef);
  static const Color caution = Color(0xff795117);
  static const Color cautionSurface = Color(0xfffcf0ce);
  static const Color problem = Color(0xff9f3852);

  static final _theme = _build();

  static ThemeData data() => _theme;

  static ThemeData _build() {
    final colors = ColorScheme.fromSeed(
      seedColor: brand,
      brightness: Brightness.light,
    ).copyWith(
      primary: brand,
      onPrimary: Colors.white,
      primaryContainer: const Color(0xffeaf1fb),
      onPrimaryContainer: const Color(0xff234b7d),
      secondary: const Color(0xff516881),
      onSecondary: Colors.white,
      secondaryContainer: const Color(0xffeaf0f7),
      onSecondaryContainer: const Color(0xff344f70),
      tertiary: healthy,
      onTertiary: Colors.white,
      tertiaryContainer: healthySurface,
      onTertiaryContainer: const Color(0xff185440),
      error: problem,
      onError: Colors.white,
      errorContainer: const Color(0xfffaedf1),
      onErrorContainer: const Color(0xff712741),
      surface: canvas,
      onSurface: ink,
      surfaceContainerLowest: Colors.white,
      surfaceContainerLow: const Color(0xfff7f8fb),
      surfaceContainer: const Color(0xffeff3f8),
      surfaceContainerHigh: const Color(0xffe8eef6),
      surfaceContainerHighest: const Color(0xffe1e9f3),
      onSurfaceVariant: graphMuted,
      outline: const Color(0xff647991),
      outlineVariant: const Color(0xffe0e6ee),
      surfaceTint: brand,
      shadow: const Color(0xff172c44),
      scrim: const Color(0xff172c44),
    );
    final base = ThemeData(
      useMaterial3: true,
      colorScheme: colors,
      scaffoldBackgroundColor: canvas,
      visualDensity: VisualDensity.standard,
      splashFactory: InkRipple.splashFactory,
    );
    final text = base.textTheme.copyWith(
      headlineSmall: base.textTheme.headlineSmall?.copyWith(
        fontSize: 21,
        fontWeight: FontWeight.w600,
        letterSpacing: -0.6,
        height: 1.18,
      ),
      titleLarge: base.textTheme.titleLarge?.copyWith(
        fontSize: 19,
        fontWeight: FontWeight.w700,
        letterSpacing: -0.3,
      ),
      titleMedium: base.textTheme.titleMedium?.copyWith(
        fontSize: 15,
        fontWeight: FontWeight.w600,
        letterSpacing: 0,
      ),
      titleSmall: base.textTheme.titleSmall?.copyWith(
        fontWeight: FontWeight.w600,
        letterSpacing: 0,
      ),
      bodyLarge: base.textTheme.bodyLarge?.copyWith(fontSize: 15, height: 1.4),
      bodyMedium:
          base.textTheme.bodyMedium?.copyWith(height: 1.36, letterSpacing: 0),
      bodySmall:
          base.textTheme.bodySmall?.copyWith(height: 1.34, letterSpacing: 0),
      labelLarge: base.textTheme.labelLarge?.copyWith(
        fontWeight: FontWeight.w600,
      ),
    );
    final cardShape = RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(NetPilotRadii.card),
      side: BorderSide(color: colors.outlineVariant.withValues(alpha: .62)),
    );
    final controlShape = RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(NetPilotRadii.control),
    );

    return base.copyWith(
      textTheme: text,
      appBarTheme: AppBarTheme(
        elevation: 0,
        scrolledUnderElevation: 0,
        backgroundColor: colors.surfaceContainerLowest,
        foregroundColor: colors.onSurface,
        surfaceTintColor: Colors.transparent,
        shape: const Border(),
        titleTextStyle: text.titleLarge?.copyWith(color: colors.onSurface),
      ),
      cardTheme: CardThemeData(
        color: colors.surfaceContainerLowest,
        surfaceTintColor: Colors.transparent,
        shadowColor: colors.shadow.withValues(alpha: 0.07),
        elevation: 0,
        margin: EdgeInsets.zero,
        shape: cardShape,
      ),
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          minimumSize: const Size(64, 48),
          padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 12),
          shape: controlShape,
          textStyle: text.labelLarge,
        ),
      ),
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          minimumSize: const Size(64, 48),
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
          shape: controlShape,
          textStyle: text.labelLarge,
        ).copyWith(
          side: WidgetStateProperty.resolveWith((states) {
            if (states.contains(WidgetState.disabled)) {
              return BorderSide(color: colors.outlineVariant);
            }
            if (states.contains(WidgetState.focused)) {
              return BorderSide(color: colors.primary, width: 2);
            }
            return BorderSide(color: colors.outline);
          }),
        ),
      ),
      textButtonTheme: TextButtonThemeData(
        style: TextButton.styleFrom(
          minimumSize: const Size(48, 48),
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
          shape: controlShape,
          textStyle: text.labelLarge,
        ),
      ),
      iconButtonTheme: IconButtonThemeData(
        style: IconButton.styleFrom(
          minimumSize: const Size.square(NetPilotLayout.minimumTouchTarget),
          padding: const EdgeInsets.all(12),
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(NetPilotRadii.control),
          ),
        ),
      ),
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: colors.surfaceContainerLowest,
        contentPadding:
            const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(NetPilotRadii.control),
          borderSide: BorderSide(color: colors.outlineVariant),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(NetPilotRadii.control),
          borderSide: BorderSide(color: colors.outlineVariant),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(NetPilotRadii.control),
          borderSide: BorderSide(color: colors.primary, width: 2),
        ),
      ),
      navigationBarTheme: NavigationBarThemeData(
        height: 72,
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
          color: colors.surfaceContainerHighest,
          border: Border.all(color: colors.outlineVariant),
          borderRadius: BorderRadius.circular(NetPilotRadii.control),
        ),
        textStyle: text.bodySmall?.copyWith(color: colors.onSurface),
      ),
      bottomSheetTheme: BottomSheetThemeData(
        backgroundColor: colors.surfaceContainerLowest,
        modalBackgroundColor: colors.surfaceContainerLowest,
        surfaceTintColor: Colors.transparent,
        showDragHandle: true,
        shape: RoundedRectangleBorder(
          borderRadius: const BorderRadius.vertical(
            top: Radius.circular(NetPilotRadii.hero),
          ),
          side: BorderSide(color: colors.outlineVariant),
        ),
      ),
      dialogTheme: DialogThemeData(
        backgroundColor: colors.surfaceContainerLowest,
        surfaceTintColor: Colors.transparent,
        shape: cardShape,
      ),
      listTileTheme: ListTileThemeData(
        iconColor: colors.onSurfaceVariant,
        contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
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
        backgroundColor: colors.surfaceContainerHighest,
        contentTextStyle: text.bodyMedium?.copyWith(color: colors.onSurface),
        actionTextColor: colors.primary,
        closeIconColor: colors.onSurfaceVariant,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(NetPilotRadii.control),
        ),
      ),
      progressIndicatorTheme: ProgressIndicatorThemeData(
        color: colors.primary,
        linearMinHeight: 3,
      ),
      textSelectionTheme: TextSelectionThemeData(
        cursorColor: colors.primary,
        selectionColor: colors.primary.withValues(alpha: 0.26),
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
              ? colors.outlineVariant
              : colors.outline;
        }),
      ),
    );
  }
}
