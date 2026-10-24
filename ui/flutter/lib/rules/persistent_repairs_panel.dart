import 'dart:async';
import 'package:flutter/material.dart';
import '../activity/target_evidence_presentation.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/persistent_repair_models.dart';
import '../bridge/scoped_persistent_repair_validation.dart';
import '../bridge/control_v1_adapters.dart';
import '../bridge/models.dart';
import '../bridge/control_v1_persistent_repair_contract.dart';
import '../activity/target_operation_coordinator.dart';
import '../activity/target_operation_pending_card.dart';
import '../design/connection_controls.dart';

/// Reads desired settings, native installation and admitted uses independently.
class PersistentRepairsPanel extends StatefulWidget {
  const PersistentRepairsPanel(
      {super.key,
      required this.client,
      required this.profileId,
      this.recordId,
      this.minimumVersion,
      this.minimumResult,
      this.operations,
      this.showPendingOperation = true,
      this.hideWhenEmpty = false,
      this.connectionControlsBuilder,
      this.profileDisplayName = '',
      this.nowMs});
  final PersistentRepairClientPort client;
  final String profileId;
  final String? recordId;
  final CoreStateVersionView? minimumVersion;
  final pb.RuntimePersistentRepairMutationResult? minimumResult;
  final TargetOperationCoordinator? operations;
  final bool showPendingOperation;
  final bool hideWhenEmpty;
  final ConnectionControlsBuilder? connectionControlsBuilder;
  final String profileDisplayName;
  final int Function()? nowMs;
  @override
  State<PersistentRepairsPanel> createState() => _PersistentRepairsPanelState();
}

class _PersistentRepairsPanelState extends State<PersistentRepairsPanel>
    with WidgetsBindingObserver {
  PersistentRepairsView? _view;
  bool _loading = false, _failed = false, _foreground = true;
  bool _routeVisible = false;
  int _generation = 0;
  Stopwatch? _fresh;
  Duration _freshBudget = Duration.zero;
  Timer? _timer;
  CoreStateVersionView? _committedVersion;
  pb.RuntimePersistentRepairMutationResult? _committedResult;
  String text(String zh, String en) => targetText(context, zh, en);
  bool get _current =>
      _foreground &&
      _routeVisible &&
      _fresh != null &&
      _fresh!.elapsed < _freshBudget;
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    final lifecycle = WidgetsBinding.instance.lifecycleState;
    _foreground = lifecycle == null || lifecycle == AppLifecycleState.resumed;
    widget.operations?.addListener(_changed);
  }

  void _changed() {
    if (mounted) setState(() {});
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _routeVisible = ModalRoute.isCurrentOf(context) != false &&
        TickerMode.valuesOf(context).enabled;
    _syncPolling();
  }

  void _syncPolling() {
    if (!_foreground || !_routeVisible) {
      if (_timer == null) return;
      _timer?.cancel();
      _timer = null;
      _fresh = null;
      _generation++;
      _loading = false;
      return;
    }
    if (_timer != null) return;
    _timer = Timer.periodic(const Duration(seconds: 5), (_) {
      if (!_loading) {
        _load();
      } else if (_fresh != null && !_current) {
        setState(() => _fresh = null);
      }
    });
    _load();
  }

  @override
  void didUpdateWidget(PersistentRepairsPanel old) {
    super.didUpdateWidget(old);
    if (old.operations != widget.operations) {
      old.operations?.removeListener(_changed);
      widget.operations?.addListener(_changed);
    }
    if (old.profileId != widget.profileId ||
        old.client != widget.client ||
        old.minimumVersion != widget.minimumVersion ||
        old.minimumResult != widget.minimumResult) {
      _generation++;
      _view = null;
      _fresh = null;
      _committedVersion = null;
      _committedResult = null;
      _loading = false;
      _load();
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    final foreground = state == AppLifecycleState.resumed;
    if (_foreground == foreground) return;
    setState(() => _foreground = foreground);
    _syncPolling();
  }

  @override
  void dispose() {
    _generation++;
    _timer?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    widget.operations?.removeListener(_changed);
    super.dispose();
  }

  Future<void> _load() async {
    if (_loading || !_foreground || !_routeVisible) return;
    final generation = ++_generation;
    setState(() {
      _loading = true;
      _failed = false;
    });
    try {
      final incoming = await widget.client.readProfile(widget.profileId);
      if (!mounted || generation != _generation) return;
      final minimum = _committedVersion ?? widget.minimumVersion;
      if (minimum != null && !incoming.sourceStateVersion.covers(minimum)) {
        throw const FormatException('persistent repair read precedes commit');
      }
      final result = _committedResult ?? widget.minimumResult;
      if (result != null) {
        final records = incoming.facts.records
            .where((r) => r.recordId == result.recordId)
            .toList();
        if (result.profileId != incoming.facts.profileId ||
            !persistentRepairRevisionCovers(
                incoming.facts.collectionEpoch, result.collectionEpoch) ||
            records.length != 1 ||
            records.single.recordSha256 != result.recordSha256 ||
            !persistentRepairRevisionCovers(
                records.single.recordRevision, result.recordRevision) ||
            records.single.recordRevision == result.recordRevision &&
                records.single.state != result.state ||
            result.state == persistentRevoked &&
                records.single.state != persistentRevoked) {
          throw const FormatException(
              'persistent repair result is not represented by this read');
        }
      }
      setState(() {
        _view = incoming;
        final age =
            (widget.nowMs?.call() ?? DateTime.now().millisecondsSinceEpoch) -
                incoming.facts.observedAtUnixMs.toInt();
        _freshBudget = Duration(milliseconds: 5000 - age);
        _fresh = _foreground && age >= 0 && age < 5000
            ? (Stopwatch()..start())
            : null;
      });
    } catch (_) {
      if (mounted && generation == _generation) {
        setState(() {
          _failed = true;
          _fresh = null;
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

  Future<void> _revoke(pb.RuntimePersistentRepairRecord record,
      {bool? enabled}) async {
    final zhAction = enabled == null
        ? '撤销'
        : enabled
            ? '启用'
            : '停用';
    final enAction = enabled == null
        ? 'Remove'
        : enabled
            ? 'Enable'
            : 'Disable';
    final operations = widget.operations,
        controls = widget.connectionControlsBuilder;
    if (operations == null ||
        controls == null ||
        !operations.canCreate ||
        !_current ||
        record.state == persistentRevoked) {
      return;
    }
    // Freeze exactly what was displayed. A newer collection, profile change or
    // background transition cannot silently change the command in this dialog.
    final view = _view!, profileId = widget.profileId;
    final clock = Stopwatch()..start();
    bool current() =>
        mounted &&
        _foreground &&
        widget.profileId == profileId &&
        identical(_view, view) &&
        clock.elapsed < const Duration(seconds: 30);
    final accepted = await showDialog<bool>(
        context: context,
        builder: (dialogContext) => connectionAwareDialog(dialogContext,
            controlsBuilder: controls,
            child: AlertDialog(
                scrollable: true,
                title: Text(text(
                    '$zhAction这条长期修复？', '$enAction this persistent repair?')),
                content: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text([
                        ...persistentRecordScope(record).domains,
                        ...persistentRecordScope(record).domainSuffixes.map(
                            (v) =>
                                text('$v（含子域名）', '$v (including subdomains)'))
                      ].join('、')),
                      const SizedBox(height: 8),
                      Text([
                        ...persistentRecordScope(record).addressPrefixes,
                        ...persistentRecordScope(record).addressProviders
                      ].join('、')),
                      const SizedBox(height: 12),
                      if (enabled == true)
                        Text(text(
                            '保留原范围和优先级，并重新检查当前执行条件。订阅或依赖已变化时需要重新审阅；仅影响后续新连接。',
                            'Retains the original scope and priority, then checks current execution conditions. Changed subscriptions or dependencies require review. Only new connections are affected.'))
                      else
                        Text(text('后续新连接将重新按原规则和其他有效设置选路。已有连接保持不变。',
                            'New connections will use the original rules and other active settings. Existing connections are retained.')),
                    ]),
                actions: [
                  TextButton(
                      onPressed: () => Navigator.pop(dialogContext, false),
                      child: Text(text('保留', 'Keep'))),
                  FilledButton(
                      key: Key(enabled == null
                          ? 'persistent-confirm-revoke'
                          : 'persistent-confirm-toggle'),
                      onPressed: () => Navigator.pop(dialogContext, true),
                      child: Text(text('确认$zhAction', 'Confirm $enAction'))),
                ])));
    if (accepted != true) return;
    if (!current() || !operations.canCreate) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(
            content: Text(text('内容已更新，请刷新后重新审阅。',
                'The contents changed. Refresh and review again.'))));
      }
      return;
    }
    try {
      final result = await operations.changePersistentRepair(
          pb.ExecuteRequest(
              setRuntimePersistentRepairEnabled: enabled == null
                  ? null
                  : pb.SetRuntimePersistentRepairEnabledRequest(
                      profileId: profileId,
                      recordId: record.recordId,
                      expectedRecordRevision: record.recordRevision,
                      expectedRecordSha256: record.recordSha256,
                      expectedCollectionRevision: view.facts.collectionRevision,
                      expectedConfigurationRevision:
                          view.facts.configurationRevision,
                      enabled: enabled),
              revokeRuntimePersistentRepair: enabled != null
                  ? null
                  : pb.RevokeRuntimePersistentRepairRequest(
                      profileId: profileId,
                      recordId: record.recordId,
                      expectedRecordRevision: record.recordRevision,
                      expectedRecordSha256: record.recordSha256,
                      expectedCollectionRevision:
                          view.facts.collectionRevision)),
          reviewed: record.hasScoped() ? null : record.reviewed,
          scoped: record.hasScoped() ? record.scoped.reviewed : null,
          profileDisplayName: widget.profileDisplayName,
          canSendReviewed: current);
      if (!mounted || widget.profileId != profileId) return;
      _committedVersion =
          controlV1StateVersionView(result.mutation.stateVersion);
      _committedResult = result.result;
    } catch (_) {
      // The durable operation remains visible, including an uncertain outcome.
    } finally {
      if (mounted && widget.profileId == profileId) {
        setState(() => _fresh = null);
        if (!_loading) await _load();
      }
    }
  }

  String _status(pb.RuntimePersistentRepairRecord r) {
    if (!_current) return text('状态待刷新', 'Status needs refresh');
    if (r.state ==
        pb.RuntimePersistentRepairState
            .RUNTIME_PERSISTENT_REPAIR_STATE_NEEDS_REVIEW) {
      return text('原规则已变化 · 需重新检查', 'Original rules changed · Review needed');
    }
    if (r.state == persistentRevoked) {
      return r.executionStatus.state == 'confirmed_inactive'
          ? text('已撤销', 'Removed')
          : text('已撤销 · 等待运行确认', 'Removed · Awaiting runtime confirmation');
    }
    if (r.state ==
        pb.RuntimePersistentRepairState
            .RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED) {
      return r.executionStatus.state == 'confirmed_inactive'
          ? text('已停用', 'Disabled')
          : text('停用已保存 · 等待运行确认',
              'Disable request saved · Awaiting runtime confirmation');
    }
    return switch (r.executionStatus.state) {
      'confirmed_active' => text('正在生效', 'Active'),
      'pending_install' => text('已保存 · 等待生效', 'Saved · Awaiting activation'),
      _ => text('已保存 · 运行状态待确认', 'Saved · Runtime status unconfirmed'),
    };
  }

  Widget _record(pb.RuntimePersistentRepairRecord r) {
    final target = persistentRecordTarget(r), scope = persistentRecordScope(r);
    final path = persistentRecordPathLabel(r) == 'DIRECT'
        ? text('直连', 'Direct')
        : persistentRecordPathLabel(r);
    final used = r.recentUses;
    final domains = [
      ...scope.domains,
      ...scope.domainSuffixes
          .map((v) => text('$v（含子域名）', '$v (including subdomains)'))
    ].join('、');
    final addresses = [
      ...scope.addressPrefixes,
      ...scope.addressProviders.map((v) => text('地址集：$v', 'Address set: $v'))
    ].join('、');
    return ExpansionTile(
      shape: const RoundedRectangleBorder(),
      collapsedShape: const RoundedRectangleBorder(),
      key: ValueKey(r.recordId),
      leading: Icon(
          _current && r.executionStatus.state == 'confirmed_active'
              ? Icons.alt_route_rounded
              : Icons.route_outlined,
          size: 22),
      title: Text(domains, maxLines: 2, overflow: TextOverflow.ellipsis),
      subtitle: Text('$path · ${_status(r)}'),
      childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
      expandedCrossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(text('同时满足域名与以下地址范围时使用：',
            'Used when the domain and this address range both match:')),
        const SizedBox(height: 6),
        SelectableText(addresses),
        const SizedBox(height: 8),
        Text('${target.protocol.toUpperCase()} · ${target.port}'),
        const SizedBox(height: 8),
        Text(text('保留原规则，仅调整新连接的路径。',
            'Keeps the original rules; changes the path for new connections.')),
        const Divider(height: 24),
        Text(
            used.isEmpty && r.scopedRecentUses.isEmpty
                ? text('尚无连接使用记录', 'No recorded connections yet')
                : text('最近 ${used.length + r.scopedRecentUses.length} 次连接使用',
                    '${used.length + r.scopedRecentUses.length} recent connection uses'),
            style: Theme.of(context).textTheme.titleSmall),
        ...used.map((e) => Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Text('${e.host} · ${[
              'returned_connection',
              'returned_packet_connection'
            ].contains(e.dialOutcome) ? text('连接已建立', 'Connection established') : text('连接未建立', 'Connection not established')}'))),
        ...r.scopedRecentUses.map((e) => Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Text(
                '${e.target.value} · ${e.adapterChain.join(' → ')} · ${e.outcome} · ↑${e.uploadBytes.toStringUnsigned()} ↓${e.downloadBytes.toStringUnsigned()}'))),
        if (used.isNotEmpty || r.scopedRecentUses.isNotEmpty)
          Padding(
              padding: const EdgeInsets.only(top: 8),
              child: Text(
                  text('连接记录不能证明应用操作或下载已完成。',
                      'Connection records do not establish that an app action or download completed.'),
                  style: Theme.of(context).textTheme.bodySmall)),
        if (widget.operations?.persistentClient != null &&
            widget.connectionControlsBuilder != null &&
            (r.state == persistentEnabled ||
                r.state ==
                    pb.RuntimePersistentRepairState
                        .RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED))
          Align(
              alignment: Alignment.centerRight,
              child: OutlinedButton(
                  key: ValueKey('persistent-toggle-${r.recordId}'),
                  onPressed: _current && widget.operations!.canCreate
                      ? () => _revoke(r, enabled: r.state != persistentEnabled)
                      : null,
                  child: Text(r.state == persistentEnabled
                      ? text('停用修复', 'Disable repair')
                      : text('启用修复', 'Enable repair')))),
        if (widget.operations?.persistentClient != null &&
            widget.connectionControlsBuilder != null &&
            r.state != persistentRevoked)
          Align(
              alignment: Alignment.centerRight,
              child: TextButton(
                  key: ValueKey('persistent-revoke-${r.recordId}'),
                  onPressed: _current && widget.operations!.canCreate
                      ? () => _revoke(r)
                      : null,
                  child: Text(text('撤销修复', 'Remove repair')))),
      ],
    );
  }

  @override
  Widget build(BuildContext context) {
    final records = _view?.facts.records
        .where((r) => widget.recordId == null || r.recordId == widget.recordId)
        .toList();
    // Hide only an authoritative fresh empty collection. A detail lookup,
    // pending operation, failed read or stale state still needs explanation.
    if (widget.hideWhenEmpty &&
        widget.recordId == null &&
        !widget.showPendingOperation &&
        records?.isEmpty == true &&
        _current &&
        !_failed) {
      return const SizedBox.shrink();
    }
    return Card(
        child:
            Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      if (widget.operations != null && widget.showPendingOperation)
        TargetOperationPendingCard(
            coordinator: widget.operations!,
            connectionControlsBuilder: widget.connectionControlsBuilder),
      Padding(
          padding: const EdgeInsets.fromLTRB(16, 12, 8, 8),
          child: Row(children: [
            Expanded(
                child: Text(text('保存的访问修复', 'Saved access repairs'),
                    style: Theme.of(context).textTheme.titleMedium)),
            IconButton(
                onPressed: _loading ? null : _load,
                tooltip: text('刷新', 'Refresh'),
                icon: const Icon(Icons.refresh_rounded, size: 20))
          ])),
      if (_loading && _view == null)
        Padding(
            padding: const EdgeInsets.all(16),
            child: Text(text('正在读取…', 'Loading…')))
      else if (_failed)
        Padding(
            padding: const EdgeInsets.all(16),
            child: Text(text('暂时无法确认运行状态，请刷新重试。',
                'Runtime status is unavailable. Refresh to try again.')))
      else if (_view != null &&
          !_current &&
          (_loading || records?.isEmpty == true))
        Padding(
            padding: const EdgeInsets.all(16),
            child: Text(_loading
                ? text('正在更新运行状态…', 'Updating runtime status…')
                : text('运行状态待刷新。', 'Runtime status needs refreshing.'))),
      if (records != null &&
          records.isEmpty &&
          _current &&
          !_loading &&
          !_failed)
        Padding(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
            child: Text(text('还没有保存的修复。访问记录中的路径对照可以帮助确认问题。',
                'No saved repairs yet. Path comparisons in Activity can help identify access problems.'))),
      if (records != null) ...records.map(_record),
    ]));
  }
}
