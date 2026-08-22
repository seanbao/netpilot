import 'dart:io';
import 'dart:ui' as ui;
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_operation_outcome.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/design/connection_controls.dart';
import 'control_v1_persistent_repair_mutations_test.dart' as wire;
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/control_v1_persistent_repair_contract.dart';
import 'package:netpilot/bridge/control_v1_persistent_repair_mutations.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/persistent_repair_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'persistent_repair_journey_test.dart' show Journey, tapVisible;
import 'support/product_test_fonts.dart';

void main() {
  setUpAll(loadProductTestFonts);
  test(
      'actual native toggle pairs preserve command result and recovery identity',
      () {
    const directory =
        'android/app/src/test/resources/persistent_repair_toggle_core_current';
    final review = pb.ResponseEnvelope.fromBuffer(
            File('$directory/02.response.pb').readAsBytesSync())
        .execute
        .previewRuntimePersistentRepair
        .scoped;
    var toggles = 0;
    for (var index = 1; index <= 27; index++) {
      final stem = '$directory/${index.toString().padLeft(2, '0')}';
      final request = pb.RequestEnvelope.fromBuffer(
          File('$stem.request.pb').readAsBytesSync());
      final response = pb.ResponseEnvelope.fromBuffer(
          File('$stem.response.pb').readAsBytesSync());
      expect(response.hasError(), isFalse);
      if (request.execute.hasSetRuntimePersistentRepairEnabled()) {
        toggles++;
        final prepared = PreparedPersistentRepairMutation(
            request.execute, NetPilotMutationHandle(request.mutationRef));
        validatePersistentRepairMutationResponse(
            request.execute, response.execute);
        final pending = PendingTargetOperationView.persistentRepair(
            command: prepared, scoped: review);
        expect(pending.isPersistentToggle, isTrue);
        expect(pending.persistentCommand.command, request.execute);
        final loaded = PendingTargetOperationView(
            pb.TargetOperationIntent.fromBuffer(pending.facts.writeToBuffer()));
        expect(loaded.contentSha256, pending.contentSha256);
        final wrong = response.execute.deepCopy();
        wrong.setRuntimePersistentRepairEnabled.result.state =
            request.execute.setRuntimePersistentRepairEnabled.enabled
                ? pb.RuntimePersistentRepairState
                    .RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED
                : persistentEnabled;
        expect(
            () => validatePersistentRepairMutationResponse(
                request.execute, wrong),
            throwsException);
      } else if (request.execute.hasReadRuntimePersistentRepairs()) {
        PersistentRepairsView(
            request.execute.readRuntimePersistentRepairs.profileId,
            response.execute.readRuntimePersistentRepairs);
      } else if (request.execute.hasQueryMutation()) {
        validatePersistentRepairQuery(response.execute.queryMutation);
      }
    }
    expect(toggles, 4); // Two commands and their identical journal retries.
  });

  for (final enabled in [false, true]) {
    test('lost toggle reply recovers exact query only: enabled=$enabled',
        () async {
      final j = Journey();
      addTearDown(j.dispose);
      await j.initialize();
      j.host.dropResponses = true;
      final command = pb.ExecuteRequest(
          setRuntimePersistentRepairEnabled:
              pb.SetRuntimePersistentRepairEnabledRequest(
                  profileId: 'p',
                  recordId: 'prr1:${'a' * 32}',
                  expectedRecordRevision: Int64(2),
                  expectedRecordSha256: wire.h(),
                  expectedCollectionRevision: wire.h(),
                  expectedConfigurationRevision: wire.h(),
                  enabled: enabled));
      await expectLater(
          j.operations.changePersistentRepair(command,
              reviewed: j.reader.reviewed(),
              profileDisplayName: 'p',
              canSendReviewed: () => true),
          throwsA(isA<NetPilotMutationPendingException>()));
      final pending = j.operations.pending!;
      final sent = j.host.commands.length;
      final recovered = TargetOperationCoordinator(
          store: j.store,
          clearClient: null,
          verificationClient: null,
          persistentClient: j.host.client().persistentRepairMutations);
      addTearDown(recovered.dispose);
      await recovered.refresh();
      await recovered.refresh();
      expect(recovered.pending!.contentSha256, pending.contentSha256);
      expect(recovered.pending!.persistentCommand.command, command);
      expect(recovered.confirmedTerminal, isTrue);
      expect(
          TargetOperationOutcome.from(recovered),
          enabled
              ? TargetOperationOutcome.persistentResumed
              : TargetOperationOutcome.persistentPaused);
      expect(
          j.host.commands.skip(sent).every((v) => v.execute.hasQueryMutation()),
          isTrue);
    });
  }
  for (final scale in [1.0, 2.0]) {
    testWidgets(
        'disable and resume retain exact recovery and Stop at scale $scale',
        (tester) async {
      await tester.binding.setSurfaceSize(const Size(390, 844));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final j = Journey(realisticControls: true);
      addTearDown(j.dispose);
      // An older saved review still needs a fresh observation for each toggle.
      j.reader.savedRecordAtMs -= const Duration(seconds: 6).inMilliseconds;
      await j.initialize();
      await tester.pumpWidget(j.app(panel: true, scale: scale));
      await tester.pumpAndSettle();
      await tapVisible(tester, find.byType(ExpansionTile));
      expect(
          tester
              .widget<OutlinedButton>(
                  find.widgetWithText(OutlinedButton, '停用修复'))
              .onPressed,
          isNotNull);
      await tapVisible(tester, find.text('停用修复'));
      expect(find.text('停用这条长期修复？'), findsOneWidget);
      expect(find.byType(ConnectionControlBar), findsOneWidget);
      await tapVisible(
          tester, find.byKey(const Key('persistent-confirm-toggle')));
      expect(j.operations.pending!.isPersistentToggle, isTrue);
      expect(
          j.operations.pending!.facts.persistentRepairEnabled.command.enabled,
          isFalse);
      expect(TargetOperationOutcome.from(j.operations),
          TargetOperationOutcome.persistentPaused);
      await tapVisible(tester, find.text('查看'));
      await tapVisible(tester, find.text('完成'));
      expect(j.operations.pending, isNull);
      j.host.resultRevision = Int64(4);
      expect(
          tester
              .widget<OutlinedButton>(
                  find.widgetWithText(OutlinedButton, '启用修复'))
              .onPressed,
          isNotNull);
      await tapVisible(tester, find.text('启用修复'));
      expect(find.text('启用这条长期修复？'), findsOneWidget);
      expect(find.byType(ConnectionControlBar), findsOneWidget);
      final directory =
          Platform.environment['NETPILOT_REPAIR_TOGGLE_VISUAL_DIR'];
      if (directory != null) {
        await tester.runAsync(() async {
          final boundary = tester.renderObject<RenderRepaintBoundary>(
              find.byKey(const Key('persistent-journey-image')));
          final image = await boundary.toImage();
          try {
            final data = await image.toByteData(format: ui.ImageByteFormat.png);
            Directory(directory).createSync(recursive: true);
            File('$directory/repair-resume-$scale.png')
                .writeAsBytesSync(data!.buffer.asUint8List());
          } finally {
            image.dispose();
          }
        });
      }
      await tapVisible(
          tester, find.byKey(const Key('persistent-confirm-toggle')));
      expect(
          j.operations.pending!.facts.persistentRepairEnabled.command.enabled,
          isTrue);
      expect(
          j.operations.pending!.facts.persistentRepairEnabled.command
              .expectedRecordRevision,
          Int64(3));
      expect(TargetOperationOutcome.from(j.operations),
          TargetOperationOutcome.persistentResumed);
      expect(j.host.commands.where((v) => v.hasMutationRef()), hasLength(2));
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets('cancel and background cannot enable a reviewed old record',
      (tester) async {
    final j = Journey();
    addTearDown(j.dispose);
    await j.initialize();
    await tester.pumpWidget(j.app(panel: true));
    await tester.pumpAndSettle();
    await tapVisible(tester, find.byType(ExpansionTile));
    await tapVisible(tester, find.text('停用修复'));
    await tapVisible(tester, find.text('保留'));
    expect(j.host.commands.where((v) => v.hasMutationRef()), isEmpty);
    await tapVisible(tester, find.text('停用修复'));
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    await tester.pump();
    await tapVisible(
        tester, find.byKey(const Key('persistent-confirm-toggle')));
    expect(j.operations.pending, isNull);
    expect(j.host.commands.where((v) => v.hasMutationRef()), isEmpty);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpWidget(const SizedBox.shrink());
  });
}
