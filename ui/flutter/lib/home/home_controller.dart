library;

import 'dart:async';
import 'dart:ui' show FrameTiming;

import 'package:flutter/widgets.dart';

import '../app_operation_coordinator.dart';
import '../app_operation_state.dart';
import '../app_route.dart';
import '../bridge/control_v1_errors.dart';
import '../bridge/models.dart';
import '../bridge/netpilot_bridge.dart';
import '../bridge/ui_session_reporter_adapter.dart';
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
import '../rules/imported_rules_toggle_coordinator.dart';
import '../rules/imported_rules_toggle_state.dart';
import '../rules/runtime_mutation_action_coordinator.dart';
import '../rules/runtime_mutation_coordinator.dart';
import '../rules/runtime_mutation_state.dart';
import '../rules/runtime_policy_editor.dart';
import '../rules/runtime_rule_action_coordinator.dart';
import '../rules/runtime_rule_command_coordinator.dart';
import 'home_view_state.dart';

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
});
typedef HomeRuleDraftEditor = Future<RuleOverlayDraft?> Function(
  RuleOverlayDraft draft,
  List<PathRefView> availablePaths, {
  required bool Function() isCurrent,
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
  HomeController({
    required NetPilotBridge bridge,
    TunnelStatusRefreshCoordinator? statusRefreshCoordinator,
  })  : _bridge = bridge,
        _statusRefresh =
            statusRefreshCoordinator ?? TunnelStatusRefreshCoordinator() {
    _wireCoordinators();
    contentController.addListener(_handleProfileEditorChanged);
  }

  final NetPilotBridge _bridge;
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
  final probeUrlController = TextEditingController(
    text: 'https://cp.cloudflare.com/generate_204',
  );

  ProfileWorkspaceSnapshot _workspace = const ProfileWorkspaceSnapshot.empty();
  ProfileHydrationState _profileHydration =
      const ProfileHydrationState.catalogLoading(attempt: 0);
  TunnelStatusView _tunnelStatus = TunnelStatusView.stopped();
  HostDiagnosticsView? _hostDiagnostics;
  bool _smartRouting = true;
  bool _quickSettingsHintAcknowledged = false;
  NotificationPermissionView? _notificationPermission;
  HomeRoute _route = HomeRoute.home;
  HomeRoute _lastAdvancedRoute = HomeRoute.advancedProfiles;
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
  int _tunnelCommandGeneration = 0;
  int _profileActionGeneration = 0;
  bool _tunnelStopInProgress = false;
  bool _tunnelFailureResolutionInProgress = false;
  BuiltInPolicyCatalogView? _builtInPolicyCatalog;
  bool _policyCatalogLoading = false;
  String _policyCatalogError = '';
  Future<TunnelStatusView>? _tunnelStopRequest;
  StreamSubscription<void>? _tunnelAuthorityChangesSubscription;
  String _tunnelAuthorityErrorDetail = '';
  bool _started = false;
  bool _disposed = false;
  bool _applyingEditorContent = false;
  Object? _scheduledProfileHydrationRecoveryOwner;

  bool get isActive => !_disposed;

  HomeViewState get state => HomeViewState(
        workspace: _workspace,
        profileEditor: _profileEditor,
        profileHydration: _profileHydration,
        tunnelStatus: _tunnelStatus,
        hostDiagnostics: _hostDiagnostics,
        operation: _operation,
        smartRouting: _smartRouting,
        quickSettingsHintAcknowledged: _quickSettingsHintAcknowledged,
        notificationPermission: _notificationPermission,
        route: _route,
        startupSelfTestInProgress: _startupSelfTestInProgress,
        startupSelfTestOutcome: _startupSelfTestOutcome,
        startupSelfTestError: _startupSelfTestError,
        startupSelfTestAttemptCount: _startupSelfTestAttemptCount,
        exportDiagnosticsInProgress: _exportDiagnosticsInProgress,
        runtimeConfigRefreshedAt: _runtimeConfigRefreshedAt,
        runtimeRefreshInProgress: _runtimeRefresh.inProgress,
        lifecycleState: _lifecycleState,
        tunnelAuthorityState: _statusRefresh.authorityState,
        tunnelStopInProgress: _tunnelStopInProgress,
        tunnelFailureResolutionInProgress: _tunnelFailureResolutionInProgress,
        builtInPolicyCatalog: _builtInPolicyCatalog,
        policyCatalogLoading: _policyCatalogLoading,
        policyCatalogError: _policyCatalogError,
      );

  int get _tabIndex => _route.index;

  set _tabIndex(int value) {
    final route = HomeRoute.fromIndex(value);
    _route = route;
    if (route.isAdvanced) {
      _lastAdvancedRoute = route;
    }
  }

  ProfileEditorSnapshot get _profileEditor => profileEditorSnapshot(
        workspace: _workspace,
        content: contentController.text,
      );

  UiOperationState get _operation => _operationCoordinator.state;

  @visibleForTesting
  bool get isTunnelStatusPolling => _statusPolling.isPolling;

  set _operation(UiOperationState value) {
    if (!identical(_operationCoordinator.state, value)) {
      _runtimeApplyOperationOwner = null;
    }
    _operationCoordinator.replaceState(value);
  }

  bool get _ownsRuntimeApplyOperation => identical(
        _runtimeApplyOperationOwner,
        _operation,
      );

  void _claimRuntimeApplyOperation(UiOperationState value) {
    _operationCoordinator.replaceState(value);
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
    _operationCoordinator.replaceState(value);
    _runtimeApplyOperationOwner = retainOwner ? _operation : null;
    return true;
  }

  void _replaceOperationPreservingRuntimeApplyOwner(
    UiOperationState value,
  ) {
    final preserveOwner = _ownsRuntimeApplyOperation;
    _operationCoordinator.replaceState(value);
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
    _observeTunnelAuthorityChanges();
    _runtimeRefresh.startPeriodic(
      onRefresh: () => unawaited(refreshRuntimeData()),
    );
    _uiSession.startHeartbeat();
    await Future.wait<void>([
      restoreAppState(),
      syncTunnelStatus(),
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
    _route = route;
    if (route.isAdvanced) {
      _lastAdvancedRoute = route;
    }
    _notify();
    if (route == HomeRoute.home &&
        _workspace.profile != null &&
        _workspace.runtimeConfig?.routingPolicy?.authoritative != true &&
        !_runtimeRefresh.inProgress) {
      unawaited(refreshRuntimeData(force: true));
    }
    if (route == HomeRoute.advancedDiagnostics) {
      unawaited(refreshRuntimeData(force: true));
      unawaited(syncHostDiagnostics());
    }
    unawaited(_uiSession.sendHeartbeat(reason: 'tab'));
  }

  void showHome() => selectRoute(HomeRoute.home);

  void showAdvanced() => selectRoute(_lastAdvancedRoute);

  void handleLifecycle(String state) {
    if (_disposed) {
      return;
    }
    _lifecycleState = state;
    _notify();
    unawaited(_uiSession.sendHeartbeat(reason: 'lifecycle'));
    if (state == 'detached') {
      unawaited(_uiSession.sendSessionEnd(reason: 'detached'));
    }
    if (state == 'resumed') {
      unawaited(syncTunnelStatus(ensureFreshAfterActive: true));
      unawaited(syncHostDiagnostics());
      unawaited(
        syncNotificationPermission(ensureFreshAfterActive: true),
      );
      unawaited(refreshRuntimeData(force: true));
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
      if (!_disposed &&
          operationId == _nextOperationId &&
          (shouldReportError?.call() ?? true)) {
        _operation = _operation.showBridgeError(error);
        _notify();
      }
    } finally {
      _activeOperations.remove(operationId);
      if (_tunnelStartOperationId == operationId) {
        _tunnelStartOperationId = null;
      }
      if (!_disposed && _activeOperations.isEmpty) {
        _replaceOperationPreservingRuntimeApplyOwner(
          _operation.complete(),
        );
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

  void _notify() {
    if (!_disposed) {
      notifyListeners();
    }
  }

  void _handleProfileEditorChanged() {
    if (!_applyingEditorContent) {
      final preview = _workspace.compiledPreview;
      if (preview.hasPreview &&
          preview.contentSha256 !=
              profileEditorContentSha256(contentController.text)) {
        _workspace = _workspace.clearCompiledPreview();
      }
      _notify();
    }
  }

  void _commit(VoidCallback update) {
    if (_disposed) {
      return;
    }
    update();
    notifyListeners();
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
    _activeOperations.clear();
    _tunnelStartOperationId = null;
    _runtimeApplyOperationOwner = null;
    unawaited(_tunnelAuthorityChangesSubscription?.cancel());
    _tunnelAuthorityChangesSubscription = null;
    _statusPolling.dispose();
    _statusRefresh.dispose();
    _operationCoordinator.dispose();
    _runtimeRefresh.dispose();
    _uiSession.dispose();
    contentController.removeListener(_handleProfileEditorChanged);
    contentController.dispose();
    probeUrlController.dispose();
    super.dispose();
  }
}
