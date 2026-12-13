import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/domain_insight.dart';
import 'package:netpilot/diagnostics/runtime_observation_panel_model.dart';

void main() {
  test('builds split observations, samples, counts, and problem domains', () {
    final model = buildRuntimeObservationPanelModel(
      config: runtimeConfig(
        observations: [
          observation(
            host: 'ok.example.com',
            state: 'closed',
            outbound: 'DIRECT',
            observedAt: 100,
          ),
          observation(
            host: 'blocked.example.com',
            state: 'closed',
            outbound: 'Proxy',
            suspect: true,
            reason: 'timeout',
            observedAt: 300,
          ),
          observation(
            host: 'active.example.com',
            state: 'active',
            outbound: 'Proxy',
            observedAt: 200,
          ),
        ],
        metricSamples: [
          metricSample(
            matchValue: 'blocked.example.com',
            path: path(type: 'selector', name: 'Proxy'),
            success: false,
            failureReason: 'timeout',
            recordedAt: 250,
          ),
          metricSample(
            matchValue: 'ok.example.com',
            path: path(type: 'direct', name: ''),
            success: true,
            recordedAt: 350,
          ),
        ],
      ),
      smartRouting: true,
      filterMode: 'all',
      filterText: '',
    );

    expect(model.hasRuntimeData, isTrue);
    expect(model.activeObservationCount, 1);
    expect(model.suspectObservationCount, 1);
    expect(model.matchingObservationCount, 3);
    expect(model.matchingMetricSampleCount, 2);
    expect(model.observations.map((item) => item.host), [
      'blocked.example.com',
      'active.example.com',
      'ok.example.com',
    ]);
    expect(model.suspectObservations.map((item) => item.host), [
      'blocked.example.com',
    ]);
    expect(model.normalObservations.map((item) => item.host), [
      'active.example.com',
      'ok.example.com',
    ]);
    expect(model.samples.map((item) => item.matchValue), [
      'ok.example.com',
      'blocked.example.com',
    ]);
    expect(
        model.problemDomains.map((item) => item.host), ['blocked.example.com']);
    expect(model.insight, isNull);
  });

  test('filters by query and mode while retaining domain insight', () {
    final model = buildRuntimeObservationPanelModel(
      config: runtimeConfig(
        observations: [
          observation(
            host: 'blocked.example.com',
            outbound: 'Proxy',
            suspect: true,
            reason: 'closed without downstream traffic',
            observedAt: 100,
          ),
          observation(
            host: 'ok.example.com',
            outbound: 'DIRECT',
            observedAt: 200,
          ),
        ],
        metricSamples: [
          metricSample(
            matchValue: 'blocked.example.com',
            path: path(type: 'selector', name: 'Proxy'),
            success: false,
            failureReason: 'timeout',
            recordedAt: 300,
          ),
          metricSample(
            matchValue: 'ok.example.com',
            path: path(type: 'direct', name: ''),
            success: true,
            recordedAt: 400,
          ),
        ],
      ),
      smartRouting: false,
      filterMode: 'suspect',
      filterText: 'blocked',
    );

    expect(model.observations, isEmpty);
    expect(model.samples.map((item) => item.matchValue), [
      'blocked.example.com',
    ]);
    expect(model.insight, isNotNull);
    expect(model.insight!.severity, DomainTroubleshootSeverity.error);
    expect(model.insight!.smartRouting, isFalse);
    expect(model.insight!.keywordQuery, isTrue);
  });

  test(
      'historical upload-only rows remain inspectable outside the issue filter',
      () {
    final config = runtimeConfig(observations: [
      observation(
          host: 'oneway.example',
          outbound: 'Proxy',
          suspect: true,
          reason: 'closed without downstream traffic',
          observedAt: 100),
    ], metricSamples: [
      metricSample(
          matchValue: 'oneway.example',
          path: path(type: 'selector', name: 'Proxy'),
          success: false,
          failureReason: 'active_without_downstream_traffic',
          recordedAt: 100),
    ]);
    RuntimeObservationPanelModel build(String mode) =>
        buildRuntimeObservationPanelModel(
          config: config,
          smartRouting: true,
          filterMode: mode,
          filterText: '',
        );
    final all = build('all');
    expect(all.suspectObservationCount, 0);
    expect(all.normalObservations.single.suspect, isTrue);
    expect(all.samples.single.success, isFalse);
    expect(all.problemDomains, isEmpty);
    final problems = build('suspect');
    expect(problems.observations, isEmpty);
    expect(problems.samples, isEmpty);
  });

  test('active and samples modes expose the expected sides only', () {
    final config = runtimeConfig(
      observations: [
        observation(
          host: 'active.example.com',
          state: 'active',
          outbound: 'DIRECT',
          observedAt: 200,
        ),
        observation(
          host: 'closed.example.com',
          state: 'closed',
          outbound: 'DIRECT',
          observedAt: 100,
        ),
      ],
      metricSamples: [
        metricSample(
          matchValue: 'sample.example.com',
          path: path(type: 'direct', name: ''),
          success: true,
          recordedAt: 300,
        ),
      ],
    );

    final active = buildRuntimeObservationPanelModel(
      config: config,
      smartRouting: true,
      filterMode: 'active',
      filterText: '',
    );
    expect(active.observations.map((item) => item.host), [
      'active.example.com',
    ]);
    expect(active.samples, isEmpty);

    final samples = buildRuntimeObservationPanelModel(
      config: config,
      smartRouting: true,
      filterMode: 'samples',
      filterText: '',
    );
    expect(samples.observations, isEmpty);
    expect(samples.samples.map((item) => item.matchValue), [
      'sample.example.com',
    ]);
  });

  test('actual route reverses Mihomo chain and removes repeated outbound', () {
    final connection = observation(
      host: 'android.chat.openai.com',
      rule: 'DomainSuffix,openai.com',
      outbound: 'OpenAI',
      chain: const ['tokyo-reality', 'OpenAI'],
      suspect: true,
      observedAt: 300,
    );

    expect(runtimeResolvedPathHops(connection), [
      'OpenAI',
      'tokyo-reality',
    ]);
    expect(runtimeActualRouteEvidence(connection), [
      'DomainSuffix,openai.com',
      'OpenAI',
      'tokyo-reality',
    ]);
  });

  test('actual route preserves nested groups in user direction', () {
    final connection = observation(
      host: 'nested.example.com',
      outbound: 'OUTER',
      chain: const ['node-hk', 'INNER', 'OUTER'],
      observedAt: 200,
    );

    expect(runtimeResolvedPathHops(connection), [
      'OUTER',
      'INNER',
      'node-hk',
    ]);
  });

  test('limits visible observations and problem domains deterministically', () {
    final model = buildRuntimeObservationPanelModel(
      config: runtimeConfig(
        observations: [
          for (var index = 0; index < 12; index++)
            observation(
              host: 'host$index.example.com',
              outbound: 'Proxy',
              suspect: true,
              reason: 'timeout',
              observedAt: index,
            ),
        ],
      ),
      smartRouting: true,
      filterMode: 'all',
      filterText: '',
      maxItems: 5,
      maxProblemDomains: 3,
    );

    expect(model.observations, hasLength(5));
    expect(model.matchingObservationCount, 12);
    expect(model.observations.first.host, 'host11.example.com');
    expect(model.problemDomains, hasLength(3));
  });
}

RuntimeConfigView runtimeConfig({
  List<RuntimeObservationView> observations = const [],
  List<MetricSampleView> metricSamples = const [],
  List<DecisionCacheView> decisionCache = const [],
}) {
  final paths = [
    path(type: 'direct', name: ''),
    path(type: 'selector', name: 'Proxy'),
  ];
  return RuntimeConfigView(
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    ),
    runtimePolicy: RuntimePolicyView(
      enabled: true,
      candidatePaths: paths,
      strategy: 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 512 * 1024,
    ),
    availablePaths: paths,
    ruleOverlays: const [],
    decisionCache: decisionCache,
    observations: observations,
    observationTotal: observations.length,
    metricSamples: metricSamples,
    metricSampleTotal: metricSamples.length,
  );
}

RuntimeObservationView observation({
  required String host,
  String state = 'closed',
  String outbound = 'DIRECT',
  String rule = '',
  List<String>? chain,
  bool suspect = false,
  String reason = '',
  int observedAt = 0,
}) {
  return RuntimeObservationView(
    state: state,
    host: host,
    destination: '203.0.113.$observedAt:443',
    rule: rule,
    outbound: outbound,
    outboundType: outbound == 'DIRECT' ? 'direct' : 'selector',
    chain: chain ?? [outbound],
    uploadBytes: suspect ? 512 : 1024,
    downloadBytes: suspect ? 0 : 2048,
    createdAt: observedAt > 0 ? observedAt - 1 : 0,
    observedAt: observedAt,
    closedAt: state == 'closed' ? observedAt : 0,
    suspect: suspect,
    reason: reason,
  );
}

MetricSampleView metricSample({
  required String matchValue,
  required PathRefView path,
  required bool success,
  String failureReason = '',
  int recordedAt = 0,
}) {
  return MetricSampleView(
    matchKind: 'DOMAIN',
    matchValue: matchValue,
    path: path,
    success: success,
    latencyMs: success ? 20 : 0,
    throughputBps: success ? 4096 : 0,
    transferBytes: success ? 8192 : 0,
    failureReason: failureReason,
    recordedAt: recordedAt,
  );
}

PathRefView path({required String type, required String name}) {
  return PathRefView(type: type, name: name);
}
