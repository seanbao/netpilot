import 'package:fixnum/fixnum.dart';

import 'control_v1_enhancement_grants.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'models.dart';
import 'target_evidence_models.dart';
import 'temporary_target_route_models.dart';

typedef TemporaryTargetAuthoritySource
    = Future<({RuntimeConfigView config, TunnelStatusView tunnel})> Function();

class TemporaryTargetAuthorizationUnavailable implements Exception {
  const TemporaryTargetAuthorizationUnavailable(this.reason);
  final String reason;
}

/// Resolves references through the existing public authorization reads. Labels
/// identify display context only; Core independently resolves the retained
/// observation, exact owner and prepared branch when previewing.
Future<pb.RuntimeTemporaryTargetScopedReference>
    readTemporaryTargetScopedReference({
  required EnhancementGrantClientPort client,
  required TemporaryTargetAuthoritySource loadSource,
  required ProfileView profile,
  required TargetIdentityView target,
  required String configurationRevision,
  required int Function() nowMs,
}) async {
  final startedAt = nowMs();
  final source = await loadSource();
  final authority = source.tunnel.runtime.monitor?.routeAuthoritySource;
  if (source.config.profileId != profile.id ||
      source.config.configurationRevision != configurationRevision ||
      source.tunnel.lifecycle.state != TunnelLifecycleStateView.running ||
      authority == null ||
      authority.profileId != profile.id) {
    throw const TemporaryTargetAuthorizationUnavailable('source');
  }
  final identity = temporaryTargetIdentityProto(target);
  final choices = await client.choices(pb.ReadEnhancementGrantChoicesRequest(
      profileId: profile.id,
      expectedStateVersion: common.StateVersion(
          lineage: source.config.stateVersion.lineage,
          generation: Int64(source.config.stateVersion.generation)),
      expectedConfigurationRevision: configurationRevision,
      expectedArtifactSha256: authority.artifactSha256,
      expectedOwnerEpoch: authority.ownerEpoch,
      kind: pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET,
      target: identity,
      limit: 128));
  // A native observed-match capture may be minted during the choices read.
  // Judge returned facts against a fresh clock sample, never the entry time.
  final observedAt = nowMs();
  if (observedAt < startedAt) {
    throw const TemporaryTargetAuthorizationUnavailable('source');
  }
  if (!choices.targetReviewSupported ||
      choices.nextOffset != choices.totalChoices) {
    throw const TemporaryTargetAuthorizationUnavailable('observation');
  }
  final observations = choices.targets
      .where((t) =>
          t.target == identity &&
          t.issuedAtUnixMs <= Int64(observedAt) &&
          t.validUntilUnixMs > Int64(observedAt))
      .toList();
  if (observations.isEmpty) {
    throw const TemporaryTargetAuthorizationUnavailable('observation');
  }
  observations.sort((a, b) => b.issuedAtUnixMs.compareTo(a.issuedAtUnixMs));
  final observation = observations.first;
  if (observations.any((t) =>
      t.rule.ruleSpace != observation.rule.ruleSpace ||
      t.rule.bindingOrdinal != observation.rule.bindingOrdinal ||
      t.rule.ruleFingerprint != observation.rule.ruleFingerprint ||
      t.rule.originalAdapter != observation.rule.originalAdapter)) {
    throw const TemporaryTargetAuthorizationUnavailable('conflicting_owner');
  }
  final desired = await client.read(profile.id);
  final completedAt = nowMs();
  if (completedAt < observedAt) {
    throw const TemporaryTargetAuthorizationUnavailable('source');
  }
  if (observation.issuedAtUnixMs > Int64(completedAt) ||
      observation.validUntilUnixMs <= Int64(completedAt)) {
    throw const TemporaryTargetAuthorizationUnavailable('observation');
  }
  if (desired.configurationRevision != configurationRevision ||
      desired.sourceStateVersion != choices.sourceStateVersion) {
    throw const TemporaryTargetAuthorizationUnavailable('source');
  }
  bool targetOwner(pb.EnhancementGrantSlot s) {
    final t = s.record.scope.target;
    return s.record.scope.hasTarget() &&
        t.kind == identity.kind &&
        t.value == identity.value &&
        t.port == identity.port &&
        t.protocol == identity.protocol &&
        t.family == identity.family;
  }

  bool ruleOwner(pb.EnhancementGrantSlot s) {
    final r = s.record.scope.rule;
    return s.record.scope.hasRule() &&
        r.ruleSpace == observation.rule.ruleSpace &&
        r.bindingOrdinal == observation.rule.bindingOrdinal &&
        r.ruleFingerprint == observation.rule.ruleFingerprint;
  }

  var owners = desired.slots.where(targetOwner).toList();
  if (owners.isEmpty) owners = desired.slots.where(ruleOwner).toList();
  if (owners.isEmpty && observation.rule.adapterIsGroup) {
    owners = desired.slots
        .where((s) =>
            s.record.scope.hasGroup() &&
            s.record.scope.group.name == observation.rule.originalAdapter)
        .toList();
  }
  final currentOwners = owners.where((owner) {
    final record = owner.record;
    return owner.desiredState == 'active' &&
        record.origin == 'explicit_review_confirm' &&
        record.source.contentSha256 == profile.contentSha256 &&
        record.source.configurationRevision == configurationRevision &&
        (record.expiresAtUnixMs == Int64.ZERO ||
            record.expiresAtUnixMs > Int64(completedAt));
  }).toList();
  // Retained inactive history cannot hide one newly confirmed owner. The
  // higher scope was already chosen above: no eligible TARGET owner still
  // fails here and never borrows a RULE/GROUP permission.
  if (currentOwners.length != 1) {
    throw TemporaryTargetAuthorizationUnavailable(
        currentOwners.isEmpty ? 'authorization' : 'conflicting_owner');
  }
  final owner = currentOwners.single;
  final record = owner.record;
  if (record.scope.hasTarget()) {
    final r = record.scope.target.rule;
    if (r.ruleSpace != observation.rule.ruleSpace ||
        r.bindingOrdinal != observation.rule.bindingOrdinal ||
        r.ruleFingerprint != observation.rule.ruleFingerprint ||
        r.originalAdapter != observation.rule.originalAdapter) {
      throw const TemporaryTargetAuthorizationUnavailable('conflicting_owner');
    }
  }
  return pb.RuntimeTemporaryTargetScopedReference(
      expectedStateVersion: choices.sourceStateVersion,
      catalogIdentitySha256: choices.catalogIdentitySha256,
      observationReference: observation.observationRef,
      target: identity,
      grantRecordId: record.recordId,
      grantRecordRevision: record.revision,
      grantRecordSha256: record.identitySha256,
      grantSlotRevision: owner.slotRevision)
    ..freeze();
}
