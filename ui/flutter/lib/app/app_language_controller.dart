import 'dart:async';

import 'package:flutter/foundation.dart';

import '../app_strings.dart';

typedef AppLanguageLoader = Future<String> Function();
typedef AppLanguageSaver = Future<void> Function(String languageCode);

/// Owns the asynchronous language bootstrap independently from the widget tree.
///
/// A local selection increments [_revision], so a slow bootstrap response can
/// never overwrite a language the user selected after startup.
class AppLanguageController extends ChangeNotifier {
  AppLanguageController({
    required AppLanguageLoader loadLanguage,
    required AppLanguageSaver saveLanguage,
    AppLanguage initialLanguage = AppLanguage.zh,
  })  : _loadLanguage = loadLanguage,
        _saveLanguage = saveLanguage,
        _language = initialLanguage;

  final AppLanguageLoader _loadLanguage;
  final AppLanguageSaver _saveLanguage;

  AppLanguage _language;
  Future<void> _saveTail = Future<void>.value();
  int _revision = 0;
  bool _disposed = false;

  AppLanguage get language => _language;

  Future<void> restore() async {
    final revision = _revision;
    try {
      final code = await _loadLanguage();
      if (_disposed || revision != _revision) {
        return;
      }
      final restored = appLanguageFromCode(code);
      if (restored == _language) {
        return;
      }
      _language = restored;
      notifyListeners();
    } catch (_) {
      // The configured default remains usable when platform state is absent.
    }
  }

  void select(AppLanguage language) {
    if (_disposed) {
      return;
    }
    _revision++;
    if (language == _language) {
      _queuePersistence(language);
      return;
    }
    _language = language;
    notifyListeners();
    _queuePersistence(language);
  }

  void _queuePersistence(AppLanguage language) {
    _saveTail = _saveTail.then((_) => _saveLanguage(language.code)).catchError(
      (_) {
        // Language selection is local-first. A later selection can retry.
      },
    );
    unawaited(_saveTail);
  }

  @override
  void dispose() {
    _disposed = true;
    _revision++;
    super.dispose();
  }
}
