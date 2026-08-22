import 'dart:io';
import 'dart:ui' as ui;
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/design/connection_controls.dart';
import 'package:netpilot/rules/persistent_repair_draft_store.dart';
import 'package:netpilot/rules/persistent_repair_drafts_card.dart';
import 'package:netpilot/rules/repair_drafts_section.dart';
import 'package:netpilot/rules/rule_drafts_card.dart';
import 'package:netpilot/rules/restored_repair_inputs_panel.dart';
import 'persistent_repair_draft_test.dart' show DraftHost;
import 'persistent_repair_journey_test.dart' show Journey, tapVisible;
import 'profile_repair_input_test.dart';
import 'support/target_evidence_fixtures.dart';
import 'support/product_test_fonts.dart';

class _Page {
  final wire = InputWire(),
      host = DraftHost(),
      controls = Journey(realisticControls: true);
  late final store = HostPersistentRepairDraftStore(host),
      client = InputPanelClient(wire);
  late final owner = TargetOperationCoordinator(
      store: controls.store,
      clearClient: null,
      verificationClient: null,
      repairInputs: client,
      persistentDrafts: store);
  final page = inputResponse('page-first').execute.readProfileRepairInputs;
  int continues = 0;
  bool withDraftList = false;
  String? configuration;
  Future<void> start() async {
    controls.store.afterCreate = () async {
      wire.persisted = true;
    };
    await owner.refresh();
  }

  void dispose() {
    owner.dispose();
    controls.dispose();
  }

  Widget app({double scale = 1}) => AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          theme: NetPilotTheme.data(),
          builder: (context, child) => MediaQuery(
              data: MediaQuery.of(context)
                  .copyWith(textScaler: TextScaler.linear(scale)),
              child: RepaintBoundary(
                  key: const Key('restore-input-image'), child: child!)),
          home: Scaffold(
              body: ListView(children: [
            if (withDraftList)
              RepairDraftsSection(
                  profileId: page.profileId,
                  profile: targetFixtureProfile(page.profileId),
                  configurationRevision:
                      configuration ?? page.configurationRevision,
                  operations: owner,
                  connectionControlsBuilder: controls.controls,
                  onContinue: (_) => continues++)
            else
              RestoredRepairInputsPanel(
                  profile: targetFixtureProfile(page.profileId),
                  configurationRevision:
                      configuration ?? page.configurationRevision,
                  client: client,
                  operations: owner,
                  drafts: store,
                  connectionControlsBuilder: controls.controls,
                  onContinue: (_) => continues++)
          ]))));
  Future<void> open(WidgetTester tester, {double scale = 1}) async {
    await start();
    await tester.pumpWidget(app(scale: scale));
    await tester.pumpAndSettle();
    await tapVisible(tester, find.text('Restored inputs to review'));
    await tapVisible(tester, find.text(page.inputs.first.target.value));
  }
}

void main() {
  setUpAll(loadProductTestFonts);
  Future<void> editorAction(WidgetTester tester, String label) async {
    final list = find.descendant(
        of: find.byType(PersistentRepairDraftEditorPage),
        matching: find.byType(ListView));
    await tester.scrollUntilVisible(find.text(label), 200,
        scrollable:
            find.descendant(of: list, matching: find.byType(Scrollable)).first);
    await tapVisible(tester, find.text(label));
  }

  testWidgets(
      'restored-input editor refreshes the open draft list after save and delete',
      (tester) async {
    final p = _Page()..withDraftList = true;
    addTearDown(p.dispose);
    await p.start();
    await tester.pumpWidget(p.app());
    await tester.pumpAndSettle();
    expect(find.text('No unfinished drafts'), findsOneWidget);
    await tapVisible(tester, find.text('Restored inputs to review'));
    await tapVisible(tester, find.text(p.page.inputs.first.target.value));
    await tapVisible(tester, find.text('Edit draft'));
    expect(find.byType(PersistentRepairDraftEditorPage), findsOneWidget);
    await editorAction(tester, 'Save and return');

    final list = find.byType(RuleDraftsCard);
    final savedEntry = find.descendant(
        of: list, matching: find.text(p.page.inputs.first.target.value));
    await tester.ensureVisible(list);
    await tester.pumpAndSettle();
    expect(savedEntry, findsOneWidget);
    expect(find.text('No unfinished drafts'), findsNothing);
    expect(p.wire.sent, isEmpty);

    // Reopen from the restored-input panel, then delete in its editor.
    // The sibling list must update without its refresh button or a new route.
    await tapVisible(tester, find.text('Edit draft'));
    await editorAction(tester, 'Delete draft');
    await tapVisible(
        tester, find.widgetWithText(TextButton, 'Delete draft').last);
    await tester.ensureVisible(list);
    await tester.pumpAndSettle();
    expect(find.text('No unfinished drafts'), findsOneWidget);
    expect(savedEntry, findsNothing);
    expect(await p.store.list(p.page.profileId), isEmpty);
    expect(p.wire.sent, isEmpty);
    expect(p.owner.pending, isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets('lost save reply refreshes drafts without retrying the write',
      (tester) async {
    final p = _Page()..withDraftList = true;
    addTearDown(p.dispose);
    await p.start();
    await tester.pumpWidget(p.app());
    await tester.pumpAndSettle();
    expect(find.text('No unfinished drafts'), findsOneWidget);
    await tapVisible(tester, find.text('Restored inputs to review'));
    await tapVisible(tester, find.text(p.page.inputs.first.target.value));
    p.host.loseNextReply = true;
    await tapVisible(tester, find.text('Edit draft'));
    expect(find.byType(PersistentRepairDraftEditorPage), findsNothing);
    final list = find.byType(RuleDraftsCard);
    await tester.ensureVisible(list);
    await tester.pumpAndSettle();
    expect(
        find.descendant(
            of: list, matching: find.text(p.page.inputs.first.target.value)),
        findsOneWidget);
    expect(p.host.writes, hasLength(1));
    expect(p.wire.sent, isEmpty);
    expect(p.owner.pending, isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'restored input becomes an editable draft with no verification or mutation',
      (tester) async {
    final p = _Page();
    addTearDown(p.dispose);
    await p.open(tester);
    await tapVisible(tester, find.text('Edit draft'));
    expect(find.byType(PersistentRepairDraftEditorPage), findsOneWidget);
    final draft =
        await p.store.load(p.page.profileId, p.page.inputs.first.target);
    expect(draft, isNotNull);
    expect(draft!.selectedPath.type, reads.PathType.PATH_TYPE_DIRECT);
    expect(draft.selectedPath.name, isEmpty);
    expect(draft.fields.first, p.page.inputs.first.scope.domains.join('\n'));
    expect(draft.customScope, isTrue);
    expect(p.wire.sent, isEmpty);
    expect(p.owner.pending, isNull);
    expect(find.text('Compare current routes'), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'opening a restored input never overwrites an existing target draft',
      (tester) async {
    final p = _Page();
    addTearDown(p.dispose);
    final original = PersistentRepairDraft(
        profileId: p.page.profileId,
        configurationRevision: p.page.configurationRevision,
        target: p.page.inputs.first.target,
        selectedPath: reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT),
        fields: ['my unfinished domain', 'suffix', '8.8.8.0/24', 'provider'],
        customScope: true,
        writeId: PersistentRepairDraft.newWriteId(),
        updatedAtMs: DateTime.now().millisecondsSinceEpoch);
    await p.store.save(original, expectedWriteId: '');
    final writes = p.host.writes.length;
    await p.open(tester);
    await tapVisible(tester, find.text('Edit draft'));
    expect(find.byType(PersistentRepairDraftEditorPage), findsOneWidget);
    expect(find.text('my unfinished domain'), findsOneWidget);
    expect(p.host.writes, hasLength(writes));
    expect((await p.store.load(p.page.profileId, original.target))!.writeId,
        original.writeId);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  for (final scale in [1.0, 2.0]) {
    testWidgets(
        'missing route requires explicit selection and keeps live controls at $scale',
        (tester) async {
      await tester.binding.setSurfaceSize(const Size(390, 844));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final p = _Page();
      addTearDown(p.dispose);
      p.client.selectedPath = 'removed subscription group';
      await p.open(tester, scale: scale);
      await tapVisible(tester, find.text('Edit draft'));
      expect(find.text('Choose a draft route'), findsOneWidget);
      expect(find.byType(ConnectionControlBar), findsOneWidget);
      expect(p.host.writes, isEmpty);
      expect(p.wire.sent, isEmpty);
      final directory =
          Platform.environment['NETPILOT_REPAIR_RESTORE_VISUAL_DIR'];
      if (directory != null) {
        await tester.runAsync(() async {
          final boundary = tester.renderObject<RenderRepaintBoundary>(
              find.byKey(const Key('restore-input-image')));
          final image = await boundary.toImage();
          try {
            final bytes =
                await image.toByteData(format: ui.ImageByteFormat.png);
            Directory(directory).createSync(recursive: true);
            File('$directory/restored-route-$scale.png')
                .writeAsBytesSync(bytes!.buffer.asUint8List());
          } finally {
            image.dispose();
          }
        });
      }
      await tapVisible(tester, find.widgetWithText(ListTile, 'DIRECT'));
      expect(find.byType(PersistentRepairDraftEditorPage), findsOneWidget);
      expect(
          (await p.store.load(p.page.profileId, p.page.inputs.first.target))!
              .selectedPath
              .type,
          reads.PathType.PATH_TYPE_DIRECT);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  testWidgets(
      'configuration change while delete dialog is open prevents sending',
      (tester) async {
    final p = _Page();
    addTearDown(p.dispose);
    await p.open(tester);
    await tapVisible(tester, find.text('Delete input'));
    expect(find.text('Delete this restored input?'), findsOneWidget);
    p.configuration = 'sha256:${'c' * 64}';
    await tester.pumpWidget(p.app());
    await tester.pumpAndSettle();
    await tapVisible(
        tester, find.widgetWithText(TextButton, 'Delete input').last);
    expect(p.wire.sent, isEmpty);
    expect(p.owner.pending, isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'cancelling route selection keeps the restored input and saves nothing',
      (tester) async {
    final p = _Page();
    addTearDown(p.dispose);
    p.client.selectedPath = 'missing';
    await p.open(tester);
    await tapVisible(tester, find.text('Edit draft'));
    await tapVisible(tester, find.text('Cancel'));
    expect(p.host.writes, isEmpty);
    expect(p.wire.sent, isEmpty);
    expect(find.text('Restored inputs to review'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });
}
