import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/temporary_target_route_panel.dart';

import 'scoped_temporary_target_journey_test.dart' show ScopedJourney, tap;
import 'support/product_test_fonts.dart' show loadProductTestFonts;

void main() {
  setUpAll(loadProductTestFonts);

  for (final leavePage in [false, true]) {
    testWidgets(
        leavePage
            ? 'leaving TargetDetails during durable revoke still blocks sending'
            : 'TargetDetails keeps the revoke panel mounted while persistence yields a frame',
        (tester) async {
      await tester.binding.setSurfaceSize(const Size(393, 873));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final h = ScopedJourney();
      addTearDown(h.dispose);
      h.routes.readName = 'actual-opaque-use-history';
      await h.operations.refresh();
      await tester.pumpWidget(h.app(details: true));
      await tester.pumpAndSettle();
      await tap(tester, const Key('temporary-route-restore'));
      final panel = find.byType(TemporaryTargetRoutePanel);
      final original = tester.state(panel);
      final persisted = Completer<void>();
      final release = Completer<void>();
      // The real coordinator is waiting on its mandatory durable-create
      // callback. Allow a real frame between persistence and the send fence.
      h.store.afterCreate = () async {
        persisted.complete();
        await release.future;
      };
      try {
        await tester.tap(find.byKey(const Key('temporary-revoke-confirm')));
        await tester.pump();
        await tester.pump(const Duration(milliseconds: 300));
        expect(persisted.isCompleted, isTrue);
        expect(h.operations.busy, isTrue);
        expect(h.store.creates, 1);
        expect(h.store.value.intent!.isTemporaryRevoke, isTrue);
        expect(h.mutations.sends, isEmpty);
        expect(find.byKey(const Key('target-details-actions-busy')),
            findsOneWidget);
        final retainedWhileBusy =
            original.mounted && identical(tester.state(panel), original);
        final frozen = h.store.value.intent!.facts;
        if (leavePage) {
          await tester.pumpWidget(const SizedBox.shrink());
          await tester.pump();
        }
        release.complete();
        await tester.pumpAndSettle();
        expect(h.store.value.intent!.facts, frozen);
        expect(h.operations.pending!.facts, frozen);
        expect(h.store.creates, 1);
        expect(h.store.deletes, 0);
        if (leavePage) {
          expect(original.mounted, isFalse);
          expect(h.mutations.sends, isEmpty);
          expect(h.operations.locallyUnsent, isTrue);
        } else {
          expect(retainedWhileBusy, isTrue,
              reason: 'Real ListView busy rebuild must retain the original '
                  'panel. Durable intent is present; sends=${h.mutations.sends.length}, '
                  'locallyUnsent=${h.operations.locallyUnsent}, '
                  'queryError=${h.operations.queryError}.');
          expect(h.mutations.sends, hasLength(1));
          expect(h.mutations.sends.single.isApply, isFalse);
          expect(h.operations.locallyUnsent, isFalse);
        }
        expect(tester.takeException(), isNull);
      } finally {
        if (!release.isCompleted) release.complete();
        await tester.pump();
        await tester.pumpWidget(const SizedBox.shrink());
      }
    });
  }
}
