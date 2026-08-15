import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/notification_permission_sync_coordinator.dart';

void main() {
  test('loads and applies notification permission status', () async {
    final coordinator = NotificationPermissionSyncCoordinator();
    NotificationPermissionView? applied;

    await coordinator.sync(
      loadStatus: () async {
        expect(coordinator.inProgress, isTrue);
        return _permission(granted: true);
      },
      isActive: () => true,
      applyPermission: (permission) => applied = permission,
    );

    expect(applied?.granted, isTrue);
    expect(coordinator.inProgress, isFalse);
  });

  test('suppresses duplicate sync while one is active', () async {
    final coordinator = NotificationPermissionSyncCoordinator();
    final completer = Completer<NotificationPermissionView>();
    var loads = 0;
    var applies = 0;

    final first = coordinator.sync(
      loadStatus: () {
        loads++;
        return completer.future;
      },
      isActive: () => true,
      applyPermission: (_) => applies++,
    );
    await coordinator.sync(
      loadStatus: () {
        loads++;
        return _permission(granted: false).asFuture();
      },
      isActive: () => true,
      applyPermission: (_) => applies++,
    );
    completer.complete(_permission(granted: true));
    await first;

    expect(loads, 1);
    expect(applies, 1);
    expect(coordinator.inProgress, isFalse);
  });

  test('fresh sync intent is retained behind an older active read', () async {
    final coordinator = NotificationPermissionSyncCoordinator();
    final staleStatus = Completer<NotificationPermissionView>();
    final applied = <NotificationPermissionView>[];
    var loads = 0;

    final older = coordinator.sync(
      loadStatus: () {
        loads += 1;
        return staleStatus.future;
      },
      isActive: () => true,
      applyPermission: applied.add,
    );
    await Future<void>.delayed(Duration.zero);
    final fresh = coordinator.sync(
      loadStatus: () async {
        loads += 1;
        return _permission(granted: true);
      },
      isActive: () => true,
      applyPermission: applied.add,
      ensureFreshAfterActive: true,
    );
    expect(loads, 1);

    staleStatus.complete(_permission(granted: false));
    await Future.wait([older, fresh]);

    expect(loads, 2);
    expect(applied, hasLength(1));
    expect(applied.single.granted, isTrue);
    expect(coordinator.inProgress, isFalse);
  });

  test('swallows preflight failures', () async {
    final coordinator = NotificationPermissionSyncCoordinator();
    var applied = false;

    await coordinator.sync(
      loadStatus: () async => throw StateError('permission unavailable'),
      isActive: () => true,
      applyPermission: (_) => applied = true,
    );

    expect(applied, isFalse);
    expect(coordinator.inProgress, isFalse);
  });

  test('does not swallow permission publication failure', () async {
    final coordinator = NotificationPermissionSyncCoordinator();
    final publicationError = StateError('permission publication failed');

    await expectLater(
      coordinator.sync(
        loadStatus: () async => _permission(granted: true),
        isActive: () => true,
        applyPermission: (_) => throw publicationError,
      ),
      throwsA(same(publicationError)),
    );

    expect(coordinator.inProgress, isFalse);
  });

  test('publication failure still drains the retained fresh read', () async {
    final coordinator = NotificationPermissionSyncCoordinator();
    final publicationError = StateError('permission publication failed');
    final applied = <NotificationPermissionView>[];
    var loads = 0;
    late Future<void> fresh;

    final older = coordinator.sync(
      loadStatus: () async {
        loads += 1;
        return _permission(granted: false);
      },
      isActive: () => true,
      applyPermission: (_) {
        fresh = coordinator.sync(
          loadStatus: () async {
            loads += 1;
            return _permission(granted: true);
          },
          isActive: () => true,
          applyPermission: applied.add,
          ensureFreshAfterActive: true,
        );
        throw publicationError;
      },
    );

    await expectLater(older, throwsA(same(publicationError)));
    await fresh;

    expect(loads, 2);
    expect(applied, hasLength(1));
    expect(applied.single.granted, isTrue);
    expect(coordinator.inProgress, isFalse);
  });

  test('does not apply status after page deactivation', () async {
    final coordinator = NotificationPermissionSyncCoordinator();
    var active = true;
    var applied = false;

    await coordinator.sync(
      loadStatus: () async {
        active = false;
        return _permission(granted: true);
      },
      isActive: () => active,
      applyPermission: (_) => applied = true,
    );

    expect(applied, isFalse);
    expect(coordinator.inProgress, isFalse);
  });

  test('explicit permission result supersedes an older status read', () async {
    final coordinator = NotificationPermissionSyncCoordinator();
    final staleStatus = Completer<NotificationPermissionView>();
    NotificationPermissionView? applied;

    final sync = coordinator.sync(
      loadStatus: () => staleStatus.future,
      isActive: () => true,
      applyPermission: (permission) => applied = permission,
    );
    coordinator.applyExplicitResult(
      permission: _permission(granted: true),
      applyPermission: (permission) => applied = permission,
    );
    staleStatus.complete(_permission(granted: false));
    await sync;

    expect(applied?.granted, isTrue);
    expect(coordinator.inProgress, isFalse);
  });

  test('explicit permission result clears an older retained fresh read',
      () async {
    final coordinator = NotificationPermissionSyncCoordinator();
    final staleStatus = Completer<NotificationPermissionView>();
    NotificationPermissionView? applied;
    var loads = 0;

    final older = coordinator.sync(
      loadStatus: () {
        loads += 1;
        return staleStatus.future;
      },
      isActive: () => true,
      applyPermission: (permission) => applied = permission,
    );
    await Future<void>.delayed(Duration.zero);
    final retained = coordinator.sync(
      loadStatus: () async {
        loads += 1;
        return _permission(granted: false);
      },
      isActive: () => true,
      applyPermission: (permission) => applied = permission,
      ensureFreshAfterActive: true,
    );

    coordinator.applyExplicitResult(
      permission: _permission(granted: true),
      applyPermission: (permission) => applied = permission,
    );
    staleStatus.complete(_permission(granted: false));
    await Future.wait([older, retained]);

    expect(loads, 1);
    expect(applied?.granted, isTrue);
    expect(coordinator.inProgress, isFalse);
  });
}

NotificationPermissionView _permission({required bool granted}) {
  return NotificationPermissionView.fromJson({
    'granted': granted,
    'required': true,
    'requested': true,
  });
}

extension _FuturePermission on NotificationPermissionView {
  Future<NotificationPermissionView> asFuture() async => this;
}
