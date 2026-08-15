import 'dart:collection';
import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_adapters.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart';
import 'package:netpilot/bridge/models.dart';

void main() {
  test('runtime adapter preserves Core policy summary and v1 migration preview',
      () {
    const enabled = true;
    const dynamicRules = true;
    const optimization = true;
    const directAllowed = true;
    const proxyAllowed = true;
    const fallbackEnabled = true;
    const equivalent = true;
    final response = RuntimeConfigResponse(
      profileId: 'profile-a',
      runtimePolicy: RuntimePolicy(
        profileId: 'profile-a',
        enabled: enabled,
        candidatePaths: [
          PathRef(type: PathType.PATH_TYPE_DIRECT),
          PathRef(type: PathType.PATH_TYPE_PROXY_GROUP, name: 'AUTO'),
        ],
        strategy: RuntimeStrategy.RUNTIME_STRATEGY_BALANCED,
        logLevel: RuntimeLogLevel.RUNTIME_LOG_LEVEL_ERROR,
        cacheTtlSeconds: Int64(604800),
        suspectThreshold: 2,
        probeTimeoutMs: 5000,
        probeExpected: 'auto',
        bandwidthBytes: Int64(524288),
      ),
      availablePaths: [PathRef(type: PathType.PATH_TYPE_DIRECT)],
      stateVersion: StateVersion(
        lineage: 's1:11111111111111111111111111111111',
        generation: Int64(9),
      ),
      routingPolicy: RoutingPolicyBundle(
        profileId: 'profile-a',
        mode: RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN,
        builtIn: BuiltInPolicyRef(id: 'smart-balanced-v1', version: 1),
        runtimePolicy: RuntimePolicy(
          profileId: 'profile-a',
          enabled: enabled,
          candidatePaths: [
            PathRef(type: PathType.PATH_TYPE_DIRECT),
            PathRef(type: PathType.PATH_TYPE_PROXY_GROUP, name: 'AUTO'),
          ],
          strategy: RuntimeStrategy.RUNTIME_STRATEGY_BALANCED,
          logLevel: RuntimeLogLevel.RUNTIME_LOG_LEVEL_ERROR,
          cacheTtlSeconds: Int64(604800),
          suspectThreshold: 2,
          probeTimeoutMs: 5000,
          probeExpected: 'auto',
          bandwidthBytes: Int64(524288),
        ),
        dynamicRulesEnabled: dynamicRules,
        policySha256: _policyHash,
        resolvedProfileContentSha256: _profileHash,
        compatibility:
            RoutingPolicyCompatibility.ROUTING_POLICY_COMPATIBILITY_APPLICABLE,
        migrationState:
            RoutingPolicyMigrationState.ROUTING_POLICY_MIGRATION_STATE_ADOPTED,
      ),
      adaptiveRoutingPolicy: AdaptiveRoutingPolicySummary(
        schemaVersion: 1,
        canonicalPolicySha256: _canonicalPolicyHash,
        adaptiveScope:
            AdaptiveRoutingScope.ADAPTIVE_ROUTING_SCOPE_FALLBACK_ONLY,
        enforcementMode: AdaptiveRoutingEnforcementMode
            .ADAPTIVE_ROUTING_ENFORCEMENT_MODE_ENFORCE,
        optimizationEnabled: optimization,
        allowedPathCount: 2,
        directAllowed: directAllowed,
        proxyAllowed: proxyAllowed,
        connectionFallbackEnabled: fallbackEnabled,
        maxParallelAttempts: 2,
      ),
      adaptiveRoutingMigration: AdaptiveRoutingMigrationPreview(
        state: AdaptiveRoutingMigrationState
            .ADAPTIVE_ROUTING_MIGRATION_STATE_PREVIEW_REQUIRED,
        sourceModelVersion: 1,
        targetModelVersion: 2,
        targetBuiltIn: BuiltInPolicyRef(
          id: 'smart-balanced-v1',
          version: 2,
        ),
        currentCanonicalPolicySha256: _canonicalPolicyHash,
        targetCanonicalPolicySha256: _canonicalPolicyHash,
        behaviorEquivalent: equivalent,
      ),
    );

    final view = controlV1RuntimeConfigView(response);

    expect(view.adaptiveRoutingPolicy?.allowedPathCount, 2);
    expect(view.adaptiveRoutingPolicy?.connectionFallbackEnabled, isTrue);
    expect(
      view.adaptiveRoutingMigration?.state,
      AdaptiveRoutingMigrationStateView.previewRequired,
    );
    expect(view.adaptiveRoutingMigration?.targetBuiltIn?.version, 2);
    expect(view.adaptiveRoutingMigration?.behaviorEquivalent, isTrue);
  });

  test('OP131 adapter preserves catalog order presence and immutable models',
      () {
    const enabled = true;
    const dynamicRules = true;
    final response = ListBuiltInPoliciesResponse(
      profileId: 'profile-a',
      profileContentSha256: _profileHash,
      catalogSha256: _catalogHash,
      stateVersion: StateVersion(
        lineage: 's1:11111111111111111111111111111111',
        generation: Int64(7),
      ),
      policies: [
        BuiltInPolicyResolution(
          ref: BuiltInPolicyRef(id: 'smart-balanced-v1', version: 1),
          displayNameKey: 'policy.smart_balanced.name',
          descriptionKey: 'policy.smart_balanced.description',
          iconKey: 'sparkles',
          displayOrder: 1,
          compatibility: RoutingPolicyCompatibility
              .ROUTING_POLICY_COMPATIBILITY_APPLICABLE,
          resolved: RoutingPolicyBundle(
            profileId: 'profile-a',
            mode: RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN,
            builtIn: BuiltInPolicyRef(id: 'smart-balanced-v1', version: 1),
            runtimePolicy: RuntimePolicy(
              profileId: 'profile-a',
              enabled: enabled,
              candidatePaths: [PathRef(type: PathType.PATH_TYPE_DIRECT)],
              strategy: RuntimeStrategy.RUNTIME_STRATEGY_BALANCED,
              logLevel: RuntimeLogLevel.RUNTIME_LOG_LEVEL_ERROR,
              cacheTtlSeconds: Int64(604800),
              suspectThreshold: 2,
              probeTimeoutMs: 5000,
              probeExpected: 'auto',
              bandwidthBytes: Int64(524288),
            ),
            dynamicRulesEnabled: dynamicRules,
            policySha256: _policyHash,
            resolvedProfileContentSha256: _profileHash,
            compatibility: RoutingPolicyCompatibility
                .ROUTING_POLICY_COMPATIBILITY_APPLICABLE,
            migrationState: RoutingPolicyMigrationState
                .ROUTING_POLICY_MIGRATION_STATE_ADOPTED,
          ),
        ),
        BuiltInPolicyResolution(
          ref: BuiltInPolicyRef(id: 'proxy-first-v1', version: 1),
          displayNameKey: 'policy.proxy_first.name',
          descriptionKey: 'policy.proxy_first.description',
          iconKey: 'proxy_first',
          displayOrder: 2,
          compatibility: RoutingPolicyCompatibility
              .ROUTING_POLICY_COMPATIBILITY_NEEDS_PATH_SELECTION,
          issues: [
            RoutingPolicyIssue(
              code: 'routing_policy.proxy_path_required',
              messageKey: 'policy.issue.proxy_path_required',
              field_3: 'selected_proxy_path',
            ),
          ],
          requiresProxyPathSelection: true,
        ),
      ],
    );

    final view = controlV1BuiltInPolicyCatalogView(
      response,
      expectedProfileId: 'profile-a',
      expectedProfileContentSha256: _profileHash,
      minimumStateVersion: CoreStateVersionView(
        lineage: 's1:11111111111111111111111111111111',
        generation: 6,
      ),
    );

    expect(view.policies.map((item) => item.ref.id), [
      'smart-balanced-v1',
      'proxy-first-v1',
    ]);
    expect(view.policies.first.resolved?.dynamicRulesEnabled, isTrue);
    expect(view.policies.last.resolved, isNull);
    expect(view.policies.last.requiresProxyPathSelection, isTrue);
    expect(
      () => view.policies.add(view.policies.first),
      throwsUnsupportedError,
    );
  });

  test('Dart independently verifies the frozen Go policy hash fixture', () {
    final canonical = SplayTreeMap<String, Object?>.from({
      'built_in': SplayTreeMap<String, Object?>.from({
        'id': 'smart-balanced-v1',
        'version': 1,
      }),
      'dynamic_rules_enabled': true,
      'mode': 'ROUTING_POLICY_MODE_BUILT_IN',
      'profile_content_sha256': _profileHash,
      'profile_id': 'profile-a',
      'runtime_policy': SplayTreeMap<String, Object?>.from({
        'bandwidth_bytes': 524288,
        'cache_ttl_seconds': 604800,
        'candidate_paths': [
          {'type': 'PATH_TYPE_DIRECT'},
          {'name': 'AUTO', 'type': 'PATH_TYPE_PROXY_GROUP'},
          {'name': 'SELECT', 'type': 'PATH_TYPE_PROXY_GROUP'},
          {'name': 'node-a', 'type': 'PATH_TYPE_NODE'},
        ],
        'enabled': true,
        'log_level': 'RUNTIME_LOG_LEVEL_ERROR',
        'probe_expected': 'auto',
        'probe_timeout_ms': 5000,
        'strategy': 'RUNTIME_STRATEGY_BALANCED',
        'suspect_threshold': 2,
      }),
    });
    final actual =
        'sha256:${sha256.convert(utf8.encode(jsonEncode(canonical)))}';
    expect(
      actual,
      'sha256:53e4d752f3f0aa93d5f59a60aaeeedd228f626f3237fb934984e01952861af22',
    );
  });
}

const _profileHash =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _catalogHash =
    'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
const _policyHash =
    'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc';
const _canonicalPolicyHash =
    'sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd';
