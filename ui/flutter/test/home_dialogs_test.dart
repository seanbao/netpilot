import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/diagnostics/diagnostic_export_policy.dart';
import 'package:netpilot/home/home_dialogs.dart';

void main() {
  testWidgets('diagnostic export dialog returns summary full and cancel',
      (tester) async {
    final choices = <DiagnosticExportEvidenceLevel?>[];

    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) => FilledButton(
            onPressed: () async {
              choices.add(
                await HomeDialogs(context)
                    .chooseDiagnosticExportEvidenceLevel(),
              );
            },
            child: const Text('打开诊断证据选择'),
          ),
        ),
      ),
    );

    await tester.tap(find.text('打开诊断证据选择'));
    await tester.pumpAndSettle();

    expect(find.text('选择诊断证据范围'), findsOneWidget);
    expect(find.text('诊断摘要（推荐）'), findsOneWidget);
    expect(find.text('完整连接证据'), findsOneWidget);
    expect(find.textContaining('自由文本、隧道 opaque token'), findsOneWidget);
    expect(find.textContaining('URL 的路径、查询和片段仍不会导出'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(diagnosticExportSummarySemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(
        diagnosticExportFullEvidenceSemanticsIdentifier,
      ),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(
        diagnosticExportPrivacyCancelSemanticsIdentifier,
      ),
      findsOneWidget,
    );

    await tester.tap(
      find.bySemanticsIdentifier(diagnosticExportSummarySemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    expect(choices, [DiagnosticExportEvidenceLevel.summary]);

    await tester.tap(find.text('打开诊断证据选择'));
    await tester.pumpAndSettle();
    await tester.tap(
      find.bySemanticsIdentifier(
        diagnosticExportFullEvidenceSemanticsIdentifier,
      ),
    );
    await tester.pumpAndSettle();
    expect(
      choices,
      [
        DiagnosticExportEvidenceLevel.summary,
        DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      ],
    );

    await tester.tap(find.text('打开诊断证据选择'));
    await tester.pumpAndSettle();
    await tester.tap(
      find.bySemanticsIdentifier(
        diagnosticExportPrivacyCancelSemanticsIdentifier,
      ),
    );
    await tester.pumpAndSettle();
    expect(
      choices,
      [
        DiagnosticExportEvidenceLevel.summary,
        DiagnosticExportEvidenceLevel.fullConnectionEvidence,
        null,
      ],
    );
  });
}

Widget _wrap(Widget child) {
  return AppStringsScope(
    language: AppLanguage.zh,
    onLanguageChanged: (_) {},
    child: MaterialApp(home: Scaffold(body: Center(child: child))),
  );
}
