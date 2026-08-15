import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/tunnel_action_state.dart';
import 'package:netpilot/diagnostics/tunnel_status_refresh_coordinator.dart';

import 'support/tunnel_status_fixtures.dart';

final _unchangedPollStatusOwner = TunnelStatusView.stopped();

void main() {
  test('sync applies fetched status and clears in-progress', () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    final updates = <TunnelActionStateUpdate>[];

    await coordinator.sync(
      fetchStatus: () async {
        expect(coordinator.inProgress, isTrue);
        return tunnelStatusFixture(state: TunnelLifecycleStateView.running);
      },
      isActive: () => true,
      currentStatus: () => _unchangedPollStatusOwner,
      applyStatusUpdate: updates.add,
    );

    expect(coordinator.inProgress, isFalse);
    expect(coordinator.authorityState, TunnelAuthoritySyncState.ready);
    expect(coordinator.hasAuthority, isTrue);
    expect(updates, hasLength(1));
    expect(
      updates.single.status.lifecycle.state,
      TunnelLifecycleStateView.running,
    );
  });

  test('initial sync does not rewrite publication failure as authority failure',
      () async {
    final coordinator = TunnelStatusRefreshCoordinator(
      initialRetryBackoff: const [],
    );
    final publicationError = StateError('status publication failed');
    final authorityFailures = <Object>[];

    await expectLater(
      coordinator.sync(
        fetchStatus: () async =>
            tunnelStatusFixture(state: TunnelLifecycleStateView.running),
        isActive: () => true,
        currentStatus: () => _unchangedPollStatusOwner,
        applyStatusUpdate: (_) => throw publicationError,
        applyAuthorityFailure: (error, {required willRetry}) {
          authorityFailures.add(error);
        },
      ),
      throwsA(same(publicationError)),
    );

    expect(authorityFailures, isEmpty);
    expect(coordinator.authorityState, TunnelAuthoritySyncState.syncing);
    expect(coordinator.lastAuthorityError, isNull);
    expect(coordinator.hasAuthority, isFalse);
    expect(coordinator.inProgress, isFalse);
  });

  test(
      'established sync propagates publication failure without losing authority',
      () async {
    final coordinator = TunnelStatusRefreshCoordinator();

    await coordinator.sync(
      fetchStatus: () async =>
          tunnelStatusFixture(state: TunnelLifecycleStateView.running),
      isActive: () => true,
      currentStatus: () => _unchangedPollStatusOwner,
      applyStatusUpdate: (_) {},
    );
    final publicationError = StateError('status publication failed');

    await expectLater(
      coordinator.sync(
        fetchStatus: () async =>
            tunnelStatusFixture(state: TunnelLifecycleStateView.stopped),
        isActive: () => true,
        currentStatus: () => _unchangedPollStatusOwner,
        applyStatusUpdate: (_) => throw publicationError,
      ),
      throwsA(same(publicationError)),
    );

    expect(coordinator.authorityState, TunnelAuthoritySyncState.ready);
    expect(coordinator.lastAuthorityError, isNull);
    expect(coordinator.hasAuthority, isTrue);
    expect(coordinator.inProgress, isFalse);
  });

  test('sync suppresses duplicate refresh while one is in progress', () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    final completer = Completer<TunnelStatusView>();
    var fetches = 0;
    final updates = <TunnelActionStateUpdate>[];

    final first = coordinator.sync(
      fetchStatus: () {
        fetches++;
        return completer.future;
      },
      isActive: () => true,
      currentStatus: () => _unchangedPollStatusOwner,
      applyStatusUpdate: updates.add,
    );
    await coordinator.sync(
      fetchStatus: () {
        fetches++;
        return tunnelStatusFixture(
          state: TunnelLifecycleStateView.failed,
          message: 'duplicate',
        ).asFuture();
      },
      isActive: () => true,
      currentStatus: () => _unchangedPollStatusOwner,
      applyStatusUpdate: updates.add,
    );
    completer.complete(
      tunnelStatusFixture(state: TunnelLifecycleStateView.running),
    );
    await first;

    expect(fetches, 1);
    expect(updates, hasLength(1));
    expect(coordinator.inProgress, isFalse);
  });

  test('new sync intent is not lost behind an older active read', () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    var currentStatus = TunnelStatusView.stopped();
    final updates = <TunnelActionStateUpdate>[];

    await coordinator.sync(
      fetchStatus: () async =>
          tunnelStatusFixture(state: TunnelLifecycleStateView.running),
      isActive: () => true,
      currentStatus: () => currentStatus,
      applyStatusUpdate: (update) {
        updates.add(update);
        currentStatus = update.status;
      },
    );
    updates.clear();

    final olderResponse = Completer<TunnelStatusView>();
    final older = coordinator.sync(
      fetchStatus: () => olderResponse.future,
      isActive: () => true,
      currentStatus: () => currentStatus,
      applyStatusUpdate: (update) {
        updates.add(update);
        currentStatus = update.status;
      },
    );
    await Future<void>.delayed(Duration.zero);

    final newer = coordinator.sync(
      fetchStatus: () async =>
          tunnelStatusFixture(state: TunnelLifecycleStateView.stopped),
      isActive: () => true,
      currentStatus: () => currentStatus,
      applyStatusUpdate: (update) {
        updates.add(update);
        currentStatus = update.status;
      },
      ensureFreshAfterActive: true,
    );
    olderResponse.complete(
      tunnelStatusFixture(state: TunnelLifecycleStateView.running),
    );
    await Future.wait([older, newer]);

    expect(updates, hasLength(1));
    expect(
      updates.single.status.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );
    expect(
      currentStatus.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );
  });

  test('late established sync cannot overwrite newer command status', () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    var currentStatus = TunnelStatusView.stopped();
    final updates = <TunnelActionStateUpdate>[];

    await coordinator.sync(
      fetchStatus: () async =>
          tunnelStatusFixture(state: TunnelLifecycleStateView.running),
      isActive: () => true,
      currentStatus: () => currentStatus,
      applyStatusUpdate: (update) {
        updates.add(update);
        currentStatus = update.status;
      },
    );
    expect(coordinator.hasAuthority, isTrue);
    updates.clear();

    final response = Completer<TunnelStatusView>();
    final sync = coordinator.sync(
      fetchStatus: () => response.future,
      isActive: () => true,
      currentStatus: () => currentStatus,
      applyStatusUpdate: (update) {
        updates.add(update);
        currentStatus = update.status;
      },
    );
    await Future<void>.delayed(Duration.zero);

    final newerStatus = tunnelStatusFixture(
      state: TunnelLifecycleStateView.stopped,
    );
    currentStatus = newerStatus;
    response.complete(
      tunnelStatusFixture(state: TunnelLifecycleStateView.running),
    );
    await sync;

    expect(updates, isEmpty);
    expect(currentStatus, same(newerStatus));
  });

  test('initial sync failure is visible and bounded', () async {
    final delays = <Duration>[];
    final coordinator = TunnelStatusRefreshCoordinator(
      initialRetryBackoff: const [
        Duration(milliseconds: 1),
        Duration(milliseconds: 2),
      ],
      delay: (duration) async => delays.add(duration),
    );
    var applied = false;
    var fetches = 0;
    final failures = <bool>[];

    await coordinator.sync(
      fetchStatus: () async {
        fetches += 1;
        throw StateError('offline');
      },
      isActive: () => true,
      currentStatus: () => _unchangedPollStatusOwner,
      applyStatusUpdate: (_) => applied = true,
      applyAuthorityFailure: (_, {required willRetry}) {
        failures.add(willRetry);
      },
    );

    expect(applied, isFalse);
    expect(fetches, 3);
    expect(delays, const [
      Duration(milliseconds: 1),
      Duration(milliseconds: 2),
    ]);
    expect(failures, [isTrue, isTrue, isFalse]);
    expect(coordinator.authorityState, TunnelAuthoritySyncState.failed);
    expect(coordinator.lastAuthorityError, isA<StateError>());
    expect(coordinator.mutationBlocked, isTrue);
    expect(coordinator.inProgress, isFalse);
  });

  test('malformed and transient initial reads retry and converge', () async {
    for (final failure in <Object>[
      const FormatException('malformed OP214'),
      const NetPilotControlV1Exception(
        'temporary OP214 transport failure',
        retryable: true,
      ),
    ]) {
      final coordinator = TunnelStatusRefreshCoordinator(
        initialRetryBackoff: const [Duration(milliseconds: 1)],
        delay: (_) async {},
      );
      var fetches = 0;
      final failures = <Object>[];
      final updates = <TunnelActionStateUpdate>[];

      await coordinator.sync(
        fetchStatus: () async {
          fetches += 1;
          if (fetches == 1) {
            throw failure;
          }
          return tunnelStatusFixture(
            state: TunnelLifecycleStateView.awaitingAuthorization,
          );
        },
        isActive: () => true,
        currentStatus: () => _unchangedPollStatusOwner,
        applyStatusUpdate: updates.add,
        applyAuthorityFailure: (error, {required willRetry}) {
          expect(willRetry, isTrue);
          failures.add(error);
        },
      );

      expect(fetches, 2);
      expect(failures, [same(failure)]);
      expect(coordinator.authorityState, TunnelAuthoritySyncState.ready);
      expect(coordinator.lastAuthorityError, isNull);
      expect(updates.single.status.lifecycle.state,
          TunnelLifecycleStateView.awaitingAuthorization);
    }
  });

  test('dispose isolates a late initial authority result', () async {
    final coordinator = TunnelStatusRefreshCoordinator(
      initialRetryBackoff: const [],
    );
    final response = Completer<TunnelStatusView>();
    final updates = <TunnelActionStateUpdate>[];

    final sync = coordinator.sync(
      fetchStatus: () => response.future,
      isActive: () => true,
      currentStatus: () => _unchangedPollStatusOwner,
      applyStatusUpdate: updates.add,
    );
    await Future<void>.delayed(Duration.zero);
    expect(coordinator.authorityState, TunnelAuthoritySyncState.syncing);

    coordinator.dispose();
    response.complete(
      tunnelStatusFixture(state: TunnelLifecycleStateView.running),
    );
    await sync;

    expect(updates, isEmpty);
    expect(coordinator.hasAuthority, isFalse);
    expect(coordinator.inProgress, isFalse);
  });

  test('poll skips background lifecycle', () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    var fetches = 0;

    await coordinator.poll(
      lifecycleState: 'paused',
      fetchStatus: () async {
        fetches++;
        return tunnelStatusFixture(state: TunnelLifecycleStateView.running);
      },
      isActive: () => true,
      currentStatus: () => _unchangedPollStatusOwner,
      currentOperation: () => const UiOperationState.idle(),
      applyStatusUpdate: (_) {},
      applyOperation: (_) {},
      stopPolling: () {},
    );

    expect(fetches, 0);
    expect(coordinator.inProgress, isFalse);
  });

  test('poll applies fetched status when active and resumed', () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    final updates = <TunnelActionStateUpdate>[];

    await coordinator.poll(
      lifecycleState: 'resumed',
      fetchStatus: () async {
        expect(coordinator.inProgress, isTrue);
        return tunnelStatusFixture(state: TunnelLifecycleStateView.running);
      },
      isActive: () => true,
      currentStatus: () => _unchangedPollStatusOwner,
      currentOperation: () => const UiOperationState.idle(),
      applyStatusUpdate: updates.add,
      applyOperation: (_) => fail('poll success should not apply operation'),
      stopPolling: () => fail('poll success should not stop polling'),
    );

    expect(updates, hasLength(1));
    expect(
      updates.single.status.lifecycle.state,
      TunnelLifecycleStateView.running,
    );
    expect(coordinator.inProgress, isFalse);
  });

  test('poll propagates publication failure instead of mapping a bridge error',
      () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    final publicationError = StateError('status publication failed');
    var operationApplies = 0;

    await expectLater(
      coordinator.poll(
        lifecycleState: 'resumed',
        fetchStatus: () async =>
            tunnelStatusFixture(state: TunnelLifecycleStateView.running),
        isActive: () => true,
        currentStatus: () => _unchangedPollStatusOwner,
        currentOperation: () => const UiOperationState.idle(),
        applyStatusUpdate: (_) => throw publicationError,
        applyOperation: (_) => operationApplies += 1,
        stopPolling: () {},
      ),
      throwsA(same(publicationError)),
    );

    expect(operationApplies, 0);
    expect(coordinator.inProgress, isFalse);
  });

  test('fresh sync retained behind an active poll wins exactly once', () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    final pollResponse = Completer<TunnelStatusView>();
    var currentStatus = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
    );
    var freshFetches = 0;
    final updates = <TunnelActionStateUpdate>[];

    final poll = coordinator.poll(
      lifecycleState: 'resumed',
      fetchStatus: () => pollResponse.future,
      isActive: () => true,
      currentStatus: () => currentStatus,
      currentOperation: () => const UiOperationState.idle(),
      applyStatusUpdate: (update) {
        updates.add(update);
        currentStatus = update.status;
      },
      applyOperation: (_) => fail('stale poll must not apply operation'),
      stopPolling: () => fail('stale poll must not stop polling'),
    );
    await Future<void>.delayed(Duration.zero);

    final fresh = coordinator.sync(
      fetchStatus: () async {
        freshFetches += 1;
        return tunnelStatusFixture(state: TunnelLifecycleStateView.stopped);
      },
      isActive: () => true,
      currentStatus: () => currentStatus,
      applyStatusUpdate: (update) {
        updates.add(update);
        currentStatus = update.status;
      },
      ensureFreshAfterActive: true,
    );
    expect(freshFetches, 0);

    pollResponse.complete(
      tunnelStatusFixture(state: TunnelLifecycleStateView.running),
    );
    await Future.wait([poll, fresh]);

    expect(freshFetches, 1);
    expect(updates, hasLength(1));
    expect(
      updates.single.status.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );
    expect(
      currentStatus.lifecycle.state,
      TunnelLifecycleStateView.stopped,
    );
  });

  test('late poll success cannot overwrite a newer command status', () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    final response = Completer<TunnelStatusView>();
    final updates = <TunnelActionStateUpdate>[];
    var currentStatus = tunnelStatusFixture(
      state: TunnelLifecycleStateView.running,
    );

    final poll = coordinator.poll(
      lifecycleState: 'resumed',
      fetchStatus: () => response.future,
      isActive: () => true,
      currentStatus: () => currentStatus,
      currentOperation: () => const UiOperationState.idle(),
      applyStatusUpdate: (update) {
        updates.add(update);
        currentStatus = update.status;
      },
      applyOperation: (_) => fail('poll success should not apply operation'),
      stopPolling: () => fail('poll success should not stop polling'),
    );
    await Future<void>.delayed(Duration.zero);

    final newerStatus = tunnelStatusFixture(
      state: TunnelLifecycleStateView.stopped,
    );
    currentStatus = newerStatus;
    response.complete(
      tunnelStatusFixture(state: TunnelLifecycleStateView.running),
    );
    await poll;

    expect(updates, isEmpty);
    expect(currentStatus, same(newerStatus));
  });

  test('poll maps failures to bridge error without ending owner leases',
      () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    UiOperationState? operation;
    var stopped = false;

    await coordinator.poll(
      lifecycleState: 'resumed',
      fetchStatus: () async => throw StateError('bridge failed'),
      isActive: () => true,
      currentStatus: () => _unchangedPollStatusOwner,
      currentOperation: () => const UiOperationState.idle(),
      applyStatusUpdate: (_) => fail('poll failure should not apply status'),
      applyOperation: (value) => operation = value,
      stopPolling: () => stopped = true,
    );

    expect(operation?.error?.kind, UiMessageKind.bridgeError);
    expect(operation?.error?.detail, contains('bridge failed'));
    expect(stopped, isFalse);
    expect(coordinator.inProgress, isFalse);
  });

  test('late poll failure cannot overwrite a newer operation result', () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    final response = Completer<TunnelStatusView>();
    var operation = const UiOperationState.idle();
    var operationApplies = 0;

    final poll = coordinator.poll(
      lifecycleState: 'resumed',
      fetchStatus: () => response.future,
      isActive: () => true,
      currentStatus: () => _unchangedPollStatusOwner,
      currentOperation: () => operation,
      applyStatusUpdate: (_) => fail('poll failure should not apply status'),
      applyOperation: (value) {
        operationApplies += 1;
        operation = value;
      },
      stopPolling: () => fail('poll failure should not stop polling'),
    );
    await Future<void>.delayed(Duration.zero);

    operation = operation.showNotice(UiMessage.text('newer operation'));
    response.completeError(StateError('old poll failed'));
    await poll;

    expect(operation.notice?.detail, 'newer operation');
    expect(operation.error, isNull);
    expect(operationApplies, 0);
  });

  test('dispose isolates a late poll result even if the caller stays active',
      () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    final response = Completer<TunnelStatusView>();
    var applied = false;

    final poll = coordinator.poll(
      lifecycleState: 'resumed',
      fetchStatus: () => response.future,
      isActive: () => true,
      currentStatus: () => _unchangedPollStatusOwner,
      currentOperation: () => const UiOperationState.idle(),
      applyStatusUpdate: (_) => applied = true,
      applyOperation: (_) => applied = true,
      stopPolling: () {},
    );
    await Future<void>.delayed(Duration.zero);

    coordinator.dispose();
    response.complete(
      tunnelStatusFixture(state: TunnelLifecycleStateView.running),
    );
    await poll;

    expect(applied, isFalse);
    expect(coordinator.inProgress, isFalse);
  });

  test('malformed poll releases only a pending start busy lease', () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    UiOperationState? operation;
    final currentOperation = const UiOperationState.idle().begin(
      busyPhase: 'start_tunnel',
    );

    await coordinator.poll(
      lifecycleState: 'resumed',
      fetchStatus: () async => throw const FormatException(
        'applied artifact snapshot is inconsistent',
      ),
      isActive: () => true,
      currentStatus: () => _unchangedPollStatusOwner,
      currentOperation: () => currentOperation,
      applyStatusUpdate: (_) => fail('malformed poll must not apply status'),
      applyOperation: (value) => operation = value,
      stopPolling: () => fail('malformed poll must remain recoverable'),
    );

    expect(operation?.busy, isFalse);
    expect(operation?.busyPhase, isEmpty);
    expect(operation?.error?.kind, UiMessageKind.bridgeError);
    expect(
      operation?.error?.detail,
      contains('applied artifact snapshot is inconsistent'),
    );
  });

  test('malformed poll does not release an unrelated mutation busy lease',
      () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    UiOperationState? operation;
    final currentOperation = const UiOperationState.idle().begin(
      busyPhase: 'stop_tunnel',
    );

    await coordinator.poll(
      lifecycleState: 'resumed',
      fetchStatus: () async => throw const FormatException('malformed'),
      isActive: () => true,
      currentStatus: () => _unchangedPollStatusOwner,
      currentOperation: () => currentOperation,
      applyStatusUpdate: (_) => fail('malformed poll must not apply status'),
      applyOperation: (value) => operation = value,
      stopPolling: () => fail('malformed poll must remain recoverable'),
    );

    expect(operation?.busy, isTrue);
    expect(operation?.busyPhase, 'stop_tunnel');
    expect(operation?.error?.kind, UiMessageKind.bridgeError);
  });

  test('poll ignores success and failure updates after deactivation', () async {
    final coordinator = TunnelStatusRefreshCoordinator();
    var active = true;
    var applied = false;
    var stopped = false;

    await coordinator.poll(
      lifecycleState: 'resumed',
      fetchStatus: () async {
        active = false;
        return tunnelStatusFixture(state: TunnelLifecycleStateView.running);
      },
      isActive: () => active,
      currentStatus: () => _unchangedPollStatusOwner,
      currentOperation: () => const UiOperationState.idle(),
      applyStatusUpdate: (_) => applied = true,
      applyOperation: (_) => applied = true,
      stopPolling: () => stopped = true,
    );
    expect(applied, isFalse);
    expect(stopped, isFalse);

    active = true;
    await coordinator.poll(
      lifecycleState: 'resumed',
      fetchStatus: () async {
        active = false;
        throw StateError('late failure');
      },
      isActive: () => active,
      currentStatus: () => _unchangedPollStatusOwner,
      currentOperation: () => const UiOperationState.idle(),
      applyStatusUpdate: (_) => applied = true,
      applyOperation: (_) => applied = true,
      stopPolling: () => stopped = true,
    );

    expect(applied, isFalse);
    expect(stopped, isFalse);
    expect(coordinator.inProgress, isFalse);
  });
}

extension _FutureStatus on TunnelStatusView {
  Future<TunnelStatusView> asFuture() async => this;
}
