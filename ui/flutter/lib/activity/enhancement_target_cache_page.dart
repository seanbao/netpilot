import 'dart:async';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import 'activity_review_layout.dart';
import '../bridge/control_v1_adapters.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/scoped_target_transfer_models.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';
import 'target_operation_coordinator.dart';
import 'target_operation_pending_card.dart';
import 'scoped_target_result_panel.dart';

/// A user-owned, exact-scope history task. Reads never renew permissions or
/// replay a mutation; leaving this page retains the global Host intent slot.
class EnhancementTargetCachePageWidget extends StatefulWidget {
  const EnhancementTargetCachePageWidget(
      {super.key,
      required this.client,
      required this.operations,
      required this.profileId,
      required this.profileName,
      required this.isCurrent,
      this.target,
      this.authority,
      this.onChanged,
      this.connectionControlsBuilder,
      this.nowMs});
  final EnhancementTargetCacheClientPort client;
  final TargetOperationCoordinator operations;
  final String profileId, profileName;
  final TargetIdentityView? target;
  final bool Function() isCurrent;
  final Listenable? authority;
  final ValueChanged<CoreStateVersionView>? onChanged;
  final ConnectionControlsBuilder? connectionControlsBuilder;
  final int Function()? nowMs;
  @override
  State<EnhancementTargetCachePageWidget> createState() =>
      _EnhancementTargetCachePageState();
}

class _EnhancementTargetCachePageState
    extends State<EnhancementTargetCachePageWidget>
    with WidgetsBindingObserver {
  Timer? _expiryTimer;
  bool _foreground = true;
  bool _audit = false;
  EnhancementTargetCachePage? _page;
  final _entries = <pb.RuntimeEnhancementTargetCacheEntry>[];
  bool _reading = false, _sending = false, _stale = false;
  String? _error;
  int _epoch = 0;
  final _transferControls = <TargetIdentityView, TargetTransferControlView>{};
  int get _now => widget.nowMs?.call() ?? DateTime.now().millisecondsSinceEpoch;
  String text(String zh, String en) => targetText(context, zh, en);
  String _endpointLabel(TargetIdentityView target) =>
      '${targetEndpoint(target)} · ${targetProtocol(context, target)}';
  bool get _current => mounted && widget.isCurrent() && !_stale;
  bool get _canWrite =>
      _current &&
      !_reading &&
      !_sending &&
      _error == null &&
      _page != null &&
      widget.operations.canCreate;
  String _time(int value) => DateTime.fromMillisecondsSinceEpoch(value)
      .toLocal()
      .toString()
      .split('.')
      .first;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    widget.authority?.addListener(_authorityChanged);
    widget.operations.addListener(_operationChanged);
    _read();
  }

  @override
  void didUpdateWidget(covariant EnhancementTargetCachePageWidget oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.authority != widget.authority) {
      oldWidget.authority?.removeListener(_authorityChanged);
      widget.authority?.addListener(_authorityChanged);
    }
    if (oldWidget.operations != widget.operations) {
      oldWidget.operations.removeListener(_operationChanged);
      widget.operations.addListener(_operationChanged);
    }
    if (oldWidget.profileId != widget.profileId ||
        oldWidget.target != widget.target ||
        oldWidget.client != widget.client ||
        oldWidget.operations != widget.operations) {
      _epoch++;
      _audit = false;
      _page = null;
      _entries.clear();
      _transferControls.clear();
      _stale = false;
      _reading = false;
      _sending = false;
      _error = null;
      _read();
    } else {
      _authorityChanged();
    }
    _scheduleLocalExpiry();
  }

  // Local presentation boundaries only. No read, probe, mutation or immutable
  // snapshot timestamp/permission/trial renewal occurs when time advances.
  void _scheduleLocalExpiry() {
    _expiryTimer?.cancel();
    _expiryTimer = null;
    if (!mounted || !_foreground) return;
    final now = _now;
    final deadlines = <int>[];
    final page = _page;
    if (page != null) {
      deadlines.add(page.readUnixMs + 120000);
      deadlines.add(page.facts.restoreValidUntilUnixMs.toInt());
    }
    for (final entry in _entries) {
      deadlines.add(entry.validUntilUnixMs.toInt());
      if (entry.hasTransfer()) {
        deadlines.add(entry.transfer.createdAtUnixMs.toInt());
        deadlines.add(entry.transfer.validUntilUnixMs.toInt());
      }
      deadlines
          .addAll(entry.setupPriors.map((p) => p.validUntilUnixMs.toInt()));
      deadlines.addAll(
          entry.responseStartPriors.map((p) => p.validUntilUnixMs.toInt()));
      deadlines.addAll(
          entry.datagramAttempts.map((p) => p.validUntilUnixMs.toInt()));
    }
    final future = deadlines.where((d) => d > now).toList()..sort();
    if (future.isEmpty) return;
    _expiryTimer = Timer(Duration(milliseconds: future.first - now), () {
      if (!mounted || !_foreground) return;
      setState(() {});
      _scheduleLocalExpiry();
    });
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    if (!_foreground) {
      _expiryTimer?.cancel();
      _expiryTimer = null;
      return;
    }
    if (mounted) setState(() {});
    _scheduleLocalExpiry();
  }

  void _operationChanged() {
    if (mounted) setState(() {});
  }

  void _authorityChanged() {
    if (mounted && !widget.isCurrent()) {
      _epoch++;
      setState(() {
        _stale = true;
        _reading = false;
      });
    }
  }

  @override
  void dispose() {
    _epoch++;
    _expiryTimer?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    widget.authority?.removeListener(_authorityChanged);
    widget.operations.removeListener(_operationChanged);
    super.dispose();
  }

  Future<void> _read({bool more = false}) async {
    if (_reading || _sending || !widget.isCurrent()) return;
    final before = _page;
    if (more && (before == null || before.complete || _stale)) return;
    final epoch = ++_epoch;
    setState(() {
      _reading = true;
      _error = null;
    });
    try {
      CoreStateVersionView? minimum;
      if (before != null) {
        minimum = controlV1StateVersionView(before.facts.sourceStateVersion);
      }
      final committed = widget.operations.enhancementCacheCommit;
      if (committed != null && committed.result.profileId == widget.profileId) {
        final version =
            controlV1StateVersionView(committed.mutation.stateVersion);
        if (minimum == null || version.covers(minimum)) {
          minimum = version;
        }
      }
      final incoming = more
          ? await widget.client.next(before!)
          : await widget.client.read(widget.profileId,
              target: widget.target, minimumStateVersion: minimum);
      if (!mounted || epoch != _epoch || !widget.isCurrent()) return;
      if (incoming.facts.profileId != widget.profileId ||
          incoming.target != widget.target ||
          !enhancementCacheSnapshotId(incoming.facts.snapshotId) ||
          !incoming.freshAt(_now) ||
          more && !incoming.continues(before!) ||
          !more && incoming.offset != 0 ||
          incoming.facts.entries.any(
              (entry) => more && _entries.any((old) => old.id == entry.id))) {
        throw const FormatException(
            'cache page ownership or continuation changed');
      }
      setState(() {
        if (!more) _entries.clear();
        _entries.addAll(incoming.facts.entries);
        _page = incoming;
        _stale = false;
      });
    } catch (_) {
      if (mounted && epoch == _epoch) {
        setState(() {
          _error = more ? 'partial' : 'read';
        });
      }
    } finally {
      if (mounted && epoch == _epoch) {
        setState(() {
          _reading = false;
        });
        _scheduleLocalExpiry();
      }
    }
  }

  bool _reviewCurrent(EnhancementTargetCachePage page, int epoch) =>
      mounted &&
      widget.isCurrent() &&
      !_stale &&
      identical(_page, page) &&
      epoch == _epoch &&
      page.freshAt(_now) &&
      !_reading &&
      _error == null;

  bool get _canTransferReview =>
      _current &&
      !_reading &&
      !_sending &&
      widget.operations.canCreate &&
      widget.operations.transferControlClient != null &&
      widget.operations.clearClient != null;

  Future<void> _changeTransfer(TargetIdentityView target) async {
    if (!_canTransferReview || !{'tcp', 'udp'}.contains(target.protocol)) {
      return;
    }
    final udp = target.protocol == 'udp';
    final profileId = widget.profileId;
    final selectedTarget = widget.target;
    final operations = widget.operations;
    final cacheClient = widget.client;
    final evidence = operations.clearClient!;
    final transferClient = operations.transferControlClient;
    final epoch = ++_epoch;
    bool owned() =>
        mounted &&
        epoch == _epoch &&
        widget.isCurrent() &&
        !_stale &&
        widget.profileId == profileId &&
        widget.target == selectedTarget &&
        widget.client == cacheClient &&
        widget.operations == operations &&
        operations.clearClient == evidence &&
        operations.transferControlClient == transferClient;
    bool valid(TargetEvidencePageView page) =>
        owned() &&
        page.profileId == profileId &&
        page.selectedTarget == target &&
        enhancementCacheHash(page.configurationRevision) &&
        page.transferControl != null &&
        page.transferControl!.revision != Int64(-1) &&
        _now >= page.snapshotUnixMs &&
        _now - page.snapshotUnixMs < enhancementCacheSnapshotTtlMs;
    setState(() {
      _sending = true;
      _error = null;
    });
    try {
      // This fresh exact-target control CAS is independent of cache history,
      // cacheRevision, targetFound and whether any learning record exists.
      final page = await evidence.targetDetails(profileId, target);
      if (!mounted || !owned()) return;
      if (!valid(page)) {
        throw const FormatException('target control unavailable');
      }
      final control = page.transferControl!;
      setState(() => _transferControls[target] = control);
      final allowed = await showDialog<bool>(
          context: context,
          builder: (dialogContext) => connectionAwareDialog(dialogContext,
              controlsBuilder: widget.connectionControlsBuilder,
              child: AlertDialog(
                scrollable: true,
                title: Text(udp
                    ? control.paused
                        ? text(
                            '恢复 UDP 下载评估？', 'Resume UDP download assessment?')
                        : text('暂停 UDP 下载评估？', 'Pause UDP download assessment?')
                    : control.paused
                        ? text('恢复这个目标的自动下载评估？',
                            'Resume automatic download assessment?')
                        : text('停止这个目标的下载试用？',
                            'Stop download trials for this target?')),
                content: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(widget.profileName.isEmpty
                          ? profileId
                          : widget.profileName),
                      Text(_endpointLabel(target)),
                      const SizedBox(height: 12),
                      Text(udp
                          ? (control.paused
                              ? text('新 UDP 关联可重新使用已授权路径的被动速率记录。',
                                  'New UDP associations can use passive rate records for authorized paths again.')
                              : text('暂停此目标的 UDP 速率采样及基于速率的选路。',
                                  'Pause UDP rate sampling and rate-based routing for this target.'))
                          : control.paused
                              ? text(
                                  '仅解除此目标的试用暂停。新连接仍需当前来源、授权、合格样本与预算；不会重放下载、恢复旧权限或延长期限。',
                                  'Only remove this target’s trial pause. New connections still require current sources, permissions, qualifying samples and budgets. Downloads are not replayed, and old permissions or deadlines are not renewed.')
                              : text(
                                  '仅停止此目标后续新连接的传输试用，不中断已有下载，不清除学习，不撤销增强授权，也不更改原 YAML 或规则。',
                                  'Only pause transfer trials on future connections for this target. Existing downloads, learning, enhancement permissions, original YAML and rules are unchanged.')),
                    ]),
                actions: [
                  TextButton(
                      onPressed: () => Navigator.pop(dialogContext, false),
                      child: Text(text('取消', 'Cancel'))),
                  FilledButton(
                      key: const Key('transfer-control-confirm'),
                      onPressed: () => Navigator.pop(dialogContext, true),
                      child: Text(udp
                          ? (control.paused
                              ? text('恢复 UDP 评估', 'Resume UDP assessment')
                              : text('暂停 UDP 评估', 'Pause UDP assessment'))
                          : control.paused
                              ? text('恢复自动', 'Resume automatic')
                              : text('停止试用', 'Stop trial')))
                ],
              )));
      if (allowed != true || !valid(page) || !operations.canCreate) return;
      final result = await operations.changeTransferControl(
          pb.ExecuteRequest(
              setRuntimeTargetTransferPaused:
                  pb.SetRuntimeTargetTransferPausedRequest(
                      profileId: profileId,
                      target: enhancementCacheTarget(target),
                      expectedConfigurationRevision: page.configurationRevision,
                      expectedControlRevision: control.revision,
                      paused: !control.paused)),
          profileDisplayName: widget.profileName,
          canSendReviewed: () => valid(page));
      if (!owned()) return;
      widget.onChanged
          ?.call(controlV1StateVersionView(result.mutation.stateVersion));
      // A receipt is not optimistic UI/native success. Read the current control
      // independently, using its committed Core generation as a lower bound.
      final refreshed = await evidence.targetDetails(profileId, target,
          minimumStateVersion:
              controlV1StateVersionView(result.mutation.stateVersion));
      if (valid(refreshed)) {
        setState(() => _transferControls[target] = refreshed.transferControl!);
      } else if (owned()) {
        throw const FormatException('current target control unavailable');
      }
    } catch (_) {
      if (owned()) setState(() => _error = 'transfer');
    } finally {
      if (mounted && epoch == _epoch) setState(() => _sending = false);
    }
  }

  Widget _transferAction(TargetIdentityView target, Key key) => TextButton(
      key: key,
      onPressed: _canTransferReview && {'tcp', 'udp'}.contains(target.protocol)
          ? () => _changeTransfer(target)
          : null,
      child: Text(target.protocol == 'udp'
          ? switch (_transferControls[target]?.paused) {
              null => text('管理此目标的 UDP 下载评估', 'Manage UDP download assessment'),
              true => text('恢复此目标的 UDP 下载评估', 'Resume UDP download assessment'),
              false => text('暂停此目标的 UDP 下载评估', 'Pause UDP download assessment'),
            }
          : _transferControls[target] == null
              ? text('管理这个目标的下载试用', 'Manage download trials for this target')
              : _transferControls[target]!.paused
                  ? text(
                      '恢复这个目标的自动下载评估', 'Resume automatic download assessment')
                  : text(
                      '停止这个目标的下载试用', 'Stop download trials for this target')));

  Future<void> _change(
      {TargetIdentityView? target, bool restore = false}) async {
    if (!_canWrite) return;
    final profileId = widget.profileId;
    final selectedTarget = widget.target;
    final client = widget.client;
    final operations = widget.operations;
    // A continuation is immutable history, including after another owner has
    // cleared the live cache. Always obtain a new first-page CAS BEFORE review;
    // never turn an old captured snapshot into a fresh mutation baseline.
    await _read();
    if (!mounted) return;
    final page = _page;
    if (!_canWrite ||
        page == null ||
        widget.profileId != profileId ||
        widget.target != selectedTarget ||
        widget.client != client ||
        widget.operations != operations) {
      return;
    }
    final epoch = _epoch;
    final saved =
        page.facts.savedTargets.map(enhancementCacheTargetView).toList();
    if (restore &&
        (page.facts.savedSnapshotId.isEmpty ||
            saved.isEmpty ||
            page.facts.restoreValidUntilUnixMs.toInt() <= _now)) {
      return;
    }
    final allowed = await showDialog<bool>(
        context: context,
        builder: (dialogContext) => connectionAwareDialog(dialogContext,
            controlsBuilder: widget.connectionControlsBuilder,
            child: AlertDialog(
              scrollable: true,
              title: Text(restore
                  ? text(
                      '恢复原快照的学习历史？', 'Restore the original learning history?')
                  : target == null
                      ? text('清除这个配置的全部增强学习？',
                          'Clear all enhancement learning for this configuration?')
                      : text('清除这个目标的增强学习？',
                          'Clear enhancement learning for this target?')),
              content: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(widget.profileName.isEmpty
                        ? widget.profileId
                        : widget.profileName),
                    const SizedBox(height: 12),
                    if (restore) ...[
                      Text(text('原快照包含以下目标，不仅是当前查看的目标：',
                          'The original snapshot contains these targets, not only the target currently displayed:')),
                      for (final endpoint in saved)
                        Text(_endpointLabel(endpoint)),
                      const SizedBox(height: 12),
                      Text(
                          '${text('原有效期截至', 'Original validity ends')}: ${_time(page.facts.restoreValidUntilUnixMs.toInt())}'),
                      Text(text('仅恢复仍未过期的历史；新记录不会被旧记录覆盖。不会延长期限、恢复权限或迁移已有连接。',
                          'Only unexpired history is restored; newer records are not overwritten. Deadlines and permissions are not renewed, and existing connections are not migrated.')),
                    ] else ...[
                      Text(target == null
                          ? text('范围：这个配置的全部增强学习记录',
                              'Scope: all enhancement learning in this configuration')
                          : _endpointLabel(target)),
                      Text(text('清除学习与传输历史，只影响后续新连接的评估。原 YAML、规则、增强授权和已有连接不变。',
                          'Clear learning and transfer history for future connection assessment. Original YAML, rules, enhancement permissions and existing connections remain unchanged.')),
                      Text(text(
                          '若 Core 保存了原快照，可在原期限内单独审阅恢复；清除本身不恢复自动选择或解除临时线路。',
                          'If Core saves an original snapshot, it can be reviewed separately for restoration within its original deadline. Clearing does not remove temporary routing settings.')),
                    ],
                  ]),
              actions: [
                TextButton(
                    onPressed: () => Navigator.pop(dialogContext, false),
                    child: Text(text('取消', 'Cancel'))),
                FilledButton(
                    key: const Key('cache-confirm'),
                    onPressed: () => Navigator.pop(dialogContext, true),
                    child: Text(restore
                        ? text('恢复历史', 'Restore history')
                        : text('确认清除', 'Confirm clear')))
              ],
            )));
    if (allowed != true ||
        !_reviewCurrent(page, epoch) ||
        !widget.operations.canCreate ||
        restore && page.facts.restoreValidUntilUnixMs.toInt() <= _now) {
      return;
    }
    final command = restore
        ? pb.ExecuteRequest(
            restoreRuntimeEnhancementTargetCache:
                pb.RestoreRuntimeEnhancementTargetCacheRequest(
                    profileId: widget.profileId,
                    expectedCacheRevision: page.facts.cacheRevision,
                    snapshotId: page.facts.savedSnapshotId))
        : pb.ExecuteRequest(
            clearRuntimeEnhancementTargetCache:
                pb.ClearRuntimeEnhancementTargetCacheRequest(
                    profileId: widget.profileId,
                    expectedCacheRevision: page.facts.cacheRevision,
                    target:
                        target == null ? null : enhancementCacheTarget(target),
                    all: target == null
                        ? pb.ClearAllEnhancementTargetCache()
                        : null));
    setState(() {
      _sending = true;
      _error = null;
    });
    try {
      final result = await widget.operations.changeEnhancementCache(command,
          profileDisplayName: widget.profileName,
          canSendReviewed: () =>
              _reviewCurrent(page, epoch) &&
              (!restore || page.facts.restoreValidUntilUnixMs.toInt() > _now));
      if (!_reviewCurrent(page, epoch)) return;
      widget.onChanged
          ?.call(controlV1StateVersionView(result.mutation.stateVersion));
    } catch (_) {
      if (mounted && epoch == _epoch) {
        setState(() {
          _error = 'mutation';
        });
      }
    } finally {
      if (mounted && epoch == _epoch) {
        setState(() {
          _sending = false;
        });
      }
    }
    // A committed operation is not optimistic success: obtain new history from
    // Core independently. The pending receipt still requires explicit handling.
    if (mounted &&
        epoch == _epoch &&
        widget.operations.enhancementCacheCommit != null &&
        widget.isCurrent()) {
      await _read();
    }
  }

  @override
  Widget build(BuildContext context) {
    final page = _page;
    final singleExact = widget.target != null && _entries.length == 1;
    final theme = Theme.of(context).textTheme;
    final meta = theme.bodySmall?.copyWith(color: NetPilotTheme.graphMuted);
    Widget stamp(String label, int value) => Wrap(
            alignment: WrapAlignment.spaceBetween,
            spacing: 6,
            runSpacing: 3,
            children: [
              Text(label, style: meta),
              Text(_time(value), style: theme.labelMedium)
            ]);
    Widget record(pb.RuntimeEnhancementTargetCacheEntry entry) => Padding(
        key: ValueKey('cache-record:${entry.id}'),
        padding: const EdgeInsets.only(bottom: 8),
        child: ExperienceSection(
            padding: const EdgeInsets.all(12),
            child: Column(
                spacing: 4,
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Padding(
                      padding: const EdgeInsets.fromLTRB(3, 3, 3, 8),
                      child: Row(children: [
                        const Icon(Icons.language_rounded,
                            size: 19, color: NetPilotTheme.navigation),
                        const SizedBox(width: 8),
                        Expanded(
                            child: Text(
                                _endpointLabel(
                                    enhancementCacheTargetView(entry.target)),
                                style: theme.titleSmall)),
                      ])),
                  if (_audit) ...[
                    stamp(text('观察时间', 'Observed'),
                        entry.observedAtUnixMs.toInt()),
                    stamp(text('记录保留至', 'History retained until'),
                        entry.validUntilUnixMs.toInt()),
                    if (entry.validUntilUnixMs.toInt() <= _now)
                      ExperienceStatusPill(
                          tone: ExperienceTone.caution,
                          label: text('已过保留期', 'Retention ended')),
                    for (final path in entry.paths)
                      Text(
                          '${path.path.type == 'direct' ? text('直连路径', 'Direct path') : text('已审阅代理路径', 'Reviewed proxy path')} · ${targetLevel(context, path.level)} · ${path.retainedEventCount} ${text('条观察', path.retainedEventCount == 1 ? 'observation' : 'observations')}',
                          style: meta),
                  ],
                  ScopedTargetResultPanel(
                      key: ValueKey('cache-decision:${entry.id}'),
                      summarizeConfirmedOutcome: !_audit,
                      record: ScopedTargetTransferRecordView(entry),
                      showReadTimestamp: false,
                      capturedSnapshot: true,
                      readUnixMs: page!.readUnixMs,
                      nowUnixMs: _now),
                  // An exact-target change applies to every source and grant.
                  // Offer it once, never as if it only affected one record.
                  if (widget.target == null || singleExact) ...[
                    const Divider(height: 8, color: NetPilotTheme.hairline),
                    Wrap(
                        crossAxisAlignment: WrapCrossAlignment.center,
                        spacing: 8,
                        children: [
                          KeyedSubtree(
                              key: singleExact
                                  ? ValueKey(
                                      'cache-transfer-control:${entry.id}')
                                  : null,
                              child: _transferAction(
                                  enhancementCacheTargetView(entry.target),
                                  singleExact
                                      ? const Key(
                                          'cache-transfer-control-exact')
                                      : ValueKey(
                                          'cache-transfer-control:${entry.id}'))),
                          KeyedSubtree(
                              key: singleExact
                                  ? ValueKey('cache-clear:${entry.id}')
                                  : null,
                              child: TextButton(
                                  key: singleExact
                                      ? const Key('cache-clear-exact')
                                      : ValueKey('cache-clear:${entry.id}'),
                                  onPressed: _canWrite
                                      ? () => _change(
                                          target: enhancementCacheTargetView(
                                              entry.target))
                                      : null,
                                  child: Text(text('清除这个目标的增强学习',
                                      'Clear enhancement learning for this target')))),
                        ]),
                  ],
                ])));
    Widget body = ExperiencePageContent(
        child: ListView(padding: activityReviewPadding(context), children: [
      TargetOperationPendingCard(
          coordinator: widget.operations,
          connectionControlsBuilder: widget.connectionControlsBuilder),
      ActivityReviewColumns(overview: [
        ExperienceSection(
          radius: 22,
          padding: const EdgeInsets.all(18),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(children: [
                const ExperienceIconTile(Icons.history_rounded,
                    size: 38, tone: ExperienceTone.action),
                const SizedBox(width: 10),
                Expanded(
                    child: Text(
                        widget.target == null
                            ? (widget.profileName.isEmpty
                                ? widget.profileId
                                : widget.profileName)
                            : targetEndpoint(widget.target!),
                        style: Theme.of(context).textTheme.titleLarge)),
              ]),
              const SizedBox(height: 10),
              Text(
                  text('按目标查看选线记录。访问结果请在原应用确认。',
                      'Past routing decisions are not proof of app success.'),
                  style: meta),
              if (page != null) ...[
                const SizedBox(height: 10),
                Wrap(
                    alignment: WrapAlignment.spaceBetween,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    spacing: 12,
                    runSpacing: 4,
                    children: [
                      Text(
                          text(
                              '已读 ${_entries.length} / ${page.facts.totalEntries} 条',
                              '${_entries.length} of ${page.facts.totalEntries} records'),
                          style: theme.labelLarge),
                      TextButton.icon(
                        key: const Key('cache-history-mode'),
                        onPressed: () => setState(() => _audit = !_audit),
                        icon: Icon(
                            _audit
                                ? Icons.unfold_less_rounded
                                : Icons.unfold_more_rounded,
                            size: 17),
                        label: Text(_audit
                            ? text('收起明细', 'Hide details')
                            : text('展开明细', 'Show details')),
                      ),
                    ]),
                if (_audit) ...[
                  const Divider(height: 16),
                  stamp(text('快照采集时间', 'Snapshot captured'), page.readUnixMs),
                  const SizedBox(height: 6),
                  stamp(text('本页最近接收', 'Page last received'),
                      page.receivedUnixMs),
                  const SizedBox(height: 8),
                  Text(
                      text('翻页沿用采集时的记录。修改前会重新核对授权。',
                          'Pages share one snapshot. Permissions are checked again before changes.'),
                      style: meta),
                ],
              ],
            ],
          ),
        ),
      ], details: [
        if (!_current)
          ExperienceMessage(
              icon: Icons.info_outline,
              title:
                  text('原配置记录已保留', 'Original configuration history retained'),
              body: text('当前配置已变化。此页不能提交新操作，请返回并重新选择配置。',
                  'Configuration changed. Return and select the configuration again before a new action.')),
        if (_error != null)
          ExperienceMessage(
              key: const Key('cache-read-error'),
              icon: Icons.info_outline,
              title: text('暂未取得完整结果', 'Complete result not available'),
              body: _error == 'transfer'
                  ? text('尚未取得这个目标的完整控制结果。缺失状态不代表未暂停；已发送操作只查询原回执，不自动重发。',
                      'A complete control result for this target is unavailable. Missing state does not mean unpaused. Sent operations only query their original receipt and are never automatically resubmitted.')
                  : _error == 'mutation'
                      ? text('操作记录已保留。只查询原回执，不会重新提交；不要把超时当作未清除。',
                          'The operation record is retained. Only its original receipt may be queried; a timeout does not mean clearing failed.')
                      : text('已读取的历史仍保留，不能据此提交修改。请重新读取第一页；记录或有效期变化不会自动更新清除请求。',
                          'Previously read history is retained, but writes are paused. Reload the first page; changed records or expiry do not automatically update a clearing request.')),
        if (_reading) const LinearProgressIndicator(),
        if (page != null && _entries.isEmpty && !_reading && _error == null)
          ActivityEmptyState(
              key: const Key('cache-empty'),
              icon: Icons.history_outlined,
              title: text('还没有选线记录', 'No route history yet'),
              body: text('确认选线范围后，回到原应用发起新连接。这里会显示已记录的选线依据。',
                  'Check your routing permissions, then open a new connection in the app.')),
        if (_entries.isNotEmpty) record(_entries.first),
      ]),
      const SizedBox(height: 12),
      for (final entry in _entries.skip(1)) record(entry),
      if (page != null && !page.complete)
        TextButton(
            key: const Key('cache-more'),
            onPressed: _reading || _sending || !_current || _error != null
                ? null
                : () => _read(more: true),
            child: Text(text('读取更多历史', 'Read more history'))),
      if (widget.target case final target? when !singleExact) ...[
        _transferAction(target, const Key('cache-transfer-control-exact')),
        OutlinedButton(
            key: const Key('cache-clear-exact'),
            onPressed: _canWrite ? () => _change(target: target) : null,
            child: Text(text(
                '清除这个目标的增强学习', 'Clear enhancement learning for this target'))),
      ],
      if (widget.target == null &&
          !(page != null &&
              page.complete &&
              page.facts.totalEntries == 0 &&
              _error == null &&
              !_reading))
        TextButton(
            key: const Key('cache-clear-all'),
            style: TextButton.styleFrom(
                foregroundColor: Theme.of(context).colorScheme.error),
            onPressed: _canWrite ? () => _change() : null,
            child: Text(text('清除这个配置的全部增强学习',
                'Clear all enhancement learning in this configuration'))),
      if (page != null && page.facts.savedSnapshotId.isNotEmpty) ...[
        const Divider(),
        Text(text('已保存原学习快照；其范围独立于此页目标。',
            'An original learning snapshot is saved; its scope is independent of this page’s target.')),
        Text(
            '${page.facts.savedTargets.length} ${text('个目标，原有效期截至', 'targets; original validity ends')}: ${_time(page.facts.restoreValidUntilUnixMs.toInt())}'),
        OutlinedButton(
            key: const Key('cache-restore'),
            onPressed: _canWrite &&
                    page.facts.savedTargets.isNotEmpty &&
                    page.facts.restoreValidUntilUnixMs.toInt() > _now
                ? () => _change(restore: true)
                : null,
            child: Text(text(
                '审阅并恢复原快照历史', 'Review and restore original snapshot history'))),
      ],
    ]));
    final controls = widget.connectionControlsBuilder;
    if (controls != null) {
      body = ConnectionPageBody(
          controlsBuilder: controls,
          localOperationInProgress: _sending,
          child: body);
    }
    return Scaffold(
        appBar: activityReviewBar(
            context, text('增强学习记录', 'Enhancement learning'),
            actions: [
              IconButton(
                  key: const Key('cache-refresh'),
                  tooltip: text('重新读取历史', 'Reload history'),
                  onPressed: _reading || _sending || !widget.isCurrent()
                      ? null
                      : _read,
                  icon: const Icon(Icons.refresh))
            ]),
        body: SafeArea(child: body));
  }
}
