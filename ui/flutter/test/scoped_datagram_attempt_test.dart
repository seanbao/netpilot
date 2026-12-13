import 'dart:io';
import 'dart:convert';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/scoped_target_result_panel.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:netpilot/bridge/scoped_target_transfer_models.dart';

import 'support/enhancement_cache_fixtures.dart';

// Controlled detached read data, not Native/source authenticity proof.
pb.RuntimeEnhancementTargetCacheEntry datagramEntry() {
  final value = cacheEntry();
  value.target.protocol = 'udp';
  value.paths.single.level = 'bidirectional';
  value.datagramAttemptLimit = 16;
  value.datagramAttempts.add(pb.RuntimeEnhancementDatagramAttempt(
      identityKind: 'scoped_branch',
      stage: 'matched_bidirectional',
      attemptId: 'original-attempt',
      candidateIdentity: value.paths.single.candidateIdentity,
      peerIp: '198.51.100.10',
      peerPort: value.target.port,
      sentBytes: Int64(-1),
      receivedBytes: Int64(-1),
      firstReplyElapsedMs: 19,
      quicInitialState: 'quic_v2_initial',
      startedAtUnixMs: Int64(cacheNow - 1000),
      observedAtUnixMs: Int64(cacheNow - 1),
      validUntilUnixMs: Int64(cacheNow + 30000),
      adapterChain: ['DIRECT']));
  return value;
}

void main() {
  final fixture = jsonDecode(File(
          '../../contracts/netpilot/v1/testdata/read_runtime_enhancement_target_cache/protocol-evidence.response.json')
      .readAsStringSync());
  final wavePage = (pb.ResponseEnvelope()..mergeFromProto3Json(fixture))
      .execute
      .readRuntimeEnhancementTargetCache;
  test(
      'combined passive UDP evidence and live TLS race retain distinct protocols',
      () {
    final tcp = wavePage.entries[0].deepCopy(),
        udp = wavePage.entries[1].deepCopy();
    validateScopedTLSHelloRace(tcp, wavePage.snapshotUnixMs);
    expect(
        validateScopedDatagramAttempts(udp,
            snapshotUnixMs: wavePage.snapshotUnixMs.toInt()),
        hasLength(1));
    final record = ScopedTargetTransferRecordView(udp);
    udp.transfer.paths[0].sampleCount = 2;
    expect(record.transfer!.paths[0].sampleCount, 1);
    udp.lastTlsHelloRace = tcp.lastTlsHelloRace.deepCopy();
    expect(() => validateScopedTLSHelloRace(udp, wavePage.snapshotUnixMs),
        throwsA(isA<NetPilotControlV1Exception>()));
    tcp.lastTlsHelloRace.winnerCandidateIdentity = 'other';
    expect(() => validateScopedTLSHelloRace(tcp, wavePage.snapshotUnixMs),
        throwsA(isA<NetPilotControlV1Exception>()));
    udp.clearLastTlsHelloRace();
    udp.transfer
      ..state = 'preference_retired'
      ..paths.clear()
      ..withdrawal = pb.RuntimeEnhancementTargetTransferWithdrawal(
          reasonCode: 'udp_upload_dominant',
          attemptId: 'native-association',
          observedAtUnixMs: wavePage.snapshotUnixMs);
    validateScopedTransfer(udp.transfer, protocol: 'udp');
    expect(() => validateScopedTransfer(udp.transfer, protocol: 'tcp'),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  for (final language in AppLanguage.values) {
    testWidgets('renders TCP race and passive UDP bounds ${language.name}',
        (tester) async {
      for (final row in wavePage.entries) {
        await tester.pumpWidget(AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                home: Scaffold(
                    body: SingleChildScrollView(
                        child: ScopedTargetResultPanel(
                            record: ScopedTargetTransferRecordView(row),
                            readUnixMs: wavePage.snapshotUnixMs.toInt(),
                            nowUnixMs: wavePage.snapshotUnixMs.toInt()))))));
        if (row.target.protocol == 'tcp') {
          final zh = language == AppLanguage.zh;
          final race = row.lastTlsHelloRace;
          expect(find.byKey(ValueKey('scoped-tls-hello-race:${row.id}')),
              findsOneWidget);
          expect(
              find.text(zh
                  ? '最近一次 TLS 握手竞速 · ServerHello 耗时 1.6 ms'
                  : 'Latest TLS handshake race · ServerHello 1.6 ms'),
              findsOneWidget);
          final observed =
              DateTime.fromMillisecondsSinceEpoch(race.observedAtUnixMs.toInt())
                  .toLocal()
                  .toString()
                  .split('.')
                  .first;
          expect(
              find.text('${zh ? '握手观察时间' : 'Handshake observed'} · $observed'),
              findsOneWidget);
          final details =
              find.byKey(ValueKey('scoped-technical-details:${row.id}'));
          final identifiers = [
            '${zh ? 'TLS 首选候选' : 'TLS primary candidate'} · ${race.primaryCandidateIdentity}',
            '${zh ? 'TLS 备用候选' : 'TLS secondary candidate'} · ${race.secondaryCandidateIdentity}',
            '${zh ? '先返回 ServerHello 的路径' : 'First ServerHello'} · ${race.winnerCandidateIdentity} · 1555 µs',
            '${zh ? '胜出尝试标识' : 'Winning attempt ID'} · ${race.winnerAttemptId}',
          ];
          for (final id in [
            race.primaryCandidateIdentity,
            race.secondaryCandidateIdentity,
            race.winnerAttemptId
          ]) {
            expect(find.textContaining(id), findsNothing);
          }
          await tester.ensureVisible(details);
          await tester.tap(details);
          await tester.pumpAndSettle();
          for (final line in identifiers) {
            expect(find.descendant(of: details, matching: find.text(line)),
                findsOneWidget);
          }
        } else {
          expect(
              find.textContaining(language == AppLanguage.en
                  ? 'independent UDP associations'
                  : '独立 UDP 关联'),
              findsWidgets);
        }
        expect(tester.takeException(), isNull);
      }
    });
  }
  final actualFolder =
      Platform.environment['NETPILOT_SCOPED_DATAGRAM_RECEIPT_DIR'];
  if (actualFolder != null) {
    for (final family in ['udp4', 'udp6']) {
      test('actual original $family whole wire crosses the strict reader',
          () async {
        final q = pb.RequestEnvelope.fromBuffer(
            File('$actualFolder/$family.request.pb').readAsBytesSync());
        final r = pb.ResponseEnvelope.fromBuffer(
            File('$actualFolder/$family.response.pb').readAsBytesSync());
        expect(q.schemaFingerprint, netPilotSchemaFingerprint);
        expect(r.schemaFingerprint, netPilotSchemaFingerprint);
        expect(r.requestId, q.requestId);
        expect(r.hasError(), false);
        final original = q.execute.readRuntimeEnhancementTargetCache.first;
        var calls = 0;
        final client = ControlV1EnhancementTargetCacheClient(
            (operation, command, result,
                {mutation = false,
                timeout,
                resumeHandle,
                profileContentLease,
                validateMutationResult}) async {
          calls++;
          expect(command, q.execute);
          expect(mutation, false);
          return r.execute.deepCopy();
        },
            prepareHandle: (_, __) =>
                throw StateError('Frozen UDP read cannot create permission'),
            nowMs: () => r.completedUnixMs.toInt());
        final page = await client.read(original.profileId,
            target: enhancementCacheTargetView(original.target),
            limit: original.pageSize);
        expect(calls, 1);
        final actual = page.facts.entries.single;
        final receipt = validateScopedDatagramAttempts(actual,
                snapshotUnixMs: page.facts.snapshotUnixMs.toInt())
            .single
            .facts;
        expect(receipt.peerIp,
            family == 'udp4' ? '198.51.100.10' : '2001:db8::10');
        expect(receipt.peerPort, 80);
        expect(receipt.sentBytes.toStringUnsigned(), '36');
        expect(receipt.receivedBytes.toStringUnsigned(), '38');
        expect(actual.hasTransfer(), false);
      });
    }
  }
  test('matched UDP read is frozen and retains unsigned maximum/original time',
      () {
    final entry = datagramEntry();
    final view =
        validateScopedDatagramAttempts(entry, snapshotUnixMs: cacheNow).single;
    expect(view.facts.sentBytes.toStringUnsigned(), '18446744073709551615');
    expect(view.facts.receivedBytes.toStringUnsigned(), '18446744073709551615');
    expect(view.facts.validUntilUnixMs, Int64(cacheNow + 30000));
    expect(view.firstReplyElapsedMs, 19);
    expect(view.quicInitialState, 'quic_v2_initial');
    expect(view.quicInitialFallbackUsed, isFalse);
    expect(view.quicInitialAttemptCount, 0);
    entry.datagramAttempts.single.adapterChain[0] = 'changed';
    expect(view.facts.adapterChain, ['DIRECT']);
    expect(() => view.facts.peerPort = 80, throwsUnsupportedError);
  });
  test('QUIC fallback fields cross protobuf and stay frozen', () {
    final entry = datagramEntry();
    entry.datagramAttempts.single
      ..quicInitialFallbackUsed = true
      ..quicInitialAttemptCount = 2;
    final decoded =
        pb.RuntimeEnhancementTargetCacheEntry.fromBuffer(entry.writeToBuffer());
    final view =
        validateScopedDatagramAttempts(decoded, snapshotUnixMs: cacheNow)
            .single;
    decoded.datagramAttempts.single.clearQuicInitialFallbackUsed();
    expect(view.quicInitialFallbackUsed, isTrue);
    expect(view.quicInitialAttemptCount, 2);
    expect(view.matchedReply, isTrue);
  });
  test('an Initial timeout requires QUIC and a zero-reply dial history', () {
    final entry = datagramEntry()..paths.single.level = 'dial';
    final timedOut = entry.datagramAttempts.single
      ..stage = 'quic_initial_timeout'
      ..clearReceivedBytes()
      ..clearFirstReplyElapsedMs()
      ..quicInitialAttemptCount = 1;
    final view =
        validateScopedDatagramAttempts(entry, snapshotUnixMs: cacheNow).single;
    expect(view.quicInitialTimedOut, isTrue);
    expect(view.matchedReply, isFalse);
    expect(view.quicInitialFallbackUsed, isFalse);
    timedOut.quicInitialState = 'non_quic';
    expect(
        () => validateScopedDatagramAttempts(entry, snapshotUnixMs: cacheNow),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  final corruptions =
      <String, void Function(pb.RuntimeEnhancementTargetCacheEntry)>{
    'private peer': (v) => v.datagramAttempts.single.peerIp = '127.0.0.1',
    'zone': (v) => v.datagramAttempts.single.peerIp = '2001:db8::10%eth0',
    'hostname': (v) => v.datagramAttempts.single.peerIp = 'peer.example',
    'wrong port': (v) => v.datagramAttempts.single.peerPort = 0,
    'unknown candidate': (v) =>
        v.datagramAttempts.single.candidateIdentity = 'other',
    'wrong stage': (v) =>
        v.datagramAttempts.single.stage = 'application_success',
    'zero bytes': (v) => v.datagramAttempts.single.receivedBytes = Int64.ZERO,
    'unsupported QUIC state': (v) =>
        v.datagramAttempts.single.quicInitialState = 'quic_guess',
    'out-of-range first reply': (v) =>
        v.datagramAttempts.single.firstReplyElapsedMs = 120001,
    'unbounded QUIC attempt count': (v) =>
        v.datagramAttempts.single.quicInitialAttemptCount = 4,
    'fallback without a second attempt': (v) => v.datagramAttempts.single
      ..quicInitialFallbackUsed = true
      ..quicInitialAttemptCount = 1,
    'fallback without QUIC': (v) => v.datagramAttempts.single
      ..quicInitialFallbackUsed = true
      ..quicInitialAttemptCount = 2
      ..quicInitialState = 'non_quic',
    'future observation': (v) =>
        v.datagramAttempts.single.observedAtUnixMs = Int64(cacheNow + 1),
    'expired': (v) =>
        v.datagramAttempts.single.validUntilUnixMs = Int64(cacheNow),
    'duplicate': (v) =>
        v.datagramAttempts.add(v.datagramAttempts.single.deepCopy()),
    'TCP': (v) => v.target.protocol = 'tcp',
    'malformed transfer': (v) =>
        v.transfer = pb.RuntimeEnhancementTargetTransferEvidence(),
    'zero limit': (v) => v.datagramAttemptLimit = 0,
    'wrong family': (v) => v.target.family = 'ipv6',
    'mixed generation': (v) =>
        v.paths.add(v.paths.single.deepCopy()..path.graphGeneration = Int64(2)),
  };
  for (final corruption in corruptions.entries) {
    test('reject ${corruption.key} without granting another capability', () {
      final entry = datagramEntry();
      corruption.value(entry);
      expect(
          () => validateScopedDatagramAttempts(entry, snapshotUnixMs: cacheNow),
          throwsA(isA<NetPilotControlV1Exception>()));
    });
  }
  test('filtered truncated UDP coverage remains explicit; TCP cannot borrow it',
      () {
    final entry = datagramEntry()..datagramAttempts.clear();
    entry.datagramAttemptsTruncated = true;
    expect(validateScopedDatagramAttempts(entry, snapshotUnixMs: cacheNow),
        isEmpty);
    entry.target.protocol = 'tcp';
    expect(
        () => validateScopedDatagramAttempts(entry, snapshotUnixMs: cacheNow),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  test('adapter setup failure can only project an empty dial diagnostic', () {
    final entry = datagramEntry()..paths.single.level = 'dial';
    final attempt = entry.datagramAttempts.single
      ..stage = 'adapter_error'
      ..clearPeerIp()
      ..clearPeerPort()
      ..clearSentBytes()
      ..clearReceivedBytes()
      ..clearFirstReplyElapsedMs()
      ..clearQuicInitialState()
      ..adapterChain.clear();
    final failure =
        validateScopedDatagramAttempts(entry, snapshotUnixMs: cacheNow).single;
    expect(failure.setupFailed, isTrue);
    attempt.firstReplyElapsedMs = 1;
    expect(
        () => validateScopedDatagramAttempts(entry, snapshotUnixMs: cacheNow),
        throwsA(isA<NetPilotControlV1Exception>()));
  });
  test('numeric peer shapes agree with Core without broadening route policy',
      () {
    for (final peer in ['0.1.1.1', '240.1.1.1', '198.51.100.10']) {
      final entry = datagramEntry();
      entry.datagramAttempts.single.peerIp = peer;
      expect(validateScopedDatagramAttempts(entry, snapshotUnixMs: cacheNow),
          hasLength(1));
    }
    for (final peer in [
      '0.0.0.0',
      '255.255.255.255',
      '224.0.0.1',
      '169.254.1.1'
    ]) {
      final entry = datagramEntry();
      entry.datagramAttempts.single.peerIp = peer;
      expect(
          () => validateScopedDatagramAttempts(entry, snapshotUnixMs: cacheNow),
          throwsA(isA<NetPilotControlV1Exception>()));
    }
  });
  for (final language in AppLanguage.values) {
    testWidgets('UDP setup failure does not invent a proxy ${language.name}',
        (tester) async {
      final zh = language == AppLanguage.zh;
      final entry = datagramEntry()
        ..source.originalAdapter = 'DIRECT'
        ..paths.single.level = 'dial'
        ..paths.single.path.type = 'direct';
      entry.datagramAttempts.single
        ..stage = 'adapter_error'
        ..clearPeerIp()
        ..clearPeerPort()
        ..clearSentBytes()
        ..clearReceivedBytes()
        ..clearFirstReplyElapsedMs()
        ..clearQuicInitialState()
        ..adapterChain.clear();
      await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: SingleChildScrollView(
                      child: ScopedTargetResultPanel(
                          record: ScopedTargetTransferRecordView(entry),
                          readUnixMs: cacheNow,
                          nowUnixMs: cacheNow))))));
      expect(
          find.text(zh ? '原配置出口: 直连' : 'Original configuration egress: Direct'),
          findsOneWidget);
      await tester.tap(find.text(zh ? '技术细节' : 'Technical details'));
      await tester.pumpAndSettle();
      expect(find.text(zh ? 'UDP 通道建立失败' : 'UDP channel setup failed'),
          findsNWidgets(2));
      expect(find.textContaining(zh ? '代理通道建立失败' : 'proxy setup failed'),
          findsNothing);
    });

    testWidgets(
        'technical UDP details preserve application unknown ${language.name}',
        (tester) async {
      final entry = datagramEntry()..datagramAttemptsTruncated = true;
      entry.datagramAttempts.single.peerIp = '2001:db8::1';
      await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: SingleChildScrollView(
                      child: ScopedTargetResultPanel(
                          record: ScopedTargetTransferRecordView(entry),
                          readUnixMs: cacheNow,
                          nowUnixMs: cacheNow))))));
      await tester.tap(
          find.text(language == AppLanguage.zh ? '技术细节' : 'Technical details'));
      await tester.pumpAndSettle();
      expect(find.byKey(ValueKey('scoped-datagram-attempts:${entry.id}')),
          findsOneWidget);
      expect(find.textContaining('18446744073709551615'), findsOneWidget);
      expect(find.text('QUIC v2'), findsOneWidget);
      expect(find.text(language == AppLanguage.zh ? '直连' : 'Direct'),
          findsOneWidget);
      expect(find.text('[2001:db8::1]:${entry.target.port}'), findsOneWidget);
      expect(
          find.text(
              language == AppLanguage.zh ? '首包回应 19 ms' : 'First reply 19 ms'),
          findsOneWidget);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '不是 RTT、TLS、HTTP 或应用任务成功'
              : 'not RTT, TLS, HTTP or application-task success'),
          findsOneWidget);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '不是完整访问历史'
              : 'not the complete access history'),
          findsOneWidget);
      expect(find.textContaining('QUIC initial fallback'), findsNothing);
      expect(tester.takeException(), isNull);
    });
    testWidgets('fallback pill and timeout history appear in ${language.name}',
        (tester) async {
      final entry = datagramEntry();
      final winner = entry.datagramAttempts.single
        ..quicInitialFallbackUsed = true
        ..quicInitialAttemptCount = 2;
      entry.paths.add(entry.paths.single.deepCopy()
        ..candidateIdentity = 'blackholed-candidate'
        ..level = 'dial'
        ..path.name = 'blackholed-path');
      entry.datagramAttempts.insert(
          0,
          winner.deepCopy()
            ..attemptId = 'blackholed-initial'
            ..candidateIdentity = 'blackholed-candidate'
            ..stage = 'quic_initial_timeout'
            ..clearReceivedBytes()
            ..clearFirstReplyElapsedMs()
            ..quicInitialFallbackUsed = false
            ..quicInitialAttemptCount = 1);
      final zh = language == AppLanguage.zh;
      await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              home: Scaffold(
                  body: SingleChildScrollView(
                      child: ScopedTargetResultPanel(
                          record: ScopedTargetTransferRecordView(entry),
                          readUnixMs: cacheNow,
                          nowUnixMs: cacheNow))))));
      await tester.tap(find.text(zh ? '技术细节' : 'Technical details'));
      await tester.pumpAndSettle();
      expect(
          find.text(
              zh ? 'QUIC 初包回退 · 尝试 2 路' : 'QUIC initial fallback · 2 paths'),
          findsOneWidget);
      expect(find.text('QUIC v2'), findsNWidgets(2));
      expect(
          find.text(zh ? '首包回应 19 ms' : 'First reply 19 ms'), findsOneWidget);
      expect(
          find.text(zh ? '初包回应超时' : 'Initial reply timed out'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
}
