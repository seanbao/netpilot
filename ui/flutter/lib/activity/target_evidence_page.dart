import 'dart:async';

import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../bridge/control_v1_errors.dart';
import '../bridge/models.dart';
import '../bridge/control_v1_enhancement_grants.dart';
import '../rules/ordinary_traffic_scope.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'activity_observation_projection.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/target_verification_models.dart';
import '../bridge/temporary_target_route_models.dart';
import '../bridge/scoped_temporary_target_authorization.dart';
import 'access_path_map.dart';
import 'target_address_input.dart';
import 'target_verification_page.dart';
import '../design/atlas_sections.dart';
import '../design/target_brand.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../design/foldable_workspace.dart';
import 'target_details_page.dart';
import 'target_recent_result.dart';
import 'target_record_filters.dart';
import 'target_evidence_presentation.dart';
import 'target_operation_coordinator.dart';
import 'target_operation_pending_card.dart';

/// The shell keeps all three tabs mounted. Only the visible Access tab may
/// consume Back, and child routes always get first refusal from Navigator.
class AccessNavigation {
  _TargetEvidencePageState? _active;
  bool closeCurrentView() => _active?._closeCurrentView() ?? false;
}

/// Displays one frozen Core snapshot, with explicit pagination and owner fences.
class TargetEvidencePage extends StatefulWidget {
  const TargetEvidencePage(
      {super.key,
      required this.client,
      required this.profile,
      required this.onOpenDiagnostics,
      required this.onOpenConfiguration,
      required this.connectionControlsBuilder,
      this.onOpenDnsDiagnostics,
      this.navigation,
      this.onOpenDetailDiagnostics,
      this.resolveOwnerPackage,
      this.onOpenAppScope,
      this.authority,
      this.targetOperations,
      this.onOpenEnhancementGrant,
      this.onAdjustRouting,
      this.dailyRoutingClient,
      this.onOpenDailyRule,
      this.verificationClient,
      this.temporaryClient,
      this.loadTemporaryAuthoritySource,
      this.configurationRevision = '',
      this.refreshRevision = 0,
      this.initialSearch = '',
      this.initialFocusedTarget,
      this.inlineDetails = false,
      this.sessionRouteHistory,
      this.preferRecentProblems = false,
      this.spatialByDefault = false,
      this.onSpatialChanged,
      this.browseStorage,
      this.nowUnixMs,
      this.tunnelStatus,
      this.readDailyTunnelStatus,
      this.isCurrentOwner});
  final TargetEvidenceClientPort? client;
  final ProfileView? profile;
  final VoidCallback onOpenDiagnostics, onOpenConfiguration;
  final ValueChanged<String>? onOpenDnsDiagnostics;
  final AccessNavigation? navigation;
  final VoidCallback? onOpenDetailDiagnostics;
  final Future<String?> Function(OrdinaryTargetObservationView)?
      resolveOwnerPackage;
  final ValueChanged<String>? onOpenAppScope;
  final ConnectionControlsBuilder connectionControlsBuilder;
  final Listenable? authority;
  final TargetOperationCoordinator? targetOperations;
  final ValueChanged<TargetIdentityView>? onOpenEnhancementGrant;
  final ValueChanged<TargetIdentityView>? onAdjustRouting;
  final EnhancementGrantClientPort? dailyRoutingClient;
  final ValueChanged<DailyRuleHint>? onOpenDailyRule;
  final TargetVerificationClientPort? verificationClient;
  final TemporaryTargetRouteClientPort? temporaryClient;
  final TemporaryTargetAuthoritySource? loadTemporaryAuthoritySource;
  final String configurationRevision;
  final int refreshRevision;
  final String initialSearch;
  final TargetIdentityView? initialFocusedTarget;
  final bool inlineDetails;
  final Widget? sessionRouteHistory;
  final bool preferRecentProblems;
  final bool spatialByDefault;
  final ValueChanged<bool>? onSpatialChanged;

  /// RAM-only conditions owned by the current primary task, not Core evidence.
  final PageStorageBucket? browseStorage;
  final int? nowUnixMs;

  /// Null while the Host tunnel authority is unavailable or being refreshed.
  final TunnelStatusView? tunnelStatus;
  final TunnelStatusView? Function()? readDailyTunnelStatus;
  final bool Function(
          String profileId, String contentSha256, String configurationRevision)?
      isCurrentOwner;

  static bool supportsInlineDetail(BuildContext context, double paneWidth) =>
      paneWidth >= 760 &&
      MediaQuery.textScalerOf(context).scale(1) <= 1.3 &&
      !FoldableWorkspace.hasCompanionOf(context);

  @override
  State<TargetEvidencePage> createState() => _TargetEvidencePageState();
}

typedef _TargetBrowseConditions = ({
  String search,
  String protocol,
  ObservedPathKind? path,
  TargetResultCategory? result,
  bool expanded,
  bool preferRecentProblems,
  bool spatial,
});

enum _TargetReadFailure {
  read,
  continuation,
  cursorUnavailable;

  bool get requiresFirstPage => this != continuation;
}

typedef _TargetReadIssue = ({_TargetReadFailure failure, Object cause});

class _TargetEvidencePageState extends State<TargetEvidencePage> {
  TargetEvidencePageView? _page;
  List<TargetEvidenceItemView> _items = const [];
  EnhancementTargetCachePage? _scopedPage;
  List<pb.RuntimeEnhancementTargetCacheEntry> _scopedEntries = const [];
  _TargetReadIssue? _ordinaryError, _scopedError;
  ({Object key, ActivityObservationProjection value})? _observationsCache;
  EnhancementTargetCacheClientPort? get _scopedClient =>
      widget.targetOperations?.enhancementCacheClient;
  ActivityObservationProjection get _observations {
    final key = (
      _page,
      _items,
      _scopedPage,
      _scopedEntries,
      _ordinaryError?.cause,
      _scopedError?.cause,
    );
    final cached = _observationsCache;
    if (cached != null && cached.key == key) return cached.value;

    final value = ActivityObservationProjection.fromLoaded(
        ordinaryPage: _page,
        ordinaryItems: _items,
        scopedPage: _scopedPage,
        scopedEntries: _scopedEntries,
        ordinaryError: _ordinaryError?.cause,
        scopedError: _scopedError?.cause);
    _observationsCache = (key: key, value: value);
    return value;
  }

  bool get _allSourcesComplete =>
      (widget.client == null || _page?.complete == true) &&
      (_scopedClient == null || _scopedPage?.complete == true);
  bool get _hasMore =>
      _page?.complete == false || _scopedPage?.complete == false;
  bool get _canContinueOrdinary =>
      _page?.complete == false &&
      _ordinaryError?.failure.requiresFirstPage != true;
  bool get _canContinueScoped =>
      _scopedPage?.complete == false &&
      _scopedError?.failure.requiresFirstPage != true;
  bool get _canContinue => _canContinueOrdinary || _canContinueScoped;
  bool _loading = false, _loadingMore = false, _refreshing = false;
  _TargetReadFailure? get _failure {
    final ordinary = _ordinaryError?.failure;
    final scoped = _scopedError?.failure;
    if (ordinary == _TargetReadFailure.cursorUnavailable ||
        scoped == _TargetReadFailure.cursorUnavailable) {
      return _TargetReadFailure.cursorUnavailable;
    }
    if (ordinary == _TargetReadFailure.read ||
        scoped == _TargetReadFailure.read) {
      return _TargetReadFailure.read;
    }
    return ordinary ?? scoped;
  }

  String _search = '', _protocol = '';
  ObservedPathKind? _path;
  TargetResultCategory? _resultFilter;
  bool _filtersExpanded = false;
  bool _preferRecentProblems = false;
  bool _spatial = false;
  bool _inspecting = false;
  bool _mapVisible = false;

  void _closeDetail() {
    FocusManager.instance.primaryFocus?.unfocus();
    setState(() {
      _selectedTarget = null;
      _requestedDetail = false;
    });
  }

  bool _closeCurrentView() {
    if (_mapVisible) {
      unawaited(_selectSpatialView(false));
      return true;
    }
    if (!_inspecting ||
        _ownsPendingSelection(
            widget.targetOperations, widget.profile?.id, _selectedTarget)) {
      return false;
    }
    _closeDetail();
    return true;
  }

  bool _scrollingToMap = false;
  int _spatialChange = 0;
  TargetIdentityView? _selectedTarget;
  // Keep an explicitly opened detail if fresh records move it outside the
  // loaded pages. Changing the browse conditions releases that selection.
  bool _requestedDetail = false;
  final _searchInput = TextEditingController();
  final _searchFocus = FocusNode(debugLabel: 'Access record search');
  final _scroll = ScrollController();
  int _generation = 0;
  CoreStateVersionView? _minimumVersion;
  TargetAddressFilterView? _addressFilter;
  Timer? _searchDebounce;
  late final VoidCallback _stopResume;
  bool _openingVerification = false;

  bool get _supportsAddressLookup =>
      (widget.client == null ||
          widget.client is TargetEvidenceAddressClientPort) &&
      (_scopedClient == null ||
          _scopedClient is EnhancementTargetCacheAddressClientPort);

  TargetAddressFilterView? _parseAddressFilter() {
    if (!_supportsAddressLookup) return null;
    final address = TargetAddressInput.parse(_search);
    // Submitting a keyword (e.g. "tcp" or a node name) must not replace
    // the visible matches with an exact host lookup. A port or URL still
    // distinguishes an explicit single-label endpoint from a keyword.
    if (address == null ||
        address.kind == 'domain' &&
            address.port == null &&
            !address.host.contains('.')) {
      return null;
    }
    return (kind: address.kind, value: address.host, port: address.port ?? 0);
  }

  @override
  void initState() {
    super.initState();
    widget.navigation?._active = this;
    _stopResume = observeHistoryResume(context, () {
      if (!_loading &&
          !_loadingMore &&
          !_refreshing &&
          _searchDebounce?.isActive != true &&
          !_ownsPendingSelection(
              widget.targetOperations, widget.profile?.id, _selectedTarget)) {
        unawaited(_load(silent: true));
      }
    });
    widget.targetOperations?.addListener(_operationChanged);
    _resetBrowseConditions();
    _load();
  }

  void _resetBrowseConditions() {
    _spatialChange++;
    _scrollingToMap = false;
    _selectedTarget = widget.initialFocusedTarget;
    _requestedDetail = _selectedTarget != null;
    _search = widget.initialSearch;
    _protocol = _selectedTarget?.protocol ?? '';
    _path = null;
    _resultFilter = null;
    _filtersExpanded = false;
    _preferRecentProblems = !_requestedDetail && widget.preferRecentProblems;
    _spatial = !_requestedDetail && widget.spatialByDefault;
    if (widget.profile != null && _search.isEmpty && !_requestedDetail) {
      final saved = widget.browseStorage
          ?.readState(context, identifier: _browseIdentifier);
      if (saved is _TargetBrowseConditions) {
        _search = saved.search;
        _protocol = saved.protocol;
        _path = saved.path;
        _resultFilter = saved.result;
        _filtersExpanded = saved.expanded;
        _preferRecentProblems = saved.preferRecentProblems;
        _spatial = saved.spatial;
      }
    }
    _searchInput.text = _search;
    _addressFilter = _parseAddressFilter();
  }

  void _operationChanged() => setState(() {});

  @override
  void didUpdateWidget(TargetEvidencePage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.navigation != oldWidget.navigation) {
      if (oldWidget.navigation?._active == this) {
        oldWidget.navigation?._active = null;
      }
      widget.navigation?._active = this;
    }
    if (widget.targetOperations != oldWidget.targetOperations) {
      oldWidget.targetOperations?.removeListener(_operationChanged);
      widget.targetOperations?.addListener(_operationChanged);
    }
    if (oldWidget.initialFocusedTarget != widget.initialFocusedTarget ||
        oldWidget.browseStorage != widget.browseStorage ||
        oldWidget.client != widget.client ||
        oldWidget.targetOperations?.enhancementCacheClient != _scopedClient ||
        oldWidget.configurationRevision != widget.configurationRevision ||
        oldWidget.profile?.id != widget.profile?.id ||
        oldWidget.profile?.contentSha256 != widget.profile?.contentSha256) {
      _minimumVersion = null;
      _page = null;
      _items = const [];
      _scopedPage = null;
      _scopedEntries = const [];
      _ordinaryError = _scopedError = null;
      _resetBrowseConditions();
      _load();
    } else if (oldWidget.refreshRevision != widget.refreshRevision) {
      _load(silent: true);
    }
  }

  Object get _browseIdentifier => (
        'netpilot.activity.browse',
        widget.client,
        widget.profile?.id,
        widget.profile?.contentSha256,
        widget.configurationRevision,
      );

  void _changeBrowseConditions(VoidCallback change) {
    final previousSearch = _search;
    setState(() {
      _requestedDetail = false;
      _preferRecentProblems = false;
      change();
    });
    _rememberBrowseConditions();
    if (previousSearch != _search) {
      _changeAddressFilter(_parseAddressFilter());
    }
  }

  void _changeAddressFilter(TargetAddressFilterView? address,
      {bool immediate = false}) {
    if (address == _addressFilter) {
      if (immediate &&
          address != null &&
          (_searchDebounce?.isActive == true ||
              _failure?.requiresFirstPage == true)) {
        _load();
      }
      return;
    }
    // Shut out every outstanding read before showing the new address scope.
    _searchDebounce?.cancel();
    _generation++;
    setState(() {
      _addressFilter = address;
      _page = null;
      _items = const [];
      _scopedPage = null;
      _scopedEntries = const [];
      _ordinaryError = _scopedError = null;
      _loading = true;
      _loadingMore = false;
    });
    if (address == null || immediate) {
      _load();
    } else {
      _searchDebounce = Timer(const Duration(milliseconds: 300), _load);
    }
  }

  Future<void> _selectSpatialView(bool spatial) async {
    FocusManager.instance.primaryFocus?.unfocus();
    if (spatial == _spatial) return;
    final change = ++_spatialChange;
    final duration = ExperienceMotion.transition(context);
    final returnToTop = spatial && _scroll.hasClients && _scroll.offset > 0;
    if (_scrollingToMap && _scroll.hasClients) _scroll.jumpTo(_scroll.offset);
    if (returnToTop && duration == Duration.zero) _scroll.jumpTo(0);
    setState(() {
      _requestedDetail = false;
      _spatial = spatial;
      _scrollingToMap = returnToTop && duration != Duration.zero;
    });
    _rememberBrowseConditions();
    widget.onSpatialChanged?.call(spatial);
    if (_scrollingToMap) {
      // Keep the longer list laid out until it reaches the map's origin.
      await _scroll.animateTo(0,
          duration: duration, curve: ExperienceMotion.curve);
      if (!mounted || change != _spatialChange) return;
      final interrupted = _scroll.hasClients && _scroll.offset > 0;
      setState(() {
        _scrollingToMap = false;
        _spatial = !interrupted;
      });
      if (interrupted) {
        _rememberBrowseConditions();
        widget.onSpatialChanged?.call(false);
      }
    }
  }

  void _rememberBrowseConditions() {
    if (widget.profile == null) return;
    widget.browseStorage?.writeState(
        context,
        (
          search: _search,
          protocol: _protocol,
          path: _path,
          result: _resultFilter,
          expanded: _filtersExpanded,
          preferRecentProblems: _preferRecentProblems,
          spatial: _spatial,
        ),
        identifier: _browseIdentifier);
  }

  void _clearSearch() => _changeBrowseConditions(() {
        _searchInput.clear();
        _search = '';
      });

  void _setFiltersExpanded(bool expanded) {
    FocusManager.instance.primaryFocus?.unfocus();
    setState(() => _filtersExpanded = expanded);
    _rememberBrowseConditions();
  }

  // The path counts already reflect the search and protocol. "All" should
  // yield exactly that count, even after selecting "Needs attention".
  void _resetFilters({bool keepProtocol = false, bool clearSearch = false}) {
    FocusManager.instance.primaryFocus?.unfocus();
    _changeBrowseConditions(() {
      if (clearSearch) {
        _searchInput.clear();
        _search = '';
      }
      if (!keepProtocol) _protocol = '';
      _path = null;
      _resultFilter = null;
    });
  }

  @override
  void dispose() {
    _stopResume();
    _searchDebounce?.cancel();
    if (widget.navigation?._active == this) widget.navigation?._active = null;
    widget.targetOperations?.removeListener(_operationChanged);
    _searchInput.dispose();
    _searchFocus.dispose();
    _scroll.dispose();
    super.dispose();
  }

  Future<void> _load({bool silent = false}) async {
    _searchDebounce?.cancel();
    final generation = ++_generation;
    final client = widget.client;
    final scopedClient = _scopedClient;
    final profile = widget.profile;
    final address = _addressFilter;
    final ordinaryDepth = silent ? _items.length : 0;
    final scopedDepth = silent ? _scopedEntries.length : 0;
    setState(() {
      _refreshing = silent && (_page != null || _scopedPage != null);
      _loading = !_refreshing &&
          profile != null &&
          (client != null || scopedClient != null);
      _loadingMore = false;
      _ordinaryError = _scopedError = null;
    });
    if (profile == null || client == null && scopedClient == null) return;
    bool current() => mounted && generation == _generation;
    Future<void> ordinary() async {
      if (client == null) return;
      try {
        var page = address == null
            ? await client.listTargets(profile.id,
                minimumStateVersion: _minimumVersion)
            : await (client as TargetEvidenceAddressClientPort).listAddress(
                profile.id, address,
                minimumStateVersion: _minimumVersion);
        if (!current()) return;
        _validateOwner(page, profile);
        // Refill the previously displayed depth before replacing the snapshot,
        // so returning to a paginated list doesn't clamp its scroll position.
        final items = [...page.items];
        while (!page.complete && items.length < ordinaryDepth) {
          page = await _nextOrdinary(client, page);
          if (!current()) return;
          items.addAll(page.items);
        }
        setState(() {
          _page = page;
          _items = items;
        });
      } catch (error) {
        if (current()) {
          setState(() => _ordinaryError =
              (failure: _TargetReadFailure.read, cause: error));
        }
      }
    }

    Future<void> scoped() async {
      if (scopedClient == null) return;
      try {
        var page = address == null
            ? await scopedClient.read(profile.id,
                minimumStateVersion: _minimumVersion)
            : await (scopedClient as EnhancementTargetCacheAddressClientPort)
                .listAddress(profile.id, address,
                    minimumStateVersion: _minimumVersion);
        if (!current()) return;
        _validateScopedOwner(page, profile);
        final entries = [...page.facts.entries];
        while (!page.complete && entries.length < scopedDepth) {
          page = await _nextScoped(scopedClient, page);
          if (!current()) return;
          entries.addAll(page.facts.entries);
        }
        ActivityObservationProjection.fromLoaded(
            scopedPage: page, scopedEntries: entries);
        setState(() {
          _scopedPage = page;
          _scopedEntries = entries;
        });
      } catch (error) {
        if (current()) {
          setState(() =>
              _scopedError = (failure: _TargetReadFailure.read, cause: error));
        }
      }
    }

    await Future.wait([ordinary(), scoped()]);
    if (current()) setState(() => _loading = _refreshing = false);
  }

  void _validateScopedOwner(
      EnhancementTargetCachePage page, ProfileView profile) {
    final version =
        ActivityScopedObservationSource(page: page).sourceStateVersion!;
    if (page.facts.profileId != profile.id ||
        page.target != null ||
        page.facts.hasSelectedTarget() ||
        page.address != _addressFilter ||
        _minimumVersion != null && !version.covers(_minimumVersion!)) {
      throw const FormatException('automatic routing snapshot owner changed');
    }
  }

  void _validateOwner(TargetEvidencePageView page, ProfileView profile) {
    if (page.profileId != profile.id ||
        page.selectedTarget != null ||
        page.selectedAddress != _addressFilter ||
        widget.configurationRevision.isNotEmpty &&
            page.configurationRevision != widget.configurationRevision) {
      throw const FormatException('target snapshot owner changed');
    }
    final version = _minimumVersion;
    if (version != null && !page.sourceStateVersion.covers(version)) {
      throw const FormatException('target snapshot precedes commit');
    }
  }

  Future<TargetEvidencePageView> _nextOrdinary(
      TargetEvidenceClientPort client, TargetEvidencePageView page) async {
    final next = await client.nextPage(page);
    if (next.snapshotId != page.snapshotId ||
        next.sourceStateVersion != page.sourceStateVersion ||
        next.profileId != page.profileId ||
        next.configurationRevision != page.configurationRevision ||
        next.offset != page.offset + page.items.length ||
        next.items.isEmpty && !next.complete ||
        next.totalRetainedItems != page.totalRetainedItems ||
        next.selectedAddress != page.selectedAddress ||
        next.selectedTarget != null) {
      throw const FormatException(
          'target continuation does not match snapshot');
    }
    return next;
  }

  Future<EnhancementTargetCachePage> _nextScoped(
      EnhancementTargetCacheClientPort client,
      EnhancementTargetCachePage page) async {
    final next = await client.next(page);
    if (!next.continues(page) || next.facts.entries.isEmpty && !next.complete) {
      throw const FormatException(
          'automatic routing continuation does not match snapshot');
    }
    return next;
  }

  Future<void> _more() async {
    if (_loading || _loadingMore || _refreshing || !_canContinue) return;
    final generation = _generation;
    final page = _canContinueOrdinary ? _page : null;
    final scopedPage = _canContinueScoped ? _scopedPage : null;
    final client = widget.client;
    final scopedClient = _scopedClient;
    setState(() => _loadingMore = true);
    bool current() => mounted && generation == _generation;
    _TargetReadIssue continuationIssue(Object error, String operation,
        {bool expired = false}) {
      final rejected = error is NetPilotControlV1Exception &&
          error.origin == common.ErrorOrigin.ERROR_ORIGIN_CORE &&
          error.code == common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION &&
          error.fieldViolations.containsKey('$operation.page_token');
      return (
        failure: expired || rejected
            ? _TargetReadFailure.cursorUnavailable
            : _TargetReadFailure.continuation,
        cause: error
      );
    }

    Future<void> ordinary() async {
      if (page == null || client == null) return;
      try {
        final next = await _nextOrdinary(client, page);
        if (!current()) return;
        setState(() {
          _page = next;
          _items = List.unmodifiable([..._items, ...next.items]);
          _ordinaryError = null;
        });
      } catch (error) {
        if (current()) {
          setState(() => _ordinaryError =
              continuationIssue(error, 'read_runtime_target_evidence'));
        }
      }
    }

    Future<void> scoped() async {
      if (scopedPage == null || scopedClient == null) return;
      try {
        final next = await _nextScoped(scopedClient, scopedPage);
        if (!current()) return;
        final combined = [..._scopedEntries, ...next.facts.entries];
        // The typed union rejects an ID reused with another payload.
        ActivityObservationProjection.fromLoaded(
            scopedPage: next, scopedEntries: combined);
        setState(() {
          _scopedPage = next;
          _scopedEntries = List.unmodifiable(combined);
          _scopedError = null;
        });
      } catch (error) {
        if (current()) {
          final now = widget.nowUnixMs ?? DateTime.now().millisecondsSinceEpoch;
          setState(() => _scopedError = continuationIssue(
              error, 'read_runtime_enhancement_target_cache',
              expired: !scopedPage.freshAt(now)));
        }
      }
    }

    await Future.wait([ordinary(), scoped()]);
    if (current()) setState(() => _loadingMore = false);
  }

  Widget _detail(
    TargetIdentityView target, {
    bool embedded = false,
    bool foldedDetail = false,
    VoidCallback? onCloseDetail,
    TargetEvidencePageView? sharedScopePage,
  }) {
    final client = widget.client;
    final profile = widget.profile;
    if (client == null || profile == null) return const SizedBox.shrink();
    final revision = widget.configurationRevision;
    return TargetDetailsPage(
      key: ValueKey((target, profile.id, profile.contentSha256, revision)),
      client: client,
      profile: profile,
      target: target,
      embedded: embedded,
      foldedDetail: foldedDetail,
      onCloseDetail: onCloseDetail,
      sharedScopePage: sharedScopePage,
      troubleshooting: widget.preferRecentProblems,
      resolveOwnerPackage: widget.resolveOwnerPackage,
      onOpenAppScope: widget.onOpenAppScope,
      reviewedConfigurationRevision: revision,
      connectionControlsBuilder: widget.connectionControlsBuilder,
      authority: widget.authority,
      targetOperations: widget.targetOperations,
      onOpenEnhancementGrant: widget.onOpenEnhancementGrant,
      dailyRoutingClient: widget.dailyRoutingClient,
      onOpenDailyRule: widget.onOpenDailyRule,
      readDailyTunnelStatus:
          widget.readDailyTunnelStatus ?? () => widget.tunnelStatus,
      verificationClient: widget.verificationClient,
      temporaryClient: widget.temporaryClient,
      loadTemporaryAuthoritySource: widget.loadTemporaryAuthoritySource,
      isCurrentOwner: () =>
          widget.isCurrentOwner
              ?.call(profile.id, profile.contentSha256, revision) ??
          (widget.profile?.id == profile.id &&
              widget.profile?.contentSha256 == profile.contentSha256 &&
              widget.configurationRevision == revision),
      onChanged: (version) {
        if (mounted && widget.profile?.id == profile.id) {
          _minimumVersion = version;
          _load();
        }
      },
      onOpenDiagnostics:
          widget.onOpenDetailDiagnostics ?? widget.onOpenDiagnostics,
    );
  }

  Future<void> _open(
    TargetIdentityView target,
    List<TargetIdentityView> nearby, {
    bool embedded = false,
  }) async {
    if (widget.client == null || widget.profile == null) return;
    FocusScope.of(context).unfocus();
    if (embedded) {
      setState(() {
        _requestedDetail = true;
        _selectedTarget = target;
      });
      return;
    }
    await Navigator.of(context).push<void>(MaterialPageRoute(
      builder: (_) => _AdaptiveVisitDetail(
        initial: target,
        nearby: nearby,
        operations: widget.targetOperations,
        controls: widget.connectionControlsBuilder,
        profileId: widget.profile!.id,
        builder: (target) => _detail(target),
      ),
    ));
  }

  Future<void> _verify({TargetIdentityView? line, bool? observedQuic}) async {
    if (!mounted || _openingVerification) return;
    FocusManager.instance.primaryFocus?.unfocus();
    final profile = widget.profile;
    final client = widget.verificationClient;
    final operations = widget.targetOperations;
    if (profile == null || client == null || operations == null) return;
    final revision = widget.configurationRevision;
    bool current() =>
        mounted &&
        (widget.isCurrentOwner
                ?.call(profile.id, profile.contentSha256, revision) ??
            (widget.profile?.id == profile.id &&
                widget.profile?.contentSha256 == profile.contentSha256 &&
                widget.configurationRevision == revision));
    if (line != null && (!operations.canCreate || !current())) return;
    final address =
        line == null ? _searchInput.text.trim() : targetEndpoint(line);
    final focused = widget.initialFocusedTarget;
    _openingVerification = true;
    try {
      await showNewTargetVerification(
        context,
        client: client,
        profile: profile,
        address: address,
        observedQuic: observedQuic,
        target: line ??
            (focused != null &&
                    targetEndpoint(focused) == address &&
                    focused.protocol == _protocol
                ? focused
                : null),
        operations: operations,
        connectionControlsBuilder: widget.connectionControlsBuilder,
        readTunnelStatus:
            widget.readDailyTunnelStatus ?? () => widget.tunnelStatus,
        authority: widget.authority,
        isCurrentOwner: current,
      );
    } finally {
      _openingVerification = false;
    }
  }

  @override
  Widget build(BuildContext context) => LayoutBuilder(builder: _buildWorkspace);

  Widget _buildWorkspace(BuildContext context, BoxConstraints available) {
    String text(String zh, String en) => targetText(context, zh, en);
    final page = _page;
    final observations = _observations;
    final targets = observations.targets;
    final scopedPage = _scopedPage;
    final hasPage = page != null || scopedPage != null;
    final failure = _failure;
    final needsReload = failure?.requiresFirstPage == true;
    final canReload = !_loading &&
        !_refreshing &&
        widget.profile != null &&
        (widget.client != null || _scopedClient != null);
    final canVerify = widget.verificationClient != null &&
        widget.profile != null &&
        widget.targetOperations != null;
    final search = _search.trim().toLowerCase();
    final address = TargetAddressInput.parse(_search);
    final canCheckSearch = address != null && canVerify;
    final searchedPort = address?.port;
    final searchedEndpoint = searchedPort == null
        ? null
        : targetEndpoint(address!.tcpTarget(searchedPort));
    final hasSearch = search.isNotEmpty;
    final exactSearch = _addressFilter != null;
    final hasFilters =
        _protocol.isNotEmpty || _resultFilter != null || _path != null;
    final isNarrowed = hasSearch || hasFilters;
    final initialEmpty = page != null &&
        _allSourcesComplete &&
        targets.isEmpty &&
        !isNarrowed &&
        !page.retention.capacitySaturated &&
        !page.retention.historyTrimmed &&
        !page.retention.rawRetentionSaturated &&
        !_loading &&
        failure == null &&
        (page.scopeStatus == 'uninitialized' ||
            page.scopeStatus == 'current' && page.currentNetworkVerified);
    final canBrowse =
        targets.isNotEmpty || (page?.totalRetainedItems ?? 0) > 0 || isNarrowed;
    final actions = Wrap(spacing: 8, runSpacing: 8, children: [
      if (canVerify)
        FilledButton.tonalIcon(
            key: const Key('target-open-verification'),
            onPressed: _verify,
            icon: const Icon(Icons.fact_check_outlined, size: 20),
            label: Text(text('检查一个地址', 'Check an address'))),
      Semantics(
          identifier: 'netpilot.activity.diagnostics',
          child: TextButton.icon(
              key: const Key('target-open-diagnostics'),
              onPressed: widget.onOpenDiagnostics.withKeyboardDismissed,
              icon: const Icon(Icons.monitor_heart_outlined),
              label: Text(text('系统诊断', 'System diagnostics')))),
    ]);
    return TargetResultClock(
        nowUnixMs: widget.nowUnixMs,
        boundaries: [
          if (page != null) page.snapshotUnixMs,
          for (final item in _items)
            if (item.target.recentResult case final recent?)
              recent.validUntilUnixMs
        ],
        builder: (context, now) {
          TargetRecentPresentation presentation(
              ActivityObservationTarget item) {
            final recent = item.ordinarySummary?.recentResult;
            final scopedLatest = item.scopedEntries.fold<int>(
                0,
                (latest, entry) => entry.observedAtUnixMs.toInt() > latest
                    ? entry.observedAtUnixMs.toInt()
                    : latest);
            if ((recent == null &&
                    item.ordinaryItems.any((r) => r.observationOnly)) ||
                (item.hasScoped &&
                    (recent == null ||
                        scopedLatest >= recent.observedAtUnixMs))) {
              return TargetRecentPresentation(
                  text('访问结果待确认', 'Access outcome unconfirmed'),
                  TargetResultCategory.unconfirmed,
                  Icons.info_outline);
            }
            return targetRecentPresentation(context, recent,
                nowUnixMs: now,
                snapshotUnixMs: page?.snapshotUnixMs ?? 0,
                currentNetworkVerified: page?.currentNetworkVerified == true &&
                    !_loading &&
                    failure == null);
          }

          final matching =
              <(ActivityObservationTarget, TargetRecentPresentation)>[];
          final pathCounts = <ObservedPathKind, int>{};
          var addressMatches = 0;
          var attentionCount = 0;
          for (final item in targets) {
            final identity = item.identity;
            final endpoint = targetEndpoint(identity);
            if (_protocol.isNotEmpty && identity.protocol != _protocol) {
              continue;
            }
            final result = presentation(item);
            final matches = exactSearch ||
                (address?.port != null
                    ? identity.value == address!.host &&
                        identity.port == address.port
                    : identity.value == address?.host ||
                        (result.path?.toLowerCase().contains(search) ??
                            false) ||
                        identity.protocol.toLowerCase().contains(search) ||
                        endpoint.toLowerCase().contains(search) ||
                        '${identity.value} ${identity.port}'
                            .toLowerCase()
                            .contains(search));
            if (!matches) continue;
            addressMatches++;
            // A path is displayable only while this result still has a single,
            // attributable observation. An exit label never proves a reroute.
            final path = result.path == null
                ? null
                : switch (item.ordinarySummary?.recentResult?.pathType) {
                    'direct' => ObservedPathKind.direct,
                    'node' => ObservedPathKind.node,
                    'proxy_group' => ObservedPathKind.group,
                    _ => null,
                  };
            if (path != null) {
              pathCounts.update(path, (count) => count + 1, ifAbsent: () => 1);
            }
            if (_path != null && path != _path) continue;
            if (result.category == TargetResultCategory.needsAttention) {
              attentionCount++;
            }
            matching.add((item, result));
          }
          final focusRecentProblems =
              _preferRecentProblems && attentionCount > 0;
          final resultFilter = focusRecentProblems
              ? TargetResultCategory.needsAttention
              : _resultFilter;
          final filtered = matching
              .where((pair) =>
                  resultFilter == null || pair.$2.category == resultFilter)
              .toList();
          if (focusRecentProblems) {
            filtered.sort((a, b) => (b
                        .$1.ordinarySummary?.recentResult?.observedAtUnixMs ??
                    0)
                .compareTo(
                    a.$1.ordinarySummary?.recentResult?.observedAtUnixMs ?? 0));
          }
          final attentionSelected =
              resultFilter == TargetResultCategory.needsAttention;
          final showResults = hasPage &&
              !initialEmpty &&
              (targets.isNotEmpty || failure == null);
          final showScope = page != null &&
              (!page.observationOnly ||
                  filtered.isNotEmpty ||
                  page.retention.capacitySaturated ||
                  page.retention.historyTrimmed ||
                  page.retention.rawRetentionSaturated);
          final showAttention = showResults &&
              canBrowse &&
              !_filtersExpanded &&
              (attentionSelected ||
                  _resultFilter == null && attentionCount > 0);
          final canFilter = !initialEmpty &&
              (hasPage && canBrowse || hasFilters || _filtersExpanded);
          final nearby = filtered.map((row) => row.$1.identity).toList();
          final operations = widget.targetOperations;
          final spatialAvailable = available.maxWidth >= 340 &&
              MediaQuery.textScalerOf(context).scale(1) <= 1.3;
          final canSplit = widget.inlineDetails &&
              TargetEvidencePage.supportsInlineDetail(
                  context, available.maxWidth);
          final pinDetail = widget.inlineDetails &&
              _ownsPendingSelection(
                  operations, widget.profile?.id, _selectedTarget);
          final showSpatial = _spatial && spatialAvailable && !_scrollingToMap;
          final wide = canSplit && !showSpatial;
          if (_selectedTarget != null &&
              !_requestedDetail &&
              !pinDetail &&
              hasPage &&
              !nearby.contains(_selectedTarget)) {
            _selectedTarget = nearby.firstOrNull;
          }
          final selection =
              hasPage || pinDetail || _requestedDetail ? _selectedTarget : null;
          // A user can fold the phone (or increase the text scale) while
          // reading an embedded detail. Keep that element alive and let it
          // take the whole pane until the user explicitly returns to the list.
          final inspect = widget.inlineDetails &&
              widget.client != null &&
              selection != null &&
              (wide || !_spatial);
          final split = wide && inspect;
          final foldedDetail = inspect && !split;
          _inspecting = inspect;
          _mapVisible = showSpatial && showResults && filtered.isNotEmpty;
          const listFlex = 7, detailFlex = 11;
          const splitPadding = EdgeInsets.fromLTRB(12, 8, 0, 16);
          final layout = AtlasPageLayout(split ? 360 : available.maxWidth);
          final canOpenRecord = !_loading && widget.client != null;
          final generation = _generation;
          bool hasQuicEvidence(TargetIdentityView target) =>
              recordedQUIC(targets
                  .where((item) => item.identity == target)
                  .expand((item) => item.scopedEntries)
                  .expand((entry) => entry.datagramAttempts)) ==
              true;
          void checkLine(TargetIdentityView target) {
            if (!mounted ||
                generation != _generation ||
                _loading ||
                _refreshing ||
                _failure != null ||
                !_mapVisible ||
                !nearby.contains(target)) {
              return;
            }
            final quic =
                target.protocol == 'udp' ? hasQuicEvidence(target) : null;
            if (!canVerifyObservedTarget(target, observedQuic: quic)) return;
            _verify(line: target, observedQuic: quic);
          }

          VoidCallback? recordAction(TargetIdentityView target) {
            if (!canOpenRecord) return null;
            if (pinDetail) {
              return target != selection
                  ? null
                  : () => TargetOperationPendingCard.showDetails(context,
                      coordinator: operations!,
                      connectionControlsBuilder:
                          widget.connectionControlsBuilder);
            }
            return () => _open(target, nearby, embedded: wide);
          }

          final dualBrowse = layout.split &&
              !split &&
              !showSpatial &&
              !FoldableWorkspace.hasCompanionOf(context) &&
              MediaQuery.textScalerOf(context).scale(1) <= 1.3 &&
              widget.inlineDetails;
          final dense =
              NetPilotLayout.compactControlsOf(MediaQuery.sizeOf(context));
          final theme = Theme.of(context);
          final colors = theme.colorScheme;
          final recentOnly = showScope &&
              page.scopeStatus == 'current' &&
              page.currentNetworkVerified &&
              !page.observationOnly &&
              !page.retention.capacitySaturated &&
              !page.retention.historyTrimmed &&
              !page.retention.rawRetentionSaturated &&
              !_loading &&
              failure == null &&
              filtered.isNotEmpty;
          final showLinks = dualBrowse && !initialEmpty;
          final controlsFlex = page?.observationOnly == true ? 38 : 46;
          final toggle = spatialAvailable && showResults && filtered.isNotEmpty;
          final openDns = widget.onOpenDnsDiagnostics;
          // Stay local. A pasted URL, port, or IP must never become a DNS query.
          final dnsHost = split
              ? (selection.kind == 'domain' ? selection.value : '')
              : (address?.kind == 'domain' && address!.host.contains('.')
                  ? address.host
                  : '');
          void inspectDns() {
            FocusManager.instance.primaryFocus?.unfocus();
            openDns?.call(dnsHost);
          }

          final refresh = IconButton(
            key: const Key('target-list-refresh'),
            onPressed: canReload ? _load.withKeyboardDismissed : null,
            icon: const Icon(Icons.refresh_rounded, size: 19),
            tooltip: text('重新读取', 'Reload records'),
          );
          final checkAddress = !split &&
              !initialEmpty &&
              canVerify &&
              !(canCheckSearch && (!hasPage || failure != null));
          final tools = !showLinks && !initialEmpty;
          final dnsTitle = text('DNS 解析', 'DNS lookups');
          final systemTitle = text('系统诊断', 'System diagnostics');
          final heading = SliverToBoxAdapter(
              child: layout.heading(context, text('访问记录', 'Access'),
                  action: Wrap(
                      crossAxisAlignment: WrapCrossAlignment.center,
                      spacing: 5,
                      children: [
                        if (checkAddress)
                          Tooltip(
                              message: text('检查一个地址', 'Check an address'),
                              child: _AccessTool(
                                actionKey:
                                    const Key('target-open-verification'),
                                onPressed: _verify,
                                primary: true,
                                icon: Icons.fact_check_outlined,
                                label: text('检查访问', 'Check access'),
                              )),
                        if (tools)
                          Semantics(
                              identifier: 'netpilot.activity.diagnostics',
                              child: _AccessTool(
                                actionKey: const Key('target-open-diagnostics'),
                                onPressed: widget
                                    .onOpenDiagnostics.withKeyboardDismissed,
                                icon: Icons.monitor_heart_outlined,
                                label: systemTitle,
                              )),
                        if (openDns != null && !showLinks)
                          Semantics(
                              identifier: 'netpilot.activity.dns_diagnostics',
                              child: _AccessTool(
                                actionKey:
                                    const Key('target-open-dns-diagnostics'),
                                onPressed: inspectDns,
                                icon: Icons.dns_outlined,
                                label: dnsTitle,
                              )),
                        if (widget.profile != null &&
                            (!showResults || !canBrowse))
                          refresh,
                      ])));
          final attention = !showAttention
              ? null
              : FilterChip(
                  key: const Key('target-attention-shortcut'),
                  label: Text(text('需关注  $attentionCount',
                      'Needs attention · $attentionCount')),
                  selected: attentionSelected,
                  tooltip: attentionSelected
                      ? text('取消结果筛选', 'Remove result filter')
                      : text('只看已加载的需检查目标',
                          'Show loaded targets needing attention'),
                  showCheckmark: false,
                  padding: EdgeInsets.symmetric(
                      horizontal: dense ? 2 : 4, vertical: dense ? 1 : 2),
                  labelPadding: const EdgeInsets.symmetric(horizontal: 7),
                  labelStyle: theme.textTheme.labelLarge?.copyWith(
                      fontSize: dense ? 11.5 : 12,
                      color: attentionSelected
                          ? colors.surfaceContainerLowest
                          : colors.error),
                  backgroundColor: colors.surfaceContainerLowest,
                  selectedColor: colors.onSurface,
                  shape: const StadiumBorder(),
                  side: BorderSide.none,
                  onSelected: (selected) {
                    FocusManager.instance.primaryFocus?.unfocus();
                    _changeBrowseConditions(() {
                      _resultFilter =
                          selected ? TargetResultCategory.needsAttention : null;
                    });
                  },
                );
          final controls = SliverToBoxAdapter(
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                if (widget.profile != null &&
                    (widget.client != null ||
                        _scopedClient != null ||
                        canVerify)) ...[
                  Material(
                    color: colors.surfaceContainerLowest,
                    borderRadius: BorderRadius.circular(16),
                    child: Row(children: [
                      Expanded(
                          child: TextField(
                              controller: _searchInput,
                              focusNode: _searchFocus,
                              key: ValueKey(
                                  'target-search-${widget.profile?.id}'),
                              keyboardType: TextInputType.url,
                              textInputAction: TextInputAction.search,
                              autocorrect: false,
                              enableSuggestions: false,
                              style: theme.textTheme.bodyMedium
                                  ?.copyWith(fontSize: dense ? 13 : 14),
                              decoration: InputDecoration(
                                  filled: false,
                                  contentPadding:
                                      const EdgeInsets.symmetric(vertical: 15),
                                  enabledBorder: OutlineInputBorder(
                                      borderSide: BorderSide.none,
                                      borderRadius: BorderRadius.circular(16)),
                                  focusedBorder: OutlineInputBorder(
                                      borderSide: BorderSide(
                                          color: colors.primary, width: 1.5),
                                      borderRadius: BorderRadius.circular(16)),
                                  hintText: text('搜索域名、端口或出口',
                                      'Search host, port or exit'),
                                  hintMaxLines: 2,
                                  prefixIcon: const Icon(Icons.search_rounded,
                                      size: 21),
                                  suffixIcon: _search.isEmpty
                                      ? null
                                      : IconButton(
                                          key: const Key('target-clear-search'),
                                          tooltip: text('清除搜索', 'Clear search'),
                                          onPressed: _clearSearch,
                                          icon: const Icon(Icons.close,
                                              size: 20))),
                              onChanged: (value) =>
                                  _changeBrowseConditions(() => _search = value),
                              onSubmitted: (_) => _changeAddressFilter(_parseAddressFilter(), immediate: true))),
                      if (canFilter)
                        Semantics(
                            expanded: _filtersExpanded,
                            child: IconButton(
                              key: const Key('target-list-filters'),
                              tooltip: _filtersExpanded
                                  ? text('收起筛选', 'Hide filters')
                                  : text('筛选记录', 'Filter records'),
                              color: colors.onSurfaceVariant,
                              isSelected: _filtersExpanded ||
                                  hasFilters ||
                                  focusRecentProblems,
                              onPressed: () =>
                                  _setFiltersExpanded(!_filtersExpanded),
                              icon: const Icon(Icons.tune_rounded, size: 19),
                              selectedIcon: Icon(Icons.filter_alt_rounded,
                                  color: colors.primary, size: 19),
                            )),
                    ]),
                  ),
                  SizedBox(height: dense ? 3 : 8),
                  if (canFilter &&
                      (_path != null ||
                          pathCounts.length > 1 ||
                          attention != null))
                    ObservedPathFilters(
                        selected: _path,
                        counts: pathCounts,
                        total: addressMatches,
                        hasResultFilter: resultFilter != null,
                        onShowAll: () => _resetFilters(keepProtocol: true),
                        attention: attention,
                        onChanged: (value) {
                          FocusManager.instance.primaryFocus?.unfocus();
                          _changeBrowseConditions(() {
                            _resultFilter = resultFilter;
                            _path = value;
                          });
                        }),
                  if (canFilter)
                    TargetRecordFilters(
                      expanded: _filtersExpanded,
                      result: resultFilter,
                      protocol: _protocol,
                      attentionShortcutVisible: showAttention,
                      onReset: hasFilters || focusRecentProblems
                          ? () => _resetFilters()
                          : null,
                      onDone: () => _setFiltersExpanded(false),
                      onResultChanged: (value) {
                        FocusManager.instance.primaryFocus?.unfocus();
                        _changeBrowseConditions(() => _resultFilter = value);
                      },
                      onProtocolChanged: (value) {
                        FocusManager.instance.primaryFocus?.unfocus();
                        _changeBrowseConditions(() {
                          _resultFilter = resultFilter;
                          _protocol = value;
                        });
                      },
                    ),
                  if (canCheckSearch && (!hasPage || failure != null))
                    Align(
                        alignment: AlignmentDirectional.centerStart,
                        child: FilledButton.tonalIcon(
                            key: const Key('target-check-search'),
                            onPressed: _verify,
                            icon:
                                const Icon(Icons.fact_check_outlined, size: 18),
                            label: Text(text('检查这个地址', 'Check this address')))),
                ],
                if (!split &&
                    !showSpatial &&
                    !isNarrowed &&
                    !_filtersExpanded &&
                    !focusRecentProblems &&
                    widget.sessionRouteHistory != null)
                  Padding(
                      padding: const EdgeInsets.symmetric(vertical: 6),
                      child: widget.sessionRouteHistory),
                if ((showLinks || recentOnly) && canFilter)
                  SizedBox(height: dense ? 3 : 6),
                if (showLinks) ...[
                  layout.group(context, [
                    AtlasEntry(
                        identifier: 'netpilot.activity.diagnostics',
                        buttonKey: const Key('target-open-diagnostics'),
                        icon: Icons.monitor_heart_outlined,
                        title: systemTitle,
                        description: text('检查连接、网络和系统权限',
                            'Check connectivity and permissions'),
                        onPressed:
                            widget.onOpenDiagnostics.withKeyboardDismissed),
                    if (toggle)
                      AtlasEntry(
                          key: const Key('target-toggle-spatial'),
                          icon: Icons.route_outlined,
                          title: text('线路图', 'Path map'),
                          description: text(
                              '查看每个目标使用的出口', 'See which exit each target used'),
                          onPressed: () => _selectSpatialView(true)),
                    if (openDns != null)
                      AtlasEntry(
                        identifier: 'netpilot.activity.dns_diagnostics',
                        buttonKey: const Key('target-open-dns-diagnostics'),
                        icon: Icons.dns_outlined,
                        title: dnsTitle,
                        description: dnsHost.isEmpty
                            ? text('查看域名解析记录', 'Review domain lookups')
                            : dnsHost,
                        onPressed: inspectDns,
                      ),
                  ]),
                  const SizedBox(height: 14),
                  if (recentOnly)
                    TargetScopeMessage(
                        page: page,
                        compact: true,
                        summary: AtlasNote(
                          text('按目标合并显示', 'Grouped by target'),
                          text('访问结果以应用为准。', 'Confirm access in the app.'),
                          expandable: true,
                        ))
                  else if (widget.profile != null)
                    AtlasNote(
                      text('按目标合并显示', 'Grouped by target'),
                      text('按地址、端口、协议和地址族区分目标。',
                          'Address, port, protocol and IP family distinguish targets.'),
                    ),
                ],
              ]));
          final count = Text(
            isNarrowed || focusRecentProblems
                ? text('匹配 ${filtered.length} / ${targets.length} 个目标',
                    'Showing ${filtered.length} of ${targets.length} loaded targets')
                : text(
                    _allSourcesComplete
                        ? '${targets.length} 个目标'
                        : _scopedClient == null
                            ? '已加载 ${targets.length} / ${page?.totalRetainedItems ?? 0} 个保留目标'
                            : '已加载 ${targets.length} 个目标 · 仍有记录未读取',
                    _scopedClient == null
                        ? '${targets.length} of ${page?.totalRetainedItems ?? 0} retained targets loaded'
                        : '${targets.length} ${_allSourcesComplete ? 'retained targets loaded' : 'targets loaded · more records remain'}'),
            key: const Key('target-list-count'),
            style: theme.textTheme.titleMedium?.copyWith(
                fontSize: isNarrowed || !_allSourcesComplete
                    ? 13
                    : dense
                        ? 14
                        : 16),
          );
          final events = filtered.fold<int>(
              0,
              (sum, row) =>
                  sum + (row.$1.ordinarySummary?.retainedEventCount ?? 0));
          final countBar = Padding(
              padding: EdgeInsets.symmetric(horizontal: layout.cardInset),
              child: Wrap(
                alignment: WrapAlignment.spaceBetween,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  count,
                  Row(mainAxisSize: MainAxisSize.min, children: [
                    if (!showLinks && toggle)
                      TextButton.icon(
                          key: const Key('target-toggle-spatial'),
                          onPressed: () => _selectSpatialView(!_spatial),
                          icon: Icon(
                              _spatial
                                  ? Icons.list_alt_rounded
                                  : Icons.route_outlined,
                              size: 17),
                          label: Text(_spatial
                              ? text('列表', 'List')
                              : text('线路图', 'Path map'))),
                    if (showLinks && events > 0 && _scopedEntries.isEmpty)
                      Flexible(
                          child: Text(
                              text(
                                  '共 $events 条记录',
                                  events == 1
                                      ? '1 retained event'
                                      : '$events retained events'),
                              style: theme.textTheme.bodySmall
                                  ?.copyWith(color: colors.onSurfaceVariant))),
                    if (showResults && canBrowse) refresh,
                  ]),
                ],
              ));
          final messages = SliverList.list(children: [
            if (pinDetail && operations != null)
              _PendingSelectionNotice(
                  operations: operations,
                  controls: widget.connectionControlsBuilder),
            if (initialEmpty)
              _InitialTargetRecords(
                  tunnelStatus: widget.tunnelStatus, actions: actions),
            if (widget.profile == null)
              _AccessSetupPrompt(
                  layout: layout,
                  onOpen: widget.onOpenConfiguration.withKeyboardDismissed)
            else if (widget.client == null && _scopedClient == null)
              ExperienceMessage(
                  icon: Icons.info_outline,
                  title: text('此运行环境未提供目标记录',
                      'Target records are unavailable in this runtime'),
                  body: text('可以继续查看系统诊断。',
                      'Connection and system diagnostics remain available.')),
            if (_loading)
              ExperienceMessage(
                icon: Icons.hourglass_top_rounded,
                title: exactSearch
                    ? text('正在查找地址…',
                        'Looking up retained records for this address…')
                    : text('正在读取目标记录…', 'Loading target records…'),
              ),
            if (failure != null)
              ExperienceMessage(
                  key: const Key('target-list-error'),
                  icon: Icons.error_outline,
                  title: failure == _TargetReadFailure.read &&
                          _scopedClient == null &&
                          page != null
                      ? text('刷新失败，仍显示上次读取结果',
                          'Refresh failed. Showing the last read')
                      : text('未能完整读取记录', 'Records could not be fully loaded'),
                  body: switch (failure) {
                    _TargetReadFailure.cursorUnavailable => text(
                        '记录已过期。请刷新，筛选条件会保留。',
                        'Reload to continue with the same filters.'),
                    _TargetReadFailure.continuation => text('已保留当前列表，请重试。',
                        'Your current list is available. Try again.'),
                    _ => _scopedClient == null
                        ? text('记录未更新，请刷新重试。',
                            'Couldn’t update records. Try refreshing.')
                        : text('部分记录未更新，请刷新重试。',
                            'Some records are out of date. Try refreshing.'),
                  },
                  action: needsReload && !_hasMore
                      ? TextButton(
                          onPressed:
                              canReload ? _load.withKeyboardDismissed : null,
                          child: Text(text('重新读取记录', 'Reload records')))
                      : null),
            if (showResults) ...[
              if (canBrowse) ...[
                if (_preferRecentProblems &&
                    !focusRecentProblems &&
                    !_loading &&
                    failure == null &&
                    canBrowse)
                  Padding(
                    padding: const EdgeInsets.only(top: 6),
                    child: ExperienceInfoStrip(
                      child: Text(
                        page?.currentNetworkVerified == true
                            ? text('已加载记录中暂无当前网络的近期失败。',
                                'No recent failures for the current network in the loaded records.')
                            : text('当前网络的访问结果待核对。可以查找或检查一个地址。',
                                'Access on the current network is unconfirmed. You can find or check an address.'),
                        key: const Key('target-recent-problems-fallback'),
                      ),
                    ),
                  ),
                if (showScope &&
                    !recentOnly &&
                    (filtered.isNotEmpty || _loading || failure != null))
                  TargetScopeMessage(
                      page: page, compact: true, listSummary: true),
                if (_scopedEntries.isNotEmpty &&
                    !(showScope && page.observationOnly))
                  Padding(
                    padding: const EdgeInsets.only(top: 6),
                    child: ExperienceInfoStrip(
                      child: Text(
                        text('连接记录仅供参考，访问结果以应用为准。',
                            'Confirm access in the app.'),
                        key: const Key('target-scoped-observations-note'),
                      ),
                    ),
                  ),
                if (!recentOnly) const SizedBox(height: 8),
              ],
              if (filtered.isEmpty && !_loading && failure == null)
                ExperienceMessage(
                    key: const Key('target-list-empty'),
                    icon: Icons.search_off,
                    details: showScope
                        ? TargetScopeMessage(page: page, compact: canBrowse)
                        : null,
                    title: !_allSourcesComplete
                        ? text('已读部分中没有匹配目标',
                            'No matching targets in loaded records')
                        : exactSearch && _allSourcesComplete
                            ? targets.isEmpty
                                ? text('这个地址没有保留记录',
                                    'No retained records for this address')
                                : text('当前筛选条件下没有匹配目标',
                                    'No targets match the current filters')
                            : targets.isEmpty && !isNarrowed
                                ? text(
                                    '暂无保留的访问记录', 'No retained access records')
                                : text('已加载记录中没有匹配目标',
                                    'No matching targets in loaded records'),
                    action: isNarrowed
                        ? Wrap(
                            spacing: NetPilotSpacing.xs,
                            runSpacing: NetPilotSpacing.xs,
                            alignment: WrapAlignment.end,
                            children: [
                              if (hasFilters)
                                TextButton(
                                    key: const Key('target-reset-browse'),
                                    onPressed: () =>
                                        _resetFilters(clearSearch: true),
                                    child: Text(text('清除搜索和筛选',
                                        'Clear search and filters'))),
                              if (!hasFilters)
                                TextButton(
                                    key: const Key('target-reset-browse'),
                                    onPressed: _clearSearch,
                                    child: Text(text('清除搜索', 'Clear search'))),
                              if (canCheckSearch)
                                FilledButton.tonalIcon(
                                    key: const Key('target-check-search'),
                                    onPressed: _verify,
                                    icon: const Icon(Icons.fact_check_outlined,
                                        size: 18),
                                    label: Text(
                                        text('检查这个地址', 'Check this address'))),
                            ],
                          )
                        : null,
                    body: !_allSourcesComplete
                        ? [
                            if (searchedEndpoint != null) searchedEndpoint,
                            exactSearch
                                ? text('还有这个地址的记录尚未读取。',
                                    'More records for this address have not been loaded.')
                                : text('还有分页尚未读取。筛选只覆盖已加载记录。',
                                    'More pages have not been loaded. Filters cover loaded records only.')
                          ].join('\n')
                        : isNarrowed
                            ? [
                                if (searchedEndpoint != null) searchedEndpoint,
                                text('已完整读取当前范围。可以更改搜索或清除筛选。',
                                    'All records in this scope were read. Change the search or clear the filters.')
                              ].join('\n')
                            : canVerify
                                ? text('检查一个地址，或在实际访问后刷新。',
                                    'Check an address or reload after browsing.')
                                : text('实际访问后刷新，或打开系统诊断。',
                                    'Reload after browsing or open System diagnostics.')),
            ],
          ]);
          final footer = SliverList.list(children: [
            if (showResults && _canContinue)
              Padding(
                  padding: const EdgeInsets.symmetric(vertical: 16),
                  child: OutlinedButton(
                      key: const Key('target-load-more'),
                      onPressed: _loading || _loadingMore || _refreshing
                          ? null
                          : _more,
                      child: Text(_loading || _loadingMore
                          ? text('正在读取…', 'Loading…')
                          : exactSearch
                              ? text('读取更多匹配记录', 'Load more matches')
                              : text('读取更多目标', 'Load more targets')))),
            if (needsReload && _hasMore)
              Padding(
                  padding: const EdgeInsets.symmetric(vertical: 16),
                  child: OutlinedButton(
                      key: const Key('target-reload-from-pagination'),
                      onPressed: canReload ? _load.withKeyboardDismissed : null,
                      child: Text(text('重新读取记录', 'Reload records')))),
          ]);
          final countBarSliver = SliverToBoxAdapter(child: countBar);
          Widget recordRows(bool twoColumnMatrix) {
            Widget buildRow(int index) {
              final (item, result) = filtered[index];
              return _TargetResultRow(
                key: ValueKey(
                    'target-${item.identity.kind}-${targetEndpoint(item.identity)}-${item.identity.protocol}-${item.identity.family}'),
                target: item,
                presentation: result,
                onTap: recordAction(item.identity),
                selected: split && item.identity == selection,
                current: page?.currentNetworkVerified == true &&
                    failure == null &&
                    !_loading,
                inset: split ? 10 : layout.cardInset,
              );
            }

            return DecoratedSliver(
              decoration: BoxDecoration(
                  color: colors.surfaceContainerLowest,
                  borderRadius: BorderRadius.circular(layout.radius)),
              sliver: SliverPadding(
                  padding: EdgeInsets.only(
                      top: layout.cardVertical - 10,
                      bottom: layout.cardVertical - 3),
                  sliver: SliverMainAxisGroup(slivers: [
                    countBarSliver,
                    SliverList.builder(
                      itemCount: twoColumnMatrix
                          ? (filtered.length + 1) ~/ 2
                          : filtered.length,
                      itemBuilder: (context, index) {
                        final first = twoColumnMatrix ? index * 2 : index;
                        return Material(
                          type: MaterialType.transparency,
                          child: Column(children: [
                            if (index > 0)
                              twoColumnMatrix
                                  ? const Divider(height: 1)
                                  : Divider(
                                      height: 1,
                                      indent: layout.cardInset,
                                      endIndent: layout.cardInset),
                            if (twoColumnMatrix)
                              IntrinsicHeight(
                                child: Row(
                                  crossAxisAlignment:
                                      CrossAxisAlignment.stretch,
                                  children: [
                                    Expanded(child: buildRow(first)),
                                    const VerticalDivider(width: 1),
                                    Expanded(
                                      child: first + 1 < filtered.length
                                          ? buildRow(first + 1)
                                          : const SizedBox.shrink(),
                                    ),
                                  ],
                                ),
                              )
                            else
                              buildRow(first),
                          ]),
                        );
                      },
                    ),
                  ])),
            );
          }

          final resultSlivers = <Widget>[
            messages,
            if (showResults && canBrowse && (filtered.isEmpty || showSpatial))
              countBarSliver,
            if (showResults && filtered.isNotEmpty)
              ExperienceViewTransition.sliver(
                position: showSpatial ? 1 : 0,
                child: showSpatial
                    ? SliverToBoxAdapter(
                        child: AccessPathMap(
                          key: const Key('target-access-path-map'),
                          initialTarget: pinDetail
                              ? selection
                              : widget.initialFocusedTarget,
                          targets: [
                            for (final (item, result) in filtered)
                              (identity: item.identity, result: result),
                          ],
                          recordAction: recordAction,
                          hasQuicEvidence: hasQuicEvidence,
                          onCheckLine: canVerify &&
                                  canOpenRecord &&
                                  !_refreshing &&
                                  failure == null &&
                                  operations?.canCreate == true
                              ? checkLine
                              : null,
                          onAdjustRouting:
                              canOpenRecord ? widget.onAdjustRouting : null,
                        ),
                      )
                    : recordRows(!split &&
                        !dualBrowse &&
                        available.maxWidth - layout.padding.horizontal >= 880 &&
                        filtered.length >= 2 &&
                        MediaQuery.textScalerOf(context).scale(1) <= 1.25),
              ),
            footer,
            if (recentOnly && !showLinks)
              SliverToBoxAdapter(
                  child: TargetScopeMessage(page: page, compact: true)),
          ];
          final records = CustomScrollView(
              key: const Key('target-list-scroll'),
              controller: _scroll,
              keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
              slivers: [
                SliverPadding(
                    padding: split ? splitPadding : layout.padding,
                    sliver: SliverMainAxisGroup(slivers: [
                      heading,
                      if (dualBrowse)
                        SliverCrossAxisGroup(slivers: [
                          SliverCrossAxisExpanded(
                              flex: controlsFlex,
                              sliver: SliverPadding(
                                  padding: const EdgeInsets.only(right: 10.8),
                                  sliver: controls)),
                          SliverCrossAxisExpanded(
                              flex: 100 - controlsFlex,
                              sliver: SliverPadding(
                                  padding: const EdgeInsets.only(left: 9.2),
                                  sliver: SliverMainAxisGroup(
                                      slivers: resultSlivers))),
                        ])
                      else ...[controls, ...resultSlivers],
                    ])),
              ]);
          return Semantics(
              identifier: 'netpilot.activity.records',
              container: true,
              explicitChildNodes: true,
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Visibility(
                    visible: !foldedDetail,
                    maintainState: true,
                    child: SizedBox(
                      width: split
                          ? (available.maxWidth - NetPilotSpacing.md) *
                              listFlex /
                              (listFlex + detailFlex)
                          : available.maxWidth,
                      child: records,
                    ),
                  ),
                  if (inspect) ...[
                    SizedBox(width: split ? NetPilotSpacing.md : 0),
                    Expanded(
                      flex: detailFlex,
                      child: _detail(selection,
                          embedded: true,
                          foldedDetail: foldedDetail,
                          onCloseDetail: pinDetail ? null : _closeDetail,
                          sharedScopePage: split &&
                                  showResults &&
                                  showScope &&
                                  !_loading &&
                                  failure == null
                              ? page
                              : null),
                    ),
                  ] else if (selection == null)
                    const SizedBox.shrink(key: ValueKey('target-none')),
                ],
              ));
        });
  }
}

// Keep an inspected operation's own detail accessible through list filtering.
// Receipts for other profiles or endpoints do not own this selection.
bool _ownsPendingSelection(TargetOperationCoordinator? operations,
    String? profileId, TargetIdentityView? selected) {
  final pending = operations?.pending;
  return selected != null &&
      pending != null &&
      pending.profileId == profileId &&
      pending.endpoint == selected;
}

class _AccessTool extends StatelessWidget {
  const _AccessTool(
      {required this.actionKey,
      required this.icon,
      required this.label,
      required this.onPressed,
      this.primary = false});
  final Key actionKey;
  final String label;
  final IconData icon;
  final VoidCallback onPressed;
  final bool primary;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return TextButton.icon(
      key: actionKey,
      onPressed: onPressed,
      style: TextButton.styleFrom(
        foregroundColor: primary ? scheme.onPrimary : NetPilotTheme.brandDeep,
        backgroundColor:
            primary ? scheme.primary : scheme.surfaceContainerLowest,
        minimumSize: const Size(48, 34),
        tapTargetSize: MaterialTapTargetSize.padded,
        shape: const StadiumBorder(),
        textStyle: Theme.of(context)
            .textTheme
            .labelLarge
            ?.copyWith(fontSize: 12.5, fontWeight: FontWeight.w600),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
      ),
      icon: Icon(icon,
          size: 16, color: primary ? scheme.onPrimary : scheme.primary),
      label: Text(label),
    );
  }
}

class _PendingSelectionNotice extends StatelessWidget {
  const _PendingSelectionNotice(
      {required this.operations, required this.controls});
  final TargetOperationCoordinator operations;
  final ConnectionControlsBuilder controls;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final pending = operations.pending;
    final endpoint = pending?.endpoint;
    return ExperienceInfoStrip(
      child: OverflowBar(
        alignment: MainAxisAlignment.spaceBetween,
        overflowAlignment: OverflowBarAlignment.end,
        spacing: 8,
        children: [
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                  endpoint == null
                      ? text('正在核对操作记录', 'Checking the operation record')
                      : text('正在处理 ${targetEndpoint(endpoint)}',
                          'Processing ${targetEndpoint(endpoint)}'),
                  style: Theme.of(context).textTheme.labelLarge),
              Text(text('处理期间暂时无法切换目标。', 'Target selection is paused.')),
            ],
          ),
          TextButton(
            onPressed: pending == null
                ? null
                : () => TargetOperationPendingCard.showDetails(context,
                    coordinator: operations,
                    connectionControlsBuilder: controls),
            child: Text(text('查看处理结果', 'View operation result')),
          ),
        ],
      ),
    );
  }
}

class _AccessSetupPrompt extends StatelessWidget {
  const _AccessSetupPrompt({required this.layout, required this.onOpen});

  final AtlasPageLayout layout;
  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return DecoratedBox(
        decoration: BoxDecoration(
            border: Border.all(color: colors.surfaceContainerLowest),
            borderRadius: BorderRadius.circular(layout.radius),
            gradient: LinearGradient(
                begin: Alignment.topLeft,
                end: Alignment.bottomRight,
                colors: [
                  colors.surfaceContainerLowest,
                  Color.lerp(colors.surfaceContainerLowest,
                      colors.primaryContainer, .8)!
                ])),
        child: Padding(
            padding: EdgeInsets.all(layout.cardInset),
            child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: Container(
                          width: 54,
                          height: 54,
                          decoration: BoxDecoration(
                              color: colors.primaryContainer,
                              borderRadius: BorderRadius.circular(18)),
                          child: Icon(Icons.folder_open_rounded,
                              color: colors.primary, size: 29))),
                  const SizedBox(height: 16),
                  Text(text('先选择配置', 'Choose a configuration'),
                      style: theme.textTheme.titleLarge),
                  const SizedBox(height: 8),
                  Text(
                      text('每份配置单独保存访问记录。导入配置并连接后，就可以在这里查看应用访问的目标和线路。',
                          'Access records are kept separately for each configuration. Import one and connect to see the destinations your apps use and their routes.'),
                      style: theme.textTheme.bodyMedium?.copyWith(
                          color: colors.onSurfaceVariant, height: 1.55)),
                  const SizedBox(height: 22),
                  FilledButton.icon(
                      onPressed: onOpen,
                      style: FilledButton.styleFrom(
                          backgroundColor: colors.primary,
                          minimumSize: const Size(48, 48),
                          shape: RoundedRectangleBorder(
                              borderRadius: BorderRadius.circular(15))),
                      icon: const Icon(Icons.tune_rounded, size: 19),
                      label: Text(text('查看配置', 'Open configurations')))
                ])));
  }
}

class _InitialTargetRecords extends StatelessWidget {
  const _InitialTargetRecords(
      {required this.tunnelStatus, required this.actions});
  final TunnelStatusView? tunnelStatus;
  final Widget actions;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final state = tunnelStatus?.lifecycle.state;
    final (title, body) = switch (state) {
      TunnelLifecycleStateView.stopped => (
          text('连接后查看记录', 'Connect to see records'),
          text('连接后访问网站或应用，再回这里查看记录。',
              'Connect and use a website or app, then look here for its records.')
        ),
      TunnelLifecycleStateView.starting ||
      TunnelLifecycleStateView.stopping =>
        (
          text('等待连接状态更新', 'Waiting for the connection state'),
          text('连接状态正在变化。稍后刷新，或打开系统诊断。',
              'The connection is changing. Reload shortly or open System diagnostics.')
        ),
      TunnelLifecycleStateView.failed => (
          text('先检查连接状态', 'Check the connection state'),
          text('连接出现问题，尚无可展示的访问记录。请查看诊断，并使用上方的恢复操作。',
              'The connection needs attention and there are no access records to show. Open diagnostics and use the recovery action in the connection bar.')
        ),
      _ => (
          text('还没有访问记录', 'No access records yet'),
          text('访问网站或应用后刷新，也可以检查一个地址。',
              'Reload after browsing or check an address.')
        ),
    };
    return ExperienceMessage(
        key: const Key('target-list-initial-empty'),
        icon: Icons.travel_explore_outlined,
        title: title,
        body: body,
        action: actions);
  }
}

class _TargetResultRow extends StatelessWidget {
  const _TargetResultRow(
      {super.key,
      required this.target,
      required this.presentation,
      required this.inset,
      required this.current,
      required this.onTap,
      this.selected = false});
  final ActivityObservationTarget target;
  final TargetRecentPresentation presentation;
  final double inset;
  final bool current;
  final VoidCallback? onTap;
  final bool selected;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final color = targetRecentColor(context, presentation.category);
    final hasOrdinaryObservations =
        target.ordinaryItems.any((item) => item.observationOnly);
    final hasOtherOrdinaryEvidence =
        target.ordinaryItems.any((item) => !item.observationOnly);
    final observationOnly =
        hasOrdinaryObservations && !hasOtherOrdinaryEvidence;
    final uncertain = target.scopedOnly || observationOnly;
    final lastExit = target.scopedOnly
        ? lastRecordedTargetExit(context, target.scopedEntries)
        : null;
    final highlightPill =
        !uncertain && presentation.category != TargetResultCategory.unconfirmed;
    final identity = target.identity;
    final dense = NetPilotLayout.compactControlsOf(MediaQuery.sizeOf(context));
    final shownMark = TargetBrand.lookup(identity.value);
    final leading = identity.kind == 'domain'
        ? Container(
            width: dense ? 32 : 38,
            height: dense ? 32 : 38,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              color: selected
                  ? colors.surfaceContainerLowest
                  : colors.surfaceContainer,
              borderRadius: BorderRadius.circular(12),
            ),
            child: shownMark?.icon(dense ? 19 : 23) ??
                TargetDomainMark(host: identity.value, size: dense ? 16 : 19),
          )
        : const ExperienceIconTile(Icons.dns_outlined, size: 36);
    final recent = target.ordinarySummary?.recentResult;
    final compact = current &&
        presentation.path != null &&
        !uncertain &&
        !target.hasScoped &&
        recent != null &&
        (recent.outcome == 'failure' || recent.outcome == 'success') &&
        (recent.level == 'dial' || recent.level == 'bidirectional') &&
        MediaQuery.textScalerOf(context).scale(1) <= 1.3;
    final plainObservation = observationOnly &&
        recent == null &&
        !target.hasScoped &&
        MediaQuery.textScalerOf(context).scale(1) <= 1.3;
    if (compact || plainObservation) {
      final failed = recent?.outcome == 'failure';
      final label = plainObservation
          ? targetText(context, '仅观察', 'Observed')
          : failed
              ? targetText(context, '需关注', 'Attention')
              : recent?.level == 'bidirectional'
                  ? targetText(context, '双向收发', 'Two-way data')
                  : targetText(context, '连接已建立', 'Connected');
      final statusLabel = plainObservation
          ? targetText(context, '按原配置观察，应用访问待确认',
              'Original route observed. App access unconfirmed.')
          : presentation.label;
      final statusColor = plainObservation
          ? colors.onSurfaceVariant
          : failed
              ? colors.error
              : const Color(0xff008269);
      final events = target.ordinarySummary!.retainedEventCount;
      final status = Tooltip(
          message: statusLabel,
          excludeFromSemantics: true,
          child: Semantics(
              label: statusLabel,
              excludeSemantics: true,
              child: Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
                  decoration: BoxDecoration(
                      color: statusColor.withValues(alpha: .08),
                      borderRadius: BorderRadius.circular(8)),
                  child: Text(label,
                      style: Theme.of(context).textTheme.labelSmall?.copyWith(
                          fontWeight: FontWeight.w600,
                          color: statusColor,
                          height: 1.35)))));
      final eventCount = Text(
          targetText(context, '$events 条记录',
              events == 1 ? '1 event' : '$events events'),
          style: Theme.of(context)
              .textTheme
              .bodySmall
              ?.copyWith(color: colors.onSurfaceVariant));
      final titleStyle = Theme.of(context).textTheme.titleMedium?.copyWith(
          color: selected ? colors.primary : colors.onSurface,
          fontSize: dense ? 13 : 14,
          fontWeight: dense ? FontWeight.w600 : FontWeight.w700);
      final address = TargetAddress(
          target: identity,
          inlineProtocol: true,
          observedPath: presentation.path,
          style: titleStyle);
      return Semantics(
          button: true,
          enabled: onTap != null,
          selected: selected,
          child: Material(
              color: selected ? colors.primaryContainer : Colors.transparent,
              borderRadius: BorderRadius.circular(14),
              child: InkWell(
                onTap: onTap,
                borderRadius: BorderRadius.circular(14),
                child: ConstrainedBox(
                    constraints: BoxConstraints(minHeight: dense ? 56 : 66),
                    child: Padding(
                      padding: EdgeInsets.symmetric(
                          horizontal: inset, vertical: dense ? 6 : 9),
                      child: LayoutBuilder(builder: (context, box) {
                        final room = box.maxWidth /
                            MediaQuery.textScalerOf(context).scale(1);
                        // Keep longer host names readable in the narrow list
                        // beside a detail pane, including addresses with IPv6.
                        final textWidth = TextPainter.computeWidth(
                          text:
                              TextSpan(text: identity.value, style: titleStyle),
                          textScaler: MediaQuery.textScalerOf(context),
                          textDirection: Directionality.of(context),
                        );
                        final stacked = room < 218 ||
                            textWidth >
                                box.maxWidth * .64 -
                                    (room > 238 ? (dense ? 40 : 46) : 0) -
                                    29;
                        return Row(children: [
                          if (room > 238) ...[
                            leading,
                            const SizedBox(width: 8)
                          ],
                          Expanded(
                              child: stacked
                                  ? Column(
                                      crossAxisAlignment:
                                          CrossAxisAlignment.start,
                                      children: [
                                          address,
                                          const SizedBox(height: 5),
                                          Wrap(
                                              spacing: 8,
                                              crossAxisAlignment:
                                                  WrapCrossAlignment.center,
                                              children: [status, eventCount]),
                                        ])
                                  : address),
                          if (!stacked) ...[
                            const SizedBox(width: 6),
                            ConstrainedBox(
                                constraints: BoxConstraints(
                                    maxWidth: box.maxWidth * .36),
                                child: Column(
                                    mainAxisSize: MainAxisSize.min,
                                    crossAxisAlignment: CrossAxisAlignment.end,
                                    children: [
                                      status,
                                      const SizedBox(height: 3),
                                      eventCount
                                    ])),
                          ],
                          const SizedBox(width: 6),
                          Icon(
                              onTap == null
                                  ? Icons.lock_outline_rounded
                                  : Icons.chevron_right_rounded,
                              size: 17,
                              color: colors.onSurfaceVariant),
                        ]);
                      }),
                    )),
              )));
    }
    final statusRow = Row(
      mainAxisSize: highlightPill ? MainAxisSize.min : MainAxisSize.max,
      children: [
        Icon(uncertain ? Icons.info_outline_rounded : presentation.icon,
            color: uncertain ? colors.onSurfaceVariant : color, size: 14),
        const SizedBox(width: 5),
        Flexible(
            child: Text(
                target.scopedOnly
                    ? targetText(
                        context, '访问结果待确认', 'Access outcome unconfirmed')
                    : observationOnly
                        ? targetText(context, '按原配置观察，访问待确认',
                            'Original route observed. Access unconfirmed.')
                        : presentation.label,
                style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: uncertain ? colors.onSurfaceVariant : color,
                    fontWeight:
                        highlightPill ? FontWeight.w600 : FontWeight.w500))),
      ],
    );
    final tile = ListTile(
      enabled: onTap != null,
      selected: selected,
      leading:
          MediaQuery.textScalerOf(context).scale(1) <= 1.3 ? leading : null,
      minLeadingWidth: 36,
      horizontalTitleGap: 10,
      contentPadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 5),
      title: TargetAddress(
          target: target.identity,
          inlineProtocol: true,
          style: Theme.of(context).textTheme.titleMedium?.copyWith(
                color: selected ? colors.primary : colors.onSurface,
                fontWeight: FontWeight.w700,
              )),
      subtitle: Padding(
          padding: const EdgeInsets.only(top: 3),
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Wrap(
              spacing: 6,
              runSpacing: 4,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                highlightPill
                    ? DecoratedBox(
                        decoration: BoxDecoration(
                          color: color.withValues(alpha: .085),
                          borderRadius: BorderRadius.circular(9),
                        ),
                        child: Padding(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 6, vertical: 2),
                          child: statusRow,
                        ),
                      )
                    : statusRow,
                if (presentation.path != null)
                  Text(
                    '${targetText(context, '观察路径', 'Observed path')}: ${presentation.path}',
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                          color: colors.onSurfaceVariant,
                        ),
                  ),
              ],
            ),
            if (hasOrdinaryObservations && hasOtherOrdinaryEvidence) ...[
              const SizedBox(height: 2),
              Text(
                  targetText(context, '仅观察 · 原配置行为',
                      'Observation only · original configuration behavior'),
                  style: Theme.of(context).textTheme.bodySmall),
            ],
            if (target.hasScoped) ...[
              const SizedBox(height: 2),
              Text(
                  targetText(
                      context,
                      target.hasOrdinary
                          ? '连接与选路记录'
                          : lastExit == null
                              ? '选路记录'
                              : '上次出口 · $lastExit',
                      target.hasOrdinary
                          ? 'Connection and routing records'
                          : lastExit == null
                              ? 'Routing history'
                              : 'Last exit · $lastExit'),
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: Theme.of(context).textTheme.bodySmall),
            ],
          ])),
      trailing: onTap == null
          ? const Icon(Icons.lock_outline_rounded,
              size: 16, color: NetPilotTheme.graphMuted)
          : Icon(Icons.chevron_right_rounded,
              size: 18, color: colors.onSurfaceVariant),
      onTap: onTap,
    );
    if (onTap == null) {
      return Semantics(
          button: true,
          enabled: false,
          child: ColoredBox(
            color: colors.surfaceContainerLow,
            child: tile,
          ));
    }
    if (!selected) return tile;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 4),
      child: Material(
        color: colors.primaryContainer,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(NetPilotRadii.control),
          side: BorderSide(color: colors.primary.withValues(alpha: .3)),
        ),
        clipBehavior: Clip.antiAlias,
        child: Stack(children: [
          tile,
          PositionedDirectional(
            start: 0,
            top: 7,
            bottom: 7,
            width: 3,
            child: ColoredBox(color: colors.primary),
          ),
        ]),
      ),
    );
  }
}

class _AdaptiveVisitDetail extends StatefulWidget {
  const _AdaptiveVisitDetail(
      {required this.initial,
      required this.nearby,
      required this.builder,
      required this.controls,
      required this.profileId,
      this.operations});
  final TargetIdentityView initial;
  final List<TargetIdentityView> nearby;
  final TargetOperationCoordinator? operations;
  final ConnectionControlsBuilder controls;
  final String profileId;
  final Widget Function(TargetIdentityView) builder;
  @override
  State<_AdaptiveVisitDetail> createState() => _AdaptiveVisitDetailState();
}

class _AdaptiveVisitDetailState extends State<_AdaptiveVisitDetail> {
  late TargetIdentityView selected = widget.initial;
  @override
  Widget build(BuildContext context) {
    final operations = widget.operations;
    return operations == null
        ? _body(context)
        : ListenableBuilder(
            listenable: operations, builder: (context, _) => _body(context));
  }

  Widget _body(BuildContext context) => LayoutBuilder(builder: (context, box) {
        final ops = widget.operations;
        final locked = _ownsPendingSelection(ops, widget.profileId, selected);
        final theme = Theme.of(context);
        final colors = theme.colorScheme;
        final wide = box.maxWidth >= 760 &&
            box.maxHeight >= 340 &&
            MediaQuery.textScalerOf(context).scale(16) <= 24;
        return Material(
            color: colors.surface,
            child: Row(children: [
              if (wide)
                DecoratedBox(
                  decoration: BoxDecoration(
                    color: colors.surfaceContainerLowest,
                  ),
                  child: SizedBox(
                      key: const Key('visit-companion-list'),
                      width: (box.maxWidth * .33).clamp(236, 360).toDouble(),
                      child: SafeArea(
                          child: Column(
                              crossAxisAlignment: CrossAxisAlignment.stretch,
                              children: [
                            Padding(
                                padding:
                                    const EdgeInsets.fromLTRB(14, 12, 14, 10),
                                child: Row(
                                  children: [
                                    Expanded(
                                      child: Text(
                                          targetText(
                                              context, '最近访问', 'Recent visits'),
                                          style: theme.textTheme.titleMedium),
                                    ),
                                    ExperienceStatusPill(
                                      label: '${widget.nearby.length}',
                                      tone: ExperienceTone.neutral,
                                    ),
                                  ],
                                )),
                            if (locked && ops != null)
                              _PendingSelectionNotice(
                                  operations: ops, controls: widget.controls),
                            Divider(height: 1, color: colors.outlineVariant),
                            Expanded(
                                child: ListView.separated(
                                    padding: const EdgeInsets.all(8),
                                    itemCount: widget.nearby.length,
                                    separatorBuilder: (_, __) =>
                                        const SizedBox(height: 4),
                                    itemBuilder: (context, index) {
                                      final t = widget.nearby[index];
                                      final active = t == selected;
                                      return Material(
                                        color: active
                                            ? colors.primaryContainer
                                            : Colors.transparent,
                                        shape: RoundedRectangleBorder(
                                          borderRadius: BorderRadius.circular(
                                              NetPilotRadii.control),
                                          side: active
                                              ? BorderSide(
                                                  color: colors.primary
                                                      .withValues(alpha: .30))
                                              : BorderSide.none,
                                        ),
                                        clipBehavior: Clip.antiAlias,
                                        child: ListTile(
                                            enabled: !locked || active,
                                            selected: active,
                                            dense: true,
                                            title: Text(
                                              t.value,
                                              maxLines: 1,
                                              overflow: TextOverflow.ellipsis,
                                              style: theme.textTheme.titleSmall
                                                  ?.copyWith(
                                                color: active
                                                    ? colors.onPrimaryContainer
                                                    : colors.onSurface,
                                              ),
                                            ),
                                            subtitle: Text(
                                              '${targetProtocol(context, t)} · ${t.port}',
                                              style: theme.textTheme.labelSmall
                                                  ?.copyWith(
                                                color: colors.onSurfaceVariant,
                                              ),
                                            ),
                                            onTap: locked && !active
                                                ? null
                                                : () => setState(
                                                    () => selected = t)),
                                      );
                                    }))
                          ]))),
                ),
              if (wide) VerticalDivider(width: 1, color: colors.outlineVariant),
              Expanded(
                  key: const ValueKey('visit-detail-pane'),
                  child: widget.builder(selected))
            ]));
      });
}
