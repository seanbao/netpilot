import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/design/connection_controls.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_dialogs.dart';
import 'package:netpilot/home/home_page_presenter.dart';
import 'package:netpilot/rules/enhancement_grants_page.dart';

import 'enhancement_grants_page_test.dart' as editor;
import 'ordinary_traffic_setup_test.dart' as ordinary;
import 'support/control_v1_test_support.dart';
import 'support/enhancement_cache_fixtures.dart';
import 'support/tunnel_status_fixtures.dart';
import 'target_enhancement_grant_test.dart' as targets;

class _ScenarioClient extends editor.Grants {
  bool noBackup = false;
  bool omitBackgroundConfirmation = false;
  List<pb.EnhancementGrantGroupChoice>? catalog;
  final rows = [
    ordinary.rule(0, exit: 'DIRECT'),
    ordinary.rule(1, exit: 'Proxy')..adapterIsGroup = true,
  ];

  @override
  Future<pb.ReadEnhancementGrantChoicesResponse> choices(
      pb.ReadEnhancementGrantChoicesRequest request) async {
    final page = await super.choices(request);
    if (request.kind == ordinary.rules) {
      page
        ..groups.clear()
        ..rules.addAll(rows)
        ..totalChoices = rows.length
        ..nextOffset = rows.length;
    } else if (catalog case final groups?) {
      page
        ..groups.clear()
        ..groups.addAll(groups)
        ..totalChoices = groups.length
        ..nextOffset = groups.length;
    } else if (noBackup) {
      page.groups.single.effectiveMemberCount = 0;
    }
    return page;
  }

  @override
  Future<pb.EnhancementGrantReview> preview(
      pb.PreviewEnhancementGrantRequest request) async {
    final review = await super.preview(request);
    if (omitBackgroundConfirmation) {
      review.permissions.clearBackgroundHandshake();
    }
    // The confirmation sheet must use the review's count, even when the
    // earlier group choices had a different count.
    review.originalGroup.effectiveMemberCount = 7;
    if (request.hasRule()) {
      final row = rows[request.rule.bindingOrdinal];
      review.scope.rule = pb.EnhancementGrantRuleBinding(
        bindingOrdinal: row.bindingOrdinal,
        ruleSpace: row.ruleSpace,
        ruleFingerprint: row.ruleFingerprint,
        kind: row.kind,
        value: row.value,
        originalAdapter: row.originalAdapter,
        originalAdapterType: row.adapterIsGroup ? 'group' : 'direct',
        originalAdapterSha256: editor.h(),
        originalGroup: row.adapterIsGroup ? targets.scope('group').group : null,
      );
      if (!row.adapterIsGroup) {
        // The Core wire response includes an empty group message for DIRECT.
        review.originalGroup = pb.EnhancementGrantGroupChoice();
      }
    }
    return review;
  }
}

class _ConfigHost extends MockNetPilotControlV1Client {
  _ConfigHost() : super(hostBinding: testControlV1HostBinding());
  final _grants = _ScenarioClient();
  final _intents = CacheIntentStore();

  @override
  _ScenarioClient get enhancementGrants => _grants;
  @override
  CacheIntentStore get targetOperationIntentClient => _intents;
}

Finder _key(String id) => find.byKey(Key(id));

Future<void> _tap(WidgetTester t, Finder finder) async {
  await t.ensureVisible(finder);
  await t.pumpAndSettle();
  expect(finder.hitTestable(), findsOneWidget);
  await t.tap(finder);
  await t.pumpAndSettle();
}

pb.EnhancementGrantPermissionIntent _intent({
  bool within = false,
  bool fromDirect = false,
  bool toDirect = false,
  bool hedge = false,
  bool probe = false,
  List<String> otherGroups = const [],
}) =>
    pb.EnhancementGrantPermissionIntent(
        withinOriginalGroup: within,
        directToProxy: fromDirect,
        proxyToDirect: toDirect,
        otherGroupNames: otherGroups,
        activeProbe: probe,
        backgroundHandshake: probe ? true : null,
        hedge: hedge);

enum _Scope { group, directRule, proxyRule, directTarget, proxyTarget }

Widget _sessionStrip(BuildContext context,
        {required bool localOperationInProgress, required bool compact}) =>
    ConnectionControlBar(
      compact: compact,
      profile: ProfileView.fromJson(
          const {'id': 'p', 'source_name': 'Daily.yaml', 'engine': 'mihomo'}),
      tunnelStatus: tunnelStatusFixture(
        state: TunnelLifecycleStateView.running,
        profileId: 'p',
        hostRuntimeActive: true,
        ingressActive: true,
        controlEndpointActive: true,
        nativeOwnerConfirmed: true,
        monitor: const RuntimeMonitorStatusView(
            connectionState: RuntimeMonitorConnectionStateView.connected),
      ),
      busy: localOperationInProgress,
      stopInProgress: false,
      failureResolutionInProgress: false,
      onStartTunnel: () {},
      onRunSecondaryTunnelAction: () {},
    );

void main() {
  for (final language in AppLanguage.values) {
    String label(String zh, String en) => language == AppLanguage.zh ? zh : en;
    for (final viewport in [
      const Size(320, 640),
      const Size(360, 740),
      const Size(780, 360),
      const Size(960, 780),
      const Size(860, 609),
      const Size(609, 860)
    ]) {
      testWidgets(
          'Background consent has readable bounds and resets at $viewport $language',
          (tester) async {
        final client = _ScenarioClient();
        await editor.show(tester, client,
            connectionControlsBuilder: _sessionStrip,
            viewport: viewport,
            textScale: 1.3,
            language: language,
            theme: NetPilotTheme.data());
        await _tap(tester, _key('grant-quick-preview-fastest'));
        expect(client.lastPreview!.permissions.backgroundHandshake, false);
        expect(_key('grant-reviewed-background'), findsNothing);
        await editor.closeReview(tester);
        await _tap(tester, _key('grant-preset-custom'));
        final probe = _key('grant-active-probe');
        final direction = find.widgetWithText(CheckboxListTile,
            label('单独允许代理 → 直连', 'Separately allow proxy → DIRECT'));
        await _tap(tester, probe);
        expect(tester.widget<CheckboxListTile>(probe).value, true);
        await _tap(tester, direction);
        expect(tester.widget<CheckboxListTile>(probe).value, false);
        expect(tester.widget<CheckboxListTile>(probe).onChanged, isNull);
        await _tap(tester, direction);
        expect(tester.widget<CheckboxListTile>(probe).value, false);
        await _tap(tester, probe);
        await _tap(tester, _key('grant-preview'));
        final notice = _key('grant-reviewed-background');
        expect(notice, findsOneWidget);
        expect(
            find.descendant(
                of: notice,
                matching: find.textContaining(label('仅限 MATCH', 'MATCH only'))),
            findsOneWidget);
        expect(
            find
                .text(label('保存并允许后台比较', 'Allow checks and save'))
                .hitTestable(),
            findsOneWidget);
        expect(_key('grant-review-close').hitTestable(), findsOneWidget);
        expect(find.text(label('VPN 已连接', 'VPN connected')).hitTestable(),
            findsOneWidget);
        expect(
            find.text(label('断开', 'Disconnect')).hitTestable(), findsOneWidget);
        expect(
            find.descendant(
                of: notice,
                matching: find.textContaining(label('低延迟', 'Low latency'))),
            findsOneWidget);
        expect(
            find
                .descendant(
                    of: notice,
                    matching: find.textContaining(label('直连 IP', 'direct IP')))
                .hitTestable(),
            findsOneWidget);
        expect(
            find.descendant(
                of: notice, matching: find.textContaining('Fake-IP')),
            findsOneWidget);
        expect(
            find.descendant(
                of: notice,
                matching: find.textContaining(label('12 组', '12 pairs'))),
            findsOneWidget);
        expect(client.lastPreview!.permissions.backgroundHandshake, true);
        expect(client.sends, 0);
        expect(_key('grant-confirm').hitTestable(), findsOneWidget);
        expect(tester.takeException(), isNull);
        await editor.closeReview(tester);
        expect(client.sends, 0);
      });
    }
  }
  testWidgets('A preview losing background consent cannot be confirmed',
      (tester) async {
    final client = _ScenarioClient()..omitBackgroundConfirmation = true;
    await editor.show(tester, client);
    await _tap(tester, _key('grant-preset-custom'));
    await _tap(tester, find.widgetWithText(CheckboxListTile, '单独允许代理 → 直连'));
    await _tap(tester, _key('grant-active-probe'));
    await _tap(tester, _key('grant-preview'));
    expect(client.lastPreview!.permissions.backgroundHandshake, true);
    expect(_key('grant-confirm'), findsNothing);
    expect(client.sends, 0);
  });

  for (final language in AppLanguage.values) {
    final zh = language == AppLanguage.zh;
    for (final scope in _Scope.values) {
      final target =
          scope == _Scope.directTarget || scope == _Scope.proxyTarget;
      final direct = scope == _Scope.directRule || scope == _Scope.directTarget;
      final rule = scope == _Scope.proxyRule || scope == _Scope.directRule;
      for (final viewport in [const Size(360, 740), const Size(1070, 760)]) {
        testWidgets('${language.name} ${scope.name} presets at $viewport, 1.3x',
            (tester) async {
          final store = CacheIntentStore();
          final editor.Grants client;
          if (target) {
            final host = targets.TargetPageClient()
              ..ambiguous = false
              ..directMatch = direct
              ..store = store;
            client = host;
            final owner = targets.coordinator(host, store);
            addTearDown(owner.dispose);
            await owner.refresh();
            await targets.showTarget(tester, host, owner,
                targetOnly: true,
                language: language,
                viewport: viewport,
                textScale: 1.3);
            expect(find.byType(RadioGroup<int>), findsNothing);
            expect(find.text(zh ? '实际规则' : 'Actual rules'), findsNothing);
          } else {
            client = _ScenarioClient();
            await editor.show(tester, client,
                intentStore: store,
                language: language,
                viewport: viewport,
                textScale: 1.3,
                theme: NetPilotTheme.data());
            expect(
                tester
                    .widget<RadioGroup<String>>(find.byType(RadioGroup<String>))
                    .groupValue,
                'Proxy');
            if (rule) {
              await _tap(tester, find.text(zh ? '实际规则' : 'Actual rules'));
              await _tap(
                  tester,
                  find.byWidgetPredicate((w) =>
                      w is RadioListTile<int> && w.value == (direct ? 0 : 1)));
            }
          }

          expect(
              find.text(zh ? '仅组内优选' : 'Original group only'), findsOneWidget);
          expect(
              find.text(
                  zh ? '跨界竞速（推荐）' : 'Cross-boundary + race (Recommended)'),
              findsOneWidget);
          expect(find.text(zh ? '自定义边界' : 'Custom boundaries'), findsOneWidget);
          expect(_key('grant-within'), findsNothing);
          expect(client.previews, 0);
          expect(client.prepares, 0);
          expect(client.sends, 0);

          if (direct) {
            expect(
                tester
                    .widget<Semantics>(_key('grant-preset-safe'))
                    .properties
                    .enabled,
                false);
            expect(_key('grant-quick-preview-safe'), findsNothing);
            expect(
                find.textContaining(
                    zh ? '「Proxy」的当前节点' : 'current node in Proxy'),
                findsOneWidget);
          } else {
            await _tap(tester, _key('grant-quick-preview-safe'));
            expect(client.lastPreview!.permissions, _intent(within: true));
            expect(tester.widget<Text>(_key('grant-reviewed-crossing')).data,
                contains(zh ? '禁止跨边界比较' : 'comparison is off'));
            expect(tester.widget<Text>(_key('grant-reviewed-hedge')).data,
                contains(zh ? '竞速关闭' : 'racing are off'));
            expect(_key('grant-confirm').hitTestable(), findsOneWidget);
            await editor.closeReview(tester);
          }
          await _tap(tester, _key('grant-preset-custom'));
          final probe =
              tester.widget<CheckboxListTile>(_key('grant-active-probe'));
          expect(probe.onChanged, isNull);
          expect(probe.value, isFalse);
          expect(client.previews, direct ? 0 : 1);
          expect(client.sends, 0);

          await _tap(tester, _key('grant-quick-preview-fastest'));
          final request = client.lastPreview!;
          expect(
              request.permissions,
              _intent(
                  within: !direct,
                  fromDirect: direct,
                  toDirect: !direct,
                  hedge: true,
                  otherGroups: direct ? ['Proxy'] : []));
          expect(request.hasTarget(), target);
          expect(request.hasRule(), rule);
          expect(request.hasGroup(), scope == _Scope.group);
          final scopeText =
              tester.widget<Text>(_key('grant-reviewed-scope')).data!;
          final scopeCard = tester.getRect(_key('grant-scope-card'));
          final permissionCard = tester.getRect(_key('grant-permissions-card'));
          if (viewport.width > 1000) {
            expect(scopeCard.right, lessThan(permissionCard.left));
            expect(scopeCard.top, permissionCard.top);
          } else {
            expect(scopeCard.bottom, lessThan(permissionCard.top));
            expect(scopeCard.left, permissionCard.left);
          }
          if (target) {
            expect(request.target.target.value, cacheTarget.value);
            expect(request.target.observationRef, 'native-observation-a');
            expect(scopeText, contains('${cacheTarget.value}:443 · TCP'));
          } else if (rule) {
            expect(request.rule.bindingOrdinal, direct ? 0 : 1);
            expect(scopeText,
                contains(direct ? 'site0.example' : 'site1.example'));
          } else {
            expect(request.group.groupName, 'Proxy');
            expect(scopeText,
                contains(zh ? '策略组 · Proxy' : 'Proxy group · Proxy'));
          }
          final candidates =
              tester.widget<Text>(_key('grant-reviewed-candidates')).data!;
          expect(candidates, contains(direct || target ? '2' : '7'));
          if (direct) {
            expect(candidates, contains('DIRECT'));
            expect(candidates, contains('Proxy'));
          }
          expect(tester.widget<Text>(_key('grant-reviewed-crossing')).data,
              contains(zh ? '可比较直连' : 'allows DIRECT'));
          expect(tester.widget<Text>(_key('grant-reviewed-hedge')).data,
              contains(zh ? '最多两条授权线路' : 'up to two authorized paths'));
          final notice =
              tester.widget<Text>(_key('grant-reviewed-hedge')).data!;
          expect(
              notice,
              contains(zh
                  ? '命中 MATCH 的普通 TCP 连接在符合条件时可并行建连'
                  : 'parallel TCP setup'));
          expect(
              notice,
              contains(
                  zh ? '备选代理可见目标' : 'backup proxy can see the destination'));
          expect(
              notice,
              contains(zh
                  ? '应用请求只发一次'
                  : 'Only the winner carries application data'));
          final guarantee =
              tester.widget<Text>(_key('grant-reviewed-guarantee')).data!;
          for (final term in zh
              ? ['后续新连接', '不修改原 YAML', '随时可撤销']
              : [
                  'future new connections',
                  'YAML stays unchanged',
                  'revoke permission at any time'
                ]) {
            expect(guarantee, contains(term));
          }
          expect(_key('grant-confirm').hitTestable(), findsOneWidget);
          expect(client.previews, direct ? 1 : 2);
          expect(client.prepares, 0);
          expect(client.sends, 0);
          expect(store.creates, 0);
          await _tap(tester, _key('grant-confirm'));
          expect(
              client.lastPreparedCommand!.hasConfirmEnhancementGrant(), isTrue);
          expect(client.sends, 1);
          expect(store.creates, 1);
          expect(tester.takeException(), isNull);
        });
      }
    }
  }

  testWidgets(
      'MATCH,DIRECT compares all eligible siblings even if the selector currently uses DIRECT',
      (t) async {
    final client = _ScenarioClient()
      ..catalog = [
        pb.EnhancementGrantGroupChoice(
            name: 'Proxy',
            kind: 'Selector',
            selectionMode: 'selector',
            rawSelected: 'DIRECT',
            effectiveMemberCount: 5),
      ];
    client.rows[0] = ordinary.rule(0, kind: 'Match', exit: 'DIRECT');
    await editor.show(t, client, language: AppLanguage.en);
    await _tap(t, find.text('Actual rules'));
    await _tap(t, find.byType(RadioListTile<int>).first);
    expect(find.textContaining('all eligible nodes in Proxy'), findsOneWidget);
    expect(find.textContaining('current node in Proxy'), findsNothing);
    await _tap(t, _key('grant-quick-preview-fastest'));
    expect(client.lastPreview!.permissions,
        _intent(fromDirect: true, hedge: true, otherGroups: ['Proxy']));
    expect(t.widget<Text>(_key('grant-reviewed-candidates')).data,
        'DIRECT and all eligible nodes in Proxy');
    expect(
        find.textContaining('group default stays unchanged'), findsOneWidget);
    expect(client.prepares, 0);
    expect(client.sends, 0);
  });

  testWidgets(
      'a usable selector is suggested and can be switched without consent',
      (t) async {
    pb.EnhancementGrantGroupChoice group(String name, String kind, int count) =>
        pb.EnhancementGrantGroupChoice(
            name: name, kind: kind, effectiveMemberCount: count);
    final client = _ScenarioClient()
      ..catalog = [
        group('Empty', 'Selector', 0),
        group('Fallback', 'Fallback', 2),
        group('Primary', 'Selector', 1),
        group('Second', 'Selector', 4),
      ];
    await editor.show(t, client, language: AppLanguage.en);
    final selection = find.byType(RadioGroup<String>);
    expect(t.widget<RadioGroup<String>>(selection).groupValue, 'Primary');
    await _tap(t, find.text('Change proxy group'));
    await _tap(t, find.widgetWithText(RadioListTile<String>, 'Second'));
    expect(t.widget<RadioGroup<String>>(selection).groupValue, 'Second');
    expect(client.previews, 0);
    await _tap(t, _key('grant-quick-preview-safe'));
    expect(client.lastPreview!.group.groupName, 'Second');
    expect(client.lastPreview!.permissions, _intent(within: true));
    expect(client.sends, 0);
  });

  testWidgets('changing scopes retires the quick draft and its reviewed lease',
      (t) async {
    final client = _ScenarioClient();
    await editor.show(t, client, language: AppLanguage.en);
    await _tap(t, _key('grant-quick-preview-fastest'));
    await editor.closeReview(t);
    await _tap(t, find.text('Actual rules'));
    await _tap(t, find.byType(RadioListTile<int>).first);
    expect(t.widget<OutlinedButton>(_key('grant-preview')).onPressed, isNull);
    expect(_key('grant-draft-scope'), findsNothing);
    expect(client.previews, 1);
    await _tap(t, _key('grant-quick-preview-fastest'));
    expect(client.lastPreview!.permissions,
        _intent(fromDirect: true, hedge: true, otherGroups: ['Proxy']));
    await editor.closeReview(t);
    await _tap(t, find.byType(RadioListTile<int>).last);
    expect(t.widget<OutlinedButton>(_key('grant-preview')).onPressed, isNull);
    expect(client.previews, 2);
    expect(client.prepares, 0);
    expect(client.sends, 0);
  });

  testWidgets('manual refresh rebinds a rule by its reviewed identity',
      (t) async {
    final client = _ScenarioClient();
    await editor.show(t, client, language: AppLanguage.en);
    await _tap(t, find.text('Actual rules'));
    await _tap(t,
        find.widgetWithText(RadioListTile<int>, 'Exact domain site1.example'));
    await _tap(t, _key('grant-preset-safe'));
    final moved = client.rows[1].deepCopy()..bindingOrdinal = 0;
    final other = client.rows[0].deepCopy()..bindingOrdinal = 1;
    client.rows.replaceRange(0, 2, [moved, other]);
    await _tap(t, find.byTooltip('Refresh'));
    final selection = find.byType(RadioGroup<int>);
    expect(t.widget<RadioGroup<int>>(selection).groupValue, 0);
    expect(client.previews, 0);
    await _tap(t, _key('grant-preview'));
    expect(client.lastPreview!.rule.bindingOrdinal, 0);
    expect(client.lastReview!.scope.rule.value, 'site1.example');
    await editor.closeReview(t);

    client.rows[0] = moved.deepCopy()..ruleFingerprint = editor.h('b');
    await _tap(t, find.byTooltip('Refresh'));
    expect(t.widget<RadioGroup<int>>(selection).groupValue, isNull);
    expect(t.widget<OutlinedButton>(_key('grant-preview')).onPressed, isNull);
    expect(client.previews, 1);
    expect(client.prepares, 0);
    expect(client.sends, 0);
  });

  testWidgets('refresh keeps the exact observed target match or clears it',
      (t) async {
    final client = targets.TargetPageClient();
    final owner = targets.coordinator(client, CacheIntentStore());
    addTearDown(owner.dispose);
    await owner.refresh();
    await targets.showTarget(t, client, owner, targetOnly: true);
    final choices = find.byType(RadioListTile<String>);
    final selection = find.byType(RadioGroup<String>);
    await _tap(t, choices.last);
    await _tap(t, _key('grant-preset-safe'));
    await _tap(t, find.byTooltip('Refresh'));
    expect(t.widget<RadioGroup<String>>(selection).groupValue,
        'native-observation-b');

    client.ambiguous = false;
    await _tap(t, find.byTooltip('Refresh'));
    expect(
        t.widget<RadioListTile<String>>(choices).value, 'native-observation-a');
    expect(t.widget<RadioGroup<String>>(selection).groupValue, isNull);
    expect(t.widget<OutlinedButton>(_key('grant-preview')).onPressed, isNull);
    expect(client.previews, 0);
    expect(client.prepares, 0);
    expect(client.sends, 0);
  });

  testWidgets('an exact UDP target can compare paths without a TLS race',
      (t) async {
    final client = targets.TargetPageClient()
      ..ambiguous = false
      ..endpoint = TargetIdentityView(
          kind: cacheTarget.kind,
          value: cacheTarget.value,
          port: 443,
          protocol: 'udp',
          family: 'ipv4');
    final store = CacheIntentStore();
    final owner = targets.coordinator(client, store);
    addTearDown(owner.dispose);
    await owner.refresh();
    await targets.showTarget(t, client, owner, targetOnly: true);
    await _tap(t, _key('grant-quick-preview-fastest'));
    expect(client.lastPreview!.target.target.protocol, 'udp');
    expect(
        client.lastPreview!.permissions, _intent(within: true, toDirect: true));
    expect(t.widget<Text>(_key('grant-reviewed-scope')).data,
        contains('UDP · IPv4'));
    expect(t.widget<Text>(_key('grant-reviewed-hedge')).data,
        contains('racing are off'));
    expect(store.creates, 0);
  });

  testWidgets(
      'DIRECT without an eligible backup cannot select or preview fastest',
      (t) async {
    final client = _ScenarioClient()..noBackup = true;
    await editor.show(t, client, language: AppLanguage.en);
    expect(
        t
            .widget<RadioGroup<String>>(find.byType(RadioGroup<String>))
            .groupValue,
        isNull);
    await _tap(t, find.text('Actual rules'));
    await _tap(t, find.byType(RadioListTile<int>).first);
    expect(find.textContaining('No eligible proxy group'), findsOneWidget);
    expect(find.text('Cross-boundary + race'), findsOneWidget);
    expect(find.text('Cross-boundary + race (Recommended)'), findsNothing);
    final fastest = _key('grant-preset-boost');
    expect(t.widget<Semantics>(fastest).properties.enabled, isFalse);
    await _tap(t, fastest);
    expect(t.widget<Semantics>(fastest).properties.selected, isFalse);
    expect(_key('grant-quick-preview-fastest'), findsNothing);
    expect(t.widget<OutlinedButton>(_key('grant-preview')).onPressed, isNull);
    expect(client.previews, 0);
    expect(client.prepares, 0);
    expect(client.sends, 0);
  });

  testWidgets(
      'a quick preview in flight is read-only and cancellation retains its lease',
      (t) async {
    final gate = Completer<void>();
    final client = _ScenarioClient()..previewGate = gate;
    await editor.show(t, client, language: AppLanguage.en);
    final quick = _key('grant-quick-preview-fastest');
    await t.ensureVisible(quick);
    await t.tap(quick);
    await t.pump();
    expect(_key('grant-preview-busy'), findsOneWidget);
    expect(t.widget<TextButton>(quick).onPressed, isNull);
    expect(client.previews, 1);
    expect(client.prepares, 0);
    gate.complete();
    await t.pumpAndSettle();
    await editor.closeReview(t);
    await _tap(t, quick);
    expect(client.previews, 1);
    await editor.closeReview(t);
    await _tap(t, _key('grant-preset-custom'));
    await _tap(t, _key('grant-hedge'));
    await _tap(t, _key('grant-active-probe'));
    await _tap(t, _key('grant-preview'));
    expect(client.lastPreview!.permissions,
        _intent(within: true, toDirect: true, probe: true));
    expect(_key('grant-reviewed-background'), findsOneWidget);
    expect(t.widget<Text>(_key('grant-reviewed-hedge')).data,
        contains('racing are off'));
    expect(client.previews, 2);
    expect(client.sends, 0);
  });

  testWidgets(
      'grant preset advice leaves ranking and permissions under explicit control',
      (t) async {
    final client = _ScenarioClient();
    var opens = 0;
    await editor.show(t, client,
        viewport: const Size(360, 640),
        textScale: 1.3,
        currentPolicyId: 'stable-v1',
        currentPolicyName: '稳定优先',
        onOpenRoutingPolicy: () => opens++);
    final contextLine = find.text('当前全局排序偏好：「稳定优先」· 授权仅决定允许换线的范围与边界');
    await t.scrollUntilVisible(contextLine, 150,
        scrollable: find.byType(Scrollable).first);
    await _tap(t, _key('grant-preset-safe'));
    expect(find.text('调整排序偏好'), findsNothing);
    await _tap(t, _key('grant-preset-boost'));
    expect(client.previews, 0);
    expect(opens, 0);
    await _tap(t, find.text('调整排序偏好'));
    expect(opens, 1);
    await _tap(t, _key('grant-quick-preview-fastest'));
    expect(client.lastPreview!.permissions.hedge, isTrue);
    expect(find.text('调整排序偏好').last, findsOneWidget);
    await _tap(t, _key('grant-confirm'));
    expect((client.sends, opens), (1, 1));
    expect(t.takeException(), isNull);
  });

  testWidgets('each Config boundary and Review open the scenario editor',
      (t) async {
    MockBridge.reset();
    final host = _ConfigHost();
    final bridge = testNetPilotBridge(controlV1Client: host);
    await bridge.saveProfile(sampleConfig, sourceName: 'Quick authorization');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    controller.selectRoute(HomeRoute.advancedProfiles);
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(1070, 760);
    addTearDown(t.view.reset);
    await t.pumpWidget(AppStringsScope(
        language: AppLanguage.zh,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: Scaffold(
                body: Builder(
                    builder: (context) => HomePagePresenter(
                            controller: controller,
                            dialogs: HomeDialogs(context))
                        .build(context))))));
    await t.pumpAndSettle();
    for (final title in ['组内选线', '跨策略组选路', '直连与代理互切', '管理授权']) {
      final card = find.text(title);
      await t.scrollUntilVisible(card, 180,
          scrollable: find.byType(Scrollable).first);
      await t.ensureVisible(card);
      if (title != '管理授权') {
        expect(t.getSemantics(card).flagsCollection.isButton, isTrue);
        expect(
            t
                .getSemantics(card)
                .getSemanticsData()
                .hasAction(SemanticsAction.tap),
            isTrue);
      }
      await _tap(t, card);
      final page =
          t.widget<EnhancementGrantsPage>(find.byType(EnhancementGrantsPage));
      expect(page.ordinaryTraffic, false);
      expect(page.targetOnly, false);
      expect(page.showPresetsFirst, true);
      expect(find.text('快速授权'), findsOneWidget);
      expect(host.enhancementGrants.previews, 0);
      expect(host.enhancementGrants.sends, 0);
      await t.pageBack();
      await t.pumpAndSettle();
    }
  });
}
