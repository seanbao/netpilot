import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_operation_pending_card.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/rules/persistent_repair_draft_store.dart';
import 'package:netpilot/rules/persistent_repairs_panel.dart';

import 'persistent_repair_draft_test.dart' show DraftHost, draft;
import 'scoped_persistent_repair_journey_test.dart'
    show CurrentScopedPersistentJourney, visible;
import 'support/product_test_fonts.dart';

// The journey consumes the original Execute bodies from this recorded run.
const _directCaptureFingerprint =
    'sha256:5adc43c712acef43c49f40aafd9265576b6b3fb1da39098a4113f4b8b1fb20fa';

(pb.RequestEnvelope, pb.ResponseEnvelope) directPair(String label) {
  final stem = 'test/fixtures/persistent_proxy_to_direct/$label';
  final request =
      pb.RequestEnvelope.fromBuffer(File('$stem.request.pb').readAsBytesSync());
  final response = pb.ResponseEnvelope.fromBuffer(
      File('$stem.response.pb').readAsBytesSync());
  expect(request.schemaFingerprint, _directCaptureFingerprint);
  expect(response.schemaFingerprint, request.schemaFingerprint);
  expect(response.requestId, request.requestId);
  expect(response.hasError(), isFalse);
  return (request, response);
}

void main() {
  setUpAll(loadProductTestFonts);
  testWidgets('review exposes the heading and match conditions separately',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(393, 780);
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final journey = CurrentScopedPersistentJourney(
        language: AppLanguage.zh,
        drafts: HostPersistentRepairDraftStore(DraftHost()));
    addTearDown(journey.operations.dispose);
    await journey.open(tester);
    await journey.review(tester);
    for (final label in ['审阅生效范围', '匹配以下任一域名', '并且匹配以下任一地址']) {
      await visible(tester, find.text(label));
      final node = tester.semantics.find(find.text(label));
      expect(node.label, label,
          reason: 'Each review detail must be readable independently.');
      expect(node.hasChildren, isFalse);
      if (label == '审阅生效范围') {
        expect(node.getSemanticsData().flagsCollection.isHeader, isTrue);
      }
    }
    expect(journey.sent, isFalse);
  });

  testWidgets(
      'proxy to DIRECT requires both consents, saves, shows use and revokes from Rules',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(393, 780);
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.view.resetPhysicalSize);
    final host = DraftHost();
    final drafts = HostPersistentRepairDraftStore(host);
    await drafts.save(draft(1), expectedWriteId: '');
    final originalDrafts = Map.of(host.records);
    final j = CurrentScopedPersistentJourney(
        language: AppLanguage.zh, drafts: drafts, loadPair: directPair);
    addTearDown(j.operations.dispose);
    final target =
        j.previewPair.$1.execute.previewRuntimePersistentRepair.scoped.target;
    final profile =
        j.previewPair.$1.execute.previewRuntimePersistentRepair.profileId;
    final id =
        j.applyPair.$2.execute.applyRuntimePersistentRepair.result.recordId;

    // These are the same saved-repairs panel and global pending card as Rules.
    // Read the captured use and removal at their recorded times.
    await j.open(tester,
        rules: (_) => Scaffold(
                body: Column(children: [
              TargetOperationPendingCard(
                  coordinator: j.operations, compact: true),
              Expanded(
                  child: ListView(children: [
                PersistentRepairsPanel(
                  client: j.reader,
                  operations: j.operations,
                  profileId: profile,
                  showPendingOperation: false,
                  nowMs: () =>
                      directPair(j.readStage).$2.completedUnixMs.toInt(),
                  connectionControlsBuilder: (_,
                          {required bool localOperationInProgress,
                          required bool compact}) =>
                      const SizedBox.shrink(),
                )
              ])),
            ])));
    Future<void> reviewControl(String key, {bool tap = true}) async {
      final finder = find.byKey(Key(key));
      await visible(tester, finder);
      if (tap) {
        await tester.tap(finder);
        await tester.pumpAndSettle();
      }
    }

    await reviewControl('persistent-required-permission');
    await reviewControl('persistent-preview', tap: false);
    expect(
        tester
            .widget<OutlinedButton>(find.byKey(const Key('persistent-preview')))
            .onPressed,
        isNull);
    await reviewControl('persistent-required-direction');
    await reviewControl('persistent-preview');
    expect(find.text('审阅生效范围').hitTestable(), findsOneWidget,
        reason:
            'Refreshing must reveal the scope the user is about to confirm.');
    expect(tester.semantics.find(find.text('审阅生效范围')).label, '审阅生效范围');
    await visible(tester, find.text('8.8.8.8/32'));
    expect(host.records, hasLength(2));
    await reviewControl('persistent-save', tap: false);
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('persistent-save')))
            .onPressed,
        isNull);
    await reviewControl('persistent-durable-ack');
    await reviewControl('persistent-save');
    expect(j.operations.pending!.isPersistentApply, isTrue);
    expect(j.operations.confirmedTerminal, isTrue);
    await reviewControl('persistent-done');
    expect(j.operations.pending, isNull);
    expect(host.records, originalDrafts);

    j.used = true;
    await tester.tap(find.text('Rules'));
    await tester.pumpAndSettle();
    await tester.tap(find.text(target.value));
    await tester.pumpAndSettle();
    final ruleDetail = find.text('保留原规则，仅调整新连接的路径。');
    await tester.ensureVisible(ruleDetail);
    expect(tester.semantics.find(ruleDetail).label, '保留原规则，仅调整新连接的路径。');
    expect(find.textContaining('1 次连接使用'), findsOneWidget);
    expect(find.textContaining('· DIRECT · stream_complete'), findsOneWidget);
    final remove = find.byKey(ValueKey('persistent-revoke-$id'));
    await tester.ensureVisible(remove);
    await tester.tap(remove);
    await tester.pumpAndSettle();
    expect(find.text('撤销这条长期修复？'), findsOneWidget);
    expect(j.revoked, isFalse);
    await tester.tap(find.byKey(const Key('persistent-confirm-revoke')));
    await tester.pumpAndSettle();
    expect(j.operations.pending!.isPersistentRevoke, isTrue);
    expect(j.operations.confirmedTerminal, isTrue);
    expect(find.text('长期修复已撤销'), findsOneWidget);
    expect(remove, findsNothing);
    await tester.tap(find.byKey(const Key('pending-target-operation')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('pending-target-dismiss')));
    await tester.pumpAndSettle();
    expect(j.operations.pending, isNull);
    expect(j.store.creates, 2);
    expect(j.store.deletes, 2);
    expect(host.records, originalDrafts);
    expect(j.requests.where((r) => r.hasPreviewRuntimePersistentRepair()),
        hasLength(1));
    expect(j.requests.where((r) => r.hasApplyRuntimePersistentRepair()),
        hasLength(1));
    expect(j.requests.where((r) => r.hasRevokeRuntimePersistentRepair()),
        hasLength(1));
  });
}
