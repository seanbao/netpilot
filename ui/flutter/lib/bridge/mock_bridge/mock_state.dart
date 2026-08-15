part of 'mock_bridge.dart';

const String _mockCoreStateLineage = 's1:11111111111111111111111111111111';
const String _mockHostStateLineage = 'h1:11111111111111111111111111111111';

bool get _tunnelRunning =>
    _tunnelStatus.lifecycle.state == TunnelLifecycleStateView.running;
bool get _tunnelStopping =>
    _tunnelStatus.lifecycle.state == TunnelLifecycleStateView.stopping;
TunnelLifecycleStateView _startTunnelState = TunnelLifecycleStateView.running;
TunnelTransitionView _startTunnelTransition = const TunnelTransitionView(
  phase: TunnelTransitionPhaseView.idle,
);
TunnelFailureView? _startTunnelFailure;
List<TunnelRuntimeEventView>? _startTunnelEvents;
bool? _startServiceActive;
bool? _startTunActive;
bool? _startCommandServerActive;
bool? _startRuntimeMonitorActive;
bool _notificationPermissionGranted = true;
String _lastOpenedPlatformSettings = '';
bool _probeCacheUpdated = true;
bool _probeReloadRequested = false;
bool _probeAllFailed = false;
String _probeSecondError = 'mock failure';
bool _runtimeDiagnosticsCleared = false;
String _lastExportedDiagnosticsText = '';
String _lastExportedDiagnosticsFileName = '';
int _lastRuntimeConfigMaxObservations = 0;
int _lastRuntimeConfigMaxMetricSamples = 0;
int _maxRuntimeConfigMaxObservationsSeen = 0;
int _maxRuntimeConfigMaxMetricSamplesSeen = 0;
int _runtimeConfigCallCount = 0;
int _tunnelStatusCallCount = 0;
TunnelStopReasonView? _lastStopReason;
String _runtimeApplyState = 'not_required';
int? _runtimeApplyTargetGeneration;
int _runtimeApplyPendingReads = 0;
int _lastProbeMaxPaths = 0;
final Map<common.Operation, String> _operationErrors = {};
final Map<String, Map<String, dynamic>> _savedProfiles = {};
final Map<String, Map<String, dynamic>> _runtimePolicies = {};
int _mockUpdatedAt = 1000;
int _mockProfileSequence = 0;
int _mockTunnelSessionGeneration = 0;
int _mockHostGeneration = 1;
TunnelStatusView _tunnelStatus = _emptyMockTunnelStatus();
HostDiagnosticsView _hostDiagnostics = _emptyMockHostDiagnostics();
String _activeProfileID = '';
Map<String, dynamic> _uiPreferences = _emptyUiPreferences();
