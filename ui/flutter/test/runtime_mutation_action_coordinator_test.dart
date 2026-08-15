import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';
import 'package:netpilot/rules/runtime_mutation_action_coordinator.dart';
import 'package:netpilot/rules/runtime_mutation_state.dart';

void main() {
  test('marks committed hydration complete only after UI apply succeeds',
      () async {
    final events = <String>[];
    final coordinator = _coordinator(events);

    await coordinator.save(
      action: (_) async {
        events.add('action');
        return _saveUpdate(() => events.add('complete-hydration'));
      },
      isActive: () => true,
      currentWorkspace: _workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyCommit: (_, {required bool ownsOperation}) {},
      applyUpdate: (_) => events.add('apply'),
      scheduleNoticeDismiss: () => events.add('dismiss'),
    );

    expect(events, [
      'run-start',
      'action',
      'apply',
      'complete-hydration',
      'run-end',
    ]);
  });

  test('inactive page retains committed hydration state', () async {
    final events = <String>[];
    final coordinator = _coordinator(events);

    await coordinator.save(
      action: (_) async => _saveUpdate(() => events.add('complete-hydration')),
      isActive: () => false,
      currentWorkspace: _workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyCommit: (_, {required bool ownsOperation}) {},
      applyUpdate: (_) => events.add('apply'),
      scheduleNoticeDismiss: () => events.add('dismiss'),
    );

    expect(events, ['run-start', 'run-end']);
  });

  test('UI apply failure does not mark committed hydration complete', () async {
    final events = <String>[];
    final coordinator = _coordinator(events);
    final error = StateError('apply failed');

    await expectLater(
      coordinator.save(
        action: (_) async =>
            _saveUpdate(() => events.add('complete-hydration')),
        isActive: () => true,
        currentWorkspace: _workspace,
        currentOperation: () => const UiOperationState.idle(),
        applyCommit: (_, {required bool ownsOperation}) {},
        applyUpdate: (_) {
          events.add('apply');
          throw error;
        },
        scheduleNoticeDismiss: () => events.add('dismiss'),
      ),
      throwsA(same(error)),
    );

    expect(events, ['run-start', 'apply']);
  });

  test('null command result has no UI or completion side effect', () async {
    final events = <String>[];
    final coordinator = _coordinator(events);

    await coordinator.save(
      action: (_) async => null,
      isActive: () => true,
      currentWorkspace: _workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyCommit: (_, {required bool ownsOperation}) {},
      applyUpdate: (_) => events.add('apply'),
      scheduleNoticeDismiss: () => events.add('dismiss'),
    );

    expect(events, ['run-start', 'run-end']);
  });

  test('platform reload notice schedules dismissal after completion', () async {
    final events = <String>[];
    final coordinator = _coordinator(events);
    final base = _saveUpdate(() => events.add('complete-hydration'));
    final update = RuntimeConfigMutationSaveUpdate(
      workspace: base.workspace,
      hydratedConfig: base.hydratedConfig,
      uiUpdate: RuntimeMutationUiUpdate.fromRuntimeReload(
        reload: RuntimeReloadView(
          smartRouting: true,
          reloadAttempted: true,
          reloadApplied: true,
          reloadReason: 'applied',
        ),
      ),
      committedVersion: base.committedVersion,
      completeHydration: base.completeHydration,
    );

    await coordinator.save(
      action: (_) async => update,
      isActive: () => true,
      currentWorkspace: _workspace,
      currentOperation: () => const UiOperationState.idle(),
      applyCommit: (_, {required bool ownsOperation}) {},
      applyUpdate: (_) => events.add('apply'),
      scheduleNoticeDismiss: () => events.add('dismiss'),
    );

    expect(events, [
      'run-start',
      'apply',
      'complete-hydration',
      'dismiss',
      'run-end',
    ]);
  });

  test('profile switch discards stale workspace but completes hydration',
      () async {
    final events = <String>[];
    final coordinator = _coordinator(events);
    final update = _saveUpdate(() => events.add('complete-hydration'));

    await coordinator.save(
      action: (_) async => update,
      isActive: () => true,
      currentWorkspace: () => _workspace(profileId: 'profile-b'),
      currentOperation: () => const UiOperationState.idle(),
      applyCommit: (_, {required bool ownsOperation}) {},
      applyUpdate: (_) => events.add('apply'),
      scheduleNoticeDismiss: () => events.add('dismiss'),
    );

    expect(events, [
      'run-start',
      'complete-hydration',
      'run-end',
    ]);
  });

  test(
      'late mutation applies authoritative workspace without replacing newer operation',
      () async {
    final events = <String>[];
    final coordinator = _coordinator(events);
    final result = Completer<RuntimeConfigMutationSaveUpdate?>();
    var operation = const UiOperationState.idle().begin(
      busyPhase: 'runtime_mutation',
    );
    var workspaceApplied = false;
    final base = _saveUpdate(() => events.add('complete-hydration'));
    final update = RuntimeConfigMutationSaveUpdate(
      workspace: base.workspace,
      hydratedConfig: base.hydratedConfig,
      uiUpdate: RuntimeMutationUiUpdate.fromRuntimeReload(
        reload: RuntimeReloadView(
          smartRouting: true,
          reloadAttempted: true,
          reloadApplied: true,
          reloadReason: 'applied',
        ),
      ),
      committedVersion: base.committedVersion,
      completeHydration: base.completeHydration,
    );

    final action = coordinator.save(
      action: (_) => result.future,
      isActive: () => true,
      currentWorkspace: _workspace,
      currentOperation: () => operation,
      applyCommit: (_, {required bool ownsOperation}) {},
      applyUpdate: (value) {
        workspaceApplied = true;
        final notice = value.uiUpdate.notice;
        if (notice != null) {
          operation = operation.showNotice(notice);
        }
      },
      scheduleNoticeDismiss: () => events.add('dismiss'),
    );
    await Future<void>.delayed(Duration.zero);
    final newerOperation = const UiOperationState.idle()
        .begin(busyPhase: 'newer_action')
        .showNotice(UiMessage.text('newer operation'));
    operation = newerOperation;

    result.complete(update);
    await action;

    expect(workspaceApplied, isTrue);
    expect(operation, same(newerOperation));
    expect(events, [
      'run-start',
      'complete-hydration',
      'run-end',
    ]);
  });

  test('commit authority callback identifies a replaced operation owner',
      () async {
    final events = <String>[];
    final coordinator = _coordinator(events);
    final commitGate = Completer<void>();
    var operation = const UiOperationState.idle().begin(
      busyPhase: 'runtime_mutation',
    );
    bool? observedOwnership;

    final action = coordinator.save(
      action: (onCommitted) async {
        await commitGate.future;
        onCommitted(_commit());
        return null;
      },
      isActive: () => true,
      currentWorkspace: _workspace,
      currentOperation: () => operation,
      applyCommit: (_, {required bool ownsOperation}) {
        observedOwnership = ownsOperation;
        events.add('commit');
      },
      applyUpdate: (_) => events.add('apply'),
      scheduleNoticeDismiss: () => events.add('dismiss'),
    );
    await Future<void>.delayed(Duration.zero);
    operation = const UiOperationState.idle().begin(
      busyPhase: 'newer_action',
    );

    commitGate.complete();
    await action;

    expect(observedOwnership, isFalse);
    expect(events, ['run-start', 'commit', 'run-end']);
  });
}

CoreStateVersionView _version(int generation) => CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    );

RuntimeMutationCommit _commit() => RuntimeMutationCommit(
      profileId: 'profile-a',
      stateVersion: _version(7),
      handle: NetPilotMutationHandle(
        common.MutationRef(
          logicalId: 'm1:1000:2000:11111111111111111111111111111111',
          operation: common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
          payloadFingerprint:
              'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
          createdUnixMs: Int64(1000),
          expiresUnixMs: Int64(2000),
        ),
      ),
    );

RuntimeMutationActionCoordinator _coordinator(List<String> events) {
  return RuntimeMutationActionCoordinator(
    runOperation: (action) async {
      events.add('run-start');
      await action();
      events.add('run-end');
    },
  );
}

RuntimeConfigMutationSaveUpdate _saveUpdate(void Function() completeHydration) {
  return RuntimeConfigMutationSaveUpdate.fromHydratedConfig(
    current: _workspace(),
    config: RuntimeConfigView.fromJson({
      'profile_id': 'profile-a',
      'state_version': _version(8).toJson(),
      'runtime_policy': {'enabled': true, 'strategy': 'balanced'},
    }),
    committedVersion: _version(7),
    completeHydration: completeHydration,
  );
}

ProfileWorkspaceSnapshot _workspace({String profileId = 'profile-a'}) {
  return ProfileWorkspaceSnapshot(
    profile: ProfileView.fromJson({
      'id': profileId,
      'source_name': '$profileId.yaml',
      'config_hash': 'hash-$profileId',
    }),
    catalog: null,
    runtimeConfig: null,
    compiledPreview: const CompiledProfilePreview.empty(),
    pathProbeResult: null,
  );
}
