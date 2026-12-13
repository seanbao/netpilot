import 'dart:async';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_transport.dart';
import 'package:netpilot/design/netpilot_haptics.dart';
import 'package:netpilot/design/netpilot_qr_code.dart';
import 'package:netpilot/home/app_settings_sheet.dart';
import 'package:netpilot/help/netpilot_help_center.dart';
import 'package:netpilot/home/home_controller.dart';

import 'support/control_v1_test_support.dart';
import 'support/product_test_fonts.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadProductTestFonts);

  const toggle = Key('lan-proxy-sharing');
  for (final timeout in [false, true]) {
    testWidgets(
        'notification speed never shows an unconfirmed switch and retries reads (timeout=$timeout)',
        (tester) async {
      final held = Completer<Object?>();
      final saved = Completer<Object?>();
      final requests = <Object?>[];
      var reads = 0;
      final messenger = tester.binding.defaultBinaryMessenger;
      messenger.setMockDecodedMessageHandler<Object?>(_channel,
          (message) async {
        final request = message as List;
        if (request.first == 'notificationLiveSpeed') {
          requests.add(request.first);
          if (++reads == 1) return timeout ? held.future : null;
          return reads == 2;
        }
        if (request.first == 'setNotificationLiveSpeed') {
          requests.add(request.first);
          return saved.future;
        }
        return null;
      });
      addTearDown(() => messenger.setMockDecodedMessageHandler(_channel, null));
      await tester.pumpWidget(_settings(AppLanguage.en));
      final tile = find.byKey(const Key('notification-live-speed'));
      final retry = find.byKey(const Key('notification-live-speed-retry'));
      if (timeout) {
        await tester.pump();
        expect(tile, findsNothing);
        expect(find.text('Checking status…'), findsWidgets);
        await tester.pump(const Duration(seconds: 3));
      }
      await tester.pumpAndSettle();
      expect(tile, findsNothing);
      expect(find.text('Status unconfirmed'), findsWidgets);
      expect(requests, ['notificationLiveSpeed']);
      await tester.ensureVisible(retry);
      await tester.tap(retry);
      await tester.pumpAndSettle();
      expect(tester.widget<SwitchListTile>(tile).value, isTrue);
      if (timeout) {
        held.complete(false);
        await tester.pump();
      }
      await tester.tap(tile);
      await tester.pump();
      expect(tile, findsNothing);
      expect(find.text('Applying setting…'), findsOneWidget);
      saved.complete(null);
      await tester.pumpAndSettle();
      expect(retry, findsOneWidget);
      await tester.tap(retry);
      await tester.pumpAndSettle();
      expect(tester.widget<SwitchListTile>(tile).value, isFalse);
      expect(requests, [
        'notificationLiveSpeed',
        'notificationLiveSpeed',
        'setNotificationLiveSpeed',
        'notificationLiveSpeed'
      ]);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  testWidgets(
      '640dp modal on a 1070dp fold leaves the endpoint visible above the QR',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1070, 900);
    addTearDown(tester.view.reset);
    _LanSharingHost(tester);
    final controller = _SettingsController();
    addTearDown(controller.dispose);
    const screen = Key('settings-screen');
    await tester.pumpWidget(RepaintBoundary(
        key: screen,
        child: AppStringsScope(
          language: AppLanguage.zh,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              theme: NetPilotTheme.data()
                  .copyWith(platform: TargetPlatform.android),
              home: Builder(
                  builder: (context) => Scaffold(
                      body: TextButton(
                          onPressed: () => showNetPilotSettingsSheet(context,
                              controller: controller),
                          child: const Text('设置'))))),
        )));
    await tester.tap(find.text('设置'));
    await tester.pumpAndSettle();
    expect(tester.getSize(find.byType(AppSettingsSheet)).width, 640);
    final controls = tester.getRect(find.text('显示与交互'));
    final data = tester.getRect(find.text('应用与数据'));
    expect(data.top, controls.top);
    expect(data.left, greaterThan(controls.right));
    await tester.ensureVisible(find.byKey(toggle));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(toggle));
    await tester.pumpAndSettle();
    final endpoint = find.text('HTTP / SOCKS5: 192.168.255.255:65535');
    await Scrollable.ensureVisible(tester.element(endpoint), alignment: .2);
    await tester.pumpAndSettle();
    final label = tester.getRect(endpoint);
    final qr = tester.getRect(find.byType(NetPilotQrCode));
    expect(qr.size, const Size.square(176));
    expect(qr.top - label.bottom, 12);
    final boundary =
        tester.renderObject<RenderRepaintBoundary>(find.byKey(screen));
    await tester.runAsync(() async {
      final image = await boundary.toImage();
      try {
        final pixels = (await image.toByteData())!;
        var ink = 0;
        for (var y = label.top.ceil(); y < label.bottom.floor(); y++) {
          for (var x = label.left.ceil(); x < label.right.floor(); x++) {
            if (pixels.getUint8((y * image.width + x) * 4) < 80) ink++;
          }
        }
        expect(ink, greaterThan(30),
            reason: 'the QR background must not paint over the endpoint');
      } finally {
        image.dispose();
      }
    });
    tester.view.physicalSize = const Size(360, 780);
    await tester.pumpAndSettle();
    final stackedData = tester.getRect(find.text('应用与数据'));
    final stackedControls = tester.getRect(find.text('显示与交互'));
    expect(stackedData.left, stackedControls.left);
    expect(stackedData.top, greaterThan(stackedControls.bottom));
    expect(tester.widget<SwitchListTile>(find.byKey(toggle)).value, isTrue);
    expect(endpoint, findsOneWidget);
    expect(find.byType(NetPilotQrCode), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final language in AppLanguage.values) {
    final zh = language == AppLanguage.zh;
    for (final size in [
      const Size(360, 640),
      const Size(640, 900),
      const Size(760, 900),
      const Size(1070, 900),
    ]) {
      for (final scale in [1.0, 1.2, 1.3]) {
        testWidgets(
            'LAN sharing at ${language.name} ${size.width}×${size.height} $scale',
            (tester) async {
          tester.view.devicePixelRatio = 1;
          tester.view.physicalSize = size;
          addTearDown(tester.view.reset);
          final host = _LanSharingHost(tester);
          await tester.pumpWidget(_settings(language, scale: scale));
          await tester.pumpAndSettle();

          final tile = find.byKey(toggle);
          final liveSpeed = find.byKey(const Key('notification-live-speed'));
          expect(tester.getTopLeft(tile).dy,
              greaterThan(tester.getTopLeft(liveSpeed).dy));
          expect(tester.widget<SwitchListTile>(tile).value, isFalse);
          expect(find.byType(NetPilotQrCode), findsNothing);
          expect(
            find.text(zh
                ? '仅限受信任的同一 Wi-Fi 或热点设备使用'
                : 'Only share on a trusted Wi-Fi or hotspot'),
            findsOneWidget,
          );
          await tester.ensureVisible(tile);
          await tester.pumpAndSettle();
          expect(tester.getSize(tile).height, greaterThanOrEqualTo(48));
          await tester.tap(tile);
          await tester.pumpAndSettle();

          const address = '192.168.255.255:65535';
          expect(find.text('HTTP / SOCKS5: $address'), findsOneWidget);
          expect(tester.widget<SwitchListTile>(tile).value, isTrue);
          final qr = tester.widget<NetPilotQrCode>(find.byType(NetPilotQrCode));
          final qrRect = tester.getRect(find.byType(NetPilotQrCode));
          final endpoint = tester.getRect(find.text('HTTP / SOCKS5: $address'));
          expect(qrRect.width, inInclusiveRange(168, 184));
          expect(qrRect.height, qrRect.width);
          expect(qrRect.top - endpoint.bottom, inInclusiveRange(0, 48));
          expect(qr.matrix.version, 3);
          expect(find.text(zh ? '共享接口 ap0' : 'Sharing on ap0'), findsOneWidget);
          expect(
              find.text(zh
                  ? '在另一台设备的 Wi-Fi 代理设置中填写此地址'
                  : "Enter this address in the other device's Wi-Fi proxy settings"),
              findsOneWidget);
          expect(
              find.bySemanticsLabel(zh ? '共享代理二维码' : 'Sharing proxy QR code'),
              findsOneWidget);
          for (final label in [
            zh ? '复制地址' : 'Copy IP:Port',
            zh ? '复制代理命令' : 'Copy export cmd',
          ]) {
            final pill = find.widgetWithText(OutlinedButton, label);
            await tester.ensureVisible(pill);
            await tester.pumpAndSettle();
            expect(tester.getSize(pill).height, greaterThanOrEqualTo(48));
            expect(tester.getSize(pill).width, greaterThanOrEqualTo(48));
            await tester.tap(pill);
            await tester.pumpAndSettle();
          }
          expect(host.copies, [
            address,
            'export http_proxy=http://$address https_proxy=http://$address all_proxy=socks5://$address',
          ]);
          expect(host.haptics, 2);

          host.enabled = false;
          host.reason = 'link_changed';
          await tester.pump(const Duration(seconds: 5));
          await tester.pumpAndSettle();
          expect(find.byType(NetPilotQrCode), findsNothing);
          expect(
              find.text(zh
                  ? '网络已更改，共享已关闭'
                  : 'Sharing stopped because the network changed'),
              findsOneWidget);
          expect(tester.widget<SwitchListTile>(tile).value, isFalse);

          await tester.ensureVisible(tile);
          await tester.pumpAndSettle();
          await tester.tap(tile);
          await tester.pumpAndSettle();
          await tester.tap(tile);
          await tester.pumpAndSettle();
          expect(host.toggles, [true, true, false]);
          expect(tester.takeException(), isNull);
          await tester.pumpWidget(const SizedBox.shrink());
        });
      }
    }
  }

  testWidgets(
      'disconnected VPN offers an honest hint and clears retired sharing',
      (tester) async {
    final host = _LanSharingHost(tester)..vpnRunning = false;
    await tester.pumpWidget(_settings(AppLanguage.en));
    await tester.pumpAndSettle();
    final tile = find.byKey(toggle);
    await tester.ensureVisible(tile);
    await tester.pumpAndSettle();
    await tester.tap(tile);
    await tester.pumpAndSettle();
    expect(find.text('Connect the VPN first'), findsOneWidget);
    expect(find.byType(NetPilotQrCode), findsNothing);
    host.vpnRunning = true;
    await tester.pump(const Duration(seconds: 5));
    expect(find.byType(NetPilotQrCode), findsNothing);
    await tester.tap(tile);
    await tester.pumpAndSettle();
    expect(find.byType(NetPilotQrCode), findsOneWidget);
    host.enabled = false;
    await tester.pump(const Duration(seconds: 5));
    await tester.pumpAndSettle();
    expect(tester.widget<SwitchListTile>(tile).value, isFalse);
    expect(find.byType(NetPilotQrCode), findsNothing);
  });

  for (final stop in [false, true]) {
    testWidgets('timed-out enable reconciles and offers idempotent stop=$stop',
        (tester) async {
      final host = _LanSharingHost(tester);
      await tester.pumpWidget(_settings(AppLanguage.en));
      await tester.pumpAndSettle();
      host.holdEnableReply = true;
      host.holdStatus = true;
      await tester.ensureVisible(find.byKey(toggle));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(toggle));
      await tester.pump(const Duration(seconds: 3));
      await tester.pump();
      expect(host.enabled, isTrue);
      expect(find.text('Status unconfirmed'), findsOneWidget);
      expect(find.byKey(toggle), findsNothing);
      final action = find.widgetWithText(OutlinedButton, 'Stop sharing');
      expect(action, findsOneWidget);
      expect(tester.getSize(action).height, greaterThanOrEqualTo(48));
      if (stop) {
        await tester.ensureVisible(action);
        await tester.pumpAndSettle();
        await tester.tap(action);
        await tester.pumpAndSettle();
        expect(host.toggles, [true, false]);
      }
      host.holdStatus = false;
      host.readReply.complete(null); // Obsolete if stop already confirmed.
      await tester.pump();
      await tester.pump(const Duration(seconds: 2));
      await tester.pumpAndSettle();
      expect(tester.widget<SwitchListTile>(find.byKey(toggle)).value, !stop);
      expect(find.text('Status unconfirmed'), findsNothing);
      host.enableReply.complete(null);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets('sharing refreshes only on the visible foreground route',
      (tester) async {
    final host = _LanSharingHost(tester)..enabled = true;
    await tester.pumpWidget(_settings(AppLanguage.en));
    await tester.pumpAndSettle();
    final navigator = Navigator.of(tester.element(find.byKey(toggle)));
    unawaited(navigator
        .push<void>(MaterialPageRoute(builder: (_) => const Scaffold())));
    await tester.pumpAndSettle();
    final before = host.reads;
    await tester.pump(const Duration(seconds: 20));
    expect(host.reads, before);
    navigator.pop();
    await tester.pumpAndSettle();
    expect(host.reads, greaterThan(before));
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    final paused = host.reads;
    await tester.pump(const Duration(seconds: 20));
    expect(host.reads, paused);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpAndSettle();
    expect(host.reads, greaterThan(paused));
    await tester.pumpWidget(const SizedBox.shrink());
    final disposed = host.reads;
    await tester.pump(const Duration(seconds: 20));
    expect(host.reads, disposed);
  });

  testWidgets('Returning from the background waits for a current LAN address',
      (tester) async {
    final host = _LanSharingHost(tester)..enabled = true;
    await tester.pumpWidget(_settings(AppLanguage.en));
    await tester.pumpAndSettle();
    expect(find.byType(NetPilotQrCode), findsOneWidget);
    host.holdStatus = true;
    await tester.pump(const Duration(seconds: 5));
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.paused);
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await tester.pumpAndSettle();
    expect(find.byType(NetPilotQrCode), findsNothing);
    expect(find.text('Copy IP:Port'), findsNothing);
    host.ip = '192.168.1.25';
    host.holdStatus = false;
    host.readReply.complete({
      'enabled': true,
      'active': true,
      'ip': '192.168.255.255',
      'port': host.port,
      'interface': 'ap0',
    });
    await tester.pumpAndSettle();
    expect(find.textContaining('192.168.255.255'), findsNothing);
    expect(find.textContaining('192.168.1.25'), findsOneWidget);
    expect(find.byType(NetPilotQrCode), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final size in const [Size(1070, 900), Size(854, 604)]) {
    testWidgets(
        'Settings keeps each column stable on disclosure and language change at $size',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = size;
      addTearDown(tester.view.reset);
      _LanSharingHost(tester);
      final controller = _SettingsController();
      addTearDown(controller.dispose);
      addTearDown(() => tester.pumpWidget(const SizedBox.shrink()));
      var language = AppLanguage.zh;
      const zh = AppStrings(AppLanguage.zh);
      const en = AppStrings(AppLanguage.en);
      await tester.pumpWidget(StatefulBuilder(
          builder: (context, setState) => AppStringsScope(
                language: language,
                onLanguageChanged: (value) => setState(() => language = value),
                child: MaterialApp(
                    theme: NetPilotTheme.data()
                        .copyWith(platform: TargetPlatform.android),
                    home: Builder(
                        builder: (context) => Scaffold(
                              body: TextButton(
                                onPressed: () => showNetPilotSettingsSheet(
                                    context,
                                    controller: controller),
                                child: const Text('open'),
                              ),
                            ))),
              )));
      Future<void> tap(String text) async {
        final target = find.text(text);
        if (target.hitTestable().evaluate().isEmpty) {
          await tester.ensureVisible(target);
          await tester.pumpAndSettle();
        }
        await tester.tap(target.hitTestable());
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
      }

      await tap('open');
      final close =
          find.bySemanticsIdentifier(appSettingsCloseSemanticsIdentifier);
      final anchor = tester.getTopLeft(close);
      final controls = find.text('显示与交互');
      final initial = tester.getTopLeft(controls);
      await tap(zh.aboutNetPilot);
      expect(find.text(zh.previewStageNotice).hitTestable(), findsOneWidget);
      expect(tester.getTopLeft(close), anchor);
      expect(tester.getTopLeft(controls), initial);
      await tap(zh.aboutNetPilot);
      expect(tester.getTopLeft(controls), initial);
      await tap(zh.privacyAndData);
      await tester.ensureVisible(find.text(zh.privacyRedactionBoundary));
      await tester.pumpAndSettle();
      expect(tester.getTopLeft(controls), initial);
      await tap('English');
      expect(find.text(en.privacyRedactionBoundary), findsOneWidget);
      expect(tester.getTopLeft(close), anchor);
      expect(tester.getTopLeft(find.text('Display and controls')), initial);
      await tap('中文');
      expect(tester.getTopLeft(close), anchor);
      expect(tester.getTopLeft(controls), initial);
      await tester.tap(close);
      await tester.pumpAndSettle();
      expect(find.byType(AppSettingsSheet), findsNothing);
    });
  }

  for (final (mode, size) in const [
    ('slab', Size(390, 844)),
    ('outer', Size(360, 530)),
    ('book', Size(740, 820)),
    ('wide', Size(870, 615)),
    ('short', Size(760, 360)),
  ]) {
    testWidgets(
        'Settings, focused Quick Settings guide and Help remain usable on $mode',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = size;
      addTearDown(tester.view.reset);
      _LanSharingHost(tester);
      final controller = _SettingsController();
      addTearDown(controller.dispose);
      addTearDown(() => tester.pumpWidget(const SizedBox.shrink()));
      const frame = Key('settings-screen');
      var seen = false;
      var opened = false;
      const t = AppStrings(AppLanguage.zh);
      await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.zh,
          onLanguageChanged: (_) {},
          child: MaterialApp(
              debugShowCheckedModeBanner: false,
              theme: NetPilotTheme.data()
                  .copyWith(platform: TargetPlatform.android),
              builder: (context, child) =>
                  RepaintBoundary(key: frame, child: child),
              home: Builder(
                  builder: (context) => Scaffold(
                        appBar: AppBar(title: const Text('NetPilot'), actions: [
                          IconButton(
                              icon: const Icon(Icons.settings_outlined),
                              onPressed: () => showNetPilotSettingsSheet(
                                  context,
                                  controller: controller,
                                  onOpenDiagnostics: () => opened = true)),
                          IconButton(
                              icon: const Icon(Icons.help_outline),
                              onPressed: () => showNetPilotHelpCenter(context)),
                          IconButton(
                              icon: const Icon(
                                  Icons.dashboard_customize_outlined),
                              onPressed: () => showNetPilotSettingsSheet(
                                      context,
                                      controller: controller,
                                      openQuickSettingsGuide: true,
                                      onQuickSettingsAcknowledged: () async {
                                    seen = true;
                                  })),
                        ]),
                      )))));
      Future<void> capture(String name) async {
        expect(tester.takeException(), isNull);
        const output = String.fromEnvironment('NETPILOT_SETTINGS_PREVIEW_DIR');
        if (output.isEmpty) return;
        final boundary =
            tester.renderObject<RenderRepaintBoundary>(find.byKey(frame));
        await tester.runAsync(() async {
          final image = await boundary.toImage(pixelRatio: 2);
          try {
            final bytes =
                await image.toByteData(format: ui.ImageByteFormat.png);
            final file = File('$output/$mode/$name.png');
            await file.parent.create(recursive: true);
            await file.writeAsBytes(bytes!.buffer.asUint8List());
          } finally {
            image.dispose();
          }
        });
      }

      Future<void> tap(Finder item) async {
        await tester.ensureVisible(item);
        await tester.pumpAndSettle();
        await tester.tap(item.hitTestable());
        await tester.pumpAndSettle();
      }

      await tap(find.byIcon(Icons.settings_outlined));
      await capture('settings');
      await tap(find.text(t.aboutNetPilot));
      await capture('about');
      expect(find.text(t.previewStageNotice).hitTestable(), findsOneWidget);
      await tap(find.text(t.aboutNetPilot));
      await tap(find.text(t.diagnostics));
      expect(opened, isTrue);
      await tap(
          find.bySemanticsIdentifier(appSettingsCloseSemanticsIdentifier));
      await tap(find.byIcon(Icons.dashboard_customize_outlined));
      expect(find.text(t.quickSettingsSettingsSteps), findsOneWidget);
      expect(find.text(t.diagnostics), findsNothing);
      expect(find.byKey(toggle), findsNothing);
      await capture('guide');
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(seen, isFalse);
      await tap(find.byIcon(Icons.dashboard_customize_outlined));
      await tap(find.byKey(const Key('quick-settings-guide-acknowledge')));
      expect(seen, isTrue);
      await tap(find.byIcon(Icons.help_outline));
      await capture('help');
      await tap(find.text(t.helpUnderstandStatus));
      await capture('map');
      expect(find.text(t.helpStatusEvidenceBoundary), findsOneWidget);
      await tap(find.text(t.helpDiagnosticsAndRecovery));
      await capture('diagnosis');
      expect(find.text(t.helpDiagnosticsRefresh), findsOneWidget);
      if (mode == 'wide') {
        tester.view.physicalSize = const Size(375, 680);
        await tester.pumpAndSettle();
        expect(find.text(t.helpDiagnosticsAndRecovery).hitTestable(),
            findsOneWidget);
        expect(find.text(t.helpDiagnosticsRefresh), findsOneWidget);
        tester.view.physicalSize = size;
        await tester.pumpAndSettle();
        expect(find.text(t.helpDiagnosticsRefresh), findsOneWidget);
      }
      await tap(find
          .bySemanticsIdentifier(netPilotHelpCenterCloseSemanticsIdentifier));
      expect(find.byType(NetPilotHelpCenterSheet), findsNothing);
    });
  }

  testWidgets('LAN sharing is hidden on non-Android Settings', (tester) async {
    _LanSharingHost(tester);
    await tester
        .pumpWidget(_settings(AppLanguage.en, platform: TargetPlatform.iOS));
    await tester.pumpAndSettle();
    expect(find.byKey(toggle), findsNothing);
  });
}

const _channel = BasicMessageChannel<Object?>(
  'netpilot/android-inspections',
  StandardMessageCodec(),
);

class _SettingsController extends HomeController {
  _SettingsController() : super(bridge: testNetPilotBridge());
  @override
  NetPilotAndroidInspections get androidInspections =>
      const NetPilotAndroidInspections(channel: _channel, lanChannel: _channel);
}

Widget _settings(
  AppLanguage language, {
  double scale = 1,
  TargetPlatform platform = TargetPlatform.android,
}) =>
    AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data().copyWith(platform: platform),
        builder: (context, child) => MediaQuery(
          data: MediaQuery.of(context)
              .copyWith(textScaler: TextScaler.linear(scale)),
          child: child!,
        ),
        home: Scaffold(
          body: AppSettingsSheet(
            androidInspections: const NetPilotAndroidInspections(
                channel: _channel, lanChannel: _channel),
            onOpenBatterySettings: () {},
            haptics: const NetPilotHaptics.forTesting(isAndroid: true),
          ),
        ),
      ),
    );

class _LanSharingHost {
  _LanSharingHost(WidgetTester tester) {
    final messenger = tester.binding.defaultBinaryMessenger;
    messenger.setMockDecodedMessageHandler<Object?>(_channel, (message) async {
      final request = message as List<Object?>;
      switch (request.first) {
        case 'stallHints':
        case 'notificationLiveSpeed':
          return false;
        case 'setLanProxySharing':
          final requested = request[1]! as bool;
          toggles.add(requested);
          enabled = requested && vpnRunning && ip != null;
          reason = !requested
              ? 'disabled'
              : !vpnRunning
                  ? 'vpn_disconnected'
                  : ip == null
                      ? 'no_lan_ipv4'
                      : null;
          if (requested && holdEnableReply) return enableReply.future;
        case 'lanProxyStatus':
          reads++;
          if (holdStatus) return readReply.future;
          break;
        default:
          throw StateError('Unknown inspection ${request.first}');
      }
      final active = enabled && vpnRunning && ip != null;
      return {
        'enabled': enabled,
        'active': active,
        'ip': active ? ip : null,
        'port': active ? port : null,
        'interface': active ? 'ap0' : null,
        'reason': reason,
      };
    });
    messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'Clipboard.setData') {
        copies.add((call.arguments as Map)['text'] as String);
      }
      if (call.method == 'HapticFeedback.vibrate') haptics++;
      return null;
    });
  }

  int reads = 0;
  String? reason;
  bool holdEnableReply = false;
  bool holdStatus = false;
  final enableReply = Completer<Object?>();
  final readReply = Completer<Object?>();
  bool enabled = false;
  bool vpnRunning = true;
  String? ip = '192.168.255.255';
  int port = 65535;
  final toggles = <bool>[];
  final copies = <String>[];
  int haptics = 0;
}
