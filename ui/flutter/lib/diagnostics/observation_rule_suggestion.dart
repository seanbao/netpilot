import '../bridge/models.dart';

RuleOverlayDraft? ruleDraftForObservation(
  RuntimeConfigView config,
  RuntimeObservationView observation,
) {
  final match = observationRuleMatch(observation);
  if (match == null) {
    return null;
  }
  final candidates = fallbackPathsForObservation(config, observation);
  if (candidates.isEmpty) {
    return null;
  }
  return RuleOverlayDraft(
    kind: match.kind,
    value: match.value,
    strategy: 'manual_order',
    candidatePaths: candidates,
  );
}

class ObservationRuleMatch {
  const ObservationRuleMatch({
    required this.kind,
    required this.value,
  });

  final String kind;
  final String value;
}

ObservationRuleMatch? observationRuleMatch(
  RuntimeObservationView observation,
) {
  final host = observation.host.trim();
  if (host.isNotEmpty) {
    return _matchForHostOrAddress(host);
  }
  final destination = observationHostOrAddress(observation.destination);
  if (destination.isEmpty) {
    return null;
  }
  return _matchForHostOrAddress(destination);
}

ObservationRuleMatch _matchForHostOrAddress(String value) {
  if (_isIpv4(value)) {
    return ObservationRuleMatch(kind: 'IP-CIDR', value: '$value/32');
  }
  if (_isIpv6(value)) {
    return ObservationRuleMatch(kind: 'IP-CIDR6', value: '$value/128');
  }
  return ObservationRuleMatch(kind: 'DOMAIN', value: value);
}

String observationHostOrAddress(String destination) {
  final value = destination.trim();
  if (value.isEmpty) {
    return '';
  }
  if (value.startsWith('[')) {
    final end = value.indexOf(']');
    if (end > 1) {
      return value.substring(1, end);
    }
  }
  final portIndex = value.lastIndexOf(':');
  if (portIndex > 0 && value.indexOf(':') == portIndex) {
    return value.substring(0, portIndex);
  }
  return value;
}

List<PathRefView> fallbackPathsForObservation(
  RuntimeConfigView config,
  RuntimeObservationView observation,
) {
  final base = config.runtimePolicy.candidatePaths.isNotEmpty
      ? config.runtimePolicy.candidatePaths
      : config.availablePaths;
  if (base.isEmpty) {
    return const [];
  }
  final failedIndex = base.indexWhere(
    (path) => pathMatchesObservation(path, observation),
  );
  if (failedIndex < 0 || base.length == 1) {
    return [...base];
  }
  final failed = base[failedIndex];
  return [
    for (var index = 0; index < base.length; index++)
      if (index != failedIndex) base[index],
    failed,
  ];
}

bool pathMatchesObservation(
  PathRefView path,
  RuntimeObservationView observation,
) {
  final tokens = [
    observation.outbound,
    observation.outboundType,
    ...observation.chain,
  ]
      .map((value) => value.trim().toLowerCase())
      .where((value) => value.isNotEmpty);
  final labels = [
    path.label,
    path.name,
    path.type,
    if (path.type == 'direct') 'direct',
  ]
      .map((value) => value.trim().toLowerCase())
      .where((value) => value.isNotEmpty);
  for (final token in tokens) {
    for (final label in labels) {
      if (token == label) {
        return true;
      }
    }
  }
  return false;
}

bool _isIpv4(String value) {
  final parts = value.split('.');
  if (parts.length != 4) {
    return false;
  }
  for (final part in parts) {
    final number = int.tryParse(part);
    if (number == null || number < 0 || number > 255) {
      return false;
    }
    if (part.length > 1 && part.startsWith('0')) {
      return false;
    }
  }
  return true;
}

bool _isIpv6(String value) {
  if (!value.contains(':')) {
    return false;
  }
  return Uri.tryParse('http://[$value]')?.host.isNotEmpty ?? false;
}
