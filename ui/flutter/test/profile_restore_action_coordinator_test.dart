import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_action_state.dart';
import 'package:netpilot/profile/profile_editor_state.dart';
import 'package:netpilot/profile/profile_hydration_state.dart';
import 'package:netpilot/profile/profile_restore_action_coordinator.dart';
import 'package:netpilot/profile/profile_restore_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('hydration replaces one unchanged settled editor', () {
    const current = ProfileWorkspaceSnapshot.empty();
    const editorContent = '';
    final owner = ProfileHydrationEditorOwner.capture(
      workspace: current,
      editor: profileEditorSnapshot(
        workspace: current,
        content: editorContent,
      ),
      editorContent: editorContent,
      profileActionGeneration: 0,
    );
    final update = _hydratedEditorUpdate('active', 'saved content');

    final reconciled = owner.reconcile(
      update: update,
      currentEditorContent: editorContent,
      currentProfileActionGeneration: 0,
    );

    expect(reconciled, same(update));
  });

  test('hydration keeps one existing draft detached even when unchanged', () {
    const current = ProfileWorkspaceSnapshot.empty();
    const editorContent = 'existing local draft';
    final owner = ProfileHydrationEditorOwner.capture(
      workspace: current,
      editor: profileEditorSnapshot(
        workspace: current,
        content: editorContent,
      ),
      editorContent: editorContent,
      profileActionGeneration: 3,
    );
    final update = _hydratedEditorUpdate('active', 'saved content');

    final reconciled = owner.reconcile(
      update: update,
      currentEditorContent: editorContent,
      currentProfileActionGeneration: 3,
    );

    expect(reconciled.workspace.profile?.id, 'active');
    expect(reconciled.workspace.editorBinding, isNull);
    expect(reconciled.editorContent, isNull);
  });

  test('hydration keeps later editor text detached', () {
    const current = ProfileWorkspaceSnapshot.empty();
    const editorContent = '';
    final owner = ProfileHydrationEditorOwner.capture(
      workspace: current,
      editor: profileEditorSnapshot(
        workspace: current,
        content: editorContent,
      ),
      editorContent: editorContent,
      profileActionGeneration: 0,
    );
    final update = _hydratedEditorUpdate('active', 'saved content');

    final reconciled = owner.reconcile(
      update: update,
      currentEditorContent: 'later local draft',
      currentProfileActionGeneration: 0,
    );

    expect(reconciled.workspace.profile?.id, 'active');
    expect(reconciled.workspace.editorBinding, isNull);
    expect(reconciled.editorContent, isNull);
  });

  test('hydration keeps a later profile action detached even with equal text',
      () {
    const current = ProfileWorkspaceSnapshot.empty();
    const editorContent = '';
    final owner = ProfileHydrationEditorOwner.capture(
      workspace: current,
      editor: profileEditorSnapshot(
        workspace: current,
        content: editorContent,
      ),
      editorContent: editorContent,
      profileActionGeneration: 0,
    );
    final update = _hydratedEditorUpdate('active', 'saved content');

    final reconciled = owner.reconcile(
      update: update,
      currentEditorContent: editorContent,
      currentProfileActionGeneration: 1,
    );

    expect(reconciled.workspace.profile?.id, 'active');
    expect(reconciled.workspace.editorBinding, isNull);
    expect(reconciled.editorContent, isNull);
  });

  test('hydration rejects editor content outside its saved profile owner', () {
    const current = ProfileWorkspaceSnapshot.empty();
    final owner = ProfileHydrationEditorOwner.capture(
      workspace: current,
      editor: profileEditorSnapshot(workspace: current, content: ''),
      editorContent: '',
      profileActionGeneration: 0,
    );
    final exact = _hydratedEditorUpdate('active', 'saved content');
    final mismatched = ProfileActionStateUpdate(
      workspace: exact.workspace,
      editorContent: 'different content',
    );

    expect(
      () => owner.reconcile(
        update: mismatched,
        currentEditorContent: '',
        currentProfileActionGeneration: 0,
      ),
      throwsStateError,
    );
  });

  test('applies startup restore and resolved profile update', () async {
    final coordinator = ProfileRestoreActionCoordinator(
      loadPlan: () async => _plan(
        smartRouting: false,
        quickSettingsHintAcknowledged: true,
        workspaceId: 'startup',
      ),
      resolvePlan: (plan) async => _update('resolved'),
    );
    ProfileRestoreStartupUpdate? startup;
    ProfileActionStateUpdate? resolved;

    await coordinator.restore(
      isActive: () => true,
      applyStartup: (update) => startup = update,
      applyResolved: (update) => resolved = update,
      onFailure: (_, __) => fail('restore must not fail'),
    );

    expect(startup?.smartRouting, isFalse);
    expect(startup?.quickSettingsHintAcknowledged, isTrue);
    expect(startup?.workspace.profile?.id, 'startup');
    expect(resolved?.workspace.profile?.id, 'resolved');
    expect(coordinator.inProgress, isFalse);
  });

  test('applies startup restore without follow-up when resolver returns null',
      () async {
    final coordinator = ProfileRestoreActionCoordinator(
      loadPlan: () async => _plan(workspaceId: 'startup'),
      resolvePlan: (plan) async => null,
    );
    var startupCount = 0;
    var resolvedCount = 0;

    await coordinator.restore(
      isActive: () => true,
      applyStartup: (_) => startupCount++,
      applyResolved: (_) => resolvedCount++,
      onFailure: (_, __) => fail('restore must not fail'),
    );

    expect(startupCount, 1);
    expect(resolvedCount, 0);
  });

  test('suppresses duplicate restore while one is active', () async {
    final completer = Completer<ProfileRestorePlan>();
    var loadCalls = 0;
    final coordinator = ProfileRestoreActionCoordinator(
      loadPlan: () {
        loadCalls++;
        return completer.future;
      },
      resolvePlan: (plan) async => _update('resolved'),
    );
    var startupCount = 0;

    final first = coordinator.restore(
      isActive: () => true,
      applyStartup: (_) => startupCount++,
      applyResolved: (_) {},
      onFailure: (_, __) => fail('restore must not fail'),
    );
    await coordinator.restore(
      isActive: () => true,
      applyStartup: (_) => startupCount++,
      applyResolved: (_) {},
      onFailure: (_, __) => fail('restore must not fail'),
    );
    completer.complete(_plan(workspaceId: 'startup'));
    await first;

    expect(loadCalls, 1);
    expect(startupCount, 1);
    expect(coordinator.inProgress, isFalse);
  });

  test('reports load and resolve failures without blocking future restores',
      () async {
    final loadFailure = ProfileRestoreActionCoordinator(
      loadPlan: () async => throw StateError('load failed'),
      resolvePlan: (plan) async => _update('unused'),
    );
    var applied = false;
    Object? loadError;
    final loadStates = <ProfileHydrationState>[];

    await loadFailure.restore(
      isActive: () => true,
      applyStartup: (_) => applied = true,
      applyResolved: (_) => applied = true,
      onFailure: (error, _) => loadError = error,
      onHydrationStateChanged: loadStates.add,
    );
    expect(applied, isFalse);
    expect(loadError, isA<StateError>());
    expect(
      loadStates.map((state) => state.status),
      [
        ProfileHydrationStatus.catalogLoading,
        ProfileHydrationStatus.failed,
      ],
    );
    expect(loadStates.last.phase, ProfileHydrationPhase.catalog);
    expect(loadStates.last.canRetry, isFalse);
    expect(loadFailure.inProgress, isFalse);

    final resolveFailure = ProfileRestoreActionCoordinator(
      loadPlan: () async => _plan(workspaceId: 'startup'),
      resolvePlan: (plan) async => throw StateError('resolve failed'),
    );
    var startupCount = 0;
    var resolvedCount = 0;
    Object? resolveError;

    await resolveFailure.restore(
      isActive: () => true,
      applyStartup: (_) => startupCount++,
      applyResolved: (_) => resolvedCount++,
      onFailure: (error, _) => resolveError = error,
    );

    expect(startupCount, 1);
    expect(resolvedCount, 0);
    expect(resolveError, isA<StateError>());
    expect(
      resolveFailure.hydrationState?.phase,
      ProfileHydrationPhase.unknown,
    );
    expect(resolveFailure.inProgress, isFalse);
  });

  test('retains a typed active hydration failure and safely retries its plan',
      () async {
    final plan = _retryablePlan('active');
    final target = plan.hydrationTarget!;
    var loadCalls = 0;
    var resolveCalls = 0;
    var failRuntime = true;
    final states = <ProfileHydrationState>[];
    final resolved = <ProfileActionStateUpdate>[];
    Object? restoreError;
    final coordinator = ProfileRestoreActionCoordinator(
      loadPlan: () async {
        loadCalls++;
        return plan;
      },
      resolvePlan: (_) async {
        resolveCalls++;
        if (failRuntime) {
          throw ProfileHydrationFailure(
            phase: ProfileHydrationPhase.runtime,
            cause: StateError('runtime unavailable'),
            stackTrace: StackTrace.current,
            target: target,
          );
        }
        return _update('resolved');
      },
    );

    await coordinator.restore(
      isActive: () => true,
      applyStartup: (_) {},
      applyResolved: resolved.add,
      onFailure: (error, _) => restoreError = error,
      onHydrationStateChanged: states.add,
    );

    expect(loadCalls, 1);
    expect(resolveCalls, 1);
    expect(resolved, isEmpty);
    expect(restoreError, isA<StateError>());
    expect(coordinator.hydrationState?.phase, ProfileHydrationPhase.runtime);
    expect(coordinator.hydrationState?.canRetry, isTrue);
    final ticket = coordinator.retryTicket!;

    final staleResult = await coordinator.retryActiveProfile(
      ticket: ticket.nextAttempt(ticket.attempt + 100),
      isActive: () => true,
      applyResolved: resolved.add,
      onFailure: (_, __) => fail('stale retry must not run'),
    );
    expect(staleResult, isFalse);
    expect(resolveCalls, 1);

    failRuntime = false;
    final retryResult = await coordinator.retryActiveProfile(
      ticket: ticket,
      isActive: () => true,
      applyResolved: resolved.add,
      onFailure: (_, __) => fail('retry must succeed'),
      onHydrationStateChanged: states.add,
      isHydrationCurrent: (candidate) => states.last.ticket == candidate,
    );

    expect(retryResult, isTrue);
    expect(loadCalls, 1);
    expect(resolveCalls, 2);
    expect(resolved.single.workspace.profile?.id, 'resolved');
    expect(coordinator.hydrationState?.status, ProfileHydrationStatus.ready);
    expect(coordinator.retryTicket, isNull);
  });

  test('ready state publishes the closing OP105 authority target', () async {
    final plan = _retryablePlan('active');
    final closingTarget = ProfileHydrationTarget.fromSummary(
      summary: _summary('active', active: true),
      catalogStateVersion: CoreStateVersionView.fromJson(const {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': 2,
      }),
    );
    final coordinator = ProfileRestoreActionCoordinator(
      loadPlan: () async => plan,
      resolvePlan: (_) async => _update('unused'),
      resolveOutcome: (_) async => ProfileHydrationOutcome.ready(
        target: closingTarget,
        update: _update('active'),
      ),
    );

    await coordinator.restore(
      isActive: () => true,
      applyStartup: (_) {},
      applyResolved: (_) {},
      onFailure: (_, __) => fail('restore must not fail'),
    );

    expect(coordinator.hydrationState?.ticket?.target, closingTarget);
    expect(
      coordinator.hydrationState?.ticket?.target,
      isNot(plan.hydrationTarget),
    );
  });

  test('does not apply startup or resolved updates after deactivation',
      () async {
    var active = true;
    final coordinator = ProfileRestoreActionCoordinator(
      loadPlan: () async {
        active = false;
        return _plan(workspaceId: 'startup');
      },
      resolvePlan: (plan) async => _update('resolved'),
    );
    var applied = false;

    await coordinator.restore(
      isActive: () => active,
      applyStartup: (_) => applied = true,
      applyResolved: (_) => applied = true,
      onFailure: (_, __) => fail('inactive restore must not report'),
    );

    expect(applied, isFalse);
    expect(coordinator.inProgress, isFalse);
  });

  test('keeps startup update and skips resolved update after late deactivation',
      () async {
    var active = true;
    final coordinator = ProfileRestoreActionCoordinator(
      loadPlan: () async => _plan(workspaceId: 'startup'),
      resolvePlan: (plan) async {
        active = false;
        return _update('resolved');
      },
    );
    var startupCount = 0;
    var resolvedCount = 0;

    await coordinator.restore(
      isActive: () => active,
      applyStartup: (_) => startupCount++,
      applyResolved: (_) => resolvedCount++,
      onFailure: (_, __) => fail('restore must not fail'),
    );

    expect(startupCount, 1);
    expect(resolvedCount, 0);
    expect(coordinator.inProgress, isFalse);
  });

  test('manual action invalidation suppresses a late OP130 hydration result',
      () async {
    final plan = _retryablePlan('active');
    final target = plan.hydrationTarget!;
    final resolverStarted = Completer<void>();
    final outcome = Completer<ProfileHydrationOutcome>();
    final states = <ProfileHydrationState>[];
    var failureCount = 0;
    final coordinator = ProfileRestoreActionCoordinator(
      loadPlan: () async => plan,
      resolvePlan: (_) async => null,
      resolveOutcome: (_) {
        resolverStarted.complete();
        return outcome.future;
      },
    );

    final restore = coordinator.restore(
      isActive: () => true,
      applyStartup: (_) {},
      applyResolved: (_) => fail('late OP130 hydration must not apply'),
      onFailure: (_, __) => failureCount += 1,
      onHydrationStateChanged: states.add,
    );
    await resolverStarted.future;

    coordinator.invalidateRetry();
    outcome.complete(
      ProfileHydrationOutcome.ready(
        target: target,
        update: _update('late-op130'),
      ),
    );
    await restore;

    expect(
      states.map((state) => state.status),
      [
        ProfileHydrationStatus.catalogLoading,
        ProfileHydrationStatus.hydrating,
      ],
    );
    expect(failureCount, 0);
    expect(coordinator.retryTicket, isNull);
  });

  test('invalidated restore cannot clear a replacement restore owner',
      () async {
    final firstOutcome = Completer<ProfileHydrationOutcome>();
    final secondOutcome = Completer<ProfileHydrationOutcome>();
    final firstStarted = Completer<void>();
    final secondStarted = Completer<void>();
    var resolveCalls = 0;
    final applied = <String>[];
    final coordinator = ProfileRestoreActionCoordinator(
      loadPlan: () async => _retryablePlan('active'),
      resolvePlan: (_) async => _update('unused'),
      resolveOutcome: (_) {
        resolveCalls += 1;
        if (resolveCalls == 1) {
          firstStarted.complete();
          return firstOutcome.future;
        }
        secondStarted.complete();
        return secondOutcome.future;
      },
    );
    Future<void> restore() => coordinator.restore(
          isActive: () => true,
          applyStartup: (_) {},
          applyResolved: (update) => applied.add(update.workspace.profile!.id),
          onFailure: (_, __) => fail('restore must not fail'),
        );

    final stale = restore();
    await firstStarted.future;
    coordinator.invalidateRetry();
    final replacement = restore();
    await secondStarted.future;
    expect(coordinator.inProgress, isTrue);

    firstOutcome.complete(
      ProfileHydrationOutcome.ready(update: _update('stale')),
    );
    await stale;
    expect(coordinator.inProgress, isTrue);
    expect(applied, isEmpty);

    secondOutcome.complete(
      ProfileHydrationOutcome.ready(update: _update('replacement')),
    );
    await replacement;
    expect(coordinator.inProgress, isFalse);
    expect(applied, ['replacement']);
  });
}

ProfileRestorePlan _plan({
  bool smartRouting = true,
  bool quickSettingsHintAcknowledged = false,
  required String workspaceId,
}) {
  return ProfileRestorePlan(
    workspace: _workspace(workspaceId),
    smartRouting: smartRouting,
    quickSettingsHintAcknowledged: quickSettingsHintAcknowledged,
  );
}

ProfileActionStateUpdate _hydratedEditorUpdate(String id, String content) {
  final contentSizeBytes = utf8.encode(content).length;
  final contentSha256 = profileEditorContentSha256(content);
  final summary = ProfileSummaryView(
    id: id,
    sourceName: '$id.yaml',
    engine: 'mihomo',
    configHash: 'hash-$id',
    importedAt: 1,
    updatedAt: 2,
    contentSizeBytes: contentSizeBytes,
    contentSha256: contentSha256,
    nodeCount: 0,
    proxyGroupCount: 0,
    ruleCount: 0,
    warningCount: 0,
    active: true,
  );
  final catalog = ProfileListView(
    activeProfileId: id,
    profiles: [summary],
    stateVersion: CoreStateVersionView.fromJson(const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    }),
  );
  final profile = ProfileView.fromJson({
    'id': id,
    'source_name': '$id.yaml',
    'engine': 'mihomo',
    'config_hash': 'hash-$id',
    'content_size_bytes': contentSizeBytes,
    'content_sha256': contentSha256,
  });
  return ProfileActionStateUpdate(
    workspace: ProfileWorkspaceSnapshot(
      profile: profile,
      catalog: catalog,
      runtimeConfig: null,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
      editorBinding: ProfileEditorBinding(profileId: id),
    ),
    editorContent: content,
  );
}

ProfileRestorePlan _retryablePlan(String id) {
  return ProfileRestorePlan(
    workspace: _workspace(id),
    smartRouting: true,
    activeSummary: _summary(id, active: true),
    catalogStateVersion: CoreStateVersionView.fromJson(const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    }),
  );
}

ProfileActionStateUpdate _update(String id) {
  return ProfileActionStateUpdate(
    workspace: _workspace(id),
    editorContent: 'content for $id',
  );
}

ProfileWorkspaceSnapshot _workspace(String id) {
  final catalog = ProfileListView(
    activeProfileId: id,
    profiles: [_summary(id, active: true)],
    stateVersion: CoreStateVersionView.fromJson(const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    }),
  );
  return ProfileWorkspaceSnapshot(
    profile: _profile(id),
    catalog: catalog,
    runtimeConfig: null,
    compiledPreview: const CompiledProfilePreview.empty(),
    pathProbeResult: null,
  );
}

ProfileView _profile(String id) {
  return ProfileView.fromJson({
    'id': id,
    'source_name': '$id.yaml',
    'config_hash': 'hash-$id',
  });
}

ProfileSummaryView _summary(String id, {bool active = false}) {
  return ProfileSummaryView(
    id: id,
    sourceName: '$id.yaml',
    engine: 'mihomo',
    configHash: 'hash-$id',
    importedAt: 1,
    updatedAt: 2,
    contentSizeBytes: 'content for $id'.length,
    contentSha256: 'sha256:$id',
    nodeCount: 0,
    proxyGroupCount: 0,
    ruleCount: 0,
    warningCount: 0,
    active: active,
  );
}
