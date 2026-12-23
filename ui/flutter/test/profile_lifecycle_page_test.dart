import 'dart:convert';
import 'dart:async';
import 'dart:typed_data';
import 'dart:io';
import 'dart:ui' as ui;

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart'
    show
        BasicMessageChannel,
        MethodCall,
        MethodChannel,
        PlatformException,
        StandardMessageCodec,
        StandardMethodCodec,
        SystemChannels;
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_app.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/android_launch_handoff.dart'
    show AndroidSubscriptionHandoff, AndroidYamlHandoff;
import 'package:netpilot/bridge/control_v1_transport.dart'
    show androidLaunchHandoffs, scanAndroidSubscriptionQr;
import 'package:netpilot/platform/desktop/desktop_window_channel.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/bridge/subscription_url_prefill.dart';
import 'package:netpilot/config/config_widgets.dart';
import 'package:netpilot/design/netpilot_qr_code.dart';
import 'package:netpilot/profile/profile_lifecycle_page.dart';

import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_page_presenter.dart';
import 'package:netpilot/home/home_dialogs.dart';
import 'package:netpilot/home/home_shell.dart';
import 'package:netpilot/home/simple_home_page.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_scope/app_vpn_scope_page.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/home/home_connection_controls.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'support/control_v1_test_support.dart';
import 'support/controller_owner.dart';
import 'support/enhancement_cache_fixtures.dart' show CacheIntentStore;
import 'support/product_test_fonts.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(loadProductTestFonts);

  testWidgets(
      'raw YAML export reads the confirmed saved bytes through the presenter',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(360, 640);
    tester.platformDispatcher.textScaleFactorTestValue = 1.3;
    addTearDown(tester.view.reset);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    MockBridge.reset();
    final h = _Harness();
    final host = _YamlExportHost(h.client);
    final bridge = testNetPilotBridge(controlV1Client: host);
    final yaml = '# 已保存\r\n${sampleConfig.trimRight()}\r\n\r\n';
    await bridge.saveProfile(yaml, sourceName: '../Daily:工作?.YML');
    final controller = HomeController(bridge: bridge);
    await controller.start();
    await tester.pumpWidget(TestControllerOwner(
        controller: controller,
        child: AppStringsScope(
            language: AppLanguage.en,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                theme: NetPilotTheme.data(),
                home: Builder(
                    builder: (context) => Scaffold(
                        body: TextButton(
                            onPressed: () => HomePagePresenter(
                                    controller: controller,
                                    dialogs: HomeDialogs(context))
                                .openProfileMaintenance(context),
                            child: const Text('Open profile'))))))));
    await tester.tap(find.text('Open profile'));
    await _frame(tester);
    await h.openTask(tester, 'backups');
    final export = find.byKey(const Key('profile-export-raw-yaml'));
    Future<void> request() async {
      await h.reveal(tester, export);
      await tester.tap(export);
      await _frame(tester);
      expect(find.textContaining('proxy server addresses and credentials'),
          findsOneWidget);
    }

    final initialReads = host.contentReads;
    await request();
    await tester.tap(find.text('Cancel'));
    await _frame(tester);
    expect(host.contentReads, initialReads);
    expect(host.exports, isEmpty);

    for (final (outcome, feedback) in [
      ('saved', 'Raw YAML exported.'),
      ('cancelled', 'YAML export cancelled.'),
      ('error', 'YAML export could not be confirmed.'),
    ]) {
      host.outcome = outcome;
      await request();
      await tester.tap(find.text('Choose location'));
      await _frame(tester);
      await h.reveal(tester, find.textContaining(feedback));
      expect(host.exports.last, ('Daily_工作_.yaml', yaml));
      expect(tester.takeException(), isNull);
    }
    expect(host.contentReads, initialReads + 3);
    expect(host.exports, hasLength(3));
    expect(h.client.backups, isEmpty);
    await request();
    controller.contentController.text += '# unsaved draft';
    await _frame(tester);
    await tester.tap(find.text('Choose location'));
    await _frame(tester);
    await h.reveal(tester, export);
    expect(tester.widget<OutlinedButton>(export).onPressed, isNull);
    expect(host.exports, hasLength(3));
    expect(host.contentReads, initialReads + 3);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final language in AppLanguage.values) {
    for (final scale in [1.0, 1.3]) {
      testWidgets(
          'subscription QR shares the exact entered HTTPS URL at $scale / ${language.name}',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = const Size(360, 640);
        addTearDown(tester.view.reset);
        final zh = language == AppLanguage.zh;
        final url = 'https://feed.example/订阅?key=${'a1%2B' * 32}';
        final writes = <String>[];
        // The older Android path has no sensitive clipboard writer.
        const privacy = BasicMessageChannel<Object?>(
            'netpilot/android-subscription-privacy', StandardMessageCodec());
        final messenger = tester.binding.defaultBinaryMessenger;
        messenger.setMockDecodedMessageHandler(privacy, (_) async => false);
        addTearDown(
            () => messenger.setMockDecodedMessageHandler(privacy, null));
        _mockClipboard(() async => null, onWrite: writes.add);
        final h = _Harness(language: language);
        await h.mount(tester,
            creationSource: ProfileCreationSource.subscription, scale: scale);
        final field = find.byKey(const Key('subscription-import-url'));
        final show = find.byKey(const Key('subscription-show-qr'));
        for (final port in [
          '0',
          '65536',
          '-1',
          'oops',
          '999999999999',
          '9' * 80
        ]) {
          final malformed = 'https://feed.example:$port/sub';
          expect(subscriptionPrefillUri(malformed), isNull);
          await tester.enterText(field, malformed);
          await _frame(tester);
          expect(tester.takeException(), isNull);
          expect(show, findsNothing);
        }
        await tester.enterText(field, 'http://feed.example/invalid');
        await _frame(tester);
        expect(show, findsNothing);
        await tester.enterText(field, url);
        await _frame(tester);
        await h.reveal(tester, show);
        await tester.tap(show);
        await tester.pumpAndSettle();
        expect(
            find.text(zh
                ? '二维码包含完整订阅链接，请仅在可信设备扫码'
                : 'This QR code contains the full subscription URL. Only scan it on a trusted device.'),
            findsOneWidget);
        final qr = tester.widget<NetPilotQrCode>(find.byType(NetPilotQrCode));
        final expected = NetPilotQrMatrix.encode(url);
        expect(qr.matrix.size, expected.size);
        for (var y = 0; y < expected.size; y++) {
          expect(
              [for (var x = 0; x < expected.size; x++) qr.matrix.isDark(x, y)],
              [for (var x = 0; x < expected.size; x++) expected.isDark(x, y)]);
        }
        expect(qr.semanticLabel, isNot(contains('key=')));
        expect(writes, isEmpty);
        await tester.tap(find.text(zh ? '复制链接' : 'Copy URL'));
        await tester.pumpAndSettle();
        expect(writes, [url]);
        expect(h.client.downloads, isEmpty);
        expect(h.client.subscriptions, isEmpty);
        expect(tester.takeException(), isNull);
      });
    }
  }

  testWidgets(
      'saved sharing uses the exact URL and editing can copy an oversized link',
      (tester) async {
    final h = _Harness();
    const saved = 'https://example.com/private?key=fixture%2Btoken';
    h.client.subscriptionUrl = saved;
    final writes = <String>[];
    const privacy = BasicMessageChannel<Object?>(
        'netpilot/android-subscription-privacy', StandardMessageCodec());
    final calls = <Object?>[];
    final messenger = tester.binding.defaultBinaryMessenger;
    messenger.setMockDecodedMessageHandler(privacy, (message) async {
      calls.add(message);
      if (message case ['copySensitive', String text]) writes.add(text);
      return true;
    });
    addTearDown(() => messenger.setMockDecodedMessageHandler(privacy, null));
    await h.mount(tester);
    expect(find.textContaining('fixture%2Btoken'), findsNothing);
    final show = find.byKey(const Key('subscription-show-qr'));
    await h.reveal(tester, show);
    await tester.tap(show);
    await tester.pumpAndSettle();
    expect(find.byType(NetPilotQrCode), findsOneWidget);
    await tester.tap(find.text('Copy URL'));
    await tester.pumpAndSettle();
    expect(writes, [saved]);
    expect(calls, [
      ['secureWindow', true],
      ['secureWindow', false],
      ['copySensitive', saved],
    ]);
    final edit = find.text('Edit URL');
    await h.reveal(tester, edit);
    await tester.tap(edit);
    await _frame(tester);
    final edited = 'https://example.com/?key='.padRight(667, 'a');
    await tester.enterText(find.byType(TextField), edited);
    await tester.pumpAndSettle();
    final editShare =
        find.descendant(of: find.byType(AlertDialog), matching: show);
    await tester.ensureVisible(editShare);
    await tester.tap(editShare);
    await tester.pumpAndSettle();
    expect(
        find.textContaining('too long for a single QR code'), findsOneWidget);
    expect(find.byType(NetPilotQrCode), findsNothing);
    await tester.tap(find.text('Copy URL'));
    await tester.pumpAndSettle();
    expect(writes, [saved, edited]);
    expect(h.client.subscriptions, isEmpty);
    expect(h.client.downloads, isEmpty);
  });

  for (final language in AppLanguage.values) {
    for (final scale in [1.0, 1.2, 1.3]) {
      testWidgets(
          'manual quota and expiry fit at $scale in ${language.name} without downloading',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = const Size(360, 800);
        addTearDown(tester.view.reset);
        final h = _Harness(language: language);
        final expires = DateTime(2030, 5, 10);
        final captured = DateTime.now();
        final zh = language == AppLanguage.zh;
        h.client.quota = (
          remaining: 0,
          total: 2000000000,
          expires: expires,
          captured: captured
        );
        await h.mount(tester, scale: scale);
        final card = find.byKey(const Key('subscription-session-quota'));
        await h.reveal(tester, card);
        expect(
            find.descendant(
                of: card,
                matching: find.text(zh
                    ? '剩余 0.00 GB / 总计 2.00 GB'
                    : '0.00 GB left / 2.00 GB total')),
            findsOneWidget);
        final bar = find.descendant(
            of: card, matching: find.byType(LinearProgressIndicator));
        expect(tester.widget<LinearProgressIndicator>(bar).value, 0);
        expect(
            find.descendant(
                of: card,
                matching: find.textContaining(zh ? '刚才检查' : 'Checked ')),
            findsOneWidget);
        expect(h.client.downloads, isEmpty);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
        h.client.quota = (
          remaining: null,
          total: null,
          expires: expires,
          captured: captured
        );
        await h.mount(tester, scale: scale);
        await h.reveal(tester, card);
        expect(
            find.descendant(
                of: card,
                matching: find.textContaining(zh ? '到期日' : 'Expires')),
            findsOneWidget);
        expect(bar, findsNothing);
        expect(h.client.downloads, isEmpty);
        expect(tester.takeException(), isNull);
      });
    }
  }

  testWidgets(
      'scanning a new source keeps a typed name and disarms the old address',
      (tester) async {
    _mockClipboard(() async => null);
    final h = _Harness();
    final pending = Completer<AndroidSubscriptionHandoff?>();
    await h.mount(tester,
        creationSource: ProfileCreationSource.subscription,
        scanSubscriptionQr: (_) => pending.future);
    final url = find.byKey(const Key('subscription-import-url'));
    final name = find.byKey(const Key('subscription-import-name'));
    final scan = find.byKey(const Key('subscription-import-scan-qr'));
    final download = find.byKey(const Key('subscription-import-download'));
    final trusted = find.byKey(const Key('subscription-trusted-lan'));
    await tester.enterText(url, 'https://original.example/config');
    await tester.enterText(name, 'Work');
    await h.reveal(tester, trusted);
    await tester.tap(trusted);
    await _frame(tester);
    expect(tester.widget<CheckboxListTile>(trusted).value, isTrue);
    await h.reveal(tester, scan);
    await tester.tap(scan);
    await _frame(tester);
    expect(tester.widget<FilledButton>(download).onPressed, isNull);
    pending.complete(const AndroidSubscriptionHandoff(
        url: 'https://new.example/config', name: 'Suggested'));
    await _frame(tester);
    expect(tester.widget<TextField>(name).controller!.text, 'Work');
    expect(tester.widget<TextField>(url).controller!.text,
        'https://new.example/config');
    expect(tester.widget<CheckboxListTile>(trusted).value, isFalse);
    final clear = find.byTooltip('Clear subscription URL');
    await h.reveal(tester, clear);
    await tester.tap(clear);
    await _frame(tester);
    expect(tester.widget<TextField>(url).controller!.text, isEmpty);
    expect(tester.widget<TextField>(name).controller!.text, 'Work');
    expect(tester.widget<FilledButton>(download).onPressed, isNull);
    expect(h.client.downloads, isEmpty);
    expect(h.client.applies, isEmpty);
  });

  for (final language in AppLanguage.values) {
    testWidgets('QR scan only prefills the subscription at 1.3x $language',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(320, 640);
      addTearDown(tester.view.reset);
      _mockClipboard(() async => null);
      const channel = BasicMessageChannel<Object?>(
          'netpilot/android-subscription-qr.v1', StandardMessageCodec());
      final messenger = tester.binding.defaultBinaryMessenger;
      final requests = <Object?>[];
      messenger.setMockDecodedMessageHandler(channel, (message) async {
        requests.add(message);
        return {
          'kind': 'subscription',
          'url': 'https://example.com/sub.yaml',
          'name': 'Travel'
        };
      });
      addTearDown(() => messenger.setMockDecodedMessageHandler(channel, null));
      final h = _Harness(language: language);
      await h.mount(tester,
          creationSource: ProfileCreationSource.subscription,
          scanSubscriptionQr: scanAndroidSubscriptionQr,
          scale: 1.3);
      expect(requests, isEmpty);
      final scan = find.byKey(const Key('subscription-import-scan-qr'));
      await tester.ensureVisible(scan);
      expect(tester.getSize(scan).height, greaterThanOrEqualTo(48));
      expect(find.text(language == AppLanguage.zh ? '扫码导入' : 'Scan QR'),
          findsOneWidget);
      await tester.tap(scan);
      await tester.pumpAndSettle();
      expect(requests, [language == AppLanguage.zh ? 'zh' : 'en']);
      expect(
          tester
              .widget<TextField>(
                  find.byKey(const Key('subscription-import-url')))
              .controller!
              .text,
          'https://example.com/sub.yaml');
      expect(
          tester
              .widget<TextField>(
                  find.byKey(const Key('subscription-import-name')))
              .controller!
              .text,
          'Travel');
      expect(h.client.downloads, isEmpty);
      expect(h.client.applies, isEmpty);
      expect(tester.takeException(), isNull);
    });
  }

  for (final language in AppLanguage.values) {
    for (final scale in [1.2, 1.3]) {
      testWidgets(
          'clipboard stays private until Paste is tapped at $scale $language',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = const Size(320, 640);
        addTearDown(tester.view.resetDevicePixelRatio);
        addTearDown(tester.view.resetPhysicalSize);
        const copied = 'https://example.com/private-feed?token=private-token';
        var reads = 0;
        _mockClipboard(() async {
          reads++;
          return {'text': copied};
        });
        final h = _Harness(language: language);
        await h.mount(tester,
            creationSource: ProfileCreationSource.subscription, scale: scale);

        final chip = find.byKey(const Key('subscription-import-clipboard'));
        final url = find.byKey(const Key('subscription-import-url'));
        expect(tester.widget<TextField>(url).controller!.text, isEmpty);
        expect(reads, 0);
        expect(find.textContaining('example.com'), findsNothing);
        expect(
            find.descendant(
                of: chip,
                matching: find
                    .text(language == AppLanguage.zh ? '粘贴链接' : 'Paste link')),
            findsOneWidget);
        expect(find.textContaining('private-token'), findsNothing);
        expect(find.textContaining('private-feed'), findsNothing);
        expect(tester.getSize(chip).height, greaterThanOrEqualTo(48));
        expect(tester.takeException(), isNull);

        await tester.tap(chip);
        await _frame(tester);
        expect(reads, 1);
        expect(tester.widget<TextField>(url).controller!.text, copied);
        expect(chip, findsNothing);
        expect(h.client.downloads, isEmpty);
        expect(h.client.applies, isEmpty);
        expect(tester.takeException(), isNull);
      });
    }
  }

  const importPlatforms = TargetPlatformVariant({
    TargetPlatform.android,
    TargetPlatform.linux,
    TargetPlatform.windows,
  });
  for (final (scheme, existingName) in [
    ('clash', ''),
    ('netpilot', 'My name')
  ]) {
    testWidgets('clipboard $scheme link fills only empty fields on tap',
        (tester) async {
      const url = 'https://feed.example/private?token=a+b%2Bc';
      final link =
          '$scheme://install-config?url=${Uri.encodeComponent(url)}&name=Work%20profile';
      _mockClipboard(() async => {'text': link});
      final h = _Harness();
      await h.mount(tester, creationSource: ProfileCreationSource.subscription);
      final chip = find.byKey(const Key('subscription-import-clipboard'));
      final urlField = find.byKey(const Key('subscription-import-url'));
      final nameField = find.byKey(const Key('subscription-import-name'));
      expect(find.textContaining('feed.example'), findsNothing);
      expect(find.textContaining('token='), findsNothing);
      expect(find.text('Work profile'), findsNothing);
      expect(tester.widget<TextField>(urlField).controller!.text, isEmpty);
      expect(tester.widget<TextField>(nameField).controller!.text, isEmpty);
      if (existingName.isNotEmpty) {
        await tester.enterText(nameField, existingName);
      }
      await tester.ensureVisible(chip);
      await tester.tap(chip);
      await _frame(tester);
      expect(tester.widget<TextField>(urlField).controller!.text, url);
      expect(tester.widget<TextField>(nameField).controller!.text,
          existingName.isEmpty ? 'Work profile' : existingName);
      expect(chip, findsNothing);
      expect(h.client.downloads, isEmpty);
      expect(h.client.previews, isEmpty);
      expect(h.client.applies, isEmpty);
    }, variant: importPlatforms);
  }

  for (final language in AppLanguage.values) {
    testWidgets(
        'paste unwraps a long install link for review in ${language.name}',
        (tester) async {
      final url = 'https://feed.example/${'a+' * 1100}?key=opaque%2Btail';
      final link =
          'NetPilot://install-config?url=${Uri.encodeComponent(url)}&name=Travel';
      expect(link.length, greaterThan(4096));
      String? clipboard;
      _mockClipboard(() async => {'text': clipboard});
      final h = _Harness(language: language);
      await h.mount(tester, creationSource: ProfileCreationSource.subscription);
      final field = find.byKey(const Key('subscription-import-url'));
      final name = find.byKey(const Key('subscription-import-name'));
      final download = find.byKey(const Key('subscription-import-download'));
      final userNamed = language == AppLanguage.zh;
      if (userNamed) await tester.enterText(name, '我的配置');
      clipboard = link;
      await tester.showKeyboard(field);
      final editable =
          find.descendant(of: field, matching: find.byType(EditableText));
      await tester
          .state<EditableTextState>(editable)
          .pasteText(SelectionChangedCause.toolbar);
      await _frame(tester);
      expect(tester.widget<TextField>(field).controller!.text, url);
      expect(tester.widget<TextField>(name).controller!.text,
          userNamed ? '我的配置' : 'Travel');
      expect(
          find.text(userNamed
              ? '已提取订阅地址，请核对后再下载。'
              : 'Subscription URL extracted. Review it before downloading.'),
          findsOneWidget);
      expect(h.client.downloads, isEmpty);
      expect(h.client.previews, isEmpty);
      expect(h.client.applies, isEmpty);
      await h.reveal(tester, download);
      await tester.tap(download);
      await _frame(tester);
      expect(h.client.downloads.single.$1, url);
      expect(
          h.client.previews.single.sourceName, userNamed ? '我的配置' : 'Travel');
      expect(h.client.applies, isEmpty);
    }, variant: importPlatforms);
  }

  testWidgets(
      'typing an install link preserves the full input until keyboard submission',
      (tester) async {
    final h = _Harness();
    await h.mount(tester, creationSource: ProfileCreationSource.subscription);
    final field = find.byKey(const Key('subscription-import-url'));
    final name = find.byKey(const Key('subscription-import-name'));
    const url = 'https://feed.example/sub?key=a+b';
    const link = 'clash://install-config?url=$url&name=Travel';
    await tester.showKeyboard(field);
    for (var end = 1; end <= link.length; end++) {
      tester.testTextInput.enterText(link.substring(0, end));
    }
    expect(tester.widget<TextField>(field).controller!.text, link);
    await tester.testTextInput.receiveAction(TextInputAction.next);
    await _frame(tester);
    expect(tester.widget<TextField>(field).controller!.text, url);
    expect(tester.widget<TextField>(name).controller!.text, 'Travel');
    expect(h.client.downloads, isEmpty);
    expect(h.client.previews, isEmpty);
    expect(h.client.applies, isEmpty);
  });

  testWidgets(
      'oversized paste stays invalid through submission without truncation',
      (tester) async {
    final h = _Harness(language: AppLanguage.en);
    await h.mount(tester, creationSource: ProfileCreationSource.subscription);
    final field = find.byKey(const Key('subscription-import-url'));
    final download = find.byKey(const Key('subscription-import-download'));
    final link =
        'clash://install-config?url=https://feed.example&extra=${'a' * maxSubscriptionPrefillInputLength}';
    await tester.enterText(field, link);
    expect(tester.widget<TextField>(field).controller!.text, link);
    await h.reveal(tester, download);
    await tester.tap(download);
    await _frame(tester);
    expect(find.text('Enter a valid HTTPS subscription URL.'), findsOneWidget);
    expect(h.client.downloads, isEmpty);
    expect(h.client.previews, isEmpty);
    expect(h.client.applies, isEmpty);
  });

  testWidgets(
      'IME commit leaves an incremental install link editable until submission',
      (tester) async {
    final h = _Harness();
    await h.mount(tester, creationSource: ProfileCreationSource.subscription);
    final field = find.byKey(const Key('subscription-import-url'));
    const url = 'https://feed.example/work';
    const link = 'netpilot://install-config?url=$url&name=Travel';
    await tester.showKeyboard(field);
    const composing = TextEditingValue(
        text: link,
        selection: TextSelection.collapsed(offset: link.length),
        composing: TextRange(start: 0, end: link.length));
    tester.testTextInput.updateEditingValue(composing);
    expect(tester.widget<TextField>(field).controller!.text, link);
    tester.testTextInput
        .updateEditingValue(composing.copyWith(composing: TextRange.empty));
    expect(tester.widget<TextField>(field).controller!.text, link);
    await tester.testTextInput.receiveAction(TextInputAction.next);
    await _frame(tester);
    expect(tester.widget<TextField>(field).controller!.text, url);
    expect(h.client.downloads, isEmpty);
    expect(h.client.previews, isEmpty);
    expect(h.client.applies, isEmpty);
  });

  testWidgets('Paste uses the latest link after leaving the import form',
      (tester) async {
    var copied = 'https://example.com/old';
    var reads = 0;
    _mockClipboard(() async {
      reads++;
      return {'text': copied};
    });
    final h = _Harness();
    await h.mount(tester, creationSource: ProfileCreationSource.subscription);
    final paste = find.byKey(const Key('subscription-import-clipboard'));
    final field = find.byKey(const Key('subscription-import-url'));
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    copied = 'https://example.com/new';
    tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    await _frame(tester);
    expect(reads, 0);
    await tester.tap(paste);
    await _frame(tester);
    expect(reads, 1);
    expect(tester.widget<TextField>(field).controller!.text, copied);
    expect(h.client.downloads, isEmpty);
    expect(h.client.previews, isEmpty);
    expect(h.client.applies, isEmpty);
  });

  testWidgets('empty clipboard stays retryable without requesting a download',
      (tester) async {
    String? copied;
    _mockClipboard(() async => copied == null ? null : {'text': copied});
    final h = _Harness();
    await h.mount(tester, creationSource: ProfileCreationSource.subscription);
    final paste = find.byKey(const Key('subscription-import-clipboard'));
    final field = find.byKey(const Key('subscription-import-url'));
    await tester.tap(paste);
    await _frame(tester);
    expect(find.text('No text on the clipboard.'), findsOneWidget);
    expect(tester.widget<TextField>(field).controller!.text, isEmpty);
    copied = 'https://feed.example/config';
    await tester.tap(paste);
    await _frame(tester);
    expect(find.text('No text on the clipboard.'), findsNothing);
    expect(tester.widget<TextField>(field).controller!.text, copied);
    expect(h.client.downloads, isEmpty);
  });

  for (final (label, copied) in [
    ('plain text', 'a note from the clipboard'),
    ('an HTTP subscription', 'http://example.com/profile.yaml'),
    ('a file URL', 'file:///saved.yaml'),
    ('multiple URLs', 'https://one.example\nhttps://two.example'),
    (
      'duplicate install URLs',
      'netpilot://install-config?url=https://one.example&url=https://two.example'
    ),
  ]) {
    testWidgets('import ignores $label on the clipboard', (tester) async {
      _mockClipboard(() async => {'text': copied});
      final h = _Harness();
      await h.mount(tester, creationSource: ProfileCreationSource.subscription);
      await tester.tap(find.byKey(const Key('subscription-import-clipboard')));
      await _frame(tester);
      expect(
          find.text('Copy one valid HTTPS subscription link.'), findsOneWidget);
      final field = find.byKey(const Key('subscription-import-url'));
      expect(tester.widget<TextField>(field).controller!.text, isEmpty);
      expect(find.textContaining(copied), findsNothing);
      expect(h.client.downloads, isEmpty);
    });
  }

  testWidgets('clipboard denial leaves manual subscription entry available',
      (tester) async {
    _mockClipboard(() async => throw PlatformException(code: 'denied'));
    final h = _Harness();
    await h.mount(tester, creationSource: ProfileCreationSource.subscription);
    await tester.tap(find.byKey(const Key('subscription-import-clipboard')));
    await _frame(tester);
    expect(find.text('Could not read the clipboard. Enter the link manually.'),
        findsOneWidget);
    final field = find.byKey(const Key('subscription-import-url'));
    expect(
        tester
            .widget<EditableText>(
                find.descendant(of: field, matching: find.byType(EditableText)))
            .focusNode
            .hasFocus,
        isTrue);
    await tester.enterText(field, 'https://manual.example');
    await _frame(tester);
    expect(find.text('Could not read the clipboard. Enter the link manually.'),
        findsNothing);
    expect(h.client.downloads, isEmpty);
    expect(tester.takeException(), isNull);
  });

  testWidgets('late clipboard reply is ignored after the field was edited',
      (tester) async {
    final reply = Completer<Object?>();
    _mockClipboard(() => reply.future);
    final h = _Harness();
    await h.mount(tester, creationSource: ProfileCreationSource.subscription);
    final field = find.byKey(const Key('subscription-import-url'));
    await tester.tap(find.byKey(const Key('subscription-import-clipboard')));
    await tester.pump();
    await tester.enterText(field, 'https://typed.example');
    await tester.enterText(field, '');
    reply.complete({'text': 'https://copied.example'});
    await _frame(tester);
    expect(
        find.byKey(const Key('subscription-import-clipboard')), findsOneWidget);
    expect(tester.widget<TextField>(field).controller!.text, isEmpty);
    expect(h.client.downloads, isEmpty);
  });

  for (final timeout in [false, true]) {
    testWidgets(
        'a newer paste wins over an old read after ${timeout ? 'timeout' : 'leaving the app'}',
        (tester) async {
      var reads = 0;
      final pending = Completer<Object?>();
      _mockClipboard(() async =>
          ++reads == 1 ? pending.future : {'text': 'https://new.example'});
      final h = _Harness();
      await h.mount(tester, creationSource: ProfileCreationSource.subscription);
      final paste = find.byKey(const Key('subscription-import-clipboard'));
      final field = find.byKey(const Key('subscription-import-url'));
      await tester.tap(paste);
      await tester.pump();
      if (timeout) {
        await tester.pump(const Duration(seconds: 6));
      } else {
        tester.binding
            .handleAppLifecycleStateChanged(AppLifecycleState.inactive);
        tester.binding
            .handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      }
      await _frame(tester);
      expect(reads, 1);
      await tester.tap(paste);
      await _frame(tester);
      pending.complete({'text': 'https://stale.example'});
      await _frame(tester);
      expect(reads, 2);
      expect(tester.widget<TextField>(field).controller!.text,
          'https://new.example');
      expect(h.client.downloads, isEmpty);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('duplicate Paste starts one read and a newer QR scan wins',
      (tester) async {
    final pending = Completer<Object?>();
    var reads = 0;
    _mockClipboard(() {
      reads++;
      return pending.future;
    });
    final h = _Harness();
    await h.mount(tester,
        creationSource: ProfileCreationSource.subscription,
        scanSubscriptionQr: (_) async => const AndroidSubscriptionHandoff(
            url: 'https://scan.example/config', name: 'Scanner'));
    final paste = find.byKey(const Key('subscription-import-clipboard'));
    final field = find.byKey(const Key('subscription-import-url'));
    final name = find.byKey(const Key('subscription-import-name'));
    await tester.tap(paste);
    await tester.tap(paste);
    await tester.pump();
    expect(reads, 1);
    await tester.tap(find.byKey(const Key('subscription-import-scan-qr')));
    await _frame(tester);
    pending.complete({'text': 'https://stale.example'});
    await _frame(tester);
    expect(tester.widget<TextField>(field).controller!.text,
        'https://scan.example/config');
    expect(tester.widget<TextField>(name).controller!.text, 'Scanner');
    expect(h.client.downloads, isEmpty);
    expect(h.client.previews, isEmpty);
    expect(h.client.applies, isEmpty);
  });

  testWidgets(
      'wide profile menu distinguishes normalized duplicate names and selects the exact record',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1070, 900);
    addTearDown(tester.view.reset);
    MockBridge.reset();
    final bridge = _LaunchBridge();
    await bridge.saveProfile(sampleConfig, sourceName: 'Travel.yaml');
    final chosen = await bridge.saveProfile('$sampleConfig\n# work',
        sourceName: 'Travel.yml');
    await bridge.saveProfile('$sampleConfig\n# home', sourceName: 'Home.yaml');
    final profiles = (await bridge.listProfiles()).profiles;
    final matches =
        profiles.where((p) => p.sourceName.startsWith('Travel')).toList();
    expect(matches, hasLength(2));
    await tester.pumpWidget(NetPilotApp(bridge: bridge));
    await tester.pumpAndSettle();
    await tester.tap(find.byType(PopupMenuButton<ProfileSummaryView>));
    await tester.pumpAndSettle();
    expect(find.text('Travel'), findsNWidgets(2));
    String subtitle(ProfileSummaryView p) =>
        '${p.sourceName} · ${p.contentSha256.split(':').last.substring(0, 12)}';
    for (final profile in matches) {
      expect(find.text(subtitle(profile)), findsOneWidget);
    }
    await tester.tap(find
        .text(subtitle(matches.singleWhere((p) => p.id == chosen.profileId))));
    await tester.pumpAndSettle();
    expect((await bridge.listProfiles()).activeProfileId, chosen.profileId);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a desktop batch waits for each preview decision',
      (tester) async {
    MockBridge.reset();
    final bridge = _LaunchBridge();
    final window = DesktopWindowChannel(
        parseHandoff: (name) async =>
            AndroidYamlHandoff(name: name, content: sampleConfig));
    addTearDown(window.dispose);
    const wire = MethodChannel('netpilot/desktop-window');
    final messenger =
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(wire, (_) async => null);
    addTearDown(() => messenger.setMockMethodCallHandler(wire, null));
    await tester.pumpWidget(NetPilotApp(
        bridge: bridge,
        desktopPlatform: TargetPlatform.linux,
        desktopWindow: window));
    await tester.pumpAndSettle();
    tester.element(find.byType(HomeShell)).setAppLanguage(AppLanguage.en);
    await messenger.handlePlatformMessage(
        wire.name,
        wire.codec.encodeMethodCall(const MethodCall(
            'launchHandoff', ['first.yaml', 'second.yml', 'third.yaml'])),
        null);
    await tester.pumpAndSettle();
    final preview = find.byType(ImportProfilePreviewDialog);
    String shown() =>
        tester.widget<ImportProfilePreviewDialog>(preview).profile.sourceName;
    expect(shown(), 'first.yaml');
    expect((await bridge.listProfiles()).profiles, isEmpty);
    await tester
        .tap(find.descendant(of: preview, matching: find.text('Cancel')));
    await tester.pumpAndSettle();
    expect(shown(), 'second.yml');
    await tester
        .tap(find.descendant(of: preview, matching: find.byType(FilledButton)));
    await tester.pumpAndSettle();
    expect(shown(), 'third.yaml');
    await tester
        .tap(find.descendant(of: preview, matching: find.text('Cancel')));
    await tester.pumpAndSettle();
    expect(preview, findsNothing);
    expect((await bridge.listProfiles()).profiles.single.sourceName, 'second');
    expect((await bridge.tunnelStatus()).lifecycle.state,
        TunnelLifecycleStateView.stopped);
  });

  testWidgets(
      'desktop install links and YAML require separate user confirmation',
      (tester) async {
    MockBridge.reset();
    final client = _Client();
    final bridge = _LaunchBridge(client: _MaintenanceHost(client));
    final fixture = File.fromUri(Directory.systemTemp
        .createTempSync('np-review-')
        .uri
        .resolve('Review.yml'));
    addTearDown(() => fixture.parent.deleteSync(recursive: true));
    fixture.writeAsStringSync(sampleConfig);
    // Parse once with real I/O, then drive Flutter frames on the widget test clock.
    final yaml =
        await tester.runAsync(() => parseDesktopLaunchHandoff(fixture.path));
    final window = DesktopWindowChannel(parseHandoff: (arg) async {
      if (arg == fixture.path) return yaml;
      return parseDesktopLaunchHandoff(arg);
    });
    addTearDown(window.dispose);
    final messenger =
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    const wire = MethodChannel('netpilot/desktop-window');
    messenger.setMockMethodCallHandler(wire, (_) async => null);
    addTearDown(() => messenger.setMockMethodCallHandler(wire, null));
    Future<void> launch(String arg) async {
      await messenger.handlePlatformMessage(
          wire.name,
          wire.codec.encodeMethodCall(MethodCall('launchHandoff', [arg])),
          null);
      await _frame(tester);
    }

    await tester.pumpWidget(NetPilotApp(
        bridge: bridge,
        desktopPlatform: TargetPlatform.linux,
        desktopWindow: window));
    await _frame(tester);
    for (final scheme in ['clash', 'netpilot']) {
      final url = 'https://example.invalid/$scheme';
      await launch('$scheme://install-config?url=$url&name=Travel');
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('subscription-import-url')), findsOneWidget,
          reason: scheme);
      expect(
          tester
              .widget<TextField>(
                  find.byKey(const Key('subscription-import-url')))
              .controller!
              .text,
          url);
      expect(client.downloads, isEmpty);
      await tester.tap(find.byType(BackButton));
      await tester.pumpAndSettle();
    }
    await launch(fixture.path);
    await tester.pumpAndSettle();
    final preview = find.byType(ImportProfilePreviewDialog);
    expect(
        tester.widget<ImportProfilePreviewDialog>(preview).profile.sourceName,
        'Review.yml');
    expect((await bridge.listProfiles()).profiles, isEmpty);
    await tester.tap(find
        .bySemanticsIdentifier(importProfilePreviewCancelSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(preview, findsNothing);
    expect((await bridge.listProfiles()).profiles, isEmpty);
    expect((await bridge.tunnelStatus()).lifecycle.state,
        TunnelLifecycleStateView.stopped);
    expect(client.downloads, isEmpty);
    expect(client.applies, isEmpty);
    expect(tester.takeException(), isNull);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'desktop drop queue stays bounded and cancels unread files in ${language.name}',
        (tester) async {
      MockBridge.reset();
      final bridge = _LaunchBridge();
      final opened = <String>[];
      final window = DesktopWindowChannel(parseHandoff: (name) async {
        opened.add(name);
        return AndroidYamlHandoff(name: name, content: sampleConfig);
      });
      addTearDown(window.dispose);
      const wire = MethodChannel('netpilot/desktop-window');
      final messenger =
          TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
      messenger.setMockMethodCallHandler(wire, (_) async => null);
      addTearDown(() => messenger.setMockMethodCallHandler(wire, null));
      Future<void> send(List<String> files) async {
        await messenger.handlePlatformMessage(
            wire.name,
            wire.codec.encodeMethodCall(MethodCall('launchHandoff', files)),
            null);
        await tester.pumpAndSettle();
      }

      await tester.pumpWidget(NetPilotApp(
          bridge: bridge,
          desktopPlatform: TargetPlatform.linux,
          desktopWindow: window));
      await tester.pumpAndSettle();
      tester.element(find.byType(HomeShell)).setAppLanguage(language);
      await send(['first.yaml']);
      await send(List.generate(25, (i) => 'pending-$i.yaml'));
      expect(opened, ['first.yaml']);
      expect(window.remainingFiles.value, 15);
      final zh = language == AppLanguage.zh;
      expect(find.textContaining(zh ? '已跳过多余文件' : 'Extra files were skipped'),
          findsOneWidget);
      await tester.tap(find.text(zh ? '取消剩余 15 个' : 'Cancel remaining (15)'));
      await tester.pumpAndSettle();
      expect(find.byType(ImportProfilePreviewDialog), findsNothing);
      expect(window.remainingFiles.value, 0);
      expect(opened, ['first.yaml']);
      expect((await bridge.listProfiles()).profiles, isEmpty);
      await send(['later.yaml']);
      expect(opened, ['first.yaml', 'later.yaml']);
      expect(find.byType(ImportProfilePreviewDialog), findsOneWidget);
    });
  }

  testWidgets(
      'notification reviews an inactive profile and rejects a replaced subscription',
      (tester) async {
    MockBridge.reset();
    final client = _BackgroundCheckClient()
      ..enabled = true
      ..urlHash = 'sha256:${'a' * 64}';
    final bridge =
        testNetPilotBridge(controlV1Client: _MaintenanceHost(client));
    final target =
        await bridge.saveProfile(sampleConfig, sourceName: 'first.yaml');
    final active = await bridge.saveProfile('$sampleConfig\n# second',
        sourceName: 'second.yaml');
    client.expectedProfileId = target.profileId;
    final send = _mockAndroidLaunches();
    await tester.pumpWidget(NetPilotApp(
        bridge: bridge, androidLaunchHandoffs: androidLaunchHandoffs()));
    await _frame(tester);
    final event = {
      'kind': 'subscriptionReview',
      'profileId': target.profileId,
      'sourceId': client.source,
      'urlSha256': client.urlHash!
    };
    await send({...event, 'sourceId': 'sha256:${'c' * 64}'});
    await _frame(tester);
    expect(find.byType(ProfileLifecyclePage), findsNothing);
    expect(client.downloads, isEmpty);
    await send(event);
    await _frame(tester);
    final page =
        tester.widget<ProfileLifecyclePage>(find.byType(ProfileLifecyclePage));
    expect(page.profile?.id, target.profileId);
    expect(page.reviewSubscriptionUpdate?.source.profileId, target.profileId);
    expect(client.downloads, hasLength(1));
    expect((await bridge.listProfiles()).activeProfileId, active.profileId);
  });

  testWidgets('Android shortcuts select the existing cold and warm routes',
      (tester) async {
    MockBridge.reset();
    final send = _mockAndroidLaunches(
        cold: {'kind': 'shortcut', 'destination': 'profiles'});
    await tester.pumpWidget(NetPilotApp(
        bridge: testNetPilotBridge(),
        androidLaunchHandoffs: androidLaunchHandoffs()));
    await _frame(tester);
    HomeRoute route() => tester.widget<HomeShell>(find.byType(HomeShell)).route;

    expect(route(), HomeRoute.advancedProfiles);
    await send({'kind': 'shortcut', 'destination': 'activity'});
    await _frame(tester);
    expect(route(), HomeRoute.activity);
    await send({'kind': 'shortcut', 'destination': 'access'});
    await _frame(tester);
    expect(route(), HomeRoute.advancedPolicy);
    expect(tester.takeException(), isNull);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'Android handoff explains HTTPS, file type, and read failures in ${language.name}',
        (tester) async {
      MockBridge.reset();
      final send = _mockAndroidLaunches();
      await tester.pumpWidget(NetPilotApp(
          bridge: testNetPilotBridge(),
          androidLaunchHandoffs: androidLaunchHandoffs()));
      await tester.pumpAndSettle();
      final context = tester.element(find.byType(HomeShell));
      context.setAppLanguage(language);
      await tester.pumpAndSettle();
      final zh = language == AppLanguage.zh;
      for (final (event, expected) in [
        (
          {
            'kind': 'subscription',
            'url': 'http://example.com/profile.yaml',
            'name': null
          },
          zh ? '请打开 HTTPS 订阅链接。' : 'Open an HTTPS subscription link.'
        ),
        (
          {'kind': 'error', 'code': 'invalidFile'},
          zh
              ? '仅支持 .yaml 或 .yml 配置文件。'
              : 'Only .yaml or .yml profile files are supported.'
        ),
        (
          {'kind': 'error', 'code': 'invalidYaml'},
          AppStrings(language).profileFileSourceInvalid
        ),
        (
          {'kind': 'error', 'code': 'fileUnreadable'},
          zh ? '无法读取所选文件。' : 'Could not read the selected file.'
        ),
      ]) {
        await send(event);
        await _frame(tester);
        expect(find.textContaining(expected), findsOneWidget);
        expect(find.byKey(const Key('subscription-import-url')), findsNothing);
        ScaffoldMessenger.of(context).removeCurrentSnackBar();
        await tester.pumpAndSettle();
      }
    });
  }

  testWidgets(
      'shortcuts, subscription and shared YAML appear during recovery; only explicit confirmation can write',
      (tester) async {
    MockBridge.reset();
    final client = _Client();
    final host = _LaunchHost(client);
    final store = _RecoveringStore();
    final bridge = _LaunchBridge(client: host, store: store);
    final receipts = <int>[];
    final send = _mockAndroidLaunches(
        cold: {'kind': 'shortcut', 'destination': 'activity'},
        onReceipt: receipts.add);
    await tester.pumpWidget(NetPilotApp(
        bridge: bridge, androidLaunchHandoffs: androidLaunchHandoffs()));
    await _frame(tester);
    expect(tester.widget<HomeShell>(find.byType(HomeShell)).route,
        HomeRoute.activity);
    expect(receipts, [1]);
    expect(store.started && host.diagnosticsStarted, isTrue);
    await send({
      'kind': 'subscription',
      'url': 'https://review.test/feed',
      'name': 'Travel'
    });
    await _frame(tester);
    final url = find.byKey(const Key('subscription-import-url'));
    expect(tester.widget<TextField>(url).controller!.text,
        'https://review.test/feed');
    expect(
        find.text(tester.element(url).t.isZh
            ? '正在确认配置和待处理操作…'
            : 'Checking the profile and pending operations…'),
        findsOneWidget);
    expect(
        tester
            .widget<EditableText>(
                find.descendant(of: url, matching: find.byType(EditableText)))
            .focusNode
            .hasFocus,
        isFalse);
    expect(
        tester
            .widget<FilledButton>(
                find.byKey(const Key('subscription-import-download')))
            .onPressed,
        isNull);
    expect(client.downloads, isEmpty);
    await send(
        {'kind': 'yaml', 'name': 'shared.yaml', 'content': sampleConfig});
    await _frame(tester);
    final preview = find.byType(ImportProfilePreviewDialog);
    expect(preview, findsOneWidget);
    final confirm = find.descendant(
        of: find.bySemanticsIdentifier(
            importProfilePreviewConfirmSemanticsIdentifier),
        matching: find.byType(FilledButton));
    expect(tester.widget<FilledButton>(confirm).onPressed, isNull);
    expect((await bridge.listProfiles()).profiles, isEmpty);
    store.recovered.complete();
    await _frame(tester);
    expect(tester.widget<FilledButton>(confirm).onPressed, isNotNull);
    expect((await bridge.listProfiles()).profiles, isEmpty);
    expect(host.diagnosticsDone.isCompleted, isFalse);
    await tester.ensureVisible(confirm);
    await tester.tap(confirm);
    await tester.pumpAndSettle();
    expect((await bridge.listProfiles()).profiles.single.sourceName, 'shared');
    expect(client.downloads, isEmpty);
    expect(receipts, [1, 2, 3]);
    host.diagnosticsDone.complete();
    await _frame(tester);
    expect(tester.takeException(), isNull);
  });

  testWidgets('Android subscription opens a prefilled review without a fetch',
      (tester) async {
    MockBridge.reset();
    final client = _Client();
    final bridge =
        testNetPilotBridge(controlV1Client: _MaintenanceHost(client));
    const link = 'https://example.com/sub?token=fixture-token';
    final send = _mockAndroidLaunches(
        cold: {'kind': 'subscription', 'url': link, 'name': 'Travel'});
    var clipboardReads = 0;
    _mockClipboard(() async {
      clipboardReads++;
      return {'text': 'https://different.example'};
    });
    await tester.pumpWidget(NetPilotApp(
        bridge: bridge, androidLaunchHandoffs: androidLaunchHandoffs()));
    await _frame(tester);

    final url = find.byKey(const Key('subscription-import-url'));
    final name = find.byKey(const Key('subscription-import-name'));
    expect(tester.widget<TextField>(url).controller!.text, link);
    expect(tester.widget<TextField>(name).controller!.text, 'Travel');
    expect(clipboardReads, 0);
    expect(client.downloads, isEmpty);
    expect(client.applies, isEmpty);
    expect((await bridge.listProfiles()).profiles, isEmpty);

    await send({'kind': 'shortcut', 'destination': 'activity'});
    await tester.pumpAndSettle();
    expect(url, findsNothing);
    expect(tester.widget<HomeShell>(find.byType(HomeShell)).route,
        HomeRoute.activity);
    expect(client.downloads, isEmpty);
  });

  testWidgets(
      'shared Android YAML stays unsaved until the existing confirmation',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(814, 898);
    addTearDown(tester.view.reset);
    MockBridge.reset();
    final bridge = _LaunchBridge();
    final send = _mockAndroidLaunches();
    await tester.pumpWidget(NetPilotApp(
        bridge: bridge, androidLaunchHandoffs: androidLaunchHandoffs()));
    await _frame(tester);
    const event = {
      'kind': 'yaml',
      'name': 'shared.yml',
      'content': sampleConfig
    };
    final preview = find.byType(ImportProfilePreviewDialog);
    await send(event);
    await tester.pumpAndSettle();
    final name =
        find.bySemanticsIdentifier(importProfilePreviewNameSemanticsIdentifier);
    expect(tester.getSize(name).height, greaterThanOrEqualTo(48.0));
    expect(tester.getSemantics(name).rect.height, greaterThanOrEqualTo(48.0));
    expect(
        tester.widget<ImportProfilePreviewDialog>(preview).profile.sourceName,
        'shared.yml');
    expect((await bridge.listProfiles()).profiles, isEmpty);
    await tester.tap(find
        .bySemanticsIdentifier(importProfilePreviewCancelSemanticsIdentifier));
    await tester.pumpAndSettle();
    expect(preview, findsNothing);
    expect((await bridge.listProfiles()).profiles, isEmpty);

    await send(event);
    await tester.pumpAndSettle();
    expect(preview, findsOneWidget);
    final confirm = find
        .bySemanticsIdentifier(importProfilePreviewConfirmSemanticsIdentifier);
    await tester.ensureVisible(confirm);
    await tester.tap(confirm);
    await tester.pumpAndSettle();
    final catalog = await bridge.listProfiles();
    expect(catalog.profiles, hasLength(1));
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'recreation before startup replays YAML and the presented preview is acknowledged once',
      (tester) async {
    MockBridge.reset();
    final receipts = <int>[];
    _mockAndroidLaunches(cold: {
      'kind': 'yaml',
      'name': 'shared.yml',
      'content': sampleConfig,
    }, onReceipt: receipts.add);
    final oldHost = _DelayedStartupHandoffHost();
    final oldBridge = testNetPilotBridge(controlV1Client: oldHost);
    await tester.pumpWidget(NetPilotApp(
        bridge: oldBridge, androidLaunchHandoffs: androidLaunchHandoffs()));
    await _frame(tester);
    final preview = find.byType(ImportProfilePreviewDialog);
    expect(oldHost.readStarted, isTrue);
    expect(preview, findsNothing);
    expect(receipts, isEmpty);

    await tester.pumpWidget(const SizedBox.shrink());
    oldHost.release.complete();
    await _frame(tester);
    expect(receipts, isEmpty);
    final bridge = testNetPilotBridge();
    Future<void> recreate() async {
      await tester.pumpWidget(NetPilotApp(
          bridge: bridge, androidLaunchHandoffs: androidLaunchHandoffs()));
      await tester.pumpAndSettle();
    }

    await recreate();
    expect(
        tester.widget<ImportProfilePreviewDialog>(preview).profile.sourceName,
        'shared.yml');
    expect(receipts, [1]);
    expect((await bridge.listProfiles()).profiles, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
    await recreate();
    expect(preview, findsNothing);
    expect(receipts, [1]);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'rejected Android handoff is acknowledged after showing the error',
      (tester) async {
    MockBridge.reset();
    final receipts = <int>[];
    _mockAndroidLaunches(
        cold: {'kind': 'error', 'code': 'fileTooLarge'},
        onReceipt: receipts.add);
    await tester.pumpWidget(NetPilotApp(
        bridge: testNetPilotBridge(),
        androidLaunchHandoffs: androidLaunchHandoffs()));
    await tester.pumpAndSettle();
    expect(find.textContaining('1 MiB'), findsOneWidget);
    expect(receipts, [1]);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a warm YAML handoff replaces a cold import still being staged',
      (tester) async {
    MockBridge.reset();
    final host = _DelayedHandoffHost();
    final bridge = testNetPilotBridge(controlV1Client: host);
    const cold = {'kind': 'yaml', 'name': 'cold.yml', 'content': sampleConfig};
    final receipts = <int>[];
    final send = _mockAndroidLaunches(cold: cold, onReceipt: receipts.add);
    await tester.pumpWidget(NetPilotApp(
        bridge: bridge, androidLaunchHandoffs: androidLaunchHandoffs()));
    await _frame(tester);
    expect(host.stageCalls, 1);
    expect(receipts, isEmpty);

    await send({...cold, 'name': 'warm.yml'});
    await tester.pump();
    expect(host.stageCalls, 1);
    host.releaseFirstStage.complete();
    await tester.pumpAndSettle();

    final preview = find.byType(ImportProfilePreviewDialog);
    expect(
        tester.widget<ImportProfilePreviewDialog>(preview).profile.sourceName,
        'warm.yml');
    expect(host.stageCalls, 2);
    expect(receipts, [2]);
    expect((await bridge.listProfiles()).profiles, isEmpty);
    expect(tester.takeException(), isNull);
  });

  testWidgets('Android subscription prefill respects the running VPN guard',
      (tester) async {
    MockBridge.reset();
    final client = _Client();
    final bridge =
        testNetPilotBridge(controlV1Client: _MaintenanceHost(client));
    final saved =
        await bridge.saveProfile(sampleConfig, sourceName: 'active.yaml');
    MockBridge.startTunnelSnapshot(saved.profileId);
    _mockAndroidLaunches(cold: {
      'kind': 'subscription',
      'url': 'https://example.com/feed',
      'name': null,
    });
    await tester.pumpWidget(NetPilotApp(
        bridge: bridge, androidLaunchHandoffs: androidLaunchHandoffs()));
    await _frame(tester);

    final url = tester
        .widget<TextField>(find.byKey(const Key('subscription-import-url')));
    final download = tester.widget<FilledButton>(
        find.byKey(const Key('subscription-import-download')));
    expect(url.controller!.text, 'https://example.com/feed');
    expect(url.enabled, isFalse);
    expect(download.onPressed, isNull);
    expect(find.text('VPN 断开后可修改配置。'), findsOneWidget);
    expect(client.downloads, isEmpty);
    expect((await bridge.listProfiles()).profiles.single.id, saved.profileId);
  });

  for (final language in AppLanguage.values) {
    testWidgets('first use keeps all sources in reach across folds $language',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(393, 873);
      tester.view.padding = const FakeViewPadding(top: 26, bottom: 18);
      addTearDown(tester.view.reset);
      MockBridge.reset();
      final client = _Client();
      final bridge = _LaunchBridge(client: _MaintenanceHost(client));
      await bridge.updateUiLanguage(language.code);
      if (Platform.environment['NETPILOT_SUBSCRIPTION_REVIEW_DIR'] != null) {
        await precacheReliefBackground(tester);
      }
      await tester.pumpWidget(RepaintBoundary(
        key: const Key('subscription-journey'),
        child: NetPilotApp(bridge: bridge),
      ));
      await tester.pumpAndSettle();
      final title = find.text(AppStrings(language).profileSourceRequiredTitle);
      final file = find
          .bySemanticsIdentifier(simpleHomePickProfileFileSemanticsIdentifier);
      final subscription = find
          .bySemanticsIdentifier('netpilot.home.profile.import_subscription');
      final backup =
          find.bySemanticsIdentifier('netpilot.home.profile.restore_backup');
      for (final (name, size) in const [
        ('slab', Size(393, 873)),
        ('book', Size(780, 840)),
        ('wide', Size(1140, 760)),
        ('outer', Size(360, 780)),
      ]) {
        tester.view.physicalSize = size;
        await tester.pumpAndSettle();
        for (final source in [file, subscription, backup]) {
          expect(source.hitTestable(), findsOneWidget, reason: name);
          expect(tester.getSize(source).height, greaterThanOrEqualTo(48));
        }
        final heading = tester.getRect(title);
        final first = tester.getRect(file);
        if (size.width >= 600) {
          expect(heading.right, lessThan(first.left));
        } else {
          expect(heading.bottom, lessThan(first.top));
        }
        expect(
            tester.getRect(backup).bottom, lessThanOrEqualTo(size.height - 18));
        expect(tester.takeException(), isNull, reason: name);
        await _captureSubscription(
            tester, '${language.name}-first-use-shell-$name');
      }
      expect(client.downloads, isEmpty);
      expect(client.applies, isEmpty);
      expect((await bridge.listProfiles()).profiles, isEmpty);
    });

    testWidgets(
        'first use reaches subscription import and returns with the saved profile $language',
        (tester) async {
      tester.view.physicalSize = const Size(393, 873);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      MockBridge.reset();
      final client = _Client();
      final bridge =
          testNetPilotBridge(controlV1Client: _MaintenanceHost(client));
      final controller = HomeController(bridge: bridge);
      await controller.start();
      client.applyCommit = () async {
        final saved =
            await bridge.saveProfile(sampleConfig, sourceName: 'Travel');
        return RuntimeMutationCommit(
            profileId: saved.profileId,
            handle: saved.handle,
            stateVersion: saved.stateVersion);
      };
      if (Platform.environment['NETPILOT_SUBSCRIPTION_REVIEW_DIR'] != null) {
        await precacheReliefBackground(tester);
      }
      await tester.pumpWidget(TestControllerOwner(
          controller: controller,
          child: AppStringsScope(
              language: language,
              onLanguageChanged: (_) {},
              child: RepaintBoundary(
                  key: const Key('subscription-journey'),
                  child: MaterialApp(
                    debugShowCheckedModeBanner: false,
                    theme: NetPilotTheme.data(),
                    home: Scaffold(
                        body: ListenableBuilder(
                            listenable: controller,
                            builder: (context, _) => HomePagePresenter(
                                    controller: controller,
                                    dialogs: HomeDialogs(context))
                                .build(context))),
                  )))));
      await _frame(tester);
      await _captureSubscription(tester, '${language.name}-first-use');
      final subscription = find
          .bySemanticsIdentifier('netpilot.home.profile.import_subscription');
      expect(subscription.hitTestable(), findsOneWidget);
      expect(find.bySemanticsIdentifier('netpilot.home.profile.restore_backup'),
          findsOneWidget);
      expect(client.downloads, isEmpty);
      await tester.tap(
          find.bySemanticsIdentifier('netpilot.home.profile.restore_backup'));
      await _frame(tester);
      expect(
        tester
            .widget<ProfileLifecyclePage>(find.byType(ProfileLifecyclePage))
            .creationSource,
        ProfileCreationSource.backup,
      );
      await tester.pageBack();
      await tester.pumpAndSettle();
      expect(controller.state.workspace.profiles, isEmpty);
      expect(subscription.hitTestable(), findsOneWidget);
      await tester.tap(subscription);
      await _frame(tester);
      expect(find.byType(ProfileLifecyclePage), findsOneWidget);
      expect(client.downloads, isEmpty);
      await tester.enterText(
          find.byKey(const Key('subscription-import-name')), 'Travel');
      await tester.enterText(find.byKey(const Key('subscription-import-url')),
          'https://example.com/feed');
      tester.testTextInput.hide();
      await _frame(tester);
      await _captureSubscription(tester, '${language.name}-form');
      await tester.tap(find.byKey(const Key('subscription-import-download')));
      await _frame(tester);
      expect(client.applies, isEmpty);
      await _captureSubscription(tester, '${language.name}-preview');
      await tester
          .tap(find.text(language == AppLanguage.zh ? '保存配置' : 'Save profile'));
      await _frame(tester);
      expect(client.applies, hasLength(1));
      expect(client.subscriptions, isEmpty);
      expect(controller.state.workspace.profile?.sourceName, 'Travel');
      expect(controller.contentController.text, sampleConfig);
      await _captureSubscription(tester, '${language.name}-saved');
      final connect = find.byKey(const Key('profile-creation-finish'));
      expect(
          find.descendant(
              of: connect,
              matching: find.text(language == AppLanguage.zh
                  ? '连接此配置'
                  : 'Connect this profile')),
          findsOneWidget);
      await tester.tap(connect);
      await tester.pumpAndSettle(const Duration(milliseconds: 100));
      expect(find.byType(ProfileLifecyclePage), findsNothing);
      expect(controller.state.route, HomeRoute.home);
      expect(client.downloads, hasLength(1));
      await _captureSubscription(tester, '${language.name}-home');
      expect(tester.takeException(), isNull);
    });
    testWidgets(
        'new subscription downloads only on request and cancels without saving $language',
        (tester) async {
      final h = _Harness(language: language);
      await h.mount(tester, creationSource: ProfileCreationSource.subscription);
      expect(h.client.downloads, isEmpty);
      expect(h.client.previews, isEmpty);
      await tester.enterText(
          find.byKey(const Key('subscription-import-name')), 'Travel');
      await tester.enterText(find.byKey(const Key('subscription-import-url')),
          'https://example.com/feed?token=fixture');
      await h.reveal(
          tester, find.byKey(const Key('subscription-import-download')));
      await tester.tap(find.byKey(const Key('subscription-import-download')));
      await _frame(tester);
      expect(h.client.downloads, hasLength(1));
      final command = h.client.previews.single;
      expect(command.profileId, isNull);
      expect(command.configurationRevision, isEmpty);
      expect(command.sourceName, 'Travel');
      expect(command.newSubscriptionUrl, h.client.downloads.single.$1);
      expect(command.subscriptionUrlSha256, h.client.downloads.single.$2);
      expect(command.subscriptionUrlSha256,
          matches(RegExp(r'^sha256:[0-9a-f]{64}$')));
      expect(h.client.applies, isEmpty);
      expect(h.client.subscriptions, isEmpty);
      await tester.tap(find.text(language == AppLanguage.zh ? '取消' : 'Cancel'));
      await _frame(tester);
      expect(h.client.applies, isEmpty);
      expect(h.released, [_lease]);
      expect(h.saved, isEmpty);
      expect(h.client.subscriptions, isEmpty);
    });
  }
  for (final source in ProfileCreationSource.values) {
    testWidgets('profile import stays usable through folding: ${source.name}',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(814, 890);
      addTearDown(tester.view.reset);
      final h = _Harness(language: AppLanguage.zh);
      await h.mount(tester,
          creationSource: source, scanSubscriptionQr: (_) async => null);
      final subscription = source == ProfileCreationSource.subscription;
      final title = find.text(subscription ? 'HTTPS 订阅' : 'NetPilot 备份');
      final submit = find.byKey(Key(subscription
          ? 'subscription-import-download'
          : 'backup-import-pick'));
      final url = find.byKey(const Key('subscription-import-url'));
      const input = 'https://feed.example/travel';
      expect(
          tester.getRect(title).right, lessThan(tester.getRect(submit).left));
      expect(tester.getSize(submit).width, lessThan(480));
      expect(tester.getSize(submit).height, greaterThanOrEqualTo(48));
      await _captureSubscription(tester, '${source.name}-book');
      if (subscription) await tester.enterText(url, input);
      tester.view.physicalSize = const Size(1140, 760);
      await _frame(tester);
      expect(
          tester.getRect(title).right, lessThan(tester.getRect(submit).left));
      expect(tester.getSize(submit).width, lessThan(540));
      await _captureSubscription(tester, '${source.name}-wide');
      tester.view.physicalSize = const Size(360, 640);
      await _frame(tester);
      expect(
          tester.getRect(title).bottom, lessThan(tester.getRect(submit).top));
      if (subscription) {
        expect(tester.widget<TextField>(url).controller!.text, input);
        final scan = find.byKey(const Key('subscription-import-scan-qr'));
        expect(tester.getSize(scan).height, greaterThanOrEqualTo(48));
      }
      await _captureSubscription(tester, '${source.name}-phone');
      await h.reveal(tester, submit);
      expect(submit.hitTestable(), findsOneWidget);
      expect(tester.getSize(submit).height, greaterThanOrEqualTo(48));
      expect(h.client.downloads, isEmpty);
      expect(h.pickCalls, 0);
      expect(tester.takeException(), isNull);
    });
  }
  for (final submitField in [true, false]) {
    testWidgets(
        'incremental install URL and exact LAN consent, submitField=$submitField',
        (tester) async {
      final h = _Harness(language: AppLanguage.en);
      await h.mount(tester, creationSource: ProfileCreationSource.subscription);
      final field = find.byKey(const Key('subscription-import-url'));
      final consent = find.byKey(const Key('subscription-trusted-lan'));
      final download = find.byKey(const Key('subscription-import-download'));
      const base = 'clash://install-config?url=https%3A%2F%2Ffeed';
      const link = '$base.example%2Fconfig';
      await tester.showKeyboard(field);
      for (final part in ['clash:', base, '$base.example', link]) {
        tester.testTextInput.enterText(part);
        await _frame(tester);
        expect(tester.widget<TextField>(field).controller!.text, part);
        expect(tester.widget<CheckboxListTile>(consent).onChanged, isNull);
      }
      if (submitField) {
        await tester.testTextInput.receiveAction(TextInputAction.next);
        await _frame(tester);
        expect(tester.widget<TextField>(field).controller!.text,
            'https://feed.example/config');
        expect(tester.widget<CheckboxListTile>(consent).onChanged, isNotNull);
        await h.reveal(tester, consent);
        await tester.tap(consent);
        await _frame(tester);
      }
      await h.reveal(tester, download);
      await tester.tap(download);
      await _frame(tester);
      expect(h.client.downloads.single.$1, 'https://feed.example/config');
      expect(h.client.downloadLanConsent.single, submitField);
    });
  }
  testWidgets(
      'whole selection replacement unwraps and manual Unicode host reaches the fetcher',
      (tester) async {
    final h = _Harness(language: AppLanguage.en);
    await h.mount(tester, creationSource: ProfileCreationSource.subscription);
    final field = find.byKey(const Key('subscription-import-url'));
    await tester.enterText(field, 'old address');
    final controller = tester.widget<TextField>(field).controller!;
    controller.selection =
        TextSelection(baseOffset: 0, extentOffset: controller.text.length);
    tester.testTextInput
        .enterText('clash://install-config?url=https://feed.example/config');
    expect(controller.text, 'https://feed.example/config');
    const international = 'https://münchen.example/feed';
    await tester.enterText(field, international);
    final download = find.byKey(const Key('subscription-import-download'));
    await h.reveal(tester, download);
    await tester.tap(download);
    await _frame(tester);
    expect(h.client.downloads.single.$1, international);
    expect(h.client.downloadLanConsent.single, isFalse);
  });

  testWidgets('trusted LAN consent binds to the entered subscription URL',
      (tester) async {
    final h = _Harness(language: AppLanguage.en);
    await h.mount(tester, creationSource: ProfileCreationSource.subscription);
    final url = find.byKey(const Key('subscription-import-url'));
    final consent = find.byKey(const Key('subscription-trusted-lan'));
    final download = find.byKey(const Key('subscription-import-download'));
    await tester.enterText(url, 'https://first.example.net/config');
    await h.reveal(tester, consent);
    await tester.tap(consent);
    await _frame(tester);
    expect(tester.widget<CheckboxListTile>(consent).value, isTrue);

    await tester.enterText(url, 'https://nas.example.net/config');
    await _frame(tester);
    expect(tester.widget<CheckboxListTile>(consent).value, isFalse);
    expect(h.client.downloads, isEmpty);
    await h.reveal(tester, consent);
    await tester.tap(consent);
    await h.reveal(tester, download);
    await tester.tap(download);
    await _frame(tester);

    expect(h.client.downloadLanConsent, [true]);
    expect(h.client.previews.single.newSubscriptionTrustedLanHttps, isTrue);
    expect(h.client.previews.single.newSubscriptionUrl,
        'https://nas.example.net/config');
    expect(h.client.applies, isEmpty);
  });
  testWidgets(
      'new subscription resumes the same atomic create and cannot create twice',
      (tester) async {
    final h = _Harness();
    h.client.pendingOnce = true;
    await h.mount(tester, creationSource: ProfileCreationSource.subscription);
    await tester.enterText(
        find.byKey(const Key('subscription-import-name')), 'Travel');
    await tester.enterText(find.byKey(const Key('subscription-import-url')),
        'https://example.com/feed?token=fixture');
    await h.reveal(
        tester, find.byKey(const Key('subscription-import-download')));
    await tester.tap(find.byKey(const Key('subscription-import-download')));
    await _frame(tester);
    await tester.tap(find.text('Save profile'));
    await _frame(tester);
    expect(h.client.applies, hasLength(1));
    expect(h.released, isEmpty);
    expect(h.saved, isEmpty);
    expect(
        tester
            .widget<FilledButton>(
                find.byKey(const Key('subscription-import-download')))
            .onPressed,
        isNull);
    await tester.tap(find.byKey(const Key('profile-maintenance-resume')));
    await _frame(tester);
    expect(h.client.applies, hasLength(2));
    expect(h.client.applies.last.$1, same(h.client.applies.first.$1));
    expect(h.client.applies.last.$2, same(_handle));
    expect(h.client.downloads, hasLength(1));
    expect(h.client.subscriptions, isEmpty);
    expect(h.saved, ['profile-b']);
    expect(h.released, [_lease]);
    expect(find.byKey(const Key('subscription-import-download')), findsNothing);
    expect(find.text('Profile saved'), findsOneWidget);
  });
  for (final language in AppLanguage.values) {
    testWidgets(
        'add from backup keeps the current profile and resumes one reviewed create $language',
        (tester) async {
      final h = _Harness(language: language);
      await h.mount(tester, creationSource: ProfileCreationSource.backup);
      final choose = find.byKey(const Key('backup-import-pick'));
      expect(h.client.previews, isEmpty);
      expect(h.client.downloads, isEmpty);
      await h.reveal(tester, choose);
      await tester.tap(choose);
      await _frame(tester);
      // An existing selected profile must never turn this entry into replacement.
      expect(find.text('Restore destination'), findsNothing);
      expect(find.text('恢复到哪里？'), findsNothing);
      final cancelled = h.client.previews.single;
      expect(cancelled.kind, ProfileUpdateKindView.backup);
      expect(cancelled.profileId, isNull);
      expect(cancelled.configurationRevision, isEmpty);
      expect(cancelled.repairStateRevision, isEmpty);
      await tester.tap(find.text(language == AppLanguage.zh ? '取消' : 'Cancel'));
      await _frame(tester);
      expect(h.client.applies, isEmpty);
      expect(h.released, [_lease]);

      h.client.pendingOnce = true;
      await tester.tap(choose);
      await _frame(tester);
      final reviewed = h.client.previews.last;
      await tester
          .tap(find.text(language == AppLanguage.zh ? '保存配置' : 'Save profile'));
      await _frame(tester);
      expect(h.client.applies.single.$1, same(reviewed));
      expect(tester.widget<FilledButton>(choose).onPressed, isNull);
      expect(h.released, [_lease]);
      await tester.tap(find.byKey(const Key('profile-maintenance-resume')));
      await _frame(tester);
      expect(h.client.applies, hasLength(2));
      expect(h.client.applies.last.$1, same(reviewed));
      expect(h.client.applies.last.$2, same(_handle));
      expect(h.client.applies.last.$1.profileId, isNull);
      expect(h.saved, ['profile-b']);
      expect(h.released, [_lease, _lease]);
      expect(h.client.subscriptions, isEmpty);
      expect(choose, findsNothing);
      expect(find.text(language == AppLanguage.zh ? '配置已保存' : 'Profile saved'),
          findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
  testWidgets(
      'invalid subscription URL and failed download never stage a create',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(814, 898);
    addTearDown(tester.view.reset);
    final h = _Harness();
    await h.mount(tester, creationSource: ProfileCreationSource.subscription);
    for (final key in ['subscription-import-url', 'subscription-import-name']) {
      final field = find.byKey(Key(key));
      expect(tester.getSize(field).height, greaterThanOrEqualTo(49.0));
      expect(
          tester.getSemantics(field).rect.height, greaterThanOrEqualTo(49.0));
    }
    await tester.enterText(find.byKey(const Key('subscription-import-url')),
        'http://example.com/feed');
    await h.reveal(
        tester, find.byKey(const Key('subscription-import-download')));
    expect(
        tester
            .widget<FilledButton>(
                find.byKey(const Key('subscription-import-download')))
            .onPressed,
        isNull);
    expect(h.client.downloads, isEmpty);
    final waiting = Completer<ProfileContentLeaseView>();
    h.client.subscriptionContent = waiting.future;
    await tester.enterText(find.byKey(const Key('subscription-import-url')),
        'https://example.com/feed');
    await h.reveal(
        tester, find.byKey(const Key('subscription-import-download')));
    await tester.tap(find.byKey(const Key('subscription-import-download')));
    await _frame(tester);
    expect(h.client.downloads, hasLength(1));
    waiting.completeError(StateError('network unavailable'));
    await _frame(tester);
    expect(h.client.previews, isEmpty);
    expect(h.client.applies, isEmpty);
    expect(h.saved, isEmpty);
    expect(h.client.subscriptions, isEmpty);
  });

  for (final size in const [Size(360, 620), Size(854, 418)]) {
    testWidgets('Failed import is visible and follows the edited address $size',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = size;
      addTearDown(tester.view.reset);
      final h = _Harness(language: AppLanguage.zh);
      await h.mount(tester,
          creationSource: ProfileCreationSource.subscription,
          scanSubscriptionQr: (_) async => null);
      final url = find.byKey(const Key('subscription-import-url'));
      final download = find.byKey(const Key('subscription-import-download'));
      await tester.enterText(url, 'https://provider.example/feed');
      final pending = Completer<ProfileContentLeaseView>();
      h.client.subscriptionContent = pending.future;
      await h.reveal(tester, download);
      await tester.tap(download);
      await _frame(tester);
      pending.completeError(NetPilotControlV1Exception('private response',
          subscriptionHttpFailure:
              SubscriptionHttpFailure.fromMetadata('HTTP_AUTH')));
      await tester.pumpAndSettle();
      final failure = find.textContaining('订阅链接鉴权失败');
      await _captureSubscription(tester, 'auth-error-${size.width.toInt()}');
      final area =
          tester.getRect(find.byKey(const Key('profile-maintenance-scroll')));
      expect(tester.getRect(failure).top, greaterThanOrEqualTo(area.top));
      expect(tester.getRect(failure).bottom, lessThanOrEqualTo(area.bottom));
      expect(tester.getRect(download).bottom, lessThanOrEqualTo(area.bottom));
      expect(find.textContaining('private response'), findsNothing);
      expect(tester.widget<TextField>(url).controller!.text,
          'https://provider.example/feed');
      await h.reveal(tester, url);
      await tester.enterText(url, 'https://provider.example/new');
      await _frame(tester);
      expect(failure, findsNothing);
      expect(h.client.downloads, hasLength(1));
      expect(h.saved, isEmpty);
    });
  }

  for (final language in AppLanguage.values) {
    testWidgets('HTTP subscription failures are actionable in ${language.name}',
        (tester) async {
      final h = _Harness(language: language);
      await h.mount(tester, creationSource: ProfileCreationSource.subscription);
      await tester.enterText(find.byKey(const Key('subscription-import-url')),
          'https://fixture.test/feed');
      final download = find.byKey(const Key('subscription-import-download'));
      for (final (code, en, zh) in [
        ('HTTP_AUTH', 'Subscription authentication failed', '订阅链接鉴权失败'),
        ('HTTP_NOT_FOUND', 'Subscription not found', '找不到该订阅'),
        ('HTTP_RATE_LIMITED', 'Too many subscription requests', '订阅请求过于频繁'),
        (
          'HTTP_SERVER_ERROR',
          'The subscription server could not complete',
          '订阅服务器暂时无法处理请求'
        ),
      ]) {
        final pending = Completer<ProfileContentLeaseView>();
        h.client.subscriptionContent = pending.future;
        await h.reveal(tester, download);
        await tester.tap(download);
        await _frame(tester);
        pending.completeError(NetPilotControlV1Exception('private response',
            subscriptionHttpFailure:
                SubscriptionHttpFailure.fromMetadata(code)));
        await _frame(tester);
        expect(find.textContaining(language == AppLanguage.en ? en : zh),
            findsWidgets);
        expect(find.textContaining('private response'), findsNothing);
      }
      expect(h.client.previews, isEmpty);
    });
  }
  testWidgets(
      'replace restore carries repair state and explains pending inputs and permissions',
      (tester) async {
    final h = _Harness();
    h.client.restoredInputCount = 10;
    h.client.previewWarnings = const [
      'current_enhancement_grants_require_review'
    ];
    await h.mount(tester);
    await h.openTask(tester, 'backups');
    await h.reveal(tester, find.text('Restore backup'));
    await tester.tap(find.text('Restore backup'));
    await _frame(tester);
    await tester.tap(find.text('Replace current configuration'));
    await _frame(tester);
    final command = h.client.previews.single;
    expect(command.repairStateRevision, 'sha256:${'e' * 64}');
    expect(command.profileId, 'profile-a');
    expect(
        find.textContaining('Restore 10 access repair inputs'), findsOneWidget);
    expect(find.textContaining('Restoring pauses active rerouting permissions'),
        findsOneWidget);
    expect(find.textContaining('Setup → Smart routing'), findsOneWidget);
    await tester.tap(find.text('Apply'));
    await _frame(tester);
    expect(h.client.applies.single.$1, same(command));
  });
  testWidgets(
      'connected maintenance previews updates and enables Apply only after Stop settles',
      (tester) async {
    MockBridge.reset();
    final client = _Client();
    final bridge =
        testNetPilotBridge(controlV1Client: _MaintenanceHost(client));
    final old =
        await bridge.saveProfile(sampleConfig, sourceName: 'before-route.yaml');
    MockBridge.startTunnelSnapshot(old.profileId);
    final controller = HomeController(bridge: bridge);
    await controller.start();
    controller.selectRoute(HomeRoute.advancedProfiles);
    final content =
        sampleConfig.replaceFirst('demo-vmess-1', 'route-restored-vmess');
    client.applyCommit = () async {
      final saved =
          await bridge.saveProfile(content, sourceName: 'restored.yaml');
      final commit = await bridge.upsertRuleOverlay(
          saved.profileId,
          RuleOverlayDraft(
              name: 'Restored route',
              kind: 'DOMAIN',
              value: 'restored.example',
              strategy: 'manual_order',
              candidatePaths: [PathRefView(type: 'direct', name: '')],
              fixedPath: PathRefView(type: 'direct', name: '')));
      return commit;
    };
    await tester.pumpWidget(TestControllerOwner(
        controller: controller,
        child: AppStringsScope(
            language: AppLanguage.en,
            onLanguageChanged: (_) {},
            child: MaterialApp(
              theme: NetPilotTheme.data(),
              home: Scaffold(
                  body: ListenableBuilder(
                      listenable: controller,
                      builder: (context, _) => HomePagePresenter(
                              controller: controller,
                              dialogs: HomeDialogs(context))
                          .build(context))),
            ))));
    await _frame(tester);
    final maintenance =
        find.bySemanticsIdentifier(configMaintainProfileSemanticsIdentifier);
    await tester.ensureVisible(maintenance);
    await tester.tap(maintenance);
    await _frame(tester);
    expect(find.byType(ProfileLifecyclePage), findsOneWidget);
    final h = _Harness();
    final edit = find.widgetWithText(TextButton, 'Edit URL');
    await h.reveal(tester, edit);
    expect(tester.widget<TextButton>(edit).onPressed, isNull);
    await h.openTask(tester, 'backups');
    final restore = find.widgetWithText(OutlinedButton, 'Restore backup');
    await h.reveal(tester, restore);
    expect(tester.widget<OutlinedButton>(restore).onPressed, isNull);
    await h.openTask(tester, 'updates');
    final check = find.text('Check for updates');
    await h.reveal(tester, check);
    await tester.tap(check);
    await _frame(tester);
    final stop = find.bySemanticsIdentifier('netpilot.stop_tunnel');
    final apply = find.widgetWithText(FilledButton, 'Apply');
    expect(stop.hitTestable(), findsOneWidget);
    expect(client.downloads, hasLength(1));
    expect(client.previews.single.profileId, old.profileId);
    expect(client.applies, isEmpty);
    expect(tester.widget<FilledButton>(apply).onPressed, isNull);
    expect(controller.state.workspace.profile!.id, old.profileId);
    expect(MockBridge.lastStopReason, isNull);

    await tester.tap(stop.hitTestable());
    await _frame(tester);
    expect(MockBridge.lastStopReason, TunnelStopReasonView.user);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopping);
    expect(tester.widget<FilledButton>(apply).onPressed, isNull);
    expect(client.applies, isEmpty);
    MockBridge.setTunnelStatus(state: TunnelLifecycleStateView.stopped);
    await controller.syncTunnelStatus();
    await _frame(tester);
    expect(tester.widget<FilledButton>(apply).onPressed, isNotNull);
    expect(client.applies, isEmpty);
    await tester.tap(apply);
    await _frame(tester);
    expect(client.applies, hasLength(1));
    expect(controller.state.workspace.profile!.id, isNot(old.profileId));
    expect(controller.state.workspace.profile!.sourceName, 'restored.yaml');
    expect(controller.contentController.text, content);
    expect(controller.state.runtimeConfig!.ruleOverlays.single.value,
        'restored.example');
    final restoredId = controller.state.workspace.profile!.id;
    await h.showIdentity(tester);
    expect(find.text('restored'), findsOneWidget);
    expect(find.text('Applications using VPN'), findsNothing);
    await tester.tap(find.byTooltip('Back').hitTestable());
    await _frame(tester);
    MockBridge.startTunnelSnapshot(restoredId);
    await controller.syncTunnelStatus(ensureFreshAfterActive: true);
    await _frame(tester);
    controller.selectRoute(HomeRoute.advancedPolicy);
    await _frame(tester);
    final scopeEntry = find.byKey(const Key('routing-app-scope'));
    await tester.ensureVisible(scopeEntry);
    await tester.tap(scopeEntry);
    await _frame(tester);
    expect(
        tester.widget<AppVpnScopePage>(find.byType(AppVpnScopePage)).profileId,
        restoredId);
    expect(stop.hitTestable(), findsOneWidget);
    await tester.tap(find.byTooltip('Back').hitTestable());
    await _frame(tester);
    expect(find.byType(ProfileLifecyclePage), findsNothing);
    expect(controller.state.route, HomeRoute.advancedPolicy);
    expect(controller.state.workspace.profile!.id, restoredId);
    expect(controller.state.runtimeConfig!.ruleOverlays.single.value,
        'restored.example');
    expect(client.applies, hasLength(1));
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'editing a subscription never truncates the token and cancelling keeps its quota',
      (t) async {
    final h = _Harness();
    h.client.quota =
        (remaining: 10, total: 20, expires: null, captured: DateTime.now());
    await h.mount(t);
    final edit = find.text('Edit URL');
    await h.reveal(t, edit);
    await t.tap(edit);
    await _frame(t);
    final field = find.byType(TextField);
    final address = 'https://example.com/feed?token=${'x' * 4100}';
    await t.enterText(field, address);
    expect(t.widget<TextField>(field).controller!.text, address);
    await t.tap(find.text('Save URL'));
    await _frame(t);
    expect(find.textContaining('4096 bytes'), findsOneWidget);
    expect(h.client.subscriptions, isEmpty);
    final clear = find.byTooltip('Clear subscription URL');
    await t.ensureVisible(clear);
    await t.tap(clear);
    await _frame(t);
    expect(find.text('Remove subscription'), findsOneWidget);
    expect(h.client.subscriptions, isEmpty);
    await t.tap(find.text('Cancel'));
    await _frame(t);
    expect(h.client.subscriptions, isEmpty);
    expect(h.client.quotaClears, 0);
    expect(find.byKey(const Key('subscription-session-quota')), findsOneWidget);
  });

  testWidgets(
      'pending subscription URL save keeps exact owner and URL through Stop and query',
      (tester) async {
    final controller = await _runningController();
    final h = _Harness(controller: controller);
    h.client.pendingSubscriptionOnce = true;
    await h.mount(tester);
    await h.reveal(tester, find.text('Edit URL'));
    await tester.tap(find.text('Edit URL'));
    await _frame(tester);
    final urlField = tester.widget<TextField>(find.byType(TextField));
    expect(urlField.enableIMEPersonalizedLearning, isFalse);
    expect(urlField.autocorrect, isFalse);
    expect(urlField.enableSuggestions, isFalse);
    await tester.enterText(find.byType(TextField), 'http://example.com/plain');
    await tester.tap(find.text('Save URL'));
    await _frame(tester);
    expect(find.text('Enter a valid HTTPS subscription URL.'), findsOneWidget);
    expect(h.client.subscriptions, isEmpty);
    await tester.enterText(
        find.byType(TextField), 'https://example.com/updated');
    await tester.tap(find.text('Save URL'));
    await _frame(tester);
    expect(h.client.subscriptions, hasLength(1));
    expect(h.client.subscriptions.single.$1, 'profile-a');
    expect(h.client.subscriptions.single.$2, 'revision-profile-a');
    expect(h.client.subscriptions.single.$3, 'https://example.com/updated');
    await tester
        .tap(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable());
    await _frame(tester);
    expect(controller.state.tunnelStatus.lifecycle.state,
        TunnelLifecycleStateView.stopping);
    expect(h.client.subscriptions, hasLength(1));
    expect(h.client.applies, isEmpty);
    await tester.tap(find.byKey(const Key('profile-maintenance-resume')));
    await _frame(tester);
    expect(h.client.subscriptions, hasLength(2));
    expect(h.client.subscriptions.last.$1, h.client.subscriptions.first.$1);
    expect(h.client.subscriptions.last.$2, h.client.subscriptions.first.$2);
    expect(h.client.subscriptions.last.$3, h.client.subscriptions.first.$3);
    expect(h.client.subscriptions.last.$4, same(_subscriptionHandle));
    expect(h.saved, ['profile-a']);
    expect(h.client.applies, isEmpty);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  for (final waitForPicker in [false, true]) {
    testWidgets(
        'Stop remains independent while waiting for ${waitForPicker ? 'system picker return' : 'subscription network'}',
        (tester) async {
      final controller = await _runningController();
      final h = _Harness(controller: controller);
      final waiting = Completer<ProfileContentLeaseView>();
      if (waitForPicker) {
        h.pickedContent = waiting.future;
      } else {
        h.client.subscriptionContent = waiting.future;
      }
      await h.mount(tester, nested: true);
      await tester.tap(find.text('Open page'));
      await _frame(tester);
      if (waitForPicker) await h.openTask(tester, 'backups');
      final trigger =
          find.text(waitForPicker ? 'Restore backup' : 'Check for updates');
      await h.reveal(tester, trigger);
      await tester.tap(trigger);
      await _frame(tester);
      controller.handleLifecycle('paused');
      controller.handleLifecycle('resumed');
      await _frame(tester);
      await tester.pageBack();
      await _frame(tester);
      expect(find.byType(ProfileLifecyclePage), findsOneWidget);
      expect(waiting.isCompleted, isFalse);
      await tester.tap(
          find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable());
      await _frame(tester);
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.stopping);
      MockBridge.setTunnelStatus(state: TunnelLifecycleStateView.stopped);
      await controller.syncTunnelStatus();
      await tester.pump();
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.stopped);
      expect(MockBridge.lastStopReason, TunnelStopReasonView.user);
      expect(waiting.isCompleted, isFalse);
      expect(h.client.applies, isEmpty);
      final start = find.descendant(
          of: find.bySemanticsIdentifier('netpilot.start_tunnel'),
          matching: find.byType(FilledButton));
      expect(tester.widget<FilledButton>(start).onPressed, isNull);
      waiting.complete(_lease);
      await _frame(tester);
      if (waitForPicker) {
        await tester.tap(find.text('Create a new configuration'));
        await _frame(tester);
      }
      expect(find.byType(AlertDialog), findsOneWidget);
      expect(h.client.applies, isEmpty);
      await tester.tap(find.text('Cancel'));
      await _frame(tester);
      expect(h.released, [_lease]);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  for (final language in AppLanguage.values) {
    testWidgets(
        'pending maintenance retains receipt and Stop at 2x with keyboard ${language.name}',
        (tester) async {
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.view.resetViewInsets);
      final controller = await _runningController();
      final h = _Harness(language: language, controller: controller);
      h.client.pendingOnce = true;
      await h.mount(tester, scale: 2);
      await h.openTask(tester, 'backups');
      final restore =
          find.text(language == AppLanguage.en ? 'Restore backup' : '从备份恢复');
      await h.reveal(tester, restore);
      await tester.tap(restore);
      await _frame(tester);
      final create = find.text(language == AppLanguage.en
          ? 'Create a new configuration'
          : '创建一份新配置');
      await tester.ensureVisible(create);
      await tester.tap(create);
      await _frame(tester);
      final apply = find.text(language == AppLanguage.en ? 'Apply' : '确认应用');
      await tester.ensureVisible(apply);
      await _frame(tester);
      await tester.tap(apply);
      await _frame(tester);
      expect(h.client.applies, hasLength(1));
      tester.view.viewInsets = const FakeViewPadding(bottom: 220);
      await _frame(tester);
      final stop =
          find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable();
      final query =
          find.byKey(const Key('profile-maintenance-resume')).hitTestable();
      expect(stop, findsOneWidget);
      expect(query, findsOneWidget);
      expect(tester.getRect(stop).bottom, lessThanOrEqualTo(420));
      expect(tester.getRect(query).bottom, lessThanOrEqualTo(420));
      await tester.tap(stop);
      await _frame(tester);
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.stopping);
      MockBridge.setTunnelStatus(state: TunnelLifecycleStateView.stopped);
      await controller.syncTunnelStatus();
      await tester.pump();
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.stopped);
      expect(h.client.applies, hasLength(1));
      expect(h.released, isEmpty);
      await tester.tap(query);
      await _frame(tester);
      expect(h.client.applies, hasLength(2));
      expect(h.client.applies.last.$1, same(h.client.applies.first.$1));
      expect(h.client.applies.last.$2, same(_handle));
      expect(h.released, [_lease]);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  testWidgets('cancelled preview releases picked content and never applies',
      (tester) async {
    final h = _Harness();
    await h.mount(tester);
    await h.openBackupPreview(tester);
    await tester.tap(find.text('Cancel'));
    await _frame(tester);
    expect(h.client.applies, isEmpty);
    expect(h.released, [_lease]);
    await h.showIdentity(tester);
    expect(find.text('original'), findsOneWidget);
  });

  testWidgets(
      'pending save only resumes exact command and handle, then updates name and releases pinned content',
      (tester) async {
    final h = _Harness();
    h.client.pendingOnce = true;
    await h.mount(tester);
    await h.openBackupPreview(tester);
    await tester.tap(find.text('Apply'));
    await _frame(tester);
    expect(h.released, isEmpty);
    expect(h.client.applies, hasLength(1));
    await h.reveal(tester, find.text('Restore backup'));
    expect(
        tester
            .widget<OutlinedButton>(
                find.widgetWithText(OutlinedButton, 'Restore backup'))
            .onPressed,
        isNull);
    await tester.tap(find.text('Check save outcome'));
    await _frame(tester);
    expect(h.client.applies, hasLength(2));
    expect(h.client.applies.last.$1, same(h.client.applies.first.$1));
    expect(h.client.applies.last.$2, same(_handle));
    expect(h.saved, ['profile-b']);
    expect(h.released, [_lease]);
    await h.showIdentity(tester);
    expect(find.text('restored'), findsOneWidget);
    expect(find.text('original'), findsNothing);
    await h.openTask(tester, 'updates');
    await tester.ensureVisible(find.text('Check for updates'));
    await _frame(tester);
    await tester.tap(find.text('Check for updates'));
    await _frame(tester);
    expect(h.client.previews.last.profileId, 'profile-b');
    expect(h.client.previews.last.sourceName, 'restored.yaml');
    await tester.tap(find.text('Cancel'));
    await _frame(tester);
  });

  testWidgets(
      'query failure retains pending handle and lease until definitive rejection',
      (tester) async {
    final h = _Harness();
    h.client.pendingOnce = true;
    await h.mount(tester);
    await h.openBackupPreview(tester);
    await tester.tap(find.text('Apply'));
    await _frame(tester);
    h.client.resumeError = StateError('temporary transport failure');
    await tester.tap(find.text('Check save outcome'));
    await _frame(tester);
    expect(h.released, isEmpty);
    expect(find.text('Check save outcome'), findsOneWidget);
    h.client.resumeError = const NetPilotControlV1Exception(
        'file failure reported during an unresolved save query',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
        activityRequestBrokerCode: 'PROFILE_FILE_SOURCE_INVALID');
    await tester.tap(find.text('Check save outcome'));
    await _frame(tester);
    expect(find.textContaining('query has not confirmed the save outcome'),
        findsOneWidget);
    expect(find.textContaining('selected file type'), findsNothing);
    expect(h.released, isEmpty);
    expect(find.text('Check save outcome'), findsOneWidget);
    h.client.resumeError = const NetPilotControlV1Exception('revision changed',
        code: common.ErrorCode.ERROR_CODE_CONFLICT);
    await tester.tap(find.text('Check save outcome'));
    await _frame(tester);
    expect(
        h.client.applies.skip(1).every((call) => identical(call.$2, _handle)),
        isTrue);
    expect(h.released, [_lease]);
    expect(find.text('Check save outcome'), findsNothing);
    expect(find.textContaining('configuration changed'), findsOneWidget);
    await h.showIdentity(tester);
    expect(find.text('original'), findsOneWidget);
    expect(h.saved, isEmpty);
  });

  testWidgets(
      'pending result blocks page dismissal and terminal rejection unlocks it',
      (tester) async {
    final h = _Harness();
    h.client.pendingOnce = true;
    await h.mount(tester, nested: true);
    await tester.tap(find.text('Open page'));
    await _frame(tester);
    await h.openBackupPreview(tester);
    await tester.tap(find.text('Apply'));
    await _frame(tester);
    await tester.pageBack();
    await _frame(tester);
    expect(find.byType(ProfileLifecyclePage), findsOneWidget);
    expect(find.textContaining('Check this operation before leaving'),
        findsOneWidget);
    expect(h.client.applies, hasLength(1));
    h.client.resumeError = const NetPilotControlV1Exception('conflict',
        code: common.ErrorCode.ERROR_CODE_CONFLICT);
    await tester.tap(find.text('Check save outcome'));
    await _frame(tester);
    expect(h.released, [_lease]);
    await tester.pumpAndSettle();
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.byType(ProfileLifecyclePage), findsNothing);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'pending profile replay unlocks only a definitive Core missing target ${language.name}',
        (tester) async {
      final h = _Harness(language: language);
      h.client.pendingOnce = true;
      await h.mount(tester, nested: true);
      await tester.tap(find.text('Open page'));
      await _frame(tester);
      await h.openTask(tester, 'backups');
      final restore =
          find.text(language == AppLanguage.zh ? '从备份恢复' : 'Restore backup');
      await h.reveal(tester, restore);
      await tester.tap(restore);
      await _frame(tester);
      await tester.tap(find.text(language == AppLanguage.zh
          ? '替换当前配置'
          : 'Replace current configuration'));
      await _frame(tester);
      await tester
          .tap(find.text(language == AppLanguage.zh ? '确认应用' : 'Apply'));
      await _frame(tester);
      final query = find
          .text(language == AppLanguage.zh ? '查询保存结果' : 'Check save outcome');
      expect(h.client.applies, hasLength(1));
      final originalCommand = h.client.applies.single.$1;
      expect(originalCommand.profileId, 'profile-a');
      for (final error in const [
        NetPilotControlV1Exception('not found without authority',
            code: common.ErrorCode.ERROR_CODE_NOT_FOUND),
        NetPilotControlV1Exception('Host lookup is not a Core terminal outcome',
            code: common.ErrorCode.ERROR_CODE_NOT_FOUND,
            origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST),
        NetPilotControlV1Exception('retryable Core lookup',
            code: common.ErrorCode.ERROR_CODE_NOT_FOUND,
            origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
            retryable: true),
      ]) {
        h.client.resumeError = error;
        await tester.tap(query);
        await _frame(tester);
        expect(query, findsOneWidget);
        expect(h.released, isEmpty);
        await tester.pageBack();
        await _frame(tester);
        expect(find.byType(ProfileLifecyclePage), findsOneWidget);
      }
      h.client.resumeError = const NetPilotControlV1Exception(
          'original command terminally rejected because its Profile was deleted',
          code: common.ErrorCode.ERROR_CODE_NOT_FOUND,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE);
      await tester.tap(query);
      await _frame(tester);
      expect(query, findsNothing);
      expect(h.released, [_lease]);
      expect(h.saved, isEmpty);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '目标配置已不存在'
              : 'The target configuration no longer exists'),
          findsOneWidget);
      expect(h.client.applies, hasLength(5));
      expect(
          h.client.applies.every((call) => identical(call.$1, originalCommand)),
          isTrue);
      expect(
          h.client.applies.skip(1).every((call) => identical(call.$2, _handle)),
          isTrue);
      await tester.pumpAndSettle();
      await tester.pageBack();
      await tester.pumpAndSettle();
      expect(find.byType(ProfileLifecyclePage), findsNothing);
    });
  }

  testWidgets('new-profile pending lookup cannot establish a deleted target',
      (tester) async {
    final h = _Harness();
    h.client.pendingOnce = true;
    await h.mount(tester, nested: true);
    await tester.tap(find.text('Open page'));
    await _frame(tester);
    await h.openBackupPreview(tester);
    await tester.tap(find.text('Apply'));
    await _frame(tester);
    expect(h.client.applies.single.$1.profileId, isNull);
    h.client.resumeError = const NetPilotControlV1Exception('missing resource',
        code: common.ErrorCode.ERROR_CODE_NOT_FOUND,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE);
    await tester.tap(find.text('Check save outcome'));
    await _frame(tester);
    expect(find.text('Check save outcome'), findsOneWidget);
    expect(find.textContaining('The target configuration no longer exists'),
        findsNothing);
    expect(h.released, isEmpty);
    expect(h.saved, isEmpty);
    await tester.pageBack();
    await _frame(tester);
    expect(find.byType(ProfileLifecyclePage), findsOneWidget);
    expect(h.client.applies.last.$2, same(_handle));
  });

  testWidgets(
      'replacing widget profile while reviewing cannot apply previous owner',
      (tester) async {
    final h = _Harness();
    await h.mount(tester);
    await h.openBackupPreview(tester);
    await h.mount(tester, profile: _profile('profile-c', 'switched.yaml'));
    await tester.tap(find.text('Apply'));
    await _frame(tester);
    expect(h.client.applies, isEmpty);
    await h.showIdentity(tester);
    expect(find.text('switched'), findsOneWidget);
    expect(h.released, [_lease]);
  });

  for (final language in AppLanguage.values) {
    for (final (field, zh, en) in [
      ('profile_lifecycle.rules[0]', '主规则列表中的第 1 条规则', 'Check main rule 1.'),
      (
        'profile_lifecycle.sub-rules[1].rules[11]',
        '第 2 个子规则块中的第 12 条规则',
        'Check rule 12 in sub-rule block 2.'
      ),
      (
        'profile_lifecycle.proxy-groups[2].proxies[3]',
        '第 3 个代理组中 proxies 的第 4 项',
        'Check proxies entry 4 in proxy group 3.'
      ),
      (
        'profile_lifecycle.proxy-groups[0].use[1]',
        '第 1 个代理组中 use 的第 2 项',
        'Check use entry 2 in proxy group 1.'
      ),
      (
        'profile_lifecycle.proxy-groups[0].empty-fallback',
        '第 1 个代理组的 empty-fallback',
        'Check empty-fallback in proxy group 1.'
      ),
      (
        'profile_lifecycle.backup_size',
        '合计超过 4 MiB 备份上限',
        'retained settings exceed the 4 MiB backup limit'
      ),
      (
        'profile_lifecycle.other',
        '订阅地址或内容未通过检查',
        'The subscription URL or content failed validation.'
      )
    ]) {
      testWidgets('subscription configuration error $field $language',
          (tester) async {
        final h = _Harness(language: language);
        h.client.previewError = NetPilotControlV1Exception.withFieldViolations(
          'private rule source',
          code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
          fieldViolations: {field: 'private outbound name'},
        );
        await h.mount(tester, profile: _profile('profile-a', 'before.yaml'));
        final check = find
            .text(language == AppLanguage.zh ? '检查更新' : 'Check for updates');
        await h.reveal(tester, check);
        await tester.tap(check);
        await _frame(tester);
        await h.showIdentity(tester);
        expect(find.textContaining(language == AppLanguage.zh ? zh : en),
            findsOneWidget);
        expect(find.textContaining('private rule source'), findsNothing);
        expect(find.textContaining('private outbound name'), findsNothing);
        expect(h.client.applies, isEmpty);
        expect(h.released, [_lease]);
      });
    }
    testWidgets('same-count metadata changes are reviewable $language',
        (tester) async {
      tester.view.physicalSize = const Size(393, 873);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final h = _Harness(language: language);
      h.client.previewProfile = _metadataProfile(after: true);
      await h.mount(tester, profile: _metadataProfile());
      final check =
          find.text(language == AppLanguage.zh ? '检查更新' : 'Check for updates');
      await h.reveal(tester, check);
      await tester.tap(check);
      await _frame(tester);
      for (final row in ['nodes', 'groups', 'rules']) {
        final metric = find.byKey(ValueKey('profile-review-$row'));
        expect(find.descendant(of: metric, matching: find.text('1')),
            findsOneWidget);
        final detail = row == 'rules'
            ? (language == AppLanguage.zh ? '1 个位置变化' : '1 position changed')
            : (language == AppLanguage.zh ? '修改 1' : '1 modified');
        expect(
            find.descendant(of: metric, matching: find.textContaining(detail)),
            findsOneWidget);
      }
      expect(
          find.textContaining(language == AppLanguage.zh ? '新增 0' : '0 added'),
          findsNothing);
      final details = find.byKey(const Key('profile-update-metadata-details'));
      await _captureSubscription(tester, '${language.name}-update-summary');
      await tester.ensureVisible(details);
      await tester.tap(details);
      await _frame(tester);
      await _captureSubscription(tester, '${language.name}-update-details');
      expect(
          find.textContaining(
              language == AppLanguage.zh ? '（端点变化）' : '(endpoint changed)'),
          findsOneWidget);
      expect(find.textContaining('AUTO (select) → AUTO (url-test)'),
          findsOneWidget);
      expect(find.textContaining('example.com → DIRECT'), findsOneWidget);
      expect(find.textContaining('private-endpoint'), findsNothing);
      expect(find.textContaining('raw-secret'), findsNothing);
      expect(find.textContaining('https://'), findsNothing);
      expect(tester.takeException(), isNull);
      await tester.tap(find.text(language == AppLanguage.zh ? '取消' : 'Cancel'));
      await _frame(tester);
      expect(h.client.applies, isEmpty);
      expect(h.released, [_lease]);
    });

    testWidgets('restore-as-new never deletes current metadata $language',
        (tester) async {
      final h = _Harness(language: language);
      h.client.previewProfile = _profile('new-profile', 'backup.yaml');
      await h.mount(tester, profile: _metadataProfile());
      // The maintenance route also offers create, independently of the
      // dedicated creation route tested above.
      await h.openTask(tester, 'backups');
      final restore =
          find.text(language == AppLanguage.zh ? '从备份恢复' : 'Restore backup');
      await h.reveal(tester, restore);
      await tester.tap(restore);
      await _frame(tester);
      await tester.tap(find.text(language == AppLanguage.zh
          ? '创建一份新配置'
          : 'Create a new configuration'));
      await _frame(tester);
      final review = find.descendant(
          of: find.byType(AlertDialog), matching: find.byType(Text));
      final text = tester.widgetList<Text>(review).map((v) => v.data).join(' ');
      final nodes = find.byKey(const ValueKey('profile-review-nodes'));
      expect(
          find.descendant(of: nodes, matching: find.text('0')), findsOneWidget);
      expect(
          find.descendant(
              of: nodes,
              matching: find.text(language == AppLanguage.zh ? '节点' : 'Nodes')),
          findsOneWidget);
      expect(
          text,
          isNot(contains(
              language == AppLanguage.zh ? '无法对比' : 'Couldn’t compare')));
      expect(
          text, isNot(contains(language == AppLanguage.zh ? '移除' : 'removed')));
      expect(text, isNot(contains('1 → 0')));
      expect(h.client.previews.single.profileId, isNull);
      await tester.tap(find.text(language == AppLanguage.zh ? '取消' : 'Cancel'));
      await _frame(tester);
      expect(h.client.applies, isEmpty);
    });

    for (final suspended in [false, true]) {
      testWidgets(
          'subscription preview reports changed grant scope only when Core suspends it $language $suspended',
          (tester) async {
        final h = _Harness(language: language);
        if (suspended) {
          h.client.previewWarnings = [
            'current_enhancement_grants_require_review'
          ];
        }
        await h.mount(tester);
        final check = find
            .text(language == AppLanguage.zh ? '检查更新' : 'Check for updates');
        await h.reveal(tester, check);
        await tester.tap(check);
        await _frame(tester);
        expect(h.client.previews.single.kind, ProfileUpdateKindView.yaml);
        expect(
            find.textContaining(language == AppLanguage.zh
                ? '范围已变化的换线授权将暂停'
                : 'The update pauses rerouting permissions'),
            suspended ? findsOneWidget : findsNothing);
        expect(
            find.textContaining(language == AppLanguage.zh
                ? '配置 → 智能选路'
                : 'Setup → Smart routing'),
            suspended ? findsOneWidget : findsNothing);
        expect(h.client.applies, isEmpty);
      });
    }
    testWidgets('unprojected content change requires source review $language',
        (tester) async {
      final h = _Harness(language: language);
      h.client.previewProfile = _profile('preview', 'after.yaml', sha: 'new');
      await h.mount(tester,
          profile: _profile('profile-a', 'before.yaml', sha: 'old'));
      final check =
          find.text(language == AppLanguage.zh ? '检查更新' : 'Check for updates');
      await h.reveal(tester, check);
      await tester.tap(check);
      await _frame(tester);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '其他配置内容已变化'
              : 'other configuration content changed'),
          findsOneWidget);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '上述元数据及配置内容相同'
              : 'metadata above and configuration content are unchanged'),
          findsNothing);
      await tester.tap(find.text(language == AppLanguage.zh ? '取消' : 'Cancel'));
      await _frame(tester);
    });

    testWidgets(
        'unchanged subscription skips applying and releases content $language',
        (tester) async {
      final h = _Harness(language: language);
      h.client.previewWarnings = ['subscription_content_unchanged'];
      await h.mount(tester);
      final check =
          find.text(language == AppLanguage.zh ? '检查更新' : 'Check for updates');
      await h.reveal(tester, check);
      await tester.tap(check);
      await _frame(tester);

      expect(find.byType(AlertDialog), findsNothing);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '订阅内容与当前配置相同。'
              : 'The subscription matches the current configuration.'),
          findsOneWidget);
      expect(h.client.previews, hasLength(1));
      expect(h.client.applies, isEmpty);
      expect(h.released, [_lease]);
    });

    testWidgets('subscription review locates blocked Android rules $language',
        (tester) async {
      final h = _Harness(language: language);
      h.client.previewProfile =
          _profile('profile-a', 'changed.yaml', warnings: [
        'profile contains PROCESS/UID routing rules or referenced classical rules that Core cannot audit; tunnel startup requires Host connection-owner resolution',
        'owner-rule-locations-v1:1|UID@rules[1]@1',
      ]);
      await h.mount(tester);
      final check =
          find.text(language == AppLanguage.zh ? '检查更新' : 'Check for updates');
      await h.reveal(tester, check);
      await tester.tap(check);
      await _frame(tester);

      expect(
          find.text(language == AppLanguage.zh
              ? '此配置无法在 Android 上连接 VPN'
              : 'This profile cannot start the Android VPN'),
          findsOneWidget);
      expect(find.text('UID · rules[1]'), findsOneWidget);
      await tester.tap(find.text(language == AppLanguage.zh ? '取消' : 'Cancel'));
      await _frame(tester);
      expect(h.client.applies, isEmpty);
      expect(h.released, [_lease]);
    });
  }

  testWidgets('late subscription failure cannot describe a replacement profile',
      (tester) async {
    final h = _Harness();
    final waiting = Completer<ProfileContentLeaseView>();
    h.client.subscriptionContent = waiting.future;
    await h.mount(tester);
    final check = find.text('Check for updates');
    await h.reveal(tester, check);
    await tester.tap(check);
    await _frame(tester);
    await h.mount(tester, profile: _profile('profile-c', 'switched.yaml'));
    waiting
        .completeError(StateError('connection lost partway through download'));
    await _frame(tester);
    await h.showIdentity(tester);
    expect(find.text('switched'), findsOneWidget);
    expect(find.byKey(const Key('profile-maintenance-outcome')), findsNothing);
    expect(h.client.previews, isEmpty);
    expect(h.client.applies, isEmpty);
    expect(h.saved, isEmpty);
  });

  testWidgets('a downloaded lease is released after the page is disposed',
      (tester) async {
    final h = _Harness();
    final waiting = Completer<ProfileContentLeaseView>();
    h.client.subscriptionContent = waiting.future;
    await h.mount(tester);
    final check = find.text('Check for updates');
    await h.reveal(tester, check);
    await tester.tap(check);
    await _frame(tester);
    await tester.pumpWidget(const SizedBox());
    waiting.complete(_lease);
    await _frame(tester);
    expect(h.released, [_lease]);
    expect(h.client.previews, isEmpty);
    expect(h.client.applies, isEmpty);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'same ID replaced during a subscription fetch cannot preview stale content',
      (tester) async {
    final h = _Harness();
    final waiting = Completer<ProfileContentLeaseView>();
    h.client.subscriptionContent = waiting.future;
    await h.mount(tester,
        profile: _profile('profile-a', 'before.yaml', sha: 'old'));
    final check = find.text('Check for updates');
    await h.reveal(tester, check);
    await tester.tap(check);
    await _frame(tester);
    await h.mount(tester,
        profile: _profile('profile-a', 'changed.yaml', sha: 'new'));
    waiting.complete(_lease);
    await _frame(tester);
    expect(h.released, [_lease]);
    expect(h.client.previews, isEmpty);
    expect(h.client.applies, isEmpty);
  });

  testWidgets('large metadata review stays bounded at enlarged phone text',
      (tester) async {
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final h = _Harness();
    h.client.previewProfile = _profile('preview', 'large.yaml',
        nodes: List.generate(
            1000,
            (i) => NodeView(
                displayName: 'Node $i', type: 'ss', endpointHash: '$i')));
    await h.mount(tester, scale: 2);
    await h.openBackupPreview(tester);
    final details = find.byKey(const Key('profile-update-metadata-details'));
    await tester.ensureVisible(details);
    await tester.tap(details);
    await _frame(tester);
    expect(find.textContaining('997 more changed entries'), findsOneWidget);
    expect(find.textContaining('Node 2 (ss)'), findsOneWidget);
    expect(find.textContaining('Node 3 (ss)'), findsNothing);
    expect(tester.takeException(), isNull);
    await tester.tap(find.text('Cancel'));
    await _frame(tester);
    expect(h.client.applies, isEmpty);
  });

  for (final duringPreview in [true, false]) {
    testWidgets(
        'same-ID content change ${duringPreview ? 'during preview' : 'before confirmation'} cannot apply old review',
        (tester) async {
      final h = _Harness();
      final waiting = Completer<ProfileUpdatePreviewView>();
      if (duringPreview) h.client.previewResult = waiting.future;
      await h.mount(tester,
          profile: _profile('profile-a', 'before.yaml', sha: 'old'));
      final check = find.text('Check for updates');
      await h.reveal(tester, check);
      await tester.tap(check);
      await _frame(tester);
      await h.mount(tester,
          profile: _profile('profile-a', 'changed.yaml', sha: 'new'));
      if (duringPreview) {
        waiting.complete(ProfileUpdatePreviewView(
            profile: _profile('preview', 'preview.yaml'),
            configurationRevision: 'revision-profile-a',
            preservesUserConfiguration: true,
            restoredRuleCount: 0,
            warnings: const []));
      } else {
        await tester.tap(find.text('Apply'));
      }
      await _frame(tester);
      expect(find.byType(AlertDialog), findsNothing);
      expect(
          find.textContaining('This preview was not applied'), findsOneWidget);
      expect(h.client.applies, isEmpty);
      expect(h.released, [_lease]);
    });
  }

  testWidgets('own commit hydration after dispatch does not reject the save',
      (tester) async {
    final h = _Harness();
    await h.mount(tester,
        profile: _profile('profile-a', 'before.yaml', sha: 'old'));
    final waiting = Completer<RuntimeMutationCommit>();
    h.client.applyCommit = () => waiting.future;
    final check = find.text('Check for updates');
    await h.reveal(tester, check);
    await tester.tap(check);
    await _frame(tester);
    await tester.tap(find.text('Apply'));
    await _frame(tester);
    expect(h.client.applies, hasLength(1));
    // Model Host readback reaching the widget before the RPC completion.
    await h.mount(tester,
        profile: _profile('profile-a', 'saved.yaml', sha: 'new'));
    waiting.complete(RuntimeMutationCommit(
        profileId: 'profile-a',
        handle: _handle,
        stateVersion: CoreStateVersionView(
            lineage: 's1:11111111111111111111111111111111', generation: 3)));
    await _frame(tester);
    expect(h.saved, ['profile-a']);
    expect(h.released, [_lease]);
    expect(find.textContaining('Configuration saved.'), findsOneWidget);
    expect(find.textContaining('This preview was not applied'), findsNothing);
  });

  testWidgets('same-ID hydration preserves unknown-save command and query',
      (tester) async {
    final h = _Harness();
    h.client.pendingOnce = true;
    await h.mount(tester,
        profile: _profile('profile-a', 'before.yaml', sha: 'old'));
    final check = find.text('Check for updates');
    await h.reveal(tester, check);
    await tester.tap(check);
    await _frame(tester);
    final reviewed = h.client.previews.single;
    await tester.tap(find.text('Apply'));
    await _frame(tester);
    await h.mount(tester,
        profile: _profile('profile-a', 'saved.yaml', sha: 'new'));
    await tester.tap(find.byKey(const Key('profile-maintenance-resume')));
    await _frame(tester);
    expect(h.client.applies, hasLength(2));
    expect(h.client.applies.last.$1, same(reviewed));
    expect(h.client.applies.last.$2, same(_handle));
    expect(h.released, [_lease]);
    expect(h.saved, ['profile-b']);
  });

  testWidgets(
      'backup cancel and export failure preserve current configuration and do not claim success',
      (tester) async {
    final h = _Harness();
    await h.mount(tester);
    await h.openTask(tester, 'backups');
    await tester.ensureVisible(find.text('Export backup'));
    await _frame(tester);
    await tester.tap(find.text('Export backup'));
    await _frame(tester);
    await tester.tap(find.text('Cancel'));
    await _frame(tester);
    expect(h.client.backups, isEmpty);
    expect(h.exported, isEmpty);
    h.failExport = true;
    await h.openTask(tester, 'backups');
    await tester.ensureVisible(find.text('Export backup'));
    await _frame(tester);
    await tester.tap(find.text('Export backup'));
    await _frame(tester);
    await tester.tap(find.text('Choose location'));
    await _frame(tester);
    expect(h.client.backups, [('profile-a', 'revision-profile-a')]);
    expect(find.text('Configuration backup exported.'), findsNothing);
    await h.showIdentity(tester);
    expect(find.text('original'), findsOneWidget);
    expect(h.saved, isEmpty);
    expect(h.client.applies, isEmpty);
  });

  testWidgets(
      'replacing the profile during backup read does not export the old owner and allows a fresh export',
      (tester) async {
    final h = _Harness();
    final waiting = Completer<Uint8List>();
    h.client.backupContent = waiting.future;
    await h.mount(tester);
    await h.openBackupExport(tester);
    expect(h.client.backups, [('profile-a', 'revision-profile-a')]);
    expect(h.exported, isEmpty);

    await h.mount(tester, profile: _profile('profile-c', 'switched.yaml'));
    waiting.complete(Uint8List.fromList(utf8.encode('{"old-owner":true}')));
    await _frame(tester);
    expect(h.exported, isEmpty);
    expect(find.text('Configuration backup exported.'), findsNothing);
    await h.showIdentity(tester);
    expect(find.text('switched'), findsOneWidget);
    expect(h.client.applies, isEmpty);
    expect(h.saved, isEmpty);

    h.client.backupContent = null;
    await h.openBackupExport(tester);
    expect(h.client.backups, [
      ('profile-a', 'revision-profile-a'),
      ('profile-c', 'revision-profile-c'),
    ]);
    expect(h.exported, ['{"backup":true}']);
    await h.showIdentity(tester);
    expect(find.text('Configuration backup exported.'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'disposing the page during backup read does not open the exporter',
      (tester) async {
    final h = _Harness();
    final waiting = Completer<Uint8List>();
    h.client.backupContent = waiting.future;
    await h.mount(tester);
    await h.openBackupExport(tester);
    expect(h.client.backups, [('profile-a', 'revision-profile-a')]);
    expect(h.exported, isEmpty);

    await tester.pumpWidget(const SizedBox.shrink());
    waiting.complete(Uint8List.fromList(utf8.encode('{"old-owner":true}')));
    await _frame(tester);
    expect(h.exported, isEmpty);
    expect(h.client.applies, isEmpty);
    expect(h.saved, isEmpty);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'replacing the profile during system export does not publish old-owner success',
      (tester) async {
    final h = _Harness();
    final waiting = Completer<ExportDiagnosticsResultView>();
    h.exportResult = waiting.future;
    await h.mount(tester);
    await h.openBackupExport(tester);
    expect(h.client.backups, [('profile-a', 'revision-profile-a')]);
    expect(h.exported, ['{"backup":true}']);

    await h.mount(tester, profile: _profile('profile-c', 'switched.yaml'));
    waiting.complete(const ExportDiagnosticsResultView(
        exported: true, fileName: 'backup.txt', uri: 'content://backup'));
    await _frame(tester);
    expect(h.client.backups, [('profile-a', 'revision-profile-a')]);
    expect(h.exported, ['{"backup":true}']);
    await h.showIdentity(tester);
    expect(find.text('switched'), findsOneWidget);
    expect(find.text('Configuration backup exported.'), findsNothing);
    expect(find.byKey(const Key('profile-maintenance-outcome')), findsNothing);
    expect(h.client.applies, isEmpty);
    expect(h.saved, isEmpty);
    expect(tester.takeException(), isNull);
  });

  for (final replaceClient in [false, true]) {
    final owner = replaceClient ? 'client' : 'profile';
    testWidgets(
        'backup read failure after $owner replacement does not describe the current owner',
        (tester) async {
      final h = _Harness();
      final originalClient = h.client;
      final waiting = Completer<Uint8List>();
      originalClient.backupContent = waiting.future;
      await h.mount(tester);
      await h.openBackupExport(tester);
      expect(originalClient.backups, [('profile-a', 'revision-profile-a')]);
      expect(h.exported, isEmpty);

      if (replaceClient) h.client = _Client();
      await h.mount(tester,
          profile: replaceClient
              ? _profile('profile-a', 'original.yaml')
              : _profile('profile-c', 'switched.yaml'));
      waiting.completeError(StateError('obsolete backup read failure'));
      await _frame(tester);
      await h.showIdentity(tester);
      expect(
          find.text(replaceClient ? 'original' : 'switched'), findsOneWidget);
      expect(
          find.byKey(const Key('profile-maintenance-outcome')), findsNothing);
      expect(h.exported, isEmpty);
      expect(originalClient.applies, isEmpty);
      expect(h.client.applies, isEmpty);
      expect(h.saved, isEmpty);
      if (replaceClient) expect(h.client.backups, isEmpty);
      expect(tester.takeException(), isNull);
    });

    testWidgets(
        'system export failure after $owner replacement does not describe the current owner',
        (tester) async {
      final h = _Harness();
      final originalClient = h.client;
      final waiting = Completer<ExportDiagnosticsResultView>();
      h.exportResult = waiting.future;
      await h.mount(tester);
      await h.openBackupExport(tester);
      expect(originalClient.backups, [('profile-a', 'revision-profile-a')]);
      expect(h.exported, ['{"backup":true}']);

      if (replaceClient) h.client = _Client();
      await h.mount(tester,
          profile: replaceClient
              ? _profile('profile-a', 'original.yaml')
              : _profile('profile-c', 'switched.yaml'));
      waiting.completeError(StateError('obsolete system export failure'));
      await _frame(tester);
      await h.showIdentity(tester);
      expect(
          find.text(replaceClient ? 'original' : 'switched'), findsOneWidget);
      expect(
          find.byKey(const Key('profile-maintenance-outcome')), findsNothing);
      expect(h.exported, ['{"backup":true}']);
      expect(originalClient.applies, isEmpty);
      expect(h.client.applies, isEmpty);
      expect(h.saved, isEmpty);
      if (replaceClient) expect(h.client.backups, isEmpty);
      expect(tester.takeException(), isNull);
    });
  }

  for (final language in AppLanguage.values) {
    testWidgets('maintenance task navigation supports 2x ${language.name}',
        (tester) async {
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final h = _Harness(language: language);
      await h.mount(tester, scale: 2);
      await h.openTask(tester, 'history');
      await h.showIdentity(tester);
      expect(find.text('original'), findsOneWidget);
      await h.reveal(
          tester,
          find.text(language == AppLanguage.en
              ? 'No versions to restore yet'
              : '还没有可恢复的版本'));
      await h.openTask(tester, 'backups');
      final restore =
          find.text(language == AppLanguage.en ? 'Restore backup' : '从备份恢复');
      await h.reveal(tester, restore);
      await tester.tap(restore);
      await _frame(tester);
      expect(find.byType(SimpleDialog), findsOneWidget);
      expect(h.client.applies, isEmpty);
      expect(tester.takeException(), isNull);
    });

    for (final error in const [
      ProfileFilePickerTimedOut(),
      ProfileFilePickerExpired()
    ]) {
      testWidgets(
          'backup selection ${error.runtimeType} prompts a new pick ${language.name}',
          (tester) async {
        final h = _Harness(language: language)..pickError = error;
        await h.mount(tester);
        await h.openTask(tester, 'backups');
        final restore =
            find.text(language == AppLanguage.en ? 'Restore backup' : '从备份恢复');
        await tester.ensureVisible(restore);
        await _frame(tester);
        await tester.tap(restore);
        await _frame(tester);
        final t = AppStrings(language);
        expect(
            find.text(error is ProfileFilePickerTimedOut
                ? t.profileFilePickerTimedOut
                : t.profileFilePickerExpired),
            findsOneWidget);
        expect(h.pickCalls, 1);
        expect(h.client.previews, isEmpty);
        expect(h.client.applies, isEmpty);
        expect(h.saved, isEmpty);
        expect(h.released, isEmpty);
      });
    }
    for (final failure in [
      (
        'ACTIVITY_REF_EXPIRED',
        common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        '本次文件选择已过期',
        'This file selection expired'
      ),
      (
        'PROFILE_FILE_TOO_LARGE',
        common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        '所选备份超过 4 MiB，无法读取。请选择不超过 4 MiB 的 NetPilot 配置备份；当前配置未更改。',
        'The selected backup exceeds 4 MiB and cannot be read. Select a NetPilot configuration backup no larger than 4 MiB; the current configuration is unchanged.'
      ),
      (
        'PROFILE_FILE_SOURCE_INVALID',
        common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        '所选文件类型或内容无法读取',
        'selected file type or content'
      ),
      (
        'PROFILE_FILE_READ_TIMEOUT',
        common.ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED,
        '读取所选文件超时',
        'selected file timed out'
      ),
      (
        'PROFILE_FILE_READ_FAILED',
        common.ErrorCode.ERROR_CODE_UNAVAILABLE,
        '未能读取所选文件',
        'selected file could not be read'
      ),
    ]) {
      testWidgets(
          'file selection ${failure.$1} explains recovery ${language.name}',
          (tester) async {
        final h = _Harness(language: language)
          ..pickError = NetPilotControlV1Exception(
              'PROFILE_FILE_TOO_LARGE content://private-provider/secret-token',
              code: failure.$2,
              origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
              activityRequestBrokerCode: failure.$1);
        await h.mount(tester);
        await h.openTask(tester, 'backups');
        final restore =
            find.text(language == AppLanguage.en ? 'Restore backup' : '从备份恢复');
        await tester.ensureVisible(restore);
        await _frame(tester);
        await tester.tap(restore);
        await _frame(tester);
        expect(
            find.textContaining(
                language == AppLanguage.zh ? failure.$3 : failure.$4),
            findsOneWidget);
        if (failure.$1 == 'PROFILE_FILE_TOO_LARGE') {
          expect(
              find.text(language == AppLanguage.zh ? failure.$3 : failure.$4),
              findsOneWidget);
        }
        expect(
            find.textContaining(language == AppLanguage.zh
                ? '配置已发生变化'
                : 'configuration changed'),
            findsNothing);
        expect(find.textContaining('PROFILE_FILE_TOO_LARGE'), findsNothing);
        expect(find.textContaining('private-provider'), findsNothing);
        expect(h.pickCalls, 1);
        expect(h.client.previews, isEmpty);
        expect(h.client.applies, isEmpty);
        expect(h.saved, isEmpty);
        expect(h.released, isEmpty);
        expect(tester.takeException(), isNull);
      });
    }
    for (final origin in [common.ErrorOrigin.ERROR_ORIGIN_CORE, null]) {
      testWidgets(
          'oversized backup broker code from $origin keeps prior failure path ${language.name}',
          (tester) async {
        final h = _Harness(language: language)
          ..pickError = NetPilotControlV1Exception(
              'PROFILE_FILE_TOO_LARGE content://private-provider/secret-token',
              code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
              origin: origin,
              activityRequestBrokerCode: 'PROFILE_FILE_TOO_LARGE');
        await h.mount(tester);
        await h.openTask(tester, 'backups');
        final restore =
            find.text(language == AppLanguage.en ? 'Restore backup' : '从备份恢复');
        await tester.ensureVisible(restore);
        await _frame(tester);
        await tester.tap(restore);
        await _frame(tester);
        expect(
            find.textContaining(language == AppLanguage.zh
                ? '配置已发生变化或应用条件不满足'
                : 'configuration changed or apply requirements were not met'),
            findsOneWidget);
        expect(find.textContaining('4 MiB'), findsNothing);
        expect(find.textContaining('private-provider'), findsNothing);
        expect(find.textContaining('PROFILE_FILE_TOO_LARGE'), findsNothing);
        expect(h.pickCalls, 1);
        expect(h.client.previews, isEmpty);
        expect(h.client.applies, isEmpty);
        expect(h.saved, isEmpty);
        expect(h.released, isEmpty);
        expect(tester.takeException(), isNull);
      });
    }
    testWidgets(
        'enhancement-only backup preview discloses fresh review ${language.name}',
        (tester) async {
      final h = _Harness(language: language);
      h.client.previewWarnings = ['restored_enhancement_inputs_require_review'];
      await h.mount(tester);
      await h.openTask(tester, 'backups');
      final restore =
          find.text(language == AppLanguage.en ? 'Restore backup' : '从备份恢复');
      await tester.ensureVisible(restore);
      await _frame(tester);
      await tester.tap(restore);
      await _frame(tester);
      await tester.tap(find.text(language == AppLanguage.en
          ? 'Create a new configuration'
          : '创建一份新配置'));
      await _frame(tester);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '原换线授权仅供审阅'
              : 'Previous rerouting permissions are for review only'),
          findsOneWidget);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '恢复备份不会自动授权'
              : 'Restoring a backup does not grant permission'),
          findsOneWidget);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '新配置的「换线授权」中点「结束待审阅」'
              : 'In the new profile, open Rerouting permissions and select End pending review'),
          findsOneWidget);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '撤销历史会保留，来源配置的授权不受影响'
              : 'Revocation history and permissions in the source profile stay unchanged'),
          findsOneWidget);
      expect(find.text('restored_enhancement_inputs_require_review'),
          findsNothing);
      expect(h.client.restoredInputCount, 0);
      expect(h.client.applies, isEmpty);
      await tester.tap(find.text(language == AppLanguage.en ? 'Cancel' : '取消'));
      await _frame(tester);
      expect(h.client.applies, isEmpty);
      expect(h.saved, isEmpty);
      expect(h.released, [_lease]);
      expect(tester.takeException(), isNull);
    });
    testWidgets('parse error explains safe recovery ${language.name}',
        (tester) async {
      final h = _Harness(language: language);
      h.client.previewError = const FormatException('private parse detail');
      await h.mount(tester);
      await h.openTask(tester, 'backups');
      final restore =
          find.text(language == AppLanguage.en ? 'Restore backup' : '从备份恢复');
      await tester.ensureVisible(restore);
      await _frame(tester);
      await tester.tap(restore);
      await _frame(tester);
      await tester.tap(find.text(language == AppLanguage.en
          ? 'Create a new configuration'
          : '创建一份新配置'));
      await _frame(tester);
      expect(
          find.textContaining(
              language == AppLanguage.en ? 'format or integrity' : '格式或完整性'),
          findsOneWidget);
      expect(find.textContaining('private parse detail'), findsNothing);
      expect(h.released, [_lease]);
      expect(h.saved, isEmpty);
    });
  }

  void expectSetting(String id, AppLanguage language, {required bool changed}) {
    final label = changed
        ? (language == AppLanguage.zh ? '有变化' : 'Changed')
        : (language == AppLanguage.zh ? '未变化' : 'Unchanged');
    expect(
        find.descendant(
            of: find.byKey(ValueKey('profile-setting-$id')),
            matching: find.text(label)),
        findsOneWidget);
  }

  for (final language in AppLanguage.values) {
    testWidgets(
      'history review shows same-YAML policy change before cancel $language',
      (tester) async {
        final h = _Harness(language: language);
        h.client.revisions = [_historyRevision];
        h.client.previewProfile = _profile(
          'profile-a',
          'owned-history.yaml',
          sha: 'same-yaml',
        );
        h.client.currentSettings = _reviewSettings(preset: 'low-latency-v1');
        h.client.candidateSettings = _reviewSettings();
        h.client.previewRuleCount = 0;
        await h.mount(
          tester,
          profile: _profile(
            'profile-a',
            'owned-history.yaml',
            sha: 'same-yaml',
          ),
        );
        await h.openTask(tester, 'history');
        final restore = find.text(
          language == AppLanguage.zh ? '预览并恢复' : 'Preview and restore',
        );
        await h.reveal(tester, restore);
        await tester.tap(restore);
        await _frame(tester);
        expectSetting('policy', language, changed: true);
        expect(
          find.textContaining(
            language == AppLanguage.zh
                ? '策略 · 低延迟 → 智能均衡'
                : 'Policy · Low latency → Smart balance',
          ),
          findsOneWidget,
        );
        expect(
          find.textContaining(
            language == AppLanguage.zh
                ? '原始 YAML 内容相同'
                : 'original YAML are unchanged',
          ),
          findsOneWidget,
        );
        expect(
          find.textContaining(
            language == AppLanguage.zh
                ? '恢复历史版本中的策略'
                : 'Restore the previous version’s policy',
          ),
          findsOneWidget,
        );
        expect(
          find.textContaining(
            language == AppLanguage.zh
                ? '恢复备份中的策略'
                : 'Restore the backup’s policy',
          ),
          findsNothing,
        );
        expect(h.client.applies, isEmpty);
        await tester.tap(
          find.text(language == AppLanguage.zh ? '取消' : 'Cancel'),
        );
        await _frame(tester);
        expect(h.client.applies, isEmpty);
        expect(h.saved, isEmpty);
        expect(h.client.previews.single.revisionId, _historyRevision.id);
      },
    );

    testWidgets(
      'backup review flags same-count rule and app selections $language',
      (tester) async {
        final h = _Harness(language: language);
        h.client.currentSettings = _reviewSettings(
          overlays: 1,
          mode: 'exclude',
          packages: 1,
        );
        h.client.candidateSettings = _reviewSettings(
          overlays: 1,
          mode: 'exclude',
          packages: 1,
        );
        h.client.overlayRulesChanged = true;
        h.client.appScopeSelectionChanged = true;
        await h.mount(tester);
        await h.openTask(tester, 'backups');
        final restore = find.text(
          language == AppLanguage.zh ? '从备份恢复' : 'Restore backup',
        );
        await h.reveal(tester, restore);
        await tester.tap(restore);
        await _frame(tester);
        await tester.tap(
          find.text(
            language == AppLanguage.zh
                ? '替换当前配置'
                : 'Replace current configuration',
          ),
        );
        await _frame(tester);
        await _captureSubscription(tester, '${language.name}-restore-review');
        expectSetting('policy', language, changed: false);
        expectSetting('rules', language, changed: true);
        expectSetting('apps', language, changed: true);
        expect(find.textContaining('1 → 1'), findsNothing);
        expect(
          find.textContaining(
            language == AppLanguage.zh ? '附加规则 · 1 条' : 'Extra rules · 1',
          ),
          findsOneWidget,
        );
        expect(
          find.textContaining(
            language == AppLanguage.zh
                ? '应用范围 · 绕过选中的 1 个应用'
                : 'Apps · Bypass 1 selected application',
          ),
          findsOneWidget,
        );
        expect(
          find.textContaining(
            language == AppLanguage.zh
                ? '恢复备份中的策略'
                : 'Restore the backup’s policy',
          ),
          findsOneWidget,
        );
        expect(
          find.textContaining(
            language == AppLanguage.zh
                ? '恢复历史版本中的策略'
                : 'Restore the previous version’s policy',
          ),
          findsNothing,
        );
        expect(find.textContaining('private-route-name'), findsNothing);
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = const Size(320, 568);
        addTearDown(tester.view.reset);
        await tester.pumpAndSettle();
        final apps = find.byKey(const ValueKey('profile-setting-apps'));
        await tester.ensureVisible(apps);
        await tester.pumpAndSettle();
        final changed = find.descendant(
            of: apps,
            matching:
                find.text(language == AppLanguage.zh ? '有变化' : 'Changed'));
        expect(changed.hitTestable(), findsOneWidget);
        await _captureSubscription(
            tester, '${language.name}-restore-review-phone');
        expect(tester.takeException(), isNull);
        await tester.tap(
          find.text(language == AppLanguage.zh ? '取消' : 'Cancel'),
        );
        await _frame(tester);
        expect(h.client.applies, isEmpty);
        expect(h.saved, isEmpty);
      },
    );

    testWidgets(
      'identical settings do not claim a change from policy identity hash $language',
      (tester) async {
        final h = _Harness(language: language);
        h.client.revisions = [_historyRevision];
        h.client.currentSettings = _reviewSettings(hash: 'old-identity');
        h.client.candidateSettings = _reviewSettings(hash: 'new-identity');
        h.client.previewRuleCount = 0;
        await h.mount(tester);
        await h.openTask(tester, 'history');
        final restore = find.text(
          language == AppLanguage.zh ? '预览并恢复' : 'Preview and restore',
        );
        await h.reveal(tester, restore);
        await tester.tap(restore);
        await _frame(tester);
        for (final id in ['rules', 'apps', 'policy']) {
          expectSetting(id, language, changed: false);
        }
        expect(
          find.textContaining(
            language == AppLanguage.zh ? '策略 · 智能均衡' : 'Policy · Smart balance',
          ),
          findsOneWidget,
        );
        expect(
          find.textContaining(
            language == AppLanguage.zh ? '附加规则 · 0 条' : 'Extra rules · 0',
          ),
          findsOneWidget,
        );
        expect(
          find.textContaining(
            language == AppLanguage.zh ? '有变化' : 'Changed',
          ),
          findsNothing,
        );
        await tester.tap(
          find.text(language == AppLanguage.zh ? '取消' : 'Cancel'),
        );
        await _frame(tester);
        expect(h.client.applies, isEmpty);
      },
    );
  }

  testWidgets('custom policies with different parameters are reviewable', (
    tester,
  ) async {
    final h = _Harness();
    h.client.revisions = [_historyRevision];
    h.client.currentSettings = _reviewSettings(
      custom: true,
      timeout: 5000,
      expected: 'https://private-user:private-token@example.invalid/probe',
    );
    h.client.candidateSettings = _reviewSettings(
        custom: true,
        timeout: 9000,
        expected:
            'https://another-private-user:another-private-token@example.invalid/probe');
    h.client.previewRuleCount = 0;
    await h.mount(tester);
    await h.openTask(tester, 'history');
    final restore = find.text('Preview and restore');
    await h.reveal(tester, restore);
    await tester.tap(restore);
    await _frame(tester);
    expectSetting('policy', AppLanguage.en, changed: true);
    expect(
      find.textContaining(
        'Policy · Custom policy',
      ),
      findsOneWidget,
    );
    final details = find.byKey(
      const Key('profile-update-policy-settings-details'),
    );
    await tester.ensureVisible(details);
    await tester.tap(details);
    await _frame(tester);
    expect(
      find.text('Probe timeout (milliseconds): 5000 → 9000'),
      findsOneWidget,
    );
    expect(
      find.textContaining('Custom check condition changed.'),
      findsOneWidget,
    );
    expect(find.textContaining('private-token'), findsNothing);
    expect(find.textContaining('https://'), findsNothing);
    expect(find.textContaining('private-route-name'), findsNothing);
    await tester.tap(find.text('Cancel'));
    await _frame(tester);
    expect(h.client.applies, isEmpty);
  });

  testWidgets('unchanged legacy settings still disclose required migration', (
    tester,
  ) async {
    final h = _Harness();
    h.client.revisions = [_historyRevision];
    final legacy = _reviewSettings(
      custom: true,
      dynamicRules: null,
      compatibility: RoutingPolicyCompatibilityView.migrationRequired,
      migration: RoutingPolicyMigrationStateView.legacyHostPreferenceRequired,
    );
    h.client.currentSettings = legacy;
    h.client.candidateSettings = legacy;
    h.client.previewRuleCount = 0;
    await h.mount(tester);
    await h.openTask(tester, 'history');
    final restore = find.text('Preview and restore');
    await h.reveal(tester, restore);
    await tester.tap(restore);
    await _frame(tester);
    expectSetting('policy', AppLanguage.en, changed: false);
    expect(
      find.textContaining('Policy · Custom policy'),
      findsOneWidget,
    );
    expect(find.textContaining('This policy needs review.'), findsOneWidget);
    expect(
      find.textContaining('Resolve compatibility or migration'),
      findsOneWidget,
    );
    await tester.tap(find.text('Cancel'));
    await _frame(tester);
    expect(h.client.applies, isEmpty);
  });

  testWidgets('failed lifecycle load does not claim an empty history',
      (tester) async {
    final h = _Harness();
    h.client.failLifecycle = true;
    await h.mount(tester);
    await h.openTask(tester, 'history');
    expect(find.text('History is not loaded'), findsOneWidget);
    expect(find.text('No versions to restore yet'), findsNothing);
    await h.showIdentity(tester);
    expect(find.text('original'), findsOneWidget);
  });

  testWidgets(
      'background settings opt in explicitly and only open review on tap',
      (tester) async {
    final h = _Harness();
    final client = _BackgroundCheckClient();
    h.client = client;
    await h.mount(tester);
    final toggle = find.byKey(const Key('subscription-background-checks'));
    expect(tester.widget<SwitchListTile>(toggle).value, isFalse);
    expect(client.changes, isEmpty);
    expect(client.downloads, isEmpty);
    await h.reveal(tester, toggle);
    await tester.tap(toggle);
    await _frame(tester);
    expect(tester.widget<SwitchListTile>(toggle).value, isTrue);
    expect(client.changes, [true]);
    expect(client.downloads, isEmpty);
    expect(client.applies, isEmpty);
    expect(
        find.byKey(const Key('profile-subscription-update')), findsOneWidget);

    final review = find.text('Review subscription update');
    await h.reveal(tester, review);
    await tester.tap(review);
    await _frame(tester);
    expect(client.downloads, hasLength(1));
    expect(client.previews, hasLength(1));
    expect(client.applies, isEmpty);
    await tester.tap(find.text('Cancel'));
    await _frame(tester);
    expect(h.released, [_lease]);
    expect(client.applies, isEmpty);
  });

  testWidgets('Config badge enters preview only for the same confirmed source',
      (tester) async {
    MockBridge.reset();
    final client = _BackgroundCheckClient()..enabled = true;
    final bridge =
        testNetPilotBridge(controlV1Client: _MaintenanceHost(client));
    final saved =
        await bridge.saveProfile(sampleConfig, sourceName: 'Daily.yaml');
    final controller = HomeController(bridge: bridge);
    await controller.start();
    client
      ..expectedProfileId = saved.profileId
      ..configurationRevision =
          controller.state.runtimeConfig?.configurationRevision;
    controller.selectRoute(HomeRoute.advancedProfiles);
    await tester.pumpWidget(TestControllerOwner(
        controller: controller,
        child: AppStringsScope(
            language: AppLanguage.en,
            onLanguageChanged: (_) {},
            child: MaterialApp(
                theme: NetPilotTheme.data(),
                home: Scaffold(
                    body: ListenableBuilder(
                        listenable: controller,
                        builder: (context, _) => HomePagePresenter(
                                controller: controller,
                                dialogs: HomeDialogs(context))
                            .build(context)))))));
    await _frame(tester);
    final maintenance =
        find.bySemanticsIdentifier(configMaintainProfileSemanticsIdentifier);
    await tester.ensureVisible(maintenance);
    await _frame(tester);
    final badge = find.byKey(const Key('config-subscription-update'));
    expect(badge, findsOneWidget);
    final statusReads = client.reads;
    await tester.pump(const Duration(minutes: 1));
    expect(client.reads, statusReads);
    expect(client.downloads, isEmpty);

    await tester.ensureVisible(badge);
    client.source = 'sha256:${'c' * 64}';
    await tester.tap(badge);
    await _frame(tester);
    expect(find.byType(ProfileLifecyclePage), findsOneWidget);
    expect(
        find.byKey(const Key('profile-subscription-update')), findsOneWidget);
    expect(client.downloads, isEmpty);
    expect(client.applies, isEmpty);

    await tester.pageBack();
    await _frame(tester);
    expect(client.reads, greaterThan(statusReads));
    await tester.ensureVisible(badge);
    await tester.tap(badge);
    await _frame(tester);
    await _frame(tester);
    expect(client.downloads, hasLength(1));
    expect(client.previews.single.expectedSubscriptionSourceId, client.source);
    expect(client.applies, isEmpty);
    expect(find.text('Apply').hitTestable(), findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await _frame(tester);
    expect(client.applies, isEmpty);
    client.enabled = false;
    await tester.pageBack();
    await _frame(tester);
    final refresh = find.byKey(const Key('config-subscription-refresh'));
    expect(badge, findsNothing);
    await tester.ensureVisible(refresh);
    await tester.tap(refresh);
    await _frame(tester);
    await _frame(tester);
    expect(client.downloads, hasLength(2));
    expect(client.previews.last.expectedSubscriptionSourceId, client.source);
    expect(find.text('Apply').hitTestable(), findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await _frame(tester);
    expect(client.applies, isEmpty);
    expect(tester.takeException(), isNull);
  });

  for (final size in [
    const Size(360, 640),
    const Size(393, 873),
    const Size(844, 390),
    const Size(1070, 760),
    const Size(1280, 800),
  ]) {
    for (final scale in [1.0, 1.3, 2.0]) {
      testWidgets(
          'subscription update status and review stay usable at $size $scale',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = size;
        addTearDown(tester.view.reset);
        final h = _Harness();
        final client = _BackgroundCheckClient()..enabled = true;
        h.client = client;
        await h.mount(tester, scale: scale);
        final badge = find.byKey(const Key('profile-subscription-update'));
        await h.reveal(tester, badge);
        expect(badge.hitTestable(), findsOneWidget);
        expect(
            find.descendant(of: badge, matching: find.text('Update available')),
            findsOneWidget);
        final review = find.text('Review subscription update');
        await h.reveal(tester, review);
        expect(review.hitTestable(), findsOneWidget);
        expect(client.downloads, isEmpty);
        expect(client.applies, isEmpty);
        expect(tester.takeException(), isNull);
      });
    }
  }

  testWidgets('lost background-check write reply is recovered by one read',
      (tester) async {
    final commit = Completer<void>();
    final client = _BackgroundCheckClient()
      ..saveGate = commit.future
      ..loseWriteReply = true;
    final h = _Harness()..client = client;
    await h.mount(tester);
    final toggle = find.byKey(const Key('subscription-background-checks'));
    await h.reveal(tester, toggle);
    await tester.tap(toggle);
    await tester.pump();

    final saving = tester.widget<SwitchListTile>(toggle);
    expect(saving.value, isFalse);
    expect(saving.onChanged, isNull);
    expect(find.text('Confirming the change…'), findsOneWidget);

    commit.complete();
    await _frame(tester);
    expect(tester.widget<SwitchListTile>(toggle).value, isTrue);
    expect(tester.widget<SwitchListTile>(toggle).onChanged, isNotNull);
    expect(client.changes, [true]);
    expect(client.reads, 2);
    expect(client.downloads, isEmpty);
  });

  testWidgets(
      'unconfirmed background setting keeps its control and a local recheck',
      (tester) async {
    final client = _BackgroundCheckClient();
    final h = _Harness()..client = client;
    await h.mount(tester);
    final toggle = find.byKey(const Key('subscription-background-checks'));
    await h.reveal(tester, toggle);
    client
      ..loseWriteReply = true
      ..failReads = true;
    await tester.tap(toggle);
    await _frame(tester);

    final unresolved = tester.widget<SwitchListTile>(toggle);
    expect(unresolved.value, isFalse);
    expect(unresolved.onChanged, isNull);
    expect(find.text('Showing the last confirmed setting.'), findsOneWidget);
    final reread = find.byKey(const Key('subscription-background-recheck'));
    expect(reread, findsOneWidget);
    expect(client.changes, [true]);
    client.failReads = false;
    await h.reveal(tester, reread);
    await tester.tap(reread);
    await _frame(tester);

    expect(tester.widget<SwitchListTile>(toggle).value, isTrue);
    expect(tester.widget<SwitchListTile>(toggle).onChanged, isNotNull);
    expect(reread, findsNothing);
    expect(client.changes, [true]);
    expect(client.reads, 3);
    expect(client.applies, isEmpty);
  });
}

void _mockClipboard(Future<Object?> Function() read,
    {ValueChanged<String>? onWrite}) {
  final messenger =
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
  messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
    if (call.method == 'Clipboard.setData') {
      onWrite?.call(call.arguments['text'] as String);
    }
    return call.method == 'Clipboard.getData' ? await read() : null;
  });
  addTearDown(
      () => messenger.setMockMethodCallHandler(SystemChannels.platform, null));
}

class _LaunchHost extends _MaintenanceHost {
  _LaunchHost(super.dailyUse);
  final diagnosticsDone = Completer<void>();
  bool diagnosticsStarted = false;
  @override
  Future<HostDiagnosticsView> getHostDiagnostics() async {
    diagnosticsStarted = true;
    await diagnosticsDone.future;
    return super.getHostDiagnostics();
  }
}

class _RecoveringStore extends CacheIntentStore {
  final recovered = Completer<void>();
  bool started = false;
  @override
  Future<TargetOperationIntentSnapshotView> read() async {
    started = true;
    await recovered.future;
    return super.read();
  }
}

class _LaunchBridge extends NetPilotBridge {
  _LaunchBridge(
      {MockNetPilotControlV1Client? client,
      TargetOperationIntentClientPort? store})
      : targetOperationIntentClient = store ?? CacheIntentStore(),
        super(
            controlV1Client: client ?? testMockControlV1Client(),
            inlineProfileSourceName: 'test-inline');

  @override
  final TargetOperationIntentClientPort targetOperationIntentClient;
}

class _DelayedHandoffHost extends MockNetPilotControlV1Client {
  _DelayedHandoffHost() : super(hostBinding: testControlV1HostBinding());

  final releaseFirstStage = Completer<void>();
  int stageCalls = 0;

  @override
  Future<ProfileContentLeaseView> putProfileContent(String content) async {
    if (++stageCalls == 1) await releaseFirstStage.future;
    return super.putProfileContent(content);
  }
}

class _DelayedStartupHandoffHost extends MockNetPilotControlV1Client {
  _DelayedStartupHandoffHost() : super(hostBinding: testControlV1HostBinding());

  final release = Completer<void>();
  bool readStarted = false;

  @override
  Future<ProfileListView> listProfiles(
      {CoreStateVersionView? minimumStateVersion}) async {
    readStarted = true;
    await release.future;
    return super.listProfiles(minimumStateVersion: minimumStateVersion);
  }
}

Future<void> Function(Map<String, Object?>) _mockAndroidLaunches({
  Map<String, Object?>? cold,
  void Function(int)? onReceipt,
}) {
  const channelName = 'netpilot/android-launch-handoffs.v1';
  const channel = MethodChannel(channelName);
  const receipts = BasicMessageChannel<Object?>(
      'netpilot/android-launch-handoff-ack.v1', StandardMessageCodec());
  final messenger =
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
  var nextId = 0;
  Map<String, Object?>? pending =
      cold == null ? null : {...cold, 'handoffId': ++nextId};
  Future<void> deliver(Map<String, Object?> event) =>
      messenger.handlePlatformMessage(channelName,
          const StandardMethodCodec().encodeSuccessEnvelope(event), null);
  messenger.setMockMethodCallHandler(channel, (call) async {
    if (call.method == 'listen' && pending != null) await deliver(pending!);
    return null;
  });
  messenger.setMockDecodedMessageHandler(receipts, (id) async {
    onReceipt?.call(id as int);
    if (pending?['handoffId'] != id) return false;
    pending = null;
    return true;
  });
  addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
  addTearDown(() => messenger.setMockDecodedMessageHandler(receipts, null));
  return (event) async {
    pending = {...event, 'handoffId': ++nextId};
    await deliver(pending!);
  };
}

class _Harness {
  _Harness({this.language = AppLanguage.en, this.controller});
  final HomeController? controller;
  Future<ProfileContentLeaseView>? pickedContent;
  Object? pickError;
  int pickCalls = 0;
  final AppLanguage language;
  _Client client = _Client();
  final released = <ProfileContentLeaseView>[];
  final saved = <String>[];
  final exported = <String>[];
  Future<ExportDiagnosticsResultView>? exportResult;
  bool failExport = false;
  Future<void> mount(WidgetTester tester,
      {ProfileView? profile,
      bool nested = false,
      double scale = 1,
      Future<AndroidSubscriptionHandoff?> Function(String)? scanSubscriptionQr,
      ProfileCreationSource? creationSource}) async {
    final page = ProfileLifecyclePage(
      key: const ValueKey('maintenance'),
      creationSource: creationSource,
      scanSubscriptionQr: scanSubscriptionQr,
      client: client,
      connectionControlsBuilder: controller == null
          ? null
          : (context, {required localOperationInProgress, required compact}) =>
              HomeConnectionControls(
                  controller: controller!,
                  localOperationInProgress: localOperationInProgress,
                  compact: compact),
      profile: profile ?? _profile('profile-a', 'original.yaml'),
      pickFile: () async {
        pickCalls++;
        if (pickError case final error?) throw error;
        return PickedProfileView(
            sourceName: 'backup.txt',
            contentLease: await (pickedContent ?? Future.value(_lease)));
      },
      releaseContent: (lease) async => released.add(lease),
      exportBackup: (content, fileName) async {
        exported.add(content);
        if (failExport) throw StateError('save failed');
        return await (exportResult ??
            Future.value(ExportDiagnosticsResultView(
                exported: true, fileName: fileName, uri: 'content://backup')));
      },
      onSaved: (commit) async => saved.add(commit.profileId),
    );
    await tester.pumpWidget(TestControllerOwner(
        controller: controller,
        child: AppStringsScope(
            language: language,
            onLanguageChanged: (_) {},
            child: RepaintBoundary(
                key: const Key('subscription-journey'),
                child: MaterialApp(
                  theme: NetPilotTheme.data(),
                  builder: (context, child) => MediaQuery(
                      data: MediaQuery.of(context).copyWith(
                          textScaler: TextScaler.linear(scale),
                          disableAnimations: true),
                      child: child!),
                  home: nested
                      ? Scaffold(
                          body: Builder(
                              builder: (context) => TextButton(
                                  onPressed: () => Navigator.of(context).push<
                                          void>(
                                      MaterialPageRoute(builder: (_) => page)),
                                  child: const Text('Open page'))))
                      : page,
                )))));
    await _frame(tester);
  }

  Future<void> showIdentity(WidgetTester tester) async {
    final scroll = find
        .descendant(
            of: find.byKey(const Key('profile-maintenance-scroll')),
            matching: find.byType(Scrollable))
        .first;
    tester.state<ScrollableState>(scroll).position.jumpTo(0);
    await _frame(tester);
  }

  Future<void> reveal(WidgetTester tester, Finder target) async {
    final scroll = find
        .descendant(
            of: find.byKey(const Key('profile-maintenance-scroll')),
            matching: find.byType(Scrollable))
        .first;
    if (target.evaluate().isEmpty) {
      await tester.scrollUntilVisible(target, 180, scrollable: scroll);
    } else {
      await tester.ensureVisible(target);
    }
    await _frame(tester);
  }

  Future<void> openTask(WidgetTester tester, String section) async {
    final tab = find.byKey(ValueKey('profile-maintenance-tab-$section'));
    final scroll = find
        .descendant(
            of: find.byKey(const Key('profile-maintenance-scroll')),
            matching: find.byType(Scrollable))
        .first;
    tester.state<ScrollableState>(scroll).position.jumpTo(0);
    await _frame(tester);
    if (tab.evaluate().isEmpty) {
      await tester.scrollUntilVisible(tab, 180, scrollable: scroll);
    } else {
      await tester.ensureVisible(tab);
    }
    await _frame(tester);
    await tester.tap(tab);
    await _frame(tester);
  }

  Future<void> openBackupPreview(WidgetTester tester) async {
    await openTask(tester, 'backups');
    await tester.ensureVisible(find.text('Restore backup'));
    await _frame(tester);
    await tester.tap(find.text('Restore backup'));
    await _frame(tester);
    await tester.tap(find.text('Create a new configuration'));
    await _frame(tester);
  }

  Future<void> openBackupExport(WidgetTester tester) async {
    await openTask(tester, 'backups');
    await reveal(tester, find.text('Export backup'));
    await tester.tap(find.text('Export backup'));
    await _frame(tester);
    await tester.tap(find.text('Choose location'));
    await _frame(tester);
  }
}

class _MaintenanceHost extends MockNetPilotControlV1Client {
  _MaintenanceHost(this.dailyUse)
      : super(hostBinding: testControlV1HostBinding());
  @override
  final DailyUseClientPort dailyUse;
}

class _YamlExportHost extends _MaintenanceHost {
  _YamlExportHost(super.dailyUse);
  final exports = <(String, String)>[];
  var contentReads = 0;
  var outcome = 'saved';

  @override
  Future<ProfileContentView> getProfileContent(String profileId,
      {required String expectedContentSha256}) {
    contentReads++;
    return super.getProfileContent(profileId,
        expectedContentSha256: expectedContentSha256);
  }

  @override
  Future<ExportDiagnosticsResultView> exportDiagnostics(String text,
      {required String fileName}) async {
    exports.add((fileName, text));
    if (outcome == 'error') throw StateError('Save unavailable');
    return ExportDiagnosticsResultView(
        exported: outcome == 'saved',
        fileName: fileName,
        uri: outcome == 'saved' ? 'content://test/save' : '');
  }
}

class _BackgroundCheckClient extends _Client
    implements ProfileSubscriptionCheckClientPort {
  final changes = <bool>[];
  int reads = 0;
  Future<void>? saveGate;
  bool loseWriteReply = false;
  bool failReads = false;
  bool enabled = false;
  String source = 'sha256:${'b' * 64}';
  String expectedProfileId = 'profile-a';
  String? urlHash;
  String? configurationRevision;

  @override
  Future<ProfileLifecycleView> profileLifecycle(String id) async {
    final lifecycle = await super.profileLifecycle(id);
    final subscription = lifecycle.subscription!;
    return ProfileLifecycleView(
      profileId: lifecycle.profileId,
      configurationRevision:
          configurationRevision ?? lifecycle.configurationRevision,
      repairStateRevision: lifecycle.repairStateRevision,
      revisions: lifecycle.revisions,
      subscription: ProfileSubscriptionView(
        url: subscription.url,
        displayUrl: subscription.displayUrl,
        urlSha256: urlHash ?? subscription.urlSha256,
        lastAppliedAt: subscription.lastAppliedAt,
        sourceId: source,
      ),
    );
  }

  @override
  Future<ProfileSubscriptionCheckSettingsView?> subscriptionCheckSettings(
      String profileId, String urlSha256, String sourceId,
      {bool? enabled}) async {
    expect(profileId, expectedProfileId);
    expect(urlSha256, urlHash ?? 'url-$expectedProfileId');
    expect(sourceId, source);
    if (enabled != null) {
      changes.add(enabled);
      await saveGate;
      this.enabled = enabled;
      if (loseWriteReply) throw StateError('write reply lost');
    } else {
      reads++;
      if (failReads) throw StateError('settings read failed');
    }
    return ProfileSubscriptionCheckSettingsView(
      profileId: profileId,
      urlSha256: urlSha256,
      sourceId: sourceId,
      enabled: this.enabled,
      lastCheckedUnixMs: this.enabled ? 1800000000000 : 0,
      status: this.enabled
          ? SubscriptionCheckStatusView.updateAvailable
          : SubscriptionCheckStatusView.notChecked,
    );
  }
}

class _Client implements DailyUseClientPort, SubscriptionQuotaClientPort {
  int quotaClears = 0;
  @override
  Future<void> clearQuota(String profile, String source) async {
    quotaClears++;
    quota = null;
  }

  int restoredInputCount = 0;
  @override
  Future<AppVpnScopeView> appVpnScope(String profileId) async =>
      AppVpnScopeView(
          mode: 'all',
          packages: const [],
          configurationRevision: 'revision-$profileId');
  @override
  Future<List<InstalledAppView>> installedApps() async => const [];

  final applies = <(ProfileUpdateView, NetPilotMutationHandle?)>[];
  final previews = <ProfileUpdateView>[];
  final backups = <(String, String)>[];
  final subscriptions = <(String, String, String, NetPilotMutationHandle?)>[];
  bool pendingSubscriptionOnce = false;
  @override
  Future<RuntimeMutationCommit> updateSubscription(
      String profileId, String configurationRevision, String url,
      {bool trustedLanHttps = false,
      NetPilotMutationHandle? resumeHandle}) async {
    subscriptions.add((profileId, configurationRevision, url, resumeHandle));
    if (pendingSubscriptionOnce) {
      pendingSubscriptionOnce = false;
      throw NetPilotMutationPendingException(
          handle: _subscriptionHandle, message: 'pending');
    }
    return RuntimeMutationCommit(
        profileId: profileId,
        handle: _subscriptionHandle,
        stateVersion: CoreStateVersionView(
            lineage: 's1:11111111111111111111111111111111', generation: 3));
  }

  Future<RuntimeMutationCommit> Function()? applyCommit;
  Future<Uint8List>? backupContent;
  Future<ProfileContentLeaseView>? subscriptionContent;
  final downloads = <(String, String)>[];
  final downloadLanConsent = <bool>[];
  bool pendingOnce = false;
  bool failLifecycle = false;
  Object? resumeError;
  Object? previewError;
  ProfileView? previewProfile;
  Future<ProfileUpdatePreviewView>? previewResult;
  List<String> previewWarnings = const [];
  List<ProfileRevisionView> revisions = const [];
  ProfileUpdateSettingsSummaryView? currentSettings;
  ProfileUpdateSettingsSummaryView? candidateSettings;
  SubscriptionQuotaView? quota;
  String? subscriptionUrl;
  bool overlayRulesChanged = false;
  bool appScopeSelectionChanged = false;
  int previewRuleCount = 1;
  @override
  Future<ProfileLifecycleView> profileLifecycle(String id) async {
    if (failLifecycle) throw StateError('not available');
    return ProfileLifecycleView(
        repairStateRevision: 'sha256:${'e' * 64}',
        profileId: id,
        configurationRevision: 'revision-$id',
        revisions: revisions,
        subscription: ProfileSubscriptionView(
            url: subscriptionUrl ?? 'https://example.com/$id',
            displayUrl: 'example.com',
            urlSha256: 'url-$id',
            sourceId: quota == null ? '' : 'source-$id',
            quota: quota,
            lastAppliedAt: 0));
  }

  @override
  Future<ProfileUpdatePreviewView> previewProfileUpdate(
      ProfileUpdateView update) async {
    previews.add(update);
    if (previewError case final error?) throw error;
    if (previewResult != null) return await previewResult!;
    return ProfileUpdatePreviewView(
        repairStateRevision: update.repairStateRevision,
        restoredRepairInputCount: restoredInputCount,
        profile: previewProfile ??
            _profile(
                'preview-id',
                update.newSubscriptionUrl.isNotEmpty
                    ? update.sourceName
                    : 'restored.yaml'),
        configurationRevision: update.configurationRevision,
        preservesUserConfiguration: update.kind == ProfileUpdateKindView.yaml &&
            update.profileId != null,
        restoredRuleCount: previewRuleCount,
        currentSettings: update.profileId == null ? null : currentSettings,
        candidateSettings: candidateSettings,
        overlayRulesChanged: overlayRulesChanged,
        appScopeSelectionChanged: appScopeSelectionChanged,
        warnings: previewWarnings);
  }

  @override
  Future<RuntimeMutationCommit> applyProfileUpdate(ProfileUpdateView update,
      {NetPilotMutationHandle? resumeHandle}) async {
    applies.add((update, resumeHandle));
    if (resumeHandle == null && pendingOnce) {
      pendingOnce = false;
      throw NetPilotMutationPendingException(
          handle: _handle, message: 'pending');
    }
    if (resumeHandle != null && resumeError != null) throw resumeError!;
    if (applyCommit != null) return applyCommit!();
    return RuntimeMutationCommit(
        profileId: 'profile-b',
        handle: _handle,
        stateVersion: CoreStateVersionView(
            lineage: 's1:11111111111111111111111111111111', generation: 3));
  }

  @override
  Future<ProfileContentLeaseView> fetchSubscription(
      String url, String urlSha256,
      {bool trustedLanHttps = false}) async {
    downloads.add((url, urlSha256));
    downloadLanConsent.add(trustedLanHttps);
    return await (subscriptionContent ?? Future.value(_lease));
  }

  @override
  Future<Uint8List> profileBackup(
      String profileId, String configurationRevision,
      {String revisionId = ''}) async {
    backups.add((profileId, configurationRevision));
    return await (backupContent ??
        Future.value(Uint8List.fromList(utf8.encode('{"backup":true}'))));
  }

  @override
  dynamic noSuchMethod(Invocation invocation) =>
      throw UnimplementedError(invocation.memberName.toString());
}

ProfileView _profile(String id, String name,
        {String sha = '',
        List<NodeView> nodes = const [],
        List<String> warnings = const []}) =>
    ProfileView(
      id: id,
      sourceName: name,
      configHash: 'hash-$id',
      contentSha256: sha,
      engine: 'mihomo',
      nodes: nodes,
      proxyGroups: const [],
      rules: const [],
      warnings: warnings,
    );

ProfileView _metadataProfile({bool after = false}) => ProfileView(
      id: 'profile-a',
      sourceName: 'Travel.yaml',
      configHash: after ? 'new-config' : 'old-config',
      contentSha256: after ? 'new-content' : 'old-content',
      engine: 'mihomo',
      nodes: [
        NodeView(
            displayName: 'Travel',
            type: 'ss',
            endpointHash:
                after ? 'private-endpoint-new' : 'private-endpoint-old'),
      ],
      proxyGroups: [
        ProxyGroupView(name: 'AUTO', type: after ? 'url-test' : 'select')
      ],
      rules: [
        RouteRuleView(
            raw: after ? 'raw-secret-new' : 'raw-secret-old',
            kind: 'DOMAIN',
            target: 'example.com',
            policy: after ? 'DIRECT' : 'AUTO')
      ],
      warnings: const [],
    );
const _lease = ProfileContentLeaseView(
    opaqueToken: 'lease:test',
    descriptor: ProfileContentDescriptorView(
        contentSizeBytes: 10,
        contentSha256:
            'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'),
    createdUnixMs: 1,
    expiresUnixMs: 100000);
final _handle = NetPilotMutationHandle(common.MutationRef(
    logicalId: 'm1:1000:2000:11111111111111111111111111111111',
    operation: common.Operation.OPERATION_APPLY_PROFILE_UPDATE,
    payloadFingerprint:
        'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
    createdUnixMs: Int64(1000),
    expiresUnixMs: Int64(2000)));

Future<void> _frame(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));
}

Future<void> _captureSubscription(WidgetTester tester, String name) async {
  final directory = Platform.environment['NETPILOT_SUBSCRIPTION_REVIEW_DIR'];
  if (directory == null) return;
  await tester.pump(const Duration(milliseconds: 300));
  final boundary = tester.renderObject<RenderRepaintBoundary>(
      find.byKey(const Key('subscription-journey')));
  await tester.runAsync(() async {
    final image = await boundary.toImage(pixelRatio: 2);
    final data = await image.toByteData(format: ui.ImageByteFormat.png);
    await Directory(directory).create(recursive: true);
    await File('$directory/$name.png').writeAsBytes(data!.buffer.asUint8List());
    image.dispose();
  });
}

Future<HomeController> _runningController() async {
  MockBridge.reset();
  final bridge = testNetPilotBridge();
  final saved =
      await bridge.saveProfile(sampleConfig, sourceName: 'running-owner.yaml');
  MockBridge.startTunnelSnapshot(saved.profileId);
  final controller = HomeController(bridge: bridge);
  await controller.start();
  return controller;
}

final _subscriptionHandle = NetPilotMutationHandle(common.MutationRef(
    logicalId: 'm1:1000:2000:22222222222222222222222222222222',
    operation: common.Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
    payloadFingerprint:
        'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
    createdUnixMs: Int64(1000),
    expiresUnixMs: Int64(2000)));

const _historyRevision = ProfileRevisionView(
  id: 'stored-history',
  sourceName: 'owned-history.yaml',
  contentSha256: 'same-yaml',
  savedAt: 1000,
  nodeCount: 1,
  ruleCount: 0,
);

ProfileUpdateSettingsSummaryView _reviewSettings({
  String preset = 'smart-balanced-v1',
  bool custom = false,
  int overlays = 0,
  String mode = 'all',
  int packages = 0,
  int timeout = 5000,
  String expected = 'auto',
  String hash = 'policy-identity',
  bool? dynamicRules = true,
  RoutingPolicyCompatibilityView compatibility =
      RoutingPolicyCompatibilityView.applicable,
  RoutingPolicyMigrationStateView migration =
      RoutingPolicyMigrationStateView.adopted,
}) =>
    ProfileUpdateSettingsSummaryView(
      routingPolicy: RoutingPolicyBundleView(
        profileId: 'profile-a',
        mode: custom
            ? RoutingPolicyModeView.custom
            : RoutingPolicyModeView.builtIn,
        builtIn: custom ? null : BuiltInPolicyRefView(id: preset, version: 2),
        runtimePolicy: RuntimePolicyView(
          enabled: true,
          candidatePaths: [
            PathRefView(type: 'proxy', name: 'private-route-name')
          ],
          strategy: preset == 'low-latency-v1' ? 'latency_first' : 'balanced',
          logLevel: 'info',
          cacheTtlSeconds: 604800,
          suspectThreshold: 2,
          probeTimeoutMs: timeout,
          probeExpected: expected,
          bandwidthBytes: 524288,
        ),
        dynamicRulesEnabled: dynamicRules,
        policySha256: hash,
        resolvedProfileContentSha256: 'same-yaml',
        compatibility: compatibility,
        migrationState: migration,
        issues: const [],
      ),
      overlayRuleCount: overlays,
      appScopeMode: mode,
      appScopePackageCount: packages,
    );
