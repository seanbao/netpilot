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
      expect(
          strings.diagnosticRuntimeMonitorReportFailures(
              4, 'unrecognized-monitor-condition'),
          noDetail);
      expect(warning.split(strings.runtimeTelemetryDegraded).length, 2);
      expect(warning, isNot(contains(strings.operationFailedWithDiagnostics)));
    });

    test(
        'monitor detail identifies only the last failure without exposing its key ${language.name}',
        () {
      final t = AppStrings(language);
      const secret = 'untrusted.example/access?token=private';
      for (final (error, description) in [
        (
          'event: terminal=ActionFailed claim=7 key=$secret elapsed_ms=3; runtime catalog: trusted native source is unavailable or changed',
          t.isZh ? '未能读取或确认当前线路信息' : 'route information could not be verified'
        ),
        (
          'event: runtime planning snapshot did not cover the reported Core state',
          t.isZh ? '匹配的选路配置' : 'matching the connection record'
        ),
        (
          'probe: terminal=RunningDeadlineExceededOutcomeUnknown claim=1; $secret',
          t.isZh ? '结果尚未确认' : 'unknown outcome'
        ),
        (
          'probe: terminal=ActionFailed claim=8; VPN running',
          t.isZh ? '线路检查任务未完成' : 'route check did not finish'
        ),
      ]) {
        final warning = t.diagnosticRuntimeMonitorReportFailures(4, error);
        expect(warning, contains(t.isZh ? '最近一次' : 'Most recently'));
        expect(warning, contains(description));
        expect(warning, contains(t.runtimeTelemetryDegraded));
        expect(t.statusMessage(error).toLowerCase(), contains(description));
        expect(warning, isNot(contains(secret)));
        expect(warning, isNot(contains('terminal=')));
        expect(warning, isNot(contains(t.vpnRunningMessage)));
      }
      final fallback = t.diagnosticRuntimeMonitorReportFailures(4, '');
      for (final error in [
        'unknown $secret',
        'VPN running',
        'event: terminal=Unknown; VPN running'
      ]) {
        expect(t.diagnosticRuntimeMonitorReportFailures(4, error), fallback);
      }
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
