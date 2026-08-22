import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/rules/persistent_repair_draft_store.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/bridge/scoped_persistent_repair_validation.dart';
import 'package:netpilot/rules/local_drafts_page.dart';
import 'package:netpilot/rules/rule_draft_store.dart';
import 'rule_drafts_inbox_test.dart' show record;

class _CatalogHost implements DailyUseClientPort {
  final docs = <(String, String), RuleDraftDocumentView>{};
  final reads = <(String, String?)>[];
  final deletes = <(String, String, String)>[];
  var failCatalog = false, loseDeleteReply = false;
  int? catalogTimestamp;
  void put(RuleDraftRecord record) {
    docs[(record.profileId, record.ruleId)] = RuleDraftDocumentView(
        profileId: record.profileId,
        ruleId: record.ruleId,
        writeId: record.writeId,
        updatedAtMs: record.updatedAtMs,
        json: utf8.encode(jsonEncode(record.toJson())));
  }

  @override
  Future<List<RuleDraftMetadataView>> ruleDraftMetadata() async {
    if (failCatalog) throw StateError('unavailable');
    return docs.values
        .map((doc) => RuleDraftMetadataView(
            profileId: doc.profileId,
            ruleId: doc.ruleId,
            writeId: doc.writeId,
            updatedAtMs: catalogTimestamp ?? doc.updatedAtMs,
            contentSizeBytes: doc.json.length,
            contentSha256: 'sha256:${sha256.convert(doc.json)}'))
        .toList();
  }

  @override
  Future<List<RuleDraftDocumentView>> readRuleDrafts(String profileId,
      {String? ruleId}) async {
    reads.add((profileId, ruleId));
    return docs.values
        .where((d) =>
            d.profileId == profileId && (ruleId == null || d.ruleId == ruleId))
        .toList();
  }

  @override
  Future<void> deleteRuleDraft(
      String profile, String rule, String write) async {
    deletes.add((profile, rule, write));
    final current = docs[(profile, rule)];
    if (current == null) return;
    if (current.writeId != write) throw StateError('newer draft retained');
    docs.remove((profile, rule));
    if (loseDeleteReply) throw StateError('reply lost');
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => throw StateError(
      'Management must not apply or rewrite drafts: ${invocation.memberName}');
}

Widget _app(_CatalogHost host) => AppStringsScope(
    language: AppLanguage.en,
    onLanguageChanged: (_) {},
    child: MaterialApp(
        home: LocalDraftsPage(
            client: host,
            profiles: const [],
            connectionControlsBuilder: (_,
                    {required compact, required localOperationInProgress}) =>
                const SizedBox.shrink())));
Future<void> open(WidgetTester tester) async {
  await tester.tap(find.text('Original profile unavailable'));
  await tester.pumpAndSettle();
}

Future<void> discard(WidgetTester tester) async {
  await tester.ensureVisible(find.byKey(const Key('local-draft-discard')));
  await tester.tap(find.byKey(const Key('local-draft-discard')));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('unexpected timestamp cannot crash local catalog rendering',
      (tester) async {
    final host = _CatalogHost()..put(record('deleted-profile'));
    host.catalogTimestamp = 8640000000000001;
    await tester.pumpWidget(_app(host));
    await tester.pumpAndSettle();
    expect(find.textContaining('Time unavailable'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
  testWidgets('unknown draft format stays readable and explicitly discardable',
      (tester) async {
    final host = _CatalogHost();
    host.docs[('deleted-profile', 'unknown-rule')] = RuleDraftDocumentView(
        profileId: 'deleted-profile',
        ruleId: 'unknown-rule',
        writeId: 'unknown-write',
        updatedAtMs: 1000,
        json: utf8.encode('{"future_input":"keep me"}'));
    await tester.pumpWidget(_app(host));
    await tester.pumpAndSettle();
    await open(tester);
    expect(
        find.textContaining('This version cannot interpret'), findsOneWidget);
    await tester.ensureVisible(find.text('Complete saved content (read only)'));
    await tester.tap(find.text('Complete saved content (read only)'));
    await tester.pumpAndSettle();
    expect(find.text('{"future_input":"keep me"}'), findsOneWidget);
    await discard(tester);
    await tester.tap(find.widgetWithText(FilledButton, 'Discard draft'));
    await tester.pumpAndSettle();
    expect(host.deletes.single,
        ('deleted-profile', 'unknown-rule', 'unknown-write'));
    expect(host.docs, isEmpty);
  });

  testWidgets('readable rule fields retain fixed and ordered candidate paths',
      (tester) async {
    final base = record('deleted-profile');
    final host = _CatalogHost()
      ..put(RuleDraftRecord(
          baseline: base.baseline,
          input: RuleOverlayDraft(
              kind: 'DOMAIN',
              value: 'keep.example',
              name: 'Kept rule',
              enabled: false,
              strategy: 'sticky',
              cacheTtlSeconds: 600,
              fixedPath: PathRefView(type: 'direct', name: ''),
              candidatePaths: [
                PathRefView(type: 'proxy_group', name: 'Backup'),
                PathRefView(type: 'node', name: 'US')
              ]),
          writeId: base.writeId,
          updatedAtMs: base.updatedAtMs));
    await tester.pumpWidget(_app(host));
    await tester.pumpAndSettle();
    await open(tester);
    expect(find.text('Kept rule'), findsOneWidget);
    expect(find.text('Exact domain keep.example'), findsOneWidget);
    expect(find.text('Enabled: no'), findsOneWidget);
    expect(find.text('Fixed path: DIRECT'), findsOneWidget);
    expect(
        find.text('Candidate paths (in order):\nBackup\nUS'), findsOneWidget);
    await tester.ensureVisible(find.text('Cache duration: 600 seconds'));
    expect(find.text('Cache duration: 600 seconds'), findsOneWidget);
    expect(find.text('Strategy: Sticky'), findsOneWidget);
  });
  for (final scoped in [false, true]) {
    testWidgets(
        'repair content retains scope and path description scoped=$scoped',
        (tester) async {
      final recipe = pb.RuntimeScopedPersistentPathRecipe(
          schemaVersion: 1,
          kind: 'native_root',
          nestedBehavior: 'native',
          originalDirection: 'direct',
          selectedDirection: 'proxy',
          originalRoot: pb.RuntimeScopedPersistentRouteRole(
              sourceKind: 'builtin',
              name: 'DIRECT',
              kind: 'direct',
              semanticSha256: 'sha256:${'a' * 64}'),
          selectedRoot: pb.RuntimeScopedPersistentRouteRole(
              sourceKind: 'configured',
              name: 'Saved proxy',
              kind: 'select',
              semanticSha256: 'sha256:${'b' * 64}'));
      recipe.identitySha256 = scopedPersistentRecipeIdentity(recipe);
      final draft = PersistentRepairDraft(
          profileId: 'deleted-profile',
          configurationRevision: 'sha256:${'c' * 64}',
          target: pb.RuntimeTargetIdentity(
              kind: 'domain',
              value: 'repair.example',
              protocol: 'tcp',
              port: 443,
              family: 'any'),
          selectedPath: scoped
              ? null
              : reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT),
          scopedRecipe: scoped ? recipe : null,
          fields: ['one.example', 'example', '1.2.3.4/32', 'Provider'],
          customScope: true,
          writeId: 'rdw1:${'d' * 32}',
          updatedAtMs: 1000);
      final host = _CatalogHost();
      host.docs[(draft.profileId, draft.key)] = RuleDraftDocumentView(
          profileId: draft.profileId,
          ruleId: draft.key,
          writeId: draft.writeId,
          updatedAtMs: draft.updatedAtMs,
          json: utf8.encode(jsonEncode(draft.toJson())));
      await tester.pumpWidget(_app(host));
      await tester.pumpAndSettle();
      await open(tester);
      expect(find.text('TCP repair.example:443 (any)'), findsOneWidget);
      expect(
          find.text(
              scoped ? 'Selected path: Saved proxy' : 'Saved path: DIRECT'),
          findsOneWidget);
      expect(find.text('Custom scope: yes'), findsOneWidget);
      expect(find.text('Exact domains\none.example'), findsOneWidget);
      await tester.ensureVisible(find.text('Address provider names\nProvider'));
      expect(find.text('Address provider names\nProvider'), findsOneWidget);
    });
  }

  testWidgets('orphan can be read and copied without adopting current profile',
      (tester) async {
    final host = _CatalogHost()..put(record('deleted-profile'));
    final original = host.docs.values.single;
    final copies = <String>[];
    tester.binding.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'Clipboard.setData') {
        copies.add((call.arguments as Map)['text'] as String);
      }
      return null;
    });
    addTearDown(() => tester.binding.defaultBinaryMessenger
        .setMockMethodCallHandler(SystemChannels.platform, null));
    await tester.pumpWidget(_app(host));
    await tester.pumpAndSettle();
    expect(host.reads, isEmpty); // Catalog did not download bodies.
    await open(tester);
    expect(host.reads, [('deleted-profile', '')]);
    expect(find.text('Exact domain deleted-profile.example'), findsOneWidget);
    expect(find.text('Apply'), findsNothing);
    await tester.ensureVisible(find.byKey(const Key('local-draft-copy')));
    await tester.tap(find.byKey(const Key('local-draft-copy')));
    await tester.pumpAndSettle();
    expect(copies, [utf8.decode(original.json)]);
    expect(host.deletes, isEmpty);
    expect(host.docs.values.single, same(original));
  });
  testWidgets('cancel retains content and confirmed discard frees exact slot',
      (tester) async {
    final host = _CatalogHost()..put(record('deleted-profile'));
    await tester.pumpWidget(_app(host));
    await tester.pumpAndSettle();
    await open(tester);
    await discard(tester);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(host.deletes, isEmpty);
    await discard(tester);
    await tester.tap(find.widgetWithText(FilledButton, 'Discard draft'));
    await tester.pumpAndSettle();
    expect(host.deletes, [('deleted-profile', '', 'rule-write')]);
    expect(host.docs, isEmpty);
    expect(find.text('No unfinished drafts'), findsOneWidget);
  });
  testWidgets('newer write after confirmation opens is never discarded',
      (tester) async {
    final host = _CatalogHost()..put(record('deleted-profile'));
    await tester.pumpWidget(_app(host));
    await tester.pumpAndSettle();
    await open(tester);
    await discard(tester);
    final old = record('deleted-profile');
    host.put(RuleDraftRecord(
        baseline: old.baseline,
        input: old.input,
        writeId: 'new-write',
        updatedAtMs: 2000));
    await tester.tap(find.widgetWithText(FilledButton, 'Discard draft'));
    await tester.pumpAndSettle();
    expect(host.deletes.single.$3, 'rule-write');
    expect(host.docs.values.single.writeId, 'new-write');
    expect(
        find.textContaining('Discard could not be confirmed'), findsOneWidget);
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.text('1 drafts (capacity: 256)'), findsOneWidget);
  });
  testWidgets('lost discard response is resolved by refresh without replay',
      (tester) async {
    final host = _CatalogHost()..put(record('deleted-profile'));
    host.loseDeleteReply = true;
    await tester.pumpWidget(_app(host));
    await tester.pumpAndSettle();
    await open(tester);
    await discard(tester);
    await tester.tap(find.widgetWithText(FilledButton, 'Discard draft'));
    await tester.pumpAndSettle();
    expect(host.deletes, hasLength(1));
    expect(host.docs, isEmpty);
    expect(
        find.textContaining('Discard could not be confirmed'), findsOneWidget);
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.text('No unfinished drafts'), findsOneWidget);
    expect(host.deletes, hasLength(1));
  });
  testWidgets('changed slot between catalog and read offers no stale actions',
      (tester) async {
    final host = _CatalogHost()..put(record('deleted-profile'));
    await tester.pumpWidget(_app(host));
    await tester.pumpAndSettle();
    host.docs.clear();
    await open(tester);
    expect(find.textContaining('This draft changed or cannot be read'),
        findsOneWidget);
    expect(find.byKey(const Key('local-draft-copy')), findsNothing);
    expect(find.byKey(const Key('local-draft-discard')), findsNothing);
    expect(host.deletes, isEmpty);
  });
  testWidgets('catalog failure hides stale list and never claims empty',
      (tester) async {
    final host = _CatalogHost()..put(record('deleted-profile'));
    await tester.pumpWidget(_app(host));
    await tester.pumpAndSettle();
    host.failCatalog = true;
    await tester.tap(find.byTooltip('Refresh drafts'));
    await tester.pumpAndSettle();
    expect(find.text('Original profile unavailable'), findsNothing);
    expect(find.text('No unfinished drafts'), findsNothing);
    expect(find.textContaining('Local drafts could not be loaded'),
        findsOneWidget);
    expect(host.docs, hasLength(1));
    expect(host.deletes, isEmpty);
  });
}
