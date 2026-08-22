import 'package:netpilot/bridge/control_v1_enhancement_grants.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/scoped_temporary_target_authorization.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/temporary_target_route_models.dart';

import '../scoped_temporary_target_core_fixture_test.dart';
import 'tunnel_status_fixtures.dart';

// Scripted UI inputs built from current source facts. This does not turn the
// deterministic Core Native port into an Android or live-network observation.
class ScopedTemporaryRoutes implements TemporaryTargetRouteClientPort {
  final previewRequests = <pb.PreviewRuntimeTemporaryTargetRouteRequest>[];
  final template = scopedTemporaryCorePair('installed-selected-preview')
      .$2
      .execute
      .previewRuntimeTemporaryTargetRoute;
  final reference = scopedTemporaryCorePair('installed-selected-preview')
      .$1
      .execute
      .previewRuntimeTemporaryTargetRoute
      .scoped;
  String readName = 'initial-review';
  Future<void> Function()? beforePreview;
  int get now => scopedTemporaryCoreRead('actual-holder-confirmed-inactive')
      .facts
      .observedAtUnixMs
      .toInt();
  String get configuration => template.scoped.grant.configurationRevision;
  String get slot => template.slotRevision;
  TargetIdentityView get target =>
      temporaryTargetIdentityView(reference.target);
  ProfileView get profile => ProfileView(
      id: template.profileId,
      sourceName: 'Current authorized YAML',
      configHash: template.scoped.grant.profileContentSha256,
      contentSha256: template.scoped.grant.profileContentSha256,
      engine: 'mihomo',
      nodes: [],
      proxyGroups: [],
      rules: [],
      warnings: []);

  @override
  Future<TemporaryTargetRoutesView> readTarget(
      String profileId, TargetIdentityView target) async {
    final value = scopedTemporaryCoreRead(readName == 'initial-review'
        ? 'actual-opaque-holder-installed'
        : readName);
    if (readName == 'initial-review') {
      // Scripted pre-Apply stage of this one installed lineage. Independent
      // first-family captures are never spliced into this UI journey.
      // Raw default PB remains unchanged and is separately verified.
      final facts = value.facts.deepCopy()
        ..slotRevision = slot
        ..records.clear()
        ..emptySlotExecutionStatus =
            pb.RuntimeTemporaryTargetRouteExecutionStatus(
                state: pb.RuntimeTemporaryTargetExecutionState
                    .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE,
                observedAtUnixMs: value.facts.observedAtUnixMs,
                reasonCode: 'ui_initial_slot_unavailable');
      return TemporaryTargetRoutesView(value.selector, facts);
    }
    return value;
  }

  @override
  Future<TemporaryTargetRoutesView> readRecord(
          String profileId, String recordId) async =>
      scopedTemporaryCoreRead(readName == 'initial-review'
          ? 'actual-opaque-holder-installed'
          : readName);
  @override
  Future<TemporaryTargetRoutesView> readProfile(String profileId) =>
      throw UnimplementedError();
  @override
  Future<TemporaryTargetPreviewView> preview(
      pb.PreviewRuntimeTemporaryTargetRouteRequest request) async {
    previewRequests.add(request.deepCopy()..freeze());
    await beforePreview?.call();
    if (request.comparisonReference.isNotEmpty) {
      throw StateError('Scripted port has no separately authorized comparison');
    }
    final facts = template.deepCopy();
    facts.durationSeconds =
        request.durationSeconds == 0 ? 900 : request.durationSeconds;
    if (request.selectedCandidateReference.isEmpty) {
      facts.scoped.clearSelectedCandidate();
      facts.clearPreviewId();
      facts.clearPreviewSha256();
      facts.clearPreviewValidUntilUnixMs();
    }
    return TemporaryTargetPreviewView(request, facts);
  }
}

class ScopedTemporaryGrants implements EnhancementGrantClientPort {
  ScopedTemporaryGrants(this.routes) {
    final context = routes.template.scoped;
    final original = context.candidates.firstWhere(
        (c) => c.candidateReference == context.originalCandidateReference);
    final rule = pb.EnhancementGrantRuleBinding(
        ruleSpace: context.ruleSpace,
        bindingOrdinal: context.bindingOrdinal,
        ruleFingerprint: context.ruleFingerprint,
        kind: 'DOMAIN',
        value: context.target.value,
        originalAdapterType:
            original.direction == 'direct' ? 'direct' : 'group',
        originalAdapter: context.originalAdapter,
        originalAdapterSha256: context.ruleFingerprint);
    owner = pb.EnhancementGrantSlot(
        profileId: routes.profile.id,
        scopeSha256: context.grant.scopeSha256,
        revision: context.grant.recordRevision,
        desiredState: 'active',
        reason: 'explicit_confirm',
        slotRevision: context.grant.slotRevision,
        record: pb.EnhancementGrantRecord(
            schemaVersion: 1,
            recordId: context.grant.recordId,
            revision: context.grant.recordRevision,
            identitySha256: context.grant.recordSha256,
            source: pb.EnhancementGrantSource(
                profileId: routes.profile.id,
                contentSha256: context.grant.profileContentSha256,
                configurationRevision: routes.configuration),
            scope: pb.EnhancementGrantScope(
                target: pb.EnhancementGrantTargetBinding(
                    kind: context.target.kind,
                    value: context.target.value,
                    port: context.target.port,
                    protocol: context.target.protocol,
                    family: context.target.family,
                    rule: rule)),
            permissions: pb.EnhancementGrantPermissions(
                withinOriginalGroup: true,
                directToProxy: false,
                proxyToDirect: false,
                activeProbe: false,
                hedge: false),
            origin: 'explicit_review_confirm',
            reviewSha256: context.grant.scopeSha256,
            createdAtUnixMs: context.grant.issuedAtUnixMs));
    slots = [owner];
  }
  final ScopedTemporaryRoutes routes;
  late pb.EnhancementGrantSlot owner;
  late List<pb.EnhancementGrantSlot> slots;
  int choicesCalls = 0, readCalls = 0;
  bool observationAvailable = true;
  pb.ReadEnhancementGrantChoicesRequest? lastChoices;
  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profileId) async {
    readCalls++;
    return pb.ReadEnhancementGrantsResponse(
        profileId: profileId,
        sourceStateVersion: routes.reference.expectedStateVersion,
        configurationRevision: routes.configuration,
        collectionRevision: routes.template.scoped.grant.collectionRevision,
        slots: slots);
  }

  @override
  Future<pb.ReadEnhancementGrantChoicesResponse> choices(
      pb.ReadEnhancementGrantChoicesRequest request) async {
    choicesCalls++;
    lastChoices = request.deepCopy()..freeze();
    final context = routes.template.scoped;
    final targets = observationAvailable
        ? [
            pb.EnhancementGrantTargetChoice(
                observationRef: routes.reference.observationReference,
                target: routes.reference.target,
                rule: pb.EnhancementGrantRuleChoice(
                    ruleSpace: context.ruleSpace,
                    bindingOrdinal: context.bindingOrdinal,
                    ruleIndex: context.actualRuleIndex,
                    ruleFingerprint: context.ruleFingerprint,
                    originalAdapter: context.originalAdapter,
                    adapterKind: 'group',
                    adapterIsGroup: true),
                issuedAtUnixMs: context.originalObservedAtUnixMs,
                validUntilUnixMs: context.observationValidUntilUnixMs)
          ]
        : <pb.EnhancementGrantTargetChoice>[];
    return pb.ReadEnhancementGrantChoicesResponse(
        profileId: request.profileId,
        sourceStateVersion: routes.reference.expectedStateVersion,
        configurationRevision: routes.configuration,
        catalogIdentitySha256: routes.reference.catalogIdentitySha256,
        kind:
            pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET,
        targetReviewSupported: true,
        targets: targets,
        nextOffset: targets.length,
        totalChoices: targets.length,
        choicesRevision: context.grant.scopeSha256);
  }

  TemporaryTargetAuthoritySource get loadSource => () async => (
        config: RuntimeConfigView(
            profileId: routes.profile.id,
            stateVersion: CoreStateVersionView(
                lineage: routes.reference.expectedStateVersion.lineage,
                generation:
                    routes.reference.expectedStateVersion.generation.toInt()),
            configurationRevision: routes.configuration,
            runtimePolicy: RuntimePolicyView(
                enabled: false,
                candidatePaths: [],
                strategy: 'balanced',
                logLevel: 'error',
                cacheTtlSeconds: 600,
                suspectThreshold: 2,
                probeTimeoutMs: 1000,
                probeExpected: 'auto',
                bandwidthBytes: 524288),
            availablePaths: [],
            ruleOverlays: [],
            decisionCache: [],
            observations: [],
            observationTotal: 0,
            metricSamples: [],
            metricSampleTotal: 0),
        tunnel: tunnelStatusFixture(
            state: TunnelLifecycleStateView.running,
            profileId: routes.profile.id,
            monitor: RuntimeMonitorStatusView(
                connectionState: RuntimeMonitorConnectionStateView.connected,
                routeAuthoritySource: RouteAuthoritySourceView(
                    profileId: routes.profile.id,
                    ownerEpoch:
                        routes.template.scoped.grant.publication.ownerEpoch,
                    artifactSha256: routes
                        .template.scoped.grant.publication.artifactSha256)))
      );
  @override
  Future<pb.EnhancementGrantReview> preview(
          pb.PreviewEnhancementGrantRequest r) =>
      throw StateError('Temporary UI cannot create permissions implicitly');
  @override
  PreparedEnhancementGrantMutation prepare(pb.ExecuteRequest r) =>
      throw StateError('Temporary UI cannot confirm permissions implicitly');
  @override
  Future<pb.EnhancementGrantMutationResponse> send(
          PreparedEnhancementGrantMutation r,
          {required Future<void> Function() persistBeforeSend}) =>
      throw UnimplementedError();
  @override
  Future<pb.QueryMutationResponse> query(PreparedEnhancementGrantMutation r) =>
      throw UnimplementedError();
}
