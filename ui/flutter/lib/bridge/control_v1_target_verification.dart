import 'dart:convert';
import 'dart:io';
import 'dart:math' show min;
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'control_v1_daily_use.dart' show DailyUseExecute;
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'target_evidence_models.dart';
import 'target_verification_models.dart';
import 'target_rule_explanation_validation.dart';
import 'temporary_target_route_models.dart';

class ControlV1TargetVerificationClient
    implements
        TargetVerificationClientPort,
        ScopedTargetVerificationClientPort {
  ControlV1TargetVerificationClient(this._execute, {int Function()? nowMs})
      : _nowMs = nowMs ?? (() => DateTime.now().millisecondsSinceEpoch);
  final DailyUseExecute _execute;
  final int Function() _nowMs;
  static final _id = RegExp(r'^[A-Za-z0-9._:-]{1,64}$');
  static final _hash = RegExp(r'^sha256:[0-9a-f]{64}$');
  static final _rawHash = RegExp(r'^[0-9a-f]{64}$');
  static const _scope = 'manual_target_no_app_identity';
  static const _scopedScope = 'manual_target_observed_native_context';
  static bool _reference(String value) =>
      value.isNotEmpty &&
      value == value.trim() &&
      utf8.encode(value).length <= 256 &&
      !RegExp(r'[\x00-\x20\x7f-\x9f]').hasMatch(value);
  static void _check(bool valid, String field) {
    if (!valid) throw FormatException('target verification $field is invalid');
  }

  void _source(pb.RuntimeDNSCaptureSource source) {
    _check(
        RegExp(r'^[0-9a-f]{32}$').hasMatch(source.captureId) &&
            source.captureId != '0' * 32 &&
            RegExp(r'^rm1:[0-9a-f]{32}:[1-9][0-9]{0,18}$')
                .hasMatch(source.ownerEpoch) &&
            _hash.hasMatch(source.artifactSha256) &&
            source.androidNetworkGeneration > Int64.ZERO &&
            source.networkGeneration > Int64.ZERO &&
            source.dnsEpoch > Int64.ZERO &&
            source.networkContextId ==
                'dns-network-v1:${source.androidNetworkGeneration}:${source.networkGeneration}' &&
            source.dnsContextId ==
                '${source.networkContextId}:dns:${source.dnsEpoch}',
        'capture source');
  }

  void _ticket(pb.RuntimeTargetVerificationTicket ticket,
      {bool scoped = false}) {
    _check(
        _id.hasMatch(ticket.verificationId) &&
            ticket.hasSource() &&
            (scoped
                ? ticket.routeSnapshotSha256.isEmpty &&
                    ticket.routeSnapshotGeneration == Int64.ZERO
                : _hash.hasMatch(ticket.routeSnapshotSha256) &&
                    ticket.routeSnapshotGeneration > Int64.ZERO),
        'ticket');
    _source(ticket.source);
  }

  void _target(pb.RuntimeTargetIdentity target) {
    _check(
        const {'domain', 'ipv4', 'ipv6'}.contains(target.kind) &&
            target.value.isNotEmpty &&
            target.value.length <= 253 &&
            !RegExp(r'[\s/@?#]').hasMatch(target.value) &&
            target.port > 0 &&
            target.port <= 65535 &&
            const {'any', 'ipv4', 'ipv6'}.contains(target.family),
        'target');
  }

  void _command(TargetVerificationCommandView command) {
    final begin = command.facts;
    _check(
        begin.hasTicket() && begin.hasTarget() && _id.hasMatch(begin.profileId),
        'command');
    _ticket(begin.ticket, scoped: command.isScoped);
    _check(validTargetVerificationMode(begin), 'verification mode');
    _target(begin.target);
    _check(
        begin.fixedDestinationIp.isEmpty ||
            begin.target.kind == 'domain' &&
                begin.fixedDestinationIp.length <= 45 &&
                RegExp(r'^[0-9a-f:.]+$').hasMatch(begin.fixedDestinationIp) &&
                (begin.fixedDestinationIp.contains(':') ||
                    begin.fixedDestinationIp.contains('.')),
        'fixed address');
    _check(
        begin.writeToBuffer().length <= 8192 &&
            begin.timeoutMs >= 100 &&
            begin.timeoutMs <= 15000 &&
            begin.deadlineUnixMs > Int64.ZERO &&
            (command.isScoped
                ? _reference(begin.scopedCaptureReference) &&
                    _reference(begin.scopedSelectedCandidateReference) &&
                    begin.target.kind == 'domain' &&
                    begin.candidateTags.isEmpty &&
                    !begin.useRulePaths &&
                    begin.fixedDestinationIp.isEmpty
                : begin.useRulePaths
                    ? begin.candidateTags.isEmpty
                    : begin.candidateTags.isNotEmpty) &&
            begin.candidateTags.length <= 8 &&
            begin.candidateTags.toSet().length == begin.candidateTags.length &&
            begin.candidateTags.every((tag) =>
                tag.isNotEmpty &&
                tag == tag.trim() &&
                utf8.encode(tag).length <= 512 &&
                !RegExp(r'[\r\n\x00]').hasMatch(tag)),
        'budget');
    if (begin.hasHttpContract()) {
      final http = begin.httpContract;
      final uri = Uri.tryParse(http.path);
      _check(
          uri != null &&
              http.path.startsWith('/') &&
              !http.path.startsWith('//') &&
              http.path.length <= 1024 &&
              uri.path == http.path &&
              !uri.hasQuery &&
              !uri.hasFragment &&
              !uri.hasAuthority &&
              !uri.hasScheme &&
              http.statusCode >= 200 &&
              http.statusCode <= 299 &&
              http.bodyLimit >= 0 &&
              http.bodyLimit <= 65536 &&
              _rawHash.hasMatch(http.bodySha256),
          'HTTP contract');
    }
  }

  @override
  Future<TargetVerificationContextView> context(String profileId) async {
    _check(_id.hasMatch(profileId), 'profile');
    final raw = await _call(pb.VerifyRuntimeTargetRequest(
        context:
            pb.RuntimeTargetVerificationContextRequest(profileId: profileId)));
    _check(
        raw.profileId == profileId &&
            raw.manualScope == _scope &&
            RegExp(r'^[a-z_]{1,64}$').hasMatch(raw.reasonCode) &&
            const {'ready', 'unavailable'}.contains(raw.disposition) &&
            raw.hasContext() == (raw.disposition == 'ready') &&
            !raw.hasTicket() &&
            !raw.hasTarget() &&
            raw.results.isEmpty &&
            !raw.nativeCallsPending &&
            raw.fixedDestinationIp.isEmpty &&
            raw.comparisonIdentitySha256.isEmpty &&
            !raw.hasVerificationMode() &&
            !raw.hasRuleExplanation(),
        'context response');
    if (raw.hasContext()) {
      final ctx = raw.context;
      _check(
          ctx.profileId == profileId &&
              ctx.hasSource() &&
              (ctx.routeSnapshotSha256.isEmpty &&
                      ctx.routeSnapshotGeneration == Int64.ZERO ||
                  _hash.hasMatch(ctx.routeSnapshotSha256) &&
                      ctx.routeSnapshotGeneration > Int64.ZERO) &&
              ctx.validUntilUnixMs > Int64.ZERO,
          'context identity');
      _source(ctx.source);
    }
    return TargetVerificationContextView(raw);
  }

  @override
  TargetVerificationCommandView prepareScoped({
    required TargetVerificationContextView context,
    required TemporaryTargetPreviewView choices,
    required String selectedCandidateReference,
    required String verificationId,
    int timeoutMs = 15000,
    TargetVerificationHTTPContractView? httpContract,
  }) {
    final now = _nowMs();
    final scoped = choices.scopedContext;
    _check(
        context.ready &&
            context.validUntilUnixMs > now &&
            choices.isScoped &&
            choices.request.selectedCandidateReference.isEmpty &&
            choices.request.comparisonReference.isEmpty &&
            !scoped.hasSelectedCandidate() &&
            scopedTemporaryTargetContextIsCurrentAt(scoped, Int64(now)),
        'current scoped choices');
    final source = context.facts.context.source;
    _check(
        context.profileId == choices.facts.profileId &&
            scoped.grant.profileId == context.profileId &&
            scoped.publication.ownerEpoch == source.ownerEpoch &&
            scoped.publication.artifactSha256 == source.artifactSha256 &&
            scoped.networkContextId == source.networkContextId &&
            scoped.dnsContextId == source.dnsContextId &&
            selectedCandidateReference != scoped.originalCandidateReference &&
            scoped.candidates
                .any((c) => c.candidateReference == selectedCandidateReference),
        'scoped source and branch');
    _check(timeoutMs >= 100 && timeoutMs <= 15000, 'scoped timeout');
    // A requested budget is an upper bound. Retain the original source
    // deadlines and use only their remaining overlap; never renew a capture.
    final effectiveTimeoutMs = min(
        timeoutMs,
        min(context.validUntilUnixMs - now,
            scoped.validUntilUnixMs.toInt() - now));
    _check(effectiveTimeoutMs >= 100, 'scoped source lifetime');
    final deadline = now + effectiveTimeoutMs;
    final command =
        TargetVerificationCommandView(
            pb.RuntimeTargetVerificationBegin(
                ticket: pb.RuntimeTargetVerificationTicket(
                    verificationId: verificationId, source: source),
                profileId: context.profileId,
                target: scoped.target,
                scopedCaptureReference: scoped.captureReference,
                scopedSelectedCandidateReference: selectedCandidateReference,
                timeoutMs: effectiveTimeoutMs,
                deadlineUnixMs: Int64(deadline),
                httpContract:
                    httpContract == null
                        ? null
                        : pb.RuntimeTargetVerificationHTTPContract(
                            path: httpContract.path,
                            statusCode: httpContract.statusCode,
                            bodySha256: httpContract.bodySha256,
                            bodyLimit: httpContract.bodyLimit)));
    _command(command);
    return command;
  }

  @override
  TargetVerificationCommandView prepare(
      {required TargetVerificationContextView context,
      required String verificationId,
      required TargetIdentityView target,
      required List<String> candidateTags,
      bool useRulePaths = false,
      int timeoutMs = 15000,
      TargetVerificationHTTPContractView? httpContract,
      String fixedDestinationIp = '',
      TargetVerificationMode? verificationMode}) {
    _check(context.ready && context.validUntilUnixMs > _nowMs(),
        'current context');
    final ctx = context.facts.context;
    final deadline = _nowMs() + timeoutMs;
    _check(deadline <= context.validUntilUnixMs, 'context lifetime');
    final command =
        TargetVerificationCommandView(
            pb.RuntimeTargetVerificationBegin(
                ticket: pb.RuntimeTargetVerificationTicket(
                    verificationId: verificationId,
                    source: ctx.source,
                    routeSnapshotSha256: ctx.routeSnapshotSha256,
                    routeSnapshotGeneration: ctx.routeSnapshotGeneration),
                profileId: context.profileId,
                target: pb.RuntimeTargetIdentity(
                    kind: target.kind,
                    value: target.value,
                    port: target.port,
                    protocol: target.protocol,
                    family: target.family),
                candidateTags: candidateTags,
                useRulePaths: useRulePaths ? true : null,
                fixedDestinationIp:
                    fixedDestinationIp.isEmpty ? null : fixedDestinationIp,
                verificationMode: verificationMode?.wireName,
                timeoutMs: timeoutMs,
                deadlineUnixMs: Int64(deadline),
                httpContract:
                    httpContract == null
                        ? null
                        : pb.RuntimeTargetVerificationHTTPContract(
                            path: httpContract.path,
                            statusCode: httpContract.statusCode,
                            bodySha256: httpContract.bodySha256,
                            bodyLimit: httpContract.bodyLimit)));
    _command(command);
    return command;
  }

  @override
  Future<TargetVerificationReceiptView> begin(
      TargetVerificationCommandView command,
      {required Future<void> Function(TargetVerificationCommandView)
          persistBeforeBegin}) async {
    // Every failure before the first Execute is explicit process-local proof,
    // including prevalidation and a deadline consumed before persistence.
    try {
      _command(command);
      _check(command.deadlineUnixMs > _nowMs(), 'start deadline');
      await persistBeforeBegin(command);
      _check(command.deadlineUnixMs > _nowMs(), 'persisted deadline');
    } catch (error) {
      throw TargetVerificationNotSentException(error);
    }
    return _run(command, pb.VerifyRuntimeTargetRequest(begin: command.facts));
  }

  @override
  Future<TargetVerificationReceiptView> query(
      TargetVerificationCommandView command) {
    _command(command);
    return _run(
        command, pb.VerifyRuntimeTargetRequest(query: command.facts.ticket));
  }

  @override
  Future<TargetVerificationReceiptView> cancel(
      TargetVerificationCommandView command) {
    _command(command);
    return _run(
        command, pb.VerifyRuntimeTargetRequest(cancel: command.facts.ticket));
  }

  Future<pb.VerifyRuntimeTargetResponse> _call(
          pb.VerifyRuntimeTargetRequest request) async =>
      (await _execute(
              common.Operation.OPERATION_VERIFY_RUNTIME_TARGET,
              pb.ExecuteRequest(verifyRuntimeTarget: request),
              pb.ExecuteResponse_Result.verifyRuntimeTarget))
          .verifyRuntimeTarget;
  Future<TargetVerificationReceiptView> _run(
      TargetVerificationCommandView command,
      pb.VerifyRuntimeTargetRequest request) async {
    final raw = await _call(request);
    _receipt(command, raw);
    return TargetVerificationReceiptView(raw, command: command);
  }

  void _receipt(TargetVerificationCommandView command,
      pb.VerifyRuntimeTargetResponse raw) {
    final begin = command.facts;
    final preAdmission = command.isScoped && raw.manualScope == _scope;
    _check(
        raw.hasTicket() &&
            raw.ticket == begin.ticket &&
            (raw.manualScope == (command.isScoped ? _scopedScope : _scope) ||
                command.isScoped &&
                    raw.manualScope == _scope &&
                    raw.results.isEmpty &&
                    (raw.disposition == 'rejected' ||
                        raw.disposition == 'not_found' ||
                        raw.disposition == 'unknown' ||
                        raw.disposition == 'cancelled' &&
                            raw.reasonCode == 'cancelled_before_admission')) &&
            const {
              'running',
              'completed',
              'cancelled',
              'rejected',
              'not_found',
              'unknown'
            }.contains(raw.disposition) &&
            RegExp(r'^[a-z_]{1,64}$').hasMatch(raw.reasonCode) &&
            raw.results.length <= 8 &&
            raw.dnsExchanges <= 4 &&
            raw.startedUnixNs >= Int64.ZERO &&
            raw.endedUnixNs >= Int64.ZERO,
        'receipt identity');
    if (preAdmission) {
      _check(
          raw.results.isEmpty &&
              !raw.nativeCallsPending &&
              raw.fixedDestinationIp.isEmpty &&
              raw.dnsExchanges == 0 &&
              raw.comparisonIdentitySha256.isEmpty &&
              !raw.hasRuleExplanation() &&
              raw.originalAdapter.isEmpty &&
              raw.ruleFingerprint.isEmpty &&
              raw.constraintClass.isEmpty &&
              raw.planIdentitySha256.isEmpty &&
              (raw.disposition == 'cancelled' ||
                  raw.startedUnixNs == Int64.ZERO &&
                      raw.endedUnixNs == Int64.ZERO),
          'pre-admission scoped receipt');
    }
    if (command.isScoped) {
      _check(raw.learningScopeIdentity.isEmpty, 'manual learning isolation');
      if (!preAdmission) {
        _check(
            raw.startedUnixNs > Int64.ZERO &&
                raw.disposition != 'not_found' &&
                raw.profileId == begin.profileId &&
                raw.hasTarget() &&
                raw.target == begin.target &&
                InternetAddress.tryParse(raw.fixedDestinationIp) != null &&
                !raw.fixedDestinationIp.contains('%') &&
                raw.dnsExchanges == 0,
            'admitted scoped source');
      }
    }
    final preCancel = raw.disposition == 'cancelled' &&
        raw.reasonCode == 'cancelled_before_admission';
    final unadmitted = preCancel ||
        const {'not_found', 'unknown', 'rejected'}.contains(raw.disposition) &&
            raw.startedUnixNs == Int64.ZERO &&
            raw.endedUnixNs == Int64.ZERO &&
            raw.results.isEmpty;
    final mode = command.verificationMode;
    _check(
        raw.hasVerificationMode()
            ? mode != null &&
                raw.verificationMode == mode.wireName &&
                !unadmitted &&
                raw.startedUnixNs > Int64.ZERO &&
                raw.comparisonIdentitySha256.isEmpty &&
                !raw.hasRuleExplanation()
            : mode == null || unadmitted,
        'receipt mode');
    _check(
        preCancel ||
            raw.disposition == 'not_found' ||
            raw.disposition == 'unknown' && raw.profileId.isEmpty ||
            raw.hasTarget() &&
                raw.target == begin.target &&
                raw.profileId == begin.profileId &&
                (command.isScoped
                    ? preAdmission &&
                            const {'rejected', 'unknown'}
                                .contains(raw.disposition) ||
                        InternetAddress.tryParse(raw.fixedDestinationIp) !=
                                null &&
                            !raw.fixedDestinationIp.contains('%') &&
                            raw.dnsExchanges == 0
                    : raw.fixedDestinationIp == begin.fixedDestinationIp),
        'receipt origin');
    _check(
        !raw.nativeCallsPending ||
            raw.disposition == 'running' && raw.reasonCode == 'cleanup_pending',
        'cleanup state');
    if (const {'completed', 'cancelled'}.contains(raw.disposition)) {
      _check(
          raw.startedUnixNs > Int64.ZERO &&
              raw.endedUnixNs >= raw.startedUnixNs,
          'terminal time');
    }
    if (raw.disposition == 'running') {
      _check(raw.endedUnixNs == Int64.ZERO, 'running time');
    }
    _check(raw.results.map((r) => r.path).toSet().length == raw.results.length,
        'duplicate path');
    _check(
        raw.comparisonIdentitySha256.isEmpty ||
            RegExp(r'^sha256:[0-9a-f]{64}$')
                    .hasMatch(raw.comparisonIdentitySha256) &&
                raw.disposition == 'completed' &&
                raw.reasonCode == 'checks_finished' &&
                !raw.nativeCallsPending &&
                raw.fixedDestinationIp.isNotEmpty &&
                raw.dnsExchanges == 0 &&
                raw.results.length == 2,
        'comparison reference');
    validateTargetRuleExplanation(raw);
    if (command.isScoped) {
      _check(
          raw.results.length <= 2 &&
              (raw.results.isEmpty ||
                  raw.results.every((r) => _reference(r.path)) &&
                      (raw.results.length < 2 ||
                          raw.results.last.path ==
                              begin.scopedSelectedCandidateReference)),
          'scoped result branches');
    }
    if (begin.useRulePaths) {
      _check(
          raw.results.length <= 2 &&
              (raw.results.isEmpty ||
                  raw.results.first.path == raw.originalAdapter &&
                      _hash.hasMatch(raw.planIdentitySha256)),
          'rule selection');
    }
    for (final row in raw.results) {
      _check(
          row.target == begin.target &&
              (command.isScoped ||
                  begin.useRulePaths ||
                  begin.candidateTags.contains(row.path)) &&
              row.path.isNotEmpty &&
              utf8.encode(row.path).length <= 512 &&
              (command.isScoped
                  ? row.actualAdapter.isNotEmpty &&
                      row.actualAdapter == row.actualAdapter.trim() &&
                      utf8.encode(row.actualAdapter).length <= 512 &&
                      !RegExp(r'[\x00-\x1f\x7f-\x9f]')
                          .hasMatch(row.actualAdapter)
                  : row.actualAdapter == row.path) &&
              row.actualChain.length <= (command.isScoped ? 8 : 16) &&
              row.actualChain
                  .every((v) => v.isNotEmpty && utf8.encode(v).length <= 512) &&
              row.elapsedMs >= Int64.ZERO &&
              row.readBytes >= 0 &&
              row.readBytes <= 131072 &&
              row.writtenBytes >= 0 &&
              row.writtenBytes <= 32768 &&
              row.bodyBytes >= 0 &&
              row.bodyBytes <= 65537 &&
              row.layers.isNotEmpty &&
              row.layers.length <= 4,
          'path result');
      if (command.isScoped) {
        final connected = row.layers.any(
            (l) => l.name == 'adapter' && l.outcome == 'returned_connection');
        _check(
            connected
                ? row.actualChain.isNotEmpty &&
                    row.actualChain.last == row.actualAdapter
                : row.actualChain.isEmpty,
            'scoped concrete chain');
      }
      if (mode != null) {
        _quicResult(begin, row, mode);
        continue;
      }
      _check(
          !row.hasNegotiatedAlpn() && !row.hasQuicHandshakeMs(), 'TCP proof');
      for (final layer in row.layers) {
        _check(
            const {'check', 'adapter', 'tls', 'http'}.contains(layer.name) &&
                const {'returned_connection', 'verified', 'unknown', 'failed'}
                    .contains(layer.outcome) &&
                (layer.outcome != 'returned_connection' ||
                    layer.name == 'adapter' && layer.failure.isEmpty) &&
                (layer.outcome != 'verified' ||
                    const {'tls', 'http'}.contains(layer.name) &&
                        layer.failure.isEmpty),
            'layer semantics');
      }
      final tls =
          row.layers.any((l) => l.name == 'tls' && l.outcome == 'verified');
      if (tls) {
        _check(
            _rawHash.hasMatch(row.certificateSha256) &&
                row.layers.any((l) =>
                    l.name == 'adapter' && l.outcome == 'returned_connection'),
            'TLS proof');
      }
      final http =
          row.layers.any((l) => l.name == 'http' && l.outcome == 'verified');
      _check(
          begin.hasHttpContract() ||
              row.httpContractId.isEmpty &&
                  row.httpStatus == 0 &&
                  row.layers.every((l) => l.name != 'http'),
          'HTTP consent');
      if (row.httpContractId.isNotEmpty) {
        _check(
            begin.hasHttpContract() &&
                row.httpContractId == _httpContractID(begin),
            'HTTP contract identity');
      }
      if (http) {
        _check(
            tls &&
                row.httpContractId == _httpContractID(begin) &&
                row.bodyComplete &&
                row.httpStatus == begin.httpContract.statusCode &&
                row.bodySha256 == begin.httpContract.bodySha256 &&
                row.bodyBytes <= begin.httpContract.bodyLimit,
            'HTTP proof');
      }
    }
    if (command.isScoped && raw.comparisonIdentitySha256.isNotEmpty) {
      final selected = raw.results.last;
      _check(
          raw.results.every((r) => r.contextValid) &&
              raw.results.first.path !=
                  begin.scopedSelectedCandidateReference &&
              selected.path == begin.scopedSelectedCandidateReference &&
              selected.layers
                  .any((l) => l.name == 'tls' && l.outcome == 'verified') &&
              (!begin.hasHttpContract() ||
                  selected.layers
                      .any((l) => l.name == 'http' && l.outcome == 'verified')),
          'scoped comparison proof');
    }
  }

  void _quicResult(pb.RuntimeTargetVerificationBegin begin,
      pb.RuntimeTargetVerificationResult row, TargetVerificationMode mode) {
    final layers =
        row.layers.takeWhile((layer) => layer.name != 'check').toList();
    final trailing = row.layers.skip(layers.length);
    final order = [
      'adapter',
      'quic_handshake',
      if (mode == TargetVerificationMode.http3) 'http3'
    ];
    const success = ['returned_packet_connection', 'verified', 'verified'];
    final failure = RegExp(r'^[a-z_]{1,64}$');
    _check(
        layers.length <= order.length &&
            trailing.length <= 1 &&
            trailing.every((layer) =>
                layer.name == 'check' &&
                layer.outcome == 'unknown' &&
                failure.hasMatch(layer.failure)),
        'QUIC layer order');
    for (var index = 0; index < layers.length; index++) {
      final layer = layers[index];
      _check(
          layer.name == order[index] &&
              (layer.outcome == success[index]
                  ? row.contextValid && layer.failure.isEmpty
                  : index == layers.length - 1 &&
                      const {'unknown', 'failed'}.contains(layer.outcome) &&
                      failure.hasMatch(layer.failure) &&
                      (layer.failure != 'udp_unsupported' ||
                          index == 0 && layer.outcome == 'failed')),
          'QUIC layer semantics');
    }
    _check(
        layers.firstOrNull?.outcome == 'returned_packet_connection' ||
            row.actualChain.isEmpty &&
                row.readBytes == 0 &&
                row.writtenBytes == 0,
        'UDP association proof');
    final verified = layers.length >= 2 && layers[1].outcome == 'verified';
    _check(
        row.hasNegotiatedAlpn() == verified &&
            row.hasQuicHandshakeMs() == verified &&
            (verified
                ? row.negotiatedAlpn == 'h3' &&
                    row.quicHandshakeMs > 0 &&
                    row.quicHandshakeMs <= 15000 &&
                    _rawHash.hasMatch(row.certificateSha256) &&
                    row.readBytes > 0 &&
                    row.writtenBytes > 0
                : row.certificateSha256.isEmpty),
        'QUIC handshake proof');
    if (layers.length < 3) {
      _check(
          row.httpContractId.isEmpty &&
              row.httpStatus == 0 &&
              row.bodyBytes == 0 &&
              !row.bodyComplete &&
              row.bodySha256.isEmpty,
          'HTTP/3 consent');
      return;
    }
    _check(
        row.httpContractId == _httpContractID(begin) &&
            row.httpStatus >= 0 &&
            row.httpStatus <= 599 &&
            (row.bodySha256.isEmpty || _rawHash.hasMatch(row.bodySha256)),
        'HTTP/3 contract identity');
    if (layers[2].outcome == 'verified') {
      _check(
          row.bodyComplete &&
              row.httpStatus == begin.httpContract.statusCode &&
              row.bodySha256 == begin.httpContract.bodySha256 &&
              row.bodyBytes <= begin.httpContract.bodyLimit,
          'HTTP/3 proof');
    }
  }

  // Exact native ContractID JSON field order and Go HTML escaping. The content
  // contract is bound to the target, method, path, expected body and byte limit.
  String _httpContractID(pb.RuntimeTargetVerificationBegin begin) {
    final target = begin.target, http = begin.httpContract;
    final json = jsonEncode({
      'Target': {
        'kind': target.kind,
        'value': target.value,
        'port': target.port,
        'protocol': target.protocol,
        'family': target.family
      },
      'Method': 'GET',
      'Contract': {
        'id': '',
        'path': http.path,
        'status_code': http.statusCode,
        'body_sha256': http.bodySha256,
        'body_limit': http.bodyLimit
      }
    })
        .replaceAll('&', r'\u0026')
        .replaceAll('<', r'\u003c')
        .replaceAll('>', r'\u003e')
        .replaceAll('\u2028', r'\u2028')
        .replaceAll('\u2029', r'\u2029');
    return sha256.convert(utf8.encode(json)).toString();
  }
}
