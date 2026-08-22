import 'dart:async';

import 'package:flutter/material.dart';

import '../bridge/target_evidence_models.dart';
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';

class TargetTransferPanel extends StatefulWidget {
  const TargetTransferPanel(
      {super.key,
      required this.value,
      required this.currentNetworkVerified,
      this.onClear,
      this.nowUnixMs});
  final TargetTransferEvidenceView value;
  final bool currentNetworkVerified;
  final VoidCallback? onClear;
  final int? nowUnixMs;

  @override
  State<TargetTransferPanel> createState() => _TargetTransferPanelState();
}

class _TargetTransferPanelState extends State<TargetTransferPanel>
    with WidgetsBindingObserver {
  Timer? _expiry;
  bool _foreground = true;
  TargetTransferEvidenceView get value => widget.value;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _scheduleExpiry();
  }

  @override
  void didUpdateWidget(TargetTransferPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    _scheduleExpiry();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    if (_foreground) setState(() {});
    _scheduleExpiry();
  }

  void _scheduleExpiry() {
    _expiry?.cancel();
    if (!_foreground || widget.nowUnixMs != null) return;
    final now = DateTime.now().millisecondsSinceEpoch;
    final boundaries = [
      value.createdAtUnixMs,
      value.validUntilUnixMs,
      if (value.reviewContinuation != null)
        value.reviewContinuation!.comparisonValidUntilUnixMs,
      if (value.trial != null) ...[
        value.trial!.issuedAtUnixMs,
        value.trial!.validUntilUnixMs
      ]
    ].where((t) => t > now).toList()
      ..sort();
    if (boundaries.isEmpty) return;
    _expiry = Timer(
        Duration(milliseconds: (boundaries.first - now).clamp(1, 30000)), () {
      if (!mounted) return;
      setState(() {});
      _scheduleExpiry();
    });
  }

  @override
  void dispose() {
    _expiry?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    String path(TargetTransferPathView p) =>
        p.type == 'direct' ? text('直连', 'Direct') : p.name;
    final now = widget.nowUnixMs ?? DateTime.now().millisecondsSinceEpoch;
    final continuation = value.reviewContinuation;
    final expired = value.state == 'expired' ||
        now < value.createdAtUnixMs ||
        now >= value.validUntilUnixMs;
    final reviewReady = continuation?.phase == 'comparison_ready' &&
        now < continuation!.comparisonValidUntilUnixMs;
    final title = expired
        ? text('传输记录已过期', 'Transfer records expired')
        : continuation != null
            ? reviewReady
                ? text('已有新的可比较记录', 'New transfer records are ready to compare')
                : continuation.phase == 'incomparable'
                    ? text('当前记录暂不能用于比较', 'Current records cannot be compared')
                    : text('继续观察后续传输', 'Observing subsequent transfers')
            : switch (value.state) {
                'comparison_ready' =>
                  text('已有可比较的传输记录', 'Transfer records are ready to compare'),
                'trial_stopped' => text('本轮尝试已结束', 'This trial has ended'),
                'preference_retired' =>
                  text('已撤销先前的速度偏好', 'Previous speed preference retired'),
                'incomparable' => text('路径信息有变化，需要重新积累',
                    'Path details changed; more observations are needed'),
                _ => text('传输记录还不足以比较',
                    'More transfer records are needed to compare paths'),
              };
    final trial = value.trial;
    final colors = Theme.of(context).colorScheme;
    final summary = !widget.currentNetworkVerified
        ? text('上次网络的记录，暂不能确认当前效果。',
            'Saved from a previous network; current results are unconfirmed.')
        : expired
            ? text('等待新的传输记录。', 'Waiting for fresh transfer records.')
            : continuation != null
                ? reviewReady
                    ? text('根据两路最近的传输记录判断后续路径，当前下载保持连接。',
                        'Recent records from both paths guide new connections. Current downloads keep their connection.')
                    : text('先前偏好已撤销，继续积累传输记录。',
                        'The previous preference was retired. New transfer records are being collected.')
                : value.state == 'trial_stopped'
                    ? text('暂未获得足够的下载进展，后续连接优先保留之前的可用路径。正在进行的连接不受影响。',
                        'The trial made too little download progress. New connections prefer the previously usable path. Existing connections stay open.')
                    : value.state == 'preference_retired'
                        ? text('后续传输未保持优势，新连接继续按当前规则选路。',
                            'Later transfers did not retain the advantage. New connections follow current routing decisions.')
                        : text('持续传输表现用于后续选路，当前下载保持连接。',
                            'Transfer observations guide new connections. Current downloads keep their connection.');
    return ExperienceSection(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 20, 20, 8),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(children: [
                  Icon(Icons.downloading_rounded,
                      size: 20, color: colors.primary),
                  const SizedBox(width: 8),
                  Expanded(
                      child: Text(text('下载路径', 'Download paths'),
                          style: Theme.of(context).textTheme.labelLarge)),
                ]),
                const SizedBox(height: 12),
                Text(title, style: Theme.of(context).textTheme.titleMedium),
                const SizedBox(height: 6),
                Text(summary,
                    style: Theme.of(context)
                        .textTheme
                        .bodySmall
                        ?.copyWith(color: colors.onSurfaceVariant)),
              ],
            ),
          ),
          ExpansionTile(
            key: const Key('target-transfer-details'),
            tilePadding: const EdgeInsets.symmetric(horizontal: 20),
            childrenPadding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
            expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
            shape: const Border(),
            collapsedShape: const Border(),
            title: Text(text('查看依据与管理', 'Details and controls'),
                style: Theme.of(context)
                    .textTheme
                    .labelLarge
                    ?.copyWith(color: colors.primary)),
            children: [
              Text(text('原规则出口：${path(value.originalPath)}',
                  'Original rule path: ${path(value.originalPath)}')),
              if (!widget.currentNetworkVerified)
                Padding(
                    padding: const EdgeInsets.only(top: 8),
                    child: Text(text('这是保留的网络记录；尚未确认与当前网络相同。',
                        'These are retained network records. Their match to the current network is unconfirmed.'))),
              const SizedBox(height: 16),
              if (continuation != null) ...[
                Text(text('最近的路径记录', 'Latest path records'),
                    style: Theme.of(context).textTheme.titleMedium),
                const SizedBox(height: 8),
                for (final g in continuation.latest)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 12),
                    child: Text(
                        '${path(g.path.path)} · ${_rate(g.path.lowerBytesPerSecond)} – ${_rate(g.path.upperBytesPerSecond)}\n'
                        '${targetTimestamp(context, g.path.firstObservedUnixMs)} – ${targetTimestamp(context, g.path.lastObservedUnixMs)}'),
                  ),
                Text(text('两路记录来自各自最近的有效传输，并非同时测速。复核不会增加试用额度或延长有效期。',
                    'Each path shows its latest valid transfers, recorded at different times. Reviews do not add trial credits or extend validity.')),
                if (continuation.pending.isNotEmpty) ...[
                  const SizedBox(height: 8),
                  for (final p in continuation.pending)
                    Text(text('${path(p.path)}：已有 ${p.sampleCount} / 3 条新的复核记录',
                        '${path(p.path)}: ${p.sampleCount} / 3 new review records')),
                ],
                const SizedBox(height: 16),
              ],
              if (value.reviewPaths.isNotEmpty) ...[
                Text(
                    continuation == null
                        ? text('后续传输复核', 'Follow-up transfer review')
                        : text('首次复核记录', 'First review records'),
                    style: Theme.of(context).textTheme.titleMedium),
                const SizedBox(height: 8),
                for (final p in value.reviewPaths)
                  Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: Text(text(
                          '${path(p.path)} · 连续 ${p.sampleCount} 次 · ${_rate(p.lowerBytesPerSecond)} – ${_rate(p.upperBytesPerSecond)}',
                          '${path(p.path)} · ${p.sampleCount} consecutive streams · ${_rate(p.lowerBytesPerSecond)} – ${_rate(p.upperBytesPerSecond)}'))),
                Text(text('来自后续新连接，不消耗额外试用额度；不代表应用下载结果。',
                    'From later new connections, without additional trial credits; not application download results.')),
                const SizedBox(height: 16),
                Text(text('最初的比较记录', 'Original comparison records'),
                    style: Theme.of(context).textTheme.titleMedium),
                const SizedBox(height: 8),
              ],
              for (final p in value.paths)
                Padding(
                    padding: const EdgeInsets.only(bottom: 16),
                    child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          Text(path(p.path),
                              style: Theme.of(context).textTheme.titleMedium),
                          const SizedBox(height: 4),
                          Text(
                              p.lowerBytesPerSecond == p.upperBytesPerSecond
                                  ? _rate(p.lowerBytesPerSecond)
                                  : '${_rate(p.lowerBytesPerSecond)} – ${_rate(p.upperBytesPerSecond)}',
                              style: Theme.of(context).textTheme.titleMedium),
                          Text(text(
                              '${p.sampleCount} 个有效传输片段 · 其中 ${p.trialSampleCount} 个来自本次试用',
                              '${p.sampleCount} qualified transfer segments · ${p.trialSampleCount} from this trial')),
                          Text(p.consistentIdentity
                              ? text('观察到的节点：${p.adapterChain.join(' → ')}',
                                  'Observed nodes: ${p.adapterChain.join(' → ')}')
                              : text('节点或地址不一致，不能作为同一路径的对照。',
                                  'Nodes or addresses differ; these are not a consistent path comparison.')),
                        ])),
              if (trial != null)
                Text(value.state == 'trial_stopped' ||
                        now >= trial.validUntilUnixMs ||
                        now < trial.issuedAtUnixMs ||
                        expired
                    ? text('试用窗口已结束。', 'The trial window has ended.')
                    : text(
                        '已为 ${path(trial.candidate)} 发放最多 ${trial.maxNewConnections} 个后续连接的试用额度；当前剩余额度未确认。',
                        'A trial allowance of up to ${trial.maxNewConnections} new connections was issued for ${path(trial.candidate)}. The remaining allowance is unconfirmed.')),
              if (value.requestedDestinationRelation.isNotEmpty)
                Padding(
                    padding: const EdgeInsets.only(top: 8),
                    child: Text(switch (value.requestedDestinationRelation) {
                      'same' => text('两路请求的地址相同，实际源站仍未确认。',
                          'Both paths requested the same address; the actual origin remains unconfirmed.'),
                      'changed' => text('两路请求的地址不同，可能包含解析或 CDN 选择的差异。',
                          'Requested addresses differ. DNS or CDN selection may contribute to the difference.'),
                      _ => text('源站地址未确认，不能据此判断 CDN 或节点限速。',
                          'The origin address is unconfirmed. These records cannot establish CDN choice or node throttling.'),
                    })),
              const SizedBox(height: 12),
              Text(text(
                  '这些是传输片段的速率，还不能确认应用完成下载或实际提速。路径调整只影响后续新连接，已开始的下载会继续使用原连接。',
                  'These are transfer segment rates, not confirmation that the app finished or downloaded faster. Path changes affect new connections; existing downloads keep their connection.')),
              const SizedBox(height: 8),
              Align(
                  alignment: Alignment.centerLeft,
                  child: TextButton.icon(
                      key: const Key('target-transfer-clear'),
                      onPressed: widget.onClear,
                      icon: const Icon(Icons.restart_alt, size: 20),
                      label: Text(text(
                          '清除这个目标的学习记录', 'Clear this target’s learning')))),
              for (final p in value.paths)
                Padding(
                    padding: const EdgeInsets.only(bottom: 12),
                    child: Align(
                        alignment: Alignment.centerLeft,
                        child: Text(
                            '${path(p.path)}\n${text('观察时间', 'Observed')}: ${targetTimestamp(context, p.firstObservedUnixMs)} – ${targetTimestamp(context, p.lastObservedUnixMs)}\n'
                            '${text('片段时长', 'Segment duration')}: ${p.minSampleDurationMs / 1000} – ${p.maxSampleDurationMs / 1000} s\n'
                            '${text('请求地址', 'Requested address')}: ${p.destinationIsFakeIp ? text('虚拟地址，不代表源站', 'Virtual address; not the origin') : p.requestedAddress.isEmpty ? text('未确认', 'Unconfirmed') : p.requestedAddress}'))),
              Align(
                  alignment: Alignment.centerLeft,
                  child: SelectableText(
                      '${text('规则位置', 'Rule location')}: ${value.ruleSpace} / ${value.ruleIndex}\n'
                      '${text('规则标识', 'Rule identity')}: ${value.ruleFingerprint}\n'
                      '${text('记录有效至', 'Records valid until')}: ${targetTimestamp(context, value.validUntilUnixMs)}')),
            ],
          ),
        ],
      ),
    );
  }

  static String _rate(int bytesPerSecond) {
    if (bytesPerSecond >= 1024 * 1024) {
      return '${(bytesPerSecond / (1024 * 1024)).toStringAsFixed(1)} MiB/s';
    }
    if (bytesPerSecond >= 1024) {
      return '${(bytesPerSecond / 1024).toStringAsFixed(1)} KiB/s';
    }
    return '$bytesPerSecond B/s';
  }
}
