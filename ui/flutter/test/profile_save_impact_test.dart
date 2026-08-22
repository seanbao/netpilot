import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_save_impact.dart';

void main() {
  test('exact compatible impact can save without a reconcile decision', () {
    final review = profileSaveImpactReview(
      preview: _preview(
        _impact(
          newPolicySha256: _newPolicyHash,
          requiresUserDecision: false,
        ),
      ),
      currentPolicy: _builtInPolicy(),
      tunnelStatus: TunnelStatusView.stopped(),
    );

    expect(review.kind, ProfileSavePolicyImpactKind.reResolved);
    expect(review.canSave, isTrue);
    expect(review.runtimeBlocked, isFalse);
    expect(review.routingPolicyReconcile, isNull);
  });

  test('built-in re-resolution returns the exact fenced save decision', () {
    final review = profileSaveImpactReview(
      preview: _preview(
        _impact(
          newPolicySha256: _newPolicyHash,
          requiresUserDecision: true,
        ),
      ),
      currentPolicy: _builtInPolicy(manualOrder: true),
      tunnelStatus: TunnelStatusView.stopped(),
    );

    final decision = review.routingPolicyReconcile!;
    expect(review.kind, ProfileSavePolicyImpactKind.reResolved);
    expect(review.canSave, isTrue);
    expect(
      decision.kind,
      RoutingPolicyReconcileDecisionKind.acceptBuiltInResolution,
    );
    expect(decision.expectedCurrentPolicySha256, _oldPolicyHash);
    expect(decision.expectedProfileContentSha256, _newContentHash);
    expect(decision.builtInRef?.id, 'proxy-first-v1');
    expect(decision.selectedProxyPath?.name, 'AUTO');
  });

  test('custom path drift requires an explicit needs-attention acknowledgement',
      () {
    final review = profileSaveImpactReview(
      preview: _preview(
        _impact(
          compatibility: RoutingPolicyCompatibilityView.profileChanged,
          newPolicySha256: _newPolicyHash,
          requiresUserDecision: true,
          issues: [
            RoutingPolicyIssueView(
              code: 'routing_policy.path_unavailable',
              messageKey: 'policy.issue.path_unavailable',
              field: 'runtime_policy.candidate_paths',
              path: PathRefView(type: 'proxy_group', name: 'REMOVED'),
            ),
          ],
        ),
      ),
      currentPolicy: _customPolicy(),
      tunnelStatus: TunnelStatusView.stopped(),
    );

    expect(review.kind, ProfileSavePolicyImpactKind.customNeedsAttention);
    expect(review.canSave, isTrue);
    expect(review.issues, hasLength(1));
    expect(
      review.routingPolicyReconcile?.kind,
      RoutingPolicyReconcileDecisionKind.acknowledgeCustomNeedsAttention,
    );
  });

  test('incompatible or stale policy impact fails closed', () {
    final incompatible = profileSaveImpactReview(
      preview: _preview(
        _impact(
          compatibility: RoutingPolicyCompatibilityView.templateUnavailable,
          newPolicySha256: '',
          requiresUserDecision: true,
          issues: const [
            RoutingPolicyIssueView(
              code: 'routing_policy.template_unavailable',
              messageKey: 'policy.issue.template_unavailable',
              field: 'built_in',
            ),
          ],
        ),
      ),
      currentPolicy: _builtInPolicy(),
      tunnelStatus: TunnelStatusView.stopped(),
    );
    final stale = profileSaveImpactReview(
      preview: _preview(
        _impact(
          newPolicySha256: _newPolicyHash,
          requiresUserDecision: false,
        ),
      ),
      currentPolicy: _builtInPolicy(policySha256: _otherPolicyHash),
      tunnelStatus: TunnelStatusView.stopped(),
    );

    expect(incompatible.kind, ProfileSavePolicyImpactKind.incompatible);
    expect(incompatible.canSave, isFalse);
    expect(stale.kind, ProfileSavePolicyImpactKind.stale);
    expect(stale.canSave, isFalse);
  });

  test('active tunnel independently blocks a valid profile save preview', () {
    final review = profileSaveImpactReview(
      preview: _preview(
        _impact(
          newPolicySha256: _newPolicyHash,
          requiresUserDecision: false,
        ),
      ),
      currentPolicy: _builtInPolicy(),
      tunnelStatus: _runningStatus,
    );

    expect(review.runtimeBlocked, isTrue);
    expect(review.canSave, isFalse);
  });
}

const _oldContentHash =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _newContentHash =
    'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
const _oldPolicyHash =
    'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc';
const _newPolicyHash =
    'sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd';
const _otherPolicyHash =
    'sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee';

RoutingPolicyImpactView _impact({
  RoutingPolicyCompatibilityView compatibility =
      RoutingPolicyCompatibilityView.applicable,
  required String newPolicySha256,
  required bool requiresUserDecision,
  List<RoutingPolicyIssueView> issues = const [],
}) =>
    RoutingPolicyImpactView(
      oldProfileContentSha256: _oldContentHash,
      newProfileContentSha256: _newContentHash,
      oldPolicySha256: _oldPolicyHash,
      newPolicySha256: newPolicySha256,
      compatibility: compatibility,
      issues: issues,
      requiresUserDecision: requiresUserDecision,
    );

ProfileArtifactPreviewView _preview(RoutingPolicyImpactView impact) =>
    ProfileArtifactPreviewView(
      contentDescriptor: const ProfileContentDescriptorView(
        contentSizeBytes: 128,
        contentSha256: _newContentHash,
      ),
      baseProfileId: 'profile-a',
      sourceStateVersion: _version,
      validUntilUnixSeconds: 0,
      result: CompileResultView(
        configHash:
            'ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff',
        configYaml: 'mode: rule\n',
        warnings: const [],
        runtimeRulesApplied: const [],
      ),
      routingPolicyImpact: impact,
    );

RoutingPolicyBundleView _builtInPolicy({
  bool manualOrder = false,
  String policySha256 = _oldPolicyHash,
}) =>
    RoutingPolicyBundleView(
      profileId: 'profile-a',
      mode: RoutingPolicyModeView.builtIn,
      builtIn: const BuiltInPolicyRefView(id: 'proxy-first-v1', version: 2),
      runtimePolicy: _runtimePolicy(manualOrder: manualOrder),
      dynamicRulesEnabled: true,
      policySha256: policySha256,
      resolvedProfileContentSha256: _oldContentHash,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      issues: const [],
      migrationState: RoutingPolicyMigrationStateView.adopted,
    );

RoutingPolicyBundleView _customPolicy() => RoutingPolicyBundleView(
      profileId: 'profile-a',
      mode: RoutingPolicyModeView.custom,
      runtimePolicy: _runtimePolicy(),
      dynamicRulesEnabled: true,
      policySha256: _oldPolicyHash,
      resolvedProfileContentSha256: _oldContentHash,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      issues: const [],
      migrationState: RoutingPolicyMigrationStateView.adopted,
    );

RuntimePolicyView _runtimePolicy({bool manualOrder = false}) =>
    RuntimePolicyView(
      enabled: true,
      candidatePaths: [
        PathRefView(type: 'proxy_group', name: 'AUTO'),
        PathRefView(type: 'direct', name: ''),
      ],
      strategy: manualOrder ? 'manual_order' : 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 524288,
    );

final _version = CoreStateVersionView(
  lineage: 's1:11111111111111111111111111111111',
  generation: 7,
);

const _runningStatus = TunnelStatusView(
  lifecycle: TunnelLifecycleView(
    state: TunnelLifecycleStateView.running,
    session: TunnelSessionIdentityView.absent(),
    artifactApply: TunnelArtifactApplyView.notRequired(),
  ),
  runtime: TunnelRuntimeView(
    transition: TunnelTransitionView(phase: TunnelTransitionPhaseView.idle),
  ),
);
