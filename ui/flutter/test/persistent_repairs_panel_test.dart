import 'dart:async';
import 'dart:io';
import 'dart:ui' as ui;
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/persistent_repair_models.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/rules/persistent_repairs_panel.dart';
import 'support/captured_fixture_replay.dart';
import 'support/product_test_fonts.dart';

// Display/transport fixture only. It grants no native source or network proof.
pb.ReadRuntimePersistentRepairsResponse persistentDisplayFixture(
    {String profile = 'profile-a', int? at}) {
  final now = at ?? DateTime.now().millisecondsSinceEpoch;
  final sha = 'sha256:${'a' * 64}', id = 'prr1:${'b' * 32}';
  final review = pb.RuntimePersistentRepairReview(
      scope: pb.RuntimePersistentRepairScope(
          domains: ['download.example'], addressPrefixes: ['183.2.172.0/24']),
      verifiedTarget: pb.RuntimeTargetIdentity(
          kind: 'domain',
          value: 'download.example',
          port: 443,
          protocol: 'tcp',
          family: 'ipv4'),
      verifiedAddress: '183.2.172.177',
      profileId: profile,
      configurationRevision: sha,
      selectedPath: 'DIRECT',
      originalRuleIndex: 0,
      originalRuleFingerprint: sha,
      sourceBindingSha256: sha,
      sourceProposalIdentity: sha,
      failureIdentity: sha,
      comparisonIdentity: sha,
      evidenceKind: 'native_fixed_address_comparison',
      verifiedLayer: 'http',
      verifiedAtUnixMs: Int64(now - 2000),
      createdAtUnixMs: Int64(now - 1000),
      reviewUntilUnixMs: Int64(now + 10000),
      scopeExpanded: true,
      newConnectionsOnly: true,
      businessCompletion: 'unconfirmed',
      identitySha256: sha);
  return pb.ReadRuntimePersistentRepairsResponse(
      profileId: profile,
      sourceStateVersion:
          common.StateVersion(lineage: 's1:${'c' * 32}', generation: Int64(2)),
      configurationRevision: sha,
      collectionRevision: sha,
      collectionEpoch: Int64(2),
      observedAtUnixMs: Int64(now),
      complete: true,
      records: [
        pb.RuntimePersistentRepairRecord(
            recordId: id,
            recordRevision: Int64(2),
            recordSha256: sha,
            savedRecordRevision: Int64(2),
            savedAtUnixMs: Int64(now - 500),
            changedAtUnixMs: Int64(now - 500),
            state: persistentEnabled,
            reviewed: review,
            executionStatus: pb.RuntimePersistentRepairExecutionStatus(
                state: 'confirmed_active',
                reasonCode: 'native_current_record_installed',
                observedAtUnixMs: Int64(now),
                snapshotSha256: sha,
                snapshotGeneration: Int64(2),
                collectionEpoch: Int64(2),
                collectionSha256: sha,
                ownerEpoch: 'fixture-owner',
                recordId: id,
                recordRevision: Int64(2),
                recordSha256: sha,
                executionSha256: sha))
      ]);
}

class ReadRepairs implements PersistentRepairClientPort {
  Future<PersistentRepairsView> Function(String)? next;
  @override
  Future<PersistentRepairsView> readProfile(String profile) =>
      next?.call(profile) ??
      Future.value(PersistentRepairsView(
          profile, persistentDisplayFixture(profile: profile)));
}

Widget app(ReadRepairs client,
        {String profile = 'profile-a',
        double scale = 1,
        bool hideWhenEmpty = false,
        int Function()? nowMs,
        AppLanguage language = AppLanguage.zh}) =>
    AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context)
                    .copyWith(textScaler: TextScaler.linear(scale)),
                child: RepaintBoundary(
                    key: const Key('repair-image'), child: child!)),
            home: Scaffold(
                body: SafeArea(
                    child:
                        ListView(padding: const EdgeInsets.all(16), children: [
              PersistentRepairsPanel(
                  client: client,
                  profileId: profile,
                  nowMs: nowMs,
                  hideWhenEmpty: hideWhenEmpty,
                  showPendingOperation: !hideWhenEmpty)
            ])))));
void main() {
  setUpAll(loadProductTestFonts);
  testWidgets(
      'hidden ticker and paused app cancel repair polling and resume exactly once',
      (tester) async {
    var reads = 0;
    final client = ReadRepairs()
      ..next = (profile) async {
        reads++;
        return PersistentRepairsView(
            profile, persistentDisplayFixture(profile: profile));
      };
    final visible = ValueNotifier(false);
    addTearDown(visible.dispose);
    await tester.pumpWidget(ValueListenableBuilder(
        valueListenable: visible,
        child: app(client),
        builder: (_, enabled, child) =>
            TickerMode(enabled: enabled, child: child!)));
    await tester.pump(const Duration(seconds: 15));
    expect(reads, 0);
    visible.value = true;
    await tester.pumpAndSettle();
    expect(reads, 1);
    await tester.pump(const Duration(seconds: 5));
    expect(reads, 2);
    visible.value = false;
    await tester.pump();
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    visible.value = true;
    await tester.pump();
    await tester.pump(const Duration(seconds: 20));
    expect(reads, 2);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpAndSettle();
    expect(reads, 3);
    await tester.pumpWidget(const SizedBox.shrink());
    await tester.pump(const Duration(seconds: 10));
    expect(reads, 3);
  });
  for (final language in [AppLanguage.zh, AppLanguage.en]) {
    testWidgets(
        'captured disabled repair waits for native removal: ${language.name}',
        (tester) async {
      final waiting =
          loadCapturedFixture('persistent_repair_toggle_core_current', '14');
      final removed =
          loadCapturedFixture('persistent_repair_toggle_core_current', '15');
      final waitingResponse = waiting.response;
      final removedResponse = removed.response;
      expect(waitingResponse.schemaFingerprint, capturedFixtureFingerprint);
      expect(removedResponse.schemaFingerprint, capturedFixtureFingerprint);
      var incoming = waitingResponse.execute.readRuntimePersistentRepairs;
      final profile = incoming.profileId;
      expect(
          incoming.records.single.state,
          pb.RuntimePersistentRepairState
              .RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED);
      expect(incoming.records.single.executionStatus.state, 'unavailable');
      expect(
          removedResponse.execute.readRuntimePersistentRepairs.records.single
              .executionStatus.state,
          'confirmed_inactive');
      final client = ReadRepairs()
        ..next = (profile) async => PersistentRepairsView(profile, incoming);
      // Keep the historical capture bytes and timestamps intact. The display
      // clock observes each recorded read at its own time; this grants no
      // current runtime authority or new execution evidence.
      await tester.pumpWidget(app(client,
          profile: profile,
          language: language,
          nowMs: () => incoming.observedAtUnixMs.toInt()));
      await tester.pumpAndSettle();
      final waitingLabel = language == AppLanguage.zh
          ? '停用已保存 · 等待运行确认'
          : 'Disable request saved · Awaiting runtime confirmation';
      final removedLabel = language == AppLanguage.zh ? '已停用' : 'Disabled';
      expect(find.textContaining(waitingLabel), findsOneWidget);
      expect(find.textContaining('· $removedLabel'), findsNothing);
      incoming = removedResponse.execute.readRuntimePersistentRepairs;
      await tester
          .tap(find.byTooltip(language == AppLanguage.zh ? '刷新' : 'Refresh'));
      await tester.pumpAndSettle();
      expect(find.textContaining(waitingLabel), findsNothing);
      expect(find.textContaining('· $removedLabel'), findsOneWidget);
      expect(waitingResponse.writeToBuffer(), waiting.responseBytes);
      expect(removedResponse.writeToBuffer(), removed.responseBytes);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  testWidgets(
      'daily repairs hide fresh empty results but reveal refresh failure',
      (tester) async {
    final client = ReadRepairs();
    final first = Completer<PersistentRepairsView>();
    client.next = (_) => first.future;
    await tester.pumpWidget(app(client, hideWhenEmpty: true));
    expect(find.text('正在读取…'), findsOneWidget);
    final empty = persistentDisplayFixture()..records.clear();
    first.complete(PersistentRepairsView('profile-a', empty));
    await tester.pumpAndSettle();
    expect(find.byType(Card), findsNothing);
    client.next = (_) => Future.error(StateError('Unavailable'));
    await tester.pump(const Duration(seconds: 5));
    await tester.pumpAndSettle();
    expect(find.text('暂时无法确认运行状态，请刷新重试。'), findsOneWidget);
    client.next = (profile) async => PersistentRepairsView(
        profile, persistentDisplayFixture(profile: profile));
    await tester.tap(find.byTooltip('刷新'));
    await tester.pumpAndSettle();
    expect(find.text('download.example'), findsWidgets);
    expect(find.byType(Card), findsWidgets);
    await tester.pumpWidget(const SizedBox());
  });

  test(
      'read rejects foreign profile, missing scope side and false installation identity',
      () {
    final v = persistentDisplayFixture();
    expect(
        PersistentRepairsView('profile-a', v)
            .facts
            .records
            .single
            .reviewed
            .originalRuleIndex,
        0);
    for (final change
        in <void Function(pb.ReadRuntimePersistentRepairsResponse)>[
      (v) => v.profileId = 'other',
      (v) => v.records.single.reviewed.scope.addressPrefixes.clear(),
      (v) => v.records.single.executionStatus.recordId = 'prr1:${'d' * 32}',
      (v) => v.records.single.executionStatus.state = 'invented',
      (v) => v.records.single.state = persistentRevoked,
    ]) {
      final bad = v.deepCopy();
      change(bad);
      expect(() => PersistentRepairsView('profile-a', bad),
          throwsA(isA<NetPilotControlV1Exception>()));
    }
  });
  testWidgets('failed refresh withdraws the previously empty collection',
      (tester) async {
    final client = ReadRepairs();
    client.next = (profile) => Future.value(PersistentRepairsView(
        profile, persistentDisplayFixture(profile: profile)..records.clear()));
    await tester.pumpWidget(app(client));
    await tester.pumpAndSettle();
    expect(find.textContaining('还没有保存的修复'), findsOneWidget);
    client.next = (_) => Future.error(StateError('unavailable'));
    await tester.tap(find.byTooltip('刷新'));
    await tester.pumpAndSettle();
    expect(find.textContaining('还没有保存的修复'), findsNothing);
    expect(find.textContaining('暂时无法确认'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets('returning from an editor refreshes without a false read error',
      (tester) async {
    final client = ReadRepairs();
    var reads = 0;
    final pending = Completer<PersistentRepairsView>();
    var hold = false;
    client.next = (profile) {
      reads++;
      return hold
          ? pending.future
          : Future.value(PersistentRepairsView(profile,
              persistentDisplayFixture(profile: profile)..records.clear()));
    };
    await tester.pumpWidget(app(client));
    await tester.pumpAndSettle();
    expect(find.textContaining('还没有保存的修复'), findsOneWidget);
    final before = reads;
    final navigator =
        Navigator.of(tester.element(find.byType(PersistentRepairsPanel)));
    unawaited(navigator.push(MaterialPageRoute<void>(
        builder: (_) => const Scaffold(body: Text('Editor')))));
    await tester.pumpAndSettle();
    await tester.pump(const Duration(seconds: 6));
    expect(reads, before);
    hold = true;
    navigator.pop();
    await tester.pumpAndSettle();
    expect(reads, before + 1);
    expect(find.text('正在更新运行状态…'), findsOneWidget);
    expect(find.textContaining('暂时无法确认'), findsNothing);
    expect(find.textContaining('还没有保存的修复'), findsNothing);
    pending.complete(PersistentRepairsView(
        'profile-a', persistentDisplayFixture()..records.clear()));
    await tester.pumpAndSettle();
    expect(find.textContaining('还没有保存的修复'), findsOneWidget);
    expect(find.text('正在更新运行状态…'), findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets('current status is withdrawn on background and failed refresh',
      (tester) async {
    final client = ReadRepairs();
    await tester.pumpWidget(app(client));
    await tester.pumpAndSettle();
    expect(find.textContaining('正在生效'), findsOneWidget);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    await tester.pump();
    expect(find.textContaining('正在生效'), findsNothing);
    expect(find.textContaining('状态待刷新'), findsOneWidget);
    client.next = (_) => Future.error(StateError('read unavailable'));
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpAndSettle();
    expect(find.textContaining('正在生效'), findsNothing);
    expect(find.textContaining('暂时无法确认'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets('late read cannot restore previous profile or old installation',
      (tester) async {
    final old = Completer<PersistentRepairsView>(), client = ReadRepairs();
    client.next = (_) => old.future;
    await tester.pumpWidget(app(client));
    await tester.pump();
    client.next = (profile) => Future.value(PersistentRepairsView(
        profile,
        persistentDisplayFixture(
            profile: profile,
            at: DateTime.now().millisecondsSinceEpoch - 10000)));
    await tester.pumpWidget(app(client, profile: 'profile-b'));
    await tester.pumpAndSettle();
    old.complete(
        PersistentRepairsView('profile-a', persistentDisplayFixture()));
    await tester.pumpAndSettle();
    expect(find.textContaining('正在生效'), findsNothing);
    expect(find.textContaining('状态待刷新'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  for (final scale in [1.0, 2.0]) {
    testWidgets('scope stays readable at Chinese text scale $scale',
        (tester) async {
      await tester.binding.setSurfaceSize(const Size(390, 844));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      await tester.pumpWidget(app(ReadRepairs(), scale: scale));
      await tester.pumpAndSettle();
      await tester.tap(find.byType(ExpansionTile));
      await tester.pumpAndSettle();
      expect(find.text('183.2.172.0/24'), findsOneWidget);
      expect(find.textContaining('同时满足域名'), findsOneWidget);
      expect(tester.takeException(), isNull);
      final dir = Platform.environment['NETPILOT_VISUAL_REVIEW_DIR'];
      if (dir != null) {
        final boundary = tester.renderObject<RenderRepaintBoundary>(
            find.byKey(const Key('repair-image')));
        await tester.runAsync(() async {
          final img = await boundary.toImage();
          final data = await img.toByteData(format: ui.ImageByteFormat.png);
          await Directory(dir).create(recursive: true);
          await File('$dir/persistent-repair-$scale.png')
              .writeAsBytes(data!.buffer.asUint8List());
          img.dispose();
        });
      }
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
}
