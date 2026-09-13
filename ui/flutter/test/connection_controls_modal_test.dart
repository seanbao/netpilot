import 'target_transfer_control_test.dart' as trial;
import 'target_transfer_control_page_test.dart' as trial_page;
import 'support/enhancement_cache_fixtures.dart' as learning;
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/enhancement_target_cache_page.dart';
import 'dart:async';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/config/config_widgets.dart';
import 'package:netpilot/design/connection_controls.dart';
import 'package:netpilot/diagnostics/diagnostic_export_policy.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/home_connection_controls.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_dialogs.dart';
import 'package:netpilot/home/home_page_presenter.dart';
import 'package:netpilot/home/app_settings_sheet.dart';
import 'package:netpilot/home/current_status_explanation_sheet.dart';
import 'package:netpilot/home/home_status_explanation.dart';
import 'package:netpilot/help/netpilot_help_center.dart';
import 'package:netpilot/profile/profile_import_coordinator.dart';
import 'package:netpilot/profile/profile_import_state.dart';
import 'package:netpilot/profile/profile_source_sheet.dart';
import 'package:netpilot/rules/rule_draft_store.dart';
import 'package:netpilot/rules/rule_overlay_dialog.dart';
import 'package:netpilot/rules/persistent_repair_draft_store.dart';
import 'package:netpilot/rules/persistent_repair_drafts_card.dart';
import 'package:netpilot/activity/persistent_repair_review_page.dart';

import 'support/control_v1_test_support.dart';
import 'support/product_test_fonts.dart';
import 'support/target_evidence_fixtures.dart';
import 'persistent_repair_journey_test.dart' as repair;

void main() {
  for (final topic in [NetPilotHelpTopic.routing, NetPilotHelpTopic.glossary]) {
    testWidgets('Help opens and focuses the requested ${topic.name} topic',
        (tester) async {
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      const t = AppStrings(AppLanguage.en);
      await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.en,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: Builder(
                      builder: (context) => TextButton(
                            child: const Text('Open help'),
                            onPressed: () => showNetPilotHelpCenter(context,
                                initialTopic: topic),
                          ))))));
      await tester.tap(find.text('Open help'));
      await tester.pumpAndSettle();
      final heading = find.text(topic == NetPilotHelpTopic.routing
          ? t.helpRoutingAndYaml
          : t.helpGlossary);
      expect(heading.hitTestable(), findsOneWidget);
      expect(Focus.of(tester.element(heading)).hasPrimaryFocus, isTrue);
      expect(
          find.text(topic == NetPilotHelpTopic.routing
              ? t.helpRoutingYaml
              : t.helpGlossaryYaml),
          findsOneWidget);
    });
  }

  setUpAll(() async {
    if (_visualReviewDirectory != null) await loadProductTestFonts();
    LicenseRegistry.addLicense(() async* {
      yield const LicenseEntryWithLineBreaks(
          ['Connection control test package'], 'Test license text.');
    });
  });

  testWidgets('short import preview keeps both decisions visible',
      (tester) async {
    _phone(tester);
    tester.view.physicalSize = const Size(850, 360);
    final harness = await _Harness.running(AppLanguage.en);
    addTearDown(harness.dispose);
    await tester.pumpWidget(harness.app((context) async {
      await HomeDialogs(context, connectionControlsBuilder: harness.controls)
          .confirmProfileImport(harness.preview);
    }));
    await _open(tester);

    final cancel = find
        .bySemanticsIdentifier(importProfilePreviewCancelSemanticsIdentifier);
    final confirm = find
        .bySemanticsIdentifier(importProfilePreviewConfirmSemanticsIdentifier);
    expect(cancel.hitTestable(), findsOneWidget);
    expect(confirm.hitTestable(), findsOneWidget);
    expect(_stop.hitTestable(), findsOneWidget);

    await tester.tap(cancel);
    await _frame(tester);
    expect(find.byType(ImportProfilePreviewDialog), findsNothing);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('custom policy page follows Stop and rejects a replaced profile',
      (tester) async {
    _phone(tester);
    final harness = await _Harness.running(AppLanguage.en);
    addTearDown(harness.dispose);
    final original = harness.controller.state.workspace.profile!;
    await tester.pumpWidget(harness.app((context) async {
      final presenter = HomePagePresenter(
        controller: harness.controller,
        dialogs:
            HomeDialogs(context, connectionControlsBuilder: harness.controls),
      );
      await Navigator.of(context).push<void>(MaterialPageRoute(
        builder: (context) => ListenableBuilder(
          listenable: harness.controller,
          builder: (context, _) => presenter.build(context,
              customPolicyOwner: (original.id, original.contentSha256)),
        ),
      ));
    }));
    await _open(tester);
    expect(find.byKey(const Key('routing-custom-page')), findsOneWidget);
    expect(find.byType(SwitchListTile), findsWidgets);
    await _tapStop(tester, harness);
    await harness.controller.syncTunnelStatus(ensureFreshAfterActive: true);
    await _frame(tester);
    expect(_stop.hitTestable(), findsNothing);
    final bridge = testNetPilotBridge(controlV1Client: harness.client);
    await bridge.saveProfile('# replacement owner\n$sampleConfig',
        sourceName: 'replacement.yaml');
    final catalog = await bridge.listProfiles();
    final replacement = catalog.profiles.firstWhere((p) => p.id != original.id);
    await harness.controller.selectProfile(replacement);
    await _frame(tester);
    expect(harness.controller.state.workspace.profile!.id, replacement.id);
    expect(
        find.text(
            'The current configuration changed. Go back and reopen settings.'),
        findsOneWidget);
    expect(find.byType(SwitchListTile), findsNothing);
    expect(harness.client.stopCalls, 1);
    await tester.binding.handlePopRoute();
    await _frame(tester);
    expect(find.byKey(const Key('routing-custom-page')), findsNothing);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'only the foreground route exposes controls and returning keeps live state',
      (tester) async {
    _phone(tester);
    final semantics = tester.ensureSemantics();
    try {
      final harness = await _Harness.running(AppLanguage.en);
      addTearDown(harness.dispose);
      await tester.pumpWidget(harness.app((context) async {
        await HomeDialogs(context, connectionControlsBuilder: harness.controls)
            .requestProfileName(harness.catalog.profiles.single);
      }));
      final position = tester.getRect(find.text('Open modal'));
      await _open(tester);
      expect(tester.getRect(find.text('Open modal')), position,
          reason: 'Covering the page must not move its content');
      final labels = <String>[];
      bool collect(SemanticsNode node) {
        if (node.label.isNotEmpty) labels.add(node.label);
        node.visitChildren(collect);
        return true;
      }

      collect(tester
          .renderObject(find.byType(Scaffold).first)
          .owner!
          .semanticsOwner!
          .rootSemanticsNode!);
      expect(
          labels.where((label) => label.contains('Disconnect')), hasLength(1),
          reason: 'The modal owns the only exposed connection action');
      await _tapStop(tester, harness);
      await harness.controller.syncTunnelStatus(ensureFreshAfterActive: true);
      await _frame(tester);
      final stoppedPosition = tester.getRect(find.text('Open modal'));
      await tester.tap(find.widgetWithText(TextButton, 'Cancel'));
      await _frame(tester);
      expect(find.byType(AlertDialog), findsNothing);
      expect(_stop.hitTestable(), findsNothing,
          reason: 'Returning cannot restore the earlier running snapshot');
      expect(harness.client.stopCalls, 1);
      expect(tester.getRect(find.text('Open modal')), stoppedPosition);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    } finally {
      semantics.dispose();
    }
  });

  for (final language in AppLanguage.values) {
    for (final kind in ['delete draft', 'leave editor', 'leave review']) {
      testWidgets(
          'repair $kind confirmation retains live Stop ${language.name}',
          (tester) async {
        _phone(tester);
        final harness = await _Harness.running(language);
        addTearDown(harness.dispose);
        final journey = repair.Journey();
        addTearDown(journey.dispose);
        await journey.initialize();
        final original = PersistentRepairDraft(
          profileId: 'p',
          configurationRevision: 'sha256:${'a' * 64}',
          target: journey.reader.observation.target,
          selectedPath: journey.reader.request().selectedPath,
          fields: const ['download.example', '', '', ''],
          customScope: true,
          writeId: 'rdw1:${'b' * 32}',
          updatedAtMs: 1000,
        );
        final store = _RepairDraftStore(original)
          ..failLoad = kind == 'leave review';
        var completed = false;
        var changes = 0;
        await tester.pumpWidget(harness.app((context) async {
          await Navigator.of(context).push<void>(MaterialPageRoute(
            builder: (_) => kind == 'leave review'
                ? PersistentRepairReviewPage(
                    draftStore: store,
                    client: journey.reader,
                    operations: journey.operations,
                    profile: targetFixtureProfile('p'),
                    configurationRevision: original.configurationRevision,
                    observation: journey.reader.observation,
                    comparisonIdentity: original.configurationRevision,
                    selectedPath: original.selectedPath,
                    isCurrentOwner: () => true,
                    connectionControlsBuilder: harness.controls,
                    onChanged: (_) => changes++,
                  )
                : PersistentRepairDraftEditorPage(
                    store: store,
                    draft: original,
                    connectionControlsBuilder: harness.controls,
                  ),
          ));
          completed = true;
        }));
        await _open(tester);
        if (kind == 'leave editor') {
          store.failWrite = true;
          final field = find.byKey(const Key('repair-draft-field-0'));
          await _reveal(tester, field);
          await tester.enterText(field, 'retained-unsaved.example');
          await _frame(tester);
          expect(store.writes, 1);
        }
        final action = find.text(kind == 'delete draft'
            ? language == AppLanguage.zh
                ? '删除草稿'
                : 'Delete draft'
            : language == AppLanguage.zh
                ? '退出，保留已保存草稿'
                : 'Leave with saved draft');
        if (action.evaluate().isEmpty) {
          await tester.scrollUntilVisible(action, 180,
              scrollable: find
                  .descendant(
                      of: find.byType(PersistentRepairDraftEditorPage),
                      matching: find.byType(Scrollable))
                  .first);
          await _frame(tester);
        }
        await _reveal(tester, action);
        await tester.tap(action.hitTestable());
        await _frame(tester);
        expect(find.byType(AlertDialog), findsOneWidget);
        final writesBeforeStop = store.writes;
        await _tapStop(tester, harness);
        await harness.controller.syncTunnelStatus(ensureFreshAfterActive: true);
        await _frame(tester);
        expect(find.byType(AlertDialog), findsOneWidget);
        expect(completed, isFalse);
        expect(store.value, same(original));
        expect(store.removes, 0);
        expect(store.writes, writesBeforeStop);
        expect(changes, 0);
        expect(journey.host.commands.where((value) => value.hasMutationRef()),
            isEmpty);
        expect(_stop.hitTestable(), findsNothing);
        final cancel = find.widgetWithText(
            TextButton,
            kind == 'delete draft'
                ? AppStrings(language).cancel
                : language == AppLanguage.zh
                    ? '继续编辑'
                    : 'Keep editing');
        await _reveal(tester, cancel);
        await tester.tap(cancel.hitTestable());
        await _frame(tester);
        expect(find.byType(AlertDialog), findsNothing);
        expect(completed, isFalse);
        expect(store.value, same(original));
        expect(store.removes, 0);
        expect(store.writes, writesBeforeStop);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
      });
    }

    for (final kind in [
      'settings',
      'quick settings guide',
      'help',
      'sources',
      'status'
    ]) {
      testWidgets(
          '$kind sheet retains live Stop without completing its task ${language.name}',
          (tester) async {
        _phone(tester);
        final harness = await _Harness.running(language);
        addTearDown(harness.dispose);
        var completed = false;
        var taskActions = 0;
        await tester.pumpWidget(harness.app((context) async {
          switch (kind) {
            case 'settings':
              await showNetPilotSettingsSheet(context);
            case 'quick settings guide':
              await showNetPilotSettingsSheet(context,
                  openQuickSettingsGuide: true,
                  onQuickSettingsAcknowledged: () async {
                taskActions++;
              });
            case 'help':
              await showNetPilotHelpCenter(context);
            case 'sources':
              await showProfileSourceSheet(context,
                  fileSemanticsIdentifier: 'test.source.file',
                  profileMutationBlocked: true,
                  onPickFile: () => taskActions++,
                  onImportSubscription: () => taskActions++,
                  onRestoreBackup: () => taskActions++);
            case 'status':
              await showCurrentStatusExplanation(context,
                  changes: harness.controller,
                  readExplanation: () {
                    final state = harness.controller.state;
                    return homeStatusExplanation(
                        t: AppStrings(language),
                        profile: state.profile,
                        profileAuthorityUnavailable: false,
                        runtimeConfig: state.runtimeConfig,
                        tunnelStatus: state.tunnelStatus,
                        smartRouting: state.smartRouting);
                  },
                  onImport: () => taskActions++,
                  onOpenProfileDraft: () => taskActions++,
                  onStart: () => taskActions++,
                  onOpenDiagnostics: () => taskActions++);
          }
          completed = true;
        }));
        await _open(tester);
        expect(tester.takeException(), isNull);
        if (kind == 'sources') {
          final file = find.descendant(
              of: find.bySemanticsIdentifier('test.source.file'),
              matching: find.byType(ListTile));
          for (final option in [
            file,
            find.byKey(const Key('config-source-import-subscription')),
            find.byKey(const Key('config-source-backup')),
          ]) {
            expect(tester.widget<ListTile>(option).onTap, isNull);
          }
          expect(
              find.text(language == AppLanguage.zh
                  ? '断开 VPN 后可添加配置。'
                  : 'Disconnect the VPN to add a profile.'),
              findsOneWidget);
        }
        await _exportModalPreview(
            tester, 'modal-$kind-${language.name}-360x640');
        final position = tester.getRect(_stop.hitTestable());
        if (kind != 'sources') {
          await tester.drag(
              find.byType(Scrollable).last, const Offset(0, -260));
          await _frame(tester);
          expect(tester.getRect(_stop.hitTestable()), position,
              reason: 'Reading the sheet must leave its escape action fixed');
        }
        await _tapStop(tester, harness);
        expect(completed, isFalse);
        expect(taskActions, 0);
        await harness.controller.syncTunnelStatus(ensureFreshAfterActive: true);
        await _frame(tester);
        expect(_stop.hitTestable(), findsNothing);
        await tester.binding.handlePopRoute();
        await _frame(tester);
        expect(completed, isTrue);
        expect(taskActions, 0);
        expect(harness.client.stopCalls, 1);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
      });
    }

    testWidgets(
        'Quick Settings guide acknowledges only its explicit action ${language.name}',
        (tester) async {
      _phone(tester);
      final harness = await _Harness.running(language);
      addTearDown(harness.dispose);
      var acknowledgements = 0;
      var completed = false;
      await tester.pumpWidget(harness.app((context) async {
        await showNetPilotSettingsSheet(context, openQuickSettingsGuide: true,
            onQuickSettingsAcknowledged: () async {
          acknowledgements++;
        });
        completed = true;
      }));
      await _open(tester);
      expect(find.text(AppStrings(language).quickSettingsSettingsSteps),
          findsOneWidget);
      expect(acknowledgements, 0);
      final acknowledge =
          find.byKey(const Key('quick-settings-guide-acknowledge'));
      await _reveal(tester, acknowledge);
      await tester.tap(acknowledge.hitTestable());
      await _frame(tester);
      expect(completed, isTrue);
      expect(acknowledgements, 1);
      expect(find.byType(AppSettingsSheet), findsNothing);
      expect(harness.client.stopCalls, 0);
      await _tapStop(tester, harness);
      expect(acknowledgements, 1);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });

    testWidgets('licenses keep Stop and return to settings ${language.name}',
        (tester) async {
      _phone(tester);
      final harness = await _Harness.running(language);
      addTearDown(harness.dispose);
      await tester.pumpWidget(harness.app(showNetPilotSettingsSheet));
      await _open(tester);
      final licenses =
          find.bySemanticsIdentifier(appSettingsLicensesSemanticsIdentifier);
      await _reveal(tester, licenses);
      await tester.tap(licenses.hitTestable());
      await _frame(tester);
      expect(find.byType(LicensePage), findsOneWidget);
      final package = find.text('Connection control test package');
      await _reveal(tester, package);
      await tester.tap(package.hitTestable());
      await _frame(tester);
      expect(find.text('Test license text.'), findsOneWidget);
      await _exportModalPreview(
          tester, 'modal-license-detail-${language.name}-360x640');
      await _tapStop(tester, harness);
      await harness.controller.syncTunnelStatus(ensureFreshAfterActive: true);
      await _frame(tester);
      expect(_stop.hitTestable(), findsNothing);
      await tester.binding.handlePopRoute();
      await _frame(tester);
      expect(find.byType(LicensePage), findsOneWidget,
          reason: 'Back from a license returns to its package list');
      expect(_stop.hitTestable(), findsNothing);
      await tester.binding.handlePopRoute();
      await _frame(tester);
      expect(find.byType(LicensePage), findsNothing);
      expect(find.byType(AppSettingsSheet), findsOneWidget);
      expect(_stop.hitTestable(), findsNothing);
      expect(harness.client.stopCalls, 1);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });

    testWidgets(
        'Stop leaves a blocked rule draft write and its owner intact ${language.name}',
        (tester) async {
      _phone(tester);
      final harness = await _Harness.running(language);
      addTearDown(harness.dispose);
      final store = _DraftStore()..blockedWrite = Completer<void>();
      addTearDown(store.release);
      final baseline = _baseline(harness.controller, 'original-revision');
      final session = RuleDraftSession(
        store: store,
        currentBaseline: () => baseline,
        baseline: baseline,
        ruleId: '',
      );
      var dialogCompleted = false;
      RuleOverlayDraft? submitted;
      await tester.pumpWidget(harness.app(
        (context) async {
          submitted = await showRuleOverlayDraftDialog(
            context: context,
            draft: _draft,
            availablePaths: _paths,
            draftSession: session,
            isCurrent: () => session.isCurrent,
            connectionControlsBuilder: harness.controls,
          );
          dialogCompleted = true;
        },
      ));
      await _open(tester);
      await tester.enterText(find.byType(TextField).first, 'retained.example');
      await _frame(tester);
      expect(store.writes, hasLength(1));
      final originalWrite = store.writes.single;
      expect(session.lastSaved, isNull);

      await tester.binding.handlePopRoute();
      await _frame(tester);
      expect(find.byType(RuleOverlayDialog), findsOneWidget);
      expect(dialogCompleted, isFalse);
      expect(store.blockedWrite!.isCompleted, isFalse);

      await _tapStop(tester, harness);
      expect(find.byType(RuleOverlayDialog), findsOneWidget);
      expect(dialogCompleted, isFalse);
      expect(submitted, isNull);
      expect(store.blockedWrite!.isCompleted, isFalse);
      expect(store.writes, hasLength(1),
          reason: 'Stop must not replay the queued draft write');
      expect(store.writes.single, same(originalWrite));
      expect(store.removes, isEmpty);
      expect(session.reviewedBaseline, same(baseline));
      expect(session.lastSaved, isNull);

      store.release();
      // The editor is a page route now. Let its reverse transition finish
      // after the pending local write and route result have completed.
      await tester.pumpAndSettle();
      expect(dialogCompleted, isTrue);
      expect(submitted, isNull,
          reason: 'Back keeps the draft without applying it');
      expect(find.byType(RuleOverlayDialog), findsNothing);
      expect(store.records.single.input.value, 'retained.example');
      expect(store.records.single.baseline, same(baseline));
      expect(session.lastSaved, same(store.records.single));
      expect(store.removes, isEmpty);
      expect(harness.client.stopCalls, 1);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });

    for (final kind in ['import', 'rename', 'diagnostic']) {
      testWidgets(
          '$kind modal keeps live Stop visible at 2x with keyboard ${language.name}',
          (tester) async {
        _phone(tester, keyboard: true);
        final harness = await _Harness.running(language);
        addTearDown(harness.dispose);
        var dialogCompleted = false;
        Object? decision;
        await tester.pumpWidget(harness.app(
          (context) async {
            final dialogs = HomeDialogs(context,
                connectionControlsBuilder: harness.controls);
            switch (kind) {
              case 'import':
                decision = await dialogs.confirmProfileImport(harness.preview);
              case 'rename':
                decision = await dialogs
                    .requestProfileName(harness.catalog.profiles.single);
              case 'diagnostic':
                decision = await dialogs.chooseDiagnosticExportEvidenceLevel();
            }
            dialogCompleted = true;
          },
          scale: 2,
        ));
        await _open(tester);
        expect(tester.takeException(), isNull);
        final stopBeforeScroll = tester.getRect(_stop.hitTestable());
        final t = AppStrings(language);
        if (kind != 'diagnostic') {
          final field = find.byType(TextField).first;
          await _reveal(tester, field);
          await tester.tap(field.hitTestable());
          await tester.enterText(field, 'Retained title');
          await _frame(tester);
          final confirm = kind == 'import'
              ? find.bySemanticsIdentifier(
                  importProfilePreviewConfirmSemanticsIdentifier)
              : find.widgetWithText(FilledButton, t.renameProfile);
          await _reveal(tester, confirm);
          expect(find.text('Retained title'), findsOneWidget);
        } else {
          await _reveal(tester, find.text(t.diagnosticExportFullEvidence));
        }
        expect(tester.getRect(_stop.hitTestable()), stopBeforeScroll,
            reason: 'Scrolling a modal and its actions must not move Stop');
        await _tapStop(tester, harness, keyboard: true);
        expect(find.byType(AlertDialog), findsOneWidget);
        expect(dialogCompleted, isFalse,
            reason: 'Stop cannot accept or dismiss the unrelated dialog');
        await harness.controller.syncTunnelStatus(ensureFreshAfterActive: true);
        await _frame(tester);
        expect(harness.controller.state.tunnelStatus.lifecycle.state,
            TunnelLifecycleStateView.stopped);
        expect(_stop.hitTestable(), findsNothing,
            reason: 'The modal must follow authoritative Host state updates');
        expect(harness.client.stopCalls, 1);
        final finalAction = kind == 'diagnostic'
            ? find.text(t.diagnosticExportFullEvidence)
            : find.widgetWithText(TextButton, t.cancel);
        await _reveal(tester, finalAction);
        await tester.tap(finalAction.hitTestable());
        await _frame(tester);
        expect(dialogCompleted, isTrue);
        expect(
            decision,
            kind == 'diagnostic'
                ? DiagnosticExportEvidenceLevel.fullConnectionEvidence
                : isNull);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
      });
    }

    testWidgets(
        'nested rule revision review keeps Stop without accepting the review ${language.name}',
        (tester) async {
      _phone(tester, keyboard: true);
      final harness = await _Harness.running(language);
      addTearDown(harness.dispose);
      final store = _DraftStore();
      final baseline = _baseline(harness.controller, 'original-revision');
      var current = baseline;
      final session = RuleDraftSession(
        store: store,
        currentBaseline: () => current,
        baseline: baseline,
        ruleId: '',
      );
      var dialogCompleted = false;
      await tester.pumpWidget(harness.app(
        (context) async {
          await showRuleOverlayDraftDialog(
            context: context,
            draft: _draft,
            availablePaths: _paths,
            draftSession: session,
            isCurrent: () => session.isCurrent,
            connectionControlsBuilder: harness.controls,
          );
          dialogCompleted = true;
        },
        scale: 2,
      ));
      await _open(tester);
      current = _baseline(harness.controller, 'new-revision');
      final t = AppStrings(language);
      final stopBeforeScroll = tester.getRect(_stop.hitTestable());
      final add = find.widgetWithText(FilledButton, t.addRule);
      await _reveal(tester, add);
      expect(tester.getRect(_stop.hitTestable()), stopBeforeScroll);
      await tester.tap(add.hitTestable());
      await _frame(tester);
      final review = find.widgetWithText(FilledButton, t.ruleDraftReview);
      await tester.ensureVisible(review);
      await _frame(tester);
      expect(review.hitTestable(), findsOneWidget);
      await tester.tap(review.hitTestable());
      await _frame(tester);
      expect(find.byType(AlertDialog), findsOneWidget);
      expect(find.byType(RuleOverlayDialog), findsOneWidget);
      expect(tester.takeException(), isNull);

      final nestedStopBeforeScroll = tester.getRect(_stop.hitTestable());
      final reviewCancel = find.widgetWithText(TextButton, t.cancel);
      await _reveal(tester, reviewCancel);
      expect(tester.getRect(_stop.hitTestable()), nestedStopBeforeScroll,
          reason: 'The nested review has its own fixed connection action');

      await _tapStop(tester, harness, keyboard: true);
      expect(session.reviewedBaseline, same(baseline));
      expect(store.writes, isEmpty);
      expect(store.removes, isEmpty);
      expect(dialogCompleted, isFalse);
      expect(find.byType(AlertDialog), findsOneWidget);
      expect(find.byType(RuleOverlayDialog), findsOneWidget);
      await tester.tap(reviewCancel.hitTestable());
      await _frame(tester);
      expect(find.byType(AlertDialog), findsNothing);
      expect(find.byType(RuleOverlayDialog), findsOneWidget);
      expect(session.reviewedBaseline, same(baseline));
      final close = find.byTooltip(t.ruleDraftKeepAndClose);
      await _reveal(tester, close);
      await tester.tap(close.hitTestable());
      await _frame(tester);
      expect(dialogCompleted, isTrue);
      expect(store.records.single.baseline, same(baseline));
      expect(harness.client.stopCalls, 1);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  for (final language in AppLanguage.values) {
    for (final retainedWarning in [false, true]) {
      testWidgets(
          'rule draft actions owns live Stop without saving or applying '
          '${language.name} warning=$retainedWarning', (tester) async {
        _phone(tester);
        final semantics = tester.ensureSemantics();
        try {
          final harness = await _Harness.running(language);
          addTearDown(harness.dispose);
          if (retainedWarning) {
            await _retainOneFailedStatusRead(tester, harness);
          }
          final t = AppStrings(language);
          final store = _DraftStore();
          final baseline = _baseline(harness.controller, 'draft-menu-revision');
          final session = RuleDraftSession(
              store: store,
              currentBaseline: () => baseline,
              baseline: baseline,
              ruleId: '');
          RuleOverlayDraft? submitted;
          var completed = false;
          await tester.pumpWidget(harness.app((context) async {
            submitted = await showRuleOverlayDraftDialog(
                context: context,
                draft: _draft,
                availablePaths: _paths,
                draftSession: session,
                isCurrent: () => session.isCurrent,
                connectionControlsBuilder: harness.controls);
            completed = true;
          }));
          await _open(tester);
          await tester.enterText(
              find.byType(TextField).first, 'saved-own.example');
          await _frame(tester);
          final saved = store.records.single;
          final writes = store.writes.length;
          await tester.tap(find.byTooltip(t.ruleDraftActions));
          await _frame(tester);
          expect(find.byType(SimpleDialog), findsOneWidget);
          expect(_stop.hitTestable(), findsOneWidget);
          expect(
              tester
                  .getSemantics(_stop.hitTestable())
                  .getSemanticsData()
                  .hasAction(ui.SemanticsAction.tap),
              isTrue);
          _expectStopHitRegion(tester);
          expect(tester.takeException(), isNull);
          await _exportModalPreview(tester,
              'modal-draft-actions-${language.name}-warning-$retainedWarning-360x640');
          await tester.tap(find.text(t.cancel));
          await _frame(tester);
          expect(find.byType(RuleOverlayDialog), findsOneWidget);
          expect(store.records.single, same(saved));
          expect(store.writes, hasLength(writes));
          expect(store.removes, isEmpty);
          expect(completed, isFalse);
          await tester.tap(find.byTooltip(t.ruleDraftActions));
          await _frame(tester);
          await _tapStop(tester, harness);
          expect(find.byType(SimpleDialog), findsOneWidget);
          expect(find.text(t.ruleDraftDiscard), findsOneWidget);
          expect(find.byType(RuleOverlayDialog), findsOneWidget);
          expect(completed, isFalse);
          expect(submitted, isNull);
          expect(store.records.single, same(saved));
          expect(store.writes, hasLength(writes));
          expect(store.removes, isEmpty);
          await tester.tap(find.text(t.ruleDraftDiscard));
          await _frame(tester);
          expect(find.byType(RuleOverlayDialog), findsNothing);
          expect(completed, isTrue);
          expect(submitted, isNull);
          expect(store.records, isEmpty);
          expect(store.removes, [saved.writeId]);
          expect(harness.client.stopCalls, 1);
          expect(tester.takeException(), isNull);
          await tester.pumpWidget(const SizedBox.shrink());
        } finally {
          semantics.dispose();
        }
      });
    }
  }
  // Source/Widget proof only: these fixture learning clients do not represent
  // real native/network history. The session action uses the real HomeController.
  for (final language in AppLanguage.values) {
    for (final retainedWarning in [false, true]) {
      for (final kind in ['clear exact', 'clear all', 'restore', 'transfer']) {
        testWidgets(
            'learning $kind confirmation keeps Stop and cancel is zero intent '
            '${language.name} warning=$retainedWarning', (tester) async {
          _phone(tester);
          final semantics = tester.ensureSemantics();
          try {
            final harness = await _Harness.running(language);
            addTearDown(harness.dispose);
            if (retainedWarning) {
              await _retainOneFailedStatusRead(tester, harness);
            }
            final store = learning.CacheIntentStore();
            final cache = learning.CacheFixtureClient()
              ..response = learning.cacheRead(saved: kind == 'restore');
            final evidence = trial_page.ControlReadFixture();
            final transfer = trial.TransferFixtureClient();
            final operations = TargetOperationCoordinator(
                store: store,
                clearClient: evidence,
                verificationClient: null,
                enhancementCacheClient: cache,
                transferControlClient: transfer);
            addTearDown(operations.dispose);
            await operations.refresh();
            await tester.pumpWidget(harness.app((context) async {
              await Navigator.of(context).push<void>(MaterialPageRoute(
                  builder: (_) => EnhancementTargetCachePageWidget(
                      client: cache,
                      operations: operations,
                      profileId: 'profile-a',
                      profileName: 'Reviewed learning fixture',
                      target: kind == 'clear all' || kind == 'restore'
                          ? null
                          : learning.cacheTarget,
                      isCurrent: () => true,
                      nowMs: () => learning.cacheNow,
                      connectionControlsBuilder: harness.controls)));
            }));
            await _open(tester);
            final trigger = find.byKey(Key(switch (kind) {
              'clear exact' => 'cache-clear-exact',
              'clear all' => 'cache-clear-all',
              'restore' => 'cache-restore',
              _ => 'cache-transfer-control-exact',
            }));
            expect(cache.reads, greaterThan(0));
            expect(find.byKey(const Key('cache-read-error')), findsNothing);
            final historyList = find.descendant(
                of: find.byType(EnhancementTargetCachePageWidget),
                matching: find.byType(ListView));
            expect(historyList, findsOneWidget);
            final historyScrollable = find
                .descendant(of: historyList, matching: find.byType(Scrollable))
                .first;
            await tester.scrollUntilVisible(trigger, 240,
                scrollable: historyScrollable, maxScrolls: 24);
            await _frame(tester);
            expect(trigger.hitTestable(), findsOneWidget);
            await tester.tap(trigger.hitTestable());
            await tester.pumpAndSettle();
            final confirm = find.byKey(Key(kind == 'transfer'
                ? 'transfer-control-confirm'
                : 'cache-confirm'));
            expect(confirm, findsOneWidget);
            expect(_stop.hitTestable(), findsOneWidget,
                reason: 'The confirmation owns the only foreground Stop');
            expect(store.creates, 0);
            expect(cache.prepares, 0);
            expect(cache.sends, 0);
            expect(transfer.prepares, 0);
            expect(transfer.sends, 0);
            expect(
                tester
                    .getSemantics(_stop.hitTestable())
                    .getSemanticsData()
                    .hasAction(ui.SemanticsAction.tap),
                isTrue);
            _expectStopHitRegion(tester);
            expect(tester.takeException(), isNull);
            await _exportModalPreview(tester,
                'modal-learning-${kind.replaceAll(' ', '-')}-${language.name}-warning-$retainedWarning-360x640');
            await _tapStop(tester, harness);
            expect(confirm, findsOneWidget,
                reason:
                    'Stopping is independent of confirming a learning change');
            expect(
                find.byType(EnhancementTargetCachePageWidget), findsOneWidget);
            final t = AppStrings(language);
            final cancel = find.widgetWithText(TextButton, t.cancel);
            await tester.ensureVisible(cancel);
            await tester.tap(cancel);
            await tester.pumpAndSettle();
            expect(confirm, findsNothing);
            expect(
                find.byType(EnhancementTargetCachePageWidget), findsOneWidget);
            expect(store.creates, 0);
            expect(cache.prepares, 0);
            expect(cache.sends, 0);
            expect(transfer.prepares, 0);
            expect(transfer.sends, 0);
            expect(harness.client.stopCalls, 1);
            expect(tester.takeException(), isNull);
            await tester.pumpWidget(const SizedBox.shrink());
          } finally {
            semantics.dispose();
          }
        });
      }
    }
  }
}

final _stop = find.bySemanticsIdentifier('netpilot.stop_tunnel');
const _modalPreviewKey = Key('connection-controls-modal-preview');

String? get _visualReviewDirectory {
  final directory = Platform.environment['NETPILOT_VISUAL_REVIEW_DIR'];
  return directory == null || directory.trim().isEmpty ? null : directory;
}

/// Optional full-window review output; the boundary includes Navigator overlays.
/// These images document this scripted controller harness, not device acceptance.
Future<void> _exportModalPreview(WidgetTester tester, String name) async {
  final directory = _visualReviewDirectory;
  if (directory == null) return;
  final boundary =
      tester.renderObject<RenderRepaintBoundary>(find.byKey(_modalPreviewKey));
  await tester.runAsync(() async {
    final image = await boundary.toImage(pixelRatio: 1);
    try {
      final data = await image.toByteData(format: ui.ImageByteFormat.png);
      if (data == null) {
        throw StateError('modal preview PNG could not be encoded');
      }
      await Directory(directory).create(recursive: true);
      await File('$directory/$name.png')
          .writeAsBytes(data.buffer.asUint8List());
    } finally {
      image.dispose();
    }
  });
}

void _phone(WidgetTester tester, {bool keyboard = false}) {
  tester.view.physicalSize = const Size(360, 640);
  tester.view.devicePixelRatio = 1;
  if (keyboard) tester.view.viewInsets = const FakeViewPadding(bottom: 220);
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  addTearDown(tester.view.resetViewInsets);
}

Future<void> _frame(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 300));
  await tester.pump(const Duration(milliseconds: 300));
}

Future<void> _open(WidgetTester tester) async {
  await tester.tap(find.text('Open modal'));
  await _frame(tester);
}

Future<void> _reveal(WidgetTester tester, Finder target) async {
  await tester.ensureVisible(target);
  await _frame(tester);
  expect(target.hitTestable(), findsOneWidget);
}

void _expectStopHitRegion(WidgetTester tester, {bool keyboard = false}) {
  final stop = _stop.hitTestable();
  expect(stop, findsOneWidget);
  final rect = tester.getRect(stop);
  expect(rect.top, greaterThanOrEqualTo(0));
  expect(rect.bottom, lessThanOrEqualTo(keyboard ? 420 : 640));
  expect(rect.height, greaterThanOrEqualTo(48));
}

Future<void> _tapStop(WidgetTester tester, _Harness harness,
    {bool keyboard = false}) async {
  _expectStopHitRegion(tester, keyboard: keyboard);
  await tester.tap(_stop.hitTestable());
  await _frame(tester);
  expect(harness.client.stopCalls, 1);
  expect(MockBridge.lastStopReason, TunnelStopReasonView.user);
  expect(
      harness.controller.state.tunnelStatus.lifecycle.state,
      anyOf(
          TunnelLifecycleStateView.stopping, TunnelLifecycleStateView.stopped));
}

Future<void> _retainOneFailedStatusRead(
    WidgetTester tester, _Harness harness) async {
  final owner = harness.controller.state.tunnelStatus.lifecycle.session;
  harness.client.failNextStatusRead = true;
  await harness.controller.syncTunnelStatus(ensureFreshAfterActive: true);
  await _frame(tester);
  expect(harness.client.failNextStatusRead, isFalse);
  expect(harness.controller.state.operation.tunnelReadWarning, isNotNull);
  expect(harness.controller.state.tunnelStatus.lifecycle.session, same(owner));
}

class _Harness {
  _Harness(this.language, this.client, this.controller, this.catalog);

  final AppLanguage language;
  final _CountingClient client;
  final HomeController controller;
  final ProfileListView catalog;
  bool _disposed = false;

  void dispose() {
    if (_disposed) return;
    _disposed = true;
    controller.dispose();
  }

  static Future<_Harness> running(AppLanguage language) async {
    MockBridge.reset();
    final client = _CountingClient();
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(sampleConfig, sourceName: 'modal-owner.yaml');
    final catalog = await bridge.listProfiles();
    MockBridge.startTunnelSnapshot(catalog.activeProfileId);
    final controller = HomeController(bridge: bridge);
    await controller.start();
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.running);
    return _Harness(language, client, controller, catalog);
  }

  ProfileImportPreviewResult get preview => ProfileImportPreviewResult(
        draft: ProfileImportDraft(
          content: sampleConfig,
          sourceName: 'incoming.yaml',
          nextTabIndex: 0,
        ),
        profile: controller.state.workspace.profile!,
        catalogOwner: ProfileImportCatalogOwner.capture(catalog),
        exactContentMatches: const [],
      );

  Widget controls(BuildContext context,
          {required bool localOperationInProgress, required bool compact}) =>
      HomeConnectionControls(
        controller: controller,
        localOperationInProgress: localOperationInProgress,
        compact: compact,
      );

  Widget app(Future<void> Function(BuildContext) open, {double scale = 1}) =>
      _ControllerOwner(
        onDispose: dispose,
        child: AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: RepaintBoundary(
            key: _modalPreviewKey,
            child: MaterialApp(
              debugShowCheckedModeBanner: false,
              locale: Locale(language.code),
              supportedLocales: const [Locale('zh'), Locale('en')],
              localizationsDelegates: const [
                GlobalMaterialLocalizations.delegate,
                GlobalWidgetsLocalizations.delegate,
                GlobalCupertinoLocalizations.delegate,
              ],
              theme: NetPilotTheme.data(),
              builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context).copyWith(
                  textScaler: TextScaler.linear(scale),
                  disableAnimations: true,
                ),
                child: child!,
              ),
              home: ConnectionControlsScope(
                controlsBuilder: controls,
                child: Scaffold(
                  body: Builder(
                    builder: (context) => Column(
                      children: [
                        HomeConnectionControls(controller: controller),
                        FilledButton(
                          onPressed: () => open(context),
                          child: const Text('Open modal'),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      );
}

class _ControllerOwner extends StatefulWidget {
  const _ControllerOwner({required this.onDispose, required this.child});
  final VoidCallback onDispose;
  final Widget child;
  @override
  State<_ControllerOwner> createState() => _ControllerOwnerState();
}

class _ControllerOwnerState extends State<_ControllerOwner> {
  @override
  void dispose() {
    widget.onDispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.child;
}

class _CountingClient extends MockNetPilotControlV1Client {
  _CountingClient() : super(hostBinding: testControlV1HostBinding());

  int stopCalls = 0;

  bool failNextStatusRead = false;

  @override
  Future<HostSnapshotView> getHostSnapshot() async {
    if (failNextStatusRead) {
      failNextStatusRead = false;
      throw const FormatException('fixture one-shot status read failure');
    }
    return super.getHostSnapshot();
  }

  @override
  Future<HostTunnelCommandCommit> stopTunnel({
    required TunnelSessionCursorView expectedTunnel,
    required TunnelStopReasonView reason,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) {
    stopCalls++;
    return super.stopTunnel(
      expectedTunnel: expectedTunnel,
      reason: reason,
      expectedHostStateVersion: expectedHostStateVersion,
      resumeHandle: resumeHandle,
    );
  }
}

final _paths = [PathRefView(type: 'direct', name: '')];
final _draft = RuleOverlayDraft(
  kind: 'DOMAIN',
  value: 'initial.example',
  strategy: 'balanced',
  candidatePaths: _paths,
);

RuleDraftBaseline _baseline(HomeController controller, String revision) =>
    RuleDraftBaseline(
      profileId: controller.state.workspace.profile!.id,
      configurationRevision: revision,
      profileContentSha256: controller.state.workspace.profile!.contentSha256,
      policySha256: 'reviewed-policy',
      availablePaths: _paths,
      originalRule: null,
    );

class _DraftStore implements RuleDraftStore {
  Completer<void>? blockedWrite;
  final writes = <RuleDraftRecord>[];
  final records = <RuleDraftRecord>[];
  final removes = <String>[];

  void release() {
    final pending = blockedWrite;
    if (pending != null && !pending.isCompleted) pending.complete();
  }

  @override
  Future<List<RuleDraftRecord>> list(String profileId) async =>
      records.where((record) => record.profileId == profileId).toList();

  @override
  Future<RuleDraftRecord?> load(String profileId, String ruleId) async =>
      records
          .where((record) =>
              record.profileId == profileId && record.ruleId == ruleId)
          .firstOrNull;

  @override
  Future<void> save(RuleDraftRecord record) async {
    writes.add(record);
    if (blockedWrite case final pending?) await pending.future;
    records.removeWhere((saved) =>
        saved.profileId == record.profileId && saved.ruleId == record.ruleId);
    records.add(record);
  }

  @override
  Future<void> remove(
      String profileId, String ruleId, String expectedWriteId) async {
    removes.add(expectedWriteId);
    records.removeWhere((record) =>
        record.profileId == profileId &&
        record.ruleId == ruleId &&
        record.writeId == expectedWriteId);
  }
}

class _RepairDraftStore implements PersistentRepairDraftStore {
  _RepairDraftStore(this.value);

  PersistentRepairDraft? value;
  bool failLoad = false, failWrite = false;
  int writes = 0, removes = 0;

  @override
  Future<List<PersistentRepairDraft>> list(String profileId) async =>
      value?.profileId == profileId ? [value!] : [];

  @override
  Future<PersistentRepairDraft?> load(
      String profileId, pb.RuntimeTargetIdentity target) async {
    if (failLoad) throw StateError('draft read unavailable');
    return value?.profileId == profileId && value?.target == target
        ? value
        : null;
  }

  @override
  Future<void> save(PersistentRepairDraft draft,
      {required String expectedWriteId}) async {
    writes++;
    if (failWrite) throw StateError('draft write unavailable');
    if ((value?.writeId ?? '') != expectedWriteId) {
      throw StateError('draft changed');
    }
    value = draft;
  }

  @override
  Future<void> remove(PersistentRepairDraft draft) async {
    if (value?.writeId != draft.writeId) throw StateError('draft changed');
    removes++;
    value = null;
  }
}
