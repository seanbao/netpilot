import 'dart:io';

import '../bridge/models.dart';
import 'domain_filter.dart';

enum RuleExplanationLayer {
  decisionCache,
  fixedOverlay,
  ruleOverlay,
  importedStaticRule,
  runtimePolicy,
  availablePaths,
  disabled,
  unknown,
}

enum RuleExplanationRollback {
  clearCache,
  editRule,
  addRule,
  none,
}

String ruleExplanationLayerKey(RuleExplanationLayer layer) {
  return switch (layer) {
    RuleExplanationLayer.decisionCache => 'decision_cache',
    RuleExplanationLayer.fixedOverlay => 'fixed_overlay',
    RuleExplanationLayer.ruleOverlay => 'rule_overlay',
    RuleExplanationLayer.importedStaticRule => 'imported_static_rule',
    RuleExplanationLayer.runtimePolicy => 'runtime_policy',
    RuleExplanationLayer.availablePaths => 'available_paths',
    RuleExplanationLayer.disabled => 'disabled',
    RuleExplanationLayer.unknown => 'unknown',
  };
}

String ruleExplanationRollbackKey(RuleExplanationRollback rollback) {
  return switch (rollback) {
    RuleExplanationRollback.clearCache => 'clear_cache',
    RuleExplanationRollback.editRule => 'edit_rule',
    RuleExplanationRollback.addRule => 'add_rule',
    RuleExplanationRollback.none => 'none',
  };
}

RuleExplanationLayer compiledRuntimeRuleLayer(
  CompiledRuntimeRuleView rule,
) {
  return switch (rule.source) {
    'decision_cache' => RuleExplanationLayer.decisionCache,
    'fixed_overlay' => RuleExplanationLayer.fixedOverlay,
    'overlay_primary' => RuleExplanationLayer.ruleOverlay,
    'runtime_policy' => RuleExplanationLayer.runtimePolicy,
    'imported_static_rule' => RuleExplanationLayer.importedStaticRule,
    _ => RuleExplanationLayer.unknown,
  };
}

RuleExplanationRollback compiledRuntimeRuleRollback(
  CompiledRuntimeRuleView rule,
) {
  return switch (compiledRuntimeRuleLayer(rule)) {
    RuleExplanationLayer.decisionCache => RuleExplanationRollback.clearCache,
    RuleExplanationLayer.fixedOverlay ||
    RuleExplanationLayer.ruleOverlay =>
      RuleExplanationRollback.editRule,
    RuleExplanationLayer.importedStaticRule ||
    RuleExplanationLayer.disabled =>
      RuleExplanationRollback.addRule,
    RuleExplanationLayer.runtimePolicy ||
    RuleExplanationLayer.availablePaths ||
    RuleExplanationLayer.unknown =>
      RuleExplanationRollback.none,
  };
}

class RuleExplanation {
  const RuleExplanation({
    required this.target,
    required this.layer,
    required this.matchKind,
    required this.matchValue,
    required this.selectedPath,
    required this.candidatePaths,
    required this.strategy,
    required this.reason,
    required this.source,
    required this.rollback,
    this.decisionCache,
    this.ruleOverlay,
  });

  final String target;
  final RuleExplanationLayer layer;
  final String matchKind;
  final String matchValue;
  final PathRefView? selectedPath;
  final List<PathRefView> candidatePaths;
  final String strategy;
  final String reason;
  final String source;
  final RuleExplanationRollback rollback;
  final DecisionCacheView? decisionCache;
  final RuleOverlayView? ruleOverlay;

  bool get hasSelectedPath => selectedPath != null;
  bool get hasCandidates => candidatePaths.isNotEmpty;
  bool get canRollback => rollback != RuleExplanationRollback.none;
}

RuleExplanation explainRoutingForQuery({
  required RuntimeConfigView config,
  required bool smartRouting,
  required String query,
  List<RuntimeObservationView> observations = const [],
  List<MetricSampleView> samples = const [],
  List<DecisionCacheView> caches = const [],
}) {
  final target = _targetForQuery(query, observations, samples, caches);
  if (!smartRouting) {
    return _staticOrDisabledExplanation(
      target: target,
      observations: observations,
    );
  }

  final fixedOverlay = _firstMatchingFixedOverlay(config.ruleOverlays, target);
  if (fixedOverlay != null) {
    return RuleExplanation(
      target: target.value,
      layer: RuleExplanationLayer.fixedOverlay,
      matchKind: fixedOverlay.kind,
      matchValue: fixedOverlay.value,
      selectedPath: fixedOverlay.fixedPath,
      candidatePaths: const [],
      strategy: fixedOverlay.strategy,
      reason: 'manually fixed path',
      source: 'rule_overlay_fixed',
      rollback: RuleExplanationRollback.editRule,
      ruleOverlay: fixedOverlay,
    );
  }

  final learningEnabled = config.runtimePolicy.enabled;

  final overlay = _firstMatchingCandidateOverlay(config.ruleOverlays, target);
  if (overlay != null) {
    return RuleExplanation(
      target: target.value,
      layer: RuleExplanationLayer.ruleOverlay,
      matchKind: overlay.kind,
      matchValue: overlay.value,
      selectedPath: null,
      candidatePaths: overlay.candidatePaths,
      strategy: overlay.strategy,
      reason: 'canonical RoutePlan selects a path for each new connection',
      source: 'rule_overlay',
      rollback: RuleExplanationRollback.editRule,
      ruleOverlay: overlay,
    );
  }

  final staticObservation = _firstStaticObservation(observations);
  if (staticObservation != null) {
    final (kind, value) = _observationRule(staticObservation.rule);
    return RuleExplanation(
      target: target.value,
      layer: RuleExplanationLayer.importedStaticRule,
      matchKind: kind,
      matchValue: value,
      selectedPath: _pathFromObservation(staticObservation),
      candidatePaths: const [],
      strategy: '',
      reason: staticObservation.rule,
      source: 'imported_static_rule',
      rollback: RuleExplanationRollback.addRule,
    );
  }

  if (learningEnabled && config.runtimePolicy.candidatePaths.isNotEmpty) {
    return RuleExplanation(
      target: target.value,
      layer: RuleExplanationLayer.runtimePolicy,
      matchKind: 'MATCH',
      matchValue: '',
      selectedPath: null,
      candidatePaths: config.runtimePolicy.candidatePaths,
      strategy: config.runtimePolicy.strategy,
      reason: 'canonical RoutePlan selects a path for each new connection',
      source: 'runtime_policy',
      rollback: RuleExplanationRollback.none,
    );
  }

  if (config.availablePaths.isNotEmpty) {
    return RuleExplanation(
      target: target.value,
      layer: RuleExplanationLayer.availablePaths,
      matchKind: 'MATCH',
      matchValue: '',
      selectedPath: config.availablePaths.first,
      candidatePaths:
          config.availablePaths.take(runtimePolicyPathLimit).toList(),
      strategy: 'manual_order',
      reason: 'fallback to available paths',
      source: 'available_paths',
      rollback: RuleExplanationRollback.none,
    );
  }

  return RuleExplanation(
    target: target.value,
    layer: RuleExplanationLayer.unknown,
    matchKind: '',
    matchValue: '',
    selectedPath: null,
    candidatePaths: const [],
    strategy: '',
    reason: 'no matching runtime evidence',
    source: '',
    rollback: RuleExplanationRollback.none,
  );
}

_RuleTarget _targetForQuery(
  String query,
  List<RuntimeObservationView> observations,
  List<MetricSampleView> samples,
  List<DecisionCacheView> caches,
) {
  final host = domainFilterHost(query);
  if (host.isNotEmpty) {
    return _RuleTarget(host);
  }
  for (final observation in observations) {
    final observationHost = domainFilterHost(observation.host);
    if (observationHost.isNotEmpty) {
      return _RuleTarget(observationHost);
    }
  }
  for (final sample in samples) {
    if (sample.matchValue.trim().isNotEmpty) {
      return _RuleTarget(sample.matchValue.trim().toLowerCase());
    }
  }
  for (final cache in caches) {
    if (cache.matchValue.trim().isNotEmpty) {
      return _RuleTarget(cache.matchValue.trim().toLowerCase());
    }
  }
  return _RuleTarget(query.trim().toLowerCase());
}

RuleExplanation _staticOrDisabledExplanation({
  required _RuleTarget target,
  required List<RuntimeObservationView> observations,
}) {
  final observation = _firstStaticObservation(observations);
  if (observation != null) {
    final (kind, value) = _observationRule(observation.rule);
    return RuleExplanation(
      target: target.value,
      layer: RuleExplanationLayer.disabled,
      matchKind: kind,
      matchValue: value,
      selectedPath: _pathFromObservation(observation),
      candidatePaths: const [],
      strategy: '',
      reason: observation.rule,
      source: 'imported_static_rule',
      rollback: RuleExplanationRollback.addRule,
    );
  }
  return RuleExplanation(
    target: target.value,
    layer: RuleExplanationLayer.disabled,
    matchKind: '',
    matchValue: '',
    selectedPath: null,
    candidatePaths: const [],
    strategy: '',
    reason: 'dynamic rules disabled',
    source: 'imported_static_rule',
    rollback: RuleExplanationRollback.addRule,
  );
}

RuleOverlayView? _firstMatchingFixedOverlay(
  List<RuleOverlayView> overlays,
  _RuleTarget target,
) {
  for (final overlay in overlays) {
    if (!overlay.enabled || overlay.fixedPath == null) {
      continue;
    }
    if (_ruleMatchesTarget(overlay.kind, overlay.value, target)) {
      return overlay;
    }
  }
  return null;
}

RuleOverlayView? _firstMatchingCandidateOverlay(
  List<RuleOverlayView> overlays,
  _RuleTarget target,
) {
  for (final overlay in overlays) {
    if (!overlay.enabled ||
        overlay.fixedPath != null ||
        overlay.candidatePaths.isEmpty) {
      continue;
    }
    if (_ruleMatchesTarget(overlay.kind, overlay.value, target)) {
      return overlay;
    }
  }
  return null;
}

bool _ruleMatchesTarget(String kind, String value, _RuleTarget target) {
  final normalizedKind = kind.trim().toUpperCase();
  final normalizedValue = value.trim().toLowerCase();
  final targetValue = target.value;
  if (normalizedKind == 'MATCH') {
    return true;
  }
  if (normalizedKind == 'DOMAIN') {
    return normalizedValue.isNotEmpty && normalizedValue == targetValue;
  }
  if (normalizedKind == 'DOMAIN-SUFFIX') {
    return _domainHasSuffix(targetValue, normalizedValue);
  }
  if (normalizedKind == 'DOMAIN-KEYWORD') {
    return normalizedValue.isNotEmpty && targetValue.contains(normalizedValue);
  }
  if (normalizedKind == 'IP-CIDR' || normalizedKind == 'IP-CIDR6') {
    return _cidrContainsValue(normalizedValue, targetValue);
  }
  return false;
}

bool _domainHasSuffix(String domain, String suffix) {
  final normalizedDomain = domain.trim().toLowerCase().replaceAll(
        RegExp(r'^\.+|\.+$'),
        '',
      );
  final normalizedSuffix = suffix.trim().toLowerCase().replaceAll(
        RegExp(r'^\.+|\.+$'),
        '',
      );
  if (normalizedDomain.isEmpty || normalizedSuffix.isEmpty) {
    return false;
  }
  return normalizedDomain == normalizedSuffix ||
      normalizedDomain.endsWith('.$normalizedSuffix');
}

bool _cidrContainsValue(String cidr, String value) {
  final parts = cidr.split('/');
  if (parts.length != 2) {
    return false;
  }
  final prefixAddress = InternetAddress.tryParse(parts[0]);
  final prefixLength = int.tryParse(parts[1]);
  final valueAddress = InternetAddress.tryParse(
    value.replaceAll('[', '').replaceAll(']', '').split('/').first,
  );
  if (prefixAddress == null || prefixLength == null || valueAddress == null) {
    return false;
  }
  final prefixBytes = prefixAddress.rawAddress;
  final valueBytes = valueAddress.rawAddress;
  if (prefixBytes.length != valueBytes.length) {
    return false;
  }
  final bitLength = prefixBytes.length * 8;
  if (prefixLength < 0 || prefixLength > bitLength) {
    return false;
  }
  var remaining = prefixLength;
  for (var index = 0; index < prefixBytes.length; index++) {
    if (remaining <= 0) {
      return true;
    }
    final bits = remaining >= 8 ? 8 : remaining;
    final mask = 0xff << (8 - bits) & 0xff;
    if ((prefixBytes[index] & mask) != (valueBytes[index] & mask)) {
      return false;
    }
    remaining -= bits;
  }
  return true;
}

RuntimeObservationView? _firstStaticObservation(
  List<RuntimeObservationView> observations,
) {
  for (final observation in observations) {
    if (observation.rule.trim().isNotEmpty) {
      return observation;
    }
  }
  return observations.isEmpty ? null : observations.first;
}

PathRefView? _pathFromObservation(RuntimeObservationView observation) {
  // This section explains the configured rule. Outbound and its type belong
  // to the returned connection, which may have selected a different route.
  final decision = observation.routeDecision;
  final original = decision?.originalAdapter.trim() ?? '';
  if (original.isNotEmpty) {
    if (original == 'DIRECT') return PathRefView(type: 'direct', name: '');
    return PathRefView(
      type: decision?.originalLeaf == original ? 'proxy' : 'proxy_group',
      name: original,
    );
  }
  if (observation.routeSource == RuntimeRouteSource.netpilot) return null;
  // Older observations have no decision fields.
  final outbound = observation.outbound.trim();
  if (outbound.isEmpty) {
    return null;
  }
  if (observation.outboundType == 'direct' ||
      outbound.toUpperCase() == 'DIRECT') {
    return PathRefView(type: 'direct', name: '');
  }
  return PathRefView(
    type: observation.outboundType.isEmpty
        ? 'proxy_group'
        : observation.outboundType,
    name: outbound,
  );
}

(String, String) _observationRule(String rule) {
  // Android and desktop emit Type,payload. Older rows use TYPE payload.
  // Only the first separator belongs to the envelope.
  final raw = rule.trim();
  final separator = RegExp(r'\s*,\s*|\s+').firstMatch(raw);
  final kind = raw.substring(0, separator?.start).toUpperCase();
  final value = separator == null ? '' : raw.substring(separator.end);
  final normalized = switch (kind) {
    'DOMAINSUFFIX' => 'DOMAIN-SUFFIX',
    'DOMAINKEYWORD' => 'DOMAIN-KEYWORD',
    'RULESET' => 'RULE-SET',
    'IPCIDR' => value.contains(':') ? 'IP-CIDR6' : 'IP-CIDR',
    'IPCIDR6' => 'IP-CIDR6',
    _ => kind,
  };
  return (normalized, value);
}

class _RuleTarget {
  const _RuleTarget(this.value);

  final String value;
}
