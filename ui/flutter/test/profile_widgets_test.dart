import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_widgets.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  testWidgets(
      'long saved catalogs build visible rows and keep the loaded profile first',
      (tester) async {
    final profiles = [
      for (var n = 0; n < 80; n++) _summary('id-$n', 'file-$n.yaml')
    ];
    final loaded = _profile('id-79', 'file-79.yaml');
    Widget catalog() => _wrap(ProfileManagerCard(
        profiles: profiles,
        currentProfile: loaded,
        busy: false,
        tunnelStatus: TunnelStatusView.stopped(),
        onSelectProfile: (_) {},
        onRenameProfile: (_) {},
        onDeleteProfile: (_) {}));
    await tester.pumpWidget(catalog());
    final first = find.text('file-0.yaml');
    expect(tester.getTopLeft(find.text('file-79.yaml')).dy,
        lessThan(tester.getTopLeft(first).dy));
    expect(find.text('file-55.yaml'), findsNothing);
    final firstWidget = tester.widget(first);
    await tester.pumpWidget(catalog());
    expect(tester.widget(first), same(firstWidget));
    final scrollable = find.descendant(
        of: find.byType(ListView), matching: find.byType(Scrollable));
    await tester.scrollUntilVisible(find.text('file-55.yaml'), 450,
        scrollable: scrollable);
    expect(find.text('file-55.yaml'), findsOneWidget);
  });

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
    final metrics = find.byKey(const Key('config-selected-inventory'));
    expect(metrics, findsOneWidget);
    expect(find.descendant(of: metrics, matching: find.text('1')),
        findsNWidgets(3));
    for (final label in ['节点', '代理组', '静态规则']) {
      expect(find.descendant(of: metrics, matching: find.text(label)),
          findsOneWidget);
    }
    expect(find.text('1 节点 · 1 代理组 · 1 静态规则'), findsOneWidget);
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

  testWidgets('running profile only offers the confirmed connection switch',
      (tester) async {
    _useLargeViewport(tester);
    final active = _summary('profile-a', 'home.yaml', active: true);
    final inactive = _summary('profile-b', 'work.yaml');
    final switches = <ProfileSummaryView>[];
    await tester.pumpWidget(_wrap(ProfileManagerCard(
      profiles: [active, inactive],
      currentProfile: _profile('profile-a', 'home.yaml'),
      busy: false,
      tunnelStatus: tunnelStatusFixture(
        state: TunnelLifecycleStateView.running,
        profileId: 'profile-a',
        hostStateVersion: HostStateVersionView(
            lineage: 'h1:11111111111111111111111111111111', generation: 1),
      ),
      onSelectProfile: (_) => fail('ordinary selection is blocked'),
      onSwitchConnectedProfile: switches.add,
      onRenameProfile: (_) => fail('rename is blocked'),
      onDeleteProfile: (_) => fail('delete is blocked'),
    )));

    expect(find.text('切换并连接'), findsOneWidget);
    expect(find.byTooltip('配置操作：work.yaml'), findsNothing);
    expect(find.text('重命名配置'), findsNothing);
    await tester.tap(find.byTooltip('切换配置'));
    expect(switches, [inactive]);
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

  testWidgets('catalog selection and loaded editor are distinct states',
      (tester) async {
    _useLargeViewport(tester);
    final selected = _summary('profile-a', 'selected.yaml', active: true);
    final loaded = _summary('profile-b', 'loaded.yaml');
    ProfileSummaryView? requested;
    await tester.pumpWidget(_wrap(ProfileManagerCard(
      profiles: [selected, loaded],
      currentProfile: _profile('profile-b', 'loaded.yaml'),
      busy: false,
      tunnelStatus: tunnelStatusFixture(),
      onSelectProfile: (value) => requested = value,
      onRenameProfile: (_) {},
      onDeleteProfile: (_) {},
    )));
    expect(find.text('当前选择'), findsOneWidget);
    expect(find.text('编辑器已载入'), findsOneWidget);
    expect(find.byKey(const Key('config-selected-inventory')), findsNothing);
    await tester.tap(find.text('loaded.yaml'));
    expect(requested, loaded);
    expect(find.text('运行中'), findsNothing);
  });

  testWidgets('RenameProfileDialog keyboard completion validates then returns',
      (tester) async {
    String? result;
    await tester.pumpWidget(_wrap(Builder(
        builder: (context) => FilledButton(
              onPressed: () async {
                result = await showDialog<String>(
                    context: context,
                    builder: (_) =>
                        const RenameProfileDialog(initialName: 'home.yaml'));
              },
              child: const Text('open'),
            ))));
    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), '   ');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pump();
    expect(find.text('请输入配置名称。'), findsOneWidget);
    expect(result, isNull);
    await tester.enterText(find.byType(TextField), '  新名称  ');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(result, '新名称');
    expect(find.byType(RenameProfileDialog), findsNothing);
  });

  testWidgets('Profile library preserves long names and actions at 2x text',
      (tester) async {
    tester.view.physicalSize = const Size(360, 640);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    const longName = 'netpilot-optimization-20260907-892a635f1656';
    final item = _summary('profile-b', longName);
    ProfileSummaryView? selected;
    ProfileSummaryView? renamed;
    await tester.pumpWidget(_wrap(MediaQuery(
      data: const MediaQueryData(textScaler: TextScaler.linear(2)),
      child: SingleChildScrollView(
          child: ProfileManagerCard(
        profiles: [item],
        currentProfile: null,
        busy: false,
        tunnelStatus: tunnelStatusFixture(),
        onSelectProfile: (value) => selected = value,
        onRenameProfile: (value) => renamed = value,
        onDeleteProfile: (_) {},
      )),
    )));
    final title = tester.widget<Text>(find.text(longName));
    expect(title.maxLines, isNull);
    expect(title.overflow, isNot(TextOverflow.ellipsis));
    await tester.tap(find.text(longName));
    expect(selected, item);
    await tester.tap(find.byTooltip('配置操作：$longName'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('重命名配置'));
    await tester.pumpAndSettle();
    expect(renamed, item);
    expect(tester.takeException(), isNull);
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
