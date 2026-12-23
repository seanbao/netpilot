import 'dart:async';
import 'dart:ui' show CheckedState;

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_grants.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'ordinary_traffic_setup_test.dart' show OrdinaryHost, rule;
import 'enhancement_grants_page_test.dart'
    show show, h, version, GrantSourceAuthority, status;
import 'support/product_test_fonts.dart';

String hashOf(int n) => 'sha256:${n.toRadixString(16).padLeft(64, "0")}';

class DailyHost extends OrdinaryHost {
  DailyHost({List<pb.EnhancementGrantRuleChoice>? rows})
      : super(rows ??
            [
              rule(0)..value = 'work.example',
              rule(1)..value = 'download.example',
              rule(2, kind: 'Match')
            ]);
  final records = <int, pb.EnhancementGrantSlot>{};
  final prepared = <String, pb.EnhancementGrantReview>{};
  final inspected = <pb.EnhancementGrantReview>[];
  final committed = <int>[];
  bool replaceBinding = false, loseSecond = false, mismatchedReadback = false;
  VoidCallback? onReadback;
  int epoch = 1, sequence = 0, peakLiveReviews = 0;
  String activeCatalog = h();
  pb.EnhancementGrantGroupChoice? catalogGroup, reviewedGroup;
  bool? reviewedHedge;
  void Function(pb.EnhancementGrantReview)? alterPreview;

  @override
  Future<pb.ReadEnhancementGrantChoicesResponse> choices(
      pb.ReadEnhancementGrantChoicesRequest q) async {
    final page = await super.choices(q);
    if (catalogGroup != null && q.offset == 0 && page.groups.isNotEmpty) {
      page.groups[0] = catalogGroup!.deepCopy();
    }
    return page;
  }

  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profile) async {
    if (records.isNotEmpty) onReadback?.call();
    return pb.ReadEnhancementGrantsResponse(
        profileId: profile,
        configurationRevision: h(),
        collectionRevision: hashOf(epoch),
        sourceStateVersion: version(),
        slots: records.values.map((s) {
          final copy = s.deepCopy();
          if (mismatchedReadback) copy.record.identitySha256 = hashOf(9000);
          return copy;
        }));
  }

  @override
  Future<pb.EnhancementGrantReview> preview(
      pb.PreviewEnhancementGrantRequest q) async {
    if (prepared.length >= 4) throw StateError('Core review capacity reached');
    final n = q.rule.bindingOrdinal,
        r = await super.preview(q),
        previous = records[n];
    if (q.catalogIdentitySha256 != activeCatalog) {
      throw const NetPilotControlV1Exception('catalog changed',
          code: common.ErrorCode.ERROR_CODE_CONFLICT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE);
    }
    r.reviewId = 'egrp1:${(++sequence).toRadixString(16).padLeft(32, "0")}';
    r.scopeSha256 = hashOf(100 + n);
    r.collectionRevision = hashOf(epoch);
    r.slotRevision = previous?.slotRevision ?? hashOf(epoch + 1000);
    if (previous != null) {
      r.replacesState = previous.desiredState;
      r.replacesRecordId = previous.record.recordId;
      r.replacesRecordRevision = previous.record.revision;
    }
    if (replaceBinding && committed.isNotEmpty && n == 2) {
      r.scope.rule.ruleFingerprint = h('b');
    }
    if (r.scope.rule.kind == 'RULE-SET') {
      r.scope.rule.ruleProviderSemanticSha256 = h();
    }
    if (r.scope.rule.originalAdapter == catalogGroup?.name) {
      final group = reviewedGroup ?? catalogGroup!;
      r.originalGroup = group.deepCopy();
      r.scope.rule.originalGroup = pb.EnhancementGrantGroupBinding(
          name: group.name, semanticSha256: h(), memberSetSha256: h());
    }
    if (reviewedHedge != null) r.permissions.hedge = reviewedHedge!;
    alterPreview?.call(r);
    prepared[r.reviewId] = r.deepCopy();
    inspected.add(r.deepCopy());
    if (prepared.length > peakLiveReviews) peakLiveReviews = prepared.length;
    return r;
  }

  @override
  Future<pb.EnhancementGrantMutationResponse> send(
      PreparedEnhancementGrantMutation p,
      {required Future<void> Function() persistBeforeSend}) async {
    sends++;
    await persistBeforeSend();
    if (loseSecond && committed.length == 1) throw StateError('unknown reply');
    final c = p.command;
    late int n;
    late pb.EnhancementGrantSlot slot;
    if (c.hasConfirmEnhancementGrant()) {
      final q = c.confirmEnhancementGrant, r = prepared.remove(q.reviewId)!;
      n = r.scope.rule.bindingOrdinal;
      expect(q.expectedCollectionRevision, hashOf(epoch));
      final id = 'egr1:${(100 + epoch).toRadixString(16).padLeft(32, "0")}';
      slot = pb.EnhancementGrantSlot(
          profileId: 'p',
          scopeSha256: r.scopeSha256,
          desiredState: 'active',
          slotRevision: hashOf(++epoch),
          revision: Int64(epoch),
          record: pb.EnhancementGrantRecord(
              recordId: id,
              identitySha256: hashOf(epoch + 200),
              revision: Int64(epoch),
              origin: 'explicit_review_confirm',
              source: pb.EnhancementGrantSource(
                  profileId: 'p',
                  contentSha256: h(),
                  configurationRevision: h()),
              scope: r.scope.deepCopy(),
              permissions: r.permissions.deepCopy()));
    } else {
      final q = c.revokeEnhancementGrant;
      n = records.entries
          .singleWhere((e) => e.value.record.recordId == q.recordId)
          .key;
      slot = records[n]!.deepCopy()
        ..desiredState = 'revoked'
        ..slotRevision = hashOf(++epoch)
        ..revision = Int64(epoch);
    }
    records[n] = slot;
    committed.add(n);
    return pb.EnhancementGrantMutationResponse(
        mutation: common.MutationReceipt(
            ref: p.handle.toProto(),
            state: common.MutationState.MUTATION_STATE_COMMITTED,
            stateVersion: version(),
            terminalUnixMs: Int64(DateTime.now().millisecondsSinceEpoch)),
        result: pb.EnhancementGrantMutationResult(
            profileId: 'p',
            recordId: slot.record.recordId,
            revision: slot.revision,
            recordSha256: slot.record.identitySha256,
            slotRevision: slot.slotRevision,
            collectionEpoch: Int64(epoch),
            desiredState: slot.desiredState));
  }
}

class _DelayedReadbackHost extends DailyHost {
  final first = Completer<void>(), second = Completer<void>();

  @override
  Future<pb.ReadEnhancementGrantsResponse> read(String profile) async {
    if (committed.length == 1) await first.future;
    if (committed.length == 2) await second.future;
    return super.read(profile);
  }
}

void main() {
  setUpAll(loadProductTestFonts);
  for (final language in [AppLanguage.zh, AppLanguage.en]) {
    testWidgets('MATCH grant explains direct sampling is optional ($language)',
        (t) async {
      final host = DailyHost();
      await show(t, host,
          ordinaryTraffic: true,
          language: language,
          viewport: const Size(360, 640),
          textScale: 1.3);
      final row = find.byKey(const Key('daily-rule-2'));
      final explanation = find.descendant(
          of: row,
          matching: find.textContaining(language == AppLanguage.zh
              ? '新 TCP 连接可用直连取样，也可沿用原代理'
              : 'New TCP connections may sample a direct route or keep the proxy'));
      expect(explanation, findsNothing);
      await t.ensureVisible(row);
      await t.tap(row);
      await t.pumpAndSettle();
      expect(explanation, findsOneWidget);
      expect(host.sends, 0);
      expect(t.takeException(), isNull);
    });
  }
  for (final (kind, mode, count, direct, eligible) in [
    ('Selector', 'selector', 2, false, true),
    ('Fallback', 'native_auto', 3, false, true),
    ('Selector', 'selector', 1, false, false),
    ('Fallback', 'manual_override', 3, false, false),
    ('Selector', 'selector', 8, false, true),
    ('Fallback', 'native_auto', 64, false, true),
    ('Selector', 'selector', 65, false, false),
    ('LoadBalance', 'native_auto', 3, false, false),
    ('Selector', 'selector', 2, true, false),
  ]) {
    testWidgets(
        'guided grant discloses and confirms $kind/$mode/$count, direct=$direct',
        (t) async {
      final host = DailyHost(rows: [
        rule(0, kind: 'RULE-SET')..adapterKind = kind,
        rule(1, kind: 'Match', exit: direct ? 'DIRECT' : 'Review')
          ..adapterKind = direct ? 'Direct' : kind,
      ])
        ..catalogGroup = pb.EnhancementGrantGroupChoice(
            name: 'Review',
            kind: kind,
            selectionMode: mode,
            effectiveMemberCount: count,
            rawSelected: mode == 'native_auto' ? '' : 'primary');
      final language = kind == 'Fallback' ? AppLanguage.en : AppLanguage.zh;
      final ordinal = direct ? 1 : 0;
      await show(t, host,
          ordinaryTraffic: true,
          language: language,
          viewport: language == AppLanguage.zh
              ? const Size(360, 640)
              : const Size(1124, 1240),
          textScale: 1.3,
          onOrdinarySetupFinished: () {});
      final row = find.byKey(ValueKey('daily-rule-$ordinal'));
      await t.ensureVisible(row);
      await t.tap(row);
      await t.pumpAndSettle();
      final disclosure = find.byKey(const Key('daily-failover-disclosure'));
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '新 TCP 连接可用直连取样'
              : 'New TCP connections may sample a direct route'),
          findsNothing);
      expect(disclosure, eligible ? findsOneWidget : findsNothing);
      if (eligible) {
        expect(
            find.descendant(
                of: row,
                matching: find.textContaining(language == AppLanguage.zh
                    ? '只有胜出线路传输应用数据'
                    : 'Only the winner carries app data')),
            findsOneWidget);
      }
      final save = find.byKey(const Key('daily-save'));
      expect(t.getSize(save).height, greaterThanOrEqualTo(48));
      expect(host.sends, 0);
      await t.tap(save);
      await t.pumpAndSettle();
      final intent = host.lastPreview!.permissions;
      expect((
        intent.withinOriginalGroup,
        intent.hedge,
        intent.directToProxy,
        intent.proxyToDirect,
        intent.activeProbe
      ), (
        eligible,
        eligible,
        direct,
        !direct,
        false
      ));
      expect(intent.otherGroupNames, direct ? ['Review'] : isEmpty);
      final reviewed = host.inspected.single;
      expect((
        reviewed.permissions.withinOriginalGroup,
        reviewed.permissions.hedge
      ), (
        eligible,
        eligible
      ));
      expect(host.lastPreparedCommand!.confirmEnhancementGrant.reviewId,
          reviewed.reviewId);
      expect(host.records[ordinal]!.record.permissions, reviewed.permissions);
      expect(host.committed, [ordinal]);
      expect(t.takeException(), isNull);
      await t.pumpWidget(const SizedBox());
    });
  }

  testWidgets(
      'a fixed default keeps only its direct fallback without a group read',
      (t) async {
    final host = DailyHost(rows: [
      rule(0, kind: 'Match', exit: 'Primary')..adapterKind = 'Socks5',
    ]);
    await show(t, host, ordinaryTraffic: true, onOrdinarySetupFinished: () {});
    final row = find.byKey(const Key('daily-rule-0'));
    await t.ensureVisible(row);
    await t.tap(row);
    await t.pumpAndSettle();
    expect(find.byKey(const Key('daily-failover-disclosure')), findsNothing);
    expect(find.textContaining('新 TCP 连接可用直连取样'), findsNothing);
    expect(find.descendant(of: row, matching: find.text('原出口 Primary')),
        findsOneWidget);
    expect(
        find.descendant(of: row, matching: find.text('备选 直连')), findsOneWidget);
    await t.tap(find.byKey(const Key('daily-save')));
    await t.pumpAndSettle();
    expect(host.choiceReads, 0);
    final record = host.records[0]!.record;
    expect(record.scope.rule.originalAdapterType, 'node');
    expect(
        record.permissions,
        pb.EnhancementGrantPermissions(
            withinOriginalGroup: false,
            directToProxy: false,
            proxyToDirect: true,
            activeProbe: false,
            hedge: false));
    await t.pumpWidget(const SizedBox());
  });

  testWidgets(
      'an existing direct fallback stays narrow until explicitly reauthorized',
      (t) async {
    final host = DailyHost()
      ..catalogGroup = pb.EnhancementGrantGroupChoice(
          name: 'Review',
          kind: 'Selector',
          selectionMode: 'selector',
          effectiveMemberCount: 1);
    await show(t, host, ordinaryTraffic: true);
    final row = find.byKey(const Key('daily-rule-2'));
    final save = find.byKey(const Key('daily-save'));
    Future<void> change() async {
      await t.ensureVisible(row);
      await t.tap(row);
      await t.pumpAndSettle();
      await t.tap(save);
      await t.pumpAndSettle();
    }

    await change();
    expect(host.records[2]!.record.permissions.hedge, isFalse);
    host.catalogGroup = host.catalogGroup!.deepCopy()..effectiveMemberCount = 2;
    await t.tap(find.byKey(const Key('daily-actions')));
    await t.pumpAndSettle();
    await t.tap(find.text('读取当前范围'));
    await t.pumpAndSettle();
    expect(find.textContaining('当前只允许改走直连'), findsOneWidget);
    expect(host.sends, 1);
    await change();
    expect(host.records[2]!.desiredState, 'revoked');
    await change();
    expect(host.records[2]!.record.permissions.withinOriginalGroup, isTrue);
    expect(host.records[2]!.record.permissions.hedge, isTrue);
    expect(t.widget<CheckboxListTile>(row).value, isTrue);
    await change();
    expect(host.records[2]!.desiredState, 'revoked');
    await t.pumpWidget(const SizedBox());
  });

  testWidgets('DIRECT racing requires consent and affects only the MATCH rule',
      (t) async {
    final host = DailyHost(rows: [
      rule(0)..value = 'work.example',
      rule(1, kind: 'Match', exit: 'DIRECT'),
    ]);
    await show(t, host, ordinaryTraffic: true);
    final fallback = find.byKey(const Key('daily-rule-1'));
    final race = find.byKey(const Key('ordinary-direct-race'));
    final save = find.byKey(const Key('daily-save'));
    Future<void> tap(Finder widget) async {
      await t.ensureVisible(widget);
      await t.pumpAndSettle();
      await t.tap(widget.hitTestable());
      await t.pumpAndSettle();
    }

    await tap(fallback);
    expect(t.widget<SwitchListTile>(race).value, isFalse);
    await tap(race);
    expect(t.widget<SwitchListTile>(race).value, isTrue);
    await tap(fallback);
    await tap(fallback);
    expect(t.widget<SwitchListTile>(race).value, isFalse);
    await tap(race);
    await tap(find.byKey(const Key('daily-rule-0')));
    expect(
        find.byKey(const Key('daily-direct-race-disclosure')), findsOneWidget);
    expect(host.sends, 0);
    await tap(save);
    expect(host.committed, [0, 1]);
    expect(host.records[0]!.record.permissions.hedge, isFalse);
    final p = host.records[1]!.record.permissions;
    expect(p.hedge, isTrue);
    expect(p.directToProxy, isTrue);
    expect(p.otherGroups.single.name, 'Proxy');
    expect(p.withinOriginalGroup || p.proxyToDirect || p.activeProbe, isFalse);
    expect(t.widget<CheckboxListTile>(fallback).value, isTrue);
    expect(find.text('已允许 TLS 握手竞速'), findsOneWidget);
    expect(t.widget<SwitchListTile>(race).value, isTrue);
    final other = host.records[0]!.deepCopy();
    final current = host.records[1]!.deepCopy();
    await tap(race);
    expect(host.records[1], current);
    expect(host.sends, 2);
    await tap(save);
    expect(host.sends, 3);
    expect(host.lastPreparedCommand!.hasConfirmEnhancementGrant(), isTrue);
    expect(host.records[1]!.record.permissions, p.deepCopy()..hedge = false);
    expect(host.records[0], other);
    expect(find.text('仅按顺序尝试'), findsOneWidget);
    await tap(fallback);
    await tap(save);
    expect(host.records[1]!.desiredState, 'revoked');
    expect(host.records[0]!.desiredState, 'active');
    await t.pumpWidget(const SizedBox());
  });

  for (final drift in ['none', 'record', 'slot', 'group', 'scope', 'limited']) {
    testWidgets('existing DIRECT mode changes on exact confirmation ($drift)',
        (t) async {
      final host = DailyHost(rows: [rule(0, kind: 'Match', exit: 'DIRECT')]);
      await show(t, host, ordinaryTraffic: true);
      await t.tap(find.byKey(const Key('ordinary-routing-enable')));
      await t.pumpAndSettle();
      expect(host.records[0]!.record.permissions.hedge, isFalse);
      final race = find.byKey(const Key('ordinary-direct-race'));
      final save = find.byKey(const Key('daily-save'));
      if (drift == 'limited') {
        host.records[0]!.record.expiresAtUnixMs =
            Int64(DateTime.now().millisecondsSinceEpoch + 600000);
        await t.tap(find.byKey(const Key('daily-actions')));
        await t.pumpAndSettle();
        await t.tap(find.text('读取当前范围'));
        await t.pumpAndSettle();
        expect(race, findsNothing);
        expect(host.sends, 1);
        await t.pumpWidget(const SizedBox());
        return;
      }
      final before = host.records[0]!.deepCopy();
      host.alterPreview = (review) {
        switch (drift) {
          case 'record':
            review.replacesRecordRevision += Int64.ONE;
          case 'slot':
            review.slotRevision = hashOf(4567);
          case 'group':
            review.permissions.otherGroups.single.memberSetSha256 =
                hashOf(5678);
          case 'scope':
            review.scopeSha256 = hashOf(6789);
        }
      };
      expect(t.widget<SwitchListTile>(race).value, isFalse);
      await t.ensureVisible(race);
      await t.pumpAndSettle();
      await t.tap(race);
      await t.pumpAndSettle();
      expect(host.records[0], before);
      expect(host.sends, 1);
      await t.tap(save);
      await t.pumpAndSettle();
      if (drift == 'none') {
        expect(host.sends, 2);
        expect(host.lastPreparedCommand!.hasConfirmEnhancementGrant(), isTrue);
        expect(host.inspected.last.replacesRecordId, before.record.recordId);
        expect(host.records[0]!.record.permissions,
            before.record.permissions.deepCopy()..hedge = true);
        expect(t.widget<SwitchListTile>(race).value, isTrue);
      } else {
        expect(host.sends, 1);
        expect(host.records[0], before);
        expect(
            find.byKey(const Key('daily-read-current-scope')), findsOneWidget);
      }
      await t.pumpWidget(const SizedBox());
    });
  }

  for (final consent in [false, true]) {
    testWidgets('DIRECT preview cannot change consent for racing ($consent)',
        (t) async {
      final host = DailyHost(rows: [
        rule(0)..value = 'work.example',
        rule(1, kind: 'Match', exit: 'DIRECT'),
      ])
        ..reviewedHedge = !consent;
      await show(t, host, ordinaryTraffic: true);
      await t.tap(find.byKey(const Key('daily-rule-1')));
      await t.pumpAndSettle();
      if (consent) {
        final race = find.byKey(const Key('ordinary-direct-race'));
        await t.ensureVisible(race);
        await t.pumpAndSettle();
        await t.tap(race);
        await t.pumpAndSettle();
      }
      await t.tap(find.byKey(const Key('daily-save')));
      await t.pumpAndSettle();
      expect(host.lastPreview!.permissions.hedge, consent);
      expect(host.sends, 0);
      expect(find.byKey(const Key('daily-read-current-scope')), findsOneWidget);
      await t.pumpWidget(const SizedBox());
    });
  }
  for (final changed in ['group', 'permissions']) {
    testWidgets('guided $changed drift requires rereading before confirm',
        (t) async {
      final group = pb.EnhancementGrantGroupChoice(
          name: 'Review',
          kind: 'Selector',
          selectionMode: 'selector',
          effectiveMemberCount: 2);
      final host = DailyHost()..catalogGroup = group;
      if (changed == 'group') {
        host.reviewedGroup = group.deepCopy()..effectiveMemberCount = 1;
      } else {
        host.reviewedHedge = false;
      }
      await show(t, host, ordinaryTraffic: true);
      await t.tap(find.byKey(const Key('daily-rule-2')));
      await t.pumpAndSettle();
      await t.tap(find.byKey(const Key('daily-save')));
      await t.pumpAndSettle();
      expect(host.lastPreview!.permissions.hedge, isTrue);
      expect(host.prepares, 0);
      expect(host.sends, 0);
      expect(find.byKey(const Key('daily-read-current-scope')), findsOneWidget);
      await t.pumpWidget(const SizedBox());
    });
  }
  for (final viewport in [
    const Size(360, 640),
    const Size(393, 873),
    const Size(844, 390),
    const Size(1070, 760),
    const Size(1280, 800),
  ]) {
    for (final scale in [1.0, 1.3, 2.0]) {
      testWidgets('expanded daily rules remain lazy at $viewport $scale',
          (t) async {
        t.platformDispatcher.textScaleFactorTestValue = scale;
        addTearDown(t.platformDispatcher.clearTextScaleFactorTestValue);
        final host = DailyHost(rows: [
          for (var i = 0; i < 1000; i++) rule(i),
          rule(1000, kind: 'Match'),
        ]);
        await show(t, host,
            ordinaryTraffic: true,
            viewport: viewport,
            theme: NetPilotTheme.data());
        final list = find.byKey(const Key('daily-rule-list'));
        final scroll =
            find.descendant(of: list, matching: find.byType(Scrollable)).first;
        final pos = t.state<ScrollableState>(scroll).position;
        Finder choice(int index) => find.byKey(ValueKey('daily-rule-$index'));
        final first = choice(0);
        final showMore = find.text('显示更多规则');
        Future<void> reveal(Finder finder, double delta) async {
          await t.scrollUntilVisible(finder.hitTestable(), delta,
              scrollable: scroll);
          await t.pumpAndSettle();
        }

        await reveal(first, 120);
        final before = pos.pixels;
        await t.tap(first);
        await t.pumpAndSettle();
        expect(t.widget<CheckboxListTile>(first).value, isTrue);
        final semantics = find.bySemanticsLabel(RegExp(r'^site0\.example'));
        expect(semantics, findsOneWidget);
        expect(
            t
                .getSemantics(semantics)
                .getSemanticsData()
                .flagsCollection
                .isChecked,
            CheckedState.isTrue);
        expect(pos.pixels, closeTo(before, 1));
        for (var i = 0; i < 2; i++) {
          await reveal(showMore, 135);
          await t.tap(showMore);
          await t.pumpAndSettle();
        }
        await reveal(choice(24), 190);
        expect(first, findsNothing);
        expect(choice(999), findsNothing);
        pos.jumpTo(0);
        await t.pumpAndSettle();
        expect(choice(24), findsNothing);
        await reveal(first, 120);
        expect(t.widget<CheckboxListTile>(first).value, isTrue);
        final search = find.byKey(const Key('daily-rule-search'));
        await reveal(search, -120);
        await t.enterText(search, 'site999.example');
        await t.pumpAndSettle();
        await reveal(choice(999), 100);
        expect(choice(0), findsNothing);
        expect(t.takeException(), isNull);
      });
    }
  }
  testWidgets(
      'saving only the other rules requires an explicit choice and leaves the default untouched',
      (t) async {
    final host = DailyHost(rows: [
      rule(0, kind: 'RULE-SET')..value = 'non-cn',
      rule(1, kind: 'Match', exit: 'DIRECT'),
    ])
      ..includeOtherGroup = true;
    await show(t, host, ordinaryTraffic: true);
    for (final n in [0, 1]) {
      await t.tap(find.byKey(ValueKey('daily-rule-$n')));
      await t.pumpAndSettle();
    }
    await t.tap(find.byKey(const Key('daily-save')));
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('backup-keep-default')));
    await t.pumpAndSettle();
    expect(host.previews, 0);
    expect(host.sends, 0);
    final confirm = find.byKey(const Key('backup-confirm-save'));
    expect(find.descendant(of: confirm, matching: find.text('仅保存其余 1 条规则')),
        findsOneWidget);
    await t.tap(confirm);
    await t.pumpAndSettle();
    expect(host.committed, [0]);
    expect(
        t.widget<CheckboxListTile>(find.byKey(const Key('daily-rule-1'))).value,
        isFalse);
    expect(find.text('已保存 1 个范围'), findsOneWidget);
  });

  testWidgets(
      'save from the bottom of a phone list completes a missing backup and reads back both scopes',
      (t) async {
    final host = DailyHost(rows: [
      for (var n = 0; n < 8; n++) rule(n),
      rule(8, kind: 'RULE-SET', exit: '日常代理')
        ..value = 'non-cn'
        ..adapterIsGroup = true,
      rule(9, kind: 'Match', exit: 'DIRECT'),
    ])
      ..catalogGroup = pb.EnhancementGrantGroupChoice(
          name: '日常代理',
          kind: 'Selector',
          selectionMode: 'selector',
          rawSelected: 'first',
          effectiveMemberCount: 5)
      ..additionalGroupNames.addAll(['AI 服务', '视频', '办公', '游戏', '下载']);
    const size = Size(360, 600);
    var finished = 0;
    await show(t, host,
        ordinaryTraffic: true,
        viewport: size,
        theme: NetPilotTheme.data(),
        onOrdinarySetupFinished: () => finished++,
        connectionControlsBuilder: (_,
                {required localOperationInProgress, required compact}) =>
            const SizedBox(height: 54, child: Center(child: Text('VPN 已连接'))));
    final list = find
        .descendant(
            of: find.byKey(const Key('daily-rule-list')),
            matching: find.byType(Scrollable))
        .first;
    final fallback = find.byKey(const Key('daily-rule-9'));
    final scope = find.byKey(const Key('daily-rule-8'));
    final save = find.byKey(const Key('daily-save'));
    Future<void> tapItem(Finder item) async {
      await t.scrollUntilVisible(item.hitTestable(), 140, scrollable: list);
      await Scrollable.ensureVisible(t.element(item), alignment: .5);
      await t.pumpAndSettle();
      await t.tap(item.hitTestable());
      await t.pumpAndSettle();
    }

    await tapItem(fallback);
    await tapItem(find.text('显示更多规则'));
    await tapItem(scope);
    expect(fallback.hitTestable(), findsNothing);
    expect(find.text('已选 2 条'), findsOneWidget);
    expect(save.hitTestable(), findsOneWidget);
    expect(find.descendant(of: save, matching: find.text('选择备用组并保存')),
        findsOneWidget);
    await t.tap(save);
    await t.pumpAndSettle();
    final confirm = find.byKey(const Key('backup-confirm-save'));
    expect(t.widget<FilledButton>(confirm).onPressed, isNull);
    expect(host.previews, 0);
    expect(host.sends, 0);
    await t.tap(find.byKey(const Key('backup-group-close')));
    await t.pumpAndSettle();
    expect(find.text('已选 2 条'), findsOneWidget);
    expect(host.sends, 0);

    final selectedOnly = find.byKey(const Key('daily-selected-only'));
    await t.tap(selectedOnly);
    await t.pumpAndSettle();
    expect(t.widget<FilterChip>(selectedOnly).selected, isTrue);
    expect(t.widget<CheckboxListTile>(fallback).value, isTrue);
    expect(t.widget<CheckboxListTile>(scope).value, isTrue);
    expect(find.byKey(const Key('daily-rule-0')), findsNothing);
    expect(host.previews, 0);

    await t.tap(selectedOnly);
    await t.pumpAndSettle();
    final search = find.byKey(const Key('daily-rule-search'));
    await t.enterText(search, 'site0');
    await t.pumpAndSettle();
    expect(scope, findsNothing);
    await t.tap(selectedOnly);
    await t.pumpAndSettle();
    expect(t.widget<CheckboxListTile>(scope).value, isTrue);
    await t.tap(selectedOnly);
    await t.pumpAndSettle();
    expect(t.widget<TextField>(search).controller?.text, 'site0');
    await t.tap(find.byKey(const Key('daily-clear-search')).hitTestable());
    await t.pumpAndSettle();
    expect(t.widget<TextField>(search).controller?.text, isEmpty);

    await t.tap(save);
    await t.pumpAndSettle();
    final backupSearch = find.byKey(const Key('backup-group-search'));
    await t.enterText(backupSearch, 'not-a-proxy');
    await t.pumpAndSettle();
    expect(find.text('没有匹配的代理组'), findsOneWidget);
    await t.tap(find.byKey(const Key('backup-clear-search')));
    await t.pumpAndSettle();
    expect(t.widget<TextField>(backupSearch).controller?.text, isEmpty);
    expect(t.widget<FilledButton>(confirm).onPressed, isNull);
    await t.enterText(backupSearch, '日常');
    await t.pumpAndSettle();
    await t.tap(find.byKey(const ValueKey('backup-group-日常代理')));
    await t.pumpAndSettle();
    final race = find.byKey(const Key('ordinary-direct-race'));
    await t.ensureVisible(race);
    await t.pumpAndSettle();
    expect(t.widget<SwitchListTile>(race).value, isFalse);
    await t.tap(race.hitTestable());
    await t.pumpAndSettle();
    expect(find.text('TLS 握手竞速 · 日常代理'), findsOneWidget);
    expect(host.sends, 0);
    await t.tap(confirm);
    await t.pumpAndSettle();
    expect(t.takeException(), isNull);
    expect(finished, 1);
    expect(host.committed, [8, 9]);
    expect(host.records[8]!.record.permissions.proxyToDirect, isTrue);
    expect(host.records[8]!.record.permissions.withinOriginalGroup, isTrue);
    expect(host.records[8]!.record.permissions.otherGroups, isEmpty);
    expect(host.records[9]!.record.permissions.directToProxy, isTrue);
    expect(host.records[9]!.record.permissions.hedge, isTrue);
    expect(find.text('已允许 TLS 握手竞速'), findsOneWidget);
    expect(host.records[9]!.record.permissions.otherGroups.single.name, '日常代理');
    expect(find.text('已授权规则 · 2'), findsOneWidget);
    expect(find.text('原出口 直连'), findsOneWidget);
    expect(find.text('备选 日常代理'), findsOneWidget);
    expect(find.text('组内所有可用节点'), findsOneWidget);
    expect(find.text('备选 直连'), findsOneWidget);

    await t.pumpWidget(const SizedBox());
    await show(t, host, ordinaryTraffic: true, viewport: size);
    expect(find.text('已保存 2 个范围'), findsOneWidget);
    expect(t.widget<CheckboxListTile>(fallback).value, isTrue);
    expect(t.widget<FilledButton>(save).onPressed, isNull);
  });

  testWidgets('the backup sheet counts changes and can save only a revocation',
      (t) async {
    final host = DailyHost(rows: [
      rule(0, kind: 'RULE-SET')..value = 'non-cn',
      rule(1, kind: 'Match', exit: 'DIRECT'),
    ])
      ..includeOtherGroup = true;
    await show(t, host, ordinaryTraffic: true);
    final proxy = find.byKey(const Key('daily-rule-0'));
    final fallback = find.byKey(const Key('daily-rule-1'));
    final save = find.byKey(const Key('daily-save'));
    final keep = find.byKey(const Key('backup-keep-default'));
    final confirm = find.byKey(const Key('backup-confirm-save'));

    await t.tap(proxy);
    await t.pumpAndSettle();
    await t.tap(save);
    await t.pumpAndSettle();
    expect(host.committed, [0]);

    await t.tap(fallback);
    await t.pumpAndSettle();
    await t.tap(save);
    await t.pumpAndSettle();
    expect(keep, findsNothing);
    expect(find.descendant(of: confirm, matching: find.text('确认并保存 1 条规则')),
        findsOneWidget);
    await t.tap(find.byKey(const Key('backup-group-close')));
    await t.pumpAndSettle();

    await t.tap(proxy);
    await t.pumpAndSettle();
    await t.tap(save);
    await t.pumpAndSettle();
    await t.tap(keep);
    await t.pumpAndSettle();
    expect(host.committed, [0]);
    expect(find.descendant(of: confirm, matching: find.text('仅保存其他更改')),
        findsOneWidget);
    await t.tap(confirm);
    await t.pumpAndSettle();

    expect(host.committed, [0, 0]);
    expect(host.records[0]?.desiredState, 'revoked');
    expect(host.records.containsKey(1), isFalse);
  });

  testWidgets('only selecting a proxy rule does not ask for a default backup',
      (t) async {
    final host = DailyHost(rows: [
      rule(0, kind: 'RULE-SET')..value = 'non-cn',
      rule(1, kind: 'Match', exit: 'DIRECT'),
    ])
      ..includeOtherGroup = true;
    await show(t, host, ordinaryTraffic: true);
    await t.tap(find.byKey(const Key('daily-rule-1')));
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('daily-rule-0')));
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('daily-rule-1')));
    await t.pumpAndSettle();
    expect(find.byKey(const Key('daily-backup')), findsNothing);
    await t.tap(find.byKey(const Key('daily-save')));
    await t.pumpAndSettle();
    expect(host.committed, [0]);
    expect(host.records[0]!.record.permissions.otherGroups, isEmpty);
  });

  testWidgets(
      '80 backup groups scroll lazily and keep confirmation reachable with the keyboard open',
      (t) async {
    final host = DailyHost(rows: [
      rule(0),
      rule(1, kind: 'Match', exit: 'DIRECT'),
    ])
      ..additionalGroupNames.addAll(List.generate(79, (i) => 'Group $i'))
      ..additionalGroupNames.add('Backup');
    t.platformDispatcher.textScaleFactorTestValue = 1.4;
    addTearDown(t.platformDispatcher.clearTextScaleFactorTestValue);
    await show(t, host,
        ordinaryTraffic: true,
        viewport: const Size(720, 360),
        language: AppLanguage.en,
        theme: NetPilotTheme.data());
    final fallback = find.byKey(const Key('daily-rule-1'));
    await t.ensureVisible(fallback);
    await t.pumpAndSettle();
    await t.tap(fallback.hitTestable());
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('daily-save')).hitTestable());
    await t.pumpAndSettle();
    final search = find.byKey(const Key('backup-group-search'));
    final list = find
        .descendant(
            of: find.byType(BottomSheet),
            matching: find.byType(CustomScrollView))
        .first;
    expect(t.widget<CustomScrollView>(list).shrinkWrap, isFalse);
    final choice = find.byKey(const ValueKey('backup-group-Backup'));
    expect(choice, findsNothing);
    final scroll =
        find.descendant(of: list, matching: find.byType(Scrollable)).first;
    await t.scrollUntilVisible(choice, 440, scrollable: scroll);
    expect(choice.hitTestable(), findsOneWidget);
    t.state<ScrollableState>(scroll).position.jumpTo(0);
    await t.pumpAndSettle();
    await t.ensureVisible(search);
    await t.tap(search);
    t.view.viewInsets = const FakeViewPadding(bottom: 124);
    addTearDown(t.view.resetViewInsets);
    await t.pumpAndSettle();
    expect(t.widget<CustomScrollView>(list).shrinkWrap, isFalse);
    await t.enterText(search, 'backup');
    await t.pumpAndSettle();
    expect(t.widget<CustomScrollView>(list).shrinkWrap, isTrue);
    expect(t.testTextInput.hasAnyClients, isTrue);
    await t.ensureVisible(choice);
    await t.pumpAndSettle();
    await t.tap(choice.hitTestable());
    await t.pumpAndSettle();
    expect(t.takeException(), isNull);
    expect(find.byKey(const Key('backup-confirm-save')).hitTestable(),
        findsOneWidget);
    t.view.viewInsets = const FakeViewPadding(bottom: 282);
    await t.pumpAndSettle();
    expect(t.getSize(list).height, inExclusiveRange(0, 78));
    expect(t.takeException(), isNull);
    expect(host.sends, 0);
    t.view.resetViewInsets();
    await t.pumpWidget(const SizedBox());
  });

  testWidgets(
      'a different readback stays actionable and existing saved scopes can finish setup',
      (t) async {
    final host = DailyHost()..mismatchedReadback = true;
    var finished = 0;
    await show(t, host,
        ordinaryTraffic: true, onOrdinarySetupFinished: () => finished++);
    await t.tap(find.byKey(const Key('daily-rule-0')));
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('daily-save')));
    await t.pumpAndSettle();
    expect(host.committed, [0]);
    expect(find.textContaining('已确认完成 0 项'), findsOneWidget);
    expect(finished, 0);
    host.mismatchedReadback = false;
    await t.tap(find.byKey(const Key('daily-read-current-scope')));
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('daily-finish-saved')));
    await t.pumpAndSettle();
    expect(host.sends, 1);
    expect(finished, 1);
  });

  testWidgets(
      'losing VPN ownership during the final readback does not finish setup',
      (t) async {
    final authority = GrantSourceAuthority();
    addTearDown(authority.dispose);
    var finished = 0;
    final host = DailyHost()
      ..onReadback = () {
        authority.stopInProgress = true;
        authority.publish();
      };
    await show(t, host,
        ordinaryTraffic: true,
        sourceAuthority: authority,
        onOrdinarySetupFinished: () => finished++);
    await t.tap(find.byKey(const Key('daily-rule-0')));
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('daily-save')));
    await t.pumpAndSettle();
    expect(host.committed, [0]);
    expect(finished, 0);
    expect(find.byKey(const Key('ordinary-guide-finish')), findsNothing);
    await t.pumpWidget(const SizedBox());
  });

  testWidgets('a backup choice cannot save after the active VPN changes',
      (t) async {
    final host = DailyHost(rows: [
      rule(0),
      rule(1, kind: 'Match', exit: 'DIRECT'),
    ])
      ..includeOtherGroup = true;
    final authority = GrantSourceAuthority();
    addTearDown(authority.dispose);
    await show(t, host, ordinaryTraffic: true, sourceAuthority: authority);
    await t.tap(find.byKey(const Key('daily-rule-1')));
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('daily-save')));
    await t.pumpAndSettle();
    await t.tap(find.byKey(const ValueKey('backup-group-Other')));
    await t.pumpAndSettle();
    authority.stopInProgress = true;
    authority.publish();
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('backup-confirm-save')));
    await t.pumpAndSettle();
    expect(host.previews, 0);
    expect(host.sends, 0);
    expect(find.text('重新读取线路'), findsOneWidget);
    await t.pumpWidget(const SizedBox());
  });

  testWidgets('review selected hides unchecked defaults and retained rules',
      (t) async {
    final host = DailyHost(rows: [
      for (var n = 0; n < 7; n++) rule(n),
      rule(7, exit: 'Fixed'),
      rule(8, kind: 'Match'),
    ]);
    await show(t, host, ordinaryTraffic: true);
    final fallback = find.byKey(const Key('daily-rule-8'));
    final chosen = find.byKey(const Key('daily-rule-0'));
    final filter = find.byKey(const Key('daily-selected-only'));
    final retained = find.text('继续按 YAML · 1 条规则');
    expect(fallback, findsOneWidget);
    expect(retained, findsOneWidget);
    await t.tap(chosen);
    await t.pumpAndSettle();
    await t.tap(filter);
    await t.pumpAndSettle();
    expect(t.widget<CheckboxListTile>(chosen).value, isTrue);
    expect(fallback, findsNothing);
    expect(retained, findsNothing);
    await t.tap(filter);
    await t.pumpAndSettle();
    expect(fallback, findsOneWidget);
    expect(retained, findsOneWidget);
    expect(host.sends, 0);
  });

  testWidgets('review exposes every rule that keeps its YAML route', (t) async {
    t.view.physicalSize = const Size(1080, 1800);
    t.view.devicePixelRatio = 1;
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    final host = OrdinaryHost([
      rule(0),
      for (var i = 1; i <= 17; i++) rule(i, exit: 'Fixed'),
      rule(18, kind: 'Match'),
    ]);
    await show(t, host, ordinaryTraffic: true);

    await t.tap(find.text('继续按 YAML · 17 条规则'));
    await t.pumpAndSettle();
    expect(find.text('Domain site6.example'), findsOneWidget);
    expect(find.text('Domain site7.example'), findsNothing);

    final showMore = find.byKey(const Key('daily-show-more-retained'));
    await t.ensureVisible(showMore);
    await t.tap(showMore);
    await t.pumpAndSettle();
    expect(find.text('Domain site16.example'), findsOneWidget);
    expect(find.text('Domain site17.example'), findsNothing);

    await t.ensureVisible(showMore);
    await t.tap(showMore);
    await t.pumpAndSettle();
    expect(find.text('Domain site17.example'), findsOneWidget);
    expect(showMore, findsNothing);
    expect(host.sends, 0);
  });

  testWidgets('guided batch can finish after the exact rule is read back',
      (t) async {
    final host = DailyHost();
    var finished = 0;
    await show(t, host,
        ordinaryTraffic: true, onOrdinarySetupFinished: () => finished++);
    expect(find.byKey(const Key('ordinary-guide-finish')), findsNothing);
    await t.tap(find.byKey(const Key('daily-rule-1')));
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('daily-save')));
    await t.pumpAndSettle();
    expect(host.committed, [1]);
    expect(finished, 1);
    await t.tap(find.byKey(const Key('ordinary-guide-finish')));
    await t.pumpAndSettle();
    expect(finished, 1);
    await t.pumpWidget(const SizedBox());
  });

  testWidgets('guided review can save six rules with a single live Core lease',
      (t) async {
    t.view.physicalSize = const Size(1080, 1800);
    t.view.devicePixelRatio = 1;
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    final host = DailyHost(rows: [
      for (var n = 0; n < 6; n++) rule(n),
      rule(6, kind: 'Match'),
    ]);
    var finishCount = 0;
    await show(t, host,
        ordinaryTraffic: true, onOrdinarySetupFinished: () => finishCount++);
    final showMore = find.text('显示更多规则');
    await t.ensureVisible(showMore);
    await t.tap(showMore);
    await t.pumpAndSettle();
    for (var n = 0; n < 6; n++) {
      final checkbox = find.byKey(ValueKey('daily-rule-$n'));
      await t.ensureVisible(checkbox);
      await t.tap(checkbox);
      await t.pumpAndSettle();
    }
    expect(find.text('已选 6 条'), findsOneWidget);
    expect(host.previews, 0);
    expect(host.sends, 0);

    await t.tap(find.byKey(const Key('daily-save')));
    await t.pumpAndSettle();
    expect(host.previews, 6);
    expect(host.prepared, isEmpty);
    expect(host.peakLiveReviews, 1);
    expect(host.committed, [0, 1, 2, 3, 4, 5]);
    expect(finishCount, 1);
  });

  for (final refresh in ['unchanged', 'provider changed', 'unavailable']) {
    testWidgets('guided rule-set save after a 45-second pause: $refresh',
        (t) async {
      var now = 1800000000000;
      const lifetime = Duration(seconds: 30);
      final host = DailyHost(rows: [
        rule(0, kind: 'RULE-SET')..value = 'non-cn',
        rule(1, kind: 'Match'),
      ])
        ..reviewDeadlineUnixMs = now + lifetime.inMilliseconds;
      var finished = 0;
      await show(t, host,
          ordinaryTraffic: true,
          onOrdinarySetupFinished: () => finished++,
          scoped: status(now + 17000, udpEnabled: true),
          nowMs: () => now);
      expect(find.textContaining('新 UDP/QUIC'), findsOneWidget);
      final selectedRule = find.byKey(const Key('daily-rule-0'));
      final save = find.byKey(const Key('daily-save'));
      await t.tap(selectedRule);
      await t.pumpAndSettle();

      const wait = Duration(seconds: 45);
      now += wait.inMilliseconds;
      await t.pump(wait);
      expect(find.textContaining('新 UDP/QUIC'), findsNothing);
      expect(t.widget<CheckboxListTile>(selectedRule).value, isTrue);
      expect(t.widget<FilledButton>(save).onPressed, isNotNull);
      expect(host.previews, 0);
      expect(host.prepares, 0);
      expect(host.sends, 0);

      host.reviewDeadlineUnixMs = now + lifetime.inMilliseconds;
      if (refresh == 'provider changed') host.activeCatalog = h('b');
      if (refresh == 'unavailable') {
        host.previewError = StateError('Rule provider unavailable');
      }
      await t.tap(save);
      await t.pumpAndSettle();

      if (refresh == 'unchanged') {
        final fresh = host.inspected.single;
        expect(fresh.validUntilUnixMs.toInt(), greaterThan(now));
        expect(fresh.scope.rule.ruleProviderSemanticSha256, h());
        expect(host.lastPreparedCommand!.confirmEnhancementGrant.reviewId,
            fresh.reviewId);
        expect(host.sends, 1);
        expect(host.committed, [0]);
        expect(finished, 1);
      } else {
        expect(host.prepares, 0);
        expect(host.sends, 0);
        expect(host.committed, isEmpty);
        expect(finished, 0);
        expect(t.widget<CheckboxListTile>(selectedRule).value, isTrue);
        expect(
            find.byKey(const Key('daily-read-current-scope')), findsOneWidget);
      }
      await t.pumpWidget(const SizedBox());
    });
  }

  testWidgets('batch progress counts verified grants, not sent commands',
      (t) async {
    final host = _DelayedReadbackHost();
    await show(t, host, ordinaryTraffic: true, onOrdinarySetupFinished: () {});
    for (final n in [0, 1]) {
      await t.tap(find.byKey(ValueKey('daily-rule-$n')));
      await t.pumpAndSettle();
    }
    final save = find.byKey(const Key('daily-save'));
    await t.tap(save);
    await t.pump();
    final progress = find.byKey(const Key('daily-saving-progress'));
    expect(host.committed, [0]);
    expect(t.widget<LinearProgressIndicator>(progress).value, 0);
    expect(t.widget<FilledButton>(save).onPressed, isNull);
    host.first.complete();
    await t.pump();
    expect(host.committed, [0, 1]);
    expect(t.widget<LinearProgressIndicator>(progress).value, .5);
    expect(find.text('已核对并保存 1 / 2 项'), findsOneWidget);
    expect(find.text('已授权规则 · 2'), findsNothing);
    host.second.complete();
    await t.pumpAndSettle();
    expect(progress, findsNothing);
    expect(find.text('已授权规则 · 2'), findsOneWidget);
    expect(host.sends, 2);
  });

  testWidgets('setup stays incomplete when only part of the choice is saved',
      (t) async {
    final host = DailyHost()..replaceBinding = true;
    var finished = false;
    await show(t, host,
        ordinaryTraffic: true, onOrdinarySetupFinished: () => finished = true);
    final fallback = find.byKey(const Key('daily-rule-2'));
    await t.ensureVisible(fallback);
    await t.tap(fallback);
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('daily-rule-1')));
    await t.pumpAndSettle();
    await t.tap(find.byKey(const Key('daily-save')));
    await t.pumpAndSettle();
    expect(host.committed, [1]);
    expect(find.textContaining('已确认完成 1 项'), findsOneWidget);
    expect(find.byKey(const Key('ordinary-guide-finish')), findsNothing);
    expect(find.text('暂按原配置'), findsNothing);
    expect(finished, isFalse);

    host.replaceBinding = false;
    await t.tap(find.byKey(const Key('daily-read-current-scope')));
    await t.pumpAndSettle();
    expect(t.widget<CheckboxListTile>(fallback).value, isTrue);
    expect(find.textContaining('已保留 1 项未保存的变更'), findsOneWidget);
    expect(host.sends, 1);
    await t.tap(find.byKey(const Key('daily-save')));
    await t.pumpAndSettle();
    expect(host.committed, [1, 2]);
    expect(finished, isTrue);
    await t.pumpWidget(const SizedBox());
  });

  testWidgets('saving another rule cannot renew an expired untouched scope',
      (t) async {
    final host = DailyHost();
    var now = DateTime.now().millisecondsSinceEpoch;
    final work = find.byKey(const Key('daily-rule-0'));
    final download = find.byKey(const Key('daily-rule-1'));
    final save = find.byKey(const Key('daily-save'));
    await show(t, host, ordinaryTraffic: true, nowMs: () => now);
    await t.tap(work);
    await t.pumpAndSettle();
    await t.tap(save);
    await t.pumpAndSettle();
    await t.pumpWidget(const SizedBox());

    host.records[0]!.record.expiresAtUnixMs = Int64(now + 1000);
    await show(t, host, ordinaryTraffic: true, nowMs: () => now);
    expect(t.widget<CheckboxListTile>(work).value, isTrue);
    now += 2000;
    await t.tap(download);
    await t.pumpAndSettle();
    expect(t.widget<CheckboxListTile>(work).value, isFalse);
    await t.tap(save);
    await t.pumpAndSettle();
    expect(host.committed, [0, 1]);
    expect(host.previews, 2);
    await t.pumpWidget(const SizedBox());
  });

  testWidgets('reread keeps independent edits and drops a stale revoke',
      (t) async {
    final host = DailyHost();
    final work = find.byKey(const Key('daily-rule-0'));
    final download = find.byKey(const Key('daily-rule-1'));
    final save = find.byKey(const Key('daily-save'));
    await show(t, host, ordinaryTraffic: true);
    await t.tap(work);
    await t.pumpAndSettle();
    await t.tap(save);
    await t.pumpAndSettle();

    await t.tap(work);
    await t.pumpAndSettle();
    await t.tap(download);
    await t.pumpAndSettle();
    host.records[0]!.slotRevision = hashOf(++host.epoch);
    await t.tap(find.byKey(const Key('daily-actions')));
    await t.pumpAndSettle();
    await t.tap(find.text('读取当前范围'));
    await t.pumpAndSettle();
    expect(t.widget<CheckboxListTile>(work).value, isTrue);
    expect(t.widget<CheckboxListTile>(download).value, isTrue);
    expect(find.textContaining('1 项授权已变化'), findsOneWidget);
    expect(host.sends, 1);
    await t.tap(save);
    await t.pumpAndSettle();
    expect(host.committed, [0, 1]);
    expect(host.records[0]!.desiredState, 'active');
    await t.pumpWidget(const SizedBox());
  });

  for (final variant in ['normal', 'changed', 'unknown']) {
    testWidgets('one reviewed gesture and exact scopes: $variant', (t) async {
      final host = DailyHost()
        ..replaceBinding = variant == 'changed'
        ..loseSecond = variant == 'unknown';
      await show(t, host, ordinaryTraffic: true);
      expect(host.committed, isEmpty);
      final fallback = find.byKey(const Key('daily-rule-2'));
      expect(t.widget<CheckboxListTile>(fallback).value, isFalse);
      await t.ensureVisible(fallback);
      await t.tap(fallback);
      await t.pumpAndSettle();
      await t.tap(find.byKey(const Key('daily-rule-1')));
      await t.pumpAndSettle();
      await t.tap(find.byKey(const Key('daily-save')));
      await t.pumpAndSettle();
      expect(host.committed, variant == 'normal' ? [1, 2] : [1]);
      expect(host.records.containsKey(0), false);
      if (variant == 'normal') {
        expect(find.textContaining('已保存 2 个范围'), findsOneWidget);
        await t.tap(find.byKey(const Key('daily-rule-1')));
        await t.pumpAndSettle();
        await t.tap(find.byKey(const Key('daily-save')));
        await t.pumpAndSettle();
        expect(host.records[1]!.desiredState, 'revoked');
        expect(host.records[1]!.revision,
            greaterThan(host.records[1]!.record.revision));
        expect(find.byKey(const Key('daily-read-current-scope')), findsNothing);
        expect(host.records[2]!.desiredState, 'active');
      } else {
        expect(find.textContaining('已确认完成 1 项'), findsOneWidget);
        if (variant == 'unknown') {
          final pending = find.byKey(const Key('pending-target-operation'));
          expect(pending.hitTestable(), findsOneWidget);
          await t.tap(pending);
          await t.pumpAndSettle();
          expect(find.byKey(const Key('pending-query-result')), findsOneWidget);
          expect(host.sends, 2);
        }
      }
      await t.pumpWidget(const SizedBox());
    });
  }
}
