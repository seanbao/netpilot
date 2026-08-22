import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_strings.dart';

void main() {
  test('messages localize stable operation labels', () {
    const zh = AppStrings(AppLanguage.zh);
    const en = AppStrings(AppLanguage.en);

    expect(
      const UiMessage(UiMessageKind.profileTextRequired).text(zh),
      '请先选择 YAML 文件，或粘贴 Clash/mihomo YAML。',
    );
    expect(
      const UiMessage(UiMessageKind.profileTextRequired).text(en),
      'Choose a YAML file, or paste a Clash/mihomo YAML profile first.',
    );
    expect(
      const UiMessage(UiMessageKind.diagnosticsExportCancelled).text(zh),
      '已取消导出诊断日志',
    );
    expect(
      const UiMessage(UiMessageKind.diagnosticsExportCancelled).text(en),
      'Diagnostics log export cancelled',
    );
    expect(
      const UiMessage(UiMessageKind.profileSwitchBlocked).text(zh),
      'VPN 运行或启动处理中，停止后再切换配置。',
    );
    expect(
      const UiMessage(UiMessageKind.profileSwitchBlocked).text(en),
      'Stop the VPN before switching profiles.',
    );
    expect(
      const UiMessage(UiMessageKind.startupSettlementTimeout).text(zh),
      'VPN 未能在 135 秒内完成启动，本次尝试已停止。请重试并导出诊断日志。',
    );
    expect(
      const UiMessage(UiMessageKind.startupSettlementTimeout).text(en),
      'The VPN did not finish starting within 135 seconds, so this attempt was stopped. Retry and export diagnostics.',
    );
    expect(UiMessage.text('raw message').text(zh), 'raw message');
    expect(
      UiMessage.bridgeError('boom').text(en),
      'The operation did not finish, and NetPilot did not treat it as successful. Retry; if it still fails, export diagnostics.',
    );
    expect(
      UiMessage.bridgeError('profile content could not be imported').text(zh),
      '无法使用这份配置：YAML 内容无法解析或不受支持。请检查文件后重试。',
    );
    expect(
      UiMessage.bridgeError('profile content could not be imported').text(en),
      'This profile cannot be used because its YAML could not be parsed or is unsupported. Check the file and try again.',
    );
    expect(
      UiMessage.bridgeError('control.v1 platform bootstrap failed').text(zh),
      '本机服务暂时未就绪。当前配置仍保存在本机，请稍后重试；NetPilot 不会把它当作未导入。',
    );
    expect(
      UiMessage.bridgeError('control.v1 platform bootstrap failed').text(en),
      'The local service is not ready yet. Saved profiles remain on this device; retry shortly. NetPilot will not treat them as missing.',
    );
    expect(
      UiMessage.bridgeError(
        const FormatException('applied artifact snapshot is inconsistent'),
      ).text(zh),
      'VPN 状态同步异常，页面已恢复可操作。请重试；如果问题重复出现，请导出诊断日志。',
    );
    expect(
      UiMessage.bridgeError(
        const FormatException(
            'pending artifact apply snapshot is inconsistent'),
      ).text(en),
      'VPN status could not be synchronized. The page is interactive again. Retry; if the problem repeats, export diagnostics.',
    );
  });

  test('begin clears stale messages and records the busy phase', () {
    final state = const UiOperationState.idle()
        .showNotice(UiMessage.text('done'))
        .begin(busyPhase: 'probe');

    expect(state.busy, isTrue);
    expect(state.busyPhase, 'probe');
    expect(state.error, isNull);
    expect(state.notice, isNull);
  });

  test('complete clears busy state while preserving the latest message', () {
    final state = const UiOperationState.idle()
        .begin(busyPhase: 'reload')
        .showNotice(const UiMessage(UiMessageKind.routingReloaded))
        .complete();

    expect(state.busy, isFalse);
    expect(state.busyPhase, isEmpty);
    expect(state.error, isNull);
    expect(state.notice?.kind, UiMessageKind.routingReloaded);
  });

  test('errors clear notices and notices clear errors', () {
    final failed = const UiOperationState.idle()
        .showNotice(UiMessage.text('old notice'))
        .showBridgeError('bridge failed');

    expect(failed.notice, isNull);
    expect(failed.error?.kind, UiMessageKind.bridgeError);
    expect(failed.error?.detail, 'bridge failed');

    final recovered = failed.showNotice(UiMessage.text('ok'));

    expect(recovered.error, isNull);
    expect(recovered.notice?.detail, 'ok');
  });

  test('clearNotice leaves errors and busy state untouched', () {
    final busy = const UiOperationState.idle()
        .begin(busyPhase: 'export')
        .showNotice(UiMessage.text('exported'))
        .clearNotice();

    expect(busy.busy, isTrue);
    expect(busy.busyPhase, 'export');
    expect(busy.notice, isNull);

    final failed =
        const UiOperationState.idle().showBridgeError('failed').clearNotice();

    expect(failed.error?.detail, 'failed');
    expect(failed.notice, isNull);
  });
}
