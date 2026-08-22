import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/rule_overlay_editor.dart';

void main() {
  test('builds candidate-path draft from selected keys in order', () {
    final result = buildRuleOverlayDraft(
      kind: 'DOMAIN-SUFFIX',
      value: ' example.com ',
      pathMode: ruleOverlayCandidatePathMode,
      strategy: 'manual_order',
      cacheTtlSeconds: 60,
      candidatePathKeys: ['selector:Proxy', 'missing:path', 'direct:'],
      fixedPathKey: null,
      availablePaths: paths(),
    );

    expect(result.isValid, isTrue);
    final draft = result.draft!;
    expect(draft.kind, 'DOMAIN-SUFFIX');
    expect(draft.value, 'example.com');
    expect(draft.strategy, 'manual_order');
    expect(draft.cacheTtlSeconds, 60);
    expect(draft.fixedPath, isNull);
    expect(draft.candidatePaths.map((path) => path.key), [
      'selector:Proxy',
      'direct:',
    ]);
  });

  test('restored drafts exceeding the candidate limit require editing', () {
    final paths = List.generate(runtimePolicyPathLimit + 1,
        (i) => PathRefView(type: 'node', name: 'Node-$i'));
    final result = buildRuleOverlayDraft(
      kind: 'MATCH',
      value: '',
      pathMode: ruleOverlayCandidatePathMode,
      strategy: 'balanced',
      cacheTtlSeconds: 60,
      candidatePathKeys: paths.map((p) => p.key),
      fixedPathKey: null,
      availablePaths: paths,
    );
    expect(result.error, RuleOverlayEditorError.pathLimit);
  });

  test('builds fixed-path draft and preserves existing rule identity', () {
    final result = buildRuleOverlayDraft(
      id: 'rule_1',
      name: 'Pinned download',
      enabled: false,
      kind: 'DOMAIN',
      value: 'blocked.example.com',
      pathMode: ruleOverlayFixedPathMode,
      strategy: 'latency_first',
      cacheTtlSeconds: 604800,
      candidatePathKeys: ['selector:Proxy'],
      fixedPathKey: 'direct:',
      availablePaths: paths(),
    );

    expect(result.isValid, isTrue);
    final draft = result.draft!;
    expect(draft.id, 'rule_1');
    expect(draft.name, 'Pinned download');
    expect(draft.enabled, isFalse);
    expect(draft.candidatePaths, isEmpty);
    expect(draft.fixedPath?.key, 'direct:');
  });

  test('allows MATCH without a value', () {
    final result = buildRuleOverlayDraft(
      kind: 'MATCH',
      value: ' ignored ',
      pathMode: ruleOverlayCandidatePathMode,
      strategy: 'balanced',
      cacheTtlSeconds: 604800,
      candidatePathKeys: ['selector:Proxy'],
      fixedPathKey: null,
      availablePaths: paths(),
    );

    expect(result.isValid, isTrue);
    expect(result.draft!.value, '');
  });

  test('rejects empty value for non-MATCH rules', () {
    final result = buildRuleOverlayDraft(
      kind: 'DOMAIN',
      value: '   ',
      pathMode: ruleOverlayCandidatePathMode,
      strategy: 'balanced',
      cacheTtlSeconds: 604800,
      candidatePathKeys: ['selector:Proxy'],
      fixedPathKey: null,
      availablePaths: paths(),
    );

    expect(result.draft, isNull);
    expect(result.error, RuleOverlayEditorError.value);
    expect(result.error?.validationKey, 'value');
  });

  test('rejects candidate mode with no valid selected path', () {
    final result = buildRuleOverlayDraft(
      kind: 'IP-CIDR6',
      value: '2001:db8::1/128',
      pathMode: ruleOverlayCandidatePathMode,
      strategy: 'balanced',
      cacheTtlSeconds: 604800,
      candidatePathKeys: ['missing:path'],
      fixedPathKey: null,
      availablePaths: paths(),
    );

    expect(result.draft, isNull);
    expect(result.error, RuleOverlayEditorError.paths);
    expect(result.error?.validationKey, 'paths');
  });

  test('rejects fixed mode without a valid fixed path', () {
    final result = buildRuleOverlayDraft(
      kind: 'DOMAIN',
      value: 'example.com',
      pathMode: ruleOverlayFixedPathMode,
      strategy: 'balanced',
      cacheTtlSeconds: 604800,
      candidatePathKeys: ['selector:Proxy'],
      fixedPathKey: 'missing:path',
      availablePaths: paths(),
    );

    expect(result.draft, isNull);
    expect(result.error, RuleOverlayEditorError.fixedPath);
    expect(result.error?.validationKey, 'fixed_path');
  });

  test('resolves paths by key without changing available path objects', () {
    final availablePaths = paths();

    expect(pathRefForKey('selector:Proxy', availablePaths),
        same(availablePaths[1]));
    expect(pathRefForKey(null, availablePaths), isNull);
    expect(pathRefsForKeys(['direct:', 'missing:path'], availablePaths),
        [same(availablePaths[0])]);
  });
}

List<PathRefView> paths() => [
      PathRefView(type: 'direct', name: ''),
      PathRefView(type: 'selector', name: 'Proxy'),
      PathRefView(type: 'selector', name: 'Auto'),
    ];
