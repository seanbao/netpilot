import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/tunnel_action_state.dart';
import 'package:netpilot/diagnostics/tunnel_lifecycle.dart';
import 'package:netpilot/diagnostics/tunnel_start_action_coordinator.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

import 'support/tunnel_status_fixtures.dart';

void main() {
  test('prepares, applies permission, starts the saved profile, and applies',
      () async {
    final calls = <String>[];
    final workspace = _workspace('profile-a', strategy: 'current');
    final startUpdate = _startUpdate('profile-a');
    final operation = const UiOperationState.idle().begin();
    final coordinator = _coordinator(
      calls: calls,
      prepareTunnelStart: () async {
        calls.add('prepare');
        return true;
      },
      requestNotificationPermission: ({required current}) async {
        calls.add('permission:busy=${current.busy}');
        return TunnelNotificationPermissionUpdate(
          permission: _permission(granted: true),
          operation: current,
        );
      },
      startSavedProfile: ({
        required profile,
        required smartRouting,
        required tabIndexAfterStart,
      }) async {
        calls.add(
          'start:${profile.id}:smart=$smartRouting:tab=$tabIndexAfterStart',
        );
        return startUpdate;
      },
    );
    TunnelNotificationPermissionUpdate? permissionApplied;
    TunnelActionStateUpdate? startApplied;

    await coordinator.start(
      profile: _profile('profile-a'),
      smartRouting: true,
      tabIndexAfterStart: 2,
      isActive: () => true,
      currentOperation: () => operation,
      currentTabIndex: () => 0,
      currentWorkspace: () => workspace,
      applyPermission: (update) => permissionApplied = update,
      applyStarted: (update) => startApplied = update,
      scheduleNoticeDismiss: () => calls.add('scheduleNoticeDismiss'),
    );

    expect(calls, const [
      'prepare',
      'permission:busy=true',
      'start:profile-a:smart=true:tab=2',
    ]);
    expect(permissionApplied?.permission.granted, isTrue);
    expect(startApplied, same(startUpdate));
  });

  test('schedules notice when notification permission is denied', () async {
    final calls = <String>[];
    final coordinator = _coordinator(
      calls: calls,
      requestNotificationPermission: ({required current}) async {
        calls.add('permission');
        return TunnelNotificationPermissionUpdate(
          permission: _permission(granted: false),
          operation: current.showNotice(
            const UiMessage(UiMessageKind.notificationPermissionDenied),
          ),
          dismissNotice: true,
        );
      },
    );
    TunnelNotificationPermissionUpdate? permissionApplied;

    await coordinator.start(
      profile: _profile('profile-a'),
      smartRouting: false,
      tabIndexAfterStart: 0,
      isActive: () => true,
      currentOperation: () => const UiOperationState.idle(),
      currentTabIndex: () => 0,
      currentWorkspace: () => _workspace('profile-a'),
      applyPermission: (update) => permissionApplied = update,
      applyStarted: (_) => calls.add('applyStarted'),
      scheduleNoticeDismiss: () => calls.add('scheduleNoticeDismiss'),
    );

    expect(calls, const [
      'permission',
      'scheduleNoticeDismiss',
      'start',
      'applyStarted',
    ]);
    expect(permissionApplied?.operation.notice?.kind,
        UiMessageKind.notificationPermissionDenied);
  });

  test(
      'late permission result preserves a newer operation while applying permission',
      () async {
    final calls = <String>[];
    final permissionRequested = Completer<void>();
    final permissionCompletion =
        Completer<TunnelNotificationPermissionUpdate>();
    late UiOperationState permissionOwner;
    final coordinator = _coordinator(
      calls: calls,
      requestNotificationPermission: ({required current}) {
        calls.add('permission');
        permissionOwner = current;
        permissionRequested.complete();
        return permissionCompletion.future;
      },
    );
    var operation = const UiOperationState.idle().begin(
      busyPhase: 'start_tunnel',
    );
    NotificationPermissionView? permissionApplied;
    var dismissals = 0;

    final pending = coordinator.start(
      profile: _profile('profile-a'),
      smartRouting: true,
      tabIndexAfterStart: 0,
      isActive: () => true,
      currentOperation: () => operation,
      currentTabIndex: () => 0,
      currentWorkspace: () => _workspace('profile-a'),
      applyPermission: (update) {
        calls.add('applyPermission');
        permissionApplied = update.permission;
        operation = update.operation;
      },
      applyStarted: (_) => calls.add('applyStarted'),
      scheduleNoticeDismiss: () => dismissals += 1,
    );

    await permissionRequested.future;
    const newerOperation = UiOperationState(
      busy: true,
      busyPhase: 'newer_action',
      error: null,
      notice: UiMessage(UiMessageKind.rawText, 'newer operation'),
    );
    operation = newerOperation;
    permissionCompletion.complete(
      TunnelNotificationPermissionUpdate(
        permission: _permission(granted: false),
        operation: permissionOwner.showNotice(
          const UiMessage(UiMessageKind.notificationPermissionDenied),
        ),
        dismissNotice: true,
      ),
    );
    await pending;

    expect(permissionApplied?.granted, isFalse);
    expect(operation, same(newerOperation));
    expect(dismissals, 0);
    expect(
      calls,
      const ['permission', 'applyPermission', 'start', 'applyStarted'],
    );
  });

  test('stops before permission when tunnel session recovery is cancelled',
      () async {
    final calls = <String>[];
    final coordinator = _coordinator(
      calls: calls,
      prepareTunnelStart: () async {
        calls.add('prepare');
        return false;
      },
    );

    await coordinator.start(
      profile: _profile('profile-a'),
      smartRouting: true,
      tabIndexAfterStart: 0,
      isActive: () => true,
      currentOperation: () => const UiOperationState.idle(),
      currentTabIndex: () => 0,
      currentWorkspace: () => _workspace('profile-a'),
      applyPermission: (_) => calls.add('applyPermission'),
      applyStarted: (_) => calls.add('applyStarted'),
      scheduleNoticeDismiss: () => calls.add('scheduleNoticeDismiss'),
    );

    expect(calls, const ['prepare']);
  });

  test('stops after preparation when page is inactive', () async {
    final calls = <String>[];
    var active = true;
    final coordinator = _coordinator(
      calls: calls,
      prepareTunnelStart: () async {
        calls.add('prepare');
        active = false;
        return true;
      },
    );

    await coordinator.start(
      profile: _profile('profile-a'),
      smartRouting: true,
      tabIndexAfterStart: 0,
      isActive: () => active,
      currentOperation: () => const UiOperationState.idle(),
      currentTabIndex: () => 0,
      currentWorkspace: () => _workspace('profile-a'),
      applyPermission: (_) => calls.add('applyPermission'),
      applyStarted: (_) => calls.add('applyStarted'),
      scheduleNoticeDismiss: () => calls.add('scheduleNoticeDismiss'),
    );

    expect(calls, const ['prepare']);
  });

  test('stops after permission when page is inactive', () async {
    final calls = <String>[];
    var active = true;
    final coordinator = _coordinator(
      calls: calls,
      requestNotificationPermission: ({required current}) async {
        calls.add('permission');
        active = false;
        return TunnelNotificationPermissionUpdate(
          permission: _permission(granted: true),
          operation: current,
        );
      },
    );

    await coordinator.start(
      profile: _profile('profile-a'),
      smartRouting: true,
      tabIndexAfterStart: 0,
      isActive: () => active,
      currentOperation: () => const UiOperationState.idle(),
      currentTabIndex: () => 0,
      currentWorkspace: () => _workspace('profile-a'),
      applyPermission: (_) => calls.add('applyPermission'),
      applyStarted: (_) => calls.add('applyStarted'),
      scheduleNoticeDismiss: () => calls.add('scheduleNoticeDismiss'),
    );

    expect(calls, const ['permission']);
  });

  test('rechecks start authority after waiting for notification permission',
      () async {
    final calls = <String>[];
    final permissionRequested = Completer<void>();
    final releasePermission = Completer<void>();
    var canSubmit = true;
    final coordinator = _coordinator(
      calls: calls,
      requestNotificationPermission: ({required current}) async {
        calls.add('permission');
        permissionRequested.complete();
        await releasePermission.future;
        return TunnelNotificationPermissionUpdate(
          permission: _permission(granted: true),
          operation: current,
        );
      },
    );

    final start = coordinator.start(
      profile: _profile('profile-a'),
      smartRouting: true,
      tabIndexAfterStart: 0,
      isActive: () => true,
      canSubmitStart: () {
        calls.add('canSubmit:$canSubmit');
        return canSubmit;
      },
      currentOperation: () => const UiOperationState.idle(),
      currentTabIndex: () => 0,
      currentWorkspace: () => _workspace('profile-a'),
      applyPermission: (_) => calls.add('applyPermission'),
      applyStarted: (_) => calls.add('applyStarted'),
      scheduleNoticeDismiss: () => calls.add('scheduleNoticeDismiss'),
    );

    await permissionRequested.future;
    canSubmit = false;
    releasePermission.complete();
    await start;

    expect(calls, const ['permission', 'canSubmit:false']);
  });

  test('same profile with an advanced workspace owner cannot submit Start',
      () async {
    final calls = <String>[];
    var workspace = _workspace('profile-a');
    final coordinator = _coordinator(
      calls: calls,
      requestNotificationPermission: ({required current}) async {
        calls.add('permission');
        workspace = _workspace('profile-a', generation: 2);
        return TunnelNotificationPermissionUpdate(
          permission: _permission(granted: true),
          operation: current,
        );
      },
    );

    await coordinator.start(
      profile: _profile('profile-a'),
      smartRouting: true,
      tabIndexAfterStart: 0,
      isActive: () => true,
      currentOperation: () => const UiOperationState.idle(),
      currentTabIndex: () => 0,
      currentWorkspace: () => workspace,
      applyPermission: (_) => calls.add('applyPermission'),
      applyStarted: (_) => calls.add('applyStarted'),
      scheduleNoticeDismiss: () => calls.add('scheduleNoticeDismiss'),
    );

    expect(calls, const ['permission']);
  });

  test('workspace owner matches exact catalog, active ID, and content hash',
      () {
    final current = _workspace('profile-a');
    final owner = TunnelStartWorkspaceOwner.capture(
      current: current,
      requestedProfile: current.profile!,
    );

    expect(owner.matches(current), isTrue);
    expect(
      owner.matches(_workspace('profile-a', generation: 2)),
      isFalse,
    );
    expect(
      owner.matches(_workspace('profile-a', contentMarker: '2')),
      isFalse,
    );
    expect(owner.matches(_workspace('profile-b')), isFalse);
  });

  test(
      'workspace owner advancement during native Start keeps its status result',
      () async {
    final calls = <String>[];
    var workspace = _workspace('profile-a');
    TunnelActionStateUpdate? applied;
    final coordinator = _coordinator(
      calls: calls,
      startSavedProfile: ({
        required profile,
        required smartRouting,
        required tabIndexAfterStart,
      }) async {
        calls.add('start');
        workspace = _workspace('profile-a', generation: 2);
        return tunnelStartActionUpdate(
          status: tunnelStatusFixture(
            state: TunnelLifecycleStateView.running,
          ),
          tabIndexAfterStart: tabIndexAfterStart,
        );
      },
    );

    await coordinator.start(
      profile: _profile('profile-a'),
      smartRouting: true,
      tabIndexAfterStart: 0,
      isActive: () => true,
      currentOperation: () => const UiOperationState.idle(),
      currentTabIndex: () => 0,
      currentWorkspace: () => workspace,
      applyPermission: (_) => calls.add('applyPermission'),
      applyStarted: (update) => applied = update,
      scheduleNoticeDismiss: () => calls.add('scheduleNoticeDismiss'),
    );

    expect(calls, const ['permission', 'applyPermission', 'start']);
    expect(applied, isNotNull);
  });

  test(
      'late native Start result keeps Host authority without reclaiming a newer operation',
      () async {
    final calls = <String>[];
    final startRequested = Completer<void>();
    final startCompletion = Completer<TunnelActionStateUpdate>();
    final coordinator = _coordinator(
      calls: calls,
      startSavedProfile: ({
        required profile,
        required smartRouting,
        required tabIndexAfterStart,
      }) {
        calls.add('start');
        startRequested.complete();
        return startCompletion.future;
      },
    );
    var operation = const UiOperationState.idle().begin(
      busyPhase: 'start_tunnel',
    );
    TunnelActionStateUpdate? applied;

    final pending = coordinator.start(
      profile: _profile('profile-a'),
      smartRouting: true,
      tabIndexAfterStart: 2,
      isActive: () => true,
      currentOperation: () => operation,
      currentTabIndex: () => 0,
      currentWorkspace: () => _workspace('profile-a'),
      applyPermission: (update) {
        calls.add('applyPermission');
        operation = update.operation;
      },
      applyStarted: (update) => applied = update,
      scheduleNoticeDismiss: () => calls.add('scheduleNoticeDismiss'),
    );

    await startRequested.future;
    operation = const UiOperationState(
      busy: true,
      busyPhase: 'newer_action',
      error: null,
      notice: UiMessage(UiMessageKind.rawText, 'newer operation'),
    );
    startCompletion.complete(
      tunnelStartActionUpdate(
        status: tunnelStatusFixture(
          state: TunnelLifecycleStateView.running,
        ),
        tabIndexAfterStart: 2,
      ),
    );
    await pending;

    expect(applied?.status.lifecycle.state, TunnelLifecycleStateView.running);
    expect(applied?.clearPathProbeResult, isTrue);
    expect(applied?.clearStartupSelfTestKey, isTrue);
    expect(applied?.nextTabIndex, isNull);
    expect(calls, const ['permission', 'applyPermission', 'start']);
  });

  test('rejects a different active profile before submitting start', () async {
    final calls = <String>[];
    final coordinator = _coordinator(calls: calls);

    await expectLater(
      coordinator.start(
        profile: _profile('profile-a'),
        smartRouting: true,
        tabIndexAfterStart: 0,
        isActive: () => true,
        currentOperation: () => const UiOperationState.idle(),
        currentTabIndex: () => 0,
        currentWorkspace: () => _workspace('profile-b'),
        applyPermission: (_) => calls.add('applyPermission'),
        applyStarted: (_) => calls.add('applyStarted'),
        scheduleNoticeDismiss: () => calls.add('scheduleNoticeDismiss'),
      ),
      throwsA(
        isA<StateError>().having(
          (error) => error.message,
          'message',
          contains('exact hydrated active profile owner'),
        ),
      ),
    );

    expect(calls, isEmpty);
  });

  test('skips applying start result when page is inactive after native start',
      () async {
    final calls = <String>[];
    var active = true;
    final coordinator = _coordinator(
      calls: calls,
      startSavedProfile: ({
        required profile,
        required smartRouting,
        required tabIndexAfterStart,
      }) async {
        calls.add('start');
        active = false;
        return _startUpdate(profile.id);
      },
    );

    await coordinator.start(
      profile: _profile('profile-a'),
      smartRouting: true,
      tabIndexAfterStart: 0,
      isActive: () => active,
      currentOperation: () => const UiOperationState.idle(),
      currentTabIndex: () => 0,
      currentWorkspace: () => _workspace('profile-a'),
      applyPermission: (_) => calls.add('applyPermission'),
      applyStarted: (_) => calls.add('applyStarted'),
      scheduleNoticeDismiss: () => calls.add('scheduleNoticeDismiss'),
    );

    expect(calls, const ['permission', 'applyPermission', 'start']);
  });
}

TunnelStartActionCoordinator _coordinator({
  List<String>? calls,
  TunnelStartPreparer? prepareTunnelStart,
  TunnelStartNotificationRequester? requestNotificationPermission,
  TunnelStartSavedProfileStarter? startSavedProfile,
}) {
  return TunnelStartActionCoordinator(
    prepareTunnelStart: prepareTunnelStart ?? () async => true,
    requestNotificationPermission: requestNotificationPermission ??
        ({required current}) async {
          calls?.add('permission');
          return TunnelNotificationPermissionUpdate(
            permission: _permission(granted: true),
            operation: current,
          );
        },
    startSavedProfile: startSavedProfile ??
        ({
          required profile,
          required smartRouting,
          required tabIndexAfterStart,
        }) async {
          calls?.add('start');
          return _startUpdate(profile.id);
        },
  );
}

TunnelActionStateUpdate _startUpdate(String profileId) {
  return TunnelActionStateUpdate(
    status: tunnelStatusFixture(state: TunnelLifecycleStateView.running),
    effect: const TunnelStatusEffect.settled(),
  );
}

ProfileWorkspaceSnapshot _workspace(
  String profileId, {
  String strategy = 'balanced',
  int generation = 1,
  String contentMarker = '1',
}) {
  final catalog = ProfileListView(
    activeProfileId: profileId,
    profiles: [_summary(profileId, contentMarker: contentMarker)],
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    ),
  );
  return ProfileWorkspaceSnapshot(
    profile: _profile(profileId, contentMarker: contentMarker),
    catalog: catalog,
    runtimeConfig: _runtimeConfig(strategy),
    compiledPreview: const CompiledProfilePreview.empty(),
    pathProbeResult: null,
  );
}

ProfileSummaryView _summary(
  String id, {
  String contentMarker = '1',
}) {
  return ProfileSummaryView.fromJson({
    'id': id,
    'source_name': '$id.yaml',
    'engine': 'mihomo',
    'config_hash': 'hash-$id',
    'content_size_bytes': 14,
    'content_sha256': List.filled(64, contentMarker).join(),
    'active': true,
  });
}

ProfileView _profile(
  String id, {
  String contentMarker = '1',
}) {
  return ProfileView.fromJson({
    'id': id,
    'source_name': '$id.yaml',
    'config_hash': 'hash-$id',
    'content_sha256': List.filled(64, contentMarker).join(),
  });
}

NotificationPermissionView _permission({required bool granted}) {
  return NotificationPermissionView.fromJson({
    'required': true,
    'requested': !granted,
    'granted': granted,
  });
}

RuntimeConfigView _runtimeConfig(String strategy) {
  return RuntimeConfigView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'runtime_policy': {
      'enabled': true,
      'strategy': strategy,
    },
  });
}
