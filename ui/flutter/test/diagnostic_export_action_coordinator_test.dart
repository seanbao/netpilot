import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/diagnostic_export.dart';
import 'package:netpilot/diagnostics/diagnostic_export_action_coordinator.dart';
import 'package:netpilot/diagnostics/diagnostic_export_coordinator.dart';
import 'package:netpilot/diagnostics/diagnostic_export_policy.dart';
import 'package:netpilot/diagnostics/diagnostic_export_state.dart';
import 'package:netpilot/diagnostics/startup_self_test_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

import 'support/runtime_evidence_fixtures.dart';

void main() {
  for (final lifetimeChange in ['inactive', 'replaced operation']) {
    test('runner continuation guard rejects $lifetimeChange before writing',
        () async {
      final completion = Completer<DiagnosticExportCoordinatorResult>();
      late DiagnosticExportContinuationGuard guard;
      late UiOperationState owner;
      var writerCalls = 0;
      final harness = _ExportHarness(
        ({
          required current,
          required canContinue,
          required profile,
          required pathProbe,
          required compiledPreview,
          required startupSelfTest,
          required evidenceLevel,
          required buildReport,
          required maxObservations,
          required maxMetricSamples,
        }) {
          owner = current;
          guard = canContinue;
          // Keep the action's exact guard across the deferred collection.
          return completion.future.then((result) {
            if (canContinue()) {
              writerCalls += 1;
            }
            return result;
          });
        },
      );
      final pending = harness.export();
      expect(guard(), isTrue);
      if (lifetimeChange == 'inactive') {
        harness.active = false;
      } else {
        harness.operation = harness.operation.showNotice(
          UiMessage.text('newer operation'),
        );
      }
      expect(guard(), isFalse);
      final replacement = harness.operation;
      completion.complete(
        DiagnosticExportCoordinatorResult.cancelled(current: owner),
      );
      await pending;

      expect(writerCalls, 0);
      expect(harness.operation, same(replacement));
      expect(
        harness.events,
        lifetimeChange == 'inactive'
            ? ['start']
            : ['start', 'finish', 'export-end'],
      );
      expect(harness.exportInProgress, lifetimeChange == 'inactive');
      expect(harness.events, isNot(contains('result')));
      expect(harness.events, isNot(contains('schedule-dismiss')));
    });
  }

  test('silent cancelled collection settles busy without publishing a notice',
      () async {
    final harness = _ExportHarness(
      ({
        required current,
        required canContinue,
        required profile,
        required pathProbe,
        required compiledPreview,
        required startupSelfTest,
        required evidenceLevel,
        required buildReport,
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          DiagnosticExportCoordinatorResult.cancelled(current: current),
    );

    await harness.export();

    expect(harness.exportInProgress, isFalse);
    expect(harness.operation.notice, isNull);
    expect(harness.operation.error, isNull);
    expect(harness.events, ['start', 'finish', 'export-end']);
  });

  test('result listener replacement does not dismiss a newer operation notice',
      () async {
    final harness = _ExportHarness(
      ({
        required current,
        required canContinue,
        required profile,
        required pathProbe,
        required compiledPreview,
        required startupSelfTest,
        required evidenceLevel,
        required buildReport,
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          DiagnosticExportCoordinatorResult(
        uiUpdate:
            diagnosticExportResultUpdate(current: current, exported: true),
      ),
    );
    late UiOperationState replacement;
    harness.afterResult = () {
      replacement =
          harness.operation.showNotice(UiMessage.text('newer notice'));
      harness.operation = replacement;
    };

    await harness.export();

    expect(harness.exportInProgress, isFalse);
    expect(harness.operation, same(replacement));
    expect(harness.operation.notice?.detail, 'newer notice');
    expect(harness.events, ['start', 'result', 'finish', 'export-end']);
  });

  test('newer export alone owns busy cleanup after older collection completes',
      () async {
    final completions = <Completer<DiagnosticExportCoordinatorResult>>[];
    final guards = <DiagnosticExportContinuationGuard>[];
    final owners = <UiOperationState>[];
    final harness = _ExportHarness(
      ({
        required current,
        required canContinue,
        required profile,
        required pathProbe,
        required compiledPreview,
        required startupSelfTest,
        required evidenceLevel,
        required buildReport,
        required maxObservations,
        required maxMetricSamples,
      }) {
        final completion = Completer<DiagnosticExportCoordinatorResult>();
        completions.add(completion);
        guards.add(canContinue);
        owners.add(current);
        return completion.future;
      },
    );

    final first = harness.export();
    expect(guards.single(), isTrue);
    // Model a replacement that releases the old UI lease and starts a new
    // export before the old asynchronous collector returns.
    harness.exportInProgress = false;
    final second = harness.export();
    final newerOperation = harness.operation;
    expect(guards.first(), isFalse);
    expect(guards.last(), isTrue);
    harness.operation = owners.first;
    expect(guards.first(), isFalse,
        reason: 'the old token stays invalid even if its operation is reused');
    harness.operation = newerOperation;
    completions.first.complete(
      DiagnosticExportCoordinatorResult.cancelled(current: owners.first),
    );
    await first;

    expect(harness.exportInProgress, isTrue);
    expect(harness.operation, same(newerOperation));
    expect(harness.events, ['start', 'start']);
    completions.last.complete(
      DiagnosticExportCoordinatorResult(
        uiUpdate: diagnosticExportResultUpdate(
          current: owners.last,
          exported: true,
        ),
      ),
    );
    await second;

    expect(harness.exportInProgress, isFalse);
    expect(harness.operation.notice?.kind, UiMessageKind.diagnosticsExported);
    expect(harness.events, [
      'start',
      'start',
      'result',
      'schedule-dismiss',
      'finish',
      'export-end'
    ]);
  });

  test('starts export, applies result, schedules notice, and finishes',
      () async {
    final events = <String>[];
    var exportInProgress = false;
    var operation = const UiOperationState.idle().showNotice(
      UiMessage.text('old notice'),
    );
    final coordinator = _coordinator(
      exportDiagnostics: ({
        required current,
        required canContinue,
        required profile,
        required pathProbe,
        required compiledPreview,
        required startupSelfTest,
        required evidenceLevel,
        required buildReport,
        required maxObservations,
        required maxMetricSamples,
      }) async {
        expect(canContinue(), isTrue);
        events.add(
          'run:profile=${profile?.profileId}:notice=${current.notice?.kind.name}:level=${evidenceLevel.wireName}:max=$maxObservations/$maxMetricSamples',
        );
        return DiagnosticExportCoordinatorResult(
          uiUpdate: diagnosticExportResultUpdate(
            current: current,
            exported: true,
          ),
          runtimeConfigSnapshot: _runtimeConfig('fresh'),
        );
      },
    );

    await coordinator.export(
      isExportInProgress: () => exportInProgress,
      cancelNoticeDismiss: () => events.add('cancel-dismiss'),
      currentOperation: () => operation,
      currentProfile: () => _profile('profile-a'),
      currentPathProbeResult: () => null,
      currentCompiledPreview: () => null,
      currentStartupSelfTest: () => null,
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (capture) =>
          'strategy=${capture.runtimeConfigSnapshot?.runtimePolicy.strategy}',
      maxObservations: 200,
      maxMetricSamples: 1000,
      isActive: () => true,
      applyStart: (update) {
        events.add('start:${update.exportInProgress}');
        exportInProgress = update.exportInProgress;
        operation = update.operation;
      },
      applyResult: (result) {
        events.add(
          'result:${result.runtimeConfigSnapshot?.runtimePolicy.strategy}:${result.uiUpdate.operation.notice?.kind.name}',
        );
        exportInProgress = result.uiUpdate.exportInProgress;
        operation = result.uiUpdate.operation;
      },
      applyFinished: (update) {
        events.add('finish:${update.exportInProgress}');
        exportInProgress = update.exportInProgress;
        operation = update.operation;
      },
      scheduleNoticeDismiss: () => events.add('schedule-dismiss'),
      notifyExportEnd: () => events.add('export-end'),
    );

    expect(events, const [
      'cancel-dismiss',
      'start:true',
      'run:profile=profile-a:notice=null:level=full_connection_evidence:max=200/1000',
      'result:fresh:diagnosticsExported',
      'schedule-dismiss',
      'finish:false',
      'export-end',
    ]);
    expect(exportInProgress, isFalse);
    expect(operation.notice?.kind, UiMessageKind.diagnosticsExported);
  });

  test('skips duplicate export while one is already active', () async {
    final events = <String>[];
    final coordinator = _coordinator(
      exportDiagnostics: ({
        required current,
        required canContinue,
        required profile,
        required pathProbe,
        required compiledPreview,
        required startupSelfTest,
        required evidenceLevel,
        required buildReport,
        required maxObservations,
        required maxMetricSamples,
      }) async {
        events.add('run');
        return DiagnosticExportCoordinatorResult(
          uiUpdate: diagnosticExportResultUpdate(
            current: current,
            exported: true,
          ),
        );
      },
    );

    await coordinator.export(
      isExportInProgress: () => true,
      cancelNoticeDismiss: () => events.add('cancel-dismiss'),
      currentOperation: () => const UiOperationState.idle(),
      currentProfile: () => _profile('profile-a'),
      currentPathProbeResult: () => null,
      currentCompiledPreview: () => null,
      currentStartupSelfTest: () => null,
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (_) => 'report',
      maxObservations: 200,
      maxMetricSamples: 1000,
      isActive: () => true,
      applyStart: (_) => events.add('start'),
      applyResult: (_) => events.add('result'),
      applyFinished: (_) => events.add('finish'),
      scheduleNoticeDismiss: () => events.add('schedule-dismiss'),
      notifyExportEnd: () => events.add('export-end'),
    );

    expect(events, isEmpty);
  });

  test('failure result applies bridge error and still finishes', () async {
    final events = <String>[];
    var exportInProgress = false;
    var operation = const UiOperationState.idle();
    final coordinator = _coordinator(
      exportDiagnostics: ({
        required current,
        required canContinue,
        required profile,
        required pathProbe,
        required compiledPreview,
        required startupSelfTest,
        required evidenceLevel,
        required buildReport,
        required maxObservations,
        required maxMetricSamples,
      }) async {
        events.add('run');
        return DiagnosticExportCoordinatorResult(
          uiUpdate: diagnosticExportFailureUpdate(
            current: current,
            error: StateError('write failed'),
          ),
          runtimeConfigSnapshot: _runtimeConfig('current'),
        );
      },
    );

    await coordinator.export(
      isExportInProgress: () => exportInProgress,
      cancelNoticeDismiss: () => events.add('cancel-dismiss'),
      currentOperation: () => operation,
      currentProfile: () => _profile('profile-a'),
      currentPathProbeResult: () => null,
      currentCompiledPreview: () => null,
      currentStartupSelfTest: () => null,
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (_) => 'report',
      maxObservations: 200,
      maxMetricSamples: 1000,
      isActive: () => true,
      applyStart: (update) {
        events.add('start');
        exportInProgress = update.exportInProgress;
        operation = update.operation;
      },
      applyResult: (result) {
        events.add(
          'result:${result.uiUpdate.operation.error?.kind.name}:${result.shouldDismissNotice}',
        );
        exportInProgress = result.uiUpdate.exportInProgress;
        operation = result.uiUpdate.operation;
      },
      applyFinished: (update) {
        events.add('finish:${update.exportInProgress}');
        exportInProgress = update.exportInProgress;
        operation = update.operation;
      },
      scheduleNoticeDismiss: () => events.add('schedule-dismiss'),
      notifyExportEnd: () => events.add('export-end'),
    );

    expect(events, const [
      'cancel-dismiss',
      'start',
      'run',
      'result:bridgeError:false',
      'finish:false',
      'export-end',
    ]);
    expect(exportInProgress, isFalse);
    expect(operation.error?.detail, contains('write failed'));
  });

  test('post-start operation read failure still settles export lease',
      () async {
    final readError = StateError('export operation owner read failed');
    var operation = const UiOperationState.idle();
    var operationReads = 0;
    var exportInProgress = false;
    final events = <String>[];
    final coordinator = _coordinator(
      exportDiagnostics: ({
        required current,
        required canContinue,
        required profile,
        required pathProbe,
        required compiledPreview,
        required startupSelfTest,
        required evidenceLevel,
        required buildReport,
        required maxObservations,
        required maxMetricSamples,
      }) async {
        events.add('run');
        return DiagnosticExportCoordinatorResult(
          uiUpdate: diagnosticExportResultUpdate(
            current: current,
            exported: true,
          ),
        );
      },
    );

    await expectLater(
      coordinator.export(
        isExportInProgress: () => exportInProgress,
        cancelNoticeDismiss: () {},
        currentOperation: () {
          operationReads += 1;
          if (operationReads == 2) {
            throw readError;
          }
          return operation;
        },
        currentProfile: () => _profile('profile-a'),
        currentPathProbeResult: () => null,
        currentCompiledPreview: () => null,
        currentStartupSelfTest: () => null,
        evidenceLevel: DiagnosticExportEvidenceLevel.summary,
        buildReport: (_) => 'report',
        maxObservations: 1,
        maxMetricSamples: 1,
        isActive: () => true,
        applyStart: (update) {
          events.add('start');
          exportInProgress = update.exportInProgress;
          operation = update.operation;
        },
        applyResult: (_) => events.add('result'),
        applyFinished: (update) {
          events.add('finish');
          exportInProgress = update.exportInProgress;
          operation = update.operation;
        },
        scheduleNoticeDismiss: () {},
        notifyExportEnd: () => events.add('export-end'),
      ),
      throwsA(same(readError)),
    );

    expect(exportInProgress, isFalse);
    expect(events, containsAllInOrder(['start', 'finish', 'export-end']));
    expect(events, isNot(contains('result')));
  });

  test('applyStart failure still settles the attempted export lease', () async {
    final startError = StateError('export start publication failed');
    var operation = const UiOperationState.idle();
    var exportInProgress = false;
    final events = <String>[];
    final coordinator = _coordinator(
      exportDiagnostics: ({
        required current,
        required canContinue,
        required profile,
        required pathProbe,
        required compiledPreview,
        required startupSelfTest,
        required evidenceLevel,
        required buildReport,
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          fail('failed start must not launch export'),
    );

    await expectLater(
      coordinator.export(
        isExportInProgress: () => exportInProgress,
        cancelNoticeDismiss: () {},
        currentOperation: () => operation,
        currentProfile: () => _profile('profile-a'),
        currentPathProbeResult: () => null,
        currentCompiledPreview: () => null,
        currentStartupSelfTest: () => null,
        evidenceLevel: DiagnosticExportEvidenceLevel.summary,
        buildReport: (_) => 'report',
        maxObservations: 1,
        maxMetricSamples: 1,
        isActive: () => true,
        applyStart: (update) {
          exportInProgress = update.exportInProgress;
          operation = update.operation;
          throw startError;
        },
        applyResult: (_) => fail('failed start must not publish result'),
        applyFinished: (update) {
          events.add('finish');
          exportInProgress = update.exportInProgress;
          operation = update.operation;
        },
        scheduleNoticeDismiss: () {},
        notifyExportEnd: () => events.add('export-end'),
      ),
      throwsA(same(startError)),
    );

    expect(exportInProgress, isFalse);
    expect(events, ['finish', 'export-end']);
  });

  test('finish publication failure still emits export end', () async {
    final finishError = StateError('export finish publication failed');
    var operation = const UiOperationState.idle();
    var exportEnds = 0;
    final coordinator = _coordinator(
      exportDiagnostics: ({
        required current,
        required canContinue,
        required profile,
        required pathProbe,
        required compiledPreview,
        required startupSelfTest,
        required evidenceLevel,
        required buildReport,
        required maxObservations,
        required maxMetricSamples,
      }) async =>
          DiagnosticExportCoordinatorResult(
        uiUpdate: diagnosticExportResultUpdate(
          current: current,
          exported: true,
        ),
      ),
    );

    await expectLater(
      coordinator.export(
        isExportInProgress: () => false,
        cancelNoticeDismiss: () {},
        currentOperation: () => operation,
        currentProfile: () => _profile('profile-a'),
        currentPathProbeResult: () => null,
        currentCompiledPreview: () => null,
        currentStartupSelfTest: () => null,
        evidenceLevel: DiagnosticExportEvidenceLevel.summary,
        buildReport: (_) => 'report',
        maxObservations: 1,
        maxMetricSamples: 1,
        isActive: () => true,
        applyStart: (update) => operation = update.operation,
        applyResult: (result) => operation = result.uiUpdate.operation,
        applyFinished: (_) => throw finishError,
        scheduleNoticeDismiss: () {},
        notifyExportEnd: () => exportEnds += 1,
      ),
      throwsA(same(finishError)),
    );

    expect(exportEnds, 1);
  });

  test(
      'late export result settles its lease without overwriting unrelated operation',
      () async {
    final exportStarted = Completer<void>();
    final exportCompletion = Completer<DiagnosticExportCoordinatorResult>();
    final events = <String>[];
    var exportInProgress = false;
    var operation = const UiOperationState.idle();
    late UiOperationState exportOperation;
    final coordinator = _coordinator(
      exportDiagnostics: ({
        required current,
        required canContinue,
        required profile,
        required pathProbe,
        required compiledPreview,
        required startupSelfTest,
        required evidenceLevel,
        required buildReport,
        required maxObservations,
        required maxMetricSamples,
      }) {
        exportOperation = current;
        exportStarted.complete();
        return exportCompletion.future;
      },
    );

    final pending = coordinator.export(
      isExportInProgress: () => exportInProgress,
      cancelNoticeDismiss: () => events.add('cancel-dismiss'),
      currentOperation: () => operation,
      currentProfile: () => _profile('profile-a'),
      currentPathProbeResult: () => null,
      currentCompiledPreview: () => null,
      currentStartupSelfTest: () => null,
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (_) => 'report',
      maxObservations: 200,
      maxMetricSamples: 1000,
      isActive: () => true,
      applyStart: (update) {
        events.add('start');
        exportInProgress = update.exportInProgress;
        operation = update.operation;
      },
      applyResult: (result) {
        events.add('result');
        exportInProgress = result.uiUpdate.exportInProgress;
        operation = result.uiUpdate.operation;
      },
      applyFinished: (update) {
        events.add('finish');
        exportInProgress = update.exportInProgress;
        operation = update.operation;
      },
      scheduleNoticeDismiss: () => events.add('schedule-dismiss'),
      notifyExportEnd: () => events.add('export-end'),
    );

    await exportStarted.future;
    operation = operation.showNotice(UiMessage.text('newer operation'));
    final newerOperation = operation;
    exportCompletion.complete(
      DiagnosticExportCoordinatorResult(
        uiUpdate: diagnosticExportResultUpdate(
          current: exportOperation,
          exported: true,
        ),
      ),
    );
    await pending;

    expect(events, const [
      'cancel-dismiss',
      'start',
      'finish',
      'export-end',
    ]);
    expect(exportInProgress, isFalse);
    expect(operation, same(newerOperation));
    expect(operation.notice?.kind, UiMessageKind.rawText);
    expect(operation.notice?.detail, 'newer operation');
  });

  test('does not apply stale result or finish when page becomes inactive',
      () async {
    final events = <String>[];
    var active = true;
    var exportInProgress = false;
    var operation = const UiOperationState.idle();
    final coordinator = _coordinator(
      exportDiagnostics: ({
        required current,
        required canContinue,
        required profile,
        required pathProbe,
        required compiledPreview,
        required startupSelfTest,
        required evidenceLevel,
        required buildReport,
        required maxObservations,
        required maxMetricSamples,
      }) async {
        events.add('run');
        active = false;
        return DiagnosticExportCoordinatorResult(
          uiUpdate: diagnosticExportResultUpdate(
            current: current,
            exported: true,
          ),
          runtimeConfigSnapshot: _runtimeConfig('fresh'),
        );
      },
    );

    await coordinator.export(
      isExportInProgress: () => exportInProgress,
      cancelNoticeDismiss: () => events.add('cancel-dismiss'),
      currentOperation: () => operation,
      currentProfile: () => _profile('profile-a'),
      currentPathProbeResult: () => null,
      currentCompiledPreview: () => null,
      currentStartupSelfTest: () => null,
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (_) => 'report',
      maxObservations: 200,
      maxMetricSamples: 1000,
      isActive: () => active,
      applyStart: (update) {
        events.add('start');
        exportInProgress = update.exportInProgress;
        operation = update.operation;
      },
      applyResult: (_) => events.add('result'),
      applyFinished: (_) => events.add('finish'),
      scheduleNoticeDismiss: () => events.add('schedule-dismiss'),
      notifyExportEnd: () => events.add('export-end'),
    );

    expect(events, const ['cancel-dismiss', 'start', 'run']);
    expect(exportInProgress, isTrue);
  });

  test('freezes every Flutter report candidate before start listeners',
      () async {
    final owner = runtimeEvidenceOwnerFixture();
    var profile = _profile('profile-a');
    var pathProbe = pathProbeResultFixtureForOwner(
      owner,
      url: 'https://before.example',
    );
    var compiledPreview = _compiledPreviewCandidate('before');
    var startupSelfTest = _startupSelfTestCandidate(
      owner,
      StartupSelfTestOutcome.succeeded,
    );
    DiagnosticFlutterProfileCandidateV1? exportedProfile;
    DiagnosticFlutterPathProbeCandidateV1? exportedPathProbe;
    DiagnosticFlutterCompiledPreviewCandidateV1? exportedCompiledPreview;
    DiagnosticFlutterStartupSelfTestCandidateV1? exportedStartupSelfTest;
    final coordinator = _coordinator(
      exportDiagnostics: ({
        required current,
        required canContinue,
        required profile,
        required pathProbe,
        required compiledPreview,
        required startupSelfTest,
        required evidenceLevel,
        required buildReport,
        required maxObservations,
        required maxMetricSamples,
      }) async {
        exportedProfile = profile;
        exportedPathProbe = pathProbe;
        exportedCompiledPreview = compiledPreview;
        exportedStartupSelfTest = startupSelfTest;
        return DiagnosticExportCoordinatorResult(
          uiUpdate: diagnosticExportResultUpdate(
            current: current,
            exported: true,
          ),
        );
      },
    );

    await coordinator.export(
      isExportInProgress: () => false,
      cancelNoticeDismiss: () {},
      currentOperation: () => const UiOperationState.idle(),
      currentProfile: () => profile,
      currentPathProbeResult: () => pathProbe,
      currentCompiledPreview: () => compiledPreview,
      currentStartupSelfTest: () => startupSelfTest,
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (_) => 'report',
      maxObservations: 200,
      maxMetricSamples: 1000,
      isActive: () => true,
      applyStart: (_) {
        profile = _profile('profile-b');
        pathProbe = pathProbeResultFixtureForOwner(
          owner,
          url: 'https://after.example',
        );
        compiledPreview = _compiledPreviewCandidate('after');
        startupSelfTest = _startupSelfTestCandidate(
          owner,
          StartupSelfTestOutcome.failed,
        );
      },
      applyResult: (_) {},
      applyFinished: (_) {},
      scheduleNoticeDismiss: () {},
      notifyExportEnd: () {},
    );

    expect(exportedProfile?.profileId, 'profile-a');
    expect(exportedProfile?.contentSha256, _profileContentSha256);
    expect(exportedPathProbe?.result.url, 'https://before.example');
    expect(
      () => exportedPathProbe!.result.results.clear(),
      throwsA(isA<UnsupportedError>()),
    );
    expect(exportedCompiledPreview?.configHash, 'before');
    expect(
      exportedStartupSelfTest?.outcome,
      StartupSelfTestOutcome.succeeded,
    );
  });
}

DiagnosticFlutterCompiledPreviewCandidateV1 _compiledPreviewCandidate(
  String hash,
) =>
    DiagnosticFlutterCompiledPreviewCandidateV1(
      preview: CompiledProfilePreview(
        hash: hash,
        config: 'mode: rule\n',
        warnings: const [],
        runtimeRules: const [],
        contentSha256: 'sha256:draft',
        sourceName: 'profile-a.yaml',
        baseProfileId: 'profile-a',
        baseProfileContentSha256: 'sha256:base',
        sourceStateVersion: CoreStateVersionView(
          lineage: 's1:11111111111111111111111111111111',
          generation: 1,
        ),
        smartRouting: true,
        validUntilUnixSeconds: 0,
      ),
      editorCanPreview: true,
      editorContentSha256: 'sha256:draft',
      editorSourceName: 'profile-a.yaml',
      editorProfileId: 'profile-a',
      editorBaseContentSha256: 'sha256:base',
      smartRouting: true,
    );

DiagnosticFlutterStartupSelfTestCandidateV1 _startupSelfTestCandidate(
  RuntimeEvidenceOwner owner,
  StartupSelfTestOutcome outcome,
) =>
    DiagnosticFlutterStartupSelfTestCandidateV1(
      outcome: outcome,
      error: outcome == StartupSelfTestOutcome.failed ? 'failed' : '',
      attemptCount: 1,
      owner: StartupSelfTestOwnerV1(
        runtimeOwner: owner,
        controlPort: 39100,
      ),
    );

DiagnosticExportActionCoordinator _coordinator({
  required DiagnosticExportRunner exportDiagnostics,
}) {
  return DiagnosticExportActionCoordinator(
    exportDiagnostics: exportDiagnostics,
  );
}

class _ExportHarness {
  _ExportHarness(DiagnosticExportRunner runner)
      : coordinator = _coordinator(exportDiagnostics: runner);

  final DiagnosticExportActionCoordinator coordinator;
  final events = <String>[];
  var active = true;
  var exportInProgress = false;
  var operation = const UiOperationState.idle();
  void Function()? afterResult;

  Future<void> export() => coordinator.export(
        isExportInProgress: () => exportInProgress,
        cancelNoticeDismiss: () {},
        currentOperation: () => operation,
        currentProfile: () => _profile('profile-a'),
        currentPathProbeResult: () => null,
        currentCompiledPreview: () => null,
        currentStartupSelfTest: () => null,
        evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
        buildReport: (_) => 'report',
        maxObservations: 200,
        maxMetricSamples: 1000,
        isActive: () => active,
        applyStart: (update) {
          events.add('start');
          exportInProgress = update.exportInProgress;
          operation = update.operation;
        },
        applyResult: (result) {
          events.add('result');
          exportInProgress = result.uiUpdate.exportInProgress;
          operation = result.uiUpdate.operation;
          afterResult?.call();
        },
        applyFinished: (update) {
          events.add('finish');
          exportInProgress = update.exportInProgress;
          operation = update.operation;
        },
        scheduleNoticeDismiss: () => events.add('schedule-dismiss'),
        notifyExportEnd: () => events.add('export-end'),
      );
}

ProfileView _profile(String id) {
  return ProfileView.fromJson({
    'id': id,
    'source_name': '$id.yaml',
    'config_hash': 'hash-$id',
    'content_sha256': _profileContentSha256,
    'content_size_bytes': 128,
  });
}

const _profileContentSha256 =
    'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';

RuntimeConfigView _runtimeConfig(
  String strategy, {
  String profileId = 'profile-a',
}) {
  return RuntimeConfigView.fromJson({
    'profile_id': profileId,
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
