import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_evidence_presentation.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';

import 'support/product_test_fonts.dart';

void main() {
  test('copyable endpoints preserve IPv6 brackets only with a port', () {
    String endpoint(String host, int port) => targetEndpoint(TargetIdentityView(
        value: host,
        port: port,
        kind: 'ipv6',
        protocol: 'tcp',
        family: 'ipv6'));
    expect(endpoint('2001:db8::1', 8443), '[2001:db8::1]:8443');
    expect(endpoint('2001:db8::1', 0), '2001:db8::1');
  });
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadProductTestFonts);
  testWidgets('domain marks are local decorative initials shared across views',
      (tester) async {
    await tester.pumpWidget(const MaterialApp(
      home: Scaffold(
        body: Row(children: [
          TargetDomainMark(host: 'www.example.test'),
          TargetDomainMark(host: 'example.test', size: 23),
          TargetDomainMark(host: '测试.example'),
        ]),
      ),
    ));
    final marks = tester.widgetList<Text>(find.text('E')).toList();
    expect(marks, hasLength(2));
    expect(marks.first.style?.color, marks.last.style?.color);
    expect(marks.last.style?.fontSize, 23);
    expect(find.text('测'), findsOneWidget);
    expect(find.bySemanticsLabel('E'), findsNothing);
  });
  for (final language in AppLanguage.values) {
    for (final width in [240.0, 328.0]) {
      for (final scale in [1.0, 2.0]) {
        testWidgets(
            'complete endpoint and unbroken port $language $width $scale',
            (tester) async {
          final semantics = tester.ensureSemantics();
          try {
            for (final target in [
              const TargetIdentityView(
                  kind: 'ipv4',
                  value: '114.132.160.169',
                  port: 8080,
                  protocol: 'tcp',
                  family: 'ipv4'),
              const TargetIdentityView(
                  kind: 'ipv6',
                  value: '2001:db8:1234:5678::1234',
                  port: 65535,
                  protocol: 'udp',
                  family: 'ipv6'),
            ]) {
              await tester.pumpWidget(AppStringsScope(
                  language: language,
                  onLanguageChanged: (_) {},
                  child: MaterialApp(
                      theme: NetPilotTheme.data(),
                      home: Scaffold(
                          body: Center(
                              child: SizedBox(
                                  width: width,
                                  child: MediaQuery(
                                      data: MediaQueryData(
                                          textScaler: TextScaler.linear(scale)),
                                      child:
                                          TargetAddress(target: target))))))));
              await tester.pumpAndSettle();
              final label = language == AppLanguage.zh
                  ? '端口 ${target.port}'
                  : 'Port ${target.port}';
              final port = find.text(label);
              final bounds = tester.getRect(find.byType(TargetAddress));
              final portBounds = tester.getRect(port);
              expect(portBounds.left, greaterThanOrEqualTo(bounds.left));
              expect(portBounds.right, lessThanOrEqualTo(bounds.right));
              final paragraph = tester.renderObject<RenderParagraph>(port);
              final lines = paragraph.getBoxesForSelection(
                  TextSelection(baseOffset: 0, extentOffset: label.length));
              expect(lines.map((box) => box.top).toSet(), hasLength(1));
              expect(
                  find.bySemanticsLabel(
                      '${targetEndpoint(target)} · ${target.protocol.toUpperCase()} · ${target.family == 'ipv4' ? 'IPv4' : 'IPv6'}'),
                  findsOneWidget);
              expect(tester.takeException(), isNull);
            }
          } finally {
            semantics.dispose();
          }
        });
      }
    }
  }
}
