import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/design/connection_choice_field.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/path_order_editor.dart';
import 'package:netpilot/rules/rule_overlay_dialog.dart';

void main() {
  for (final language in AppLanguage.values) {
    testWidgets('expired rule stays usable at 360x640 and 2x: ${language.name}',
        (tester) async {
      final t = AppStrings(language);
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await tester.pumpWidget(AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          home: Scaffold(body: Builder(builder: (context) {
            return TextButton(
              onPressed: () => showRuleOverlayDraftDialog(
                context: context,
                draft: RuleOverlayDraft(
                  kind: 'DOMAIN',
                  value: 'unsaved.example.com',
                  strategy: 'balanced',
                  candidatePaths: _paths(),
                ),
                availablePaths: _paths(),
                isCurrent: () => false,
              ),
              child: const Text('Open'),
            );
          })),
        ),
      ));
      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();
      await tester.tap(find.widgetWithText(FilledButton, t.addRule));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      expect(find.text(t.ruleReviewExpiredInEditor), findsOneWidget);
      expect(find.byTooltip(t.cancel).hitTestable(), findsOneWidget);
      final field = find.byType(TextField).first;
      await tester.ensureVisible(field);
      await tester.pumpAndSettle();
      await tester.enterText(field, 'copy.example.com');
      expect(find.text('copy.example.com'), findsOneWidget);
      await tester.tap(find.byTooltip(t.cancel));
      await tester.pumpAndSettle();
      expect(find.byType(RuleOverlayDialog), findsNothing);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('PathOrderEditor reorders removes and adds paths',
      (tester) async {
    final paths = _paths();
    var selected = [paths[0], paths[1]];

    await tester.pumpWidget(
      _wrap(
        StatefulBuilder(
          builder: (context, setState) {
            return PathOrderEditor(
              paths: paths,
              selectedPaths: selected,
              enabled: true,
              onChanged: (next) => setState(() => selected = next),
            );
          },
        ),
      ),
    );

    expect(find.text('1. DIRECT'), findsOneWidget);
    expect(find.text('2. Proxy'), findsOneWidget);

    await tester.tap(find.byTooltip('DIRECT 的路径操作'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('下移'));
    await tester.pumpAndSettle();

    expect(selected.map((path) => path.label), ['Proxy', 'DIRECT']);
    expect(find.text('1. Proxy'), findsOneWidget);
    expect(find.text('2. DIRECT'), findsOneWidget);

    await tester.tap(find.byTooltip('DIRECT 的路径操作'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('移除路径'));
    await tester.pumpAndSettle();

    expect(selected.map((path) => path.label), ['Proxy']);
    expect(find.text('1. Proxy'), findsOneWidget);
    expect(find.text('2. DIRECT'), findsNothing);

    await tester.tap(find.widgetWithText(ActionChip, 'Auto'));
    await tester.pump();

    expect(selected.map((path) => path.label), ['Proxy', 'Auto']);
    expect(find.text('2. Auto'), findsOneWidget);
    expect(find.widgetWithText(ActionChip, 'Auto'), findsNothing);
  });

  test('path filter is bounded case-insensitive and stable for large catalogs',
      () {
    final paths = List.generate(
      1000,
      (index) => PathRefView(
          type: 'node', name: 'Node-${index.toString().padLeft(4, '0')}'),
    );
    final filtered = filterAvailablePaths(paths, 'node-09', limit: 32);
    expect(filtered, hasLength(32));
    expect(filtered.first.name, 'Node-0900');
    expect(filtered.last.name, 'Node-0931');
    expect(() => filtered.add(paths.first), throwsUnsupportedError);
  });

  testWidgets('PathOrderEditor searches a bounded advanced path list',
      (tester) async {
    final paths = List.generate(
      20,
      (index) => PathRefView(type: 'node', name: 'Node-$index'),
    );
    await tester.pumpWidget(
      _wrap(
        PathOrderEditor(
          paths: paths,
          selectedPaths: const [],
          enabled: true,
          onChanged: (_) {},
        ),
      ),
    );
    expect(find.bySemanticsIdentifier(pathOrderSearchSemanticsIdentifier),
        findsOneWidget);
    await tester.enterText(find.byType(TextField), 'Node-17');
    await tester.pump();
    expect(find.widgetWithText(ActionChip, 'Node-17'), findsOneWidget);
    expect(find.widgetWithText(ActionChip, 'Node-1'), findsNothing);
  });

  testWidgets(
      'removing a path makes a catalogue tail outlet selectable at capacity',
      (tester) async {
    final paths = List.generate(runtimePolicyPathLimit + 1,
        (i) => PathRefView(type: 'node', name: 'Node-$i'));
    Future<void> show(int selected) => tester.pumpWidget(_wrap(PathOrderEditor(
        paths: paths,
        selectedPaths: paths.take(selected).toList(),
        enabled: true,
        onChanged: (_) {})));
    final tail = find.widgetWithText(ActionChip, paths.last.name);
    await show(runtimePolicyPathLimit);
    expect(tester.widget<ActionChip>(tail).onPressed, isNull);
    await show(runtimePolicyPathLimit - 1);
    expect(tester.widget<ActionChip>(tail).onPressed, isNotNull);
  });

  testWidgets('RuleOverlayDialog validates and returns candidate rule',
      (tester) async {
    final paths = _paths();
    RuleOverlayDraft? result;

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) {
            return FilledButton(
              onPressed: () async {
                result = await showDialog<RuleOverlayDraft>(
                  context: context,
                  builder: (_) => RuleOverlayDialog(
                    title: '确认生成规则',
                    draft: RuleOverlayDraft(
                      kind: 'DOMAIN',
                      value: '',
                      strategy: 'manual_order',
                      candidatePaths: const [],
                    ),
                    availablePaths: paths,
                  ),
                );
              },
              child: const Text('打开'),
            );
          },
        ),
      ),
    );

    await tester.tap(find.text('打开'));
    await tester.pumpAndSettle();

    await tester.tap(find.widgetWithText(FilledButton, '添加规则'));
    await tester.pump();

    expect(find.text('请填写这条规则的匹配内容。'), findsOneWidget);
    expect(result, isNull);

    await tester.enterText(find.byType(TextField), 'example.com');
    await tester.tap(find.widgetWithText(FilledButton, '添加规则'));
    await tester.pumpAndSettle();

    expect(result, isNotNull);
    expect(result!.kind, 'DOMAIN');
    expect(result!.value, 'example.com');
    expect(result!.strategy, 'manual_order');
    expect(result!.candidatePaths.map((path) => path.label), [
      'DIRECT',
      'Proxy',
      'Auto',
    ]);
    expect(result!.fixedPath, isNull);
  });

  testWidgets('RuleOverlayDialog preserves fixed rule identity on save',
      (tester) async {
    final paths = _paths();
    RuleOverlayDraft? result;

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) {
            return FilledButton(
              onPressed: () async {
                result = await showDialog<RuleOverlayDraft>(
                  context: context,
                  builder: (_) => RuleOverlayDialog(
                    title: '编辑规则',
                    submitLabel: '保存规则',
                    draft: RuleOverlayDraft(
                      id: 'rule-1',
                      name: 'Keep my rule name',
                      enabled: false,
                      kind: 'DOMAIN-SUFFIX',
                      value: 'example.com',
                      strategy: 'unknown',
                      cacheTtlSeconds: 42,
                      candidatePaths: const [],
                      fixedPath: paths[1],
                    ),
                    availablePaths: paths,
                  ),
                );
              },
              child: const Text('打开'),
            );
          },
        ),
      ),
    );

    await tester.tap(find.text('打开'));
    await tester.pumpAndSettle();

    expect(find.text('固定线路'), findsWidgets);
    expect(find.text('保存规则'), findsOneWidget);

    await tester.tap(find.widgetWithText(FilledButton, '保存规则'));
    await tester.pumpAndSettle();

    expect(result, isNotNull);
    expect(result!.id, 'rule-1');
    expect(result!.name, 'Keep my rule name');
    expect(result!.enabled, isFalse);
    expect(result!.kind, 'DOMAIN-SUFFIX');
    expect(result!.value, 'example.com');
    expect(result!.strategy, 'balanced');
    expect(result!.cacheTtlSeconds, 604800);
    expect(result!.candidatePaths, isEmpty);
    expect(result!.fixedPath!.label, 'Proxy');
  });

  testWidgets('RuleOverlayDialog stacks match fields on a phone width',
      (tester) async {
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await tester.pumpWidget(
      _wrap(
        RuleOverlayDialog(
          title: '新建规则',
          draft: RuleOverlayDraft(
            kind: 'DOMAIN-SUFFIX',
            value: '',
            strategy: 'balanced',
            candidatePaths: _paths(),
          ),
          availablePaths: _paths(),
        ),
        scrollable: false,
      ),
    );
    await tester.pumpAndSettle();

    final kind = find.byType(ConnectionChoiceField<String>).first;
    final value = find.byType(TextField);
    expect(kind, findsOneWidget);
    expect(value, findsOneWidget);
    expect(
        tester.getBottomLeft(kind).dy, lessThan(tester.getTopLeft(value).dy));
    expect(find.text('例如 example.com；同时匹配其子域名'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}

Widget _wrap(Widget child, {bool scrollable = true}) {
  return AppStringsScope(
    language: AppLanguage.zh,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      home: Scaffold(
        body: SizedBox(
          width: 900,
          height: 1200,
          child: scrollable ? SingleChildScrollView(child: child) : child,
        ),
      ),
    ),
  );
}

List<PathRefView> _paths() {
  return [
    PathRefView(type: 'direct', name: ''),
    PathRefView(type: 'selector', name: 'Proxy'),
    PathRefView(type: 'selector', name: 'Auto'),
  ];
}
