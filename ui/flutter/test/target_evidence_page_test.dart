import 'package:netpilot/bridge/control_v1_enhancement_grants.dart';
import 'package:netpilot/rules/enhancement_grants_page.dart';
import 'target_enhancement_grant_test.dart' as grant_fixture;
import 'support/target_address_finder.dart';
import 'dart:async';
import 'dart:ui' show Tristate, SemanticsAction;
import 'package:fixnum/fixnum.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'support/enhancement_cache_fixtures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter/services.dart' show PlatformException, SystemChannels;
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_evidence_page.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/config/config_widgets.dart' show ConfigPage;
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/target_verification_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/diagnostics/diagnostics_page.dart';
import 'package:netpilot/diagnostics/runtime_session_scope.dart';
import 'package:netpilot/bridge/runtime_helpers.dart';
import 'package:netpilot/home/app_settings_sheet.dart';
import 'package:netpilot/home/home_dialogs.dart';
import 'package:netpilot/home/simple_home_page.dart';
import 'home_traffic_overview_test.dart' show trafficSnapshot;
import 'package:netpilot/design/experience_components.dart';
import 'package:netpilot/home/home_screen.dart';
import 'package:netpilot/home/home_shell.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_connection_controls.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'support/control_v1_test_support.dart';
import 'support/controller_owner.dart';
import 'support/product_test_fonts.dart';
import 'support/target_evidence_fixtures.dart';
import 'target_operation_coordinator_test.dart' show VerificationClient;
import 'ordinary_target_observation_page_test.dart'
    show ordinaryDetails, ordinaryEvent;

void main() {
  testWidgets(
      'target details copies the endpoint and reports clipboard refusal',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(360, 640);
    addTearDown(tester.view.reset);
    final writes = <String>[];
    var denied = false;
    final messenger = tester.binding.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'Clipboard.setData') {
        if (denied) throw PlatformException(code: 'denied');
        writes.add(call.arguments['text'] as String);
      }
      return null;
    });
    addTearDown(() =>
        messenger.setMockMethodCallHandler(SystemChannels.platform, null));
    await tester.pumpWidget(
        _app(TargetEvidenceFixtureClient(), details: true, scale: 1.3));
    await tester.pumpAndSettle();
    final button = find.byKey(const Key('target-copy-endpoint'));
    expect(find.byTooltip('Copy target'), findsOneWidget);
    expect(tester.getSize(button).shortestSide, greaterThanOrEqualTo(48));
    await tester.tap(button);
    await tester.pumpAndSettle();
    expect(writes, ['example.test:443']);
    expect(find.text('Target copied'), findsOneWidget);
    denied = true;
    await tester.tap(button);
    await tester.pumpAndSettle();
    expect(find.text('Could not copy target'), findsOneWidget);
    expect(writes, hasLength(1));
    denied = false;
    tester.view.physicalSize = const Size(1070, 760);
    await tester.pumpWidget(
        _app(TargetEvidenceFixtureClient(), inlineDetails: true, scale: 1.3));
    await tester.pumpAndSettle();
    await _tap(tester, targetAddressFinder('example.test:443'));
    expect(
        tester
            .widget<TargetDetailsPage>(find.byType(TargetDetailsPage))
            .embedded,
        isTrue);
    await _tap(tester, find.byKey(const Key('target-troubleshoot')));
    await _reveal(tester, button);
    expect(tester.getSize(button).shortestSide, greaterThanOrEqualTo(48));
    await tester.tap(button);
    await tester.pumpAndSettle();
    expect(writes, ['example.test:443', 'example.test:443']);
    expect(tester.takeException(), isNull);
  });

  for (final language in AppLanguage.values) {
    for (final scale in [1.0, 1.2, 1.3]) {
      testWidgets(
          'diagnosis selects one explicit action at $scale in ${language.name}',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = const Size(360, 800);
        addTearDown(tester.view.reset);
        const now = 1788830090000;
        final zh = language == AppLanguage.zh;
        final checks = VerificationClient();
        final opened = <String>[];
        final card = find.byKey(const Key('target-diagnosis'));
        for (final scenario in ['owner', 'unverified', 'verified', 'empty']) {
          final client = TargetEvidenceFixtureClient();
          client.firstDetails = switch (scenario) {
            'owner' || 'unverified' => ordinaryDetails([
                ordinaryEvent(
                  observedMs: now - 5,
                  uid: scenario == 'owner' ? 10042 : null,
                  outcome: 'deadline',
                  failure: 'timeout',
                  actual: 'Exit A',
                )
              ], now),
            'verified' =>
              targetFixturePage(details: true, scopeStatus: 'current', items: [
                TargetEvidenceItemView(
                    target: targetFixtureSummary(targetFixtureIdentity),
                    detail: targetFixtureDetail(level: 'http'))
              ]),
            _ => targetFixturePage(details: true, items: []),
          };
          await tester.pumpWidget(AppStringsScope(
              language: language,
              onLanguageChanged: (_) {},
              child: MaterialApp(
                  home: MediaQuery(
                      data: MediaQueryData(
                          textScaler: TextScaler.linear(scale),
                          disableAnimations: true),
                      child: TargetDetailsPage(
                        key: ValueKey(scenario),
                        troubleshooting: true,
                        nowUnixMs: now,
                        target: targetFixtureIdentity,
                        profile: client.profile,
                        client: client,
                        verificationClient: checks,
                        targetOperations: client.targetOperations,
                        connectionControlsBuilder: (_,
                                {required localOperationInProgress,
                                required compact}) =>
                            const SizedBox.shrink(),
                        onOpenDiagnostics: () {},
                        onChanged: (_) {},
                        isCurrentOwner: () => true,
                        resolveOwnerPackage: (event) async =>
                            event.uid == 10042 ? 'org.example.app' : null,
                        onOpenAppScope: opened.add,
                        onOpenEnhancementGrant: (_) => opened.add('routing'),
                      )))));
          await tester.pumpAndSettle();
          if (scenario == 'empty') {
            expect(card, findsNothing);
            continue;
          }
          await tester.ensureVisible(card);
          final action = find.descendant(
              of: card, matching: find.bySubtype<FilledButton>());
          expect(action, findsOneWidget);
          expect(tester.getSize(action).height, greaterThanOrEqualTo(48));
          final label = switch (scenario) {
            'owner' => zh ? '检查此应用的 VPN 范围' : 'Check this app’s VPN scope',
            'unverified' => zh ? '按当前规则复查' : 'Check under current rules',
            _ => zh ? '查看自动换线' : 'Review automatic rerouting',
          };
          expect(find.descendant(of: action, matching: find.text(label)),
              findsOneWidget);
          expect(
              find.descendant(
                  of: card,
                  matching: find.textContaining(
                      zh ? '无实测速率' : 'No measured transfer rate')),
              findsOneWidget);
          if (scenario != 'verified') {
            expect(
                find.descendant(
                    of: card,
                    matching: find.textContaining(zh ? '超时' : 'timed out')),
                findsOneWidget);
            expect(
                find.descendant(
                    of: card, matching: find.textContaining('Exit A')),
                findsOneWidget);
          } else {
            expect(
                find.descendant(
                    of: card, matching: find.textContaining('12 ms')),
                findsOneWidget);
          }
          if (scenario != 'unverified') await tester.tap(action);
          expect(checks.begins, 0);
          expect(tester.takeException(), isNull);
        }
        expect(opened, ['org.example.app', 'routing']);
      });
    }
  }

  setUpAll(loadProductTestFonts);
  for (final reduced in [false, true]) {
    testWidgets(
        'List to Path map releases search, returns to the top and preserves toolbar height (reduced: $reduced)',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(1070, 760);
      addTearDown(tester.view.reset);
      final client = TargetEvidenceFixtureClient();
      addTearDown(client.targetOperations.dispose);
      client.firstList = targetFixturePage(profile: client.profile, items: [
        for (var i = 0; i < 40; i++)
          TargetEvidenceItemView(
              target: targetFixtureSummary(TargetIdentityView(
                  kind: 'domain',
                  value: 'row-$i.example',
                  port: 443,
                  protocol: 'tcp',
                  family: 'any'))),
      ]);
      await tester
          .pumpWidget(_app(client, inlineDetails: true, reduceMotion: reduced));
      await tester.pumpAndSettle();
      final search = find.byKey(ValueKey('target-search-${client.profile.id}'));
      final focus = tester.widget<TextField>(search).focusNode!;
      await tester.showKeyboard(search);
      await tester.pumpAndSettle();
      final records = tester
          .widget<CustomScrollView>(find.byKey(const Key('target-list-scroll')))
          .controller!;
      records.jumpTo(80);
      await tester.pump();
      expect(focus.hasFocus, isTrue);
      final toggle = find.byKey(const Key('target-toggle-spatial'));
      final height = tester.getSize(search).height;
      expect(tester.getSize(toggle).height, greaterThanOrEqualTo(48));
      await tester
          .tap(find.descendant(of: toggle, matching: find.text('Path map')));
      await tester.pump();
      expect(focus.hasFocus, isFalse);
      if (!reduced) {
        await tester.pump(const Duration(milliseconds: 90));
        expect(records.offset, inExclusiveRange(0, 80));
      } else {
        expect(records.offset, 0);
      }
      await tester.pumpAndSettle();
      expect(records.offset, 0);
      expect(find.byKey(const Key('target-access-path-map')), findsOneWidget);
      expect(tester.getSize(search).height, height);
      await tester
          .tap(find.descendant(of: toggle, matching: find.text('List')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('target-access-path-map')), findsNothing);
      expect(tester.getSize(search).height, height);
      expect(client.listReads, 1);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  for (final size in [
    const Size(360, 640),
    const Size(393, 873),
    const Size(844, 390),
    const Size(1070, 760),
    const Size(1280, 800),
  ]) {
    for (final scale in [1.0, 1.3, 2.0]) {
      testWidgets('target paging keeps viewport-lazy rows at $size $scale',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = size;
        addTearDown(tester.view.reset);
        final client = TargetEvidenceFixtureClient();
        addTearDown(client.targetOperations.dispose);
        String host(int index) =>
            'target-${index.toString().padLeft(2, '0')}.example';
        final items = [
          for (var i = 0; i < 48; i++)
            TargetEvidenceItemView(
              target: targetFixtureSummary(TargetIdentityView(
                kind: 'domain',
                value: host(i),
                port: 443,
                protocol: 'tcp',
                family: 'any',
              )),
            ),
        ];
        client.firstList = targetFixturePage(
            profile: client.profile,
            items: items.take(40).toList(),
            total: items.length,
            complete: false);
        client.continuation = targetFixturePage(
            profile: client.profile,
            items: items.skip(40).toList(),
            total: items.length,
            offset: 40);
        await tester
            .pumpWidget(_app(client, scale: scale, preferRecentProblems: true));
        await tester.pumpAndSettle();
        final records = find.byKey(const Key('target-list-scroll'));
        final scrollable = find
            .descendant(of: records, matching: find.byType(Scrollable))
            .first;
        Finder row(int index) =>
            find.byKey(ValueKey('target-domain-${host(index)}:443-tcp-any'));
        expect(find.bySemanticsIdentifier('netpilot.activity.records'),
            findsOneWidget);
        final note = find.byKey(const Key('target-recent-problems-fallback'));
        await tester.scrollUntilVisible(note, 160, scrollable: scrollable);
        expect(note.hitTestable(), findsOneWidget);
        expect(
            find.ancestor(of: note, matching: find.byType(ExperienceInfoStrip)),
            findsOneWidget);
        await tester.scrollUntilVisible(row(0), 180, scrollable: scrollable);
        expect(row(0), findsOneWidget);
        expect(row(39), findsNothing);
        if (size.width >= 1070 && scale == 1.0) {
          expect(tester.getTopLeft(row(0)).dy, tester.getTopLeft(row(1)).dy);
          expect(tester.getTopLeft(row(0)).dx,
              lessThan(tester.getTopLeft(row(1)).dx));
        }
        final more = find.byKey(const Key('target-load-more'));
        await tester.scrollUntilVisible(more.hitTestable(), 240,
            maxScrolls: 80, scrollable: scrollable);
        await tester.pumpAndSettle();
        expect(row(0), findsNothing);
        final position = tester.state<ScrollableState>(scrollable).position;
        final seen = position.pixels;
        await tester.tap(more);
        await tester.pumpAndSettle();
        expect(client.nextCalls, hasLength(1));
        expect(position.pixels, closeTo(seen, 1));
        await tester.scrollUntilVisible(row(47).hitTestable(), 220,
            scrollable: scrollable);
        await tester.pumpAndSettle();
        expect(row(47).hitTestable(), findsOneWidget);
        expect(row(0), findsNothing);
        expect(tester.takeException(), isNull);
      });
    }
  }
  for (final pending in [false, true]) {
    testWidgets(
        pending
            ? 'wide Access pins the active receipt through filters and releases it after acknowledgement'
            : 'wide Access selects A, follows a filter to B, and removes all detail actions at zero matches',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(1070, 760);
      addTearDown(tester.view.reset);
      final client = TargetEvidenceFixtureClient();
      final ops = client.targetOperations;
      addTearDown(ops.dispose);
      const a = targetFixtureIdentity, b = targetFixtureOther;
      client.firstList = targetFixturePage(items: [
        for (final target in [b, a])
          TargetEvidenceItemView(target: targetFixtureSummary(target)),
      ]);
      await tester.pumpWidget(_app(client, inlineDetails: true));
      await tester.pumpAndSettle();
      final rowA =
          find.byKey(const ValueKey('target-domain-example.test:443-tcp-any'));
      final rowB =
          find.byKey(const ValueKey('target-ipv6-[2001:db8::1]:8443-udp-ipv6'));
      final detail = find.byType(TargetDetailsPage);
      final search = find.byKey(const ValueKey('target-search-profile-a'));
      await tester.tap(rowA);
      await tester.pumpAndSettle();
      expect(tester.widget<TargetDetailsPage>(detail).target, a);
      if (pending) {
        final command = TargetClearCommandView(
            profileId: client.profile.id,
            configurationRevision: targetFixtureHash,
            scopeIdentitySha256: targetFixtureHash,
            scopeEpoch: 7,
            target: a,
            targetEpoch: 1);
        await ops.store!.create(
            'pti1_empty',
            PendingTargetOperationView.clear(
                command: command,
                handle: client.prepareClear(command),
                profileDisplayName: 'Daily'));
        await ops.refresh();
        await tester.pumpAndSettle();
      }
      await tester.enterText(search, 'db8');
      await tester.pumpAndSettle();
      expect(rowA, findsNothing);
      expect(rowB, findsOneWidget);
      expect(tester.widget<TargetDetailsPage>(detail).target, pending ? a : b);
      if (pending) {
        final data = tester.getSemantics(rowB).getSemanticsData();
        expect(data.flagsCollection.isEnabled, Tristate.isFalse);
        expect(data.hasAction(SemanticsAction.tap), isFalse);
        await tester.tap(rowB);
        await tester.pump();
        expect(tester.widget<TargetDetailsPage>(detail).target, a);
        expect(find.text('Processing example.test:443'), findsOneWidget);
        await _tap(tester, find.text('Path map'));
        final mapOpen = find.byKey(const Key('access-map-open'));
        await _reveal(tester, mapOpen);
        final mapData = tester.getSemantics(mapOpen).getSemanticsData();
        expect(mapData.flagsCollection.isEnabled, Tristate.isFalse);
        expect(mapData.hasAction(SemanticsAction.tap), isFalse);
        final mapTarget = find.byKey(const ValueKey(('access-map-target', b)));
        final targetData = tester.getSemantics(mapTarget).getSemanticsData();
        expect(targetData.flagsCollection.isEnabled, Tristate.isFalse);
        expect(targetData.hasAction(SemanticsAction.tap), isFalse);
        await _tap(tester, find.text('List'));
        expect(tester.widget<TargetDetailsPage>(detail).target, a);
        await tester.tap(find.text('View operation result'));
        await tester.pumpAndSettle();
        expect(find.byKey(const Key('pending-outcome-target')), findsOneWidget);
        expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
            findsOneWidget);
        expect(client.clearCalls, isEmpty);
        await tester.binding.handlePopRoute();
        await tester.pumpAndSettle();
      }
      await tester.enterText(search, 'missing');
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('target-list-empty')), findsOneWidget);
      if (pending) {
        expect(tester.widget<TargetDetailsPage>(detail).target, a);
        await ops.dismissReviewed(ops.snapshot!);
        await tester.pumpAndSettle();
      }
      expect(detail, findsNothing);
      expect(find.byKey(const Key('target-details-verify')), findsNothing);
      expect(tester.getSize(find.byKey(const Key('target-list-scroll'))).width,
          1070);
      expect(tester.takeException(), isNull);
    });
  }

  for (final mode in [
    'shared',
    'snapshot',
    'network changed',
    'truncated',
    'partial',
    'standalone'
  ]) {
    testWidgets('Access scope notice follows the $mode detail source',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(1070, 760);
      addTearDown(tester.view.reset);
      final client = TargetEvidenceFixtureClient();
      addTearDown(client.targetOperations.dispose);
      client.firstDetails = targetFixturePage(
          details: true,
          snapshot: mode == 'shared' ? 'snapshot-a' : 'snapshot-detail',
          snapshotUnixMs: mode == 'shared' ? 1788830090000 : 1788830160000,
          scopeStatus:
              mode == 'network changed' ? 'network_changed' : 'retained',
          complete: mode != 'partial',
          retention: mode != 'truncated'
              ? null
              : const TargetRetentionView(
                  targetLimit: 256,
                  targetPathLimit: 256,
                  eventsPerTargetPathLimit: 8,
                  rawEventLimit: 128,
                  capacitySaturated: false,
                  historyTrimmed: true,
                  rawRetentionSaturated: false,
                  retainedScopeOnly: true));
      await tester.pumpWidget(
          _app(client, details: mode == 'standalone', inlineDetails: true));
      await tester.pumpAndSettle();
      if (mode != 'standalone') {
        await _tap(tester, targetAddressFinder('example.test:443'));
      }
      final details = find.byType(TargetDetailsPage);
      await tester.scrollUntilVisible(
          find.byKey(const Key('target-observations')), 180,
          scrollable: find
              .descendant(of: details, matching: find.byType(Scrollable))
              .first);
      final scope = find.byKey(const Key('target-scope-message'));
      expect(
          find.descendant(of: details, matching: scope),
          ['network changed', 'standalone'].contains(mode)
              ? findsOneWidget
              : findsNothing);
      final capture = find.descendant(
          of: details,
          matching: find.byKey(const Key('target-detail-capture')));
      expect(
          capture,
          ['snapshot', 'truncated', 'partial'].contains(mode)
              ? findsOneWidget
              : findsNothing);
      if (mode == 'snapshot') {
        expect(find.text('Network unverified'), findsOneWidget);
        expect(find.byTooltip('snapshot-detail'), findsOneWidget);
      }
      if (mode == 'truncated') {
        expect(
            find.descendant(
                of: details,
                matching:
                    find.textContaining('Capacity limits or history trimming')),
            findsOneWidget);
      }
      if (mode == 'partial') {
        expect(
            find.descendant(
                of: details,
                matching: find.text('More detail records are available.')),
            findsOneWidget);
      }
      if (mode == 'network changed') {
        expect(
            find.descendant(
                of: details,
                matching: find.text(
                    'These records do not describe the current network.')),
            findsOneWidget);
      }
      if (mode != 'standalone') {
        expect(
            find.descendant(
                of: find.byKey(const Key('target-list-scroll')),
                matching: scope),
            findsOneWidget);
      }
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('AeroGrid access selects evidence in the same wide workspace',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1070, 760);
    addTearDown(tester.view.reset);
    final client = TargetEvidenceFixtureClient();
    const second = TargetIdentityView(
      kind: 'domain',
      value: 'www.baidu.com',
      port: 443,
      protocol: 'tcp',
      family: 'any',
    );
    client.firstList = targetFixturePage(profile: client.profile, items: [
      for (final target in [targetFixtureIdentity, second])
        TargetEvidenceItemView(target: targetFixtureSummary(target)),
    ]);
    final navigation = AccessNavigation();
    final dnsHosts = <String>[];
    const preview = Key('aerogrid-access-preview');
    await tester.pumpWidget(RepaintBoundary(
      key: preview,
      child: _app(client,
          inlineDetails: true,
          verificationClient: VerificationClient(),
          navigation: navigation,
          onOpenDnsDiagnostics: dnsHosts.add,
          language: AppLanguage.zh),
    ));
    await tester.pumpAndSettle();
    final list = find.byKey(const Key('target-list-scroll'));
    final detail = find.byType(TargetDetailsPage);
    expect(detail, findsNothing);
    expect(client.detailReads, 0);
    final search = find.byKey(ValueKey('target-search-${client.profile.id}'));
    final first = targetAddressFinder('example.test:443');
    expect(tester.getRect(search).right, lessThan(tester.getRect(first).left));
    expect(find.widgetWithText(TextButton, 'DNS 解析').hitTestable(),
        findsOneWidget);
    await _tap(tester, find.byKey(const Key('target-open-dns-diagnostics')));
    expect(dnsHosts, ['']);
    await _tap(tester, first);
    expect(detail, findsOneWidget);
    expect(find.byKey(const Key('target-open-verification')), findsNothing);
    expect(
        find.descendant(
            of: detail, matching: find.byKey(const Key('target-close-detail'))),
        findsOneWidget);
    await _tap(tester, find.byKey(const Key('target-open-dns-diagnostics')));
    expect(dnsHosts.last, 'example.test');
    await _tap(tester, find.byKey(const Key('target-close-detail')));
    expect(detail, findsNothing);
    expect(client.listReads, 1);
    expect(tester.getRect(search).right, lessThan(tester.getRect(first).left));
    await _tap(tester, first);
    expect(tester.widget<TargetDetailsPage>(detail).embedded, isTrue);
    expect(tester.getRect(list).right, lessThan(tester.getRect(detail).left));
    expect(find.byKey(const Key('target-open-dns-diagnostics')).hitTestable(),
        findsOneWidget);
    await _tap(
        tester,
        find.descendant(
            of: list, matching: targetAddressFinder('www.baidu.com:443')));
    expect(tester.widget<TargetDetailsPage>(detail).target, second);
    expect(client.listReads, 1);
    expect(client.clearCalls, isEmpty);
    await _tap(tester, find.byKey(const Key('target-open-dns-diagnostics')));
    expect(dnsHosts, ['', 'example.test', 'www.baidu.com']);
    final header = find.byKey(const ValueKey('target-evidence-hop-1'));
    expect(header, findsOneWidget);
    expect(
        find.descendant(
            of: detail, matching: targetAddressFinder('www.baidu.com:443')),
        findsOneWidget);
    expect(find.byKey(const Key('target-details-verify')).hitTestable(),
        findsOneWidget);
    expect(tester.takeException(), isNull);
    await expectLater(find.byKey(preview),
        matchesGoldenFile('goldens/aerogrid_access_wide.png'));

    tester.view.physicalSize = const Size(900, 760);
    await tester.pumpAndSettle();
    expect(header, findsOneWidget);
    expect(tester.getRect(list).right, lessThan(tester.getRect(header).left));
    expect(find.byKey(const Key('target-close-detail')).hitTestable(),
        findsOneWidget);
    expect(find.text('系统诊断').hitTestable(), findsOneWidget);
    expect(find.text('DNS 解析').hitTestable(), findsOneWidget);
    expect(find.byKey(const Key('target-details-verify')).hitTestable(),
        findsOneWidget);
    expect(navigation.closeCurrentView(), isTrue);
    await tester.pumpAndSettle();
    expect(detail, findsNothing);
    expect(navigation.closeCurrentView(), isFalse);
    expect(client.listReads, 1);
    await tester.pumpWidget(const SizedBox.shrink());
    expect(navigation.closeCurrentView(), isFalse);
    expect(tester.takeException(), isNull);
  });
  for (final width in [720.0, 800.0, 1070.0]) {
    testWidgets(
        'Home opens the affected target before Access replies with a saved filter at ${width}dp',
        (tester) async {
      tester.view.physicalSize = Size(width, 1000);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      MockBridge.reset();
      final client = TargetEvidenceFixtureClient();
      final host = _TargetHost()..fixture = client;
      final bridge = testNetPilotBridge(controlV1Client: host);
      final saved =
          await bridge.saveProfile(sampleConfig, sourceName: 'affected.yaml');
      MockBridge.startTunnelSnapshot(saved.profileId);
      final controller = _AffectedTrafficController(bridge: bridge);
      await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.en,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: NetPilotTheme.data(),
              home: HomeScreen(controllerFactory: () => controller))));
      await tester.pumpAndSettle();
      client.profile = controller.state.profile!;
      const a = targetFixtureIdentity, b = targetFixtureOther;
      final first = targetFixturePage(
          profile: client.profile,
          revision: controller.state.runtimeConfig!.configurationRevision,
          items: [
            for (final target in [b, a])
              TargetEvidenceItemView(target: targetFixtureSummary(target)),
          ]);
      client.firstList = first;
      await tester.tap(find.bySemanticsIdentifier('netpilot.nav.activity'));
      await tester.pumpAndSettle();
      final search = find.byKey(ValueKey('target-search-${saved.profileId}'));
      await tester.enterText(search, b.value);
      await tester.pumpAndSettle();
      expect(tester.widget<TextField>(search).controller!.text, b.value);
      await tester.tap(find.bySemanticsIdentifier('netpilot.nav.home'));
      await tester.pumpAndSettle();
      final gate = client.listWait = Completer<TargetEvidencePageView>();
      final problem = find.byWidgetPredicate((w) =>
          w is Semantics && w.properties.hint == 'Open the affected target');
      await tester.scrollUntilVisible(problem, 200,
          scrollable: find
              .descendant(
                  of: find.byType(SimpleHomePage),
                  matching: find.byType(Scrollable))
              .first);
      await tester.ensureVisible(problem);
      await tester.pumpAndSettle();
      expect(problem.hitTestable(), findsOneWidget);
      await tester.tap(problem);
      await tester.pumpAndSettle();
      final detail = find.byType(TargetDetailsPage);
      expect(detail.hitTestable(), findsOneWidget);
      expect(tester.widget<TargetDetailsPage>(detail).target, a);
      // Toolbar navigation leaves the full application width for the panes.
      if (width == 720) {
        expect(tester.widget<TargetDetailsPage>(detail).embedded, isFalse);
        expect(controller.state.route, HomeRoute.home);
      } else {
        expect(tester.widget<TargetDetailsPage>(detail).embedded, isTrue);
        expect(tester.widget<TextField>(search).controller!.text, isEmpty);
      }
      gate.complete(first);
      await tester.pumpAndSettle();
      expect(tester.widget<TargetDetailsPage>(detail).target, a);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  for (final priorProfile in [true, false]) {
    testWidgets(
        'List and Path map allow the same accessible read beside an unrelated pending receipt (prior profile: $priorProfile)',
        (tester) async {
      tester.view.physicalSize = const Size(1070, 880);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final client = TargetEvidenceFixtureClient();
      final ops = client.targetOperations;
      addTearDown(ops.dispose);
      final command = TargetClearCommandView(
          profileId: priorProfile ? 'old-profile' : client.profile.id,
          configurationRevision: targetFixtureHash,
          scopeIdentitySha256: targetFixtureHash,
          scopeEpoch: 7,
          target: targetFixtureOther,
          targetEpoch: 1);
      final pending = PendingTargetOperationView.clear(
          command: command,
          handle: client.prepareClear(command),
          profileDisplayName: 'Receipt owner');
      await ops.store!.create('pti1_empty', pending);
      await ops.refresh();
      const otherRow = TargetIdentityView(
          kind: 'domain',
          value: 'another.test',
          port: 443,
          protocol: 'tcp',
          family: 'any');
      client.firstList = targetFixturePage(items: [
        for (final target in [otherRow, targetFixtureIdentity])
          TargetEvidenceItemView(target: targetFixtureSummary(target)),
      ]);
      await tester.pumpWidget(_app(client, inlineDetails: true));
      await tester.pumpAndSettle();
      final detail = find.byType(TargetDetailsPage);
      final row =
          find.byKey(const ValueKey('target-domain-example.test:443-tcp-any'));
      Future<void> activate(Finder control) async {
        await _reveal(tester, control);
        final node = tester.getSemantics(control);
        expect(
            node.getSemanticsData().flagsCollection.isEnabled, Tristate.isTrue);
        expect(node.getSemanticsData().hasAction(SemanticsAction.tap), isTrue);
        tester.binding.renderViews.first.owner!.semanticsOwner!
            .performAction(node.id, SemanticsAction.tap);
        await tester.pumpAndSettle();
      }

      await activate(row);
      expect(tester.widget<TargetDetailsPage>(detail).target,
          targetFixtureIdentity);
      expect(find.text('Target selection is paused.'), findsNothing);
      await _tap(tester, find.text('Path map'));
      final map = find.byKey(const Key('target-access-path-map'));
      final node = find.descendant(
          of: map,
          matching: find.byKey(
              const ValueKey(('access-map-target', targetFixtureIdentity))));
      await activate(node);
      final open = find.byKey(const Key('access-map-open'));
      await activate(open);
      expect(tester.widget<TargetDetailsPage>(detail).target,
          targetFixtureIdentity);
      expect(find.text('Target selection is paused.'), findsNothing);
      expect(ops.pending!.facts, pending.facts);
      expect(client.clearCalls, isEmpty);
      expect(tester.takeException(), isNull);
    });
  }

  for (final closeFromHeader in [true, false]) {
    testWidgets(
        'inline Access keeps the inspected target across folds and returns to the same list (header $closeFromHeader)',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(860, 740);
      addTearDown(tester.view.reset);
      final client = TargetEvidenceFixtureClient();
      final navigation = AccessNavigation();
      await tester.pumpWidget(
          _app(client, inlineDetails: true, navigation: navigation));
      await tester.pumpAndSettle();
      final row =
          find.byKey(const ValueKey('target-domain-example.test:443-tcp-any'));
      final list = find.byKey(const Key('target-list-scroll'));
      final detail = find.byType(TargetDetailsPage);
      final search = find.byKey(const Key('target-search-profile-a'));
      await tester.enterText(search, 'example');
      await tester.pumpAndSettle();
      await _tap(tester, row);
      final listState = tester.element(list);
      final detailState = tester.state(detail);
      final reads = client.detailReads;
      for (final width in [380.0, 860.0, 360.0]) {
        tester.view.physicalSize = Size(width, 740);
        await tester.pumpAndSettle();
        expect(detail.hitTestable(), findsOneWidget);
        expect(tester.state(detail), same(detailState));
        expect(tester.widget<TargetDetailsPage>(detail).target,
            targetFixtureIdentity);
        expect(list, width >= 760 ? findsOneWidget : findsNothing);
        expect(find.byKey(const Key('target-close-detail')).hitTestable(),
            findsOneWidget);
        expect(tester.takeException(), isNull);
      }
      if (closeFromHeader) {
        await _tap(tester, find.byKey(const Key('target-close-detail')));
      } else {
        expect(navigation.closeCurrentView(), isTrue);
        await tester.pumpAndSettle();
      }
      expect(detail, findsNothing);
      expect(tester.element(list), same(listState));
      expect(tester.widget<TextField>(search).controller!.text, 'example');
      expect(navigation.closeCurrentView(), isFalse);
      expect(client.detailReads, reads);
      expect(client.listReads, 1);
    });
  }

  testWidgets('folded visit keeps the same open details and selection',
      (t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(900, 980);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    final client = TargetEvidenceFixtureClient();
    await t.pumpWidget(_app(client));
    await t.pumpAndSettle();
    final row = find.byWidgetPredicate((w) =>
        w.key is ValueKey<String> &&
        (w.key as ValueKey<String>).value.startsWith('target-domain-'));
    await _tap(t, row.first);
    expect(find.byKey(const Key('visit-companion-list')), findsOneWidget);
    final state = t.state(find.byType(TargetDetailsPage));
    final target =
        t.widget<TargetDetailsPage>(find.byType(TargetDetailsPage)).target;
    t.view.physicalSize = const Size(380, 800);
    await t.pumpAndSettle();
    expect(find.byKey(const Key('visit-companion-list')), findsNothing);
    expect(t.state(find.byType(TargetDetailsPage)), same(state));
    t.view.physicalSize = const Size(900, 980);
    await t.pumpAndSettle();
    expect(t.widget<TargetDetailsPage>(find.byType(TargetDetailsPage)).target,
        target);
    expect(t.state(find.byType(TargetDetailsPage)), same(state));
    await t.pumpWidget(const SizedBox());
  });

  for (final language in AppLanguage.values) {
    for (final (size, scale) in [
      (const Size(393, 873), 1.0),
      (const Size(360, 640), 2.0),
      (const Size(844, 390), 1.0),
      (const Size(1070, 760), 1.0),
    ]) {
      testWidgets(
          'access workspace keeps records, pending review and Stop usable ${language.name} $size $scale',
          (tester) async {
        tester.view.physicalSize = size;
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        MockBridge.reset();
        final client = TargetEvidenceFixtureClient()
          ..queryState = common.MutationState.MUTATION_STATE_UNKNOWN;
        final command = TargetClearCommandView(
            profileId: client.profile.id,
            configurationRevision: targetFixtureHash,
            scopeIdentitySha256: targetFixtureHash,
            scopeEpoch: 7,
            target: targetFixtureIdentity,
            targetEpoch: 1);
        final intent = PendingTargetOperationView.clear(
            command: command,
            handle: client.prepareClear(command),
            profileDisplayName: 'Prior configuration');
        final host = _TargetHost(
          scopedReadUnixMs: size.width >= 1000 ? 1700000000000 : null,
        )..fixture = client;
        await host.intentStore.create('pti1_empty', intent);
        final bridge = testNetPilotBridge(controlV1Client: host);
        final saved =
            await bridge.saveProfile(sampleConfig, sourceName: 'Daily.yaml');
        MockBridge.startTunnelSnapshot(saved.profileId);
        // The shell shows VPN uptime. Advance it only on tester pumps, so a
        // slow golden comparison cannot change the seconds on the next frame.
        final controller = HomeController(
            bridge: bridge,
            tunnelSampleClock: tester.binding.clock.stopwatch());
        await tester.pumpWidget(AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                theme: NetPilotTheme.data(),
                builder: (context, child) => MediaQuery(
                    data: MediaQuery.of(context)
                        .copyWith(textScaler: TextScaler.linear(scale)),
                    child: child!),
                home: RepaintBoundary(
                    key: const Key('access-workspace-preview'),
                    child: HomeScreen(controllerFactory: () => controller)))));
        // This can be the first case in an isolated golden run. Wait for
        // the actual terrain asset instead of depending on an earlier test.
        await precacheReliefBackground(tester);
        await tester.pumpAndSettle();
        client.profile = controller.state.workspace.profile!;
        client.firstList = targetFixturePage(profile: client.profile, items: [
          for (var n = 0; n < 4; n++)
            TargetEvidenceItemView(
                target: targetFixtureSummary(TargetIdentityView(
                    kind: 'domain',
                    value: 'download$n.example',
                    port: 443,
                    protocol: 'tcp',
                    family: 'any')))
        ]);
        await tester.tap(find.bySemanticsIdentifier('netpilot.nav.activity'));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
        final pending = find.byKey(const Key('pending-target-operation'));
        final stop = find.bySemanticsIdentifier('netpilot.stop_tunnel');
        expect(pending.hitTestable(), findsOneWidget);
        expect(stop.hitTestable(), findsOneWidget);
        final view = find.byKey(const Key('target-toggle-spatial'));
        if (scale == 1) {
          final map = find.byKey(const Key('target-access-path-map'));
          final listMode = find.descendant(
              of: view,
              matching: find.text(language == AppLanguage.zh ? '列表' : 'List'));
          final mapMode = find.descendant(
              of: view,
              matching:
                  find.text(language == AppLanguage.zh ? '线路图' : 'Path map'));
          expect(map, findsNothing);
          await _tap(tester, mapMode);
          await _reveal(tester, map);
          expect(map, findsOneWidget);
          await _tap(tester, listMode);
          expect(find.byKey(const Key('target-access-path-map')), findsNothing);
        } else {
          expect(view, findsNothing);
        }
        if (scale == 1 && size.height > 440) {
          expect(targetAddressFinder('download2.example:443').hitTestable(),
              findsOneWidget,
              reason:
                  'Three actual records must be visible with the full shell and unresolved operation.');
          await expectLater(
              find.byKey(const Key('access-workspace-preview')),
              matchesGoldenFile(size.width >= 600
                  ? 'goldens/access_workspace_fold_${language.name}.png'
                  : 'goldens/access_workspace_${language.name}.png'));
        }
        final master = find
            .descendant(
              of: find.byKey(const Key('target-list-scroll')),
              matching: find.byType(Scrollable),
            )
            .first;
        tester.state<ScrollableState>(master).position.jumpTo(0);
        await tester.pumpAndSettle();
        await _tap(tester, find.byKey(const Key('target-list-filters')));
        expect(stop.hitTestable(), findsOneWidget);
        await _tap(tester, find.text('UDP'));
        await _reveal(tester, find.byKey(const Key('target-list-empty')));
        expect(stop.hitTestable(), findsOneWidget);
        expect(host.intentStore.value.intent!.facts, intent.facts);
        expect(client.clearCalls, isEmpty);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
      });
    }
  }

  testWidgets(
      'production startup shows an old-profile intent globally and only exact terminal acknowledgement removes it',
      (tester) async {
    MockBridge.reset();
    final client = TargetEvidenceFixtureClient()
      ..queryState = common.MutationState.MUTATION_STATE_UNKNOWN;
    final oldCommand = TargetClearCommandView(
        profileId: client.profile.id,
        configurationRevision: targetFixtureHash,
        scopeIdentitySha256: targetFixtureHash,
        scopeEpoch: 7,
        target: targetFixtureIdentity,
        targetEpoch: 1);
    final oldIntent = PendingTargetOperationView.clear(
        command: oldCommand,
        handle: client.prepareClear(oldCommand),
        profileDisplayName: 'Previous profile');
    final host = _TargetHost()..fixture = client;
    await host.intentStore.create('pti1_empty', oldIntent);
    final bridge = testNetPilotBridge(controlV1Client: host);
    final saved =
        await bridge.saveProfile(sampleConfig, sourceName: 'current.yaml');
    MockBridge.startTunnelSnapshot(saved.profileId);
    final controller = HomeController(bridge: bridge);
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: HomeScreen(controllerFactory: () => controller))));
    await tester.pumpAndSettle();
    expect(controller.state.workspace.profile!.id, isNot(oldIntent.profileId));
    expect(controller.targetOperations!.pending!.facts, oldIntent.facts);
    expect(client.queryCalls.single.$1.profileId, oldIntent.profileId);
    expect(
        client.queryCalls.single.$2.toProto(), oldIntent.clearHandle.toProto());
    expect(client.clearCalls, isEmpty);
    final card = find.byKey(const Key('pending-target-operation'));
    expect(card, findsOneWidget);
    expect(find.textContaining('Previous profile'), findsNothing);
    expect(
        find.descendant(
            of: card, matching: find.textContaining(oldIntent.target.value)),
        findsOneWidget);
    await tester.tap(find.descendant(of: card, matching: find.text('Review')));
    await tester.pumpAndSettle();
    await _tap(tester, find.byKey(const Key('pending-outcome-details')));
    expect(find.textContaining('Previous profile'), findsOneWidget);
    await _tap(tester, find.byKey(const Key('pending-outcome-details')));
    expect(find.byKey(const Key('pending-target-dismiss')), findsNothing);
    expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
        findsOneWidget);
    client.queryState = common.MutationState.MUTATION_STATE_COMMITTED;
    await tester.tap(find.text('Check result'));
    await tester.pumpAndSettle();
    expect(
        find.textContaining('does not establish website or download recovery'),
        findsOneWidget);
    expect(host.intentStore.value.intent!.facts, oldIntent.facts);
    await tester.tap(find.byKey(const Key('pending-target-dismiss')));
    await tester.pumpAndSettle();
    expect(host.intentStore.value.intent, isNull);
    expect(card, findsNothing);
    expect(client.clearCalls, isEmpty);
    expect(client.queryCalls, hasLength(2));
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'unavailable recovery storage blocks clear and offers a read-only retry',
      (tester) async {
    final client = TargetEvidenceFixtureClient();
    final store = _UnavailableStore();
    final coordinator = TargetOperationCoordinator(
        store: store, clearClient: client, verificationClient: null);
    addTearDown(coordinator.dispose);
    await coordinator.refresh();
    await tester
        .pumpWidget(_app(client, details: true, operations: coordinator));
    await tester.pumpAndSettle();
    expect(find.text('Operation record unavailable'), findsOneWidget);
    await _tap(tester, find.byKey(const Key('target-troubleshoot')));
    await _reveal(tester, find.byKey(const Key('target-clear')));
    expect(
        tester
            .widget<OutlinedButton>(find.byKey(const Key('target-clear')))
            .onPressed,
        isNull);
    store.unavailable = false;
    await _tap(tester, find.text('Retry'));
    await _reveal(tester, find.byKey(const Key('target-clear')));
    expect(
        tester
            .widget<OutlinedButton>(find.byKey(const Key('target-clear')))
            .onPressed,
        isNotNull);
    expect(client.clearCalls, isEmpty);
    expect(client.queryCalls, isEmpty);
    expect(store.value.intent, isNull);
  });

  testWidgets(
      'a locally aborted clear is explicitly marked not sent and can end tracking safely',
      (tester) async {
    final client = TargetEvidenceFixtureClient();
    var ownerCurrent = true;
    final store = _OwnerChangeStore(() => ownerCurrent = false);
    final coordinator = TargetOperationCoordinator(
        store: store, clearClient: client, verificationClient: null);
    addTearDown(coordinator.dispose);
    await coordinator.refresh();
    final command = TargetClearCommandView(
        profileId: client.profile.id,
        configurationRevision: targetFixtureHash,
        scopeIdentitySha256: targetFixtureHash,
        scopeEpoch: 7,
        target: targetFixtureIdentity,
        targetEpoch: 1);
    await expectLater(
        coordinator.clear(command,
            profileDisplayName: 'previous profile',
            isCurrentOwner: () => ownerCurrent),
        throwsStateError);
    await tester
        .pumpWidget(_app(client, details: true, operations: coordinator));
    await tester.pumpAndSettle();
    expect(find.text('Operation was not sent'), findsOneWidget);
    await _tap(tester, find.text('Review'));
    expect(find.textContaining('The request was not sent'), findsOneWidget);
    expect(find.byKey(const Key('pending-target-dismiss')), findsOneWidget);
    await tester.tap(find.byKey(const Key('pending-target-dismiss')));
    await tester.pumpAndSettle();
    expect(coordinator.pending, isNull);
    expect(store.value.intent, isNull);
    expect(client.clearCalls, isEmpty);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'Access opens a historical target offline and explicitly navigates to all profile grants in ${language.name}',
        (tester) async {
      final zh = language == AppLanguage.zh;
      const frame = Key('historical-target-grant-frame');
      tester.view.physicalSize = const Size(393, 873);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      MockBridge.reset();
      final host = _HistoricalGrantHost();
      final bridge = testNetPilotBridge(controlV1Client: host);
      final saved =
          await bridge.saveProfile(sampleConfig, sourceName: 'historical.yaml');
      final client = TargetEvidenceFixtureClient();
      host.fixture = client;
      final controller = HomeController(bridge: bridge);
      final exact = grant_fixture.record('target')
        ..scope.target.value = targetFixtureIdentity.value;
      final other = exact.deepCopy()..scope.target.protocol = 'udp';
      host.enhancementGrants.savedSlots.addAll([
        grant_fixture.savedSlot(exact, 'revoked')..profileId = saved.profileId,
        grant_fixture.savedSlot(other, 'expired')..profileId = saved.profileId,
        grant_fixture.savedSlot(grant_fixture.record('group'), 'active')
          ..profileId = saved.profileId,
      ]);
      await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: NetPilotTheme.data(),
              builder: (context, child) =>
                  RepaintBoundary(key: frame, child: child!),
              home: HomeScreen(controllerFactory: () => controller))));
      await tester.pumpAndSettle();
      client.profile = controller.state.workspace.profile!;
      await tester.tap(find.bySemanticsIdentifier('netpilot.nav.activity'));
      await tester.pumpAndSettle();
      await _tap(tester, targetAddressFinder('example.test:443'));
      await _tap(
          tester, find.byKey(const Key('target-enhancement-permission')));
      final editor = find.byType(EnhancementGrantsPage);
      expect(tester.widget<EnhancementGrantsPage>(editor).initialTarget,
          targetFixtureIdentity);
      expect(tester.widget<EnhancementGrantsPage>(editor).targetOnly, isTrue);
      expect(find.textContaining('example.test:443 · TCP'), findsWidgets);
      expect(
          find.byKey(const Key('grant-target-refresh-guide')), findsOneWidget);
      expect(find.text(zh ? '已撤销' : 'Revoked'), findsOneWidget);
      expect(find.text(zh ? '已到期' : 'Expired'), findsNothing);
      expect(find.byType(ExperienceSegmentedControl<int>), findsNothing);
      expect(
          tester
              .widget<OutlinedButton>(find.byKey(const Key('grant-preview')))
              .onPressed,
          isNull);
      await expectLater(
          find.byKey(frame),
          matchesGoldenFile(
              'goldens/access_historical_target_grants_${language.name}.png'));
      final all = find
          .text(zh ? '管理此配置的全部授权' : 'Manage all permissions for this profile');
      await tester.ensureVisible(all);
      await tester.tap(all);
      await tester.pumpAndSettle();
      expect(tester.widget<EnhancementGrantsPage>(editor).targetOnly, isFalse);
      expect(
          tester.widget<EnhancementGrantsPage>(editor).initialTarget, isNull);
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(tester.widget<EnhancementGrantsPage>(editor).targetOnly, isTrue);
      expect(host.enhancementGrants.previews, 0);
      expect(host.enhancementGrants.sends, 0);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  for (final fromSettings in [true, false]) {
    testWidgets(
        'pushed Diagnostics requests full data, displays export outcomes and returns to ${fromSettings ? 'Settings' : 'target'}',
        (tester) async {
      tester.view.physicalSize = const Size(393, 873);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      MockBridge.reset();
      final client = TargetEvidenceFixtureClient();
      final host = _DiagnosticsHost()..fixture = client;
      final bridge = testNetPilotBridge(controlV1Client: host);
      final saved = await bridge.saveProfile(sampleConfig,
          sourceName: 'diagnostics.yaml');
      MockBridge.startTunnelSnapshot(saved.profileId);
      final controller = HomeController(bridge: bridge);
      await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.en,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: NetPilotTheme.data(),
              home: HomeScreen(controllerFactory: () => controller))));
      await tester.pumpAndSettle();
      client.profile = controller.state.profile!;
      if (fromSettings) {
        await _tap(tester,
            find.bySemanticsIdentifier(homeSettingsSemanticsIdentifier));
      } else {
        await _tap(tester, find.bySemanticsIdentifier('netpilot.nav.activity'));
        await _tap(tester, targetAddressFinder('example.test:443'));
        await _tap(tester, find.byKey(const Key('target-troubleshoot')));
      }
      host.observationLimits.clear();
      await _tap(
          tester,
          fromSettings
              ? find.bySemanticsIdentifier(
                  appSettingsOpenDiagnosticsSemanticsIdentifier)
              : find.byKey(const Key('target-detail-diagnostics')));
      expect(find.byType(DiagnosticsPage), findsOneWidget);
      expect(
          host.observationLimits, contains(runtimeBridgeObservationHardLimit));
      for (final outcome in ['success', 'cancel', 'failure']) {
        host.exportOutcome = outcome;
        final export =
            find.widgetWithText(OutlinedButton, 'Export diagnostics').first;
        final scroll = find
            .descendant(
                of: find.byType(DiagnosticsPage),
                matching: find.byType(Scrollable))
            .first;
        await tester.scrollUntilVisible(export, 150, scrollable: scroll);
        await tester.ensureVisible(export);
        await tester.tap(export);
        await tester.pumpAndSettle();
        await tester.tap(find
            .bySemanticsIdentifier(diagnosticExportSummarySemanticsIdentifier));
        await tester.pumpAndSettle();
        final feedback = find.byType(HomeOperationFeedback);
        final message = switch (outcome) {
          'success' => 'Diagnostics log exported',
          'cancel' => 'Diagnostics log export cancelled',
          _ => 'The result of this export is unconfirmed',
        };
        expect(
            find
                .descendant(
                    of: feedback, matching: find.textContaining(message))
                .hitTestable(),
            findsOneWidget);
      }
      expect(host.exports, 3);
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(find.byType(DiagnosticsPage), findsNothing);
      if (fromSettings) {
        expect(find.byType(AppSettingsSheet), findsOneWidget);
      } else {
        expect(
            tester
                .widget<TargetDetailsPage>(find.byType(TargetDetailsPage))
                .target,
            targetFixtureIdentity);
      }
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets(
      'production home access entry opens targets, retains pending clear on Back, and keeps diagnostics direct',
      (tester) async {
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    MockBridge.reset();
    final host = _TargetHost();
    final bridge = testNetPilotBridge(controlV1Client: host);
    final saved = await bridge.saveProfile(sampleConfig,
        sourceName: 'activity-route.yaml');
    MockBridge.startTunnelSnapshot(saved.profileId);
    final client = TargetEvidenceFixtureClient()..pendingClear = true;
    host.fixture = client;
    final controller = HomeController(bridge: bridge);
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: HomeScreen(controllerFactory: () => controller))));
    await tester.pumpAndSettle();
    client.profile = controller.state.workspace.profile!;
    await tester.tap(find.bySemanticsIdentifier('netpilot.nav.home'));
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
        find.text('Troubleshoot a recent visit'), 160,
        scrollable: find
            .descendant(
                of: find.byKey(const ValueKey('simple-home-page')),
                matching: find.byType(Scrollable))
            .first);
    await tester.pumpAndSettle();
    expect(
        find.text('Troubleshoot a recent visit').hitTestable(), findsOneWidget);
    await tester.tap(find.text('Troubleshoot a recent visit'));
    await tester.pumpAndSettle();
    expect(controller.state.route, HomeRoute.activity);
    final open = targetAddressFinder('example.test:443');
    await _tap(tester, open);
    expect(find.byType(TargetDetailsPage), findsOneWidget);
    await _reviewClear(tester);
    await _tap(tester, find.byKey(const Key('target-clear-confirm')));
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.byType(TargetDetailsPage), findsNothing);
    expect(find.byKey(const Key('pending-target-operation')), findsOneWidget);
    await _tap(tester, open);
    expect(client.clearCalls, hasLength(1));
    await tester.tap(find.byKey(const Key('target-clear-query')));
    await tester.pumpAndSettle();
    await _tap(tester, find.byKey(const Key('target-troubleshoot')));
    await _tap(tester, find.byKey(const Key('target-detail-diagnostics')));
    expect(find.byType(DiagnosticsPage), findsOneWidget);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(controller.state.route, HomeRoute.activity);
    expect(find.byType(TargetDetailsPage), findsOneWidget);
    expect(
        tester.widget<TargetDetailsPage>(find.byType(TargetDetailsPage)).target,
        targetFixtureIdentity);
    expect(find.byKey(const Key('target-detail-diagnostics')).hitTestable(),
        findsOneWidget);
    expect(client.clearCalls, hasLength(1));
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'returning to Activity silently refreshes records and retains filters and scroll position',
      (tester) async {
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    MockBridge.reset();
    final host = _TargetHost();
    final client = TargetEvidenceFixtureClient();
    host.fixture = client;
    final bridge = testNetPilotBridge(controlV1Client: host);
    final saved = await bridge.saveProfile(sampleConfig,
        sourceName: 'browse-return.yaml');
    MockBridge.startTunnelSnapshot(saved.profileId);
    final controller = HomeController(bridge: bridge);
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: HomeScreen(controllerFactory: () => controller))));
    await tester.pumpAndSettle();
    final home = tester.element(find.byType(SimpleHomePage));
    expect(find.byType(TargetEvidencePage, skipOffstage: false), findsNothing);
    expect(find.byType(ConfigPage, skipOffstage: false), findsNothing);
    client.profile = controller.state.workspace.profile!;
    client.firstList = targetFixturePage(profile: client.profile, items: [
      TargetEvidenceItemView(
          target: targetFixtureSummary(targetFixtureIdentity)),
      TargetEvidenceItemView(target: targetFixtureSummary(targetFixtureOther)),
      for (var i = 0; i < 12; i++)
        TargetEvidenceItemView(
            target: targetFixtureSummary(TargetIdentityView(
                kind: 'domain',
                value: 'history-$i.example',
                port: 443,
                protocol: 'tcp',
                family: 'any'))),
    ]);
    await tester.tap(find.bySemanticsIdentifier('netpilot.nav.activity'));
    await tester.pumpAndSettle();
    final search = find.byKey(ValueKey('target-search-${saved.profileId}'));
    await _reveal(tester, search);
    await tester.enterText(search, 'example');
    await tester.pumpAndSettle();
    await _tap(tester, find.byKey(const Key('target-list-filters')));
    await _tap(tester, find.widgetWithText(FilterChip, 'No clear result'));
    await _tap(tester, find.widgetWithText(FilterChip, 'TCP'));
    await _reveal(tester, search);
    expect(tester.widget<TextField>(search).controller!.text, 'example');
    final reads = client.listReads;
    final access = tester.state(find.byType(TargetEvidencePage));
    final scroll = tester
        .widget<CustomScrollView>(find.byKey(const Key('target-list-scroll')))
        .controller!;
    final diagnostics = find.byKey(const Key('target-open-diagnostics'));
    await _reveal(tester, diagnostics);
    scroll.jumpTo(12);
    await tester.pump();
    final offset = scroll.offset;
    expect(offset, greaterThan(0));
    expect(diagnostics.hitTestable(), findsOneWidget);
    await tester.tap(diagnostics);
    await tester.pumpAndSettle();
    expect(controller.state.route, HomeRoute.advancedDiagnostics);
    expect(find.bySemanticsIdentifier('netpilot.diagnostics.scroll'),
        findsOneWidget);
    expect(find.byType(TargetEvidencePage), findsNothing);
    expect(
        find.semantics.byPredicate(
            (node) => node.identifier == 'netpilot.activity.records'),
        findsNothing);
    expect(TickerMode.valuesOf(access.context).enabled, isFalse);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(client.listReads, reads + 1);
    expect(scroll.offset, offset);
    await _reveal(tester, targetAddressFinder('example.test:443'));
    final rowOffset = scroll.offset;
    await tester.tap(find.bySemanticsIdentifier('netpilot.nav.home'));
    await tester.pumpAndSettle();
    expect(tester.element(find.byType(SimpleHomePage)), same(home));
    const fresh = TargetIdentityView(
        kind: 'domain',
        value: 'example.fresh',
        port: 443,
        protocol: 'tcp',
        family: 'any');
    client.firstList = targetFixturePage(
        profile: client.profile,
        snapshot: 'fresh-after-home',
        items: [
          TargetEvidenceItemView(target: targetFixtureSummary(fresh)),
          ...client.firstList!.items,
        ]);
    final reply = client.listWait = Completer<TargetEvidencePageView>();
    await tester.tap(find.bySemanticsIdentifier('netpilot.nav.activity'));
    await tester.pumpAndSettle();
    expect(
        targetAddressFinder('example.test:443').hitTestable(), findsOneWidget);
    expect(find.text('Loading target records…'), findsNothing);
    expect(scroll.offset, rowOffset);
    reply.complete(client.firstList);
    client.listWait = null;
    await tester.pumpAndSettle();

    expect(controller.state.route, HomeRoute.activity);
    expect(tester.state(find.byType(TargetEvidencePage)), same(access));
    expect(scroll.offset, rowOffset);
    await _reveal(tester, search);
    expect(tester.widget<TextField>(search).controller!.text, 'example');
    expect(
        tester
            .widget<FilterChip>(
                find.widgetWithText(FilterChip, 'No clear result'))
            .selected,
        isTrue);
    expect(
        tester
            .widget<FilterChip>(find.widgetWithText(FilterChip, 'TCP'))
            .selected,
        isTrue);
    expect(client.listReads, reads + 2);
    await _reveal(tester, targetAddressFinder('example.fresh:443'));
    await _tap(tester, find.byKey(const Key('target-list-refresh')));
    expect(client.listReads, reads + 3);
    await _reveal(tester, targetAddressFinder('example.fresh:443'));
    expect(client.clearCalls, isEmpty);
    expect(tester.takeException(), isNull);

    await tester.tap(find.bySemanticsIdentifier('netpilot.nav.activity'));
    await tester.pumpAndSettle();
    await _reveal(tester, search);
    expect(tester.widget<TextField>(search).controller!.text, 'example');
    expect(
        tester
            .widget<FilterChip>(find.widgetWithText(FilterChip, 'TCP'))
            .selected,
        isTrue);
    await _reveal(tester, search);
    await tester.enterText(search, 'fresh');
    await tester.pumpAndSettle();
    await _tap(tester, find.widgetWithText(FilterChip, 'UDP'));
    final readsBeforeSwitch = client.listReads;
    await tester.tap(find.bySemanticsIdentifier('netpilot.nav.profiles'));
    await tester.pumpAndSettle();
    final profiles = tester.element(find.byType(ConfigPage));
    expect(find.byType(TargetEvidencePage), findsNothing);
    await tester.tap(find.bySemanticsIdentifier('netpilot.nav.activity'));
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller!.text, 'fresh');
    expect(
        tester
            .widget<FilterChip>(find.widgetWithText(FilterChip, 'UDP'))
            .selected,
        isTrue);
    expect(client.listReads, readsBeforeSwitch + 1);
    expect(tester.element(find.byType(ConfigPage, skipOffstage: false)),
        same(profiles));
    expect(tester.state(find.byType(TargetEvidencePage)), same(access));

    await tester.tap(find.bySemanticsIdentifier('netpilot.nav.home'));
    await tester.pumpAndSettle();
    expect(tester.element(find.byType(SimpleHomePage)), same(home));
    final problems = find.byKey(const Key('home-recent-access-problem'));
    await tester.scrollUntilVisible(problems, 160,
        scrollable: find
            .descendant(
                of: find.byKey(const ValueKey('simple-home-page')),
                matching: find.byType(Scrollable))
            .first);
    await tester.pumpAndSettle();
    await tester.tap(problems);
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller!.text, isEmpty);
    expect(find.widgetWithText(FilterChip, 'UDP'), findsNothing);

    await tester.tap(find.bySemanticsIdentifier('netpilot.nav.activity'));
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller!.text, 'fresh');
    expect(
        tester
            .widget<FilterChip>(find.widgetWithText(FilterChip, 'UDP'))
            .selected,
        isTrue);
    await _tap(tester, find.byKey(const Key('target-reset-browse')));
    await _reveal(tester, targetAddressFinder('example.fresh:443'));
    expect(client.clearCalls, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('silent refresh preserves a selection on the second records page',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1070, 900);
    addTearDown(tester.view.reset);
    final client = TargetEvidenceFixtureClient();
    void publish(String snapshot, TargetIdentityView second) {
      client.firstList =
          targetFixturePage(snapshot: snapshot, complete: false, total: 2);
      client.continuation =
          targetFixturePage(snapshot: snapshot, offset: 1, total: 2, items: [
        TargetEvidenceItemView(target: targetFixtureSummary(second)),
      ]);
    }

    publish('before', targetFixtureOther);
    await tester.pumpWidget(_app(client, inlineDetails: true));
    await tester.pumpAndSettle();
    await _tap(tester, find.byKey(const Key('target-load-more')));
    final list = find.byKey(const Key('target-list-scroll'));
    final second = find.descendant(
        of: list, matching: targetAddressFinder('[2001:db8::1]:8443'));
    await _tap(tester, second);
    final detail = find.byType(TargetDetailsPage);
    expect(tester.widget<TargetDetailsPage>(detail).target, targetFixtureOther);
    final scroll = tester.widget<CustomScrollView>(list).controller!;
    final offset = scroll.offset;
    // New traffic has pushed the selected target beyond the refreshed pages.
    publish(
        'after',
        const TargetIdentityView(
            kind: 'domain',
            value: 'fresh.test',
            port: 443,
            protocol: 'tcp',
            family: 'any'));
    await tester
        .pumpWidget(_app(client, inlineDetails: true, refreshRevision: 1));
    await tester.pumpAndSettle();
    expect(
        client.nextCalls.map((page) => page.snapshotId), ['before', 'after']);
    expect(tester.widget<TargetDetailsPage>(detail).target, targetFixtureOther);
    expect(scroll.offset, offset);
  });

  for (final change in ['profile', 'content', 'revision', 'client']) {
    testWidgets('access browse conditions do not cross $change identity',
        (tester) async {
      final storage = PageStorageBucket();
      var client = TargetEvidenceFixtureClient();
      await tester.pumpWidget(
          _app(client, revision: targetFixtureHash, browseStorage: storage));
      await tester.pumpAndSettle();
      await _reveal(
          tester, find.byKey(const ValueKey('target-search-profile-a')));
      await tester.enterText(
          find.byKey(const ValueKey('target-search-profile-a')), 'example');
      await tester.pumpAndSettle();
      await _tap(tester, find.byKey(const Key('target-list-filters')));
      await _tap(tester, find.widgetWithText(FilterChip, 'TCP'));
      await tester.pumpWidget(const SizedBox.shrink());

      var revision = targetFixtureHash;
      if (change == 'profile') {
        client.profile = targetFixtureProfile('profile-b');
      } else if (change == 'content') {
        client.profile = ProfileView.fromJson({
          'id': client.profile.id,
          'source_name': client.profile.sourceName,
          'content_sha256': 'sha256:${'b' * 64}',
        });
      } else if (change == 'revision') {
        revision = 'sha256:${'b' * 64}';
      } else {
        client = TargetEvidenceFixtureClient(profile: client.profile);
      }
      client.firstList =
          targetFixturePage(profile: client.profile, revision: revision);
      await tester
          .pumpWidget(_app(client, revision: revision, browseStorage: storage));
      await tester.pumpAndSettle();
      final search = find.byKey(ValueKey('target-search-${client.profile.id}'));
      expect(tester.widget<TextField>(search).controller!.text, isEmpty);
      expect(find.widgetWithText(FilterChip, 'TCP'), findsNothing);
      expect(client.clearCalls, isEmpty);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets('explicit repair search stays local to its own page',
      (tester) async {
    final storage = PageStorageBucket();
    final client = TargetEvidenceFixtureClient();
    await tester.pumpWidget(_app(client, browseStorage: storage));
    await tester.pumpAndSettle();
    final search = find.byKey(const ValueKey('target-search-profile-a'));
    await _reveal(tester, search);
    await tester.enterText(search, 'example');
    await tester.pumpAndSettle();
    await _tap(tester, find.byKey(const Key('target-list-filters')));
    await _tap(tester, find.widgetWithText(FilterChip, 'TCP'));
    await tester.pumpWidget(const SizedBox.shrink());

    // Production repair entry has an explicit search and no primary bucket.
    await tester.pumpWidget(_app(client, initialSearch: 'repair.example'));
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller!.text, 'repair.example');
    await _reveal(tester, search);
    await tester.enterText(search, 'edited-repair.example');
    await tester.pumpAndSettle();
    await tester.pumpWidget(const SizedBox.shrink());

    await tester.pumpWidget(_app(client, browseStorage: storage));
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller!.text, 'example');
    expect(
        tester
            .widget<FilterChip>(find.widgetWithText(FilterChip, 'TCP'))
            .selected,
        isTrue);
    expect(client.clearCalls, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('mismatched continuation cannot append another scope snapshot',
      (tester) async {
    final first = targetFixturePage(complete: false, total: 2);
    final client = TargetEvidenceFixtureClient()
      ..firstList = first
      ..continuation = targetFixturePage(
          snapshot: 'other-snapshot',
          offset: 1,
          total: 2,
          items: [
            TargetEvidenceItemView(
                target: targetFixtureSummary(targetFixtureOther))
          ]);
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    await _tap(tester, find.byKey(const Key('target-load-more')));
    await _reveal(tester, find.byKey(const Key('target-list-error')));
    expect(find.byKey(const Key('target-list-error')), findsOneWidget);
    await _reveal(tester, find.byKey(const Key('target-list-count')));
    expect(find.text('1 of 2 retained targets loaded'), findsOneWidget);
    expect(targetAddressFinder('[2001:db8::1]:8443'), findsNothing);
  });

  testWidgets('only verified terminal rejection releases a pending clear',
      (tester) async {
    final client = TargetEvidenceFixtureClient()..pendingClear = true;
    await tester.pumpWidget(_app(client, details: true));
    await tester.pumpAndSettle();
    await _reviewClear(tester);
    await _tap(tester, find.byKey(const Key('target-clear-confirm')));
    client.queryError = TargetClearRejectedException('scope changed',
        code: common.ErrorCode.ERROR_CODE_CONFLICT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
        fieldViolations: const {});
    await tester.tap(find.byKey(const Key('target-clear-query')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('target-clear-query')), findsNothing);
    expect(find.byKey(const Key('target-clear-success')), findsNothing);
    expect(client.clearCalls, hasLength(1));
    await _reveal(tester, find.byKey(const Key('target-clear')));
    expect(
        tester
            .widget<OutlinedButton>(find.byKey(const Key('target-clear')))
            .onPressed,
        isNull);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'target list long IPv6 identities remain readable at 2x ${language.name}',
        (tester) async {
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final client = TargetEvidenceFixtureClient()
        ..firstList = targetFixturePage(items: [
          TargetEvidenceItemView(
              target: targetFixtureSummary(targetFixtureOther))
        ]);
      await tester.pumpWidget(_app(client, language: language, scale: 2));
      await tester.pumpAndSettle();
      await _tap(tester, targetAddressFinder('[2001:db8::1]:8443'));
      expect(find.byType(TargetDetailsPage), findsOneWidget);
      expect(targetAddressFinder('[2001:db8::1]:8443'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('empty retained records and failed read are different outcomes',
      (tester) async {
    final client = TargetEvidenceFixtureClient()
      ..firstList = targetFixturePage(items: []);
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    await _reveal(tester, find.byKey(const Key('target-list-empty')));
    expect(find.text('No retained access records'), findsOneWidget);
    expect(
        find.textContaining(
            RegExp('reload after browsing', caseSensitive: false)),
        findsOneWidget);
    client.listError = StateError('unavailable');
    await _tap(tester, find.byKey(const Key('target-list-refresh')));
    expect(find.byKey(const Key('target-list-error')), findsOneWidget);
    expect(client.listReads, 2);
    await _reveal(tester,
        find.textContaining('Couldn’t update records. Try refreshing.'));
    expect(find.textContaining('Couldn’t update records. Try refreshing.'),
        findsOneWidget);
  });

  testWidgets(
      'pagination retains frozen snapshot and filters only loaded identities',
      (tester) async {
    final first = targetFixturePage(complete: false, total: 2);
    final second = targetFixturePage(offset: 1, total: 2, items: [
      TargetEvidenceItemView(target: targetFixtureSummary(targetFixtureOther))
    ]);
    final client = TargetEvidenceFixtureClient()
      ..firstList = first
      ..continuation = second;
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    await _reveal(tester, find.byKey(const Key('target-list-count')));
    expect(find.text('1 of 2 retained targets loaded'), findsOneWidget);
    final search = find.byKey(const ValueKey('target-search-profile-a'));
    await _reveal(tester, search);
    await tester.enterText(search, '2001:db8');
    await tester.pumpAndSettle();
    await _reveal(tester, find.byKey(const Key('target-list-empty')));
    expect(find.textContaining('Filters cover loaded records only'),
        findsOneWidget);
    client.nextError = StateError('temporary');
    await _tap(tester, find.byKey(const Key('target-load-more')));
    expect(client.nextCalls.single, same(first));
    client.nextError = null;
    await _tap(tester, find.byKey(const Key('target-load-more')));
    expect(client.nextCalls.last, same(first));
    await _reveal(tester, targetAddressFinder('[2001:db8::1]:8443'));
    expect(targetAddressFinder('[2001:db8::1]:8443'), findsOneWidget);
    expect(targetAddressFinder('example.test:443'), findsNothing);
  });

  testWidgets(
      'expired pagination offers a fresh read beside the retained targets',
      (tester) async {
    final first = targetFixturePage(complete: false, total: 2);
    final client = TargetEvidenceFixtureClient()
      ..firstList = first
      ..nextError = NetPilotControlV1Exception.withFieldViolations(
          'target evidence page expired; restart from the first page',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
          fieldViolations: const {
            'read_runtime_target_evidence.page_token': ''
          });
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    final search = find.byKey(const ValueKey('target-search-profile-a'));
    await _reveal(tester, search);
    await tester.enterText(search, 'example');
    await tester.pumpAndSettle();
    final loadMore = find.byKey(const Key('target-load-more'));
    await _tap(tester, loadMore);

    expect(client.nextCalls.single, same(first));
    expect(client.listReads, 1);
    expect(targetAddressFinder('example.test:443'), findsOneWidget);
    final reload = find.byKey(const Key('target-reload-from-pagination'));
    expect(reload.hitTestable(), findsOneWidget);
    expect(loadMore, findsNothing);

    client.firstList = targetFixturePage(snapshot: 'fresh-snapshot', items: [
      TargetEvidenceItemView(
          target: targetFixtureSummary(targetFixtureIdentity)),
      TargetEvidenceItemView(target: targetFixtureSummary(targetFixtureOther))
    ]);
    await _tap(tester, reload);
    expect(client.nextCalls, hasLength(1));
    expect(client.listReads, 2);
    expect(find.byKey(const Key('target-list-error')), findsNothing);
    expect(tester.widget<TextField>(search).controller!.text, 'example');
    expect(targetAddressFinder('example.test:443'), findsOneWidget);
    expect(targetAddressFinder('[2001:db8::1]:8443'), findsNothing);
    expect(client.clearCalls, isEmpty);
  });

  testWidgets('failed refresh cannot continue the superseded snapshot',
      (tester) async {
    final client = TargetEvidenceFixtureClient()
      ..firstList = targetFixturePage(complete: false, total: 2)
      ..continuation = targetFixturePage(offset: 1, total: 2, items: [
        TargetEvidenceItemView(target: targetFixtureSummary(targetFixtureOther))
      ]);
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    client.listError = StateError('first page unavailable');
    await _tap(tester, find.byKey(const Key('target-list-refresh')));
    expect(targetAddressFinder('example.test:443'), findsOneWidget);
    expect(find.byKey(const Key('target-list-error')), findsOneWidget);
    expect(find.byKey(const Key('target-load-more')), findsNothing);
    final reload = find.byKey(const Key('target-reload-from-pagination'));
    await _tap(tester, reload);
    expect(client.listReads, 3);
    expect(client.nextCalls, isEmpty);
    expect(find.byKey(const Key('target-list-error')), findsOneWidget);

    client.listError = null;
    await _tap(tester, reload);
    expect(find.byKey(const Key('target-list-error')), findsNothing);
    expect(find.byKey(const Key('target-load-more')), findsOneWidget);
    expect(client.listReads, 4);
    expect(client.nextCalls, isEmpty);
  });

  testWidgets(
      'target search accepts complete endpoints and retains host and port lookup',
      (tester) async {
    const ipv4 = TargetIdentityView(
        kind: 'ipv4',
        value: '192.0.2.17',
        port: 8080,
        protocol: 'tcp',
        family: 'ipv4');
    const alternatePort = TargetIdentityView(
        kind: 'domain',
        value: 'example.test',
        port: 4430,
        protocol: 'udp',
        family: 'any');
    final endpoints = [
      'example.test:443',
      '192.0.2.17:8080',
      '[2001:db8::1]:8443',
      'example.test:4430',
    ];
    final client = TargetEvidenceFixtureClient()
      ..firstList = targetFixturePage(items: [
        for (final target in [
          targetFixtureIdentity,
          ipv4,
          targetFixtureOther,
          alternatePort,
        ])
          TargetEvidenceItemView(target: targetFixtureSummary(target))
      ]);
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    final search = find.byKey(const ValueKey('target-search-profile-a'));
    for (final (query, endpoint) in [
      (' \tEXAMPLE.TEST:443\n ', endpoints[0]),
      (' 192.0.2.17:8080 ', endpoints[1]),
      (' [2001:DB8::1]:8443 ', endpoints[2]),
      ('https://EXAMPLE.TEST./account?tab=one#top', endpoints[0]),
      ('http://192.0.2.17:8080/status', endpoints[1]),
      ('https://[2001:0DB8:0:0:0:0:0:1]:8443/status', endpoints[2]),
      ('::ffff:192.0.2.17', endpoints[1]),
      ('192.0.2.17', endpoints[1]),
      ('2001:DB8::1', endpoints[2]),
      ('8080', endpoints[1]),
      ('example.test 443', endpoints[0]),
    ]) {
      await _reveal(tester, search);
      await tester.enterText(search, query);
      await tester.pumpAndSettle();
      await _reveal(tester, targetAddressFinder(endpoint));
      expect(targetAddressFinder(endpoint), findsOneWidget, reason: query);
      for (final other in endpoints.where((other) => other != endpoint)) {
        expect(targetAddressFinder(other), findsNothing, reason: query);
      }
      expect(find.byKey(const Key('target-list-empty')), findsNothing);
    }
    for (final query in [
      'example.test:444',
      'http://example.test/account',
      '192.0.2.17:8081',
      '[2001:db8::2]:8443'
    ]) {
      await _reveal(tester, search);
      await tester.enterText(search, query);
      await tester.pumpAndSettle();
      await _reveal(tester, find.byKey(const Key('target-list-empty')));
      expect(
          find.text('No matching targets in loaded records'), findsOneWidget);
      for (final endpoint in endpoints) {
        expect(targetAddressFinder(endpoint), findsNothing, reason: query);
      }
    }
    await _reveal(tester, search);
    await tester.enterText(search, 'EXAMPLE.TEST');
    await tester.pumpAndSettle();
    expect(find.text('Showing 2 of 4 loaded targets'), findsOneWidget);
    await _tap(tester, find.byKey(const Key('target-list-filters')));
    await _tap(tester, find.text('UDP'));
    await _reveal(tester, find.byKey(const Key('target-list-count')));
    expect(find.text('Showing 1 of 4 loaded targets'), findsOneWidget);
    await _tap(tester, find.byKey(const Key('target-clear-search')));
    expect(tester.widget<TextField>(search).controller!.text, isEmpty);
    expect(
        tester
            .widget<FilterChip>(find.widgetWithText(FilterChip, 'UDP'))
            .selected,
        isTrue);
    expect(find.text('Showing 2 of 4 loaded targets'), findsOneWidget);
    await _tap(tester, find.text('All protocols'));
    await _reveal(tester, search);
    await tester.enterText(search, ' \t ');
    await tester.pumpAndSettle();
    for (final endpoint in endpoints) {
      await _reveal(tester, targetAddressFinder(endpoint));
      expect(targetAddressFinder(endpoint), findsOneWidget);
    }
    expect(client.listReads, 1);
    expect(client.clearCalls, isEmpty);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'submitting a search keeps keyword matches and applies explicit endpoints immediately',
      (tester) async {
    final now = DateTime.now().millisecondsSinceEpoch;
    final client = _AddressFixtureClient()
      ..firstList = targetFixturePage(
          snapshotUnixMs: now,
          scopeStatus: 'current',
          items: [
            TargetEvidenceItemView(
                target: TargetSummaryView(
              target: targetFixtureIdentity,
              epoch: 1,
              issuedAtUnixMs: now - 100,
              lastUsedUnixMs: now - 1,
              retainedRecordCount: 1,
              retainedEventCount: 1,
              recentResult: TargetRecentResultView(
                pathType: 'direct',
                pathName: '',
                pathGraphGeneration: '1',
                level: 'dial',
                verificationId: '',
                source: 'passive',
                outcome: 'success',
                failureCode: '',
                observedAtUnixMs: now - 1,
                validUntilUnixMs: now + 60000,
                sameTimeCount: 1,
              ),
            ))
          ]);
    addTearDown(client.targetOperations.dispose);
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    final search = find.byKey(const ValueKey('target-search-profile-a'));
    await _reveal(tester, search);
    for (final word in ['example', 'TCP', 'direct']) {
      await tester.enterText(search, word);
      await tester.pumpAndSettle();
      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pumpAndSettle();
      expect(client.addressReads, isEmpty, reason: word);
      expect(tester.widget<TextField>(search).controller!.text, word);
      expect(targetAddressFinder('example.test:443'), findsOneWidget);
    }
    expect(client.listReads, 1);
    for (final (query, expected) in const [
      ('router:8080', (kind: 'domain', value: 'router', port: 8080)),
      ('http://router/admin', (kind: 'domain', value: 'router', port: 80)),
      ('[2001:db8::1]:9443', (kind: 'ipv6', value: '2001:db8::1', port: 9443)),
    ]) {
      await tester.enterText(search, query);
      final count = client.addressReads.length;
      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pump();
      expect(client.addressReads.last, expected);
      client.addressWaits.last
          .complete(targetFixturePage(address: expected, items: []));
      await tester.pump(const Duration(milliseconds: 350));
      await tester.pumpAndSettle();
      expect(client.addressReads, hasLength(count + 1));
    }
  });

  testWidgets(
      'pasted URLs query retained records by address and discard a replaced query',
      (tester) async {
    final client = _AddressFixtureClient()
      ..firstList = targetFixturePage(complete: false, total: 2);
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    final search = find.byKey(const ValueKey('target-search-profile-a'));
    await _reveal(tester, search);
    await tester.enterText(search, 'https://example.test/a?query=private');
    await tester.pump(const Duration(milliseconds: 301));
    expect(client.addressReads.single,
        (kind: 'domain', value: 'example.test', port: 443));

    await tester.enterText(search, '[2001:db8::1]');
    await tester.pump(const Duration(milliseconds: 301));
    final address = client.addressReads.last;
    expect(address, (kind: 'ipv6', value: '2001:db8::1', port: 0));
    client.addressWaits.last.complete(
        targetFixturePage(address: address, items: [
      TargetEvidenceItemView(target: targetFixtureSummary(targetFixtureOther))
    ]));
    await tester.pumpAndSettle();
    expect(targetAddressFinder('[2001:db8::1]:8443'), findsOneWidget);
    expect(client.nextCalls, isEmpty);

    client.addressWaits.first
        .complete(targetFixturePage(address: client.addressReads.first));
    await tester.pumpAndSettle();
    expect(targetAddressFinder('[2001:db8::1]:8443'), findsOneWidget);
    expect(targetAddressFinder('example.test:443'), findsNothing);
  });

  testWidgets('empty and failed target reads keep the address field available',
      (tester) async {
    final client = _AddressFixtureClient()
      ..firstList = targetFixturePage(items: [], scopeStatus: 'uninitialized');
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    final search = find.byKey(const ValueKey('target-search-profile-a'));
    expect(search.hitTestable(), findsOneWidget);
    await tester.enterText(search, 'example.test:443');
    await tester.pump(const Duration(milliseconds: 301));
    client.addressWaits.single.completeError(StateError('read unavailable'));
    await tester.pumpAndSettle();
    expect(search.hitTestable(), findsOneWidget);
    expect(
        tester.widget<TextField>(search).controller!.text, 'example.test:443');
    expect(find.byKey(const Key('target-list-error')), findsOneWidget);
    expect(find.text('No retained records for this address'), findsNothing);
  });

  testWidgets(
      'records semantic owner retains its scroll container and target action',
      (tester) async {
    final semantics = tester.ensureSemantics();
    try {
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final client = TargetEvidenceFixtureClient()
        ..firstList = targetFixturePage(items: [
          for (var index = 0; index < 8; index++)
            TargetEvidenceItemView(
                target: targetFixtureSummary(TargetIdentityView(
                    kind: 'domain',
                    value: 'example$index.test',
                    port: 443,
                    protocol: 'tcp',
                    family: 'any')))
        ]);
      await tester.pumpWidget(_app(client));
      await tester.pumpAndSettle();
      final records = find.bySemanticsIdentifier('netpilot.activity.records');
      expect(records, findsOneWidget);
      expect(
          find.descendant(
              of: records,
              matching: find.byKey(const Key('target-list-scroll'))),
          findsOneWidget);
      await _reveal(tester, targetAddressFinder('example0.test:443'));
      final owner = tester.getSemantics(records);
      final nodes = <SemanticsNode>[];
      void collect(SemanticsNode node) {
        nodes.add(node);
        node.visitChildren((child) {
          collect(child);
          return true;
        });
      }

      collect(owner);
      expect(owner.identifier, 'netpilot.activity.records');
      expect(owner.label, isEmpty);
      expect(owner.value, isEmpty);
      expect(
          nodes.where((node) =>
              node.getSemanticsData().hasAction(SemanticsAction.scrollUp) ||
              node.getSemanticsData().hasAction(SemanticsAction.scrollDown)),
          hasLength(1));
      expect(nodes.any((node) => node.label.startsWith('example0.test:443')),
          isTrue);
      await _tap(tester, targetAddressFinder('example0.test:443'));
      expect(find.byType(TargetDetailsPage), findsOneWidget);
      expect(tester.takeException(), isNull);
    } finally {
      semantics.dispose();
    }
  });

  testWidgets(
      'initial three records remain discoverable and actionable in the production shell without requiring scroll actions',
      (tester) async {
    final semantics = tester.ensureSemantics();
    try {
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      for (final height in [873.0, 1400.0]) {
        tester.view.physicalSize = Size(393, height);
        final client = TargetEvidenceFixtureClient()
          ..firstList = targetFixturePage(items: [
            for (var index = 0; index < 3; index++)
              TargetEvidenceItemView(
                  target: targetFixtureSummary(TargetIdentityView(
                      kind: 'domain',
                      value: 'example$index.test',
                      port: 443,
                      protocol: 'tcp',
                      family: 'any')))
          ]);
        await tester.pumpWidget(_app(client, useHomeShell: true));
        await tester.pumpAndSettle();
        expect(find.byType(HomeShell), findsOneWidget);
        expect(find.text('3 of 3 retained targets loaded'), findsOneWidget);
        final records = find.bySemanticsIdentifier('netpilot.activity.records');
        expect(records, findsOneWidget);
        final list = find.byKey(const Key('target-list-scroll'));
        final scroll =
            find.descendant(of: list, matching: find.byType(Scrollable)).first;
        final position = tester.state<ScrollableState>(scroll).position;
        expect(position.hasContentDimensions, isTrue);
        final geometry = 'initial records shell: height=$height '
            'viewport=${position.viewportDimension} '
            'min=${position.minScrollExtent} max=${position.maxScrollExtent} '
            'pixels=${position.pixels}';
        debugPrint(geometry);
        expect(position.viewportDimension, greaterThan(0), reason: geometry);
        expect(position.pixels, position.minScrollExtent, reason: geometry);

        // Inspect the initial tree before any reveal, ensureVisible, drag,
        // focus change or scroll action. A fitted list remains a usable scope.
        final owner = tester.getSemantics(records);
        final nodes = <SemanticsNode>[];
        void collect(SemanticsNode node) {
          nodes.add(node);
          node.visitChildren((child) {
            collect(child);
            return true;
          });
        }

        collect(owner);
        expect(owner.identifier, 'netpilot.activity.records');
        final verticalScrollNodes = nodes.where((node) =>
            node.getSemanticsData().hasAction(SemanticsAction.scrollUp) ||
            node.getSemanticsData().hasAction(SemanticsAction.scrollDown));
        expect(
            verticalScrollNodes,
            hasLength(
                position.maxScrollExtent > position.minScrollExtent ? 1 : 0),
            reason: geometry);
        if (height == 1400) {
          expect(position.maxScrollExtent, position.minScrollExtent,
              reason: geometry);
          expect(verticalScrollNodes, isEmpty, reason: geometry);
        }
        final targets = nodes
            .where((node) => node.label.startsWith('example0.test:443'))
            .toList();
        expect(targets, hasLength(1), reason: geometry);
        expect(targetAddressFinder('example0.test:443').hitTestable(),
            findsOneWidget,
            reason: geometry);
        SemanticsNode? action = targets.single;
        while (action != null &&
            action != owner &&
            !action.getSemanticsData().hasAction(SemanticsAction.tap)) {
          action = action.parent;
        }
        expect(action, isNotNull, reason: geometry);
        expect(nodes, contains(action), reason: geometry);
        expect(
            action!.getSemanticsData().hasAction(SemanticsAction.tap), isTrue,
            reason: geometry);
        tester.binding.renderViews.first.owner!.semanticsOwner!
            .performAction(action.id, SemanticsAction.tap);
        await tester.pumpAndSettle();
        expect(find.byType(TargetDetailsPage), findsOneWidget);
        expect(client.detailReads, 1);
        expect(client.listReads, 1);
        expect(client.clearCalls, isEmpty);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
        await tester.pumpAndSettle();
      }
    } finally {
      semantics.dispose();
    }
  });

  testWidgets('late list response cannot replace a newly selected profile',
      (tester) async {
    final old = TargetEvidenceFixtureClient()
      ..listWait = Completer<TargetEvidencePageView>();
    final next =
        TargetEvidenceFixtureClient(profile: targetFixtureProfile('profile-b'));
    await tester.pumpWidget(_app(old));
    await tester.pump();
    await tester.pumpWidget(_app(next));
    await tester.pumpAndSettle();
    old.listWait!.complete(targetFixturePage(items: [
      TargetEvidenceItemView(target: targetFixtureSummary(targetFixtureOther))
    ]));
    await tester.pumpAndSettle();
    await _reveal(tester, targetAddressFinder('example.test:443'));
    expect(targetAddressFinder('example.test:443'), findsOneWidget);
    expect(targetAddressFinder('[2001:db8::1]:8443'), findsNothing);
  });

  testWidgets('dial evidence never claims TLS HTTP or website access success',
      (tester) async {
    final client = TargetEvidenceFixtureClient();
    await tester.pumpWidget(_app(client, details: true));
    await tester.pumpAndSettle();
    expect(find.text('Adapter dial · Direct'), findsNothing);
    await _tap(tester, find.byKey(const Key('target-observations')));
    await _tap(tester, find.text('Adapter dial · Direct'));
    await _reveal(tester, find.text('Adapter returned a connection object'));
    expect(find.text('Adapter returned a connection object'), findsOneWidget);
    expect(find.textContaining('does not confirm a remote TCP handshake'),
        findsOneWidget);
    expect(find.text('This TLS check passed'), findsNothing);
    expect(find.text('This HTTP check passed'), findsNothing);
    await _reveal(tester, find.text('Actual outbound: DIRECT'));
    expect(find.text('Actual outbound: DIRECT'), findsOneWidget);
  });

  testWidgets('same Profile revision change rejects a late old snapshot',
      (tester) async {
    const nextRevision =
        'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
    final client = TargetEvidenceFixtureClient()
      ..listWait = Completer<TargetEvidencePageView>();
    final oldRequest = client.listWait!;
    await tester.pumpWidget(_app(client, revision: targetFixtureHash));
    await tester.pump();
    client
      ..listWait = null
      ..firstList = targetFixturePage(revision: nextRevision);
    await tester.pumpWidget(_app(client, revision: nextRevision));
    await tester.pumpAndSettle();
    oldRequest.complete(targetFixturePage(items: [
      TargetEvidenceItemView(target: targetFixtureSummary(targetFixtureOther))
    ]));
    await tester.pumpAndSettle();
    await _reveal(tester, targetAddressFinder('example.test:443'));
    expect(targetAddressFinder('example.test:443'), findsOneWidget);
    expect(targetAddressFinder('[2001:db8::1]:8443'), findsNothing);
    client.firstList = targetFixturePage();
    await _tap(tester, find.byKey(const Key('target-list-refresh')));
    expect(find.byKey(const Key('target-list-error')), findsOneWidget);
    expect(client.listReads, 3);
  });

  testWidgets(
      'detail pagination keeps layers separate and attempts chronological',
      (tester) async {
    TargetEvidenceItemView record(TargetEvidenceDetailView detail) =>
        TargetEvidenceItemView(
            target: targetFixtureSummary(targetFixtureIdentity),
            detail: detail);
    final first =
        targetFixturePage(details: true, complete: false, total: 3, items: [
      record(targetFixtureDetail(
          adapter: 'later-outbound', attempt: 'later', time: 1788830000010))
    ]);
    final client = TargetEvidenceFixtureClient()
      ..firstDetails = first
      ..continuation =
          targetFixturePage(details: true, offset: 1, total: 3, items: [
        record(targetFixtureDetail(
            adapter: 'earlier-outbound',
            attempt: 'earlier',
            time: 1788830000000)),
        record(targetFixtureDetail(level: 'tls', outcome: 'failure')),
      ]);
    await tester.pumpWidget(_app(client, details: true));
    await tester.pumpAndSettle();
    await _tap(tester, find.byKey(const Key('target-observations')));
    await _tap(tester, find.byKey(const Key('target-details-more')));
    expect(client.nextCalls.single, same(first));
    await _tap(tester, find.byKey(const Key('target-attempt-timeline')));
    final titles = tester
        .widgetList<ListTile>(find.descendant(
            of: find.byKey(const Key('target-attempt-timeline')),
            matching: find.byType(ListTile)))
        .map((tile) => (tile.title as Text).data)
        .toList();
    expect(titles, [
      'Attempt order · loaded records',
      'earlier-outbound',
      'later-outbound'
    ]);
    await _tap(tester, find.text('TLS verification · Direct'));
    expect(find.text('This TLS check passed'), findsNothing);
    await _reveal(tester, find.text('Failed at this layer'));
    expect(find.text('Failed at this layer'), findsOneWidget);
    await _tap(tester, find.text('Inspect this evidence'));
    expect(
        find.byWidgetPredicate((widget) =>
            widget is SelectableText &&
            (widget.data?.contains('certificate_error') ?? false)),
        findsOneWidget);
    await _reveal(tester, find.byKey(const Key('target-detail-count')));
    expect(find.text('3 of 3 records loaded'), findsOneWidget);
  });

  testWidgets('owner change during clear review cannot submit to old profile',
      (tester) async {
    final owner = ValueNotifier(true);
    addTearDown(owner.dispose);
    final client = TargetEvidenceFixtureClient();
    await tester.pumpWidget(_app(client, details: true, owner: owner));
    await tester.pumpAndSettle();
    await _reviewClear(tester);
    owner.value = false;
    await tester.pumpAndSettle();
    await _tap(tester, find.byKey(const Key('target-clear-confirm')));
    expect(client.clearCalls, isEmpty);
    await _reveal(tester, find.byKey(const Key('target-previous-owner')));
    expect(find.byKey(const Key('target-previous-owner')), findsOneWidget);
  });

  testWidgets('confirmed clear then failed reload cannot replay the command',
      (tester) async {
    final client = TargetEvidenceFixtureClient()..failReadAfterClear = true;
    CoreStateVersionView? changed;
    await tester.pumpWidget(
        _app(client, details: true, onChanged: (version) => changed = version));
    await tester.pumpAndSettle();
    await _reviewClear(tester);
    await _tap(tester, find.byKey(const Key('target-clear-confirm')));
    await _reveal(tester, find.byKey(const Key('target-clear-success')));
    expect(changed, targetFixtureCommittedVersion);
    expect(client.clearCalls, hasLength(1));
    expect(client.detailMinimumVersions.last, targetFixtureCommittedVersion);
    await _reveal(tester, find.byKey(const Key('target-details-error')));
    expect(find.textContaining('clear was confirmed, but refresh failed'),
        findsOneWidget);
    client.failReadAfterClear = false;
    await _tap(tester, find.byKey(const Key('target-details-refresh')));
    expect(client.clearCalls, hasLength(1));
    await _tap(tester, find.byKey(const Key('target-observations')));
    await _reveal(tester, find.byKey(const Key('target-detail-empty')));
    expect(find.text('No retained path evidence'), findsOneWidget);
  });

  testWidgets(
      'pending clear keeps exact command through transport failure and independent Stop',
      (tester) async {
    MockBridge.reset();
    final bridge = testNetPilotBridge();
    final saved =
        await bridge.saveProfile(sampleConfig, sourceName: 'target-owner.yaml');
    MockBridge.startTunnelSnapshot(saved.profileId);
    final controller = HomeController(bridge: bridge);
    await controller.start();
    final client = TargetEvidenceFixtureClient(
        profile: controller.state.workspace.profile!)
      ..pendingClear = true;
    await tester
        .pumpWidget(_app(client, details: true, controller: controller));
    await tester.pumpAndSettle();
    await _reviewClear(tester);
    await _tap(tester, find.byKey(const Key('target-clear-confirm')));
    expect(client.clearCalls, hasLength(1));
    final command = client.clearCalls.single.$1;
    expect(command.profileId, client.profile.id);
    expect(command.configurationRevision, targetFixtureHash);
    expect(command.scopeIdentitySha256, targetFixtureHash);
    expect(command.scopeEpoch, 7);
    expect(command.target, targetFixtureIdentity);
    expect(command.targetEpoch, 1);
    await tester
        .tap(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable());
    await tester.pumpAndSettle();
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopping);
    expect(MockBridge.lastStopReason, TunnelStopReasonView.user);
    expect(client.clearCalls, hasLength(1));
    client.queryError = const NetPilotControlV1Exception('malformed query',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_TRANSPORT);
    await tester.tap(find.byKey(const Key('target-clear-query')));
    await tester.pumpAndSettle();
    expect(
        _commandFields(client.queryCalls.single.$1), _commandFields(command));
    expect(client.queryCalls.single.$2.toProto(),
        client.clearCalls.single.$2!.toProto());
    expect(find.byKey(const Key('target-clear-query')), findsOneWidget);
    client.queryError = null;
    await tester.tap(find.byKey(const Key('target-clear-query')));
    await tester.pumpAndSettle();
    expect(_commandFields(client.queryCalls.last.$1), _commandFields(command));
    expect(client.queryCalls.last.$2.toProto(),
        client.clearCalls.single.$2!.toProto());
    expect(client.clearCalls, hasLength(1));
    expect(find.byKey(const Key('target-clear-query')), findsNothing);
    await _reveal(tester, find.byKey(const Key('target-clear-success')));
    expect(find.byKey(const Key('target-clear-success')), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final terminal in [
    common.MutationState.MUTATION_STATE_OUTCOME_EVICTED,
    common.MutationState.MUTATION_STATE_EXPIRED
  ]) {
    testWidgets('$terminal does not claim a successful clear or submit anew',
        (tester) async {
      final client = TargetEvidenceFixtureClient()
        ..pendingClear = true
        ..queryState = terminal;
      await tester.pumpWidget(_app(client, details: true));
      await tester.pumpAndSettle();
      await _reviewClear(tester);
      await _tap(tester, find.byKey(const Key('target-clear-confirm')));
      await tester.tap(find.byKey(const Key('target-clear-query')));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('target-clear-success')), findsNothing);
      expect(find.byKey(const Key('target-clear-query')), findsNothing);
      expect(client.clearCalls, hasLength(1));
      await _reveal(tester, find.byKey(const Key('target-clear')));
      expect(
          tester
              .widget<OutlinedButton>(find.byKey(const Key('target-clear')))
              .onPressed,
          isNull);
    });
  }

  for (final language in AppLanguage.values) {
    testWidgets(
        'target details pending clear and Stop remain reachable 2x keyboard ${language.name}',
        (tester) async {
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.view.resetViewInsets);
      var stopped = 0;
      final client = TargetEvidenceFixtureClient()..pendingClear = true;
      await tester.pumpWidget(_app(client,
          details: true,
          scale: 2,
          language: language,
          onStop: () => stopped++));
      await tester.pumpAndSettle();
      await _reviewClear(tester);
      tester.view.viewInsets = const FakeViewPadding(bottom: 220);
      await tester.pumpAndSettle();
      final stop =
          find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable();
      expect(stop, findsOneWidget);
      final rect = tester.getRect(stop);
      await _tap(tester, find.byKey(const Key('target-clear-confirm')));
      final query = find.byKey(const Key('target-clear-query')).hitTestable();
      expect(query, findsOneWidget);
      expect(tester.getRect(query).bottom, lessThanOrEqualTo(420));
      expect(tester.getRect(stop).bottom, lessThanOrEqualTo(420));
      expect(rect.height, greaterThanOrEqualTo(48));
      await tester.tap(stop);
      await tester.pumpAndSettle();
      expect(stopped, 1);
      expect(client.clearCalls, hasLength(1));
      expect(tester.takeException(), isNull);
    });
  }
}

class _AddressFixtureClient extends TargetEvidenceFixtureClient
    implements TargetEvidenceAddressClientPort {
  final addressReads = <TargetAddressFilterView>[];
  final addressWaits = <Completer<TargetEvidencePageView>>[];

  @override
  Future<TargetEvidencePageView> listAddress(
      String profileId, TargetAddressFilterView address,
      {CoreStateVersionView? minimumStateVersion}) {
    addressReads.add(address);
    final request = Completer<TargetEvidencePageView>();
    addressWaits.add(request);
    return request.future;
  }
}

Widget _app(TargetEvidenceFixtureClient client,
    {bool details = false,
    bool inlineDetails = false,
    bool reduceMotion = true,
    TargetVerificationClientPort? verificationClient,
    bool useHomeShell = false,
    bool preferRecentProblems = false,
    AppLanguage language = AppLanguage.en,
    double scale = 1,
    String revision = '',
    int refreshRevision = 0,
    PageStorageBucket? browseStorage,
    String initialSearch = '',
    ValueNotifier<bool>? owner,
    HomeController? controller,
    TargetOperationCoordinator? operations,
    ValueChanged<CoreStateVersionView>? onChanged,
    AccessNavigation? navigation,
    ValueChanged<String>? onOpenDnsDiagnostics,
    VoidCallback? onStop}) {
  Widget controls(BuildContext context,
          {required bool localOperationInProgress, required bool compact}) =>
      controller == null
          ? Material(
              child: SizedBox(
                  width: double.infinity,
                  child: Semantics(
                      identifier: 'netpilot.stop_tunnel',
                      child: OutlinedButton(
                          style: OutlinedButton.styleFrom(
                              minimumSize: const Size(64, 48)),
                          onPressed: onStop ?? () {},
                          child: Text(language == AppLanguage.en
                              ? 'Disconnect'
                              : '断开连接')))))
          : HomeConnectionControls(
              controller: controller,
              localOperationInProgress: localOperationInProgress,
              compact: compact);
  final recordsPage = TargetEvidencePage(
      client: client,
      refreshRevision: refreshRevision,
      inlineDetails: inlineDetails,
      preferRecentProblems: preferRecentProblems,
      verificationClient: verificationClient,
      browseStorage: browseStorage,
      initialSearch: initialSearch,
      targetOperations: operations ?? client.targetOperations,
      profile: client.profile,
      configurationRevision: revision,
      connectionControlsBuilder: controls,
      onOpenDiagnostics: () {},
      navigation: navigation,
      onOpenDnsDiagnostics: onOpenDnsDiagnostics,
      onOpenConfiguration: () {});
  return TestControllerOwner(
      controller: controller,
      child: AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            debugShowCheckedModeBanner: false,
            theme: NetPilotTheme.data(),
            builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context).copyWith(
                    textScaler: TextScaler.linear(scale),
                    disableAnimations: reduceMotion),
                child: child!),
            home: details
                ? TargetDetailsPage(
                    client: client,
                    targetOperations: operations ?? client.targetOperations,
                    profile: client.profile,
                    target: targetFixtureIdentity,
                    connectionControlsBuilder: controls,
                    onOpenDiagnostics: () {},
                    onChanged: onChanged ?? (_) {},
                    isCurrentOwner: () => owner?.value ?? true,
                    authority: owner)
                : useHomeShell
                    ? HomeShell(
                        route: HomeRoute.activity,
                        page: recordsPage,
                        operation: const UiOperationState.idle(),
                        onRouteSelected: (_) {})
                    : Scaffold(body: recordsPage),
          )));
}

Future<void> _reveal(WidgetTester tester, Finder target) async {
  final scroll = find.descendant(
      of: find.byKey(const Key('target-details-scroll')),
      matching: find.byType(Scrollable));
  final list = find.descendant(
      of: find.byKey(const Key('target-list-scroll')),
      matching: find.byType(Scrollable));
  if (target.evaluate().isEmpty) {
    final source = (scroll.evaluate().isNotEmpty ? scroll : list).first;
    tester.state<ScrollableState>(source).position.jumpTo(0);
    await tester.pumpAndSettle();
    if (target.evaluate().isEmpty) {
      await tester.scrollUntilVisible(target, 200, scrollable: source);
    } else {
      await tester.ensureVisible(target);
    }
  } else {
    await tester.ensureVisible(target);
  }
  await tester.pumpAndSettle();
}

Future<void> _tap(WidgetTester tester, Finder target) async {
  await _reveal(tester, target);
  expect(target.hitTestable(), findsOneWidget);
  await tester.tap(target);
  await tester.pumpAndSettle();
}

Future<void> _reviewClear(WidgetTester tester) async {
  await _tap(tester, find.byKey(const Key('target-troubleshoot')));
  await _tap(tester, find.byKey(const Key('target-clear')));
  expect(find.byKey(const Key('target-clear-confirm')), findsOneWidget);
}

class _AffectedTrafficController extends HomeController {
  _AffectedTrafficController({required super.bridge});

  @override
  Future<RuntimeConfigView> readHomeTraffic(String profileId) async {
    final owner = currentRuntimeEvidenceOwner(
        profileId: profileId, tunnelStatus: state.tunnelStatus)!;
    return trafficSnapshot(owner, [
      (
        host: targetFixtureIdentity.value,
        exit: 'DIRECT',
        sent: 10,
        received: 0,
        concern: true,
        probe: false
      )
    ]).copyWith(stateVersion: state.runtimeConfig!.stateVersion);
  }
}

class _DiagnosticsHost extends _TargetHost {
  final observationLimits = <int>[];
  var exportOutcome = 'success';
  var exports = 0;

  @override
  Future<RuntimeConfigView> getRuntimeConfig(String profileId,
      {required int observationLimit,
      required int metricSampleLimit,
      required int changeHistoryLimit}) {
    observationLimits.add(observationLimit);
    return super.getRuntimeConfig(profileId,
        observationLimit: observationLimit,
        metricSampleLimit: metricSampleLimit,
        changeHistoryLimit: changeHistoryLimit);
  }

  @override
  Future<ExportDiagnosticsResultView> exportDiagnostics(String text,
      {required String fileName}) async {
    exports++;
    if (exportOutcome == 'failure') {
      throw StateError('export result unavailable');
    }
    return ExportDiagnosticsResultView(
        exported: exportOutcome == 'success', fileName: fileName, uri: '');
  }
}

class _HistoricalGrantHost extends _TargetHost
    implements EnhancementGrantClientProvider {
  final grants = grant_fixture.TargetPageClient();
  @override
  grant_fixture.TargetPageClient get enhancementGrants => grants;
}

class _TargetHost extends MockNetPilotControlV1Client
    implements TargetOperationIntentClientProvider {
  _TargetHost({int? scopedReadUnixMs})
      : _emptyScoped = _EmptyScopedHistory(snapshotUnixMs: scopedReadUnixMs),
        super(hostBinding: testControlV1HostBinding());
  TargetEvidenceClientPort? fixture;
  final _EmptyScopedHistory _emptyScoped;
  @override
  EnhancementTargetCacheClientPort get enhancementTargetCache => _emptyScoped;
  final intentStore = TargetIntentFixtureStore();
  @override
  TargetOperationIntentClientPort get targetOperationIntentClient =>
      intentStore;
  @override
  TargetEvidenceClientPort? get targetEvidenceClient => fixture;
}

// This focused Host has no scoped history. It advertises a valid detached
// empty read instead of inheriting the legacy Mock service's unsupported162.
class _EmptyScopedHistory extends CacheFixtureClient {
  _EmptyScopedHistory({this.snapshotUnixMs});

  final int? snapshotUnixMs;

  @override
  Future<EnhancementTargetCachePage> read(String profileId,
      {TargetIdentityView? target,
      int? limit,
      CoreStateVersionView? minimumStateVersion}) async {
    reads++;
    readTargets.add(target);
    final now = snapshotUnixMs ?? DateTime.now().millisecondsSinceEpoch;
    final version = minimumStateVersion ?? targetFixtureVersion;
    final result =
        cacheRead(entries: [], selectedTarget: target, snapshotUnixMs: now)
          ..profileId = profileId
          ..sourceStateVersion = common.StateVersion(
              lineage: version.lineage, generation: Int64(version.generation));
    return EnhancementTargetCachePage(result,
        target: target,
        limit: limit ?? (target == null ? 8 : 2),
        receivedUnixMs: now);
  }
}

class _UnavailableStore extends TargetIntentFixtureStore {
  bool unavailable = true;
  @override
  Future<TargetOperationIntentSnapshotView> read() async {
    if (unavailable) throw StateError('storage unavailable');
    return super.read();
  }
}

class _OwnerChangeStore extends TargetIntentFixtureStore {
  _OwnerChangeStore(this.afterCreate);
  final VoidCallback afterCreate;
  @override
  Future<TargetOperationIntentSnapshotView> create(
      String revision, PendingTargetOperationView intent) async {
    final saved = await super.create(revision, intent);
    afterCreate();
    return saved;
  }
}

Object _commandFields(TargetClearCommandView command) => (
      command.profileId,
      command.configurationRevision,
      command.scopeIdentitySha256,
      command.scopeEpoch,
      command.target,
      command.targetEpoch
    );
