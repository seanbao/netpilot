import '../app_operation_state.dart';
import '../app_route.dart';
import '../bridge/models.dart';
import '../diagnostics/startup_self_test_state.dart';
import '../diagnostics/tunnel_status_refresh_coordinator.dart';
import '../profile/profile_workspace_state.dart';
import '../profile/profile_editor_state.dart';
import '../profile/profile_hydration_state.dart';

/// Immutable render snapshot exposed by [HomeController].
class HomeViewState {
  const HomeViewState({
    required this.workspace,
    required this.profileEditor,
    required this.profileHydration,
    required this.tunnelStatus,
    required this.hostDiagnostics,
    required this.operation,
    required this.smartRouting,
    this.quickSettingsHintAcknowledged = false,
    required this.notificationPermission,
    required this.route,
    required this.startupSelfTestInProgress,
    this.pathProbeInProgress = false,
    this.startupSelfTestOutcome = StartupSelfTestOutcome.notRun,
    this.startupSelfTestError = '',
    this.startupSelfTestAttemptCount = 0,
    required this.exportDiagnosticsInProgress,
    required this.runtimeConfigRefreshedAt,
    required this.runtimeRefreshInProgress,
    required this.lifecycleState,
    required this.tunnelAuthorityState,
    this.recoveringStartup = false,
    this.tunnelStartInProgress = false,
    this.canCancelLocalTunnelStart = false,
    required this.tunnelStopInProgress,
    required this.tunnelFailureResolutionInProgress,
    this.builtInPolicyCatalog,
    this.policyCatalogLoading = false,
    this.policyCatalogError = '',
  });

  final ProfileWorkspaceSnapshot workspace;
  final ProfileEditorSnapshot profileEditor;
  final ProfileHydrationState profileHydration;
  final TunnelStatusView tunnelStatus;
  final HostDiagnosticsView? hostDiagnostics;
  final UiOperationState operation;
  final bool smartRouting;
  final bool quickSettingsHintAcknowledged;
  final NotificationPermissionView? notificationPermission;
  final HomeRoute route;
  final bool startupSelfTestInProgress;
  final bool pathProbeInProgress;
  final StartupSelfTestOutcome startupSelfTestOutcome;
  final String startupSelfTestError;
  final int startupSelfTestAttemptCount;
  final bool exportDiagnosticsInProgress;
  final DateTime? runtimeConfigRefreshedAt;
  final bool runtimeRefreshInProgress;
  final String lifecycleState;
  final TunnelAuthoritySyncState tunnelAuthorityState;
  final bool recoveringStartup;
  final bool tunnelStartInProgress;
  final bool canCancelLocalTunnelStart;
  final bool tunnelStopInProgress;
  final bool tunnelFailureResolutionInProgress;
  final BuiltInPolicyCatalogView? builtInPolicyCatalog;
  final bool policyCatalogLoading;
  final String policyCatalogError;

  int get tabIndex => route.index;

  ProfileView? get profile => workspace.profile;
  List<ProfileSummaryView> get profiles => workspace.profiles;
  RuntimeConfigView? get runtimeConfig => workspace.runtimeConfig;
  PathProbeResultView? get pathProbeResult => workspace.pathProbeResult;
  CompiledProfilePreview get compiledPreview => workspace.compiledPreview;
  bool get tunnelAuthorityReady =>
      tunnelAuthorityState == TunnelAuthoritySyncState.ready;
  bool get readingInitialProfiles =>
      profileHydration.status == ProfileHydrationStatus.catalogLoading ||
      profileHydration.status == ProfileHydrationStatus.hydrating;

  // Never hide a live session, a failed read, a pending choice, or any
  // action that needs the user. Later refreshes keep the current workspace.
  bool get initialHomeRead => route == HomeRoute.home && _initialRead;
  // Opening a file or switching tabs can expose the header while the
  // first status read is pending. A real warning still takes precedence.
  bool get initialTunnelRead => !tunnelAuthorityReady && _initialRead;

  bool get _initialRead =>
      (recoveringStartup ||
          (profileHydration.attempt == 0 && readingInitialProfiles)) &&
      !profileEditor.hasUnsavedChanges &&
      tunnelStatus.lifecycle.state == TunnelLifecycleStateView.stopped &&
      !tunnelStartInProgress &&
      !tunnelStopInProgress &&
      !tunnelFailureResolutionInProgress &&
      operation.error == null &&
      operation.notice == null &&
      tunnelReadWarning == null &&
      profileHydration.status != ProfileHydrationStatus.failed &&
      (workspace.profile != null ||
          workspace.profiles.isEmpty ||
          readingInitialProfiles) &&
      (tunnelAuthorityState == TunnelAuthoritySyncState.unknown ||
          tunnelAuthorityState == TunnelAuthoritySyncState.syncing ||
          (tunnelAuthorityReady && readingInitialProfiles));

  bool get tunnelMutationBlocked =>
      !tunnelAuthorityReady ||
      recoveringStartup &&
          tunnelStatus.lifecycle.state != TunnelLifecycleStateView.running;
  TunnelStatusReadWarning? get tunnelReadWarning => operation.tunnelReadWarning;
  bool get tunnelStatusUnconfirmed =>
      !tunnelAuthorityReady || tunnelReadWarning != null;
  bool get showQuickSettingsHint =>
      tunnelStatus.lifecycle.state == TunnelLifecycleStateView.running &&
      !quickSettingsHintAcknowledged;
}
