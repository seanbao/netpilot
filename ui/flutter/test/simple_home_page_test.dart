import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/home/current_status_explanation_sheet.dart';
import 'package:netpilot/home/simple_home_page.dart';
import 'package:netpilot/profile/profile_hydration_state.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  for (final language in AppLanguage.values) {
    for (final hydration in [
      const ProfileHydrationState.catalogLoading(attempt: 1),
      ProfileHydrationState.failed(
        attempt: 1,
        failure: ProfileHydrationFailure(
          phase: ProfileHydrationPhase.content,
          cause: StateError('profile content unavailable'),
          stackTrace: StackTrace.empty,
        ),
      ),
      const ProfileHydrationState.noActiveProfile(attempt: 1),
    ]) {
      final t = AppStrings(language);
      final cases = [
        (
          name: 'running',
          status: tunnelStatusFixture(state: TunnelLifecycleStateView.running),
          label: t.disconnect,
        ),
        (
          name: 'starting',
          status: tunnelStatusFixture(state: TunnelLifecycleStateView.starting),
          label: t.cancelConnection,
        ),
        (
          name: 'awaiting authorization',
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.awaitingAuthorization,
          ),
          label: t.cancelConnection,
        ),
        (
          name: 'retained recovery owner',
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.failed,
            session: TunnelSessionCursorView(
              opaqueId: 'retained-session',
              generation: 1,
              revision: 2,
              updatedAt: 1,
            ),
            artifactApply: artifactApplyFixture(
              state: TunnelArtifactApplyStateView.failed,
              recoveryRequired: true,
            ),
          ),
          label: t.recheckStatus,
        ),
        (
          name: 'corrupt recovery owner',
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.failed,
            corruptSnapshot: CorruptTunnelSnapshotView(
              sha256: List.filled(64, 'c').join(),
              sizeBytes: 128,
            ),
          ),
          label: t.recoverTunnelSession,
        ),
      ];
      for (final scenario in cases) {
        testWidgets(
            'profile unavailable keeps ${scenario.name} escape action '
            '${hydration.status.name} ${language.name}', (tester) async {
          var stopCount = 0;
          var startCount = 0;
          await tester.pumpWidget(
            _app(
              _homeWithoutProfile(
                hydration: hydration,
                status: scenario.status,
                onStop: () => stopCount += 1,
                onStart: () => startCount += 1,
              ),
              language: language,
            ),
          );

          final escape =
              find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier);
          expect(escape, findsOneWidget);
          expect(
            find.descendant(of: escape, matching: find.text(scenario.label)),
            findsOneWidget,
          );
          expect(
            find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier),
            findsNothing,
          );
          await tester.ensureVisible(escape);
          await tester.tap(escape);
          expect(stopCount, 1);
          expect(startCount, 0);
          expect(tester.takeException(), isNull);
        });
      }
    }
  }

  testWidgets('profile unavailable disables duplicate Stop until Host settles',
      (tester) async {
    var stopCount = 0;
    const hydration = ProfileHydrationState.catalogLoading(attempt: 1);
    for (final status in [
      tunnelStatusFixture(state: TunnelLifecycleStateView.running),
      tunnelStatusFixture(state: TunnelLifecycleStateView.stopping),
    ]) {
      await tester.pumpWidget(
        _app(
          _homeWithoutProfile(
            hydration: hydration,
            status: status,
            stopInProgress: true,
            onStop: () => stopCount += 1,
          ),
        ),
      );
      final escape =
          find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier);
      expect(escape, findsOneWidget);
      final button = find.descendant(
        of: escape,
        matching: find.byType(OutlinedButton),
      );
      expect(tester.widget<OutlinedButton>(button).onPressed, isNull);
    }
    await tester.pumpWidget(
      _app(
        _homeWithoutProfile(
          hydration: hydration,
          status: TunnelStatusView.stopped(),
          onStop: () => stopCount += 1,
        ),
      ),
    );
    expect(
      find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier),
      findsNothing,
    );
    expect(stopCount, 0);
  });

  testWidgets(
      'profile recovery keeps Stop reachable on compact 2x text screens',
      (tester) async {
    tester.view.physicalSize = const Size(360, 640);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    for (final language in AppLanguage.values) {
      var stopCount = 0;
      await tester.pumpWidget(const SizedBox());
      await tester.pumpWidget(
        _app(
          Builder(
            builder: (context) => MediaQuery(
              data: MediaQuery.of(context).copyWith(
                textScaler: const TextScaler.linear(2),
              ),
              child: _homeWithoutProfile(
                hydration: ProfileHydrationState.failed(
                  attempt: 1,
                  failure: ProfileHydrationFailure(
                    phase: ProfileHydrationPhase.content,
                    cause: StateError('profile content unavailable'),
                    stackTrace: StackTrace.empty,
                  ),
                ),
                status: tunnelStatusFixture(
                  state: TunnelLifecycleStateView.running,
                ),
                onStop: () => stopCount += 1,
              ),
            ),
          ),
          language: language,
        ),
      );
      final escape = find.widgetWithText(
        OutlinedButton,
        AppStrings(language).disconnect,
      );
      await tester.scrollUntilVisible(
        escape,
        200,
        scrollable: find.byType(Scrollable).first,
      );
      await Scrollable.ensureVisible(tester.element(escape), alignment: 0.5);
      await tester.pumpAndSettle();
      expect(find.bySemanticsIdentifier(simpleHomeStopSemanticsIdentifier),
          findsOneWidget);
      await tester.tap(escape);
      expect(stopCount, 1);
      expect(tester.takeException(), isNull);
    }
  });

  testWidgets('open policy picker follows completed catalog loading',
      (tester) async {
    BuiltInPolicyCatalogView? catalog;
    var loading = true;
    late StateSetter update;
    await tester.pumpWidget(
      _app(
        StatefulBuilder(
          builder: (context, setState) {
            update = setState;
            return _homeWithPolicyCatalog(catalog: catalog, loading: loading);
          },
        ),
      ),
    );
    await tester.tap(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
    );
    await tester.pump();
    expect(find.byType(CircularProgressIndicator), findsOneWidget);

    update(() {
      catalog = _catalog;
      loading = false;
    });
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 250));

    final sheet =
        find.bySemanticsIdentifier(simpleHomePolicySheetSemanticsIdentifier);
    expect(
      find.descendant(of: sheet, matching: find.text('稳定优先')),
      findsOneWidget,
    );
    expect(find.byType(CircularProgressIndicator), findsNothing);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'open policy picker recovers from read failure ${language.name}',
        (tester) async {
      final t = AppStrings(language);
      BuiltInPolicyCatalogView? catalog;
      var loading = true;
      var error = '';
      var busy = false;
      var retryCount = 0;
      BuiltInPolicyResolutionView? selected;
      late StateSetter update;
      await tester.pumpWidget(
        _app(
          StatefulBuilder(
            builder: (context, setState) {
              update = setState;
              return _homeWithPolicyCatalog(
                catalog: catalog,
                loading: loading,
                error: error,
                busy: busy,
                onSelect: (value) => selected = value,
                onRefresh: () {
                  retryCount += 1;
                  update(() {
                    loading = true;
                    error = '';
                  });
                },
              );
            },
          ),
          language: language,
        ),
      );
      await tester.tap(
        find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
      );
      await tester.pump();

      update(() {
        loading = false;
        error = 'catalog read failed';
        busy = true;
      });
      await tester.pumpAndSettle();
      expect(find.text(t.strategyUnavailable), findsOneWidget);
      expect(find.text(t.strategyCatalogRetryHint), findsOneWidget);
      final retry = find.widgetWithText(OutlinedButton, t.retry);
      expect(tester.widget<OutlinedButton>(retry).onPressed, isNull);

      update(() => busy = false);
      await tester.pumpAndSettle();
      await tester.tap(retry);
      await tester.pump();
      await tester.pump();
      expect(retryCount, 1);
      expect(find.text(t.strategyLoading), findsOneWidget);
      expect(find.text(t.strategyUnavailable), findsNothing);
      expect(selected, isNull);

      update(() {
        catalog = _catalog;
        loading = false;
      });
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const ValueKey('simple-policy-stable-v1')));
      await tester.pumpAndSettle();
      expect(selected, same(_catalog.policies[1]));
      expect(retryCount, 1);
      expect(
        find.bySemanticsIdentifier(simpleHomePolicySheetSemanticsIdentifier),
        findsNothing,
      );
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('open policy picker blocks stale choices during refresh and busy',
      (tester) async {
    var loading = false;
    var busy = false;
    var selectedCount = 0;
    late StateSetter update;
    await tester.pumpWidget(
      _app(
        StatefulBuilder(
          builder: (context, setState) {
            update = setState;
            return _homeWithPolicyCatalog(
              catalog: _catalog,
              loading: loading,
              busy: busy,
              onSelect: (_) => selectedCount += 1,
            );
          },
        ),
      ),
    );
    await tester.tap(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    final policy = find.byKey(const ValueKey('simple-policy-stable-v1'));
    expect(policy, findsOneWidget);

    update(() => loading = true);
    await tester.pump();
    await tester.pump();
    expect(policy, findsNothing);
    expect(find.text('正在加载策略'), findsOneWidget);

    update(() {
      loading = false;
      busy = true;
    });
    await tester.pumpAndSettle();
    final tile = find.descendant(of: policy, matching: find.byType(ListTile));
    expect(tester.widget<ListTile>(tile).onTap, isNull);
    await tester.tap(policy);
    expect(selectedCount, 0);

    await tester.tap(find.byTooltip('关闭策略选择'));
    await tester.pumpAndSettle();
    update(() => busy = false);
    await tester.pumpAndSettle();
    expect(selectedCount, 0);
    expect(tester.takeException(), isNull);
  });

  for (final change in ['profile', 'content']) {
    testWidgets('open policy picker invalidates changed $change owner',
        (tester) async {
      var profile = _profile;
      var selectedCount = 0;
      late StateSetter update;
      await tester.pumpWidget(
        _app(
          StatefulBuilder(
            builder: (context, setState) {
              update = setState;
              return _homeWithPolicyCatalog(
                profile: profile,
                catalog: _catalog,
                onSelect: (_) => selectedCount += 1,
              );
            },
          ),
        ),
      );
      await tester.tap(
        find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
      );
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('simple-policy-stable-v1')),
          findsOneWidget);

      update(() {
        profile = ProfileView.fromJson({
          'id': change == 'profile' ? 'profile-b' : _profile.id,
          'source_name': 'updated.yaml',
          'content_sha256': change == 'content' ? _policyHash : _profileHash,
        });
      });
      await tester.pumpAndSettle();

      expect(
          find.byKey(const ValueKey('simple-policy-stable-v1')), findsNothing);
      expect(find.text('配置已变化，请关闭此窗口后重新选择策略。'), findsOneWidget);
      await tester.tap(find.byTooltip('关闭策略选择'));
      await tester.pumpAndSettle();
      expect(selectedCount, 0);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets(
      'simple home exposes one profile entry and opens policies on demand', (
    tester,
  ) async {
    BuiltInPolicyResolutionView? selected;
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary, _summaryB],
          runtimeConfig: _runtime,
          policyCatalog: _fullCatalog,
          policyCatalogLoading: false,
          policyCatalogError: '',
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: NotificationPermissionView(
            granted: true,
            required: true,
            requested: true,
          ),
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onSelectPolicy: (value) => selected = value,
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    expect(
      find.bySemanticsIdentifier(simpleHomeCurrentProfileSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.byType(DropdownButtonFormField<String>), findsNothing);
    expect(find.text('通知权限已就绪'), findsNothing);
    expect(
      find.byKey(const ValueKey('simple-policy-smart-balanced-v1')),
      findsNothing,
    );
    expect(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
      findsOneWidget,
    );

    await tester.tap(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
    );
    await tester.pumpAndSettle();

    expect(
      find.bySemanticsIdentifier(simpleHomePolicySheetSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('智能均衡'), findsNWidgets(2));
    expect(find.text('低延迟'), findsOneWidget);
    expect(find.text('稳定优先'), findsOneWidget);
    await tester.tap(find.text('稳定优先'));
    await tester.pumpAndSettle();
    expect(selected?.ref.id, 'stable-v1');
    expect(
      find.bySemanticsIdentifier(simpleHomePolicySheetSemanticsIdentifier),
      findsNothing,
    );
  });

  testWidgets(
      'simple home uses a concise profile name and opens canonical details', (
    tester,
  ) async {
    var openedProfiles = false;
    final technicalProfile = ProfileView(
      id: _profile.id,
      sourceName: 'netpilot-l4b-api29.yaml.txt',
      configHash: _profile.configHash,
      engine: _profile.engine,
      nodes: _profile.nodes,
      proxyGroups: _profile.proxyGroups,
      rules: _profile.rules,
      warnings: _profile.warnings,
      contentSizeBytes: _profile.contentSizeBytes,
      contentSha256: _profile.contentSha256,
    );
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: technicalProfile,
          profiles: [_summary],
          runtimeConfig: _runtime,
          policyCatalog: _catalog,
          policyCatalogLoading: false,
          policyCatalogError: '',
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: null,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onSelectPolicy: (_) {},
          onOpenProfiles: () => openedProfiles = true,
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    final profileCard =
        find.bySemanticsIdentifier(simpleHomeCurrentProfileSemanticsIdentifier);
    expect(
      find.descendant(
        of: profileCard,
        matching: find.text('netpilot-l4b-api29'),
      ),
      findsOneWidget,
    );
    expect(find.text('netpilot-l4b-api29.yaml.txt'), findsNothing);
    expect(
      find.descendant(
        of: profileCard,
        matching: find.text('当前使用 · 0 节点 · 0 静态规则'),
      ),
      findsOneWidget,
    );

    await tester.tap(profileCard);
    expect(openedProfiles, isTrue);
  });

  testWidgets(
      'simple home renders Core catalog and selects an applicable policy', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    BuiltInPolicyResolutionView? selected;
    var started = false;
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary],
          runtimeConfig: _runtime,
          policyCatalog: _catalog,
          policyCatalogLoading: false,
          policyCatalogError: '',
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: NotificationPermissionView(
            granted: true,
            required: true,
            requested: true,
          ),
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onSelectPolicy: (value) => selected = value,
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () => started = true,
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    final status =
        find.bySemanticsIdentifier(simpleHomeStatusSemanticsIdentifier);
    expect(status, findsOneWidget);
    expect(
      find.bySemanticsIdentifier('netpilot.home.health'),
      findsNothing,
    );
    expect(
      find.descendant(
        of: status,
        matching: find.text('配置已就绪，连接后检查网络状态'),
      ),
      findsOneWidget,
    );
    expect(find.text('智能均衡'), findsOneWidget);
    expect(find.text('自动选路：连接后生成选路方案'), findsNothing);
    expect(
      find.text(
        '介入范围：具体 YAML 规则保持原出口；仅最后 MATCH 兜底或未匹配的新连接可自动选路',
      ),
      findsOneWidget,
    );
    expect(find.textContaining('方案版本'), findsNothing);
    expect(
      find.byKey(const ValueKey('simple-policy-smart-balanced-v1')),
      findsNothing,
    );
    expect(find.text('稳定优先'), findsNothing);
    expect(find.textContaining('TTL'), findsNothing);
    expect(
      find.bySemanticsIdentifier(
          simpleHomeStatusExplanationSemanticsIdentifier),
      findsOneWidget,
    );
    await tester.tap(
      find.bySemanticsIdentifier(
          simpleHomeStatusExplanationSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    expect(
      find.bySemanticsIdentifier(currentStatusExplanationSemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('当前状态说明'), findsOneWidget);
    expect(find.textContaining('已准备 · 配置已就绪'), findsOneWidget);
    expect(find.textContaining('Android 当前确认 VPN 已停止'), findsOneWidget);
    expect(
      find.text('具体 YAML 规则保持原出口；仅最后 MATCH 兜底或未匹配的新连接可自动选路'),
      findsOneWidget,
    );
    expect(find.textContaining('均只影响新连接'), findsOneWidget);
    expect(find.textContaining('再用实际访问验证'), findsOneWidget);
    final primaryStatusAction = find.bySemanticsIdentifier(
      currentStatusExplanationPrimaryActionSemanticsIdentifier,
    );
    await tester.ensureVisible(primaryStatusAction);
    await tester.tap(primaryStatusAction);
    await tester.pumpAndSettle();
    expect(started, isTrue);
    expect(
      find.bySemanticsIdentifier(currentStatusExplanationSemanticsIdentifier),
      findsNothing,
    );
    await tester.tap(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    expect(find.text('智能均衡'), findsNWidgets(2));
    expect(find.text('稳定优先'), findsOneWidget);
    expect(find.text('需在高级模式选择路径'), findsOneWidget);
    await tester.tap(find.text('稳定优先'));
    await tester.pumpAndSettle();
    expect(selected?.ref.id, 'stable-v1');
    expect(tester.takeException(), isNull);
  });

  testWidgets('simple home makes YAML-only mode explicit', (tester) async {
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary],
          runtimeConfig: _runtime,
          policyCatalog: _catalog,
          policyCatalogLoading: false,
          policyCatalogError: '',
          tunnelStatus: _runningStatus(),
          notificationPermission: null,
          smartRouting: false,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onSelectPolicy: (_) {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    expect(find.text('自动选路：已关闭，仅执行导入 YAML'), findsNothing);
    expect(find.text('介入范围：关闭，仅执行导入 YAML'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(simpleHomeRouteSummarySemanticsIdentifier),
      findsNothing,
    );
  });

  testWidgets('simple home identifies custom policy and opens its details', (
    tester,
  ) async {
    var opened = false;
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary],
          runtimeConfig: _customRuntime,
          policyCatalog: _catalog,
          policyCatalogLoading: false,
          policyCatalogError: '',
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: null,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onSelectPolicy: (_) {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
          onOpenPolicy: () => opened = true,
        ),
      ),
    );

    expect(
      find.bySemanticsIdentifier(simpleHomeCurrentPolicySemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('自定义策略'), findsOneWidget);
    expect(find.text('高级策略参数已经单独调整'), findsOneWidget);
    expect(find.byIcon(Icons.check_circle), findsNothing);

    await tester.tap(find.text('查看策略'));
    expect(opened, isTrue);
  });

  testWidgets('simple home keeps recovery detail inside the merged status hero',
      (tester) async {
    var openedDiagnostics = false;
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary],
          runtimeConfig: _runtime,
          policyCatalog: _catalog,
          policyCatalogLoading: false,
          policyCatalogError: '',
          tunnelStatus: TunnelStatusView.failed('synthetic failure'),
          notificationPermission: null,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onSelectPolicy: (_) {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () => openedDiagnostics = true,
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    final status =
        find.bySemanticsIdentifier(simpleHomeStatusSemanticsIdentifier);
    expect(
      find.descendant(
        of: status,
        matching: find.text('连接出现问题；可重试或进入高级诊断'),
      ),
      findsOneWidget,
    );
    expect(
      find.descendant(of: status, matching: find.text('诊断')),
      findsOneWidget,
    );
    await tester.tap(find.descendant(of: status, matching: find.text('诊断')));
    expect(openedDiagnostics, isTrue);
  });

  testWidgets('simple home shows an authoritative ordinary route summary', (
    tester,
  ) async {
    var openedPolicy = false;
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(
      MediaQuery(
        data: const MediaQueryData(textScaler: TextScaler.linear(2)),
        child: _app(
          SimpleHomePage(
            profile: _profile,
            profiles: [_summary],
            runtimeConfig: _runtime,
            policyCatalog: _catalog,
            policyCatalogLoading: false,
            policyCatalogError: '',
            tunnelStatus: _runningStatus(),
            notificationPermission: null,
            busy: false,
            stopInProgress: false,
            failureResolutionInProgress: false,
            onImport: () {},
            onSelectProfile: (_) {},
            onSelectPolicy: (_) {},
            onOpenProfiles: () {},
            onOpenDiagnostics: () {},
            onStart: () {},
            onStop: () {},
            onOpenSystemSettings: () {},
            onOpenPolicy: () => openedPolicy = true,
          ),
        ),
      ),
    );

    expect(
      find.bySemanticsIdentifier(simpleHomeRouteSummarySemanticsIdentifier),
      findsOneWidget,
    );
    expect(find.text('新连接首选：AUTO · 备用：直连'), findsOneWidget);
    expect(find.text('选择原因：综合当前速度与可用性'), findsOneWidget);
    final policyCard = find.descendant(
      of: find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
      matching: find.byType(Card),
    );
    final routeCard = find.descendant(
      of: find.bySemanticsIdentifier(simpleHomeRouteSummarySemanticsIdentifier),
      matching: find.byType(Card),
    );
    expect(policyCard, findsOneWidget);
    expect(routeCard, findsOneWidget);
    expect(
        policyCard.evaluate().single, isNot(same(routeCard.evaluate().single)));
    final routeSummary =
        find.bySemanticsIdentifier(simpleHomeRouteSummarySemanticsIdentifier);
    await tester.ensureVisible(routeSummary);
    await tester.tap(routeSummary);
    expect(openedPolicy, isTrue);
    expect(find.textContaining('方案版本'), findsNothing);
    expect(find.textContaining('适用网络标识'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('simple home exposes sync action when policy truth is missing', (
    tester,
  ) async {
    var refreshed = false;
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary],
          runtimeConfig: _runtimeWithoutRoutingPolicy,
          policyCatalog: _catalog,
          policyCatalogLoading: false,
          policyCatalogError: '',
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: null,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onSelectPolicy: (_) {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
          onRefreshPolicy: () => refreshed = true,
        ),
      ),
    );

    expect(find.text('当前策略待同步'), findsOneWidget);
    expect(find.text('暂时无法确认当前策略，重新同步后再选择'), findsOneWidget);
    await tester.tap(find.text('重新同步'));
    expect(refreshed, isTrue);
  });

  testWidgets('simple home remains usable at 2x text scale', (tester) async {
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(
      MediaQuery(
        data: const MediaQueryData(textScaler: TextScaler.linear(2)),
        child: _app(
          SimpleHomePage(
            profile: null,
            profiles: const [],
            runtimeConfig: null,
            policyCatalog: null,
            policyCatalogLoading: false,
            policyCatalogError: '',
            tunnelStatus: TunnelStatusView.stopped(),
            notificationPermission: null,
            busy: false,
            stopInProgress: false,
            failureResolutionInProgress: false,
            onImport: () {},
            onSelectProfile: (_) {},
            onSelectPolicy: (_) {},
            onOpenProfiles: () {},
            onOpenDiagnostics: () {},
            onStart: () {},
            onStop: () {},
            onOpenSystemSettings: () {},
          ),
        ),
      ),
    );
    expect(find.text('选择 YAML 文件'), findsOneWidget);
    expect(
      find.bySemanticsIdentifier(
        simpleHomePickProfileFileSemanticsIdentifier,
      ),
      findsOneWidget,
    );
    expect(find.textContaining('配置可以由企业网络管理员提供'), findsOneWidget);
    expect(find.text('打开高级工作区'), findsNothing);
    expect(find.text('控制'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'unknown profile authority never masquerades as an empty first-run catalog',
      (tester) async {
    var retried = false;
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: null,
          profiles: const [],
          runtimeConfig: null,
          policyCatalog: null,
          policyCatalogLoading: false,
          policyCatalogError: '',
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: null,
          busy: true,
          stopInProgress: false,
          failureResolutionInProgress: false,
          profileHydration: ProfileHydrationState.failed(
            attempt: 1,
            failure: ProfileHydrationFailure(
              phase: ProfileHydrationPhase.catalog,
              cause: StateError('platform bootstrap unavailable'),
              stackTrace: StackTrace.empty,
            ),
          ),
          onRetryProfileHydration: () => retried = true,
          onImport: () {},
          onSelectProfile: (_) {},
          onSelectPolicy: (_) {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    expect(find.text('暂时无法读取已保存配置'), findsOneWidget);
    expect(find.textContaining('不会把它当作未导入'), findsOneWidget);
    expect(find.text('选择 YAML 文件'), findsNothing);
    expect(
      find.bySemanticsIdentifier(simpleHomePickProfileFileSemanticsIdentifier),
      findsNothing,
    );
    await tester.tap(find.text('重试恢复'));
    expect(retried, isTrue);
  });

  testWidgets('simple home keeps the primary action above collapsed extras', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(
      _app(
        SimpleHomePage(
          profile: _profile,
          profiles: [_summary],
          runtimeConfig: _runtime,
          policyCatalog: _fullCatalog,
          policyCatalogLoading: false,
          policyCatalogError: '',
          tunnelStatus: TunnelStatusView.stopped(),
          notificationPermission: null,
          busy: false,
          stopInProgress: false,
          failureResolutionInProgress: false,
          onImport: () {},
          onSelectProfile: (_) {},
          onSelectPolicy: (_) {},
          onOpenProfiles: () {},
          onOpenDiagnostics: () {},
          onStart: () {},
          onStop: () {},
          onOpenSystemSettings: () {},
        ),
      ),
    );

    expect(
      find.byKey(const ValueKey('simple-policy-smart-balanced-v1')),
      findsNothing,
    );
    expect(find.text('低延迟'), findsNothing);
    expect(find.text('稳定优先'), findsNothing);
    expect(find.text('大流量'), findsNothing);
    expect(
      tester
          .getRect(
            find.bySemanticsIdentifier(simpleHomeStartSemanticsIdentifier),
          )
          .bottom,
      lessThanOrEqualTo(800),
    );

    await tester.tap(
      find.bySemanticsIdentifier(simpleHomePolicyPickerSemanticsIdentifier),
    );
    await tester.pumpAndSettle();
    expect(find.text('智能均衡'), findsNWidgets(2));
    expect(find.text('低延迟'), findsOneWidget);
    expect(find.text('稳定优先'), findsOneWidget);
    expect(find.text('大流量'), findsNothing);
    expect(find.text('更多策略（3）'), findsOneWidget);
    await tester.ensureVisible(find.text('更多策略（3）'));
    await tester.tap(find.text('更多策略（3）'));
    await tester.pumpAndSettle();
    expect(find.text('大流量'), findsOneWidget);
    expect(find.text('收起更多策略'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}

Widget _app(Widget child, {AppLanguage language = AppLanguage.zh}) =>
    AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(home: Scaffold(body: child)),
    );

Widget _homeWithoutProfile({
  required ProfileHydrationState hydration,
  required TunnelStatusView status,
  required VoidCallback onStop,
  VoidCallback? onStart,
  bool stopInProgress = false,
}) =>
    SimpleHomePage(
      profile: null,
      profiles: const [],
      runtimeConfig: null,
      policyCatalog: null,
      policyCatalogLoading: false,
      policyCatalogError: '',
      tunnelStatus: status,
      notificationPermission: null,
      profileHydration: hydration,
      busy: true,
      stopInProgress: stopInProgress,
      failureResolutionInProgress: false,
      onImport: () {},
      onSelectProfile: (_) {},
      onSelectPolicy: (_) {},
      onOpenProfiles: () {},
      onOpenDiagnostics: () {},
      onStart: onStart ?? () {},
      onStop: onStop,
      onOpenSystemSettings: () {},
    );

Widget _homeWithPolicyCatalog({
  required BuiltInPolicyCatalogView? catalog,
  ProfileView? profile,
  bool loading = false,
  String error = '',
  bool busy = false,
  ValueChanged<BuiltInPolicyResolutionView>? onSelect,
  VoidCallback? onRefresh,
}) =>
    SimpleHomePage(
      profile: profile ?? _profile,
      profiles: [_summary],
      runtimeConfig: _runtime,
      policyCatalog: catalog,
      policyCatalogLoading: loading,
      policyCatalogError: error,
      onRefreshPolicyCatalog: onRefresh,
      tunnelStatus: TunnelStatusView.stopped(),
      notificationPermission: null,
      busy: busy,
      stopInProgress: false,
      failureResolutionInProgress: false,
      onImport: () {},
      onSelectProfile: (_) {},
      onSelectPolicy: onSelect ?? (_) {},
      onOpenProfiles: () {},
      onOpenDiagnostics: () {},
      onStart: () {},
      onStop: () {},
      onOpenSystemSettings: () {},
    );

const _profileHash =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const _policyHash =
    'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb';

final _profile = ProfileView(
  id: 'profile-a',
  sourceName: 'home.yaml',
  configHash: 'config',
  engine: 'mihomo',
  nodes: const [],
  proxyGroups: const [],
  rules: const [],
  warnings: const [],
  contentSizeBytes: 10,
  contentSha256: _profileHash,
);

final _summary = ProfileSummaryView(
  id: 'profile-a',
  sourceName: 'home.yaml',
  engine: 'mihomo',
  configHash: 'config',
  importedAt: 1,
  updatedAt: 1,
  contentSizeBytes: 10,
  contentSha256: _profileHash,
  nodeCount: 0,
  proxyGroupCount: 0,
  ruleCount: 0,
  warningCount: 0,
  active: true,
);

final _summaryB = ProfileSummaryView(
  id: 'profile-b',
  sourceName: 'backup.yaml',
  engine: 'mihomo',
  configHash: 'config-b',
  importedAt: 1,
  updatedAt: 1,
  contentSizeBytes: 10,
  contentSha256:
      'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
  nodeCount: 0,
  proxyGroupCount: 0,
  ruleCount: 0,
  warningCount: 0,
  active: false,
);

final _policy = RuntimePolicyView(
  enabled: true,
  candidatePaths: [PathRefView(type: 'direct', name: '')],
  strategy: 'balanced',
  logLevel: 'error',
  cacheTtlSeconds: 604800,
  suspectThreshold: 2,
  probeTimeoutMs: 5000,
  probeExpected: 'auto',
  bandwidthBytes: 524288,
);

RoutingPolicyBundleView _bundle(String id, String strategy) =>
    RoutingPolicyBundleView(
      profileId: 'profile-a',
      mode: RoutingPolicyModeView.builtIn,
      builtIn: BuiltInPolicyRefView(id: id, version: 1),
      runtimePolicy: _policy.copyWith(strategy: strategy),
      dynamicRulesEnabled: true,
      policySha256: _policyHash,
      resolvedProfileContentSha256: _profileHash,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      issues: const [],
      migrationState: RoutingPolicyMigrationStateView.adopted,
    );

final _runtime = RuntimeConfigView(
  profileId: 'profile-a',
  stateVersion: CoreStateVersionView(
    lineage: 's1:11111111111111111111111111111111',
    generation: 7,
  ),
  runtimePolicy: _policy,
  routingPolicy: _bundle('smart-balanced-v1', 'balanced'),
  adaptiveRoutingPolicy: AdaptiveRoutingPolicySummaryView(
    schemaVersion: 1,
    canonicalPolicySha256:
        'sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff',
    adaptiveScope: AdaptiveRoutingScopeView.fallbackOnly,
    enforcementMode: AdaptiveRoutingEnforcementModeView.enforce,
    optimizationEnabled: true,
    allowedPathCount: 1,
    directAllowed: true,
    proxyAllowed: false,
    connectionFallbackEnabled: false,
    maxParallelAttempts: 1,
  ),
  adaptiveRoutingMigration: AdaptiveRoutingMigrationPreviewView(
    state: AdaptiveRoutingMigrationStateView.notRequired,
    sourceModelVersion: 2,
    targetModelVersion: 2,
    currentCanonicalPolicySha256:
        'sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff',
    targetCanonicalPolicySha256:
        'sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff',
    behaviorEquivalent: true,
  ),
  availablePaths: [PathRefView(type: 'direct', name: '')],
  ruleOverlays: const [],
  decisionCache: const [],
  observations: const [],
  observationTotal: 0,
  metricSamples: const [],
  metricSampleTotal: 0,
);

final _customPolicy = _policy.copyWith(strategy: 'manual_order');

final _customRuntime = _runtime.copyWith(
  runtimePolicy: _customPolicy,
  routingPolicy: RoutingPolicyBundleView(
    profileId: 'profile-a',
    mode: RoutingPolicyModeView.custom,
    runtimePolicy: _customPolicy,
    dynamicRulesEnabled: true,
    policySha256:
        'sha256:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee',
    resolvedProfileContentSha256: _profileHash,
    compatibility: RoutingPolicyCompatibilityView.applicable,
    issues: const [],
    migrationState: RoutingPolicyMigrationStateView.adopted,
  ),
);

final _runtimeWithoutRoutingPolicy = RuntimeConfigView.fromJson({
  'profile_id': 'profile-a',
  'state_version': const {
    'lineage': 's1:11111111111111111111111111111111',
    'generation': 7,
  },
  'runtime_policy': const {
    'enabled': true,
    'strategy': 'balanced',
    'candidate_paths': [
      {'type': 'direct'},
    ],
  },
  'available_paths': const [
    {'type': 'direct'},
  ],
});

TunnelStatusView _runningStatus() => TunnelStatusView(
      lifecycle: const TunnelLifecycleView(
        state: TunnelLifecycleStateView.running,
        session: TunnelSessionIdentityView.absent(),
        artifactApply: TunnelArtifactApplyView.notRequired(),
      ),
      runtime: TunnelRuntimeView(
        transition: const TunnelTransitionView(
          phase: TunnelTransitionPhaseView.idle,
        ),
        monitor: RuntimeMonitorStatusView(
          connectionState: RuntimeMonitorConnectionStateView.connected,
          adaptiveRoutePlanRefreshState:
              AdaptiveRoutePlanRefreshStateView.ready,
          adaptiveRoutePlan: AdaptiveRoutePlanStatusView(
            installed: true,
            profileId: 'profile-a',
            profileContentSha256: _profileHash,
            canonicalPolicySha256:
                'sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff',
            networkContextId: 'network:opaque',
            generation: 9,
            planCount: 1,
            droppedPlanCount: 0,
            primary: const AdaptiveRoutePathView(
              type: 'proxy_group',
              name: 'AUTO',
            ),
            secondary: const AdaptiveRoutePathView(type: 'direct', name: ''),
            confidenceBps: 8000,
            validUntilUnixMs: DateTime.now().millisecondsSinceEpoch + 60 * 1000,
            hedgeDelayMs: 350,
            eligibleCandidateCount: 2,
            constraintClass: AdaptiveRouteConstraintClassView.fallback,
            constraintSource: AdaptiveRouteConstraintSourceView.profileFallback,
            enforcementMode: AdaptiveRouteEnforcementModeView.enforce,
            reason: AdaptiveRoutePlanReasonView.highestWeightedScore,
          ),
        ),
      ),
    );

final _catalog = BuiltInPolicyCatalogView(
  profileId: 'profile-a',
  profileContentSha256: _profileHash,
  stateVersion: CoreStateVersionView(
    lineage: 's1:11111111111111111111111111111111',
    generation: 7,
  ),
  catalogSha256:
      'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
  policies: [
    BuiltInPolicyResolutionView(
      ref: const BuiltInPolicyRefView(id: 'smart-balanced-v1', version: 1),
      displayNameKey: 'policy.smart_balanced.name',
      descriptionKey: 'policy.smart_balanced.description',
      iconKey: 'sparkles',
      displayOrder: 1,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      resolved: _bundle('smart-balanced-v1', 'balanced'),
      issues: const [],
      requiresProxyPathSelection: false,
    ),
    BuiltInPolicyResolutionView(
      ref: const BuiltInPolicyRefView(id: 'stable-v1', version: 1),
      displayNameKey: 'policy.stable.name',
      descriptionKey: 'policy.stable.description',
      iconKey: 'stable',
      displayOrder: 2,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      resolved: _bundle('stable-v1', 'sticky'),
      issues: const [],
      requiresProxyPathSelection: false,
    ),
    BuiltInPolicyResolutionView(
      ref: const BuiltInPolicyRefView(id: 'proxy-first-v1', version: 1),
      displayNameKey: 'policy.proxy_first.name',
      descriptionKey: 'policy.proxy_first.description',
      iconKey: 'proxy_first',
      displayOrder: 3,
      compatibility: RoutingPolicyCompatibilityView.needsPathSelection,
      issues: const [
        RoutingPolicyIssueView(
          code: 'routing_policy.proxy_path_required',
          messageKey: 'policy.issue.proxy_path_required',
          field: 'selected_proxy_path',
        ),
      ],
      requiresProxyPathSelection: true,
    ),
  ],
);

BuiltInPolicyResolutionView _applicablePolicy(
  String id,
  String strategy,
  int displayOrder,
) =>
    BuiltInPolicyResolutionView(
      ref: BuiltInPolicyRefView(id: id, version: 1),
      displayNameKey: 'policy.$id.name',
      descriptionKey: 'policy.$id.description',
      iconKey: id,
      displayOrder: displayOrder,
      compatibility: RoutingPolicyCompatibilityView.applicable,
      resolved: _bundle(id, strategy),
      issues: const [],
      requiresProxyPathSelection: false,
    );

final _fullCatalog = BuiltInPolicyCatalogView(
  profileId: 'profile-a',
  profileContentSha256: _profileHash,
  stateVersion: CoreStateVersionView(
    lineage: 's1:11111111111111111111111111111111',
    generation: 7,
  ),
  catalogSha256:
      'sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd',
  policies: [
    _applicablePolicy('smart-balanced-v1', 'balanced', 1),
    _applicablePolicy('low-latency-v1', 'latency_first', 2),
    _applicablePolicy('stable-v1', 'sticky', 3),
    _applicablePolicy('large-transfer-v1', 'bandwidth_first', 4),
    _applicablePolicy('direct-first-v1', 'manual_order', 5),
    _applicablePolicy('proxy-first-v1', 'manual_order', 6),
  ],
);
