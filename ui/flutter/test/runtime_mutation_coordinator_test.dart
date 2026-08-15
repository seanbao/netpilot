import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';
import 'package:netpilot/rules/runtime_mutation_coordinator.dart';
import 'package:netpilot/rules/runtime_mutation_state.dart';

void main() {
  test('hydrates and correlates compact commit before UI application',
      () async {
    final calls = <String>[];
    final recovery = RuntimeMutationRecoveryCoordinator();
    final coordinator = _coordinator(
      calls: calls,
      recovery: recovery,
      hydrated: _runtimeConfig(generation: 12),
    );
    final intent = _intent('balanced');

    final update = await coordinator.save(
      intent: intent,
      mutation: (_) async {
        calls.add('mutation');
        return _commit(generation: 11);
      },
      onCommitted: (commit) =>
          calls.add('committed:${commit.stateVersion.generation}'),
    );

    expect(calls, [
      'mutation',
      'committed:11',
      'hydrate:profile-a',
    ]);
    expect(update?.workspace.runtimeConfig?.stateVersion, _version(12));
    expect(update?.committedVersion, _version(11));
    expect(recovery.pending, isA<RuntimeCommittedNeedsHydration>());
    update!.completeHydration();
    expect(recovery.pending, isNull);
  });

  test('hydration failure retries only post-commit stages', () async {
    final calls = <String>[];
    final recovery = RuntimeMutationRecoveryCoordinator();
    var hydrationAttempts = 0;
    final coordinator = RuntimeMutationCoordinator(
      current: _workspace,
      recovery: recovery,
      hydrateRuntimeConfig: (profileId) async {
        calls.add('hydrate:$profileId');
        hydrationAttempts += 1;
        if (hydrationAttempts == 1) {
          throw StateError('read failed');
        }
        return _runtimeConfig(generation: 12);
      },
    );
    final intent = _intent('latency_first');
    var mutationCount = 0;

    Future<RuntimeConfigMutationSaveUpdate?> run() => coordinator.save(
          intent: intent,
          mutation: (_) async {
            mutationCount += 1;
            return _commit(generation: 11);
          },
        );

    await expectLater(
        run(), throwsA(isA<RuntimePostCommitHydrationException>()));
    final update = await run();

    expect(mutationCount, 1);
    expect(calls, ['hydrate:profile-a', 'hydrate:profile-a']);
    update!.completeHydration();
    expect(recovery.pending, isNull);
  });

  test('rejects stale or cross-profile hydration without resending mutation',
      () async {
    for (final config in [
      _runtimeConfig(profileId: 'other', generation: 12),
      _runtimeConfig(generation: 10),
    ]) {
      final recovery = RuntimeMutationRecoveryCoordinator();
      var mutationCount = 0;
      final coordinator = _coordinator(
        calls: [],
        recovery: recovery,
        hydrated: config,
      );
      final intent = _intent('manual_order');

      await expectLater(
        coordinator.save(
          intent: intent,
          mutation: (_) async {
            mutationCount += 1;
            return _commit(generation: 11);
          },
        ),
        throwsA(isA<RuntimePostCommitHydrationException>()),
      );
      await expectLater(
        coordinator.save(
          intent: intent,
          mutation: (_) async {
            mutationCount += 1;
            return _commit(generation: 11);
          },
        ),
        throwsA(isA<RuntimePostCommitHydrationException>()),
      );
      expect(mutationCount, 1);
    }
  });

  test('same numeric generation from another lineage cannot hydrate commit',
      () async {
    final recovery = RuntimeMutationRecoveryCoordinator();
    var mutationCount = 0;
    final coordinator = _coordinator(
      calls: [],
      recovery: recovery,
      hydrated: _runtimeConfig(
        generation: 11,
        lineage: 's1:22222222222222222222222222222222',
      ),
    );
    final intent = _intent('sticky');

    Future<RuntimeConfigMutationSaveUpdate?> run() => coordinator.save(
          intent: intent,
          mutation: (_) async {
            mutationCount += 1;
            return _commit(generation: 11);
          },
        );

    await expectLater(
      run(),
      throwsA(
        isA<RuntimePostCommitHydrationException>().having(
          (error) => error.cause.toString(),
          'cause',
          contains('lineage'),
        ),
      ),
    );
    await expectLater(
        run(), throwsA(isA<RuntimePostCommitHydrationException>()));
    expect(mutationCount, 1);
  });

  test('profile switch after commit discards hydration and releases recovery',
      () async {
    final recovery = RuntimeMutationRecoveryCoordinator();
    final hydration = Completer<RuntimeConfigView>();
    var current = _workspace();
    final coordinator = RuntimeMutationCoordinator(
      current: () => current,
      recovery: recovery,
      hydrateRuntimeConfig: (_) => hydration.future,
    );
    final intent = _intent('balanced');

    final pending = coordinator.save(
      intent: intent,
      mutation: (_) async => _commit(generation: 11),
    );
    await Future<void>.delayed(Duration.zero);
    expect(recovery.pending, isA<RuntimeCommittedNeedsHydration>());

    current = _workspace(profileId: 'profile-b');
    hydration.complete(_runtimeConfig(generation: 12));

    expect(await pending, isNull);
    expect(recovery.pending, isNull);
  });
}

RuntimeMutationCoordinator _coordinator({
  required List<String> calls,
  required RuntimeMutationRecoveryCoordinator recovery,
  required RuntimeConfigView hydrated,
}) {
  return RuntimeMutationCoordinator(
    current: _workspace,
    recovery: recovery,
    hydrateRuntimeConfig: (profileId) async {
      calls.add('hydrate:$profileId');
      return hydrated;
    },
  );
}

ProfileWorkspaceSnapshot _workspace({String profileId = 'profile-a'}) =>
    ProfileWorkspaceSnapshot(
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

RuntimeMutationIntent _intent(String strategy) => RuntimeMutationIntent(
      operation: RuntimeMutationOperation.upsertPolicy,
      profileId: 'profile-a',
      payload: {'strategy': strategy},
    );

RuntimeMutationCommit _commit({required int generation}) {
  return RuntimeMutationCommit(
    profileId: 'profile-a',
    stateVersion: _version(generation),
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
}

RuntimeConfigView _runtimeConfig({
  String profileId = 'profile-a',
  required int generation,
  String lineage = 's1:11111111111111111111111111111111',
}) {
  return RuntimeConfigView.fromJson({
    'profile_id': profileId,
    'state_version': {'lineage': lineage, 'generation': generation},
    'runtime_policy': {'enabled': true, 'strategy': 'balanced'},
  });
}

CoreStateVersionView _version(
  int generation, {
  String lineage = 's1:11111111111111111111111111111111',
}) =>
    CoreStateVersionView(lineage: lineage, generation: generation);
