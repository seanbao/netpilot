import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/design/connection_controls.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  testWidgets(
      'open dialog follows live cancellation, stop and retained recovery',
      (tester) async {
    final state = ValueNotifier(TunnelStatusView.stopped());
    addTearDown(state.dispose);
    var actions = 0;
    var rechecks = 0;
    await tester.pumpWidget(AppStringsScope(
      language: AppLanguage.en,
      onLanguageChanged: (_) {},
      child: MaterialApp(
        theme: NetPilotTheme.data(),
        home: Scaffold(body: Builder(builder: (context) {
          return TextButton(
            child: const Text('Open'),
            onPressed: () => showDialog<void>(
              context: context,
              builder: (context) => connectionAwareDialog(context,
                  controlsBuilder: (context,
                          {required localOperationInProgress,
                          required compact}) =>
                      ValueListenableBuilder(
                        valueListenable: state,
                        builder: (context, status, _) => ConnectionControlBar(
                          compact: compact,
                          profile: null,
                          tunnelStatus: status,
                          busy: localOperationInProgress,
                          stopInProgress: false,
                          failureResolutionInProgress: false,
                          onStartTunnel: () => fail('Modal cannot start VPN'),
                          onRunSecondaryTunnelAction: () => actions++,
                          onRecheckTunnelStatus: () => rechecks++,
                        ),
                      ),
                  child: const AlertDialog(
                      title: Text('Current task'),
                      content: Text('Retained task contents'))),
            ),
          );
        })),
      ),
    ));
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
    final bar =
        find.bySemanticsIdentifier(connectionControlsSemanticsIdentifier);
    final action = find.bySemanticsIdentifier('netpilot.stop_tunnel');
    expect(bar, findsNothing);
    for (final lifecycle in [
      TunnelLifecycleStateView.starting,
      TunnelLifecycleStateView.running,
      TunnelLifecycleStateView.failed,
    ]) {
      state.value = tunnelStatusFixture(
          state: lifecycle,
          ingressActive: true,
          controlEndpointActive: true,
          session: lifecycle == TunnelLifecycleStateView.failed
              ? TunnelSessionCursorView(
                  opaqueId:
                      '1111111111111111111111111111111111111111111111111111111111111111',
                  generation: 1,
                  revision: 2,
                  updatedAt: 2)
              : null);
      await tester.pumpAndSettle();
      expect(action.hitTestable(), findsOneWidget);
      await tester.tap(action);
      expect(find.text('Retained task contents'), findsOneWidget);
    }
    expect(actions, 3);

    state.value = tunnelStatusFixture(state: TunnelLifecycleStateView.stopping);
    await tester.pumpAndSettle();
    final recheck =
        find.bySemanticsIdentifier(connectionStatusRecheckSemanticsIdentifier);
    expect(recheck.hitTestable(), findsOneWidget);
    expect(action, findsNothing);
    await tester.tap(recheck);
    expect(rechecks, 1);
    expect(actions, 3);
    expect(find.text('Retained task contents'), findsOneWidget);

    state.value = TunnelStatusView.stopped();
    await tester.pumpAndSettle();
    expect(bar, findsNothing);
    expect(find.text('Retained task contents'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
