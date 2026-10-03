import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/live_connection_telemetry.dart';
import 'package:netpilot/home/throughput_sparkline.dart';

import 'support/product_test_fonts.dart';

void main() {
  setUpAll(loadProductTestFonts);

  test('throughput history retains the last 28 samples in order', () {
    final history = ThroughputHistory();
    expect(history.samples, isEmpty);
    for (var i = 0; i < 40; i++) {
      history.add((upBytesPerSec: i, downBytesPerSec: i * 2));
    }
    final captured = history.samples;
    expect(captured.map((sample) => sample.upBytesPerSec),
        List.generate(ThroughputHistory.capacity, (i) => i + 12));
    expect(() => captured.clear(), throwsUnsupportedError);
    history.clear();
    expect(history.samples, isEmpty);
    expect(captured.last.downBytesPerSec, 78);
  });

  for (final language in AppLanguage.values) {
    for (final scale in [1.2, 1.3]) {
      testWidgets(
          'sparkline samples, semantics and repaint at ${language.name} $scale',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = const Size(360, 640);
        addTearDown(tester.view.reset);
        final graph = find.byType(ThroughputSparkline);
        final paint =
            find.descendant(of: graph, matching: find.byType(CustomPaint));
        final boundary =
            find.descendant(of: graph, matching: find.byType(RepaintBoundary));
        const first = (upBytesPerSec: 1024, downBytesPerSec: 255000);
        const next = (upBytesPerSec: 1250, downBytesPerSec: 1250000);
        Future<void> show(List<LiveThroughputSample> samples) =>
            tester.pumpWidget(AppStringsScope(
              language: language,
              onLanguageChanged: (_) {},
              child: MaterialApp(
                  theme: NetPilotTheme.data(),
                  home: Scaffold(
                    body: MediaQuery(
                        data: MediaQueryData(
                            textScaler: TextScaler.linear(scale)),
                        child: Padding(
                            padding: const EdgeInsets.all(16),
                            child: ThroughputSparkline(samples: samples))),
                  )),
            ));
        await show([]);
        expect(paint, findsNothing);
        expect(tester.getSize(graph), Size.zero);
        await show([first]);
        expect(paint, findsNothing);
        await show([first, next]);
        expect(paint, findsOneWidget);
        expect(boundary, findsOneWidget);
        final zh = language == AppLanguage.zh;
        final summary = tester.getSemantics(
            find.bySemanticsLabel(zh ? '实时速率' : 'Live throughput'));
        expect(
            summary.value,
            zh
                ? '上传 10.0 Kbps，下载 10.0 Mbps'
                : 'Upload 10.0 Kbps, download 10.0 Mbps');
        expect(tester.getSize(paint).height, 24);
        final original = tester.widget<CustomPaint>(paint).painter!;
        await show([first, next]);
        expect(
            tester.widget<CustomPaint>(paint).painter!.shouldRepaint(original),
            isFalse);
        await show([next, first]);
        expect(
            tester.widget<CustomPaint>(paint).painter!.shouldRepaint(original),
            isTrue);
        expect(tester.takeException(), isNull);
      });
    }
  }
}
