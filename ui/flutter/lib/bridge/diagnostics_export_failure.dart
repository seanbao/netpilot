import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;

import 'control_v1_errors.dart';

enum DiagnosticsExportFailureReason {
  expired,
  statusUnavailable,
  writeFailed,
  outcomeUnknown,
}

/// OP210 presentation context without retaining report bytes or document URIs.
/// A failed/unknown export must never be replaced automatically.
final class NetPilotDiagnosticsExportException
    extends NetPilotControlV1Exception {
  NetPilotDiagnosticsExportException({
    required this.reason,
    required String message,
    common.ErrorCode? code,
    common.ErrorOrigin? origin,
    bool retryable = false,
    String? activityRequestBrokerCode,
    Map<String, String> fieldViolations = const {},
  }) : super.withFieldViolations(
          message,
          code: code,
          origin: origin,
          retryable: retryable,
          activityRequestBrokerCode: activityRequestBrokerCode,
          fieldViolations: fieldViolations,
        );

  factory NetPilotDiagnosticsExportException.fromControl(
    NetPilotControlV1Exception error,
  ) =>
      NetPilotDiagnosticsExportException(
        reason: _reason(error),
        message: error.message,
        code: error.code,
        origin: error.origin,
        retryable: error.retryable,
        activityRequestBrokerCode: error.activityRequestBrokerCode,
        fieldViolations: error.fieldViolations,
      );

  final DiagnosticsExportFailureReason reason;

  static DiagnosticsExportFailureReason _reason(
    NetPilotControlV1Exception error,
  ) {
    final brokerCode = error.activityRequestBrokerCode;
    if (brokerCode == 'ACTIVITY_REF_EXPIRED') {
      return DiagnosticsExportFailureReason.expired;
    }
    if (error.code == common.ErrorCode.ERROR_CODE_NOT_FOUND) {
      return DiagnosticsExportFailureReason.statusUnavailable;
    }
    if (brokerCode == 'DIAGNOSTICS_EXPORT_IO_OUTCOME_UNKNOWN' ||
        brokerCode == 'DIAGNOSTICS_EXPORT_IO_CLOSED_OUTCOME_UNKNOWN') {
      return DiagnosticsExportFailureReason.outcomeUnknown;
    }
    if (brokerCode?.startsWith('DIAGNOSTICS_EXPORT_') == true) {
      return DiagnosticsExportFailureReason.writeFailed;
    }
    // A transport/deadline error alone cannot prove that the provider did not write.
    return DiagnosticsExportFailureReason.outcomeUnknown;
  }
}
