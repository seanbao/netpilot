import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:protobuf/protobuf.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/bridge/target_verification_models.dart';
import 'target_verification_page_test.dart' show PageHost, app, page;

Future<void> openSavedCheck(WidgetTester tester, PageHost host) async {
  final command = host.operations.pending!.verificationCommand;
  await tester.pumpWidget(app(Builder(
      builder: (context) => Scaffold(
          body: TextButton(
              onPressed: () => Navigator.of(context).push<void>(
                  MaterialPageRoute(
                      builder: (_) => page(host, command: command))),
              child: const Text('Back to access'))))));
  await tester.tap(find.text('Back to access'));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('Done closes the displayed completed check and returns to access',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.pending();
    await openSavedCheck(tester, host);
    expect(find.text('Check complete'), findsOneWidget);
    expect(find.byKey(const Key('pending-target-operation')), findsNothing);
    expect(host.store.deletes, 0);
    final reads = host.calls.length;
    await tester.tap(find.byKey(const Key('verification-finish')));
    await tester.pumpAndSettle();
    expect(find.text('Back to access'), findsOneWidget);
    expect(host.operations.canCreate, isTrue);
    expect(host.store.deletes, 1);
    expect(host.begins, 0);
    expect(host.cancels, 0);
    expect(host.calls.length, reads);
  });

  testWidgets('Back retains the completed record without acknowledging it',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.pending();
    final saved = host.store.value;
    await openSavedCheck(tester, host);
    await tester.pageBack();
    await tester.pumpAndSettle();
    expect(find.text('Back to access'), findsOneWidget);
    expect(host.store.value, same(saved));
    expect(host.store.deletes, 0);
    expect(host.begins, 0);
    expect(host.cancels, 0);
  });

  testWidgets('unknown results keep explicit recovery and never offer Done',
      (tester) async {
    final host = PageHost()..queryStatus = 'not_found';
    addTearDown(host.dispose);
    await host.pending();
    await openSavedCheck(tester, host);
    expect(find.byKey(const Key('verification-finish')), findsNothing);
    final recovery = find.text('Review check record');
    await tester.ensureVisible(recovery);
    await tester.tap(recovery);
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('pending-target-dismiss')), findsNothing);
    await tester.tap(find.byKey(const Key('pending-end-unconfirmed')));
    await tester.pumpAndSettle();
    expect(host.store.deletes, 0);
    await tester.tap(find.text('Keep record'));
    await tester.pumpAndSettle();
    expect(host.operations.pending, isNotNull);
    expect(host.begins, 0);
    expect(host.cancels, 0);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'failed Done remains on the result with storage recovery available',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.pending();
    await openSavedCheck(tester, host);
    final saved = host.store.value;
    host.store.failDelete = true;
    await tester.tap(find.byKey(const Key('verification-finish')));
    await tester.pumpAndSettle();
    expect(find.text('Check complete'), findsOneWidget);
    expect(host.store.value, same(saved));
    expect(host.operations.canCreate, isFalse);
    expect(find.byKey(const Key('verification-finish')), findsNothing);
    final retry = find.text('Retry reading check record');
    expect(retry.hitTestable(), findsOneWidget);
    await tester.scrollUntilVisible(retry, 160,
        scrollable: find.descendant(
            of: find.byKey(const Key('target-verification-scroll')),
            matching: find.byType(Scrollable)));
    await tester.tap(retry);
    await tester.pumpAndSettle();
    host.store.failDelete = false;
    await tester.tap(find.text('Retry read'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Back'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('verification-finish')));
    await tester.pumpAndSettle();
    expect(find.text('Back to access'), findsOneWidget);
    expect(host.operations.canCreate, isTrue);
    expect(host.begins, 0);
    expect(host.cancels, 0);
  });

  testWidgets('Done from a stale screen cannot remove a replacement record',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.pending();
    await openSavedCheck(tester, host);
    final old = host.store.value;
    final replacement = old.intent!.verificationCommand.facts.deepCopy()
      ..target.value = 'another.example';
    replacement.ticket.verificationId = 'tv1:${'e' * 32}';
    final pending = PendingTargetOperationView.verification(
        command: TargetVerificationCommandView(replacement),
        createdUnixMs: host.now,
        profileDisplayName: 'Replacement');
    await host.store.delete(old);
    await host.store.create(host.store.value.revision, pending);
    final saved = host.store.value;
    await tester.tap(find.byKey(const Key('verification-finish')));
    await tester.pumpAndSettle();
    expect(host.store.value, same(saved));
    expect(host.operations.storageError, isNotNull);
    expect(find.text('Check complete'), findsOneWidget);
    expect(host.begins, 0);
    expect(host.cancels, 0);
  });
}
