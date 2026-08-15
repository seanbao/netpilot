import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/runtime_policy_editor.dart';

void main() {
  test('compares every policy field and preserves candidate-path order', () {
    final current = policy();
    final same = current.copyWith(
      candidatePaths: [
        for (final path in current.candidatePaths)
          PathRefView(type: path.type, name: path.name),
      ],
    );
    final reordered = current.copyWith(
      candidatePaths: current.candidatePaths.reversed.toList(),
    );

    expect(runtimePoliciesEqual(current, same), isTrue);
    expect(runtimePoliciesEqual(current, reordered), isFalse);
    expect(
      runtimePoliciesEqual(
        current,
        current.copyWith(probeTimeoutMs: current.probeTimeoutMs + 1),
      ),
      isFalse,
    );
  });

  test('normalizes path selection against available paths', () {
    final availablePaths = paths();
    final selected = [
      PathRefView(type: 'selector', name: 'Proxy'),
      PathRefView(type: 'selector', name: 'Proxy'),
      PathRefView(type: 'selector', name: 'Removed'),
      PathRefView(type: 'direct', name: ''),
    ];

    final normalized = normalizePathSelection(
      selectedPaths: selected,
      availablePaths: availablePaths,
    );

    expect(normalized, [same(availablePaths[1]), same(availablePaths[0])]);
  });

  test('moves path selection without wrapping outside bounds', () {
    final selected = paths();

    expect(movePathSelection(selected, 1, -1).map((path) => path.key), [
      'selector:Proxy',
      'direct:',
      'selector:Auto',
    ]);
    expect(movePathSelection(selected, 0, -1), same(selected));
    expect(movePathSelection(selected, 2, 1), same(selected));
  });

  test('builds runtime policy with normalized candidate paths', () {
    final result = buildRuntimePolicyWithCandidatePaths(
      policy: policy(),
      selectedPaths: [
        PathRefView(type: 'selector', name: 'Auto'),
        PathRefView(type: 'selector', name: 'Removed'),
        PathRefView(type: 'selector', name: 'Auto'),
      ],
      availablePaths: paths(),
    );

    expect(result.isValid, isTrue);
    final runtimePolicy = result.policy!;
    expect(runtimePolicy.strategy, 'balanced');
    expect(runtimePolicy.logLevel, 'error');
    expect(runtimePolicy.candidatePaths.map((path) => path.key), [
      'selector:Auto',
    ]);
  });

  test(
      'rejects runtime policy candidate paths when all selected paths vanished',
      () {
    final result = buildRuntimePolicyWithCandidatePaths(
      policy: policy(),
      selectedPaths: [PathRefView(type: 'selector', name: 'Removed')],
      availablePaths: paths(),
    );

    expect(result.policy, isNull);
    expect(result.error, RuntimePolicyEditorError.paths);
    expect(result.error?.validationKey, 'paths');
  });

  test('builds direct-then-proxy and proxy-then-direct fallback policies', () {
    final directThenProxy = buildDirectProxyFallbackPolicy(
      policy: policy(),
      availablePaths: paths(),
      directFirst: true,
    ).policy!;
    final proxyThenDirect = buildDirectProxyFallbackPolicy(
      policy: policy(),
      availablePaths: paths(),
      directFirst: false,
    ).policy!;

    expect(directThenProxy.strategy, 'manual_order');
    expect(directThenProxy.candidatePaths.map((path) => path.key), [
      'direct:',
      'selector:Proxy',
    ]);
    expect(proxyThenDirect.candidatePaths.map((path) => path.key), [
      'selector:Proxy',
      'direct:',
    ]);
  });

  test('treats direct as a canonical path when available paths omit it', () {
    final result = buildDirectProxyFallbackPolicy(
      policy: policy(),
      availablePaths: [PathRefView(type: 'selector', name: 'Proxy')],
      directFirst: true,
    );

    expect(result.isValid, isTrue);
    expect(result.policy!.candidatePaths.map((path) => path.key), [
      'direct:',
      'selector:Proxy',
    ]);
  });

  test('rejects fallback policy when no proxy or node path exists', () {
    final result = buildDirectProxyFallbackPolicy(
      policy: policy(),
      availablePaths: [PathRefView(type: 'direct', name: '')],
      directFirst: true,
    );

    expect(result.policy, isNull);
    expect(result.error, RuntimePolicyEditorError.paths);
  });

  test('finds first non-direct path and canonical direct path', () {
    final availablePaths = paths();

    expect(firstNonDirectPath(availablePaths), same(availablePaths[1]));
    expect(firstNonDirectPath([PathRefView(type: 'direct', name: '')]), isNull);
    expect(directPathForPolicy(paths()).key, 'direct:');
    expect(
        directPathForPolicy([PathRefView(type: 'selector', name: 'Proxy')]).key,
        'direct:');
  });
}

RuntimePolicyView policy() => RuntimePolicyView(
      enabled: true,
      candidatePaths: paths(),
      strategy: 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 512 * 1024,
    );

List<PathRefView> paths() => [
      PathRefView(type: 'direct', name: ''),
      PathRefView(type: 'selector', name: 'Proxy'),
      PathRefView(type: 'selector', name: 'Auto'),
    ];
