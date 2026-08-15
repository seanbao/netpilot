import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/domain_insight.dart';
import 'package:netpilot/diagnostics/rule_explanation.dart';

void main() {
  test('classifies suspect runtime observations as domain errors', () {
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
    expect(insight.suspectCount, 1);
    expect(insight.severity, DomainTroubleshootSeverity.error);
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
