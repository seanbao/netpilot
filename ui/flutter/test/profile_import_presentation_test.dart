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
  });
}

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
