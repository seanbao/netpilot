import 'dart:async';

import 'package:flutter/material.dart';

import '../activity/target_evidence_presentation.dart';
import '../app/netpilot_theme.dart';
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
    this.activityEntry = false,
    this.onInspectTarget,
    this.onClearTargetMemory,
    this.onInspectionChanged,
  }) : assert(!activityEntry || reroutes != null);

  final List<FastestRouteObservation> observations;
  final int? reroutes, peakDownloadBps;
  final int trials;
  final bool linkOnly, activityEntry;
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
        FastestRouteObservationKind.tlsHello => zh ? '握手竞速' : 'Cold-start race',
        FastestRouteObservationKind.learned => zh ? '传输优选' : 'Transfer history',
        FastestRouteObservationKind.fallback => zh ? '备用接管' : 'Backup path',
        FastestRouteObservationKind.authorized =>
          zh ? '按授权选线' : 'Approved route',
      };

  String _routeName(String? name, bool zh) {
    if (name == null || name.isEmpty) return zh ? '未记录' : 'Unrecorded';
    return name.toUpperCase() == 'DIRECT' ? (zh ? '直连' : 'Direct') : name;
  }

  Widget _row(BuildContext context, FastestRouteObservation win,
      {bool expanded = false}) {
    final zh = context.t.isZh;
    String text(String chinese, String english) => zh ? chinese : english;
    final theme = Theme.of(context);
    final style = theme.textTheme;
    final muted = theme.brightness == Brightness.dark
        ? theme.colorScheme.onSurfaceVariant
        : NetPilotTheme.graphMuted;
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
            if (expanded)
              Padding(
                padding: const EdgeInsets.only(bottom: 5),
                child: Wrap(
                    spacing: 10,
                    runSpacing: 4,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      Text(targetEndpoint(win.target), style: style.titleSmall),
                      if (win.at > 0 && win.at <= 8640000000000000)
                        Text(formatUnixTimestampMinute(win.at ~/ 1000),
                            style: style.bodySmall?.copyWith(color: muted)),
                    ]),
              )
            else
              Text(targetEndpoint(win.target), style: style.titleSmall),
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
            Text(_summary(win, text),
                style: style.bodySmall?.copyWith(color: muted)),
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
                        : text('清除选路记忆', 'Reset memory')),
                  )
                else if (expanded)
                  Text(_cleared[win.target]!.$2.message(zh)),
            ]),
          ]),
    );
  }

  Widget _history(BuildContext context, List<FastestRouteObservation> rows,
          bool live) =>
      LayoutBuilder(builder: (context, box) {
        final theme = Theme.of(context);
        final dark = theme.brightness == Brightness.dark;
        final columns = rows.length > 1 &&
            box.maxWidth >= 620 * MediaQuery.textScalerOf(context).scale(1);
        return Wrap(spacing: 12, runSpacing: 10, children: [
          for (final row in rows)
            Container(
              width: columns ? (box.maxWidth - 12) / 2 : box.maxWidth,
              padding: const EdgeInsets.fromLTRB(14, 6, 14, 4),
              decoration: BoxDecoration(
                color: dark
                    ? theme.colorScheme.surfaceContainerHigh
                    : live
                        ? const Color(0xfff8f7ff)
                        : const Color(0xfff6f9ff),
                border: Border.all(
                    color: dark
                        ? theme.colorScheme.outlineVariant
                        : live
                            ? const Color(0xffe7e2ff)
                            : NetPilotTheme.graphBorder),
                borderRadius: BorderRadius.circular(16),
              ),
              child: _row(context, row, expanded: true),
            ),
        ]);
      });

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
                  child: ConstrainedBox(
                    constraints: BoxConstraints(
                        maxHeight: MediaQuery.sizeOf(context).height * .78),
                    child: ListView(
                        shrinkWrap: true,
                        padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
                        children: [
                          HomeNetworkInspectionHeader(
                            icon: Icons.insights_rounded,
                            title: zh ? '选路记录' : 'Route history',
                            closeLabel: zh ? '关闭选路记录' : 'Close route history',
                          ),
                          if (count != null)
                            Wrap(
                              spacing: 12,
                              runSpacing: 4,
                              crossAxisAlignment: WrapCrossAlignment.center,
                              children: [
                                Text(
                                  zh
                                      ? '本次累计改选 $count 条连接'
                                      : count == 1
                                          ? '1 reroute this session'
                                          : '$count reroutes this session',
                                  style: Theme.of(context).textTheme.titleSmall,
                                ),
                                if (rows.isNotEmpty && count > rows.length)
                                  Text(
                                    zh
                                        ? '仅显示最近 ${rows.length} 条'
                                        : rows.length == 1
                                            ? 'Showing the latest decision'
                                            : 'Showing the latest ${rows.length} decisions',
                                    style: Theme.of(context)
                                        .textTheme
                                        .bodySmall
                                        ?.copyWith(
                                            color: Theme.of(context)
                                                .colorScheme
                                                .onSurfaceVariant),
                                  ),
                              ],
                            ),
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
                          const SizedBox(height: 12),
                          _history(context, rows, count != null),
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
      child: Text(zh
          ? '最近 $count 条选路记录 ›'
          : count == 1
              ? 'View latest decision ›'
              : 'View $count recent decisions ›'),
    );
    if (widget.activityEntry) {
      final reroutes = widget.reroutes!;
      return Material(
        color: NetPilotTheme.selectedRouteSurface,
        borderRadius: BorderRadius.circular(16),
        child: InkWell(
          key: const Key('activity-session-routes'),
          borderRadius: BorderRadius.circular(16),
          onTap: _showAll,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 13),
            child: Row(children: [
              const Icon(Icons.auto_awesome_rounded,
                  size: 18, color: NetPilotTheme.selectedRoute),
              const SizedBox(width: 9),
              Expanded(
                  child: Text(
                      zh
                          ? 'NetPilot 已为 $reroutes 条连接选线'
                          : reroutes == 1
                              ? '1 smart route this session'
                              : '$reroutes smart routes this session',
                      style: Theme.of(context).textTheme.labelLarge?.copyWith(
                          fontWeight: FontWeight.w600,
                          color: NetPilotTheme.selectedRoute))),
              const Icon(Icons.chevron_right_rounded,
                  size: 20, color: NetPilotTheme.selectedRoute),
            ]),
          ),
        ),
      );
    }
    if (widget.linkOnly) return link;
    // Live decisions and the target cache have different provenance. The
    // latter can include successful races even without any actual reroute.
    final live = widget.reroutes != null;
    final title = live
        ? (zh ? '本次选路记录' : 'Session route decisions')
        : (zh ? '近期选路结果' : 'Recent route decisions');
    final showLink = count > 2 || (widget.reroutes ?? 0) > 0;
    final heading = Semantics(
      header: true,
      child: Row(children: [
        Icon(live ? Icons.alt_route_rounded : Icons.insights_rounded,
            color: NetPilotTheme.brand, size: 18),
        const SizedBox(width: 8),
        Expanded(
            child: Text(title, style: Theme.of(context).textTheme.titleSmall)),
      ]),
    );
    return ExperienceSection(
      tone: ExperienceTone.action,
      padding: const EdgeInsets.fromLTRB(14, 10, 14, 8),
      child: LayoutBuilder(builder: (context, box) {
        final scale = MediaQuery.textScalerOf(context).scale(14) / 14;
        final width = box.maxWidth / (scale > 1 ? scale : 1);
        final inlineLink = showLink && width >= (zh ? 400 : 520);
        final columns = count > 1 && width >= (zh ? 620 : 680);
        return Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (inlineLink)
              Row(children: [Expanded(child: heading), link])
            else
              heading,
            if (columns)
              Table(
                border: const TableBorder(
                    verticalInside:
                        BorderSide(color: NetPilotTheme.graphBorder)),
                children: [
                  TableRow(children: [
                    Padding(
                        padding: const EdgeInsets.only(right: 16),
                        child: _row(context, visible.first)),
                    Padding(
                        padding: const EdgeInsets.only(left: 16),
                        child: _row(context, visible[1])),
                  ]),
                ],
              )
            else
              for (final (index, win) in visible.take(2).indexed) ...[
                if (index > 0) const Divider(height: 10),
                _row(context, win),
              ],
            if (showLink && !inlineLink) link,
          ],
        );
      }),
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
      return text('$route 最先收到 TLS 握手响应，用时 $elapsed ms。',
          '$route won the TLS ClientHello race. ServerHello arrived in $elapsed ms.');
    }
    if (win.kind == FastestRouteObservationKind.authorized) {
      return text('根据已授权的规则，改用$route。',
          'This connection used the approved route $route.');
    }
    final bytes = win.downloadBytesPerSec;
    final reason = win.kind == FastestRouteObservationKind.fallback
        ? text('首选线路未能连通，改用$route。',
            'The first path could not connect. Switched to $route.')
        : text('根据下载记录选用 $route。', 'Download measurements favored $route.');
    if (bytes == null) return reason;
    final rate = formatThroughputBps(bytes * 8);
    return '$reason ${text('实测速率 $rate。', 'Measured $rate.')}';
  }
}
