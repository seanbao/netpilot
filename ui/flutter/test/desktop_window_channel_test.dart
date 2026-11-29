import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/android_launch_handoff.dart';
import 'package:netpilot/bridge/control_v1_profile_file_adapter.dart';
import 'package:netpilot/bridge/control_v1_transport.dart';
import 'package:netpilot/bridge/desktop_daemon_supervisor.dart';
import 'package:netpilot/platform/desktop/desktop_document_save.dart';
import 'package:netpilot/platform/desktop/desktop_file_dialog.dart';
import 'package:netpilot/platform/desktop/desktop_window_channel.dart';

void main() {
  test('packaged Linux TUN launcher requires a marker for the real UID', () {
    const launcher = '/opt/netpilot/netpilot-tun-launch';
    const marker = '/var/lib/netpilot/tun-authorized-uids/1234';
    String select(String status, Set<String> files) =>
        packagedLinuxLaunchPath(() => status, files.contains);
    const status = 'Name: netpilot\nUid:\t1234\t2222\t2222\t2222\n';
    expect(select(status, {launcher, marker}), launcher);
    expect(
        select(
            status, {launcher, '/var/lib/netpilot/tun-authorized-uids/2222'}),
        packagedLinuxDaemon);
    expect(select(status, {marker}), packagedLinuxDaemon);
    expect(select('Uid: 0 1234 1234 1234', {launcher, marker}),
        packagedLinuxDaemon);
    expect(select('Uid: bad', {launcher, marker}), packagedLinuxDaemon);
    expect(verifiedLinuxDaemonPath(launcher, packagedLinuxDaemon),
        packagedLinuxDaemon);
    expect(verifiedLinuxDaemonPath(launcher, '/tmp/netpilot-desktopd'), isNull);
    expect(verifiedLinuxDaemonPath(launcher, '$packagedLinuxDaemon (deleted)'),
        isNull);
  });

  TestWidgetsFlutterBinding.ensureInitialized();

  test(
      'Windows elevated and privileged TUN launches exclude every ordinary daemon lookup',
      () {
    const adjacent = r'C:\Program Files\NetPilot\netpilot-desktopd.exe';
    for (final elevated in [true, false]) {
      for (final tun in [true, false]) {
        for (final trusted in [true, false]) {
          for (final fallback in [
            'NETPILOT_DESKTOPD_BIN',
            'checkout',
            'explicit executable',
            'portable sibling'
          ]) {
            var lookups = 0;
            String select() => selectWindowsDaemon((
                  isElevated: elevated,
                  isTrustedInstallPath: trusted,
                  daemonPath: trusted ? adjacent : ''
                ), privilegedTun: tun, ordinaryLookup: () {
                  lookups++;
                  return fallback;
                });
            if (elevated || tun) {
              if (trusted) {
                expect(select(), adjacent);
              } else {
                expect(select, throwsA(isA<DesktopProtectedInstallRequired>()));
              }
              expect(lookups, 0);
            } else {
              expect(select(), fallback);
              expect(lookups, 1);
            }
          }
        }
      }
    }
  });

  test(
      'UAC cancellation or failure leaves the daemon and proxy untouched; approval requires a ready child',
      () async {
    const wire = MethodChannel('test/uac-order');
    final messenger =
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    final order = <String>[];
    bool? approved = false;
    var commitWorks = true;
    String? owner = 'active-session';
    messenger.setMockMethodCallHandler(wire, (call) async {
      order.add(call.method);
      if (call.method == 'finishElevation' &&
          call.arguments == true &&
          !commitWorks) {
        throw PlatformException(code: 'child_exited');
      }
      if (call.method != 'relaunchElevated') return null;
      expect(call.arguments, owner != null);
      if (approved == null) throw PlatformException(code: 'relaunch_failed');
      return approved;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(wire, null));
    final window = DesktopWindowChannel(
        transport: const DesktopWindowTransport(name: 'test/uac-order'),
        elevationOwner: () => owner,
        prepareElevation: (observed, step) async {
          expect(observed, owner);
          order.add(step.name);
        },
        beforeQuit: () async => order.add('stop daemon'));
    window.listen((_) async {}, confirmExit: () async {
      order.add('draft');
      return true;
    });
    addTearDown(window.dispose);
    final prompt = window.relaunchElevated();
    expect(window.relaunchElevated(), same(prompt));
    expect(await prompt, false);
    expect(order, ['draft', 'relaunchElevated']);
    order.clear();
    approved = null;
    await expectLater(
        window.relaunchElevated(), throwsA(isA<PlatformException>()));
    expect(order, ['draft', 'relaunchElevated']);
    order.clear();
    approved = true;
    commitWorks = false;
    await expectLater(
        window.relaunchElevated(), throwsA(isA<PlatformException>()));
    expect(order, [
      'draft',
      'relaunchElevated',
      'prepare',
      'finishElevation',
      'finishElevation',
      'cancel'
    ]);
    order.clear();
    commitWorks = true;
    expect(await window.relaunchElevated(), true);
    expect(order, [
      'draft',
      'relaunchElevated',
      'prepare',
      'finishElevation',
      'stop daemon',
      'quitApplication'
    ]);
    owner = null;
    final idle = DesktopWindowChannel(
        elevationOwner: () => null,
        prepareElevation: (_, __) async =>
            fail('cancelled consent touched the daemon'),
        transport: const DesktopWindowTransport(name: 'test/uac-order'));
    idle.listen((_) async {}, confirmExit: () async => true);
    addTearDown(idle.dispose);
    approved = false;
    expect(await idle.relaunchElevated(), false);
  });

  test('native file dialogs distinguish selection, cancellation and fallback',
      () async {
    const wire = MethodChannel('netpilot/desktop-window');
    const transport = DesktopWindowTransport(name: 'netpilot/desktop-window');
    final messenger =
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    addTearDown(() => messenger.setMockMethodCallHandler(wire, null));
    const path = r'C:\NetPilot\清单.yaml';
    final calls = <MethodCall>[];
    messenger.setMockMethodCallHandler(wire, (call) async {
      calls.add(call);
      return call.method == 'pickFile' ? path : '';
    });
    expect(
        await transport.chooseFile(null), (path: path, allowOverwrite: false));
    expect(await transport.chooseFile(path), (path: '', allowOverwrite: false));
    expect(calls.map((call) => (call.method, call.arguments)),
        [('pickFile', null), ('saveFile', path)]);
    messenger.setMockMethodCallHandler(wire, (_) async => null);
    expect(await transport.chooseFile(null), (path: '', allowOverwrite: false));
    messenger.setMockMethodCallHandler(wire, (_) async => path);
    expect(
        await transport.chooseFile(path), (path: path, allowOverwrite: false));
    for (final replace in [false, true]) {
      messenger.setMockMethodCallHandler(
          wire, (_) async => {'path': path, 'allowOverwrite': replace});
      expect(await transport.chooseFile(path),
          (path: path, allowOverwrite: replace));
    }
    messenger.setMockMethodCallHandler(
        wire, (_) async => {'path': path, 'allowOverwrite': 'yes'});
    expect(await transport.chooseFile(path), isNull);
    messenger.setMockMethodCallHandler(
        wire, (_) async => throw PlatformException(code: 'dialog_unavailable'));
    expect(await transport.chooseFile(null), isNull);
    messenger.setMockMethodCallHandler(wire, null);
    expect(await transport.chooseFile(path), isNull);
  });

  for (final replaceCopy in [false, true]) {
    testWidgets(
        'portal retry saves through the fresh grant (replace=$replaceCopy)',
        (tester) async {
      final dir = Directory.systemTemp.createTempSync('netpilot-grants-');
      addTearDown(() => dir.deleteSync(recursive: true));
      final doc = Directory('${dir.path}/doc')..createSync();
      final source = Directory('${dir.path}/source')..createSync();
      final original = File('${source.path}/report.yaml')
        ..writeAsStringSync('old');
      // Opening a symlink as an O_NOFOLLOW grant directory fails even as root.
      final denied = Link('${doc.path}/old')..createSync(source.path);
      final fresh = Directory('${doc.path}/fresh')..createSync();
      final copy = File('${fresh.path}/report-copy.yaml');
      if (replaceCopy) copy.writeAsStringSync('replace this copy');
      final calls = <MethodCall>[];
      const channel = MethodChannel('netpilot/desktop-window');
      final messenger =
          TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
      messenger.setMockMethodCallHandler(channel, (call) async {
        calls.add(call);
        return calls.length == 1
            ? {'path': '${denied.path}/report.yaml', 'allowOverwrite': true}
            : {'path': copy.path, 'allowOverwrite': replaceCopy};
      });
      addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
      final key = GlobalKey<NavigatorState>();
      await tester.pumpWidget(AppStringsScope(
          language: AppLanguage.en,
          onLanguageChanged: (_) {},
          child: MaterialApp(navigatorKey: key, home: const SizedBox())));
      final writes = <(String, bool, bool)>[];
      final dialogs = DesktopFileDialogs(key, writeDocument: (file, text,
          {required pickedForSave, required allowOverwrite}) async {
        writes.add((file.path, pickedForSave, allowOverwrite));
        stageAndPublishDesktopDocument(file.path, text,
            pickedForSave: pickedForSave,
            allowOverwrite: allowOverwrite,
            runtimeDirectory: dir.path);
        return file;
      });
      final result = dialogs.save('report.yaml', 'new report');
      await tester.pumpAndSettle();
      expect(find.byType(TextField), findsNothing);
      expect(original.readAsStringSync(), 'old');
      await tester.tap(find.text('Save as…'));
      await tester.pumpAndSettle();
      expect((await result)?.path, copy.path);
      expect(writes, [
        ('${denied.path}/report.yaml', true, true),
        (copy.path, true, replaceCopy),
      ]);
      expect(calls.map((c) => c.method), ['saveFile', 'saveFile']);
      expect(
          calls.last.arguments,
          (calls.first.arguments as String)
              .replaceFirst(RegExp(r'report\.yaml$'), 'report-copy.yaml'));
      expect(copy.readAsStringSync(), 'new report');
      expect(original.readAsStringSync(), 'old');
    }, skip: !Platform.isLinux);
  }

  test('both install schemes preserve one HTTPS form value and a bounded name',
      () async {
    const url = 'https://example.invalid/feed?key=a+b&group=1';
    for (final scheme in ['clash', 'netpilot']) {
      final prefix =
          '$scheme://install-config/?url=${Uri.encodeQueryComponent(url)}';
      final handoff = await parseDesktopLaunchHandoff('$prefix&name=Aero+Grid')
          as AndroidSubscriptionHandoff;
      expect(handoff.url, url);
      expect(handoff.name, 'Aero Grid');
      for (final extra in [
        '&name=A&name=B',
        '&name=%00A',
        '&name=%FF',
        '&name=${'界' * 86}'
      ]) {
        expect(
            (await parseDesktopLaunchHandoff(prefix + extra)
                    as AndroidSubscriptionHandoff)
                .name,
            isNull);
      }
    }
  });

  test('malformed, unsupported and ambiguous launch arguments are dropped',
      () async {
    const prefix = 'clash://install-config?url=';
    for (final arg in [
      '',
      '/',
      '--minimized',
      'relative.yaml',
      'https://example.invalid/feed.yaml',
      'file://remote.invalid/feed.yml',
      'file:///tmp/a.yml?edit=true',
      'file:///tmp/a.yml#frag',
      'netpilot://install-config@other?url=https://example.invalid',
      'clash://install-config/x?url=https://example.invalid',
      'clash://install-config?name=only',
      '$prefix%GG',
      '$prefix%FF',
      'clash://install-config?url=https://one.invalid&url=https://two.invalid',
      '${prefix}https://example.invalid#fragment',
      '${prefix}https://example.invalid&extra=${'a' * 16384}',
      for (final url in [
        'http://example.invalid',
        'file:///tmp/a.yaml',
        'https:///no-host',
        'https://host..invalid',
        'https://user@host.invalid',
        'https://@host.invalid',
        'https://host.invalid:0/a',
        'https://host.invalid:65536',
        'https://host.invalid:/a',
        'https://host.invalid/f#frag',
        'https://host.invalid/\n',
        'https://host.invalid/%GH',
        'https://host.invalid/${'a' * 4096}',
      ])
        prefix + Uri.encodeQueryComponent(url),
    ]) {
      expect(await parseDesktopLaunchHandoff(arg), isNull);
    }
  });

  testWidgets(
      'picker and open-file handoff stage identical BOM bytes and SHA-256',
      (tester) async {
    final navigator = GlobalKey<NavigatorState>();
    await tester.pumpWidget(AppStringsScope(
        language: AppLanguage.en,
        onLanguageChanged: (_) {},
        child: MaterialApp(navigatorKey: navigator, home: const SizedBox())));
    await tester.runAsync(() async {
      final dir = await Directory.systemTemp.createTemp('netpilot-bom-');
      try {
        final file = File.fromUri(dir.uri.resolve('bom.yaml'));
        final bytes = utf8.encode('\ufeffproxies: []\r\n# 中文\n');
        await file.writeAsBytes(bytes);
        final picked = await DesktopFileDialogs(navigator,
            choosePath: (_) async =>
                (path: file.path, allowOverwrite: false)).pick();
        final opened =
            await parseDesktopLaunchHandoff(file.path) as AndroidYamlHandoff;
        for (final text in [picked!.content, opened.content]) {
          final staged = utf8.encode(text);
          expect(staged, bytes);
          expect(sha256.convert(staged), sha256.convert(bytes));
        }
      } finally {
        await dir.delete(recursive: true);
      }
    });
  });

  test('local YAML uses a regular file, strict UTF-8 and the Core byte limit',
      () async {
    final dir = await Directory.systemTemp.createTemp('np-handoff-');
    addTearDown(() => dir.delete(recursive: true));
    File file(String name) =>
        File.fromUri(dir.uri.resolve(Uri.encodeComponent(name)));
    final yaml = file('清单 1.YML');
    const text = '\ufeffproxies: []\r\n# 中文\n';
    await yaml.writeAsString(text);
    for (final arg in [
      yaml.path,
      yaml.uri.toString(),
      yaml.uri.replace(host: 'localhost').toString()
    ]) {
      final handoff =
          await parseDesktopLaunchHandoff(arg) as AndroidYamlHandoff;
      expect(handoff.name, '清单 1.YML');
      expect(handoff.content, text);
    }
    if (!Platform.isWindows) {
      final link = await Link(file('link.yml').path).create(yaml.path);
      final parent = await Link(file('parent').path).create(dir.path);
      final device = await Link(file('device.yaml').path).create('/dev/null');
      final fifo = file('pipe.yml');
      expect((await Process.run('mkfifo', [fifo.path])).exitCode, 0);
      for (final path in [
        link.path,
        '${parent.path}/清单 1.YML',
        device.path,
        fifo.path
      ]) {
        expect(await parseDesktopLaunchHandoff(path), isNull);
      }
    }
    for (final name in [
      '.yaml',
      'missing.yaml',
      'bad:name.yaml',
      'other.txt'
    ]) {
      expect(await parseDesktopLaunchHandoff(file(name).path), isNull);
    }
    await Directory(file('directory.yml').path).create();
    expect(await parseDesktopLaunchHandoff(file('directory.yml').path), isNull);
    for (final bytes in [
      <int>[],
      [0xff],
      utf8.encode('\ufeff \n'),
      [65, 0],
      utf8.encode('x\uffff')
    ]) {
      await yaml.writeAsBytes(bytes);
      expect(await parseDesktopLaunchHandoff(yaml.path), isNull);
    }
    await yaml.writeAsString('a' * controlV1ProfileContentMaxBytes);
    expect(
        (await parseDesktopLaunchHandoff(yaml.path) as AndroidYamlHandoff)
            .content
            .length,
        controlV1ProfileContentMaxBytes);
    await yaml.writeAsString('x', mode: FileMode.append);
    expect(await parseDesktopLaunchHandoff(yaml.path), isNull);
  }, skip: !(Platform.isLinux || Platform.isWindows));

  test(
      'flat channel contract, buffered cold delivery and ordered, idempotent quit',
      () async {
    const wire = MethodChannel('test/desktop-window');
    final messenger =
        TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    final calls = <MethodCall>[];
    final order = <String>[];
    final release = Completer<void>();
    var wakes = 0;
    messenger.setMockMethodCallHandler(wire, (call) async {
      calls.add(call);
      order.add(call.method);
      return null;
    });
    addTearDown(() => messenger.setMockMethodCallHandler(wire, null));
    final window = DesktopWindowChannel(
        transport: const DesktopWindowTransport(name: 'test/desktop-window'),
        onPowerResume: () async => wakes++,
        beforeQuit: () async {
          order.add('dispose');
          await release.future;
        });
    addTearDown(window.dispose);
    final actions = <String>[];
    window.listen((action) async => actions.add(action));
    Future<void> send(String method, Object? args) =>
        messenger.handlePlatformMessage(wire.name,
            wire.codec.encodeMethodCall(MethodCall(method, args)), null);
    await send('powerResume', null);
    expect(wakes, 1);
    await send('launchHandoff',
        ['clash://install-config?url=https://cold.invalid', 'invalid']);
    final delivered = window.launchHandoffs.take(2).toList();
    await send('launchHandoff', ['discard', 1]);
    await send('launchHandoff',
        ['netpilot://install-config?url=https://warm.invalid']);
    expect(
        (await delivered).map((d) =>
            (d.handoffId, (d.handoff as AndroidSubscriptionHandoff).url)),
        [(1, 'https://cold.invalid'), (2, 'https://warm.invalid')]);
    for (final action in [
      'toggle_connection',
      'unknown',
      'toggle_system_proxy',
      'quit'
    ]) {
      await send('trayAction', action);
    }
    expect(actions, ['toggle_connection', 'toggle_system_proxy', 'quit']);
    await window.updateTrayState((
      statusLabel: 'status',
      tooltip: 'tip',
      showLabel: 'show',
      toggleConnectionLabel: 'toggle',
      toggleConnectionEnabled: true,
      systemProxyLabel: 'proxy',
      systemProxyChecked: false,
      systemProxyEnabled: true,
      quitLabel: 'quit',
      closeToTrayEnabled: true
    ));
    expect(calls.single.arguments, {
      'statusLabel': 'status',
      'tooltip': 'tip',
      'showLabel': 'show',
      'toggleConnectionLabel': 'toggle',
      'toggleConnectionEnabled': true,
      'systemProxyLabel': 'proxy',
      'systemProxyChecked': false,
      'systemProxyEnabled': true,
      'quitLabel': 'quit',
      'closeToTrayEnabled': true,
    });
    final quitting = window.quitApplication();
    expect(window.quitApplication(), same(quitting));
    expect(order, ['updateTrayState', 'dispose']);
    release.complete();
    await quitting;
    expect(order, ['updateTrayState', 'dispose', 'quitApplication']);
  });
}
