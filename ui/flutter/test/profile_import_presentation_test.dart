import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_import_presentation.dart';

void main() {
  test('clean parsed profile is ready for import', () {
    final presentation = profileImportPresentation(_profile());

    expect(presentation.readiness, ProfileImportReadiness.ready);
    expect(presentation.issues, isEmpty);
    expect(presentation.technicalWarningCount, 0);
  });

  test(
      'a parsed direct MATCH needs no proxy, but unknown warnings stay visible',
      () {
    ProfileImportPresentation inspect(String policy, {bool extra = false}) =>
        profileImportPresentation(
            _profile(nodes: const [], proxyGroups: const [], rules: [
          RouteRuleView(
              raw: 'MATCH,DIRECT', kind: 'MATCH', target: '', policy: policy)
        ], warnings: [
          'no proxies found',
          'no proxy-groups found',
          if (extra) 'unknown capability',
        ]));
    final direct = inspect('DIRECT');
    expect(direct.directMatchOnly, isTrue);
    expect(direct.readiness, ProfileImportReadiness.ready);
    expect(direct.technicalWarningCount, 2);
    for (final uncertain in [
      inspect(''),
      inspect('Proxy'),
      inspect('DIRECT', extra: true)
    ]) {
      expect(uncertain.directMatchOnly, isFalse);
      expect(uncertain.readiness, ProfileImportReadiness.attention);
    }
  });

  test(
      'DNS references need review without blocking VPN or inventing missing groups',
      () {
    final presentation = profileImportPresentation(_profile(
      nodes: const [],
      proxyGroups: const [],
      rules: [
        RouteRuleView(
            raw: 'MATCH,DIRECT', kind: 'MATCH', target: '', policy: 'DIRECT'),
      ],
      warnings: const [
        'no proxies found',
        'no proxy-groups found',
        'dns-outbound-reference',
      ],
    ));
    expect(presentation.directMatchOnly, isTrue);
    expect(presentation.readiness, ProfileImportReadiness.attention);
    expect(presentation.issues, [ProfileImportIssue.dnsOutboundReference]);
    expect(presentation.compatibilityWarningCount, 0);
    expect(presentation.knownTechnicalWarnings,
        contains('dns-outbound-reference'));
  });

  test('missing structured sections become user-facing attention items', () {
    final presentation = profileImportPresentation(
      _profile(
        nodes: const [],
        proxyGroups: const [],
        rules: const [],
        warnings: const [
          'no proxies found',
          'no proxy-groups found',
          'no rules found',
        ],
      ),
    );

    expect(presentation.readiness, ProfileImportReadiness.attention);
    expect(presentation.issues, [
      ProfileImportIssue.noProxyNodes,
      ProfileImportIssue.noProxyGroups,
      ProfileImportIssue.noStaticRules,
    ]);
    expect(presentation.compatibilityWarningCount, 0);
    expect(presentation.technicalWarningCount, 3);
  });

  test('opaque Core warnings stay generic and are never reinterpreted', () {
    final presentation = profileImportPresentation(
      _profile(warnings: const ['future structured warning']),
    );

    expect(presentation.readiness, ProfileImportReadiness.attention);
    expect(presentation.issues, [ProfileImportIssue.compatibilityReview]);
    expect(presentation.compatibilityWarningCount, 1);
    expect(presentation.knownTechnicalWarnings, isEmpty);
  });

  test('owner rule diagnostics retain paired safe paths and root references',
      () {
    final presentation = profileImportPresentation(_profile(warnings: const [
      _ownerRuleWarning,
      'owner-rule-locations-v1:3|UID@rules[0].and[1]@0,'
          'CLASSICAL-RULE-SET@rule-providers[referenced]@2',
    ]));

    expect(presentation.readiness, ProfileImportReadiness.androidVpnBlocked);
    expect(presentation.issues, isEmpty);
    expect(presentation.technicalWarningCount, 1);
    final ownerRules = presentation.ownerRules!;
    expect(ownerRules.count, 3);
    expect(ownerRules.locations.first.kind, 'UID');
    expect(ownerRules.locations.first.location, 'rules[0].and[1]');
    expect(ownerRules.locations.first.isReferenced, isFalse);
    expect(ownerRules.locations.last.externalClassical, isTrue);
    expect(ownerRules.locations.last.rootRuleIndex, 2);
  });

  test('negotiated Android owner support admits package and UID expectations',
      () {
    final supported = profileImportPresentation(
        _profile(warnings: const [
          _ownerRuleWarning,
          'owner-rule-locations-v1:2|UID@rules[0]@0,PROCESS-NAME@rules[1]@1',
        ]),
        androidConnectionOwnerRulesAvailable: true);
    expect(supported.readiness, ProfileImportReadiness.attention);
    expect(supported.ownerRules?.locations, hasLength(2));

    for (final warnings in const [
      [
        _ownerRuleWarning,
        'owner-rule-locations-v1:1|PROCESS-PATH@rules[0]@0',
      ],
      [
        _ownerRuleWarning,
        'owner-rule-locations-v1:1|UID@rules[0]@0',
        'owner-rule-process-lookup-disabled',
      ],
    ]) {
      final blocked = profileImportPresentation(_profile(warnings: warnings),
          androidConnectionOwnerRulesAvailable: true);
      expect(blocked.readiness, ProfileImportReadiness.androidVpnBlocked);
    }
  });

  test(
      'legacy and malformed details keep the blocking summary without raw text',
      () {
    for (final warnings in const [
      [_ownerRuleWarning],
      [
        _ownerRuleWarning,
        'owner-rule-locations-v1:1|UID@rule-providers[secret]@0',
      ],
      [_ownerRuleWarning, 'owner-rule-locations-v1:1|UID@rules[1]@0'],
    ]) {
      final presentation =
          profileImportPresentation(_profile(warnings: warnings));
      expect(presentation.readiness, ProfileImportReadiness.androidVpnBlocked);
      expect(presentation.ownerRules, isNull);
      expect(presentation.knownTechnicalWarnings, [_ownerRuleWarning]);
    }
  });
}

const _ownerRuleWarning =
    'profile contains PROCESS/UID routing rules or referenced classical rules that Core cannot audit; tunnel startup requires Host connection-owner resolution';

ProfileView _profile({
  List<NodeView>? nodes,
  List<ProxyGroupView>? proxyGroups,
  List<RouteRuleView>? rules,
  List<String> warnings = const [],
}) {
  return ProfileView(
    id: 'profile-a',
    sourceName: 'profile.yaml',
    configHash: 'config',
    engine: 'mihomo',
    nodes: nodes ??
        [
          NodeView.fromJson(const {
            'display_name': 'node-a',
            'type': 'vless',
            'endpoint_hash': 'endpoint',
          }),
        ],
    proxyGroups: proxyGroups ??
        [
          ProxyGroupView.fromJson(const {
            'name': 'Proxy',
            'type': 'select',
          }),
        ],
    rules: rules ??
        [
          RouteRuleView.fromJson(const {
            'raw': 'MATCH,Proxy',
            'kind': 'MATCH',
            'target': 'Proxy',
          }),
        ],
    warnings: warnings,
  );
}
