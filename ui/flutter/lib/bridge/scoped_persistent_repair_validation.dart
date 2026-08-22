import 'dart:convert';
import 'dart:io';
import 'package:fixnum/fixnum.dart';
import 'package:crypto/crypto.dart';
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'persistent_repair_models.dart';
import 'control_v1_temporary_target_contract.dart';
import 'scoped_temporary_target_validation.dart';

final _hash = RegExp(r'^sha256:[0-9a-f]{64}$');
final _rawHash = RegExp(r'^[0-9a-f]{64}$');
String _goJson(Object value) => jsonEncode(value)
    .replaceAll('&', r'\u0026')
    .replaceAll('<', r'\u003c')
    .replaceAll('>', r'\u003e')
    .replaceAll('\u2028', r'\u2028')
    .replaceAll('\u2029', r'\u2029');
// A content check only, never a capability or Native actor lookup key.
String scopedPersistentRecipeIdentity(pb.RuntimeScopedPersistentPathRecipe v) {
  Map<String, Object> role(pb.RuntimeScopedPersistentRouteRole r) => {
        'source_kind': r.sourceKind,
        'name': r.name,
        'kind': r.kind,
        if (r.configurationSha256.isNotEmpty)
          'configuration_sha256': r.configurationSha256,
        'semantic_sha256': r.semanticSha256,
        if (r.memberSetSha256.isNotEmpty)
          'member_set_sha256': r.memberSetSha256,
        if (r.providerName.isNotEmpty) 'provider_name': r.providerName
      };
  return 'sha256:${sha256.convert(utf8.encode(_goJson({
        'Domain': 'netpilot-scoped-persistent-path-v1',
        'Recipe': {
          'schema_version': v.schemaVersion,
          'kind': v.kind,
          'original_root': role(v.originalRoot),
          'selected_root': role(v.selectedRoot),
          if (v.hasFirstMember()) 'first_member': role(v.firstMember),
          'nested_behavior': v.nestedBehavior,
          'original_direction': v.originalDirection,
          'selected_direction': v.selectedDirection,
          'identity_sha256': ''
        }
      })))}';
}

String _httpIdentity(pb.RuntimeScopedPersistentEvidence e) {
  final t = e.target, h = e.httpContract;
  return sha256
      .convert(utf8.encode(_goJson({
        'Target': {
          'kind': t.kind,
          'value': t.value,
          'port': t.port,
          'protocol': t.protocol,
          'family': t.family
        },
        'Method': 'GET',
        'Contract': {
          'id': '',
          'path': h.path,
          'status_code': h.statusCode,
          'body_sha256': h.bodySha256,
          'body_limit': h.bodyLimit
        }
      })))
      .toString();
}

bool _text(String v, [int max = 256]) =>
    v.isNotEmpty &&
    v.trim() == v &&
    utf8.encode(v).length <= max &&
    !RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(v);
void _require(bool ok) {
  if (!ok) {
    throw const FormatException(
        'scoped persistent repair is invalid or miscorrelated');
  }
}

// Detached roles and recipes describe configuration, never runtime actors.
void validateScopedPersistentRecipe(pb.RuntimeScopedPersistentPathRecipe v) {
  validateScopedTemporaryTargetKnownFields(v);
  void role(pb.RuntimeScopedPersistentRouteRole r) {
    _require(_text(r.name, 512) &&
        !{'REJECT', 'REJECT-DROP', 'PASS'}.contains(r.name) &&
        _text(r.kind, 64) &&
        _hash.hasMatch(r.semanticSha256) &&
        (r.configurationSha256.isEmpty ||
            _hash.hasMatch(r.configurationSha256)) &&
        (r.memberSetSha256.isEmpty || _hash.hasMatch(r.memberSetSha256)) &&
        (r.sourceKind == 'builtin'
            ? r.name == 'DIRECT' && r.providerName.isEmpty
            : r.sourceKind == 'configured'
                ? r.providerName.isEmpty
                : r.sourceKind == 'provider' &&
                    _text(r.providerName) &&
                    _hash.hasMatch(r.configurationSha256)));
  }

  _require(v.schemaVersion == 1 &&
      v.hasOriginalRoot() &&
      v.hasSelectedRoot() &&
      v.nestedBehavior == 'native' &&
      v.identitySha256 == scopedPersistentRecipeIdentity(v) &&
      {'direct', 'proxy'}.contains(v.originalDirection) &&
      {'direct', 'proxy'}.contains(v.selectedDirection));
  role(v.originalRoot);
  role(v.selectedRoot);
  if (v.kind == 'original_group_member') {
    _require(v.hasFirstMember() &&
        v.originalRoot == v.selectedRoot &&
        _hash.hasMatch(v.originalRoot.memberSetSha256));
    role(v.firstMember);
  } else {
    _require(v.kind == 'native_root' &&
        !v.hasFirstMember() &&
        v.originalRoot != v.selectedRoot);
  }
}

String scopedPersistentRecipeLabel(pb.RuntimeScopedPersistentPathRecipe v) =>
    v.hasFirstMember()
        ? '${v.selectedRoot.name} → ${v.firstMember.name} (native)'
        : '${v.selectedRoot.name} (native)';
pb.RuntimePersistentRepairScope persistentRecordScope(
        pb.RuntimePersistentRepairRecord v) =>
    v.hasScoped() ? v.scoped.reviewed.scope : v.reviewed.scope;
pb.RuntimeTargetIdentity persistentRecordTarget(
        pb.RuntimePersistentRepairRecord v) =>
    v.hasScoped()
        ? v.scoped.reviewed.evidence.target
        : v.reviewed.verifiedTarget;
String persistentRecordPathLabel(pb.RuntimePersistentRepairRecord v) =>
    v.hasScoped()
        ? scopedPersistentRecipeLabel(v.scoped.reviewed.recipe)
        : v.reviewed.selectedPath;

void validateScopedPersistentPermissions(
    pb.RuntimeScopedPersistentPermissions p,
    pb.RuntimeScopedPersistentPathRecipe recipe) {
  _require(p.withinOriginalGroup == (recipe.kind == 'original_group_member') &&
      p.allowSelectedOtherRoot == (recipe.kind == 'native_root') &&
      p.directToProxy ==
          (recipe.originalDirection == 'direct' &&
              recipe.selectedDirection == 'proxy') &&
      p.proxyToDirect ==
          (recipe.originalDirection == 'proxy' &&
              recipe.selectedDirection == 'direct'));
}

void validateScopedPersistentPreviewRequest(
    pb.PreviewRuntimePersistentRepairRequest v) {
  validateScopedTemporaryTargetKnownFields(v);
  _require(!v.hasObservation() &&
      !v.hasSelectedPath() &&
      v.comparisonIdentitySha256.isEmpty &&
      _text(v.profileId, 128) &&
      _hash.hasMatch(v.expectedConfigurationRevision) &&
      _hash.hasMatch(v.expectedCollectionRevision) &&
      _text(v.comparisonReference) &&
      _text(v.selectedCandidateReference) &&
      v.hasPersistentPermissions());
  if (v.hasScoped()) {
    validateScopedTemporaryTargetPreviewRequest(
        pb.PreviewRuntimeTemporaryTargetRouteRequest(
            profileId: v.profileId,
            expectedConfigurationRevision: v.expectedConfigurationRevision,
            expectedSlotRevision: v.scoped.grantSlotRevision,
            scoped: v.scoped,
            comparisonReference: v.comparisonReference,
            selectedCandidateReference: v.selectedCandidateReference));
  }
  final p = v.persistentPermissions;
  _require(p.hasWithinOriginalGroup() &&
      p.hasAllowSelectedOtherRoot() &&
      p.hasDirectToProxy() &&
      p.hasProxyToDirect());
  if (v.hasScope()) validatePersistentRepairScope(v.scope);
}

void validateScopedPersistentReview(
    pb.RuntimeScopedPersistentRepairReview v, String profile) {
  validateScopedTemporaryTargetKnownFields(v);
  _require(v.writeToBuffer().length <= 32 * 1024 &&
      v.schemaVersion == 1 &&
      v.profileId == profile &&
      _text(profile, 128) &&
      [
        v.profileContentSha256,
        v.configurationRevision,
        v.sourceBindingSha256,
        v.identitySha256
      ].every(_hash.hasMatch) &&
      v.hasRule() &&
      v.hasRecipe() &&
      v.hasScope() &&
      v.hasPermissions() &&
      v.hasEvidence() &&
      v.newConnectionsOnly &&
      v.businessCompletion == 'unconfirmed');
  final r = v.rule;
  _require(_text(r.ruleSpace, 128) &&
      _hash.hasMatch(r.ruleFingerprint) &&
      {'concrete_rule', 'profile_fallback'}.contains(r.resolutionKind) &&
      r.disposition == 'route');
  validateScopedPersistentRecipe(v.recipe);
  _require(r.originalAdapter == v.recipe.originalRoot.name);
  validateScopedPersistentPermissions(v.permissions, v.recipe);
  validatePersistentRepairScope(v.scope);
  _require(v.providerBindings.length == v.scope.addressProviders.length);
  for (var i = 0; i < v.providerBindings.length; i++) {
    _require(v.providerBindings[i].name == v.scope.addressProviders[i] &&
        _hash.hasMatch(v.providerBindings[i].contentRevision));
  }
  final e = v.evidence;
  _require(_hash.hasMatch(e.identitySha256) &&
      [
        e.comparisonReference,
        e.manualAuthorizationReference,
        e.observationReference,
        e.attemptReference,
        e.originalCandidateReference,
        e.selectedCandidateReference
      ].every(_text) &&
      e.originalCandidateReference != e.selectedCandidateReference &&
      e.hasTarget() &&
      e.hasOriginal() &&
      e.hasSelected() &&
      InternetAddress.tryParse(e.destinationIp) != null &&
      !e.destinationIp.contains('%') &&
      e.verifiedAtUnixMs > Int64.ZERO &&
      e.validUntilUnixMs > e.verifiedAtUnixMs &&
      e.validUntilUnixMs - e.verifiedAtUnixMs <= Int64(120000) &&
      v.createdAtUnixMs >= e.verifiedAtUnixMs &&
      v.reviewUntilUnixMs > v.createdAtUnixMs &&
      v.reviewUntilUnixMs <= e.validUntilUnixMs &&
      v.reviewUntilUnixMs - v.createdAtUnixMs <= Int64(30000));
  validateScopedTemporaryTargetIdentity(e.target);
  _require(e.target.kind == 'domain' && e.target.protocol == 'tcp');
  for (final r in [e.original, e.selected]) {
    _require(r.target == e.target &&
        r.contextValid &&
        r.elapsedMs <= Int64(15000) &&
        r.elapsedMs >= Int64.ZERO &&
        r.readBytes >= 0 &&
        r.readBytes <= 128 * 1024 &&
        r.writtenBytes >= 0 &&
        r.writtenBytes <= 32 * 1024 &&
        r.bodyBytes >= 0 &&
        r.bodyBytes <= 64 * 1024 + 1);
  }
  _require(e.original.path == e.originalCandidateReference &&
      e.selected.path == e.selectedCandidateReference &&
      _rawHash.hasMatch(e.selected.certificateSha256));
  final failed = e.original.layers, success = e.selected.layers;
  _require(failed.isNotEmpty &&
      failed.length <= 3 &&
      failed.last.outcome == 'failed' &&
      (failed.last.failure == 'transport_failed' ||
          failed.last.name == 'tls' &&
              failed.last.failure == 'certificate_invalid' ||
          failed.last.name == 'http' &&
              failed.last.failure == 'contract_mismatch') &&
      success.length == (e.hasHttpContract() ? 3 : 2));
  const layers = ['adapter', 'tls', 'http'];
  for (var i = 0; i < failed.length; i++) {
    _require(failed[i].name == layers[i] &&
        (i == failed.length - 1 ||
            failed[i].outcome ==
                    (i == 0 ? 'returned_connection' : 'verified') &&
                failed[i].failure.isEmpty));
  }
  for (var i = 0; i < success.length; i++) {
    _require(success[i].name == layers[i] &&
        success[i].outcome == (i == 0 ? 'returned_connection' : 'verified') &&
        success[i].failure.isEmpty);
  }
  if (e.hasHttpContract()) {
    final h = e.httpContract;
    final uri = Uri.tryParse(h.path);
    _require(h.path.startsWith('/') &&
        !h.path.startsWith('//') &&
        _text(h.path, 1024) &&
        uri != null &&
        !uri.hasQuery &&
        !uri.hasFragment &&
        !uri.hasAuthority &&
        h.statusCode >= 200 &&
        h.statusCode <= 299 &&
        _rawHash.hasMatch(h.bodySha256) &&
        h.bodyLimit > 0 &&
        h.bodyLimit <= 64 * 1024 &&
        e.selected.httpContractId == _httpIdentity(e) &&
        e.selected.httpStatus == h.statusCode &&
        e.selected.bodyComplete &&
        e.selected.bodySha256 == h.bodySha256 &&
        e.selected.bodyBytes <= h.bodyLimit);
  }
}

void validateScopedPersistentRecord(pb.RuntimePersistentRepairRecord r,
    String profile, Int64 epoch, Int64 at, Set<String> attempts) {
  _require(r.hasScoped() && !r.hasReviewed() && r.recentUses.isEmpty);
  final s = r.scoped;
  _require(s.schemaVersion == 1 &&
      s.recordId == r.recordId &&
      s.savedRevision == r.savedRecordRevision &&
      s.savedAtUnixMs == r.savedAtUnixMs &&
      s.identitySha256 == r.recordSha256 &&
      s.origin == 'explicit_persistent_review_confirm' &&
      s.hasReviewed());
  validateScopedPersistentReview(s.reviewed, profile);
  _require(s.savedAtUnixMs >= s.reviewed.createdAtUnixMs &&
      s.savedAtUnixMs < s.reviewed.reviewUntilUnixMs &&
      r.scopedRecentUses.length <= 8);
  for (final u in r.scopedRecentUses) {
    validateScopedTemporaryTargetIdentity(u.target);
    final domain = u.target.value.toLowerCase();
    final scope = s.reviewed.scope;
    // An expanded conjunctive scope may admit another domain/address. These
    // historical facts were independently admitted by Core/Native; this read
    // cannot reconstruct provider membership or current execution permission.
    final domainMatches = scope.domains.any((v) => domain == v.toLowerCase()) ||
        scope.domainSuffixes.any((v) =>
            domain == v.toLowerCase() ||
            domain.endsWith('.${v.toLowerCase()}'));
    _require(_text(u.attemptReference) &&
        attempts.add(u.attemptReference) &&
        u.recordId == r.recordId &&
        u.savedRecordRevision == r.savedRecordRevision &&
        u.recordSha256 == r.recordSha256 &&
        u.activationRevision != Int64.ZERO &&
        temporaryTargetRevisionCovers(
            u.activationRevision, u.savedRecordRevision) &&
        temporaryTargetRevisionCovers(r.recordRevision, u.activationRevision) &&
        temporaryTargetRevisionCovers(
            u.collectionEpoch, u.activationRevision) &&
        temporaryTargetRevisionCovers(epoch, u.collectionEpoch) &&
        u.rule == s.reviewed.rule &&
        u.target.kind == 'domain' &&
        domainMatches &&
        u.target.port == s.reviewed.evidence.target.port &&
        u.target.protocol == s.reviewed.evidence.target.protocol &&
        InternetAddress.tryParse(u.destinationIp) != null &&
        !u.destinationIsFakeIp &&
        u.adapterChain.isNotEmpty &&
        u.adapterChain.length <= 16 &&
        u.adapterChain.every((v) => _text(v, 512)) &&
        u.adapterChain.last == s.reviewed.recipe.selectedRoot.name &&
        u.startedAtUnixMs >= s.savedAtUnixMs &&
        u.endedAtUnixMs >= u.startedAtUnixMs &&
        u.endedAtUnixMs <= at &&
        {
          'adapter_return',
          'stream_complete',
          'stream_error',
          'adapter_error',
          'adapter_return_error'
        }.contains(u.outcome));
  }
}
