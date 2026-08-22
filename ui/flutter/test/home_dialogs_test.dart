import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/diagnostic_export_policy.dart';
import 'package:netpilot/home/home_dialogs.dart';
import 'package:netpilot/profile/profile_save_impact.dart';

void main() {
  testWidgets('retained session Stop confirmation does not claim corruption',
      (tester) async {
    bool? decision;
    await tester.pumpWidget(_wrap(Builder(
      builder: (context) => FilledButton(
        onPressed: () async {
          decision = await HomeDialogs(context).confirmStopTunnelRecovery();
        },
        child: const Text('处理待清理会话'),
      ),
    )));
    await tester.tap(find.text('处理待清理会话'));
    await tester.pumpAndSettle();
    expect(find.text('停止并恢复'), findsNWidgets(2));
    expect(find.textContaining('不会自动重新连接'), findsOneWidget);
    expect(find.textContaining('已损坏'), findsNothing);
    await tester.tap(find.widgetWithText(FilledButton, '停止并恢复'));
    await tester.pumpAndSettle();
    expect(decision, isTrue);
  });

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
    expect(find.textContaining('自由文本、VPN 会话内部标识'), findsOneWidget);
    expect(find.textContaining('opaque token'), findsNothing);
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

  testWidgets('profile save impact returns the exact Core reconcile decision', (
    tester,
  ) async {
    ProfileSaveReviewDecision? decision;
    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) => FilledButton(
            onPressed: () async {
              decision = await HomeDialogs(context).reviewProfileSaveImpact(
                preview: _profilePreview(),
                currentPolicy: _routingPolicy(),
                tunnelStatus: TunnelStatusView.stopped(),
              );
            },
            child: const Text('检查保存影响'),
          ),
        ),
      ),
    );

    await tester.tap(find.text('检查保存影响'));
    await tester.pumpAndSettle();

    expect(
      find.bySemanticsIdentifier(profileSaveImpactSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('保存前影响确认'), findsOneWidget);
    expect(find.textContaining('当前草稿的实际配置检查'), findsOneWidget);
    expect(find.textContaining('按新配置重新计算当前策略'), findsOneWidget);
    expect(find.textContaining('不需要更新运行中的配置'), findsOneWidget);
    expect(find.textContaining('不会回写你最初选择的 YAML'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(profileSaveImpactConfirmSemanticsIdentifier),
      findsOneWidget,
    );

    await tester.tap(
      find.bySemanticsIdentifier(profileSaveImpactConfirmSemanticsIdentifier),
    );
    await tester.pumpAndSettle();

    expect(
      decision?.routingPolicyReconcile?.kind,
      RoutingPolicyReconcileDecisionKind.acceptBuiltInResolution,
    );
    expect(
      decision?.routingPolicyReconcile?.expectedProfileContentSha256,
      _newContentHash,
    );
  });

  testWidgets('stale profile save impact has no confirm action',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) => FilledButton(
            onPressed: () => HomeDialogs(context).reviewProfileSaveImpact(
              preview: _profilePreview(),
              currentPolicy: _routingPolicy(policySha256: _otherPolicyHash),
              tunnelStatus: TunnelStatusView.stopped(),
            ),
            child: const Text('检查过期影响'),
          ),
        ),
      ),
    );

    await tester.tap(find.text('检查过期影响'));
    await tester.pumpAndSettle();

    expect(find.textContaining('预览完成后策略又发生了变化'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(profileSaveImpactConfirmSemanticsIdentifier),
      findsNothing,
    );
    expect(find.text('关闭'), findsOneWidget);
  });

  testWidgets('profile save impact remains usable at compact 2x text', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(
      _wrap(
        Builder(
          builder: (context) => FilledButton(
            onPressed: () => HomeDialogs(context).reviewProfileSaveImpact(
              preview: _profilePreview(),
              currentPolicy: _routingPolicy(),
              tunnelStatus: TunnelStatusView.stopped(),
            ),
            child: const Text('检查大字影响'),
          ),
        ),
        textScale: 2,
      ),
    );

    await tester.tap(find.text('检查大字影响'));
    await tester.pumpAndSettle();

    expect(find.text('保存前影响确认'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(profileSaveImpactConfirmSemanticsIdentifier),
      findsOneWidget,
    );
    expect(tester.takeException(), isNull);
  });
}

Widget _wrap(Widget child, {double textScale = 1}) {
  return AppStringsScope(
    language: AppLanguage.zh,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      builder: (context, app) => MediaQuery(
        data: MediaQuery.of(context).copyWith(
          textScaler: TextScaler.linear(textScale),
        ),
        child: app!,
      ),
      home: Scaffold(body: Center(child: child)),
    ),
  );
}

const _oldContentHash =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _newContentHash =
    'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';
const _oldPolicyHash =
    'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc';
const _newPolicyHash =
    'sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd';
const _otherPolicyHash =
    'sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee';

ProfileArtifactPreviewView _profilePreview() => ProfileArtifactPreviewView(
      contentDescriptor: const ProfileContentDescriptorView(
        contentSizeBytes: 128,
        contentSha256: _newContentHash,
      ),
      baseProfileId: 'profile-a',
      sourceStateVersion: CoreStateVersionView(
        lineage: 's1:11111111111111111111111111111111',
        generation: 7,
      ),
      validUntilUnixSeconds: 0,
      result: CompileResultView(
        configHash:
            'ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff',
        configYaml: 'mode: rule\n',
        warnings: const [],
        runtimeRulesApplied: const [],
      ),
      routingPolicyImpact: RoutingPolicyImpactView(
        oldProfileContentSha256: _oldContentHash,
        newProfileContentSha256: _newContentHash,
        oldPolicySha256: _oldPolicyHash,
        newPolicySha256: _newPolicyHash,
        compatibility: RoutingPolicyCompatibilityView.applicable,
        issues: const [],
        requiresUserDecision: true,
      ),
    );

RoutingPolicyBundleView _routingPolicy({
  String policySha256 = _oldPolicyHash,
}) =>
    RoutingPolicyBundleView(
      profileId: 'profile-a',
      mode: RoutingPolicyModeView.builtIn,
      builtIn: const BuiltInPolicyRefView(id: 'smart-balanced-v1', version: 2),
      runtimePolicy: RuntimePolicyView(
        enabled: true,
        candidatePaths: [PathRefView(type: 'direct', name: '')],
        strategy: 'balanced',
        logLevel: 'error',
        cacheTtlSeconds: 604800,
        suspectThreshold: 2,
        probeTimeoutMs: 5000,
        probeExpected: 'auto',
        bandwidthBytes: 524288,
      ),
      dynamicRulesEnabled: true,
      policySha256: policySha256,
      resolvedProfileContentSha256: _oldContentHash,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      issues: const [],
      migrationState: RoutingPolicyMigrationStateView.adopted,
    );
