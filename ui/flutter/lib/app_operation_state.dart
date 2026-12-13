import 'app_strings.dart';
import 'bridge/control_v1_errors.dart';
import 'bridge/gen/netpilot/v1/common.pb.dart' as common;

const profileFilePickerBusyPhase = 'profile_file_picker';

enum UiMessageKind {
  profileTextRequired,
  notificationPermissionDenied,
  notificationPermissionInterrupted,
  notificationPermissionTimedOut,
  routingReloaded,
  routingReloadNotApplied,
  runtimeApplyCommitted,
  runtimeApplyPending,
  runtimeApplyApplied,
  runtimeApplyNotRequired,
  runtimeApplyFailed,
  runtimeApplyCommittedRefreshFailed,
  diagnosticsExported,
  diagnosticsExportCancelled,
  systemSettingsOpened,
  batterySettingsOpened,
  appDetailsSettingsOpened,
  appDetailsBatterySettingsOpened,
  systemBatterySettingsOpened,
  startTimeout,
  startupSettlementTimeout,
  sampleProfileLoaded,
  profileSwitchBlocked,
  profileSwitchTargetUnavailable,
  profileSwitchInterrupted,
  profileSwitchDisconnected,
  profileSwitchConnected,
  frameworkAlwaysOnStop,
  ruleReviewExpired,
  ruleDraftCleanupFailed,
  tunnelStatusReadWarning,
  profileFileTooLarge,
  profileFilePickerUnavailable,
  profileFilePickerTimedOut,
  profileFilePickerExpired,
  profileFileSourceInvalid,
  profileFilePermissionDenied,
  profileFileReadFailed,
  profileFileReadTimedOut,
  bridgeError,
  rawText,
}

class UiMessage {
  const UiMessage(this.kind, [this.detail = '']);

  factory UiMessage.bridgeError(
    Object error, {
    bool pickingProfileFile = false,
  }) {
    if (error is NotificationPermissionRequestCancelled) {
      return const UiMessage(UiMessageKind.notificationPermissionInterrupted);
    }
    if (error is NotificationPermissionRequestTimedOut) {
      return const UiMessage(UiMessageKind.notificationPermissionTimedOut);
    }
    if (error is NetPilotControlV1Exception &&
        error.origin == common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST &&
        error.activityRequestBrokerCode == 'PROFILE_FILE_TOO_LARGE') {
      return const UiMessage(UiMessageKind.profileFileTooLarge);
    }
    if (pickingProfileFile && error is ProfileFilePickerTimedOut) {
      return const UiMessage(UiMessageKind.profileFilePickerTimedOut);
    }
    if (pickingProfileFile && error is ProfileFilePickerExpired) {
      return const UiMessage(UiMessageKind.profileFilePickerExpired);
    }
    if (pickingProfileFile &&
        error is NetPilotControlV1Exception &&
        error.origin == common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST) {
      final kind = switch (error.activityRequestBrokerCode) {
        'ACTIVITY_REF_EXPIRED' => UiMessageKind.profileFilePickerExpired,
        'ACTIVITY_NOT_RESUMED' ||
        'ACTIVITY_LAUNCH_FAILED' ||
        'PROFILE_FILE_PICKER_UNAVAILABLE' =>
          UiMessageKind.profileFilePickerUnavailable,
        'PROFILE_FILE_SOURCE_INVALID' => UiMessageKind.profileFileSourceInvalid,
        'PROFILE_FILE_PERMISSION_DENIED' =>
          UiMessageKind.profileFilePermissionDenied,
        'PROFILE_FILE_READ_FAILED' ||
        'PROFILE_FILE_READER_UNAVAILABLE' =>
          UiMessageKind.profileFileReadFailed,
        'PROFILE_FILE_READ_TIMEOUT' => UiMessageKind.profileFileReadTimedOut,
        _ => null,
      };
      if (kind != null) return UiMessage(kind);
    }
    if (error is NetPilotControlV1Exception &&
        error.origin == common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST &&
        error.code == common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION &&
        error.fieldViolations
            .containsKey('execute.stop_tunnel.android_always_on')) {
      return const UiMessage(UiMessageKind.frameworkAlwaysOnStop);
    }
    return UiMessage(UiMessageKind.bridgeError, error.toString());
  }

  factory UiMessage.text(String value) {
    return UiMessage(UiMessageKind.rawText, value);
  }

  final UiMessageKind kind;
  final String detail;

  String text(AppStrings t) {
    switch (kind) {
      case UiMessageKind.profileTextRequired:
        return t.profileTextRequired;
      case UiMessageKind.notificationPermissionDenied:
        return t.notificationPermissionDenied;
      case UiMessageKind.notificationPermissionInterrupted:
        return t.notificationPermissionInterrupted;
      case UiMessageKind.notificationPermissionTimedOut:
        return t.notificationPermissionTimedOut;
      case UiMessageKind.routingReloaded:
        return t.routingReloaded;
      case UiMessageKind.routingReloadNotApplied:
        return t.routingReloadNotApplied;
      case UiMessageKind.runtimeApplyCommitted:
        return t.runtimeApplyCommitted;
      case UiMessageKind.runtimeApplyPending:
        return t.runtimeApplyPending;
      case UiMessageKind.runtimeApplyApplied:
        return t.runtimeApplyApplied;
      case UiMessageKind.runtimeApplyNotRequired:
        return t.runtimeApplyNotRequired;
      case UiMessageKind.runtimeApplyFailed:
        return t.runtimeApplyFailed(detail);
      case UiMessageKind.runtimeApplyCommittedRefreshFailed:
        return t.runtimeApplyCommittedRefreshFailed(detail);
      case UiMessageKind.diagnosticsExported:
        return t.diagnosticsExported;
      case UiMessageKind.diagnosticsExportCancelled:
        return t.diagnosticsExportCancelled;
      case UiMessageKind.systemSettingsOpened:
        return t.systemSettingsOpened;
      case UiMessageKind.batterySettingsOpened:
        return t.batterySettingsOpened;
      case UiMessageKind.appDetailsSettingsOpened:
        return t.appDetailsSettingsOpened;
      case UiMessageKind.appDetailsBatterySettingsOpened:
        return t.appDetailsBatterySettingsOpened;
      case UiMessageKind.systemBatterySettingsOpened:
        return t.systemBatterySettingsOpened;
      case UiMessageKind.startTimeout:
        return t.startTimeout;
      case UiMessageKind.startupSettlementTimeout:
        return t.startupSettlementTimeout;
      case UiMessageKind.sampleProfileLoaded:
        return t.sampleProfileLoaded;
      case UiMessageKind.profileSwitchBlocked:
        return t.profileSwitchBlocked;
      case UiMessageKind.profileSwitchTargetUnavailable:
        return t.isZh
            ? '目标配置暂时无法连接。请检查配置或刷新后重试。'
            : 'The destination profile is not ready to connect. Check the profile or refresh before trying again.';
      case UiMessageKind.profileSwitchInterrupted:
        return t.isZh
            ? '切换未确认完成。请检查 VPN 状态，再选择配置并连接。'
            : 'The switch did not reach a confirmed connection. Check the VPN status before selecting a profile and connecting.';
      case UiMessageKind.profileSwitchDisconnected:
        return t.isZh
            ? '配置切换中断，VPN 已断开。请选择配置后重新连接。'
            : 'Profile switch interrupted. The VPN is disconnected. Choose a profile and reconnect.';
      case UiMessageKind.profileSwitchConnected:
        return t.isZh ? '已连接到所选配置。' : 'Connected using the selected profile.';
      case UiMessageKind.frameworkAlwaysOnStop:
        return t.isZh
            ? 'Android 正在维持此 VPN 连接。请在 Android VPN 设置中关闭「始终开启 VPN」，然后断开或切换配置。'
            : 'Android is keeping this VPN connected. Turn off Always-on VPN in Android VPN settings before disconnecting or switching profiles.';
      case UiMessageKind.ruleDraftCleanupFailed:
        return t.ruleDraftCleanupFailed;
      case UiMessageKind.ruleReviewExpired:
        return t.ruleReviewExpired;
      case UiMessageKind.profileFileTooLarge:
        return t.profileFileTooLarge;
      case UiMessageKind.profileFilePickerUnavailable:
        return t.profileFilePickerUnavailable;
      case UiMessageKind.profileFilePickerTimedOut:
        return t.profileFilePickerTimedOut;
      case UiMessageKind.profileFilePickerExpired:
        return t.profileFilePickerExpired;
      case UiMessageKind.profileFileSourceInvalid:
        return t.profileFileSourceInvalid;
      case UiMessageKind.profileFilePermissionDenied:
        return t.profileFilePermissionDenied;
      case UiMessageKind.profileFileReadFailed:
        return t.profileFileReadFailed;
      case UiMessageKind.profileFileReadTimedOut:
        return t.profileFileReadTimedOut;
      case UiMessageKind.bridgeError:
        return t.errorMessage(detail);
      case UiMessageKind.tunnelStatusReadWarning:
        return t.tunnelStatusReadWarning;
      case UiMessageKind.rawText:
        return detail;
    }
  }
}

/// Point-in-time read freshness only; never a mutation outcome or authority.
class TunnelStatusReadWarning {
  const TunnelStatusReadWarning({required this.generation});
  final int generation;
  UiMessage get message =>
      const UiMessage(UiMessageKind.tunnelStatusReadWarning);
}

class UiOperationState {
  const UiOperationState({
    required this.busy,
    required this.busyPhase,
    required this.error,
    required this.notice,
    this.tunnelReadWarning,
  });

  const UiOperationState.idle()
      : busy = false,
        busyPhase = '',
        error = null,
        notice = null,
        tunnelReadWarning = null;

  final bool busy;
  final String busyPhase;
  final UiMessage? error;
  final UiMessage? notice;
  final TunnelStatusReadWarning? tunnelReadWarning;

  UiOperationState begin({String busyPhase = 'action'}) {
    return UiOperationState(
      busy: true,
      busyPhase: busyPhase,
      error: null,
      notice: null,
      tunnelReadWarning: tunnelReadWarning,
    );
  }

  UiOperationState complete() {
    return UiOperationState(
      busy: false,
      busyPhase: '',
      error: error,
      notice: notice,
      tunnelReadWarning: tunnelReadWarning,
    );
  }

  UiOperationState showError(UiMessage error) {
    return UiOperationState(
      busy: busy,
      busyPhase: busyPhase,
      error: error,
      notice: null,
      tunnelReadWarning: tunnelReadWarning,
    );
  }

  UiOperationState showBridgeError(Object error) {
    return showError(
      UiMessage.bridgeError(
        error,
        pickingProfileFile: busyPhase == profileFilePickerBusyPhase,
      ),
    );
  }

  UiOperationState showNotice(UiMessage notice) {
    return UiOperationState(
      busy: busy,
      busyPhase: busyPhase,
      error: null,
      notice: notice,
      tunnelReadWarning: tunnelReadWarning,
    );
  }

  UiOperationState clearMessages() {
    return UiOperationState(
      busy: busy,
      busyPhase: busyPhase,
      error: null,
      notice: null,
      tunnelReadWarning: tunnelReadWarning,
    );
  }

  UiOperationState clearNotice() {
    return UiOperationState(
      busy: busy,
      busyPhase: busyPhase,
      error: error,
      notice: null,
      tunnelReadWarning: tunnelReadWarning,
    );
  }

  UiOperationState withTunnelReadWarning(TunnelStatusReadWarning? warning) =>
      UiOperationState(
          busy: busy,
          busyPhase: busyPhase,
          error: error,
          notice: notice,
          tunnelReadWarning: warning);
}
