import 'dart:async';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/app_scope/app_launcher_icon.dart';
import 'package:netpilot/app_scope/app_vpn_scope_page.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/control_v1_transport.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';

import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/home/home_connection_controls.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'support/control_v1_test_support.dart';
import 'support/controller_owner.dart';
import 'support/product_test_fonts.dart';

class _Client implements DailyUseClientPort {
  AppVpnScopeView scope = AppVpnScopeView(
      mode: 'include',
      packages: ['org.missing.app'],
      configurationRevision: 'revision-a');
  AppVpnScopeView? submitted;
  String? profile;
  bool failUpdate = true;
  bool pendingOnce = false;
  Object? resumeError;
  Object? scopeReadError;
  Object? appListReadError;
  int inventoryReads = 0;
  Completer<void>? readGate;
  Completer<void>? scopeGate;
  List<InstalledAppView> apps = const [
    InstalledAppView(packageName: 'org.browser.app', label: 'Browser'),
  ];
  final calls = <(AppVpnScopeView, NetPilotMutationHandle?)>[];
  @override
  Future<AppVpnScopeView> appVpnScope(String profileId) async {
    if (scopeGate case final gate?) await gate.future;
    if (scopeReadError case final error?) throw error;
    return scope;
  }

  @override
  Future<List<InstalledAppView>> installedApps() async {
    inventoryReads++;
    if (readGate case final gate?) await gate.future;
    if (appListReadError case final error?) throw error;
    return apps;
  }

  @override
  Future<RuntimeMutationCommit> updateAppVpnScope(
      String profileId, AppVpnScopeView scope,
      {NetPilotMutationHandle? resumeHandle}) async {
    profile = profileId;
    submitted = scope;
    calls.add((scope, resumeHandle));
    if (pendingOnce) {
      pendingOnce = false;
      throw NetPilotMutationPendingException(
          handle: _handle, message: 'pending');
    }
    if (resumeError case final error?) throw error;
    if (failUpdate) throw StateError('configuration changed');
    this.scope = AppVpnScopeView(
        mode: scope.mode,
        packages: scope.packages,
        configurationRevision: 'revision-b');
    return RuntimeMutationCommit(
        profileId: profileId,
        handle: _handle,
        stateVersion: CoreStateVersionView(
            lineage: 's1:11111111111111111111111111111111', generation: 2));
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Widget _app(_Client client,
    {AppLanguage language = AppLanguage.en,
    double scale = 1,
    bool nested = false,
    HomeController? controller,
    AppLauncherIconLoader? loadAppIcon,
    Future<String?> Function(String)? loadAppLabel,
    Future<void> Function({required bool includeInventory})?
        clearInstalledAppCaches,
    Future<bool?> Function()? readLockdownEnabled,
    Widget Function(String revision, Widget saved)? savedActionBuilder,
    Future<void> Function(RuntimeMutationCommit)? onSaved}) {
  Widget scopePage() => AppVpnScopePage(
      client: client,
      profileId: 'profile-a',
      loadAppIcon: loadAppIcon,
      loadAppLabel: loadAppLabel,
      clearInstalledAppCaches: clearInstalledAppCaches,
      readLockdownEnabled: readLockdownEnabled,
      onSaved: onSaved,
      savedActionBuilder: savedActionBuilder,
      connectionControlsBuilder: controller == null
          ? null
          : (context, {required localOperationInProgress, required compact}) =>
              HomeConnectionControls(
                  controller: controller,
                  localOperationInProgress: localOperationInProgress,
                  compact: compact));
  return TestControllerOwner(
    controller: controller,
    child: AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        supportedLocales: const [Locale('en'), Locale('zh')],
        localizationsDelegates: GlobalMaterialLocalizations.delegates,
        builder: (context, child) => MediaQuery(
            data: MediaQuery.of(context).copyWith(
                textScaler: TextScaler.linear(scale), disableAnimations: true),
            child: child!),
        home: nested
            ? Scaffold(
                body: Builder(
                  builder: (context) => TextButton(
                    onPressed: () => Navigator.of(context).push<void>(
                        MaterialPageRoute(builder: (_) => scopePage())),
                    child: const Text('Open scope'),
                  ),
                ),
              )
            : scopePage(),
      ),
    ),
  );
}

void main() {
  testWidgets('all-app mode defers inventory until a list mode is selected',
      (tester) async {
    final client = _Client()
      ..scope = AppVpnScopeView(mode: 'all', packages: const []);
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    expect(client.inventoryReads, 0);
    final dependencyTip = find.textContaining('App says it’s offline?');
    expect(dependencyTip, findsNothing);
    for (final mode in ['include', 'all', 'exclude']) {
      final tile = find.byKey(ValueKey('app-scope-mode-$mode'));
      await _reveal(tester, tile);
      await tester.tap(tile);
      await tester.pumpAndSettle();
      expect(client.inventoryReads, 1);
      expect(dependencyTip, mode == 'all' ? findsNothing : findsOneWidget);
    }
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'Android lockdown warning follows live inspection and scope in ${language.name}',
        (tester) async {
      const channel = BasicMessageChannel<Object?>(
          'netpilot/android-inspections', StandardMessageCodec());
      final messenger = tester.binding.defaultBinaryMessenger;
      bool? enabled = true;
      messenger.setMockDecodedMessageHandler<Object?>(channel, (request) async {
        expect(request, ['vpnLockdownEnabled']);
        return enabled;
      });
      addTearDown(() => messenger.setMockDecodedMessageHandler(channel, null));
      const inspections = NetPilotAndroidInspections(channel: channel);
      final warning = find.text(language == AppLanguage.zh
          ? '系统已开启“阻止未使用 VPN 的连接”（锁定模式）：未走 VPN 的应用将被系统拦截，无法直连。'
          : 'Android "Block connections without VPN" (Lockdown) is enabled: apps outside the VPN are blocked by the system instead of using direct network.');
      await tester.pumpWidget(_app(_Client(),
          language: language,
          readLockdownEnabled: inspections.readVpnLockdownEnabled));
      await tester.pumpAndSettle();
      expect(warning, findsOneWidget); // Initial include scope.
      for (final mode in ['all', 'exclude']) {
        final tile = find.byKey(ValueKey('app-scope-mode-$mode'));
        await _reveal(tester, tile);
        await tester.tap(tile);
        await tester.pumpAndSettle();
        expect(warning, mode == 'all' ? findsNothing : findsOneWidget);
      }
      for (final next in [false, true, null]) {
        enabled = next;
        tester.binding
            .handleAppLifecycleStateChanged(AppLifecycleState.inactive);
        tester.binding
            .handleAppLifecycleStateChanged(AppLifecycleState.resumed);
        await tester.pumpAndSettle();
        expect(warning, next == true ? findsOneWidget : findsNothing);
      }
    });
  }
  for (final enabled in [true, false, null]) {
    testWidgets('scope confirmation reflects lockdown $enabled',
        (tester) async {
      await tester.pumpWidget(
          _app(_Client(), readLockdownEnabled: () async => enabled));
      await tester.pumpAndSettle();
      final tile = find.byKey(const ValueKey('app-scope-mode-exclude'));
      await _reveal(tester, tile);
      await tester.tap(tile);
      await tester.pumpAndSettle();
      const conditional =
          'Apps outside the VPN use the system network unless “Block connections without VPN” is enabled. When enabled, Android blocks their connections.';
      expect(find.text(conditional),
          enabled == null ? findsOneWidget : findsNothing);
      final save = find.byKey(const Key('app-scope-save'));
      await _reveal(tester, save);
      await tester.tap(save);
      await tester.pumpAndSettle();
      final copy = switch (enabled) {
        true =>
          'Lockdown is enabled. Android blocks connections from apps outside the VPN.',
        false => 'Apps outside the VPN use the system network.',
        null => conditional,
      };
      expect(
          find.descendant(
              of: find.byType(AlertDialog),
              matching: find.textContaining(copy)),
          findsOneWidget);
    });
  }
  for (final fast in [true, false]) {
    testWidgets(
        'application inventory $fast respects the 150ms loading threshold',
        (tester) async {
      final gate = Completer<void>();
      final client = _Client()..scopeGate = gate;
      await tester.pumpWidget(_app(client));
      final skeleton = find.byKey(const Key('experience-load-skeleton'));
      await tester.pump(const Duration(milliseconds: 149));
      expect(skeleton, findsNothing);
      if (fast) gate.complete();
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 1));
      if (fast) {
        expect(skeleton, findsNothing);
      } else {
        expect(tester.getSize(skeleton).height, 56);
        expect(tester.hasRunningAnimations, isFalse);
        expect(tester.binding.hasScheduledFrame, isFalse);
        gate.complete();
      }
      await tester.pumpAndSettle();
      expect(skeleton, findsNothing);
      expect(find.text('Browser'), findsOneWidget);
    });
  }

  testWidgets(
      'exclude mode stays vendor-neutral without hardcoded third-party presets',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(360, 800);
    addTearDown(tester.view.reset);
    final client = _Client()
      ..scope = AppVpnScopeView(
          mode: 'exclude',
          packages: const [],
          configurationRevision: 'revision-a')
      ..apps = const [
        InstalledAppView(packageName: 'org.example.alpha', label: 'Alpha'),
        InstalledAppView(packageName: 'org.example.beta', label: 'Beta'),
        InstalledAppView(packageName: 'com.other.gamma', label: 'Gamma'),
      ];
    await tester.pumpWidget(_app(client, scale: 1.3));
    await tester.pumpAndSettle();
    expect(find.byType(ActionChip), findsNothing);
    final search = find.byKey(const Key('app-scope-search'));
    await _reveal(tester, search);
    await tester.enterText(search, 'org.example');
    await tester.pumpAndSettle();
    final selectMatching = find.byKey(const Key('app-scope-select-matching'));
    await _reveal(tester, selectMatching);
    await tester.tap(selectMatching);
    await tester.pumpAndSettle();
    expect(find.text('2 selected / 3 apps'), findsOneWidget);
    expect(client.calls, isEmpty);
    expect(tester.takeException(), isNull);
  });

  testWidgets('app rows are lazy and disambiguate labels only where needed',
      (tester) async {
    final client = _Client()
      ..apps = [
        const InstalledAppView(packageName: 'com.work.mail', label: 'Mail'),
        const InstalledAppView(packageName: 'com.home.mail', label: 'Mail'),
        const InstalledAppView(
            packageName: 'com.reader.client', label: 'Books'),
        const InstalledAppView(packageName: 'com.unnamed', label: ''),
        for (var i = 0; i < 1000; i++)
          InstalledAppView(packageName: 'com.test.$i', label: 'Reader $i'),
      ];
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    final search = find.byKey(const Key('app-scope-search'));
    await _reveal(tester, search);
    await tester.enterText(search, 'Mail');
    await tester.pumpAndSettle();
    expect(
        find.descendant(
            of: find.byType(CheckboxListTile), matching: find.text('Mail')),
        findsNWidgets(2));
    expect(find.text('com.home.mail'), findsOneWidget);
    expect(find.text('com.work.mail'), findsOneWidget);
    await tester.enterText(search, 'Books');
    await tester.pumpAndSettle();
    expect(
        find.descendant(
            of: find.byType(CheckboxListTile), matching: find.text('Books')),
        findsOneWidget);
    expect(find.text('com.reader.client'), findsNothing);
    await tester.enterText(search, 'com.reader');
    await tester.pumpAndSettle();
    expect(find.text('Books'), findsOneWidget);
    expect(find.text('com.reader.client'), findsOneWidget);
    await tester.enterText(search, 'unnamed');
    await tester.pumpAndSettle();
    expect(find.text('com.unnamed'), findsOneWidget);
    await tester.enterText(search, '');
    await tester.pumpAndSettle();
    expect(find.byKey(const ValueKey('app-scope-com.test.999')), findsNothing);
    expect(find.byType(CheckboxListTile).evaluate().length, lessThan(40));
    expect(client.calls, isEmpty);
  });

  testWidgets(
      'localized name search finds an unseen launcher without resolving the inventory on open',
      (tester) async {
    final client = _Client()
      ..apps = [
        for (var i = 0; i < 96; i++)
          InstalledAppView(
              packageName: 'org.example.app$i', label: 'org.example.app$i')
      ];
    final requested = <String>{};
    await tester.pumpWidget(_app(client, loadAppLabel: (package) async {
      requested.add(package);
      return package.endsWith('94') || package.endsWith('95') ? '工具箱' : package;
    }));
    await tester.pumpAndSettle();
    expect(requested.length, lessThan(20));
    expect(requested, isNot(contains('org.example.app94')));
    final search = find.byKey(const Key('app-scope-search'));
    await _reveal(tester, search);
    await tester.enterText(search, '工具');
    await tester.pump(const Duration(milliseconds: 250));
    await tester.pumpAndSettle();
    for (final package in ['org.example.app94', 'org.example.app95']) {
      final row = find.byKey(ValueKey('app-scope-$package'));
      await _reveal(tester, row);
      expect(
          find.descendant(of: row, matching: find.text('工具箱')), findsOneWidget);
      expect(find.descendant(of: row, matching: find.text(package)),
          findsOneWidget);
    }
  });

  testWidgets(
      'scope requests icons only for rows entering the viewport, including a long scroll jump',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(393, 700);
    addTearDown(tester.view.reset);
    final apps = [
      for (var index = 0; index < 400; index++)
        InstalledAppView(packageName: 'fixture.app$index', label: 'App $index'),
    ];
    final requested = <String>{};
    await tester.pumpWidget(
        _app(_Client()..apps = apps, loadAppIcon: (package, {uid}) async {
      requested.add(package);
      return null;
    }));
    await tester.pumpAndSettle();
    final list = find.byKey(const Key('app-scope-scroll'));
    void expectVisibleRequests() {
      final viewport = tester.getRect(list);
      for (final package in requested) {
        final row = find.byKey(ValueKey('app-scope-$package'));
        expect(row, findsOneWidget, reason: package);
        expect(viewport.overlaps(tester.getRect(row)), isTrue, reason: package);
      }
    }

    expectVisibleRequests();
    requested.clear();
    final controller = tester.widget<CustomScrollView>(list).controller!;
    controller.jumpTo(controller.position.maxScrollExtent / 2);
    await tester.pumpAndSettle();
    expect(requested, isNotEmpty);
    expectVisibleRequests();
  });

  testWidgets(
      'explicit reload refreshes inventory, leaving scope trims only icons',
      (tester) async {
    final clears = <bool>[];
    final client = _Client()
      ..appListReadError = StateError('inventory unavailable');
    await tester.pumpWidget(_app(client,
        nested: true,
        clearInstalledAppCaches: ({required includeInventory}) async =>
            clears.add(includeInventory)));
    for (var opening = 0; opening < 2; opening++) {
      await tester.tap(find.text('Open scope'));
      await tester.pumpAndSettle();
      if (opening == 0) {
        expect(clears, isEmpty);
        client.appListReadError = null;
        final reload = find.text('Retry device apps');
        await _reveal(tester, reload);
        await tester.tap(reload);
        await tester.pumpAndSettle();
        expect(clears, [true]);
      }
      await tester.pageBack();
      await tester.pumpAndSettle();
    }
    expect(clears, [true, false, false]);
  });

  testWidgets(
      'App VPN search keeps the exact filter across All and clears the list filter with the field',
      (tester) async {
    final client = _Client();
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    final search = find.byKey(const Key('app-scope-search'));
    final missing = find.byKey(const ValueKey('app-scope-org.missing.app'));
    await _reveal(tester, search);
    await tester.enterText(search, ' BroW ');
    await tester.pumpAndSettle();
    FocusManager.instance.primaryFocus?.unfocus();
    for (final mode in ['all', 'include']) {
      final change = find.byKey(ValueKey('app-scope-mode-$mode'));
      await _reveal(tester, change);
      await tester.tap(change);
      await tester.pumpAndSettle();
      if (mode == 'all') expect(search, findsNothing);
    }
    await _reveal(tester, search);
    expect(tester.widget<TextField>(search).controller!.text, ' BroW ');
    expect(find.text('Browser'), findsOneWidget);
    expect(missing, findsNothing);
    await tester.enterText(search, '');
    await tester.pumpAndSettle();
    await _reveal(tester, missing);
    expect(missing, findsOneWidget);
    expect(client.calls, isEmpty);
  });

  testWidgets('selected first brings saved apps to the top of a lazy list',
      (tester) async {
    final client = _Client()
      ..scope = AppVpnScopeView(mode: 'include', packages: const ['org.app199'])
      ..apps = [
        for (var i = 0; i < 200; i++)
          InstalledAppView(packageName: 'org.app$i', label: 'App $i'),
      ];
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    final order = find.byKey(const Key('app-scope-selected-first'));
    final first = find.byKey(const Key('app-scope-org.app0'));
    final selected = find.byKey(const Key('app-scope-org.app199'));
    await _reveal(tester, order);
    expect(first, findsOneWidget);
    expect(selected, findsNothing);

    await tester.tap(order);
    await tester.pumpAndSettle();
    expect(
        tester.getTopLeft(selected).dy, lessThan(tester.getTopLeft(first).dy));
    expect(tester.widget<CheckboxListTile>(selected).value, isTrue);
    expect(find.byType(CheckboxListTile).evaluate().length, lessThan(40));

    await tester.tap(order);
    await tester.pumpAndSettle();
    expect(selected, findsNothing);
    expect(client.calls, isEmpty);
  });

  testWidgets('app kind and case-insensitive search compose and clear in place',
      (tester) async {
    final client = _Client()..apps = _classifiedApps;
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    final search = find.byKey(const Key('app-scope-search'));
    await _reveal(tester, find.text('System apps'));
    await tester.tap(find.text('System apps'));
    await tester.pumpAndSettle();
    expect(find.text('Work Settings'), findsOneWidget);
    expect(find.text('Work Browser'), findsNothing);
    expect(find.text('1 selected / 4 apps'), findsOneWidget);

    await _reveal(tester, search);
    await tester.enterText(search, ' BROW ');
    await tester.pumpAndSettle();
    expect(find.text('No matching applications.'), findsOneWidget);
    await _reveal(tester, find.text('User apps'));
    await tester.tap(find.text('User apps'));
    await tester.pumpAndSettle();
    expect(find.text('Work Browser'), findsOneWidget);
    expect(find.text('Personal Mail'), findsNothing);

    await tester.enterText(search, ' ORG.WORK.SYS ');
    await tester.pumpAndSettle();
    expect(find.text('No matching applications.'), findsOneWidget);
    await tester.tap(find.text('All apps'));
    await tester.pumpAndSettle();
    expect(find.text('Work Settings'), findsOneWidget);
    expect(find.text('org.work.sys'), findsOneWidget);
    await tester.tap(find.byKey(const Key('app-scope-clear-search')));
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller!.text, isEmpty);
    await tester.tap(find.text('System apps'));
    await tester.enterText(search, 'missing-app');
    await tester.pumpAndSettle();
    final reset = find.byKey(const Key('app-scope-reset-filters'));
    await _reveal(tester, reset);
    expect(tester.getSize(reset).height, greaterThanOrEqualTo(48));
    await tester.tap(reset);
    await tester.pumpAndSettle();
    expect(tester.widget<TextField>(search).controller!.text, isEmpty);
    expect(
        tester
            .widget<ChoiceChip>(find.widgetWithText(ChoiceChip, 'All apps'))
            .selected,
        isTrue);
    await _reveal(tester, find.byKey(const Key('app-scope-org.personal.mail')));
    expect(find.text('Personal Mail'), findsOneWidget);
    expect(client.calls, isEmpty);
  });

  for (final mode in ['include', 'exclude']) {
    testWidgets('$mode bulk actions edit only the draft and its matches',
        (tester) async {
      final client = _Client()
        ..scope =
            AppVpnScopeView(mode: mode, packages: const ['org.missing.app'])
        ..apps = _classifiedApps;
      final bulk = find.byKey(const Key('app-scope-select-matching'));
      final clear = find.byKey(const Key('app-scope-clear-selected'));
      final search = find.byKey(const Key('app-scope-search'));
      await tester.pumpWidget(_app(client));
      await tester.pumpAndSettle();
      await _reveal(tester, search);
      expect(bulk, findsNothing);
      await tester.enterText(search, 'work');
      await tester.pumpAndSettle();
      await _reveal(tester, find.text('User apps'));
      await tester.tap(find.text('User apps'));
      await tester.pumpAndSettle();
      await _reveal(tester, bulk);
      await tester.tap(bulk);
      await tester.pumpAndSettle();
      final browser = find.byKey(const Key('app-scope-org.work.browser'));
      expect(tester.widget<CheckboxListTile>(browser).value, isTrue);
      expect(find.text('2 selected / 4 apps'), findsOneWidget);
      expect(bulk, findsNothing);

      await _reveal(tester, clear);
      await tester.tap(clear);
      await tester.pumpAndSettle();
      // The saved package stays available to reselect until the draft is saved.
      expect(find.text('0 selected / 4 apps'), findsOneWidget);
      expect(tester.widget<CheckboxListTile>(browser).value, isFalse);
      expect(clear, findsNothing);
      final save =
          tester.widget<FilledButton>(find.byKey(const Key('app-scope-save')));
      expect(save.onPressed, mode == 'include' ? isNull : isNotNull);
      expect(client.calls, isEmpty);
    });
  }

  testWidgets('select matching rejects the full batch above the package cap',
      (tester) async {
    final client = _Client()
      ..scope = AppVpnScopeView(mode: 'include', packages: [
        'org.work.browser',
        for (var i = 0; i < 510; i++) 'org.saved.app$i',
      ])
      ..apps = [
        ..._classifiedApps,
        const InstalledAppView(
            packageName: 'org.work.chat', label: 'Work Chat'),
      ];
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    final search = find.byKey(const Key('app-scope-search'));
    final bulk = find.byKey(const Key('app-scope-select-matching'));
    final settings = find.byKey(const Key('app-scope-org.work.sys'));
    await _reveal(tester, search);
    await tester.enterText(search, 'work');
    await tester.pumpAndSettle();
    await _reveal(tester, bulk);
    expect(tester.widget<TextButton>(bulk).onPressed, isNull);
    expect(find.text('You can select up to 512 apps. Narrow your search.'),
        findsOneWidget);
    expect(find.text('511 selected / 514 apps'), findsOneWidget);
    expect(tester.widget<CheckboxListTile>(settings).value, isFalse);

    await _reveal(tester, search);
    await tester.enterText(search, 'chat');
    await tester.pumpAndSettle();
    await _reveal(tester, bulk);
    expect(tester.widget<TextButton>(bulk).onPressed, isNotNull);
    await tester.tap(bulk);
    await tester.pumpAndSettle();
    expect(find.text('512 selected / 514 apps'), findsOneWidget);
    await _reveal(tester, search);
    await tester.enterText(search, 'settings');
    await tester.pumpAndSettle();
    expect(tester.widget<CheckboxListTile>(settings).onChanged, isNull);
    expect(client.calls, isEmpty);
  });

  testWidgets('bulk selection follows an app-kind filter without search text',
      (tester) async {
    final client = _Client()..apps = _classifiedApps;
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    final bulk = find.byKey(const Key('app-scope-select-matching'));
    expect(bulk, findsNothing);
    await _reveal(tester, find.text('System apps'));
    await tester.tap(find.text('System apps'));
    await tester.pumpAndSettle();
    await _reveal(tester, bulk);
    await tester.tap(bulk);
    await tester.pumpAndSettle();
    expect(find.text('2 selected / 4 apps'), findsOneWidget);
    expect(bulk, findsNothing);
    expect(client.calls, isEmpty);
  });

  for (final size in [const Size(360, 640), const Size(760, 900)]) {
    for (final language in AppLanguage.values) {
      for (final scale in [1.0, 1.2, 1.3]) {
        testWidgets('app list tools fit $size at $scale in ${language.name}',
            (tester) async {
          tester.view.devicePixelRatio = 1;
          tester.view.physicalSize = size;
          addTearDown(tester.view.reset);
          final client = _Client()..apps = _classifiedApps;
          await tester
              .pumpWidget(_app(client, language: language, scale: scale));
          await tester.pumpAndSettle();
          final search = find.byKey(const Key('app-scope-search'));
          await _reveal(tester, search);
          await tester.enterText(search, 'work');
          await tester.pumpAndSettle();
          final controls = [
            find.byKey(const Key('app-scope-clear-search')),
            find.text(language == AppLanguage.zh ? '系统应用' : 'System apps'),
            find.byKey(const Key('app-scope-selected-first')),
            find.byKey(const Key('app-scope-clear-selected')),
            find.byKey(const Key('app-scope-select-matching')),
            find.byKey(const Key('app-scope-org.work.browser')),
          ];
          for (final control in controls) {
            await _reveal(tester, control);
            expect(control.hitTestable(), findsOneWidget);
          }
          for (final control in [controls.first, ...controls.skip(2)]) {
            expect(tester.getSize(control).height, greaterThanOrEqualTo(48));
          }
          expect(tester.takeException(), isNull);
        });
      }
    }
  }

  testWidgets('saved scope with failed refresh never offers another save',
      (tester) async {
    final client = _Client()..failUpdate = false;
    await tester.pumpWidget(_app(client,
        onSaved: (_) async => throw StateError('display sync failed')));
    await tester.pumpAndSettle();
    final browser = find.byKey(const ValueKey('app-scope-org.browser.app'));
    await _reveal(tester, browser);
    await tester.tap(browser);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('app-scope-save')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('app-scope-confirm')));
    await tester.pumpAndSettle();
    expect(client.calls, hasLength(1));
    final error =
        find.textContaining('Settings were saved, but refresh failed');
    final save = find.byKey(const Key('app-scope-save'));
    expect(error.hitTestable(), findsOneWidget);
    expect(
        find.descendant(
            of: find.byKey(const Key('app-scope-scroll')), matching: error),
        findsNothing);
    expect(tester.getCenter(error).dy, lessThan(tester.getTopLeft(save).dy));
    expect(find.text('Check save outcome'), findsNothing);
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('app-scope-save')))
            .onPressed,
        isNull);
    client.scopeReadError = StateError('scope read unavailable');
    await tester.tap(find.text('Reload configuration'));
    await tester.pumpAndSettle();
    expect(client.calls, hasLength(1));
    expect(find.textContaining('Settings were saved, but refresh failed'),
        findsOneWidget);
    client.scopeReadError = null;
    final reload = Completer<void>();
    client.scopeGate = reload;
    await tester.tap(find.text('Reload configuration'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 150));
    expect(find.text('Refreshing'), findsOneWidget);
    expect(find.byKey(const Key('experience-load-skeleton')), findsNothing);
    await tester.scrollUntilVisible(browser, 140,
        scrollable: find
            .descendant(
                of: find.byKey(const Key('app-scope-scroll')),
                matching: find.byType(Scrollable))
            .first);
    expect(tester.widget<CheckboxListTile>(browser).value, isTrue);
    reload.complete();
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('app-scope-error')), findsNothing);
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('app-scope-save')))
            .onPressed,
        isNull);
    expect(client.calls, hasLength(1));
    await _reveal(tester, browser);
    expect(tester.widget<CheckboxListTile>(browser).value, isTrue);
    expect(tester.takeException(), isNull);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'settled save is visible in the fixed action at 2x ${language.name}',
        (tester) async {
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.view.resetViewInsets);
      final client = _Client()
        ..failUpdate = false
        ..apps = [
          for (var i = 0; i < 48; i++)
            InstalledAppView(packageName: 'org.scope.app$i', label: 'App $i'),
        ];
      await tester.pumpWidget(_app(client, language: language, scale: 2));
      await tester.pumpAndSettle();
      final mode = find.byKey(const ValueKey('app-scope-mode-exclude'));
      await _reveal(tester, mode);
      await tester.tap(mode);
      await tester.pumpAndSettle();
      final search = find.byKey(const Key('app-scope-search'));
      await _reveal(tester, search);
      await tester.enterText(search, 'org.scope');
      tester.view.viewInsets = const FakeViewPadding(bottom: 220);
      await tester.pumpAndSettle();
      final save = find.byKey(const Key('app-scope-save'));
      await tester.tap(save);
      await tester.pumpAndSettle();
      final confirm = find.byKey(const Key('app-scope-confirm'));
      await tester.ensureVisible(confirm);
      await tester.pumpAndSettle();
      await tester.tap(confirm);
      await tester.pumpAndSettle();

      final feedback = find.bySemanticsIdentifier('netpilot.app_scope.saved');
      expect(feedback.hitTestable(), findsOneWidget);
      expect(
          find
              .text(language == AppLanguage.zh ? '应用范围已保存' : 'Scope saved')
              .hitTestable(),
          findsOneWidget);
      expect(find.descendant(of: save, matching: feedback), findsOneWidget);
      expect(tester.getRect(save).bottom, lessThanOrEqualTo(420));
      expect(tester.widget<FilledButton>(save).onPressed, isNull);
      expect(client.calls, hasLength(1));
      expect(client.scope.mode, 'exclude');
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets(
      'Core missing-target refresh cannot erase a confirmed scope commit',
      (tester) async {
    final client = _Client()..failUpdate = false;
    await tester.pumpWidget(_app(client, onSaved: (_) async {
      throw const NetPilotControlV1Exception(
          'later read no longer finds Profile',
          code: common.ErrorCode.ERROR_CODE_NOT_FOUND,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE);
    }));
    await tester.pumpAndSettle();
    final browser = find.byKey(const ValueKey('app-scope-org.browser.app'));
    await _reveal(tester, browser);
    await tester.tap(browser);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('app-scope-save')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('app-scope-confirm')));
    await tester.pumpAndSettle();
    expect(client.calls, hasLength(1));
    expect(client.scope.packages, ['org.browser.app', 'org.missing.app']);
    expect(find.textContaining('Settings were saved, but refresh failed'),
        findsOneWidget);
    expect(find.textContaining('This save was not applied'), findsNothing);
    expect(find.text('Check save outcome'), findsNothing);
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('app-scope-save')))
            .onPressed,
        isNull);
  });

  for (final language in AppLanguage.values) {
    testWidgets('unchanged application scope never submits ${language.name}',
        (tester) async {
      final client = _Client();
      await tester.pumpWidget(_app(client, language: language));
      await tester.pumpAndSettle();
      final save = find.byKey(const Key('app-scope-save'));
      void expectUnchanged() {
        expect(tester.widget<FilledButton>(save).onPressed, isNull);
        expect(client.calls, isEmpty);
        expect(find.byType(AlertDialog), findsNothing);
      }

      expectUnchanged();
      final search = find.byKey(const Key('app-scope-search'));
      await _reveal(tester, search);
      await tester.enterText(search, 'browser');
      await tester.pumpAndSettle();
      expectUnchanged();
      final browser = find.byKey(const ValueKey('app-scope-org.browser.app'));
      await _reveal(tester, browser);
      await tester.tap(browser);
      await tester.pumpAndSettle();
      expect(tester.widget<FilledButton>(save).onPressed, isNotNull);
      await tester.tap(browser);
      await tester.pumpAndSettle();
      expectUnchanged();
      await _reveal(
          tester, find.byKey(const ValueKey('app-scope-mode-exclude')));
      await tester.tap(find.byKey(const ValueKey('app-scope-mode-exclude')));
      await tester.pumpAndSettle();
      expect(tester.widget<FilledButton>(save).onPressed, isNotNull);
      await tester.tap(find.byKey(const ValueKey('app-scope-mode-include')));
      await tester.pumpAndSettle();
      expectUnchanged();
      await tester.tap(save);
      await tester.pumpAndSettle();
      expectUnchanged();
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('scope read failure offers truthful recovery', (tester) async {
    final client = _Client()..scopeReadError = StateError('scope unavailable');
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    expect(find.textContaining('could not be loaded'), findsOneWidget);
    expect(find.textContaining('Saved settings are unchanged'), findsOneWidget);
    expect(find.textContaining('Could not confirm completion'), findsNothing);
    expect(find.byKey(const Key('app-scope-save')), findsNothing);
    expect(client.calls, isEmpty);
    client.scopeReadError = null;
    client.appListReadError = null;
    await tester.tap(find.text('Reload configuration'));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('app-scope-error')), findsNothing);
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('app-scope-save')))
            .onPressed,
        isNull);
    expect(client.calls, isEmpty);
    expect(tester.takeException(), isNull);
  });

  for (final failed in [false, true]) {
    testWidgets(
        'saved packages remain editable during inventory read and after completion (failed=$failed)',
        (tester) async {
      final gate = Completer<void>();
      final client = _Client()
        ..readGate = gate
        ..failUpdate = false;
      client.scope = AppVpnScopeView(
          mode: 'exclude',
          packages: ['org.missing.app', 'org.second.app'],
          configurationRevision: 'revision-a');
      client.apps = List.generate(
          512,
          (i) => InstalledAppView(
              packageName: 'org.inventory.app$i', label: 'App $i'));
      if (failed) client.appListReadError = StateError('inventory unavailable');
      await tester.pumpWidget(_app(client));
      await tester.pumpAndSettle();
      final row = find.byKey(const ValueKey('app-scope-org.missing.app'));
      await _reveal(tester, row);
      await tester.tap(row);
      await tester.pumpAndSettle();
      expect(tester.widget<CheckboxListTile>(row).value, isFalse);
      await tester.tap(row);
      await tester.pumpAndSettle();
      expect(tester.widget<CheckboxListTile>(row).value, isTrue);
      await tester.tap(row);
      await tester.pumpAndSettle();
      gate.complete();
      await tester.pumpAndSettle();
      final status = find.textContaining(
          failed ? 'Could not refresh device apps' : 'Showing up to 512');
      await _reveal(tester, status);
      expect(status, findsOneWidget);
      final save = find.byKey(const Key('app-scope-save'));
      expect(tester.widget<FilledButton>(save).onPressed, isNotNull);
      await tester.tap(save);
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('app-scope-confirm')));
      await tester.pumpAndSettle();
      expect(client.submitted!.packages, ['org.second.app']);
      expect(client.submitted!.configurationRevision, 'revision-a');
    });
  }

  for (final language in AppLanguage.values) {
    testWidgets(
        'pending scope keeps Stop reachable and retains selection at 2x with keyboard ${language.name}',
        (tester) async {
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.view.resetViewInsets);
      MockBridge.reset();
      final bridge = testNetPilotBridge();
      final saved = await bridge.saveProfile(sampleConfig,
          sourceName: 'scope-owner.yaml');
      MockBridge.startTunnelSnapshot(saved.profileId);
      final controller = HomeController(bridge: bridge);
      await controller.start();
      final client = _Client()
        ..pendingOnce = true
        ..failUpdate = false;
      await tester.pumpWidget(
          _app(client, language: language, scale: 2, controller: controller));
      await tester.pumpAndSettle();
      final mode = find.byKey(const ValueKey('app-scope-mode-exclude'));
      await _reveal(tester, mode);
      await tester.tap(mode);
      await tester.pumpAndSettle();
      await _reveal(tester, find.byKey(const Key('app-scope-search')));
      await tester.enterText(
          find.byKey(const Key('app-scope-search')), 'missing');
      tester.view.viewInsets = const FakeViewPadding(bottom: 220);
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('app-scope-save')));
      await tester.pumpAndSettle();
      final confirm = find.byKey(const Key('app-scope-confirm'));
      await tester.ensureVisible(confirm);
      await tester.pumpAndSettle();
      await tester.tap(confirm);
      await tester.pumpAndSettle();
      expect(client.calls, hasLength(1));
      final stop =
          find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable();
      final query = find.byKey(const Key('app-scope-save')).hitTestable();
      expect(stop, findsOneWidget);
      expect(query, findsOneWidget);
      expect(tester.getRect(stop).bottom, lessThanOrEqualTo(420));
      expect(tester.getRect(query).bottom, lessThanOrEqualTo(420));
      await tester.tap(stop);
      await tester.pumpAndSettle();
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.stopping);
      MockBridge.setTunnelStatus(state: TunnelLifecycleStateView.stopped);
      await controller.syncTunnelStatus();
      await tester.pump();
      expect(controller.state.tunnelStatus.lifecycle.state,
          TunnelLifecycleStateView.stopped);
      expect(MockBridge.lastStopReason, TunnelStopReasonView.user);
      expect(client.calls, hasLength(1));
      await tester.tap(query);
      await tester.pumpAndSettle();
      expect(client.calls, hasLength(2));
      expect(client.calls.last.$1, same(client.calls.first.$1));
      expect(client.calls.last.$2, same(_handle));
      expect(client.scope.mode, 'exclude');
      expect(client.scope.packages, ['org.missing.app']);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  for (final connected in [false, true]) {
    testWidgets(
        'review requires an explicit action after the scope commit, connected=$connected',
        (tester) async {
      tester.view.physicalSize = const Size(360, 740);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final client = _Client()..failUpdate = false;
      var reviews = 0;
      await tester.pumpWidget(_app(client, language: AppLanguage.zh,
          savedActionBuilder: (revision, saved) {
        expect(revision, 'revision-b');
        return AppScopeReviewAction(
            connected: connected, onPressed: () => reviews++);
      }));
      await tester.pumpAndSettle();
      final item = find.byKey(const ValueKey('app-scope-org.browser.app'));
      await _reveal(tester, item);
      await tester.ensureVisible(item);
      await tester.pumpAndSettle();
      await tester.tap(item);
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('app-scope-save')));
      await tester.pumpAndSettle();
      expect(find.textContaining('选路授权会暂停'), findsOneWidget);
      final action = find.byKey(const Key('app-scope-review'));
      expect(action, findsNothing);
      expect(client.calls, isEmpty);
      await tester.tap(find.byKey(const Key('app-scope-confirm')));
      await tester.pumpAndSettle();
      expect(action, findsOneWidget);
      expect(reviews, 0);
      expect(tester.widget<FilledButton>(action).onPressed != null, connected);
      if (connected) await tester.tap(action);
      await tester.pumpAndSettle();
      expect(reviews, connected ? 1 : 0);
      expect(client.calls, hasLength(1));
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('retains unavailable selected packages and requires confirmation',
      (tester) async {
    final client = _Client();
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    await _reveal(tester, find.text('org.missing.app'));
    expect(find.text('org.missing.app'), findsOneWidget);
    await tester
        .ensureVisible(find.byKey(const ValueKey('app-scope-org.browser.app')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('app-scope-org.browser.app')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('app-scope-save')));
    await tester.pumpAndSettle();
    expect(find.textContaining('briefly disconnect'), findsOneWidget);
    expect(client.submitted, isNull);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(client.submitted, isNull);
    expect(
        tester
            .widget<CheckboxListTile>(
                find.byKey(const ValueKey('app-scope-org.browser.app')))
            .value,
        isTrue);
    await tester.tap(find.byKey(const Key('app-scope-save')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('app-scope-confirm')));
    await tester.pumpAndSettle();
    expect(client.profile, 'profile-a');
    expect(client.submitted!.packages, ['org.browser.app', 'org.missing.app']);
    expect(client.submitted!.configurationRevision, 'revision-a');
    expect(find.byKey(const Key('app-scope-error')), findsOneWidget);
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('app-scope-save')))
            .onPressed,
        isNull);
  });

  testWidgets('include mode cannot silently become an all-app VPN when empty',
      (tester) async {
    final client = _Client();
    await tester.pumpWidget(_app(client));
    await tester.pumpAndSettle();
    await _reveal(
        tester, find.byKey(const ValueKey('app-scope-org.missing.app')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('app-scope-org.missing.app')));
    await tester.pump();
    expect(find.text('Select at least one application.'), findsOneWidget);
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('app-scope-save')))
            .onPressed,
        isNull);
  });

  testWidgets('unsaved selection requires an explicit discard on Back',
      (tester) async {
    final client = _Client();
    await tester.pumpWidget(_app(client, nested: true));
    await tester.tap(find.text('Open scope'));
    await tester.pumpAndSettle();
    final browser = find.byKey(const ValueKey('app-scope-org.browser.app'));
    await _reveal(tester, browser);
    await tester.tap(browser);
    await tester.pump();
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.text('Discard unsaved selection?'), findsOneWidget);
    await tester.tap(find.text('Keep editing'));
    await tester.pumpAndSettle();
    expect(tester.widget<CheckboxListTile>(browser).value, isTrue);
    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('app-scope-discard')));
    await tester.pumpAndSettle();
    expect(find.byType(AppVpnScopePage), findsNothing);
    expect(client.calls, isEmpty);
  });

  testWidgets('pending scope resumes exact selection and handle before leaving',
      (tester) async {
    final client = _Client()
      ..failUpdate = false
      ..pendingOnce = true;
    await tester.pumpWidget(_app(client, nested: true));
    await tester.tap(find.text('Open scope'));
    await tester.pumpAndSettle();
    final browser = find.byKey(const ValueKey('app-scope-org.browser.app'));
    await _reveal(tester, browser);
    await tester.tap(browser);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('app-scope-save')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('app-scope-confirm')));
    await tester.pumpAndSettle();
    expect(client.calls, hasLength(1));
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.byType(AppVpnScopePage), findsOneWidget);
    expect(find.byType(AlertDialog), findsNothing);
    client.resumeError = StateError('temporary query failure');
    await tester.tap(find.text('Check save outcome'));
    await tester.pumpAndSettle();
    expect(client.calls, hasLength(2));
    expect(client.calls.last.$1, same(client.calls.first.$1));
    expect(client.calls.last.$2, same(_handle));
    client.resumeError = null;
    await tester.tap(find.text('Check save outcome'));
    await tester.pumpAndSettle();
    expect(client.calls, hasLength(3));
    expect(client.calls.last.$1, same(client.calls.first.$1));
    expect(client.calls.last.$2, same(_handle));
    expect(find.text('Check save outcome'), findsNothing);
    expect(client.scope.packages, ['org.browser.app', 'org.missing.app']);
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.byType(AppVpnScopePage), findsNothing);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'pending scope replay unlocks only a definitive Core missing target ${language.name}',
        (tester) async {
      final client = _Client()..pendingOnce = true;
      var savedCalls = 0;
      await tester.pumpWidget(
          _app(client, nested: true, language: language, onSaved: (_) async {
        savedCalls++;
      }));
      await tester.tap(find.text('Open scope'));
      await tester.pumpAndSettle();
      final browser = find.byKey(const ValueKey('app-scope-org.browser.app'));
      await _reveal(tester, browser);
      await tester.tap(browser);
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('app-scope-save')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('app-scope-confirm')));
      await tester.pumpAndSettle();
      final query = find
          .text(language == AppLanguage.zh ? '查询保存结果' : 'Check save outcome');
      expect(client.calls, hasLength(1));
      final originalSelection = client.calls.single.$1;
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
        client.resumeError = error;
        await tester.tap(query);
        await tester.pumpAndSettle();
        expect(query, findsOneWidget);
        await tester.pageBack();
        await tester.pumpAndSettle();
        expect(find.byType(AppVpnScopePage), findsOneWidget);
        expect(find.byType(AlertDialog), findsNothing);
      }
      client.resumeError = const NetPilotControlV1Exception(
          'original command terminally rejected because its Profile was deleted',
          code: common.ErrorCode.ERROR_CODE_NOT_FOUND,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE);
      await tester.tap(query);
      await tester.pumpAndSettle();
      expect(query, findsNothing);
      expect(savedCalls, 0);
      expect(
          find.textContaining(language == AppLanguage.zh
              ? '目标配置已不存在'
              : 'The target configuration no longer exists'),
          findsOneWidget);
      expect(client.calls, hasLength(5));
      expect(
          client.calls.every((call) => identical(call.$1, originalSelection)),
          isTrue);
      expect(client.calls.skip(1).every((call) => identical(call.$2, _handle)),
          isTrue);
      expect(client.scope.packages, ['org.missing.app']);
      await tester.pageBack();
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('app-scope-discard')));
      await tester.pumpAndSettle();
      expect(find.byType(AppVpnScopePage), findsNothing);
      expect(client.calls, hasLength(5));
    });
  }

  for (final language in AppLanguage.values) {
    testWidgets(
        'scope at 2x keeps save visible with a keyboard ${language.name}',
        (tester) async {
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.view.resetViewInsets);
      final client = _Client();
      await tester.pumpWidget(_app(client, language: language, scale: 2));
      await tester.pumpAndSettle();
      final mode = find.byKey(const ValueKey('app-scope-mode-exclude'));
      await _reveal(tester, mode);
      await tester.tap(mode);
      await tester.pumpAndSettle();
      final search = find.byKey(const Key('app-scope-search'));
      await _reveal(tester, search);
      await tester.enterText(search, 'missing');
      tester.view.viewInsets = const FakeViewPadding(bottom: 220);
      await tester.pumpAndSettle();
      final save = find.byKey(const Key('app-scope-save'));
      expect(tester.getRect(save).bottom, lessThanOrEqualTo(640));
      expect(tester.getSize(save).height, greaterThanOrEqualTo(48));
      expect(find.byKey(const ValueKey('app-scope-org.browser.app')),
          findsNothing);
      await tester.tap(save);
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('app-scope-confirm')), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }

  group('scope card layout and app scrolling', () {
    late Uint8List iconBytes;
    setUpAll(() async {
      await loadProductTestFonts();
      iconBytes =
          await File('android/app/src/main/res/mipmap-mdpi/ic_launcher.png')
              .readAsBytes();
    });
    testWidgets('save and scope re-read keep the loaded row icon visible',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(1000, 1100);
      addTearDown(tester.view.reset);
      final client = _Client()..failUpdate = false;
      var reads = 0;
      final gate = Completer<void>();
      await tester.pumpWidget(_app(client, loadAppIcon: (package, {uid}) async {
        if (package == 'org.browser.app') reads++;
        return iconBytes;
      }, onSaved: (_) async {
        client.readGate = gate;
      }));
      await tester.pumpAndSettle();
      final row = find.byKey(const ValueKey('app-scope-org.browser.app'));
      final image = find.descendant(of: row, matching: find.byType(Image));
      expect(image, findsOneWidget);
      await tester.tap(row);
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('app-scope-save')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('app-scope-confirm')));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      expect(client.readGate, same(gate));
      expect(image, findsOneWidget);
      gate.complete();
      await tester.pumpAndSettle();
      expect(image, findsOneWidget);
      expect(reads, 1);
    });
    for (final size in const [
      Size(850, 600),
      Size(760, 540),
      Size(360, 640),
      Size(760, 900),
      Size(1070, 900),
    ]) {
      for (final scale in [1.0, 1.2, 1.3]) {
        for (final language in AppLanguage.values) {
          testWidgets('$size at $scale in ${language.name}', (tester) async {
            tester.view.devicePixelRatio = 1;
            tester.view.physicalSize = size;
            addTearDown(tester.view.reset);
            tester.platformDispatcher.localeTestValue = Locale(language.code);
            addTearDown(tester.platformDispatcher.clearLocaleTestValue);
            final client = _Client()
              ..scope = AppVpnScopeView(mode: 'exclude', packages: const [])
              ..apps = [
                const InstalledAppView(packageName: 'com.icbc', label: 'Bank'),
                const InstalledAppView(
                    packageName: 'com.tencent.mm', label: 'Chat'),
                for (var i = 0; i < 100; i++)
                  InstalledAppView(
                      packageName: 'org.app$i',
                      label: 'App $i',
                      isSystem: i.isOdd),
              ];
            final loadedIcons = <String>{};
            MockBridge.reset();
            final controller = HomeController(bridge: testNetPilotBridge());
            await controller.start();
            await tester.pumpWidget(_app(client,
                language: language,
                scale: scale,
                readLockdownEnabled: () async => false,
                controller: controller,
                loadAppIcon: (package, {uid}) async {
                  loadedIcons.add(package);
                  return iconBytes;
                }));
            await tester.pumpAndSettle();

            Rect? previous;
            for (final mode in ['all', 'include', 'exclude']) {
              final card = find.byKey(ValueKey('app-scope-mode-$mode'));
              final bounds = tester.getRect(card);
              expect(bounds.height, greaterThanOrEqualTo(48));
              if (previous != null) {
                if (size.width >= 760) {
                  expect(bounds.top, previous.top);
                  expect(bounds.bottom, previous.bottom);
                  expect(bounds.left, greaterThan(previous.right));
                } else {
                  expect(bounds.top, greaterThan(previous.bottom));
                }
              }
              previous = bounds;
              final labels =
                  find.descendant(of: card, matching: find.byType(Text));
              expect(labels, findsNWidgets(2));
              expect(tester.getRect(labels.first).bottom,
                  lessThanOrEqualTo(tester.getRect(labels.last).top));
              for (final label in labels.evaluate()) {
                _expectTextFitsCard(
                    label.renderObject! as RenderParagraph, bounds);
              }
              if (mode == 'exclude' && size == const Size(850, 600)) {
                final paragraph =
                    tester.renderObject<RenderParagraph>(labels.last);
                final description = paragraph.text.toPlainText();
                expect(
                    description,
                    language == AppLanguage.zh
                        ? '名单内的应用使用系统网络，其余纳入 VPN。'
                        : 'Listed applications use the system network; all others use the VPN.');
                final lines = paragraph.getBoxesForSelection(TextSelection(
                    baseOffset: 0, extentOffset: description.length));
                expect(lines.last.top, greaterThan(lines.first.top + 8));
              }
            }

            final scroll = find.byKey(const Key('app-scope-scroll'));
            final viewport = tester.getRect(scroll);
            final save = find.byKey(const Key('app-scope-save'));
            final docked = tester.getRect(save);
            expect(docked.top, greaterThanOrEqualTo(viewport.bottom));
            expect(docked.bottom, lessThanOrEqualTo(size.height));
            if (size == const Size(850, 600) && language == AppLanguage.zh) {
              final firstRow = tester
                  .getRect(find.byKey(const ValueKey('app-scope-com.icbc')));
              expect(viewport.intersect(firstRow), firstRow);
            }
            if (size.height <= 600) {
              await tester.dragFrom(
                  Offset(viewport.center.dx, viewport.bottom - 12),
                  Offset(0, 24 - viewport.height));
              await tester.pumpAndSettle();
              expect(find.byType(CheckboxListTile).hitTestable(),
                  findsAtLeastNWidgets(3));
            }
            final row = find.byKey(const ValueKey('app-scope-org.app18'));
            await _reveal(tester, row);
            expect(find.byKey(const Key('app-scope-search')).hitTestable(),
                findsNothing);
            expect(row.hitTestable(), findsOneWidget);
            final fullyVisibleRows =
                find.byType(CheckboxListTile).evaluate().where((element) {
              final box = element.renderObject! as RenderBox;
              final bounds = box.localToGlobal(Offset.zero) & box.size;
              return viewport.intersect(bounds) == bounds;
            });
            expect(fullyVisibleRows.length, greaterThanOrEqualTo(4));
            expect(loadedIcons, contains('org.app18'));
            expect(loadedIcons, isNot(contains('org.app99')));
            final icon = find.descendant(of: row, matching: find.byType(Image));
            final image = tester.widget<Image>(icon);
            final decoded = image.image as ResizeImage;
            expect(decoded.imageProvider, MemoryImage(iconBytes));
            final pixels =
                (image.width! * tester.view.devicePixelRatio).round();
            expect((decoded.width, decoded.height), (pixels, pixels));
            expect(image.gaplessPlayback, isTrue);
            expect(image.filterQuality, FilterQuality.medium);
            await tester.tap(row);
            await tester.pumpAndSettle();
            expect(tester.widget<CheckboxListTile>(row).value, isTrue);
            expect(tester.getRect(save), docked);
            expect(save.hitTestable(), findsOneWidget);
            expect(tester.widget<FilledButton>(save).onPressed, isNotNull);
            expect(tester.takeException(), isNull);
          });
        }
      }
    }
  });
}

void _expectTextFitsCard(RenderParagraph paragraph, Rect card) {
  final text = paragraph.text.toPlainText();
  expect(paragraph.didExceedMaxLines, isFalse, reason: text);
  expect(
      paragraph.size.height,
      greaterThanOrEqualTo(
          paragraph.getMaxIntrinsicHeight(paragraph.size.width)),
      reason: text);
  final boxes = paragraph.getBoxesForSelection(
      TextSelection(baseOffset: 0, extentOffset: text.length));
  expect(boxes, isNotEmpty, reason: text);
  final origin = paragraph.localToGlobal(Offset.zero);
  final inset = card.deflate(6);
  for (final box in boxes) {
    final glyphs = box.toRect().shift(origin);
    expect(inset.intersect(glyphs), glyphs, reason: text);
  }
}

const _classifiedApps = [
  InstalledAppView(
      packageName: 'org.work.browser', label: 'Work Browser', isSystem: false),
  InstalledAppView(
      packageName: 'org.work.sys', label: 'Work Settings', isSystem: true),
  InstalledAppView(
      packageName: 'org.personal.mail',
      label: 'Personal Mail',
      isSystem: false),
];

final _handle = NetPilotMutationHandle(common.MutationRef(
  logicalId: 'm1:1000:2000:11111111111111111111111111111111',
  operation: common.Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
  payloadFingerprint:
      'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
  createdUnixMs: Int64(1000),
  expiresUnixMs: Int64(2000),
));

Future<void> _reveal(WidgetTester tester, Finder target) async {
  final scroll = find
      .descendant(
          of: find.byKey(const Key('app-scope-scroll')),
          matching: find.byType(Scrollable))
      .first;
  if (target.evaluate().isEmpty) {
    await tester.scrollUntilVisible(target, 200, scrollable: scroll);
  } else {
    await tester.ensureVisible(target);
  }
  await tester.pumpAndSettle();
}
