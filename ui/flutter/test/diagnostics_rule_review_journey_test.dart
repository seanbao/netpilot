import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/runtime_session_scope.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_dialogs.dart';
import 'package:netpilot/home/home_page_presenter.dart';
import 'package:netpilot/rules/rule_overlay_dialog.dart';

import 'support/control_v1_test_support.dart';
import 'support/runtime_evidence_fixtures.dart';

void main() {
  for (final language in AppLanguage.values) {
    for (final idleBeforeRefresh in [false, true]) {
      testWidgets(
          'explicit diagnostics refresh preserves an expired rule: ${language.name} idleBeforeRefresh=$idleBeforeRefresh',
          (tester) async {
        final t = AppStrings(language);
        MockBridge.reset();
        tester.view.physicalSize = const Size(1000, 2000);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        final client = _ObservationClient();
        final bridge = testNetPilotBridge(controlV1Client: client);
        final saved =
            await bridge.saveProfile(sampleConfig, sourceName: 'First');
        client.owner = runtimeEvidenceOwnerFixture(profileId: saved.profileId);
        final tunnel = await bridge.startTunnel(
            profileId: saved.profileId, smartRouting: true);
        client.owner = currentRuntimeEvidenceOwner(
          profileId: saved.profileId,
          tunnelStatus: tunnel,
        )!;
        final controller = HomeController(bridge: bridge);
        addTearDown(controller.dispose);
        await controller.start();
        controller.selectRoute(HomeRoute.advancedDiagnostics);
        await controller.refreshRuntimeData(force: true);
        await tester.pumpWidget(
          AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: MaterialApp(
              home: Scaffold(
                body: Builder(
                  builder: (context) => ListenableBuilder(
                    listenable: controller,
                    builder: (context, _) => HomePagePresenter(
                      controller: controller,
                      dialogs: HomeDialogs(context),
                    ).build(context),
                  ),
                ),
              ),
            ),
          ),
        );
        await tester.pumpAndSettle();
        final problemDomain =
            find.textContaining('blocked.example.com ·').first;
        await tester.ensureVisible(problemDomain);
        await tester.pumpAndSettle();
        await tester.tap(problemDomain);
        await tester.pumpAndSettle();
        final createRule = find
            .widgetWithText(OutlinedButton, t.createRuleFromObservation)
            .first;
        await tester.ensureVisible(createRule);
        await tester.pumpAndSettle();
        await tester.tap(createRule);
        await tester.pumpAndSettle();
        expect(find.byType(RuleOverlayDialog), findsOneWidget);
        await tester.enterText(
            find.byType(TextField).last, 'draft.example.com');
        final before = controller.state.runtimeConfig!;
        client.telemetryGeneration += 1;
        expect(controller.isRuntimeRefreshPeriodicActive, isFalse);
        if (idleBeforeRefresh) {
          final readsBeforeIdle = client.runtimeConfigReads;
          await tester.pump(const Duration(seconds: 6));
          await tester.pumpAndSettle();
          // Mere time passing no longer polls the page or silently replaces
          // the editor's source. Explicit refresh below still fences stale edits.
          expect(client.runtimeConfigReads, readsBeforeIdle);
          expect(controller.state.runtimeConfig!.stateVersion,
              before.stateVersion);
        }
        await controller.refreshRuntimeData(force: true);
        await tester.pumpAndSettle();
        final after = controller.state.runtimeConfig!;
        expect(after.stateVersion, isNot(before.stateVersion));
        expect(after.profileId, before.profileId);
        expect(after.ruleOverlays, isEmpty);

        await tester.tap(find.widgetWithText(FilledButton, t.addRule));
        await tester.pumpAndSettle();
        expect(find.byType(RuleOverlayDialog), findsOneWidget);
        expect(find.text('draft.example.com'), findsOneWidget);
        expect(find.text(t.ruleReviewExpiredInEditor), findsOneWidget);
        // The draft is local to the open editor, and remains editable/selectable.
        final field = tester.widget<TextField>(find.byType(TextField).last);
        expect(field.enableInteractiveSelection, isTrue);
        await tester.enterText(find.byType(TextField).last, 'copy.example.com');
        expect(find.text('copy.example.com'), findsOneWidget);
        await tester.tap(find.byTooltip(t.cancel));
        await tester.pumpAndSettle();
        expect(find.byType(RuleOverlayDialog), findsNothing);
        expect(controller.state.runtimeConfig!.ruleOverlays, isEmpty);
        await tester.pumpWidget(const SizedBox.shrink());
        controller.dispose();
        await tester.pump();
      });
    }
  }

  for (final editing in [false, true]) {
    testWidgets(
        'advanced rule editor keeps expired input after profile switch: edit=$editing',
        (tester) async {
      MockBridge.reset();
      tester.view.physicalSize = const Size(1000, 2000);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final bridge = testNetPilotBridge();
      final first = await bridge.saveProfile(sampleConfig, sourceName: 'First');
      final second = await bridge.saveProfile(
          sampleConfig.replaceFirst('7890', '7891'),
          sourceName: 'Second');
      final controller = HomeController(bridge: bridge);
      addTearDown(controller.dispose);
      await controller.start();
      await controller.selectProfile(controller.state.profiles
          .singleWhere((p) => p.id == first.profileId));
      if (editing) {
        await controller
            .addRuleOverlay(_draft(controller, 'original.example.com'));
      }
      controller.selectRoute(HomeRoute.advancedRules);
      await tester.pumpWidget(_workspace(controller));
      await tester.pumpAndSettle();
      if (editing) {
        await tester.tap(find.byTooltip('编辑规则').first);
      } else {
        await tester.tap(find.text('新建规则'));
      }
      await tester.pumpAndSettle();
      await tester.enterText(
          find.byType(TextField).last, 'unsaved.example.com');
      await controller.selectProfile(controller.state.profiles
          .singleWhere((p) => p.id == second.profileId));
      await tester.pumpAndSettle();
      await tester
          .tap(find.widgetWithText(FilledButton, editing ? '保存规则' : '添加规则'));
      await tester.pumpAndSettle();
      expect(find.byType(RuleOverlayDialog), findsOneWidget);
      expect(find.text('unsaved.example.com'), findsOneWidget);
      expect(
          find.text(const AppStrings(AppLanguage.zh).ruleReviewExpiredInEditor),
          findsOneWidget);
      expect(controller.state.profile!.id, second.profileId);
      expect(controller.state.runtimeConfig!.ruleOverlays, isEmpty);
      await tester.tap(find.byTooltip('取消'));
      await tester.pumpAndSettle();
      await controller.selectProfile(controller.state.profiles
          .singleWhere((p) => p.id == first.profileId));
      expect(controller.state.runtimeConfig!.ruleOverlays.map((r) => r.value),
          editing ? ['original.example.com'] : isEmpty);
      await tester.pumpWidget(const SizedBox.shrink());
      controller.dispose();
      await tester.pump();
    });

    test(
        'rule review reports a state change after editor validation: edit=$editing',
        () async {
      MockBridge.reset();
      final bridge = testNetPilotBridge();
      await bridge.saveProfile(sampleConfig, sourceName: 'First');
      final controller = HomeController(bridge: bridge);
      addTearDown(controller.dispose);
      await controller.start();
      final draft = _draft(controller, 'original.example.com');
      if (editing) {
        await controller.addRuleOverlay(draft);
      }
      Future<RuleOverlayDraft?> completeReview(
          bool Function() isCurrent) async {
        expect(isCurrent(), isTrue);
        // Represents a change after the dialog's final validation and before
        // the asynchronous result reaches its coordinator.
        await controller
            .addRuleOverlay(_draft(controller, 'concurrent.example.com'));
        expect(isCurrent(), isFalse);
        return _draft(controller, 'stale.example.com');
      }

      if (editing) {
        await controller.reviewAndEditRuleOverlay(
            controller.state.runtimeConfig!.ruleOverlays.single,
            editRule: (_, __, {required isCurrent, draftSession}) =>
                completeReview(isCurrent));
      } else {
        await controller.reviewAndAddRuleOverlay(draft,
            editRule: (_, __, {required isCurrent, draftSession}) =>
                completeReview(isCurrent));
      }
      expect(controller.state.runtimeConfig!.ruleOverlays.map((r) => r.value),
          isNot(contains('stale.example.com')));
      expect(controller.state.runtimeConfig!.ruleOverlays.map((r) => r.value),
          contains('concurrent.example.com'));
      expect(controller.state.operation.notice?.kind,
          UiMessageKind.ruleReviewExpired);
    });
  }
}

RuleOverlayDraft _draft(HomeController controller, String value) =>
    RuleOverlayDraft(
      kind: 'DOMAIN',
      value: value,
      strategy: 'balanced',
      candidatePaths: controller.state.runtimeConfig!.availablePaths,
    );

Widget _workspace(HomeController controller) => AppStringsScope(
      language: AppLanguage.zh,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          home: Scaffold(
              body: Builder(
                  builder: (context) => ListenableBuilder(
                        listenable: controller,
                        builder: (context, _) => HomePagePresenter(
                                controller: controller,
                                dialogs: HomeDialogs(context))
                            .build(context),
                      )))),
    );

// Models a committed observation update without changing the profile or rules.
// The real refresh, presenter, coordinator, and editor remain in the journey.
class _ObservationClient extends MockNetPilotControlV1Client {
  _ObservationClient() : super(hostBinding: testControlV1HostBinding());

  int telemetryGeneration = 0;
  int runtimeConfigReads = 0;
  late RuntimeEvidenceOwner owner;

  @override
  Future<RuntimeObservationSnapshotView> getRuntimeObservationSnapshot(
    RuntimeEvidenceOwner owner, {
    required CoreStateVersionView minimumStateVersion,
    int pageSize = 32,
  }) async {
    final config = await getRuntimeConfig(owner.profileId,
        observationLimit: 8, metricSampleLimit: 8, changeHistoryLimit: 8);
    return RuntimeObservationSnapshotView(
      owner: owner,
      observations: config.observations,
      coverage: RuntimeObservationCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: 1,
        sourceTotal: 1,
        matchedRetainedTotal: 1,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: config.stateVersion,
        snapshotId: 'ros1_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        snapshotAt: 1000,
        pageCount: 1,
      ),
    );
  }

  @override
  Future<RuntimeMetricSampleSnapshotView> getRuntimeMetricSampleSnapshot(
    RuntimeEvidenceOwner owner, {
    required CoreStateVersionView minimumStateVersion,
    int pageSize = 32,
  }) async {
    final config = await getRuntimeConfig(owner.profileId,
        observationLimit: 8, metricSampleLimit: 8, changeHistoryLimit: 8);
    return RuntimeMetricSampleSnapshotView(
      owner: owner,
      samples: const [],
      coverage: RuntimeMetricSampleCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: 0,
        sourceTotal: 0,
        matchedRetainedTotal: 0,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: config.stateVersion,
        snapshotId: 'rms1_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        snapshotAt: 1000,
        pageCount: 1,
      ),
    );
  }

  @override
  Future<RuntimeConfigView> getRuntimeConfig(
    String profileId, {
    required int observationLimit,
    required int metricSampleLimit,
    required int changeHistoryLimit,
  }) async {
    runtimeConfigReads += 1;
    final config = await super.getRuntimeConfig(
      profileId,
      observationLimit: observationLimit,
      metricSampleLimit: metricSampleLimit,
      changeHistoryLimit: changeHistoryLimit,
    );
    return config.copyWith(
      stateVersion: CoreStateVersionView(
        lineage: config.stateVersion.lineage,
        generation: config.stateVersion.generation + telemetryGeneration,
      ),
      observations: [
        RuntimeObservationView(
          id: 'observed-1',
          profileId: profileId,
          state: 'closed',
          network: 'tcp',
          host: 'blocked.example.com',
          destination: '203.0.113.1:443',
          rule: '',
          outbound: 'DIRECT',
          outboundType: 'direct',
          chain: const ['DIRECT'],
          uploadBytes: 512,
          downloadBytes: 0,
          createdAt: 100,
          observedAt: 101 + telemetryGeneration,
          closedAt: 101 + telemetryGeneration,
          suspect: true,
          reason: 'connection failed',
          provenance: runtimeEvidenceProvenanceFixture(owner),
        ),
      ],
      observationTotal: 1,
      observationCoverage: RuntimeObservationCoverageView.boundedProfileWindow(
        returnedCount: 1,
        sourceTotal: 1,
      ),
    );
  }
}
