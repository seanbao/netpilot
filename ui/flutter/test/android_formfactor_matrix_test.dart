import 'dart:convert';
import 'dart:io';
import 'dart:ui' show SemanticsAction, Tristate;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/access_path_map.dart';
import 'package:netpilot/activity/enhancement_target_cache_page.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/target_evidence_page.dart';
import 'package:netpilot/activity/target_verification_page.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_scope/app_vpn_scope_page.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_enhancement_target_cache.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/config/config_widgets.dart';
import 'package:netpilot/design/connection_controls.dart';
import 'package:netpilot/diagnostics/diagnostics_page.dart';
import 'package:netpilot/home/app_settings_sheet.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_live_connections.dart';
import 'package:netpilot/home/home_screen.dart';
import 'package:netpilot/home/home_selector_selection_result.dart';
import 'package:netpilot/home/home_shell.dart';
import 'package:netpilot/home/home_traffic_overview.dart';
import 'package:netpilot/home/ordinary_traffic_entry.dart';
import 'package:netpilot/home/simple_home_page.dart';
import 'package:netpilot/profile/profile_lifecycle_page.dart';
import 'package:netpilot/rules/enhancement_grants_page.dart';
import 'package:netpilot/rules/rule_overlay_dialog.dart';

import 'enhancement_grants_page_test.dart' as grants;
import 'home_traffic_overview_test.dart' show trafficOwner, trafficSnapshot;
import 'support/control_v1_test_support.dart';
import 'support/enhancement_cache_fixtures.dart';
import 'support/product_test_fonts.dart';
import 'support/selector_group_fixtures.dart';
import 'support/target_evidence_fixtures.dart';
import 'support/tunnel_status_fixtures.dart';
import 'target_enhancement_grant_test.dart' as target_grants;
import 'target_transfer_control_page_test.dart' as transfer;
import 'target_transfer_control_test.dart' show TransferFixtureClient;
import 'target_verification_page_test.dart' show QUICPageHost;

const _sizes = [Size(360, 780), Size(760, 840), Size(1070, 760)];
Finder _key(String name) => find.byKey(ValueKey(name));
Finder _id(String name) => find.bySemanticsIdentifier(name);
void _noop() {}

final _owner = trafficOwner('8');
final _profile = ProfileView(
  id: _owner.profileId,
  sourceName: 'Daily.yaml',
  configHash: 'preview',
  engine: 'mihomo',
  nodes: const [],
  rules: const [],
  warnings: const [],
  proxyGroups: [selectorFixtureGroup],
);
final _running = tunnelStatusFixture(
  state: TunnelLifecycleStateView.running,
  profileId: _profile.id,
  hostRuntimeActive: true,
  ingressActive: true,
  controlEndpointActive: true,
  nativeOwnerConfirmed: true,
);

Widget _controls(BuildContext context,
        {required bool compact, required bool localOperationInProgress}) =>
    ConnectionControlBar(
        profile: _profile,
        tunnelStatus: _running,
        compact: compact,
        busy: localOperationInProgress,
        stopInProgress: false,
        failureResolutionInProgress: false,
        onStartTunnel: _noop,
        onRunSecondaryTunnelAction: _noop);

class _Screen {
  _Screen(this.tester, this.size, this.language, this.scale) {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = size;
    addTearDown(tester.view.reset);
  }

  final WidgetTester tester;
  final Size size;
  final AppLanguage language;
  final double scale;
  String s(String zh, String en) => language == AppLanguage.zh ? zh : en;
  AppStrings get strings => AppStrings(language);

  Future<void> show(Widget page) async {
    await tester.pumpWidget(AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        key: ObjectKey(page),
        theme: NetPilotTheme.data(),
        locale: Locale(language.code),
        supportedLocales: const [Locale('zh'), Locale('en')],
        localizationsDelegates: GlobalMaterialLocalizations.delegates,
        builder: (context, child) => MediaQuery(
          data: MediaQuery.of(context).copyWith(
              textScaler: TextScaler.linear(scale), disableAnimations: true),
          child: child!,
        ),
        home: page,
      ),
    ));
    await tester.pumpAndSettle();
  }

  Future<void> audit(String surface) async {
    expect(tester.takeException(), isNull, reason: surface);
    await expectLater(tester, meetsGuideline(androidTapTargetGuideline),
        reason: surface);
    await expectLater(tester, meetsGuideline(labeledTapTargetGuideline),
        reason: surface);
    final clipped = <String>[];
    for (final element in find.byType(RichText).evaluate()) {
      final paragraph = element.renderObject as RenderParagraph;
      if (paragraph.hasSize &&
          paragraph.didExceedMaxLines &&
          ModalRoute.isCurrentOf(element) != false) {
        clipped.add(paragraph.text.toPlainText());
      }
    }
    expect(clipped, isEmpty, reason: surface);
  }

  Future<void> reveal(Finder finder, {Finder? scroll}) async {
    if (finder.evaluate().isEmpty && scroll != null) {
      await tester.scrollUntilVisible(finder, 240, scrollable: scroll);
    }
    expect(finder, findsOneWidget);
    await Scrollable.ensureVisible(tester.element(finder), alignment: .5);
    await tester.pumpAndSettle();
  }

  Future<void> tap(Finder finder, {Finder? scroll}) async {
    await reveal(finder, scroll: scroll);
    expect(finder.hitTestable(), findsOneWidget);
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  RenderParagraph whole(Finder finder) {
    expect(finder, findsOneWidget);
    final richText =
        find.descendant(of: finder, matching: find.byType(RichText));
    final paragraph = tester.renderObject<RenderParagraph>(richText);
    expect(paragraph.didExceedMaxLines, isFalse, reason: finder.toString());
    expect(paragraph.size.isEmpty, isFalse, reason: finder.toString());
    return paragraph;
  }

  SemanticsNode action(Finder finder, {String? label, bool enabled = true}) {
    final rect = tester.getRect(finder);
    expect(finder.hitTestable(), findsOneWidget, reason: '$finder at $rect');
    final visible = Rect.fromLTRB(
        0, 0, size.width, size.height - tester.view.viewInsets.bottom);
    expect(rect.intersect(visible), rect, reason: finder.toString());
    final owner = tester.getSemantics(finder);
    Iterable<SemanticsNode> descendants(SemanticsNode node) sync* {
      yield node;
      for (final child in node
          .debugListChildrenInOrder(DebugSemanticsDumpOrder.traversalOrder)) {
        yield* descendants(child);
      }
    }

    final actions = descendants(owner)
        .where((n) =>
            !n.isMergedIntoParent &&
            (label == null || n.getSemanticsData().label.contains(label)) &&
            (enabled
                ? n.getSemanticsData().hasAction(SemanticsAction.tap)
                : n.flagsCollection.isEnabled == Tristate.isFalse))
        .toList();
    expect(actions, hasLength(1), reason: '$finder ($label)');
    final node = actions.single;
    expect(node.rect.width, greaterThanOrEqualTo(48),
        reason: finder.toString());
    expect(node.rect.height, greaterThanOrEqualTo(48),
        reason: finder.toString());
    expect(node.getSemanticsData().hasAction(SemanticsAction.tap), enabled,
        reason: finder.toString());
    if (!enabled) expect(node.flagsCollection.isEnabled, Tristate.isFalse);
    return node;
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadProductTestFonts);
  for (final scale in [1.0, 1.2, 1.3]) {
    testWidgets('English toolbar labels fit on one line at ${scale}x',
        (tester) async {
      final screen =
          _Screen(tester, const Size(838, 840), AppLanguage.en, scale);
      for (final route in [
        HomeRoute.home,
        HomeRoute.activity,
        HomeRoute.advancedProfiles
      ]) {
        await screen.show(HomeShell(
          route: route,
          operation: const UiOperationState.idle(),
          onRouteSelected: (_) {},
          page: const SizedBox.expand(),
        ));
        for (final label in ['Connect', 'Access', 'Setup']) {
          final paragraph = screen.whole(find.text(label));
          final boxes = paragraph.getBoxesForSelection(
              TextSelection(baseOffset: 0, extentOffset: label.length));
          expect(boxes, hasLength(1), reason: '$label at ${scale}x on $route');
          expect(boxes.single.left, greaterThanOrEqualTo(-0.001));
          expect(boxes.single.right,
              lessThanOrEqualTo(paragraph.size.width + 0.001));
        }
        final pane = _key('home-workspace-body');
        final paneWidth = tester.getSize(pane).width;
        expect(paneWidth, screen.size.width);
        expect(
            TargetEvidencePage.supportsInlineDetail(
                tester.element(pane), paneWidth),
            isTrue,
            reason:
                'The split decision must use the full width under the toolbar');
      }
    });
  }
  for (final size in _sizes) {
    for (final language in AppLanguage.values) {
      for (final scale in [1.0, if (size.width == 360) 1.2, 1.3]) {
        for (final (name, exercise) in [
          ('Home and selector', _home),
          ('Access and HTTP/3', _access),
          ('Learning history', _learning),
          ('Permissions', _permissions),
          ('Configuration and diagnostics', _configuration),
        ]) {
          testWidgets(
              '$name ${size.width.toInt()}x${size.height.toInt()} ${language.name} ${scale}x',
              (tester) => exercise(_Screen(tester, size, language, scale)));
        }
      }
    }
  }
}

Future<void> _home(_Screen m) async {
  final runtime = trafficSnapshot(_owner, const [
    (
      host: 'news.example',
      exit: 'Gateway',
      sent: 20,
      received: 4096,
      concern: false,
      probe: false
    ),
  ]);
  var starts = 0, stops = 0;
  Widget page(TunnelStatusView status) {
    final connected =
        status.lifecycle.state == TunnelLifecycleStateView.running;
    return Scaffold(
        body: ConnectionControlsScope(
      controlsBuilder: _controls,
      child: SimpleHomePage(
        profile: _profile,
        profiles: const [],
        runtimeConfig: runtime,
        tunnelStatus: status,
        notificationPermission: null,
        busy: false,
        stopInProgress: false,
        failureResolutionInProgress: false,
        onImport: _noop,
        onSelectProfile: (_) {},
        onOpenPolicy: _noop,
        onOpenProfiles: _noop,
        onOpenDiagnostics: _noop,
        onOpenActivity: _noop,
        onStart: () => starts++,
        onStop: () => stops++,
        onOpenSystemSettings: _noop,
        networkWorkspaceActive: connected,
        stoppedSelectorGroups: connected ? const [] : [selectorFixtureGroup],
        trafficOverview: !connected
            ? null
            : HomeTrafficOverview(
                owner: _owner,
                profile: _profile,
                minimumStateVersion: runtime.stateVersion,
                liveWorkspace: true,
                read: (_) async => runtime,
                onSelectGroupMember: (action,
                        {required closeExistingConnections}) async =>
                    HomeSelectorSelectionResult.confirmed(runtime),
              ),
      ),
    ));
  }

  await m.show(page(TunnelStatusView.stopped()));
  final start = _id('netpilot.start_tunnel');
  m.action(start, label: m.strings.connect);
  await m.tester.tap(start);
  expect(starts, 1);
  await m.audit('Disconnected Home');
  final switchGroup = _key('home-selector-switch:Gateway');
  await m.reveal(switchGroup, scroll: find.byType(Scrollable).first);
  m.action(switchGroup, label: m.s('查看', 'Inspect'));
  await m.tap(switchGroup);
  final readOnlyMember = _key('home-selector-member:Edge West');
  await m.reveal(readOnlyMember);
  m.action(readOnlyMember, label: 'Edge West', enabled: false);
  await m.audit('Disconnected selector');
  await m.tap(find.byTooltip(m.s('关闭策略组切换', 'Close selector group')));
  await m.show(
      page(tunnelStatusFixture(state: TunnelLifecycleStateView.starting)));
  final stop = _id('netpilot.stop_tunnel');
  m.action(stop, label: m.s('取消连接', 'Cancel connection'));
  await m.audit('Starting Home');
  await m.show(page(_running));
  expect(find.byType(HomeLiveConnections), findsOneWidget);
  m.action(stop, label: m.strings.disconnect);
  await m.tester.tap(stop);
  expect(stops, 1);
  await m.audit('Connected Home');
  final circuit = find.byType(AccessPathCircuit);
  await m.reveal(circuit);
  final device = m.s('本机', 'Device');
  final label = find.descendant(of: circuit, matching: find.text(device));
  final paragraph = m.whole(label);
  expect(
      paragraph.getBoxesForSelection(
          TextSelection(baseOffset: 0, extentOffset: device.length)),
      hasLength(1));
  // Keep the full session explanation available to assistive technology.
  final explanation = m.s('本机 · 分流引擎 · 已接管 · 1 条活跃',
      'Device · Rules engine · In session · 1 active');
  expect(find.bySemanticsLabel(explanation), findsOneWidget);

  final filter = _key('live-connections-filter-attention');
  await m.tap(filter);
  expect(m.tester.getSemantics(filter).flagsCollection.isSelected,
      Tristate.isTrue);
  final allNodes = find.byTooltip(m.s('全部节点', 'All nodes'));
  await m.tap(allNodes);
  final modal = find.byType(BottomSheet);
  final search = find.descendant(of: modal, matching: find.byType(TextField));
  await m.tester.enterText(search, 'Gate');
  await m.tester.pumpAndSettle();
  final keyboard = m.size.width == 360 && m.scale == 1.3;
  if (keyboard) {
    m.tester.view.viewInsets = const FakeViewPadding(bottom: 280);
    await m.tester.pumpAndSettle();
  }
  final pick = find.descendant(
      of: modal, matching: _key('home-selector-switch:Gateway'));
  await m.tap(pick);
  final member = _key('home-selector-member:Edge West');
  await m.reveal(member);
  m.action(member, label: 'Edge West');
  final pickerStop = find.descendant(of: modal, matching: stop);
  m.action(pickerStop, label: m.strings.disconnect);
  expect(
      m.tester.getRect(member).overlaps(m.tester.getRect(pickerStop)), isFalse);
  await m.audit('Inline member picker');
  final memberNode = m.tester.getSemantics(member);
  expect(memberNode.flagsCollection.isButton, isTrue);
  expect(memberNode.flagsCollection.isEnabled, Tristate.isTrue);
  await m.tap(find.byType(BackButton));
  expect(m.tester.widget<TextField>(search).controller!.text, 'Gate');
  await m.tap(find.byTooltip(m.s('关闭节点列表', 'Close node list')));
  expect(modal, findsNothing);
}

Future<void> _access(_Screen m) async {
  final client = TargetEvidenceFixtureClient();
  addTearDown(client.targetOperations.dispose);
  final quic = QUICPageHost();
  addTearDown(quic.dispose);
  await quic.operations.refresh();
  await m.show(Scaffold(
      body: TargetEvidencePage(
    profile: client.profile,
    client: client,
    targetOperations: client.targetOperations,
    verificationClient: quic.client,
    connectionControlsBuilder: _controls,
    inlineDetails: true,
    onOpenConfiguration: _noop,
    onOpenDiagnostics: _noop,
  )));
  final list = find
      .descendant(
          of: _key('target-list-scroll'), matching: find.byType(Scrollable))
      .first;
  final segment = _key('target-toggle-spatial');
  Finder mode(String zh, String en) =>
      find.descendant(of: segment, matching: find.text(m.s(zh, en)));
  await m.tap(mode('线路图', 'Path map'), scroll: list);
  expect(_key('target-access-path-map'), findsOneWidget);
  await m.audit('Access path map');
  await m.tap(mode('列表', 'List'), scroll: list);
  final target = _key('target-domain-example.test:443-tcp-any');
  await m.reveal(target, scroll: list);
  m.action(target, label: 'example.test:443');
  await m.audit('Access list');
  await m.tap(target);
  expect(find.byType(TargetDetailsPage), findsOneWidget);
  final detailRefresh = _key('target-details-refresh');
  await m.reveal(detailRefresh);
  m.action(detailRefresh);
  await m.audit('Target details');

  await m.show(TargetVerificationPage(
    profile: quic.profile,
    client: quic.client,
    targetOperations: quic.operations,
    initialAddress: 'www.cloudflare.com:443',
    isCurrentOwner: () => true,
    connectionControlsBuilder: _controls,
  ));
  // The editor and its trailing clear button are separate tap targets.
  final host = _key('verification-host');
  final clear = _key('verification-clear-address');
  final endpoint = _key('verification-entered-endpoint');
  final hostLabel = m.s('目标地址', 'Target address');
  await m.reveal(host);
  final input = m.action(host, label: hostLabel);
  expect(input.flagsCollection.isTextField, isTrue);
  expect(input.value, 'www.cloudflare.com');
  expect(m.action(clear).flagsCollection.isButton, isTrue);
  expect(find.byTooltip(m.s('清空地址', 'Clear address')), findsOneWidget);
  await m.tap(clear);
  expect(clear, findsNothing);
  expect(endpoint, findsNothing);
  expect(m.tester.widget<TextFormField>(host).controller!.text, isEmpty);
  await m.audit('Empty verification address');
  await m.tester.enterText(host, 'www.cloudflare.com:443');
  await m.tester.testTextInput.receiveAction(TextInputAction.done);
  await m.tester.pumpAndSettle();
  expect(m.tester.widget<TextFormField>(host).controller!.text,
      'www.cloudflare.com');
  expect(m.tester.widget<Text>(endpoint).textSpan!.toPlainText(),
      contains('www.cloudflare.com:443'));
  expect(clear, findsOneWidget);
  expect(quic.calls, isEmpty);
  await m.tap(_key('verification-protocol-quic'));
  await m.tap(find.text(m.s('检查选项', 'Check options')));
  await m.tap(
      find.text(m.s('同时验证已知 HTTP/3 内容', 'Also verify known HTTP/3 content')));
  await m.tester.enterText(_key('verification-http-path'), '/verify');
  await m.tester
      .enterText(_key('verification-http-sha'), QUICPageHost.contentHash);
  await m.tester.testTextInput.receiveAction(TextInputAction.done);
  await m.tester.pumpAndSettle();
  final start = _key('verification-start');
  // Measure each of the six expanded options independently of the editor.
  final fields = find.descendant(
      of: _key('verification-settings'), matching: find.byType(TextFormField));
  expect(fields, findsNWidgets(6));
  for (var i = 0; i < fields.evaluate().length; i++) {
    final field = fields.at(i);
    await m.reveal(field);
    expect(m.action(field).flagsCollection.isTextField, isTrue);
  }
  await m.reveal(host);
  expect(m.action(host, label: hostLabel).value, 'www.cloudflare.com');
  expect(m.action(clear).flagsCollection.isButton, isTrue);
  expect(quic.calls, isEmpty);
  await m.audit('Verification form');
  await m.reveal(start);
  m.action(start);
  await m.tap(start);
  await m.tester.pump(const Duration(seconds: 1));
  await m.tester.pumpAndSettle();
  m.whole(find.text(m.s('HTTP/3 内容已核验', 'HTTP/3 content verified')).first);
  m.whole(find.text(m.s('QUIC 握手通过', 'QUIC handshake verified')).first);
  await m.tap(find.text(m.s('检查说明', 'About this check')));
  final explanation = find
      .textContaining(m.s('检查只说明本次连接', 'These results cover this connection'));
  await m.reveal(explanation);
  m.whole(explanation);
  await m.audit('Expanded verification result');
}

final _protocolHistory = (pb.ResponseEnvelope()
      ..mergeFromProto3Json(jsonDecode(File(
        '../../contracts/netpilot/v1/testdata/read_runtime_enhancement_target_cache/protocol-evidence.response.json',
      ).readAsStringSync())))
    .execute
    .readRuntimeEnhancementTargetCache;

Future<void> _learning(_Screen m) async {
  final history = _protocolHistory;
  final udp = history.entries.singleWhere((e) => e.target.protocol == 'udp');
  final evidence = transfer.ControlReadFixture()
    ..page = transfer.controlPage(
        selected: enhancementCacheTargetView(udp.target),
        profile: history.profileId,
        snapshotUnixMs: history.snapshotUnixMs.toInt());
  final operations = transfer.coordinator(
      CacheIntentStore(), evidence, TransferFixtureClient());
  addTearDown(operations.dispose);
  addTearDown(evidence.targetOperations.dispose);
  await operations.refresh();
  final client = CacheFixtureClient()
    ..response = history
    ..nowMs = () => history.snapshotUnixMs.toInt();
  await m.show(EnhancementTargetCachePageWidget(
      client: client,
      operations: operations,
      profileId: history.profileId,
      profileName: 'Daily.yaml',
      isCurrent: () => true,
      nowMs: client.nowMs,
      connectionControlsBuilder: _controls));
  final scroll = find.byType(Scrollable).first;
  final timing = find.text('1.6 ms');
  await m.reveal(timing, scroll: scroll);
  m.whole(timing);
  expect(find.text('ServerHello'), findsOneWidget);
  await m.audit('TCP compact history');
  await m.tap(_key('cache-history-mode'), scroll: scroll);
  final race = find.text(m.s('最近一次 TLS 握手竞速 · ServerHello 耗时 1.6 ms',
      'Latest TLS handshake race · ServerHello 1.6 ms'));
  await m.reveal(race, scroll: scroll);
  m.whole(race);
  final anyFamily = m.s('任意地址族', 'Any IP family');
  expect(find.text('example.test:443 · TCP · $anyFamily'), findsOneWidget);
  final level = find.text(
      m.s('直连路径 · 拨号 · 1 条观察', 'Direct path · Adapter dial · 1 observation'));
  expect(level, findsOneWidget);
  await m.audit('TCP learning history');
  final details = _key('scoped-technical-details:${udp.id}');
  await m.tap(details, scroll: scroll);
  final datagrams =
      find.text(m.s('匹配的双向 UDP 报文', 'Matched bidirectional UDP datagrams'));
  await m.reveal(datagrams);
  m.whole(datagrams);
  await m.audit('UDP datagram evidence');
  final peer = find
      .descendant(of: details, matching: find.text(m.s('直连', 'Direct')))
      .first;
  await m.reveal(peer);
  await m.tester.longPress(peer);
  await m.tester.pumpAndSettle();
  final copyLabel =
      MaterialLocalizations.of(m.tester.element(peer)).copyButtonLabel;
  await m.tap(find.text(copyLabel));
  final manage = _key('cache-transfer-control:${udp.id}');
  await m.tap(manage, scroll: scroll);
  final pause = _key('transfer-control-confirm');
  expect(
      find.descendant(
          of: find.byType(AlertDialog),
          matching: find.text('example.test:443 · UDP · $anyFamily')),
      findsOneWidget);
  m.action(pause, label: m.s('暂停 UDP 评估', 'Pause UDP assessment'));
  await m.audit('UDP pause confirmation');
  await m.tap(find.text(m.strings.cancel));
  expect(evidence.targets, [enhancementCacheTargetView(udp.target)]);
}

Future<void> _permissions(_Screen m) async {
  final client = target_grants.TargetPageClient()..ambiguous = false;
  final ops = target_grants.coordinator(client, CacheIntentStore());
  addTearDown(ops.dispose);
  await ops.refresh();
  EnhancementGrantsPage page(bool locked) => EnhancementGrantsPage(
        client: client,
        operations: ops,
        profileId: 'p',
        profileName: 'Daily.yaml',
        isCurrent: () => true,
        initialTarget: locked ? client.endpoint : null,
        targetOnly: locked,
        nowMs: () => cacheNow,
        connectionControlsBuilder: _controls,
        loadSource: () async =>
            (config: grants.config(), tunnel: grants.grantAuthorityTunnel()),
      );
  await m.show(page(false));
  final scroll = find.byType(Scrollable).first;
  for (final (id, title) in [
    ('safe', m.s('仅组内优选', 'Original group only')),
    ('boost', m.s('跨界竞速（推荐）', 'Cross-boundary + race (Recommended)')),
    ('custom', m.s('自定义边界', 'Custom boundaries')),
  ]) {
    final card = _key('grant-preset-$id');
    await m.reveal(card, scroll: scroll);
    m.whole(find.descendant(of: card, matching: find.text(title)));
    m.action(card, label: title);
  }
  await m.audit('Quick authorization');
  await m.tap(_key('grant-preset-custom'), scroll: scroll);
  final withinGroup = _key('grant-within');
  await m.reveal(withinGroup, scroll: scroll);
  m.action(withinGroup,
      label: m.s('允许在原组有效候选内自动改善',
          'Allow automatic improvement within original group candidates'));
  await m.audit('Custom permission boundaries');
  await m.show(page(true));
  final title = find.text(m.s('目标换线授权', 'Target rerouting permission'));
  m.whole(title);
  expect(find.text(m.s('策略组', 'Groups')), findsNothing);
  await m.tap(_key('grant-quick-preview-fastest'), scroll: scroll);
  final confirm = _key('grant-confirm');
  m.action(confirm);
  m.whole(find.text(m.s('审阅并保存授权', 'Review and save permission')));
  final summary = _key('grant-reviewed-scope');
  await m.reveal(summary);
  expect(m.tester.widget<Text>(summary).data, contains(client.endpoint.value));
  await m.audit('Core permission review');
  expect(
      m.tester.semantics.simulatedAccessibilityTraversal(),
      containsAllInOrder([
        m.action(_key('grant-review-close')),
        m.action(confirm),
      ]));
  expect(
      m.tester
          .getRect(_key('grant-review-close'))
          .overlaps(m.tester.getRect(confirm)),
      isFalse);
  await m.tap(_key('grant-review-close'));
  expect(client.sends, 0);
  await m.tap(_key('grant-quick-preview-fastest'), scroll: scroll);
  await m.tap(confirm);
  expect(client.sends, 1);
  client.savedSlots
      .add(target_grants.savedSlot(target_grants.record('target'), 'active'));
  await m.show(page(true));
  final revoke = find.widgetWithText(TextButton, m.s('撤销', 'Revoke'));
  await m.reveal(revoke, scroll: scroll);
  m.action(revoke, label: m.s('撤销', 'Revoke'));
  await m.audit('Active target permission');
  await m.tap(revoke);
  expect(client.savedSlots.single.desiredState, 'revoked');
  expect(client.sends, 2);

  client.savedSlots
      .add(target_grants.savedSlot(target_grants.record('group'), 'active'));
  await m.show(Scaffold(
      body: SingleChildScrollView(
    child: OrdinaryTrafficEntry(
      client: client,
      profileId: 'p',
      configurationRevision: cacheHash(),
      connected: true,
      safetyFences: true,
      onOpen: () async {},
    ),
  )));
  m.whole(find.text(m.s('1 条授权', '1 permission')));
  await m.audit('Active configuration permission boundary');
}

class _Profiles extends Fake implements DailyUseClientPort {
  @override
  Future<ProfileLifecycleView> profileLifecycle(String profileId) async =>
      ProfileLifecycleView(
        profileId: profileId,
        configurationRevision: 'rev-4',
        revisions: [
          ProfileRevisionView(
              id: 'rev-3',
              sourceName: 'Previous.yaml',
              contentSha256: cacheHash(),
              savedAt: 1735689600,
              nodeCount: 2,
              ruleCount: 1),
        ],
      );
  @override
  Future<AppVpnScopeView> appVpnScope(String profileId) async =>
      AppVpnScopeView(mode: 'include', packages: const ['test.reader']);
  @override
  Future<List<InstalledAppView>> installedApps() async => const [
        InstalledAppView(packageName: 'test.reader', label: 'Reader'),
        InstalledAppView(packageName: 'test.browser', label: 'Browser'),
      ];
}

class _Host extends MockNetPilotControlV1Client {
  _Host() : super(hostBinding: testControlV1HostBinding());
  final _grants = grants.Grants();
  final _intents = CacheIntentStore();
  @override
  final _Profiles dailyUse = _Profiles();
  @override
  grants.Grants get enhancementGrants => _grants;
  @override
  CacheIntentStore get targetOperationIntentClient => _intents;
}

Future<void> _configuration(_Screen m) async {
  MockBridge.reset();
  final host = _Host();
  final bridge = testNetPilotBridge(controlV1Client: host);
  final saved =
      await bridge.saveProfile(selectorProfileYaml, sourceName: 'Daily.yaml');
  MockBridge.startTunnelSnapshot(saved.profileId);
  final controller = HomeController(bridge: bridge);
  await m.show(HomeScreen(controllerFactory: () => controller));

  await m.audit('Home shell');
  final status = _id(simpleHomeStatusExplanationSemanticsIdentifier);
  expect(
      m
          .action(status, label: m.strings.openStatusDetails)
          .flagsCollection
          .isButton,
      isTrue);
  await m.tap(_id(homeSettingsSemanticsIdentifier));
  expect(find.byType(AppSettingsSheet), findsOneWidget);
  m.whole(find.text(m.strings.languageSetting));
  final settingsDiagnostics =
      _id(appSettingsOpenDiagnosticsSemanticsIdentifier);
  // Audit the sheet at rest. Centering Diagnostics first can leave a thin
  // slice of the language controls at the scroll edge. Android checks the
  // visible semantics rect, not the size of the underlying button.
  await m.audit('Settings sheet');
  for (final language in ['中文', 'English']) {
    final button = find.widgetWithText(TextButton, language);
    m.action(find.ancestor(of: button, matching: find.byType(MergeSemantics)),
        label: language);
  }
  await m.reveal(settingsDiagnostics);
  m.action(settingsDiagnostics, label: m.s('系统诊断', 'System diagnostics'));
  await m.tap(settingsDiagnostics);
  Future<void> diagnostics(String location) async {
    expect(find.byType(DiagnosticsPage), findsOneWidget);
    final scroll = find
        .descendant(
            of: _id('netpilot.diagnostics.scroll'),
            matching: find.byType(Scrollable))
        .first;
    final export = _id('netpilot.diagnostics.export_diagnostics');
    await m.reveal(export, scroll: scroll);
    m.action(export, label: m.strings.exportDiagnostics);
    await m.audit(location);
    final filter = _id('netpilot.diagnostics.runtime_filter');
    await m.reveal(filter, scroll: scroll);
    final field = find.descendant(of: filter, matching: find.byType(TextField));
    const query = 'absent.example';
    await m.tester.enterText(field, query);
    await m.tester.pumpAndSettle();
    final summary = _id('netpilot.diagnostics.runtime_filter_summary');
    await m.reveal(summary, scroll: scroll);
    expect(m.tester.getSemantics(summary).label,
        m.strings.runtimeFilterSemanticsSummary(query, 0, 0, 0, 0));
    await m.audit('$location filter');
    await m.tap(find.byTooltip(m.strings.clearRuntimeDataFilter));
  }

  await diagnostics('Pushed diagnostics');
  await m.tester.binding.handlePopRoute();
  await m.tester.pumpAndSettle();
  await m.tap(_id('netpilot.settings.close'));
  controller.selectRoute(HomeRoute.advancedDiagnostics);
  await m.tester.pumpAndSettle();
  await diagnostics('Tabbed diagnostics');
  await m.tap(_id('netpilot.nav.profiles'));
  expect(find.byType(ConfigPage), findsOneWidget);
  final scroll = find
      .descendant(
          of: find.byKey(configPageScrollKey),
          matching: find.byType(Scrollable))
      .first;
  final preview = _id(configPreviewProfileArtifactSemanticsIdentifier);
  await m.reveal(preview, scroll: scroll);
  m.action(preview, label: m.strings.previewProfileConfig);
  final boundary = find.text(m.s('直连与代理互切', 'Direct / proxy switching'));
  await m.reveal(boundary, scroll: scroll);
  expect(find.byType(OrdinaryTrafficEntry), findsOneWidget);
  m.whole(boundary);
  await m.audit('Configuration and permission boundaries');
  final rules = _id(configRulesSemanticsIdentifier);
  m.tester.state<ScrollableState>(scroll).position.jumpTo(0);
  await m.tester.pumpAndSettle();
  await m.tap(rules, scroll: scroll);
  m.whole(find.text(m.strings.rulesWorkspaceTitle).first);
  await m.audit('Rule overlays workspace');

  await m.show(ProfileLifecyclePage(
    profile: _profile,
    client: host.dailyUse,
    initialSection: ProfileMaintenanceSection.history,
    pickFile: () async => null,
    releaseContent: (_) async {},
    exportBackup: (_, __) async => const ExportDiagnosticsResultView(
        exported: false, fileName: '', uri: ''),
    onSaved: (_) async {},
    connectionControlsBuilder: _controls,
  ));
  final history = _key('profile-maintenance-tab-history');
  await m.reveal(history);
  m.action(history, label: m.s('历史版本', 'History'));
  final previous = find.text('Previous');
  await m.reveal(previous, scroll: find.byType(Scrollable).first);
  m.whole(previous);
  await m.audit('Profile history');
  await m.tap(_key('profile-maintenance-tab-backups'));
  final backup =
      find.widgetWithText(OutlinedButton, m.s('导出备份', 'Export backup'));
  await m.reveal(backup, scroll: find.byType(Scrollable).first);
  m.action(backup);
  await m.audit('Profile backups');
  await m.tap(_key('profile-maintenance-tab-updates'));
  final subscriptionLabel = m.s('添加订阅地址', 'Add subscription URL');
  final subscription = find.widgetWithText(FilledButton, subscriptionLabel);
  await m.reveal(subscription, scroll: find.byType(Scrollable).first);
  m.action(subscription, label: subscriptionLabel);
  m.whole(find.descendant(
      of: subscription, matching: find.text(subscriptionLabel)));
  await m.audit('Profile subscription updates');

  await m.show(RuleOverlayDialog(
      title: m.strings.editRule,
      draft: RuleOverlayDraft(
          kind: 'DOMAIN-SUFFIX',
          value: 'news.example',
          strategy: 'balanced',
          candidatePaths: const []),
      availablePaths: [PathRefView(type: 'direct', name: '')],
      connectionControlsBuilder: _controls));
  m.whole(find.text(m.strings.editRule));
  final submit = _id('netpilot.rule_editor.submit');
  m.action(submit, label: m.strings.addRule);
  await m.audit('Rule overlay');

  await m.show(AppVpnScopePage(
      profileId: _profile.id,
      client: host.dailyUse,
      connectionControlsBuilder: _controls));
  final save = _key('app-scope-save');
  final saveLabel = m.s('保存应用范围', 'Save application scope');
  m.action(save, label: saveLabel, enabled: false);
  final browser = find.widgetWithText(CheckboxListTile, 'Browser');
  await m.tap(browser, scroll: find.byType(Scrollable).first);
  m.action(save, label: saveLabel);
  await m.audit('Application VPN scope');
}
