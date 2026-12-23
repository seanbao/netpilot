import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/access_path_map.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app/netpilot_app.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_scope/app_vpn_scope_page.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_client.dart';
import 'package:netpilot/bridge/control_v1_daily_use.dart';
import 'package:netpilot/bridge/control_v1_host_binding.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/control_v1_transport.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/desktop_control_v1_transport.dart';
import 'package:netpilot/bridge/desktop_daemon_supervisor.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/control/control_widgets.dart';
import 'package:netpilot/config/config_widgets.dart'
    show ImportProfilePreviewDialog;
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/app_settings_sheet.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_dialogs.dart';
import 'package:netpilot/home/home_live_connections.dart';
import 'package:netpilot/home/home_network_inspector.dart';
import 'package:netpilot/home/throughput_sparkline.dart';
import 'package:netpilot/home/home_selector_group_sheet.dart';
import 'package:netpilot/bridge/live_connection_telemetry.dart';
import 'package:netpilot/home/home_traffic_overview.dart';
import 'package:netpilot/design/netpilot_qr_code.dart';
import 'package:netpilot/home/home_page_presenter.dart';
import 'package:netpilot/home/home_screen.dart';
import 'package:netpilot/design/experience_components.dart';
import 'package:netpilot/home/home_shell.dart';
import 'package:netpilot/platform/desktop/desktop_file_dialog.dart';
import 'package:netpilot/platform/desktop/desktop_tray.dart';
import 'package:netpilot/platform/desktop/desktop_window_channel.dart';
import 'package:netpilot/platform/desktop/desktop_app.dart';
import 'package:netpilot/platform/desktop/desktop_proxy_tile.dart';
import 'package:netpilot/platform/desktop/desktop_shortcuts.dart';
import 'package:netpilot/widgets/tunnel_presentation.dart';

import 'support/control_v1_test_support.dart';
import 'support/controller_owner.dart';
import 'support/selector_group_fixtures.dart';
import 'home_traffic_overview_test.dart'
    show trafficOwner, trafficSnapshot, disableMotion;
import 'support/tunnel_status_fixtures.dart';

// Give every platform the same port so the test exercises the UI's platform
// check. The app-scope tile only reads from the port after it is opened.
class _DailyUse extends Fake implements DailyUseClientPort {
  @override
  Future<AppVpnScopeView> appVpnScope(String profileId) async =>
      AppVpnScopeView(mode: 'all', packages: const []);
  @override
  Future<List<InstalledAppView>> installedApps() async =>
      const [InstalledAppView(packageName: 'test.reader', label: 'Reader')];
}

class _HostWithDailyUse extends MockNetPilotControlV1Client {
  _HostWithDailyUse() : super(hostBinding: testControlV1HostBinding());

  @override
  final DailyUseClientPort dailyUse = _DailyUse();
}

class _RuntimeHost with DesktopRuntimeInspections {
  _RuntimeHost(this.reply);
  @override
  DesktopProxySnapshot? latestSnapshot;
  final Object? Function(String, Map<String, Object?>) reply;
  Duration? lastTimeout;

  @override
  Future<Object?> exchangeInspection(
      String channel, Map<String, Object?> request,
      {Duration timeout = const Duration(seconds: 12)}) async {
    lastTimeout = timeout;
    return reply(channel, request);
  }
}

class _SelectorClient extends RecordingSelectorClient {
  _SelectorClient(this._inspections)
      : super(liveSelectorMembers: const {
          'Gateway': ['A', 'B']
        });
  final NetPilotRuntimeInspections _inspections;
  @override
  NetPilotRuntimeInspections get runtimeInspections => _inspections;
}

class _Proxy implements DesktopProxyController {
  _Proxy(
      {bool restorePending = false,
      bool tunActive = false,
      bool tunEnabled = false,
      bool? tunAvailable = false,
      String? tunDnsWarning,
      bool? tunDnsConfigured,
      this.verifiedDaemonPath,
      String? tunReason = 'requires_elevation'})
      : latestSnapshot = DesktopProxySnapshot.decode(
            Uint8List.fromList(utf8.encode(jsonEncode({
          'type': 'snapshot',
          'status': {},
          if (!restorePending) 'mixed_proxy': '127.0.0.1:4781',
          'system_proxy_restore_pending': restorePending,
          'system_proxy_active': false,
          'system_proxy_available': true,
          'tun_active': tunActive,
          'tun_enabled': tunEnabled,
          if (tunDnsWarning != null) 'tun_dns_warning': tunDnsWarning,
          if (tunDnsConfigured != null) 'tun_dns_configured': tunDnsConfigured,
          if (tunAvailable != null) 'tun_available': tunAvailable,
          if (tunReason != null) 'tun_reason': tunReason,
          'owner_epoch': 'session',
          'upload_bytes': 107,
          'download_bytes': 15500,
        }))));
  @override
  final String? verifiedDaemonPath;
  @override
  final DesktopProxySnapshot latestSnapshot;
  @override
  Stream<DesktopProxySnapshot> get events => const Stream.empty();
  bool? enabled;
  bool? tunRequested;
  int tunRequests = 0;
  @override
  Future<void> setTunEnabled(bool enabled) async {
    tunRequests++;
    tunRequested = enabled;
  }

  bool launchAtLogin = false;
  bool protocols = false;
  bool rejectProtocolChange = false;
  int protocolReads = 0;
  DesktopProtocolStatus? partial;
  final protocolWrites = <bool>[];
  @override
  Future<DesktopProtocolStatus> readProtocolHandlers() async {
    protocolReads++;
    return partial ?? DesktopProtocolStatus.decode(protocols);
  }

  @override
  Future<DesktopProtocolStatus> setProtocolHandlers(bool enabled) async {
    protocolWrites.add(enabled);
    if (!rejectProtocolChange) {
      protocols = enabled;
      partial = null;
    }
    return partial ?? DesktopProtocolStatus.decode(protocols);
  }

  bool rejectLoginChange = false;
  int loginReads = 0;
  @override
  Future<bool> readLaunchAtLogin() async {
    loginReads++;
    return launchAtLogin;
  }

  @override
  Future<bool> setLaunchAtLogin(bool enabled) async {
    if (rejectLoginChange) throw StateError('unavailable');
    return launchAtLogin = enabled;
  }

  @override
  DesktopDaemonInterruption? interruption;
  @override
  Future<void> retryService() async {
    interruption = null;
  }

  @override
  Future<void> setSystemProxy(DesktopProxySnapshot source, bool value) async {
    expect(source, same(latestSnapshot));
    enabled = value;
  }
}

class _DelayedStartupStatus extends NetPilotBridge {
  _DelayedStartupStatus()
      : super(
            controlV1Client: testMockControlV1Client(),
            inlineProfileSourceName: 'test-inline');

  final gate = Completer<void>();

  @override
  Future<TunnelStatusView> tunnelStatus() async {
    await gate.future;
    return super.tunnelStatus();
  }
}

class _StartupProxy extends _Proxy {
  _StartupProxy(this.events);
  @override
  final Stream<DesktopProxySnapshot> events;
}

Widget _app(Widget home, TargetPlatform platform,
        {GlobalKey<NavigatorState>? key,
        AppLanguage language = AppLanguage.en}) =>
    AppStringsScope(
        language: language,
        desktopPlatform: platform,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            navigatorKey: key,
            theme: NetPilotTheme.data().copyWith(platform: platform),
            home: Scaffold(body: home)));

void main() {
  for (final platform in [TargetPlatform.linux, TargetPlatform.windows]) {
    testWidgets(
        '$platform opening a profile during startup waits for proxy status',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(800, 600);
      addTearDown(tester.view.reset);
      MockBridge.reset();
      final bridge = _DelayedStartupStatus();
      final controller = HomeController(bridge: bridge);
      addTearDown(controller.dispose);
      final started = controller.start();
      controller.selectRoute(HomeRoute.advancedProfiles);
      await tester.pumpWidget(_app(
        DesktopProxyScope(
          transport: _Proxy(),
          child: HomeScreen.withController(controller: controller),
        ),
        platform,
      ));
      try {
        await tester.pump(const Duration(milliseconds: 150));
        expect(controller.state.route, HomeRoute.advancedProfiles);
        expect(find.text('Could not read proxy status'), findsNothing);
        expect(find.text('Recheck status'), findsNothing);
        expect(find.text('Checking proxy status'), findsOneWidget);
      } finally {
        bridge.gate.complete();
        await tester.pump();
        await started;
      }
      await tester.pump(const Duration(milliseconds: 300));
      expect(controller.state.tunnelAuthorityReady, isTrue);
      expect(find.text('Checking proxy status'), findsNothing);
      expect(find.text('Not connected'), findsWidgets);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });

    testWidgets('$platform keyboard navigation opens and returns from routing',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(784, 561);
      addTearDown(tester.view.reset);
      MockBridge.reset();
      final controller = HomeController(bridge: testNetPilotBridge());
      addTearDown(controller.dispose);
      await controller.start();
      await tester.pumpWidget(_app(
        DesktopProxyScope(
          transport: _Proxy(),
          child: HomeScreen.withController(controller: controller),
        ),
        platform,
      ));
      await tester.pump();
      Future<void> press(LogicalKeyboardKey key, HomeRoute expected,
          {LogicalKeyboardKey? modifier =
              LogicalKeyboardKey.controlLeft}) async {
        if (modifier != null) await tester.sendKeyDownEvent(modifier);
        await tester.sendKeyEvent(key);
        if (modifier != null) await tester.sendKeyUpEvent(modifier);
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 450));
        expect(tester.takeException(), isNull);
        expect(controller.state.route, expected);
      }

      await press(LogicalKeyboardKey.digit2, HomeRoute.activity);
      await press(LogicalKeyboardKey.digit4, HomeRoute.advancedPolicy);
      await press(LogicalKeyboardKey.digit4, HomeRoute.advancedPolicy);
      await press(LogicalKeyboardKey.escape, HomeRoute.activity,
          modifier: null);
      await press(LogicalKeyboardKey.digit3, HomeRoute.advancedProfiles);
      await press(LogicalKeyboardKey.digit4, HomeRoute.advancedPolicy);
      await press(LogicalKeyboardKey.arrowLeft, HomeRoute.advancedProfiles,
          modifier: LogicalKeyboardKey.altLeft);
      await press(LogicalKeyboardKey.digit4, HomeRoute.advancedPolicy);
      await press(LogicalKeyboardKey.digit1, HomeRoute.home);
      expect(controller.backRoute, isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets('desktop back keys respect text fields and open dialogs',
      (tester) async {
    var backs = 0;
    final field = FocusNode();
    addTearDown(field.dispose);
    await tester.pumpWidget(_app(
      DesktopShortcuts(
        onRoute: (_) {},
        onSettings: () {},
        onRefresh: () {},
        onBack: () => backs++,
        child: Column(children: [
          TextField(focusNode: field),
          Builder(
              builder: (context) => TextButton(
                  onPressed: () => showDialog<void>(
                      context: context,
                      builder: (_) => const AlertDialog(title: Text('Review'))),
                  child: const Text('Open'))),
        ]),
      ),
      TargetPlatform.windows,
    ));
    await tester.pumpAndSettle();
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    expect(backs, 1);
    await tester.sendKeyDownEvent(LogicalKeyboardKey.altLeft);
    await tester.sendKeyEvent(LogicalKeyboardKey.arrowLeft);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.altLeft);
    expect(backs, 2);
    await tester.tap(find.byType(TextField));
    await tester.pumpAndSettle();
    expect(field.hasFocus, isTrue);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    expect(backs, 2);
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
    expect(find.text('Review'), findsOneWidget);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(find.text('Review'), findsNothing);
    expect(backs, 2);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  test('startup TUN waits through reconnection and consumes one ready snapshot',
      () async {
    final events = StreamController<DesktopProxySnapshot>();
    final proxy = _StartupProxy(events.stream);
    final sub =
        enableDesktopTunWhenReady(proxy, () => fail('TUN request failed'));
    events.add(proxy.latestSnapshot);
    events.addError(StateError('reconnecting'));
    await Future<void>.delayed(Duration.zero);
    expect(proxy.tunRequests, 0);
    final ready = _Proxy(tunAvailable: true, tunReason: 'ready').latestSnapshot;
    events
      ..add(ready)
      ..add(ready);
    await events.close();
    await sub.cancel();
    expect(proxy.tunRequested, true);
    expect(proxy.tunRequests, 1);
  });
  testWidgets(
      'tray follows language, active profile and proxy state, and Ctrl+Q disposes before exit',
      (tester) async {
    disableMotion(tester);
    MockBridge.reset();
    final proxy = _Proxy();
    final bridge = testNetPilotBridge();
    await bridge.saveProfile(sampleConfig, sourceName: 'Tray.yaml');
    final calls = <String>[];
    final window =
        DesktopWindowChannel(beforeQuit: () async => calls.add('dispose'));
    addTearDown(window.dispose);
    final messenger =
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    const wire = MethodChannel('netpilot/desktop-window');
    Map<Object?, Object?> state = {};
    messenger.setMockMethodCallHandler(wire, (call) async {
      if (call.method == 'updateTrayState') {
        state = call.arguments as Map<Object?, Object?>;
      } else {
        calls.add(call.method);
      }
      return null;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(wire, null));
    Future<void> click(String action) async {
      await messenger.handlePlatformMessage(wire.name,
          wire.codec.encodeMethodCall(MethodCall('trayAction', action)), null);
      await tester.pumpAndSettle();
    }

    await tester.pumpWidget(DesktopProxyScope(
        transport: proxy,
        child: NetPilotApp(
            bridge: bridge,
            desktopPlatform: TargetPlatform.linux,
            desktopWindow: window)));
    await tester.pumpAndSettle();
    final context = tester.element(find.byType(HomeScreen));
    context.setAppLanguage(AppLanguage.zh);
    await tester.pumpAndSettle();
    expect(state['showLabel'], '显示主窗口');
    context.setAppLanguage(AppLanguage.en);
    await tester.pumpAndSettle();
    expect(state['showLabel'], 'Show NetPilot');
    for (final field in ['statusLabel', 'tooltip']) {
      expect(state[field], contains('Tray'));
      expect(state[field], contains('Proxy'));
    }
    expect(state['toggleConnectionEnabled'], true);
    await click('toggle_connection');
    expect((await bridge.tunnelStatus()).lifecycle.state,
        TunnelLifecycleStateView.running);
    expect(state['toggleConnectionLabel'], 'Disconnect');
    await click('toggle_system_proxy');
    expect(proxy.enabled, true);
    await click('toggle_connection');
    expect((await bridge.tunnelStatus()).lifecycle.state,
        TunnelLifecycleStateView.stopped);
    await tester.sendKeyDownEvent(LogicalKeyboardKey.controlLeft);
    await tester.sendKeyEvent(LogicalKeyboardKey.keyQ);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.controlLeft);
    await tester.pumpAndSettle();
    expect(calls, ['dispose', 'quitApplication']);
    expect(state['closeToTrayEnabled'], false);
    expect(tester.takeException(), isNull);
  });

  for (final save in [false, true]) {
    testWidgets('quit reviews a YAML draft before native shutdown (save=$save)',
        (tester) async {
      disableMotion(tester);
      MockBridge.reset();
      final bridge = testNetPilotBridge();
      final calls = <String>[];
      final window =
          DesktopWindowChannel(beforeQuit: () async => calls.add('dispose'));
      addTearDown(window.dispose);
      const wire = MethodChannel('netpilot/desktop-window');
      final messenger =
          TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
      messenger.setMockMethodCallHandler(wire, (call) async {
        if (call.method != 'updateTrayState') calls.add(call.method);
        return null;
      });
      addTearDown(() => messenger.setMockMethodCallHandler(wire, null));
      await tester.pumpWidget(NetPilotApp(
          bridge: bridge,
          desktopPlatform: TargetPlatform.linux,
          desktopWindow: window));
      await tester.pumpAndSettle();
      tester.element(find.byType(HomeScreen)).setAppLanguage(AppLanguage.en);
      final home =
          tester.widget<HomeScreen>(find.byType(HomeScreen)).controller!;
      home.contentController.text = sampleConfig;
      await tester.pumpAndSettle();
      Future<void> quitFromTray() async {
        unawaited(messenger.handlePlatformMessage(
            wire.name,
            wire.codec.encodeMethodCall(const MethodCall('trayAction', 'quit')),
            null));
        await tester.pumpAndSettle();
      }

      await quitFromTray();
      expect(calls, ['showWindow']);
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
      expect(home.state.profileEditor.hasUnsavedChanges, isTrue);
      await tester.sendKeyDownEvent(LogicalKeyboardKey.controlLeft);
      await tester.sendKeyEvent(LogicalKeyboardKey.keyQ);
      await tester.sendKeyUpEvent(LogicalKeyboardKey.controlLeft);
      await tester.pumpAndSettle();
      expect(calls, ['showWindow', 'showWindow']);
      await tester.tap(find.text(save ? 'Save' : 'Discard'));
      await tester.pumpAndSettle();
      if (save) {
        final preview = find.byType(ImportProfilePreviewDialog);
        expect(preview, findsOneWidget);
        await tester
            .tap(find.descendant(of: preview, matching: find.text('Cancel')));
        await tester.pumpAndSettle();
        expect(home.state.profileEditor.hasUnsavedChanges, isTrue);
        expect(calls, isNot(contains('dispose')));
        await quitFromTray();
        await tester.tap(find.text('Save'));
        await tester.pumpAndSettle();
        await tester.tap(
            find.descendant(of: preview, matching: find.byType(FilledButton)));
        await tester.pumpAndSettle();
      }
      expect(calls.sublist(calls.length - 2), ['dispose', 'quitApplication']);
      expect((await bridge.listProfiles()).profiles.length, save ? 1 : 0);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets(
      'Restart as Administrator reviews the live YAML draft before asking Windows',
      (tester) async {
    MockBridge.reset();
    final home = HomeController(bridge: testNetPilotBridge());
    addTearDown(home.dispose);
    await home.start();
    home.contentController.text = sampleConfig;
    final calls = <String>[];
    const channel = MethodChannel('test/draft-uac');
    final messenger =
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(channel, (call) async {
      if (call.method != 'updateTrayState') calls.add(call.method);
      if (call.method == 'relaunchElevated') {
        expect(call.arguments, true);
        return false;
      }
      return null;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
    final window = DesktopWindowChannel(
        transport: const DesktopWindowTransport(name: 'test/draft-uac'),
        elevationOwner: () => 'active-session',
        prepareElevation: (_, __) async =>
            fail('cancelled consent touched the daemon'),
        beforeQuit: () async => calls.add('quit'));
    addTearDown(window.dispose);
    await tester.pumpWidget(_app(
        DesktopProxyScope(
            transport: _Proxy(),
            window: window,
            child: DesktopTray(
                window: window,
                home: home,
                buildHome: (_) => const DesktopProxyTile())),
        TargetPlatform.windows));
    final restart = find.byKey(const Key('desktop-tun-relaunch-admin'));
    await tester.pumpAndSettle();
    await tester.tap(restart);
    await tester.pumpAndSettle();
    expect(find.text('Save profile draft before quitting?'), findsOneWidget);
    expect(calls, ['showWindow']);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(home.contentController.text, sampleConfig);
    expect(calls, ['showWindow']);
    await tester.tap(restart);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Discard'));
    await tester.pumpAndSettle();
    expect(calls, ['showWindow', 'showWindow', 'relaunchElevated']);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'Partial Windows protocol registration can be removed (${language.name})',
        (tester) async {
      final proxy = _Proxy()
        ..partial = DesktopProtocolStatus.decode({
          'netpilot': {
            'owned': true,
            'registered': true,
            'foreign': false,
            'machine_owned': false
          },
          'clash': {
            // A foreign UserChoice overrides our removable per-user command.
            'owned': true,
            'registered': true,
            'active': false,
            'foreign': true,
            'machine_owned': false
          },
        });
      final zh = language == AppLanguage.zh;
      await tester.pumpWidget(_app(
          DesktopProxyScope(
              transport: proxy, child: const DesktopProtocolHandlersTile()),
          TargetPlatform.windows,
          language: language));
      await tester.pumpAndSettle();
      expect(
          find.textContaining(zh
              ? '已注册 netpilot://（clash:// 由其他应用占用）'
              : 'netpilot:// registered (clash:// is handled by another app)'),
          findsOneWidget);
      await tester
          .tap(find.text(zh ? '移除 NetPilot 协议注册' : 'Remove NetPilot handlers'));
      await tester.pumpAndSettle();
      expect(proxy.protocolWrites, [false]);
      expect(tester.widget<SwitchListTile>(find.byType(SwitchListTile)).value,
          false);
      await tester.tap(find.byType(SwitchListTile));
      await tester.pumpAndSettle();
      expect(tester.widget<SwitchListTile>(find.byType(SwitchListTile)).value,
          true);
    });
  }

  test('desktop selector failures use the bounded batch socket timeout',
      () async {
    for (final (count, budget, seconds, error) in [
      (1, 1000, 6, TimeoutException('probe')),
      (17, 2000, 9, const FormatException()),
      (33, 15000, 35, StateError('closed')),
      (256, 15000, 35, const SocketException('disconnected')),
    ]) {
      final host = _RuntimeHost((_, __) => throw error);
      final group = LiveSelectorGroupView(
          name: 'Group',
          now: '0',
          defaultSelected: '0',
          effectiveMembers: List.generate(count, (i) => '$i'),
          usesProvider: false);
      expect(
          await host.probeSelectorGroup(
              owner: trafficOwner('7'),
              groupName: group.name,
              group: group,
              ownerEpoch: 'owner',
              proxyRevision: BigInt.one,
              url: 'http://localhost/',
              timeoutMs: budget,
              expected: '200'),
          isNull);
      expect(host.lastTimeout, Duration(seconds: seconds));
    }
  });

  test('desktop daily-use quota reads and clears the exact source', () async {
    final source = 'sha256:${'a' * 64}';
    var cleared = false;
    final host = _RuntimeHost((channel, request) {
      expect(channel, 'U');
      expect(request['profile_id'], 'profile');
      expect(request['source_url_sha256'], source);
      if (request['action'] == 'clear') return cleared = true;
      expect(request['action'], 'read');
      return cleared
          ? null
          : {
              'remaining': 55,
              'total': 100,
              'expire': 2000000000,
              'capturedMs': 1500000000000
            };
    });
    final daily = NetPilotControlV1Client(
        hostBinding: ControlV1HostBinding(
      platform: common.Platform.PLATFORM_WINDOWS,
      runtimeInspections: host,
      inlineProfileSourceName: 'desktop-inline',
      negotiationTimeout: const Duration(seconds: 5),
      requiredOperations: const [],
      optionalOperations: const [],
      exchange: (request, timeout) =>
          throw UnsupportedError('unexpected control call'),
    )).dailyUse! as ControlV1DailyUseClient;
    expect(await daily.readSubscriptionQuota!('profile', source), (
      remaining: 55,
      total: 100,
      expires: DateTime.fromMillisecondsSinceEpoch(2000000000000),
      captured: DateTime.fromMillisecondsSinceEpoch(1500000000000)
    ));
    await daily.clearQuota('profile', source);
    expect(await daily.readSubscriptionQuota!('profile', source), isNull);
  });

  testWidgets('desktop selector probes the roster and picks its fastest member',
      (tester) async {
    disableMotion(tester);
    MockBridge.reset();
    var probes = 0;
    final client = _SelectorClient(_RuntimeHost((channel, request) {
      expect(channel, 'S');
      if (request['network_only'] == true) {
        return {'network': 'desktop:1:local'};
      }
      probes++;
      expect(request['members'], ['A', 'B']);
      expect(request['selected'], 'A');
      expect(request['profile_id'], isNotEmpty);
      return {
        'owner_epoch': request['owner_epoch'],
        'group': request['group'],
        'network': 'desktop:1:local',
        'results': {'A': 150, 'B': 28}
      };
    }));
    final bridge = testNetPilotBridge(controlV1Client: client);
    await bridge.saveProfile(providerSelectorProfileYaml,
        sourceName: 'probe.yaml');
    final controller = HomeController(bridge: bridge);
    addTearDown(controller.dispose);
    await controller.start();
    await controller.startTunnel(confirmRecovery: () async => true);
    final live = (await controller.readLiveSelectorGroups())!;
    final group = live.groups['Gateway']!;
    expect(controller.supportsSelectorGroupProbes, isTrue);
    expect(controller.androidInspections, isNull);
    await tester.pumpWidget(_app(
        Builder(
            builder: (context) => TextButton(
                onPressed: () => showSelectorGroupSheet(
                      context,
                      group: controller.state.profile!.proxyGroups
                          .singleWhere((g) => g.name == group.name),
                      liveGroup: group,
                      overrides: SelectorGroupOverridesView.empty,
                      onProbeGroup: () async =>
                          (await controller.probeSelectorGroup(group.name))
                              ?.measurements,
                      readLiveSelectors: ({required force}) =>
                          controller.readLiveSelectorGroups(),
                      recentProbes: () =>
                          controller.recentSelectorProbes(group.name, live),
                      onSelectGroupMember: controller.setSelectorGroupSelection,
                    ),
                child: const Text('Open selector'))),
        TargetPlatform.linux));
    await tester.tap(find.text('Open selector'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('home-selector-probe')));
    await tester.pumpAndSettle();
    expect(probes, 1);
    expect(find.text('28 ms'), findsOneWidget);
    final fastest = find.byKey(const Key('home-selector-pick-fastest'));
    expect(tester.widget<FilledButton>(fastest).onPressed, isNotNull);
    await tester.ensureVisible(fastest);
    await tester.tap(fastest);
    await tester.pumpAndSettle();
    expect((client.calls.single.action as SelectGroupMemberAction).memberName,
        'B');
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'first desktop batch is immediate and an empty log still coalesces',
      (tester) async {
    disableMotion(tester);
    final owner = trafficOwner('7');
    final empty = trafficSnapshot(owner, []);
    final epoch = 'rm1:${'d' * 32}:1';
    final events = StreamController<void>.broadcast();
    addTearDown(events.close);
    var count = 0;
    var reads = 0;
    var producer = epoch;
    await tester.pumpWidget(_app(
        ListView(children: [
          HomeTrafficOverview(
              owner: owner,
              desktopOwnerEpoch: epoch,
              liveWorkspace: true,
              minimumStateVersion: empty.stateVersion,
              read: (_) async {
                reads++;
                return empty;
              },
              liveTelemetryChanges: events.stream,
              readLiveConnectionTelemetry: (_) async =>
                  LiveConnectionTelemetrySnapshot(
                      producerEpoch: producer,
                      capturedMs: 1000 + count,
                      observationReports: count))
        ]),
        TargetPlatform.windows));
    await tester.pumpAndSettle();
    expect(reads, 1);
    Future<void> emit(int n) async {
      count = n;
      events.add(null);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 2));
      await tester.pump();
    }

    await emit(1);
    expect(reads, 2);
    for (var i = 2; i <= 10; i++) {
      await emit(i);
    }
    await tester.pump(const Duration(seconds: 1));
    expect(reads, 2);
    await tester.pump(const Duration(milliseconds: 210));
    await tester.pump();
    expect(reads, 3);
    producer = 'retired';
    await emit(11);
    await tester.pump(const Duration(seconds: 2));
    expect(reads, 3);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'desktop event frames update the chart, route pulse and open connection detail',
      (tester) async {
    disableMotion(tester);
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1060, 900);
    addTearDown(tester.view.reset);
    final owner = trafficOwner('7');
    final epoch = 'rm1:${'d' * 32}:1';
    final core = trafficSnapshot(owner, const [
      (
        host: 'download.example',
        exit: 'DIRECT',
        sent: 1,
        received: 2,
        concern: false,
        probe: false
      )
    ]);
    final host = _RuntimeHost((_, __) => throw StateError('unexpected IPC'));
    final events = StreamController<void>.broadcast();
    addTearDown(events.close);
    final controller = HomeController(
        bridge: testNetPilotBridge(
            controlV1Client: _SelectorClient(host),
            tunnelAuthorityChanges: events.stream));
    addTearDown(controller.dispose);
    void frame(int n, String producer, {int reports = 0}) {
      host.latestSnapshot = DesktopProxySnapshot.decode(
          utf8.encode(jsonEncode({
            'type': 'snapshot',
            'status': {
              'runtime': {
                'monitor': {'observation_reports': '$reports'}
              }
            },
            'system_proxy_active': false,
            'owner_epoch': producer,
            'upload_bytes': n * 100,
            'download_bytes': n * 200,
            'connection_count': 9,
            'connections': [
              {
                'id': 'activity-0',
                'upload_bytes': n * 10,
                'download_bytes': n * 20
              },
            ],
          })),
          previous: host.latestSnapshot,
          capturedMs: n * 1000);
      events.add(null);
    }

    frame(1, epoch);
    var coreReads = 0;
    await tester.pumpWidget(_app(
        ListView(children: [
          HomeTrafficOverview(
              owner: owner,
              desktopOwnerEpoch: epoch,
              liveWorkspace: true,
              minimumStateVersion: core.stateVersion,
              read: (_) async {
                coreReads++;
                return core;
              },
              liveTelemetryChanges: controller.liveTelemetryChanges,
              readLiveConnectionTelemetry: (owner) =>
                  controller.readLiveConnectionTelemetry!(epoch, owner: owner))
        ]),
        TargetPlatform.linux));
    await tester.pumpAndSettle();
    for (var n = 2; n <= 31; n++) {
      frame(n, epoch);
      await tester.pump();
      await tester.pump();
    }
    final chart =
        tester.widget<ThroughputSparkline>(find.byType(ThroughputSparkline));
    expect(chart.samples, hasLength(28));
    expect(chart.samples.last, (upBytesPerSec: 100, downBytesPerSec: 200));
    expect(coreReads, 1);
    final pulse = tester
        .widget<AccessPathCircuit>(find.byType(AccessPathCircuit))
        .packetAt(0)!;
    expect(pulse.$2, 31000000000);
    expect(find.text('9 active'), findsWidgets);
    final row = find.text('↑ 310 B');
    await tester.ensureVisible(row);
    await tester.pumpAndSettle();
    await tester.tap(row);
    await tester.pumpAndSettle();
    final detail = find.byType(HomeLineDetails);
    expect(tester.widget<HomeLineDetails>(detail).traffic,
        (upload: 310, download: 620));
    frame(32, epoch);
    await tester.pumpAndSettle();
    expect(tester.widget<HomeLineDetails>(detail).traffic,
        (upload: 320, download: 640));
    frame(33, 'retired');
    await tester.pumpAndSettle();
    expect(tester.widget<HomeLineDetails>(detail).traffic, isNull);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(find.byType(ThroughputSparkline), findsNothing);
    final openMap = find.byTooltip('Open full path map');
    await tester.ensureVisible(openMap);
    await tester.pumpAndSettle();
    expect(openMap.hitTestable(), findsOneWidget);
    await tester.tap(openMap);
    await tester.pumpAndSettle();
    final fullscreen = find.byKey(const Key('atlas-fullscreen'));
    final circuit = find.descendant(
        of: fullscreen, matching: find.byType(AccessPathCircuit));
    expect(tester.widget<AccessPathCircuit>(circuit).packetAt(0), isNull);
    frame(34, epoch);
    await tester.pumpAndSettle();
    frame(35, epoch);
    await tester.pumpAndSettle();
    final map = tester.widget<AccessPathCircuit>(circuit);
    expect(map.paths.single.destination, 'download.example:443');
    expect(map.packetAt(0), (pulse.$1, 35000000000));
    final priorReads = coreReads;
    for (var n = 36; n <= 40; n++) {
      frame(n, epoch, reports: n - 35);
      await tester.pump();
      await tester.pump();
    }
    await tester.pump(const Duration(milliseconds: 1100));
    expect(coreReads, priorReads);
    await tester.pump(const Duration(milliseconds: 150));
    await tester.pump();
    expect(coreReads, priorReads + 1);
    frame(41, epoch, reports: 5);
    await tester.pump();
    await tester.pump(const Duration(seconds: 2));
    expect(coreReads, priorReads + 1);
    await tester.sendKeyEvent(LogicalKeyboardKey.escape);
    await tester.pumpAndSettle();
    expect(fullscreen, findsNothing);
    await tester.ensureVisible(openMap);
    await tester.pumpAndSettle();
    await tester.tap(openMap);
    await tester.pumpAndSettle();
    expect(fullscreen, findsOneWidget);
    await tester
        .pumpWidget(_app(const SizedBox.shrink(), TargetPlatform.linux));
    await tester.pumpAndSettle();
    expect(
        find.descendant(
            of: fullscreen, matching: find.text('Connection unavailable')),
        findsOneWidget);
    expect(circuit, findsNothing);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'desktop live connection keeps the row on error and acknowledges a vanished tracker',
      (tester) async {
    disableMotion(tester);
    final owner = trafficOwner('7');
    final epoch = 'rm1:${'d' * 32}:1';
    var attempts = 0;
    final host = _RuntimeHost((channel, request) {
      expect(channel, 'K');
      expect(request, {
        'owner_epoch': epoch,
        'profile_id': owner.profileId,
        'id': 'activity-0'
      });
      return {'status': ++attempts == 1 ? 'error' : 'not_found'};
    });
    final snapshot = trafficSnapshot(owner, const [
      (
        host: 'download.example',
        exit: 'DIRECT',
        sent: 1234,
        received: 4567,
        concern: false,
        probe: false
      )
    ]);
    Future<void> inspect(String monitorEpoch) async {
      await tester.pumpWidget(_app(
          ListView(children: [
            HomeTrafficOverview(
              owner: owner,
              minimumStateVersion: snapshot.stateVersion,
              liveWorkspace: true,
              read: (_) async => snapshot,
              desktopOwnerEpoch: monitorEpoch,
              closeConnection: host.closeConnection,
            )
          ]),
          TargetPlatform.windows));
      await tester.pumpAndSettle();
      final row = find
          .descendant(
              of: find.byType(HomeLiveConnections),
              matching: find.text('download.example:443'))
          .first;
      await tester.ensureVisible(row);
      await tester.pumpAndSettle();
      await tester.tap(row);
      await tester.pumpAndSettle();
    }

    final close = find.byKey(const Key('network-line-close-connection'));
    await inspect('rm1:${'d' * 32}:2');
    expect(close, findsNothing);
    expect(attempts, 0);
    await tester.pumpWidget(const SizedBox.shrink());
    await inspect(epoch);
    await tester.ensureVisible(close);
    await tester.pumpAndSettle();
    expect(close.hitTestable(), findsOneWidget);
    await tester.tap(close);
    await tester.pumpAndSettle();
    expect(find.text('Could not close connection'), findsOneWidget);
    expect(close, findsOneWidget);
    await tester.tap(close);
    await tester.pumpAndSettle();
    expect(attempts, 2);
    expect(find.text('Connection already ended'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final platform in [
    TargetPlatform.android,
    TargetPlatform.linux,
    TargetPlatform.windows
  ]) {
    final desktop = platform != TargetPlatform.android;
    testWidgets('$platform workspace shortcuts respect editable focus',
        (tester) async {
      final routes = <HomeRoute>[];
      var refreshes = 0;
      var imports = 0;
      var quits = 0;
      await tester.pumpWidget(_app(
          HomeShell(
            route: HomeRoute.home,
            page: const TextField(),
            operation: const UiOperationState.idle(),
            onRouteSelected: routes.add,
            onRefresh: () => refreshes++,
            onImport: () => imports++,
            onQuit: () => quits++,
          ),
          platform));
      await tester.pumpAndSettle();
      Future<void> chord(LogicalKeyboardKey key) async {
        await tester.sendKeyDownEvent(LogicalKeyboardKey.controlLeft);
        await tester.sendKeyEvent(key);
        await tester.sendKeyUpEvent(LogicalKeyboardKey.controlLeft);
        await tester.pumpAndSettle();
      }

      for (final key in [
        LogicalKeyboardKey.digit1,
        LogicalKeyboardKey.digit2,
        LogicalKeyboardKey.digit3,
        LogicalKeyboardKey.digit4,
        LogicalKeyboardKey.keyR,
        LogicalKeyboardKey.keyO,
        LogicalKeyboardKey.keyQ,
        LogicalKeyboardKey.comma
      ]) {
        await chord(key);
      }
      expect(
          routes,
          desktop
              ? [
                  HomeRoute.home,
                  HomeRoute.activity,
                  HomeRoute.advancedProfiles,
                  HomeRoute.advancedPolicy
                ]
              : isEmpty);
      expect(refreshes, desktop ? 1 : 0);
      expect(imports, desktop ? 1 : 0);
      expect(quits, desktop ? 1 : 0);
      expect(find.byType(AppSettingsSheet),
          desktop ? findsOneWidget : findsNothing);
      if (desktop) {
        await chord(LogicalKeyboardKey.keyO);
        await chord(LogicalKeyboardKey.keyQ);
        expect(imports, 1);
        expect(quits, 1);
        Navigator.of(tester.element(find.byType(AppSettingsSheet))).pop();
        await tester.pumpAndSettle();
      }
      routes.clear();
      refreshes = 0;
      await tester.tap(find.byType(TextField));
      await tester.pump();
      await chord(LogicalKeyboardKey.digit2);
      await chord(LogicalKeyboardKey.digit4);
      await chord(LogicalKeyboardKey.keyR);
      await chord(LogicalKeyboardKey.keyO);
      await chord(LogicalKeyboardKey.keyQ);
      await chord(LogicalKeyboardKey.comma);
      expect(routes, isEmpty);
      expect(refreshes, 0);
      expect(imports, desktop ? 1 : 0);
      expect(quits, desktop ? 2 : 0);
      expect(find.byType(AppSettingsSheet), findsNothing);
    });

    if (desktop) {
      for (final (scale, language) in [
        for (final scale in [1.0, 1.3]) ...[
          (scale, AppLanguage.en),
          if (platform == TargetPlatform.windows) (scale, AppLanguage.zh),
        ],
      ]) {
        testWidgets(
            '$platform ${language.name} LAN settings and active QR fit at ${scale}x',
            (tester) async {
          tester.view.devicePixelRatio = 1;
          tester.view.physicalSize = const Size(640, 700);
          addTearDown(tester.view.reset);
          const consent = {
            'owner_epoch': 'owner',
            'profile_id': 'profile',
            'network_generation': 1,
            'interfaceName': 'Ethernet',
            'address': '192.168.1.20'
          };
          var active = false;
          final host = _RuntimeHost((channel, request) {
            expect(channel, 'L');
            if (request['action'] == 'set') {
              expect(request['consent'], consent);
              active = request['enabled'] == true;
            }
            return {
              'enabled': active,
              'active': active,
              'reason': active ? 'active' : 'no_lan_interface',
              'consent': consent,
              if (active) ...{
                'interfaceName': 'Ethernet',
                'address': '192.168.1.20',
                'port': 7890
              }
            };
          });
          await tester.pumpWidget(_app(
              Builder(
                  builder: (context) => MediaQuery(
                        data: MediaQuery.of(context)
                            .copyWith(textScaler: TextScaler.linear(scale)),
                        child: DesktopProxyScope(
                            transport: _Proxy(),
                            child: AppSettingsSheet(runtimeInspections: host)),
                      )),
              platform,
              language: language));
          await tester.pumpAndSettle();
          final toggle = find.byKey(const Key('lan-proxy-sharing'));
          final zh = language == AppLanguage.zh;
          final firewall = find.text(zh
              ? '若局域网设备无法连接，请在 Windows 防火墙中允许 NetPilot 通过专用网络。'
              : 'If LAN devices cannot connect, allow NetPilot on Private networks in Windows Firewall.');
          expect(find.byType(DesktopProxyTile), findsOneWidget);
          expect(tester.getTopLeft(find.byType(DesktopLaunchAtLoginTile)).dy,
              lessThan(tester.getTopLeft(toggle).dy));
          expect(
              find.text(zh ? '未检测到可用局域网网卡' : 'No eligible LAN interface found'),
              findsOneWidget);
          expect(firewall, findsNothing);
          expect(
              find.byKey(const Key('notification-live-speed')), findsNothing);
          await tester.ensureVisible(toggle);
          await tester.tap(toggle);
          await tester.pumpAndSettle();
          final qr = find.byType(NetPilotQrCode);
          await tester.ensureVisible(qr);
          expect(qr.hitTestable(), findsOneWidget);
          expect(find.text('HTTP / SOCKS5: 192.168.1.20:7890'), findsOneWidget);
          expect(
              firewall,
              platform == TargetPlatform.windows
                  ? findsOneWidget
                  : findsNothing);
          if (platform == TargetPlatform.windows) {
            await tester.ensureVisible(firewall);
            expect(firewall.hitTestable(), findsOneWidget);
          }
          expect(tester.takeException(), isNull);
          await tester.pumpWidget(const SizedBox.shrink());
        });
      }
      for (final language in AppLanguage.values) {
        for (final size in [
          // Win32 applies its minimum to the decorated frame. Reserve the
          // caption and resize borders before checking the Flutter client.
          if (platform == TargetPlatform.windows) const Size(784, 561),
          const Size(800, 600),
          const Size(1180, 780),
          const Size(1440, 900)
        ]) {
          testWidgets('$platform ${language.name} connected Home at $size',
              (tester) async {
            tester.view.devicePixelRatio = 1;
            tester.view.physicalSize = size;
            addTearDown(tester.view.resetPhysicalSize);
            addTearDown(tester.view.resetDevicePixelRatio);
            MockBridge.reset();
            final bridge = testNetPilotBridge();
            final saved = await bridge.saveProfile(sampleConfig,
                sourceName: 'desktop.yaml');
            await bridge.activateProfile(saved.profileId);
            await bridge.startTunnel(
                profileId: saved.profileId, smartRouting: false);
            final controller = HomeController(bridge: bridge);
            addTearDown(controller.dispose);
            await controller.start();
            final proxy = _Proxy();
            await tester.pumpWidget(_app(
                DesktopProxyScope(
                    transport: proxy,
                    child: HomeScreen.withController(controller: controller)),
                platform,
                language: language));
            await tester.pump();
            await tester.pump(const Duration(milliseconds: 400));
            final copy = find.byKey(const Key('desktop-copy-endpoint'));
            final toggle = find.byKey(const Key('desktop-quick-system-proxy'));
            expect(copy.hitTestable(), findsOneWidget);
            expect(
                find.descendant(
                    of: copy, matching: find.text('127.0.0.1:4781')),
                findsOneWidget);
            expect(toggle.hitTestable(), findsOneWidget);
            expect(tester.getRect(copy).right,
                lessThanOrEqualTo(tester.getRect(toggle).left));
            await tester.tap(toggle);
            await tester.pump();
            expect(proxy.enabled, isTrue);
            final tile = find.byType(DesktopProxyTile);
            final workspace = find
                .descendant(
                    of: find.byKey(const ValueKey('simple-home-page')),
                    matching: find.byType(Scrollable))
                .first;
            await tester.scrollUntilVisible(tile, 220, scrollable: workspace);
            await tester.pump();
            final section = find.ancestor(
                of: tile, matching: find.byType(ExperienceSection));
            expect(section, findsOneWidget);
            final bounds = tester.getRect(section);
            final button = find.text(
                language == AppLanguage.zh ? '复制代理命令' : 'Copy proxy command');
            for (final item in [
              find.descendant(of: tile, matching: find.text('127.0.0.1:4781')),
              find.text(language == AppLanguage.zh
                  ? '当前模式：本地代理 · TUN 需管理员权限'
                  : 'Mode: Local proxy · TUN requires elevation'),
              button,
              find.byKey(const Key('desktop-system-proxy-toggle')),
              find.byKey(const Key('desktop-tun-toggle')),
            ]) {
              final rect = tester.getRect(item);
              expect(bounds.contains(rect.center), isTrue);
              expect(rect.left, greaterThanOrEqualTo(0));
              expect(rect.right, lessThanOrEqualTo(size.width));
            }
            expect(button.hitTestable(), findsOneWidget);
            expect(tester.takeException(), isNull);
            await tester.pumpWidget(const SizedBox.shrink());
          });
        }
      }
      testWidgets('$platform session totals require the exact running owner',
          (tester) async {
        final proxy = _Proxy();
        for (final owner in ['session', 'previous']) {
          await tester.pumpWidget(_app(
              DesktopProxyScope(
                  transport: proxy,
                  child: DesktopSessionTraffic(
                      owner: owner,
                      builder: (v) => Text(v == null
                          ? 'unknown'
                          : '${v.upload} / ${v.download}'))),
              platform));
          expect(find.text(owner == 'session' ? '107 / 15500' : 'unknown'),
              findsOneWidget);
        }
        final t = AppStrings(AppLanguage.en, desktopPlatform: platform);
        expect(
            connectionStatusLabel(
                t,
                tunnelStatusFixture(
                    state: TunnelLifecycleStateView.running,
                    ingressActive: true,
                    nativeOwnerConfirmed: true,
                    controlEndpointActive: false)),
            t.connectionRunning);
      });
      testWidgets(
          '$platform connected proxy copies the live shell command and toggles the displayed owner',
          (tester) async {
        final proxy = _Proxy();
        String? copied;
        final messenger = tester.binding.defaultBinaryMessenger;
        messenger.setMockMethodCallHandler(SystemChannels.platform,
            (call) async {
          if (call.method == 'Clipboard.setData') {
            copied = call.arguments['text'] as String;
          }
          return null;
        });
        addTearDown(() =>
            messenger.setMockMethodCallHandler(SystemChannels.platform, null));
        await tester.pumpWidget(_app(
            DesktopProxyScope(
                transport: proxy, child: const DesktopProxyTile()),
            platform));
        expect(find.text('127.0.0.1:4781'), findsOneWidget);
        await tester.tap(find.text('Copy proxy command'));
        await tester.pumpAndSettle();
        expect(
            copied,
            platform == TargetPlatform.linux
                ? 'export http_proxy=http://127.0.0.1:4781 https_proxy=http://127.0.0.1:4781 all_proxy=socks5://127.0.0.1:4781 '
                    'HTTP_PROXY=http://127.0.0.1:4781 HTTPS_PROXY=http://127.0.0.1:4781 ALL_PROXY=socks5://127.0.0.1:4781'
                : r"$env:HTTP_PROXY='http://127.0.0.1:4781'; $env:HTTPS_PROXY='http://127.0.0.1:4781'; $env:ALL_PROXY='socks5://127.0.0.1:4781'");
        expect(find.text('Proxy command copied'), findsOneWidget);
        final menu = find.byKey(const Key('desktop-proxy-shell'));
        if (platform == TargetPlatform.windows) {
          const http = 'http://127.0.0.1:4781';
          const socks = 'socks5://127.0.0.1:4781';
          for (final (name, command) in [
            (
              'CMD',
              'set "HTTP_PROXY=$http" && set "HTTPS_PROXY=$http" && set "ALL_PROXY=$socks"'
            ),
            (
              'Bash / WSL',
              'export http_proxy=$http https_proxy=$http all_proxy=$socks HTTP_PROXY=$http HTTPS_PROXY=$http ALL_PROXY=$socks'
            ),
            ('PowerShell', copied),
          ]) {
            await tester.tap(menu);
            await tester.pumpAndSettle();
            await tester.tap(find.text(name));
            await tester.pumpAndSettle();
            expect(copied, command);
          }
        } else {
          expect(menu, findsNothing);
        }
        await tester.tap(find.byKey(const Key('desktop-system-proxy-toggle')));
        await tester.pump();
        expect(proxy.enabled, true);
      });
    }

    testWidgets('$platform settings expose the applicable connection controls',
        (tester) async {
      final proxy = _Proxy();
      await tester.pumpWidget(_app(
          DesktopProxyScope(
              transport: proxy,
              child: const AppSettingsSheet(openQuickSettingsGuide: true)),
          platform));
      await tester.pumpAndSettle();
      expect(find.text('Launch at login'),
          desktop ? findsOneWidget : findsNothing);
      expect(proxy.loginReads, desktop ? 1 : 0);
      expect(
          find.bySemanticsIdentifier(
              appSettingsQuickSettingsSemanticsIdentifier),
          desktop ? findsNothing : findsOneWidget);
      expect(find.byType(DesktopProxyTile),
          desktop ? findsOneWidget : findsNothing);
      expect(find.bySemanticsIdentifier(appSettingsPrivacySemanticsIdentifier),
          findsOneWidget);
    });

    testWidgets(
        '$platform Home and routing policy use the correct host capabilities',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(1180, 780);
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      MockBridge.reset();
      final bridge = testNetPilotBridge(controlV1Client: _HostWithDailyUse());
      final saved =
          await bridge.saveProfile(sampleConfig, sourceName: 'desktop.yaml');
      await bridge.activateProfile(saved.profileId);
      final controller = HomeController(bridge: bridge);
      await controller.start();
      await tester.pumpWidget(TestControllerOwner(
          controller: controller,
          child: _app(
              ListenableBuilder(
                  listenable: controller,
                  builder: (context, _) => HomePagePresenter(
                          controller: controller, dialogs: HomeDialogs(context))
                      .build(context)),
              platform)));
      await tester.pump();
      expect(find.byType(DesktopProxyTile),
          desktop ? findsOneWidget : findsNothing);
      controller.selectRoute(HomeRoute.advancedProfiles);
      await tester.pumpAndSettle();
      final shortcuts = find.byKey(const Key('config-quick-actions'));
      final maintenance = find.byKey(const Key('config-maintenance-actions'));
      for (final title in [
        'Smart routing',
        'Rule overrides',
        if (!desktop) 'App VPN scope'
      ]) {
        expect(find.descendant(of: shortcuts, matching: find.text(title)),
            findsOneWidget);
      }
      expect(
          find.descendant(of: maintenance, matching: find.text('Local drafts')),
          findsOneWidget);
      expect(find.byKey(const Key('config-app-scope')),
          desktop ? findsNothing : findsOneWidget);
      if (!desktop) {
        final appScope = find.byKey(const Key('config-app-scope'));
        final original = controller.contentController.text;
        controller.contentController.text = '$original\n# draft';
        await tester.pump();
        expect(tester.widget<TextButton>(appScope).onPressed, isNull);
        controller.contentController.text = original;
        await tester.pump();
        expect(tester.widget<TextButton>(appScope).onPressed, isNotNull);
        await tester.ensureVisible(appScope);
        await tester.tap(appScope);
        await tester.pumpAndSettle();
        expect(
            tester
                .widget<AppVpnScopePage>(find.byType(AppVpnScopePage))
                .profileId,
            saved.profileId);
        await tester.binding.handlePopRoute();
        await tester.pumpAndSettle();
      }
      controller.selectRoute(HomeRoute.advancedPolicy);
      await tester.pump();
      expect(find.text('desktop.yaml'), findsWidgets);
      expect(find.byKey(const Key('routing-app-scope')),
          desktop ? findsNothing : findsOneWidget);
      expect(find.textContaining('Ranks candidates only'), findsOneWidget);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  for (final platform in [TargetPlatform.linux, TargetPlatform.windows]) {
    for (final lang in AppLanguage.values) {
      testWidgets(
          '$platform ${lang.name} login setting reads, enables and disables at 800x600',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = const Size(800, 600);
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        final proxy = _Proxy();
        Future<void> open() async {
          await tester.pumpWidget(_app(
              DesktopProxyScope(
                  transport: proxy, child: const AppSettingsSheet()),
              platform,
              language: lang));
          await tester.pumpAndSettle();
        }

        await open();
        final label = lang == AppLanguage.zh ? '登录时启动' : 'Launch at login';
        final toggle = find.widgetWithText(SwitchListTile, label);
        bool selected() => tester.widget<SwitchListTile>(toggle).value;
        expect(selected(), false);
        await tester.tap(toggle);
        await tester.pumpAndSettle();
        expect(proxy.launchAtLogin, true);
        expect(selected(), true);
        await tester.pumpWidget(const SizedBox.shrink());
        await open();
        expect(selected(), true);
        expect(proxy.loginReads, 2);
        await tester.tap(toggle);
        await tester.pumpAndSettle();
        expect(proxy.launchAtLogin, false);
        expect(selected(), false);
        final protocolLabel = lang == AppLanguage.zh
            ? '注册 clash:// 与 netpilot:// 协议链接'
            : 'Register clash:// & netpilot:// links';
        final protocolToggle =
            find.widgetWithText(SwitchListTile, protocolLabel);
        if (platform == TargetPlatform.windows) {
          expect(proxy.protocolReads, 2);
          expect(tester.getTopLeft(protocolToggle).dy,
              greaterThan(tester.getTopLeft(toggle).dy));
          await tester.ensureVisible(protocolToggle);
          expect(tester.widget<SwitchListTile>(protocolToggle).value, false);
          proxy.rejectProtocolChange = true;
          await tester.tap(protocolToggle);
          await tester.pumpAndSettle();
          expect(tester.widget<SwitchListTile>(protocolToggle).value, false);
          proxy.rejectProtocolChange = false;
          for (final value in [true, false]) {
            await tester.tap(protocolToggle);
            await tester.pumpAndSettle();
            expect(proxy.protocols, value);
            expect(tester.widget<SwitchListTile>(protocolToggle).value, value);
          }
        } else {
          expect(protocolToggle, findsNothing);
          expect(proxy.protocolReads, 0);
        }
        expect(tester.takeException(), isNull);
      });
    }
  }

  testWidgets('failed login change offers OS readback before another toggle',
      (tester) async {
    final proxy = _Proxy()..rejectLoginChange = true;
    await tester.pumpWidget(_app(
        DesktopProxyScope(transport: proxy, child: const AppSettingsSheet()),
        TargetPlatform.linux));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Launch at login'));
    await tester.pumpAndSettle();
    expect(find.text('Could not read or change this setting'), findsOneWidget);
    proxy.launchAtLogin = true;
    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();
    expect(
        tester
            .widget<SwitchListTile>(
                find.widgetWithText(SwitchListTile, 'Launch at login'))
            .value,
        true);
  });

  testWidgets(
      'Windows protocol setting wraps and remains operable at 320 pixels',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(320, 600);
    addTearDown(tester.view.reset);
    for (final scale in [1.0, 1.3]) {
      for (final lang in AppLanguage.values) {
        final proxy = _Proxy();
        await tester.pumpWidget(_app(
            Builder(
                builder: (context) => MediaQuery(
                    data: MediaQuery.of(context)
                        .copyWith(textScaler: TextScaler.linear(scale)),
                    child: DesktopProxyScope(
                        transport: proxy, child: const AppSettingsSheet()))),
            TargetPlatform.windows,
            language: lang));
        await tester.pumpAndSettle();
        final toggle = find.descendant(
            of: find.byType(DesktopProtocolHandlersTile),
            matching: find.byType(SwitchListTile));
        await tester.ensureVisible(toggle);
        await tester.tap(toggle);
        await tester.pumpAndSettle();
        expect(proxy.protocols, true);
        expect(tester.takeException(), isNull);
      }
    }
  });

  testWidgets('mode and TUN readiness reflect separate daemon observations',
      (tester) async {
    for (final (proxy, label) in [
      (
        _Proxy(tunAvailable: true, tunReason: 'ready'),
        'Mode: Local proxy · TUN ready'
      ),
      (
        _Proxy(tunReason: 'device_unavailable'),
        'Mode: Local proxy · TUN device unavailable'
      ),
      (
        _Proxy(tunReason: 'driver_unavailable'),
        'Mode: Local proxy · Wintun driver unavailable'
      ),
      (
        _Proxy(tunAvailable: null, tunReason: null),
        'Mode: Local proxy · TUN readiness unknown'
      ),
      (
        _Proxy(tunAvailable: true, tunReason: 'device_unavailable'),
        'Mode: Local proxy · TUN readiness unknown'
      ),
      (_Proxy(restorePending: true), 'TUN requires elevation'),
      (
        _Proxy(tunActive: true, tunAvailable: true, tunReason: 'ready'),
        'Mode: TUN'
      ),
    ]) {
      await tester.pumpWidget(_app(
          DesktopProxyScope(
              transport: proxy, child: DesktopProxyTile(key: ObjectKey(proxy))),
          TargetPlatform.linux));
      expect(find.text(label), findsOneWidget);
    }
  });

  testWidgets('pending system proxy restore can retry after Stop',
      (tester) async {
    final proxy = _Proxy(restorePending: true);
    await tester.pumpWidget(_app(
        DesktopProxyScope(transport: proxy, child: const DesktopProxyTile()),
        TargetPlatform.linux));
    expect(find.text('System proxy'), findsNothing);
    expect(find.byKey(const Key('desktop-tun-toggle')), findsOneWidget);
    await tester.tap(find.text('Retry system proxy restore'));
    await tester.pumpAndSettle();
    expect(proxy.enabled, isFalse);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'Linux TUN grant requires the installed package and helper in ${language.name}',
        (tester) async {
      const packaged = '/opt/netpilot/netpilot-desktopd';
      const channel = MethodChannel('test/linux-tun');
      final messenger =
          TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
      final grant = find.text(language == AppLanguage.zh
          ? '为当前用户启用 TUN'
          : 'Allow TUN for this user');
      final calls = <String>[];
      bool available = true;
      bool consent = false;
      messenger.setMockMethodCallHandler(channel, (call) async {
        calls.add(call.method);
        expect(call.arguments, isNull);
        if (call.method == 'canGrantTunPermission') return available;
        expect(call.method, 'grantTunPermission');
        return consent;
      });
      addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
      Future<void> show(_Proxy proxy) async {
        final window = DesktopWindowChannel(
            transport: const DesktopWindowTransport(name: 'test/linux-tun'));
        addTearDown(window.dispose);
        await tester.pumpWidget(_app(
            DesktopProxyScope(
                transport: proxy,
                window: window,
                child: DesktopProxyTile(key: ObjectKey(proxy))),
            TargetPlatform.linux,
            language: language));
        await tester.pumpAndSettle();
        expect(find.textContaining('setcap', findRichText: true), findsNothing);
        expect(find.textContaining('pkexec', findRichText: true), findsNothing);
        expect(find.byKey(const Key('desktop-tun-copy-command')), findsNothing);
      }

      for (final path in [null, '/tmp/dev/netpilot-desktopd']) {
        await show(_Proxy(verifiedDaemonPath: path));
        expect(grant, findsNothing);
        expect(find.textContaining('Ubuntu .deb'), findsOneWidget);
        expect(find.text('127.0.0.1:4781'), findsOneWidget);
        expect(calls, isEmpty);
      }
      available = false;
      await show(_Proxy(verifiedDaemonPath: packaged));
      expect(grant, findsNothing);
      expect(find.textContaining('Polkit'), findsOneWidget);
      expect(calls, ['canGrantTunPermission']);
      available = true;
      await show(_Proxy(
          verifiedDaemonPath: packaged,
          tunAvailable: true,
          tunReason: 'ready'));
      expect(grant, findsNothing);
      await show(_Proxy(verifiedDaemonPath: packaged));
      expect(grant, findsOneWidget);
      await tester.tap(grant);
      await tester.pumpAndSettle();
      expect(
          find.text(language == AppLanguage.zh
              ? 'TUN 授权已取消'
              : 'TUN permission request cancelled'),
          findsOneWidget);
      consent = true;
      await tester.tap(grant);
      await tester.pumpAndSettle();
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '退出并重新打开 NetPilot'
              : 'Quit and reopen NetPilot'),
          findsOneWidget);
      expect(calls.where((name) => name == 'grantTunPermission'), hasLength(2));
    });

    testWidgets('Linux active TUN DNS warning in ${language.name}',
        (tester) async {
      final banner = find.byKey(const Key('desktop-tun-dns-warning'));
      Future<void> show(TargetPlatform platform,
          {bool active = true, String? warning}) async {
        final host = _Proxy(
            tunAvailable: true,
            tunReason: 'ready',
            tunActive: active,
            tunEnabled: active,
            tunDnsWarning: warning,
            tunDnsConfigured: warning == null ? null : false);
        expect(host.latestSnapshot.tunDnsWarning, warning);
        expect(host.latestSnapshot.tunDnsConfigured,
            warning == null ? null : false);
        await tester.pumpWidget(_app(
            DesktopProxyScope(
                transport: host, child: DesktopProxyTile(key: ObjectKey(host))),
            platform,
            language: language));
        await tester.pumpAndSettle();
      }

      const denied = 'Interactive authentication required';
      await show(TargetPlatform.linux);
      expect(banner, findsNothing);
      await show(TargetPlatform.linux, active: false, warning: denied);
      expect(banner, findsNothing);
      await show(TargetPlatform.windows, warning: denied);
      expect(banner, findsNothing);
      await show(TargetPlatform.linux, warning: denied);
      expect(
          find.descendant(
              of: banner,
              matching: find.textContaining(language == AppLanguage.zh
                  ? '请确认已授予 NetPilot TUN 权限'
                  : 'Ensure NetPilot has TUN permission')),
          findsOneWidget);
    });
  }

  for (final platform in [TargetPlatform.linux, TargetPlatform.windows]) {
    testWidgets('$platform TUN preference, elevation guidance and text scaling',
        (tester) async {
      final toggle = find.byKey(const Key('desktop-tun-toggle'));
      int prompts = 0;
      const channel = MethodChannel('test/elevation');
      final messenger =
          TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
      messenger.setMockMethodCallHandler(channel, (call) async {
        expect(call.method, 'relaunchElevated');
        prompts++;
        return false;
      });
      addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
      final window = DesktopWindowChannel(
          transport: const DesktopWindowTransport(name: 'test/elevation'),
          elevationOwner: () => 'session',
          prepareElevation: (_, __) async =>
              fail('cancelled consent touched the daemon'))
        ..listen((_) async {}, confirmExit: () async => true);
      addTearDown(window.dispose);
      for (final width in [320.0, 800.0]) {
        for (final scale in [1.0, 1.3]) {
          for (final language in AppLanguage.values) {
            Future<void> show(_Proxy proxy) async {
              await tester.pumpWidget(_app(
                  Builder(
                      builder: (context) => MediaQuery(
                          data: MediaQuery.of(context)
                              .copyWith(textScaler: TextScaler.linear(scale)),
                          child: Align(
                              alignment: Alignment.topLeft,
                              child: SizedBox(
                                  width: width,
                                  child: DesktopProxyScope(
                                      transport: proxy,
                                      window: window,
                                      child: DesktopProxyTile(
                                          key: ObjectKey(proxy))))))),
                  platform,
                  language: language));
              await tester.pumpAndSettle();
              expect(tester.takeException(), isNull);
            }

            final customPath =
                width == 320 ? null : "/tmp/owner's bundle/netpilot-desktopd";
            await show(_Proxy(verifiedDaemonPath: customPath));
            expect(tester.widget<SwitchListTile>(toggle).onChanged, isNull);
            final restart = find.byKey(const Key('desktop-tun-relaunch-admin'));
            if (platform == TargetPlatform.windows) {
              expect(
                  find.descendant(
                      of: restart,
                      matching: find.text(language == AppLanguage.zh
                          ? '以管理员重启'
                          : 'Restart as Administrator')),
                  findsOneWidget);
              final before = prompts;
              await tester.tap(restart);
              await tester.pumpAndSettle();
              expect(prompts, before + 1);
              await tester.tap(find.byKey(const Key('desktop-proxy-shell')));
              await tester.pumpAndSettle();
              expect(find.text('Bash / WSL').hitTestable(), findsOneWidget);
              expect(tester.takeException(), isNull);
              await tester.tapAt(const Offset(1, 1));
              await tester.pumpAndSettle();
            } else {
              expect(restart, findsNothing);
            }
            expect(find.byKey(const Key('desktop-tun-copy-command')),
                findsNothing);
            final hint = platform == TargetPlatform.linux
                ? 'Ubuntu .deb'
                : language == AppLanguage.zh
                    ? 'Program Files'
                    : 'Run as Administrator';
            expect(find.textContaining(hint), findsOneWidget);
            final ready = _Proxy(tunAvailable: true, tunReason: 'ready');
            await show(ready);
            expect(restart, findsNothing);
            await tester.tap(toggle);
            await tester.pumpAndSettle();
            expect(ready.tunRequested, isTrue);
          }
        }
      }
      final idle = _Proxy(
          restorePending: true,
          tunEnabled: true,
          tunAvailable: true,
          tunReason: 'ready');
      await tester.pumpWidget(_app(
          DesktopProxyScope(transport: idle, child: const DesktopProxyTile()),
          platform));
      expect(tester.widget<SwitchListTile>(toggle).value, isTrue);
      expect(find.text('TUN ready'), findsOneWidget);
      final unavailable = _Proxy(restorePending: true, tunEnabled: true);
      await tester.pumpWidget(_app(
          DesktopProxyScope(
              transport: unavailable,
              child: DesktopProxyTile(key: ObjectKey(unavailable))),
          platform));
      await tester.tap(toggle);
      await tester.pumpAndSettle();
      expect(unavailable.tunRequested, isFalse);
      final active = _Proxy(tunEnabled: true, tunActive: true);
      await tester.pumpWidget(_app(
          DesktopProxyScope(
              transport: active,
              child: DesktopProxyTile(key: ObjectKey(active))),
          platform));
      await tester.tap(toggle);
      await tester.pumpAndSettle();
      expect(active.tunRequested, isFalse);
    });
  }

  testWidgets(
      'a stopped desktop service offers a retry and clears the obsolete endpoint',
      (tester) async {
    final proxy = _Proxy()
      ..interruption = const DesktopDaemonInterruption(2, true, 'exit');
    await tester.pumpWidget(_app(
        DesktopProxyScope(transport: proxy, child: const DesktopProxyTile()),
        TargetPlatform.linux));
    expect(find.text('127.0.0.1:4781'), findsNothing);
    expect(find.text('Copy proxy command'), findsNothing);
    expect(find.textContaining('TUN'), findsNothing);
    await tester.tap(find.text('Retry service'));
    expect(proxy.interruption, isNull);
  });

  testWidgets(
      'native desktop chooser opens, saves and cancels without a second dialog',
      (tester) async {
    final dir = Directory.systemTemp.createTempSync('netpilot-picker-');
    addTearDown(() => dir.deleteSync(recursive: true));
    final file = File('${dir.path}/source.yaml')
      ..writeAsStringSync('mode: rule\n');
    final output = File('${dir.path}/diagnostic.txt');
    final key = GlobalKey<NavigatorState>();
    await tester.pumpWidget(
        _app(const SizedBox.shrink(), TargetPlatform.linux, key: key));
    final messenger =
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    const channel = MethodChannel('netpilot/desktop-window');
    var cancel = false;
    messenger.setMockMethodCallHandler(channel, (call) async {
      if (cancel) return null;
      return call.method == 'pickFile' ? file.path : output.path;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
    final dialogs = DesktopFileDialogs(key);
    expect(await tester.runAsync(dialogs.pick),
        (name: 'source.yaml', content: 'mode: rule\n'));
    expect(
        (await tester.runAsync(
                () => dialogs.save('diagnostic.txt', 'desktop report\n')))
            ?.path,
        output.path);
    expect(output.readAsStringSync(), 'desktop report\n');
    cancel = true;
    expect(await dialogs.pick(), isNull);
    expect(await dialogs.save('diagnostic.txt', ''), isNull);
    expect(find.byType(DesktopFileDialog), findsNothing);
  }, skip: !(Platform.isLinux || Platform.isWindows));

  testWidgets('desktop readiness uses the proxy listener at both widths',
      (tester) async {
    final card = ReadinessCard(
      profile: null,
      runtimeConfig: null,
      tunnelStatus: tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
          ingressActive: true,
          nativeOwnerConfirmed: true,
          controlEndpointActive: false),
      notificationPermission: NotificationPermissionView(
          required: true, requested: true, granted: false),
      onOpenAppSettings: () =>
          fail('Desktop has no Android notification settings'),
    );
    for (final width in [360.0, 700.0]) {
      await tester.pumpWidget(
          _app(SizedBox(width: width, child: card), TargetPlatform.linux));
      expect(find.byType(ReadinessRow), findsNWidgets(3));
      expect(find.text('Local proxy running'), findsOneWidget);
      expect(find.text('Notification permission missing'), findsNothing);
      expect(find.byType(OutlinedButton), findsNothing);
    }
  });

  testWidgets(
      'desktop file dialog opens a path, preserves pasted YAML and exports exact report bytes',
      (tester) async {
    final dir = Directory.systemTemp.createTempSync('np6b-files-');
    addTearDown(() => dir.deleteSync(recursive: true));
    final source = File('${dir.path}/rules.yaml')
      ..writeAsStringSync('mode: rule\n');
    final dest = File('${dir.path}/report.txt');
    final key = GlobalKey<NavigatorState>();
    final dialogs = DesktopFileDialogs(key, choosePath: (_) async => null);
    await tester.pumpWidget(
        _app(const SizedBox.shrink(), TargetPlatform.linux, key: key));
    Future<void> submit(String label) async {
      // File I/O and its completion run on the real event loop.
      final button =
          tester.widget<FilledButton>(find.widgetWithText(FilledButton, label));
      await tester.runAsync(button.onPressed! as Future<void> Function());
      await tester.pumpAndSettle();
    }

    final picked = dialogs.pick();
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), source.path);
    await submit('Preview');
    expect(await picked, (name: 'rules.yaml', content: 'mode: rule\n'));
    final pasted = dialogs.pick();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Paste YAML'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'rules: []\n');
    await submit('Preview');
    expect(await pasted, (name: 'desktop-inline', content: 'rules: []\n'));
    final saved = dialogs.save('report.txt', 'redacted report\n');
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), source.path);
    await submit('Save');
    expect(source.readAsStringSync(), 'mode: rule\n');
    expect(find.text('File already exists. Choose a new filename.'),
        findsOneWidget);
    expect(find.byType(DesktopFileDialog), findsOneWidget);
    await tester.enterText(find.byType(TextField), dest.path);
    await submit('Save');
    expect((await saved)?.path, dest.path);
    expect(dest.readAsStringSync(), 'redacted report\n');
    final cancelled = dialogs.pick();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(await cancelled, isNull);
  });
}
