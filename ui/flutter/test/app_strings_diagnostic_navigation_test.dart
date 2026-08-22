import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';

void main() {
  for (final language in AppLanguage.values) {
    test('help names the diagnostics entry in Access ${language.name}', () {
      final strings = AppStrings(language);
      final path = language == AppLanguage.zh
          ? '访问 > 连接与系统诊断'
          : 'Access > System diagnostics';
      expect(strings.helpStepVerify, contains(path));
      expect(strings.helpStepVerify, isNot(contains('高级 > 诊断')));
      expect(strings.helpStepVerify, isNot(contains('Advanced > Diagnostics')));
    });

    test('Settings names its direct diagnostics action ${language.name}', () {
      final strings = AppStrings(language);
      final destination =
          language == AppLanguage.zh ? '连接与系统诊断' : 'System diagnostics';
      final action =
          language == AppLanguage.zh ? '打开$destination' : 'Open $destination';
      expect(strings.openConnectionDiagnostics, action);
      expect(strings.diagnosticsDataSettingsBody, contains(destination));
    });
  }
}
