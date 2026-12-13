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
    testWidgets(
        'atlas shows actual byte rates and chart height ${language.name}',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final zh = language == AppLanguage.zh;
      final graph = find.byType(ThroughputSparkline);
      final plot =
          find.descendant(of: graph, matching: find.byType(CustomPaint));
      final label = find.bySemanticsLabel(zh ? '实时速率' : 'Live throughput');
      const latest = (upBytesPerSec: 884736, downBytesPerSec: 13421773);
      const idle = (upBytesPerSec: 0, downBytesPerSec: 0);
      Future<void> show(List<LiveThroughputSample> samples,
          {double height = 33, double width = 393}) async {
        tester.view.physicalSize = Size(width, 640);
        await tester.pumpWidget(AppStringsScope(
          language: language,
          onLanguageChanged: (_) {},
          child: MaterialApp(
            theme: NetPilotTheme.data(),
            home: Scaffold(
              body: SizedBox(
                width: width - 72,
                child: ThroughputSparkline(
                  samples: samples,
                  atlas: true,
                  chartHeight: height,
                ),
              ),
            ),
          ),
        ));
        await tester.pumpAndSettle();
      }

      await show([idle]);
      expect(plot, findsNothing);
      expect(label, findsNothing);
      await show([idle, latest]);
      expect(tester.getSize(plot).height, 33);
      expect(tester.getSize(graph).height, lessThanOrEqualTo(85));
      expect(find.text('12.8 MB/s'), findsOneWidget);
      expect(find.text('864 KB/s'), findsOneWidget);
      expect(
          tester.getSemantics(label).value,
          zh
              ? '上传 864 KB/s，下载 12.8 MB/s'
              : 'Upload 864 KB/s, download 12.8 MB/s');
      final first = tester.widget<CustomPaint>(plot).painter!;
      await show([latest, idle], height: 50, width: 320);
      expect(tester.getSize(plot).height, 50);
      expect(tester.widget<CustomPaint>(plot).painter!.shouldRepaint(first),
          isTrue);
      expect(find.text('0 B/s'), findsNWidgets(2));
      expect(tester.takeException(), isNull);
    });
    for (final scale in [1.0, 1.2, 1.3]) {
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

  testWidgets('live digits settle in 120 ms with one current accessible value',
      (tester) async {
    const low = (upBytesPerSec: 125, downBytesPerSec: 250);
    const high = (upBytesPerSec: 250, downBytesPerSec: 500);
    Future<void> show(LiveThroughputSample latest, {bool reduce = false}) =>
        tester.pumpWidget(AppStringsScope(
            language: AppLanguage.en,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                home: Scaffold(
                    body: MediaQuery(
                        data: MediaQueryData(disableAnimations: reduce),
                        child: ThroughputSparkline(samples: [low, latest]))))));
    final switches = find.descendant(
        of: find.byType(ThroughputSparkline),
        matching: find.byType(AnimatedSwitcher));
    final label = find.bySemanticsLabel('Live throughput');
    await show(low);
    await tester.pumpAndSettle();
    expect(tester.hasRunningAnimations, isFalse);
    await show(high);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 60));
    expect(tester.widgetList<AnimatedSwitcher>(switches).map((w) => w.duration),
        everyElement(const Duration(milliseconds: 120)));
    expect(switches, findsNWidgets(2));
    expect(find.text('↑ 1.0 Kbps'), findsOneWidget);
    expect(find.text('↑ 2.0 Kbps'), findsOneWidget);
    expect(label, findsOneWidget);
    expect(
        tester.getSemantics(label).value, 'Upload 2.0 Kbps, download 4.0 Kbps');
    await tester.pump(const Duration(milliseconds: 60));
    await tester.pump(const Duration(microseconds: 1));
    expect(find.text('↑ 1.0 Kbps'), findsNothing);
    expect(tester.binding.hasScheduledFrame, isFalse);
    await show(low, reduce: true);
    expect(switches, findsNothing);
    expect(tester.hasRunningAnimations, isFalse);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    addTearDown(() => tester.binding
        .handleAppLifecycleStateChanged(AppLifecycleState.resumed));
    await show(high);
    expect(switches, findsNothing);
    expect(tester.hasRunningAnimations, isFalse);
    expect(
        tester.getSemantics(label).value, 'Upload 2.0 Kbps, download 4.0 Kbps');
  });
}
