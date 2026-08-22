import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  test('CoreStateVersionView is canonical and never orders across lineages',
      () {
    final version = CoreStateVersionView.fromJson(const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': '12',
    });
    final older = CoreStateVersionView(
      lineage: version.lineage,
      generation: 11,
    );
    final otherLineage = CoreStateVersionView(
      lineage: 's1:22222222222222222222222222222222',
      generation: 12,
    );

    expect(version.generation, 12);
    expect(version.sameLineage(older), isTrue);
    expect(version.covers(older), isTrue);
    expect(version.sameLineage(otherLineage), isFalse);
    expect(version.covers(otherLineage), isFalse);
    expect(version, isNot(otherLineage));
  });

  test('CoreStateVersionView rejects malformed and non-canonical JSON', () {
    for (final value in <Object?>[
      const {},
      const {'lineage': 's1:11111111111111111111111111111111'},
      const {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': 1,
        'extra': true,
      },
      const {
        'lineage': 'S1:11111111111111111111111111111111',
        'generation': 1,
      },
      const {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': 0,
      },
      const {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': '01',
      },
      const {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': ' 1',
      },
    ]) {
      expect(
        () => CoreStateVersionView.fromJson(value),
        throwsA(isA<FormatException>()),
        reason: value.toString(),
      );
    }
  });

  test('ProfileView parses nested profile summaries', () {
    final profile = ProfileView.fromJson({
      'id': 'profile-1',
      'source_name': 'home.yaml',
      'config_hash': 'abc123',
      'engine': 'mihomo',
      'nodes': [
        {
          'display_name': 'tokyo-anytls',
          'type': 'anytls',
          'endpoint_hash': 'node-hash',
        },
      ],
      'proxy_groups': [
        {'name': 'Proxy', 'type': 'select'},
      ],
      'rules': [
        {
          'raw': 'MATCH,Proxy',
          'kind': 'MATCH',
          'target': '',
          'policy': 'Proxy',
        },
      ],
      'warnings': ['compile warning'],
    });

    expect(profile.id, 'profile-1');
    expect(profile.sourceName, 'home.yaml');
    expect(profile.nodes.single.displayName, 'tokyo-anytls');
    expect(profile.proxyGroups.single.name, 'Proxy');
    expect(profile.rules.single.policy, 'Proxy');
    expect(profile.warnings, ['compile warning']);
    expect(
      () => profile.nodes.add(
        NodeView(
          displayName: 'late-node',
          type: 'direct',
          endpointHash: 'late-hash',
        ),
      ),
      throwsA(isA<UnsupportedError>()),
    );
    expect(
      () => profile.warnings.add('late warning'),
      throwsA(isA<UnsupportedError>()),
    );
    expect(
      () => profile.proxyGroups.add(
        ProxyGroupView(name: 'late-group', type: 'select'),
      ),
      throwsA(isA<UnsupportedError>()),
    );
    expect(
      () => profile.rules.add(
        RouteRuleView(
          raw: 'MATCH,DIRECT',
          kind: 'MATCH',
          target: '',
          policy: 'DIRECT',
        ),
      ),
      throwsA(isA<UnsupportedError>()),
    );
  });

  test('ProfileView copies mutable collection inputs on construction', () {
    final nodes = <NodeView>[
      NodeView(
        displayName: 'node-a',
        type: 'direct',
        endpointHash: 'node-a-hash',
      ),
    ];
    final groups = <ProxyGroupView>[
      ProxyGroupView(name: 'Proxy', type: 'select'),
    ];
    final rules = <RouteRuleView>[
      RouteRuleView(
        raw: 'MATCH,Proxy',
        kind: 'MATCH',
        target: '',
        policy: 'Proxy',
      ),
    ];
    final warnings = <String>['warning-a'];
    final profile = ProfileView(
      id: 'profile-a',
      sourceName: 'profile-a.yaml',
      configHash: 'config-a',
      engine: 'mihomo',
      nodes: nodes,
      proxyGroups: groups,
      rules: rules,
      warnings: warnings,
    );

    nodes.clear();
    groups.clear();
    rules.clear();
    warnings.clear();

    expect(profile.nodes.single.displayName, 'node-a');
    expect(profile.proxyGroups.single.name, 'Proxy');
    expect(profile.rules.single.policy, 'Proxy');
    expect(profile.warnings, const ['warning-a']);
  });

  test('RuntimePolicyView normalizes log level and numeric bridge fields', () {
    final policy = RuntimePolicyView.fromJson({
      'enabled': true,
      'candidate_paths': [
        {'type': 'direct'},
        {'type': 'proxy', 'name': 'Proxy'},
      ],
      'strategy': 'latency',
      'log_level': 'TRACE',
      'bandwidth_bytes': '262144',
    });

    expect(policy.logLevel, 'error');
    expect(policy.bandwidthBytes, 262144);
    expect(policy.candidatePaths.map((path) => path.label), [
      'DIRECT',
      'Proxy',
    ]);
  });

  test(
      'RuntimeConfigView recursively copies mutable snapshot inputs on construction',
      () {
    final policyPaths = <PathRefView>[
      PathRefView(type: 'direct', name: ''),
    ];
    final overlayPaths = <PathRefView>[
      PathRefView(type: 'proxy', name: 'Proxy'),
    ];
    final observationChain = <String>['Proxy'];
    final sample = MetricSampleView(
      id: 'sample-1',
      profileId: 'profile-1',
      matchKind: 'DOMAIN',
      matchValue: 'example.com',
      path: PathRefView(type: 'proxy', name: 'Proxy'),
      success: true,
      latencyMs: 12,
      throughputBps: 1024,
      transferBytes: 2048,
      failureReason: '',
      recordedAt: 100,
    );
    final rollbackSamples = <MetricSampleView>[sample];
    final policy = RuntimePolicyView(
      enabled: true,
      candidatePaths: policyPaths,
      strategy: 'latency',
      logLevel: 'info',
      cacheTtlSeconds: 60,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: '200-299',
      bandwidthBytes: 1024,
    );
    final overlay = RuleOverlayView(
      id: 'rule-1',
      enabled: true,
      kind: 'DOMAIN',
      value: 'example.com',
      strategy: 'manual_order',
      cacheTtlSeconds: 60,
      candidatePaths: overlayPaths,
      fixedPath: null,
    );
    final observation = RuntimeObservationView(
      id: 'observation-1',
      profileId: 'profile-1',
      state: 'closed',
      network: 'udp',
      host: 'example.com',
      destination: '203.0.113.1:443',
      rule: 'DOMAIN,example.com,Proxy',
      outbound: 'Proxy',
      outboundType: 'proxy',
      chain: observationChain,
      uploadBytes: 100,
      downloadBytes: 200,
      createdAt: 90,
      observedAt: 95,
      closedAt: 100,
      suspect: false,
      reason: '',
    );
    final cache = DecisionCacheView(
      id: 'cache-1',
      matchKind: 'DOMAIN',
      matchValue: 'example.com',
      selectedPath: PathRefView(type: 'proxy', name: 'Proxy'),
      strategy: 'latency',
      reason: 'lowest latency',
      source: 'metric',
      sampleCount: 1,
      lastSampleAt: 100,
      confidence: 1,
      latencyMs: 12,
      throughputBps: 1024,
      successRate: 1,
      expiresAt: 200,
    );
    final change = RuntimeChangeView(
      id: 'change-1',
      profileId: 'profile-1',
      kind: 'metric_samples',
      action: 'clear',
      targetId: 'all',
      matchKind: '',
      matchValue: '',
      selectedPath: '',
      summary: 'clear samples',
      rollbackAction: 'restore_metric_samples',
      createdAt: 100,
      previousMetricSamples: rollbackSamples,
    );
    final availablePaths = <PathRefView>[
      PathRefView(type: 'direct', name: ''),
    ];
    final ruleOverlays = <RuleOverlayView>[overlay];
    final decisionCache = <DecisionCacheView>[cache];
    final observations = <RuntimeObservationView>[observation];
    expect(observation.network, 'udp');
    final metricSamples = <MetricSampleView>[sample];
    final changeHistory = <RuntimeChangeView>[change];
    final config = RuntimeConfigView(
      profileId: 'profile-1',
      stateVersion: CoreStateVersionView(
        lineage: 's1:11111111111111111111111111111111',
        generation: 1,
      ),
      runtimePolicy: policy,
      availablePaths: availablePaths,
      ruleOverlays: ruleOverlays,
      decisionCache: decisionCache,
      observations: observations,
      observationTotal: observations.length,
      metricSamples: metricSamples,
      metricSampleTotal: metricSamples.length,
      changeHistory: changeHistory,
    );

    policyPaths.clear();
    overlayPaths.clear();
    observationChain.clear();
    rollbackSamples.clear();
    availablePaths.clear();
    ruleOverlays.clear();
    decisionCache.clear();
    observations.clear();
    metricSamples.clear();
    changeHistory.clear();

    expect(config.availablePaths, hasLength(1));
    expect(config.ruleOverlays, hasLength(1));
    expect(config.decisionCache, hasLength(1));
    expect(config.observations, hasLength(1));
    expect(config.metricSamples, hasLength(1));
    expect(config.changeHistory, hasLength(1));
    expect(config.runtimePolicy.candidatePaths, hasLength(1));
    expect(config.ruleOverlays.single.candidatePaths, hasLength(1));
    expect(config.observations.single.chain, const ['Proxy']);
    expect(config.changeHistory.single.previousMetricSamples, hasLength(1));
  });

  test('runtime snapshot collection models expose unmodifiable lists', () {
    final config = RuntimeConfigView.fromJson({
      'profile_id': 'profile-1',
      'state_version': const {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': 1,
      },
      'runtime_policy': {
        'candidate_paths': [
          {'type': 'direct'},
        ],
      },
      'available_paths': [
        {'type': 'direct'},
      ],
      'rule_overlays': [
        {
          'id': 'rule-1',
          'kind': 'DOMAIN',
          'value': 'example.com',
          'candidate_paths': [
            {'type': 'proxy', 'name': 'Proxy'},
          ],
        },
      ],
      'decision_cache': [
        {
          'id': 'cache-1',
          'match_kind': 'DOMAIN',
          'selected_path': {'type': 'direct'},
        },
      ],
      'observations': [
        {
          'id': 'observation-1',
          'profile_id': 'profile-1',
          'chain': ['Proxy'],
        },
      ],
      'observation_total': 1,
      'metric_samples': [
        {
          'id': 'sample-1',
          'profile_id': 'profile-1',
          'path': {'type': 'direct'},
        },
      ],
      'metric_sample_total': 1,
      'change_history': [
        {
          'id': 'change-1',
          'profile_id': 'profile-1',
          'previous_metric_samples': [
            {
              'id': 'rollback-sample-1',
              'profile_id': 'profile-1',
              'path': {'type': 'direct'},
            },
          ],
        },
      ],
      'change_history_total': 1,
    });

    for (final mutation in <void Function()>[
      config.availablePaths.clear,
      config.ruleOverlays.clear,
      config.decisionCache.clear,
      config.observations.clear,
      config.metricSamples.clear,
      config.changeHistory.clear,
      config.runtimePolicy.candidatePaths.clear,
      config.ruleOverlays.single.candidatePaths.clear,
      config.observations.single.chain.clear,
      config.changeHistory.single.previousMetricSamples.clear,
    ]) {
      expect(mutation, throwsA(isA<UnsupportedError>()));
    }
  });

  test('Host diagnostics copy mutable collection inputs recursively', () {
    final supportedAbis = <String>['arm64-v8a'];
    final routeDnsServers = <String>['1.1.1.1'];
    final publishedSystemDnsServers = <String>['8.8.8.8'];
    final recentApplicationExits = <AndroidApplicationExitInfoView>[
      const AndroidApplicationExitInfoView(
        reason: 'crash',
        reasonCode: 4,
        timestamp: 100,
        importance: 100,
        status: 1,
        pssKb: 2,
        rssKb: 3,
        description: 'fixture',
      ),
    ];
    final collectionIssues = <HostDiagnosticCollectionIssueView>[
      const HostDiagnosticCollectionIssueView(
        section: HostDiagnosticSectionView.platform,
        code: 1,
        message: 'fixture',
        retryable: true,
      ),
    ];
    final diagnostics = HostDiagnosticsView(
      collectionIssues: collectionIssues,
      platform: AndroidHostDiagnosticsView(
        device: AndroidDeviceDiagnosticsView(
          supportedAbis: supportedAbis,
        ),
        recentApplicationExits: recentApplicationExits,
        vpnDataPlane: AndroidVpnDataPlaneDiagnosticsView(
          publishedSystemDnsServers: publishedSystemDnsServers,
          exactPhysicalRoute: AndroidVpnExactRouteDiagnosticsView(
            dnsServers: routeDnsServers,
          ),
        ),
      ),
    );

    supportedAbis.clear();
    routeDnsServers.clear();
    publishedSystemDnsServers.clear();
    recentApplicationExits.clear();
    collectionIssues.clear();

    expect(diagnostics.android?.device?.supportedAbis, ['arm64-v8a']);
    expect(
      diagnostics.android?.vpnDataPlane?.exactPhysicalRoute?.dnsServers,
      ['1.1.1.1'],
    );
    expect(
      diagnostics.android?.vpnDataPlane?.publishedSystemDnsServers,
      ['8.8.8.8'],
    );
    expect(diagnostics.android?.recentApplicationExits, hasLength(1));
    expect(diagnostics.collectionIssues, hasLength(1));
  });

  test('Host diagnostics expose only unmodifiable collection snapshots', () {
    final supportedAbis = <String>['arm64-v8a'];
    final routeDnsServers = <String>['1.1.1.1'];
    final publishedSystemDnsServers = <String>['8.8.8.8'];
    final recentApplicationExits = <AndroidApplicationExitInfoView>[
      const AndroidApplicationExitInfoView(
        reason: 'crash',
        reasonCode: 4,
        timestamp: 100,
        importance: 100,
        status: 1,
        pssKb: 2,
        rssKb: 3,
        description: 'fixture',
      ),
    ];
    final collectionIssues = <HostDiagnosticCollectionIssueView>[
      const HostDiagnosticCollectionIssueView(
        section: HostDiagnosticSectionView.platform,
        code: 1,
        message: 'fixture',
        retryable: true,
      ),
    ];
    final diagnostics = HostDiagnosticsView(
      collectionIssues: collectionIssues,
      platform: AndroidHostDiagnosticsView(
        device: AndroidDeviceDiagnosticsView(
          supportedAbis: supportedAbis,
        ),
        recentApplicationExits: recentApplicationExits,
        vpnDataPlane: AndroidVpnDataPlaneDiagnosticsView(
          publishedSystemDnsServers: publishedSystemDnsServers,
          exactPhysicalRoute: AndroidVpnExactRouteDiagnosticsView(
            dnsServers: routeDnsServers,
          ),
        ),
      ),
    );

    for (final mutation in <void Function()>[
      diagnostics.android!.device!.supportedAbis.clear,
      diagnostics.android!.vpnDataPlane!.exactPhysicalRoute!.dnsServers.clear,
      diagnostics.android!.vpnDataPlane!.publishedSystemDnsServers.clear,
      diagnostics.android!.recentApplicationExits.clear,
      diagnostics.collectionIssues.clear,
    ]) {
      expect(mutation, throwsA(isA<UnsupportedError>()));
    }
  });

  test('tunnel authority and Host diagnostics remain disjoint models', () {
    final status = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      controlPort: 39100,
      ingressActive: true,
      controlEndpointActive: true,
    );
    final diagnostics = HostDiagnosticsView(
      platform: AndroidHostDiagnosticsView(
        nativeInput: const PointerInputDiagnosticsView(
          pointerDownCount: 2,
          lastPointerAt: 800,
          lastPointerKind: UiPointerEventKindView.down,
        ),
      ),
    );

    expect(status.lifecycle.state, TunnelLifecycleStateView.running);
    expect(status.runtime.controlEndpoint?.port, 39100);
    expect(status.runtime.ingressActive, isTrue);
    expect(diagnostics.android?.nativeInput?.pointerDownCount, 2);
    expect(diagnostics.hasDiagnostics, isTrue);
  });

  test('PathProbeResultView normalizes libbox delay-test errors', () {
    final result = PathProbeResultView.fromJson({
      'url': 'https://www.google.com',
      'expected': '200-599',
      'results': [
        {
          'path': {'type': 'proxy', 'name': 'Proxy'},
          'tag': 'Proxy',
          'ok': false,
          'delay_ms': -1,
          'status_code': '503',
          'expected': '200-599',
          'error': '{"message":"An error occurred in the delay test"}',
        },
      ],
    });

    expect(result.results.single.statusCode, 503);
    expect(
      result.results.single.error,
      'probe URL unreachable through this path',
    );
  });

  test('PathProbeResultView copies mutable result inputs on construction', () {
    final items = <PathProbeItemView>[
      PathProbeItemView(
        path: PathRefView(type: 'direct', name: ''),
        tag: 'DIRECT',
        ok: true,
        delayMs: 12,
        statusCode: 204,
        expected: '200-299',
        error: '',
      ),
    ];
    final result = PathProbeResultView(
      url: 'https://example.com/generate_204',
      expected: '200-299',
      pathSource: 'available_paths',
      recordSamples: true,
      samplesRecorded: true,
      sampleCount: 1,
      sampleError: '',
      cacheUpdated: true,
      reloadRequested: true,
      pathCountTotal: 1,
      maxPaths: 16,
      pathsTruncated: false,
      results: items,
    );

    items.clear();

    expect(result.results, hasLength(1));
    expect(result.results.single.tag, 'DIRECT');
  });

  test('PathProbeResultView exposes an unmodifiable result snapshot', () {
    final result = PathProbeResultView(
      url: 'https://example.com/generate_204',
      expected: '200-299',
      pathSource: 'available_paths',
      recordSamples: false,
      samplesRecorded: false,
      sampleCount: 0,
      sampleError: '',
      cacheUpdated: false,
      reloadRequested: false,
      pathCountTotal: 0,
      maxPaths: 16,
      pathsTruncated: false,
      results: const [],
    );

    expect(
      () => result.results.add(
        PathProbeItemView(
          path: PathRefView(type: 'direct', name: ''),
          tag: 'DIRECT',
          ok: true,
          delayMs: 12,
          statusCode: 204,
          expected: '200-299',
          error: '',
        ),
      ),
      throwsA(isA<UnsupportedError>()),
    );
  });

  test('CompileResultView keeps compiled runtime rule source ids', () {
    final result = CompileResultView.fromJson({
      'config_hash': 'hash',
      'config_yaml': '{}',
      'runtime_rules_applied': [
        {
          'source': 'decision_cache',
          'source_id': 'cache-1',
          'match_kind': 'DOMAIN',
          'match_value': 'example.com',
          'path': {'type': 'direct'},
          'reason': 'lowest measured latency',
        },
      ],
    });

    expect(result.runtimeRulesApplied.single.source, 'decision_cache');
    expect(result.runtimeRulesApplied.single.sourceId, 'cache-1');
    expect(result.runtimeRulesApplied.single.path.label, 'DIRECT');
  });

  test('RuntimeConfigView keeps decision cache ids for source actions', () {
    final config = RuntimeConfigView.fromJson({
      'state_version': const {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': 1,
      },
      'decision_cache': [
        {
          'id': 'cache-1',
          'match_kind': 'DOMAIN',
          'match_value': 'example.com',
          'selected_path': {'type': 'direct'},
        },
      ],
    });

    expect(config.decisionCache.single.id, 'cache-1');
  });

  test('RuntimeConfigView parses runtime change history', () {
    final config = RuntimeConfigView.fromJson({
      'state_version': const {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': 1,
      },
      'change_history': [
        {
          'id': 'change-1',
          'kind': 'rule_overlay',
          'action': 'update',
          'target_id': 'rule-1',
          'match_kind': 'DOMAIN',
          'match_value': 'example.com',
          'selected_path': 'DIRECT',
          'summary': 'enabled=true',
          'rollback_action': 'edit_rule',
          'previous_runtime_policy': {
            'enabled': true,
            'candidate_paths': [
              {'type': 'direct'},
            ],
            'strategy': 'manual_order',
          },
          'previous_rule_overlay': {
            'id': 'rule-previous',
            'enabled': true,
            'kind': 'DOMAIN',
            'value': 'previous.example.com',
            'strategy': 'latency_first',
          },
          'previous_decision_cache': {
            'id': 'cache-1',
            'match_kind': 'DOMAIN',
            'match_value': 'api.example.com',
            'selected_path': {'type': 'proxy_group', 'name': 'Proxy'},
            'strategy': 'latency_first',
            'reason': 'lowest measured latency',
            'source': 'runtime',
            'sample_count': 3,
          },
          'previous_metric_samples': [
            {
              'match_kind': 'DOMAIN',
              'match_value': 'api.example.com',
              'path': {'type': 'proxy_group', 'name': 'Proxy'},
              'success': true,
              'latency_ms': 123,
            },
          ],
          'created_at': 200,
        },
      ],
    });

    final change = config.changeHistory.single;
    expect(change.id, 'change-1');
    expect(change.kind, 'rule_overlay');
    expect(change.action, 'update');
    expect(change.targetId, 'rule-1');
    expect(change.matchKind, 'DOMAIN');
    expect(change.matchValue, 'example.com');
    expect(change.selectedPath, 'DIRECT');
    expect(change.rollbackAction, 'edit_rule');
    expect(change.previousRuntimePolicy?.strategy, 'manual_order');
    expect(change.previousRuntimePolicy?.candidatePaths.single.label, 'DIRECT');
    expect(change.previousRuleOverlay?.id, 'rule-previous');
    expect(change.previousRuleOverlay?.value, 'previous.example.com');
    expect(change.previousDecisionCache?.id, 'cache-1');
    expect(change.previousDecisionCache?.selectedPath.label, 'Proxy');
    expect(change.previousDecisionCache?.toJson()['selected_path'], {
      'type': 'proxy_group',
      'name': 'Proxy',
    });
    expect(change.previousMetricSamples.single.latencyMs, 123);
    expect(change.previousMetricSamples.single.toJson()['latency_ms'], 123);
    expect(change.createdAt, 200);
  });
}
