import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/target_recent_result.dart';
import 'package:netpilot/activity/target_verification_page.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';

import 'support/product_test_fonts.dart';
import 'support/target_evidence_fixtures.dart';
import 'target_verification_page_test.dart' show PageHost;
import 'temporary_target_operation_coordinator_test.dart' show changeTemporary;
import 'temporary_target_route_page_test.dart'
    show RouteHarness, tapVisible, captureTemporaryPreview;

void main() {
  setUpAll(loadProductTestFonts);
  for (final language in [AppLanguage.zh, AppLanguage.en]) {
    testWidgets(
        'raw-only target shows unknown summary and next step first ${language.name}',
        (tester) async {
      await tester.binding.setSurfaceSize(const Size(393, 873));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final client = TargetEvidenceFixtureClient();
      addTearDown(client.targetOperations.dispose);
      final seed = targetFixturePage(
          profile: client.profile,
          details: true,
          scopeStatus: 'native_observation',
          items: []);
      // Defensive boundary: even a stray successful diagnostic result in a
      // raw-only DTO cannot become a qualified target/application verdict.
      final row = TargetEvidenceItemView(
          observationOnly: true,
          observationSourceSha256: targetFixtureHash,
          target: TargetSummaryView(
              target: targetFixtureIdentity,
              epoch: 0,
              observationOnly: true,
              issuedAtUnixMs: seed.snapshotUnixMs - 1,
              lastUsedUnixMs: seed.snapshotUnixMs,
              retainedRecordCount: 0,
              retainedEventCount: 1,
              recentResult: TargetRecentResultView(
                  pathType: 'direct',
                  pathName: '',
                  pathGraphGeneration: '1',
                  level: 'http',
                  verificationId: 'retained-diagnostic-only',
                  source: 'active_probe',
                  outcome: 'success',
                  failureCode: '',
                  observedAtUnixMs: seed.snapshotUnixMs,
                  validUntilUnixMs: seed.snapshotUnixMs + 60000,
                  sameTimeCount: 1)));
      client.firstDetails = TargetEvidencePageView(
          profileId: seed.profileId,
          sourceStateVersion: seed.sourceStateVersion,
          configurationRevision: seed.configurationRevision,
          scopeStatus: 'native_observation',
          currentNetworkVerified: false,
          observationOnly: true,
          retention: seed.retention,
          selectedTarget: targetFixtureIdentity,
          targetFound: true,
          items: [row],
          snapshotId: seed.snapshotId,
          snapshotUnixMs: seed.snapshotUnixMs,
          offset: 0,
          totalRetainedItems: 1,
          nextPageToken: '',
          complete: true);
      final verification = PageHost();
      addTearDown(verification.dispose);
      await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: NetPilotTheme.data(),
              home: TargetDetailsPage(
                  client: client,
                  profile: client.profile,
                  target: targetFixtureIdentity,
                  targetOperations: client.targetOperations,
                  verificationClient: verification.client,
                  reviewedConfigurationRevision: seed.configurationRevision,
                  nowUnixMs: seed.snapshotUnixMs + 1,
                  connectionControlsBuilder: (_,
                          {required bool localOperationInProgress,
                          required bool compact}) =>
                      const SizedBox.shrink(),
                  onOpenDiagnostics: () {},
                  onChanged: (_) {},
                  isCurrentOwner: () => true))));
      await tester.pumpAndSettle();
      final summary = find.byKey(const Key('target-recent-result'));
      final check = find.byKey(const Key('target-details-verify'));
      expect(summary, findsOneWidget);
      final summaryWidget = tester.widget<TargetRecentResultSummary>(
          find.byType(TargetRecentResultSummary));
      expect(summaryWidget.value, isNull);
      expect(summaryWidget.currentNetworkVerified, isFalse);
      expect(
          find.text(language == AppLanguage.zh
              ? '暂无可用的访问记录'
              : 'No usable access records yet'),
          findsOneWidget);
      expect(
          find.text(language == AppLanguage.zh
              ? '可以点击“检查访问”，也可以打开这个地址后再回来刷新。'
              : 'Tap Check access, or open this address and then refresh.'),
          findsOneWidget);
      final status = find.byKey(const Key('target-details-current-evidence'));
      expect(
          find.descendant(
              of: status,
              matching: find
                  .text(language == AppLanguage.zh ? '待确认' : 'Unconfirmed')),
          findsOneWidget);
      expect(tester.getRect(status).bottom,
          lessThanOrEqualTo(tester.getRect(check).top));
      expect(
          tester.getTopLeft(summary).dy,
          lessThan(tester
              .getTopLeft(find.byKey(const Key('target-observations')))
              .dy));
      expect(
          find.textContaining(
              language == AppLanguage.zh ? '网页检查通过' : 'Web check passed'),
          findsNothing);
      expect(find.byKey(const Key('target-observations')), findsOneWidget);
      expect(find.byType(TargetVerificationPage), findsNothing);
      final reads = client.detailReads;
      await tester.pump(const Duration(seconds: 12));
      expect(client.detailReads, reads);
      expect(client.clearCalls, isEmpty);
      expect(verification.calls, isEmpty);
      expect(client.targetOperations.pending, isNull);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  for (final language in [AppLanguage.zh, AppLanguage.en]) {
    testWidgets(
        'empty target uses one check flow and retains routing recovery ${language.name}',
        (tester) async {
      await tester.binding.setSurfaceSize(const Size(393, 873));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final h = RouteHarness();
      final verification = PageHost();
      addTearDown(h.dispose);
      addTearDown(verification.dispose);
      await h.state.refresh();
      h.routes.empty = true;
      final evidence = TargetEvidenceFixtureClient(profile: h.routes.profile)
        ..firstDetails = targetFixturePage(
            profile: h.routes.profile,
            selected: h.routes.target,
            revision: h.routes.configuration,
            details: true,
            found: false,
            items: []);
      Widget controls(BuildContext context,
              {required bool localOperationInProgress,
              required bool compact}) =>
          SizedBox(
              height: 52,
              child: TextButton(
                  key: const Key('details-stop'),
                  onPressed: () => h.stops++,
                  child: Text(
                      language == AppLanguage.zh ? '断开连接' : 'Disconnect')));
      await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: NetPilotTheme.data(),
              builder: (context, child) => RepaintBoundary(
                  key: const Key('temporary-visual'), child: child!),
              home: TargetDetailsPage(
                  client: evidence,
                  profile: h.routes.profile,
                  target: h.routes.target,
                  connectionControlsBuilder: controls,
                  onOpenDiagnostics: () {},
                  onChanged: (_) {},
                  isCurrentOwner: () => h.owner.value,
                  authority: h.owner,
                  targetOperations: h.state,
                  verificationClient: verification.client,
                  temporaryClient: h.routes,
                  reviewedConfigurationRevision: h.routes.configuration))));
      await tester.pumpAndSettle();
      final check = find.byKey(const Key('target-details-verify'));
      final empty = find.byKey(const Key('temporary-route-empty'));
      final stop = find.byKey(const Key('details-stop'));
      expect(check.hitTestable(), findsOneWidget);
      expect(empty.hitTestable(), findsOneWidget);
      expect(find.byKey(const Key('temporary-route-record')), findsNothing);
      expect(
          find.byKey(const Key('temporary-route-explanation')), findsNothing);
      expect(find.byKey(const Key('target-troubleshoot')).hitTestable(),
          findsOneWidget);
      expect(stop.hitTestable(), findsOneWidget);
      await captureTemporaryPreview(tester, '${language.name}-empty-target');

      await tester.tap(check);
      await tester.pumpAndSettle();
      expect(find.byType(TargetVerificationPage), findsOneWidget);
      expect(
          tester
              .widget<TextFormField>(find.byKey(const Key('verification-host')))
              .controller!
              .text,
          h.routes.target.value);
      expect(verification.calls, isEmpty);
      expect(h.routes.previewRequests, isEmpty);
      expect(h.mutations.sends, isEmpty);
      await tester.tap(stop);
      expect(h.stops, 1);
      await tester.pageBack();
      await tester.pumpAndSettle();
      expect(empty.hitTestable(), findsOneWidget);

      h.routes.readError = StateError('scripted unavailable');
      await tapVisible(
          tester, find.byKey(const Key('temporary-route-refresh')));
      expect(
          find.text(language == AppLanguage.zh
              ? '临时设置状态暂不可用'
              : 'Temporary settings unavailable'),
          findsOneWidget);
      expect(check.hitTestable(), findsOneWidget);
      expect(h.mutations.sends, isEmpty);

      // A later read can reveal a saved route. Its scope and recovery action
      // must replace the compact empty hint without waiting for a page reopen.
      h.routes.readError = null;
      h.routes.empty = false;
      await tapVisible(
          tester, find.byKey(const Key('temporary-route-refresh')));
      final record = find.byKey(const Key('temporary-route-record'));
      expect(record, findsOneWidget);
      expect(empty, findsNothing);
      expect(
          find.descendant(
              of: record, matching: find.textContaining(h.routes.target.value)),
          findsOneWidget);
      await tapVisible(
          tester, find.byKey(const Key('temporary-route-restore')));
      expect(stop.hitTestable(), findsOneWidget);
      await tapVisible(
          tester, find.byKey(const Key('temporary-revoke-confirm')));
      expect(h.mutations.sends, hasLength(1));
      expect(h.mutations.sends.single.isApply, isFalse);
      expect(h.state.pending!.target, h.routes.target);
      expect(h.state.pending!.isTemporaryRevoke, isTrue);
      expect(stop.hitTestable(), findsOneWidget);
      expect(verification.calls, isEmpty);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets('an empty read cannot hide an unresolved temporary operation',
      (tester) async {
    final h = RouteHarness();
    addTearDown(h.dispose);
    await h.state.refresh();
    h.routes.empty = true;
    h.mutations.dropReply = true;
    await expectLater(changeTemporary(h.state),
        throwsA(isA<NetPilotMutationPendingException>()));
    final saved = h.state.pending!.facts;
    await tester.pumpWidget(h.app(panel: true, hasObservation: false));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('temporary-route-empty')), findsNothing);
    final record = find.byKey(const Key('temporary-route-record'));
    expect(record, findsOneWidget);
    expect(
        find.descendant(
            of: record, matching: find.textContaining(h.routes.target.value)),
        findsOneWidget);
    expect(find.byKey(const Key('pending-target-operation')), findsOneWidget);
    await tapVisible(tester, find.text('Review'));
    expect(find.byKey(const Key('test-stop')).hitTestable(), findsOneWidget);
    expect(h.state.pending!.facts, saved);
    expect(h.mutations.sends, hasLength(1));
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
}
