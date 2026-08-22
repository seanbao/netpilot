import 'dart:convert';
import 'package:fixnum/fixnum.dart';
import 'control_v1_adapters.dart';
import 'control_v1_temporary_target_contract.dart';
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/read_models.pb.dart' as reads;
import 'models.dart';
import 'scoped_temporary_target_validation.dart';
import 'target_evidence_models.dart';

export 'scoped_temporary_target_validation.dart'
    show
        validateScopedTemporaryTargetContext,
        validateScopedTemporaryTargetIdentity,
        validateScopedTemporaryTargetStateVersion,
        scopedTemporaryTargetContextIsCurrentAt;

abstract interface class TemporaryTargetRouteClientProvider {
  TemporaryTargetRouteClientPort? get temporaryTargetRoutes;
}

abstract interface class TemporaryTargetRouteClientPort {
  Future<TemporaryTargetRoutesView> readTarget(
      String profileId, TargetIdentityView target);
  Future<TemporaryTargetRoutesView> readRecord(
      String profileId, String recordId);
  Future<TemporaryTargetRoutesView> readProfile(String profileId);
  Future<TemporaryTargetPreviewView> preview(
      pb.PreviewRuntimeTemporaryTargetRouteRequest request);
}

final _hash = RegExp(r'^sha256:[0-9a-f]{64}$');
final _recordId = RegExp(r'^ttr1:[0-9a-f]{32}$');
const _active = pb.RuntimeTemporaryTargetRouteState
    .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE;
const _unknown = pb.RuntimeTemporaryTargetExecutionState
    .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE;
const _pending = pb.RuntimeTemporaryTargetExecutionState
    .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL;
const _installed = pb.RuntimeTemporaryTargetExecutionState
    .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE;
const _removed = pb.RuntimeTemporaryTargetExecutionState
    .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE;
void _require(bool valid, String field) {
  if (!valid) throw FormatException('temporary target projection: $field');
}

bool _text(String value, int max) =>
    value.isNotEmpty &&
    value == value.trim() &&
    utf8.encode(value).length <= max &&
    !RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(value);
void validateTemporaryTargetIdentity(pb.RuntimeTargetIdentity value) {
  _require(
      {'domain', 'ipv4', 'ipv6'}.contains(value.kind) &&
          _text(value.value, 253) &&
          !RegExp(r'[/@?#]').hasMatch(value.value) &&
          value.port > 0 &&
          value.port <= 65535 &&
          {'tcp', 'udp'}.contains(value.protocol) &&
          {'any', 'ipv4', 'ipv6'}.contains(value.family),
      'target');
}

pb.RuntimeTargetIdentity temporaryTargetIdentityProto(
    TargetIdentityView target) {
  final value = pb.RuntimeTargetIdentity(
      kind: target.kind,
      value: target.value,
      port: target.port,
      protocol: target.protocol,
      family: target.family);
  validateTemporaryTargetIdentity(value);
  return value;
}

TargetIdentityView temporaryTargetIdentityView(
    pb.RuntimeTargetIdentity target) {
  validateTemporaryTargetIdentity(target);
  return TargetIdentityView(
      kind: target.kind,
      value: target.value,
      port: target.port,
      protocol: target.protocol,
      family: target.family);
}

void validateTemporaryTargetPath(reads.PathRef path) => _require(
    switch (path.type) {
      reads.PathType.PATH_TYPE_DIRECT => path.name.isEmpty,
      reads.PathType.PATH_TYPE_NODE ||
      reads.PathType.PATH_TYPE_PROXY_GROUP =>
        _text(path.name, 512),
      _ => false,
    },
    'path');
pb.RuntimeTargetIdentity validateTemporaryTargetScope(
    pb.RuntimeTemporaryTargetMatchScope scope) {
  late pb.RuntimeTargetIdentity target;
  switch (scope.whichScope()) {
    case pb.RuntimeTemporaryTargetMatchScope_Scope.exactTarget:
      target = scope.exactTarget;
    case pb.RuntimeTemporaryTargetMatchScope_Scope.domainAndVerifiedAddresses:
      final value = scope.domainAndVerifiedAddresses;
      _require(
          value.hasTarget() &&
              value.target.kind == 'domain' &&
              value.addresses.isNotEmpty &&
              value.addresses.length <= 8,
          'scope.addresses');
      String? previous;
      for (final address in value.addresses) {
        _require(
            _text(address.address, 45) &&
                RegExp(r'^[0-9a-f:.]+$').hasMatch(address.address) &&
                (previous == null || previous.compareTo(address.address) < 0) &&
                _hash.hasMatch(address.verificationIdentitySha256) &&
                address.verifiedAtUnixMs > Int64.ZERO &&
                address.validUntilUnixMs > address.verifiedAtUnixMs,
            'scope.address_evidence');
        previous = address.address;
      }
      target = value.target;
    default:
      throw const FormatException('temporary target scope is missing');
  }
  validateTemporaryTargetIdentity(target);
  return target;
}

void _observation(pb.RuntimeTemporaryTargetObservationRef ref) {
  _require(
      _hash.hasMatch(ref.scopeIdentitySha256) &&
          ref.scopeEpoch != Int64.ZERO &&
          ref.targetEpoch != Int64.ZERO &&
          ref.hasTarget() &&
          _text(ref.attemptId, 128) &&
          ref.stage == 'settled',
      'observation');
  validateTemporaryTargetIdentity(ref.target);
}

void _boundPath(pb.RuntimeTemporaryTargetBoundPath path,
    pb.RuntimeTemporaryTargetRouteAuthority authority) {
  _require(
      path.hasPath() &&
          path.profileId == authority.profileId &&
          path.profileContentSha256 == authority.profileContentSha256 &&
          path.graphGeneration == authority.graphGeneration,
      'bound_path');
  validateTemporaryTargetPath(path.path);
}

void _authority(pb.RuntimeTemporaryTargetRouteAuthority value, String profile) {
  _require(
      _text(profile, 128) &&
          value.profileId == profile &&
          [
            value.profileContentSha256,
            value.configurationRevision,
            value.artifactSha256,
            value.catalogIdentitySha256,
            value.ruleRevision,
            value.proxyRevision,
            value.policySha256,
            value.graphSha256
          ].every(_hash.hasMatch) &&
          _text(value.ownerEpoch, 128) &&
          _text(value.networkContextId, 256) &&
          [
            value.nativeEpoch,
            value.graphGeneration,
            value.androidNetworkGeneration,
            value.networkGeneration,
            value.dnsEpoch,
            value.routeEpoch
          ].every((v) => v != Int64.ZERO) &&
          {
            pb.RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_WIFI,
            pb.RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_ETHERNET,
            pb.RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_CELLULAR,
            pb.RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_OTHER,
          }.contains(value.transport) &&
          value.hasRule(),
      'authority');
  final rule = value.rule;
  _require(
      _text(rule.ruleSpace, 512) &&
          rule.hasRuleIndex() &&
          _hash.hasMatch(rule.ruleFingerprint) &&
          _hash.hasMatch(rule.constraintSha256) &&
          {'concrete_rule', 'profile_fallback'}.contains(rule.resolutionKind) &&
          rule.hasOriginalPath(),
      'rule');
  _boundPath(rule.originalPath, value);
}

void validateTemporaryTargetPreviewRequest(
    pb.PreviewRuntimeTemporaryTargetRouteRequest value) {
  validateScopedTemporaryTargetPreviewRequest(value);
}

void validateTemporaryTargetReadRequest(
    pb.ReadRuntimeTemporaryTargetRouteRequest value) {
  switch (value.whichSelector()) {
    case pb.ReadRuntimeTemporaryTargetRouteRequest_Selector.targetSlot:
      _require(
          _text(value.targetSlot.profileId, 128) &&
              value.targetSlot.hasTarget(),
          'read.request.slot');
      validateTemporaryTargetIdentity(value.targetSlot.target);
    case pb.ReadRuntimeTemporaryTargetRouteRequest_Selector.record:
      _require(
          _text(value.record.profileId, 128) &&
              _recordId.hasMatch(value.record.recordId),
          'read.request.record');
    case pb.ReadRuntimeTemporaryTargetRouteRequest_Selector.profileId:
      _require(_text(value.profileId, 128), 'read.request.profile');
    default:
      throw const FormatException('temporary route selector missing');
  }
}

/// Exact target retained by the authoritative record, including legacy history.
pb.RuntimeTargetIdentity temporaryTargetRecordTarget(
    pb.RuntimeTemporaryTargetRouteRecord record) {
  if (record.hasScoped()) {
    _require(record.scoped.hasSource() && record.scoped.source.hasTarget(),
        'record.target');
    validateScopedTemporaryTargetIdentity(record.scoped.source.target);
    return record.scoped.source.target;
  }
  return validateTemporaryTargetScope(record.matchScope);
}

String temporaryTargetRecordOwnerEpoch(
        pb.RuntimeTemporaryTargetRouteRecord record) =>
    record.hasScoped()
        ? record.scoped.source.publication.ownerEpoch
        : record.authority.ownerEpoch;

/// A display projection of the retained exact match scope. This supplies no
/// creation authority or native handle and never adds an inferred address.
pb.RuntimeTemporaryTargetMatchScope temporaryScopedMatchScope(
    pb.RuntimeTemporaryTargetScopedContext context) {
  validateScopedTemporaryTargetIdentity(context.target);
  final scope = context.verifiedAddresses.isEmpty
      ? pb.RuntimeTemporaryTargetMatchScope(
          exactTarget: context.target.deepCopy())
      : pb.RuntimeTemporaryTargetMatchScope(
          domainAndVerifiedAddresses: pb.RuntimeTemporaryTargetDomainAddresses(
              target: context.target.deepCopy(),
              addresses: context.verifiedAddresses.map((v) => v.deepCopy())));
  return scope..freeze();
}

/// Frozen facts retain uint64 revisions and the observation time, not a boolean
/// claiming a currently working network. UI must refresh and disclose stale reads.
class TemporaryTargetRoutesView {
  TemporaryTargetRoutesView(pb.ReadRuntimeTemporaryTargetRouteRequest request,
      pb.ReadRuntimeTemporaryTargetRouteResponse value)
      : selector = request.deepCopy()..freeze(),
        facts = value.deepCopy()..freeze() {
    _validate();
  }
  final pb.ReadRuntimeTemporaryTargetRouteRequest selector;
  final pb.ReadRuntimeTemporaryTargetRouteResponse facts;
  String get profileId => facts.profileId;
  CoreStateVersionView get sourceStateVersion =>
      controlV1StateVersionView(facts.sourceStateVersion);
  common.StateVersion get sourceStateVersionProto => facts.sourceStateVersion;
  List<pb.RuntimeTemporaryTargetRouteRecord> get records =>
      List.unmodifiable(facts.records);
  pb.RuntimeTemporaryTargetRouteRecord? get activeRecord {
    for (final r in facts.records) {
      if (r.state == _active) return r;
    }
    return null;
  }

  bool isFreshAt(int nowMs) =>
      nowMs >= facts.observedAtUnixMs.toInt() &&
      nowMs - facts.observedAtUnixMs.toInt() <= 15000;
  void _validate() {
    validateScopedTemporaryTargetKnownFields(selector);
    validateScopedTemporaryTargetKnownFields(facts);
    validateTemporaryTargetReadRequest(selector);
    final profile = switch (selector.whichSelector()) {
      pb.ReadRuntimeTemporaryTargetRouteRequest_Selector.targetSlot =>
        selector.targetSlot.profileId,
      pb.ReadRuntimeTemporaryTargetRouteRequest_Selector.record =>
        selector.record.profileId,
      pb.ReadRuntimeTemporaryTargetRouteRequest_Selector.profileId =>
        selector.profileId,
      _ => throw const FormatException('temporary route selector missing'),
    };
    _require(
        _text(profile, 128) &&
            facts.profileId == profile &&
            facts.hasSourceStateVersion() &&
            _hash.hasMatch(facts.configurationRevision) &&
            facts.temporaryRoutesEpoch != Int64.ZERO &&
            facts.observedAtUnixMs > Int64.ZERO &&
            facts.complete &&
            facts.records.length <= 80 &&
            facts.records.map((r) => r.recordId).toSet().length ==
                facts.records.length &&
            facts.records.where((r) => r.state == _active).length <= 16 &&
            facts.records.where((r) => r.state != _active).length <= 64 &&
            facts.records.fold<int>(
                    0,
                    (count, r) =>
                        count +
                        r.recentUses.length +
                        r.scopedRecentUses.length) <=
                64,
        'read');
    validateScopedTemporaryTargetStateVersion(facts.sourceStateVersion);
    if (selector.hasTargetSlot()) {
      _require(
          selector.targetSlot.hasTarget() && _hash.hasMatch(facts.slotRevision),
          'read.slot');
      validateTemporaryTargetIdentity(selector.targetSlot.target);
    } else {
      _require(facts.slotRevision.isEmpty, 'read.non_slot');
    }
    _require(
        facts.hasEmptySlotExecutionStatus() ==
            (selector.hasTargetSlot() && facts.records.isEmpty),
        'read.empty_status');
    if (facts.hasEmptySlotExecutionStatus()) {
      final status = facts.emptySlotExecutionStatus;
      if (status.installationReference.isNotEmpty ||
          status.snapshotSha256.isEmpty) {
        validateScopedTemporaryTargetExecution(
            status, null, facts.observedAtUnixMs, facts.temporaryRoutesEpoch);
      } else {
        _execution(status, null, facts.observedAtUnixMs);
      }
    }
    if (selector.hasRecord()) {
      _require(
          _recordId.hasMatch(selector.record.recordId) &&
              facts.records.length <= 1 &&
              facts.records
                  .every((r) => r.recordId == selector.record.recordId),
          'read.record');
    }
    final activeTargets = <String>{};
    for (final record in facts.records) {
      _record(
          record, profile, facts.temporaryRoutesEpoch, facts.observedAtUnixMs);
      final target = temporaryTargetRecordTarget(record);
      if (selector.hasTargetSlot()) {
        _require(
            target == selector.targetSlot.target &&
                record.slotRevision == facts.slotRevision,
            'read.target');
      }
      if (record.state == _active) {
        _require(activeTargets.add(base64Encode(target.writeToBuffer())),
            'read.duplicate_active_slot');
      }
    }
  }
}

void _record(pb.RuntimeTemporaryTargetRouteRecord value, String profile,
    Int64 epoch, Int64 at) {
  if (value.hasScoped()) {
    validateScopedTemporaryTargetRecord(value, profile, epoch, at);
    return;
  }
  _require(
      _recordId.hasMatch(value.recordId) &&
          value.recordRevision != Int64.ZERO &&
          temporaryTargetRevisionCovers(epoch, value.recordRevision) &&
          _hash.hasMatch(value.recordSha256) &&
          _hash.hasMatch(value.slotRevision) &&
          {
            _active,
            pb.RuntimeTemporaryTargetRouteState
                .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED,
            pb.RuntimeTemporaryTargetRouteState
                .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_EXPIRED,
            pb.RuntimeTemporaryTargetRouteState
                .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_INVALIDATED,
          }.contains(value.state) &&
          _text(value.reasonCode, 128) &&
          value.hasAuthority() &&
          value.hasMatchScope() &&
          value.hasSelectedPath() &&
          value.hasSourceObservation() &&
          value.hasExecutionStatus() &&
          value.mode == 'exclusive_path' &&
          value.createdAtUnixMs > Int64.ZERO &&
          value.expiresAtUnixMs > value.createdAtUnixMs &&
          {
            300000,
            900000,
            1800000
          }.contains((value.expiresAtUnixMs - value.createdAtUnixMs).toInt()) &&
          value.recentUses.length <= 8 &&
          value.scopedRecentUses.isEmpty &&
          value.executionStatus.installationReference.isEmpty,
      'record');
  _authority(value.authority, profile);
  _boundPath(value.selectedPath, value.authority);
  _observation(value.sourceObservation);
  _require(
      validateTemporaryTargetScope(value.matchScope) ==
          value.sourceObservation.target,
      'record.observation');
  _execution(value.executionStatus, value, at);
  _require(
      value.recentUses.map((v) => v.attemptId).toSet().length ==
          value.recentUses.length,
      'uses.duplicates');
  for (final event in value.recentUses) {
    _require(
        event.routeSelectionKind == 'temporary' &&
            event.temporaryRecordId == value.recordId &&
            event.persistentRecordId.isEmpty &&
            event.persistentRecordRevision == Int64.ZERO &&
            event.persistentExecutionIdentitySha256.isEmpty &&
            event.persistentRoutesEpoch == Int64.ZERO &&
            event.temporaryRecordRevision != Int64.ZERO &&
            temporaryTargetRevisionCovers(
                value.recordRevision, event.temporaryRecordRevision) &&
            temporaryTargetRevisionCovers(
                event.temporaryRoutesEpoch, event.temporaryRecordRevision) &&
            _hash.hasMatch(event.temporaryExecutionIdentitySha256) &&
            event.planIdentity == event.temporaryExecutionIdentitySha256 &&
            event.planGeneration != Int64.ZERO &&
            event.targetScopeIdentity.isEmpty &&
            event.targetScopeEpoch == Int64.ZERO &&
            event.targetEpoch == Int64.ZERO &&
            event.templateIdentitySha256.isEmpty &&
            event.stage == 'settled' &&
            !event.identityOmitted &&
            event.endedUnixNs > Int64.ZERO &&
            event.ownerEpoch == value.authority.ownerEpoch &&
            event.ruleIndexKnown &&
            event.ruleIndex == value.authority.rule.ruleIndex &&
            event.ruleFingerprint == value.authority.rule.ruleFingerprint &&
            event.destinationPort == value.sourceObservation.target.port &&
            event.transport == value.sourceObservation.target.protocol,
        'uses.identity');
  }
}

void _execution(pb.RuntimeTemporaryTargetRouteExecutionStatus value,
    pb.RuntimeTemporaryTargetRouteRecord? record, Int64 at) {
  _require(
      {_unknown, _pending, _installed, _removed}.contains(value.state) &&
          _text(value.reasonCode, 128) &&
          value.observedAtUnixMs >= at &&
          (value.observedAtUnixMs - at).toInt() <= 5000,
      'execution.observation');
  if (value.state == _unknown) {
    _require(
        value.snapshotSha256.isEmpty &&
            value.snapshotGeneration == Int64.ZERO &&
            value.temporaryRoutesEpoch == Int64.ZERO &&
            value.collectionIdentitySha256.isEmpty &&
            value.recordId.isEmpty &&
            value.recordRevision == Int64.ZERO &&
            value.recordIdentitySha256.isEmpty &&
            value.executionIdentitySha256.isEmpty &&
            value.ownerEpoch.isEmpty,
        'execution.unknown');
    return;
  }
  _require(
      _hash.hasMatch(value.snapshotSha256) &&
          value.snapshotGeneration != Int64.ZERO &&
          value.temporaryRoutesEpoch != Int64.ZERO &&
          _hash.hasMatch(value.collectionIdentitySha256) &&
          _text(value.ownerEpoch, 128) &&
          (value.executionIdentitySha256.isEmpty ||
              _hash.hasMatch(value.executionIdentitySha256)),
      'execution.publication');
  if (record == null) {
    _require(
        value.state != _installed &&
            value.recordId.isEmpty &&
            value.recordRevision == Int64.ZERO &&
            value.recordIdentitySha256.isEmpty &&
            value.executionIdentitySha256.isEmpty,
        'execution.empty');
  } else {
    _require(
        value.recordId == record.recordId &&
            value.recordRevision != Int64.ZERO &&
            temporaryTargetRevisionCovers(
                record.recordRevision, value.recordRevision) &&
            value.recordIdentitySha256 == record.recordSha256,
        'execution.record');
    if (value.state == _installed) {
      _require(
          record.state == _active &&
              value.recordRevision == record.recordRevision &&
              value.ownerEpoch == record.authority.ownerEpoch &&
              _hash.hasMatch(value.executionIdentitySha256) &&
              value.observedAtUnixMs < record.expiresAtUnixMs &&
              temporaryTargetRevisionCovers(
                  value.temporaryRoutesEpoch, record.recordRevision),
          'execution.installed');
    }
    if (value.state == _removed) {
      _require(
          record.state != _active &&
              value.executionIdentitySha256.isEmpty &&
              temporaryTargetRevisionCovers(
                  value.temporaryRoutesEpoch, record.recordRevision),
          'execution.removed');
    }
  }
}

class TemporaryTargetPreviewView {
  TemporaryTargetPreviewView(
      pb.PreviewRuntimeTemporaryTargetRouteRequest request,
      pb.PreviewRuntimeTemporaryTargetRouteResponse value,
      {this.completedAtUnixMs})
      : request = request.deepCopy()..freeze(),
        facts = value.deepCopy()..freeze() {
    _validate();
  }
  final pb.PreviewRuntimeTemporaryTargetRouteRequest request;
  final pb.PreviewRuntimeTemporaryTargetRouteResponse facts;
  final Int64? completedAtUnixMs;
  bool get isScoped => facts.hasScoped();
  pb.RuntimeTemporaryTargetScopedContext get scopedContext => facts.scoped;
  List<pb.RuntimeTemporaryTargetScopedCandidate> get scopedCandidates =>
      List.unmodifiable(facts.scoped.candidates);
  pb.RuntimeTemporaryTargetScopedCandidate? get selectedScopedCandidate =>
      facts.scoped.hasSelectedCandidate()
          ? facts.scoped.selectedCandidate
          : null;
  common.StateVersion get sourceStateVersionProto => facts.sourceStateVersion;
  bool canApplyAt(int nowMs) {
    if (selectedScopedCandidate == null || nowMs <= 0) return false;
    final at = Int64(nowMs);
    return at < facts.previewValidUntilUnixMs &&
        scopedTemporaryTargetContextIsCurrentAt(scopedContext, at);
  }

  pb.ExecuteRequest applyCommand() {
    _require(
        selectedScopedCandidate != null, 'preview.candidate_list_cannot_apply');
    return pb.ExecuteRequest(
        applyRuntimeTemporaryTargetRoute:
            pb.ApplyRuntimeTemporaryTargetRouteRequest(
                profileId: facts.profileId,
                previewId: facts.previewId,
                previewSha256: facts.previewSha256,
                expectedSlotRevision: facts.slotRevision));
  }

  void _validate() {
    validateScopedTemporaryTargetPreview(request, facts,
        completedAtUnixMs: completedAtUnixMs);
  }
}

/// A retained settled observation is a reference for Core to resolve, never a
/// client assertion that a path is eligible or the target is working.
pb.RuntimeTemporaryTargetObservationRef? temporaryTargetObservation(
    TargetEvidencePageView? page, Iterable<TargetEvidenceItemView> items) {
  final scope = page?.scope;
  if (page == null ||
      scope == null ||
      !page.currentNetworkVerified ||
      page.scopeStatus != 'current') {
    return null;
  }
  for (final item in items) {
    final raw = item.detail?.rawEvent;
    if (raw == null ||
        raw.stage != 'settled' ||
        raw.scopeIdentitySha256 != scope.identitySha256 ||
        raw.scopeEpoch != scope.epoch ||
        item.target.epoch <= 0 ||
        raw.attemptId.isEmpty) {
      continue;
    }
    return pb.RuntimeTemporaryTargetObservationRef(
        scopeIdentitySha256: scope.identitySha256,
        scopeEpoch: Int64(scope.epoch),
        target: temporaryTargetIdentityProto(item.target.target),
        targetEpoch: Int64(item.target.epoch),
        attemptId: raw.attemptId,
        stage: 'settled');
  }
  return null;
}
