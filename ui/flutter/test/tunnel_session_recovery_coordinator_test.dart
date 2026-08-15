import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/tunnel_session_recovery_coordinator.dart';

import 'support/tunnel_status_fixtures.dart';

const _corruptHash =
    'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc';
const _successorCorruptHash =
    'dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd';

void main() {
  const coordinator = TunnelSessionRecoveryCoordinator();

  test('corruption is represented by the sealed durable session identity', () {
    final status = _corruptStatus();

    expect(
      status.lifecycle.session,
      isA<CorruptTunnelSessionIdentityView>(),
    );
    expect(status.lifecycle.corruptSnapshot?.sha256, _corruptHash);
    expect(status.lifecycle.state, TunnelLifecycleStateView.failed);
  });

  test('healthy session proceeds without confirmation or bridge calls',
      () async {
    final calls = <String>[];

    final proceed = await coordinator.recoverIfRequired(
      current: TunnelStatusView.stopped(),
      currentStatus: TunnelStatusView.stopped,
      confirm: () async {
        calls.add('confirm');
        return true;
      },
      recover: (_) async => calls.add('recover'),
      loadStatus: () async {
        calls.add('status');
        return TunnelStatusView.stopped();
      },
      isActive: () => true,
      applyStatus: (_) => calls.add('apply'),
    );

    expect(proceed, isTrue);
    expect(calls, isEmpty);
  });

  test('confirmed recovery refreshes and applies the stopped status', () async {
    final calls = <String>[];
    final current = _corruptStatus();
    final recovered = TunnelStatusView.stopped();

    final proceed = await coordinator.recoverIfRequired(
      current: current,
      currentStatus: () => current,
      confirm: () async {
        calls.add('confirm');
        return true;
      },
      recover: (expectedCorruptSnapshot) async {
        expect(expectedCorruptSnapshot.sha256, _corruptHash);
        calls.add('recover');
      },
      loadStatus: () async {
        calls.add('status');
        return recovered;
      },
      isActive: () => true,
      applyStatus: (status) =>
          calls.add('apply:${status.lifecycle.state.wireName}'),
    );

    expect(proceed, isTrue);
    expect(calls, const ['confirm', 'recover', 'status', 'apply:stopped']);
  });

  test('late recovery status cannot overwrite successor authority', () async {
    final original = _corruptStatus();
    final successor = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
      observedAt: 2000,
    );
    var current = original;
    var applied = false;

    final proceed = await coordinator.recoverIfRequired(
      current: original,
      currentStatus: () => current,
      confirm: () async => true,
      recover: (_) async {},
      loadStatus: () async {
        current = successor;
        return TunnelStatusView.stopped();
      },
      isActive: () => true,
      applyStatus: (_) => applied = true,
    );

    expect(proceed, isFalse);
    expect(current, same(successor));
    expect(applied, isFalse);
  });

  test('cancelled recovery stops the start flow', () async {
    var recovered = false;

    final proceed = await coordinator.recoverIfRequired(
      current: _corruptStatus(),
      currentStatus: _corruptStatus,
      confirm: () async => false,
      recover: (_) async => recovered = true,
      loadStatus: () async => TunnelStatusView.stopped(),
      isActive: () => true,
      applyStatus: (_) {},
    );

    expect(proceed, isFalse);
    expect(recovered, isFalse);
  });

  test('stale confirmation cannot recover a successor corrupt snapshot',
      () async {
    final original = _corruptStatus();
    var current = original;
    var recoverCalls = 0;
    var statusCalls = 0;
    var applyCalls = 0;

    final proceed = await coordinator.recoverIfRequired(
      current: original,
      currentStatus: () => current,
      confirm: () async {
        current = _corruptStatus(snapshotSha256: _successorCorruptHash);
        return true;
      },
      recover: (_) async => recoverCalls += 1,
      loadStatus: () async {
        statusCalls += 1;
        return TunnelStatusView.stopped();
      },
      isActive: () => true,
      applyStatus: (_) => applyCalls += 1,
    );

    expect(proceed, isFalse);
    expect(recoverCalls, 0);
    expect(statusCalls, 0);
    expect(applyCalls, 0);
  });

  test('stale confirmation stops when corruption was independently cleared',
      () async {
    final original = _corruptStatus();
    var current = original;
    var recoverCalls = 0;

    final proceed = await coordinator.recoverIfRequired(
      current: original,
      currentStatus: () => current,
      confirm: () async {
        current = TunnelStatusView.stopped();
        return true;
      },
      recover: (_) async => recoverCalls += 1,
      loadStatus: () async => TunnelStatusView.stopped(),
      isActive: () => true,
      applyStatus: (_) {},
    );

    expect(proceed, isFalse);
    expect(recoverCalls, 0);
  });

  test('still-corrupt status fails instead of starting through corruption',
      () async {
    var applied = false;
    final current = _corruptStatus();
    final action = coordinator.recoverIfRequired(
      current: current,
      currentStatus: () => current,
      confirm: () async => true,
      recover: (_) async {},
      loadStatus: () async => _corruptStatus(message: 'still corrupt'),
      isActive: () => true,
      applyStatus: (_) => applied = true,
    );

    await expectLater(action, throwsA(isA<StateError>()));
    expect(applied, isFalse);
  });

  test('non-corrupt failed status is not treated as cleared recovery',
      () async {
    final current = _corruptStatus();
    final action = coordinator.recoverIfRequired(
      current: current,
      currentStatus: () => current,
      confirm: () async => true,
      recover: (_) async {},
      loadStatus: () async => tunnelStatusFixture(
        state: TunnelLifecycleStateView.failed,
        message: 'recovery outcome is uncertain',
      ),
      isActive: () => true,
      applyStatus: (_) {},
    );

    await expectLater(action, throwsA(isA<StateError>()));
  });
}

TunnelStatusView _corruptStatus({
  String message = 'corrupt',
  String snapshotSha256 = _corruptHash,
}) =>
    tunnelStatusFixture(
      state: TunnelLifecycleStateView.failed,
      message: message,
      corruptSnapshot: CorruptTunnelSnapshotView(
        sha256: snapshotSha256,
        sizeBytes: 128,
      ),
    );
