import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/domain_insight.dart';
import 'package:netpilot/diagnostics/rule_explanation.dart';

void main() {
  test('treats old upload-only flags as inconclusive', () {
    final insight = DomainTroubleshootInsight.fromConfig(
      config: _runtimeConfig(
        observations: [
          {
            'state': 'closed',
            'host': 'blocked.example.invalid',
            'destination': 'blocked.example.invalid:443',
            'outbound': 'DIRECT',
            'upload_bytes': 2048,
            'download_bytes': 0,
            'observed_at': 20,
            'suspect': true,
            'reason': 'closed without downstream traffic',
          },
        ],
      ),
      smartRouting: true,
      query: 'blocked.example.invalid',
      pathProbeResult: null,
    );

    expect(insight.host, 'blocked.example.invalid');
    expect(insight.suspectCount, 0);
    expect(insight.severity, DomainTroubleshootSeverity.neutral);
  });

  test(
      'preserves weak records without turning them into failed or successful samples',
      () {
    const host = 'oneway.example.invalid';
    const inconclusive = [
      '',
      'active_without_downstream_traffic',
      'closed_without_downstream_traffic',
      'closed without downstream traffic',
      'sustained_without_downstream_traffic',
      'zero_download_stall',
      'zero_download_stall_fallback_recorded',
      'canceled',
      'cancelled',
      'cancelled_before_admission',
      'context canceled',
      'inactive',
      'vpn_inactive',
      'capacity_unavailable',
      'native_unavailable',
      'invalid_native_result',
    ];
    final insight = DomainTroubleshootInsight.fromConfig(
      config: _runtimeConfig(
        observations: [
          for (final reason in inconclusive)
            {
              'state': 'closed',
              'host': host,
              'upload_bytes': 392,
              'download_bytes': 0,
              'suspect': true,
              'reason': reason,
            },
        ],
        samples: [
          for (final reason in inconclusive)
            {
              'match_kind': 'DOMAIN',
              'match_value': host,
              'path': {'type': 'direct'},
              'success': false,
              'failure_reason': reason,
            },
        ],
        decisionCache: [
          {
            'match_kind': 'DOMAIN',
            'match_value': host,
            'selected_path': {'type': 'direct'},
          },
        ],
      ),
      smartRouting: true,
      query: host,
      pathProbeResult: null,
    );
    expect(insight.observations, hasLength(inconclusive.length));
    expect(insight.observations.every((row) => row.suspect), isTrue);
    expect(insight.samples, hasLength(inconclusive.length));
    expect(insight.samples.every((sample) => sample.inconclusive), isTrue);
    expect(insight.cachedPathHasRecentFailure, isFalse);
    expect(insight.suspectCount, 0);
    expect(insight.failedSampleCount, 0);
    expect(insight.successSampleCount, 0);
    expect(insight.severity, DomainTroubleshootSeverity.neutral);
  });

  test('later downloads clear old direction flags but preserve genuine errors',
      () {
    for (final reason in [
      '',
      'closed without downstream traffic',
      'zero_download_stall_fallback_recorded',
      'timeout'
    ]) {
      final row = RuntimeObservationView.fromJson({
        'upload_bytes': 392,
        'download_bytes': 3600,
        'suspect': true,
        'reason': reason,
      });
      expect(row.recoveredReply, reason != 'timeout', reason: reason);
      expect(row.actionableFailure, reason == 'timeout', reason: reason);
    }
  });

  test(
      'preserves explicit failure codes and rejects contradictory sample outcomes',
      () {
    for (final reason in [
      'tcp_response_timeout',
      'connection refused',
      'pre-connect candidate failed before winner'
    ]) {
      final sample = MetricSampleView.fromJson(
          {'success': false, 'failure_reason': reason});
      expect(sample.actionableFailure, isTrue, reason: reason);
      expect(sample.inconclusive, isFalse, reason: reason);
      final contradictory = MetricSampleView.fromJson(
          {'success': true, 'failure_reason': reason});
      expect(contradictory.inconclusive, isTrue, reason: reason);
    }
    expect(MetricSampleView.fromJson({}).inconclusive, isTrue);
  });

  test('detects cached path with recent failure sample', () {
    final insight = DomainTroubleshootInsight.fromConfig(
      config: _runtimeConfig(
        samples: [
          {
            'match_kind': 'DOMAIN',
            'match_value': 'cached.example.invalid',
            'path': {'type': 'direct'},
            'success': false,
            'failure_reason': 'timeout',
            'recorded_at': 30,
          },
        ],
        decisionCache: [
          {
            'match_kind': 'DOMAIN',
            'match_value': 'cached.example.invalid',
            'selected_path': {'type': 'direct'},
            'reason': 'mock cache',
            'last_sample_at': 25,
          },
        ],
      ),
      smartRouting: true,
      query: 'cached.example.invalid',
      pathProbeResult: null,
    );

    expect(insight.cachedPathHasRecentFailure, isTrue);
    expect(insight.failedSampleCount, 1);
    expect(insight.severity, DomainTroubleshootSeverity.error);
    expect(insight.ruleExplanation.layer, RuleExplanationLayer.unknown);
    expect(insight.ruleExplanation.selectedPath, isNull);
  });

  test('uses matching path probe results without matching unrelated probes',
      () {
    final matching = DomainTroubleshootInsight.fromConfig(
      config: _runtimeConfig(),
      smartRouting: true,
      query: 'google.com',
      pathProbeResult: _pathProbe(
        url: 'https://www.google.com',
        okCount: 1,
        failedCount: 1,
      ),
    );
    final unrelated = DomainTroubleshootInsight.fromConfig(
      config: _runtimeConfig(),
      smartRouting: true,
      query: 'baidu.com',
      pathProbeResult: _pathProbe(
        url: 'https://www.google.com',
        okCount: 1,
        failedCount: 1,
      ),
    );

    expect(matching.pathProbePartiallyFailed, isTrue);
    expect(matching.severity, DomainTroubleshootSeverity.warning);
    expect(unrelated.pathProbeMatches, isFalse);
    expect(unrelated.severity, DomainTroubleshootSeverity.neutral);
  });

  test('never treats truncated path coverage as a successful insight', () {
    final successfulWindow = DomainTroubleshootInsight.fromConfig(
      config: _runtimeConfig(),
      smartRouting: true,
      query: 'google.com',
      pathProbeResult: _pathProbe(
        url: 'https://www.google.com',
        okCount: 1,
        failedCount: 0,
        pathCountTotal: 2,
        pathsTruncated: true,
      ),
    );
    final mixedWindow = DomainTroubleshootInsight.fromConfig(
      config: _runtimeConfig(),
      smartRouting: true,
      query: 'google.com',
      pathProbeResult: _pathProbe(
        url: 'https://www.google.com',
        okCount: 1,
        failedCount: 1,
        pathCountTotal: 3,
        pathsTruncated: true,
      ),
    );
    final failedWindow = DomainTroubleshootInsight.fromConfig(
      config: _runtimeConfig(),
      smartRouting: true,
      query: 'google.com',
      pathProbeResult: _pathProbe(
        url: 'https://www.google.com',
        okCount: 0,
        failedCount: 1,
        pathCountTotal: 2,
        pathsTruncated: true,
      ),
    );
    final inferredWindow = DomainTroubleshootInsight.fromConfig(
      config: _runtimeConfig(),
      smartRouting: true,
      query: 'google.com',
      pathProbeResult: _pathProbe(
        url: 'https://www.google.com',
        okCount: 1,
        failedCount: 0,
        pathCountTotal: 2,
        pathsTruncated: false,
      ),
    );

    expect(successfulWindow.pathProbeCoverageIncomplete, isTrue);
    expect(successfulWindow.pathProbeReturnedCount, 1);
    expect(successfulWindow.pathProbeTotalCount, 2);
    expect(successfulWindow.severity, DomainTroubleshootSeverity.warning);
    expect(mixedWindow.pathProbeCoverageIncomplete, isTrue);
    expect(mixedWindow.severity, DomainTroubleshootSeverity.warning);
    expect(failedWindow.pathProbeCoverageIncomplete, isTrue);
    expect(failedWindow.severity, DomainTroubleshootSeverity.error);
    expect(inferredWindow.pathProbeCoverageIncomplete, isTrue);
    expect(inferredWindow.severity, DomainTroubleshootSeverity.warning);
  });

  test('keyword query keeps matched hosts for human explanation', () {
    final insight = DomainTroubleshootInsight.fromConfig(
      config: _runtimeConfig(
        observations: [
          {
            'state': 'closed',
            'host': 'play-fe.googleapis.com',
            'destination': 'play-fe.googleapis.com:443',
            'outbound': 'Proxy',
            'observed_at': 20,
          },
        ],
      ),
      smartRouting: false,
      query: 'google',
      pathProbeResult: null,
    );

    expect(insight.keywordQuery, isTrue);
    expect(insight.matchedHosts, ['play-fe.googleapis.com']);
    expect(insight.smartRouting, isFalse);
    expect(insight.ruleExplanation.layer, RuleExplanationLayer.disabled);
  });
}

RuntimeConfigView _runtimeConfig({
  List<Map<String, dynamic>> observations = const [],
  List<Map<String, dynamic>> samples = const [],
  List<Map<String, dynamic>> decisionCache = const [],
}) {
  return RuntimeConfigView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'runtime_policy': {
      'enabled': true,
      'candidate_paths': const [],
      'strategy': 'balanced',
      'log_level': 'error',
      'cache_ttl_seconds': 604800,
      'suspect_threshold': 2,
      'probe_timeout_ms': 5000,
      'probe_expected': 'auto',
      'bandwidth_bytes': 524288,
    },
    'available_paths': const [],
    'rule_overlays': const [],
    'decision_cache': decisionCache,
    'observations': observations,
    'metric_samples': samples,
  });
}

PathProbeResultView _pathProbe({
  required String url,
  required int okCount,
  required int failedCount,
  int? pathCountTotal,
  bool pathsTruncated = false,
}) {
  final resultCount = okCount + failedCount;
  return PathProbeResultView.fromJson({
    'url': url,
    'expected': '200-599',
    'path_count_total': pathCountTotal ?? resultCount,
    'max_paths': resultCount,
    'paths_truncated': pathsTruncated,
    'results': [
      for (var i = 0; i < okCount; i++)
        {
          'path': {'type': 'proxy_group', 'name': 'Proxy'},
          'tag': 'Proxy',
          'ok': true,
          'delay_ms': 100,
          'status_code': 200,
        },
      for (var i = 0; i < failedCount; i++)
        {
          'path': {'type': 'direct'},
          'tag': 'direct',
          'ok': false,
          'error': 'timeout',
        },
    ],
  });
}
