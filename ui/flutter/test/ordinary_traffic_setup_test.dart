import 'dart:async';
import 'dart:math' as math;

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/home/ordinary_traffic_entry.dart';
import 'package:netpilot/rules/daily_rule_draft.dart';
import 'package:netpilot/rules/ordinary_traffic_scope.dart';
import 'enhancement_grants_page_test.dart'
    show Grants, GrantSourceAuthority, show, h, version;
import 'target_enhancement_grant_test.dart' show record, savedSlot;

const rules = pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE;
const groups =
    pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP;

pb.EnhancementGrantRuleChoice rule(int ordinal,
        {String kind = 'Domain',
        String space = 'main',
        String exit = 'Review',
        bool disabled = false}) =>
    pb.EnhancementGrantRuleChoice(
        bindingOrdinal: ordinal,
        ruleIndex: ordinal,
        ruleSpace: space,
        kind: kind,
        value: kind == 'Match' ? '' : 'site$ordinal.example',
        ruleFingerprint: h(),
        descriptorKnown: true,
        originalAdapter: exit,
        adapterKind: exit == 'DIRECT' ? 'Direct' : 'Selector',
        adapterIsGroup: exit == 'Review',
        disposition: exit == 'REJECT' ? 'reject' : 'route',
        disabled: disabled);

class OrdinaryHost extends Grants {
  OrdinaryHost(this.rows);
  final List<pb.EnhancementGrantRuleChoice> rows;
  bool changeBetweenPages = false, customPermission = false;
  int otherGroupSize = 2;
  Completer<void>? desiredGate;
  final offsets = <int>[];
  @override
  Future<pb.ReadEnhancementGrantChoicesResponse> choices(
      pb.ReadEnhancementGrantChoicesRequest q) async {
    if (q.kind == groups) {
      final all = await super.choices(q);
      // Use native selectors. Ordinary fixture groups have a single exit
      // unless a test supplies siblings or a full failover catalog.
      for (final group in all.groups) {
        group.selectionMode = 'selector';
        group.effectiveMemberCount = group.name == 'Other' ? otherGroupSize : 1;
      }
      final end = math.min(q.offset + q.limit, all.groups.length);
      return all.deepCopy()
        ..groups.clear()
        ..groups.addAll(all.groups.sublist(q.offset, end))
        ..nextOffset = end;
    }
    offsets.add(q.offset);
    final end = math.min(q.offset + q.limit, rows.length);
    return pb.ReadEnhancementGrantChoicesResponse(
        profileId: 'p',
        configurationRevision: h(),
        sourceStateVersion: q.expectedStateVersion,
        kind: rules,
        totalChoices: rows.length,
        nextOffset: end,
        catalogIdentitySha256:
            changeBetweenPages && q.offset > 0 ? h('c') : h(),
        rules: rows.sublist(q.offset, end));
  }

  pb.EnhancementGrantRuleBinding binding(pb.EnhancementGrantRuleChoice r) =>
      pb.EnhancementGrantRuleBinding(
          ruleSpace: r.ruleSpace,
          bindingOrdinal: r.bindingOrdinal,
          ruleFingerprint: r.ruleFingerprint,
          kind: r.kind,
          value: r.value,
          originalAdapter: r.originalAdapter,
          originalAdapterType: r.adapterIsGroup
              ? 'group'
              : r.originalAdapter == 'DIRECT'
                  ? 'direct'
                  : 'node',
          originalAdapterSha256: h());
  @override
  Future<pb.EnhancementGrantReview> preview(
      pb.PreviewEnhancementGrantRequest q) async {
    final v = await super.preview(q);
    v.scope =
        pb.EnhancementGrantScope(rule: binding(rows[q.rule.bindingOrdinal]));
    v.permissions = pb.EnhancementGrantPermissions(
        withinOriginalGroup: q.permissions.withinOriginalGroup,
        directToProxy: q.permissions.directToProxy,
        proxyToDirect: q.permissions.proxyToDirect,
        activeProbe: q.permissions.activeProbe,
        backgroundHandshake: q.permissions.backgroundHandshake ? true : null,
        hedge: q.permissions.hedge,
        otherGroups: q.permissions.otherGroupNames.map((n) =>
            pb.EnhancementGrantGroupBinding(
                name: n, semanticSha256: h(), memberSetSha256: h())));
    return v;
  }

  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profile) async {
    await desiredGate?.future;
    final v = await super.read(profile);
    if (v.slots.isNotEmpty) {
      final r = v.slots.single.record;
      r.origin = 'explicit_review_confirm';
      r.source.configurationRevision = v.configurationRevision;
      r.scope = pb.EnhancementGrantScope(
          rule: binding(rows.lastWhere((r) => r.ruleSpace == 'main')));
      r.permissions = lastReview?.permissions.deepCopy() ??
          pb.EnhancementGrantPermissions(
              withinOriginalGroup: customPermission,
              proxyToDirect: true,
              directToProxy: false,
              activeProbe: false,
              hedge: false);
    }
    return v;
  }
}

class _MatchAndGroupHost extends OrdinaryHost {
  _MatchAndGroupHost(super.rows);

  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profile) async {
    final response = await super.read(profile);
    final slot = response.slots.single;
    final group = pb.EnhancementGrantGroupBinding(
        name: 'Review', semanticSha256: h(), memberSetSha256: h('3'));
    slot.record.scope.rule.originalGroup = group;
    response.slots.add(slot.deepCopy()
      ..scopeSha256 = h('2')
      ..record.recordId = 'egr1:${'a' * 32}'
      ..record.scope = pb.EnhancementGrantScope(group: group.deepCopy()));
    return response;
  }
}

class _GuidedMatchHost extends OrdinaryHost {
  _GuidedMatchHost(super.rows);

  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profile) async {
    final response = await super.read(profile);
    if (saved) {
      response.collectionRevision = h('c');
      response.slots.single.scopeSha256 = h();
    }
    return response;
  }
}

class _HomeScopes extends Grants {
  _HomeScopes(this.slots);
  final List<pb.EnhancementGrantSlot> slots;
  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profile) async =>
      (await super.read(profile))..slots.addAll(slots);
}

class _AdmissionHost extends OrdinaryHost {
  _AdmissionHost(super.rows);

  final ruleVersions = <int>[];
  bool driftOnContinuation = false;
  bool foreignLineage = false;

  @override
  Future<pb.ReadEnhancementGrantChoicesResponse> choices(
      pb.ReadEnhancementGrantChoicesRequest request) async {
    final response = await super.choices(request);
    if (request.kind != rules) return response;
    ruleVersions.add(request.expectedStateVersion.generation.toInt());
    final state = response.sourceStateVersion.deepCopy()
      ..generation = Int64(request.offset > 0 && driftOnContinuation ? 3 : 2);
    if (foreignLineage) state.lineage = 's1:${'b' * 32}';
    return response..sourceStateVersion = state;
  }
}

void main() {
  testWidgets('the simple revoke action only describes the MATCH grant',
      (t) async {
    final host = _MatchAndGroupHost([rule(0, kind: 'Match')])..saved = true;
    await show(t, host, ordinaryTraffic: true);
    expect(find.textContaining('「Review」的组授权仍保留'), findsOneWidget);
    expect(find.text('撤销其余流量授权'), findsOneWidget);
    expect(host.sends, 0);
    expect(t.takeException(), isNull);
  });

  testWidgets('daily rule removal warns about group coverage until reselected',
      (t) async {
    final host = _MatchAndGroupHost([rule(0), rule(1, kind: 'Match')])
      ..saved = true;
    await show(t, host, ordinaryTraffic: true, viewport: const Size(360, 780));
    final toggle = find.byKey(const ValueKey('daily-rule-1'));
    final notice = find.byKey(const Key('daily-revoke-notice'));
    expect(notice, findsNothing);
    await t.ensureVisible(toggle);
    await t.pumpAndSettle();
    await t.tap(toggle);
    await t.pumpAndSettle();
    expect(t.widget<Text>(notice).data, contains('其中 1 条仍有组授权'));
    await t.tap(toggle);
    await t.pumpAndSettle();
    expect(notice, findsNothing);
    expect(host.sends, 0);
    expect(t.takeException(), isNull);
  });

  for (final changed in [false, true]) {
    testWidgets(
        'actual MATCH chooses a named backup before preview, changed=$changed',
        (t) async {
      final host = OrdinaryHost([
        ...List.generate(36, (i) => rule(i)),
        rule(36, kind: 'Match', exit: 'DIRECT')
      ])
        ..includeOtherGroup = true
        ..otherGroupSize = 5;
      var generation = 1;
      host.actualCoreGeneration = () => generation;
      if (changed) {
        host.onVersionConflict = () {
          host.otherGroupSelection = 'replacement';
        };
      }
      await show(t, host,
          configGeneration: () => generation,
          viewport: changed ? const Size(385, 765) : const Size(845, 792));
      Future<void> tap(Finder f) async {
        await t.ensureVisible(f);
        await t.pumpAndSettle();
        await t.tap(f);
        await t.pumpAndSettle();
      }

      await tap(find.text('实际规则'));
      await tap(find.byKey(const Key('grant-rule-last')));
      expect(host.offsets, [0, 32]);
      expect(host.previews, 0);
      await tap(find.byKey(const Key('grant-rule-previous')));
      await tap(find.byKey(const Key('grant-rule-last')));
      expect(host.offsets, [0, 32, 0, 32]);
      await tap(find.text('其余流量'));
      final preview = find.byKey(const Key('grant-quick-preview-fastest'));
      await tap(preview);
      expect(host.previews, 0);
      expect(find.text('选择备用代理组'), findsOneWidget);
      expect(find.text('5 个成员'), findsOneWidget);
      expect(find.text('1 个成员'), findsOneWidget);
      // No implicit first-group choice on dismissal.
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      expect(host.previews, 0);
      await tap(preview);
      generation = 2;
      await tap(find.text('Other'));
      expect(host.previewGenerations, changed ? [1] : [1, 2]);
      expect(host.lastPreview!.rule.bindingOrdinal, 36);
      expect(host.lastPreview!.permissions.otherGroupNames, ['Other']);
      expect(host.lastPreview!.permissions.directToProxy, isTrue);
      expect(host.lastPreview!.permissions.activeProbe, isFalse);
      expect(host.prepares + host.sends, 0);
      expect(find.byKey(const Key('grant-review-sheet')),
          changed ? findsNothing : findsOneWidget);
      expect(t.takeException(), isNull);
    });
  }

  test('reread cannot silently assign a different proxy to a DIRECT draft', () {
    final identity =
        (profileId: 'p', configurationRevision: h(), catalogIdentity: h());
    final draft = DailyRuleDraft(identity)
        .chooseRule(2, selected: true, saved: false, slot: null)
        .chooseBackup('Selected', racingDefault: 2)
        .chooseRule(1, selected: true, saved: false, slot: null);
    expect(draft.racingDefault, 2);
    expect(draft.chooseBackup('Another').racingDefault, isNull);
    final restored = draft.reconcile(
        currentSource: identity,
        slots: const {},
        saved: const {},
        editable: {1, 2},
        directDefault: 2,
        groups: ['Remaining']);
    expect(restored.conflicts, 1);
    expect(restored.draft.selection({}), {1});
    expect(restored.draft.racingDefault, isNull);
  });

  testWidgets('restore rereads and revokes only the recorded permission',
      (t) async {
    final host = OrdinaryHost([rule(0, kind: 'Match')])..saved = true;
    await show(t, host, restoreGrantSha256: h());
    expect(find.text('撤销这条换线授权'), findsOneWidget);
    expect(find.text('规则 Match'), findsOneWidget);
    expect(find.textContaining('此范围内的后续新连接'), findsOneWidget);
    expect(host.sends, 0);
    expect(host.offsets, isEmpty);
    await t.tap(find.byKey(const Key('restore-routing-confirm')));
    await t.pumpAndSettle();
    final command = host.lastPreparedCommand!.revokeEnhancementGrant;
    expect(command.expectedRecordSha256, h());
    expect(command.recordId, 'egr1:${'b' * 32}');
    expect(host.sends, 1);
  });

  testWidgets('restore never substitutes a different permission', (t) async {
    final host = OrdinaryHost([rule(0, kind: 'Match')])..saved = true;
    await show(t, host, restoreGrantSha256: h('f'));
    expect(find.text('本次连接使用的许可已失效或已变更。'), findsOneWidget);
    expect(find.byKey(const Key('restore-routing-confirm')), findsNothing);
    expect(host.prepares, 0);
    expect(host.sends, 0);
  });

  final source = pb.ReadEnhancementGrantChoicesRequest(
      profileId: 'p',
      expectedStateVersion: version(),
      expectedConfigurationRevision: h());
  test('catalog admission pins the accepted generation for subsequent pages',
      () async {
    final host = _AdmissionHost([
      for (var i = 0; i < 128; i++) rule(i),
      rule(128, kind: 'Match'),
    ]);
    final page = await ordinaryTrafficRulePage(host, source, () => true);
    expect(page!.sourceStateVersion.generation, Int64(2));
    expect(host.ruleVersions, [1, 2]);
    expect(source.expectedStateVersion, version());
    host.driftOnContinuation = true;
    await expectLater(ordinaryTrafficRulePage(host, source, () => true),
        throwsFormatException);
  });
  test('catalog admission refuses another lineage or an older snapshot',
      () async {
    final host = _AdmissionHost([rule(0, kind: 'Match')])
      ..foreignLineage = true;
    await expectLater(ordinaryTrafficRulePage(host, source, () => true),
        throwsFormatException);
    host.foreignLineage = false;
    final newer = source.deepCopy()..expectedStateVersion.generation = Int64(3);
    await expectLater(ordinaryTrafficRulePage(host, newer, () => true),
        throwsFormatException);
  });
  testWidgets('first catalog admission pins the group read and preview',
      (t) async {
    final host = _AdmissionHost([rule(0, kind: 'Match', exit: 'DIRECT')]);
    await show(t, host, ordinaryTraffic: true);
    expect(host.ruleVersions, [1]);
    expect(host.choiceGenerations, [2]);
    expect(host.previewGenerations, [2]);
    expect(host.sends, 0);
  });
  test('finds the terminal main rule across pages and ignores sub-rules',
      () async {
    final host = OrdinaryHost([
      for (var i = 0; i < 173; i++) rule(i),
      rule(173, kind: 'Match'),
      rule(174, kind: 'Match', space: 'sub:work')
    ]);
    final page = await ordinaryTrafficRulePage(host, source, () => true);
    expect(host.offsets, [0, 128]);
    expect(page!.rules.first.bindingOrdinal, 128);
    host.changeBetweenPages = true;
    await expectLater(ordinaryTrafficRulePage(host, source, () => true),
        throwsFormatException);
  });
  test(
      'unreachable, ambiguous, disabled, rejecting and absent defaults are not offered',
      () async {
    for (final rows in [
      [rule(0)],
      [rule(0, kind: 'Match'), rule(1)],
      [rule(0, kind: 'Match'), rule(1, kind: 'Match')],
      [rule(0, kind: 'Match', exit: 'REJECT')],
      [rule(0, kind: 'Match')..adapterKind = 'Direct'],
      [rule(0, kind: 'Match', disabled: true)],
      [rule(0, kind: 'Match', space: 'sub:only')]
    ]) {
      expect(
          await ordinaryTrafficRulePage(OrdinaryHost(rows), source, () => true),
          isNull);
    }
  });
  test('all backup groups including later pages belong to the same catalog',
      () async {
    final host = OrdinaryHost([rule(0, kind: 'Match', exit: 'DIRECT')])
      ..additionalGroupNames.addAll(List.generate(143, (i) => 'group-$i'));
    final request = source.deepCopy()
      ..kind = groups
      ..limit = 128;
    final result = await ordinaryTrafficGroups(host, request, h(), () => true);
    expect(result.groups.length, 144);
    expect(result.groups.last.name, 'group-142');
    host.refreshedCatalogIdentity = h('c');
    await expectLater(ordinaryTrafficGroups(host, request, h(), () => true),
        throwsFormatException);
  });
  testWidgets(
      'connection arriving during offline read offers setup without saving',
      (t) async {
    final host = OrdinaryHost([rule(0, kind: 'Match')])
      ..desiredGate = Completer<void>();
    final authority = GrantSourceAuthority()..authorityReady = false;
    await show(t, host,
        ordinaryTraffic: true, sourceAuthority: authority, settle: false);
    expect(host.previews, 0);
    authority.authorityReady = true;
    authority.publish();
    host.desiredGate!.complete();
    await t.pumpAndSettle();
    expect(host.previews, 1);
    expect(host.sends, 0);
    expect(
        t
            .widget<FilledButton>(
                find.byKey(const Key('ordinary-routing-enable')))
            .onPressed,
        isNotNull);
    await t.pumpWidget(const SizedBox());
    authority.dispose();
  });
  testWidgets('home lists current scope types and opens the matching editor',
      (t) async {
    t.view.physicalSize = const Size(320, 640);
    t.view.devicePixelRatio = 1;
    addTearDown(t.view.reset);
    pb.EnhancementGrantSlot grant(String kind) =>
        savedSlot(record(kind)..source.configurationRevision = h(), 'active');
    final ordinary = OrdinaryHost([rule(0, kind: 'Match')])..saved = true;
    final simple = (await ordinary.read('p')).slots.single;
    for (final (slots, subtitle, saved) in [
      ([grant('group')], '已授权 1 个策略组', true),
      ([grant('target')], '已授权 1 个目标', true),
      ([grant('rule')], '已授权 1 条规则', true),
      (
        [simple, grant('group'), grant('target')],
        '已授权 1 条规则、1 个策略组、1 个目标',
        true
      ),
      ([grant('target')..desiredState = 'needs_review'], '有换线授权需要重新确认', true),
      ([simple], '已授权 1 条规则 · 管理选线范围', false),
      (
        [
          grant('group')..profileId = 'other',
          grant('target')..record.source.profileId = 'other',
          grant('group')..record.source.configurationRevision = 'old',
          grant('target')..record.expiresAtUnixMs = Int64.ONE,
          grant('group')..record.origin = 'import',
          grant('target')..desiredState = 'revoked',
        ],
        '选择参与智能选线的规则',
        false
      ),
    ]) {
      var openedRules = false, openedSaved = false;
      final host = _HomeScopes(slots);
      await t.pumpWidget(AppStringsScope(
          language: AppLanguage.zh,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: OrdinaryTrafficEntry(
                      client: host,
                      profileId: 'p',
                      configurationRevision: h(),
                      connected: true,
                      onOpen: () async {
                        openedRules = true;
                      },
                      onOpenSaved: () async {
                        openedSaved = true;
                      })))));
      await t.pumpAndSettle();
      expect(find.text(subtitle), findsOneWidget);
      await t.tap(find.byKey(const Key('home-ordinary-routing')));
      expect((openedSaved, openedRules), (saved, !saved));
      expect(host.sends, 0);
      expect(t.takeException(), isNull);
    }
  });

  testWidgets('home rereads the exact saved profile when returning from setup',
      (t) async {
    final host = OrdinaryHost([rule(0, kind: 'Match')]);
    await t.pumpWidget(AppStringsScope(
        language: AppLanguage.zh,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            home: Builder(
                builder: (context) => Scaffold(
                        body: OrdinaryTrafficEntry(
                      client: host,
                      profileId: 'p',
                      configurationRevision: h(),
                      connected: true,
                      onOpen: () =>
                          Navigator.of(context).push<void>(MaterialPageRoute(
                              builder: (context) => Scaffold(
                                  body: TextButton(
                                      onPressed: () {
                                        host.saved = true;
                                        Navigator.pop(context);
                                      },
                                      child: const Text('返回'))))),
                    ))))));
    await t.pumpAndSettle();
    expect(find.text('选择参与智能选线的规则'), findsOneWidget);
    await t.tap(find.byKey(const Key('home-ordinary-routing')));
    await t.pumpAndSettle();
    await t.tap(find.text('返回'));
    await t.pumpAndSettle();
    expect(find.text('已授权 1 条规则 · 管理选线范围'), findsOneWidget);
    expect(find.textContaining('暂无换线记录'), findsNothing);
    expect(host.sends, 0);
  });
  testWidgets(
      'ordinary review expiry keeps the form and requires explicit review before saving',
      (t) async {
    var now = 1800000000000;
    final host = OrdinaryHost([rule(0, kind: 'Match')])
      ..reviewDeadlineUnixMs = now + 30000;
    await show(t, host, ordinaryTraffic: true, nowMs: () => now);
    final confirm = find.byKey(const Key('ordinary-routing-enable'));
    final old = t.widget<FilledButton>(confirm).onPressed!;
    now += 45000;
    await t.pump(const Duration(seconds: 45));
    expect(confirm, findsNothing);
    expect(find.text('重新预览'), findsOneWidget);
    expect([host.previews, host.sends], [1, 0]);
    host.reviewDeadlineUnixMs = now + 30000;
    await t.tap(find.text('重新预览'));
    await t.pumpAndSettle();
    old();
    await t.pump();
    expect([host.previews, host.sends], [2, 0]);
    await t.tap(confirm);
    await t.pumpAndSettle();
    expect(host.sends, 1);
  });

  testWidgets(
      'one explicit confirmation covers only MATCH, reopens saved and disables precisely',
      (t) async {
    final host =
        OrdinaryHost([rule(0, exit: 'Fixed-US'), rule(1, kind: 'Match')]);
    await show(t, host, ordinaryTraffic: true);
    expect(host.previews, 1);
    expect(host.sends, 0);
    expect(find.textContaining('公网 IP'), findsOneWidget);
    final q = host.lastPreview!;
    expect(q.rule.bindingOrdinal, 1);
    expect(q.permissions.proxyToDirect, true);
    expect(
        q.permissions.directToProxy ||
            q.permissions.withinOriginalGroup ||
            q.permissions.hedge ||
            q.permissions.activeProbe,
        false);
    expect(q.permissions.otherGroupNames, isEmpty);
    await t.tap(find.byKey(const Key('ordinary-routing-enable')));
    await t.pumpAndSettle();
    expect(host.sends, 1);
    expect(host.lastPreparedCommand!.hasConfirmEnhancementGrant(), true);
    expect(find.text('自动选路授权已保存'), findsOneWidget);
    await t.tap(find.byKey(const Key('ordinary-routing-refresh')));
    await t.pumpAndSettle();
    expect(host.previews, 1);
    expect(host.sends, 1);
    await t.tap(find.byKey(const Key('ordinary-routing-disable')));
    await t.pumpAndSettle();
    expect(host.sends, 2);
    expect(host.lastPreparedCommand!.revokeEnhancementGrant.recordId,
        'egr1:${'b' * 32}');
    expect(find.byKey(const Key('ordinary-routing-enable')), findsOneWidget);
    await t.pumpWidget(const SizedBox());
  });
  for (final selected in ['DIRECT', 'REJECT']) {
    testWidgets('direct backup skips a group containing only $selected',
        (t) async {
      final host = OrdinaryHost([rule(0, kind: 'Match', exit: 'DIRECT')])
        ..includeOtherGroup = true
        ..otherGroupSize = 1
        ..otherGroupSelection = selected;
      await show(t, host, ordinaryTraffic: true);
      expect(host.previews, 1);
      expect(host.lastPreview!.permissions.otherGroupNames, ['Proxy']);
      expect(host.sends, 0);
    });

    testWidgets('direct backup includes siblings of $selected', (t) async {
      final host = OrdinaryHost([rule(0, kind: 'Match', exit: 'DIRECT')])
        ..includeOtherGroup = true
        ..otherGroupSelection = selected;
      await show(t, host, ordinaryTraffic: true);
      expect(host.previews, 0);
      await t.tap(find.byKey(const Key('ordinary-routing-backup')));
      await t.pumpAndSettle();
      await t.tap(find.byKey(const Key('backup-group-Other')));
      await t.pumpAndSettle();
      expect(host.lastPreview!.permissions.otherGroupNames, ['Other']);
      expect(host.lastPreview!.permissions.hedge, isFalse);
      expect(host.sends, 0);
    });
  }

  testWidgets('a backup group over the native limit is not offered', (t) async {
    final host = OrdinaryHost([rule(0, kind: 'Match', exit: 'DIRECT')])
      ..includeOtherGroup = true
      ..otherGroupSize = 65;
    await show(t, host, ordinaryTraffic: true);
    expect(host.lastPreview!.permissions.otherGroupNames, ['Proxy']);
    expect(host.sends, 0);
  });

  for (final failures in [1, 2]) {
    testWidgets('group conflicts share one rule catalog retry ($failures)',
        (t) async {
      final host = OrdinaryHost([rule(0, kind: 'Match', exit: 'DIRECT')])
        ..staleChoiceFailures = failures;
      var reads = 0;
      await show(t, host,
          ordinaryTraffic: true, configGeneration: () => ++reads);
      expect(host.offsets, [0, 0]);
      expect(host.choiceGenerations, [1, 2]);
      expect(host.previews, failures == 1 ? 1 : 0);
      if (failures == 1) {
        expect(host.previewGenerations, [2]);
        expect(host.lastPreview!.permissions.otherGroupNames, ['Proxy']);
      } else {
        expect(find.byKey(const Key('ordinary-routing-error')), findsOneWidget);
      }
      expect(host.sends, 0);
    });
  }

  testWidgets('direct default waits for the selected actual group', (t) async {
    final host = OrdinaryHost([rule(0, kind: 'Match', exit: 'DIRECT')])
      ..includeOtherGroup = true;
    await show(t, host, ordinaryTraffic: true);
    expect(host.previews, 0);
    expect(find.textContaining('逐步比较直连和组内所有可用节点'), findsOneWidget);
    await t.tap(find.byKey(const Key('ordinary-routing-backup')));
    await t.pumpAndSettle();
    expect(find.textContaining('参与握手的代理可见连接目标'), findsOneWidget);
    await t.tap(find.text('Other').last);
    await t.pumpAndSettle();
    expect(host.sends, 0);
    expect(host.lastPreview!.permissions.otherGroupNames, ['Other']);
    expect(host.lastPreview!.permissions.directToProxy, true);
    expect(host.lastPreview!.permissions.proxyToDirect, false);
    expect(host.lastPreview!.permissions.hedge, false);
    await t.tap(find.byKey(const Key('ordinary-routing-enable')));
    await t.pumpAndSettle();
    expect(host.sends, 1);
    await t.pumpWidget(const SizedBox());
  });

  testWidgets('DIRECT setup re-previews consent for the chosen group only',
      (t) async {
    final host = OrdinaryHost([rule(0, kind: 'Match', exit: 'DIRECT')])
      ..includeOtherGroup = true;
    await show(t, host, ordinaryTraffic: true);
    final backup = find.byKey(const Key('ordinary-routing-backup'));
    final race = find.byKey(const Key('ordinary-direct-race'));
    Future<void> tap(Finder widget) async {
      await t.ensureVisible(widget);
      await t.pumpAndSettle();
      await t.tap(widget.hitTestable());
      await t.pumpAndSettle();
    }

    expect(race, findsNothing);
    await tap(backup);
    await tap(find.byKey(const Key('backup-group-Other')));
    expect(host.lastPreview!.permissions.hedge, isFalse);
    await tap(race);
    expect(host.lastPreview!.permissions.hedge, isTrue);
    await tap(backup);
    await tap(find.byKey(const Key('backup-group-Proxy')));
    expect(host.lastPreview!.permissions.hedge, isFalse);
    expect(t.widget<SwitchListTile>(race).value, isFalse);
    await tap(race);
    final p = host.lastPreview!.permissions;
    expect(p.hedge && p.directToProxy, isTrue);
    expect(p.withinOriginalGroup || p.proxyToDirect || p.activeProbe, isFalse);
    expect(p.otherGroupNames, ['Proxy']);
    expect(host.sends, 0);
    await tap(find.byKey(const Key('ordinary-routing-enable')));
    expect(host.sends, 1);
    expect(find.text('已允许 TLS 握手竞速'), findsOneWidget);
    await t.pumpWidget(const SizedBox());
  });

  testWidgets('setup leaves YAML active when the user skips confirmation',
      (t) async {
    final host = OrdinaryHost([rule(0, kind: 'Match')]);
    var finished = false;
    await show(t, host,
        ordinaryTraffic: true, onOrdinarySetupFinished: () => finished = true);
    expect(find.text('第 3 步 · 选择并确认'), findsOneWidget);
    expect(find.text('之后可在首页「自动换线」中设置。'), findsOneWidget);
    final keepYaml = find.text('暂按原配置');
    await t.ensureVisible(keepYaml);
    await t.tap(keepYaml);
    await t.pumpAndSettle();
    expect(finished, isTrue);
    expect(host.sends, 0);
    await t.pumpWidget(const SizedBox());
  });

  for (final size in [const Size(360, 640), const Size(1070, 760)]) {
    testWidgets('saved guide links to ranking, apps and the map at $size',
        (t) async {
      final host = _GuidedMatchHost([rule(0, kind: 'Match')]);
      var finished = 0, policies = 0, apps = 0;
      await show(t, host,
          ordinaryTraffic: true,
          onOrdinarySetupFinished: () => finished++,
          viewport: size,
          textScale: 1.3,
          currentPolicyName: '稳定优先',
          onOpenRoutingPolicy: () => policies++,
          onOpenAppScope: () => apps++);
      expect(find.byKey(const Key('ordinary-guide-finish')), findsNothing);
      expect(host.sends, 0);
      await t.ensureVisible(find.byKey(const Key('daily-rule-0')));
      await t.tap(find.byKey(const Key('daily-rule-0')));
      await t.pumpAndSettle();
      final save = find.byKey(const Key('daily-save'));
      await t.ensureVisible(save);
      await t.tap(save);
      await t.pumpAndSettle();
      expect(host.sends, 1);
      expect(finished, 1);
      expect(find.text('换线授权已保存'), findsOneWidget);
      expect(find.text('排序偏好 · 稳定优先'), findsOneWidget);
      for (final key in [
        'ordinary-guide-open-policy',
        'ordinary-guide-open-app-scope'
      ]) {
        final action = find.byKey(Key(key));
        await t.ensureVisible(action);
        await t.tap(action);
      }
      expect((policies, apps, host.sends), (1, 1, 1));
      expect(t.takeException(), isNull);
      expect(find.textContaining('符合所选规则的新 TCP 连接'), findsOneWidget);
      expect(find.textContaining('实际换线会显示在线路图'), findsOneWidget);
      await t.tap(find.byKey(const Key('ordinary-guide-finish')));
      await t.pumpAndSettle();
      expect(finished, 1);
      await t.pumpWidget(const SizedBox());
    });
  }

  testWidgets('guided default keeps the chosen backup after a long pause',
      (t) async {
    var now = DateTime.now().millisecondsSinceEpoch;
    final host = _GuidedMatchHost([rule(0, kind: 'Match', exit: 'DIRECT')])
      ..includeOtherGroup = true
      ..reviewDeadlineUnixMs = now + 30000;
    await show(t, host,
        ordinaryTraffic: true,
        onOrdinarySetupFinished: () {},
        nowMs: () => now);

    await t.tap(find.byKey(const Key('daily-rule-0')));
    await t.pumpAndSettle();
    final save = find.byKey(const Key('daily-save'));
    expect(t.widget<FilledButton>(save).onPressed, isNotNull);
    final backup = find.byKey(const Key('daily-backup'));
    await t.tap(backup);
    await t.pumpAndSettle();
    await t.tap(find.byKey(const ValueKey('backup-group-Other')));
    await t.pumpAndSettle();
    expect(find.descendant(of: backup, matching: find.textContaining('Other')),
        findsOneWidget);

    now += 45000;
    await t.pump(const Duration(seconds: 45));
    expect(find.descendant(of: backup, matching: find.textContaining('Other')),
        findsOneWidget);
    expect(t.widget<FilledButton>(save).onPressed, isNotNull);
    expect(host.sends, 0);
    host.reviewDeadlineUnixMs = now + 30000;
    await t.ensureVisible(save);
    await t.tap(save);
    await t.pumpAndSettle();

    expect(host.sends, 1);
    expect(host.lastPreview!.permissions.otherGroupNames, ['Other']);
    expect(find.byKey(const Key('ordinary-guide-finish')), findsOneWidget);
    await t.pumpWidget(const SizedBox());
  });

  testWidgets(
      'custom permissions are retained and changed source invalidates consent',
      (t) async {
    final host = OrdinaryHost([rule(0, kind: 'Match')])
      ..saved = true
      ..customPermission = true;
    final authority = GrantSourceAuthority();
    await show(t, host, ordinaryTraffic: true, sourceAuthority: authority);
    expect(host.previews, 0);
    expect(find.byKey(const Key('ordinary-routing-disable')), findsNothing);
    host.saved = false;
    await t.tap(find.byKey(const Key('ordinary-routing-refresh')));
    await t.pumpAndSettle();
    expect(host.previews, 1);
    final oldConfirm = t
        .widget<FilledButton>(find.byKey(const Key('ordinary-routing-enable')))
        .onPressed!;
    authority.stopInProgress = true;
    authority.publish();
    await t.pumpAndSettle();
    expect(find.text('重新读取线路'), findsOneWidget);
    expect(find.textContaining('线路信息需要更新'), findsOneWidget);
    oldConfirm();
    await t.pump();
    expect(host.sends, 0);
    await t.pumpWidget(const SizedBox());
    authority.dispose();
  });
}
