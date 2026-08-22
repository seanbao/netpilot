import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:ui' as ui;
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/bridge/persistent_repair_models.dart';
import 'package:netpilot/rules/host_rule_draft_store.dart';
import 'package:netpilot/rules/persistent_repair_draft_store.dart';
import 'package:netpilot/rules/persistent_repair_draft_session.dart';
import 'package:netpilot/rules/persistent_repair_drafts_card.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'persistent_repair_journey_test.dart'
    show Journey, showVisible, tapVisible;
import 'support/product_test_fonts.dart';

pb.RuntimeTargetIdentity target() => pb.RuntimeTargetIdentity(
    kind: 'domain',
    value: 'example.com',
    port: 443,
    protocol: 'tcp',
    family: 'any');
PersistentRepairDraft draft(int write,
        {pb.RuntimeTargetIdentity? identity, List<String>? fields}) =>
    PersistentRepairDraft(
        profileId: 'p',
        configurationRevision: 'sha256:${'a' * 64}',
        target: identity ?? target(),
        selectedPath: reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT),
        fields: fields ??
            [
              '  下载.example\nunfinished.  ',
              '',
              '183.2.172.177/32\n',
              'CN addresses\n另一个地址集'
            ],
        customScope: true,
        writeId: 'rdw1:${write.toRadixString(16).padLeft(32, '0')}',
        updatedAtMs: DateTime.now().millisecondsSinceEpoch);

// Implements Host CAS and response loss only. These tests are not Android disk
// proof; the native store's file/reopen test consumes the exported JSON below.
class DraftHost implements DailyUseClientPort {
  final records = <(String, String), RuleDraftDocumentView>{};
  final writes = <({RuleDraftDocumentView document, String expected})>[];
  bool loseNextReply = false, failRead = false, rejectWrites = false;
  Completer<void>? gate;
  @override
  Future<List<RuleDraftDocumentView>> readRuleDrafts(String profile,
      {String? ruleId}) async {
    if (failRead) throw StateError('read failed');
    return records.values
        .where((v) =>
            v.profileId == profile && (ruleId == null || v.ruleId == ruleId))
        .toList();
  }

  @override
  Future<void> writeRuleDraft(
      RuleDraftDocumentView doc, String expected) async {
    writes.add((document: doc, expected: expected));
    await gate?.future;
    if (rejectWrites) throw StateError('temporary storage failure');
    final key = (doc.profileId, doc.ruleId),
        old = records[(doc.profileId, doc.ruleId)];
    if (old?.writeId == doc.writeId) {
      if (base64Encode(old!.json) != base64Encode(doc.json)) {
        throw StateError('identity reused');
      }
      return;
    }
    if ((old?.writeId ?? '') != expected) throw StateError('write conflict');
    records[key] = doc;
    if (loseNextReply) {
      loseNextReply = false;
      throw StateError('reply lost after commit');
    }
  }

  @override
  Future<void> deleteRuleDraft(
      String profile, String key, String expected) async {
    final old = records[(profile, key)];
    if (old == null) return;
    if (old.writeId != expected) throw StateError('delete conflict');
    records.remove((profile, key));
  }

  @override
  dynamic noSuchMethod(Invocation invocation) =>
      throw UnimplementedError(invocation.memberName.toString());
}

void main() {
  setUpAll(loadProductTestFonts);
  test(
      'raw incomplete scope survives reopen without retaining execution authority',
      () async {
    final host = DraftHost(), value = draft(1);
    final store = HostPersistentRepairDraftStore(host);
    await store.save(value, expectedWriteId: '');
    final loaded =
        (await HostPersistentRepairDraftStore(host).load('p', target()))!;
    expect(loaded.fields, value.fields);
    expect(loaded.target, value.target);
    expect(await HostRuleDraftStore(host).list('p'), isEmpty);
    expect((await store.list('p')).single.writeId, value.writeId);
    final directory = Platform.environment['NETPILOT_REPAIR_DRAFT_FIXTURE_DIR'];
    if (directory != null) {
      Directory(directory).createSync(recursive: true);
      final second = draft(2, fields: [
        '  未完成\nunfinished.  ',
        '',
        '183.2.172.177/32',
        'CN addresses'
      ]);
      for (final entry in [value, second]) {
        final document = reads.RuleDraftDocument(
            profileId: entry.profileId,
            ruleId: entry.key,
            writeId: entry.writeId,
            updatedUnixMs: Int64(entry.updatedAtMs),
            json: utf8.encode(jsonEncode(entry.toJson())));
        File('$directory/${entry == value ? '01' : '02'}.document.pb')
            .writeAsBytesSync(document.writeToBuffer());
      }
    }
    expect(
        () => PersistentRepairDraft.fromJson(
            {...value.toJson(), 'preview_id': 'expired-grant'}),
        throwsFormatException);
    expect(() => draft(2, fields: ['x' * 49152, '', '', '']),
        throwsFormatException);
    await store.remove(loaded);
    expect(await store.load('p', target()), isNull);
  });
  test('uncertain write is replayed exactly before newer edits and deletion',
      () async {
    final host = DraftHost();
    final actual = HostPersistentRepairDraftStore(host);
    final session = PersistentRepairDraftSession(actual, 'p', target());
    addTearDown(session.dispose);
    await session.load();
    host.loseNextReply = true;
    final first = draft(1), second = draft(2);
    expect(await session.update(first), isFalse);
    expect(await session.update(second), isTrue);
    expect(host.writes.map((v) => v.document.writeId),
        [first.writeId, first.writeId, second.writeId]);
    expect(host.writes.map((v) => v.expected), ['', '', first.writeId]);
    expect((await actual.load('p', target()))!.writeId, second.writeId);
    await expectLater(actual.remove(first), throwsStateError);
    await session.discard();
    expect(await actual.load('p', target()), isNull);
  });
  test('list refresh and stale editor cannot overwrite a newer draft',
      () async {
    final host = DraftHost(), first = draft(1), second = draft(2);
    final store = HostPersistentRepairDraftStore(host);
    await store.save(first, expectedWriteId: '');
    final a = PersistentRepairDraftSession(store, 'p', target()),
        b = PersistentRepairDraftSession(store, 'p', target());
    addTearDown(a.dispose);
    addTearDown(b.dispose);
    await a.load();
    await b.load();
    expect(await a.update(second), isTrue);
    expect((await store.list('p')).single.writeId, second.writeId);
    expect(await b.update(draft(3)), isFalse);
    expect(await b.flush(), isFalse);
    expect((await store.load('p', target()))!.writeId, second.writeId);
  });
  test(
      'edits arriving during a write preserve the final input after navigation',
      () async {
    final host = DraftHost()..gate = Completer<void>();
    final store = HostPersistentRepairDraftStore(host);
    final session = PersistentRepairDraftSession(store, 'p', target());
    await session.load();
    final first = session.update(draft(1));
    await Future<void>.delayed(Duration.zero);
    final last = draft(2);
    final second = session.update(last);
    session.dispose();
    host.gate!.complete();
    expect(await first, isTrue);
    expect(await second, isTrue);
    expect((await store.load('p', target()))!.fields, last.fields);
    expect(host.writes.last.document.writeId, last.writeId);
  });
  test('failed loading cannot replace unread saved input', () async {
    final host = DraftHost()..failRead = true;
    final session = PersistentRepairDraftSession(
        HostPersistentRepairDraftStore(host), 'p', target());
    addTearDown(session.dispose);
    await expectLater(session.load(), throwsStateError);
    expect(await session.flush(), isFalse);
    expect(() => session.update(draft(1)), throwsStateError);
    expect(host.writes, isEmpty);
  });
  testWidgets('restored scope needs a fresh review and Back preserves edits',
      (tester) async {
    final host = DraftHost();
    final actual = HostPersistentRepairDraftStore(host);
    final j = Journey(drafts: actual);
    addTearDown(j.dispose);
    final identity = j.reader.observation.target;
    await actual.save(
        draft(1,
            identity: identity,
            fields: [identity.value, '', '183.2.172.177/32', '']),
        expectedWriteId: '');
    await j.open(tester);
    expect(j.reader.requests, isEmpty);
    await showVisible(tester, find.byKey(const Key('persistent-save')));
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('persistent-save')))
            .onPressed,
        isNull);
    await tapVisible(tester, find.byKey(const Key('persistent-preview')));
    await tester.pumpAndSettle();
    expect(j.reader.requests, hasLength(1));
    await tapVisible(tester, find.byKey(const Key('persistent-advanced')));
    await tester.pumpAndSettle();
    await showVisible(tester, find.byKey(const Key('persistent-scope-3')));
    await tester.enterText(find.byKey(const Key('persistent-scope-3')),
        'CN addresses\nunfinished ');
    await tester.pumpAndSettle();
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect((await actual.load('p', identity))!.fields[3],
        'CN addresses\nunfinished ');
    await tester.tap(find.byKey(const Key('open-review')));
    await tester.pumpAndSettle();
    expect(j.reader.requests, hasLength(1));
    expect(find.textContaining('已恢复编辑内容'), findsOneWidget);
    expect(j.host.commands, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'failed Back flush releases preview busy and fences its late reply',
      (tester) async {
    final host = DraftHost();
    final store = HostPersistentRepairDraftStore(host);
    final j = Journey(drafts: store);
    addTearDown(j.dispose);
    addTearDown(() => tester.pumpWidget(const SizedBox.shrink()));
    final identity = j.reader.observation.target;
    await store.save(
        draft(1,
            identity: identity,
            fields: [identity.value, '', '183.2.172.177/32', '']),
        expectedWriteId: '');
    await j.open(tester);
    await tapVisible(tester, find.byKey(const Key('persistent-advanced')));
    await showVisible(tester, find.byKey(const Key('persistent-scope-0')));
    host.rejectWrites = true;
    await tester.enterText(
        find.byKey(const Key('persistent-scope-0')), 'edited.download.example');
    await tester.pumpAndSettle();
    expect(host.writes, hasLength(2));
    final oldPreview = Completer<PersistentRepairPreviewView>();
    j.reader.delayed = oldPreview;
    await showVisible(tester, find.byKey(const Key('persistent-preview')));
    await tester.tap(find.byKey(const Key('persistent-preview')));
    await tester.pump();
    expect(j.reader.requests, hasLength(1));
    await tester.pageBack();
    await tester.pumpAndSettle();
    await showVisible(tester, find.textContaining('草稿保存状态未确认'));
    expect(find.textContaining('草稿保存状态未确认'), findsOneWidget);
    await showVisible(tester, find.byKey(const Key('persistent-preview')));
    expect(
        tester
            .widget<OutlinedButton>(find.byKey(const Key('persistent-preview')))
            .onPressed,
        isNotNull);
    await showVisible(tester, find.byKey(const Key('persistent-scope-0')));
    expect(
        tester
            .widget<TextField>(find.byKey(const Key('persistent-scope-0')))
            .enabled,
        isTrue);
    host.rejectWrites = false;
    await tester.enterText(
        find.byKey(const Key('persistent-scope-0')), 'retry.download.example');
    await tester.pumpAndSettle();
    expect((await store.load('p', identity))!.fields.first,
        'retry.download.example');
    final currentPreview = Completer<PersistentRepairPreviewView>();
    j.reader.delayed = currentPreview;
    await showVisible(tester, find.byKey(const Key('persistent-preview')));
    await tester.tap(find.byKey(const Key('persistent-preview')));
    await tester.pump();
    expect(j.reader.requests, hasLength(2));
    oldPreview.complete(j.reader.response(j.reader.requests.first));
    await tester.pumpAndSettle();
    expect(
        tester
            .widget<OutlinedButton>(find.byKey(const Key('persistent-preview')))
            .onPressed,
        isNull);
    expect(j.operations.pending, isNull);
    expect(j.host.commands, isEmpty);
    currentPreview.complete(j.reader.response(j.reader.requests.last));
    await tester.pumpAndSettle();
    await showVisible(tester, find.byKey(const Key('persistent-scope-0')));
    final field =
        tester.widget<TextField>(find.byKey(const Key('persistent-scope-0')));
    expect(field.enabled, isTrue);
    expect(field.controller!.text, 'retry.download.example');
    await showVisible(tester, find.text('审阅生效范围'));
    expect(
        find.byWidgetPredicate((widget) =>
            widget is SelectableText &&
            widget.data == 'retry.download.example'),
        findsOneWidget);
    expect(j.operations.pending, isNull);
    expect(j.host.commands, isEmpty);
  });
  for (final invalidation in ['expiry', 'owner']) {
    testWidgets('draft flush cannot submit after $invalidation',
        (tester) async {
      final host = DraftHost();
      final j = Journey(drafts: HostPersistentRepairDraftStore(host));
      addTearDown(j.dispose);
      await j.open(tester);
      final gate = Completer<void>();
      host.gate = gate;
      await tapVisible(tester, find.byKey(const Key('persistent-preview')));
      expect(host.writes, hasLength(2));
      await showVisible(tester, find.byKey(const Key('persistent-save')));
      await tester.tap(find.byKey(const Key('persistent-save')));
      await tester.pump();
      expect(j.operations.pending, isNull);
      if (invalidation == 'expiry') {
        j.reader.now += 31000;
      } else {
        j.current = false;
        j.authority.notifyListeners();
      }
      gate.complete();
      await tester.pumpAndSettle();
      expect(j.host.commands, isEmpty);
      expect(j.operations.pending, isNull);
      expect(j.changed, 0);
      expect(find.textContaining('本次操作结果未能确认'), findsNothing);
      expect(find.textContaining('未能生成当前修复方案'), findsOneWidget);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  for (final scale in [1.0, 2.0]) {
    testWidgets(
        'standalone draft editor at $scale saves text without a repair client',
        (tester) async {
      await tester.binding.setSurfaceSize(const Size(390, 844));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final host = DraftHost(), value = draft(1);
      final store = HostPersistentRepairDraftStore(host);
      await store.save(value, expectedWriteId: '');
      await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.zh,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              debugShowCheckedModeBanner: false,
              theme: NetPilotTheme.data(),
              builder: (context, child) => MediaQuery(
                  data: MediaQuery.of(context)
                      .copyWith(textScaler: TextScaler.linear(scale)),
                  child: RepaintBoundary(
                      key: const Key('repair-draft-image'), child: child!)),
              home: PersistentRepairDraftEditorPage(
                  store: store,
                  draft: value,
                  connectionControlsBuilder: (context,
                          {required localOperationInProgress,
                          required compact}) =>
                      TextButton(
                          onPressed: () {}, child: const Text('停止连接'))))));
      await tester.pumpAndSettle();
      await tester.enterText(
          find.byKey(const Key('repair-draft-field-0')), '  unfinished. ');
      await tester.pumpAndSettle();
      expect((await store.load('p', target()))!.fields[0], '  unfinished. ');
      expect(find.text('停止连接'), findsOneWidget);
      expect(tester.takeException(), isNull);
      final directory =
          Platform.environment['NETPILOT_REPAIR_DRAFT_VISUAL_DIR'];
      if (directory != null) {
        await tester.runAsync(() async {
          final boundary = tester.renderObject<RenderRepaintBoundary>(
              find.byKey(const Key('repair-draft-image')));
          final rendered = await boundary.toImage(pixelRatio: 1);
          try {
            final bytes =
                await rendered.toByteData(format: ui.ImageByteFormat.png);
            Directory(directory).createSync(recursive: true);
            File('$directory/repair-draft-$scale.png')
                .writeAsBytesSync(bytes!.buffer.asUint8List());
          } finally {
            rendered.dispose();
          }
        });
      }
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
}
