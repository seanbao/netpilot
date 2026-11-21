import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/design/experience_components.dart';

Widget _probe(VoidCallback read) =>
    AfterRouteTransition(onReady: read, child: const SizedBox());

void main() {
  testWidgets(
      'reads once after the push, immediately with reduced motion, and by the fallback deadline',
      (tester) async {
    var reads = 0;
    final navigator = GlobalKey<NavigatorState>();
    await tester.pumpWidget(
        MaterialApp(navigatorKey: navigator, home: const SizedBox()));
    Future<void> push(int duration, {bool reduced = false}) async {
      navigator.currentState!.push<void>(PageRouteBuilder(
        transitionDuration: Duration(milliseconds: duration),
        pageBuilder: (context, _, __) => MediaQuery(
          data: MediaQuery.of(context).copyWith(disableAnimations: reduced),
          child: _probe(() => reads++),
        ),
      ));
      await tester.pump();
    }

    await push(220);
    expect(reads, 0);
    await tester.pump(const Duration(milliseconds: 219));
    expect(reads, 0);
    await tester.pump(const Duration(milliseconds: 2));
    expect(reads, 1);
    await tester.pump(const Duration(milliseconds: 350));
    expect(reads, 1);

    await push(800, reduced: true);
    expect(reads, 2);
    await tester.pumpAndSettle();
    await push(800);
    await tester.pump(const Duration(milliseconds: 349));
    expect(reads, 2);
    await tester.pump(const Duration(milliseconds: 1));
    expect(reads, 3);
    await tester.pumpAndSettle();
    expect(reads, 3);

    await push(800);
    await tester.pump(const Duration(milliseconds: 80));
    navigator.currentState!.pop();
    await tester.pumpAndSettle();
    await tester.pump(const Duration(milliseconds: 350));
    expect(reads, 3);
  });

  testWidgets(
      'absent and completed routes run in the first post-frame callback',
      (tester) async {
    var reads = 0;
    await tester.pumpWidget(
        MediaQuery(data: const MediaQueryData(), child: _probe(() => reads++)));
    expect(reads, 1);
    await tester.pumpWidget(MaterialApp(home: _probe(() => reads++)));
    expect(reads, 2);
  });
}
