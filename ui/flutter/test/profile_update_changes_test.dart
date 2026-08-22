import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_update_changes.dart';

void main() {
  test('same totals expose endpoint, node type, group type and rule changes',
      () {
    final changes = profileUpdateChanges(
      before: _profile(
        nodes: [_node('Travel', 'ss', 'old-endpoint')],
        groups: [_group('AUTO', 'select')],
        rules: [_rule('DOMAIN,example.com,AUTO', policy: 'AUTO')],
      ),
      after: _profile(
        nodes: [_node('Travel', 'vmess', 'new-endpoint')],
        groups: [_group('AUTO', 'url-test')],
        rules: [_rule('DOMAIN,example.com,DIRECT', policy: 'DIRECT')],
        sha: 'new-content',
      ),
    );
    expect(changes.nodes.beforeCount, changes.nodes.afterCount);
    expect(changes.nodes.changedCount, 1);
    expect(changes.nodes.rows.single.before, 'Travel (ss)');
    expect(changes.nodes.rows.single.after, 'Travel (vmess)');
    expect(changes.nodes.rows.single.endpointChanged, isTrue);
    expect(changes.groups.changedCount, 1);
    expect(changes.groups.rows.single.after, 'AUTO (url-test)');
    expect(changes.rules.changedCount, 1);
    expect(changes.rules.rows.single.position, 1);
    expect(changes.rules.rows.single.after, contains('DIRECT'));
    expect(changes.hasProjectedChanges, isTrue);
  });

  test('same totals with renamed nodes or groups report additions and removals',
      () {
    final changes = profileUpdateChanges(
      before: _profile(nodes: [_node('Old')], groups: [_group('Old group')]),
      after: _profile(nodes: [_node('New')], groups: [_group('New group')]),
    );
    for (final section in [changes.nodes, changes.groups]) {
      expect(section.addedCount, 1);
      expect(section.removedCount, 1);
      expect(section.changedCount, 0);
    }
  });

  test('duplicate names are matched exactly before classifying modifications',
      () {
    final changes = profileUpdateChanges(
      before: _profile(nodes: [
        _node('Shared', 'ss', 'one'),
        _node('Shared', 'ss', 'two'),
        _node('Shared', 'ss', 'two'),
      ]),
      after: _profile(nodes: [
        _node('Shared', 'ss', 'two'),
        _node('Shared', 'ss', 'three'),
        _node('Shared', 'ss', 'one'),
      ]),
    );
    expect(changes.nodes.changedCount, 1);
    expect(changes.nodes.addedCount, 0);
    expect(changes.nodes.removedCount, 0);
    expect(changes.nodes.rows.single.endpointChanged, isTrue);
  });

  test('node and group ordering is ignored while rule order is significant',
      () {
    final a = _rule('DOMAIN,a.example,AUTO', target: 'a.example');
    final b = _rule('DOMAIN,b.example,AUTO', target: 'b.example');
    final changes = profileUpdateChanges(
      before: _profile(
        nodes: [_node('A'), _node('B')],
        groups: [_group('A'), _group('B')],
        rules: [a, b, a],
      ),
      after: _profile(
        nodes: [_node('B'), _node('A')],
        groups: [_group('B'), _group('A')],
        rules: [a, a, b],
      ),
    );
    expect(changes.nodes.rowCount, 0);
    expect(changes.groups.rowCount, 0);
    expect(changes.rules.changedCount, 2);
    expect(changes.rules.addedCount, 0);
    expect(changes.rules.removedCount, 0);
    expect(changes.rules.rows.map((row) => row.position), [2, 3]);
  });

  test('inserting a rule counts one addition and exposes shifted positions',
      () {
    final a = _rule('DOMAIN,a.example,AUTO', target: 'a.example');
    final b = _rule('DOMAIN,b.example,AUTO', target: 'b.example');
    final changes = profileUpdateChanges(
      before: _profile(rules: [a, b]),
      after: _profile(rules: [b, a, b]),
    );
    expect(changes.rules.addedCount, 1);
    expect(changes.rules.removedCount, 0);
    expect(changes.rules.changedCount, 2);
    expect(changes.rules.rowCount, 3);
  });

  test('raw-only rule edits are visible without exposing raw data or URLs', () {
    final changes = profileUpdateChanges(
      before: _profile(
        nodes: [
          _node('https://private.example/feed?token=secret', 'ss', 'hash')
        ],
        rules: [_rule('raw password=secret')],
      ),
      after: _profile(
        nodes: [
          _node('https://private.example/feed?token=secret', 'ss', 'new')
        ],
        rules: [_rule('raw password=changed')],
      ),
    );
    expect(changes.rules.rows.single.otherRuleFieldsChanged, isTrue);
    final labels = [
      ...changes.nodes.rows,
      ...changes.groups.rows,
      ...changes.rules.rows,
    ].map((row) => '${row.before} ${row.after}').join(' ');
    expect(labels, isNot(contains('hash')));
    expect(labels, isNot(contains('password')));
    expect(labels, isNot(contains('private.example')));
    expect(labels, isNot(contains('secret')));
    expect(labels, isNot(contains('https://')));
  });

  test('content changes beyond the projection stay distinct from no change',
      () {
    final changes = profileUpdateChanges(
        before: _profile(), after: _profile(sha: 'changed'));
    expect(changes.hasProjectedChanges, isFalse);
    expect(changes.contentChanged, isTrue);
    final same = profileUpdateChanges(before: _profile(), after: _profile());
    expect(same.contentChanged, isFalse);
    final unknown = profileUpdateChanges(
        before: _profile(sha: ''), after: _profile(sha: ''));
    expect(unknown.contentChanged, isNull);
  });

  test('new profiles have no deletion baseline and show bounded metadata', () {
    final changes = profileUpdateChanges(
      before: null,
      after: _profile(
        nodes: [_node('Travel')],
        groups: [_group('AUTO')],
        rules: [_rule('MATCH,AUTO')],
      ),
    );
    expect(changes.comparesExisting, isFalse);
    expect(changes.contentChanged, isNull);
    for (final section in [changes.nodes, changes.groups, changes.rules]) {
      expect(section.beforeCount, isNull);
      expect(section.removedCount, 0);
      expect(section.addedCount, 1);
      expect(section.rows.single.kind, ProfileMetadataChangeKind.added);
    }
  });

  test('large profiles retain exact totals with bounded rows and labels', () {
    final changes = profileUpdateChanges(
      before: _profile(),
      after: _profile(
        nodes:
            List.generate(10000, (index) => _node('Node $index ${'x' * 200}')),
        groups: List.generate(10000, (index) => _group('Group $index')),
        rules: List.generate(10000, (index) => _rule('rule $index')),
      ),
    );
    for (final section in [changes.nodes, changes.groups, changes.rules]) {
      expect(section.afterCount, 10000);
      expect(section.addedCount, 10000);
      expect(section.rows, hasLength(3));
      expect(section.hiddenCount, 9997);
      expect(section.rows.every((row) => row.after!.length < 200), isTrue);
    }
  });
}

ProfileView _profile({
  List<NodeView> nodes = const [],
  List<ProxyGroupView> groups = const [],
  List<RouteRuleView> rules = const [],
  String sha = 'content',
}) =>
    ProfileView(
      id: 'profile',
      sourceName: 'test',
      configHash: 'config',
      engine: 'mihomo',
      nodes: nodes,
      proxyGroups: groups,
      rules: rules,
      warnings: const [],
      contentSha256: sha,
    );

NodeView _node(String name, [String type = 'ss', String hash = 'endpoint']) =>
    NodeView(displayName: name, type: type, endpointHash: hash);

ProxyGroupView _group(String name, [String type = 'select']) =>
    ProxyGroupView(name: name, type: type);

RouteRuleView _rule(String raw,
        {String target = 'example.com', String policy = 'AUTO'}) =>
    RouteRuleView(raw: raw, kind: 'DOMAIN', target: target, policy: policy);
