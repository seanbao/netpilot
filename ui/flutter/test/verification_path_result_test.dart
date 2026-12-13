import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:fixnum/fixnum.dart';
import 'package:netpilot/activity/verification_path_result.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;

void main() {
  for (final (outcome, reason, expected) in const [
    (
      'failed',
      'certificate_invalid',
      VerificationPathConclusion.identityFailed
    ),
    ('failed', 'transport_failed', VerificationPathConclusion.tlsIncomplete),
    ('unknown', 'timeout', VerificationPathConclusion.tlsTimedOut),
    ('unknown', 'canceled', VerificationPathConclusion.identityUnknown),
    ('failed', '', VerificationPathConclusion.identityUnknown),
    (
      'unknown',
      'certificate_invalid',
      VerificationPathConclusion.identityUnknown
    ),
  ]) {
    test('TLS $outcome / $reason only reports confirmed facts', () {
      final row = _result()
        ..layers.last.outcome = outcome
        ..layers.last.failure = reason;
      final conclusion = VerificationPathConclusion.from(row);
      expect(conclusion, expected);
      expect(conclusion.verified, isFalse);
      expect(conclusion.failed, outcome == 'failed' && reason.isNotEmpty);
      row.contextValid = false;
      expect(VerificationPathConclusion.from(row),
          VerificationPathConclusion.scopeChanged);
    });
  }

  for (final (layer, failure, conclusion) in const [
    ('quic_handshake', 'timeout', VerificationPathConclusion.quicFailed),
    ('adapter', 'udp_unsupported', VerificationPathConclusion.udpUnsupported),
    (
      'quic_handshake',
      'transport_failed',
      VerificationPathConclusion.quicFailed
    ),
    ('http3', 'content_mismatch', VerificationPathConclusion.http3Failed),
  ]) {
    testWidgets('QUIC $failure shows elapsed time and a full error bar',
        (tester) async {
      final row = _result()
        ..ensureTarget().protocol = 'udp'
        ..elapsedMs = Int64(612)
        ..layers.clear();
      if (layer == 'http3') {
        row.negotiatedAlpn = 'h3';
        row.quicHandshakeMs = 23;
        row.layers.addAll([
          _layer('adapter', 'returned_packet_connection'),
          _layer('quic_handshake', 'verified'),
        ]);
      }
      row.layers.add(_layer(layer, 'failed', failure));
      expect(VerificationPathConclusion.from(row), conclusion);
      await tester.pumpWidget(_quicCard(row));
      await tester.pumpAndSettle();
      expect(find.text('This check took 612 ms'), findsOneWidget);
      final bar = find.descendant(
          of: find.byType(VerificationPathResultCard),
          matching: find.byType(FractionallySizedBox));
      final fill = tester.widget<FractionallySizedBox>(bar);
      expect(fill.widthFactor, 1);
      expect(
          tester
              .getSize(
                  find.descendant(of: bar, matching: find.byType(ColoredBox)))
              .height,
          6);
      expect((fill.child as ColoredBox).color,
          Theme.of(tester.element(bar)).colorScheme.error);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('QUIC handshake reports scoped evidence and monospace timing',
      (tester) async {
    final row = _result()
      ..ensureTarget().protocol = 'udp'
      ..negotiatedAlpn = 'h3'
      ..quicHandshakeMs = 23
      ..layers.clear()
      ..layers.add(_layer('adapter', 'returned_packet_connection'))
      ..layers.add(_layer('quic_handshake', 'verified'));
    await tester.pumpWidget(_quicCard(row));
    final timing = tester.widget<Text>(find.text('QUIC handshake took 23 ms'));
    final value = (timing.textSpan as TextSpan).children!.last as TextSpan;
    expect(value.text, '23 ms');
    expect(value.style?.fontFamily, 'monospace');
    expect(
        find.text('Page or download content was not checked.'), findsOneWidget);
  });
  test('a returned connection never becomes a verified access result', () {
    final row = _result()..layers.removeLast();
    expect(VerificationPathConclusion.from(row),
        VerificationPathConclusion.unconfirmed);
    row.layers.add(_layer('tls', 'verified'));
    expect(VerificationPathConclusion.from(row),
        VerificationPathConclusion.identityVerified);
    row.layers.add(_layer('http', 'unknown', 'timeout'));
    expect(VerificationPathConclusion.from(row),
        VerificationPathConclusion.contentUnknown);
  });

  test('partial transfer, complete content and changed scope remain distinct',
      () {
    final row = _result()
      ..bodyBytes = 714
      ..httpStatus = 200
      ..layers.add(_layer('http', 'failed', 'transport_failed'));
    expect(VerificationPathConclusion.from(row),
        VerificationPathConclusion.contentInterrupted);
    row.layers.last.outcome = 'verified';
    row.layers.last.failure = '';
    expect(VerificationPathConclusion.from(row),
        VerificationPathConclusion.contentUnknown,
        reason: 'A passing layer cannot hide an incomplete body');
    row.bodyComplete = true;
    expect(VerificationPathConclusion.from(row),
        VerificationPathConclusion.contentVerified);
    row.contextValid = false;
    expect(VerificationPathConclusion.from(row),
        VerificationPathConclusion.scopeChanged);
  });

  for (final language in AppLanguage.values) {
    testWidgets('missing facts have specific labels ${language.name}',
        (tester) async {
      final incompleteChecks = [
        _result()..layers.removeLast(),
        _result()..layers.last.outcome = 'unknown',
        _result()..layers.add(_layer('http', 'unknown', 'timeout')),
      ];
      await tester.pumpWidget(AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
          home: Builder(builder: (context) {
            return Column(children: [
              for (final check in incompleteChecks)
                Text(VerificationPathConclusion.from(check).label(context)),
            ]);
          }),
        ),
      ));
      final zh = language == AppLanguage.zh;
      expect(
        find.text(zh ? '这次检查未能判断能否访问' : 'This check could not verify access'),
        findsOneWidget,
      );
      expect(
        find.text(zh ? '没有可用的证书检查结果' : 'No usable certificate check result'),
        findsOneWidget,
      );
      expect(
        find.text(zh ? '未能验证完整内容' : 'Could not verify the full content'),
        findsOneWidget,
      );
    });

    for (final scale in [1.0, 1.3, 2.0]) {
      testWidgets(
          'summary and full evidence remain readable ${language.name} $scale',
          (tester) async {
        tester.view.physicalSize = const Size(360, 640);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        final row = _result()
          ..path = 'Long selected path / Tokyo / shared subscription'
          ..bodyBytes = 714
          ..bodySha256 = 'a' * 64
          ..httpStatus = 200
          ..httpContractId = 'public-known-content'
          ..layers.add(_layer('http', 'failed', 'transport_failed'));
        await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: MediaQuery(
              data: MediaQueryData(textScaler: TextScaler.linear(scale)),
              child: Scaffold(
                body: SingleChildScrollView(
                  padding: const EdgeInsets.all(16),
                  child: VerificationPathResultCard(
                    result: row,
                    layerLabel: (name) => name,
                    outcomeLabel: (name) => name,
                    reasonLabel: (name) => name,
                  ),
                ),
              ),
            ),
          ),
        ));
        final zh = language == AppLanguage.zh;
        expect(find.text(zh ? '内容传输中断' : 'Content transfer interrupted'),
            findsOneWidget);
        expect(
            find.textContaining('adapter · returned_connection'), findsNothing);
        final details = find.text(zh ? '检查详情' : 'Check details');
        await tester.ensureVisible(details);
        await tester.tap(details);
        await tester.pumpAndSettle();
        expect(find.textContaining('adapter · returned_connection'),
            findsOneWidget);
        expect(find.textContaining('HTTP 200 · 714 B'), findsOneWidget);
        await tester.ensureVisible(find.textContaining('HTTP 200 · 714 B'));
        expect(tester.takeException(), isNull);
      });
    }
  }
}

Widget _quicCard(pb.RuntimeTargetVerificationResult result) => AppStringsScope(
    language: AppLanguage.en,
    onLanguageChanged: (_) {},
    child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(
          body: SingleChildScrollView(
              child: VerificationPathResultCard(
                  result: result,
                  layerLabel: (name) => name,
                  outcomeLabel: (name) => name,
                  reasonLabel: (name) => name)),
        )));

pb.RuntimeTargetVerificationLayer _layer(String name, String outcome,
        [String failure = '']) =>
    pb.RuntimeTargetVerificationLayer(
        name: name, outcome: outcome, failure: failure);

pb.RuntimeTargetVerificationResult _result() =>
    pb.RuntimeTargetVerificationResult(
      path: 'DIRECT',
      contextValid: true,
      actualChain: ['DIRECT'],
      layers: [
        _layer('adapter', 'returned_connection'),
        _layer('tls', 'verified'),
      ],
    );
