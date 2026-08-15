import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/control_v1_host_commands.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/host_command_recovery_coordinator.dart';
import 'package:netpilot/bridge/host_control_coordinator.dart';
import 'package:netpilot/bridge/models.dart';

void main() {
  test('control-plane value models copy mutable collection inputs', () {
    final fixture = _CollectionSnapshotFixture();

    fixture.clearSources();

    expect(fixture.controlError.fieldViolations, {'profile': 'stale'});
    expect(fixture.terminalError.fieldViolations, {'tunnel': 'stale'});
    expect(fixture.mutationPage.mutations, hasLength(1));
    expect(fixture.commandPage.commands, hasLength(1));
    expect(fixture.recoverySnapshot.commands, hasLength(1));
    expect(fixture.hostAuthority.nonterminalPublicCommands, hasLength(1));
    expect(fixture.ruleDraft.candidatePaths, hasLength(1));
    expect(fixture.compileResult.warnings, ['compile warning']);
    expect(fixture.compileResult.runtimeRulesApplied, hasLength(1));
    expect(fixture.tunnelFailure.fieldViolations, {'route': 'invalid'});
    expect(fixture.tunnelFailure.metadata, {'owner': 'android-host'});
    expect(fixture.tunnelRuntime.events, hasLength(1));
  });

  test('control-plane value models expose unmodifiable collections', () {
    final fixture = _CollectionSnapshotFixture();

    for (final mutation in <void Function()>[
      fixture.controlError.fieldViolations.clear,
      fixture.terminalError.fieldViolations.clear,
      fixture.mutationPage.mutations.clear,
      fixture.commandPage.commands.clear,
      fixture.recoverySnapshot.commands.clear,
      fixture.hostAuthority.nonterminalPublicCommands.clear,
      fixture.ruleDraft.candidatePaths.clear,
      fixture.compileResult.warnings.clear,
      fixture.compileResult.runtimeRulesApplied.clear,
      fixture.tunnelFailure.fieldViolations.clear,
      fixture.tunnelFailure.metadata.clear,
      fixture.tunnelRuntime.events.clear,
    ]) {
      expect(mutation, throwsA(isA<UnsupportedError>()));
    }
  });
}

final class _CollectionSnapshotFixture {
  _CollectionSnapshotFixture() {
    controlError = NetPilotControlV1Exception.withFieldViolations(
      'control failed',
      fieldViolations: controlErrorFields,
    );
    terminalError = HostCommandTerminalErrorView(
      code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
      origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
      message: 'Host command failed',
      fieldViolations: terminalErrorFields,
    );
    mutationPage = NetPilotMutationRecoveryPage(
      mutations: mutationStatuses,
      nextPageToken: '',
      dedupeFloorUnixMs: 1,
      snapshotVersion: _coreVersion,
      snapshotUnixMs: 100,
    );
    commandPage = HostCommandRecoveryPage(
      commands: commands,
      nextPageToken: '',
      dedupeFloorUnixMs: 1,
      snapshotVersion: _hostVersion,
      snapshotUnixMs: 100,
    );
    recoverySnapshot = HostCommandRecoverySnapshot(
      commands: commands,
      dedupeFloorUnixMs: 1,
      snapshotVersion: _hostVersion,
      snapshotUnixMs: 100,
    );
    hostAuthority = HostControlAuthority(
      preferences: const UiPreferencesView(
        language: 'zh-CN',
        smartRouting: true,
        generation: 1,
      ),
      tunnel: TunnelStatusView.stopped(),
      hostStateVersion: _hostVersion,
      nonterminalPublicCommands: commands,
      dedupeFloorUnixMs: 1,
      capturedUnixMs: 100,
    );
    ruleDraft = RuleOverlayDraft(
      kind: 'domain_suffix',
      value: 'example.com',
      strategy: 'balanced',
      candidatePaths: candidatePaths,
    );
    compileResult = CompileResultView(
      configHash: 'hash',
      configYaml: 'mixed-port: 7890',
      warnings: warnings,
      runtimeRulesApplied: compiledRules,
    );
    tunnelFailure = TunnelFailureView.remoteWithDetails(
      code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION.value,
      origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST.value,
      message: 'Tunnel failed',
      retryable: false,
      fieldViolations: tunnelFailureFields,
      metadata: tunnelFailureMetadata,
    );
    tunnelRuntime = TunnelRuntimeView.withEvents(
      transition: const TunnelTransitionView(
        phase: TunnelTransitionPhaseView.idle,
      ),
      events: runtimeEvents,
    );
  }

  final Map<String, String> controlErrorFields = {'profile': 'stale'};
  final Map<String, String> terminalErrorFields = {'tunnel': 'stale'};
  final List<NetPilotMutationStatus> mutationStatuses = [
    NetPilotMutationStatus(
      handle: NetPilotMutationHandle(common.MutationRef()),
      state: common.MutationState.MUTATION_STATE_RESERVED,
      stateVersion: null,
      terminalUnixMs: 0,
    ),
  ];
  final List<HostCommandReceiptView> commands = [
    HostCommandReceiptView(
      handle: NetPilotMutationHandle(common.MutationRef()),
      state: common.MutationState.MUTATION_STATE_RESERVED,
      phase: HostCommandPhaseView.preparing,
      replayed: false,
      targetTunnel: null,
      updatedAt: 1,
      terminalAt: 0,
      terminalError: null,
      hostStateVersion: _hostVersion,
    ),
  ];
  final List<PathRefView> candidatePaths = [
    PathRefView(type: 'direct', name: ''),
  ];
  final List<String> warnings = ['compile warning'];
  final List<CompiledRuntimeRuleView> compiledRules = [
    CompiledRuntimeRuleView(
      source: 'overlay',
      sourceId: 'rule-1',
      matchKind: 'domain_suffix',
      matchValue: 'example.com',
      path: PathRefView(type: 'direct', name: ''),
      reason: 'fixture',
    ),
  ];
  final Map<String, String> tunnelFailureFields = {'route': 'invalid'};
  final Map<String, String> tunnelFailureMetadata = {
    'owner': 'android-host',
  };
  final List<TunnelRuntimeEventView> runtimeEvents = [
    const TunnelRuntimeEventView(
      kind: TunnelRuntimeEventKindView.runtimeFailed,
      observedAt: 100,
      detail: 'fixture',
    ),
  ];

  late final NetPilotControlV1Exception controlError;
  late final HostCommandTerminalErrorView terminalError;
  late final NetPilotMutationRecoveryPage mutationPage;
  late final HostCommandRecoveryPage commandPage;
  late final HostCommandRecoverySnapshot recoverySnapshot;
  late final HostControlAuthority hostAuthority;
  late final RuleOverlayDraft ruleDraft;
  late final CompileResultView compileResult;
  late final TunnelFailureView tunnelFailure;
  late final TunnelRuntimeView tunnelRuntime;

  void clearSources() {
    controlErrorFields.clear();
    terminalErrorFields.clear();
    mutationStatuses.clear();
    commands.clear();
    candidatePaths.clear();
    warnings.clear();
    compiledRules.clear();
    tunnelFailureFields.clear();
    tunnelFailureMetadata.clear();
    runtimeEvents.clear();
  }
}

final CoreStateVersionView _coreVersion = CoreStateVersionView(
  lineage: 's1:11111111111111111111111111111111',
  generation: 1,
);

final HostStateVersionView _hostVersion = HostStateVersionView(
  lineage: 'h1:11111111111111111111111111111111',
  generation: 1,
);
