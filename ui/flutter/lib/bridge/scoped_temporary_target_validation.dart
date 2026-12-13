import 'dart:convert';

import 'package:fixnum/fixnum.dart';
import 'package:protobuf/protobuf.dart';

import 'control_v1_temporary_target_contract.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;

final _hash = RegExp(r'^sha256:[0-9a-f]{64}$');
final _grantId = RegExp(r'^egr1:[0-9a-f]{32}$');
final _recordId = RegExp(r'^ttr1:[0-9a-f]{32}$');
final _previewId = RegExp(r'^ttrp1:[0-9a-f]{32}$');
final _nativeId = RegExp(r'^rn1:[0-9a-f]{32}$');
const _dialOutcomes = {
  'failed',
  'cancelled',
  'deadline',
  'returned_connection',
  'returned_packet_connection'
};
const _active = pb.RuntimeTemporaryTargetRouteState
    .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE;
const _unavailable = pb.RuntimeTemporaryTargetExecutionState
    .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE;
const _installed = pb.RuntimeTemporaryTargetExecutionState
    .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE;
const _inactive = pb.RuntimeTemporaryTargetExecutionState
    .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE;

void _require(bool value, String field) {
  if (!value) throw FormatException('scoped temporary target: $field');
}

bool _text(String value, [int limit = 256]) {
  final encoded = utf8.encode(value);
  return value.isNotEmpty &&
      value == value.trim() &&
      encoded.length <= limit &&
      utf8.decode(encoded) == value &&
      !RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(value);
}

void _known(GeneratedMessage value) {
  _require(value.unknownFields.isEmpty, 'unknown_fields');
  for (final field in value.info_.fieldInfo.values) {
    final child = value.getFieldOrNull(field.tagNumber);
    if (child is GeneratedMessage) _known(child);
    if (child is Iterable) {
      for (final entry in child) {
        if (entry is GeneratedMessage) _known(entry);
      }
    }
  }
}

void validateScopedTemporaryTargetKnownFields(GeneratedMessage value) =>
    _known(value);

/// State generations and revisions retain the full unsigned protobuf value.
void validateScopedTemporaryTargetStateVersion(common.StateVersion value) {
  _require(
      RegExp(r'^s1:[0-9a-f]{32}$').hasMatch(value.lineage) &&
          value.generation != Int64.ZERO,
      'state_version');
  _known(value);
}

List<int>? _ipv4(String value) {
  final fields = value.split('.');
  if (fields.length != 4) return null;
  final bytes = <int>[];
  for (final field in fields) {
    if (!RegExp(r'^(0|[1-9][0-9]{0,2})$').hasMatch(field)) return null;
    final byte = int.parse(field);
    if (byte > 255) return null;
    bytes.add(byte);
  }
  return bytes;
}

List<int>? _ip(String value) {
  if (!_text(value, 64) || value.contains('%')) return null;
  if (!value.contains(':')) return _ipv4(value);
  var input = value;
  if (value.contains('.')) {
    final offset = value.lastIndexOf(':');
    final tail = _ipv4(value.substring(offset + 1));
    if (tail == null) return null;
    input = '${value.substring(0, offset + 1)}'
        '${((tail[0] << 8) | tail[1]).toRadixString(16)}:'
        '${((tail[2] << 8) | tail[3]).toRadixString(16)}';
  }
  final halves = input.split('::');
  if (halves.length > 2) return null;
  List<int>? groups(String half) {
    if (half.isEmpty) return <int>[];
    final fields = half.split(':');
    if (!fields.every((v) => RegExp(r'^[0-9a-fA-F]{1,4}$').hasMatch(v))) {
      return null;
    }
    return fields.map((v) => int.parse(v, radix: 16)).toList();
  }

  final left = groups(halves.first);
  final right = halves.length == 2 ? groups(halves.last) : <int>[];
  if (left == null || right == null) return null;
  final count = left.length + right.length;
  if (halves.length == 1 ? count != 8 : count >= 8) return null;
  final words = [...left, ...List.filled(8 - count, 0), ...right];
  return [
    for (final word in words) ...[word >> 8, word & 255]
  ];
}

bool _mapped(List<int> bytes) =>
    bytes.length == 16 &&
    bytes.take(10).every((v) => v == 0) &&
    bytes[10] == 255 &&
    bytes[11] == 255;

String _canonicalIp(List<int> bytes) {
  if (bytes.length == 4) return bytes.join('.');
  final words = [
    for (var i = 0; i < 16; i += 2) (bytes[i] << 8) | bytes[i + 1]
  ];
  var start = -1, length = 0;
  for (var i = 0; i < words.length;) {
    if (words[i] != 0) {
      i++;
      continue;
    }
    final first = i;
    while (i < words.length && words[i] == 0) {
      i++;
    }
    if (i - first > length && i - first >= 2) {
      start = first;
      length = i - first;
    }
  }
  final text = words.map((v) => v.toRadixString(16)).toList();
  if (start < 0) return text.join(':');
  return '${text.take(start).join(':')}::'
      '${text.skip(start + length).join(':')}';
}

bool _prefix(List<int> bytes, String prefix, int bits) {
  final network = _ip(prefix)!;
  if (bytes.length != network.length) return false;
  for (var i = 0; i < bytes.length && bits > 0; i++, bits -= 8) {
    final mask = bits >= 8 ? 255 : (255 << (8 - bits)) & 255;
    if ((bytes[i] & mask) != (network[i] & mask)) return false;
  }
  return true;
}

bool _public(List<int> bytes) =>
    !_mapped(bytes) &&
    !<(String, int)>[
      ('0.0.0.0', 8),
      ('10.0.0.0', 8),
      ('100.64.0.0', 10),
      ('127.0.0.0', 8),
      ('169.254.0.0', 16),
      ('172.16.0.0', 12),
      ('192.0.0.0', 24),
      ('192.0.2.0', 24),
      ('192.168.0.0', 16),
      ('198.18.0.0', 15),
      ('198.51.100.0', 24),
      ('203.0.113.0', 24),
      ('224.0.0.0', 4),
      ('240.0.0.0', 4),
      ('::', 128),
      ('::1', 128),
      ('fc00::', 7),
      ('fe80::', 10),
      ('ff00::', 8),
      ('2001:db8::', 32),
    ].any((range) => _prefix(bytes, range.$1, range.$2));

List<int> _address(String value, {bool public = false}) {
  final bytes = _ip(value);
  _require(
      bytes != null &&
          (!public || _public(bytes) && _canonicalIp(bytes) == value),
      'address');
  return _mapped(bytes!) ? bytes.sublist(12) : bytes;
}

/// Current scoped endpoints are canonical public literals or nonlocal domains.
/// This validation does not infer or repair an address, protocol or family.
void validateScopedTemporaryTargetIdentity(pb.RuntimeTargetIdentity value) {
  _require(
      _text(value.value, 253) &&
          value.port > 0 &&
          value.port <= 65535 &&
          {'tcp', 'udp'}.contains(value.protocol) &&
          {'any', 'ipv4', 'ipv6'}.contains(value.family),
      'target');
  if (value.kind == 'domain') {
    _require(
        _ip(value.value) == null &&
            value.value == value.value.toLowerCase() &&
            value.value.split('.').every((v) =>
                RegExp(r'^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$')
                    .hasMatch(v)) &&
            !{'localhost', 'local'}.contains(value.value) &&
            !value.value.endsWith('.localhost') &&
            !value.value.endsWith('.local'),
        'target.domain');
  } else {
    final bytes = _address(value.value, public: true);
    _require(
        value.kind == (bytes.length == 4 ? 'ipv4' : 'ipv6') &&
            value.family == value.kind,
        'target.literal');
  }
}

void _publication(pb.RuntimeEnhancementTargetCachePublication value) =>
    _require(
        _text(value.ownerEpoch, 128) &&
            _hash.hasMatch(value.artifactSha256) &&
            value.nativeEpoch != Int64.ZERO &&
            _text(value.ruleRevision) &&
            _text(value.proxyRevision),
        'publication');

void _candidate(pb.RuntimeTemporaryTargetScopedCandidate value) {
  _require(
      _text(value.candidateReference) &&
          {'direct', 'proxy'}.contains(value.direction) &&
          _text(value.rootName) &&
          _nativeId.hasMatch(value.rootRuntimeIdentity) &&
          _text(value.leafName) &&
          value.adapterChain.isNotEmpty &&
          value.adapterChain.length <= 8 &&
          value.adapterChain.every(_text) &&
          value.generations.length <= 8 &&
          value.generations.map((v) => v.objectIdentity).toSet().length ==
              value.generations.length,
      'candidate');
  for (final generation in value.generations) {
    _require(
        _text(generation.objectIdentity) &&
            _text(generation.childIdentity) &&
            generation.generation != Int64.ZERO,
        'candidate.generation');
  }
}

void _observation(
    String attempt,
    Int64 started,
    Int64 settled,
    String outcome,
    String original,
    String destination,
    bool fake,
    pb.RuntimeTargetIdentity target) {
  _require(
      _text(attempt) &&
          started > Int64.ZERO &&
          settled >= started &&
          _dialOutcomes.contains(outcome) &&
          (target.protocol != 'tcp' ||
              outcome != 'returned_packet_connection') &&
          (target.protocol != 'udp' || outcome != 'returned_connection') &&
          (target.kind == 'domain' || target.value == destination),
      'observation');
  final a = _address(original), b = _address(destination, public: true);
  final same = a.length == b.length &&
      [for (var i = 0; i < a.length; i++) a[i] == b[i]].every((v) => v);
  _require(fake ? !same : same, 'observation.mapping');
}

/// Detached provenance is validated as data; it cannot recreate a native actor.
/// For a record, [narrowed] retains exactly the branch selected at creation.
void validateScopedTemporaryTargetContext(
    pb.RuntimeTemporaryTargetScopedContext value, String profileId,
    {bool narrowed = false, Int64? atUnixMs}) {
  _known(value);
  // A completed fixed-address verification supplies separate provenance.
  // It never changes the original observation or DNS clocks, and a detached
  // context remains display data; only Core/Native can issue a new actor.
  final verified = value.verifiedAddresses.length == 1 &&
      value.hasSelectedCandidate() &&
      value.target.kind == 'domain' &&
      value.target.protocol == 'tcp';
  _require(
      value.schemaVersion == 1 &&
          value.hasGrant() &&
          value.hasTarget() &&
          value.hasPublication() &&
          value.hasObservation() &&
          [
            value.captureReference,
            value.observationReference,
            value.ruleSpace,
            value.originalAdapter,
            value.networkContextId,
            value.dnsContextId,
            value.originalCandidateReference,
            value.catalogCaptureId,
            value.enhancementCaptureId
          ].every(_text) &&
          value.hasActualRuleIndex() &&
          _hash.hasMatch(value.ruleFingerprint) &&
          value.issuedAtUnixMs > Int64.ZERO &&
          value.validUntilUnixMs > value.issuedAtUnixMs &&
          value.validUntilUnixMs - value.issuedAtUnixMs <= Int64(30000) &&
          value.originalObservedAtUnixMs > Int64.ZERO &&
          value.originalObservedAtUnixMs <= value.issuedAtUnixMs &&
          value.observationValidUntilUnixMs > value.originalObservedAtUnixMs &&
          value.observationValidUntilUnixMs - value.originalObservedAtUnixMs <=
              Int64(30000) &&
          (verified ||
              value.validUntilUnixMs <= value.observationValidUntilUnixMs) &&
          value.candidates.isNotEmpty &&
          value.candidates.length <= 81 &&
          value.candidates.map((v) => v.candidateReference).toSet().length ==
              value.candidates.length &&
          {'direct', 'proxy'}.contains(value.originalDirection),
      'context');
  validateScopedTemporaryTargetIdentity(value.target);
  _publication(value.publication);
  final grant = value.grant;
  _require(
      _text(profileId, 128) &&
          grant.profileId == profileId &&
          _grantId.hasMatch(grant.recordId) &&
          grant.recordRevision != Int64.ZERO &&
          [
            grant.profileContentSha256,
            grant.configurationRevision,
            grant.recordSha256,
            grant.collectionRevision,
            grant.slotRevision,
            grant.scopeSha256,
            grant.catalogIdentitySha256
          ].every(_hash.hasMatch) &&
          grant.hasPublication() &&
          grant.publication == value.publication &&
          grant.issuedAtUnixMs > Int64.ZERO &&
          grant.validUntilUnixMs > grant.issuedAtUnixMs &&
          grant.validUntilUnixMs - grant.issuedAtUnixMs <= Int64(30000) &&
          grant.issuedAtUnixMs <= value.issuedAtUnixMs &&
          value.validUntilUnixMs <= grant.validUntilUnixMs,
      'grant');
  value.candidates.forEach(_candidate);
  if (!narrowed) {
    _require(
        value.candidates.any((v) =>
            v.candidateReference == value.originalCandidateReference &&
            v.direction == value.originalDirection &&
            v.rootName == value.originalAdapter),
        'context.original_candidate');
  }
  if (value.hasSelectedCandidate()) {
    _candidate(value.selectedCandidate);
    _require(value.candidates.any((v) => v == value.selectedCandidate),
        'context.selected_candidate');
  }
  if (narrowed) {
    _require(value.candidates.length == 1 && value.hasSelectedCandidate(),
        'context.narrowed');
  }
  _require(
      {'explicit', 'dns', 'fake_ip', 'sniffed', 'destination_ip', 'hosts'}
              .contains(value.hostSource) &&
          {'observed', 'corroborated', 'current_mapping'}
              .contains(value.hostConfidence) &&
          value.dnsValidUntilUnixMs >= Int64.ZERO,
      'context.host');
  if (value.target.kind == 'domain') {
    _require(value.hostSource != 'destination_ip', 'context.domain_source');
    if (value.hostSource == 'fake_ip') {
      _require(
          value.hostConfidence == 'current_mapping' &&
              value.dnsValidUntilUnixMs == Int64.ZERO,
          'context.fake_ip');
    }
    if (value.hostSource == 'dns' || value.dnsValidUntilUnixMs > Int64.ZERO) {
      _require(
          (verified || value.dnsValidUntilUnixMs >= value.validUntilUnixMs) &&
              value.hostConfidence != 'current_mapping',
          'context.dns_deadline');
    }
  } else {
    _require(
        value.hostSource == 'destination_ip' &&
            value.hostConfidence == 'observed' &&
            value.dnsValidUntilUnixMs == Int64.ZERO,
        'context.literal_source');
  }
  final o = value.observation;
  _observation(
      o.attemptReference,
      o.startedAtUnixMs,
      o.settledAtUnixMs,
      o.dialOutcome,
      o.originalDestinationIp,
      o.destinationIp,
      o.destinationIsFakeIp,
      value.target);
  _require(
      o.settledAtUnixMs >= value.originalObservedAtUnixMs &&
          o.settledAtUnixMs < value.observationValidUntilUnixMs &&
          o.settledAtUnixMs < value.validUntilUnixMs,
      'context.source_window');
  _require(
      value.verifiedAddresses.length <= (narrowed ? 1 : 8) &&
          (value.verifiedAddresses.isEmpty ||
              value.target.kind == 'domain' &&
                  value.target.protocol == 'tcp' &&
                  value.hasSelectedCandidate()),
      'context.verified_scope');
  String? previous;
  for (final address in value.verifiedAddresses) {
    _address(address.address, public: true);
    _require(
        (previous == null || previous.compareTo(address.address) < 0) &&
            address.address == o.destinationIp &&
            _hash.hasMatch(address.verificationIdentitySha256) &&
            address.verifiedAtUnixMs >= o.settledAtUnixMs &&
            address.verifiedAtUnixMs < value.observationValidUntilUnixMs &&
            (value.dnsValidUntilUnixMs == Int64.ZERO ||
                address.verifiedAtUnixMs < value.dnsValidUntilUnixMs) &&
            address.validUntilUnixMs > address.verifiedAtUnixMs &&
            address.validUntilUnixMs - address.verifiedAtUnixMs <=
                Int64(120000) &&
            value.validUntilUnixMs <= address.validUntilUnixMs &&
            (value.validUntilUnixMs <= value.observationValidUntilUnixMs &&
                    (value.dnsValidUntilUnixMs == Int64.ZERO ||
                        value.validUntilUnixMs <= value.dnsValidUntilUnixMs) ||
                verified && value.issuedAtUnixMs >= address.verifiedAtUnixMs),
        'context.verified_address');
    previous = address.address;
  }
  if (atUnixMs != null) {
    _require(scopedTemporaryTargetContextIsCurrentAt(value, atUnixMs),
        'context.expired');
  }
}

bool scopedTemporaryTargetContextIsCurrentAt(
        pb.RuntimeTemporaryTargetScopedContext value, Int64 at) =>
    at >= value.issuedAtUnixMs &&
    at < value.validUntilUnixMs &&
    at >= value.observation.settledAtUnixMs &&
    (value.verifiedAddresses.isNotEmpty ||
        at < value.observationValidUntilUnixMs &&
            at - value.observation.settledAtUnixMs < Int64(30000)) &&
    value.verifiedAddresses
        .every((v) => at >= v.verifiedAtUnixMs && at < v.validUntilUnixMs);

void validateScopedTemporaryTargetPreviewRequest(
    pb.PreviewRuntimeTemporaryTargetRouteRequest value) {
  _known(value);
  _require(
      (value.hasScoped() ||
              value.comparisonReference.isNotEmpty &&
                  value.selectedCandidateReference.isNotEmpty) &&
          !value.hasObservation() &&
          !value.hasSelectedPath() &&
          value.verifiedComparisonIdentitySha256.isEmpty &&
          _text(value.profileId, 128) &&
          _hash.hasMatch(value.expectedConfigurationRevision) &&
          _hash.hasMatch(value.expectedSlotRevision) &&
          {0, 300, 900, 1800}.contains(value.durationSeconds) &&
          (value.selectedCandidateReference.isEmpty ||
              _text(value.selectedCandidateReference)) &&
          (value.comparisonReference.isEmpty ||
              _text(value.comparisonReference) &&
                  value.selectedCandidateReference.isNotEmpty),
      'preview.request');
  if (!value.hasScoped()) return;
  final ref = value.scoped;
  _require(
      ref.hasExpectedStateVersion() &&
          ref.hasTarget() &&
          _hash.hasMatch(ref.catalogIdentitySha256) &&
          _text(ref.observationReference) &&
          _grantId.hasMatch(ref.grantRecordId) &&
          ref.grantRecordRevision != Int64.ZERO &&
          _hash.hasMatch(ref.grantRecordSha256) &&
          _hash.hasMatch(ref.grantSlotRevision),
      'preview.reference');
  validateScopedTemporaryTargetStateVersion(ref.expectedStateVersion);
  validateScopedTemporaryTargetIdentity(ref.target);
}

void validateScopedTemporaryTargetPreview(
    pb.PreviewRuntimeTemporaryTargetRouteRequest request,
    pb.PreviewRuntimeTemporaryTargetRouteResponse value,
    {Int64? completedAtUnixMs}) {
  validateScopedTemporaryTargetPreviewRequest(request);
  _known(value);
  _require(
      value.hasScoped() &&
          !value.hasAuthority() &&
          !value.hasMatchScope() &&
          !value.hasSelectedPath() &&
          value.candidates.isEmpty &&
          value.profileId == request.profileId &&
          value.hasSourceStateVersion() &&
          (!request.hasScoped() ||
              value.sourceStateVersion.lineage ==
                      request.scoped.expectedStateVersion.lineage &&
                  (request.comparisonReference.isNotEmpty &&
                          temporaryTargetRevisionCovers(
                              value.sourceStateVersion.generation,
                              request.scoped.expectedStateVersion.generation) ||
                      value.sourceStateVersion ==
                          request.scoped.expectedStateVersion)) &&
          value.slotRevision == request.expectedSlotRevision &&
          value.appliesToNewConnections &&
          value.durationSeconds ==
              (request.durationSeconds == 0 ? 900 : request.durationSeconds),
      'preview.response');
  validateScopedTemporaryTargetStateVersion(value.sourceStateVersion);
  final source = value.scoped;
  validateScopedTemporaryTargetContext(source, request.profileId,
      atUnixMs: completedAtUnixMs);
  final grant = source.grant, ref = request.scoped;
  _require(
      (!request.hasScoped() ||
              source.target == ref.target &&
                  source.observationReference == ref.observationReference &&
                  grant.recordId == ref.grantRecordId &&
                  grant.recordRevision == ref.grantRecordRevision &&
                  grant.recordSha256 == ref.grantRecordSha256 &&
                  grant.slotRevision == ref.grantSlotRevision &&
                  grant.catalogIdentitySha256 == ref.catalogIdentitySha256) &&
          grant.configurationRevision ==
              request.expectedConfigurationRevision &&
          source.hasSelectedCandidate() ==
              request.selectedCandidateReference.isNotEmpty &&
          source.verifiedAddresses.isNotEmpty ==
              request.comparisonReference.isNotEmpty,
      'preview.correlation');
  if (source.hasSelectedCandidate()) {
    _require(
        source.selectedCandidate.candidateReference ==
                request.selectedCandidateReference &&
            _previewId.hasMatch(value.previewId) &&
            _hash.hasMatch(value.previewSha256) &&
            value.previewValidUntilUnixMs > source.issuedAtUnixMs &&
            value.previewValidUntilUnixMs <= source.validUntilUnixMs &&
            (completedAtUnixMs == null ||
                value.previewValidUntilUnixMs > completedAtUnixMs &&
                    value.previewValidUntilUnixMs - completedAtUnixMs <=
                        Int64(30000)),
        'preview.lease');
  } else {
    _require(
        value.previewId.isEmpty &&
            value.previewSha256.isEmpty &&
            value.previewValidUntilUnixMs == Int64.ZERO,
        'preview.candidates_only');
  }
  _require(
      value.replacesRecordId.isEmpty
          ? value.replacesRecordRevision == Int64.ZERO
          : _recordId.hasMatch(value.replacesRecordId) &&
              value.replacesRecordRevision != Int64.ZERO,
      'preview.replacement');
}

void validateScopedTemporaryTargetExecution(
    pb.RuntimeTemporaryTargetRouteExecutionStatus value,
    pb.RuntimeTemporaryTargetRouteRecord? record,
    Int64 at,
    Int64 epoch) {
  _known(value);
  _require(
      {
            _unavailable,
            _installed,
            _inactive,
            pb.RuntimeTemporaryTargetExecutionState
                .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL
          }.contains(value.state) &&
          _text(value.reasonCode, 128) &&
          value.observedAtUnixMs >= at &&
          value.observedAtUnixMs - at <= Int64(5000) &&
          value.snapshotSha256.isEmpty &&
          value.snapshotGeneration == Int64.ZERO &&
          value.collectionIdentitySha256.isEmpty &&
          value.executionIdentitySha256.isEmpty,
      'execution');
  if (value.state == _unavailable) {
    _require(
        value.installationReference.isEmpty &&
            value.temporaryRoutesEpoch == Int64.ZERO &&
            value.recordId.isEmpty &&
            value.recordRevision == Int64.ZERO &&
            value.recordIdentitySha256.isEmpty &&
            value.ownerEpoch.isEmpty,
        'execution.unavailable');
    return;
  }
  _require(
      _text(value.installationReference) &&
          value.temporaryRoutesEpoch != Int64.ZERO &&
          temporaryTargetRevisionCovers(epoch, value.temporaryRoutesEpoch) &&
          _text(value.ownerEpoch, 128),
      'execution.holder');
  if (record == null) {
    _require(
        value.state != _installed &&
            value.recordId.isEmpty &&
            value.recordRevision == Int64.ZERO &&
            value.recordIdentitySha256.isEmpty &&
            (value.state != _inactive || value.temporaryRoutesEpoch == epoch),
        'execution.empty');
  } else {
    final original = record.scoped;
    _require(
        value.recordId == original.recordId &&
            value.recordRevision == original.revision &&
            value.recordIdentitySha256 == original.identitySha256 &&
            value.ownerEpoch == original.source.publication.ownerEpoch,
        'execution.record');
    if (value.state == _installed) {
      _require(
          record.state == _active &&
              temporaryTargetRevisionCovers(
                  value.temporaryRoutesEpoch, original.revision) &&
              value.observedAtUnixMs < record.expiresAtUnixMs,
          'execution.active');
    }
    if (value.state == _inactive) {
      _require(
          record.state != _active &&
              temporaryTargetRevisionCovers(
                  value.temporaryRoutesEpoch, record.recordRevision),
          'execution.inactive');
    }
  }
}

void validateScopedTemporaryTargetRecord(
    pb.RuntimeTemporaryTargetRouteRecord value,
    String profileId,
    Int64 epoch,
    Int64 at) {
  _known(value);
  _require(
      value.hasScoped() &&
          !value.hasAuthority() &&
          !value.hasMatchScope() &&
          !value.hasSelectedPath() &&
          !value.hasSourceObservation() &&
          value.recentUses.isEmpty &&
          value.scopedRecentUses.length <= 8 &&
          _recordId.hasMatch(value.recordId) &&
          value.recordRevision != Int64.ZERO &&
          temporaryTargetRevisionCovers(epoch, value.recordRevision) &&
          _hash.hasMatch(value.recordSha256) &&
          _hash.hasMatch(value.slotRevision) &&
          value.hasExecutionStatus() &&
          {
            _active,
            pb.RuntimeTemporaryTargetRouteState
                .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED,
            pb.RuntimeTemporaryTargetRouteState
                .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_EXPIRED,
            pb.RuntimeTemporaryTargetRouteState
                .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_INVALIDATED
          }.contains(value.state) &&
          _text(value.reasonCode, 128) &&
          value.mode == 'exclusive_path' &&
          value.createdAtUnixMs > Int64.ZERO &&
          value.createdAtUnixMs <= at &&
          value.expiresAtUnixMs > value.createdAtUnixMs &&
          {Int64(300000), Int64(900000), Int64(1800000)}
              .contains(value.expiresAtUnixMs - value.createdAtUnixMs) &&
          (value.state != _active || at < value.expiresAtUnixMs),
      'record');
  final original = value.scoped;
  _require(
      original.schemaVersion == 1 &&
          original.recordId == value.recordId &&
          original.profileId == profileId &&
          original.identitySha256 == value.recordSha256 &&
          original.revision != Int64.ZERO &&
          temporaryTargetRevisionCovers(
              value.recordRevision, original.revision) &&
          (value.state == _active
              ? original.revision == value.recordRevision
              : original.revision != value.recordRevision) &&
          original.createdAtUnixMs == value.createdAtUnixMs &&
          original.expiresAtUnixMs == value.expiresAtUnixMs &&
          original.hasSource(),
      'record.original');
  validateScopedTemporaryTargetContext(original.source, profileId,
      narrowed: true, atUnixMs: original.createdAtUnixMs);
  final source = original.source, selected = source.selectedCandidate;
  _require(
      value.scopedRecentUses.map((v) => v.attemptReference).toSet().length ==
          value.scopedRecentUses.length,
      'record.duplicate_use');
  for (final use in value.scopedRecentUses) {
    _require(
        use.schemaVersion == 1 &&
            use.recordId == original.recordId &&
            use.recordRevision == original.revision &&
            use.recordSha256 == original.identitySha256 &&
            use.candidateReference == selected.candidateReference &&
            use.adapterChain.length == selected.adapterChain.length &&
            [
              for (var i = 0; i < use.adapterChain.length; i++)
                use.adapterChain[i] == selected.adapterChain[i]
            ].every((v) => v) &&
            use.startedAtUnixMs >= original.createdAtUnixMs &&
            use.startedAtUnixMs < original.expiresAtUnixMs &&
            use.settledAtUnixMs <= at,
        'record.use');
    _observation(
        use.attemptReference,
        use.startedAtUnixMs,
        use.settledAtUnixMs,
        use.dialOutcome,
        use.originalDestinationIp,
        use.destinationIp,
        use.destinationIsFakeIp,
        source.target);
    // Byte counters are uint64 protobuf values, including values above 2^63.
    // They retain their bits and are never coerced through signed toInt().
  }
  validateScopedTemporaryTargetExecution(
      value.executionStatus, value, at, epoch);
}
