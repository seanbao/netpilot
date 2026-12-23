import 'dart:async';
import 'dart:ui' show AppExitType;

import 'package:flutter/material.dart';

import '../app_route.dart';
import '../app_strings.dart';
import '../bridge/android_launch_handoff.dart';
import '../bridge/control_v1_transport.dart'
    show acknowledgeAndroidLaunchHandoff;
import '../bridge/netpilot_bridge.dart';
import '../bridge/target_evidence_models.dart';
import '../activity/target_operation_pending_card.dart';
import '../activity/target_evidence_page.dart' show AccessNavigation;
import '../design/connection_controls.dart';
import '../design/atlas_viewport.dart';
import '../design/experience_strings.dart';
import '../diagnostics/tunnel_status_refresh_coordinator.dart'
    show tunnelAuthoritySyncBusyPhase;
import '../diagnostics/connection_readiness.dart';
import '../profile/profile_lifecycle_page.dart';
import '../platform/desktop/desktop_window_channel.dart';
import 'home_controller.dart';
import 'home_initial_read.dart';
import 'home_dialogs.dart';
import 'home_connection_controls.dart';
import 'home_page_presenter.dart';
import 'home_shell.dart';

typedef HomeControllerFactory = HomeController Function();

class HomeScreen extends StatefulWidget {
  const HomeScreen({
    super.key,
    this.bridge,
    this.controllerFactory,
    this.enableDevelopmentSampleProfile = false,
    this.androidLaunchHandoffs,
    this.desktopWindow,
    this.onQuit,
  })  : controller = null,
        assert((bridge == null) != (controllerFactory == null));

  const HomeScreen.withController(
      {super.key,
      required HomeController this.controller,
      this.enableDevelopmentSampleProfile = false,
      this.androidLaunchHandoffs,
      this.desktopWindow,
      this.onQuit})
      : bridge = null,
        controllerFactory = null;

  final NetPilotBridge? bridge;
  final HomeControllerFactory? controllerFactory;
  final HomeController? controller;
  final bool enableDevelopmentSampleProfile;
  final Stream<AndroidLaunchDelivery>? androidLaunchHandoffs;
  final DesktopWindowChannel? desktopWindow;
  final VoidCallback? onQuit;

  @override
  State<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends State<HomeScreen> with WidgetsBindingObserver {
  late final HomeController _controller;
  StreamSubscription<void>? _launchSubscription;
  int _latestLaunchId = 0;
  int _presentedLaunchId = 0;
  Future<void>? _yamlImport;
  final _activityBrowseStorage = PageStorageBucket();
  final _accessNavigation = AccessNavigation();
  final _primaryPages = <HomeRoute, Widget>{};
  PageStorageBucket? _recentProblemsBrowseStorage;
  bool _spatialAccess = false;
  int _accessRefresh = 0;
  HomeRoute? _visibleRoute;
  TargetIdentityView? _focusedTarget;

  void _openRecentProblems() {
    setState(() {
      _recentProblemsBrowseStorage = PageStorageBucket();
      _focusedTarget = null;
    });
    _controller.selectRoute(HomeRoute.activity);
  }

  void _clearActivitySelection() {
    if (_recentProblemsBrowseStorage != null || _focusedTarget != null) {
      setState(() {
        _recentProblemsBrowseStorage = null;
        _focusedTarget = null;
      });
    }
  }

  HomeDialogs _dialogs(BuildContext context) => HomeDialogs(
        context,
        androidConnectionOwnerRulesAvailable: () =>
            _controller.androidConnectionOwnerRulesAvailable,
        connectionControlsBuilder: (context,
                {required localOperationInProgress, required compact}) =>
            HomeConnectionControls(
                controller: _controller,
                localOperationInProgress: localOperationInProgress,
                compact: compact),
      );

  void _showLaunchMessage(String message) {
    ScaffoldMessenger.of(context)
        .showSnackBar(SnackBar(content: Text(message)));
  }

  void _returnToWorkspace() => Navigator.of(context).popUntil(
        (route) =>
            route.isFirst ||
            route.popDisposition == RoutePopDisposition.doNotPop,
      );

  bool _currentLaunch(int id) => mounted && id == _latestLaunchId;

  Future<void> _acknowledgeAfterPresentation(int id) async {
    if (widget.androidLaunchHandoffs == null ||
        !_currentLaunch(id) ||
        _presentedLaunchId == id) {
      return;
    }
    await WidgetsBinding.instance.endOfFrame;
    if (!_currentLaunch(id) || _presentedLaunchId == id) return;
    _presentedLaunchId = id;
    await acknowledgeAndroidLaunchHandoff(id);
  }

  Future<void> _receiveLaunch(AndroidLaunchDelivery delivery) async {
    final id = delivery.handoffId;
    if (!mounted || id < _latestLaunchId) return;
    if (id == _latestLaunchId) {
      // A replay to the same Flutter instance may only need its receipt resent.
      if (id == _presentedLaunchId && widget.androidLaunchHandoffs != null) {
        await acknowledgeAndroidLaunchHandoff(id);
      }
      return;
    }
    _latestLaunchId = id;
    await _presentLaunch(delivery.handoff, id);
    // Also consumes a rejected import whose staging never reached a preview.
    await _acknowledgeAfterPresentation(id);
  }

  Future<void> _presentLaunch(AndroidLaunchHandoff handoff, int id) async {
    if (handoff case AndroidShortcutHandoff(:final destination)) {
      final route = switch (destination) {
        AndroidShortcutDestination.profiles => HomeRoute.advancedProfiles,
        AndroidShortcutDestination.activity => HomeRoute.activity,
        AndroidShortcutDestination.access => HomeRoute.advancedPolicy,
      };
      _returnToWorkspace();
      _clearActivitySelection();
      _controller.selectDestination(route.primaryDestination);
      if (route.isSecondary) _controller.selectRoute(route);
      return;
    }

    if (handoff case AndroidLaunchFailure(:final error)) {
      final t = context.t;
      _showLaunchMessage(switch (error) {
        AndroidLaunchError.invalidSubscription =>
          t.isZh ? '请打开 HTTPS 订阅链接。' : 'Open an HTTPS subscription link.',
        AndroidLaunchError.invalidFile => t.profileFileTypeUnsupported,
        AndroidLaunchError.invalidYaml => t.profileFileSourceInvalid,
        AndroidLaunchError.fileTooLarge => t.isZh
            ? 'YAML 配置超过 1 MiB。请选择更小的文件。'
            : 'YAML profiles are limited to 1 MiB. Choose a smaller file.',
        AndroidLaunchError.fileUnreadable => t.profileFileReadFailed,
      });
      return;
    }

    if (handoff is AndroidYamlHandoff) {
      if (_yamlImport case final previous?) {
        // Dismiss an older preview so its import can release the staged file.
        _returnToWorkspace();
        await previous;
        if (!mounted || id != _latestLaunchId) return;
      }
    }
    final t = context.t;
    final state = _controller.state;
    if (state.profileEditor.hasUnsavedChanges) {
      _showLaunchMessage(t.profileDraftBlocksSavedProfileActions);
      return;
    }
    if (handoff is AndroidYamlHandoff &&
        state.operation.busy &&
        state.operation.busyPhase != tunnelAuthoritySyncBusyPhase) {
      _showLaunchMessage(t.operationInProgress);
      return;
    }
    _returnToWorkspace();
    if (ModalRoute.of(context)?.isCurrent == false) {
      _showLaunchMessage(t.operationInProgress);
      return;
    }
    _clearActivitySelection();
    _controller.selectDestination(HomeRoute.advancedProfiles);
    final dialogs = _dialogs(context);
    if (handoff case AndroidSubscriptionReviewHandoff(:final source)) {
      try {
        final profile = await _controller.subscriptionReviewProfile(source);
        if (!mounted || !_currentLaunch(id)) return;
        if (profile == null) {
          _showLaunchMessage(
              t.isZh ? '此订阅提醒已失效。' : 'This subscription alert is out of date.');
          return;
        }
        unawaited(HomePagePresenter(controller: _controller, dialogs: dialogs)
            .openProfileMaintenance(context,
                notificationProfile: profile,
                subscriptionUpdate: (
              source: source,
              requireAvailableUpdate: true
            )));
      } catch (_) {
        if (_currentLaunch(id)) _showLaunchMessage(t.profileCatalogFailed);
      }
      return;
    }
    if (handoff case AndroidSubscriptionHandoff(:final url, :final name)) {
      if (_controller.dailyUseClient == null) {
        _showLaunchMessage(t.profileCatalogFailed);
        return;
      }
      final review =
          HomePagePresenter(controller: _controller, dialogs: dialogs)
              .openProfileMaintenance(context,
                  creationSource: ProfileCreationSource.subscription,
                  initialSubscription: (url: url, name: name));
      if (widget.desktopWindow != null) await review;
    } else if (handoff case AndroidYamlHandoff(:final name, :final content)) {
      final importing = _controller.pickProfileFile(
        openedFile: (name: name, content: content),
        handoffCurrent: () => _currentLaunch(id),
        tabIndexAfterImport: HomeRoute.advancedProfiles.index,
        confirmPreview: (preview) async {
          if (!_currentLaunch(id)) return null;
          final decision = dialogs.confirmProfileImport(preview,
              remainingFiles: widget.desktopWindow?.remainingFiles,
              cancelRemaining: widget.desktopWindow?.cancelRemaining,
              authority: _controller.profileMaintenanceChanges,
              canConfirm: () =>
                  _currentLaunch(id) &&
                  _controller.externalProfileActionsReady &&
                  !_controller.state.operation.busy);
          unawaited(_acknowledgeAfterPresentation(id));
          return decision;
        },
      );
      _yamlImport = importing;
      try {
        await importing;
      } finally {
        if (identical(_yamlImport, importing)) _yamlImport = null;
      }
    }
  }

  @override
  void initState() {
    super.initState();
    _controller = widget.controller ??
        widget.controllerFactory?.call() ??
        HomeController(bridge: widget.bridge!);
    WidgetsBinding.instance.addObserver(this);
    final lifecycle = WidgetsBinding.instance.lifecycleState;
    if (lifecycle != null && lifecycle != AppLifecycleState.detached) {
      _controller.handleLifecycle(lifecycle.name);
    }
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        unawaited(_controller.start());
        // Pausing the desktop stream also defers reading the next file's bytes.
        // Android uses delivery receipts and replaces superseded intents.
        _launchSubscription = widget.desktopWindow?.launchHandoffs
                .asyncMap(_receiveLaunch)
                .listen(null) ??
            widget.androidLaunchHandoffs?.listen(_receiveLaunch);
      }
    });
  }

  @override
  void dispose() {
    unawaited(_launchSubscription?.cancel());
    WidgetsBinding.instance.removeObserver(this);
    if (widget.controller == null) _controller.dispose();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _controller.handleLifecycle(state.name);
  }

  @override
  Widget build(BuildContext context) {
    return ConnectionControlsScope(
      controlsBuilder: (context,
              {required localOperationInProgress, required compact}) =>
          HomeConnectionControls(
              controller: _controller,
              localOperationInProgress: localOperationInProgress,
              compact: compact),
      child: ListenableBuilder(
        listenable: _controller.presentationChanges,
        builder: (context, _) {
          final state = _controller.state;
          final route = state.route;
          if (route == HomeRoute.activity && _visibleRoute != route) {
            _accessRefresh++;
          }
          _visibleRoute = route;
          final recentProblems = _recentProblemsBrowseStorage;
          final presenter = HomePagePresenter(
            controller: _controller,
            activityBrowseStorage: recentProblems ?? _activityBrowseStorage,
            accessNavigation: _accessNavigation,
            preferRecentProblems: recentProblems != null,
            accessRefresh: _accessRefresh,
            spatialAccess: recentProblems == null && _spatialAccess,
            onSpatialAccessChanged: recentProblems != null
                ? null
                : (value) => setState(() => _spatialAccess = value),
            onOpenRecentProblems: _openRecentProblems,
            focusedTarget: _focusedTarget,
            onFocusTarget: (target) {
              setState(() {
                _focusedTarget = target;
                _recentProblemsBrowseStorage = null;
              });
              _controller.selectDestination(HomeRoute.activity);
            },
            dialogs: _dialogs(context),
            enableDevelopmentSampleProfile:
                widget.enableDevelopmentSampleProfile,
          );
          final initialRead = state.initialHomeRead;
          final current = initialRead
              ? HomeInitialRead(
                  checkingTunnel: !state.tunnelAuthorityReady,
                  readingProfiles: state.readingInitialProfiles)
              : presenter.build(context);
          if (!route.isSecondary) _primaryPages[route] = current;
          final page = Stack(fit: StackFit.expand, children: [
            for (final entry in _primaryPages.entries)
              Offstage(
                key: ValueKey(entry.key),
                offstage: entry.key != route,
                child: TickerMode(
                  enabled: entry.key == route,
                  child: ExcludeSemantics(
                    excluding: entry.key != route,
                    child: ExcludeFocus(
                        excluding: entry.key != route, child: entry.value),
                  ),
                ),
              ),
            if (route.isSecondary) current,
          ]);
          void showConnectionEvidence() =>
              presenter.openStatusExplanation(context);
          final shell = PopScope<void>(
            canPop: _controller.backRoute == null,
            onPopInvokedWithResult: (didPop, _) {
              if (didPop) return;
              if (state.route == HomeRoute.activity &&
                  _accessNavigation.closeCurrentView()) {
                return;
              }
              _controller.navigateBack();
            },
            child: HomeShell(
              route: state.route,
              page: page,
              hasProfile: state.workspace.profile != null,
              liveAtlas: presenter.showsLiveAtlas(context),
              initialHomeRead: initialRead || state.initialTunnelRead,
              connectionIdentity: initialRead
                  ? null
                  : HomeConnectionIdentity(
                      controller: _controller,
                      onShowEvidence: showConnectionEvidence,
                    ),
              connectionAction: initialRead ||
                      state.initialTunnelRead ||
                      state.route.isSecondary
                  ? null
                  : HomeConnectionControls(
                      controller: _controller,
                      actionOnly: true,
                    ),
              pendingTargetOperation: _controller.targetOperations == null
                  ? null
                  : TargetOperationPendingCard(
                      coordinator: _controller.targetOperations!,
                      compact: true,
                      connectionControlsBuilder: (context,
                              {required localOperationInProgress,
                              required compact}) =>
                          HomeConnectionControls(
                              controller: _controller,
                              localOperationInProgress:
                                  localOperationInProgress,
                              compact: compact)),
              operation: state.operation,
              onDismissOperationError: _controller.dismissOperationError,
              tunnelAuthorityState: state.tunnelAuthorityState,
              stopAwaitingConfirmation: state.tunnelAuthorityReady &&
                  tunnelStopAwaitingReconciliation(state.tunnelStatus,
                      stopInProgress: state.tunnelStopInProgress),
              onRetryTunnelAuthority: () {
                unawaited(
                  _controller.syncTunnelStatus(ensureFreshAfterActive: true),
                );
              },
              onRefresh: () {
                if (state.operation.busy) return;
                if (state.route == HomeRoute.activity) {
                  setState(() => _accessRefresh++);
                } else if (state.route == HomeRoute.advancedProfiles) {
                  unawaited(_controller.restoreAppState());
                }
                unawaited(
                    _controller.syncTunnelStatus(ensureFreshAfterActive: true));
                unawaited(
                    _controller.refreshRuntimeData(force: true, full: true));
              },
              onOpenSection: _controller.selectRoute,
              onRouteSelected: (route) {
                if (route == HomeRoute.activity && state.route == route) {
                  _clearActivitySelection();
                }
                _controller.selectDestination(route);
              },
              onOpenSettings: () => presenter.openSettings(context),
              onImport:
                  state.operation.busy || state.profileEditor.hasUnsavedChanges
                      ? null
                      : () => presenter.pickFile(HomeRoute.advancedProfiles),
              onQuit: widget.onQuit ??
                  () => WidgetsBinding.instance
                      .exitApplication(AppExitType.cancelable),
              onBack: _controller.navigateBack,
            ),
          );
          return TickerMode(
            enabled: state.lifecycleState == 'resumed',
            child: AtlasSessionAction(
              action: HomeConnectionControls(
                  controller: _controller, actionOnly: true, compact: true),
              child: shell,
            ),
          );
        },
      ),
    );
  }
}
