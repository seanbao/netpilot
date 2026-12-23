part of 'home_controller.dart';

extension HomeTunnelActions on HomeController {
  void _wireTunnelCoordinators() {
    _tunnelCommand = TunnelCommandCoordinator(
      requestNotificationPermission: _requestStartNotificationPermission,
      startTunnel: _bridge.startTunnel,
      stopTunnel: () => _submitTunnelStop(TunnelStopReasonView.user),
    );
    final pathProbe = PathProbeCoordinator(
      current: () => _workspace,
      currentTunnelStatus: () => _tunnelStatus,
      probePaths: (
        profileId, {
        required url,
        required timeoutMs,
        required expected,
        required recordSamples,
        required maxPaths,
      }) =>
          _bridge.probePaths(
        profileId,
        url: url,
        timeoutMs: timeoutMs,
        expected: expected,
        recordSamples: recordSamples,
        maxPaths: maxPaths,
      ),
      loadRuntimeConfig: (profileId, {bool preview = false}) =>
          _bridge.runtimeConfig(profileId, preview: preview),
    );
    _pathProbeAction = PathProbeActionCoordinator(
      pathProbe: pathProbe,
      runOperation: (action) async {
        _pathProbeInProgress = true;
        try {
          await runOperation(action);
        } finally {
          _commit(() => _pathProbeInProgress = false);
        }
      },
    );
    _startupSelfTestAction = StartupSelfTestActionCoordinator(
      pathProbe: pathProbe,
    );
  }

  Future<NotificationPermissionView> _requestStartNotificationPermission() {
    // Local cancellation withdraws the Start intent. Android still owns the
    // prompt, so a retry joins its result instead of opening a second prompt.
    return _startNotificationPermissionRequest ??=
        Future<NotificationPermissionView>.sync(
      _bridge.ensureNotificationPermission,
    ).whenComplete(() {
      _startNotificationPermissionRequest = null;
    });
  }

  Future<TunnelNotificationPermissionUpdate?> _runStartNotificationPreflight({
    required UiOperationState current,
  }) async {
    final cancellation = Completer<TunnelNotificationPermissionUpdate?>();
    _commit(() => _tunnelStartNotificationPreflight = cancellation);
    if (cancellation.isCompleted) {
      return null;
    }
    try {
      return await Future.any([
        cancellation.future,
        _tunnelCommand.requestNotificationPermission(current: current),
      ]);
    } finally {
      if (identical(_tunnelStartNotificationPreflight, cancellation)) {
        _commit(() => _tunnelStartNotificationPreflight = null);
      }
    }
  }

  bool get _canCancelLocalTunnelStart {
    final lifecycle = _tunnelStatus.lifecycle;
    return _tunnelStartNotificationPreflight != null &&
        _tunnelStartOperationId != null &&
        !_tunnelStopInProgress &&
        _tunnelStatus.preparingStart == null &&
        lifecycle.session is! CorruptTunnelSessionIdentityView &&
        !tunnelStartMutationBlockedByAuthority(
          state: lifecycle.state,
          session: lifecycle.session,
        );
  }

  void _cancelLocalTunnelStart() {
    _commit(() {
      ++_tunnelCommandGeneration;
      _releaseTunnelStartOperation();
      if (_activeOperations.isEmpty) {
        _replaceOperationPreservingRuntimeApplyOwner(_operation.complete());
      }
    });
  }

  String? _capturedStartRoutingPolicySha256(String profileId) {
    final profile = _workspace.profile;
    final config = _workspace.runtimeConfig;
    final policy = config?.routingPolicy;
    if (profile == null ||
        profile.id != profileId ||
        config?.profileId != profileId ||
        policy == null ||
        !policy.authoritative ||
        policy.profileId != profileId ||
        policy.resolvedProfileContentSha256 != profile.contentSha256) {
      return null;
    }
    return policy.policySha256;
  }

  Future<void> startTunnel({
    required Future<bool> Function() confirmRecovery,
    int tabIndexAfterStart = 0,
  }) async {
    final lifecycle = _tunnelStatus.lifecycle;
    // Ordinary repeated taps share the in-flight Start. A corrupt session still
    // allows a newer explicit recovery choice to invalidate an older consent.
    if (_tunnelStopInProgress ||
        _profileSwitchInProgress ||
        _tunnelStatus.preparingStart != null ||
        (_tunnelStartOperationId != null &&
            lifecycle.session is! CorruptTunnelSessionIdentityView) ||
        !_guardTunnelAuthorityMutation() ||
        tunnelStartMutationBlockedByAuthority(
          state: lifecycle.state,
          session: lifecycle.session,
        )) {
      return;
    }
    final commandGeneration = ++_tunnelCommandGeneration;
    final profileActionGeneration = _profileActionGeneration;
    final smartRouting = _smartRouting;
    final profile = _workspace.profile;
    if (profile == null) {
      return;
    }
    unawaited(const NetPilotHaptics().lightImpact());
    // The original Start intent owns this policy before recovery or permission
    // waits. Later workspace refreshes cannot replace its expectation.
    final expectedRoutingPolicySha256 =
        _capturedStartRoutingPolicySha256(profile.id);
    final startAction = TunnelStartActionCoordinator(
      prepareTunnelStart: () => _recoverTunnelSessionIfRequired(
        confirmRecovery,
        isCurrent: () =>
            isActive && commandGeneration == _tunnelCommandGeneration,
      ),
      requestNotificationPermission: _runStartNotificationPreflight,
      startSavedProfile: ({
        required profile,
        required smartRouting,
        required tabIndexAfterStart,
      }) =>
          _tunnelCommand.startSavedProfile(
        profile: profile,
        smartRouting: smartRouting,
        tabIndexAfterStart: tabIndexAfterStart,
        expectedRoutingPolicySha256: expectedRoutingPolicySha256,
      ),
    );
    await runOperation(() async {
      await startAction.start(
        profile: profile,
        smartRouting: smartRouting,
        tabIndexAfterStart: tabIndexAfterStart,
        isActive: () =>
            isActive && commandGeneration == _tunnelCommandGeneration,
        canSubmitStart: () {
          final currentLifecycle = _tunnelStatus.lifecycle;
          return isActive &&
              commandGeneration == _tunnelCommandGeneration &&
              profileActionGeneration == _profileActionGeneration &&
              smartRouting == _smartRouting &&
              _statusRefresh.hasAuthority &&
              _tunnelStatus.preparingStart == null &&
              !tunnelStartMutationBlockedByAuthority(
                state: currentLifecycle.state,
                session: currentLifecycle.session,
              );
        },
        currentOperation: () => _operation,
        currentTabIndex: () => _tabIndex,
        currentWorkspace: () => _workspace,
        applyPermission: (update) {
          if (commandGeneration != _tunnelCommandGeneration) {
            return;
          }
          _notificationPermissionSync.applyExplicitResult(
            permission: update.permission,
            applyPermission: (permission) {
              _commit(() {
                _notificationPermission = permission;
                _operation = update.operation;
              });
            },
          );
        },
        applyStarted: (update) {
          if (commandGeneration != _tunnelCommandGeneration) {
            return;
          }
          _commit(() {
            _applyTunnelActionState(update);
          });
          _applyTunnelActionEffect(update);
        },
        scheduleNoticeDismiss: _scheduleNoticeDismiss,
      );
    },
        busyPhase: tunnelStartBusyPhase,
        shouldReportError: () => commandGeneration == _tunnelCommandGeneration);
  }

  Future<bool> _recoverTunnelSessionIfRequired(
    Future<bool> Function() confirmRecovery, {
    required bool Function() isCurrent,
  }) async {
    final recoveryRequired =
        _tunnelStatus.lifecycle.session is CorruptTunnelSessionIdentityView;
    final recovered = await _tunnelSessionRecovery.recoverIfRequired(
      current: _tunnelStatus,
      currentStatus: () => _tunnelStatus,
      confirm: confirmRecovery,
      recover: (expectedCorruptSnapshot) => _bridge.recoverTunnelSession(
        expectedCorruptSnapshot: expectedCorruptSnapshot,
      ),
      loadStatus: _bridge.tunnelStatus,
      isActive: isCurrent,
      applyStatus: (status) => _commit(() {
        _applyTunnelActionState(tunnelStatusRefreshUpdate(status));
      }),
    );
    if (recoveryRequired && recovered && isCurrent()) {
      final lifecycle = _tunnelStatus.lifecycle;
      if (lifecycle.state != TunnelLifecycleStateView.stopped ||
          lifecycle.session is! AbsentTunnelSessionIdentityView) {
        throw StateError(
          'authoritative tunnel recovery did not settle in stopped state',
        );
      }
    }
    return recovered;
  }

  Future<void> resolveTunnelFailure({
    required Future<bool> Function() confirmRecovery,
    Future<bool> Function()? confirmStopRecovery,
  }) async {
    if (!isActive ||
        _tunnelStopInProgress ||
        _tunnelFailureResolutionInProgress ||
        _tunnelStatus.lifecycle.state != TunnelLifecycleStateView.failed) {
      return;
    }
    final corrupt =
        _tunnelStatus.lifecycle.session is CorruptTunnelSessionIdentityView;
    _commit(() => _tunnelFailureResolutionInProgress = true);
    try {
      final statusOwner = _tunnelStatus;
      final session = statusOwner.lifecycle.session;
      if (session is ActiveTunnelSessionIdentityView) {
        if (confirmStopRecovery == null || !_guardTunnelAuthorityMutation()) {
          return;
        }
        final commandGeneration = ++_tunnelCommandGeneration;
        final profileActionGeneration = _profileActionGeneration;
        final profileOwner = _workspace.profile;
        final catalogSourceOwner = _workspace.catalogStateVersion;
        final runtimeSourceOwner = _workspace.runtimeConfig?.stateVersion;
        final confirmed = await confirmStopRecovery();
        final currentLifecycle = _tunnelStatus.lifecycle;
        // Read-only refreshes may rebuild equal objects. Consent follows the
        // failed session and source values, never their presentation identity.
        if (!confirmed ||
            !isActive ||
            _tunnelStopInProgress ||
            commandGeneration != _tunnelCommandGeneration ||
            profileActionGeneration != _profileActionGeneration ||
            _workspace.profile?.id != profileOwner?.id ||
            _workspace.profile?.contentSha256 != profileOwner?.contentSha256 ||
            _workspace.catalogStateVersion != catalogSourceOwner ||
            _workspace.runtimeConfig?.stateVersion != runtimeSourceOwner ||
            !_statusRefresh.hasAuthority ||
            currentLifecycle.state != TunnelLifecycleStateView.failed ||
            currentLifecycle.session is! ActiveTunnelSessionIdentityView ||
            currentLifecycle.sessionCursor != session.cursor ||
            currentLifecycle.profileId != statusOwner.lifecycle.profileId ||
            currentLifecycle.hostStateVersion !=
                statusOwner.lifecycle.hostStateVersion ||
            _tunnelStatus.runtime.transition.phase !=
                statusOwner.runtime.transition.phase) {
          return;
        }
        await stopTunnel(expectedSessionCursor: session.cursor);
        return;
      }
      if (!corrupt) {
        // Failed + absent has no exact Host mutation that can safely "clear"
        // it. Re-read authority and leave the failed state visible unless the
        // Host itself reports a settled successor.
        await syncTunnelStatus(ensureFreshAfterActive: true);
        return;
      }
      final commandGeneration = ++_tunnelCommandGeneration;
      await runOperation(
        () async {
          await _recoverTunnelSessionIfRequired(
            confirmRecovery,
            isCurrent: () =>
                isActive && commandGeneration == _tunnelCommandGeneration,
          );
        },
        busyPhase: 'recover_tunnel_session',
      );
    } finally {
      _commit(() => _tunnelFailureResolutionInProgress = false);
    }
  }

  Future<void> runTunnelSecondaryAction({
    required Future<bool> Function() confirmRecovery,
    Future<bool> Function()? confirmStopRecovery,
  }) {
    if (_canCancelLocalTunnelStart) {
      _cancelLocalTunnelStart();
      return Future<void>.value();
    }
    if (_tunnelStatus.lifecycle.state == TunnelLifecycleStateView.failed) {
      return resolveTunnelFailure(
        confirmRecovery: confirmRecovery,
        confirmStopRecovery: confirmStopRecovery,
      );
    }
    return stopTunnel();
  }

  Future<void> probePaths() {
    // The queue reads the live editor when this action gets its turn. Cancel
    // if the user has moved on instead of testing a different destination.
    final submittedUrl = probeUrlController.text;
    final profileId = _workspace.profile?.id;
    return _pathProbeAction.runManual(
      currentProfile: () => _workspace.profile,
      currentRuntimeConfig: () => _workspace.runtimeConfig,
      probeUrl: () => probeUrlController.text,
      isActive: () =>
          isActive &&
          _workspace.profile?.id == profileId &&
          probeUrlController.text == submittedUrl,
      applyRunKey: _resetProbeRun,
      applyWorkspace: (workspace) => _commit(() => _workspace = workspace),
    );
  }

  Future<void> probeQuickPaths() {
    return _pathProbeAction.runManual(
      currentProfile: () => _workspace.profile,
      currentRuntimeConfig: () => _workspace.runtimeConfig,
      probeUrl: () => defaultPathProbeUrl,
      isActive: () => isActive,
      applyRunKey: _resetProbeRun,
      applyWorkspace: (workspace) => _commit(() => _workspace = workspace),
    );
  }

  void _resetProbeRun(String key) =>
      _assignStartupSelfTestState(startupSelfTestResetUpdate(key: key));

  Future<void> stopTunnel({
    TunnelSessionCursorView? expectedSessionCursor,
  }) async {
    _interruptedSwitchStop = null;
    if (_profileSwitchInProgress) {
      _profileSwitchStoppedByUser = true;
      ++_profileSwitchEpoch;
    }
    final lifecycle = _tunnelStatus.lifecycle;
    final preparing = _tunnelStatus.preparingStart;
    if (_tunnelStopInProgress ||
        (lifecycle.state == TunnelLifecycleStateView.stopped &&
            preparing == null) ||
        lifecycle.state == TunnelLifecycleStateView.stopping ||
        lifecycle.session is! ActiveTunnelSessionIdentityView ||
        (expectedSessionCursor != null &&
            (lifecycle.state != TunnelLifecycleStateView.failed ||
                lifecycle.sessionCursor != expectedSessionCursor ||
                !_statusRefresh.hasAuthority))) {
      return;
    }
    final commandGeneration = ++_tunnelCommandGeneration;
    if (expectedSessionCursor == null && preparing == null) {
      unawaited(const NetPilotHaptics().lightImpact());
    }
    // Stop supersedes the presentation lifetime of Start. The durable Start
    // command may still be reconciling in the bridge, but it must not keep the
    // UI busy or prevent this fenced Stop from being submitted.
    _releaseTunnelStartOperation();
    await runOperation(() async {
      final update = preparing != null
          ? tunnelStopActionUpdate(await _submitTunnelStop(
              TunnelStopReasonView.user,
              preparingStart: preparing,
            ))
          : expectedSessionCursor == null
              ? await _tunnelCommand.stop()
              : tunnelStopActionUpdate(await _submitTunnelStop(
                  TunnelStopReasonView.user,
                  expectedSessionCursor: expectedSessionCursor,
                ));
      if (!isActive || commandGeneration != _tunnelCommandGeneration) {
        return;
      }
      _commit(() => _applyTunnelActionState(update));
      _applyTunnelActionEffect(update);
    }, busyPhase: 'stop_tunnel');
  }

  Future<TunnelStatusView> _submitTunnelStop(
    TunnelStopReasonView reason, {
    TunnelSessionCursorView? expectedSessionCursor,
    TunnelPreparingStartView? preparingStart,
  }) {
    final pending = _tunnelStopRequest;
    if (pending != null) {
      if (expectedSessionCursor != null &&
          expectedSessionCursor != _tunnelStopExpectedSessionCursor) {
        return Future<TunnelStatusView>.error(StateError(
          'a different StopTunnel target already owns lifecycle recovery',
        ));
      }
      return pending;
    }
    _tunnelStopExpectedSessionCursor = expectedSessionCursor;
    _commit(() => _tunnelStopInProgress = true);
    late final Future<TunnelStatusView> tracked;
    tracked = Future<TunnelStatusView>.sync(
      () => preparingStart != null
          ? _bridge.cancelPreparingTunnelStart(preparingStart)
          : _bridge.stopTunnel(
              reason: reason,
              expectedSessionCursor: expectedSessionCursor,
            ),
    ).whenComplete(() {
      if (!identical(_tunnelStopRequest, tracked)) {
        return;
      }
      _tunnelStopRequest = null;
      _tunnelStopExpectedSessionCursor = null;
      _commit(() => _tunnelStopInProgress = false);
    });
    _tunnelStopRequest = tracked;
    return tracked;
  }

  Future<void> syncTunnelStatus({
    bool ensureFreshAfterActive = false,
  }) {
    Object? runtimeApplyReadOwner;
    return _statusRefresh.sync(
      fetchStatus: () {
        runtimeApplyReadOwner = _runtimeApplyTracker.commitOwner;
        return _bridge.tunnelStatus();
      },
      isActive: () => isActive,
      currentStatus: () => _tunnelStatus,
      currentOperation: () => _operation,
      applyOperation: (operation) => _commit(
        () => _replaceOperationPreservingRuntimeApplyOwner(operation),
      ),
      ensureFreshAfterActive: ensureFreshAfterActive,
      applyAuthoritySyncStarted: () => _commit(() {
        _operation = _operation.begin(
          busyPhase: tunnelAuthoritySyncBusyPhase,
        );
      }),
      applyAuthorityFailure: (error, {required willRetry}) {
        _commit(() {
          _tunnelAuthorityErrorDetail = error.toString();
          var operation = _operation;
          if (!operation.busy ||
              operation.busyPhase != tunnelAuthoritySyncBusyPhase) {
            operation = operation.begin(
              busyPhase: tunnelAuthoritySyncBusyPhase,
            );
          }
          operation = operation.showBridgeError(error);
          if (!willRetry) {
            operation = operation.complete();
          }
          _operation = operation;
        });
      },
      applyStatusUpdate: (update) {
        _commit(() {
          _applyTunnelActionState(
            update,
            runtimeApplyReadOwner: runtimeApplyReadOwner,
          );
          var operation = _operation;
          if (operation.busy &&
              operation.busyPhase == tunnelAuthoritySyncBusyPhase) {
            operation = operation.complete();
          }
          final authorityError = operation.error;
          if (_tunnelAuthorityErrorDetail.isNotEmpty &&
              authorityError?.kind == UiMessageKind.bridgeError &&
              authorityError?.detail == _tunnelAuthorityErrorDetail) {
            operation = operation.clearMessages();
          }
          _tunnelAuthorityErrorDetail = '';
          final stopped = _interruptedSwitchStop?.lifecycle;
          if (stopped != null && _lifecycleState == 'resumed') {
            _interruptedSwitchStop = null;
            final actual = update.status.lifecycle;
            if (operation.error == null &&
                !operation.busy &&
                update.status.preparingStart == null &&
                actual.state == TunnelLifecycleStateView.stopped &&
                stopped.hostStateVersion != null &&
                actual.hostStateVersion == stopped.hostStateVersion &&
                actual.sessionCursor == stopped.sessionCursor) {
              operation = operation.showError(
                  const UiMessage(UiMessageKind.profileSwitchDisconnected));
            }
          }
          _operation = operation;
        }, presentation: _settledHomePresentation);
        _applyTunnelActionEffect(update);
      },
    );
  }

  bool _guardTunnelAuthorityMutation() {
    if (_recoveringStartup &&
        _tunnelStatus.lifecycle.state != TunnelLifecycleStateView.running) {
      return false;
    }
    if (_statusRefresh.hasAuthority) {
      return true;
    }
    unawaited(syncTunnelStatus());
    return false;
  }

  // A settled Home page uses authority, readiness and monitor health. Its
  // traffic workspace owns live observations and byte totals. Full controller
  // listeners still receive each Host read, including raw diagnostic counters.
  Object? _settledHomePresentation() {
    final status = _tunnelStatus;
    final lifecycle = status.lifecycle;
    final runtime = status.runtime;
    if (_route != HomeRoute.home ||
        !_statusRefresh.hasAuthority ||
        lifecycle.state != TunnelLifecycleStateView.running ||
        runtime.transition.phase != TunnelTransitionPhaseView.idle ||
        status.preparingStart != null) {
      return null;
    }
    final monitor = runtime.monitor;
    final source = monitor?.routeAuthoritySource;
    final plan = monitor?.adaptiveRoutePlan;
    final scoped = monitor?.scopedEnhancement;
    return (
      lifecycle.session,
      lifecycle.hostStateVersion,
      lifecycle.profileId,
      lifecycle.artifactApply,
      lifecycle.failure,
      runtime.hostRuntimeActive,
      runtime.ingressActive,
      runtime.controlEndpointActive,
      runtime.nativeOwnerConfirmed,
      runtime.controlEndpoint?.host,
      runtime.controlEndpoint?.port,
      runtime.activeSince,
      (
        monitor?.connectionState,
        monitor?.lastError,
        monitor?.reportFailures,
        monitor?.pendingEventBatches,
        monitor?.droppedEventBatches,
        monitor?.adaptiveRoutePlanRefreshState,
      ),
      (source?.ownerEpoch, source?.artifactSha256, source?.profileId),
      (
        plan?.installed,
        plan?.profileId,
        plan?.profileContentSha256,
        plan?.canonicalPolicySha256,
        plan?.networkContextId,
        plan?.generation,
        plan?.validUntilUnixMs,
        plan?.catalogIdentitySha256,
      ),
      (
        scoped?.installed,
        scoped?.current,
        scoped?.scopeCount,
        scoped?.ownerEpoch,
        scoped?.artifactSha256,
        scoped?.validUntilUnixMs,
        scoped?.udpEnabled,
        scoped?.udpSniffBlocked,
      ),
      _workspace,
      _operation,
      _runtimeApplyPresentation.state,
      _startupSelfTestInProgress,
      _startupSelfTestKey,
      _startupSelfTestOwner,
      _startupSelfTestOutcome,
      _startupSelfTestError,
      _startupSelfTestAttemptCount,
    );
  }

  /// Refreshes OP218 independently from the lifecycle authority in OP214.
  /// The latest failed read publishes unavailable instead of retaining a stale
  /// point-in-time payload; older reads cannot overwrite that decision.
  Future<void> syncHostDiagnostics() {
    return _hostDiagnosticsSync.sync(
      loadDiagnostics: _bridge.hostDiagnostics,
      isActive: () => isActive,
      applySnapshot: (diagnostics) =>
          _commit(() => _hostDiagnostics = diagnostics),
    );
  }

  Future<void> syncNotificationPermission({
    bool ensureFreshAfterActive = false,
  }) {
    return _notificationPermissionSync.sync(
      loadStatus: _bridge.notificationPermissionStatus,
      isActive: () => isActive,
      ensureFreshAfterActive: ensureFreshAfterActive,
      applyPermission: (permission) =>
          _commit(() => _notificationPermission = permission),
    );
  }

  Future<void> _pollTunnelStatus() {
    Object? runtimeApplyReadOwner;
    return _statusRefresh.poll(
      lifecycleState: _lifecycleState,
      fetchStatus: () {
        runtimeApplyReadOwner = _runtimeApplyTracker.commitOwner;
        return _bridge.tunnelStatus();
      },
      isActive: () => isActive && _lifecycleState == 'resumed',
      currentStatus: () => _tunnelStatus,
      currentOperation: () => _operation,
      onReadFailure: (error) =>
          _logTunnelPhaseFailure('host_authority_poll', error),
      applyStatusUpdate: (update) {
        final applyLifecycleEffect = _statusPolling.isPollingFor(
          TunnelStatusPollReason.tunnelLifecycle,
        );
        _commit(() => _applyTunnelActionState(
              update,
              runtimeApplyReadOwner: runtimeApplyReadOwner,
            ));
        if (applyLifecycleEffect) {
          _applyTunnelActionEffect(update);
        }
      },
      applyOperation: (operation) {
        // Read-warning publication preserves the lifecycle operation lease.
        // Only a genuine command/lifecycle settlement can release Start.
        _commit(() => _replaceOperationPreservingRuntimeApplyOwner(operation));
      },
      stopPolling: () => _stopStatusPolling(
        reason: TunnelStatusPollReason.tunnelLifecycle,
      ),
    );
  }

  Future<void> _handleStartTimeout(TunnelStartupTimeoutKind kind) {
    final commandGeneration = ++_tunnelCommandGeneration;
    final timeoutMessage = switch (kind) {
      TunnelStartupTimeoutKind.startRequestDelivery =>
        const UiMessage(UiMessageKind.startTimeout),
      TunnelStartupTimeoutKind.startupSettlement =>
        const UiMessage(UiMessageKind.startupSettlementTimeout),
    };
    return _startTimeout.handle(
      isActive: () => isActive && commandGeneration == _tunnelCommandGeneration,
      stopPolling: () => _stopStatusPolling(
        reason: TunnelStatusPollReason.tunnelLifecycle,
      ),
      stopTunnel: () => _submitTunnelStop(TunnelStopReasonView.startTimeout),
      loadStatus: _bridge.tunnelStatus,
      currentStatus: () => _tunnelStatus,
      resumePolling: () => _applyTunnelActionEffect(
        tunnelStatusRefreshUpdate(_tunnelStatus),
      ),
      currentOperation: () => _operation,
      applyOperation: (operation) => _commit(() => _operation = operation),
      applyStatusUpdate: (update) {
        _commit(() => _applyTunnelActionState(update));
        _applyTunnelActionEffect(update);
      },
      timeoutMessage: timeoutMessage,
    );
  }

  void _startStatusPolling({
    TunnelStatusPollReason reason = TunnelStatusPollReason.tunnelLifecycle,
    Set<TunnelStartupTimeoutKind> startupTimeoutKinds = const {},
    String startupAttemptKey = '',
  }) {
    if (!isActive) {
      return;
    }
    _statusPolling.start(
      reason: reason,
      startupTimeoutKinds: startupTimeoutKinds,
      startupAttemptKey: startupAttemptKey,
      snapshot: () => TunnelStatusPollingSnapshot(
        lifecycleState: _lifecycleState,
        tunnelState: _tunnelStatus.lifecycle.state,
        transitionPhase: _tunnelStatus.runtime.transition.phase,
      ),
      onPoll: () => unawaited(_pollTunnelStatus()),
      onStartupTimeout: (kind) {
        if (isActive) {
          unawaited(_handleStartTimeout(kind));
        }
      },
    );
  }

  void _stopStatusPolling({TunnelStatusPollReason? reason}) =>
      _statusPolling.stop(reason: reason);

  void _applyTunnelActionEffect(TunnelActionStateUpdate update) {
    if (!isActive) {
      return;
    }
    final effect = update.effect;
    if (effect.shouldPoll) {
      _startStatusPolling(
        reason: TunnelStatusPollReason.tunnelLifecycle,
        startupTimeoutKinds: effect.startupTimeoutKinds,
        startupAttemptKey: effect.startupAttemptKey,
      );
      return;
    }
    _stopStatusPolling(reason: TunnelStatusPollReason.tunnelLifecycle);
    _maybeRunStartupSelfTest(update.status);
  }

  bool get supportsPathProbes => _bridge.supportsPathProbes;

  bool? get startupChecksEnabled => _startupChecksEnabled;
  bool get savingStartupChecks => _savingStartupChecks;

  void _acceptStartupChecks(bool enabled, int generation) {
    _startupChecksEnabled = enabled;
    _startupChecksGeneration = generation;
    if (!enabled) {
      _startupCheckRevision++;
      _assignStartupSelfTestState(startupSelfTestResetUpdate());
    }
  }

  /// Null only re-reads the actual preference after an uncertain write.
  /// The UI never retries a write on its own or changes tunnel permissions.
  Future<void> updateStartupChecks(bool? enabled) async {
    if (!isActive ||
        !supportsPathProbes ||
        _savingStartupChecks ||
        enabled != null && enabled == _startupChecksEnabled) {
      return;
    }
    _commit(() {
      _savingStartupChecks = true;
      if (enabled == false) {
        _startupCheckRevision++;
        _assignStartupSelfTestState(startupSelfTestResetUpdate());
      }
    });
    try {
      final result = enabled == null
          ? await _bridge.loadUiPreferences()
          : await _bridge.setStartupSelfTestEnabled(enabled);
      if (result.generation < _startupChecksGeneration ||
          enabled != null && result.startupSelfTestDisabled == enabled) {
        throw StateError('Startup check setting was not confirmed');
      }
      if (!isActive) return;
      _acceptStartupChecks(!result.startupSelfTestDisabled, result.generation);
      // Turning the switch back on is consent for the next connection.
      _skipStartupCheckOwner = startupSelfTestOwnerForStatus(
        profileId: _workspace.profile?.id ?? '',
        status: _tunnelStatus,
      );
    } catch (_) {
      if (isActive) _startupChecksEnabled = null;
    } finally {
      _commit(() => _savingStartupChecks = false);
    }
  }

  void _maybeRunStartupSelfTest(TunnelStatusView status) {
    if (!supportsPathProbes ||
        _startupChecksEnabled != true ||
        _savingStartupChecks) {
      return;
    }
    final skipped = _skipStartupCheckOwner;
    if (skipped != null &&
        startupSelfTestOwnerMatchesStatus(owner: skipped, status: status)) {
      return;
    }
    _startupSelfTestAction.maybeStart(
      status: status,
      currentProfile: () => _workspace.profile,
      currentState: () => _startupSelfTestSnapshot,
      applyState: _applyStartupSelfTestState,
      runSelfTest: (profile, key, owner) => unawaited(
        _runStartupSelfTest(profile, key, owner).whenComplete(() {
          if (isActive) {
            _maybeRunStartupSelfTest(_tunnelStatus);
          }
        }),
      ),
    );
  }

  Future<void> _runStartupSelfTest(
    ProfileView profile,
    String key,
    StartupSelfTestOwnerV1 owner,
  ) {
    final revision = _startupCheckRevision;
    bool current() =>
        isActive &&
        _startupChecksEnabled == true &&
        _startupCheckRevision == revision;
    return _startupSelfTestAction.run(
      profile: profile,
      key: key,
      owner: owner,
      currentRuntimeConfig: () => _workspace.runtimeConfig,
      probeUrl: () => defaultPathProbeUrl,
      maxPaths: _startupSelfTestPathLimit,
      isActive: current,
      currentState: () => _startupSelfTestSnapshot,
      applyWorkspace: (workspace) => _commit(() => _workspace = workspace),
      applyState: (update, {required notify}) {
        if (current()) _applyStartupSelfTestState(update, notify: notify);
      },
    );
  }

  void _applyStartupSelfTestState(
    StartupSelfTestStateUpdate update, {
    required bool notify,
  }) {
    if (!isActive) {
      return;
    }
    void apply() => _assignStartupSelfTestState(update);

    if (notify) {
      _commit(apply);
    } else {
      apply();
    }
  }

  void _assignStartupSelfTestState(StartupSelfTestStateUpdate update) {
    _startupSelfTestInProgress = update.inProgress;
    _startupSelfTestKey = update.key;
    _startupSelfTestOwner = update.owner;
    _startupSelfTestOutcome = update.outcome;
    _startupSelfTestError = update.error;
    _startupSelfTestAttemptCount = update.attemptCount;
  }

  void _applyTunnelActionState(
    TunnelActionStateUpdate update, {
    Object? runtimeApplyReadOwner,
  }) {
    final lifecycle = update.status.lifecycle;
    if (_operation.busy &&
        _operation.busyPhase == tunnelStartBusyPhase &&
        (isPendingTunnelState(lifecycle.state) ||
            update.status.preparingStart != null) &&
        lifecycle.session is ActiveTunnelSessionIdentityView) {
      // A status carrying an exact active cursor proves that Start is durably
      // pending. Polling owns the remaining lifecycle; the request Future no
      // longer owns presentation busy.
      _releaseTunnelStartOperation();
      if (_activeOperations.isEmpty) {
        _operation = _operation.complete();
      }
    }
    final clearPathProbe = update.clearPathProbeResult ||
        tunnelStatusInvalidatesPathProbeResult(
          next: update.status,
          result: _workspace.pathProbeResult,
        );
    final previousStallOwner = _liveStallOwner;
    final previousProducer =
        _tunnelStatus.runtime.monitor?.routeAuthoritySource?.ownerEpoch;
    _tunnelStatus = update.status;
    _tunnelSampleAge
      ..reset()
      ..start();
    if (_liveStallOwner != previousStallOwner ||
        update.status.runtime.monitor?.routeAuthoritySource?.ownerEpoch !=
            previousProducer) {
      stallHints.hide();
    }
    _observeRuntimeApply(
      update.status,
      readCommitOwner: runtimeApplyReadOwner,
    );
    if (clearPathProbe) {
      _workspace = _workspace.clearPathProbe();
    }
    final startupOwner = _startupSelfTestOwner;
    if (update.clearStartupSelfTestKey ||
        (startupOwner != null &&
            !startupSelfTestOwnerMatchesStatus(
              owner: startupOwner,
              status: update.status,
            ))) {
      _assignStartupSelfTestState(startupSelfTestResetUpdate());
    }
    final nextTabIndex = update.nextTabIndex;
    if (nextTabIndex != null) {
      _tabIndex = nextTabIndex;
    }
  }

  void _recordRuntimeCommit(
    RuntimeMutationCommit commit, {
    required bool ownsOperation,
  }) {
    if (!isActive) {
      return;
    }
    _commit(() {
      _releaseRuntimeApplyOperationOwner();
      _runtimeApplyTracker.committed(commit.stateVersion);
      _runtimeApplyPresentation = runtimeApplyPresentation(
        outcome: _tunnelStatus.lifecycle.artifactApply,
        committedVersion: _runtimeApplyTracker.committedVersion,
      );
      if (ownsOperation) {
        _claimRuntimeApplyOperation(
          _operation.showNotice(
            const UiMessage(UiMessageKind.runtimeApplyCommitted),
          ),
        );
      }
      _startStatusPolling(
        reason: TunnelStatusPollReason.runtimeApply,
      );
    });
  }

  void _observeRuntimeApply(
    TunnelStatusView status, {
    Object? readCommitOwner,
  }) {
    final previous = _runtimeApplyPresentation;
    final next = _runtimeApplyTracker.observe(
      status.lifecycle.artifactApply,
      status: status,
      readCommitOwner: readCommitOwner,
    );
    _runtimeApplyPresentation = next;
    if (next.shouldPoll) {
      _startStatusPolling(
        reason: TunnelStatusPollReason.runtimeApply,
      );
    } else {
      _stopStatusPolling(reason: TunnelStatusPollReason.runtimeApply);
    }
    if (next.state == previous.state &&
        next.targetCoreStateVersion == previous.targetCoreStateVersion &&
        next.appliedCoreStateVersion == previous.appliedCoreStateVersion &&
        next.error == previous.error) {
      return;
    }
    switch (next.state) {
      case RuntimeApplyPresentationState.idle:
      case RuntimeApplyPresentationState.committed:
        return;
      case RuntimeApplyPresentationState.pending:
        _replaceRuntimeApplyOwnedOperation(
          _operation.showNotice(
            const UiMessage(UiMessageKind.runtimeApplyPending),
          ),
          retainOwner: true,
        );
        return;
      case RuntimeApplyPresentationState.notRequired:
        if (!_ownsRuntimeApplyOperation) {
          _releaseRuntimeApplyOperationOwner();
          return;
        }
        _replaceRuntimeApplyOwnedOperation(
          _operation.showNotice(
            const UiMessage(UiMessageKind.runtimeApplyNotRequired),
          ),
          retainOwner: false,
        );
        _scheduleNoticeDismiss();
        return;
      case RuntimeApplyPresentationState.applied:
        if (!_ownsRuntimeApplyOperation) {
          _releaseRuntimeApplyOperationOwner();
          return;
        }
        _replaceRuntimeApplyOwnedOperation(
          _operation.showNotice(
            const UiMessage(UiMessageKind.runtimeApplyApplied),
          ),
          retainOwner: false,
        );
        _scheduleNoticeDismiss();
        return;
      case RuntimeApplyPresentationState.failed:
        _replaceRuntimeApplyOwnedOperation(
          _operation.showError(
            UiMessage(UiMessageKind.runtimeApplyFailed, next.error),
          ),
          retainOwner: false,
        );
        return;
    }
  }
}
