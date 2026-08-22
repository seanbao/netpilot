import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/config/config_widgets.dart';
import 'package:netpilot/profile/profile_editor_state.dart';
import 'package:netpilot/profile/profile_import_state.dart';

void main() {
  testWidgets('ConfigPage omits the development sample from product UI', (
    tester,
  ) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);

    await tester.pumpWidget(
      _wrap(
        ConfigPage(
          profile: null,
          editorSnapshot: _editor(ProfileEditorStatus.empty),
          controller: controller,
          busy: false,
          profileMutationBlocked: false,
          compiledHash: null,
          compiledConfig: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          onPickFile: () {},
          onSave: () {},
          onDiscard: () {},
          onPreview: () {},
        ),
      ),
    );

    expect(find.text('编辑器为空，选择文件或粘贴 YAML。'), findsOneWidget);
    await _expandRawYaml(tester);
    expect(find.text('载入示例'), findsNothing);
    expect(find.byIcon(Icons.science_outlined), findsNothing);
  });

  testWidgets('ConfigPage protects a new draft and emits draft actions',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController(text: 'mode: rule');
    addTearDown(controller.dispose);
    var picked = false;
    var sampled = false;
    var saved = false;
    var discarded = false;
    var previewed = false;

    await tester.pumpWidget(
      _wrap(
        ConfigPage(
          profile: null,
          editorSnapshot: _editor(ProfileEditorStatus.newDraft),
          controller: controller,
          busy: false,
          profileMutationBlocked: false,
          compiledHash: null,
          compiledConfig: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          onPickFile: () => picked = true,
          onLoadSample: () => sampled = true,
          onSave: () => saved = true,
          onDiscard: () => discarded = true,
          onPreview: () => previewed = true,
        ),
      ),
    );

    expect(find.text('原始 YAML（敏感）'), findsOneWidget);
    expect(find.byType(TextField), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '载入示例'), findsNothing);
    await _expandRawYaml(tester);
    expect(find.text('mode: rule'), findsOneWidget);
    expect(find.text('新配置草稿尚未保存。'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(configPickProfileFileSemanticsIdentifier),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(configSaveProfileSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(configDiscardProfileSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(
        configPreviewProfileArtifactSemanticsIdentifier,
      ),
      findsOneWidget,
    );
    expect(find.widgetWithText(FilledButton, '选择 YAML 文件'), findsNothing);
    expect(
      tester
          .widget<OutlinedButton>(
            find.widgetWithText(OutlinedButton, '载入示例'),
          )
          .onPressed,
      isNull,
    );

    await tester.tap(find.widgetWithText(FilledButton, '预览并导入'));
    await tester.tap(find.widgetWithText(OutlinedButton, '丢弃修改'));
    await tester.tap(find.widgetWithText(OutlinedButton, '预览配置'));
    await tester.pump();

    expect(picked, isFalse);
    expect(sampled, isFalse);
    expect(saved, isTrue);
    expect(discarded, isTrue);
    expect(previewed, isTrue);
  });

  testWidgets('ConfigPage renders empty saved and inconsistent editor states',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);
    var picked = false;
    var sampled = false;
    var previewed = false;

    Widget page(ProfileEditorStatus status) => _wrap(
          ConfigPage(
            profile: null,
            editorSnapshot: _editor(status),
            controller: controller,
            busy: false,
            profileMutationBlocked: false,
            compiledHash: null,
            compiledConfig: null,
            compiledWarnings: const [],
            compiledRuntimeRules: const [],
            onPickFile: () => picked = true,
            onLoadSample: () => sampled = true,
            onSave: () {},
            onDiscard: () {},
            onPreview: () => previewed = true,
          ),
        );

    await tester.pumpWidget(page(ProfileEditorStatus.empty));

    expect(
      find.text('编辑器为空，选择文件或粘贴 YAML。'),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(configSaveProfileSemanticsIdentifier),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(configDiscardProfileSemanticsIdentifier),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(
        configPreviewProfileArtifactSemanticsIdentifier,
      ),
      findsNothing,
    );
    await tester.tap(find.widgetWithText(FilledButton, '选择 YAML 文件'));
    await _expandRawYaml(tester);
    await tester.tap(find.widgetWithText(OutlinedButton, '载入示例'));
    expect(picked, isTrue);
    expect(sampled, isTrue);

    await tester.pumpWidget(page(ProfileEditorStatus.saved));
    expect(find.text('编辑内容与已保存配置一致。'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '已保存'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '丢弃修改'), findsNothing);
    await tester.tap(find.widgetWithText(OutlinedButton, '预览配置'));
    expect(previewed, isTrue);

    await tester.pumpWidget(page(ProfileEditorStatus.inconsistent));
    expect(
      find.text('编辑器与已保存配置的绑定不一致，请重新选择配置。'),
      findsOneWidget,
    );
    for (final label in ['保存不可用', '丢弃修改', '预览配置']) {
      expect(find.text(label), findsNothing);
    }
  });

  testWidgets('ConfigPage hides resolved actions for a clean saved profile',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController(text: 'mode: rule');
    addTearDown(controller.dispose);

    await tester.pumpWidget(
      _wrap(
        ConfigPage(
          profile: _profile(),
          editorSnapshot: _editor(ProfileEditorStatus.saved),
          controller: controller,
          busy: false,
          profileMutationBlocked: false,
          compiledHash: null,
          compiledConfig: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          onPickFile: () {},
          onLoadSample: () {},
          onSave: () {},
          onDiscard: () {},
          onPreview: () {},
        ),
      ),
    );

    expect(
      find.bySemanticsIdentifier(configPickProfileFileSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(
        configPreviewProfileArtifactSemanticsIdentifier,
      ),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(configSaveProfileSemanticsIdentifier),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(configDiscardProfileSemanticsIdentifier),
      findsNothing,
    );
    expect(find.text('编辑内容与已保存配置一致。'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '已保存'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '丢弃修改'), findsNothing);
  });

  testWidgets('ConfigPage keeps an expanded editor across saved to modified',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController(text: 'mode: rule');
    addTearDown(controller.dispose);

    Widget page(ProfileEditorStatus status) => _wrap(
          ConfigPage(
            profile: _profile(),
            editorSnapshot: _editor(status),
            controller: controller,
            busy: false,
            profileMutationBlocked: false,
            compiledHash: null,
            compiledConfig: null,
            compiledWarnings: const [],
            compiledRuntimeRules: const [],
            onPickFile: () {},
            onLoadSample: () {},
            onSave: () {},
            onDiscard: () {},
            onPreview: () {},
          ),
        );

    await tester.pumpWidget(page(ProfileEditorStatus.saved));
    await _expandRawYaml(tester);
    expect(find.byType(TextField), findsOneWidget);

    await tester.pumpWidget(page(ProfileEditorStatus.modified));
    await tester.pump();

    expect(find.byType(TextField), findsOneWidget);
    expect(
      tester.widget<TextField>(find.byType(TextField)).controller?.text,
      'mode: rule',
    );
    expect(find.widgetWithText(FilledButton, '保存修改'), findsOneWidget);
  });

  testWidgets('ConfigPage saves or discards only a modified bound profile',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController(text: 'mode: global');
    addTearDown(controller.dispose);
    var saved = false;
    var discarded = false;

    await tester.pumpWidget(
      _wrap(
        ConfigPage(
          profile: null,
          editorSnapshot: _editor(ProfileEditorStatus.modified),
          controller: controller,
          busy: false,
          profileMutationBlocked: false,
          compiledHash: null,
          compiledConfig: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          onPickFile: () {},
          onLoadSample: () {},
          onSave: () => saved = true,
          onDiscard: () => discarded = true,
          onPreview: () {},
        ),
      ),
    );

    await _expandRawYaml(tester);
    expect(find.text('当前配置有未保存的修改。'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '选择 YAML 文件'), findsNothing);
    expect(
      tester
          .widget<OutlinedButton>(
            find.widgetWithText(OutlinedButton, '载入示例'),
          )
          .onPressed,
      isNull,
    );
    await tester.tap(find.widgetWithText(FilledButton, '保存修改'));
    await tester.tap(find.widgetWithText(OutlinedButton, '丢弃修改'));
    await tester.pump();

    expect(saved, isTrue);
    expect(discarded, isTrue);
  });

  testWidgets('ConfigPage disables editor actions while busy', (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);

    await tester.pumpWidget(
      _wrap(
        ConfigPage(
          profile: null,
          editorSnapshot: _editor(ProfileEditorStatus.modified),
          controller: controller,
          busy: true,
          profileMutationBlocked: false,
          compiledHash: null,
          compiledConfig: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          onPickFile: () {},
          onLoadSample: () {},
          onSave: () {},
          onDiscard: () {},
          onPreview: () {},
        ),
      ),
    );

    await _expandRawYaml(tester);
    expect(find.widgetWithText(FilledButton, '选择 YAML 文件'), findsNothing);
    expect(
      tester
          .widget<FilledButton>(
            find.widgetWithText(FilledButton, '保存修改'),
          )
          .onPressed,
      isNull,
    );
    for (final label in ['载入示例', '丢弃修改', '预览配置']) {
      expect(
        tester
            .widget<OutlinedButton>(
              find.widgetWithText(OutlinedButton, label),
            )
            .onPressed,
        isNull,
      );
    }
  });

  testWidgets('ConfigPage blocks profile edits while the VPN owns a profile',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController(text: 'mode: rule');
    addTearDown(controller.dispose);

    await tester.pumpWidget(
      _wrap(
        ConfigPage(
          profile: null,
          editorSnapshot: _editor(ProfileEditorStatus.modified),
          controller: controller,
          busy: false,
          profileMutationBlocked: true,
          compiledHash: null,
          compiledConfig: null,
          compiledWarnings: const [],
          compiledRuntimeRules: const [],
          onPickFile: () {},
          onLoadSample: () {},
          onSave: () {},
          onDiscard: () {},
          onPreview: () {},
        ),
      ),
    );

    await _expandRawYaml(tester);
    expect(tester.widget<TextField>(find.byType(TextField)).enabled, isFalse);
    expect(find.widgetWithText(FilledButton, '选择 YAML 文件'), findsNothing);
    expect(
      tester
          .widget<FilledButton>(
            find.widgetWithText(FilledButton, '保存修改'),
          )
          .onPressed,
      isNull,
    );
    for (final label in ['载入示例', '丢弃修改', '预览配置']) {
      expect(
        tester
            .widget<OutlinedButton>(
              find.widgetWithText(OutlinedButton, label),
            )
            .onPressed,
        isNull,
      );
    }
  });

  testWidgets('ConfigPage renders profile and compiled preview sections',
      (tester) async {
    _useLargeViewport(tester);
    final controller = TextEditingController();
    addTearDown(controller.dispose);

    await tester.pumpWidget(
      _wrap(
        ConfigPage(
          profile: _profile(
            warnings: const ['unsupported field'],
            rules: [_rule(0)],
          ),
          editorSnapshot: _editor(ProfileEditorStatus.saved),
          controller: controller,
          busy: false,
          profileMutationBlocked: false,
          compiledHash: 'compiled-hash',
          compiledConfig: _compiledConfig(),
          compiledExecutionSummary: _executionSummary(),
          compiledWarnings: const ['compile warning'],
          compiledRuntimeRules: [_compiledRuntimeRule()],
          onPickFile: () {},
          onLoadSample: () {},
          onSave: () {},
          onDiscard: () {},
          onPreview: () {},
        ),
      ),
    );

    expect(find.text('导入提示'), findsOneWidget);
    expect(find.text('配置检查提示：unsupported field'), findsOneWidget);
    expect(find.text('节点列表'), findsOneWidget);
    expect(find.text('node-a'), findsOneWidget);
    expect(find.text('静态规则列表'), findsOneWidget);
    expect(find.text('匹配内容：Proxy · 出口：policy-0'), findsOneWidget);
    expect(find.text('预览配置指纹: compiled-hash'), findsOneWidget);
    expect(find.text('预览提示'), findsOneWidget);
    expect(find.text('配置检查提示：compile warning'), findsOneWidget);
    expect(find.text('运行配置中的 NetPilot 规则'), findsOneWidget);
    expect(find.text('完整域名 example.com'), findsOneWidget);
    expect(find.textContaining('固定路径规则'), findsWidgets);
    expect(find.text('路径来源'), findsOneWidget);
    expect(find.text('来源 ID'), findsNothing);
    expect(find.text('fixed-rule-1'), findsNothing);
    expect(find.text('选择路径'), findsOneWidget);
    expect(find.text('选择原因'), findsOneWidget);
    expect(find.text('待处理'), findsOneWidget);
    expect(find.text('编辑规则'), findsOneWidget);
    expect(find.text('运行方式预览'), findsOneWidget);
    expect(find.text('Android 创建并交给代理内核'), findsOneWidget);
    expect(find.text('代理内核是否另建 VPN 接口'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(
        configProfileArtifactPreviewSemanticsIdentifier,
      ),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(configPageScrollSemanticsIdentifier),
      findsOneWidget,
    );
  });

  testWidgets('ImportProfilePreviewDialog returns confirmation result',
      (tester) async {
    _useLargeViewport(tester);
    ProfileImportDecision? result;

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) {
            return FilledButton(
              onPressed: () async {
                result = await showDialog<ProfileImportDecision>(
                  context: context,
                  builder: (_) => ImportProfilePreviewDialog(
                    profile: _profile(warnings: const ['preview warning']),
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

    expect(find.text('导入预览'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(importProfilePreviewNameSemanticsIdentifier),
      findsOneWidget,
    );
    expect(tester.widget<TextField>(find.byType(TextField)).controller?.text,
        'home');
    expect(find.text('导入来源：home.yaml'), findsOneWidget);
    expect(find.text('可以导入，但有 1 项需要确认'), findsOneWidget);
    expect(find.textContaining('启动能力以设备兼容性校验为准'), findsOneWidget);
    expect(find.text('配置检查提示：preview warning'), findsNothing);
    await tester.tap(find.text('技术详情（1）'));
    await tester.pumpAndSettle();
    expect(find.text('配置检查提示：preview warning'), findsOneWidget);
    expect(find.text('0123456789ab'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(
        importProfilePreviewCancelSemanticsIdentifier,
      ),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(
        importProfilePreviewConfirmSemanticsIdentifier,
      ),
      findsOneWidget,
    );

    await tester.enterText(find.byType(TextField), '   ');
    await tester.tap(find.widgetWithText(FilledButton, '确认导入'));
    await tester.pump();
    expect(find.text('请输入配置名称。'), findsOneWidget);

    await tester.enterText(find.byType(TextField), '  家庭网络  ');
    await tester.tap(find.widgetWithText(FilledButton, '确认导入'));
    await tester.pumpAndSettle();

    expect(result, isA<ProfileImportSaveDecision>());
    expect((result! as ProfileImportSaveDecision).sourceName, '家庭网络');
  });

  testWidgets('clean import preview leads with a ready conclusion',
      (tester) async {
    _useLargeViewport(tester);

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) => FilledButton(
            onPressed: () => showDialog<ProfileImportDecision>(
              context: context,
              builder: (_) => ImportProfilePreviewDialog(profile: _profile()),
            ),
            child: const Text('open'),
          ),
        ),
      ),
    );

    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();

    expect(find.text('已通过导入检查'), findsOneWidget);
    expect(find.textContaining('启动 VPN 时仍会根据当前设备'), findsOneWidget);
    expect(find.textContaining('技术详情'), findsNothing);
  });

  testWidgets(
      'duplicate import preview names the saved profile and cancel changes nothing',
      (tester) async {
    _useLargeViewport(tester);
    ProfileImportDecision? result;

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) {
            return FilledButton(
              onPressed: () async {
                result = await showDialog<ProfileImportDecision>(
                  context: context,
                  builder: (_) => ImportProfilePreviewDialog(
                    profile: _profile(),
                    exactDuplicateProfiles: [
                      _summary(
                        'profile-existing',
                        '已保存机场.yaml',
                        active: true,
                      ),
                    ],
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

    expect(find.text('已存在内容完全相同的配置：'), findsOneWidget);
    expect(find.text('已保存机场.yaml'), findsOneWidget);
    expect(find.text('当前使用'), findsOneWidget);
    expect(
      find.text(
        '推荐直接使用已有配置。只有确实需要独立副本时才另存，并使用不同名称；取消不会更改任何配置。',
      ),
      findsOneWidget,
    );
    expect(find.widgetWithText(OutlinedButton, '另存为副本'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '使用已有配置'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '确认导入'), findsNothing);

    await tester.tap(find.widgetWithText(TextButton, '取消'));
    await tester.pumpAndSettle();

    expect(result, isNull);
  });

  testWidgets('duplicate preview uses the selected existing profile',
      (tester) async {
    _useLargeViewport(tester);
    ProfileImportDecision? result;

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) => FilledButton(
            onPressed: () async {
              result = await showDialog<ProfileImportDecision>(
                context: context,
                builder: (_) => ImportProfilePreviewDialog(
                  profile: _profile(),
                  exactDuplicateProfiles: [
                    _summary('profile-inactive', '备用配置'),
                    _summary('profile-active', '当前配置', active: true),
                  ],
                ),
              );
            },
            child: const Text('open'),
          ),
        ),
      ),
    );

    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();

    final activeChoice = tester.widget<ListTile>(
      find.byKey(
        const ValueKey('netpilot.import_preview.existing.profile-active'),
      ),
    );
    final inactiveChoice = tester.widget<ListTile>(
      find.byKey(
        const ValueKey('netpilot.import_preview.existing.profile-inactive'),
      ),
    );
    expect(activeChoice.selected, isTrue);
    expect(inactiveChoice.selected, isFalse);

    await tester.tap(find.widgetWithText(FilledButton, '使用已有配置'));
    await tester.pumpAndSettle();

    expect(result, isA<ProfileImportUseExistingDecision>());
    expect(
      (result! as ProfileImportUseExistingDecision).profileId,
      'profile-active',
    );
  });

  testWidgets('English duplicate preview requires explicit Import as copy',
      (tester) async {
    _useLargeViewport(tester);
    ProfileImportDecision? result;

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) {
            return FilledButton(
              onPressed: () async {
                result = await showDialog<ProfileImportDecision>(
                  context: context,
                  builder: (_) => ImportProfilePreviewDialog(
                    profile: _profile(),
                    exactDuplicateProfiles: [
                      _summary('profile-existing', 'home', active: true),
                    ],
                  ),
                );
              },
              child: const Text('open'),
            );
          },
        ),
        language: AppLanguage.en,
      ),
    );

    await tester.tap(find.text('open'));
    await tester.pumpAndSettle();

    expect(
      find.text('The same content is already saved as:'),
      findsOneWidget,
    );
    expect(find.text('home'), findsWidgets);
    expect(find.text('Import source: home.yaml'), findsOneWidget);
    expect(
      find.text(
        'Use the existing profile unless you need an independent copy. '
        'Copies require a different name. Cancel makes no changes.',
      ),
      findsOneWidget,
    );

    await tester.tap(find.widgetWithText(OutlinedButton, 'Import as copy'));
    await tester.pump();
    expect(find.text('Choose a different name for the copy.'), findsOneWidget);

    await tester.enterText(find.byType(TextField), 'Office');
    await tester.tap(
      find.widgetWithText(OutlinedButton, 'Import as copy'),
    );
    await tester.pumpAndSettle();

    expect(result, isA<ProfileImportSaveDecision>());
    expect((result! as ProfileImportSaveDecision).sourceName, 'Office');
  });

  testWidgets('StaticRuleList and CompiledRuntimeRuleList limit visible items',
      (tester) async {
    _useLargeViewport(tester);

    await tester.pumpWidget(
      _wrap(
        ListView(
          children: [
            StaticRuleList(
              rules: List.generate(7, _rule),
            ),
            CompiledRuntimeRuleList(
              rules: List.generate(
                9,
                (index) => _compiledRuntimeRule(
                  matchValue: 'example-$index.com',
                ),
              ),
            ),
          ],
        ),
      ),
    );

    expect(find.text('匹配内容：Proxy · 出口：policy-0'), findsOneWidget);
    expect(find.text('匹配内容：Proxy · 出口：policy-5'), findsOneWidget);
    expect(find.text('匹配内容：Proxy · 出口：policy-6'), findsNothing);
    expect(find.text('完整域名 example-0.com'), findsOneWidget);
    expect(find.text('完整域名 example-7.com'), findsOneWidget);
    expect(find.text('完整域名 example-8.com'), findsNothing);
  });

  testWidgets('StaticRuleList renders MATCH as a fallback outbound',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        StaticRuleList(
          rules: [
            RouteRuleView.fromJson({
              'raw': 'MATCH,SELECT',
              'kind': 'MATCH',
              'target': 'SELECT',
              'policy': '',
            }),
          ],
        ),
      ),
    );

    expect(find.text('前面规则都未匹配的流量（MATCH 兜底）'), findsOneWidget);
    expect(find.text('兜底出口：SELECT'), findsOneWidget);
    expect(find.textContaining('SELECT ->'), findsNothing);
  });

  testWidgets('CompiledRuntimeRuleList exposes source actions by stable id',
      (tester) async {
    _useLargeViewport(tester);
    RuleOverlayView? editedRule;
    DecisionCacheView? clearedCache;

    await tester.pumpWidget(
      _wrap(
        CompiledRuntimeRuleList(
          rules: [
            _compiledRuntimeRule(),
            _compiledRuntimeRule(
              source: 'decision_cache',
              sourceId: 'cache-rule-1',
              matchValue: 'cached.example.com',
              reason: 'lowest measured latency',
              path: PathRefView(type: 'direct', name: ''),
            ),
          ],
          runtimeConfig: _runtimeConfig(),
          onEditRuleSource: (rule) => editedRule = rule,
          onClearCacheSource: (cache) => clearedCache = cache,
        ),
      ),
    );

    await tester.tap(find.widgetWithText(OutlinedButton, '编辑规则'));
    await tester.tap(find.widgetWithText(OutlinedButton, '清除此学习记录'));
    await tester.pump();

    expect(editedRule?.id, 'fixed-rule-1');
    expect(clearedCache?.id, 'cache-rule-1');
  });

  testWidgets('CompiledRuntimeRuleList explains stale source ids',
      (tester) async {
    _useLargeViewport(tester);

    await tester.pumpWidget(
      _wrap(
        CompiledRuntimeRuleList(
          rules: [
            _compiledRuntimeRule(sourceId: 'missing-rule'),
            _compiledRuntimeRule(
              source: 'decision_cache',
              sourceId: 'missing-cache',
              matchValue: 'cached.example.com',
            ),
          ],
          runtimeConfig: RuntimeConfigView.fromJson({
            'state_version': const {
              'lineage': 's1:11111111111111111111111111111111',
              'generation': 1,
            },
            'available_paths': [
              {'type': 'direct'},
              {'type': 'proxy_group', 'name': 'Proxy'},
            ],
          }),
          onEditRuleSource: (_) {},
          onClearCacheSource: (_) {},
        ),
      ),
    );

    expect(find.textContaining('来源记录已变化'), findsNWidgets(2));
    expect(find.widgetWithText(OutlinedButton, '编辑规则'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, '清除此学习记录'), findsNothing);
  });
}

void _useLargeViewport(WidgetTester tester) {
  tester.view.physicalSize = const Size(1100, 1600);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
}

ProfileEditorSnapshot _editor(ProfileEditorStatus status) =>
    ProfileEditorSnapshot(
      status: status,
      contentSha256: 'sha256:${'a' * 64}',
      profileId: switch (status) {
        ProfileEditorStatus.saved ||
        ProfileEditorStatus.modified ||
        ProfileEditorStatus.inconsistent =>
          'profile-a',
        ProfileEditorStatus.empty || ProfileEditorStatus.newDraft => '',
      },
      baseContentSha256: switch (status) {
        ProfileEditorStatus.saved ||
        ProfileEditorStatus.modified ||
        ProfileEditorStatus.inconsistent =>
          'sha256:${'b' * 64}',
        ProfileEditorStatus.empty || ProfileEditorStatus.newDraft => '',
      },
    );

Widget _wrap(
  Widget child, {
  AppLanguage language = AppLanguage.zh,
}) {
  return AppStringsScope(
    language: language,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      home: Scaffold(
        body: SizedBox(
          width: 1100,
          height: 1600,
          child: child,
        ),
      ),
    ),
  );
}

Future<void> _expandRawYaml(WidgetTester tester) async {
  if (find.byType(TextField).evaluate().isNotEmpty) return;
  await tester.tap(find.text('原始 YAML（敏感）'));
  await tester.pumpAndSettle();
  expect(find.byType(TextField), findsOneWidget);
}

ProfileView _profile({
  List<String> warnings = const [],
  List<RouteRuleView>? rules,
}) {
  return ProfileView(
    id: 'profile-a',
    sourceName: 'home.yaml',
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
    rules: rules ?? [_rule(0)],
    warnings: warnings,
  );
}

ProfileSummaryView _summary(
  String id,
  String sourceName, {
  bool active = false,
}) =>
    ProfileSummaryView(
      id: id,
      sourceName: sourceName,
      engine: 'mihomo',
      configHash: '0123456789abcdef',
      importedAt: 1,
      updatedAt: 1,
      contentSizeBytes: 10,
      contentSha256:
          'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
      nodeCount: 1,
      proxyGroupCount: 1,
      ruleCount: 1,
      warningCount: 0,
      active: active,
    );

RouteRuleView _rule(int index) {
  return RouteRuleView.fromJson({
    'raw': 'DOMAIN-SUFFIX,example-$index.com,Proxy',
    'kind': 'DOMAIN-SUFFIX',
    'target': 'Proxy',
    'policy': 'policy-$index',
  });
}

CompiledRuntimeRuleView _compiledRuntimeRule({
  String source = 'fixed_overlay',
  String sourceId = 'fixed-rule-1',
  String matchValue = 'example.com',
  PathRefView? path,
  String reason = 'manually fixed path',
}) {
  return CompiledRuntimeRuleView(
    source: source,
    sourceId: sourceId,
    matchKind: 'DOMAIN',
    matchValue: matchValue,
    path: path ?? PathRefView(type: 'proxy_group', name: 'Proxy'),
    reason: reason,
  );
}

RuntimeConfigView _runtimeConfig() {
  return RuntimeConfigView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'available_paths': [
      {'type': 'direct'},
      {'type': 'proxy_group', 'name': 'Proxy'},
    ],
    'rule_overlays': [
      {
        'id': 'fixed-rule-1',
        'enabled': true,
        'kind': 'DOMAIN',
        'value': 'example.com',
        'strategy': 'balanced',
        'fixed_path': {'type': 'proxy_group', 'name': 'Proxy'},
      },
    ],
    'decision_cache': [
      {
        'id': 'cache-rule-1',
        'match_kind': 'DOMAIN',
        'match_value': 'cached.example.com',
        'selected_path': {'type': 'direct'},
        'reason': 'lowest measured latency',
      },
    ],
  });
}

String _compiledConfig() {
  return '''
tun:
  enable: false
  auto-route: false
  strict-route: false
dns:
  enable: true
  enhanced-mode: fake-ip
rules:
  - DOMAIN,example.com,Proxy
  - MATCH,DIRECT
''';
}

MihomoExecutionSummaryView _executionSummary() {
  return const MihomoExecutionSummaryView(
    tunExecutionMode: TunnelTunExecutionModeView.hostExternalFd,
    hostAutoRouteEnabled: true,
    hostStrictRouteEnabled: true,
    configTunEnabled: false,
    configAutoRouteEnabled: false,
    configStrictRouteEnabled: false,
    configRouteAutoDetectInterfaceEnabled: false,
    dnsHijackEnabled: true,
    tunStack: 'mixed',
    tunMtu: 9000,
    routeRuleCount: 2,
    proxyCount: 1,
    proxyGroupCount: 1,
    firstMatchRuleTarget: 'DIRECT',
  );
}
