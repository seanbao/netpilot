import 'control_v1_persistent_repair_mutations.dart';
import 'control_v1_enhancement_grants.dart';
import 'control_v1_enhancement_target_cache.dart';
import 'control_v1_target_transfer_control.dart';
import 'persistent_repair_models.dart';
import 'profile_repair_input_models.dart';
import 'dart:async';

import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;

import 'control_v1_client.dart';
import 'control_v1_mutation_recovery.dart';
import 'control_v1_path_probe_adapter.dart';
import 'control_v1_transport.dart';
import 'host_control_coordinator.dart';
import 'models.dart';
import 'daily_use_models.dart';
import 'target_evidence_models.dart';
import 'target_verification_models.dart';
import 'runtime_dns_models.dart';
import 'target_operation_intent_models.dart';
import 'control_v1_temporary_target_mutations.dart';
import 'temporary_target_route_models.dart';
import 'runtime_helpers.dart';

class NetPilotBridge {
  DnsDiagnosticsClientPort? get dnsDiagnosticsClient {
    final client = _controlV1Client;
    return client is DnsDiagnosticsClientProvider
        ? (client as DnsDiagnosticsClientProvider).dnsDiagnosticsClient
        : null;
  }

  TargetTransferControlClientPort? get targetTransferControl {
    final client = _controlV1Client;
    return client is TargetTransferControlClientProvider
        ? (client as TargetTransferControlClientProvider).targetTransferControl
        : null;
  }

  EnhancementTargetCacheClientPort? get enhancementTargetCache {
    final client = _controlV1Client;
    return client is EnhancementTargetCacheClientProvider
        ? (client as EnhancementTargetCacheClientProvider)
            .enhancementTargetCache
        : null;
  }

  EnhancementGrantClientPort? get enhancementGrants {
    final client = _controlV1Client;
    return client is EnhancementGrantClientProvider
        ? (client as EnhancementGrantClientProvider).enhancementGrants
        : null;
  }

  ProfileRepairInputClientPort? get profileRepairInputs {
    final client = _controlV1Client;
    return client is ProfileRepairInputClientProvider
        ? (client as ProfileRepairInputClientProvider).profileRepairInputs
        : null;
  }

  NetPilotBridge({
    required NetPilotControlV1ClientPort controlV1Client,
    required String inlineProfileSourceName,
    HostControlCoordinator? hostControlCoordinator,
    Stream<void>? tunnelAuthorityChanges,
  })  : inlineProfileSourceName = inlineProfileSourceName.trim(),
        tunnelAuthorityChanges =
            tunnelAuthorityChanges ?? const Stream<void>.empty() {
    if (this.inlineProfileSourceName.isEmpty) {
      throw ArgumentError.value(
        inlineProfileSourceName,
        'inlineProfileSourceName',
        'must not be blank',
      );
    }
    _controlV1Client = controlV1Client;
    _hostControl = hostControlCoordinator ??
        HostControlCoordinator(client: controlV1Client);
  }

  final String inlineProfileSourceName;
  final Stream<void> tunnelAuthorityChanges;
  late final NetPilotControlV1ClientPort _controlV1Client;
  TargetOperationIntentClientPort? get targetOperationIntentClient {
    final client = _controlV1Client;
    if (client is NetPilotControlV1Client &&
        !client.requestsOperation(
            common.Operation.OPERATION_TARGET_OPERATION_INTENT)) {
      return null;
    }
    return client is TargetOperationIntentClientProvider
        ? (client as TargetOperationIntentClientProvider)
            .targetOperationIntentClient
        : null;
  }

  TargetVerificationClientPort? get targetVerificationClient {
    final client = _controlV1Client;
    return client is TargetVerificationClientProvider
        ? (client as TargetVerificationClientProvider).targetVerificationClient
        : null;
  }

  PersistentRepairMutationClientPort? get persistentRepairMutations {
    final client = _controlV1Client;
    return client is PersistentRepairMutationClientProvider
        ? (client as PersistentRepairMutationClientProvider)
            .persistentRepairMutations
        : null;
  }

  PersistentRepairClientPort? get persistentRepairs {
    final client = _controlV1Client;
    return client is PersistentRepairClientProvider
        ? (client as PersistentRepairClientProvider).persistentRepairs
        : null;
  }

  TemporaryTargetRouteClientPort? get temporaryTargetRoutes {
    final client = _controlV1Client;
    return client is TemporaryTargetRouteClientProvider
        ? (client as TemporaryTargetRouteClientProvider).temporaryTargetRoutes
        : null;
  }

  TemporaryTargetMutationClientPort? get temporaryTargetMutations {
    final client = _controlV1Client;
    return client is TemporaryTargetMutationClientProvider
        ? (client as TemporaryTargetMutationClientProvider)
            .temporaryTargetMutations
        : null;
  }

  TargetEvidenceClientPort? get targetEvidenceClient {
    final client = _controlV1Client;
    return client is TargetEvidenceClientProvider
        ? (client as TargetEvidenceClientProvider).targetEvidenceClient
        : null;
  }

  DailyUseClientPort? get dailyUse {
    final client = _controlV1Client;
    return client is DailyUseClientProvider
        ? (client as DailyUseClientProvider).dailyUse
        : null;
  }

  DailyUseClientPort? get localDrafts {
    final client = _controlV1Client;
    if (client is NetPilotControlV1Client &&
        !const [
          common.Operation.OPERATION_READ_RULE_DRAFT,
          common.Operation.OPERATION_WRITE_RULE_DRAFT,
          common.Operation.OPERATION_DELETE_RULE_DRAFT,
        ].every(client.requestsOperation)) {
      return null;
    }
    return dailyUse;
  }

  bool get supportsPathProbes {
    final client = _controlV1Client;
    return client is! NetPilotControlV1Client ||
        client.requestsOperation(common.Operation.OPERATION_PROBE_PATHS);
  }

  NetPilotAndroidInspections? get androidInspections {
    final client = _controlV1Client;
    return client is NetPilotControlV1Client ? client.androidInspections : null;
  }

  NetPilotRuntimeInspections? get runtimeInspections {
    final client = _controlV1Client;
    return androidInspections ??
        (client is NetPilotControlV1Client ? client.runtimeInspections : null);
  }

  bool get androidConnectionOwnerRulesAvailable {
    final client = _controlV1Client;
    return client is NetPilotControlV1Client &&
        client.androidConnectionOwnerRulesAvailable;
  }

  late final HostControlCoordinator _hostControl;
  Future<void>? _coreMutationRecoveryBarrier;
  Future<void>? _hostPayloadObservationBarrier;
  NetPilotMutationHandle? _pendingTunnelPreferencesHandle;
  bool? _pendingTunnelPreferencesValue;
  NetPilotMutationHandle? _pendingStartTunnelHandle;
  HostCommandReceiptView? _pendingStartTunnelReceipt;
  String? _pendingStartTunnelProfileId;
  bool? _pendingStartTunnelSmartRouting;
  String? _pendingStartTunnelRoutingPolicySha256;
  NetPilotMutationHandle? _pendingStopTunnelHandle;
  HostCommandReceiptView? _pendingStopTunnelReceipt;
  TunnelStopReasonView? _pendingStopTunnelReason;
  int _lifecycleIntentEpoch = 0;
  _TunnelStartIntent? _inFlightStartTunnelIntent;
  Future<TunnelStatusView>? _inFlightStartTunnel;
  _TunnelStopIntent? _inFlightStopTunnelIntent;
  Future<TunnelStatusView>? _inFlightStopTunnel;

  Future<ProfileView> importProfile(
    String content, {
    required String sourceName,
  }) async {
    return _controlV1Client.importProfile(
      content,
      sourceName: sourceName,
    );
  }

  Future<ProfileView> importStagedProfile(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
  }) {
    return _controlV1Client.importStagedProfile(
      contentLease,
      sourceName: sourceName,
    );
  }

  Future<ProfileMutationCommit> saveProfile(
    String content, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await recoverCoreMutations();
    return _controlV1Client.saveProfile(
      content,
      sourceName: sourceName,
      profileId: profileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
      resumeHandle: resumeHandle,
    );
  }

  Future<ProfileMutationCommit> saveProfileWithRoutingPolicyReconcile(
    String content, {
    required String sourceName,
    required String profileId,
    required String expectedProfileContentSha256,
    required RoutingPolicyReconcileDecisionView routingPolicyReconcile,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await recoverCoreMutations();
    return _controlV1Client.saveProfileWithRoutingPolicyReconcile(
      content,
      sourceName: sourceName,
      profileId: profileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
      routingPolicyReconcile: routingPolicyReconcile,
      resumeHandle: resumeHandle,
    );
  }

  Future<ProfileMutationCommit> saveStagedProfile(
    ProfileContentLeaseView contentLease, {
    required String sourceName,
    String? profileId,
    String? expectedProfileContentSha256,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await recoverCoreMutations();
    return _controlV1Client.saveStagedProfile(
      contentLease,
      sourceName: sourceName,
      profileId: profileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
      resumeHandle: resumeHandle,
    );
  }

  Future<ProfileContentLeaseView> putProfileContent(String content) =>
      _controlV1Client.putProfileContent(content);

  Future<void> releaseProfileContent(ProfileContentLeaseView contentLease) =>
      _controlV1Client.releaseProfileContent(contentLease);

  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    return _controlV1Client.listProfiles(
      minimumStateVersion: minimumStateVersion,
    );
  }

  Future<ProfileContentView> getProfileContent(
    String profileId, {
    required String expectedContentSha256,
  }) {
    return _controlV1Client.getProfileContent(
      profileId,
      expectedContentSha256: expectedContentSha256,
    );
  }

  Future<ProfileDetailView> getProfileDetail(
    String profileId, {
    required String expectedContentSha256,
    CoreStateVersionView? minimumStateVersion,
  }) {
    return _controlV1Client.getProfileDetail(
      profileId,
      expectedContentSha256: expectedContentSha256,
      minimumStateVersion: minimumStateVersion,
    );
  }

  Future<BuiltInPolicyCatalogView> listBuiltInPolicies(
    String profileId, {
    required String expectedProfileContentSha256,
    CoreStateVersionView? minimumStateVersion,
  }) {
    return _controlV1Client.listBuiltInPolicies(
      profileId,
      expectedProfileContentSha256: expectedProfileContentSha256,
      minimumStateVersion: minimumStateVersion,
    );
  }

  Future<void> recoverCoreMutations() {
    return _coreMutationRecoveryBarrier ??=
        _recoverCoreMutationsWithFailureReset();
  }

  Future<void> _recoverCoreMutationsWithFailureReset() async {
    try {
      await _recoverCoreMutations();
    } catch (_) {
      // Share one in-progress recovery, but never poison this process forever
      // after a transient transport or cold-start failure. Every mutation still
      // fails closed until a later full journal reconciliation succeeds.
      _coreMutationRecoveryBarrier = null;
      rethrow;
    }
  }

  Future<void> _recoverCoreMutations() async {
    final recovery = NetPilotMutationRecoveryCoordinator(
      listMutations: _controlV1Client.listRecoverableMutations,
      queryMutation: _controlV1Client.queryMutation,
    );
    final report = await recovery.recover();
    if (report.unresolved > 0) {
      throw const NetPilotControlV1Exception(
        'durable Core mutations still require reconciliation',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_CORE,
      );
    }
  }

  Future<ProfileMutationCommit> activateProfile(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await recoverCoreMutations();
    return _controlV1Client.activateProfile(
      profileId,
      resumeHandle: resumeHandle,
    );
  }

  Future<ProfileMutationCommit> deleteProfile(
    ProfileCatalogMutationOwnerView owner, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await recoverCoreMutations();
    return _controlV1Client.deleteProfile(
      owner,
      resumeHandle: resumeHandle,
    );
  }

  Future<PickedProfileView?> pickProfileFile() =>
      _controlV1Client.pickProfileFile();

  Future<NotificationPermissionView> ensureNotificationPermission() async {
    return _controlV1Client.ensureNotificationPermission();
  }

  Future<NotificationPermissionView> notificationPermissionStatus() async {
    return _controlV1Client.getNotificationPermissionStatus();
  }

  Future<void> openAppSettings() async {
    await _controlV1Client.openPlatformSettings(
      ControlV1PlatformSettingsDestination.applicationDetails,
    );
  }

  Future<void> openBatteryOptimizationSettings() async {
    await _controlV1Client.openPlatformSettings(
      ControlV1PlatformSettingsDestination.batteryOptimization,
    );
  }

  Future<ControlV1PlatformSettingsDestination> openPlatformSettings(
    ControlV1PlatformSettingsDestination destination,
  ) async {
    final result = await _controlV1Client.openPlatformSettings(destination);
    return result.launchedDestination;
  }

  Future<UiPreferencesView> loadUiPreferences() async {
    await recoverHostCommands();
    return _hostControl.loadUiPreferences();
  }

  Future<UiPreferencesView> updateUiLanguage(String languageTag) async {
    await recoverHostCommands();
    final authority = await _hostControl.setLanguagePreference(languageTag);
    return authority.preferences;
  }

  Future<UiPreferencesView> setStartupSelfTestEnabled(bool enabled) async {
    await recoverHostCommands();
    return (await _hostControl.setStartupSelfTestEnabled(enabled)).preferences;
  }

  Future<UiPreferencesView> acknowledgeQuickSettingsHint() async {
    await recoverHostCommands();
    final authority = await _hostControl.acknowledgeQuickSettingsHint();
    return authority.preferences;
  }

  Future<void> setProfileIntroduction(
    String sha256, {
    String? expectedCurrent,
  }) async {
    await recoverHostCommands();
    await _hostControl.setProfileIntroduction(
      sha256,
      expectedCurrent: expectedCurrent,
    );
  }

  Future<ProfileMutationCommit> renameProfile(
    ProfileCatalogMutationOwnerView owner,
    String sourceName, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await recoverCoreMutations();
    return _controlV1Client.renameProfile(
      owner,
      sourceName,
      resumeHandle: resumeHandle,
    );
  }

  Future<RuntimeReloadView> applyImportedRules(bool smartRouting) async {
    final profiles = await _controlV1Client.listProfiles();
    final activeProfileID = profiles.activeProfileId;
    if (activeProfileID.isNotEmpty) {
      final runtime = await _controlV1Client.getRuntimeConfig(
        activeProfileID,
        observationLimit: 1,
        metricSampleLimit: 1,
        changeHistoryLimit: 1,
      );
      final routingPolicy = runtime.routingPolicy;
      if (routingPolicy?.authoritative == true) {
        await recoverCoreMutations();
        final before = await _hostControl.getTunnelStatus();
        await _controlV1Client.upsertCustomRoutingPolicy(
          activeProfileID,
          runtime.runtimePolicy,
          dynamicRulesEnabled: smartRouting,
          expectedProfileContentSha256:
              routingPolicy!.resolvedProfileContentSha256,
          expectedCurrentPolicySha256: routingPolicy.policySha256,
        );
        final after = await _hostControl.getTunnelStatus();
        final attempted =
            before.lifecycle.state == TunnelLifecycleStateView.running;
        return RuntimeReloadView(
          smartRouting: smartRouting,
          reloadAttempted: attempted,
          reloadApplied: after.lifecycle.artifactApply.state ==
              TunnelArtifactApplyStateView.applied,
          reloadReason: attempted ? 'Core routing policy committed' : '',
          tunnelStatus: after,
        );
      }
    }
    final pendingHandle = _pendingTunnelPreferencesHandle;
    final pendingValue = _pendingTunnelPreferencesValue;
    try {
      await recoverHostCommands();
    } on NetPilotControlV1Exception catch (error) {
      if (pendingHandle != null && error.retryable) {
        throw HostControlCommandTimeoutException(
          handle: pendingHandle,
          message: 'tunnel preference recovery remains unavailable: $error',
        );
      }
      rethrow;
    }
    if (pendingHandle != null && pendingValue != smartRouting) {
      throw const NetPilotControlV1Exception(
        'a previous tunnel preference command still requires exact recovery',
        retryable: true,
      );
    }

    late final HostControlMutationResult result;
    try {
      result = await _hostControl.applyTunnelPreferences(
        smartRouting,
        resumeHandle: pendingHandle,
      );
      _pendingTunnelPreferencesHandle = null;
      _pendingTunnelPreferencesValue = null;
    } on HostControlCommandTimeoutException catch (error) {
      _pendingTunnelPreferencesHandle = error.handle;
      _pendingTunnelPreferencesValue = smartRouting;
      rethrow;
    } on NetPilotControlV1Exception catch (error) {
      if (pendingHandle == null) {
        rethrow;
      }
      if (error.retryable) {
        throw HostControlCommandTimeoutException(
          handle: pendingHandle,
          message: 'Host tunnel preference recovery remains uncertain: $error',
        );
      }
      _pendingTunnelPreferencesHandle = null;
      _pendingTunnelPreferencesValue = null;
      final preferences = await _hostControl.loadUiPreferences();
      final tunnel = await _hostControl.getTunnelStatus();
      return RuntimeReloadView(
        smartRouting: preferences.smartRouting,
        reloadAttempted: true,
        reloadApplied: false,
        reloadReason: error.toString(),
        tunnelStatus: tunnel,
      );
    }
    final attempted = result.before.tunnel.lifecycle.state ==
        TunnelLifecycleStateView.running;
    return RuntimeReloadView(
      smartRouting: result.after.preferences.smartRouting,
      reloadAttempted: attempted,
      reloadApplied: attempted,
      reloadReason: attempted ? 'Host tunnel preferences applied' : '',
      tunnelStatus: result.after.tunnel,
    );
  }

  Future<ExportDiagnosticsResultView> exportDiagnostics(
    String text, {
    required String fileName,
  }) =>
      _controlV1Client.exportDiagnostics(text, fileName: fileName);

  Future<CompileResultView> prepareTunnelArtifact(
    String profileId, {
    required CoreStateVersionView minimumStateVersion,
    required bool smartRouting,
  }) {
    return _controlV1Client.prepareTunnelArtifact(
      profileId,
      minimumStateVersion: minimumStateVersion,
      smartRouting: smartRouting,
    );
  }

  Future<ProfileArtifactPreviewView> previewProfileArtifact(
    String content, {
    required String sourceName,
    required CoreStateVersionView minimumStateVersion,
    required bool smartRouting,
    String? baseProfileId,
    String? expectedBaseProfileContentSha256,
  }) async {
    String? expectedPolicySha256;
    if (baseProfileId != null) {
      final runtime = await _controlV1Client.getRuntimeConfig(
        baseProfileId,
        observationLimit: 1,
        metricSampleLimit: 1,
        changeHistoryLimit: 1,
      );
      if (runtime.routingPolicy?.authoritative == true) {
        expectedPolicySha256 = runtime.routingPolicy!.policySha256;
      }
    }
    return _controlV1Client.previewProfileArtifact(
      content,
      sourceName: sourceName,
      minimumStateVersion: minimumStateVersion,
      smartRouting: smartRouting,
      expectedPolicySha256: expectedPolicySha256,
      baseProfileId: baseProfileId,
      expectedBaseProfileContentSha256: expectedBaseProfileContentSha256,
    );
  }

  Future<TunnelStatusView> startTunnel({
    required String profileId,
    required bool smartRouting,
    String? expectedRoutingPolicySha256,
  }) =>
      _startTunnel(
        profileId: profileId,
        smartRouting: smartRouting,
        expectedRoutingPolicySha256: expectedRoutingPolicySha256,
      );

  Future<TunnelStatusView> startTunnelAfterProfileSwitch({
    required String profileId,
    required bool smartRouting,
    required String expectedRoutingPolicySha256,
    required TunnelLifecycleView expectedSwitchStop,
    required bool Function() canSubmitSwitch,
  }) =>
      _startTunnel(
        profileId: profileId,
        smartRouting: smartRouting,
        expectedRoutingPolicySha256: expectedRoutingPolicySha256,
        expectedSwitchStop: expectedSwitchStop,
        canSubmitSwitch: canSubmitSwitch,
      );

  Future<TunnelStatusView> _startTunnel({
    required String profileId,
    required bool smartRouting,
    String? expectedRoutingPolicySha256,
    TunnelLifecycleView? expectedSwitchStop,
    bool Function()? canSubmitSwitch,
  }) {
    if (profileId.trim().isEmpty ||
        profileId != profileId.trim() ||
        profileId.length > 256) {
      return Future<TunnelStatusView>.error(
        const FormatException(
          'startTunnel requires a persisted profile ID',
        ),
      );
    }
    final expectedPolicy = expectedRoutingPolicySha256?.isEmpty == true
        ? null
        : expectedRoutingPolicySha256;
    if (expectedPolicy != null &&
        !RegExp(r'^sha256:[0-9a-f]{64}$').hasMatch(expectedPolicy)) {
      return Future<TunnelStatusView>.error(
        const FormatException(
            'StartTunnel routing-policy expectation is invalid'),
      );
    }
    final active = _inFlightStartTunnel;
    final activeIntent = _inFlightStartTunnelIntent;
    if (active != null && activeIntent != null) {
      final stopIntent = _inFlightStopTunnelIntent;
      final activeStillOwnsLifecycle =
          activeIntent.epoch == _lifecycleIntentEpoch &&
              (stopIntent == null || stopIntent.epoch <= activeIntent.epoch);
      if (activeStillOwnsLifecycle) {
        if (expectedSwitchStop == null &&
            activeIntent.expectedSwitchStop == null &&
            activeIntent.profileId == profileId &&
            activeIntent.smartRouting == smartRouting &&
            activeIntent.expectedRoutingPolicySha256 == expectedPolicy) {
          return active;
        }
        return Future<TunnelStatusView>.error(
          const NetPilotControlV1Exception(
            'another StartTunnel intent is already being coordinated',
            code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            retryable: true,
          ),
        );
      }
      // A newer Stop owns the lifecycle. The old Start future remains alive
      // only for its original caller; a new Start is a distinct post-Stop
      // intent and must never be coalesced onto that superseded future.
    }
    final intent = _TunnelStartIntent(
      epoch: ++_lifecycleIntentEpoch,
      profileId: profileId,
      smartRouting: smartRouting,
      expectedRoutingPolicySha256: expectedPolicy,
      expectedSwitchStop: expectedSwitchStop,
      canSubmitSwitch: canSubmitSwitch,
    );
    late final Future<TunnelStatusView> tracked;
    tracked = _runStartTunnelIntent(intent).whenComplete(() {
      if (identical(_inFlightStartTunnel, tracked)) {
        _inFlightStartTunnel = null;
        _inFlightStartTunnelIntent = null;
      }
    });
    _inFlightStartTunnelIntent = intent;
    _inFlightStartTunnel = tracked;
    return tracked;
  }

  Future<TunnelStatusView> _runStartTunnelIntent(
    _TunnelStartIntent intent,
  ) async {
    await recoverHostCommands();
    if (intent.expectedSwitchStop != null &&
        (_pendingStartTunnelHandle != null ||
            _pendingStopTunnelHandle != null ||
            _inFlightStopTunnel != null)) {
      throw const NetPilotControlV1Exception(
        'profile switch cannot resume another lifecycle command',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
      );
    }
    await _coordinateStopBeforeStart(intent);
    if (_lifecycleIntentEpoch != intent.epoch) {
      throw const NetPilotControlV1Exception(
        'StartTunnel was superseded by a newer lifecycle intent',
        code: common.ErrorCode.ERROR_CODE_CANCELLED,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    }
    var pendingHandle = _pendingStartTunnelHandle;
    if (pendingHandle != null &&
        (_pendingStartTunnelProfileId != intent.profileId ||
            _pendingStartTunnelSmartRouting != intent.smartRouting ||
            _pendingStartTunnelRoutingPolicySha256 !=
                intent.expectedRoutingPolicySha256)) {
      try {
        await _reconcileRecoveredStartForFreshIntent(
            pendingHandle, intent.epoch);
      } catch (_) {
        if (_lifecycleIntentEpoch != intent.epoch) {
          throw const NetPilotControlV1Exception(
            'StartTunnel recovery was superseded by a newer lifecycle intent',
            code: common.ErrorCode.ERROR_CODE_CANCELLED,
            origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            retryable: true,
          );
        }
        rethrow;
      }
      pendingHandle = _pendingStartTunnelHandle;
    }
    if (_lifecycleIntentEpoch != intent.epoch) {
      throw const NetPilotControlV1Exception(
        'StartTunnel recovery was superseded by a newer lifecycle intent',
        code: common.ErrorCode.ERROR_CODE_CANCELLED,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    }
    late final HostControlStartResult result;
    try {
      result = await _hostControl.startTunnel(
        intent.profileId,
        smartRouting: intent.smartRouting,
        expectedRoutingPolicySha256: intent.expectedRoutingPolicySha256,
        expectedSwitchStop: intent.expectedSwitchStop,
        canSubmitSwitch: () =>
            _lifecycleIntentEpoch == intent.epoch &&
            intent.canSubmitSwitch?.call() == true,
        resumeHandle: pendingHandle,
        resumeCommand:
            pendingHandle == null ? null : _pendingStartTunnelReceipt,
      );
    } on HostControlCommandTimeoutException catch (error) {
      if (_lifecycleIntentEpoch != intent.epoch) {
        throw const NetPilotControlV1Exception(
          'StartTunnel was superseded while awaiting Host settlement',
          code: common.ErrorCode.ERROR_CODE_CANCELLED,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          retryable: true,
        );
      }
      if (_lifecycleIntentEpoch == intent.epoch) {
        _pendingStartTunnelHandle = error.handle;
        _pendingStartTunnelReceipt = error.receipt;
        _pendingStartTunnelProfileId = intent.profileId;
        _pendingStartTunnelSmartRouting = intent.smartRouting;
        _pendingStartTunnelRoutingPolicySha256 =
            intent.expectedRoutingPolicySha256;
      }
      rethrow;
    } on NetPilotControlV1Exception catch (error) {
      if (_lifecycleIntentEpoch != intent.epoch) {
        throw const NetPilotControlV1Exception(
          'StartTunnel was superseded during Host coordination',
          code: common.ErrorCode.ERROR_CODE_CANCELLED,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          retryable: true,
        );
      }
      if (pendingHandle == null) {
        rethrow;
      }
      if (error.retryable) {
        throw HostControlCommandTimeoutException(
          handle: pendingHandle,
          receipt: _pendingStartTunnelReceipt,
          message: 'StartTunnel exact recovery remains uncertain: $error',
        );
      }
      if (_lifecycleIntentEpoch == intent.epoch) {
        _clearPendingStartTunnel();
      }
      rethrow;
    } on FormatException catch (error) {
      if (pendingHandle == null) {
        rethrow;
      }
      throw HostControlCommandTimeoutException(
        handle: pendingHandle,
        receipt: _pendingStartTunnelReceipt,
        message: 'StartTunnel exact recovery returned a malformed snapshot: '
            '$error',
      );
    }
    if (_lifecycleIntentEpoch != intent.epoch) {
      throw const NetPilotControlV1Exception(
        'StartTunnel completed after a newer lifecycle intent superseded it',
        code: common.ErrorCode.ERROR_CODE_CANCELLED,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    }
    _clearPendingStartTunnel();
    return result.tunnel;
  }

  Future<RuntimeConfigView> runtimeConfig(
    String profileId, {
    bool preview = false,
    int? maxObservations,
    int? maxMetricSamples,
    int? maxChangeHistory,
  }) async {
    final observationLimit = boundedRuntimeBridgeLimit(
      maxObservations,
      defaultLimit: preview
          ? runtimePreviewObservationLimit
          : runtimeBridgeObservationHardLimit,
      hardLimit: runtimeBridgeObservationHardLimit,
    );
    final metricSampleLimit = boundedRuntimeBridgeLimit(
      maxMetricSamples,
      defaultLimit: preview
          ? runtimePreviewMetricSampleLimit
          : runtimeBridgeMetricSampleHardLimit,
      hardLimit: runtimeBridgeMetricSampleHardLimit,
    );
    final changeHistoryLimit = boundedRuntimeBridgeLimit(
      maxChangeHistory,
      defaultLimit: preview
          ? runtimePreviewChangeHistoryLimit
          : runtimeBridgeChangeHistoryHardLimit,
      hardLimit: runtimeBridgeChangeHistoryHardLimit,
    );
    return _controlV1Client.getRuntimeConfig(
      profileId,
      observationLimit: observationLimit,
      metricSampleLimit: metricSampleLimit,
      changeHistoryLimit: changeHistoryLimit,
    );
  }

  Future<RuntimeObservationSnapshotView> runtimeObservationSnapshot(
    RuntimeEvidenceOwner owner, {
    required CoreStateVersionView minimumStateVersion,
  }) =>
      _controlV1Client.getRuntimeObservationSnapshot(
        owner,
        minimumStateVersion: minimumStateVersion,
      );

  Future<RuntimeMetricSampleSnapshotView> runtimeMetricSampleSnapshot(
    RuntimeEvidenceOwner owner, {
    required CoreStateVersionView minimumStateVersion,
  }) =>
      _controlV1Client.getRuntimeMetricSampleSnapshot(
        owner,
        minimumStateVersion: minimumStateVersion,
      );

  Future<RuntimeChangeSnapshotView> runtimeChangeSnapshot(
    String profileId, {
    required CoreStateVersionView minimumStateVersion,
  }) =>
      _controlV1Client.getRuntimeChangeSnapshot(
        profileId,
        minimumStateVersion: minimumStateVersion,
      );

  Future<LiveSelectorGroupsView> readLiveSelectorGroups({String? profileId}) =>
      _controlV1Client.readLiveSelectorGroups(profileId: profileId);

  Future<SelectorGroupSelectionCommit> setSelectorGroupSelection(
    String profileId, {
    required String expectedConfigurationRevision,
    required BigInt expectedControlRevision,
    required SelectorGroupSelectionAction action,
    bool? closeExistingConnections,
    NetPilotMutationHandle? resumeHandle,
  }) =>
      _controlV1Client.setSelectorGroupSelection(
        profileId,
        expectedConfigurationRevision: expectedConfigurationRevision,
        expectedControlRevision: expectedControlRevision,
        action: action,
        closeExistingConnections: closeExistingConnections,
        resumeHandle: resumeHandle,
      );

  Future<RuntimeMutationCommit> upsertRuntimePolicy(
    String profileId,
    RuntimePolicyView policy, {
    RoutingPolicyBundleView? routingPolicyOwner,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await recoverCoreMutations();
    if (routingPolicyOwner?.authoritative == true) {
      return _controlV1Client.upsertCustomRoutingPolicy(
        profileId,
        policy,
        dynamicRulesEnabled: routingPolicyOwner!.dynamicRulesEnabled!,
        expectedProfileContentSha256:
            routingPolicyOwner.resolvedProfileContentSha256,
        expectedCurrentPolicySha256: routingPolicyOwner.policySha256,
        resumeHandle: resumeHandle,
      );
    }
    return _controlV1Client.upsertRuntimePolicy(
      profileId,
      policy,
      resumeHandle: resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> selectBuiltInPolicy(
    String profileId,
    BuiltInPolicyRefView ref, {
    required String expectedProfileContentSha256,
    required String expectedCurrentPolicySha256,
    PathRefView? selectedProxyPath,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await recoverCoreMutations();
    return _controlV1Client.selectBuiltInPolicy(
      profileId,
      ref,
      expectedProfileContentSha256: expectedProfileContentSha256,
      expectedCurrentPolicySha256: expectedCurrentPolicySha256,
      selectedProxyPath: selectedProxyPath,
      resumeHandle: resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> upsertRuleOverlay(
    String profileId,
    RuleOverlayDraft draft, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await recoverCoreMutations();
    return _controlV1Client.upsertRuleOverlay(
      profileId,
      draft,
      resumeHandle: resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> deleteRuleOverlay(
    String profileId,
    String ruleId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await recoverCoreMutations();
    return _controlV1Client.deleteRuleOverlay(
      profileId,
      ruleId,
      resumeHandle: resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> clearDecisionCache(
    String profileId, {
    String? matchKind,
    String? matchValue,
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await recoverCoreMutations();
    return _controlV1Client.clearDecisionCache(
      profileId,
      matchKind: matchKind,
      matchValue: matchValue,
      resumeHandle: resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> restoreDecisionCache(
    String profileId,
    String runtimeChangeId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await recoverCoreMutations();
    return _controlV1Client.restoreDecisionCache(
      profileId,
      runtimeChangeId,
      resumeHandle: resumeHandle,
    );
  }

  Future<RuntimeMutationCommit> clearRuntimeDiagnostics(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    await recoverCoreMutations();
    return _controlV1Client.clearRuntimeDiagnostics(
      profileId,
      resumeHandle: resumeHandle,
    );
  }

  Future<TunnelStatusView> stopTunnel({
    TunnelStopReasonView reason = TunnelStopReasonView.user,
    TunnelSessionCursorView? expectedSessionCursor,
  }) =>
      _stopTunnel(
        reason: reason,
        expectedSessionCursor: expectedSessionCursor,
      );

  Future<TunnelStatusView> cancelPreparingTunnelStart(
    TunnelPreparingStartView expected,
  ) =>
      _stopTunnel(
        reason: TunnelStopReasonView.user,
        expectedPreparingStart: expected,
      );

  Future<TunnelStatusView> stopTunnelForProfileSwitch({
    required TunnelLifecycleView source,
    required bool Function() canSubmit,
  }) {
    final cursor = source.sessionCursor;
    final version = source.hostStateVersion;
    if (source.state != TunnelLifecycleStateView.running ||
        cursor == null ||
        version == null ||
        _inFlightStartTunnel != null ||
        _inFlightStopTunnel != null) {
      return Future<TunnelStatusView>.error(const NetPilotControlV1Exception(
        'profile switch requires the original settled running tunnel',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
      ));
    }
    return _stopTunnel(
      reason: TunnelStopReasonView.user,
      expectedSessionCursor: cursor,
      expectedRunningVersion: version,
      canSubmitSwitch: canSubmit,
    );
  }

  Future<TunnelStatusView> _stopTunnel({
    required TunnelStopReasonView reason,
    TunnelSessionCursorView? expectedSessionCursor,
    TunnelPreparingStartView? expectedPreparingStart,
    HostStateVersionView? expectedRunningVersion,
    bool Function()? canSubmitSwitch,
  }) {
    final active = _inFlightStopTunnel;
    final activeIntent = _inFlightStopTunnelIntent;
    if (active != null &&
        expectedSessionCursor != null &&
        activeIntent?.expectedSessionCursor != expectedSessionCursor) {
      return Future<TunnelStatusView>.error(
        const NetPilotControlV1Exception(
          'a different StopTunnel target already owns lifecycle recovery',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        ),
      );
    }
    if (active != null && expectedPreparingStart != null) {
      final current = activeIntent?.expectedPreparingStart;
      if (current == null ||
          current.cursor != expectedPreparingStart.cursor ||
          !_sameMutationHandle(
              current.command.handle, expectedPreparingStart.command.handle)) {
        return Future<TunnelStatusView>.error(
          const NetPilotControlV1Exception(
            'a different StopTunnel target already owns lifecycle recovery',
            code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          ),
        );
      }
    }
    final currentStart = _inFlightStartTunnel;
    final currentStartIntent = _inFlightStartTunnelIntent;
    final startOwnsCurrentEpoch = currentStart != null &&
        currentStartIntent != null &&
        currentStartIntent.epoch == _lifecycleIntentEpoch;
    if (active != null &&
        activeIntent != null &&
        activeIntent.epoch == _lifecycleIntentEpoch &&
        !startOwnsCurrentEpoch) {
      return active;
    }
    final intent = _TunnelStopIntent(
      epoch: ++_lifecycleIntentEpoch,
      reason: reason,
      expectedSessionCursor: expectedSessionCursor,
      expectedPreparingStart: expectedPreparingStart,
      expectedRunningVersion: expectedRunningVersion,
      canSubmitSwitch: canSubmitSwitch,
    );
    return _registerStopTunnelIntent(
      intent,
      predecessor: active,
    );
  }

  Future<TunnelStatusView> _registerStopTunnelIntent(
    _TunnelStopIntent intent, {
    Future<TunnelStatusView>? predecessor,
  }) {
    final active = _inFlightStopTunnel;
    final activeIntent = _inFlightStopTunnelIntent;
    if (predecessor == null &&
        active != null &&
        activeIntent != null &&
        activeIntent.epoch == intent.epoch) {
      return active;
    }
    final completion = Completer<TunnelStatusView>();
    late final Future<TunnelStatusView> tracked;
    tracked = completion.future.whenComplete(() {
      if (identical(_inFlightStopTunnel, tracked)) {
        _inFlightStopTunnel = null;
        _inFlightStopTunnelIntent = null;
      }
    });
    // Register synchronously before _runStopTunnelIntent reaches its first
    // await so every concurrent Start sees the Stop ownership.
    _inFlightStopTunnelIntent = intent;
    _inFlightStopTunnel = tracked;
    Future<TunnelStatusView>.sync(
      () => predecessor == null
          ? _runStopTunnelIntent(intent)
          : _runStopTunnelAfterPredecessor(intent, predecessor),
    ).then<void>(
      completion.complete,
      onError: completion.completeError,
    );
    return tracked;
  }

  Future<TunnelStatusView> _runStopTunnelAfterPredecessor(
    _TunnelStopIntent intent,
    Future<TunnelStatusView> predecessor,
  ) async {
    try {
      // A newer Stop intent may use the exact successful outcome of an older
      // in-flight Stop, but it owns a distinct epoch so any intervening Start
      // is superseded. No second mutation is admitted on a stopped tombstone.
      return await predecessor;
    } catch (_) {
      // If the predecessor is uncertain, _runStopTunnelIntent resumes its
      // retained exact handle. If it failed before admission or was rejected,
      // fresh Host authority determines whether this newer Stop can proceed.
      return _runStopTunnelIntent(intent);
    }
  }

  Future<TunnelStatusView> _runStopTunnelIntent(
    _TunnelStopIntent intent,
  ) async {
    await recoverHostCommands();
    final pending = _pendingStopTunnelReceipt;
    final authority = _hostControl.latest;
    if (pending != null && authority != null) {
      await _retireStopBeforeExternalStart(intent, pending, authority);
    }
    final pendingHandle = _pendingStopTunnelHandle;
    final pendingReceipt = _pendingStopTunnelReceipt;
    final profileSwitch = intent.expectedRunningVersion != null;
    if (profileSwitch && pendingHandle != null) {
      throw const NetPilotControlV1Exception(
        'profile switch cannot resume another lifecycle command',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
      );
    }
    // The reason belongs to the original durable command. Once a handle
    // exists, every later Stop intent is a request to reconcile that same
    // command, even when it came from another UI path (for example an
    // automatic start timeout followed by a user Stop).
    final commandReason = pendingHandle == null
        ? intent.reason
        : (_pendingStopTunnelReason ?? intent.reason);
    try {
      var result = await _hostControl.stopTunnel(
        reason: commandReason,
        resumeHandle: pendingHandle,
        resumeCommand: pendingReceipt,
        expectedSessionCursor: intent.expectedSessionCursor,
        expectedPreparingStart: intent.expectedPreparingStart,
        expectedRunningVersion: intent.expectedRunningVersion,
        canSubmitSwitch: () =>
            _lifecycleIntentEpoch == intent.epoch &&
            intent.canSubmitSwitch?.call() == true,
      );
      if (profileSwitch && !result.command.isTerminal) {
        _rememberPendingStopTunnel(result.command.handle,
            receipt: result.command, reason: commandReason);
        _clearPendingStartTunnel();
        // Observe the exact admitted Stop rather than submitting a second one.
        result = await _hostControl.stopTunnel(
          resumeHandle: result.command.handle,
          resumeCommand: result.command,
          expectedSessionCursor: intent.expectedSessionCursor,
        );
      }
      if (result.command.state ==
          common.MutationState.MUTATION_STATE_COMMITTED) {
        _clearPendingStopTunnel();
        _clearPendingStartTunnel();
      } else if (result.command.isTerminal) {
        _clearPendingStopTunnel();
        throw _terminalHostCommandError(result.command);
      } else {
        _rememberPendingStopTunnel(
          result.command.handle,
          receipt: result.command,
          reason: pendingHandle == null ? commandReason : null,
        );
        // Durable Stop ownership supersedes every earlier uncertain Start even
        // while its native blocker is still converging.
        _clearPendingStartTunnel();
      }
      if (profileSwitch &&
          (result.after.hostStateVersion != result.command.hostStateVersion ||
              result.after.tunnel.preparingStart != null ||
              _lifecycleIntentEpoch != intent.epoch)) {
        throw const NetPilotControlV1Exception(
          'profile switch no longer owns the completed Stop',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        );
      }
      return result.after.tunnel;
    } on HostControlCommandTimeoutException catch (error) {
      final receipt = error.receipt;
      _rememberPendingStopTunnel(
        error.handle,
        receipt: receipt ?? pendingReceipt,
        reason: pendingHandle == null ? commandReason : null,
      );
      // A non-terminal or committed durable Stop supersedes an earlier
      // uncertain Start. A terminal rejection does not prove cancellation.
      if (!(receipt?.isTerminal ?? false) ||
          receipt?.state == common.MutationState.MUTATION_STATE_COMMITTED) {
        _clearPendingStartTunnel();
      }
      rethrow;
    } on NetPilotControlV1Exception catch (error) {
      if (pendingHandle == null) {
        rethrow;
      }
      if (error.retryable) {
        throw HostControlCommandTimeoutException(
          handle: pendingHandle,
          receipt: pendingReceipt,
          message: 'StopTunnel exact recovery remains uncertain: $error',
        );
      }
      rethrow;
    } on FormatException catch (error) {
      if (pendingHandle == null) {
        rethrow;
      }
      throw HostControlCommandTimeoutException(
        handle: pendingHandle,
        receipt: pendingReceipt,
        message: 'StopTunnel exact recovery returned a malformed snapshot: '
            '$error',
      );
    }
  }

  Future<void> _coordinateStopBeforeStart(_TunnelStartIntent intent) async {
    while (true) {
      final stop = _inFlightStopTunnel;
      final stopIntent = _inFlightStopTunnelIntent;
      if (stop != null && stopIntent != null) {
        try {
          await stop;
        } catch (_) {
          if (stopIntent.epoch > intent.epoch) {
            throw const NetPilotControlV1Exception(
              'StartTunnel was superseded by a newer StopTunnel intent',
              code: common.ErrorCode.ERROR_CODE_CANCELLED,
              origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
              retryable: true,
            );
          }
          // An older Stop that failed before admission or settled rejected no
          // longer owns this newer Start. Continue to a fresh Host authority
          // read; an uncertain exact handle is coordinated below.
        }
        if (stopIntent.epoch > intent.epoch) {
          throw const NetPilotControlV1Exception(
            'StartTunnel was superseded by a newer StopTunnel intent',
            code: common.ErrorCode.ERROR_CODE_CANCELLED,
            origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            retryable: true,
          );
        }
        continue;
      }
      if (_lifecycleIntentEpoch > intent.epoch) {
        throw const NetPilotControlV1Exception(
          'StartTunnel was superseded by a newer lifecycle intent',
          code: common.ErrorCode.ERROR_CODE_CANCELLED,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          retryable: true,
        );
      }
      if (_pendingStopTunnelHandle == null) {
        return;
      }

      // This Stop predates the current Start intent. Register its exact
      // reconciliation synchronously, but retain the Start epoch so a newer
      // user Stop can still supersede both.
      final recovery = _registerStopTunnelIntent(
        _TunnelStopIntent(
          epoch: intent.epoch,
          reason: _pendingStopTunnelReason ?? TunnelStopReasonView.recovery,
        ),
      );
      try {
        await recovery;
      } catch (_) {
        if (_pendingStopTunnelHandle != null) {
          rethrow;
        }
        // An exact terminal rejection clears the old Stop. A fresh Host
        // authority read occurs before admission in HostControl.
      }
    }
  }

  Future<void> _reconcileRecoveredStartForFreshIntent(
    NetPilotMutationHandle handle,
    int epoch,
  ) async {
    final hasOriginalIntent = _pendingStartTunnelProfileId != null;
    void requireCurrent() {
      final current = _pendingStartTunnelHandle;
      if (epoch != _lifecycleIntentEpoch ||
          current == null ||
          !_sameMutationHandle(current, handle)) {
        throw const NetPilotControlV1Exception(
          'StartTunnel recovery was superseded by a newer lifecycle intent',
          code: common.ErrorCode.ERROR_CODE_CANCELLED,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          retryable: true,
        );
      }
    }

    final initial = _pendingStartTunnelReceipt;
    late final HostCommandReceiptView observed;
    try {
      observed = await _controlV1Client.queryHostCommand(handle);
      requireCurrent();
      final current = _pendingStartTunnelReceipt;
      if (current != null) {
        _requireRecoveredCommandProgress(observed, current);
      } else if (!_sameMutationHandle(observed.handle, handle)) {
        throw const NetPilotControlV1Exception(
          'recovered StartTunnel query changed its exact handle',
        );
      }
      _pendingStartTunnelReceipt = observed;
    } on NetPilotControlV1Exception catch (error) {
      if (error.retryable) {
        throw HostControlCommandTimeoutException(
          handle: handle,
          receipt: initial,
          message: 'recovered StartTunnel exact query remains unavailable: '
              '$error',
        );
      }
      rethrow;
    }

    final authority = await _hostControl.readAuthority();
    requireCurrent();
    if (!authority.hostStateVersion.covers(observed.hostStateVersion)) {
      throw HostControlCommandTimeoutException(
        handle: handle,
        receipt: observed,
        message: 'recovered StartTunnel authority does not yet cover its '
            'exact durable receipt',
      );
    }
    if (observed.isTerminal) {
      if (hasOriginalIntent &&
          (observed.state !=
                  common.MutationState.MUTATION_STATE_REJECTED_TERMINAL ||
              authority.tunnel.lifecycle.state !=
                  TunnelLifecycleStateView.stopped)) {
        // A committed Start may still be waiting for its session witness.
        // Preserve its exact local intent when another profile asks to start.
        throw const NetPilotControlV1Exception(
          'a previous StartTunnel still requires its original lifecycle reconciliation',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          retryable: true,
        );
      }
      _clearPendingStartTunnel();
      // A coherent stopped cursor is a durable successor tombstone, not a live
      // lifecycle owner. The fresh Start below re-reads Host authority and uses
      // that exact absent/session expectation in its CAS, so both canonical
      // stopped shapes are safe while every non-stopped owner remains fenced.
      if (authority.tunnel.lifecycle.state ==
          TunnelLifecycleStateView.stopped) {
        return;
      }
      throw const NetPilotControlV1Exception(
        'terminal recovered StartTunnel is settled, but fresh Host authority '
        'does not permit a new Start',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    }
    if (observed.state == common.MutationState.MUTATION_STATE_UNKNOWN) {
      throw const NetPilotControlV1Exception(
        'recovered StartTunnel outcome is unknown and remains exact-query only',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    }
    if (authority.tunnel.lifecycle.sessionCursor != null) {
      throw const NetPilotControlV1Exception(
        'recovered StartTunnel remains non-terminal; stop its authoritative '
        'Host session before starting',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    }
    throw const NetPilotControlV1Exception(
      'recovered StartTunnel remains non-terminal without an authoritative '
      'session cursor',
      code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
      origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
      retryable: true,
    );
  }

  void _rememberPendingStopTunnel(
    NetPilotMutationHandle handle, {
    HostCommandReceiptView? receipt,
    TunnelStopReasonView? reason,
  }) {
    final existingHandle = _pendingStopTunnelHandle;
    if (existingHandle != null &&
        !_sameMutationHandle(existingHandle, handle)) {
      throw const NetPilotControlV1Exception(
        'a different StopTunnel handle already owns lifecycle recovery',
      );
    }
    final existingReceipt = _pendingStopTunnelReceipt;
    if (receipt != null) {
      if (receipt.handle.operation != common.Operation.OPERATION_STOP_TUNNEL ||
          !_sameMutationHandle(receipt.handle, handle)) {
        throw const NetPilotControlV1Exception(
          'pending StopTunnel receipt is not one exact command',
        );
      }
      if (existingReceipt != null) {
        _requireRecoveredCommandProgress(receipt, existingReceipt);
      }
    }
    _pendingStopTunnelHandle = handle;
    _pendingStopTunnelReceipt = receipt ?? existingReceipt;
    if (reason != null && _pendingStopTunnelReason == null) {
      _pendingStopTunnelReason = reason;
    }
  }

  NetPilotControlV1Exception _terminalHostCommandError(
    HostCommandReceiptView command,
  ) {
    final terminal = command.terminalError;
    return NetPilotControlV1Exception.withFieldViolations(
      terminal?.message ??
          'Host command ended in ${command.state.name.toLowerCase()}',
      code: terminal?.code ?? common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
      origin: terminal?.origin ?? common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
      fieldViolations: terminal?.fieldViolations ?? const {},
    );
  }

  void _requireRecoveredCommandProgress(
    HostCommandReceiptView current,
    HostCommandReceiptView prior,
  ) {
    if (!_sameMutationHandle(current.handle, prior.handle) ||
        !current.hostStateVersion.covers(prior.hostStateVersion) ||
        current.updatedAt < prior.updatedAt ||
        !hostCommandTargetProgresses(current, prior) ||
        _hostCommandStateRank(current.state) <
            _hostCommandStateRank(prior.state) ||
        _hostCommandPhaseRank(current.phase) <
            _hostCommandPhaseRank(prior.phase) ||
        !hostCommandPreservesTerminalOutcome(current, prior) ||
        !hostCommandPreservesSameVersionProjection(current, prior)) {
      throw const NetPilotControlV1Exception(
        'recovered Host command regressed its exact durable receipt',
      );
    }
  }

  bool _sameMutationHandle(
    NetPilotMutationHandle left,
    NetPilotMutationHandle right,
  ) =>
      left.logicalId == right.logicalId &&
      left.operation == right.operation &&
      left.payloadFingerprint == right.payloadFingerprint &&
      left.createdUnixMs == right.createdUnixMs &&
      left.expiresUnixMs == right.expiresUnixMs;

  int _hostCommandStateRank(common.MutationState state) => switch (state) {
        common.MutationState.MUTATION_STATE_RESERVED => 1,
        common.MutationState.MUTATION_STATE_RUNNING => 2,
        common.MutationState.MUTATION_STATE_UNKNOWN => 3,
        _
            when state == common.MutationState.MUTATION_STATE_COMMITTED ||
                state ==
                    common.MutationState.MUTATION_STATE_REJECTED_TERMINAL ||
                state == common.MutationState.MUTATION_STATE_OUTCOME_EVICTED ||
                state == common.MutationState.MUTATION_STATE_EXPIRED =>
          4,
        _ => 0,
      };

  int _hostCommandPhaseRank(HostCommandPhaseView phase) => switch (phase) {
        HostCommandPhaseView.preparing => 1,
        HostCommandPhaseView.waitingExternal => 2,
        HostCommandPhaseView.dispatched => 3,
        HostCommandPhaseView.settled => 4,
      };

  void _clearPendingStartTunnel() {
    _pendingStartTunnelHandle = null;
    _pendingStartTunnelReceipt = null;
    _pendingStartTunnelProfileId = null;
    _pendingStartTunnelSmartRouting = null;
    _pendingStartTunnelRoutingPolicySha256 = null;
  }

  void _clearPendingStopTunnel() {
    _pendingStopTunnelHandle = null;
    _pendingStopTunnelReceipt = null;
    _pendingStopTunnelReason = null;
  }

  Future<TunnelStatusView> tunnelStatus() async {
    final authority = await _hostControl.readStatusAuthority();
    return authority.tunnel;
  }

  // An independent Start can replace the stopped tombstone before the UI reattaches.
  // Retire only the old command's local recovery handle. A later user Stop must obtain
  // its own fresh authority and cannot inherit this command or its outcome.
  Future<void> _retireStopBeforeExternalStart(_TunnelStopIntent intent,
      HostCommandReceiptView pending, HostControlAuthority authority) async {
    final old = pending.targetTunnel;
    final live = authority.tunnel.lifecycle.sessionCursor;
    if (!identical(_inFlightStopTunnelIntent, intent) ||
        old == null ||
        live == null ||
        authority.tunnel.lifecycle.state != TunnelLifecycleStateView.running ||
        authority.tunnel.runtime.nativeOwnerConfirmed != true ||
        live.generation < old.generation + 2 ||
        live.opaqueId == old.opaqueId ||
        live.updatedAt <= old.updatedAt ||
        authority.nonterminalPublicCommands.any(
            (command) => _sameMutationHandle(command.handle, pending.handle))) {
      return;
    }
    try {
      final receipt = pending.isTerminal
          ? pending
          : await _controlV1Client.queryHostCommand(pending.handle);
      _requireRecoveredCommandProgress(receipt, pending);
      final settledAt = receipt.terminalAt;
      if (receipt.state == common.MutationState.MUTATION_STATE_COMMITTED &&
          receipt.targetTunnel == old &&
          settledAt > 0 &&
          settledAt < live.updatedAt &&
          authority.hostStateVersion.covers(receipt.hostStateVersion) &&
          identical(_pendingStopTunnelReceipt, pending) &&
          identical(_inFlightStopTunnelIntent, intent)) {
        _clearPendingStopTunnel();
      }
    } on NetPilotControlV1Exception {
      // Keep exact recovery pending. The current session still has its own status read.
    } on FormatException {
      // A malformed receipt cannot retire a handle.
    }
  }

  Future<HostDiagnosticsView> hostDiagnostics() async {
    return _controlV1Client.getHostDiagnostics();
  }

  Future<void> recoverTunnelSession({
    required CorruptTunnelSnapshotView expectedCorruptSnapshot,
  }) async {
    await recoverHostCommands();
    if (_pendingStartTunnelHandle != null || _pendingStopTunnelHandle != null) {
      throw const NetPilotControlV1Exception(
        'an unresolved StartTunnel or StopTunnel command must be coordinated '
        'before corrupt-session recovery',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    }
    final authority = _hostControl.latest ?? await _hostControl.readAuthority();
    final currentCorruptSnapshot = authority.tunnel.lifecycle.corruptSnapshot;
    if (currentCorruptSnapshot == null) {
      // A cold RecoverTunnelSession may have settled while its exact command
      // was being observed above. The covering OP219 snapshot is already the
      // success witness; never replay an absent payload or manufacture a
      // second recovery command.
      return;
    }
    if (currentCorruptSnapshot != expectedCorruptSnapshot) {
      throw const NetPilotControlV1Exception(
        'corrupt tunnel snapshot changed after recovery confirmation',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    }
    await _hostControl.recoverTunnelSession(
      expectedCorruptSnapshot: expectedCorruptSnapshot,
    );
  }

  /// Reconciles one fresh atomic Host authority without guessing payloads.
  ///
  /// Concurrent callers share the complete in-flight OP219 observation, but
  /// every later independent call starts from a fresh snapshot. Lifecycle
  /// commands rebuild exact process-local handles. Payload-dependent commands
  /// are only queried to terminal and never replayed from guessed arguments.
  Future<void> recoverHostCommands() {
    return _hostPayloadObservationBarrier ??=
        _recoverHostCommandsWithBarrierReset();
  }

  Future<void> _recoverHostCommandsWithBarrierReset() async {
    try {
      await _recoverHostCommandsUntilStable();
    } finally {
      _hostPayloadObservationBarrier = null;
    }
  }

  Future<void> _recoverHostCommandsUntilStable() async {
    var authority = await _hostControl.readAuthority();
    var observedPayloadCommands = 0;
    while (true) {
      final payloadCommand =
          _recoverHostCommands(authority.nonterminalPublicCommands);
      if (payloadCommand == null) {
        return;
      }
      if (observedPayloadCommands >= _maxPayloadCommandRecoveryObservations) {
        throw const NetPilotControlV1Exception(
          'payload-dependent Host recovery exceeded its bounded OP219 scan',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          retryable: true,
        );
      }
      final reconciled =
          await _hostControl.reconcilePayloadDependentCommand(payloadCommand);
      authority = reconciled.after;
      observedPayloadCommands += 1;
    }
  }

  HostCommandReceiptView? _recoverHostCommands(
    List<HostCommandReceiptView> commands,
  ) {
    final starts = <HostCommandReceiptView>[];
    final stops = <HostCommandReceiptView>[];
    final payloadDependent = <HostCommandReceiptView>[];
    for (final command in commands) {
      switch (command.handle.operation) {
        case common.Operation.OPERATION_START_TUNNEL:
          _requireKnownLifecycleRecoveryState(command);
          starts.add(command);
        case common.Operation.OPERATION_STOP_TUNNEL:
          _requireKnownLifecycleRecoveryState(command);
          stops.add(command);
        case common.Operation.OPERATION_APPLY_TUNNEL_PREFERENCES:
          final pendingPreferences = _pendingTunnelPreferencesHandle;
          if (pendingPreferences == null ||
              _pendingTunnelPreferencesValue == null ||
              !_sameMutationHandle(pendingPreferences, command.handle)) {
            payloadDependent.add(command);
          } else {
            _requireKnownLifecycleRecoveryState(command);
          }
        case common.Operation.OPERATION_RECOVER_TUNNEL_SESSION:
        case common.Operation.OPERATION_UPDATE_UI_PREFERENCES:
          payloadDependent.add(command);
        default:
          throw const NetPilotControlV1Exception(
            'OP219 exposed an unsupported public Host command operation',
          );
      }
    }
    if (starts.length > 1 || stops.length > 1) {
      throw const NetPilotControlV1Exception(
        'multiple non-terminal Host lifecycle commands cannot be recovered '
        'without guessing their owner',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    }
    if (payloadDependent.isNotEmpty) {
      // OP219 is newest-first. Observe the oldest retained command first so
      // Host-side causal predecessors get the earliest bounded wait.
      return payloadDependent.last;
    }
    final stop = stops.firstOrNull;
    if (stop != null && stop.targetTunnel == null) {
      throw const NetPilotControlV1Exception(
        'a recovered StopTunnel command omitted its exact target session',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    }

    // Stop owns the lifecycle when both commands are visible in one stable
    // Host snapshot. Its exact handle must settle before any later Start.
    if (stop != null) {
      _clearPendingStartTunnel();
      if (_pendingStopTunnelHandle != null &&
          !_sameMutationHandle(_pendingStopTunnelHandle!, stop.handle)) {
        throw const NetPilotControlV1Exception(
          'a different StopTunnel handle still requires exact recovery',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          retryable: true,
        );
      }
      _rememberPendingStopTunnel(
        stop.handle,
        receipt: stop,
      );
      return null;
    }
    // OP219 intentionally omits terminal commands. Keep a process-local exact
    // handle until its query result and a covering authority have reconciled;
    // an empty non-terminal inventory alone cannot prove that outcome.
    if (_pendingStopTunnelHandle != null) {
      return null;
    }
    final start = starts.firstOrNull;
    if (start != null) {
      final samePendingStart = _pendingStartTunnelHandle != null &&
          _sameMutationHandle(_pendingStartTunnelHandle!, start.handle);
      if (_pendingStartTunnelHandle != null && !samePendingStart) {
        throw const NetPilotControlV1Exception(
          'a different StartTunnel handle still requires exact recovery',
          code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
          retryable: true,
        );
      }
      if (samePendingStart && _pendingStartTunnelReceipt != null) {
        _requireRecoveredCommandProgress(
          start,
          _pendingStartTunnelReceipt!,
        );
      }
      _pendingStartTunnelHandle = start.handle;
      _pendingStartTunnelReceipt = start;
      if (!samePendingStart) {
        // OP219 intentionally exposes only the payload fingerprint. Retaining
        // null prevents replaying guessed profile or smart-routing values after
        // process rebuild. A process-local matching intent keeps its payload.
        _pendingStartTunnelProfileId = null;
        _pendingStartTunnelSmartRouting = null;
        _pendingStartTunnelRoutingPolicySha256 = null;
      }
      return null;
    }
    return null;
  }

  void _requireKnownLifecycleRecoveryState(
    HostCommandReceiptView command,
  ) {
    if (command.state == common.MutationState.MUTATION_STATE_UNKNOWN) {
      throw const NetPilotControlV1Exception(
        'a durable Host lifecycle command has an unknown outcome and requires '
        'a new complete recovery scan',
        code: common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
        origin: common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        retryable: true,
      );
    }
  }

  static const _maxPayloadCommandRecoveryObservations = 256;

  Future<void> reportUiHeartbeat({
    required int clientTimeMs,
    required String sessionId,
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
    required int count,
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
    await _controlV1Client.reportHeartbeat(
      clientTimeMs: clientTimeMs,
      sessionId: sessionId,
      sequence: count,
      tabIndex: tabIndex,
      busy: busy,
      busyPhase: busyPhase,
      runtimeRefreshInProgress: runtimeRefreshInProgress,
      startupSelfTestInProgress: startupSelfTestInProgress,
      exportDiagnosticsInProgress: exportDiagnosticsInProgress,
      lifecycle: lifecycle,
      tunnelStatus: tunnelStatus,
      eventLoopLagMs: eventLoopLagMs,
      maxEventLoopLagMs: maxEventLoopLagMs,
      skippedCount: skippedCount,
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
      inputLastPointerKind: inputLastPointerKind,
      reason: reason,
    );
  }

  Future<void> reportUiSessionEnd({
    required int clientTimeMs,
    required String sessionId,
    required int sequence,
    required String lifecycle,
    required String tunnelStatus,
    required String reason,
  }) async {
    await _controlV1Client.reportSessionEnd(
      clientTimeMs: clientTimeMs,
      sessionId: sessionId,
      sequence: sequence,
      lifecycle: lifecycle,
      tunnelStatus: tunnelStatus,
      reason: reason,
    );
  }

  Future<PathProbeResultView> probePaths(String profileId,
      {required String url,
      required int timeoutMs,
      required String expected,
      bool recordSamples = true,
      int maxPaths = controlV1PathProbeDefaultMaxPaths}) {
    return _controlV1Client.probePaths(
      profileId,
      url: url,
      timeoutMs: timeoutMs,
      expected: expected,
      recordSamples: recordSamples,
      maxPaths: maxPaths,
    );
  }
}

final class _TunnelStartIntent {
  const _TunnelStartIntent({
    required this.epoch,
    required this.profileId,
    required this.smartRouting,
    this.expectedRoutingPolicySha256,
    this.expectedSwitchStop,
    this.canSubmitSwitch,
  });

  final int epoch;
  final String profileId;
  final bool smartRouting;
  final String? expectedRoutingPolicySha256;
  final TunnelLifecycleView? expectedSwitchStop;
  final bool Function()? canSubmitSwitch;
}

final class _TunnelStopIntent {
  const _TunnelStopIntent({
    required this.epoch,
    required this.reason,
    this.expectedSessionCursor,
    this.expectedPreparingStart,
    this.expectedRunningVersion,
    this.canSubmitSwitch,
  });

  final int epoch;
  final TunnelStopReasonView reason;
  final TunnelSessionCursorView? expectedSessionCursor;
  final TunnelPreparingStartView? expectedPreparingStart;
  final HostStateVersionView? expectedRunningVersion;
  final bool Function()? canSubmitSwitch;
}
