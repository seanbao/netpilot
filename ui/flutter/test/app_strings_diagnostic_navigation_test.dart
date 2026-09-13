import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';

void main() {
  for (final language in AppLanguage.values) {
    test('monitor failure detail ends with one period in ${language.name}', () {
      final strings = AppStrings(language);
      const terminal = 'event: terminal=ActionFailed claim=7; '
          'runtime catalog: trusted native source is unavailable or changed';
      final warning =
          strings.diagnosticRuntimeMonitorReportFailures(4, terminal);
      expect(warning, contains(strings.runtimeTelemetryDegraded));
      expect(warning, isNot(contains('。。')));
      expect(warning, isNot(contains('..')));
      final noDetail = strings.diagnosticRuntimeMonitorReportFailures(4, '');
      final expected = language == AppLanguage.zh
          ? '连接记录有 4 次处理失败。VPN 可继续运行，但本次诊断或自动选路证据可能不完整。'
          : 'Connection monitoring had 4 processing failure(s). The VPN can continue, but diagnostics or routing evidence may be incomplete.';
      expect(noDetail, expected);
    });

    test('help names the diagnostics entry in Access ${language.name}', () {
      final strings = AppStrings(language);
      final path = language == AppLanguage.zh
          ? '访问 > 系统诊断'
          : 'Access > System diagnostics';
      expect(strings.helpStepVerify, contains(path));
      expect(strings.helpStepVerify, isNot(contains('高级 > 诊断')));
      expect(strings.helpStepVerify, isNot(contains('Advanced > Diagnostics')));
    });

    test('Settings names its direct diagnostics action ${language.name}', () {
      final strings = AppStrings(language);
      final destination =
          language == AppLanguage.zh ? '系统诊断' : 'System diagnostics';
      final action =
          language == AppLanguage.zh ? '打开$destination' : 'Open $destination';
      expect(strings.openConnectionDiagnostics, action);
      expect(strings.diagnosticsDataSettingsBody, contains(destination));
    });
  }
}
