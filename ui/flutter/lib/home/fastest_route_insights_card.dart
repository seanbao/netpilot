import 'dart:async';

import 'package:flutter/material.dart';

import '../activity/target_evidence_presentation.dart';
import '../app_strings.dart';
import '../bridge/target_evidence_models.dart';
import '../design/experience_components.dart';
import '../design/netpilot_haptics.dart';
import '../diagnostics/value_formatters.dart';
import 'fastest_route_observations.dart';
import 'target_memory_clear.dart';
import 'home_network_inspector.dart';
import 'home_session_routing_wins.dart';

export 'fastest_route_observations.dart';
export 'target_memory_clear.dart';

class FastestRouteInsightsCard extends StatefulWidget {
  const FastestRouteInsightsCard({
    super.key,
    required this.observations,
    this.reroutes,
    this.trials = 0,
    this.peakDownloadBps,
    this.linkOnly = false,
    this.onInspectTarget,
    this.onClearTargetMemory,
    this.onInspectionChanged,
  });

  final List<FastestRouteObservation> observations;
  final int? reroutes, peakDownloadBps;
  final int trials;
  final bool linkOnly;
  final ValueChanged<TargetIdentityView>? onInspectTarget;
  final ClearTargetMemory? onClearTargetMemory;
  final ValueChanged<bool>? onInspectionChanged;

  static FastestRouteInsightsCard? forSession(
    HomeSessionRoutingWins wins, {
    required String? producer,
    bool compactHome = false,
    bool hasRetainedReroutes = false,
    bool linkOnly = false,
    ValueChanged<TargetIdentityView>? onInspectTarget,
    ClearTargetMemory? onClearTargetMemory,
    ValueChanged<bool>? onInspectionChanged,
  }) {
    if (!wins.matchesProducer(producer) || wins.recent.isEmpty) return null;
    // The compact status strip already exposes a lone unmeasured fallback.
    if (compactHome &&
        hasRetainedReroutes &&
        (producer == null ||
            wins.reroutes == 1 &&
                wins.recent.first.kind ==
                    FastestRouteObservationKind.fallback &&
                wins.peakDownloadBps == 0)) {
      return null;
    }
    return FastestRouteInsightsCard(
      key: ValueKey((wins, producer)),
      observations: wins.recent,
      reroutes: wins.reroutes,
      trials: wins.trials,
      peakDownloadBps: wins.peakDownloadBps,
      linkOnly: linkOnly,
      onInspectTarget: onInspectTarget,
      onClearTargetMemory: onClearTargetMemory,
      onInspectionChanged: onInspectionChanged,
    );
  }

  @override
  State<FastestRouteInsightsCard> createState() =>
      _FastestRouteInsightsCardState();
}

class _FastestRouteInsightsCardState extends State<FastestRouteInsightsCard> {
  final _revision = ValueNotifier(0);
  bool _sheetOpen = false;
  TargetIdentityView? _pending;
  final _cleared = <TargetIdentityView, (int, TargetMemoryClearOutcome)>{};
  List<FastestRouteObservation> get _visible => widget.observations
      .where((win) =>
          win.kind != FastestRouteObservationKind.tlsHello ||
          (win.tlsElapsedUs ?? 0) > 0)
      .take(fastestRouteObservationLimit)
      .toList(growable: false);

  @override
  void didUpdateWidget(FastestRouteInsightsCard oldWidget) {
    super.didUpdateWidget(oldWidget);
    _cleared.removeWhere((target, at) =>
        !widget.observations.any((w) => w.target == target) ||
        widget.observations.any((w) => w.target == target && w.at > at.$1));
    if (_sheetOpen) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted && _sheetOpen) _revision.value++;
      });
    }
  }

  @override
  void dispose() {
    // The modal can outlive its originating session or grant.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _revision.value++;
      _revision.dispose();
    });
    super.dispose();
  }

  Future<void> _reset(BuildContext anchor, TargetIdentityView target) async {
    if (_pending != null || _cleared.containsKey(target)) return;
    final messenger = ScaffoldMessenger.maybeOf(anchor);
    final zh = anchor.t.isZh;
    final inspection = _sheetOpen ? null : widget.onInspectionChanged;
    setState(() => _pending = target);
    _revision.value++;
    inspection?.call(true);
    try {
      final confirmed = await showDialog<bool>(
        context: anchor,
        builder: (context) => AlertDialog(
          scrollable: true,
          title:
              Text(zh ? '清除该目标记忆？' : 'Clear this destination’s route memory?'),
          content: Text(targetEndpoint(target)),
          actions: [
            TextButton(
                onPressed: () => Navigator.pop(context, false),
                child: Text(zh ? '取消' : 'Cancel')),
            FilledButton(
                key: const Key('routing-win-confirm-reset'),
                onPressed: () => Navigator.pop(context, true),
                child: Text(zh ? '清除记忆' : 'Clear memory')),
          ],
        ),
      );
      if (confirmed != true || !mounted) return;
      final clear = widget.onClearTargetMemory;
      final latest = _visible.where((w) => w.target == target).firstOrNull;
      if (clear == null || latest == null) return;
      unawaited(const NetPilotHaptics().selection());
      var outcome = TargetMemoryClearOutcome.failed;
      try {
        outcome = await clear(target);
      } catch (_) {
        // A failed or unconfirmed receipt leaves the action available to retry.
      }
      if (mounted && outcome.confirmed) _cleared[target] = (latest.at, outcome);
      if (messenger?.mounted != true) return;
      final message = outcome.message(zh);
      messenger!
        ..hideCurrentSnackBar()
        ..showSnackBar(SnackBar(content: Text(message)));
    } finally {
      if (mounted) {
        setState(() => _pending = null);
        _revision.value++;
      }
      inspection?.call(false);
    }
  }

  String _reason(FastestRouteObservationKind kind, bool zh) => switch (kind) {
        FastestRouteObservationKind.tlsHello =>
          zh ? '冷启动竞速' : 'Cold-start race',
        FastestRouteObservationKind.learned => zh ? '速度学习' : 'Speed learning',
        FastestRouteObservationKind.fallback =>
          zh ? '首包回退' : 'First-packet fallback',
        FastestRouteObservationKind.authorized =>
          zh ? '授权换线' : 'Granted reroute',
      };

  String _routeName(String? name, bool zh) {
    if (name == null || name.isEmpty) return zh ? '未记录' : 'Unrecorded';
    return name.toUpperCase() == 'DIRECT' ? (zh ? '直连' : 'Direct') : name;
  }

  Widget _row(BuildContext context, FastestRouteObservation win,
      {bool expanded = false}) {
    final zh = context.t.isZh;
    String text(String chinese, String english) => zh ? chinese : english;
    final style = Theme.of(context).textTheme;
    final inspect = widget.onInspectTarget;
    final clear = widget.onClearTargetMemory;
    final actionStyle = TextButton.styleFrom(
        minimumSize: const Size(48, 48), visualDensity: VisualDensity.standard);
    final chosen = win.exit ?? (win.direct == true ? 'DIRECT' : null);
    return Padding(
      padding: const EdgeInsets.only(top: 6),
      child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 2,
          children: [
            Text(targetEndpoint(win.target), style: style.labelLarge),
            if (expanded || win.original?.isNotEmpty == true)
              Wrap(
                  spacing: 8,
                  runSpacing: 4,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    ExperienceStatusPill(
                        label: _reason(win.kind, zh),
                        tone: ExperienceTone.action),
                    Text(
                        '${_routeName(win.original, zh)} → ${_routeName(chosen, zh)}',
                        style: style.labelLarge),
                  ]),
            Text(_summary(win, text), style: style.bodySmall),
            Wrap(spacing: 4, children: [
              if (inspect != null)
                TextButton.icon(
                  style: actionStyle,
                  onPressed: expanded
                      ? () => Navigator.pop(context, win.target)
                      : () => inspect(win.target),
                  icon: const Icon(Icons.arrow_forward_rounded, size: 16),
                  label: Text(text('查看目标详情', 'Inspect destination')),
                ),
              if (clear != null &&
                  win.target.value.isNotEmpty &&
                  win.target.port > 0)
                if (!_cleared.containsKey(win.target))
                  TextButton.icon(
                    style: actionStyle,
                    onPressed: _pending == null
                        ? () => _reset(context, win.target)
                        : null,
                    icon: const Icon(Icons.restart_alt_rounded, size: 18),
                    label: Text(expanded
                        ? text('清除该目标记忆', 'Clear target memory')
                        : text('重置测速', 'Reset memory')),
                  )
                else if (expanded)
                  Text(_cleared[win.target]!.$2.message(zh)),
            ]),
          ]),
    );
  }

  Future<void> _showAll() async {
    if (_sheetOpen) return;
    final inspection = widget.onInspectionChanged;
    _sheetOpen = true;
    inspection?.call(true);
    try {
      final target = await showHomeNetworkInspectionSheet<TargetIdentityView>(
        context,
        waitForDismissal: true,
        constraints: const BoxConstraints(maxWidth: 760),
        builder: (context) => ListenableBuilder(
            listenable: _revision,
            builder: (context, _) {
              final zh = context.t.isZh;
              final rows =
                  mounted ? _visible : const <FastestRouteObservation>[];
              final count = mounted ? widget.reroutes : null;
              var peak = mounted ? widget.peakDownloadBps ?? 0 : 0;
              for (final row in rows) {
                final measured = (row.peakDownloadBytesPerSec ??
                        row.downloadBytesPerSec ??
                        0) *
                    8;
                if (measured > peak) peak = measured;
              }
              return SafeArea(
                  top: false,
                  child: SizedBox(
                    height: MediaQuery.sizeOf(context).height * .72,
                    child: ListView(
                        padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
                        children: [
                          HomeNetworkInspectionHeader(
                            icon: Icons.insights_rounded,
                            title: zh ? '本次优选战绩' : 'Routing wins this session',
                            closeLabel: zh ? '关闭优选战绩' : 'Close routing wins',
                          ),
                          if (count != null)
                            Text(zh
                                ? '本次已观测换线 $count 次'
                                : 'Verified reroutes this session: $count'),
                          if (mounted && widget.trials > 0)
                            Text(zh
                                ? '获准试用 ${widget.trials} 条'
                                : 'Approved trials: ${widget.trials}'),
                          if (peak > 0)
                            Text(zh
                                ? '最高实测下载速率 ${formatThroughputBps(peak)}'
                                : 'Peak measured download: ${formatThroughputBps(peak)}'),
                          if (rows.isEmpty)
                            Text(zh ? '暂无已验证记录' : 'No verified observations'),
                          for (final row in rows) ...[
                            const Divider(),
                            _row(context, row, expanded: true),
                          ],
                        ]),
                  ));
            }),
      );
      if (mounted && target != null) widget.onInspectTarget?.call(target);
    } finally {
      _sheetOpen = false;
      inspection?.call(false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final visible = _visible;
    if (visible.isEmpty) return const SizedBox.shrink();
    final zh = context.t.isZh;
    final count = visible.length;
    final link = TextButton(
      key: const Key('routing-wins-view-all'),
      onPressed: _showAll,
      child:
          Text(zh ? '查看全部 $count 条优选战绩 ›' : 'View all $count routing wins ›'),
    );
    if (widget.linkOnly) return link;
    return ExperienceSection(
      tone: ExperienceTone.action,
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 6),
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Semantics(
            header: true,
            child: Text(zh ? '极速选路洞察' : 'Fastest-route insights',
                style: Theme.of(context).textTheme.titleSmall)),
        for (final (index, win) in visible.take(2).indexed) ...[
          if (index > 0) const Divider(height: 10),
          _row(context, win),
        ],
        if (count > 2 || (widget.reroutes ?? 0) > 0) link,
      ]),
    );
  }

  String _summary(
      FastestRouteObservation win, String Function(String, String) text) {
    final exit = win.exit;
    final route = switch ((win.direct, exit, win.backupWon)) {
      (true, _, _) => text('直连', 'Direct'),
      (false, final exit?, _) when exit.isNotEmpty =>
        text('$exit (代理)', '$exit (Proxy)'),
      (false, _, true) => text('备用代理', 'The backup proxy'),
      (false, _, false) => text('首选代理', 'The primary proxy'),
      (false, _, null) => text('代理线路', 'a proxy route'),
      (null, final exit?, _) when exit.isNotEmpty => exit,
      (null, _, true) => text('备用线路', 'The backup route'),
      (null, _, false) => text('首选线路', 'The primary route'),
      _ => text('未记录出口', 'an unrecorded exit'),
    };
    final tlsElapsedUs = win.tlsElapsedUs;
    if (win.kind == FastestRouteObservationKind.tlsHello &&
        tlsElapsedUs != null) {
      final elapsed = (tlsElapsedUs / 1000).toStringAsFixed(2);
      return text('TLS ClientHello 竞速由 $route 胜出，$elapsed ms 收到 ServerHello。',
          '$route won the TLS ClientHello race. ServerHello arrived in $elapsed ms.');
    }
    if (win.kind == FastestRouteObservationKind.authorized) {
      return text('此连接按授权改走 $route。',
          'This connection used the approved route $route.');
    }
    final bytes = win.downloadBytesPerSec;
    final reason = win.kind == FastestRouteObservationKind.fallback
        ? text('首包回退后选用 $route。', 'First-packet fallback used $route.')
        : text('根据下载记录选用 $route。', 'Download measurements favored $route.');
    if (bytes == null) return reason;
    final rate = formatThroughputBps(bytes * 8);
    return '$reason ${text('实测速率 $rate。', 'Measured $rate.')}';
  }
}
