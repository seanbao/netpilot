import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/design/connection_choice_field.dart';
import 'package:netpilot/design/connection_controls.dart';
import 'package:netpilot/rules/path_order_editor.dart';
import 'package:netpilot/rules/runtime_policy_panel.dart';
import 'package:netpilot/rules/rule_overlay_dialog.dart';
import 'package:netpilot/rules/rule_draft_store.dart';
import 'support/tunnel_status_fixtures.dart';

void main() {
  for (final language in AppLanguage.values) {
    for (final warning in [false, true]) {
      testWidgets(
          'choice keeps foreground Stop and cancellation writes nothing '
          '${language.name} warning=$warning', (tester) async {
        final owner = _Owner(warning: warning);
        addTearDown(owner.dispose);
        final changes = <int?>[];
        await _mount(
            tester,
            owner,
            language,
            ConnectionChoiceField<int>(
                key: const Key('choice'),
                initialValue: 1,
                decoration: const InputDecoration(labelText: 'Choice'),
                items: _items,
                onChanged: changes.add),
            scale: warning ? 2 : 1,
            keyboard: warning);
        await tester.tap(find.byKey(const Key('choice')));
        await tester.pumpAndSettle();
        expect(find.byType(SimpleDialog), findsOneWidget);
        expect(
            find.byWidgetPredicate((widget) =>
                widget is Semantics &&
                widget.properties.selected == true &&
                widget.properties.enabled == true),
            findsOneWidget,
            reason: 'The current option is selected for assistive technology');
        final stop =
            find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable();
        expect(stop, findsOneWidget);
        expect(tester.getSize(stop).height, greaterThanOrEqualTo(48));
        await tester.tap(stop);
        await tester.pumpAndSettle();
        expect(owner.stops, 1);
        expect(changes, isEmpty);
        expect(find.byType(SimpleDialog), findsOneWidget);
        await tester.ensureVisible(find.widgetWithText(
            SimpleDialogOption, AppStrings(language).cancel));
        await tester.tap(find.widgetWithText(
            SimpleDialogOption, AppStrings(language).cancel));
        await tester.pumpAndSettle();
        expect(find.byType(SimpleDialog), findsNothing);
        expect(changes, isEmpty);
        expect(find.text('One'), findsOneWidget);
        expect(tester.takeException(), isNull);
      });
    }
  }

  testWidgets(
      'typed form choice preserves validation and saves only a selection',
      (tester) async {
    final owner = _Owner();
    addTearDown(owner.dispose);
    final form = GlobalKey<FormState>();
    final changes = <int?>[], saved = <int?>[];
    await _mount(
        tester,
        owner,
        AppLanguage.en,
        Form(
            key: form,
            child: ConnectionChoiceField<int>(
                key: const Key('choice'),
                initialValue: 1,
                decoration: const InputDecoration(labelText: 'Choice'),
                items: _items,
                validator: (value) => value == 1 ? 'Choose two' : null,
                onSaved: saved.add,
                onChanged: changes.add)));
    expect(form.currentState!.validate(), isFalse);
    await tester.pump();
    expect(find.text('Choose two'), findsOneWidget);
    await tester.tap(find.byKey(const Key('choice')));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(SimpleDialogOption, 'Two'));
    await tester.pumpAndSettle();
    expect(changes, [2]);
    expect(form.currentState!.validate(), isTrue);
    form.currentState!.save();
    expect(saved, [2]);
    form.currentState!.reset();
    await tester.pumpAndSettle();
    expect(changes, [2, 1],
        reason: 'Reset has the previous Dropdown form callback contract');
    expect(find.text('One'), findsOneWidget);
    expect(owner.stops, 0);
  });

  testWidgets('Back and disabled choice preserve the original value',
      (tester) async {
    final owner = _Owner();
    addTearDown(owner.dispose);
    final changes = <int?>[];
    var enabled = true, value = 1;
    late StateSetter update;
    await _mount(tester, owner, AppLanguage.en,
        StatefulBuilder(builder: (context, setState) {
      update = setState;
      return ConnectionChoiceField<int>(
          key: const Key('choice'),
          initialValue: value,
          decoration: const InputDecoration(labelText: 'Choice'),
          items: _items,
          onChanged: enabled ? changes.add : null);
    }));
    await tester.tap(find.byKey(const Key('choice')));
    await tester.pumpAndSettle();
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(changes, isEmpty);
    update(() {
      enabled = false;
      value = 2;
    });
    await tester.pumpAndSettle();
    expect(find.text('Two'), findsOneWidget);
    await tester.tap(find.byKey(const Key('choice')), warnIfMissed: false);
    await tester.pumpAndSettle();
    expect(find.byType(SimpleDialog), findsNothing);
    expect(changes, isEmpty);
  });

  testWidgets('keyboard activates the same typed foreground choice',
      (tester) async {
    final owner = _Owner();
    addTearDown(owner.dispose);
    final changes = <int?>[];
    await _mount(
        tester,
        owner,
        AppLanguage.en,
        ConnectionChoiceField<int>(
            key: const Key('choice'),
            initialValue: 1,
            decoration: const InputDecoration(labelText: 'Choice'),
            items: _items,
            onChanged: changes.add));
    final ink = find.descendant(
        of: find.byKey(const Key('choice')), matching: find.byType(InkWell));
    final decorated =
        find.descendant(of: ink, matching: find.byType(InputDecorator));
    Focus.of(tester.element(decorated)).requestFocus();
    await tester.pump();
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(find.byType(SimpleDialog), findsOneWidget);
    expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
        findsOneWidget);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(changes, isEmpty);
    expect(tester.takeException(), isNull);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'all seven policy selectors own foreground Stop ${language.name}',
        (tester) async {
      final owner = _Owner();
      addTearDown(owner.dispose);
      final t = AppStrings(language);
      final changes = <RuntimePolicyView>[];
      await _mount(
          tester,
          owner,
          language,
          RuntimePolicyPanel(
              config: _config(),
              smartRouting: true,
              busy: false,
              onPolicyChanged: changes.add));
      final labels = [
        t.selectionStrategy,
        t.cacheTtl,
        t.runtimeLogLevel,
        t.suspectThreshold,
        t.probeTimeout,
        t.probeExpected,
        t.bandwidthBytes
      ];
      for (final label in labels) {
        if (_choice(label).evaluate().isEmpty) {
          await tester.ensureVisible(find.text(t.expertParameters));
          await tester.tap(find.text(t.expertParameters));
          await tester.pumpAndSettle();
        }
        await tester.ensureVisible(_choice(label));
        await tester.tap(_choice(label));
        await tester.pumpAndSettle();
        expect(find.byType(SimpleDialog), findsOneWidget);
        expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
            findsOneWidget,
            reason: label);
        if (label == labels.last) {
          await tester.tap(
              find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable());
          await tester.pumpAndSettle();
        }
        await tester
            .ensureVisible(find.widgetWithText(SimpleDialogOption, t.cancel));
        await tester.tap(find.widgetWithText(SimpleDialogOption, t.cancel));
        await tester.pumpAndSettle();
        expect(changes, isEmpty,
            reason: 'Inspecting $label never submits policy');
      }
      expect(owner.stops, 1);
      expect(tester.takeException(), isNull);
    });

    testWidgets(
        'all four editor selectors use explicit live controls ${language.name}',
        (tester) async {
      final owner = _Owner();
      addTearDown(owner.dispose);
      final t = AppStrings(language);
      await _mount(
          tester,
          owner,
          language,
          RuleOverlayDialog(
              title: 'Review',
              draft: RuleOverlayDraft(
                  kind: 'DOMAIN',
                  value: 'files.example.test',
                  strategy: 'balanced',
                  candidatePaths: _paths),
              availablePaths: _paths,
              connectionControlsBuilder: owner.controls),
          scrollable: false,
          baseControls: false,
          useScope: false);
      for (final label in [t.match, t.ruleStrategy, t.cacheTtl, t.fixedPath]) {
        if (label == t.ruleStrategy) {
          await tester.ensureVisible(find.text(t.ruleEditorOptions));
          await tester.tap(find.text(t.ruleEditorOptions));
          await tester.pumpAndSettle();
        }
        if (label == t.fixedPath) {
          final fixed = find.widgetWithText(ChoiceChip, t.fixedPathMode);
          await tester.ensureVisible(fixed);
          await tester.pumpAndSettle();
          await tester.tap(fixed.hitTestable());
          await tester.pumpAndSettle();
        }
        await tester.ensureVisible(_choice(label));
        await tester.tap(_choice(label));
        await tester.pumpAndSettle();
        expect(find.byType(SimpleDialog), findsOneWidget);
        expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
            findsOneWidget,
            reason: label);
        if (label == t.fixedPath) {
          await tester.tap(
              find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable());
          await tester.pumpAndSettle();
        }
        await tester
            .ensureVisible(find.widgetWithText(SimpleDialogOption, t.cancel));
        await tester.tap(find.widgetWithText(SimpleDialogOption, t.cancel));
        await tester.pumpAndSettle();
        expect(find.byType(RuleOverlayDialog), findsOneWidget);
        expect(find.text('files.example.test'), findsOneWidget);
      }
      expect(owner.stops, 1);
      expect(tester.takeException(), isNull);
    });
  }

  for (final action in [false, true]) {
    for (final transition in [
      'owner',
      'owner ABA',
      'disabled ABA',
      'options ABA'
    ]) {
      testWidgets(
          'retired ${action ? 'action' : 'field'} choice cannot submit after '
          '$transition', (tester) async {
        final owner = _Owner();
        addTearDown(owner.dispose);
        var authority = 'owner-a', currentOwner = 'owner-a', enabled = true;
        var items = _items;
        final changes = <String>[];
        late StateSetter update;
        await _mount(tester, owner, AppLanguage.en,
            StatefulBuilder(builder: (context, setState) {
          update = setState;
          return action
              ? ConnectionChoiceActionButton<int>(
                  key: const Key('choice'),
                  tooltip: 'Actions',
                  selectionAuthority: authority,
                  enabled: enabled,
                  items: items,
                  onSelected: (value) => changes.add('$currentOwner:$value'))
              : ConnectionChoiceField<int>(
                  key: const Key('choice'),
                  initialValue: 1,
                  selectionAuthority: authority,
                  decoration: const InputDecoration(labelText: 'Choice'),
                  items: items,
                  onChanged: enabled
                      ? (value) => changes.add('$currentOwner:$value')
                      : null);
        }));
        await tester.tap(find.byKey(const Key('choice')));
        await tester.pumpAndSettle();
        if (transition.startsWith('owner')) {
          update(() {
            authority = 'owner-b';
            currentOwner = 'owner-b';
          });
          await tester.pumpAndSettle();
          if (transition == 'owner ABA') {
            update(() {
              authority = 'owner-a';
              currentOwner = 'owner-a';
            });
            await tester.pumpAndSettle();
          }
        } else if (transition == 'disabled ABA') {
          update(() => enabled = false);
          await tester.pumpAndSettle();
          update(() => enabled = true);
          await tester.pumpAndSettle();
        } else {
          update(() => items = [
                ..._items,
                const ConnectionChoiceOption(value: 3, child: Text('Three'))
              ]);
          await tester.pumpAndSettle();
          update(() => items = _items);
          await tester.pumpAndSettle();
        }
        await tester.tap(find.widgetWithText(SimpleDialogOption, 'Two'));
        await tester.pumpAndSettle();
        expect(changes, isEmpty,
            reason:
                'A returned value cannot revive an old route after $transition');
        await tester.tap(find.byKey(const Key('choice')));
        await tester.pumpAndSettle();
        await tester.tap(find.widgetWithText(SimpleDialogOption, 'Two'));
        await tester.pumpAndSettle();
        expect(changes, ['$currentOwner:2'],
            reason: 'A newly opened choice still uses the current owner once');
        expect(tester.takeException(), isNull);
      });
    }
  }

  for (final replacement in [false, true]) {
    testWidgets(
        'an open path action cannot follow a ${replacement ? 'replacement' : 'reordered'} row',
        (tester) async {
      final owner = _Owner();
      addTearDown(owner.dispose);
      final a = PathRefView(type: 'selector', name: 'A');
      final b = PathRefView(type: 'selector', name: 'B');
      final c = PathRefView(type: 'selector', name: 'C');
      var selected = [a, b];
      final changes = <List<PathRefView>>[];
      late StateSetter update;
      await _mount(tester, owner, AppLanguage.en,
          StatefulBuilder(builder: (context, setState) {
        update = setState;
        return PathOrderEditor(
            paths: [a, b, c],
            selectedPaths: selected,
            enabled: true,
            onChanged: changes.add);
      }));
      const t = AppStrings(AppLanguage.en);
      await tester.tap(find.byTooltip(t.pathActions('B')));
      await tester.pumpAndSettle();
      update(() => selected = replacement ? [a, c] : [b, a]);
      await tester.pumpAndSettle();
      await tester.tap(find.text(t.removePath));
      await tester.pumpAndSettle();
      expect(changes, isEmpty,
          reason:
              'The old row action must not remove the row now in that slot');
      final current = replacement ? 'C' : 'B';
      await tester.tap(find.byTooltip(t.pathActions(current)));
      await tester.pumpAndSettle();
      await tester.tap(find.text(t.removePath));
      await tester.pumpAndSettle();
      expect(changes, hasLength(1));
      expect(changes.single.map((path) => path.key), [a.key]);
      expect(tester.takeException(), isNull);
    });
  }

  for (final telemetryOnly in [false, true]) {
    testWidgets(
        'policy choice ${telemetryOnly ? 'survives equivalent telemetry polling' : 'rejects owner ABA'}',
        (tester) async {
      final owner = _Owner();
      addTearDown(owner.dispose);
      var config = _config().copyWith(
          profileId: 'profile-a', configurationRevision: 'editable-a');
      final changes = <RuntimePolicyView>[];
      late StateSetter update;
      await _mount(tester, owner, AppLanguage.en,
          StatefulBuilder(builder: (context, setState) {
        update = setState;
        return RuntimePolicyPanel(
            config: config,
            smartRouting: true,
            busy: false,
            onPolicyChanged: changes.add);
      }));
      const t = AppStrings(AppLanguage.en);
      await tester.ensureVisible(_choice(t.selectionStrategy));
      await tester.tap(_choice(t.selectionStrategy));
      await tester.pumpAndSettle();
      if (telemetryOnly) {
        update(() => config = config.copyWith(
            stateVersion: CoreStateVersionView(
                lineage: config.stateVersion.lineage, generation: 2),
            runtimePolicy: config.runtimePolicy.copyWith(),
            availablePaths: config.availablePaths
                .map((path) => PathRefView(type: path.type, name: path.name))
                .toList()));
      } else {
        update(() => config = config.copyWith(profileId: 'profile-b'));
        await tester.pumpAndSettle();
        update(() => config = config.copyWith(profileId: 'profile-a'));
      }
      await tester.pumpAndSettle();
      await tester.tap(
          find.widgetWithText(SimpleDialogOption, t.strategy('latency_first')));
      await tester.pumpAndSettle();
      expect(changes, hasLength(telemetryOnly ? 1 : 0));
      if (telemetryOnly) expect(changes.single.strategy, 'latency_first');
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('editor rechecks original selection authority without a rebuild',
      (tester) async {
    final owner = _Owner();
    addTearDown(owner.dispose);
    final store = _SelectorDraftStore();
    RuleDraftBaseline baseline(String revision) => RuleDraftBaseline(
        profileId: 'profile-a',
        configurationRevision: revision,
        profileContentSha256: 'content-a',
        policySha256: 'policy-a',
        availablePaths: _paths,
        originalRule: null);
    var current = baseline('revision-a');
    final session = RuleDraftSession(
        store: store,
        currentBaseline: () => current,
        baseline: current,
        ruleId: '');
    const t = AppStrings(AppLanguage.en);
    await _mount(
        tester,
        owner,
        AppLanguage.en,
        RuleOverlayDialog(
            title: 'Review',
            draft: RuleOverlayDraft(
                kind: 'DOMAIN',
                value: 'files.example.test',
                strategy: 'balanced',
                candidatePaths: _paths),
            availablePaths: _paths,
            draftSession: session,
            isCurrent: () => session.isCurrent,
            connectionControlsBuilder: owner.controls),
        scrollable: false,
        baseControls: false,
        useScope: false);
    await tester.tap(_choice(t.match));
    await tester.pumpAndSettle();
    current = baseline('revision-b'); // No editor widget rebuild/event.
    await tester.tap(find.widgetWithText(
        SimpleDialogOption, t.matchKindLabel('DOMAIN-SUFFIX')));
    await tester.pumpAndSettle();
    expect(store.writes, 0);
    expect(find.byType(RuleOverlayDialog), findsOneWidget);
    final matchField = _choice(t.match);
    expect(tester.state<FormFieldState<String>>(matchField).value, 'DOMAIN');
    expect(
        find.descendant(
            of: matchField, matching: find.text(t.matchKindLabel('DOMAIN'))),
        findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('path actions retain original ordering and cancellation is inert',
      (tester) async {
    final owner = _Owner();
    addTearDown(owner.dispose);
    final direct = PathRefView(type: 'direct', name: '');
    final proxy = PathRefView(type: 'selector', name: 'Proxy');
    final changes = <List<PathRefView>>[];
    await _mount(
        tester,
        owner,
        AppLanguage.en,
        PathOrderEditor(
            paths: [direct, proxy],
            selectedPaths: [direct, proxy],
            enabled: true,
            onChanged: changes.add));
    const t = AppStrings(AppLanguage.en);
    final trigger = find.byTooltip(t.pathActions('DIRECT'));
    await tester.tap(trigger);
    await tester.pumpAndSettle();
    expect(find.bySemanticsIdentifier('netpilot.stop_tunnel').hitTestable(),
        findsOneWidget);
    await tester.tap(find.widgetWithText(SimpleDialogOption, 'Cancel'));
    await tester.pumpAndSettle();
    expect(changes, isEmpty);
    await tester.tap(trigger);
    await tester.pumpAndSettle();
    await tester.tap(find.text(t.moveDown));
    await tester.pumpAndSettle();
    expect(changes, hasLength(1));
    expect(changes.single.map((path) => path.key), [proxy.key, direct.key]);
    expect(owner.stops, 0);
    expect(tester.takeException(), isNull);
  });
}

const _items = [
  ConnectionChoiceOption(value: 1, child: Text('One')),
  ConnectionChoiceOption(value: 2, child: Text('Two'))
];

class _Owner {
  _Owner({this.warning = false});
  final bool warning;
  final status = ValueNotifier(tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      ingressActive: true,
      controlEndpointActive: true));
  int stops = 0;
  void dispose() => status.dispose();
  Widget controls(BuildContext context,
          {required bool localOperationInProgress, required bool compact}) =>
      ValueListenableBuilder(
          valueListenable: status,
          builder: (context, current, _) => ConnectionControlBar(
              compact: compact,
              profile: null,
              tunnelStatus: current,
              busy: localOperationInProgress,
              statusReadUnconfirmed: warning,
              stopInProgress: false,
              failureResolutionInProgress: false,
              onStartTunnel: () {},
              onRunSecondaryTunnelAction: () {
                stops++;
                status.value = TunnelStatusView.stopped();
              }));
}

Future<void> _mount(
    WidgetTester tester, _Owner owner, AppLanguage language, Widget child,
    {double scale = 1,
    bool keyboard = false,
    bool scrollable = true,
    bool baseControls = true,
    bool useScope = true}) async {
  tester.view.physicalSize = const Size(360, 640);
  tester.view.devicePixelRatio = 1;
  if (keyboard) tester.view.viewInsets = const FakeViewPadding(bottom: 220);
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  addTearDown(tester.view.resetViewInsets);
  await tester.pumpWidget(AppStringsScope(
      language: language,
      onLanguageChanged: (_) {},
      child: MaterialApp(
          locale: Locale(language.code),
          supportedLocales: const [Locale('zh'), Locale('en')],
          localizationsDelegates: const [
            GlobalMaterialLocalizations.delegate,
            GlobalWidgetsLocalizations.delegate,
            GlobalCupertinoLocalizations.delegate
          ],
          theme: NetPilotTheme.data(),
          builder: (context, child) => MediaQuery(
              data: MediaQuery.of(context)
                  .copyWith(textScaler: TextScaler.linear(scale)),
              child: child!),
          home: Builder(builder: (context) {
            final page = Scaffold(
                body: SafeArea(
                    child: Column(children: [
              if (baseControls)
                Builder(
                    builder: (context) => owner.controls(context,
                        localOperationInProgress: false, compact: true)),
              Expanded(
                  child:
                      scrollable ? SingleChildScrollView(child: child) : child),
            ])));
            return useScope
                ? ConnectionControlsScope(
                    controlsBuilder: owner.controls, child: page)
                : page;
          }))));
  await tester.pumpAndSettle();
}

Finder _choice(String label) => find.byWidgetPredicate((widget) =>
    widget is ConnectionChoiceField && widget.decoration.labelText == label);
final _paths = [
  PathRefView(type: 'direct', name: ''),
  PathRefView(type: 'selector', name: 'Proxy')
];
RuntimeConfigView _config() => RuntimeConfigView(
    stateVersion:
        CoreStateVersionView(lineage: 's1:${'1' * 32}', generation: 1),
    runtimePolicy: RuntimePolicyView(
        enabled: true,
        candidatePaths: _paths,
        strategy: 'balanced',
        logLevel: 'error',
        cacheTtlSeconds: 604800,
        suspectThreshold: 2,
        probeTimeoutMs: 5000,
        probeExpected: 'auto',
        bandwidthBytes: 512 * 1024),
    availablePaths: _paths,
    ruleOverlays: const [],
    decisionCache: const [],
    observations: const [],
    observationTotal: 0,
    metricSamples: const [],
    metricSampleTotal: 0);

class _SelectorDraftStore implements RuleDraftStore {
  int writes = 0;
  @override
  Future<List<RuleDraftRecord>> list(String profileId) async => [];
  @override
  Future<RuleDraftRecord?> load(String profileId, String ruleId) async => null;
  @override
  Future<void> save(RuleDraftRecord record) async {
    writes++;
  }

  @override
  Future<void> remove(
      String profileId, String ruleId, String expectedWriteId) async {
    throw StateError('Selector inspection must not delete a draft');
  }
}
