import 'package:flutter/material.dart';
import 'daily_match_card.dart';
import '../bridge/control_v1_enhancement_grants.dart';
import '../rules/ordinary_traffic_scope.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/control_v1_errors.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/models.dart';
import '../bridge/scoped_target_transfer_models.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/target_verification_models.dart';
import '../bridge/temporary_target_route_models.dart';
import '../bridge/scoped_temporary_target_authorization.dart';
import 'temporary_target_route_panel.dart';
import 'temporary_target_route_review_page.dart';
import 'target_verification_page.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../design/spatial_interaction.dart';
import 'target_evidence_presentation.dart';
import 'target_transfer_panel.dart';
import 'target_recent_result.dart';
import 'target_diagnosis.dart';
import '../diagnostics/value_formatters.dart' show formatThroughputBps;
import 'target_operation_coordinator.dart';
import 'target_operation_pending_card.dart';
import 'enhancement_target_cache_page.dart';
import 'activity_observation_projection.dart';
import 'scoped_target_result_panel.dart';

class TargetDetailsPage extends StatefulWidget {
  const TargetDetailsPage(
      {super.key,
      required this.client,
      required this.profile,
      required this.target,
      required this.connectionControlsBuilder,
      required this.onOpenDiagnostics,
      required this.onChanged,
      required this.isCurrentOwner,
      this.authority,
      this.targetOperations,
      this.onOpenEnhancementGrant,
      this.dailyRoutingClient,
      this.onOpenDailyRule,
      this.readDailyTunnelStatus,
      this.verificationClient,
      this.temporaryClient,
      this.loadTemporaryAuthoritySource,
      this.reviewedConfigurationRevision = '',
      this.prioritizeRoutingHistory = false,
      this.troubleshooting = false,
      this.resolveOwnerPackage,
      this.onOpenAppScope,
      this.embedded = false,
      this.sharedScopePage,
      this.nowUnixMs});
  final TargetEvidenceClientPort client;
  final ProfileView profile;
  final TargetIdentityView target;
  final ConnectionControlsBuilder connectionControlsBuilder;
  final VoidCallback onOpenDiagnostics;
  final ValueChanged<CoreStateVersionView> onChanged;
  final bool Function() isCurrentOwner;
  final Listenable? authority;
  final TargetOperationCoordinator? targetOperations;
  final ValueChanged<TargetIdentityView>? onOpenEnhancementGrant;
  final EnhancementGrantClientPort? dailyRoutingClient;
  final ValueChanged<DailyRuleHint>? onOpenDailyRule;
  final TunnelStatusView? Function()? readDailyTunnelStatus;
  final TargetVerificationClientPort? verificationClient;
  final TemporaryTargetRouteClientPort? temporaryClient;
  final TemporaryTargetAuthoritySource? loadTemporaryAuthoritySource;
  final String reviewedConfigurationRevision;
  final bool prioritizeRoutingHistory;
  final bool troubleshooting;
  final Future<String?> Function(OrdinaryTargetObservationView)?
      resolveOwnerPackage;
  final ValueChanged<String>? onOpenAppScope;
  final bool embedded;

  /// Snapshot whose scope notice is already visible in the adjacent list.
  final TargetEvidencePageView? sharedScopePage;
  final int? nowUnixMs;

  @override
  State<TargetDetailsPage> createState() => _TargetDetailsPageState();
}

class _TargetDetailsPageState extends State<TargetDetailsPage> {
  TargetEvidencePageView? _page;
  final _items = <TargetEvidenceItemView>[];
  EnhancementTargetCachePage? _scopedPage;
  final _scopedEntries = <pb.RuntimeEnhancementTargetCacheEntry>[];
  bool _scopedLoading = false, _scopedLoadingMore = false;
  String? _scopedError;
  bool _loading = false,
      _loadingMore = false,
      _sending = false,
      _confirming = false;
  bool _managementOpen = false, _needsReview = false;
  String? _error;
  ({String attempt, String package})? _appOwner;
  TargetClearResultView? _cleared;
  ({TargetClearCommandView command, NetPilotMutationHandle handle})?
      get _pending {
    final intent = widget.targetOperations?.pending;
    return intent != null &&
            intent.isClear &&
            intent.profileId == widget.profile.id &&
            intent.target == widget.target
        ? (command: intent.clearCommand, handle: intent.clearHandle)
        : null;
  }

  CoreStateVersionView? _minimumVersion;
  int _generation = 0;
  int? _explicitMatchRefreshGeneration;
  int _dailyMatchRefresh = 0;
  late bool _lastOwnerCurrent;
  DailyMatchCatalog? _lastDailyCatalog;
  (String, pb.EnhancementGrantRuleChoice)? _resolvedRule;

  bool get _ownerCurrent => widget.isCurrentOwner();
  DailyMatchCatalog? get _dailyCatalog =>
      dailyMatchCatalog(widget.readDailyTunnelStatus?.call(), widget.profile);
  EnhancementTargetCacheClientPort? get _scopedClient =>
      widget.targetOperations?.enhancementCacheClient;
  bool _sharesScopeNotice(TargetEvidencePageView detail) {
    final list = widget.sharedScopePage;
    if (!widget.embedded ||
        list == null ||
        !_ownerCurrent ||
        _error != null ||
        _scopedError != null ||
        _loading ||
        _scopedLoading ||
        !{'current', 'retained'}.contains(detail.scopeStatus)) {
      return false;
    }
    final scope = detail.scope;
    final other = list.scope;
    return scope != null &&
        other != null &&
        detail.sourceStateVersion.sameLineage(list.sourceStateVersion) &&
        detail.profileId == list.profileId &&
        detail.configurationRevision == list.configurationRevision &&
        detail.currentNetworkVerified == list.currentNetworkVerified &&
        detail.scopeStatus == list.scopeStatus &&
        detail.observationOnly == list.observationOnly &&
        detail.retention.retainedScopeOnly ==
            list.retention.retainedScopeOnly &&
        scope.profileId == other.profileId &&
        scope.profileContentSha256 == other.profileContentSha256 &&
        scope.configurationRevision == other.configurationRevision &&
        scope.policySha256 == other.policySha256 &&
        scope.pathGraphSha256 == other.pathGraphSha256 &&
        scope.identitySha256 == other.identitySha256 &&
        scope.epoch == other.epoch &&
        scope.networkContextId == other.networkContextId &&
        scope.dnsContextId == other.dnsContextId;
  }

  bool get _mutationBlocked => _sending;
  bool get _canOpenAction =>
      _ownerCurrent &&
      !_mutationBlocked &&
      !_confirming &&
      widget.targetOperations?.busy != true;
  String text(String zh, String en) => targetText(context, zh, en);

  late final VoidCallback _cancelInitialRead;
  bool _waitingForEntrance = true;

  @override
  void initState() {
    super.initState();
    _lastOwnerCurrent = _ownerCurrent;
    _lastDailyCatalog = _dailyCatalog;
    widget.authority?.addListener(_authorityChanged);
    widget.targetOperations?.addListener(_targetOperationChanged);
    _cancelInitialRead = runAfterRouteTransition(context, () {
      setState(() => _waitingForEntrance = false);
      _load();
    });
  }

  @override
  void didUpdateWidget(TargetDetailsPage oldWidget) {
    super.didUpdateWidget(oldWidget);
    _lastDailyCatalog = _dailyCatalog;
    if (oldWidget.authority != widget.authority) {
      oldWidget.authority?.removeListener(_authorityChanged);
      widget.authority?.addListener(_authorityChanged);
      _authorityChanged();
    }
    if (oldWidget.targetOperations != widget.targetOperations) {
      oldWidget.targetOperations?.removeListener(_targetOperationChanged);
      widget.targetOperations?.addListener(_targetOperationChanged);
    }
    if (oldWidget.profile.id != widget.profile.id ||
        oldWidget.profile.contentSha256 != widget.profile.contentSha256 ||
        oldWidget.target != widget.target ||
        oldWidget.reviewedConfigurationRevision !=
            widget.reviewedConfigurationRevision ||
        oldWidget.client != widget.client ||
        oldWidget.targetOperations?.enhancementCacheClient != _scopedClient) {
      _generation++;
      _page = null;
      _items.clear();
      _scopedPage = null;
      _scopedEntries.clear();
      _minimumVersion = null;
      _cleared = null;
      _needsReview = false;
      _loading = false;
      _loadingMore = false;
      _scopedLoading = false;
      _scopedLoadingMore = false;
      _error = null;
      _scopedError = null;
      _lastOwnerCurrent = _ownerCurrent;
      _load();
    }
  }

  @override
  void dispose() {
    _cancelInitialRead();
    widget.authority?.removeListener(_authorityChanged);
    widget.targetOperations?.removeListener(_targetOperationChanged);
    super.dispose();
  }

  void _targetOperationChanged() {
    if (mounted) setState(() {});
  }

  void _authorityChanged() {
    if (!mounted) return;
    final current = _ownerCurrent;
    final catalog = _dailyCatalog;
    if (current == _lastOwnerCurrent) {
      if (catalog != _lastDailyCatalog) {
        setState(() => _lastDailyCatalog = catalog);
      }
      return;
    }
    _lastOwnerCurrent = current;
    _lastDailyCatalog = catalog;
    if (!current) {
      _generation++;
      setState(() {
        _loading = false;
        _loadingMore = false;
        _scopedLoading = false;
        _scopedLoadingMore = false;
      });
    } else {
      _load();
    }
  }

  Future<void> _load({bool refreshDailyMatch = false}) async {
    if (_waitingForEntrance || _mutationBlocked || !_ownerCurrent) return;
    final generation = ++_generation;
    final profile = widget.profile;
    final target = widget.target;
    final client = widget.client;
    final scopedClient = _scopedClient;
    final revision = widget.reviewedConfigurationRevision;
    final minimum = _minimumVersion;
    bool current() =>
        mounted &&
        generation == _generation &&
        _ownerCurrent &&
        widget.profile.id == profile.id &&
        widget.profile.contentSha256 == profile.contentSha256 &&
        widget.target == target &&
        widget.reviewedConfigurationRevision == revision &&
        widget.client == client &&
        _scopedClient == scopedClient;
    setState(() {
      _appOwner = null;
      if (refreshDailyMatch) _explicitMatchRefreshGeneration = generation;
      _loading = true;
      _loadingMore = false;
      _error = null;
      _scopedLoading = scopedClient != null;
      _scopedLoadingMore = false;
      _scopedError = null;
      if (scopedClient == null) {
        _scopedPage = null;
        _scopedEntries.clear();
      }
    });
    Future<void> ordinaryRead() async {
      try {
        final page = await client.targetDetails(profile.id, target,
            minimumStateVersion: minimum);
        if (!current()) return;
        if (page.profileId != profile.id ||
            page.selectedTarget != target ||
            revision.isNotEmpty && page.configurationRevision != revision ||
            minimum != null && !page.sourceStateVersion.covers(minimum)) {
          throw const FormatException('target detail owner or version differs');
        }
        setState(() {
          _page = page;
          _items
            ..clear()
            ..addAll(page.items);
          _needsReview = false;
        });
        final lookup = widget.resolveOwnerPackage;
        if (lookup != null && widget.onOpenAppScope != null) {
          final events = page.items
              .map((item) => item.ordinaryEvent ?? item.detail?.rawEvent)
              .whereType<TargetRawEventView>()
              .toList()
            ..sort((a, b) => (_ordinaryObservedUnixMs(b) ?? 0)
                .compareTo(_ordinaryObservedUnixMs(a) ?? 0));
          final event = events.firstOrNull;
          final meta = event?.ordinaryObservation;
          if (event != null && meta != null && meta.uid != null) {
            try {
              final package = await lookup(meta);
              if (package != null && current()) {
                setState(() =>
                    _appOwner = (attempt: event.attemptId, package: package));
              }
            } catch (_) {/* Android attribution is optional. */}
          }
        }
      } catch (_) {
        if (current()) setState(() => _error = 'read');
      } finally {
        if (current()) setState(() => _loading = false);
      }
    }

    Future<void> scopedRead() async {
      if (scopedClient == null) return;
      try {
        final page = await scopedClient.read(profile.id,
            target: target, limit: 2, minimumStateVersion: minimum);
        if (!current()) return;
        _validateScopedPage(page, minimum);
        setState(() {
          _scopedPage = page;
          _scopedEntries
            ..clear()
            ..addAll(page.facts.entries);
        });
      } catch (_) {
        if (current()) setState(() => _scopedError = 'read');
      } finally {
        if (current()) setState(() => _scopedLoading = false);
      }
    }

    await Future.wait([ordinaryRead(), scopedRead()]);
    if (refreshDailyMatch && current()) {
      setState(() {
        _explicitMatchRefreshGeneration = null;
        _dailyMatchRefresh++;
      });
    }
  }

  void _validateScopedPage(
      EnhancementTargetCachePage page, CoreStateVersionView? minimum) {
    final version = CoreStateVersionView(
        lineage: page.facts.sourceStateVersion.lineage,
        generation: page.facts.sourceStateVersion.generation.toInt());
    if (page.facts.profileId != widget.profile.id ||
        page.target != widget.target ||
        !page.facts.hasSelectedTarget() ||
        enhancementCacheTargetView(page.facts.selectedTarget) !=
            widget.target ||
        minimum != null && !version.covers(minimum) ||
        page.facts.entries.any((entry) =>
            enhancementCacheTargetView(entry.target) != widget.target)) {
      throw const FormatException(
          'scoped target detail owner or version differs');
    }
  }

  Future<void> _moreScoped() async {
    final page = _scopedPage;
    final client = _scopedClient;
    if (_scopedLoading ||
        _scopedLoadingMore ||
        _mutationBlocked ||
        !_ownerCurrent ||
        page == null ||
        page.complete ||
        client == null) {
      return;
    }
    final generation = _generation;
    setState(() {
      _scopedLoadingMore = true;
      _scopedError = null;
    });
    try {
      final next = await client.next(page);
      if (!mounted ||
          generation != _generation ||
          !_ownerCurrent ||
          client != _scopedClient) {
        return;
      }
      _validateScopedPage(next, _minimumVersion);
      if (!next.continues(page)) {
        throw const FormatException(
            'scoped target details continuation differs');
      }
      ActivityObservationProjection.fromLoaded(
          scopedPage: next,
          scopedEntries: [..._scopedEntries, ...next.facts.entries]);
      setState(() {
        _scopedPage = next;
        _scopedEntries.addAll(next.facts.entries);
      });
    } catch (_) {
      if (mounted && generation == _generation) {
        setState(() => _scopedError = 'more');
      }
    } finally {
      if (mounted && generation == _generation) {
        setState(() => _scopedLoadingMore = false);
      }
    }
  }

  Future<void> _openScopedManagement() async {
    final client = _scopedClient;
    final operations = widget.targetOperations;
    if (!_canOpenAction || client == null || operations == null) return;
    final profile = widget.profile;
    final target = widget.target;
    await Navigator.of(context).push<void>(MaterialPageRoute(
        builder: (_) => EnhancementTargetCachePageWidget(
            client: client,
            operations: operations,
            profileId: profile.id,
            profileName: profile.sourceName,
            target: target,
            isCurrent: widget.isCurrentOwner,
            authority: widget.authority,
            onChanged: (version) {
              if (!mounted) return;
              if (widget.profile.id == profile.id &&
                  widget.profile.contentSha256 == profile.contentSha256 &&
                  widget.target == target) {
                _minimumVersion = version;
              }
              widget.onChanged(version);
            },
            connectionControlsBuilder: widget.connectionControlsBuilder)));
    if (mounted &&
        _ownerCurrent &&
        widget.profile.id == profile.id &&
        widget.profile.contentSha256 == profile.contentSha256 &&
        widget.target == target) {
      await _load();
    }
  }

  Future<void> _more() async {
    final page = _page;
    if (_loading ||
        _loadingMore ||
        _mutationBlocked ||
        !_ownerCurrent ||
        page == null ||
        page.complete) {
      return;
    }
    final generation = _generation;
    setState(() {
      _loadingMore = true;
      _error = null;
    });
    try {
      final next = await widget.client.nextPage(page);
      if (!mounted || generation != _generation || !_ownerCurrent) return;
      if (next.snapshotId != page.snapshotId ||
          next.sourceStateVersion != page.sourceStateVersion ||
          next.profileId != page.profileId ||
          next.configurationRevision != page.configurationRevision ||
          next.selectedTarget != widget.target ||
          next.offset != page.offset + page.items.length ||
          next.totalRetainedItems != page.totalRetainedItems) {
        throw const FormatException('target details continuation differs');
      }
      setState(() {
        _page = next;
        _items.addAll(next.items);
      });
    } catch (_) {
      if (mounted && generation == _generation) setState(() => _error = 'more');
    } finally {
      if (mounted && generation == _generation) {
        setState(() => _loadingMore = false);
      }
    }
  }

  TargetClearCommandView? _clearCommand({bool ordinary = false}) {
    if (widget.targetOperations?.canCreate != true ||
        widget.client is! PreparedTargetClearClientPort) {
      return null;
    }
    final page = _page;
    final scope = page?.scope;
    if (!_ownerCurrent ||
        _needsReview ||
        _error != null ||
        _loading ||
        _mutationBlocked ||
        _confirming ||
        page == null ||
        _items.isEmpty ||
        !page.targetFound) {
      return null;
    }
    final ordinaryItems = _items.where((item) => item.observationOnly).toList();
    if (ordinary || _items.every((item) => item.observationOnly)) {
      if (ordinaryItems.isEmpty) {
        return null;
      }
      final subject = ordinaryItems.first.observationSourceSha256;
      if (subject.isEmpty ||
          ordinaryItems
              .any((item) => item.observationSourceSha256 != subject)) {
        return null;
      }
      return TargetClearCommandView(
          profileId: page.profileId,
          configurationRevision: page.configurationRevision,
          scopeIdentitySha256: '',
          scopeEpoch: 0,
          target: widget.target,
          targetEpoch: 0,
          observationOnly: true,
          observationSourceSha256: subject,
          expectedStateVersion: page.sourceStateVersion);
    }
    if (scope == null ||
        !{'retained', 'current'}.contains(page.scopeStatus) ||
        scope.profileContentSha256 != widget.profile.contentSha256) {
      return null;
    }
    return TargetClearCommandView(
        profileId: page.profileId,
        configurationRevision: page.configurationRevision,
        scopeIdentitySha256: scope.identitySha256,
        scopeEpoch: scope.epoch,
        target: widget.target,
        targetEpoch:
            _items.firstWhere((item) => !item.observationOnly).target.epoch);
  }

  Future<void> _clear({bool ordinary = false}) async {
    final command = _clearCommand(ordinary: ordinary);
    if (command == null) return;
    setState(() => _confirming = true);
    final accepted = await showDialog<bool>(
        context: context,
        builder: (context) => connectionAwareDialog(context,
            controlsBuilder: widget.connectionControlsBuilder,
            child: AlertDialog(
                scrollable: true,
                title: Text(text(
                    command.observationOnly ? '清除这个目标的普通连接记录？' : '清除这个目标的学习记录？',
                    command.observationOnly
                        ? 'Clear this target’s connection records?'
                        : 'Clear this target’s learned records?')),
                content: Text(
                    '${targetEndpoint(command.target)} · ${targetProtocol(context, command.target)}\n\n${command.observationOnly ? text('只清除当前所示的普通连接记录。自动选路线索未改变；原配置、既有连接和线路选择不变。', 'Only the connection records shown here are cleared. Automatic routing clues are not changed. Configuration, established connections and routing are unchanged.') : text('只清除这份配置与所示网络范围内的目标记忆。后续新连接会重新选择；现有连接、其他目标和持久规则不会因此改写。', 'Only this target’s learning in the displayed configuration and network scope is cleared. New connections will select again; existing connections, other targets, and persistent rules are not rewritten.')}'),
                actions: [
                  TextButton(
                      onPressed: () => Navigator.pop(context, false),
                      child: Text(text('取消', 'Cancel'))),
                  FilledButton(
                      key: const Key('target-clear-confirm'),
                      onPressed: () => Navigator.pop(context, true),
                      child: Text(text('清除这个目标', 'Clear this target')))
                ])));
    if (!mounted) return;
    setState(() => _confirming = false);
    if (accepted != true || !_ownerCurrent) return;
    setState(() {
      _sending = true;
      _error = null;
      _cleared = null;
    });
    try {
      final commit = await widget.targetOperations!.clear(command,
          profileDisplayName: widget.profile.sourceName,
          isCurrentOwner: () => _ownerCurrent);
      if (!mounted) return;
      await _committed(command, commit);
    } on NetPilotMutationPendingException {
      if (mounted) {
        setState(() {
          _error = 'pending';
        });
      }
    } catch (_) {
      if (mounted) {
        setState(() {
          _needsReview = true;
          _error = 'clear';
        });
      }
    } finally {
      if (mounted) setState(() => _sending = false);
    }
  }

  Future<void> _query() async {
    final pending = _pending;
    if (pending == null || _sending) return;
    setState(() {
      _sending = true;
      _error = null;
    });
    try {
      final operations = widget.targetOperations!;
      await operations.refresh();
      if (!mounted) return;
      final outcome = operations.clearStatus;
      if (outcome == null) {
        if (operations.clearCommit != null) {
          await _committed(pending.command, operations.clearCommit!);
          return;
        }
        setState(() => _error = 'pending');
        return;
      }
      if (outcome.status.state ==
          common.MutationState.MUTATION_STATE_COMMITTED) {
        final result = outcome.result;
        final version = outcome.status.stateVersion;
        if (result == null || version == null) {
          throw const FormatException('committed clear omitted its result');
        }
        await _committed(
            pending.command,
            TargetClearCommitView(
                commit: RuntimeMutationCommit(
                    profileId: pending.command.profileId,
                    handle: pending.handle,
                    stateVersion: version),
                result: result));
      } else if (outcome.status.isTerminal) {
        setState(() {
          _needsReview = true;
          _error = 'terminal';
        });
      } else {
        setState(() => _error = 'pending');
      }
    } on TargetClearRejectedException {
      if (mounted) {
        setState(() {
          _needsReview = true;
          _error = 'clear';
        });
      }
    } catch (_) {
      if (mounted) setState(() => _error = 'pending');
    } finally {
      if (mounted) setState(() => _sending = false);
    }
  }

  Future<void> _committed(
      TargetClearCommandView command, TargetClearCommitView value) async {
    final result = value.result;
    if (value.commit.profileId != command.profileId ||
        result.configurationRevision != command.configurationRevision ||
        result.target != command.target ||
        result.scopeIdentitySha256 != command.scopeIdentitySha256 ||
        result.scopeEpoch != command.scopeEpoch ||
        result.observationOnly != command.observationOnly ||
        result.previousTargetEpoch != command.targetEpoch ||
        (command.observationOnly
            ? result.targetEpoch != 0 ||
                result.appliesToNewConnections ||
                result.observationSourceSha256.isEmpty
            : result.targetEpoch <= command.targetEpoch)) {
      throw const FormatException(
          'target clear result belongs to another command');
    }
    setState(() {
      _cleared = result;
      _sending = false;
      _minimumVersion = value.commit.stateVersion;
      _page = null;
      _items.clear();
    });
    widget.onChanged(value.commit.stateVersion);
    if (_ownerCurrent) await _load();
  }

  String _errorMessage() => switch (_error) {
        'comparison' => text('临时修复尚未提交。配置、网络或原访问记录可能已变化，请重新读取后验证。',
            'No temporary repair was submitted. The configuration, network or original observation may have changed. Reload and verify again.'),
        'pending' => text('结果尚未确认。请查询同一次清除操作，不要再次清除；当前目标和操作回执仍保留。',
            'The outcome is not confirmed. Query the same clear operation instead of clearing again. Its target and receipt are retained.'),
        'terminal' => text('原回执已无法确认成功。请重新读取这个目标的当前记录并核对；不能把回执过期或淘汰当作已清除。',
            'The original receipt cannot confirm success. Reload and inspect this target’s current records. An expired or evicted receipt does not mean records were cleared.'),
        'clear' => text('清除未能确认，或者目标范围已变化。请重新读取并审阅当前目标，勿重复提交旧请求。',
            'The clear could not be confirmed, or the target scope changed. Reload and review the target; do not replay the old request.'),
        'more' => text('后续分页读取失败，已加载内容仍属于原快照。可重试分页或重新读取。',
            'The next page failed. Loaded content still belongs to the original snapshot. Retry the page or reload.'),
        _ => _cleared != null
            ? text('清除已确认，但刷新失败。请重新读取，不要重复清除。',
                'The clear was confirmed, but refresh failed. Reload; do not clear again.')
            : text('读取失败。已显示的内容没有更新，这不代表目标正常或没有记录。',
                'The read failed. Displayed content was not refreshed; this does not mean the target works or has no records.'),
      };

  Future<void> _verify() async {
    if (!_canOpenAction) return;
    final client = widget.verificationClient;
    final operations = widget.targetOperations;
    if (client == null || operations == null) return;
    final observedQuic = recordedQUIC(_scopedEntries
        .where((entry) => entry.target == enhancementCacheTarget(widget.target))
        .expand((entry) => entry.datagramAttempts));
    final observations = _items.where((item) {
      final raw = item.detail?.rawEvent;
      return item.target.target.kind == 'domain' &&
          raw != null &&
          !raw.cancelled &&
          (raw.dialOutcome == 'failed' ||
              raw.dialOutcome == 'returned_connection' &&
                  raw.disposition == 'winner') &&
          raw.candidateAdapter == raw.originalAdapter &&
          raw.destinationIp.isNotEmpty;
    }).toList();
    final observation = temporaryTargetObservation(_page, observations);
    TargetRawEventView? observed;
    for (final item in observations) {
      if (item.detail?.rawEvent?.attemptId == observation?.attemptId) {
        observed = item.detail!.rawEvent;
        break;
      }
    }
    final configurationRevision =
        _page?.configurationRevision ?? widget.reviewedConfigurationRevision;
    final canPrefillComparison = observation != null && observed != null;
    final canRepair = widget.target.kind == 'domain' &&
        widget.target.protocol == 'tcp' &&
        client is ScopedTargetVerificationClientPort &&
        widget.loadTemporaryAuthoritySource != null &&
        operations.enhancementGrantClient != null &&
        widget.temporaryClient != null;
    final receipt = await Navigator.of(context)
        .push<TargetVerificationReceiptView>(MaterialPageRoute(
            builder: (_) => TargetVerificationPage(
                  client: client,
                  profile: widget.profile,
                  targetOperations: operations,
                  connectionControlsBuilder: widget.connectionControlsBuilder,
                  readTunnelStatus: widget.readDailyTunnelStatus,
                  authority: widget.authority,
                  isCurrentOwner: widget.isCurrentOwner,
                  initialTarget: widget.target,
                  observedQuic: observedQuic,
                  initialFixedDestinationIP: !canRepair && canPrefillComparison
                      ? observed?.destinationIp ?? ''
                      : '',
                  initialOriginalPath: canPrefillComparison
                      ? observed?.originalAdapter ?? ''
                      : '',
                  allowComparisonReview: canRepair,
                  temporaryClient: canRepair ? widget.temporaryClient : null,
                  loadTemporaryAuthoritySource:
                      canRepair ? widget.loadTemporaryAuthoritySource : null,
                  reviewedConfigurationRevision: configurationRevision,
                  onOpenEnhancementGrant:
                      canRepair && widget.onOpenEnhancementGrant != null
                          ? () => widget.onOpenEnhancementGrant!(widget.target)
                          : null,
                  nowMs:
                      widget.nowUnixMs == null ? null : () => widget.nowUnixMs!,
                )));
    if (!mounted ||
        receipt == null ||
        !canRepair ||
        !widget.isCurrentOwner() ||
        receipt.facts.comparisonIdentitySha256.isEmpty ||
        receipt.command?.isScoped != true ||
        !operations.canCreate) {
      return;
    }
    try {
      final current = await widget.temporaryClient!
          .readTarget(widget.profile.id, widget.target);
      if (!mounted || !widget.isCurrentOwner()) return;
      if (!current.isFreshAt(
              widget.nowUnixMs ?? DateTime.now().millisecondsSinceEpoch) ||
          current.facts.configurationRevision != configurationRevision) {
        throw const FormatException('comparison source changed');
      }
      // Native rows identify prepared branches, never YAML names. The public
      // job reference is the immutable ticket; its content hash is display only.
      await Navigator.of(context).push<void>(MaterialPageRoute(
          builder: (_) => TemporaryTargetRouteReviewPage(
              client: widget.temporaryClient!,
              operations: operations,
              profile: widget.profile,
              target: widget.target,
              configurationRevision: configurationRevision,
              slotRevision: current.facts.slotRevision,
              observation: observation,
              comparisonIdentitySHA256: receipt.facts.comparisonIdentitySha256,
              comparisonReference: receipt.facts.ticket.verificationId,
              comparisonSelectedCandidateReference:
                  receipt.command!.facts.scopedSelectedCandidateReference,
              loadAuthoritySource: widget.loadTemporaryAuthoritySource,
              onOpenEnhancementGrant: widget.onOpenEnhancementGrant == null
                  ? null
                  : () => widget.onOpenEnhancementGrant!(widget.target),
              nowMs: widget.nowUnixMs == null ? null : () => widget.nowUnixMs!,
              isCurrentOwner: widget.isCurrentOwner,
              authority: widget.authority,
              connectionControlsBuilder: widget.connectionControlsBuilder,
              onChanged: widget.onChanged)));
      if (mounted) await _load();
    } catch (_) {
      if (mounted) {
        setState(() {
          _error = 'comparison';
        });
      }
    }
  }

  Widget? _diagnosis(
      List<TargetRawEventView> visits,
      TargetRecentResultView? recent,
      TargetRecentPresentation presentation,
      pb.RuntimeEnhancementTargetCacheEntry? scoped) {
    if (!_ownerCurrent || ((_loading || _error != null) && scoped == null)) {
      return null;
    }
    final now = widget.nowUnixMs ?? DateTime.now().millisecondsSinceEpoch;
    final event = visits.firstOrNull;
    final eventMs = event == null ? 0 : _ordinaryObservedUnixMs(event) ?? 0;
    final datagrams = [...?scoped?.datagramAttempts]
      ..sort((a, b) => b.observedAtUnixMs.compareTo(a.observedAtUnixMs));
    final latestDatagram = datagrams.firstOrNull;
    final datagramMs = latestDatagram?.observedAtUnixMs.toInt() ?? 0;
    final useDatagram = datagramMs > eventMs;
    final ambiguous = useDatagram
        ? datagrams.skip(1).any(
            (row) => row.observedAtUnixMs == latestDatagram!.observedAtUnixMs)
        : event != null &&
            visits.skip(1).any((row) =>
                _ordinaryObservedUnixMs(row) == eventMs &&
                row.attemptId != event.attemptId);
    final visit = ambiguous || useDatagram ? null : event;
    final datagram = useDatagram && !ambiguous ? latestDatagram : null;
    final probeRows = _items
        .map((item) => item.detail)
        .whereType<TargetEvidenceDetailView>()
        .where((row) =>
            row.verificationId.isNotEmpty &&
            row.observation?.source == 'active_probe')
        .toList()
      ..sort((a, b) => b.observation!.observedAtUnixMs
          .compareTo(a.observation!.observedAtUnixMs));
    final probe = probeRows.firstOrNull;
    final measured = probe?.observation;
    final rates = [
      for (final item in _items)
        for (final path
            in item.transfer?.paths ?? <TargetTransferPathSummaryView>[])
          if (path.sampleCount > 0)
            (
              at: path.lastObservedUnixMs,
              lo: path.lowerBytesPerSecond,
              hi: path.upperBytesPerSecond
            ),
      if (scoped != null)
        for (final path in scoped.transfer.paths)
          if (path.sampleCount > 0)
            (
              at: path.lastObservedUnixMs.toInt(),
              lo: path.lowerBytesPerSecond.toInt(),
              hi: path.upperBytesPerSecond.toInt()
            ),
    ]..sort((a, b) => b.at.compareTo(a.at));
    if (event == null &&
        recent == null &&
        measured == null &&
        rates.isEmpty &&
        scoped == null) {
      return null;
    }
    final rate = rates.firstOrNull;
    final rateLabel = rate == null
        ? null
        : '${formatThroughputBps(rate.lo * 8)}–${formatThroughputBps(rate.hi * 8)}';
    final scope = _appOwner;
    final knownOwner = visit != null &&
        scope != null &&
        scope.attempt == visit.attemptId &&
        (visit.ordinaryObservation?.validUntilUnixMs ?? 0) > now &&
        widget.onOpenAppScope != null;
    final visitResult = switch (visit) {
      _ when ambiguous => text('同一时间有多次访问，无法确定单次结果。',
          'Several visits share the same time. The outcome is unclear.'),
      _ when datagram?.stage == 'quic_initial_timeout' =>
        text('QUIC 初包回应超时。', 'The QUIC Initial reply timed out.'),
      _ when datagram?.stage == 'adapter_error' =>
        text('UDP 代理通道建立失败。', 'UDP proxy setup failed.'),
      _ when datagram?.stage == 'matched_bidirectional' =>
        text('收到了目标的 UDP 回复。', 'The target replied over UDP.'),
      TargetRawEventView(:final errorClass)
          when {'timeout', 'dns_timeout'}.contains(errorClass) =>
        text('访问超时。', 'The visit timed out.'),
      TargetRawEventView(dialOutcome: 'deadline') =>
        text('连接尝试超时。', 'The connection attempt timed out.'),
      TargetRawEventView(dialOutcome: 'failed') =>
        text('连接尝试失败。', 'The connection attempt failed.'),
      TargetRawEventView(dialOutcome: 'cancelled') =>
        text('连接尝试已取消。', 'The connection attempt was cancelled.'),
      TargetRawEventView(
        ordinaryObservation: OrdinaryTargetObservationView(
          matchedDatagram: true
        )
      ) =>
        text('收到了目标的 UDP 回复。', 'The target replied over UDP.'),
      TargetRawEventView(dialOutcome: 'returned_connection') => text(
          '适配器已返回连接，应用访问结果未知。',
          'The adapter returned a connection. The app outcome is unknown.'),
      _ => null,
    };
    final visitMs = useDatagram ? datagramMs : eventMs;
    final hasCurrentCheck = _page?.currentNetworkVerified == true &&
        now >= _page!.snapshotUnixMs &&
        (measured != null &&
                measured.observedAtUnixMs >= visitMs &&
                measured.validUntilUnixMs > now &&
                measured.outcome != 'cancelled' ||
            recent?.source == 'active_probe' &&
                recent!.observedAtUnixMs >= visitMs &&
                recent.validUntilUnixMs > now &&
                recent.sameTimeCount == 1 &&
                recent.outcome != 'cancelled');
    final checkResult = recent != null
        ? recent.sameTimeCount == 1 &&
                recent.outcome == 'failure' &&
                recent.source == 'active_probe' &&
                recent.failureCode.contains('timeout')
            ? text('上次探测超时。', 'The last probe timed out.')
            : presentation.label
        : measured == null
            ? null
            : measured.failureCode.contains('timeout')
                ? text('上次探测超时。', 'The last probe timed out.')
                : measured.outcome == 'success'
                    ? text('上次路径探测通过。', 'The last path check passed.')
                    : measured.outcome == 'failure'
                        ? text('上次路径探测失败。', 'The last path check failed.')
                        : null;
    return TargetDiagnosisCard(
      outcome: Text([
        if (visitResult != null) visitResult,
        if (checkResult != null) checkResult,
        if (visitResult == null && checkResult == null)
          text('有连接记录，访问结果待确认。',
              'Records are available. Reachability is unconfirmed.')
      ].join(' ')),
      exitPath: datagram?.adapterChain.join(' → ') ?? visit?.actualAdapter,
      latencyMs: measured != null && measured.latencyMs > 0
          ? measured.latencyMs
          : null,
      throughput: rateLabel,
      verified: hasCurrentCheck,
      enabled: _canOpenAction,
      checkScope:
          knownOwner ? () => widget.onOpenAppScope!(scope.package) : null,
      checkRules: widget.verificationClient != null &&
              widget.targetOperations != null &&
              canVerifyObservedTarget(widget.target)
          ? _verify
          : null,
      reviewRouting: widget.onOpenEnhancementGrant == null || !hasCurrentCheck
          ? null
          : () => widget.onOpenEnhancementGrant!(widget.target),
      openRecords: widget.onOpenDiagnostics,
    );
  }

  @override
  Widget build(BuildContext context) {
    final page = _page;
    final dailyCatalog = _lastDailyCatalog;
    final projection = ActivityObservationProjection.fromLoaded(
        ordinaryPage: page,
        ordinaryItems: _items,
        scopedPage: _scopedPage,
        scopedEntries: _scopedEntries,
        ordinaryError: _error,
        scopedError: _scopedError);
    final unionTarget =
        projection.targets.isEmpty ? null : projection.targets.single;
    final scopedEntries = unionTarget?.scopedEntries ??
        const <pb.RuntimeEnhancementTargetCacheEntry>[];
    final recentScoped = scopedEntries.toList()
      ..sort((a, b) => b.observedAtUnixMs.compareTo(a.observedAtUnixMs));
    final scopedVisit = recentScoped.isEmpty ||
            recentScoped.any((e) =>
                e.observedAtUnixMs == recentScoped.first.observedAtUnixMs &&
                e.source != recentScoped.first.source)
        ? null
        : recentScoped.first;
    final tunnel = widget.readDailyTunnelStatus?.call();
    final source = tunnel?.runtime.monitor?.routeAuthoritySource;
    final ownedVisits = recentScoped
        .where((entry) =>
            source != null &&
            tunnel?.lifecycle.state == TunnelLifecycleStateView.running &&
            tunnel?.lifecycle.profileId == widget.profile.id &&
            source.profileId == widget.profile.id &&
            entry.target == enhancementCacheTarget(widget.target) &&
            (_dailyCatalog?.identity == null ||
                _dailyCatalog?.identity ==
                    entry.source.catalogIdentitySha256) &&
            entry.source.configurationRevision ==
                widget.reviewedConfigurationRevision &&
            entry.source.publication.ownerEpoch == source.ownerEpoch &&
            entry.source.publication.artifactSha256 == source.artifactSha256)
        .toList();
    final ordinaryRecent =
        page == null || page.observationOnly || _items.isEmpty
            ? null
            : _items.first.target.recentResult;
    final newerScoped = ordinaryRecent != null &&
        scopedEntries.any((entry) =>
            entry.observedAtUnixMs.toInt() >= ordinaryRecent.observedAtUnixMs);
    final ordinaryEvents = _items
        .map((item) => item.ordinaryEvent)
        .whereType<TargetRawEventView>()
        .toList();
    final visitEvents = [
      ...ordinaryEvents,
      ..._items.map((r) => r.detail?.rawEvent).whereType<TargetRawEventView>()
    ]..sort((a, b) => (_ordinaryObservedUnixMs(b) ?? 0)
        .compareTo(_ordinaryObservedUnixMs(a) ?? 0));
    final ordinaryTimes = ordinaryEvents
        .map((event) => _ordinaryObservedUnixMs(event))
        .whereType<int>()
        .toList()
      ..sort();
    final records = <String, List<TargetEvidenceDetailView>>{};
    for (final item in _items) {
      final detail = item.detail;
      if (detail == null) continue;
      final key =
          '${detail.pathType}\u0000${detail.pathName}\u0000${detail.pathGraphGeneration}\u0000${detail.level}\u0000${detail.verificationId}';
      records.putIfAbsent(key, () => []).add(detail);
    }
    final scopedRead = _scopedPage;
    final prioritizeScopedHistory =
        widget.prioritizeRoutingHistory && scopedEntries.isNotEmpty;
    final scopedHistory = scopedRead == null
        ? null
        : ExperienceSection(
            child: Padding(
              key: const Key('target-scoped-observations'),
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(text('自动选路线索', 'Automatic routing clues'),
                      style: Theme.of(context).textTheme.titleMedium),
                  const SizedBox(height: 8),
                  Text(text('这类线索不能确认实际访问是否成功；可明确检查或回原应用确认。',
                      'These clues do not confirm whether access works. Run an explicit check or return to the original app to confirm.')),
                  Text(text(
                      '已读取 ${scopedEntries.length} / ${scopedRead.facts.totalEntries} 份自动选路线索',
                      '${scopedEntries.length} of ${scopedRead.facts.totalEntries} automatic routing clues loaded')),
                  Text(text(
                      '更新于 ${targetTimestamp(context, scopedRead.readUnixMs)} · 与普通连接记录分别更新',
                      'Updated ${targetTimestamp(context, scopedRead.readUnixMs)} · Updated separately from connection records')),
                  if (scopedEntries.isEmpty)
                    Text(text('本次读取没有找到这个目标的自动选路记录。',
                        'No automatic routing records were found for this target in this read.')),
                  if (!scopedRead.complete)
                    Align(
                        alignment: AlignmentDirectional.centerStart,
                        child: OutlinedButton(
                            key: const Key('target-details-scoped-more'),
                            onPressed: _scopedLoading ||
                                    _scopedLoadingMore ||
                                    _mutationBlocked ||
                                    !_ownerCurrent
                                ? null
                                : _moreScoped,
                            child: Text(_scopedLoadingMore
                                ? text('正在读取…', 'Loading…')
                                : text('读取更多自动选路线索',
                                    'Load more automatic routing clues')))),
                  for (final entry in scopedEntries) ...[
                    const SizedBox(height: 12),
                    Text(text(
                        '观察时间：${targetTimestamp(context, entry.observedAtUnixMs.toInt())} · 保留至：${targetTimestamp(context, entry.validUntilUnixMs.toInt())}',
                        'Observed at ${targetTimestamp(context, entry.observedAtUnixMs.toInt())}; retained until ${targetTimestamp(context, entry.validUntilUnixMs.toInt())}')),
                    ScopedTargetResultPanel(
                        record: ScopedTargetTransferRecordView(entry),
                        readUnixMs: scopedRead.readUnixMs,
                        showReadTimestamp: false,
                        capturedSnapshot: true,
                        summarizeConfirmedOutcome: true,
                        nowUnixMs: widget.nowUnixMs),
                  ],
                ],
              ),
            ),
          );
    final previewResult = targetRecentPresentation(
      context,
      newerScoped ? null : ordinaryRecent,
      nowUnixMs: widget.nowUnixMs ?? DateTime.now().millisecondsSinceEpoch,
      snapshotUnixMs: page?.snapshotUnixMs ?? 0,
      currentNetworkVerified: page?.currentNetworkVerified == true &&
          !page!.observationOnly &&
          _ownerCurrent &&
          !_loading &&
          _error == null,
    );
    final diagnosis = _diagnosis(visitEvents,
        newerScoped ? null : ordinaryRecent, previewResult, scopedVisit);
    final (resultLabel, resultTone) = switch (previewResult.category) {
      TargetResultCategory.checkPassed => (
          text('已观察', 'Observed'),
          ExperienceTone.positive
        ),
      TargetResultCategory.needsAttention => (
          text('需检查', 'Attention'),
          ExperienceTone.caution
        ),
      TargetResultCategory.unconfirmed => (
          text('待确认', 'Unconfirmed'),
          ExperienceTone.neutral
        ),
    };
    final canCheck =
        widget.verificationClient != null && widget.targetOperations != null;
    final diagnosisFirst = widget.troubleshooting;
    final checkButton =
        canCheck && !(widget.troubleshooting && diagnosis != null)
            ? SpatialPress(
                enabled: _canOpenAction,
                baseColor: Theme.of(context).colorScheme.primaryContainer,
                child: FilledButton.icon(
                  key: const Key('target-details-verify'),
                  onPressed: _canOpenAction ? _verify : null,
                  icon: const Icon(Icons.fact_check_outlined, size: 16),
                  label: Text(text('检查访问', 'Check access')),
                  style: FilledButton.styleFrom(
                    visualDensity: VisualDensity.standard,
                    tapTargetSize: MaterialTapTargetSize.padded,
                    minimumSize: const Size(48, 34),
                    padding:
                        const EdgeInsets.symmetric(horizontal: 12, vertical: 5),
                    textStyle: Theme.of(context)
                        .textTheme
                        .labelMedium
                        ?.copyWith(fontWeight: FontWeight.w700),
                  ),
                ),
              )
            : null;
    final copyButton = IconButton(
        key: const Key('target-copy-endpoint'),
        constraints: const BoxConstraints(minWidth: 48, minHeight: 48),
        visualDensity: VisualDensity.standard,
        tooltip: text('复制目标', 'Copy target'),
        onPressed: () => copyTargetEndpoint(context, widget.target),
        icon: const Icon(Icons.copy_rounded, size: 20));
    final refreshButton = IconButton(
        key: const Key('target-details-refresh'),
        tooltip: text('重新读取记录', 'Reload records'),
        onPressed: _waitingForEntrance ||
                _loading ||
                _scopedLoading ||
                _mutationBlocked ||
                !_ownerCurrent
            ? null
            : () => _load(refreshDailyMatch: true),
        icon: const Icon(Icons.refresh, size: 20));
    final detailHeader = ExperienceSection(
      child: Padding(
        padding: const EdgeInsets.all(10),
        child: LayoutBuilder(builder: (context, constraints) {
          final identity = Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              TargetAddress(
                target: widget.target,
                showProtocol: false,
                style: Theme.of(context).textTheme.titleMedium?.copyWith(
                    fontFamily: 'monospace',
                    color: NetPilotTheme.ink,
                    fontWeight: FontWeight.w800),
              ),
              const SizedBox(height: 5),
              Wrap(
                spacing: 5,
                runSpacing: 4,
                children: [
                  ExperienceStatusPill(
                    label: widget.target.protocol.toUpperCase(),
                    tone: ExperienceTone.neutral,
                  ),
                  Tooltip(
                    message: previewResult.label,
                    child: ExperienceStatusPill(
                      key: const Key('target-details-current-evidence'),
                      label: resultLabel,
                      tone: resultTone,
                    ),
                  ),
                ],
              ),
            ],
          );
          final trailingActions = Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (checkButton != null) checkButton,
              if (widget.embedded) ...[
                if (checkButton != null) const SizedBox(width: 4),
                refreshButton,
              ],
            ],
          );
          final across = constraints.maxWidth >= 380 &&
              MediaQuery.textScalerOf(context).scale(1) <= 1.3;
          if (checkButton == null && !widget.embedded) return identity;
          return across
              ? Row(children: [
                  Expanded(child: identity),
                  const SizedBox(width: 8),
                  trailingActions,
                ])
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Row(children: [
                      Expanded(child: identity),
                      if (widget.embedded) refreshButton,
                    ]),
                    if (checkButton != null) ...[
                      const SizedBox(height: 6),
                      checkButton,
                    ],
                  ],
                );
        }),
      ),
    );
    return PopScope(
        canPop: !_mutationBlocked,
        child: Scaffold(
          backgroundColor: NetPilotTheme.canvas,
          appBar: widget.embedded
              ? null
              : AppBar(
                  toolbarHeight: MediaQuery.textScalerOf(context).scale(1) > 1.3
                      ? 104
                      : 56,
                  title: Text(text('目标详情', 'Target details')),
                  actions: [copyButton, refreshButton],
                ),
          body: SafeArea(
            child: ConnectionPageBody(
                controlsBuilder:
                    widget.embedded ? null : widget.connectionControlsBuilder,
                localOperationInProgress: _mutationBlocked || _confirming,
                child: Column(children: [
                  Expanded(
                      child: ListView(
                          key: const Key('target-details-scroll'),
                          padding: widget.embedded
                              ? const EdgeInsets.fromLTRB(0, 8, 12, 16)
                              : NetPilotLayout.pagePadding,
                          children: [
                        if (!widget.embedded && widget.targetOperations != null)
                          TargetOperationPendingCard(
                              coordinator: widget.targetOperations!,
                              connectionControlsBuilder:
                                  widget.connectionControlsBuilder),
                        detailHeader,
                        if (diagnosisFirst && diagnosis != null) diagnosis,
                        const SizedBox(height: 8),
                        if (!_ownerCurrent)
                          ExperienceMessage(
                              key: const Key('target-previous-owner'),
                              icon: Icons.info_outline,
                              title: widget.prioritizeRoutingHistory
                                  ? text('当前连接已变化',
                                      'The current connection changed')
                                  : text('当前配置已变化',
                                      'The current configuration changed'),
                              body: text(
                                  '此页保留原目标与原配置记录。仍可查询原操作结果或撤销已保存的临时选择；新的换线需要返回后重新选择。',
                                  'This page retains the original target and configuration. Original outcomes can still be queried and saved temporary routes revoked; return and select again before choosing a new route.')),
                        if (_ownerCurrent) ...[
                          _TargetEvidenceChain(
                            target: widget.target,
                            event: visitEvents.firstOrNull,
                            scoped: ownedVisits,
                            resolvedRule: _resolvedRule,
                          ),
                        ],
                        if ((page != null || _scopedPage != null) &&
                            (widget.dailyRoutingClient == null ||
                                scopedVisit == null ||
                                ordinaryRecent != null && !newerScoped))
                          Padding(
                            padding: const EdgeInsets.only(top: 6),
                            child: ExperienceSection(
                              padding: const EdgeInsets.all(10),
                              child: TargetRecentResultSummary(
                                  padding: EdgeInsets.zero,
                                  value: newerScoped ? null : ordinaryRecent,
                                  snapshotUnixMs: page?.snapshotUnixMs ??
                                      _scopedPage!.readUnixMs,
                                  nowUnixMs: widget.nowUnixMs,
                                  currentNetworkVerified: page != null &&
                                      !page.observationOnly &&
                                      !newerScoped &&
                                      page.currentNetworkVerified &&
                                      _ownerCurrent &&
                                      !_loading &&
                                      _error == null),
                            ),
                          ),
                        if (widget.onOpenEnhancementGrant != null ||
                            widget.targetOperations?.enhancementCacheClient !=
                                null)
                          Padding(
                            padding: const EdgeInsets.symmetric(vertical: 4),
                            child: Wrap(spacing: 8, runSpacing: 4, children: [
                              if (widget.onOpenEnhancementGrant != null)
                                OutlinedButton.icon(
                                  key: const Key(
                                      'target-enhancement-permission'),
                                  onPressed: _canOpenAction
                                      ? () => widget.onOpenEnhancementGrant!(
                                          widget.target)
                                      : null,
                                  icon: const Icon(Icons.route_outlined,
                                      size: 17),
                                  label:
                                      Text(context.t.targetReroutingPermission),
                                ),
                              if (widget.targetOperations
                                      ?.enhancementCacheClient !=
                                  null)
                                TextButton.icon(
                                  key: const Key('target-enhancement-learning'),
                                  onPressed: _canOpenAction
                                      ? _openScopedManagement
                                      : null,
                                  icon: const Icon(Icons.manage_history,
                                      size: 17),
                                  label:
                                      Text(text('选路学习记录', 'Routing history')),
                                ),
                            ]),
                          ),
                        if (_ownerCurrent && !_canOpenAction)
                          Text(
                            key: const Key('target-details-actions-busy'),
                            text('正在处理当前操作，完成后可继续检查访问或管理授权。',
                                'Finish the current operation before checking access or managing authorization.'),
                          ),
                        if (prioritizeScopedHistory &&
                            scopedHistory != null) ...[
                          const SizedBox(height: 8),
                          scopedHistory,
                        ],
                        if (widget.dailyRoutingClient != null &&
                            widget.onOpenDailyRule != null &&
                            widget.loadTemporaryAuthoritySource != null &&
                            _explicitMatchRefreshGeneration != _generation &&
                            page != null &&
                            _ownerCurrent) ...[
                          const SizedBox(height: 8),
                          DailyMatchCard(
                              key: ValueKey((
                                widget.profile.id,
                                widget.profile.contentSha256,
                                widget.target,
                                _dailyMatchRefresh,
                              )),
                              profile: widget.profile,
                              target: widget.target,
                              revision: widget.reviewedConfigurationRevision,
                              client: widget.dailyRoutingClient!,
                              catalog: dailyCatalog,
                              onResolved: (catalog, rule) {
                                if (mounted &&
                                    _resolvedRule != (catalog, rule)) {
                                  setState(
                                      () => _resolvedRule = (catalog, rule));
                                }
                              },
                              observationRevision: page.snapshotId,
                              source: widget.loadTemporaryAuthoritySource!,
                              current: () =>
                                  mounted &&
                                  _ownerCurrent &&
                                  !_mutationBlocked &&
                                  (widget.readDailyTunnelStatus == null ||
                                      dailyCatalog != null &&
                                          _dailyCatalog == dailyCatalog),
                              open: widget.onOpenDailyRule!,
                              event: visitEvents.firstOrNull,
                              scoped: scopedVisit),
                        ],
                        if (widget.temporaryClient != null &&
                            widget.targetOperations != null) ...[
                          const SizedBox(height: 8),
                          TemporaryTargetRoutePanel(
                              key: const Key('target-details-temporary-route'),
                              client: widget.temporaryClient!,
                              operations: widget.targetOperations!,
                              profile: widget.profile,
                              target: widget.target,
                              observation:
                                  temporaryTargetObservation(_page, _items),
                              loadAuthoritySource:
                                  widget.loadTemporaryAuthoritySource,
                              onOpenEnhancementGrant:
                                  widget.onOpenEnhancementGrant == null
                                      ? null
                                      : () => widget.onOpenEnhancementGrant!(
                                          widget.target),
                              configurationRevision:
                                  _page?.configurationRevision ??
                                      widget.reviewedConfigurationRevision,
                              isCurrentOwner: widget.isCurrentOwner,
                              authority: widget.authority,
                              nowMs: widget.nowUnixMs == null
                                  ? null
                                  : () => widget.nowUnixMs!,
                              connectionControlsBuilder:
                                  widget.connectionControlsBuilder,
                              onChanged: (version) {
                                widget.onChanged(version);
                                if (mounted) {
                                  _minimumVersion = version;
                                  _load();
                                }
                              }),
                        ],
                        const SizedBox(height: 8),
                        if (_cleared != null)
                          ExperienceMessage(
                              key: const Key('target-clear-success'),
                              icon: Icons.check_circle_outline,
                              title: _cleared!.observationOnly
                                  ? text('普通连接记录已清除',
                                      'Connection records were cleared')
                                  : text('这个目标的学习记录已清除',
                                      'This target’s learned records were cleared'),
                              body: _cleared!.appliesToNewConnections
                                  ? text('后续新连接会重新选择。现有连接和持久规则没有因此改写。',
                                      'New connections will select again. Existing connections and persistent rules were not rewritten.')
                                  : _cleared!.observationOnly
                                      ? text(
                                          '只清除了普通连接记录，自动选路线索未改变。请以重新读取的内容为准。',
                                          'Only connection records were cleared. Automatic routing clues were not changed; check the updated records.')
                                      : text('清除回执已确认，请以重新读取的记录为准。',
                                          'The clear receipt is confirmed. Check the reloaded records.')),
                        if (_error != null)
                          ExperienceMessage(
                              key: const Key('target-details-error'),
                              icon: Icons.info_outline,
                              title: text('需要处理', 'Needs attention'),
                              body: _errorMessage()),
                        ExperienceSectionHeading(
                            text('记录与技术细节', 'Records and technical details'),
                            compact: true),
                        if (_ownerCurrent)
                          _RecentPathMeasurements(items: _items),
                        ExperienceSection(
                          child: ExpansionTile(
                            key: const Key('target-troubleshoot'),
                            initiallyExpanded: _managementOpen,
                            onExpansionChanged: (value) =>
                                _managementOpen = value,
                            title: Text(text('记录管理', 'Record management')),
                            leading: const Icon(Icons.manage_history),
                            childrenPadding:
                                const EdgeInsets.fromLTRB(16, 0, 16, 16),
                            children: [
                              Align(
                                alignment: Alignment.centerLeft,
                                child: Text(text(
                                    '这里管理这个目标的保留记录。需要检查线路时，请使用“检查访问”。',
                                    'Manage this target’s retained records here. Use Check access to inspect available routes.')),
                              ),
                              if (widget.embedded)
                                TextButton.icon(
                                  key: const Key('target-copy-endpoint'),
                                  style: TextButton.styleFrom(
                                      minimumSize: const Size(48, 48),
                                      visualDensity: VisualDensity.standard),
                                  onPressed: () => copyTargetEndpoint(
                                      context, widget.target),
                                  icon:
                                      const Icon(Icons.copy_rounded, size: 20),
                                  label: Text(text('复制目标', 'Copy target')),
                                ),
                              const SizedBox(height: 12),
                              OutlinedButton(
                                  key: const Key('target-clear'),
                                  onPressed:
                                      _clearCommand() == null ? null : _clear,
                                  child: Text(_items.isNotEmpty &&
                                          _items.every(
                                              (item) => item.observationOnly)
                                      ? text('清除这个目标的普通连接记录',
                                          'Clear this target’s connection records')
                                      : text('清除这个目标的学习记录',
                                          'Clear this target’s learned records'))),
                              if (_items.any((item) => item.observationOnly) &&
                                  _items.any((item) => !item.observationOnly))
                                OutlinedButton(
                                    key: const Key('target-clear-observation'),
                                    onPressed:
                                        _clearCommand(ordinary: true) == null
                                            ? null
                                            : () => _clear(ordinary: true),
                                    child: Text(text('清除这个目标的普通连接记录',
                                        'Clear this target’s connection records'))),
                              TextButton(
                                  key: const Key('target-detail-diagnostics'),
                                  onPressed: _mutationBlocked
                                      ? null
                                      : widget.onOpenDiagnostics,
                                  child: Text(text('查看系统诊断',
                                      'Open connection and system diagnostics'))),
                            ],
                          ),
                        ),
                        if (_waitingForEntrance || _loading || _scopedLoading)
                          Padding(
                              padding: const EdgeInsets.all(16),
                              child: ExperienceLoadFeedback(
                                  label: text('正在读取目标证据…',
                                      'Loading target evidence…'))),
                        if (_scopedError != null)
                          ExperienceMessage(
                              key: const Key('target-details-scoped-error'),
                              icon: Icons.info_outline,
                              title: text('自动选路记录未完整更新',
                                  'Automatic routing history was not fully refreshed'),
                              body: text('自动选路线索暂未更新，已读取的普通连接记录仍可查看。请重新读取后再判断。',
                                  'Automatic routing clues could not be updated. Loaded connection records remain available; reload before drawing a conclusion.')),
                        if (!prioritizeScopedHistory && scopedHistory != null)
                          scopedHistory,
                        if (!diagnosisFirst &&
                            page == null &&
                            diagnosis != null)
                          diagnosis,
                        if (page != null) ...[
                          if (!_sharesScopeNotice(page)) ...[
                            const SizedBox(height: 16),
                            TargetScopeMessage(page: page, compact: true),
                          ] else ...[
                            if (page.snapshotId !=
                                    widget.sharedScopePage!.snapshotId ||
                                page.snapshotUnixMs !=
                                    widget.sharedScopePage!.snapshotUnixMs)
                              Tooltip(
                                  message: page.snapshotId,
                                  child: Text(
                                      '${text('详情快照', 'Detail snapshot')} · ${targetTimestamp(context, page.snapshotUnixMs)}',
                                      key: const Key('target-detail-capture'),
                                      style: Theme.of(context)
                                          .textTheme
                                          .bodySmall)),
                            if (page.retention.capacitySaturated ||
                                page.retention.historyTrimmed ||
                                page.retention.rawRetentionSaturated)
                              Text(text('记录可能不完整。容量限制或历史裁剪可能使较早记录不再保留。',
                                  'Records may be incomplete. Capacity limits or history trimming may remove earlier records.')),
                            if (!page.complete)
                              Text(text('还有更多详情记录可读取。',
                                  'More detail records are available.')),
                          ],
                          for (final item in _items)
                            if (item.transfer case final transfer?)
                              TargetTransferPanel(
                                value: transfer,
                                currentNetworkVerified:
                                    page.currentNetworkVerified,
                                onClear:
                                    _clearCommand() == null ? null : _clear,
                              ),
                          const SizedBox(height: 16),
                          ExperienceSection(
                            child: ExpansionTile(
                              key: const Key('target-observations'),
                              tilePadding:
                                  const EdgeInsets.symmetric(horizontal: 16),
                              childrenPadding: const EdgeInsets.all(16),
                              expandedCrossAxisAlignment:
                                  CrossAxisAlignment.stretch,
                              shape: const Border(),
                              collapsedShape: const Border(),
                              leading: const Icon(Icons.receipt_long_outlined,
                                  size: 20),
                              title: Text(
                                  text('连接观察与依据', 'Connection observations')),
                              children: [
                                if (!diagnosisFirst && diagnosis != null)
                                  diagnosis,
                                Text(
                                    text(
                                        '已加载 ${_items.length} / ${page.totalRetainedItems} 行保留证据',
                                        '${_items.length} of ${page.totalRetainedItems} retained evidence rows loaded'),
                                    key: const Key('target-detail-count')),
                                if (ordinaryTimes.isNotEmpty) ...[
                                  Text(
                                    text(
                                      '已加载普通观察 ${ordinaryEvents.length} 行，发生范围：${targetTimestamp(context, ordinaryTimes.first)} – ${targetTimestamp(context, ordinaryTimes.last)}',
                                      '${ordinaryEvents.length} ordinary observation rows loaded, observed between ${targetTimestamp(context, ordinaryTimes.first)} – ${targetTimestamp(context, ordinaryTimes.last)}',
                                    ),
                                  ),
                                  Text(
                                    text(
                                      '这只是已加载观察的时间跨度，不是固定统计周期或完整访问历史。未加载或已裁剪的记录不在其中；同一次尝试可能包含多行阶段记录。时间按本机时区显示。',
                                      'This spans only the loaded observations, not a fixed statistics period or complete access history. Unloaded or trimmed records are excluded; one attempt may have several stage rows. Times use this device’s time zone.',
                                    ),
                                  ),
                                ],
                                if (_items.isEmpty)
                                  ExperienceMessage(
                                      key: const Key('target-detail-empty'),
                                      icon: Icons.info_outline,
                                      title: scopedEntries.isNotEmpty
                                          ? text('普通连接记录中未找到这个目标',
                                              'Target not found in connection records')
                                          : page.targetFound
                                              ? text('没有保留的路径证据',
                                                  'No retained path evidence')
                                              : text('此范围未找到这个目标',
                                                  'Target not found in this scope'),
                                      body: text('这不能证明目标正常，也不能证明访问失败。',
                                          'This proves neither working access nor an access failure.')),
                                if (_items.any(
                                    (item) => item.detail?.rawEvent != null))
                                  _AttemptTimeline(items: _items),
                                for (final rows in records.values)
                                  _EvidenceRecord(rows: rows),
                                for (final item in _items)
                                  if (item.ordinaryEvent case final event?)
                                    _OrdinaryObservationRecord(event: event),
                                if (!page.complete)
                                  Padding(
                                      padding: const EdgeInsets.symmetric(
                                          vertical: 16),
                                      child: OutlinedButton(
                                          key: const Key('target-details-more'),
                                          onPressed: _loading ||
                                                  _loadingMore ||
                                                  _mutationBlocked ||
                                                  !_ownerCurrent
                                              ? null
                                              : _more,
                                          child: Text(_loadingMore
                                              ? text('正在读取…', 'Loading…')
                                              : text('读取更多证据',
                                                  'Load more evidence')))),
                                ExpansionTile(
                                    title: Text(text('范围与保留边界',
                                        'Scope and retention details')),
                                    childrenPadding: const EdgeInsets.all(16),
                                    children: [
                                      SelectableText(
                                          'Profile: ${page.profileId}\n${text('配置修订', 'Configuration revision')}: ${page.configurationRevision}\n${text('快照', 'Snapshot')}: ${page.snapshotId}\n${text('回读快照时间', 'Read snapshot time')}: ${targetTimestamp(context, page.snapshotUnixMs)}\n${text('范围身份', 'Scope identity')}: ${page.scope?.identitySha256 ?? '—'}\n${text('范围代次', 'Scope epoch')}: ${page.scope?.epoch ?? '—'}\n${text('目标代次', 'Target epoch')}: ${_items.isNotEmpty ? _items.first.target.epoch : _cleared?.targetEpoch ?? '—'}\n${text('网络上下文', 'Network context')}: ${page.scope?.networkContextId ?? '—'}\nDNS: ${page.scope?.dnsContextId ?? '—'}'),
                                      Text(text(
                                          '数据只覆盖保留窗口；分层摘要会在同层各行重复展示，不能跨行重复累计。',
                                          'Data covers only the retained window. A layer summary repeats across its rows and must not be counted multiple times.')),
                                    ]),
                              ],
                            ),
                          ),
                        ],
                      ])),
                  if (_pending != null &&
                      widget.targetOperations?.canDismiss != true)
                    ExperienceSection(
                        child: Padding(
                            padding: const EdgeInsets.all(16),
                            child: SizedBox(
                                width: double.infinity,
                                child: FilledButton(
                                    key: const Key('target-clear-query'),
                                    onPressed: _sending ? null : _query,
                                    child: Text(_sending
                                        ? text('正在查询…', 'Querying…')
                                        : text('查询清除结果',
                                            'Check clear outcome')))))),
                ])),
          ),
        ));
  }
}

int? _ordinaryObservedUnixMs(TargetRawEventView event) {
  final ns = BigInt.tryParse(event.observedUnixNs);
  if (ns == null || ns <= BigInt.zero) return null;
  return (ns ~/ BigInt.from(1000000)).toInt();
}

class _OrdinaryObservationRecord extends StatelessWidget {
  const _OrdinaryObservationRecord({required this.event});
  final TargetRawEventView event;
  @override
  Widget build(BuildContext context) {
    final meta = event.ordinaryObservation!;
    String text(String zh, String en) => targetText(context, zh, en);
    final stage = switch (event.stage) {
      'started' => text('开始尝试', 'Attempt started'),
      'completed' => text('适配器调用结束', 'Adapter call completed'),
      'settled' => text('本次尝试已收尾', 'Attempt settled'),
      'cancel_requested' => text('已请求取消', 'Cancellation requested'),
      _ => text('阶段未确认', 'Stage unconfirmed'),
    };
    final outcome = event.stage == 'cancel_requested'
        ? text(
            '此条记录为取消请求，最终结果见后续记录。',
            'This row records a cancellation request; check later rows for the final outcome.',
          )
        : switch (event.dialOutcome) {
            'returned_connection' => text(
                '适配器返回连接对象',
                'Adapter returned a connection object',
              ),
            'returned_packet_connection' => text(
                '适配器返回 UDP 关联',
                'Adapter returned a UDP association',
              ),
            'failed' => text('适配器调用失败', 'Adapter call failed'),
            'cancelled' => text('适配器调用已取消', 'Adapter call cancelled'),
            'deadline' => text('适配器调用期限已到', 'Adapter call deadline reached'),
            _ => text(
                '此阶段未记录适配器结果',
                'No adapter result was recorded at this stage',
              ),
          };
    final failure = switch (event.errorClass) {
      '' => text('未记录失败原因', 'No failure reason recorded'),
      'cancelled' => text('调用已取消', 'Call cancelled'),
      'deadline' => text('调用期限已到', 'Call deadline reached'),
      'connection_refused' => text('连接被拒绝', 'Connection refused'),
      'network_unreachable' => text('报告网络不可达', 'Network reported unreachable'),
      'permission_denied' => text('权限被拒绝', 'Permission denied'),
      'connection_reset' => text('连接被重置', 'Connection reset'),
      'end_of_stream' => text('数据流已结束', 'End of stream'),
      'unsupported' => text('适配器不支持此操作', 'Adapter operation unsupported'),
      'proxy_connect_rejected' => text(
          '代理拒绝 CONNECT 请求',
          'Proxy rejected CONNECT',
        ),
      'dns_timeout' => text('解析超时', 'DNS resolution timed out'),
      'dns_failure' => text('解析失败', 'DNS resolution failed'),
      'timeout' => text('网络调用超时', 'Network call timed out'),
      'missing_connection' => text(
          '适配器未返回连接对象',
          'Adapter returned no connection',
        ),
      _ => text('原因未分类', 'Reason unclassified'),
    };
    final resolution = switch (event.resolutionKind) {
      'concrete_rule' => text('实际运行规则命中', 'Runtime rule matched'),
      'profile_fallback' => context.t.firstMatchRuleTarget,
      'unmatched' => text('未匹配到运行规则', 'No runtime rule matched'),
      'engine_mode' => text('按引擎模式选路', 'Engine mode routing'),
      'special_proxy' => text('使用指定代理', 'Specified proxy routing'),
      '' => text('解析类别未记录', 'Resolution category not recorded'),
      _ => text('解析类别待识别', 'Unrecognized resolution category'),
    };
    final ruleIndex = event.ruleIndex;
    final String rulePosition;
    if (!event.ruleIndexKnown || ruleIndex == null) {
      rulePosition = text('未记录', 'Not recorded');
    } else if (event.ruleSpace == 'main') {
      rulePosition = text(
        '主规则表第 ${ruleIndex + 1} 项（运行时索引 $ruleIndex）',
        'Main runtime table entry ${ruleIndex + 1} (index $ruleIndex)',
      );
    } else if (event.ruleSpace.startsWith('sub:') &&
        event.ruleSpace.length > 4) {
      final name = event.ruleSpace.substring(4);
      rulePosition = text(
        '子规则表 $name 第 ${ruleIndex + 1} 项（运行时索引 $ruleIndex）',
        'Runtime subtable $name entry ${ruleIndex + 1} (index $ruleIndex)',
      );
    } else if (event.ruleSpace.isEmpty) {
      rulePosition = text(
        '运行时索引 $ruleIndex（规则表未记录）',
        'Runtime index $ruleIndex (table not recorded)',
      );
    } else {
      rulePosition = text(
        '运行规则表 ${event.ruleSpace}，索引 $ruleIndex（表类型待识别）',
        'Runtime table ${event.ruleSpace}, index $ruleIndex (table type unrecognized)',
      );
    }
    return ExperienceSection(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              targetText(
                context,
                '仅观察 · 原配置行为',
                'Observation only · original configuration behavior',
              ),
            ),
            Text(
              targetText(
                context,
                '此记录不表示线路已优化、当前网络可用或 TLS/HTTP/应用成功。',
                'This record does not confirm optimized routing, current network availability or TLS/HTTP/application success.',
              ),
            ),
            Text('${text('记录阶段', 'Recorded stage')}: $stage'),
            Text(
              '${text('观察发生时间', 'Observed at')}: ${targetTimestamp(context, _ordinaryObservedUnixMs(event) ?? 0)}',
            ),
            Text(
              '${targetText(context, 'UID', 'UID')}: ${meta.uid?.toString() ?? targetText(context, '未知', 'Unknown')}',
            ),
            Text(
              '${targetText(context, '原出口', 'Original outbound')}: ${event.originalAdapter}',
            ),
            Text(
              '${text('实际出口（返回连接报告）', 'Actual outbound reported by returned connection')}: ${event.actualAdapter.isEmpty ? text('未记录', 'Not recorded') : event.actualAdapter}',
            ),
            Text('${text('适配器结果', 'Adapter result')}: $outcome'),
            Text('${text('失败类别', 'Failure category')}: $failure'),
            Text('${text('路由解析', 'Routing resolution')}: $resolution'),
            Text(
              '${text('匹配规则类型', 'Matched rule type')}: ${targetMatchedRuleType(context, event.ruleType)}',
            ),
            Text('${text('规则位置', 'Rule position')}: $rulePosition'),
            if (event.ruleType == 'RuleSet')
              Text(
                '${text('规则集名称', 'Rule set name')}: ${event.ruleProviderName.isEmpty ? text('未记录', 'Not recorded') : event.ruleProviderName}',
              ),
            Text(
              '${text('当时配置来源', 'Configuration source at observation')}: ${targetConfigurationSource(context, meta)}',
            ),
            if (meta.matchedDatagram)
              Text(
                '${targetText(context, '匹配的 UDP 对端', 'Matched UDP peer')}: ${formatHostPort(meta.peerIp, meta.peerPort)}\n${targetText(context, '发送 / 接收字节', 'Sent / received bytes')}: ${meta.sentBytes} / ${meta.receivedBytes}',
              ),
            Text(
              '${text('来源捕获有效至', 'Source capture valid until')}: ${targetTimestamp(context, meta.validUntilUnixMs)}',
            ),
            Text(
              '${text('诊断读取有效至', 'Diagnostic read valid until')}: ${targetTimestamp(context, meta.diagnosticUntilUnixMs)}',
            ),
            ExpansionTile(
              title: Text(text('查看原始观察字段', 'Inspect observation fields')),
              children: [
                SelectableText(
                  'stage: ${event.stage}\ndial outcome: ${event.dialOutcome}\ndisposition: ${event.disposition}\nfailure: ${event.errorClass}\nrule: ${event.ruleFingerprint}\nrule type: ${event.ruleType.isEmpty ? 'not recorded' : event.ruleType}\nrule provider: ${event.ruleProviderName.isEmpty ? 'not recorded' : event.ruleProviderName}\nrule provider revision: ${event.ruleProviderRevision.isEmpty ? 'not recorded' : event.ruleProviderRevision}\nrule space: ${event.ruleSpace}\nrule index: ${event.ruleIndexKnown ? event.ruleIndex ?? 'not recorded' : 'not recorded'}\nconfiguration content SHA-256: ${meta.profileContentSha256}\nconfiguration revision: ${meta.configurationRevision}\nconfiguration source kind: ${meta.configurationSourceKind.isEmpty ? 'not recorded' : meta.configurationSourceKind}\nconfiguration source name: ${meta.configurationSourceName.isEmpty ? 'not recorded' : meta.configurationSourceName}\nsubscription URL SHA-256: ${meta.subscriptionUrlSha256.isEmpty ? 'not recorded' : meta.subscriptionUrlSha256}\nresolution: ${event.resolutionKind}\nadapter chain: ${event.chain.join(' → ')}\nstarted ns: ${event.startedUnixNs}\nobserved ns: ${event.observedUnixNs}\ndial ended ns: ${event.endedUnixNs}',
                ),
                Text(text(
                  '规则位置来自当时运行规则表，不是原 YAML 行号。类型、配置来源和规则集仅展示当时记录的事实；缺失项不会由当前配置或指纹补推，规则集内部条目未记录。',
                  'The position belongs to the runtime rule table at observation, not an original YAML line. Rule type, configuration source and rule set show only facts recorded then. Missing values are not inferred from the current configuration or fingerprint; inner rule-set entries were not recorded.',
                )),
                Text(
                  text(
                    '来源捕获与诊断读取的有效期不是统计周期；容量裁剪可能更早移除记录。',
                    'Source capture and diagnostic read validity are not statistics periods; capacity trimming may remove records earlier.',
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _EvidenceRecord extends StatelessWidget {
  const _EvidenceRecord({required this.rows});
  final List<TargetEvidenceDetailView> rows;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final detail = rows.first;
    final path =
        detail.pathType == 'direct' ? text('直连', 'Direct') : detail.pathName;
    final expired = detail.summary.validUntilUnixMs > 0 &&
        detail.summary.validUntilUnixMs <=
            DateTime.now().millisecondsSinceEpoch;
    final state = switch (detail.summary.state) {
      'available' => text('本层有通过记录', 'This layer has recorded success'),
      'degraded' => text('本层出现失败', 'This layer has failures'),
      'cooling' => text('本层处于冷却期', 'This layer is cooling down'),
      _ => text('本层未确认', 'This layer is unconfirmed'),
    };
    final ordered = [...rows]..sort((a, b) =>
        (a.observation?.observedAtUnixMs ?? 0)
            .compareTo(b.observation?.observedAtUnixMs ?? 0));
    return ExperienceSection(
        child: ExpansionTile(
            tilePadding: const EdgeInsets.symmetric(vertical: 8),
            childrenPadding: const EdgeInsets.only(bottom: 16),
            title: Text('${targetLevel(context, detail.level)} · $path'),
            subtitle: Text(
                '$state${expired ? ' · ${text('记录已过期', 'Record expired')}' : ''}'),
            children: [
          Padding(
              padding: const EdgeInsets.symmetric(vertical: 12),
              child: Text(targetEvidenceBoundary(context, detail.level))),
          for (final row in ordered)
            Padding(
                padding: const EdgeInsets.symmetric(vertical: 12),
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Text(targetOutcome(context, row),
                          style: Theme.of(context).textTheme.titleMedium),
                      if (row.observation case final fact?) ...[
                        Text(
                            '${targetSource(context, fact.source)} · ${targetTimestamp(context, fact.observedAtUnixMs)}'),
                        Text(
                            '${text('耗时', 'Elapsed')}: ${fact.latencyMs} ms · ${text('有效至', 'Valid until')}: ${targetTimestamp(context, fact.validUntilUnixMs)}'),
                      ],
                      if (row.rawEvent case final event?) ...[
                        if (row.observation == null)
                          Text(text('这次尝试仅作为历史记录，不代表当前可用。换线前仍需重新验证。',
                              'This attempt is retained for diagnosis and does not establish current availability. Verify again before changing its route.')),
                        Text(
                            '${text('原出口', 'Original outbound')}: ${event.originalAdapter.isEmpty ? text('未记录', 'Not recorded') : event.originalAdapter}'),
                        Text(
                            '${text('本次尝试', 'Attempted outbound')}: ${event.candidateAdapter.isEmpty ? text('未记录', 'Not recorded') : event.candidateAdapter}'),
                        Text(
                            '${text('实际出口', 'Actual outbound')}: ${event.actualAdapter.isEmpty ? text('未确认', 'Unconfirmed') : event.actualAdapter}'),
                        if (event.chain.isNotEmpty)
                          Text(
                              '${text('适配器链', 'Adapter chain')}: ${event.chain.join(' → ')}'),
                      ],
                      ExpansionTile(
                          title: Text(text('查看这条证据', 'Inspect this evidence')),
                          childrenPadding: const EdgeInsets.all(12),
                          children: [
                            SelectableText([
                              'level: ${row.level}',
                              'verification: ${row.verificationId}',
                              if (row.observation case final fact?)
                                'source: ${fact.source}\noutcome: ${fact.outcome}\nfailure: ${fact.failureCode}\nhost source: ${fact.hostSource}\nhost confidence: ${fact.hostConfidence}\nDNS valid until: ${fact.dnsValidUntilUnixMs}\nproducer target epoch: ${fact.producerTargetEpoch}\nCore admitted target epoch: ${fact.coreAdmittedTargetEpoch}\nplan: ${fact.planIdentitySha256}\nattempt: ${fact.attemptId}',
                              if (row.rawEvent case final event?)
                                'stage: ${event.stage}\ndial outcome: ${event.dialOutcome}\ndisposition: ${event.disposition}\nerror: ${event.errorClass}\nrule: ${event.ruleFingerprint}\nstarted ns: ${event.startedUnixNs}\ndial ended ns: ${event.endedUnixNs}\nsettled ns: ${event.settledUnixNs}',
                              'layer retained counts: success=${row.summary.successCount}, failure=${row.summary.failureCount}, unknown=${row.summary.unknownCount}, cancelled=${row.summary.cancelledCount}',
                              'reported confidence bps: ${row.summary.confidenceBps}\nconsecutive failures: ${row.summary.consecutiveFailures}\nlatency p50 ms: ${row.summary.latencyP50Ms}\ncooldown until: ${targetTimestamp(context, row.summary.cooldownUntilUnixMs)}\nvalid until: ${targetTimestamp(context, row.summary.validUntilUnixMs)}',
                            ].join('\n'))
                          ]),
                    ])),
        ]));
  }
}

/// Loaded attempts retain their original chronology; a partial page never
/// becomes a claimed complete execution trace.
class _AttemptTimeline extends StatelessWidget {
  const _AttemptTimeline({required this.items});
  final List<TargetEvidenceItemView> items;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final byAttempt = <String, TargetEvidenceDetailView>{};
    for (final item in items) {
      final detail = item.detail;
      final event = detail?.rawEvent;
      if (detail != null && event != null) {
        byAttempt['${event.attemptId}\u0000${event.stage}'] = detail;
      }
    }
    final ordered = byAttempt.values.toList()
      ..sort((a, b) =>
          (BigInt.tryParse(a.rawEvent!.startedUnixNs) ?? BigInt.zero).compareTo(
              BigInt.tryParse(b.rawEvent!.startedUnixNs) ?? BigInt.zero));
    return ExperienceSection(
        child: ExpansionTile(
            key: const Key('target-attempt-timeline'),
            title: Text(text('尝试顺序（已加载）', 'Attempt order · loaded records')),
            childrenPadding: const EdgeInsets.symmetric(vertical: 12),
            children: [
          Text(text('按原始开始时间排列。后续分页和已淘汰记录不在这条时间线中。',
              'Ordered by original start time. Unloaded pages and evicted records are not included.')),
          for (final detail in ordered)
            ListTile(
                contentPadding: const EdgeInsets.symmetric(vertical: 8),
                leading: const Icon(Icons.route_outlined),
                title: Text(detail.rawEvent!.candidateAdapter.isEmpty
                    ? text('未记录尝试出口', 'Attempted outbound not recorded')
                    : detail.rawEvent!.candidateAdapter),
                subtitle: Text(
                    '${targetTimestamp(context, ((BigInt.tryParse(detail.rawEvent!.startedUnixNs) ?? BigInt.zero) ~/ BigInt.from(1000000)).toInt())}\n${targetOutcome(context, detail)}')),
        ]));
  }
}

typedef _ScopedRoutingDecision = ({
  int at,
  String attempt,
  String lane,
  List<String> chain,
  bool? direct
});

Iterable<_ScopedRoutingDecision> _scopedRoutingDecisions(
    pb.RuntimeEnhancementTargetCacheEntry entry) sync* {
  final race = entry.hasLastTlsHelloRace() ? entry.lastTlsHelloRace : null;
  final adoptions = entry.transfer.adoptions;
  for (final adoption in adoptions) {
    if (adoption.attemptId == race?.winnerAttemptId) continue;
    yield (
      at: adoption.observedAtUnixMs.toInt(),
      attempt: adoption.attemptId,
      lane: adoption.selection.actualAttemptLane == 'rank_selected' &&
              const {
                'target_transfer_preferred',
                'transfer_consistency_preferred',
                'short_connection_exploration'
              }.contains(adoption.selection.rankBasis)
          ? adoption.selection.rankBasis
          : adoption.selection.actualAttemptLane,
      direct: null,
      chain: adoption.stage == 'adapter_error'
          ? const <String>[]
          : adoption.adapterChain
    );
  }
  if (race != null) {
    final route = scopedTlsWinnerRoute(entry);
    yield (
      at: race.observedAtUnixMs.toInt(),
      attempt: race.winnerAttemptId,
      lane: 'tls_hello_race',
      direct: route.direct,
      chain: route.chain
    );
  }
  if (race != null || adoptions.isNotEmpty) return;
  final paths = entry.paths.where((p) =>
      p.identityKind == 'scoped_branch' &&
      p.retainedEventCount > 0 &&
      p.summary.lastObservedUnixMs == entry.observedAtUnixMs);
  if (paths.length != 1) return;
  yield (
    at: entry.observedAtUnixMs.toInt(),
    attempt: '',
    lane: '',
    direct: null,
    chain: const <String>[]
  );
}

class _TargetEvidenceChain extends StatelessWidget {
  const _TargetEvidenceChain(
      {required this.target,
      required this.event,
      required this.scoped,
      this.resolvedRule});

  final (String, pb.EnhancementGrantRuleChoice)? resolvedRule;

  final List<pb.RuntimeEnhancementTargetCacheEntry> scoped;
  final TargetIdentityView target;
  final TargetRawEventView? event;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    final theme = Theme.of(context);
    final observations = [
      for (final entry in scoped)
        for (final decision in _scopedRoutingDecisions(entry))
          (entry.source, decision),
    ];
    final witnessed = observations.where((d) => d.$2.attempt.isNotEmpty);
    final decisions = (witnessed.isEmpty ? observations : witnessed.toList())
      ..sort((a, b) => b.$2.at.compareTo(a.$2.at));
    final latest = decisions.firstOrNull;
    final decision = latest == null ||
            decisions.skip(1).any((d) =>
                d.$2.at == latest.$2.at &&
                (d.$1 != latest.$1 || d.$2.attempt != latest.$2.attempt))
        ? null
        : latest.$2;
    final at = decision?.at ?? 0;
    final useScoped =
        at > (event == null ? 0 : _ordinaryObservedUnixMs(event!) ?? 0);
    final value = useScoped ? null : event;
    final unknown = text('待观测', 'Awaiting evidence');
    final scopedMode = switch (decision?.lane) {
      'ordered_prebusiness_fallback' => text('首包回退', 'First-packet fallback'),
      'trial_candidate' => text('获准试用', 'Approved trial'),
      'tls_hello_race' => text('TLS 握手竞速', 'TLS handshake race'),
      'short_connection_exploration' =>
        text('短连接比较授权线路', 'Comparing an authorized route'),
      'transfer_consistency_preferred' =>
        text('按多次下载的典型速率选线', 'Selected by typical download rate'),
      'target_transfer_preferred' =>
        text('根据传输记录选线', 'Transfer-based selection'),
      _ => text('授权范围选路', 'Scoped routing'),
    };
    final mode = useScoped
        ? 'NetPilot · $scopedMode · ${targetTimestamp(context, at)}'
        : value?.ordinaryObservation != null
            ? text('原配置规则', 'Original configuration')
            : value != null && value.planId.isNotEmpty
                ? text('已记录选路', 'Route plan recorded')
                : unknown;
    final scopedSource = useScoped && decision != null ? latest?.$1 : null;
    final rule = resolvedRule?.$2;
    String? matchedRule;
    if (scopedSource != null && scopedSource.ruleFingerprint.isNotEmpty) {
      if (rule != null &&
          resolvedRule?.$1 == scopedSource.catalogIdentitySha256 &&
          rule.ruleFingerprint == scopedSource.ruleFingerprint &&
          rule.ruleSpace == scopedSource.ruleSpace &&
          rule.bindingOrdinal == scopedSource.bindingOrdinal &&
          rule.originalAdapter == scopedSource.originalAdapter) {
        matchedRule = targetMatchedRuleTitle(context, rule.kind, rule.value);
      } else if (event != null &&
          event!.ruleFingerprint == scopedSource.ruleFingerprint &&
          event!.ruleSpace == scopedSource.ruleSpace &&
          event!.originalAdapter == scopedSource.originalAdapter &&
          event!.ruleProviderRevision == scopedSource.catalogIdentitySha256 &&
          event!.ruleType.isNotEmpty) {
        matchedRule = targetMatchedRuleType(context, event!.ruleType);
      } else {
        final fingerprint =
            scopedSource.ruleFingerprint.replaceFirst('sha256:', '');
        matchedRule =
            '${scopedSource.ruleSpace} · ${fingerprint.substring(0, fingerprint.length.clamp(0, 12))} → ${scopedSource.originalAdapter}';
      }
    }
    final cells = [
      (text('目标与传输', 'Target and transport'), target.value),
      (
        text('命中规则', 'Matched rule'),
        matchedRule ??
            (value == null || value.ruleType.isEmpty
                ? unknown
                : [
                    if (value.ruleIndexKnown && value.ruleIndex != null)
                      text('第 ${value.ruleIndex! + 1} 条',
                          'Rule ${value.ruleIndex! + 1}'),
                    targetMatchedRuleType(context, value.ruleType),
                  ].join(' · '))
      ),
      (text('选路模式', 'Routing mode'), mode),
      (
        text('实际出口', 'Observed exit'),
        useScoped && decision != null
            ? decision.chain.isNotEmpty
                ? decision.chain.reversed.join(' → ')
                : switch (decision.direct) {
                    true => 'DIRECT',
                    false =>
                      text('代理出口（未记录节点名）', 'Proxy (node name unavailable)'),
                    null => unknown
                  }
            : value == null || value.actualAdapter.isEmpty
                ? unknown
                : value.actualAdapter
      ),
    ];
    Widget row(int start, int end, {bool showConnectors = false}) =>
        IntrinsicHeight(
          child: Row(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            for (var i = start; i < end; i++) ...[
              if (i > start)
                showConnectors
                    ? const Padding(
                        padding: EdgeInsets.symmetric(horizontal: 1),
                        child: Center(
                          child: Icon(Icons.chevron_right_rounded,
                              size: 14, color: Color(0xff94a3b8)),
                        ),
                      )
                    : const SizedBox(width: 6),
              Expanded(
                child: DecoratedBox(
                  key: ValueKey('target-evidence-hop-${i + 1}'),
                  decoration: BoxDecoration(
                    color: i == 3 ? null : const Color(0xfff8fafc),
                    gradient: i == 3
                        ? const LinearGradient(
                            begin: Alignment.topLeft,
                            end: Alignment.bottomRight,
                            colors: [Color(0xffeff6ff), Color(0xfff8fbff)],
                          )
                        : null,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(
                        color: i == 3
                            ? const Color(0xff93c5fd)
                            : const Color(0xffe2e7f0)),
                  ),
                  child: Padding(
                    padding: const EdgeInsets.all(9),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(children: [
                          if (i == 3) ...[
                            const DecoratedBox(
                              decoration: BoxDecoration(
                                color: NetPilotTheme.brand,
                                shape: BoxShape.circle,
                              ),
                              child: SizedBox.square(dimension: 5),
                            ),
                            const SizedBox(width: 4),
                          ],
                          Expanded(
                            child: Text('0${i + 1} ${cells[i].$1}',
                                maxLines: useScoped && i == 2 ? 4 : 2,
                                overflow: TextOverflow.ellipsis,
                                style: theme.textTheme.labelSmall?.copyWith(
                                    fontSize: 10,
                                    fontWeight: FontWeight.w600,
                                    color: i == 3
                                        ? NetPilotTheme.brand
                                        : const Color(0xff64748b))),
                          ),
                        ]),
                        const SizedBox(height: 3),
                        Tooltip(
                          message:
                              i == 0 ? targetEndpoint(target) : cells[i].$2,
                          child: Text(cells[i].$2,
                              maxLines: i == 0 ? 1 : 2,
                              softWrap: i != 0,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.labelLarge?.copyWith(
                                  fontFamily:
                                      i == 0 || i == 3 ? 'monospace' : null,
                                  fontSize: i == 0 ? 11.5 : 12.2,
                                  fontWeight: FontWeight.w700,
                                  color: i == 2
                                      ? NetPilotTheme.brand
                                      : NetPilotTheme.ink)),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ],
          ]),
        );

    return ExperienceSection(
      child: Padding(
        padding: const EdgeInsets.all(8),
        child:
            Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          ExperienceSectionHeading(text('连接证据链', 'Connection evidence'),
              compact: true),
          const SizedBox(height: 6),
          LayoutBuilder(builder: (context, constraints) {
            final four = constraints.maxWidth >= 600 &&
                MediaQuery.textScalerOf(context).scale(1) <= 1.3;
            return four
                ? row(0, 4, showConnectors: true)
                : Column(children: [
                    row(0, 2),
                    const SizedBox(height: 6),
                    row(2, 4),
                  ]);
          }),
        ]),
      ),
    );
  }
}

class _RecentPathMeasurements extends StatelessWidget {
  const _RecentPathMeasurements({required this.items});

  final List<TargetEvidenceItemView> items;

  @override
  Widget build(BuildContext context) {
    final samples = items
        .map((item) => item.detail)
        .whereType<TargetEvidenceDetailView>()
        .where((detail) =>
            detail.verificationId.isNotEmpty && detail.observation != null)
        .toList()
      ..sort((a, b) => b.observation!.observedAtUnixMs
          .compareTo(a.observation!.observedAtUnixMs));
    if (samples.isEmpty) return const SizedBox.shrink();
    final newest = samples.first.verificationId;
    final paths = <String, TargetObservationView>{};
    for (final sample in samples) {
      if (sample.verificationId == newest && sample.pathName.isNotEmpty) {
        paths.putIfAbsent(sample.pathName, () => sample.observation!);
      }
    }
    if (paths.isEmpty) return const SizedBox.shrink();
    String text(String zh, String en) => targetText(context, zh, en);
    final theme = Theme.of(context);
    final motion = ExperienceMotion.inspection(context);
    return Padding(
      padding: const EdgeInsets.only(top: 8),
      child: ExperienceSection(
        child: Padding(
          padding: const EdgeInsets.all(10),
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            ExperienceSectionHeading(text('最近路径实测', 'Latest path measurements'),
                compact: true),
            const SizedBox(height: 6),
            for (final (index, entry) in paths.entries.indexed)
              Padding(
                key: ValueKey(entry.key),
                padding: EdgeInsets.only(top: index == 0 ? 0 : 6),
                child: Builder(builder: (context) {
                  final sample = entry.value;
                  final failed = sample.failureCode.isNotEmpty;
                  final ms = sample.latencyMs;
                  final color = failed
                      ? NetPilotTheme.problemBright
                      : ms < 40
                          ? const Color(0xff10b981)
                          : ms <= 120
                              ? NetPilotTheme.cyan
                              : NetPilotTheme.cautionBright;
                  final fillTarget = failed
                      ? 1.0
                      : ms > 0
                          ? (40 / ms).clamp(.14, 1.0)
                          : 0.0;
                  return DecoratedBox(
                    decoration: BoxDecoration(
                      color: failed
                          ? NetPilotTheme.problemSurface
                          : const Color(0xfffafbfd),
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(
                        color: failed
                            ? NetPilotTheme.problemBorder
                            : const Color(0xffe2e7f0),
                      ),
                    ),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 10, vertical: 8),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          Row(children: [
                            Expanded(
                                child: Text(entry.key,
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: theme.textTheme.labelLarge?.copyWith(
                                        fontFamily: 'monospace',
                                        fontSize: 12,
                                        color: NetPilotTheme.ink))),
                            const SizedBox(width: 8),
                            Text(
                                failed
                                    ? text('失败', 'Failed')
                                    : ms > 0
                                        ? '$ms ms'
                                        : '—',
                                style: theme.textTheme.labelSmall?.copyWith(
                                    fontFamily: 'monospace',
                                    fontWeight: FontWeight.w700,
                                    color: failed
                                        ? NetPilotTheme.problem
                                        : NetPilotTheme.graphMuted)),
                          ]),
                          if (failed || ms > 0) ...[
                            const SizedBox(height: 5),
                            ClipRRect(
                              borderRadius: BorderRadius.circular(999),
                              child: SizedBox(
                                height: 7,
                                child: Stack(
                                  fit: StackFit.expand,
                                  children: [
                                    const ColoredBox(color: Color(0xffe2e8f0)),
                                    TweenAnimationBuilder<double>(
                                      tween: Tween(
                                          begin: motion == Duration.zero
                                              ? fillTarget
                                              : 0,
                                          end: fillTarget),
                                      duration: motion == Duration.zero
                                          ? Duration.zero
                                          : Duration(
                                              milliseconds: 420 + index * 70),
                                      curve: ExperienceMotion.curve,
                                      builder: (_, value, __) =>
                                          FractionallySizedBox(
                                        alignment:
                                            AlignmentDirectional.centerStart,
                                        widthFactor: value.clamp(0.0, 1.0),
                                        child: ColoredBox(color: color),
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                            ),
                          ],
                        ],
                      ),
                    ),
                  );
                }),
              ),
          ]),
        ),
      ),
    );
  }
}
