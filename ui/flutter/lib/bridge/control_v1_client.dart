import 'dart:async';
import 'dart:collection';
import 'dart:convert';
import 'dart:math';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as control;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import 'package:netpilot/bridge/gen/netpilot/v1/schema_metadata.dart';
import 'package:protobuf/protobuf.dart' as protobuf;

import 'control_v1_adapters.dart';
import 'control_v1_enhancement_grants.dart';
import 'control_v1_enhancement_target_cache.dart';
import 'control_v1_target_transfer_control.dart';
import 'control_v1_go_json.dart';
import 'control_v1_temporary_target_contract.dart';
import 'control_v1_temporary_target_mutations.dart';
import 'control_v1_temporary_target_routes.dart';
import 'temporary_target_route_models.dart';
import 'persistent_repair_models.dart';
import 'control_v1_persistent_repairs.dart';
import 'control_v1_persistent_repair_contract.dart';
import 'control_v1_persistent_repair_mutations.dart';
import 'profile_repair_input_models.dart';
import 'control_v1_daily_use.dart';
import 'control_v1_target_evidence.dart';
import 'target_evidence_models.dart';
import 'target_verification_models.dart';
import 'runtime_dns_models.dart';
import 'control_v1_runtime_dns.dart';
import 'control_v1_target_verification.dart';
import 'target_operation_intent_models.dart';
import 'control_v1_target_operation_intent.dart';
import 'daily_use_models.dart';
import 'control_v1_activity_request_adapter.dart';
import 'control_v1_diagnostics_export_adapter.dart';
import 'diagnostics_export_failure.dart';
import 'control_v1_errors.dart';
import 'control_v1_host_binding.dart';
import 'control_v1_host_commands.dart';
import 'control_v1_path_probe_adapter.dart';
import 'control_v1_profile_file_adapter.dart';
import 'control_v1_transport.dart';
import 'control_v1_tunnel_artifact_capability.dart';
import 'models.dart';
import 'profile_catalog_loader.dart';

export 'control_v1_errors.dart';
export 'control_v1_host_commands.dart';
export 'control_v1_activity_request_adapter.dart'
    show
        ControlV1PlatformSettingsDestination,
        ControlV1PlatformSettingsEvidence,
        ControlV1ActivityResumeFenceView,
        controlV1ActivityRequestDefaultMaxQueries;

abstract interface class NetPilotControlV1ClientPort {
  Future<ProfileView> importProfile(String content,
      {required String sourceName});

  Future<ProfileView> importStagedProfile(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
  });

  Future<ProfileMutationCommit> saveProfile(
    String content, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  });

  Future<ProfileMutationCommit> saveProfileWithRoutingPolicyReconcile(
    String content, {
    required String sourceName,
    required String profileId,
    required String expectedProfileContentSha256,
    required RoutingPolicyReconcileDecisionView routingPolicyReconcile,
    NetPilotMutationHandle? resumeHandle,
  });

  Future<ProfileMutationCommit> saveStagedProfile(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  });

  Future<ProfileContentLeaseView> putProfileContent(String content);

  Future<void> releaseProfileContent(ProfileContentLeaseView contentLease);

  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  });

  Future<ProfileContentView> getProfileContent(
    String profileId, {
    required String expectedContentSha256,
  });

  Future<ProfileDetailView> getProfileDetail(
    String profileId, {
    required String expectedContentSha256,
    CoreStateVersionView? minimumStateVersion,
  });

  Future<BuiltInPolicyCatalogView> listBuiltInPolicies(
    String profileId, {
    required String expectedProfileContentSha256,
    CoreStateVersionView? minimumStateVersion,
  });

  Future<ProfileMutationCommit> activateProfile(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  });

  Future<ProfileMutationCommit> renameProfile(
    ProfileCatalogMutationOwnerView owner,
    String sourceName, {
    NetPilotMutationHandle? resumeHandle,
  });

  Future<ProfileMutationCommit> deleteProfile(
    ProfileCatalogMutationOwnerView owner, {
    NetPilotMutationHandle? resumeHandle,
  });

  Future<NetPilotMutationStatus> queryMutation(
    NetPilotMutationHandle handle,
  );

  Future<NetPilotMutationRecoveryPage> listRecoverableMutations({
    String pageToken,
  });

  Future<UiPreferencesView> loadUiPreferences();

  Future<UpdateUiPreferencesCommit> updateUiPreferences({
    required String languageTag,
    required int expectedGeneration,
    required HostStateVersionView expectedHostStateVersion,
    bool? quickSettingsHintAcknowledged,
    String? profileIntroductionSha256,
    NetPilotMutationHandle? resumeHandle,
  });

  Future<ApplyTunnelPreferencesCommit> applyTunnelPreferences({
    required bool smartRouting,
    required int expectedPreferencesGeneration,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  });

  Future<HostTunnelCommandCommit> startTunnel(
    String profileId, {
    bool? smartRouting,
    String? expectedRoutingPolicySha256,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  });

  Future<HostTunnelCommandCommit> stopTunnel({
    required TunnelSessionCursorView expectedTunnel,
    required TunnelStopReasonView reason,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  });

  Future<RecoverTunnelSessionCommit> recoverTunnelSession({
    required CorruptTunnelSnapshotView expectedCorruptSnapshot,
    NetPilotMutationHandle? resumeHandle,
  });

  Future<HostCommandReceiptView> queryHostCommand(
    NetPilotMutationHandle handle,
  );

  Future<HostCommandRecoveryPage> listHostCommands({
    List<common.MutationState> states = const [],
    int pageSize = 64,
    String pageToken = '',
  });

  Future<NotificationPermissionView> getNotificationPermissionStatus();

  Future<NotificationPermissionView> ensureNotificationPermission();

  Future<ControlV1PlatformSettingsEvidence> openPlatformSettings(
    ControlV1PlatformSettingsDestination destination,
  );

  Future<ExportDiagnosticsResultView> exportDiagnostics(
    String text, {
    required String fileName,
  });

  Future<PickedProfileView?> pickProfileFile();

  Future<TunnelStatusView> getTunnelStatus();

  Future<HostSnapshotView> getHostSnapshot();

  Future<HostDiagnosticsView> getHostDiagnostics();

  Future<RuntimeConfigView> getRuntimeConfig(
    String profileId, {
    required int observationLimit,
    required int metricSampleLimit,
    required int changeHistoryLimit,
  });

  Future<RuntimeObservationSnapshotView> getRuntimeObservationSnapshot(
    RuntimeEvidenceOwner owner, {
    required CoreStateVersionView minimumStateVersion,
    int pageSize = 32,
  });

  Future<RuntimeMetricSampleSnapshotView> getRuntimeMetricSampleSnapshot(
    RuntimeEvidenceOwner owner, {
    required CoreStateVersionView minimumStateVersion,
    int pageSize = 32,
  });

  Future<RuntimeChangeSnapshotView> getRuntimeChangeSnapshot(
    String profileId, {
    required CoreStateVersionView minimumStateVersion,
    int pageSize = 32,
  });

  Future<PathProbeResultView> probePaths(
    String profileId, {
    required String url,
    required int timeoutMs,
    required String expected,
    bool recordSamples = true,
    int maxPaths = controlV1PathProbeDefaultMaxPaths,
  });

  Future<CompileResultView> prepareTunnelArtifact(
    String profileId, {
    required CoreStateVersionView minimumStateVersion,
    required bool smartRouting,
  });

  Future<ProfileArtifactPreviewView> previewProfileArtifact(
    String content, {
    required String sourceName,
    required CoreStateVersionView minimumStateVersion,
    required bool smartRouting,
    String? expectedPolicySha256,
    String? baseProfileId,
    String? expectedBaseProfileContentSha256,
  });

  Future<ProfileArtifactPreviewView> previewStagedProfileArtifact(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
    required CoreStateVersionView minimumStateVersion,
    required bool smartRouting,
    String? expectedPolicySha256,
    String? baseProfileId,
    String? expectedBaseProfileContentSha256,
  });

  Future<SelectorGroupSelectionCommit> setSelectorGroupSelection(
    String profileId, {
    required String expectedConfigurationRevision,
    required BigInt expectedControlRevision,
    required SelectorGroupSelectionAction action,
    bool? closeExistingConnections,
    NetPilotMutationHandle? resumeHandle,
  });

  Future<LiveSelectorGroupsView> readLiveSelectorGroups({String? profileId});

  Future<RuntimeMutationCommit> upsertRuntimePolicy(
    String profileId,
    RuntimePolicyView policy, {
    NetPilotMutationHandle? resumeHandle,
  });

  Future<RuntimeMutationCommit> selectBuiltInPolicy(
    String profileId,
    BuiltInPolicyRefView ref, {
    required String expectedProfileContentSha256,
    required String expectedCurrentPolicySha256,
    PathRefView? selectedProxyPath,
    NetPilotMutationHandle? resumeHandle,
  });

  Future<RuntimeMutationCommit> upsertCustomRoutingPolicy(
    String profileId,
    RuntimePolicyView policy, {
    required bool dynamicRulesEnabled,
    required String expectedProfileContentSha256,
    required String expectedCurrentPolicySha256,
    NetPilotMutationHandle? resumeHandle,
  });

  Future<RuntimeMutationCommit> upsertRuleOverlay(
    String profileId,
    RuleOverlayDraft draft, {
    NetPilotMutationHandle? resumeHandle,
  });

  Future<RuntimeMutationCommit> deleteRuleOverlay(
    String profileId,
    String ruleId, {
    NetPilotMutationHandle? resumeHandle,
  });

  Future<RuntimeMutationCommit> clearDecisionCache(
    String profileId, {
    String? matchKind,
    String? matchValue,
    NetPilotMutationHandle? resumeHandle,
  });

  Future<RuntimeMutationCommit> restoreDecisionCache(
    String profileId,
    String runtimeChangeId, {
    NetPilotMutationHandle? resumeHandle,
  });

  Future<RuntimeMutationCommit> clearRuntimeDiagnostics(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  });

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
  });

  Future<UiTelemetryReceiptView> reportSessionEnd({
    required int clientTimeMs,
    required String sessionId,
    required int sequence,
    required String lifecycle,
    required String tunnelStatus,
    required String reason,
  });
}

/// Focused test seam for typed control client doubles.
abstract class NetPilotControlV1ClientPortStub
    implements NetPilotControlV1ClientPort {
  const NetPilotControlV1ClientPortStub();

  Never _unsupportedProfileOperation() =>
      throw UnsupportedError('typed profile operation is not configured');

  @override
  Future<NotificationPermissionView> ensureNotificationPermission() =>
      _unsupportedProfileOperation();

  @override
  Future<ControlV1PlatformSettingsEvidence> openPlatformSettings(
    ControlV1PlatformSettingsDestination destination,
  ) =>
      _unsupportedProfileOperation();

  @override
  Future<ExportDiagnosticsResultView> exportDiagnostics(
    String text, {
    required String fileName,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<BuiltInPolicyCatalogView> listBuiltInPolicies(
    String profileId, {
    required String expectedProfileContentSha256,
    CoreStateVersionView? minimumStateVersion,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<PickedProfileView?> pickProfileFile() =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileView> importProfile(String content,
          {required String sourceName}) =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileView> importStagedProfile(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileMutationCommit> saveProfile(
    String content, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileMutationCommit> saveProfileWithRoutingPolicyReconcile(
    String content, {
    required String sourceName,
    required String profileId,
    required String expectedProfileContentSha256,
    required RoutingPolicyReconcileDecisionView routingPolicyReconcile,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileMutationCommit> saveStagedProfile(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileContentLeaseView> putProfileContent(String content) =>
      _unsupportedProfileOperation();

  @override
  Future<void> releaseProfileContent(ProfileContentLeaseView contentLease) =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileContentView> getProfileContent(
    String profileId, {
    required String expectedContentSha256,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileDetailView> getProfileDetail(
    String profileId, {
    required String expectedContentSha256,
    CoreStateVersionView? minimumStateVersion,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<UpdateUiPreferencesCommit> updateUiPreferences({
    required String languageTag,
    required int expectedGeneration,
    required HostStateVersionView expectedHostStateVersion,
    bool? quickSettingsHintAcknowledged,
    String? profileIntroductionSha256,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<ApplyTunnelPreferencesCommit> applyTunnelPreferences({
    required bool smartRouting,
    required int expectedPreferencesGeneration,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<HostTunnelCommandCommit> startTunnel(
    String profileId, {
    bool? smartRouting,
    String? expectedRoutingPolicySha256,
    required TunnelSessionExpectationView expectedTunnel,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<HostTunnelCommandCommit> stopTunnel({
    required TunnelSessionCursorView expectedTunnel,
    required TunnelStopReasonView reason,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<RecoverTunnelSessionCommit> recoverTunnelSession({
    required CorruptTunnelSnapshotView expectedCorruptSnapshot,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<HostCommandReceiptView> queryHostCommand(
    NetPilotMutationHandle handle,
  ) =>
      _unsupportedProfileOperation();

  @override
  Future<HostCommandRecoveryPage> listHostCommands({
    List<common.MutationState> states = const [],
    int pageSize = 64,
    String pageToken = '',
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileMutationCommit> activateProfile(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileMutationCommit> renameProfile(
    ProfileCatalogMutationOwnerView owner,
    String sourceName, {
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileMutationCommit> deleteProfile(
    ProfileCatalogMutationOwnerView owner, {
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<NetPilotMutationStatus> queryMutation(
    NetPilotMutationHandle handle,
  ) =>
      _unsupportedProfileOperation();

  @override
  Future<NetPilotMutationRecoveryPage> listRecoverableMutations({
    String pageToken = '',
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<HostDiagnosticsView> getHostDiagnostics() =>
      _unsupportedProfileOperation();

  @override
  Future<HostSnapshotView> getHostSnapshot() => _unsupportedProfileOperation();

  @override
  Future<RuntimeConfigView> getRuntimeConfig(
    String profileId, {
    required int observationLimit,
    required int metricSampleLimit,
    required int changeHistoryLimit,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<RuntimeObservationSnapshotView> getRuntimeObservationSnapshot(
    RuntimeEvidenceOwner owner, {
    required CoreStateVersionView minimumStateVersion,
    int pageSize = 32,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<RuntimeMetricSampleSnapshotView> getRuntimeMetricSampleSnapshot(
    RuntimeEvidenceOwner owner, {
    required CoreStateVersionView minimumStateVersion,
    int pageSize = 32,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<RuntimeChangeSnapshotView> getRuntimeChangeSnapshot(
    String profileId, {
    required CoreStateVersionView minimumStateVersion,
    int pageSize = 32,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<PathProbeResultView> probePaths(
    String profileId, {
    required String url,
    required int timeoutMs,
    required String expected,
    bool recordSamples = true,
    int maxPaths = controlV1PathProbeDefaultMaxPaths,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<CompileResultView> prepareTunnelArtifact(
    String profileId, {
    required CoreStateVersionView minimumStateVersion,
    required bool smartRouting,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileArtifactPreviewView> previewProfileArtifact(
    String content, {
    required String sourceName,
    required CoreStateVersionView minimumStateVersion,
    required bool smartRouting,
    String? expectedPolicySha256,
    String? baseProfileId,
    String? expectedBaseProfileContentSha256,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<ProfileArtifactPreviewView> previewStagedProfileArtifact(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
    required CoreStateVersionView minimumStateVersion,
    required bool smartRouting,
    String? expectedPolicySha256,
    String? baseProfileId,
    String? expectedBaseProfileContentSha256,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<SelectorGroupSelectionCommit> setSelectorGroupSelection(
    String profileId, {
    required String expectedConfigurationRevision,
    required BigInt expectedControlRevision,
    required SelectorGroupSelectionAction action,
    bool? closeExistingConnections,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<LiveSelectorGroupsView> readLiveSelectorGroups({String? profileId}) =>
      _unsupportedProfileOperation();

  @override
  Future<RuntimeMutationCommit> upsertRuntimePolicy(
    String profileId,
    RuntimePolicyView policy, {
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<RuntimeMutationCommit> selectBuiltInPolicy(
    String profileId,
    BuiltInPolicyRefView ref, {
    required String expectedProfileContentSha256,
    required String expectedCurrentPolicySha256,
    PathRefView? selectedProxyPath,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<RuntimeMutationCommit> upsertCustomRoutingPolicy(
    String profileId,
    RuntimePolicyView policy, {
    required bool dynamicRulesEnabled,
    required String expectedProfileContentSha256,
    required String expectedCurrentPolicySha256,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<RuntimeMutationCommit> upsertRuleOverlay(
    String profileId,
    RuleOverlayDraft draft, {
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<RuntimeMutationCommit> deleteRuleOverlay(
    String profileId,
    String ruleId, {
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<RuntimeMutationCommit> clearDecisionCache(
    String profileId, {
    String? matchKind,
    String? matchValue,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<RuntimeMutationCommit> restoreDecisionCache(
    String profileId,
    String runtimeChangeId, {
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<RuntimeMutationCommit> clearRuntimeDiagnostics(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _unsupportedProfileOperation();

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
  }) =>
      _unsupportedProfileOperation();

  @override
  Future<UiTelemetryReceiptView> reportSessionEnd({
    required int clientTimeMs,
    required String sessionId,
    required int sequence,
    required String lifecycle,
    required String tunnelStatus,
    required String reason,
  }) =>
      _unsupportedProfileOperation();
}

class NetPilotControlV1Client
    implements
        NetPilotControlV1ClientPort,
        DailyUseClientProvider,
        TargetEvidenceClientProvider,
        TargetVerificationClientProvider,
        DnsDiagnosticsClientProvider,
        TargetOperationIntentClientProvider,
        TemporaryTargetMutationClientProvider,
        TemporaryTargetRouteClientProvider,
        PersistentRepairClientProvider,
        PersistentRepairMutationClientProvider,
        EnhancementGrantClientProvider,
        EnhancementTargetCacheClientProvider,
        TargetTransferControlClientProvider,
        ProfileRepairInputClientProvider {
  @override
  late final TargetTransferControlClientPort targetTransferControl =
      ControlV1TargetTransferControlClient(_execute,
          prepareHandle: (operation, fingerprint) =>
              NetPilotMutationHandle(_newMutationRef(operation, fingerprint)));
  @override
  late final EnhancementTargetCacheClientPort enhancementTargetCache =
      ControlV1EnhancementTargetCacheClient(_execute,
          nowMs: _nowMs,
          prepareHandle: (operation, fingerprint) =>
              NetPilotMutationHandle(_newMutationRef(operation, fingerprint)));
  @override
  late final EnhancementGrantClientPort enhancementGrants =
      ControlV1EnhancementGrantClient(_execute,
          prepareHandle: (operation, fingerprint) =>
              NetPilotMutationHandle(_newMutationRef(operation, fingerprint)));
  @override
  late final ProfileRepairInputClientPort profileRepairInputs =
      ControlV1ProfileRepairInputClient(_execute,
          prepareHandle: (operation, fingerprint) =>
              NetPilotMutationHandle(_newMutationRef(operation, fingerprint)));
  @override
  late final PersistentRepairMutationClientPort persistentRepairMutations =
      ControlV1PersistentRepairMutationClient(_execute,
          prepareHandle: (operation, fingerprint) =>
              NetPilotMutationHandle(_newMutationRef(operation, fingerprint)));
  @override
  late final PersistentRepairClientPort persistentRepairs =
      ControlV1PersistentRepairClient(_execute);
  @override
  late final TemporaryTargetRouteClientPort temporaryTargetRoutes =
      ControlV1TemporaryTargetRouteClient(_execute);
  @override
  late final TemporaryTargetMutationClientPort temporaryTargetMutations =
      ControlV1TemporaryTargetMutationClient(_execute,
          prepareHandle: (operation, fingerprint) =>
              NetPilotMutationHandle(_newMutationRef(operation, fingerprint)));
  @override
  late final TargetOperationIntentClientPort targetOperationIntentClient =
      ControlV1TargetOperationIntentClient(_execute);
  @override
  late final DnsDiagnosticsClientPort? dnsDiagnosticsClient =
      ControlV1DnsDiagnosticsClient(_execute, nowMs: _nowMs);
  @override
  late final TargetVerificationClientPort? targetVerificationClient =
      ControlV1TargetVerificationClient(_execute, nowMs: _nowMs);
  @override
  late final TargetEvidenceClientPort? targetEvidenceClient =
      ControlV1TargetEvidenceClient(_execute,
          prepareClearHandle: (fingerprint) => NetPilotMutationHandle(
              _newMutationRef(
                  common.Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
                  fingerprint)));
  @override
  late final DailyUseClientPort? dailyUse = ControlV1DailyUseClient(_execute,
      nowMs: _nowMs,
      readInstalledAppKinds: androidInspections?.installedAppKinds,
      supportsOperation: (operation) async =>
          (await _ensureNegotiated()).capabilities[operation]?.enabled == true);

  final NetPilotAndroidInspections? androidInspections;
  NetPilotControlV1Client({
    required ControlV1HostBinding hostBinding,
    String clientName = 'netpilot-flutter',
    String clientVersion = '0.1.0',
    int Function()? nowMs,
    String Function()? requestId,
    ControlV1ActivityRequestNonce? activityRequestNonce,
    Future<void> Function(Duration delay)? activityRequestDelay,
    Duration activityRequestPollInterval = const Duration(seconds: 1),
    int activityRequestMaxQueries = controlV1ActivityRequestDefaultMaxQueries,
    int profileFileMaxQueries = controlV1ProfileFileDefaultMaxQueries,
    int diagnosticsExportMaxQueries =
        controlV1DiagnosticsExportDefaultMaxQueries,
    int profileCatalogPageSize = ProfileCatalogLoader.defaultPageSize,
  })  : _exchange = hostBinding.exchange,
        androidInspections = hostBinding.androidInspections,
        _platform = hostBinding.platform,
        _clientName = clientName,
        _clientVersion = clientVersion,
        _nowMs = nowMs ?? (() => DateTime.now().millisecondsSinceEpoch),
        _requestId = requestId,
        _negotiationTimeout = hostBinding.negotiationTimeout,
        _requiredOperations = hostBinding.requiredOperations,
        _optionalHostOperations = hostBinding.optionalOperations,
        _requestedOperations = hostBinding.requestedOperations,
        _activityRequestNonce = activityRequestNonce,
        _activityRequestDelay =
            activityRequestDelay ?? ((delay) => Future<void>.delayed(delay)),
        _activityRequestPollInterval = activityRequestPollInterval,
        _activityRequestMaxQueries = activityRequestMaxQueries,
        _profileFileMaxQueries = profileFileMaxQueries,
        _diagnosticsExportMaxQueries = diagnosticsExportMaxQueries,
        _profileCatalogPageSize = profileCatalogPageSize {
    final pollWindowMs =
        activityRequestPollInterval.inMilliseconds * activityRequestMaxQueries;
    if (activityRequestPollInterval <= Duration.zero ||
        activityRequestMaxQueries <= 0 ||
        activityRequestMaxQueries > controlV1ActivityRequestHardMaxQueries ||
        pollWindowMs > controlV1ActivityRequestMaxTtlMs) {
      throw ArgumentError(
          'Activity request polling policy is outside its bounds');
    }
    final profileFilePollWindowMs =
        activityRequestPollInterval.inMilliseconds * profileFileMaxQueries;
    if (profileFileMaxQueries <= 0 ||
        profileFileMaxQueries > controlV1ProfileFileHardMaxQueries ||
        profileFilePollWindowMs > controlV1ProfileFileMaxTtlMs) {
      throw ArgumentError('profile file polling policy is outside its bounds');
    }
    final diagnosticsExportPollWindowMs =
        activityRequestPollInterval.inMilliseconds *
            diagnosticsExportMaxQueries;
    if (diagnosticsExportMaxQueries <= 0 ||
        diagnosticsExportMaxQueries >
            controlV1DiagnosticsExportHardMaxQueries ||
        diagnosticsExportPollWindowMs > controlV1DiagnosticsExportMaxTtlMs) {
      throw ArgumentError(
          'diagnostics export polling policy is outside its bounds');
    }
    if (profileCatalogPageSize <= 0 ||
        profileCatalogPageSize > ProfileCatalogLoader.defaultPageSize) {
      throw ArgumentError('profile catalog page size is outside its bounds');
    }
  }

  @override
  Future<BuiltInPolicyCatalogView> listBuiltInPolicies(
    String profileId, {
    required String expectedProfileContentSha256,
    CoreStateVersionView? minimumStateVersion,
  }) async {
    _validateProfileId(profileId);
    if (!_profileContentSha256Pattern.hasMatch(expectedProfileContentSha256) ||
        minimumStateVersion != null &&
            minimumStateVersion.generation > _maxInt64) {
      throw const NetPilotControlV1Exception(
        'built-in policy catalog request fence is invalid',
      );
    }
    final response = await _execute(
      common.Operation.OPERATION_LIST_BUILT_IN_POLICIES,
      control.ExecuteRequest(
        listBuiltInPolicies: reads.ListBuiltInPoliciesRequest(
          profileId: profileId,
          expectedProfileContentSha256: expectedProfileContentSha256,
          minimumStateVersion: minimumStateVersion == null
              ? null
              : common.StateVersion(
                  lineage: minimumStateVersion.lineage,
                  generation: Int64(minimumStateVersion.generation),
                ),
        ),
      ),
      control.ExecuteResponse_Result.listBuiltInPolicies,
    );
    try {
      return controlV1BuiltInPolicyCatalogView(
        response.listBuiltInPolicies,
        expectedProfileId: profileId,
        expectedProfileContentSha256: expectedProfileContentSha256,
        minimumStateVersion: minimumStateVersion,
      );
    } on FormatException catch (error) {
      throw NetPilotControlV1Exception(error.message);
    }
  }

  final NetPilotControlV1Exchange _exchange;
  final common.Platform _platform;
  bool requestsOperation(common.Operation operation) =>
      _requestedOperations.contains(operation);
  final String _clientName;
  final String _clientVersion;
  final int Function() _nowMs;
  final String Function()? _requestId;
  final Duration _negotiationTimeout;
  final List<common.Operation> _requiredOperations;
  final List<common.Operation> _optionalHostOperations;
  final List<common.Operation> _requestedOperations;
  final ControlV1ActivityRequestNonce? _activityRequestNonce;
  final Future<void> Function(Duration delay) _activityRequestDelay;
  final Duration _activityRequestPollInterval;
  final int _activityRequestMaxQueries;
  final int _profileFileMaxQueries;
  final int _diagnosticsExportMaxQueries;
  final int _profileCatalogPageSize;
  final Random _random = Random.secure();
  final LinkedHashSet<String> _recentRequestIds = LinkedHashSet<String>();
  late final String _requestSessionEntropy = [
    _random.nextInt(0x7fffffff).toRadixString(16).padLeft(8, '0'),
    _random.nextInt(0x7fffffff).toRadixString(16).padLeft(8, '0'),
  ].join();
  int _requestSequence = 0;
  Future<_NegotiatedControlV1>? _negotiation;
  bool _androidConnectionOwnerRulesAvailable = false;
  bool get androidConnectionOwnerRulesAvailable =>
      _androidConnectionOwnerRulesAvailable;
  late final ControlV1ActivityRequestAdapter _activityRequests =
      ControlV1ActivityRequestAdapter(
    clock: _nowMs,
    nonce: _activityRequestNonce ?? _newActivityRequestNonce,
  );
  late final ControlV1DiagnosticsExportAdapter _diagnosticsExports =
      ControlV1DiagnosticsExportAdapter(
    clock: _nowMs,
    nonce: _activityRequestNonce ?? _newActivityRequestNonce,
  );
  late final ControlV1ProfileFileAdapter _profileFiles =
      ControlV1ProfileFileAdapter(
    clock: _nowMs,
    nonce: _activityRequestNonce ?? _newActivityRequestNonce,
  );
  late final ProfileCatalogLoader _profileCatalog = ProfileCatalogLoader(
    loadPage: _listProfileCatalogPage,
    pageSize: _profileCatalogPageSize,
  );

  @override
  Future<UiPreferencesView> loadUiPreferences() async {
    final response = await _execute(
      common.Operation.OPERATION_LOAD_UI_PREFERENCES,
      control.ExecuteRequest(
          loadUiPreferences: reads.LoadUiPreferencesRequest()),
      control.ExecuteResponse_Result.loadUiPreferences,
    );
    return controlV1UiPreferencesView(response.loadUiPreferences);
  }

  @override
  Future<UpdateUiPreferencesCommit> updateUiPreferences({
    required String languageTag,
    required int expectedGeneration,
    required HostStateVersionView expectedHostStateVersion,
    bool? quickSettingsHintAcknowledged,
    String? profileIntroductionSha256,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateLanguageTag(languageTag);
    if (profileIntroductionSha256 != null &&
        !validProfileIntroductionSha256(profileIntroductionSha256)) {
      throw const NetPilotControlV1Exception(
        'profile introduction checkpoint must be empty or a SHA-256 digest',
      );
    }
    _validateNonNegativeInt64(expectedGeneration, 'preference generation');
    _validateHostVersionInput(expectedHostStateVersion);
    final execution = await _executeHostMutation(
      common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
      control.ExecuteRequest(
        updateUiPreferences: reads.UpdateUiPreferencesRequest(
          expectedGeneration: Int64(expectedGeneration),
          languageTag: languageTag,
          expectedHostStateVersion:
              _hostStateVersionProto(expectedHostStateVersion),
          quickSettingsHintAcknowledged: quickSettingsHintAcknowledged,
          profileIntroductionSha256: profileIntroductionSha256,
        ),
      ),
      control.ExecuteResponse_Result.updateUiPreferences,
      resumeHandle: resumeHandle,
    );
    final response = execution.response.updateUiPreferences;
    if (!response.hasPreferences()) {
      throw const NetPilotControlV1Exception(
        'update UI preferences response omitted its preference snapshot',
      );
    }
    _validateHostCommandAdvance(
      execution.command,
      expectedHostStateVersion,
    );
    _requireCommandTarget(execution.command, null);
    final preferences = controlV1UiPreferencesMessageView(response.preferences);
    _validatePreferencesAdvance(
      preferences,
      expectedGeneration: expectedGeneration,
      command: execution.command,
    );
    if (execution.command.state ==
            common.MutationState.MUTATION_STATE_COMMITTED &&
        !execution.command.replayed &&
        (preferences.language != languageTag ||
            quickSettingsHintAcknowledged != null &&
                preferences.quickSettingsHintAcknowledged !=
                    quickSettingsHintAcknowledged ||
            profileIntroductionSha256 != null &&
                preferences.profileIntroductionSha256 !=
                    profileIntroductionSha256)) {
      throw const NetPilotControlV1Exception(
        'update UI preferences response did not apply the typed patch',
      );
    }
    return UpdateUiPreferencesCommit(
      preferences: preferences,
      command: execution.command,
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
    _validateNonNegativeInt64(
      expectedPreferencesGeneration,
      'preference generation',
    );
    _validateHostVersionInput(expectedHostStateVersion);
    final expectedTarget = _expectedTunnelTarget(expectedTunnel);
    final execution = await _executeHostMutation(
      common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
      control.ExecuteRequest(
        applyTunnelPreferences: reads.ApplyTunnelPreferencesRequest(
          expectedPreferencesGeneration: Int64(expectedPreferencesGeneration),
          smartRouting: smartRouting,
          expectedTunnel: _tunnelExpectationProto(expectedTunnel),
          expectedHostStateVersion:
              _hostStateVersionProto(expectedHostStateVersion),
        ),
      ),
      control.ExecuteResponse_Result.applyTunnelPreferences,
      resumeHandle: resumeHandle,
    );
    final response = execution.response.applyTunnelPreferences;
    if (!response.hasPreferences() || !response.hasTunnel()) {
      throw const NetPilotControlV1Exception(
        'apply tunnel preferences response omitted an authority snapshot',
      );
    }
    _validateHostCommandAdvance(
      execution.command,
      expectedHostStateVersion,
    );
    _requireCommandTarget(execution.command, expectedTarget);
    final preferences = controlV1UiPreferencesMessageView(response.preferences);
    _validatePreferencesAdvance(
      preferences,
      expectedGeneration: expectedPreferencesGeneration,
      command: execution.command,
    );
    if (execution.command.state ==
            common.MutationState.MUTATION_STATE_COMMITTED &&
        !execution.command.replayed &&
        preferences.smartRouting != smartRouting) {
      throw const NetPilotControlV1Exception(
        'apply tunnel preferences response did not apply the typed patch',
      );
    }
    final tunnel = controlV1HostTunnelSnapshotView(response.tunnel);
    _requireTunnelWitness(tunnel, execution.command);
    return ApplyTunnelPreferencesCommit(
      preferences: preferences,
      command: execution.command,
      tunnel: tunnel,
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
    _validateProfileId(profileId);
    _validateHostVersionInput(expectedHostStateVersion);
    if (expectedRoutingPolicySha256 != null &&
        expectedRoutingPolicySha256.isNotEmpty &&
        !_payloadFingerprintPattern.hasMatch(expectedRoutingPolicySha256)) {
      throw const NetPilotControlV1Exception(
        'StartTunnel routing-policy expectation is invalid',
        code: common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
      );
    }
    final expectedTarget = _expectedTunnelTarget(expectedTunnel);
    final execution = await _executeHostMutation(
      common.Operation.OPERATION_START_TUNNEL,
      control.ExecuteRequest(
        startTunnel: reads.StartTunnelRequest(
          profileId: profileId,
          smartRouting: smartRouting,
          expectedRoutingPolicySha256:
              expectedRoutingPolicySha256?.isEmpty == true
                  ? null
                  : expectedRoutingPolicySha256,
          expectedTunnel: _tunnelExpectationProto(expectedTunnel),
          expectedHostStateVersion:
              _hostStateVersionProto(expectedHostStateVersion),
        ),
      ),
      control.ExecuteResponse_Result.startTunnel,
      resumeHandle: resumeHandle,
    );
    final response = execution.response.startTunnel;
    if (!response.hasTunnel()) {
      throw const NetPilotControlV1Exception(
        'start tunnel response omitted its Host authority snapshot',
      );
    }
    _validateHostCommandAdvance(
      execution.command,
      expectedHostStateVersion,
    );
    if (!hostCommandTargetsStartAdmissionBaseline(
      execution.command,
      expectedTarget,
    )) {
      throw const NetPilotControlV1Exception(
        'StartTunnel receipt changed its admission baseline without one exact '
        'successor allocation',
      );
    }
    late final HostTunnelSnapshotView tunnel;
    try {
      tunnel = controlV1HostTunnelSnapshotView(response.tunnel);
      _requireTunnelWitness(tunnel, execution.command);
      _requireStartTargetWitness(
        tunnel,
        execution.command,
        expectedTarget,
      );
    } on FormatException catch (error) {
      throw NetPilotMutationPendingException(
        handle: execution.command.handle,
        message: 'durable StartTunnel response has a malformed Host tunnel '
            'snapshot; exact reconciliation is required: $error',
      );
    }
    return HostTunnelCommandCommit(
      command: execution.command,
      tunnel: tunnel,
    );
  }

  @override
  Future<HostTunnelCommandCommit> stopTunnel({
    required TunnelSessionCursorView expectedTunnel,
    required TunnelStopReasonView reason,
    required HostStateVersionView expectedHostStateVersion,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateHostTunnelCursor(expectedTunnel);
    _validateHostVersionInput(expectedHostStateVersion);
    final execution = await _executeHostMutation(
      common.Operation.OPERATION_STOP_TUNNEL,
      control.ExecuteRequest(
        stopTunnel: reads.StopTunnelRequest(
          expectedTunnel: _tunnelSessionCursorProto(expectedTunnel),
          reason: _tunnelStopReasonProto(reason),
          expectedHostStateVersion:
              _hostStateVersionProto(expectedHostStateVersion),
        ),
      ),
      control.ExecuteResponse_Result.stopTunnel,
      resumeHandle: resumeHandle,
    );
    final response = execution.response.stopTunnel;
    if (!response.hasTunnel()) {
      throw const NetPilotControlV1Exception(
        'stop tunnel response omitted its Host authority snapshot',
      );
    }
    _validateHostCommandAdvance(
      execution.command,
      expectedHostStateVersion,
    );
    _requireCommandTarget(execution.command, expectedTunnel);
    late final HostTunnelSnapshotView tunnel;
    try {
      tunnel = controlV1HostTunnelSnapshotView(response.tunnel);
      _requireTunnelWitness(tunnel, execution.command);
    } on FormatException catch (error) {
      throw NetPilotMutationPendingException(
        handle: execution.command.handle,
        message: 'durable StopTunnel response has a malformed Host tunnel '
            'snapshot; exact reconciliation is required: $error',
      );
    }
    return HostTunnelCommandCommit(
      command: execution.command,
      tunnel: tunnel,
    );
  }

  @override
  Future<RecoverTunnelSessionCommit> recoverTunnelSession({
    required CorruptTunnelSnapshotView expectedCorruptSnapshot,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateCorruptSnapshotInput(expectedCorruptSnapshot);
    final execution = await _executeHostMutation(
      common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
      control.ExecuteRequest(
        recoverTunnelSession: reads.RecoverTunnelSessionRequest(
          expectedCorruptSnapshot:
              _corruptTunnelSnapshotProto(expectedCorruptSnapshot),
        ),
      ),
      control.ExecuteResponse_Result.recoverTunnelSession,
      resumeHandle: resumeHandle,
    );
    final response = execution.response.recoverTunnelSession;
    if (!response.hasTunnel()) {
      throw const NetPilotControlV1Exception(
        'recover tunnel response omitted its Host authority snapshot',
      );
    }
    _requireCommandTarget(execution.command, null);
    final tunnel = controlV1HostTunnelSnapshotView(response.tunnel);
    _requireTunnelWitness(tunnel, execution.command);
    TunnelSessionRecoveryEvidenceView? evidence;
    if (response.hasEvidence()) {
      final value = response.evidence;
      if (value.evidenceId.isEmpty ||
          value.evidenceId != value.evidenceId.trim() ||
          value.evidenceId.length > 256 ||
          !value.hasSnapshot()) {
        throw const NetPilotControlV1Exception(
          'recover tunnel response has invalid durable evidence',
        );
      }
      final snapshot = CorruptTunnelSnapshotView(
        sha256: value.snapshot.sha256,
        sizeBytes: value.snapshot.sizeBytes.toInt(),
      );
      if (snapshot != expectedCorruptSnapshot) {
        throw const NetPilotControlV1Exception(
          'recover tunnel evidence does not match the requested snapshot',
        );
      }
      evidence = TunnelSessionRecoveryEvidenceView(
        id: value.evidenceId,
        snapshot: snapshot,
      );
    }
    return RecoverTunnelSessionCommit(
      command: execution.command,
      tunnel: tunnel,
      evidence: evidence,
    );
  }

  @override
  Future<HostCommandReceiptView> queryHostCommand(
    NetPilotMutationHandle handle,
  ) async {
    final ref = handle.toProto();
    _validateHostCommandHandle(ref);
    final response = await _execute(
      common.Operation.OPERATION_QUERY_HOST_COMMAND,
      control.ExecuteRequest(
        queryHostCommand: reads.QueryHostCommandRequest(ref: ref),
      ),
      control.ExecuteResponse_Result.queryHostCommand,
    );
    if (!response.queryHostCommand.hasCommand()) {
      throw const NetPilotControlV1Exception(
        'query Host command response omitted its durable receipt',
      );
    }
    final receipt = _hostCommandReceiptView(
      response.queryHostCommand.command,
      expected: ref,
      allowReplayed: false,
    );
    return receipt;
  }

  @override
  Future<HostCommandRecoveryPage> listHostCommands({
    List<common.MutationState> states = const [],
    int pageSize = 64,
    String pageToken = '',
  }) async {
    final stateSet = states.toSet();
    if (stateSet.length != states.length ||
        states.any((state) => !_listableHostCommandStates.contains(state)) ||
        pageSize <= 0 ||
        pageSize > 256 ||
        pageToken.length > 512) {
      throw const NetPilotControlV1Exception(
        'list Host commands request is outside its typed bounds',
      );
    }
    final response = await _execute(
      common.Operation.OPERATION_LIST_HOST_COMMANDS,
      control.ExecuteRequest(
        listHostCommands: reads.ListHostCommandsRequest(
          states: states,
          pageSize: pageSize,
          pageToken: pageToken,
        ),
      ),
      control.ExecuteResponse_Result.listHostCommands,
    );
    final listed = response.listHostCommands;
    if (!listed.hasSnapshotVersion() ||
        listed.dedupeFloorUnixMs <= Int64.ZERO ||
        listed.snapshotUnixMs <= Int64.ZERO ||
        listed.commands.length > pageSize ||
        listed.nextPageToken.length > 512) {
      throw const NetPilotControlV1Exception(
        'list Host commands response has invalid snapshot metadata',
      );
    }
    final snapshotVersion =
        controlV1HostStateVersionView(listed.snapshotVersion);
    final logicalIds = <String>{};
    final commands = listed.commands.map((value) {
      final command = _hostCommandReceiptView(
        value,
        allowReplayed: false,
      );
      if (!logicalIds.add(command.handle.logicalId) ||
          command.hostStateVersion != snapshotVersion ||
          (states.isNotEmpty && !stateSet.contains(command.state))) {
        throw const NetPilotControlV1Exception(
          'list Host commands response is not one stable filtered snapshot',
        );
      }
      return command;
    }).toList(growable: false);
    return HostCommandRecoveryPage(
      commands: commands,
      nextPageToken: listed.nextPageToken,
      dedupeFloorUnixMs: listed.dedupeFloorUnixMs.toInt(),
      snapshotVersion: snapshotVersion,
      snapshotUnixMs: listed.snapshotUnixMs.toInt(),
    );
  }

  @override
  Future<NotificationPermissionView> getNotificationPermissionStatus() async {
    final response = await _execute(
      common.Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS,
      control.ExecuteRequest(
        getNotificationPermissionStatus:
            reads.NotificationPermissionStatusRequest(),
      ),
      control.ExecuteResponse_Result.getNotificationPermissionStatus,
    );
    return controlV1NotificationPermissionView(
      response.getNotificationPermissionStatus,
    );
  }

  @override
  Future<NotificationPermissionView> ensureNotificationPermission() async {
    final begin = _activityRequests.beginEnsureNotificationPermission();
    // Apply the broker's lifetime to elapsed time, including queue and
    // transport delays, in addition to the existing query count limit.
    final lifetime = Duration(
      milliseconds: begin.handle.expiresUnixMs - begin.handle.createdUnixMs,
    );
    var expired = false;
    return _awaitNotificationPermission(begin, isExpired: () => expired)
        .timeout(
      lifetime,
      onTimeout: () {
        expired = true;
        throw const NotificationPermissionRequestTimedOut();
      },
    );
  }

  Future<NotificationPermissionView> _awaitNotificationPermission(
    ControlV1ActivityRequestBegin<reads.EnsureNotificationPermissionRequest>
        begin, {
    required bool Function() isExpired,
  }) async {
    var result = _activityRequests.parseEnsureNotificationPermissionResponse(
      (await _execute(
        common.Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION,
        control.ExecuteRequest(ensureNotificationPermission: begin.request),
        control.ExecuteResponse_Result.ensureNotificationPermission,
      ))
          .ensureNotificationPermission,
      expected: begin.handle,
    );
    var polling = ControlV1ActivityRequestPollingState(
      initial: result,
      maxQueries: _activityRequestMaxQueries,
    );
    while (polling.canQuery) {
      await _activityRequestDelay(_activityRequestPollInterval);
      if (isExpired()) {
        throw const NotificationPermissionRequestTimedOut();
      }
      result = _activityRequests.parseEnsureNotificationPermissionResponse(
        (await _execute(
          common.Operation.OPERATION_ENSURE_NOTIFICATION_PERMISSION,
          control.ExecuteRequest(
            ensureNotificationPermission: _activityRequests
                .queryEnsureNotificationPermission(begin.handle),
          ),
          control.ExecuteResponse_Result.ensureNotificationPermission,
        ))
            .ensureNotificationPermission,
        expected: begin.handle,
      );
      polling = polling.afterQuery(result);
    }
    final terminal = polling.last;
    if (polling.exhausted ||
        terminal.receipt.state == ControlV1ActivityRequestState.expired) {
      throw const NotificationPermissionRequestTimedOut();
    }
    if (terminal.receipt.state == ControlV1ActivityRequestState.completed &&
        terminal.permission != null) {
      return terminal.permission!.toNotificationPermissionView();
    }
    if (terminal.receipt.state == ControlV1ActivityRequestState.cancelled) {
      throw const NotificationPermissionRequestCancelled();
    }
    throw _activityRequestTerminalException(
      terminal.receipt,
      operation: 'notification permission request',
    );
  }

  @override
  Future<ControlV1PlatformSettingsEvidence> openPlatformSettings(
    ControlV1PlatformSettingsDestination destination,
  ) async {
    final begin = _activityRequests.beginOpenSettings(
      controlV1PlatformSettingsDestinationProto(destination),
    );
    var result = _activityRequests.parseOpenSettingsResponse(
      (await _execute(
        common.Operation.OPERATION_OPEN_APP_SETTINGS,
        control.ExecuteRequest(openAppSettings: begin.request),
        control.ExecuteResponse_Result.openAppSettings,
      ))
          .openAppSettings,
      expected: begin.handle,
    );
    var polling = ControlV1ActivityRequestPollingState(
      initial: result,
      maxQueries: _activityRequestMaxQueries,
    );
    while (polling.canQuery) {
      await _activityRequestDelay(_activityRequestPollInterval);
      result = _activityRequests.parseOpenSettingsResponse(
        (await _execute(
          common.Operation.OPERATION_OPEN_APP_SETTINGS,
          control.ExecuteRequest(
            openAppSettings: _activityRequests.queryOpenSettings(begin.handle),
          ),
          control.ExecuteResponse_Result.openAppSettings,
        ))
            .openAppSettings,
        expected: begin.handle,
      );
      polling = polling.afterQuery(result);
    }
    if (polling.exhausted) {
      throw const NetPilotControlV1Exception(
        'open settings request exceeded its bounded query budget',
        retryable: true,
      );
    }
    final terminal = polling.last;
    if (terminal.receipt.state == ControlV1ActivityRequestState.completed) {
      return terminal.activity.toPlatformEvidence();
    }
    throw _activityRequestTerminalException(
      terminal.receipt,
      cancellationReason: terminal.cancellationReason,
      operation: 'open settings request',
    );
  }

  @override
  Future<ExportDiagnosticsResultView> exportDiagnostics(
    String text, {
    required String fileName,
  }) async {
    final content = utf8.encode(text);
    late final ControlV1DiagnosticsExportBegin begin;
    try {
      begin = _diagnosticsExports.begin(
        utf8Bytes: content,
        fileName: fileName,
      );
    } finally {
      content.fillRange(0, content.length, 0);
    }
    try {
      final beginUpload = begin.takeBeginUpload();
      late final control.ExecuteResponse beginResponse;
      try {
        beginResponse = await _execute(
          common.Operation.OPERATION_EXPORT_DIAGNOSTICS,
          control.ExecuteRequest(exportDiagnostics: beginUpload),
          control.ExecuteResponse_Result.exportDiagnostics,
        );
      } finally {
        begin.releaseUpload(beginUpload);
      }
      var result = _diagnosticsExports.parseResponse(
        beginResponse.exportDiagnostics,
        expected: begin.handle,
      );
      var progress = ControlV1DiagnosticsExportProgressTracker(result);
      while (
          begin.hasPendingAppendUploads && !progress.last.receipt.isTerminal) {
        final append = begin.takeNextAppendUpload()!;
        late final control.ExecuteResponse appendResponse;
        try {
          appendResponse = await _execute(
            common.Operation.OPERATION_EXPORT_DIAGNOSTICS,
            control.ExecuteRequest(exportDiagnostics: append),
            control.ExecuteResponse_Result.exportDiagnostics,
          );
        } finally {
          begin.releaseUpload(append);
        }
        result = _diagnosticsExports.parseResponse(
          appendResponse.exportDiagnostics,
          expected: begin.handle,
        );
        progress = progress.after(result);
      }
      if (!progress.last.receipt.isTerminal && !progress.last.progress.ready) {
        throw const NetPilotControlV1Exception(
          'diagnostics export host did not accept the complete chunk manifest',
        );
      }
      var queries = 0;
      while (!progress.last.receipt.isTerminal &&
          queries < _diagnosticsExportMaxQueries) {
        await _activityRequestDelay(_activityRequestPollInterval);
        result = _diagnosticsExports.parseResponse(
          (await _execute(
            common.Operation.OPERATION_EXPORT_DIAGNOSTICS,
            control.ExecuteRequest(
              exportDiagnostics: _diagnosticsExports.query(begin.handle),
            ),
            control.ExecuteResponse_Result.exportDiagnostics,
          ))
              .exportDiagnostics,
          expected: begin.handle,
        );
        progress = progress.after(result);
        queries += 1;
      }
      if (!progress.last.receipt.isTerminal) {
        throw const NetPilotControlV1Exception(
          'diagnostics export exceeded its bounded query budget',
          retryable: false,
        );
      }
      final terminal = progress.last;
      if (terminal.receipt.state == ControlV1ActivityRequestState.completed) {
        final completed = terminal.completed;
        if (completed == null) {
          throw const NetPilotControlV1Exception(
            'diagnostics export completion evidence is missing',
          );
        }
        return ExportDiagnosticsResultView(
          exported: true,
          fileName: completed.fileName,
          uri: completed.destinationUri,
        );
      }
      if (terminal.receipt.state == ControlV1ActivityRequestState.cancelled) {
        return ExportDiagnosticsResultView(
          exported: false,
          fileName: begin.handle.fileName,
          uri: '',
        );
      }
      throw _diagnosticsExportTerminalException(terminal.receipt);
    } on NetPilotDiagnosticsExportException {
      rethrow;
    } on NetPilotControlV1Exception catch (error) {
      // Preserve OP210 context and structured failure metadata. A missing receipt or
      // transport failure never starts a replacement export automatically.
      throw NetPilotDiagnosticsExportException.fromControl(error);
    } catch (error) {
      throw NetPilotDiagnosticsExportException(
        reason: DiagnosticsExportFailureReason.outcomeUnknown,
        message: error.toString(),
      );
    } finally {
      begin.releaseSensitiveBytes();
    }
  }

  @override
  Future<PickedProfileView?> pickProfileFile() async {
    final begin = _profileFiles.begin();
    var result = _profileFiles.parseResponse(
      (await _execute(
        common.Operation.OPERATION_PICK_PROFILE_FILE,
        control.ExecuteRequest(pickProfileFile: begin.request),
        control.ExecuteResponse_Result.pickProfileFile,
      ))
          .pickProfileFile,
      expected: begin.handle,
    );
    var polling = ControlV1ProfileFilePollingState(
      initial: result,
      maxQueries: _profileFileMaxQueries,
    );
    while (polling.canQuery) {
      await _activityRequestDelay(_activityRequestPollInterval);
      result = _profileFiles.parseResponse(
        (await _execute(
          common.Operation.OPERATION_PICK_PROFILE_FILE,
          control.ExecuteRequest(
            pickProfileFile: _profileFiles.query(begin.handle),
          ),
          control.ExecuteResponse_Result.pickProfileFile,
        ))
            .pickProfileFile,
        expected: begin.handle,
      );
      polling = polling.afterQuery(result);
    }
    if (polling.exhausted) {
      throw const NetPilotControlV1Exception(
        'profile file request exceeded its bounded query budget',
        retryable: true,
      );
    }
    final terminal = polling.last;
    if (terminal.receipt.state == ControlV1ActivityRequestState.completed) {
      final completed = terminal.completed;
      if (completed == null) {
        throw const NetPilotControlV1Exception(
          'profile file completion evidence is missing',
        );
      }
      return PickedProfileView(
        sourceName: completed.sourceName,
        contentLease: completed.contentLease,
      );
    }
    if (terminal.receipt.state == ControlV1ActivityRequestState.cancelled) {
      return null;
    }
    throw _profileFileTerminalException(terminal);
  }

  NetPilotControlV1Exception _profileFileTerminalException(
    ControlV1ProfileFileResult result,
  ) {
    final error = result.receipt.terminalError;
    if (error != null) {
      return NetPilotControlV1Exception.withFieldViolations(
        error.message,
        code: error.code,
        origin: error.origin,
        retryable: error.retryable,
        activityRequestBrokerCode: error.metadata['broker_code'],
        fieldViolations: {
          for (final violation in error.fieldViolations)
            violation.field_1: violation.description,
        },
      );
    }
    final reason = result.cancellationReason;
    final suffix = reason == null
        ? result.receipt.state.name
        : '${result.receipt.state.name}: $reason';
    return NetPilotControlV1Exception(
      'profile file request ended as $suffix',
    );
  }

  NetPilotDiagnosticsExportException _diagnosticsExportTerminalException(
    ControlV1DiagnosticsExportReceiptView receipt,
  ) {
    final error = receipt.terminalError;
    if (error != null) {
      return NetPilotDiagnosticsExportException.fromControl(
        NetPilotControlV1Exception.withFieldViolations(
          error.message,
          code: error.code,
          origin: error.origin,
          retryable: error.retryable,
          activityRequestBrokerCode: error.metadata['broker_code'],
          fieldViolations: {
            for (final violation in error.fieldViolations)
              violation.field_1: violation.description,
          },
        ),
      );
    }
    return NetPilotDiagnosticsExportException(
      reason: receipt.state == ControlV1ActivityRequestState.expired
          ? DiagnosticsExportFailureReason.expired
          : DiagnosticsExportFailureReason.outcomeUnknown,
      message: 'diagnostics export ended as ${receipt.state.name}',
      code: receipt.state == ControlV1ActivityRequestState.expired
          ? common.ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED
          : null,
    );
  }

  NetPilotControlV1Exception _activityRequestTerminalException(
    ControlV1ActivityRequestReceiptView receipt, {
    required String operation,
    String? cancellationReason,
  }) {
    final error = receipt.terminalError;
    if (error != null) {
      return NetPilotControlV1Exception.withFieldViolations(
        error.message,
        code: error.code,
        origin: error.origin,
        retryable: error.retryable,
        fieldViolations: {
          for (final violation in error.fieldViolations)
            violation.field_1: violation.description,
        },
      );
    }
    final suffix = cancellationReason == null
        ? receipt.state.name
        : '${receipt.state.name}: $cancellationReason';
    return NetPilotControlV1Exception('$operation ended as $suffix');
  }

  String _newActivityRequestNonce() {
    while (true) {
      final value = List.generate(
        8,
        (_) => _random.nextInt(0x10000).toRadixString(16).padLeft(4, '0'),
        growable: false,
      ).join();
      if (value != '00000000000000000000000000000000') return value;
    }
  }

  @override
  Future<TunnelStatusView> getTunnelStatus() async {
    final response = await _execute(
      common.Operation.OPERATION_GET_TUNNEL_STATUS,
      control.ExecuteRequest(getTunnelStatus: reads.TunnelStatusRequest()),
      control.ExecuteResponse_Result.getTunnelStatus,
    );
    return controlV1TunnelStatusView(response.getTunnelStatus);
  }

  @override
  Future<HostSnapshotView> getHostSnapshot() async {
    final response = await _execute(
      common.Operation.OPERATION_GET_HOST_SNAPSHOT,
      control.ExecuteRequest(getHostSnapshot: reads.HostSnapshotRequest()),
      control.ExecuteResponse_Result.getHostSnapshot,
    );
    return _hostSnapshotView(response.getHostSnapshot);
  }

  HostSnapshotView _hostSnapshotView(reads.HostSnapshotResponse response) {
    if (!response.hasDurable() || !response.hasRuntime()) {
      throw const NetPilotControlV1Exception(
        'Host snapshot omitted its durable or runtime section',
      );
    }
    final durable = response.durable;
    if (!durable.hasHostStateVersion() ||
        !durable.hasPreferences() ||
        !durable.hasTunnelLifecycle() ||
        durable.nonterminalPublicCommands.length > 256 ||
        durable.dedupeFloorUnixMs <= Int64.ZERO ||
        durable.capturedUnixMs <= Int64.ZERO) {
      throw const NetPilotControlV1Exception(
        'Host durable snapshot omitted bounded authority metadata',
      );
    }

    final hostStateVersion =
        controlV1HostStateVersionView(durable.hostStateVersion);
    final preferences = controlV1UiPreferencesMessageView(durable.preferences);
    final tunnel = controlV1TunnelStatusView(
      reads.TunnelStatusResponse(
        lifecycle: durable.tunnelLifecycle,
        runtime: response.runtime,
      ),
    );
    if (tunnel.lifecycle.hostStateVersion != hostStateVersion) {
      throw const NetPilotControlV1Exception(
        'Host snapshot lifecycle does not match its root authority version',
      );
    }

    final logicalIds = <String>{};
    int? previousCreatedUnixMs;
    String? previousLogicalId;
    final commands = <HostCommandReceiptView>[];
    for (final value in durable.nonterminalPublicCommands) {
      final command = _hostCommandReceiptView(
        value,
        allowReplayed: false,
      );
      final createdUnixMs = command.handle.createdUnixMs;
      final logicalId = command.handle.logicalId;
      if (!_hostMutationOperations.contains(command.handle.operation) ||
          !_hostSnapshotCommandStates.contains(command.state) ||
          command.hostStateVersion != hostStateVersion ||
          !logicalIds.add(logicalId) ||
          previousCreatedUnixMs != null &&
              (createdUnixMs > previousCreatedUnixMs ||
                  createdUnixMs == previousCreatedUnixMs &&
                      logicalId.compareTo(previousLogicalId!) <= 0)) {
        throw const NetPilotControlV1Exception(
          'Host command inventory is not one ordered authority snapshot',
        );
      }
      previousCreatedUnixMs = createdUnixMs;
      previousLogicalId = logicalId;
      commands.add(command);
    }

    return HostSnapshotView(
      durable: HostDurableSnapshotView(
        hostStateVersion: hostStateVersion,
        preferences: preferences,
        tunnelLifecycle: tunnel.lifecycle,
        nonterminalPublicCommands: commands,
        dedupeFloorUnixMs: durable.dedupeFloorUnixMs.toInt(),
        capturedUnixMs: durable.capturedUnixMs.toInt(),
      ),
      runtime: tunnel.runtime,
    );
  }

  @override
  Future<HostDiagnosticsView> getHostDiagnostics() async {
    final response = await _execute(
      common.Operation.OPERATION_GET_HOST_DIAGNOSTICS,
      control.ExecuteRequest(
        getHostDiagnostics: reads.HostDiagnosticsRequest(),
      ),
      control.ExecuteResponse_Result.getHostDiagnostics,
    );
    return controlV1HostDiagnosticsView(response.getHostDiagnostics);
  }

  @override
  Future<RuntimeConfigView> getRuntimeConfig(
    String profileId, {
    required int observationLimit,
    required int metricSampleLimit,
    required int changeHistoryLimit,
  }) async {
    _validateProfileId(profileId);
    _validateRuntimeReadLimit(
      observationLimit,
      _runtimeObservationLimit,
      'observation limit',
    );
    _validateRuntimeReadLimit(
      metricSampleLimit,
      _runtimeMetricSampleLimit,
      'metric sample limit',
    );
    _validateRuntimeReadLimit(
      changeHistoryLimit,
      _runtimeChangeHistoryLimit,
      'change history limit',
    );
    final response = await _execute(
      common.Operation.OPERATION_GET_RUNTIME_CONFIG,
      control.ExecuteRequest(
        getRuntimeConfig: reads.RuntimeConfigRequest(
          profileId: profileId,
          observationLimit: observationLimit,
          metricSampleLimit: metricSampleLimit,
          changeHistoryLimit: changeHistoryLimit,
        ),
      ),
      control.ExecuteResponse_Result.getRuntimeConfig,
    );
    final config = controlV1RuntimeConfigView(response.getRuntimeConfig);
    if (config.profileId != profileId ||
        config.observations.length > observationLimit ||
        config.metricSamples.length > metricSampleLimit ||
        config.changeHistory.length > changeHistoryLimit) {
      throw const NetPilotControlV1Exception(
        'runtime config response does not match the bounded typed request',
      );
    }
    return config;
  }

  @override
  Future<RuntimeObservationSnapshotView> getRuntimeObservationSnapshot(
    RuntimeEvidenceOwner owner, {
    required CoreStateVersionView minimumStateVersion,
    int pageSize = 32,
  }) async {
    _validateProfileId(owner.profileId);
    if (pageSize <= 0 || pageSize > 32) {
      throw const NetPilotControlV1Exception(
        'runtime observation page size is outside its bounds',
      );
    }
    if (owner.artifact.smartRouting == null) {
      throw const NetPilotControlV1Exception(
        'runtime observation owner omitted smart-routing presence',
      );
    }

    final ownerProto = _runtimeEvidenceOwnerProto(owner);
    var pageRequest = control.ListRuntimeObservationsRequest(
      start: control.ListRuntimeObservationsStart(
        owner: ownerProto,
        pageSize: pageSize,
        minimumStateVersion: common.StateVersion(
          lineage: minimumStateVersion.lineage,
          generation: Int64(minimumStateVersion.generation),
        ),
      ),
    );
    final observations = <RuntimeObservationView>[];
    final identities = <String>{};
    final seenTokens = <String>{};
    CoreStateVersionView? snapshotStateVersion;
    String? snapshotId;
    int? snapshotAt;
    int? sourceTotal;
    int? matchedTotal;
    bool? retentionSaturated;
    RuntimeObservationView? previousObservation;
    var pageCount = 0;

    while (true) {
      pageCount++;
      if (pageCount > 64) {
        throw const NetPilotControlV1Exception(
          'runtime observation pagination exceeded its page bound',
        );
      }
      final envelope = await _execute(
        common.Operation.OPERATION_LIST_RUNTIME_OBSERVATIONS,
        control.ExecuteRequest(listRuntimeObservations: pageRequest),
        control.ExecuteResponse_Result.listRuntimeObservations,
      );
      final page = envelope.listRuntimeObservations;
      final pageOwner = controlV1RuntimeEvidenceOwnerView(page.owner);
      final pageStateVersion = controlV1StateVersionView(page.stateVersion);
      if (pageOwner != owner ||
          !RegExp(r'^ros1_[A-Za-z0-9_-]{32}$').hasMatch(page.snapshotId) ||
          page.snapshotUnixMs.toInt() <= 0 ||
          page.matchedTotal > page.sourceTotal ||
          page.observations.length > page.matchedTotal ||
          page.observations.length > pageSize ||
          !pageStateVersion.covers(minimumStateVersion)) {
        throw const NetPilotControlV1Exception(
          'runtime observation page metadata is inconsistent',
        );
      }

      snapshotStateVersion ??= pageStateVersion;
      snapshotId ??= page.snapshotId;
      snapshotAt ??= page.snapshotUnixMs.toInt();
      sourceTotal ??= page.sourceTotal;
      matchedTotal ??= page.matchedTotal;
      retentionSaturated ??= page.sourceRetentionSaturated;
      if (snapshotStateVersion != pageStateVersion ||
          snapshotId != page.snapshotId ||
          snapshotAt != page.snapshotUnixMs.toInt() ||
          sourceTotal != page.sourceTotal ||
          matchedTotal != page.matchedTotal ||
          retentionSaturated != page.sourceRetentionSaturated) {
        throw const NetPilotControlV1Exception(
          'runtime observation snapshot changed between pages',
        );
      }

      for (final raw in page.observations) {
        final observation = controlV1RuntimeObservationView(raw);
        if (observation.profileId != owner.profileId ||
            observation.provenance?.owner != owner) {
          throw const NetPilotControlV1Exception(
            'runtime observation page contains another owner',
          );
        }
        final identity = _runtimeObservationIdentity(observation);
        if (!identities.add(identity)) {
          throw const NetPilotControlV1Exception(
            'runtime observation snapshot contains duplicate records',
          );
        }
        if (previousObservation != null &&
            _compareRuntimeObservations(
                  previousObservation,
                  observation,
                ) >
                0) {
          throw const NetPilotControlV1Exception(
            'runtime observation snapshot ordering is inconsistent',
          );
        }
        observations.add(observation);
        previousObservation = observation;
      }
      if (observations.length > matchedTotal) {
        throw const NetPilotControlV1Exception(
          'runtime observation snapshot exceeded its declared total',
        );
      }

      final nextToken = page.nextPageToken;
      if (nextToken.isEmpty) {
        if (observations.length != matchedTotal) {
          throw const NetPilotControlV1Exception(
            'runtime observation snapshot ended before its declared total',
          );
        }
        break;
      }
      if (!RegExp(r'^roc1_[A-Za-z0-9_-]{32}$').hasMatch(nextToken) ||
          page.observations.isEmpty ||
          !seenTokens.add(nextToken)) {
        throw const NetPilotControlV1Exception(
          'runtime observation continuation is invalid or cyclic',
        );
      }
      pageRequest = control.ListRuntimeObservationsRequest(
        pageToken: nextToken,
      );
    }

    final coverage = RuntimeObservationCoverageView.exactOwnerSnapshot(
      owner: owner,
      returnedCount: observations.length,
      sourceTotal: sourceTotal,
      matchedRetainedTotal: matchedTotal,
      drainComplete: true,
      retentionSaturated: retentionSaturated,
      snapshotStateVersion: snapshotStateVersion,
      snapshotId: snapshotId,
      snapshotAt: snapshotAt,
      pageCount: pageCount,
    );
    return RuntimeObservationSnapshotView(
      owner: owner,
      observations: observations,
      coverage: coverage,
    );
  }

  @override
  Future<RuntimeMetricSampleSnapshotView> getRuntimeMetricSampleSnapshot(
    RuntimeEvidenceOwner owner, {
    required CoreStateVersionView minimumStateVersion,
    int pageSize = 32,
  }) async {
    _validateProfileId(owner.profileId);
    if (pageSize <= 0 || pageSize > 32) {
      throw const NetPilotControlV1Exception(
        'runtime metric-sample page size is outside its bounds',
      );
    }
    if (owner.artifact.smartRouting == null) {
      throw const NetPilotControlV1Exception(
        'runtime metric-sample owner omitted smart-routing presence',
      );
    }

    var pageRequest = control.ListRuntimeMetricSamplesRequest(
      start: control.ListRuntimeMetricSamplesStart(
        owner: _runtimeEvidenceOwnerProto(owner),
        pageSize: pageSize,
        minimumStateVersion: common.StateVersion(
          lineage: minimumStateVersion.lineage,
          generation: Int64(minimumStateVersion.generation),
        ),
      ),
    );
    final samples = <MetricSampleView>[];
    final identities = <String>{};
    final seenTokens = <String>{};
    CoreStateVersionView? snapshotStateVersion;
    String? snapshotId;
    int? snapshotAt;
    int? sourceTotal;
    int? matchedTotal;
    bool? retentionSaturated;
    MetricSampleView? previousSample;
    var pageCount = 0;

    while (true) {
      pageCount++;
      if (pageCount > 64) {
        throw const NetPilotControlV1Exception(
          'runtime metric-sample pagination exceeded its page bound',
        );
      }
      final envelope = await _execute(
        common.Operation.OPERATION_LIST_RUNTIME_METRIC_SAMPLES,
        control.ExecuteRequest(listRuntimeMetricSamples: pageRequest),
        control.ExecuteResponse_Result.listRuntimeMetricSamples,
      );
      final page = envelope.listRuntimeMetricSamples;
      final pageOwner = controlV1RuntimeEvidenceOwnerView(page.owner);
      final pageStateVersion = controlV1StateVersionView(page.stateVersion);
      if (pageOwner != owner ||
          !RegExp(r'^rms1_[A-Za-z0-9_-]{32}$').hasMatch(page.snapshotId) ||
          page.snapshotUnixMs.toInt() <= 0 ||
          page.matchedTotal > page.sourceTotal ||
          page.samples.length > page.matchedTotal ||
          page.samples.length > pageSize ||
          !pageStateVersion.covers(minimumStateVersion)) {
        throw const NetPilotControlV1Exception(
          'runtime metric-sample page metadata is inconsistent',
        );
      }

      snapshotStateVersion ??= pageStateVersion;
      snapshotId ??= page.snapshotId;
      snapshotAt ??= page.snapshotUnixMs.toInt();
      sourceTotal ??= page.sourceTotal;
      matchedTotal ??= page.matchedTotal;
      retentionSaturated ??= page.sourceRetentionSaturated;
      if (snapshotStateVersion != pageStateVersion ||
          snapshotId != page.snapshotId ||
          snapshotAt != page.snapshotUnixMs.toInt() ||
          sourceTotal != page.sourceTotal ||
          matchedTotal != page.matchedTotal ||
          retentionSaturated != page.sourceRetentionSaturated) {
        throw const NetPilotControlV1Exception(
          'runtime metric-sample snapshot changed between pages',
        );
      }

      for (final raw in page.samples) {
        final sample = controlV1MetricSampleView(raw);
        if (sample.id.isEmpty ||
            sample.profileId != owner.profileId ||
            sample.provenance?.owner != owner) {
          throw const NetPilotControlV1Exception(
            'runtime metric-sample page contains another owner',
          );
        }
        final identity = _runtimeMetricSampleIdentity(sample);
        if (!identities.add(identity)) {
          throw const NetPilotControlV1Exception(
            'runtime metric-sample snapshot contains duplicate records',
          );
        }
        if (previousSample != null &&
            _compareRuntimeMetricSamples(previousSample, sample) > 0) {
          throw const NetPilotControlV1Exception(
            'runtime metric-sample snapshot ordering is inconsistent',
          );
        }
        samples.add(sample);
        previousSample = sample;
      }
      if (samples.length > matchedTotal) {
        throw const NetPilotControlV1Exception(
          'runtime metric-sample snapshot exceeded its declared total',
        );
      }

      final nextToken = page.nextPageToken;
      if (nextToken.isEmpty) {
        if (samples.length != matchedTotal) {
          throw const NetPilotControlV1Exception(
            'runtime metric-sample snapshot ended before its declared total',
          );
        }
        break;
      }
      if (!RegExp(r'^rmc1_[A-Za-z0-9_-]{32}$').hasMatch(nextToken) ||
          page.samples.isEmpty ||
          !seenTokens.add(nextToken)) {
        throw const NetPilotControlV1Exception(
          'runtime metric-sample continuation is invalid or cyclic',
        );
      }
      pageRequest = control.ListRuntimeMetricSamplesRequest(
        pageToken: nextToken,
      );
    }

    final coverage = RuntimeMetricSampleCoverageView.exactOwnerSnapshot(
      owner: owner,
      returnedCount: samples.length,
      sourceTotal: sourceTotal,
      matchedRetainedTotal: matchedTotal,
      drainComplete: true,
      retentionSaturated: retentionSaturated,
      snapshotStateVersion: snapshotStateVersion,
      snapshotId: snapshotId,
      snapshotAt: snapshotAt,
      pageCount: pageCount,
    );
    return RuntimeMetricSampleSnapshotView(
      owner: owner,
      samples: samples,
      coverage: coverage,
    );
  }

  @override
  Future<RuntimeChangeSnapshotView> getRuntimeChangeSnapshot(
    String profileId, {
    required CoreStateVersionView minimumStateVersion,
    int pageSize = 32,
  }) async {
    _validateProfileId(profileId);
    if (pageSize <= 0 || pageSize > 32) {
      throw const NetPilotControlV1Exception(
        'runtime-change page size is outside its bounds',
      );
    }

    var pageRequest = control.ListRuntimeChangesRequest(
      start: control.ListRuntimeChangesStart(
        profileId: profileId,
        pageSize: pageSize,
        minimumStateVersion: common.StateVersion(
          lineage: minimumStateVersion.lineage,
          generation: Int64(minimumStateVersion.generation),
        ),
      ),
    );
    final changes = <RuntimeChangeView>[];
    final identities = <String>{};
    final seenTokens = <String>{};
    CoreStateVersionView? snapshotStateVersion;
    String? snapshotId;
    int? snapshotAt;
    int? sourceTotal;
    bool? retentionSaturated;
    RuntimeChangeView? previousChange;
    var pageCount = 0;

    while (true) {
      pageCount++;
      if (pageCount > 64) {
        throw const NetPilotControlV1Exception(
          'runtime-change pagination exceeded its page bound',
        );
      }
      final envelope = await _execute(
        common.Operation.OPERATION_LIST_RUNTIME_CHANGES,
        control.ExecuteRequest(listRuntimeChanges: pageRequest),
        control.ExecuteResponse_Result.listRuntimeChanges,
      );
      final page = envelope.listRuntimeChanges;
      final pageStateVersion = controlV1StateVersionView(page.stateVersion);
      if (page.profileId != profileId ||
          !RegExp(r'^rcs1_[A-Za-z0-9_-]{32}$').hasMatch(page.snapshotId) ||
          page.snapshotUnixMs.toInt() <= 0 ||
          page.changes.length > page.sourceTotal ||
          page.changes.length > pageSize ||
          !pageStateVersion.covers(minimumStateVersion)) {
        throw const NetPilotControlV1Exception(
          'runtime-change page metadata is inconsistent',
        );
      }

      snapshotStateVersion ??= pageStateVersion;
      snapshotId ??= page.snapshotId;
      snapshotAt ??= page.snapshotUnixMs.toInt();
      sourceTotal ??= page.sourceTotal;
      retentionSaturated ??= page.sourceRetentionSaturated;
      if (snapshotStateVersion != pageStateVersion ||
          snapshotId != page.snapshotId ||
          snapshotAt != page.snapshotUnixMs.toInt() ||
          sourceTotal != page.sourceTotal ||
          retentionSaturated != page.sourceRetentionSaturated) {
        throw const NetPilotControlV1Exception(
          'runtime-change snapshot changed between pages',
        );
      }

      for (final raw in page.changes) {
        final change = controlV1RuntimeChangeView(raw);
        if (change.id.isEmpty || change.profileId != profileId) {
          throw const NetPilotControlV1Exception(
            'runtime-change page contains another profile',
          );
        }
        if (!identities.add(change.id)) {
          throw const NetPilotControlV1Exception(
            'runtime-change snapshot contains duplicate records',
          );
        }
        if (previousChange != null &&
            _compareRuntimeChanges(previousChange, change) > 0) {
          throw const NetPilotControlV1Exception(
            'runtime-change snapshot ordering is inconsistent',
          );
        }
        changes.add(change);
        previousChange = change;
      }
      if (changes.length > sourceTotal) {
        throw const NetPilotControlV1Exception(
          'runtime-change snapshot exceeded its declared total',
        );
      }

      final nextToken = page.nextPageToken;
      if (nextToken.isEmpty) {
        if (changes.length != sourceTotal) {
          throw const NetPilotControlV1Exception(
            'runtime-change snapshot ended before its declared total',
          );
        }
        break;
      }
      if (!RegExp(r'^rcc1_[A-Za-z0-9_-]{32}$').hasMatch(nextToken) ||
          page.changes.isEmpty ||
          !seenTokens.add(nextToken)) {
        throw const NetPilotControlV1Exception(
          'runtime-change continuation is invalid or cyclic',
        );
      }
      pageRequest = control.ListRuntimeChangesRequest(pageToken: nextToken);
    }

    final coverage = RuntimeChangeCoverageView.exactProfileSnapshot(
      profileId: profileId,
      returnedCount: changes.length,
      sourceTotal: sourceTotal,
      drainComplete: true,
      retentionSaturated: retentionSaturated,
      snapshotStateVersion: snapshotStateVersion,
      snapshotId: snapshotId,
      snapshotAt: snapshotAt,
      pageCount: pageCount,
    );
    return RuntimeChangeSnapshotView(
      profileId: profileId,
      changes: changes,
      coverage: coverage,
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
    return ControlV1PathProbeAdapter(_executePathProbe).probe(
      profileId: profileId,
      url: url,
      timeoutMs: timeoutMs,
      expected: expected,
      recordSamples: recordSamples,
      maxPaths: maxPaths,
    );
  }

  Future<reads.ProbePathsResponse> _executePathProbe(
    reads.ProbePathsRequest request,
  ) async {
    final response = await _execute(
      common.Operation.OPERATION_PROBE_PATHS,
      control.ExecuteRequest(probePaths: request),
      control.ExecuteResponse_Result.probePaths,
      timeout: controlV1PathProbeTimeout(request.timeoutMs, request.maxPaths),
    );
    return response.probePaths;
  }

  @override
  Future<CompileResultView> prepareTunnelArtifact(
    String profileId, {
    required CoreStateVersionView minimumStateVersion,
    required bool smartRouting,
  }) async {
    _validateProfileId(profileId);
    if (minimumStateVersion.generation > _maxInt64) {
      throw const NetPilotControlV1Exception(
        'minimum Core StateVersion cannot fit the transport',
      );
    }
    final negotiated = await _ensureNegotiated();
    final hostExecutionCapability =
        negotiated.tunnelArtifactHostExecutionCapability.clone();
    final response = await _execute(
      common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT,
      control.ExecuteRequest(
        prepareTunnelArtifact: reads.PrepareTunnelArtifactRequest(
          profileId: profileId,
          minimumStateVersion: common.StateVersion(
            lineage: minimumStateVersion.lineage,
            generation: Int64(minimumStateVersion.generation),
          ),
          target: reads.TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO,
          smartRouting: smartRouting,
          hostExecutionCapability: hostExecutionCapability,
        ),
      ),
      control.ExecuteResponse_Result.prepareTunnelArtifact,
    );
    final artifact = response.prepareTunnelArtifact;
    if (artifact.profileId != profileId ||
        artifact.target !=
            reads.TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO ||
        !artifact.hasSourceStateVersion() ||
        !artifact.hasHostExecutionCapability() ||
        !equalTunnelArtifactHostExecutionCapabilities(
          hostExecutionCapability,
          artifact.hostExecutionCapability,
        )) {
      throw const NetPilotControlV1Exception(
        'tunnel artifact response does not match its typed request',
      );
    }
    final source = controlV1StateVersionView(artifact.sourceStateVersion);
    final digest = sha256.convert(utf8.encode(artifact.configYaml)).toString();
    if (!source.covers(minimumStateVersion) ||
        artifact.configYaml.isEmpty ||
        artifact.configHash != digest) {
      throw const NetPilotControlV1Exception(
        'tunnel artifact response has invalid snapshot evidence',
      );
    }
    return controlV1TunnelArtifactCompileResult(artifact);
  }

  @override
  Future<ProfileArtifactPreviewView> previewProfileArtifact(
    String content, {
    required String sourceName,
    required CoreStateVersionView minimumStateVersion,
    required bool smartRouting,
    String? expectedPolicySha256,
    String? baseProfileId,
    String? expectedBaseProfileContentSha256,
  }) async {
    _validateProfileContent(sourceName, content);
    final lease = await putProfileContent(content);
    try {
      return await previewStagedProfileArtifact(
        lease,
        sourceName: sourceName,
        minimumStateVersion: minimumStateVersion,
        smartRouting: smartRouting,
        expectedPolicySha256: expectedPolicySha256,
        baseProfileId: baseProfileId,
        expectedBaseProfileContentSha256: expectedBaseProfileContentSha256,
      );
    } finally {
      try {
        await releaseProfileContent(lease);
      } catch (_) {
        // Preview is a pure read. Best-effort lease cleanup must never replace
        // either its validated result or its primary failure.
      }
    }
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
    _validateProfileSourceName(sourceName);
    _validateProfileContentLease(contentLease);
    _validateProfileArtifactPreviewBase(
      baseProfileId: baseProfileId,
      expectedBaseProfileContentSha256: expectedBaseProfileContentSha256,
    );
    if (minimumStateVersion.generation > _maxInt64) {
      throw const NetPilotControlV1Exception(
        'minimum Core StateVersion cannot fit the transport',
      );
    }

    final negotiated = await _ensureNegotiated();
    final hostExecutionCapability =
        negotiated.tunnelArtifactHostExecutionCapability.clone();
    final request = reads.PreviewProfileArtifactRequest(
      sourceName: sourceName,
      contentDescriptor:
          _profileContentDescriptorProto(contentLease.descriptor),
      minimumStateVersion: common.StateVersion(
        lineage: minimumStateVersion.lineage,
        generation: Int64(minimumStateVersion.generation),
      ),
      target: reads.TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO,
      smartRouting: expectedPolicySha256 == null ? smartRouting : null,
      expectedPolicySha256: expectedPolicySha256,
      hostExecutionCapability: hostExecutionCapability,
    );
    if (baseProfileId != null) {
      request
        ..baseProfileId = baseProfileId
        ..expectedBaseProfileContentSha256 = expectedBaseProfileContentSha256!;
    }

    final response = await _execute(
      common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT,
      control.ExecuteRequest(previewProfileArtifact: request),
      control.ExecuteResponse_Result.previewProfileArtifact,
      profileContentLease: contentLease,
    );
    final artifact = response.previewProfileArtifact;
    final responseHasBase = artifact.hasBaseProfileId();
    final expectedHasBase = baseProfileId != null;
    if (!artifact.hasContentDescriptor() ||
        !artifact.contentDescriptor.hasContentSizeBytes() ||
        artifact.contentDescriptor.contentSizeBytes.toInt() !=
            contentLease.descriptor.contentSizeBytes ||
        !artifact.contentDescriptor.hasContentSha256() ||
        artifact.contentDescriptor.contentSha256 !=
            contentLease.descriptor.contentSha256 ||
        responseHasBase != expectedHasBase ||
        (expectedHasBase && artifact.baseProfileId != baseProfileId) ||
        !artifact.hasSourceStateVersion() ||
        artifact.target !=
            reads.TunnelArtifactTarget.TUNNEL_ARTIFACT_TARGET_MIHOMO ||
        artifact.validUntilUnixSeconds.toInt() < 0 ||
        !artifact.hasHostExecutionCapability() ||
        !equalTunnelArtifactHostExecutionCapabilities(
          hostExecutionCapability,
          artifact.hostExecutionCapability,
        )) {
      throw const NetPilotControlV1Exception(
        'profile artifact preview does not match its typed request',
      );
    }
    if (expectedPolicySha256 != null) {
      if (!artifact.hasRoutingPolicyEvidence() ||
          !artifact.hasRoutingPolicyImpact() ||
          artifact.routingPolicyEvidence.policySha256 != expectedPolicySha256) {
        throw const NetPilotControlV1Exception(
          'profile artifact preview routing-policy evidence is inconsistent',
        );
      }
    } else if (artifact.hasRoutingPolicyEvidence() ||
        artifact.hasRoutingPolicyImpact()) {
      throw const NetPilotControlV1Exception(
        'legacy profile artifact preview returned authoritative policy evidence',
      );
    }
    final source = controlV1StateVersionView(artifact.sourceStateVersion);
    final digest = sha256.convert(utf8.encode(artifact.configYaml)).toString();
    if (!source.covers(minimumStateVersion) ||
        artifact.configYaml.isEmpty ||
        artifact.configHash != digest) {
      throw const NetPilotControlV1Exception(
        'profile artifact preview has invalid snapshot evidence',
      );
    }
    final result = controlV1ProfileArtifactPreviewCompileResult(artifact);
    final policyImpact = artifact.hasRoutingPolicyImpact()
        ? controlV1RoutingPolicyImpactView(artifact.routingPolicyImpact)
        : null;
    if (policyImpact != null &&
        (policyImpact.oldPolicySha256 != expectedPolicySha256 ||
            policyImpact.newProfileContentSha256 !=
                contentLease.descriptor.contentSha256 ||
            policyImpact.oldProfileContentSha256 !=
                expectedBaseProfileContentSha256)) {
      throw const NetPilotControlV1Exception(
        'profile artifact preview routing-policy impact has stale ownership',
      );
    }
    return ProfileArtifactPreviewView(
      contentDescriptor: contentLease.descriptor,
      baseProfileId: baseProfileId,
      sourceStateVersion: source,
      validUntilUnixSeconds: artifact.validUntilUnixSeconds.toInt(),
      result: result,
      routingPolicyImpact: policyImpact,
    );
  }

  @override
  Future<SelectorGroupSelectionCommit> setSelectorGroupSelection(
    String profileId, {
    required String expectedConfigurationRevision,
    required BigInt expectedControlRevision,
    required SelectorGroupSelectionAction action,
    bool? closeExistingConnections,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateProfileId(profileId);
    final command = controlV1SelectorGroupSelectionRequest(
      profileId: profileId,
      expectedConfigurationRevision: expectedConfigurationRevision,
      expectedControlRevision: expectedControlRevision,
      action: action,
      closeExistingConnections: closeExistingConnections,
    );
    late SelectorGroupSelectionCommit commit;
    await _execute(
      common.Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
      control.ExecuteRequest(setSelectorGroupSelection: command),
      control.ExecuteResponse_Result.setSelectorGroupSelection,
      mutation: true,
      resumeHandle: resumeHandle,
      validateMutationResult: (response) {
        commit = controlV1SelectorGroupSelectionCommit(
            response.setSelectorGroupSelection, command);
      },
    );
    return commit;
  }

  @override
  Future<LiveSelectorGroupsView> readLiveSelectorGroups(
      {String? profileId}) async {
    if (profileId != null && profileId.isNotEmpty) {
      _validateProfileId(profileId);
    }
    final response = await _execute(
      common.Operation.OPERATION_READ_LIVE_SELECTOR_GROUPS,
      control.ExecuteRequest(
        readLiveSelectorGroups:
            control.ReadLiveSelectorGroupsRequest(profileId: profileId),
      ),
      control.ExecuteResponse_Result.readLiveSelectorGroups,
    );
    final snapshot = response.readLiveSelectorGroups;
    Never invalid() => throw const NetPilotControlV1Exception(
        'live selector response has invalid owner or membership');
    if (!snapshot.tunnelRunning) {
      if (snapshot.ownerEpoch.isNotEmpty ||
          snapshot.proxyRevision != Int64.ZERO ||
          snapshot.groups.isNotEmpty) {
        invalid();
      }
      return LiveSelectorGroupsView.stopped();
    }
    final epoch = RegExp(r'^rm1:(?!0{32}:)[0-9a-f]{32}:([1-9][0-9]{0,18})$')
        .firstMatch(snapshot.ownerEpoch);
    if (epoch == null ||
        int.tryParse(epoch.group(1)!) == null ||
        snapshot.proxyRevision == Int64.ZERO) {
      invalid();
    }
    final groups = <String, LiveSelectorGroupView>{};
    final names = <String>{};
    for (final group in snapshot.groups) {
      final members = group.effectiveMembers;
      final unique = members.toSet();
      if (group.groupName.trim().isEmpty ||
          !names.add(group.groupName) ||
          group.now.trim().isEmpty ||
          members.isEmpty ||
          members.length > 512 ||
          unique.length != members.length ||
          members.any((member) => member.trim().isEmpty) ||
          (!unique.contains(group.now) && members.length != 512) ||
          (group.implicitGlobal && group.groupName != 'GLOBAL') ||
          group.memberLatencyMs.entries.any((delay) =>
              !unique.contains(delay.key) ||
              delay.value < 1 ||
              delay.value > 65535)) {
        invalid();
      }
      if (group.implicitGlobal) continue;
      groups[group.groupName] = LiveSelectorGroupView(
        name: group.groupName,
        now: group.now,
        defaultSelected: group.defaultSelected,
        effectiveMembers: members,
        usesProvider: group.usesProvider,
        memberLatencyMs: group.memberLatencyMs,
      );
    }
    return LiveSelectorGroupsView(
      tunnelRunning: true,
      ownerEpoch: snapshot.ownerEpoch,
      proxyRevision: BigInt.parse(snapshot.proxyRevision.toStringUnsigned()),
      groups: groups,
    );
  }

  @override
  Future<RuntimeMutationCommit> upsertRuntimePolicy(
    String profileId,
    RuntimePolicyView policy, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateProfileId(profileId);
    final response = await _execute(
      common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
      control.ExecuteRequest(
        upsertRuntimePolicy: reads.UpsertRuntimePolicyRequest(
          profileId: profileId,
          policy: _runtimePolicyCommand(policy),
        ),
      ),
      control.ExecuteResponse_Result.upsertRuntimePolicy,
      mutation: true,
      resumeHandle: resumeHandle,
      validateMutationResult: (response) {
        _validateRuntimeMutationResponse(
          response.upsertRuntimePolicy,
          expectedProfileId: profileId,
        );
      },
    );
    return _runtimeMutationCommit(
      response.upsertRuntimePolicy,
      expectedProfileId: profileId,
    );
  }

  @override
  Future<RuntimeMutationCommit> selectBuiltInPolicy(
    String profileId,
    BuiltInPolicyRefView ref, {
    required String expectedProfileContentSha256,
    required String expectedCurrentPolicySha256,
    PathRefView? selectedProxyPath,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateProfileId(profileId);
    if (!RegExp(r'^[a-z][a-z0-9-]{0,63}$').hasMatch(ref.id) ||
        ref.version <= 0 ||
        !_profileContentSha256Pattern.hasMatch(expectedProfileContentSha256) ||
        !_payloadFingerprintPattern.hasMatch(expectedCurrentPolicySha256)) {
      throw const NetPilotControlV1Exception(
        'built-in policy selection fence is invalid',
      );
    }
    final response = await _execute(
      common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
      control.ExecuteRequest(
        upsertRuntimePolicy: reads.UpsertRuntimePolicyRequest(
          profileId: profileId,
          builtIn: reads.SelectBuiltInPolicyCommand(
            ref: reads.BuiltInPolicyRef(id: ref.id, version: ref.version),
            selectedProxyPath: selectedProxyPath == null
                ? null
                : _runtimePathRef(selectedProxyPath),
            expectedProfileContentSha256: expectedProfileContentSha256,
            expectedCurrentPolicySha256: expectedCurrentPolicySha256,
          ),
        ),
      ),
      control.ExecuteResponse_Result.upsertRuntimePolicy,
      mutation: true,
      resumeHandle: resumeHandle,
      validateMutationResult: (response) {
        _validateRuntimeMutationResponse(
          response.upsertRuntimePolicy,
          expectedProfileId: profileId,
        );
      },
    );
    return _runtimeMutationCommit(
      response.upsertRuntimePolicy,
      expectedProfileId: profileId,
    );
  }

  @override
  Future<RuntimeMutationCommit> upsertCustomRoutingPolicy(
    String profileId,
    RuntimePolicyView policy, {
    required bool dynamicRulesEnabled,
    required String expectedProfileContentSha256,
    required String expectedCurrentPolicySha256,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateProfileId(profileId);
    if (!_profileContentSha256Pattern.hasMatch(expectedProfileContentSha256) ||
        !_payloadFingerprintPattern.hasMatch(expectedCurrentPolicySha256)) {
      throw const NetPilotControlV1Exception(
        'custom routing-policy selection fence is invalid',
      );
    }
    final response = await _execute(
      common.Operation.OPERATION_UPSERT_RUNTIME_POLICY,
      control.ExecuteRequest(
        upsertRuntimePolicy: reads.UpsertRuntimePolicyRequest(
          profileId: profileId,
          custom: reads.UpsertCustomRoutingPolicyCommand(
            runtimePolicy: _runtimePolicyCommand(policy),
            dynamicRulesEnabled: dynamicRulesEnabled,
            expectedProfileContentSha256: expectedProfileContentSha256,
            expectedCurrentPolicySha256: expectedCurrentPolicySha256,
          ),
        ),
      ),
      control.ExecuteResponse_Result.upsertRuntimePolicy,
      mutation: true,
      resumeHandle: resumeHandle,
      validateMutationResult: (response) {
        _validateRuntimeMutationResponse(
          response.upsertRuntimePolicy,
          expectedProfileId: profileId,
        );
      },
    );
    return _runtimeMutationCommit(
      response.upsertRuntimePolicy,
      expectedProfileId: profileId,
    );
  }

  @override
  Future<RuntimeMutationCommit> upsertRuleOverlay(
    String profileId,
    RuleOverlayDraft draft, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateProfileId(profileId);
    final command = _ruleOverlayCommand(draft);
    final request = draft.id.isEmpty
        ? reads.UpsertRuleOverlayRequest(
            profileId: profileId,
            create_2: command,
            expectedConfigurationRevision:
                draft.expectedConfigurationRevision.isEmpty
                    ? null
                    : draft.expectedConfigurationRevision,
          )
        : reads.UpsertRuleOverlayRequest(
            profileId: profileId,
            expectedConfigurationRevision:
                draft.expectedConfigurationRevision.isEmpty
                    ? null
                    : draft.expectedConfigurationRevision,
            update: reads.UpdateRuleOverlayCommand(
              ruleId: draft.id,
              rule: command,
            ),
          );
    final response = await _execute(
      common.Operation.OPERATION_UPSERT_RULE_OVERLAY,
      control.ExecuteRequest(upsertRuleOverlay: request),
      control.ExecuteResponse_Result.upsertRuleOverlay,
      mutation: true,
      resumeHandle: resumeHandle,
      validateMutationResult: (response) {
        _validateRuntimeMutationResponse(
          response.upsertRuleOverlay,
          expectedProfileId: profileId,
        );
      },
    );
    return _runtimeMutationCommit(
      response.upsertRuleOverlay,
      expectedProfileId: profileId,
    );
  }

  @override
  Future<RuntimeMutationCommit> deleteRuleOverlay(
    String profileId,
    String ruleId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateProfileId(profileId);
    _validateRuntimeIdentifier(ruleId, 'rule ID');
    final response = await _execute(
      common.Operation.OPERATION_DELETE_RULE_OVERLAY,
      control.ExecuteRequest(
        deleteRuleOverlay: reads.DeleteRuleOverlayRequest(
          profileId: profileId,
          ruleId: ruleId,
        ),
      ),
      control.ExecuteResponse_Result.deleteRuleOverlay,
      mutation: true,
      resumeHandle: resumeHandle,
      validateMutationResult: (response) {
        _validateRuntimeMutationResponse(
          response.deleteRuleOverlay,
          expectedProfileId: profileId,
        );
      },
    );
    return _runtimeMutationCommit(
      response.deleteRuleOverlay,
      expectedProfileId: profileId,
    );
  }

  @override
  Future<RuntimeMutationCommit> clearDecisionCache(
    String profileId, {
    String? matchKind,
    String? matchValue,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateProfileId(profileId);
    final hasKind = matchKind != null && matchKind.isNotEmpty;
    final hasValue = matchValue != null;
    if (hasKind != hasValue) {
      throw const NetPilotControlV1Exception(
        'decision cache match kind and value must be provided together',
      );
    }
    final request = hasKind
        ? reads.ClearDecisionCacheRequest(
            profileId: profileId,
            match: reads.DecisionCacheMatch(
              matchKind: _runtimeMatchKind(matchKind),
              matchValue: matchValue,
            ),
          )
        : reads.ClearDecisionCacheRequest(
            profileId: profileId,
            all: reads.ClearAllDecisionCache(),
          );
    final response = await _execute(
      common.Operation.OPERATION_CLEAR_DECISION_CACHE,
      control.ExecuteRequest(clearDecisionCache: request),
      control.ExecuteResponse_Result.clearDecisionCache,
      mutation: true,
      resumeHandle: resumeHandle,
      validateMutationResult: (response) {
        _validateRuntimeMutationResponse(
          response.clearDecisionCache,
          expectedProfileId: profileId,
        );
      },
    );
    return _runtimeMutationCommit(
      response.clearDecisionCache,
      expectedProfileId: profileId,
    );
  }

  @override
  Future<RuntimeMutationCommit> restoreDecisionCache(
    String profileId,
    String runtimeChangeId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateProfileId(profileId);
    _validateRuntimeIdentifier(runtimeChangeId, 'runtime change ID');
    final response = await _execute(
      common.Operation.OPERATION_RESTORE_DECISION_CACHE,
      control.ExecuteRequest(
        restoreDecisionCache: reads.RestoreDecisionCacheRequest(
          profileId: profileId,
          runtimeChangeId: runtimeChangeId,
        ),
      ),
      control.ExecuteResponse_Result.restoreDecisionCache,
      mutation: true,
      resumeHandle: resumeHandle,
      validateMutationResult: (response) {
        _validateRuntimeMutationResponse(
          response.restoreDecisionCache,
          expectedProfileId: profileId,
        );
      },
    );
    return _runtimeMutationCommit(
      response.restoreDecisionCache,
      expectedProfileId: profileId,
    );
  }

  @override
  Future<RuntimeMutationCommit> clearRuntimeDiagnostics(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateProfileId(profileId);
    final response = await _execute(
      common.Operation.OPERATION_CLEAR_RUNTIME_DIAGNOSTICS,
      control.ExecuteRequest(
        clearRuntimeDiagnostics:
            reads.ClearRuntimeDiagnosticsRequest(profileId: profileId),
      ),
      control.ExecuteResponse_Result.clearRuntimeDiagnostics,
      mutation: true,
      resumeHandle: resumeHandle,
      validateMutationResult: (response) {
        _validateRuntimeMutationResponse(
          response.clearRuntimeDiagnostics,
          expectedProfileId: profileId,
        );
      },
    );
    return _runtimeMutationCommit(
      response.clearRuntimeDiagnostics,
      expectedProfileId: profileId,
    );
  }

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
    _validateUiTelemetryIdentity(sessionId, sequence, clientTimeMs);
    final unsignedValues = <String, int>{
      'event-loop lag': eventLoopLagMs,
      'maximum event-loop lag': maxEventLoopLagMs,
      'skipped heartbeat count': skippedCount,
      'frame count': frameCount,
      'slow frame count': frameSlowCount,
      'frozen frame count': frameFrozenCount,
      'maximum frame build duration': frameMaxBuildMs,
      'maximum frame raster duration': frameMaxRasterMs,
      'maximum frame total duration': frameMaxTotalMs,
      'pointer-down count': inputPointerDownCount,
      'pointer-up count': inputPointerUpCount,
      'pointer-cancel count': inputPointerCancelCount,
    };
    for (final entry in unsignedValues.entries) {
      _validateNonNegativeInt64(entry.value, entry.key);
    }
    for (final entry in <String, int>{
      'last slow frame timestamp': frameLastSlowAt,
      'last pointer-down timestamp': inputLastPointerDownAt,
      'last pointer-up timestamp': inputLastPointerUpAt,
      'last pointer-cancel timestamp': inputLastPointerCancelAt,
      'last pointer timestamp': inputLastPointerAt,
    }.entries) {
      _validateNonNegativeInt64(entry.value, entry.key);
    }
    if (tabIndex < 0 || tabIndex > 0x7fffffff) {
      throw const NetPilotControlV1Exception(
        'UI telemetry tab index is outside signed storage',
      );
    }
    final response = await _execute(
      common.Operation.OPERATION_REPORT_UI_HEARTBEAT,
      control.ExecuteRequest(
        reportUiHeartbeat: reads.ReportUiHeartbeatRequest(
          sessionId: sessionId,
          sequence: Int64(sequence),
          clientUnixMs: Int64(clientTimeMs),
          tabIndex: tabIndex,
          busy: busy,
          busyPhase: busyPhase,
          runtimeRefreshInProgress: runtimeRefreshInProgress,
          startupSelfTestInProgress: startupSelfTestInProgress,
          exportDiagnosticsInProgress: exportDiagnosticsInProgress,
          lifecycle: _uiLifecycleState(lifecycle),
          tunnelState: _uiTelemetryTunnelState(tunnelStatus),
          eventLoopLagMs: Int64(eventLoopLagMs),
          maxEventLoopLagMs: Int64(maxEventLoopLagMs),
          skippedCount: Int64(skippedCount),
          frameCount: Int64(frameCount),
          frameSlowCount: Int64(frameSlowCount),
          frameFrozenCount: Int64(frameFrozenCount),
          frameMaxBuildMs: Int64(frameMaxBuildMs),
          frameMaxRasterMs: Int64(frameMaxRasterMs),
          frameMaxTotalMs: Int64(frameMaxTotalMs),
          frameLastSlowUnixMs: Int64(frameLastSlowAt),
          inputPointerDownCount: Int64(inputPointerDownCount),
          inputPointerUpCount: Int64(inputPointerUpCount),
          inputPointerCancelCount: Int64(inputPointerCancelCount),
          inputLastPointerDownUnixMs: Int64(inputLastPointerDownAt),
          inputLastPointerUpUnixMs: Int64(inputLastPointerUpAt),
          inputLastPointerCancelUnixMs: Int64(inputLastPointerCancelAt),
          inputLastPointerUnixMs: Int64(inputLastPointerAt),
          inputLastPointerKind: _uiPointerEventKind(inputLastPointerKind),
          reason: reason,
        ),
      ),
      control.ExecuteResponse_Result.reportUiHeartbeat,
    );
    if (!response.reportUiHeartbeat.hasReceipt()) {
      throw const NetPilotControlV1Exception(
        'UI heartbeat response omitted its telemetry receipt',
      );
    }
    return _uiTelemetryReceipt(
      response.reportUiHeartbeat.receipt,
      expectedSessionId: sessionId,
      expectedSequence: sequence,
      sessionEnd: false,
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
    _validateUiTelemetryIdentity(sessionId, sequence, clientTimeMs);
    final response = await _execute(
      common.Operation.OPERATION_REPORT_UI_SESSION_END,
      control.ExecuteRequest(
        reportUiSessionEnd: reads.ReportUiSessionEndRequest(
          sessionId: sessionId,
          sequence: Int64(sequence),
          clientUnixMs: Int64(clientTimeMs),
          lifecycle: _uiLifecycleState(lifecycle),
          tunnelState: _uiTelemetryTunnelState(tunnelStatus),
          reason: reason,
        ),
      ),
      control.ExecuteResponse_Result.reportUiSessionEnd,
    );
    if (!response.reportUiSessionEnd.hasReceipt()) {
      throw const NetPilotControlV1Exception(
        'UI session-end response omitted its telemetry receipt',
      );
    }
    return _uiTelemetryReceipt(
      response.reportUiSessionEnd.receipt,
      expectedSessionId: sessionId,
      expectedSequence: sequence,
      sessionEnd: true,
    );
  }

  @override
  Future<ProfileView> importProfile(
    String content, {
    required String sourceName,
  }) async {
    _validateProfileContent(sourceName, content);
    final lease = await putProfileContent(content);
    try {
      return await importStagedProfile(
        lease,
        sourceName: sourceName,
      );
    } finally {
      try {
        await releaseProfileContent(lease);
      } catch (_) {
        // Lease cleanup is best-effort and must not replace either a committed
        // import result or the primary import failure.
      }
    }
  }

  @override
  Future<ProfileView> importStagedProfile(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
  }) async {
    _validateProfileSourceName(sourceName);
    _validateProfileContentLease(contentLease);
    final response = await _execute(
      common.Operation.OPERATION_IMPORT_PROFILE,
      control.ExecuteRequest(
        importProfile: reads.ImportProfileRequest(
          sourceName: sourceName,
          contentDescriptor:
              _profileContentDescriptorProto(contentLease.descriptor),
        ),
      ),
      control.ExecuteResponse_Result.importProfile,
      profileContentLease: contentLease,
    );
    if (!response.importProfile.hasProfile()) {
      throw const NetPilotControlV1Exception(
        'import profile response omitted the typed profile',
      );
    }
    return controlV1ProfileView(response.importProfile.profile);
  }

  @override
  Future<ProfileMutationCommit> saveProfile(
    String content, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _saveProfileContent(
        content,
        sourceName: sourceName,
        profileId: profileId,
        expectedProfileContentSha256: expectedProfileContentSha256,
        resumeHandle: resumeHandle,
      );

  @override
  Future<ProfileMutationCommit> saveProfileWithRoutingPolicyReconcile(
    String content, {
    required String sourceName,
    required String profileId,
    required String expectedProfileContentSha256,
    required RoutingPolicyReconcileDecisionView routingPolicyReconcile,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _saveProfileContent(
        content,
        sourceName: sourceName,
        profileId: profileId,
        expectedProfileContentSha256: expectedProfileContentSha256,
        routingPolicyReconcile: routingPolicyReconcile,
        resumeHandle: resumeHandle,
      );

  Future<ProfileMutationCommit> _saveProfileContent(
    String content, {
    required String sourceName,
    required String? profileId,
    required String? expectedProfileContentSha256,
    RoutingPolicyReconcileDecisionView? routingPolicyReconcile,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateProfileContent(sourceName, content);
    _validateProfileSaveFence(
      profileId: profileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
    );
    if (profileId != null) {
      _validateProfileId(profileId);
    }
    if ((profileId == null) != (routingPolicyReconcile == null) &&
        routingPolicyReconcile != null) {
      throw const NetPilotControlV1Exception(
        'routing-policy reconcile requires an existing Profile',
      );
    }
    if (resumeHandle != null) {
      return _saveProfileDescriptor(
        _profileContentDescriptor(content),
        sourceName: sourceName,
        profileId: profileId,
        expectedProfileContentSha256: expectedProfileContentSha256,
        routingPolicyReconcile: routingPolicyReconcile,
        resumeHandle: resumeHandle,
      );
    }
    final lease = await putProfileContent(content);
    try {
      return await _saveProfileDescriptor(
        lease.descriptor,
        sourceName: sourceName,
        profileId: profileId,
        expectedProfileContentSha256: expectedProfileContentSha256,
        routingPolicyReconcile: routingPolicyReconcile,
        profileContentLease: lease,
      );
    } finally {
      try {
        await releaseProfileContent(lease);
      } catch (_) {
        // Lease cleanup is best-effort and must not replace either a committed
        // save result or the primary save failure.
      }
    }
  }

  @override
  Future<ProfileMutationCommit> saveStagedProfile(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateProfileSourceName(sourceName);
    _validateProfileSaveFence(
      profileId: profileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
    );
    if (profileId != null) {
      _validateProfileId(profileId);
    }
    if (resumeHandle == null) {
      _validateProfileContentLease(contentLease);
    } else {
      // The durable mutation payload retains the descriptor, while the bearer
      // lease is deliberately outside its identity and may already be
      // released or expired by the time an explicit recovery is attempted.
      _validateProfileContentDescriptor(contentLease.descriptor);
    }
    return _saveProfileDescriptor(
      contentLease.descriptor,
      sourceName: sourceName,
      profileId: profileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
      resumeHandle: resumeHandle,
      profileContentLease: resumeHandle == null ? contentLease : null,
    );
  }

  Future<ProfileMutationCommit> _saveProfileDescriptor(
    ProfileContentDescriptorView contentDescriptor, {
    required String sourceName,
    required String? profileId,
    required String? expectedProfileContentSha256,
    RoutingPolicyReconcileDecisionView? routingPolicyReconcile,
    NetPilotMutationHandle? resumeHandle,
    ProfileContentLeaseView? profileContentLease,
  }) async {
    _validateProfileContentDescriptor(contentDescriptor);
    final request = reads.SaveProfileRequest(
      sourceName: sourceName,
      contentDescriptor: _profileContentDescriptorProto(contentDescriptor),
      initialRoutingPolicy: profileId == null
          ? reads.InitialRoutingPolicySelection(
              builtIn: reads.SelectBuiltInPolicyCommand(
                ref: reads.BuiltInPolicyRef(
                  id: 'smart-balanced-v1',
                  version: 2,
                ),
                expectedProfileContentSha256: contentDescriptor.contentSha256,
              ),
            )
          : null,
      routingPolicyReconcile: routingPolicyReconcile == null
          ? null
          : _routingPolicyReconcileDecision(
              routingPolicyReconcile,
              contentDescriptor,
            ),
    );
    if (profileId != null) {
      request
        ..profileId = profileId
        ..expectedProfileContentSha256 = expectedProfileContentSha256!;
    }
    final response = await _execute(
      common.Operation.OPERATION_SAVE_PROFILE,
      control.ExecuteRequest(
        saveProfile: request,
      ),
      control.ExecuteResponse_Result.saveProfile,
      mutation: true,
      resumeHandle: resumeHandle,
      profileContentLease: profileContentLease,
      validateMutationResult: (response) {
        _validatedMutationProfileId(
          response.saveProfile.profileId,
          expected: profileId,
        );
      },
    );
    return _profileMutationCommit(
      response.saveProfile.profileId,
      response.saveProfile.mutation,
      expectedProfileId: profileId,
    );
  }

  reads.RoutingPolicyReconcileDecision _routingPolicyReconcileDecision(
    RoutingPolicyReconcileDecisionView decision,
    ProfileContentDescriptorView contentDescriptor,
  ) {
    switch (decision.kind) {
      case RoutingPolicyReconcileDecisionKind.acceptBuiltInResolution:
        if (decision.expectedProfileContentSha256 !=
            contentDescriptor.contentSha256) {
          throw const NetPilotControlV1Exception(
            'built-in policy reconcile does not cover the saved Profile draft',
          );
        }
        final ref = decision.builtInRef!;
        return reads.RoutingPolicyReconcileDecision(
          expectedCurrentPolicySha256: decision.expectedCurrentPolicySha256,
          acceptBuiltinResolution: reads.SelectBuiltInPolicyCommand(
            ref: reads.BuiltInPolicyRef(id: ref.id, version: ref.version),
            selectedProxyPath: decision.selectedProxyPath == null
                ? null
                : _runtimePathRef(decision.selectedProxyPath!),
            expectedProfileContentSha256: decision.expectedProfileContentSha256,
            expectedCurrentPolicySha256: decision.expectedCurrentPolicySha256,
          ),
        );
      case RoutingPolicyReconcileDecisionKind.acknowledgeCustomNeedsAttention:
        return reads.RoutingPolicyReconcileDecision(
          expectedCurrentPolicySha256: decision.expectedCurrentPolicySha256,
          acknowledgeCustomNeedsAttention: true,
        );
    }
  }

  @override
  Future<ProfileContentLeaseView> putProfileContent(String content) async {
    final contentBytes = Uint8List.fromList(utf8.encode(content));
    if (content.trim().isEmpty ||
        contentBytes.isEmpty ||
        contentBytes.length > _profileTransferMaxBytes) {
      contentBytes.fillRange(0, contentBytes.length, 0);
      throw const NetPilotControlV1Exception(
        'profile content is outside the 4 MiB staging bound',
      );
    }
    final createdUnixMs = _nowMs();
    final expiresUnixMs = createdUnixMs + _profileContentLeaseLifetimeMs;
    final lease = ProfileContentLeaseView(
      opaqueToken: _newProfileContentLeaseToken(),
      descriptor: ProfileContentDescriptorView(
        contentSizeBytes: contentBytes.length,
        contentSha256: 'sha256:${sha256.convert(contentBytes)}',
      ),
      createdUnixMs: createdUnixMs,
      expiresUnixMs: expiresUnixMs,
    );
    _validateProfileContentLease(lease);
    var leaseMayExist = false;
    try {
      // Negotiate before treating the lease as externally visible. A
      // negotiation failure is pre-send and must not trigger a second
      // negotiation solely to release a lease the Host never saw.
      await _ensureNegotiated();
      leaseMayExist = true;
      final begin = reads.PutProfileContentRequest(
        begin: reads.BeginPutProfileContentRequest(
          lease: _profileContentLeaseProto(lease),
        ),
      );
      var progress = await _putProfileContentWithRecovery(
        lease: lease,
        request: begin,
        acceptsRecovered: (response) =>
            response.state ==
                reads.PutProfileContentState
                    .PUT_PROFILE_CONTENT_STATE_UPLOADING &&
            response.bytesReceived.toInt() == 0,
      );
      _validatePutProfileContentResponse(
        progress,
        lease: lease,
        expectedState:
            reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING,
        expectedBytesReceived: 0,
      );

      // Query is part of the resumable OP125 contract. It establishes the
      // authoritative offset before the first append and is reused after a
      // transport loss by [_putProfileContentWithRecovery].
      progress = await _queryPutProfileContent(lease);
      _validatePutProfileContentResponse(
        progress,
        lease: lease,
        expectedState:
            reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING,
        expectedBytesReceived: 0,
      );

      var offset = 0;
      while (offset < contentBytes.length) {
        final end = min(
          offset + _profileContentChunkMaxBytes,
          contentBytes.length,
        );
        final chunk = Uint8List.fromList(contentBytes.sublist(offset, end));
        try {
          final append = reads.PutProfileContentRequest(
            append: reads.AppendPutProfileContentRequest(
              lease: _profileContentLeaseProto(lease),
              offsetBytes: Int64(offset),
              chunk: chunk,
              chunkSha256: 'sha256:${sha256.convert(chunk)}',
            ),
          );
          progress = await _putProfileContentWithRecovery(
            lease: lease,
            request: append,
            acceptsRecovered: (response) =>
                response.state ==
                    reads.PutProfileContentState
                        .PUT_PROFILE_CONTENT_STATE_UPLOADING &&
                response.bytesReceived.toInt() == end,
          );
          _validatePutProfileContentResponse(
            progress,
            lease: lease,
            expectedState: reads
                .PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UPLOADING,
            expectedBytesReceived: end,
          );
        } finally {
          chunk.fillRange(0, chunk.length, 0);
        }
        offset = end;
      }

      final finalize = reads.PutProfileContentRequest(
        finalize: reads.FinalizePutProfileContentRequest(
          lease: _profileContentLeaseProto(lease),
        ),
      );
      progress = await _putProfileContentWithRecovery(
        lease: lease,
        request: finalize,
        acceptsRecovered: (response) =>
            response.state ==
                reads.PutProfileContentState
                    .PUT_PROFILE_CONTENT_STATE_COMPLETE &&
            response.bytesReceived.toInt() == contentBytes.length,
      );
      _validatePutProfileContentResponse(
        progress,
        lease: lease,
        expectedState:
            reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_COMPLETE,
        expectedBytesReceived: contentBytes.length,
      );
      return lease;
    } catch (_) {
      if (leaseMayExist) {
        try {
          await releaseProfileContent(lease);
        } catch (_) {
          // Preserve the staging failure; the lease has a bounded lifetime.
        }
      }
      rethrow;
    } finally {
      contentBytes.fillRange(0, contentBytes.length, 0);
    }
  }

  @override
  Future<void> releaseProfileContent(
    ProfileContentLeaseView contentLease,
  ) async {
    _validateProfileContentLease(contentLease, allowExpired: true);
    final request = reads.PutProfileContentRequest(
      release: reads.ReleasePutProfileContentRequest(
        lease: _profileContentLeaseProto(contentLease),
      ),
    );
    late reads.PutProfileContentResponse released;
    try {
      released = await _executePutProfileContent(request);
    } on _NetPilotControlV1TransportException {
      // Release is idempotent. Replay the exact lease and action once.
      released = await _executePutProfileContent(request);
    }
    _validatePutProfileContentResponse(
      released,
      lease: contentLease,
      expectedState:
          reads.PutProfileContentState.PUT_PROFILE_CONTENT_STATE_RELEASED,
    );
  }

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) {
    return _profileCatalog.load(minimumStateVersion: minimumStateVersion);
  }

  Future<ProfileCatalogPageView> _listProfileCatalogPage({
    required int pageSize,
    required String pageToken,
    CoreStateVersionView? minimumStateVersion,
  }) async {
    if (utf8.encode(pageToken).length >
            ProfileCatalogLoader.maxPageTokenBytes ||
        minimumStateVersion != null &&
            minimumStateVersion.generation > _maxInt64) {
      throw const NetPilotControlV1Exception(
        'profile catalog request fence is outside its bounds',
      );
    }
    final response = await _execute(
      common.Operation.OPERATION_LIST_PROFILES,
      control.ExecuteRequest(
        listProfiles: reads.ListProfilesRequest(
          pageSize: pageSize,
          pageToken: pageToken,
          minimumStateVersion: minimumStateVersion == null
              ? null
              : common.StateVersion(
                  lineage: minimumStateVersion.lineage,
                  generation: Int64(minimumStateVersion.generation),
                ),
        ),
      ),
      control.ExecuteResponse_Result.listProfiles,
    );
    return controlV1ProfileCatalogPageView(response.listProfiles);
  }

  @override
  Future<ProfileContentView> getProfileContent(
    String profileId, {
    required String expectedContentSha256,
  }) async {
    _validateProfileId(profileId);
    if (!_profileContentSha256Pattern.hasMatch(expectedContentSha256)) {
      throw const NetPilotControlV1Exception(
        'expected profile content SHA-256 is invalid',
      );
    }
    final response = await _execute(
      common.Operation.OPERATION_GET_PROFILE_CONTENT,
      control.ExecuteRequest(
        getProfileContent: reads.GetProfileContentRequest(
          profileId: profileId,
          expectedContentSha256: expectedContentSha256,
        ),
      ),
      control.ExecuteResponse_Result.getProfileContent,
    );
    return controlV1ProfileContentView(
      response.getProfileContent,
      expectedProfileId: profileId,
      expectedContentSha256: expectedContentSha256,
    );
  }

  @override
  Future<ProfileDetailView> getProfileDetail(
    String profileId, {
    required String expectedContentSha256,
    CoreStateVersionView? minimumStateVersion,
  }) async {
    _validateProfileId(profileId);
    if (!_profileContentSha256Pattern.hasMatch(expectedContentSha256) ||
        minimumStateVersion != null &&
            minimumStateVersion.generation > _maxInt64) {
      throw const NetPilotControlV1Exception(
        'profile detail request fence is invalid',
      );
    }
    final response = await _execute(
      common.Operation.OPERATION_GET_PROFILE_DETAIL,
      control.ExecuteRequest(
        getProfileDetail: reads.GetProfileDetailRequest(
          profileId: profileId,
          expectedContentSha256: expectedContentSha256,
          minimumStateVersion: minimumStateVersion == null
              ? null
              : common.StateVersion(
                  lineage: minimumStateVersion.lineage,
                  generation: Int64(minimumStateVersion.generation),
                ),
        ),
      ),
      control.ExecuteResponse_Result.getProfileDetail,
    );
    try {
      return controlV1ProfileDetailView(
        response.getProfileDetail,
        expectedProfileId: profileId,
        expectedContentSha256: expectedContentSha256,
        minimumStateVersion: minimumStateVersion,
      );
    } on FormatException catch (error) {
      throw NetPilotControlV1Exception(error.message);
    }
  }

  @override
  Future<ProfileMutationCommit> activateProfile(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    _validateProfileId(profileId);
    final response = await _execute(
      common.Operation.OPERATION_ACTIVATE_PROFILE,
      control.ExecuteRequest(
        activateProfile: reads.ActivateProfileRequest(profileId: profileId),
      ),
      control.ExecuteResponse_Result.activateProfile,
      mutation: true,
      resumeHandle: resumeHandle,
      validateMutationResult: (response) {
        _validatedMutationProfileId(
          response.activateProfile.profileId,
          expected: profileId,
        );
      },
    );
    return _profileMutationCommit(
      response.activateProfile.profileId,
      response.activateProfile.mutation,
      expectedProfileId: profileId,
    );
  }

  @override
  Future<ProfileMutationCommit> renameProfile(
    ProfileCatalogMutationOwnerView owner,
    String sourceName, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final profileId = owner.summary.id;
    _validateProfileId(profileId);
    if (sourceName.trim().isEmpty || sourceName.length > 512) {
      throw const NetPilotControlV1Exception('profile source name is invalid');
    }
    final response = await _execute(
      common.Operation.OPERATION_RENAME_PROFILE,
      control.ExecuteRequest(
        renameProfile: reads.RenameProfileRequest(
          profileId: profileId,
          sourceName: sourceName,
          owner: _profileCatalogMutationOwner(owner),
        ),
      ),
      control.ExecuteResponse_Result.renameProfile,
      mutation: true,
      resumeHandle: resumeHandle,
      validateMutationResult: (response) {
        _validatedMutationProfileId(
          response.renameProfile.profileId,
          expected: profileId,
        );
      },
    );
    return _profileMutationCommit(
      response.renameProfile.profileId,
      response.renameProfile.mutation,
      expectedProfileId: profileId,
    );
  }

  @override
  Future<ProfileMutationCommit> deleteProfile(
    ProfileCatalogMutationOwnerView owner, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final profileId = owner.summary.id;
    _validateProfileId(profileId);
    final response = await _execute(
      common.Operation.OPERATION_DELETE_PROFILE,
      control.ExecuteRequest(
        deleteProfile: reads.DeleteProfileRequest(
          profileId: profileId,
          owner: _profileCatalogMutationOwner(owner),
        ),
      ),
      control.ExecuteResponse_Result.deleteProfile,
      mutation: true,
      resumeHandle: resumeHandle,
      validateMutationResult: (response) {
        _validatedMutationProfileId(
          response.deleteProfile.profileId,
          expected: profileId,
        );
      },
    );
    return _profileMutationCommit(
      response.deleteProfile.profileId,
      response.deleteProfile.mutation,
      expectedProfileId: profileId,
    );
  }

  @override
  Future<NetPilotMutationStatus> queryMutation(
    NetPilotMutationHandle handle,
  ) async {
    final ref = handle.toProto();
    if (!_validMutationRef(ref) ||
        !_coreMutationOperations.contains(ref.operation) ||
        !_payloadFingerprintPattern.hasMatch(ref.payloadFingerprint)) {
      throw const NetPilotControlV1Exception(
        'mutation recovery handle is invalid',
      );
    }
    final response = await _execute(
      common.Operation.OPERATION_QUERY_MUTATION,
      control.ExecuteRequest(
        queryMutation: control.QueryMutationRequest(ref: ref),
      ),
      control.ExecuteResponse_Result.queryMutation,
    );
    final query = response.queryMutation;
    if (!query.hasReceipt()) {
      throw const NetPilotControlV1Exception(
        'query mutation response omitted its receipt',
      );
    }
    if (!_sameMutationRef(query.receipt.ref, ref)) {
      throw const NetPilotControlV1Exception(
        'query mutation response does not match the requested mutation',
      );
    }
    validateTemporaryTargetQuery(query);
    validatePersistentRepairQuery(query);
    final status = _mutationStatus(query.receipt);
    final rejected =
        status.state == common.MutationState.MUTATION_STATE_REJECTED_TERMINAL;
    if (query.hasTerminalError() != rejected) {
      throw const NetPilotControlV1Exception(
        'query mutation response has inconsistent terminal error metadata',
      );
    }
    if (query.hasTerminalError()) {
      final terminalError = query.terminalError;
      if (terminalError.code == common.ErrorCode.ERROR_CODE_UNSPECIFIED ||
          terminalError.origin == common.ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED ||
          terminalError.message.trim().isEmpty ||
          terminalError.retryable) {
        throw const NetPilotControlV1Exception(
          'query mutation response has an invalid terminal error',
        );
      }
    }
    return status;
  }

  @override
  Future<NetPilotMutationRecoveryPage> listRecoverableMutations({
    String pageToken = '',
  }) async {
    if (pageToken.length > 512) {
      throw const NetPilotControlV1Exception(
        'mutation recovery page token is too long',
      );
    }
    final response = await _execute(
      common.Operation.OPERATION_LIST_MUTATIONS,
      control.ExecuteRequest(
        listMutations: control.ListMutationsRequest(
          states: const [
            common.MutationState.MUTATION_STATE_RESERVED,
            common.MutationState.MUTATION_STATE_RUNNING,
            common.MutationState.MUTATION_STATE_COMMITTED,
            common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
            common.MutationState.MUTATION_STATE_UNKNOWN,
            common.MutationState.MUTATION_STATE_OUTCOME_EVICTED,
          ],
          pageSize: 64,
          pageToken: pageToken,
        ),
      ),
      control.ExecuteResponse_Result.listMutations,
    );
    final listed = response.listMutations;
    if (listed.dedupeFloorUnixMs <= Int64.ZERO ||
        !listed.hasSnapshotVersion() ||
        listed.snapshotUnixMs <= Int64.ZERO ||
        listed.nextPageToken.length > 512) {
      throw const NetPilotControlV1Exception(
        'list mutations response has invalid recovery metadata',
      );
    }
    return NetPilotMutationRecoveryPage(
      mutations: listed.mutations.map(_mutationStatus),
      nextPageToken: listed.nextPageToken,
      dedupeFloorUnixMs: listed.dedupeFloorUnixMs.toInt(),
      snapshotVersion: controlV1StateVersionView(listed.snapshotVersion),
      snapshotUnixMs: listed.snapshotUnixMs.toInt(),
    );
  }

  Future<common.CancelDisposition> cancel(String targetRequestId) async {
    if (!_requestIdPattern.hasMatch(targetRequestId)) {
      throw const NetPilotControlV1Exception(
        'cancel target request ID is invalid',
      );
    }
    final negotiated = await _ensureNegotiated();
    final request = _envelope(
      deadlineMs: _deadlineMs(negotiated),
      cancel: common.CancelRequest(targetRequestId: targetRequestId),
    );
    final response = await _roundTrip(
      request,
      timeout: negotiated.defaultDeadline,
      maxResponseBytes: negotiated.maxResponseBytes,
    );
    if (response.whichResponse() != control.ResponseEnvelope_Response.cancel ||
        response.cancel.targetRequestId != targetRequestId ||
        response.cancel.disposition ==
            common.CancelDisposition.CANCEL_DISPOSITION_UNSPECIFIED) {
      throw const NetPilotControlV1Exception(
        'cancel response does not match the requested target',
      );
    }
    return response.cancel.disposition;
  }

  Future<_HostMutationExecution> _executeHostMutation(
    common.Operation operation,
    control.ExecuteRequest execute,
    control.ExecuteResponse_Result expectedResult, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    final payloadFingerprint = _mutationPayloadFingerprint(execute);
    final mutationRef = resumeHandle?.toProto() ??
        _newMutationRef(operation, payloadFingerprint);
    if (!_validMutationRef(mutationRef) ||
        !_hostMutationOperations.contains(operation) ||
        mutationRef.operation != operation ||
        mutationRef.payloadFingerprint != payloadFingerprint) {
      throw const NetPilotControlV1Exception(
        'Host command resume handle does not match the canonical typed command',
      );
    }
    final negotiated = await _ensureNegotiated();
    final capability = negotiated.capabilities[operation];
    if (capability == null || !capability.enabled) {
      throw NetPilotControlV1Exception(
        'operation is not enabled by the negotiated host: ${operation.name}',
      );
    }
    final transmission = _MutationTransmission(envelopeSent: false);
    try {
      return await _executeHostMutationAttempt(
        negotiated: negotiated,
        capability: capability,
        operation: operation,
        execute: execute,
        expectedResult: expectedResult,
        mutationRef: mutationRef,
        onEnvelopeSent: transmission.markSent,
      );
    } on NetPilotControlV1Exception catch (firstFailure) {
      if (!transmission.envelopeSent ||
          (firstFailure.code != null && !firstFailure.retryable)) {
        rethrow;
      }

      HostCommandReceiptView? observed;
      try {
        observed = await queryHostCommand(NetPilotMutationHandle(mutationRef));
      } on NetPilotControlV1Exception {
        // NOT_FOUND and a transient query failure both preserve the original
        // identity. The only safe retry is the exact typed command replay.
      } on FormatException {
        // NOT_FOUND and a transient query failure both preserve the original
        // identity. The only safe retry is the exact typed command replay.
      }

      try {
        return await _executeHostMutationAttempt(
          negotiated: negotiated,
          capability: capability,
          operation: operation,
          execute: execute,
          expectedResult: expectedResult,
          mutationRef: mutationRef,
          minimumReceipt: observed,
        );
      } on NetPilotControlV1Exception catch (replayFailure) {
        throw NetPilotMutationPendingException(
          handle: NetPilotMutationHandle(mutationRef),
          message:
              'logical Host command outcome is pending after query/replay: ${replayFailure.message}',
        );
      }
    }
  }

  Future<_HostMutationExecution> _executeHostMutationAttempt({
    required _NegotiatedControlV1 negotiated,
    required common.OperationCapability capability,
    required common.Operation operation,
    required control.ExecuteRequest execute,
    required control.ExecuteResponse_Result expectedResult,
    required common.MutationRef mutationRef,
    HostCommandReceiptView? minimumReceipt,
    void Function()? onEnvelopeSent,
  }) async {
    final response = await negotiated.executionGateFor(operation).run(() {
      final request = _envelope(
        deadlineMs: _deadlineMs(negotiated),
        execute: execute,
        mutationRef: mutationRef,
      );
      return _executeRequest(
        request: request,
        operation: operation,
        expectedResult: expectedResult,
        maxRequestBytes: capability.maxRequestBytes,
        maxResponseBytes: capability.maxResponseBytes,
        timeout: negotiated.defaultDeadline,
        onEnvelopeSent: onEnvelopeSent,
      );
    });
    final command = _hostCommandReceiptView(
      _hostMutationReceipt(response, expectedResult),
      expected: mutationRef,
      allowReplayed: true,
    );
    if (minimumReceipt != null) {
      _requireHostReceiptProgress(command, minimumReceipt);
    }
    return _HostMutationExecution(response: response, command: command);
  }

  reads.HostCommandReceipt _hostMutationReceipt(
    control.ExecuteResponse response,
    control.ExecuteResponse_Result result,
  ) {
    final receipt = switch (result) {
      control.ExecuteResponse_Result.updateUiPreferences =>
        response.updateUiPreferences.hasCommand()
            ? response.updateUiPreferences.command
            : null,
      control.ExecuteResponse_Result.applyTunnelPreferences =>
        response.applyTunnelPreferences.hasCommand()
            ? response.applyTunnelPreferences.command
            : null,
      control.ExecuteResponse_Result.startTunnel =>
        response.startTunnel.hasCommand() ? response.startTunnel.command : null,
      control.ExecuteResponse_Result.stopTunnel =>
        response.stopTunnel.hasCommand() ? response.stopTunnel.command : null,
      control.ExecuteResponse_Result.recoverTunnelSession =>
        response.recoverTunnelSession.hasCommand()
            ? response.recoverTunnelSession.command
            : null,
      _ => null,
    };
    if (receipt == null) {
      throw const NetPilotControlV1Exception(
        'typed Host mutation response omitted its durable command receipt',
      );
    }
    return receipt;
  }

  HostCommandReceiptView _hostCommandReceiptView(
    reads.HostCommandReceipt receipt, {
    common.MutationRef? expected,
    required bool allowReplayed,
  }) {
    try {
      return _decodeHostCommandReceiptView(
        receipt,
        expected: expected,
        allowReplayed: allowReplayed,
      );
    } on FormatException catch (error) {
      throw NetPilotControlV1Exception(
        'Host command receipt contains a malformed typed identity: $error',
      );
    }
  }

  HostCommandReceiptView _decodeHostCommandReceiptView(
    reads.HostCommandReceipt receipt, {
    common.MutationRef? expected,
    required bool allowReplayed,
  }) {
    if (!receipt.hasRef()) {
      throw const NetPilotControlV1Exception(
        'Host command receipt omitted its durable reference',
      );
    }
    final ref = receipt.ref;
    _validateHostCommandHandle(ref);
    if (expected != null && !_sameMutationRef(ref, expected)) {
      throw const NetPilotControlV1Exception(
        'Host command receipt does not match the requested logical command',
      );
    }
    if (!receipt.hasState() ||
        !receipt.hasPhase() ||
        !receipt.hasHostStateVersion() ||
        receipt.updatedUnixMs <= Int64.ZERO ||
        receipt.updatedUnixMs < ref.createdUnixMs ||
        receipt.updatedUnixMs > ref.expiresUnixMs ||
        (!allowReplayed && receipt.replayed)) {
      throw const NetPilotControlV1Exception(
        'Host command receipt omitted required durable metadata',
      );
    }
    final phase = switch (receipt.phase) {
      reads.HostCommandPhase.HOST_COMMAND_PHASE_PREPARING =>
        HostCommandPhaseView.preparing,
      reads.HostCommandPhase.HOST_COMMAND_PHASE_WAITING_EXTERNAL =>
        HostCommandPhaseView.waitingExternal,
      reads.HostCommandPhase.HOST_COMMAND_PHASE_DISPATCHED =>
        HostCommandPhaseView.dispatched,
      reads.HostCommandPhase.HOST_COMMAND_PHASE_SETTLED =>
        HostCommandPhaseView.settled,
      _ => throw const NetPilotControlV1Exception(
          'Host command receipt has an unknown phase',
        ),
    };
    final terminal = _terminalHostCommandStates.contains(receipt.state);
    if (!_hostCommandStates.contains(receipt.state) ||
        terminal != (phase == HostCommandPhaseView.settled) ||
        terminal != (receipt.terminalUnixMs > Int64.ZERO) ||
        (terminal && receipt.terminalUnixMs != receipt.updatedUnixMs) ||
        (!terminal && receipt.terminalUnixMs != Int64.ZERO) ||
        (receipt.state == common.MutationState.MUTATION_STATE_RESERVED &&
            !(ref.operation == common.Operation.OPERATION_STOP_TUNNEL &&
                phase == HostCommandPhaseView.waitingExternal)) ||
        (receipt.state == common.MutationState.MUTATION_STATE_UNKNOWN &&
            phase != HostCommandPhaseView.dispatched) ||
        (receipt.replayed && !terminal)) {
      throw const NetPilotControlV1Exception(
        'Host command receipt has inconsistent phase and terminal metadata',
      );
    }
    final rejected =
        receipt.state == common.MutationState.MUTATION_STATE_REJECTED_TERMINAL;
    if (rejected != receipt.hasTerminalError()) {
      throw const NetPilotControlV1Exception(
        'Host command receipt has inconsistent terminal error presence',
      );
    }
    HostCommandTerminalErrorView? terminalError;
    if (receipt.hasTerminalError()) {
      terminalError = _hostTerminalError(receipt.terminalError);
    }
    if (receipt.hasTunnelSession() && !receipt.tunnelSession.hasRef()) {
      throw const NetPilotControlV1Exception(
        'Host command target omitted its tunnel reference',
      );
    }
    final target = receipt.hasTunnelSession()
        ? TunnelSessionCursorView(
            opaqueId: receipt.tunnelSession.ref.opaqueId,
            generation: receipt.tunnelSession.ref.generation.toInt(),
            revision: receipt.tunnelSession.revision.toInt(),
            updatedAt: receipt.tunnelSession.updatedUnixMs.toInt(),
          )
        : null;
    if (target != null) {
      _validateHostTunnelCursor(target);
    }
    if ((target != null && target.updatedAt > receipt.updatedUnixMs.toInt()) ||
        (ref.operation == common.Operation.OPERATION_STOP_TUNNEL &&
            target == null &&
            receipt.state !=
                common.MutationState.MUTATION_STATE_OUTCOME_EVICTED &&
            receipt.state != common.MutationState.MUTATION_STATE_EXPIRED)) {
      throw const NetPilotControlV1Exception(
        'Host command receipt has an invalid tunnel target witness',
      );
    }
    final hostStateVersion =
        controlV1HostStateVersionView(receipt.hostStateVersion);
    return HostCommandReceiptView(
      handle: NetPilotMutationHandle(ref),
      state: receipt.state,
      phase: phase,
      replayed: receipt.replayed,
      targetTunnel: target,
      updatedAt: receipt.updatedUnixMs.toInt(),
      terminalAt: receipt.terminalUnixMs.toInt(),
      terminalError: terminalError,
      hostStateVersion: hostStateVersion,
    );
  }

  HostCommandTerminalErrorView _hostTerminalError(
    common.StructuredError error,
  ) {
    final fields = <String, String>{};
    for (final violation in error.fieldViolations) {
      if (violation.field_1.trim().isEmpty ||
          violation.field_1 != violation.field_1.trim() ||
          violation.description.trim().isEmpty ||
          violation.description != violation.description.trim() ||
          fields.containsKey(violation.field_1)) {
        throw const NetPilotControlV1Exception(
          'Host command terminal error has invalid field violations',
        );
      }
      fields[violation.field_1] = violation.description;
    }
    if (error.code == common.ErrorCode.ERROR_CODE_UNSPECIFIED ||
        error.origin != common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST ||
        error.message.trim().isEmpty ||
        error.message != error.message.trim() ||
        error.message.length > 1024 ||
        error.retryable ||
        RegExp(r'[\u0000-\u001F\u007F]').hasMatch(error.message) ||
        error.metadata.isNotEmpty) {
      throw const NetPilotControlV1Exception(
        'Host command terminal error is malformed or retryable',
      );
    }
    return HostCommandTerminalErrorView(
      code: error.code,
      origin: error.origin,
      message: error.message,
      fieldViolations: fields,
    );
  }

  void _requireHostReceiptProgress(
    HostCommandReceiptView current,
    HostCommandReceiptView prior,
  ) {
    if (!_sameMutationRef(
          current.handle.toProto(),
          prior.handle.toProto(),
        ) ||
        !current.hostStateVersion.covers(prior.hostStateVersion) ||
        current.updatedAt < prior.updatedAt ||
        !hostCommandTargetProgresses(current, prior) ||
        _hostPhaseRank(current.phase) < _hostPhaseRank(prior.phase) ||
        _hostStateRank(current.state) < _hostStateRank(prior.state) ||
        !hostCommandPreservesTerminalOutcome(current, prior) ||
        !hostCommandPreservesSameVersionProjection(current, prior)) {
      throw const NetPilotControlV1Exception(
        'Host command replay regressed its durable query observation',
      );
    }
  }

  int _hostPhaseRank(HostCommandPhaseView phase) => switch (phase) {
        HostCommandPhaseView.preparing => 0,
        HostCommandPhaseView.waitingExternal => 1,
        HostCommandPhaseView.dispatched => 2,
        HostCommandPhaseView.settled => 3,
      };

  int _hostStateRank(common.MutationState state) => switch (state) {
        common.MutationState.MUTATION_STATE_RESERVED => 0,
        common.MutationState.MUTATION_STATE_RUNNING => 1,
        common.MutationState.MUTATION_STATE_UNKNOWN => 2,
        _ when _terminalHostCommandStates.contains(state) => 3,
        _ => -1,
      };

  void _validateHostCommandHandle(common.MutationRef ref) {
    if (!_validMutationRef(ref) ||
        !_hostMutationOperations.contains(ref.operation) ||
        !_payloadFingerprintPattern.hasMatch(ref.payloadFingerprint)) {
      throw const NetPilotControlV1Exception(
        'Host command recovery handle is invalid',
      );
    }
  }

  void _validateHostCommandAdvance(
    HostCommandReceiptView command,
    HostStateVersionView expected,
  ) {
    if (!command.hostStateVersion.covers(expected) ||
        command.hostStateVersion == expected) {
      throw const NetPilotControlV1Exception(
        'Host command response did not advance the expected HostStateVersion',
      );
    }
  }

  void _requireTunnelWitness(
    HostTunnelSnapshotView tunnel,
    HostCommandReceiptView command,
  ) {
    if (tunnel.lifecycle.hostStateVersion != command.hostStateVersion) {
      throw const NetPilotControlV1Exception(
        'Host command and tunnel snapshots use different authority witnesses',
      );
    }
  }

  void _requireStartTargetWitness(
    HostTunnelSnapshotView tunnel,
    HostCommandReceiptView command,
    TunnelSessionCursorView? admissionBaseline,
  ) {
    final target = command.targetTunnel;
    if (target == admissionBaseline || command.replayed && command.isTerminal) {
      return;
    }
    if (tunnel.lifecycle.sessionCursor != target) {
      throw const NetPilotControlV1Exception(
        'StartTunnel successor receipt is not witnessed by the same Host '
        'tunnel snapshot',
      );
    }
  }

  void _validatePreferencesAdvance(
    UiPreferencesView preferences, {
    required int expectedGeneration,
    required HostCommandReceiptView command,
  }) {
    if (preferences.generation < expectedGeneration ||
        (command.state == common.MutationState.MUTATION_STATE_COMMITTED &&
            preferences.generation <= expectedGeneration)) {
      throw const NetPilotControlV1Exception(
        'Host command response regressed the preference generation',
      );
    }
  }

  void _requireCommandTarget(
    HostCommandReceiptView command,
    TunnelSessionCursorView? expected,
  ) {
    if (command.targetTunnel != expected) {
      throw const NetPilotControlV1Exception(
        'Host command receipt changed its compare-and-set tunnel target',
      );
    }
  }

  TunnelSessionCursorView? _expectedTunnelTarget(
    TunnelSessionExpectationView expectation,
  ) {
    switch (expectation) {
      case SessionTunnelSessionExpectationView(:final session):
        _validateHostTunnelCursor(session);
        return session;
      case CorruptTunnelSessionExpectationView(:final snapshot):
        _validateCorruptSnapshotInput(snapshot);
        return null;
      case AbsentTunnelSessionExpectationView():
        return null;
    }
  }

  reads.HostStateVersion _hostStateVersionProto(
    HostStateVersionView version,
  ) {
    _validateHostVersionInput(version);
    return reads.HostStateVersion(
      lineage: version.lineage,
      generation: Int64(version.generation),
    );
  }

  reads.TunnelSessionExpectation _tunnelExpectationProto(
    TunnelSessionExpectationView expectation,
  ) {
    switch (expectation) {
      case AbsentTunnelSessionExpectationView():
        return reads.TunnelSessionExpectation(absent: true);
      case SessionTunnelSessionExpectationView(:final session):
        return reads.TunnelSessionExpectation(
          session: _tunnelSessionCursorProto(session),
        );
      case CorruptTunnelSessionExpectationView(:final snapshot):
        return reads.TunnelSessionExpectation(
          corrupt: _corruptTunnelSnapshotProto(snapshot),
        );
    }
  }

  reads.TunnelSessionCursor _tunnelSessionCursorProto(
    TunnelSessionCursorView cursor,
  ) {
    _validateHostTunnelCursor(cursor);
    return reads.TunnelSessionCursor(
      ref: reads.TunnelSessionRef(
        opaqueId: cursor.opaqueId,
        generation: Int64(cursor.generation),
      ),
      revision: Int64(cursor.revision),
      updatedUnixMs: Int64(cursor.updatedAt),
    );
  }

  reads.CorruptTunnelSnapshot _corruptTunnelSnapshotProto(
    CorruptTunnelSnapshotView snapshot,
  ) {
    _validateCorruptSnapshotInput(snapshot);
    return reads.CorruptTunnelSnapshot(
      sha256: snapshot.sha256,
      sizeBytes: Int64(snapshot.sizeBytes),
    );
  }

  reads.TunnelStopReason _tunnelStopReasonProto(
    TunnelStopReasonView reason,
  ) =>
      switch (reason) {
        TunnelStopReasonView.user =>
          reads.TunnelStopReason.TUNNEL_STOP_REASON_USER,
        TunnelStopReasonView.startTimeout =>
          reads.TunnelStopReason.TUNNEL_STOP_REASON_START_TIMEOUT,
        TunnelStopReasonView.recovery =>
          reads.TunnelStopReason.TUNNEL_STOP_REASON_RECOVERY,
      };

  void _validateLanguageTag(String languageTag) {
    if (!RegExp(r'^[A-Za-z]{2,8}(?:-[A-Za-z0-9]{1,8}){0,7}$')
            .hasMatch(languageTag) ||
        languageTag.length > 63) {
      throw const NetPilotControlV1Exception(
        'language tag is not a canonical BCP-47 style value',
      );
    }
  }

  void _validateHostVersionInput(HostStateVersionView version) {
    if (version.generation > _maxInt64) {
      throw const NetPilotControlV1Exception(
        'Host state version cannot fit the signed platform store',
      );
    }
  }

  void _validateHostTunnelCursor(TunnelSessionCursorView cursor) {
    if (!RegExp(r'^[0-9a-f]{64}$').hasMatch(cursor.opaqueId) ||
        cursor.generation > _maxInt64 ||
        cursor.revision > _maxInt64 ||
        cursor.updatedAt > _maxInt64) {
      throw const NetPilotControlV1Exception(
        'tunnel cursor cannot be used as an exact Host command fence',
      );
    }
  }

  void _validateCorruptSnapshotInput(CorruptTunnelSnapshotView snapshot) {
    if (snapshot.sizeBytes > _maxInt64) {
      throw const NetPilotControlV1Exception(
        'corrupt tunnel snapshot cannot fit the signed platform store',
      );
    }
  }

  void _validateNonNegativeInt64(int value, String field) {
    if (value < 0 || value > _maxInt64) {
      throw NetPilotControlV1Exception('$field is outside signed storage');
    }
  }

  void _validateUiTelemetryIdentity(
    String sessionId,
    int sequence,
    int clientTimeMs,
  ) {
    if (sessionId.trim() != sessionId || sessionId.isEmpty) {
      throw const NetPilotControlV1Exception(
        'UI telemetry session ID is invalid',
      );
    }
    if (sequence <= 0 || sequence > _maxInt64) {
      throw const NetPilotControlV1Exception(
        'UI telemetry sequence is outside signed storage',
      );
    }
    if (clientTimeMs <= 0 || clientTimeMs > _maxInt64) {
      throw const NetPilotControlV1Exception(
        'UI telemetry client timestamp is outside signed storage',
      );
    }
  }

  reads.UiLifecycleState _uiLifecycleState(String value) => switch (value) {
        'resumed' => reads.UiLifecycleState.UI_LIFECYCLE_STATE_RESUMED,
        'inactive' => reads.UiLifecycleState.UI_LIFECYCLE_STATE_INACTIVE,
        'paused' => reads.UiLifecycleState.UI_LIFECYCLE_STATE_PAUSED,
        'detached' => reads.UiLifecycleState.UI_LIFECYCLE_STATE_DETACHED,
        'hidden' => reads.UiLifecycleState.UI_LIFECYCLE_STATE_HIDDEN,
        _ => throw const NetPilotControlV1Exception(
            'UI telemetry lifecycle is not supported',
          ),
      };

  reads.TunnelLifecycleState _uiTelemetryTunnelState(String value) =>
      switch (value) {
        'stopped' => reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
        'awaiting_authorization' => reads
            .TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION,
        'starting' =>
          reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STARTING,
        'running' => reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING,
        'stopping' =>
          reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING,
        'failed' => reads.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED,
        _ => throw const NetPilotControlV1Exception(
            'UI telemetry tunnel state is not supported',
          ),
      };

  reads.UiPointerEventKind _uiPointerEventKind(String value) => switch (value) {
        '' => reads.UiPointerEventKind.UI_POINTER_EVENT_KIND_UNSPECIFIED,
        'down' => reads.UiPointerEventKind.UI_POINTER_EVENT_KIND_DOWN,
        'up' => reads.UiPointerEventKind.UI_POINTER_EVENT_KIND_UP,
        'cancel' => reads.UiPointerEventKind.UI_POINTER_EVENT_KIND_CANCEL,
        _ => throw const NetPilotControlV1Exception(
            'UI telemetry pointer kind is not supported',
          ),
      };

  UiTelemetryReceiptView _uiTelemetryReceipt(
    reads.UiTelemetryReceipt receipt, {
    required String expectedSessionId,
    required int expectedSequence,
    required bool sessionEnd,
  }) {
    if (!receipt.hasSessionId() ||
        !receipt.hasAcceptedSequence() ||
        !receipt.hasDisposition() ||
        !receipt.hasAcceptedUnixMs() ||
        receipt.sessionId != expectedSessionId ||
        receipt.acceptedSequence.toInt() <= 0 ||
        receipt.acceptedUnixMs.toInt() <= 0) {
      throw const NetPilotControlV1Exception(
        'UI telemetry receipt identity is invalid',
      );
    }
    final (disposition, advances, durableRequired, endedRequired) =
        switch (receipt.disposition) {
      reads.UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_ACCEPTED => (
          UiTelemetryDispositionView.accepted,
          true,
          false,
          false
        ),
      reads.UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_COALESCED => (
          UiTelemetryDispositionView.coalesced,
          true,
          false,
          false
        ),
      reads.UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_PERSISTED => (
          UiTelemetryDispositionView.persisted,
          true,
          true,
          false
        ),
      reads.UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_ENDED => (
          UiTelemetryDispositionView.ended,
          true,
          true,
          true
        ),
      reads.UiTelemetryDisposition.UI_TELEMETRY_DISPOSITION_ALREADY_ENDED => (
          UiTelemetryDispositionView.alreadyEnded,
          false,
          true,
          true
        ),
      _ => throw const NetPilotControlV1Exception(
          'UI telemetry receipt reports a rejected disposition',
        ),
    };
    final validForOperation = sessionEnd
        ? disposition == UiTelemetryDispositionView.ended ||
            disposition == UiTelemetryDispositionView.alreadyEnded
        : disposition == UiTelemetryDispositionView.accepted ||
            disposition == UiTelemetryDispositionView.coalesced ||
            disposition == UiTelemetryDispositionView.persisted;
    final acceptedSequence = receipt.acceptedSequence.toInt();
    final durableSequence =
        receipt.hasDurableSequence() ? receipt.durableSequence.toInt() : null;
    final endedSequence =
        receipt.hasEndedSequence() ? receipt.endedSequence.toInt() : null;
    if (!validForOperation ||
        (advances && acceptedSequence != expectedSequence) ||
        receipt.hasDurableSequence() != durableRequired ||
        receipt.hasEndedSequence() != endedRequired ||
        (durableSequence != null &&
            (durableSequence <= 0 || durableSequence > acceptedSequence)) ||
        (endedSequence != null && endedSequence <= 0) ||
        (disposition == UiTelemetryDispositionView.persisted &&
            durableSequence != expectedSequence) ||
        (disposition == UiTelemetryDispositionView.ended &&
            (durableSequence != expectedSequence ||
                endedSequence != expectedSequence))) {
      throw const NetPilotControlV1Exception(
        'UI telemetry receipt durability fence is invalid',
      );
    }
    return UiTelemetryReceiptView(
      sessionId: receipt.sessionId,
      acceptedSequence: acceptedSequence,
      disposition: disposition,
      acceptedUnixMs: receipt.acceptedUnixMs.toInt(),
      durableSequence: durableSequence,
      endedSequence: endedSequence,
    );
  }

  Future<control.ExecuteResponse> _execute(
    common.Operation operation,
    control.ExecuteRequest execute,
    control.ExecuteResponse_Result expectedResult, {
    bool mutation = false,
    Duration? timeout,
    NetPilotMutationHandle? resumeHandle,
    ProfileContentLeaseView? profileContentLease,
    void Function(control.ExecuteResponse response)? validateMutationResult,
  }) async {
    final importsProfile =
        operation == common.Operation.OPERATION_IMPORT_PROFILE;
    final savesProfile = operation == common.Operation.OPERATION_SAVE_PROFILE;
    final previewsProfile =
        operation == common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT;
    final updatesProfile =
        operation == common.Operation.OPERATION_APPLY_PROFILE_UPDATE;
    final previewsUpdate =
        operation == common.Operation.OPERATION_PREVIEW_PROFILE_UPDATE;
    final hasProfileContentLease = profileContentLease != null;
    final updateHasContent = updatesProfile
        ? execute.applyProfileUpdate.command.hasContentDescriptor()
        : previewsUpdate &&
            execute.previewProfileUpdate.command.hasContentDescriptor();
    final validProfileContentLeaseUse = updatesProfile || previewsUpdate
        ? (resumeHandle == null && updateHasContent) == hasProfileContentLease
        : importsProfile
            ? hasProfileContentLease
            : savesProfile
                ? resumeHandle == null
                    ? hasProfileContentLease
                    : !hasProfileContentLease
                : previewsProfile
                    ? hasProfileContentLease
                    : !hasProfileContentLease;
    if (!validProfileContentLeaseUse) {
      throw const NetPilotControlV1Exception(
        'profile content lease does not match the typed operation',
      );
    }
    if (timeout != null &&
        (timeout <= Duration.zero ||
            timeout.inMilliseconds > _maxDeadlineMs ||
            mutation)) {
      throw const NetPilotControlV1Exception(
        'read timeout override is invalid',
      );
    }
    common.MutationRef? mutationRef;
    if (mutation) {
      final payloadFingerprint = _mutationPayloadFingerprint(execute);
      mutationRef = resumeHandle?.toProto() ??
          _newMutationRef(
            operation,
            payloadFingerprint,
          );
      if (resumeHandle != null &&
          (!_validMutationRef(mutationRef) ||
              mutationRef.operation != operation ||
              mutationRef.payloadFingerprint != payloadFingerprint)) {
        throw const NetPilotControlV1Exception(
          'mutation resume handle does not match the typed command',
        );
      }
    } else if (resumeHandle != null || validateMutationResult != null) {
      throw const NetPilotControlV1Exception(
        'read operation received mutation-only options',
      );
    }

    final negotiated = await _ensureNegotiated();
    final capability = negotiated.capabilities[operation];
    if (capability == null || !capability.enabled) {
      throw NetPilotControlV1Exception(
        'operation is not enabled by the negotiated host: ${operation.name}',
      );
    }
    if (!mutation) {
      final requestTimeout = timeout ?? negotiated.defaultDeadline;
      final maximumAttempts =
          _transportReplaySafeReadOperations.contains(operation) ? 2 : 1;
      for (var attempt = 0; attempt < maximumAttempts; attempt += 1) {
        try {
          return await negotiated.executionGateFor(operation).run(() {
            // Queue time never consumes a Host deadline. A replay also receives
            // a fresh request identity and deadline after reacquiring the gate.
            final request = _envelope(
              deadlineMs: _deadlineMs(negotiated, timeout: requestTimeout),
              execute: execute,
              profileContentLease: profileContentLease,
            );
            return _executeRequest(
              request: request,
              operation: operation,
              expectedResult: expectedResult,
              maxRequestBytes: capability.maxRequestBytes,
              maxResponseBytes: capability.maxResponseBytes,
              timeout: requestTimeout,
            );
          });
        } on _NetPilotControlV1TransportException {
          if (attempt + 1 >= maximumAttempts) rethrow;
        }
      }
      throw StateError('bounded typed-read transport replay was exhausted');
    }

    final transmission = _MutationTransmission(envelopeSent: false);
    return _runMutation(
      negotiated: negotiated,
      capability: capability,
      operation: operation,
      execute: execute,
      expectedResult: expectedResult,
      mutationRef: mutationRef!,
      profileContentLease: profileContentLease,
      transmission: transmission,
      validateMutationResult: validateMutationResult,
    );
  }

  Future<control.ExecuteResponse> _runMutation({
    required _NegotiatedControlV1 negotiated,
    required common.OperationCapability capability,
    required common.Operation operation,
    required control.ExecuteRequest execute,
    required control.ExecuteResponse_Result expectedResult,
    required common.MutationRef mutationRef,
    required ProfileContentLeaseView? profileContentLease,
    required _MutationTransmission transmission,
    required void Function(control.ExecuteResponse response)?
        validateMutationResult,
  }) async {
    try {
      final response = await _executeMutation(
        negotiated: negotiated,
        capability: capability,
        operation: operation,
        execute: execute,
        expectedResult: expectedResult,
        mutationRef: mutationRef,
        profileContentLease: profileContentLease,
        transmission: transmission,
      );
      if (validateMutationResult == null) {
        throw const NetPilotControlV1Exception(
          'typed mutation omitted its compact result validator',
        );
      }
      validateMutationResult(response);
      return response;
    } on NetPilotControlV1Exception catch (error) {
      if (!transmission.envelopeSent) {
        rethrow;
      }
      if (error.code != null && !error.retryable) {
        rethrow;
      }
      throw NetPilotMutationPendingException(
        handle: NetPilotMutationHandle(mutationRef),
        message: 'logical mutation outcome is pending: ${error.message}',
      );
    }
  }

  Future<control.ExecuteResponse> _executeMutation({
    required _NegotiatedControlV1 negotiated,
    required common.OperationCapability capability,
    required common.Operation operation,
    required control.ExecuteRequest execute,
    required control.ExecuteResponse_Result expectedResult,
    required common.MutationRef mutationRef,
    required ProfileContentLeaseView? profileContentLease,
    required _MutationTransmission transmission,
  }) async {
    NetPilotControlV1Exception? firstFailure;
    // Scoped cache tasks persist their exact intent first. After an uncertain
    // first send only Query may recover it; never replay a mutation transport.
    final attempts = isEnhancementCacheMutation(execute) ||
            execute.hasSetRuntimeTargetTransferPaused() ||
            execute.hasConfirmEnhancementGrant() ||
            execute.hasRevokeEnhancementGrant()
        ? 1
        : 2;
    for (var attempt = 0; attempt < attempts; attempt += 1) {
      try {
        final response = await negotiated.executionGate.run(() {
          final request = _envelope(
            deadlineMs: _deadlineMs(negotiated),
            execute: execute,
            mutationRef: mutationRef,
            profileContentLease: profileContentLease,
          );
          return _executeRequest(
            request: request,
            operation: operation,
            expectedResult: expectedResult,
            maxRequestBytes: capability.maxRequestBytes,
            maxResponseBytes: capability.maxResponseBytes,
            timeout: negotiated.defaultDeadline,
            onEnvelopeSent: transmission.markSent,
          );
        });
        _validateCommittedMutationReceipt(
          _mutationReceipt(response, expectedResult),
          mutationRef,
        );
        return response;
      } on NetPilotControlV1Exception catch (error) {
        if (!transmission.envelopeSent) {
          rethrow;
        }
        if (error.code != null && !error.retryable) {
          rethrow;
        }
        firstFailure ??= error;
      }
    }
    throw firstFailure ??
        const NetPilotControlV1Exception(
          'logical mutation did not return a terminal outcome',
          retryable: true,
        );
  }

  Future<control.ExecuteResponse> _executeRequest({
    required control.RequestEnvelope request,
    required common.Operation operation,
    required control.ExecuteResponse_Result expectedResult,
    required int maxRequestBytes,
    required int maxResponseBytes,
    required Duration timeout,
    void Function()? onEnvelopeSent,
  }) async {
    final requestBytes = request.writeToBuffer();
    try {
      if (requestBytes.length > maxRequestBytes) {
        throw const NetPilotControlV1Exception(
          'typed request exceeds its negotiated operation limit',
        );
      }
      final response = await _roundTrip(
        request,
        encodedRequest: requestBytes,
        timeout: timeout,
        maxResponseBytes: maxResponseBytes,
        onEnvelopeSent: onEnvelopeSent,
      );
      if (response.whichResponse() !=
              control.ResponseEnvelope_Response.execute ||
          response.execute.whichResult() != expectedResult) {
        throw NetPilotControlV1Exception(
          'host returned the wrong typed result for ${operation.name}',
        );
      }
      return response.execute;
    } finally {
      requestBytes.fillRange(0, requestBytes.length, 0);
    }
  }

  Future<_NegotiatedControlV1> _ensureNegotiated() {
    return _negotiation ??= _negotiateWithFailureReset();
  }

  Future<_NegotiatedControlV1> _negotiateWithFailureReset() async {
    try {
      final negotiated = await _negotiate();
      final capability = negotiated.tunnelArtifactHostExecutionCapability;
      _androidConnectionOwnerRulesAvailable = capability.ownerRuleResolution ==
          common.TunnelArtifactOwnerRuleResolution
              .TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_PROCESS_AND_UID;
      return negotiated;
    } catch (_) {
      _negotiation = null;
      rethrow;
    }
  }

  Future<_NegotiatedControlV1> _negotiate() async {
    if (_clientName.trim().isEmpty ||
        _clientName.length > 128 ||
        _clientVersion.trim().isEmpty ||
        _clientVersion.length > 128 ||
        _platform == common.Platform.PLATFORM_UNSPECIFIED ||
        !common.Platform.values.contains(_platform) ||
        _negotiationTimeout <= Duration.zero ||
        _negotiationTimeout.inMilliseconds > _maxDeadlineMs) {
      throw const NetPilotControlV1Exception(
        'binary bridge client negotiation settings are invalid',
      );
    }
    final request = _envelope(
      deadlineMs: _nowMs() + _negotiationTimeout.inMilliseconds,
      negotiate: common.NegotiateRequest(
        supportedProtocolVersions: const [netPilotProtocolVersion],
        schemaFingerprint: netPilotSchemaFingerprint,
        clientName: _clientName,
        clientVersion: _clientVersion,
        platform: _platform,
        requestedOperations: _requestedOperations,
      ),
    );
    final response = await _roundTrip(
      request,
      timeout: _negotiationTimeout,
      maxResponseBytes: _compiledMaxResponseBytes,
    );
    if (response.whichResponse() !=
        control.ResponseEnvelope_Response.negotiate) {
      throw const NetPilotControlV1Exception(
        'host did not return a negotiation response',
      );
    }
    final negotiation = response.negotiate;
    if (!negotiation.hasSelectedProtocolVersion() ||
        negotiation.selectedProtocolVersion != netPilotProtocolVersion ||
        !negotiation.hasSchemaFingerprint() ||
        negotiation.schemaFingerprint != netPilotSchemaFingerprint ||
        negotiation.platform != _platform ||
        !negotiation.hasLimits() ||
        !negotiation.features.contains('binary_exchange')) {
      throw const NetPilotControlV1Exception(
        'host negotiation does not match the compiled bridge contract',
      );
    }
    final limits = negotiation.limits;
    if (limits.maxRequestBytes <= 0 ||
        limits.maxRequestBytes > _compiledMaxRequestBytes ||
        limits.maxResponseBytes <= 0 ||
        limits.maxResponseBytes > _compiledMaxResponseBytes ||
        limits.maxInFlightRequests <= 0 ||
        limits.maxInFlightRequests > _compiledMaxInFlightRequests ||
        limits.defaultDeadlineMs <= 0 ||
        limits.defaultDeadlineMs > _maxDeadlineMs) {
      throw const NetPilotControlV1Exception(
        'host negotiation returned unsafe transport limits',
      );
    }
    final capabilities = <common.Operation, common.OperationCapability>{};
    for (final capability in negotiation.operations) {
      if (capability.operation == common.Operation.OPERATION_UNSPECIFIED ||
          capabilities.containsKey(capability.operation)) {
        throw const NetPilotControlV1Exception(
          'host negotiation returned an invalid capability inventory',
        );
      }
      final isTunnelArtifact = capability.operation ==
              common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT ||
          capability.operation ==
              common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT;
      if (!isTunnelArtifact &&
          capability.hasTunnelArtifactHostExecutionCapability()) {
        throw const NetPilotControlV1Exception(
          'non-artifact capability returned tunnel execution details',
        );
      }
      if (isTunnelArtifact && capability.enabled) {
        if (!capability.hasTunnelArtifactHostExecutionCapability()) {
          throw const NetPilotControlV1Exception(
            'enabled artifact capability omitted Host execution details',
          );
        }
        final issue = validateTunnelArtifactHostExecutionCapability(
          capability.tunnelArtifactHostExecutionCapability,
          expectedPlatform: _platform,
        );
        if (issue != null) {
          throw NetPilotControlV1Exception(
            'enabled artifact Host execution capability is invalid: $issue',
          );
        }
      } else if (isTunnelArtifact &&
          capability.hasTunnelArtifactHostExecutionCapability()) {
        throw const NetPilotControlV1Exception(
          'disabled artifact capability returned Host execution details',
        );
      }
      capabilities[capability.operation] = capability;
    }
    for (final operation in _requiredOperations) {
      final capability = capabilities[operation];
      final mutation = _durableMutationOperations.contains(operation);
      final expectedOwner = controlV1OperationOwner(operation);
      if (capability == null ||
          !capability.enabled ||
          capability.owner != expectedOwner ||
          capability.cancellable ||
          capability.mutationRefRequired != mutation ||
          capability.maxRequestBytes <= 0 ||
          capability.maxRequestBytes > limits.maxRequestBytes ||
          capability.maxResponseBytes <= 0 ||
          capability.maxResponseBytes > limits.maxResponseBytes) {
        throw NetPilotControlV1Exception(
          'host capability is missing or untruthful: ${operation.name}',
        );
      }
    }
    for (final operation in _optionalHostOperations) {
      final capability = capabilities[operation];
      if (capability == null) {
        continue;
      }
      final enabledLimitsValid = capability.enabled
          ? capability.maxRequestBytes > 0 &&
              capability.maxRequestBytes <= limits.maxRequestBytes &&
              capability.maxResponseBytes > 0 &&
              capability.maxResponseBytes <= limits.maxResponseBytes
          : capability.maxRequestBytes == 0 && capability.maxResponseBytes == 0;
      final expectedOwner = controlV1OperationOwner(operation);
      if (capability.owner != expectedOwner ||
          capability.cancellable ||
          capability.mutationRefRequired !=
              _durableMutationOperations.contains(operation) ||
          !enabledLimitsValid) {
        throw NetPilotControlV1Exception(
          'optional capability is untruthful: ${operation.name}',
        );
      }
    }
    final enabledHostMutations = _hostMutationOperations.where(
      (operation) => capabilities[operation]?.enabled ?? false,
    );
    if (enabledHostMutations.isNotEmpty &&
        (!(capabilities[common.Operation.OPERATION_QUERY_HOST_COMMAND]
                    ?.enabled ??
                false) ||
            !(capabilities[common.Operation.OPERATION_GET_HOST_SNAPSHOT]
                    ?.enabled ??
                false))) {
      throw const NetPilotControlV1Exception(
        'enabled Host mutations omitted their exact recovery capabilities',
      );
    }
    if (capabilities.values.any(
      (capability) => !_requestedOperations.contains(capability.operation),
    )) {
      throw const NetPilotControlV1Exception(
        'host returned an operation outside the requested control.v1 inventory',
      );
    }
    final tunnelArtifactCapability =
        capabilities[common.Operation.OPERATION_PREPARE_TUNNEL_ARTIFACT];
    final profileArtifactPreviewCapability =
        capabilities[common.Operation.OPERATION_PREVIEW_PROFILE_ARTIFACT];
    if (tunnelArtifactCapability == null ||
        !tunnelArtifactCapability.enabled ||
        !tunnelArtifactCapability.hasTunnelArtifactHostExecutionCapability() ||
        profileArtifactPreviewCapability == null ||
        !profileArtifactPreviewCapability.enabled ||
        !profileArtifactPreviewCapability
            .hasTunnelArtifactHostExecutionCapability() ||
        !equalTunnelArtifactHostExecutionCapabilities(
          tunnelArtifactCapability.tunnelArtifactHostExecutionCapability,
          profileArtifactPreviewCapability
              .tunnelArtifactHostExecutionCapability,
        )) {
      throw const NetPilotControlV1Exception(
        'negotiated artifact Host execution capability is unavailable',
      );
    }
    final reservedHostControl =
        negotiation.features.contains('reserved_host_control_v1');
    if (reservedHostControl &&
        const [
          common.Operation.OPERATION_STOP_TUNNEL,
          common.Operation.OPERATION_GET_HOST_SNAPSHOT,
          common.Operation.OPERATION_QUERY_HOST_COMMAND,
        ].any((operation) => !(capabilities[operation]?.enabled ?? false))) {
      throw const NetPilotControlV1Exception(
        'reserved Host control omitted an enabled Stop or authority read capability',
      );
    }
    return _NegotiatedControlV1(
      maxResponseBytes: limits.maxResponseBytes,
      defaultDeadline: Duration(milliseconds: limits.defaultDeadlineMs),
      capabilities: Map.unmodifiable(capabilities),
      tunnelArtifactHostExecutionCapability: tunnelArtifactCapability
          .tunnelArtifactHostExecutionCapability
          .clone(),
      executionGate: _ControlV1ExecutionGate(limits.maxInFlightRequests),
      stopExecutionGate: reservedHostControl
          ? _ControlV1ExecutionGate(1, maximumQueued: 1)
          : null,
      hostReadExecutionGate: reservedHostControl
          ? _ControlV1ExecutionGate(1, maximumQueued: 1)
          : null,
    );
  }

  control.RequestEnvelope _envelope({
    required int deadlineMs,
    common.NegotiateRequest? negotiate,
    control.ExecuteRequest? execute,
    common.CancelRequest? cancel,
    common.MutationRef? mutationRef,
    ProfileContentLeaseView? profileContentLease,
  }) {
    final requestId = _nextRequestId();
    return control.RequestEnvelope(
      protocolVersion: netPilotProtocolVersion,
      schemaFingerprint: netPilotSchemaFingerprint,
      requestId: requestId,
      deadlineUnixMs: Int64(deadlineMs),
      mutationRef: mutationRef?.clone(),
      profileContentLease: profileContentLease == null
          ? null
          : _profileContentLeaseProto(profileContentLease),
      negotiate: negotiate,
      execute: execute,
      cancel: cancel,
    );
  }

  common.MutationRef _newMutationRef(
    common.Operation operation,
    String payloadFingerprint,
  ) {
    final createdAt = _nowMs();
    final expiresAt = createdAt + _mutationRecoveryHorizonMs;
    if (createdAt <= 0 || expiresAt > _maxInt64) {
      throw const NetPilotControlV1Exception(
        'system clock cannot create a durable mutation reference',
      );
    }
    String nonce;
    do {
      nonce = List.generate(
        16,
        (_) => _random.nextInt(256).toRadixString(16).padLeft(2, '0'),
      ).join();
    } while (nonce == _zeroMutationNonce);
    return common.MutationRef(
      logicalId: 'm1:$createdAt:$expiresAt:$nonce',
      operation: operation,
      payloadFingerprint: payloadFingerprint,
      createdUnixMs: Int64(createdAt),
      expiresUnixMs: Int64(expiresAt),
    );
  }

  String _mutationPayloadFingerprint(control.ExecuteRequest execute) {
    if (execute.hasSetRuntimeTargetTransferPaused()) {
      return targetTransferControlFingerprint(execute);
    }
    if (isEnhancementCacheMutation(execute)) {
      return enhancementCacheMutationFingerprint(execute);
    }
    if (execute.hasConfirmEnhancementGrant() ||
        execute.hasRevokeEnhancementGrant()) {
      return enhancementGrantMutationFingerprint(execute);
    }
    if (execute.hasDeleteProfileRepairInput()) {
      return profileRepairInputDeletionFingerprint(
          execute.deleteProfileRepairInput);
    }
    if (isPersistentRepairMutation(execute)) {
      return persistentRepairMutationFingerprint(execute);
    }
    if (isTemporaryTargetMutation(execute)) {
      return temporaryTargetMutationFingerprint(execute);
    }
    final message = switch (execute.whichOperation()) {
      control.ExecuteRequest_Operation.setSelectorGroupSelection =>
        execute.setSelectorGroupSelection,
      control.ExecuteRequest_Operation.saveProfile => execute.saveProfile,
      control.ExecuteRequest_Operation.activateProfile =>
        execute.activateProfile,
      control.ExecuteRequest_Operation.renameProfile => execute.renameProfile,
      control.ExecuteRequest_Operation.deleteProfile => execute.deleteProfile,
      control.ExecuteRequest_Operation.applyProfileUpdate =>
        execute.applyProfileUpdate,
      control.ExecuteRequest_Operation.updateProfileSubscription =>
        execute.updateProfileSubscription,
      control.ExecuteRequest_Operation.updateAppVpnScope =>
        execute.updateAppVpnScope,
      control.ExecuteRequest_Operation.upsertRuntimePolicy =>
        execute.upsertRuntimePolicy,
      control.ExecuteRequest_Operation.upsertRuleOverlay =>
        execute.upsertRuleOverlay,
      control.ExecuteRequest_Operation.deleteRuleOverlay =>
        execute.deleteRuleOverlay,
      control.ExecuteRequest_Operation.clearDecisionCache =>
        execute.clearDecisionCache,
      control.ExecuteRequest_Operation.restoreDecisionCache =>
        execute.restoreDecisionCache,
      control.ExecuteRequest_Operation.clearRuntimeTargetEvidence =>
        execute.clearRuntimeTargetEvidence,
      control.ExecuteRequest_Operation.clearRuntimeDiagnostics =>
        execute.clearRuntimeDiagnostics,
      control.ExecuteRequest_Operation.updateUiPreferences =>
        execute.updateUiPreferences,
      control.ExecuteRequest_Operation.applyTunnelPreferences =>
        execute.applyTunnelPreferences,
      control.ExecuteRequest_Operation.startTunnel => execute.startTunnel,
      control.ExecuteRequest_Operation.stopTunnel => execute.stopTunnel,
      control.ExecuteRequest_Operation.recoverTunnelSession =>
        execute.recoverTunnelSession,
      _ => throw const NetPilotControlV1Exception(
          'typed mutation has no canonical payload contract',
        ),
    };
    final canonical = _goJsonValue(_canonicalTypedMutationMessage(message));
    return 'sha256:${sha256.convert(utf8.encode(canonical))}';
  }

  /// Mirrors Core's protobuf-reflection fingerprint contract exactly: proto
  /// field names, enum symbols, scalar presence, list order and recursively
  /// lexical object keys. Envelope metadata and MutationRef are excluded.
  SplayTreeMap<String, Object?> _canonicalTypedMutationMessage(
    protobuf.GeneratedMessage message,
  ) {
    final result = SplayTreeMap<String, Object?>();
    final fields = message.info_.fieldInfo.values;
    for (final field in fields) {
      final value = message.getField(field.tagNumber);
      // Field 5 is an optional Start fence. Empty retains the original
      // canonical payload even when an empty scalar was explicitly set.
      if (message is reads.StartTunnelRequest &&
          field.tagNumber == 5 &&
          value == '') {
        continue;
      }
      if (field.isRepeated) {
        final values = value as List;
        if (values.isNotEmpty) {
          result[field.protoName] = values
              .map((item) => _canonicalTypedMutationValue(field, item))
              .toList(growable: false);
        }
        continue;
      }
      if (!message.hasField(field.tagNumber)) {
        continue;
      }
      result[field.protoName] = _canonicalTypedMutationValue(field, value);
    }
    return result;
  }

  Object? _canonicalTypedMutationValue(
    protobuf.FieldInfo field,
    Object? value,
  ) {
    if (field.isGroupOrMessage) {
      return _canonicalTypedMutationMessage(
        value! as protobuf.GeneratedMessage,
      );
    }
    if (field.isEnum) {
      return (value! as protobuf.ProtobufEnum).name;
    }
    if (value is Int64) {
      if (field.type == protobuf.PbFieldType.OU6) {
        return BigInt.parse(value.toStringUnsigned());
      }
      return value.toInt();
    }
    if (value is Uint8List) {
      return base64Encode(value);
    }
    return value;
  }

  String _goJsonValue(Object? value) {
    if (value == null) {
      return 'null';
    }
    if (value is String) {
      return _goJsonString(value);
    }
    if (value is bool || value is num || value is BigInt) {
      return value.toString();
    }
    if (value is List) {
      return '[${value.map(_goJsonValue).join(',')}]';
    }
    if (value is Map<String, Object?>) {
      final sorted = SplayTreeMap<String, Object?>.from(value);
      return '{${sorted.entries.map((entry) => '${_goJsonString(entry.key)}:${_goJsonValue(entry.value)}').join(',')}}';
    }
    throw const NetPilotControlV1Exception(
      'typed mutation contains a value without a canonical JSON encoding',
    );
  }

  String _goJsonString(String value) => goControlV1JsonString(value);

  common.MutationReceipt _mutationReceipt(
    control.ExecuteResponse response,
    control.ExecuteResponse_Result result,
  ) {
    switch (result) {
      case control.ExecuteResponse_Result.setSelectorGroupSelection:
        return response.setSelectorGroupSelection.mutation;
      case control.ExecuteResponse_Result.setRuntimeTargetTransferPaused:
        return response.setRuntimeTargetTransferPaused.mutation;
      case control.ExecuteResponse_Result.clearRuntimeEnhancementTargetCache:
        return response.clearRuntimeEnhancementTargetCache.mutation;
      case control.ExecuteResponse_Result.restoreRuntimeEnhancementTargetCache:
        return response.restoreRuntimeEnhancementTargetCache.mutation;
      case control.ExecuteResponse_Result.confirmEnhancementGrant:
        return response.confirmEnhancementGrant.mutation;
      case control.ExecuteResponse_Result.revokeEnhancementGrant:
        return response.revokeEnhancementGrant.mutation;
      case control.ExecuteResponse_Result.saveProfile:
        return response.saveProfile.mutation;
      case control.ExecuteResponse_Result.activateProfile:
        return response.activateProfile.mutation;
      case control.ExecuteResponse_Result.renameProfile:
        return response.renameProfile.mutation;
      case control.ExecuteResponse_Result.deleteProfile:
        return response.deleteProfile.mutation;
      case control.ExecuteResponse_Result.applyProfileUpdate:
        return response.applyProfileUpdate.mutation;
      case control.ExecuteResponse_Result.deleteProfileRepairInput:
        return response.deleteProfileRepairInput.mutation;
      case control.ExecuteResponse_Result.updateProfileSubscription:
        return response.updateProfileSubscription.mutation;
      case control.ExecuteResponse_Result.updateAppVpnScope:
        return response.updateAppVpnScope.mutation;
      case control.ExecuteResponse_Result.upsertRuntimePolicy:
        return response.upsertRuntimePolicy.mutation;
      case control.ExecuteResponse_Result.upsertRuleOverlay:
        return response.upsertRuleOverlay.mutation;
      case control.ExecuteResponse_Result.deleteRuleOverlay:
        return response.deleteRuleOverlay.mutation;
      case control.ExecuteResponse_Result.clearDecisionCache:
        return response.clearDecisionCache.mutation;
      case control.ExecuteResponse_Result.restoreDecisionCache:
        return response.restoreDecisionCache.mutation;
      case control.ExecuteResponse_Result.applyRuntimePersistentRepair:
        return response.applyRuntimePersistentRepair.mutation;
      case control.ExecuteResponse_Result.revokeRuntimePersistentRepair:
        return response.revokeRuntimePersistentRepair.mutation;
      case control.ExecuteResponse_Result.setRuntimePersistentRepairEnabled:
        return response.setRuntimePersistentRepairEnabled.mutation;
      case control.ExecuteResponse_Result.applyRuntimeTemporaryTargetRoute:
        return response.applyRuntimeTemporaryTargetRoute.mutation;
      case control.ExecuteResponse_Result.revokeRuntimeTemporaryTargetRoute:
        return response.revokeRuntimeTemporaryTargetRoute.mutation;
      case control.ExecuteResponse_Result.clearRuntimeTargetEvidence:
        return response.clearRuntimeTargetEvidence.mutation;
      case control.ExecuteResponse_Result.clearRuntimeDiagnostics:
        return response.clearRuntimeDiagnostics.mutation;
      default:
        throw const NetPilotControlV1Exception(
          'typed mutation response has no receipt contract',
        );
    }
  }

  void _validateCommittedMutationReceipt(
    common.MutationReceipt receipt,
    common.MutationRef expected,
  ) {
    if (!receipt.hasRef() ||
        receipt.state != common.MutationState.MUTATION_STATE_COMMITTED ||
        !receipt.hasStateVersion() ||
        receipt.terminalUnixMs <= Int64.ZERO ||
        !_sameMutationRef(receipt.ref, expected)) {
      throw const NetPilotControlV1Exception(
        'host returned an invalid logical mutation receipt',
      );
    }
    controlV1StateVersionView(receipt.stateVersion);
  }

  bool _sameMutationRef(common.MutationRef left, common.MutationRef right) =>
      left.logicalId == right.logicalId &&
      left.operation == right.operation &&
      left.payloadFingerprint == right.payloadFingerprint &&
      left.createdUnixMs == right.createdUnixMs &&
      left.expiresUnixMs == right.expiresUnixMs;

  NetPilotMutationStatus _mutationStatus(common.MutationReceipt receipt) {
    if (!receipt.hasRef() ||
        !_validMutationRef(receipt.ref) ||
        !_payloadFingerprintPattern.hasMatch(
          receipt.ref.payloadFingerprint,
        ) ||
        !_coreMutationOperations.contains(receipt.ref.operation) ||
        receipt.ref.createdUnixMs <= Int64.ZERO ||
        receipt.ref.expiresUnixMs <= receipt.ref.createdUnixMs ||
        receipt.ref.expiresUnixMs - receipt.ref.createdUnixMs >
            Int64(_mutationRecoveryHorizonMs) ||
        receipt.state == common.MutationState.MUTATION_STATE_UNSPECIFIED) {
      throw const NetPilotControlV1Exception(
        'host returned an invalid logical mutation status',
      );
    }
    final terminal = {
      common.MutationState.MUTATION_STATE_COMMITTED,
      common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
      common.MutationState.MUTATION_STATE_OUTCOME_EVICTED,
      common.MutationState.MUTATION_STATE_EXPIRED,
    }.contains(receipt.state);
    if (terminal !=
            (receipt.hasStateVersion() &&
                receipt.terminalUnixMs > Int64.ZERO) ||
        (!terminal && receipt.terminalUnixMs != Int64.ZERO) ||
        receipt.terminalUnixMs > receipt.ref.expiresUnixMs) {
      throw const NetPilotControlV1Exception(
        'host returned inconsistent logical mutation terminal metadata',
      );
    }
    return NetPilotMutationStatus(
      handle: NetPilotMutationHandle(receipt.ref),
      state: receipt.state,
      stateVersion: receipt.hasStateVersion()
          ? controlV1StateVersionView(receipt.stateVersion)
          : null,
      terminalUnixMs: receipt.terminalUnixMs.toInt(),
    );
  }

  bool _validMutationRef(common.MutationRef ref) {
    final match = _logicalMutationIdPattern.firstMatch(ref.logicalId);
    final createdAt = int.tryParse(match?.group(1) ?? '');
    final expiresAt = int.tryParse(match?.group(2) ?? '');
    final nonce = match?.group(3);
    return match != null &&
        createdAt != null &&
        expiresAt != null &&
        nonce != _zeroMutationNonce &&
        createdAt == ref.createdUnixMs.toInt() &&
        expiresAt == ref.expiresUnixMs.toInt() &&
        createdAt > 0 &&
        expiresAt > createdAt &&
        expiresAt - createdAt <= _mutationRecoveryHorizonMs;
  }

  int _deadlineMs(
    _NegotiatedControlV1 negotiated, {
    Duration? timeout,
  }) {
    return _nowMs() + (timeout ?? negotiated.defaultDeadline).inMilliseconds;
  }

  Future<reads.PutProfileContentResponse> _executePutProfileContent(
    reads.PutProfileContentRequest request,
  ) async {
    return (await _execute(
      common.Operation.OPERATION_PUT_PROFILE_CONTENT,
      control.ExecuteRequest(putProfileContent: request),
      control.ExecuteResponse_Result.putProfileContent,
    ))
        .putProfileContent;
  }

  Future<reads.PutProfileContentResponse> _queryPutProfileContent(
    ProfileContentLeaseView lease,
  ) async {
    final request = reads.PutProfileContentRequest(
      query: reads.QueryPutProfileContentRequest(
        lease: _profileContentLeaseProto(lease),
      ),
    );
    try {
      return await _executePutProfileContent(request);
    } on _NetPilotControlV1TransportException {
      return _executePutProfileContent(request);
    }
  }

  Future<reads.PutProfileContentResponse> _putProfileContentWithRecovery({
    required ProfileContentLeaseView lease,
    required reads.PutProfileContentRequest request,
    required bool Function(reads.PutProfileContentResponse response)
        acceptsRecovered,
  }) async {
    try {
      return await _executePutProfileContent(request);
    } on _NetPilotControlV1TransportException {
      try {
        final recovered = await _queryPutProfileContent(lease);
        _validatePutProfileContentResponse(recovered, lease: lease);
        if (acceptsRecovered(recovered)) {
          return recovered;
        }
      } on NetPilotControlV1Exception catch (error) {
        if (error.code != common.ErrorCode.ERROR_CODE_NOT_FOUND) {
          rethrow;
        }
      }
      // The query proved that the action was not accepted. Replay the exact
      // request (same lease, offset, chunk and chunk hash) once.
      return _executePutProfileContent(request);
    }
  }

  void _validatePutProfileContentResponse(
    reads.PutProfileContentResponse response, {
    required ProfileContentLeaseView lease,
    reads.PutProfileContentState? expectedState,
    int? expectedBytesReceived,
  }) {
    if (!response.hasLease() ||
        !response.hasState() ||
        !response.hasBytesReceived() ||
        !response.hasReplayed() ||
        !_sameProfileContentLease(response.lease, lease) ||
        response.state ==
            reads
                .PutProfileContentState.PUT_PROFILE_CONTENT_STATE_UNSPECIFIED) {
      throw const NetPilotControlV1Exception(
        'put profile content response is inconsistent',
      );
    }
    final bytesReceived = response.bytesReceived.toInt();
    if (bytesReceived < 0 ||
        bytesReceived > lease.descriptor.contentSizeBytes ||
        (expectedState != null && response.state != expectedState) ||
        (expectedBytesReceived != null &&
            bytesReceived != expectedBytesReceived)) {
      throw const NetPilotControlV1Exception(
        'put profile content response has invalid progress',
      );
    }
  }

  reads.ProfileContentDescriptor _profileContentDescriptorProto(
    ProfileContentDescriptorView descriptor,
  ) {
    return reads.ProfileContentDescriptor(
      contentSizeBytes: Int64(descriptor.contentSizeBytes),
      contentSha256: descriptor.contentSha256,
    );
  }

  reads.ProfileContentLease _profileContentLeaseProto(
    ProfileContentLeaseView lease,
  ) {
    return reads.ProfileContentLease(
      opaqueToken: lease.opaqueToken,
      descriptor: _profileContentDescriptorProto(lease.descriptor),
      createdUnixMs: Int64(lease.createdUnixMs),
      expiresUnixMs: Int64(lease.expiresUnixMs),
    );
  }

  bool _sameProfileContentLease(
    reads.ProfileContentLease value,
    ProfileContentLeaseView expected,
  ) {
    return value.hasOpaqueToken() &&
        value.opaqueToken == expected.opaqueToken &&
        value.hasDescriptor() &&
        value.descriptor.hasContentSizeBytes() &&
        value.descriptor.contentSizeBytes.toInt() ==
            expected.descriptor.contentSizeBytes &&
        value.descriptor.hasContentSha256() &&
        value.descriptor.contentSha256 == expected.descriptor.contentSha256 &&
        value.hasCreatedUnixMs() &&
        value.createdUnixMs.toInt() == expected.createdUnixMs &&
        value.hasExpiresUnixMs() &&
        value.expiresUnixMs.toInt() == expected.expiresUnixMs;
  }

  String _newProfileContentLeaseToken() {
    String nonce;
    do {
      nonce = List.generate(
        16,
        (_) => _random.nextInt(256).toRadixString(16).padLeft(2, '0'),
      ).join();
    } while (nonce == _zeroMutationNonce);
    return 'pc1:$nonce';
  }

  void _validateProfileContentLease(
    ProfileContentLeaseView lease, {
    bool allowExpired = false,
  }) {
    final tokenBytes = Uint8List.fromList(utf8.encode(lease.opaqueToken));
    try {
      final now = _nowMs();
      if (lease.opaqueToken.isEmpty ||
          lease.opaqueToken != lease.opaqueToken.trim() ||
          tokenBytes.length > _profileContentLeaseTokenMaxBytes ||
          RegExp(r'[\u0000-\u001F\u007F]').hasMatch(lease.opaqueToken) ||
          lease.createdUnixMs <= 0 ||
          lease.expiresUnixMs <= lease.createdUnixMs ||
          lease.expiresUnixMs - lease.createdUnixMs >
              _profileContentLeaseMaxLifetimeMs ||
          lease.createdUnixMs > now + _profileContentLeaseClockSkewMs ||
          (!allowExpired && lease.expiresUnixMs <= now)) {
        throw const NetPilotControlV1Exception(
          'profile content lease is invalid or expired',
        );
      }
      _validateProfileContentDescriptor(lease.descriptor);
    } finally {
      tokenBytes.fillRange(0, tokenBytes.length, 0);
    }
  }

  void _validateProfileContentDescriptor(
    ProfileContentDescriptorView descriptor,
  ) {
    if (descriptor.contentSizeBytes <= 0 ||
        descriptor.contentSizeBytes > _profileTransferMaxBytes ||
        !_profileContentSha256Pattern.hasMatch(descriptor.contentSha256)) {
      throw const NetPilotControlV1Exception(
        'profile content descriptor is invalid',
      );
    }
  }

  ProfileContentDescriptorView _profileContentDescriptor(String content) {
    final bytes = Uint8List.fromList(utf8.encode(content));
    try {
      return ProfileContentDescriptorView(
        contentSizeBytes: bytes.length,
        contentSha256: 'sha256:${sha256.convert(bytes)}',
      );
    } finally {
      bytes.fillRange(0, bytes.length, 0);
    }
  }

  void _validateProfileSaveFence({
    required String? profileId,
    required String? expectedProfileContentSha256,
  }) {
    if (profileId == null) {
      if (expectedProfileContentSha256 != null) {
        throw const NetPilotControlV1Exception(
          'new profile save must not carry an old content hash',
        );
      }
      return;
    }
    if (expectedProfileContentSha256 == null ||
        !_profileContentSha256Pattern.hasMatch(expectedProfileContentSha256)) {
      throw const NetPilotControlV1Exception(
        'profile update requires the expected old content hash',
      );
    }
  }

  void _validateProfileArtifactPreviewBase({
    required String? baseProfileId,
    required String? expectedBaseProfileContentSha256,
  }) {
    if ((baseProfileId == null) != (expectedBaseProfileContentSha256 == null)) {
      throw const NetPilotControlV1Exception(
        'profile artifact preview base fields must be supplied together',
      );
    }
    if (baseProfileId == null) {
      return;
    }
    _validateProfileId(baseProfileId);
    if (!_profileContentSha256Pattern
        .hasMatch(expectedBaseProfileContentSha256!)) {
      throw const NetPilotControlV1Exception(
        'profile artifact preview base content hash is invalid',
      );
    }
  }

  void _validateProfileSourceName(String sourceName) {
    final bytes = Uint8List.fromList(utf8.encode(sourceName));
    try {
      if (sourceName.trim().isEmpty ||
          sourceName.trim() != sourceName ||
          bytes.length > _profileSourceNameMaxBytes ||
          RegExp(r'[\u0000-\u001F\u007F]').hasMatch(sourceName)) {
        throw const NetPilotControlV1Exception(
          'profile source name is invalid',
        );
      }
    } finally {
      bytes.fillRange(0, bytes.length, 0);
    }
  }

  void _validateProfileContent(String sourceName, String content) {
    _validateProfileSourceName(sourceName);
    final bytes = Uint8List.fromList(utf8.encode(content));
    try {
      if (content.trim().isEmpty ||
          bytes.isEmpty ||
          bytes.length > _profileContentMaxBytes) {
        throw const NetPilotControlV1Exception('profile content is invalid');
      }
    } finally {
      bytes.fillRange(0, bytes.length, 0);
    }
  }

  void _validateProfileId(String profileId) {
    if (profileId.trim().isEmpty ||
        profileId.trim() != profileId ||
        profileId.length > 256 ||
        RegExp(r'[\u0000-\u001F\u007F]').hasMatch(profileId)) {
      throw const NetPilotControlV1Exception('profile ID is invalid');
    }
  }

  reads.ProfileCatalogMutationOwner _profileCatalogMutationOwner(
    ProfileCatalogMutationOwnerView owner,
  ) {
    _validateProfileId(owner.catalogActiveProfileId);
    _validateProfileId(owner.summary.id);
    _validateProfileSourceName(owner.summary.sourceName);
    return reads.ProfileCatalogMutationOwner(
      catalogStateVersion: common.StateVersion(
        lineage: owner.catalogStateVersion.lineage,
        generation: Int64(owner.catalogStateVersion.generation),
      ),
      catalogActiveProfileId: owner.catalogActiveProfileId,
      // ProfileSummary has implicit proto3 scalar presence. Dart retains a
      // setter's false/zero/empty value in hasField(), unlike Go and Android;
      // omit those defaults so the owner fingerprint agrees across hosts.
      summary: reads.ProfileSummary(
        id: owner.summary.id,
        sourceName: owner.summary.sourceName,
        engine: owner.summary.engine,
        configHash:
            owner.summary.configHash.isEmpty ? null : owner.summary.configHash,
        importedUnixSeconds: owner.summary.importedAt == 0
            ? null
            : Int64(owner.summary.importedAt),
        updatedUnixSeconds: owner.summary.updatedAt == 0
            ? null
            : Int64(owner.summary.updatedAt),
        nodeCount:
            owner.summary.nodeCount == 0 ? null : owner.summary.nodeCount,
        proxyGroupCount: owner.summary.proxyGroupCount == 0
            ? null
            : owner.summary.proxyGroupCount,
        ruleCount:
            owner.summary.ruleCount == 0 ? null : owner.summary.ruleCount,
        warningCount:
            owner.summary.warningCount == 0 ? null : owner.summary.warningCount,
        active: owner.summary.active ? true : null,
        contentSizeBytes: Int64(owner.summary.contentSizeBytes),
        contentSha256: owner.summary.contentSha256,
      ),
    );
  }

  void _validateRuntimeReadLimit(int value, int maximum, String field) {
    if (value <= 0 || value > maximum) {
      throw NetPilotControlV1Exception('$field is outside the typed bound');
    }
  }

  void _validateRuntimeIdentifier(String value, String field) {
    if (value.trim().isEmpty || value.trim() != value || value.length > 256) {
      throw NetPilotControlV1Exception('$field is invalid');
    }
  }

  reads.RuntimePolicyCommand _runtimePolicyCommand(RuntimePolicyView policy) {
    if (policy.candidatePaths.isEmpty ||
        policy.candidatePaths.length > _runtimeCommandPathLimit ||
        policy.cacheTtlSeconds <= 0 ||
        policy.suspectThreshold <= 0 ||
        policy.probeTimeoutMs <= 0 ||
        policy.probeExpected.trim().isEmpty ||
        policy.probeExpected.trim() != policy.probeExpected ||
        policy.bandwidthBytes <= 0) {
      throw const NetPilotControlV1Exception(
        'runtime policy command is invalid',
      );
    }
    return reads.RuntimePolicyCommand(
      enabled: policy.enabled,
      candidatePaths: policy.candidatePaths.map(_runtimePathRef),
      strategy: _runtimeStrategy(policy.strategy),
      logLevel: _runtimeLogLevel(policy.logLevel),
      cacheTtlSeconds: Int64(policy.cacheTtlSeconds),
      suspectThreshold: policy.suspectThreshold,
      probeTimeoutMs: policy.probeTimeoutMs,
      probeExpected: policy.probeExpected,
      bandwidthBytes: Int64(policy.bandwidthBytes),
    );
  }

  reads.RuleOverlayCommand _ruleOverlayCommand(RuleOverlayDraft draft) {
    if (draft.id.isNotEmpty) {
      _validateRuntimeIdentifier(draft.id, 'rule ID');
    }
    if (draft.candidatePaths.length > _runtimeCommandPathLimit ||
        draft.cacheTtlSeconds <= 0 ||
        (draft.candidatePaths.isEmpty && draft.fixedPath == null)) {
      throw const NetPilotControlV1Exception(
        'runtime rule overlay command is invalid',
      );
    }
    return reads.RuleOverlayCommand(
      name: draft.name.isEmpty ? null : draft.name,
      enabled: draft.enabled,
      kind: _runtimeMatchKind(draft.kind),
      value: draft.value.isEmpty ? null : draft.value,
      candidatePaths: draft.candidatePaths.map(_runtimePathRef),
      strategy: _runtimeStrategy(draft.strategy),
      cacheTtlSeconds: Int64(draft.cacheTtlSeconds),
      fixedPath:
          draft.fixedPath == null ? null : _runtimePathRef(draft.fixedPath!),
    );
  }

  reads.PathRef _runtimePathRef(PathRefView path) {
    final type = switch (path.type) {
      'direct' => reads.PathType.PATH_TYPE_DIRECT,
      'proxy_group' => reads.PathType.PATH_TYPE_PROXY_GROUP,
      'node' => reads.PathType.PATH_TYPE_NODE,
      _ => throw const NetPilotControlV1Exception(
          'runtime path type is unsupported',
        ),
    };
    if (path.name.trim() != path.name ||
        (type == reads.PathType.PATH_TYPE_DIRECT
            ? path.name.isNotEmpty
            : path.name.isEmpty)) {
      throw const NetPilotControlV1Exception('runtime path name is invalid');
    }
    return reads.PathRef(
      type: type,
      name: path.name.isEmpty ? null : path.name,
    );
  }

  reads.RuntimeStrategy _runtimeStrategy(String value) {
    return switch (value) {
      'balanced' => reads.RuntimeStrategy.RUNTIME_STRATEGY_BALANCED,
      'manual_order' => reads.RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER,
      'latency_first' => reads.RuntimeStrategy.RUNTIME_STRATEGY_LATENCY_FIRST,
      'bandwidth_first' =>
        reads.RuntimeStrategy.RUNTIME_STRATEGY_BANDWIDTH_FIRST,
      'sticky' => reads.RuntimeStrategy.RUNTIME_STRATEGY_STICKY,
      _ => throw const NetPilotControlV1Exception(
          'runtime strategy is unsupported',
        ),
    };
  }

  reads.RuntimeLogLevel _runtimeLogLevel(String value) {
    return switch (value) {
      'error' => reads.RuntimeLogLevel.RUNTIME_LOG_LEVEL_ERROR,
      'info' => reads.RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO,
      'debug' => reads.RuntimeLogLevel.RUNTIME_LOG_LEVEL_DEBUG,
      _ => throw const NetPilotControlV1Exception(
          'runtime log level is unsupported',
        ),
    };
  }

  reads.RuntimeMatchKind _runtimeMatchKind(String? value) {
    return switch (value) {
      'MATCH' => reads.RuntimeMatchKind.RUNTIME_MATCH_KIND_MATCH,
      'DOMAIN' => reads.RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN,
      'DOMAIN-SUFFIX' =>
        reads.RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN_SUFFIX,
      'DOMAIN-KEYWORD' =>
        reads.RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN_KEYWORD,
      'IP-CIDR' => reads.RuntimeMatchKind.RUNTIME_MATCH_KIND_IP_CIDR,
      'IP-CIDR6' => reads.RuntimeMatchKind.RUNTIME_MATCH_KIND_IP_CIDR6,
      _ => throw const NetPilotControlV1Exception(
          'runtime match kind is unsupported',
        ),
    };
  }

  void _validateRuntimeMutationResponse(
    reads.RuntimeMutationResponse response, {
    required String expectedProfileId,
  }) {
    _validatedMutationProfileId(
      response.profileId,
      expected: expectedProfileId,
    );
    if (!response.hasMutation()) {
      throw const NetPilotControlV1Exception(
        'runtime mutation response omitted its durable receipt',
      );
    }
  }

  RuntimeMutationCommit _runtimeMutationCommit(
    reads.RuntimeMutationResponse response, {
    required String expectedProfileId,
  }) {
    _validateRuntimeMutationResponse(
      response,
      expectedProfileId: expectedProfileId,
    );
    return RuntimeMutationCommit(
      profileId: response.profileId,
      handle: NetPilotMutationHandle(response.mutation.ref),
      stateVersion: controlV1StateVersionView(response.mutation.stateVersion),
    );
  }

  ProfileMutationCommit _profileMutationCommit(
    String profileId,
    common.MutationReceipt receipt, {
    String? expectedProfileId,
  }) {
    _validatedMutationProfileId(
      profileId,
      expected: expectedProfileId,
    );
    if (!receipt.hasRef() ||
        !receipt.hasStateVersion() ||
        receipt.state != common.MutationState.MUTATION_STATE_COMMITTED) {
      throw const NetPilotControlV1Exception(
        'profile mutation response omitted its durable committed receipt',
      );
    }
    return ProfileMutationCommit(
      profileId: profileId,
      handle: NetPilotMutationHandle(receipt.ref),
      stateVersion: controlV1StateVersionView(receipt.stateVersion),
    );
  }

  String _validatedMutationProfileId(
    String profileId, {
    String? expected,
  }) {
    if (profileId.trim().isEmpty ||
        profileId.trim() != profileId ||
        profileId.length > 256) {
      throw const NetPilotControlV1Exception(
        'mutation response profile ID is invalid',
      );
    }
    if (expected != null && profileId != expected) {
      throw const NetPilotControlV1Exception(
        'mutation response profile ID does not match the request',
      );
    }
    return profileId;
  }

  String _nextRequestId() {
    final supplied = _requestId?.call();
    final requestId = supplied ?? _generatedRequestId();
    if (!_requestIdPattern.hasMatch(requestId) ||
        _recentRequestIds.contains(requestId)) {
      throw const NetPilotControlV1Exception(
        'binary bridge request ID is invalid or was already used',
      );
    }
    _recentRequestIds.add(requestId);
    if (_recentRequestIds.length > _requestIdLedgerLimit) {
      _recentRequestIds.remove(_recentRequestIds.first);
    }
    return requestId;
  }

  String _generatedRequestId() {
    _requestSequence += 1;
    return 'np-${_nowMs().toRadixString(16)}-$_requestSessionEntropy-${_requestSequence.toRadixString(16)}';
  }

  Future<control.ResponseEnvelope> _roundTrip(
    control.RequestEnvelope request, {
    Uint8List? encodedRequest,
    required Duration timeout,
    required int maxResponseBytes,
    void Function()? onEnvelopeSent,
  }) async {
    final requestBytes =
        encodedRequest ?? Uint8List.fromList(request.writeToBuffer());
    final ownsRequestBytes = encodedRequest == null;
    try {
      if (requestBytes.isEmpty ||
          requestBytes.length > _compiledMaxRequestBytes) {
        throw const NetPilotControlV1Exception(
          'binary bridge request violates the compiled size limit',
        );
      }
      Uint8List? ownedResponseBytes;
      try {
        late final Uint8List responseBytes;
        try {
          onEnvelopeSent?.call();
          responseBytes = await _exchange(requestBytes, timeout);
          ownedResponseBytes = responseBytes;
        } catch (error) {
          throw _NetPilotControlV1TransportException(
            'binary bridge transport failed: $error',
          );
        }
        if (responseBytes.isEmpty || responseBytes.length > maxResponseBytes) {
          throw const NetPilotControlV1Exception(
            'binary bridge response violates the negotiated size limit',
          );
        }
        late final control.ResponseEnvelope response;
        try {
          // Generated protobuf parsing copies bytes into the returned message. The transport-owned
          // backing store can therefore be scrubbed once envelope validation has completed.
          response = control.ResponseEnvelope.fromBuffer(responseBytes);
        } catch (_) {
          throw const NetPilotControlV1Exception(
            'binary bridge response is not a valid ResponseEnvelope',
          );
        }
        _validateResponseEnvelope(request, response);
        if (response.whichResponse() ==
            control.ResponseEnvelope_Response.error) {
          final error = response.error;
          if (error.code == common.ErrorCode.ERROR_CODE_UNSPECIFIED ||
              error.origin == common.ErrorOrigin.ERROR_ORIGIN_UNSPECIFIED ||
              error.message.trim().isEmpty) {
            throw const NetPilotControlV1Exception(
              'host returned a malformed structured error',
            );
          }
          throw NetPilotControlV1Exception.withFieldViolations(
            error.message,
            code: error.code,
            origin: error.origin,
            retryable: error.retryable,
            activityRequestBrokerCode: error.metadata['broker_code'],
            fieldViolations: {
              for (final violation in error.fieldViolations)
                violation.field_1: violation.description,
            },
          );
        }
        return response;
      } finally {
        ownedResponseBytes?.fillRange(0, ownedResponseBytes.length, 0);
      }
    } finally {
      if (ownsRequestBytes) {
        requestBytes.fillRange(0, requestBytes.length, 0);
      }
    }
  }

  void _validateResponseEnvelope(
    control.RequestEnvelope request,
    control.ResponseEnvelope response,
  ) {
    if (!response.hasProtocolVersion() ||
        response.protocolVersion != netPilotProtocolVersion ||
        !response.hasSchemaFingerprint() ||
        response.schemaFingerprint != netPilotSchemaFingerprint ||
        !response.hasRequestId() ||
        response.requestId != request.requestId ||
        !response.hasCompletedUnixMs() ||
        response.completedUnixMs <= Int64.ZERO ||
        response.whichResponse() == control.ResponseEnvelope_Response.notSet) {
      throw const NetPilotControlV1Exception(
        'host response envelope failed strict correlation validation',
      );
    }
    if (request.hasDeadlineUnixMs() &&
        response.whichResponse() != control.ResponseEnvelope_Response.error &&
        response.completedUnixMs >= request.deadlineUnixMs) {
      throw const NetPilotControlV1Exception(
        'host returned success after the request deadline',
      );
    }
    if (request.hasTraceContext() != response.hasTraceContext()) {
      throw const NetPilotControlV1Exception(
        'host response changed trace context presence',
      );
    }
    if (request.hasTraceContext()) {
      final requestTrace = request.traceContext.traceparent;
      final responseTrace = response.traceContext.traceparent;
      if (_traceId(requestTrace) == null ||
          _traceId(requestTrace) != _traceId(responseTrace)) {
        throw const NetPilotControlV1Exception(
          'host response did not preserve the request trace ID',
        );
      }
    }
  }

  String? _traceId(String traceparent) {
    final match = RegExp(
      r'^00-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})$',
    ).firstMatch(traceparent);
    return match?.group(1);
  }

  static const _compiledMaxRequestBytes = 64 * 1024;
  static const _compiledMaxResponseBytes = 2 * 1024 * 1024;
  static const _compiledMaxInFlightRequests = 2;
  static const _maxDeadlineMs = 120 * 1000;
  static const _mutationRecoveryHorizonMs = 30 * 24 * 60 * 60 * 1000;
  static const _maxInt64 = 0x7fffffffffffffff;
  static const _zeroMutationNonce = '00000000000000000000000000000000';
  static const _requestIdLedgerLimit = 256;
  static const _runtimeObservationLimit = 200;
  static const _runtimeMetricSampleLimit = 200;
  static const _runtimeChangeHistoryLimit = 50;
  static const _runtimeCommandPathLimit = runtimePolicyPathLimit;
  static const _profileContentMaxBytes = 1024 * 1024;
  static const _profileTransferMaxBytes = 4 * 1024 * 1024;
  static const _profileContentChunkMaxBytes = 48 * 1024;
  static const _profileContentLeaseTokenMaxBytes = 256;
  static const _profileContentLeaseLifetimeMs = 10 * 60 * 1000;
  static const _profileContentLeaseMaxLifetimeMs = 30 * 60 * 1000;
  static const _profileContentLeaseClockSkewMs = 2 * 60 * 1000;
  static const _profileSourceNameMaxBytes = 255;
  static final _requestIdPattern = RegExp(r'^[A-Za-z0-9._:-]{1,64}$');
  static final _logicalMutationIdPattern =
      RegExp(r'^m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$');
  static final _payloadFingerprintPattern = RegExp(r'^sha256:[0-9a-f]{64}$');
  static final _profileContentSha256Pattern = RegExp(r'^sha256:[0-9a-f]{64}$');
  static const _coreMutationOperations = <common.Operation>{
    common.Operation.OPERATION_SET_SELECTOR_GROUP_SELECTION,
    common.Operation.OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED,
    common.Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
    common.Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
    common.Operation.OPERATION_DELETE_PROFILE_REPAIR_INPUT,
    common.Operation.OPERATION_APPLY_PROFILE_UPDATE,
    common.Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
    common.Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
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
    common.Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE,
    common.Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE,
    common.Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE,
    common.Operation.OPERATION_APPLY_RUNTIME_PERSISTENT_REPAIR,
    common.Operation.OPERATION_REVOKE_RUNTIME_PERSISTENT_REPAIR,
    common.Operation.OPERATION_SET_RUNTIME_PERSISTENT_REPAIR_ENABLED,
    common.Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,
    common.Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,
    common.Operation.OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY,
  };
  static const _hostMutationOperations = <common.Operation>{
    common.Operation.OPERATION_UPDATE_UI_PREFERENCES,
    common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES,
    common.Operation.OPERATION_START_TUNNEL,
    common.Operation.OPERATION_STOP_TUNNEL,
    common.Operation.OPERATION_RECOVER_TUNNEL_SESSION,
  };
  static const _hostSnapshotCommandStates = <common.MutationState>{
    common.MutationState.MUTATION_STATE_RESERVED,
    common.MutationState.MUTATION_STATE_RUNNING,
    common.MutationState.MUTATION_STATE_UNKNOWN,
  };
  static final _durableMutationOperations = <common.Operation>{
    ..._coreMutationOperations,
    ..._hostMutationOperations,
  };
  static const _transportReplaySafeReadOperations = <common.Operation>{
    common.Operation.OPERATION_LIST_PROFILES,
    common.Operation.OPERATION_GET_PROFILE_CONTENT,
    common.Operation.OPERATION_GET_PROFILE_DETAIL,
    common.Operation.OPERATION_LIST_BUILT_IN_POLICIES,
    common.Operation.OPERATION_GET_RUNTIME_CONFIG,
    common.Operation.OPERATION_LIST_RUNTIME_OBSERVATIONS,
    common.Operation.OPERATION_READ_RUNTIME_TARGET_EVIDENCE,
    common.Operation.OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS,
    common.Operation.OPERATION_READ_ENHANCEMENT_GRANTS,
    common.Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES,
    common.Operation.OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR,
    common.Operation.OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE,
    common.Operation.OPERATION_LIST_RUNTIME_METRIC_SAMPLES,
    common.Operation.OPERATION_LIST_RUNTIME_CHANGES,
    common.Operation.OPERATION_QUERY_MUTATION,
    common.Operation.OPERATION_LIST_MUTATIONS,
    common.Operation.OPERATION_LOAD_UI_PREFERENCES,
    common.Operation.OPERATION_GET_NOTIFICATION_PERMISSION_STATUS,
    common.Operation.OPERATION_GET_TUNNEL_STATUS,
    common.Operation.OPERATION_QUERY_HOST_COMMAND,
    common.Operation.OPERATION_LIST_HOST_COMMANDS,
    common.Operation.OPERATION_GET_HOST_DIAGNOSTICS,
    common.Operation.OPERATION_GET_HOST_SNAPSHOT,
  };

  reads.RuntimeEvidenceOwner _runtimeEvidenceOwnerProto(
    RuntimeEvidenceOwner owner,
  ) =>
      reads.RuntimeEvidenceOwner(
        profileId: owner.profileId,
        tunnelSession: reads.TunnelSessionCursor(
          ref: reads.TunnelSessionRef(
            opaqueId: owner.session.opaqueId,
            generation: Int64(owner.session.generation),
          ),
          revision: Int64(owner.session.revision),
          updatedUnixMs: Int64(owner.session.updatedAt),
        ),
        tunnelArtifact: reads.TunnelArtifactIdentity(
          configSha256: owner.artifact.configSha256,
          sourceStateVersion: common.StateVersion(
            lineage: owner.artifact.sourceStateVersion.lineage,
            generation: Int64(
              owner.artifact.sourceStateVersion.generation,
            ),
          ),
          smartRouting: owner.artifact.smartRouting,
        ),
      );

  String _runtimeObservationIdentity(RuntimeObservationView observation) {
    final provenance = observation.provenance!;
    return [
      observation.id,
      provenance.producerOpaqueId,
      provenance.producerGeneration,
      provenance.producerKind,
    ].join('\u0000');
  }

  int _compareRuntimeObservations(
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

  String _runtimeMetricSampleIdentity(MetricSampleView sample) {
    final provenance = sample.provenance!;
    return [
      sample.id,
      provenance.producerOpaqueId,
      provenance.producerGeneration,
      provenance.producerKind,
    ].join('\u0000');
  }

  int _compareRuntimeMetricSamples(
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

  int _compareRuntimeChanges(
    RuntimeChangeView left,
    RuntimeChangeView right,
  ) {
    final createdComparison = right.createdAt.compareTo(left.createdAt);
    if (createdComparison != 0) {
      return createdComparison;
    }
    return left.id.compareTo(right.id);
  }

  static const _hostCommandStates = <common.MutationState>{
    common.MutationState.MUTATION_STATE_RESERVED,
    common.MutationState.MUTATION_STATE_RUNNING,
    common.MutationState.MUTATION_STATE_COMMITTED,
    common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
    common.MutationState.MUTATION_STATE_UNKNOWN,
    common.MutationState.MUTATION_STATE_OUTCOME_EVICTED,
    common.MutationState.MUTATION_STATE_EXPIRED,
  };
  static const _terminalHostCommandStates = <common.MutationState>{
    common.MutationState.MUTATION_STATE_COMMITTED,
    common.MutationState.MUTATION_STATE_REJECTED_TERMINAL,
    common.MutationState.MUTATION_STATE_OUTCOME_EVICTED,
    common.MutationState.MUTATION_STATE_EXPIRED,
  };
  static const _listableHostCommandStates = _hostCommandStates;
}

/// Only failures raised by the local binary exchange boundary are replayable.
///
/// Structured Host errors deliberately remain [NetPilotControlV1Exception]
/// even when their payload marks them retryable, so business failures cannot
/// accidentally opt a read into transport replay.
final class _NetPilotControlV1TransportException
    extends NetPilotControlV1Exception {
  const _NetPilotControlV1TransportException(super.message)
      : super(retryable: true);
}

class _NegotiatedControlV1 {
  const _NegotiatedControlV1({
    required this.maxResponseBytes,
    required this.defaultDeadline,
    required this.capabilities,
    required this.tunnelArtifactHostExecutionCapability,
    required this.executionGate,
    required this.stopExecutionGate,
    required this.hostReadExecutionGate,
  });

  final int maxResponseBytes;
  final Duration defaultDeadline;
  final Map<common.Operation, common.OperationCapability> capabilities;
  final common.TunnelArtifactHostExecutionCapability
      tunnelArtifactHostExecutionCapability;
  final _ControlV1ExecutionGate executionGate;
  final _ControlV1ExecutionGate? stopExecutionGate;
  final _ControlV1ExecutionGate? hostReadExecutionGate;

  // The optional feature adds exactly one Stop and one shared authority-read permit beyond
  // the ordinary negotiated limit. Legacy Hosts continue to receive the original FIFO budget.
  _ControlV1ExecutionGate executionGateFor(common.Operation operation) =>
      switch (operation) {
        common.Operation.OPERATION_STOP_TUNNEL =>
          stopExecutionGate ?? executionGate,
        common.Operation.OPERATION_GET_HOST_SNAPSHOT ||
        common.Operation.OPERATION_QUERY_HOST_COMMAND =>
          hostReadExecutionGate ?? executionGate,
        _ => executionGate,
      };
}

/// FIFO execution permits derived from the Host's negotiated transport limit.
///
/// The request envelope and its absolute deadline are created only after a
/// permit is acquired, so local queue time cannot consume the Host budget.
class _ControlV1ExecutionGate {
  _ControlV1ExecutionGate(this._maximumInFlight, {int? maximumQueued})
      : _maximumQueued = maximumQueued,
        assert(_maximumInFlight > 0),
        assert(maximumQueued == null || maximumQueued >= 0);

  final int _maximumInFlight;
  final int? _maximumQueued;
  final Queue<Completer<void>> _waiters = Queue<Completer<void>>();
  int _inFlight = 0;

  Future<T> run<T>(Future<T> Function() operation) async {
    await _acquire();
    try {
      return await operation();
    } finally {
      _release();
    }
  }

  Future<void> _acquire() {
    if (_inFlight < _maximumInFlight) {
      _inFlight += 1;
      return Future<void>.value();
    }
    if (_maximumQueued != null && _waiters.length >= _maximumQueued) {
      return Future<void>.error(const NetPilotControlV1Exception(
        'reserved Host control queue is full',
        retryable: true,
      ));
    }
    final waiter = Completer<void>();
    _waiters.addLast(waiter);
    return waiter.future;
  }

  void _release() {
    if (_waiters.isNotEmpty) {
      _waiters.removeFirst().complete();
      return;
    }
    _inFlight -= 1;
    assert(_inFlight >= 0);
  }
}

class _MutationTransmission {
  _MutationTransmission({required this.envelopeSent});

  bool envelopeSent;

  void markSent() {
    envelopeSent = true;
  }
}

class _HostMutationExecution {
  const _HostMutationExecution({
    required this.response,
    required this.command,
  });

  final control.ExecuteResponse response;
  final HostCommandReceiptView command;
}
