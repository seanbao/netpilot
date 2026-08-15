import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/observation_rule_suggestion.dart';

void main() {
  test('uses observation host as exact domain rule', () {
    final draft = ruleDraftForObservation(
      runtimeConfig(candidatePaths: [
        path(type: 'direct', name: ''),
        path(type: 'selector', name: 'Proxy'),
      ]),
      observation(
        host: 'example.com',
        destination: '203.0.113.10:443',
        outbound: 'Proxy',
      ),
    );

    expect(draft, isNotNull);
    expect(draft!.kind, 'DOMAIN');
    expect(draft.value, 'example.com');
    expect(draft.strategy, 'manual_order');
    expect(draft.candidatePaths.map((path) => path.label), [
      'DIRECT',
      'Proxy',
    ]);
  });

  test('turns IPv4 destination into a CIDR rule when host is missing', () {
    final match = observationRuleMatch(
      observation(host: '', destination: '203.0.113.10:443'),
    );

    expect(match, isNotNull);
    expect(match!.kind, 'IP-CIDR');
    expect(match.value, '203.0.113.10/32');
  });

  test('turns IP host into a CIDR rule instead of a domain rule', () {
    final match = observationRuleMatch(
      observation(host: '198.18.0.35', destination: '198.18.0.35:443'),
    );

    expect(match, isNotNull);
    expect(match!.kind, 'IP-CIDR');
    expect(match.value, '198.18.0.35/32');
  });

  test('turns bracketed IPv6 destination into a CIDR6 rule', () {
    final match = observationRuleMatch(
      observation(host: '', destination: '[2001:db8::1]:443'),
    );

    expect(match, isNotNull);
    expect(match!.kind, 'IP-CIDR6');
    expect(match.value, '2001:db8::1/128');
  });

  test('moves the failed path to the end of candidate paths', () {
    final paths = [
      path(type: 'direct', name: ''),
      path(type: 'selector', name: 'Proxy'),
      path(type: 'selector', name: 'Backup'),
    ];
    final draft = ruleDraftForObservation(
      runtimeConfig(candidatePaths: paths),
      observation(
        host: 'blocked.example.com',
        outbound: 'Proxy',
        chain: ['Proxy', 'Final'],
      ),
    );

    expect(draft, isNotNull);
    expect(draft!.candidatePaths.map((path) => path.label), [
      'DIRECT',
      'Backup',
      'Proxy',
    ]);
  });

  test('falls back to available paths when runtime policy has no candidates',
      () {
    final draft = ruleDraftForObservation(
      runtimeConfig(
        candidatePaths: const [],
        availablePaths: [
          path(type: 'selector', name: 'Proxy'),
          path(type: 'direct', name: ''),
        ],
      ),
      observation(host: 'example.com', outbound: 'DIRECT'),
    );

    expect(draft, isNotNull);
    expect(draft!.candidatePaths.map((path) => path.label), [
      'Proxy',
      'DIRECT',
    ]);
  });

  test('does not create a rule without a match value or paths', () {
    expect(
      ruleDraftForObservation(
        runtimeConfig(candidatePaths: const [], availablePaths: const []),
        observation(host: '', destination: ''),
      ),
      isNull,
    );
    expect(
      ruleDraftForObservation(
        runtimeConfig(candidatePaths: const [], availablePaths: const []),
        observation(host: 'example.com', destination: '203.0.113.10:443'),
      ),
      isNull,
    );
  });

  test('matches direct paths by type, name, label, or chain token', () {
    final direct = path(type: 'direct', name: '');
    final proxy = path(type: 'selector', name: 'Proxy');

    expect(
      pathMatchesObservation(
        direct,
        observation(host: 'example.com', outboundType: 'direct'),
      ),
      isTrue,
    );
    expect(
      pathMatchesObservation(
        proxy,
        observation(host: 'example.com', chain: ['Proxy']),
      ),
      isTrue,
    );
    expect(
      pathMatchesObservation(
        proxy,
        observation(host: 'example.com', outbound: 'DIRECT'),
      ),
      isFalse,
    );
  });
}

RuntimeConfigView runtimeConfig({
  required List<PathRefView> candidatePaths,
  List<PathRefView>? availablePaths,
}) {
  final allPaths = availablePaths ?? candidatePaths;
  return RuntimeConfigView(
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    ),
    runtimePolicy: RuntimePolicyView(
      enabled: true,
      candidatePaths: candidatePaths,
      strategy: 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 512 * 1024,
    ),
    availablePaths: allPaths,
    ruleOverlays: const [],
    decisionCache: const [],
    observations: const [],
    observationTotal: 0,
    metricSamples: const [],
    metricSampleTotal: 0,
  );
}

RuntimeObservationView observation({
  required String host,
  String destination = '203.0.113.10:443',
  String outbound = '',
  String outboundType = '',
  List<String> chain = const [],
}) {
  return RuntimeObservationView(
    state: 'closed',
    host: host,
    destination: destination,
    rule: '',
    outbound: outbound,
    outboundType: outboundType,
    chain: chain,
    uploadBytes: 512,
    downloadBytes: 0,
    createdAt: 1,
    observedAt: 2,
    closedAt: 2,
    suspect: true,
    reason: 'closed without downstream traffic',
  );
}

PathRefView path({required String type, required String name}) {
  return PathRefView(type: type, name: name);
}
