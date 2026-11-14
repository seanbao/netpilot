import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_scope/app_launcher_icon.dart';
import 'package:netpilot/bridge/control_v1_transport.dart';

void main() {
  setUp(AppLauncherIcon.clearCache);
  tearDown(AppLauncherIcon.clearCache);
  const channel =
      BasicMessageChannel<Object?>('test/icon-cache', StandardMessageCodec());
  const inspections = NetPilotAndroidInspections(channel: channel);
  final png = base64Decode(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGNgYGBgAAAABQABpfZFQAAAAABJRU5ErkJggg==');

  testWidgets(
      'duplicate rows share a pending bridge fetch and scrolling back reuses it',
      (tester) async {
    final messenger = tester.binding.defaultBinaryMessenger;
    final first = Completer<Object?>();
    final calls = <Object?>[];
    messenger.setMockDecodedMessageHandler(channel, (message) async {
      calls.add(message);
      return (message as List)[1] == 'org.app.x0' ? await first.future : png;
    });
    addTearDown(() => messenger.setMockDecodedMessageHandler(channel, null));
    final scroll = ScrollController();
    addTearDown(scroll.dispose);
    await tester.pumpWidget(MaterialApp(
        home: ListView.builder(
      controller: scroll,
      itemCount: 40,
      itemExtent: 100,
      itemBuilder: (_, index) => Row(children: [
        for (var copy = 0; copy < 2; copy++)
          AppLauncherIcon(
              packageName: 'org.app.x$index',
              uid: 1000 + index,
              load: inspections.loadInstalledAppIcon),
      ]),
    )));
    final firstCalls = calls.where((call) => (call as List)[1] == 'org.app.x0');
    expect(firstCalls, [
      ['installedAppIcon', 'org.app.x0', 1000]
    ]);
    first.complete(png);
    await tester.pumpAndSettle();
    scroll.jumpTo(2000);
    await tester.pumpAndSettle();
    expect(find.byWidgetPredicate((w) => w is AppLauncherIcon && w.uid == 1000),
        findsNothing);
    scroll.jumpTo(0);
    await tester.pumpAndSettle();
    expect(firstCalls.length, 1);
  });

  testWidgets(
      '192-entry LRU respects package, UID, and invalidation during a pending load',
      (tester) async {
    final calls = <(String, int?)>[];
    final old = Completer<Uint8List?>();
    Future<Uint8List?> load(String package, {int? uid}) async {
      calls.add((package, uid));
      return calls.length == 1 ? old.future : png;
    }

    Future<void> row(int id, {int uid = 17}) async {
      await tester.pumpWidget(MaterialApp(
          home: AppLauncherIcon(
              key: ValueKey(id),
              packageName: 'org.app.x$id',
              uid: uid,
              load: load)));
      await tester.pump();
    }

    await row(0);
    AppLauncherIcon.clearCache();
    await row(0);
    old.complete(null);
    for (var i = 1; i < 192; i++) {
      await row(i);
    }
    await row(0); // Make zero the most recently used.
    await row(192);
    await row(0);
    expect(calls.where((key) => key == ('org.app.x0', 17)).length, 2);
    await row(1);
    expect(calls.where((key) => key == ('org.app.x1', 17)).length, 2);
    await row(0, uid: 18);
    expect(calls.last, ('org.app.x0', 18));
  });
}
