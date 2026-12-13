import '../bridge/models.dart';
import 'diagnostic_report.dart';
import 'domain_filter.dart';
import 'domain_insight.dart';

const defaultRuntimeObservationPanelLimit = 8;

class RuntimeObservationPanelModel {
  const RuntimeObservationPanelModel({
    required this.observations,
    required this.suspectObservations,
    required this.normalObservations,
    required this.samples,
    required this.problemDomains,
    required this.insight,
    required this.hasRuntimeData,
    required this.activeObservationCount,
    required this.suspectObservationCount,
    required this.matchingObservationCount,
    required this.matchingMetricSampleCount,
  });

  final List<RuntimeObservationView> observations;
  final List<RuntimeObservationView> suspectObservations;
  final List<RuntimeObservationView> normalObservations;
  final List<MetricSampleView> samples;
  final List<RuntimeHostSummary> problemDomains;
  final DomainTroubleshootInsight? insight;
  final bool hasRuntimeData;
  final int activeObservationCount;
  final int suspectObservationCount;
  final int matchingObservationCount;
  final int matchingMetricSampleCount;
}

RuntimeObservationPanelModel buildRuntimeObservationPanelModel({
  required RuntimeConfigView config,
  required bool smartRouting,
  required String filterMode,
  required String filterText,
  PathProbeResultView? pathProbeResult,
  int maxItems = defaultRuntimeObservationPanelLimit,
  int maxProblemDomains = defaultRuntimeObservationPanelLimit,
}) {
  final terms = domainFilterTerms(filterText.trim());
  final matchingObservations = matchingRuntimeObservations(
    config,
    filterMode: filterMode,
    terms: terms,
  );
  final observations =
      matchingObservations.take(maxItems).toList(growable: false);
  final suspectObservations = <RuntimeObservationView>[];
  final normalObservations = <RuntimeObservationView>[];
  for (final observation in observations) {
    if (observation.actionableFailure) {
      suspectObservations.add(observation);
    } else {
      normalObservations.add(observation);
    }
  }

  var activeObservationCount = 0;
  var suspectObservationCount = 0;
  for (final observation in config.observations) {
    if (observation.active) {
      activeObservationCount++;
    }
    if (observation.actionableFailure) {
      suspectObservationCount++;
    }
  }

  final matchingSamples = matchingRuntimeMetricSamples(
    config,
    filterMode: filterMode,
    terms: terms,
  );
  final samples = matchingSamples.take(maxItems).toList(growable: false);
  final problemDomains = runtimeHostSummaries(config)
      .where((summary) => summary.needsAttention)
      .take(maxProblemDomains)
      .toList();
  final normalizedFilterText = filterText.trim().toLowerCase();
  final insight = normalizedFilterText.isEmpty
      ? null
      : DomainTroubleshootInsight.fromConfig(
          config: config,
          smartRouting: smartRouting,
          query: filterText,
          pathProbeResult: pathProbeResult,
        );

  return RuntimeObservationPanelModel(
    observations: observations,
    suspectObservations: suspectObservations,
    normalObservations: normalObservations,
    samples: samples,
    problemDomains: problemDomains,
    insight: insight,
    hasRuntimeData: config.observations.isNotEmpty ||
        config.metricSamples.isNotEmpty ||
        config.decisionCache.isNotEmpty,
    activeObservationCount: activeObservationCount,
    suspectObservationCount: suspectObservationCount,
    matchingObservationCount: matchingObservations.length,
    matchingMetricSampleCount: matchingSamples.length,
  );
}

List<RuntimeObservationView> filteredRuntimeObservations(
  RuntimeConfigView config, {
  required String filterMode,
  required List<String> terms,
  int maxItems = defaultRuntimeObservationPanelLimit,
}) =>
    matchingRuntimeObservations(
      config,
      filterMode: filterMode,
      terms: terms,
    ).take(maxItems).toList();

List<RuntimeObservationView> matchingRuntimeObservations(
  RuntimeConfigView config, {
  required String filterMode,
  required List<String> terms,
}) {
  final observations = [...config.observations]
    ..sort((left, right) => right.lastEventAt.compareTo(left.lastEventAt));
  return observations
      .where((observation) =>
          runtimeObservationModeAllowsObservation(filterMode, observation) &&
          runtimeObservationMatchesQuery(observation, terms))
      .toList();
}

List<MetricSampleView> filteredMetricSamples(
  RuntimeConfigView config, {
  required String filterMode,
  required List<String> terms,
  int maxItems = defaultRuntimeObservationPanelLimit,
}) =>
    matchingRuntimeMetricSamples(
      config,
      filterMode: filterMode,
      terms: terms,
    ).take(maxItems).toList();

List<MetricSampleView> matchingRuntimeMetricSamples(
  RuntimeConfigView config, {
  required String filterMode,
  required List<String> terms,
}) {
  final samples = [...config.metricSamples]
    ..sort((left, right) => right.recordedAt.compareTo(left.recordedAt));
  return samples
      .where((sample) =>
          runtimeObservationModeAllowsSample(filterMode, sample) &&
          runtimeMetricSampleMatchesQuery(sample, terms))
      .toList();
}

bool runtimeObservationModeAllowsObservation(
  String filterMode,
  RuntimeObservationView observation,
) {
  return switch (filterMode) {
    'all' => true,
    'suspect' => observation.actionableFailure,
    'active' => observation.active,
    'observations' => true,
    'samples' => false,
    _ => true,
  };
}

bool runtimeObservationModeAllowsSample(
  String filterMode,
  MetricSampleView sample,
) {
  return switch (filterMode) {
    'all' => true,
    'suspect' => sample.actionableFailure,
    'active' => false,
    'observations' => false,
    'samples' => true,
    _ => true,
  };
}

bool runtimeObservationMatchesQuery(
  RuntimeObservationView observation,
  List<String> terms,
) {
  if (terms.isEmpty) {
    return true;
  }
  final haystack = [
    observation.host,
    observation.destination,
    observation.state,
    observation.network,
    observation.rule,
    observation.outbound,
    observation.outboundType,
    observation.reason,
    ...observation.chain,
  ].join(' ').toLowerCase();
  return terms.any(haystack.contains);
}

bool runtimeMetricSampleMatchesQuery(
  MetricSampleView sample,
  List<String> terms,
) {
  if (terms.isEmpty) {
    return true;
  }
  final haystack = [
    sample.matchKind,
    sample.matchValue,
    sample.path.key,
    sample.path.label,
    sample.path.name,
    sample.path.type,
    sample.inconclusive
        ? 'inconclusive'
        : sample.confirmedSuccess
            ? 'success succeeded'
            : 'failed failure',
    sample.failureReason,
  ].join(' ').toLowerCase();
  return terms.any(haystack.contains);
}

/// Mihomo reports chains from the concrete inner node to the outer logical
/// group. Users reason in the opposite direction: selected group, nested
/// groups, then concrete node. [outbound] is commonly the outermost chain item,
/// so it must not be prepended a second time.
List<String> runtimeResolvedPathHops(RuntimeObservationView observation) {
  final hops = <String>[];
  void append(String value) {
    final normalized = value.trim();
    if (normalized.isEmpty) return;
    if (hops.isNotEmpty &&
        hops.last.toLowerCase() == normalized.toLowerCase()) {
      return;
    }
    hops.add(normalized);
  }

  final reversedChain = observation.chain.reversed
      .map((item) => item.trim())
      .where((item) => item.isNotEmpty)
      .toList(growable: false);
  if (reversedChain.isEmpty ||
      reversedChain.first.toLowerCase() !=
          observation.outbound.trim().toLowerCase()) {
    append(observation.outbound);
  }
  reversedChain.forEach(append);
  return List<String>.unmodifiable(hops);
}

List<String> runtimeActualRouteEvidence(RuntimeObservationView observation) {
  final parts = <String>[];
  final rule = observation.rule.trim();
  if (rule.isNotEmpty) parts.add(rule);
  parts.addAll(runtimeResolvedPathHops(observation));
  return List<String>.unmodifiable(parts);
}
