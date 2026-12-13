import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';

import '../activity/access_path_map.dart';
import '../activity/target_evidence_presentation.dart';
import '../activity/target_recent_result.dart';
import '../app/netpilot_theme.dart';
import '../app_scope/app_launcher_icon.dart';
import '../app_strings.dart';
import '../bridge/live_connection_telemetry.dart';
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';
import '../config/config_node_field.dart';
import '../design/connection_controls.dart';
import '../design/atlas_viewport.dart';
import '../design/experience_components.dart';
import '../diagnostics/runtime_session_scope.dart';
import '../diagnostics/value_formatters.dart';
import '../profile/profile_name_presentation.dart';
import '../rules/routing_grant_status.dart';
import 'home_live_connections.dart';
import 'fastest_route_insights_card.dart';
import 'home_network_inspector.dart';
import 'home_network_scene.dart';
import 'home_selector_group_sheet.dart';
import 'home_selector_probe_history.dart';
import 'home_selector_selection_result.dart';
import 'home_session_routing_wins.dart';
import 'throughput_sparkline.dart';

class HomeRoutingGuideScope extends InheritedWidget {
  const HomeRoutingGuideScope({
    super.key,
    required this.visible,
    required super.child,
  });

  final bool visible;

  static bool isVisible(BuildContext context) =>
      context
          .dependOnInheritedWidgetOfExactType<HomeRoutingGuideScope>()
          ?.visible ??
      false;

  @override
  bool updateShouldNotify(HomeRoutingGuideScope oldWidget) =>
      visible != oldWidget.visible;
}

/// The home map watches the exact applied VPN session. Fetching or rotating it
/// only reads retained observations. The control surface continues to own VPN
/// operations independently.
class HomeTrafficOverview extends StatefulWidget {
  const HomeTrafficOverview(
      {super.key,
      required this.owner,
      this.sessionRoutingWins,
      required this.minimumStateVersion,
      required this.read,
      this.observationClock = DateTime.now,
      this.snapshotAuthorityConfirmed = true,
      this.liveWorkspace = false,
      this.profile,
      this.sessionNodeTraffic,
      this.desktopOwnerEpoch,
      this.pathProbeResult,
      this.probeInProgress = false,
      this.onProbePaths,
      this.onProbeGroup,
      this.recentSelectorProbes,
      this.selectorProbeChanges,
      this.onConfigureAdaptiveRouting,
      this.smartRoutingEnabled,
      this.onOpen,
      this.onOpenWorkspaceTarget,
      this.readLiveConnectionTelemetry,
      this.liveTelemetryChanges,
      this.loadAppIcon,
      this.closeConnection,
      this.closeAllConnections,
      this.onClearTargetMemory,
      this.onManageAppScope,
      this.onCheck,
      this.onAdjustRouting,
      this.onRestoreRouting,
      this.onViewConfiguredNodeConnections,
      this.onOpenConfiguration,
      this.runtimeConfig,
      this.readLiveSelectorGroups,
      this.recheckSelectorAuthority,
      this.onSelectGroupMember});

  final RuntimeEvidenceOwner owner;
  final HomeSessionRoutingWins? sessionRoutingWins;
  final String? desktopOwnerEpoch;
  final CoreStateVersionView minimumStateVersion;
  final Future<RuntimeConfigView> Function(String profileId) read;
  final DateTime Function() observationClock;
  final bool snapshotAuthorityConfirmed;
  final bool liveWorkspace;
  final ProfileView? profile;
  final ValueListenable<Map<String, RuntimeNodeTrafficView>?>?
      sessionNodeTraffic;
  final PathProbeResultView? pathProbeResult;
  final bool probeInProgress;
  final VoidCallback? onProbePaths;
  final Future<HomeSelectorProbeResult?> Function(String groupName)?
      onProbeGroup;
  final SelectorProbeBatches? Function(String, LiveSelectorGroupsView?)?
      recentSelectorProbes;
  final Listenable? selectorProbeChanges;
  final VoidCallback? onConfigureAdaptiveRouting;
  final bool? smartRoutingEnabled;
  final ValueChanged<TargetIdentityView>? onOpen;
  final ValueChanged<TargetIdentityView>? onOpenWorkspaceTarget;
  final Future<LiveConnectionTelemetrySnapshot?> Function(RuntimeEvidenceOwner)?
      readLiveConnectionTelemetry;
  final Stream<void>? liveTelemetryChanges;
  final AppLauncherIconLoader? loadAppIcon;
  final Future<LiveConnectionCloseResult> Function(
      RuntimeEvidenceOwner, String epoch, String id)? closeConnection;
  final Future<LiveConnectionsCloseResult> Function(String ownerEpoch)?
      closeAllConnections;
  final ClearTargetMemory? onClearTargetMemory;
  final ValueChanged<String>? onManageAppScope;
  final ValueChanged<TargetIdentityView>? onCheck;
  final ValueChanged<TargetIdentityView>? onAdjustRouting;
  final ValueChanged<HomeNetworkConnection>? onRestoreRouting;
  final ValueChanged<NodeView>? onViewConfiguredNodeConnections;
  final VoidCallback? onOpenConfiguration;
  final RuntimeConfigView? runtimeConfig;
  final Future<LiveSelectorGroupsView?> Function()? readLiveSelectorGroups;
  final Future<void> Function()? recheckSelectorAuthority;
  final HomeSelectorSelectionAction? onSelectGroupMember;

  @override
  State<HomeTrafficOverview> createState() => _HomeTrafficOverviewState();
}

class _HomeTrafficProjection {
  _HomeTrafficProjection(this.session, {int? recentAt})
      : scene = recentAt == null ? session : session.recentAt(recentAt);

  final HomeNetworkScene session;
  final HomeNetworkScene scene;
  late final nodes = {for (final node in scene.nodes) node.id: node};
  late final rerouted = scene.connections
      .where(
          (line) => line.observation.routeSource == RuntimeRouteSource.netpilot)
      .toList();
  List<HomeNetworkConnection> matching(HomeConnectionFilter filter) =>
      switch (filter) {
        HomeConnectionFilter.all => scene.connections,
        HomeConnectionFilter.rerouted => rerouted,
        HomeConnectionFilter.attention => scene.connections
            .where((line) => homeConnectionAttention(line, scene))
            .toList(),
      };
  late final allRoutes = _HomeTrafficRoutes(scene.connections);
  late final reroutedRoutes = _HomeTrafficRoutes(rerouted);
  late final rerouteGroups = _groupReroutes();
  late final namedExits = rerouteGroups.byNode.keys.toList()
    ..sort((a, b) => nodes[a]!.name.compareTo(nodes[b]!.name));

  ({
    List<HomeNetworkConnection> direct,
    Map<String, List<HomeNetworkConnection>> byNode,
    List<HomeNetworkConnection> unresolved,
  }) _groupReroutes() {
    final direct = <HomeNetworkConnection>[];
    final byNode = <String, List<HomeNetworkConnection>>{};
    final unresolved = <HomeNetworkConnection>[];
    for (final line in rerouted) {
      if (line.direct) {
        direct.add(line);
      } else if (line.exitNodeId case final id?) {
        byNode.putIfAbsent(id, () => []).add(line);
      } else {
        unresolved.add(line);
      }
    }
    return (direct: direct, byNode: byNode, unresolved: unresolved);
  }
}

class _HomeTrafficRoutes {
  _HomeTrafficRoutes(this.connections, {String? preferred}) {
    for (final line in connections) {
      final row = line.observation;
      final existing = targets[line.target]?.observation;
      if (existing == null ||
          line.id == preferred ||
          (targets[line.target]?.id != preferred &&
              (row.active && !existing.active ||
                  row.active == existing.active &&
                      row.lastEventAt > existing.lastEventAt))) {
        targets[line.target] = line;
      }
      if (row.lastEventAt > mostRecentObservation) {
        mostRecentObservation = row.lastEventAt;
      }
      for (final id in line.nodeIds) {
        byNode.putIfAbsent(id, () => []).add(line);
      }
      if (line.direct) directCount++;
      if (line.exitNodeId != null) viaNodeCount++;
    }
    ordered = targets.keys.toList()
      ..sort((a, b) {
        final exitA = targets[a]!.exitNodeId;
        final exitB = targets[b]!.exitNodeId;
        final byExit = exitA == null
            ? (exitB == null ? 0 : 1)
            : (exitB == null ? -1 : exitA.compareTo(exitB));
        if (byExit != 0) return byExit;
        final endpoint = targetEndpoint(a).compareTo(targetEndpoint(b));
        return endpoint == 0 ? a.protocol.compareTo(b.protocol) : endpoint;
      });
  }

  final List<HomeNetworkConnection> connections;
  final targets = <TargetIdentityView, HomeNetworkConnection>{};
  late final List<TargetIdentityView> ordered;
  final byNode = <String, List<HomeNetworkConnection>>{};
  late final counts = {
    for (final entry in byNode.entries) entry.key: entry.value.length
  };
  int mostRecentObservation = 0, directCount = 0, viaNodeCount = 0;
}

typedef _CloseAllConnections = Future<LiveConnectionsCloseResult> Function();

class _HomeTrafficOverviewState extends State<HomeTrafficOverview>
    with WidgetsBindingObserver {
  RuntimeConfigView? _snapshot;
  final _liveTelemetry = ValueNotifier<LiveConnectionTelemetrySnapshot?>(null);
  final _hasThroughput = ValueNotifier(false);
  StreamSubscription<void>? _telemetryEvents;
  final _throughput = ThroughputHistory();
  final _localRoutingWins = HomeSessionRoutingWins();
  HomeSessionRoutingWins get _routingWins =>
      widget.sessionRoutingWins ?? _localRoutingWins;
  int _routingInspections = 0;
  Timer? _refresh, _telemetryTimer, _projectionExpiry;
  int? _samplingGeneration;
  bool _telemetryEventPending = false;
  int _generation = 0;
  bool _visible = false, _foreground = true, _reading = false, _failed = false;
  bool _needsFreshRead = true;
  (RuntimeEvidenceOwner, String?)? _grantPresentationOwner;
  bool? _lastKnownEmptyGrants;

  bool? _needsRoutingSetup(BuildContext context) {
    if (widget.smartRoutingEnabled == null) return null;
    final key = (widget.owner, widget.runtimeConfig?.configurationRevision);
    if (_grantPresentationOwner != key) {
      _grantPresentationOwner = key;
      _lastKnownEmptyGrants = null;
    }
    final grants = RoutingGrantStatus.maybeOf(context)?.active;
    if (grants != null) _lastKnownEmptyGrants = grants.isEmpty;
    return !widget.smartRoutingEnabled! || _lastKnownEmptyGrants == true;
  }

  bool _onlyRerouted = false;
  DateTime? _telemetryReceivedAt;
  HomeConnectionAppFilter? _appFilter;
  bool _browsingConnections = false;
  bool _viewingLiveMap = false;
  final _connectionChanges = ValueNotifier(0);
  final _mapLocation = ValueNotifier<HomeMapLocation?>(null);
  final _closedObservationIds = <String>{};
  int _rowRevision = 0;
  int _ownerRevision = 0;
  (
    ProfileView?,
    RuntimeEvidenceOwner,
    String?,
    bool,
    int,
    bool
  )? _projectionKey;
  late _HomeTrafficProjection _projection;

  bool get _active =>
      mounted &&
      (_visible || _inspectionOpen) &&
      _foreground &&
      widget.snapshotAuthorityConfirmed;

  bool get _inspectionOpen =>
      _browsingConnections || _viewingLiveMap || _routingInspections > 0;

  void _routingInspectionChanged(bool open) {
    if (!mounted) return;
    _routingInspections += open ? 1 : -1;
    if (!_active) _restart();
  }

  void _observeRoutingWins(LiveConnectionTelemetrySnapshot? sample) {
    if (!widget.liveWorkspace || !_hasFreshSnapshot) return;
    final epoch = widget.desktopOwnerEpoch ?? sample?.producerEpoch;
    if (epoch == null && widget.readLiveConnectionTelemetry != null) return;
    _routingWins.observe(_currentProjection.session, epoch);
  }

  bool get _hasFreshSnapshot =>
      _foreground &&
      widget.snapshotAuthorityConfirmed &&
      !_needsFreshRead &&
      _snapshot?.stateVersion.covers(widget.minimumStateVersion) == true;

  SelectorGroupOverridesView get _selectorOverrides {
    RuntimeConfigView? latest;
    for (final config in [widget.runtimeConfig, _selectorReadback, _snapshot]) {
      if (config != null &&
          config.profileId == widget.owner.profileId &&
          (latest == null ||
              config.stateVersion.covers(latest.stateVersion) &&
                  config.selectorOverrides.controlRevision >=
                      latest.selectorOverrides.controlRevision)) {
        latest = config;
      }
    }
    final overrides =
        latest?.selectorOverrides ?? SelectorGroupOverridesView.empty;
    final committed = _savedWithoutConfig;
    return committed != null &&
            committed.controlRevision > overrides.controlRevision
        ? committed
        : overrides;
  }

  final _selectorChanges = ValueNotifier(0);
  RuntimeConfigView? _selectorReadback;
  SelectorGroupOverridesView? _savedWithoutConfig;
  PathProbeResultView? _invalidatedSelectorProbe;
  LiveSelectorGroupsView? _liveSelectors;
  Future<LiveSelectorGroupsView?>? _selectorRequest;
  Timer? _selectorFreshness;
  int _selectorReadGeneration = 0;
  bool _selectorSnapshotStale = false;
  final _awaitingReadback = <String, SelectorGroupSelectionAction>{};

  bool _liveSelectionCurrent(String group) =>
      widget.snapshotAuthorityConfirmed &&
      !_selectorSnapshotStale &&
      !_awaitingReadback.containsKey(group);

  Future<LiveSelectorGroupsView?> _readLiveSelectors({bool force = false}) {
    final read = widget.readLiveSelectorGroups;
    if (!mounted ||
        !_foreground ||
        read == null ||
        !widget.snapshotAuthorityConfirmed ||
        widget.profile?.proxyGroups
                .any((group) => group.type.toLowerCase() == 'select') !=
            true) {
      return Future.value();
    }
    if (!force) {
      if (_selectorRequest case final pending?) return pending;
      if (_selectorFreshness?.isActive == true) {
        return Future.value(_liveSelectors);
      }
    }
    _selectorFreshness?.cancel();
    final request = ++_selectorReadGeneration;
    return _selectorRequest = _fetchLiveSelectors(read, request);
  }

  Future<LiveSelectorGroupsView?> _fetchLiveSelectors(
      Future<LiveSelectorGroupsView?> Function() read, int request) async {
    try {
      final result =
          await Future.sync(read).timeout(const Duration(seconds: 5));
      if (!mounted || request != _selectorReadGeneration || result == null) {
        return null;
      }
      final previous = _liveSelectors;
      if (result.tunnelRunning &&
          previous?.ownerEpoch == result.ownerEpoch &&
          result.proxyRevision < previous!.proxyRevision) {
        return null;
      }
      setState(() {
        _liveSelectors = result;
        _selectorSnapshotStale = false;
        _awaitingReadback.removeWhere((name, action) =>
            selectorReadbackMatches(result.groups[name], action));
      });
      _selectorFreshness?.cancel();
      _selectorFreshness = Timer(const Duration(seconds: 3), () {});
      _selectorChanges.value++;
      return result;
    } catch (_) {
      return null;
    } finally {
      if (request == _selectorReadGeneration) _selectorRequest = null;
    }
  }

  void _invalidateSelectorRead() {
    _selectorReadGeneration++;
    _selectorRequest = null;
    _selectorFreshness?.cancel();
  }

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    final lifecycle = WidgetsBinding.instance.lifecycleState;
    _foreground = lifecycle == null || lifecycle == AppLifecycleState.resumed;
    _listenToTelemetry();
    unawaited(_readLiveSelectors());
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final visible = TickerMode.valuesOf(context).enabled &&
        ModalRoute.isCurrentOf(context) != false;
    if (_visible == visible) return;
    final wasActive = _active;
    _visible = visible;
    if (wasActive != _active) _restart();
    _syncTelemetryTimer();
  }

  @override
  void didUpdateWidget(HomeTrafficOverview oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.liveTelemetryChanges != widget.liveTelemetryChanges) {
      _listenToTelemetry();
    }
    final ownerChanged = oldWidget.owner != widget.owner ||
        oldWidget.desktopOwnerEpoch != widget.desktopOwnerEpoch ||
        oldWidget.profile?.contentSha256 != widget.profile?.contentSha256 ||
        !widget.minimumStateVersion.sameLineage(oldWidget.minimumStateVersion);
    final authorityChanged = oldWidget.snapshotAuthorityConfirmed !=
        widget.snapshotAuthorityConfirmed;
    if (ownerChanged) {
      _liveSelectors = null;
      _awaitingReadback.clear();
      _selectorSnapshotStale = false;
      _selectorReadback = null;
      _savedWithoutConfig = null;
      _invalidatedSelectorProbe = null;
      _invalidateSelectorRead();
      _restart(clear: true);
    } else if (authorityChanged) {
      _selectorSnapshotStale = true;
      _invalidateSelectorRead();
      _needsFreshRead = true;
      _restart();
    } else if (oldWidget.liveWorkspace != widget.liveWorkspace ||
        oldWidget.liveTelemetryChanges != widget.liveTelemetryChanges ||
        (oldWidget.readLiveConnectionTelemetry == null) !=
            (widget.readLiveConnectionTelemetry == null)) {
      _localRoutingWins.clear();
      _updateLiveTelemetry(null);
      _restart();
    } else if (oldWidget.minimumStateVersion != widget.minimumStateVersion &&
        !_reading &&
        _snapshot?.stateVersion.covers(widget.minimumStateVersion) == false) {
      _restart();
    }
    _syncTelemetryTimer();
    if (ownerChanged || authorityChanged) unawaited(_readLiveSelectors());
    final version = _snapshot?.stateVersion;
    if (ownerChanged ||
        authorityChanged ||
        (oldWidget.closeAllConnections == null) !=
            (widget.closeAllConnections == null) ||
        version?.covers(oldWidget.minimumStateVersion) !=
            version?.covers(widget.minimumStateVersion)) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted && _inspectionOpen) _connectionChanges.value++;
      });
    }
    if (ownerChanged ||
        authorityChanged ||
        oldWidget.runtimeConfig?.selectorOverrides !=
            widget.runtimeConfig?.selectorOverrides) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _selectorChanges.value++;
      });
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    final foreground = state == AppLifecycleState.resumed;
    if (foreground == _foreground) return;
    setState(() {
      _foreground = foreground;
      _needsFreshRead = true;
      _restart();
    });
    if (_inspectionOpen) _connectionChanges.value++;
    if (foreground) {
      unawaited(_readLiveSelectors(force: true));
    } else {
      _invalidateSelectorRead();
    }
  }

  void _restart({bool clear = false}) {
    _generation++;
    _telemetryEventPending = false;
    _refresh?.cancel();
    _telemetryTimer?.cancel();
    _telemetryTimer = null;
    _reading = false;
    if (clear) {
      _localRoutingWins.clear();
      _snapshot = null;
      _closedObservationIds.clear();
      _failed = false;
      _needsFreshRead = true;
      _onlyRerouted = false;
      _appFilter = null;
    }
    if (clear || !_foreground || !widget.snapshotAuthorityConfirmed) {
      _updateLiveTelemetry(null);
    }
    if (_active) unawaited(_read());
  }

  void _listenToTelemetry() {
    unawaited(_telemetryEvents?.cancel());
    _telemetryEvents = widget.liveTelemetryChanges?.listen(
      (_) => unawaited(_refreshEventTelemetry()),
      onError: (Object _) => unawaited(_refreshEventTelemetry()),
    );
  }

  void _syncTelemetryTimer() {
    if (_active &&
        (_visible || _viewingLiveMap && !_browsingConnections) &&
        _hasFreshSnapshot &&
        widget.liveWorkspace &&
        widget.liveTelemetryChanges == null &&
        widget.readLiveConnectionTelemetry != null) {
      _telemetryTimer ??= Timer.periodic(const Duration(seconds: 2),
          (_) => unawaited(_refreshEventTelemetry()));
    } else {
      _telemetryTimer?.cancel();
      _telemetryTimer = null;
    }
  }

  Future<void> _refreshEventTelemetry() async {
    if (!_active || !_hasFreshSnapshot || !widget.liveWorkspace) return;
    final read = widget.readLiveConnectionTelemetry;
    if (read == null) return;
    if (_samplingGeneration == _generation) {
      if (widget.liveTelemetryChanges != null) _telemetryEventPending = true;
      return;
    }
    _samplingGeneration = _generation;
    final generation = _generation;
    try {
      LiveConnectionTelemetrySnapshot? sample;
      try {
        // A stuck platform call must not stop all future samples, or keep
        // the previous session's app labels and rates indefinitely.
        sample = await read(widget.owner).timeout(const Duration(seconds: 8));
      } catch (_) {
        // Retained connection rows remain available without a live sample.
      }
      if (!_active ||
          !_hasFreshSnapshot ||
          generation != _generation ||
          identical(sample, _liveTelemetry.value)) {
        return;
      }
      // Android reports live counts every 2 s but retained routes every 8 s.
      // On the first active connection bring the next read forward once.
      // Leave the normal cadence alone while traffic continues.
      final firstActivity = (_visible || _viewingLiveMap) &&
          widget.liveTelemetryChanges == null &&
          (_liveTelemetry.value?.activeCount ?? 0) == 0 &&
          (sample?.activeCount ?? 0) > 0 &&
          _currentProjection.scene.connections.isEmpty;
      final ownersChanged = _updateLiveTelemetry(sample);
      if (_inspectionOpen && ownersChanged) _connectionChanges.value++;
      if (firstActivity) unawaited(_read());
    } finally {
      if (_samplingGeneration == generation) {
        _samplingGeneration = null;
        if (_telemetryEventPending && generation == _generation) {
          _telemetryEventPending = false;
          if (mounted) unawaited(_refreshEventTelemetry());
        }
      }
    }
  }

  bool _updateLiveTelemetry(LiveConnectionTelemetrySnapshot? telemetry) {
    final previous = _liveTelemetry.value;
    final sample = telemetry?.throughput;
    final sameProducer = telemetry?.producerEpoch == previous?.producerEpoch;
    // Android capture time is monotonic for one producer. Offsets from
    // older samples must not roll back app ownership, actions or charts.
    if (sameProducer &&
        telemetry is AndroidLiveConnectionTelemetry &&
        previous != null &&
        telemetry.capturedMs < previous.capturedMs) {
      return false;
    }
    if (telemetry == null) {
      _telemetryReceivedAt = null;
    } else if (!sameProducer || previous?.capturedMs != telemetry.capturedMs) {
      _telemetryReceivedAt = DateTime.now();
    }
    final changedOwners =
        !sameProducer || !mapEquals(previous?.owners, telemetry?.owners);
    if (changedOwners) _ownerRevision++;
    if (changedOwners && _appFilter != null) {
      setState(() {
        if (telemetry != null && telemetry.producerEpoch != _appFilter!.epoch) {
          _appFilter = null;
        }
      });
    }
    if (!sameProducer || sample == null) {
      _throughput.clear();
    }
    if (telemetry != null &&
        sample != null &&
        (!sameProducer || telemetry.capturedMs > previous!.capturedMs)) {
      _throughput.add(sample);
    }
    _observeRoutingWins(telemetry);
    _liveTelemetry.value = telemetry;
    _hasThroughput.value = _throughput.length >= 2;
    return changedOwners || previous?.activeCount != telemetry?.activeCount;
  }

  Future<void> _read() async {
    if (!_active || _reading) return;
    _reading = true;
    final generation = _generation;
    bool current() => _active && generation == _generation;
    final sampleOnRead = _telemetryTimer == null;
    try {
      final snapshot = await widget
          .read(widget.owner.profileId)
          .timeout(const Duration(seconds: 5));
      if (!current()) return;
      final wasFresh = _hasFreshSnapshot;
      final minimum = widget.minimumStateVersion;
      if (snapshot.profileId != widget.owner.profileId ||
          !snapshot.stateVersion.sameLineage(minimum)) {
        setState(() {
          _snapshot = null;
          _updateLiveTelemetry(null);
          _needsFreshRead = true;
          _failed = true;
        });
        if (_inspectionOpen && wasFresh) _connectionChanges.value++;
        return;
      }
      final previousVersion = _snapshot?.stateVersion;
      if (!snapshot.stateVersion.covers(minimum) ||
          previousVersion != null &&
              !snapshot.stateVersion.covers(previousVersion)) {
        throw const FormatException(
            'Traffic preview profile or version changed');
      }
      // OP110 can return new objects for the same live rows. A durable state
      // version alone cannot identify them: live bytes and custody can change
      // without a commit.
      final previous = _snapshot;
      final sameRows = previous != null &&
          _sameRows(
              previous.observations, snapshot.observations, _sameObservation);
      final sameConfig = previous?.stateVersion == snapshot.stateVersion &&
          previous!.selectorOverrides.controlRevision ==
              snapshot.selectorOverrides.controlRevision &&
          mapEquals(previous.selectorOverrides.selections,
              snapshot.selectorOverrides.selections);
      if (sameRows && sameConfig && wasFresh) return;
      final previousControlRevision = _selectorOverrides.controlRevision;
      setState(() {
        if (!sameRows) _rowRevision++;
        _snapshot = snapshot;
        if (_closedObservationIds.isNotEmpty) {
          for (final observation in snapshot.observations) {
            if (!observation.active) {
              _closedObservationIds.remove(observation.id);
            }
          }
        }
        _failed = false;
        _needsFreshRead = false;
      });
      _observeRoutingWins(_liveTelemetry.value);
      if (_inspectionOpen && (!sameRows || !wasFresh)) {
        _connectionChanges.value++;
      }
      if (_selectorOverrides.controlRevision != previousControlRevision) {
        _selectorChanges.value++;
      }
    } catch (_) {
      if (current()) {
        final wasFresh = _hasFreshSnapshot;
        setState(() {
          _needsFreshRead = true;
          _failed = true;
          _updateLiveTelemetry(null);
        });
        if (_inspectionOpen && wasFresh) _connectionChanges.value++;
      }
    } finally {
      if (current()) {
        _reading = false;
        if (sampleOnRead && _hasFreshSnapshot) {
          unawaited(_refreshEventTelemetry());
        }
        _syncTelemetryTimer();
        _refresh?.cancel();
        _refresh = Timer(const Duration(seconds: 8), () => unawaited(_read()));
      }
    }
  }

  @override
  void dispose() {
    _refresh?.cancel();
    _telemetryTimer?.cancel();
    _projectionExpiry?.cancel();
    _liveTelemetry.dispose();
    _mapLocation.dispose();
    _hasThroughput.dispose();
    unawaited(_telemetryEvents?.cancel());
    _throughput.dispose();
    _invalidateSelectorRead();
    WidgetsBinding.instance.removeObserver(this);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      // A modal can still be open after Home switches to its stopped layout.
      _selectorChanges.value++;
      _selectorChanges.dispose();
      _connectionChanges.value++;
      _connectionChanges.dispose();
    });
    super.dispose();
  }

  _HomeTrafficProjection get _currentProjection {
    final snapshot = _snapshot;
    // Transfer evidence belongs to the immutable observation list. Session
    // byte totals are read separately for cells and never invalidate routes.
    final projectionKey = (
      widget.profile,
      widget.owner,
      snapshot?.profileId,
      snapshot?.stateVersion.covers(widget.owner.artifact.sourceStateVersion) ==
          true,
      _rowRevision,
      widget.liveWorkspace,
    );
    if (_projectionKey != projectionKey) {
      final nowMs = widget.observationClock().millisecondsSinceEpoch;
      final now = nowMs ~/ 1000;
      final session = HomeNetworkScene.build(
          profile: widget.profile,
          snapshot: snapshot,
          owner: widget.owner,
          nowSeconds: now,
          closingObservationIds: _closedObservationIds);
      _projection = _HomeTrafficProjection(session,
          recentAt: widget.liveWorkspace ? now : null);
      _projectionKey = projectionKey;
      // Expire temporary warnings and old closed rows even when a quiet
      // session keeps returning a byte-for-byte identical snapshot.
      _projectionExpiry?.cancel();
      if (_projection.scene.nextAttentionExpiry case final at?) {
        final delay = at * 1000 - nowMs;
        _projectionExpiry =
            Timer(Duration(milliseconds: delay.clamp(1, 60000)), () {
          if (!mounted) return;
          setState(() => _projectionKey = null);
          if (_inspectionOpen) _connectionChanges.value++;
        });
      }
    }
    return _projection;
  }

  bool _hasSelectorControls(_HomeTrafficProjection projection) =>
      (_liveSelectors?.groups.isNotEmpty == true ||
          widget.snapshotAuthorityConfirmed &&
              widget.onSelectGroupMember != null) &&
      projection.scene.nodes.any((node) => node.selectorGroup != null);

  @override
  Widget build(BuildContext context) {
    final projection = _currentProjection;
    // Only an empty workspace can switch from its waiting view to the chart.
    if (widget.liveWorkspace &&
        projection.scene.connections.isEmpty &&
        _routingWins.recent.isEmpty &&
        _appFilter == null &&
        _hasFreshSnapshot &&
        !_hasSelectorControls(projection) &&
        widget.onProbePaths == null &&
        widget.onConfigureAdaptiveRouting == null &&
        widget.smartRoutingEnabled == null) {
      return ValueListenableBuilder(
        valueListenable: _hasThroughput,
        builder: (context, _, __) => _buildTrafficView(context, projection),
      );
    }
    return _buildTrafficView(context, projection);
  }

  Widget _buildTrafficView(
      BuildContext context, _HomeTrafficProjection projection,
      {Widget? mapCloseButton,
      bool fullscreen = false,
      HomeConnectionFilter expandedFilter = HomeConnectionFilter.all,
      String? expandedLineId,
      HomeMapFocus? expandedFocus,
      ValueChanged<HomeMapFocus>? onMapClosed}) {
    final t = context.t;
    String text(String zh, String en) => t.isZh ? zh : en;
    final snapshot = _snapshot;
    final scopedMap = mapCloseButton != null &&
        (expandedFilter != HomeConnectionFilter.all ||
            _appFilter != null ||
            expandedLineId != null);
    final rerouted = projection.rerouted;
    final routes = scopedMap
        ? _HomeTrafficRoutes(
            projection
                .matching(expandedFilter)
                .where((line) =>
                    _appFilter?.matches(line, _liveTelemetry.value) ?? true)
                .toList(),
            preferred: expandedLineId)
        : _onlyRerouted
            ? projection.reroutedRoutes
            : projection.allRoutes;
    final focus = expandedLineId == null
        ? null
        : routes.targets.values
            .where((line) => line.id == expandedLineId)
            .firstOrNull;
    final connections = routes.connections;
    final targets = routes.targets;
    final ordered = routes.ordered;
    if (mapCloseButton != null && ordered.isEmpty) {
      final constrained =
          expandedFilter != HomeConnectionFilter.all || _appFilter != null;
      return ExperienceMessage(
          icon: Icons.hub_outlined,
          title: constrained
              ? text('没有符合筛选条件的线路', 'No matching connections')
              : text('等待本次连接的访问记录', 'Waiting for access records'),
          body: constrained
              ? text(
                  '返回总览可更改筛选条件。', 'Return to the overview to change filters.')
              : text('打开常用应用访问一次，记录会出现在这里。',
                  'Use one of your apps to see its observed connection here.'),
          action: mapCloseButton);
    }
    final filter = scopedMap || rerouted.isEmpty && !_onlyRerouted
        ? null
        : FilterChip(
            key: const Key('home-only-rerouted'),
            labelStyle: Theme.of(context).textTheme.labelMedium,
            label: Text(text('只看 NetPilot 选线 · ${rerouted.length} 条',
                'Rerouted only · ${rerouted.length}')),
            tooltip: text('本次会话保留的近期换线记录',
                'Recent rerouted connections retained for this session'),
            selected: _onlyRerouted,
            onSelected: (value) {
              setState(() => _onlyRerouted = value);
              if (_viewingLiveMap) _connectionChanges.value++;
            },
          );
    if (!scopedMap && ordered.isEmpty && _onlyRerouted && _hasFreshSnapshot) {
      return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        filter!,
        Text(text('近期连接暂未由 NetPilot 改选线路', 'No recent rerouted connections')),
      ]);
    }
    final showLiveControls = widget.liveWorkspace &&
        (_hasSelectorControls(projection) ||
            _hasFreshSnapshot &&
                (_appFilter != null ||
                    _routingWins.recent.isNotEmpty ||
                    _hasThroughput.value ||
                    widget.onProbePaths != null ||
                    widget.smartRoutingEnabled != null ||
                    widget.onConfigureAdaptiveRouting != null));
    if (!fullscreen && ordered.isEmpty && !showLiveControls) {
      final title = !widget.snapshotAuthorityConfirmed
          ? text('等待确认 VPN 会话', 'Waiting to confirm the VPN session')
          : _failed
              ? text('连接记录暂不可读', 'Connection records are unavailable')
              : snapshot == null
                  ? text('正在读取本次连接', 'Reading this connection')
                  : text('等待本次连接的访问记录', 'Waiting for access records');
      final theme = Theme.of(context);
      final wait = Padding(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 10),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (filter != null) filter,
            Semantics(
                header: true,
                child: Text(title, style: theme.textTheme.headlineSmall)),
            if (!_failed && snapshot != null) ...[
              const SizedBox(height: 6),
              Text(
                  text('打开常用应用访问一次，记录会出现在这里。',
                      'Use one of your apps to see its observed connection here.'),
                  style: theme.textTheme.bodyMedium
                      ?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
            ],
            if (_failed && widget.snapshotAuthorityConfirmed)
              TextButton(onPressed: _read, child: Text(t.retry)),
          ],
        ),
      );
      final nodes = widget.profile?.nodes;
      if (nodes == null || nodes.isEmpty) return wait;
      return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        wait,
        const SizedBox(height: 10),
        ConfiguredNodeField(
          nodes: nodes,
          onViewNodeConnections: widget.onViewConfiguredNodeConnections,
        ),
      ]);
    }

    final nodes = projection.nodes;
    final counts = routes.counts;
    final mostRecentObservation = routes.mostRecentObservation;
    AccessPathRelay? relayFor(HomeNetworkConnection line) {
      final node = nodes[line.exitNodeId];
      return node == null ? null : (id: node.id, label: node.name);
    }

    final owner = widget.owner;
    final desktopEpoch = widget.desktopOwnerEpoch;
    final profileHash = widget.profile?.contentSha256;
    final version = widget.minimumStateVersion;
    bool sameSceneOwner() =>
        mounted &&
        widget.owner == owner &&
        widget.desktopOwnerEpoch == desktopEpoch &&
        widget.profile?.contentSha256 == profileHash &&
        widget.minimumStateVersion.sameLineage(version);
    bool currentNodeInventory() =>
        sameSceneOwner() &&
        widget.snapshotAuthorityConfirmed &&
        _liveSelectors?.tunnelRunning != false;
    bool canSwitchSelector() =>
        currentNodeInventory() && widget.onSelectGroupMember != null;
    bool canInspectSelectors() =>
        canSwitchSelector() ||
        sameSceneOwner() && _liveSelectors?.groups.isNotEmpty == true;
    final check = _hasFreshSnapshot && widget.onCheck != null
        ? (TargetIdentityView target) {
            if (sameSceneOwner() && _hasFreshSnapshot) {
              widget.onCheck?.call(target);
            }
          }
        : null;
    final open = widget.onOpen == null
        ? null
        : (TargetIdentityView target) {
            if (sameSceneOwner()) widget.onOpen?.call(target);
          };
    final adjust = _hasFreshSnapshot && widget.onAdjustRouting != null
        ? (TargetIdentityView target) {
            if (sameSceneOwner() && _hasFreshSnapshot) {
              widget.onAdjustRouting?.call(target);
            }
          }
        : null;
    final restore = _hasFreshSnapshot && widget.onRestoreRouting != null
        ? (HomeNetworkConnection line) {
            if (sameSceneOwner() && _hasFreshSnapshot) {
              widget.onRestoreRouting?.call(line);
            }
          }
        : null;
    final observationNotice = _hasFreshSnapshot
        ? null
        : mostRecentObservation > 0
            ? text('上次观察 · ${formatUnixTimestampMinute(mostRecentObservation)}',
                'Last observations · ${formatUnixTimestampMinute(mostRecentObservation)}')
            : text('显示上次观察', 'Showing last observations');
    LiveConnectionTelemetrySnapshot? currentTelemetry() =>
        sameSceneOwner() && _hasFreshSnapshot ? _liveTelemetry.value : null;
    AndroidConnectionOwnerView? appOwner(HomeNetworkConnection line) =>
        currentTelemetry()?.ownerFor(line.observation);
    ValueChanged<String>? manageAppScope(HomeNetworkConnection line) {
      if (widget.onManageAppScope == null) return null;
      return (package) {
        if (appOwner(line)?.packageName == package) {
          widget.onManageAppScope?.call(package);
        }
      };
    }

    VoidCallback? filterByApp(HomeNetworkConnection line) {
      final sample = currentTelemetry();
      final owner = sample?.ownerFor(line.observation);
      if (sample == null ||
          owner == null ||
          (owner.packageName == null && owner.label == null)) {
        return null;
      }
      return () {
        final filter = HomeConnectionAppFilter(owner, sample.producerEpoch);
        if (!filter.matches(line, currentTelemetry())) return;
        setState(() {
          _onlyRerouted = false;
          _appFilter = filter;
        });
        if (_viewingLiveMap) Navigator.of(context).pop();
      };
    }

    void clearAppFilter() {
      if (!mounted) return;
      setState(() => _appFilter = null);
      if (_browsingConnections || _viewingLiveMap) _connectionChanges.value++;
    }

    final inspectTarget = widget.onOpenWorkspaceTarget ?? open;
    String? connectionEpoch() =>
        widget.desktopOwnerEpoch ?? _liveTelemetry.value?.producerEpoch;

    Widget? routingWinsLink(BuildContext sheet) =>
        !sameSceneOwner() || !_hasFreshSnapshot
            ? null
            : FastestRouteInsightsCard.forSession(_routingWins,
                producer: connectionEpoch(),
                linkOnly: true,
                onInspectTarget: inspectTarget == null
                    ? null
                    : (target) => Navigator.pop(sheet, target),
                onClearTargetMemory: widget.onClearTargetMemory,
                onInspectionChanged: _routingInspectionChanged);

    Future<bool> Function()? closeAction(HomeNetworkConnection line) {
      final close = widget.closeConnection;
      final observation = line.observation;
      final epoch = connectionEpoch();
      if (close == null ||
          epoch == null ||
          !observation.active ||
          !matchesConnectionProducer(observation, epoch) ||
          !_hasFreshSnapshot) {
        return null;
      }
      return () async {
        if (!sameSceneOwner() ||
            !_hasFreshSnapshot ||
            connectionEpoch() != epoch) {
          return false;
        }
        final result = await close(owner, epoch, observation.id);
        if (!context.mounted ||
            !sameSceneOwner() ||
            !_hasFreshSnapshot ||
            connectionEpoch() != epoch) {
          return false;
        }
        final closed = result == LiveConnectionCloseResult.closed ||
            result == LiveConnectionCloseResult.alreadyClosed;
        if (closed) {
          setState(() {
            if (_closedObservationIds.length >= 512) {
              _closedObservationIds.remove(_closedObservationIds.first);
            }
            _closedObservationIds.add(observation.id);
            _projectionKey = null;
          });
          if (_browsingConnections || _viewingLiveMap) {
            _connectionChanges.value++;
          }
          ScaffoldMessenger.maybeOf(context)
            ?..hideCurrentSnackBar()
            ..showSnackBar(SnackBar(
                content: Text(result == LiveConnectionCloseResult.alreadyClosed
                    ? text('连接已结束', 'Connection already ended')
                    : text('连接已断开', 'Connection closed'))));
        }
        _restart();
        return closed;
      };
    }

    _CloseAllConnections? closeAllAction() {
      if (!sameSceneOwner()) return null;
      final epoch = connectionEpoch();
      if (epoch == null ||
          widget.closeAllConnections == null ||
          _appFilter != null) {
        return null;
      }
      bool hasActiveTelemetry() {
        final received = _telemetryReceivedAt;
        final sample = currentTelemetry();
        if (received == null || sample?.producerEpoch != epoch) return false;
        final age = DateTime.now().difference(received);
        return !age.isNegative &&
            age <= const Duration(seconds: 12) &&
            (sample?.activeCount ?? 0) > 0;
      }

      bool current() =>
          sameSceneOwner() &&
          _hasFreshSnapshot &&
          _appFilter == null &&
          !_onlyRerouted &&
          connectionEpoch() == epoch &&
          (hasActiveTelemetry() ||
              _currentProjection.scene.connections.any((line) =>
                  line.observation.active &&
                  matchesConnectionProducer(line.observation, epoch)));
      if (!current()) return null;
      return () async {
        try {
          final close = widget.closeAllConnections;
          if (!current() || close == null) {
            return LiveConnectionsCloseResult.error;
          }
          final result = await close(epoch);
          return sameSceneOwner() &&
                  _hasFreshSnapshot &&
                  connectionEpoch() == epoch
              ? result
              : LiveConnectionsCloseResult.error;
        } finally {
          if (sameSceneOwner()) _restart();
        }
      };
    }

    Future<void> showLine(HomeNetworkConnection line) async {
      _browsingConnections = widget.liveWorkspace;
      try {
        await showHomeLineDetails(
          context,
          line,
          appOwner: appOwner(line),
          traffic: currentTelemetry()?.countersFor(line.observation),
          loadAppIcon: widget.loadAppIcon,
          onCloseConnection: closeAction(line),
          onManageAppScope: manageAppScope(line),
          onFilterByApp: filterByApp(line),
          onOpen: inspectTarget,
          onCheck: check,
          onAdjustRouting: adjust,
          onRestoreRouting: restore,
        );
      } finally {
        _browsingConnections = false;
        if (mounted && !_active) _restart();
      }
    }

    HomeNodeInspection nodeInspection(HomeNetworkNode node) {
      final traffic = widget.snapshotAuthorityConfirmed
          ? widget.sessionNodeTraffic?.value
          : null;
      return (
        node: node,
        connections: routes.byNode[node.id] ?? const [],
        sessionTraffic: traffic?[node.name],
      );
    }

    Future<void> inspectNode(HomeNetworkNode node) => showHomeNodeDetails(
          context,
          Future.value(nodeInspection(node)),
          onOpen: open,
          onCheck: check,
          onAdjustRouting: adjust,
          onRestoreRouting: restore,
          onInspectConnection: showLine,
        );
    PathProbeResultView? currentProbe() {
      final probe = widget.pathProbeResult;
      if (!_hasFreshSnapshot ||
          probe == null ||
          probe.profileId != widget.profile?.id ||
          !runtimeEvidenceProvenanceMatchesOwner(probe.provenance, owner)) {
        return null;
      }
      final revision = widget.runtimeConfig?.selectorOverrides.controlRevision;
      return identical(probe, _invalidatedSelectorProbe) ||
              revision != null && revision != _selectorOverrides.controlRevision
          ? probe.withoutGroupMeasurements()
          : probe;
    }

    HomeSelectorMemberPicker selectorPicker(HomeNetworkNode node,
        {VoidCallback? onBack}) {
      final group = node.selectorGroup!;
      final probe = widget.pathProbeResult;
      return HomeSelectorMemberPicker(
        onBack: onBack,
        group: group,
        overrides: _selectorOverrides,
        selectionChanges:
            Listenable.merge([_selectorChanges, widget.selectorProbeChanges]),
        currentSelection: () {
          final current = sameSceneOwner();
          final live = current ? _liveSelectors : null;
          return (
            canSwitch: canSwitchSelector(),
            liveSelectionCurrent: current && _liveSelectionCurrent(group.name),
            liveGroup: live?.groups[group.name],
            groupProbeCurrent: !identical(probe, _invalidatedSelectorProbe),
            liveRevision:
                live == null ? null : (live.ownerEpoch, live.proxyRevision),
            overrides:
                current ? _selectorOverrides : SelectorGroupOverridesView.empty,
          );
        },
        readLiveSelectors: widget.readLiveSelectorGroups == null
            ? null
            : ({required bool force}) async {
                if (!sameSceneOwner()) return null;
                if (force && !widget.snapshotAuthorityConfirmed) {
                  await widget.recheckSelectorAuthority?.call();
                  if (!sameSceneOwner()) return null;
                }
                return _readLiveSelectors(force: force);
              },
        probeSession: currentProbe(),
        recentProbes: widget.recentSelectorProbes == null
            ? null
            : () => sameSceneOwner() &&
                    _foreground &&
                    _liveSelectionCurrent(group.name)
                ? widget.recentSelectorProbes?.call(group.name, _liveSelectors)
                : null,
        onProbeGroup: widget.onProbeGroup == null
            ? null
            : () async {
                if (!canSwitchSelector() || widget.probeInProgress) {
                  return null;
                }
                final generation = _selectorReadGeneration;
                final result = await widget.onProbeGroup?.call(group.name);
                if (!canSwitchSelector() ||
                    !_foreground ||
                    generation != _selectorReadGeneration) {
                  return null;
                }
                final previous = _liveSelectors;
                final verified = result?.selectors.groups[group.name];
                if (result == null ||
                    previous == null ||
                    verified == null ||
                    result.measurements.profileId != owner.profileId ||
                    previous.ownerEpoch != result.selectors.ownerEpoch ||
                    previous.proxyRevision != result.selectors.proxyRevision ||
                    !_liveSelectionCurrent(group.name)) {
                  await _readLiveSelectors(force: true);
                  return null;
                }
                if (_selectorRequest != null) _invalidateSelectorRead();
                // Only this group's post-probe state was returned. Keep the
                // other groups' freshness deadline and pending readbacks.
                setState(() => _liveSelectors = LiveSelectorGroupsView(
                    tunnelRunning: true,
                    ownerEpoch: previous.ownerEpoch,
                    proxyRevision: previous.proxyRevision,
                    groups: {...previous.groups, group.name: verified}));
                _selectorChanges.value++;
                return result.measurements;
              },
        memberTypes: {
          for (final node in widget.profile?.nodes ?? const <NodeView>[])
            node.displayName: node.type,
          for (final group
              in widget.profile?.proxyGroups ?? const <ProxyGroupView>[])
            group.name: group.type,
          'DIRECT': 'direct',
        },
        onSelectGroupMember: (action,
            {required closeExistingConnections}) async {
          if (!canSwitchSelector()) {
            return const HomeSelectorSelectionResult(
                HomeSelectorSelectionStatus.failed);
          }
          final result = await widget.onSelectGroupMember!(action,
              closeExistingConnections: closeExistingConnections);
          if (!sameSceneOwner()) {
            return const HomeSelectorSelectionResult(
                HomeSelectorSelectionStatus.failed);
          }
          if (result.runtimeConfig != null || result.committed) {
            setState(() {
              _selectorReadback = result.runtimeConfig ?? _selectorReadback;
              _savedWithoutConfig = result.committedOverrides;
              if (result.committed) {
                _invalidatedSelectorProbe = widget.pathProbeResult;
                _selectorSnapshotStale = true;
                if (result.status == HomeSelectorSelectionStatus.confirmed ||
                    result.committedOverrides != null) {
                  _awaitingReadback[group.name] = action;
                } else {
                  _awaitingReadback.remove(group.name);
                }
              }
            });
            _selectorChanges.value++;
          }
          if (!result.committed &&
              result.status != HomeSelectorSelectionStatus.conflict) {
            return result;
          }
          final readback = await _readLiveSelectors(force: true);
          return HomeSelectorSelectionResult(result.status,
              runtimeConfig: result.runtimeConfig,
              committed: result.committed,
              committedOverrides: result.committedOverrides,
              liveReadback: readback);
        },
      );
    }

    Future<void> showHomeNodesSheet() async {
      final inventory = projection.scene.nodes.toList()
        ..sort((a, b) {
          final selectors = compareHomeSelectorPriority(a, b);
          if (selectors != 0) return selectors;
          final traffic = (counts[b.id] ?? 0).compareTo(counts[a.id] ?? 0);
          return traffic == 0 ? a.name.compareTo(b.name) : traffic;
        });
      final node = await _choose<HomeNetworkNode, HomeNetworkNode>(
        title: text('线路节点', 'Network nodes'),
        closeLabel: text('关闭节点列表', 'Close node list'),
        searchLabel: text('搜索节点或类型', 'Search nodes or types'),
        changes: _selectorChanges,
        unavailable: () => currentNodeInventory() || canInspectSelectors()
            ? null
            : text('VPN 会话暂不可用', 'VPN session unavailable'),
        items: inventory,
        icon: Icons.hub_outlined,
        name: (node) => node.name,
        searchPath: (node) => node.protocol,
        tag: (node) => homeNetworkNodeTag(context, node),
        count: (node) {
          final count = counts[node.id] ?? 0;
          return count == 0
              ? text('暂无近期连接', 'No recent connections')
              : text('$count 条近期连接', '$count recent connections');
        },
        memberPicker: (node, back) => selectorPicker(node, onBack: back),
        supplementary: (node, openPicker) {
          final group = node.selectorGroup;
          if (group == null ||
              (group.proxies.isEmpty &&
                  _liveSelectors?.groups[group.name] == null &&
                  widget.onSelectGroupMember == null)) {
            return null;
          }
          return HomeSelectorGroupControl(
            group: group,
            liveGroup: _liveSelectors?.groups[group.name],
            liveSelectionCurrent: _liveSelectionCurrent(group.name),
            manualSelection: _selectorOverrides.selections[node.name],
            readOnly: !canSwitchSelector(),
            onSwitch: canInspectSelectors() ? openPicker : null,
          );
        },
      );
      if (node != null && context.mounted && currentNodeInventory()) {
        await inspectNode(node);
      }
    }

    Future<void> browseLines({
      List<HomeNetworkConnection> Function(_HomeTrafficProjection)? group,
      String? title,
      HomeNetworkConnection? initialLine,
    }) async {
      final live = widget.liveWorkspace;
      if (_browsingConnections) return;
      _browsingConnections = live;
      if (live && _refresh?.isActive != true) unawaited(_read());
      final epoch = connectionEpoch();
      final onlyRerouted = _onlyRerouted;
      (_HomeTrafficProjection, HomeConnectionAppFilter?, int)? sortedKey;
      late List<HomeNetworkConnection> sortedLines;
      List<HomeNetworkConnection> lines(_HomeTrafficProjection current) {
        final filter = _appFilter;
        final key = (current, filter, filter == null ? 0 : _ownerRevision);
        if (key == sortedKey) return sortedLines;
        sortedKey = key;
        final all = group?.call(current) ??
            (onlyRerouted ? current.rerouted : current.scene.connections);
        final sample = currentTelemetry();
        return sortedLines = (filter == null
                ? all
                : all.where((line) => filter.matches(line, sample)))
            .toList()
          ..sort((a, b) =>
              b.observation.lastEventAt.compareTo(a.observation.lastEventAt));
      }

      final Object? selection;
      try {
        selection = await _choose<Object, HomeNetworkConnection>(
          title: title ??
              (_onlyRerouted
                  ? text('NetPilot 选线', 'Rerouted connections')
                  : text('近期线路', 'Recent connections')),
          closeLabel: text('关闭线路列表', 'Close connection list'),
          searchLabel: currentTelemetry()?.owners.isNotEmpty == true
              ? text('搜索目标、出口或应用', 'Search destinations, exits or apps')
              : text('搜索目标或出口', 'Search destinations or exits'),
          items: lines(projection),
          closeAllAction:
              live && group == null && widget.closeAllConnections != null
                  ? closeAllAction
                  : null,
          changes: live ? _connectionChanges : null,
          searchRevision: () => _ownerRevision,
          listTools: (sheet) {
            final chip = _appFilter?.chip(context, clearAppFilter);
            final wins = live ? routingWinsLink(sheet) : null;
            return chip == null && wins == null
                ? null
                : Wrap(
                    spacing: 8,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [if (chip != null) chip, if (wins != null) wins]);
          },
          liveItems: live
              ? () => sameSceneOwner() && _hasFreshSnapshot
                  ? lines(_currentProjection)
                  : const []
              : null,
          icon: Icons.timeline_rounded,
          name: (line) => targetEndpoint(line.target),
          monospaceName: true,
          tag: (line) =>
              (label: targetProtocol(context, line.target), technical: true),
          searchPath: (line) => [
            line.observation.network,
            line.observation.rule,
            line.observation.outbound,
            if (line.observation.routeDecision case final route?) ...[
              route.originalAdapter,
              route.originalLeaf,
            ],
            if (homeOriginalRoute(context, line) case final original?) original,
            ...line.hops,
            homeNetworkPath(context, line),
            if (appOwner(line) case final owner?) ...[
              if (owner.label case final label?) label,
              if (owner.packageName case final package?) package,
            ],
          ].join(' '),
          badge: (line) => switch (appOwner(line)) {
            final owner? => HomeConnectionOwnerBadge(
                owner: owner, loadAppIcon: widget.loadAppIcon),
            null => null,
          },
          initialSelection: initialLine,
          itemIdentity: (line) =>
              (line.id, line.target, line.observation.createdAt),
          detailPane: live
              ? (sheet, line, inPane, onBack) => HomeLineDetails(
                    key: ValueKey(
                        (line.id, line.target, line.observation.createdAt)),
                    line: line,
                    inPane: inPane,
                    onBack: onBack,
                    onLocate: () => Navigator.of(sheet).pop(line),
                    appOwner: appOwner(line),
                    liveTelemetry: _liveTelemetry,
                    loadAppIcon: widget.loadAppIcon,
                    onCloseConnection: closeAction(line),
                    onManageAppScope: manageAppScope(line),
                    onFilterByApp: filterByApp(line),
                    onOpen: inspectTarget,
                    onCheck: check,
                    onAdjustRouting: adjust,
                    onRestoreRouting: restore,
                  )
              : null,
          supplementary: (line, _) =>
              switch (homeNetworkRouteComparison(context, line)) {
            final comparison? => ExperienceStatusPill(
                label: comparison, tone: ExperienceTone.action, maxLines: 3),
            null => null,
          },
          description: (line) => [
            if (line.hops.isNotEmpty) homeNetworkPath(context, line),
            if (line.observation.lastEventAt > 0)
              formatUnixTimestampMinute(line.observation.lastEventAt),
            homeNetworkConnectionState(context, line),
            if (targetRouteSourceLabel(context, line.observation.routeSource)
                case final source?)
              source,
          ].join(' · '),
        );
      } finally {
        _browsingConnections = false;
        if (live && mounted && !_active) _restart();
      }
      if (!context.mounted || !sameSceneOwner()) return;
      if (selection is TargetIdentityView) {
        if (_hasFreshSnapshot) inspectTarget?.call(selection);
      } else if (selection is HomeNetworkConnection) {
        if (!live) {
          await showLine(selection);
        } else if (_hasFreshSnapshot && connectionEpoch() == epoch) {
          // Only explicit location requests leave the live details pane with
          // a line. The receiver resolves it again against the current map.
          _mapLocation.value = (fullscreen: fullscreen, line: selection);
          _mapLocation.value = null;
        } else {
          ScaffoldMessenger.maybeOf(context)?.showSnackBar(SnackBar(
              content: Text(text('连接记录已更新，请重新选择',
                  'Connections changed. Select the connection again.'))));
        }
      }
    }

    final (
      direct: switchedToDirect,
      byNode: switchedToNodes,
      unresolved: unresolvedChanges,
    ) = projection.rerouteGroups;
    final namedExits = projection.namedExits;
    String switchedToNode(String id) =>
        text('改走 ${nodes[id]!.name}', 'Switched to ${nodes[id]!.name}');
    String connectionCount(int count) =>
        text('$count 条', count == 1 ? '1 connection' : '$count connections');

    Future<void> browseSwitchedNodes() async {
      final id = namedExits.length == 1
          ? namedExits.single
          : await _choose<String, String>(
              title: text('改走的节点', 'Switched-to nodes'),
              closeLabel: text('关闭节点列表', 'Close node list'),
              searchLabel: text('搜索节点', 'Search nodes'),
              items: namedExits,
              icon: Icons.hub_outlined,
              name: (id) => nodes[id]!.name,
              searchPath: (id) => nodes[id]!.protocol,
              tag: (id) => homeNetworkNodeTag(context, nodes[id]!),
              count: (id) => connectionCount(switchedToNodes[id]!.length),
            );
      if (id != null && context.mounted && sameSceneOwner()) {
        await browseLines(
            group: (current) => current.rerouteGroups.byNode[id] ?? const [],
            title: switchedToNode(id));
      }
    }

    ActionChip resultGroup(
        {required String id,
        required String label,
        required int count,
        required VoidCallback onPressed}) {
      final description = '$label · ${connectionCount(count)}';
      return ActionChip(
        key: Key(id),
        tooltip: description,
        labelStyle: Theme.of(context).textTheme.labelMedium,
        label: Text(description, maxLines: 1, overflow: TextOverflow.ellipsis),
        onPressed: onPressed,
      );
    }

    final directTitle = text('改走直连', 'Switched to direct');
    final unresolvedTitle = text('换线出口未确认', 'Rerouted exit unconfirmed');
    final reroutedControls = <Widget>[
      if (filter != null) filter,
      if (switchedToDirect.isNotEmpty)
        resultGroup(
          id: 'home-changed-to-direct',
          label: directTitle,
          count: switchedToDirect.length,
          onPressed: () => browseLines(
              group: (current) => current.rerouteGroups.direct,
              title: directTitle),
        ),
      if (namedExits.isNotEmpty)
        resultGroup(
          id: 'home-changed-to-node',
          label: namedExits.length == 1
              ? switchedToNode(namedExits.single)
              : text('改走节点', 'Switched to nodes'),
          count: rerouted.length -
              switchedToDirect.length -
              unresolvedChanges.length,
          onPressed: browseSwitchedNodes,
        ),
      if (unresolvedChanges.isNotEmpty)
        resultGroup(
          id: 'home-changed-exit-unconfirmed',
          label: unresolvedTitle,
          count: unresolvedChanges.length,
          onPressed: () => browseLines(
              group: (current) => current.rerouteGroups.unresolved,
              title: unresolvedTitle),
        ),
      if (rerouted.isEmpty && _hasFreshSnapshot)
        Padding(
          padding: const EdgeInsets.only(bottom: 8),
          child: Text(
              widget.smartRoutingEnabled == true
                  ? text('图中只统计近期连接，其中尚无已确认的换线。',
                      'No confirmed reroutes among the recent connections shown here.')
                  : text('近期暂无已确认换线', 'No confirmed recent reroutes'),
              key: const Key('home-rerouting-empty'),
              style: Theme.of(context).textTheme.bodySmall),
        ),
    ];

    void browseMatching(HomeConnectionFilter scope,
        [HomeNetworkConnection? initial]) {
      if (scope == HomeConnectionFilter.all) {
        unawaited(browseLines(initialLine: initial));
      } else {
        unawaited(browseLines(
            initialLine: initial,
            group: (current) => current.matching(scope),
            title: scope == HomeConnectionFilter.rerouted
                ? text('NetPilot 选线', 'Rerouted connections')
                : text('需关注的连接', 'Connections to check')));
      }
    }

    // The evidence panel keeps its detailed topology and inventory. Expanding
    // the live atlas instead uses the same interactive circuit edge to edge.
    Future<HomeMapFocus?> expand(HomeMapFocus selection) async {
      if (_viewingLiveMap || !sameSceneOwner()) return null;
      HomeMapFocus? result;
      final controls = ConnectionControlsScope.maybeOf(context);
      final action = AtlasSessionAction.maybeOf(context);
      final strings = AppStringsScope.of(context);
      _viewingLiveMap = true;
      try {
        await Navigator.of(context).push<void>(MaterialPageRoute(
            fullscreenDialog: true,
            builder: (route) {
              final closeLabel = text('关闭完整图', 'Close full map');
              const sky = Color(0xffeef7ff);
              final content = Scaffold(
                  key: const Key('atlas-fullscreen'),
                  backgroundColor: sky,
                  appBar: AppBar(
                      automaticallyImplyLeading: false,
                      shape: const Border(),
                      toolbarHeight: 50,
                      titleSpacing: 0,
                      backgroundColor: sky,
                      title: Padding(
                          padding: const EdgeInsets.fromLTRB(6, 1, 20, 1),
                          child: Row(children: [
                            Semantics(
                                identifier:
                                    homeNetworkInspectionCloseSemanticsIdentifier,
                                child: IconButton(
                                    tooltip: closeLabel,
                                    onPressed: () => Navigator.pop(route),
                                    icon: const Icon(Icons.arrow_back_rounded,
                                        color: NetPilotTheme.ink, size: 22))),
                            const SizedBox(width: 6),
                            Expanded(
                                child: Text(text('线路图', 'Route map'),
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: const TextStyle(
                                        color: NetPilotTheme.ink,
                                        fontWeight: FontWeight.w700,
                                        fontSize: 22))),
                            if (action != null)
                              ConstrainedBox(
                                  constraints:
                                      const BoxConstraints(maxWidth: 130),
                                  child: action)
                          ]))),
                  body: SafeArea(
                      child: Column(children: [
                    Expanded(
                        child: LayoutBuilder(
                            builder: (context, box) => SingleChildScrollView(
                                child: AtlasViewport(
                                    height: box.maxHeight,
                                    child: ListenableBuilder(
                                        listenable: _connectionChanges,
                                        builder: (context, _) {
                                          if (!sameSceneOwner() ||
                                              !_hasFreshSnapshot) {
                                            return ExperienceMessage(
                                                icon: Icons.hub_outlined,
                                                title: text('VPN 会话暂不可用',
                                                    'VPN session unavailable'));
                                          }
                                          return _buildTrafficView(
                                              context, _currentProjection,
                                              fullscreen: true,
                                              expandedFilter: selection.filter,
                                              expandedFocus: selection,
                                              onMapClosed: (focus) =>
                                                  result = focus);
                                        }))))),
                    if (controls != null && action == null)
                      Builder(
                          builder: (ctx) => controls(ctx,
                              localOperationInProgress: false, compact: true))
                  ])));
              return AppStringsScope(
                  language: strings.language,
                  desktopPlatform: strings.desktopPlatform,
                  onLanguageChanged: strings.onLanguageChanged,
                  child: controls == null
                      ? content
                      : ConnectionControlsScope(
                          controlsBuilder: controls, child: content));
            }));
        return sameSceneOwner() && _hasFreshSnapshot ? result : null;
      } finally {
        _viewingLiveMap = false;
        if (mounted && !_active) _restart();
      }
    }

    Future<void> showTopology(
        HomeConnectionFilter scope, String? selectedId) async {
      if (_viewingLiveMap || !sameSceneOwner()) return;

      _viewingLiveMap = true;
      try {
        await showHomeNetworkInspectionSheet<void>(
          context,
          constraints: const BoxConstraints(maxWidth: 1060),
          builder: (context) {
            final close = HomeNetworkInspectionCloseButton(
              label: text('关闭完整图', 'Close full map'),
            );
            return SingleChildScrollView(
              padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
              child: ListenableBuilder(
                listenable: _connectionChanges,
                builder: (context, _) {
                  if (!sameSceneOwner() || !_hasFreshSnapshot) {
                    return ExperienceMessage(
                        icon: Icons.hub_outlined,
                        title: text('VPN 会话暂不可用', 'VPN session unavailable'),
                        action: close);
                  }
                  return _buildTrafficView(context, _currentProjection,
                      mapCloseButton: close,
                      expandedFilter: scope,
                      expandedLineId: selectedId);
                },
              ),
            );
          },
        );
      } finally {
        _viewingLiveMap = false;
        if (_onlyRerouted && mounted) setState(() => _onlyRerouted = false);
        if (mounted && !_active) _restart();
      }
    }

    return LayoutBuilder(builder: (context, constraints) {
      if (!widget.liveWorkspace &&
          (constraints.maxWidth < 320 ||
              MediaQuery.textScalerOf(context).scale(1) > 1.3)) {
        return ExperienceMessage(
          icon: Icons.hub_outlined,
          title: _onlyRerouted
              ? text('NetPilot 改选线路的目标有 ${ordered.length} 个',
                  '${ordered.length} recent rerouted destinations')
              : text('本次会话的近期记录有 ${ordered.length} 个目标',
                  '${ordered.length} recent destinations in this session'),
          body: observationNotice,
          action: Wrap(spacing: 8, children: [
            TextButton(
              onPressed: browseLines,
              child: Text(text('浏览线路', 'Browse connections')),
            ),
            if (nodes.isNotEmpty)
              TextButton(
                onPressed: showHomeNodesSheet,
                child: Text(text('浏览节点', 'Browse nodes')),
              ),
            ...reroutedControls,
          ]),
        );
      }
      final mapScope = (
        widget.owner,
        widget.profile?.contentSha256,
        widget.minimumStateVersion.lineage,
        !widget.liveWorkspace && _onlyRerouted,
        expandedFilter,
      );
      AccessPathMap graph(BuildContext context, {Widget? closeButton}) =>
          AccessPathMap(
            liveSession: true,
            liveReadings: _hasFreshSnapshot ? _liveTelemetry : null,
            readPacket: (identity) {
              if (!sameSceneOwner() || !_hasFreshSnapshot) return null;
              final line = targets[identity]!;
              final sample = currentTelemetry()
                      ?.packetSampleFor(line.observation) ??
                  line.transfer
                      ?.packetSampleAt(DateTime.now().millisecondsSinceEpoch);
              return sample == null ? null : (line.id, sample);
            },
            startInOverview: focus == null,
            closeButton: closeButton,
            trafficTotals: (
              connections: connections.length,
              direct: routes.directCount,
              viaNode: routes.viaNodeCount,
              rerouted: scopedMap
                  ? connections
                      .where((l) =>
                          l.observation.routeSource ==
                          RuntimeRouteSource.netpilot)
                      .length
                  : _onlyRerouted
                      ? connections.length
                      : rerouted.length,
            ),
            observationNotice: observationNotice,
            selectionScope: mapScope,
            onOpen: open,
            onCheckLine: check,
            onAdjustRouting: adjust,
            initialTarget: focus?.target ??
                ordered.reduce((a, b) =>
                    _attention(targets[b]!) > _attention(targets[a]!) ? b : a),
            onBrowseRelays: nodes.isEmpty ? null : showHomeNodesSheet,
            onBrowseLines: () => browseMatching(expandedFilter),
            connectionFilter: scopedMap
                ? Wrap(spacing: 8, children: [
                    if (_appFilter case final app?)
                      app.chip(context, clearAppFilter),
                    if (expandedFilter != HomeConnectionFilter.all)
                      Chip(
                          label: Text(
                              expandedFilter == HomeConnectionFilter.rerouted
                                  ? text('NetPilot 选线', 'Rerouted connections')
                                  : text('需关注的连接', 'Connections to check'))),
                  ])
                : reroutedControls.isEmpty
                    ? null
                    : Wrap(spacing: 8, children: reroutedControls),
            relayConnectionCounts: counts,
            lineReadings: (identity) {
              final line = targets[identity]!;
              return homeInlineLineReadings(context, line,
                  traffic: currentTelemetry()?.countersFor(line.observation));
            },
            relayReadout: (id) {
              final node = nodes[id];
              if (node == null) return null;
              return homeInlineNodeReadout(context, nodeInspection(node));
            },
            deviceReadout: (
              title: text('本机', 'This device'),
              subtitle: widget.profile == null
                  ? null
                  : '${text('当前配置', 'Profile')} · '
                      '${profilePresentationName(widget.profile!.sourceName)}',
              facts: [
                text('${connections.length} 条近期线路',
                    '${connections.length} recent connections'),
                text('${ordered.length} 个观测目标',
                    '${ordered.length} observed destinations'),
              ],
            ),
            onOpenDevice: widget.onOpenConfiguration,
            onInspectRelay: (id) {
              if (nodes[id] case final node?) unawaited(inspectNode(node));
            },
            onInspectLine: (identity) => showLine(targets[identity]!),
            routeVisuals: {
              for (final entry in targets.entries)
                entry.key: (
                  relay: relayFor(entry.value),
                  lowerRate:
                      entry.value.transfer?.recentDownloadRateDropped == true,
                ),
            },
            targets: [
              for (final identity in ordered)
                (
                  identity: identity,
                  result: _presentation(context, targets[identity]!)
                ),
            ],
          );
      if (mapCloseButton != null) {
        return graph(context, closeButton: mapCloseButton);
      }
      if (widget.liveWorkspace) {
        return HomeLiveConnections(
          key: ValueKey(mapScope),
          mapLocation: _mapLocation,
          fullscreen: fullscreen,
          initialFilter: expandedFilter,
          initialFocus: expandedFocus,
          onMapClosed: onMapClosed,
          scene: projection.scene,
          desktopOwnerEpoch:
              _hasFreshSnapshot ? widget.desktopOwnerEpoch : null,
          sessionTraffic: _hasFreshSnapshot ? widget.sessionNodeTraffic : null,
          liveTelemetry: _hasFreshSnapshot ? _liveTelemetry : null,
          loadAppIcon: widget.loadAppIcon,
          appFilter: _appFilter,
          onClearAppFilter: clearAppFilter,
          sessionRoutingWins: _routingWins,
          onClearTargetMemory: widget.onClearTargetMemory,
          onRoutingInspectionChanged: _routingInspectionChanged,
          inspectionChanges: _connectionChanges,
          throughput: _hasFreshSnapshot ? _throughput : null,
          pathProbeResult: currentProbe(),
          selectorOverrides: _selectorOverrides,
          liveSelectorGroups: _liveSelectors?.groups ?? const {},
          liveSelectionCurrent: _liveSelectionCurrent,
          selectorsReadOnly: !canSwitchSelector(),
          onSwitchSelector: !canInspectSelectors()
              ? null
              : (node) => unawaited(selectorPicker(node).show(context)),
          probeInProgress: widget.probeInProgress,
          onProbePaths: widget.onProbePaths,
          smartRoutingEnabled: widget.smartRoutingEnabled,
          needsRoutingSetup: _needsRoutingSetup(context),
          guideVisible: HomeRoutingGuideScope.isVisible(context),
          onConfigureAdaptiveRouting: HomeRoutingGuideScope.isVisible(context)
              ? null
              : widget.onConfigureAdaptiveRouting,
          observationNotice: observationNotice,
          reroutedGroups: rerouted.isEmpty
              ? null
              : Wrap(
                  spacing: 6,
                  children: [
                    for (final control in reroutedControls)
                      if (!identical(control, filter)) control,
                  ],
                ),
          onInspectNode: (node) => unawaited(inspectNode(node)),
          onInspectLine: (line) => unawaited(browseLines(initialLine: line)),
          onBrowseNodes: showHomeNodesSheet,
          onBrowseLines: browseLines,
          onOpenTarget: widget.onOpenWorkspaceTarget ?? open,
          onOpenProfile: widget.onOpenConfiguration,
          onCheck: check,
          onAdjustRouting: adjust,
          onBrowseFiltered: browseMatching,
          onExpandSelection: expand,
          onOpenMap: () => showTopology(HomeConnectionFilter.all, null),
        );
      }
      final motion = ExperienceMotion.inspection(context);
      return TweenAnimationBuilder<double>(
        key: ValueKey(mapScope),
        tween: Tween(begin: motion == Duration.zero ? 1 : .88, end: 1),
        duration: motion,
        curve: ExperienceMotion.curve,
        child: widget.sessionNodeTraffic == null
            ? graph(context)
            : ListenableBuilder(
                listenable: widget.sessionNodeTraffic!,
                builder: (context, _) => graph(context)),
        builder: (context, opacity, child) =>
            Opacity(opacity: opacity, child: child),
      );
    });
  }

  int _attention(HomeNetworkConnection line) {
    if (line.quality == HomeNetworkConnectionQuality.needsAttention) return 3;
    if (line.transfer?.recentDownloadRateDropped == true) return 2;
    return line.observation.active ? 1 : 0;
  }

  Future<R?> _choose<R extends Object, T extends R>({
    required String title,
    required String closeLabel,
    required String searchLabel,
    required List<T> items,
    List<T> Function()? liveItems,
    _CloseAllConnections? Function()? closeAllAction,
    int Function()? searchRevision,
    Widget? Function(BuildContext)? listTools,
    required IconData icon,
    required String Function(T) name,
    required String Function(T) searchPath,
    required ({String label, bool technical}) Function(T) tag,
    String Function(T)? description,
    String Function(T)? count,
    Widget? Function(T)? badge,
    T? initialSelection,
    Object Function(T)? itemIdentity,
    Widget Function(BuildContext, T, bool inPane, VoidCallback? onBack)?
        detailPane,
    Widget? Function(T, VoidCallback)? supplementary,
    Widget Function(T, VoidCallback)? memberPicker,
    Listenable? changes,
    String? Function()? unavailable,
    bool monospaceName = false,
  }) {
    final hasConnectionControls =
        ConnectionControlsScope.maybeOf(context) != null;
    return showHomeNetworkInspectionSheet<R>(
      context,
      waitForDismissal: listTools != null,
      constraints:
          detailPane == null ? null : const BoxConstraints(maxWidth: 1060),
      builder: (context) {
        Widget choices() => Padding(
              padding: EdgeInsets.only(
                  bottom: hasConnectionControls
                      ? 0
                      : MediaQuery.viewInsetsOf(context).bottom),
              child: _HomeNetworkChoices<T>(
                title: title,
                closeLabel: closeLabel,
                searchLabel: searchLabel,
                icon: icon,
                items: liveItems?.call() ?? items,
                closeAllAction: closeAllAction,
                searchRevision: searchRevision?.call(),
                listTools: listTools?.call(context),
                name: name,
                description: description,
                searchPath: searchPath,
                tag: tag,
                count: count,
                badge: badge,
                initialSelection: initialSelection,
                itemIdentity: itemIdentity,
                detailPane: detailPane,
                supplementary: supplementary,
                memberPicker: memberPicker,
                monospaceName: monospaceName,
                unavailable: unavailable?.call(),
              ),
            );
        return changes == null || !mounted
            ? choices()
            : ListenableBuilder(
                listenable: changes, builder: (context, _) => choices());
      },
    );
  }

  TargetRecentPresentation _presentation(
      BuildContext context, HomeNetworkConnection line) {
    final path = homeNetworkPath(context, line);
    final (category, icon) = switch (line.quality) {
      HomeNetworkConnectionQuality.needsAttention => (
          TargetResultCategory.needsAttention,
          Icons.error_outline
        ),
      HomeNetworkConnectionQuality.twoWay => (
          TargetResultCategory.checkPassed,
          Icons.swap_vert_rounded
        ),
      HomeNetworkConnectionQuality.unconfirmed => (
          TargetResultCategory.unconfirmed,
          Icons.info_outline
        ),
    };
    return TargetRecentPresentation(
        homeNetworkConnectionState(context, line), category, icon,
        path: path.isEmpty ? null : path,
        routeSource: line.observation.routeSource);
  }
}

bool _sameRows<T>(List<T> a, List<T> b, bool Function(T, T) same) {
  if (identical(a, b)) return true;
  if (a.length != b.length) return false;
  for (var i = 0; i < a.length; i++) {
    if (!identical(a[i], b[i]) && !same(a[i], b[i])) return false;
  }
  return true;
}

bool _sameObservation(RuntimeObservationView a, RuntimeObservationView b) {
  final p = a.provenance, q = b.provenance;
  final d = a.routeDecision, e = b.routeDecision;
  final t = a.transfer, u = b.transfer;
  return a.id == b.id &&
      a.profileId == b.profileId &&
      a.state == b.state &&
      a.network == b.network &&
      a.host == b.host &&
      a.destination == b.destination &&
      a.rule == b.rule &&
      a.outbound == b.outbound &&
      a.outboundType == b.outboundType &&
      a.uploadBytes == b.uploadBytes &&
      a.downloadBytes == b.downloadBytes &&
      a.createdAt == b.createdAt &&
      a.observedAt == b.observedAt &&
      a.closedAt == b.closedAt &&
      a.suspect == b.suspect &&
      a.reason == b.reason &&
      a.routeSource == b.routeSource &&
      listEquals(a.chain, b.chain) &&
      p?.profileId == q?.profileId &&
      p?.tunnelSession == q?.tunnelSession &&
      p?.tunnelArtifact == q?.tunnelArtifact &&
      p?.producerKind == q?.producerKind &&
      p?.producerOpaqueId == q?.producerOpaqueId &&
      p?.producerGeneration == q?.producerGeneration &&
      d?.originalAdapter == e?.originalAdapter &&
      d?.originalLeaf == e?.originalLeaf &&
      d?.reason == e?.reason &&
      d?.grantSha256 == e?.grantSha256 &&
      t?.nativeOwnerEpoch == u?.nativeOwnerEpoch &&
      t?.attemptId == u?.attemptId &&
      (t == null ||
          u != null &&
              _sameRows(
                  t.windows,
                  u.windows,
                  (x, y) =>
                      x.sequence == y.sequence &&
                      x.startedUnixNs == y.startedUnixNs &&
                      x.observedUnixNs == y.observedUnixNs &&
                      x.elapsedNs == y.elapsedNs &&
                      x.uploadStartBytes == y.uploadStartBytes &&
                      x.uploadEndBytes == y.uploadEndBytes &&
                      x.downloadStartBytes == y.downloadStartBytes &&
                      x.downloadEndBytes == y.downloadEndBytes &&
                      x.terminal == y.terminal));
}

class _HomeNetworkChoices<T> extends StatefulWidget {
  const _HomeNetworkChoices({
    required this.title,
    required this.closeLabel,
    required this.searchLabel,
    required this.icon,
    required this.items,
    this.closeAllAction,
    this.searchRevision,
    this.listTools,
    required this.name,
    required this.searchPath,
    required this.tag,
    required this.monospaceName,
    this.count,
    this.badge,
    this.initialSelection,
    this.itemIdentity,
    this.detailPane,
    this.description,
    this.supplementary,
    this.memberPicker,
    this.unavailable,
  });

  final String title, closeLabel, searchLabel;
  final IconData icon;
  final List<T> items;
  final _CloseAllConnections? Function()? closeAllAction;
  final int? searchRevision;
  final Widget? listTools;
  final String Function(T) name, searchPath;
  final ({String label, bool technical}) Function(T) tag;
  final String Function(T)? description, count;
  final Widget? Function(T)? badge;
  final T? initialSelection;
  final Object Function(T)? itemIdentity;
  final Widget Function(BuildContext, T, bool inPane, VoidCallback? onBack)?
      detailPane;
  final Widget? Function(T, VoidCallback)? supplementary;
  final Widget Function(T, VoidCallback)? memberPicker;
  final String? unavailable;
  final bool monospaceName;

  @override
  State<_HomeNetworkChoices<T>> createState() => _HomeNetworkChoicesState<T>();
}

enum _CloseAllPhase { idle, confirming, closing }

class _HomeNetworkChoicesState<T> extends State<_HomeNetworkChoices<T>> {
  final _search = TextEditingController();
  final _searchField = GlobalKey();
  final _listKey = GlobalKey();
  final _scroll = ScrollController();
  final _inventoryFocus = FocusScopeNode();
  FocusNode? _returnFocus;
  Widget? _picker;
  (List<T>, String, AppLanguage, int?)? _filterKey;
  late List<T> _filtered;
  _CloseAllPhase _closePhase = _CloseAllPhase.idle;
  bool _selectionRemoved = false;
  late bool _detailOpened = widget.initialSelection != null;
  late Object? _selectedIdentity =
      switch (widget.initialSelection ?? widget.items.firstOrNull) {
    final initial? => _identity(initial),
    null => null,
  };

  Object? _identity(T item) => widget.itemIdentity?.call(item) ?? item;

  @override
  void didUpdateWidget(_HomeNetworkChoices<T> oldWidget) {
    super.didUpdateWidget(oldWidget);
    _clearMissingSelection();
  }

  bool _matches(T item, String query) {
    if (query.isEmpty || widget.name(item).toLowerCase().contains(query)) {
      return true;
    }
    final path = widget.searchPath(item).toLowerCase();
    if (path.contains(query)) return true;
    // A live connection may be identified by several fields, e.g. a
    // destination fragment and a protocol. Keep literal node search intact.
    if (widget.detailPane == null || !query.contains(' ')) return false;
    final name = widget.name(item).toLowerCase();
    return query
        .split(' ')
        .every((term) => name.contains(term) || path.contains(term));
  }

  void _clearMissingSelection() {
    final query = _search.text.trim().toLowerCase();
    if (_selectedIdentity != null &&
        (widget.unavailable != null ||
            !widget.items.any((item) =>
                _identity(item) == _selectedIdentity &&
                _matches(item, query)))) {
      _selectionRemoved = true;
      _selectedIdentity = null;
      _detailOpened = false;
    }
  }

  void _searchChanged() {
    setState(() {
      _clearMissingSelection();
      _selectionRemoved = false;
    });
  }

  void _clearSearch() {
    _search.clear();
    _searchChanged();
  }

  Widget _selectionPrompt(
      BuildContext context, List<T> matches, ValueChanged<T> select) {
    final zh = context.t.isZh;
    final searching = _search.text.trim().isNotEmpty;
    final count = matches.length;
    final message = switch (count) {
      0 when searching => zh ? '试试其他关键词' : 'Try a different search',
      _ when _selectionRemoved => zh
          ? '该连接已结束或不在当前筛选中'
          : 'This connection ended or is outside the current filter',
      0 => zh ? '有新记录后可在这里查看详情' : 'Connection details will appear here',
      _ when !searching =>
        zh ? '选择左侧的线路查看详情' : 'Choose a connection on the left',
      _ => zh
          ? '找到 $count 条线路'
          : count == 1
              ? '1 matching connection'
              : '$count matching connections',
    };
    return Center(
      child: SingleChildScrollView(
        primary: false,
        padding: const EdgeInsets.all(12),
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Icon(
              matches.isEmpty ? Icons.search_off_rounded : Icons.route_outlined,
              color: Theme.of(context).colorScheme.primary,
              size: 28),
          const SizedBox(height: 10),
          Text(message,
              textAlign: TextAlign.center,
              style: Theme.of(context).textTheme.titleSmall),
          if (matches.isNotEmpty) ...[
            const SizedBox(height: 12),
            // Never rebind a close or routing action to another live result.
            // A changed first row also invalidates a tap still in progress.
            FilledButton.tonalIcon(
              key:
                  ValueKey(('open-first-connection', _identity(matches.first))),
              onPressed: () {
                if (_scroll.hasClients) {
                  _scroll.jumpTo(_scroll.position.minScrollExtent);
                }
                select(matches.first);
              },
              icon: const Icon(Icons.arrow_forward_rounded, size: 18),
              label: Text(zh ? '查看首条结果' : 'View first result'),
            ),
          ] else if (searching)
            TextButton(
                onPressed: _clearSearch,
                child: Text(zh ? '清空搜索' : 'Clear search')),
        ]),
      ),
    );
  }

  void _openPicker(T item) {
    final builder = widget.memberPicker;
    if (builder == null) return;
    _returnFocus =
        _inventoryFocus.hasFocus ? FocusManager.instance.primaryFocus : null;
    _inventoryFocus.unfocus();
    setState(() => _picker = builder(item, _backToInventory));
  }

  Future<void> _closeAll(
      BuildContext context, _CloseAllConnections close) async {
    if (_closePhase != _CloseAllPhase.idle) return;
    final selected = _selectedIdentity;
    setState(() => _closePhase = _CloseAllPhase.confirming);
    final closed = await confirmCloseAllLiveConnections(context, () {
      setState(() => _closePhase = _CloseAllPhase.closing);
      return close();
    });
    if (!mounted) return;
    setState(() {
      _closePhase = _CloseAllPhase.idle;
      if (closed && _selectedIdentity == selected) {
        _selectionRemoved = true;
        _selectedIdentity = null;
        _detailOpened = false;
      }
    });
  }

  void _backToInventory() {
    setState(() {
      _picker = null;
      _detailOpened = false;
    });
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || _picker != null) return;
      final focus = _returnFocus;
      if (focus != null && focus.context != null && focus.canRequestFocus) {
        focus.requestFocus();
      } else {
        _inventoryFocus.requestFocus();
      }
    });
  }

  @override
  void dispose() {
    _scroll.dispose();
    _inventoryFocus.dispose();
    _search.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => LayoutBuilder(builder: _buildSheet);

  Widget _buildSheet(BuildContext context, BoxConstraints constraints) {
    final query = _search.text.trim().toLowerCase();
    final key =
        (widget.items, query, context.appLanguage, widget.searchRevision);
    if (_filterKey != key) {
      _filterKey = key;
      _filtered = query.isEmpty
          ? widget.items
          : widget.items
              .where((item) => _matches(item, query))
              .toList(growable: false);
    }
    final matches = widget.unavailable == null ? _filtered : <T>[];
    final zh = context.t.isZh;
    final pane = widget.detailPane;
    final split = pane != null &&
        constraints.maxWidth >= 760 &&
        MediaQuery.textScalerOf(context).scale(1) <= 1.3;
    final selection = matches
        .where((item) => _identity(item) == _selectedIdentity)
        .firstOrNull;
    final detail = !split && _detailOpened && pane != null && selection != null
        ? SafeArea(
            top: false,
            child: SizedBox(
              height: MediaQuery.sizeOf(context).height * .72,
              child: pane(context, selection, false, _backToInventory),
            ),
          )
        : null;
    void select(T item) {
      FocusScope.of(context).unfocus();
      if (pane != null) {
        setState(() {
          _selectedIdentity = _identity(item);
          _selectionRemoved = false;
          _detailOpened = true;
        });
      } else {
        Navigator.of(context).pop(item);
      }
    }

    final search = Padding(
      padding: const EdgeInsets.only(top: 4, bottom: 12),
      child: Semantics(
        key: _searchField,
        identifier: 'netpilot.home.network_choices.search',
        child: TextField(
          controller: _search,
          enabled: widget.unavailable == null,
          textInputAction: TextInputAction.search,
          enableIMEPersonalizedLearning: false,
          autocorrect: false,
          enableSuggestions: false,
          decoration: InputDecoration(
            isDense: true,
            labelText: widget.searchLabel,
            prefixIcon: const Icon(Icons.search, size: 20),
            suffixIcon: _search.text.isEmpty
                ? null
                : IconButton(
                    tooltip: zh ? '清空搜索' : 'Clear search',
                    icon: const Icon(Icons.cancel_outlined),
                    onPressed: _clearSearch,
                  ),
          ),
          onChanged: (_) => _searchChanged(),
          onSubmitted: (_) {
            if (!split && matches.length == 1) select(matches.single);
          },
        ),
      ),
    );
    Widget withFeedback(Widget body) => widget.closeAllAction == null
        ? body
        : ScaffoldMessenger(
            child: Scaffold(
                backgroundColor: Colors.transparent,
                resizeToAvoidBottomInset: false,
                body: body));
    final inventory = SafeArea(
      top: false,
      child: SizedBox(
        height: MediaQuery.sizeOf(context).height * .65,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
          child: withFeedback(LayoutBuilder(builder: (context, box) {
            // The native operation always closes the entire VPN session's
            // active sockets. Never offer it as a search-result action.
            final close = query.isEmpty ? widget.closeAllAction?.call() : null;
            final header = HomeNetworkInspectionHeader(
                icon: widget.icon,
                title: widget.title,
                titleMaxLines: 2,
                trailingAction: close == null
                    ? null
                    : TextButton(
                        key: const Key('live-connections-close-all'),
                        onPressed: _closePhase != _CloseAllPhase.idle
                            ? null
                            : () => _closeAll(context, close),
                        child: Text(_closePhase == _CloseAllPhase.closing
                            ? (zh ? '正在断开…' : 'Closing…')
                            : (zh ? '全部断开' : 'Close all'))),
                closeLabel: widget.closeLabel);
            final fixedSearch = box.maxHeight >=
                180 * MediaQuery.textScalerOf(context).scale(1);
            final list = Column(
                key: _listKey,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (fixedSearch) ...[
                    if (!split) header,
                    search,
                  ],
                  Expanded(
                    child: CustomScrollView(
                      controller: _scroll,
                      keyboardDismissBehavior:
                          ScrollViewKeyboardDismissBehavior.onDrag,
                      slivers: [
                        if (!fixedSearch) ...[
                          if (!split) SliverToBoxAdapter(child: header),
                          SliverToBoxAdapter(child: search),
                        ],
                        if (widget.listTools case final tools?)
                          SliverToBoxAdapter(child: tools),
                        if (matches.isEmpty)
                          SliverToBoxAdapter(
                            child: Padding(
                              padding: const EdgeInsets.all(12),
                              child: Text(widget.unavailable ??
                                  (pane != null && query.isEmpty
                                      ? (zh
                                          ? '暂无近期线路'
                                          : 'No recent connections')
                                      : (zh
                                          ? '没有匹配的记录'
                                          : 'No matching records'))),
                            ),
                          ),
                        SliverList.builder(
                          itemCount: matches.length,
                          itemBuilder: (context, index) {
                            final item = matches[index];
                            final tag = widget.tag(item);
                            return Padding(
                              // Discard a pointer-down when live refresh puts a
                              // different connection under the user's finger.
                              key: pane == null
                                  ? null
                                  : ValueKey(_identity(item)),
                              padding: const EdgeInsets.only(bottom: 6),
                              child: ExperienceSection(
                                radius: NetPilotRadii.hero,
                                child: ExperienceTactile(
                                  child: ListTile(
                                    selected: split && item == selection,
                                    selectedTileColor: NetPilotTheme.graphBlue,
                                    title: Text(widget.name(item),
                                        style: Theme.of(context)
                                            .textTheme
                                            .titleSmall
                                            ?.copyWith(
                                                fontFamily: widget.monospaceName
                                                    ? 'monospace'
                                                    : null)),
                                    subtitle: Padding(
                                      padding: const EdgeInsets.only(top: 4),
                                      child: Column(
                                        crossAxisAlignment:
                                            CrossAxisAlignment.start,
                                        children: [
                                          Wrap(
                                              spacing: 5,
                                              runSpacing: 4,
                                              children: [
                                                ExperienceStatusPill(
                                                  label: tag.label,
                                                  tone: ExperienceTone.action,
                                                  monospace: tag.technical,
                                                ),
                                                if (widget.count?.call(item)
                                                    case final count?)
                                                  ExperienceStatusPill(
                                                      label: count,
                                                      maxLines: 2),
                                                if (widget.badge?.call(item)
                                                    case final badge?)
                                                  badge,
                                              ]),
                                          if (widget.description?.call(item)
                                              case final description?)
                                            Padding(
                                              padding:
                                                  const EdgeInsets.only(top: 3),
                                              child: Text(description),
                                            ),
                                          if (widget.supplementary?.call(
                                                  item, () => _openPicker(item))
                                              case final details?)
                                            Padding(
                                              padding:
                                                  const EdgeInsets.only(top: 6),
                                              child: details,
                                            ),
                                        ],
                                      ),
                                    ),
                                    trailing:
                                        const Icon(Icons.chevron_right_rounded),
                                    onTap: () => select(item),
                                  ),
                                ),
                              ),
                            );
                          },
                        ),
                      ],
                    ),
                  ),
                ]);
            if (!split) return list;
            return Column(
              children: [
                header,
                const SizedBox(height: 8),
                Expanded(
                  child: Row(
                    key: const Key('live-connection-master-detail'),
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Expanded(flex: 5, child: list),
                      const VerticalDivider(width: 20),
                      Expanded(
                          flex: 6,
                          child: selection == null
                              ? _selectionPrompt(context, matches, select)
                              : pane(context, selection, true, null)),
                    ],
                  ),
                ),
              ],
            );
          })),
        ),
      ),
    );
    final secondary = _picker ?? detail;
    final keyboardVisible = MediaQuery.viewInsetsOf(context).bottom > 0;
    return PopScope<Object?>(
      canPop: !keyboardVisible && secondary == null,
      onPopInvokedWithResult: (popped, _) {
        if (popped) return;
        if (keyboardVisible) {
          FocusManager.instance.primaryFocus?.unfocus();
        } else if (secondary != null) {
          _backToInventory();
        }
      },
      child: ExperienceViewTransition(
          position: secondary == null ? 0 : 1,
          child: Stack(alignment: Alignment.topCenter, children: [
            Offstage(
              offstage: secondary != null,
              child: FocusScope(
                  node: _inventoryFocus,
                  canRequestFocus: secondary == null,
                  descendantsAreFocusable: secondary == null,
                  descendantsAreTraversable: secondary == null,
                  child:
                      TickerMode(enabled: secondary == null, child: inventory)),
            ),
            if (secondary != null) secondary,
          ])),
    );
  }
}
