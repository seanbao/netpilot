import 'dart:async';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/design/connection_choice_field.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/path_order_editor.dart';
import 'package:netpilot/rules/rule_draft_store.dart';
import 'package:netpilot/rules/rule_overlay_dialog.dart';

import 'support/product_test_fonts.dart';

void main() {
  setUpAll(loadProductTestFonts);
  for (final language in AppLanguage.values) {
    testWidgets(
        'normal editor keeps the target, paths and primary action clear ${language.name}',
        (tester) async {
      _phone(tester);
      final t = AppStrings(language);
      final store = _Store();
      final session = _session(store);
      RuleOverlayDraft? submitted;
      await tester.pumpWidget(_app(language, (context) async {
        submitted = await showRuleOverlayDraftDialog(
          context: context,
          title: t.newRule,
          draft: _draft,
          availablePaths: _paths,
          draftSession: session,
          isCurrent: () => session.isCurrent,
        );
      }));
      await tester.tap(find.text('Open'));
      await tester.pumpAndSettle();
      expect(find.byType(AlertDialog), findsNothing);
      expect(find.text(t.ruleEditorTarget), findsOneWidget);
      expect(find.text(t.ruleEditorRouting), findsOneWidget);
      expect(find.text(t.ruleEditorPathCount(12)), findsOneWidget);
      expect(find.byType(PathOrderEditor), findsNothing,
          reason: 'A long candidate list starts as a compact summary');
      expect(find.text(t.ruleEditorOptions).hitTestable(), findsOneWidget,
          reason: 'A real-sized catalog must not bury the other settings');
      expect(find.byType(ConnectionChoiceField<int>), findsNothing,
          reason: 'Retention is secondary and starts collapsed');
      expect(find.byTooltip(t.ruleDraftKeepAndClose).hitTestable(),
          findsOneWidget);
      expect(find.text(t.ruleDraftDiscard), findsNothing,
          reason: 'Discard does not compete with the primary action');
      expect(store.writes, 0,
          reason: 'Opening the editor does not write a draft');
      await _capture(tester, '${language.name}-entry');

      final primary = find.widgetWithText(FilledButton, t.addRule);
      final before = tester.getRect(primary);
      final pathsTitle = find.text(t.candidatePaths);
      await tester.tap(pathsTitle);
      await tester.pumpAndSettle();
      expect(find.byType(PathOrderEditor), findsOneWidget);
      expect(find.text('12. Node 10'), findsOneWidget);
      expect(store.writes, 0,
          reason: 'Opening the complete path list must not change it');
      final directActions = find.byTooltip(t.pathActions('DIRECT'));
      await tester.ensureVisible(directActions);
      await tester.tap(directActions);
      await tester.pumpAndSettle();
      await tester.tap(find.text(t.moveDown));
      await tester.pumpAndSettle();
      final orderedPaths = [_paths[1], _paths[0], ..._paths.skip(2)];
      expect(store.writes, 1);
      expect(store.record!.input.candidatePaths.map((path) => path.key),
          orderedPaths.map((path) => path.key));
      await tester.ensureVisible(pathsTitle);
      await tester.tap(pathsTitle);
      await tester.pumpAndSettle();
      expect(find.byType(PathOrderEditor), findsNothing);
      expect(tester.getRect(primary), before);
      await tester.ensureVisible(find.text(t.ruleEditorOptions));
      await tester.tap(find.text(t.ruleEditorOptions));
      await tester.pumpAndSettle();
      expect(find.byType(ConnectionChoiceField<int>), findsOneWidget);
      expect(tester.getRect(primary), before,
          reason: 'The primary action stays outside the scrolling form');
      expect(store.writes, 1, reason: 'Inspecting options is not a mutation');

      final field = find.descendant(
        of: find.bySemanticsIdentifier('netpilot.rule_editor.target'),
        matching: find.byType(TextField),
      );
      await tester.ensureVisible(field);
      await tester.enterText(field, 'files.example.com');
      tester.view.viewInsets = const FakeViewPadding(bottom: 280);
      await tester.pumpAndSettle();
      final rect = tester.getRect(primary);
      expect(rect.bottom, lessThanOrEqualTo(873 - 280));
      expect(rect.height, greaterThanOrEqualTo(48));
      expect(primary.hitTestable(), findsOneWidget);
      expect(tester.takeException(), isNull);
      await _capture(tester, '${language.name}-keyboard');
      await tester.tap(primary);
      await tester.pumpAndSettle();
      expect(submitted!.value, 'files.example.com');
      expect(submitted!.name, _draft.name);
      expect(submitted!.strategy, _draft.strategy);
      expect(submitted!.cacheTtlSeconds, _draft.cacheTtlSeconds);
      expect(submitted!.candidatePaths.map((path) => path.key),
          orderedPaths.map((path) => path.key));
      expect(store.record!.input.value, 'files.example.com');
      expect(find.byType(RuleOverlayDialog), findsNothing);
      expect(find.text('Open'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('collapsed paths expose unavailable selections until replaced',
      (tester) async {
    _phone(tester);
    const t = AppStrings(AppLanguage.en);
    final store = _Store();
    final session = _session(store);
    RuleOverlayDraft? result;
    await tester.pumpWidget(_app(AppLanguage.en, (context) async {
      result = await showRuleOverlayDraftDialog(
        context: context,
        draft: RuleOverlayDraft(
          kind: 'DOMAIN',
          value: 'files.example.com',
          strategy: 'balanced',
          candidatePaths: [
            _paths.first,
            PathRefView(type: 'node', name: 'Retired'),
          ],
        ),
        availablePaths: _paths,
        draftSession: session,
        isCurrent: () => session.isCurrent,
      );
    }));
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
    expect(find.byType(PathOrderEditor), findsNothing);
    expect(find.text(t.ruleEditorUnavailablePaths(1)).hitTestable(),
        findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, t.addRule));
    await tester.pumpAndSettle();
    expect(result, isNull);
    expect(store.writes, 0);
    expect(find.text(t.ruleDraftMissingPaths), findsOneWidget);
    await tester.tap(find.text(t.candidatePaths));
    await tester.pumpAndSettle();
    expect(store.writes, 0);
    expect(tester.takeException(), isNull);
    final search = find.descendant(
      of: find.bySemanticsIdentifier(pathOrderSearchSemanticsIdentifier),
      matching: find.byType(TextField),
    );
    await tester.ensureVisible(search);
    await tester.enterText(search, 'Proxy');
    await tester.pumpAndSettle();
    expect(find.widgetWithText(ActionChip, 'Node 1'), findsNothing);
    await tester.ensureVisible(find.text(t.candidatePaths));
    await tester.tap(find.text(t.candidatePaths));
    await tester.pumpAndSettle();
    expect(find.byType(PathOrderEditor), findsNothing);
    await tester.tap(find.text(t.candidatePaths));
    await tester.pumpAndSettle();
    expect(search, findsOneWidget);
    expect(tester.takeException(), isNull,
        reason: 'Search scroll offsets must not overwrite disclosure state');
    expect(store.writes, 0,
        reason: 'Searching and reopening paths do not alter the saved rule');
    final replacement = find.widgetWithText(ActionChip, 'Proxy');
    await tester.ensureVisible(replacement);
    await tester.tap(replacement);
    await tester.pumpAndSettle();
    expect(find.text(t.ruleEditorUnavailablePaths(1)), findsNothing);
    expect(store.record!.input.candidatePaths.map((path) => path.key),
        _paths.take(2).map((path) => path.key));
    await tester.tap(find.widgetWithText(FilledButton, t.addRule));
    await tester.pumpAndSettle();
    expect(result!.candidatePaths.map((path) => path.key),
        _paths.take(2).map((path) => path.key));
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'queued submit and Back cannot pop twice or duplicate a pending save',
      (tester) async {
    _phone(tester);
    final store = _Store()..gate = Completer<void>();
    addTearDown(() {
      if (!store.gate!.isCompleted) store.gate!.complete();
    });
    final session = _session(store);
    var completions = 0;
    RuleOverlayDraft? result;
    await tester.pumpWidget(_app(AppLanguage.en, (context) async {
      result = await showRuleOverlayDraftDialog(
        context: context,
        draft: _draft,
        availablePaths: _paths,
        draftSession: session,
        isCurrent: () => session.isCurrent,
      );
      completions++;
    }));
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
    final queuedCallback = tester
        .widget<FilledButton>(
          find.widgetWithText(FilledButton, 'Add rule'),
        )
        .onPressed!;
    queuedCallback();
    queuedCallback();
    await tester.pump();
    await tester.binding.handlePopRoute();
    await tester.binding.handlePopRoute();
    await tester.pump();
    expect(store.writes, 1);
    expect(completions, 0);
    expect(find.byType(RuleOverlayDialog), findsOneWidget);
    store.gate!.complete();
    await tester.pumpAndSettle();
    expect(completions, 1);
    expect(result!.name, _draft.name);
    expect(store.writes, 1);
    expect(find.text('Open'), findsOneWidget,
        reason: 'The source page must not be popped by a second completion');
    expect(tester.takeException(), isNull);
  });
}

void _phone(WidgetTester tester) {
  tester.view.physicalSize = const Size(393, 873);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  addTearDown(tester.view.resetViewInsets);
}

Widget _app(AppLanguage language, Future<void> Function(BuildContext) open) =>
    AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: RepaintBoundary(
        key: const Key('rule-editor-preview'),
        child: MaterialApp(
          debugShowCheckedModeBanner: false,
          theme: NetPilotTheme.data(),
          home: Scaffold(body: Builder(builder: (context) {
            return TextButton(
                onPressed: () => open(context), child: const Text('Open'));
          })),
        ),
      ),
    );

Future<void> _capture(WidgetTester tester, String name) async {
  final directory = Platform.environment['NETPILOT_RULE_EDITOR_PREVIEW'];
  if (directory == null) return;
  final boundary = tester.renderObject<RenderRepaintBoundary>(
    find.byKey(const Key('rule-editor-preview')),
  );
  await tester.runAsync(() async {
    final image = await boundary.toImage(pixelRatio: 2);
    final bytes = await image.toByteData(format: ui.ImageByteFormat.png);
    final file = File('$directory/$name.png');
    await file.parent.create(recursive: true);
    await file.writeAsBytes(bytes!.buffer.asUint8List());
    image.dispose();
  });
}

final _paths = [
  PathRefView(type: 'direct', name: ''),
  PathRefView(type: 'selector', name: 'Proxy'),
  for (var index = 1; index <= 10; index++)
    PathRefView(type: 'node', name: 'Node $index'),
];
final _draft = RuleOverlayDraft(
  name: 'Downloads',
  kind: 'DOMAIN-SUFFIX',
  value: 'example.com',
  strategy: 'balanced',
  cacheTtlSeconds: 604800,
  candidatePaths: _paths,
);
RuleDraftSession _session(_Store store) {
  final baseline = RuleDraftBaseline(
    profileId: 'profile-a',
    configurationRevision: 'revision-a',
    profileContentSha256: 'content-a',
    policySha256: 'policy-a',
    availablePaths: _paths,
    originalRule: null,
  );
  return RuleDraftSession(
    store: store,
    currentBaseline: () => baseline,
    baseline: baseline,
    ruleId: '',
  );
}

class _Store implements RuleDraftStore {
  RuleDraftRecord? record;
  Completer<void>? gate;
  int writes = 0;
  @override
  Future<List<RuleDraftRecord>> list(String profileId) async =>
      record == null ? [] : [record!];
  @override
  Future<RuleDraftRecord?> load(String profileId, String ruleId) async =>
      record;
  @override
  Future<void> save(RuleDraftRecord value) async {
    writes++;
    if (gate != null) await gate!.future;
    record = value;
  }

  @override
  Future<void> remove(
      String profileId, String ruleId, String expectedWriteId) async {
    if (record?.writeId == expectedWriteId) record = null;
  }
}
