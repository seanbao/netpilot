import '../bridge/models.dart';
import 'domain_filter.dart';
import 'path_probe_coverage.dart';
import 'rule_explanation.dart';

enum DomainTroubleshootSeverity { neutral, success, warning, error }

class DomainTroubleshootInsight {
  DomainTroubleshootInsight({
    required this.host,
    required this.keywordQuery,
    required this.matchedHosts,
    required this.smartRouting,
    required this.observations,
    required this.samples,
    required this.caches,
    required this.pathProbeResult,
    required this.ruleExplanation,
  });

  final String host;
  final bool keywordQuery;
  final List<String> matchedHosts;
  final bool smartRouting;
  final List<RuntimeObservationView> observations;
  final List<MetricSampleView> samples;
  final List<DecisionCacheView> caches;
  final PathProbeResultView? pathProbeResult;
  final RuleExplanation ruleExplanation;

  factory DomainTroubleshootInsight.fromConfig({
    required RuntimeConfigView config,
    required bool smartRouting,
    required String query,
    required PathProbeResultView? pathProbeResult,
  }) {
    final terms = domainFilterTerms(query);
    final parsedHost = domainFilterHost(query);
    final host = parsedHost.isEmpty ? query.trim() : parsedHost;

    bool matches(String value) {
      final haystack = value.toLowerCase();
      return terms.isEmpty || terms.any(haystack.contains);
    }

    final observations = config.observations
        .where((observation) => matches([
              observation.host,
              observation.destination,
              observation.state,
              observation.rule,
              observation.outbound,
              ...observation.chain,
              observation.reason,
            ].join(' ')))
        .toList()
      ..sort((a, b) => b.lastEventAt.compareTo(a.lastEventAt));
    final samples = config.metricSamples
        .where((sample) => matches([
              sample.matchKind,
              sample.matchValue,
              sample.path.label,
              sample.path.name,
              sample.path.type,
              sample.failureReason,
            ].join(' ')))
        .toList()
      ..sort((a, b) => b.recordedAt.compareTo(a.recordedAt));
    final caches = config.decisionCache
        .where((cache) => matches([
              cache.matchKind,
              cache.matchValue,
              cache.selectedPath.label,
              cache.selectedPath.name,
              cache.selectedPath.type,
              cache.reason,
            ].join(' ')))
        .toList()
      ..sort((a, b) => b.lastSampleAt.compareTo(a.lastSampleAt));
    final probe =
        pathProbeMatchesTerms(pathProbeResult, terms) ? pathProbeResult : null;
    final matchedHosts = matchedDomainHosts(
      observations: observations,
      samples: samples,
      caches: caches,
      terms: terms,
    );
    final ruleExplanation = explainRoutingForQuery(
      config: config,
      smartRouting: smartRouting,
      query: query,
      observations: observations,
      samples: samples,
      caches: caches,
    );

    return DomainTroubleshootInsight(
      host: host.isEmpty ? query.trim() : host,
      keywordQuery: isKeywordDomainQuery(host),
      matchedHosts: matchedHosts,
      smartRouting: smartRouting,
      observations: observations,
      samples: samples,
      caches: caches,
      pathProbeResult: probe,
      ruleExplanation: ruleExplanation,
    );
  }

  bool get pathProbeMatches => pathProbeResult != null;
  int get pathProbeOkCount {
    final result = pathProbeResult;
    return result == null ? 0 : PathProbeCoverage.fromResult(result).okCount;
  }

  int get pathProbeFailedCount {
    final result = pathProbeResult;
    return result == null
        ? 0
        : PathProbeCoverage.fromResult(result).failedCount;
  }

  int get pathProbeReturnedCount {
    final result = pathProbeResult;
    return result == null
        ? 0
        : PathProbeCoverage.fromResult(result).returnedCount;
  }

  int get pathProbeTotalCount {
    final result = pathProbeResult;
    return result == null ? 0 : PathProbeCoverage.fromResult(result).totalCount;
  }

  bool get pathProbeCoverageIncomplete {
    final result = pathProbeResult;
    return result != null && PathProbeCoverage.fromResult(result).incomplete;
  }

  bool get pathProbeAllFailed =>
      pathProbeMatches && pathProbeOkCount == 0 && pathProbeFailedCount > 0;
  bool get pathProbePartiallyFailed =>
      pathProbeMatches && pathProbeOkCount > 0 && pathProbeFailedCount > 0;
  int get suspectCount =>
      observations.where((observation) => observation.suspect).length;
  int get activeCount =>
      observations.where((observation) => observation.active).length;
  int get failedSampleCount => samples
      .where((sample) => !sample.success || sample.failureReason.isNotEmpty)
      .length;
  int get successSampleCount => samples
      .where((sample) => sample.success && sample.failureReason.isEmpty)
      .length;

  bool get cachedPathHasRecentFailure {
    if (caches.isEmpty || samples.isEmpty) {
      return false;
    }
    final selected = caches.first.selectedPath.key;
    return samples.any(
      (sample) =>
          sample.path.key == selected &&
          (!sample.success || sample.failureReason.isNotEmpty),
    );
  }

  DomainTroubleshootSeverity get severity {
    if (pathProbeAllFailed ||
        cachedPathHasRecentFailure ||
        suspectCount > 0 ||
        (failedSampleCount > 0 && successSampleCount == 0)) {
      return DomainTroubleshootSeverity.error;
    }
    if (pathProbeCoverageIncomplete ||
        pathProbePartiallyFailed ||
        failedSampleCount > 0) {
      return DomainTroubleshootSeverity.warning;
    }
    if (activeCount > 0) {
      return DomainTroubleshootSeverity.warning;
    }
    if (successSampleCount > 0 || pathProbeOkCount > 0) {
      return DomainTroubleshootSeverity.success;
    }
    return DomainTroubleshootSeverity.neutral;
  }
}

List<String> matchedDomainHosts({
  required List<RuntimeObservationView> observations,
  required List<MetricSampleView> samples,
  required List<DecisionCacheView> caches,
  required List<String> terms,
}) {
  final out = <String>[];

  void add(String value) {
    final host = domainFilterHost(value);
    if (host.isEmpty) {
      return;
    }
    if (terms.isNotEmpty &&
        !terms.any((term) => host.contains(term) || term.contains(host))) {
      return;
    }
    if (!out.contains(host)) {
      out.add(host);
    }
  }

  for (final observation in observations) {
    add(observation.host);
    add(observation.destination);
  }
  for (final sample in samples) {
    if (sample.matchKind.toUpperCase().startsWith('DOMAIN')) {
      add(sample.matchValue);
    }
  }
  for (final cache in caches) {
    if (cache.matchKind.toUpperCase().startsWith('DOMAIN')) {
      add(cache.matchValue);
    }
  }
  out.sort();
  return out;
}

bool pathProbeMatchesTerms(PathProbeResultView? result, List<String> terms) {
  if (result == null || terms.isEmpty) {
    return false;
  }
  return domainHostMatchesTerms(result.url, terms);
}
