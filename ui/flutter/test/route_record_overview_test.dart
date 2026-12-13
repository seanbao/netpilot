import 'dart:io';
import 'dart:ui' as ui;

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/scoped_target_result_panel.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import "package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart" as wire;
import 'package:netpilot/bridge/scoped_target_transfer_models.dart';

import 'scoped_target_result_test.dart' as samples;
import 'support/enhancement_cache_fixtures.dart';
import 'support/product_test_fonts.dart';

pb.RuntimeEnhancementTargetCacheEntry _closedConnection() {
  final history = samples.transfer(
      known: true, lane: 'tls_hello_race', stage: 'transport_closed')
    ..clearTrial()
    ..state = 'collecting'
    ..current.clearTrial();
  final a = history.adoptions.single;
  a
    ..uploadBytes = Int64(638)
    ..downloadBytes = Int64(1244)
    ..adapterChain.clear()
    ..adapterChain.add('DIRECT');
  a.selection
    ..rankBasis = 'original_rule_preferred'
    ..selectedCandidateIdentity = samples.alternate;
  return samples.entry(value: history)
    ..source.originalAdapter = '日常代理'
    ..lastTlsHelloRace = wire.RuntimeEnhancementTLSHelloRace(
        primaryCandidateIdentity: samples.baseline,
        secondaryCandidateIdentity: samples.alternate,
        winnerCandidateIdentity: samples.alternate,
        winnerAttemptId: a.attemptId,
        clientHelloToServerHelloUs: Int64(13600),
        observedAtUnixMs: Int64(cacheNow + 17000));
}

const _captureKey = Key('record');
Future<void> _capture(WidgetTester tester, String label) async {
  final dir = Platform.environment['NETPILOT_VISUAL_REVIEW_DIR'];
  if (dir == null) return;
  final layer =
      tester.renderObject<RenderRepaintBoundary>(find.byKey(_captureKey));
  await tester.runAsync(() async {
    final image = await layer.toImage(pixelRatio: 2);
    try {
      final data = await image.toByteData(format: ui.ImageByteFormat.png);
      await Directory(dir).create(recursive: true);
      await File('$dir/$label.png').writeAsBytes(data!.buffer.asUint8List());
    } finally {
      image.dispose();
    }
  });
}

void main() {
  setUpAll(loadProductTestFonts);
  for (final (width, scale) in [
    (320, 1.35),
    (360, 1.0),
    (393, 1.0),
    (740, 1.0),
    (1070, 1.0)
  ]) {
    for (final language in [AppLanguage.zh, AppLanguage.en]) {
      testWidgets(
          'Closed TLS connection shows its own measurements at $width $language',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = Size(width.toDouble(), 740);
        addTearDown(tester.view.reset);
        final value = _closedConnection();
        final zh = language == AppLanguage.zh;
        if (!zh) value.source.originalAdapter = 'Daily proxy';
        final copy = value.deepCopy();
        await tester.pumpWidget(AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                theme: NetPilotTheme.data(),
                home: Scaffold(
                    body: MediaQuery(
                        data: MediaQueryData(
                            textScaler: TextScaler.linear(scale)),
                        child: SingleChildScrollView(
                            padding: const EdgeInsets.symmetric(horizontal: 28),
                            child: RepaintBoundary(
                                key: _captureKey,
                                child: ColoredBox(
                                    color: Colors.white,
                                    child: ScopedTargetResultPanel(
                                        record: ScopedTargetTransferRecordView(
                                            value),
                                        readUnixMs: cacheNow + 22000,
                                        nowUnixMs: cacheNow + 22000,
                                        summarizeConfirmedOutcome:
                                            true)))))))));
        await tester.pumpAndSettle();
        for (final label in [
          zh ? '实际出口' : 'Actual route',
          zh ? '直连' : 'Direct',
          value.source.originalAdapter,
          '13.6 ms',
          '1.2 KB',
          '638 B'
        ]) {
          expect(find.text(label), findsOneWidget);
        }
        expect(find.textContaining(zh ? '连接已结束' : 'Connection ended'),
            findsOneWidget);
        expect(
            find.textContaining(zh ? '访问结果待确认' : 'Access result unconfirmed'),
            findsOneWidget);
        expect(find.textContaining(zh ? '授权' : 'Permission'), findsNothing);
        expect(
            find.textContaining(zh ? '保留至' : 'Retained until'), findsNothing);
        expect(tester.takeException(), isNull);
        await _capture(tester, 'overview-$width-${language.name}');
        await samples.openDetails(tester, 'scoped-transfer-details:');
        expect(find.textContaining('638 / 1244'), findsOneWidget);
        expect(find.textContaining(zh ? '最近读取时的授权' : 'Permission at last read'),
            findsOneWidget);
        final attempt = value.transfer.adoptions.single;
        final panel = find
            .byKey(ValueKey('scoped-segment:${value.id}:${attempt.attemptId}'));
        expect(panel, findsOneWidget);
        final source = find.byKey(ValueKey('scoped-check-source:${value.id}'));
        final permission =
            find.byKey(ValueKey('scoped-check-permission:${value.id}'));
        expect(
            find.descendant(
                of: source, matching: find.textContaining(zh ? '有效' : 'Valid')),
            findsOneWidget);
        expect(
            find.descendant(
                of: permission,
                matching: find.textContaining(zh ? '有效' : 'Valid')),
            findsOneWidget);
        if (width >= 740) {
          expect(tester.getRect(source).center.dy,
              tester.getRect(permission).center.dy);
        }
        for (final metric in [
          zh ? '观察出口链: 直连' : 'connection chain: Direct',
          zh ? '排序依据: 优先保留原规则' : 'Rank basis: Original rule preference',
          zh ? '尝试方式: TLS 握手竞速' : 'Attempt method: TLS handshake race',
          '638 / 1244',
        ]) {
          expect(
              find.descendant(of: panel, matching: find.textContaining(metric)),
              findsOneWidget);
        }
        await _capture(tester, 'segments-$width-${language.name}');
        await samples.openTechnical(tester);
        expect(find.textContaining(value.lastTlsHelloRace.winnerAttemptId),
            findsWidgets);
        expect(value, copy);
        expect(tester.takeException(), isNull);
      });
    }
  }

  for (final language in AppLanguage.values) {
    testWidgets(
        'A source of unknown validity is separate from an invalid permission $language',
        (tester) async {
      final value = _closedConnection();
      value.transfer.current
        ..clearSourceCurrent()
        ..permissionCurrent = false;
      final zh = language == AppLanguage.zh;
      await samples.render(tester, value,
          language: language, summarizeConfirmedOutcome: true);
      await samples.openDetails(tester, 'scoped-transfer-details:');
      for (final (id, status) in [
        ('source', zh ? '未确认' : 'Unconfirmed'),
        ('permission', zh ? '无效' : 'Not valid'),
      ]) {
        final tile = find.byKey(ValueKey('scoped-check-$id:${value.id}'));
        expect(find.descendant(of: tile, matching: find.textContaining(status)),
            findsOneWidget);
        expect(
            find.descendant(
                of: tile,
                matching: find.byIcon(Icons.check_circle_outline_rounded)),
            findsNothing);
      }
    });
  }
  for (final delta in [0, 1]) {
    testWidgets(
        'A second attempt cannot inherit the TLS winner, bytes or time, delay $delta',
        (tester) async {
      final value = _closedConnection();
      final failure = value.transfer.adoptions.single.deepCopy()
        ..attemptId = 'other-socket'
        ..observedAtUnixMs = Int64(cacheNow + 21000 + delta)
        ..stage = 'adapter_error'
        ..clearDownloadBytes()
        ..clearUploadBytes()
        ..adapterChain.clear();
      value.transfer.adoptions.add(failure);
      await samples.render(tester, value, summarizeConfirmedOutcome: true);
      for (final stale in [
        '13.6 ms',
        'Direct',
        '1.2 KB',
        '638 B',
        'Actual route'
      ]) {
        expect(find.text(stale), findsNothing);
      }
      expect(
          find.textContaining(
              delta == 0 ? 'Several attempts share' : 'Could not connect'),
          findsOneWidget);
      await samples.openDetails(tester, 'scoped-transfer-details:');
      expect(find.textContaining('638 / 1244'), findsOneWidget);
      expect(find.textContaining('13.6 ms'), findsOneWidget);
      final failed =
          find.byKey(ValueKey('scoped-segment:${value.id}:other-socket'));
      final measured =
          find.byKey(ValueKey('scoped-segment:${value.id}:actual-socket-1'));
      expect(
          find.descendant(
              of: failed, matching: find.textContaining('connection chain')),
          findsNothing);
      expect(
          find.descendant(
              of: measured,
              matching: find.textContaining('connection chain: Direct')),
          findsOneWidget);
      if (delta > 0) {
        expect(tester.getTopLeft(failed).dy,
            lessThan(tester.getTopLeft(measured).dy));
      }
    });
  }
  testWidgets('TLS winner with no two-way transfer is only a handshake result',
      (tester) async {
    final value = _closedConnection()
      ..transfer.adoptions.single.clearDownloadBytes();
    await samples.render(tester, value, summarizeConfirmedOutcome: true);
    expect(find.text('Handshake winner'), findsOneWidget);
    expect(find.text('Actual route'), findsNothing);
    expect(find.text('13.6 ms'), findsOneWidget);
    expect(find.text('0 B'), findsOneWidget);
    expect(find.textContaining('failed'), findsNothing);
  });
}
