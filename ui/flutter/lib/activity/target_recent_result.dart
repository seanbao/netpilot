import 'dart:async';

import 'package:flutter/material.dart';

import '../bridge/models/runtime_models.dart';
import '../bridge/target_evidence_models.dart';
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';

/// Reload local evidence once after actually leaving the app. A permission
/// dialog, keyboard or notification shade can briefly change focus without
/// hiding this page. Hidden tabs and covered routes must not issue reads.
VoidCallback observeHistoryResume(BuildContext context, VoidCallback reload) {
  final binding = WidgetsBinding.instance;
  final observer = _HistoryResumeObserver(() {
    if (context.mounted &&
        TickerMode.valuesOf(context).enabled &&
        ModalRoute.isCurrentOf(context) != false) {
      reload();
    }
  });
  binding.addObserver(observer);
  return () => binding.removeObserver(observer);
}

class _HistoryResumeObserver with WidgetsBindingObserver {
  _HistoryResumeObserver(this.reloadIfVisible);

  final VoidCallback reloadIfVisible;
  bool _hidden = false;
  bool _scheduled = false;

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.paused ||
        state == AppLifecycleState.hidden) {
      _hidden = true;
    }
    if (state != AppLifecycleState.resumed || !_hidden || _scheduled) return;
    // HomeScreen keeps all tickers off until it rebuilds on resume. Only
    // after that frame can we distinguish the active tab from offstage tabs.
    final binding = WidgetsBinding.instance;
    _scheduled = true;
    binding.addPostFrameCallback((_) {
      _scheduled = false;
      if (binding.lifecycleState != AppLifecycleState.resumed) return;
      _hidden = false;
      reloadIfVisible();
    });
    binding.ensureVisualUpdate();
  }
}

enum TargetResultCategory { needsAttention, checkPassed, unconfirmed }

String targetResultCategoryLabel(
        BuildContext context, TargetResultCategory? value) =>
    switch (value) {
      null => targetText(context, '全部记录', 'All records'),
      TargetResultCategory.needsAttention =>
        targetText(context, '需检查', 'Needs attention'),
      TargetResultCategory.checkPassed =>
        targetText(context, '检查通过', 'Check passed'),
      TargetResultCategory.unconfirmed =>
        targetText(context, '没有明确结果', 'No clear result'),
    };

class TargetRecentPresentation {
  const TargetRecentPresentation(this.label, this.category, this.icon,
      {this.path, this.routeSource = RuntimeRouteSource.unknown});
  final String label;
  final TargetResultCategory category;
  final IconData icon;
  final String? path;
  final RuntimeRouteSource routeSource;
}

String? targetRouteSourceLabel(
        BuildContext context, RuntimeRouteSource source) =>
    switch (source) {
      RuntimeRouteSource.yaml => targetText(context, '按原配置', 'Original rules'),
      RuntimeRouteSource.netpilot =>
        targetText(context, 'NetPilot 选线', 'Selected by NetPilot'),
      RuntimeRouteSource.unknown => null,
    };

TargetRecentPresentation targetRecentPresentation(
    BuildContext context, TargetRecentResultView? value,
    {required int nowUnixMs,
    required int snapshotUnixMs,
    required bool currentNetworkVerified}) {
  String text(String zh, String en) => targetText(context, zh, en);
  if (value == null) {
    return TargetRecentPresentation(
        text('暂无可用的访问记录', 'No usable access records yet'),
        TargetResultCategory.unconfirmed,
        Icons.help_outline);
  }
  if (nowUnixMs < snapshotUnixMs || nowUnixMs >= value.validUntilUnixMs) {
    return TargetRecentPresentation(
        nowUnixMs < snapshotUnixMs
            ? text('记录时间不一致，请重新读取',
                'Record time does not match. Reload to check again.')
            : text('记录已过期，请重新检查', 'Record expired. Run a new check.'),
        TargetResultCategory.unconfirmed,
        Icons.history);
  }
  if (value.sameTimeCount > 1) {
    return TargetRecentPresentation(
        text('同时有多条记录，无法判定结果',
            'Several records share the same time. No single result is shown.'),
        TargetResultCategory.unconfirmed,
        Icons.compare_arrows);
  }
  final path =
      value.pathType == 'direct' ? text('直连', 'Direct') : value.pathName;
  final (label, category, icon) = switch (value.outcome) {
    'failure' => (
        switch (value.level) {
          'dns' => text('域名解析失败', 'DNS resolution failed'),
          'dial' => text('连接尝试失败', 'Connection attempt failed'),
          'bidirectional' => text('数据传输失败', 'Data transfer failed'),
          'tls' => text('安全连接检查失败', 'Secure connection check failed'),
          'http' => text('网页检查失败', 'Web check failed'),
          _ => text('本次任务失败', 'This task failed'),
        },
        TargetResultCategory.needsAttention,
        Icons.error_outline
      ),
    'success' => switch (value.level) {
        'tls' => (
            text('安全连接检查通过', 'Secure connection check passed'),
            TargetResultCategory.checkPassed,
            Icons.check_circle_outline
          ),
        'http' => (
            text('网页检查通过', 'Web check passed'),
            TargetResultCategory.checkPassed,
            Icons.check_circle_outline
          ),
        'application' => (
            text('这次应用操作成功', 'This app action succeeded'),
            TargetResultCategory.checkPassed,
            Icons.check_circle_outline
          ),
        'dns' => (
            text('域名已解析，尚未检查能否访问',
                'Domain resolved. Access has not been checked.'),
            TargetResultCategory.unconfirmed,
            Icons.info_outline
          ),
        'dial' => (
            text('连接已建立，尚未检查能否访问',
                'Connection opened. Access has not been checked.'),
            TargetResultCategory.unconfirmed,
            Icons.info_outline
          ),
        'bidirectional' => (
            text('已记录收发数据，尚未检查能否访问',
                'Data was sent and received. Access has not been checked.'),
            TargetResultCategory.unconfirmed,
            Icons.info_outline
          ),
        _ => (
            text('没有可显示的访问结果', 'No access result to show'),
            TargetResultCategory.unconfirmed,
            Icons.info_outline
          ),
      },
    'cancelled' => (
        text('本次检查已取消', 'This check was cancelled'),
        TargetResultCategory.unconfirmed,
        Icons.cancel_outlined
      ),
    _ => (
        text('没有可显示的访问结果', 'No access result to show'),
        TargetResultCategory.unconfirmed,
        Icons.help_outline
      ),
  };
  return TargetRecentPresentation(
      currentNetworkVerified ? label : text('保留记录：$label', 'Retained: $label'),
      currentNetworkVerified ? category : TargetResultCategory.unconfirmed,
      currentNetworkVerified ? icon : Icons.history,
      path: path);
}

Color targetRecentColor(BuildContext context, TargetResultCategory category) =>
    switch (category) {
      TargetResultCategory.needsAttention =>
        Theme.of(context).colorScheme.error,
      TargetResultCategory.checkPassed => ExperienceColors.positive,
      TargetResultCategory.unconfirmed =>
        Theme.of(context).colorScheme.onSurfaceVariant,
    };

class TargetRecentResultSummary extends StatelessWidget {
  const TargetRecentResultSummary(
      {super.key,
      required this.value,
      required this.snapshotUnixMs,
      required this.currentNetworkVerified,
      this.padding = const EdgeInsets.only(top: 20, bottom: 4),
      this.nowUnixMs});
  final TargetRecentResultView? value;
  final int snapshotUnixMs;
  final bool currentNetworkVerified;
  final EdgeInsetsGeometry padding;
  final int? nowUnixMs;

  @override
  Widget build(BuildContext context) => TargetResultClock(
      nowUnixMs: nowUnixMs,
      boundaries: [snapshotUnixMs, if (value != null) value!.validUntilUnixMs],
      builder: (context, now) {
        final result = targetRecentPresentation(context, value,
            nowUnixMs: now,
            snapshotUnixMs: snapshotUnixMs,
            currentNetworkVerified: currentNetworkVerified);
        final color = targetRecentColor(context, result.category);
        return Padding(
          key: const Key('target-recent-result'),
          padding: padding,
          child:
              Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(targetText(context, '最近一次观察', 'Latest observation'),
                style: Theme.of(context).textTheme.labelMedium),
            const SizedBox(height: 6),
            Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Padding(
                  padding: const EdgeInsets.only(top: 2),
                  child: Icon(result.icon, size: 22, color: color)),
              const SizedBox(width: 8),
              Expanded(
                  child: Text(result.label,
                      style: Theme.of(context)
                          .textTheme
                          .titleMedium
                          ?.copyWith(color: color))),
            ]),
            if (result.path != null) ...[
              const SizedBox(height: 6),
              Text(
                  '${targetText(context, '观察路径', 'Observed path')}: ${result.path}',
                  style: Theme.of(context).textTheme.bodyMedium),
            ],
            const SizedBox(height: 6),
            Text(
                value == null
                    ? targetText(context, '可以点击“检查访问”，也可以打开这个地址后再回来刷新。',
                        'Tap Check access, or open this address and then refresh.')
                    : targetText(context, '这是当时的记录。要了解现在能否访问，可以重新检查。',
                        'This is a past record. Run a new check to see whether access works now.'),
                style: Theme.of(context).textTheme.bodySmall),
          ]),
        );
      });
}

/// Re-evaluates presentation at expiry and on resume without creating network
/// probes, issuing plans, mutating records, or silently renewing the snapshot.
class TargetResultClock extends StatefulWidget {
  const TargetResultClock(
      {super.key,
      required this.boundaries,
      required this.builder,
      this.nowUnixMs});
  final List<int> boundaries;
  final Widget Function(BuildContext, int) builder;
  final int? nowUnixMs;

  @override
  State<TargetResultClock> createState() => _TargetResultClockState();
}

class _TargetResultClockState extends State<TargetResultClock>
    with WidgetsBindingObserver {
  Timer? _timer;
  bool _foreground = true;
  int get _now => widget.nowUnixMs ?? DateTime.now().millisecondsSinceEpoch;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    final lifecycle = WidgetsBinding.instance.lifecycleState;
    _foreground = lifecycle == null || lifecycle == AppLifecycleState.resumed;
    _schedule();
  }

  @override
  void didUpdateWidget(TargetResultClock oldWidget) {
    super.didUpdateWidget(oldWidget);
    _schedule();
  }

  void _schedule() {
    _timer?.cancel();
    if (!_foreground || widget.nowUnixMs != null) return;
    final now = _now;
    int? due;
    for (final boundary in widget.boundaries) {
      if (boundary > now && (due == null || boundary < due)) due = boundary;
    }
    if (due == null) return;
    _timer = Timer(Duration(milliseconds: (due - now).clamp(1, 30000)), () {
      if (!mounted) return;
      setState(() {});
      _schedule();
    });
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    final foreground = state == AppLifecycleState.resumed;
    if (_foreground == foreground) return;
    _foreground = foreground;
    if (_foreground) setState(() {});
    _schedule();
  }

  @override
  void dispose() {
    _timer?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.builder(context, _now);
}
