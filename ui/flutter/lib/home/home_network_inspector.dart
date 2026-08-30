import 'package:flutter/material.dart';

import '../activity/access_path_map.dart';
import '../activity/target_evidence_presentation.dart';
import '../activity/target_recent_result.dart';
import '../app/netpilot_theme.dart';
import '../bridge/models/runtime_models.dart';
import '../bridge/models/tunnel_models.dart';
import '../bridge/target_evidence_models.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../diagnostics/value_formatters.dart';
import 'home_network_scene.dart';

typedef HomeNodeInspection = ({
  HomeNetworkNode node,
  List<HomeNetworkConnection> connections,
  RuntimeNodeTrafficView? sessionTraffic,
});

const homeNetworkInspectionCloseSemanticsIdentifier =
    'netpilot.home.network_inspection.close';

enum _LineAction { record, check, adjustRouting, restoreRouting }

String homeNetworkPath(BuildContext context, HomeNetworkConnection line) =>
    _routePath(context,
        line.direct && line.hops.isEmpty ? const ['DIRECT'] : line.hops);

String _routePath(BuildContext context, Iterable<String> hops) =>
    hops.map((name) {
      return name.toUpperCase() == 'DIRECT'
          ? targetText(context, '直连', 'Direct')
          : name;
    }).join(' → ');

String? _originalRoute(BuildContext context, HomeNetworkConnection line) {
  final decision = line.observation.routeDecision;
  if (decision == null || decision.originalAdapter.isEmpty) return null;
  return _routePath(context, [
    decision.originalAdapter,
    if (decision.originalLeaf.isNotEmpty &&
        decision.originalLeaf != decision.originalAdapter)
      decision.originalLeaf,
  ]);
}

String? _routeReason(BuildContext context, HomeNetworkConnection line) =>
    switch (line.observation.routeDecision?.reason) {
      RuntimeRouteChangeReason.fallback => targetText(
          context,
          '首选线路未能连接，这次改走备用线路。',
          'The first path could not connect. This connection used a backup.'),
      RuntimeRouteChangeReason.transferComparison => targetText(
          context,
          'NetPilot 根据这个目标的传输记录选了这条线路。',
          'NetPilot chose this path after comparing transfer records for this destination.'),
      RuntimeRouteChangeReason.trial => targetText(context, '这次连接使用了获准试用的线路。',
          'This connection used an approved trial path.'),
      _ => null,
    };

AccessMapLineReadings homeInlineLineReadings(
    BuildContext context, HomeNetworkConnection line) {
  final flow = line.observation;
  final sample = line.transfer;
  final changed = flow.routeSource == RuntimeRouteSource.netpilot;
  return (
    sent: formatByteCount(flow.uploadBytes),
    received: formatByteCount(flow.downloadBytes),
    facts: [
      if (changed) ...[
        if (_originalRoute(context, line) case final route?)
          '${targetText(context, '原配置出口', 'Original route')} · $route',
        if (_routeReason(context, line) case final reason?) reason,
      ],
      if (sample != null) ..._downloadReadings(context, sample),
    ],
  );
}

({String title, String subtitle, List<String> facts}) homeInlineNodeReadout(
    BuildContext context, HomeNodeInspection details) {
  final flows = details.connections;
  final volume = details.sessionTraffic;
  return (
    title: details.node.name,
    subtitle: _nodeSubtitle(context, details.node),
    facts: [
      targetText(context, '近期连接 ${flows.length}',
          'Recent connections ${flows.length}'),
      if (volume == null)
        targetText(context, '累计流量暂不可读', 'Session totals unavailable')
      else
        ..._volumeReadings(context, volume.upload, volume.download,
            cumulative: true),
    ],
  );
}

List<String> _volumeReadings(BuildContext context, int upload, int download,
    {bool cumulative = false}) {
  final uploadLabel = cumulative
      ? targetText(context, '累计上传', 'Session upload')
      : targetText(context, '上传', 'Uploaded');
  final downloadLabel = cumulative
      ? targetText(context, '累计下载', 'Session download')
      : targetText(context, '下载', 'Downloaded');
  return [
    '$uploadLabel  ${formatByteCount(upload)}',
    '$downloadLabel  ${formatByteCount(download)}',
  ];
}

List<String> _downloadReadings(
        BuildContext context, HomeNetworkTransfer sample) =>
    [
      '${targetText(context, '平均下载', 'Mean download')}  ${_rate(sample.averageDownloadBytesPerSecond)}',
      '${targetText(context, '实测最高下载', 'Highest measured download')}  ${_rate(sample.peakDownloadBytesPerSecond)}',
    ];

String _rate(double bytesPerSecond) =>
    formatThroughputBps((bytesPerSecond * 8).round());

String _nodeSubtitle(BuildContext context, HomeNetworkNode node) {
  final kind = switch (node.kind) {
    HomeNetworkNodeKind.proxy => targetText(context, '配置节点', 'Configured node'),
    HomeNetworkNodeKind.group => targetText(context, '策略组', 'Proxy group'),
    HomeNetworkNodeKind.observedExit =>
      targetText(context, '已观察到的出口', 'Observed exit'),
  };
  return [kind, if (node.protocol.isNotEmpty) node.protocol].join(' · ');
}

Future<T?> showHomeNetworkInspectionSheet<T>(
  BuildContext context, {
  required WidgetBuilder builder,
}) {
  final controls = ConnectionControlsScope.maybeOf(context);
  return showModalBottomSheet<T>(
    context: context,
    useSafeArea: true,
    isScrollControlled: true,
    showDragHandle: false,
    builder: (context) => Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        const _InspectionGrip(),
        Flexible(
          child: connectionAwareBottomSheet(
            context,
            controlsBuilder: controls,
            child: builder(context),
          ),
        ),
      ],
    ),
  );
}

Future<void> showHomeLineDetails(
  BuildContext context,
  HomeNetworkConnection line, {
  ValueChanged<TargetIdentityView>? onOpen,
  ValueChanged<TargetIdentityView>? onCheck,
  ValueChanged<TargetIdentityView>? onAdjustRouting,
  ValueChanged<HomeNetworkConnection>? onRestoreRouting,
}) async {
  final canCheck = line.target.protocol == 'tcp' && onCheck != null;
  final rerouted = line.observation.routeSource == RuntimeRouteSource.netpilot;
  final canRestore = rerouted &&
      onRestoreRouting != null &&
      line.observation.routeDecision?.grantSha256.isNotEmpty == true;
  final observedRule = line.observation.rule.trim();
  final action = await showHomeNetworkInspectionSheet<_LineAction>(
    context,
    builder: (context) => SafeArea(
      top: false,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
        shrinkWrap: true,
        children: [
          HomeNetworkInspectionHeader(
            icon: Icons.timeline_rounded,
            title: targetText(context, '线路详情', 'Connection details'),
            closeLabel:
                targetText(context, '关闭线路详情', 'Close connection details'),
            subtitle: targetEndpoint(line.target),
          ),
          const SizedBox(height: 12),
          Text(homeNetworkConnectionState(context, line),
              style: Theme.of(context).textTheme.titleMedium),
          const SizedBox(height: 6),
          if (_originalRoute(context, line) case final route?)
            Text('${targetText(context, '原配置出口', 'Original route')} · $route'),
          Text(line.hops.isEmpty && !line.direct
              ? targetText(context, '未记录走哪条线路', 'No route recorded')
              : '${targetText(context, '实际线路', 'Actual route')} · '
                  '${targetText(context, '本机', 'This device')} → '
                  '${homeNetworkPath(context, line)} → '
                  '${targetEndpoint(line.target)}'),
          if (targetRouteSourceLabel(context, line.observation.routeSource)
              case final source?)
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Text(source, style: Theme.of(context).textTheme.bodySmall),
            ),
          if (rerouted) ...[
            Text(_routeReason(context, line) ??
                targetText(context, '这次换线的原因未记录。',
                    'The reason for this route change was not recorded.')),
            Text(targetText(
                context, '应用访问结果待确认。', 'App access is unconfirmed.')),
          ],
          if (observedRule.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Text(
                '${targetText(context, '匹配的规则', 'Matched rule')} · $observedRule',
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ),
          if (line.observation.lastEventAt > 0)
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Text(
                  '${targetText(context, '观测时间', 'Observed at')}  '
                  '${formatUnixTimestampMinute(line.observation.lastEventAt)}',
                  style: Theme.of(context).textTheme.bodySmall),
            ),
          const SizedBox(height: 16),
          _TrafficReadings(line: line),
          const SizedBox(height: 10),
          Text(
            targetText(context, '这条线路没有延迟测量记录',
                'No connection delay measurements for this line'),
            style: Theme.of(context).textTheme.bodySmall,
          ),
          if (canCheck ||
              canRestore ||
              onOpen != null ||
              onAdjustRouting != null) ...[
            const SizedBox(height: 14),
            Wrap(
              spacing: 10,
              runSpacing: 6,
              children: [
                if (canCheck)
                  FilledButton.tonalIcon(
                    key: const Key('network-line-check'),
                    onPressed: () => Navigator.pop(context, _LineAction.check),
                    icon: const Icon(Icons.fact_check_outlined),
                    label: Text(targetText(
                        context, '按当前规则检查', 'Check under current rules')),
                  ),
                if (canRestore)
                  OutlinedButton.icon(
                    key: const Key('network-line-restore-routing'),
                    onPressed: () =>
                        Navigator.pop(context, _LineAction.restoreRouting),
                    icon: const Icon(Icons.undo_rounded),
                    label: Text(targetText(
                        context, '恢复按原配置', 'Restore original routing')),
                  ),
                if (onAdjustRouting != null)
                  TextButton.icon(
                    key: const Key('network-line-adjust-routing'),
                    onPressed: () =>
                        Navigator.pop(context, _LineAction.adjustRouting),
                    icon: const Icon(Icons.alt_route_rounded),
                    label: Text(
                        targetText(context, '调整目标选路', 'Adjust target routing')),
                  ),
                if (onOpen != null)
                  TextButton.icon(
                    key: const Key('network-line-target'),
                    onPressed: () => Navigator.pop(context, _LineAction.record),
                    icon: const Icon(Icons.arrow_forward_rounded),
                    label: Text(
                        targetText(context, '查看选路记录', 'View routing records')),
                  ),
              ],
            ),
          ],
        ],
      ),
    ),
  );
  if (!context.mounted) return;
  switch (action) {
    case _LineAction.check:
      onCheck?.call(line.target);
    case _LineAction.record:
      onOpen?.call(line.target);
    case _LineAction.adjustRouting:
      onAdjustRouting?.call(line.target);
    case _LineAction.restoreRouting:
      onRestoreRouting?.call(line);
    case null:
      break;
  }
}

Future<void> showHomeNodeDetails(
  BuildContext context,
  Future<HomeNodeInspection?> inspection, {
  ValueChanged<TargetIdentityView>? onOpen,
  ValueChanged<TargetIdentityView>? onCheck,
  ValueChanged<TargetIdentityView>? onAdjustRouting,
  ValueChanged<HomeNetworkConnection>? onRestoreRouting,
}) async {
  inspection.ignore();
  final line = await showHomeNetworkInspectionSheet<HomeNetworkConnection>(
    context,
    builder: (context) => FutureBuilder<HomeNodeInspection?>(
      future: inspection,
      builder: (context, snapshot) {
        final details = snapshot.data;
        if (details == null) {
          final loading = snapshot.connectionState != ConnectionState.done;
          final message = loading
              ? targetText(context, '正在读取节点流量', 'Reading node traffic')
              : snapshot.hasError
                  ? targetText(context, '节点流量暂不可读', 'Node traffic unavailable')
                  : targetText(context, '暂时没有这个节点的流量记录',
                      'No traffic record available for this node');
          return SafeArea(
            top: false,
            child: Padding(
              padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
              child: HomeNetworkInspectionHeader(
                icon: Icons.hub_outlined,
                title: message,
                closeLabel: targetText(context, '关闭节点流量', 'Close node traffic'),
              ),
            ),
          );
        }
        return _NodeReadings(details);
      },
    ),
  );
  if (line != null && context.mounted) {
    await showHomeLineDetails(context, line,
        onOpen: onOpen,
        onCheck: onCheck,
        onAdjustRouting: onAdjustRouting,
        onRestoreRouting: onRestoreRouting);
  }
}

class _InspectionGrip extends StatelessWidget {
  const _InspectionGrip();

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final size = theme.bottomSheetTheme.dragHandleSize ?? const Size(32, 4);
    // The sheet owns the drag gesture. Its close button owns the tap action.
    return ExcludeSemantics(
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: NetPilotSpacing.sm),
        child: DecoratedBox(
          decoration: BoxDecoration(
            color: theme.bottomSheetTheme.dragHandleColor ??
                theme.colorScheme.outlineVariant,
            borderRadius: BorderRadius.circular(NetPilotRadii.pill),
          ),
          child: SizedBox.fromSize(size: size),
        ),
      ),
    );
  }
}

class HomeNetworkInspectionHeader extends StatelessWidget {
  const HomeNetworkInspectionHeader({
    super.key,
    required this.icon,
    required this.title,
    required this.closeLabel,
    this.subtitle,
  });

  final IconData icon;
  final String title;
  final String closeLabel;
  final String? subtitle;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final style = theme.textTheme;
    void close() => Navigator.of(context).pop();

    return Row(children: [
      ExperienceIconTile(icon, size: 42, tone: ExperienceTone.action),
      const SizedBox(width: NetPilotSpacing.sm),
      Expanded(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Semantics(
                header: true, child: Text(title, style: style.titleLarge)),
            if (subtitle != null)
              Text(subtitle!,
                  style: style.bodyMedium
                      ?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
          ],
        ),
      ),
      const SizedBox(width: NetPilotSpacing.xxs),
      Semantics(
        identifier: homeNetworkInspectionCloseSemanticsIdentifier,
        label: closeLabel,
        button: true,
        enabled: true,
        onTap: close,
        excludeSemantics: true,
        child: IconButton(
          tooltip: closeLabel,
          onPressed: close,
          icon: const Icon(Icons.close),
        ),
      ),
    ]);
  }
}

class _TrafficReadings extends StatelessWidget {
  const _TrafficReadings({required this.line});
  final HomeNetworkConnection line;

  @override
  Widget build(BuildContext context) {
    final flow = line.observation;
    final sample = line.transfer;
    final theme = Theme.of(context);
    final secondaryText = theme.textTheme.bodySmall
        ?.copyWith(color: theme.colorScheme.onSurfaceVariant);
    return ExperienceSection(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            _Volume(upload: flow.uploadBytes, download: flow.downloadBytes),
            const SizedBox(height: 10),
            if (sample == null)
              Text(
                  targetText(context, '没有足够的记录来计算传输速度',
                      'Not enough data to calculate transfer speed'),
                  style: secondaryText)
            else ...[
              Text(
                targetText(context, '速度根据 ${sample.windowCount} 段传输记录计算',
                    'Speeds are based on ${sample.windowCount} periods of recorded transfer.'),
                style: secondaryText,
              ),
              const SizedBox(height: 7),
              Wrap(
                spacing: 16,
                runSpacing: 8,
                children: [
                  ..._downloadReadings(context, sample).map(Text.new),
                  Text(
                      '${targetText(context, '平均上传', 'Mean upload')}  ${_rate(sample.averageUploadBytesPerSecond)}'),
                  Text(
                      '${targetText(context, '实测最高上传', 'Highest measured upload')}  ${_rate(sample.peakUploadBytesPerSecond)}'),
                ],
              ),
              if (sample.recentDownloadRateDropped)
                Padding(
                  padding: const EdgeInsets.only(top: 8),
                  child: Text(
                    targetText(context, '这条连接最近的下载速度比之前慢。',
                        'This connection downloaded data more slowly than it did earlier.'),
                    style: secondaryText?.copyWith(
                        color: ExperienceColors.caution),
                  ),
                ),
            ],
          ],
        ),
      ),
    );
  }
}

class _NodeReadings extends StatelessWidget {
  const _NodeReadings(this.details);
  final HomeNodeInspection details;

  @override
  Widget build(BuildContext context) {
    final flows = details.connections;
    final node = details.node;
    final volume = details.sessionTraffic;
    return SafeArea(
      top: false,
      child: ConstrainedBox(
        constraints:
            BoxConstraints(maxHeight: MediaQuery.sizeOf(context).height * .66),
        child: ListView.builder(
          shrinkWrap: true,
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
          itemCount: flows.length + 1,
          itemBuilder: (context, index) {
            if (index == 0) {
              return Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  HomeNetworkInspectionHeader(
                    icon: Icons.hub_outlined,
                    title: node.name,
                    closeLabel:
                        targetText(context, '关闭节点流量', 'Close node traffic'),
                    subtitle: _nodeSubtitle(context, node),
                  ),
                  const SizedBox(height: 14),
                  if (volume == null)
                    Text(targetText(
                        context, '累计流量暂不可读', 'Session totals unavailable'))
                  else ...[
                    Text(targetText(
                        context, '本次 VPN 连接累计', 'Total for this VPN session')),
                    const SizedBox(height: 6),
                    _Volume(upload: volume.upload, download: volume.download),
                  ],
                  const SizedBox(height: 12),
                  if (flows.isEmpty)
                    Text(targetText(context, '本次会话暂无经过此节点的近期记录',
                        'No recent connections through this node in this session'))
                  else
                    Text(targetText(context, '经过此点的近期记录 · ${flows.length}',
                        'Recent connections through this point · ${flows.length}')),
                ],
              );
            }
            final line = flows[index - 1];
            return ListTile(
              contentPadding: EdgeInsets.zero,
              leading: const Icon(Icons.show_chart),
              title: Text(targetEndpoint(line.target)),
              subtitle: Text(homeNetworkConnectionState(context, line)),
              trailing: const Icon(Icons.chevron_right_rounded),
              onTap: () => Navigator.pop(context, line),
            );
          },
        ),
      ),
    );
  }
}

class _Volume extends StatelessWidget {
  const _Volume({required this.upload, required this.download});
  final int upload, download;

  @override
  Widget build(BuildContext context) => Wrap(
        spacing: 18,
        runSpacing: 6,
        children:
            _volumeReadings(context, upload, download).map(Text.new).toList(),
      );
}

String homeNetworkConnectionState(
    BuildContext context, HomeNetworkConnection line) {
  final observation = line.observation;
  final (zh, en) =
      switch ((observation.uploadBytes > 0, observation.downloadBytes > 0)) {
    (true, true) => ('已记录发送和接收', 'Data sent and received'),
    (true, false) => ('只记录到发送，未见回传', 'Sent data. No reply recorded.'),
    (false, true) => ('只记录到接收', 'Only incoming data was recorded'),
    (false, false) => ('暂无收发数据记录', 'No data transfers recorded'),
  };
  return observation.active
      ? targetText(context, zh, en)
      : targetText(context, '连接已结束 · $zh', 'Connection closed · $en');
}
