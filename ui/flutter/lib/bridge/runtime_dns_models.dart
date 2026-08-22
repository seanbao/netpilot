import 'dart:convert';
import 'package:fixnum/fixnum.dart';
import 'gen/netpilot/v1/control.pb.dart' as pb;

abstract interface class DnsDiagnosticsClientProvider {
  DnsDiagnosticsClientPort? get dnsDiagnosticsClient;
}

/// DNS facts are read-only. Only an explicit Begin asks the original configured
/// resolver to retry; no target-plan or enhancement permission is created.
abstract interface class DnsDiagnosticsClientPort {
  DnsRecoveryCommandView? get retainedCommand;
  DnsRecoveryReceiptView? get retainedReceipt;
  Future<DnsEvidencePageView> read(String profileId, {String? pageToken});
  bool canPrepare(DnsRetainedRecordView trigger);
  DnsRecoveryCommandView prepare({
    required DnsRetainedRecordView trigger,
    required String recoveryId,
  });
  Future<DnsRecoveryReceiptView> begin(DnsRecoveryCommandView command);
  Future<DnsRecoveryReceiptView> query(DnsRecoveryCommandView command);
  Future<DnsRecoveryReceiptView> cancel(DnsRecoveryCommandView command);

  /// Clear only a confirmed terminal local tracking record. Unknown/not-found
  /// never establishes that recovery did not happen and cannot release Begin.
  void finish(DnsRecoveryCommandView command);

  /// Explicit user-confirmed local closure after the original deadline. It
  /// sends no Native operation and leaves the spent trigger non-replayable.
  void closeLocalTracking(DnsRecoveryCommandView command);
}

class DnsEvidencePageView {
  DnsEvidencePageView(pb.ReadRuntimeDNSEvidenceResponse response)
      : facts = (response.deepCopy()..freeze());
  final pb.ReadRuntimeDNSEvidenceResponse facts;
  String get profileId => facts.profileId;
  String get configurationRevision => facts.configurationRevision;
  int get snapshotUnixMs => facts.snapshotUnixMs.toInt();
  String get nextPageToken => facts.nextPageToken;
  bool get complete => facts.complete;
  int get totalRetainedRecords => facts.totalRetainedRecords;
  List<DnsRetainedRecordView> get records => List.unmodifiable(facts.records
      .map((record) => DnsRetainedRecordView(record,
          profileId: profileId, configurationRevision: configurationRevision)));
}

/// The preparation-time scope is historical, never today's Native authority.
/// A recent matching failure may be offered for review; Host/Native still make
/// the final same-source and original-trigger admission decision.
class DnsRetainedRecordView {
  DnsRetainedRecordView(pb.RuntimeDNSRetainedRecord record,
      {required this.profileId, required this.configurationRevision})
      : facts = (record.deepCopy()..freeze());
  final pb.RuntimeDNSRetainedRecord facts;
  final String profileId, configurationRevision;
  String get operationId => facts.event.operationId;
  String get host => facts.event.host;
  int get queryType => facts.event.queryType;
  String get phase => facts.event.phase;
  String get outcome => facts.event.outcome;
  String get failureKind => facts.event.failureKind;
  int get endedUnixMs => (facts.event.endedUnixNs ~/ Int64(1000000)).toInt();
  bool eligibleTriggerAt(int nowMs) {
    final e = facts.event;
    return facts.hasReportScope() &&
        facts.hasEvent() &&
        facts.reportScope.profileId == profileId &&
        facts.reportScope.configurationRevision == configurationRevision &&
        e.hasSource() &&
        facts.reportScope.hasCurrentCaptureSource() &&
        e.source == facts.reportScope.currentCaptureSource &&
        const {'dns_exchange', 'pre_match_resolve'}.contains(e.phase) &&
        e.stage == 'completed' &&
        const {'failed', 'no_address'}.contains(e.outcome) &&
        e.recoveryId.isEmpty &&
        e.contextState.isEmpty &&
        !e.identityOmitted &&
        e.host.isNotEmpty &&
        const {1, 28}.contains(e.queryType) &&
        e.endedUnixNs > Int64.ZERO &&
        nowMs >= endedUnixMs &&
        nowMs - endedUnixMs < 30000;
  }
}

/// Immutable original ticket. Encoded/restored values are query/cancel inputs;
/// a client only admits Begin for its own once-prepared object in this process.
class DnsRecoveryCommandView {
  DnsRecoveryCommandView(pb.RuntimeDNSRecoveryBegin begin)
      : facts = (begin.deepCopy()..freeze());
  factory DnsRecoveryCommandView.restore(String encoded) {
    if (encoded.length > 12 * 1024) {
      throw const FormatException('DNS recovery command exceeds budget');
    }
    return DnsRecoveryCommandView(
        pb.RuntimeDNSRecoveryBegin.fromBuffer(base64Decode(encoded)));
  }
  final pb.RuntimeDNSRecoveryBegin facts;
  String get encoded => base64Encode(facts.writeToBuffer());
  String get profileId => facts.profileId;
  String get recoveryId => facts.ticket.recoveryId;
  String get host => facts.host;
  int get queryType => facts.queryType;
  int get deadlineUnixMs => facts.deadlineUnixMs.toInt();
}

class DnsRecoveryReceiptView {
  DnsRecoveryReceiptView(pb.RecoverRuntimeDNSResponse response,
      {required this.command})
      : facts = (response.deepCopy()..freeze());
  final pb.RecoverRuntimeDNSResponse facts;
  final DnsRecoveryCommandView command;
  String get disposition => facts.disposition;
  String get reasonCode => facts.reasonCode;
  bool get terminal => const {'applied', 'not_applied', 'rejected', 'cancelled'}
      .contains(disposition);
  bool get outcomeUnknown =>
      const {'unknown', 'not_found'}.contains(disposition);
  bool get cacheApplied => facts.cacheApplied;
}
