import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as control;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';

import '../fixtures/sample_config.dart';
import 'control_v1_adapters.dart';
import 'control_v1_client.dart';
import 'control_v1_host_binding.dart';
import 'control_v1_path_probe_adapter.dart';
import 'control_v1_tunnel_artifact_capability.dart';
import 'mock_bridge.dart';
import 'models.dart';
import 'daily_use_models.dart';
import 'target_evidence_models.dart';
import 'runtime_dns_models.dart';
import 'profile_catalog_loader.dart';

typedef MockControlBeforeStartTunnel = Future<void> Function();
typedef MockTargetVerification = FutureOr<control.VerifyRuntimeTargetResponse>
    Function(control.VerifyRuntimeTargetRequest request);

/// Development client that exercises the same binary control.v1 stack as the
/// production Android transport. Only the in-process host is mocked.
class MockNetPilotControlV1Client extends NetPilotControlV1Client {
  // Lifecycle features use focused typed-port fakes in their own tests; this
  // legacy development Host must not advertise unimplemented operations.
  @override
  DnsDiagnosticsClientPort? get dnsDiagnosticsClient => null;
  @override
  DailyUseClientPort? get dailyUse => null;
  @override
  TargetEvidenceClientPort? get targetEvidenceClient => null;
  MockNetPilotControlV1Client({
    required ControlV1HostBinding hostBinding,
    MockControlBeforeStartTunnel? beforeStartTunnel,
    Map<String, List<String>> liveSelectorMembers = const {},
    MockTargetVerification? targetVerification,
    super.profileCatalogPageSize = ProfileCatalogLoader.defaultPageSize,
  }) : super(
          hostBinding: hostBinding.withExchange(
            _MockControlV1Host(
              _MockControlV1Service(beforeStartTunnel: beforeStartTunnel),
              liveSelectorMembers: liveSelectorMembers,
              targetVerification: targetVerification,
            ).exchange,
          ),
          clientName: 'netpilot-flutter-mock',
        );
}

final class _MockRuntimeObservationSnapshot {
  _MockRuntimeObservationSnapshot({
    required reads.RuntimeEvidenceOwner owner,
    required List<reads.RuntimeObservation> observations,
    required this.sourceTotal,
    required common.StateVersion stateVersion,
    required this.snapshotId,
    required this.snapshotUnixMs,
    required this.sourceRetentionSaturated,
    required this.pageSize,
  })  : owner = owner.clone(),
        observations = List.unmodifiable(
          observations.map((observation) => observation.clone()),
        ),
        stateVersion = stateVersion.clone();

  final reads.RuntimeEvidenceOwner owner;
  final List<reads.RuntimeObservation> observations;
  final int sourceTotal;
  final common.StateVersion stateVersion;
  final String snapshotId;
  final int snapshotUnixMs;
  final bool sourceRetentionSaturated;
  final int pageSize;
  final Map<int, String> tokensByOffset = {};
}

final class _MockRuntimeObservationCursor {
  const _MockRuntimeObservationCursor({
    required this.snapshotId,
    required this.offset,
  });

  final String snapshotId;
  final int offset;
}

final class _MockRuntimeMetricSampleSnapshot {
  _MockRuntimeMetricSampleSnapshot({
    required reads.RuntimeEvidenceOwner owner,
    required List<reads.MetricSample> samples,
    required this.sourceTotal,
    required common.StateVersion stateVersion,
    required this.snapshotId,
    required this.snapshotUnixMs,
    required this.sourceRetentionSaturated,
    required this.pageSize,
  })  : owner = owner.clone(),
        samples = List.unmodifiable(samples.map((sample) => sample.clone())),
        stateVersion = stateVersion.clone();

  final reads.RuntimeEvidenceOwner owner;
  final List<reads.MetricSample> samples;
  final int sourceTotal;
  final common.StateVersion stateVersion;
  final String snapshotId;
  final int snapshotUnixMs;
  final bool sourceRetentionSaturated;
  final int pageSize;
  final Map<int, String> tokensByOffset = {};
}

final class _MockRuntimeChangeSnapshot {
  _MockRuntimeChangeSnapshot({
    required this.profileId,
    required List<reads.RuntimeChange> changes,
    required common.StateVersion stateVersion,
    required this.snapshotId,
    required this.snapshotUnixMs,
    required this.sourceRetentionSaturated,
    required this.pageSize,
  })  : changes = List.unmodifiable(changes.map((change) => change.clone())),
        stateVersion = stateVersion.clone();

  final String profileId;
  final List<reads.RuntimeChange> changes;
  final common.StateVersion stateVersion;
  final String snapshotId;
  final int snapshotUnixMs;
  final bool sourceRetentionSaturated;
  final int pageSize;
  final Map<int, String> tokensByOffset = {};
}

final class _MockControlV1Host {
  _MockControlV1Host(this._service,
      {required Map<String, List<String>> liveSelectorMembers,
      required MockTargetVerification? targetVerification})
      : _liveSelectorMembers = {
          for (final entry in liveSelectorMembers.entries)
            entry.key: List.unmodifiable(entry.value),
        },
        _targetVerification = targetVerification;

  final _MockControlV1Service _service;
  final Map<String, List<String>> _liveSelectorMembers;
  final MockTargetVerification? _targetVerification;
  final Map<String, common.MutationReceipt> _coreMutations = {};
  final Map<String, control.SetSelectorGroupSelectionResponse>
      _selectorCommits = {};
  final Map<String, String> _saveMutationProfileIds = {};
  final Map<String, _MockRuntimeObservationSnapshot>
      _runtimeObservationSnapshots = {};
  final Map<String, _MockRuntimeObservationCursor> _runtimeObservationCursors =
      {};
  int _runtimeObservationSnapshotNonce = 0;
  final Map<String, _MockRuntimeMetricSampleSnapshot>
      _runtimeMetricSampleSnapshots = {};
  final Map<String, _MockRuntimeObservationCursor> _runtimeMetricSampleCursors =
      {};
  int _runtimeMetricSampleSnapshotNonce = 0;
  final Map<String, _MockRuntimeChangeSnapshot> _runtimeChangeSnapshots = {};
  final Map<String, _MockRuntimeObservationCursor> _runtimeChangeCursors = {};
  int _runtimeChangeSnapshotNonce = 0;
  common.TunnelArtifactHostExecutionCapability?
      _negotiatedTunnelArtifactCapability;

  Future<Uint8List> exchange(Uint8List bytes, Duration timeout) =>
      _exchange(bytes).timeout(timeout);

  Future<Uint8List> _exchange(Uint8List bytes) async {
    final request = control.RequestEnvelope.fromBuffer(bytes);
    final completedAt = DateTime.now().millisecondsSinceEpoch;
    try {
      final response = switch (request.whichRequest()) {
        control.RequestEnvelope_Request.negotiate =>
          _negotiate(request.negotiate),
        control.RequestEnvelope_Request.execute => await _execute(
            request.execute,
            request.hasMutationRef() ? request.mutationRef : null,
            request.hasProfileContentLease()
                ? request.profileContentLease
                : null,
          ),
        control.RequestEnvelope_Request.cancel => control.ResponseEnvelope(
            cancel: common.CancelResponse(
              targetRequestId: request.cancel.targetRequestId,
              disposition:
                  common.CancelDisposition.CANCEL_DISPOSITION_NOT_CANCELLABLE,
            ),
          ),
        control.RequestEnvelope_Request.notSet => throw const FormatException(
            'mock control.v1 request omitted its typed payload',
          ),
      };
      response
        ..protocolVersion = netPilotProtocolVersion
        ..schemaFingerprint = netPilotSchemaFingerprint
        ..requestId = request.requestId
        ..completedUnixMs = Int64(completedAt);
      if (request.hasTraceContext()) {
        response.traceContext = request.traceContext.clone();
      }
      return Uint8List.fromList(response.writeToBuffer());
    } on NetPilotControlV1Exception catch (error) {
      return _errorResponse(request, completedAt, error).writeToBuffer();
    } on FormatException catch (error) {
      return _errorResponse(
        request,
        completedAt,
        NetPilotControlV1Exception(error.message),
      ).writeToBuffer();
    } on StateError catch (error) {
      return _errorResponse(
        request,
        completedAt,
        NetPilotControlV1Exception(error.message),
      ).writeToBuffer();
    }
  }

  control.ResponseEnvelope _negotiate(common.NegotiateRequest request) {
    final tunnelArtifactCapability =
        _mockTunnelArtifactHostExecutionCapability(request.platform);
    _negotiatedTunnelArtifactCapability = tunnelArtifactCapability.clone();
    final operations = request.requestedOperations
        .where((operation) =>
            operation != common.Operation.OPERATION_UNSPECIFIED &&
            !(operation.value >= 134 && operation.value <= 140) &&
            !(operation.value >= 220 && operation.value <= 224))
        .map((operation) {
      final enabled =
          operation == common.Operation.OPERATION_VERIFY_RUNTIME_TARGET
              ? _targetVerification != null
              : !_unimplementedTargetEvidenceOperations.contains(operation);
      return common.OperationCapability(
        operation: operation,
        owner: controlV1OperationOwner(operation),
        enabled: enabled,
        cancellable: false,
        mutationRefRequired: _mutationOperations.contains(operation),
        maxRequestBytes: enabled ? 64 * 1024 : 0,
        maxResponseBytes: enabled ? 2 * 1024 * 1024 : 0,
        tunnelArtifactHostExecutionCapability: operation ==
                    common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT ||
                operation == common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT
            ? tunnelArtifactCapability.clone()
            : null,
      );
    }).toList(growable: false);
    return control.ResponseEnvelope(
      negotiate: common.NegotiateResponse(
        selectedProtocolVersion: netPilotProtocolVersion,
        schemaFingerprint: netPilotSchemaFingerprint,
        platform: request.platform,
        platformVersion: 'mock',
        coreVersion: 'mock',
        diagnosticSchemaVersion: 11,
        features: const [
          'binary_exchange',
          'structured_errors',
          'typed_platform_reads',
          'truthful_cancel_disposition',
        ],
        limits: common.TransportLimits(
          maxRequestBytes: 64 * 1024,
          maxResponseBytes: 2 * 1024 * 1024,
          maxInFlightRequests: 2,
          defaultDeadlineMs: 5000,
        ),
        operations: operations,
      ),
    );
  }

  Future<control.ResponseEnvelope> _execute(
    control.ExecuteRequest request,
    common.MutationRef? mutationRef,
    reads.ProfileContentLease? profileContentLease,
  ) async {
    final operation = _operationFor(request.whichOperation());
    final configuredError = MockBridge.operationError(operation);
    if (configuredError != null) {
      throw NetPilotControlV1Exception(
        configuredError,
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
      );
    }
    final result = await _executeResult(
      request,
      mutationRef,
      profileContentLease,
    );
    return control.ResponseEnvelope(execute: result);
  }

  Future<control.ExecuteResponse> _executeResult(
    control.ExecuteRequest request,
    common.MutationRef? mutationRef,
    reads.ProfileContentLease? profileContentLease,
  ) async {
    switch (request.whichOperation()) {
      case control.ExecuteRequest_Operation.importProfile:
        final value = request.importProfile;
        final lease = _profileContentLeaseView(profileContentLease!);
        _requireProfileContentDescriptor(
          value.contentDescriptor,
          lease.descriptor,
        );
        return control.ExecuteResponse(
          importProfile: reads.ImportProfileResponse(
            profile: _profileProto(await _service.importStagedProfile(
              lease,
              sourceName: value.sourceName,
            )),
          ),
        );
      case control.ExecuteRequest_Operation.saveProfile:
        final value = request.saveProfile;
        final ref = mutationRef!;
        final committedProfileId = _saveMutationProfileIds[ref.logicalId];
        final committedReceipt = _coreMutations[ref.logicalId];
        if (committedProfileId != null && committedReceipt != null) {
          return control.ExecuteResponse(
            saveProfile: reads.SaveProfileResponse(
              profileId: committedProfileId,
              mutation: committedReceipt.clone(),
            ),
          );
        }
        if (profileContentLease == null) {
          throw const NetPilotControlV1Exception(
            'new mock profile save requires a content lease',
            code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
          );
        }
        final lease = _profileContentLeaseView(profileContentLease);
        _requireProfileContentDescriptor(
          value.contentDescriptor,
          lease.descriptor,
        );
        final commit = await _service.saveStagedProfile(
          lease,
          sourceName: value.sourceName,
          profileId: value.hasProfileId() ? value.profileId : null,
          expectedProfileContentSha256: value.hasExpectedProfileContentSha256()
              ? value.expectedProfileContentSha256
              : null,
          resumeHandle: NetPilotMutationHandle(ref),
        );
        _service._pruneSelectorOverrides(commit.profileId);
        final receipt = _commitCore(
          ref,
          stateVersion: commit.stateVersion,
        );
        _saveMutationProfileIds[ref.logicalId] = commit.profileId;
        return control.ExecuteResponse(
          saveProfile: reads.SaveProfileResponse(
            profileId: commit.profileId,
            mutation: receipt,
          ),
        );
      case control.ExecuteRequest_Operation.listProfiles:
        final snapshot = await _service.listProfiles();
        return control.ExecuteResponse(
          listProfiles: _profileCatalogPageProto(
            snapshot,
            request.listProfiles,
          ),
        );
      case control.ExecuteRequest_Operation.getProfileContent:
        final value = request.getProfileContent;
        return control.ExecuteResponse(
          getProfileContent: _profileContentProto(
            await _service.getProfileContent(
              value.profileId,
              expectedContentSha256: value.expectedContentSha256,
            ),
          ),
        );
      case control.ExecuteRequest_Operation.getProfileDetail:
        final value = request.getProfileDetail;
        return control.ExecuteResponse(
          getProfileDetail: _profileDetailProto(
            await _service.getProfileDetail(
              value.profileId,
              expectedContentSha256: value.expectedContentSha256,
              minimumStateVersion: value.hasMinimumStateVersion()
                  ? CoreStateVersionView(
                      lineage: value.minimumStateVersion.lineage,
                      generation: value.minimumStateVersion.generation.toInt(),
                    )
                  : null,
            ),
          ),
        );
      case control.ExecuteRequest_Operation.putProfileContent:
        return control.ExecuteResponse(
          putProfileContent: _service.executePutProfileContent(
            request.putProfileContent,
          ),
        );
      case control.ExecuteRequest_Operation.activateProfile:
        final profileId = request.activateProfile.profileId;
        final ref = mutationRef!;
        final committedReceipt = _coreMutations[ref.logicalId];
        if (committedReceipt != null) {
          return control.ExecuteResponse(
            activateProfile: reads.ActivateProfileResponse(
              profileId: profileId,
              mutation: committedReceipt.clone(),
            ),
          );
        }
        final commit = await _service.activateProfile(
          profileId,
          resumeHandle: NetPilotMutationHandle(ref),
        );
        return control.ExecuteResponse(
          activateProfile: reads.ActivateProfileResponse(
            profileId: profileId,
            mutation: _commitCore(
              ref,
              stateVersion: commit.stateVersion,
            ),
          ),
        );
      case control.ExecuteRequest_Operation.renameProfile:
        final value = request.renameProfile;
        final ref = mutationRef!;
        final committedReceipt = _coreMutations[ref.logicalId];
        if (committedReceipt != null) {
          return control.ExecuteResponse(
            renameProfile: reads.RenameProfileResponse(
              profileId: value.profileId,
              mutation: committedReceipt.clone(),
            ),
          );
        }
        final commit = await _service.renameProfile(
          _profileCatalogMutationOwnerView(value.owner),
          value.sourceName,
          resumeHandle: NetPilotMutationHandle(ref),
        );
        return control.ExecuteResponse(
          renameProfile: reads.RenameProfileResponse(
            profileId: value.profileId,
            mutation: _commitCore(
              ref,
              stateVersion: commit.stateVersion,
            ),
          ),
        );
      case control.ExecuteRequest_Operation.deleteProfile:
        final value = request.deleteProfile;
        final profileId = value.profileId;
        final ref = mutationRef!;
        final committedReceipt = _coreMutations[ref.logicalId];
        if (committedReceipt != null) {
          return control.ExecuteResponse(
            deleteProfile: reads.DeleteProfileResponse(
              profileId: profileId,
              mutation: committedReceipt.clone(),
            ),
          );
        }
        final commit = await _service.deleteProfile(
          _profileCatalogMutationOwnerView(value.owner),
          resumeHandle: NetPilotMutationHandle(ref),
        );
        _service._selectorOverrides.remove(profileId);
        return control.ExecuteResponse(
          deleteProfile: reads.DeleteProfileResponse(
            profileId: profileId,
            mutation: _commitCore(
              ref,
              stateVersion: commit.stateVersion,
            ),
          ),
        );
      case control.ExecuteRequest_Operation.queryMutation:
        final ref = request.queryMutation.ref;
        final selector = _selectorCommits[ref.logicalId];
        if (selector != null && selector.mutation.ref != ref) {
          throw const NetPilotControlV1Exception(
              'mock selector mutation reference does not match',
              code: common.ErrorCode.ERROR_CODE_CONFLICT,
              origin: common.ErrorOrigin.ERROR_ORIGIN_CORE);
        }
        return control.ExecuteResponse(
          queryMutation: control.QueryMutationResponse(
            committedProfileId: selector?.profileId,
            receipt: _coreMutations[ref.logicalId]?.clone() ??
                common.MutationReceipt(
                  ref: ref.clone(),
                  state: common.MutationState.MUTATION_STATE_NOT_FOUND,
                ),
          ),
        );
      case control.ExecuteRequest_Operation.listMutations:
        return control.ExecuteResponse(
          listMutations: control.ListMutationsResponse(
            mutations: _coreMutations.values.map((value) => value.clone()),
            dedupeFloorUnixMs: Int64.ONE,
            snapshotVersion: _stateVersion(_service._runtimeGeneration),
            snapshotUnixMs: Int64(DateTime.now().millisecondsSinceEpoch),
          ),
        );
      case control.ExecuteRequest_Operation.loadUiPreferences:
        return control.ExecuteResponse(
          loadUiPreferences: reads.LoadUiPreferencesResponse(
            preferences: _preferencesProto(await _service.loadUiPreferences()),
          ),
        );
      case control.ExecuteRequest_Operation.updateUiPreferences:
        final value = request.updateUiPreferences;
        final commit = await _service.updateUiPreferences(
          languageTag: value.languageTag,
          expectedGeneration: value.expectedGeneration.toInt(),
          expectedHostStateVersion:
              _hostStateVersionView(value.expectedHostStateVersion),
          quickSettingsHintAcknowledged:
              value.hasQuickSettingsHintAcknowledged()
                  ? value.quickSettingsHintAcknowledged
                  : null,
          startupSelfTestDisabled: value.hasStartupSelfTestDisabled()
              ? value.startupSelfTestDisabled
              : null,
          profileIntroductionSha256: value.hasProfileIntroductionSha256()
              ? value.profileIntroductionSha256
              : null,
          resumeHandle: NetPilotMutationHandle(mutationRef!),
        );
        return control.ExecuteResponse(
          updateUiPreferences: reads.UpdateUiPreferencesResponse(
            preferences: _preferencesProto(commit.preferences),
            command: _hostCommandProto(commit.command),
          ),
        );
      case control.ExecuteRequest_Operation.applyTunnelPreferences:
        final value = request.applyTunnelPreferences;
        final commit = await _service.applyTunnelPreferences(
          smartRouting: value.smartRouting,
          expectedPreferencesGeneration:
              value.expectedPreferencesGeneration.toInt(),
          expectedTunnel: _tunnelExpectationView(value.expectedTunnel),
          expectedHostStateVersion:
              _hostStateVersionView(value.expectedHostStateVersion),
          resumeHandle: NetPilotMutationHandle(mutationRef!),
        );
        return control.ExecuteResponse(
          applyTunnelPreferences: reads.ApplyTunnelPreferencesResponse(
            preferences: _preferencesProto(commit.preferences),
            command: _hostCommandProto(commit.command),
            tunnel: _hostTunnelSnapshotProto(commit.tunnel),
          ),
        );
      case control.ExecuteRequest_Operation.startTunnel:
        final value = request.startTunnel;
        final commit = await _service.startTunnel(
          value.profileId,
          smartRouting: value.hasSmartRouting() ? value.smartRouting : null,
          expectedRoutingPolicySha256: value.expectedRoutingPolicySha256.isEmpty
              ? null
              : value.expectedRoutingPolicySha256,
          expectedTunnel: _tunnelExpectationView(value.expectedTunnel),
          expectedHostStateVersion:
              _hostStateVersionView(value.expectedHostStateVersion),
          resumeHandle: NetPilotMutationHandle(mutationRef!),
        );
        return control.ExecuteResponse(
          startTunnel: reads.StartTunnelResponse(
            command: _hostCommandProto(commit.command),
            tunnel: _hostTunnelSnapshotProto(commit.tunnel),
          ),
        );
      case control.ExecuteRequest_Operation.stopTunnel:
        final value = request.stopTunnel;
        final commit = await _service.stopTunnel(
          expectedTunnel: _tunnelCursorView(value.expectedTunnel),
          reason: _stopReasonView(value.reason),
          expectedHostStateVersion:
              _hostStateVersionView(value.expectedHostStateVersion),
          resumeHandle: NetPilotMutationHandle(mutationRef!),
        );
        return control.ExecuteResponse(
          stopTunnel: reads.StopTunnelResponse(
            command: _hostCommandProto(commit.command),
            tunnel: _hostTunnelSnapshotProto(commit.tunnel),
          ),
        );
      case control.ExecuteRequest_Operation.recoverTunnelSession:
        final commit = await _service.recoverTunnelSession(
          expectedCorruptSnapshot: _corruptSnapshotView(
              request.recoverTunnelSession.expectedCorruptSnapshot),
          resumeHandle: NetPilotMutationHandle(mutationRef!),
        );
        return control.ExecuteResponse(
          recoverTunnelSession: reads.RecoverTunnelSessionResponse(
            command: _hostCommandProto(commit.command),
            tunnel: _hostTunnelSnapshotProto(commit.tunnel),
            evidence: commit.evidence == null
                ? null
                : reads.TunnelSessionRecoveryEvidence(
                    evidenceId: commit.evidence!.id,
                    snapshot: _corruptSnapshotProto(commit.evidence!.snapshot),
                  ),
          ),
        );
      case control.ExecuteRequest_Operation.queryHostCommand:
        return control.ExecuteResponse(
          queryHostCommand: reads.QueryHostCommandResponse(
            command: _hostCommandProto(await _service.queryHostCommand(
              NetPilotMutationHandle(request.queryHostCommand.ref),
            )),
          ),
        );
      case control.ExecuteRequest_Operation.listHostCommands:
        final page = await _service.listHostCommands(
          states: request.listHostCommands.states,
          pageSize: request.listHostCommands.pageSize,
          pageToken: request.listHostCommands.pageToken,
        );
        return control.ExecuteResponse(
          listHostCommands: reads.ListHostCommandsResponse(
            commands: page.commands.map(_hostCommandProto),
            nextPageToken: page.nextPageToken,
            dedupeFloorUnixMs: Int64(page.dedupeFloorUnixMs),
            snapshotVersion: _hostStateVersionProto(page.snapshotVersion),
            snapshotUnixMs: Int64(page.snapshotUnixMs),
          ),
        );
      case control.ExecuteRequest_Operation.getHostSnapshot:
        return control.ExecuteResponse(
          getHostSnapshot: _hostSnapshotProto(
            await _service.getHostSnapshot(),
          ),
        );
      case control.ExecuteRequest_Operation.getNotificationPermissionStatus:
        return control.ExecuteResponse(
          getNotificationPermissionStatus: _notificationProto(
            await _service.getNotificationPermissionStatus(),
          ),
        );
      case control.ExecuteRequest_Operation.ensureNotificationPermission:
        final value = request.ensureNotificationPermission;
        final ref = value.whichAction() ==
                reads.EnsureNotificationPermissionRequest_Action.begin
            ? value.begin.ref
            : value.query.ref;
        return control.ExecuteResponse(
          ensureNotificationPermission:
              reads.EnsureNotificationPermissionResponse(
            receipt: _completedActivity(ref),
            completed: _notificationProto(
              await _service.ensureNotificationPermission(),
            ),
          ),
        );
      case control.ExecuteRequest_Operation.openAppSettings:
        final value = request.openAppSettings;
        final begin =
            value.whichAction() == reads.OpenSettingsRequest_Action.begin;
        final ref = begin ? value.begin.ref : value.query.ref;
        final destination = begin
            ? value.begin.destination
            : reads
                .SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS;
        await _service
            .openPlatformSettings(_settingsDestinationView(destination));
        return control.ExecuteResponse(
          openAppSettings: reads.OpenSettingsResponse(
            receipt: _completedActivity(ref),
            activity: reads.SettingsActivityStatus(
              requestedDestination: destination,
              launchedDestination: destination,
              requested: true,
              launched: true,
              launchFence: reads.ActivityResumeFence(
                activityGeneration: Int64.ONE,
                resumeSequence: Int64.ONE,
              ),
              resumedFence: reads.ActivityResumeFence(
                activityGeneration: Int64.ONE,
                resumeSequence: Int64(2),
              ),
            ),
            completed: reads.SettingsActivityCompleted(),
          ),
        );
      case control.ExecuteRequest_Operation.exportDiagnostics:
        return _exportDiagnostics(request.exportDiagnostics);
      case control.ExecuteRequest_Operation.pickProfileFile:
        final value = request.pickProfileFile;
        final ref =
            value.whichAction() == reads.PickProfileFileRequest_Action.begin
                ? value.begin.ref
                : value.query.ref;
        final picked = await _service.pickProfileFile();
        if (picked == null) {
          return control.ExecuteResponse(
            pickProfileFile: reads.PickProfileFileResponse(
              receipt: _cancelledActivity(ref),
              cancelled:
                  reads.ActivityRequestCancelled(reason: 'user_cancelled'),
            ),
          );
        }
        return control.ExecuteResponse(
          pickProfileFile: reads.PickProfileFileResponse(
            receipt: _completedActivity(ref),
            completed: reads.PickedProfileFile(
              sourceName: picked.sourceName,
              contentLease: _profileContentLeaseProto(picked.contentLease),
            ),
          ),
        );
      case control.ExecuteRequest_Operation.getTunnelStatus:
        final status = await _service.getTunnelStatus();
        return control.ExecuteResponse(
          getTunnelStatus: _tunnelStatusProto(status),
        );
      case control.ExecuteRequest_Operation.readLiveSelectorGroups:
        return control.ExecuteResponse(
          readLiveSelectorGroups:
              _readLiveSelectorGroups(request.readLiveSelectorGroups.profileId),
        );
      case control.ExecuteRequest_Operation.getHostDiagnostics:
        return control.ExecuteResponse(
          getHostDiagnostics: reads.HostDiagnosticsResponse(
            diagnostics: _service.getHostDiagnosticsSnapshot(),
          ),
        );
      case control.ExecuteRequest_Operation.getRuntimeConfig:
        final value = request.getRuntimeConfig;
        return control.ExecuteResponse(
          getRuntimeConfig: _runtimeConfigProto(await _service.getRuntimeConfig(
            value.profileId,
            observationLimit: value.observationLimit,
            metricSampleLimit: value.metricSampleLimit,
            changeHistoryLimit: value.changeHistoryLimit,
          )),
        );
      case control.ExecuteRequest_Operation.listRuntimeObservations:
        return _listRuntimeObservations(request.listRuntimeObservations);
      case control.ExecuteRequest_Operation.listRuntimeMetricSamples:
        return _listRuntimeMetricSamples(request.listRuntimeMetricSamples);
      case control.ExecuteRequest_Operation.listRuntimeChanges:
        return _listRuntimeChanges(request.listRuntimeChanges);
      case control.ExecuteRequest_Operation.probePaths:
        return control.ExecuteResponse(
          probePaths: await _service._probePaths(request.probePaths),
        );
      case control.ExecuteRequest_Operation.prepareTunnelArtifact:
        final value = request.prepareTunnelArtifact;
        final expectedCapability = _negotiatedTunnelArtifactCapability;
        if (expectedCapability == null ||
            !value.hasHostExecutionCapability() ||
            !equalTunnelArtifactHostExecutionCapabilities(
              expectedCapability,
              value.hostExecutionCapability,
            )) {
          throw const FormatException(
            'mock OP109 request did not repeat the negotiated Host capability',
          );
        }
        final result = await _service.prepareTunnelArtifact(
          value.profileId,
          minimumStateVersion: CoreStateVersionView(
            lineage: value.minimumStateVersion.lineage,
            generation: value.minimumStateVersion.generation.toInt(),
          ),
          smartRouting: value.smartRouting,
        );
        return control.ExecuteResponse(
          prepareTunnelArtifact: _artifactProto(value, result),
        );
      case control.ExecuteRequest_Operation.previewProfileArtifact:
        final value = request.previewProfileArtifact;
        final expectedCapability = _negotiatedTunnelArtifactCapability;
        final hasAuthoritativePolicy = value.expectedPolicySha256.isNotEmpty;
        if (profileContentLease == null ||
            expectedCapability == null ||
            !value.hasContentDescriptor() ||
            !value.hasMinimumStateVersion() ||
            value.hasSmartRouting() == hasAuthoritativePolicy ||
            !value.hasHostExecutionCapability() ||
            !equalTunnelArtifactHostExecutionCapabilities(
              expectedCapability,
              value.hostExecutionCapability,
            )) {
          throw const FormatException(
            'mock OP126 request omitted exact staged preview evidence',
          );
        }
        final lease = _profileContentLeaseView(profileContentLease);
        _requireProfileContentDescriptor(
          value.contentDescriptor,
          lease.descriptor,
        );
        final result = await _service.previewStagedProfileArtifact(
          lease,
          sourceName: value.sourceName,
          minimumStateVersion: CoreStateVersionView(
            lineage: value.minimumStateVersion.lineage,
            generation: value.minimumStateVersion.generation.toInt(),
          ),
          smartRouting: value.smartRouting,
          expectedPolicySha256:
              hasAuthoritativePolicy ? value.expectedPolicySha256 : null,
          baseProfileId: value.hasBaseProfileId() ? value.baseProfileId : null,
          expectedBaseProfileContentSha256:
              value.hasExpectedBaseProfileContentSha256()
                  ? value.expectedBaseProfileContentSha256
                  : null,
        );
        return control.ExecuteResponse(
          previewProfileArtifact: _profileArtifactPreviewProto(value, result),
        );
      case control.ExecuteRequest_Operation.upsertRuntimePolicy:
      case control.ExecuteRequest_Operation.upsertRuleOverlay:
      case control.ExecuteRequest_Operation.deleteRuleOverlay:
      case control.ExecuteRequest_Operation.clearDecisionCache:
      case control.ExecuteRequest_Operation.restoreDecisionCache:
      case control.ExecuteRequest_Operation.clearRuntimeDiagnostics:
        return _runtimeMutation(request, mutationRef!);
      case control.ExecuteRequest_Operation.setSelectorGroupSelection:
        return control.ExecuteResponse(
          setSelectorGroupSelection: _setSelectorGroupSelection(
              request.setSelectorGroupSelection, mutationRef!),
        );
      case control.ExecuteRequest_Operation.reportUiHeartbeat:
        return _reportHeartbeat(request.reportUiHeartbeat);
      case control.ExecuteRequest_Operation.reportUiSessionEnd:
        return _reportSessionEnd(request.reportUiSessionEnd);
      case control.ExecuteRequest_Operation.verifyRuntimeTarget:
        final perform = _targetVerification;
        if (perform == null) {
          throw UnsupportedError('mock verification needs a fixture');
        }
        return control.ExecuteResponse(
          verifyRuntimeTarget: await perform(request.verifyRuntimeTarget),
        );
      default:
        throw UnsupportedError(
          'mock typed operation is not implemented: ${request.whichOperation()}',
        );
    }
  }

  Future<control.ExecuteResponse> _listRuntimeObservations(
    control.ListRuntimeObservationsRequest request,
  ) async {
    late final control.ListRuntimeObservationsResponse response;
    switch (request.whichPage()) {
      case control.ListRuntimeObservationsRequest_Page.start:
        response = await _firstRuntimeObservationPage(request.start);
        break;
      case control.ListRuntimeObservationsRequest_Page.pageToken:
        response = _continuedRuntimeObservationPage(request.pageToken);
        break;
      case control.ListRuntimeObservationsRequest_Page.notSet:
        throw NetPilotControlV1Exception.withFieldViolations(
          'mock runtime observation page selector is required',
          code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
          fieldViolations: {
            'list_runtime_observations.page': 'select start or page_token',
          },
        );
    }
    return control.ExecuteResponse(listRuntimeObservations: response);
  }

  Future<control.ListRuntimeObservationsResponse> _firstRuntimeObservationPage(
    control.ListRuntimeObservationsStart start,
  ) async {
    if (!start.hasOwner() || start.pageSize > 32) {
      throw NetPilotControlV1Exception.withFieldViolations(
        'mock runtime observation first-page selector is invalid',
        code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
        fieldViolations: {
          'list_runtime_observations.start':
              'owner is required and page_size must not exceed 32',
        },
      );
    }
    final owner = _runtimeEvidenceOwnerView(start.owner);
    final pageSize = start.pageSize == 0 ? 32 : start.pageSize;
    final config = await _service.getRuntimeConfig(
      owner.profileId,
      observationLimit: 200,
      metricSampleLimit: 1,
      changeHistoryLimit: 1,
    );
    if (start.hasMinimumStateVersion()) {
      final minimum = CoreStateVersionView(
        lineage: start.minimumStateVersion.lineage,
        generation: start.minimumStateVersion.generation.toInt(),
      );
      if (!config.stateVersion.covers(minimum)) {
        throw NetPilotControlV1Exception.withFieldViolations(
          'mock runtime observation snapshot has not reached the minimum state',
          code: common.ErrorCode.ERROR_CODE_CONFLICT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
          retryable: true,
          fieldViolations: {
            'list_runtime_observations.start.minimum_state_version':
                'snapshot does not cover the requested version',
          },
        );
      }
    }

    final matched = config.observations
        .where((observation) => observation.provenance?.owner == owner)
        .toList(growable: true)
      ..sort(_compareMockRuntimeObservations);
    final observations = matched.indexed
        .map(
          (entry) => _runtimeObservationProto(
            entry.$2,
            owner.profileId,
            entry.$1,
            fallbackStateVersion: config.stateVersion,
          ),
        )
        .toList(growable: false);
    _runtimeObservationSnapshotNonce++;
    final snapshotDigest = sha256
        .convert(
          utf8.encode(
            'mock-runtime-observation:'
            '$_runtimeObservationSnapshotNonce:'
            '${owner.profileId}:'
            '${owner.session}:'
            '${owner.artifact.configSha256}:'
            '${config.stateVersion}',
          ),
        )
        .toString();
    final snapshot = _MockRuntimeObservationSnapshot(
      owner: start.owner,
      observations: observations,
      sourceTotal: config.observationTotal,
      stateVersion: common.StateVersion(
        lineage: config.stateVersion.lineage,
        generation: Int64(config.stateVersion.generation),
      ),
      snapshotId: 'ros1_${snapshotDigest.substring(0, 32)}',
      snapshotUnixMs: DateTime.now().millisecondsSinceEpoch,
      sourceRetentionSaturated: false,
      pageSize: pageSize,
    );
    if (observations.length > pageSize) {
      _runtimeObservationSnapshots[snapshot.snapshotId] = snapshot;
    }
    return _runtimeObservationPage(snapshot, 0);
  }

  control.ListRuntimeObservationsResponse _continuedRuntimeObservationPage(
    String pageToken,
  ) {
    final cursor = _runtimeObservationCursors[pageToken];
    final snapshot =
        cursor == null ? null : _runtimeObservationSnapshots[cursor.snapshotId];
    if (cursor == null ||
        snapshot == null ||
        cursor.offset <= 0 ||
        cursor.offset >= snapshot.observations.length ||
        cursor.offset % snapshot.pageSize != 0) {
      throw NetPilotControlV1Exception.withFieldViolations(
        'mock runtime observation continuation is invalid',
        code: common.ErrorCode.ERROR_CODE_CONFLICT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
        retryable: true,
        fieldViolations: {
          'list_runtime_observations.page_token':
              'restart from an exact-owner first page',
        },
      );
    }
    return _runtimeObservationPage(snapshot, cursor.offset);
  }

  control.ListRuntimeObservationsResponse _runtimeObservationPage(
    _MockRuntimeObservationSnapshot snapshot,
    int offset,
  ) {
    final candidateEnd = offset + snapshot.pageSize;
    final end = candidateEnd < snapshot.observations.length
        ? candidateEnd
        : snapshot.observations.length;
    var nextPageToken = '';
    if (end < snapshot.observations.length) {
      nextPageToken = snapshot.tokensByOffset[end] ?? '';
      if (nextPageToken.isEmpty) {
        final tokenDigest = sha256
            .convert(
              utf8.encode(
                'mock-runtime-observation-cursor:'
                '${snapshot.snapshotId}:$end',
              ),
            )
            .toString();
        nextPageToken = 'roc1_${tokenDigest.substring(0, 32)}';
        snapshot.tokensByOffset[end] = nextPageToken;
        _runtimeObservationCursors[nextPageToken] =
            _MockRuntimeObservationCursor(
          snapshotId: snapshot.snapshotId,
          offset: end,
        );
      }
    }
    return control.ListRuntimeObservationsResponse(
      owner: snapshot.owner.clone(),
      observations: snapshot.observations
          .sublist(offset, end)
          .map((observation) => observation.clone()),
      sourceTotal: snapshot.sourceTotal,
      matchedTotal: snapshot.observations.length,
      nextPageToken: nextPageToken,
      stateVersion: snapshot.stateVersion.clone(),
      snapshotId: snapshot.snapshotId,
      snapshotUnixMs: Int64(snapshot.snapshotUnixMs),
      sourceRetentionSaturated: snapshot.sourceRetentionSaturated,
    );
  }

  Future<control.ExecuteResponse> _listRuntimeMetricSamples(
    control.ListRuntimeMetricSamplesRequest request,
  ) async {
    late final control.ListRuntimeMetricSamplesResponse response;
    switch (request.whichPage()) {
      case control.ListRuntimeMetricSamplesRequest_Page.start:
        response = await _firstRuntimeMetricSamplePage(request.start);
        break;
      case control.ListRuntimeMetricSamplesRequest_Page.pageToken:
        response = _continuedRuntimeMetricSamplePage(request.pageToken);
        break;
      case control.ListRuntimeMetricSamplesRequest_Page.notSet:
        throw const NetPilotControlV1Exception(
          'mock runtime metric-sample page selector is required',
          code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
        );
    }
    return control.ExecuteResponse(listRuntimeMetricSamples: response);
  }

  Future<control.ListRuntimeMetricSamplesResponse>
      _firstRuntimeMetricSamplePage(
    control.ListRuntimeMetricSamplesStart start,
  ) async {
    if (!start.hasOwner() || start.pageSize > 32) {
      throw const NetPilotControlV1Exception(
        'mock runtime metric-sample first-page selector is invalid',
        code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
      );
    }
    final owner = _runtimeEvidenceOwnerView(start.owner);
    final pageSize = start.pageSize == 0 ? 32 : start.pageSize;
    final config = await _service.getRuntimeConfig(
      owner.profileId,
      observationLimit: 1,
      metricSampleLimit: 200,
      changeHistoryLimit: 1,
    );
    _requireMockMinimumRuntimeVersion(
      start.hasMinimumStateVersion() ? start.minimumStateVersion : null,
      config.stateVersion,
      'runtime metric-sample',
    );
    final matched = config.metricSamples
        .where((sample) => sample.provenance?.owner == owner)
        .toList(growable: true)
      ..sort(_compareMockRuntimeMetricSamples);
    final samples = matched.indexed
        .map(
          (entry) => _runtimeMetricSampleProto(
            entry.$2,
            owner.profileId,
            entry.$1,
            fallbackStateVersion: config.stateVersion,
          ),
        )
        .toList(growable: false);
    _runtimeMetricSampleSnapshotNonce++;
    final digest = sha256
        .convert(
          utf8.encode(
            'mock-runtime-metric:$_runtimeMetricSampleSnapshotNonce:'
            '${owner.profileId}:${owner.session}:'
            '${owner.artifact.configSha256}:${config.stateVersion}',
          ),
        )
        .toString();
    final snapshot = _MockRuntimeMetricSampleSnapshot(
      owner: start.owner,
      samples: samples,
      sourceTotal: config.metricSampleTotal,
      stateVersion: common.StateVersion(
        lineage: config.stateVersion.lineage,
        generation: Int64(config.stateVersion.generation),
      ),
      snapshotId: 'rms1_${digest.substring(0, 32)}',
      snapshotUnixMs: DateTime.now().millisecondsSinceEpoch,
      sourceRetentionSaturated: false,
      pageSize: pageSize,
    );
    if (samples.length > pageSize) {
      _runtimeMetricSampleSnapshots[snapshot.snapshotId] = snapshot;
    }
    return _runtimeMetricSamplePage(snapshot, 0);
  }

  control.ListRuntimeMetricSamplesResponse _continuedRuntimeMetricSamplePage(
    String pageToken,
  ) {
    final cursor = _runtimeMetricSampleCursors[pageToken];
    final snapshot = cursor == null
        ? null
        : _runtimeMetricSampleSnapshots[cursor.snapshotId];
    if (cursor == null ||
        snapshot == null ||
        cursor.offset <= 0 ||
        cursor.offset >= snapshot.samples.length ||
        cursor.offset % snapshot.pageSize != 0) {
      throw const NetPilotControlV1Exception(
        'mock runtime metric-sample continuation is invalid',
        code: common.ErrorCode.ERROR_CODE_CONFLICT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
        retryable: true,
      );
    }
    return _runtimeMetricSamplePage(snapshot, cursor.offset);
  }

  control.ListRuntimeMetricSamplesResponse _runtimeMetricSamplePage(
    _MockRuntimeMetricSampleSnapshot snapshot,
    int offset,
  ) {
    final end = (offset + snapshot.pageSize) < snapshot.samples.length
        ? offset + snapshot.pageSize
        : snapshot.samples.length;
    var nextPageToken = '';
    if (end < snapshot.samples.length) {
      nextPageToken = snapshot.tokensByOffset[end] ?? '';
      if (nextPageToken.isEmpty) {
        final digest = sha256
            .convert(
              utf8.encode(
                'mock-runtime-metric-cursor:${snapshot.snapshotId}:$end',
              ),
            )
            .toString();
        nextPageToken = 'rmc1_${digest.substring(0, 32)}';
        snapshot.tokensByOffset[end] = nextPageToken;
        _runtimeMetricSampleCursors[nextPageToken] =
            _MockRuntimeObservationCursor(
          snapshotId: snapshot.snapshotId,
          offset: end,
        );
      }
    }
    return control.ListRuntimeMetricSamplesResponse(
      owner: snapshot.owner.clone(),
      samples:
          snapshot.samples.sublist(offset, end).map((sample) => sample.clone()),
      sourceTotal: snapshot.sourceTotal,
      matchedTotal: snapshot.samples.length,
      nextPageToken: nextPageToken,
      stateVersion: snapshot.stateVersion.clone(),
      snapshotId: snapshot.snapshotId,
      snapshotUnixMs: Int64(snapshot.snapshotUnixMs),
      sourceRetentionSaturated: snapshot.sourceRetentionSaturated,
    );
  }

  Future<control.ExecuteResponse> _listRuntimeChanges(
    control.ListRuntimeChangesRequest request,
  ) async {
    late final control.ListRuntimeChangesResponse response;
    switch (request.whichPage()) {
      case control.ListRuntimeChangesRequest_Page.start:
        response = await _firstRuntimeChangePage(request.start);
        break;
      case control.ListRuntimeChangesRequest_Page.pageToken:
        response = _continuedRuntimeChangePage(request.pageToken);
        break;
      case control.ListRuntimeChangesRequest_Page.notSet:
        throw const NetPilotControlV1Exception(
          'mock runtime-change page selector is required',
          code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
        );
    }
    return control.ExecuteResponse(listRuntimeChanges: response);
  }

  Future<control.ListRuntimeChangesResponse> _firstRuntimeChangePage(
    control.ListRuntimeChangesStart start,
  ) async {
    if (start.profileId.trim().isEmpty || start.pageSize > 32) {
      throw const NetPilotControlV1Exception(
        'mock runtime-change first-page selector is invalid',
        code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
      );
    }
    final pageSize = start.pageSize == 0 ? 32 : start.pageSize;
    final config = await _service.getRuntimeConfig(
      start.profileId,
      observationLimit: 1,
      metricSampleLimit: 1,
      changeHistoryLimit: 200,
    );
    _requireMockMinimumRuntimeVersion(
      start.hasMinimumStateVersion() ? start.minimumStateVersion : null,
      config.stateVersion,
      'runtime change',
    );
    final sorted = config.changeHistory.toList(growable: true)
      ..sort(_compareMockRuntimeChanges);
    final changes = sorted
        .map(
          (change) => _runtimeChangeProto(
            change,
            start.profileId,
            config.stateVersion,
          ),
        )
        .toList(growable: false);
    _runtimeChangeSnapshotNonce++;
    final digest = sha256
        .convert(
          utf8.encode(
            'mock-runtime-change:$_runtimeChangeSnapshotNonce:'
            '${start.profileId}:${config.stateVersion}',
          ),
        )
        .toString();
    final snapshot = _MockRuntimeChangeSnapshot(
      profileId: start.profileId,
      changes: changes,
      stateVersion: common.StateVersion(
        lineage: config.stateVersion.lineage,
        generation: Int64(config.stateVersion.generation),
      ),
      snapshotId: 'rcs1_${digest.substring(0, 32)}',
      snapshotUnixMs: DateTime.now().millisecondsSinceEpoch,
      sourceRetentionSaturated: false,
      pageSize: pageSize,
    );
    if (changes.length > pageSize) {
      _runtimeChangeSnapshots[snapshot.snapshotId] = snapshot;
    }
    return _runtimeChangePage(snapshot, 0);
  }

  control.ListRuntimeChangesResponse _continuedRuntimeChangePage(
    String pageToken,
  ) {
    final cursor = _runtimeChangeCursors[pageToken];
    final snapshot =
        cursor == null ? null : _runtimeChangeSnapshots[cursor.snapshotId];
    if (cursor == null ||
        snapshot == null ||
        cursor.offset <= 0 ||
        cursor.offset >= snapshot.changes.length ||
        cursor.offset % snapshot.pageSize != 0) {
      throw const NetPilotControlV1Exception(
        'mock runtime-change continuation is invalid',
        code: common.ErrorCode.ERROR_CODE_CONFLICT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
        retryable: true,
      );
    }
    return _runtimeChangePage(snapshot, cursor.offset);
  }

  control.ListRuntimeChangesResponse _runtimeChangePage(
    _MockRuntimeChangeSnapshot snapshot,
    int offset,
  ) {
    final end = (offset + snapshot.pageSize) < snapshot.changes.length
        ? offset + snapshot.pageSize
        : snapshot.changes.length;
    var nextPageToken = '';
    if (end < snapshot.changes.length) {
      nextPageToken = snapshot.tokensByOffset[end] ?? '';
      if (nextPageToken.isEmpty) {
        final digest = sha256
            .convert(
              utf8.encode(
                'mock-runtime-change-cursor:${snapshot.snapshotId}:$end',
              ),
            )
            .toString();
        nextPageToken = 'rcc1_${digest.substring(0, 32)}';
        snapshot.tokensByOffset[end] = nextPageToken;
        _runtimeChangeCursors[nextPageToken] = _MockRuntimeObservationCursor(
          snapshotId: snapshot.snapshotId,
          offset: end,
        );
      }
    }
    return control.ListRuntimeChangesResponse(
      profileId: snapshot.profileId,
      changes:
          snapshot.changes.sublist(offset, end).map((change) => change.clone()),
      sourceTotal: snapshot.changes.length,
      nextPageToken: nextPageToken,
      stateVersion: snapshot.stateVersion.clone(),
      snapshotId: snapshot.snapshotId,
      snapshotUnixMs: Int64(snapshot.snapshotUnixMs),
      sourceRetentionSaturated: snapshot.sourceRetentionSaturated,
    );
  }

  void _requireMockMinimumRuntimeVersion(
    common.StateVersion? minimum,
    CoreStateVersionView actual,
    String label,
  ) {
    if (minimum == null) {
      return;
    }
    final required = CoreStateVersionView(
      lineage: minimum.lineage,
      generation: minimum.generation.toInt(),
    );
    if (!actual.covers(required)) {
      throw NetPilotControlV1Exception(
        'mock $label snapshot has not reached the minimum state',
        code: common.ErrorCode.ERROR_CODE_CONFLICT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
        retryable: true,
      );
    }
  }

  common.MutationReceipt _commitCore(
    common.MutationRef ref, {
    CoreStateVersionView? stateVersion,
  }) {
    final committedVersion = stateVersion ??
        CoreStateVersionView(
          lineage: _MockControlV1Service._runtimeLineage,
          generation: _service._runtimeGeneration,
        );
    final receipt = common.MutationReceipt(
      ref: ref.clone(),
      state: common.MutationState.MUTATION_STATE_COMMITTED,
      stateVersion: common.StateVersion(
        lineage: committedVersion.lineage,
        generation: Int64(committedVersion.generation),
      ),
      terminalUnixMs: Int64(DateTime.now().millisecondsSinceEpoch),
    );
    _coreMutations[ref.logicalId] = receipt.clone();
    return receipt;
  }

  reads.ListProfilesResponse _profileCatalogPageProto(
    ProfileListView snapshot,
    reads.ListProfilesRequest request,
  ) {
    final pageSize = request.pageSize == 0 ? 64 : request.pageSize;
    if (pageSize < 1 || pageSize > ProfileCatalogLoader.defaultPageSize) {
      throw NetPilotControlV1Exception.withFieldViolations(
        'mock profile catalog page size is invalid',
        code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
        fieldViolations: {
          'list_profiles.page_size': 'must be between 1 and 256',
        },
      );
    }
    if (request.hasMinimumStateVersion()) {
      final minimum = request.minimumStateVersion;
      if (minimum.lineage != snapshot.stateVersion.lineage ||
          minimum.generation.toInt() > snapshot.stateVersion.generation) {
        throw NetPilotControlV1Exception.withFieldViolations(
          'mock profile catalog has not reached the minimum state version',
          code: common.ErrorCode.ERROR_CODE_CONFLICT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
          retryable: true,
          fieldViolations: {
            'list_profiles.minimum_state_version':
                'snapshot does not cover the requested version',
          },
        );
      }
    }

    final snapshotFingerprint = sha256
        .convert(
          utf8.encode(
            jsonEncode({
              'active_profile_id': snapshot.activeProfileId,
              'state_version': snapshot.stateVersion.toJson(),
              'summaries': [
                for (final summary in snapshot.profiles)
                  {
                    'id': summary.id,
                    'source_name': summary.sourceName,
                    'content_sha256': summary.contentSha256,
                    'updated_at': summary.updatedAt,
                    'active': summary.active,
                  },
              ],
            }),
          ),
        )
        .toString()
        .substring(0, 16);
    var offset = 0;
    if (request.pageToken.isNotEmpty) {
      final match = RegExp(r'^p1:([0-9a-f]{16}):([1-9][0-9]*)$').firstMatch(
        request.pageToken,
      );
      offset = match == null ? -1 : int.tryParse(match.group(2)!) ?? -1;
      if (match == null ||
          match.group(1) != snapshotFingerprint ||
          offset <= 0 ||
          offset >= snapshot.profiles.length) {
        throw NetPilotControlV1Exception.withFieldViolations(
          'mock profile catalog page token is stale or invalid',
          code: common.ErrorCode.ERROR_CODE_CONFLICT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
          retryable: true,
          fieldViolations: {
            'list_profiles.page_token': 'token does not name this snapshot',
          },
        );
      }
    }
    final end = offset + pageSize < snapshot.profiles.length
        ? offset + pageSize
        : snapshot.profiles.length;
    final nextPageToken =
        end < snapshot.profiles.length ? 'p1:$snapshotFingerprint:$end' : '';
    return _profileListProto(
      ProfileListView(
        activeProfileId: snapshot.activeProfileId,
        profiles: snapshot.profiles.sublist(offset, end),
        stateVersion: snapshot.stateVersion,
      ),
      nextPageToken: nextPageToken,
    );
  }

  control.ReadLiveSelectorGroupsResponse _readLiveSelectorGroups(
      String profileId) {
    final lifecycle = MockBridge.tunnelStatusSnapshot.lifecycle;
    final active = lifecycle.profileId;
    final session = lifecycle.session;
    if (lifecycle.state != TunnelLifecycleStateView.running ||
        active == null ||
        session is! ActiveTunnelSessionIdentityView) {
      return control.ReadLiveSelectorGroupsResponse();
    }
    if (profileId.isNotEmpty && profileId != active) {
      throw const NetPilotControlV1Exception(
        'The requested profile does not own the running tunnel',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
      );
    }
    final groups = MockBridge.savedSelectorGroups(active).toList()
      ..sort((a, b) => a.name.compareTo(b.name));
    final authored = MockBridge.savedSelectorMembers(active) ?? const {};
    final selections =
        _service._selectorOverrides[active]?.selections ?? const {};
    final rows = <reads.LiveSelectorGroupState>[];
    for (final group in groups) {
      final effective =
          (_liveSelectorMembers[group.name] ?? group.proxies).toSet();
      if (effective.isEmpty) continue;
      final override = selections[group.name];
      final fallback = group.defaultSelected;
      rows.add(reads.LiveSelectorGroupState(
        groupName: group.name,
        now: effective.contains(override)
            ? override
            : effective.contains(fallback)
                ? fallback
                : effective.first,
        defaultSelected: fallback,
        effectiveMembers: effective.take(512),
        usesProvider: authored[group.name]?.isEmpty == true,
      ));
    }
    final cursor = session.cursor;
    final nonce = sha256
        .convert(utf8.encode(cursor.opaqueId))
        .toString()
        .substring(0, 32);
    return control.ReadLiveSelectorGroupsResponse(
      tunnelRunning: true,
      ownerEpoch: 'rm1:$nonce:${cursor.generation}',
      proxyRevision: Int64(_service._runtimeGeneration),
      groups: rows,
    );
  }

  control.SetSelectorGroupSelectionResponse _setSelectorGroupSelection(
    control.SetSelectorGroupSelectionRequest command,
    common.MutationRef ref,
  ) {
    Never reject(common.ErrorCode code, String message) =>
        throw NetPilotControlV1Exception(message,
            code: code, origin: common.ErrorOrigin.ERROR_ORIGIN_CORE);

    final replay = _selectorCommits[ref.logicalId];
    if (replay != null && replay.mutation.ref == ref) return replay.clone();
    if (_coreMutations.containsKey(ref.logicalId)) {
      reject(common.ErrorCode.ERROR_CODE_CONFLICT,
          'mock selector mutation reference is already bound');
    }
    final profileId = command.profileId;
    final groups = MockBridge.savedSelectorMembers(profileId);
    if (groups == null) {
      reject(common.ErrorCode.ERROR_CODE_NOT_FOUND,
          'mock selector profile is unavailable');
    }
    final current = _service._readRuntimeConfig(profileId, 1, 1, 1);
    final overrides = current.selectorOverrides;
    final controlRevision = overrides.controlRevision;
    if (!command.hasExpectedControlRevision() ||
        current.configurationRevision !=
            command.expectedConfigurationRevision ||
        controlRevision.toString() !=
            command.expectedControlRevision.toStringUnsigned()) {
      reject(common.ErrorCode.ERROR_CODE_CONFLICT,
          'mock selector revision changed');
    }
    if (controlRevision == (BigInt.one << 64) - BigInt.one) {
      reject(common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          'mock selector revision exhausted');
    }

    final selections = Map<String, String>.of(overrides.selections);
    switch (command.whichAction()) {
      case control.SetSelectorGroupSelectionRequest_Action.select:
        final selection = command.select;
        final members = groups[selection.groupName];
        if (members == null ||
            selection.memberName.trim().isEmpty ||
            (members.isNotEmpty && !members.contains(selection.memberName))) {
          reject(common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
              'mock selector member is invalid');
        }
        selections[selection.groupName] = selection.memberName;
      case control.SetSelectorGroupSelectionRequest_Action.resetGroup:
        if (!groups.containsKey(command.resetGroup.groupName)) {
          reject(common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
              'mock selector group is invalid');
        }
        selections.remove(command.resetGroup.groupName);
      case control.SetSelectorGroupSelectionRequest_Action.resetAll:
        selections.clear();
      case control.SetSelectorGroupSelectionRequest_Action.notSet:
        reject(common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            'mock selector action is required');
    }
    final next = controlRevision + BigInt.one;
    _service._selectorOverrides[profileId] = SelectorGroupOverridesView(
        controlRevision: next, selections: selections);
    _service._runtimeGeneration++;
    final result = control.SetSelectorGroupSelectionResponse(
      profileId: profileId,
      mutation: _commitCore(ref),
      controlRevision: Int64.parseInt(next.toString()),
      appliesToNewConnections: true,
      closeExistingConnections: command.closeExistingConnections,
    );
    _selectorCommits[ref.logicalId] = result.clone();
    return result;
  }

  Future<control.ExecuteResponse> _runtimeMutation(
    control.ExecuteRequest request,
    common.MutationRef ref,
  ) async {
    late final RuntimeMutationCommit commit;
    switch (request.whichOperation()) {
      case control.ExecuteRequest_Operation.upsertRuntimePolicy:
        final value = request.upsertRuntimePolicy;
        commit = await _service.upsertRuntimePolicy(
          value.profileId,
          _runtimePolicyView(value.policy),
          resumeHandle: NetPilotMutationHandle(ref),
        );
        break;
      case control.ExecuteRequest_Operation.upsertRuleOverlay:
        final value = request.upsertRuleOverlay;
        commit = await _service.upsertRuleOverlay(
          value.profileId,
          _ruleOverlayDraft(value),
          resumeHandle: NetPilotMutationHandle(ref),
        );
        break;
      case control.ExecuteRequest_Operation.deleteRuleOverlay:
        final value = request.deleteRuleOverlay;
        commit = await _service.deleteRuleOverlay(
          value.profileId,
          value.ruleId,
          resumeHandle: NetPilotMutationHandle(ref),
        );
        break;
      case control.ExecuteRequest_Operation.clearDecisionCache:
        final value = request.clearDecisionCache;
        commit = await _service.clearDecisionCache(
          value.profileId,
          matchKind:
              value.whichScope() == reads.ClearDecisionCacheRequest_Scope.match
                  ? _runtimeMatchKindName(value.match.matchKind)
                  : null,
          matchValue:
              value.whichScope() == reads.ClearDecisionCacheRequest_Scope.match
                  ? value.match.matchValue
                  : null,
          resumeHandle: NetPilotMutationHandle(ref),
        );
        break;
      case control.ExecuteRequest_Operation.restoreDecisionCache:
        final value = request.restoreDecisionCache;
        commit = await _service.restoreDecisionCache(
          value.profileId,
          value.runtimeChangeId,
          resumeHandle: NetPilotMutationHandle(ref),
        );
        break;
      case control.ExecuteRequest_Operation.clearRuntimeDiagnostics:
        final value = request.clearRuntimeDiagnostics;
        commit = await _service.clearRuntimeDiagnostics(
          value.profileId,
          resumeHandle: NetPilotMutationHandle(ref),
        );
        break;
      default:
        throw StateError('not a runtime mutation');
    }
    final receipt = common.MutationReceipt(
      ref: commit.handle.toProto(),
      state: common.MutationState.MUTATION_STATE_COMMITTED,
      stateVersion: _stateVersion(commit.stateVersion.generation),
      terminalUnixMs: Int64(DateTime.now().millisecondsSinceEpoch),
    );
    _coreMutations[ref.logicalId] = receipt.clone();
    final response = reads.RuntimeMutationResponse(
      profileId: commit.profileId,
      mutation: receipt,
    );
    return switch (request.whichOperation()) {
      control.ExecuteRequest_Operation.upsertRuntimePolicy =>
        control.ExecuteResponse(upsertRuntimePolicy: response),
      control.ExecuteRequest_Operation.upsertRuleOverlay =>
        control.ExecuteResponse(upsertRuleOverlay: response),
      control.ExecuteRequest_Operation.deleteRuleOverlay =>
        control.ExecuteResponse(deleteRuleOverlay: response),
      control.ExecuteRequest_Operation.clearDecisionCache =>
        control.ExecuteResponse(clearDecisionCache: response),
      control.ExecuteRequest_Operation.restoreDecisionCache =>
        control.ExecuteResponse(restoreDecisionCache: response),
      control.ExecuteRequest_Operation.clearRuntimeDiagnostics =>
        control.ExecuteResponse(clearRuntimeDiagnostics: response),
      _ => throw StateError('not a runtime mutation'),
    };
  }

  Future<control.ExecuteResponse> _reportHeartbeat(
    reads.ReportUiHeartbeatRequest value,
  ) async {
    final receipt = await _service.reportHeartbeat(
      clientTimeMs: value.clientUnixMs.toInt(),
      sessionId: value.sessionId,
      sequence: value.sequence.toInt(),
      tabIndex: value.tabIndex,
      busy: value.busy,
      busyPhase: value.busyPhase,
      runtimeRefreshInProgress: value.runtimeRefreshInProgress,
      startupSelfTestInProgress: value.startupSelfTestInProgress,
      exportDiagnosticsInProgress: value.exportDiagnosticsInProgress,
      lifecycle: _uiLifecycleName(value.lifecycle),
      tunnelStatus: _tunnelStateName(value.tunnelState),
      eventLoopLagMs: value.eventLoopLagMs.toInt(),
      maxEventLoopLagMs: value.maxEventLoopLagMs.toInt(),
      skippedCount: value.skippedCount.toInt(),
      frameCount: value.frameCount.toInt(),
      frameSlowCount: value.frameSlowCount.toInt(),
      frameFrozenCount: value.frameFrozenCount.toInt(),
      frameMaxBuildMs: value.frameMaxBuildMs.toInt(),
      frameMaxRasterMs: value.frameMaxRasterMs.toInt(),
      frameMaxTotalMs: value.frameMaxTotalMs.toInt(),
      frameLastSlowAt: value.frameLastSlowUnixMs.toInt(),
      inputPointerDownCount: value.inputPointerDownCount.toInt(),
      inputPointerUpCount: value.inputPointerUpCount.toInt(),
      inputPointerCancelCount: value.inputPointerCancelCount.toInt(),
      inputLastPointerDownAt: value.inputLastPointerDownUnixMs.toInt(),
      inputLastPointerUpAt: value.inputLastPointerUpUnixMs.toInt(),
      inputLastPointerCancelAt: value.inputLastPointerCancelUnixMs.toInt(),
      inputLastPointerAt: value.inputLastPointerUnixMs.toInt(),
      inputLastPointerKind: _pointerKindName(value.inputLastPointerKind),
      reason: value.reason,
    );
    return control.ExecuteResponse(
      reportUiHeartbeat: reads.ReportUiHeartbeatResponse(
        receipt: _uiTelemetryProto(receipt),
      ),
    );
  }

  Future<control.ExecuteResponse> _reportSessionEnd(
    reads.ReportUiSessionEndRequest value,
  ) async {
    final receipt = await _service.reportSessionEnd(
      clientTimeMs: value.clientUnixMs.toInt(),
      sessionId: value.sessionId,
      sequence: value.sequence.toInt(),
      lifecycle: _uiLifecycleName(value.lifecycle),
      tunnelStatus: _tunnelStateName(value.tunnelState),
      reason: value.reason,
    );
    return control.ExecuteResponse(
      reportUiSessionEnd: reads.ReportUiSessionEndResponse(
        receipt: _uiTelemetryProto(receipt),
      ),
    );
  }

  Future<control.ExecuteResponse> _exportDiagnostics(
    reads.ExportDiagnosticsRequest value,
  ) async {
    final begin =
        value.whichAction() == reads.ExportDiagnosticsRequest_Action.begin;
    final ref = switch (value.whichAction()) {
      reads.ExportDiagnosticsRequest_Action.begin => value.begin.ref,
      reads.ExportDiagnosticsRequest_Action.appendChunk =>
        value.appendChunk.ref,
      reads.ExportDiagnosticsRequest_Action.query => value.query.ref,
      _ => throw const FormatException('diagnostics export action is missing'),
    };
    if (!begin) {
      throw const FormatException(
        'mock diagnostics export expects a single binary begin chunk',
      );
    }
    final manifest = value.begin.manifest;
    final data = value.begin.firstChunk.data;
    final text = utf8.decode(data);
    final exported = await _service.exportDiagnostics(
      text,
      fileName: manifest.fileName,
    );
    return control.ExecuteResponse(
      exportDiagnostics: reads.ExportDiagnosticsResponse(
        receipt: _completedActivity(ref),
        progress: reads.DiagnosticsExportProgress(
          manifest: manifest.clone(),
          chunksReceived: manifest.chunkCount,
          bytesReceived: manifest.contentSizeBytes,
        ),
        completed: reads.DiagnosticsExportCompleted(
          fileName: exported.fileName,
          destinationUri: exported.uri,
          bytesWritten: manifest.contentSizeBytes,
          contentSha256: manifest.contentSha256,
        ),
      ),
    );
  }

  control.ResponseEnvelope _errorResponse(
    control.RequestEnvelope request,
    int completedAt,
    NetPilotControlV1Exception error,
  ) =>
      control.ResponseEnvelope(
        protocolVersion: netPilotProtocolVersion,
        schemaFingerprint: netPilotSchemaFingerprint,
        requestId: request.requestId,
        completedUnixMs: Int64(completedAt),
        traceContext:
            request.hasTraceContext() ? request.traceContext.clone() : null,
        error: common.StructuredError(
          code: error.code ?? common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: error.origin ?? common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          message: error.message,
          retryable: error.retryable,
          fieldViolations: error.fieldViolations.entries
              .map((entry) => common.FieldViolation(
                    field_1: entry.key,
                    description: entry.value,
                  )),
        ),
      );
}

const _unimplementedTargetEvidenceOperations = <common.Operation>{
  common.Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
  common.Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES,
  common.Operation.OPERATION_PREVIEW_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_READ_ENHANCEMENT_GRANTS,
  common.Operation.OPERATION_READ_PROFILE_REPAIR_INPUTS,
  common.Operation.OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS,
  common.Operation.OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
  common.Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
  common.Operation.OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_TARGET_OPERATION_INTENT,
  common.Operation.OPERATION_REPORT_RUNTIME_TARGET_EVIDENCE,
  common.Operation.OPERATION_READ_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_READ_RUNTIME_TARGET_EVIDENCE,
  common.Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
};

const _mutationOperations = <common.Operation>{
  common.Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
  common.Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
  common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
  common.Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
  common.Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
  common.Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
  common.Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
  common.Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
  common.Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
  common.Operation.OPERATION_SAVE_PROFILE,
  common.Operation.OPERATION_ACTIVATE_PROFILE,
  common.Operation.OPERATION_RENAME_PROFILE,
  common.Operation.OPERATION_DELETE_PROFILE,
  common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
  common.Operation.OPERATION_UPSERT_RULE_OVERLAY,
  common.Operation.OPERATION_DELETE_RULE_OVERLAY,
  common.Operation.OPERATION_CLEAR_DECISION_CACHE,
  common.Operation.OPERATION_RESTORE_DECISION_CACHE,
  common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
  common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
  common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
  common.Operation.OPERATION_START_TUNNEL,
  common.Operation.OPERATION_STOP_TUNNEL,
  common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
};

common.Operation _operationFor(control.ExecuteRequest_Operation operation) =>
    switch (operation) {
      control.ExecuteRequest_Operation.importProfile =>
        common.Operation.OPERATION_IMPORT_PROFILE,
      control.ExecuteRequest_Operation.saveProfile =>
        common.Operation.OPERATION_SAVE_PROFILE,
      control.ExecuteRequest_Operation.listProfiles =>
        common.Operation.OPERATION_LIST_PROFILES,
      control.ExecuteRequest_Operation.getProfileContent =>
        common.Operation.OPERATION_GET_PROFILE_CONTENT,
      control.ExecuteRequest_Operation.getProfileDetail =>
        common.Operation.OPERATION_GET_PROFILE_DETAIL,
      control.ExecuteRequest_Operation.putProfileContent =>
        common.Operation.OPERATION_PUT_PROFILE_CONTENT,
      control.ExecuteRequest_Operation.activateProfile =>
        common.Operation.OPERATION_ACTIVATE_PROFILE,
      control.ExecuteRequest_Operation.renameProfile =>
        common.Operation.OPERATION_RENAME_PROFILE,
      control.ExecuteRequest_Operation.deleteProfile =>
        common.Operation.OPERATION_DELETE_PROFILE,
      control.ExecuteRequest_Operation.prepareTunnelArtifact =>
        common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
      control.ExecuteRequest_Operation.previewProfileArtifact =>
        common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
      control.ExecuteRequest_Operation.getRuntimeConfig =>
        common.Operation.OPERATION_GET_RUNTIME_CONFIG,
      control.ExecuteRequest_Operation.setSelectorGroupSelection =>
        common.Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
      control.ExecuteRequest_Operation.readLiveSelectorGroups =>
        common.Operation.OPERATION_READ_LIVE_SELECTOR_GROUPS,
      control.ExecuteRequest_Operation.listRuntimeObservations =>
        common.Operation.OPERATION_LIST_RUNTIME_OBSERVATIONS,
      control.ExecuteRequest_Operation.listRuntimeMetricSamples =>
        common.Operation.OPERATION_LIST_RUNTIME_METRIC_SAMPLES,
      control.ExecuteRequest_Operation.listRuntimeChanges =>
        common.Operation.OPERATION_LIST_RUNTIME_CHANGES,
      control.ExecuteRequest_Operation.upsertRuntimePolicy =>
        common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
      control.ExecuteRequest_Operation.upsertRuleOverlay =>
        common.Operation.OPERATION_UPSERT_RULE_OVERLAY,
      control.ExecuteRequest_Operation.deleteRuleOverlay =>
        common.Operation.OPERATION_DELETE_RULE_OVERLAY,
      control.ExecuteRequest_Operation.clearDecisionCache =>
        common.Operation.OPERATION_CLEAR_DECISION_CACHE,
      control.ExecuteRequest_Operation.restoreDecisionCache =>
        common.Operation.OPERATION_RESTORE_DECISION_CACHE,
      control.ExecuteRequest_Operation.clearRuntimeDiagnostics =>
        common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
      control.ExecuteRequest_Operation.queryMutation =>
        common.Operation.OPERATION_QUERY_MUTATION,
      control.ExecuteRequest_Operation.listMutations =>
        common.Operation.OPERATION_LIST_MUTATIONS,
      control.ExecuteRequest_Operation.reportUiHeartbeat =>
        common.Operation.OPERATION_REPORT_UI_HEARTBEAT,
      control.ExecuteRequest_Operation.reportUiSessionEnd =>
        common.Operation.OPERATION_REPORT_UI_SESSION_END,
      control.ExecuteRequest_Operation.probePaths =>
        common.Operation.OPERATION_PROBE_PATHS,
      control.ExecuteRequest_Operation.loadUiPreferences =>
        common.Operation.OPERATION_LOAD_UI_PREFERENCES,
      control.ExecuteRequest_Operation.updateUiPreferences =>
        common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
      control.ExecuteRequest_Operation.applyTunnelPreferences =>
        common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
      control.ExecuteRequest_Operation.getNotificationPermissionStatus =>
        common.Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS,
      control.ExecuteRequest_Operation.ensureNotificationPermission =>
        common.Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION,
      control.ExecuteRequest_Operation.openAppSettings =>
        common.Operation.OPERATION_OPEN_APP_SETTINGS,
      control.ExecuteRequest_Operation.exportDiagnostics =>
        common.Operation.OPERATION_EXPORT_DIAGNOSTICS,
      control.ExecuteRequest_Operation.pickProfileFile =>
        common.Operation.OPERATION_PICK_PROFILE_FILE,
      control.ExecuteRequest_Operation.startTunnel =>
        common.Operation.OPERATION_START_TUNNEL,
      control.ExecuteRequest_Operation.stopTunnel =>
        common.Operation.OPERATION_STOP_TUNNEL,
      control.ExecuteRequest_Operation.getTunnelStatus =>
        common.Operation.OPERATION_GET_TUNNEL_STATUS,
      control.ExecuteRequest_Operation.getHostDiagnostics =>
        common.Operation.OPERATION_GET_HOST_DIAGNOSTICS,
      control.ExecuteRequest_Operation.recoverTunnelSession =>
        common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
      control.ExecuteRequest_Operation.queryHostCommand =>
        common.Operation.OPERATION_QUERY_HOST_COMMAND,
      control.ExecuteRequest_Operation.listHostCommands =>
        common.Operation.OPERATION_LIST_HOST_COMMANDS,
      control.ExecuteRequest_Operation.getHostSnapshot =>
        common.Operation.OPERATION_GET_HOST_SNAPSHOT,
      control.ExecuteRequest_Operation.verifyRuntimeTarget =>
        common.Operation.OPERATION_VERIFY_RUNTIME_TARGET,
      _ => common.Operation.OPERATION_UNSPECIFIED,
    };

common.StateVersion _stateVersion(int generation) => common.StateVersion(
      lineage: _MockControlV1Service._runtimeLineage,
      generation: Int64(generation),
    );

ProfileCatalogMutationOwnerView _profileCatalogMutationOwnerView(
  reads.ProfileCatalogMutationOwner owner,
) {
  if (!owner.hasCatalogStateVersion() || !owner.hasSummary()) {
    throw const NetPilotControlV1Exception(
      'mock profile catalog mutation owner is incomplete',
    );
  }
  return ProfileCatalogMutationOwnerView(
    catalogStateVersion: CoreStateVersionView(
      lineage: owner.catalogStateVersion.lineage,
      generation: owner.catalogStateVersion.generation.toInt(),
    ),
    catalogActiveProfileId: owner.catalogActiveProfileId,
    summary: controlV1ProfileSummaryView(owner.summary),
  );
}

reads.ProfileContentDescriptor _profileContentDescriptorProto(
  ProfileContentDescriptorView value,
) =>
    reads.ProfileContentDescriptor(
      contentSizeBytes: Int64(value.contentSizeBytes),
      contentSha256: value.contentSha256,
    );

reads.ProfileContentLease _profileContentLeaseProto(
  ProfileContentLeaseView value,
) =>
    reads.ProfileContentLease(
      opaqueToken: value.opaqueToken,
      descriptor: _profileContentDescriptorProto(value.descriptor),
      createdUnixMs: Int64(value.createdUnixMs),
      expiresUnixMs: Int64(value.expiresUnixMs),
    );

ProfileContentLeaseView _profileContentLeaseView(
  reads.ProfileContentLease value,
) =>
    ProfileContentLeaseView(
      opaqueToken: value.opaqueToken,
      descriptor: ProfileContentDescriptorView(
        contentSizeBytes: value.descriptor.contentSizeBytes.toInt(),
        contentSha256: value.descriptor.contentSha256,
      ),
      createdUnixMs: value.createdUnixMs.toInt(),
      expiresUnixMs: value.expiresUnixMs.toInt(),
    );

void _requireProfileContentDescriptor(
  reads.ProfileContentDescriptor value,
  ProfileContentDescriptorView expected,
) {
  if (!value.hasContentSizeBytes() ||
      value.contentSizeBytes.toInt() != expected.contentSizeBytes ||
      !value.hasContentSha256() ||
      value.contentSha256 != expected.contentSha256) {
    throw const NetPilotControlV1Exception(
      'mock profile content descriptor does not match its lease',
    );
  }
}

reads.Profile _profileProto(ProfileView value) => reads.Profile(
      id: value.id,
      sourceName: value.sourceName,
      configHash: value.configHash,
      engine: value.engine,
      nodes: value.nodes.map((node) => reads.ProfileNode(
            displayName: node.displayName,
            type: node.type,
            endpointHash: node.endpointHash,
          )),
      proxyGroups: value.proxyGroups.map((group) => reads.ProfileProxyGroup(
            name: group.name,
            type: group.type,
            proxies: group.proxies,
            defaultSelected: group.defaultSelected,
          )),
      rules: value.rules.map((rule) => reads.ProfileRouteRule(
            raw: rule.raw,
            kind: rule.kind,
            target: rule.target,
            policy: rule.policy,
          )),
      warnings: value.warnings,
      contentSizeBytes: Int64(value.contentSizeBytes),
      contentSha256: value.contentSha256,
    );

reads.ListProfilesResponse _profileListProto(
  ProfileListView value, {
  String nextPageToken = '',
}) =>
    reads.ListProfilesResponse(
      activeProfileId: value.activeProfileId,
      profiles: value.profiles.map(
        (summary) => reads.ProfileSummary(
          id: summary.id,
          sourceName: summary.sourceName,
          engine: summary.engine,
          configHash: summary.configHash,
          importedUnixSeconds: Int64(summary.importedAt),
          updatedUnixSeconds: Int64(summary.updatedAt),
          nodeCount: summary.nodeCount,
          proxyGroupCount: summary.proxyGroupCount,
          ruleCount: summary.ruleCount,
          warningCount: summary.warningCount,
          active: summary.active,
          contentSizeBytes: Int64(summary.contentSizeBytes),
          contentSha256: summary.contentSha256,
        ),
      ),
      nextPageToken: nextPageToken,
      stateVersion: common.StateVersion(
        lineage: value.stateVersion.lineage,
        generation: Int64(value.stateVersion.generation),
      ),
    );

reads.GetProfileContentResponse _profileContentProto(
  ProfileContentView value,
) =>
    reads.GetProfileContentResponse(
      profileId: value.profileId,
      contentSha256: value.contentSha256,
      contentSizeBytes: Int64(value.contentSizeBytes),
      content: value.content,
      stateVersion: common.StateVersion(
        lineage: value.stateVersion.lineage,
        generation: Int64(value.stateVersion.generation),
      ),
    );

reads.GetProfileDetailResponse _profileDetailProto(
  ProfileDetailView value,
) =>
    reads.GetProfileDetailResponse(
      profile: _profileProto(value.profile),
      updatedUnixSeconds: Int64(value.updatedAt),
      stateVersion: common.StateVersion(
        lineage: value.stateVersion.lineage,
        generation: Int64(value.stateVersion.generation),
      ),
    );

reads.UiPreferences _preferencesProto(UiPreferencesView value) =>
    reads.UiPreferences(
      languageTag: value.language,
      smartRouting: value.smartRouting,
      generation: Int64(value.generation),
      quickSettingsHintAcknowledged: value.quickSettingsHintAcknowledged,
      startupSelfTestDisabled: value.startupSelfTestDisabled,
      profileIntroductionSha256: value.profileIntroductionSha256.isEmpty
          ? null
          : value.profileIntroductionSha256,
    );

HostStateVersionView _hostStateVersionView(reads.HostStateVersion value) =>
    HostStateVersionView(
      lineage: value.lineage,
      generation: value.generation.toInt(),
    );

reads.HostStateVersion _hostStateVersionProto(HostStateVersionView value) =>
    reads.HostStateVersion(
      lineage: value.lineage,
      generation: Int64(value.generation),
    );

TunnelSessionCursorView _tunnelCursorView(reads.TunnelSessionCursor value) =>
    TunnelSessionCursorView(
      opaqueId: value.ref.opaqueId,
      generation: value.ref.generation.toInt(),
      revision: value.revision.toInt(),
      updatedAt: value.updatedUnixMs.toInt(),
    );

RuntimeEvidenceOwner _runtimeEvidenceOwnerView(
  reads.RuntimeEvidenceOwner value,
) {
  if (!value.hasTunnelSession() ||
      !value.hasTunnelArtifact() ||
      !value.tunnelArtifact.hasSmartRouting()) {
    throw const FormatException(
      'mock runtime evidence owner omitted required fields',
    );
  }
  return RuntimeEvidenceOwner(
    profileId: value.profileId,
    session: _tunnelCursorView(value.tunnelSession),
    artifact: TunnelArtifactIdentityView(
      configSha256: value.tunnelArtifact.configSha256,
      sourceStateVersion: CoreStateVersionView(
        lineage: value.tunnelArtifact.sourceStateVersion.lineage,
        generation: value.tunnelArtifact.sourceStateVersion.generation.toInt(),
      ),
      smartRouting: value.tunnelArtifact.smartRouting,
      routingPolicySha256: value.tunnelArtifact.routingPolicySha256,
    ),
  );
}

reads.TunnelSessionCursor _tunnelCursorProto(TunnelSessionCursorView value) =>
    reads.TunnelSessionCursor(
      ref: reads.TunnelSessionRef(
        opaqueId: value.opaqueId,
        generation: Int64(value.generation),
      ),
      revision: Int64(value.revision),
      updatedUnixMs: Int64(value.updatedAt),
    );

CorruptTunnelSnapshotView _corruptSnapshotView(
  reads.CorruptTunnelSnapshot value,
) =>
    CorruptTunnelSnapshotView(
      sha256: value.sha256,
      sizeBytes: value.sizeBytes.toInt(),
    );

reads.CorruptTunnelSnapshot _corruptSnapshotProto(
  CorruptTunnelSnapshotView value,
) =>
    reads.CorruptTunnelSnapshot(
      sha256: value.sha256,
      sizeBytes: Int64(value.sizeBytes),
    );

TunnelSessionExpectationView _tunnelExpectationView(
  reads.TunnelSessionExpectation value,
) =>
    switch (value.whichCurrent()) {
      reads.TunnelSessionExpectation_Current.absent =>
        const TunnelSessionExpectationView.absent(),
      reads.TunnelSessionExpectation_Current.session =>
        TunnelSessionExpectationView.session(_tunnelCursorView(value.session)),
      reads.TunnelSessionExpectation_Current.corrupt =>
        TunnelSessionExpectationView.corrupt(
          _corruptSnapshotView(value.corrupt),
        ),
      _ => throw const FormatException('tunnel expectation is missing'),
    };

TunnelStopReasonView _stopReasonView(reads.TunnelStopReason value) =>
    switch (value) {
      reads.TunnelStopReason.TUNNEL_STOP_REASON_USER =>
        TunnelStopReasonView.user,
      reads.TunnelStopReason.TUNNEL_STOP_REASON_START_TIMEOUT =>
        TunnelStopReasonView.startTimeout,
      reads.TunnelStopReason.TUNNEL_STOP_REASON_RECOVERY =>
        TunnelStopReasonView.recovery,
      _ => throw const FormatException('tunnel stop reason is unspecified'),
    };

reads.HostCommandReceipt _hostCommandProto(HostCommandReceiptView value) =>
    reads.HostCommandReceipt(
      ref: value.handle.toProto(),
      state: value.state,
      phase: switch (value.phase) {
        HostCommandPhaseView.preparing =>
          reads.HostCommandPhase.HOST_COMMAND_PHASE_PREPARING,
        HostCommandPhaseView.waitingExternal =>
          reads.HostCommandPhase.HOST_COMMAND_PHASE_WAITING_EXTERNAL,
        HostCommandPhaseView.dispatched =>
          reads.HostCommandPhase.HOST_COMMAND_PHASE_DISPATCHED,
        HostCommandPhaseView.settled =>
          reads.HostCommandPhase.HOST_COMMAND_PHASE_SETTLED,
      },
      replayed: value.replayed,
      tunnelSession: value.targetTunnel == null
          ? null
          : _tunnelCursorProto(value.targetTunnel!),
      updatedUnixMs: Int64(value.updatedAt),
      terminalUnixMs: Int64(value.terminalAt),
      terminalError: value.terminalError == null
          ? null
          : common.StructuredError(
              code: value.terminalError!.code,
              origin: value.terminalError!.origin,
              message: value.terminalError!.message,
              fieldViolations: value.terminalError!.fieldViolations.entries.map(
                (entry) => common.FieldViolation(
                  field_1: entry.key,
                  description: entry.value,
                ),
              ),
            ),
      hostStateVersion: _hostStateVersionProto(value.hostStateVersion),
    );

reads.HostSnapshotResponse _hostSnapshotProto(HostSnapshotView value) {
  final tunnel = _tunnelStatusProto(value.tunnel);
  return reads.HostSnapshotResponse(
    durable: reads.HostDurableSnapshot(
      hostStateVersion: _hostStateVersionProto(value.durable.hostStateVersion),
      preferences: _preferencesProto(value.durable.preferences),
      tunnelLifecycle: tunnel.lifecycle,
      nonterminalPublicCommands:
          value.durable.nonterminalPublicCommands.map(_hostCommandProto),
      dedupeFloorUnixMs: Int64(value.durable.dedupeFloorUnixMs),
      capturedUnixMs: Int64(value.durable.capturedUnixMs),
    ),
    runtime: tunnel.runtime,
  );
}

reads.TunnelArtifactIdentity _artifactIdentityProto(
  TunnelArtifactIdentityView value,
) =>
    reads.TunnelArtifactIdentity(
      configSha256: value.configSha256,
      routingPolicySha256:
          value.routingPolicySha256.isEmpty ? null : value.routingPolicySha256,
      sourceStateVersion: common.StateVersion(
        lineage: value.sourceStateVersion.lineage,
        generation: Int64(value.sourceStateVersion.generation),
      ),
      smartRouting: value.smartRouting,
    );

reads.RuntimeEvidenceProvenance _runtimeEvidenceProvenanceProto(
  RuntimeEvidenceProvenanceView value,
) =>
    reads.RuntimeEvidenceProvenance(
      profileId: value.profileId,
      tunnelSession: _tunnelCursorProto(value.tunnelSession),
      tunnelArtifact: _artifactIdentityProto(value.tunnelArtifact),
      producer: reads.RuntimeEvidenceProducerRef(
        opaqueId: value.producerOpaqueId,
        generation: Int64(value.producerGeneration),
        kind: switch (value.producerKind) {
          'connection_monitor' => reads.RuntimeEvidenceProducerKind
              .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
          'automatic_probe' => reads.RuntimeEvidenceProducerKind
              .RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE,
          'manual_probe' => reads.RuntimeEvidenceProducerKind
              .RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE,
          'startup_self_test' => reads.RuntimeEvidenceProducerKind
              .RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST,
          _ => throw const FormatException(
              'mock runtime evidence producer kind is invalid',
            ),
        },
      ),
    );

int _compareMockRuntimeObservations(
  RuntimeObservationView left,
  RuntimeObservationView right,
) {
  var comparison = right.observedAt.compareTo(left.observedAt);
  if (comparison != 0) {
    return comparison;
  }
  comparison = right.createdAt.compareTo(left.createdAt);
  if (comparison != 0) {
    return comparison;
  }
  comparison = left.id.compareTo(right.id);
  if (comparison != 0) {
    return comparison;
  }
  comparison = left.provenance!.producerOpaqueId.compareTo(
    right.provenance!.producerOpaqueId,
  );
  if (comparison != 0) {
    return comparison;
  }
  comparison = left.provenance!.producerGeneration.compareTo(
    right.provenance!.producerGeneration,
  );
  if (comparison != 0) {
    return comparison;
  }
  return left.provenance!.producerKind.compareTo(
    right.provenance!.producerKind,
  );
}

int _compareMockRuntimeMetricSamples(
  MetricSampleView left,
  MetricSampleView right,
) {
  var comparison = right.recordedAt.compareTo(left.recordedAt);
  if (comparison != 0) {
    return comparison;
  }
  comparison = left.id.compareTo(right.id);
  if (comparison != 0) {
    return comparison;
  }
  comparison = left.provenance!.producerOpaqueId.compareTo(
    right.provenance!.producerOpaqueId,
  );
  if (comparison != 0) {
    return comparison;
  }
  comparison = left.provenance!.producerGeneration.compareTo(
    right.provenance!.producerGeneration,
  );
  if (comparison != 0) {
    return comparison;
  }
  return left.provenance!.producerKind.compareTo(
    right.provenance!.producerKind,
  );
}

int _compareMockRuntimeChanges(
  RuntimeChangeView left,
  RuntimeChangeView right,
) {
  final createdComparison = right.createdAt.compareTo(left.createdAt);
  if (createdComparison != 0) {
    return createdComparison;
  }
  return left.id.compareTo(right.id);
}

reads.RuntimeEvidenceProvenance _mockRuntimeEvidenceProvenanceProto(
  String profileId,
  CoreStateVersionView sourceStateVersion,
  reads.RuntimeEvidenceProducerKind kind,
) {
  return reads.RuntimeEvidenceProvenance(
    profileId: profileId,
    tunnelSession: reads.TunnelSessionCursor(
      ref: reads.TunnelSessionRef(
        opaqueId:
            'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
        generation: Int64.ONE,
      ),
      revision: Int64.ONE,
      updatedUnixMs: Int64(1735689599000),
    ),
    tunnelArtifact: reads.TunnelArtifactIdentity(
      configSha256:
          'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
      sourceStateVersion: common.StateVersion(
        lineage: sourceStateVersion.lineage,
        generation: Int64(sourceStateVersion.generation),
      ),
      smartRouting: true,
    ),
    producer: _mockRuntimeEvidenceProducerProto(kind),
  );
}

reads.RuntimeEvidenceProvenance _mockRuntimeEvidenceProvenanceForOwnerProto(
  RuntimeEvidenceOwner owner,
  reads.RuntimeEvidenceProducerKind kind,
) =>
    reads.RuntimeEvidenceProvenance(
      profileId: owner.profileId,
      tunnelSession: _tunnelCursorProto(owner.session),
      tunnelArtifact: _artifactIdentityProto(owner.artifact),
      producer: _mockRuntimeEvidenceProducerProto(kind),
    );

reads.RuntimeEvidenceProducerRef _mockRuntimeEvidenceProducerProto(
  reads.RuntimeEvidenceProducerKind kind,
) {
  final (prefix, suffix) = switch (kind) {
    reads.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR =>
      ('rm1', 'cccccccccccccccccccccccccccccccc'),
    reads.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE =>
      ('ap1', 'dddddddddddddddddddddddddddddddd'),
    reads.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE =>
      ('mp1', 'eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee'),
    reads.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST =>
      ('sp1', 'ffffffffffffffffffffffffffffffff'),
    _ => throw const FormatException(
        'mock runtime evidence producer kind is unspecified',
      ),
  };
  return reads.RuntimeEvidenceProducerRef(
    opaqueId: '$prefix:$suffix',
    generation: Int64.ONE,
    kind: kind,
  );
}

reads.TunnelStatusResponse _hostTunnelSnapshotProto(
  HostTunnelSnapshotView value,
) =>
    _tunnelStatusProto(value);

reads.NotificationPermissionStatusResponse _notificationProto(
  NotificationPermissionView value,
) =>
    reads.NotificationPermissionStatusResponse(
      granted: value.granted,
      required: value.required,
      requested: value.requested,
      permanentlyDenied: false,
    );

reads.ActivityRequestReceipt _completedActivity(reads.ActivityRequestRef ref) {
  final now = DateTime.now().millisecondsSinceEpoch;
  return reads.ActivityRequestReceipt(
    ref: ref.clone(),
    state: reads.ActivityRequestState.ACTIVITY_REQUEST_STATE_COMPLETED,
    replayed: false,
    updatedUnixMs: Int64(now),
    terminalUnixMs: Int64(now),
  );
}

reads.ActivityRequestReceipt _cancelledActivity(reads.ActivityRequestRef ref) {
  final now = DateTime.now().millisecondsSinceEpoch;
  return reads.ActivityRequestReceipt(
    ref: ref.clone(),
    state: reads.ActivityRequestState.ACTIVITY_REQUEST_STATE_CANCELLED,
    replayed: false,
    updatedUnixMs: Int64(now),
    terminalUnixMs: Int64(now),
  );
}

ControlV1PlatformSettingsDestination _settingsDestinationView(
  reads.SettingsDestination value,
) =>
    switch (value) {
      reads.SettingsDestination.SETTINGS_DESTINATION_APPLICATION_DETAILS =>
        ControlV1PlatformSettingsDestination.applicationDetails,
      reads.SettingsDestination.SETTINGS_DESTINATION_GENERAL =>
        ControlV1PlatformSettingsDestination.general,
      reads.SettingsDestination.SETTINGS_DESTINATION_BATTERY_OPTIMIZATION =>
        ControlV1PlatformSettingsDestination.batteryOptimization,
      _ => throw const FormatException('settings destination is unspecified'),
    };

reads.PathRef _pathProto(PathRefView value) => reads.PathRef(
      type: switch (value.type) {
        'direct' => reads.PathType.PATH_TYPE_DIRECT,
        'proxy_group' => reads.PathType.PATH_TYPE_PROXY_GROUP,
        'node' => reads.PathType.PATH_TYPE_NODE,
        _ => throw FormatException('unknown mock path type: ${value.type}'),
      },
      name: value.name,
    );

String _pathTypeName(reads.PathType value) => switch (value) {
      reads.PathType.PATH_TYPE_DIRECT => 'direct',
      reads.PathType.PATH_TYPE_PROXY_GROUP => 'proxy_group',
      reads.PathType.PATH_TYPE_NODE => 'node',
      _ => throw const FormatException('path type is unspecified'),
    };

reads.RuntimeStrategy _strategyProto(String value) => switch (value) {
      'balanced' => reads.RuntimeStrategy.RUNTIME_STRATEGY_BALANCED,
      'manual_order' => reads.RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER,
      'latency_first' => reads.RuntimeStrategy.RUNTIME_STRATEGY_LATENCY_FIRST,
      'bandwidth_first' =>
        reads.RuntimeStrategy.RUNTIME_STRATEGY_BANDWIDTH_FIRST,
      'sticky' => reads.RuntimeStrategy.RUNTIME_STRATEGY_STICKY,
      _ => throw FormatException('unknown runtime strategy: $value'),
    };

String _strategyName(reads.RuntimeStrategy value) => switch (value) {
      reads.RuntimeStrategy.RUNTIME_STRATEGY_BALANCED => 'balanced',
      reads.RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER => 'manual_order',
      reads.RuntimeStrategy.RUNTIME_STRATEGY_LATENCY_FIRST => 'latency_first',
      reads.RuntimeStrategy.RUNTIME_STRATEGY_BANDWIDTH_FIRST =>
        'bandwidth_first',
      reads.RuntimeStrategy.RUNTIME_STRATEGY_STICKY => 'sticky',
      _ => throw const FormatException('runtime strategy is unspecified'),
    };

reads.RuntimeLogLevel _logLevelProto(String value) => switch (value) {
      'error' => reads.RuntimeLogLevel.RUNTIME_LOG_LEVEL_ERROR,
      'info' => reads.RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO,
      'debug' => reads.RuntimeLogLevel.RUNTIME_LOG_LEVEL_DEBUG,
      _ => throw FormatException('unknown runtime log level: $value'),
    };

String _logLevelName(reads.RuntimeLogLevel value) => switch (value) {
      reads.RuntimeLogLevel.RUNTIME_LOG_LEVEL_ERROR => 'error',
      reads.RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO => 'info',
      reads.RuntimeLogLevel.RUNTIME_LOG_LEVEL_DEBUG => 'debug',
      _ => throw const FormatException('runtime log level is unspecified'),
    };

reads.RuntimePolicy _runtimePolicyProto(
  String profileId,
  RuntimePolicyView value,
) =>
    reads.RuntimePolicy(
      profileId: profileId,
      enabled: value.enabled,
      candidatePaths: value.candidatePaths.map(_pathProto),
      strategy: _strategyProto(value.strategy),
      logLevel: _logLevelProto(value.logLevel),
      cacheTtlSeconds: Int64(value.cacheTtlSeconds),
      suspectThreshold: value.suspectThreshold,
      probeTimeoutMs: value.probeTimeoutMs,
      probeExpected: value.probeExpected,
      bandwidthBytes: Int64(value.bandwidthBytes),
    );

RuntimePolicyView _runtimePolicyView(reads.RuntimePolicyCommand value) =>
    RuntimePolicyView(
      enabled: value.enabled,
      candidatePaths: value.candidatePaths
          .map((path) => PathRefView(
                type: _pathTypeName(path.type),
                name: path.name,
              ))
          .toList(growable: false),
      strategy: _strategyName(value.strategy),
      logLevel: _logLevelName(value.logLevel),
      cacheTtlSeconds: value.cacheTtlSeconds.toInt(),
      suspectThreshold: value.suspectThreshold,
      probeTimeoutMs: value.probeTimeoutMs,
      probeExpected: value.probeExpected,
      bandwidthBytes: value.bandwidthBytes.toInt(),
    );

RuleOverlayDraft _ruleOverlayDraft(reads.UpsertRuleOverlayRequest value) {
  final command =
      value.whichAction() == reads.UpsertRuleOverlayRequest_Action.create_2
          ? value.create_2
          : value.update.rule;
  return RuleOverlayDraft(
    id: value.whichAction() == reads.UpsertRuleOverlayRequest_Action.update
        ? value.update.ruleId
        : '',
    name: command.name,
    enabled: command.enabled,
    kind: _runtimeMatchKindName(command.kind),
    value: command.value,
    strategy: _strategyName(command.strategy),
    cacheTtlSeconds: command.cacheTtlSeconds.toInt(),
    candidatePaths: command.candidatePaths
        .map((path) => PathRefView(
              type: _pathTypeName(path.type),
              name: path.name,
            ))
        .toList(growable: false),
    fixedPath: command.hasFixedPath()
        ? PathRefView(
            type: _pathTypeName(command.fixedPath.type),
            name: command.fixedPath.name,
          )
        : null,
  );
}

String _runtimeMatchKindName(reads.RuntimeMatchKind value) => switch (value) {
      reads.RuntimeMatchKind.RUNTIME_MATCH_KIND_MATCH => 'MATCH',
      reads.RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN => 'DOMAIN',
      reads.RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN_SUFFIX =>
        'DOMAIN-SUFFIX',
      reads.RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN_KEYWORD =>
        'DOMAIN-KEYWORD',
      reads.RuntimeMatchKind.RUNTIME_MATCH_KIND_IP_CIDR => 'IP-CIDR',
      reads.RuntimeMatchKind.RUNTIME_MATCH_KIND_IP_CIDR6 => 'IP-CIDR6',
      _ => throw const FormatException('runtime match kind is unspecified'),
    };

reads.MetricSample _runtimeMetricSampleProto(
  MetricSampleView value,
  String fallbackProfileId,
  int fallbackIndex, {
  required CoreStateVersionView fallbackStateVersion,
}) =>
    reads.MetricSample(
      id: value.id.isEmpty ? 'mock-metric-$fallbackIndex' : value.id,
      profileId: value.profileId.isEmpty ? fallbackProfileId : value.profileId,
      matchKind: value.matchKind,
      matchValue: value.matchValue,
      path: _pathProto(value.path),
      success: value.success,
      latencyMs: Int64(value.latencyMs),
      throughputBps: Int64(value.throughputBps),
      transferBytes: Int64(value.transferBytes),
      failureReason: value.failureReason,
      recordedUnixSeconds: Int64(value.recordedAt),
      provenance: value.provenance == null
          ? _mockRuntimeEvidenceProvenanceProto(
              fallbackProfileId,
              fallbackStateVersion,
              reads.RuntimeEvidenceProducerKind
                  .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
            )
          : _runtimeEvidenceProvenanceProto(value.provenance!),
    );

reads.RuleOverlay _runtimeRuleOverlayProto(
  String profileId,
  RuleOverlayView value,
) =>
    reads.RuleOverlay(
      id: value.id,
      profileId: profileId,
      name: value.name,
      enabled: value.enabled,
      kind: value.kind,
      value: value.value,
      candidatePaths: value.candidatePaths.map(_pathProto),
      strategy: _strategyProto(value.strategy),
      cacheTtlSeconds: Int64(value.cacheTtlSeconds),
      fixedPath: value.fixedPath == null ? null : _pathProto(value.fixedPath!),
    );

reads.DecisionCache _runtimeDecisionCacheProto(
  String profileId,
  DecisionCacheView value,
) =>
    reads.DecisionCache(
      id: value.id,
      profileId: profileId,
      matchKind: value.matchKind,
      matchValue: value.matchValue,
      selectedPath: _pathProto(value.selectedPath),
      strategy: _strategyProto(value.strategy),
      reason: value.reason,
      confidence: value.confidence,
      latencyMs: Int64(value.latencyMs),
      throughputBps: Int64(value.throughputBps),
      successRate: value.successRate,
      source: value.source,
      sampleCount: value.sampleCount,
      lastSampleUnixSeconds: Int64(value.lastSampleAt),
      expiresUnixSeconds: Int64(value.expiresAt),
    );

reads.RuntimeChange _runtimeChangeProto(
  RuntimeChangeView value,
  String fallbackProfileId,
  CoreStateVersionView fallbackStateVersion,
) {
  final profileId =
      value.profileId.isEmpty ? fallbackProfileId : value.profileId;
  return reads.RuntimeChange(
    id: value.id,
    profileId: profileId,
    kind: value.kind,
    action: value.action,
    targetId: value.targetId,
    matchKind: value.matchKind,
    matchValue: value.matchValue,
    selectedPath: value.selectedPath,
    summary: value.summary,
    rollbackAction: value.rollbackAction,
    previousRuntimePolicy: value.previousRuntimePolicy == null
        ? null
        : _runtimePolicyProto(profileId, value.previousRuntimePolicy!),
    previousRuleOverlay: value.previousRuleOverlay == null
        ? null
        : _runtimeRuleOverlayProto(profileId, value.previousRuleOverlay!),
    previousDecisionCache: value.previousDecisionCache == null
        ? null
        : _runtimeDecisionCacheProto(profileId, value.previousDecisionCache!),
    previousMetricSamples: value.previousMetricSamples.indexed.map(
      (entry) => _runtimeMetricSampleProto(
        entry.$2,
        profileId,
        entry.$1,
        fallbackStateVersion: fallbackStateVersion,
      ),
    ),
    createdUnixSeconds: Int64(value.createdAt),
  );
}

reads.RuntimeConfigResponse _runtimeConfigProto(RuntimeConfigView value) =>
    reads.RuntimeConfigResponse(
      profileId: value.profileId,
      configurationRevision: value.configurationRevision,
      selectorOverrides: value.selectorOverrides.controlRevision == BigInt.zero
          ? null
          : reads.SelectorGroupOverridesSnapshot(
              controlRevision: Int64.parseInt(
                  value.selectorOverrides.controlRevision.toString()),
              selections: (value.selectorOverrides.selections.keys.toList()
                    ..sort())
                  .map((group) => reads.SelectorGroupSelection(
                      groupName: group,
                      selectedMember:
                          value.selectorOverrides.selections[group])),
            ),
      runtimePolicy: _runtimePolicyProto(value.profileId, value.runtimePolicy),
      availablePaths: value.availablePaths.map(_pathProto),
      ruleOverlays: value.ruleOverlays.map(
        (rule) => reads.RuleOverlay(
          id: rule.id,
          profileId: value.profileId,
          name: rule.name,
          enabled: rule.enabled,
          kind: rule.kind,
          value: rule.value,
          candidatePaths: rule.candidatePaths.map(_pathProto),
          strategy: _strategyProto(rule.strategy),
          cacheTtlSeconds: Int64(rule.cacheTtlSeconds),
          fixedPath:
              rule.fixedPath == null ? null : _pathProto(rule.fixedPath!),
        ),
      ),
      decisionCache: value.decisionCache.indexed.map(
        (entry) => reads.DecisionCache(
          id: entry.$2.id.isEmpty ? 'mock-cache-${entry.$1}' : entry.$2.id,
          profileId: value.profileId,
          matchKind: entry.$2.matchKind,
          matchValue: entry.$2.matchValue,
          selectedPath: _pathProto(entry.$2.selectedPath),
          strategy: _strategyProto(entry.$2.strategy),
          reason: entry.$2.reason,
          confidence: entry.$2.confidence,
          latencyMs: Int64(entry.$2.latencyMs),
          throughputBps: Int64(entry.$2.throughputBps),
          successRate: entry.$2.successRate,
          source: entry.$2.source,
          sampleCount: entry.$2.sampleCount,
          lastSampleUnixSeconds: Int64(entry.$2.lastSampleAt),
          expiresUnixSeconds: Int64(entry.$2.expiresAt),
        ),
      ),
      observations: value.observations.indexed.map(
        (entry) => _runtimeObservationProto(
          entry.$2,
          value.profileId,
          entry.$1,
          fallbackStateVersion: value.stateVersion,
        ),
      ),
      observationTotal: value.observationTotal,
      metricSamples: value.metricSamples.indexed.map(
        (entry) => _runtimeMetricSampleProto(
          entry.$2,
          value.profileId,
          entry.$1,
          fallbackStateVersion: value.stateVersion,
        ),
      ),
      metricSampleTotal: value.metricSampleTotal,
      changeHistory: value.changeHistory.map(
        (change) => _runtimeChangeProto(
          change,
          value.profileId,
          value.stateVersion,
        ),
      ),
      changeHistoryTotal: value.changeHistoryTotal,
      stateVersion: common.StateVersion(
        lineage: value.stateVersion.lineage,
        generation: Int64(value.stateVersion.generation),
      ),
    );

reads.RuntimeObservation _runtimeObservationProto(
  RuntimeObservationView value,
  String fallbackProfileId,
  int fallbackIndex, {
  required CoreStateVersionView fallbackStateVersion,
}) =>
    reads.RuntimeObservation(
      id: value.id.isEmpty ? 'mock-observation-$fallbackIndex' : value.id,
      profileId: value.profileId.isEmpty ? fallbackProfileId : value.profileId,
      state: value.state,
      network: value.network,
      host: value.host,
      destination: value.destination,
      rule: value.rule,
      outbound: value.outbound,
      outboundType: value.outboundType,
      chain: value.chain,
      uploadBytes: Int64(value.uploadBytes),
      downloadBytes: Int64(value.downloadBytes),
      createdUnixSeconds: Int64(value.createdAt),
      observedUnixSeconds: Int64(value.observedAt),
      closedUnixSeconds: Int64(value.closedAt),
      suspect: value.suspect,
      reason: value.reason,
      provenance: value.provenance == null
          ? _mockRuntimeEvidenceProvenanceProto(
              fallbackProfileId,
              fallbackStateVersion,
              reads.RuntimeEvidenceProducerKind
                  .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
            )
          : _runtimeEvidenceProvenanceProto(value.provenance!),
    );

reads.PrepareTunnelArtifactResponse _artifactProto(
  reads.PrepareTunnelArtifactRequest request,
  CompileResultView value,
) {
  final summary = value.executionSummary;
  if (summary == null) {
    throw StateError('mock tunnel artifact omitted its execution summary');
  }
  return reads.PrepareTunnelArtifactResponse(
    profileId: request.profileId,
    sourceStateVersion: request.minimumStateVersion.clone(),
    target: reads.TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO,
    configYaml: value.configYaml,
    configHash: value.configHash,
    warnings: value.warnings,
    runtimeRulesApplied: value.runtimeRulesApplied.map(
      (rule) => reads.CompiledRuntimeRule(
        source: rule.source,
        sourceId: rule.sourceId,
        matchKind: rule.matchKind,
        matchValue: rule.matchValue,
        path: _pathProto(rule.path),
        reason: rule.reason,
      ),
    ),
    hostExecutionCapability: request.hostExecutionCapability.clone(),
    executionSummary: reads.TunnelArtifactExecutionSummary(
      mihomo: reads.MihomoExecutionSummary(
        tunExecutionMode: switch (summary.tunExecutionMode) {
          TunnelTunExecutionModeView.hostExternalFd => reads
              .TunnelArtifactTunExecutionMode
              .TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD,
        },
        hostAutoRouteEnabled: summary.hostAutoRouteEnabled,
        hostStrictRouteEnabled: summary.hostStrictRouteEnabled,
        configTunEnabled: summary.configTunEnabled,
        configAutoRouteEnabled: summary.configAutoRouteEnabled,
        configStrictRouteEnabled: summary.configStrictRouteEnabled,
        configRouteAutoDetectInterfaceEnabled:
            summary.configRouteAutoDetectInterfaceEnabled,
        dnsHijackEnabled: summary.dnsHijackEnabled,
        tunStack: summary.tunStack,
        tunMtu: summary.tunMtu,
        routeRuleCount: summary.routeRuleCount,
        proxyCount: summary.proxyCount,
        proxyGroupCount: summary.proxyGroupCount,
        firstMatchRuleTarget: summary.firstMatchRuleTarget,
      ),
    ),
  );
}

reads.PreviewProfileArtifactResponse _profileArtifactPreviewProto(
  reads.PreviewProfileArtifactRequest request,
  ProfileArtifactPreviewView preview,
) {
  final value = preview.result;
  final summary = value.executionSummary;
  if (summary == null) {
    throw StateError(
      'mock profile artifact preview omitted its execution summary',
    );
  }
  final response = reads.PreviewProfileArtifactResponse(
    contentDescriptor:
        _profileContentDescriptorProto(preview.contentDescriptor),
    sourceStateVersion: common.StateVersion(
      lineage: preview.sourceStateVersion.lineage,
      generation: Int64(preview.sourceStateVersion.generation),
    ),
    target: reads.TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO,
    configYaml: value.configYaml,
    configHash: value.configHash,
    warnings: value.warnings,
    runtimeRulesApplied: value.runtimeRulesApplied.map(
      (rule) => reads.CompiledRuntimeRule(
        source: rule.source,
        sourceId: rule.sourceId,
        matchKind: rule.matchKind,
        matchValue: rule.matchValue,
        path: _pathProto(rule.path),
        reason: rule.reason,
      ),
    ),
    validUntilUnixSeconds: Int64(preview.validUntilUnixSeconds),
    hostExecutionCapability: request.hostExecutionCapability.clone(),
    executionSummary: reads.TunnelArtifactExecutionSummary(
      mihomo: reads.MihomoExecutionSummary(
        tunExecutionMode: switch (summary.tunExecutionMode) {
          TunnelTunExecutionModeView.hostExternalFd => reads
              .TunnelArtifactTunExecutionMode
              .TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD,
        },
        hostAutoRouteEnabled: summary.hostAutoRouteEnabled,
        hostStrictRouteEnabled: summary.hostStrictRouteEnabled,
        configTunEnabled: summary.configTunEnabled,
        configAutoRouteEnabled: summary.configAutoRouteEnabled,
        configStrictRouteEnabled: summary.configStrictRouteEnabled,
        configRouteAutoDetectInterfaceEnabled:
            summary.configRouteAutoDetectInterfaceEnabled,
        dnsHijackEnabled: summary.dnsHijackEnabled,
        tunStack: summary.tunStack,
        tunMtu: summary.tunMtu,
        routeRuleCount: summary.routeRuleCount,
        proxyCount: summary.proxyCount,
        proxyGroupCount: summary.proxyGroupCount,
        firstMatchRuleTarget: summary.firstMatchRuleTarget,
      ),
    ),
  );
  if (preview.baseProfileId case final baseProfileId?) {
    response.baseProfileId = baseProfileId;
  }
  if (preview.routingPolicyImpact case final impact?) {
    response
      ..routingPolicyEvidence = reads.RoutingPolicyEvidence(
        policySha256: impact.oldPolicySha256,
        mode: reads.RoutingPolicyMode.ROUTING_POLICY_MODE_CUSTOM,
        dynamicRulesEnabled: true,
        profileContentSha256: impact.oldProfileContentSha256,
      )
      ..routingPolicyImpact = reads.RoutingPolicyImpact(
        oldProfileContentSha256: impact.oldProfileContentSha256,
        newProfileContentSha256: impact.newProfileContentSha256,
        oldPolicySha256: impact.oldPolicySha256,
        newPolicySha256: impact.newPolicySha256,
        compatibility: switch (impact.compatibility) {
          RoutingPolicyCompatibilityView.applicable => reads
              .RoutingPolicyCompatibility
              .ROUTING_POLICY_COMPATIBILITY_APPLICABLE,
          RoutingPolicyCompatibilityView.needsPathSelection => reads
              .RoutingPolicyCompatibility
              .ROUTING_POLICY_COMPATIBILITY_NEEDS_PATH_SELECTION,
          RoutingPolicyCompatibilityView.profileChanged => reads
              .RoutingPolicyCompatibility
              .ROUTING_POLICY_COMPATIBILITY_PROFILE_CHANGED,
          RoutingPolicyCompatibilityView.templateUnavailable => reads
              .RoutingPolicyCompatibility
              .ROUTING_POLICY_COMPATIBILITY_TEMPLATE_UNAVAILABLE,
          RoutingPolicyCompatibilityView.migrationRequired => reads
              .RoutingPolicyCompatibility
              .ROUTING_POLICY_COMPATIBILITY_MIGRATION_REQUIRED,
        },
        issues: impact.issues.map(
          (issue) => reads.RoutingPolicyIssue(
            code: issue.code,
            messageKey: issue.messageKey,
            field_3: issue.field,
            path: issue.path == null ? null : _pathProto(issue.path!),
          ),
        ),
        requiresUserDecision: impact.requiresUserDecision,
      );
  }
  return response;
}

common.TunnelArtifactHostExecutionCapability
    _mockTunnelArtifactHostExecutionCapability(common.Platform platform) =>
        common.TunnelArtifactHostExecutionCapability(
          capabilityId: 'netpilot.mock.tun',
          revision: 1,
          platform: platform,
          ingressMode:
              common.TunnelArtifactIngressMode.TUNNEL_ARTIFACT_INGRESS_MODE_TUN,
          tun: common.TunnelArtifactTunExecutionCapability(
            addresses: const ['172.19.0.1/30'],
            mtu: 9000,
            dnsCaptureMode: common.TunnelArtifactDNSCaptureMode
                .TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK,
            dnsAddresses: const ['172.19.0.2'],
            autoRoute: true,
            strictRoute: true,
            stack: 'system',
          ),
          routeAutoDetectInterface: true,
          ruleSetPolicy: common.TunnelArtifactRuleSetPolicy
              .TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE,
          ownerRuleResolution: common.TunnelArtifactOwnerRuleResolution
              .TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE,
        );

reads.TunnelStatusResponse _tunnelStatusProto(
  TunnelStatusView value,
) {
  final hostStateVersion = value.lifecycle.hostStateVersion;
  if (hostStateVersion == null) {
    throw const FormatException(
      'mock tunnel status has no Host authority version',
    );
  }
  return reads.TunnelStatusResponse(
    lifecycle: reads.TunnelLifecycleSnapshot(
      state: _tunnelLifecycleStateProto(value.lifecycle.state),
      session: _tunnelSessionIdentityProto(value.lifecycle.session),
      hostStateVersion: _hostStateVersionProto(hostStateVersion),
      profileId: value.lifecycle.profileId,
      artifactApply: _artifactApplyProto(value.lifecycle.artifactApply),
      failure: value.lifecycle.failure == null
          ? null
          : _structuredTunnelFailureProto(value.lifecycle.failure!),
    ),
    runtime: _tunnelRuntimeProto(value.runtime),
  );
}

reads.HostDiagnosticsSnapshot _hostDiagnosticsProto(
  HostDiagnosticsView value,
) =>
    reads.HostDiagnosticsSnapshot(
      app: value.app == null ? null : _hostApplicationProto(value.app!),
      ui: value.ui == null ? null : _uiHostDiagnosticsProto(value.ui!),
      observedUnixMs: _int64(value.observedAt),
      collectionIssues: value.collectionIssues.map(
        (issue) => reads.HostDiagnosticCollectionIssue(
          section: switch (issue.section) {
            HostDiagnosticSectionView.application =>
              reads.HostDiagnosticSection.HOST_DIAGNOSTIC_SECTION_APPLICATION,
            HostDiagnosticSectionView.ui =>
              reads.HostDiagnosticSection.HOST_DIAGNOSTIC_SECTION_UI,
            HostDiagnosticSectionView.platform =>
              reads.HostDiagnosticSection.HOST_DIAGNOSTIC_SECTION_PLATFORM,
          },
          code: common.ErrorCode.valueOf(issue.code) ??
              (throw const FormatException(
                'mock host diagnostic issue has an unknown error code',
              )),
          message: issue.message,
          retryable: issue.retryable,
        ),
      ),
      android: value.android == null
          ? null
          : _androidHostDiagnosticsProto(value.android!),
    );

reads.HostApplicationDiagnostics _hostApplicationProto(
  HostApplicationDiagnosticsView value,
) =>
    reads.HostApplicationDiagnostics(
      applicationId: value.applicationId,
      versionName: value.versionName,
      versionCode: _int64(value.versionCode),
    );

reads.UiHostDiagnostics _uiHostDiagnosticsProto(
  UiHostDiagnosticsView value,
) =>
    reads.UiHostDiagnostics(
      currentSession: value.currentSession == null
          ? null
          : _uiSessionProto(value.currentSession!),
      currentFrames: value.currentFrames == null
          ? null
          : _uiFramesProto(value.currentFrames!),
      currentInput: value.currentInput == null
          ? null
          : _pointerInputProto(value.currentInput!),
      previousSession: value.previousSession == null
          ? null
          : _uiSessionProto(value.previousSession!),
      previousFrames: value.previousFrames == null
          ? null
          : _uiFramesProto(value.previousFrames!),
      previousInput: value.previousInput == null
          ? null
          : _pointerInputProto(value.previousInput!),
      watchdog:
          value.watchdog == null ? null : _uiWatchdogProto(value.watchdog!),
      telemetryOwner: value.telemetryOwner == null
          ? null
          : _uiTelemetryOwnerProto(value.telemetryOwner!),
    );

reads.UiSessionDiagnostics _uiSessionProto(UiSessionDiagnosticsView value) =>
    reads.UiSessionDiagnostics(
      sessionId: value.sessionId,
      sequence: _int64(value.sequence),
      startedUnixMs: _int64(value.startedAt),
      lastHeartbeatUnixMs: _int64(value.lastHeartbeatAt),
      lastForegroundUnixMs: _int64(value.lastForegroundAt),
      heartbeatCount: _int64(value.heartbeatCount),
      lastHeartbeatGapMs: _int64(value.lastHeartbeatGapMs),
      maxHeartbeatGapMs: _int64(value.maxHeartbeatGapMs),
      lastEventLoopLagMs: _int64(value.lastEventLoopLagMs),
      maxEventLoopLagMs: _int64(value.maxEventLoopLagMs),
      maxForegroundGapMs: _int64(value.maxForegroundGapMs),
      tabIndex: value.tabIndex,
      busy: value.busy,
      busyPhase: value.busyPhase,
      runtimeRefreshInProgress: value.runtimeRefreshInProgress,
      startupSelfTestInProgress: value.startupSelfTestInProgress,
      exportDiagnosticsInProgress: value.exportDiagnosticsInProgress,
      lifecycle:
          value.lifecycle == null ? null : _uiLifecycleProto(value.lifecycle!),
      tunnelState: value.tunnelState == null
          ? null
          : _tunnelLifecycleStateProto(value.tunnelState!),
      cleanShutdown: value.cleanShutdown,
      endedUnixMs: _int64(value.endedAt),
      endReason: value.endReason,
      restartGapMs: _int64(value.restartGapMs),
      sinceLastForegroundMs: _int64(value.sinceLastForegroundMs),
    );

reads.UiFrameDiagnostics _uiFramesProto(UiFrameDiagnosticsView value) =>
    reads.UiFrameDiagnostics(
      frameCount: _int64(value.frameCount),
      slowFrameCount: _int64(value.slowFrameCount),
      frozenFrameCount: _int64(value.frozenFrameCount),
      maxBuildMs: _int64(value.maxBuildMs),
      maxRasterMs: _int64(value.maxRasterMs),
      maxTotalMs: _int64(value.maxTotalMs),
      lastSlowFrameUnixMs: _int64(value.lastSlowFrameAt),
    );

reads.PointerInputDiagnostics _pointerInputProto(
  PointerInputDiagnosticsView value,
) =>
    reads.PointerInputDiagnostics(
      pointerDownCount: _int64(value.pointerDownCount),
      pointerUpCount: _int64(value.pointerUpCount),
      pointerCancelCount: _int64(value.pointerCancelCount),
      lastPointerDownUnixMs: _int64(value.lastPointerDownAt),
      lastPointerUpUnixMs: _int64(value.lastPointerUpAt),
      lastPointerCancelUnixMs: _int64(value.lastPointerCancelAt),
      lastPointerUnixMs: _int64(value.lastPointerAt),
      lastPointerKind: value.lastPointerKind == null
          ? null
          : _uiPointerKindProto(value.lastPointerKind!),
      lastPointerAgeMs: _int64(value.lastPointerAgeMs),
    );

reads.UiWatchdogDiagnostics _uiWatchdogProto(
  UiWatchdogDiagnosticsView value,
) =>
    reads.UiWatchdogDiagnostics(
      stallCount: _int64(value.stallCount),
      lastStallUnixMs: _int64(value.lastStallAt),
      lastStallAgeMs: _int64(value.lastStallAgeMs),
      maxStallAgeMs: _int64(value.maxStallAgeMs),
      lastStallSessionId: value.lastStallSessionId,
      lastStallLifecycle: value.lastStallLifecycle == null
          ? null
          : _uiLifecycleProto(value.lastStallLifecycle!),
      lastStallTunnelState: value.lastStallTunnelState == null
          ? null
          : _tunnelLifecycleStateProto(value.lastStallTunnelState!),
      lastStallBusyPhase: value.lastStallBusyPhase,
    );

reads.UiTelemetryOwnerDiagnostics _uiTelemetryOwnerProto(
  UiTelemetryOwnerDiagnosticsView value,
) =>
    reads.UiTelemetryOwnerDiagnostics(
      state: switch (value.state) {
        UiTelemetryOwnerStateView.open =>
          reads.UiTelemetryOwnerState.UI_TELEMETRY_OWNER_STATE_OPEN,
        UiTelemetryOwnerStateView.poisoned =>
          reads.UiTelemetryOwnerState.UI_TELEMETRY_OWNER_STATE_POISONED,
        UiTelemetryOwnerStateView.closed =>
          reads.UiTelemetryOwnerState.UI_TELEMETRY_OWNER_STATE_CLOSED,
      },
      ownerGeneration: Int64(value.ownerGeneration),
      activeClaimId: _int64(value.activeClaimId),
      lastTerminal: value.lastTerminal == null
          ? null
          : _uiTelemetryTerminalProto(value.lastTerminal!),
      acceptedCount: Int64(value.acceptedCount),
      rejectedCount: Int64(value.rejectedCount),
      startTimeoutCount: Int64(value.startTimeoutCount),
      runningTimeoutCount: Int64(value.runningTimeoutCount),
      lateCompletionCount: Int64(value.lateCompletionCount),
      laneRotationCount: Int64(value.laneRotationCount),
      laneExhaustionCount: Int64(value.laneExhaustionCount),
      terminalCallbackErrorCount: Int64(value.terminalCallbackErrorCount),
    );

reads.AndroidHostDiagnostics _androidHostDiagnosticsProto(
  AndroidHostDiagnosticsView value,
) =>
    reads.AndroidHostDiagnostics(
      os: value.os == null
          ? null
          : reads.AndroidOsDiagnostics(
              sdkInt: value.os!.sdkInt,
              release: value.os!.release,
            ),
      device: value.device == null
          ? null
          : reads.AndroidDeviceDiagnostics(
              manufacturer: value.device!.manufacturer,
              model: value.device!.model,
              brand: value.device!.brand,
              supportedAbis: value.device!.supportedAbis,
            ),
      batteryOptimization: value.batteryOptimization == null
          ? null
          : switch (value.batteryOptimization!) {
              AndroidBatteryOptimizationStateView.notApplicable => reads
                  .AndroidBatteryOptimizationState
                  .ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_APPLICABLE,
              AndroidBatteryOptimizationStateView.exempt => reads
                  .AndroidBatteryOptimizationState
                  .ANDROID_BATTERY_OPTIMIZATION_STATE_EXEMPT,
              AndroidBatteryOptimizationStateView.notExempt => reads
                  .AndroidBatteryOptimizationState
                  .ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_EXEMPT,
            },
      mainLooper: value.mainLooper == null
          ? null
          : _androidMainLooperProto(value.mainLooper!),
      nativeInput: value.nativeInput == null
          ? null
          : _pointerInputProto(value.nativeInput!),
      previousNativeInput: value.previousNativeInput == null
          ? null
          : _pointerInputProto(value.previousNativeInput!),
      recentApplicationExits: value.recentApplicationExits.map(
        (exit) => reads.AndroidApplicationExitInfo(
          reason: exit.reason,
          reasonCode: exit.reasonCode,
          timestampUnixMs: Int64(exit.timestamp),
          importance: exit.importance,
          status: exit.status,
          pssKb: Int64(exit.pssKb),
          rssKb: Int64(exit.rssKb),
          description: exit.description,
        ),
      ),
      vpnDataPlane: value.vpnDataPlane == null
          ? null
          : reads.AndroidVpnDataPlaneDiagnostics(
              resourceRevision: _int64(value.vpnDataPlane!.resourceRevision),
              tunOpen: value.vpnDataPlane!.tunOpen,
              networkMonitorRunning: value.vpnDataPlane!.networkMonitorRunning,
              networkReady: value.vpnDataPlane!.networkReady,
              establishedVpnUnderlayApplied:
                  value.vpnDataPlane!.establishedVpnUnderlayApplied,
              systemDnsPublished: value.vpnDataPlane!.systemDnsPublished,
              lastAcceptedNetworkRevision:
                  _int64(value.vpnDataPlane!.lastAcceptedNetworkRevision),
              publishedSystemDnsServers:
                  value.vpnDataPlane!.publishedSystemDnsServers,
              socketProtectorAttached:
                  value.vpnDataPlane!.socketProtectorAttached,
              socketProtectorGeneration:
                  _int64(value.vpnDataPlane!.socketProtectorGeneration),
              protectAttemptCount:
                  _int64(value.vpnDataPlane!.protectAttemptCount),
              protectSuccessCount:
                  _int64(value.vpnDataPlane!.protectSuccessCount),
              protectFailureCount:
                  _int64(value.vpnDataPlane!.protectFailureCount),
              protectWithoutOwnerCount:
                  _int64(value.vpnDataPlane!.protectWithoutOwnerCount),
              owningAppRoutedInsideVpn:
                  value.vpnDataPlane!.owningAppRoutedInsideVpn,
              serviceBinding: value.vpnDataPlane!.serviceBinding == null
                  ? null
                  : reads.AndroidVpnServiceDiagnosticsBinding(
                      servicePresent:
                          value.vpnDataPlane!.serviceBinding!.servicePresent,
                      serviceGeneration: _int64(
                        value.vpnDataPlane!.serviceBinding!.serviceGeneration,
                      ),
                      tunnelSession:
                          value.vpnDataPlane!.serviceBinding!.tunnelSession ==
                                  null
                              ? null
                              : _tunnelCursorProto(
                                  value.vpnDataPlane!.serviceBinding!
                                      .tunnelSession!,
                                ),
                      resourceRevision: _int64(
                        value.vpnDataPlane!.serviceBinding!.resourceRevision,
                      ),
                      resourceRouteAtomic: value
                          .vpnDataPlane!.serviceBinding!.resourceRouteAtomic,
                      capturedUnixMs: _int64(
                        value.vpnDataPlane!.serviceBinding!.capturedAt,
                      ),
                    ),
            ),
    );

reads.AndroidMainLooperDiagnostics _androidMainLooperProto(
  AndroidMainLooperDiagnosticsView value,
) =>
    reads.AndroidMainLooperDiagnostics(
      sessionStartedUnixMs: _int64(value.sessionStartedAt),
      lastPingUnixMs: _int64(value.lastPingAt),
      lastAckUnixMs: _int64(value.lastAckAt),
      pending: value.pending,
      pendingLagMs: _int64(value.pendingLagMs),
      lastLagMs: _int64(value.lastLagMs),
      maxLagMs: _int64(value.maxLagMs),
      stallCount: _int64(value.stallCount),
      lastStallUnixMs: _int64(value.lastStallAt),
      lastStallLagMs: _int64(value.lastStallLagMs),
      lastStallStack: value.lastStallStack,
    );

Int64? _int64(int? value) => value == null ? null : Int64(value);

reads.UiLifecycleState _uiLifecycleProto(UiLifecycleStateView value) =>
    switch (value) {
      UiLifecycleStateView.resumed =>
        reads.UiLifecycleState.UI_LIFECYCLE_STATE_RESUMED,
      UiLifecycleStateView.inactive =>
        reads.UiLifecycleState.UI_LIFECYCLE_STATE_INACTIVE,
      UiLifecycleStateView.paused =>
        reads.UiLifecycleState.UI_LIFECYCLE_STATE_PAUSED,
      UiLifecycleStateView.detached =>
        reads.UiLifecycleState.UI_LIFECYCLE_STATE_DETACHED,
      UiLifecycleStateView.hidden =>
        reads.UiLifecycleState.UI_LIFECYCLE_STATE_HIDDEN,
    };

reads.UiPointerEventKind _uiPointerKindProto(UiPointerEventKindView value) =>
    switch (value) {
      UiPointerEventKindView.down =>
        reads.UiPointerEventKind.UI_POINTER_EVENT_KIND_DOWN,
      UiPointerEventKindView.up =>
        reads.UiPointerEventKind.UI_POINTER_EVENT_KIND_UP,
      UiPointerEventKindView.cancel =>
        reads.UiPointerEventKind.UI_POINTER_EVENT_KIND_CANCEL,
    };

UiLifecycleStateView _uiLifecycleView(String value) => switch (value) {
      'resumed' => UiLifecycleStateView.resumed,
      'inactive' => UiLifecycleStateView.inactive,
      'paused' => UiLifecycleStateView.paused,
      'detached' => UiLifecycleStateView.detached,
      'hidden' => UiLifecycleStateView.hidden,
      _ => throw const FormatException('mock UI lifecycle is unknown'),
    };

TunnelLifecycleStateView _tunnelLifecycleView(String value) => switch (value) {
      'stopped' => TunnelLifecycleStateView.stopped,
      'awaiting_authorization' =>
        TunnelLifecycleStateView.awaitingAuthorization,
      'starting' => TunnelLifecycleStateView.starting,
      'running' => TunnelLifecycleStateView.running,
      'stopping' => TunnelLifecycleStateView.stopping,
      'failed' => TunnelLifecycleStateView.failed,
      _ => throw const FormatException('mock tunnel lifecycle is unknown'),
    };

UiPointerEventKindView? _uiPointerKindView(String value) => switch (value) {
      '' => null,
      'down' => UiPointerEventKindView.down,
      'up' => UiPointerEventKindView.up,
      'cancel' => UiPointerEventKindView.cancel,
      _ => throw const FormatException('mock pointer event kind is unknown'),
    };

reads.UiTelemetryTerminalKind _uiTelemetryTerminalProto(
  UiTelemetryTerminalKindView value,
) =>
    switch (value) {
      UiTelemetryTerminalKindView.succeeded =>
        reads.UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_SUCCEEDED,
      UiTelemetryTerminalKindView.actionFailed =>
        reads.UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_ACTION_FAILED,
      UiTelemetryTerminalKindView.startDeadlineExceeded => reads
          .UiTelemetryTerminalKind
          .UI_TELEMETRY_TERMINAL_KIND_START_DEADLINE_EXCEEDED,
      UiTelemetryTerminalKindView.runningDeadlineExceededOutcomeUnknown => reads
          .UiTelemetryTerminalKind
          .UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_EXCEEDED_OUTCOME_UNKNOWN,
      UiTelemetryTerminalKindView.runningDeadlineUnavailableBeforeAction => reads
          .UiTelemetryTerminalKind
          .UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_UNAVAILABLE_BEFORE_ACTION,
      UiTelemetryTerminalKindView.rejectedCapacity => reads
          .UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_REJECTED_CAPACITY,
      UiTelemetryTerminalKindView.rejectedDeadlineLane => reads
          .UiTelemetryTerminalKind
          .UI_TELEMETRY_TERMINAL_KIND_REJECTED_DEADLINE_LANE,
      UiTelemetryTerminalKindView.rejectedExecutionLane => reads
          .UiTelemetryTerminalKind
          .UI_TELEMETRY_TERMINAL_KIND_REJECTED_EXECUTION_LANE,
      UiTelemetryTerminalKindView.rejectedSynchronousExecution => reads
          .UiTelemetryTerminalKind
          .UI_TELEMETRY_TERMINAL_KIND_REJECTED_SYNCHRONOUS_EXECUTION,
      UiTelemetryTerminalKindView.rejectedOwnerPoisoned => reads
          .UiTelemetryTerminalKind
          .UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_POISONED,
      UiTelemetryTerminalKindView.rejectedOwnerClosed => reads
          .UiTelemetryTerminalKind
          .UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_CLOSED,
      UiTelemetryTerminalKindView.closedBeforeStart => reads
          .UiTelemetryTerminalKind
          .UI_TELEMETRY_TERMINAL_KIND_CLOSED_BEFORE_START,
      UiTelemetryTerminalKindView.closedOutcomeUnknown => reads
          .UiTelemetryTerminalKind
          .UI_TELEMETRY_TERMINAL_KIND_CLOSED_OUTCOME_UNKNOWN,
    };

reads.TunnelSessionExpectation _tunnelSessionIdentityProto(
  TunnelSessionIdentityView value,
) =>
    switch (value) {
      AbsentTunnelSessionIdentityView() =>
        reads.TunnelSessionExpectation(absent: true),
      ActiveTunnelSessionIdentityView(:final cursor) =>
        reads.TunnelSessionExpectation(session: _tunnelCursorProto(cursor)),
      CorruptTunnelSessionIdentityView(:final snapshot) =>
        reads.TunnelSessionExpectation(
          corrupt: _corruptSnapshotProto(snapshot),
        ),
    };

reads.TunnelArtifactApplySnapshot _artifactApplyProto(
  TunnelArtifactApplyView value,
) =>
    reads.TunnelArtifactApplySnapshot(
      state: switch (value.state) {
        TunnelArtifactApplyStateView.notRequired => reads
            .TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED,
        TunnelArtifactApplyStateView.pending =>
          reads.TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING,
        TunnelArtifactApplyStateView.applied =>
          reads.TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED,
        TunnelArtifactApplyStateView.failed =>
          reads.TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_FAILED,
      },
      targetCoreStateVersion: value.targetCoreStateVersion == null
          ? null
          : _stateVersionProto(value.targetCoreStateVersion!),
      appliedCoreStateVersion: value.appliedCoreStateVersion == null
          ? null
          : _stateVersionProto(value.appliedCoreStateVersion!),
      desiredArtifact: value.desiredArtifact == null
          ? null
          : _artifactIdentityProto(value.desiredArtifact!),
      appliedArtifact: value.appliedArtifact == null
          ? null
          : _artifactIdentityProto(value.appliedArtifact!),
      failure: value.failure == null
          ? null
          : _structuredTunnelFailureProto(value.failure!),
      recoveryRequired: value.recoveryRequired,
    );

common.StateVersion _stateVersionProto(CoreStateVersionView value) =>
    common.StateVersion(
      lineage: value.lineage,
      generation: Int64(value.generation),
    );

common.StructuredError _structuredTunnelFailureProto(
  TunnelFailureView value,
) {
  final code = value.code;
  final origin = value.origin;
  if (code == null || origin == null) {
    throw const FormatException(
      'local tunnel failures cannot be serialized as Host authority',
    );
  }
  return common.StructuredError(
    code:
        common.ErrorCode.valueOf(code) ?? common.ErrorCode.ERROR_CODE_INTERNAL,
    origin: common.ErrorOrigin.valueOf(origin) ??
        common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
    message: value.message,
    retryable: value.retryable,
    fieldViolations: value.fieldViolations.entries.map(
      (entry) => common.FieldViolation(
        field_1: entry.key,
        description: entry.value,
      ),
    ),
    metadata: value.metadata.entries,
  );
}

reads.TunnelRuntimeSnapshot _tunnelRuntimeProto(TunnelRuntimeView value) =>
    reads.TunnelRuntimeSnapshot(
      hostRuntimeActive: value.hostRuntimeActive,
      ingressActive: value.ingressActive,
      controlEndpointActive: value.controlEndpointActive,
      nativeOwnerConfirmed: value.nativeOwnerConfirmed,
      controlEndpoint: value.controlEndpoint == null
          ? null
          : reads.TunnelControlEndpoint(
              host: value.controlEndpoint!.host,
              port: value.controlEndpoint!.port,
            ),
      monitor:
          value.monitor == null ? null : _runtimeMonitorProto(value.monitor!),
      events: value.events.map(
        (event) => reads.TunnelRuntimeEvent(
          kind: _runtimeEventKindProto(event.kind),
          observedUnixMs: Int64(event.observedAt),
          lifecycleState: event.lifecycleState == null
              ? null
              : _tunnelLifecycleStateProto(event.lifecycleState!),
          detail: event.detail,
        ),
      ),
      observedUnixMs:
          value.observedAt == null ? null : Int64(value.observedAt!),
      activeSinceUnixMs:
          value.activeSince == null ? null : Int64(value.activeSince!),
      activeElapsedMs:
          value.activeElapsedMs == null ? null : Int64(value.activeElapsedMs!),
      transition: reads.TunnelTransitionSnapshot(
        phase: _transitionPhaseProto(value.transition.phase),
        startedUnixMs: value.transition.startedAt == null
            ? null
            : Int64(value.transition.startedAt!),
        elapsedMs: value.transition.elapsedMs == null
            ? null
            : Int64(value.transition.elapsedMs!),
        timeoutMs: value.transition.timeoutMs == null
            ? null
            : Int64(value.transition.timeoutMs!),
      ),
    );

reads.RuntimeMonitorStatus _runtimeMonitorProto(
  RuntimeMonitorStatusView value,
) =>
    reads.RuntimeMonitorStatus(
      connectionState: switch (value.connectionState) {
        RuntimeMonitorConnectionStateView.fresh => reads
            .RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_NEW,
        RuntimeMonitorConnectionStateView.starting => reads
            .RuntimeMonitorConnectionState
            .RUNTIME_MONITOR_CONNECTION_STATE_STARTING,
        RuntimeMonitorConnectionStateView.connected => reads
            .RuntimeMonitorConnectionState
            .RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED,
        RuntimeMonitorConnectionStateView.failed => reads
            .RuntimeMonitorConnectionState
            .RUNTIME_MONITOR_CONNECTION_STATE_FAILED,
        RuntimeMonitorConnectionStateView.stopped => reads
            .RuntimeMonitorConnectionState
            .RUNTIME_MONITOR_CONNECTION_STATE_STOPPED,
      },
      eventCount: Int64(value.eventCount),
      observationReports: Int64(value.observationReports),
      observationsReported: Int64(value.observationsReported),
      metricReports: Int64(value.metricReports),
      metricSamplesReported: Int64(value.metricSamplesReported),
      successfulMetricSamplesSkipped:
          Int64(value.successfulMetricSamplesSkipped),
      skippedEventCount: Int64(value.skippedEventCount),
      probeQueued: Int64(value.probeQueued),
      probeRun: Int64(value.probeRun),
      reportFailures: Int64(value.reportFailures),
      lastError: value.lastError,
      pendingEventBatches: Int64(value.pendingEventBatches),
      droppedEventBatches: Int64(value.droppedEventBatches),
      sessionNodeTraffic: value.sessionNodeTraffic == null
          ? null
          : reads.RuntimeSessionNodeTraffic(nodes: [
              for (final entry in value.sessionNodeTraffic!.entries)
                MapEntry(
                    entry.key,
                    reads.RuntimeNodeTraffic(
                      uploadBytes: Int64(entry.value.upload),
                      downloadBytes: Int64(entry.value.download),
                    )),
            ]),
    );

reads.TunnelLifecycleState _tunnelLifecycleStateProto(
  TunnelLifecycleStateView value,
) =>
    switch (value) {
      TunnelLifecycleStateView.stopped =>
        reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
      TunnelLifecycleStateView.awaitingAuthorization => reads
          .TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION,
      TunnelLifecycleStateView.starting =>
        reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STARTING,
      TunnelLifecycleStateView.running =>
        reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
      TunnelLifecycleStateView.stopping =>
        reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING,
      TunnelLifecycleStateView.failed =>
        reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED,
    };

reads.TunnelTransitionPhase _transitionPhaseProto(
  TunnelTransitionPhaseView value,
) =>
    switch (value) {
      TunnelTransitionPhaseView.idle =>
        reads.TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_IDLE,
      TunnelTransitionPhaseView.requestingHostRuntime => reads
          .TunnelTransitionPhase
          .TUNNEL_TRANSITION_PHASE_REQUESTING_HOST_RUNTIME,
      TunnelTransitionPhaseView.awaitingAuthorization => reads
          .TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_AWAITING_AUTHORIZATION,
      TunnelTransitionPhaseView.startingRuntime =>
        reads.TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_STARTING_RUNTIME,
      TunnelTransitionPhaseView.stoppingRuntime =>
        reads.TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_STOPPING_RUNTIME,
      TunnelTransitionPhaseView.recovering =>
        reads.TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_RECOVERING,
    };

reads.TunnelRuntimeEventKind _runtimeEventKindProto(
  TunnelRuntimeEventKindView value,
) =>
    switch (value) {
      TunnelRuntimeEventKindView.lifecycleChanged => reads
          .TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_LIFECYCLE_CHANGED,
      TunnelRuntimeEventKindView.startRequested =>
        reads.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_START_REQUESTED,
      TunnelRuntimeEventKindView.startDelivered =>
        reads.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_START_DELIVERED,
      TunnelRuntimeEventKindView.authorizationRequested => reads
          .TunnelRuntimeEventKind
          .TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_REQUESTED,
      TunnelRuntimeEventKindView.authorizationDenied => reads
          .TunnelRuntimeEventKind
          .TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_DENIED,
      TunnelRuntimeEventKindView.startTimedOut =>
        reads.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_START_TIMED_OUT,
      TunnelRuntimeEventKindView.stopRequested =>
        reads.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_STOP_REQUESTED,
      TunnelRuntimeEventKindView.stopped =>
        reads.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_STOPPED,
      TunnelRuntimeEventKindView.runtimeFailed =>
        reads.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_RUNTIME_FAILED,
      TunnelRuntimeEventKindView.monitorFailed =>
        reads.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_MONITOR_FAILED,
      TunnelRuntimeEventKindView.recoveryRequired => reads
          .TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_RECOVERY_REQUIRED,
    };

reads.UiTelemetryReceipt _uiTelemetryProto(UiTelemetryReceiptView value) =>
    reads.UiTelemetryReceipt(
      sessionId: value.sessionId,
      acceptedSequence: Int64(value.acceptedSequence),
      disposition: switch (value.disposition) {
        UiTelemetryDispositionView.accepted =>
          reads.UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_ACCEPTED,
        UiTelemetryDispositionView.persisted =>
          reads.UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_PERSISTED,
        UiTelemetryDispositionView.coalesced =>
          reads.UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_COALESCED,
        UiTelemetryDispositionView.ended =>
          reads.UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_ENDED,
        UiTelemetryDispositionView.alreadyEnded =>
          reads.UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_ALREADY_ENDED,
      },
      durableSequence:
          value.durableSequence == null ? null : Int64(value.durableSequence!),
      endedSequence:
          value.endedSequence == null ? null : Int64(value.endedSequence!),
      acceptedUnixMs: Int64(value.acceptedUnixMs),
    );

String _uiLifecycleName(reads.UiLifecycleState value) => switch (value) {
      reads.UiLifecycleState.UI_LIFECYCLE_STATE_RESUMED => 'resumed',
      reads.UiLifecycleState.UI_LIFECYCLE_STATE_INACTIVE => 'inactive',
      reads.UiLifecycleState.UI_LIFECYCLE_STATE_PAUSED => 'paused',
      reads.UiLifecycleState.UI_LIFECYCLE_STATE_DETACHED => 'detached',
      reads.UiLifecycleState.UI_LIFECYCLE_STATE_HIDDEN => 'hidden',
      _ => 'unknown',
    };

String _pointerKindName(reads.UiPointerEventKind value) => switch (value) {
      reads.UiPointerEventKind.UI_POINTER_EVENT_KIND_DOWN => 'down',
      reads.UiPointerEventKind.UI_POINTER_EVENT_KIND_UP => 'up',
      reads.UiPointerEventKind.UI_POINTER_EVENT_KIND_CANCEL => 'cancel',
      _ => '',
    };

String _tunnelStateName(reads.TunnelLifecycleState value) => switch (value) {
      reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED => 'stopped',
      reads.TunnelLifecycleState
            .TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION =>
        'waiting_permission',
      reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STARTING => 'starting',
      reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING => 'running',
      reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING => 'stopping',
      reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED => 'error',
      _ => 'unknown',
    };

final class _MockProfileContentStage {
  _MockProfileContentStage(this.lease);

  final ProfileContentLeaseView lease;
  final List<int> bytes = [];
  reads.PutProfileContentState state =
      reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING;
}

/// Stateful fixture service behind the in-process binary control.v1 host.
class _MockControlV1Service extends NetPilotControlV1ClientPortStub {
  _MockControlV1Service({
    MockControlBeforeStartTunnel? beforeStartTunnel,
  }) : _beforeStartTunnel = beforeStartTunnel;

  static const String _runtimeLineage = 's1:11111111111111111111111111111111';
  static const Set<common.Operation> _publicHostCommandOperations = {
    common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
    common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
    common.Operation.OPERATION_START_TUNNEL,
    common.Operation.OPERATION_STOP_TUNNEL,
    common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
  };
  static const Set<common.MutationState> _nonterminalCommandStates = {
    common.MutationState.MUTATION_STATE_RESERVED,
    common.MutationState.MUTATION_STATE_RUNNING,
    common.MutationState.MUTATION_STATE_UNKNOWN,
  };

  final MockControlBeforeStartTunnel? _beforeStartTunnel;

  final Map<String, Map<String, dynamic>> _pendingRuntimeSnapshots = {};
  final Map<String, List<Map<String, dynamic>>> _runtimeRuleOverlays = {};
  final Map<String, SelectorGroupOverridesView> _selectorOverrides = {};
  final Map<String, HostCommandReceiptView> _hostCommands = {};
  final Map<String, HostCommandTerminalErrorView> _hostCommandFailures = {};
  final Map<String, _MockProfileContentStage> _profileContentStages = {};
  final Map<String, int> _uiTelemetryHighWater = {};
  final Set<String> _endedUiTelemetrySessions = {};
  int _runtimeGeneration = 1;
  int _preferencesGeneration = 0;
  int _hostNonce = 0;
  int _hostCommandRevision = 0;
  int _profileContentNonce = 0;
  UiPreferencesView _preferences = const UiPreferencesView(
    language: 'zh',
    smartRouting: true,
    generation: 0,
  );
  TunnelSessionCursorView? _tunnelSession;
  bool _beforeStartTunnelInvoked = false;

  @override
  Future<UiTelemetryReceiptView> reportHeartbeat({
    required int clientTimeMs,
    required String sessionId,
    required int sequence,
    required int tabIndex,
    required bool busy,
    required String busyPhase,
    required bool runtimeRefreshInProgress,
    required bool startupSelfTestInProgress,
    required bool exportDiagnosticsInProgress,
    required String lifecycle,
    required String tunnelStatus,
    required int eventLoopLagMs,
    required int maxEventLoopLagMs,
    required int skippedCount,
    required int frameCount,
    required int frameSlowCount,
    required int frameFrozenCount,
    required int frameMaxBuildMs,
    required int frameMaxRasterMs,
    required int frameMaxTotalMs,
    required int frameLastSlowAt,
    required int inputPointerDownCount,
    required int inputPointerUpCount,
    required int inputPointerCancelCount,
    required int inputLastPointerDownAt,
    required int inputLastPointerUpAt,
    required int inputLastPointerCancelAt,
    required int inputLastPointerAt,
    required String inputLastPointerKind,
    required String reason,
  }) async {
    final highWater = _uiTelemetryHighWater[sessionId] ?? 0;
    if (sessionId.isEmpty ||
        clientTimeMs <= 0 ||
        sequence <= highWater ||
        _endedUiTelemetrySessions.contains(sessionId)) {
      throw const NetPilotControlV1Exception(
        'mock rejected an invalid UI telemetry heartbeat',
      );
    }
    _uiTelemetryHighWater[sessionId] = sequence;
    MockBridge.recordUiHeartbeat(
      clientTimeMs: clientTimeMs,
      sessionId: sessionId,
      sequence: sequence,
      tabIndex: tabIndex,
      busy: busy,
      busyPhase: busyPhase,
      runtimeRefreshInProgress: runtimeRefreshInProgress,
      startupSelfTestInProgress: startupSelfTestInProgress,
      exportDiagnosticsInProgress: exportDiagnosticsInProgress,
      lifecycle: _uiLifecycleView(lifecycle),
      tunnelState: _tunnelLifecycleView(tunnelStatus),
      eventLoopLagMs: eventLoopLagMs,
      maxEventLoopLagMs: maxEventLoopLagMs,
      frameCount: frameCount,
      frameSlowCount: frameSlowCount,
      frameFrozenCount: frameFrozenCount,
      frameMaxBuildMs: frameMaxBuildMs,
      frameMaxRasterMs: frameMaxRasterMs,
      frameMaxTotalMs: frameMaxTotalMs,
      frameLastSlowAt: frameLastSlowAt,
      inputPointerDownCount: inputPointerDownCount,
      inputPointerUpCount: inputPointerUpCount,
      inputPointerCancelCount: inputPointerCancelCount,
      inputLastPointerDownAt: inputLastPointerDownAt,
      inputLastPointerUpAt: inputLastPointerUpAt,
      inputLastPointerCancelAt: inputLastPointerCancelAt,
      inputLastPointerAt: inputLastPointerAt,
      inputLastPointerKind: _uiPointerKindView(inputLastPointerKind),
    );
    return UiTelemetryReceiptView(
      sessionId: sessionId,
      acceptedSequence: sequence,
      disposition: UiTelemetryDispositionView.persisted,
      durableSequence: sequence,
      acceptedUnixMs: clientTimeMs,
    );
  }

  @override
  Future<UiTelemetryReceiptView> reportSessionEnd({
    required int clientTimeMs,
    required String sessionId,
    required int sequence,
    required String lifecycle,
    required String tunnelStatus,
    required String reason,
  }) async {
    final highWater = _uiTelemetryHighWater[sessionId] ?? 0;
    if (sessionId.isEmpty || clientTimeMs <= 0 || sequence <= 0) {
      throw const NetPilotControlV1Exception(
        'mock rejected an invalid UI telemetry session end',
      );
    }
    if (_endedUiTelemetrySessions.contains(sessionId)) {
      return UiTelemetryReceiptView(
        sessionId: sessionId,
        acceptedSequence: highWater,
        disposition: UiTelemetryDispositionView.alreadyEnded,
        durableSequence: highWater,
        endedSequence: highWater,
        acceptedUnixMs: clientTimeMs,
      );
    }
    if (sequence <= highWater) {
      throw const NetPilotControlV1Exception(
        'mock rejected an invalid UI telemetry session end',
      );
    }
    _uiTelemetryHighWater[sessionId] = sequence;
    _endedUiTelemetrySessions.add(sessionId);
    MockBridge.recordUiSessionEnd(
      clientTimeMs: clientTimeMs,
      sessionId: sessionId,
      sequence: sequence,
      lifecycle: _uiLifecycleView(lifecycle),
      tunnelState: _tunnelLifecycleView(tunnelStatus),
      reason: reason,
    );
    return UiTelemetryReceiptView(
      sessionId: sessionId,
      acceptedSequence: sequence,
      disposition: UiTelemetryDispositionView.ended,
      durableSequence: sequence,
      endedSequence: sequence,
      acceptedUnixMs: clientTimeMs,
    );
  }

  reads.PutProfileContentResponse executePutProfileContent(
    reads.PutProfileContentRequest request,
  ) {
    late final ProfileContentLeaseView lease;
    late final bool replayed;
    switch (request.whichAction()) {
      case reads.PutProfileContentRequest_Action.begin:
        lease = _profileContentLeaseView(request.begin.lease);
        final existing = _profileContentStages[lease.opaqueToken];
        if (existing == null) {
          _profileContentStages[lease.opaqueToken] =
              _MockProfileContentStage(lease);
          replayed = false;
        } else {
          _requireSameProfileContentLease(existing.lease, lease);
          replayed = true;
        }
        break;
      case reads.PutProfileContentRequest_Action.append:
        final append = request.append;
        lease = _profileContentLeaseView(append.lease);
        final stage = _requireProfileContentStage(lease);
        if (stage.state !=
            reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING) {
          throw const NetPilotControlV1Exception(
            'mock profile content stage is not uploadable',
          );
        }
        final offset = append.offsetBytes.toInt();
        final chunk = append.chunk;
        if (chunk.isEmpty ||
            chunk.length > 48 * 1024 ||
            append.chunkSha256 != 'sha256:${sha256.convert(chunk)}' ||
            offset < 0 ||
            offset + chunk.length > lease.descriptor.contentSizeBytes) {
          throw const NetPilotControlV1Exception(
            'mock profile content append is invalid',
          );
        }
        if (offset < stage.bytes.length) {
          final end = offset + chunk.length;
          if (end > stage.bytes.length ||
              !_sameBytes(stage.bytes.sublist(offset, end), chunk)) {
            throw const NetPilotControlV1Exception(
              'mock profile content append conflicts with staged bytes',
            );
          }
          replayed = true;
        } else {
          if (offset != stage.bytes.length) {
            throw const NetPilotControlV1Exception(
              'mock profile content append offset is not contiguous',
            );
          }
          stage.bytes.addAll(chunk);
          replayed = false;
        }
        break;
      case reads.PutProfileContentRequest_Action.query:
        lease = _profileContentLeaseView(request.query.lease);
        _requireProfileContentStage(lease);
        replayed = true;
        break;
      case reads.PutProfileContentRequest_Action.finalize:
        lease = _profileContentLeaseView(request.finalize.lease);
        final stage = _requireProfileContentStage(lease);
        if (stage.bytes.length != lease.descriptor.contentSizeBytes ||
            lease.descriptor.contentSha256 !=
                'sha256:${sha256.convert(stage.bytes)}') {
          throw const NetPilotControlV1Exception(
            'mock profile content stage cannot be finalized',
          );
        }
        replayed = stage.state ==
            reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE;
        stage.state =
            reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE;
        break;
      case reads.PutProfileContentRequest_Action.release:
        lease = _profileContentLeaseView(request.release.lease);
        final existing = _profileContentStages[lease.opaqueToken];
        if (existing == null) {
          final released = _MockProfileContentStage(lease)
            ..state =
                reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED;
          _profileContentStages[lease.opaqueToken] = released;
          replayed = true;
        } else {
          _requireSameProfileContentLease(existing.lease, lease);
          replayed = existing.state ==
              reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED;
          existing.state =
              reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED;
        }
        break;
      case reads.PutProfileContentRequest_Action.notSet:
        throw const NetPilotControlV1Exception(
          'mock profile content action is missing',
        );
    }
    final stage = _requireProfileContentStage(lease);
    return reads.PutProfileContentResponse(
      lease: _profileContentLeaseProto(lease),
      state: stage.state,
      bytesReceived: Int64(stage.bytes.length),
      replayed: replayed,
    );
  }

  @override
  Future<ProfileContentLeaseView> putProfileContent(String content) async {
    return _stageCompletedProfileContent(content);
  }

  @override
  Future<void> releaseProfileContent(
    ProfileContentLeaseView contentLease,
  ) async {
    executePutProfileContent(
      reads.PutProfileContentRequest(
        release: reads.ReleasePutProfileContentRequest(
          lease: _profileContentLeaseProto(contentLease),
        ),
      ),
    );
  }

  @override
  Future<ProfileView> importProfile(
    String content, {
    required String sourceName,
  }) async {
    return ProfileView.fromJson(
      _invoke(common.Operation.OPERATION_IMPORT_PROFILE,
          {'source_name': sourceName, 'content': content}),
    );
  }

  @override
  Future<ProfileView> importStagedProfile(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
  }) {
    return importProfile(
      _resolveProfileContent(contentLease),
      sourceName: sourceName,
    );
  }

  @override
  Future<ProfileMutationCommit> saveProfile(
    String content, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    if (profileId != null) {
      if (expectedProfileContentSha256 == null) {
        throw const NetPilotControlV1Exception(
          'mock profile update omitted its old content hash',
        );
      }
      await getProfileContent(
        profileId,
        expectedContentSha256: expectedProfileContentSha256,
      );
    } else if (expectedProfileContentSha256 != null) {
      throw const NetPilotControlV1Exception(
        'mock profile create carried an old content hash',
      );
    }
    final saved = ProfileView.fromJson(
      _invoke(
        common.Operation.OPERATION_SAVE_PROFILE,
        {
          'source_name': sourceName,
          'content': content,
          if (profileId != null) 'profile_id': profileId,
          if (expectedProfileContentSha256 != null)
            'expected_profile_content_sha256': expectedProfileContentSha256,
        },
      ),
    );
    return _profileCommit(
      saved.id,
      common.Operation.OPERATION_SAVE_PROFILE,
      resumeHandle,
    );
  }

  @override
  Future<ProfileMutationCommit> saveStagedProfile(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  }) {
    return saveProfile(
      _resolveProfileContent(contentLease),
      sourceName: sourceName,
      profileId: profileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
      resumeHandle: resumeHandle,
    );
  }

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    final decoded = ProfileListView.fromJson(
      _invoke(common.Operation.OPERATION_LIST_PROFILES),
    );
    final listed = ProfileListView(
      activeProfileId: decoded.activeProfileId,
      profiles: decoded.profiles,
      stateVersion: CoreStateVersionView(
        lineage: _runtimeLineage,
        generation: _runtimeGeneration,
      ),
    );
    if (minimumStateVersion != null &&
        !listed.stateVersion.covers(minimumStateVersion)) {
      throw const NetPilotControlV1Exception(
        'mock profile catalog does not cover the minimum state version',
        code: common.ErrorCode.ERROR_CODE_CONFLICT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
        retryable: true,
      );
    }
    return listed;
  }

  @override
  Future<ProfileContentView> getProfileContent(
    String profileId, {
    required String expectedContentSha256,
  }) async {
    final decoded = ProfileContentView.fromJson(
      _invoke(
        common.Operation.OPERATION_GET_PROFILE_CONTENT,
        {
          'profile_id': profileId,
          'expected_content_sha256': expectedContentSha256,
        },
      ),
    );
    return ProfileContentView(
      profileId: decoded.profileId,
      contentSha256: decoded.contentSha256,
      contentSizeBytes: decoded.contentSizeBytes,
      content: decoded.content,
      stateVersion: CoreStateVersionView(
        lineage: _runtimeLineage,
        generation: _runtimeGeneration,
      ),
    );
  }

  @override
  Future<ProfileDetailView> getProfileDetail(
    String profileId, {
    required String expectedContentSha256,
    CoreStateVersionView? minimumStateVersion,
  }) async {
    final decoded = ProfileDetailView.fromJson(
      _invoke(
        common.Operation.OPERATION_GET_PROFILE_DETAIL,
        {
          'profile_id': profileId,
          'expected_content_sha256': expectedContentSha256,
        },
      ),
    );
    final detail = ProfileDetailView(
      profile: decoded.profile,
      updatedAt: decoded.updatedAt,
      stateVersion: CoreStateVersionView(
        lineage: _runtimeLineage,
        generation: _runtimeGeneration,
      ),
    );
    if (detail.profile.id != profileId ||
        detail.profile.contentSha256 != expectedContentSha256 ||
        minimumStateVersion != null &&
            !detail.stateVersion.covers(minimumStateVersion)) {
      throw const NetPilotControlV1Exception(
        'mock profile detail does not match its request fences',
      );
    }
    return detail;
  }

  @override
  Future<ProfileMutationCommit> activateProfile(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _invoke(
        common.Operation.OPERATION_ACTIVATE_PROFILE, {'profile_id': profileId});
    return _profileCommit(
      profileId,
      common.Operation.OPERATION_ACTIVATE_PROFILE,
      resumeHandle,
    );
  }

  @override
  Future<ProfileMutationCommit> renameProfile(
    ProfileCatalogMutationOwnerView owner,
    String sourceName, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await _requireProfileCatalogMutationOwner(owner);
    final profileId = owner.summary.id;
    _invoke(
      common.Operation.OPERATION_RENAME_PROFILE,
      {'profile_id': profileId, 'source_name': sourceName},
    );
    return _profileCommit(
      profileId,
      common.Operation.OPERATION_RENAME_PROFILE,
      resumeHandle,
    );
  }

  @override
  Future<ProfileMutationCommit> deleteProfile(
    ProfileCatalogMutationOwnerView owner, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await _requireProfileCatalogMutationOwner(owner);
    final profileId = owner.summary.id;
    _invoke(
        common.Operation.OPERATION_DELETE_PROFILE, {'profile_id': profileId});
    return _profileCommit(
      profileId,
      common.Operation.OPERATION_DELETE_PROFILE,
      resumeHandle,
    );
  }

  Future<void> _requireProfileCatalogMutationOwner(
    ProfileCatalogMutationOwnerView owner,
  ) async {
    final catalog = await listProfiles();
    final summaries = catalog.profiles
        .where((summary) => summary.id == owner.summary.id)
        .toList(growable: false);
    final matches = catalog.stateVersion == owner.catalogStateVersion &&
        catalog.activeProfileId == owner.catalogActiveProfileId &&
        summaries.length == 1 &&
        summaries.single == owner.summary;
    if (!matches) {
      throw const NetPilotControlV1Exception(
        'profile catalog changed after the mutation was reviewed',
        code: common.ErrorCode.ERROR_CODE_CONFLICT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
      );
    }
  }

  @override
  Future<NetPilotMutationRecoveryPage> listRecoverableMutations({
    String pageToken = '',
  }) async {
    return NetPilotMutationRecoveryPage(
      mutations: [],
      nextPageToken: '',
      dedupeFloorUnixMs: 1,
      snapshotVersion: CoreStateVersionView(
        lineage: _runtimeLineage,
        generation: 1,
      ),
      snapshotUnixMs: 1,
    );
  }

  @override
  Future<UiPreferencesView> loadUiPreferences() async {
    final data = _invoke(common.Operation.OPERATION_LOAD_UI_PREFERENCES);
    final language = data['language'] as String? ?? 'zh';
    final smartRouting = data['smart_routing'] as bool? ?? true;
    final quickSettingsHintAcknowledged =
        data['quick_settings_hint_acknowledged'] as bool? ??
            _preferences.quickSettingsHintAcknowledged;
    final startupSelfTestDisabled =
        data['startup_self_test_disabled'] as bool? ?? false;
    final introduction = data['profile_introduction_sha256'] as String? ?? '';
    if (language != _preferences.language ||
        smartRouting != _preferences.smartRouting ||
        quickSettingsHintAcknowledged !=
            _preferences.quickSettingsHintAcknowledged ||
        startupSelfTestDisabled != _preferences.startupSelfTestDisabled ||
        introduction != _preferences.profileIntroductionSha256) {
      _preferencesGeneration += 1;
      MockBridge.advanceHostState();
      _preferences = UiPreferencesView(
        language: language,
        smartRouting: smartRouting,
        generation: _preferencesGeneration,
        quickSettingsHintAcknowledged: quickSettingsHintAcknowledged,
        profileIntroductionSha256: introduction,
        startupSelfTestDisabled: startupSelfTestDisabled,
      );
    }
    return _preferences;
  }

  @override
  Future<UpdateUiPreferencesCommit> updateUiPreferences({
    required String languageTag,
    required int expectedGeneration,
    required HostStateVersionView expectedHostStateVersion,
    bool? quickSettingsHintAcknowledged,
    bool? startupSelfTestDisabled,
    String? profileIntroductionSha256,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _requirePreferenceFence(expectedGeneration, expectedHostStateVersion);
    _invoke(common.Operation.OPERATION_UPDATE_UI_PREFERENCES, {
      'language': languageTag,
      if (quickSettingsHintAcknowledged != null)
        'quick_settings_hint_acknowledged': quickSettingsHintAcknowledged,
      if (startupSelfTestDisabled != null)
        'startup_self_test_disabled': startupSelfTestDisabled,
      if (profileIntroductionSha256 != null)
        'profile_introduction_sha256': profileIntroductionSha256,
    });
    _preferencesGeneration += 1;
    MockBridge.advanceHostState();
    _preferences = UiPreferencesView(
      language: languageTag,
      smartRouting: _preferences.smartRouting,
      generation: _preferencesGeneration,
      startupSelfTestDisabled:
          startupSelfTestDisabled ?? _preferences.startupSelfTestDisabled,
      quickSettingsHintAcknowledged: quickSettingsHintAcknowledged ??
          _preferences.quickSettingsHintAcknowledged,
      profileIntroductionSha256:
          profileIntroductionSha256 ?? _preferences.profileIntroductionSha256,
    );
    final command = _beginHostCommand(
      common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
      resumeHandle: resumeHandle,
    );
    return UpdateUiPreferencesCommit(
      preferences: _preferences,
      command: command,
    );
  }

  @override
  Future<ApplyTunnelPreferencesCommit> applyTunnelPreferences({
    required bool smartRouting,
    required int expectedPreferencesGeneration,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _requirePreferenceFence(
      expectedPreferencesGeneration,
      expectedHostStateVersion,
    );
    _requireTunnelExpectation(expectedTunnel);
    _invoke(common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES, {
      'smart_routing': smartRouting,
    });
    _preferencesGeneration += 1;
    MockBridge.advanceHostState();
    _preferences = UiPreferencesView(
      language: _preferences.language,
      smartRouting: smartRouting,
      generation: _preferencesGeneration,
      quickSettingsHintAcknowledged: _preferences.quickSettingsHintAcknowledged,
      startupSelfTestDisabled: _preferences.startupSelfTestDisabled,
      profileIntroductionSha256: _preferences.profileIntroductionSha256,
    );
    final tunnel = _observeTunnel(MockBridge.readTunnelStatusSnapshot());
    final command = _beginHostCommand(
      common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
      target: _expectedCursor(expectedTunnel),
      resumeHandle: resumeHandle,
    );
    return ApplyTunnelPreferencesCommit(
      preferences: _preferences,
      command: command,
      tunnel: _hostSnapshot(tunnel),
    );
  }

  @override
  Future<HostTunnelCommandCommit> startTunnel(
    String profileId, {
    bool? smartRouting,
    String? expectedRoutingPolicySha256,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _requireHostFence(expectedHostStateVersion);
    _requireTunnelExpectation(expectedTunnel);
    if (_beforeStartTunnel != null) {
      if (_beforeStartTunnelInvoked) {
        throw const NetPilotControlV1Exception(
          'mock Host start outcome remains unavailable',
          retryable: true,
        );
      }
      _beforeStartTunnelInvoked = true;
      await _beforeStartTunnel();
    }
    _throwOperationError(common.Operation.OPERATION_START_TUNNEL);
    final tunnel = _observeTunnel(MockBridge.startTunnelSnapshot(profileId));
    final successor = tunnel.lifecycle.sessionCursor;
    final failedWithoutSuccessor = successor == null &&
        tunnel.lifecycle.state == TunnelLifecycleStateView.failed;
    if (successor == null && !failedWithoutSuccessor) {
      throw const NetPilotControlV1Exception(
        'mock Host StartTunnel omitted its successor outside a failed outcome',
      );
    }
    final command = _beginHostCommand(
      common.Operation.OPERATION_START_TUNNEL,
      // Active mock outcomes have already published the successor and are
      // therefore DISPATCHED. A failed outcome has no successor, so it remains
      // PREPARING on the request's immutable admission baseline until its exact
      // query settles the command as rejected.
      target: successor ?? _expectedCursor(expectedTunnel),
      phase: failedWithoutSuccessor
          ? HostCommandPhaseView.preparing
          : HostCommandPhaseView.dispatched,
      resumeHandle: resumeHandle,
    );
    if (failedWithoutSuccessor) {
      _hostCommandFailures[command.handle.logicalId] =
          _terminalStartFailure(tunnel.lifecycle.failure);
    }
    return HostTunnelCommandCommit(
      command: command,
      tunnel: _hostSnapshot(tunnel),
    );
  }

  @override
  Future<HostTunnelCommandCommit> stopTunnel({
    required TunnelSessionCursorView expectedTunnel,
    required TunnelStopReasonView reason,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _requireHostFence(expectedHostStateVersion);
    if (_tunnelSession != expectedTunnel) {
      throw const NetPilotControlV1Exception(
        'mock stop received a stale tunnel cursor',
      );
    }
    MockBridge.recordStopReason(reason);
    _throwOperationError(common.Operation.OPERATION_STOP_TUNNEL);
    final tunnel = _observeTunnel(MockBridge.stopTunnelSnapshot());
    final command = _beginHostCommand(
      common.Operation.OPERATION_STOP_TUNNEL,
      target: expectedTunnel,
      resumeHandle: resumeHandle,
    );
    return HostTunnelCommandCommit(
      command: command,
      tunnel: _hostSnapshot(tunnel),
    );
  }

  @override
  Future<RecoverTunnelSessionCommit> recoverTunnelSession({
    required CorruptTunnelSnapshotView expectedCorruptSnapshot,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final current = await getTunnelStatus();
    if (current.lifecycle.corruptSnapshot != expectedCorruptSnapshot) {
      throw const NetPilotControlV1Exception(
        'mock recovery received stale corrupt evidence',
      );
    }
    _throwOperationError(common.Operation.OPERATION_RECOVER_TUNNEL_SESSION);
    _observeTunnel(MockBridge.recoverTunnelSnapshot());
    final recovered = await getTunnelStatus();
    final command = _beginHostCommand(
      common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
      resumeHandle: resumeHandle,
    );
    return RecoverTunnelSessionCommit(
      command: command,
      tunnel: _hostSnapshot(recovered),
      evidence: TunnelSessionRecoveryEvidenceView(
        id: 'mock-corrupt-evidence.json',
        snapshot: expectedCorruptSnapshot,
      ),
    );
  }

  @override
  Future<HostCommandReceiptView> queryHostCommand(
    NetPilotMutationHandle handle,
  ) async {
    final command = _hostCommands[handle.logicalId];
    if (command == null || !_sameHandle(command.handle, handle)) {
      throw const NetPilotControlV1Exception(
        'mock Host command was not found',
        code: common.ErrorCode.ERROR_CODE_NOT_FOUND,
      );
    }
    if (command.isTerminal) {
      return command;
    }
    // A receipt state/phase transition is itself durable Host authority.
    // Same-version command projections are immutable, so settling the mock
    // command must advance the Host fence before publishing COMMITTED.
    MockBridge.advanceHostState();
    final terminalFailure = _hostCommandFailures[handle.logicalId];
    final terminal = HostCommandReceiptView(
      handle: command.handle,
      state: terminalFailure == null
          ? common.MutationState.MUTATION_STATE_COMMITTED
          : common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      phase: HostCommandPhaseView.settled,
      replayed: false,
      targetTunnel: command.targetTunnel,
      updatedAt: command.updatedAt + 1,
      terminalAt: command.updatedAt + 1,
      terminalError: terminalFailure,
      hostStateVersion: _hostVersion,
    );
    _hostCommands[handle.logicalId] = terminal;
    _hostCommandRevision += 1;
    return terminal;
  }

  @override
  Future<HostCommandRecoveryPage> listHostCommands({
    List<common.MutationState> states = const [],
    int pageSize = 64,
    String pageToken = '',
  }) async {
    final stateSet = states.toSet();
    if (stateSet.length != states.length || pageSize <= 0 || pageSize > 256) {
      throw const NetPilotControlV1Exception(
        'mock Host command list request is invalid',
        code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
      );
    }
    final filterKey =
        states.isEmpty ? 'all' : states.map((state) => state.value).join('-');
    final currentVersion = _hostVersion;
    late final int offset;
    late final int snapshotUnixMs;
    if (pageToken.isEmpty) {
      offset = 0;
      snapshotUnixMs = _hostCommands.values.fold<int>(
        DateTime.now().millisecondsSinceEpoch,
        (latest, command) =>
            command.updatedAt > latest ? command.updatedAt : latest,
      );
    } else {
      final match = RegExp(
        r'^mh1:([0-9]+):([0-9]+):([0-9]+):([0-9]+):(all|[0-9-]+)$',
      ).firstMatch(pageToken);
      final revision = int.tryParse(match?.group(1) ?? '');
      final generation = int.tryParse(match?.group(2) ?? '');
      final observedAt = int.tryParse(match?.group(3) ?? '');
      final parsedOffset = int.tryParse(match?.group(4) ?? '');
      if (match == null ||
          revision == null ||
          generation == null ||
          observedAt == null ||
          parsedOffset == null ||
          observedAt <= 0 ||
          parsedOffset <= 0 ||
          match.group(5) != filterKey) {
        throw const NetPilotControlV1Exception(
          'mock Host command page token is invalid',
          code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
        );
      }
      if (revision != _hostCommandRevision ||
          generation != currentVersion.generation) {
        throw const NetPilotControlV1Exception(
          'mock Host command page token is stale',
          code: common.ErrorCode.ERROR_CODE_CONFLICT,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          retryable: true,
        );
      }
      offset = parsedOffset;
      snapshotUnixMs = observedAt;
    }

    final commands = _hostCommands.values
        .where(
          (command) => states.isEmpty || stateSet.contains(command.state),
        )
        .map(
          (command) => HostCommandReceiptView(
            handle: command.handle,
            state: command.state,
            phase: command.phase,
            replayed: false,
            targetTunnel: command.targetTunnel,
            updatedAt: command.updatedAt,
            terminalAt: command.terminalAt,
            terminalError: command.terminalError,
            hostStateVersion: currentVersion,
          ),
        )
        .toList(growable: false)
      ..sort((left, right) {
        final created = right.handle.createdUnixMs.compareTo(
          left.handle.createdUnixMs,
        );
        return created != 0
            ? created
            : left.handle.logicalId.compareTo(right.handle.logicalId);
      });
    if (offset > commands.length) {
      throw const NetPilotControlV1Exception(
        'mock Host command page token cursor is stale',
        code: common.ErrorCode.ERROR_CODE_CONFLICT,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    }
    final end = (offset + pageSize).clamp(0, commands.length);
    final nextPageToken = end < commands.length
        ? 'mh1:$_hostCommandRevision:${currentVersion.generation}:'
            '$snapshotUnixMs:$end:$filterKey'
        : '';
    return HostCommandRecoveryPage(
      commands: List.unmodifiable(commands.sublist(offset, end)),
      nextPageToken: nextPageToken,
      dedupeFloorUnixMs: 1,
      snapshotVersion: currentVersion,
      snapshotUnixMs: snapshotUnixMs,
    );
  }

  @override
  Future<HostSnapshotView> getHostSnapshot() async {
    _throwOperationError(common.Operation.OPERATION_GET_HOST_SNAPSHOT);

    // Capture every durable field before observing volatile runtime. In the
    // stopping case that later runtime read deliberately advances the mock
    // authority, so this ordering also exercises the OP219 temporal contract.
    final hostStateVersion = _hostVersion;
    final durableTunnel = MockBridge.tunnelStatusSnapshot;
    final tunnelHostStateVersion = durableTunnel.lifecycle.hostStateVersion;
    if (tunnelHostStateVersion != hostStateVersion) {
      throw const NetPilotControlV1Exception(
        'mock Host durable snapshot mixed authority versions',
        code: common.ErrorCode.ERROR_CODE_INTERNAL,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
      );
    }
    final commands = _hostCommands.values
        .where(
          (command) =>
              !command.replayed &&
              _publicHostCommandOperations.contains(command.handle.operation) &&
              _nonterminalCommandStates.contains(command.state),
        )
        .map(
          (command) => HostCommandReceiptView(
            handle: command.handle,
            state: command.state,
            phase: command.phase,
            replayed: false,
            targetTunnel: command.targetTunnel,
            updatedAt: command.updatedAt,
            terminalAt: 0,
            terminalError: null,
            hostStateVersion: hostStateVersion,
          ),
        )
        .toList(growable: false)
      ..sort((left, right) {
        final created = right.handle.createdUnixMs.compareTo(
          left.handle.createdUnixMs,
        );
        return created != 0
            ? created
            : left.handle.logicalId.compareTo(right.handle.logicalId);
      });
    if (commands.length > 256) {
      throw const NetPilotControlV1Exception(
        'mock Host durable command inventory exceeds its response bound',
        code: common.ErrorCode.ERROR_CODE_INTERNAL,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
      );
    }
    final durable = HostDurableSnapshotView(
      hostStateVersion: hostStateVersion,
      preferences: _preferences,
      tunnelLifecycle: durableTunnel.lifecycle,
      nonterminalPublicCommands: commands,
      dedupeFloorUnixMs: 1,
      capturedUnixMs: DateTime.now().millisecondsSinceEpoch,
    );

    final runtime =
        _observeTunnel(MockBridge.readTunnelStatusSnapshot()).runtime;
    return HostSnapshotView(durable: durable, runtime: runtime);
  }

  @override
  Future<NotificationPermissionView> getNotificationPermissionStatus() async {
    return NotificationPermissionView.fromJson(
      _invoke(common.Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS),
    );
  }

  @override
  Future<NotificationPermissionView> ensureNotificationPermission() async {
    final granted = MockBridge.notificationPermissionGranted;
    return NotificationPermissionView(
      granted: granted,
      required: true,
      requested: !granted,
    );
  }

  @override
  Future<ControlV1PlatformSettingsEvidence> openPlatformSettings(
    ControlV1PlatformSettingsDestination destination,
  ) async {
    MockBridge.recordOpenedPlatformSettings(destination.name);
    return ControlV1PlatformSettingsEvidence(
      requestedDestination: destination,
      launchedDestination: destination,
      usedFallback: false,
      launchFence: const ControlV1ActivityResumeFenceView(
        activityGeneration: 1,
        resumeSequence: 1,
      ),
      resumedFence: const ControlV1ActivityResumeFenceView(
        activityGeneration: 1,
        resumeSequence: 2,
      ),
    );
  }

  @override
  Future<ExportDiagnosticsResultView> exportDiagnostics(
    String text, {
    required String fileName,
  }) async {
    if (text.isEmpty || fileName.isEmpty || fileName != fileName.trim()) {
      throw const NetPilotControlV1Exception(
        'mock rejected invalid diagnostics export content',
      );
    }
    MockBridge.recordExportedDiagnostics(text, fileName);
    return ExportDiagnosticsResultView(
      exported: true,
      fileName: fileName,
      uri: 'mock://$fileName',
    );
  }

  ProfileContentLeaseView _stageCompletedProfileContent(String content) {
    final bytes = utf8.encode(content);
    final now = DateTime.now().millisecondsSinceEpoch;
    _profileContentNonce += 1;
    final lease = ProfileContentLeaseView(
      opaqueToken:
          'mock-profile-content-${_profileContentNonce.toRadixString(16)}',
      descriptor: ProfileContentDescriptorView(
        contentSizeBytes: bytes.length,
        contentSha256: 'sha256:${sha256.convert(bytes)}',
      ),
      createdUnixMs: now,
      expiresUnixMs: now + 10 * 60 * 1000,
    );
    _profileContentStages[lease.opaqueToken] = _MockProfileContentStage(lease)
      ..bytes.addAll(bytes)
      ..state = reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE;
    return lease;
  }

  String _resolveProfileContent(ProfileContentLeaseView lease) {
    final stage = _requireProfileContentStage(lease);
    if (stage.state !=
            reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE ||
        stage.bytes.length != lease.descriptor.contentSizeBytes ||
        'sha256:${sha256.convert(stage.bytes)}' !=
            lease.descriptor.contentSha256) {
      throw const NetPilotControlV1Exception(
        'mock profile content lease is not complete',
      );
    }
    return utf8.decode(stage.bytes);
  }

  _MockProfileContentStage _requireProfileContentStage(
    ProfileContentLeaseView lease,
  ) {
    final stage = _profileContentStages[lease.opaqueToken];
    if (stage == null) {
      throw const NetPilotControlV1Exception(
        'mock profile content lease was not found',
        code: common.ErrorCode.ERROR_CODE_NOT_FOUND,
      );
    }
    _requireSameProfileContentLease(stage.lease, lease);
    return stage;
  }

  void _requireSameProfileContentLease(
    ProfileContentLeaseView left,
    ProfileContentLeaseView right,
  ) {
    if (left.opaqueToken != right.opaqueToken ||
        left.descriptor.contentSizeBytes != right.descriptor.contentSizeBytes ||
        left.descriptor.contentSha256 != right.descriptor.contentSha256 ||
        left.createdUnixMs != right.createdUnixMs ||
        left.expiresUnixMs != right.expiresUnixMs) {
      throw const NetPilotControlV1Exception(
        'mock profile content lease changed',
      );
    }
  }

  bool _sameBytes(List<int> left, List<int> right) {
    if (left.length != right.length) {
      return false;
    }
    for (var index = 0; index < left.length; index += 1) {
      if (left[index] != right[index]) {
        return false;
      }
    }
    return true;
  }

  @override
  Future<PickedProfileView?> pickProfileFile() async {
    final error = MockBridge.operationError(
      common.Operation.OPERATION_PICK_PROFILE_FILE,
    );
    if (error != null) {
      throw NetPilotControlV1Exception(
        error,
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
      );
    }
    return PickedProfileView(
      sourceName: 'mock-profile.yaml',
      contentLease: _stageCompletedProfileContent(sampleConfig),
    );
  }

  @override
  Future<TunnelStatusView> getTunnelStatus() async {
    _throwOperationError(common.Operation.OPERATION_GET_TUNNEL_STATUS);
    return _observeTunnel(MockBridge.readTunnelStatusSnapshot());
  }

  @override
  Future<HostDiagnosticsView> getHostDiagnostics() async {
    _throwOperationError(common.Operation.OPERATION_GET_HOST_DIAGNOSTICS);
    return MockBridge.hostDiagnosticsSnapshot;
  }

  reads.HostDiagnosticsSnapshot getHostDiagnosticsSnapshot() {
    _throwOperationError(common.Operation.OPERATION_GET_HOST_DIAGNOSTICS);
    return _hostDiagnosticsProto(MockBridge.hostDiagnosticsSnapshot);
  }

  @override
  Future<RuntimeConfigView> getRuntimeConfig(
    String profileId, {
    required int observationLimit,
    required int metricSampleLimit,
    required int changeHistoryLimit,
  }) async =>
      _readRuntimeConfig(
          profileId, observationLimit, metricSampleLimit, changeHistoryLimit);

  RuntimeConfigView _readRuntimeConfig(String profileId, int observationLimit,
      int metricSampleLimit, int changeHistoryLimit) {
    final snapshot = _pendingRuntimeSnapshots.remove(profileId) ??
        _invoke(common.Operation.OPERATION_GET_RUNTIME_CONFIG, {
          'profile_id': profileId,
          'max_observations': observationLimit,
          'max_metric_samples': metricSampleLimit,
          'max_change_history': changeHistoryLimit,
        });
    final ruleOverlays = _runtimeRuleOverlays[profileId];
    final data = ruleOverlays == null
        ? snapshot
        : {
            ...snapshot,
            'rule_overlays': ruleOverlays
                .map((rule) => Map<String, dynamic>.from(rule))
                .toList(),
          };
    final overrides = _selectorOverrides[profileId];
    final hasSelectorGroups =
        MockBridge.savedSelectorMembers(profileId)?.isNotEmpty ?? false;
    // Fixtures with selector controls exercise the editable revision fence.
    // Other mock profiles still model StateVersion-only hosts.
    final configurationRevision = hasSelectorGroups || overrides != null
        ? MockBridge.configurationRevision(
            profileId, data['runtime_policy'], data['rule_overlays'])
        : '';
    return RuntimeConfigView.fromJson({
      ...data,
      'profile_id': profileId,
      'configuration_revision': configurationRevision,
      'state_version': {
        'lineage': _runtimeLineage,
        'generation': _runtimeGeneration,
      },
    }).copyWith(selectorOverrides: overrides);
  }

  void _pruneSelectorOverrides(String profileId) {
    final overrides = _selectorOverrides[profileId];
    if (overrides == null || overrides.selections.isEmpty) return;
    final groups = MockBridge.savedSelectorMembers(profileId) ??
        const <String, List<String>>{};
    final selections = Map<String, String>.of(overrides.selections)
      ..removeWhere((group, member) {
        final allowed = groups[group];
        return allowed == null ||
            (allowed.isNotEmpty && !allowed.contains(member));
      });
    if (selections.length == overrides.selections.length) return;
    final next = overrides.controlRevision + BigInt.one;
    _selectorOverrides[profileId] = SelectorGroupOverridesView(
      controlRevision: next.bitLength <= 64 ? next : overrides.controlRevision,
      selections: selections,
    );
  }

  @override
  Future<PathProbeResultView> probePaths(
    String profileId, {
    required String url,
    required int timeoutMs,
    required String expected,
    bool recordSamples = true,
    int maxPaths = controlV1PathProbeDefaultMaxPaths,
  }) {
    return ControlV1PathProbeAdapter(_probePaths).probe(
      profileId: profileId,
      url: url,
      timeoutMs: timeoutMs,
      expected: expected,
      recordSamples: recordSamples,
      maxPaths: maxPaths,
    );
  }

  Future<reads.ProbePathsResponse> _probePaths(
    reads.ProbePathsRequest request,
  ) async {
    MockBridge.recordProbeMaxPaths(request.maxPaths);
    final profileId =
        request.hasProfileId() ? request.profileId : 'mock_profile';
    final owner = _currentPathProbeOwner(profileId);
    final url = request.hasUrl()
        ? request.url
        : 'https://cp.cloudflare.com/generate_204';
    final requestedExpected = request.hasExpected() ? request.expected : 'auto';
    final expected = requestedExpected.trim().isNotEmpty &&
            requestedExpected.trim().toLowerCase() != 'auto'
        ? requestedExpected.trim()
        : Uri.parse(url).path.endsWith('/generate_204')
            ? '204'
            : '200-599';
    final directFailed = MockBridge.probeAllFailed;
    final results = <reads.PathProbeResult>[
      reads.PathProbeResult(
        path: reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT),
        tag: 'direct',
        elapsedMs: Int64(7),
        ok: !directFailed,
        expected: expected,
        statusCode: directFailed ? 500 : 200,
        delayMs: directFailed ? null : Int64(12),
        error: directFailed ? 'direct failed' : null,
      ),
      reads.PathProbeResult(
        path: reads.PathRef(
          type: reads.PathType.PATH_TYPE_PROXY_GROUP,
          name: 'AUTO',
        ),
        tag: 'AUTO',
        elapsedMs: Int64(9),
        ok: false,
        expected: expected,
        statusCode: 500,
        error: MockBridge.probeSecondError,
      ),
    ];
    final response = reads.ProbePathsResponse(
      profileId: profileId,
      url: url,
      timeoutMs: request.timeoutMs,
      expected: expected,
      pathSource: reads.PathProbeSource.PATH_PROBE_SOURCE_RUNTIME_POLICY,
      pathCount: results.length,
      pathCountTotal: results.length,
      maxPaths: request.maxPaths,
      pathsTruncated: false,
      recordSamples: request.recordSamples,
      sampleMode: request.recordSamples
          ? reads.PathProbeSampleMode.PATH_PROBE_SAMPLE_MODE_MANUAL
          : reads.PathProbeSampleMode.PATH_PROBE_SAMPLE_MODE_STARTUP_SELF_TEST,
      samplesRecorded: request.recordSamples,
      sampleCount: request.recordSamples ? results.length : 0,
      sampleError: '',
      cacheUpdated: request.recordSamples && MockBridge.probeCacheUpdated,
      reloadRequested: request.recordSamples && MockBridge.probeReloadRequested,
      results: results,
      provenance: _mockRuntimeEvidenceProvenanceForOwnerProto(
        owner,
        request.recordSamples
            ? reads.RuntimeEvidenceProducerKind
                .RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE
            : reads.RuntimeEvidenceProducerKind
                .RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST,
      ),
    );
    if (response.samplesRecorded) {
      _runtimeGeneration += 1;
    }
    return response;
  }

  RuntimeEvidenceOwner _currentPathProbeOwner(String profileId) {
    final lifecycle = MockBridge.tunnelStatusSnapshot.lifecycle;
    final session = lifecycle.sessionCursor;
    final artifact = lifecycle.artifactApply.appliedArtifact;
    if ((lifecycle.state != TunnelLifecycleStateView.running &&
            lifecycle.state != TunnelLifecycleStateView.stopping) ||
        lifecycle.artifactApply.state != TunnelArtifactApplyStateView.applied ||
        lifecycle.profileId != profileId ||
        session == null ||
        artifact == null) {
      throw StateError(
        'mock path probe requires the exact active tunnel owner',
      );
    }
    return RuntimeEvidenceOwner(
      profileId: profileId,
      session: session,
      artifact: artifact,
    );
  }

  @override
  Future<CompileResultView> prepareTunnelArtifact(
    String profileId, {
    required CoreStateVersionView minimumStateVersion,
    required bool smartRouting,
  }) async {
    if (minimumStateVersion.lineage != _runtimeLineage ||
        minimumStateVersion.generation > _runtimeGeneration) {
      throw StateError('mock Core has not reached the requested StateVersion');
    }
    return CompileResultView.fromJson(
      MockBridge.prepareTunnelArtifact(
        profileId,
        smartRouting: smartRouting,
      ),
    );
  }

  @override
  Future<ProfileArtifactPreviewView> previewStagedProfileArtifact(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
    required CoreStateVersionView minimumStateVersion,
    required bool smartRouting,
    String? expectedPolicySha256,
    String? baseProfileId,
    String? expectedBaseProfileContentSha256,
  }) async {
    if (minimumStateVersion.lineage != _runtimeLineage ||
        minimumStateVersion.generation > _runtimeGeneration) {
      throw StateError('mock Core has not reached the requested StateVersion');
    }
    final content = _resolveProfileContent(contentLease);
    final result = CompileResultView.fromJson(
      MockBridge.previewProfileArtifact(
        content,
        smartRouting: smartRouting,
        baseProfileId: baseProfileId,
        expectedBaseProfileContentSha256: expectedBaseProfileContentSha256,
      ),
    );
    final routingPolicyImpact = expectedPolicySha256 == null
        ? null
        : RoutingPolicyImpactView(
            oldProfileContentSha256: expectedBaseProfileContentSha256!,
            newProfileContentSha256: contentLease.descriptor.contentSha256,
            oldPolicySha256: expectedPolicySha256,
            newPolicySha256: expectedPolicySha256,
            compatibility: RoutingPolicyCompatibilityView.applicable,
            issues: const [],
            requiresUserDecision: false,
          );
    return ProfileArtifactPreviewView(
      contentDescriptor: contentLease.descriptor,
      baseProfileId: baseProfileId,
      sourceStateVersion: CoreStateVersionView(
        lineage: _runtimeLineage,
        generation: _runtimeGeneration,
      ),
      validUntilUnixSeconds: 0,
      result: result,
      routingPolicyImpact: routingPolicyImpact,
    );
  }

  @override
  Future<RuntimeMutationCommit> upsertRuntimePolicy(
    String profileId,
    RuntimePolicyView policy, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _rememberRuntimeSnapshot(
        profileId,
        _invoke(common.Operation.OPERATION_UPSERT_RUNTIME_POLICY, {
          'profile_id': profileId,
          'runtime_policy': policy.toJson(),
        }));
    return _commit(
      profileId,
      common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
      resumeHandle,
    );
  }

  @override
  Future<RuntimeMutationCommit> upsertRuleOverlay(
    String profileId,
    RuleOverlayDraft draft, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _rememberRuntimeSnapshot(
      profileId,
      _invoke(common.Operation.OPERATION_UPSERT_RULE_OVERLAY, {
        'profile_id': profileId,
        'rule': draft.toJson(),
      }),
      replaceRuleOverlays: true,
    );
    return _commit(
      profileId,
      common.Operation.OPERATION_UPSERT_RULE_OVERLAY,
      resumeHandle,
    );
  }

  @override
  Future<RuntimeMutationCommit> deleteRuleOverlay(
    String profileId,
    String ruleId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _rememberRuntimeSnapshot(
      profileId,
      _invoke(
        common.Operation.OPERATION_DELETE_RULE_OVERLAY,
        {'profile_id': profileId, 'rule_id': ruleId},
      ),
      replaceRuleOverlays: true,
    );
    return _commit(
      profileId,
      common.Operation.OPERATION_DELETE_RULE_OVERLAY,
      resumeHandle,
    );
  }

  @override
  Future<RuntimeMutationCommit> clearDecisionCache(
    String profileId, {
    String? matchKind,
    String? matchValue,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _rememberRuntimeSnapshot(
        profileId,
        _invoke(common.Operation.OPERATION_CLEAR_DECISION_CACHE, {
          'profile_id': profileId,
          if (matchKind != null) 'match_kind': matchKind,
          if (matchValue != null) 'match_value': matchValue,
        }));
    return _commit(
      profileId,
      common.Operation.OPERATION_CLEAR_DECISION_CACHE,
      resumeHandle,
    );
  }

  @override
  Future<RuntimeMutationCommit> restoreDecisionCache(
    String profileId,
    String runtimeChangeId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _rememberRuntimeSnapshot(
        profileId,
        _invoke(common.Operation.OPERATION_RESTORE_DECISION_CACHE, {
          'profile_id': profileId,
          'runtime_change_id': runtimeChangeId,
        }));
    return _commit(
      profileId,
      common.Operation.OPERATION_RESTORE_DECISION_CACHE,
      resumeHandle,
    );
  }

  @override
  Future<RuntimeMutationCommit> clearRuntimeDiagnostics(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _rememberRuntimeSnapshot(
      profileId,
      _invoke(common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
          {'profile_id': profileId}),
    );
    return _commit(
      profileId,
      common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
      resumeHandle,
    );
  }

  HostStateVersionView get _hostVersion => MockBridge.hostStateVersion;

  TunnelStatusView _observeTunnel(TunnelStatusView value) {
    _tunnelSession = value.lifecycle.sessionCursor;
    return value;
  }

  HostTunnelSnapshotView _hostSnapshot(TunnelStatusView tunnel) => tunnel;

  HostCommandReceiptView _beginHostCommand(
    common.Operation operation, {
    TunnelSessionCursorView? target,
    HostCommandPhaseView phase = HostCommandPhaseView.dispatched,
    NetPilotMutationHandle? resumeHandle,
  }) {
    final now = DateTime.now().millisecondsSinceEpoch;
    final nonce = ++_hostNonce;
    final handle = resumeHandle ??
        NetPilotMutationHandle(
          common.MutationRef(
            logicalId:
                'm1:$now:${now + const Duration(days: 30).inMilliseconds}:${nonce.toRadixString(16).padLeft(32, '0')}',
            operation: operation,
            payloadFingerprint:
                'sha256:${nonce.toRadixString(16).padLeft(64, '0')}',
            createdUnixMs: Int64(now),
            expiresUnixMs: Int64(now + const Duration(days: 30).inMilliseconds),
          ),
        );
    if (handle.operation != operation) {
      throw const NetPilotControlV1Exception(
        'mock Host resume handle has the wrong operation',
      );
    }
    final receipt = HostCommandReceiptView(
      handle: handle,
      state: common.MutationState.MUTATION_STATE_RUNNING,
      phase: phase,
      replayed: false,
      targetTunnel: target,
      updatedAt: now,
      terminalAt: 0,
      terminalError: null,
      hostStateVersion: _hostVersion,
    );
    _hostCommands[handle.logicalId] = receipt;
    _hostCommandRevision += 1;
    return receipt;
  }

  HostCommandTerminalErrorView _terminalStartFailure(
    TunnelFailureView? failure,
  ) {
    final message = failure?.message.trim() ?? '';
    if (message.isEmpty ||
        message.length > 1024 ||
        RegExp(r'[\u0000-\u001F\u007F]').hasMatch(message)) {
      throw const NetPilotControlV1Exception(
        'mock failed StartTunnel has an invalid terminal message',
      );
    }
    final fields = failure!.fieldViolations;
    if (fields.entries.any(
      (entry) =>
          entry.key.trim().isEmpty ||
          entry.key != entry.key.trim() ||
          entry.value.trim().isEmpty ||
          entry.value != entry.value.trim(),
    )) {
      throw const NetPilotControlV1Exception(
        'mock failed StartTunnel has invalid terminal field violations',
      );
    }
    return HostCommandTerminalErrorView(
      code: common.ErrorCode.valueOf(failure.code ?? -1) ??
          common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
      origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
      message: message,
      fieldViolations: fields,
    );
  }

  void _requirePreferenceFence(
    int expectedGeneration,
    HostStateVersionView expectedHostStateVersion,
  ) {
    _requireHostFence(expectedHostStateVersion);
    if (expectedGeneration != _preferences.generation) {
      throw const NetPilotControlV1Exception(
        'mock preference command used a stale generation',
      );
    }
  }

  void _requireHostFence(HostStateVersionView expected) {
    if (expected != _hostVersion) {
      throw const NetPilotControlV1Exception(
        'mock Host command used a stale HostStateVersion',
      );
    }
  }

  void _requireTunnelExpectation(TunnelSessionExpectationView expected) {
    final current = MockBridge.tunnelStatusSnapshot.lifecycle.session;
    final matches = switch (expected) {
      AbsentTunnelSessionExpectationView() =>
        current is AbsentTunnelSessionIdentityView,
      SessionTunnelSessionExpectationView(:final session) =>
        current is ActiveTunnelSessionIdentityView && session == current.cursor,
      CorruptTunnelSessionExpectationView(:final snapshot) =>
        current is CorruptTunnelSessionIdentityView &&
            snapshot == current.snapshot,
    };
    if (!matches) {
      throw const NetPilotControlV1Exception(
        'mock Host command used a stale tunnel expectation',
      );
    }
  }

  TunnelSessionCursorView? _expectedCursor(
    TunnelSessionExpectationView expected,
  ) =>
      switch (expected) {
        SessionTunnelSessionExpectationView(:final session) => session,
        _ => null,
      };

  bool _sameHandle(
    NetPilotMutationHandle left,
    NetPilotMutationHandle right,
  ) =>
      left.logicalId == right.logicalId &&
      left.operation == right.operation &&
      left.payloadFingerprint == right.payloadFingerprint &&
      left.createdUnixMs == right.createdUnixMs &&
      left.expiresUnixMs == right.expiresUnixMs;

  RuntimeMutationCommit _commit(
    String profileId,
    common.Operation operation,
    NetPilotMutationHandle? resumeHandle,
  ) {
    final now = DateTime.now().millisecondsSinceEpoch;
    final handle = resumeHandle ??
        NetPilotMutationHandle(
          common.MutationRef(
            logicalId:
                'm1:$now:${now + const Duration(days: 30).inMilliseconds}:11111111111111111111111111111111',
            operation: operation,
            payloadFingerprint:
                'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
            createdUnixMs: Int64(now),
            expiresUnixMs: Int64(now + const Duration(days: 30).inMilliseconds),
          ),
        );
    return RuntimeMutationCommit(
      profileId: profileId,
      handle: handle,
      stateVersion: CoreStateVersionView(
        lineage: _runtimeLineage,
        generation: _runtimeGeneration,
      ),
    );
  }

  ProfileMutationCommit _profileCommit(
    String profileId,
    common.Operation operation,
    NetPilotMutationHandle? resumeHandle,
  ) {
    _runtimeGeneration += 1;
    final now = DateTime.now().millisecondsSinceEpoch;
    final handle = resumeHandle ??
        NetPilotMutationHandle(
          common.MutationRef(
            logicalId:
                'm1:$now:${now + const Duration(days: 30).inMilliseconds}:22222222222222222222222222222222',
            operation: operation,
            payloadFingerprint:
                'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
            createdUnixMs: Int64(now),
            expiresUnixMs: Int64(now + const Duration(days: 30).inMilliseconds),
          ),
        );
    return ProfileMutationCommit(
      profileId: profileId,
      handle: handle,
      stateVersion: CoreStateVersionView(
        lineage: _runtimeLineage,
        generation: _runtimeGeneration,
      ),
    );
  }

  void _rememberRuntimeSnapshot(
    String profileId,
    Map<String, dynamic> snapshot, {
    bool replaceRuleOverlays = false,
  }) {
    if (replaceRuleOverlays) {
      final values = snapshot['rule_overlays'];
      _runtimeRuleOverlays[profileId] = values is List
          ? values
              .whereType<Map>()
              .map((rule) => Map<String, dynamic>.from(rule))
              .toList()
          : const [];
    }
    _runtimeGeneration += 1;
    _pendingRuntimeSnapshots[profileId] = snapshot;
    MockBridge.commitRuntimeApply(_runtimeGeneration);
  }

  Map<String, dynamic> _invoke(
    common.Operation operation, [
    Map<String, Object?> payload = const {},
  ]) {
    final decoded = MockBridge.executeOperation(
      operation,
      Map<String, dynamic>.from(payload),
    );
    if (decoded['ok'] != true) {
      throw NetPilotControlV1Exception(
        decoded['error'] as String? ?? 'mock bridge request failed',
      );
    }
    final data = decoded['data'];
    if (data is! Map<String, dynamic>) {
      throw const NetPilotControlV1Exception(
        'mock bridge returned malformed data',
      );
    }
    return data;
  }

  void _throwOperationError(common.Operation operation) {
    final message = MockBridge.operationError(operation);
    if (message != null) {
      throw NetPilotControlV1Exception(
        message,
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
      );
    }
  }
}
