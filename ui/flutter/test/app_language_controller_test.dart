import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/app_language_controller.dart';
import 'package:netpilot/app_strings.dart';

void main() {
  test('BCP 47 variants select the supported primary language', () {
    expect(appLanguageFromCode('en-US'), AppLanguage.en);
    expect(appLanguageFromCode('EN-Latn-US'), AppLanguage.en);
    expect(appLanguageFromCode('zh-CN'), AppLanguage.zh);
  });

  test('local selection wins over a late bootstrap response', () async {
    final restored = Completer<String>();
    final saved = <String>[];
    final controller = AppLanguageController(
      loadLanguage: () => restored.future,
      saveLanguage: (languageCode) async => saved.add(languageCode),
    );
    addTearDown(controller.dispose);

    final restore = controller.restore();
    controller.select(AppLanguage.en);
    restored.complete('zh');
    await restore;

    expect(controller.language, AppLanguage.en);
    expect(saved, ['en']);
  });

  test('late bootstrap response is ignored after dispose', () async {
    final restored = Completer<String>();
    final controller = AppLanguageController(
      loadLanguage: () => restored.future,
      saveLanguage: (_) async {},
    );
    var notifications = 0;
    controller.addListener(() => notifications++);

    final restore = controller.restore();
    controller.dispose();
    restored.complete('en');
    await restore;

    expect(notifications, 0);
  });

  test('failed persistence keeps the local selection usable', () async {
    final controller = AppLanguageController(
      loadLanguage: () async => 'zh',
      saveLanguage: (_) async => throw StateError('offline'),
    );
    addTearDown(controller.dispose);

    controller.select(AppLanguage.en);
    await Future<void>.delayed(Duration.zero);

    expect(controller.language, AppLanguage.en);
  });

  test('persistence is serialized so an older write cannot win', () async {
    final firstSave = Completer<void>();
    final saves = <String>[];
    final controller = AppLanguageController(
      loadLanguage: () async => 'zh',
      saveLanguage: (languageCode) async {
        saves.add(languageCode);
        if (saves.length == 1) {
          await firstSave.future;
        }
      },
    );
    addTearDown(controller.dispose);

    controller.select(AppLanguage.en);
    controller.select(AppLanguage.zh);
    await Future<void>.delayed(Duration.zero);
    expect(saves, ['en']);

    firstSave.complete();
    await Future<void>.delayed(Duration.zero);
    await Future<void>.delayed(Duration.zero);

    expect(saves, ['en', 'zh']);
    expect(controller.language, AppLanguage.zh);
  });
}
