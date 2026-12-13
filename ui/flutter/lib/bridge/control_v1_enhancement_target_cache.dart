import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';

import 'control_v1_adapters.dart';
import 'control_v1_daily_use.dart';
import 'control_v1_errors.dart';
import 'control_v1_go_json.dart';
import 'control_v1_target_evidence.dart'
    show controlV1TargetAddress, controlV1TargetAddressView;
import 'models.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'target_evidence_models.dart';
import 'scoped_target_transfer_models.dart';

abstract interface class EnhancementTargetCacheClientProvider {
  EnhancementTargetCacheClientPort? get enhancementTargetCache;
}

abstract interface class EnhancementTargetCacheClientPort {
  Future<EnhancementTargetCachePage> read(String profileId,
      {TargetIdentityView? target,
      int? limit,
      CoreStateVersionView? minimumStateVersion});
  Future<EnhancementTargetCachePage> next(EnhancementTargetCachePage page);
  PreparedEnhancementTargetCacheMutation prepare(pb.ExecuteRequest command);
  Future<pb.RuntimeEnhancementTargetCacheMutationResponse> sendPrepared(
      PreparedEnhancementTargetCacheMutation command,
      {required Future<void> Function() persistBeforeSend});
  Future<pb.QueryMutationResponse> query(
      PreparedEnhancementTargetCacheMutation command);
}

abstract interface class EnhancementTargetCacheAddressClientPort {
  Future<EnhancementTargetCachePage> listAddress(
      String profileId, TargetAddressFilterView address,
      {CoreStateVersionView? minimumStateVersion});
}

void _require(bool valid) {
  if (!valid) {
    throw const NetPilotControlV1Exception(
        'scoped target cache command or response is incomplete or miscorrelated');
  }
}

bool _text(String value, int limit) =>
    value.isNotEmpty &&
    value == value.trim() &&
    utf8.encode(value).length <= limit &&
    !RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(value);
bool enhancementCacheHash(String value) =>
    RegExp(r'^sha256:[0-9a-f]{64}$').hasMatch(value);
bool _validHistoryTime(Int64 value) =>
    value >= Int64.ZERO && value <= Int64(8640000000000000);

const enhancementCacheSnapshotTtlMs = 120000;
bool enhancementCacheSnapshotId(String value) =>
    RegExp(r'^recps1_[A-Za-z0-9_-]{32}$').hasMatch(value);
bool enhancementCachePageToken(String value) =>
    RegExp(r'^recpc1_[A-Za-z0-9_-]{32}$').hasMatch(value);

/// An endpoint, not a rule suffix, URL or display name. No guessed port,
/// protocol or address family is supplied during recovery or clearing.
pb.RuntimeTargetIdentity enhancementCacheTarget(TargetIdentityView value) {
  _require(_text(value.value, 253) &&
      value.port > 0 &&
      value.port <= 65535 &&
      {'tcp', 'udp'}.contains(value.protocol) &&
      {'any', 'ipv4', 'ipv6'}.contains(value.family));
  final address = InternetAddress.tryParse(value.value);
  if (value.kind == 'domain') {
    _require(address == null &&
        value.value == value.value.toLowerCase() &&
        !value.value.endsWith('.') &&
        value.value.split('.').every((v) =>
            RegExp(r'^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$').hasMatch(v)));
  } else {
    _require(address != null &&
        address.address == value.value &&
        !value.value.contains('%') &&
        (value.kind == 'ipv4'
            ? address.type == InternetAddressType.IPv4 && value.family == 'ipv4'
            : value.kind == 'ipv6' &&
                address.type == InternetAddressType.IPv6 &&
                value.family == 'ipv6'));
  }
  return pb.RuntimeTargetIdentity(
      kind: value.kind,
      value: value.value,
      port: value.port,
      protocol: value.protocol,
      family: value.family);
}

TargetIdentityView enhancementCacheTargetView(pb.RuntimeTargetIdentity value) {
  final result = TargetIdentityView(
      kind: value.kind,
      value: value.value,
      port: value.port,
      protocol: value.protocol,
      family: value.family);
  enhancementCacheTarget(result);
  return result;
}

/// A captured diagnostic value, never a native actor or permission to dial.
/// Optional facets retain absence; public conditions cannot mint eligibility.
class ScopedProxySetupPriorView {
  ScopedProxySetupPriorView._(pb.RuntimeEnhancementProxySetupPrior value)
      : facts = value.deepCopy()..freeze();

  final pb.RuntimeEnhancementProxySetupPrior facts;
  bool? get sourceCurrent =>
      facts.hasSourceCurrent() ? facts.sourceCurrent : null;
  bool? get permissionCurrent =>
      facts.hasPermissionCurrent() ? facts.permissionCurrent : null;
  bool? get eligibleForRank =>
      facts.hasEligibleForRank() ? facts.eligibleForRank : null;
}

/// Captured dial-to-first-down waiting, including client scheduling/consumption.
/// Separate from proxy command ACK, network RTT and target success/permission.
class ScopedResponseStartPriorView {
  ScopedResponseStartPriorView._(pb.RuntimeEnhancementResponseStartPrior value)
      : facts = value.deepCopy()..freeze();

  final pb.RuntimeEnhancementResponseStartPrior facts;
  bool? get sourceCurrent =>
      facts.hasSourceCurrent() ? facts.sourceCurrent : null;
  bool? get permissionCurrent =>
      facts.hasPermissionCurrent() ? facts.permissionCurrent : null;
  bool? get eligibleForRank =>
      facts.hasEligibleForRank() ? facts.eligibleForRank : null;
}

/// Frozen diagnostics from a scoped UDP attempt.
class ScopedDatagramAttemptView {
  ScopedDatagramAttemptView._(pb.RuntimeEnhancementDatagramAttempt value)
      : facts = value.deepCopy()..freeze();
  final pb.RuntimeEnhancementDatagramAttempt facts;
  bool get setupFailed => facts.stage == 'adapter_error';
  bool get quicInitialTimedOut => facts.stage == 'quic_initial_timeout';
  bool get matchedReply => facts.stage == 'matched_bidirectional';
  int get firstReplyElapsedMs => facts.firstReplyElapsedMs;
  String get quicInitialState => facts.quicInitialState;
  bool get quicInitialFallbackUsed => facts.quicInitialFallbackUsed;
  int get quicInitialAttemptCount => facts.quicInitialAttemptCount;
}

// Match the Core's netip global-unicast/nonprivate test, not a new routing
// policy. Reserved ranges remain diagnostic numeric peers, never permission.
bool _datagramPeerPublicAddress(InternetAddress address) {
  var bytes = address.rawAddress;
  if (bytes.length == 16 &&
      bytes.take(10).every((v) => v == 0) &&
      bytes[10] == 255 &&
      bytes[11] == 255) {
    bytes = bytes.sublist(12);
  }
  if (bytes.length == 4) {
    return bytes.any((v) => v != 0) &&
        !bytes.every((v) => v == 255) &&
        bytes[0] != 127 &&
        !(bytes[0] >= 224 && bytes[0] <= 239) &&
        !(bytes[0] == 169 && bytes[1] == 254) &&
        bytes[0] != 10 &&
        !(bytes[0] == 172 && bytes[1] >= 16 && bytes[1] <= 31) &&
        !(bytes[0] == 192 && bytes[1] == 168);
  }
  return bytes.any((v) => v != 0) &&
      !address.isLoopback &&
      bytes[0] != 255 &&
      (bytes[0] & 254) != 252 &&
      !(bytes[0] == 254 && (bytes[1] & 192) == 128);
}

void validateScopedTLSHelloRace(
    pb.RuntimeEnhancementTargetCacheEntry entry, Int64 capturedAt) {
  if (!entry.hasLastTlsHelloRace()) return;
  final r = entry.lastTlsHelloRace;
  _require(entry.target.protocol == 'tcp' &&
      _text(r.primaryCandidateIdentity, 256) &&
      _text(r.secondaryCandidateIdentity, 256) &&
      r.primaryCandidateIdentity != r.secondaryCandidateIdentity &&
      {r.primaryCandidateIdentity, r.secondaryCandidateIdentity}
          .contains(r.winnerCandidateIdentity) &&
      _text(r.winnerAttemptId, 256) &&
      r.clientHelloToServerHelloUs > Int64.ZERO &&
      r.clientHelloToServerHelloUs <= Int64(6000000) &&
      r.observedAtUnixMs > Int64.ZERO &&
      r.observedAtUnixMs <= capturedAt);
}

List<ScopedDatagramAttemptView> validateScopedDatagramAttempts(
    pb.RuntimeEnhancementTargetCacheEntry entry,
    {required int snapshotUnixMs}) {
  if (entry.target.protocol == 'udp' && entry.hasTransfer()) {
    validateScopedTransfer(entry.transfer, protocol: entry.target.protocol);
  }

  _require({0, 16}.contains(entry.datagramAttemptLimit) &&
      entry.datagramAttempts.length <= 16 &&
      entry.datagramAttempts.map((v) => v.attemptId).toSet().length ==
          entry.datagramAttempts.length &&
      (!entry.datagramAttemptsTruncated ||
          entry.datagramAttemptLimit == 16 && entry.target.protocol == 'udp'));
  if (entry.datagramAttempts.isEmpty) return const [];
  _require(entry.datagramAttemptLimit == 16 &&
      entry.hasTarget() &&
      entry.target.protocol == 'udp' &&
      entry.setupPriors.isEmpty &&
      entry.responseStartPriors.isEmpty &&
      snapshotUnixMs > 0 &&
      _validHistoryTime(Int64(snapshotUnixMs)));
  final target = enhancementCacheTargetView(entry.target);
  final result = <ScopedDatagramAttemptView>[];
  for (final fact in entry.datagramAttempts) {
    final setupFailed = fact.stage == 'adapter_error';
    final timedOut = fact.stage == 'quic_initial_timeout';
    final quicVersion = const {'quic_v1_initial', 'quic_v2_initial'}
        .contains(fact.quicInitialState);
    final attemptCount = fact.quicInitialAttemptCount;
    final paths = entry.paths
        .where((p) =>
            p.identityKind == 'scoped_branch' &&
            p.candidateIdentity == fact.candidateIdentity)
        .toList();
    _require(fact.identityKind == 'scoped_branch' &&
        (setupFailed || timedOut || fact.stage == 'matched_bidirectional') &&
        _text(fact.attemptId, 256) &&
        _text(fact.candidateIdentity, 512) &&
        paths.any((p) =>
            p.level == (setupFailed || timedOut ? 'dial' : 'bidirectional')) &&
        paths
                .map((p) =>
                    '${p.path.type}\u0000${p.path.name}\u0000${p.path.graphGeneration.toStringUnsigned()}')
                .toSet()
                .length ==
            1 &&
        fact.startedAtUnixMs > Int64.ZERO &&
        fact.observedAtUnixMs >= fact.startedAtUnixMs &&
        fact.observedAtUnixMs <= Int64(snapshotUnixMs) &&
        fact.validUntilUnixMs > Int64(snapshotUnixMs) &&
        _validHistoryTime(fact.startedAtUnixMs) &&
        _validHistoryTime(fact.observedAtUnixMs) &&
        _validHistoryTime(fact.validUntilUnixMs) &&
        fact.adapterChain.length <= 8 &&
        fact.adapterChain.every((v) => _text(v, 256)) &&
        attemptCount >= 0 &&
        attemptCount <= 3 &&
        (!fact.quicInitialFallbackUsed || quicVersion && attemptCount >= 2));
    if (setupFailed) {
      _require(fact.peerIp.isEmpty &&
          fact.peerPort == 0 &&
          fact.sentBytes == Int64.ZERO &&
          fact.receivedBytes == Int64.ZERO &&
          fact.firstReplyElapsedMs == 0 &&
          fact.quicInitialState.isEmpty &&
          attemptCount == 0 &&
          fact.adapterChain.isEmpty);
    } else {
      final peer = InternetAddress.tryParse(fact.peerIp);
      _require(peer != null &&
          peer.address == fact.peerIp &&
          !fact.peerIp.contains('%') &&
          _datagramPeerPublicAddress(peer) &&
          fact.peerPort == target.port &&
          (target.family == 'any' ||
              target.family == 'ipv4' &&
                  peer.type == InternetAddressType.IPv4 ||
              target.family == 'ipv6' &&
                  peer.type == InternetAddressType.IPv6) &&
          (target.kind == 'domain' || fact.peerIp == target.value) &&
          fact.sentBytes != Int64.ZERO);
      if (timedOut) {
        _require(fact.receivedBytes == Int64.ZERO &&
            fact.firstReplyElapsedMs == 0 &&
            quicVersion &&
            (attemptCount == 1 || attemptCount == 2) &&
            fact.adapterChain.isNotEmpty);
      } else {
        _require(fact.receivedBytes != Int64.ZERO &&
            fact.firstReplyElapsedMs >= 0 &&
            fact.firstReplyElapsedMs <= 120000 &&
            (quicVersion ||
                const {'', 'non_quic'}.contains(fact.quicInitialState)));
      }
    }
    result.add(ScopedDatagramAttemptView._(fact));
  }
  return List.unmodifiable(result);
}

List<ScopedResponseStartPriorView> validateScopedResponseStartPriors(
    pb.RuntimeEnhancementTargetCacheEntry entry,
    {required int snapshotUnixMs}) {
  _require(entry.responseStartPriors.length <= 16 &&
      entry.responseStartPriors
              .map((p) => p.candidateIdentity)
              .toSet()
              .length <=
          8 &&
      entry.responseStartPriors
              .map((p) => (p.candidateIdentity, p.measurementKind))
              .toSet()
              .length ==
          entry.responseStartPriors.length);
  if (entry.responseStartPriors.isEmpty) return const [];
  _require(entry.hasTarget() &&
      enhancementCacheTargetView(entry.target).protocol == 'tcp' &&
      snapshotUnixMs > 0 &&
      _validHistoryTime(Int64(snapshotUnixMs)));
  final result = <ScopedResponseStartPriorView>[];
  for (final prior in entry.responseStartPriors) {
    final paths = entry.paths.where((p) =>
        p.identityKind == 'scoped_branch' &&
        p.candidateIdentity == prior.candidateIdentity &&
        p.hasPath() &&
        {'direct', 'proxy_group', 'node'}.contains(p.path.type));
    _require(prior.identityKind == 'scoped_branch' &&
        _text(prior.candidateIdentity, 512) &&
        (prior.measurementKind == 'dial_to_first_down' ||
            prior.measurementKind == 'short_exchange_waiting' &&
                prior.waitingP50Ms <= 30000) &&
        paths.isNotEmpty &&
        paths.every((p) =>
            p.path == paths.first.path &&
            p.path.graphGeneration != Int64.ZERO &&
            (p.path.type == 'direct'
                ? p.path.name.isEmpty
                : _text(p.path.name, 1024))) &&
        prior.sampleCount >= 1 &&
        prior.sampleCount <= 16 &&
        prior.waitingP50Ms >= 1 &&
        prior.waitingP50Ms <= 120000 &&
        prior.firstObservedUnixMs > Int64.ZERO &&
        _validHistoryTime(prior.firstObservedUnixMs) &&
        _validHistoryTime(prior.lastObservedUnixMs) &&
        _validHistoryTime(prior.validUntilUnixMs) &&
        prior.firstObservedUnixMs <= prior.lastObservedUnixMs &&
        prior.lastObservedUnixMs <= Int64(snapshotUnixMs) &&
        prior.lastObservedUnixMs < prior.validUntilUnixMs &&
        {'observed_only', 'waiting_prior_current', 'historical'}
            .contains(prior.state));
    final view = ScopedResponseStartPriorView._(prior);
    final available = paths.any((p) =>
        p.level == 'bidirectional' &&
        p.hasSummary() &&
        p.summary.state == 'available' &&
        p.summary.successCount >= 3 &&
        p.summary.validUntilUnixMs > Int64(snapshotUnixMs) &&
        p.summary.cooldownUntilUnixMs <= Int64(snapshotUnixMs));
    final retired = prior.validUntilUnixMs <= Int64(snapshotUnixMs) ||
        view.sourceCurrent == false ||
        view.permissionCurrent == false;
    if (retired) {
      _require(prior.state == 'historical' && view.eligibleForRank == false);
    } else if (prior.state == 'waiting_prior_current') {
      _require(view.eligibleForRank == true &&
          view.sourceCurrent == true &&
          view.permissionCurrent == true &&
          prior.sampleCount >= 3 &&
          available);
    } else {
      _require(prior.state == 'observed_only');
      if (prior.sampleCount < 3 || !available) {
        _require(view.eligibleForRank == false);
      } else if (view.sourceCurrent == null || view.permissionCurrent == null) {
        _require(view.eligibleForRank == null);
      } else {
        // Public prerequisites cannot confer the private Core eligibility.
        _require(view.eligibleForRank == false);
      }
    }
    if (entry.hasTransfer() && entry.transfer.hasCurrent()) {
      final current = entry.transfer.current;
      // Sample-chain loss can only narrow the overall source. Grant permission
      // remains the same exact entry; neither unknown nor true can broaden it.
      _require((view.sourceCurrent == false ||
              prior.hasSourceCurrent() == current.hasSourceCurrent() &&
                  (!prior.hasSourceCurrent() ||
                      prior.sourceCurrent == current.sourceCurrent)) &&
          prior.hasPermissionCurrent() == current.hasPermissionCurrent() &&
          (!prior.hasPermissionCurrent() ||
              prior.permissionCurrent == current.permissionCurrent));
    }
    result.add(view);
  }
  return List.unmodifiable(result);
}

bool _setupPriorPublicAddress(InternetAddress address) {
  var bytes = address.rawAddress;
  if (bytes.length == 16 &&
      bytes.take(10).every((b) => b == 0) &&
      bytes[10] == 255 &&
      bytes[11] == 255) {
    bytes = bytes.sublist(12);
  }
  if (bytes.length == 4) {
    return bytes[0] != 0 &&
        bytes[0] != 10 &&
        bytes[0] != 127 &&
        bytes[0] < 224 &&
        !(bytes[0] == 169 && bytes[1] == 254) &&
        !(bytes[0] == 172 && bytes[1] >= 16 && bytes[1] <= 31) &&
        !(bytes[0] == 192 && bytes[1] == 168);
  }
  return !address.isLoopback &&
      bytes.any((b) => b != 0) &&
      bytes[0] != 255 &&
      (bytes[0] & 254) != 252 &&
      !(bytes[0] == 254 && (bytes[1] & 192) == 128);
}

bool _setupPriorRequestedAddress(String value, TargetIdentityView target) {
  if (!_text(value, 320)) return false;
  final bracketed = value.startsWith('[');
  final parts = (bracketed
          ? RegExp(r'^\[([^\]]+)\]:([0-9]+)$')
          : RegExp(r'^([^:\[\]]+):([0-9]+)$'))
      .firstMatch(value);
  if (parts == null || int.tryParse(parts[2]!) != target.port) return false;
  final host = parts[1]!;
  if (host.contains('%')) return false;
  final address = InternetAddress.tryParse(host);
  if (address == null) {
    return !bracketed &&
        target.kind == 'domain' &&
        host.toLowerCase().replaceFirst(RegExp(r'\.$'), '') == target.value;
  }
  if (bracketed != (address.type == InternetAddressType.IPv6) ||
      !_setupPriorPublicAddress(address)) {
    return false;
  }
  if (target.kind == 'domain') return true;
  final bytes = address.rawAddress;
  final canonical = bytes.length == 16 &&
          bytes.take(10).every((b) => b == 0) &&
          bytes[10] == 255 &&
          bytes[11] == 255
      ? InternetAddress.fromRawAddress(bytes.sublist(12)).address
      : address.address;
  return canonical == target.value;
}

/// Joins setup ACK waiting only to this exact entry/candidate and captured read.
/// It does not infer target TCP/TLS/HTTP success or re-evaluate current custody.
List<ScopedProxySetupPriorView> validateScopedProxySetupPriors(
    pb.RuntimeEnhancementTargetCacheEntry entry,
    {required int snapshotUnixMs}) {
  _require(entry.setupPriors.length <= 8 &&
      entry.setupPriors.map((p) => p.candidateIdentity).toSet().length ==
          entry.setupPriors.length);
  if (entry.setupPriors.isEmpty) return const [];
  _require(entry.hasTarget() &&
      snapshotUnixMs > 0 &&
      _validHistoryTime(Int64(snapshotUnixMs)));
  final target = enhancementCacheTargetView(entry.target);
  _require(target.protocol == 'tcp');
  final result = <ScopedProxySetupPriorView>[];
  for (final prior in entry.setupPriors) {
    final paths = entry.paths.where((p) =>
        p.identityKind == 'scoped_branch' &&
        p.candidateIdentity == prior.candidateIdentity &&
        p.hasPath() &&
        {'proxy_group', 'node'}.contains(p.path.type));
    _require(prior.identityKind == 'scoped_branch' &&
        _text(prior.candidateIdentity, 512) &&
        paths.isNotEmpty &&
        paths.every((p) => p.path == paths.first.path) &&
        {'socks5_connect', 'http_connect'}.contains(prior.protocol) &&
        _setupPriorRequestedAddress(prior.requestedAddress, target) &&
        prior.sampleCount >= 1 &&
        prior.sampleCount <= 16 &&
        prior.waitingP50Ms >= 1 &&
        prior.waitingP50Ms <= 120000 &&
        prior.firstObservedUnixMs > Int64.ZERO &&
        _validHistoryTime(prior.firstObservedUnixMs) &&
        _validHistoryTime(prior.lastObservedUnixMs) &&
        _validHistoryTime(prior.validUntilUnixMs) &&
        prior.firstObservedUnixMs <= prior.lastObservedUnixMs &&
        prior.lastObservedUnixMs <= Int64(snapshotUnixMs) &&
        prior.lastObservedUnixMs < prior.validUntilUnixMs &&
        {'observed_only', 'waiting_prior_current', 'historical'}
            .contains(prior.state));
    final view = ScopedProxySetupPriorView._(prior);
    final available = paths.any((p) =>
        p.level == 'bidirectional' &&
        p.hasSummary() &&
        p.summary.state == 'available' &&
        p.summary.successCount >= 3 &&
        p.summary.validUntilUnixMs > Int64(snapshotUnixMs) &&
        p.summary.cooldownUntilUnixMs <= Int64(snapshotUnixMs));
    final retired = prior.validUntilUnixMs <= Int64(snapshotUnixMs) ||
        view.sourceCurrent == false ||
        view.permissionCurrent == false;
    if (retired) {
      _require(prior.state == 'historical' && view.eligibleForRank == false);
    } else if (prior.state == 'waiting_prior_current') {
      _require(view.eligibleForRank == true &&
          view.sourceCurrent == true &&
          view.permissionCurrent == true &&
          prior.sampleCount >= 3 &&
          available);
    } else {
      _require(prior.state == 'observed_only');
      if (prior.sampleCount < 3 || !available) {
        _require(view.eligibleForRank == false);
      } else if (view.sourceCurrent == null || view.permissionCurrent == null) {
        _require(view.eligibleForRank == null);
      } else {
        // Known public prerequisites do not establish private native custody.
        _require(view.eligibleForRank == false);
      }
    }
    if (entry.hasTransfer() && entry.transfer.hasCurrent()) {
      final current = entry.transfer.current;
      // Setup source also fences the sample's original actual leaf/generation.
      // Its explicit false may narrow a live/unknown overall scope source;
      // true or absence must not broaden or reinterpret that overall source.
      // Permission still refers to the exact same entry grant on both facets.
      _require((view.sourceCurrent == false ||
              prior.hasSourceCurrent() == current.hasSourceCurrent() &&
                  (!prior.hasSourceCurrent() ||
                      prior.sourceCurrent == current.sourceCurrent)) &&
          prior.hasPermissionCurrent() == current.hasPermissionCurrent() &&
          (!prior.hasPermissionCurrent() ||
              prior.permissionCurrent == current.permissionCurrent));
    }
    result.add(view);
  }
  return List.unmodifiable(result);
}

bool isEnhancementCacheMutation(pb.ExecuteRequest value) =>
    value.hasClearRuntimeEnhancementTargetCache() ||
    value.hasRestoreRuntimeEnhancementTargetCache();
common.Operation enhancementCacheOperation(pb.ExecuteRequest value) {
  _require(isEnhancementCacheMutation(value));
  return value.hasClearRuntimeEnhancementTargetCache()
      ? common.Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE
      : common.Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE;
}

String enhancementCacheProfile(pb.ExecuteRequest value) =>
    value.hasClearRuntimeEnhancementTargetCache()
        ? value.clearRuntimeEnhancementTargetCache.profileId
        : value.restoreRuntimeEnhancementTargetCache.profileId;

String enhancementCacheMutationFingerprint(pb.ExecuteRequest command) {
  enhancementCacheOperation(command);
  const q = goControlV1JsonString;
  String canonical;
  if (command.hasClearRuntimeEnhancementTargetCache()) {
    final c = command.clearRuntimeEnhancementTargetCache;
    _require(_text(c.profileId, 256) &&
        enhancementCacheHash(c.expectedCacheRevision) &&
        (c.hasAll() != c.hasTarget()));
    final scope = c.hasAll()
        ? '"all":{}'
        : (() {
            enhancementCacheTargetView(c.target);
            final t = c.target;
            return '"target":{"family":${q(t.family)},"kind":${q(t.kind)},"port":${t.port},"protocol":${q(t.protocol)},"value":${q(t.value)}}';
          })();
    canonical = c.hasAll()
        ? '{$scope,"expected_cache_revision":${q(c.expectedCacheRevision)},"profile_id":${q(c.profileId)}}'
        : '{"expected_cache_revision":${q(c.expectedCacheRevision)},"profile_id":${q(c.profileId)},$scope}';
  } else {
    final c = command.restoreRuntimeEnhancementTargetCache;
    _require(_text(c.profileId, 256) &&
        enhancementCacheHash(c.expectedCacheRevision) &&
        enhancementCacheHash(c.snapshotId));
    canonical =
        '{"expected_cache_revision":${q(c.expectedCacheRevision)},"profile_id":${q(c.profileId)},"snapshot_id":${q(c.snapshotId)}}';
  }
  return 'sha256:${sha256.convert(utf8.encode(canonical))}';
}

class PreparedEnhancementTargetCacheMutation {
  PreparedEnhancementTargetCacheMutation(
      pb.ExecuteRequest value, NetPilotMutationHandle ref)
      : command = value.deepCopy()..freeze(),
        handle = NetPilotMutationHandle(ref.toProto()) {
    validate();
  }
  final pb.ExecuteRequest command;
  final NetPilotMutationHandle handle;
  bool get isClear => command.hasClearRuntimeEnhancementTargetCache();
  String get profileId => enhancementCacheProfile(command);
  TargetIdentityView? get target =>
      isClear && command.clearRuntimeEnhancementTargetCache.hasTarget()
          ? enhancementCacheTargetView(
              command.clearRuntimeEnhancementTargetCache.target)
          : null;
  void validate() {
    final ref = handle.toProto();
    final m = RegExp(r'^m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$')
        .firstMatch(ref.logicalId);
    _require(m != null &&
        m.group(3) != '0' * 32 &&
        int.tryParse(m.group(1)!) == handle.createdUnixMs &&
        int.tryParse(m.group(2)!) == handle.expiresUnixMs &&
        handle.createdUnixMs > 0 &&
        handle.expiresUnixMs > handle.createdUnixMs &&
        handle.expiresUnixMs - handle.createdUnixMs <=
            30 * 24 * 60 * 60 * 1000 &&
        ref.operation == enhancementCacheOperation(command) &&
        ref.payloadFingerprint == enhancementCacheMutationFingerprint(command));
  }
}

/// Immutable last-read diagnostic history. This object contains no execution
/// permission, current native health or proof of website/download recovery.
class EnhancementTargetCachePage {
  EnhancementTargetCachePage(
      pb.ReadRuntimeEnhancementTargetCacheResponse response,
      {required this.target,
      required this.limit,
      required this.receivedUnixMs,
      Set<String> previousEntryIds = const {}})
      : facts = response.deepCopy()..freeze(),
        seenEntryIds = Set.unmodifiable({
          ...previousEntryIds,
          ...response.entries.map((entry) => entry.id)
        });
  final pb.ReadRuntimeEnhancementTargetCacheResponse facts;
  final TargetIdentityView? target;
  TargetAddressFilterView? get address => facts.hasSelectedAddress()
      ? controlV1TargetAddressView(facts.selectedAddress)
      : null;
  final int limit, receivedUnixMs;
  final Set<String> seenEntryIds;
  int get offset => facts.offset;
  // Continuations preserve the captured Core read; receiving an old snapshot
  // does not refresh any source/permission/custody checks inside its records.
  int get readUnixMs => facts.snapshotUnixMs.toInt();
  bool get complete => facts.complete;
  bool freshAt(int now) =>
      now >= readUnixMs && now - readUnixMs < enhancementCacheSnapshotTtlMs;

  bool continues(EnhancementTargetCachePage previous) =>
      target == previous.target &&
      address == previous.address &&
      limit == previous.limit &&
      facts.snapshotId == previous.facts.snapshotId &&
      facts.snapshotUnixMs == previous.facts.snapshotUnixMs &&
      facts.profileId == previous.facts.profileId &&
      facts.sourceStateVersion == previous.facts.sourceStateVersion &&
      facts.cacheRevision == previous.facts.cacheRevision &&
      facts.readRevision == previous.facts.readRevision &&
      facts.selectedTarget == previous.facts.selectedTarget &&
      facts.hasSelectedTarget() == previous.facts.hasSelectedTarget() &&
      facts.totalEntries == previous.facts.totalEntries &&
      facts.savedSnapshotId == previous.facts.savedSnapshotId &&
      facts.restoreValidUntilUnixMs == previous.facts.restoreValidUntilUnixMs &&
      facts.savedTargets.length == previous.facts.savedTargets.length &&
      List.generate(facts.savedTargets.length,
              (i) => facts.savedTargets[i] == previous.facts.savedTargets[i])
          .every((same) => same) &&
      offset == previous.facts.nextOffset &&
      !facts.entries.any((next) => previous.seenEntryIds.contains(next.id));
}

class ControlV1EnhancementTargetCacheClient
    implements
        EnhancementTargetCacheClientPort,
        EnhancementTargetCacheAddressClientPort {
  ControlV1EnhancementTargetCacheClient(this._execute,
      {required this.prepareHandle, int Function()? nowMs})
      : _nowMs = nowMs ?? (() => DateTime.now().millisecondsSinceEpoch);
  final DailyUseExecute _execute;
  final NetPilotMutationHandle Function(common.Operation, String) prepareHandle;
  final int Function() _nowMs;

  @override
  Future<EnhancementTargetCachePage> read(String profileId,
          {TargetIdentityView? target,
          int? limit,
          CoreStateVersionView? minimumStateVersion}) =>
      _first(profileId,
          target: target,
          limit: limit,
          minimumStateVersion: minimumStateVersion);

  @override
  Future<EnhancementTargetCachePage> listAddress(
          String profileId, TargetAddressFilterView address,
          {CoreStateVersionView? minimumStateVersion}) =>
      _first(profileId,
          address: address, minimumStateVersion: minimumStateVersion);

  Future<EnhancementTargetCachePage> _first(String profileId,
      {TargetIdentityView? target,
      TargetAddressFilterView? address,
      int? limit,
      CoreStateVersionView? minimumStateVersion}) {
    final size = limit ?? (target == null ? 8 : 2);
    _require(
        _text(profileId, 256) && size > 0 && size <= (target == null ? 8 : 2));
    _require(
        address == null || target == null && validTargetAddressFilter(address));
    return _read(
        pb.ReadRuntimeEnhancementTargetCacheRequest(
            first: pb.RuntimeEnhancementTargetCachePageFirst(
                profileId: profileId,
                target: target == null ? null : enhancementCacheTarget(target),
                address:
                    address == null ? null : controlV1TargetAddress(address),
                pageSize: size,
                minimumStateVersion: minimumStateVersion == null
                    ? null
                    : common.StateVersion(
                        lineage: minimumStateVersion.lineage,
                        generation: Int64(minimumStateVersion.generation)))),
        profileId,
        target,
        size,
        address: address,
        minimumStateVersion: minimumStateVersion);
  }

  @override
  Future<EnhancementTargetCachePage> next(
      EnhancementTargetCachePage previous) async {
    _require(!previous.complete &&
        previous.freshAt(_nowMs()) &&
        enhancementCachePageToken(previous.facts.nextPageToken));
    final next = await _read(
        pb.ReadRuntimeEnhancementTargetCacheRequest(
            pageToken: previous.facts.nextPageToken),
        previous.facts.profileId,
        previous.target,
        previous.limit,
        address: previous.address,
        previousEntryIds: previous.seenEntryIds);
    _require(next.continues(previous));
    return next;
  }

  Future<EnhancementTargetCachePage> _read(
      pb.ReadRuntimeEnhancementTargetCacheRequest request,
      String profileId,
      TargetIdentityView? target,
      int limit,
      {TargetAddressFilterView? address,
      CoreStateVersionView? minimumStateVersion,
      Set<String> previousEntryIds = const {}}) async {
    _require(request.whichSelector() ==
            pb.ReadRuntimeEnhancementTargetCacheRequest_Selector.first ||
        request.whichSelector() ==
                pb.ReadRuntimeEnhancementTargetCacheRequest_Selector
                    .pageToken &&
            enhancementCachePageToken(request.pageToken));
    final response = (await _execute(
            common.Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            pb.ExecuteRequest(readRuntimeEnhancementTargetCache: request),
            pb.ExecuteResponse_Result.readRuntimeEnhancementTargetCache))
        .readRuntimeEnhancementTargetCache;
    final receivedUnixMs = _nowMs();
    final snapshotUnixMs = response.snapshotUnixMs.toInt();
    _require(response.profileId == profileId &&
        response.hasSourceStateVersion() &&
        enhancementCacheSnapshotId(response.snapshotId) &&
        response.snapshotUnixMs > Int64.ZERO &&
        _validHistoryTime(response.snapshotUnixMs) &&
        receivedUnixMs >= snapshotUnixMs &&
        receivedUnixMs - snapshotUnixMs < enhancementCacheSnapshotTtlMs &&
        response.hasSelectedTarget() == (target != null) &&
        (target == null ||
            enhancementCacheTargetView(response.selectedTarget) == target) &&
        response.hasSelectedAddress() == (address != null) &&
        (address == null ||
            target == null &&
                controlV1TargetAddressView(response.selectedAddress) ==
                    address) &&
        enhancementCacheHash(response.cacheRevision) &&
        enhancementCacheHash(response.readRevision) &&
        response.totalEntries <= 256 &&
        response.entries.length <= limit &&
        response.offset <= response.totalEntries &&
        (!request.hasFirst() || response.offset == 0) &&
        response.nextOffset == response.offset + response.entries.length &&
        response.nextOffset <= response.totalEntries &&
        response.complete == response.nextPageToken.isEmpty &&
        response.complete == (response.nextOffset == response.totalEntries) &&
        (response.nextPageToken.isEmpty ||
            enhancementCachePageToken(response.nextPageToken)) &&
        (response.complete || response.entries.isNotEmpty) &&
        response.entries.map((e) => e.id).toSet().length ==
            response.entries.length &&
        response.writeToBuffer().length <= 60 * 1024 &&
        (response.savedSnapshotId.isEmpty
            ? response.restoreValidUntilUnixMs == Int64.ZERO &&
                response.savedTargets.isEmpty
            : enhancementCacheHash(response.savedSnapshotId) &&
                response.restoreValidUntilUnixMs > Int64.ZERO &&
                response.restoreValidUntilUnixMs > response.snapshotUnixMs &&
                _validHistoryTime(response.restoreValidUntilUnixMs) &&
                response.savedTargets.isNotEmpty) &&
        response.savedTargets.length <= 256);
    final version = controlV1StateVersionView(response.sourceStateVersion);
    _require(
        minimumStateVersion == null || version.covers(minimumStateVersion));
    final saved =
        response.savedTargets.map(enhancementCacheTargetView).toList();
    _require(saved.toSet().length == saved.length);
    for (final entry in response.entries) {
      _require(enhancementCacheHash(entry.id) &&
          _text(entry.recordId, 128) &&
          entry.hasTarget() &&
          entry.hasSource() &&
          entry.observedAtUnixMs > Int64.ZERO &&
          _validHistoryTime(entry.observedAtUnixMs) &&
          entry.observedAtUnixMs <= response.snapshotUnixMs &&
          entry.validUntilUnixMs > entry.observedAtUnixMs &&
          entry.validUntilUnixMs > response.snapshotUnixMs &&
          _validHistoryTime(entry.validUntilUnixMs) &&
          entry.paths.length <= 48 &&
          entry.paths.isNotEmpty &&
          (target == null ||
              enhancementCacheTargetView(entry.target) == target));
      final identity = enhancementCacheTargetView(entry.target);
      _require(address == null || targetMatchesAddress(identity, address));
      validateScopedCacheSource(entry.source);
      validateScopedTLSHelloRace(entry, response.snapshotUnixMs);
      _require(entry.source.publication.hasNativeEpoch() &&
          entry.source.publication.nativeEpoch != Int64.ZERO);
      if (entry.hasTransfer()) {
        final transfer = entry.transfer;
        validateScopedTransfer(transfer, protocol: identity.protocol);
        if (identity.protocol == 'udp') {
          _require(transfer.paths.every(
                  (p) => p.lastObservedUnixMs <= response.snapshotUnixMs) &&
              (!transfer.hasWithdrawal() ||
                  transfer.withdrawal.observedAtUnixMs <=
                      response.snapshotUnixMs));
        }
        _require(transfer.createdAtUnixMs <= response.snapshotUnixMs &&
            transfer.adoptions
                .every((a) => a.observedAtUnixMs <= response.snapshotUnixMs));
        if (transfer.hasCurrent()) {
          final current = transfer.current;
          _require(current.observedAtUnixMs == response.snapshotUnixMs);
          if (current.hasTrial()) {
            _require(current.trial.observedAtUnixMs <=
                    response.snapshotUnixMs + Int64(1000) &&
                response.snapshotUnixMs - current.trial.observedAtUnixMs <=
                    Int64(1000));
          }
        }
      }
      _require(
          entry.paths.map((p) => p.candidateIdentity).toSet().length <= 8 &&
              entry.paths
                      .map((p) => '${p.candidateIdentity}\u0000${p.level}')
                      .toSet()
                      .length ==
                  entry.paths.length);
      for (final path in entry.paths) {
        final p = path.path, s = path.summary;
        _require(path.hasPath() &&
            path.hasSummary() &&
            path.identityKind == 'scoped_branch' &&
            _text(path.candidateIdentity, 512) &&
            {'direct', 'proxy_group', 'node'}.contains(p.type) &&
            (p.type == 'direct' ? p.name.isEmpty : _text(p.name, 1024)) &&
            p.graphGeneration != Int64.ZERO &&
            {'dns', 'dial', 'bidirectional', 'tls', 'http', 'application'}
                .contains(path.level) &&
            {'unconfirmed', 'available', 'degraded', 'cooling'}
                .contains(s.state) &&
            path.retainedEventCount <= 16 &&
            s.confidenceBps <= 10000 &&
            s.successCount +
                    s.failureCount +
                    s.unknownCount +
                    s.cancelledCount <=
                path.retainedEventCount &&
            s.consecutiveFailures <= s.failureCount &&
            s.latencyP50Ms <= 120000 &&
            _validHistoryTime(s.lastObservedUnixMs) &&
            s.lastObservedUnixMs <= response.snapshotUnixMs &&
            _validHistoryTime(s.cooldownUntilUnixMs) &&
            _validHistoryTime(s.validUntilUnixMs));
      }
      validateScopedProxySetupPriors(entry,
          snapshotUnixMs: response.snapshotUnixMs.toInt());
      validateScopedResponseStartPriors(entry,
          snapshotUnixMs: response.snapshotUnixMs.toInt());
      validateScopedDatagramAttempts(entry,
          snapshotUnixMs: response.snapshotUnixMs.toInt());
    }
    return EnhancementTargetCachePage(response,
        target: target,
        limit: limit,
        receivedUnixMs: receivedUnixMs,
        previousEntryIds: previousEntryIds);
  }

  @override
  PreparedEnhancementTargetCacheMutation prepare(pb.ExecuteRequest command) =>
      PreparedEnhancementTargetCacheMutation(
          command,
          prepareHandle(enhancementCacheOperation(command),
              enhancementCacheMutationFingerprint(command)));

  void _receipt(common.MutationReceipt receipt,
      PreparedEnhancementTargetCacheMutation command,
      {bool committed = false}) {
    final terminal = {
      common.MutationState.MUTATION_STATE_COMMITTED,
      common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      common.MutationState.MUTATION_STATE_EXPIRED,
      common.MutationState.MUTATION_STATE_OUTCOME_EVICTED
    }.contains(receipt.state);
    _require(receipt.hasRef() &&
        receipt.ref == command.handle.toProto() &&
        receipt.state != common.MutationState.MUTATION_STATE_UNSPECIFIED &&
        common.MutationState.values.contains(receipt.state) &&
        (!committed ||
            receipt.state == common.MutationState.MUTATION_STATE_COMMITTED) &&
        receipt.hasStateVersion() ==
            (receipt.state != common.MutationState.MUTATION_STATE_NOT_FOUND) &&
        terminal == (receipt.terminalUnixMs > Int64.ZERO));
    if (receipt.hasStateVersion()) {
      controlV1StateVersionView(receipt.stateVersion);
    }
  }

  void _result(pb.RuntimeEnhancementTargetCacheMutationResult result,
      PreparedEnhancementTargetCacheMutation command) {
    _require(result.profileId == command.profileId &&
        result.affectedTargets <= 256 &&
        (result.snapshotId.isEmpty
            ? result.affectedTargets == 0
            : enhancementCacheHash(result.snapshotId)) &&
        (command.isClear ||
            result.snapshotId ==
                command
                    .command.restoreRuntimeEnhancementTargetCache.snapshotId));
  }

  @override
  Future<pb.RuntimeEnhancementTargetCacheMutationResponse> sendPrepared(
      PreparedEnhancementTargetCacheMutation command,
      {required Future<void> Function() persistBeforeSend}) async {
    command.validate();
    await persistBeforeSend();
    void validate(pb.ExecuteResponse response) {
      final result = command.isClear
          ? response.clearRuntimeEnhancementTargetCache
          : response.restoreRuntimeEnhancementTargetCache;
      _require(result.hasMutation() && result.hasResult());
      _receipt(result.mutation, command, committed: true);
      _result(result.result, command);
    }

    final response = await _execute(
        command.handle.operation,
        command.command,
        command.isClear
            ? pb.ExecuteResponse_Result.clearRuntimeEnhancementTargetCache
            : pb.ExecuteResponse_Result.restoreRuntimeEnhancementTargetCache,
        mutation: true,
        resumeHandle: command.handle,
        validateMutationResult: validate);
    validate(response);
    return (command.isClear
            ? response.clearRuntimeEnhancementTargetCache
            : response.restoreRuntimeEnhancementTargetCache)
        .deepCopy()
      ..freeze();
  }

  @override
  Future<pb.QueryMutationResponse> query(
      PreparedEnhancementTargetCacheMutation command) async {
    command.validate();
    final response = (await _execute(
            common.Operation.OPERATION_QUERY_MUTATION,
            pb.ExecuteRequest(
                queryMutation:
                    pb.QueryMutationRequest(ref: command.handle.toProto())),
            pb.ExecuteResponse_Result.queryMutation))
        .queryMutation;
    _require(response.hasReceipt());
    _receipt(response.receipt, command);
    final committed =
        response.receipt.state == common.MutationState.MUTATION_STATE_COMMITTED;
    final rejected = response.receipt.state ==
        common.MutationState.MUTATION_STATE_REJECTED_TERMINAL;
    _require(response.hasCommittedProfileId() == committed &&
        (!committed || response.committedProfileId == command.profileId) &&
        response.hasEnhancementTargetCache() == committed &&
        response.hasTerminalError() == rejected &&
        !response.hasTargetClear() &&
        !response.hasTemporaryTargetRoute() &&
        !response.hasPersistentRepair());
    if (committed) _result(response.enhancementTargetCache, command);
    if (rejected) {
      final e = response.terminalError;
      _require(e.code != common.ErrorCode.ERROR_CODE_UNSPECIFIED &&
          common.ErrorCode.values.contains(e.code) &&
          e.origin != common.ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED &&
          common.ErrorOrigin.values.contains(e.origin) &&
          e.message.trim().isNotEmpty &&
          !e.retryable);
    }
    return response.deepCopy()..freeze();
  }
}
