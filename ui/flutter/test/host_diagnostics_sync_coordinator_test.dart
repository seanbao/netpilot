import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/host_diagnostics_sync_coordinator.dart';

void main() {
  test('latest refresh failure invalidates an older diagnostics snapshot',
      () async {
    final coordinator = HostDiagnosticsSyncCoordinator();
    final applied = <HostDiagnosticsView?>[];

    await coordinator.sync(
      loadDiagnostics: () async => HostDiagnosticsView(observedAt: 1),
      isActive: () => true,
      applySnapshot: applied.add,
    );
    await coordinator.sync(
      loadDiagnostics: () async => throw StateError('OP218 unavailable'),
      isActive: () => true,
      applySnapshot: applied.add,
    );

    expect(applied.map((item) => item?.observedAt), [1, null]);
  });

  test('older success cannot revive diagnostics after latest failure',
      () async {
    final coordinator = HostDiagnosticsSyncCoordinator();
    final older = Completer<HostDiagnosticsView>();
    final applied = <HostDiagnosticsView?>[];

    final olderRefresh = coordinator.sync(
      loadDiagnostics: () => older.future,
      isActive: () => true,
      applySnapshot: applied.add,
    );
    final latestRefresh = coordinator.sync(
      loadDiagnostics: () async => throw StateError('latest failure'),
      isActive: () => true,
      applySnapshot: applied.add,
    );
    await latestRefresh;
    older.complete(HostDiagnosticsView(observedAt: 1));
    await olderRefresh;

    expect(applied, [null]);
  });

  test('latest success wins when an older failure settles afterwards',
      () async {
    final coordinator = HostDiagnosticsSyncCoordinator();
    final older = Completer<HostDiagnosticsView>();
    final applied = <HostDiagnosticsView?>[];

    final olderRefresh = coordinator.sync(
      loadDiagnostics: () => older.future,
      isActive: () => true,
      applySnapshot: applied.add,
    );
    await coordinator.sync(
      loadDiagnostics: () async => HostDiagnosticsView(observedAt: 2),
      isActive: () => true,
      applySnapshot: applied.add,
    );
    older.completeError(StateError('stale failure'));
    await olderRefresh;

    expect(applied.map((item) => item?.observedAt), [2]);
  });

  test('deactivated page receives neither success nor failure publication',
      () async {
    final coordinator = HostDiagnosticsSyncCoordinator();
    var active = true;
    final applied = <HostDiagnosticsView?>[];

    await coordinator.sync(
      loadDiagnostics: () async {
        active = false;
        return HostDiagnosticsView(observedAt: 1);
      },
      isActive: () => active,
      applySnapshot: applied.add,
    );
    active = true;
    final failure = Completer<HostDiagnosticsView>();
    final refresh = coordinator.sync(
      loadDiagnostics: () => failure.future,
      isActive: () => active,
      applySnapshot: applied.add,
    );
    active = false;
    failure.completeError(StateError('late failure'));
    await refresh;

    expect(applied, isEmpty);
  });

  test('publication failure is not rewritten as diagnostics unavailable',
      () async {
    final coordinator = HostDiagnosticsSyncCoordinator();
    final applied = <int?>[];

    await expectLater(
      coordinator.sync(
        loadDiagnostics: () async => HostDiagnosticsView(observedAt: 1),
        isActive: () => true,
        applySnapshot: (diagnostics) {
          applied.add(diagnostics?.observedAt);
          throw StateError('presentation publication failed');
        },
      ),
      throwsA(
        isA<StateError>().having(
          (error) => error.message,
          'message',
          'presentation publication failed',
        ),
      ),
    );

    expect(applied, [1]);
  });
}
