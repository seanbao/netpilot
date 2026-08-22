import 'dart:convert';
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'target_evidence_models.dart';
import 'temporary_target_route_models.dart';

/// A prepared native branch is separate from the independent one-shot consent
/// expressed by Begin. Reading choices never starts a verification job.
abstract interface class ScopedTargetVerificationClientPort {
  TargetVerificationCommandView prepareScoped({
    required TargetVerificationContextView context,
    required TemporaryTargetPreviewView choices,
    required String selectedCandidateReference,
    required String verificationId,
    int timeoutMs = 15000,
    TargetVerificationHTTPContractView? httpContract,
  });
}

abstract interface class TargetVerificationClientProvider {
  TargetVerificationClientPort? get targetVerificationClient;
}

abstract interface class TargetVerificationClientPort {
  Future<TargetVerificationContextView> context(String profileId);
  TargetVerificationCommandView prepare({
    required TargetVerificationContextView context,
    required String verificationId,
    required TargetIdentityView target,
    required List<String> candidateTags,
    bool useRulePaths = false,
    int timeoutMs = 15000,
    TargetVerificationHTTPContractView? httpContract,
    String fixedDestinationIp = '',
  });
  Future<TargetVerificationReceiptView> begin(
      TargetVerificationCommandView command,
      {required Future<void> Function(TargetVerificationCommandView)
          persistBeforeBegin});
  Future<TargetVerificationReceiptView> query(
      TargetVerificationCommandView command);
  Future<TargetVerificationReceiptView> cancel(
      TargetVerificationCommandView command);
}

/// A point-in-time observation. It is not permission to skip native admission.
class TargetVerificationContextView {
  TargetVerificationContextView(pb.VerifyRuntimeTargetResponse response)
      : facts = (response.deepCopy()..freeze());
  final pb.VerifyRuntimeTargetResponse facts;
  String get disposition => facts.disposition;
  String get reasonCode => facts.reasonCode;
  bool get ready => disposition == 'ready' && facts.hasContext();
  String get profileId => facts.profileId;
  int get validUntilUnixMs => facts.context.validUntilUnixMs.toInt();
}

class TargetVerificationHTTPContractView {
  const TargetVerificationHTTPContractView(
      {required this.path,
      required this.statusCode,
      required this.bodySha256,
      required this.bodyLimit});
  final String path;
  final int statusCode;
  final String bodySha256;
  final int bodyLimit;
}

/// The client has not reached its first Execute. This is process-local proof;
/// persist only the command, never this exception or its not-sent conclusion.
class TargetVerificationNotSentException implements Exception {
  const TargetVerificationNotSentException(this.cause);
  final Object cause;
  @override
  String toString() => 'Target verification was not sent: $cause';
}

/// Frozen before the first native invocation. Persist exactly this encoding;
/// restoration must query it, never rebuild it from the current configuration.
class TargetVerificationCommandView {
  TargetVerificationCommandView(pb.RuntimeTargetVerificationBegin begin)
      : facts = (begin.deepCopy()..freeze());
  factory TargetVerificationCommandView.restore(String encoded) {
    if (encoded.length > 12 * 1024) {
      throw const FormatException('verification intent exceeds budget');
    }
    return TargetVerificationCommandView(
        pb.RuntimeTargetVerificationBegin.fromBuffer(base64Decode(encoded)));
  }
  final pb.RuntimeTargetVerificationBegin facts;
  String get encoded => base64Encode(facts.writeToBuffer());
  String get verificationId => facts.ticket.verificationId;
  String get profileId => facts.profileId;
  int get deadlineUnixMs => facts.deadlineUnixMs.toInt();
  List<String> get candidateTags => List.unmodifiable(facts.candidateTags);
  bool get isScoped =>
      facts.scopedCaptureReference.isNotEmpty ||
      facts.scopedSelectedCandidateReference.isNotEmpty;
  TargetIdentityView get target => TargetIdentityView(
      kind: facts.target.kind,
      value: facts.target.value,
      port: facts.target.port,
      protocol: facts.target.protocol,
      family: facts.target.family);
}

/// Layer facts, never a claim that an application download recovered.
class TargetVerificationReceiptView {
  TargetVerificationReceiptView(pb.VerifyRuntimeTargetResponse response,
      {this.command})
      : facts = (response.deepCopy()..freeze());
  final pb.VerifyRuntimeTargetResponse facts;
  final TargetVerificationCommandView? command;
  String get disposition => facts.disposition;
  String get reasonCode => facts.reasonCode;
  bool get cleanupPending => facts.nativeCallsPending;
  bool get terminal =>
      const {'completed', 'cancelled', 'rejected'}.contains(disposition) &&
      !cleanupPending;
  bool get outcomeUnknown =>
      const {'unknown', 'not_found'}.contains(disposition);
  List<pb.RuntimeTargetVerificationResult> get results =>
      List.unmodifiable(facts.results);
}
