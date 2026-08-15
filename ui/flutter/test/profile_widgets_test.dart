import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_widgets.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  testWidgets('ProfileManagerCard renders summaries and emits actions',
      (tester) async {
    _useLargeViewport(tester);
    ProfileSummaryView? selected;
    ProfileSummaryView? renamed;
    ProfileSummaryView? deleted;
    final active = _summary('profile-a', 'home.yaml', active: true);
    final inactive = _summary('profile-b', 'work.yaml');
    final emptyId = _summary('', 'inline.yaml');

    await tester.pumpWidget(
      _wrap(
        ProfileManagerCard(
          profiles: [active, inactive, emptyId],
          currentProfile: _profile('profile-a', 'home.yaml'),
          busy: false,
          tunnelStatus: tunnelStatusFixture(),
          onSelectProfile: (record) => selected = record,
          onRenameProfile: (record) => renamed = record,
          onDeleteProfile: (record) => deleted = record,
        ),
      ),
    );

    expect(find.text('已保存配置'), findsOneWidget);
    expect(find.text('home.yaml'), findsOneWidget);
    expect(find.text('work.yaml'), findsOneWidget);
    expect(find.text('inline.yaml'), findsNothing);
    expect(find.text('1 节点 · 1 代理组 · 1 静态规则'), findsNWidgets(2));
    expect(find.byTooltip('重命名配置'), findsNothing);
    expect(find.byTooltip('删除配置'), findsNothing);
    expect(find.byTooltip('配置操作：home.yaml'), findsOneWidget);
    expect(find.byTooltip('配置操作：work.yaml'), findsOneWidget);

    await tester.tap(find.byTooltip('切换配置'));
    await tester.pump();
    expect(selected, inactive);

    await tester.tap(find.byTooltip('配置操作：home.yaml'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('重命名配置'));
    await tester.pumpAndSettle();
    expect(renamed, active);

    await tester.tap(find.byTooltip('配置操作：work.yaml'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('删除配置'));
    await tester.pumpAndSettle();
    expect(deleted, inactive);
  });

  testWidgets('ProfileManagerCard disables mutation while tunnel is active',
      (tester) async {
    _useLargeViewport(tester);
    var selected = false;
    var renamed = false;
    var deleted = false;
    final active = _summary('profile-a', 'home.yaml', active: true);
    final inactive = _summary('profile-b', 'work.yaml');

    await tester.pumpWidget(
      _wrap(
        ProfileManagerCard(
          profiles: [active, inactive],
          currentProfile: _profile('profile-a', 'home.yaml'),
          busy: false,
          tunnelStatus: tunnelStatusFixture(
            state: TunnelLifecycleStateView.running,
          ),
          onSelectProfile: (_) => selected = true,
          onRenameProfile: (_) => renamed = true,
          onDeleteProfile: (_) => deleted = true,
        ),
      ),
    );

    expect(find.text('VPN 运行或启动处理中，停止后再切换配置。'), findsOneWidget);

    await tester.tap(find.byTooltip('切换配置'));
    await tester.tap(find.byTooltip('配置操作：home.yaml'));
    await tester.tap(find.byTooltip('配置操作：work.yaml'));
    await tester.pump();

    expect(selected, isFalse);
    expect(renamed, isFalse);
    expect(deleted, isFalse);
  });

  testWidgets(
      'ProfileManagerCard disables mutation for failed retained session',
      (tester) async {
    _useLargeViewport(tester);
    var selected = false;
    var renamed = false;
    var deleted = false;
    final active = _summary('profile-a', 'home.yaml', active: true);
    final inactive = _summary('profile-b', 'work.yaml');

    await tester.pumpWidget(
      _wrap(
        ProfileManagerCard(
          profiles: [active, inactive],
          currentProfile: _profile('profile-a', 'home.yaml'),
          busy: false,
          tunnelStatus: tunnelStatusFixture(
            state: TunnelLifecycleStateView.failed,
            session: TunnelSessionCursorView(
              opaqueId:
                  '2222222222222222222222222222222222222222222222222222222222222222',
              generation: 2,
              revision: 1,
              updatedAt: 2,
            ),
          ),
          onSelectProfile: (_) => selected = true,
          onRenameProfile: (_) => renamed = true,
          onDeleteProfile: (_) => deleted = true,
        ),
      ),
    );

    expect(find.text('VPN 运行或启动处理中，停止后再切换配置。'), findsOneWidget);
    await tester.tap(find.byTooltip('切换配置'));
    await tester.tap(find.byTooltip('配置操作：home.yaml'));
    await tester.tap(find.byTooltip('配置操作：work.yaml'));
    await tester.pump();

    expect(selected, isFalse);
    expect(renamed, isFalse);
    expect(deleted, isFalse);
  });

  testWidgets('ProfileManagerCard protects unsaved editor content',
      (tester) async {
    _useLargeViewport(tester);
    var selected = false;
    var renamed = false;
    var deleted = false;
    final active = _summary('profile-a', 'home.yaml', active: true);
    final inactive = _summary('profile-b', 'work.yaml');

    await tester.pumpWidget(
      _wrap(
        ProfileManagerCard(
          profiles: [active, inactive],
          currentProfile: _profile('profile-a', 'home.yaml'),
          busy: false,
          editorHasUnsavedChanges: true,
          tunnelStatus: tunnelStatusFixture(),
          onSelectProfile: (_) => selected = true,
          onRenameProfile: (_) => renamed = true,
          onDeleteProfile: (_) => deleted = true,
        ),
      ),
    );

    expect(
      find.text('当前编辑器有未保存内容，请先保存或丢弃修改。'),
      findsOneWidget,
    );
    await tester.tap(find.byTooltip('切换配置'));
    await tester.tap(find.byTooltip('配置操作：home.yaml'));
    await tester.tap(find.byTooltip('配置操作：work.yaml'));
    await tester.pump();

    expect(selected, isFalse);
    expect(renamed, isFalse);
    expect(deleted, isFalse);
  });

  testWidgets('RenameProfileDialog validates and trims names', (tester) async {
    _useLargeViewport(tester);
    String? result;

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) {
            return FilledButton(
              onPressed: () async {
                result = await showDialog<String>(
                  context: context,
                  builder: (_) => const RenameProfileDialog(
                    initialName: 'home.yaml',
                  ),
                );
              },
              child: const Text('open'),
            );
          },
        ),
      ),
    );

    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();

    await tester.enterText(find.byType(TextField), '   ');
    await tester.tap(find.widgetWithText(FilledButton, '重命名配置'));
    await tester.pump();

    expect(find.text('请输入配置名称。'), findsOneWidget);

    await tester.enterText(find.byType(TextField), ' renamed ');
    await tester.tap(find.widgetWithText(FilledButton, '重命名配置'));
    await tester.pumpAndSettle();

    expect(result, 'renamed');
  });

  testWidgets('ProfileSummary renders hydrated profile metrics',
      (tester) async {
    _useLargeViewport(tester);

    await tester.pumpWidget(
      _wrap(
        ProfileSummary(
          profile: _profile('profile-a', 'home.yaml'),
        ),
      ),
    );

    expect(find.text('home.yaml'), findsOneWidget);
    expect(find.text('mihomo'), findsOneWidget);
    expect(find.text('0123456789ab'), findsOneWidget);
  });
}

void _useLargeViewport(WidgetTester tester) {
  tester.view.physicalSize = const Size(1000, 1400);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

Widget _wrap(Widget child) {
  return AppStringsScope(
    language: AppLanguage.zh,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      home: Scaffold(
        body: SizedBox(
          width: 1000,
          height: 1400,
          child: SingleChildScrollView(child: child),
        ),
      ),
    ),
  );
}

ProfileSummaryView _summary(
  String id,
  String sourceName, {
  bool active = false,
}) {
  return ProfileSummaryView(
    id: id,
    sourceName: sourceName,
    engine: 'mihomo',
    configHash: '0123456789abcdef',
    importedAt: 1,
    updatedAt: 1,
    contentSizeBytes: 0,
    contentSha256: '',
    nodeCount: 1,
    proxyGroupCount: 1,
    ruleCount: 1,
    warningCount: 0,
    active: active,
  );
}

ProfileView _profile(String id, String sourceName) {
  return ProfileView(
    id: id,
    sourceName: sourceName,
    configHash: '0123456789abcdef',
    engine: 'mihomo',
    nodes: [
      NodeView.fromJson({
        'display_name': 'node-a',
        'type': 'vless',
        'endpoint_hash': 'hash-a',
      }),
    ],
    proxyGroups: [
      ProxyGroupView.fromJson({
        'name': 'Proxy',
        'type': 'select',
      }),
    ],
    rules: [
      RouteRuleView.fromJson({
        'raw': 'DOMAIN-SUFFIX,example.com,DIRECT',
        'kind': 'DOMAIN-SUFFIX',
        'target': 'DIRECT',
        'policy': '',
      }),
    ],
    warnings: const [],
  );
}
