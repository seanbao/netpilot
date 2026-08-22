import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';

import '../app_strings.dart';
import '../bridge/netpilot_bridge.dart';
import '../home/home_screen.dart';
import 'app_language_controller.dart';
import 'netpilot_theme.dart';

bool _netPilotLicensesRegistered = false;

void _registerNetPilotLicenses(Future<String> Function(String) loadString) {
  if (_netPilotLicensesRegistered) return;
  _netPilotLicensesRegistered = true;
  LicenseRegistry.addLicense(() async* {
    yield LicenseEntryWithLineBreaks(
      const <String>['NetPilot'],
      await loadString('assets/legal/LICENSE.txt'),
    );
    yield LicenseEntryWithLineBreaks(
      const <String>['NetPilot third-party notices'],
      await loadString('assets/legal/THIRD_PARTY_NOTICES.md'),
    );
  });
}

class NetPilotApp extends StatefulWidget {
  const NetPilotApp({
    super.key,
    required this.bridge,
    this.enableDevelopmentSampleProfile = false,
  });

  final NetPilotBridge bridge;
  final bool enableDevelopmentSampleProfile;

  @override
  State<NetPilotApp> createState() => _NetPilotAppState();
}

class _NetPilotAppState extends State<NetPilotApp> {
  late final NetPilotBridge _bridge;
  late final AppLanguageController _language;

  @override
  void initState() {
    super.initState();
    _bridge = widget.bridge;
    _language = AppLanguageController(
      loadLanguage: () async => (await _bridge.loadUiPreferences()).language,
      saveLanguage: (languageCode) async {
        await _bridge.updateUiLanguage(languageCode);
      },
    );
    unawaited(_language.restore());
  }

  @override
  void dispose() {
    _language.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    _registerNetPilotLicenses(DefaultAssetBundle.of(context).loadString);
    return ListenableBuilder(
      listenable: _language,
      builder: (context, _) {
        return AppStringsScope(
          language: _language.language,
          onLanguageChanged: _language.select,
          child: MaterialApp(
            title: 'NetPilot',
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
            home: HomeScreen(
              bridge: _bridge,
              enableDevelopmentSampleProfile:
                  widget.enableDevelopmentSampleProfile,
            ),
          ),
        );
      },
    );
  }
}
