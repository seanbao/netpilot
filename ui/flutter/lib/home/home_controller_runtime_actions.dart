part of 'home_controller.dart';

extension HomeRuntimeActions on HomeController {
  Future<TargetMemoryClearOutcome> resetLearnedRouteMemory(
      ProfileView profile, TargetIdentityView target,
      {required bool Function() isCurrentOwner}) async {
    final operations = targetOperations;
    final cache = operations?.enhancementCacheClient;
    if (!isCurrentOwner()) return TargetMemoryClearOutcome.ownershipChanged;
    if (operations == null || cache == null || !operations.canCreate) {
      return TargetMemoryClearOutcome.failed;
    }
    final authority = state.tunnelStatus.runtime.monitor?.routeAuthoritySource;
    final config = state.workspace.runtimeConfig;
    if (authority == null || config == null) {
      return TargetMemoryClearOutcome.ownershipChanged;
    }
    bool ownerStillCurrent() {
      final latest = state;
      final source = latest.tunnelStatus.runtime.monitor?.routeAuthoritySource;
      return isCurrentOwner() &&
          config.profileId == profile.id &&
          source?.profileId == profile.id &&
          latest.tunnelStatus.lifecycle.state ==
              TunnelLifecycleStateView.running &&
          latest.workspace.profile?.contentSha256 == profile.contentSha256 &&
          latest.workspace.runtimeConfig?.configurationRevision ==
              config.configurationRevision &&
          source?.ownerEpoch == authority.ownerEpoch &&
          source?.artifactSha256 == authority.artifactSha256;
    }

    if (!ownerStillCurrent()) return TargetMemoryClearOutcome.ownershipChanged;
    try {
      final page = await cache.read(profile.id,
          target: target, minimumStateVersion: config.stateVersion);
      final entries = page.facts.entries;
      if (!ownerStillCurrent() ||
          page.facts.profileId != profile.id ||
          (entries.isNotEmpty &&
              !entries.any((entry) =>
                  entry.source.configurationRevision ==
                      config.configurationRevision &&
                  entry.source.publication.ownerEpoch == authority.ownerEpoch &&
                  entry.source.publication.artifactSha256 ==
                      authority.artifactSha256))) {
        return TargetMemoryClearOutcome.ownershipChanged;
      }

      final commit = await operations.changeEnhancementCache(
          pb.ExecuteRequest(
              clearRuntimeEnhancementTargetCache:
                  pb.ClearRuntimeEnhancementTargetCacheRequest(
                      profileId: profile.id,
                      expectedCacheRevision: page.facts.cacheRevision,
                      target: enhancementCacheTarget(target))),
          profileDisplayName: profile.sourceName,
          canSendReviewed: () =>
              ownerStillCurrent() &&
              page.freshAt(DateTime.now().millisecondsSinceEpoch));
      final reviewed = operations.snapshot;
      if (reviewed != null &&
          identical(commit, operations.enhancementCacheCommit) &&
          operations.canDismiss) {
        // A successful one-tap reset acknowledges this exact terminal receipt.
        // Unconfirmed operations retain their existing recovery entry.
        try {
          await operations.dismissReviewed(reviewed);
        } catch (_) {
          // The clear receipt is already confirmed. The saved intent can be reviewed again.
        }
      }
      if (!ownerStillCurrent()) {
        return TargetMemoryClearOutcome.ownershipChanged;
      }
      return commit.result.affectedTargets > 0
          ? TargetMemoryClearOutcome.cleared
          : TargetMemoryClearOutcome.alreadyEmpty;
    } catch (_) {
      return ownerStillCurrent()
          ? TargetMemoryClearOutcome.failed
          : TargetMemoryClearOutcome.ownershipChanged;
    }
  }

  void _wireRuntimeCoordinators() {
    final importedRulesToggle = ImportedRulesToggleCoordinator(
      applyImportedRules: _bridge.applyImportedRules,
      loadTunnelStatus: _bridge.tunnelStatus,
    );
    _importedRulesToggleAction = ImportedRulesToggleActionCoordinator(
      toggle: importedRulesToggle,
    );
    final runtimeMutation = RuntimeMutationCoordinator(
      current: () => _workspace,
      hydrateRuntimeConfig: (profileId) =>
          _bridge.runtimeConfig(profileId, preview: false),
      recovery: _runtimeMutationRecovery,
    );
    _runtimeMutationAction = RuntimeMutationActionCoordinator(
      runOperation: (action) => runOperation(action),
    );
    _runtimeRuleCommand = RuntimeRuleCommandCoordinator(
      currentProfile: () => _workspace.profile,
      runtimeMutation: runtimeMutation,
      upsertRuntimePolicy: (profileId, policy, {resumeHandle}) =>
          _bridge.upsertRuntimePolicy(
        profileId,
        policy,
        routingPolicyOwner: _workspace.runtimeConfig?.routingPolicy,
        resumeHandle: resumeHandle,
      ),
      upsertRuleOverlay: _bridge.upsertRuleOverlay,
      deleteRuleOverlay: _bridge.deleteRuleOverlay,
      clearDecisionCache: _bridge.clearDecisionCache,
      restoreDecisionCache: _bridge.restoreDecisionCache,
      clearRuntimeDiagnostics: _bridge.clearRuntimeDiagnostics,
    );
    final diagnosticExport = DiagnosticExportCoordinator(
      // A manual export does not start a continuous heartbeat monitor. Sparse
      // samples would make time spent idle or in a system picker look like lag.
      sendHeartbeat: (reason) => _uiSession.heartbeatActive
          ? _uiSession.sendHeartbeat(reason: reason)
          : Future<void>.value(),
      loadTunnelStatus: _bridge.tunnelStatus,
      loadHostDiagnostics: _bridge.hostDiagnostics,
      loadUiPreferences: _bridge.loadUiPreferences,
      loadNotificationPermission: _bridge.notificationPermissionStatus,
      loadRuntimeConfig: _bridge.runtimeConfig,
      loadProfileDetail: _bridge.getProfileDetail,
      loadRuntimeObservationSnapshot: _bridge.runtimeObservationSnapshot,
      loadRuntimeMetricSampleSnapshot: _bridge.runtimeMetricSampleSnapshot,
      loadRuntimeChangeSnapshot: _bridge.runtimeChangeSnapshot,
      exportDiagnostics: _bridge.exportDiagnostics,
    );
    _diagnosticExportAction = DiagnosticExportActionCoordinator(
      exportDiagnostics: diagnosticExport.export,
    );
    _runtimeRefreshAction = RuntimeRefreshActionCoordinator(
      refresh: _runtimeRefresh,
      loadRuntimeConfig: (profileId, {required preview}) =>
          _bridge.runtimeConfig(profileId, preview: preview),
      loadRuntimeObservationSnapshot: _bridge.runtimeObservationSnapshot,
      loadRuntimeMetricSampleSnapshot: _bridge.runtimeMetricSampleSnapshot,
      loadRuntimeChangeSnapshot: _bridge.runtimeChangeSnapshot,
      currentEvidenceOwner: () {
        final profile = _workspace.profile;
        if (profile == null) {
          return null;
        }
        return currentRuntimeEvidenceOwner(
          profileId: profile.id,
          tunnelStatus: _tunnelStatus,
        );
      },
    );
  }

  Future<void> setSmartRouting(bool value) {
    if (!_guardTunnelAuthorityMutation()) {
      return Future<void>.value();
    }
    return _importedRulesToggleAction.setSmartRouting(
      requestedValue: value,
      currentValue: () => _smartRouting,
      currentOperation: () => _operation,
      isActive: () => isActive,
      applyUpdate: (update) =>
          _commit(() => _applyImportedRulesToggleUpdate(update)),
      scheduleNoticeDismiss: _scheduleNoticeDismiss,
    );
  }

  SelectorProbeScope? _selectorProbeScope(
      String ownerEpoch, BigInt proxyRevision, String? network) {
    final profile = _workspace.profile;
    final config = _workspace.runtimeConfig;
    if (!isActive ||
        profile == null ||
        config == null ||
        config.profileId != profile.id ||
        network == null ||
        state.tunnelStatusUnconfirmed ||
        _tunnelStopInProgress) {
      return null;
    }
    final owner = currentRuntimeEvidenceOwner(
        profileId: profile.id, tunnelStatus: _tunnelStatus);
    final source = _tunnelStatus.runtime.monitor?.routeAuthoritySource;
    if (owner == null || source != null && source.ownerEpoch != ownerEpoch) {
      return null;
    }
    return (
      owner: owner,
      profileEpoch: _profileSwitchEpoch,
      profileHash: profile.contentSha256,
      configurationRevision: config.configurationRevision,
      controlRevision: config.selectorOverrides.controlRevision,
      ownerEpoch: ownerEpoch,
      proxyRevision: proxyRevision,
      network: network,
      routeNetwork:
          _tunnelStatus.runtime.monitor?.adaptiveRoutePlan?.networkContextId,
      url: probeUrlController.text.trim(),
      expected: config.runtimePolicy.probeExpected,
      timeoutMs: config.runtimePolicy.probeTimeoutMs
    );
  }

  SelectorProbeBatches? recentSelectorProbes(
      String name, LiveSelectorGroupsView? live) {
    if (live == null || !live.tunnelRunning) return null;
    final group = live.groups[name];
    if (group == null) return null;
    final scope = _selectorProbeScope(
        live.ownerEpoch, live.proxyRevision, _selectorProbes.scope?.network);
    return _selectorProbes.lookup(scope, group);
  }

  void _invalidateSelectorProbeContext() {
    final scope = _selectorProbes.scope;
    if (scope != null &&
        _selectorProbeScope(
                scope.ownerEpoch, scope.proxyRevision, scope.network) !=
            scope) {
      _selectorProbes.reconcile(null, const {});
    }
  }

  Future<LiveSelectorGroupsView?> readLiveSelectorGroups() async {
    final profile = _workspace.profile;
    final profileEpoch = _profileSwitchEpoch;
    if (profile == null ||
        !isActive ||
        state.tunnelStatusUnconfirmed ||
        _tunnelStopInProgress) {
      return null;
    }

    RuntimeEvidenceOwner? owner() => currentRuntimeEvidenceOwner(
        profileId: profile.id, tunnelStatus: _tunnelStatus);
    final expected = owner();
    final lifecycle = _tunnelStatus.lifecycle.state;
    final cached = _selectorProbes.scope;
    final (reply, network) = await (
      _bridge.readLiveSelectorGroups(profileId: profile.id),
      cached == null
          ? Future<String?>.value()
          : _bridge.runtimeInspections!.readSelectorProbeNetwork(),
    ).wait;
    if (!isActive ||
        profileEpoch != _profileSwitchEpoch ||
        _workspace.profile?.id != profile.id ||
        _workspace.profile?.contentSha256 != profile.contentSha256 ||
        state.tunnelStatusUnconfirmed ||
        _tunnelStopInProgress ||
        lifecycle != _tunnelStatus.lifecycle.state ||
        expected != owner()) {
      return null;
    }
    final source = _tunnelStatus.runtime.monitor?.routeAuthoritySource;
    final valid = !reply.tunnelRunning ||
        expected != null &&
            (source == null ||
                source.profileId == profile.id &&
                    source.ownerEpoch == reply.ownerEpoch &&
                    source.artifactSha256 ==
                        'sha256:${expected.artifact.configSha256}');
    if (cached != null && identical(_selectorProbes.scope, cached)) {
      _selectorProbes.reconcile(
          valid && reply.tunnelRunning
              ? _selectorProbeScope(
                  reply.ownerEpoch, reply.proxyRevision, network)
              : null,
          reply.groups);
    }
    return valid ? reply : null;
  }

  bool get supportsSelectorGroupProbes =>
      supportsPathProbes && _bridge.runtimeInspections != null;

  Future<HomeSelectorProbeResult?> probeSelectorGroup(String groupName) async {
    final inspections = _bridge.runtimeInspections;
    final profile = _workspace.profile;
    final config = _workspace.runtimeConfig;
    final profileEpoch = _profileSwitchEpoch;
    if (inspections == null ||
        !supportsPathProbes ||
        profile == null ||
        config == null ||
        _operation.busy ||
        _selectorGroupSelectionInProgress ||
        state.tunnelMutationBlocked ||
        state.tunnelStatusUnconfirmed ||
        _tunnelStopInProgress) {
      return null;
    }
    RuntimeEvidenceOwner? owner() => currentRuntimeEvidenceOwner(
        profileId: profile.id, tunnelStatus: _tunnelStatus);
    final expectedOwner = owner();
    if (expectedOwner == null) return null;
    bool stillCurrent() =>
        isActive &&
        !state.tunnelStatusUnconfirmed &&
        !_tunnelStopInProgress &&
        owner() == expectedOwner &&
        _profileSwitchEpoch == profileEpoch &&
        _workspace.profile?.id == profile.id &&
        _workspace.profile?.contentSha256 == profile.contentSha256 &&
        _workspace.runtimeConfig?.configurationRevision ==
            config.configurationRevision &&
        _workspace.runtimeConfig?.selectorOverrides.controlRevision ==
            config.selectorOverrides.controlRevision;

    try {
      final live = await readLiveSelectorGroups();
      final group = live?.groups[groupName];
      if (live == null || group == null || !stillCurrent()) return null;
      final policy = config.runtimePolicy;
      final url = probeUrlController.text.trim();
      final expected = policy.probeExpected;
      final verified = await inspections.probeSelectorGroup(
        owner: expectedOwner,
        groupName: groupName,
        group: group,
        ownerEpoch: live.ownerEpoch,
        proxyRevision: live.proxyRevision,
        url: url,
        timeoutMs: policy.probeTimeoutMs.clamp(1000, 30000),
        expected: expected,
      );
      final after = verified?.selectors.groups[groupName];
      if (verified == null ||
          after == null ||
          !stillCurrent() ||
          probeUrlController.text.trim() != url ||
          after.now != group.now ||
          !listEquals(after.effectiveMembers, group.effectiveMembers)) {
        return null;
      }
      final delays = verified.delays;
      final groups = {for (final group in profile.proxyGroups) group.name};
      final items = [
        for (final member in group.effectiveMembers)
          if (delays.containsKey(member))
            PathProbeItemView(
              path: PathRefView(
                type: member == 'DIRECT'
                    ? 'direct'
                    : groups.contains(member)
                        ? 'proxy_group'
                        : 'node',
                name: member == 'DIRECT' ? '' : member,
              ),
              tag: member,
              ok: delays[member] != null,
              delayMs: delays[member] ?? -1,
              statusCode: 0,
              expected: expected,
              error: delays[member] == null ? 'probe failed' : '',
            ),
      ];
      final measurements = PathProbeResultView(
        profileId: profile.id,
        url: url,
        expected: expected,
        pathSource: 'request',
        recordSamples: false,
        samplesRecorded: false,
        sampleCount: 0,
        sampleError: '',
        cacheUpdated: false,
        reloadRequested: false,
        pathCountTotal: group.effectiveMembers.length,
        maxPaths: group.effectiveMembers.length,
        pathsTruncated: items.length < group.effectiveMembers.length,
        results: items,
      );
      final scope = _selectorProbeScope(verified.selectors.ownerEpoch,
          verified.selectors.proxyRevision, verified.network);
      if (scope != null && items.isNotEmpty) {
        _selectorProbes.record(
            scope, after, SelectorProbeBatch(measurements, DateTime.now()));
      } else {
        _selectorProbes.reconcile(null, const {});
      }
      return (selectors: verified.selectors, measurements: measurements);
    } catch (_) {
      return null;
    }
  }

  Future<HomeSelectorSelectionResult> setSelectorGroupSelection(
    SelectorGroupSelectionAction action, {
    bool closeExistingConnections = false,
  }) async {
    const failed =
        HomeSelectorSelectionResult(HomeSelectorSelectionStatus.failed);
    if (!isActive) return failed;
    if (_operation.busy || _selectorGroupSelectionInProgress) {
      return const HomeSelectorSelectionResult(
          HomeSelectorSelectionStatus.busy);
    }
    final profile = _workspace.profile;
    if (profile == null) return failed;
    final profileEpoch = _profileSwitchEpoch;
    bool currentProfile() =>
        isActive &&
        _profileSwitchEpoch == profileEpoch &&
        _workspace.profile?.id == profile.id &&
        _workspace.profile?.contentSha256 == profile.contentSha256;

    Future<RuntimeConfigView?> refreshConfig({
      SelectorGroupSelectionCommit? commit,
    }) async {
      try {
        final refreshed =
            await _bridge.runtimeConfig(profile.id, preview: true);
        if (!currentProfile()) return null;
        final latest = _workspace.runtimeConfig;
        if (refreshed.profileId == profile.id &&
            refreshed.configurationRevision.isNotEmpty) {
          final snapshot = latest != null &&
                  (!refreshed.stateVersion.covers(latest.stateVersion) ||
                      refreshed.selectorOverrides.controlRevision <
                          latest.selectorOverrides.controlRevision)
              ? latest
              : refreshed;
          if (commit == null ||
              commit.profileId == profile.id &&
                  snapshot.stateVersion.covers(commit.stateVersion) &&
                  snapshot.selectorOverrides.controlRevision >=
                      commit.controlRevision) {
            if (identical(snapshot, refreshed)) {
              _commit(() {
                _workspace = _workspace.updateRuntimeConfig(refreshed);
                _runtimeConfigRefreshedAt = DateTime.now();
              });
            }
            _selectorConfigRefreshEpoch = null;
            return snapshot;
          }
        }
      } catch (_) {
        // A failed read leaves the last confirmed workspace available.
      }
      if (currentProfile()) _selectorConfigRefreshEpoch = profileEpoch;
      return null;
    }

    _selectorGroupSelectionInProgress = true;
    var result = failed;
    try {
      await runOperation(() async {
        final config = _selectorConfigRefreshEpoch == profileEpoch
            ? await refreshConfig()
            : _workspace.runtimeConfig;
        if (!currentProfile() ||
            config == null ||
            config.profileId != profile.id ||
            config.configurationRevision.isEmpty) {
          return;
        }

        final SelectorGroupSelectionCommit commit;
        try {
          commit = await _bridge.setSelectorGroupSelection(
            profile.id,
            expectedConfigurationRevision: config.configurationRevision,
            expectedControlRevision: config.selectorOverrides.controlRevision,
            action: action,
            closeExistingConnections: closeExistingConnections,
          );
        } on NetPilotControlV1Exception catch (error) {
          if (error.code != common.ErrorCode.ERROR_CODE_CONFLICT) rethrow;
          result = HomeSelectorSelectionResult(
              HomeSelectorSelectionStatus.conflict,
              runtimeConfig: await refreshConfig());
          return;
        }
        if (!currentProfile()) return;
        final snapshot = await refreshConfig(commit: commit) ??
            (currentProfile() ? await refreshConfig(commit: commit) : null);
        if (snapshot == null) {
          result = HomeSelectorSelectionResult.committedWithoutReadback(
              config.selectorOverrides, commit.controlRevision, action);
          return;
        }
        final selections = snapshot.selectorOverrides.selections;
        final matches = switch (action) {
          SelectGroupMemberAction(:final groupName, :final memberName) =>
            selections[groupName] == memberName,
          ResetGroupSelectionAction(:final groupName) =>
            !selections.containsKey(groupName),
          ResetAllGroupSelectionsAction() => selections.isEmpty,
        };
        result = matches
            ? HomeSelectorSelectionResult.confirmed(snapshot)
            : HomeSelectorSelectionResult(HomeSelectorSelectionStatus.conflict,
                runtimeConfig: snapshot, committed: true);
      },
          busyPhase: 'set_selector_group_selection',
          shouldReportError: currentProfile);
    } finally {
      _selectorGroupSelectionInProgress = false;
    }
    return currentProfile() ? result : failed;
  }

  Future<bool> hasSavedSelectorGroupGrant(
      String profileId, String groupName) async {
    final client = enhancementGrants;
    final configurationRevision =
        _workspace.runtimeConfig?.configurationRevision;
    if (client == null || _workspace.profile?.id != profileId) return false;
    final grants = await client.read(profileId);
    return isActive &&
        _workspace.profile?.id == profileId &&
        _workspace.runtimeConfig?.configurationRevision ==
            configurationRevision &&
        grants.profileId == profileId &&
        grants.configurationRevision == configurationRevision &&
        grants.slots.any((slot) =>
            const {'active', 'needs_review'}.contains(slot.desiredState) &&
            slot.record.scope.hasGroup() &&
            slot.record.scope.group.name == groupName);
  }

  Future<void> acknowledgeQuickSettingsHint() async {
    if (_quickSettingsHintAcknowledged) return;
    await runOperation(() async {
      final preferences = await _bridge.acknowledgeQuickSettingsHint();
      if (!preferences.quickSettingsHintAcknowledged) {
        throw StateError(
          'Host did not retain the Quick Settings acknowledgement',
        );
      }
      if (isActive) {
        _commit(() {
          _quickSettingsHintAcknowledged = true;
        });
      }
    }, busyPhase: 'acknowledge_quick_settings_hint');
  }

  Future<void> setSmartRoutingFromAdvanced(
    bool value, {
    required HomeCustomPolicyConfirmation confirmCreateCustomPolicy,
  }) async {
    if (_smartRouting == value) {
      return;
    }
    final owner = _routingPolicyEditOwner();
    if (owner != null &&
        !await _confirmAdvancedPolicyEdit(
          owner,
          confirmCreateCustomPolicy: confirmCreateCustomPolicy,
        )) {
      return;
    }
    if (owner == null || _routingPolicyEditOwnerMatches(owner)) {
      await setSmartRouting(value);
      if (owner != null && _smartRouting == value) {
        await runOperation(() async {
          if (!_routingPolicyProfileOwnerMatches(owner)) return;
          final runtime = await _bridge.runtimeConfig(
            owner.profileId,
            preview: false,
          );
          final routing = runtime.routingPolicy;
          if (!isActive || !_routingPolicyProfileOwnerMatches(owner)) return;
          if (routing == null ||
              !routing.authoritative ||
              routing.resolvedProfileContentSha256 !=
                  owner.profileContentSha256 ||
              routing.dynamicRulesEnabled != value ||
              owner.mode == RoutingPolicyModeView.builtIn &&
                  routing.mode != RoutingPolicyModeView.custom) {
            throw StateError(
              'advanced dynamic-rules commit did not hydrate its exact routing policy',
            );
          }
          _commit(() {
            _workspace = _workspace.updateRuntimeConfig(runtime);
          });
        }, busyPhase: 'hydrate_advanced_routing_policy');
      }
    }
  }

  Future<void> updateRuntimePolicy(RuntimePolicyView policy) {
    return _runtimeRuleAction.updatePolicy(
      policy: policy,
      commands: _runtimeRuleCommand,
      saveMutation: _saveRuntimeConfigChange,
    );
  }

  Future<void> updateRuntimePolicyFromAdvanced(
    RuntimePolicyView policy, {
    required HomeCustomPolicyConfirmation confirmCreateCustomPolicy,
  }) async {
    final currentPolicy = _workspace.runtimeConfig?.runtimePolicy;
    if (currentPolicy != null && runtimePoliciesEqual(currentPolicy, policy)) {
      return;
    }
    final owner = _routingPolicyEditOwner();
    if (owner != null &&
        !await _confirmAdvancedPolicyEdit(
          owner,
          confirmCreateCustomPolicy: confirmCreateCustomPolicy,
        )) {
      return;
    }
    if (owner == null || _routingPolicyEditOwnerMatches(owner)) {
      await updateRuntimePolicy(policy);
    }
  }

  _RoutingPolicyEditOwner? _routingPolicyEditOwner() {
    final profile = _workspace.profile;
    final policy = _workspace.runtimeConfig?.routingPolicy;
    if (profile == null || policy == null || !policy.authoritative) {
      return null;
    }
    return (
      profileId: profile.id,
      profileContentSha256: profile.contentSha256,
      policySha256: policy.policySha256,
      mode: policy.mode,
    );
  }

  bool _routingPolicyEditOwnerMatches(_RoutingPolicyEditOwner owner) {
    final current = _routingPolicyEditOwner();
    return current != null &&
        current.profileId == owner.profileId &&
        current.profileContentSha256 == owner.profileContentSha256 &&
        current.policySha256 == owner.policySha256 &&
        current.mode == owner.mode;
  }

  bool _routingPolicyProfileOwnerMatches(_RoutingPolicyEditOwner owner) {
    final profile = _workspace.profile;
    return profile != null &&
        profile.id == owner.profileId &&
        profile.contentSha256 == owner.profileContentSha256;
  }

  Future<bool> _confirmAdvancedPolicyEdit(
    _RoutingPolicyEditOwner owner, {
    required HomeCustomPolicyConfirmation confirmCreateCustomPolicy,
  }) async {
    if (owner.mode != RoutingPolicyModeView.builtIn) {
      return _routingPolicyEditOwnerMatches(owner);
    }
    if (!await confirmCreateCustomPolicy()) {
      return false;
    }
    return isActive && _routingPolicyEditOwnerMatches(owner);
  }

  Future<void> refreshBuiltInPolicyCatalog() async {
    final profile = _workspace.profile;
    if (profile == null) {
      _commit(() {
        _builtInPolicyCatalog = null;
        _policyCatalogLoading = false;
        _policyCatalogError = '';
      });
      return;
    }
    final ownerID = profile.id;
    final ownerHash = profile.contentSha256;
    _commit(() {
      _policyCatalogLoading = true;
      _policyCatalogError = '';
    });
    try {
      final catalog = await _bridge.listBuiltInPolicies(
        ownerID,
        expectedProfileContentSha256: ownerHash,
        minimumStateVersion: _workspace.runtimeConfig?.stateVersion,
      );
      if (!isActive ||
          _workspace.profile?.id != ownerID ||
          _workspace.profile?.contentSha256 != ownerHash) {
        return;
      }
      _commit(() {
        _builtInPolicyCatalog = catalog;
        _policyCatalogLoading = false;
        _policyCatalogError = '';
      });
    } catch (error) {
      if (!isActive || _workspace.profile?.id != ownerID) {
        return;
      }
      _commit(() {
        _policyCatalogLoading = false;
        _policyCatalogError = error.toString();
      });
    }
  }

  Future<void> reviewAndSelectBuiltInPolicy(
    BuiltInPolicyResolutionView selection, {
    required Future<bool> Function() confirmSelection,
  }) async {
    final owner = _routingPolicyEditOwner();
    if (!isActive || owner == null) return;
    final resolved = selection.resolved;
    if (resolved != null &&
        !_routingPolicyBundleMatchesProfile(
          resolved,
          profileId: owner.profileId,
          profileContentSha256: owner.profileContentSha256,
        )) {
      return;
    }
    if (!await confirmSelection() ||
        !isActive ||
        !_routingPolicyEditOwnerMatches(owner)) {
      return;
    }
    await selectBuiltInPolicy(selection);
  }

  Future<void> selectBuiltInPolicy(
    BuiltInPolicyResolutionView selection, {
    PathRefView? selectedProxyPath,
  }) {
    final profile = _workspace.profile;
    if (profile == null) {
      return Future<void>.value();
    }
    final ownerID = profile.id;
    final ownerHash = profile.contentSha256;
    return runOperation(() async {
      var bundle = _workspace.runtimeConfig?.routingPolicy;
      if (!_routingPolicyBundleMatchesProfile(
        bundle,
        profileId: ownerID,
        profileContentSha256: ownerHash,
      )) {
        final refreshed = await _bridge.runtimeConfig(
          ownerID,
          preview: false,
        );
        if (!isActive ||
            _workspace.profile?.id != ownerID ||
            _workspace.profile?.contentSha256 != ownerHash) {
          return;
        }
        bundle = refreshed.routingPolicy;
        if (refreshed.profileId != ownerID ||
            !_routingPolicyBundleMatchesProfile(
              bundle,
              profileId: ownerID,
              profileContentSha256: ownerHash,
            )) {
          throw StateError('current routing policy is unavailable');
        }
        _commit(() {
          _workspace = _workspace.updateRuntimeConfig(refreshed);
        });
      }
      final ownerPolicyHash = bundle!.policySha256;
      final commit = await _bridge.selectBuiltInPolicy(
        ownerID,
        selection.ref,
        expectedProfileContentSha256: ownerHash,
        expectedCurrentPolicySha256: ownerPolicyHash,
        selectedProxyPath: selectedProxyPath,
      );
      _recordRuntimeCommit(commit, ownsOperation: true);
      final runtime = await _bridge.runtimeConfig(ownerID, preview: false);
      if (!isActive ||
          _workspace.profile?.id != ownerID ||
          _workspace.profile?.contentSha256 != ownerHash) {
        return;
      }
      final routing = runtime.routingPolicy;
      if (runtime.profileId != ownerID ||
          !runtime.stateVersion.covers(commit.stateVersion) ||
          !_routingPolicyBundleMatchesProfile(
            routing,
            profileId: ownerID,
            profileContentSha256: ownerHash,
          ) ||
          routing!.mode != RoutingPolicyModeView.builtIn ||
          routing.builtIn?.id != selection.ref.id ||
          routing.builtIn?.version != selection.ref.version ||
          routing.compatibility != RoutingPolicyCompatibilityView.applicable) {
        throw StateError('selected built-in policy could not be confirmed');
      }
      _commit(() {
        _workspace = _workspace.updateRuntimeConfig(runtime);
      });
      await refreshBuiltInPolicyCatalog();
    }, busyPhase: 'select_builtin_policy');
  }

  Future<void> migrateAdaptiveRoutingPolicy({
    required HomeAdaptiveRoutingMigrationConfirmation confirmPreview,
  }) async {
    final config = _workspace.runtimeConfig;
    final preview = config?.adaptiveRoutingMigration;
    final owner = _routingPolicyEditOwner();
    if (config == null ||
        preview == null ||
        owner == null ||
        preview.state != AdaptiveRoutingMigrationStateView.previewRequired ||
        !preview.behaviorEquivalent ||
        preview.targetBuiltIn == null) {
      return;
    }
    if (!await confirmPreview(preview) ||
        !isActive ||
        !_routingPolicyEditOwnerMatches(owner)) {
      return;
    }
    var catalog = _builtInPolicyCatalog;
    final target = preview.targetBuiltIn!;
    BuiltInPolicyResolutionView? selection = catalog?.policies
        .where(
          (policy) =>
              policy.ref.id == target.id &&
              policy.ref.version == target.version,
        )
        .firstOrNull;
    if (selection == null) {
      await refreshBuiltInPolicyCatalog();
      if (!isActive || !_routingPolicyEditOwnerMatches(owner)) return;
      catalog = _builtInPolicyCatalog;
      selection = catalog?.policies
          .where(
            (policy) =>
                policy.ref.id == target.id &&
                policy.ref.version == target.version,
          )
          .firstOrNull;
    }
    if (selection == null) {
      throw StateError('adaptive routing migration target is unavailable');
    }
    final currentPreview = _workspace.runtimeConfig?.adaptiveRoutingMigration;
    if (currentPreview == null ||
        currentPreview.state !=
            AdaptiveRoutingMigrationStateView.previewRequired ||
        currentPreview.sourceModelVersion != preview.sourceModelVersion ||
        currentPreview.targetModelVersion != preview.targetModelVersion ||
        currentPreview.currentCanonicalPolicySha256 !=
            preview.currentCanonicalPolicySha256 ||
        currentPreview.targetCanonicalPolicySha256 !=
            preview.targetCanonicalPolicySha256) {
      return;
    }
    await selectBuiltInPolicy(
      selection,
      selectedProxyPath: preview.selectedProxyPath,
    );
  }

  bool _routingPolicyBundleMatchesProfile(
    RoutingPolicyBundleView? bundle, {
    required String profileId,
    required String profileContentSha256,
  }) =>
      bundle != null &&
      bundle.authoritative &&
      bundle.profileId == profileId &&
      bundle.resolvedProfileContentSha256 == profileContentSha256;

  Future<void> addRuleOverlay(RuleOverlayDraft draft) {
    return _runtimeRuleAction.addRuleOverlay(
      draft: draft,
      commands: _runtimeRuleCommand,
      saveMutation: _saveRuntimeConfigChange,
    );
  }

  Future<void> reviewAndEditRuleOverlay(
    RuleOverlayView rule, {
    required HomeRuleEditor editRule,
  }) {
    return _runtimeRuleAction.reviewAndEditRuleOverlay(
      rule: rule,
      currentProfile: () => _workspace.profile,
      currentRuntimeConfig: () => _workspace.runtimeConfig,
      isActive: () => isActive,
      editRule: editRule,
      onExpired: _showRuleReviewExpired,
      draftStore: ruleDraftStore,
      onDraftCleanupError: _showRuleDraftCleanupFailed,
      commands: _runtimeRuleCommand,
      saveMutation: _saveRuntimeConfigChange,
    );
  }

  Future<void> reviewAndAddRuleOverlay(
    RuleOverlayDraft draft, {
    required HomeRuleDraftEditor editRule,
  }) {
    return _runtimeRuleAction.reviewAndAddRuleOverlay(
      draft: draft,
      currentProfile: () => _workspace.profile,
      currentRuntimeConfig: () => _workspace.runtimeConfig,
      isActive: () => isActive,
      editRule: editRule,
      onExpired: _showRuleReviewExpired,
      draftStore: ruleDraftStore,
      onDraftCleanupError: _showRuleDraftCleanupFailed,
      commands: _runtimeRuleCommand,
      saveMutation: _saveRuntimeConfigChange,
    );
  }

  void _showRuleDraftCleanupFailed() {
    if (!isActive) return;
    _commit(() => _operation = _operation
        .showNotice(const UiMessage(UiMessageKind.ruleDraftCleanupFailed)));
  }

  void _showRuleReviewExpired() {
    _commit(() => _operation = _operation.showNotice(
          const UiMessage(UiMessageKind.ruleReviewExpired),
        ));
  }

  Future<void> deleteRuleOverlay(
    RuleOverlayView rule, {
    required Future<bool> Function() confirmDelete,
  }) {
    return _runtimeRuleAction.deleteRuleOverlay(
      rule: rule,
      currentProfile: () => _workspace.profile,
      currentRuntimeConfig: () => _workspace.runtimeConfig,
      isActive: () => isActive,
      confirmDelete: confirmDelete,
      commands: _runtimeRuleCommand,
      saveMutation: _saveRuntimeConfigChange,
    );
  }

  Future<void> clearDecisionCache({
    required Future<bool> Function() confirmClear,
  }) {
    return _runtimeRuleAction.clearDecisionCache(
      currentProfile: () => _workspace.profile,
      currentRuntimeConfig: () => _workspace.runtimeConfig,
      isActive: () => isActive,
      confirmClear: confirmClear,
      commands: _runtimeRuleCommand,
      saveMutation: _saveRuntimeConfigChange,
    );
  }

  Future<void> clearDecisionCacheEntry(DecisionCacheView cache) {
    return _runtimeRuleAction.clearDecisionCacheEntry(
      cache: cache,
      commands: _runtimeRuleCommand,
      saveMutation: _saveRuntimeConfigChange,
    );
  }

  Future<void> restoreDecisionCache(RuntimeChangeView change) {
    return _runtimeRuleAction.restoreDecisionCache(
      change: change,
      commands: _runtimeRuleCommand,
      saveMutation: _saveRuntimeConfigChange,
    );
  }

  Future<void> clearRuntimeDiagnostics({
    required Future<bool> Function() confirmClear,
  }) {
    return _runtimeRuleAction.clearRuntimeDiagnostics(
      currentProfile: () => _workspace.profile,
      currentRuntimeConfig: () => _workspace.runtimeConfig,
      isActive: () => isActive,
      confirmClear: confirmClear,
      commands: _runtimeRuleCommand,
      saveMutation: _saveRuntimeConfigChange,
    );
  }

  Future<void> _saveRuntimeConfigChange(
    RuntimeConfigMutationAction action,
  ) {
    if (!_guardTunnelAuthorityMutation()) {
      return Future<void>.value();
    }
    return _runtimeMutationAction.save(
      action: action,
      isActive: () => isActive,
      currentWorkspace: () => _workspace,
      currentOperation: () => _operation,
      applyCommit: _recordRuntimeCommit,
      applyUpdate: (update) => _commit(() {
        _workspace = update.workspace;
        _applyRuntimeMutationUiUpdate(update.uiUpdate);
      }),
      scheduleNoticeDismiss: _scheduleNoticeDismiss,
    );
  }

  Future<void> exportDiagnostics({
    required DiagnosticExportEvidenceLevel evidenceLevel,
  }) {
    final workspaceSnapshot = _workspace;
    final profileSnapshot = workspaceSnapshot.profile;
    final pathProbeResultSnapshot = workspaceSnapshot.pathProbeResult;
    final smartRoutingSnapshot = _smartRouting;
    final editorSnapshot = _profileEditor;
    final compiledPreview = workspaceSnapshot.compiledPreview;
    final compiledPreviewCandidate = compiledPreview.hasPreview
        ? DiagnosticFlutterCompiledPreviewCandidateV1(
            preview: compiledPreview,
            editorCanPreview: editorSnapshot.canPreview,
            editorContentSha256: editorSnapshot.contentSha256,
            editorSourceName: _currentSourceName(),
            editorProfileId: editorSnapshot.profileId.isEmpty
                ? null
                : editorSnapshot.profileId,
            editorBaseContentSha256: editorSnapshot.baseContentSha256.isEmpty
                ? null
                : editorSnapshot.baseContentSha256,
            smartRouting: smartRoutingSnapshot,
          )
        : null;
    final startupSelfTestStateSnapshot = _startupSelfTestSnapshot;
    final startupSelfTestCandidate =
        DiagnosticFlutterStartupSelfTestCandidateV1(
      outcome: startupSelfTestStateSnapshot.outcome,
      error: startupSelfTestStateSnapshot.error,
      attemptCount: startupSelfTestStateSnapshot.attemptCount,
      owner: startupSelfTestStateSnapshot.owner,
    );

    return _diagnosticExportAction.export(
      isExportInProgress: () => _exportDiagnosticsInProgress,
      cancelNoticeDismiss: _operationCoordinator.cancelNoticeDismiss,
      currentOperation: () => _operation,
      currentProfile: () => profileSnapshot,
      currentPathProbeResult: () => pathProbeResultSnapshot,
      currentCompiledPreview: () => compiledPreviewCandidate,
      currentStartupSelfTest: () => startupSelfTestCandidate,
      evidenceLevel: evidenceLevel,
      buildReport: (capture) {
        final smartRouting = diagnosticSmartRoutingAuthority(
          runtimeConfig: capture.runtimeConfigSnapshot,
          hostPreference: capture.hostPreferencesSnapshot?.smartRouting,
          frozenUiValue: smartRoutingSnapshot,
        );
        return buildDiagnosticReport(
          DiagnosticReportInput(
            renderContext: capture.reportRenderContext,
            status: capture.tunnelStatus,
            hostDiagnostics: capture.hostDiagnostics,
            profile: capture.profileSnapshot,
            runtimeConfig: capture.runtimeConfigSnapshot,
            pathProbeResult: capture.pathProbeResultSnapshot,
            smartRouting: smartRouting.enabled,
            smartRoutingAuthority: smartRouting.source,
            compiledWarnings:
                capture.compiledPreviewSnapshot?.warnings ?? const [],
            compiledRuntimeRules:
                capture.compiledPreviewSnapshot?.runtimeRules ?? const [],
            compiledConfigHash:
                capture.compiledPreviewSnapshot?.configHash ?? '',
            notificationPermission:
                capture.notificationPermissionSnapshot?.toView(),
            startupSelfTestOutcome: capture.startupSelfTestSnapshot?.outcome,
            startupSelfTestError: capture.startupSelfTestSnapshot?.error ?? '',
            startupSelfTestAttemptCount:
                capture.startupSelfTestSnapshot?.attemptCount ?? 0,
          ),
        );
      },
      maxObservations: _runtimeExportObservationLimit,
      maxMetricSamples: _runtimeExportMetricSampleLimit,
      isActive: () => isActive,
      applyStart: (update) => _commit(() {
        _exportDiagnosticsInProgress = update.exportInProgress;
        _operation = update.operation;
      }),
      applyResult: (update) => _commit(() {
        // Diagnostic export owns a bounded multi-authority capture, not a live
        // workspace refresh. Publishing it here could overwrite a newer
        // same-profile tunnel session after the OP214 Host bracket completed.
        _exportDiagnosticsInProgress = update.uiUpdate.exportInProgress;
        _operation = update.uiUpdate.operation;
      }),
      applyFinished: (update) => _commit(() {
        _exportDiagnosticsInProgress = update.exportInProgress;
        _operation = update.operation;
      }),
      scheduleNoticeDismiss: _scheduleNoticeDismiss,
      notifyExportEnd: () {
        if (_uiSession.heartbeatActive) {
          unawaited(_uiSession.sendHeartbeat(reason: 'export_end'));
        }
      },
    );
  }

  Future<void> openAppSettings() => _openPlatformSettings(
        PlatformSettingsAction.appSettings,
      );

  Future<void> openBatteryOptimizationSettings() => _openPlatformSettings(
        PlatformSettingsAction.batteryOptimization,
      );

  Future<void> _openPlatformSettings(
    PlatformSettingsAction action,
  ) {
    return _platformSettingsAction.open(
      action: action,
      openSettings: () => _bridge.openPlatformSettings(action.destination),
      currentOperation: () => _operation,
      isActive: () => isActive,
      applyUpdate: (update) => _commit(() => _operation = update.operation),
      scheduleNoticeDismiss: _scheduleNoticeDismiss,
    );
  }

  Future<void> refreshRuntimeData({bool force = false, bool full = false}) {
    final effectiveFull = full || _tabIndex == _homeDiagnosticsTabIndex;
    return _runtimeRefreshAction.refresh(
      force: force,
      full: effectiveFull,
      currentProfile: () => _workspace.profile,
      lifecycleState: () => _lifecycleState,
      tabIndex: () => _tabIndex,
      tunnelState: () => _tunnelStatus.lifecycle.state,
      isActive: () => isActive,
      currentWorkspace: () => _workspace,
      currentOperation: () => _operation,
      applyWorkspace: (workspace, refreshedAt) => _commit(() {
        _workspace = workspace;
        _runtimeConfigRefreshedAt = refreshedAt;
      }),
      applyOperation: (operation) => _commit(() => _operation = operation),
      notifyUi: _notify,
    );
  }

  void _applyRuntimeMutationUiUpdate(RuntimeMutationUiUpdate update) {
    final tunnelAction = update.tunnelAction;
    if (tunnelAction != null) {
      _applyTunnelActionState(tunnelAction);
    }
    final notice = update.notice;
    if (notice != null) {
      final next = _operation.showNotice(notice);
      if (notice.kind == UiMessageKind.runtimeApplyCommitted) {
        _claimRuntimeApplyOperation(next);
      } else {
        _operation = next;
      }
    }
  }

  void _applyImportedRulesToggleUpdate(ImportedRulesToggleUiUpdate update) {
    if (_workspace.compiledPreview.hasPreview &&
        _workspace.compiledPreview.smartRouting != update.smartRouting) {
      _workspace = _workspace.clearCompiledPreview();
    }
    _smartRouting = update.smartRouting;
    _operation = update.operation;
    final runtimeMutation = update.runtimeMutation;
    if (runtimeMutation != null) {
      _applyRuntimeMutationUiUpdate(runtimeMutation);
    }
  }

  void _scheduleNoticeDismiss() {
    _operationCoordinator.scheduleNoticeDismiss(
      onDismissed: (operation) => _commit(() => _operation = operation),
    );
  }
}
