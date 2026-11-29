import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';

import '../app_scope/app_launcher_icon.dart';
import '../app_strings.dart';
import '../bridge/android_launch_handoff.dart';
import '../bridge/netpilot_bridge.dart';
import '../bridge/models.dart';
import '../design/foldable_workspace.dart';
import '../home/fold_connection_overview.dart';
import '../home/home_controller.dart';
import '../home/live_stall_hint.dart';
import '../home/home_screen.dart';
import '../platform/desktop/desktop_window_channel.dart';
import '../platform/desktop/desktop_tray.dart';
import 'app_language_controller.dart';
import 'netpilot_theme.dart';
import 'module_root_license_entries.dart';

bool _netPilotLicensesRegistered = false;

void _registerNetPilotLicenses(Future<String> Function(String) loadString) {
  if (_netPilotLicensesRegistered) return;
  _netPilotLicensesRegistered = true;
  LicenseRegistry.addLicense(() => netPilotBundledLicenseEntries(loadString));
}

class NetPilotApp extends StatefulWidget {
  const NetPilotApp({
    super.key,
    required this.bridge,
    this.enableDevelopmentSampleProfile = false,
    this.enableUiHeartbeat = false,
    this.navigatorKey,
    this.desktopPlatform,
    this.androidLaunchHandoffs,
    this.desktopWindow,
  });

  final NetPilotBridge bridge;
  final DesktopWindowChannel? desktopWindow;
  final GlobalKey<NavigatorState>? navigatorKey;
  final TargetPlatform? desktopPlatform;
  final bool enableDevelopmentSampleProfile;
  final bool enableUiHeartbeat;
  final Stream<AndroidLaunchDelivery>? androidLaunchHandoffs;

  @override
  State<NetPilotApp> createState() => _NetPilotAppState();
}

class _NetPilotAppState extends State<NetPilotApp> with WidgetsBindingObserver {
  late final NetPilotBridge _bridge;
  late final AppLanguageController _language;
  late final HomeController _home;
  Timer? _stallSampling;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _bridge = widget.bridge;
    _home = HomeController(
      bridge: _bridge,
      enableUiHeartbeat: widget.enableUiHeartbeat,
    );
    _home.addListener(_syncStallSampling);
    _language = AppLanguageController(
      loadLanguage: () async => (await _bridge.loadUiPreferences()).language,
      saveLanguage: (languageCode) async {
        await _bridge.updateUiLanguage(languageCode);
      },
    );
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) unawaited(_language.restore());
    });
  }

  void _syncStallSampling() {
    final state = _home.state;
    if (state.lifecycleState == 'resumed' &&
        state.tunnelAuthorityReady &&
        state.tunnelStatus.lifecycle.state ==
            TunnelLifecycleStateView.running) {
      _stallSampling ??= Timer.periodic(
          const Duration(seconds: 8), (_) => _home.sampleForegroundStalls());
    } else {
      _stallSampling?.cancel();
      _stallSampling = null;
      _home.stallHints.hide();
    }
  }

  @override
  void didHaveMemoryPressure() => AppLauncherIcon.clearCache();

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _language.dispose();
    _stallSampling?.cancel();
    _home.removeListener(_syncStallSampling);
    _home.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    _registerNetPilotLicenses(DefaultAssetBundle.of(context).loadString);
    final window = widget.desktopWindow;
    Widget home(VoidCallback? onQuit) => HomeScreen.withController(
          controller: _home,
          androidLaunchHandoffs: widget.androidLaunchHandoffs,
          desktopWindow: window,
          onQuit: onQuit,
          enableDevelopmentSampleProfile: widget.enableDevelopmentSampleProfile,
        );
    return ListenableBuilder(
      listenable: _language,
      builder: (context, _) {
        return AppStringsScope(
          language: _language.language,
          desktopPlatform: widget.desktopPlatform,
          onLanguageChanged: _language.select,
          child: MaterialApp(
            title: 'NetPilot',
            navigatorKey: widget.navigatorKey,
            debugShowCheckedModeBanner: false,
            locale: Locale(_language.language.code),
            supportedLocales: const <Locale>[
              Locale('zh'),
              Locale('en'),
            ],
            localizationsDelegates: const <LocalizationsDelegate<dynamic>>[
              GlobalMaterialLocalizations.delegate,
              GlobalWidgetsLocalizations.delegate,
              GlobalCupertinoLocalizations.delegate,
            ],
            theme: NetPilotTheme.data(),
            themeMode: ThemeMode.light,
            builder: (context, navigator) => Theme(
              data: NetPilotTheme.routeThemeOf(context),
              child: LiveStallHintOverlay(
                  hints: _home.stallHints,
                  child: FoldableWorkspace(
                    companion: FoldConnectionOverview(controller: _home),
                    child: navigator!,
                  )),
            ),
            home: window == null
                ? home(null)
                : DesktopTray(home: _home, window: window, buildHome: home),
          ),
        );
      },
    );
  }
}
