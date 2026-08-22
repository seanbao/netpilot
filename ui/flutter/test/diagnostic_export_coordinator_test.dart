import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/diagnostics/diagnostic_export.dart';
import 'package:netpilot/diagnostics/diagnostic_export_coordinator.dart';
import 'package:netpilot/diagnostics/diagnostic_export_policy.dart';

import 'support/runtime_evidence_fixtures.dart';

void main() {
  for (final boundary in ['heartbeat', 'capture']) {
    for (final lifetimeChange in ['inactive', 'replaced operation']) {
      test('$lifetimeChange during deferred $boundary never opens the writer',
          () async {
        final heartbeat = Completer<void>();
        final runtime = Completer<RuntimeConfigView>();
        final suspended = Completer<void>();
        final owner = const UiOperationState.idle().clearMessages();
        var operation = owner;
        var active = true;
        var captureReads = 0;
        var writerCalls = 0;
        final coordinator = _coordinator(
          sendHeartbeat: (_) {
            if (boundary == 'heartbeat') {
              suspended.complete();
              return heartbeat.future;
            }
            return Future<void>.value();
          },
          loadRuntimeConfig: (
            profileId, {
            required maxObservations,
            required maxMetricSamples,
          }) {
            captureReads += 1;
            suspended.complete();
            return runtime.future;
          },
          exportDiagnostics: (text, {required fileName}) async {
            writerCalls += 1;
            return _exportResult(exported: true, fileName: fileName);
          },
        );

        final pending = coordinator.export(
          current: owner,
          canContinue: () => active && identical(operation, owner),
          profile: _profile('profile-a'),
          evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
          buildReport: (_) => 'valid frozen report',
          maxObservations: 200,
          maxMetricSamples: 1000,
        );
        await suspended.future;
        if (lifetimeChange == 'inactive') {
          active = false;
        } else {
          operation = operation.showNotice(UiMessage.text('newer operation'));
        }
        if (boundary == 'heartbeat') {
          heartbeat.complete();
        } else {
          runtime.complete(_runtimeConfig('balanced'));
        }
        final result = await pending;

        expect(writerCalls, 0);
        expect(captureReads, boundary == 'capture' ? 1 : 0);
        expect(result.isCancelled, isTrue);
        expect(result.exportResult, isNull);
        expect(result.bundle, isNull);
        expect(result.uiUpdate.operation, same(owner));
        expect(result.uiUpdate.operation.notice, isNull);
        expect(result.uiUpdate.operation.error, isNull);
        expect(result.shouldDismissNotice, isFalse);
        expect(
          result.runtimeConfigSnapshot?.runtimePolicy.strategy,
          boundary == 'capture' ? 'balanced' : isNull,
        );
      });
    }
  }

  test('active deferred capture exports the frozen profile and exact owner',
      () async {
    final owner = runtimeEvidenceOwnerFixture();
    final runtime = Completer<RuntimeConfigView>();
    final captureStarted = Completer<void>();
    final observationOwners = <RuntimeEvidenceOwner>[];
    final metricOwners = <RuntimeEvidenceOwner>[];
    var writerCalls = 0;
    var exportedText = '';
    final coordinator = _coordinator(
      loadTunnelStatus: () async => runningTunnelStatusFixtureForOwner(owner),
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) {
        expect(profileId, owner.profileId);
        captureStarted.complete();
        return runtime.future;
      },
      loadRuntimeObservationSnapshot: (
        requestedOwner, {
        required minimumStateVersion,
      }) async {
        observationOwners.add(requestedOwner);
        return _emptyObservationSnapshot(requestedOwner, minimumStateVersion);
      },
      loadRuntimeMetricSampleSnapshot: (
        requestedOwner, {
        required minimumStateVersion,
      }) async {
        metricOwners.add(requestedOwner);
        return _emptyMetricSnapshot(requestedOwner, minimumStateVersion);
      },
      exportDiagnostics: (text, {required fileName}) async {
        writerCalls += 1;
        exportedText = text;
        return _exportResult(exported: true, fileName: fileName);
      },
    );

    final pending = coordinator.export(
      current: const UiOperationState.idle(),
      canContinue: () => true,
      profile: _profile('profile-a'),
      pathProbe: DiagnosticFlutterPathProbeCandidateV1.fromResult(
        pathProbeResultFixtureForOwner(owner, url: 'https://frozen.example'),
      ),
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (capture) =>
          'profile=${capture.profileSnapshot?.id};path=${capture.pathProbeResultSnapshot?.url}',
      maxObservations: 200,
      maxMetricSamples: 1000,
    );
    await captureStarted.future;
    expect(writerCalls, 0);
    runtime.complete(_runtimeConfig('balanced'));
    final result = await pending;

    expect(writerCalls, 1);
    expect(observationOwners, [owner]);
    expect(metricOwners, [owner]);
    expect(result.isCancelled, isFalse);
    expect(result.exportResult?.exported, isTrue);
    expect(result.uiUpdate.operation.notice?.kind,
        UiMessageKind.diagnosticsExported);
    expect(result.runtimeConfigSnapshot?.observationCoverage.owner, owner);
    expect(result.runtimeConfigSnapshot?.metricSampleCoverage.owner, owner);
    expect(result.bundle?.capture.captureVector.core.op127.coverage,
        DiagnosticCoreCoverageV1.exactOwnerSnapshot);
    expect(result.bundle?.capture.captureVector.core.op128.coverage,
        DiagnosticCoreCoverageV1.exactOwnerSnapshot);
    expect(exportedText,
        contains('profile=profile-a;path=https://frozen.example'));
  });

  test('heartbeat failure after lifetime cancellation is not an export error',
      () async {
    final heartbeat = Completer<void>();
    final started = Completer<void>();
    var active = true;
    var writerCalls = 0;
    final coordinator = _coordinator(
      sendHeartbeat: (_) {
        started.complete();
        return heartbeat.future;
      },
      exportDiagnostics: (text, {required fileName}) async {
        writerCalls += 1;
        return _exportResult(exported: true, fileName: fileName);
      },
    );
    final pending = coordinator.export(
      current: const UiOperationState.idle(),
      canContinue: () => active,
      profile: _profile('profile-a'),
      evidenceLevel: DiagnosticExportEvidenceLevel.summary,
      buildReport: (_) => 'unused',
      maxObservations: 200,
      maxMetricSamples: 1000,
    );
    await started.future;
    active = false;
    heartbeat.completeError(StateError('late heartbeat failure'));
    final result = await pending;

    expect(writerCalls, 0);
    expect(result.isCancelled, isTrue);
    expect(result.uiUpdate.operation.error, isNull);
    expect(result.uiUpdate.operation.notice, isNull);
    expect(result.shouldDismissNotice, isFalse);
  });

  for (final writerOutcome in ['success', 'failure']) {
    test('late writer $writerOutcome after operation replacement stays silent',
        () async {
      final writer = Completer<ExportDiagnosticsResultView>();
      final writerStarted = Completer<void>();
      final owner = const UiOperationState.idle().clearMessages();
      var operation = owner;
      var writerCalls = 0;
      final coordinator = _coordinator(
        exportDiagnostics: (text, {required fileName}) {
          writerCalls += 1;
          writerStarted.complete();
          return writer.future;
        },
      );
      final pending = coordinator.export(
        current: owner,
        canContinue: () => identical(operation, owner),
        profile: null,
        evidenceLevel: DiagnosticExportEvidenceLevel.summary,
        buildReport: (_) => 'report',
        maxObservations: 200,
        maxMetricSamples: 1000,
      );
      await writerStarted.future;
      operation = operation.showNotice(UiMessage.text('newer operation'));
      if (writerOutcome == 'success') {
        writer.complete(_exportResult(exported: true, fileName: 'report.txt'));
      } else {
        writer.completeError(StateError('late writer failure'));
      }
      final result = await pending;

      expect(writerCalls, 1);
      expect(result.isCancelled, isTrue);
      expect(result.exportResult, isNull);
      expect(result.uiUpdate.operation, same(owner));
      expect(result.uiUpdate.operation.error, isNull);
      expect(result.uiUpdate.operation.notice, isNull);
      expect(result.shouldDismissNotice, isFalse);
    });
  }

  test('actual file picker cancellation retains its cancellation notice',
      () async {
    final coordinator = _coordinator(
      exportDiagnostics: (text, {required fileName}) async =>
          _exportResult(exported: false, fileName: fileName),
    );
    final result = await coordinator.export(
      current: const UiOperationState.idle(),
      canContinue: () => true,
      profile: null,
      evidenceLevel: DiagnosticExportEvidenceLevel.summary,
      buildReport: (_) => 'report',
      maxObservations: 200,
      maxMetricSamples: 1000,
    );

    expect(result.isCancelled, isFalse);
    expect(result.exportResult?.exported, isFalse);
    expect(result.uiUpdate.operation.notice?.kind,
        UiMessageKind.diagnosticsExportCancelled);
    expect(result.shouldDismissNotice, isTrue);
  });

  test('exports diagnostics with fresh runtime snapshot and stable filename',
      () async {
    final events = <String>[];
    var exportedText = '';
    var exportedFileName = '';
    var requestedProfileId = '';
    var requestedObservations = 0;
    var requestedSamples = 0;
    var tunnelStatusReads = 0;
    var preferenceReads = 0;
    CoreStateVersionView? requestedProfileDetailMinimum;
    final coordinator = _coordinator(
      sendHeartbeat: (reason) async => events.add('heartbeat:$reason'),
      loadTunnelStatus: () async {
        tunnelStatusReads += 1;
        events.add('tunnel:$tunnelStatusReads');
        return _status();
      },
      loadHostDiagnostics: () async {
        events.add('host');
        return HostDiagnosticsView(observedAt: 123);
      },
      loadUiPreferences: () async {
        preferenceReads += 1;
        events.add('preferences:$preferenceReads');
        return const UiPreferencesView(
          language: 'en',
          smartRouting: true,
          generation: 1,
        );
      },
      loadNotificationPermission: () async {
        events.add('notification');
        return NotificationPermissionView(
          granted: true,
          required: true,
          requested: false,
        );
      },
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async {
        events.add('runtime:$profileId');
        requestedProfileId = profileId;
        requestedObservations = maxObservations;
        requestedSamples = maxMetricSamples;
        return _runtimeConfig('latency_first');
      },
      loadProfileDetail: (
        profileId, {
        required expectedContentSha256,
        required minimumStateVersion,
      }) async {
        events.add('profile-detail:$profileId');
        requestedProfileDetailMinimum = minimumStateVersion;
        return _profileDetail(
          profileId,
          expectedContentSha256,
          minimumStateVersion,
        );
      },
      exportDiagnostics: (text, {required fileName}) async {
        events.add('export:$fileName');
        exportedText = text;
        exportedFileName = fileName;
        return _exportResult(exported: true, fileName: fileName);
      },
    );

    final result = await coordinator.export(
      current: const UiOperationState.idle(),
      canContinue: () => true,
      profile: _profile('profile-a'),
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (capture) =>
          'strategy=${capture.runtimeConfigSnapshot?.runtimePolicy.strategy}',
      maxObservations: 200,
      maxMetricSamples: 1000,
    );

    expect(events, [
      'heartbeat:export_start',
      'tunnel:1',
      'preferences:1',
      'host',
      'notification',
      'runtime:profile-a',
      'profile-detail:profile-a',
      'preferences:2',
      'tunnel:2',
      'export:netpilot-diagnostics-20260703-040506.txt',
    ]);
    expect(requestedProfileId, 'profile-a');
    expect(requestedObservations, 200);
    expect(requestedSamples, 1000);
    expect(
      requestedProfileDetailMinimum,
      _runtimeConfig('latency_first').stateVersion,
    );
    expect(exportedFileName, 'netpilot-diagnostics-20260703-040506.txt');
    expect(exportedText, contains('strategy=latency_first'));
    expect(
        result.runtimeConfigSnapshot?.runtimePolicy.strategy, 'latency_first');
    expect(result.exportResult?.exported, isTrue);
    expect(result.uiUpdate.operation.notice?.kind,
        UiMessageKind.diagnosticsExported);
    expect(result.shouldDismissNotice, isTrue);
  });

  test('binds the suggested filename to the capture completion instant',
      () async {
    final instants = [
      DateTime(2026, 7, 3, 4, 5, 6),
      DateTime(2026, 7, 3, 4, 5, 7),
      DateTime(2026, 7, 3, 4, 5, 8),
    ];
    var clockReads = 0;
    var exportedFileName = '';
    final coordinator = _coordinator(
      now: () => instants[clockReads++],
      exportDiagnostics: (text, {required fileName}) async {
        exportedFileName = fileName;
        return _exportResult(exported: true, fileName: fileName);
      },
    );

    final result = await coordinator.export(
      current: const UiOperationState.idle(),
      canContinue: () => true,
      profile: null,
      evidenceLevel: DiagnosticExportEvidenceLevel.summary,
      buildReport: (capture) => capture.reportGeneratedAtIso,
      maxObservations: 200,
      maxMetricSamples: 1000,
    );

    expect(clockReads, 2);
    expect(exportedFileName, 'netpilot-diagnostics-20260703-040507.txt');
    expect(
      result.bundle?.capture.reportGeneratedAtUnixMs,
      instants[1].millisecondsSinceEpoch,
    );
  });

  test('keeps exporting when runtime refresh fails and records the error',
      () async {
    var exportedText = '';
    final coordinator = _coordinator(
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async {
        throw StateError('runtime refresh failed');
      },
      exportDiagnostics: (text, {required fileName}) async {
        exportedText = text;
        return _exportResult(exported: true, fileName: fileName);
      },
    );

    final result = await coordinator.export(
      current: const UiOperationState.idle(),
      canContinue: () => true,
      profile: _profile('profile-a'),
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (capture) =>
          'runtime=${capture.runtimeConfigSnapshot == null ? 'none' : 'present'}',
      maxObservations: 200,
      maxMetricSamples: 1000,
    );

    expect(result.runtimeConfigSnapshot, isNull);
    expect(result.uiUpdate.operation.notice?.kind,
        UiMessageKind.diagnosticsExported);
    expect(exportedText, contains('runtime=none'));
    expect(
      exportedText,
      contains(
        'diagnostics_runtime_refresh_error=<redacted-free-text>',
      ),
    );
  });

  test('maps export writer failure to bridge error update', () async {
    final coordinator = _coordinator(
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async {
        return _runtimeConfig('manual_order');
      },
      exportDiagnostics: (text, {required fileName}) async {
        throw StateError('file write failed');
      },
    );

    final result = await coordinator.export(
      current: const UiOperationState.idle(),
      canContinue: () => true,
      profile: _profile('profile-a'),
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (capture) =>
          'strategy=${capture.runtimeConfigSnapshot?.runtimePolicy.strategy}',
      maxObservations: 200,
      maxMetricSamples: 1000,
    );

    expect(
        result.runtimeConfigSnapshot?.runtimePolicy.strategy, 'manual_order');
    expect(result.exportResult, isNull);
    expect(result.bundle, isNull);
    expect(result.uiUpdate.operation.error?.kind, UiMessageKind.bridgeError);
    expect(
        result.uiUpdate.operation.error?.detail, contains('file write failed'));
    expect(result.shouldDismissNotice, isFalse);
  });

  test('skips runtime refresh when no profile is active', () async {
    var refreshCalled = false;
    final coordinator = _coordinator(
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async {
        refreshCalled = true;
        return _runtimeConfig('unused');
      },
    );

    final result = await coordinator.export(
      current: const UiOperationState.idle(),
      canContinue: () => true,
      profile: null,
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (capture) =>
          'runtime=${capture.runtimeConfigSnapshot == null ? 'none' : 'set'}',
      maxObservations: 200,
      maxMetricSamples: 1000,
    );

    expect(refreshCalled, isFalse);
    expect(result.runtimeConfigSnapshot, isNull);
    expect(result.uiUpdate.operation.notice?.kind,
        UiMessageKind.diagnosticsExported);
  });

  test('maps heartbeat failure before export to bridge error update', () async {
    var tunnelStatusCalled = false;
    var hostDiagnosticsCalled = false;
    var exportCalled = false;
    final coordinator = _coordinator(
      sendHeartbeat: (reason) async {
        throw StateError('heartbeat failed');
      },
      loadTunnelStatus: () async {
        tunnelStatusCalled = true;
        return _status();
      },
      loadHostDiagnostics: () async {
        hostDiagnosticsCalled = true;
        return HostDiagnosticsView(observedAt: 123);
      },
      exportDiagnostics: (text, {required fileName}) async {
        exportCalled = true;
        return _exportResult(exported: true, fileName: fileName);
      },
    );

    final result = await coordinator.export(
      current: const UiOperationState.idle(),
      canContinue: () => true,
      profile: _profile('profile-a'),
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (capture) => 'unused',
      maxObservations: 200,
      maxMetricSamples: 1000,
    );

    expect(tunnelStatusCalled, isFalse);
    expect(hostDiagnosticsCalled, isFalse);
    expect(exportCalled, isFalse);
    expect(result.runtimeConfigSnapshot, isNull);
    expect(
        result.uiUpdate.operation.error?.detail, contains('heartbeat failed'));
  });

  test('does not reuse cached OP218 data when the direct read fails', () async {
    var exportedText = '';
    final coordinator = _coordinator(
      loadHostDiagnostics: () async {
        throw StateError('OP218 unavailable');
      },
      exportDiagnostics: (text, {required fileName}) async {
        exportedText = text;
        return _exportResult(exported: true, fileName: fileName);
      },
    );

    final result = await coordinator.export(
      current: const UiOperationState.idle(),
      canContinue: () => true,
      profile: _profile('profile-a'),
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (capture) {
        expect(capture.hostDiagnostics, isNull);
        return 'host_diagnostics_available=false';
      },
      maxObservations: 200,
      maxMetricSamples: 1000,
    );

    expect(result.exportResult?.exported, isTrue);
    expect(exportedText, contains('host_diagnostics_available=false'));
    expect(exportedText, contains('diagnostics_host_capture_available=false'));
    expect(
      exportedText,
      contains(
        'diagnostics_host_refresh_error=<redacted-free-text>',
      ),
    );
  });

  test('refuses to write when OP214 authority changes around capture',
      () async {
    var statusReads = 0;
    var exportCalled = false;
    final coordinator = _coordinator(
      loadTunnelStatus: () async {
        statusReads += 1;
        return _status(hostGeneration: statusReads);
      },
      exportDiagnostics: (text, {required fileName}) async {
        exportCalled = true;
        return _exportResult(exported: true, fileName: fileName);
      },
    );

    final result = await coordinator.export(
      current: const UiOperationState.idle(),
      canContinue: () => true,
      profile: _profile('profile-a'),
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (_) => 'must not build',
      maxObservations: 200,
      maxMetricSamples: 1000,
    );

    expect(statusReads, 2);
    expect(exportCalled, isFalse);
    expect(result.bundle, isNull);
    expect(
      result.uiUpdate.operation.error?.detail,
      contains('OP214 durable tunnel authority changed during capture'),
    );
  });

  test('profile mismatch stops before OP218 Core and file writes', () async {
    final events = <String>[];
    final coordinator = _coordinator(
      sendHeartbeat: (reason) async => events.add('heartbeat:$reason'),
      loadTunnelStatus: () async {
        events.add('tunnel');
        return _activeStatus('profile-a');
      },
      loadHostDiagnostics: () async {
        events.add('host');
        return HostDiagnosticsView(observedAt: 123);
      },
      loadRuntimeConfig: (
        profileId, {
        required maxObservations,
        required maxMetricSamples,
      }) async {
        events.add('runtime');
        return _runtimeConfig('wrong-profile', profileId: profileId);
      },
      exportDiagnostics: (text, {required fileName}) async {
        events.add('export');
        return _exportResult(exported: true, fileName: fileName);
      },
    );

    final result = await coordinator.export(
      current: const UiOperationState.idle(),
      canContinue: () => true,
      profile: _profile('profile-b'),
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (_) => 'must not build',
      maxObservations: 200,
      maxMetricSamples: 1000,
    );

    expect(events, ['heartbeat:export_start', 'tunnel']);
    expect(result.bundle, isNull);
    expect(result.exportResult, isNull);
    expect(
      result.uiUpdate.operation.error?.detail,
      contains('Flutter profile does not match durable Host profile'),
    );
  });

  test('strips a stale path probe before report and file generation', () async {
    final status = _activeStatus('profile-a');
    final staleOwner = runtimeEvidenceOwnerFixture(
      sessionGeneration: 7,
      sessionRevision: 11,
      sessionUpdatedAt: 1000,
      artifactSha256:
          'eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee',
    );
    const sentinel = 'stale-owner.example';
    var exportedText = '';
    final coordinator = _coordinator(
      loadTunnelStatus: () async => status,
      exportDiagnostics: (text, {required fileName}) async {
        exportedText = text;
        return _exportResult(exported: true, fileName: fileName);
      },
    );

    final result = await coordinator.export(
      current: const UiOperationState.idle(),
      canContinue: () => true,
      profile: _profile('profile-a'),
      pathProbe: DiagnosticFlutterPathProbeCandidateV1.fromResult(
        pathProbeResultFixtureForOwner(
          staleOwner,
          url: 'https://$sentinel/check',
        ),
      ),
      evidenceLevel: DiagnosticExportEvidenceLevel.fullConnectionEvidence,
      buildReport: (capture) =>
          'path_probe=${capture.pathProbeResultSnapshot?.url ?? 'none'}',
      maxObservations: 200,
      maxMetricSamples: 1000,
    );

    expect(result.exportResult?.exported, isTrue);
    expect(result.bundle?.capture.pathProbeResultSnapshot, isNull);
    expect(
      result.bundle?.capture.captureVector.flutterContext.pathProbeBinding,
      DiagnosticFlutterPathProbeBindingV1.ownerMismatch,
    );
    expect(exportedText, contains('path_probe=none'));
    expect(exportedText, isNot(contains(sentinel)));
  });
}

DiagnosticExportCoordinator _coordinator({
  DiagnosticExportHeartbeatSender? sendHeartbeat,
  DiagnosticExportTunnelStatusLoader? loadTunnelStatus,
  DiagnosticExportHostDiagnosticsLoader? loadHostDiagnostics,
  DiagnosticExportUiPreferencesLoader? loadUiPreferences,
  DiagnosticExportNotificationPermissionLoader? loadNotificationPermission,
  RuntimeConfigSnapshotLoader? loadRuntimeConfig,
  DiagnosticExportProfileDetailLoader? loadProfileDetail,
  RuntimeObservationSnapshotLoader? loadRuntimeObservationSnapshot,
  RuntimeMetricSampleSnapshotLoader? loadRuntimeMetricSampleSnapshot,
  RuntimeChangeSnapshotLoader? loadRuntimeChangeSnapshot,
  DiagnosticExportWriter? exportDiagnostics,
  DiagnosticExportClock? now,
}) {
  return DiagnosticExportCoordinator(
    sendHeartbeat: sendHeartbeat ?? (_) async {},
    loadTunnelStatus: loadTunnelStatus ?? () async => _status(),
    loadHostDiagnostics:
        loadHostDiagnostics ?? () async => HostDiagnosticsView(observedAt: 123),
    loadUiPreferences: loadUiPreferences ??
        () async => const UiPreferencesView(
              language: 'en',
              smartRouting: true,
              generation: 1,
            ),
    loadNotificationPermission: loadNotificationPermission ??
        () async => NotificationPermissionView(
              granted: true,
              required: true,
              requested: false,
            ),
    loadRuntimeConfig: loadRuntimeConfig ??
        (
          profileId, {
          required maxObservations,
          required maxMetricSamples,
        }) async {
          return _runtimeConfig('balanced');
        },
    loadProfileDetail: loadProfileDetail ??
        (
          profileId, {
          required expectedContentSha256,
          required minimumStateVersion,
        }) async =>
            _profileDetail(
              profileId,
              expectedContentSha256,
              minimumStateVersion,
            ),
    loadRuntimeObservationSnapshot: loadRuntimeObservationSnapshot ??
        (
          owner, {
          required minimumStateVersion,
        }) async {
          throw StateError('exact runtime observation loader was unexpected');
        },
    loadRuntimeMetricSampleSnapshot: loadRuntimeMetricSampleSnapshot ??
        (
          owner, {
          required minimumStateVersion,
        }) async {
          throw StateError(
            'exact runtime metric-sample loader was unexpected',
          );
        },
    loadRuntimeChangeSnapshot: loadRuntimeChangeSnapshot ??
        (
          profileId, {
          required minimumStateVersion,
        }) async {
          return RuntimeChangeSnapshotView(
            profileId: profileId,
            changes: const [],
            coverage: RuntimeChangeCoverageView.exactProfileSnapshot(
              profileId: profileId,
              returnedCount: 0,
              sourceTotal: 0,
              drainComplete: true,
              retentionSaturated: false,
              snapshotStateVersion: minimumStateVersion,
              snapshotId: 'rcs1_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA',
              snapshotAt: 1,
              pageCount: 1,
            ),
          );
        },
    exportDiagnostics: exportDiagnostics ??
        (text, {required fileName}) async {
          return _exportResult(exported: true, fileName: fileName);
        },
    now: now ?? () => DateTime(2026, 7, 3, 4, 5, 6),
  );
}

DiagnosticFlutterProfileCandidateV1 _profile(String id) =>
    DiagnosticFlutterProfileCandidateV1.fromProfile(
      ProfileView.fromJson({
        'id': id,
        'source_name': '$id.yaml',
        'config_hash': 'hash-$id',
        'content_sha256': _profileContentSha256,
        'content_size_bytes': 128,
      }),
    );

RuntimeObservationSnapshotView _emptyObservationSnapshot(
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
        snapshotAt: 1000,
        pageCount: 1,
      ),
    );

RuntimeMetricSampleSnapshotView _emptyMetricSnapshot(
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
        snapshotAt: 1000,
        pageCount: 1,
      ),
    );

ProfileDetailView _profileDetail(
  String profileId,
  String contentSha256,
  CoreStateVersionView stateVersion,
) =>
    ProfileDetailView(
      profile: ProfileView.fromJson({
        'id': profileId,
        'source_name': '$profileId.yaml',
        'config_hash': 'hash-$profileId',
        'content_sha256': contentSha256,
        'content_size_bytes': 128,
      }),
      updatedAt: 1,
      stateVersion: stateVersion,
    );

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

TunnelStatusView _status({int hostGeneration = 1}) {
  return TunnelStatusView(
    lifecycle: TunnelLifecycleView(
      state: TunnelLifecycleStateView.stopped,
      session: const TunnelSessionIdentityView.absent(),
      hostStateVersion: HostStateVersionView(
        lineage: 'h1:11111111111111111111111111111111',
        generation: hostGeneration,
      ),
      artifactApply: const TunnelArtifactApplyView.notRequired(),
    ),
    runtime: const TunnelRuntimeView(
      transition: TunnelTransitionView(
        phase: TunnelTransitionPhaseView.idle,
      ),
    ),
  );
}

TunnelStatusView _activeStatus(String profileId) {
  final session = TunnelSessionCursorView(
    opaqueId:
        'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
    generation: 7,
    revision: 11,
    updatedAt: 1000,
  );
  final coreVersion = CoreStateVersionView(
    lineage: 's1:11111111111111111111111111111111',
    generation: 1,
  );
  final artifact = TunnelArtifactIdentityView(
    configSha256:
        'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
    sourceStateVersion: coreVersion,
    smartRouting: true,
  );
  return TunnelStatusView(
    lifecycle: TunnelLifecycleView(
      state: TunnelLifecycleStateView.running,
      session: TunnelSessionIdentityView.session(session),
      profileId: profileId,
      hostStateVersion: HostStateVersionView(
        lineage: 'h1:11111111111111111111111111111111',
        generation: 1,
      ),
      artifactApply: TunnelArtifactApplyView.checked(
        state: TunnelArtifactApplyStateView.applied,
        targetCoreStateVersion: coreVersion,
        appliedCoreStateVersion: coreVersion,
        desiredArtifact: artifact,
        appliedArtifact: artifact,
      ),
    ),
    runtime: const TunnelRuntimeView(
      transition: TunnelTransitionView(
        phase: TunnelTransitionPhaseView.idle,
      ),
    ),
  );
}

ExportDiagnosticsResultView _exportResult({
  required bool exported,
  required String fileName,
}) {
  return ExportDiagnosticsResultView(
    exported: exported,
    fileName: fileName,
    uri: exported ? 'content://netpilot/$fileName' : '',
  );
}
