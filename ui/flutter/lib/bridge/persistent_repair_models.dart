import 'dart:convert';
import 'package:fixnum/fixnum.dart';
import 'control_v1_adapters.dart';
import 'control_v1_errors.dart';
import 'control_v1_temporary_target_contract.dart';
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'models.dart';
import 'temporary_target_route_models.dart';
import 'gen/netpilot/v1/read_models.pb.dart' as reads;
import 'scoped_persistent_repair_validation.dart';
import 'scoped_temporary_target_validation.dart';

abstract interface class PersistentRepairClientProvider {
  PersistentRepairClientPort? get persistentRepairs;
}

abstract interface class PersistentRepairClientPort {
  Future<PersistentRepairsView> readProfile(String profileId);
}

abstract interface class PersistentRepairPreviewClientPort
    implements PersistentRepairClientPort {
  Future<PersistentRepairPreviewView> preview(
      pb.PreviewRuntimePersistentRepairRequest request);
}

void validatePersistentRepairPriority(
    Iterable<pb.RuntimePersistentRepairPriorityChange> values,
    {bool compact = false}) {
  final ids = <String>{};
  _require(values.length <= 64);
  for (final value in values) {
    _require(_id(value.recordId) &&
        ids.add(value.recordId) &&
        value.recordRevision != Int64.ZERO &&
        _hash.hasMatch(value.recordSha256));
    if (compact) {
      _require(!value.hasScope() &&
          value.selectedPath.isEmpty &&
          !value.hasScoped());
    } else {
      if (value.hasScoped()) {
        _require(value.selectedPath.isEmpty &&
            (!value.hasScope() || value.scope == value.scoped.scope));
        validateScopedPersistentReview(value.scoped, value.scoped.profileId);
      } else {
        _require(value.hasScope() && _text(value.selectedPath, 512));
        validatePersistentRepairScope(value.scope);
      }
    }
  }
}

void validatePersistentRepairPreviewRequest(
    pb.PreviewRuntimePersistentRepairRequest p) {
  if (p.hasScoped() || p.comparisonReference.isNotEmpty) {
    validateScopedPersistentPreviewRequest(p);
    return;
  }
  _require(p.comparisonReference.isEmpty &&
      p.selectedCandidateReference.isEmpty &&
      !p.hasPersistentPermissions());
  _require(_text(p.profileId, 128) &&
      _hash.hasMatch(p.expectedConfigurationRevision) &&
      _hash.hasMatch(p.expectedCollectionRevision) &&
      _hash.hasMatch(p.comparisonIdentitySha256) &&
      p.hasObservation() &&
      p.hasSelectedPath());
  final o = p.observation, t = o.target;
  _require(o.hasTarget() &&
      t.kind == 'domain' &&
      _text(t.value, 253) &&
      t.port >= 1 &&
      t.port <= 65535 &&
      ['tcp', 'udp'].contains(t.protocol) &&
      ['any', 'ipv4', 'ipv6'].contains(t.family) &&
      _hash.hasMatch(o.scopeIdentitySha256) &&
      o.scopeEpoch != Int64.ZERO &&
      o.targetEpoch != Int64.ZERO &&
      _text(o.attemptId, 128) &&
      o.stage == 'settled');
  validateTemporaryTargetPath(p.selectedPath);
  if (p.hasScope()) validatePersistentRepairScope(p.scope);
}

/// An immutable, short-lived review from Core. It does not grant permission
/// after restart, backgrounding, a changed scope, or a changed source owner.
class PersistentRepairPreviewView {
  PersistentRepairPreviewView(pb.PreviewRuntimePersistentRepairRequest request,
      pb.PreviewRuntimePersistentRepairResponse source)
      : request = request.deepCopy()..freeze(),
        facts = source.deepCopy()..freeze() {
    validatePersistentRepairPreviewRequest(this.request);
    final p = this.request, v = facts, r = facts.reviewed;
    _require(v.profileId == p.profileId &&
        v.hasSourceStateVersion() &&
        v.collectionRevision == p.expectedCollectionRevision &&
        RegExp(r'^prp1:[0-9a-f]{32}$').hasMatch(v.previewId) &&
        !v.previewId.endsWith('0' * 32) &&
        _hash.hasMatch(v.previewSha256) &&
        (v.hasReviewed() != v.hasScoped()) &&
        v.hasScoped() == (p.hasScoped() || p.comparisonReference.isNotEmpty));
    controlV1StateVersionView(v.sourceStateVersion);
    if (v.hasScoped()) {
      final s = v.scoped,
          e = s.evidence,
          ref = p.scoped,
          permissions = p.persistentPermissions;
      validateScopedPersistentReview(s, p.profileId);
      validatePersistentRepairPriority(v.potentialPriorityChanges);
      _require(s.configurationRevision == p.expectedConfigurationRevision &&
          (!p.hasScoped() ||
              e.target == ref.target &&
                  e.observationReference == ref.observationReference) &&
          e.comparisonReference == p.comparisonReference &&
          e.selectedCandidateReference == p.selectedCandidateReference &&
          (!p.hasScope() || p.scope == s.scope) &&
          s.permissions.withinOriginalGroup ==
              permissions.withinOriginalGroup &&
          s.permissions.allowSelectedOtherRoot ==
              permissions.allowSelectedOtherRoot &&
          s.permissions.directToProxy == permissions.directToProxy &&
          s.permissions.proxyToDirect == permissions.proxyToDirect &&
          v.validUntilUnixMs > s.createdAtUnixMs &&
          v.validUntilUnixMs <= s.reviewUntilUnixMs);
      return;
    }
    validatePersistentRepairReview(r, p.profileId);
    validatePersistentRepairPriority(v.potentialPriorityChanges);
    _require(r.configurationRevision == p.expectedConfigurationRevision &&
        r.comparisonIdentity == p.comparisonIdentitySha256 &&
        r.verifiedTarget.value == p.observation.target.value &&
        r.verifiedTarget.port == p.observation.target.port &&
        r.verifiedTarget.protocol == p.observation.target.protocol &&
        (p.observation.target.family == 'any' ||
            r.verifiedTarget.family == p.observation.target.family) &&
        r.selectedPath ==
            (p.selectedPath.type == reads.PathType.PATH_TYPE_DIRECT
                ? 'DIRECT'
                : p.selectedPath.name) &&
        (!p.hasScope() || p.scope == r.scope) &&
        v.validUntilUnixMs > r.createdAtUnixMs &&
        v.validUntilUnixMs <= r.reviewUntilUnixMs &&
        (v.validUntilUnixMs - r.createdAtUnixMs).toInt() <= 30000);
  }
  final pb.PreviewRuntimePersistentRepairRequest request;
  final pb.PreviewRuntimePersistentRepairResponse facts;
  bool get isScoped => facts.hasScoped();
  pb.RuntimePersistentRepairScope get scope =>
      isScoped ? facts.scoped.scope : facts.reviewed.scope;
  pb.RuntimeTargetIdentity get target =>
      isScoped ? facts.scoped.evidence.target : facts.reviewed.verifiedTarget;
  int get createdAtMs =>
      (isScoped ? facts.scoped.createdAtUnixMs : facts.reviewed.createdAtUnixMs)
          .toInt();
  bool get scopeExpanded =>
      isScoped ? facts.scoped.scopeExpanded : facts.reviewed.scopeExpanded;
  bool canApplyAt(int now) =>
      now >= createdAtMs && now < facts.validUntilUnixMs.toInt();
  pb.ExecuteRequest applyCommand(
      {required bool acknowledgeExpandedScope,
      required bool acknowledgePriority,
      bool acknowledgePersistent = false}) {
    _require((!scopeExpanded || acknowledgeExpandedScope) &&
        (!isScoped || acknowledgePersistent) &&
        (facts.potentialPriorityChanges.isEmpty || acknowledgePriority));
    return pb.ExecuteRequest(
        applyRuntimePersistentRepair: pb.ApplyRuntimePersistentRepairRequest(
            profileId: facts.profileId,
            previewId: facts.previewId,
            previewSha256: facts.previewSha256,
            expectedCollectionRevision: facts.collectionRevision,
            acknowledgeExpandedScope: acknowledgeExpandedScope,
            acknowledgePersistent: isScoped ? acknowledgePersistent : null,
            acknowledgePriority: acknowledgePriority));
  }
}

final _hash = RegExp(r'^sha256:[0-9a-f]{64}$');
bool _text(String v, int max) =>
    v.trim() == v &&
    v.isNotEmpty &&
    utf8.encode(v).length <= max &&
    !RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(v);
bool _id(String v) =>
    RegExp(r'^prr1:[0-9a-f]{32}$').hasMatch(v) && !v.endsWith('0' * 32);
void _require(bool ok) {
  if (!ok) {
    throw const NetPilotControlV1Exception(
        'persistent repair read is invalid or miscorrelated');
  }
}

const persistentEnabled =
    pb.RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED;
const persistentRevoked =
    pb.RuntimePersistentRepairState.RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED;
void validatePersistentRepairScope(pb.RuntimePersistentRepairScope s) {
  _require(s.domains.length + s.domainSuffixes.length >= 1 &&
      s.domains.length + s.domainSuffixes.length <= 16 &&
      s.addressPrefixes.length + s.addressProviders.length > 0 &&
      s.addressPrefixes.length <= 32 &&
      s.addressProviders.length <= 8);
  for (final values in [
    s.domains,
    s.domainSuffixes,
    s.addressPrefixes,
    s.addressProviders
  ]) {
    final sorted = values.toSet().toList()..sort();
    _require(
        values.every((v) => _text(v, 512)) && sorted.length == values.length);
    for (var i = 0; i < values.length; i++) {
      _require(values[i] == sorted[i]);
    }
  }
}

void validatePersistentRepairReview(
    pb.RuntimePersistentRepairReview r, String profile) {
  _require(r.hasScope() &&
      r.hasVerifiedTarget() &&
      r.hasOriginalRuleIndex() &&
      r.profileId == profile &&
      _text(profile, 128) &&
      [
        r.configurationRevision,
        r.originalRuleFingerprint,
        r.sourceBindingSha256,
        r.sourceProposalIdentity,
        r.failureIdentity,
        r.comparisonIdentity,
        r.identitySha256
      ].every(_hash.hasMatch) &&
      _text(r.selectedPath, 512) &&
      _text(r.verifiedAddress, 45) &&
      r.newConnectionsOnly &&
      r.businessCompletion == 'unconfirmed' &&
      ['native_fixed_address_comparison', 'observed_failure_comparison']
          .contains(r.evidenceKind) &&
      ['tls', 'http'].contains(r.verifiedLayer) &&
      r.verifiedAtUnixMs > Int64.ZERO &&
      r.createdAtUnixMs >= r.verifiedAtUnixMs &&
      r.reviewUntilUnixMs > r.createdAtUnixMs);
  final t = r.verifiedTarget;
  _require(t.kind == 'domain' &&
      _text(t.value, 253) &&
      t.port >= 1 &&
      t.port <= 65535 &&
      ['tcp', 'udp'].contains(t.protocol) &&
      // Domain identity can span address families. The separately verified
      // address and reviewed prefix/provider intersection constrain execution.
      ['any', 'ipv4', 'ipv6'].contains(t.family));
  validatePersistentRepairScope(r.scope);
}

class PersistentRepairsView {
  PersistentRepairsView(
      String profileId, pb.ReadRuntimePersistentRepairsResponse source)
      : facts = source.deepCopy()..freeze() {
    final f = facts;
    validateScopedTemporaryTargetKnownFields(f);
    _require(_text(profileId, 128) &&
        f.profileId == profileId &&
        f.hasSourceStateVersion() &&
        f.complete &&
        _hash.hasMatch(f.configurationRevision) &&
        _hash.hasMatch(f.collectionRevision) &&
        f.collectionEpoch != Int64.ZERO &&
        f.observedAtUnixMs > Int64.ZERO &&
        f.records.length <= 192);
    sourceStateVersion;
    final ids = <String>{}, attempts = <String>{};
    var current = 0, revoked = 0;
    for (final r in f.records) {
      _require(_id(r.recordId) &&
          ids.add(r.recordId) &&
          r.recordRevision != Int64.ZERO &&
          r.savedRecordRevision != Int64.ZERO &&
          temporaryTargetRevisionCovers(
              r.recordRevision, r.savedRecordRevision) &&
          temporaryTargetRevisionCovers(f.collectionEpoch, r.recordRevision) &&
          _hash.hasMatch(r.recordSha256) &&
          r.savedAtUnixMs > Int64.ZERO &&
          r.changedAtUnixMs >= r.savedAtUnixMs &&
          r.changedAtUnixMs <= f.observedAtUnixMs &&
          (r.hasReviewed() != r.hasScoped()) &&
          r.hasExecutionStatus() &&
          r.recentUses.length <= 8 &&
          [
            persistentEnabled,
            persistentRevoked,
            pb.RuntimePersistentRepairState
                .RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED,
            pb.RuntimePersistentRepairState
                .RUNTIME_PERSISTENT_REPAIR_STATE_NEEDS_REVIEW
          ].contains(r.state));
      _require(r.recordRevision == r.savedRecordRevision
          ? r.state == persistentEnabled && r.changedAtUnixMs == r.savedAtUnixMs
          : true);
      r.state == persistentRevoked ? revoked++ : current++;
      if (r.hasScoped()) {
        validateScopedPersistentRecord(
            r, profileId, f.collectionEpoch, f.observedAtUnixMs, attempts);
      } else {
        _require(r.scopedRecentUses.isEmpty);
        validatePersistentRepairReview(r.reviewed, profileId);
      }
      _execution(r, f);
      for (final e in r.recentUses) {
        _require(_text(e.attemptId, 128) &&
            attempts.add(e.attemptId) &&
            e.routeSelectionKind == 'persistent' &&
            e.persistentRecordId == r.recordId &&
            e.persistentRecordRevision == r.savedRecordRevision &&
            temporaryTargetRevisionCovers(
                e.persistentRoutesEpoch, e.persistentRecordRevision) &&
            temporaryTargetRevisionCovers(
                f.collectionEpoch, e.persistentRoutesEpoch) &&
            _hash.hasMatch(e.persistentExecutionIdentitySha256) &&
            e.planIdentity == e.persistentExecutionIdentitySha256 &&
            e.planGeneration != Int64.ZERO &&
            e.temporaryRecordId.isEmpty &&
            e.temporaryRecordRevision == Int64.ZERO &&
            e.temporaryRoutesEpoch == Int64.ZERO &&
            e.temporaryExecutionIdentitySha256.isEmpty &&
            e.targetEpoch == Int64.ZERO &&
            e.targetScopeEpoch == Int64.ZERO &&
            e.targetScopeIdentity.isEmpty &&
            e.templateIdentitySha256.isEmpty &&
            !e.identityOmitted &&
            e.stage == 'settled' &&
            e.startedUnixNs > Int64.ZERO &&
            e.endedUnixNs >= e.startedUnixNs &&
            e.observedUnixNs >= e.endedUnixNs &&
            e.observedUnixNs ~/ Int64(1000000) <= f.observedAtUnixMs &&
            e.ruleIndexKnown &&
            e.ruleIndex == r.reviewed.originalRuleIndex &&
            e.ruleFingerprint == r.reviewed.originalRuleFingerprint &&
            e.candidateAdapter == r.reviewed.selectedPath &&
            e.destinationPort == r.reviewed.verifiedTarget.port &&
            e.transport == r.reviewed.verifiedTarget.protocol);
      }
    }
    _require(current <= 64 && revoked <= 128 && attempts.length <= 64);
  }
  final pb.ReadRuntimePersistentRepairsResponse facts;
  CoreStateVersionView get sourceStateVersion =>
      controlV1StateVersionView(facts.sourceStateVersion);
  static void _execution(pb.RuntimePersistentRepairRecord r,
      pb.ReadRuntimePersistentRepairsResponse f) {
    final s = r.executionStatus;
    _require([
          'unavailable',
          'pending_install',
          'confirmed_active',
          'confirmed_inactive'
        ].contains(s.state) &&
        _text(s.reasonCode, 128) &&
        s.observedAtUnixMs >= f.observedAtUnixMs &&
        s.observedAtUnixMs - f.observedAtUnixMs <= Int64(5000));
    if (s.state == 'unavailable') {
      _require(s.snapshotSha256.isEmpty &&
          s.snapshotGeneration == Int64.ZERO &&
          s.collectionEpoch == Int64.ZERO &&
          s.collectionSha256.isEmpty &&
          s.ownerEpoch.isEmpty &&
          s.recordId.isEmpty &&
          s.recordRevision == Int64.ZERO &&
          s.recordSha256.isEmpty &&
          s.executionSha256.isEmpty);
      return;
    }
    if (r.hasScoped()) {
      _require(s.snapshotSha256.isEmpty &&
          s.snapshotGeneration == Int64.ZERO &&
          s.collectionSha256.isEmpty &&
          s.executionSha256.isEmpty &&
          s.collectionEpoch != Int64.ZERO &&
          temporaryTargetRevisionCovers(f.collectionEpoch, s.collectionEpoch) &&
          _text(s.ownerEpoch, 128) &&
          s.recordId == r.recordId &&
          s.recordRevision == r.recordRevision &&
          s.recordSha256 == r.recordSha256 &&
          (s.state != 'confirmed_active' ||
              r.state == persistentEnabled &&
                  temporaryTargetRevisionCovers(
                      s.collectionEpoch, r.recordRevision)) &&
          (s.state != 'confirmed_inactive' ||
              r.state != persistentEnabled &&
                  temporaryTargetRevisionCovers(
                      s.collectionEpoch, r.recordRevision)));
      return;
    }
    _require(_hash.hasMatch(s.snapshotSha256) &&
        _hash.hasMatch(s.collectionSha256) &&
        s.snapshotGeneration != Int64.ZERO &&
        s.collectionEpoch != Int64.ZERO &&
        temporaryTargetRevisionCovers(f.collectionEpoch, s.collectionEpoch) &&
        _text(s.ownerEpoch, 128) &&
        s.recordId == r.recordId &&
        s.recordRevision == r.savedRecordRevision &&
        s.recordSha256 == r.recordSha256 &&
        (s.executionSha256.isEmpty || _hash.hasMatch(s.executionSha256)));
    if (s.state == 'confirmed_active') {
      _require(r.state == persistentEnabled &&
          temporaryTargetRevisionCovers(s.collectionEpoch, r.recordRevision) &&
          _hash.hasMatch(s.executionSha256));
    }
    if (s.state == 'confirmed_inactive') {
      _require(r.state != persistentEnabled &&
          s.executionSha256.isEmpty &&
          temporaryTargetRevisionCovers(s.collectionEpoch, r.recordRevision));
    }
  }
}
