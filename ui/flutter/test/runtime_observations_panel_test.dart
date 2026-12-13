import 'dart:ui' show SemanticsAction, Tristate;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/runtime_observations_panel.dart';
import 'package:netpilot/diagnostics/runtime_session_scope.dart';
import 'package:netpilot/diagnostics/runtime_traffic_summary.dart';

void main() {
  test('runtime evidence coverage keeps exact retained proof localized', () {
    const zh = AppStrings(AppLanguage.zh);
    const en = AppStrings(AppLanguage.en);

    expect(
      zh.runtimeEvidenceLoadedCoverage(
        4,
        4,
        87,
        15,
        15,
        15,
        exactObservations: true,
        exactMetricSamples: true,
      ),
      '当前连接已完整读取：4 条连接记录、15 条测试样本。',
    );
    expect(
      en.runtimeEvidenceLoadedCoverage(
        4,
        4,
        87,
        15,
        15,
        15,
        exactObservations: true,
        exactMetricSamples: true,
      ),
      'Current connection fully loaded: 4 connection records and 15 test samples.',
    );
    expect(
      zh.runtimeEvidenceLoadedCoverage(
        4,
        4,
        87,
        15,
        15,
        20,
        exactObservations: true,
        exactMetricSamples: false,
      ),
      '当前连接匹配 4 条连接记录、15 条测试样本；本次只读取了 4/87 条连接记录和'
      '15/20 条样本，筛选结果不代表未读取的数据。',
    );
    expect(
      en.runtimeEvidenceLoadedCoverage(
        4,
        4,
        87,
        15,
        15,
        20,
        exactObservations: false,
        exactMetricSamples: true,
      ),
      'Current connection matches 4 connection records and 15 test samples. '
      'This request loaded 4/87 connection records and 15/20 samples; filters '
      'do not represent unloaded data.',
    );
  });

  testWidgets('RuntimeObservationsPanel renders exact drained owner coverage',
      (tester) async {
    final version = CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    );
    final owner = RuntimeEvidenceOwner(
      profileId: 'profile-1',
      session: TunnelSessionCursorView(
        opaqueId: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'
            'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        generation: 1,
        revision: 1,
        updatedAt: 1,
      ),
      artifact: TunnelArtifactIdentityView(
        configSha256: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb'
            'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
        sourceStateVersion: version,
        smartRouting: true,
      ),
    );
    final config = _runtimeConfig(
      profileId: owner.profileId,
      stateVersion: version,
      observationCoverage: RuntimeObservationCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: 0,
        sourceTotal: 0,
        matchedRetainedTotal: 0,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: version,
        snapshotId: 'ros1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
        snapshotAt: 1,
        pageCount: 1,
      ),
      metricSampleCoverage: RuntimeMetricSampleCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: 0,
        sourceTotal: 0,
        matchedRetainedTotal: 0,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: version,
        snapshotId: 'rms1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
        snapshotAt: 1,
        pageCount: 1,
      ),
    );
    final scope = RuntimeSessionScope(
      config: config,
      scope: 'exact_current_tunnel_owner',
      scopeReason: 'exact_profile_session_cursor_artifact',
      hasCurrentTunnelOwner: true,
      hasExactSessionReference: false,
      sourceObservationReturnedCount: 0,
      sourceObservationTotalCount: 0,
      sourceMetricSampleReturnedCount: 0,
      sourceMetricSampleTotalCount: 0,
      excludedObservationCount: 0,
      excludedMetricSampleCount: 0,
      sourceTrafficSummary: RuntimeTrafficSummary.empty,
    );

    await tester.pumpWidget(
      _wrap(
        RuntimeObservationsPanel(
          config: config,
          evidenceScope: scope,
          smartRouting: true,
          pathProbeResult: null,
          refreshedAt: null,
          refreshInProgress: false,
          onRefresh: () {},
          onClear: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
        ),
      ),
    );

    final details = find.byType(ExpansionTile).first;
    await tester.ensureVisible(details);
    await tester.tap(details);
    await tester.pumpAndSettle();
    expect(
      find.text(
        '当前连接已完整读取：0 条连接记录、0 条测试样本。',
      ),
      findsOneWidget,
    );
  });

  testWidgets(
      'RuntimeObservationsPanel keeps complete independent connections visible without joint health',
      (tester) async {
    CoreStateVersionView version(int generation) => CoreStateVersionView(
          lineage: 's1:11111111111111111111111111111111',
          generation: generation,
        );
    final owner = RuntimeEvidenceOwner(
      profileId: 'profile-1',
      session: TunnelSessionCursorView(
        opaqueId: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'
            'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        generation: 7,
        revision: 1,
        updatedAt: 7,
      ),
      artifact: TunnelArtifactIdentityView(
        configSha256: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb'
            'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
        sourceStateVersion: version(7),
        smartRouting: true,
      ),
    );
    final provenance = RuntimeEvidenceProvenanceView(
      profileId: owner.profileId,
      tunnelSession: owner.session,
      tunnelArtifact: owner.artifact,
      producerOpaqueId: 'rm1:dddddddddddddddddddddddddddddddd',
      producerGeneration: 1,
      producerKind: 'connection_monitor',
    );
    final config = _runtimeConfig(
      profileId: owner.profileId,
      stateVersion: version(104),
      observations: [
        RuntimeObservationView(
          id: 'independent-connection',
          profileId: owner.profileId,
          state: 'closed',
          network: 'tcp',
          host: 'complete-connection.example',
          destination: '203.0.113.1:443',
          rule: 'MATCH',
          outbound: 'DIRECT',
          outboundType: 'direct',
          chain: const ['DIRECT'],
          uploadBytes: 128,
          downloadBytes: 512,
          createdAt: 104,
          observedAt: 105,
          closedAt: 105,
          suspect: false,
          reason: '',
          provenance: provenance,
        ),
      ],
      metricSamples: [
        MetricSampleView(
          id: 'independent-sample',
          profileId: owner.profileId,
          matchKind: 'DOMAIN',
          matchValue: 'sample.example',
          path: _path(type: 'direct', name: ''),
          success: true,
          latencyMs: 50,
          throughputBps: 4096,
          transferBytes: 8192,
          failureReason: '',
          recordedAt: 106,
          provenance: provenance,
        ),
      ],
      observationCoverage: RuntimeObservationCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: 1,
        sourceTotal: 1,
        matchedRetainedTotal: 1,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: version(105),
        snapshotId: 'ros1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
        snapshotAt: 105000,
        pageCount: 1,
      ),
      metricSampleCoverage: RuntimeMetricSampleCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: 1,
        sourceTotal: 1,
        matchedRetainedTotal: 1,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: version(106),
        snapshotId: 'rms1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
        snapshotAt: 106000,
        pageCount: 1,
      ),
    );
    final status = TunnelStatusView(
      lifecycle: TunnelLifecycleView(
        state: TunnelLifecycleStateView.running,
        session: TunnelSessionIdentityView.session(owner.session),
        profileId: owner.profileId,
        artifactApply: TunnelArtifactApplyView.checked(
          state: TunnelArtifactApplyStateView.applied,
          targetCoreStateVersion: owner.artifact.sourceStateVersion,
          appliedCoreStateVersion: owner.artifact.sourceStateVersion,
          desiredArtifact: owner.artifact,
          appliedArtifact: owner.artifact,
        ),
      ),
      runtime: const TunnelRuntimeView(
        transition: TunnelTransitionView(phase: TunnelTransitionPhaseView.idle),
      ),
    );
    final scope = scopeRuntimeEvidenceToCurrentTunnelSession(
      config: config,
      tunnelStatus: status,
    );

    expect(scope.hasExactSessionReference, isTrue);
    expect(scope.observationCoverage.exactOwnerRetainedWindowComplete, isTrue);
    expect(scope.metricSampleCoverage.exactOwnerRetainedWindowComplete, isTrue);
    expect(scope.hasIndependentCoreSnapshots, isTrue);
    expect(scope.canConcludeHealthy, isFalse);
    expect(scope.healthConclusionReason,
        'insufficient_independent_core_snapshots');
    expect(scope.config.observationCoverage, same(config.observationCoverage));
    expect(
        scope.config.metricSampleCoverage, same(config.metricSampleCoverage));

    for (final language in [AppLanguage.zh, AppLanguage.en]) {
      await tester.pumpWidget(
        _wrap(
          RuntimeObservationsPanel(
            config: scope.config,
            evidenceScope: scope,
            smartRouting: true,
            pathProbeResult: null,
            refreshedAt: null,
            refreshInProgress: false,
            onRefresh: () {},
            onClear: () {},
            onReviewAndAddRule: (_) {},
            onReviewAndEditRule: (_) {},
            onClearCacheEntry: (_) {},
          ),
          language: language,
        ),
      );

      expect(find.text('complete-connection.example'), findsOneWidget);
      expect(_runtimeObservationSemanticsFinder(), findsOneWidget);
      final details = find.byType(ExpansionTile).first;
      await tester.ensureVisible(details);
      await tester.tap(details);
      await tester.pumpAndSettle();
      expect(
        find.text(language == AppLanguage.zh
            ? '当前连接已完整读取：1 条连接记录、1 条测试样本。'
            : 'Current connection fully loaded: 1 connection records and 1 test samples.'),
        findsOneWidget,
      );
      expect(
        find.text(language == AppLanguage.zh
            ? '连接记录和测试样本已分别读取，但与配置不是同一快照；综合网络状态暂时未知。'
            : 'Connections and test samples were read independently from the configuration. Combined network health is currently unknown.'),
        findsOneWidget,
      );
    }
  });

  testWidgets('RuntimeObservationsPanel keeps filter visible without data',
      (tester) async {
    var refreshCount = 0;
    var clearCount = 0;

    await tester.pumpWidget(
      _wrap(
        RuntimeObservationsPanel(
          config: _runtimeConfig(),
          smartRouting: true,
          pathProbeResult: null,
          refreshedAt: null,
          refreshInProgress: false,
          onRefresh: () => refreshCount++,
          onClear: () => clearCount++,
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
        ),
      ),
    );

    expect(find.text('实时连接'), findsWidgets);
    expect(
      find.bySemanticsIdentifier(runtimeObservationsPanelSemanticsIdentifier),
      findsOneWidget,
    );
    expect(
      find.bySemanticsIdentifier(runtimeObservationsRefreshSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('近实时显示经过 NetPilot 的连接；连接建立后会出现，关闭后补齐结果。'), findsOneWidget);
    expect(find.text('筛选运行数据'), findsOneWidget);
    expect(find.text('暂无运行观察。启动 VPN 后会记录连接结果。'), findsOneWidget);

    await tester.tap(find.byTooltip('刷新连接'));
    await tester.tap(find.byTooltip('清除诊断数据'));
    expect(refreshCount, 1);
    expect(clearCount, 1);
  });

  testWidgets(
      'connection rows keep a compact summary and disclose full evidence before rule review',
      (tester) async {
    tester.view.physicalSize = const Size(400, 900);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    const t = AppStrings(AppLanguage.zh);
    RuleOverlayDraft? reviewedDraft;
    await tester.pumpWidget(_wrap(
      RuntimeObservationsPanel(
        config: _runtimeConfig(observations: [
          _observation(
            id: 'compact-connection',
            host: 'compact.example.com',
            network: 'tcp',
            outbound: 'Proxy',
            rule: 'DOMAIN,compact.example.com',
            chain: ['Proxy', 'node-a'],
            suspect: true,
            reason: 'timeout',
            observedAt: 30,
          ),
        ]),
        smartRouting: true,
        pathProbeResult: null,
        refreshedAt: null,
        refreshInProgress: false,
        onRefresh: () {},
        onClear: () {},
        onReviewAndAddRule: (draft) => reviewedDraft = draft,
        onReviewAndEditRule: (_) {},
        onClearCacheEntry: (_) {},
      ),
      theme: NetPilotTheme.data(),
    ));

    final row = _runtimeObservationSemanticsFinder();
    final tile = find.byKey(const ValueKey<String>('compact-connection'));
    final detailsRegion = _runtimeObservationDetailsFinder(tester, row);
    expect(row, findsOneWidget);
    expect(tile, findsOneWidget);
    await tester.ensureVisible(row);
    await tester.pumpAndSettle();
    expect(tester.getSize(tile).height, lessThanOrEqualTo(120));
    final summary = tester.getSemantics(row).getSemanticsData();
    expect(summary.hasAction(SemanticsAction.tap), isTrue);
    expect(summary.flagsCollection.isExpanded, Tristate.isFalse);
    expect(
        summary.label,
        allOf(contains('compact.example.com'), contains('TCP'),
            contains('Proxy')));
    expect(
        summary.label,
        allOf(contains('${t.uploadTraffic} 512 B'),
            contains('${t.downloadTraffic} 0 B')));
    expect(summary.label, isNot(contains('匹配规则:')));
    expect(detailsRegion, findsNothing);
    expect(
      find.descendant(
        of: tile,
        matching:
            find.widgetWithText(OutlinedButton, t.createRuleFromObservation),
      ),
      findsNothing,
    );

    await tester.tap(row);
    await tester.pumpAndSettle();
    expect(reviewedDraft, isNull);
    expect(
        tester
            .getSemantics(row)
            .getSemanticsData()
            .hasAction(SemanticsAction.tap),
        isTrue);
    expect(
        tester.getSemantics(row).getSemanticsData().flagsCollection.isExpanded,
        Tristate.isTrue);
    expect(detailsRegion, findsOneWidget);
    final fullDetails = tester.widget<SelectableText>(
      find.descendant(of: detailsRegion, matching: find.byType(SelectableText)),
    );
    expect(
      tester
          .getSemantics(find.descendant(
            of: detailsRegion,
            matching: find.byType(SelectableText),
          ))
          .id,
      isNot(tester.getSemantics(row).id),
    );
    expect(
      fullDetails.data,
      allOf([
        contains('${t.runtimeHost}: compact.example.com'),
        contains('${t.destination}: 203.0.113.30:443'),
        contains('${t.matchedRule}: DOMAIN,compact.example.com'),
        contains('${t.outbound}: Proxy'),
        contains('${t.outboundType}:'),
        contains('Proxy → node-a'),
        contains('${t.trafficAssessment}:'),
        contains('${t.reason}:'),
        contains('${t.observedAt}:'),
      ]),
    );
    final review = find.descendant(
      of: detailsRegion,
      matching:
          find.widgetWithText(OutlinedButton, t.createRuleFromObservation),
    );
    await tester.ensureVisible(review);
    await tester.tap(review);
    await tester.pump();
    expect(reviewedDraft, isNotNull);
    expect(reviewedDraft!.kind, 'DOMAIN');
    expect(reviewedDraft!.value, 'compact.example.com');
    await tester.ensureVisible(row);
    await tester.tap(row);
    await tester.pump();
    expect(detailsRegion, findsNothing);
    expect(
        tester.getSemantics(row).getSemanticsData().flagsCollection.isExpanded,
        Tristate.isFalse);
    expect(tester.takeException(), isNull);
  });

  testWidgets('connection rows grow naturally for large accessible text',
      (tester) async {
    tester.view.physicalSize = const Size(400, 900);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(_wrap(
      Builder(
        builder: (context) => MediaQuery(
          data: MediaQuery.of(context).copyWith(
            textScaler: const TextScaler.linear(2),
          ),
          child: RuntimeObservationsPanel(
            config: _runtimeConfig(observations: [
              _observation(
                id: 'accessible-connection',
                host: 'a-long-connection-name.example.com',
                outbound: 'Proxy with a long descriptive name',
                network: 'udp',
                observedAt: 2,
              ),
            ]),
            smartRouting: true,
            pathProbeResult: null,
            refreshedAt: null,
            refreshInProgress: false,
            onRefresh: () {},
            onClear: () {},
            onReviewAndAddRule: (_) {},
            onReviewAndEditRule: (_) {},
            onClearCacheEntry: (_) {},
          ),
        ),
      ),
      language: AppLanguage.en,
      theme: NetPilotTheme.data(),
    ));

    final row = _runtimeObservationSemanticsFinder();
    final tile = find.byKey(const ValueKey<String>('accessible-connection'));
    await tester.ensureVisible(row);
    await tester.pumpAndSettle();
    expect(tester.getSize(tile).height,
        greaterThanOrEqualTo(NetPilotLayout.minimumTouchTarget));
    expect(tester.takeException(), isNull);
    await tester.tap(row);
    await tester.pumpAndSettle();
    final details = tester.widget<SelectableText>(
      find.descendant(
        of: _runtimeObservationDetailsFinder(tester, row),
        matching: find.byType(SelectableText),
      ),
    );
    expect(details.data, contains('Host: a-long-connection-name.example.com'));
    expect(details.data, contains('Proxy with a long descriptive name'));
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'RuntimeObservationsPanel explains active and closed upload-only traffic differently',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        RuntimeObservationsPanel(
          config: _runtimeConfig(
            observations: [
              _observation(
                host: 'pending.example',
                state: 'active',
                network: 'tcp',
                uploadBytes: 128,
                downloadBytes: 0,
              ),
              _observation(
                host: 'oneway.example',
                network: 'tcp',
                uploadBytes: 256,
                downloadBytes: 0,
                suspect: true,
              ),
              _observation(
                host: 'raced.example',
                network: 'udp',
                uploadBytes: 64,
                downloadBytes: 0,
              ),
              _observation(
                host: 'recovered.example',
                network: 'tcp',
                uploadBytes: 392,
                downloadBytes: 3600,
                suspect: true,
                reason: 'active_without_downstream_traffic',
              ),
            ],
            metricSamples: [
              _metricSample(
                matchValue: 'oneway.example',
                path: _path(type: 'direct', name: ''),
                success: false,
                failureReason: 'sustained_without_downstream_traffic',
              ),
            ],
          ),
          smartRouting: true,
          pathProbeResult: null,
          refreshedAt: null,
          refreshInProgress: false,
          onRefresh: () {},
          onClear: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
        ),
      ),
    );

    expect(find.textContaining('↑ 128 B · ↓ 0 B'), findsOneWidget);
    expect(find.textContaining('传输协议: TCP'), findsNothing);
    final suspectRow = find.ancestor(
      of: find.text('oneway.example'),
      matching: _runtimeObservationSemanticsFinder(),
    );
    expect(suspectRow, findsOneWidget);
    expect(
      find.descendant(
        of: suspectRow,
        matching: find.byIcon(Icons.info_outline),
      ),
      findsOneWidget,
    );
    expect(find.textContaining('连接仍在进行，暂未收到下行，不能据此判定失败。'), findsNothing);
    expect(find.textContaining('UDP 允许单向报文'), findsNothing);
    await _expandConnectionEvidence(tester);
    expect(find.textContaining('连接仍在进行，暂未收到下行，不能据此判定失败。', findRichText: true),
        findsOneWidget);
    expect(
        find.textContaining('连接关闭前仅见上行', findRichText: true), findsOneWidget);
    expect(
        find.textContaining('此连接已收到下行数据', findRichText: true), findsOneWidget);
    expect(find.textContaining('仍未确认 · 原因: 采样时仅见上行'), findsOneWidget);
    expect(find.text('需关注目标'), findsNothing);
    expect(find.byIcon(Icons.error_outline), findsNothing);
    expect(find.byIcon(Icons.warning_amber_outlined), findsNothing);
    expect(
        find.textContaining('UDP 允许单向报文', findRichText: true), findsOneWidget);
    expect(
        find.textContaining('传输协议: TCP', findRichText: true), findsNWidgets(3));
    expect(
        find.textContaining('传输协议: UDP', findRichText: true), findsOneWidget);
  });

  testWidgets(
      'RuntimeObservationsPanel exposes disjoint filter and result semantics',
      (tester) async {
    const baiduHost = 'www.baidu.com';
    const googleHost = 'www.google.com';

    await tester.pumpWidget(
      _wrap(
        RuntimeObservationsPanel(
          config: _runtimeConfig(
            observations: [
              _observation(
                host: baiduHost,
                rule: 'DOMAIN,$googleHost',
                observedAt: 2,
              ),
              _observation(host: googleHost, observedAt: 1),
            ],
          ),
          smartRouting: true,
          pathProbeResult: null,
          refreshedAt: null,
          refreshInProgress: false,
          onRefresh: () {},
          onClear: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
        ),
      ),
    );

    final filterRegion = find.bySemanticsIdentifier(
      runtimeObservationsFilterSemanticsIdentifier,
    );
    final resultRegion = _runtimeFilterResultsSemanticsFinder();
    final summaryRegion = find.bySemanticsIdentifier(
      runtimeObservationsFilterSummarySemanticsIdentifier,
    );
    expect(filterRegion, findsOneWidget);
    expect(resultRegion, findsOneWidget);
    expect(summaryRegion, findsOneWidget);
    final initialResultSemanticsId = tester.getSemantics(resultRegion).id;
    expect(
      tester
          .getSemantics(filterRegion)
          .getSemanticsData()
          .hasAction(SemanticsAction.setText),
      isTrue,
    );
    expect(
      find.descendant(of: resultRegion, matching: find.byType(TextField)),
      findsNothing,
    );

    final filterField = find.descendant(
      of: filterRegion,
      matching: find.byType(TextField),
    );
    expect(filterField, findsOneWidget);
    final filterSemantics = find.semantics.byPredicate(
      (node) => node.identifier == runtimeObservationsFilterSemanticsIdentifier,
    );
    tester.semantics.setText(filterSemantics, baiduHost);
    await tester.pump();

    expect(tester.widget<TextField>(filterField).controller!.text, baiduHost);
    expect(
      tester.getSemantics(summaryRegion).getSemanticsData().label,
      contains('筛选查询：$baiduHost；筛选结果：1 条观察，0 条样本'),
    );
    final baiduResultSemanticsId = tester.getSemantics(resultRegion).id;
    expect(baiduResultSemanticsId, isNot(initialResultSemanticsId));
    expect(
      tester.getSemantics(resultRegion).getSemanticsData().label,
      baiduHost,
    );
    var observationRegions = find.descendant(
      of: resultRegion,
      matching: _runtimeObservationSemanticsFinder(),
    );
    expect(observationRegions, findsOneWidget);
    expect(
      find.descendant(
        of: summaryRegion,
        matching: _runtimeObservationSemanticsFinder(),
      ),
      findsNothing,
      reason: 'The atomic filter summary must be a sibling of result rows so '
          'Android API 29 cannot retain stale descendants under an updated '
          'summary node.',
    );
    expect(
      tester.getSemantics(observationRegions).getSemanticsData().label,
      allOf(contains(baiduHost), isNot(contains('匹配规则: DOMAIN,$googleHost'))),
    );
    expect(
      find.descendant(of: observationRegions, matching: find.text(baiduHost)),
      findsOneWidget,
    );
    expect(
      find.descendant(
        of: resultRegion,
        matching: find.textContaining(googleHost),
      ),
      findsWidgets,
    );

    tester.semantics.setText(filterSemantics, googleHost);
    await tester.pump();

    expect(tester.widget<TextField>(filterField).controller!.text, googleHost);
    expect(
      tester.getSemantics(summaryRegion).getSemanticsData().label,
      contains('筛选查询：$googleHost；筛选结果：2 条观察，0 条样本'),
    );
    expect(tester.getSemantics(resultRegion).id, isNot(baiduResultSemanticsId));
    expect(
      tester.getSemantics(resultRegion).getSemanticsData().label.split('\n'),
      unorderedEquals([baiduHost, googleHost]),
    );
    observationRegions = find.descendant(
      of: resultRegion,
      matching: _runtimeObservationSemanticsFinder(),
    );
    expect(observationRegions, findsNWidgets(2));
    expect(find.textContaining('匹配规则: DOMAIN,$googleHost'), findsNothing);
    await _expandConnectionEvidence(tester);
    expect(find.textContaining('匹配规则: DOMAIN,$googleHost', findRichText: true),
        findsOneWidget);
    expect(
      find.ancestor(
        of: find.text(googleHost),
        matching: observationRegions,
      ),
      findsOneWidget,
    );
  });

  testWidgets(
      'RuntimeObservationsPanel replaces semantics identity when filtering to a different observation',
      (tester) async {
    const baiduHost = 'www.baidu.com';
    const googleHost = 'www.google.com';

    await tester.pumpWidget(
      _wrap(
        RuntimeObservationsPanel(
          config: _runtimeConfig(
            observations: [
              _observation(
                id: 'observation-baidu',
                host: baiduHost,
                observedAt: 2,
              ),
              _observation(
                id: 'observation-google',
                host: googleHost,
                observedAt: 1,
              ),
            ],
          ),
          smartRouting: true,
          pathProbeResult: null,
          refreshedAt: null,
          refreshInProgress: false,
          onRefresh: () {},
          onClear: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
        ),
      ),
    );

    final filterSemantics = find.semantics.byPredicate(
      (node) => node.identifier == runtimeObservationsFilterSemanticsIdentifier,
    );
    final resultRegion = _runtimeFilterResultsSemanticsFinder();

    tester.semantics.setText(filterSemantics, baiduHost);
    await tester.pump();
    var observationRegion = find.descendant(
      of: resultRegion,
      matching: _runtimeObservationSemanticsFinder(),
    );
    expect(observationRegion, findsOneWidget);
    final baiduSemantics = tester.getSemantics(observationRegion);
    expect(baiduSemantics.getSemanticsData().label, contains(baiduHost));

    tester.semantics.setText(filterSemantics, googleHost);
    await tester.pump();
    observationRegion = find.descendant(
      of: resultRegion,
      matching: _runtimeObservationSemanticsFinder(),
    );
    expect(observationRegion, findsOneWidget);
    final googleSemantics = tester.getSemantics(observationRegion);
    expect(googleSemantics.getSemanticsData().label, contains(googleHost));
    expect(
      googleSemantics.id,
      isNot(baiduSemantics.id),
      reason: 'Android API 29 may retain stale accessibility text when a '
          'different observation reuses the same semantics node identity.',
    );
  });

  testWidgets(
      'RuntimeObservationsPanel gives each observation a private stable semantics identifier',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        RuntimeObservationsPanel(
          config: _runtimeConfig(
            observations: [
              _observation(
                id: 'private-observation-baidu',
                host: 'www.baidu.com',
                observedAt: 2,
              ),
              _observation(
                id: 'private-observation-google',
                host: 'www.google.com',
                observedAt: 1,
              ),
            ],
          ),
          smartRouting: true,
          pathProbeResult: null,
          refreshedAt: null,
          refreshInProgress: false,
          onRefresh: () {},
          onClear: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
        ),
      ),
    );

    final observationRegions = _runtimeObservationSemanticsFinder();
    expect(observationRegions, findsNWidgets(2));
    final identifiers = <String>{
      for (var index = 0; index < 2; index++)
        tester
            .getSemantics(observationRegions.at(index))
            .getSemanticsData()
            .identifier,
    };
    expect(identifiers, hasLength(2));
    for (final identifier in identifiers) {
      expect(
        identifier,
        matches(RegExp(
          '^${RegExp.escape(runtimeObservationResultSemanticsIdentifier)}'
          r'\.[0-9a-f]{64}$',
        )),
      );
      expect(identifier, isNot(contains('private-observation')));
      expect(identifier, isNot(contains('baidu')));
      expect(identifier, isNot(contains('google')));
    }
  });

  testWidgets('RuntimeObservationsPanel exposes loaded and scoped coverage',
      (tester) async {
    final config = _runtimeConfig(
      observations: [
        _observation(host: 'current.example', observedAt: 1),
      ],
    );
    final scope = RuntimeSessionScope(
      config: config,
      scope: 'exact_current_tunnel_owner',
      scopeReason: 'exact_profile_session_cursor_artifact',
      hasCurrentTunnelOwner: true,
      hasExactSessionReference: true,
      sourceObservationReturnedCount: 40,
      sourceObservationTotalCount: 75,
      sourceMetricSampleReturnedCount: 12,
      sourceMetricSampleTotalCount: 12,
      excludedObservationCount: 39,
      excludedMetricSampleCount: 12,
      sourceTrafficSummary: RuntimeTrafficSummary.empty,
    );

    await tester.pumpWidget(
      _wrap(
        RuntimeObservationsPanel(
          config: config,
          evidenceScope: scope,
          smartRouting: true,
          pathProbeResult: null,
          refreshedAt: null,
          refreshInProgress: false,
          onRefresh: () {},
          onClear: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
        ),
      ),
    );

    final details = find.byType(ExpansionTile).first;
    await tester.ensureVisible(details);
    await tester.tap(details);
    await tester.pumpAndSettle();
    expect(
      find.text(
        '当前连接匹配 1 条连接记录、0 条测试样本；本次只读取了 40/75 条连接记录和'
        '12/12 条样本，筛选结果不代表未读取的数据。',
      ),
      findsOneWidget,
    );
    expect(
      find.text('另有 39 条连接和 12 条样本与当前会话或已应用配置不完全一致，已排除。'),
      findsOneWidget,
    );
    expect(find.text('筛选结果：1 条观察，0 条样本'), findsOneWidget);
  });

  testWidgets(
      'RuntimeObservationsPanel explains bounded upload-only history without a current owner',
      (tester) async {
    final source = [
      _observation(
        host: 'pending.example',
        state: 'active',
        network: 'tcp',
        uploadBytes: 128,
        downloadBytes: 0,
      ),
      _observation(
        host: 'closed.example',
        network: 'tcp',
        uploadBytes: 256,
        downloadBytes: 0,
        suspect: true,
      ),
      _observation(host: 'ok.example', network: 'udp'),
    ];
    final scopedConfig = _runtimeConfig();
    final scope = RuntimeSessionScope(
      config: scopedConfig,
      scope: 'profile_history_unscoped',
      scopeReason: 'unavailable_current_applied_artifact',
      hasCurrentTunnelOwner: false,
      hasExactSessionReference: false,
      sourceObservationReturnedCount: source.length,
      sourceObservationTotalCount: 705,
      sourceMetricSampleReturnedCount: 0,
      sourceMetricSampleTotalCount: 5,
      excludedObservationCount: source.length,
      excludedMetricSampleCount: 0,
      sourceTrafficSummary: summarizeRuntimeTraffic(source),
    );

    await tester.pumpWidget(
      _wrap(
        RuntimeObservationsPanel(
          config: scopedConfig,
          evidenceScope: scope,
          smartRouting: true,
          pathProbeResult: null,
          refreshedAt: null,
          refreshInProgress: false,
          onRefresh: () {},
          onClear: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
        ),
      ),
    );

    await tester.ensureVisible(
        find.text(const AppStrings(AppLanguage.zh).diagnosticProtocolDetails));
    await tester.tap(
        find.text(const AppStrings(AppLanguage.zh).diagnosticProtocolDetails));
    await tester.pumpAndSettle();
    expect(
      find.text(
        '已返回 3/705 条连接。传输协议：TCP 2 条、UDP 1 条、未记录 0 条。'
        '流量形态：仅上行 2 条（进行中 1、已关闭 1），仅下行 0 条、双向 1 条、无流量 0 条。'
        '进行中仅上行不能判定失败；已关闭记录也必须结合协议和明确失败证据判断。',
      ),
      findsOneWidget,
    );
    expect(find.text('暂无运行观察。启动 VPN 后会记录连接结果。'), findsOneWidget);
  });

  testWidgets('RuntimeObservationsPanel filters domains and creates rules',
      (tester) async {
    RuleOverlayDraft? reviewedDraft;
    DecisionCacheView? clearedCache;

    await tester.pumpWidget(
      _wrap(
        RuntimeObservationsPanel(
          config: _runtimeConfig(
            observations: [
              _observation(
                host: 'blocked.example.com',
                outbound: 'Proxy',
                suspect: true,
                reason: 'timeout',
                observedAt: 300,
              ),
              _observation(
                host: 'ok.example.com',
                outbound: 'DIRECT',
                observedAt: 200,
              ),
            ],
            metricSamples: [
              _metricSample(
                matchValue: 'blocked.example.com',
                path: _path(type: 'proxy_group', name: 'Proxy'),
                success: false,
                failureReason: 'timeout',
                recordedAt: 350,
              ),
            ],
            decisionCache: [
              _decisionCache(
                matchValue: 'blocked.example.com',
                path: _path(type: 'proxy_group', name: 'Proxy'),
              ),
            ],
          ),
          smartRouting: false,
          pathProbeResult: _pathProbeResult(),
          refreshedAt: DateTime.fromMillisecondsSinceEpoch(1700000000000),
          refreshInProgress: false,
          onRefresh: () {},
          onClear: () {},
          onReviewAndAddRule: (draft) => reviewedDraft = draft,
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (cache) => clearedCache = cache,
        ),
      ),
    );

    expect(find.text('需关注目标'), findsOneWidget);
    expect(find.text('blocked.example.com · 待核对1 · 失败1'), findsOneWidget);

    final problemDomain = find.text('blocked.example.com · 待核对1 · 失败1');
    await tester.ensureVisible(problemDomain);
    await tester.pumpAndSettle();
    await tester.tap(problemDomain);
    await tester.pump();

    expect(find.text('访问问题摘要'), findsOneWidget);
    expect(find.text('目标：blocked.example.com'), findsOneWidget);
    expect(find.textContaining('规则层级是配置预估'), findsOneWidget);
    expect(find.text('路径来源: 允许 NetPilot 参与选路'), findsOneWidget);
    expect(find.text('待处理: 生成规则'), findsOneWidget);
    expect(find.textContaining('路径学习记录曾选择 Proxy'), findsOneWidget);
    expect(find.textContaining('NetPilot 选路已关闭'), findsOneWidget);
    expect(find.textContaining('实际连接证据：'), findsOneWidget);
    expect(find.text('筛选结果：1 条观察，1 条样本'), findsOneWidget);
    expect(find.text('需核对记录'), findsWidgets);
    expect(find.text('最近样本'), findsWidgets);
    expect(find.textContaining('连接或探测超时'), findsWidgets);

    final createRuleButton = find.widgetWithText(OutlinedButton, '生成规则');
    await tester.ensureVisible(createRuleButton.first);
    await tester.pump();
    await tester.tap(createRuleButton.first);
    await tester.pump();

    expect(reviewedDraft, isNotNull);
    expect(reviewedDraft!.kind, 'DOMAIN');
    expect(reviewedDraft!.value, 'blocked.example.com');
    expect(reviewedDraft!.candidatePaths.map((path) => path.label), [
      'DIRECT',
      'Proxy',
    ]);
    expect(clearedCache, isNull);
  });

  testWidgets(
      'RuntimeObservationsPanel warns when matching probe coverage is truncated',
      (tester) async {
    await tester.pumpWidget(
      _wrap(
        RuntimeObservationsPanel(
          config: _runtimeConfig(),
          smartRouting: true,
          pathProbeResult: _pathProbeResult(
            okCount: 1,
            failedCount: 0,
            pathCountTotal: 2,
            pathsTruncated: true,
          ),
          refreshedAt: null,
          refreshInProgress: false,
          onRefresh: () {},
          onClear: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
        ),
      ),
    );

    await tester.enterText(
      find.byType(TextField),
      'blocked.example.com',
    );
    await tester.pump();

    expect(find.text('访问问题摘要'), findsOneWidget);
    expect(
      find.text('已探测 1/2 条候选路径，其中 1 条通过；未探测路径的结果未知。'),
      findsOneWidget,
    );
    expect(find.byIcon(Icons.warning_amber_outlined), findsOneWidget);
    expect(find.byIcon(Icons.check_circle_outline), findsNothing);
  });

  testWidgets('RuntimeObservationsPanel reveals matching records in pages',
      (tester) async {
    final observations = [
      for (var index = 0; index < 17; index++)
        _observation(
          host: 'page-$index.example.com',
          observedAt: index + 1,
        ),
    ];

    await tester.pumpWidget(
      _wrap(
        RuntimeObservationsPanel(
          config: _runtimeConfig(observations: observations),
          smartRouting: true,
          pathProbeResult: null,
          refreshedAt: null,
          refreshInProgress: false,
          onRefresh: () {},
          onClear: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (_) {},
        ),
      ),
    );

    expect(find.text('当前显示 8/17 条匹配连接，0/0 条匹配样本。'), findsOneWidget);
    expect(find.text('page-16.example.com'), findsOneWidget);
    expect(find.text('page-8.example.com'), findsNothing);

    final firstMore = find.widgetWithText(
      OutlinedButton,
      '显示更多（剩余 9 条连接、0 条样本）',
    );
    await tester.ensureVisible(firstMore);
    await tester.tap(firstMore);
    await tester.pump();

    expect(find.text('当前显示 16/17 条匹配连接，0/0 条匹配样本。'), findsOneWidget);
    expect(find.text('page-8.example.com'), findsOneWidget);
    expect(find.text('page-0.example.com'), findsNothing);

    final secondMore = find.widgetWithText(
      OutlinedButton,
      '显示更多（剩余 1 条连接、0 条样本）',
    );
    await tester.ensureVisible(secondMore);
    await tester.tap(secondMore);
    await tester.pump();

    expect(find.text('筛选结果：17 条观察，0 条样本'), findsOneWidget);
    expect(find.text('page-0.example.com'), findsOneWidget);
    expect(find.widgetWithText(OutlinedButton, '显示更多（剩余'), findsNothing);
  });

  testWidgets(
      'RuntimeObservationsPanel does not present learning as route authority',
      (tester) async {
    DecisionCacheView? clearedCache;

    await tester.pumpWidget(
      _wrap(
        RuntimeObservationsPanel(
          config: _runtimeConfig(
            decisionCache: [
              _decisionCache(
                matchValue: 'cached.example.com',
                path: _path(type: 'proxy_group', name: 'Proxy'),
              ),
            ],
          ),
          smartRouting: true,
          pathProbeResult: null,
          refreshedAt: null,
          refreshInProgress: false,
          onRefresh: () {},
          onClear: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (_) {},
          onClearCacheEntry: (cache) => clearedCache = cache,
        ),
      ),
    );

    await tester.enterText(find.byType(TextField), 'cached.example.com');
    await tester.pump();

    expect(find.text('路径来源: 路径学习记录'), findsNothing);
    expect(find.text('清除此学习记录'), findsNothing);
    expect(clearedCache, isNull);
  });

  testWidgets('RuntimeObservationsPanel edits overlay from explanation action',
      (tester) async {
    RuleOverlayView? reviewedRule;

    await tester.pumpWidget(
      _wrap(
        RuntimeObservationsPanel(
          config: _runtimeConfig(
            ruleOverlays: [
              _ruleOverlay(
                id: 'rule-1',
                kind: 'DOMAIN-SUFFIX',
                value: 'example.com',
                fixedPath: _path(type: 'proxy_group', name: 'Proxy'),
              ),
            ],
          ),
          smartRouting: true,
          pathProbeResult: null,
          refreshedAt: null,
          refreshInProgress: false,
          onRefresh: () {},
          onClear: () {},
          onReviewAndAddRule: (_) {},
          onReviewAndEditRule: (rule) => reviewedRule = rule,
          onClearCacheEntry: (_) {},
        ),
      ),
    );

    await tester.enterText(find.byType(TextField), 'api.example.com');
    await tester.pump();

    expect(find.text('路径来源: 固定路径'), findsOneWidget);
    expect(find.text('编辑规则'), findsWidgets);

    final editButton = find.widgetWithText(OutlinedButton, '编辑规则');
    await tester.ensureVisible(editButton);
    await tester.tap(editButton);
    await tester.pump();

    expect(reviewedRule, isNotNull);
    expect(reviewedRule!.id, 'rule-1');
    expect(reviewedRule!.kind, 'DOMAIN-SUFFIX');
    expect(reviewedRule!.value, 'example.com');
  });
}

Finder _runtimeObservationSemanticsFinder() => find.byWidgetPredicate(
      (widget) =>
          widget is Semantics &&
          (widget.properties.identifier ?? '').startsWith(
            '$runtimeObservationResultSemanticsIdentifier.',
          ),
    );

Finder _runtimeObservationDetailsFinder(WidgetTester tester, Finder header) {
  final identifier = tester.widget<Semantics>(header).properties.identifier!;
  return find.bySemanticsIdentifier(identifier.replaceFirst(
    runtimeObservationResultSemanticsIdentifier,
    runtimeObservationDetailsSemanticsIdentifier,
  ));
}

Finder _runtimeFilterResultsSemanticsFinder() => find.byWidgetPredicate(
      (widget) =>
          widget is Semantics &&
          (widget.properties.identifier ?? '').startsWith(
            '$runtimeObservationsFilterResultsSemanticsIdentifier.',
          ),
    );

Widget _wrap(
  Widget child, {
  AppLanguage language = AppLanguage.zh,
  ThemeData? theme,
}) {
  return AppStringsScope(
    language: language,
    onLanguageChanged: (_) {},
    child: MaterialApp(
      theme: theme,
      home: Scaffold(
        body: SizedBox(
          width: 900,
          child: SingleChildScrollView(child: child),
        ),
      ),
    ),
  );
}

RuntimeConfigView _runtimeConfig({
  String profileId = '',
  CoreStateVersionView? stateVersion,
  List<RuntimeObservationView> observations = const [],
  int? observationTotal,
  List<MetricSampleView> metricSamples = const [],
  int? metricSampleTotal,
  List<DecisionCacheView> decisionCache = const [],
  List<RuleOverlayView> ruleOverlays = const [],
  RuntimeObservationCoverageView? observationCoverage,
  RuntimeMetricSampleCoverageView? metricSampleCoverage,
}) {
  final paths = [
    _path(type: 'direct', name: ''),
    _path(type: 'proxy_group', name: 'Proxy'),
  ];
  return RuntimeConfigView(
    profileId: profileId,
    stateVersion: stateVersion ??
        CoreStateVersionView(
          lineage: 's1:11111111111111111111111111111111',
          generation: 1,
        ),
    runtimePolicy: RuntimePolicyView(
      enabled: true,
      candidatePaths: paths,
      strategy: 'balanced',
      logLevel: 'error',
      cacheTtlSeconds: 604800,
      suspectThreshold: 2,
      probeTimeoutMs: 5000,
      probeExpected: 'auto',
      bandwidthBytes: 512 * 1024,
    ),
    availablePaths: paths,
    ruleOverlays: ruleOverlays,
    decisionCache: decisionCache,
    observations: observations,
    observationTotal: observationTotal ?? observations.length,
    metricSamples: metricSamples,
    metricSampleTotal: metricSampleTotal ?? metricSamples.length,
    observationCoverage: observationCoverage,
    metricSampleCoverage: metricSampleCoverage,
  );
}

RuntimeObservationView _observation({
  String id = '',
  required String host,
  String state = 'closed',
  String network = '',
  String outbound = 'DIRECT',
  String rule = '',
  List<String>? chain,
  bool suspect = false,
  String reason = '',
  int observedAt = 0,
  int? uploadBytes,
  int? downloadBytes,
}) {
  return RuntimeObservationView(
    id: id,
    state: state,
    network: network,
    host: host,
    destination: '203.0.113.$observedAt:443',
    rule: rule,
    outbound: outbound,
    outboundType: outbound == 'DIRECT' ? 'direct' : 'proxy_group',
    chain: chain ?? [outbound],
    uploadBytes: uploadBytes ?? (suspect ? 512 : 2048),
    downloadBytes: downloadBytes ?? (suspect ? 0 : 4096),
    createdAt: observedAt - 1,
    observedAt: observedAt,
    closedAt: state == 'closed' ? observedAt : 0,
    suspect: suspect,
    reason: reason,
  );
}

MetricSampleView _metricSample({
  required String matchValue,
  required PathRefView path,
  required bool success,
  String failureReason = '',
  int recordedAt = 0,
}) {
  return MetricSampleView(
    matchKind: 'DOMAIN',
    matchValue: matchValue,
    path: path,
    success: success,
    latencyMs: success ? 50 : 0,
    throughputBps: success ? 4096 : 0,
    transferBytes: success ? 8192 : 0,
    failureReason: failureReason,
    recordedAt: recordedAt,
  );
}

DecisionCacheView _decisionCache({
  required String matchValue,
  required PathRefView path,
}) {
  return DecisionCacheView(
    matchKind: 'DOMAIN',
    matchValue: matchValue,
    selectedPath: path,
    strategy: 'manual_order',
    reason: 'learned',
    source: 'runtime',
    sampleCount: 2,
    lastSampleAt: 350,
    confidence: 0.8,
    latencyMs: 0,
    throughputBps: 0,
    successRate: 0,
    expiresAt: 0,
  );
}

RuleOverlayView _ruleOverlay({
  required String id,
  required String kind,
  required String value,
  PathRefView? fixedPath,
}) {
  return RuleOverlayView.fromJson({
    'id': id,
    'enabled': true,
    'kind': kind,
    'value': value,
    'strategy': 'balanced',
    if (fixedPath != null) 'fixed_path': fixedPath.toJson(),
  });
}

PathProbeResultView _pathProbeResult({
  int okCount = 1,
  int failedCount = 1,
  int? pathCountTotal,
  bool pathsTruncated = false,
}) {
  final resultCount = okCount + failedCount;
  return PathProbeResultView.fromJson({
    'url': 'https://blocked.example.com',
    'expected': '200-599',
    'path_count_total': pathCountTotal ?? resultCount,
    'max_paths': resultCount,
    'paths_truncated': pathsTruncated,
    'results': [
      for (var index = 0; index < failedCount; index++)
        {
          'path': {'type': 'direct'},
          'tag': 'direct-$index',
          'ok': false,
          'error': 'timeout',
        },
      for (var index = 0; index < okCount; index++)
        {
          'path': {'type': 'proxy_group', 'name': 'Proxy'},
          'tag': 'Proxy-$index',
          'ok': true,
          'delay_ms': 200,
        },
    ],
  });
}

PathRefView _path({required String type, required String name}) {
  return PathRefView(type: type, name: name);
}

Future<void> _expandConnectionEvidence(WidgetTester tester) async {
  final rows = _runtimeObservationSemanticsFinder();
  for (var index = 0; index < rows.evaluate().length; index++) {
    await tester.ensureVisible(rows.at(index));
    await tester.tap(rows.at(index));
    await tester.pumpAndSettle();
  }
}
