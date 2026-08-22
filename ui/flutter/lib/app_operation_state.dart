import 'app_strings.dart';

enum UiMessageKind {
  profileTextRequired,
  notificationPermissionDenied,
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
  startTimeout,
  startupSettlementTimeout,
  sampleProfileLoaded,
  profileSwitchBlocked,
  ruleReviewExpired,
  bridgeError,
  rawText,
}

class UiMessage {
  const UiMessage(this.kind, [this.detail = '']);

  factory UiMessage.bridgeError(Object error) {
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
      case UiMessageKind.startTimeout:
        return t.startTimeout;
      case UiMessageKind.startupSettlementTimeout:
        return t.startupSettlementTimeout;
      case UiMessageKind.sampleProfileLoaded:
        return t.sampleProfileLoaded;
      case UiMessageKind.profileSwitchBlocked:
        return t.profileSwitchBlocked;
      case UiMessageKind.ruleReviewExpired:
        return t.ruleReviewExpired;
      case UiMessageKind.bridgeError:
        return t.errorMessage(detail);
      case UiMessageKind.rawText:
        return detail;
    }
  }
}

class UiOperationState {
  const UiOperationState({
    required this.busy,
    required this.busyPhase,
    required this.error,
    required this.notice,
  });

  const UiOperationState.idle()
      : busy = false,
        busyPhase = '',
        error = null,
        notice = null;

  final bool busy;
  final String busyPhase;
  final UiMessage? error;
  final UiMessage? notice;

  UiOperationState begin({String busyPhase = 'action'}) {
    return UiOperationState(
      busy: true,
      busyPhase: busyPhase,
      error: null,
      notice: null,
    );
  }

  UiOperationState complete() {
    return UiOperationState(
      busy: false,
      busyPhase: '',
      error: error,
      notice: notice,
    );
  }

  UiOperationState showError(UiMessage error) {
    return UiOperationState(
      busy: busy,
      busyPhase: busyPhase,
      error: error,
      notice: null,
    );
  }

  UiOperationState showBridgeError(Object error) {
    return showError(UiMessage.bridgeError(error));
  }

  UiOperationState showNotice(UiMessage notice) {
    return UiOperationState(
      busy: busy,
      busyPhase: busyPhase,
      error: null,
      notice: notice,
    );
  }

  UiOperationState clearMessages() {
    return UiOperationState(
      busy: busy,
      busyPhase: busyPhase,
      error: null,
      notice: null,
    );
  }

  UiOperationState clearNotice() {
    return UiOperationState(
      busy: busy,
      busyPhase: busyPhase,
      error: error,
      notice: null,
    );
  }
}
