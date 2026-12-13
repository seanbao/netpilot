import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;

void main() {
  test('only a typed Android Always-on rejection requests system settings', () {
    final error = NetPilotControlV1Exception.withFieldViolations(
      'rejected by platform',
      code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
      origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
      fieldViolations: {
        'execute.stop_tunnel.android_always_on': 'Android owns this VPN'
      },
    );
    expect(
        UiMessage.bridgeError(error).kind, UiMessageKind.frameworkAlwaysOnStop);
    expect(UiMessage.bridgeError(StateError(error.message)).kind,
        UiMessageKind.bridgeError);
  });

  test('read warning is independent from busy and real business errors', () {
    const warning = TunnelStatusReadWarning(generation: 7);
    final state = const UiOperationState.idle()
        .begin(busyPhase: 'start_tunnel')
        .showError(UiMessage.text('real failure'))
        .withTunnelReadWarning(warning);
    expect(state.busy, isTrue);
    expect(state.error?.detail, 'real failure');
    expect(state.complete().tunnelReadWarning, same(warning));
    expect(state.withTunnelReadWarning(null).error, same(state.error));
    expect(warning.message.text(const AppStrings(AppLanguage.zh)),
        contains('不代表操作失败'));
    expect(warning.message.text(const AppStrings(AppLanguage.en)),
        contains('does not mean the operation failed'));
    expect(state.begin().tunnelReadWarning, same(warning));
  });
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
      '135 秒内未能确认 VPN 启动结果。请先核对当前状态，不要重复连接。',
    );
    expect(
      const UiMessage(UiMessageKind.startupSettlementTimeout).text(en),
      'VPN startup could not be confirmed within 135 seconds. Check the current status first; do not start another connection.',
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

  test('typed Host oversized file uses fixed localized import guidance', () {
    const zh = AppStrings(AppLanguage.zh);
    const en = AppStrings(AppLanguage.en);
    for (final detail in [
      'content://private-provider/secret-token',
      'profile content could not be imported',
    ]) {
      final message = UiMessage.bridgeError(NetPilotControlV1Exception(detail,
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          activityRequestBrokerCode: 'PROFILE_FILE_TOO_LARGE'));
      expect(message.kind, UiMessageKind.profileFileTooLarge);
      expect(message.detail, isEmpty);
      expect(message.text(zh),
          '所选文件超过 4 MiB，无法读取。YAML 配置最多 1 MiB；NetPilot 配置备份请使用“从备份恢复”，最多 4 MiB。当前配置未更改。');
      expect(message.text(en),
          'The selected file exceeds 4 MiB and cannot be read. YAML configurations are limited to 1 MiB. Use “Restore backup” for NetPilot configuration backups, up to 4 MiB. The current configuration is unchanged.');
      expect(message.text(zh), isNot(contains(detail)));
      expect(message.text(en), isNot(contains(detail)));
    }
  });

  test('oversized backup guidance has fixed localized size and preservation',
      () {
    const zh = AppStrings(AppLanguage.zh);
    const en = AppStrings(AppLanguage.en);
    expect(zh.profileBackupFileTooLarge,
        '所选备份超过 4 MiB，无法读取。请选择不超过 4 MiB 的 NetPilot 配置备份；当前配置未更改。');
    expect(en.profileBackupFileTooLarge,
        'The selected backup exceeds 4 MiB and cannot be read. Select a NetPilot configuration backup no larger than 4 MiB; the current configuration is unchanged.');
  });

  test('oversized file classification requires typed Host broker code', () {
    const detail = 'PROFILE_FILE_TOO_LARGE content://private-provider/secret';
    for (final error in const <Object>[
      detail,
      NetPilotControlV1Exception(detail,
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
          activityRequestBrokerCode: 'PROFILE_FILE_TOO_LARGE'),
      NetPilotControlV1Exception(detail,
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          activityRequestBrokerCode: 'PROFILE_FILE_TOO_LARGE'),
      NetPilotControlV1Exception(detail,
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          activityRequestBrokerCode: 'PROFILE_FILE_SOURCE_INVALID'),
      NetPilotControlV1Exception(detail,
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST),
    ]) {
      final message = UiMessage.bridgeError(error);
      expect(message.kind, UiMessageKind.bridgeError);
      expect(message.detail, detail);
      for (final language in AppLanguage.values) {
        final strings = AppStrings(language);
        expect(message.text(strings), strings.operationFailedWithDiagnostics);
        expect(message.text(strings), isNot(contains('private-provider')));
        expect(message.text(strings), isNot(contains('4 MiB')));
      }
    }
  });

  test('picker wait limits and confirmed expiry have distinct recovery', () {
    const zh = AppStrings(AppLanguage.zh);
    const en = AppStrings(AppLanguage.en);
    for (final (error, kind, chinese, english) in const [
      (
        ProfileFilePickerTimedOut(),
        UiMessageKind.profileFilePickerTimedOut,
        '等待选择文件超时。请重新选择文件。',
        'Timed out waiting for a file. Please select the file again.'
      ),
      (
        ProfileFilePickerExpired(),
        UiMessageKind.profileFilePickerExpired,
        '本次文件选择已过期。请重新选择文件。',
        'This file selection expired. Please select the file again.'
      )
    ]) {
      final message = const UiOperationState.idle()
          .begin(busyPhase: profileFilePickerBusyPhase)
          .showBridgeError(error)
          .complete()
          .error!;
      expect(message.kind, kind);
      expect(message.text(zh), chinese);
      expect(message.text(en), english);
      expect(message.detail, isEmpty);
      expect(UiMessage.bridgeError(error).kind, UiMessageKind.bridgeError);
      expect(
          UiMessage.bridgeError(NetPilotControlV1Exception(error.message),
                  pickingProfileFile: true)
              .kind,
          UiMessageKind.bridgeError);
    }
    const unrelated = NetPilotControlV1Exception('ACTIVITY_REF_EXPIRED',
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
        code: common.ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED,
        activityRequestBrokerCode: 'ACTIVITY_REF_EXPIRED');
    expect(UiMessage.bridgeError(unrelated, pickingProfileFile: true).kind,
        UiMessageKind.bridgeError);
  });

  test('YAML file import localizes typed picker and read failures', () {
    const cases = {
      'ACTIVITY_REF_EXPIRED': UiMessageKind.profileFilePickerExpired,
      'ACTIVITY_NOT_RESUMED': UiMessageKind.profileFilePickerUnavailable,
      'ACTIVITY_LAUNCH_FAILED': UiMessageKind.profileFilePickerUnavailable,
      'PROFILE_FILE_PICKER_UNAVAILABLE':
          UiMessageKind.profileFilePickerUnavailable,
      'PROFILE_FILE_SOURCE_INVALID': UiMessageKind.profileFileSourceInvalid,
      'PROFILE_FILE_PERMISSION_DENIED':
          UiMessageKind.profileFilePermissionDenied,
      'PROFILE_FILE_READ_FAILED': UiMessageKind.profileFileReadFailed,
      'PROFILE_FILE_READER_UNAVAILABLE': UiMessageKind.profileFileReadFailed,
      'PROFILE_FILE_READ_TIMEOUT': UiMessageKind.profileFileReadTimedOut,
    };
    const privateDetail = 'content://private-provider/secret-token';
    for (final entry in cases.entries) {
      final error = NetPilotControlV1Exception(
        privateDetail,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        activityRequestBrokerCode: entry.key,
      );
      final message = const UiOperationState.idle()
          .begin(busyPhase: profileFilePickerBusyPhase)
          .showBridgeError(error)
          .complete()
          .error!;
      expect(message.kind, entry.value);
      expect(message.detail, isEmpty);
      for (final language in AppLanguage.values) {
        final strings = AppStrings(language);
        expect(message.text(strings),
            isNot(strings.operationFailedWithDiagnostics));
        expect(message.text(strings), isNot(contains(privateDetail)));
      }
      expect(UiMessage.bridgeError(error).kind, UiMessageKind.bridgeError);
    }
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
