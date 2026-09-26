import 'dart:async';

import 'package:flutter/material.dart';

import '../app_route.dart';
import '../bridge/netpilot_bridge.dart';
import '../bridge/target_evidence_models.dart';
import '../activity/target_operation_pending_card.dart';
import '../design/connection_controls.dart';
import '../diagnostics/connection_readiness.dart';
import 'home_controller.dart';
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
  })  : controller = null,
        assert((bridge == null) != (controllerFactory == null));

  const HomeScreen.withController(
      {super.key,
      required HomeController this.controller,
      this.enableDevelopmentSampleProfile = false})
      : bridge = null,
        controllerFactory = null;

  final NetPilotBridge? bridge;
  final HomeControllerFactory? controllerFactory;
  final HomeController? controller;
  final bool enableDevelopmentSampleProfile;

  @override
  State<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends State<HomeScreen> with WidgetsBindingObserver {
  late final HomeController _controller;
  final _activityBrowseStorage = PageStorageBucket();
  PageStorageBucket? _recentProblemsBrowseStorage;
  bool _spatialAccess = false;
  int _accessRefresh = 0;
  TargetIdentityView? _focusedTarget;

  void _openRecentProblems() {
    setState(() {
      _recentProblemsBrowseStorage = PageStorageBucket();
    });
    _controller.selectRoute(HomeRoute.activity);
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
      }
    });
  }

  @override
  void dispose() {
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
          final recentProblems = _recentProblemsBrowseStorage;
          final presenter = HomePagePresenter(
            controller: _controller,
            activityBrowseStorage: recentProblems ?? _activityBrowseStorage,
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
            dialogs: HomeDialogs(context,
                androidConnectionOwnerRulesAvailable: () =>
                    _controller.androidConnectionOwnerRulesAvailable,
                connectionControlsBuilder: (context,
                        {required localOperationInProgress,
                        required compact}) =>
                    HomeConnectionControls(
                        controller: _controller,
                        localOperationInProgress: localOperationInProgress,
                        compact: compact)),
            enableDevelopmentSampleProfile:
                widget.enableDevelopmentSampleProfile,
          );
          final page = presenter.build(context);
          void showConnectionEvidence() =>
              presenter.openStatusExplanation(context);
          final shell = PopScope<void>(
            canPop: _controller.backRoute == null,
            onPopInvokedWithResult: (didPop, _) {
              if (!didPop) {
                _controller.navigateBack();
              }
            },
            child: HomeShell(
              route: state.route,
              page: page,
              connectionIdentity: state.route.isSecondary
                  ? null
                  : (previewBadge) => HomeConnectionIdentity(
                        controller: _controller,
                        onShowEvidence: showConnectionEvidence,
                        previewBadge: previewBadge,
                      ),
              connectionAction: state.route.isSecondary
                  ? null
                  : HomeConnectionControls(
                      controller: _controller,
                      actionOnly: true,
                    ),
              onShowConnectionEvidence:
                  state.route.isSecondary ? null : showConnectionEvidence,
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
              onRouteSelected: (route) {
                if (_recentProblemsBrowseStorage != null ||
                    _focusedTarget != null) {
                  setState(() {
                    _recentProblemsBrowseStorage = null;
                    _focusedTarget = null;
                  });
                }
                _controller.selectDestination(route);
              },
              onOpenDiagnostics: () => presenter.openDetailDiagnostics(context),
              onBack: _controller.navigateBack,
              appDiagnostics: state.hostDiagnostics?.app,
            ),
          );
          return TickerMode(
              enabled: state.lifecycleState == 'resumed', child: shell);
        },
      ),
    );
  }
}
