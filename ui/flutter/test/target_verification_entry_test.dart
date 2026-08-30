import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/enhancement_target_cache_page.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/target_evidence_page.dart';
import 'package:netpilot/activity/target_verification_page.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/target_verification_models.dart';
import 'package:netpilot/bridge/temporary_target_route_models.dart';
import 'support/target_evidence_fixtures.dart';
import 'support/enhancement_cache_fixtures.dart';

// Opening an editor must not run any active check or modify a route. Fake's
// unimplemented methods fail the test if the page attempts either action.
class _UnsentVerification extends Fake
    implements TargetVerificationClientPort {}

class _UnreadableTemporary extends Fake
    implements TemporaryTargetRouteClientPort {
  @override
  Future<TemporaryTargetRoutesView> readTarget(
          String profileId, TargetIdentityView target) =>
      Future.error(StateError('independent temporary status unavailable'));
}

void main() {
  testWidgets(
      'target details has one primary check and preserves secondary navigation without active work',
      (tester) async {
    final client = TargetEvidenceFixtureClient();
    final now = DateTime.now().millisecondsSinceEpoch;
    final cache = CacheFixtureClient()
      ..response = cacheRead(
          entries: [],
          selectedTarget: targetFixtureIdentity,
          snapshotUnixMs: now)
      ..nowMs = () => now;
    final operations = TargetOperationCoordinator(
        store: TargetIntentFixtureStore(),
        clearClient: client,
        verificationClient: null,
        enhancementCacheClient: cache)
      ..snapshot = client.targetOperations.snapshot
      ..initialized = true;
    addTearDown(client.targetOperations.dispose);
    addTearDown(operations.dispose);
    TargetIdentityView? authorizationTarget;
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: TargetDetailsPage(
                client: client,
                profile: client.profile,
                target: targetFixtureIdentity,
                targetOperations: operations,
                verificationClient: _UnsentVerification(),
                onOpenEnhancementGrant: (target) =>
                    authorizationTarget = target,
                connectionControlsBuilder: (_,
                        {required bool localOperationInProgress,
                        required bool compact}) =>
                    const Text('Connection controls remain available'),
                onOpenDiagnostics: () {},
                onChanged: (_) {},
                isCurrentOwner: () => true))));
    await tester.pumpAndSettle();
    final check = find.byKey(const Key('target-details-verify'));
    final authorization =
        find.byKey(const Key('target-enhancement-permission'));
    final learning = find.byKey(const Key('target-enhancement-learning'));
    expect(tester.widget(check), isA<FilledButton>());
    expect(tester.getSize(check).width, lessThan(300));
    expect(tester.widget(authorization), isA<OutlinedButton>());
    expect(tester.widget(learning), isA<OutlinedButton>());
    expect(tester.getTopLeft(check).dy,
        lessThan(tester.getTopLeft(authorization).dy));
    expect(find.text('Enhancement learning'), findsOneWidget);
    expect(find.text('Access results and learning'), findsNothing);
    await tester.pump(const Duration(seconds: 12));
    expect(find.byType(TargetVerificationPage), findsNothing);
    // The details page now reads its existing passive scoped history.
    expect(cache.reads, 1);
    expect(cache.readTargets.single, targetFixtureIdentity);
    expect(cache.prepares, 0);
    expect(cache.sends, 0);
    expect(authorizationTarget, isNull);
    expect(operations.pending, isNull);
    expect(client.clearCalls, isEmpty);
    await tester.tap(authorization);
    expect(authorizationTarget, targetFixtureIdentity);
    await tester.tap(learning);
    await tester.pumpAndSettle();
    final history = tester.widget<EnhancementTargetCachePageWidget>(
        find.byType(EnhancementTargetCachePageWidget));
    expect(history.target, targetFixtureIdentity);
    expect(history.profileId, client.profile.id);
    expect(cache.reads, 2);
    expect(cache.prepares, 0);
    expect(cache.sends, 0);
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.tap(check);
    await tester.pumpAndSettle();
    expect(find.byType(TargetVerificationPage), findsOneWidget);
    expect(operations.pending, isNull);
    expect(client.clearCalls, isEmpty);
    expect(find.text('Connection controls remain available'), findsOneWidget);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'target detail action follows owner invalidation and rechecks a captured check callback',
      (tester) async {
    final client = TargetEvidenceFixtureClient();
    final current = ValueNotifier(true);
    addTearDown(client.targetOperations.dispose);
    addTearDown(current.dispose);
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: TargetDetailsPage(
                client: client,
                profile: client.profile,
                target: targetFixtureIdentity,
                targetOperations: client.targetOperations,
                verificationClient: _UnsentVerification(),
                onOpenEnhancementGrant: (_) {},
                authority: current,
                connectionControlsBuilder: (_,
                        {required bool localOperationInProgress,
                        required bool compact}) =>
                    const Text('Connection controls remain available'),
                onOpenDiagnostics: () {},
                onChanged: (_) {},
                isCurrentOwner: () => current.value))));
    await tester.pumpAndSettle();
    final check = find.byKey(const Key('target-details-verify'));
    final captured = tester.widget<FilledButton>(check).onPressed!;
    current.value = false;
    captured();
    await tester.pumpAndSettle();
    expect(tester.widget<FilledButton>(check).onPressed, isNull);
    expect(
        tester
            .widget<OutlinedButton>(
                find.byKey(const Key('target-enhancement-permission')))
            .onPressed,
        isNull);
    expect(find.byKey(const Key('target-previous-owner')), findsOneWidget);
    expect(find.byType(TargetVerificationPage), findsNothing);
    expect(client.targetOperations.pending, isNull);
    expect(client.clearCalls, isEmpty);
    expect(find.text('Connection controls remain available'), findsOneWidget);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'target detail primary action is disabled while a local clear review is open',
      (tester) async {
    final client = TargetEvidenceFixtureClient();
    addTearDown(client.targetOperations.dispose);
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: TargetDetailsPage(
                client: client,
                profile: client.profile,
                target: targetFixtureIdentity,
                targetOperations: client.targetOperations,
                verificationClient: _UnsentVerification(),
                onOpenEnhancementGrant: (_) {},
                connectionControlsBuilder: (_,
                        {required bool localOperationInProgress,
                        required bool compact}) =>
                    const SizedBox.shrink(),
                onOpenDiagnostics: () {},
                onChanged: (_) {},
                isCurrentOwner: () => true))));
    await tester.pumpAndSettle();
    final management = find.byKey(const Key('target-troubleshoot'));
    await tester.ensureVisible(management);
    await tester.tap(management);
    await tester.pumpAndSettle();
    final clear = find.byKey(const Key('target-clear'));
    await tester.ensureVisible(clear);
    await tester.tap(clear);
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('target-clear-confirm')), findsOneWidget);
    final check =
        find.byKey(const Key('target-details-verify'), skipOffstage: false);
    expect(tester.widget<FilledButton>(check).onPressed, isNull);
    expect(
        find.byKey(const Key('target-details-actions-busy'),
            skipOffstage: false),
        findsOneWidget);
    expect(client.clearCalls, isEmpty);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(tester.widget<FilledButton>(check).onPressed, isNotNull);
    expect(find.byType(TargetVerificationPage), findsNothing);
    expect(client.targetOperations.pending, isNull);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  for (final (address, host, port, valid) in [
    ('download.example.net', 'download.example.net', 443, true),
    (
      'https://DOWNLOAD.example.net:8443/file?ref=one#tab',
      'download.example.net',
      8443,
      true
    ),
    ('[2001:0DB8:0:0:0:0:0:4]:9443', '2001:db8::4', 9443, true),
    ('store / update', 'store / update', 443, false),
  ]) {
    testWidgets('search continues into an unsubmitted check: $address',
        (tester) async {
      tester.view.physicalSize = const Size(393, 873);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final client = TargetEvidenceFixtureClient();
      addTearDown(client.targetOperations.dispose);
      await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.en,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: NetPilotTheme.data(),
              home: Scaffold(
                  body: TargetEvidencePage(
                      client: client,
                      profile: client.profile,
                      targetOperations: client.targetOperations,
                      verificationClient: _UnsentVerification(),
                      onOpenDiagnostics: () {},
                      onOpenConfiguration: () {},
                      connectionControlsBuilder: (_,
                              {required bool localOperationInProgress,
                              required bool compact}) =>
                          const SizedBox.shrink())))));
      await tester.pumpAndSettle();
      final search = find.byKey(const ValueKey('target-search-profile-a'));
      await tester.enterText(search, address);
      tester.testTextInput.hide();
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('target-list-empty')), findsOneWidget);
      final continuation = find.byKey(const Key('target-check-search'));
      expect(continuation, valid ? findsOneWidget : findsNothing);
      await tester.tap(valid
          ? continuation
          : find.byKey(const Key('target-open-verification')));
      await tester.pumpAndSettle();
      final field = find.byKey(const Key('verification-host'));
      expect(tester.widget<TextFormField>(field).controller!.text, host);
      expect(
          find.text('Port $port · Connection and certificate'), findsOneWidget);
      expect(find.text('Use current routing rules'), findsOneWidget);
      expect(client.targetOperations.pending, isNull);
      expect(client.clearCalls, isEmpty);
      if (!valid) {
        await tester.tap(find.byKey(const Key('verification-start')));
        await tester.pumpAndSettle();
        expect(find.text('Enter a valid domain, IP address, or HTTP(S) URL.'),
            findsOneWidget);
        expect(client.targetOperations.pending, isNull);
      }
      await tester.pageBack();
      await tester.pumpAndSettle();
      expect(tester.widget<TextField>(search).controller!.text, address);
      expect(find.byKey(const Key('target-list-empty')), findsOneWidget);
      expect(client.listReads, 1);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  for (final historical in [false, true]) {
    for (final sample in [
      (
        outcome: 'failed',
        original: 'DIRECT',
        cancelled: false,
        current: true,
        eligible: true
      ),
      (
        outcome: 'returned_connection',
        original: 'DIRECT',
        cancelled: false,
        current: true,
        eligible: true
      ),
      (
        outcome: 'unknown',
        original: 'DIRECT',
        cancelled: false,
        current: true,
        eligible: false
      ),
      (
        outcome: 'returned_connection',
        original: 'OTHER',
        cancelled: false,
        current: true,
        eligible: false
      ),
      (
        outcome: 'returned_connection',
        original: 'DIRECT',
        cancelled: true,
        current: true,
        eligible: false
      ),
      (
        outcome: 'returned_connection',
        original: 'DIRECT',
        cancelled: false,
        current: false,
        eligible: false
      ),
    ]) {
      testWidgets(
          'verification entry preserves diagnostic prefill without scoped authority (historical=$historical): $sample',
          (tester) async {
        final client = TargetEvidenceFixtureClient()
          ..firstDetails = targetFixturePage(
              details: true,
              scopeStatus: sample.current ? 'current' : 'retained',
              items: [
                TargetEvidenceItemView(
                    target: targetFixtureSummary(targetFixtureIdentity),
                    detail: targetFixtureDetail(
                        originalAdapter: sample.original,
                        destinationIp: '8.8.8.8',
                        dialOutcome: sample.outcome,
                        scopeIdentity: targetFixtureHash,
                        historical: historical,
                        cancelled: sample.cancelled))
              ]);
        addTearDown(client.targetOperations.dispose);
        await tester.pumpWidget(AppStringsScope(
            language: AppLanguage.en,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                theme: NetPilotTheme.data(),
                home: TargetDetailsPage(
                    client: client,
                    targetOperations: client.targetOperations,
                    verificationClient: _UnsentVerification(),
                    temporaryClient: _UnreadableTemporary(),
                    profile: client.profile,
                    target: targetFixtureIdentity,
                    connectionControlsBuilder: (_,
                            {required bool localOperationInProgress,
                            required bool compact}) =>
                        const SizedBox.shrink(),
                    onOpenDiagnostics: () {},
                    onChanged: (_) {},
                    isCurrentOwner: () => true))));
        await tester.pumpAndSettle();
        if (historical) {
          final observations = find.byKey(const Key('target-observations'));
          final scrollable = find
              .descendant(
                  of: find.byKey(const Key('target-details-scroll')),
                  matching: find.byType(Scrollable))
              .first;
          await tester.scrollUntilVisible(observations, 180,
              scrollable: scrollable);
          await Scrollable.ensureVisible(tester.element(observations),
              alignment: 0.2);
          await tester.pumpAndSettle();
          await tester.tap(observations.hitTestable());
          await tester.pumpAndSettle();
          final section = find.text('Adapter dial · Direct');
          await tester.scrollUntilVisible(section, 250, scrollable: scrollable);
          await Scrollable.ensureVisible(tester.element(section),
              alignment: 0.3);
          await tester.pumpAndSettle();
          await tester.tap(section);
          await tester.pumpAndSettle();
          expect(
              find.text('Historical attempt · excluded from current learning'),
              findsWidgets);
          expect(find.textContaining('does not establish current availability'),
              findsOneWidget);
          tester.state<ScrollableState>(scrollable).position.jumpTo(0);
          await tester.pumpAndSettle();
          expect(find.byKey(const Key('target-details-verify')).hitTestable(),
              findsOneWidget);
        }
        await tester.tap(find.byKey(const Key('target-details-verify')));
        await tester.pumpAndSettle();
        final editor = tester.widget<TargetVerificationPage>(
            find.byType(TargetVerificationPage));
        expect(editor.initialTarget, targetFixtureIdentity);
        // Retained read-only details can prefill a manual diagnostic. Old
        // learning epochs and paths cannot enable a new scoped routing action.
        expect(editor.allowComparisonReview, false);
        expect(
            editor.initialFixedDestinationIP, sample.eligible ? '8.8.8.8' : '');
        expect(editor.initialOriginalPath, sample.eligible ? 'DIRECT' : '');
        expect(client.targetOperations.pending, isNull);
        expect(client.clearCalls, isEmpty);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
      });
    }
  }
}
