import 'dart:async';
import 'package:flutter/material.dart';
import '../bridge/control_v1_errors.dart';
import '../bridge/control_v1_adapters.dart';
import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/temporary_target_route_models.dart';
import '../bridge/scoped_temporary_target_authorization.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';
import 'target_operation_coordinator.dart';
import 'temporary_target_presentation.dart';
import 'temporary_target_route_review_page.dart';

/// Observes temporary desired state independently of the learning page. Clearing
/// learning cannot hide a still-active directive or become a Restore action.
class TemporaryTargetRoutePanel extends StatefulWidget {
  const TemporaryTargetRoutePanel(
      {super.key,
      required this.client,
      required this.operations,
      required this.profile,
      required this.target,
      required this.observation,
      required this.configurationRevision,
      required this.isCurrentOwner,
      required this.connectionControlsBuilder,
      required this.onChanged,
      this.loadAuthoritySource,
      this.onOpenEnhancementGrant,
      this.nowMs,
      this.authority});
  final TemporaryTargetRouteClientPort client;
  final TargetOperationCoordinator operations;
  final ProfileView profile;
  final TargetIdentityView target;
  final pb.RuntimeTemporaryTargetObservationRef? observation;
  final String configurationRevision;
  final bool Function() isCurrentOwner;
  final ConnectionControlsBuilder connectionControlsBuilder;
  final ValueChanged<CoreStateVersionView> onChanged;
  final Listenable? authority;
  final TemporaryTargetAuthoritySource? loadAuthoritySource;
  final VoidCallback? onOpenEnhancementGrant;
  final int Function()? nowMs;
  @override
  State<TemporaryTargetRoutePanel> createState() =>
      _TemporaryTargetRoutePanelState();
}

class _TemporaryTargetRoutePanelState extends State<TemporaryTargetRoutePanel>
    with WidgetsBindingObserver {
  TemporaryTargetRoutesView? _read;
  Object? _error;
  bool _loading = false, _sending = false, _foreground = true;
  int _generation = 0;
  Timer? _timer;
  String? _refreshedCommitIntent;
  bool _awaitingAcknowledgement = false, _readInvalidated = false;
  CoreStateVersionView? _minimumReadVersion;
  int get _now => widget.nowMs?.call() ?? DateTime.now().millisecondsSinceEpoch;
  String text(String zh, String en) => targetText(context, zh, en);
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    widget.authority?.addListener(_authorityChanged);
    widget.operations.addListener(_operationChanged);
    _load();
    _timer = Timer.periodic(const Duration(seconds: 5), (_) {
      if (mounted &&
          _foreground &&
          ModalRoute.of(context)?.isCurrent == true &&
          !_loading &&
          !_sending) {
        _load();
      }
    });
  }

  @override
  void didUpdateWidget(TemporaryTargetRoutePanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.authority != widget.authority) {
      oldWidget.authority?.removeListener(_authorityChanged);
      widget.authority?.addListener(_authorityChanged);
    }
    if (oldWidget.operations != widget.operations) {
      oldWidget.operations.removeListener(_operationChanged);
      widget.operations.addListener(_operationChanged);
    }
    if (oldWidget.profile.id != widget.profile.id ||
        oldWidget.target != widget.target ||
        oldWidget.client != widget.client) {
      _generation++;
      _read = null;
      _loading = false;
      _refreshedCommitIntent = null;
      _awaitingAcknowledgement = false;
      _readInvalidated = false;
      _minimumReadVersion = null;
      _load();
    }
  }

  @override
  void dispose() {
    _generation++;
    _timer?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    widget.authority?.removeListener(_authorityChanged);
    widget.operations.removeListener(_operationChanged);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    if (_foreground) _load();
  }

  void _authorityChanged() {
    if (mounted) setState(() {});
  }

  void _operationChanged() {
    if (!mounted) return;
    final intent = widget.operations.pending;
    final receipt = widget.operations.temporaryCommit?.mutation ??
        widget.operations.temporaryStatus?.receipt;
    final ownCommit = intent?.isTemporaryRoute == true &&
        intent!.profileId == widget.profile.id &&
        intent.target == widget.target &&
        receipt?.state == common.MutationState.MUTATION_STATE_COMMITTED;
    final newCommit =
        ownCommit && intent.contentSha256 != _refreshedCommitIntent;
    final acknowledged = _awaitingAcknowledgement && intent == null;
    if (newCommit || acknowledged) {
      if (newCommit) {
        _refreshedCommitIntent = intent.contentSha256;
        _awaitingAcknowledgement = true;
        _minimumReadVersion = controlV1StateVersionView(receipt!.stateVersion);
      } else {
        _awaitingAcknowledgement = false;
      }
      // A standalone review can cover this panel. Refresh on its confirmed
      // commit and acknowledgement instead of waiting for the visible-page
      // timer. Fence a read started before the change; its late reply must not
      // restore an empty slot or an older installation status.
      _generation++;
      _loading = false;
      _readInvalidated = true;
    }
    setState(() {});
    if (newCommit || acknowledged) _load();
  }

  Future<void> _load() async {
    if (_loading || _sending || !_foreground) return;
    final generation = ++_generation;
    setState(() {
      _loading = true;
    });
    try {
      final value =
          await widget.client.readTarget(widget.profile.id, widget.target);
      if (!mounted || generation != _generation) return;
      if (_minimumReadVersion != null &&
          !value.sourceStateVersion.covers(_minimumReadVersion!)) {
        throw const FormatException('route read predates confirmed mutation');
      }
      setState(() {
        _read = value;
        _readInvalidated = false;
        _error = null;
      });
    } catch (error) {
      if (mounted && generation == _generation) {
        setState(() {
          _error = error;
        });
      }
    } finally {
      if (mounted && generation == _generation) {
        setState(() {
          _loading = false;
        });
      }
    }
  }

  bool get _canChoose =>
      _foreground &&
      widget.isCurrentOwner() &&
      widget.loadAuthoritySource != null &&
      widget.operations.enhancementGrantClient != null &&
      widget.configurationRevision.isNotEmpty &&
      widget.operations.canCreate &&
      widget.operations.temporaryClient != null &&
      _read != null &&
      !_readInvalidated &&
      _read!.isFreshAt(_now) &&
      _error == null &&
      !_loading &&
      !_sending &&
      _read!.facts.configurationRevision == widget.configurationRevision;
  Future<void> _choose() async {
    final read = _read;
    if (!_canChoose || read == null) return;
    await Navigator.of(context).push<void>(MaterialPageRoute(
        builder: (_) => TemporaryTargetRouteReviewPage(
            client: widget.client,
            operations: widget.operations,
            profile: widget.profile,
            target: widget.target,
            configurationRevision: widget.configurationRevision,
            slotRevision: read.facts.slotRevision,
            observation: widget.observation,
            loadAuthoritySource: widget.loadAuthoritySource,
            onOpenEnhancementGrant: widget.onOpenEnhancementGrant,
            isCurrentOwner: widget.isCurrentOwner,
            connectionControlsBuilder: widget.connectionControlsBuilder,
            onChanged: widget.onChanged,
            nowMs: widget.nowMs,
            authority: widget.authority)));
    if (mounted) _load();
  }

  Future<void> _revoke(pb.RuntimeTemporaryTargetRouteRecord record) async {
    if (!widget.operations.canCreate ||
        _sending ||
        _readInvalidated ||
        _error != null ||
        _read?.isFreshAt(_now) != true) {
      return;
    }
    final frozen = record.deepCopy()..freeze();
    final accepted = await showDialog<bool>(
        context: context,
        builder: (dialogContext) => connectionAwareDialog(dialogContext,
            controlsBuilder: widget.connectionControlsBuilder,
            child: AlertDialog(
                scrollable: true,
                title: Text(text('恢复自动选择？', 'Restore automatic routing?')),
                content: Text(
                    '${temporaryScopeLabel(context, temporaryRecordScope(frozen))}\n\n${text('停止为这个目标临时指定线路。后续新连接将按当前配置自动选择，已有连接由原应用自行重试。', 'Remove this target’s temporary path. New connections use automatic routing under the current configuration; the original app controls retries for existing connections.')}'),
                actions: [
                  TextButton(
                      onPressed: () => Navigator.pop(dialogContext, false),
                      child: Text(text('取消', 'Cancel'))),
                  FilledButton(
                      key: const Key('temporary-revoke-confirm'),
                      onPressed: () => Navigator.pop(dialogContext, true),
                      child: Text(text('恢复自动', 'Restore automatic')))
                ])));
    if (accepted != true || !mounted) return;
    bool reviewed() =>
        mounted &&
        _foreground &&
        _error == null &&
        !_readInvalidated &&
        _read?.isFreshAt(_now) == true &&
        _read?.records.any((r) =>
                r.recordId == frozen.recordId &&
                r.recordRevision == frozen.recordRevision &&
                r.recordSha256 == frozen.recordSha256 &&
                r.slotRevision == frozen.slotRevision) ==
            true;
    if (!reviewed()) return;
    setState(() {
      _sending = true;
      _error = null;
    });
    try {
      final result = await widget.operations.changeTemporaryRoute(
          pb.ExecuteRequest(
              revokeRuntimeTemporaryTargetRoute:
                  pb.RevokeRuntimeTemporaryTargetRouteRequest(
                      profileId: widget.profile.id,
                      recordId: frozen.recordId,
                      expectedRecordRevision: frozen.recordRevision,
                      expectedRecordSha256: frozen.recordSha256,
                      expectedSlotRevision: frozen.slotRevision)),
          reviewedScope: frozen.hasScoped() ? null : frozen.matchScope,
          reviewedPath: frozen.hasScoped() ? null : frozen.selectedPath.path,
          reviewedScopedContext:
              frozen.hasScoped() ? frozen.scoped.source : null,
          profileDisplayName: widget.profile.sourceName,
          canSendReviewed: reviewed);
      if (mounted) {
        widget
            .onChanged(controlV1StateVersionView(result.mutation.stateVersion));
      }
    } catch (error) {
      if (mounted) {
        setState(() {
          _error = error;
        });
      }
    } finally {
      if (mounted) {
        setState(() {
          _sending = false;
        });
        _load();
      }
    }
  }

  String _state(pb.RuntimeTemporaryTargetRouteRecord record, bool fresh) {
    if (!fresh || _error != null) {
      return text('生效状态待更新', 'Installation status needs refresh');
    }
    return switch (record.executionStatus.state) {
      pb.RuntimeTemporaryTargetExecutionState
            .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE =>
        _now < record.expiresAtUnixMs.toInt()
            ? text('临时线路已生效', 'Temporary route installed')
            : text('期限已到，正在确认恢复自动', 'Expired; confirming automatic routing'),
      pb.RuntimeTemporaryTargetExecutionState
            .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE =>
        text('已确认停止临时选路', 'Temporary route removal confirmed'),
      pb.RuntimeTemporaryTargetExecutionState
            .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL =>
        record.state ==
                pb.RuntimeTemporaryTargetRouteState
                    .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE
            ? text('已保存，等待线路生效', 'Saved; waiting for installation')
            : text('已结束，等待恢复自动', 'Ended; waiting for automatic routing'),
      _ => record.state ==
              pb.RuntimeTemporaryTargetRouteState
                  .RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE
          ? text('已保存，暂无法确认生效状态', 'Saved; installation status unavailable')
          : text('临时选择已结束，运行状态待确认',
              'Temporary selection ended; runtime status unconfirmed'),
    };
  }

  Widget _emptyState(TemporaryTargetRoutesView? read,
      {required bool fresh, required bool unknownEmpty}) {
    final status = read == null || _error != null
        ? _loading && _error == null
            ? text('正在核对临时设置', 'Checking temporary settings')
            : text('临时设置状态暂不可用', 'Temporary settings unavailable')
        : !fresh
            ? text('临时设置状态待刷新', 'Temporary settings need a refresh')
            : unknownEmpty
                ? text('未设置临时线路 · 生效状态待核对',
                    'No saved temporary route · runtime status unconfirmed')
                : text('未设置临时线路', 'No temporary route set');
    final chooseButton = widget.loadAuthoritySource == null
        ? null
        : TextButton.icon(
            key: const Key('temporary-route-choose'),
            onPressed: _canChoose ? _choose : null,
            icon: const Icon(Icons.route_outlined, size: 16),
            label: Text(text('临时换线', 'Use a temporary route')),
            style: TextButton.styleFrom(
              visualDensity: VisualDensity.standard,
              tapTargetSize: MaterialTapTargetSize.padded,
              minimumSize: const Size(48, 34),
              padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
              textStyle: Theme.of(context)
                  .textTheme
                  .labelMedium
                  ?.copyWith(fontWeight: FontWeight.w700),
            ));
    return ExperienceSection(
        key: const Key('temporary-route-empty'),
        child: Padding(
            padding: const EdgeInsets.fromLTRB(10, 4, 6, 4),
            child: LayoutBuilder(builder: (context, constraints) {
              final inline = chooseButton != null &&
                  constraints.maxWidth >= 400 &&
                  MediaQuery.textScalerOf(context).scale(1) <= 1.3;
              return Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(children: [
                      Icon(Icons.alt_route,
                          size: 17,
                          color:
                              Theme.of(context).colorScheme.onSurfaceVariant),
                      const SizedBox(width: 8),
                      Expanded(
                          child: Text(status,
                              key: const Key('temporary-route-status'),
                              style: Theme.of(context)
                                  .textTheme
                                  .bodySmall
                                  ?.copyWith(
                                      color: Theme.of(context)
                                          .colorScheme
                                          .onSurfaceVariant))),
                      if (inline) chooseButton,
                      IconButton(
                          key: const Key('temporary-route-refresh'),
                          tooltip: text('刷新线路状态', 'Refresh routing status'),
                          onPressed: _loading || _sending ? null : _load,
                          icon: const Icon(Icons.refresh, size: 18)),
                    ]),
                    if (!inline && chooseButton != null) chooseButton,
                  ]);
            })));
  }

  @override
  Widget build(BuildContext context) {
    final read = _read;
    final records =
        read?.records ?? const <pb.RuntimeTemporaryTargetRouteRecord>[];
    final active = read?.activeRecord;
    final latest = records.isEmpty
        ? null
        : records
            .reduce((a, b) => a.createdAtUnixMs > b.createdAtUnixMs ? a : b);
    final record = active ?? latest;
    final fresh = !_readInvalidated && read?.isFreshAt(_now) == true;
    final unknownEmpty = read?.facts.emptySlotExecutionStatus.state !=
        pb.RuntimeTemporaryTargetExecutionState
            .RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE;
    final pending = widget.operations.pending;
    final hasOwnPending = pending?.isTemporaryRoute == true &&
        pending!.profileId == widget.profile.id &&
        pending.target == widget.target;
    if (record == null && !hasOwnPending && !_readInvalidated) {
      return _emptyState(read, fresh: fresh, unknownEmpty: unknownEmpty);
    }
    return ExperienceSection(
        key: const Key('temporary-route-record'),
        child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(children: [
                    const Icon(Icons.alt_route, size: 21),
                    const SizedBox(width: 10),
                    Expanded(
                        child: Text(text('临时线路', 'Temporary route'),
                            style: Theme.of(context).textTheme.titleMedium)),
                    IconButton(
                        key: const Key('temporary-route-refresh'),
                        tooltip: text('刷新线路状态', 'Refresh routing status'),
                        onPressed: _loading || _sending ? null : _load,
                        icon: const Icon(Icons.refresh, size: 20))
                  ]),
                  const SizedBox(height: 8),
                  Text(
                      record != null
                          ? _state(record, fresh)
                          : read == null
                              ? _loading
                                  ? text('正在读取线路状态', 'Reading routing status')
                                  : text(
                                      '线路状态暂不可用', 'Routing status unavailable')
                              : _readInvalidated
                                  ? text('临时选择已更新，正在核对状态',
                                      'Temporary choice changed; checking status')
                                  : !fresh || unknownEmpty || _error != null
                                      ? text('未设置 · 运行状态待确认',
                                          'Not set · runtime status unconfirmed')
                                      : text('自动选择线路', 'Automatic routing'),
                      key: const Key('temporary-route-status')),
                  if (record != null) ...[
                    const SizedBox(height: 8),
                    Text(temporaryRecordPathLabel(context, record),
                        style: Theme.of(context).textTheme.titleLarge),
                    Text(temporaryScopeLabel(
                        context, temporaryRecordScope(record))),
                    Text(
                        '${text('期限', 'Expires')}: ${temporaryTimeLabel(context, record.expiresAtUnixMs.toInt())}'),
                  ] else if (hasOwnPending) ...[
                    const SizedBox(height: 8),
                    Text(targetEndpoint(widget.target)),
                    Text(text('请在操作记录中核对这次临时设置的结果。',
                        'Review the saved operation to confirm this temporary setting.')),
                  ],
                  if (_error != null)
                    Padding(
                        padding: const EdgeInsets.only(top: 8),
                        child: Text(_error is NetPilotMutationPendingException
                            ? text('操作结果尚未确认，请在操作恢复入口查询原结果。',
                                'The outcome is unconfirmed. Query the saved operation from recovery.')
                            : text('线路状态暂不可用。保留上次记录，请刷新后再操作。',
                                'Routing status is unavailable. Previous records are retained; refresh before acting.'))),
                  if (widget.loadAuthoritySource != null || active != null) ...[
                    const SizedBox(height: 12),
                    Wrap(spacing: 8, runSpacing: 8, children: [
                      OutlinedButton.icon(
                          key: const Key('temporary-route-choose'),
                          onPressed: _canChoose ? _choose : null,
                          icon: const Icon(Icons.route_outlined, size: 18),
                          label: Text(text('临时换线', 'Use a temporary route'))),
                      if (active != null)
                        OutlinedButton(
                            key: const Key('temporary-route-restore'),
                            onPressed: widget.operations.canCreate &&
                                    widget.operations.temporaryClient != null &&
                                    _foreground &&
                                    !_sending &&
                                    !_loading &&
                                    fresh &&
                                    _error == null
                                ? () => _revoke(active)
                                : null,
                            child: Text(text('恢复自动', 'Restore automatic'))),
                    ]),
                  ],
                  ExpansionTile(
                      key: const Key('temporary-route-explanation'),
                      tilePadding: EdgeInsets.zero,
                      shape: const Border(),
                      collapsedShape: const Border(),
                      title: Text(
                          text('使用说明与记录', 'How it works and recent use'),
                          style: Theme.of(context).textTheme.labelLarge),
                      children: [
                        Text(text('临时选择仅影响这个目标的后续新连接，默认到期恢复自动。',
                            'A temporary route affects only this target’s new connections and expires back to automatic routing.')),
                        if (read != null)
                          Text(
                              '${text('读取于', 'Observed at')}: ${temporaryTimeLabel(context, read.facts.observedAtUnixMs.toInt())}'),
                        if (widget.loadAuthoritySource == null)
                          Text(text('预览需要当前网络上保留的目标连接记录。',
                              'Preview requires a retained target connection on the current network.')),
                        if (record != null) ...[
                          const SizedBox(height: 8),
                          Text(text('这里记录线路使用事实，不代表网站或下载任务已完成。',
                              'These are routing facts, not confirmation that a website or download completed.')),
                          if (record.recentUses.isEmpty &&
                              record.scopedRecentUses.isEmpty)
                            Text(text('暂无保留的使用记录', 'No retained use records')),
                          for (final use in record.recentUses)
                            ListTile(
                                dense: true,
                                contentPadding: EdgeInsets.zero,
                                title: Text(use.actualAdapter.isEmpty
                                    ? use.candidateAdapter
                                    : use.actualAdapter),
                                subtitle: Text(
                                    '${use.transport.toUpperCase()} · ${temporaryDialLabel(context, use.dialOutcome)}\n${temporaryTimeLabel(context, (use.endedUnixNs ~/ 1000000).toInt())}')),
                          for (final use in record.scopedRecentUses)
                            ListTile(
                                key: ValueKey(
                                    'temporary-use-${use.attemptReference}'),
                                dense: true,
                                contentPadding: EdgeInsets.zero,
                                title: Text(use.adapterChain.join(' → ')),
                                subtitle: Text(
                                    '${temporaryDialLabel(context, use.dialOutcome)}\n${text('上传', 'Upload')}: ${use.uploadBytes.toStringUnsigned()} B · ${text('下载', 'Download')}: ${use.downloadBytes.toStringUnsigned()} B\n${temporaryTimeLabel(context, use.settledAtUnixMs.toInt())}')),
                        ],
                      ]),
                ])));
  }
}
