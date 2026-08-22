import 'dart:async';
import 'dart:ui' show FrameTiming;

import 'package:flutter/material.dart';

import '../bridge/netpilot_bridge.dart';
import 'home_controller.dart';
import 'home_dialogs.dart';
import 'home_page_presenter.dart';
import 'home_shell.dart';

typedef HomeControllerFactory = HomeController Function();

class HomeScreen extends StatefulWidget {
  const HomeScreen({
    super.key,
    this.bridge,
    this.controllerFactory,
    this.enableDevelopmentSampleProfile = false,
  }) : assert((bridge == null) != (controllerFactory == null));

  final NetPilotBridge? bridge;
  final HomeControllerFactory? controllerFactory;
  final bool enableDevelopmentSampleProfile;

  @override
  State<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends State<HomeScreen> with WidgetsBindingObserver {
  late final HomeController _controller;

  @override
  void initState() {
    super.initState();
    _controller = widget.controllerFactory?.call() ??
        HomeController(bridge: widget.bridge!);
    WidgetsBinding.instance.addObserver(this);
    WidgetsBinding.instance.addTimingsCallback(_handleFrameTimings);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        unawaited(_controller.start());
      }
    });
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    WidgetsBinding.instance.removeTimingsCallback(_handleFrameTimings);
    _controller.dispose();
    super.dispose();
  }

  void _handleFrameTimings(List<FrameTiming> timings) {
    _controller.recordFrameTimings(timings);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _controller.handleLifecycle(state.name);
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: _controller,
      builder: (context, _) {
        final state = _controller.state;
        final page = HomePagePresenter(
          controller: _controller,
          dialogs: HomeDialogs(context),
          enableDevelopmentSampleProfile: widget.enableDevelopmentSampleProfile,
        ).build(context);
        return PopScope<void>(
          canPop: !state.route.isAdvanced,
          onPopInvokedWithResult: (didPop, _) {
            if (!didPop && state.route.isAdvanced) {
              _controller.showHome();
            }
          },
          child: HomeShell(
            route: state.route,
            page: page,
            operation: state.operation,
            tunnelAuthorityState: state.tunnelAuthorityState,
            onRetryTunnelAuthority: () {
              unawaited(
                _controller.syncTunnelStatus(ensureFreshAfterActive: true),
              );
            },
            onPrimaryDestinationSelected: _controller.selectPrimaryDestination,
            onPointerDown: _controller.recordPointerDown,
            onPointerUp: _controller.recordPointerUp,
            onPointerCancel: _controller.recordPointerCancel,
            appDiagnostics: state.hostDiagnostics?.app,
          ),
        );
      },
    );
  }
}
