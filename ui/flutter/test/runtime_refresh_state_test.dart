import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_route.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/runtime_refresh_state.dart';

void main() {
  test('start update blocks missing profile, active refresh, and hidden tabs',
      () {
    final noProfile = runtimeRefreshStartUpdate(
      hasProfile: false,
      currentInProgress: false,
      force: true,
      lifecycleState: 'resumed',
      tabIndex: HomeRoute.advancedDiagnostics.index,
      tunnelState: TunnelLifecycleStateView.running,
    );
    final active = runtimeRefreshStartUpdate(
      hasProfile: true,
      currentInProgress: true,
      force: true,
      lifecycleState: 'resumed',
      tabIndex: HomeRoute.advancedDiagnostics.index,
      tunnelState: TunnelLifecycleStateView.running,
    );
    final hidden = runtimeRefreshStartUpdate(
      hasProfile: true,
      currentInProgress: false,
      force: false,
      lifecycleState: 'resumed',
      tabIndex: 0,
      tunnelState: TunnelLifecycleStateView.running,
    );

    expect(noProfile.shouldStart, isFalse);
    expect(noProfile.inProgress, isFalse);
    expect(active.shouldStart, isFalse);
    expect(active.inProgress, isTrue);
    expect(hidden.shouldStart, isFalse);
  });

  test('start update distinguishes forced and periodic refresh UI updates', () {
    final forced = runtimeRefreshStartUpdate(
      hasProfile: true,
      currentInProgress: false,
      force: true,
      lifecycleState: 'paused',
      tabIndex: 0,
      tunnelState: TunnelLifecycleStateView.stopped,
    );
    final periodic = runtimeRefreshStartUpdate(
      hasProfile: true,
      currentInProgress: false,
      force: false,
      lifecycleState: 'resumed',
      tabIndex: HomeRoute.advancedDiagnostics.index,
      tunnelState: TunnelLifecycleStateView.running,
    );

    expect(forced.shouldStart, isTrue);
    expect(forced.inProgress, isTrue);
    expect(forced.notifyUi, isTrue);
    expect(periodic.shouldStart, isTrue);
    expect(periodic.inProgress, isTrue);
    expect(periodic.notifyUi, isFalse);
  });

  test('result applies only to the profile that requested the refresh', () {
    final version = CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    );
    expect(
      shouldApplyRuntimeRefreshResult(
        currentProfileId: 'profile-a',
        requestProfileId: 'profile-a',
        incomingRuntimeStateVersion: version,
      ),
      isTrue,
    );
    expect(
      shouldApplyRuntimeRefreshResult(
        currentProfileId: 'profile-b',
        requestProfileId: 'profile-a',
        incomingRuntimeStateVersion: version,
      ),
      isFalse,
    );
    expect(
      shouldApplyRuntimeRefreshResult(
        currentProfileId: null,
        requestProfileId: 'profile-a',
        incomingRuntimeStateVersion: version,
      ),
      isFalse,
    );
  });

  test('result fence allows a new lineage only when the workspace stayed put',
      () {
    final base = CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: 1,
    );
    final advanced = CoreStateVersionView(
      lineage: base.lineage,
      generation: 2,
    );
    final newLineage = CoreStateVersionView(
      lineage: 's1:22222222222222222222222222222222',
      generation: 1,
    );

    expect(
      shouldApplyRuntimeRefreshResult(
        currentProfileId: 'profile-a',
        requestProfileId: 'profile-a',
        baseRuntimeStateVersion: base,
        currentRuntimeStateVersion: base,
        incomingRuntimeStateVersion: newLineage,
      ),
      isTrue,
    );
    expect(
      shouldApplyRuntimeRefreshResult(
        currentProfileId: 'profile-a',
        requestProfileId: 'profile-a',
        baseRuntimeStateVersion: base,
        currentRuntimeStateVersion: advanced,
        incomingRuntimeStateVersion: base,
      ),
      isFalse,
    );
    expect(
      shouldApplyRuntimeRefreshResult(
        currentProfileId: 'profile-a',
        requestProfileId: 'profile-a',
        baseRuntimeStateVersion: base,
        currentRuntimeStateVersion: advanced,
        incomingRuntimeStateVersion: CoreStateVersionView(
          lineage: base.lineage,
          generation: 3,
        ),
      ),
      isTrue,
    );
  });

  test('failure update reports only forced refresh errors', () {
    const current = UiOperationState.idle();
    final forced = runtimeRefreshFailureUpdate(
      current: current,
      error: StateError('runtime offline'),
      force: true,
    );
    final periodic = runtimeRefreshFailureUpdate(
      current: current,
      error: StateError('runtime offline'),
      force: false,
    );

    expect(forced.applyOperation, isTrue);
    expect(forced.operation.error?.kind, UiMessageKind.bridgeError);
    expect(forced.operation.error?.detail, contains('runtime offline'));
    expect(periodic.applyOperation, isFalse);
    expect(periodic.operation, same(current));
  });

  test(
      'finished update always clears in-progress and only forced refresh repaints',
      () {
    final forced = runtimeRefreshFinishedUpdate(force: true);
    final periodic = runtimeRefreshFinishedUpdate(force: false);

    expect(forced.inProgress, isFalse);
    expect(forced.notifyUi, isTrue);
    expect(periodic.inProgress, isFalse);
    expect(periodic.notifyUi, isFalse);
  });
}
