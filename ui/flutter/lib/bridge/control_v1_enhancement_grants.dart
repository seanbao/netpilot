import 'dart:convert';
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'control_v1_adapters.dart';
import 'control_v1_daily_use.dart';
import 'control_v1_errors.dart';
import 'control_v1_go_json.dart';
import 'control_v1_enhancement_target_cache.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;

abstract interface class EnhancementGrantClientProvider {
  EnhancementGrantClientPort? get enhancementGrants;
}

abstract interface class EnhancementGrantClientPort {
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId);
  Future<pb.ReadEnhancementGrantChoicesResponse> choices(
      pb.ReadEnhancementGrantChoicesRequest request);
  Future<pb.EnhancementGrantReview> preview(
      pb.PreviewEnhancementGrantRequest request);
  PreparedEnhancementGrantMutation prepare(pb.ExecuteRequest request);
  Future<pb.EnhancementGrantMutationResponse> send(
      PreparedEnhancementGrantMutation prepared,
      {required Future<void> Function() persistBeforeSend});
  Future<pb.QueryMutationResponse> query(
      PreparedEnhancementGrantMutation prepared);
}

final _grantHash = RegExp(r'^sha256:[0-9a-f]{64}$');
bool _grantText(String value, [int limit = 256]) =>
    value.isNotEmpty &&
    value == value.trim() &&
    utf8.encode(value).length <= limit &&
    !RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(value);
void _check(bool ok) {
  if (!ok) {
    throw const NetPilotControlV1Exception(
        'Enhancement grant response or reference is invalid');
  }
}

void validateEnhancementGrantScope(pb.EnhancementGrantScope scope) {
  void group(pb.EnhancementGrantGroupBinding g) => _check(_grantText(g.name) &&
      _grantHash.hasMatch(g.semanticSha256) &&
      _grantHash.hasMatch(g.memberSetSha256));
  void rule(pb.EnhancementGrantRuleBinding r) {
    _check(_grantText(r.ruleSpace) &&
        _grantHash.hasMatch(r.ruleFingerprint) &&
        _grantText(r.kind, 64) &&
        utf8.encode(r.value).length <= 4096 &&
        {'group', 'node', 'direct'}.contains(r.originalAdapterType) &&
        _grantText(r.originalAdapter) &&
        _grantHash.hasMatch(r.originalAdapterSha256));
    if (r.hasOriginalGroup()) group(r.originalGroup);
  }

  _check([scope.hasGroup(), scope.hasRule(), scope.hasTarget()]
          .where((v) => v)
          .length ==
      1);
  if (scope.hasGroup()) group(scope.group);
  if (scope.hasRule()) rule(scope.rule);
  if (scope.hasTarget()) {
    final t = scope.target;
    enhancementCacheTargetView(pb.RuntimeTargetIdentity(
        kind: t.kind,
        value: t.value,
        port: t.port,
        protocol: t.protocol,
        family: t.family));
    _check(t.hasRule());
    rule(t.rule);
  }
}

void validateEnhancementGrantPermissions(pb.EnhancementGrantPermissions p) {
  _check(p.hasWithinOriginalGroup() &&
      p.hasDirectToProxy() &&
      p.hasProxyToDirect() &&
      p.hasActiveProbe() &&
      p.hasHedge() &&
      (!p.backgroundHandshake ||
          p.activeProbe &&
              (p.proxyToDirect ||
                  p.directToProxy && p.otherGroups.length == 1)) &&
      p.otherGroups.length <= 16 &&
      p.otherGroups.map((g) => g.name).toSet().length == p.otherGroups.length);
  for (final g in p.otherGroups) {
    _check(_grantText(g.name) &&
        _grantHash.hasMatch(g.semanticSha256) &&
        _grantHash.hasMatch(g.memberSetSha256));
  }
}

void validateEnhancementGrantReview(pb.EnhancementGrantReview v) {
  _check(_grantText(v.profileId) &&
      _grantText(v.reviewId) &&
      [
        v.reviewSha256,
        v.configurationRevision,
        v.collectionRevision,
        v.slotRevision,
        v.scopeSha256
      ].every(_grantHash.hasMatch) &&
      v.validUntilUnixMs > Int64.ZERO &&
      v.validUntilUnixMs <= Int64(8640000000000000) &&
      v.hasScope() &&
      v.hasPermissions() &&
      v.writeToBuffer().length <= 28 * 1024);
  validateEnhancementGrantScope(v.scope);
  validateEnhancementGrantPermissions(v.permissions);
}

void validateEnhancementGrantRecord(
    pb.EnhancementGrantRecord v, String profileId,
    {bool allowHistoricalSource = false}) {
  _check(v.hasSource() &&
      _grantText(v.source.profileId) &&
      (allowHistoricalSource || v.source.profileId == profileId) &&
      _grantText(v.recordId) &&
      v.revision != Int64.ZERO &&
      _grantHash.hasMatch(v.identitySha256) &&
      _grantHash.hasMatch(v.source.contentSha256) &&
      _grantHash.hasMatch(v.source.configurationRevision) &&
      v.hasScope() &&
      v.hasPermissions() &&
      v.expiresAtUnixMs >= Int64.ZERO &&
      v.expiresAtUnixMs <= Int64(8640000000000000) &&
      v.writeToBuffer().length <= 28 * 1024);
  validateEnhancementGrantScope(v.scope);
  validateEnhancementGrantPermissions(v.permissions);
}

String enhancementGrantMutationFingerprint(pb.ExecuteRequest request) {
  const q = goControlV1JsonString;
  String canonical;
  if (request.hasConfirmEnhancementGrant()) {
    final c = request.confirmEnhancementGrant;
    _check(_grantText(c.profileId) &&
        _grantText(c.reviewId) &&
        [c.reviewSha256, c.expectedCollectionRevision, c.expectedSlotRevision]
            .every(_grantHash.hasMatch));
    canonical =
        '{"expected_collection_revision":${q(c.expectedCollectionRevision)},"expected_slot_revision":${q(c.expectedSlotRevision)},"profile_id":${q(c.profileId)},"review_id":${q(c.reviewId)},"review_sha256":${q(c.reviewSha256)}}';
  } else {
    _check(request.hasRevokeEnhancementGrant());
    final c = request.revokeEnhancementGrant;
    _check(_grantText(c.profileId) &&
        _grantText(c.recordId) &&
        c.expectedRecordRevision != Int64.ZERO &&
        [
          c.expectedRecordSha256,
          c.expectedCollectionRevision,
          c.expectedSlotRevision
        ].every(_grantHash.hasMatch));
    canonical =
        '{"expected_collection_revision":${q(c.expectedCollectionRevision)},"expected_record_revision":${c.expectedRecordRevision.toStringUnsigned()},"expected_record_sha256":${q(c.expectedRecordSha256)},"expected_slot_revision":${q(c.expectedSlotRevision)},"profile_id":${q(c.profileId)},"record_id":${q(c.recordId)}}';
  }
  return 'sha256:${sha256.convert(utf8.encode(canonical))}';
}

common.Operation enhancementGrantMutationOperation(pb.ExecuteRequest request) =>
    request.hasConfirmEnhancementGrant()
        ? common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT
        : common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT;

class PreparedEnhancementGrantMutation {
  PreparedEnhancementGrantMutation(pb.ExecuteRequest command, this.handle)
      : command = command.deepCopy()..freeze() {
    validate();
  }
  final pb.ExecuteRequest command;
  final NetPilotMutationHandle handle;
  void validate() {
    final r = handle.toProto();
    final m = RegExp(r'^m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$')
        .firstMatch(r.logicalId);
    _check(m != null &&
        m.group(3) != '0' * 32 &&
        int.tryParse(m.group(1)!) == handle.createdUnixMs &&
        int.tryParse(m.group(2)!) == handle.expiresUnixMs &&
        handle.createdUnixMs > 0 &&
        handle.expiresUnixMs > handle.createdUnixMs &&
        handle.expiresUnixMs - handle.createdUnixMs <=
            30 * 24 * 60 * 60 * 1000 &&
        handle.operation == enhancementGrantMutationOperation(command) &&
        handle.payloadFingerprint ==
            enhancementGrantMutationFingerprint(command));
  }
}

/// Uses the existing negotiated binary lane and durable Core journal. Desired
/// metadata is deliberately not presented as native execution or traffic success.
class ControlV1EnhancementGrantClient implements EnhancementGrantClientPort {
  ControlV1EnhancementGrantClient(this._execute, {required this.prepareHandle});
  final DailyUseExecute _execute;
  final NetPilotMutationHandle Function(common.Operation, String) prepareHandle;
  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId) async {
    final v = (await _execute(
            common.Operation.OPERATION_READ_ENHANCEMENT_GRANTS,
            pb.ExecuteRequest(
                readEnhancementGrants:
                    pb.ReadEnhancementGrantsRequest(profileId: profileId)),
            pb.ExecuteResponse_Result.readEnhancementGrants))
        .readEnhancementGrants;
    _check(v.profileId == profileId &&
        v.hasSourceStateVersion() &&
        _grantHash.hasMatch(v.configurationRevision) &&
        _grantHash.hasMatch(v.collectionRevision) &&
        v.slots.length <= 192);
    controlV1StateVersionView(v.sourceStateVersion);
    for (final s in v.slots) {
      _check(s.profileId == profileId &&
          _grantHash.hasMatch(s.scopeSha256) &&
          _grantHash.hasMatch(s.slotRevision) &&
          s.hasRecord() &&
          const {
            'active',
            'needs_review',
            'imported_pending_review',
            'revoked',
            'expired'
          }.contains(s.desiredState) &&
          _grantText(s.record.source.profileId) &&
          (s.desiredState != 'active' ||
              s.record.source.profileId == profileId) &&
          s.record.revision != Int64.ZERO &&
          _grantHash.hasMatch(s.record.identitySha256));
      // Validate immutable history against its own provenance; active consent is fenced above.
      validateEnhancementGrantRecord(s.record, profileId,
          allowHistoricalSource: s.desiredState != 'active');
    }
    return v.deepCopy()..freeze();
  }

  @override
  Future<pb.ReadEnhancementGrantChoicesResponse> choices(
      pb.ReadEnhancementGrantChoicesRequest r) async {
    final target = r.kind ==
        pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET;
    // References come from the typed current Host observation; native/Core
    // independently retain and validate the actual source, never these labels.
    _check(RegExp(r'^rm1:[0-9a-f]{32}:[1-9][0-9]{0,18}$')
            .hasMatch(r.expectedOwnerEpoch) &&
        _grantHash.hasMatch(r.expectedArtifactSha256) &&
        r.limit > 0 &&
        r.limit <= 128 &&
        r.hasExpectedStateVersion() &&
        (!r.hasTarget() || target) &&
        (!r.hasExpectedChoicesRevision() ||
            target && _grantHash.hasMatch(r.expectedChoicesRevision)) &&
        (!target || r.offset == 0 || r.hasExpectedChoicesRevision()));
    controlV1StateVersionView(r.expectedStateVersion);
    if (r.hasTarget()) enhancementCacheTargetView(r.target);
    final v = (await _execute(
            common.Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES,
            pb.ExecuteRequest(readEnhancementGrantChoices: r),
            pb.ExecuteResponse_Result.readEnhancementGrantChoices))
        .readEnhancementGrantChoices;
    _check(v.profileId == r.profileId &&
        v.kind == r.kind &&
        v.configurationRevision == r.expectedConfigurationRevision &&
        v.hasSourceStateVersion() &&
        controlV1StateVersionView(v.sourceStateVersion)
            .covers(controlV1StateVersionView(r.expectedStateVersion)) &&
        _grantHash.hasMatch(v.catalogIdentitySha256) &&
        v.groups.length + v.rules.length + v.targets.length <= r.limit &&
        v.totalChoices <=
            (r.kind ==
                    pb.EnhancementGrantChoiceKind
                        .ENHANCEMENT_GRANT_CHOICE_KIND_RULE
                ? 32768
                : 4096) &&
        v.nextOffset ==
            r.offset + v.groups.length + v.rules.length + v.targets.length &&
        v.nextOffset <= v.totalChoices &&
        (v.nextOffset == v.totalChoices ||
            v.groups.isNotEmpty ||
            v.rules.isNotEmpty ||
            v.targets.isNotEmpty));
    if (target) {
      _check(v.groups.isEmpty &&
          v.rules.isEmpty &&
          _grantHash.hasMatch(v.choicesRevision) &&
          (!r.hasExpectedChoicesRevision() ||
              v.choicesRevision == r.expectedChoicesRevision) &&
          (v.targetReviewSupported || v.targets.isEmpty) &&
          v.targets.map((t) => t.observationRef).toSet().length ==
              v.targets.length);
      for (final t in v.targets) {
        _check(_grantText(t.observationRef) &&
            t.hasTarget() &&
            t.hasRule() &&
            t.issuedAtUnixMs > Int64.ZERO &&
            t.validUntilUnixMs > t.issuedAtUnixMs &&
            t.validUntilUnixMs <= Int64(8640000000000000) &&
            _grantText(t.rule.ruleSpace) &&
            _grantHash.hasMatch(t.rule.ruleFingerprint) &&
            _grantText(t.rule.originalAdapter) &&
            (!r.hasTarget() || t.target == r.target));
        enhancementCacheTargetView(t.target);
      }
    } else {
      _check(v.targets.isEmpty);
    }
    return v.deepCopy()..freeze();
  }

  @override
  Future<pb.EnhancementGrantReview> preview(
      pb.PreviewEnhancementGrantRequest r) async {
    final p = r.permissions;
    _check(r.hasPermissions() &&
        p.hasWithinOriginalGroup() &&
        p.hasDirectToProxy() &&
        p.hasProxyToDirect() &&
        p.hasActiveProbe() &&
        p.hasHedge() &&
        [r.hasGroup(), r.hasRule(), r.hasTarget()].where((v) => v).length ==
            1 &&
        (!p.backgroundHandshake ||
            p.activeProbe &&
                (p.proxyToDirect ||
                    p.directToProxy && p.otherGroupNames.length == 1)) &&
        p.otherGroupNames.length <= 16 &&
        p.otherGroupNames.toSet().length == p.otherGroupNames.length &&
        p.otherGroupNames.every(_grantText));
    if (r.hasTarget()) {
      _check(r.target.hasTarget() && _grantText(r.target.observationRef));
      enhancementCacheTargetView(r.target.target);
    }
    final v = (await _execute(
            common.Operation.OPERATION_PREVIEW_ENHANCEMENT_GRANT,
            pb.ExecuteRequest(previewEnhancementGrant: r),
            pb.ExecuteResponse_Result.previewEnhancementGrant))
        .previewEnhancementGrant
        .review;
    _check(v.profileId == r.profileId &&
        v.reviewId.isNotEmpty &&
        [v.reviewSha256, v.scopeSha256, v.slotRevision, v.collectionRevision]
            .every(_grantHash.hasMatch) &&
        v.configurationRevision == r.expectedConfigurationRevision &&
        v.validUntilUnixMs > Int64.ZERO &&
        v.hasScope() &&
        v.hasPermissions());
    validateEnhancementGrantReview(v);
    final a = v.permissions;
    _check(a.hasWithinOriginalGroup() &&
        a.hasDirectToProxy() &&
        a.hasProxyToDirect() &&
        a.hasActiveProbe() &&
        a.hasHedge() &&
        a.withinOriginalGroup == p.withinOriginalGroup &&
        a.directToProxy == p.directToProxy &&
        a.proxyToDirect == p.proxyToDirect &&
        a.activeProbe == p.activeProbe &&
        a.backgroundHandshake == p.backgroundHandshake &&
        a.hedge == p.hedge &&
        a.otherGroups.map((g) => g.name).join('\n') ==
            p.otherGroupNames.join('\n') &&
        (r.hasGroup()
            ? v.scope.hasGroup() && v.scope.group.name == r.group.groupName
            : r.hasRule()
                ? v.scope.hasRule() &&
                    v.scope.rule.bindingOrdinal == r.rule.bindingOrdinal
                : v.scope.hasTarget() &&
                    v.scope.target.kind == r.target.target.kind &&
                    v.scope.target.value == r.target.target.value &&
                    v.scope.target.port == r.target.target.port &&
                    v.scope.target.protocol == r.target.target.protocol &&
                    v.scope.target.family == r.target.target.family));
    return v.deepCopy()..freeze();
  }

  @override
  PreparedEnhancementGrantMutation prepare(pb.ExecuteRequest r) =>
      PreparedEnhancementGrantMutation(
          r,
          prepareHandle(enhancementGrantMutationOperation(r),
              enhancementGrantMutationFingerprint(r)));
  @override
  Future<pb.EnhancementGrantMutationResponse> send(
      PreparedEnhancementGrantMutation p,
      {required Future<void> Function() persistBeforeSend}) async {
    p.validate();
    await persistBeforeSend();
    final confirm = p.command.hasConfirmEnhancementGrant();
    void validate(pb.ExecuteResponse response) {
      final v = confirm
          ? response.confirmEnhancementGrant
          : response.revokeEnhancementGrant;
      final profile = confirm
          ? p.command.confirmEnhancementGrant.profileId
          : p.command.revokeEnhancementGrant.profileId;
      _check(v.hasMutation() &&
          v.mutation.ref == p.handle.toProto() &&
          v.mutation.state == common.MutationState.MUTATION_STATE_COMMITTED &&
          v.hasResult() &&
          v.result.profileId == profile &&
          v.result.recordId.isNotEmpty &&
          v.result.revision != Int64.ZERO &&
          _grantHash.hasMatch(v.result.recordSha256) &&
          _grantHash.hasMatch(v.result.slotRevision) &&
          v.result.desiredState == (confirm ? 'active' : 'revoked'));
      if (!confirm) {
        _check(v.result.recordId == p.command.revokeEnhancementGrant.recordId);
      }
    }

    final response = await _execute(
        p.handle.operation,
        p.command,
        confirm
            ? pb.ExecuteResponse_Result.confirmEnhancementGrant
            : pb.ExecuteResponse_Result.revokeEnhancementGrant,
        mutation: true,
        resumeHandle: p.handle,
        validateMutationResult: validate);
    validate(response);
    return (confirm
            ? response.confirmEnhancementGrant
            : response.revokeEnhancementGrant)
        .deepCopy()
      ..freeze();
  }

  @override
  Future<pb.QueryMutationResponse> query(
      PreparedEnhancementGrantMutation p) async {
    p.validate();
    final v = (await _execute(
            common.Operation.OPERATION_QUERY_MUTATION,
            pb.ExecuteRequest(
                queryMutation:
                    pb.QueryMutationRequest(ref: p.handle.toProto())),
            pb.ExecuteResponse_Result.queryMutation))
        .queryMutation;
    final receipt = v.receipt;
    _check(v.hasReceipt() &&
        receipt.hasRef() &&
        receipt.ref == p.handle.toProto() &&
        receipt.state != common.MutationState.MUTATION_STATE_UNSPECIFIED &&
        common.MutationState.values.contains(receipt.state));
    final committed =
        v.receipt.state == common.MutationState.MUTATION_STATE_COMMITTED;
    final rejected =
        receipt.state == common.MutationState.MUTATION_STATE_REJECTED_TERMINAL;
    final terminal = {
      common.MutationState.MUTATION_STATE_COMMITTED,
      common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      common.MutationState.MUTATION_STATE_EXPIRED,
      common.MutationState.MUTATION_STATE_OUTCOME_EVICTED
    }.contains(receipt.state);
    final profile = p.command.hasConfirmEnhancementGrant()
        ? p.command.confirmEnhancementGrant.profileId
        : p.command.revokeEnhancementGrant.profileId;
    _check(receipt.hasStateVersion() ==
            (receipt.state != common.MutationState.MUTATION_STATE_NOT_FOUND) &&
        terminal == (receipt.terminalUnixMs > Int64.ZERO) &&
        v.hasEnhancementGrant() == committed &&
        v.hasCommittedProfileId() == committed &&
        (!committed || v.committedProfileId == profile) &&
        v.hasTerminalError() == rejected &&
        !v.hasTargetClear() &&
        !v.hasTemporaryTargetRoute() &&
        !v.hasPersistentRepair() &&
        !v.hasEnhancementTargetCache());
    if (receipt.hasStateVersion()) {
      controlV1StateVersionView(receipt.stateVersion);
    }
    if (committed) {
      final r = v.enhancementGrant;
      _check(r.profileId == profile &&
          _grantText(r.recordId) &&
          r.revision != Int64.ZERO &&
          _grantHash.hasMatch(r.recordSha256) &&
          _grantHash.hasMatch(r.slotRevision) &&
          r.collectionEpoch != Int64.ZERO &&
          r.desiredState ==
              (p.command.hasConfirmEnhancementGrant() ? 'active' : 'revoked') &&
          (p.command.hasConfirmEnhancementGrant() ||
              r.recordId == p.command.revokeEnhancementGrant.recordId));
    }
    if (rejected) {
      final e = v.terminalError;
      _check(e.code != common.ErrorCode.ERROR_CODE_UNSPECIFIED &&
          common.ErrorCode.values.contains(e.code) &&
          e.origin != common.ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED &&
          common.ErrorOrigin.values.contains(e.origin) &&
          e.message.trim().isNotEmpty &&
          !e.retryable);
    }
    return v.deepCopy()..freeze();
  }
}
