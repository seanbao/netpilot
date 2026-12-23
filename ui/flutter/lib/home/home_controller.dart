library;

import '../bridge/persistent_repair_models.dart';
import '../bridge/control_v1_enhancement_grants.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../rules/persistent_repair_draft_store.dart';
import 'dart:async';
import 'dart:convert';
import 'dart:ui' show FrameTiming;

import 'package:crypto/crypto.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

import '../app_operation_coordinator.dart';
import '../app_operation_state.dart';
import '../app_route.dart';
import '../bridge/control_v1_errors.dart';
import '../bridge/control_v1_transport.dart'
    show NetPilotAndroidInspections, NetPilotRuntimeInspections;
import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/host_control_coordinator.dart';
import '../bridge/models.dart';
import '../bridge/daily_use_models.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/netpilot_bridge.dart';
import '../bridge/target_verification_models.dart';
import '../bridge/runtime_dns_models.dart';
import '../bridge/live_connection_telemetry.dart';
import '../bridge/temporary_target_route_models.dart';
import '../activity/target_operation_coordinator.dart';
import '../bridge/ui_session_reporter_adapter.dart';
import '../design/netpilot_haptics.dart';
import '../diagnostics/diagnostic_export.dart';
import '../diagnostics/diagnostic_export_action_coordinator.dart';
import '../diagnostics/diagnostic_export_coordinator.dart';
import '../diagnostics/diagnostic_export_policy.dart';
import '../diagnostics/diagnostic_report.dart';
import '../diagnostics/diagnostic_smart_routing_authority.dart';
import '../diagnostics/host_diagnostics_sync_coordinator.dart';
import '../diagnostics/notification_permission_sync_coordinator.dart';
import '../diagnostics/path_probe_action_coordinator.dart';
import '../diagnostics/path_probe_coordinator.dart';
import '../diagnostics/path_probe_state.dart' show defaultPathProbeUrl;
import '../diagnostics/platform_settings_coordinator.dart';
import '../diagnostics/platform_settings_state.dart';
import '../diagnostics/runtime_refresh_action_coordinator.dart';
import '../diagnostics/runtime_refresh_coordinator.dart';
import '../diagnostics/runtime_apply_status.dart';
import '../diagnostics/runtime_session_scope.dart';
import '../diagnostics/startup_self_test_coordinator.dart';
import '../diagnostics/startup_self_test_state.dart';
import '../diagnostics/tunnel_action_state.dart';
import '../diagnostics/tunnel_command_coordinator.dart';
import '../diagnostics/tunnel_lifecycle.dart';
import '../diagnostics/tunnel_session_recovery_coordinator.dart';
import '../diagnostics/tunnel_start_action_coordinator.dart';
import '../diagnostics/tunnel_start_timeout_coordinator.dart';
import '../diagnostics/tunnel_status_polling_coordinator.dart';
import '../diagnostics/tunnel_status_refresh_coordinator.dart';
import '../diagnostics/ui_session_coordinator.dart';
import '../diagnostics/ui_session_diagnostics.dart';
import '../diagnostics/ui_session_reporter.dart';
import '../fixtures/sample_config.dart';
import '../profile/profile_action_state.dart';
import '../profile/profile_compile_action_coordinator.dart';
import '../profile/profile_compile_coordinator.dart';
import '../profile/profile_content_action_coordinator.dart';
import '../profile/profile_editor_state.dart';
import '../profile/profile_import_action_coordinator.dart';
import '../profile/profile_import_coordinator.dart';
import '../profile/profile_import_state.dart';
import '../profile/profile_hydration_state.dart';
import '../profile/profile_mutation_guard_state.dart';
import '../profile/profile_record_action_coordinator.dart';
import '../profile/profile_record_command_coordinator.dart';
import '../profile/profile_restore_action_coordinator.dart';
import '../profile/profile_restore_coordinator.dart';
import '../profile/profile_save_impact.dart';
import '../profile/profile_summary_interaction_coordinator.dart';
import '../profile/profile_workflow_coordinator.dart';
import '../profile/profile_workspace_state.dart';
import '../rules/rule_draft_store.dart';
import '../rules/host_rule_draft_store.dart';
import '../rules/imported_rules_toggle_coordinator.dart';
import '../rules/imported_rules_toggle_state.dart';
import '../rules/runtime_mutation_action_coordinator.dart';
import '../rules/runtime_mutation_coordinator.dart';
import '../rules/runtime_mutation_state.dart';
import '../rules/runtime_policy_editor.dart';
import '../rules/runtime_rule_action_coordinator.dart';
import '../rules/runtime_rule_command_coordinator.dart';
import 'home_view_state.dart';
import 'home_network_scene.dart';
import 'home_session_routing_wins.dart';
import 'live_stall_hint.dart';
import 'target_memory_clear.dart';
import 'home_selector_selection_result.dart';
import 'home_selector_probe_history.dart';

part 'home_controller_profile_actions.dart';
part 'home_controller_runtime_actions.dart';
part 'home_controller_tunnel_actions.dart';

const _runtimeExportObservationLimit = 200;
const _runtimeExportMetricSampleLimit = 200;
const _startupSelfTestPathLimit = 4;
final _homeDiagnosticsTabIndex = HomeRoute.advancedDiagnostics.index;

typedef HomeProfilePreviewConfirmation = Future<ProfileImportDecision?>
    Function(
  ProfileImportPreviewResult preview,
);
typedef HomeProfileSaveImpactReviewer = Future<ProfileSaveReviewDecision?>
    Function(
  ProfileArtifactPreviewView preview,
  RoutingPolicyBundleView? currentPolicy,
  TunnelStatusView tunnelStatus,
);
typedef HomeRuleEditor = Future<RuleOverlayDraft?> Function(
  RuleOverlayView rule,
  List<PathRefView> availablePaths, {
  required bool Function() isCurrent,
  RuleDraftSession? draftSession,
});
typedef HomeRuleDraftEditor = Future<RuleOverlayDraft?> Function(
  RuleOverlayDraft draft,
  List<PathRefView> availablePaths, {
  required bool Function() isCurrent,
  RuleDraftSession? draftSession,
});
typedef HomeCustomPolicyConfirmation = Future<bool> Function();
typedef HomeAdaptiveRoutingMigrationConfirmation = Future<bool> Function(
  AdaptiveRoutingMigrationPreviewView preview,
);
typedef _RoutingPolicyEditOwner = ({
  String profileId,
  String profileContentSha256,
  String policySha256,
  RoutingPolicyModeView mode,
});

/// Presentation controller for the home workflow.
///
/// Existing domain coordinators retain business decisions. This facade owns
/// their wiring, a single render snapshot, lifecycle cancellation, and the
/// notification boundary consumed by widgets.
class HomeController extends ChangeNotifier {
  String _profileIntroduction = '';
  bool _profileIntroductionInitialized = false;
  int _profileIntroductionIntent = 0;
  String? _dismissingProfileIntroduction;

  String _profileIntroductionKey(String id, String contentSha256) => sha256
      .convert(utf8.encode(jsonEncode([
        'netpilot/profile-introduction/v1',
        id,
        contentSha256,
      ])))
      .toString();

  bool _isActiveProfile(ProfileView profile) =>
      _workspace.profile?.id == profile.id &&
      _workspace.profile?.contentSha256 == profile.contentSha256;

  bool showsProfileIntroduction(ProfileView profile) =>
      _profileIntroduction.isNotEmpty &&
      _isActiveProfile(profile) &&
      _profileIntroduction ==
          _profileIntroductionKey(profile.id, profile.contentSha256);

  Future<void> dismissProfileIntroduction(ProfileView profile) async {
    if (!isActive || !showsProfileIntroduction(profile)) return;
    final previous = _profileIntroduction;
    if (_dismissingProfileIntroduction == previous) return;
    final intent = ++_profileIntroductionIntent;
    _dismissingProfileIntroduction = previous;
    await _persistProfileIntroduction('', expectedCurrent: previous);
    if (_profileIntroductionIntent != intent) return;
    _dismissingProfileIntroduction = null;
    if (!isActive || _profileIntroduction != previous) return;
    _profileIntroduction = '';
    _notify();
  }

  Future<void> _introduceProfile(ProfileView profile) async {
    if (!isActive || !_isActiveProfile(profile)) return;
    _profileIntroductionInitialized = true;
    final intent = ++_profileIntroductionIntent;
    _dismissingProfileIntroduction = null;
    final marker = _profileIntroductionKey(profile.id, profile.contentSha256);
    final persisted = await _persistProfileIntroduction(marker);
    if (!persisted ||
        !isActive ||
        _profileIntroductionIntent != intent ||
        !_isActiveProfile(profile)) {
      return;
    }
    _profileIntroduction = marker;
    _notify();
  }

  void _restoreProfileIntroduction(String marker) {
    if (_profileIntroductionInitialized) return;
    _profileIntroductionInitialized = true;
    final active = _workspace.catalog?.activeSummary;
    if (active != null &&
        marker == _profileIntroductionKey(active.id, active.contentSha256)) {
      _profileIntroduction = marker;
    }
  }

  Future<bool> _persistProfileIntroduction(String marker,
      {String? expectedCurrent}) async {
    try {
      await _bridge.setProfileIntroduction(
        marker,
        expectedCurrent: expectedCurrent,
      );
      return true;
    } catch (_) {
      // The profile or authorization commit has its own receipt. A UI-only
      // checkpoint failure must not present that completed operation as failed.
      debugPrint('NetPilot could not persist the profile setup checkpoint.');
      return false;
    }
  }

  HomeController({
    required NetPilotBridge bridge,
    RuleDraftStore? ruleDraftStore,
    TunnelStatusRefreshCoordinator? statusRefreshCoordinator,
    Stopwatch? tunnelSampleClock,
    bool enableUiHeartbeat = false,
  })  : _bridge = bridge,
        _tunnelSampleAge = tunnelSampleClock ?? Stopwatch(),
        _enableUiHeartbeat = enableUiHeartbeat,
        ruleDraftStore = ruleDraftStore ??
            (bridge.localDrafts == null
                ? null
                : HostRuleDraftStore(bridge.localDrafts!)),
        _statusRefresh =
            statusRefreshCoordinator ?? TunnelStatusRefreshCoordinator() {
    _wireCoordinators();
    targetOperations?.addListener(_targetOperationChanged);
    contentController.addListener(_handleProfileEditorChanged);
  }

  final NetPilotBridge _bridge;
  final bool _enableUiHeartbeat;
  EnhancementGrantClientPort? get enhancementGrants =>
      _bridge.enhancementGrants;
  Future<({RuntimeConfigView config, TunnelStatusView tunnel})>
      enhancementGrantSource(String profileId) async {
    // Complete Host recovery and authority reads before capturing the Core
    // generation used by the next choices request.
    final tunnel = await _bridge.tunnelStatus();
    final config = await _bridge.runtimeConfig(profileId,
        preview: true,
        // Zero requests the bridge/Core default batch. This read needs the
        // current configuration authority, not a full evidence/history page.
        maxObservations: 1,
        maxMetricSamples: 1,
        maxChangeHistory: 1);
    return (config: config, tunnel: tunnel);
  }

  late final PersistentRepairDraftStore? persistentRepairDrafts =
      _bridge.localDrafts == null
          ? null
          : HostPersistentRepairDraftStore(_bridge.localDrafts!);
  DailyUseClientPort? get localDrafts => _bridge.localDrafts;
  late final TargetOperationCoordinator? targetOperations =
      _bridge.targetOperationIntentClient == null &&
              _bridge.targetEvidenceClient == null &&
              _bridge.targetVerificationClient == null
          ? null
          : TargetOperationCoordinator(
              store: _bridge.targetOperationIntentClient,
              clearClient: _bridge.targetEvidenceClient,
              verificationClient: _bridge.targetVerificationClient,
              enhancementCacheClient: _bridge.enhancementTargetCache,
              transferControlClient: _bridge.targetTransferControl,
              enhancementGrantClient: _bridge.enhancementGrants,
              temporaryClient: _bridge.temporaryTargetMutations,
              persistentClient: _bridge.persistentRepairMutations,
              persistentReader: _bridge.persistentRepairs,
              repairInputs: _bridge.profileRepairInputs,
              persistentDrafts: persistentRepairDrafts);
  void _targetOperationChanged() {
    _notify();
  }

  PersistentRepairClientPort? get persistentRepairs =>
      _bridge.persistentRepairs;

  TemporaryTargetRouteClientPort? get temporaryTargetRoutes =>
      _bridge.temporaryTargetRoutes;
  DnsDiagnosticsClientPort? get dnsDiagnosticsClient =>
      _bridge.dnsDiagnosticsClient;

  TargetVerificationClientPort? get targetVerificationClient =>
      _bridge.targetVerificationClient;
  final RuleDraftStore? ruleDraftStore;
  final String _uiSessionId =
      DateTime.now().microsecondsSinceEpoch.toRadixString(36);

  late final UiSessionCoordinator _uiSession;
  late final ProfileWorkflowCoordinator _profileWorkflow;
  late final ProfileImportActionCoordinator _profileImportAction;
  late final ProfileCompileActionCoordinator _profileCompileAction;
  late final ProfileRestoreActionCoordinator _profileRestoreAction;
  late final ProfileSummaryActionCoordinator _profileSummaryAction;
  late final ImportedRulesToggleActionCoordinator _importedRulesToggleAction;
  late final RuntimeMutationActionCoordinator _runtimeMutationAction;
  late final RuntimeRuleCommandCoordinator _runtimeRuleCommand;
  late final DiagnosticExportActionCoordinator _diagnosticExportAction;
  late final TunnelCommandCoordinator _tunnelCommand;
  late final PathProbeActionCoordinator _pathProbeAction;
  bool _pathProbeInProgress = false;
  bool _selectorGroupSelectionInProgress = false;
  final _selectorProbes = SelectorProbeHistory();
  Listenable get selectorProbeChanges => _selectorProbes;
  int? _selectorConfigRefreshEpoch;
  late final StartupSelfTestActionCoordinator _startupSelfTestAction;
  late final RuntimeRefreshActionCoordinator _runtimeRefreshAction;

  final _profileContentAction = const ProfileContentActionCoordinator();
  final _profileMutationRecovery = ProfileMutationRecoveryCoordinator();
  final _profileSummaryInteraction =
      const ProfileSummaryInteractionCoordinator();
  final _runtimeMutationRecovery = RuntimeMutationRecoveryCoordinator();
  final _runtimeRuleAction = const RuntimeRuleActionCoordinator();
  final _tunnelSessionRecovery = const TunnelSessionRecoveryCoordinator();
  final _hostDiagnosticsSync = HostDiagnosticsSyncCoordinator();
  final _notificationPermissionSync = NotificationPermissionSyncCoordinator();
  final _platformSettingsAction = PlatformSettingsActionCoordinator();
  final _statusPolling = TunnelStatusPollingCoordinator();
  final TunnelStatusRefreshCoordinator _statusRefresh;
  final _startTimeout = TunnelStartTimeoutCoordinator();
  final _runtimeRefresh = RuntimeRefreshCoordinator();
  final _runtimeApplyTracker = RuntimeApplyTracker();
  final _operationCoordinator = AppOperationCoordinator();

  final contentController = TextEditingController();
  // This is an editor draft. Only submitting the diagnostics form may use it.
  final probeUrlController = TextEditingController(text: defaultPathProbeUrl);

  ProfileWorkspaceSnapshot _workspace = const ProfileWorkspaceSnapshot.empty();
  bool _profilePreviewCollapsed = false;

  bool get profilePreviewExpanded =>
      !_profilePreviewCollapsed && _workspace.compiledPreview.hasPreview;

  void collapseProfilePreview() {
    if (_disposed || !profilePreviewExpanded) return;
    // Diagnostics still use the compiled result when its inline view is closed.
    _commit(() => _profilePreviewCollapsed = true);
  }

  ProfileHydrationState _profileHydration =
      const ProfileHydrationState.catalogLoading(attempt: 0);
  UiMessage? _profileHydrationErrorOwner;
  RuntimeMutationCommit? _profileMaintenanceNeedsHydration;
  TunnelStatusView _tunnelStatus = TunnelStatusView.stopped();
  // The header can be remounted by folding or switching tabs between reads.
  final Stopwatch _tunnelSampleAge;
  Duration tunnelSampleAge() => _tunnelSampleAge.elapsed;
  final _presentationRevision = ValueNotifier(0);
  final _sessionNodeTraffic =
      ValueNotifier<Map<String, RuntimeNodeTrafficView>?>(null);

  (ProfileView?, bool, bool, bool, bool, bool) get _maintenanceInputs => (
        _workspace.profile,
        canChangeProfiles,
        externalProfileActionsReady,
        _operation.busy,
        _profileEditor.hasUnsavedChanges,
        androidConnectionOwnerRulesAvailable,
      );
  late final _profileMaintenance = ValueNotifier(_maintenanceInputs);
  Listenable get profileMaintenanceChanges => _profileMaintenance;

  Listenable get presentationChanges => _presentationRevision;
  ValueListenable<Map<String, RuntimeNodeTrafficView>?>
      get sessionNodeTraffic => _sessionNodeTraffic;

  HostDiagnosticsView? _hostDiagnostics;
  bool _smartRouting = true;
  bool _quickSettingsHintAcknowledged = false;
  NotificationPermissionView? _notificationPermission;
  HomeRoute _route = HomeRoute.home;
  final List<HomeRoute> _routeHistory = [];
  HomeRoute _lastAdvancedRoute = HomeRoute.advancedProfiles;
  // A missing Host read must not silently enable automatic network traffic.
  bool? _startupChecksEnabled;
  int _startupChecksGeneration = -1;
  bool _savingStartupChecks = false;
  int _startupCheckRevision = 0;
  StartupSelfTestOwnerV1? _skipStartupCheckOwner;
  bool _startupSelfTestInProgress = false;
  String _startupSelfTestKey = '';
  StartupSelfTestOwnerV1? _startupSelfTestOwner;
  StartupSelfTestOutcome _startupSelfTestOutcome =
      StartupSelfTestOutcome.notRun;
  String _startupSelfTestError = '';
  int _startupSelfTestAttemptCount = 0;
  bool _exportDiagnosticsInProgress = false;
  DateTime? _runtimeConfigRefreshedAt;
  RuntimeApplyPresentation _runtimeApplyPresentation =
      const RuntimeApplyPresentation.idle();
  UiOperationState? _runtimeApplyOperationOwner;
  String _lifecycleState = 'resumed';
  final Set<int> _activeOperations = <int>{};
  int _nextOperationId = 0;
  int? _tunnelStartOperationId;
  Completer<TunnelNotificationPermissionUpdate?>?
      _tunnelStartNotificationPreflight;
  Future<NotificationPermissionView>? _startNotificationPermissionRequest;
  int _tunnelCommandGeneration = 0;
  TunnelSessionCursorView? _tunnelStopExpectedSessionCursor;
  int _profileActionGeneration = 0;
  bool _profileSwitchInProgress = false;
  int _profileSwitchEpoch = 0;
  bool _profileSwitchStoppedByUser = false;
  TunnelStatusView? _interruptedSwitchStop;
  bool _tunnelStopInProgress = false;
  bool _tunnelFailureResolutionInProgress = false;
  BuiltInPolicyCatalogView? _builtInPolicyCatalog;
  bool _policyCatalogLoading = false;
  String _policyCatalogError = '';
  Future<TunnelStatusView>? _tunnelStopRequest;
  StreamSubscription<void>? _tunnelAuthorityChangesSubscription;
  String _tunnelAuthorityErrorDetail = '';
  bool _started = false;
  bool _recoveringStartup = false;
  bool _disposed = false;
  bool _applyingEditorContent = false;
  String _observedProfileEditorText = '';
  BoundProfileEditorContent? _boundEditor;
  ({
    (String, String?, String?, String?) key,
    ProfileEditorSnapshot snapshot,
  })? _profileEditorCache;
  Object? _scheduledProfileHydrationRecoveryOwner;

  bool get isActive => !_disposed;

  HomeViewState get state => HomeViewState(
        workspace: _workspace,
        profileEditor: _profileEditor,
        profileHydration: _profileHydration,
        tunnelStatus: _tunnelStatus.forCatalog(_workspace.catalogStateVersion),
        hostDiagnostics: _hostDiagnostics,
        operation: _operation,
        smartRouting: _smartRouting,
        quickSettingsHintAcknowledged: _quickSettingsHintAcknowledged,
        notificationPermission: _notificationPermission,
        route: _route,
        startupSelfTestInProgress: _startupSelfTestInProgress,
        pathProbeInProgress: _pathProbeInProgress,
        startupSelfTestOutcome: _startupSelfTestOutcome,
        startupSelfTestError: _startupSelfTestError,
        startupSelfTestAttemptCount: _startupSelfTestAttemptCount,
        exportDiagnosticsInProgress: _exportDiagnosticsInProgress,
        runtimeConfigRefreshedAt: _runtimeConfigRefreshedAt,
        runtimeRefreshInProgress: _runtimeRefresh.inProgress,
        lifecycleState: _lifecycleState,
        tunnelAuthorityState: _statusRefresh.authorityState,
        recoveringStartup: _recoveringStartup,
        tunnelStartInProgress: _tunnelStartOperationId != null,
        canCancelLocalTunnelStart: _canCancelLocalTunnelStart,
        tunnelStopInProgress: _tunnelStopInProgress,
        tunnelFailureResolutionInProgress: _tunnelFailureResolutionInProgress,
        builtInPolicyCatalog: _builtInPolicyCatalog,
        policyCatalogLoading: _policyCatalogLoading,
        policyCatalogError: _policyCatalogError,
      );

  int get _tabIndex => _route.index;

  set _tabIndex(int value) {
    final route = HomeRoute.fromIndex(value);
    _routeHistory.clear();
    _route = route;
    if (route.isAdvanced) {
      _lastAdvancedRoute = route;
    }
  }

  ProfileEditorSnapshot get _profileEditor {
    final workspace = _workspace;
    final content = contentController.text;
    final key = (
      content,
      workspace.editorBinding?.profileId,
      workspace.profile?.id,
      workspace.profile?.contentSha256,
    );
    final cached = _profileEditorCache;
    if (cached != null && cached.key == key) return cached.snapshot;

    final snapshot = profileEditorSnapshot(
      workspace: workspace,
      content: content,
      boundContent: _boundEditor,
    );
    _profileEditorCache = (key: key, snapshot: snapshot);
    return snapshot;
  }

  UiOperationState get _operation => _operationCoordinator.state;

  @visibleForTesting
  bool get isTunnelStatusPolling => _statusPolling.isPolling;

  @visibleForTesting
  bool get isRuntimeRefreshPeriodicActive => _runtimeRefresh.isPeriodicActive;

  @visibleForTesting
  bool get isUiSessionHeartbeatActive => _uiSession.heartbeatActive;

  set _operation(UiOperationState value) {
    if (!identical(_operationCoordinator.state, value)) {
      _runtimeApplyOperationOwner = null;
    }
    _replaceOperation(value);
  }

  Timer? _operationErrorTimer;

  // Own the lifetime alongside the operation, independent of shell rebuilds,
  // fold transitions and duplicate views in stacked pages.
  void _replaceOperation(UiOperationState value) {
    final previous = _operation;
    _operationCoordinator.replaceState(value);
    final error = value.error;
    if (identical(previous.error, error) && previous.busy == value.busy) return;
    _operationErrorTimer?.cancel();
    _operationErrorTimer = null;
    if (_disposed ||
        value.busy ||
        error == null ||
        error.kind != UiMessageKind.bridgeError) {
      return;
    }
    _operationErrorTimer = Timer(const Duration(seconds: 8), () {
      dismissOperationError(error);
    });
  }

  void dismissOperationError(UiMessage owner) {
    if (_disposed || !identical(_operation.error, owner)) return;
    _commit(() => _replaceOperationPreservingRuntimeApplyOwner(
        _operation.clearMessages()));
  }

  bool get _ownsRuntimeApplyOperation => identical(
        _runtimeApplyOperationOwner,
        _operation,
      );

  void _claimRuntimeApplyOperation(UiOperationState value) {
    _replaceOperation(value);
    _runtimeApplyOperationOwner = _operation;
  }

  void _releaseRuntimeApplyOperationOwner() {
    _runtimeApplyOperationOwner = null;
  }

  bool _replaceRuntimeApplyOwnedOperation(
    UiOperationState value, {
    required bool retainOwner,
  }) {
    if (!_ownsRuntimeApplyOperation) {
      _runtimeApplyOperationOwner = null;
      return false;
    }
    _replaceOperation(value);
    _runtimeApplyOperationOwner = retainOwner ? _operation : null;
    return true;
  }

  void _replaceOperationPreservingRuntimeApplyOwner(
    UiOperationState value,
  ) {
    final preserveOwner = _ownsRuntimeApplyOperation;
    _replaceOperation(value);
    _runtimeApplyOperationOwner = preserveOwner ? _operation : null;
  }

  StartupSelfTestSnapshot get _startupSelfTestSnapshot =>
      StartupSelfTestSnapshot(
        inProgress: _startupSelfTestInProgress,
        key: _startupSelfTestKey,
        owner: _startupSelfTestOwner,
        outcome: _startupSelfTestOutcome,
        error: _startupSelfTestError,
        attemptCount: _startupSelfTestAttemptCount,
      );

  Future<void> start() async {
    if (_disposed || _started) {
      return;
    }
    _started = true;
    _recoveringStartup = true;
    _observeTunnelAuthorityChanges();
    if (_enableUiHeartbeat) _uiSession.startHeartbeat();
    await Future.wait<void>([
      Future.wait<void>([
        restoreAppState(),
        syncTunnelStatus(),
        if (targetOperations != null) targetOperations!.refresh(),
      ]).then((_) => _commit(() => _recoveringStartup = false)),
      syncHostDiagnostics(),
      syncNotificationPermission(),
    ]);
    if (isActive && _statusRefresh.hasAuthority) {
      _maybeRunStartupSelfTest(_tunnelStatus);
    }
    await refreshBuiltInPolicyCatalog();
  }

  void _observeTunnelAuthorityChanges() {
    _tunnelAuthorityChangesSubscription ??=
        _bridge.tunnelAuthorityChanges.listen(
      (_) => _handleTunnelAuthorityInvalidation(),
      onError: (Object _) => _handleTunnelAuthorityInvalidation(),
    );
  }

  void _handleTunnelAuthorityInvalidation() {
    if (!isActive || _lifecycleState != 'resumed') {
      return;
    }
    unawaited(syncTunnelStatus(ensureFreshAfterActive: true));
  }

  NetPilotAndroidInspections? get androidInspections =>
      _bridge.androidInspections;

  NetPilotRuntimeInspections? get runtimeInspections =>
      _bridge.runtimeInspections;

  TargetEvidenceClientPort? get targetEvidenceClient =>
      _bridge.targetEvidenceClient;
  Stream<void> get liveTelemetryChanges => _bridge.tunnelAuthorityChanges;

  Future<LiveConnectionTelemetrySnapshot?> Function(String ownerEpoch,
          {RuntimeEvidenceOwner? owner})?
      get readLiveConnectionTelemetry =>
          _bridge.runtimeInspections?.readLiveConnectionTelemetry;

  Future<RuntimeConfigView> readHomeTraffic(String profileId) {
    if (state.workspace.profile?.id == profileId &&
        _tunnelStatus.lifecycle.state == TunnelLifecycleStateView.running) {
      // The Host holds cumulative node bytes. Refresh its status alongside
      // the recent Core rows even after connection startup has settled.
      // A resume or authority invalidation already owns a fresh read. A
      // passive traffic preview must not supersede it or queue a second one.
      unawaited(syncTunnelStatus());
    }
    return _readTrafficAndStalls(profileId);
  }

  RuntimeEvidenceOwner? _winsOwner;
  HomeSessionRoutingWins _sessionWins = HomeSessionRoutingWins();
  HomeSessionRoutingWins routingWinsFor(RuntimeEvidenceOwner owner) {
    if (_winsOwner != owner) {
      _winsOwner = owner;
      _sessionWins = HomeSessionRoutingWins();
    }
    return _sessionWins;
  }

  final stallHints = LiveStallHintController()
    ..resume(DateTime.now().millisecondsSinceEpoch);
  Future<RuntimeConfigView>? _stallRead;
  RuntimeEvidenceOwner? _stallOwner;
  int _lastStallReadMs = 0;

  RuntimeEvidenceOwner? get _liveStallOwner {
    final id = _tunnelStatus.lifecycle.profileId;
    if (!isActive ||
        _lifecycleState != 'resumed' ||
        id == null ||
        id.isEmpty ||
        !_statusRefresh.hasAuthority ||
        _operation.tunnelReadWarning != null ||
        _tunnelStatus.lifecycle.state != TunnelLifecycleStateView.running) {
      return null;
    }
    return currentRuntimeEvidenceOwner(
        profileId: id, tunnelStatus: _tunnelStatus);
  }

  Future<RuntimeConfigView> _readTrafficAndStalls(String profileId) async {
    final owner = _liveStallOwner;
    final activeRead = _stallRead;
    if (owner != null &&
        owner.profileId == profileId &&
        owner == _stallOwner &&
        activeRead != null) {
      return activeRead;
    }
    final read = _bridge.runtimeConfig(profileId,
        preview: true,
        maxObservations: 40,
        maxMetricSamples: 1,
        maxChangeHistory: 1);
    if (owner == null || owner.profileId != profileId) return read;
    _stallOwner = owner;
    _stallRead = read;
    _lastStallReadMs = DateTime.now().millisecondsSinceEpoch;
    try {
      final snapshot = await read;
      final source = _tunnelStatus.runtime.monitor?.routeAuthoritySource;
      if (owner == _liveStallOwner &&
          source != null &&
          source.profileId == profileId &&
          source.artifactSha256 == 'sha256:${owner.artifact.configSha256}') {
        final scene = HomeNetworkScene.build(snapshot: snapshot, owner: owner);
        routingWinsFor(owner).observe(scene, source.ownerEpoch);
        if (stallHints.value != null || scene.unresolvedSuspects.isNotEmpty) {
          stallHints.observe(
              scene, source.ownerEpoch, DateTime.now().millisecondsSinceEpoch);
        }
      }
      return snapshot;
    } finally {
      if (identical(read, _stallRead)) _stallRead = null;
    }
  }

  // Home normally supplies this read. Other foreground routes share its owner
  // and in-flight snapshot, including when a sheet covers the traffic view.
  void sampleForegroundStalls() {
    final owner = _liveStallOwner;
    if (owner == null ||
        owner == _stallOwner &&
            DateTime.now().millisecondsSinceEpoch - _lastStallReadMs < 7000) {
      return;
    }
    _readTrafficAndStalls(owner.profileId).ignore();
  }

  EnhancementTargetCacheClientPort? get enhancementTargetCache =>
      _bridge.enhancementTargetCache;

  void selectTab(int index) {
    selectRoute(HomeRoute.fromIndex(index));
  }

  void selectPrimaryDestination(int index) {
    switch (index) {
      case 0:
        selectRoute(HomeRoute.home);
        return;
      case 1:
        selectRoute(_lastAdvancedRoute);
        return;
      default:
        throw RangeError.range(index, 0, 1, 'index');
    }
  }

  void selectAdvancedSection(int index) {
    selectRoute(HomeRoute.fromAdvancedSectionIndex(index));
  }

  void selectRoute(HomeRoute route) {
    if (_disposed || _route == route) return;
    if (route == HomeRoute.home) {
      _routeHistory.clear();
    } else {
      final previous = _routeHistory.indexOf(route);
      if (previous >= 0) {
        _routeHistory.removeRange(previous, _routeHistory.length);
      } else {
        _routeHistory.add(_route);
      }
    }
    _publishRoute(route);
  }

  /// A primary destination always opens its root and ends the prior journey.
  void selectDestination(HomeRoute route) {
    if (route.isSecondary) {
      throw ArgumentError.value(route, 'route', 'not a primary destination');
    }
    if (_disposed) return;
    _routeHistory.clear();
    _publishRoute(route);
  }

  HomeRoute? get backRoute => _routeHistory.isNotEmpty
      ? _routeHistory.last
      : _route == HomeRoute.home
          ? null
          : _route.isSecondary
              ? _route.primaryDestination
              : HomeRoute.home;

  void navigateBack() {
    if (_disposed) return;
    if (_route == HomeRoute.advancedProfiles && profilePreviewExpanded) {
      collapseProfilePreview();
      return;
    }
    final target = backRoute;
    if (target == null) return;
    if (_routeHistory.isNotEmpty) _routeHistory.removeLast();
    _publishRoute(target);
  }

  void _publishRoute(HomeRoute route) {
    if (_disposed || _route == route) return;
    _route = route;
    if (route.isAdvanced) {
      _lastAdvancedRoute = route;
    }
    _notify();
    if (route == HomeRoute.home &&
        _workspace.profile != null &&
        _workspace.runtimeConfig?.routingPolicy?.authoritative != true &&
        !_runtimeRefresh.inProgress) {
      unawaited(refreshRuntimeData(force: true, reportFailure: false));
    }
    if (route == HomeRoute.advancedDiagnostics) {
      unawaited(
          refreshRuntimeData(force: true, full: true, reportFailure: false));
      unawaited(syncHostDiagnostics());
      unawaited(syncNotificationPermission(ensureFreshAfterActive: true));
    }
  }

  void showHome() => selectDestination(HomeRoute.home);

  void showAdvanced() => selectRoute(_lastAdvancedRoute);

  void handleLifecycle(String state) {
    if (_disposed || state == _lifecycleState) {
      return;
    }
    _lifecycleState = state;
    _statusPolling.setForeground(state == 'resumed');
    if (state == 'resumed') {
      stallHints.resume(DateTime.now().millisecondsSinceEpoch);
    } else {
      stallHints.hide();
    }
    if (state != 'resumed' && _profileSwitchInProgress) {
      ++_profileSwitchEpoch;
    }
    _notify();
    if (_enableUiHeartbeat) {
      unawaited(_uiSession.sendHeartbeat(reason: 'lifecycle'));
    }
    if (state == 'detached') {
      unawaited(_uiSession.sendSessionEnd(reason: 'detached'));
    }
    if (state == 'resumed') {
      unawaited(syncTunnelStatus(ensureFreshAfterActive: true));
      unawaited(syncHostDiagnostics());
      unawaited(
        syncNotificationPermission(ensureFreshAfterActive: true),
      );
      unawaited(refreshRuntimeData(force: true, reportFailure: false));
      if (_importedRulesToggleAction.hasPendingOutcome) {
        unawaited(setSmartRouting(_smartRouting));
      }
    }
  }

  void recordFrameTimings(List<FrameTiming> timings) {
    if (!_disposed) {
      _uiSession.recordFrameTimings(timings);
    }
  }

  void recordPointerDown() {
    if (!_disposed) {
      _uiSession.recordPointerDown();
    }
  }

  void recordPointerUp() {
    if (!_disposed) {
      _uiSession.recordPointerUp();
    }
  }

  void recordPointerCancel() {
    if (!_disposed) {
      _uiSession.recordPointerCancel();
    }
  }

  @visibleForTesting
  Future<void> runOperation(
    Future<void> Function() action, {
    String busyPhase = 'action',
    bool Function()? shouldReportError,
  }) async {
    if (_disposed) {
      return;
    }
    final operationId = ++_nextOperationId;
    _activeOperations.add(operationId);
    if (busyPhase == tunnelStartBusyPhase) {
      _tunnelStartOperationId = operationId;
    }
    _operation = _operation.begin(busyPhase: busyPhase);
    _notify();
    try {
      await action();
    } catch (error) {
      if (busyPhase == tunnelStartBusyPhase) {
        _logTunnelPhaseFailure('start_operation', error);
      }
      if (!_disposed &&
          operationId == _nextOperationId &&
          (shouldReportError?.call() ?? true)) {
        _operation = _operation.showBridgeError(error);
        _notify();
      }
    } finally {
      _activeOperations.remove(operationId);
      final releasedStart = _tunnelStartOperationId == operationId;
      if (releasedStart) {
        _tunnelStartOperationId = null;
      }
      if (!_disposed && _activeOperations.isEmpty) {
        _replaceOperationPreservingRuntimeApplyOwner(
          _operation.complete(),
        );
        _notify();
      } else if (!_disposed && releasedStart) {
        _notify();
      }
    }
  }

  void _releaseTunnelStartOperation() {
    final operationId = _tunnelStartOperationId;
    if (operationId == null) {
      return;
    }
    _activeOperations.remove(operationId);
    _tunnelStartOperationId = null;
    _tunnelStartNotificationPreflight?.complete(null);
    _tunnelStartNotificationPreflight = null;
  }

  void _logTunnelPhaseFailure(String stage, Object error) {
    final typed = error is NetPilotControlV1Exception ? error : null;
    final knownHandle = error is NetPilotMutationPendingException ||
        error is HostControlCommandTimeoutException;
    // No raw exception text, payload, target, identity, YAML or credential.
    debugPrint(
        'NetPilotTunnel stage=$stage exceptionClass=${error.runtimeType} '
        'code=${typed?.code?.name ?? 'none'} knownHandle=$knownHandle');
  }

  void _wireCoordinators() {
    final uiDiagnostics = UiSessionDiagnostics(
      sessionId: _uiSessionId,
      startedAt: DateTime.now(),
    );
    _uiSession = UiSessionCoordinator(
      diagnostics: uiDiagnostics,
      reporter: createBridgeUiSessionReporter(
        diagnostics: uiDiagnostics,
        bridge: _bridge,
      ),
      context: _uiSessionContext,
    );
    _wireProfileCoordinators();
    _wireRuntimeCoordinators();
    _wireTunnelCoordinators();
  }

  void _notify({bool trafficOnly = false}) {
    if (trafficOnly) {
      _publishChanges(trafficOnly: true);
    } else {
      notifyListeners();
    }
  }

  @override
  void notifyListeners() => _publishChanges();

  void _publishChanges({bool trafficOnly = false}) {
    if (_disposed) return;
    if (stallHints.value != null && _stallOwner != _liveStallOwner) {
      stallHints.hide();
    }
    final traffic = _tunnelStatus.runtime.monitor?.sessionNodeTraffic;
    if (!mapEquals(_sessionNodeTraffic.value, traffic)) {
      _sessionNodeTraffic.value = traffic;
    }
    if (!trafficOnly) {
      _invalidateSelectorProbeContext();
      _profileMaintenance.value = _maintenanceInputs;
      _presentationRevision.value++;
    }
    super.notifyListeners();
  }

  void _handleProfileEditorChanged() {
    final content = contentController.text;
    if (content == _observedProfileEditorText) return;
    _observedProfileEditorText = content;
    if (_applyingEditorContent) return;

    // A preview is installed only for the exact editor text. Selection and
    // composing-range changes have already returned above.
    if (_workspace.compiledPreview.hasPreview) {
      _workspace = _workspace.clearCompiledPreview();
    }
    _notify();
  }

  void _commit(VoidCallback update, {Object? Function()? presentation}) {
    if (_disposed) {
      return;
    }
    final before = presentation?.call();
    update();
    _notify(trafficOnly: before != null && before == presentation?.call());
  }

  UiSessionReportContext _uiSessionContext() => UiSessionReportContext(
        tabIndex: _tabIndex,
        busy: _operation.busy,
        busyPhase: _operation.busyPhase,
        runtimeRefreshInProgress: _runtimeRefresh.inProgress,
        startupSelfTestInProgress: _startupSelfTestInProgress,
        exportDiagnosticsInProgress: _exportDiagnosticsInProgress,
        lifecycle: _lifecycleState,
        tunnelStatus: _tunnelStatus.lifecycle.state.wireName,
      );

  @override
  void dispose() {
    if (_disposed) {
      return;
    }
    unawaited(_uiSession.sendSessionEnd(reason: 'dispose'));
    _disposed = true;
    _releaseTunnelStartOperation();
    _activeOperations.clear();
    _runtimeApplyOperationOwner = null;
    unawaited(_tunnelAuthorityChangesSubscription?.cancel());
    _tunnelAuthorityChangesSubscription = null;
    _statusPolling.dispose();
    _statusRefresh.dispose();
    stallHints.dispose();
    _profileMaintenance.dispose();
    _selectorProbes.dispose();
    _presentationRevision.dispose();
    _sessionNodeTraffic.dispose();
    _operationErrorTimer?.cancel();
    _operationCoordinator.dispose();
    _runtimeRefresh.dispose();
    _uiSession.dispose();
    targetOperations?.removeListener(_targetOperationChanged);
    targetOperations?.dispose();
    contentController.removeListener(_handleProfileEditorChanged);
    contentController.dispose();
    probeUrlController.dispose();
    super.dispose();
  }
}
