import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_transport.dart';
import 'package:netpilot/design/netpilot_haptics.dart';
import 'package:netpilot/design/netpilot_qr_code.dart';
import 'package:netpilot/home/app_settings_sheet.dart';

import 'support/product_test_fonts.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadProductTestFonts);

  const toggle = Key('lan-proxy-sharing');
  for (final language in AppLanguage.values) {
    final zh = language == AppLanguage.zh;
    for (final size in [const Size(360, 640), const Size(760, 900)]) {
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
          expect(qr.matrix.version, 3);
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
            'export http_proxy=http://$address https_proxy=http://$address',
          ]);
          expect(host.haptics, 2);

          host.ip = '169.254.19.7';
          host.port = 40200;
          await tester.pump(const Duration(seconds: 1));
          await tester.pumpAndSettle();
          expect(
              find.text('HTTP / SOCKS5: 169.254.19.7:40200'), findsOneWidget);
          expect(find.text('HTTP / SOCKS5: $address'), findsNothing);

          host.ip = null;
          await tester.pump(const Duration(seconds: 1));
          await tester.pumpAndSettle();
          expect(find.byType(NetPilotQrCode), findsNothing);
          expect(
            find.text(
                zh ? '请先连接 Wi-Fi 或开启热点' : 'Connect to Wi-Fi or hotspot first'),
            findsOneWidget,
          );
          await tester.ensureVisible(tile);
          await tester.pumpAndSettle();
          await tester.tap(tile);
          await tester.pumpAndSettle();
          expect(host.toggles, [true, false]);
          expect(tester.widget<SwitchListTile>(tile).value, isFalse);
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
    await tester.pump(const Duration(seconds: 1));
    await tester.pumpAndSettle();
    expect(find.byType(NetPilotQrCode), findsOneWidget);
    host
      ..vpnRunning = false
      ..enabled = false;
    await tester.pump(const Duration(seconds: 1));
    await tester.pumpAndSettle();
    expect(tester.widget<SwitchListTile>(tile).value, isFalse);
    expect(find.byType(NetPilotQrCode), findsNothing);
  });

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
            androidInspections:
                const NetPilotAndroidInspections(channel: _channel),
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
        case 'notificationLiveSpeed':
          return false;
        case 'setLanProxySharing':
          enabled = request[1]! as bool;
          toggles.add(enabled);
        case 'lanProxyStatus':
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
        'reason': !enabled
            ? 'disabled'
            : !vpnRunning
                ? 'vpn_disconnected'
                : !active
                    ? 'no_lan_ipv4'
                    : null,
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

  bool enabled = false;
  bool vpnRunning = true;
  String? ip = '192.168.255.255';
  int port = 65535;
  final toggles = <bool>[];
  final copies = <String>[];
  int haptics = 0;
}
