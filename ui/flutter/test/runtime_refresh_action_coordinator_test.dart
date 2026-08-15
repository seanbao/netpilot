import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/runtime_observation_snapshot.dart';
import 'package:netpilot/diagnostics/runtime_refresh_action_coordinator.dart';
import 'package:netpilot/diagnostics/runtime_refresh_coordinator.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('exact runtime refresh preserves the Core routing-policy projection',
      () {
    final owner = _owner(revision: 1);
    final baseline = _runtimeConfig('balanced', generation: 1);

    final merged = mergeExactRuntimeEvidenceSnapshots(
      config: baseline,
      owner: owner,
      observationSnapshot: _observationSnapshotAt(owner, _version(1)),
      metricSampleSnapshot: _metricSampleSnapshotAt(owner, _version(1)),
    );

    expect(merged.routingPolicy, same(baseline.routingPolicy));
    expect(merged.routingPolicy?.builtIn?.id, 'smart-balanced-v1');
  });

  test('exact evidence rejects newer OP128 even when OP127 equals OP110', () {
    final owner = _owner(revision: 1);
    final baseline = _runtimeConfig('V1', generation: 1);

    expect(
      () => mergeExactRuntimeEvidenceSnapshots(
        config: baseline,
        owner: owner,
        observationSnapshot: _observationSnapshotAt(owner, _version(1)),
        metricSampleSnapshot: _metricSampleSnapshotAt(owner, _version(2)),
      ),
      throwsA(
        isA<RuntimeSnapshotStateVersionMismatch>()
            .having((error) => error.partition, 'partition', 'OP128')
            .having((error) => error.baseline, 'baseline', _version(1))
            .having((error) => error.snapshot, 'snapshot', _version(2)),
      ),
    );
  });

  test('forced refresh loads preview config, applies workspace, and repaints',
      () async {
    final calls = <String>[];
    final refreshedAt = DateTime(2026, 7, 8, 10, 30);
    var workspace = _workspace('profile-a');
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) async {
        calls.add('load:$profileId:preview=$preview');
        return _runtimeConfig('loaded');
      },
      now: () => refreshedAt,
    );
    DateTime? appliedAt;

    await coordinator.refresh(
      force: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'paused',
      tabIndex: () => 0,
      tunnelState: () => TunnelLifecycleStateView.stopped,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (next, timestamp) {
        calls.add('apply:${next.runtimeConfig?.runtimePolicy.strategy}');
        workspace = next;
        appliedAt = timestamp;
      },
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );

    expect(calls, const [
      'notify',
      'load:profile-a:preview=true',
      'apply:loaded',
      'notify',
    ]);
    expect(appliedAt, refreshedAt);
  });

  test('workspace publication failure is not mapped as runtime read failure',
      () async {
    final refresh = RuntimeRefreshCoordinator();
    final publicationError = StateError('runtime workspace publication failed');
    var workspace = _workspace('profile-a');
    var operationApplies = 0;
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: refresh,
      loadRuntimeConfig: (profileId, {required preview}) async =>
          _runtimeConfig('loaded'),
    );

    await expectLater(
      coordinator.refresh(
        force: true,
        currentProfile: () => workspace.profile,
        lifecycleState: () => 'paused',
        tabIndex: () => 0,
        tunnelState: () => TunnelLifecycleStateView.stopped,
        isActive: () => true,
        currentWorkspace: () => workspace,
        currentOperation: () => const UiOperationState.idle(),
        applyWorkspace: (_, __) => throw publicationError,
        applyOperation: (_) => operationApplies += 1,
        notifyUi: () {},
      ),
      throwsA(same(publicationError)),
    );

    expect(operationApplies, 0);
    expect(refresh.inProgress, isFalse);
  });

  test('post-begin evidence owner failure releases the refresh lease',
      () async {
    final refresh = RuntimeRefreshCoordinator();
    final captureError = StateError('runtime evidence owner capture failed');
    final workspace = _workspace('profile-a');
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: refresh,
      loadRuntimeConfig: (profileId, {required preview}) async =>
          _runtimeConfig('unused'),
      currentEvidenceOwner: () => throw captureError,
    );
    Future<void>? pending;
    Object? synchronousError;

    try {
      pending = coordinator.refresh(
        force: true,
        currentProfile: () => workspace.profile,
        lifecycleState: () => 'paused',
        tabIndex: () => 0,
        tunnelState: () => TunnelLifecycleStateView.stopped,
        isActive: () => true,
        currentWorkspace: () => workspace,
        currentOperation: () => const UiOperationState.idle(),
        applyWorkspace: (_, __) => fail('capture failure must not publish'),
        applyOperation: (_) => fail('capture failure is not a read failure'),
        notifyUi: () {},
      );
    } catch (error) {
      synchronousError = error;
    }

    expect(synchronousError, isNull);
    await expectLater(pending!, throwsA(same(captureError)));
    expect(refresh.inProgress, isFalse);
  });

  test('start notification failure releases lease without retrying callback',
      () async {
    final refresh = RuntimeRefreshCoordinator();
    final notificationError = StateError('runtime refresh notify failed');
    final workspace = _workspace('profile-a');
    var notifications = 0;
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: refresh,
      loadRuntimeConfig: (profileId, {required preview}) async =>
          _runtimeConfig('unused'),
    );

    await expectLater(
      coordinator.refresh(
        force: true,
        currentProfile: () => workspace.profile,
        lifecycleState: () => 'paused',
        tabIndex: () => 0,
        tunnelState: () => TunnelLifecycleStateView.stopped,
        isActive: () => true,
        currentWorkspace: () => workspace,
        currentOperation: () => const UiOperationState.idle(),
        applyWorkspace: (_, __) => fail('notification failure must not load'),
        applyOperation: (_) => fail('notification failure is not a read error'),
        notifyUi: () {
          notifications += 1;
          if (notifications == 1) {
            throw notificationError;
          }
        },
      ),
      throwsA(same(notificationError)),
    );

    expect(notifications, 1);
    expect(refresh.inProgress, isFalse);
  });

  test('full visible refresh requests non-preview config without repaint',
      () async {
    final calls = <String>[];
    var workspace = _workspace('profile-a');
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) async {
        calls.add('load:$profileId:preview=$preview');
        return _runtimeConfig('full');
      },
      loadRuntimeChangeSnapshot: _emptyChangeSnapshot,
    );

    await coordinator.refresh(
      full: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (next, _) {
        calls.add('apply:${next.runtimeConfig?.runtimePolicy.strategy}');
        workspace = next;
      },
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );

    expect(calls, const [
      'load:profile-a:preview=false',
      'apply:full',
    ]);
  });

  test('full refresh drains the frozen exact owner before publishing',
      () async {
    final calls = <String>[];
    final owner = _owner(revision: 3);
    var workspace = _workspace('profile-a');
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) async {
        calls.add('config:$profileId:preview=$preview');
        return _runtimeConfig('full', generation: 7);
      },
      loadRuntimeObservationSnapshot: (
        requestedOwner, {
        required minimumStateVersion,
      }) async {
        calls.add(
          'snapshot:${requestedOwner.session.revision}:'
          '${minimumStateVersion.generation}',
        );
        return _emptyObservationSnapshot(
          requestedOwner,
          minimumStateVersion: minimumStateVersion,
        );
      },
      loadRuntimeMetricSampleSnapshot: (
        requestedOwner, {
        required minimumStateVersion,
      }) async {
        calls.add('metrics:${minimumStateVersion.generation}');
        return _emptyMetricSampleSnapshot(
          requestedOwner,
          minimumStateVersion: minimumStateVersion,
        );
      },
      loadRuntimeChangeSnapshot: (
        profileId, {
        required minimumStateVersion,
      }) async {
        calls.add('changes:${minimumStateVersion.generation}');
        return _emptyChangeSnapshot(
          profileId,
          minimumStateVersion: minimumStateVersion,
        );
      },
      currentEvidenceOwner: () => owner,
    );

    await coordinator.refresh(
      full: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (next, _) {
        calls.add('apply');
        workspace = next;
      },
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );

    expect(calls, const [
      'config:profile-a:preview=false',
      'snapshot:3:7',
      'metrics:7',
      'changes:7',
      'apply',
    ]);
    expect(
      workspace.runtimeConfig?.observationCoverage.isExactOwnerSnapshot,
      isTrue,
    );
    expect(workspace.runtimeConfig?.observationCoverage.owner, owner);
    expect(
      workspace.runtimeConfig?.metricSampleCoverage.isExactOwnerSnapshot,
      isTrue,
    );
    expect(
      workspace.runtimeConfig?.changeHistoryCoverage.isExactProfileSnapshot,
      isTrue,
    );
  });

  test('full refresh retries one incoherent group and publishes only V2',
      () async {
    final calls = <String>[];
    final owner = _owner(revision: 2);
    var baselineReads = 0;
    var workspace = _workspace('profile-a');
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) async {
        baselineReads += 1;
        calls.add('config:$baselineReads');
        return _runtimeConfig(
          'full-v$baselineReads',
          generation: baselineReads,
        );
      },
      loadRuntimeObservationSnapshot: (
        requestedOwner, {
        required minimumStateVersion,
      }) async {
        calls.add('observations:${minimumStateVersion.generation}');
        final version = baselineReads == 1 ? _version(2) : minimumStateVersion;
        return _observationSnapshotAt(requestedOwner, version);
      },
      loadRuntimeMetricSampleSnapshot: (
        requestedOwner, {
        required minimumStateVersion,
      }) async {
        calls.add('metrics:${minimumStateVersion.generation}');
        return _metricSampleSnapshotAt(
          requestedOwner,
          minimumStateVersion,
        );
      },
      loadRuntimeChangeSnapshot: (
        profileId, {
        required minimumStateVersion,
      }) async {
        calls.add('changes:${minimumStateVersion.generation}');
        return _changeSnapshotAt(profileId, minimumStateVersion);
      },
      currentEvidenceOwner: () => owner,
    );

    await coordinator.refresh(
      full: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (next, _) {
        calls.add('apply');
        workspace = next;
      },
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );

    expect(calls, const [
      'config:1',
      'observations:1',
      'metrics:1',
      'changes:1',
      'config:2',
      'observations:2',
      'metrics:2',
      'changes:2',
      'apply',
    ]);
    expect(workspace.runtimeConfig?.stateVersion, _version(2));
    expect(workspace.runtimeConfig?.runtimePolicy.strategy, 'full-v2');
    expect(
      workspace.runtimeConfig?.observationCoverage.snapshotStateVersion,
      _version(2),
    );
    expect(
      workspace.runtimeConfig?.metricSampleCoverage.snapshotStateVersion,
      _version(2),
    );
    expect(
      workspace.runtimeConfig?.changeHistoryCoverage.snapshotStateVersion,
      _version(2),
    );
  });

  test('full refresh never combines V1 V2 V3 V4 after retry exhaustion',
      () async {
    final calls = <String>[];
    final owner = _owner(revision: 1);
    var operation = const UiOperationState.idle();
    final original = _runtimeConfig('original', generation: 5);
    var workspace = _workspace('profile-a', runtimeConfig: original);
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) async {
        calls.add('config');
        return _runtimeConfig('V1', generation: 1);
      },
      loadRuntimeObservationSnapshot: (
        requestedOwner, {
        required minimumStateVersion,
      }) async {
        calls.add('observations');
        return _observationSnapshotAt(requestedOwner, _version(2));
      },
      loadRuntimeMetricSampleSnapshot: (
        requestedOwner, {
        required minimumStateVersion,
      }) async {
        calls.add('metrics');
        return _metricSampleSnapshotAt(requestedOwner, _version(3));
      },
      loadRuntimeChangeSnapshot: (
        profileId, {
        required minimumStateVersion,
      }) async {
        calls.add('changes');
        return _changeSnapshotAt(profileId, _version(4));
      },
      currentEvidenceOwner: () => owner,
    );

    await coordinator.refresh(
      force: true,
      full: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => operation,
      applyWorkspace: (next, _) {
        calls.add('apply');
        workspace = next;
      },
      applyOperation: (next) {
        calls.add('error');
        operation = next;
      },
      notifyUi: () => calls.add('notify'),
    );

    expect(calls.where((call) => call == 'config'), hasLength(2));
    expect(calls.where((call) => call == 'observations'), hasLength(2));
    expect(calls.where((call) => call == 'metrics'), hasLength(2));
    expect(calls.where((call) => call == 'changes'), hasLength(2));
    expect(calls, isNot(contains('apply')));
    expect(workspace.runtimeConfig, same(original));
    expect(operation.error?.detail, contains('OP127='));
    expect(operation.error?.detail, contains('OP110='));
  });

  test('OP129 mismatch falls back independently after one group retry',
      () async {
    final calls = <String>[];
    final owner = _owner(revision: 1);
    var workspace = _workspace('profile-a');
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) async {
        calls.add('config');
        return _runtimeConfig('V1', generation: 1);
      },
      loadRuntimeObservationSnapshot: (
        requestedOwner, {
        required minimumStateVersion,
      }) async {
        calls.add('observations');
        return _observationSnapshotAt(
          requestedOwner,
          minimumStateVersion,
        );
      },
      loadRuntimeMetricSampleSnapshot: (
        requestedOwner, {
        required minimumStateVersion,
      }) async {
        calls.add('metrics');
        return _metricSampleSnapshotAt(
          requestedOwner,
          minimumStateVersion,
        );
      },
      loadRuntimeChangeSnapshot: (
        profileId, {
        required minimumStateVersion,
      }) async {
        calls.add('changes');
        return _changeSnapshotAt(profileId, _version(2));
      },
      currentEvidenceOwner: () => owner,
    );

    await coordinator.refresh(
      full: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (next, _) {
        calls.add('apply');
        workspace = next;
      },
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );

    expect(calls.where((call) => call == 'config'), hasLength(2));
    expect(calls.where((call) => call == 'observations'), hasLength(2));
    expect(calls.where((call) => call == 'metrics'), hasLength(2));
    expect(calls.where((call) => call == 'changes'), hasLength(2));
    expect(calls.where((call) => call == 'apply'), hasLength(1));
    expect(
      workspace.runtimeConfig?.observationCoverage.isExactOwnerSnapshot,
      isTrue,
    );
    expect(
      workspace.runtimeConfig?.metricSampleCoverage.isExactOwnerSnapshot,
      isTrue,
    );
    expect(
      workspace.runtimeConfig?.changeHistoryCoverage.isExactProfileSnapshot,
      isFalse,
    );
  });

  test('full refresh never publishes bounded data when exact drain fails',
      () async {
    final calls = <String>[];
    final owner = _owner(revision: 3);
    var operation = const UiOperationState.idle();
    final original = _runtimeConfig('original', generation: 6);
    var workspace = _workspace('profile-a', runtimeConfig: original);
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) async {
        calls.add('config');
        return _runtimeConfig('bounded', generation: 7);
      },
      loadRuntimeObservationSnapshot: (
        requestedOwner, {
        required minimumStateVersion,
      }) async {
        calls.add('snapshot');
        throw StateError('OP127 unavailable');
      },
      loadRuntimeMetricSampleSnapshot: _emptyMetricSampleSnapshot,
      loadRuntimeChangeSnapshot: _emptyChangeSnapshot,
      currentEvidenceOwner: () => owner,
    );

    await coordinator.refresh(
      force: true,
      full: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => operation,
      applyWorkspace: (next, _) {
        calls.add('apply');
        workspace = next;
      },
      applyOperation: (next) {
        calls.add('error');
        operation = next;
      },
      notifyUi: () => calls.add('notify'),
    );

    expect(calls, const ['notify', 'config', 'snapshot', 'error', 'notify']);
    expect(workspace.runtimeConfig, same(original));
    expect(operation.error?.detail, contains('OP127 unavailable'));
  });

  test('skips missing profile and hidden periodic refresh before loading',
      () async {
    final calls = <String>[];
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) async {
        calls.add('load:$profileId');
        return _runtimeConfig('unexpected');
      },
    );

    await coordinator.refresh(
      force: true,
      currentProfile: () => null,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => const ProfileWorkspaceSnapshot.empty(),
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (_, __) => calls.add('apply'),
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );

    await coordinator.refresh(
      currentProfile: () => _profile('profile-a'),
      lifecycleState: () => 'resumed',
      tabIndex: () => 0,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => _workspace('profile-a'),
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (_, __) => calls.add('apply'),
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );

    expect(calls, isEmpty);
  });

  test('suppresses duplicate refresh while one load is in progress', () async {
    final calls = <String>[];
    final loadCompleter = Completer<RuntimeConfigView>();
    final refresh = RuntimeRefreshCoordinator();
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: refresh,
      loadRuntimeConfig: (profileId, {required preview}) {
        calls.add('load:$profileId');
        return loadCompleter.future;
      },
    );
    var workspace = _workspace('profile-a');

    final first = coordinator.refresh(
      force: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'paused',
      tabIndex: () => 0,
      tunnelState: () => TunnelLifecycleStateView.stopped,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (next, _) {
        calls.add('apply');
        workspace = next;
      },
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );
    await Future<void>.delayed(Duration.zero);

    await coordinator.refresh(
      force: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'paused',
      tabIndex: () => 0,
      tunnelState: () => TunnelLifecycleStateView.stopped,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (_, __) => calls.add('duplicate-apply'),
      applyOperation: (_) => calls.add('duplicate-operation'),
      notifyUi: () => calls.add('duplicate-notify'),
    );

    loadCompleter.complete(_runtimeConfig('loaded'));
    await first;

    expect(calls, const ['notify', 'load:profile-a', 'apply', 'notify']);
    expect(refresh.inProgress, isFalse);
  });

  test('queues full refresh behind preview and discards the preview result',
      () async {
    final calls = <String>[];
    final previewLoad = Completer<RuntimeConfigView>();
    final fullLoad = Completer<RuntimeConfigView>();
    final refresh = RuntimeRefreshCoordinator();
    var evidenceOwner = _owner(revision: 1);
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: refresh,
      loadRuntimeConfig: (profileId, {required preview}) {
        calls.add('load:$profileId:preview=$preview');
        return preview ? previewLoad.future : fullLoad.future;
      },
      loadRuntimeObservationSnapshot: _emptyObservationSnapshot,
      loadRuntimeMetricSampleSnapshot: _emptyMetricSampleSnapshot,
      loadRuntimeChangeSnapshot: _emptyChangeSnapshot,
      currentEvidenceOwner: () => evidenceOwner,
    );
    var workspace = _workspace('profile-a');

    final preview = coordinator.refresh(
      force: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (next, _) {
        calls.add('apply:${next.runtimeConfig?.runtimePolicy.strategy}');
        workspace = next;
      },
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );
    await Future<void>.delayed(Duration.zero);

    final full = coordinator.refresh(
      force: true,
      full: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (next, _) {
        calls.add('apply:${next.runtimeConfig?.runtimePolicy.strategy}');
        workspace = next;
      },
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );
    await Future<void>.delayed(Duration.zero);

    expect(calls, const [
      'notify',
      'load:profile-a:preview=true',
    ]);
    expect(refresh.fullUpgradePending, isTrue);

    evidenceOwner = _owner(revision: 2);
    previewLoad.complete(_runtimeConfig('preview'));
    await preview;
    await Future<void>.delayed(Duration.zero);

    expect(calls, const [
      'notify',
      'load:profile-a:preview=true',
      'notify',
      'notify',
      'load:profile-a:preview=false',
    ]);
    expect(workspace.runtimeConfig, isNull);
    expect(refresh.activeFull, isTrue);

    fullLoad.complete(_runtimeConfig('full'));
    await full;

    expect(
      workspace.runtimeConfig?.runtimePolicy.strategy,
      'full',
    );
    expect(calls, const [
      'notify',
      'load:profile-a:preview=true',
      'notify',
      'notify',
      'load:profile-a:preview=false',
      'apply:full',
      'notify',
    ]);
    expect(refresh.inProgress, isFalse);
  });

  test('queued full refresh ORs a later forced request into its UI semantics',
      () async {
    final calls = <String>[];
    final previewLoad = Completer<RuntimeConfigView>();
    final fullLoad = Completer<RuntimeConfigView>();
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) {
        calls.add('load:preview=$preview');
        return preview ? previewLoad.future : fullLoad.future;
      },
      loadRuntimeChangeSnapshot: _emptyChangeSnapshot,
    );
    var workspace = _workspace('profile-a');

    final preview = coordinator.refresh(
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (next, _) {
        calls.add('apply:${next.runtimeConfig?.runtimePolicy.strategy}');
        workspace = next;
      },
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );
    await Future<void>.delayed(Duration.zero);

    final periodicFull = coordinator.refresh(
      full: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (next, _) => workspace = next,
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );
    final forcedFull = coordinator.refresh(
      force: true,
      full: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (next, _) => workspace = next,
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );

    previewLoad.complete(_runtimeConfig('preview'));
    await preview;
    await Future<void>.delayed(Duration.zero);

    expect(calls, const [
      'load:preview=true',
      'notify',
      'load:preview=false',
    ]);

    fullLoad.complete(_runtimeConfig('full'));
    await Future.wait([periodicFull, forcedFull]);

    expect(workspace.runtimeConfig?.runtimePolicy.strategy, 'full');
    expect(calls, const [
      'load:preview=true',
      'notify',
      'load:preview=false',
      'notify',
    ]);
  });

  test('rejects an older same-profile snapshot after a runtime mutation',
      () async {
    final calls = <String>[];
    final load = Completer<RuntimeConfigView>();
    var workspace = _workspace(
      'profile-a',
      runtimeConfig: _runtimeConfig('before-clear', generation: 1),
    );
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) {
        calls.add('load:$profileId');
        return load.future;
      },
    );

    final request = coordinator.refresh(
      force: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (next, _) {
        calls.add('apply');
        workspace = next;
      },
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );
    await Future<void>.delayed(Duration.zero);

    workspace = workspace.updateRuntimeConfig(
      _runtimeConfig('after-clear', generation: 2),
    );
    load.complete(_runtimeConfig('stale-before-clear', generation: 1));
    await request;

    expect(workspace.runtimeConfig?.runtimePolicy.strategy, 'after-clear');
    expect(workspace.runtimeConfig?.stateVersion.generation, 2);
    expect(calls, const ['notify', 'load:profile-a', 'notify']);
  });

  test('rejects a refresh when the same profile starts a new tunnel owner',
      () async {
    final calls = <String>[];
    final load = Completer<RuntimeConfigView>();
    var evidenceOwner = _owner(revision: 1);
    var workspace = _workspace(
      'profile-a',
      runtimeConfig: _runtimeConfig('owner-a', generation: 1),
    );
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) {
        calls.add('load:$profileId');
        return load.future;
      },
      currentEvidenceOwner: () => evidenceOwner,
    );

    final request = coordinator.refresh(
      force: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (next, _) {
        calls.add('apply');
        workspace = next;
      },
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );
    await Future<void>.delayed(Duration.zero);

    evidenceOwner = _owner(revision: 2);
    load.complete(_runtimeConfig('owner-a-stale', generation: 2));
    await request;

    expect(workspace.runtimeConfig?.runtimePolicy.strategy, 'owner-a');
    expect(calls, const ['notify', 'load:profile-a', 'notify']);
  });

  test('rejects a stale failure after a same-profile runtime mutation',
      () async {
    final calls = <String>[];
    final load = Completer<RuntimeConfigView>();
    var operation = const UiOperationState.idle();
    var workspace = _workspace(
      'profile-a',
      runtimeConfig: _runtimeConfig('before-mutation', generation: 1),
    );
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) {
        calls.add('load:$profileId');
        return load.future;
      },
    );

    final request = coordinator.refresh(
      force: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => operation,
      applyWorkspace: (_, __) => calls.add('apply'),
      applyOperation: (next) {
        calls.add('operation');
        operation = next;
      },
      notifyUi: () => calls.add('notify'),
    );
    await Future<void>.delayed(Duration.zero);

    workspace = workspace.updateRuntimeConfig(
      _runtimeConfig('after-mutation', generation: 2),
    );
    load.completeError(StateError('stale load failed'));
    await request;

    expect(operation.error, isNull);
    expect(calls, const ['notify', 'load:profile-a', 'notify']);
  });

  test('late forced refresh failure cannot overwrite newer operation',
      () async {
    final calls = <String>[];
    final load = Completer<RuntimeConfigView>();
    var operation = const UiOperationState.idle();
    final workspace = _workspace('profile-a');
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) {
        calls.add('load:$profileId');
        return load.future;
      },
    );

    final request = coordinator.refresh(
      force: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => operation,
      applyWorkspace: (_, __) => calls.add('apply'),
      applyOperation: (next) {
        calls.add('operation:${next.error?.kind.name}');
        operation = next;
      },
      notifyUi: () => calls.add('notify'),
    );
    await Future<void>.delayed(Duration.zero);

    operation = operation.showNotice(UiMessage.text('newer operation'));
    load.completeError(StateError('old refresh failed'));
    await request;

    expect(operation.notice?.detail, 'newer operation');
    expect(operation.error, isNull);
    expect(calls, const ['notify', 'load:profile-a', 'notify']);
  });

  test('ignores stale result when active profile changes before apply',
      () async {
    final calls = <String>[];
    var workspace = _workspace('profile-a');
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) async {
        calls.add('load:$profileId');
        workspace = _workspace('profile-b');
        return _runtimeConfig('stale');
      },
    );

    await coordinator.refresh(
      force: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'paused',
      tabIndex: () => 0,
      tunnelState: () => TunnelLifecycleStateView.stopped,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (_, __) => calls.add('apply'),
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );

    expect(calls, const ['notify', 'load:profile-a', 'notify']);
    expect(workspace.profile?.id, 'profile-b');
  });

  test('forced failure applies bridge error while periodic failure stays quiet',
      () async {
    final calls = <String>[];
    var operation = const UiOperationState.idle();
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: RuntimeRefreshCoordinator(),
      loadRuntimeConfig: (profileId, {required preview}) async {
        calls.add('load:$profileId');
        throw StateError('runtime offline');
      },
    );
    final workspace = _workspace('profile-a');

    await coordinator.refresh(
      force: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'paused',
      tabIndex: () => 0,
      tunnelState: () => TunnelLifecycleStateView.stopped,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => operation,
      applyWorkspace: (_, __) => calls.add('apply-forced'),
      applyOperation: (next) {
        calls.add('operation:${next.error?.kind.name}');
        operation = next;
      },
      notifyUi: () => calls.add('notify'),
    );

    await coordinator.refresh(
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => operation,
      applyWorkspace: (_, __) => calls.add('apply-periodic'),
      applyOperation: (_) => calls.add('operation-periodic'),
      notifyUi: () => calls.add('notify-periodic'),
    );

    expect(calls, const [
      'notify',
      'load:profile-a',
      'operation:bridgeError',
      'notify',
      'load:profile-a',
    ]);
    expect(operation.error?.detail, contains('runtime offline'));
  });

  test(
      'superseded preview timeout releases its lease and runs queued full refresh',
      () async {
    final refresh = RuntimeRefreshCoordinator();
    final neverCompletes = Completer<RuntimeConfigView>();
    var workspace = _workspace('profile-a');
    var operation = const UiOperationState.idle();
    final calls = <String>[];
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: refresh,
      previewRefreshTimeout: const Duration(milliseconds: 10),
      fullRefreshTimeout: const Duration(seconds: 1),
      loadRuntimeConfig: (profileId, {required preview}) {
        calls.add('load:preview=$preview');
        if (preview) {
          return neverCompletes.future;
        }
        return Future.value(_runtimeConfig('full-after-timeout'));
      },
      loadRuntimeChangeSnapshot: _emptyChangeSnapshot,
    );

    final preview = coordinator.refresh(
      force: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => 0,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => operation,
      applyWorkspace: (next, _) => workspace = next,
      applyOperation: (next) => operation = next,
      notifyUi: () {},
    );
    await Future<void>.delayed(Duration.zero);
    final full = coordinator.refresh(
      force: true,
      full: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => operation,
      applyWorkspace: (next, _) => workspace = next,
      applyOperation: (next) => operation = next,
      notifyUi: () {},
    );

    await Future.wait<void>([preview, full]);

    expect(calls, const ['load:preview=true', 'load:preview=false']);
    expect(
        workspace.runtimeConfig?.runtimePolicy.strategy, 'full-after-timeout');
    expect(operation.error, isNull);
    expect(refresh.inProgress, isFalse);
  });

  test('full refresh timeout releases its lease and exposes a bounded error',
      () async {
    final refresh = RuntimeRefreshCoordinator();
    final neverCompletes = Completer<RuntimeConfigView>();
    final workspace = _workspace('profile-a');
    var operation = const UiOperationState.idle();
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: refresh,
      previewRefreshTimeout: const Duration(seconds: 1),
      fullRefreshTimeout: const Duration(milliseconds: 10),
      loadRuntimeConfig: (profileId, {required preview}) =>
          neverCompletes.future,
      loadRuntimeChangeSnapshot: _emptyChangeSnapshot,
    );

    await coordinator.refresh(
      force: true,
      full: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'resumed',
      tabIndex: () => HomeRoute.advancedDiagnostics.index,
      tunnelState: () => TunnelLifecycleStateView.running,
      isActive: () => true,
      currentWorkspace: () => workspace,
      currentOperation: () => operation,
      applyWorkspace: (_, __) => fail('timed-out refresh must not publish'),
      applyOperation: (next) => operation = next,
      notifyUi: () {},
    );

    expect(operation.error?.kind, UiMessageKind.bridgeError);
    expect(operation.error?.detail, contains('runtime full refresh timed out'));
    expect(refresh.inProgress, isFalse);
  });

  test('inactive page skips load and clears in-progress state', () async {
    final calls = <String>[];
    final refresh = RuntimeRefreshCoordinator();
    final coordinator = RuntimeRefreshActionCoordinator(
      refresh: refresh,
      loadRuntimeConfig: (profileId, {required preview}) async {
        calls.add('load:$profileId');
        return _runtimeConfig('unexpected');
      },
    );
    final workspace = _workspace('profile-a');

    await coordinator.refresh(
      force: true,
      currentProfile: () => workspace.profile,
      lifecycleState: () => 'paused',
      tabIndex: () => 0,
      tunnelState: () => TunnelLifecycleStateView.stopped,
      isActive: () => false,
      currentWorkspace: () => workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyWorkspace: (_, __) => calls.add('apply'),
      applyOperation: (_) => calls.add('operation'),
      notifyUi: () => calls.add('notify'),
    );

    expect(calls, isEmpty);
    expect(refresh.inProgress, isFalse);
  });
}

ProfileWorkspaceSnapshot _workspace(
  String profileId, {
  RuntimeConfigView? runtimeConfig,
}) {
  return ProfileWorkspaceSnapshot(
    profile: _profile(profileId),
    catalog: null,
    runtimeConfig: runtimeConfig,
    compiledPreview: const CompiledProfilePreview.empty(),
    pathProbeResult: null,
  );
}

ProfileView _profile(String id) {
  return ProfileView.fromJson({
    'id': id,
    'source_name': '$id.yaml',
    'config_hash': id,
    'engine': 'mihomo',
  });
}

RuntimeConfigView _runtimeConfig(
  String strategy, {
  int generation = 1,
}) {
  final version = _version(generation);
  final direct = PathRefView(type: 'direct', name: '');
  final policy = RuntimePolicyView(
    enabled: true,
    candidatePaths: [direct],
    strategy: strategy,
    logLevel: 'error',
    cacheTtlSeconds: 604800,
    suspectThreshold: 2,
    probeTimeoutMs: 5000,
    probeExpected: 'auto',
    bandwidthBytes: 512 * 1024,
  );
  return RuntimeConfigView(
    profileId: 'profile-a',
    stateVersion: version,
    runtimePolicy: policy,
    routingPolicy: RoutingPolicyBundleView(
      profileId: 'profile-a',
      mode: RoutingPolicyModeView.builtIn,
      builtIn: const BuiltInPolicyRefView(
        id: 'smart-balanced-v1',
        version: 1,
      ),
      runtimePolicy: policy,
      dynamicRulesEnabled: true,
      policySha256:
          'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
      resolvedProfileContentSha256:
          'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
      compatibility: RoutingPolicyCompatibilityView.applicable,
      issues: const [],
      migrationState: RoutingPolicyMigrationStateView.adopted,
    ),
    availablePaths: [direct],
    ruleOverlays: const [],
    decisionCache: const [],
    observations: const [],
    observationTotal: 0,
    metricSamples: const [],
    metricSampleTotal: 0,
  );
}

CoreStateVersionView _version(int generation) => CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    );

RuntimeEvidenceOwner _owner({required int revision}) => RuntimeEvidenceOwner(
      profileId: 'profile-a',
      session: TunnelSessionCursorView(
        opaqueId:
            'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        generation: revision,
        revision: revision,
        updatedAt: revision,
      ),
      artifact: TunnelArtifactIdentityView(
        configSha256:
            'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        sourceStateVersion: CoreStateVersionView(
          lineage: 's1:11111111111111111111111111111111',
          generation: revision,
        ),
        smartRouting: true,
      ),
    );

Future<RuntimeObservationSnapshotView> _emptyObservationSnapshot(
  RuntimeEvidenceOwner owner, {
  required CoreStateVersionView minimumStateVersion,
}) async =>
    _observationSnapshotAt(owner, minimumStateVersion);

RuntimeObservationSnapshotView _observationSnapshotAt(
  RuntimeEvidenceOwner owner,
  CoreStateVersionView stateVersion,
) =>
    RuntimeObservationSnapshotView(
      owner: owner,
      observations: const [],
      coverage: RuntimeObservationCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: 0,
        sourceTotal: 0,
        matchedRetainedTotal: 0,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: stateVersion,
        snapshotId: 'ros1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
        snapshotAt: 1,
        pageCount: 1,
      ),
    );

Future<RuntimeMetricSampleSnapshotView> _emptyMetricSampleSnapshot(
  RuntimeEvidenceOwner owner, {
  required CoreStateVersionView minimumStateVersion,
}) async =>
    _metricSampleSnapshotAt(owner, minimumStateVersion);

RuntimeMetricSampleSnapshotView _metricSampleSnapshotAt(
  RuntimeEvidenceOwner owner,
  CoreStateVersionView stateVersion,
) =>
    RuntimeMetricSampleSnapshotView(
      owner: owner,
      samples: const [],
      coverage: RuntimeMetricSampleCoverageView.exactOwnerSnapshot(
        owner: owner,
        returnedCount: 0,
        sourceTotal: 0,
        matchedRetainedTotal: 0,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: stateVersion,
        snapshotId: 'rms1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
        snapshotAt: 1,
        pageCount: 1,
      ),
    );

Future<RuntimeChangeSnapshotView> _emptyChangeSnapshot(
  String profileId, {
  required CoreStateVersionView minimumStateVersion,
}) async =>
    _changeSnapshotAt(profileId, minimumStateVersion);

RuntimeChangeSnapshotView _changeSnapshotAt(
  String profileId,
  CoreStateVersionView stateVersion,
) =>
    RuntimeChangeSnapshotView(
      profileId: profileId,
      changes: const [],
      coverage: RuntimeChangeCoverageView.exactProfileSnapshot(
        profileId: profileId,
        returnedCount: 0,
        sourceTotal: 0,
        drainComplete: true,
        retentionSaturated: false,
        snapshotStateVersion: stateVersion,
        snapshotId: 'rcs1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
        snapshotAt: 1,
        pageCount: 1,
      ),
    );
