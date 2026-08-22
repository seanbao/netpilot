import 'dart:convert';
import 'dart:io';
import 'dart:math';
import 'package:fixnum/fixnum.dart';
import 'control_v1_daily_use.dart' show DailyUseExecute;
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'runtime_dns_models.dart';

/// Reuses the negotiated typed exchange. OP145 is historical Core evidence;
/// OP225 is a single explicit Host/Native action, never a replay-safe read.
class ControlV1DnsDiagnosticsClient implements DnsDiagnosticsClientPort {
  ControlV1DnsDiagnosticsClient(this._execute, {int Function()? nowMs})
      : _nowMs = nowMs ?? (() => DateTime.now().millisecondsSinceEpoch);
  final DailyUseExecute _execute;
  final int Function() _nowMs;
  static final _id = RegExp(r'^[A-Za-z0-9._:-]{1,128}$');
  static final _hash = RegExp(r'^sha256:[0-9a-f]{64}$');
  static final _reason = RegExp(r'^[a-z_]{1,64}$');
  static const _classes = {
    'dns_exchange': 'configured_resolver_result',
    'dns_upstream': 'upstream_api_call',
    'pre_match_mapping': 'mapping_check',
    'pre_match_resolve': 'pre_match_resolution',
    'pre_match_sniff': 'sniffed_hostname',
    'dns_recovery': 'recovery_action',
  };
  final _pages = <String, _DnsPageCursor>{};
  final _prepared = <String, _PreparedDnsRecovery>{};
  final _spentTriggers = <String, int>{};
  final _spentIds = <String, int>{};
  static String _triggerKey(pb.RuntimeDNSCaptureSource s, String operation) => [
        s.captureId,
        s.ownerEpoch,
        s.artifactSha256,
        s.androidNetworkGeneration.toString(),
        s.networkGeneration.toString(),
        s.dnsEpoch.toString(),
        s.networkContextId,
        s.dnsContextId,
        operation,
      ].join('\u0000');
  void _prune() {
    final now = _nowMs();
    final retainedKey = _retained == null
        ? null
        : _triggerKey(_retained!.facts.ticket.source,
            _retained!.facts.triggerOperationId);
    _spentTriggers
        .removeWhere((key, until) => key != retainedKey && now >= until);
    _spentIds.removeWhere(
        (id, until) => id != _retained?.recoveryId && now >= until);
    _prepared.removeWhere((id, prepared) =>
        id != _retained?.recoveryId &&
        now >= prepared.trigger.endedUnixMs + 30000);
  }

  void _markSpent(DnsRecoveryCommandView command) {
    final prepared = _prepared[command.recoveryId];
    final expiry = prepared != null && prepared.command.facts == command.facts
        ? prepared.trigger.endedUnixMs + 30000
        : command.deadlineUnixMs + 30000;
    final key = _triggerKey(
        command.facts.ticket.source, command.facts.triggerOperationId);
    _spentTriggers.putIfAbsent(key, () => expiry);
    _spentIds.putIfAbsent(
        command.recoveryId, () => command.deadlineUnixMs + 120000);
  }

  DnsRecoveryCommandView? _retained;
  DnsRecoveryReceiptView? _receipt;
  @override
  DnsRecoveryCommandView? get retainedCommand => _retained;
  @override
  DnsRecoveryReceiptView? get retainedReceipt => _receipt;

  static void _check(bool value, String field) {
    if (!value) throw FormatException('DNS $field is invalid');
  }

  static bool _text(String s, int max) =>
      utf8.encode(s).length <= max &&
      !RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(s);
  static bool _host(String s) =>
      s.isNotEmpty &&
      s.length <= 253 &&
      s == s.toLowerCase() &&
      !s.endsWith('.') &&
      InternetAddress.tryParse(s) == null &&
      s.split('.').every((label) =>
          label.length <= 63 &&
          RegExp(r'^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$').hasMatch(label));
  static void _source(pb.RuntimeDNSCaptureSource s) {
    _check(
        RegExp(r'^[0-9a-f]{32}$').hasMatch(s.captureId) &&
            s.captureId != '0' * 32 &&
            RegExp(r'^rm1:[0-9a-f]{32}:[1-9][0-9]{0,18}$')
                .hasMatch(s.ownerEpoch) &&
            s.ownerEpoch.substring(4, 36) != '0' * 32 &&
            BigInt.parse(s.ownerEpoch.split(':').last) <=
                BigInt.parse('9223372036854775807') &&
            _hash.hasMatch(s.artifactSha256) &&
            s.androidNetworkGeneration > Int64.ZERO &&
            s.networkGeneration > Int64.ZERO &&
            s.dnsEpoch > Int64.ZERO &&
            s.networkContextId ==
                'dns-network-v1:${s.androidNetworkGeneration}:${s.networkGeneration}' &&
            s.dnsContextId == '${s.networkContextId}:dns:${s.dnsEpoch}',
        'capture source');
  }

  static void _record(pb.RuntimeDNSRetainedRecord r, String profile) {
    _check(
        r.hasReportScope() &&
            r.hasEvent() &&
            r.reportScope.profileId == profile &&
            _hash.hasMatch(r.reportScope.configurationRevision) &&
            r.reportScope.hasCurrentCaptureSource() &&
            r.event.hasSource() &&
            r.event.source == r.reportScope.currentCaptureSource &&
            _hash.hasMatch(r.contentSha256) &&
            r.retainedAtUnixMs > Int64.ZERO &&
            _text(r.bufferEpoch, 128) &&
            r.bufferEpoch.isNotEmpty &&
            _text(r.batchToken, 256) &&
            r.batchToken.isNotEmpty &&
            r.sequence > Int64.ZERO,
        'retained origin');
    _source(r.event.source);
    final e = r.event;
    _check(
        e.schemaVersion == 1 &&
            _id.hasMatch(e.operationId) &&
            e.operationId.length <= 64 &&
            (e.parentOperationId.isEmpty ||
                _id.hasMatch(e.parentOperationId) &&
                    e.parentOperationId.length <= 64) &&
            _classes[e.phase] == r.evidenceClass &&
            e.stage == 'completed' &&
            e.startedUnixNs > Int64.ZERO &&
            e.endedUnixNs >= e.startedUnixNs &&
            e.observedUnixNs >= e.endedUnixNs &&
            e.elapsedNs >= Int64.ZERO &&
            e.queryType <= 65535 &&
            e.queryClass <= 65535 &&
            e.destinationPort <= 65535 &&
            e.addresses.length <= 16 &&
            e.responseCode >= -1 &&
            e.responseCode <= 4095 &&
            e.answerCount >= 0 &&
            e.answerCount <= 65535 &&
            e.dnsValidUntilUnixMs >= Int64.ZERO &&
            e.cacheValidUntilUnixMs >= Int64.ZERO,
        'event shape');
    for (final value in [
      e.host,
      e.hostSource,
      e.hostConfidence,
      e.transport,
      e.resolverKind,
      e.cacheState,
      e.outcome,
      e.failureKind,
      e.contextState,
      e.correlationKind,
      e.correlationKey,
      e.recoveryId,
      e.recoveryTriggerOperationId,
      e.recoveryCandidateId
    ]) {
      _check(_text(value, 253) && !value.contains('://'), 'bounded event text');
    }
    _check(
        e.host.isEmpty ||
            e.host == e.host.toLowerCase() &&
                !e.host.endsWith('.') &&
                !RegExp(r'[\s/@?#\\]').hasMatch(e.host),
        'event hostname');
    for (final ip in [e.originalIp, e.destinationIp, ...e.addresses]) {
      _check(
          ip.isEmpty ||
              !ip.contains('%') && InternetAddress.tryParse(ip) != null,
          'address');
    }
    _check(!e.responseTtlKnown || e.addresses.isNotEmpty && !e.addressesOmitted,
        'TTL evidence');
    if (e.recoveryId.isNotEmpty ||
        e.recoveryTriggerOperationId.isNotEmpty ||
        e.recoveryCandidateId.isNotEmpty) {
      _check(
          _id.hasMatch(e.recoveryId) &&
              e.recoveryId.length <= 64 &&
              _id.hasMatch(e.recoveryTriggerOperationId) &&
              e.recoveryTriggerOperationId.length <= 64 &&
              e.recoveryCandidateId == 'configured_default',
          'recovery lineage');
    }
  }

  @override
  Future<DnsEvidencePageView> read(String profileId,
      {String? pageToken}) async {
    _check(_id.hasMatch(profileId), 'profile');
    final cursor = pageToken == null ? null : _pages[pageToken];
    final previous = cursor?.page;
    _check(
        pageToken == null ||
            previous != null && previous.profileId == profileId,
        'continuation');
    final request = pageToken == null
        ? pb.ReadRuntimeDNSEvidenceRequest(
            firstPage: pb.RuntimeDNSEvidenceFirstPage(
                profileId: profileId, pageSize: 8))
        : pb.ReadRuntimeDNSEvidenceRequest(pageToken: pageToken);
    final response = (await _execute(
            common.Operation.OPERATION_READ_RUNTIME_DNS_EVIDENCE,
            pb.ExecuteRequest(readRuntimeDnsEvidence: request),
            pb.ExecuteResponse_Result.readRuntimeDnsEvidence,
            timeout: const Duration(seconds: 8)))
        .readRuntimeDnsEvidence;
    _check(
        response.profileId == profileId &&
            response.hasSourceStateVersion() &&
            RegExp(r'^s1:[0-9a-f]{32}$')
                .hasMatch(response.sourceStateVersion.lineage) &&
            response.sourceStateVersion.generation > Int64.ZERO &&
            _hash.hasMatch(response.configurationRevision) &&
            response.snapshotId.isNotEmpty &&
            _text(response.snapshotId, 256) &&
            response.snapshotUnixMs > Int64.ZERO &&
            response.historicalScopeOnly &&
            response.records.length <= 8 &&
            response.bufferSnapshots.length <= 4 &&
            response.recordLimit == 256 &&
            response.retentionMs == Int64(300000) &&
            response.totalRetainedRecords <= 256 &&
            response.offset + response.records.length <=
                response.totalRetainedRecords &&
            response.complete == response.nextPageToken.isEmpty &&
            response.complete ==
                (response.offset + response.records.length ==
                    response.totalRetainedRecords) &&
            _text(response.nextPageToken, 1024) &&
            response.writeToBuffer().length <= 60 * 1024,
        'page envelope');
    if (previous == null) {
      _check(response.offset == 0, 'first offset');
    } else {
      _check(
          response.snapshotId == previous.snapshotId &&
              response.snapshotUnixMs == previous.snapshotUnixMs &&
              response.sourceStateVersion == previous.sourceStateVersion &&
              response.configurationRevision ==
                  previous.configurationRevision &&
              response.totalRetainedRecords == previous.totalRetainedRecords &&
              response.offset == previous.offset + previous.records.length &&
              response.bufferSnapshots.length ==
                  previous.bufferSnapshots.length &&
              List.generate(response.bufferSnapshots.length, (i) => i).every(
                  (i) =>
                      response.bufferSnapshots[i] ==
                      previous.bufferSnapshots[i]) &&
              response.bufferSnapshotsPartial ==
                  previous.bufferSnapshotsPartial &&
              response.retentionSaturated == previous.retentionSaturated &&
              response.nextPageToken != pageToken,
          'frozen continuation');
    }
    final keys = <String>{...?cursor?.seen};
    for (final record in response.records) {
      _record(record, profileId);
      _check(
          keys.add(
              '${record.event.source.captureId}/${record.event.operationId}/${record.event.stage}'),
          'duplicate record');
    }
    for (final buffer in response.bufferSnapshots) {
      _check(
          buffer.hasReportScope() &&
              buffer.reportScope.profileId == profileId &&
              _hash.hasMatch(buffer.reportScope.configurationRevision) &&
              buffer.reportScope.hasCurrentCaptureSource() &&
              buffer.hasSnapshot() &&
              buffer.retainedAtUnixMs > Int64.ZERO,
          'buffer origin');
      _source(buffer.reportScope.currentCaptureSource);
      final b = buffer.snapshot;
      _check(
          b.capacity > 0 &&
              b.capacity <= 512 &&
              b.retained <= b.capacity &&
              b.maxBatchBytes == 256 * 1024 &&
              b.evidenceKind == 'native_dns_and_pre_match_facts_only' &&
              _text(b.bufferEpoch, 128),
          'buffer loss snapshot');
    }
    if (response.nextPageToken.isNotEmpty) {
      if (_pages.length >= 32) _pages.remove(_pages.keys.first);
      _pages[response.nextPageToken] =
          _DnsPageCursor(response.deepCopy()..freeze(), Set.unmodifiable(keys));
    }
    return DnsEvidencePageView(response);
  }

  @override
  bool canPrepare(DnsRetainedRecordView trigger) {
    _prune();
    if (_retained != null ||
        _spentTriggers.length >= 256 ||
        _spentTriggers.containsKey(
            _triggerKey(trigger.facts.event.source, trigger.operationId)) ||
        !trigger.eligibleTriggerAt(_nowMs()) ||
        !_host(trigger.host)) {
      return false;
    }
    try {
      _record(trigger.facts, trigger.profileId);
      return true;
    } on FormatException {
      return false;
    }
  }

  @override
  DnsRecoveryCommandView prepare(
      {required DnsRetainedRecordView trigger, required String recoveryId}) {
    _check(
        canPrepare(trigger) &&
            _id.hasMatch(recoveryId) &&
            recoveryId.length <= 64 &&
            !_prepared.containsKey(recoveryId) &&
            !_spentIds.containsKey(recoveryId),
        'explicit original trigger');
    final now = _nowMs();
    final command = DnsRecoveryCommandView(pb.RuntimeDNSRecoveryBegin(
        ticket: pb.RuntimeDNSRecoveryTicket(
            recoveryId: recoveryId, source: trigger.facts.event.source),
        profileId: trigger.profileId,
        triggerOperationId: trigger.operationId,
        candidateId: 'configured_default',
        host: trigger.host,
        queryType: trigger.queryType,
        deadlineUnixMs: Int64(min(now + 5000, trigger.endedUnixMs + 30000)),
        maxExchanges: 4));
    if (_prepared.length >= 32) _prepared.remove(_prepared.keys.first);
    _prepared[recoveryId] = _PreparedDnsRecovery(command, trigger);
    return command;
  }

  static void _command(DnsRecoveryCommandView c) {
    final b = c.facts;
    _check(
        b.hasTicket() &&
            b.ticket.hasSource() &&
            _id.hasMatch(c.recoveryId) &&
            c.recoveryId.length <= 64 &&
            _id.hasMatch(c.profileId) &&
            _id.hasMatch(b.triggerOperationId) &&
            b.triggerOperationId.length <= 64 &&
            b.candidateId == 'configured_default' &&
            _host(c.host) &&
            const {1, 28}.contains(c.queryType) &&
            b.maxExchanges >= 1 &&
            b.maxExchanges <= 4 &&
            b.deadlineUnixMs > Int64.ZERO &&
            b.writeToBuffer().length <= 8192,
        'immutable command');
    _source(b.ticket.source);
  }

  @override
  Future<DnsRecoveryReceiptView> begin(DnsRecoveryCommandView command) async {
    _command(command);
    final prepared = _prepared[command.recoveryId];
    final now = _nowMs();
    _check(
        prepared != null &&
            identical(prepared.command, command) &&
            !prepared.begun &&
            _retained == null &&
            !_spentIds.containsKey(command.recoveryId) &&
            !_spentTriggers.containsKey(_triggerKey(command.facts.ticket.source,
                command.facts.triggerOperationId)) &&
            prepared.trigger.eligibleTriggerAt(now) &&
            command.deadlineUnixMs > now &&
            command.deadlineUnixMs <= now + 5000,
        'once-only Begin');
    prepared!.begun = true;
    _markSpent(command);
    _retained = command;
    _receipt =
        null; // Before the first possible Execute, including uncertain errors.
    return _run(command, pb.RecoverRuntimeDNSRequest(begin: command.facts),
        timeout: Duration(milliseconds: command.deadlineUnixMs - now));
  }

  void _retainForRead(DnsRecoveryCommandView command) {
    _command(command);
    _check(_retained == null || _retained!.facts == command.facts,
        'original retained ticket');
    _retained ??= command;
    _markSpent(command);
  }

  @override
  Future<DnsRecoveryReceiptView> query(DnsRecoveryCommandView command) {
    _retainForRead(command);
    return _run(
        command, pb.RecoverRuntimeDNSRequest(query: command.facts.ticket));
  }

  @override
  Future<DnsRecoveryReceiptView> cancel(DnsRecoveryCommandView command) {
    _retainForRead(command);
    return _run(
        command, pb.RecoverRuntimeDNSRequest(cancel: command.facts.ticket));
  }

  Future<DnsRecoveryReceiptView> _run(
      DnsRecoveryCommandView command, pb.RecoverRuntimeDNSRequest request,
      {Duration timeout = const Duration(seconds: 5)}) async {
    final raw = (await _execute(
            common.Operation.OPERATION_RECOVER_RUNTIME_DNS,
            pb.ExecuteRequest(recoverRuntimeDns: request),
            pb.ExecuteResponse_Result.recoverRuntimeDns,
            timeout: timeout))
        .recoverRuntimeDns;
    _validateReceipt(command, raw);
    final received = DnsRecoveryReceiptView(raw, command: command);
    // A delayed Begin/running or missing lookup cannot erase a known terminal
    // result, revive a finished tracking record or replace another ticket.
    if (_retained?.facts == command.facts) {
      if (_receipt?.terminal != true) _receipt = received;
      return _receipt!;
    }
    return received;
  }

  static void _validateReceipt(
      DnsRecoveryCommandView c, pb.RecoverRuntimeDNSResponse r) {
    final b = c.facts;
    _check(
        r.hasTicket() &&
            r.ticket == b.ticket &&
            _reason.hasMatch(r.reasonCode) &&
            const {
              'running',
              'applied',
              'not_applied',
              'rejected',
              'cancelled',
              'unknown',
              'not_found'
            }.contains(r.disposition) &&
            r.exchangeAttempts <= b.maxExchanges &&
            r.startedUnixNs >= Int64.ZERO &&
            r.endedUnixNs >= Int64.ZERO &&
            r.cacheApplied == (r.disposition == 'applied') &&
            (r.disposition != 'applied' || r.reasonCode == 'native_cache_cas'),
        'receipt identity or outcome');
    final missing = r.disposition == 'not_found' &&
        r.reasonCode == 'host_receipt_unavailable';
    _check(
        missing
            ? (r.profileId.isEmpty || r.profileId == b.profileId) &&
                (r.triggerOperationId.isEmpty ||
                    r.triggerOperationId == b.triggerOperationId) &&
                (r.candidateId.isEmpty || r.candidateId == b.candidateId) &&
                r.exchangeAttempts == 0 &&
                !r.cacheApplied
            : r.profileId == b.profileId &&
                r.triggerOperationId == b.triggerOperationId &&
                r.candidateId == b.candidateId,
        'original receipt provenance');
    if (r.disposition == 'applied' ||
        r.disposition == 'not_applied' ||
        r.disposition == 'cancelled') {
      _check(r.startedUnixNs > Int64.ZERO && r.endedUnixNs >= r.startedUnixNs,
          'terminal native clock');
    }
  }

  @override
  void closeLocalTracking(DnsRecoveryCommandView command) {
    _check(
        _retained?.facts == command.facts &&
            _receipt?.terminal != true &&
            _nowMs() >= command.deadlineUnixMs,
        'explicit expired local tracking');
    _markSpent(command);
    _retained = null;
    _receipt = null;
  }

  @override
  void finish(DnsRecoveryCommandView command) {
    _check(_retained?.facts == command.facts && _receipt?.terminal == true,
        'confirmed terminal tracking');
    _retained = null;
    _receipt = null;
  }
}

class _PreparedDnsRecovery {
  _PreparedDnsRecovery(this.command, this.trigger);
  final DnsRecoveryCommandView command;
  final DnsRetainedRecordView trigger;
  bool begun = false;
}

class _DnsPageCursor {
  _DnsPageCursor(this.page, this.seen);
  final pb.ReadRuntimeDNSEvidenceResponse page;
  final Set<String> seen;
}
