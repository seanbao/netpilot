part of 'home_controller.dart';

extension HomeTunnelActions on HomeController {
  void _wireTunnelCoordinators() {
    _tunnelCommand = TunnelCommandCoordinator(
      requestNotificationPermission: _bridge.ensureNotificationPermission,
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
      runOperation: (action) => runOperation(action),
    );
    _startupSelfTestAction = StartupSelfTestActionCoordinator(
      pathProbe: pathProbe,
    );
  }

  Future<void> startTunnel({
    required Future<bool> Function() confirmRecovery,
    int tabIndexAfterStart = 0,
  }) async {
    final lifecycle = _tunnelStatus.lifecycle;
    if (_tunnelStopInProgress ||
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
    final startAction = TunnelStartActionCoordinator(
      prepareTunnelStart: () => _recoverTunnelSessionIfRequired(
        confirmRecovery,
        isCurrent: () =>
            isActive && commandGeneration == _tunnelCommandGeneration,
      ),
      requestNotificationPermission:
          _tunnelCommand.requestNotificationPermission,
      startSavedProfile: _tunnelCommand.startSavedProfile,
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
  }) async {
    if (!isActive ||
        _tunnelFailureResolutionInProgress ||
        _tunnelStatus.lifecycle.state != TunnelLifecycleStateView.failed) {
      return;
    }
    final corrupt =
        _tunnelStatus.lifecycle.session is CorruptTunnelSessionIdentityView;
    _commit(() => _tunnelFailureResolutionInProgress = true);
    try {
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
  }) {
    if (_tunnelStatus.lifecycle.state == TunnelLifecycleStateView.failed) {
      return resolveTunnelFailure(confirmRecovery: confirmRecovery);
    }
    return stopTunnel();
  }

  Future<void> probePaths() {
    return _pathProbeAction.runManual(
      currentProfile: () => _workspace.profile,
      currentRuntimeConfig: () => _workspace.runtimeConfig,
      probeUrl: () => probeUrlController.text,
      isActive: () => isActive,
      applyRunKey: (key) =>
          _assignStartupSelfTestState(startupSelfTestResetUpdate(key: key)),
      applyWorkspace: (workspace) => _commit(() => _workspace = workspace),
    );
  }

  Future<void> stopTunnel() async {
    final lifecycle = _tunnelStatus.lifecycle;
    if (_tunnelStopInProgress ||
        lifecycle.state == TunnelLifecycleStateView.stopped ||
        lifecycle.state == TunnelLifecycleStateView.stopping ||
        lifecycle.session is! ActiveTunnelSessionIdentityView) {
      return;
    }
    final commandGeneration = ++_tunnelCommandGeneration;
    // Stop supersedes the presentation lifetime of Start. The durable Start
    // command may still be reconciling in the bridge, but it must not keep the
    // UI busy or prevent this fenced Stop from being submitted.
    _releaseTunnelStartOperation();
    await runOperation(() async {
      final update = await _tunnelCommand.stop();
      if (!isActive || commandGeneration != _tunnelCommandGeneration) {
        return;
      }
      _commit(() => _applyTunnelActionState(update));
      _applyTunnelActionEffect(update);
    }, busyPhase: 'stop_tunnel');
  }

  Future<TunnelStatusView> _submitTunnelStop(TunnelStopReasonView reason) {
    final pending = _tunnelStopRequest;
    if (pending != null) {
      return pending;
    }
    _commit(() => _tunnelStopInProgress = true);
    late final Future<TunnelStatusView> tracked;
    tracked = Future<TunnelStatusView>.sync(
      () => _bridge.stopTunnel(reason: reason),
    ).whenComplete(() {
      if (!identical(_tunnelStopRequest, tracked)) {
        return;
      }
      _tunnelStopRequest = null;
      _commit(() => _tunnelStopInProgress = false);
    });
    _tunnelStopRequest = tracked;
    return tracked;
  }

  Future<void> syncTunnelStatus({
    bool ensureFreshAfterActive = false,
  }) {
    return _statusRefresh.sync(
      fetchStatus: _bridge.tunnelStatus,
      isActive: () => isActive,
      currentStatus: () => _tunnelStatus,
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
          _applyTunnelActionState(update);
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
          _operation = operation;
        });
        _applyTunnelActionEffect(update);
      },
    );
  }

  bool _guardTunnelAuthorityMutation() {
    if (_statusRefresh.hasAuthority) {
      return true;
    }
    unawaited(syncTunnelStatus());
    return false;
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
    return _statusRefresh.poll(
      lifecycleState: _lifecycleState,
      fetchStatus: _bridge.tunnelStatus,
      isActive: () => isActive && _lifecycleState == 'resumed',
      currentStatus: () => _tunnelStatus,
      currentOperation: () => _operation,
      applyStatusUpdate: (update) {
        final applyLifecycleEffect = _statusPolling.isPollingFor(
          TunnelStatusPollReason.tunnelLifecycle,
        );
        _commit(() => _applyTunnelActionState(update));
        if (applyLifecycleEffect) {
          _applyTunnelActionEffect(update);
        }
      },
      applyOperation: (operation) {
        if (_operation.busy &&
            _operation.busyPhase == tunnelStartBusyPhase &&
            !operation.busy) {
          _releaseTunnelStartOperation();
        }
        _commit(() => _operation = operation);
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

  void _maybeRunStartupSelfTest(TunnelStatusView status) {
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
    return _startupSelfTestAction.run(
      profile: profile,
      key: key,
      owner: owner,
      currentRuntimeConfig: () => _workspace.runtimeConfig,
      probeUrl: () => probeUrlController.text,
      maxPaths: _startupSelfTestPathLimit,
      isActive: () => isActive,
      currentState: () => _startupSelfTestSnapshot,
      applyWorkspace: (workspace) => _commit(() => _workspace = workspace),
      applyState: _applyStartupSelfTestState,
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
    TunnelActionStateUpdate update,
  ) {
    final lifecycle = update.status.lifecycle;
    if (_operation.busy &&
        _operation.busyPhase == tunnelStartBusyPhase &&
        isPendingTunnelState(lifecycle.state) &&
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
    _tunnelStatus = update.status;
    _observeRuntimeApply(update.status.lifecycle.artifactApply);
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

  void _observeRuntimeApply(TunnelArtifactApplyView outcome) {
    final previous = _runtimeApplyPresentation;
    final next = _runtimeApplyTracker.observe(outcome);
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
